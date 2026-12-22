import { Component, computed, effect, inject, input, signal, untracked } from '@angular/core';
import { Api, Field, Rec, refusal } from '../api';
import { At, Definition, ReportsApi } from './api';
import { Glyph } from '../marks/marks';
import { ValueOf } from '../list/value';
import { t } from '../i18n';

@Component({
  selector: 'app-report-rows',
  imports: [Glyph, ValueOf],
  template: `
    @if (state() === 'loading' && !records().length) {
      <div role="status" [attr.aria-label]="t('common.loading', 'Loading')">@for (r of [0, 1, 2]; track r) {<div class="skel-r"><span class="skel" [style.width.%]="22 + r * 7"></span><span class="grow"></span><span class="skel" [style.width.px]="60"></span></div>}</div>
    } @else if (state() === 'failed') {
      <div class="state small" role="alert"><p>{{ said() }}</p><div class="state-a"><button type="button" class="btn sm" (click)="read()"><app-i m="refresh" [s]="16" />{{ t('common.try_again', 'Try again') }}</button></div></div>
    } @else if (!records().length) {
      <div class="state small"><p>{{ t('report.no_records', 'No records.') }}</p></div>
    } @else {
      <table class="rp-recs" [class.fit]="fit()">
        <thead><tr>@for (c of columns(); track c.name) {<th scope="col" [class.num]="c.num" [class.hide-phone]="!onPhone($index)">{{ c.label }}</th>}</tr></thead>
        <tbody>
          @for (r of records(); track r['id']) {
            <tr>@for (c of columns(); track c.name) {
              <td [class.num]="c.num" [class.hide-phone]="!onPhone($index)">
                @if (c.field) {<app-value [object]="c.own ? r['_object'] : c.object" [field]="c.field" [rec]="cell(r, c)" [plain]="!c.own || !api.object(r['_object'])" [long]="c.field.name === 'priority'" />} @else {{{ r[c.name] }}}
              </td>
            }</tr>
          }
        </tbody>
      </table>
      @if (next()) {<button type="button" class="ch-more" [disabled]="state() === 'loading'" (click)="read(next())">{{ t('report.show_more', 'Show more') }}<app-i m="opens" [s]="14" [b]="true" /></button>}
    }
  `,
})
export class ReportRows {
  protected readonly t = t;
  protected readonly api = inject(Api);
  private readonly reports = inject(ReportsApi);
  readonly def = input.required<Definition>();
  readonly of = input.required<number | Definition>();
  readonly lists = input.required<string>();
  readonly at = input('');
  readonly period = input<string>();
  readonly whose = input<string>();
  readonly limit = input(10);
  readonly fit = input(false);

  protected readonly state = signal<'loading' | 'ready' | 'failed'>('loading');
  protected readonly records = signal<Rec[]>([]);
  protected readonly next = signal<string | undefined>(undefined);
  protected readonly said = signal('');
  private asked = 0;

  protected readonly columns = computed(() => {
    const d = this.def(), lists = this.lists(), down = lists !== d.object;
    const at: ({ value: unknown } | null)[] = this.at() ? JSON.parse(this.at()) : [];
    const fixed = new Set([...(d.rows ?? []).map((b, i) => [b, at[i]] as const), [d.across, at[2]] as const].filter(([b, v]) => b && !b.by && v != null).map(([b]) => b!.field));
    const names = (d.columns?.length ? d.columns.filter(n => !n.startsWith('history.')) : (this.api.object(lists)?.views?.[0]?.columns ?? []).filter(n => !n.includes('.')).map(n => (down ? `${lists}.${n}` : n))).filter(n => !fixed.has(n));
    return names.slice(0, this.fit() ? 5 : 7).map(name => {
      const of = this.reports.field(d, name);
      const own = of ? of.object === lists && (down ? name.startsWith(lists + '.') : !name.includes('.')) : false;
      return { name, label: of?.label ?? name, field: of?.field, object: of?.object ?? lists, own, num: !!of && ['currency', 'number', 'percent'].includes(this.api.kind(of.field)) };
    });
  });

  private readonly figureAt = computed(() => {
    const cols = this.columns(), field = this.def().values?.find(v => v.field)?.field;
    const at = cols.findIndex(c => c.name === field);
    return at >= 0 ? at : cols.findIndex((c, i) => i > 0 && c.num);
  });
  protected onPhone(i: number) { return i === 0 || i === (this.figureAt() >= 0 ? this.figureAt() : 1); }

  constructor() {
    effect(() => {
      this.of();
      this.at();
      this.period();
      this.whose();
      untracked(() => this.read());
    });
  }

  protected cell(r: Rec, c: { name: string; own: boolean; field?: Field }): Rec {
    const out: Rec = { id: r['id'], _may: { change: false }, ...(c.own ? { stage_id: r['stage_id'], is_closed: r['is_closed'] } : {}) };
    for (const x of c.own ? this.columns().filter(k => k.own && k.field) : [c]) {
      const n = x.field!.name;
      Object.assign(out, { [n]: r[x.name], [n + '.name']: r[x.name + '.name'], [n + '.object']: r[x.name + '.object'] });
    }
    return out;
  }

  protected async read(after?: string) {
    const mine = ++this.asked, had = after ? this.records() : [];
    this.state.set('loading');
    if (!after) this.records.set([]);
    try {
      const page = await this.reports.rows(this.of(), this.at() ? (JSON.parse(this.at()) as At[]) : undefined, { after, limit: String(this.limit()), period: this.period(), whose: this.whose() });
      if (mine !== this.asked) return;
      this.records.set([...had, ...page.records]);
      this.next.set(page.next);
      this.state.set('ready');
    } catch (e) {
      if (mine !== this.asked) return;
      this.said.set(refusal(e).lines.map(l => l.text).join(' '));
      this.state.set('failed');
    }
  }
}
