import { Component, ElementRef, computed, inject, signal, viewChild } from '@angular/core';
import { Api, refusal } from './base/api';
import { Typed } from './base/form/typed';
import { plural } from './plural';
import { Glyph, Info, Late, Share, Was } from './base/marks/marks';
import { Checked, SetupApi } from './base/setup/api';
import { CrmSetup, ScoreRule, Spread, banded, columns } from './crm/setup/api';
import { Condition } from './base/flows/condition';
import { Word, Words, condition } from './base/flows/words';
import { insertable } from './base/setup/rules';
import { Toasts } from './ui';

const did: Record<string, string> = { joined_campaign: 'Joins a campaign', submitted_form: 'Sends a form', had_activity: 'Has a call, a note or a meeting', replied: 'Replies to mail', booked: 'Has had a meeting' };
const by = 5;

/**
 * Lead scoring, as a picture: how the company's leads fall across scores, a column every
 * five points; where Warm and Hot begin, each a line dragged on the picture (or moved with
 * the arrow keys); and each rule as a line with how many leads it touches. The picture is
 * worked out from what is on the page, saved or not, so an Admin sees what a change would do
 * before making it.
 */
@Component({
  selector: 'app-setup-scoring',
  imports: [Condition, Glyph, Info, Late, Share, Typed, Was, Words],
  template: `
    <header class="su-head"><h1>Lead scoring</h1><app-info text="A lead’s score is the sum of the points of every rule it meets. A field rule is said in words, like Lead source is Web; an activity counts each time it happens. Nothing changes until you save." /></header>
    @if (failed()) {
      <div class="state" role="alert"><span class="lg"><app-i m="failed" [s]="24" /></span><h2>Scoring didn’t load</h2><p>{{ failed() }}</p><button type="button" class="btn" (click)="load()"><app-i m="refresh" [s]="18" />Try again</button></div>
    } @else if (!rules()) {
      <div class="card sc-pic" role="status" aria-label="Loading"><div class="sc-bands">@for (b of [0, 1, 2]; track b) {<span class="skel" style="width:72px;height:22px"></span>}</div><div class="sc-chart bone">@for (h of [100, 30, 48, 22, 14, 30, 10, 18, 6, 10, 4, 8]; track $index) {<i class="skel" [style.height.%]="h"></i>}</div></div>
    } @else if (!rules()!.length && !saved()!.length) {
      <div class="state"><span class="lg"><app-i m="chart-bars" [s]="24" /></span><h2>No scoring yet</h2><p>Give points for what a lead is and does, and the hottest rise to the top.</p>
        <div class="state-a"><button type="button" class="btn primary" (click)="add(false)"><app-i m="add" [s]="16" />For a field</button><button type="button" class="btn" (click)="add(true)"><app-i m="add" [s]="16" />For an activity</button></div></div>
    } @else {
      <section class="card sc-pic" aria-label="How the leads score">
        <div class="sc-bands">
          @for (b of bandList(); track b.name) {
            <p [class]="b.name"><i></i><b>@if (was() && b.was !== b.n) {<app-was [old]="'' + b.was">{{ b.n }}</app-was>} @else {{{ b.n }}}</b>&ngsp;<span>{{ b.name }}</span></p>
          }
          <span class="grow"></span>
          @if (spread(); as s) {<span class="meta">{{ plural(s.records, 'lead') }}@if (s.sampled) {, the first read}</span>}
        </div>
        <div class="sc-chart" #chart [class.wait]="reading()">
          <div class="sc-cols" role="img" [attr.aria-label]="'Leads by score: ' + bands().cold + ' cold, ' + bands().warm + ' warm, ' + bands().hot + ' hot'">
            @for (c of cols(); track $index) {<span [class]="c.band" [title]="($last ? c.from + ' and over' : c.from + ' to ' + (c.from + 4)) + ': ' + c.n">@if (c.n) {<small>{{ c.n }}</small>}<i [style.height.%]="c.h"></i></span>}
          </div>
          @for (t of [['warm', warm()], ['hot', hot()]]; track t[0]) {
            <button type="button" [class]="'sc-line ' + t[0]" role="slider" [style.left.%]="(+t[1] / top()) * 100" [style.--at]="(+t[1] / top()) * 100" [attr.aria-label]="(t[0] === 'warm' ? 'Warm' : 'Hot') + ' begins at'" [attr.aria-valuenow]="t[1]" aria-valuemin="1" [attr.aria-valuemax]="top()"
              (pointerdown)="grab($event, $any(t[0]))" (keydown)="nudge($event, $any(t[0]))"><span>{{ t[0] === 'warm' ? 'Warm' : 'Hot' }} from {{ t[1] }}</span></button>
          }
          <div class="sc-axis" aria-hidden="true">@for (x of ticks(); track x) {<span [style.left.%]="(x / top()) * 100">{{ x }}{{ $last && over() ? '+' : '' }}</span>}</div>
        </div>
        <p class="meta sc-how">Drag the two lines to say where Warm and Hot begin.</p>
      </section>

      <ul class="sheet score" aria-label="Rules">
        @for (r of rules(); track $index; let i = $index) {
          <li [class.off]="!r.is_active" [class.open]="editing() === i || checks()[i]?.error">
            <label class="pts"><span aria-hidden="true">{{ r.points < 0 ? '' : '+' }}</span><input type="number" step="5" [typed]="r.points" [attr.aria-label]="'Points for ' + (r.name || 'this rule')" (input)="edit(i, { points: +$any($event.target).value })" /></label>
            @if (editing() === i || checks()[i]?.error) {
              <div class="sc-b">
                <textarea class="sc-n" rows="1" [value]="r.name" [placeholder]="auto(r) || 'Name it'" [attr.aria-label]="'Name of ' + (r.name || auto(r) || 'this rule')" (keydown.enter)="$event.preventDefault()" (input)="edit(i, { name: $any($event.target).value })"></textarea>
                @if (r.activity !== null) {
                  <select class="sc-a" [attr.aria-label]="'What ' + (r.name || 'this rule') + ' counts'" (change)="edit(i, { activity: $any($event.target).value })">@for (a of activities(); track a) {<option [value]="a" [selected]="a === r.activity">{{ did[a] ?? a }}</option>}</select>
                } @else {
                  <app-condition [inputId]="'sc' + i" [rows]="1" [object]="lead()!" [label]="'When ' + (r.name || 'this rule') + ' counts'" [value]="r.criteria ?? ''" (valueChange)="edit(i, { criteria: $event }); check(i, $event)" [fields]="fields()" [error]="checks()[i]?.error" [pos]="checks()[i]?.pos" />
                }
              </div>
            } @else {
              <button type="button" class="sc-s" [attr.aria-label]="'Change ' + (r.name || auto(r))" [title]="r.criteria ?? ''" (click)="editing.set(i)"><b>{{ r.name || auto(r) }}</b>@if (r.activity !== null) {<span class="meta">{{ did[r.activity] ?? r.activity }}</span>} @else {<app-words class="rl-c" [words]="said(r.criteria ?? '')" />}</button>
            }
            <span class="sc-t" [title]="'How many leads it gives points to'">@if (spread(); as s) {<app-share [p]="s.records ? ((s.touches[i] ?? 0) / s.records) * 100 : 0" /><span class="meta">{{ plural(s.touches[i] ?? 0, 'lead') }}</span>}</span>
            <input type="checkbox" role="switch" class="swi" [checked]="r.is_active" [attr.aria-label]="(r.name || 'This rule') + ' is on'" (change)="edit(i, { is_active: $any($event.target).checked })" />
            <button type="button" class="btn quiet sm icon" [attr.aria-label]="'Remove ' + (r.name || 'this rule')" (click)="remove(i)"><app-i m="close" [s]="14" [b]="true" /></button>
          </li>
        }
      </ul>
      <div class="sc-add"><button type="button" class="btn sm" [class.primary]="!dirty()" (click)="add(false)"><app-i m="add" [s]="16" />For a field</button><button type="button" class="btn sm" (click)="add(true)"><app-i m="add" [s]="16" />For an activity</button></div>
      @if (dirty()) {
        <div class="savebar" role="status">@if (problem()) {<span class="form-error"><app-i m="late" [s]="16" />{{ problem() }}</span>} @else if (wrong() !== undefined) {<app-late>{{ named()[wrong()!].name || 'A rule' }} can’t be read yet</app-late>} @else {<span class="meta">Not saved</span>}
          <button type="button" class="btn quiet" (click)="undo()">Undo</button><button type="button" class="btn" [class.primary]="wrong() === undefined" [disabled]="wrong() !== undefined" [title]="wrong() !== undefined ? 'Put ' + (named()[wrong()!].name || 'that rule') + ' right first' : ''" (click)="save()">Save</button></div>
      }
    }
  `,
})
export class SetupScoring {
  private readonly api = inject(Api);
  private readonly setup = inject(SetupApi);
  private readonly own = inject(CrmSetup);
  private readonly toasts = inject(Toasts);
  private readonly chart = viewChild<ElementRef<HTMLElement>>('chart');
  protected readonly did = did;
  protected readonly plural = plural;
  protected readonly rules = signal<ScoreRule[] | undefined>(undefined);
  protected readonly saved = signal<ScoreRule[] | undefined>(undefined);
  protected readonly warm = signal(40);
  protected readonly hot = signal(70);
  private readonly savedBands = signal<[number, number]>([40, 70]);
  protected readonly spread = signal<Spread | undefined>(undefined);
  /** The spread under the saved rules: what the page is compared with while it differs. */
  private readonly before = signal<Spread | undefined>(undefined);
  protected readonly checks = signal<Record<number, Checked>>({});
  /** The rule open to change; every other is its sentence. */
  protected readonly editing = signal(-1);
  protected readonly reading = signal(false);
  protected readonly activities = signal<string[]>([]);
  protected readonly failed = signal('');
  protected readonly problem = signal('');
  private asked = 0;

  protected readonly dirty = computed(() => JSON.stringify(this.rules()) !== JSON.stringify(this.saved()) || this.warm() !== this.savedBands()[0] || this.hot() !== this.savedBands()[1]);
  protected readonly lead = computed(() => this.api.object('lead'));
  protected readonly fields = computed(() => (this.lead() ? insertable(this.lead()!) : []));
  /** The first rule whose condition the server can't read: Save waits for it. */
  protected readonly wrong = computed(() => {
    const at = Object.entries(this.checks()).find(([i, c]) => c.error && this.rules()?.[+i]?.activity === null);
    return at ? +at[0] : undefined;
  });
  /** The scores drawn: to 100, or past Hot; a lead scoring more stands in the last column. */
  protected readonly top = computed(() => Math.ceil(Math.max(100, this.hot() + 10) / 10) * 10);
  protected readonly over = computed(() => (this.spread()?.scores.at(-1)?.[0] ?? 0) >= this.top());
  protected readonly ticks = computed(() => Array.from({ length: this.top() / 20 + 1 }, (_, i) => i * 20));
  protected readonly bands = computed(() => (this.spread() ? banded(this.spread()!, this.warm(), this.hot()) : { cold: 0, warm: 0, hot: 0 }));
  protected readonly was = computed(() => (this.dirty() && this.before() ? banded(this.before()!, ...this.savedBands()) : undefined));
  protected readonly bandList = computed(() => (['hot', 'warm', 'cold'] as const).map(name => ({ name, n: this.bands()[name], was: this.was()?.[name] })));
  /** A column every five points, its height by the square root of its leads so one tall column does not flatten the rest; its count stands on it. */
  protected readonly cols = computed(() => {
    const s = this.spread();
    if (!s) return [];
    const all = columns(s, by, this.top() - by), most = Math.sqrt(Math.max(1, ...all));
    return all.map((n, i) => ({ n, from: i * by, h: n ? Math.max(4, (Math.sqrt(n) / most) * 100) : 0, band: i * by >= this.hot() ? 'hot' : i * by >= this.warm() ? 'warm' : 'cold' }));
  });

  constructor() {
    if (this.api.browser) this.load();
  }

  protected async load() {
    this.failed.set('');
    try {
      const s = await this.own.scoring();
      this.activities.set(s.activities);
      this.saved.set(s.rules);
      this.rules.set(structuredClone(s.rules));
      this.warm.set(s.warm);
      this.hot.set(s.hot);
      this.savedBands.set([s.warm, s.hot]);
      this.checks.set({});
      this.editing.set(-1);
      const spread = await this.own.spread(s.rules);
      this.before.set(spread);
      this.spread.set(spread);
    } catch (e) {
      this.failed.set(refusal(e).lines[0].text);
    }
  }

  protected said(text: string): Word[] { return text.trim() ? condition(this.api, 'lead', text) : [{ k: 'need', v: 'a condition' } as Word]; }
  /** What a rule is called while it has no name: its own condition, or what it counts. */
  protected auto(r: ScoreRule) {
    if (r.activity !== null) return did[r.activity] ?? '';
    const words = r.criteria?.trim() ? condition(this.api, 'lead', r.criteria) : [];
    return words.some(w => w.k === 'code') ? '' : words.map(w => w.v).join(' ');
  }
  protected named() { return this.rules()!.map(r => ({ ...r, name: r.name.trim() || this.auto(r) })); }

  protected edit(i: number, patch: Partial<ScoreRule>) {
    this.rules.update(r => r!.map((x, j) => (j === i ? { ...x, ...patch } : x)));
    this.again();
  }
  protected add(activity: boolean) {
    this.rules.update(r => [...r!, { name: '', criteria: activity ? null : '', activity: activity ? this.activities()[0] : null, points: 10, is_active: true }]);
    this.editing.set(this.rules()!.length - 1);
    this.again();
    setTimeout(() => [...document.querySelectorAll<HTMLElement>('.score .sc-n')].at(-1)?.focus());
  }
  protected remove(i: number) {
    this.editing.set(-1);
    this.rules.update(r => r!.filter((_, j) => j !== i));
    this.checks.set({});
    this.again();
  }
  protected undo() {
    this.editing.set(-1);
    this.rules.set(structuredClone(this.saved()));
    this.warm.set(this.savedBands()[0]);
    this.hot.set(this.savedBands()[1]);
    this.checks.set({});
    this.spread.set(this.before());
    this.problem.set('');
  }

  /** The picture, worked out again from the rules as they stand on the page; a rule not finished yet counts for nothing. */
  private again() {
    this.problem.set('');
    const n = ++this.asked;
    this.reading.set(true);
    setTimeout(async () => {
      if (n !== this.asked) return;
      const rules = this.named().map(r => (r.name && (r.activity !== null || r.criteria?.trim()) ? r : { ...r, name: r.name || '-', criteria: r.activity === null ? '1 = 2' : null }));
      const got = await this.own.spread(rules).catch(() => undefined);
      if (n !== this.asked) return;
      if (got) this.spread.set(got);
      this.reading.set(false);
    }, 300);
  }
  /** A condition, read by the server as it is typed. */
  protected check(i: number, text: string) {
    setTimeout(async () => {
      if (this.rules()?.[i]?.criteria !== text) return;
      const c = text.trim() ? await this.setup.check('lead', text, 'checkbox').catch(e => ({ error: refusal(e).lines[0].text })) : {};
      if (this.rules()?.[i]?.criteria !== text) return;
      this.checks.update(all => ({ ...all, [i]: c }));
      // What is wrong stands clear of the bar pinned at the foot of the screen.
      if ((c as Checked).error) setTimeout(() => document.querySelectorAll('.score > li')[i]?.querySelector('app-late, .fx-says')?.scrollIntoView({ block: 'nearest' }));
    }, 250);
  }

  // ---- Where Warm and Hot begin: a line dragged along the scores, or moved by the arrow keys.
  private move(which: 'warm' | 'hot', to: number) {
    if (which === 'warm') this.warm.set(Math.max(1, Math.min(this.hot() - 1, to)));
    else this.hot.set(Math.max(this.warm() + 1, Math.min(this.top(), to)));
    this.problem.set('');
  }
  protected grab(e: PointerEvent, which: 'warm' | 'hot') {
    const line = e.currentTarget as HTMLElement, box = this.chart()!.nativeElement.getBoundingClientRect(), top = this.top();
    line.setPointerCapture(e.pointerId);
    const drag = (m: PointerEvent) => this.move(which, Math.round(((m.clientX - box.left) / box.width) * top));
    const drop = () => { line.removeEventListener('pointermove', drag); line.removeEventListener('pointerup', drop); line.removeEventListener('pointercancel', drop); };
    line.addEventListener('pointermove', drag);
    line.addEventListener('pointerup', drop);
    line.addEventListener('pointercancel', drop);
    e.preventDefault();
    line.focus();
  }
  protected nudge(e: KeyboardEvent, which: 'warm' | 'hot') {
    const by = e.key === 'ArrowLeft' || e.key === 'ArrowDown' ? -1 : e.key === 'ArrowRight' || e.key === 'ArrowUp' ? 1 : 0;
    if (!by) return;
    e.preventDefault();
    this.move(which, (which === 'warm' ? this.warm() : this.hot()) + by * (e.shiftKey ? 5 : 1));
  }

  protected async save() {
    try {
      await this.own.saveScoring(this.named(), this.warm(), this.hot());
      await this.load();
      this.toasts.show('Saved. Every score is being worked out again');
    } catch (e) {
      this.problem.set(refusal(e).lines[0].text);
    }
  }
}
