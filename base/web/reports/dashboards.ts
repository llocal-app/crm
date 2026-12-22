import { Component, ViewEncapsulation, computed, effect, inject, input, signal, untracked } from '@angular/core';
import { Router, RouterLink } from '@angular/router';
import { Api, Rec, refusal } from '../api';
import { Picked } from '../plots/plot';
import { Chart } from './charts';
import { list, lower, num, pct } from '../format';
import { t } from '../i18n';
import { app } from '../manifest';
import { Face, Glyph, Hidden, Info } from '../marks/marks';
import { Pop } from '../marks/pop';
import { ReportRows } from './rows';
import { Shell } from '../shell/shell';
import { Answer, ChartKind, Dashboard, ReportsApi, Saved, Tile, allOf, chosen, counted, hiddenSaid, nouns, own, unadded } from './api';
import { spanSaid } from '../list/filters';
import { Dialog, Toasts } from '../../ui';

type Load = { state: 'loading' } | { state: 'ready'; value: Answer } | { state: 'failed'; said: string; status: number; field?: string };
type Placed = Tile & { k: number };
const widths = () => ['', t('dash.third', 'A third'), t('dash.half', 'Half'), t('dash.two_thirds', 'Two thirds'), t('dash.full', 'Full width')];

@Component({
  selector: 'app-dashboards',
  imports: [Chart, Dialog, Face, Glyph, Hidden, Info, Pop, ReportRows, RouterLink],
  styleUrl: './reports.css',
  encapsulation: ViewEncapsulation.None,
  host: { '(document:pointermove)': 'dragged($event)', '(document:pointerup)': 'moving.set(undefined)' },
  template: `
    <header class="db-head">
      @if (editing()) {
        <input class="in db-rename" [attr.aria-label]="t('dash.name', 'The dashboard’s name')" [value]="draftName()" #dn (input)="draftName.set(dn.value)" />
        <div class="seg" role="radiogroup" [attr.aria-label]="t('list.who_sees', 'Who sees it')">
          <button type="button" role="radio" [class.on]="!draftFolder()" [attr.aria-checked]="!draftFolder()" (click)="draftFolder.set('')">{{ t('list.only_me', 'Only me') }}</button>
          <button type="button" role="radio" [class.on]="!!draftFolder()" [attr.aria-checked]="!!draftFolder()" (click)="draftFolder.set(board()?.folder || t('report.shared_folder', 'Shared'))">{{ t('list.everyone', 'Everyone') }}</button>
        </div>
        <span class="grow"></span>
        @if (!board()?.template) {<button type="button" class="btn icon" [attr.aria-label]="t('dash.delete', 'Delete the dashboard')" [title]="t('dash.delete', 'Delete the dashboard')" (click)="asking.set(true)"><app-i m="delete" /></button>}
        <button type="button" class="btn" (click)="editing.set(false)">{{ t('common.cancel', 'Cancel') }}</button>
        <button type="button" class="btn primary" [disabled]="!draftName().trim()" (click)="keep()">{{ t('common.done', 'Done') }}</button>
      } @else {
        <button type="button" class="db-name" #nb aria-haspopup="menu" [attr.aria-label]="t('dash.named', 'Dashboard: {name}', { name: board()?.name ?? '' })" (click)="names.toggle(nb)"><h1>{{ board()?.name ?? t('route.dashboards', 'Dashboards') }}</h1><app-i m="opens" [s]="14" [b]="true" /></button>
        <app-pop #names role="menu">
          @for (b of list(); track b.id) {<a role="menuitem" [class.on]="b.id === board()?.id" [routerLink]="['/dashboards', b.id]" queryParamsHandling="preserve"><app-i m="dashboard" [s]="18" />{{ b.name }}</a>}
          <hr /><button type="button" role="menuitem" (click)="create()"><app-i m="add" [s]="18" />{{ t('dash.new', 'New dashboard') }}</button>
        </app-pop>
        <span class="grow"></span>
        @if (tiles().length || !board()?.left_out) {<button type="button" class="btn icon only-phone db-re" [attr.aria-label]="t('dash.refresh', 'Refresh')" [title]="t('dash.refresh', 'Refresh')" (click)="ask()"><app-i m="refresh" /></button>}
        <div class="db-pick">
          @if (tiles().length || !board()?.left_out) {
          <button type="button" class="btn" #pb aria-haspopup="menu" [attr.aria-label]="t('dash.period', 'Period: {period}', { period: periodName() })" (click)="pm.toggle(pb)"><app-i m="date" [s]="18" />{{ periodName() }}<app-i m="opens" [s]="14" [b]="true" /></button>
          <app-pop #pm role="menu">@for (x of periods(); track x[0]) {<button type="button" role="menuitem" [class.on]="x[0] === period()" (click)="go({ p: x[0] })">{{ x[1] }}</button>}</app-pop>
          @if (!api.cat()?.alone) {
            <button type="button" class="btn" #wb aria-haspopup="menu" [attr.aria-label]="t('report.whose_is', 'Whose: {whose}', { whose: whoseName() })" (click)="wm.toggle(wb)">@if (whose() === 'all') {<app-i m="everyone" [s]="18" />} @else {<app-face [name]="whose() === 'mine' ? api.me()?.name : whoseName()" size="sm" [team]="whose().startsWith('team')" />}{{ whoseName() }}<app-i m="opens" [s]="14" [b]="true" /></button>
            <app-pop #wm role="menu" align="right">
              <button type="button" role="menuitem" [class.on]="whose() === 'all'" (click)="go({ w: null })"><app-i m="everyone" [s]="18" />{{ all() }}</button>
              <button type="button" role="menuitem" [class.on]="whose() === 'mine'" (click)="go({ w: 'mine' })"><app-face [name]="api.me()?.name" size="sm" />{{ t('report.me', 'Me') }}</button>
              @if (teams().length) {<hr />}
              @for (g of teams(); track g['id']) {<button type="button" role="menuitem" [class.on]="whose() === 'team:' + g['id']" (click)="go({ w: 'team:' + g['id'] })"><app-face [name]="g['name']" size="sm" [team]="true" />{{ g['name'] }}</button>}
            </app-pop>
          }
          <button type="button" class="btn icon hide-phone" [attr.aria-label]="t('dash.refresh', 'Refresh')" [title]="t('dash.refresh', 'Refresh')" (click)="ask()"><app-i m="refresh" /></button>
          }
          @if (board()?.may_change) {<button type="button" class="btn" (click)="edit()">{{ t('common.edit', 'Edit') }}</button>}
        </div>
      }
    </header>

    @switch (state()) {
      @case ('failed') {
        <div class="card state" role="alert"><app-i m="failed" [s]="24" /><h2>{{ t('dash.failed', 'The dashboard didn’t load') }}</h2><p>{{ said() }}</p><div class="state-a"><button type="button" class="btn" (click)="open()"><app-i m="refresh" [s]="18" />{{ t('common.try_again', 'Try again') }}</button></div></div>
      }
      @case ('lost') {
        <div class="card state" role="status"><app-i m="dashboard" [s]="24" /><h2>{{ t('dash.lost', 'No such dashboard') }}</h2><p>{{ said() }}</p><div class="state-a"><a class="btn primary" routerLink="/dashboards">{{ t('dash.another', 'Open another') }}</a></div></div>
      }
      @case ('loading') {
        <div class="db-grid" role="status" [attr.aria-label]="t('common.loading', 'Loading')">@for (w of [4, 1, 1, 1]; track $index) {<section class="card db-tile" [class]="'w' + w"><div class="db-th"><span class="skel" [style.width.px]="120"></span></div><div class="db-bone"><span class="skel bar" [style.width.%]="70"></span><span class="skel bar" [style.width.%]="100"></span><span class="skel bar" [style.width.%]="52"></span></div></section>}</div>
      }
      @case ('ready') {
        @if (!tiles().length && !editing() && board()?.left_out) {
          <div class="card state" role="status"><app-i m="hidden" [s]="24" /><h2>{{ t('dash.none_yours', 'Nothing on it is for your role') }}</h2><p>{{ t('report.ask_admin', 'An Admin can give your role access.') }}</p>
            <div class="state-a"><a class="btn primary" routerLink="/dashboards">{{ t('dash.another', 'Open another') }}</a></div></div>
        } @else if (!tiles().length && !editing()) {
          <div class="card state"><app-i m="dashboard" [s]="24" /><p>{{ t('dash.no_tiles', 'No tiles yet. Add one from a report.') }}</p>
            <div class="state-a">@if (board()?.may_change) {<button type="button" class="btn primary" (click)="edit()"><app-i m="add" [s]="18" />{{ t('dash.add_tile', 'Add a tile') }}</button>} @else {<a class="btn primary" routerLink="/reports">{{ t('route.reports', 'Reports') }}</a>}</div></div>
        }
        @if (!editing() && empties().size > 1) {
          <p class="db-empty"><app-i m="dashboard" [s]="18" /><span>{{ nothing() }}</span>@if (period() !== 'this_quarter') {<button type="button" class="btn sm" (click)="go({ p: 'this_quarter' })">{{ t('dash.this_quarter', 'This quarter') }}</button>}</p>
        }
        <div class="db-grid" [class.editing]="editing()">
          @for (it of tiles(); track it.k; let i = $index) {
            @if (editing() || empties().size < 2 || !empties().has(it.k)) {
            @let l = answers().get(it.k);
            @let a = value(l);
            @let k = kind(it, a);
            <section class="card db-tile" [id]="'tile-' + it.k" [class]="'w' + it.width" [class.hero]="hero(it, k)" [class.lift]="moving()?.k === it.k" [attr.data-tile]="it.k" [attr.aria-label]="title(it)">
              <div class="db-th">
                @if (editing()) {<button type="button" class="db-grip hide-phone" [attr.aria-label]="t('dash.drag', 'Drag to move')" [title]="t('dash.drag', 'Drag to move')" (pointerdown)="grab($event, it)"><app-i m="drag" [s]="18" /></button>}
                @if (editing()) {
                  <input class="in db-title" [attr.aria-label]="t('dash.title_of', 'Title of {tile}', { tile: title(it) })" [placeholder]="it.report?.name ?? t('dash.title', 'Title')" [value]="it.title" #tt (input)="retitle(i, tt.value)" />
                } @else {
                  <h2><a [routerLink]="['/reports', it.report_id]" [queryParams]="{ p: period(), w: whose() === 'all' ? null : whose() }">{{ title(it) }}</a>@if (when(it); as w) {<span class="db-when">{{ w }}</span>}</h2>
                }
                @if (editing()) {
                  <span class="db-tools">
                    @if (quotable(it)) {<button type="button" class="btn sm" role="switch" [attr.aria-checked]="it.chart.target === 'quota'" [class.on]="it.chart.target === 'quota'" [title]="t('dash.quota_why', 'Draw it against the quota of whose it is')" (click)="aim(i)"><app-i [m]="it.chart.target === 'quota' ? 'done' : 'add'" [s]="14" [b]="true" />{{ t('dash.against_quota', 'Against the quota') }}</button>}
                    <button type="button" class="btn sm icon only-phone" [disabled]="i === 0" [attr.aria-label]="t('dash.move_up', 'Move {tile} up', { tile: title(it) })" (click)="shift(i, -1)"><app-i m="sorted-up" [s]="16" /></button>
                    <button type="button" class="btn sm icon only-phone" [disabled]="i === tiles().length - 1" [attr.aria-label]="t('dash.move_down', 'Move {tile} down', { tile: title(it) })" (click)="shift(i, 1)"><app-i m="sorted-down" [s]="16" /></button>
                    <button type="button" class="btn sm hide-phone" [attr.aria-label]="t('dash.width_of', 'Width of {tile}: {width}', { tile: title(it), width: widths()[it.width] })" [title]="t('dash.widen', 'Change its width')" (click)="widen(i)"><app-i m="columns" [s]="14" />{{ t('dash.width', 'Width: {width, lower}', { width: widths()[it.width] }) }}</button>
                    <button type="button" class="btn sm icon" [attr.aria-label]="t('dash.remove', 'Remove {tile}', { tile: title(it) })" [title]="t('common.remove', 'Remove')" (click)="drop(i)"><app-i m="remove" [s]="16" /></button>
                  </span>
                } @else if (a && a.count && !a.hidden?.length && k !== 'number' && !hero(it, k) && !multi(k, a) && !unadded(a)) {<b class="db-fig">{{ headline(a) }}</b>}
              </div>
              @switch (l?.state) {
                @case ('ready') {
                  @if (a!.hidden?.length) {
                    <div class="db-state"><app-hidden>{{ hiddenSaid(a!) }}</app-hidden></div>
                  } @else if (!a!.count) {
                    <div class="db-state"><span class="db-none">@if (it.chart.tone === 'late') {<app-i m="done" [s]="16" [b]="true" />{{ t('dash.none_late', 'None late') }}} @else {{{ quiet(it) }}}</span>@if (a!.unseen?.length) {<app-hidden>{{ named(a!.unseen!) }}</app-hidden>}</div>
                  } @else {
                    @if (hero(it, k)) {<div class="db-hl"><b class="db-big">{{ headline(a!) }}</b>@if (a!.target) {<span class="meta db-quota">{{ ofQuota(a!) }}<app-info [text]="quotasOf(a!)" /></span>}</div>}
                    @if (multi(k, a)) {
                      <div class="db-multis">
                        @for (v of a!.values; track $index) {
                          <div><p class="db-multi"><span class="meta">{{ v.label }}@if (v.hours) {<span class="db-hours" [title]="own(a!.lists)?.hours?.() ?? ''"> · {{ t('report.hours', 'business hours') }}</span>}</span><b>{{ reports.figure(a!.totals!.values[$index], v.kind) }}</b></p>
                            <app-chart [answer]="a!" kind="line" [figure]="$index" [compact]="true" (picked)="drill.set({ tile: it, picked: $event })" /></div>
                        }
                      </div>
                    } @else {
                      <app-chart [answer]="a!" [kind]="k" [running]="!!it.report?.definition?.running" [tone]="it.chart.tone ?? ''" [compact]="!hero(it, k)" (picked)="drill.set({ tile: it, picked: $event })" />
                    }
                    @if (foot(it, a!, k); as f) {<p class="db-foot"><span class="meta">{{ f[0] }}</span><b>{{ f[1] }}</b></p>}
                    @if (a!.unseen?.length) {<p class="db-foot"><app-hidden>{{ named(a!.unseen!) }}</app-hidden></p>}
                  }
                }
                @case ('failed') {
                  @if (status(l) === 400 && gone(l)) {
                    <div class="db-state"><app-i m="report" [s]="20" /><span>{{ t('dash.field_gone', 'A field it reads is gone') }}</span><a class="btn sm" [routerLink]="['/reports', it.report_id]">{{ t('dash.fix', 'Fix the report') }}</a></div>
                  } @else if (status(l) === 400) {
                    <div class="db-state"><app-i m="slow" [s]="20" /><span>{{ t('report.too_much', 'Too much to draw quickly') }}</span><a class="btn sm" [routerLink]="['/reports', it.report_id]">{{ t('dash.narrow', 'Narrow the report') }}</a></div>
                  } @else if (status(l) === 403) {
                    <div class="db-state"><app-hidden>{{ t('dash.not_yours', 'Not yours to see') }}</app-hidden></div>
                  } @else {
                    <div class="db-state" role="alert"><app-i m="failed" [s]="20" /><span>{{ t('setup.tile.failed_load', 'Didn’t load') }}</span><button type="button" class="btn sm" (click)="askOne(it)"><app-i m="refresh" [s]="16" />{{ t('common.try_again', 'Try again') }}</button></div>
                  }
                }
                @default {
                  <div class="db-bone" role="status" [attr.aria-label]="t('common.loading', 'Loading')">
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
            <button type="button" class="card db-add" #ab aria-haspopup="menu" (click)="adder.toggle(ab)"><app-i m="add" [s]="20" [b]="true" />{{ t('dash.add_tile', 'Add a tile') }}</button>
            <app-pop #adder role="menu">
              <div class="cmenu-h">{{ t('dash.a_report', 'A report') }}</div>
              @for (r of offered(); track r.id) {<button type="button" role="menuitem" (click)="add(r)"><app-i m="report" [s]="18" />{{ r.name }}</button>}
              <hr /><a role="menuitem" routerLink="/reports/new"><app-i m="add" [s]="18" />{{ t('report.new', 'New report') }}</a>
            </app-pop>
          }
        </div>
      }
    }

    <ui-dialog [heading]="drill() ? title(drill()!.tile) + ' · ' + drill()!.picked.label : ''" [open]="!!drill()" (closed)="drill.set(undefined)">
      @if (drill(); as d) {
        <div class="dialog-body rp-drill">
          <p class="rp-dfig"><b>{{ noun(d.picked.cell.count, d.tile) }}</b>@for (v of value(answers().get(d.tile.k))?.values ?? []; track $index) {@if (v.fn !== 'count' || v.field) {<span>{{ v.label }} <b>{{ reports.figure(d.picked.cell.values[$index], v.kind, true) }}</b></span>}}
            <a class="rp-lnk" [routerLink]="['/reports', d.tile.report_id]" [queryParams]="{ p: period(), w: whose() === 'all' ? null : whose() }">{{ t('dash.open_report', 'Open the report') }}</a></p>
          <app-report-rows [def]="d.tile.report!.definition" [of]="d.tile.report_id" [lists]="value(answers().get(d.tile.k))!.lists" [at]="at(d.picked)" [period]="period()" [whose]="whose()" [limit]="25" [fit]="true" />
        </div>
      }
    </ui-dialog>
    <ui-dialog [heading]="t('dash.delete_ask', 'Delete this dashboard?')" [open]="asking()" (closed)="asking.set(false)">
      <div class="dialog-form">
        <div class="dialog-body"><p>{{ t('dash.delete_what', '“{name}” goes for everyone who could open it. Its reports stay.', { name: board()?.name }) }}</p></div>
        <footer class="dialog-foot"><span class="grow"></span><button type="button" class="btn" (click)="asking.set(false)">{{ t('move.undo.keep', 'Keep it') }}</button><button type="button" class="btn primary" (click)="remove()">{{ t('common.delete', 'Delete') }}</button></footer>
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
  protected readonly t = t;

  protected readonly periods = computed(() => {
    const also = (...tokens: string[]) => (this.api.cat()?.company.fiscal_year_month !== 1 ? tokens : []);
    return ['this_quarter', ...also('this_calendar_quarter'), 'this_month', 'last_30_days', 'last_90_days', 'last_quarter', ...also('last_calendar_quarter'), 'last_month', 'this_year', ...also('this_calendar_year')]
      .map(k => [k, spanSaid(this.api, k)] as [string, string]);
  });
  protected readonly widths = widths;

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
    return w === 'all' ? this.all() : w === 'mine' ? t('report.me', 'Me') : (this.teams().find(g => `team:${g['id']}` === w)?.['name'] ?? t('report.team', 'Team'));
  });
  protected all() { return allOf(this.api); }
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

  protected async open() {
    this.state.set('loading');
    this.editing.set(false);
    try {
      this.list.set(await this.reports.dashboards());
      if (!this.id()) {
        const last = +(localStorage.getItem(`${app.id}.dashboard`) ?? 0), want = own('*')?.boards?.[this.shell.app()];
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
    this.placed.set((b.tiles ?? []).map(it => ({ ...it, chart: it.chart ?? {}, k: ++this.next })));
    this.state.set('ready');
  }

  protected go(q: Rec) { this.router.navigate([], { queryParams: q, queryParamsHandling: 'merge' }); }

  protected ask() {
    const mine = ++this.asked;
    for (const it of this.placed()) this.askOne(it, mine);
  }
  protected async askOne(it: Placed, mine = this.asked) {
    const set = (l: Load) => mine === this.asked && this.answers.update(m => new Map(m).set(it.k, l));
    if (!this.answers().get(it.k)) set({ state: 'loading' });
    try {
      set({ state: 'ready', value: await this.reports.run(it.report_id, { period: this.period(), whose: this.whose() === 'all' ? undefined : this.whose(), target: it.chart.target }) });
    } catch (e) {
      set({ state: 'failed', said: refusal(e).lines.map(l => l.text).join(' '), status: refusal(e).status, field: refusal(e).lines.find(l => l.field)?.field });
    }
  }

  protected readonly named = list;
  protected readonly own = own;
  protected readonly hiddenSaid = hiddenSaid;
  protected value(l: Load | undefined) { return l?.state === 'ready' ? l.value : undefined; }
  protected status(l: Load | undefined) { return l?.state === 'failed' ? l.status : 0; }
  protected title(it: Tile) { return it.title || it.report?.name || t('route.report', 'Report'); }
  protected kind(it: Tile, a: Answer | undefined): ChartKind {
    if (it.chart.chart) return it.chart.chart;
    const d = it.report?.definition;
    if (!d) return 'bars';
    const first = d.rows?.[0] ? this.reports.field(d, d.rows[0].field) : undefined;
    if (!a && !d.chart && first && ['date', 'datetime'].includes(this.api.kind(first.field))) return 'line';
    return chosen(d, a, this.api);
  }
  protected hero(it: Tile, k: ChartKind) { return it.width === 4 && k === 'line' && (it.report?.definition.values?.length ?? 0) < 2; }
  protected headline(a: Answer) { return this.reports.headline(a); }
  protected ofQuota(a: Answer) {
    return t('dash.of_quota', '{share} of a {target} quota', { share: pct(Number(a.totals?.values[0] ?? 0) / a.target!), target: this.reports.figure(a.target, 'currency', true) });
  }
  protected quotasOf(a: Answer) {
    return t('dash.quotas', 'Quotas for {period, lower}: {people}, added up.', { period: this.periodName(), people: list((a.quotas ?? []).map(q => t('dash.quota_of', '{name} {amount}', { name: q.name, amount: this.reports.figure(q.amount, 'currency', true) }))) });
  }
  protected emptyNames() { return list(this.placed().filter(it => this.empties().has(it.k)).map(it => this.title(it))); }
  protected multi(k: ChartKind, a: Answer | undefined) { return k === 'line' && !!a && a.values.length > 1 && !a.columns; }
  protected noun(n: number, it: Placed) { const a = this.value(this.answers().get(it.k)); return counted(n, a?.noun); }
  protected at(p: Picked) { return JSON.stringify(p.at); }
  protected foot(it: Tile, a: Answer, k: ChartKind): [string, string] | undefined {
    if (k === 'number' || (k === 'line' && !a.columns)) return undefined;
    if (a.values.length > 1 && a.totals?.values[1] != null && !unadded(a, 1)) return [a.values[1].label, this.reports.figure(a.totals.values[1], a.values[1].kind)];
    return a.values.length && a.values[0].fn !== 'count' ? [nouns(a), num(a.count)] : undefined;
  }
  protected readonly unadded = unadded;
  protected readonly empties = computed(() => {
    const out = new Set<number>();
    for (const it of this.placed()) {
      const a = this.value(this.answers().get(it.k));
      if (a && !a.count && !a.hidden?.length && it.chart.tone !== 'late' && it.report?.definition.date !== '-') out.add(it.k);
    }
    return out;
  });
  protected nothing() {
    const period = lower(this.periodName()), every = this.empties().size === this.placed().length;
    if (every) return this.whose() === 'mine' ? t('dash.nothing_mine', 'Nothing of yours {period}', { period }) : t('dash.nothing', 'Nothing {period}', { period });
    return t('dash.nothing_in', '{mine, select, yes {Nothing of yours {period} in {tiles}} other {Nothing {period} in {tiles}}}', { mine: this.whose() === 'mine' ? 'yes' : 'no', period, tiles: this.emptyNames() });
  }
  protected gone(l: Load | undefined) { return l?.state === 'failed' ? l.field : undefined; }
  protected when(it: Tile) {
    const d = it.report?.definition;
    if (!d) return '';
    if (d.date === '-') return t('dash.now', 'now');
    const on = d.date || d.filters?.find(f => ['date', 'datetime'].includes(this.api.field(d.object, f.field)?.type ?? ''))?.field || 'created_at';
    const period = lower(this.periodName());
    return on === 'created_at' ? t('dash.made', 'made {period}', { period }) : t('dash.dated', '{field, lower} {period}', { field: this.reports.field(d, on)?.label ?? on, period });
  }
  protected quotable(it: Tile) { const d = it.report?.definition; const quota = d && own(d.object)?.quota; return !!quota && (d.values ?? []).some(v => v.field === quota && v.fn === 'sum'); }
  protected retitle(i: number, title: string) { this.draft.update(all => all.map((it, at) => (at === i ? { ...it, title: title.trim() } : it))); }
  protected aim(i: number) {
    this.draft.update(all => all.map((it, at) => (at === i ? { ...it, chart: { ...it.chart, target: it.chart.target === 'quota' ? undefined : 'quota' } } : it)));
    this.askOne(this.draft()[i]);
  }
  protected quiet(it: Tile) { return it.report?.definition.date === '-' ? t('dash.nothing_show', 'Nothing to show') : t('dash.nothing', 'Nothing {period}', { period: lower(this.periodName()) }); }

  protected async edit() {
    const b = this.board()!;
    this.draft.set(this.placed().map(it => ({ ...it })));
    this.draftName.set(b.name);
    this.draftFolder.set(b.folder);
    this.editing.set(true);
    this.reports.list().then(l => this.offered.set(l.reports), () => {});
  }
  protected shift(i: number, by: number) {
    this.draft.update(all => { const out = [...all]; [out[i], out[i + by]] = [out[i + by], out[i]]; return out; });
  }
  protected widen(i: number) { this.draft.update(all => all.map((it, at) => (at === i ? { ...it, width: (it.width % 4) + 1 } : it))); }
  protected drop(i: number) { this.draft.update(all => all.filter((_, at) => at !== i)); }
  protected add(r: Saved) {
    const it: Placed = { report_id: r.id, title: '', chart: {}, width: 1, height: 1, report: r, k: ++this.next };
    this.draft.update(all => [...all, it]);
    this.askOne(it);
  }
  protected grab(e: PointerEvent, it: Placed) {
    e.preventDefault();
    this.moving.set(it);
  }
  protected dragged(e: PointerEvent) {
    const it = this.moving();
    if (!it) return;
    const over = document.elementFromPoint(e.clientX, e.clientY)?.closest('[data-tile]')?.getAttribute('data-tile');
    if (!over || +over === it.k) return;
    this.draft.update(all => {
      const from = all.findIndex(x => x.k === it.k), to = all.findIndex(x => x.k === +over), out = [...all];
      out.splice(to, 0, ...out.splice(from, 1));
      return out;
    });
  }
  protected async keep() {
    try {
      const kept = await this.reports.saveDashboard({ id: this.board()!.id, name: this.draftName().trim(), folder: this.draftFolder(), tiles: this.draft().map(({ k, report, ...it }) => it) });
      this.editing.set(false);
      this.show(kept);
      this.list.set(await this.reports.dashboards());
    } catch (e) {
      this.toasts.show(refusal(e).lines.map(l => l.text).join(' '));
    }
  }
  protected async create() {
    try {
      const made = await this.reports.saveDashboard({ name: t('dash.new', 'New dashboard'), folder: '', tiles: [] });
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
