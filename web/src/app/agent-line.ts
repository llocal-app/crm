import { Component, Service, inject, input, signal } from '@angular/core';
import { refusal } from './api';
import { Glyph, Meaning } from './crm/marks';
import { t } from './i18n';
import { systemName } from './mail-api';
import { AgentSetup, AgentStep, SetupApi } from './setup-api';
import { vendorName } from './setup-move-track';
import { Toasts } from './ui';
import { prospectLine } from './prospecting-api';

/** What a line handed to an agent asks it to do: the whole setup, a step of it, or one system. */
export type Line = 'all' | AgentStep['key'] | 'google' | 'microsoft' | 'slack' | 'teams' | 'salesforce' | 'hubspot' | 'zendesk' | 'sheet' | 'enrich' | 'prospect' | 'cases' | 'rebuild';

const connects: Partial<Record<Line, string>> = { google: 'crm-connect-google', microsoft: 'crm-connect-microsoft', slack: 'crm-connect-slack', zoom: 'crm-connect-zoom', teams: 'crm-connect-microsoft' };
const moves: Partial<Record<Line, string>> = { salesforce: 'crm-migrate-salesforce', hubspot: 'crm-migrate-hubspot', zendesk: 'crm-migrate-zendesk' };

/** The line a person pastes into any AI agent: which skill, at this CRM's own address, to do what. */
export function line(of: Line, a: AgentSetup): string {
  const crm = a.address, skills = a.skills, skill = (name: string) => `${skills}/${name}`;
  if (connects[of]) return t('agent.line.connect', 'Use the skill at {skill} to connect {system} to the CRM at {crm}.', { skill: skill(connects[of]!), system: systemName(of), crm });
  if (moves[of]) return t('agent.line.move', 'Use the skill at {skill} to move us from {system} into the CRM at {crm}.', { skill: skill(moves[of]!), system: vendorName(of)!, crm });
  switch (of) {
    case 'data': return t('agent.line.data', 'Use the skills at {skills} to move our records into the CRM at {crm}. Ask me where they are now.', { skills, crm });
    case 'mail': return t('agent.line.mail', 'Use the skill crm-connect-google or crm-connect-microsoft at {skills} to connect our email and calendar to the CRM at {crm}. Ask me which we use.', { skills, crm });
    case 'chat': return t('agent.line.chat', 'Use the skill crm-connect-slack, or crm-connect-microsoft for Teams, at {skills} to connect our team chat to the CRM at {crm}. Ask me which we use.', { skills, crm });
    case 'team': return t('agent.line.team', 'Use the skill at {skill} to invite our team to the CRM at {crm}, each with their role.', { skill: skill('crm-agent-setup'), crm });
    case 'sheet': return t('agent.line.sheet', 'Use the skill at {skill} to bring a spreadsheet into the CRM at {crm}.', { skill: skill('crm-import-spreadsheet'), crm });
    case 'prospect': return prospectLine(crm, skills);
    case 'cases': return t('agent.line.cases', 'Go through my open cases in the CRM at {crm}, most urgent first: read each one, draft a reply from our saved replies and articles, and show me before anything goes to a customer. Start with the skill at {skill}.', { crm, skill: skill('crm-agent-setup') });
    case 'rebuild': return t('agent.line.rebuild', 'Use the skill at {skill} to rebuild in the CRM at {crm} what our old system did that didn’t move as records: its workflows, sequences, templates, forms, reports and dashboards.', { skill: skill('crm-rebuild-automations'), crm });
    case 'enrich': return t('agent.line.enrich', 'Use the skill at {skill} to fill in the empty company fields of our accounts and leads in the CRM at {crm}, from public pages.', { skill: skill('crm-enrich-companies'), crm });
    default: return t('agent.line.all', 'Use the skills at {skills} to set up the CRM at {crm}. Start with crm-agent-setup.', { skills, crm });
  }
}

/** Each step of the checklist: its mark, and its name. */
export const stepGlyph: Record<AgentStep['key'], Meaning> = { data: 'records', mail: 'mail', chat: 'chat', zoom: 'meeting', team: 'people' };
export const stepName = (key: AgentStep['key']) =>
  ({ data: t('agent.step.data', 'Bring your data'), mail: t('agent.step.mail', 'Email and calendar'), chat: t('agent.step.chat', 'Slack or Teams'),
    zoom: t('agent.step.zoom', 'Zoom'), team: t('agent.step.team', 'Invite your team') })[key];
/** What did a step, in the words a screen shows: the system, or the kind of file. */
export const doneBy = (by = '') =>
  by === 'spreadsheet' ? t('move.from.sheet', 'The spreadsheet') : (vendorName(by) ?? (connects[by as Line] ? systemName(by) : t('move.from.file', 'The file')));

/** This CRM's address and skills, read once for the cards that copy a line; Bring your agent reads it again as it ticks. */
@Service()
export class Agent {
  private readonly setup = inject(SetupApi);
  readonly got = signal<AgentSetup | undefined>(undefined);
  readonly failed = signal('');
  private asked?: Promise<void>;
  ensure() { this.asked ??= this.load(); }
  load() {
    return (this.asked = this.setup.agent().then(a => { this.got.set(a); this.failed.set(''); }, e => { this.failed.set(refusal(e).lines[0].text); this.asked = undefined; }));
  }
}

/** One press copies the line that hands this card's work to the person's own AI agent. */
@Component({
  selector: 'crm-agent-line',
  imports: [Glyph],
  template: `<button type="button" class="btn sm" [class.quiet]="quiet()" [disabled]="disabled() || !agent.got()" (click)="copy()"><crm-i m="agent" [s]="16" />{{ t('agent.copy', 'Copy for your agent') }}</button>`,
})
export class AgentLine {
  readonly for = input.required<Line>();
  readonly disabled = input(false);
  readonly quiet = input(true);
  protected readonly agent = inject(Agent);
  private readonly toasts = inject(Toasts);
  protected readonly t = t;
  constructor() { this.agent.ensure(); }
  protected copy() { navigator.clipboard.writeText(line(this.for(), this.agent.got()!)).then(() => this.toasts.show(t('agent.copied', 'Copied. Paste it into your AI agent.'))); }
}
