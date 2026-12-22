import { NgComponentOutlet, NgTemplateOutlet } from '@angular/common';
import { Component, ViewEncapsulation, computed, effect, inject, input, signal, untracked, viewChild } from '@angular/core';
import { Router, RouterLink } from '@angular/router';
import { Api, Field, Filter, Rec, Share, Standing, refusal } from '../api';
import { Asks, asked, starts } from '../gadgets/asks';
import { Mini } from '../plots/mini';
import { ShareButton, Star } from '../share/share';
import { Shares } from '../share/shares';
import { Picked } from '../plots/plot';
import { Chart } from './charts';
import { FilterAdd, spanSaid, words } from '../list/filters';
import { collate, list, lower, minuteOf, num, weekdayName, when } from '../format';
import { bold, parts, t } from '../i18n';
import { app } from '../manifest';
import { Count, Face, Glyph, Hidden, Info, Meaning, Phrase, Tile } from '../marks/marks';
import { Pop } from '../marks/pop';
import { ReportRows } from './rows';
import { Answer, At, Bucket, By, Cell, ChartKind, Dashboard, Definition, Kind, ReportsApi, Saved, Sending, allOf, chosen, count, counted, cuts, flows, fns, hiddenSaid, own, plotted, ringable, stages, unadded } from './api';
import { Dialog, Toasts } from '../../ui';

type Load = { state: 'loading' } | { state: 'ready'; value: Answer } | { state: 'failed'; said: string; status: number; field?: string };
type Well = 'rows' | 'across' | 'values' | 'columns';
interface Offered { name: string; field: Field; label: string }

const kinds = (): [ChartKind, string, Meaning][] => [
  ['number', t('report.kind_number', 'One number'), 'chart-number'], ['bars', t('report.kind_bars', 'Bars'), 'chart-bars'], ['stacked', t('report.kind_stacked', 'Stacked bars'), 'chart-columns'], ['line', t('report.kind_line', 'A line over time'), 'chart-line'],
  ['ring', t('report.kind_ring', 'A ring'), 'chart-share'], ['funnel', t('report.kind_funnel', 'A funnel'), 'chart-funnel'], ['pairs', t('report.kind_pairs', 'Pairs'), 'chart-pairs'], ['bands', t('report.kind_bands', 'Bands over time'), 'chart-bands'],
  ['heat', t('report.kind_heat', 'A heat map'), 'chart-heat'], ['calendar', t('report.kind_calendar', 'A calendar'), 'calendar'], ['road', t('report.kind_road', 'A road map'), 'chart-road'],
  ['burn', t('report.kind_burn', 'A burndown'), 'chart-burn'], ['dots', t('report.kind_dots', 'Dots'), 'chart-dots'], ['table', t('report.kind_table', 'A table'), 'chart-table'],
];

const fits = (k: ChartKind, a: Answer | undefined): boolean => {
  if (a?.kind) return k === 'table' || k === a.chart;
  const first = a?.levels[0], figures = a?.values ?? [], dated = first?.kind === 'date' && first.by !== 'age';
  const two = a?.columns ? a.columns.length === 2 && figures.length < 2 : figures.length === 2 && figures[0].kind === figures[1].kind;
  switch (k) {
    case 'pairs': return !!first && two && a!.rows.length < 40;
    case 'bands': return dated && !!a?.columns && (a?.rows.length ?? 0) > 2;
    case 'heat': return !!a?.columns && !!first;
    case 'calendar': return dated && first?.by === 'day';
    case 'road': return !!first && ['date', 'datetime'].includes(figures[0]?.kind);
    case 'burn': case 'dots': return false;
  }
  return true;
};

@Component({
  selector: 'app-report',
  imports: [Asks, Chart, Count, Dialog, Face, FilterAdd, Glyph, Hidden, Info, Mini, NgComponentOutlet, NgTemplateOutlet, Phrase, Pop, ReportRows, RouterLink, ShareButton, Shares, Star, Tile],
  styleUrls: ['./reports.css', '../gadgets/gadgets.css'],
  encapsulation: ViewEncapsulation.None,
  host: { '(document:pointermove)': 'dragged($event)', '(document:pointerup)': 'dropped()', '(document:keydown.escape)': 'drag.set(undefined)' },
  template: `
    <a class="back" routerLink="/reports"><app-i m="back" [s]="14" [b]="true" />{{ t('route.reports', 'Reports') }}</a>
    @if (lost()) {
      <div class="card state" role="status"><app-i m="report" [s]="24" /><h2>{{ t('report.lost', 'No such report') }}</h2><p>{{ lost() }}</p><div class="state-a"><a class="btn primary" routerLink="/reports">{{ t('report.all', 'All reports') }}</a></div></div>
    } @else if (!def()) {
      @if (id() === 'new') {
        <h1 class="rp-new-h">{{ t('report.what_about', 'What is it about?') }}</h1>
        <div class="rp-objs">
          @for (o of objects(); track o.name) {
            <button type="button" class="card rp-obj" (click)="begin(o.name)"><app-tile [object]="o.name" size="lg" /><b>{{ o.plural_label }}</b></button>
          }
        </div>
        @if (reports.kinds().length) {
          <h1 class="rp-new-h">{{ t('report.ready_drawn', 'Ready drawn') }}</h1>
          <div class="rp-objs rp-kindset">@for (k of reports.kinds(); track k.name) {<button type="button" class="card rp-obj" [title]="k.about" (click)="start(k)"><app-mini [kind]="k.chart" [object]="k.object" /><b>{{ k.title }}</b></button>}</div>
        }
      } @else {
        <div class="rp-head" role="status" [attr.aria-label]="t('common.loading', 'Loading')"><div class="rp-t"><span class="skel tall" [style.width.px]="260"></span></div></div>
        <section class="card rp-chart"><div class="ch-bone">@for (w of [70, 100, 84, 46]; track $index) {<span class="skel bar" [style.width.%]="w"></span>}</div></section>
      }
    } @else {
      @let d = def()!;
      @let o = object();
      <header class="rp-head">
        <div class="rp-t">
          <h1>{{ name() || computed()?.title || t('report.new', 'New report') }}@if (computed()?.how; as how) {<app-info [text]="how" />}@if (saved(); as s) {<app-star kind="report" [id]="s.id" [name]="s.name" [starred]="!!s.is_starred" />}</h1>
          <p class="meta">
            @if (saved(); as s) {{{ s.folder || (s.template || s.shared.length ? t('share.shared', 'Shared') : t('saved.yours', 'Only you')) }}} @else {{{ t('report.not_saved', 'Not saved') }}}
            @if (answer(); as a) {@if (!a.hidden?.length) { · {{ noun(a.count) }}}@if (a.sampled) { {{ t('report.of_newest', 'of the newest {n, number}', { n: 2000 }) }} · <button type="button" class="rp-lnk" (click)="whole.set(true)">{{ t('report.count_all', 'Count them all') }}</button>}}
          </p>
        </div>
        <div class="rp-acts">
          @if (saved(); as s) {@if (s.may_change && !api.cat()?.alone) {<app-share kind="report" [id]="s.id" [standing]="s" [ready]="!!s.template" (changed)="reshared($event)" />}}
          <button type="button" class="btn icon" #mb [attr.aria-label]="t('report.menu', 'Export, send and more')" [title]="t('report.menu', 'Export, send and more')" aria-haspopup="menu" (click)="more.toggle(mb)"><app-i m="more" /></button>
          <app-pop #more role="menu" align="right">
            @if (answer() && !answer()!.hidden?.length) {
              @if (d.rows?.length || d.across) {<a role="menuitem" [href]="exportLink(true)" download><app-i m="export" [s]="18" />{{ t('report.export_figures', 'Export the figures') }}</a>}
              <a role="menuitem" [href]="exportLink(false)" download><app-i m="export" [s]="18" />{{ t('report.export_records', 'Export the records') }}</a>
            }
            @if (saved(); as s) {
              <button type="button" role="menuitem" (click)="openSending()"><app-i m="send" [s]="18" />{{ t('report.schedule', 'Send on a schedule') }}</button>
              <button type="button" role="menuitem" class="only-phone" #adm (click)="boards(adm)"><app-i m="dashboard" [s]="18" />{{ t('report.to_dashboard', 'Add to dashboard') }}</button>
              @if (!blocked()) {<button type="button" role="menuitem" #cp (click)="saveAs(cp)"><app-i m="copy" [s]="18" />{{ t('report.copy', 'Save a copy') }}</button>}
              @if (s.may_give) {<hr /><button type="button" role="menuitem" (click)="asking.set(true)"><app-i m="delete" [s]="18" />{{ t('common.delete', 'Delete') }}</button>}
            }
          </app-pop>
          @if (saved() && !blocked()) {<button type="button" class="btn hide-phone" #ad (click)="boards(ad)"><app-i m="dashboard" [s]="18" />{{ t('report.to_dashboard', 'Add to dashboard') }}</button>}
          @if (!blocked()) {<button type="button" class="btn only-phone" (click)="editing.set(true)"><app-i m="edit" [s]="18" />{{ t('common.edit', 'Edit') }}</button>}
          @if (!blocked() && (dirty() || saved()?.may_change)) {<button type="button" class="btn" [class.primary]="dirty() && !popOpen() && !(status() === 400 && gone())" #sb [disabled]="!dirty()" (click)="save(sb)">{{ t('common.save', 'Save') }}</button>}
          <app-pop #adder look="cmenu" role="menu" align="right" (closed)="naming.set(false); added.set(undefined)">
            @if (added(); as b) {
              <div class="rp-added" role="status"><p><app-i m="done" [s]="16" [b]="true" />{{ b.made ? t('report.made_dashboard', 'Made {name}, with this report on it', { name: b.name }) : t('report.added_to', 'Added to {name}', { name: b.name }) }}</p>
                <div class="pop-f"><span class="grow"></span><a class="btn primary sm" [routerLink]="['/dashboards', b.id]">{{ t('report.open_dashboard', 'Open {name}', { name: b.name }) }}</a></div></div>
            } @else if (naming()) {
              <form class="rp-newdb" (submit)="$event.preventDefault(); addTo(undefined, dn.value)">
                <div class="field"><label for="rp-dbname">{{ t('report.new_dashboard_name', 'Name of the new dashboard') }}</label><input id="rp-dbname" class="in" autofocus required #dn [placeholder]="name()" /></div>
                <div class="pop-f"><span class="grow"></span><button class="btn primary sm"><app-i m="add" [s]="16" />{{ t('report.make_dashboard', 'Make it') }}</button></div>
              </form>
            } @else {
              <div class="cmenu-h">{{ t('report.add_to_menu', 'Add to') }}</div>
              @for (b of mine(); track b.id) {<button type="button" role="menuitem" (click)="$event.stopPropagation(); addTo(b)"><app-i m="dashboard" [s]="18" />{{ b.name }}</button>}
              @if (!mine().length) {<p class="rp-none">{{ t('report.none_yours', 'None of the dashboards is yours to change.') }}</p>}
              <hr /><button type="button" role="menuitem" (click)="$event.stopPropagation(); naming.set(true)"><app-i m="add" [s]="18" />{{ t('dash.new', 'New dashboard') }}</button>
            }
          </app-pop>
          <app-pop #saver look="pop savepop" role="dialog" [label]="t('report.save_label', 'Save the report')" align="right" (closed)="popOpen.set(false)">
            <div class="field"><label for="rp-name">{{ t('common.name', 'Name') }}</label><input id="rp-name" autofocus [value]="name()" #nm (input)="typedName.set(nm.value)" (keydown.enter)="keep()" /></div>
            @if (!api.cat()?.alone) {<div class="field"><span class="field-label">{{ t('share.with', 'Shared with') }}</span><app-shares kind="report" [(shares)]="sharing" /></div>}
            <div class="field"><label for="rp-folder">{{ t('report.folder', 'Folder') }}</label><input id="rp-folder" class="in" list="rp-folders" [value]="folder()" [placeholder]="t('report.no_folder', 'None')" #nf (input)="folder.set(nf.value.trim())" /><datalist id="rp-folders">@for (f of folders(); track f) {<option [value]="f"></option>}</datalist></div>
            @if (wrong()) {<p class="field-error" role="alert">{{ wrong() }}</p>}
            <div class="pop-f"><button type="button" class="btn sm" (click)="saver.close()">{{ t('common.cancel', 'Cancel') }}</button><button type="button" class="btn primary sm" [disabled]="!typedName().trim()" (click)="keep()">{{ t('common.save', 'Save') }}</button></div>
          </app-pop>
        </div>
      </header>

      <div class="rp-body" [class.open]="editing()" [class.solo]="blocked()">
        @if (!blocked()) {
        <aside class="card rp-build" #bp [attr.aria-label]="t('report.build', 'Build the report')">
          <div class="rp-bh only-phone"><h2>{{ t('common.edit', 'Edit') }}</h2><button type="button" class="btn primary sm" (click)="editing.set(false)">{{ t('common.done', 'Done') }}</button></div>
          <section>
            <h3>{{ t('launcher.records', 'Records') }}</h3>
            <div class="rp-chips">
              <span class="chip rp-rec"><app-tile [object]="d.object" size="xs" />{{ o?.plural_label ?? d.object }}</span>
              @if (d.with) {
                <button type="button" class="chip" [attr.aria-label]="t('report.without', 'Without {beside}', { beside: withLabel() })" (click)="setWith('')"><app-phrase [of]="parts('report.with_chip', 'with {beside}', { beside: bold(withLabel()) })" /><app-i m="remove" [s]="12" [b]="true" /></button>
              } @else if (related().length && !d.kind) {
                <button type="button" class="chipadd" #wb [attr.aria-label]="t('report.add_related', 'Add a related object')" [title]="t('report.with_related', 'With a related object')" aria-haspopup="menu" (click)="withs.toggle(wb)"><app-i m="add" [s]="14" [b]="true" /></button>
                <app-pop #withs role="menu">
                  <div class="cmenu-h">{{ t('report.with_menu', 'With') }}</div>
                  @for (r of related(); track r.with) {<button type="button" role="menuitem" (click)="setWith(r.with)">@if (r.object) {<app-tile [object]="r.object" size="xs" />} @else {<app-i m="history" [s]="18" />}{{ r.label }}</button>}
                </app-pop>
              }
            </div>
          </section>
          @if (computed(); as k) {
            <section><h3>{{ k.title }}</h3><app-asks [asks]="asks()" [told]="told()" (toldChange)="tell($event)" /></section>
          }
          @for (w of wells(); track w.key) {
            <section class="rp-well" [class.over]="drag()?.over === w.key" [class.can]="drag() && takes(w.key, drag()!.name)" [attr.data-well]="w.key">
              <h3>{{ w.label }}</h3>
              <div class="rp-chips">
                @for (c of chips(w.key); track c.name + $index) {
                  @if (w.key === 'values' && renaming() === $index) {
                    <input class="in rp-rename" autofocus [attr.aria-label]="t('report.name_of', 'Name of {figure}', { figure: c.label })" [value]="c.label" #rn (keydown.enter)="rename($index, rn.value)" (keydown.escape)="renaming.set(-1)" (blur)="rename($index, rn.value)" />
                  } @else {
                  <span class="chip rp-c" [class.hidden-f]="c.hidden" [attr.title]="c.hidden ? t('report.left_out', 'Hidden from your role: left out') : null" [class.lift]="drag()?.from === w.key && drag()?.at === $index" (pointerdown)="grab($event, c.name, c.label, w.key, $index)">
                    @if (c.hidden) {<app-i m="hidden" [s]="14" />}
                    @if (c.menu.length) {
                      <button type="button" class="rp-cm" #cb aria-haspopup="menu" [attr.aria-label]="c.label + ': ' + c.how" (click)="cm.toggle(cb)"><b>{{ c.label }}</b><i>{{ c.how }}</i></button>
                      <app-pop #cm role="menu">@for (x of c.menu; track x[0]) {<button type="button" role="menuitem" [class.on]="x[0] === c.value" (click)="cm.close(); c.set(x[0])">{{ x[1] }}</button>}</app-pop>
                    } @else {<b>{{ c.label }}</b>}
                    <button type="button" class="rp-x" [attr.aria-label]="t('report.remove_from', 'Remove {field} from {well}', { field: c.label, well: w.label })" (click)="take(w.key, $index)"><app-i m="remove" [s]="12" [b]="true" /></button>
                  </span>
                  }
                }
                @if (w.key === 'values' && !d.values?.length) {<span class="chip rp-implied" [title]="t('report.implied', 'Each group’s records are counted until a figure is added')">{{ count() }}</span>}
                @else if (!chips(w.key).length) {<span class="rp-ghost" aria-hidden="true">{{ t('report.eg', 'e.g. {example}', { example: example(w.key) }) }}</span>}
                @if (room(w.key)) {
                  <button type="button" class="chipadd" #ab [attr.aria-label]="t('report.add_to', 'Add to {well}', { well: w.label })" [title]="t('report.add_to', 'Add to {well}', { well: w.label })" aria-haspopup="listbox" (click)="adding.set(w.key); find.set(''); fields.toggle(ab)"><app-i m="add" [s]="14" [b]="true" /></button>
                }
              </div>
            </section>
          }
          @if (own('*')?.query; as bar) {<section class="rp-well"><h3>{{ t('list.filters', 'Filters') }}</h3><ng-container *ngComponentOutlet="bar; inputs: queried()" /></section>} @else {
          <section class="rp-well">
            <h3>{{ t('list.filters', 'Filters') }}</h3>
            <div class="rp-chips">
              @for (c of sentence(); track $index) {
                <ng-container *ngTemplateOutlet="filterChip; context: { $implicit: c, pop: filtb, d }" />
              }
              @if (!sentence().length) {<span class="rp-ghost" aria-hidden="true">{{ filterExample() }}</span>}
              @if (o) {<button type="button" class="chipadd" #fb2 [attr.aria-label]="t('list.add_a_filter', 'Add a filter')" [title]="t('list.add_a_filter', 'Add a filter')" (click)="openFilter(filtb, fb2)"><app-i m="add" [s]="14" [b]="true" /></button>}
            </div>
            <app-pop #filtb look="pop" role="dialog" [label]="t('list.add_a_filter', 'Add a filter')">
              @if (filtb.open() && o) {<app-filter-add [object]="o" [beside]="reports.beside(d)" [columns]="d.columns ?? []" [editing]="editedFilter()" (add)="filtb.close(); filtered($event)" />}
            </app-pop>
          </section>
          }
          @if (d.rows?.length) {
            <section class="rp-well">
              <h3>{{ t('list.order', 'Order') }}</h3>
              <div class="rp-chips">
                <button type="button" class="chip" #ob aria-haspopup="menu" [attr.aria-label]="t('report.order_named', 'Order: {order}', { order: order() })" (click)="om.toggle(ob)"><app-i [m]="(d.sort ?? '').startsWith('-') ? 'sorted-down' : 'sorted-up'" [s]="14" [b]="true" />{{ order() }}</button>
                <app-pop #om role="menu">@for (x of orders(); track x[0]) {<button type="button" role="menuitem" [class.on]="(d.sort ?? '') === x[0]" (click)="om.close(); change({ sort: x[0] || undefined })">{{ x[1] }}</button>}</app-pop>
              </div>
            </section>
          }
          <app-pop #fields look="pop" role="dialog" [label]="t('setup.fields.add', 'Add a field')">
            <div class="fadd">
              <input class="in fadd-q" [placeholder]="t('setup.fields.find', 'Find a field')" [attr.aria-label]="t('setup.fields.find', 'Find a field')" autofocus #fq [value]="find()" (input)="find.set(fq.value)" (keydown.enter)="$event.preventDefault(); takeFirst(fields)" />
              <div class="fadd-list tall" role="listbox">
                @for (f of offered(adding()); track f.name) {<button type="button" class="fadd-opt" role="option" [class.hot]="$first && find().trim()" (click)="put(adding()!, f.name); fields.close()"><app-i [m]="glyph(f.field)" [s]="16" />{{ f.label }}</button>}
              </div>
            </div>
          </app-pop>
          @if (!d.kind) {
          <div class="rp-palh hide-phone">
            <h3>{{ t('formula.fields', 'Fields') }} <span class="meta">{{ t('report.drag_in', 'drag one in') }}</span></h3>
            <input class="in fadd-q" [placeholder]="t('setup.fields.find', 'Find a field')" [attr.aria-label]="t('report.find_drag', 'Find a field to drag')" #pq (focus)="bp.scrollTop = bp.scrollHeight" (input)="palette.set(pq.value)" />
          </div>
          <section class="rp-pal hide-phone">
            <ul>
              @for (f of offered(undefined, palette()); track f.name) {
                <li><button type="button" class="rp-f" [class.used]="used(f.name)" #fb (pointerdown)="grab($event, f.name, f.label)" (click)="tapped.set(f); taps.toggle(fb)" aria-haspopup="menu"><app-i m="drag" [s]="14" /><app-i [m]="glyph(f.field)" [s]="16" /><span>{{ f.label }}</span>@if (used(f.name)) {<app-i m="done" [s]="14" [b]="true" />}</button></li>
              }
            </ul>
            <app-pop #taps role="menu" align="side">
              @if (tapped(); as f) {
                @for (w of wells(); track w.key) {@if (takes(w.key, f.name) && room(w.key)) {<button type="button" role="menuitem" (click)="put(w.key, f.name)">{{ w.verb }}</button>}}
              }
            </app-pop>
          </section>
          }
        </aside>
        }

        <div class="rp-main">
          @if (!blocked()) {
          <div class="rp-say" role="group" [attr.aria-label]="t('report.which', 'Which records')">
            <span class="rp-w">{{ o?.plural_label ?? d.object }}</span>
            @if (!api.cat()?.alone) {
              <span class="rp-w">{{ t('report.of', 'of') }}</span>
              <button type="button" class="chip" #wh aria-haspopup="menu" [attr.aria-label]="t('report.whose_is', 'Whose: {whose}', { whose: whose() })" (click)="wm.toggle(wh)"><b>{{ whose() }}</b><app-i m="opens" [s]="12" [b]="true" /></button>
              <app-pop #wm role="menu">
                @for (s of scopes(); track s[0]) {<button type="button" role="menuitem" [class.on]="(d.scope || 'all') === s[0]" (click)="change({ scope: s[0] === 'all' ? undefined : s[0] })">{{ s[1] }}</button>}
              </app-pop>
            }
            @if (board(); as b) {
              <span class="rp-w">{{ t('report.where', 'where') }}</span>
              <button type="button" class="chip rp-board" [attr.aria-label]="t('report.board_period_remove', 'Read it without the dashboard’s period')" [title]="t('report.board_period_remove', 'Read it without the dashboard’s period')" (click)="leaveBoard()"><app-i m="dashboard" [s]="12" />{{ reports.field(d, b.on)?.label ?? b.on }} <b>{{ lower(spanSaid(api, b.period)) }}</b><span class="meta">{{ t('report.from_board', 'as on the dashboard') }}</span><app-i m="remove" [s]="12" [b]="true" /></button>
            }
            @for (c of sentence(); track $index) {
              <span class="rp-w">{{ $first && !board() ? t('report.where', 'where') : t('report.and', 'and') }}</span>
              <ng-container *ngTemplateOutlet="filterChip; context: { $implicit: c, pop: filt, d }" />
            }
            @if (o && !own('*')?.query) {
              <button type="button" class="chipadd" #fa [attr.aria-label]="t('list.add_a_filter', 'Add a filter')" [title]="t('list.add_a_filter', 'Add a filter')" (click)="openFilter(filt, fa)"><app-i m="add" [s]="14" [b]="true" /></button>
            }
            <app-pop #filt look="pop" role="dialog" [label]="t('list.add_a_filter', 'Add a filter')">
              @if (filt.open() && o) {<app-filter-add [object]="o" [beside]="reports.beside(d)" [columns]="d.columns ?? []" [editing]="editedFilter()" (add)="filt.close(); filtered($event)" />}
            </app-pop>
          </div>
          }

          @switch (load().state) {
            @case ('failed') {
              @if (status() === 403) {
                <section class="card state" role="status"><app-i m="hidden" [s]="24" /><h2>{{ said() }}</h2><p>{{ t('report.ask_admin', 'An Admin can give your role access.') }}</p></section>
              } @else if (status() === 400 && gone() && d.kind) {
                <section class="card state" role="status"><app-i m="adjust" [s]="24" /><h2>{{ said() }}</h2><div class="state-a only-phone"><button type="button" class="btn primary" (click)="editing.set(true)">{{ t('dash.set', 'Set it up') }}</button></div></section>
              } @else if (status() === 400 && gone()) {
                <section class="card state" role="status"><app-i m="report" [s]="24" /><h2>{{ t('report.gone_field', 'A field is gone') }}</h2><p>{{ said() }}</p>
                  <div class="state-a"><button type="button" class="btn primary" (click)="strip(gone()!)"><app-i m="remove" [s]="18" />{{ t('report.strip', 'Remove it from the report') }}</button></div></section>
              } @else if (status() === 400) {
                <section class="card state" role="status">
                  <app-i [m]="slow() ? 'slow' : 'report'" [s]="24" /><h2>{{ slow() ? t('report.too_much', 'Too much to draw quickly') : t('report.cant_draw', 'This report can’t be drawn as it is') }}</h2><p>{{ slow() ? t('report.narrow', 'Add a filter, or a shorter stretch of days.') : said() }}</p>
                  @if (slow() && o) {<div class="state-a"><button type="button" class="btn primary" #fa2 (click)="filt2.toggle(fa2)"><app-i m="filters" [s]="18" />{{ t('list.add_a_filter', 'Add a filter') }}</button></div>
                    <app-pop #filt2 look="pop" role="dialog" [label]="t('list.add_a_filter', 'Add a filter')">@if (filt2.open()) {<app-filter-add [object]="o" [columns]="d.columns ?? []" (add)="filt2.close(); change({ filters: [...(d.filters ?? []), ...$event] })" />}</app-pop>}
                </section>
              } @else {
                <section class="card state" role="alert"><app-i m="failed" [s]="24" /><h2>{{ t('report.failed', 'The report didn’t load') }}</h2><p>{{ said() }}</p><div class="state-a"><button type="button" class="btn" (click)="run()"><app-i m="refresh" [s]="18" />{{ t('common.try_again', 'Try again') }}</button></div></section>
              }
            }
            @case ('loading') {
              <section class="card rp-chart" role="status" [attr.aria-label]="t('common.loading', 'Loading')"><div class="rp-ch"><span class="skel" [style.width.px]="110"></span><span class="grow"></span><span class="skel tall" [style.width.px]="120"></span></div>
                <div class="ch-bone">@for (w of [70, 100, 84, 46]; track $index) {<span class="skel bar" [style.width.%]="w"></span>}</div></section>
              <section class="card rp-table" role="status" [attr.aria-label]="t('common.loading', 'Loading')">@for (r of [0, 1, 2, 3]; track r) {<div class="skel-r"><span class="skel" [style.width.%]="18 + r * 6"></span><span class="grow"></span><span class="skel" [style.width.px]="70"></span></div>}</section>
            }
            @case ('ready') {
              @let a = answer()!;
              @if (a.hidden?.length) {
                <section class="card state" role="status"><app-hidden>{{ hiddenSaid(a) }}</app-hidden><p>{{ t('report.reads_hidden', 'This report reads {n, plural, one {it} other {them}}, so it has nothing to show you.', { n: a.hidden!.length }) }}</p></section>
              } @else {
                @if (kind() !== 'table') {
                  <section class="card rp-chart" [class.fresh]="fresh()" [attr.aria-label]="t('report.chart', 'Chart')">
                    <ng-container *ngTemplateOutlet="kindRow" />
                    <div class="rp-ch">
                      @if (a.values.length > 1 && !drawnWhole()) {
                        <div class="seg rp-figs" role="tablist" [attr.aria-label]="t('report.which_figure', 'Which figure')">@for (v of a.values; track $index) {<button type="button" role="tab" [class.on]="fig() === $index" [attr.aria-selected]="fig() === $index" (click)="fig.set($index)">{{ v.label }}</button>}</div>
                      } @else if (a.kind && a.chart !== 'burn' && a.says?.length) {<h2 [class.behind]="a.says![0].tone === 'late'">{{ a.says![0].text }}</h2>@for (s of a.says!.slice(1); track $index) {<span class="meta">{{ s.text }}</span>}} @else {<h2>{{ soFar(a.levels[0]?.by === 'reached' ? t('chart.reached', 'Reached') : (a.values[0]?.label ?? count())) }}</h2>}
                      @if (a.values[fig()]?.hours) {<span class="meta rp-hours" [title]="own(a.lists)?.hours?.() ?? ''">{{ t('report.hours', 'business hours') }}</span>}
                      @if (a.unseen?.length) {<app-hidden>{{ list(a.unseen!) }}</app-hidden>}
                      <span class="grow"></span>
                      @if (!a.kind && kind() !== 'number' && !unadded(a, fig())) {<b class="rp-total" [title]="t('report.all_of', 'All {objects}', { objects: a.noun[1] })">{{ total(a) }}</b>}
                    </div>
                    @if (severalOf(a); as many) {<p class="rp-several"><app-i m="info" [s]="14" />{{ t('report.counts_each', 'A record with several {field, lower} counts under each; the total counts it once.', { field: many }) }}</p>}
                    @if (!a.count && !(a.kind && a.rows.length)) {
                      <div class="state small"><span class="lg"><app-i m="report" [s]="24" /></span><p>{{ t('report.nothing', 'Nothing matches.') }}@if (d.filters?.length) { {{ t('report.fewer_filters', 'Take a filter away to see more.') }}}</p></div>
                    } @else {
                      <app-chart [answer]="a" [kind]="kind()" [figure]="fig()" [running]="!!d.running" (picked)="press($event)" />
                    }
                  </section>
                }
                <section class="card rp-table" [attr.aria-label]="t('report.figure_words', 'Figures')">
                  @if (kind() === 'table') {
                    <div class="rp-kpad"><ng-container *ngTemplateOutlet="kindRow" /></div>
                    <div class="rp-ch"><h2>{{ o?.plural_label ?? d.object }}</h2>@if (a.values.length > 1) {<div class="seg rp-figs" [class.only-phone]="!a.columns" role="tablist" [attr.aria-label]="t('report.which_figure', 'Which figure')">@for (v of a.values; track $index) {<button type="button" role="tab" [class.on]="fig() === $index" [attr.aria-selected]="fig() === $index" (click)="fig.set($index)">{{ v.label }}</button>}</div>}</div>
                  }
                  @if (a.levels.length) {
                    <div class="rp-scroll"><table class="rp-tbl">
                      <thead><tr>
                        <th scope="col">{{ a.levels[0].label }}</th>
                        @if (a.columns) {
                          @for (c of a.columns; track $index) {<th scope="col" class="num">{{ reports.group(c, a.across) }}</th>}
                          @if (!unadded(a, fig())) {<th scope="col" class="num">{{ t('chart.total', 'Total') }}</th>}
                        } @else {
                          @if (counted(a)) {<th scope="col" class="num cnt">{{ soFar(a.levels[0].by === 'reached' ? t('chart.reached', 'Reached') : count()) }}</th>}
                          @for (v of a.values; track $index) {<th scope="col" class="num" [class.hide-phone]="$index !== fig()">{{ soFar(v.label) }}</th>}
                        }
                      </tr></thead>
                      <tbody>
                        @for (r of a.rows; track $index) {
                          <ng-container *ngTemplateOutlet="row; context: { r, at: [{ value: r.value }], level: 0 }" />
                        }
                      </tbody>
                      @if (!a.kind) {<tfoot>
                        @if (!a.columns && a.apart?.length && unadded(a, fig())) {
                          @for (part of a.apart!; track part.tone) {<tr class="part">
                            <th scope="row">{{ ending(part.tone) }}</th>
                            @if (counted(a)) {<td class="num cnt">{{ num(part.count) }}</td>}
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
                      </tfoot>}
                    </table></div>
                  } @else {
                    <app-report-rows [def]="d" [of]="source()" [period]="board()?.period" [whose]="board()?.whose" [lists]="a.lists" [limit]="25" [fit]="true" />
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
            <button type="button" class="rp-fold" [attr.aria-expanded]="opened().has(key)" (click)="fold(key)"><app-i [m]="opened().has(key) ? 'folds' : 'go'" [s]="14" [b]="true" /><span [class.nil]="r.value == null">{{ reports.group(r, a.levels[level], true) }}</span></button>
          </th>
          @if (a.columns) {
            @for (c of r.cells ?? []; track $index) {<td class="num">@if (c) {<button type="button" class="rp-cell" (click)="drill.set({ at: cellAt(at, a.columns![$index].value), label: reports.group(r, a.levels[level], true) + ' · ' + reports.group(a.columns![$index], a.across, true), cell: c })">{{ cellText(c, a) }}</button>}</td>}
            @if (!unadded(a, fig())) {<td class="num"><b>{{ cellText(r, a) }}</b></td>}
          } @else {
            @if (counted(a)) {<td class="num cnt"><app-count [n]="num(level === 0 ? shownCount(r) : r.count)" /></td>}
            @for (v of a.values; track $index) {<td class="num" [class.hide-phone]="$index !== fig()"><b>{{ reports.figure(level === 0 ? shown(r, $index) : r.values[$index], v.kind, true) }}</b>@if (of(r, $index); as n) {<small class="rp-of">{{ n }}</small>}</td>}
          }
        </tr>
        @if (opened().has(key)) {
          @if (r.children?.length) {
            @for (c of r.children; track $index) {<ng-container *ngTemplateOutlet="row; context: { r: c, at: [at[0], { value: c.value }], level: 1 }" />}
          } @else {
            <tr class="recs"><td [attr.colspan]="span(a)"><app-report-rows [def]="def()!" [of]="source()" [period]="board()?.period" [whose]="board()?.whose" [lists]="a.lists" [at]="key" /></td></tr>
          }
        }
      </ng-template>

      <ui-dialog [heading]="drill()?.label ?? ''" [open]="!!drill()" (closed)="drill.set(undefined)">
        @if (drill(); as p) {
          <div class="dialog-body rp-drill">
            <p class="rp-dfig"><b>{{ noun(p.cell.count) }}</b>@for (v of answer()?.values ?? []; track $index) {@if (v.fn !== 'count' || v.field) {<span>{{ v.label }} <b>{{ reports.figure(p.cell.values[$index], v.kind, true) }}</b></span>}}</p>
            <app-report-rows [def]="def()!" [of]="source()" [period]="board()?.period" [whose]="board()?.whose" [lists]="answer()!.lists" [at]="keyOf(p.at)" [limit]="25" [fit]="true" />
          </div>
        }
      </ui-dialog>

      <ui-dialog [heading]="t('report.schedule', 'Send on a schedule')" [open]="!!sending()" (closed)="sending.set(undefined)">
        @if (sending(); as s) {
          <div class="dialog-form">
            <div class="dialog-body rp-send">
              <div class="seg" role="radiogroup" [attr.aria-label]="t('report.how_often', 'How often')">
                @for (e of every(); track e[0]) {<button type="button" role="radio" [class.on]="s.every === e[0]" [attr.aria-checked]="s.every === e[0]" (click)="send({ every: e[0] })">{{ e[1] }}</button>}
              </div>
              <div class="rp-when">
                @if (s.every === 'week') {<div class="field"><label for="rp-wd">{{ t('report.on', 'On') }}</label><select id="rp-wd" #wd (change)="send({ weekday: +wd.value })">@for (n of days; track n) {<option [value]="n" [selected]="s.weekday === n">{{ weekdayName(n, true) }}</option>}</select></div>}
                @if (s.every === 'month') {<div class="field"><span class="field-label">{{ t('report.on', 'On') }}</span><span class="rp-fixed">{{ t('report.the_first', 'the 1st') }}</span></div>}
                <div class="field"><label for="rp-hr">{{ t('report.send_at', 'At') }}</label><select id="rp-hr" #hr (change)="send({ hour: +hr.value })">@for (h of hours; track h) {<option [value]="h" [selected]="s.hour === h">{{ minuteOf(h * 60) }}</option>}</select></div>
              </div>
              <div class="field"><span class="field-label">{{ t('report.to', 'To') }}</span>
                <div class="rp-to">
                  @for (p of people(); track p.id) {
                    @if (may().includes(p.id)) {<button type="button" class="chip" role="checkbox" [class.on]="s.recipients.includes(p.id)" [attr.aria-checked]="s.recipients.includes(p.id)" (click)="toggleTo(p.id)"><app-face [name]="p.name" size="sm" />{{ p.id === api.me()?.id ? t('report.me', 'Me') : p.name }}</button>}
                  }
                </div>
                @if (may().length < 2 && !saved()?.shared?.length && !saved()?.template && saved()?.may_change) {<p class="rp-shareto meta">{{ t('report.share_to_send', 'Only you can open this report. Share it to send it to others.') }}<app-share kind="report" [id]="saved()!.id" [standing]="saved()!" (changed)="reshared($event)" /></p>}
              </div>
              <p class="rp-note"><app-i [m]="s.mail ? 'mail' : 'bell'" [s]="16" /><span>{{ s.mail ? t('report.lands_mail', 'In each person’s bell and their mail, with a link to the report.') : t('report.lands_bell', 'In each person’s bell, with a link to the report. No mail goes until a mailbox is connected.') }}</span></p>
              @if (wrong()) {<p class="field-error" role="alert">{{ wrong() }}</p>}
            </div>
            <footer class="dialog-foot">
              @if (s.next_at) {<button type="button" class="btn" (click)="stopSending()">{{ t('report.stop_sending', 'Stop sending') }}</button><span class="meta rp-next">{{ t('report.next', 'Next {when}', { when: when(s.next_at) }) }}</span>}
              <span class="grow"></span>
              <button type="button" class="btn primary" [disabled]="!s.recipients.length" (click)="keepSending()">{{ s.next_at ? t('common.save', 'Save') : t('report.start_sending', 'Start sending') }}</button>
            </footer>
          </div>
        }
      </ui-dialog>

      <ui-dialog [heading]="t('report.delete_ask', 'Delete this report?')" [open]="asking()" (closed)="asking.set(false)">
        <div class="dialog-form">
          <div class="dialog-body"><p>{{ t('report.delete_what', '“{name}” goes for everyone, with its place on any dashboard. It can’t be brought back.', { name: name() }) }}</p></div>
          <footer class="dialog-foot"><span class="grow"></span><button type="button" class="btn" (click)="asking.set(false)">{{ t('move.undo.keep', 'Keep it') }}</button><button type="button" class="btn primary" (click)="remove()">{{ t('common.delete', 'Delete') }}</button></footer>
        </div>
      </ui-dialog>

      @if (drag(); as g) {@if (g.moved) {<span class="chip rp-drag" [style.left.px]="g.x" [style.top.px]="g.y" aria-hidden="true"><b>{{ g.label }}</b></span>}}
    }
            <ng-template #filterChip let-c let-pop="pop" let-d="d">
              <span class="chip fchip"><button type="button" class="fchip-b" #cb aria-haspopup="dialog" [attr.aria-label]="t('report.change_filter', 'Change the filter {label} {value}', { label: c.label, value: c.value })" (click)="openFilter(pop, cb, c.at)">{{ c.label }} <b>{{ c.value }}</b></button><button type="button" class="fchip-x" [attr.aria-label]="t('report.remove_filter', 'Remove the filter {label} {value}', { label: c.label, value: c.value })" [title]="t('list.remove_word', 'Remove')" (click)="change({ filters: without(d.filters ?? [], c.at) })"><app-i m="remove" [s]="12" [b]="true" /></button></span>
            </ng-template>
    <ng-template #kindRow>
      <div class="rp-kinds" role="radiogroup" [attr.aria-label]="t('report.chart', 'Chart')">
        @for (k of offeredKinds(); track k[0]) {
          <button type="button" role="radio" [class.on]="kind() === k[0]" [attr.aria-checked]="kind() === k[0]" [attr.aria-label]="k[1]" [title]="auto() === k[0] ? t('report.auto_kind', '{kind}, as its shape chose', { kind: k[1] }) : k[1]" (pointerenter)="pointed.set(k[0])" (pointerleave)="pointed.set(undefined)" (focus)="pointed.set(k[0])" (blur)="pointed.set(undefined)" (click)="setKind(k[0])"><app-i [m]="k[2]" [s]="20" /><span class="hide-phone">{{ k[1] }}</span></button>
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
  protected readonly days = [0, 1, 2, 3, 4, 5, 6];
  protected readonly weekdayName = weekdayName;
  protected readonly minuteOf = minuteOf;
  protected readonly lower = lower;
  protected readonly list = list;
  protected readonly own = own;
  protected readonly count = count;
  protected readonly hiddenSaid = hiddenSaid;
  protected readonly when = when;
  protected readonly num = num;
  protected readonly hours = Array.from({ length: 24 }, (_, i) => i);
  protected every(): ['day' | 'week' | 'month', string][] { return [['day', t('report.every_day', 'Every day')], ['week', t('report.every_week', 'Every week')], ['month', t('report.every_month', 'Every month')]]; }
  protected readonly scopes = computed<[string, string][]>(() => [['all', allOf(this.api)], ['mine', t('report.me', 'Me')], ['my_teams', t('report.my_teams', 'My teams')]]);
  protected wells(): { key: Well; label: string; verb: string }[] {
    return [
      ...(this.def()?.kind ? [] : [{ key: 'rows' as Well, label: t('report.rows', 'Rows'), verb: t('report.rows_do', 'Group the rows by it') }, { key: 'across' as Well, label: t('report.across', 'Across'), verb: t('report.across_do', 'Put it across') },
      { key: 'values' as Well, label: t('report.values', 'Values'), verb: t('report.values_do', 'Add it up') }]), { key: 'columns', label: t('report.columns', 'Show'), verb: t('report.columns_do', 'Show it as a column') },
    ];
  }

  readonly id = input.required<string>();
  readonly o = input<string>();
  readonly p = input<string>();
  readonly w = input<string>();
  readonly d = input<string>();

  protected readonly saved = signal<Saved | undefined>(undefined);
  protected readonly def = signal<Definition | undefined>(undefined);
  protected readonly name = signal('');
  protected readonly typedName = signal('');
  protected readonly folder = signal('');
  protected readonly sharing = signal<Share[]>([]);
  protected readonly folders = signal<string[]>([]);
  protected readonly lost = signal('');
  protected readonly load = signal<Load>({ state: 'loading' });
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
  protected readonly may = signal<number[]>([]);
  protected readonly t = t;
  protected readonly spanSaid = spanSaid;
  protected readonly unadded = unadded;
  protected readonly parts = parts;
  protected readonly bold = bold;
  protected readonly computed = computed(() => this.reports.kinds().find(k => k.name === this.def()?.kind));
  protected readonly told = computed<Rec>(() => ({ ...this.def()?.inputs, during: this.def()?.during ?? this.computed()?.during }));
  protected readonly asks = computed(() => asked(this.api, this.computed()?.inputs ?? [], this.computed()?.during, false));
  protected tell({ during, ...inputs }: Rec) { this.change({ inputs, during }); }
  protected start(k: Kind) {
    this.editing.set(true);
    this.def.set({ object: k.object, kind: k.name, inputs: starts(k.inputs) });
  }
  protected readonly drawnWhole = computed(() => plotted.some(p => p === this.kind()));
  protected severalOf(a: Answer) { return [...a.levels, a.across].find(l => l?.several)?.label; }
  protected async reshared(s: Standing | undefined) {
    if (!s) return void this.router.navigate(['/reports']);
    this.saved.update(x => x && { ...x, ...s });
    if (this.sending()) this.may.set((await this.reports.schedule(this.saved()!.id)).may);
  }
  protected ending(tone: 'open' | 'won' | 'lost') { return { open: t('pipelines.open', 'Open'), won: t('pipelines.won', 'Won'), lost: t('pipelines.lost', 'Lost') }[tone]; }
  protected soFar(figure: string) { return this.def()?.running ? t('chart.running', '{figure} so far', { figure }) : figure; }
  protected readonly mine = signal<Dashboard[]>([]);
  protected readonly adding = signal<Well | undefined>(undefined);
  protected readonly find = signal('');
  protected readonly palette = signal('');
  protected readonly tapped = signal<Offered | undefined>(undefined);
  protected readonly drag = signal<{ name: string; label: string; x: number; y: number; sx: number; sy: number; moved: boolean; from?: Well; at?: number; over?: Well } | undefined>(undefined);
  private copying = false;
  private asked = 0;
  private readonly saver = viewChild<Pop>('saver');
  private readonly adder = viewChild<Pop>('adder');

  protected readonly object = computed(() => (this.def() ? this.api.object(this.def()!.object) : undefined));
  protected readonly offeredKinds = computed(() => {
    const a = this.answer(), down = a?.levels[0]?.kind === 'date' && a.levels[0].by !== 'age';
    return kinds()
      .filter(k => fits(k[0], a) && (k[0] !== 'funnel' || (this.def() && flows(this.def()!, this.api))) && (k[0] !== 'ring' || !a || ringable(a, this.fig())))
      .map(k => (k[0] === 'stacked' && !down ? ['stacked', k[1], 'chart-stacked'] : k) as [ChartKind, string, Meaning]);
  });
  protected readonly renaming = signal(-1);
  protected readonly gone = computed(() => (this.load().state === 'failed' ? (this.load() as { field?: string }).field : undefined));
  protected readonly orders = computed<[string, string][]>(() => {
    const d = this.def()!, a = this.answer(), group = this.reports.field(d, d.rows?.[0]?.field ?? '')?.label ?? t('report.group', 'Group'), fig = a?.values[0]?.label ?? count();
    return [['', t('report.in_order', '{what}, in order', { what: group })], ['-group', t('report.last_first', '{what}, last first', { what: group })], ['-value', t('report.largest_first', '{what}, largest first', { what: fig })], ['value', t('report.smallest_first', '{what}, smallest first', { what: fig })]];
  });
  protected readonly order = computed(() => this.orders().find(x => x[0] === (this.def()?.sort ?? ''))?.[1] ?? '');
  protected readonly objects = computed(() => [...(this.api.cat()?.objects ?? []).filter(o => o.kind === 'record' && o.views?.length), ...(this.api.object('activity') ? [this.api.object('activity')!] : [])]);
  protected readonly answer = computed(() => (this.load().state === 'ready' ? (this.load() as { value: Answer }).value : undefined));
  protected readonly said = computed(() => (this.load().state === 'failed' ? (this.load() as { said: string }).said : ''));
  protected readonly status = computed(() => (this.load().state === 'failed' ? (this.load() as { status: number }).status : 0));
  protected readonly blocked = computed(() => this.status() === 403 || !!this.answer()?.hidden?.length);
  protected readonly slow = computed(() => /^Too many matches|groups/.test(this.said()));
  protected readonly dirty = computed(() => !!this.def() && (!this.saved() || JSON.stringify(this.def()) !== JSON.stringify(this.saved()!.definition)));
  protected readonly auto = computed(() => (this.def() ? chosen({ ...this.def()!, chart: '' }, this.answer(), this.api) : 'bars'));
  protected readonly kind = computed<ChartKind>(() => this.def()?.chart || this.auto());
  protected readonly kindName = computed(() => kinds().find(k => k[0] === (this.pointed() ?? this.kind()))?.[1] ?? '');
  protected readonly pointed = signal<ChartKind | undefined>(undefined);
  protected readonly people = computed(() => [...this.api.people()].map(([id, name]) => ({ id, name })).sort((a, b) => (a.id === this.api.me()?.id ? -1 : b.id === this.api.me()?.id ? 1 : collate(a.name, b.name))));
  protected readonly whose = computed(() => this.scopes().find(s => s[0] === (this.def()?.scope || 'all'))![1]);
  protected readonly sentence = computed(() => {
    const d = this.def(), o = this.object(), b = this.board();
    return (d?.filters ?? []).map((f, at) => ({ f, at })).filter(({ f }) => f.field !== b?.on).map(({ f, at }) => {
      const of = this.reports.field(d!, f.field);
      const [label, value] = o ? words(this.api, of && of.object !== o.name ? (this.api.object(of.object) ?? o) : o, { ...f, field: of?.field.name ?? f.field }) : [f.field, String(f.value ?? '')];
      const said = f.value === 'now' ? (f.op.startsWith('<') ? t('report.before_now', 'before now') : t('report.after_now', 'after now')) : /^[a-z]+(_[a-z0-9]+)+$/.test(value) ? value.replace(/_/g, ' ') : value;
      return { label: of && of.object !== o?.name ? of.label : label, value: said, at };
    });
  });
  protected readonly withLabel = computed(() => (this.def()?.with === 'history' ? lower(stages()) : (this.reports.beside(this.def()!)?.label ?? this.def()?.with ?? '')));
  protected readonly related = computed(() => {
    const o = this.object();
    if (!o) return [];
    const up = o.fields.filter(f => f.type === 'lookup' && f.lookup && this.api.object(f.lookup) && this.api.object(f.lookup)!.kind !== 'kit').map(f => ({ with: f.name, label: f.label, object: f.lookup }));
    const down = (o.related ?? []).filter(r => this.api.object(r.object)).map(r => ({ with: `${r.object}.${r.field}`, label: this.api.object(r.object)!.plural_label, object: r.object as string | undefined }));
    return [...up, ...down, ...(o.fields.some(f => f.type === 'stage') ? [{ with: 'history', label: stages(), object: undefined }] : [])];
  });
  private readonly all = computed<Offered[]>(() => {
    const d = this.def(), o = this.object();
    if (!d || !o) return [];
    const ok = (f: Field) => !f.name.startsWith('has_manual_') && !['rich_text'].includes(this.api.kind(f));
    const system = ['created_at', 'created_by', 'updated_at', 'updated_by', 'last_activity_at', 'last_activity_date', 'owner_team_id', 'last_viewed_at'];
    const own = [...o.fields.filter(f => ok(f) && !system.includes(f.name)), ...o.fields.filter(f => ok(f) && system.includes(f.name))].map(f => ({ name: f.name, field: f, label: f.label }));
    const b = this.reports.beside(d);
    const beside = b ? b.object.fields.filter(ok).map(f => ({ name: b.prefix + f.name, field: f, label: t('report.beside_field', '{object}: {field}', { object: b.object.label, field: f.label }) })) : [];
    const stay = d.with === 'history' ? ['history.stage', 'history.days', 'history.entered_at'].map(n => ({ name: n, field: this.reports.field(d, n)!.field, label: this.reports.field(d, n)!.label })) : [];
    return [...stay, ...own, ...beside];
  });
  constructor() {
    if (!this.api.browser) return;
    effect(() => {
      const id = this.id(), ready = !!this.api.cat();
      if (ready) untracked(() => this.open(id));
    });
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
      this.sharing.set([]);
      if (this.d()) this.def.set(JSON.parse(this.d()!));
      else if (this.o() && this.api.object(this.o()!)) this.begin(this.o()!);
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
    this.sharing.set(s.shared);
    this.whole.set(false);
    this.opened.set(new Set());
    this.def.set(structuredClone(s.definition));
  }

  protected begin(object: string) {
    const o = this.api.object(object)!;
    this.editing.set(true);
    this.def.set({ object, columns: (o.views?.[0]?.columns ?? o.fields.map(f => f.name)).filter(c => !c.includes('.')).slice(0, 6), rows: [], values: [], filters: [] });
  }

  protected shown(r: Bucket, i: number) {
    const a = this.answer()!;
    if (!this.def()?.running) return r.values[i];
    const at = a.rows.indexOf(r);
    return at < 0 ? r.values[i] : a.rows.slice(0, at + 1).reduce((s, x) => s + (Number(x.values[i]) || 0), 0);
  }
  protected shownCount(r: Bucket) {
    const a = this.answer()!;
    return this.def()?.running ? a.rows.slice(0, a.rows.indexOf(r) + 1).reduce((s, x) => s + x.count, 0) : r.count;
  }
  protected example(well: Well) {
    const o = this.object(), pick = (ok: (f: Field) => boolean) => o?.fields.find(ok)?.label, owner = t('list.owner', 'Owner');
    return { rows: pick(f => f.type === 'stage') ?? pick(f => f.type === 'picklist') ?? owner, across: owner, columns: pick(f => !!f.is_name) ?? t('common.name', 'Name'), values: count() }[well];
  }
  protected filterExample() {
    const o = this.object(), stage = o?.fields.find(f => f.type === 'stage'), field = stage ?? o?.fields.find(f => f.type === 'picklist' && f.values?.length);
    const value = stage ? this.api.pipeline(o!.name)?.stages.find(s => s.category !== 'open')?.name : field?.values![0].label;
    return field && value ? t('report.eg_is', 'e.g. {field} is {value}', { field: field.label, value }) : t('report.eg', 'e.g. {example}', { example: t('list.owner', 'Owner') });
  }
  protected rename(i: number, label: string) {
    if (this.renaming() !== i) return;
    this.renaming.set(-1);
    const d = this.def()!;
    this.change({ values: d.values!.map((x, at) => (at === i ? { ...x, label: label.trim() || undefined } : x)) });
  }
  protected strip(name: string) {
    const d = this.def()!, keep = (n?: string) => n !== name;
    this.change({ rows: (d.rows ?? []).filter(b => keep(b.field)), across: d.across && keep(d.across.field) ? d.across : undefined, values: (d.values ?? []).filter(v => keep(v.field) && keep(v.since)),
      columns: (d.columns ?? []).filter(keep), filters: (d.filters ?? []).filter(f => keep(f.field)), date: keep(d.date) ? d.date : undefined });
  }
  protected noun(n: number) { const a = this.answer(); return counted(n, a?.noun); }
  protected total(a: Answer) { return this.reports.headline(a, this.fig()); }
  protected of(c: Cell, i: number) { const n = c.of?.[i]; return n == null || this.def()?.running ? '' : t('report.avg_of', 'average of {n, number}', { n }); }
  protected cellText(c: Cell, a: Answer) { return a.values.length ? this.reports.figure(c.values[this.fig()], a.values[this.fig()].kind, true) : num(c.count); }
  protected span(a: Answer) { return 2 + (a.columns ? a.columns.length : a.values.length); }
  protected counted(a: Answer) { return !a.values.some(v => v.fn === 'count' && !v.field); }
  protected without<T>(list: T[], i: number) { return list.filter((_, at) => at !== i); }
  protected keyOf(at: At[]) { return JSON.stringify(at); }
  protected cellAt(at: At[], column: any): At[] { return [at[0], at[1] ?? null, { value: column }]; }
  protected readonly source = computed(() => (this.dirty() || !this.saved() ? this.def()! : this.saved()!.id));
  protected readonly board = computed(() => {
    const d = this.def(), p = this.p();
    if (!d || !p || !this.saved() || this.dirty() || d.date === '-') return undefined;
    const on = d.date || d.filters?.find(f => ['date', 'datetime'].includes(this.api.field(d.object, f.field)?.type ?? ''))?.field || 'created_at';
    return { period: p, whose: this.w() || undefined, on };
  });
  protected glyph(f: Field): Meaning {
    const k = this.api.kind(f);
    return k === 'date' || k === 'datetime' ? 'date' : k === 'lookup' ? 'lookup' : k === 'picklist' || k === 'multi_picklist' ? 'picklist' : k === 'checkbox' ? 'checkbox' : k === 'stage' ? (app.objects[this.def()!.object]?.glyph ?? 'chart-funnel') : ['currency', 'number', 'percent'].includes(k) ? 'chart-number' : 'note';
  }
  protected readonly queried = computed(() => ({ query: this.def()!.query ?? '', said: (query: string) => this.change({ query: query || undefined }) }));
  protected press(p: Picked) {
    const answer = this.answer()!, opens = own(answer.lists)?.opens;
    if (opens) opens(this.router, this.reports, { of: this.source(), def: this.def()!, answer, at: p.at, count: p.cell.count, ...this.boardAsk() }).then(said => said && this.toasts.show(said));
    else this.drill.set(p);
  }
  protected exportLink(figures: boolean) { return this.reports.exportLink(this.source(), figures, this.boardAsk()); }
  protected boardAsk() { const b = this.board(); return b ? { period: b.period, whose: b.whose } : {}; }
  protected leaveBoard() { this.router.navigate([], { queryParams: { p: null, w: null }, queryParamsHandling: 'merge', replaceUrl: true }); }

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
  protected chips(well: Well) {
    const d = this.def()!, of = (n: string) => this.reports.field(d, n), kind = (n: string) => (of(n) ? this.api.kind(of(n)!.field) : '');
    const said = (n: string) => n.charAt(0).toUpperCase() + n.slice(1).replace(/_/g, ' ');
    const cut = (b: By, set: (by: string) => void) => {
      const day = ['date', 'datetime'].includes(kind(b.field));
      return { name: b.field, label: of(b.field)?.label ?? said(b.field), how: day ? t('report.by', 'by {cut, lower}', { cut: cuts().find(c => c[0] === (b.by || 'month'))?.[1] ?? '' }) : '', value: b.by || 'month', menu: day ? cuts() : [], hidden: !of(b.field), set };
    };
    switch (well) {
      case 'rows': return (d.rows ?? []).map((b, i) => cut(b, by => this.change({ rows: d.rows!.map((x, at) => (at === i ? { ...x, by } : x)) })));
      case 'across': return d.across ? [cut(d.across, by => this.change({ across: { ...d.across!, by } }))] : [];
      case 'values': return (d.values ?? []).map((m, i) => {
        const k = kind(m.field ?? ''), menu = m.since || !m.field ? [] : k === 'checkbox' ? [] : ['date', 'datetime'].includes(k) ? fns().filter(f => ['min', 'max'].includes(f[0])) : fns().filter(f => f[0] !== 'share');
        const field = m.field ? (of(m.field)?.label ?? said(m.field)) : count(), fn = lower(fns().find(f => f[0] === m.fn)?.[1] ?? m.fn);
        return { name: m.field ?? '', label: m.label || field, how: !m.field ? '' : m.label ? t('report.figure_of', '{fn} of {field}', { fn, field }) : fn, value: m.fn, hidden: !!m.field && (!of(m.field) || m.field === this.gone()), menu: [...menu, ['rename', t('common.rename', 'Rename')] as [string, string]],
          set: (fn: string) => (fn === 'rename' ? this.renaming.set(i) : this.change({ values: d.values!.map((x, at) => (at === i ? { ...x, fn } : x)) })) };
      });
      default: return (d.columns ?? []).map(n => ({ name: n, label: of(n)?.label ?? said(n), how: '', value: '', menu: [] as [string, string][], hidden: !of(n) || n === this.gone(), set: (_: string) => {} }));
    }
  }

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

  protected save(opener: HTMLElement) {
    const s = this.saved();
    if (s?.may_change && !this.copying) return void this.keep();
    this.saveAs(opener);
  }
  protected saveAs(opener: HTMLElement) {
    this.copying = true;
    this.wrong.set('');
    this.typedName.set(this.saved() ? t('report.mine', '{name} (mine)', { name: this.name() }) : this.name());
    if (this.saved() && !this.saved()!.may_change) { this.folder.set(''); this.sharing.set([]); }
    this.popOpen.set(true);
    setTimeout(() => this.saver()?.show(opener));
  }
  protected async keep() {
    const s = this.saved(), fresh = this.copying || !s;
    try {
      const kept = await this.reports.save({ id: fresh ? undefined : s!.id, name: fresh ? this.typedName().trim() : this.name(), folder: this.folder(), definition: this.def()!, ...(fresh ? { shared: this.sharing() } : {}) });
      this.copying = false;
      this.saver()?.close();
      this.saved.set(kept);
      this.name.set(kept.name);
      this.def.set(structuredClone(kept.definition));
      this.toasts.show(t('report.saved', 'Saved “{name}”', { name: kept.name }));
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
  protected readonly naming = signal(false);
  protected readonly added = signal<{ id: number; name: string; made: boolean } | undefined>(undefined);
  protected async addTo(b: Dashboard | undefined, named = '') {
    if (!b && !named.trim()) return;
    try {
      const board = b ?? (await this.reports.saveDashboard({ name: named.trim(), folder: this.saved()!.folder, tiles: [], shared: this.saved()!.template ? [{ with: 'everyone' }] : this.saved()!.shared }));
      await this.reports.addTile(board.id, { report_id: this.saved()!.id });
      this.naming.set(false);
      this.added.set({ id: board.id, name: board.name ?? named.trim(), made: !b });
    } catch (e) {
      this.toasts.show(refusal(e).lines.map(l => l.text).join(' '));
    }
  }
  protected takeFirst(pop: Pop) {
    const f = this.offered(this.adding())[0];
    if (!f) return;
    this.put(this.adding()!, f.name);
    pop.close();
  }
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
  protected send(patch: Partial<Sending>) { this.sending.update(s => ({ ...s!, ...patch })); }
  protected toggleTo(id: number) { this.sending.update(s => ({ ...s!, recipients: s!.recipients.includes(id) ? s!.recipients.filter(x => x !== id) : [...s!.recipients, id] })); }
  protected async keepSending() {
    const s = this.sending()!;
    try {
      const got = await this.reports.setSchedule(this.saved()!.id, { every: s.every, hour: s.hour, weekday: s.weekday, recipients: s.recipients });
      this.sending.set(undefined);
      this.toasts.show(t('report.sending_set', '{every, select, day {Every day} week {Every {weekday}} other {On the 1st of each month}} at {time}, in each person’s bell{mail, select, yes { and their mail} other {. No mail goes until a mailbox is connected}}.',
        { every: s.every, weekday: weekdayName(s.weekday, true), time: minuteOf(s.hour * 60), mail: (got?.schedule?.mail ?? s.mail) ? 'yes' : 'no' }));
    } catch (e) {
      this.wrong.set(refusal(e).lines.map(l => l.text).join(' '));
    }
  }
  protected async stopSending() {
    await this.reports.setSchedule(this.saved()!.id, {});
    this.sending.set(undefined);
    this.toasts.show(t('report.unsent', 'It won’t be sent any more'));
  }
}
