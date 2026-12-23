import type { Vendor } from '../../base/import/vendors';
import { t } from '../../base/i18n';

export const zendesk: Vendor = {
  name: () => t('move.from.zendesk', 'Zendesk'),
  ways: [
    {
      make: () => t('pull.zd.make', 'Make the key in Zendesk'),
      steps: () => [t('pull.zd.step1', 'In Zendesk Admin Center, open Apps and integrations, then APIs, then OAuth clients.'), t('pull.zd.step2', 'Make a client while signed in as an admin: its secret shows once.'),
        t('pull.zd.step3', 'Copy its identifier and secret into the boxes below.')],
      note: () => t('pull.zd.note', '{app, upper} reads Zendesk as the admin who made the client.'),
      boxes: [
        { key: 'address', label: () => t('pull.zd.address', 'Zendesk address'), hint: 'acme.zendesk.com' },
        { key: 'client_id', label: () => t('pull.zd.id', 'Client identifier') },
        { key: 'secret', label: () => t('pull.zd.secret', 'Client secret'), secret: true },
      ],
      opens: { label: () => t('pull.zd.open', 'Open its OAuth clients'), at: a => {
        const host = a.includes('.') ? a : `${a}.zendesk.com`;
        return /^[a-z0-9-]+\.zendesk\.com$/.test(host) ? `https://${host}/admin/apps-integrations/apis/oauth-clients` : undefined;
      } },
      other: () => t('pull.zd.have_token', 'I have an API token'),
    },
    {
      make: () => t('pull.zd.token.make', 'Find your API token in Zendesk'),
      steps: () => [t('pull.zd.token.step1', 'In Zendesk Admin Center, open Apps and integrations, then APIs.'), t('pull.zd.token.step2', 'Copy your Zendesk address, the email of the admin who made the token, and the token into the boxes below.')],
      note: () => t('pull.zd.token.note', 'Zendesk no longer makes new API tokens; one made before works until April 30, 2027.'),
      boxes: [
        { key: 'address', label: () => t('pull.zd.address', 'Zendesk address'), hint: 'acme.zendesk.com' },
        { key: 'email', label: () => t('pull.zd.email', 'Admin’s email'), hint: 'you@acme.com' },
        { key: 'token', label: () => t('pull.zd.token', 'API token'), secret: true },
      ],
      other: () => t('pull.zd.use_oauth', 'Use an OAuth client instead'),
    },
  ],
  brings: [
    [() => t('pull.zd.orgs.theirs', 'Organizations'), () => t('pull.zd.orgs', 'Accounts; one that is already here from another system is shown for you to say so')],
    [() => t('pull.zd.users.theirs', 'End users'), () => t('pull.zd.users', 'Contacts, on their organization’s account')],
    [() => t('pull.zd.tickets.theirs', 'Tickets'), () => t('pull.zd.tickets', 'Cases, with their priority, type and tags; each status is matched to a status here, and a good or bad rating comes with its comment')],
    [() => t('pull.zd.comments.theirs', 'Comments'), () => t('pull.zd.comments', 'The case’s conversation: public replies as replies the customer saw, internal ones as notes')],
    [() => t('pull.zd.files.theirs', 'Attachments'), () => t('pull.zd.files', 'Files on the case; one larger than Company lets a file be is listed for you')],
    [() => t('pull.zd.articles.theirs', 'Help center articles'), () => t('pull.zd.articles', 'Knowledge articles')],
    [() => t('pull.zd.agents.theirs', 'Agents, admins'), () => t('pull.zd.agents', 'Owners, matched to people here by email')],
    [() => t('pull.zd.custom.theirs', 'Ticket, organization and user fields'), () => t('pull.zd.custom', 'Your own fields, made here as yours')],
  ],
  stays: () => t('pull.zd.stays', 'Help center categories and sections, chats and calls, and anything else not listed here.'),
  rebuild: () => t('pull.zd.rebuild', 'Macros, SLA policies, views, triggers, automations and ticket forms; and each group, to make as a team.'),
  reads: () => t('rebuild.reads_zd', 'triggers, automations, macros, SLA policies, views and ticket forms'),
  archived: {
    of: 'tickets', there: (n, active, archived) => t('move.pull.archived', '{n} ({active} active, {archived} archived)', { n, active, archived }),
    counted: n => t('move.part.archived', '{n} archived there, which Zendesk’s count leaves out', { n }),
  },
};
