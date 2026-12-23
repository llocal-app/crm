import { Component, ElementRef, HostListener, ViewEncapsulation, computed, effect, inject, input, signal, viewChild, untracked } from '@angular/core';
import { Router, RouterLink } from '@angular/router';
import { Api, Rec, refusal } from './base/api';
import { RecordApi } from './base/record/api';
import { SalesApi } from './sales-api';
import { daysTo, isoDay, toDate, today, when } from './base/format';
import { plural } from './plural';
import { t } from './base/i18n';
import { NgTemplateOutlet } from '@angular/common';
import { Count, Face, Glyph, Late, Meaning, Share, TaskMark, Tile } from './base/marks/marks';
import { Pop } from './base/marks/pop';
import { Toasts } from './ui';
import { State } from './base/marks/state';

const views = [
  { key: 'today', label: 'Today' },
  { key: 'overdue', label: 'Overdue' },
  { key: 'upcoming', label: 'Upcoming' },
  { key: 'done', label: 'Done' },
] as const;
type View = (typeof views)[number]['key'];
/** When a task typed in one line is due: the view's day, or what was chosen. */
const dues = [
  { label: 'Today', days: 0 as number | null },
  { label: 'Tomorrow', days: 1 },
  { label: 'In a week', days: 7 },
  { label: 'No date', days: null },
];
type Load = { state: 'loading' } | { state: 'ready'; tasks: Rec[]; next?: string; done?: number; total?: number } | { state: 'failed'; said: string };

/**
 * Tasks: today's, the overdue, what is coming and what is done; mine or my team's. A task is
 * drawn as on Home: the hollow circle, what it is about as a link, and its day in words, red
 * only when it is overdue. One tap completes it, with the tick drawn and a moment to undo. A
 * new task is one line typed at the top.
 */
@Component({
  selector: 'app-tasks',
  imports: [State, Count, Face, Glyph, Late, NgTemplateOutlet, Pop, RouterLink, Share, TaskMark, Tile],
  styleUrl: './tasks.css',
  encapsulation: ViewEncapsulation.None,
  template: `
    <div class="tk-head">
      <h1>Tasks</h1>
      <ng-container *ngTemplateOutlet="shareT; context: { cls: 'tk-share only-phone' }" />
      @if (team()) {
        <div class="seg" role="radiogroup" aria-label="Whose">
          <button type="button" role="radio" [class.on]="whose() === 'mine'" [attr.aria-checked]="whose() === 'mine'" (click)="go({ whose: null })">Mine</button>
          <button type="button" role="radio" [class.on]="whose() === 'team'" [attr.aria-checked]="whose() === 'team'" (click)="go({ whose: 'team' })">My team’s</button>
        </div>
      }
    </div>
    <nav class="viewbar" aria-label="Which tasks">
      <div class="views">
        @for (v of views; track v.key) {
          <a [routerLink]="[]" [queryParams]="{ view: v.key === 'today' ? null : v.key }" queryParamsHandling="merge" [class.on]="v.key === view()" [attr.aria-current]="v.key === view() ? 'page' : null">{{ v.label }}@if (v.key === 'overdue' && overdue()) {<app-count [n]="overdue()! > 99 ? '99+' : overdue()!" tone="over" />}</a>
        }
      </div>
      <ng-container *ngTemplateOutlet="shareT; context: { cls: 'tk-share hide-phone' }" />
    </nav>
    <ng-template #shareT let-cls="cls">
      @if (load().state === 'ready' && view() === 'today' && total()) {
        <span [class]="cls"><app-share [p]="(done() / total()) * 100" /><span class="meta">{{ done() }} of {{ total() }} done</span></span>
      }
    </ng-template>

    @if (api.object('task')?.may?.create && view() !== 'done') {
      <form class="tk-add" (submit)="$event.preventDefault(); add()">
        <app-i m="add" [s]="18" />
        <input #line class="tk-line" type="text" name="subject" placeholder="Add a task" aria-label="Add a task" aria-keyshortcuts="N" autocomplete="off" [value]="typed()" (input)="typed.set(line.value)" (keydown.escape)="typed.set(''); line.blur()" />
        <button type="button" class="chip" #db aria-haspopup="menu" [attr.aria-label]="'Due: ' + due().label" (click)="dm.toggle(db)"><app-i m="date" [s]="14" />{{ due().label }}</button>
        <app-pop #dm role="menu" align="right">
          @for (d of dues; track d.label) {<button type="button" role="menuitem" [class.on]="d === due()" (click)="picked.set(d); line.focus()">{{ d.label }}</button>}
        </app-pop>
        @if (typed().trim()) {<button type="submit" class="btn sm">Add</button>}
      </form>
    }

    @switch (load().state) {
      @case ('loading') {
        <ul class="card tk-list" role="status" aria-label="Loading">@for (r of [0, 1, 2, 3, 4]; track r) {<li class="tk-row"><span class="skel sq round"></span><span class="tk-t"><span class="skel" [style.width.%]="34 + r * 7"></span><span class="skel" [style.width.%]="20"></span></span></li>}</ul>
      }
      @case ('failed') {
        <app-state m="failed" tone="bad" [line]="said() || 'Tasks didn’t load.'"><button type="button" class="btn" (click)="read()"><app-i m="refresh" [s]="18" />Try again</button></app-state>
      }
      @case ('ready') {
        <!-- What is overdue is counted once, on its tab, in the late pill: a press on it shows them. -->
        @if (!tasks().length) {
          <app-state [m]="view() === 'done' ? 'done' : 'task'" [line]="empty()">
            @if (view() === 'today' && next(); as n) {<a class="btn primary" [routerLink]="['/o', 'task', n['id']]">Next: {{ n['subject'] }}, {{ when(n['due_date']).toLowerCase() }}</a>}
            @else if (view() === 'today' && !api.object('task')?.may?.create) {<a class="btn" routerLink="/calendar"><app-i m="calendar" [s]="18" />{{ t('tasks.open_calendar', 'Open the calendar') }}</a>}
          </app-state>
        } @else {
          <ul class="card tk-list" [class.byday]="byDay()">
            @for (t of tasks(); track t['id']; let i = $index) {
              @let day = byDay() && dayOf(t) !== dayOf(tasks()[i - 1]) ? dayOf(t) : '';
              <li class="tk-row" [class.isdone]="isDone(t)" [class.lit]="t['id'] === lit()" [class.first]="!!day">
                @if (byDay()) {<span class="tk-d">{{ day }}</span>}
                @if (mayChange(t)) {
                  <button type="button" class="tk-tick" [class.just]="ticked().includes(t['id'])" [attr.aria-label]="(isDone(t) ? 'Not done: ' : 'Done: ') + t['subject']" [attr.aria-pressed]="isDone(t)" (click)="toggle(t)"><app-task [done]="isDone(t)" /></button>
                } @else {
                  <span class="tk-tick"><app-task [done]="isDone(t)" /></span>
                }
                <span class="tk-t"><a class="s" [routerLink]="['/o', 'task', t['id']]">@if (kinds[t['type']]; as k) {<app-i [m]="k" [s]="14" class="tk-k" [attr.title]="t['type']" />} @else {<span class="tk-k0" aria-hidden="true"></span>}@for (w of whole(t['subject']); track $index) {@if ($odd) {<span class="nw">{{ w }}</span>} @else {{{ w }}}}</a></span>
                <span class="tk-a">
                  @if (t['what_id'] != null) {
                    <a class="rchip" [routerLink]="['/o', t['what_id.object'], t['what_id']]"><app-tile [object]="t['what_id.object']" size="xs" /><span>{{ t['what_id.name'] }}</span></a>
                    @if (amounts().get(t['what_id']); as a) {<span class="tk-amt" [title]="amountWord()"><i [style.inline-size.px]="4 + (a / most()) * 44" aria-hidden="true"></i>{{ api.money(a) }}</span>}
                  }
                </span>
                <span class="tk-w">@if (t['who_id'] != null && t['who_id.name'] !== t['what_id.name']) {<a class="who" [routerLink]="['/o', t['who_id.object'], t['who_id']]"><app-face [name]="t['who_id.name']" size="sm" />{{ t['who_id.name'] }}</a>}</span>
                <span class="tk-e">
                  @if (t['recurrence']) {<span class="tk-rep"><app-i m="repeats" [s]="16" />{{ repeats(t) }}</span>}
                  @if (t['due_date'] && !isDone(t) && daysTo(t['due_date']) < 0) {<app-late>{{ when(t['due_date']) }}</app-late>}
                  @if (whose() === 'team' && t['owner_id'] == null) {
                    <!-- With a team, nobody on it yet: its square, and Take. -->
                    @if (held().get(t['id']); as team) {<span class="tk-team"><app-face [name]="team" [team]="true" size="sm" aria-hidden="true" />{{ team }}</span>}
                    @if (mayChange(t) && !isDone(t)) {<button type="button" class="btn sm tk-take" (click)="take(t)">{{ tr('case.take', 'Take') }}</button>}
                  } @else if (whose() === 'team') {<app-face [name]="t['owner_id.name']" [yours]="t['owner_id'] === api.me()?.id && !isDone(t)" size="sm" />}
                </span>
              </li>
            }
            @if (more()) {<li><button type="button" class="tk-more" (click)="read(true)">More</button></li>}
          </ul>
        }
      }
    }
  `,
})
export class Tasks {
  protected readonly api = inject(Api);
  private readonly records = inject(RecordApi);
  private readonly sales = inject(SalesApi);
  private readonly router = inject(Router);
  private readonly toasts = inject(Toasts);
  protected readonly views = views;
  protected readonly t = t;
  /** The catalog's words inside a row, where t is the task. */
  protected readonly tr = t;
  /** How often it comes again, in words beside its loop: "Repeats weekly". */
  protected repeats(task: Rec) { return t('tasks.repeats', 'Repeats {every, lower}', { every: this.api.field('task', 'recurrence')?.values?.find(v => v.value === task['recurrence'])?.label ?? task['recurrence'] }); }
  protected readonly dues = dues;
  protected readonly when = when;
  protected readonly daysTo = daysTo;
  protected readonly plural = plural;

  /** The address says which: ?view=overdue, ?whose=team. */
  readonly viewParam = input<string>(undefined, { alias: 'view' });
  readonly whoseParam = input<string>(undefined, { alias: 'whose' });

  protected readonly load = signal<Load>({ state: 'loading' });
  protected readonly overdue = signal<number | undefined>(undefined);
  protected readonly typed = signal('');
  protected readonly picked = signal<(typeof dues)[number] | undefined>(undefined);
  /** Tasks ticked a moment ago, whose tick draws; and those held done while their toast can undo. */
  protected readonly ticked = signal<number[]>([]);
  private readonly holding = signal<Map<number, boolean>>(new Map());
  protected readonly lit = signal<number | undefined>(undefined);
  /** A task's kind, as the timeline draws it. */
  protected readonly kinds: Record<string, Meaning> = { Call: 'call', Email: 'mail', Meeting: 'meeting', Other: 'note' };
  /** A subject's words, a hyphened word apart, so a line never breaks at its hyphen. */
  protected whole(s: string) { return s.split(/(\S+-\S+)/); }
  private readonly line = viewChild<ElementRef<HTMLInputElement>>('line');
  private asked = 0;

  protected readonly view = computed<View>(() => (views.some(v => v.key === this.viewParam()) ? (this.viewParam() as View) : 'today'));
  protected readonly whose = computed(() => (this.whoseParam() === 'team' && this.team() ? 'team' : 'mine'));
  protected readonly team = computed(() => !this.api.cat()?.alone && !!this.api.me()?.teams?.length);
  /** Today keeps what was done under what is still to do; a task ticked here keeps its row, drawn done, until the person leaves, so Undo finds it where it was. */
  protected readonly tasks = computed(() => {
    const all = this.load().state === 'ready' ? (this.load() as { tasks: Rec[] }).tasks : [], sinks = (t: Rec) => +(this.isDone(t) && !this.stay.has(t['id']));
    return this.view() === 'today' ? [...all].sort((a, b) => sinks(a) - sinks(b)) : all;
  });
  private readonly stay = new Set<number>();
  protected readonly more = computed(() => (this.load().state === 'ready' ? (this.load() as { next?: string }).next : undefined));
  protected readonly said = computed(() => (this.load().state === 'failed' ? (this.load() as { said: string }).said : ''));
  protected readonly total = computed(() => this.tasks().length && ((this.load() as { total?: number }).total ?? 0));
  protected readonly done = computed(() => this.tasks().filter(t => this.isDone(t)).length);
  protected readonly due = computed(() => this.picked() ?? (this.view() === 'upcoming' ? dues[1] : dues[0]));
  protected readonly next = signal<Rec | undefined>(undefined);
  /** Upcoming and Done read down the days: each day is said once, at the start of its run, where a rail would stand. */
  protected readonly byDay = computed(() => this.view() === 'upcoming' || this.view() === 'done');
  protected dayOf(task: Rec | undefined) {
    if (!task) return undefined;
    const at = this.view() === 'done' ? task['completed_at'] : task['due_date'];
    return at ? when(isoDay(toDate(at))) : t('tasks.no_date', 'No date');
  }
  /** What the deals these tasks are about are worth, where the person may see it: a task's stakes at a glance, drawn as every list draws an amount. */
  protected readonly amounts = signal(new Map<number, number>());
  /** The team each task nobody has yet is with, by the task's id: My team's draws its square beside Take. */
  protected readonly held = signal(new Map<number, string>());
  protected readonly most = computed(() => Math.max(1, ...this.amounts().values()));
  protected readonly amountWord = computed(() => t('tasks.deal_amount', 'The deal’s amount'));
  protected readonly empty = computed(() => ({ today: 'Nothing due today.', overdue: 'Nothing overdue.', upcoming: 'Nothing coming up.', done: 'Nothing done yet.' })[this.view()]);

  constructor() {
    if (!this.api.browser) return;
    effect(() => {
      this.view();
      this.whose();
      // A tick draws where it was pressed; another view shows it drawn. One view's rows are never drawn as another's while it is read.
      untracked(() => { this.ticked.set([]); this.load.set({ state: 'loading' }); });
      if (this.api.cat()) untracked(() => this.read());
    });
    const stop = this.api.onChange(object => ['task', '*'].includes(object) && this.read());
    effect(onCleanup => onCleanup(() => stop()));
  }

  /** N starts a new task, from anywhere on the screen but a field. */
  @HostListener('document:keydown', ['$event'])
  protected key(e: KeyboardEvent) {
    const at = e.target as HTMLElement;
    if (e.key.toLowerCase() !== 'n' || e.metaKey || e.ctrlKey || e.altKey || at.closest('input, textarea, select, [contenteditable], [popover]')) return;
    e.preventDefault();
    this.line()?.nativeElement.focus();
  }

  protected go(q: Rec) {
    this.router.navigate([], { queryParams: q, queryParamsHandling: 'merge' });
  }

  async read(more = false) {
    const mine = ++this.asked, view = this.view(), whose = this.whose(), was = this.load();
    try {
      const [page, overdue] = await Promise.all([
        this.sales.tasks(view, whose, more ? this.more() : undefined),
        view === 'overdue' ? undefined : this.sales.tasks('overdue', whose),
      ]);
      // Nothing due today: the next step is the first task coming up.
      const next = view === 'today' && !page.records.length && !overdue?.records.length ? (await this.sales.tasks('upcoming', whose)).records.find(t => t['due_date']) : undefined;
      if (mine !== this.asked) return;
      this.next.set(next);
      const tasks = [...(more && was.state === 'ready' ? was.tasks : []), ...page.records];
      this.overdue.set(overdue ? (overdue.next ? 100 : overdue.records.length) : page.next ? 100 : tasks.length);
      this.load.set({ state: 'ready', tasks, next: page.next, total: page.total });
      const free = tasks.filter(t => whose === 'team' && t['owner_id'] == null && !this.held().has(t['id'])).map(t => t['id'] as number);
      if (free.length) {
        this.api.list('task', { scope: 'all', filters: [{ field: 'id', op: 'in', value: free }], fields: ['owner_team_id'], limit: 200 })
          .then(got => this.held.update(m => new Map([...m, ...got.records.filter(x => x['owner_team_id.name']).map(x => [x['id'], x['owner_team_id.name']] as [number, string])])), () => {});
      }
      const deals = [...new Set(tasks.filter(t => t['what_id.object'] === 'opportunity').map(t => t['what_id'] as number))].filter(id => !this.amounts().has(id));
      if (deals.length && this.api.field('opportunity', 'amount') && !this.api.object('opportunity')?.hidden.includes('amount')) {
        this.api.list('opportunity', { scope: 'all', filters: [{ field: 'id', op: 'in', value: deals }], fields: ['amount'], limit: 200 })
          .then(got => this.amounts.update(m => new Map([...m, ...got.records.filter(d => d['amount'] > 0).map(d => [d['id'], d['amount']] as [number, number])])), () => {});
      }
    } catch (e) {
      if (mine === this.asked) this.load.set({ state: 'failed', said: refusal(e).lines.map(l => l.text).join(' ') });
    }
  }

  private closed(t: Rec) { return !!t['completed_at'] || this.api.closed('task', t); }
  protected isDone(t: Rec) { return this.holding().get(t['id']) ?? this.closed(t); }
  protected mayChange(t: Rec) {
    const o = this.api.object('task'), f = this.api.field('task', 'status');
    return !!o && !!f && this.api.editable(o, f, t);
  }

  private hold(id: number, done: boolean | undefined) {
    this.holding.update(m => {
      const n = new Map(m);
      done === undefined ? n.delete(id) : n.set(id, done);
      return n;
    });
  }

  /**
   * Done in one tap: the tick draws at once and the toast holds the change back for a moment,
   * with Undo. A task already done is opened again at once.
   */
  protected async toggle(t: Rec) {
    const id = t['id'];
    if (this.isDone(t)) {
      if (this.holding().has(id)) return this.hold(id, undefined);
      this.hold(id, false);
      try {
        await this.api.change('task', id, { status: this.api.field('task', 'status')!.default_value ?? 'Not Started' }, { status: t['status'] });
      } catch (e) {
        this.toasts.show(refusal(e).lines.map(l => l.text).join(' '));
      }
      this.hold(id, undefined);
      return this.read();
    }
    this.stay.add(id);
    this.hold(id, true);
    this.ticked.update(ids => [...ids, id]);
    setTimeout(() => this.ticked.update(ids => ids.filter(x => x !== id)), 400);
    this.toasts.show(`Done: ${t['subject']}`, {
      undo: () => this.hold(id, undefined),
      commit: async () => {
        if (this.holding().get(id) !== true) return;
        try {
          await this.sales.complete(id);
        } finally {
          this.hold(id, undefined);
          this.read();
        }
      },
    });
  }

  /** A team's task taken: the person's at once, with Undo; someone a moment sooner is named. */
  protected async take(task: Rec) {
    const me = this.api.me()!.id;
    try {
      await this.records.take('task', task['id']);
      this.toasts.show(t('tasks.took', 'You took {subject}', { subject: task['subject'] }), {
        undo: async () => {
          await this.api.change('task', task['id'], { owner_id: null }, { owner_id: me }).catch(e => this.toasts.show(refusal(e).lines.map(l => l.text).join(' ')));
          this.read();
        },
      });
    } catch (e) {
      this.toasts.show(refusal(e).lines.map(l => l.text).join(' '));
    }
    await this.read();
  }

  protected async add() {
    const subject = this.typed().trim();
    if (!subject) return;
    const days = this.due().days, values: Rec = { subject };
    // What it says it is, it is: "Call the installer" is a call.
    const kind = { call: 'Call', email: 'Email', meet: 'Meeting' }[subject.split(/\s/)[0].toLowerCase()];
    if (kind && this.api.field('task', 'type')?.values?.some(v => v.value === kind)) values['type'] = kind;
    if (days !== null) values['due_date'] = today(days);
    this.typed.set('');
    try {
      const made = await this.sales.addTask(values);
      this.lit.set(made['id']);
      setTimeout(() => this.lit.set(undefined), 1200);
      const lands = days === null ? null : days === 0 ? 'today' : 'upcoming';
      if (lands && lands !== this.view()) this.toasts.show(`Added for ${this.due().label.toLowerCase()}`);
      this.picked.set(undefined);
      await this.read();
    } catch (e) {
      this.typed.set(subject);
      this.toasts.show(refusal(e).lines.map(l => l.text).join(' '));
    }
  }
}
