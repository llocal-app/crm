import { t } from '../base/i18n';
import { add } from '../base/parts';
import type { SameKind } from '../base/same/api';

const kind: SameKind = {
  shown: ['email', 'phone', 'mobile', 'account_id', 'company', 'title', 'website', 'billing_city', 'city', 'industry', 'type', 'status'],
  company: { account: 'name', lead: 'company' },
  work: () => t('same.why_work', 'At the account’s own domain'),
  workIn: () => t('same.rather_work', 'at the account’s own domain'),
  merges: {
    on: ['lead', 'contact'],
    tip: () => t('same.does_merge_tip', 'The two become one at once, kept from the older. Only a lead’s or a contact’s address is sure enough. Undo stays for 30 days.'),
    only: () => t('same.merge_only', 'Only an email, on a lead or a contact, merges by itself'),
    why: () => t('same.merge_why', 'Only a lead’s or a contact’s email, on its own, is sure enough to merge by itself.'),
  },
};
add('same', '*', kind);
