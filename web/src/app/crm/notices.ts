import type { Notice } from '../base/api';
import { dayTime, daysTo } from '../base/format';
import { parts, slot, t } from '../base/i18n';
import { add } from '../base/parts';

const both = { actor: slot('actor'), record: slot('record') };
const booking = (n: Notice) => JSON.parse(n.body!) as { did: string; page: string; at: string; was?: string };

const late = (n: Notice) => !!n.due_date && daysTo(n.due_date) < 0;

add('notice', 'task_due', { glyph: 'date', late, line: n => parts('bell.task_due', '{late, select, yes {{record} is late} other {{record} is due}}', { ...both, late: late(n) ? 'yes' : 'no' }) });
add('notice', 'booking', {
  glyph: 'event',
  line: n => parts('bell.booking', '{did, select, moved {{by, select, yes {{actor} moved {page} with {record}} other {{record} moved {page}}}} cancelled {{by, select, yes {{actor} cancelled {page} with {record}} other {{record} cancelled {page}}}} other {{by, select, yes {{actor} booked {page} with {record}} other {{record} booked {page}}}}}',
    { ...both, ...booking(n), by: n['actor_id.name'] ? 'yes' : 'no' }),
  under: n => {
    const { did, at, was } = booking(n);
    return { gone: did === 'cancelled', text: was ? t('bell.booking_moved', 'From {was} to {at}', { was: dayTime(was), at: dayTime(at) }) : dayTime(at) };
  },
});
add('notice', 'wrote', { glyph: 'mail', line: () => parts('bell.wrote', '{record} wrote to you', both), under: n => (n.body ? { text: n.body } : undefined) });
add('notice', 'same_issue', { glyph: 'link', line: () => parts('bell.same_issue', 'The issue for {record} was closed as the same as another', both), under: n => (typeof n.says === 'string' ? { text: n.says } : undefined) });
add('notice', 'mailbox', { glyph: 'mail', line: n => parts('bell.mailbox', '{address} must be connected again', { address: n.body ?? '' }), opens: { link: ['/connections'] } });
add('notice', 'passwords_off', { glyph: 'mail', line: n => parts('bell.passwords_off', 'An Admin switched mailboxes by password off: {address} stopped', { address: n.body ?? '' }), opens: { link: ['/connections'] } });
add('notice', 'from_another', { glyph: 'mail', line: n => parts('bell.from_another', 'Gmail puts another address in place of {address}', { address: n.body ?? '' }), opens: { link: ['/connections'] } });
add('notice', 'unsent', { glyph: 'mail', line: n => parts('bell.unsent', '{on, select, yes {Your letter to {record} was not sent} other {A letter of yours was not sent}}', { ...both, on: n.record_id ? 'yes' : 'no' }), under: n => (n.body ? { text: n.body } : undefined) });
const stranger = (n: Notice) => JSON.parse(n.body!) as { who: string; subject: string };
add('notice', 'stranger', { glyph: 'mail', line: n => parts('bell.stranger', '{who} wrote to you, from outside', { who: stranger(n).who }), under: n => ({ text: stranger(n).subject }), opens: { link: ['/unfiled'] } });
add('notice', 'quote', { glyph: 'doc', line: n => parts('bell.quote', '{answer, select, accepted {The customer accepted {record}} declined {The customer declined {record}} other {The customer asked about {record}}}', { ...both, answer: n.body ?? '' }) });
add('notice', 'sla_warning', { line: () => parts('bell.sla_warning', 'Close to its promise: {record}', both) });
add('notice', 'sla_breach', { line: () => parts('bell.sla_breach', 'Missed its promise: {record}', both) });
add('notice', 'mail_asked', {
  line: n => (n.body === 'chat' ? parts('bell.chat_asked', '{actor} asks for Slack, Teams or Zoom', both) : parts('bell.mail_asked', '{actor} asks for mail to be set up', both)),
  opens: { link: ['/setup/connections'] },
});
