import { Component, ViewEncapsulation, computed, effect, inject, input, signal, untracked } from '@angular/core';
import { Router, RouterLink } from '@angular/router';
import { Api, Rec, refusal } from '../api';
import { Chart, Picked } from './charts';
import { list, num, pct, plural } from '../format';
import { t, t as said } from '../i18n';
import { app } from '../manifest';
import { Face, Glyph, Hidden, Info } from '../marks/marks';
import { Pop } from '../marks/pop';
import { ReportRows } from './rows';
import { Shell } from '../shell/shell';
import { Answer, ChartKind, Dashboard, ReportsApi, Saved, Tile, chosen, unadded } from './api';
import { spanSaid } from '../list/filters';
import { Dialog, Toasts } from '../../ui';

type Load = { state: 'loading' } | { state: 'ready'; value: Answer } | { state: 'failed'; said: string; status: number; field?: string };
/** A tile on the page: k tells it from the others while it is moved, before it is saved. */
type Placed = Tile & { k: number };
const widths = ['', 'A third', 'Half', 'Two thirds', 'Full width'];

/**
 * A dashboard: tiles, each a report's figure and its picture, read over one period and for
 * one "whose" chosen at the top. Every tile is asked for by itself, as the person looking,
 * so each loads, fails or is hidden alone. Edit arranges them: dragged on a computer, moved
 * up and down on a phone.
 */
@Component({
  selector: 'app-dashboards',
  imports: [Chart, Dialog, Face, Glyph, Hidden, Info, Pop, ReportRows, RouterLink],
  styleUrl: './reports.css',
  encapsulation: ViewEncapsulation.None,
  host: { '(document:pointermove)': 'dragged($event)', '(document:pointerup)': 'moving.set(undefined)' },
  template: `
    <header class="db-head">
      @if (editing()) {
        <input class="in db-rename" aria-label="The dashboard’s name" [value]="draftName()" #dn (input)="draftName.set(dn.value)" />
        <div class="seg" role="radiogroup" aria-label="Who sees it">
          <button type="button" role="radio" [class.on]="!draftFolder()" [attr.aria-checked]="!draftFolder()" (click)="draftFolder.set('')">Only me</button>
          <button type="button" role="radio" [class.on]="!!draftFolder()" [attr.aria-checked]="!!draftFolder()" (click)="draftFolder.set(board()?.folder || 'Shared')">Everyone</button>
        </div>
        <span class="grow"></span>
        @if (!board()?.template) {<button type="button" class="btn icon" aria-label="Delete the dashboard" title="Delete the dashboard" (click)="asking.set(true)"><app-i m="delete" /></button>}
        <button type="button" class="btn" (click)="editing.set(false)">Cancel</button>
        <button type="button" class="btn primary" [disabled]="!draftName().trim()" (click)="keep()">Done</button>
      } @else {
        <button type="button" class="db-name" #nb aria-haspopup="menu" [attr.aria-label]="'Dashboard: ' + (board()?.name ?? '')" (click)="names.toggle(nb)"><h1>{{ board()?.name ?? 'Dashboards' }}</h1><app-i m="opens" [s]="14" [b]="true" /></button>
        <app-pop #names role="menu">
          @for (b of list(); track b.id) {<a role="menuitem" [class.on]="b.id === board()?.id" [routerLink]="['/dashboards', b.id]" queryParamsHandling="preserve"><app-i m="dashboard" [s]="18" />{{ b.name }}</a>}
          <hr /><button type="button" role="menuitem" (click)="create()"><app-i m="add" [s]="18" />New dashboard</button>
        </app-pop>
        <span class="grow"></span>
        @if (tiles().length || !board()?.left_out) {<button type="button" class="btn icon only-phone db-re" aria-label="Refresh" title="Refresh" (click)="ask()"><app-i m="refresh" /></button>}
        <div class="db-pick">
          @if (tiles().length || !board()?.left_out) {
          <button type="button" class="btn" #pb aria-haspopup="menu" [attr.aria-label]="'Period: ' + periodName()" (click)="pm.toggle(pb)"><app-i m="date" [s]="18" />{{ periodName() }}<app-i m="opens" [s]="14" [b]="true" /></button>
          <app-pop #pm role="menu">@for (x of periods(); track x[0]) {<button type="button" role="menuitem" [class.on]="x[0] === period()" (click)="go({ p: x[0] })">{{ x[1] }}</button>}</app-pop>
          @if (!api.cat()?.alone) {
            <button type="button" class="btn" #wb aria-haspopup="menu" [attr.aria-label]="'Whose: ' + whoseName()" (click)="wm.toggle(wb)">@if (whose() === 'all') {<app-i m="everyone" [s]="18" />} @else {<app-face [name]="whoseName() === 'Me' ? api.me()?.name : whoseName()" size="sm" [team]="whose().startsWith('team')" />}{{ whoseName() }}<app-i m="opens" [s]="14" [b]="true" /></button>
            <app-pop #wm role="menu" align="right">
              <button type="button" role="menuitem" [class.on]="whose() === 'all'" (click)="go({ w: null })"><app-i m="everyone" [s]="18" />{{ api.me()?.is_admin ? 'Everyone' : 'All I can see' }}</button>
              <button type="button" role="menuitem" [class.on]="whose() === 'mine'" (click)="go({ w: 'mine' })"><app-face [name]="api.me()?.name" size="sm" />Me</button>
              @if (teams().length) {<hr />}
              @for (g of teams(); track g['id']) {<button type="button" role="menuitem" [class.on]="whose() === 'team:' + g['id']" (click)="go({ w: 'team:' + g['id'] })"><app-face [name]="g['name']" size="sm" [team]="true" />{{ g['name'] }}</button>}
            </app-pop>
          }
          <button type="button" class="btn icon hide-phone" aria-label="Refresh" title="Refresh" (click)="ask()"><app-i m="refresh" /></button>
          }
          @if (board()?.may_change) {<button type="button" class="btn" (click)="edit()">Edit</button>}
        </div>
      }
    </header>

    @switch (state()) {
      @case ('failed') {
        <div class="card state" role="alert"><app-i m="failed" [s]="24" /><h2>The dashboard didn’t load</h2><p>{{ said() }}</p><div class="state-a"><button type="button" class="btn" (click)="open()"><app-i m="refresh" [s]="18" />Try again</button></div></div>
      }
      @case ('lost') {
        <div class="card state" role="status"><app-i m="dashboard" [s]="24" /><h2>No such dashboard</h2><p>{{ said() }}</p><div class="state-a"><a class="btn primary" routerLink="/dashboards">Open another</a></div></div>
      }
      @case ('loading') {
        <div class="db-grid" role="status" aria-label="Loading">@for (w of [4, 1, 1, 1]; track $index) {<section class="card db-tile" [class]="'w' + w"><div class="db-th"><span class="skel" [style.width.px]="120"></span></div><div class="db-bone"><span class="skel bar" [style.width.%]="70"></span><span class="skel bar" [style.width.%]="100"></span><span class="skel bar" [style.width.%]="52"></span></div></section>}</div>
      }
      @case ('ready') {
        @if (!tiles().length && !editing() && board()?.left_out) {
          <div class="card state" role="status"><app-i m="hidden" [s]="24" /><h2>Nothing on it is for your role</h2><p>An Admin can give your role access.</p>
            <div class="state-a"><a class="btn primary" routerLink="/dashboards">Open another</a></div></div>
        } @else if (!tiles().length && !editing()) {
          <div class="card state"><app-i m="dashboard" [s]="24" /><p>No tiles yet. Add one from a report.</p>
            <div class="state-a">@if (board()?.may_change) {<button type="button" class="btn primary" (click)="edit()"><app-i m="add" [s]="18" />Add a tile</button>} @else {<a class="btn primary" routerLink="/reports">Reports</a>}</div></div>
        }
        @if (!editing() && empties().size > 1) {
          <p class="db-empty"><app-i m="dashboard" [s]="18" /><span>{{ nothing() }}</span>@if (period() !== 'this_quarter') {<button type="button" class="btn sm" (click)="go({ p: 'this_quarter' })">This quarter</button>}</p>
        }
        <div class="db-grid" [class.editing]="editing()">
          @for (t of tiles(); track t.k; let i = $index) {
            @if (editing() || empties().size < 2 || !empties().has(t.k)) {
            @let l = answers().get(t.k);
            @let a = value(l);
            @let k = kind(t, a);
            <section class="card db-tile" [id]="'tile-' + t.k" [class]="'w' + t.width" [class.hero]="hero(t, k)" [class.lift]="moving()?.k === t.k" [attr.data-tile]="t.k" [attr.aria-label]="title(t)">
              <div class="db-th">
                @if (editing()) {<button type="button" class="db-grip hide-phone" aria-label="Drag to move" title="Drag to move" (pointerdown)="grab($event, t)"><app-i m="drag" [s]="18" /></button>}
                @if (editing()) {
                  <input class="in db-title" [attr.aria-label]="'Title of ' + title(t)" [placeholder]="t.report?.name ?? 'Title'" [value]="t.title" #tt (input)="retitle(i, tt.value)" />
                } @else {
                  <h2><a [routerLink]="['/reports', t.report_id]" [queryParams]="{ p: period(), w: whose() === 'all' ? null : whose() }">{{ title(t) }}</a>@if (when(t); as w) {<span class="db-when">{{ w }}</span>}</h2>
                }
                @if (editing()) {
                  <span class="db-tools">
                    @if (quotable(t)) {<button type="button" class="btn sm" role="switch" [attr.aria-checked]="t.chart.target === 'quota'" [class.on]="t.chart.target === 'quota'" title="Draw it against the quota of whose it is" (click)="aim(i)"><app-i [m]="t.chart.target === 'quota' ? 'done' : 'add'" [s]="14" [b]="true" />{{ tr('dash.against_quota', 'Against the quota') }}</button>}
                    <button type="button" class="btn sm icon only-phone" [disabled]="i === 0" [attr.aria-label]="'Move ' + title(t) + ' up'" (click)="shift(i, -1)"><app-i m="sorted-up" [s]="16" /></button>
                    <button type="button" class="btn sm icon only-phone" [disabled]="i === tiles().length - 1" [attr.aria-label]="'Move ' + title(t) + ' down'" (click)="shift(i, 1)"><app-i m="sorted-down" [s]="16" /></button>
                    <button type="button" class="btn sm hide-phone" [attr.aria-label]="'Width of ' + title(t) + ': ' + widths[t.width]" title="Change its width" (click)="widen(i)"><app-i m="columns" [s]="14" />{{ tr('dash.width', 'Width: {width, lower}', { width: widths[t.width] }) }}</button>
                    <button type="button" class="btn sm icon" [attr.aria-label]="'Remove ' + title(t)" title="Remove" (click)="drop(i)"><app-i m="remove" [s]="16" /></button>
                  </span>
                } @else if (a && a.count && !a.hidden?.length && k !== 'number' && !hero(t, k) && !multi(k, a) && !unadded(a)) {<b class="db-fig">{{ headline(a) }}</b>}
              </div>
              @switch (l?.state) {
                @case ('ready') {
                  @if (a!.hidden?.length) {
                    <div class="db-state"><app-hidden>{{ listed(a!.hidden!) }} {{ a!.hidden!.length > 1 ? 'are' : 'is' }} hidden from your role</app-hidden></div>
                  } @else if (!a!.count) {
                    <div class="db-state"><span class="db-none">@if (t.chart.tone === 'late') {<app-i m="done" [s]="16" [b]="true" />None late} @else {Nothing {{ quiet(t) }}}</span>@if (a!.unseen?.length) {<app-hidden>{{ listed(a!.unseen!) }}</app-hidden>}</div>
                  } @else {
                    @if (hero(t, k)) {<div class="db-hl"><b class="db-big">{{ headline(a!) }}</b>@if (a!.target) {<span class="meta db-quota">{{ ofQuota(a!) }}<app-info [text]="quotasOf(a!)" /></span>}</div>}
                    @if (multi(k, a)) {
                      <div class="db-multis">
                        @for (v of a!.values; track $index) {
                          <div><p class="db-multi"><span class="meta">{{ v.label }}@if (v.hours) {<span class="db-hours" title="Counted in business hours only, from when each case came in"> · business hours</span>}</span><b>{{ reports.figure(a!.totals!.values[$index], v.kind) }}</b></p>
                            <app-chart [answer]="a!" kind="line" [figure]="$index" [compact]="true" (picked)="drill.set({ tile: t, picked: $event })" /></div>
                        }
                      </div>
                    } @else {
                      <app-chart [answer]="a!" [kind]="k" [running]="!!t.report?.definition?.running" [tone]="t.chart.tone ?? ''" [compact]="!hero(t, k)" (picked)="drill.set({ tile: t, picked: $event })" />
                    }
                    @if (foot(t, a!, k); as f) {<p class="db-foot"><span class="meta">{{ f[0] }}</span><b>{{ f[1] }}</b></p>}
                    @if (a!.unseen?.length) {<p class="db-foot"><app-hidden>{{ listed(a!.unseen!) }}</app-hidden></p>}
                  }
                }
                @case ('failed') {
                  @if (status(l) === 400 && gone(l)) {
                    <div class="db-state"><app-i m="report" [s]="20" /><span>A field it reads is gone</span><a class="btn sm" [routerLink]="['/reports', t.report_id]">Fix the report</a></div>
                  } @else if (status(l) === 400) {
                    <div class="db-state"><app-i m="slow" [s]="20" /><span>Too much to draw quickly</span><a class="btn sm" [routerLink]="['/reports', t.report_id]">Narrow the report</a></div>
                  } @else if (status(l) === 403) {
                    <div class="db-state"><app-hidden>Not yours to see</app-hidden></div>
                  } @else {
                    <div class="db-state" role="alert"><app-i m="failed" [s]="20" /><span>Didn’t load</span><button type="button" class="btn sm" (click)="askOne(t)"><app-i m="refresh" [s]="16" />Try again</button></div>
                  }
                }
                @default {
                  <div class="db-bone" role="status" aria-label="Loading">
                    @if (k === 'line') {<svg viewBox="0 0 200 60" preserveAspectRatio="none" aria-hidden="true"><path d="M0 50 L50 40 L100 44 L150 24 L200 14" /></svg>}
                    @else if (k === 'number') {<span class="skel block"></span>}
                    @else {@for (w of [70, 100, 84, 46]; track $index) {<span class="skel bar" [style.width.%]="w"></span>}}
                  </div>
                }
              }
            </section>
            }
          }
          @if (editing()) {
            <button type="button" class="card db-add" #ab aria-haspopup="menu" (click)="adder.toggle(ab)"><app-i m="add" [s]="20" [b]="true" />Add a tile</button>
            <app-pop #adder role="menu">
              <div class="cmenu-h">A report</div>
              @for (r of offered(); track r.id) {<button type="button" role="menuitem" (click)="add(r)"><app-i m="report" [s]="18" />{{ r.name }}</button>}
              <hr /><a role="menuitem" routerLink="/reports/new"><app-i m="add" [s]="18" />New report</a>
            </app-pop>
          }
        </div>
      }
    }

    <ui-dialog [heading]="drill() ? title(drill()!.tile) + ' · ' + drill()!.picked.label : ''" [open]="!!drill()" (closed)="drill.set(undefined)">
      @if (drill(); as d) {
        <div class="dialog-body rp-drill">
          <p class="rp-dfig"><b>{{ noun(d.picked.cell.count, d.tile) }}</b>@for (v of value(answers().get(d.tile.k))?.values ?? []; track $index) {@if (v.fn !== 'count' || v.field) {<span>{{ v.label }} <b>{{ reports.figure(d.picked.cell.values[$index], v.kind, true) }}</b></span>}}
            <a class="rp-lnk" [routerLink]="['/reports', d.tile.report_id]" [queryParams]="{ p: period(), w: whose() === 'all' ? null : whose() }">Open the report</a></p>
          <app-report-rows [def]="d.tile.report!.definition" [of]="d.tile.report_id" [lists]="value(answers().get(d.tile.k))!.lists" [at]="at(d.picked)" [period]="period()" [whose]="whose()" [limit]="25" [fit]="true" />
        </div>
      }
    </ui-dialog>
    <ui-dialog heading="Delete this dashboard?" [open]="asking()" (closed)="asking.set(false)">
      <div class="dialog-form">
        <div class="dialog-body"><p>“{{ board()?.name }}” goes for everyone who could open it. Its reports stay.</p></div>
        <footer class="dialog-foot"><span class="grow"></span><button type="button" class="btn" (click)="asking.set(false)">Keep it</button><button type="button" class="btn primary" (click)="remove()">Delete</button></footer>
      </div>
    </ui-dialog>
  `,
})
export class Dashboards {
  protected readonly api = inject(Api);
  protected readonly reports = inject(ReportsApi);
  private readonly shell = inject(Shell);
  private readonly router = inject(Router);
  private readonly toasts = inject(Toasts);
  /** The periods a dashboard can be read over: the company's quarters and year, and the calendar's beside them where the two differ. */
  protected readonly tr = t;
  protected readonly periods = computed(() => {
    const also = (...tokens: string[]) => (this.api.cat()?.company.fiscal_year_month !== 1 ? tokens : []);
    return ['this_quarter', ...also('this_calendar_quarter'), 'this_month', 'last_30_days', 'last_90_days', 'last_quarter', ...also('last_calendar_quarter'), 'last_month', 'this_year', ...also('this_calendar_year')]
      .map(k => [k, spanSaid(this.api, k)] as [string, string]);
  });
  protected readonly widths = widths;

  /** The address: /dashboards/<id>?p=<period>&w=<whose>. */
  readonly id = input<string>();
  readonly p = input<string>();
  readonly w = input<string>();

  protected readonly list = signal<Dashboard[]>([]);
  protected readonly board = signal<Dashboard | undefined>(undefined);
  protected readonly state = signal<'loading' | 'ready' | 'failed' | 'lost'>('loading');
  protected readonly said = signal('');
  protected readonly placed = signal<Placed[]>([]);
  protected readonly answers = signal(new Map<number, Load>());
  protected readonly teams = signal<Rec[]>([]);
  protected readonly editing = signal(false);
  protected readonly draft = signal<Placed[]>([]);
  protected readonly draftName = signal('');
  protected readonly draftFolder = signal('');
  protected readonly offered = signal<Saved[]>([]);
  protected readonly asking = signal(false);
  protected readonly drill = signal<{ tile: Placed; picked: Picked } | undefined>(undefined);
  protected readonly moving = signal<Placed | undefined>(undefined);
  private next = 0;
  private asked = 0;

  protected readonly period = computed(() => (this.periods().some(x => x[0] === this.p()) ? this.p()! : 'this_quarter'));
  protected readonly periodName = computed(() => spanSaid(this.api, this.period()));
  protected readonly whose = computed(() => this.w() || 'all');
  protected readonly whoseName = computed(() => {
    const w = this.whose();
    return w === 'all' ? (this.api.me()?.is_admin ? 'Everyone' : 'All I can see') : w === 'mine' ? 'Me' : (this.teams().find(g => `team:${g['id']}` === w)?.['name'] ?? 'Team');
  });
  protected readonly tiles = computed(() => (this.editing() ? this.draft() : this.placed()));

  constructor() {
    if (!this.api.browser) return;
    effect(() => {
      this.id();
      if (this.api.cat()) untracked(() => this.open());
    });
    effect(() => {
      this.period();
      this.whose();
      this.placed();
      untracked(() => this.ask());
    });
    effect(() => {
      const me = this.api.me();
      if (!me || this.api.cat()?.alone) return;
      this.api.list('team', { fields: ['name'], limit: 200 }).then(p => this.teams.set(me.is_admin ? p.records : p.records.filter(g => (me.teams ?? []).includes(g['id']))), () => {});
    });
  }

  /** The dashboard the address names; with none, the one opened last, or the open app's own. */
  protected async open() {
    this.state.set('loading');
    this.editing.set(false);
    try {
      this.list.set(await this.reports.dashboards());
      if (!this.id()) {
        const last = +(localStorage.getItem(`${app.id}.dashboard`) ?? 0), want = this.shell.app() === 'service' ? 'support' : 'sales';
        const to = this.list().find(b => b.id === last) ?? this.list().find(b => b.template === want) ?? this.list()[0];
        if (to) return void this.router.navigate(['/dashboards', to.id], { replaceUrl: true, queryParamsHandling: 'preserve' });
        this.board.set(undefined);
        this.placed.set([]);
        return this.state.set('ready');
      }
      this.show(await this.reports.dashboard(+this.id()!));
      localStorage.setItem(`${app.id}.dashboard`, this.id()!);
    } catch (e) {
      this.said.set(refusal(e).lines.map(l => l.text).join(' '));
      this.state.set(refusal(e).status === 404 ? 'lost' : 'failed');
    }
  }

  private show(b: Dashboard) {
    this.board.set(b);
    this.answers.set(new Map());
    this.placed.set((b.tiles ?? []).map(t => ({ ...t, chart: t.chart ?? {}, k: ++this.next })));
    this.state.set('ready');
  }

  protected go(q: Rec) { this.router.navigate([], { queryParams: q, queryParamsHandling: 'merge' }); }

  /** Each tile's report is asked by itself, over the period and for whose records the top says. */
  protected ask() {
    const mine = ++this.asked;
    for (const t of this.placed()) this.askOne(t, mine);
  }
  protected async askOne(t: Placed, mine = this.asked) {
    const set = (l: Load) => mine === this.asked && this.answers.update(m => new Map(m).set(t.k, l));
    if (!this.answers().get(t.k)) set({ state: 'loading' });
    try {
      set({ state: 'ready', value: await this.reports.run(t.report_id, { period: this.period(), whose: this.whose() === 'all' ? undefined : this.whose(), target: t.chart.target }) });
    } catch (e) {
      set({ state: 'failed', said: refusal(e).lines.map(l => l.text).join(' '), status: refusal(e).status, field: refusal(e).lines.find(l => l.field)?.field });
    }
  }

  /** Names in a sentence: "Amount and Expected Revenue". */
  protected listed(names: string[]) { return names.length > 1 ? `${names.slice(0, -1).join(', ')} and ${names[names.length - 1]}` : (names[0] ?? ''); }
  protected value(l: Load | undefined) { return l?.state === 'ready' ? l.value : undefined; }
  protected status(l: Load | undefined) { return l?.state === 'failed' ? l.status : 0; }
  protected title(t: Tile) { return t.title || t.report?.name || 'Report'; }
  protected kind(t: Tile, a: Answer | undefined): ChartKind {
    if (t.chart.chart) return t.chart.chart;
    const d = t.report?.definition;
    if (!d) return 'bars';
    const first = d.rows?.[0] ? this.reports.field(d, d.rows[0].field) : undefined;
    if (!a && !d.chart && first && ['date', 'datetime'].includes(this.api.kind(first.field))) return 'line';
    return chosen(d, a, this.api);
  }
  /** The first tile of a row to itself, drawn as a line: its figure stands large beside its picture. */
  protected hero(t: Tile, k: ChartKind) { return t.width === 4 && k === 'line' && (t.report?.definition.values?.length ?? 0) < 2; }
  protected headline(a: Answer) { return this.reports.headline(a); }
  /** What the hero is against, in words: the share of a quota, whose quotas behind its (i). */
  protected ofQuota(a: Answer) {
    return t('dash.of_quota', '{share} of a {target} quota', { share: pct(Number(a.totals?.values[0] ?? 0) / a.target!), target: this.reports.figure(a.target, 'currency', true) });
  }
  protected quotasOf(a: Answer) {
    return t('dash.quotas', 'Quotas for {period, lower}: {people}, added up.', { period: this.periodName(), people: list((a.quotas ?? []).map(q => t('dash.quota_of', '{name} {amount}', { name: q.name, amount: this.reports.figure(q.amount, 'currency', true) }))) });
  }
  /** The tiles with nothing in the period, by name: what the line over the grid stands for. */
  protected emptyNames() { return list(this.placed().filter(t => this.empties().has(t.k)).map(t => this.title(t))); }
  /** Several figures over time are each a plot of its own, each with its own scale. */
  protected multi(k: ChartKind, a: Answer | undefined) { return k === 'line' && !!a && a.values.length > 1 && !a.columns; }
  protected noun(n: number, t: Placed) { const a = this.value(this.answers().get(t.k)); return plural(n, a?.noun[0] ?? 'record', a?.noun[1] ?? 'records'); }
  protected at(p: Picked) { return JSON.stringify(p.at); }
  /** A tile's last line: its second figure, or how many records its first is of. */
  protected foot(t: Tile, a: Answer, k: ChartKind): [string, string] | undefined {
    if (k === 'number' || (k === 'line' && !a.columns)) return undefined;
    if (a.values.length > 1 && a.totals?.values[1] != null && !unadded(a, 1)) return [a.values[1].label, this.reports.figure(a.totals.values[1], a.values[1].kind)];
    return a.values.length && a.values[0].fn !== 'count' ? [a.noun[1].charAt(0).toUpperCase() + a.noun[1].slice(1), num(a.count)] : undefined;
  }
  /** Money over open, won and lost stages is no one figure. */
  protected readonly unadded = unadded;
  /** The tiles with nothing in the period: more than one is said once, above the grid, not tile by tile. */
  protected readonly empties = computed(() => {
    const out = new Set<number>();
    for (const t of this.placed()) {
      const a = this.value(this.answers().get(t.k));
      if (a && !a.count && !a.hidden?.length && t.chart.tone !== 'late' && t.report?.definition.date !== '-') out.add(t.k);
    }
    return out;
  });
  /** Said once over the grid, naming the tiles it stands for unless it is every one. */
  protected nothing() {
    const period = this.periodName().toLowerCase(), every = this.empties().size === this.placed().length;
    if (every) return this.whose() === 'mine' ? said('dash.nothingMine', 'Nothing of yours {period}', { period }) : said('dash.nothing', 'Nothing {period}', { period });
    return t('dash.nothing_in', '{mine, select, yes {Nothing of yours {period} in {tiles}} other {Nothing {period} in {tiles}}}', { mine: this.whose() === 'mine' ? 'yes' : 'no', period, tiles: this.emptyNames() });
  }
  protected gone(l: Load | undefined) { return l?.state === 'failed' ? l.field : undefined; }
  /**
   * What a tile counts against the dashboard's period, in a word: now, or the day the period is
   * put on, as the server chooses it: the report's own, else the first day it is filtered by,
   * else the day its records were made.
   */
  protected when(t: Tile) {
    const d = t.report?.definition;
    if (!d) return '';
    if (d.date === '-') return 'now';
    const on = d.date || d.filters?.find(f => ['date', 'datetime'].includes(this.api.field(d.object, f.field)?.type ?? ''))?.field || 'created_at';
    const period = this.periodName().toLowerCase();
    return on === 'created_at' ? said('dash.made', 'made {period}', { period }) : said('dash.dated', '{field, lower} {period}', { field: this.reports.field(d, on)?.label ?? on, period });
  }
  protected quotable(t: Tile) { const d = t.report?.definition; return d?.object === 'opportunity' && (d.values ?? []).some(v => v.field === 'amount' && v.fn === 'sum'); }
  protected retitle(i: number, title: string) { this.draft.update(all => all.map((t, at) => (at === i ? { ...t, title: title.trim() } : t))); }
  /** Quota on or off, and the tile asked again: its picture has the pace line, or loses it, at once. */
  protected aim(i: number) {
    this.draft.update(all => all.map((t, at) => (at === i ? { ...t, chart: { ...t.chart, target: t.chart.target === 'quota' ? undefined : 'quota' } } : t)));
    this.askOne(this.draft()[i]);
  }
  /** What the period is called inside a sentence; nothing for a report that takes none. */
  protected quiet(t: Tile) { return t.report?.definition.date === '-' ? 'to show' : this.periodName().toLowerCase(); }
  // ---- Arranging.

  protected async edit() {
    const b = this.board()!;
    this.draft.set(this.placed().map(t => ({ ...t })));
    this.draftName.set(b.name);
    this.draftFolder.set(b.folder);
    this.editing.set(true);
    this.reports.list().then(l => this.offered.set(l.reports), () => {});
  }
  protected shift(i: number, by: number) {
    this.draft.update(all => { const out = [...all]; [out[i], out[i + by]] = [out[i + by], out[i]]; return out; });
  }
  protected widen(i: number) { this.draft.update(all => all.map((t, at) => (at === i ? { ...t, width: (t.width % 4) + 1 } : t))); }
  protected drop(i: number) { this.draft.update(all => all.filter((_, at) => at !== i)); }
  protected add(r: Saved) {
    const t: Placed = { report_id: r.id, title: '', chart: {}, width: 1, height: 1, report: r, k: ++this.next };
    this.draft.update(all => [...all, t]);
    this.askOne(t);
  }
  protected grab(e: PointerEvent, t: Placed) {
    e.preventDefault();
    this.moving.set(t);
  }
  /** A tile being dragged takes the place of the tile it is over. */
  protected dragged(e: PointerEvent) {
    const t = this.moving();
    if (!t) return;
    const over = document.elementFromPoint(e.clientX, e.clientY)?.closest('[data-tile]')?.getAttribute('data-tile');
    if (!over || +over === t.k) return;
    this.draft.update(all => {
      const from = all.findIndex(x => x.k === t.k), to = all.findIndex(x => x.k === +over), out = [...all];
      out.splice(to, 0, ...out.splice(from, 1));
      return out;
    });
  }
  protected async keep() {
    try {
      const kept = await this.reports.saveDashboard({ id: this.board()!.id, name: this.draftName().trim(), folder: this.draftFolder(), tiles: this.draft().map(({ k, report, ...t }) => t) });
      this.editing.set(false);
      this.show(kept);
      this.list.set(await this.reports.dashboards());
    } catch (e) {
      this.toasts.show(refusal(e).lines.map(l => l.text).join(' '));
    }
  }
  protected async create() {
    try {
      const made = await this.reports.saveDashboard({ name: 'New dashboard', folder: '', tiles: [] });
      await this.router.navigate(['/dashboards', made.id], { queryParamsHandling: 'preserve' });
    } catch (e) {
      this.toasts.show(refusal(e).lines.map(l => l.text).join(' '));
    }
  }
  protected async remove() {
    this.asking.set(false);
    try {
      await this.reports.removeDashboard(this.board()!.id);
      localStorage.removeItem(`${app.id}.dashboard`);
      this.router.navigate(['/dashboards']);
    } catch (e) {
      this.toasts.show(refusal(e).lines.map(l => l.text).join(' '));
    }
  }
}
