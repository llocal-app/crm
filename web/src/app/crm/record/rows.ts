import type { Api, Rec } from '../../base/api';
import { called, when } from '../../base/format';
import { t } from '../../base/i18n';
import { add } from '../../base/parts';
import type { RelatedList } from '../../base/record/api';
import { List, sentence } from '../../base/record/kind';

const roles: Record<string, () => string> = {
  'decision maker': () => t('role.decides', 'Decides'), evaluator: () => t('role.evaluates', 'Evaluates'), 'economic buyer': () => t('role.pays', 'Pays'), influencer: () => t('role.influences', 'Influences'),
  'executive sponsor': () => t('role.sponsors', 'Sponsors'), 'business user': () => t('role.uses', 'Uses it'), 'technical buyer': () => t('role.checks', 'Checks the tech'),
};
export const does = (role: unknown) => roles[String(role).toLowerCase()]?.() ?? sentence(role);
export const role = (value: unknown) => ({ word: does(value), about: sentence(value) });

export function listed(l: RelatedList, list: List): List | undefined {
  if (['task', 'event', 'quote_line_item'].includes(l.object)) return undefined;
  if (l.object === 'opportunity_contact_role') return { ...list, label: t('about.people', 'People') };
  if (l.object === 'account_person') return { ...list, label: t('about.other_accounts', 'Other accounts') };
  if (l.object === 'opportunity_line_item') return { ...list, label: t('about.products', 'Products'), records: [...l.records].sort((a, b) => a['id'] - b['id']), sum: l.records.some(r => r['total'] != null) ? l.records.reduce((n, r) => n + (r['total'] ?? 0), 0) : undefined };
  return list;
}

const at = (object: string, r: Rec) => ['/o', object, r['id']];
const known = (api: Api, object: string, field: string, values: string[]) => (values ?? []).map(v => does(api.field(object, field)?.values?.find(o => o.value === v)?.label ?? v)).join(', ');

add('row', 'opportunity_contact_role', c => (c['opportunity_id'] != null
  ? { link: ['/o', 'opportunity', c['opportunity_id']], title: c['opportunity_id.name'], role: role(c['role']) }
  : { link: ['/o', 'contact', c['contact_id']], title: c['contact_id.name'], face: c['contact_id.name'], role: role(c['role']) }));
add('row', 'contact', c => {
  const name = c['name'], phone = c['phone'] || c['mobile'];
  return { link: at('contact', c), title: name, face: name, meta: c['title'], reach: [
    ...(c['email'] ? [{ href: `mailto:${c['email']}`, glyph: 'mail' as const, label: t('record.email', 'Email {name}', { name }), about: c['email'] }] : []),
    ...(phone ? [{ href: `tel:${phone}`, glyph: 'call' as const, label: t('record.call', 'Call {name}', { name }), about: phone }] : []),
  ] };
});
add('row', 'opportunity', (c, api) => ({
  link: at('opportunity', c), title: c['name'], stage: { n: api.dashes(c['stage_id']), word: c['stage_id.name'], day: c['close_date'] && when(c['close_date']) },
  end: c['amount'] != null ? api.money(c['amount']) : undefined, hidden: !!api.object('opportunity')?.hidden.includes('amount'),
}));
add('row', 'account_person', (c, api, l) => {
  const meta = known(api, 'account_person', 'roles', c['roles']);
  return l.field === 'account_id' ? { link: ['/o', 'contact', c['person_id']], title: c['person_id.name'], face: c['person_id.name'], meta } : { link: ['/o', 'account', c['account_id']], title: c['account_id.name'], tile: 'account', meta };
});
add('row', 'case', (c, api) => ({ link: at('case', c), title: c['subject'], meta: called(c['number']), status: { tone: api.tone(c['stage_id']), word: c['stage_id.name'] } }));
add('row', 'opportunity_line_item', (c, api) => ({ link: at('opportunity_line_item', c), title: c['name'], meta: c['quantity'] > 1 ? `${c['quantity']} × ${api.money(c['unit_price'])}` : undefined, end: api.money(c['total']) }));
add('row', 'quote', (c, api) => ({ link: at('quote', c), title: c['number'], meta: sentence(c['status']), end: c['total'] != null ? api.money(c['total']) : undefined }));
