import { Component, computed, inject, input, signal } from '@angular/core';
import { Api } from '../../base/api';
import { daysTo, fullDay, until, when } from '../../base/format';
import { t } from '../../base/i18n';
import { Glyph } from '../../base/marks/marks';
import type { RelatedList } from '../../base/record/api';
import { Act, Doing, List } from '../../base/record/kind';
import { Lines } from '../lines';
import { QuoteLifeOf } from '../quote-life';
import { Sold } from './sold';

@Component({
  selector: 'app-quote-day',
  imports: [Glyph],
  host: { style: 'display:contents' },
  template: `
    @if (day(); as d) {
      @if (d.late) {<span class="fx ql-ran" [title]="d.label"><app-i m="date" [s]="16" />{{ t('record.quote_expired', 'Expired {day}', { day: fullDay(d.on) }) }}</span>}
      @else {<span class="fx" [title]="d.label"><app-i m="date" [s]="16" /><span class="meta">{{ t('record.good_until', 'Good until') }}</span>{{ when(d.on) }}@if (until(d.on); as left) {<span class="meta">{{ left }}</span>}</span>}
    }
  `,
})
class Day {
  readonly kind = input.required<Quote>();
  private readonly api = inject(Api);
  protected readonly t = t;
  protected readonly when = when;
  protected readonly until = until;
  protected readonly fullDay = fullDay;
  protected readonly day = computed(() => {
    const r = this.kind().page.rec()!, on = r['expiration_date'] as string | null;
    return on && { on, label: this.api.field('quote', 'expiration_date')?.label, late: daysTo(on) < 0 && (!this.api.closed('quote', r) || String(r['status']).toLowerCase() === 'expired') };
  });
}

export class Quote extends Sold {
  override readonly day = Day;
  override readonly under = QuoteLifeOf;
  readonly act = signal<Act | undefined>(undefined);

  override quiet() { return { fields: [], text: '' }; }
  override known() { return ['status', 'tax', 'shipping', 'terms', 'phone']; }
  override also(acts: Act[]) {
    const act = this.act();
    return act ? [...acts, { ...act, filled: act.filled && !acts.some(a => a.filled) }] : acts;
  }
  override beside(): Doing[] { return [{ glyph: 'export', word: t('record.print_quote', 'Print or save as PDF'), href: `/api/quotes/${this.page.rec()!['id']}/page` }]; }
  override menu(): Doing[] { return this.beside().map(d => ({ ...d, at: 'first', phone: true })); }
  override lists(related: RelatedList[]): List[] { return [{ key: 'lines', object: 'quote_line_item', field: 'quote_id', label: '', count: 0, records: [], part: Lines }, ...super.lists(related)]; }
}
