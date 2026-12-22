import { Component, DestroyRef, ElementRef, afterNextRender, computed, effect, inject, input, model, output, signal, untracked, ViewEncapsulation } from '@angular/core';
import { Router, RouterLink } from '@angular/router';
import { Api, Field, Obj, Rec, Totals, refusal } from '../api';
import { Toasts } from '../../ui';
import { called, daysTo, plural, span, stalled } from '../format';
import { t } from '../i18n';
import { InputOf } from '../form/input';
import { Glyph, StageMark, Status, TaskMark } from '../marks/marks';
import { Pop } from '../marks/pop';
import { ValueOf, deadline } from './value';

/** The few fields that say what a record is, whatever its object: for a phone's row, a board's card, a record's head. */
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
  // Whether its amount is typed or added up from its lines goes with every row, so a cell offers a pencil only where typing works.
  const asked = [name, stage, amount, date, sub, next, owner, quiet, ...rest, o.fields.find(f => f.name === 'is_closed'), o.fields.find(f => f.name === 'has_manual_' + amount?.name)].flatMap(f => (f ? [f.name] : []));
  /** A record on a path with no money the person may see, where fields are hidden from their role: the Hidden mark stands where its amount would. */
  const masked = !amount && stage && o.hidden.length ? o.hidden : [];
  return { name, stage, amount, date, sub, subs, next, owner, quiet, rest, asked, masked };
}

/** Numbers, money and days read down a column from the right. */
const right = (kind: string) => kind === 'currency' || kind === 'number' || kind === 'percent';

/**
 * The table every list is: 48px rows, the name first and heavier, a tick to choose many, a
 * pencil in a cell that can be changed where it stands, a foot with the count and the sums
 * over everything the filters find. On a phone the same records are two-line rows. Arrow
 * keys walk the cells; Enter changes the one in focus.
 */
@Component({
  selector: 'crm-table',
  styleUrl: './table.css',
  encapsulation: ViewEncapsulation.None,
  styles: `/* An account's open pipeline in a list: its deals as blocks, as long as their amounts, then the sum. */
.dt .c-open{white-space:nowrap}
.dt td.c-open{display:table-cell}
.c-open .mix{display:inline-flex;gap:2px;height:12px;margin-right:10px;vertical-align:-1px}
.c-open .mix i{flex:1 1 0;min-width:3px;border-radius:3px;background:color-mix(in oklch,var(--accent-fill) 48%,var(--surface))}
.c-open .mix i.stale{background:var(--chart-warn)}
.c-open b{font-weight:var(--weight-medium);font-variant-numeric:tabular-nums}
/* A deal's amount in a list, as Home and the board draw it: a block as long as the amount against the largest shown; blue in play, amber stalled, grey once it is closed. */
.dt .amb{display:inline-block;block-size:10px;margin-inline-end:10px;border-radius:3px;vertical-align:-1px;background:color-mix(in oklch,var(--accent-fill) 48%,var(--surface))}
.dt .amb.stale{background:var(--chart-warn)}
/* A customer wrote last on a thread here: the answer is the person's to give, in the accent. */
.wt{display:inline-flex;align-items:center;gap:4px;margin-inline-start:10px;color:var(--accent-ink);font-size:var(--m);font-weight:var(--weight-medium);white-space:nowrap}
.plist .wt{margin:0}
.dt .wt{vertical-align:-1px}
.dt th .amb-key{display:flex;justify-content:flex-end;margin:0 0 2px;white-space:nowrap}
/* What the amber block means, said once over the amounts when one is on the page. */
.amb-key{display:inline-flex;align-items:center;margin-inline-end:12px;color:var(--warn);font-size:var(--m);font-weight:var(--weight-strong)}
.amb-key .amb{display:inline-block;inline-size:14px;block-size:10px;margin-inline-end:6px;border-radius:3px;background:var(--chart-warn)}
.plist .stn{flex:none;margin-inline-start:-2px;color:var(--ink-soft)}
.plist .stn+.nx:not(:empty)::before{content:"·";margin-inline-end:8px;color:var(--ink-mute)}
.dt .amb.rest{background:var(--rule-strong)}
/* A table wider than its room scrolls sideways under its ticks and names, which stay in place. */
.sheet.wide .dt :is(th,td):is(:first-child,.c-check+*){position:sticky;inset-inline-start:0;z-index:1}
.sheet.wide .dt :is(th,td).c-check+*{inset-inline-start:38px}
:where(.sheet.wide .dt) :where(th,td):where(:first-child,.c-check+*){background:var(--surface)}
/* It scrolls by whole columns: one goes under the names whole, its head with it, and never stands half there. */
.sheet.wide{scroll-snap-type:x mandatory;scroll-padding-inline-start:var(--stuck,0px)}
.sheet.wide>.dt :is(th,td):last-child{padding-inline-end:calc(var(--pad) + var(--end,0px))}
/* Scrolled along, the names cast a soft edge: there are columns gone under them. */
.sheet.along .dt :is(th,td):is(.c-check+*,:first-child:not(.c-check)){box-shadow:inset -1px 0 0 var(--rule-strong),10px 0 10px -8px color-mix(in oklch,var(--ink) 30%,transparent)}
[dir=rtl] .sheet.along .dt :is(th,td):is(.c-check+*,:first-child:not(.c-check)){box-shadow:inset 1px 0 0 var(--rule-strong),-10px 0 10px -8px color-mix(in oklch,var(--ink) 30%,transparent)}
.sheet.wide .dt thead th:not(:first-child,.c-check+*){scroll-snap-align:start}
/* What is still to come that way fades at the edge, so nothing reads as cut. */
.sheet.wide.rest{-webkit-mask:linear-gradient(90deg,#000 calc(100% - 48px),#0000);mask:linear-gradient(90deg,#000 calc(100% - 48px),#0000)}
[dir=rtl] .sheet.wide.rest{-webkit-mask:linear-gradient(270deg,#000 calc(100% - 48px),#0000);mask:linear-gradient(270deg,#000 calc(100% - 48px),#0000)}`,
  imports: [Glyph, InputOf, Pop, RouterLink, StageMark, Status, TaskMark, ValueOf],
  template: `
    @let o = object();
    <div class="sheet hide-phone" [class.wide]="wide()" [class.rest]="rest()" [class.along]="along()" (scroll)="fits($any($event.target))">
      <table class="dt" [class.arr]="arranging()" [attr.aria-label]="o.plural_label">
        <thead>
          <tr>
            @if (picks()) {<th class="c-check"><input type="checkbox" [class.mixed]="some() && !every()" [checked]="every()" [attr.aria-label]="t('table.select_all', 'Select all {n, number}', { n: rows().length })" (change)="all()" /></th>}
            @for (f of columns(); track f.name) {
              @if ($index === 1 && opens()) {<th class="r c-open">{{ t('table.open', 'Open') }}</th>}
              <th [class.r]="isRight(f)" [class.sorted]="sorted(f)" [attr.data-f]="f.name" [attr.aria-sort]="sorted(f) === 'up' ? 'ascending' : sorted(f) === 'down' ? 'descending' : null">
                @if (f === sum().amount && stalls()) {<span class="amb-key"><i class="amb stale" aria-hidden="true"></i>{{ t('table.stalled_over', 'stalled {span}+', { span: stallSpan() }) }}</span>}<button type="button" class="th-b" (click)="sortBy.emit(f.name)">{{ f.label }}@if (sorted(f); as way) {<crm-i [m]="way === 'up' ? 'sorted-up' : 'sorted-down'" [s]="12" [b]="true" />}</button>
                @if (arranging() && !f.is_name) {<button type="button" class="th-x" [attr.aria-label]="t('table.hide', 'Hide {field, lower}', { field: f.label })" [title]="t('table.hide', 'Hide {field, lower}', { field: f.label })" (click)="column.emit(f)"><crm-i m="remove" [s]="12" [b]="true" /></button>}
              </th>
            }
            @if (arranging()) {
              <th class="c-add">
                @if (more().length) {
                  <button type="button" class="chipadd" #ab aria-haspopup="menu" [attr.aria-label]="t('table.add_column', 'Add a column')" [title]="t('table.add_column', 'Add a column')" (click)="adder.toggle(ab)"><crm-i m="add" [s]="14" [b]="true" /></button>
                  <crm-pop #adder role="menu" align="right">@for (f of more(); track f.name) {<button type="button" role="menuitem" (click)="column.emit(f)">{{ f.label }}</button>}</crm-pop>
                }
              </th>
            }
          </tr>
        </thead>
        <tbody (keydown)="walk($event)">
          @for (r of rows(); track r['id']) {
            <tr [class.sel]="selected().has(r['id'])" [class.live]="live().has(r['id'])" [attr.data-row]="r['id']">
              @if (picks()) {<td class="c-check"><input type="checkbox" [checked]="selected().has(r['id'])" [attr.aria-label]="t('table.select', 'Select {name}', { name: r[nameOf()] })" (change)="tick(r['id'])" /></td>}
              @for (f of columns(); track f.name) {
                @if ($index === 1 && opens(); as m) {
                  <td class="r c-open">@if (m.get(r['id']); as a) {<span class="mix" [style.width.px]="8 + (a.sum / widestOpen()) * 112" [title]="t('table.open_deals', '{n, plural, one {# open deal} other {# open deals}}', { n: a.deals.length })">@for (d of a.deals; track $index) {<i [class.stale]="d.stale" [style.flex-grow]="d.size"></i>}</span><b>{{ moneyHidden() ? t('table.deals', '{n, plural, one {# deal} other {# deals}}', { n: a.deals.length }) : api.money(a.sum) }}</b>}</td>
                }
                <td [class.r]="isRight(f)" [class.c-name]="f.is_name" [class.soft]="soft(f)" tabindex="-1" [attr.data-f]="f.name" [attr.data-id]="r['id']" (dblclick)="!f.is_name && canEdit(f, r) && edit(r, f)">
                  @if (editing()?.id === r['id'] && editing()?.field === f.name) {
                    <span class="cell-edit" (keydown.escape)="$event.stopPropagation(); cancel()" (focusout)="left($event)">
                      <crm-input [object]="o.name" [field]="f" [rec]="draft()" (changed)="typed($event)" (done)="save()" />
                    </span>
                  } @else {
                    @if (f === sum().amount && r[f.name] > 0) {<i class="amb" [class.stale]="isStale(r)" [class.rest]="api.closed(o.name, r)" [style.inline-size.px]="4 + (r[f.name] / widest()) * 56" aria-hidden="true"></i>}
                    <crm-value [object]="o.name" [field]="f" [rec]="r" />@if (f.is_name && r['waiting_since']) {<span class="wt" [title]="t('table.wrote_why', 'They wrote last on a mail thread here, and wait on an answer')"><crm-i m="mail" [s]="14" />{{ t('table.waits', 'Waits {span}', { span: waited(r['waiting_since']) }) }}</span>}
                    @if ((f === sum().date || !sum().date && f.is_name) && sum().quiet && isStale(r)) {<span class="qt"><crm-value [object]="o.name" [field]="sum().quiet!" [rec]="r" [long]="true" /></span>}
                    @if (canEdit(f, r)) {
                      <button type="button" class="pen" tabindex="-1" [attr.aria-label]="t('table.edit', 'Edit {field, lower}', { field: f.label })" (click)="edit(r, f)"><crm-i m="edit" [s]="12" [b]="true" /></button>
                    }
                  }
                </td>
              }
              @if (arranging()) {<td></td>}
            </tr>
          }
        </tbody>
        @if (totals()?.uncounted) {
          <tfoot><tr><td class="first" [attr.colspan]="columns().length + (picks() ? 1 : 0) + (opens() ? 1 : 0) + (arranging() ? 1 : 0)">{{ firstSaid() }}</td></tr></tfoot>
        } @else if (totals(); as tt) {
          <tfoot>
            <tr>
              @if (picks()) {<td class="c-check"></td>}
              @for (f of columns(); track f.name; let i = $index) {
                @if (i === 1 && opens()) {<td></td>}
                <td [class.r]="isRight(f)">@if (i === 0) {{{ t('table.count', '{n, plural, one {# {one, lower}} other {# {many, lower}}}', { n: tt.count, one: o.label, many: o.plural_label }) }}} @else if (tt.sums?.[f.name] != null) {{{ api.money(tt.sums![f.name]!) }}@if (tt.open) {<span class="meta">{{ ' ' + t('table.open_sum', 'open') }}</span>}}</td>
              }
              @if (arranging()) {<td></td>}
            </tr>
          </tfoot>
        }
      </table>
    </div>
    <ul class="plist only-phone" [attr.aria-label]="o.plural_label">
      @for (r of rows(); track r['id']) {
        <li [class.sel]="selected().has(r['id'])" [class.live]="live().has(r['id'])" [attr.data-row]="r['id']">
          @if (picks()) {<input type="checkbox" [checked]="selected().has(r['id'])" [attr.aria-label]="t('table.select', 'Select {name}', { name: r[nameOf()] })" (change)="tick(r['id'])" />}
          <a [routerLink]="['/o', o.name, r['id']]">
            <!-- A case is called by its subject and its number, as everywhere on the desk. Line two is the stage's mark and one thing, whole: where it belongs, or with nothing there, the stage's name. -->
            <b>@if (o.name === 'task') {<crm-task [done]="api.closed(o.name, r)" />}@if (o.name === 'case' && r['subject']) {{{ r['subject'] }} <span class="meta">{{ called(r['number']) }}</span>} @else {{{ o.name === 'case' ? called(r[nameOf()]) : r[nameOf()] }}}</b>
            @if (sum().amount; as f) {<span class="amt">@if (r[f.name] != null) {{{ api.money(r[f.name]) }}}</span>}
            <span class="l2">
              @if (sum().stage; as f) {@if (r[f.name] == null) {} @else if (o.name === 'case') {<crm-status [tone]="api.tone(r[f.name])">{{ api.stage(r[f.name])?.name }}</crm-status>} @else {<crm-stage [n]="api.dashes(r[f.name])" [label]="api.stage(r[f.name])?.name ?? ''" />@if (!lineOf(r).length) {<span class="stn">{{ api.stage(r[f.name])?.name }}</span>}}} @else if (o.name === 'lead' && r['status']) {<crm-stage [n]="api.leadDashes(r['status'])" [label]="r['status']" />@if (!lineOf(r).length) {<span class="stn">{{ r['status'] }}</span>}}
              <span class="nx">
                @for (f of lineOf(r); track f.name) {
                  <span class="nxp"><crm-value [object]="o.name" [field]="f" [rec]="r" [bare]="true" [plain]="true" /></span>
                }
              </span>
            </span>
            <span class="r2">
              @if (r['waiting_since']) {
                <span class="wt"><crm-i m="mail" [s]="14" />{{ t('table.waits', 'Waits {span}', { span: waited(r['waiting_since']) }) }}</span>
              } @else if (sum().quiet && isStale(r) && !isLate(r)) {
                <crm-value [object]="o.name" [field]="sum().quiet!" [rec]="r" [long]="true" />
              } @else if (sum().date; as f) {
                <span class="meta"><crm-value [object]="o.name" [field]="f" [rec]="r" /></span>
              }
            </span>
          </a>
        </li>
      }
    </ul>
    @if (totals()?.uncounted) {<p class="meta plist-f only-phone">{{ firstSaid() }}</p>}
  `,
})
export class Table {
  /** The first rows of a read too large to count: how many, and what is still open among them, which is all that can be said whole. */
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
  /** Rows someone else just changed: their ground tints, then fades. */
  readonly live = input(new Set<number>());
  readonly selected = model(new Set<number>());
  /** Rows can be ticked: there is something to do with many at once. */
  readonly picks = input(true);
  /** The head is being arranged: each column but the name has a cross that takes it off, and a plus at the end adds one of `more`. */
  readonly arranging = input(false);
  readonly more = input<Field[]>([]);
  /** A column to take off, or to add. */
  readonly column = output<Field>();
  readonly sortBy = output<string>();
  /** A row as it now stands, after a cell was changed (and again if the server refused). */
  readonly patched = output<Rec>();
  protected readonly api = inject(Api);
  private readonly toasts = inject(Toasts);
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef);

  /** A column just added is scrolled into view by the fewest whole columns, clear of the fade at the table's edge: at once, and again when its values arrive and the table widens. */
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
      // By whole columns, as the table always scrolls: the one that goes under the names goes whole, its head with it.
      if (need > 0) sheet.scrollLeft = [...sheet.querySelectorAll<HTMLElement>('thead th')].map(h => h.offsetLeft - this.stuck(sheet)).find(x => x >= sheet.scrollLeft + need) ?? sheet.scrollWidth;
    });
  });
  /** Where the ticks and names that stay in place end: a column scrolled sideways starts there or is gone under them. */
  private stuck(sheet: HTMLElement) {
    return [...sheet.querySelectorAll<HTMLElement>('thead th')].slice(0, sheet.querySelector('thead th.c-check') ? 2 : 1).reduce((w, th) => w + th.offsetWidth, 0);
  }

  /** The table is wider than its room: it scrolls sideways under its ticks and names, which stay where they are; and there is more of it that way. */
  protected readonly wide = signal(false);
  protected readonly rest = signal(false);
  protected readonly along = signal(false);
  /** What the last column was widened by, so the table ends where a column starts. */
  private end = 0;
  protected fits(sheet: HTMLElement) {
    const stuck = this.stuck(sheet), over = (sheet.firstElementChild as HTMLElement).offsetWidth - this.end - sheet.clientWidth;
    // It ends where a column starts at the names' edge: scrolled to its end, no column stands half under them, and its last column takes up the room that leaves.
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
    // A press opens the record that was under the finger when it began: rows read again, or sorted again, while it is held never send it to another.
    const host = this.host.nativeElement, row = (e: Event) => Number((e.target as HTMLElement).closest<HTMLElement>('[data-row]')?.dataset['row']);
    let pressed = 0;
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

  /** The largest amount among the rows shown: the length every other is drawn against. */
  protected readonly widest = computed(() => Math.max(1, ...this.rows().map(r => +(r[this.sum().amount?.name ?? ''] ?? 0))));
  /** An account's open opportunities, drawn as Home draws a pipeline: a block a deal as long as its amount, amber when it is stalled, and their sum. */
  protected readonly opens = signal<Map<number, { sum: number; deals: { size: number; stale: boolean }[] }> | undefined>(undefined);
  protected readonly moneyHidden = computed(() => !!this.api.object('opportunity')?.hidden.includes('amount'));
  protected readonly widestOpen = computed(() => Math.max(1, ...[...(this.opens()?.values() ?? [])].map(a => a.sum)));
  private readonly reading = effect(() => {
    const ids = this.rows().map(r => r['id']);
    if (this.object().name !== 'account' || !this.api.object('opportunity') || !ids.length) return this.opens.set(undefined);
    untracked(() => this.api.list('opportunity', { scope: 'all', filters: [{ field: 'account_id', op: 'in', value: ids }, { field: 'is_closed', op: '=', value: false }], fields: ['account_id', 'amount', 'last_activity_at', 'stage_id'], sort: ['-amount'], limit: 500 }).then(page => {
      const by = new Map<number, { sum: number; deals: { size: number; stale: boolean }[] }>();
      for (const d of page.records) {
        const a = by.get(d['account_id']) ?? { sum: 0, deals: [] }, size = this.moneyHidden() ? 1 : d['amount'] ?? 0;
        a.sum += size;
        a.deals.push({ size, stale: this.api.stalled(d) });
        by.set(d['account_id'], a);
      }
      this.opens.set(page.records.length ? by : undefined);
    }, () => this.opens.set(undefined)));
  });
  protected readonly t = t;
  protected readonly called = called;
  /** How long a customer has waited on an answer, as every length is written: 3h, 2d. */
  /** The fewest days quiet that stall a deal, as a length: "14d". */
  protected stallSpan() { return span(this.api.stallDays(this.object().name) * 1440); }
  protected waited(since: string) { return span((Date.now() - Date.parse(since)) / 60000); }
  protected readonly editing = signal<{ id: number; field: string } | undefined>(undefined);
  protected readonly draft = signal<Rec>({});
  private row?: Rec;

  protected readonly sum = computed(() => summary(this.api, this.object()));
  protected readonly nameOf = computed(() => this.sum().name?.name ?? 'id');
  /** A phone row's second line: where it belongs (the first of its lookups it has), or else the next step while it is open; one thing, so nothing is cut to a fragment. */
  protected lineOf(r: Rec) {
    const s = this.sum(), has = (f?: Field) => !!f && r[f.name] != null && r[f.name] !== '';
    // With nothing it belongs to, a record's phone is where to find it.
    const where = s.subs.find(has) ?? (s.subs.length ? undefined : (s.rest.find(f => this.api.kind(f) === 'phone' && has(f)) ?? s.rest[0]));
    // A case's subject is its row's title already.
    if (this.object().name === 'case') return [where].filter((f): f is Field => has(f));
    const then = s.next ? (this.api.closed(this.object().name, r) ? undefined : s.next) : s.rest.find(f => !s.subs.includes(f) && f !== where);
    return [has(where) ? where : then].filter((f): f is Field => has(f) || (!!f && f === s.next));
  }
  protected readonly every = computed(() => this.rows().length > 0 && this.rows().every(r => this.selected().has(r['id'])));
  protected readonly some = computed(() => this.rows().some(r => this.selected().has(r['id'])));

  protected isRight(f: Field) { return right(this.api.kind(f)); }
  protected soft(f: Field) { return !f.is_name && ['text', 'lookup', 'email', 'phone', 'url', 'picklist'].includes(this.api.kind(f)); }
  protected sorted(f: Field) { return this.sort()[0] === f.name ? 'up' : this.sort()[0] === '-' + f.name ? 'down' : ''; }
  protected canEdit(f: Field, r: Rec) { return this.api.editable(this.object(), f, r); }
  /** Red outranks amber: a late day keeps its place at the right, and a phone's row then leaves quiet unsaid. */
  protected isLate(r: Rec) { const f = this.sum().date; return !!f && deadline.test(f.name) && r[f.name] != null && daysTo(r[f.name]) < 0 && !this.api.closed(this.object().name, r); }
  /** A stalled deal's amber block is on the page: the amounts' head says what amber means. */
  protected readonly stalls = computed(() => !!this.sum().amount && this.rows().some(r => r[this.sum().amount!.name] > 0 && this.isStale(r)));
  protected isStale(r: Rec) { return this.api.stalled(r) && !this.api.closed(this.object().name, r); }

  protected tick(id: number) {
    const next = new Set(this.selected());
    next.has(id) ? next.delete(id) : next.add(id);
    this.selected.set(next);
  }

  protected all() {
    this.selected.set(this.every() ? new Set() : new Set(this.rows().map(r => r['id'] as number)));
  }

  protected edit(r: Rec, f: Field) {
    this.row = r;
    this.draft.set({ ...r });
    this.editing.set({ id: r['id'], field: f.name });
    this.focusEditor();
  }

  /** The cell's control takes focus with what it holds chosen, so typing replaces it. */
  private focusEditor() {
    setTimeout(() => {
      const el = document.querySelector<HTMLInputElement>('.cell-edit :is(input, select, textarea)');
      el?.focus();
      if (el instanceof HTMLInputElement && ['text', 'email', 'tel', 'url'].includes(el.type)) el.select();
    });
  }

  /** What is typed is only held: the change is sent on Enter, on a pick, or on leaving the cell (crm-input's done, and focusout). */
  protected typed(change: Rec) {
    this.draft.update(d => ({ ...d, ...change }));
  }

  protected cancel() {
    const at = this.editing();
    this.editing.set(undefined);
    if (at) setTimeout(() => this.cell(at.id, at.field)?.focus());
  }

  protected left(e: FocusEvent) {
    const to = e.relatedTarget as HTMLElement | null;
    if (!(e.currentTarget as HTMLElement).contains(to) && !to?.closest('.cpop')) this.save();
  }

  /** The change shows at once; if the server refuses, the row goes back and a toast says why. */
  protected async save() {
    const at = this.editing(), was = this.row;
    if (!at || !was) return;
    const now = this.draft();
    this.editing.set(undefined);
    this.row = undefined;
    if (JSON.stringify(now[at.field] ?? null) === JSON.stringify(was[at.field] ?? null)) return;
    this.patched.emit(now);
    try {
      this.patched.emit({ ...now, ...(await this.api.change(this.object().name, at.id, { [at.field]: now[at.field] ?? null }, { [at.field]: was[at.field] ?? null })) });
    } catch (e) {
      const said = refusal(e);
      this.toasts.show(said.lines.map(l => l.text).join(' '));
      if (said.status !== 409) return this.patched.emit(was);
      // Someone else changed it meanwhile: the row shows what they saved, and the cell opens again with what was typed.
      const fresh = { ...was, ...(await this.api.get(this.object().name, at.id)) };
      this.patched.emit(fresh);
      this.row = fresh;
      this.draft.set({ ...fresh, [at.field]: now[at.field] });
      this.editing.set(at);
      this.focusEditor();
    }
  }

  private cell(id: number, field: string) {
    return document.querySelector<HTMLElement>(`.dt td[data-id="${id}"][data-f="${field}"]`);
  }

  /** Arrow keys walk the cells of the table; Enter or F2 changes the one in focus. */
  protected walk(e: KeyboardEvent) {
    const target = e.target as HTMLElement, td = target.closest('td');
    if (!td || target.closest('.cell-edit')) return;
    if ((e.key === 'Enter' || e.key === 'F2') && target === td) {
      e.preventDefault();
      return td.querySelector<HTMLElement>('.pen')?.click();
    }
    const tr = td.parentElement as HTMLTableRowElement, at = [...tr.cells].indexOf(td as HTMLTableCellElement);
    const to = e.key === 'ArrowRight' ? tr.cells[at + 1] : e.key === 'ArrowLeft' ? tr.cells[at - 1] : e.key === 'ArrowDown' ? (tr.nextElementSibling as HTMLTableRowElement | null)?.cells[at] : e.key === 'ArrowUp' ? (tr.previousElementSibling as HTMLTableRowElement | null)?.cells[at] : undefined;
    if (!to) return;
    e.preventDefault();
    (to.matches('.c-check') ? to.querySelector('input')! : to).focus();
  }
}
