import { Component, DestroyRef, ElementRef, computed, effect, inject, input, signal, untracked, viewChild } from '@angular/core';
import { Router, RouterLink } from '@angular/router';
import { Dialog, Toasts } from '../../ui';
import { Api, Hit, refusal } from '../api';
import { Leaving } from '../leaving';
import { brief, list, since } from '../format';
import { Lookup } from '../form/input';
import { bold, parts, t } from '../i18n';
import { Glyph, Info, Late, Phrase } from '../marks/marks';
import { Pop } from '../marks/pop';
import { Flow, FlowSpec, FlowVersion, Run, SetupApi } from '../setup/api';
import { startOn } from '../setup/kind';
import { FlowDraft, clean } from './draft';
import { FlowLabels } from './labels';
import { FlowLog } from './log';
import { own } from './kinds';
import { FlowPicks } from './picks';
import { FlowPlace } from './place';
import { FlowRail } from './rail';
import { vowel } from './words';

@Component({
  selector: 'app-setup-flow',
  imports: [Dialog, FlowLabels, FlowLog, FlowRail, Glyph, Info, Late, Lookup, Phrase, Pop, RouterLink],
  providers: [FlowDraft],
  template: `
    <a class="back" [routerLink]="place.root()"><app-i m="back" [s]="14" [b]="true" />{{ t('move.setup.flow', 'Flows') }}</a>
    <h1 class="sr-only">{{ t('setup.page.flow', 'Flow') }}</h1>
    @if (failed()) {
      <div class="state" role="alert"><span class="lg"><app-i m="failed" [s]="24" /></span><h2>{{ t('flow.page.failed', 'The flow didn’t load') }}</h2><p>{{ failed() }}</p><div class="state-a"><button type="button" class="btn" (click)="load()"><app-i m="refresh" [s]="18" />{{ t('common.try_again', 'Try again') }}</button><a class="btn quiet" [routerLink]="place.root()">{{ t('flow.page.all', 'All flows') }}</a></div></div>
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
              <label class="pp-on" [title]="blocked() && !f.is_active ? blocked() : ''"><input type="checkbox" role="switch" class="swi" [checked]="f.is_active" [disabled]="!f.is_active && (!!blocked() || dirty() || !f.may_change)" [attr.aria-label]="t('pipelines.on', 'On')" (change)="turn($any($event.target).checked)" /><span>{{ f.is_active ? t('pipelines.on', 'On') : t('pipelines.off', 'Off') }}</span></label>
              @if (f.is_active && f.live_version) {<span class="meta">{{ t('flow.page.version', 'Version {n}', { n: f.live_version }) }}</span>}
              @if (f.failed_last_day) {<app-late>{{ t('flow.page.failed_day', '{n, plural, one {# run} other {# runs}} failed in the last day', { n: f.failed_last_day }) }}</app-late>}
              @if (f.waiting_runs) {<span class="meta">{{ t('flow.page.waiting', '{n, number} waiting', { n: f.waiting_runs }) }}</span>}
              @if (f.last_run_at) {<span class="meta">{{ t('flow.page.last_ran', 'Last ran {when}', { when: since(f.last_run_at) }) }}</span>}
            } @else {
              <span class="meta">{{ t('flow.page.unsaved', 'Not saved yet') }}</span>
            }
            @if (picks().access) {<button type="button" class="fw-as" [class.on]="draft.open() === 'terms'" (click)="tab.set('steps'); draft.toggle('terms')"><app-i m="owner" [s]="14" />{{ actsAs() }}</button>}
            @if (f?.may_change) {<app-flow-labels [labels]="f.labels ?? []" [known]="known()" (changed)="label($event)" />}
            @if (draft.said()['name']; as e) {<app-late>{{ e.text }}</app-late>}
          </p>
        </div>
        <span class="grow"></span>
        <div class="fw-acts">
          <a class="fw-pin only-phone" [class.gone]="!headGone()" [routerLink]="place.root()" [attr.aria-label]="t('flow.page.back', 'Back to Flows')"><app-i m="back" [s]="16" [b]="true" /><b>{{ s.name || t('flows.new', 'New flow') }}</b><span class="meta">{{ f ? (f.is_active ? t('pipelines.on', 'On') : t('pipelines.off', 'Off')) : t('flow.page.unsaved', 'Not saved yet') }}</span></a>
          @if (stops()) {<span class="meta">{{ t('flow.page.others', 'It is kept to more than you look after: you may only switch it off') }}</span>} @else {
          @if (s.object) {<button type="button" class="btn" [class.on]="trying()" [attr.aria-pressed]="trying()" (click)="trying.set(!trying()); draft.tried.set(undefined); quiet()">{{ t('flow.page.try', 'Try it') }}</button>}
          <button type="button" class="btn" [class.primary]="dirty() && !wrong()" [disabled]="!dirty() || busy()" [title]="wrong()" (click)="save()">{{ t('common.save', 'Save') }}</button>
          @if (f) {
            <button type="button" class="btn quiet icon" #mb aria-haspopup="menu" [attr.aria-label]="t('common.more', 'More')" (click)="menu.toggle(mb)"><app-i m="more" [s]="18" /></button>
            <app-pop #menu role="menu" align="right" [label]="t('common.more', 'More')">
              <button type="button" role="menuitem" (click)="copy()"><app-i m="copy" [s]="16" />{{ t('flow.page.copy', 'Make a copy') }}</button>
              <a role="menuitem" [href]="'/api/setup/flows/' + f.id + '/file'" download><app-i m="export" [s]="16" />{{ t('setup.page.export', 'Export') }}</a>
              @if (!f.template || kept) {<button type="button" role="menuitem" (click)="removing.set(true)"><app-i m="delete" [s]="16" />{{ t('flow.page.delete', 'Delete') }}</button>}
            </app-pop>
          }
          }
        </div>
      </header>

      @if (f && !stops() && waits(); as v) {
        <section class="fw-ver" [class.stop]="!!v.problems?.length || !!draft.unfinished().length" [attr.aria-label]="t('flow.page.saved', 'The saved version')">
          <p><app-phrase [of]="parts('flow.page.not_running', '{version} is saved and not running.{live, plural, =0 {} other { Version # still is.}}', { version: bold(t('flow.page.version', 'Version {n}', { n: v.number })), live: f.is_active ? f.live_version ?? 0 : 0 })" /></p>
          @if (v.problems?.length || draft.unfinished().length) {<ul>@for (p of v.problems ?? []; track p.at) {<li><app-i m="blocks" [s]="16" /><button type="button" class="fw-fix" (click)="draft.show(p.at)">{{ p.text }}</button></li>}@for (u of draft.unfinished(); track u.at) {<li><app-i m="blocks" [s]="16" /><button type="button" class="fw-fix" (click)="draft.open.set(u.at)">{{ u.text }}</button></li>}</ul>}
          @else {<button type="button" class="btn" [class.primary]="!dirty()" [disabled]="dirty() || busy()" [title]="dirty() ? t('flow.page.save_first', 'Save first') : ''" (click)="turn(true)">{{ t('flow.page.run_version', '{on, select, yes {Run version {n}} other {Switch it on}}', { on: f.is_active ? 'yes' : 'no', n: v.number }) }}</button>}
        </section>
      }
      @else if (f?.broken; as all) {
        <section class="fw-ver stop" role="alert"><p>{{ t('flow.page.broken', 'It can’t run any more. Put this right and save it.') }}</p><ul>@for (p of all; track p.at) {<li><app-i m="blocks" [s]="16" /><button type="button" class="fw-fix" (click)="draft.show(p.at)">{{ p.text }}</button></li>}</ul></section>
      }
      @if (switchSaid()) {<p class="form-error" role="alert"><app-i m="late" [s]="18" />{{ switchSaid() }}</p>}

      @if (f && !stops()) {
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
          <app-flow-rail [attr.inert]="stops() ? '' : null" />
        </div>
        @if (f && !stops()) {<app-flow-log [flow]="f.id" [version]="latest()?.number ?? 0" [act]="act() === 'fix'" (fix)="fix($event)" />}
        <div class="fw-side" #side aria-hidden="true"></div>
      </div>
      <ui-dialog [heading]="t('flow.page.delete_q', 'Delete “{name}”?', { name: brief(s.name) })" [open]="removing()" (closed)="removing.set(false)">
        <p>{{ t('flow.page.delete_about', 'Its versions and its log go too, and a run that waits stops.') }}</p>
        <footer class="dialog-foot"><button type="button" class="btn" (click)="removing.set(false)">{{ t('common.cancel', 'Cancel') }}</button><button type="button" class="btn danger" [disabled]="busy()" (click)="remove()">{{ t('flow.page.delete', 'Delete') }}</button></footer>
      </ui-dialog>
    }
  `,
})
export class SetupFlow {
  readonly id = input('');
  readonly tabName = input('', { alias: 'tab' });
  readonly step = input('');
  readonly ready = input('');
  readonly of = input('');

  protected readonly draft = inject(FlowDraft);
  protected readonly api = inject(Api);
  private readonly setup = inject(SetupApi);
  private readonly picking = inject(FlowPicks);
  private readonly router = inject(Router);
  private readonly toasts = inject(Toasts);
  protected readonly place = inject(FlowPlace);
  protected readonly kept = own().kept;
  protected readonly removing = signal(false);
  protected readonly brief = brief;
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
  protected readonly stops = computed(() => !!this.flow() && !this.flow()!.may_change);
  protected readonly busy = signal(false);
  protected readonly tab = signal<'steps' | 'runs'>('steps');
  protected readonly trying = signal(false);
  protected readonly known = signal<string[]>([]);
  protected readonly sample = signal<Hit | undefined>(undefined);
  protected readonly triedSaid = signal('');

  protected readonly latest = computed<FlowVersion | undefined>(() => this.flow()?.versions?.[0]);
  private readonly savedSpec = computed(() => (this.latest() ? canon(clean(this.latest()!)) : ''));
  private opened = '';
  private gone = false;
  protected readonly dirty = computed(() => !!this.draft.spec() && canon(clean(this.draft.spec()!)) !== this.savedSpec());
  protected readonly waits = computed(() => {
    const f = this.flow(), v = this.latest();
    return f && v && (!f.is_active || f.live_version !== v.number) ? v : undefined;
  });
  protected readonly blocked = computed(() => this.latest()?.problems?.[0]?.text ?? '');
  protected readonly wrong = computed(() => Object.values(this.draft.said())[0]?.text ?? this.draft.unfinished()[0]?.text ?? '');
  private readonly log = viewChild(FlowLog);
  protected readonly act = computed(() => (this.dirty() ? 'save' : this.waits() && !this.waits()!.problems?.length ? 'switch' : this.log()?.first() ? 'fix' : ''));
  protected readonly actsAs = computed(() => {
    const s = this.draft.spec()!;
    if (this.kept && s.within?.length && !s.as_person) return this.kept.as();
    const titles = (s.roles ?? []).map(r => this.picks().access?.roles.find(x => x.name === r)?.title ?? r);
    return s.as_person ? t('flow.terms.as_person', 'As whoever set it off') : titles.length ? t('flow.terms.as_roles', 'As {roles}', { roles: list(titles) }) : t('flow.terms.as_admin', 'As an Admin');
  });
  private readonly head = viewChild<ElementRef<HTMLElement>>('ht');
  private readonly side = viewChild<ElementRef<HTMLElement>>('side');
  protected readonly headGone = signal(false);
  protected quiet() { for (const x of this.toasts.shown()) if (!x.undo) this.toasts.end(x, false); }

  constructor() {
    this.draft.hold = place => this.without(place);
    inject(Leaving).hold(() => !this.gone && this.dirty() && canon(clean(this.draft.spec()!)) !== this.opened, inject(DestroyRef));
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
      this.draft.open.set(null);
      const from = this.ready() || this.of() ? await this.startsAs().catch(() => undefined) : undefined;
      if (from) return this.begins(from);
      const objects = (this.api.cat()?.objects ?? []).filter(o => o.kind === 'record');
      return this.begins({ name: '', object: startOn('flow', objects)?.name, trigger: 'made', trigger_detail: {}, criteria: '', steps: [], alone: true, within: this.within() });
    }
    try {
      this.took(await this.setup.flow(+this.id()));
      this.setup.flows(this.place.within()).then(all => this.known.set([...new Set(all.flatMap(f => f.labels ?? []))].sort()), () => {});
      if (this.step()) this.draft.open.set(+this.step());
    } catch (e) {
      this.failed.set(refusal(e).lines[0].text);
    }
  }
  private begins(spec: FlowSpec) {
    this.draft.spec.set(spec);
    this.opened = canon(clean(spec));
  }
  private within() { return this.place.here() ? [this.place.within()] : undefined; }
  /** A new flow that begins as a ready-made one, or as a copy of another. */
  private async startsAs(): Promise<FlowSpec | undefined> {
    if (this.ready()) return { ...(await this.setup.flows(this.place.within())).find(f => !f.id && f.template === this.ready())!.versions![0], ready: this.ready() };
    const spec = clean((await this.setup.flow(+this.of())).versions![0]);
    return { ...spec, id: undefined, name: t('flow.page.copy_of', '{name}, a copy', { name: spec.name }), within: this.within() ?? spec.within };
  }
  protected async label(labels: string[]) {
    try {
      await this.setup.labelFlow(this.flow()!.id, labels);
      this.flow.update(f => ({ ...f!, labels }));
    } catch (e) {
      this.toasts.show(refusal(e).lines[0].text);
    }
  }
  protected copy() { this.router.navigate(this.place.to('new'), { queryParams: { of: this.flow()!.id } }); }
  protected async remove() {
    this.busy.set(true);
    try {
      await this.setup.removeFlow(this.flow()!.id);
      this.gone = true;
      this.router.navigate(this.place.root());
    } catch (e) {
      this.toasts.show(refusal(e).lines[0].text);
    } finally {
      this.busy.set(false);
      this.removing.set(false);
    }
  }
  private took(f: Flow) {
    this.flow.set(f);
    this.draft.spec.set(structuredClone(clean(f.versions![0])));
    if (f.broken && f.live_version === f.versions![0].number) this.draft.said.set(Object.fromEntries(f.broken.map(p => [p.at, { text: p.text }])));
  }
  private async refresh() {
    const f = await this.setup.flow(this.flow()!.id).catch(() => undefined);
    if (f) this.flow.set(f);
    this.log()?.load();
  }
  private refused(e: unknown, again: () => void) {
    this.switchSaid.set(this.draft.refused(e, again));
    this.tab.set('steps');
  }

  /** Saves it with the step that asks for more passed over, for an Admin to switch on. */
  private async without(place: string): Promise<number> {
    const row = this.draft.tree().all[+(/^steps\.(\d+)/.exec(place)?.[1] ?? 0)], open = this.draft.open();
    this.draft.setStep(row, { ...row.step, off: true });
    await this.save();
    if (this.dirty()) return 0;
    this.draft.open.set(open);
    return this.flow()!.id;
  }

  protected async save() {
    this.busy.set(true);
    this.switchSaid.set('');
    try {
      const f = await this.setup.saveFlow(clean({ ...this.draft.spec()!, id: this.flow()?.id }));
      const made = !this.flow();
      this.draft.said.set({});
      this.took(f);
      this.draft.open.set(null);
      this.quiet();
      this.log()?.load();
      if (made) this.router.navigate(this.place.to(f.id), { replaceUrl: true });
    } catch (e) {
      this.refused(e, () => this.save());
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
      this.refused(e, () => this.turn(on));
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
      this.refused(e, () => this.tryOn(hit));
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
