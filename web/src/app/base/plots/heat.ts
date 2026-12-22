import { Component, computed } from '@angular/core';
import { Cell, Key, none } from '../reports/api';
import { num } from '../format';
import { t } from '../i18n';
import { Plot } from './plot';

@Component({
  selector: 'app-heat',
  template: `
    @let a = answer();
    <div class="heat"><table>
      <thead><tr><td></td>@for (c of a.columns; track $index) {<th scope="col">{{ column(c) }}</th>}@if (adds()) {<th scope="col" class="sum">{{ t('chart.total', 'Total') }}</th>}</tr></thead>
      <tbody>
        @for (r of rows(); track $index) {
          <tr><th scope="row" [class.nil]="r.value == null">{{ named(r) }}</th>
            @for (c of r.cells; track $index) {<td>@if (c?.count) {<button type="button" [class.deep]="heat(c) > .95" [style.--heat]="heat(c)" [attr.aria-label]="named(r) + ', ' + column(a.columns![$index]) + ': ' + fig(c)" (click)="open(r, $index, c)">{{ fig(c) }}</button>} @else {<i></i>}</td>}
            @if (adds()) {<td class="sum"><button type="button" [attr.aria-label]="named(r) + ': ' + fig(r)" (click)="pick([{ value: r.value }], named(r), r)">{{ fig(r) }}</button></td>}</tr>
        }
      </tbody>
    </table></div>
    @if (a.rows.length > rows().length) {<p class="meta heat-more">{{ t('chart.more', '{n, number} more', { n: a.rows.length - rows().length }) }}</p>}
  `,
})
export class Heat extends Plot {
  protected readonly rows = computed(() => this.answer().rows.slice(0, this.compact() ? 6 * this.tall() : 60));
  protected readonly adds = computed(() => !this.answer().values.length || ['count', 'sum'].includes(this.answer().values[0].fn));
  private value(c: Cell | null | undefined) { return !c ? 0 : this.answer().values.length ? Number(c.values[0]) || 0 : c.count; }
  private readonly most = computed(() => Math.max(1e-9, ...this.answer().rows.flatMap(r => (r.cells ?? []).map(c => this.value(c)))));
  protected heat(c: Cell | null) { return Math.round((this.value(c) / this.most()) * 100) / 100; }
  protected fig(c: Cell | null) { return this.answer().values.length ? this.say(this.value(c)) : num(this.value(c)); }
  protected column(k: Key) { return k.value == null ? none() : this.reports.group(k, this.answer().across); }
  protected open(r: Key & Cell, i: number, c: Cell | null) { const k = this.answer().columns![i]; this.pick([{ value: r.value }, null, { value: k.value }], `${this.named(r)} · ${this.column(k)}`, c); }
}
