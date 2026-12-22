import { Component, DestroyRef, ElementRef, computed, effect, inject, input, signal, untracked, viewChild } from '@angular/core';
import { Router, RouterLink } from '@angular/router';
import { Toasts } from '../../ui';
import { Api, Hit, refusal } from '../api';
import { brief, list, since } from '../format';
import { Lookup } from '../form/input';
import { bold, parts, t } from '../i18n';
import { Glyph, Info, Late, Phrase } from '../marks/marks';
import { Flow, FlowVersion, Run, SetupApi } from '../setup/api';
import { startOn } from '../setup/kind';
import { FlowDraft, clean } from './draft';
import { FlowLog } from './log';
import { FlowPicks } from './picks';
import { FlowRail } from './rail';
import { vowel } from './words';

@Component({
  selector: 'app-setup-flow',
  imports: [FlowLog, FlowRail, Glyph, Info, Late, Lookup, Phrase, RouterLink],
  providers: [FlowDraft],
  template: `
    <a class="back" routerLink="/setup/flows"><app-i m="back" [s]="14" [b]="true" />{{ t('move.setup.flow', 'Flows') }}</a>
    @if (failed()) {
      <div class="state" role="alert"><span class="lg"><app-i m="failed" [s]="24" /></span><h2>{{ t('flow.page.failed', 'The flow didn’t load') }}</h2><p>{{ failed() }}</p><div class="state-a"><button type="button" class="btn" (click)="load()"><app-i m="refresh" [s]="18" />{{ t('common.try_again', 'Try again') }}</button><a class="btn quiet" routerLink="/setup/flows">{{ t('flow.page.all', 'All flows') }}</a></div></div>
    } @else if (!draft.spec()) {
      <div class="fw" role="status" [attr.aria-label]="t('common.loading', 'Loading')"><div><span class="skel" style="width:260px;height:26px;margin-bottom:28px"></span><ol class="fw-rail">@for (r of [0, 1, 2, 3]; track r) {<li class="fw-step"><span class="fw-node"></span><div class="fw-card bone"><span class="skel" style="width:44px"></span><span class="skel" [style.width.%]="30 + r * 9"></span></div></li>}</ol></div></div>
    } @else {
      @let s = draft.spec()!;
      @let f = flow();
      <header class="fw-head">
        <div class="fw-ht" #ht>
          <input class="fw-name" [value]="s.name" [placeholder]="t('flow.page.name_it', 'Name the flow')" [attr.aria-label]="t('flow.page.name', 'Flow name')" [class.invalid]="!!draft.said()['name']" (input)="draft.edit({ name: $any($event.target).value })" />
          <p class="fw-state">
            @if (f) {
              <label class="pp-on" [title]="blocked() && !f.is_active ? blocked() : ''"><input type="checkbox" role="switch" class="swi" [checked]="f.is_active" [disabled]="!f.is_active && (!!blocked() || dirty())" [attr.aria-label]="t('pipelines.on', 'On')" (change)="turn($any($event.target).checked)" /><span>{{ f.is_active ? t('pipelines.on', 'On') : t('pipelines.off', 'Off') }}</span></label>
              @if (f.is_active && f.live_version) {<span class="meta">{{ t('flow.page.version', 'Version {n}', { n: f.live_version }) }}</span>}
              @if (f.failed_last_day) {<app-late>{{ t('flow.page.failed_day', '{n, plural, one {# run} other {# runs}} failed in the last day', { n: f.failed_last_day }) }}</app-late>}
              @if (f.waiting_runs) {<span class="meta">{{ t('flow.page.waiting', '{n, number} waiting', { n: f.waiting_runs }) }}</span>}
              @if (f.last_run_at) {<span class="meta">{{ t('flow.page.last_ran', 'Last ran {when}', { when: since(f.last_run_at) }) }}</span>}
            } @else {
              <span class="meta">{{ t('flow.page.unsaved', 'Not saved yet') }}</span>
            }
            @if (picks().access) {<button type="button" class="fw-as" [class.on]="draft.open() === 'terms'" (click)="tab.set('steps'); draft.toggle('terms')"><app-i m="owner" [s]="14" />{{ actsAs() }}</button>}
            @if (draft.said()['name']; as e) {<app-late>{{ e.text }}</app-late>}
          </p>
        </div>
        <span class="grow"></span>
        <div class="fw-acts">
          <a class="fw-pin only-phone" [class.gone]="!headGone()" routerLink="/setup/flows" [attr.aria-label]="t('flow.page.back', 'Back to Flows')"><app-i m="back" [s]="16" [b]="true" /><b>{{ s.name || t('flows.new', 'New flow') }}</b><span class="meta">{{ f ? (f.is_active ? t('pipelines.on', 'On') : t('pipelines.off', 'Off')) : t('flow.page.unsaved', 'Not saved yet') }}</span></a>
          @if (s.object) {<button type="button" class="btn" [class.on]="trying()" [attr.aria-pressed]="trying()" (click)="trying.set(!trying()); draft.tried.set(undefined); quiet()">{{ t('flow.page.try', 'Try it') }}</button>}
          <button type="button" class="btn" [class.primary]="dirty() && !wrong()" [disabled]="!dirty() || busy()" [title]="wrong()" (click)="save()">{{ t('common.save', 'Save') }}</button>
        </div>
      </header>

      @if (f && waits(); as v) {
        <section class="fw-ver" [class.stop]="!!v.problems?.length || !!draft.unfinished().length" [attr.aria-label]="t('flow.page.saved', 'The saved version')">
          <p><app-phrase [of]="parts('flow.page.not_running', '{version} is saved and not running.{live, plural, =0 {} other { Version # still is.}}', { version: bold(t('flow.page.version', 'Version {n}', { n: v.number })), live: f.is_active ? f.live_version ?? 0 : 0 })" /></p>
          @if (v.problems?.length || draft.unfinished().length) {<ul>@for (p of v.problems ?? []; track p) {<li><app-i m="blocks" [s]="16" />{{ p }}</li>}@for (u of draft.unfinished(); track u.at) {<li><app-i m="blocks" [s]="16" /><button type="button" class="fw-fix" (click)="draft.open.set(u.at)">{{ u.text }}</button></li>}</ul>}
          @else {<button type="button" class="btn" [class.primary]="!dirty()" [disabled]="dirty() || busy()" [title]="dirty() ? t('flow.page.save_first', 'Save first') : ''" (click)="turn(true)">{{ t('flow.page.run_version', '{on, select, yes {Run version {n}} other {Switch it on}}', { on: f.is_active ? 'yes' : 'no', n: v.number }) }}</button>}
        </section>
      }
      @if (switchSaid()) {<p class="form-error" role="alert"><app-i m="late" [s]="18" />{{ switchSaid() }}</p>}

      @if (f) {
        <nav class="views fw-tabs" [attr.aria-label]="t('flow.page.flow', 'Flow')">@for (x of tabs; track x[0]) {<a [class.on]="tab() === x[0]" [attr.aria-current]="tab() === x[0] ? 'page' : null" (click)="tab.set(x[0])" tabindex="0" (keydown.enter)="tab.set(x[0])">{{ x[1] }}</a>}</nav>
      }

      <div class="fw" [class.runs]="tab() === 'runs'" [class.beside]="tab() === 'steps' && draft.open() !== null">
        <div class="fw-main">
          @if (trying()) {
            <section class="fw-try" [attr.aria-label]="t('flow.page.try', 'Try it')">
              <label [for]="'fw-try'">{{ t('flow.page.try_on', 'Try it on {vowel, select, yes {an} other {a}} {object}', { vowel: vowel(draft.object()!.label), object: draft.object()!.label.toLowerCase() }) }}</label><app-info [text]="t('flow.page.try_about', 'What each step would do to this record as it is now. Nothing is written, sent or asked.')" />
              <app-lookup for="fw-try" [object]="s.object!" [id]="sample()?.id ?? null" [name]="sample()?.name ?? null" (picked)="tryOn($event)" />
              @if (triedSaid()) {<app-late>{{ triedSaid() }}</app-late>} @else if (draft.tried() && !draft.tried()!.length) {<span class="meta">{{ t('flow.page.no_steps', 'It has no steps to try.') }}</span>}
            </section>
          }
          <app-flow-rail />
        </div>
        @if (f) {<app-flow-log [flow]="f.id" [version]="latest()?.number ?? 0" [act]="act() === 'fix'" (fix)="fix($event)" />}
        <div class="fw-side" #side aria-hidden="true"></div>
      </div>
    }
  `,
})
export class SetupFlow {
  readonly id = input('');
  readonly tabName = input('', { alias: 'tab' });
  readonly step = input('');

  protected readonly draft = inject(FlowDraft);
  protected readonly api = inject(Api);
  private readonly setup = inject(SetupApi);
  private readonly picking = inject(FlowPicks);
  private readonly router = inject(Router);
  private readonly toasts = inject(Toasts);
  protected readonly t = t;
  protected readonly parts = parts;
  protected readonly bold = bold;
  protected readonly vowel = vowel;
  protected readonly since = since;
  protected readonly picks = this.picking.picks;
  protected readonly tabs: ['steps' | 'runs', string][] = [['steps', t('flow.page.flow', 'Flow')], ['runs', t('flow.page.log', 'Log')]];

  protected readonly flow = signal<Flow | undefined>(undefined);
  protected readonly failed = signal('');
  protected readonly switchSaid = signal('');
  protected readonly busy = signal(false);
  protected readonly tab = signal<'steps' | 'runs'>('steps');
  protected readonly trying = signal(false);
  protected readonly sample = signal<Hit | undefined>(undefined);
  protected readonly triedSaid = signal('');

  protected readonly latest = computed<FlowVersion | undefined>(() => this.flow()?.versions?.[0]);
  private readonly savedSpec = computed(() => (this.latest() ? canon(clean(this.latest()!)) : ''));
  protected readonly dirty = computed(() => !!this.draft.spec() && canon(clean(this.draft.spec()!)) !== this.savedSpec());
  protected readonly waits = computed(() => {
    const f = this.flow(), v = this.latest();
    return f && v && (!f.is_active || f.live_version !== v.number) ? v : undefined;
  });
  protected readonly blocked = computed(() => this.latest()?.problems?.[0] ?? '');
  protected readonly wrong = computed(() => Object.values(this.draft.said())[0]?.text ?? this.draft.unfinished()[0]?.text ?? '');
  private readonly log = viewChild(FlowLog);
  protected readonly act = computed(() => (this.dirty() ? 'save' : this.waits() && !this.waits()!.problems?.length ? 'switch' : this.log()?.first() ? 'fix' : ''));
  protected readonly actsAs = computed(() => {
    const s = this.draft.spec()!, titles = (s.roles ?? []).map(r => this.picks().access?.roles.find(x => x.name === r)?.title ?? r);
    return s.as_person ? t('flow.terms.as_person', 'As whoever set it off') : titles.length ? t('flow.terms.as_roles', 'As {roles}', { roles: list(titles) }) : t('flow.terms.as_admin', 'As an Admin');
  });
  private readonly head = viewChild<ElementRef<HTMLElement>>('ht');
  private readonly side = viewChild<ElementRef<HTMLElement>>('side');
  protected readonly headGone = signal(false);
  protected quiet() { for (const x of this.toasts.shown()) if (!x.undo) this.toasts.end(x, false); }

  constructor() {
    const ready = computed(() => !!this.api.cat());
    effect(() => {
      this.id();
      if (this.api.browser && ready()) untracked(() => this.load());
    });
    effect(() => {
      if (this.tabName() === 'runs') this.tab.set('runs');
    });
    effect(() => {
      const r = this.log()?.first();
      this.draft.failure.set(r && r.version === this.latest()?.number && !this.dirty() ? r : undefined);
    });
    effect(onCleanup => {
      const el = this.head()?.nativeElement;
      if (!el) return;
      const seen = new IntersectionObserver(([e]) => this.headGone.set(!e.isIntersecting), { rootMargin: '-120px 0px 0px 0px' });
      seen.observe(el);
      onCleanup(() => seen.disconnect());
    });
    effect(onCleanup => {
      const el = this.side()?.nativeElement;
      this.draft.open();
      this.tab();
      if (!el) return;
      const place = () => {
        const at = el.getBoundingClientRect(), box = el.parentElement!.style;
        box.setProperty('--side-l', `${at.left}px`);
        box.setProperty('--side-w', `${at.width}px`);
        box.setProperty('--side-t', `${Math.max(at.top, (document.querySelector('.top')?.getBoundingClientRect().bottom ?? 0) + 12)}px`);
      };
      requestAnimationFrame(place);
      addEventListener('scroll', place, { passive: true });
      addEventListener('resize', place);
      onCleanup(() => { removeEventListener('scroll', place); removeEventListener('resize', place); });
    });
    if (this.api.browser) {
      let soon: ReturnType<typeof setTimeout> | undefined;
      const stop = this.api.onChange(() => {
        clearTimeout(soon);
        soon = setTimeout(() => this.flow() && this.refresh(), 600);
      });
      inject(DestroyRef).onDestroy(() => { stop(); clearTimeout(soon); });
    }
  }

  protected async load() {
    this.failed.set('');
    this.draft.said.set({});
    this.picking.load();
    if (this.id() === 'new' || !this.id()) {
      this.flow.set(undefined);
      const objects = (this.api.cat()?.objects ?? []).filter(o => o.kind === 'record');
      this.draft.spec.set({ name: '', object: startOn('flow', objects)?.name, trigger: 'made', trigger_detail: {}, criteria: '', steps: [], alone: true });
      this.draft.open.set(null);
      return;
    }
    try {
      this.took(await this.setup.flow(+this.id()));
      if (this.step()) this.draft.open.set(+this.step());
    } catch (e) {
      this.failed.set(refusal(e).lines[0].text);
    }
  }
  private took(f: Flow) {
    this.flow.set(f);
    this.draft.spec.set(structuredClone(clean(f.versions![0])));
  }
  private async refresh() {
    const f = await this.setup.flow(this.flow()!.id).catch(() => undefined);
    if (f) this.flow.set(f);
    this.log()?.load();
  }
  private refused(e: unknown) {
    this.switchSaid.set(this.draft.refused(e));
    this.tab.set('steps');
  }

  protected async save() {
    this.busy.set(true);
    this.switchSaid.set('');
    try {
      const f = await this.setup.saveFlow(clean({ ...this.draft.spec()!, id: this.flow()?.id }));
      const made = !this.flow();
      this.took(f);
      this.draft.said.set({});
      this.draft.open.set(null);
      this.quiet();
      this.log()?.load();
      if (made) this.router.navigate(['/setup', 'flows', f.id], { replaceUrl: true });
    } catch (e) {
      this.refused(e);
    } finally {
      this.busy.set(false);
    }
  }
  protected async turn(on: boolean) {
    this.busy.set(true);
    this.switchSaid.set('');
    try {
      const f = await this.setup.switchFlow(this.flow()!.id, on);
      this.flow.set(f);
      this.log()?.load();
      this.toasts.show(t('flow.page.turned', '“{name}” {on, select, yes {is on, running version {n}} other {is off}}', { name: brief(f.name), on: on ? 'yes' : 'no', n: f.live_version }));
    } catch (e) {
      this.flow.update(f => ({ ...f! }));
      this.refused(e);
      if (!Object.keys(this.draft.said()).length) this.switchSaid.set(refusal(e).lines.map(l => l.text).join(' '));
    } finally {
      this.busy.set(false);
    }
  }

  protected async tryOn(hit: Hit | null) {
    this.sample.set(hit ?? undefined);
    this.draft.tried.set(undefined);
    this.triedSaid.set('');
    this.quiet();
    if (!hit) return;
    try {
      this.draft.tried.set(await this.setup.tryFlow(clean(this.draft.spec()!), hit.id));
      this.draft.said.set({});
    } catch (e) {
      this.refused(e);
      this.triedSaid.set(Object.keys(this.draft.said()).length ? t('flow.page.cant_try', 'It can’t be tried until what is marked is put right.') : refusal(e).lines[0].text);
    }
  }

  protected fix(r: Run) {
    this.tab.set('steps');
    this.draft.way.set(0);
    this.draft.open.set(r.next_step);
    setTimeout(() => document.querySelectorAll<HTMLElement>('.fw-rail .fw-open')[r.next_step]?.scrollIntoView({ block: 'center', behavior: 'smooth' }));
  }
}

function canon(v: unknown): string {
  return JSON.stringify(v, (_, x) => (x && typeof x === 'object' && !Array.isArray(x) ? Object.fromEntries(Object.entries(x).sort(([a], [b]) => a.localeCompare(b))) : x));
}
