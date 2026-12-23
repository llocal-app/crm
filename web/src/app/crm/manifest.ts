import type { Api } from '../base/api';
import type { Manifest } from '../base/manifest';
import { t } from '../base/i18n';
import { glyphs } from './glyphs';

const writes = { when: (api: Api) => !!(api.object('lead')?.may.create || api.object('contact')?.may.create) };

export const crm: Manifest = {
  id: 'crm',
  name: 'llocal CRM',
  noun: () => t('app.name', 'the CRM'),
  mark: 'crm',
  glyphs,
  words: { pl: () => import('../../../../i18n/pl.json') },
  apps: {
    sales: { label: () => t('app.sales', 'Sales'), dock: ['lead', 'opportunity', 'task'] },
    service: { label: () => t('app.service', 'Service'), dock: ['case', 'article', 'contact'], leads: 'case' },
  },
  objects: {
    lead: { glyph: 'lead', hue: 50, person: true, path: { field: 'status', at: 'converted_at', won: () => t('lead.converted', 'Converted'), lost: { value: 'unqualified', reason: 'unqualified_reason', word: () => t('lead.unqualified', 'Unqualified'), act: () => t('record.unqualified', 'Mark unqualified'), form: () => t('lead.unqualify', 'Mark this lead unqualified'), ask: name => t('lead.unqualify_name', 'Mark {name} unqualified', { name }) } } },
    contact: { glyph: 'person', hue: 322, person: true },
    account: { glyph: 'company', hue: 222 },
    opportunity: { glyph: 'opp', hue: 285, total: { field: 'amount', glyph: 'product', why: () => t('form.from_products', 'The total of its products. Change them to change it.') } },
    case: { glyph: 'case', hue: 355, intake: { origin: 'phone' } },
    campaign: { glyph: 'campaign', hue: 198 },
    task: { glyph: 'task', page: ['/tasks'], bare: true },
    event: { glyph: 'event', page: ['/calendar'], label: () => t('shell.calendar', 'Calendar') },
    article: { glyph: 'knowledge', label: () => t('shell.knowledge', 'Knowledge') },
    product: { glyph: 'product' },
    opportunity_line_item: { glyph: 'product' },
    quote: { glyph: 'doc', exact: true },
    quote_line_item: { exact: true },
    price_book: { glyph: 'doc' },
    business_hours: { glyph: 'date' },
  },
  tones: { on_hold: 'hold' },
  brings: { contact_id: 'account_id', email: 'account_id' },
  more: [
    { label: () => t('shell.forecast', 'Forecast'), link: ['/forecast'], glyph: 'forecast', when: api => !!api.object('opportunity') },
    'duplicates', 'event', 'campaign', 'product', 'price_book',
    { label: () => t('unfiled.title', 'From outside'), link: ['/unfiled'], glyph: 'mail', ...writes },
    { label: () => t('shell.prospecting', 'Prospecting'), link: ['/prospecting'], ...writes },
    { label: () => t('shell.sequences', 'Sequences'), link: ['/sequences'], glyph: 'sequence', ...writes },
    { label: () => t('shell.templates', 'Templates'), link: ['/templates'], glyph: 'saved', ...writes },
    { label: () => t('shell.booking', 'Booking pages'), link: ['/booking'], glyph: 'booking', ...writes },
  ],
  mine: [{ label: () => t('shell.my_mailbox', 'My mailbox'), link: ['/connections'], query: { connect: 1 } }],
  setup: [
    'objects', 'flows', 'pipelines', 'access', ['connections', () => t('setup.page.connections', 'Connections')], 'import', 'people', 'company',
    'api', ['capture', () => t('setup.page.capture', 'Activity capture')], 'storage', 'audit', ['scoring', () => t('setup.page.scoring', 'Lead scoring')],
    ['prospecting', () => t('setup.page.prospecting', 'Prospecting')], 'duplicates', 'forms', ['promises', () => t('setup.page.promises', 'Response times')],
    ['hours', () => t('setup.page.hours', 'Business hours')], ['mail', () => t('setup.page.mail', 'Support mail')], ['skills', () => t('setup.page.skills', 'Skills')],
    'export', 'about',
  ],
  setupRoutes: () => import('./setup/routes').then(m => m.routes),
  parts: {
    launch: () => import('./commands'),
    list: () => import('./list'),
    record: () => import('./record/kinds'),
    search: () => import('./hit'),
    bell: () => import('./notices'),
    same: () => import('./same'),
    report: () => import('./reports'),
    setup: () => import('./setup/kind'),
  },
};
