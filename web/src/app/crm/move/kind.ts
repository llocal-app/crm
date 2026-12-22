import { t } from '../../base/i18n';
import { add } from '../../base/parts';
import { hubspot } from './hubspot';
import { salesforce } from './salesforce';
import { zendesk } from './zendesk';

add('move', '*', {
  vendors: { salesforce, hubspot, zendesk },
  open: n => t('move.pipeline.deals', '{n, plural, one {# deal} other {# deals}}', { n }),
  joined: () => t('move.joined.info', 'Two rows with one email are one person here, a lead converted there joins the contact it became, and an account you said is the same takes what it lacks. Nothing is lost: the row’s id there stays on the record it joined.'),
  parts: { score_rule: ['rules', () => t('move.setup.score_rule', 'Scoring rules')], sla_policy: ['promise', () => t('move.setup.sla', 'Response times')], macro: ['reply', () => t('move.setup.macro', 'Saved replies')] },
  same: {
    title: () => t('move.same', 'Same accounts'),
    info: () => t('move.same.info', 'Found by an id one system holds of the other, then by web domain, then by name. People are one by their email.'),
    what: () => t('move.same.what_default', 'These are accounts another system brought already, each taken as the same: this system’s cases and people go on the account here, which keeps what it has and fills what it lacks. Press Another for one that isn’t.'),
    line: (n, from) => t('move.same.line', '{n, plural, one {# account is one already here from {from}: it is joined, not made again.} other {# accounts are ones already here from {from}: each is joined, not made again.}}', { n, from }),
    is: (name, here) => t('move.same.is', 'Is {name} the same account as {here}?', { name, here }),
    isnt: name => t('move.same.no_is', 'No, {name} is another account', { name }),
  },
});
