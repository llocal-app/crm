import { NgComponentOutlet, NgTemplateOutlet } from '@angular/common';
import { Component, DestroyRef, ElementRef, OutputEmitterRef, afterNextRender, computed, effect, inject, input, model, output, signal, untracked, ViewEncapsulation } from '@angular/core';
import { Router, RouterLink } from '@angular/router';
import { Api, Field, Obj, Rec, Totals, refusal } from '../api';
import { valueDashes } from '../marks/path';
import { ListApi } from './api';
import { Toasts } from '../../ui';
import { called, daysTo, span, stalled } from '../format';
import { t } from '../i18n';
import { app } from '../manifest';
import { InputOf } from '../form/input';
import { Rating, scale } from '../form/scale';
import { Column } from './kind';
import { whenGone } from './hand';
import { Bunch, Line } from './lines';
import { Make } from './make';
import { Count, Glyph, StageMark, Status, TaskMark } from '../marks/marks';
import { Pop } from '../marks/pop';
import { ValueOf, deadline, drawn } from './value';

export function summary(api: Api, o: Obj) {
  const columns = (o.views?.find(v => v.scope === 'all')?.columns ?? []).flatMap(n => o.fields.filter(f => f.name === n));
  const name = o.fields.find(f => f.is_name);
  const stage = o.fields.find(f => f.type === 'stage');
  const amount = columns.find(f => api.kind(f) === 'currency');
  const date = columns.find(f => ['date', 'datetime'].includes(api.kind(f)));
  const subs = columns.filter(f => f.type === 'lookup' && f.lookup !== 'user' && f.lookup !== 'team');
  const sub = subs[0];
  const next = o.fields.find(f => f.name === 'next_step');
  const owner = o.fields.find(f => f.name === 'owner_id');
  const quiet = o.fields.find(f => f.name === 'last_activity_at');
  const rest = columns.filter(f => ![name, stage, amount, date, sub, owner].includes(f));
  const asked = [name, stage, amount, date, sub, next, owner, quiet, ...rest, o.fields.find(f => f.name === 'is_closed'), o.fields.find(f => f.name === 'has_manual_' + amount?.name)].flatMap(f => (f ? [f.name] : []));
  const masked = !amount && stage && o.hidden.length ? o.hidden : [];
  return { name, stage, amount, date, sub, subs, next, owner, quiet, rest, asked, masked };
}

const next = (tr: HTMLTableRowElement, way: 'nextElementSibling' | 'previousElementSibling') => { let at = tr[way] as HTMLTableRowElement | null; while (at && !at.dataset['row']) at = at[way] as HTMLTableRowElement | null; return at; };
const right = (kind: string) => kind === 'currency' || kind === 'number' || kind === 'percent';

@Component({
  selector: 'app-table',
  styleUrl: './table.css',
  encapsulation: ViewEncapsulation.None,
  styles: `
.dt .amb{display:inline-block;block-size:10px;margin-inline-end:10px;border-radius:3px;vertical-align:-1px;background:color-mix(in oklch,var(--accent-mark) 48%,var(--surface))}
.dt .amb.stale{background:var(--chart-warn)}
.wt{display:inline-flex;align-items:center;gap:4px;margin-inline-start:10px;color:var(--accent-ink);font-size:var(--m);font-weight:var(--weight-medium);white-space:nowrap}
.plist .wt{margin:0}
.dt .wt{vertical-align:-1px}
.dt th .amb-key{display:flex;justify-content:flex-end;margin:0 0 2px;white-space:nowrap}
.amb-key{display:inline-flex;align-items:center;margin-inline-end:12px;color:var(--warn);font-size:var(--m);font-weight:var(--weight-strong)}
.amb-key .amb{display:inline-block;inline-size:14px;block-size:10px;margin-inline-end:6px;border-radius:3px;background:var(--chart-warn)}
.plist .stn{flex:none;margin-inline-start:-2px;color:var(--ink-soft)}
.plist .stn+.nx:not(:empty)::before{content:"·";margin-inline-end:8px;color:var(--ink-mute)}
.dt .amb.rest{background:var(--rule-strong)}
.sheet.wide .dt :is(th,td):is(:first-child,.c-check+*){position:sticky;inset-inline-start:0;z-index:1}
.sheet.wide .dt :is(th,td).c-check+*{inset-inline-start:38px}
:where(.sheet.wide .dt) :where(th,td):where(:first-child,.c-check+*){background:var(--surface)}
.sheet.wide{scroll-snap-type:x mandatory;scroll-padding-inline-start:var(--stuck,0px)}
.sheet.wide>.dt :is(th,td):last-child{padding-inline-end:calc(var(--pad) + var(--end,0px))}
.sheet.along .dt :is(th,td):is(.c-check+*,:first-child:not(.c-check)){box-shadow:inset -1px 0 0 var(--rule-strong),10px 0 10px -8px color-mix(in oklch,var(--ink) 30%,transparent)}
[dir=rtl] .sheet.along .dt :is(th,td):is(.c-check+*,:first-child:not(.c-check)){box-shadow:inset 1px 0 0 var(--rule-strong),-10px 0 10px -8px color-mix(in oklch,var(--ink) 30%,transparent)}
.sheet.wide .dt thead th:not(:first-child,.c-check+*){scroll-snap-align:start}
.sheet.wide .dt th.c-add{position:sticky;inset-inline-end:0;z-index:1;background:var(--surface);box-shadow:inset 1px 0 0 var(--rule)}
.sheet.wide.rest:not(:has(.arr)){-webkit-mask:linear-gradient(90deg,#000 calc(100% - 48px),#0000);mask:linear-gradient(90deg,#000 calc(100% - 48px),#0000)}
[dir=rtl] .sheet.wide.rest:not(:has(.arr)){-webkit-mask:linear-gradient(270deg,#000 calc(100% - 48px),#0000);mask:linear-gradient(270deg,#000 calc(100% - 48px),#0000)}`,
  imports: [Count, Glyph, InputOf, Make, NgComponentOutlet, NgTemplateOutlet, Pop, Rating, RouterLink, StageMark, Status, TaskMark, ValueOf],
  template: `
    <ng-template #head let-b><button type="button" class="grp-b" [attr.aria-expanded]="b.open" (click)="asks(fold, b)"><app-i [m]="b.open ? 'opens' : 'go'" [s]="14" [b]="true" />@if (b.value != null) {<app-value [object]="o.name" [field]="by()!" [rec]="valued(b)" [plain]="true" [long]="true" />} @else {<span class="meta">{{ t('list.no_value', 'No {field, lower}', { field: by()!.label }) }}</span>}</button><app-count [n]="b.count" /></ng-template>
    @let o = object();
    <div class="sheet hide-phone" [class.wide]="wide()" [class.rest]="rest()" [class.along]="along()" (scroll)="fits($any($event.target))">
      <table class="dt" [class.arr]="arranging()" [attr.aria-label]="o.plural_label">
        <thead>
          <tr>
            @if (picks()) {<th class="c-check"><input type="checkbox" [class.mixed]="some() && !every()" [checked]="every()" [attr.aria-label]="t('table.select_all', 'Select all {n, number}', { n: rows().length })" (change)="all()" /></th>}
            @for (f of columns(); track f.name) {
              @if ($index === 1 && own(); as c) {<th class="r c-open">{{ c.word }}</th>}
              <th [class.r]="isRight(f)" [class.nests]="f.is_name && nested()" [class.sorted]="sorted(f)" [class.lift]="dragging() === f.name" (pointerdown)="lift($event, f)" [attr.data-f]="f.name" [attr.aria-sort]="sorted(f) === 'up' ? 'ascending' : sorted(f) === 'down' ? 'descending' : null">
                @if (f === sum().amount && stalls()) {<span class="amb-key"><i class="amb stale" aria-hidden="true"></i>{{ t('table.stalled_over', 'stalled {span}+', { span: stallSpan() }) }}</span>}<button type="button" class="th-b" (click)="!arranging() && asks(sortBy, f.name)" (keydown)="arranging() ? nudge($event, f) : undefined">{{ f.label }}@if (sorted(f); as way) {<app-i [m]="way === 'up' ? 'sorted-up' : 'sorted-down'" [s]="12" [b]="true" />}</button>
                @if (arranging() && !f.is_name) {<button type="button" class="th-x" [attr.aria-label]="t('table.hide', 'Hide {field, lower}', { field: f.label })" [title]="t('table.hide', 'Hide {field, lower}', { field: f.label })" (click)="column.emit(f)"><app-i m="remove" [s]="12" [b]="true" /></button>}
              </th>
            }
            @if (arranging()) {
              <th class="c-add">
                @if (more().length) {
                  <button type="button" class="chipadd" #ab aria-haspopup="menu" [attr.aria-label]="t('table.add_column', 'Add a column')" [title]="t('table.add_column', 'Add a column')" (click)="adder.toggle(ab)"><app-i m="add" [s]="14" [b]="true" /></button>
                  <app-pop #adder role="menu" align="right">@for (f of more(); track f.name) {<button type="button" role="menuitem" (click)="column.emit(f)">{{ f.label }}</button>}</app-pop>
                }
              </th>
            }
          </tr>
        </thead>
        <tbody (keydown)="walk($event)">
          @for (x of standing(); track x.key) {
            @if (x.bunch; as b) {
              <tr class="grp"><td [attr.colspan]="wideAs()"><span class="grp-l">
                <ng-container *ngTemplateOutlet="head; context: { $implicit: b }" />@if (sum().amount; as f) {@if (b.sums?.[f.name] != null) {<span class="meta">{{ api.money(b.sums![f.name]!) }}</span>}}
                @if (makes()) {<app-make [object]="o.name" [preset]="preset(b)" [small]="true" (made)="asks(made, $event)" />}
              </span></td></tr>
            } @else if (x.more; as b) {
              <tr class="grp-m"><td [attr.colspan]="wideAs()"><button type="button" class="ch-more" (click)="asks(further, b)">{{ t('chart.more', '{n, number} more', { n: b.count - b.ids.length }) }}<app-i m="opens" [s]="14" [b]="true" /></button></td></tr>
            } @else if (x.under; as over) {
              @if (makes()) {<tr class="grp-m"><td [attr.colspan]="wideAs()" [style.--deep]="x.depth"><app-make class="mk-under" [object]="o.name" [preset]="beneath(over)" (made)="asks(made, $event)" /></td></tr>}
            } @else {
            @let r = x.row!;
            <tr [class.sel]="selected().has(r['id'])" [class.live]="live().has(r['id'])" [class.at]="at() === r['id']" [attr.data-row]="r['id']">
              @if (picks()) {<td class="c-check" (mousedown)="$event.shiftKey ? $event.preventDefault() : undefined"><input type="checkbox" [checked]="selected().has(r['id'])" [attr.aria-label]="t('table.select', 'Select {name}', { name: r[nameOf()] })" (click)="tick(r['id'], $event.shiftKey)" /></td>}
              @for (f of columns(); track f.name) {
                @if ($index === 1 && own(); as c) {<td class="r c-open">@if (c.of.get(r['id']); as value) {<ng-container *ngComponentOutlet="c.cell; inputs: { value }" />}</td>}
                <td [class.r]="isRight(f)" [class.c-name]="f.is_name" [class.soft]="soft(f)" tabindex="-1" [attr.data-f]="f.name" [attr.data-id]="r['id']" (dblclick)="!f.is_name && canEdit(f, r) && edit(r, f)">
                  @if (editing()?.id === r['id'] && editing()?.field === f.name) {
                    <span class="cell-edit" (keydown.escape)="$event.stopPropagation(); cancel()" (focusout)="left($event)">
                      <app-input [object]="o.name" [field]="f" [rec]="draft()" (changed)="typed($event)" (done)="save()" />
                    </span>
                  } @else {
                    @if (f.is_name && nested()) {<span class="deep" [style.--deep]="x.depth ?? 0">@if (x.kids) {<button type="button" [attr.aria-expanded]="opened().has(r['id'])" [attr.aria-label]="t('list.children_of', '{n, plural, one {# under {name}} other {# under {name}}}', { n: x.kids, name: r[nameOf()] })" [title]="t('list.children', '{n, number} under it', { n: x.kids })" (click)="asks(unfold, r['id'])"><app-i [m]="opened().has(r['id']) ? 'opens' : 'go'" [s]="14" [b]="true" /></button>}</span>}
                    @if (f === sum().amount && r[f.name] > 0) {<i class="amb" [class.stale]="isStale(r)" [class.rest]="api.closed(o.name, r)" [style.inline-size.px]="4 + (r[f.name] / widest()) * 56" aria-hidden="true"></i>}
                    @if (scale(f) === 'rating' && canEdit(f, r)) {<app-rating [may]="true" [value]="r[f.name]" [label]="f.label" (changed)="put(r, f, $event)" />} @else {<app-value [object]="o.name" [field]="f" [rec]="r" />}@if (f.is_name && r['waiting_since']) {<span class="wt" [title]="t('table.wrote_why', 'They wrote last on a mail thread here, and wait on an answer')"><app-i m="mail" [s]="14" />{{ t('table.waits', 'Waits {span}', { span: waited(r['waiting_since']) }) }}</span>}
                    @if ((f === sum().date || !sum().date && f.is_name) && sum().quiet && isStale(r)) {<span class="qt"><app-value [object]="o.name" [field]="sum().quiet!" [rec]="r" [long]="true" /></span>}
                    @if (canEdit(f, r) && scale(f) !== 'rating') {
                      <button type="button" class="pen" tabindex="-1" [attr.aria-label]="t('table.edit', 'Edit {field, lower}', { field: f.label })" (click)="edit(r, f)"><app-i m="edit" [s]="12" [b]="true" /></button>
                    }
                  }
                </td>
              }
              @if (arranging()) {<td></td>}
            </tr>
            }
          }
        </tbody>
        @if (totals()?.uncounted) {
          <tfoot><tr><td class="first" [attr.colspan]="columns().length + (picks() ? 1 : 0) + (own() ? 1 : 0) + (arranging() ? 1 : 0)">{{ firstSaid() }}</td></tr></tfoot>
        } @else if (totals(); as tt) {
          <tfoot>
            <tr>
              @if (picks()) {<td class="c-check"></td>}
              @for (f of columns(); track f.name; let i = $index) {
                @if (i === 1 && own()) {<td></td>}
                <td [class.r]="isRight(f)">@if (i === 0) {{{ t('table.count', '{n, plural, one {# {one, lower}} other {# {many, lower}}}', { n: tt.count, one: o.label, many: o.plural_label }) }}} @else if (tt.sums?.[f.name] != null) {{{ api.money(tt.sums![f.name]!) }}@if (tt.open) {<span class="meta">{{ ' ' + t('table.open_sum', 'open') }}</span>}}</td>
              }
              @if (arranging()) {<td></td>}
            </tr>
          </tfoot>
        }
      </table>
      @if (makes() && !by() && !going()) {<app-make [object]="o.name" (made)="asks(made, $event)" />}
    </div>
    <ul class="plist only-phone" [attr.aria-label]="o.plural_label">
      @for (x of standing(); track x.key) {
        @if (x.bunch; as b) {<li class="grp"><ng-container *ngTemplateOutlet="head; context: { $implicit: b }" /></li>}
        @else if (x.more; as b) {<li class="grp-m"><button type="button" class="ch-more" (click)="asks(further, b)">{{ t('chart.more', '{n, number} more', { n: b.count - b.ids.length }) }}<app-i m="opens" [s]="14" [b]="true" /></button></li>}
        @else if (x.row; as r) {
        <li [style.--deep]="x.depth || null" [class.sel]="selected().has(r['id'])" [class.live]="live().has(r['id'])" [attr.data-row]="r['id']">
          @if (picks()) {<input type="checkbox" [checked]="selected().has(r['id'])" [attr.aria-label]="t('table.select', 'Select {name}', { name: r[nameOf()] })" (click)="tick(r['id'], $event.shiftKey)" />}
          <a [routerLink]="['/o', o.name, r['id']]">
            <b>@if (ticks()) {<app-task [done]="api.closed(o.name, r)" />}@if (numbered() && r['subject']) {{{ r['subject'] }} <span class="meta">{{ called(r[nameOf()]) }}</span>} @else {{{ called(r[nameOf()]) }}}</b>
            @if (sum().amount; as f) {<span class="amt">@if (r[f.name] != null) {{{ api.money(r[f.name]) }}}</span>}
            <span class="l2">
              @if (sum().stage; as f) {@if (r[f.name] == null) {} @else if (!api.isPath(api.pipeline(o.name))) {<app-status [tone]="api.tone(r[f.name])">{{ api.stage(r[f.name])?.name }}</app-status>} @else {<app-stage [n]="api.dashes(r[f.name])" [label]="api.stage(r[f.name])?.name ?? ''" />@if (!lineOf(r).length) {<span class="stn">{{ api.stage(r[f.name])?.name }}</span>}}} @else if (r[path() ?? '']; as v) {<app-stage [n]="valueDashes(api, o.name, v)" [label]="v" />@if (!lineOf(r).length) {<span class="stn">{{ v }}</span>}}
              <span class="nx">
                @for (f of lineOf(r); track f.name) {
                  <span class="nxp"><app-value [object]="o.name" [field]="f" [rec]="r" [bare]="true" [plain]="true" /></span>
                }
              </span>
            </span>
            <span class="r2">
              @if (r['waiting_since']) {
                <span class="wt"><app-i m="mail" [s]="14" />{{ t('table.waits', 'Waits {span}', { span: waited(r['waiting_since']) }) }}</span>
              } @else if (sum().quiet && isStale(r) && !isLate(r)) {
                <app-value [object]="o.name" [field]="sum().quiet!" [rec]="r" [long]="true" />
              } @else if (sum().date; as f) {
                <span class="meta"><app-value [object]="o.name" [field]="f" [rec]="r" /></span>
              }
            </span>
          </a>
          @if (x.kids) {<button type="button" class="deep-b" [attr.aria-expanded]="opened().has(r['id'])" [attr.aria-label]="t('list.children_of', '{n, plural, one {# under {name}} other {# under {name}}}', { n: x.kids, name: r[nameOf()] })" (click)="asks(unfold, r['id'])">{{ x.kids }}<app-i [m]="opened().has(r['id']) ? 'opens' : 'go'" [s]="14" [b]="true" /></button>}
        </li>
        }
      }
    </ul>
    @if (totals()?.uncounted) {<p class="meta plist-f only-phone">{{ firstSaid() }}</p>}
  `,
})
export class Table {
  protected firstSaid() {
    const f = this.sum().amount, o = this.object();
    const open = f ? this.rows().filter(r => !this.api.closed(o.name, r)).reduce((n, r) => n + (r[f.name] ?? 0), 0) : 0;
    return t('table.first_open', '{sum, select, none {The first {n, number}} other {The first {n, number} · {sum} open}} · Add a filter to see the rest', { n: this.rows().length, sum: f && !o.hidden.includes(f.name) ? this.api.money(open) : 'none' });
  }
  readonly object = input.required<Obj>();
  readonly columns = input.required<Field[]>();
  readonly rows = input.required<Rec[]>();
  readonly sort = input<string[]>([]);
  readonly totals = input<Totals>();
  readonly own = input<Column>();
  readonly live = input(new Set<number>());
  readonly at = input<number>();
  readonly selected = model(new Set<number>());
  readonly picks = input(true);
  readonly arranging = input(false);
  readonly more = input<Field[]>([]);
  readonly lines = input.required<Line[]>();
  readonly by = input<Field>();
  readonly nested = input<Field>();
  readonly opened = input(new Set<number>());
  readonly makes = input(false);
  readonly going = input(false);
  readonly fold = output<Bunch>();
  readonly further = output<Bunch>();
  readonly unfold = output<number>();
  readonly made = output<Rec>();
  readonly column = output<Field>();
  readonly order = output<string[]>();
  readonly sortBy = output<string>();
  readonly patched = output<Rec>();
  /** Somebody is changing its rows: until they are elsewhere the lines stay as they stood, whatever comes or goes. */
  readonly held = signal(false);
  private stood: Line[] = [];
  private readonly gave = signal(new Map<number, Rec>());
  protected readonly standing = computed(() => {
    if (!this.held()) return this.lines();
    const now = new Map(this.rows().map(r => [r['id'], r])), gave = this.gave();
    return this.stood.map(l => (l.row ? { ...l, row: now.get(l.row['id']) ?? { ...l.row, ...gave.get(l.row['id']) } } : l));
  });
  private away = false;
  private hold() {
    this.away = false;
    if (this.held()) return;
    this.stood = this.lines();
    this.gave.set(new Map());
    this.held.set(true);
  }
  private letGo() { if (this.away && !this.editing()) this.held.set(false); }
  private readonly anew = effect(() => { this.object(); this.sort(); this.by(); untracked(() => this.held.set(false)); });
  protected asks<T>(out: OutputEmitterRef<T>, what: T) { this.held.set(false); out.emit(what); }
  protected wideAs() { return this.columns().length + (this.picks() ? 1 : 0) + (this.own() ? 1 : 0) + (this.arranging() ? 1 : 0); }
  protected valued(b: Bunch): Rec { const f = this.by()!.name; return { [f]: b.value, [f + '.name']: b.label }; }
  protected preset(b: Bunch): Rec { return b.value == null ? {} : this.valued(b); }
  protected beneath(over: Rec): Rec { const f = this.nested()!.name; return { [f]: over['id'], [f + '.name']: over[this.nameOf()], [f + '.object']: this.object().name }; }

  protected readonly dragging = signal('');
  protected lift(e: PointerEvent, f: Field) {
    if (!this.arranging() || f.is_name || (e.target as HTMLElement).closest('.th-x')) return;
    e.preventDefault();
    this.dragging.set(f.name);
    const move = (m: PointerEvent) => {
      const over = (document.elementFromPoint(m.clientX, m.clientY)?.closest('th[data-f]') as HTMLElement | null)?.dataset['f'], names = this.columns().map(x => x.name), from = names.indexOf(f.name), to = names.indexOf(over ?? '');
      if (to < 1 || to === from) return;
      names.splice(to, 0, ...names.splice(from, 1));
      this.order.emit(names);
    };
    const drop = () => { removeEventListener('pointermove', move); removeEventListener('pointerup', drop); this.dragging.set(''); };
    addEventListener('pointermove', move);
    addEventListener('pointerup', drop);
  }
  protected nudge(e: KeyboardEvent, f: Field) {
    const by = { ArrowLeft: -1, ArrowRight: 1 }[e.key], names = this.columns().map(x => x.name), from = names.indexOf(f.name), to = from + (by ?? 0);
    if (!by || from < 1 || to < 1 || to >= names.length) return;
    e.preventDefault();
    names.splice(to, 0, ...names.splice(from, 1));
    this.order.emit(names);
    setTimeout(() => this.host.nativeElement.querySelector<HTMLElement>(`th[data-f="${f.name}"] .th-b`)?.focus());
  }
  protected readonly api = inject(Api);
  protected readonly valueDashes = valueDashes;
  private readonly lists = inject(ListApi);
  private readonly toasts = inject(Toasts);
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef);

  private shown?: string[];
  private bring?: { field: string; rows: Rec[] };
  private readonly bringing = effect(() => {
    const names = this.columns().map(f => f.name), was = this.shown, rows = this.rows();
    this.shown = names;
    const added = was && names.length === was.length + 1 && was.every(n => names.includes(n)) && names.find(n => !was.includes(n));
    if (added) this.bring = { field: added, rows };
    const b = this.bring;
    if (!b) return;
    if (rows !== b.rows) this.bring = undefined;
    setTimeout(() => {
      const sheet = this.host.nativeElement.querySelector<HTMLElement>('.sheet')!, th = sheet.querySelector(`th[data-f="${b.field}"]`);
      const need = th ? th.getBoundingClientRect().right + 40 - sheet.getBoundingClientRect().right : 0;
      if (need > 0) sheet.scrollLeft = [...sheet.querySelectorAll<HTMLElement>('thead th')].map(h => h.offsetLeft - this.stuck(sheet)).find(x => x >= sheet.scrollLeft + need) ?? sheet.scrollWidth;
    });
  });
  private stuck(sheet: HTMLElement) {
    return [...sheet.querySelectorAll<HTMLElement>('thead th')].slice(0, sheet.querySelector('thead th.c-check') ? 2 : 1).reduce((w, th) => w + th.offsetWidth, 0);
  }

  protected readonly wide = signal(false);
  protected readonly rest = signal(false);
  protected readonly along = signal(false);
  private end = 0;
  protected fits(sheet: HTMLElement) {
    const stuck = this.stuck(sheet), over = (sheet.firstElementChild as HTMLElement).offsetWidth - this.end - sheet.clientWidth;
    this.end = over > 1 ? ([...sheet.querySelectorAll<HTMLElement>('thead th')].map(h => h.offsetLeft - stuck).find(x => x >= over) ?? over) - over : 0;
    sheet.style.setProperty('--stuck', `${stuck}px`);
    sheet.style.setProperty('--end', `${this.end}px`);
    this.wide.set(over > 1);
    this.rest.set(Math.abs(sheet.scrollLeft) + sheet.clientWidth < sheet.scrollWidth - 1);
    this.along.set(over > 1 && Math.abs(sheet.scrollLeft) > 1);
  }
  private readonly gone = inject(DestroyRef);
  private readonly router = inject(Router);
  private readonly measured = afterNextRender(() => {
    const sheet = this.host.nativeElement.querySelector<HTMLElement>('.sheet')!, seen = new ResizeObserver(() => this.fits(sheet));
    seen.observe(sheet);
    seen.observe(sheet.firstElementChild!);
    this.gone.onDestroy(() => seen.disconnect());
    const host = this.host.nativeElement, row = (e: Event) => Number((e.target as HTMLElement).closest<HTMLElement>('[data-row]')?.dataset['row']);
    let pressed = 0;
    whenGone(host, () => { this.away = true; this.letGo(); }, this.gone);
    host.addEventListener('pointerdown', e => (pressed = row(e)), true);
    host.addEventListener('click', e => {
      const at = row(e), was = pressed;
      pressed = 0;
      if (!was || !at || at === was || !(e.target as HTMLElement).closest('a')) return;
      e.preventDefault();
      e.stopPropagation();
      this.router.navigate(['/o', this.object().name, was]);
    }, true);
  });

  protected readonly widest = computed(() => Math.max(1, ...this.rows().map(r => +(r[this.sum().amount?.name ?? ''] ?? 0))));
  protected readonly t = t;
  protected readonly called = called;
  protected stallSpan() { return span(this.lists.stallDays(this.object().name) * 1440); }
  protected waited(since: string) { return span((Date.now() - Date.parse(since)) / 60000); }
  protected readonly editing = signal<{ id: number; field: string } | undefined>(undefined);
  protected readonly draft = signal<Rec>({});
  private row?: Rec;

  protected readonly sum = computed(() => summary(this.api, this.object()));
  protected readonly nameOf = computed(() => this.sum().name?.name ?? 'id');
  protected readonly path = computed(() => app.objects[this.object().name]?.path?.field);
  protected readonly ticks = computed(() => !!app.objects[this.object().name]?.bare);
  protected readonly numbered = computed(() => this.nameOf() === 'number' && !!this.api.field(this.object().name, 'subject'));
  protected lineOf(r: Rec) {
    const s = this.sum(), has = (f?: Field) => !!f && r[f.name] != null && r[f.name] !== '';
    const where = s.subs.find(has) ?? (s.subs.length ? undefined : (s.rest.find(f => this.api.kind(f) === 'phone' && has(f)) ?? s.rest[0]));
    if (this.numbered()) return [where].filter((f): f is Field => has(f));
    const then = s.next ? (this.api.closed(this.object().name, r) ? undefined : s.next) : s.rest.find(f => !s.subs.includes(f) && f !== where);
    return [has(where) ? where : then].filter((f): f is Field => has(f) || (!!f && f === s.next));
  }
  protected readonly every = computed(() => this.rows().length > 0 && this.rows().every(r => this.selected().has(r['id'])));
  protected readonly some = computed(() => this.rows().some(r => this.selected().has(r['id'])));

  protected isRight(f: Field) { return right(this.api.kind(f)) && !scale(f); }
  protected readonly scale = scale;
  protected soft(f: Field) { return !f.is_name && ['text', 'lookup', 'email', 'phone', 'url', 'picklist'].includes(this.api.kind(f)); }
  protected sorted(f: Field) { return this.sort()[0] === f.name ? 'up' : this.sort()[0] === '-' + f.name ? 'down' : ''; }
  protected canEdit(f: Field, r: Rec) { return !drawn(this.object().name, f.name)?.edits && this.api.editable(this.object(), f, r); }
  protected isLate(r: Rec) { const f = this.sum().date; return !!f && deadline.test(f.name) && r[f.name] != null && daysTo(r[f.name]) < 0 && !this.api.closed(this.object().name, r); }
  protected readonly stalls = computed(() => !!this.sum().amount && this.rows().some(r => r[this.sum().amount!.name] > 0 && this.isStale(r)));
  protected isStale(r: Rec) { return this.api.stalled(r) && !this.api.closed(this.object().name, r); }

  private ticked = 0;
  protected tick(id: number, through: boolean) {
    const next = new Set(this.selected()), on = !next.has(id), ids = this.lines().flatMap(l => (l.row ? [l.row['id'] as number] : [])), ends = [ids.indexOf(id), through ? ids.indexOf(this.ticked) : -1].filter(n => n >= 0);
    for (const x of ids.slice(Math.min(...ends), Math.max(...ends) + 1)) on ? next.add(x) : next.delete(x);
    this.ticked = id;
    this.selected.set(next);
  }

  protected all() {
    this.selected.set(this.every() ? new Set() : new Set(this.rows().map(r => r['id'] as number)));
  }

  protected edit(r: Rec, f: Field) {
    this.hold();
    this.row = r;
    this.draft.set({ ...r });
    this.editing.set({ id: r['id'], field: f.name });
    this.focusEditor();
  }

  protected put(r: Rec, f: Field, value: unknown) {
    this.edit(r, f);
    this.typed({ [f.name]: value });
    this.save();
  }

  private focusEditor() {
    setTimeout(() => {
      const el = document.querySelector<HTMLInputElement>('.cell-edit :is(input, select, textarea)');
      el?.focus();
      if (el instanceof HTMLInputElement && ['text', 'email', 'tel', 'url'].includes(el.type)) el.select();
    });
  }

  protected typed(change: Rec) {
    this.draft.update(d => ({ ...d, ...change }));
  }

  protected cancel() {
    const at = this.editing();
    this.editing.set(undefined);
    this.letGo();
    if (at) setTimeout(() => this.cell(at.id, at.field)?.focus());
  }

  protected left(e: FocusEvent) {
    const to = e.relatedTarget as HTMLElement | null;
    if (!(e.currentTarget as HTMLElement).contains(to) && !to?.closest('.cpop')) this.save();
  }

  protected async save() {
    const at = this.editing(), was = this.row;
    if (!at || !was) return;
    const now = this.draft(), here = !!document.activeElement?.closest('.cell-edit'), took = (r: Rec) => { this.gave.update(all => new Map(all).set(at.id, r)); this.patched.emit(r); };
    this.editing.set(undefined);
    this.row = undefined;
    if (here) setTimeout(() => this.cell(at.id, at.field)?.focus());
    this.letGo();
    if (JSON.stringify(now[at.field] ?? null) === JSON.stringify(was[at.field] ?? null)) return;
    took(now);
    try {
      took({ ...now, ...(await this.api.change(this.object().name, at.id, { [at.field]: now[at.field] ?? null }, { [at.field]: was[at.field] ?? null })) });
    } catch (e) {
      const said = refusal(e);
      this.toasts.show(said.lines.map(l => l.text).join(' '));
      if (said.status !== 409) return took(was);
      const fresh = { ...was, ...(await this.api.get(this.object().name, at.id)) };
      took(fresh);
      this.row = fresh;
      this.draft.set({ ...fresh, [at.field]: now[at.field] });
      this.editing.set(at);
      this.focusEditor();
    }
  }

  private cell(id: number, field: string) {
    return document.querySelector<HTMLElement>(`.dt td[data-id="${id}"][data-f="${field}"]`);
  }

  protected walk(e: KeyboardEvent) {
    const target = e.target as HTMLElement, td = target.closest('td');
    if (!td || target.closest('.cell-edit')) return;
    if ((e.key === 'Enter' || e.key === 'F2') && target === td) {
      e.preventDefault();
      return td.querySelector<HTMLElement>('.pen')?.click();
    }
    const tr = td.parentElement as HTMLTableRowElement, at = [...tr.cells].indexOf(td as HTMLTableCellElement);
    const to = e.key === 'ArrowRight' ? tr.cells[at + 1] : e.key === 'ArrowLeft' ? tr.cells[at - 1] : e.key === 'ArrowDown' ? next(tr, 'nextElementSibling')?.cells[at] : e.key === 'ArrowUp' ? next(tr, 'previousElementSibling')?.cells[at] : undefined;
    if (/^Arrow/.test(e.key) && target.closest('.app-rating')) e.preventDefault();
    if (!to) return;
    e.preventDefault();
    const inside = [...to.querySelectorAll<HTMLInputElement>('.app-rating input'), ...(to.matches('.c-check') ? [to.querySelector('input')!] : [])];
    (inside.find(i => i.checked) ?? inside[0] ?? to).focus();
  }
}
