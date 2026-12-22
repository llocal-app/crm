import { Component, Service, inject, input, signal } from '@angular/core';
import { refusal } from '../api';
import { Glyph } from '../marks/marks';
import { t } from '../i18n';
import type { Said } from '../manifest';
import type { Meaning } from '../marks/marks-shell';
import { partOf } from '../parts';
import { AgentSetup, SetupApi } from '../setup/api';
import { Toasts } from '../../ui';

declare module '../parts' {
  interface Places { agent: AgentKind }
}

export interface At { crm: string; skills: string; skill: (name: string) => string }
export interface AgentKind {
  first: string;
  steps: Record<string, { glyph: Meaning; name: Said; link: string; query?: Record<string, string>; keyless?: boolean }>;
  lines: Record<string, (at: At) => string>;
  by: (source: string) => string | undefined;
  jobs: { line: string; glyph: Meaning; title: Said; info?: Said; what: Said; page?: { link: string; glyph?: Meaning; name: Said } }[];
}
export const own = () => partOf('agent', '*')!;

export function line(of: string, a: AgentSetup): string {
  const at: At = { crm: a.address, skills: a.skills, skill: name => `${a.skills}/${name}` };
  return own().lines[of]?.(at) ?? t('agent.line.all', 'Use the skills at {skills} to set up the {app} at {crm}. Start with {skill}.', { skills: at.skills, crm: at.crm, skill: own().first });
}
export const pieces = (text: string) => text.match(/[^@/.:]*[@/.:]?/g)!.filter(Boolean);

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

@Component({
  selector: 'app-agent-line',
  imports: [Glyph],
  template: `<button type="button" class="btn sm" [class.quiet]="quiet()" [disabled]="disabled() || !agent.got()" (click)="copy()"><app-i m="agent" [s]="16" />{{ t('agent.copy', 'Copy for your agent') }}</button>`,
})
export class AgentLine {
  readonly for = input.required<string>();
  readonly disabled = input(false);
  readonly quiet = input(true);
  protected readonly agent = inject(Agent);
  private readonly toasts = inject(Toasts);
  protected readonly t = t;
  constructor() { this.agent.ensure(); }
  protected copy() { navigator.clipboard.writeText(line(this.for(), this.agent.got()!)).then(() => this.toasts.show(t('agent.copied', 'Copied. Paste it into your AI agent.'))); }
}
