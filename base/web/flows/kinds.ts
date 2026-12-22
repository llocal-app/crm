import type { Type } from '@angular/core';
import type { Api } from '../api';
import type { Said } from '../manifest';
import type { Meaning } from '../marks/marks-shell';
import { partOf } from '../parts';
import type { Detail, Run, SlackChannel, Step } from '../setup/api';
import { t } from '../i18n';
import type { Word } from './words';

declare module '../parts' {
  interface Places { flows: FlowKind }
}

export interface Choice { id: number; name: string; group?: string; object?: string; is_active?: boolean }
interface Own<S> { on?: string[]; before?: string; part: Type<unknown>; one: Said; load?: () => Promise<Choice[]>; says(spec: S, name: (id: number) => string, api: Api, object?: string): Word[] }
export interface OwnStep extends Own<Step> { verb: Said; glyph: Meaning; add: Said }
export interface OwnTrigger extends Own<Detail> { label: Said; why(run: Run): string }
export interface Channels { slack: boolean; slackChannels?: SlackChannel[]; teamsChannels?: { id: number; name: string }[] }

export interface FlowKind {
  steps: Record<string, OwnStep>;
  triggers: Record<string, OwnTrigger>;
  fewest?: { on: string[]; about: Said };
  channels?: () => Promise<Channels>;
  words: Record<'task' | 'merge' | 'until' | 'hours' | 'counted', Said>;
}
export const own = () => partOf('flows', '*')!;
export const ownStep = (name: string): OwnStep | undefined => own().steps[name];
export const ownTrigger = (name: string): OwnTrigger | undefined => own().triggers[name];

interface StepKind { do: string; verb: string; glyph: Meaning; add: string; on?: string[] }

export const kinds = (): StepKind[] => {
  const all: StepKind[] = [
    { do: 'assign', verb: t('flow.verb.assign', 'Assign'), glyph: 'assign', add: t('flow.add.assign', 'Assign it') }, { do: 'tell', verb: t('flow.verb.tell', 'Tell'), glyph: 'tell', add: t('flow.add.tell', 'Tell someone') },
    { do: 'task', verb: t('flow.verb.task', 'Create'), glyph: 'task', add: t('flow.add.task', 'Create a task') },
    { do: 'set', verb: t('flow.verb.set', 'Set'), glyph: 'edit', add: t('flow.add.set', 'Set a field') }, { do: 'create', verb: t('flow.verb.create', 'Make'), glyph: 'new', add: t('flow.add.create', 'Make a record') },
    { do: 'wait', verb: t('flow.verb.wait', 'Wait'), glyph: 'wait', add: t('flow.verb.wait', 'Wait') },
    { do: 'ask', verb: t('flow.verb.ask', 'Ask'), glyph: 'ask', add: t('flow.add.ask', 'Ask for approval') }, { do: 'call', verb: t('flow.verb.call', 'Call'), glyph: 'out', add: t('flow.add.call', 'Call an address') },
    { do: 'branch', verb: t('flow.branch', 'If'), glyph: 'if', add: t('flow.add_branch', 'If, Otherwise') },
  ];
  for (const [name, k] of Object.entries(own().steps)) all.splice(all.findIndex(x => x.do === k.before), 0, { do: name, verb: k.verb(), glyph: k.glyph, add: k.add(), on: k.on });
  return all;
};
export const kind = (name: string): StepKind => kinds().find(k => k.do === name) ?? { do: name, verb: name, glyph: 'flow', add: name };

export const triggers = (object: string | undefined): [string, string][] => {
  if (!object) return [['time_of_day', t('flow.on.time', 'Every day, at a time')]];
  const all: [string, string][] = [
    ['made', t('flow.on.made', 'is made')], ['changed', t('flow.on.changed', 'changes')], ['made_or_changed', t('flow.on.either', 'is made or changes')], ['field_becomes', t('flow.on.becomes', 'changes a field to a value')],
    ['date_near', t('flow.on.date', 'has a date coming or gone')], ['activity', t('flow.on_activity', 'has an activity logged')], ['by_hand', t('flow.on_hand', 'is run by hand')],
    ['deleted', t('flow.on_deleted', 'is deleted')], ['restored', t('flow.on_restored', 'is restored')], ['any_change', t('flow.on_any', 'is made, changed, deleted or restored')],
  ];
  for (const [name, k] of Object.entries(own().triggers)) if (!k.on || k.on.includes(object)) all.splice(all.findIndex(x => x[0] === k.before), 0, [name, k.label()]);
  return all;
};
export const asItIs = (trigger: string) => !!ownTrigger(trigger) || ['date_near', 'time_of_day', 'activity', 'by_hand'].includes(trigger);
export const activities = (): [string, string][] => [['email_in', t('flow.mail_in', 'Mail in')], ['email_out', t('flow.mail_out', 'Mail out')], ['call', t('flow.call', 'Call')], ['meeting', t('flow.meeting', 'Meeting')], ['note', t('flow.note', 'Note')], ['chat_in', t('flow.chat_in', 'Slack in')], ['chat_out', t('flow.chat_out', 'Slack out')]];
export const oncePer = (): [string, string][] => [['', t('flow.once_each', 'Every time')], ['hour', t('flow.once_hour', 'An hour')], ['day', t('flow.once_day', 'A day')], ['week', t('flow.once_week', 'A week')]];
export const runsFor = (): [string, string][] => [['each', t('flow.runs_each', 'Each time')], ['once', t('flow.runs_once', 'Once')], ['day', t('flow.runs_day', 'Once a day')], ['week', t('flow.runs_week', 'Once a week')]];
