import type { Vendor } from '../../base/import/vendors';
import { parts, t } from '../../base/i18n';

export const salesforce: Vendor = {
  name: () => t('move.from.salesforce', 'Salesforce'),
  ways: [
    {
      make: () => t('pull.sf.make', 'Make the key in Salesforce'),
      steps: () => [t('pull.sf.step1', 'In Salesforce Setup, open External Client App Manager, then New External Client App.'), t('pull.sf.step2', 'Enable OAuth and turn on the client credentials flow.'),
        t('pull.sf.step3', 'Name a run-as user who can read everything you move.'), t('pull.sf.step4', 'Copy its Consumer key and Consumer secret into the boxes below.')],
      note: () => t('pull.sf.note', 'Enterprise, Unlimited and Developer Edition have the API; Professional only with its API add-on.'),
      boxes: [
        { key: 'address', label: () => t('pull.sf.domain', 'My Domain'), hint: 'acme.my.salesforce.com', tip: () => t('pull.sf.domain.tip', 'Setup, then My Domain. It ends in .my.salesforce.com.') },
        { key: 'client_id', label: () => t('pull.sf.key', 'Consumer key'), secret: true },
        { key: 'secret', label: () => t('pull.sf.secret', 'Consumer secret'), secret: true },
      ],
      opens: { label: () => t('pull.sf.open', 'Open its Setup'), at: a => (/^[a-z0-9-]+(\.[a-z0-9-]+)*\.my\.salesforce\.com$/.test(a) ? `https://${a}/lightning/setup/SetupOneHome/home` : undefined) },
    },
  ],
  brings: [
    [() => t('pull.sf.people.theirs', 'Account, Contact, Lead'), () => t('pull.sf.people', 'Accounts, contacts and leads; a converted lead joined to what it became')],
    [() => t('pull.sf.deals.theirs', 'Opportunity'), () => t('pull.sf.deals', 'Opportunities, with their contact roles and products; each stage is matched to a stage here, and you pick where one has no match')],
    [() => t('pull.sf.products.theirs', 'Product2, Pricebook2, PricebookEntry'), () => t('pull.sf.products', 'Products and price books')],
    [() => t('pull.sf.quotes.theirs', 'Quote, QuoteLineItem'), () => t('pull.sf.quotes', 'Quotes and their lines')],
    [() => t('pull.sf.campaigns.theirs', 'Campaign, CampaignMember'), () => t('pull.sf.campaigns', 'Campaigns and their members')],
    [() => t('pull.sf.cases.theirs', 'Case, CaseComment'), () => t('pull.sf.cases', 'Cases, with their comments; each status is matched to a status here')],
    [() => t('pull.sf.timeline.theirs', 'Task, Event, EmailMessage, Note'), () => t('pull.sf.timeline', 'Calls, meetings, mail and notes, on each record’s timeline')],
    [() => t('pull.sf.files.theirs', 'ContentVersion'), () => t('pull.sf.files', 'Files, on the records they hang on; one larger than Company lets a file be is listed for you')],
    [() => t('pull.sf.owners.theirs', 'User'), () => t('pull.sf.owners', 'Owners, matched to people here by email; someone not here yet keeps their records until they join')],
    [() => t('pull.sf.custom.theirs', 'Custom objects and fields (__c)'), () => t('pull.sf.custom', 'Your own objects and fields, made here as yours')],
  ],
  stays: () => t('pull.sf.stays', 'Field history is not moved; nor are Chatter posts, old-style attachments, or anything else not listed here.'),
  rebuild: () => t('pull.sf.rebuild', 'Validation rules, flows and Process Builder, approval processes, list views, reports and dashboards.'),
  reads: () => t('rebuild.reads_sf', 'flows, rules, approvals, email templates, reports and dashboards'),
  file: {
    name: () => t('move.takes.export', 'Salesforce’s Data Export'), what: () => t('move.takes.export.what', 'the .zip of CSV files, as Salesforce makes it'),
    ask: () => t('pull.sf.no_api.q', 'No API?'), how: q => parts('pull.sf.no_api', '{q} In Salesforce Setup, open Data Export: it makes a zip of CSV files. Drop it on Import as it is, your own fields and all.', { q }), go: () => t('pull.sf.no_api.go', 'Drop its Data Export'),
    whose: () => t('move.whose', 'This file doesn’t say which Salesforce it is from'), which: () => t('move.whose.ask', 'Which Salesforce this file is from'), another: () => t('move.whose.own', 'Another Salesforce: its ids match nothing here'),
  },
};
