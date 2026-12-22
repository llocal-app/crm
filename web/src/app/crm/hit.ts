import { Component, inject, input, resource } from '@angular/core';
import { Api, Rec } from '../base/api';
import { t } from '../base/i18n';
import { Tile } from '../base/marks/marks';
import { add } from '../base/parts';
import { SalesApi } from '../sales-api';

@Component({
  selector: 'app-account-hit',
  imports: [Tile],
  host: { style: 'display:contents' },
  template: `@if (sums.value(); as m) {<p class="th-s">@if (m.open != null) {<span><app-tile object="opportunity" size="xs" />{{ t('search.open_deals', '{amount} open', { amount: api.money(m.open) }) }}</span>}@if (m.cases) {<span><app-tile object="case" size="xs" />{{ t('search.open_cases', '{n, plural, one {# open case} other {# open cases}}', { n: m.cases }) }}</span>}</p>}`,
})
class AccountHit {
  readonly rec = input.required<Rec>();
  protected readonly api = inject(Api);
  private readonly sales = inject(SalesApi);
  protected readonly t = t;
  protected readonly sums = resource({
    params: () => this.rec()['id'] as number,
    loader: async ({ params }) => {
      const { hidden, opportunities, cases } = await this.sales.account(params);
      return { open: hidden.includes('amount') || !opportunities?.count ? undefined : opportunities.sums?.['amount'], cases: cases?.count ?? 0 };
    },
  });
}

add('hit', 'account', AccountHit);
