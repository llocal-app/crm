import { At } from '../base/agent/line';
import { vendor } from '../base/import/vendors';
import { t } from '../base/i18n';
import { add } from '../base/parts';
import { systemName } from '../mail-api';
import { prospectLine } from '../prospecting-api';
import './move/kind';

const connects = (system: string, skill: string) => (at: At) => t('agent.line.connect', 'Use the skill at {skill} to connect {system} to the {app} at {crm}.', { skill: at.skill(skill), system: systemName(system), crm: at.crm });
const moves = (from: string, skill: string) => (at: At) => t('agent.line.move', 'Use the skill at {skill} to move us from {system} into the {app} at {crm}.', { skill: at.skill(skill), system: vendor(from)!.name(), crm: at.crm });
export const enrichLine = (at: At) => t('agent.line.enrich', 'Use the skill at {skill} to fill in the empty company fields of our accounts and leads in the {app} at {crm}, from public pages.', { skill: at.skill('crm-enrich-companies'), crm: at.crm });

const connections = '/setup/connections', systems = ['google', 'microsoft', 'imap', 'slack', 'zoom', 'teams'];

add('agent', '*', {
  first: 'crm-agent-setup',
  steps: {
    data: { glyph: 'records', name: () => t('agent.step.data', 'Bring your data'), link: '/setup/import', keyless: true },
    mail: { glyph: 'mail', name: () => t('agent.step.mail', 'Email and calendar'), link: connections },
    chat: { glyph: 'chat', name: () => t('agent.step.chat', 'Slack or Teams'), link: connections },
    zoom: { glyph: 'meeting', name: () => t('agent.step.zoom', 'Zoom'), link: connections, query: { guide: 'zoom' } },
  },
  lines: {
    google: connects('google', 'crm-connect-google'), microsoft: connects('microsoft', 'crm-connect-microsoft'), slack: connects('slack', 'crm-connect-slack'), zoom: connects('zoom', 'crm-connect-zoom'), teams: connects('teams', 'crm-connect-microsoft'),
    salesforce: moves('salesforce', 'crm-migrate-salesforce'), hubspot: moves('hubspot', 'crm-migrate-hubspot'), zendesk: moves('zendesk', 'crm-migrate-zendesk'),
    data: at => t('agent.line.data', 'Use the skills at {skills} to move our records into the {app} at {crm}. Ask me where they are now.', { skills: at.skills, crm: at.crm }),
    mail: at => t('agent.line.mail', 'Use the skill crm-connect-google or crm-connect-microsoft at {skills} to connect our email and calendar to the {app} at {crm}. Ask me which we use.', { skills: at.skills, crm: at.crm }),
    chat: at => t('agent.line.chat', 'Use the skill crm-connect-slack, or crm-connect-microsoft for Teams, at {skills} to connect our team chat to the {app} at {crm}. Ask me which we use.', { skills: at.skills, crm: at.crm }),
    team: at => t('agent.line.team', 'Use the skill at {skill} to invite our team to the {app} at {crm}, each with their role.', { skill: at.skill('crm-agent-setup'), crm: at.crm }),
    sheet: at => t('agent.line.sheet', 'Use the skill at {skill} to bring a spreadsheet into the {app} at {crm}.', { skill: at.skill('crm-import-spreadsheet'), crm: at.crm }),
    rebuild: at => t('agent.line.rebuild', 'Use the skill at {skill} to rebuild in the {app} at {crm} what our old system did that didn’t move as records: its workflows, sequences, templates, forms, reports and dashboards.', { skill: at.skill('crm-rebuild-automations'), crm: at.crm }),
    cases: at => t('agent.line.cases', 'Go through my open cases in the {app} at {crm}, most urgent first: read each one, draft a reply from our saved replies and articles, and show me before anything goes to a customer. Start with the skill at {skill}.', { crm: at.crm, skill: at.skill('crm-agent-setup') }),
    enrich: enrichLine,
    prospect: at => prospectLine(at.crm, at.skills),
  },
  by: source => (systems.includes(source) ? systemName(source) : undefined),
  jobs: [
    {
      line: 'enrich', glyph: 'company', title: () => t('agent.enrich', 'Fill in company data'), what: () => t('agent.enrich_line', 'Blank fields of accounts and leads, from public pages'),
      info: () => t('agent.enrich_info', 'Your agent finds each company on the web by its website or email domain, and fills only blank fields: website, industry, employees, phone, address, a short description. A company it can’t be sure of is skipped, nothing about people is looked up, and each value is noted on the record with its pages and can be undone there. For one record, use its menu.'),
      page: { link: '/company-data', glyph: 'history', name: () => t('agent.enrich_runs', 'What it filled') },
    },
    {
      line: 'prospect', glyph: 'send', title: () => t('agent.prospect', 'Prospecting'), what: () => t('agent.prospect_line', 'Your agent researches your leads and drafts emails you send'),
      info: () => t('agent.prospect_info', 'Each rep’s agent takes their leads and contacts worth writing to now (a reply waiting, a form, a booking, a quote looked at, a stalled deal), researches each company from public pages and the person only by their role, and leaves a short email in your playbook’s voice on the rep’s Prospecting page. Nothing is sent until the rep sends it.'),
      page: { link: '/setup/prospecting', name: () => t('agent.prospect_playbook', 'The playbook it writes from') },
    },
    { line: 'cases', glyph: 'case', title: () => t('agent.cases', 'Answering cases'), what: () => t('agent.cases_line', 'Your agent reads your open cases and drafts replies you approve') },
  ],
});
