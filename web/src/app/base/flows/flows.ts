import { Component, computed, effect, inject, input, signal, untracked } from '@angular/core';
import { RouterLink } from '@angular/router';
import { Toasts } from '../../ui';
import { Api, refusal } from '../api';
import { brief, when } from '../format';
import { t } from '../i18n';
import { Glyph, Info, Late, Meaning, Tile } from '../marks/marks';
import { RunMark } from '../marks/marks-setup';
import { Flow, FlowSpec, Run, SetupApi, Work, runDots } from '../setup/api';
import { kind } from './kinds';
import { FlowsNav } from './nav';
import { FlowPicks } from './picks';
import { Word, Words, line, sentence } from './words';

@Component({
  selector: 'app-setup-flows',
  imports: [FlowsNav, Glyph, Info, Late, RouterLink, RunMark, Tile, Words],
  template: `
    <header class="su-head"><h1>{{ t('move.setup.flow', 'Flows') }}</h1><app-info [text]="t('flows.about', 'A flow does things by itself: when something happens, if a condition holds, then its steps in order. It runs while it is on; a change to it is a new version, which waits until you switch to it.')" /><span class="grow"></span>
      <a class="btn primary" routerLink="/setup/flows/new"><app-i m="add" [s]="18" />{{ t('flows.new', 'New flow') }}</a></header>
    <app-flows-nav [gaveUp]="work()?.gave_up ?? 0" />
    @if (failed()) {
      <div class="state" role="alert"><span class="lg"><app-i m="failed" [s]="24" /></span><h2>{{ t('flows.failed', 'The flows didn’t load') }}</h2><p>{{ failed() }}</p><button type="button" class="btn" (click)="load()"><app-i m="refresh" [s]="18" />{{ t('common.try_again', 'Try again') }}</button></div>
    } @else if (!flows()) {
      <div class="sheet" role="status" [attr.aria-label]="t('common.loading', 'Loading')">@for (r of [0, 1, 2]; track r) {<div class="skel-r"><span class="skel sq24"></span><span class="skel" [style.width.%]="22 + r * 6"></span><span class="grow"></span><span class="skel" style="width:60px"></span><span class="skel" style="width:36px;height:20px;border-radius:10px"></span></div>}</div>
    } @else {
      @if (asking().length || only() === 'approvals') {
        <div class="fwl-only" role="group" [attr.aria-label]="t('flows.which', 'Which flows')">
          <a class="chip" routerLink="." [queryParams]="{ only: null }" [class.on]="only() !== 'approvals'" [attr.aria-current]="only() !== 'approvals' ? 'page' : null">{{ t('flows.all', 'All') }}<span class="meta">{{ mine().length }}</span></a>
          <a class="chip" routerLink="." [queryParams]="{ only: 'approvals' }" [class.on]="only() === 'approvals'" [attr.aria-current]="only() === 'approvals' ? 'page' : null"><app-i m="ask" [s]="14" />{{ t('flows.approvals', 'Approvals') }}<span class="meta">{{ asking().length }}</span></a>
          @if (only() === 'approvals') {<span class="meta">{{ t('flows.approvals_are', 'Each flow with an Ask step: what Salesforce calls an approval process.') }}</span>}
        </div>
      }
      @if (only() === 'approvals' && !asking().length && Object.keys(details()).length === flows()!.length) {
        <div class="state small"><span class="lg"><app-i m="ask" [s]="24" /></span><p>{{ t('flows.no_approvals', 'No flow asks for approval yet. A flow’s Ask step makes it one.') }}</p><a class="btn" routerLink="/setup/flows/new"><app-i m="add" [s]="18" />{{ t('flows.new', 'New flow') }}</a></div>
      }
      @if (shown().length) {
        <ul class="sheet fwl" [attr.aria-label]="t('move.setup.flow', 'Flows')">
          @for (f of shown(); track f.id) {
            <li [class.off]="!f.is_active">
              @if (f.object) {<app-tile [object]="f.object" />} @else {<span class="su-o"><app-i m="flow" [s]="14" /></span>}
              <a class="fwl-n" [routerLink]="['/setup', 'flows', f.id]"><b>{{ f.name }}</b><span class="meta">{{ says(f) }}</span>@if (clash(f); as c) {<span class="fwl-clash" [title]="t('flows.clash', 'Both flows hand the same records to someone: the one that runs last decides')">{{ t('flows.also', 'Also assigned by {flow}', { flow: c }) }}</span>}</a>
              <span class="fw-mini hide-phone" aria-hidden="true">@for (g of rail(f); track $index) {<i [class.dark]="!$index"><app-i [m]="g" [s]="12" /></i>}</span>
              <a class="fwl-r" [routerLink]="['/setup', 'flows', f.id]" [queryParams]="{ tab: 'runs' }" [attr.aria-label]="t('flows.runs_of', 'The runs of {name}', { name: f.name })">
                @if (last()[f.id]; as r) {<app-run [dots]="runDots(r)" [label]="r.state" />}
                @if (f.failed_last_day) {<app-late>{{ t('flows.failed_day', '{n, number} failed in the last day', { n: f.failed_last_day }) }}</app-late>} @else if (f.waiting_runs) {<span class="meta">{{ t('flow.page.waiting', '{n, number} waiting', { n: f.waiting_runs }) }}</span>} @else if (f.last_run_at) {<span class="meta">{{ ended(f) }} · {{ when(f.last_run_at) }}</span>} @else {<span class="meta">{{ t('flows.not_run', 'Hasn’t run yet') }}</span>}
              </a>
              <label class="pp-on"><input type="checkbox" role="switch" class="swi" [checked]="f.is_active" [disabled]="busy() === f.id" [attr.aria-label]="t('flows.is_on', '{name} is on', { name: f.name })" (change)="turn(f, $any($event.target))" /><span>{{ f.is_active ? t('pipelines.on', 'On') : t('pipelines.off', 'Off') }}</span></label>
            </li>
          }
        </ul>
      }
      @if (ready().length && only() !== 'approvals') {
        <h2 class="fwl-h">{{ t('flows.ready', 'Ready-made') }}</h2>
        <ul class="fwr">
          @for (f of ready(); track f.id) {
            <li class="card">
              <span class="fwr-i">@if (f.object) {<app-tile [object]="f.object" />}</span>
              <a class="fwr-n" [routerLink]="['/setup', 'flows', f.id]"><b>{{ f.name }}</b></a>
              <span class="fw-mini fwr-r" [attr.aria-label]="t('flows.its_steps', 'Its steps: {steps}', { steps: steps(f) })">@for (g of rail(f); track $index) {<i [class.dark]="!$index"><app-i [m]="g" [s]="14" /></i>}</span>
              @if (spec(f); as v) {<app-words class="fwr-s" [words]="words(v, f)" [choices]="needsTeam(f) ? known().access?.teams ?? [] : needsChannel(f) && known().slackChannels?.length ? picks() : undefined" (chose)="needsTeam(f) ? giveTeam(f, $event) : giveChannel(f, $event)" />} @else {<p class="fwr-s"><span class="skel" style="width:80%"></span></p>}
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
                <button type="button" class="btn sm" [disabled]="needsTeam(f) || needsChannel(f) || !!problem(f) || !details()[f.id] || busy() === f.id" [title]="needsTeam(f) ? t('flows.team_first', 'Choose its team first') : needsChannel(f) ? t('flow.channel_first', 'Choose its channel first') : ''" (click)="on(f)">{{ t('pipelines.switch_on', 'Switch on') }}</button>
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
  protected readonly when = when;
  protected readonly runDots = runDots;
  protected readonly flows = signal<Flow[] | undefined>(undefined);
  protected readonly details = signal<Record<number, Flow>>({});
  protected readonly last = signal<Record<number, Run>>({});
  protected readonly work = signal<Work | undefined>(undefined);
  protected readonly failed = signal('');
  protected readonly busy = signal(0);

  protected readonly ready = computed(() => (this.flows() ?? []).filter(f => f.template && f.live_version === null));
  protected readonly mine = computed(() => (this.flows() ?? []).filter(f => !this.ready().includes(f)).sort((a, b) => +b.is_active - +a.is_active));
  readonly only = input('');
  protected readonly asking = computed(() => this.mine().filter(f => this.spec(f)?.steps.some(st => st.do === 'ask')));
  protected readonly shown = computed(() => (this.only() === 'approvals' ? this.asking() : this.mine()));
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
    s.work().then(w => this.work.set(w), () => {});
    try {
      const flows = await s.flows();
      this.flows.set(flows);
      for (const f of flows) {
        s.flow(f.id).then(d => this.details.update(all => ({ ...all, [f.id]: d })), () => {});
        if (f.last_run_at || f.waiting_runs) s.runs(f.id, 1).then(r => r[0] && this.last.update(all => ({ ...all, [f.id]: r[0] })), () => {});
      }
    } catch (e) {
      this.failed.set(refusal(e).lines[0].text);
    }
  }

  protected spec(f: Flow): FlowSpec | undefined { return this.details()[f.id]?.versions?.[0]; }
  protected clash(f: Flow) {
    const assigns = (x: Flow) => x.is_active && !!this.spec(x)?.steps.some(st => st.do === 'assign');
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
    return v ? ['when', ...(v.criteria.trim() ? ['if' as Meaning] : []), ...v.steps.map(s => kind(s.do).glyph)] : [];
  }
  protected steps(f: Flow) { return (this.spec(f)?.steps ?? []).map(s => kind(s.do).verb).join(', '); }
  protected ended(f: Flow) { return ({ done: t('common.done', 'Done'), failed: t('alerts.failed', 'Failed'), waiting: t('move.said.held', 'Waiting'), running: t('setup.run.running', 'Running') } as Record<string, string>)[f.last_run_state ?? ''] ?? ''; }
  protected needsTeam(f: Flow) {
    const st = this.spec(f)?.steps[0];
    return !!st && st.do === 'assign' && !st.user && !st.team && !st.round;
  }
  protected needsChannel(f: Flow) {
    const st = this.spec(f)?.steps[0];
    return !!f.template?.startsWith('slack_') && !!st && st.do === 'tell' && !st.slack;
  }
  protected problem(f: Flow) { return this.details()[f.id]?.versions?.[0]?.problems?.[0] ?? ''; }

  private took(f: Flow) {
    this.flows.update(all => all!.map(x => (x.id === f.id ? { ...x, ...f, versions: undefined } : x)));
    this.details.update(all => ({ ...all, [f.id]: f }));
  }
  protected async giveTeam(f: Flow, team: number) {
    if (!team) return;
    const v = this.spec(f)!;
    try {
      this.took(await this.setup.saveFlow({ id: f.id, name: v.name, object: v.object, trigger: v.trigger, trigger_detail: v.trigger_detail, criteria: v.criteria, steps: [{ ...v.steps[0], round: team }, ...v.steps.slice(1)] }));
    } catch (e) {
      this.toasts.show(refusal(e).lines[0].text);
    }
  }
  protected async giveChannel(f: Flow, n: number) {
    const v = this.spec(f)!, channel = this.known().slackChannels?.[n - 1];
    if (!channel) return;
    try {
      this.took(await this.setup.saveFlow({ id: f.id, name: v.name, object: v.object, trigger: v.trigger, trigger_detail: v.trigger_detail, criteria: v.criteria, runs: v.runs, steps: [{ ...v.steps[0], slack: channel.id, slack_name: channel.name, slack_private: channel.is_private || undefined }, ...v.steps.slice(1)] }));
    } catch (e) {
      this.toasts.show(refusal(e).lines[0].text);
    }
  }
  protected async on(f: Flow) {
    this.busy.set(f.id);
    try {
      this.took(await this.setup.switchFlow(f.id, true));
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
