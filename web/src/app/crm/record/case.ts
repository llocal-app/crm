import type { RelatedList } from '../../base/record/api';
import { t } from '../../base/i18n';
import { AboutKind, List } from '../../base/record/kind';
import type { AccountSummary } from '../../sales-api';
import { does, listed } from './rows';

export class CaseAbout extends AboutKind {
  constructor(page: AboutKind['page'], private readonly account: () => AccountSummary | undefined) { super(page); }
  override word(value: unknown) { return does(value); }
  override list(l: RelatedList) { return listed(l, super.list(l)!); }
  override lists(related: RelatedList[]): List[] {
    const a = this.account(), l = a?.opportunities;
    return [...(l?.records.length ? [{ key: 'opportunity', object: 'opportunity', field: 'account_id', label: t('about.open_of', 'Open {plural, lower}', { plural: this.api.object('opportunity')?.plural_label ?? '' }), count: l.count, records: l.records.slice(0, 5), all: true, of: a!.account }] : []), ...super.lists(related)];
  }
}
