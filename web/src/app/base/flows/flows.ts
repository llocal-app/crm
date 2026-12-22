import { Component, computed, effect, inject, input, signal, untracked } from '@angular/core';
import { RouterLink, RouterLinkActive } from '@angular/router';
import { Api, refusal } from '../api';
import { plural, since, when } from '../format';
import { Count, Glyph, Info, Late, Tile } from '../marks/marks';
import { LinkMark, RunMark } from '../marks/marks-setup';
import { AccessSettings, Flow, FlowSpec, Run, SetupApi, SlackChannel, Stuck, WebForm, Webhook, Work, runDots } from '../setup/api';
import { Names, Word, Words, kind, line, sentence, slackName } from './words';
import { MailApi } from '../../mail-api';
import { Meaning } from '../marks/marks';
import { Toasts, quote } from '../../ui';
import { t } from '../i18n';
import { Support } from '../../crm/support';

/** Automation's pages: the flows and the work that is due; the addresses flows call are API and webhooks' Calls out. */
@Component({
  selector: 'app-flows-nav',
  imports: [Count, RouterLink, RouterLinkActive],
  template: `
    <nav class="views om-tabs" aria-label="Automation">
      <a routerLink="/setup/flows" routerLinkActive="on" ariaCurrentWhenActive="page" [routerLinkActiveOptions]="{ paths: 'exact', queryParams: 'ignored', matrixParams: 'ignored', fragment: 'ignored' }">Flows</a>
      <a routerLink="/setup/flows/work" routerLinkActive="on" ariaCurrentWhenActive="page">Work@if (gaveUp()) {<crm-count [n]="gaveUp()" tone="over" />}</a>
      <a routerLink="/setup/api">Addresses</a>
    </nav>
  `,
})
export class FlowsNav {
  readonly gaveUp = input(0);
}

/**
 * The flows: each a line that says what it does, a switch that says whether it runs (it is
 * the server's answer, never a hope), its last run as a row of dots with how it ended, and in
 * red only the runs that failed in the last day. Under them the ready-made flows, each a
 * thing to switch on, with what it will do in a sentence and what it still needs.
 */
@Component({
  selector: 'app-setup-flows',
  imports: [FlowsNav, Glyph, Info, Late, RouterLink, RunMark, Tile, Words],
  template: `
    <header class="su-head"><h1>Flows</h1><crm-info text="A flow does things by itself: when something happens, if a condition holds, then its steps in order. It runs while it is on; a change to it is a new version, which waits until you switch to it." /><span class="grow"></span>
      <a class="btn primary" routerLink="/setup/flows/new"><crm-i m="add" [s]="18" />New flow</a></header>
    <app-flows-nav [gaveUp]="work()?.gave_up ?? 0" />
    @if (failed()) {
      <div class="state" role="alert"><span class="lg"><crm-i m="failed" [s]="24" /></span><h2>The flows didn’t load</h2><p>{{ failed() }}</p><button type="button" class="btn" (click)="load()"><crm-i m="refresh" [s]="18" />Try again</button></div>
    } @else if (!flows()) {
      <div class="sheet" role="status" aria-label="Loading">@for (r of [0, 1, 2]; track r) {<div class="skel-r"><span class="skel sq24"></span><span class="skel" [style.width.%]="22 + r * 6"></span><span class="grow"></span><span class="skel" style="width:60px"></span><span class="skel" style="width:36px;height:20px;border-radius:10px"></span></div>}</div>
    } @else {
      @if (asking().length || only() === 'approvals') {
        <div class="fwl-only" role="group" [attr.aria-label]="t('flows.which', 'Which flows')">
          <a class="chip" routerLink="." [queryParams]="{ only: null }" [class.on]="only() !== 'approvals'" [attr.aria-current]="only() !== 'approvals' ? 'page' : null">{{ t('flows.all', 'All') }}<span class="meta">{{ mine().length }}</span></a>
          <a class="chip" routerLink="." [queryParams]="{ only: 'approvals' }" [class.on]="only() === 'approvals'" [attr.aria-current]="only() === 'approvals' ? 'page' : null"><crm-i m="ask" [s]="14" />{{ t('flows.approvals', 'Approvals') }}<span class="meta">{{ asking().length }}</span></a>
          @if (only() === 'approvals') {<span class="meta">{{ t('flows.approvals_are', 'Each flow with an Ask step: what Salesforce calls an approval process.') }}</span>}
        </div>
      }
      @if (only() === 'approvals' && !asking().length && Object.keys(details()).length === flows()!.length) {
        <div class="state small"><span class="lg"><crm-i m="ask" [s]="24" /></span><p>{{ t('flows.no_approvals', 'No flow asks for approval yet. A flow’s Ask step makes it one.') }}</p><a class="btn" routerLink="/setup/flows/new"><crm-i m="add" [s]="18" />{{ t('flows.new', 'New flow') }}</a></div>
      }
      @if (shown().length) {
        <ul class="sheet fwl" aria-label="Flows">
          @for (f of shown(); track f.id) {
            <li [class.off]="!f.is_active">
              @if (f.object) {<crm-tile [object]="f.object" />} @else {<span class="su-o"><crm-i m="flow" [s]="14" /></span>}
              <a class="fwl-n" [routerLink]="['/setup', 'flows', f.id]"><b>{{ f.name }}</b><span class="meta">{{ says(f) }}</span>@if (clash(f); as c) {<span class="fwl-clash" [title]="'Both flows hand the same records to someone: the one that runs last decides'">Also assigned by {{ c }}</span>}</a>
              <span class="fw-mini hide-phone" aria-hidden="true">@for (g of rail(f); track $index) {<i [class.dark]="!$index"><crm-i [m]="g" [s]="12" /></i>}</span>
              <a class="fwl-r" [routerLink]="['/setup', 'flows', f.id]" [queryParams]="{ tab: 'runs' }" [attr.aria-label]="'The runs of ' + f.name">
                @if (last()[f.id]; as r) {<crm-run [dots]="runDots(r)" [label]="r.state" />}
                @if (f.failed_last_day) {<crm-late>{{ f.failed_last_day }} failed in the last day</crm-late>} @else if (f.waiting_runs) {<span class="meta">{{ f.waiting_runs }} waiting</span>} @else if (f.last_run_at) {<span class="meta">{{ ended(f) }} · {{ when(f.last_run_at) }}</span>} @else {<span class="meta">Hasn’t run yet</span>}
              </a>
              <label class="pp-on"><input type="checkbox" role="switch" class="swi" [checked]="f.is_active" [disabled]="busy() === f.id" [attr.aria-label]="f.name + ' is on'" (change)="turn(f, $any($event.target))" /><span>{{ f.is_active ? 'On' : 'Off' }}</span></label>
            </li>
          }
        </ul>
      }
      @if (ready().length && only() !== 'approvals') {
        <h2 class="fwl-h">Ready-made</h2>
        <ul class="fwr">
          @for (f of ready(); track f.id) {
            <li class="card">
              <span class="fwr-i">@if (f.object) {<crm-tile [object]="f.object" />}</span>
              <a class="fwr-n" [routerLink]="['/setup', 'flows', f.id]"><b>{{ f.name }}</b></a>
              <span class="fw-mini fwr-r" [attr.aria-label]="'Its steps: ' + steps(f)">@for (g of rail(f); track $index) {<i [class.dark]="!$index"><crm-i [m]="g" [s]="14" /></i>}</span>
              @if (spec(f); as v) {<app-words class="fwr-s" [words]="words(v, f)" [choices]="needsTeam(f) ? access()?.teams ?? [] : needsChannel(f) && slack()?.channels?.length ? picks() : undefined" (chose)="needsTeam(f) ? giveTeam(f, $event) : giveChannel(f, $event)" />} @else {<p class="fwr-s"><span class="skel" style="width:80%"></span></p>}
              <div class="fwr-f">
                @if (needsTeam(f)) {
                  <span class="fwr-p"><crm-i m="blocks" [s]="16" />Choose its team first</span>
                } @else if (needsChannel(f) && slack() && !slack()!.on) {
                  <span class="fwr-p"><crm-i m="chat" [s]="16" />{{ t('flow.slack_off', 'Slack isn’t connected yet') }}</span><a class="btn quiet sm" routerLink="/setup/connections">{{ t('setup.page.connections', 'Connections') }}</a>
                } @else if (needsChannel(f)) {
                  <span class="fwr-p"><crm-i m="blocks" [s]="16" />{{ t('flow.channel_first', 'Choose its channel first') }}</span>
                } @else if (problem(f)) {
                  <span class="fwr-p"><crm-i m="blocks" [s]="16" />{{ problem(f) }}</span>
                } @else {
                  <span class="grow"></span>
                }
                <button type="button" class="btn sm" [disabled]="needsTeam(f) || needsChannel(f) || !!problem(f) || !details()[f.id] || busy() === f.id" [title]="needsTeam(f) ? 'Choose its team first' : needsChannel(f) ? t('flow.channel_first', 'Choose its channel first') : ''" (click)="on(f)">Switch on</button>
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
  /** Each skill's name, for a step that says what a case needs. */
  private readonly skillNames = signal(new Map<number, string>());
  private readonly desk = inject(Support);
  private readonly mail = inject(MailApi);
  /** Whether Slack is joined, and the channels a ready-made Slack alert may post to. */
  protected readonly slack = signal<{ on: boolean; channels?: SlackChannel[] } | undefined>(undefined);
  /** The channels as a sentence's picker takes them: numbered from one, in their order. */
  protected readonly picks = computed(() => (this.slack()?.channels ?? []).map((c, i) => ({ id: i + 1, name: c.is_private ? t('flow.private_channel', '{name} (private)', { name: '#' + c.name }) : '#' + c.name })));
  private readonly toasts = inject(Toasts);
  protected readonly when = when;
  protected readonly runDots = runDots;
  protected readonly flows = signal<Flow[] | undefined>(undefined);
  /** Each flow with its versions: what it does, and what stops it running. */
  protected readonly details = signal<Record<number, Flow>>({});
  protected readonly last = signal<Record<number, Run>>({});
  protected readonly access = signal<AccessSettings | undefined>(undefined);
  private readonly others = signal<{ templates: { id: number; name: string }[]; webhooks: Webhook[]; forms: WebForm[] }>({ templates: [], webhooks: [], forms: [] });
  protected readonly work = signal<Work | undefined>(undefined);
  protected readonly failed = signal('');
  protected readonly busy = signal(0);

  /** A ready-made flow nobody has switched on yet is offered under the others; once it has run a version it is a flow like any. */
  protected readonly ready = computed(() => (this.flows() ?? []).filter(f => f.template && f.live_version === null));
  protected readonly mine = computed(() => (this.flows() ?? []).filter(f => !this.ready().includes(f)).sort((a, b) => +b.is_active - +a.is_active));
  /** The flows that ask someone to approve: every approval rule, in one list. */
  readonly only = input('');
  protected readonly asking = computed(() => this.mine().filter(f => this.spec(f)?.steps.some(st => st.do === 'ask')));
  protected readonly shown = computed(() => (this.only() === 'approvals' ? this.asking() : this.mine()));
  protected readonly t = t;
  protected readonly Object = Object;
  private readonly names = computed<Names>(() => {
    const a = this.access(), o = this.others();
    return {
      user: id => a?.people.find(x => x.id === id)?.name ?? this.api.people().get(id) ?? 'someone',
      team: id => a?.teams.find(x => x.id === id)?.name ?? 'a team',
      role: name => a?.roles.find(x => x.name === name)?.title ?? name,
      template: id => o.templates.find(x => x.id === id)?.name ?? 'an email',
      webhook: id => o.webhooks.find(x => x.id === id)?.name ?? 'an address',
      form: id => o.forms.find(x => x.id === id)?.name ?? 'a form',
      skill: id => this.skillNames().get(id) ?? 'a skill',
      sequence: () => t('flow.a_sequence', 'a sequence'),
      teams: () => t('flow.a_teams_channel', 'a Teams channel'),
      slack: (id, named) => slackName(this.slack()?.channels, id, named),
    };
  });

  constructor() {
    effect(() => {
      if (this.api.browser && this.api.cat()) untracked(() => this.load());
    });
  }

  protected async load() {
    this.failed.set('');
    const s = this.setup;
    s.access().then(a => this.access.set(a), () => {});
    Promise.all([s.templates(), s.webhooks(), s.forms()]).then(([templates, webhooks, forms]) => this.others.set({ templates, webhooks, forms }), () => {});
    this.desk.skills(true).then(k => this.skillNames.set(new Map(k.flatMap(x => x.skills.map(y => [y.id, y.name] as [number, string])))), () => {});
    s.work().then(w => this.work.set(w), () => {});
    this.mail.connections().then(c => {
      const on = !!c.apps?.some(a => a.kind === 'slack' && a.has_secret);
      this.slack.set({ on });
      if (on) s.slackChannels().then(channels => this.slack.set({ on, channels }), () => {});
    }, () => {});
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
  /** Another flow switched on that assigns the same records when they are made or change: the one that runs last wins, which is rarely meant. */
  protected clash(f: Flow) {
    const assigns = (x: Flow) => x.is_active && !!this.spec(x)?.steps.some(st => st.do === 'assign');
    const when = (x: Flow) => ({ made: ['made'], changed: ['changed'], made_or_changed: ['made', 'changed'], field_becomes: ['changed'] } as Record<string, string[]>)[this.spec(x)?.trigger ?? ''] ?? [];
    if (!assigns(f)) return '';
    return (this.flows() ?? []).filter(x => x.id !== f.id && x.object === f.object && assigns(x) && when(x).some(t => when(f).includes(t))).map(x => x.name).join(', ');
  }
  /** What the flow does, in one sentence. */
  protected says(f: Flow) { return this.spec(f) ? line(this.api, this.spec(f)!, this.names()) : ''; }
  /** A ready-made flow in a sentence of two lines: what its condition asks of the change waits in the flow itself. A Slack alert still to be given its channel says that is what is to be chosen. */
  protected words(v: FlowSpec, f: Flow): Word[] {
    const words = sentence(this.api, v, this.names(), true, true), at = this.needsChannel(f) ? words.findIndex(w => w.k === 'need') : -1;
    return at < 0 ? words : words.map((w, i) => (i === at ? { k: 'need', v: t('flow.a_channel', 'a channel you choose') } : w));
  }
  /** Its shape, as a rail of glyphs: when, if, then each step. */
  protected rail(f: Flow): Meaning[] {
    const v = this.spec(f);
    return v ? ['when', ...(v.criteria.trim() ? ['if' as Meaning] : []), ...v.steps.map(s => kind(s.do).glyph)] : [];
  }
  protected steps(f: Flow) { return (this.spec(f)?.steps ?? []).map(s => kind(s.do).verb).join(', '); }
  protected ended(f: Flow) { return ({ done: 'Done', failed: 'Failed', waiting: 'Waiting', running: 'Running' } as Record<string, string>)[f.last_run_state ?? ''] ?? ''; }
  /** A ready-made flow that hands records round still needs its team. */
  protected needsTeam(f: Flow) {
    const st = this.spec(f)?.steps[0];
    return !!st && st.do === 'assign' && !st.user && !st.team && !st.round;
  }
  /** A ready-made Slack alert still needs the channel it posts to. */
  protected needsChannel(f: Flow) {
    const st = this.spec(f)?.steps[0];
    return !!f.template?.startsWith('slack_') && !!st && st.do === 'tell' && !st.slack;
  }
  protected problem(f: Flow) { return this.details()[f.id]?.versions?.[0]?.problems?.[0] ?? ''; }

  private took(f: Flow) {
    this.flows.update(all => all!.map(x => (x.id === f.id ? { ...x, ...f, versions: undefined } : x)));
    this.details.update(all => ({ ...all, [f.id]: f }));
  }
  /** The team a ready-made flow hands to, each member in turn: saved as its next version. */
  protected async giveTeam(f: Flow, team: number) {
    if (!team) return;
    const v = this.spec(f)!;
    try {
      this.took(await this.setup.saveFlow({ id: f.id, name: v.name, object: v.object, trigger: v.trigger, trigger_detail: v.trigger_detail, criteria: v.criteria, steps: [{ ...v.steps[0], round: team }, ...v.steps.slice(1)] }));
    } catch (e) {
      this.toasts.show(refusal(e).lines[0].text);
    }
  }
  /** The channel a ready-made Slack alert posts to: saved as its next version. */
  protected async giveChannel(f: Flow, n: number) {
    const v = this.spec(f)!, channel = this.slack()?.channels?.[n - 1];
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
      this.toasts.show(`${quote(f.name)} is on`);
    } catch (e) {
      this.toasts.show(refusal(e).lines[0].text);
    } finally {
      this.busy.set(0);
    }
  }
  /** The switch shows what the server answered: a refusal puts it back and says why. */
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

/**
 * Work: whether the CRM runs by itself yet (llocal's schedule calls it once it is live),
 * when it last did, what is due, and what gave up, each with its error in plain words and
 * Retry. Run now does what is due at once.
 */
@Component({
  selector: 'app-setup-work',
  imports: [FlowsNav, Glyph, Info, Late, LinkMark, RouterLink, Tile],
  template: `
    <header class="su-head"><h1>Work</h1><crm-info text="Flows, waits, clocks and sends are work that falls due. Once this app is live at llocal, its schedule calls the CRM every 15 minutes and what is due is done. Until then, due work is done while someone has the CRM open, or by Run now." /><span class="grow"></span>
      @if (work(); as w) {<button type="button" class="btn" [class.primary]="w.due > 0" [disabled]="running()" (click)="runNow()"><crm-i m="refresh" [s]="18" />{{ running() ? 'Working' : 'Run now' }}</button>}</header>
    <app-flows-nav [gaveUp]="work()?.gave_up ?? 0" />
    @if (failed()) {
      <div class="state" role="alert"><span class="lg"><crm-i m="failed" [s]="24" /></span><h2>Work didn’t load</h2><p>{{ failed() }}</p><button type="button" class="btn" (click)="load()"><crm-i m="refresh" [s]="18" />Try again</button></div>
    } @else if (!work()) {
      <div class="card wo" role="status" aria-label="Loading"><span class="skel" style="width:200px;height:28px"></span><div class="wo-n">@for (r of [0, 1, 2]; track r) {<span class="skel" style="width:72px;height:36px"></span>}</div></div>
    } @else {
      @let w = work()!;
      <section class="card wo" aria-label="Whether the CRM runs by itself">
        <div class="wo-by">
          <span class="wo-e"><span class="wo-end"><crm-i m="date" [s]="18" /></span><small>llocal’s schedule</small></span>
          <crm-link [state]="w.runs_by_itself ? 'ok' : 'off'" [long]="true" />
          <span class="wo-e"><span class="mark"><crm-i m="crm" /></span><small>This CRM</small></span>
          <span class="wo-t"><b>{{ w.runs_by_itself ? 'Runs by itself' : w.ticked_at ? 'Stopped running by itself' : 'Doesn’t run by itself yet' }}</b>
            <span class="meta">@if (w.ticked_at) {Last ran {{ when(w.ticked_at) }}@if (w.runs_by_itself) {, next about {{ when(next(w.ticked_at)) }}}} @else {Due work is done while the CRM is open, or by Run now}</span></span>
        </div>
        <div class="wo-n">
          <a href="#waits" (click)="$event.preventDefault(); to('waits')"><b>{{ w.due }}</b>&ngsp;<span>due now</span></a>
          <a href="#waits" (click)="$event.preventDefault(); to('waits')"><b>{{ w.later }}</b>&ngsp;<span>later</span></a>
          @if (w.gave_up > 0) {<a class="bad" href="#gave-up" (click)="$event.preventDefault(); to('gave-up')"><b>{{ w.gave_up }}</b>&ngsp;<span>gave up</span></a>} @else {<p><b>0</b>&ngsp;<span>gave up</span></p>}
        </div>
      </section>
      @if (stuck()?.length) {
        <ul class="sheet wo-l" id="gave-up" aria-label="Gave up">
          @for (j of stuck(); track j.id) {
            <li><span class="wo-j">
              @if (j.clash; as c) {
                <b>Couldn’t make {{ c.field }} unique</b>
                <span class="wo-c"><crm-late>{{ c.records.length }} {{ c.plural }} share {{ c.value }}</crm-late>@for (r of c.records; track r.id) {<a class="rchip" [routerLink]="['/o', r.object, r.id]"><crm-tile [object]="r.object" size="xs" /><span>{{ r.name }}</span></a>}</span>
                <span class="meta">Change one, then Retry · {{ when(j.failed_at) }}</span>
              } @else {
                <b>{{ j.what }}</b><crm-late>{{ j.error || 'It failed without saying why.' }}</crm-late><span class="meta">{{ j.tries }} {{ j.tries === 1 ? 'try' : 'tries' }} · {{ when(j.failed_at) }}</span>
              }</span>
              <button type="button" class="btn sm" [disabled]="running()" (click)="retry(j)"><crm-i m="refresh" [s]="16" />Retry</button></li>
          }
        </ul>
      }
      @if (w.kinds.length) {
        <h2 class="fwl-h">What waits</h2>
        <ul class="sheet wo-k" id="waits" aria-label="What waits">
          @for (k of w.kinds; track k.what) {
            <li><span class="wo-j"><b>{{ k.what }}</b>@if (k.count > 1) {<span class="meta">{{ k.count }} waiting</span>}</span>
              <span class="wo-w meta">@if (k.ran_at && due(k.ran_at)) {<span>Last ran {{ when(k.ran_at) }}</span>}<span [class.wo-due]="k.due">{{ !k.due ? 'Next ' + soon(k.next_at) : k.count > 1 ? t('work.n_due', '{n, number} due now', { n: k.due }) : 'Due now' }}</span></span></li>
          }
        </ul>
      }
    }
  `,
})
export class SetupWork {
  private readonly api = inject(Api);
  private readonly setup = inject(SetupApi);
  private readonly toasts = inject(Toasts);
  protected readonly when = when;
  protected readonly t = t;
  protected readonly since = since;
  protected readonly work = signal<Work | undefined>(undefined);
  protected readonly stuck = signal<Stuck[] | undefined>(undefined);
  protected readonly failed = signal('');
  protected readonly running = signal(false);

  constructor() {
    if (this.api.browser) this.load();
  }
  protected async load() {
    this.failed.set('');
    try {
      const [work, stuck] = await Promise.all([this.setup.work(), this.setup.gaveUp()]);
      this.work.set(work);
      this.stuck.set(stuck);
    } catch (e) {
      this.failed.set(refusal(e).lines[0].text);
    }
  }
  protected to(id: string) { document.getElementById(id)?.scrollIntoView({ behavior: 'smooth', block: 'start' }); }
  /** The schedule calls every 15 minutes: the next call, after the last. */
  protected next(at: string) { return new Date(new Date(at).getTime() + 15 * 60_000).toISOString(); }
  /** When, as a sentence goes on: "next tomorrow", "next 9:00 AM", "next Dec 8". */
  protected soon(at: string) { return when(at).replace(/^(Today|Tomorrow)\b/, w => w.toLowerCase()); }
  protected due(at: string) { return at <= new Date().toISOString().slice(0, 19) + 'Z'; }
  protected async runNow() {
    this.running.set(true);
    try {
      const did = await this.setup.runNow();
      await this.load();
      this.toasts.show(did.worked ? `Did ${plural(did.worked, 'piece')} of work${did.more ? '. More is due' : ''}` : 'Nothing was due');
    } catch (e) {
      this.toasts.show(refusal(e).lines[0].text);
    } finally {
      this.running.set(false);
    }
  }
  protected async retry(j: Stuck) {
    try {
      await this.setup.retryJob(j.id);
      await this.runNow();
    } catch (e) {
      this.toasts.show(refusal(e).lines[0].text);
    }
  }
}

