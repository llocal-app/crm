import type { Vendor } from '../../base/import/vendors';
import { t } from '../../base/i18n';

export const hubspot: Vendor = {
  name: () => t('move.from.hubspot', 'HubSpot'),
  ways: [
    {
      make: () => t('pull.hs.make', 'Make the key in HubSpot'),
      steps: () => [t('pull.hs.step1', 'In HubSpot, open Settings, then Integrations, then Service Keys.'),
        t('pull.hs.step2', 'Give it read scopes for contacts, companies, deals, tickets, owners, products, line items, quotes, lists, schemas and sales email.'), t('pull.hs.step3', 'Copy the key into the box below.')],
      note: () => t('pull.hs.note', 'A legacy private app’s token works too.'),
      boxes: [{ key: 'token', label: () => t('pull.hs.key', 'Service key'), secret: true }],
    },
  ],
  brings: [
    [() => t('pull.hs.companies.theirs', 'Companies'), () => t('pull.hs.companies', 'Accounts')],
    [() => t('pull.hs.contacts.theirs', 'Contacts'), () => t('pull.hs.contacts', 'Contacts, on their company’s account; one whose lifecycle stage is before Opportunity becomes a lead')],
    [() => t('pull.hs.deals.theirs', 'Deals'), () => t('pull.hs.deals', 'Opportunities, on their company’s account; each deal stage is matched to a stage here')],
    [() => t('pull.hs.tickets.theirs', 'Tickets'), () => t('pull.hs.tickets', 'Cases; each status is matched to a status here')],
    [() => t('pull.hs.products.theirs', 'Products, Line items, Quotes'), () => t('pull.hs.products', 'Products, an opportunity’s lines, and quotes')],
    [() => t('pull.hs.tasks.theirs', 'Tasks'), () => t('pull.hs.tasks', 'Tasks, on the records they are about')],
    [() => t('pull.hs.timeline.theirs', 'Notes, Calls, Emails, Meetings'), () => t('pull.hs.timeline', 'On each record’s timeline, with the files attached to them, each up to what Company lets a file be')],
    [() => t('pull.hs.owners.theirs', 'Owners'), () => t('pull.hs.owners', 'Owners, matched to people here by email')],
    [() => t('pull.hs.custom.theirs', 'Custom objects, custom properties'), () => t('pull.hs.custom', 'Your own objects and properties, made here as yours')],
  ],
  stays: () => t('pull.hs.stays', 'Workflows, sequences, forms, marketing email, reports and dashboards, and anything else not listed here.'),
  rebuild: () => t('pull.hs.rebuild', 'Lists, as views.'),
  reads: () => t('rebuild.reads_hs', 'workflows, sequences, forms, reports and dashboards'),
};
