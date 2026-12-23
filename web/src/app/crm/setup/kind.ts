import { computed, inject, resource } from '@angular/core';
import { Api } from '../../base/api';
import { t } from '../../base/i18n';
import { add } from '../../base/parts';
import type { SetupKind } from '../../base/setup/kind';
import { Support } from '../support';
import { CompanyQuotes } from './company';
import { PersonCases } from './person';
import { SalesTiles, SupportTiles } from './tiles';
import '../agent';
import '../flows/kind';
import '../same';

const needs: SetupKind['needs'] = pipes => {
  const api = inject(Api), desk = inject(Support);
  const mail = resource({ params: () => (api.object('case') ? true : undefined), loader: () => desk.mailboxes() });
  return computed(() => {
    if (!api.object('case')) return [];
    if (!mail.hasValue()) return undefined;
    const open = (pipes() ?? []).filter(p => p.object === 'case').flatMap(p => p.stages).some(s => s.open && !['closed', 'solved'].includes(s.category));
    return !open || mail.value().some(m => m.system !== 'standin' && m.is_active) ? [] : [{
      tone: 'off', glyph: 'mail', what: t('setup.need_mailbox', 'Support has no real mailbox'), detail: t('setup.need_mailbox_why', 'Replies stay inside this app: customers read them on their page.'),
      act: t('setup.need_mailbox_act', 'Connect a mailbox'), link: ['/connections'],
    }];
  });
};

add('setup', '*', {
  core: ['lead', 'contact', 'account', 'opportunity', 'case', 'campaign'],
  starts: { objects: 'opportunity', pipelines: 'opportunity', see: 'opportunity', in: 'lead', flow: 'lead', rules: 'contact', role: 'sales' },
  queues: { on: ['lead', 'case', 'task'], info: () => t('access.queues_about', 'A lead, a case or a task can wait with a team until someone takes it: each team that holds cases is a queue. Teams are made at llocal.') },
  shared: { name: 'person', on: ['lead', 'contact'], label: () => t('setup.people_shared', 'Leads and contacts') },
  hours: {
    info: () => t('company.hours_about', 'The default business hours: a case counts in them unless its team has hours of its own. Each set of hours keeps its own time zone and holidays.'),
    all: () => t('company.every_hours', 'Every set of hours'), link: '/setup/hours',
  },
  year: () => t('company.year_about', 'The month the company’s year starts in. Its quarters count from it: the forecast, Home’s “Won this quarter”, and every report’s and dashboard’s this quarter, last quarter and this year.'),
  home: ['agent', 'objects', 'flows', 'pipelines', 'access', 'storage', 'sales', 'same', 'company', 'support', 'audit', 'bin'],
  tiles: { sales: SalesTiles, support: SupportTiles },
  needs,
  company: CompanyQuotes,
  person: PersonCases,
  erase: { label: () => t('setup.page.erase', 'Erase a person'), why: () => t('setup.erase_why', 'For a privacy request'), link: ['/setup/erase'] },
  areas: {
    connection: { label: () => t('audit.part_connection', 'Connections'), glyph: 'web', where: () => t('audit.part_connection', 'Connections'), quiet: true },
    holiday: { label: () => t('audit.part_holiday', 'Holidays'), glyph: 'calendar', where: () => t('audit.part_holiday', 'Holidays'), link: ['/setup', 'company'], quiet: true },
    sla: { label: () => t('audit.part_sla', 'Response times'), glyph: 'promise', where: () => t('audit.part_sla', 'Response times'), link: ['/setup', 'promises'] },
    scoring: { label: () => t('setup.page.scoring', 'Lead scoring'), glyph: 'chart-bars', thing: () => t('setup.page.scoring', 'Lead scoring'), link: ['/setup', 'scoring'] },
    capture: { label: () => t('audit.part_capture', 'Activity capture') },
  },
  words: {
    warm: () => t('audit.warm', 'Warm from'), hot: () => t('audit.hot', 'Hot from'), rules: () => t('audit.rule', 'Rule'), tax_rate: () => t('audit.tax_rate', 'Tax rate'), quote_terms: () => t('audit.quote_terms', 'Quote terms'),
    first_reply_minutes: () => t('audit.first_reply', 'First reply within'), next_reply_minutes: () => t('audit.next_reply', 'Next reply within'), resolution_minutes: () => t('audit.resolution', 'Solved within'),
    warning_minutes: () => t('audit.warning', 'Warned before'), business_hours: () => t('audit.business_hours', 'In business hours'),
  },
});

add('stages', 'opportunity', {
  categories: [['open', () => t('pipelines.open', 'Open')], ['won', () => t('pipelines.won', 'Won')], ['lost', () => t('pipelines.lost', 'Lost')]],
  ends: ['won', 'lost'],
  done: 'won',
  fresh: () => ({
    first: { name: t('pipelines.first_deal', 'Prospecting'), category: 'open', probability: 10, forecast_category: 'pipeline' },
    middle: { category: 'open', probability: 50, forecast_category: 'pipeline' },
    last: [{ name: t('pipelines.won', 'Won'), category: 'won', probability: 100, forecast_category: 'closed' }, { name: t('pipelines.lost', 'Lost'), category: 'lost', probability: 0, forecast_category: 'omitted' }],
  }),
  odds: {
    title: () => t('route.forecast', 'Forecast'),
    bands: [['pipeline', () => t('pipelines.band_pipeline', 'Pipeline')], ['best_case', () => t('pipelines.band_best', 'Best case')], ['commit', () => t('pipelines.band_commit', 'Commit')], ['closed', () => t('pipelines.closed', 'Closed')], ['omitted', () => t('pipelines.band_omitted', 'Not forecast')]],
    no: () => t('pipelines.no_forecast', 'No forecast'),
    press: (stage, n) => t('pipelines.press_odds', 'How likely a deal in {stage} is won: {n}%. Press to change', { stage, n }),
    stalls: () => t('pipelines.stalls_label', 'Days quiet before a deal here stalls'),
    drops: (stage, n) => t('pipelines.drops_why', 'Less likely than {stage} before it ({n}%): a deal’s chance usually rises along the path', { stage, n }),
  },
});

add('stages', 'case', {
  categories: [['new', () => t('pipelines.new', 'New')], ['open', () => t('pipelines.open', 'Open')], ['pending', () => t('pipelines.pending', 'Pending')], ['on_hold', () => t('pipelines.on_hold', 'On hold')], ['solved', () => t('pipelines.solved', 'Solved')], ['closed', () => t('pipelines.closed', 'Closed')]],
  ends: ['solved', 'closed'],
  done: 'solved',
  fresh: () => ({ first: { name: t('pipelines.new', 'New'), category: 'new' }, middle: { category: 'open' }, last: [{ name: t('pipelines.solved', 'Solved'), category: 'solved' }, { name: t('pipelines.closed', 'Closed'), category: 'closed' }] }),
});
