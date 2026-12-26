import { Component, ElementRef, ViewEncapsulation, computed, effect, inject, input, signal, untracked, viewChild } from '@angular/core';
import { Router, RouterLink } from '@angular/router';
import { again } from '../again';
import { Api, Field, Rec, Standing, refusal } from '../api';
import { list, lower } from '../format';
import { Asks, asked, starts } from '../gadgets/asks';
import { Gallery } from '../gadgets/gallery';
import { gadgetKind } from '../gadgets/kind';
import { t } from '../i18n';
import { spanSaid } from '../list/filters';
import { app } from '../manifest';
import { Face, Glyph, Info } from '../marks/marks';
import { Pop } from '../marks/pop';
import { Picked } from '../plots/plot';
import { ShareButton, Star } from '../share/share';
import { Shell } from '../shell/shell';
import { Answer, ChartKind, Dashboard, Definition, Gadget, Kind, ReportsApi, Saved, Tile, allOf, chosen, counted, own, unadded } from './api';
import { ReportRows } from './rows';
import { Load, TileBody, hero, multi } from './tile';
import { Dialog, Toasts } from '../../ui';

type Placed = Tile & { k: number };
const widths = () => ['', t('dash.third', 'A third'), t('dash.half', 'Half'), t('dash.two_thirds', 'Two thirds'), t('dash.full', 'Full width')];
const spans = [0, 2, 3, 4, 6], step = 120, each = 5 * 60_000, showing = 30_000;

@Component({
  selector: 'app-dashboards',
  imports: [Asks, Dialog, Face, Gallery, Glyph, Info, Pop, ReportRows, RouterLink, ShareButton, Star, TileBody],
  styleUrls: ['./reports.css', './dashboards.css', '../gadgets/gadgets.css'],
  encapsulation: ViewEncapsulation.None,
  host: { '[class.db-wall]': 'wall()', '[attr.data-look]': "wall() ? 'dark' : null", '(document:pointermove)': 'dragged($event)', '(document:pointerup)': 'moving.set(undefined); sizing = undefined', '(document:keydown)': 'key($event)', '(document:fullscreenchange)': 'left()' },
  template: `
    <header class="db-head">
      @if (editing()) {
        <input class="in db-rename" [attr.aria-label]="t('dash.name', 'The dashboard’s name')" [value]="draftName()" #dn (input)="draftName.set(dn.value)" />
        <button type="button" class="btn quiet" #dp aria-haspopup="menu" [title]="t('dash.opens_on', 'The period it opens with')" (click)="dpm.toggle(dp)"><app-i m="date" [s]="18" />{{ periodSaid(draftPeriod()) }}<app-i m="opens" [s]="14" [b]="true" /></button>
        <app-pop #dpm role="menu">@for (x of periods(); track x[0]) {<button type="button" role="menuitem" [class.on]="x[0] === draftPeriod()" (click)="draftPeriod.set(x[0])">{{ x[1] }}</button>}</app-pop>
        <span class="grow"></span>
        @if (!board()?.template && board()?.may_give) {<button type="button" class="btn icon" [attr.aria-label]="t('dash.delete', 'Delete the dashboard')" [title]="t('dash.delete', 'Delete the dashboard')" (click)="asking.set(true)"><app-i m="delete" /></button>}
        <button type="button" class="btn" (click)="editing.set(false)">{{ t('common.cancel', 'Cancel') }}</button>
        <button type="button" class="btn primary" [disabled]="!draftName().trim()" (click)="keep()">{{ t('common.done', 'Done') }}</button>
      } @else if (wall()) {
        <h1>{{ board()?.name }}</h1><span class="grow"></span>
        @if (list().length > 1) {
          <button type="button" class="btn quiet icon" [attr.aria-label]="t('dash.previous', 'The dashboard before')" (click)="turn(-1)"><app-i m="back" /></button>
          <button type="button" class="btn quiet icon" [attr.aria-pressed]="playing()" [attr.aria-label]="t('dash.play', 'Show each in turn')" [title]="t('dash.play', 'Show each in turn')" (click)="playing.set(!playing())"><app-i [m]="playing() ? 'held' : 'refresh'" /></button>
          <button type="button" class="btn quiet icon" [attr.aria-label]="t('dash.next', 'The next dashboard')" (click)="turn(1)"><app-i m="go" /></button>
        }
        <button type="button" class="btn quiet icon" [attr.aria-label]="t('dash.leave_wall', 'Leave full screen')" [title]="t('dash.leave_wall', 'Leave full screen')" (click)="unwall()"><app-i m="close" /></button>
      } @else {
        <button type="button" class="db-name" #nb aria-haspopup="menu" [attr.aria-label]="t('dash.named', 'Dashboard: {name}', { name: board()?.name ?? '' })" (click)="names.toggle(nb)"><h1>{{ board()?.name ?? t('route.dashboards', 'Dashboards') }}</h1><app-i m="opens" [s]="14" [b]="true" /></button>
        <app-pop #names role="menu">
          @for (b of ordered(); track b.id) {<a role="menuitem" [class.on]="b.id === board()?.id" [routerLink]="['/dashboards', b.id]" queryParamsHandling="preserve"><app-i [m]="b.is_starred ? 'starred' : b.is_start ? 'home' : 'dashboard'" [s]="18" />{{ b.name }}</a>}
          <hr /><button type="button" role="menuitem" (click)="create()"><app-i m="add" [s]="18" />{{ words.create() }}</button>
        </app-pop>
        @if (board(); as b) {<app-star kind="dashboard" [id]="b.id" [name]="b.name" [starred]="!!b.is_starred" (changed)="starred(b, $event)" />
        @if (b.may_change && !api.cat()?.alone) {<app-share kind="dashboard" [id]="b.id" [standing]="b" [ready]="!!b.template" (changed)="reshared($event)" />}}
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
          @if (board(); as b) {
            <button type="button" class="btn icon" #mo aria-haspopup="menu" [attr.aria-label]="t('dash.more', 'Copy, full screen and more')" [title]="t('dash.more', 'Copy, full screen and more')" (click)="mom.toggle(mo)"><app-i m="more" /></button>
            <app-pop #mom role="menu" align="right">
              <button type="button" role="menuitem" class="hide-phone" (click)="walled()"><app-i m="wall" [s]="18" />{{ t('dash.wall', 'Full screen') }}</button>
              <button type="button" role="menuitem" (click)="copy()"><app-i m="copy" [s]="18" />{{ t('dash.copy', 'Make a copy') }}</button>
              @if (api.me()?.is_admin && !api.cat()?.alone) {<button type="button" role="menuitem" [class.on]="b.is_start" (click)="begin(b)"><app-i m="home" [s]="18" />{{ b.is_start ? t('dash.is_start', 'Everyone starts here') : t('dash.start', 'Start everyone here') }}@if (b.is_start) {<app-i m="done" [s]="16" class="cur" />}</button>}
            </app-pop>
          }
          @if (board()?.may_change) {<button type="button" class="btn" (click)="edit()">{{ t('common.edit', 'Edit') }}</button>}
          <button type="button" class="btn primary hide-phone" (click)="create()">{{ words.create() }}</button>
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
          <div class="card state"><app-i m="dashboard" [s]="24" /><p>{{ t('dash.nothing_on', 'Nothing on it yet') }}</p>
            <div class="state-a">@if (board()?.may_change) {<button type="button" class="btn primary" (click)="edit(true)"><app-i m="add" [s]="18" />{{ words.add() }}</button>} @else {<a class="btn primary" routerLink="/reports">{{ t('route.reports', 'Reports') }}</a>}</div></div>
        }
        @if (!editing() && empties().size > 1) {
          <p class="db-empty"><app-i m="dashboard" [s]="18" /><span>{{ nothing() }}</span>@if (period() !== 'this_quarter') {<button type="button" class="btn sm" (click)="go({ p: 'this_quarter' })">{{ t('dash.this_quarter', 'This quarter') }}</button>}</p>
        }
        <div class="db-grid" #grid [class.editing]="editing()">
          @for (it of tiles(); track it.k; let i = $index) {
            @if (editing() || empties().size < 2 || !empties().has(it.k)) {
            @let l = answers().get(it.k);
            @let a = value(l, it);
            @let k = kind(it, a);
            @let asks = asksOf(it);
            @let shut = !editing() && folded().has(it.id!);
            <section class="card db-tile" [id]="'tile-' + it.k" [class]="shut ? 'w' + it.width + ' shut' : 'w' + it.width + ' h' + it.height" [class.hero]="hero(it, k) && !setting().has(it.k) && !shut" [class.lift]="moving()?.k === it.k" [attr.data-tile]="it.k" [attr.aria-label]="title(it)">
              <div class="db-th">
                @if (editing()) {
                  <button type="button" class="db-grip hide-phone" [attr.aria-label]="t('dash.drag', 'Drag to move')" [title]="t('dash.drag', 'Drag to move')" (pointerdown)="grab($event, it)" (keydown)="walk($event, i)"><app-i m="drag" [s]="18" /></button>
                  <input class="in db-title" [attr.aria-label]="t('dash.title_of', 'Title of {tile}', { tile: title(it) })" [placeholder]="called(it)" [value]="it.title" #tt (input)="change(i, { title: tt.value.trim() })" />
                  <span class="db-tools">
                    @if (quotable(it)) {<button type="button" class="btn sm" role="switch" [attr.aria-checked]="it.chart.target === 'quota'" [class.on]="it.chart.target === 'quota'" [title]="t('dash.quota_why', 'Draw it against the quota of whose it is')" (click)="aim(i)"><app-i [m]="it.chart.target === 'quota' ? 'done' : 'add'" [s]="14" [b]="true" />{{ t('dash.against_quota', 'Against the quota') }}</button>}
                    @if (asks.length) {<button type="button" class="btn sm icon" [attr.aria-pressed]="setting().has(it.k)" [attr.aria-label]="t('dash.settings_of', 'What {tile} shows', { tile: title(it) })" [title]="t('dash.settings', 'What it shows')" (click)="set(it)"><app-i m="adjust" [s]="16" /></button>}
                    <button type="button" class="btn sm icon only-phone" [disabled]="i === 0" [attr.aria-label]="t('dash.move_up', 'Move {tile} up', { tile: title(it) })" (click)="shift(i, -1)"><app-i m="sorted-up" [s]="16" /></button>
                    <button type="button" class="btn sm icon only-phone" [disabled]="i === tiles().length - 1" [attr.aria-label]="t('dash.move_down', 'Move {tile} down', { tile: title(it) })" (click)="shift(i, 1)"><app-i m="sorted-down" [s]="16" /></button>
                    <button type="button" class="btn sm hide-phone" [attr.aria-label]="t('dash.width_of', 'Width of {tile}: {width}', { tile: title(it), width: widths()[it.width] })" [title]="t('dash.widen', 'Change its width')" (click)="change(i, { width: (it.width % 4) + 1 })"><app-i m="columns" [s]="14" />{{ t('dash.width', 'Width: {width, lower}', { width: widths()[it.width] }) }}</button>
                    <button type="button" class="btn sm icon" [attr.aria-label]="t('dash.remove', 'Remove {tile}', { tile: title(it) })" [title]="t('common.remove', 'Remove')" (click)="drop(i)"><app-i m="remove" [s]="16" /></button>
                  </span>
                } @else {
                  @let to = link(it, l);
                  <h2>@if (to) {<a [routerLink]="to.path" [queryParams]="to.query">{{ title(it) }}</a>} @else {{{ title(it) }}}@if (it.how; as how) {<app-info [text]="how" />}@if (when(it); as w) {<span class="db-when">{{ w }}</span>}</h2>
                  @if (a && a.count && !a.hidden?.length && k !== 'number' && !hero(it, k) && !multi(k, a) && !unadded(a)) {<b class="db-fig" [class.found]="a.says?.length" [class.behind]="a.kind && a.says?.[0]?.tone === 'late'">{{ headline(a, k) }}</b>}
                  <button type="button" class="btn quiet icon sm db-fold" [attr.aria-expanded]="!shut" [attr.aria-label]="shut ? t('dash.unfold', 'Open {tile}', { tile: title(it) }) : t('dash.fold', 'Fold {tile}', { tile: title(it) })" [title]="shut ? t('dash.open_it', 'Open') : t('dash.fold_it', 'Fold')" (click)="turnOver(it.id!)"><app-i [m]="shut ? 'opens' : 'folds'" [s]="14" [b]="true" /></button>
                }
              </div>
              @if (editing()) {<input class="in db-about" maxlength="200" [attr.aria-label]="t('dash.about_of', 'Description of {tile}', { tile: title(it) })" [placeholder]="t('dash.about', 'Description')" [value]="it.chart.about ?? ''" #ab (input)="change(i, { chart: { ...it.chart, about: ab.value.trim() || undefined } })" />} @else if (it.chart.about && !shut) {<p class="db-about meta">{{ it.chart.about }}</p>}
              @if (editing() && setting().has(it.k)) {<app-asks class="db-asks" [asks]="asks" [told]="told(it)" (toldChange)="tell(i, $event)" />}
              @else if (!shut) {<app-tile-body [tile]="it" [load]="l" [kind]="k" [period]="period() ? periodName() : ''" [mine]="editing()" (picked)="press(it, $event)" (again)="askOne(it)" (set)="set(it)" />}
              @if (editing()) {<button type="button" class="db-size hide-phone" [attr.aria-label]="t('dash.size_of', 'Size of {tile}: {width}, {height} high', { tile: title(it), width: widths()[it.width], height: it.height })" [title]="t('dash.size', 'Drag to change its size')" (pointerdown)="hold($event, i)" (keydown)="grow($event, i)"></button>}
            </section>
            }
          }
          @if (editing()) {<button type="button" class="card db-add" (click)="adding.set(true)"><app-i m="add" [s]="20" [b]="true" />{{ words.add() }}</button>}
        </div>
        <p class="sr-only" role="status">{{ moved() }}</p>
      }
    }

    <ui-dialog [heading]="words.add()" [open]="adding()" (closed)="adding.set(false)">
      @if (adding() && offered(); as o) {<div class="dialog-body"><app-gallery [gadgets]="o.gadgets" [kinds]="o.kinds" [reports]="o.reports" [pictured]="pictured" (gadget)="put({ gadget: $event })" (kind)="put({ kind: $event })" (report)="put({ report: $event })" /></div>}
    </ui-dialog>
    <ui-dialog [heading]="drill() ? title(drill()!.tile) + ' · ' + drill()!.picked.label : ''" [open]="!!drill()" (closed)="drill.set(undefined)">
      @if (drill(); as d) {
        @let a = value(answers().get(d.tile.k), d.tile);
        <div class="dialog-body rp-drill">
          <p class="rp-dfig"><b>{{ noun(d.picked.cell.count, d.tile) }}</b>@for (v of a?.values ?? []; track $index) {@if ((v.fn !== 'count' || v.field) && d.picked.cell.values[$index] != null) {<span>{{ v.label }} <b>{{ reports.figure(d.picked.cell.values[$index], v.kind, true) }}</b></span>}}
            @if (d.tile.report_id) {<a class="rp-lnk" [routerLink]="['/reports', d.tile.report_id]" [queryParams]="boardQuery()">{{ t('dash.open_report', 'Open the report') }}</a>}</p>
          <app-report-rows [def]="definition(d.tile)!" [of]="d.tile.report_id ?? definition(d.tile)!" [lists]="a!.lists" [at]="at(d.picked)" [period]="period()" [whose]="whose()" [limit]="25" [fit]="true" />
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
  private readonly host: HTMLElement = inject(ElementRef).nativeElement;
  private readonly grid = viewChild<ElementRef<HTMLElement>>('grid');
  protected readonly t = t;

  protected readonly periods = computed(() => {
    const also = (...tokens: string[]) => (this.api.cat()?.company.fiscal_year_month !== 1 ? tokens : []);
    return ['', 'this_quarter', ...also('this_calendar_quarter'), 'this_month', 'last_30_days', 'last_90_days', 'last_quarter', ...also('last_calendar_quarter'), 'last_month', 'this_year', ...also('this_calendar_year')]
      .map(k => [k, k ? this.periodSaid(k) : t('dash.each_own', 'Each its own')] as [string, string]);
  });
  protected periodSaid(k: string) { return k ? spanSaid(this.api, k) : t('dash.dates', 'Dates'); }
  protected readonly widths = widths;

  readonly id = input<string>();
  readonly p = input<string>();
  readonly w = input<string>();

  protected readonly list = signal<Dashboard[]>([]);
  protected readonly ordered = computed(() => [...this.list()].sort((a, b) => +!!b.is_starred - +!!a.is_starred));
  protected readonly board = signal<Dashboard | undefined>(undefined);
  protected readonly state = signal<'loading' | 'ready' | 'failed' | 'lost'>('loading');
  protected readonly said = signal('');
  protected readonly placed = signal<Placed[]>([]);
  protected readonly answers = signal(new Map<number, Load>());
  protected readonly teams = signal<Rec[]>([]);
  protected readonly editing = signal(false);
  protected readonly adding = signal(false);
  protected readonly setting = signal(new Set<number>());
  protected readonly draft = signal<Placed[]>([]);
  private began: Placed[] = [];
  protected readonly draftName = signal('');
  protected readonly draftPeriod = signal('');
  protected readonly offered = signal<{ gadgets: Gadget[]; kinds: Kind[]; reports: Saved[] } | undefined>(undefined);
  protected readonly asking = signal(false);
  protected readonly drill = signal<{ tile: Placed; picked: Picked } | undefined>(undefined);
  protected readonly moving = signal<Placed | undefined>(undefined);
  protected readonly moved = signal('');
  protected readonly wall = signal(false);
  protected readonly playing = signal(false);
  protected sizing?: { at: number; left: number; top: number };
  private next = 0;
  private asked = 0;

  protected readonly period = computed(() => { const p = this.p() ?? this.board()?.period ?? 'this_quarter'; return this.periods().some(x => x[0] === p) ? p : 'this_quarter'; });
  protected readonly periodName = computed(() => this.periodSaid(this.period()));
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
    effect(clean => {
      let soon = 0;
      const refresh = again(() => this.ask());
      const stop = this.api.onChange(object => {
        if (!this.editing() && !soon && object !== 'notification') soon = window.setTimeout(() => { soon = 0; refresh(); }, 4000);
      });
      const often = setInterval(() => !document.hidden && !this.editing() && refresh(), each);
      clean(() => { stop(); clearTimeout(soon); clearInterval(often); });
    });
    effect(clean => {
      if (!this.playing()) return;
      const turning = setInterval(() => this.turn(1), showing);
      clean(() => clearInterval(turning));
    });
  }

  protected async open() {
    if (!this.wall()) this.state.set('loading');
    this.editing.set(false);
    try {
      this.list.set(await this.reports.dashboards());
      if (!this.id()) {
        const last = +(localStorage.getItem(`${app.id}.dashboard`) ?? 0), want = own('*')?.boards?.[this.shell.app()], all = this.list();
        const to = all.find(b => b.id === last) ?? all.find(b => b.is_start) ?? all.find(b => b.template === want) ?? all[0];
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

  protected async ask() {
    const mine = ++this.asked;
    await Promise.all(this.placed().map(it => this.askOne(it, mine)));
  }
  protected async askOne(it: Placed, mine = this.asked) {
    const set = (l: Load) => mine === this.asked && this.answers.update(m => new Map(m).set(it.k, l));
    if (!this.answers().get(it.k)) set({ state: 'loading' });
    try {
      const of = it.report_id ?? this.definition(it);
      set({ state: 'ready', value: await (of ? this.reports.run(of, { period: this.period() || undefined, whose: this.whose() === 'all' ? undefined : this.whose(), target: it.chart.target }) : this.reports.gadget(it.kind, it.settings)) });
    } catch (e) {
      set({ state: 'failed', said: refusal(e).lines.map(l => l.text).join(' '), status: refusal(e).status, field: refusal(e).lines.find(l => l.field)?.field });
    }
  }

  // What someone folds is their own, and there again when they come back.
  private readonly foldedAt = `${app.id}.folded`;
  protected readonly folded = signal(new Set<number>(this.api.browser ? JSON.parse(localStorage.getItem(this.foldedAt) ?? '[]') : []));
  protected turnOver(id: number) {
    this.folded.update(was => { const now = new Set(was); if (!now.delete(id)) now.add(id); return now; });
    localStorage.setItem(this.foldedAt, JSON.stringify([...this.folded()]));
  }

  protected readonly hero = hero;
  protected readonly multi = multi;
  protected readonly unadded = unadded;
  protected definition(it: Tile) { return (it.report?.definition ?? it.settings?.['definition']) as Definition | undefined; }
  protected value(l: Load | undefined, it: Tile) { return l?.state === 'ready' && it.kind === 'report' ? (l.value as Answer) : undefined; }
  protected called(it: Tile) { return it.report?.name || it.called || t('route.report', 'Report'); }
  private listed(it: Tile) { const l = this.answers().get((it as Placed).k); return it.kind !== 'report' && l?.state === 'ready' ? (l.value as Rec)['name'] : ''; }
  protected title(it: Tile) { return it.title || (it.kind === 'list' && this.listed(it)) || this.called(it); }
  private kindOf(it: Tile) { const def = this.definition(it); return def ? this.reports.kinds().find(k => k.name === def.kind) : this.offered()?.gadgets.find(g => g.name === it.kind); }
  protected kind(it: Tile, a: Answer | undefined): ChartKind {
    if (it.chart.chart) return it.chart.chart;
    const d = this.definition(it);
    if (!d) return 'bars';
    const first = d.rows?.[0] ? this.reports.field(d, d.rows[0].field) : undefined;
    if (!a && !d.chart && first && ['date', 'datetime'].includes(this.api.kind(first.field))) return 'line';
    return chosen(d, a, this.api);
  }
  protected headline(a: Answer, k: ChartKind) { return a.kind ? (k === 'burn' ? '' : (a.says?.[0]?.text ?? '')) : this.reports.headline(a); }
  protected boardQuery() { return { p: this.period() || null, w: this.whose() === 'all' ? null : this.whose() }; }
  protected link(it: Tile, l: Load | undefined): { path: unknown[]; query?: Rec } | undefined {
    if (it.report_id) return { path: ['/reports', it.report_id], query: this.boardQuery() };
    if (it.kind === 'report') return { path: ['/reports', 'new'], query: { d: JSON.stringify(this.definition(it)) } };
    return l?.state === 'ready' ? gadgetKind(it.kind)?.link?.(it, l.value) : undefined;
  }
  protected emptyNames() { return list(this.placed().filter(it => this.empties().has(it.k)).map(it => this.title(it))); }
  protected noun(n: number, it: Placed) { const a = this.value(this.answers().get(it.k), it); return counted(n, a?.noun); }
  protected at(p: Picked) { return JSON.stringify(p.at); }
  protected readonly empties = computed(() => {
    const out = new Set<number>();
    for (const it of this.placed()) {
      const a = this.value(this.answers().get(it.k), it);
      if (a && !a.kind && !a.count && !a.hidden?.length && it.chart.tone !== 'late' && it.report?.definition.date !== '-' && this.period()) out.add(it.k);
    }
    return out;
  });
  protected nothing() {
    const period = this.period() && lower(this.periodName()), every = this.empties().size === this.placed().length;
    if (every) return this.whose() === 'mine' ? t('dash.nothing_mine', 'Nothing of yours {period}', { period }) : t('dash.nothing', 'Nothing {period}', { period });
    return t('dash.nothing_in', '{mine, select, yes {Nothing of yours {period} in {tiles}} other {Nothing {period} in {tiles}}}', { mine: this.whose() === 'mine' ? 'yes' : 'no', period, tiles: this.emptyNames() });
  }
  protected when(it: Tile) {
    const d = it.report?.definition, period = lower(this.periodName());
    if (it.kind !== 'list' && this.listed(it)) return this.listed(it);
    const of = Object.entries(this.value(this.answers().get((it as Placed).k), it)?.inputs ?? {}).filter(([name]) => name.endsWith('.name')).map(([, named]) => named).join(' · ');
    if (of) return of;
    if (!d || !this.period()) return '';
    if (d.kind) return this.reports.kinds().find(k => k.name === d.kind)?.during ? period : '';
    if (d.date === '-') return t('dash.now', 'now');
    const on = d.date || d.filters?.find(f => ['date', 'datetime'].includes(this.api.field(d.object, f.field)?.type ?? ''))?.field || 'created_at';
    return on === 'created_at' ? t('dash.made', 'made {period}', { period }) : t('dash.dated', '{field, lower} {period}', { field: this.reports.field(d, on)?.label ?? on, period });
  }
  protected press(tile: Placed, picked: Picked) {
    const answer = this.value(this.answers().get(tile.k), tile)!, opens = own(answer.lists)?.opens;
    const def = this.definition(tile)!, asked = { period: this.period() || undefined, whose: this.whose() === 'all' ? undefined : this.whose() };
    if (opens) opens(this.router, this.reports, { of: tile.report_id ?? def, def, answer, at: picked.at, count: picked.cell.count, ...asked }).then(said => said && this.toasts.show(said));
    else this.drill.set({ tile, picked });
  }
  protected quotable(it: Tile) { const d = it.report?.definition; const quota = d && own(d.object)?.quota; return !!quota && (d.values ?? []).some(v => v.field === quota && v.fn === 'sum'); }

  protected async edit(add = false) {
    const b = this.board()!;
    this.began = this.placed();
    this.draft.set(this.began.map(it => ({ ...it })));
    this.draftName.set(b.name);
    this.draftPeriod.set(b.period);
    this.setting.set(new Set());
    this.editing.set(true);
    this.adding.set(add);
    const [all, saved] = await Promise.all([this.reports.gadgets(), this.reports.list()]);
    this.offered.set({ gadgets: all.gadgets, kinds: all.reports, reports: saved.reports });
  }
  protected change(i: number, to: Partial<Tile>) { this.draft.update(all => all.map((it, at) => (at === i ? { ...it, ...to } : it))); }
  protected aim(i: number) {
    const it = this.draft()[i];
    this.change(i, { chart: { ...it.chart, target: it.chart.target === 'quota' ? undefined : 'quota' } });
    this.askOne(this.draft()[i]);
  }
  protected shift(i: number, by: number) {
    if (!this.draft()[i + by]) return;
    this.draft.update(all => { const out = [...all]; [out[i], out[i + by]] = [out[i + by], out[i]]; return out; });
    this.moved.set(t('dash.moved', '{tile} is {n} of {all}', { tile: this.title(this.draft()[i + by]), n: i + by + 1, all: this.draft().length }));
  }
  protected drop(i: number) { this.draft.update(all => all.filter((_, at) => at !== i)); }

  protected readonly pictured = (r: Saved) => this.kind({ report: r, chart: {} } as Tile, undefined) as string;
  protected asksOf(it: Tile): Field[] {
    const k = this.kindOf(it);
    return it.report_id || !k ? [] : asked(this.api, k.inputs, (k as Kind).during, it.kind === 'report');
  }
  protected told(it: Tile): Rec {
    const d = this.definition(it);
    return d ? { ...d.inputs, during: d.during ?? (this.kindOf(it) as Kind)?.during, query: d.query } : it.settings;
  }
  protected tell(i: number, told: Rec) {
    const it = this.draft()[i], d = this.definition(it), { during, query, ...inputs } = told;
    this.change(i, { settings: d ? { definition: { ...d, inputs, during, query } } : told });
    this.askOne(this.draft()[i]);
  }
  protected set(it: Placed) { this.setting.update(s => { const next = new Set(s); if (!next.delete(it.k)) next.add(it.k); return next; }); }
  protected put(what: { gadget?: Gadget; kind?: Kind; report?: Saved }) {
    const { gadget, kind, report } = what, k = ++this.next;
    const settings = kind ? { definition: { object: kind.object, kind: kind.name, inputs: starts(kind.inputs), during: kind.during } } : starts(gadget?.inputs ?? []);
    const it: Placed = { kind: gadget?.name ?? 'report', report_id: report?.id, report, settings, called: (kind ?? gadget)?.title, how: kind?.how, title: '', chart: {}, width: kind ? 2 : 1, height: 1, k };
    this.adding.set(false);
    this.draft.update(all => [...all, it]);
    if (this.asksOf(it).some(f => f.is_required && this.told(it)[f.name] == null)) this.set(it);
    this.askOne(it);
    setTimeout(() => document.getElementById(`tile-${k}`)?.scrollIntoView({ block: 'nearest', behavior: 'smooth' }));
  }

  protected grab(e: PointerEvent, it: Placed) {
    e.preventDefault();
    (e.currentTarget as HTMLElement).focus();
    this.moving.set(it);
  }
  protected hold(e: PointerEvent, at: number) {
    e.preventDefault();
    const box = (e.currentTarget as HTMLElement).closest('.db-tile')!.getBoundingClientRect();
    this.sizing = { at, left: box.left, top: box.top };
  }
  protected dragged(e: PointerEvent) {
    if (this.sizing) return this.sized(e);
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
  private sized(e: PointerEvent) {
    const { at, left, top } = this.sizing!, column = this.grid()!.nativeElement.clientWidth / 6, want = (e.clientX - left) / column, it = this.draft()[at];
    const width = [1, 2, 3, 4].reduce((best, w) => (Math.abs(spans[w] - want) < Math.abs(spans[best] - want) ? w : best)), height = Math.max(1, Math.min(4, Math.round((e.clientY - top - 240) / step) + 1));
    if (width !== it.width || height !== it.height) this.change(at, { width, height });
  }
  protected walk(e: KeyboardEvent, i: number) {
    const by = { ArrowLeft: -1, ArrowUp: -1, ArrowRight: 1, ArrowDown: 1 }[e.key];
    if (!by) return;
    e.preventDefault();
    this.shift(i, by);
    const k = this.draft()[i + by]?.k;
    setTimeout(() => this.host.querySelector<HTMLElement>(`[data-tile="${k}"] .db-grip`)?.focus());
  }
  protected grow(e: KeyboardEvent, i: number) {
    const it = this.draft()[i], to = { ArrowLeft: { width: it.width - 1 }, ArrowRight: { width: it.width + 1 }, ArrowUp: { height: it.height - 1 }, ArrowDown: { height: it.height + 1 } }[e.key];
    if (!to) return;
    e.preventDefault();
    this.change(i, Object.fromEntries(Object.entries(to).map(([k, n]) => [k, Math.max(1, Math.min(4, n!))])));
  }

  protected async keep() {
    try {
      const b = this.board()!, name = this.draftName().trim(), draft = this.draft(), as = ({ k, report, called, how, ...it }: Placed) => it;
      const same = (it: Placed) => this.began.some(was => was.id === it.id && JSON.stringify(as(was)) === JSON.stringify(as(it)));
      const kept = await this.reports.saveDashboard({ id: b.id, name: name === b.name ? undefined : name, period: this.draftPeriod() === b.period ? undefined : this.draftPeriod(), had: this.began.map(it => it.id!), tiles: draft.map(it => (same(it) ? { id: it.id } : as(it))) });
      const now = kept.tiles ?? [], mine = draft.filter(it => !it.id || now.some(x => x.id === it.id));
      if (mine.length < draft.length || mine.length < now.length) this.toasts.show(t('dash.both', 'Someone else changed this dashboard too. It has what you both did.'));
      this.editing.set(false);
      this.show(kept);
      this.list.set(await this.reports.dashboards());
    } catch (e) {
      this.toasts.show(refusal(e).lines.map(l => l.text).join(' '));
    }
  }
  private async make(name: string, tiles: Tile[], period?: string) {
    try {
      const made = await this.reports.saveDashboard({ name, folder: '', tiles: tiles.map(({ id, report, called, how, ...it }) => it), period });
      await this.router.navigate(['/dashboards', made.id], { queryParamsHandling: 'preserve' });
    } catch (e) {
      this.toasts.show(refusal(e).lines.map(l => l.text).join(' '));
    }
  }
  protected readonly words = own('*')?.boarded ?? { create: () => t('dash.new', 'New dashboard'), add: () => t('dash.add_tile', 'Add a tile') };
  protected create() { return this.make(t('dash.new', 'New dashboard'), [], own('*')?.period); }
  protected copy() { return this.make(t('dash.copy_of', 'Copy of {name}', { name: this.board()!.name }), this.placed(), this.board()!.period); }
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
  protected starred(b: Dashboard, on: boolean) { this.list.update(all => all.map(x => (x.id === b.id ? { ...x, is_starred: on } : x))); }
  protected reshared(s: Standing | undefined) {
    if (s) this.board.update(b => b && { ...b, ...s });
    else this.router.navigate(['/dashboards']);
  }
  protected async begin(b: Dashboard) {
    const on = !b.is_start;
    await this.reports.startWith(b.id, on);
    this.list.set(await this.reports.dashboards());
    this.board.update(x => x && { ...x, ...this.list().find(y => y.id === x.id), tiles: x.tiles });
    if (on) this.toasts.show(t('dash.starts', 'Everyone starts with “{name}”, and may open it', { name: b.name }));
  }

  protected walled() {
    this.wall.set(true);
    document.documentElement.requestFullscreen?.().catch(() => undefined);
  }
  protected unwall() {
    this.wall.set(false);
    this.playing.set(false);
    if (document.fullscreenElement) document.exitFullscreen();
  }
  protected left() { if (!document.fullscreenElement) this.unwall(); }
  protected turn(by: number) {
    const all = this.list().some(b => b.is_starred) ? this.ordered().filter(b => b.is_starred || b.id === this.board()?.id) : this.list(), at = all.findIndex(b => b.id === this.board()?.id);
    this.router.navigate(['/dashboards', all[(at + by + all.length) % all.length].id], { queryParamsHandling: 'preserve', replaceUrl: true });
  }
  protected key(e: KeyboardEvent) {
    if (!this.wall()) return;
    if (e.key === 'Escape') this.unwall();
    else if (e.key === 'ArrowRight' || e.key === 'ArrowLeft') this.turn(e.key === 'ArrowRight' ? 1 : -1);
  }
}
