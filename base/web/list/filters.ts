import { Component, OnInit, computed, inject, input, output, signal } from '@angular/core';
import { parts, slot, t } from '../i18n';
import { Api, Field, Filter, Obj, Rec } from '../api';
import { collate, fullDay, num } from '../format';
import { InputOf } from '../form/input';
import { Typed, numberIn, written } from '../form/typed';
import { Glyph } from '../marks/marks';

const spanWords: Record<string, () => string> = {
  today: () => t('span.today', 'Today'), this_week: () => t('span.this_week', 'This week'), this_month: () => t('span.this_month', 'This month'),
  next_month: () => t('span.next_month', 'Next month'), last_month: () => t('span.last_month', 'Last month'),
  last_7_days: () => t('span.last_7_days', 'Last 7 days'), last_30_days: () => t('span.last_30_days', 'Last 30 days'), last_90_days: () => t('span.last_90_days', 'Last 90 days'),
  this_quarter: () => t('span.this_quarter', 'This quarter'), next_quarter: () => t('span.next_quarter', 'Next quarter'), last_quarter: () => t('span.last_quarter', 'Last quarter'),
  this_year: () => t('span.this_year', 'This year'), last_year: () => t('span.last_year', 'Last year'), last_week: () => t('span.last_week', 'Last week'),
  this_fiscal_quarter: () => t('span.this_fiscal_quarter', 'This fiscal quarter'), next_fiscal_quarter: () => t('span.next_fiscal_quarter', 'Next fiscal quarter'),
  last_fiscal_quarter: () => t('span.last_fiscal_quarter', 'Last fiscal quarter'), this_fiscal_year: () => t('span.this_fiscal_year', 'This fiscal year'), last_fiscal_year: () => t('span.last_fiscal_year', 'Last fiscal year'),
  this_calendar_quarter: () => t('span.this_calendar_quarter', 'This calendar quarter'), next_calendar_quarter: () => t('span.next_calendar_quarter', 'Next calendar quarter'),
  last_calendar_quarter: () => t('span.last_calendar_quarter', 'Last calendar quarter'), this_calendar_year: () => t('span.this_calendar_year', 'This calendar year'), last_calendar_year: () => t('span.last_calendar_year', 'Last calendar year'),
};
const fiscal = (api: Api) => api.cat()!.company.fiscal_year_month !== 1;
export function spanSaid(api: Api, token: string): string {
  return spanWords[fiscal(api) && /^(this|next|last)_(quarter|year)$/.test(token) ? token.replace('_', '_fiscal_') : token]?.() ?? token;
}
export function spansOf(api: Api): string[] {
  const also = (...tokens: string[]) => (fiscal(api) ? tokens : []);
  return ['today', 'this_week', 'last_week', 'this_month', 'last_month', 'this_quarter', ...also('this_calendar_quarter'), 'last_quarter', ...also('last_calendar_quarter'),
    'this_year', ...also('this_calendar_year'), 'last_year', 'next_month', 'next_quarter'];
}
type Compare = 'gt' | 'lt' | 'ge' | 'le' | 'between' | 'eq';
const daysBack = (v: unknown) => /^last_(\d+)_days$/.exec(String(v))?.[1];

export function words(api: Api, o: Obj, f: Filter): [string, string] {
  const field = o.fields.find(x => x.name === f.field);
  if (!field) return [f.field, String(f.value ?? '')];
  if (f.field === 'is_closed') return [o.fields.find(x => x.type === 'stage')?.label ?? t('filters.stage', 'Stage'), truthy(f.value) === (f.op === '=') ? t('filters.closed', 'Closed') : api.pipeline(o.name)?.stages.some(s => s.name === t('filters.open', 'Open')) ? t('filters.not_closed', 'Not closed') : t('filters.open', 'Open')];
  const kind = api.kind(field);
  const one = (v: any): string => {
    if (kind === 'stage') return api.stage(+v)?.name ?? String(v);
    if (kind === 'currency') return api.money(+v);
    if (kind === 'checkbox') return truthy(v) ? t('common.yes', 'Yes') : t('common.no', 'No');
    if (kind === 'date' || kind === 'datetime') return spanWords[v] ? spanSaid(api, v).toLowerCase() : /^\d{4}-/.test(String(v)) ? fullDay(String(v).slice(0, 10)) : daysBack(v) ? t('filters.last_n', 'the last {n, plural, one {day} other {# days}}', { n: +daysBack(v)! }) : String(v);
    if (kind === 'number' || kind === 'percent') return num(+v) + (kind === 'percent' ? '%' : '');
    return field.values?.find(x => x.value === v)?.label ?? String(v);
  };
  const v = f.value;
  if ((kind === 'date' || kind === 'datetime') && daysBack(v) && (f.op === '<' || f.op === '>=')) {
    const n = +daysBack(v)!;
    return [field.label, f.op === '<' ? t('filters.ago', 'more than {n, plural, one {# day} other {# days}} ago', { n }) : t('filters.within', 'in the last {n, plural, one {day} other {# days}}', { n })];
  }
  if ((kind === 'date' || kind === 'datetime') && f.op === 'blank') return [field.label, t('filters.never', 'never')];
  const said: Record<string, () => string> = {
    '=': () => (kind === 'lookup' ? String((f as Rec)['name'] ?? v) : one(v)),
    '!=': () => t('filters.not', 'not {v}', { v: one(v) }),
    in: () => (v as any[]).map(one).join(', '),
    '>=': () => (kind === 'date' || kind === 'datetime' ? t('filters.since', 'from {v}', { v: one(v) }) : t('filters.or_more', '{v} or more', { v: one(v) })),
    '<=': () => (kind === 'date' || kind === 'datetime' ? t('filters.up_to', 'to {v}', { v: one(v) }) : t('filters.or_less', '{v} or less', { v: one(v) })),
    '>': () => (kind === 'date' || kind === 'datetime' ? t('filters.after', 'after {v}', { v: one(v) }) : t('filters.more_than', 'more than {v}', { v: one(v) })),
    '<': () => (kind === 'date' || kind === 'datetime' ? t('filters.before', 'before {v}', { v: one(v) }) : t('filters.less_than', 'less than {v}', { v: one(v) })),
    contains: () => t('filters.has', 'has “{v}”', { v }),
    starts: () => t('filters.starts', 'starts “{v}”', { v }),
    includes: () => one(v),
    blank: () => t('filters.empty', 'empty'),
    not_blank: () => t('filters.filled', 'filled in'),
  };
  return [field.label, (said[f.op] ?? (() => `${f.op} ${v}`))()];
}
const truthy = (v: any) => v === true || v === 1 || v === '1' || v === 'true';

export function filterable(api: Api, o: Obj, columns: string[]): Field[] {
  const ok = o.fields.filter(f => !['long_text', 'rich_text'].includes(api.kind(f)) && !f.name.startsWith('has_manual_') && f.name !== 'last_activity_date');
  return [...columns.flatMap(c => ok.filter(f => f.name === c)), ...ok.filter(f => !columns.includes(f.name))];
}

@Component({
  selector: 'app-filter-add',
  imports: [Glyph, InputOf, Typed],
  template: `
    @if (field(); as f) {
      <div class="fadd">
        <button type="button" class="fadd-h" (click)="field.set(undefined)"><app-i m="back" [s]="14" [b]="true" />{{ f.label }}</button>
        @switch (way()) {
          @case ('pick') {
            <div class="fadd-list">
              @for (v of choices(); track v.value) {
                <label class="fadd-opt"><input type="checkbox" [checked]="picked().includes(v.value)" (change)="tick(v.value)" />{{ v.label }}</label>
              }
            </div>
          }
          @case ('range') {
            <div class="fadd-ago fadd-cmp" role="radiogroup" [attr.aria-label]="t('filters.compare', 'How it compares')">
              @for (c of compares; track c[0]) {<button type="button" role="radio" class="fadd-opt" [class.on]="cmp() === c[0]" [attr.aria-checked]="cmp() === c[0]" (click)="cmp.set(c[0])">{{ c[1]() }}</button>}
            </div>
            <div class="fadd-two">
              <div class="field"><label [for]="'lo' + f.name">{{ cmp() === 'between' ? t('filters.from', 'From') : compares[at()][1]() }}</label><input [id]="'lo' + f.name" inputmode="decimal" autofocus #lo [value]="least()" (input)="least.set(lo.value)" (keydown.enter)="apply()" /></div>
              @if (cmp() === 'between') {<div class="field"><label [for]="'hi' + f.name">{{ t('filters.to', 'To') }}</label><input [id]="'hi' + f.name" inputmode="decimal" #hi [value]="most()" (input)="most.set(hi.value)" (keydown.enter)="apply()" /></div>}
            </div>
          }
          @case ('days') {
            <div class="fadd-ago" role="group" [attr.aria-label]="t('filters.days_back', 'Days back')">
              @for (w of agoWays; track w) {
                <button type="button" class="fadd-opt" [class.on]="ago() === w" [attr.aria-pressed]="ago() === w" (click)="ago.set(w); least.set(''); most.set('')">
                  @for (p of agoParts(w); track $index) {@if (p.slot) {<b>{{ back() || '…' }}</b>} @else {{{ p.text }}}}
                </button>
              }
              @if (ago()) {<input class="in" type="number" min="1" step="1" inputmode="numeric" autofocus [attr.aria-label]="t('filters.how_many_days', 'How many days')" #bk [value]="back()" (input)="back.set(bk.value)" (keydown.enter)="apply()" />}
            </div>
            <div class="fadd-list spans">
              @for (s of spansOf(api); track s) {
                <button type="button" class="fadd-opt" role="option" (click)="add.emit([{ field: named(f), op: '=', value: s }])">{{ spanSaid(api, s) }}</button>
              }
            </div>
            <div class="fadd-two">
              <div class="field"><label [for]="'from' + f.name">{{ t('filters.on_or_after', 'On or after') }}</label><input [id]="'from' + f.name" type="date" #from [typed]="least()" (input)="least.set(from.value); ago.set(undefined)" (change)="least.set(from.value)" /></div>
              <div class="field"><label [for]="'to' + f.name">{{ t('filters.on_or_before', 'On or before') }}</label><input [id]="'to' + f.name" type="date" #to [typed]="most()" (input)="most.set(to.value); ago.set(undefined)" (change)="most.set(to.value)" /></div>
            </div>
          }
          @case ('yes') {
            <div class="fadd-list">
              <button type="button" class="fadd-opt" (click)="add.emit([{ field: named(f), op: '=', value: true }])">{{ t('common.yes', 'Yes') }}</button>
              <button type="button" class="fadd-opt" (click)="add.emit([{ field: named(f), op: '=', value: false }])">{{ t('common.no', 'No') }}</button>
            </div>
          }
          @case ('lookup') {
            <app-input [object]="of().name" [field]="f" [rec]="held()" (changed)="held.set($event)" />
          }
          @default {
            <div class="field"><label [for]="'has' + f.name">{{ t('filters.has_words', 'Has the words') }}</label><input [id]="'has' + f.name" autofocus #has [value]="least()" (input)="least.set(has.value)" (keydown.enter)="apply()" /></div>
          }
        }
        @if (way() !== 'yes') {
          <div class="pop-f">
            <button type="button" class="btn quiet sm" (click)="add.emit([{ field: named(f), op: 'blank' }])">{{ way() === 'days' ? t('filters.never_button', 'Never') : t('filters.is_empty', 'Is empty') }}</button>
            <span class="grow"></span>
            <button type="button" class="btn primary sm" [disabled]="!ready()" (click)="apply()">{{ editing() ? t('filters.change', 'Change filter') : t('filters.add', 'Add filter') }}</button>
          </div>
        }
      </div>
    } @else {
      <div class="fadd">
        <input class="in fadd-q" [placeholder]="t('filters.find_any', 'Find any field')" [attr.aria-label]="t('filters.find', 'Find a field to filter by')" autofocus #q (input)="typed.set(q.value)" (keydown.enter)="$event.preventDefault(); offered()[0] && choose(offered()[0].field, offered()[0].of, offered()[0].prefix)" />
        <div class="fadd-list tall" role="listbox">
          @for (x of offered(); track x.name) {
            @if (x.head) {<p class="fadd-hd" role="presentation">{{ x.head }}</p>}
            <button type="button" class="fadd-opt" role="option" [class.hot]="$first && typed().trim()" (click)="choose(x.field, x.of, x.prefix)">{{ x.label }}</button>
          }
        </div>
      </div>
    }
  `,
})
export class FilterAdd implements OnInit {
  readonly object = input.required<Obj>();
  readonly editing = input<Filter>();
  protected readonly t = t;
  readonly columns = input<string[]>([]);
  readonly beside = input<{ object: Obj; label: string; prefix: string } | undefined>();
  readonly add = output<Filter[]>();
  protected readonly api = inject(Api);
  protected readonly spansOf = spansOf;
  protected readonly spanSaid = spanSaid;
  protected readonly typed = signal('');
  protected readonly field = signal<Field | undefined>(undefined);
  protected readonly of = signal<Obj>(undefined as unknown as Obj);
  private readonly prefix = signal('');
  protected readonly picked = signal<any[]>([]);
  protected readonly least = signal('');
  protected readonly most = signal('');
  protected readonly held = signal<Rec>({});
  protected readonly agoWays = ['within', 'over'] as const;
  protected readonly ago = signal<'within' | 'over' | undefined>(undefined);
  protected readonly back = signal('30');
  protected agoParts(w: 'within' | 'over') {
    return w === 'within' ? parts('filters.within_n', 'In the last {n} days', { n: slot('n') }) : parts('filters.over_n', 'More than {n} days ago', { n: slot('n') });
  }

  protected readonly offered = computed(() => {
    const b = this.beside(), q = this.typed().trim().toLowerCase(), cols = this.columns();
    const all = filterable(this.api, this.object(), cols), shown = all.filter(f => cols.includes(f.name)), rest = all.filter(f => !cols.includes(f.name)).sort((x, y) => collate(x.label, y.label));
    const own = [...shown, ...rest].map(field => ({ name: field.name, field, label: field.label, of: this.object(), prefix: '', head: '' }));
    if (shown.length && rest.length) { own[0].head = t('filters.its_columns', 'Its columns'); own[shown.length].head = t('filters.every_other', 'Every other field'); }
    const more = b ? filterable(this.api, b.object, []).map(field => ({ name: b.prefix + field.name, field, label: `${b.object.label}: ${field.label}`, of: b.object, prefix: b.prefix, head: '' })) : [];
    const found = [...own, ...more].filter(x => x.label.toLowerCase().includes(q));
    return q ? found.map(x => ({ ...x, head: '' })) : found;
  });
  protected readonly compares: [Compare, () => string][] = [['gt', () => t('filters.cmp_more', 'More than')], ['lt', () => t('filters.cmp_less', 'Less than')], ['ge', () => t('filters.cmp_least', 'At least')],
    ['le', () => t('filters.cmp_most', 'At most')], ['between', () => t('filters.cmp_between', 'Between')], ['eq', () => t('filters.cmp_equals', 'Equals')]];
  protected readonly cmp = signal<Compare>('ge');
  protected readonly at = computed(() => this.compares.findIndex(c => c[0] === this.cmp()));
  protected readonly way = computed(() => {
    const k = this.api.kind(this.field()!);
    return ({ picklist: 'pick', multi_picklist: 'pick', stage: 'pick', number: 'range', currency: 'range', percent: 'range', date: 'days', datetime: 'days', checkbox: 'yes', lookup: 'lookup' } as Record<string, string>)[k] ?? 'text';
  });
  protected readonly choices = computed(() => {
    const f = this.field()!;
    return f.type === 'stage' ? (this.api.pipeline(this.of().name)?.stages ?? []).filter(s => s.is_active).map(s => ({ value: s.id as any, label: s.name })) : (f.values ?? []).filter(v => v.is_active).map(v => ({ value: v.value as any, label: v.label }));
  });
  protected readonly ready = computed(() => (this.way() === 'pick' ? this.picked().length > 0 : this.way() === 'lookup' ? this.held()[this.field()!.name] != null : this.way() === 'days' && this.ago() ? +this.back() >= 1
    : this.way() === 'range' ? !!this.least().trim() && (this.cmp() !== 'between' || !!this.most().trim()) : !!(this.least().trim() || this.most().trim())));

  protected named(f: Field) { return this.prefix() + f.name; }

  protected choose(f: Field, of = this.object(), prefix = '') {
    this.field.set(f);
    this.of.set(of);
    this.prefix.set(prefix);
    this.picked.set([]);
    this.least.set('');
    this.most.set('');
    this.held.set({});
    this.ago.set(undefined);
    this.back.set('30');
    this.cmp.set('ge');
  }

  ngOnInit() {
    const f = this.editing(), b = this.beside();
    if (!f) return;
    const beside = !!b && f.field.startsWith(b.prefix), o = beside ? b!.object : this.object(), name = beside ? f.field.slice(b!.prefix.length) : f.field;
    const field = name === 'is_closed' ? o.fields.find(x => x.type === 'stage') : o.fields.find(x => x.name === name);
    if (!field) return;
    this.choose(field, o, beside ? b!.prefix : '');
    if (f.field === 'is_closed') return this.picked.set(this.choices().filter(c => (this.api.stage(c.value)?.category === 'open') === (truthy(f.value) !== (f.op === '='))).map(c => c.value));
    const v = f.value;
    if (f.op === 'in') this.picked.set(v);
    else if (this.way() === 'pick') this.picked.set([v]);
    else if (this.way() === 'lookup') this.held.set({ [field.name]: v, [field.name + '.name']: (f as Rec)['name'] });
    else if (this.way() === 'days' && daysBack(v)) { this.ago.set(f.op === '<' ? 'over' : 'within'); this.back.set(daysBack(v)!); }
    else if (this.way() === 'range') { this.cmp.set(({ '>': 'gt', '<': 'lt', '>=': 'ge', '<=': 'le', '=': 'eq' } as Record<string, Compare>)[f.op] ?? 'ge'); this.least.set(this.typed1(field, v)); }
    else if (f.op === '<=' || f.op === '<') this.most.set(this.typed1(field, v));
    else if (f.op !== 'blank' && f.op !== 'not_blank' && !(this.way() === 'days' && f.op === '=')) this.least.set(this.typed1(field, v));
  }

  private typed1(f: Field, v: any) { return typeof v !== 'number' ? String(v) : written(this.api.kind(f) === 'currency' ? this.api.fromMinor(v) : v); }

  protected tick(v: any) {
    this.picked.update(all => (all.includes(v) ? all.filter(x => x !== v) : [...all, v]));
  }

  protected apply() {
    if (!this.ready()) return;
    const f = this.field()!, kind = this.api.kind(f);
    const n = (text: string) => { const v = numberIn(text); return kind === 'currency' ? this.api.toMinor(v) : v; };
    switch (this.way()) {
      case 'pick': return this.add.emit([this.picked().length === 1 ? { field: this.named(f), op: f.type === 'multi_picklist' ? 'includes' : '=', value: this.picked()[0] } : { field: this.named(f), op: 'in', value: this.picked() }]);
      case 'range':
        if (this.cmp() === 'between') return this.add.emit([{ field: this.named(f), op: '>=', value: n(this.least()) }, { field: this.named(f), op: '<=', value: n(this.most()) }]);
        return this.add.emit([{ field: this.named(f), op: ({ gt: '>', lt: '<', ge: '>=', le: '<=', eq: '=' } as Record<string, string>)[this.cmp()], value: n(this.least()) }]);
      case 'days':
        if (this.ago()) return this.add.emit([{ field: this.named(f), op: this.ago() === 'over' ? '<' : '>=', value: `last_${Math.round(+this.back())}_days` }]);
        return this.add.emit([...(this.least() ? [{ field: this.named(f), op: '>=', value: this.least() }] : []), ...(this.most() ? [{ field: this.named(f), op: '<=', value: this.most() }] : [])]);
      case 'lookup': return this.add.emit([{ field: this.named(f), op: '=', value: this.held()[f.name], name: this.held()[f.name + '.name'] } as Filter]);
      default: return this.add.emit([{ field: this.named(f), op: 'contains', value: this.least().trim() }]);
    }
  }
}
