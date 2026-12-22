import { Component, computed, inject, input } from '@angular/core';
import { Api, Rec } from '../api';
import { num } from '../format';
import { t } from '../i18n';
import { Glyph } from '../marks/marks';
import { ValueOf } from '../list/value';

export interface Shortlist { object: string; view?: number; name?: string; scope: string; columns: string[]; records: Rec[]; count: number }

@Component({
  selector: 'app-shortlist',
  imports: [Glyph, ValueOf],
  template: `
    @let d = data();
    @if (!d.records.length) {<p class="gd-none"><app-i m="done" [s]="16" [b]="true" />{{ t('list.none_yet', 'No {plural, lower} yet', { plural: o()?.plural_label ?? '' }) }}</p>}
    @else {
      <table class="gd-list" [attr.aria-label]="o()?.plural_label">
        <tbody>@for (r of d.records; track r['id']) {<tr>@for (f of columns(); track f.name) {<td [class.num]="right(f)" [class.hide-phone]="$index > 1"><app-value [object]="d.object" [field]="f" [rec]="r" /></td>}</tr>}</tbody>
      </table>
      @if (d.count > d.records.length) {<p class="meta gd-more">{{ t('chart.more', '{n, number} more', { n: d.count - d.records.length }) }}</p>}
    }
  `,
})
export class ShortlistBody {
  readonly data = input.required<Shortlist>();
  readonly width = input(1);
  protected readonly t = t;
  protected readonly num = num;
  private readonly api = inject(Api);
  protected readonly o = computed(() => this.api.object(this.data().object));
  protected readonly columns = computed(() => {
    const fields = this.data().columns.flatMap(n => this.o()?.fields.filter(f => f.name === n) ?? []), named = fields.find(f => f.is_name), stage = fields.find(f => f.type === 'stage');
    const mine = this.data().scope === 'mine', rest = fields.filter(f => f !== named && f !== stage && !(mine && f.name === 'owner_id') && f.type !== 'long_text');
    return [named, stage, ...rest].filter(f => !!f).slice(0, [2, 2, 3, 4, 6][this.width()]);
  });
  protected right(f: { type: string }) { return ['currency', 'number', 'percent', 'decimal'].includes(this.api.kind(f as any)); }
}
