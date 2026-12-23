import { Component, computed, effect, inject, input, signal, untracked } from '@angular/core';
import { Router, RouterLink } from '@angular/router';
import { Toasts } from '../../ui';
import { Api, refusal } from '../api';
import { brief, when } from '../format';
import { t } from '../i18n';
import { Glyph, Info, Late, Meaning, Tile } from '../marks/marks';
import { RunMark } from '../marks/marks-setup';
import { Flow, FlowSpec, Run, SetupApi, Work, runDots, runEnded } from '../setup/api';
import { clean } from './draft';
import { kind, own, startGlyph } from './kinds';
import { FlowsNav } from './nav';
import { FlowPicks } from './picks';
import { FlowPlace } from './place';
import { every } from './tree';
import { Word, Words, line, sentence } from './words';

@Component({
  selector: 'app-setup-flows',
  imports: [FlowsNav, Glyph, Info, Late, RouterLink, RunMark, Tile, Words],
  template: `
    <header class="su-head"><h1>{{ own().kept ? t('flows.automation', 'Automation') : t('move.setup.flow', 'Flows') }}</h1><app-info [text]="t('flows.about', 'A flow does things by itself: when something happens, if a condition holds, then its steps in order. It runs while it is on; a change to it is a new version, which waits until you switch to it.')" /><span class="grow"></span>
      <button type="button" class="btn quiet hide-phone" [title]="t('flows.bring', 'Bring in a flow from its file')" [disabled]="!!busy()" (click)="pick.click()">{{ t('setup.page.import', 'Import') }}</button><input #pick type="file" hidden accept=".json,application/json" (change)="bring(pick)" />
      <a class="btn primary" [routerLink]="place.to('new')"><app-i m="add" [s]="18" />{{ t('flows.new', 'New flow') }}</a></header>
    <app-flows-nav [gaveUp]="work()?.gave_up ?? 0" />
    @if (failed()) {
      <div class="state" role="alert"><span class="lg"><app-i m="failed" [s]="24" /></span><h2>{{ t('flows.failed', 'The flows didn’t load') }}</h2><p>{{ failed() }}</p><button type="button" class="btn" (click)="load()"><app-i m="refresh" [s]="18" />{{ t('common.try_again', 'Try again') }}</button></div>
    } @else if (!flows()) {
      <div class="sheet" role="status" [attr.aria-label]="t('common.loading', 'Loading')">@for (r of [0, 1, 2]; track r) {<div class="skel-r"><span class="skel sq24"></span><span class="skel" [style.width.%]="22 + r * 6"></span><span class="grow"></span><span class="skel" style="width:60px"></span><span class="skel" style="width:36px;height:20px;border-radius:10px"></span></div>}</div>
    } @else {
      @if (labels().length) {
        <div class="fwl-only" role="group" [attr.aria-label]="t('flow.its_labels', 'Labels')">
          @for (l of labels(); track l) {<a class="chip" routerLink="." [queryParams]="{ label: label() === l ? null : l }" queryParamsHandling="merge" [class.on]="label() === l" [attr.aria-current]="label() === l ? 'page' : null">{{ l }}<span class="meta">{{ labelled(l).length }}</span></a>}
        </div>
      }
      @if (asking().length || only() === 'approvals') {
        <div class="fwl-only" role="group" [attr.aria-label]="t('flows.which', 'Which flows')">
          <a class="chip" routerLink="." [queryParams]="{ only: null }" queryParamsHandling="merge" [class.on]="only() !== 'approvals'" [attr.aria-current]="only() !== 'approvals' ? 'page' : null">{{ t('flows.all', 'All') }}<span class="meta">{{ mine().length }}</span></a>
          <a class="chip" routerLink="." [queryParams]="{ only: 'approvals' }" queryParamsHandling="merge" [class.on]="only() === 'approvals'" [attr.aria-current]="only() === 'approvals' ? 'page' : null"><app-i m="ask" [s]="14" />{{ t('flows.approvals', 'Approvals') }}<span class="meta">{{ asking().length }}</span></a>
          @if (only() === 'approvals') {<span class="meta">{{ t('flows.approvals_are', 'Each flow with an Ask step: what Salesforce calls an approval process.') }}</span>}
        </div>
      }
      @if (only() === 'approvals' && !asking().length && Object.keys(details()).length === flows()!.length) {
        <div class="state small"><span class="lg"><app-i m="ask" [s]="24" /></span><p>{{ t('flows.no_approvals', 'No flow asks for approval yet. A flow’s Ask step makes it one.') }}</p><a class="btn" [routerLink]="place.to('new')"><app-i m="add" [s]="18" />{{ t('flows.new', 'New flow') }}</a></div>
      }
      @if (shown().length) {
        <ul class="sheet fwl" [attr.aria-label]="t('move.setup.flow', 'Flows')">
          @for (f of shown(); track f.id) {
            <li [class.off]="!f.is_active">
              @if (f.object) {<app-tile [object]="f.object" />} @else {<span class="su-o"><app-i m="flow" [s]="14" /></span>}
              <a class="fwl-n" [routerLink]="f.may_stop ? place.to(f.id) : null"><span class="fwl-b"><b>{{ f.name }}</b>@for (l of f.labels; track l) {<span class="chip">{{ l }}</span>}</span><span class="meta">@if (kept(f); as k) {<span class="chip">{{ k }}</span> }{{ says(f) }}</span>@if (f.broken; as all) {<span class="fwl-clash">{{ all[0].text }}</span>} @else if (newer(f)) {<span class="fwl-clash">{{ t('flows.newer', 'Version {n} runs until you switch to this one', { n: f.live_version! }) }}</span>}@if (clash(f); as c) {<span class="fwl-clash" [title]="t('flows.clash', 'Both flows hand the same records to someone: the one that runs last decides')">{{ t('flows.also', 'Also assigned by {flow}', { flow: c }) }}</span>}</a>
              <span class="fw-mini hide-phone" aria-hidden="true">@for (g of rail(f); track $index) {<i [class.dark]="!$index"><app-i [m]="g" [s]="12" /></i>}</span>
              @if (f.may_change) {<a class="fwl-r" [routerLink]="place.to(f.id)" [queryParams]="f.broken ? {} : { tab: 'runs' }" [attr.aria-label]="t('flows.runs_of', 'The runs of {name}', { name: f.name })">
                @if (last()[f.id]; as r) {<app-run [dots]="runDots(r)" [label]="ended(r.outcome || r.state)[0]" />}
                @if (f.broken; as all) {<app-late [title]="all[0].text">{{ t('flows.broken', 'Can’t run') }}</app-late>} @else if (f.failed_last_day) {<app-late>{{ t('flows.failed_day', '{n, number} failed in the last day', { n: f.failed_last_day }) }}</app-late>} @else if (f.waiting_runs) {<span class="meta">{{ t('flow.page.waiting', '{n, number} waiting', { n: f.waiting_runs }) }}</span>} @else if (f.last_run_at) {@let end = ended(f.last_run_state); @if (end[1]) {<app-late>{{ end[0] }} · {{ when(f.last_run_at) }}</app-late>} @else {<span class="meta">{{ end[0] }} · {{ when(f.last_run_at) }}</span>}} @else {<span class="meta">{{ t('flows.not_run', 'Hasn’t run yet') }}</span>}
              </a>} @else {<span class="fwl-r meta">{{ f.may_stop ? '' : t('flows.of_setup', 'Kept in Setup') }}</span>}
              <label class="pp-on"><input type="checkbox" role="switch" class="swi" [checked]="f.is_active" [disabled]="busy() === f.id || !(f.may_change || f.may_stop && f.is_active)" [attr.aria-label]="t('flows.is_on', '{name} is on', { name: f.name })" (change)="turn(f, $any($event.target))" /><span>{{ f.is_active ? t('pipelines.on', 'On') : t('pipelines.off', 'Off') }}</span></label>
            </li>
          }
        </ul>
      }
      @if (ready().length && only() !== 'approvals' && !label()) {
        <h2 class="fwl-h">{{ t('flows.ready', 'Ready-made') }}</h2>
        <ul class="fwr" [class.brief]="own().brief">
          @for (f of ready(); track f.template) {
            <li class="card">
              @if (own().brief) {<span class="fw-mini" aria-hidden="true">@for (g of rail(f).slice(0, 5); track $index) {<i [class.dark]="!$index"><app-i [m]="g" [s]="14" /></i>}</span>} @else {<span class="fwr-i">@if (f.object) {<app-tile [object]="f.object" />} @else {<span class="su-o"><app-i m="flow" [s]="14" /></span>}</span>}
              @if (f.id) {<a class="fwr-n" [routerLink]="place.to(f.id)"><b>{{ f.name }}</b></a>} @else {<a class="fwr-n" [routerLink]="place.to('new')" [queryParams]="{ ready: f.template }"><b>{{ f.name }}</b></a>}
              @if (!own().brief) {
                <span class="fw-mini fwr-r" [attr.aria-label]="t('flows.its_steps', 'Its steps: {steps}', { steps: steps(f) })">@for (g of rail(f); track $index) {<i [class.dark]="!$index"><app-i [m]="g" [s]="14" /></i>}</span>
                @if (spec(f); as v) {<app-words class="fwr-s" [words]="words(v, f)" [choices]="needsTeam(f) ? known().access?.teams ?? [] : needsChannel(f) && known().slackChannels?.length ? picks() : undefined" (chose)="needsTeam(f) ? giveTeam(f, $event) : giveChannel(f, $event)" />} @else {<p class="fwr-s"><span class="skel" style="width:80%"></span></p>}
              }
              <div class="fwr-f">
                @if (needsTeam(f)) {
                  <span class="fwr-p"><app-i m="blocks" [s]="16" />{{ t('flows.team_first', 'Choose its team first') }}</span>
                } @else if (needsChannel(f) && known().slack === false) {
                  <span class="fwr-p"><app-i m="chat" [s]="16" />{{ t('flow.slack_off', 'Slack isn’t connected yet') }}</span><a class="btn quiet sm" routerLink="/setup/connections">{{ t('setup.page.connections', 'Connections') }}</a>
                } @else if (needsChannel(f)) {
                  <span class="fwr-p"><app-i m="blocks" [s]="16" />{{ t('flow.channel_first', 'Choose its channel first') }}</span>
                } @else if (problem(f)) {
                  <span class="fwr-p"><app-i m="blocks" [s]="16" />{{ problem(f) }}</span>
                } @else {
                  <span class="grow"></span>
                }
                <button type="button" class="btn sm" [disabled]="needsTeam(f) || needsChannel(f) || !!problem(f) || !spec(f) || !!busy()" [title]="needsTeam(f) ? t('flows.team_first', 'Choose its team first') : needsChannel(f) ? t('flow.channel_first', 'Choose its channel first') : ''" (click)="on(f)">{{ t('pipelines.switch_on', 'Switch on') }}</button>
              </div>
            </li>
          }
        </ul>
      }
    }
  `,
})
export class SetupFlows {
  protected readonly api = inject(Api);
  private readonly setup = inject(SetupApi);
  private readonly picking = inject(FlowPicks);
  private readonly names = this.picking.names;
  protected readonly known = this.picking.picks;
  protected readonly picks = computed(() => (this.known().slackChannels ?? []).map((c, i) => ({ id: i + 1, name: c.is_private ? t('flow.private_channel', '{name} (private)', { name: '#' + c.name }) : '#' + c.name })));
  private readonly toasts = inject(Toasts);
  private readonly router = inject(Router);
  protected readonly place = inject(FlowPlace);
  protected readonly own = own;
  protected readonly when = when;
  protected readonly runDots = runDots;
  protected readonly ended = runEnded;
  protected readonly flows = signal<Flow[] | undefined>(undefined);
  protected readonly details = signal<Record<number, Flow>>({});
  protected readonly last = signal<Record<number, Run>>({});
  protected readonly work = signal<Work | undefined>(undefined);
  protected readonly failed = signal('');
  protected readonly busy = signal(0);

  protected readonly ready = computed(() => (this.flows() ?? []).filter(f => f.template && f.may_change && (!f.id || !own().kept && f.live_version === null)));
  protected readonly mine = computed(() => (this.flows() ?? []).filter(f => !this.ready().includes(f)).sort((a, b) => +b.is_active - +a.is_active));
  readonly only = input('');
  readonly label = input('');
  protected readonly labels = computed(() => [...new Set(this.mine().flatMap(f => f.labels ?? []))].sort((a, b) => a.localeCompare(b)));
  protected readonly asking = computed(() => this.mine().filter(f => every(this.spec(f)?.steps ?? []).some(st => st.do === 'ask')));
  protected readonly shown = computed(() => {
    const some = this.only() === 'approvals' ? this.asking() : this.mine();
    return this.label() ? some.filter(f => f.labels?.includes(this.label())) : some;
  });
  protected readonly t = t;
  protected readonly Object = Object;
  constructor() {
    effect(() => {
      if (this.api.browser && this.api.cat()) untracked(() => this.load());
    });
  }

  protected async load() {
    this.failed.set('');
    const s = this.setup;
    this.picking.load();
    if (!this.place.here()) s.work().then(w => this.work.set(w), () => {});
    try {
      const flows = await s.flows(this.place.within());
      this.flows.set(flows);
      for (const f of flows.filter(f => f.id && f.may_stop)) {
        s.flow(f.id).then(d => this.details.update(all => ({ ...all, [f.id]: d })), () => {});
        if (f.may_change && (f.last_run_at || f.waiting_runs)) s.runs(f.id, 1).then(r => r[0] && this.last.update(all => ({ ...all, [f.id]: r[0] })), () => {});
      }
    } catch (e) {
      this.failed.set(refusal(e).lines[0].text);
    }
  }

  protected labelled(l: string) { return this.mine().filter(f => f.labels?.includes(l)); }
  protected async bring(box: HTMLInputElement) {
    const file = box.files![0];
    box.value = '';
    this.busy.set(-1);
    try {
      this.router.navigate(this.place.to((await this.setup.bringFlow(file, this.place.within())).id));
    } catch (e) {
      this.toasts.show(refusal(e).lines[0].text);
    } finally {
      this.busy.set(0);
    }
  }
  protected spec(f: Flow): FlowSpec | undefined { return f.id ? this.details()[f.id]?.versions?.[0] : f.versions?.[0]; }
  protected kept(f: Flow) {
    const at = own().kept, within = f.within ?? [];
    if (!at || this.place.here() && this.place.mine(f as unknown as FlowSpec)) return '';
    return within.length ? within.map(id => this.known().places?.find(p => p.id === id)?.name).filter(Boolean).join(', ') : at.all();
  }
  protected clash(f: Flow) {
    const assigns = (x: Flow) => x.is_active && every(this.spec(x)?.steps ?? []).some(st => st.do === 'assign');
    const when = (x: Flow) => ({ made: ['made'], changed: ['changed'], made_or_changed: ['made', 'changed'], field_becomes: ['changed'] } as Record<string, string[]>)[this.spec(x)?.trigger ?? ''] ?? [];
    if (!assigns(f)) return '';
    return (this.flows() ?? []).filter(x => x.id !== f.id && x.object === f.object && assigns(x) && when(x).some(t => when(f).includes(t))).map(x => x.name).join(', ');
  }
  protected says(f: Flow) { return this.spec(f) ? line(this.api, this.spec(f)!, this.names()) : ''; }
  protected words(v: FlowSpec, f: Flow): Word[] {
    const words = sentence(this.api, v, this.names(), true, true), at = this.needsChannel(f) ? words.findIndex(w => w.k === 'need') : -1;
    return at < 0 ? words : words.map((w, i) => (i === at ? { k: 'need', v: t('flow.a_channel', 'a channel you choose') } : w));
  }
  protected rail(f: Flow): Meaning[] {
    const v = this.spec(f);
    return v ? [startGlyph(v), ...(v.criteria.trim() || v.match?.length ? ['if' as Meaning] : []), ...every(v.steps).filter(s => !s.off).slice(0, 8).map(s => kind(s.do).glyph)] : [];
  }
  protected steps(f: Flow) { return every(this.spec(f)?.steps ?? []).map(s => kind(s.do).verb).join(', '); }
  protected needsTeam(f: Flow) {
    const st = this.spec(f)?.steps[0];
    return !!st && st.do === 'assign' && !st.user && !st.team && !st.round && !st.here && !st.users && !st.field && !st.person;
  }
  protected needsChannel(f: Flow) {
    const st = this.spec(f)?.steps[0];
    return !!f.template?.startsWith('slack_') && !!st && st.do === 'tell' && !st.slack;
  }
  protected problem(f: Flow) { return this.details()[f.id]?.versions?.[0]?.problems?.[0]?.text ?? ''; }
  /** What is said of it is a version saved since the one that runs. */
  protected newer(f: Flow) { return f.is_active && (this.details()[f.id]?.versions?.[0]?.number ?? 0) > (f.live_version ?? Infinity); }
  private put(f: Flow, spec: FlowSpec) { this.flows.update(all => all!.map(x => (x === f ? { ...f, versions: [{ ...f.versions![0], ...spec }] } : x))); }

  private took(f: Flow) {
    this.flows.update(all => all!.map(x => (x.id === f.id ? { ...x, ...f, versions: undefined } : x)));
    this.details.update(all => ({ ...all, [f.id]: f }));
  }
  protected async giveTeam(f: Flow, team: number) {
    if (!team) return;
    const v = this.spec(f)!;
    if (!f.id) return this.put(f, { ...v, steps: [{ ...v.steps[0], round: team }, ...v.steps.slice(1)] });
    try {
      this.took(await this.setup.saveFlow({ ...clean(v), id: f.id, steps: [{ ...v.steps[0], round: team }, ...v.steps.slice(1)] }));
    } catch (e) {
      this.toasts.show(refusal(e).lines[0].text);
    }
  }
  protected async giveChannel(f: Flow, n: number) {
    const v = this.spec(f)!, channel = this.known().slackChannels?.[n - 1];
    if (!channel) return;
    try {
      this.took(await this.setup.saveFlow({ ...clean(v), id: f.id, steps: [{ ...v.steps[0], slack: channel.id, slack_name: channel.name, slack_private: channel.is_private || undefined }, ...v.steps.slice(1)] }));
    } catch (e) {
      this.toasts.show(refusal(e).lines[0].text);
    }
  }
  protected async on(f: Flow) {
    this.busy.set(f.id || -1);
    try {
      if (f.id) this.took(await this.setup.switchFlow(f.id, true));
      else {
        const made = await this.setup.takeFlow(f.template!, clean(this.spec(f)!));
        this.flows.update(all => all!.map(x => (x === f ? { ...made, versions: undefined } : x)));
        this.details.update(all => ({ ...all, [made.id]: made }));
      }
      this.toasts.show(t('flows.turned_on', '“{name}” is on', { name: brief(f.name) }));
    } catch (e) {
      this.toasts.show(refusal(e).lines[0].text);
    } finally {
      this.busy.set(0);
    }
  }
  protected async turn(f: Flow, box: HTMLInputElement) {
    this.busy.set(f.id);
    try {
      this.took(await this.setup.switchFlow(f.id, box.checked));
    } catch (e) {
      box.checked = f.is_active;
      this.toasts.show(refusal(e).lines[0].text);
    } finally {
      this.busy.set(0);
    }
  }
}
