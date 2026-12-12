import { t } from './i18n';
import { NgTemplateOutlet } from '@angular/common';
import { Component, ViewEncapsulation, computed, effect, inject, input, signal, untracked, viewChild } from '@angular/core';
import { Router, RouterLink } from '@angular/router';
import { Api, Field, Filter, refusal } from './api';
import { Chart, Picked } from './crm/charts';
import { FilterAdd, spanSaid, words } from './crm/filters';
import { num, plural, when } from './crm/format';
import { Count, Face, Glyph, Hidden, Meaning, Tile } from './crm/marks';
import { Pop } from './crm/pop';
import { ReportRows } from './crm/report-rows';
import { Answer, At, Bucket, By, Cell, ChartKind, Dashboard, Definition, ReportsApi, Saved, Sending, chosen, cuts, flows, fns, ringable, unadded } from './reports-api';
import { Dialog, Toasts } from './ui';

type Load = { state: 'loading' } | { state: 'ready'; value: Answer } | { state: 'failed'; said: string; status: number; field?: string };
type Well = 'rows' | 'across' | 'values' | 'columns';
interface Offered { name: string; field: Field; label: string; from: string }

/** Each kind of chart: what it is called and the glyph that stands for it. */
export const kinds: [ChartKind, string, Meaning][] = [
  ['number', 'One number', 'chart-number'], ['bars', 'Bars', 'chart-bars'], ['stacked', 'Stacked bars', 'chart-columns'], ['line', 'A line over time', 'chart-line'],
  ['ring', 'A ring', 'chart-share'], ['funnel', 'A funnel', 'chart-funnel'], ['table', 'A table', 'chart-table'],
];
const days = ['Sunday', 'Monday', 'Tuesday', 'Wednesday', 'Thursday', 'Friday', 'Saturday'];

/**
 * A report: its question as a sentence of chips, the chart its shape chose (the others one
 * press away), and its figures as a table whose groups open onto their records. Beside it
 * on a computer, and behind Edit on a phone, the builder: fields dragged or pressed into
 * Rows, Across, Values and Show, the picture redrawn at each change from the newest records.
 */
@Component({
  selector: 'app-report',
  imports: [Chart, Count, Dialog, Face, FilterAdd, Glyph, Hidden, NgTemplateOutlet, Pop, ReportRows, RouterLink, Tile],
  styleUrl: './reports.css',
  encapsulation: ViewEncapsulation.None,
  host: { '(document:pointermove)': 'dragged($event)', '(document:pointerup)': 'dropped()', '(document:keydown.escape)': 'drag.set(undefined)' },
  template: `
    <a class="back" routerLink="/reports"><crm-i m="back" [s]="14" [b]="true" />Reports</a>
    @if (lost()) {
      <div class="card state" role="status"><crm-i m="report" [s]="24" /><h2>No such report</h2><p>{{ lost() }}</p><div class="state-a"><a class="btn primary" routerLink="/reports">All reports</a></div></div>
    } @else if (!def()) {
      @if (id() === 'new') {
        <h1 class="rp-new-h">What is it about?</h1>
        <div class="rp-objs">
          @for (o of objects(); track o.name) {
            <button type="button" class="card rp-obj" (click)="begin(o.name)"><crm-tile [object]="o.name" size="lg" /><b>{{ o.plural_label }}</b></button>
          }
        </div>
      } @else {
        <div class="rp-head" role="status" aria-label="Loading"><div class="rp-t"><span class="skel tall" [style.width.px]="260"></span></div></div>
        <section class="card rp-chart"><div class="ch-bone">@for (w of [70, 100, 84, 46]; track $index) {<span class="skel bar" [style.width.%]="w"></span>}</div></section>
      }
    } @else {
      @let d = def()!;
      @let o = object();
      <header class="rp-head">
        <div class="rp-t">
          <h1>{{ name() || 'New report' }}</h1>
          <p class="meta">
            @if (saved(); as s) {{{ s.folder || 'Only you' }}} @else {Not saved}
            @if (answer(); as a) {@if (!a.hidden?.length) { · {{ noun(a.count) }}}@if (a.sampled) { of the newest 2,000 · <button type="button" class="rp-lnk" (click)="whole.set(true)">Count them all</button>}}
          </p>
        </div>
        <div class="rp-acts">
          <button type="button" class="btn icon" #mb aria-label="Export, send and more" title="Export, send and more" aria-haspopup="menu" (click)="more.toggle(mb)"><crm-i m="more" /></button>
          <crm-pop #more role="menu" align="right">
            @if (answer() && !answer()!.hidden?.length) {
              @if (d.rows?.length || d.across) {<a role="menuitem" [href]="exportLink(true)" download><crm-i m="export" [s]="18" />Export the figures</a>}
              <a role="menuitem" [href]="exportLink(false)" download><crm-i m="export" [s]="18" />Export the records</a>
            }
            @if (saved(); as s) {
              <button type="button" role="menuitem" (click)="openSending()"><crm-i m="send" [s]="18" />Send on a schedule</button>
              <button type="button" role="menuitem" class="only-phone" #adm (click)="boards(adm)"><crm-i m="dashboard" [s]="18" />Add to dashboard</button>
              @if (!blocked()) {<button type="button" role="menuitem" #cp (click)="saveAs(cp)"><crm-i m="copy" [s]="18" />Save a copy</button>}
              @if (s.may_change) {<hr /><button type="button" role="menuitem" (click)="asking.set(true)"><crm-i m="delete" [s]="18" />Delete</button>}
            }
          </crm-pop>
          @if (saved() && !blocked()) {<button type="button" class="btn hide-phone" #ad (click)="boards(ad)"><crm-i m="dashboard" [s]="18" />Add to dashboard</button>}
          @if (!blocked()) {<button type="button" class="btn only-phone" (click)="editing.set(true)"><crm-i m="edit" [s]="18" />Edit</button>}
          @if (!blocked() && (dirty() || saved()?.may_change)) {<button type="button" class="btn" [class.primary]="dirty() && !popOpen() && !(status() === 400 && gone())" #sb [disabled]="!dirty()" (click)="save(sb)">Save</button>}
          <crm-pop #adder look="cmenu" role="menu" align="right" (closed)="naming.set(false); added.set(undefined)">
            @if (added(); as b) {
              <div class="rp-added" role="status"><p><crm-i m="done" [s]="16" [b]="true" />{{ b.made ? t('report.made_dashboard', 'Made {name}, with this report on it', { name: b.name }) : t('report.added_to', 'Added to {name}', { name: b.name }) }}</p>
                <div class="pop-f"><span class="grow"></span><a class="btn primary sm" [routerLink]="['/dashboards', b.id]">{{ t('report.open_dashboard', 'Open {name}', { name: b.name }) }}</a></div></div>
            } @else if (naming()) {
              <form class="rp-newdb" (submit)="$event.preventDefault(); addTo(undefined, dn.value)">
                <div class="field"><label for="rp-dbname">{{ t('report.new_dashboard_name', 'Name of the new dashboard') }}</label><input id="rp-dbname" class="in" autofocus required #dn [placeholder]="name()" /></div>
                <div class="pop-f"><span class="grow"></span><button class="btn primary sm"><crm-i m="add" [s]="16" />{{ t('report.make_dashboard', 'Make it') }}</button></div>
              </form>
            } @else {
              <div class="cmenu-h">Add to</div>
              @for (b of mine(); track b.id) {<button type="button" role="menuitem" (click)="$event.stopPropagation(); addTo(b)"><crm-i m="dashboard" [s]="18" />{{ b.name }}</button>}
              @if (!mine().length) {<p class="rp-none">None of the dashboards is yours to change.</p>}
              <hr /><button type="button" role="menuitem" (click)="$event.stopPropagation(); naming.set(true)"><crm-i m="add" [s]="18" />New dashboard</button>
            }
          </crm-pop>
          <crm-pop #saver look="pop savepop" role="dialog" label="Save the report" align="right" (closed)="popOpen.set(false)">
            <div class="field"><label for="rp-name">Name</label><input id="rp-name" autofocus [value]="name()" #nm (input)="typedName.set(nm.value)" (keydown.enter)="keep()" /></div>
            <div class="field"><span class="field-label">Who sees it</span>
              <div class="rp-folders" role="radiogroup" aria-label="Who sees it">
                <button type="button" role="radio" class="chip" [class.on]="folder() === ''" [attr.aria-checked]="folder() === ''" (click)="folder.set('')">Only me</button>
                @for (f of folders(); track f) {<button type="button" role="radio" class="chip" [class.on]="folder() === f" [attr.aria-checked]="folder() === f" (click)="folder.set(f)">{{ f }}</button>}
              </div>
              <label class="rp-nfl"><crm-i m="add" [s]="14" /><input class="in rp-nf" placeholder="Or a new shared folder" aria-label="A new shared folder" #nf (input)="folder.set(nf.value.trim())" /></label>
            </div>
            @if (wrong()) {<p class="field-error" role="alert">{{ wrong() }}</p>}
            <div class="pop-f"><button type="button" class="btn sm" (click)="saver.close()">Cancel</button><button type="button" class="btn primary sm" [disabled]="!typedName().trim()" (click)="keep()">Save</button></div>
          </crm-pop>
        </div>
      </header>

      <div class="rp-body" [class.open]="editing()" [class.solo]="blocked()">
        @if (!blocked()) {
        <aside class="card rp-build" #bp aria-label="Build the report">
          <div class="rp-bh only-phone"><h2>Edit</h2><button type="button" class="btn primary sm" (click)="editing.set(false)">Done</button></div>
          <section>
            <h3>Records</h3>
            <div class="rp-chips">
              <span class="chip rp-rec"><crm-tile [object]="d.object" size="xs" />{{ o?.plural_label ?? d.object }}</span>
              @if (d.with) {
                <button type="button" class="chip" [attr.aria-label]="'Without ' + withLabel()" (click)="setWith('')">with <b>{{ withLabel() }}</b><crm-i m="remove" [s]="12" [b]="true" /></button>
              } @else if (related().length) {
                <button type="button" class="chipadd" #wb aria-label="Add a related object" title="With a related object" aria-haspopup="menu" (click)="withs.toggle(wb)"><crm-i m="add" [s]="14" [b]="true" /></button>
                <crm-pop #withs role="menu">
                  <div class="cmenu-h">With</div>
                  @for (r of related(); track r.with) {<button type="button" role="menuitem" (click)="setWith(r.with)">@if (r.object) {<crm-tile [object]="r.object" size="xs" />} @else {<crm-i m="history" [s]="18" />}{{ r.label }}</button>}
                </crm-pop>
              }
            </div>
          </section>
          @for (w of wells; track w.key) {
            <section class="rp-well" [class.over]="drag()?.over === w.key" [class.can]="drag() && takes(w.key, drag()!.name)" [attr.data-well]="w.key">
              <h3>{{ w.label }}</h3>
              <div class="rp-chips">
                @for (c of chips(w.key); track c.name + $index) {
                  @if (w.key === 'values' && renaming() === $index) {
                    <input class="in rp-rename" autofocus [attr.aria-label]="'Name of ' + c.label" [value]="c.label" #rn (keydown.enter)="rename($index, rn.value)" (keydown.escape)="renaming.set(-1)" (blur)="rename($index, rn.value)" />
                  } @else {
                  <span class="chip rp-c" [class.hidden-f]="c.hidden" [attr.title]="c.hidden ? 'Hidden from your role: left out' : null" [class.lift]="drag()?.from === w.key && drag()?.at === $index" (pointerdown)="grab($event, c.name, c.label, w.key, $index)">
                    @if (c.hidden) {<crm-i m="hidden" [s]="14" />}
                    @if (c.menu.length) {
                      <button type="button" class="rp-cm" #cb aria-haspopup="menu" [attr.aria-label]="c.label + ': ' + c.how" (click)="cm.toggle(cb)"><b>{{ c.label }}</b><i>{{ c.how }}</i></button>
                      <crm-pop #cm role="menu">@for (x of c.menu; track x[0]) {<button type="button" role="menuitem" [class.on]="x[0] === c.value" (click)="cm.close(); c.set(x[0])">{{ x[1] }}</button>}</crm-pop>
                    } @else {<b>{{ c.label }}</b>}
                    <button type="button" class="rp-x" [attr.aria-label]="'Remove ' + c.label + ' from ' + w.label" (click)="take(w.key, $index)"><crm-i m="remove" [s]="12" [b]="true" /></button>
                  </span>
                  }
                }
                @if (w.key === 'values' && !d.values?.length) {<span class="chip rp-implied" title="Each group's records are counted until a figure is added">Count</span>}
                @else if (!chips(w.key).length) {<span class="rp-ghost" aria-hidden="true">e.g. {{ example(w.key) }}</span>}
                @if (room(w.key)) {
                  <button type="button" class="chipadd" #ab [attr.aria-label]="'Add to ' + w.label" [title]="'Add to ' + w.label" aria-haspopup="listbox" (click)="adding.set(w.key); find.set(''); fields.toggle(ab)"><crm-i m="add" [s]="14" [b]="true" /></button>
                }
              </div>
            </section>
          }
          <section class="rp-well">
            <h3>Filters</h3>
            <div class="rp-chips">
              @for (c of sentence(); track $index) {
                <ng-container *ngTemplateOutlet="filterChip; context: { $implicit: c, pop: filtb, d }" />
              }
              @if (!sentence().length) {<span class="rp-ghost" aria-hidden="true">e.g. Stage is Closed Won</span>}
              @if (o) {<button type="button" class="chipadd" #fb2 aria-label="Add a filter" title="Add a filter" (click)="openFilter(filtb, fb2)"><crm-i m="add" [s]="14" [b]="true" /></button>}
            </div>
            <crm-pop #filtb look="pop" role="dialog" label="Add a filter">
              @if (filtb.open() && o) {<crm-filter-add [object]="o" [beside]="reports.beside(d)" [columns]="d.columns ?? []" [editing]="editedFilter()" (add)="filtb.close(); filtered($event)" />}
            </crm-pop>
          </section>
          @if (d.rows?.length) {
            <section class="rp-well">
              <h3>Order</h3>
              <div class="rp-chips">
                <button type="button" class="chip" #ob aria-haspopup="menu" [attr.aria-label]="'Order: ' + order()" (click)="om.toggle(ob)"><crm-i [m]="(d.sort ?? '').startsWith('-') ? 'sorted-down' : 'sorted-up'" [s]="14" [b]="true" />{{ order() }}</button>
                <crm-pop #om role="menu">@for (x of orders(); track x[0]) {<button type="button" role="menuitem" [class.on]="(d.sort ?? '') === x[0]" (click)="om.close(); change({ sort: x[0] || undefined })">{{ x[1] }}</button>}</crm-pop>
              </div>
            </section>
          }
          <crm-pop #fields look="pop" role="dialog" [label]="'Add a field'">
            <div class="fadd">
              <input class="in fadd-q" placeholder="Find a field" aria-label="Find a field" autofocus #fq [value]="find()" (input)="find.set(fq.value)" (keydown.enter)="$event.preventDefault(); takeFirst(fields)" />
              <div class="fadd-list tall" role="listbox">
                @for (f of offered(adding()); track f.name) {<button type="button" class="fadd-opt" role="option" [class.hot]="$first && find().trim()" (click)="put(adding()!, f.name); fields.close()"><crm-i [m]="glyph(f.field)" [s]="16" />{{ f.label }}</button>}
              </div>
            </div>
          </crm-pop>
          <!-- The finder stays at the foot of the panel while it is scrolled above; pressed, the panel scrolls to the fields under it. -->
          <div class="rp-palh hide-phone">
            <h3>Fields <span class="meta">drag one in</span></h3>
            <input class="in fadd-q" placeholder="Find a field" aria-label="Find a field to drag" #pq (focus)="bp.scrollTop = bp.scrollHeight" (input)="palette.set(pq.value)" />
          </div>
          <section class="rp-pal hide-phone">
            <ul>
              @for (f of offered(undefined, palette()); track f.name) {
                <li><button type="button" class="rp-f" [class.used]="used(f.name)" #fb (pointerdown)="grab($event, f.name, f.label)" (click)="tapped.set(f); taps.toggle(fb)" aria-haspopup="menu"><crm-i m="drag" [s]="14" /><crm-i [m]="glyph(f.field)" [s]="16" /><span>{{ f.label }}</span>@if (used(f.name)) {<crm-i m="done" [s]="14" [b]="true" />}</button></li>
              }
            </ul>
            <crm-pop #taps role="menu" align="side">
              @if (tapped(); as f) {
                @for (w of wells; track w.key) {@if (takes(w.key, f.name) && room(w.key)) {<button type="button" role="menuitem" (click)="put(w.key, f.name)">{{ w.verb }}</button>}}
              }
            </crm-pop>
          </section>
        </aside>
        }

        <div class="rp-main">
          @if (!blocked()) {
          <div class="rp-say" role="group" aria-label="Which records">
            <span class="rp-w">{{ o?.plural_label ?? d.object }}</span>
            @if (!api.cat()?.alone) {
              <span class="rp-w">of</span>
              <button type="button" class="chip" #wh aria-haspopup="menu" [attr.aria-label]="'Whose: ' + whose()" (click)="wm.toggle(wh)"><b>{{ whose() }}</b><crm-i m="opens" [s]="12" [b]="true" /></button>
              <crm-pop #wm role="menu">
                @for (s of scopes(); track s[0]) {<button type="button" role="menuitem" [class.on]="(d.scope || 'all') === s[0]" (click)="change({ scope: s[0] === 'all' ? undefined : s[0] })">{{ s[1] }}</button>}
              </crm-pop>
            }
            @if (board(); as b) {
              <span class="rp-w">where</span>
              <button type="button" class="chip rp-board" [attr.aria-label]="t('report.board_period_remove', 'Read it without the dashboard’s period')" [title]="t('report.board_period_remove', 'Read it without the dashboard’s period')" (click)="leaveBoard()"><crm-i m="dashboard" [s]="12" />{{ reports.field(d, b.on)?.label ?? b.on }} <b>{{ spanSaid(api, b.period).toLowerCase() }}</b><span class="meta">{{ t('report.from_board', 'as on the dashboard') }}</span><crm-i m="remove" [s]="12" [b]="true" /></button>
            }
            @for (c of sentence(); track $index) {
              <span class="rp-w">{{ $first && !board() ? 'where' : 'and' }}</span>
              <ng-container *ngTemplateOutlet="filterChip; context: { $implicit: c, pop: filt, d }" />
            }
            @if (o) {
              <button type="button" class="chipadd" #fa aria-label="Add a filter" title="Add a filter" (click)="openFilter(filt, fa)"><crm-i m="add" [s]="14" [b]="true" /></button>
            }
            <crm-pop #filt look="pop" role="dialog" label="Add a filter">
              @if (filt.open() && o) {<crm-filter-add [object]="o" [beside]="reports.beside(d)" [columns]="d.columns ?? []" [editing]="editedFilter()" (add)="filt.close(); filtered($event)" />}
            </crm-pop>
          </div>
          }

          @switch (load().state) {
            @case ('failed') {
              @if (status() === 403) {
                <section class="card state" role="status"><crm-i m="hidden" [s]="24" /><h2>{{ said() }}</h2><p>An Admin can give your role access.</p></section>
              } @else if (status() === 400 && gone()) {
                <section class="card state" role="status"><crm-i m="report" [s]="24" /><h2>A field is gone</h2><p>{{ said() }}</p>
                  <div class="state-a"><button type="button" class="btn primary" (click)="strip(gone()!)"><crm-i m="remove" [s]="18" />Remove it from the report</button></div></section>
              } @else if (status() === 400) {
                <section class="card state" role="status">
                  <crm-i [m]="slow() ? 'slow' : 'report'" [s]="24" /><h2>{{ slow() ? 'Too much to draw quickly' : 'This report can’t be drawn as it is' }}</h2><p>{{ slow() ? 'Add a filter, or a shorter stretch of days.' : said() }}</p>
                  @if (slow() && o) {<div class="state-a"><button type="button" class="btn primary" #fa2 (click)="filt2.toggle(fa2)"><crm-i m="filters" [s]="18" />Add a filter</button></div>
                    <crm-pop #filt2 look="pop" role="dialog" label="Add a filter">@if (filt2.open()) {<crm-filter-add [object]="o" [columns]="d.columns ?? []" (add)="filt2.close(); change({ filters: [...(d.filters ?? []), ...$event] })" />}</crm-pop>}
                </section>
              } @else {
                <section class="card state" role="alert"><crm-i m="failed" [s]="24" /><h2>The report didn’t load</h2><p>{{ said() }}</p><div class="state-a"><button type="button" class="btn" (click)="run()"><crm-i m="refresh" [s]="18" />Try again</button></div></section>
              }
            }
            @case ('loading') {
              <section class="card rp-chart" role="status" aria-label="Loading"><div class="rp-ch"><span class="skel" [style.width.px]="110"></span><span class="grow"></span><span class="skel tall" [style.width.px]="120"></span></div>
                <div class="ch-bone">@for (w of [70, 100, 84, 46]; track $index) {<span class="skel bar" [style.width.%]="w"></span>}</div></section>
              <section class="card rp-table" role="status" aria-label="Loading">@for (r of [0, 1, 2, 3]; track r) {<div class="skel-r"><span class="skel" [style.width.%]="18 + r * 6"></span><span class="grow"></span><span class="skel" [style.width.px]="70"></span></div>}</section>
            }
            @case ('ready') {
              @let a = answer()!;
              @if (a.hidden?.length) {
                <section class="card state" role="status"><crm-hidden>{{ listed(a.hidden!) }} {{ a.hidden!.length > 1 ? 'are' : 'is' }} hidden from your role</crm-hidden><p>This report reads {{ a.hidden!.length > 1 ? 'them' : 'it' }}, so it has nothing to show you.</p></section>
              } @else {
                @if (kind() !== 'table') {
                  <section class="card rp-chart" [class.fresh]="fresh()" aria-label="Chart">
                    <ng-container *ngTemplateOutlet="kindRow" />
                    <div class="rp-ch">
                      @if (a.values.length > 1) {
                        <div class="seg rp-figs" role="tablist" aria-label="Which figure">@for (v of a.values; track $index) {<button type="button" role="tab" [class.on]="fig() === $index" [attr.aria-selected]="fig() === $index" (click)="fig.set($index)">{{ v.label }}</button>}</div>
                      } @else {<h2>{{ a.levels[0]?.by === 'reached' ? 'Reached' : (a.values[0]?.label ?? 'Count') }}{{ d.running ? ' so far' : '' }}</h2>}
                      @if (a.values[fig()]?.hours) {<span class="meta rp-hours" title="Counted in business hours only, from when each case came in">business hours</span>}
                      @if (a.unseen?.length) {<crm-hidden>{{ listed(a.unseen!) }}</crm-hidden>}
                      <span class="grow"></span>
                      @if (kind() !== 'number' && !unadded(a, fig())) {<b class="rp-total" [title]="'All ' + a.noun[1]">{{ total(a) }}</b>}
                    </div>
                    @if (!a.count) {
                      <div class="state small"><span class="lg"><crm-i m="report" [s]="24" /></span><p>Nothing matches.@if (d.filters?.length) { Take a filter away to see more.}</p></div>
                    } @else {
                      <crm-chart [answer]="a" [kind]="kind()" [figure]="fig()" [running]="!!d.running" (picked)="drill.set($event)" />
                    }
                  </section>
                }
                <section class="card rp-table" aria-label="Figures">
                  @if (kind() === 'table') {
                    <div class="rp-kpad"><ng-container *ngTemplateOutlet="kindRow" /></div>
                    <!-- A table across a field, and a table on a phone, show one figure: the others are a press away here, as over a chart. -->
                    <div class="rp-ch"><h2>{{ o?.plural_label ?? d.object }}</h2>@if (a.values.length > 1) {<div class="seg rp-figs" [class.only-phone]="!a.columns" role="tablist" aria-label="Which figure">@for (v of a.values; track $index) {<button type="button" role="tab" [class.on]="fig() === $index" [attr.aria-selected]="fig() === $index" (click)="fig.set($index)">{{ v.label }}</button>}</div>}</div>
                  }
                  @if (a.levels.length) {
                    <div class="rp-scroll"><table class="rp-tbl">
                      <thead><tr>
                        <th scope="col">{{ a.levels[0].label }}</th>
                        @if (a.columns) {
                          @for (c of a.columns; track $index) {<th scope="col" class="num">{{ reports.group(c, a.across) }}</th>}
                          @if (!unadded(a, fig())) {<th scope="col" class="num">Total</th>}
                        } @else {
                          @if (counted(a)) {<th scope="col" class="num cnt">{{ a.levels[0].by === 'reached' ? 'Reached' : 'Count' }}{{ d.running ? ' so far' : '' }}</th>}
                          @for (v of a.values; track $index) {<th scope="col" class="num" [class.hide-phone]="$index !== fig()">{{ v.label }}{{ d.running ? ' so far' : '' }}</th>}
                        }
                      </tr></thead>
                      <tbody>
                        @for (r of a.rows; track $index) {
                          <ng-container *ngTemplateOutlet="row; context: { r, at: [{ value: r.value }], level: 0 }" />
                        }
                      </tbody>
                      <tfoot>
                        @if (!a.columns && a.apart?.length && unadded(a, fig())) {
                          @for (part of a.apart!; track part.tone) {<tr class="part">
                            <th scope="row">{{ parts[part.tone] }}</th>
                            @if (counted(a)) {<td class="num cnt">{{ part.count }}</td>}
                            @for (v of a.values; track $index) {<td class="num" [class.hide-phone]="$index !== fig()">{{ reports.figure(part.values[$index], v.kind, true) }}</td>}
                          </tr>}
                        } @else {<tr>
                          <th scope="row">{{ noun(a.count) }}</th>
                          @if (a.columns) {
                            @for (c of a.down ?? []; track $index) {<td class="num">{{ c ? cellText(c, a) : '' }}</td>}
                            @if (!unadded(a, fig())) {<td class="num">{{ cellText(a.totals!, a) }}</td>}
                          } @else {
                            @if (counted(a)) {<td class="num cnt"></td>}
                            @for (v of a.values; track $index) {<td class="num" [class.hide-phone]="$index !== fig()">{{ reports.figure(a.totals!.values[$index], v.kind, true) }}@if (of(a.totals!, $index); as n) {<small class="rp-of">{{ n }}</small>}</td>}
                          }
                        </tr>}
                      </tfoot>
                    </table></div>
                  } @else {
                    <crm-report-rows [def]="d" [of]="source()" [period]="board()?.period" [whose]="board()?.whose" [lists]="a.lists" [limit]="25" [fit]="true" />
                  }
                </section>
              }
            }
          }
        </div>
      </div>

      <ng-template #row let-r="r" let-at="at" let-level="level">
        @let a = answer()!;
        @let key = keyOf(at);
        <tr class="g" [class.sub]="level > 0" [class.on]="opened().has(key)">
          <th scope="row">
            <button type="button" class="rp-fold" [attr.aria-expanded]="opened().has(key)" (click)="fold(key)"><crm-i [m]="opened().has(key) ? 'folds' : 'go'" [s]="14" [b]="true" /><span [class.nil]="r.value == null">{{ reports.group(r, a.levels[level], true) }}</span></button>
          </th>
          @if (a.columns) {
            @for (c of r.cells ?? []; track $index) {<td class="num">@if (c) {<button type="button" class="rp-cell" (click)="drill.set({ at: cellAt(at, a.columns![$index].value), label: reports.group(r, a.levels[level], true) + ' · ' + reports.group(a.columns![$index], a.across, true), cell: c })">{{ cellText(c, a) }}</button>}</td>}
            @if (!unadded(a, fig())) {<td class="num"><b>{{ cellText(r, a) }}</b></td>}
          } @else {
            @if (counted(a)) {<td class="num cnt"><crm-count [n]="num(level === 0 ? shownCount(r) : r.count)" /></td>}
            @for (v of a.values; track $index) {<td class="num" [class.hide-phone]="$index !== fig()"><b>{{ reports.figure(level === 0 ? shown(r, $index) : r.values[$index], v.kind, true) }}</b>@if (of(r, $index); as n) {<small class="rp-of">{{ n }}</small>}</td>}
          }
        </tr>
        @if (opened().has(key)) {
          @if (r.children?.length) {
            @for (c of r.children; track $index) {<ng-container *ngTemplateOutlet="row; context: { r: c, at: [at[0], { value: c.value }], level: 1 }" />}
          } @else {
            <tr class="recs"><td [attr.colspan]="span(a)"><crm-report-rows [def]="def()!" [of]="source()" [period]="board()?.period" [whose]="board()?.whose" [lists]="a.lists" [at]="key" /></td></tr>
          }
        }
      </ng-template>

      <ui-dialog [heading]="drill()?.label ?? ''" [open]="!!drill()" (closed)="drill.set(undefined)">
        @if (drill(); as p) {
          <div class="dialog-body rp-drill">
            <p class="rp-dfig"><b>{{ noun(p.cell.count) }}</b>@for (v of answer()?.values ?? []; track $index) {@if (v.fn !== 'count' || v.field) {<span>{{ v.label }} <b>{{ reports.figure(p.cell.values[$index], v.kind, true) }}</b></span>}}</p>
            <crm-report-rows [def]="def()!" [of]="source()" [period]="board()?.period" [whose]="board()?.whose" [lists]="answer()!.lists" [at]="keyOf(p.at)" [limit]="25" [fit]="true" />
          </div>
        }
      </ui-dialog>

      <ui-dialog heading="Send on a schedule" [open]="!!sending()" (closed)="sending.set(undefined)">
        @if (sending(); as s) {
          <div class="dialog-form">
            <div class="dialog-body rp-send">
              <div class="seg" role="radiogroup" aria-label="How often">
                @for (e of every; track e[0]) {<button type="button" role="radio" [class.on]="s.every === e[0]" [attr.aria-checked]="s.every === e[0]" (click)="send({ every: e[0] })">{{ e[1] }}</button>}
              </div>
              <div class="rp-when">
                @if (s.every === 'week') {<div class="field"><label for="rp-wd">On</label><select id="rp-wd" #wd (change)="send({ weekday: +wd.value })">@for (n of days; track $index) {<option [value]="$index" [selected]="s.weekday === $index">{{ n }}</option>}</select></div>}
                @if (s.every === 'month') {<div class="field"><span class="field-label">On</span><span class="rp-fixed">the 1st</span></div>}
                <div class="field"><label for="rp-hr">At</label><select id="rp-hr" #hr (change)="send({ hour: +hr.value })">@for (h of hours; track h) {<option [value]="h" [selected]="s.hour === h">{{ clock(h) }}</option>}</select></div>
              </div>
              <div class="field"><span class="field-label">To</span>
                <div class="rp-to">
                  @for (p of people(); track p.id) {
                    @if (may().includes(p.id)) {<button type="button" class="chip" role="checkbox" [class.on]="s.recipients.includes(p.id)" [attr.aria-checked]="s.recipients.includes(p.id)" (click)="toggleTo(p.id)"><crm-face [name]="p.name" size="sm" />{{ p.id === api.me()?.id ? 'Me' : p.name }}</button>}
                  }
                </div>
                @if (may().length < 2 && !saved()?.folder && saved()?.may_change) {
                  <p class="rp-shareto"><span class="meta">{{ t('report.share_to_send', 'Only you can open this report. Share it in a folder to send it to others.') }}</span>
                    @for (f of folders().length ? folders() : [t('report.shared_folder', 'Shared')]; track f) {<button type="button" class="btn sm" (click)="shareIn(f)"><crm-i m="people" [s]="16" />{{ t('report.share_in', 'Share in {folder}', { folder: f }) }}</button>}
                  </p>
                }
              </div>
              <!-- Where it lands is said plainly: whether any mail goes decides what a person expects. -->
              <p class="rp-note"><crm-i [m]="s.mail ? 'mail' : 'bell'" [s]="16" /><span>{{ s.mail ? t('report.lands_mail', 'In each person’s bell and their mail, with a link to the report.') : t('report.lands_bell', 'In each person’s bell, with a link to the report. No mail goes until a mailbox is connected.') }}</span></p>
              @if (wrong()) {<p class="field-error" role="alert">{{ wrong() }}</p>}
            </div>
            <footer class="dialog-foot">
              @if (s.next_at) {<button type="button" class="btn" (click)="stopSending()">Stop sending</button><span class="meta rp-next">Next {{ when(s.next_at) }}</span>}
              <span class="grow"></span>
              <button type="button" class="btn primary" [disabled]="!s.recipients.length" (click)="keepSending()">{{ s.next_at ? 'Save' : 'Start sending' }}</button>
            </footer>
          </div>
        }
      </ui-dialog>

      <ui-dialog heading="Delete this report?" [open]="asking()" (closed)="asking.set(false)">
        <div class="dialog-form">
          <div class="dialog-body"><p>“{{ name() }}” goes for everyone, with its place on any dashboard. It can’t be brought back.</p></div>
          <footer class="dialog-foot"><span class="grow"></span><button type="button" class="btn" (click)="asking.set(false)">Keep it</button><button type="button" class="btn primary" (click)="remove()">Delete</button></footer>
        </div>
      </ui-dialog>

      @if (drag(); as g) {@if (g.moved) {<span class="chip rp-drag" [style.left.px]="g.x" [style.top.px]="g.y" aria-hidden="true"><b>{{ g.label }}</b></span>}}
    }
    <!-- A filter's chip: its body opens it to be changed, its cross takes it off. -->
            <ng-template #filterChip let-c let-pop="pop" let-d="d">
              <span class="chip fchip"><button type="button" class="fchip-b" #cb aria-haspopup="dialog" [attr.aria-label]="t('report.change_filter', 'Change the filter {label} {value}', { label: c.label, value: c.value })" (click)="openFilter(pop, cb, c.at)">{{ c.label }} <b>{{ c.value }}</b></button><button type="button" class="fchip-x" [attr.aria-label]="'Remove the filter ' + c.label + ' ' + c.value" [title]="t('list.remove_word', 'Remove')" (click)="change({ filters: without(d.filters ?? [], c.at) })"><crm-i m="remove" [s]="12" [b]="true" /></button></span>
            </ng-template>
    <ng-template #kindRow>
      <div class="rp-kinds" role="radiogroup" aria-label="Chart">
        @for (k of offeredKinds(); track k[0]) {
          <button type="button" role="radio" [class.on]="kind() === k[0]" [attr.aria-checked]="kind() === k[0]" [attr.aria-label]="k[1]" [title]="k[1] + (auto() === k[0] ? ', as its shape chose' : '')" (pointerenter)="pointed.set(k[0])" (pointerleave)="pointed.set(undefined)" (focus)="pointed.set(k[0])" (blur)="pointed.set(undefined)" (click)="setKind(k[0])"><crm-i [m]="k[2]" [s]="20" /><span class="hide-phone">{{ k[1] }}</span></button>
        }
        <span class="meta rp-kname only-phone" aria-hidden="true">{{ kindName() }}</span>
      </div>
    </ng-template>
  `,
})
export class ReportPage {
  protected readonly api = inject(Api);
  protected readonly reports = inject(ReportsApi);
  private readonly router = inject(Router);
  private readonly toasts = inject(Toasts);
  protected readonly kinds = kinds;
  protected readonly days = days;
  protected readonly when = when;
  protected readonly num = num;
  protected readonly hours = Array.from({ length: 24 }, (_, i) => i);
  protected readonly every: ['day' | 'week' | 'month', string][] = [['day', 'Every day'], ['week', 'Every week'], ['month', 'Every month']];
  /** Everyone is only an Admin's: anyone else reads all they may see, and the chip says so. */
  protected readonly scopes = computed<[string, string][]>(() => [['all', this.api.me()?.is_admin ? 'Everyone' : 'All I can see'], ['mine', 'Me'], ['my_teams', 'My teams']]);
  protected readonly wells: { key: Well; label: string; verb: string }[] = [
    { key: 'rows', label: 'Rows', verb: 'Group the rows by it' }, { key: 'across', label: 'Across', verb: 'Put it across' },
    { key: 'values', label: 'Values', verb: 'Add it up' }, { key: 'columns', label: 'Show', verb: 'Show it as a column' },
  ];

  /** The address: /reports/<id> or /reports/new, with ?o=<object> to start from. */
  readonly id = input.required<string>();
  readonly o = input<string>();
  /** Opened from a dashboard: its period (?p=this_quarter) and whose (?w=mine), which the report is read over until it is changed. */
  readonly p = input<string>();
  readonly w = input<string>();

  protected readonly saved = signal<Saved | undefined>(undefined);
  protected readonly def = signal<Definition | undefined>(undefined);
  protected readonly name = signal('');
  protected readonly typedName = signal('');
  protected readonly folder = signal('');
  protected readonly folders = signal<string[]>([]);
  protected readonly lost = signal('');
  protected readonly load = signal<Load>({ state: 'loading' });
  /** Counted over every record, not the newest only, once asked. */
  protected readonly whole = signal(false);
  protected readonly editing = signal(false);
  protected readonly fig = signal(0);
  protected readonly fresh = signal(false);
  protected readonly drill = signal<Picked | undefined>(undefined);
  protected readonly opened = signal(new Set<string>());
  protected readonly popOpen = signal(false);
  protected readonly wrong = signal('');
  protected readonly asking = signal(false);
  protected readonly sending = signal<Sending | undefined>(undefined);
  /** Who a report may be sent to: those who may open it. */
  protected readonly may = signal<number[]>([]);
  protected readonly t = t;
  protected readonly spanSaid = spanSaid;
  protected readonly unadded = unadded;
  protected readonly parts: Record<string, string> = { open: 'Open', won: 'Won', lost: 'Lost' };
  protected readonly mine = signal<Dashboard[]>([]);
  protected readonly adding = signal<Well | undefined>(undefined);
  protected readonly find = signal('');
  protected readonly palette = signal('');
  protected readonly tapped = signal<Offered | undefined>(undefined);
  /** A field or a chip being dragged: where the pointer is, where it came from, and the well under it. */
  protected readonly drag = signal<{ name: string; label: string; x: number; y: number; sx: number; sy: number; moved: boolean; from?: Well; at?: number; over?: Well } | undefined>(undefined);
  private copying = false;
  private asked = 0;
  private readonly saver = viewChild<Pop>('saver');
  private readonly adder = viewChild<Pop>('adder');

  protected readonly object = computed(() => (this.def() ? this.api.object(this.def()!.object) : undefined));
  /** The kinds of chart the question can be drawn as: a funnel only for a flow through a path's stages. */
  protected readonly offeredKinds = computed(() => {
    const a = this.answer(), down = a?.levels[0]?.kind === 'date' && a.levels[0].by !== 'age';
    return kinds
      .filter(k => (k[0] !== 'funnel' || (this.def() && flows(this.def()!, this.api))) && (k[0] !== 'ring' || !a || ringable(a, this.fig())))
      .map(k => (k[0] === 'stacked' && !down ? ['stacked', k[1], 'chart-stacked'] : k) as [ChartKind, string, Meaning]);
  });
  protected readonly renaming = signal(-1);
  /** The field a refusal names that the report reads and the catalog no longer has. */
  protected readonly gone = computed(() => (this.load().state === 'failed' ? (this.load() as { field?: string }).field : undefined));
  protected readonly orders = computed<[string, string][]>(() => {
    const d = this.def()!, a = this.answer(), group = this.reports.field(d, d.rows?.[0]?.field ?? '')?.label ?? 'Group', fig = a?.values[0]?.label ?? 'Count';
    return [['', `${group}, in order`], ['-group', `${group}, last first`], ['-value', `${fig}, largest first`], ['value', `${fig}, smallest first`]];
  });
  protected readonly order = computed(() => this.orders().find(x => x[0] === (this.def()?.sort ?? ''))?.[1] ?? '');
  protected readonly objects = computed(() => [...(this.api.cat()?.objects ?? []).filter(o => o.kind === 'record' && o.views?.length), ...(this.api.object('activity') ? [this.api.object('activity')!] : [])]);
  protected readonly answer = computed(() => (this.load().state === 'ready' ? (this.load() as { value: Answer }).value : undefined));
  protected readonly said = computed(() => (this.load().state === 'failed' ? (this.load() as { said: string }).said : ''));
  protected readonly status = computed(() => (this.load().state === 'failed' ? (this.load() as { status: number }).status : 0));
  /** The report is not this person's to read, or reads a field hidden from them: there is nothing of it to build with. */
  protected readonly blocked = computed(() => this.status() === 403 || !!this.answer()?.hidden?.length);
  protected readonly slow = computed(() => this.said().startsWith('Too many matches') || this.said().includes('groups'));
  protected readonly dirty = computed(() => !!this.def() && (!this.saved() || JSON.stringify(this.def()) !== JSON.stringify(this.saved()!.definition)));
  protected readonly auto = computed(() => (this.def() ? chosen({ ...this.def()!, chart: '' }, this.answer(), this.api) : 'bars'));
  protected readonly kind = computed<ChartKind>(() => this.def()?.chart || this.auto());
  /** The name of the kind pointed at, or else the one drawn, beside the row of kinds: what each glyph is. */
  protected readonly kindName = computed(() => kinds.find(k => k[0] === (this.pointed() ?? this.kind()))?.[1] ?? '');
  /** The kind under the pointer or in focus: its name stands beside the row while it is, so no glyph waits on a tooltip. */
  protected readonly pointed = signal<ChartKind | undefined>(undefined);
  protected readonly people = computed(() => [...this.api.people()].map(([id, name]) => ({ id, name })).sort((a, b) => (a.id === this.api.me()?.id ? -1 : b.id === this.api.me()?.id ? 1 : a.name.localeCompare(b.name))));
  protected readonly whose = computed(() => this.scopes().find(s => s[0] === (this.def()?.scope || 'all'))![1]);
  protected readonly sentence = computed(() => {
    const d = this.def(), o = this.object(), b = this.board();
    return (d?.filters ?? []).map((f, at) => ({ f, at })).filter(({ f }) => f.field !== b?.on).map(({ f, at }) => {
      const of = this.reports.field(d!, f.field);
      const [label, value] = o ? words(this.api, of && of.object !== o.name ? (this.api.object(of.object) ?? o) : o, { ...f, field: of?.field.name ?? f.field }) : [f.field, String(f.value ?? '')];
      // A span of days the list's words lack ("last_90_days") reads as its own words.
      const said = f.value === 'now' ? (f.op.startsWith('<') ? 'before now' : 'after now') : /^[a-z]+(_[a-z0-9]+)+$/.test(value) ? value.replace(/_/g, ' ') : value;
      return { label: of && of.object !== o?.name ? of.label : label, value: said, at };
    });
  });
  protected readonly withLabel = computed(() => (this.def()?.with === 'history' ? 'time in each stage' : (this.reports.beside(this.def()!)?.label ?? this.def()?.with ?? '')));
  /** The one object that can stand beside: what this one looks up to, what looks up to it, and its stays in each stage. */
  protected readonly related = computed(() => {
    const o = this.object();
    if (!o) return [];
    const up = o.fields.filter(f => f.type === 'lookup' && f.lookup && this.api.object(f.lookup) && this.api.object(f.lookup)!.kind !== 'kit').map(f => ({ with: f.name, label: f.label, object: f.lookup }));
    const down = (o.related ?? []).filter(r => this.api.object(r.object)).map(r => ({ with: `${r.object}.${r.field}`, label: this.api.object(r.object)!.plural_label, object: r.object as string | undefined }));
    return [...up, ...down, ...(o.fields.some(f => f.type === 'stage') ? [{ with: 'history', label: 'Time in each stage', object: undefined }] : [])];
  });
  /** Every field the report can name: its object's, then the one beside it. */
  private readonly all = computed<Offered[]>(() => {
    const d = this.def(), o = this.object();
    if (!d || !o) return [];
    const ok = (f: Field) => !f.name.startsWith('has_manual_') && !['rich_text'].includes(this.api.kind(f));
    const system = ['created_at', 'created_by', 'updated_at', 'updated_by', 'last_activity_at', 'last_activity_date', 'owner_team_id', 'last_viewed_at'];
    const own = [...o.fields.filter(f => ok(f) && !system.includes(f.name)), ...o.fields.filter(f => ok(f) && system.includes(f.name))].map(f => ({ name: f.name, field: f, label: f.label, from: o.label }));
    const b = this.reports.beside(d);
    const beside = b ? b.object.fields.filter(ok).map(f => ({ name: b.prefix + f.name, field: f, label: `${b.object.label}: ${f.label}`, from: b.object.label })) : [];
    const stay = d.with === 'history' ? ['history.stage', 'history.days', 'history.entered_at'].map(n => ({ name: n, field: this.reports.field(d, n)!.field, label: this.reports.field(d, n)!.label, from: 'Stage' })) : [];
    return [...stay, ...own, ...beside];
  });
  constructor() {
    if (!this.api.browser) return;
    effect(() => {
      const id = this.id(), ready = !!this.api.cat();
      if (ready) untracked(() => this.open(id));
    });
    // The picture follows the question: each change is asked again, of the newest records while it is being built.
    effect(() => {
      const d = this.def();
      this.whole();
      this.board();
      if (d) untracked(() => this.run());
    });
    const stop = this.api.onChange(object => this.def() && [this.def()!.object, this.answer()?.lists, '*'].includes(object) && this.run(true));
    effect(onCleanup => onCleanup(() => stop()));
  }

  private async open(id: string) {
    this.lost.set('');
    this.reports.list().then(l => this.folders.set(l.folders), () => {});
    if (id === 'new') {
      this.saved.set(undefined);
      this.name.set('');
      if (this.o() && this.api.object(this.o()!)) this.begin(this.o()!);
      else this.def.set(undefined);
      return;
    }
    if (this.saved()?.id === +id) return;
    this.def.set(undefined);
    try {
      this.show(await this.reports.get(+id));
    } catch (e) {
      this.lost.set(refusal(e).lines.map(l => l.text).join(' '));
    }
  }

  private show(s: Saved) {
    this.saved.set(s);
    this.name.set(s.name);
    this.folder.set(s.folder);
    this.whole.set(false);
    this.opened.set(new Set());
    this.def.set(structuredClone(s.definition));
  }

  /** A new report of an object starts as its count, with the columns its list shows. */
  protected begin(object: string) {
    const o = this.api.object(object)!;
    this.editing.set(true);
    this.def.set({ object, columns: (o.views?.[0]?.columns ?? o.fields.map(f => f.name)).filter(c => !c.includes('.')).slice(0, 6), rows: [], values: [], filters: [] });
  }

  /** A total over stages that end the path and stages still open would add what is won to what may be: it is not drawn. */
  protected mixed(a: Answer) { return a.levels[0]?.kind === 'stage' && a.rows.some(r => ['won', 'lost'].includes(r.tone ?? '')) && a.rows.some(r => !['won', 'lost'].includes(r.tone ?? '')); }
  /** A group's figure as the table shows it: added to those before it where the report runs on. */
  protected shown(r: Bucket, i: number) {
    const a = this.answer()!;
    if (!this.def()?.running) return r.values[i];
    const at = a.rows.indexOf(r);
    return at < 0 ? r.values[i] : a.rows.slice(0, at + 1).reduce((s, x) => s + (Number(x.values[i]) || 0), 0);
  }
  /** A group's count as the table shows it: with those before it, where the report runs on and the count is its figure. */
  protected shownCount(r: Bucket) {
    const a = this.answer()!;
    return this.def()?.running ? a.rows.slice(0, a.rows.indexOf(r) + 1).reduce((s, x) => s + x.count, 0) : r.count;
  }
  /** What an empty well takes, shown as a chip that isn't there yet. */
  protected example(well: Well) {
    const o = this.object(), pick = (ok: (f: Field) => boolean) => o?.fields.find(ok)?.label;
    return { rows: pick(f => f.type === 'stage') ?? pick(f => f.type === 'picklist') ?? 'Owner', across: 'Owner', columns: pick(f => !!f.is_name) ?? 'Name', values: 'Count' }[well];
  }
  protected rename(i: number, label: string) {
    if (this.renaming() !== i) return;
    this.renaming.set(-1);
    const d = this.def()!;
    this.change({ values: d.values!.map((x, at) => (at === i ? { ...x, label: label.trim() || undefined } : x)) });
  }
  /** A field the catalog no longer has, taken out of every place the report names it. */
  protected strip(name: string) {
    const d = this.def()!, keep = (n?: string) => n !== name;
    this.change({ rows: (d.rows ?? []).filter(b => keep(b.field)), across: d.across && keep(d.across.field) ? d.across : undefined, values: (d.values ?? []).filter(v => keep(v.field) && keep(v.since)),
      columns: (d.columns ?? []).filter(keep), filters: (d.filters ?? []).filter(f => keep(f.field)), date: keep(d.date) ? d.date : undefined });
  }
  protected noun(n: number) { const a = this.answer(); return plural(n, a?.noun[0] ?? 'record', a?.noun[1] ?? 'records'); }
  protected total(a: Answer) { return this.reports.headline(a, this.fig()); }
  /** An average worked from fewer records than its row counts says how many: the rest had nothing to average (a case not answered yet). */
  protected of(c: Cell, i: number) { const n = c.of?.[i]; return n == null || this.def()?.running ? '' : t('report.avg_of', 'average of {n, number}', { n }); }
  protected cellText(c: Cell, a: Answer) { return a.values.length ? this.reports.figure(c.values[this.fig()], a.values[this.fig()].kind, true) : String(c.count); }
  protected span(a: Answer) { return 2 + (a.columns ? a.columns.length : a.values.length); }
  /** The table counts each group's records itself, unless one of the report's figures already is that count. */
  protected counted(a: Answer) { return !a.values.some(v => v.fn === 'count' && !v.field); }
  protected without<T>(list: T[], i: number) { return list.filter((_, at) => at !== i); }
  /** Names in a sentence: "Amount and Expected Revenue". */
  protected listed(names: string[]) { return names.length > 1 ? `${names.slice(0, -1).join(', ')} and ${names[names.length - 1]}` : (names[0] ?? ''); }
  protected clock(h: number) { return `${h % 12 || 12}:00 ${h < 12 ? 'AM' : 'PM'}`; }
  protected keyOf(at: At[]) { return JSON.stringify(at); }
  protected cellAt(at: At[], column: any): At[] { return [at[0], at[1] ?? null, { value: column }]; }
  /** What is asked: the saved report by its id, or the question as it now stands. */
  protected readonly source = computed(() => (this.dirty() || !this.saved() ? this.def()! : this.saved()!.id));
  /**
   * The dashboard's period and whose, while the report is as it was saved: the day it is put on
   * is the one the dashboard's tile reads, so the report counts what the tile counted.
   */
  protected readonly board = computed(() => {
    const d = this.def(), p = this.p();
    if (!d || !p || !this.saved() || this.dirty() || d.date === '-') return undefined;
    const on = d.date || d.filters?.find(f => ['date', 'datetime'].includes(this.api.field(d.object, f.field)?.type ?? ''))?.field || 'created_at';
    return { period: p, whose: this.w() || undefined, on };
  });
  protected glyph(f: Field): Meaning {
    const k = this.api.kind(f);
    return k === 'date' || k === 'datetime' ? 'date' : k === 'lookup' ? 'lookup' : k === 'picklist' || k === 'multi_picklist' ? 'picklist' : k === 'checkbox' ? 'checkbox' : k === 'stage' ? 'opp' : ['currency', 'number', 'percent'].includes(k) ? 'chart-number' : 'note';
  }
  protected exportLink(figures: boolean) { return this.reports.exportLink(this.source(), figures, this.boardAsk()); }
  protected boardAsk() { const b = this.board(); return b ? { period: b.period, whose: b.whose } : {}; }
  /** The report read as it is saved, without the dashboard's period. */
  protected leaveBoard() { this.router.navigate([], { queryParams: { p: null, w: null }, queryParamsHandling: 'merge', replaceUrl: true }); }

  // ---- The question, changed.

  protected change(patch: Partial<Definition>) {
    this.def.update(d => ({ ...d!, ...patch }));
    this.opened.set(new Set());
  }
  protected setKind(k: ChartKind) { this.change({ chart: k === this.auto() ? '' : k }); }
  protected setWith(w: string) {
    const d = this.def()!, keep = (n: string) => !n.includes('.') ;
    this.change({ with: w || undefined, rows: (d.rows ?? []).filter(b => keep(b.field)), across: d.across && keep(d.across.field) ? d.across : undefined, values: (d.values ?? []).filter(v => keep(v.field ?? '')),
      columns: (d.columns ?? []).filter(keep), filters: (d.filters ?? []).filter(f => keep(f.field)) });
  }
  protected used(name: string) {
    const d = this.def()!;
    return (d.rows ?? []).some(b => b.field === name) || d.across?.field === name || (d.values ?? []).some(v => v.field === name) || (d.columns ?? []).includes(name);
  }
  /** Whether a well takes a field: anything but long text groups, numbers, ticks and days add up. */
  protected takes(well: Well, name: string) {
    const f = this.all().find(x => x.name === name);
    if (!f) return false;
    const k = this.api.kind(f.field);
    if (well === 'values') return ['currency', 'number', 'percent', 'checkbox', 'date', 'datetime'].includes(k);
    return well === 'columns' ? !name.startsWith('history.') : k !== 'long_text';
  }
  protected room(well: Well) {
    const d = this.def()!;
    return well === 'rows' ? (d.rows?.length ?? 0) < 2 : well === 'across' ? !d.across : well === 'values' ? (d.values?.length ?? 0) < 6 : (d.columns?.length ?? 0) < 12;
  }
  protected offered(well?: Well, typed = this.find()) {
    const q = typed.trim().toLowerCase();
    return this.all().filter(f => (!well || this.takes(well, f.name)) && f.label.toLowerCase().includes(q) && !(well === 'columns' && this.def()!.columns?.includes(f.name)));
  }
  /** A field put into a well, the way its kind is used there: a number summed, a tick as its share, a day as its latest. */
  protected put(well: Well, name: string, at?: number) {
    const d = this.def()!, f = this.all().find(x => x.name === name);
    if (!f || !this.takes(well, name)) return;
    const k = this.api.kind(f.field), ins = <T,>(list: T[], x: T) => { const out = [...list]; out.splice(at ?? out.length, 0, x); return out; };
    switch (well) {
      case 'rows': if (!(d.rows ?? []).some(b => b.field === name)) this.change({ rows: ins(d.rows ?? [], { field: name }).slice(0, 2), across: d.across?.field === name ? undefined : d.across }); break;
      case 'across': this.change({ across: { field: name }, rows: (d.rows ?? []).filter(b => b.field !== name) }); break;
      case 'values': this.change({ values: ins(d.values ?? [], { fn: k === 'checkbox' ? 'share' : k === 'date' || k === 'datetime' ? 'max' : 'sum', field: name }).slice(0, 6) }); break;
      case 'columns': this.change({ columns: ins((d.columns ?? []).filter(c => c !== name), name) }); break;
    }
  }
  protected take(well: Well, i: number) {
    const d = this.def()!;
    this.change(well === 'rows' ? { rows: this.without(d.rows ?? [], i) } : well === 'across' ? { across: undefined } : well === 'values' ? { values: this.without(d.values ?? [], i) } : { columns: this.without(d.columns ?? [], i) });
  }
  /** A well's chips: each field in it, with how it is cut or added up, which a press changes. */
  protected chips(well: Well) {
    const d = this.def()!, of = (n: string) => this.reports.field(d, n), kind = (n: string) => (of(n) ? this.api.kind(of(n)!.field) : '');
    // A field hidden from the reader is not in their catalog: it reads as its name, struck.
    const said = (n: string) => n.charAt(0).toUpperCase() + n.slice(1).replace(/_/g, ' ');
    const cut = (b: By, set: (by: string) => void) => {
      const day = ['date', 'datetime'].includes(kind(b.field));
      return { name: b.field, label: of(b.field)?.label ?? said(b.field), how: day ? `by ${(cuts.find(c => c[0] === (b.by || 'month'))?.[1] ?? '').toLowerCase()}` : '', value: b.by || 'month', menu: day ? cuts : [], hidden: !of(b.field), set };
    };
    switch (well) {
      case 'rows': return (d.rows ?? []).map((b, i) => cut(b, by => this.change({ rows: d.rows!.map((x, at) => (at === i ? { ...x, by } : x)) })));
      case 'across': return d.across ? [cut(d.across, by => this.change({ across: { ...d.across!, by } }))] : [];
      case 'values': return (d.values ?? []).map((m, i) => {
        const k = kind(m.field ?? ''), menu = m.since || !m.field ? [] : k === 'checkbox' ? [] : ['date', 'datetime'].includes(k) ? fns.filter(f => ['min', 'max'].includes(f[0])) : fns.filter(f => f[0] !== 'share');
        // A figure renamed says what it is of, so one field reads by one name wherever it stands.
        const field = m.field ? (of(m.field)?.label ?? said(m.field)) : 'Count', fn = (fns.find(f => f[0] === m.fn)?.[1] ?? m.fn).toLowerCase();
        return { name: m.field ?? '', label: m.label || field, how: !m.field ? '' : m.label ? t('report.figure_of', '{fn} of {field}', { fn, field }) : fn, value: m.fn, hidden: !!m.field && (!of(m.field) || m.field === this.gone()), menu: [...menu, ['rename', 'Rename'] as [string, string]],
          set: (fn: string) => (fn === 'rename' ? this.renaming.set(i) : this.change({ values: d.values!.map((x, at) => (at === i ? { ...x, fn } : x)) })) };
      });
      default: return (d.columns ?? []).map(n => ({ name: n, label: of(n)?.label ?? said(n), how: '', value: '', menu: [] as [string, string][], hidden: !of(n) || n === this.gone(), set: (_: string) => {} }));
    }
  }

  // ---- Dragging a field, or a chip, into a well.

  protected grab(e: PointerEvent, name: string, label: string, from?: Well, at?: number) {
    if (e.pointerType !== 'mouse' || e.button !== 0 || (e.target as HTMLElement).closest('.rp-x')) return;
    this.drag.set({ name, label, x: e.clientX, y: e.clientY, sx: e.clientX, sy: e.clientY, moved: false, from, at });
  }
  protected dragged(e: PointerEvent) {
    const g = this.drag();
    if (!g) return;
    const moved = g.moved || Math.hypot(e.clientX - g.sx, e.clientY - g.sy) > 5;
    const well = moved ? ((document.elementFromPoint(e.clientX, e.clientY)?.closest('[data-well]')?.getAttribute('data-well') ?? undefined) as Well | undefined) : undefined;
    this.drag.set({ ...g, x: e.clientX, y: e.clientY, moved, over: well && this.takes(well, g.name) && (this.room(well) || well === g.from) ? well : undefined });
    if (moved) getSelection()?.removeAllRanges();
  }
  /** Let go over a well, the field goes in; a chip let go anywhere else leaves its well. */
  protected dropped() {
    const g = this.drag();
    if (!g) return;
    this.drag.set(undefined);
    if (!g.moved) return;
    if (g.from && g.over !== g.from) this.take(g.from, g.at!);
    if (g.over && g.over !== g.from) this.put(g.over, g.name);
    // The press that ends a drag is not a press on what lies under it.
    const swallow = (e: Event) => e.stopPropagation();
    addEventListener('click', swallow, { capture: true, once: true });
    setTimeout(() => removeEventListener('click', swallow, true));
  }

  // ---- Asking.

  protected async run(quiet = false) {
    const d = this.def();
    if (!d) return;
    const mine = ++this.asked, sample = this.dirty() && !this.whole();
    if (!quiet && !this.answer()) this.load.set({ state: 'loading' });
    try {
      const value = await this.reports.run(this.dirty() || !this.saved() ? d : this.saved()!.id, { sample: sample ? '1' : undefined, ...this.boardAsk() });
      if (mine !== this.asked) return;
      if (this.fig() >= Math.max(1, value.values.length)) this.fig.set(0);
      this.load.set({ state: 'ready', value });
      this.fresh.set(true);
      setTimeout(() => this.fresh.set(false), 400);
    } catch (e) {
      if (mine === this.asked) this.load.set({ state: 'failed', said: refusal(e).lines.map(l => l.text).join(' '), status: refusal(e).status, field: refusal(e).lines.find(l => l.field)?.field });
    }
  }

  protected fold(key: string) {
    const open = new Set(this.opened());
    if (!open.delete(key)) open.add(key);
    this.opened.set(open);
  }

  // ---- Keeping.

  protected save(opener: HTMLElement) {
    const s = this.saved();
    if (s?.may_change && !this.copying) return void this.keep();
    this.saveAs(opener);
  }
  protected saveAs(opener: HTMLElement) {
    this.copying = true;
    this.wrong.set('');
    this.typedName.set(this.saved() ? `${this.name()} (mine)` : this.name());
    if (this.saved() && !this.saved()!.may_change) this.folder.set('');
    this.popOpen.set(true);
    setTimeout(() => this.saver()?.show(opener));
  }
  protected async keep() {
    const s = this.saved(), fresh = this.copying || !s;
    try {
      const kept = await this.reports.save({ id: fresh ? undefined : s!.id, name: fresh ? this.typedName().trim() : this.name(), folder: this.folder(), definition: this.def()! });
      this.copying = false;
      this.saver()?.close();
      this.saved.set(kept);
      this.name.set(kept.name);
      this.def.set(structuredClone(kept.definition));
      this.toasts.show(`Saved “${kept.name}”`);
      if (fresh) this.router.navigate(['/reports', kept.id], { replaceUrl: !s });
    } catch (e) {
      const said = refusal(e).lines.map(l => l.text).join(' ');
      if (this.saver()?.open()) this.wrong.set(said);
      else this.toasts.show(said);
    }
  }
  protected async remove() {
    this.asking.set(false);
    try {
      await this.reports.remove(this.saved()!.id);
      this.router.navigate(['/reports']);
    } catch (e) {
      this.toasts.show(refusal(e).lines.map(l => l.text).join(' '));
    }
  }

  protected async boards(opener: HTMLElement) {
    this.mine.set((await this.reports.dashboards()).filter(b => b.may_change));
    this.adder()?.show(opener);
  }
  /** A new dashboard is asked its name as it is made. */
  protected readonly naming = signal(false);
  /** The dashboard it was just put on: said where it was asked, with the way to open it. */
  protected readonly added = signal<{ id: number; name: string; made: boolean } | undefined>(undefined);
  protected async addTo(b: Dashboard | undefined, named = '') {
    if (!b && !named.trim()) return;
    try {
      const board = b ?? (await this.reports.saveDashboard({ name: named.trim(), folder: this.saved()!.folder, tiles: [] }));
      await this.reports.addTile(board.id, this.saved()!.id);
      this.naming.set(false);
      this.added.set({ id: board.id, name: board.name ?? named.trim(), made: !b });
    } catch (e) {
      this.toasts.show(refusal(e).lines.map(l => l.text).join(' '));
    }
  }
  /** Enter in the field picker takes the field that matches first, the one lit. */
  protected takeFirst(pop: Pop) {
    const f = this.offered(this.adding())[0];
    if (!f) return;
    this.put(this.adding()!, f.name);
    pop.close();
  }
  /** A filter of the report being changed, by its place among them; none when one is being added. */
  private readonly editAt = signal<number | undefined>(undefined);
  protected readonly editedFilter = computed(() => { const i = this.editAt(); return i == null ? undefined : this.def()?.filters?.[i]; });
  protected openFilter(pop: Pop, at: HTMLElement, i?: number) {
    this.editAt.set(i);
    pop.toggle(at);
  }
  protected filtered(add: Filter[]) {
    const all = [...(this.def()?.filters ?? [])], i = this.editAt();
    if (i == null) all.push(...add);
    else all.splice(i, 1, ...add);
    this.change({ filters: all });
  }

  // ---- Sending.

  protected async openSending() {
    this.wrong.set('');
    const me = this.api.me()!.id;
    try {
      const got = await this.reports.schedule(this.saved()!.id);
      this.may.set(got.may);
      this.sending.set(got.schedule ?? { every: 'week', hour: 8, weekday: 1, recipients: [me], mail: false });
    } catch (e) {
      this.toasts.show(refusal(e).lines.map(l => l.text).join(' '));
    }
  }
  /** Saved into a shared folder, a report can be sent to everyone who can then open it. */
  protected async shareIn(folder: string) {
    const s = this.saved()!;
    try {
      this.saved.set(await this.reports.save({ id: s.id, name: s.name, folder, definition: s.definition }));
      this.folder.set(folder);
      this.may.set((await this.reports.schedule(s.id)).may);
    } catch (e) {
      this.wrong.set(refusal(e).lines.map(l => l.text).join(' '));
    }
  }
  protected send(patch: Partial<Sending>) { this.sending.update(s => ({ ...s!, ...patch })); }
  protected toggleTo(id: number) { this.sending.update(s => ({ ...s!, recipients: s!.recipients.includes(id) ? s!.recipients.filter(x => x !== id) : [...s!.recipients, id] })); }
  protected async keepSending() {
    const s = this.sending()!;
    try {
      const got = await this.reports.setSchedule(this.saved()!.id, { every: s.every, hour: s.hour, weekday: s.weekday, recipients: s.recipients });
      this.sending.set(undefined);
      // The toast says where it lands, as the dialog did: the bell always, mail only from a connected mailbox.
      this.toasts.show(t('report.sending_set', '{every, select, day {Every day} week {Every {weekday}} other {On the 1st of each month}} at {time}, in each person’s bell{mail, select, yes { and their mail} other {. No mail goes until a mailbox is connected}}.',
        { every: s.every, weekday: days[s.weekday], time: this.clock(s.hour), mail: (got?.schedule?.mail ?? s.mail) ? 'yes' : 'no' }));
    } catch (e) {
      this.wrong.set(refusal(e).lines.map(l => l.text).join(' '));
    }
  }
  protected async stopSending() {
    await this.reports.setSchedule(this.saved()!.id, {});
    this.sending.set(undefined);
    this.toasts.show('It won’t be sent any more');
  }
}
