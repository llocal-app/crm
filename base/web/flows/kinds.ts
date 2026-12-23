import type { Type } from '@angular/core';
import { linkedApps } from '../api';
import type { Api, Filter, Obj } from '../api';
import type { Said } from '../manifest';
import type { Meaning } from '../marks/marks-shell';
import { partOf } from '../parts';
import type { Detail, FlowSpec, Run, SlackChannel, Step } from '../setup/api';
import { t } from '../i18n';
import type { Names, Word } from './words';

declare module '../parts' {
  interface Places { flows: FlowKind }
}

export interface Choice { id: number; name: string; group?: string; object?: string; is_active?: boolean }
export interface Telling { name(id: number): string; names: Names; api: Api; object?: Obj; brief?: boolean }
interface Own<S> { on?: string[]; before?: string; part?: Type<unknown>; one: Said; load?: () => Promise<Choice[]>; says(spec: S, at: Telling): Word[] }
/** `app` is the linked app a step acts in, or a start is told of by: offered while that is linked, the start to a flow of the whole company. */
/** `doing` is the verb of one step as it is set, where that is less than `verb` says of the kind. */
export interface OwnStep extends Own<Step> { verb: Said; doing?: (s: Step) => string; glyph: Meaning; add: Said; group?: Group; app?: string; fresh?: Partial<Step> }
export interface OwnTrigger extends Own<Detail> { label: Said; glyph: Meaning; group?: StartGroup; app?: string; why(run: Run): string }
/** `many` is one that says which records a step finds, as well as whether the one at hand holds. One `beside` the fields is offered with them. */
export interface OwnCondition { add: Said; beside?: boolean; on?: string[]; many?: 'only' | 'too'; one?: Said; load?: () => Promise<Choice[]>; fresh: Partial<Filter>; part: Type<unknown>; says(f: Filter, api: Api, names: Names): Word[] }
/** A way of an app's own to say which records: what a step is given when it is chosen. */
export interface OwnSource { on: string[]; label: Said; step: Partial<Step> }
/** Where flows may be kept, the names for it, and what one kept there may hold. */
export interface Kept { object: string; word: Said; all: Said; as: Said; holds: Said; people?: Said; places: () => Promise<Choice[]>; held: () => Promise<Choice[]> }
export interface Channels { slack: boolean; slackChannels?: SlackChannel[]; teamsChannels?: { id: number; name: string }[] }

export interface FlowKind {
  steps: Record<string, OwnStep>;
  triggers: Record<string, OwnTrigger>;
  conditions?: Record<string, OwnCondition>;
  sources?: OwnSource[];
  kept?: Kept;
  /** What the owner of a record is called, and the objects whose owner is someone to tell. */
  owner?: { word: Said; on: string[] };
  /** A ready-made flow's name says what it does: its steps wait until it is opened. */
  brief?: boolean;
  /** Whether a mail can list what was looked up, as the app draws it. */
  lists?: boolean;
  /** Steps by name, starts as 'on changed', conditions as 'if related' and people as 'whom manager' that this app has no use for. */
  without?: string[];
  values?: Record<string, Said>;
  /** What whoever writes a call out should know of what its message sends. */
  sends?: (message: string, spec: FlowSpec) => string | undefined;
  fewest?: { on: string[]; about: Said };
  activities?: () => [string, string][];
  /** What flows may hear of that is no record, beside the company's settings. */
  settles?: () => [string, string][];
  ties?: string[];
  channels?: () => Promise<Channels>;
  words: Record<'merge' | 'until' | 'hours' | 'counted', Said>;
}
export const own = () => partOf('flows', '*')!;
export const ownStep = (name: string): OwnStep | undefined => own().steps[name];
export const ownTrigger = (name: string): OwnTrigger | undefined => own().triggers[name];
export const ownCondition = (name: string): OwnCondition | undefined => own().conditions?.[name];

/** The way of an app's own a step says its records by. The last there is of a kind stands for any other of it. */
export function wayOf(s: Step, on = ''): OwnSource | undefined {
  const first = s.where?.[0];
  if (s.over || !first) return undefined;
  const ways = (own().sources ?? []).filter(w => w.on.includes(on) && w.step.object === s.object && w.step.where?.[0]?.field === first.field);
  return ways.find(w => w.step.where![0].value === first.value) ?? ways.at(-1);
}

export type Group = 'records' | 'people' | 'ways' | 'values';
export interface StepKind { do: string; verb: string; glyph: Meaning; add: string; group: Group; on?: string[]; app?: string; old?: boolean }
export const groups = (): [Group, string][] => [['records', t('flow.group.records', 'Records')], ['people', t('flow.group.people', 'People')], ['ways', t('flow.group.ways', 'Ways and waits')], ['values', t('flow.group.values', 'Values')]];

export const kinds = (): StepKind[] => {
  const all: StepKind[] = [
    { do: 'assign', group: 'people', verb: t('flow.verb.assign', 'Assign'), glyph: 'assign', add: t('flow.add.assign', 'Assign it') }, { do: 'tell', group: 'people', verb: t('flow.verb.tell', 'Tell'), glyph: 'tell', add: t('flow.add.tell', 'Tell someone') },
    { do: 'mail', group: 'people', verb: t('flow.verb.write', 'Mail'), glyph: 'mail', add: t('flow.add.write', 'Send mail') }, { do: 'comment', group: 'people', verb: t('flow.verb.comment', 'Comment'), glyph: 'chat', add: t('flow.add.comment', 'Comment on it') },
    { do: 'watch', group: 'people', verb: t('flow.verb.watch', 'Add watchers'), glyph: 'follow', add: t('flow.verb.watch', 'Add watchers') }, { do: 'unwatch', group: 'people', verb: t('flow.verb.unwatch', 'Remove watchers'), glyph: 'follow', add: t('flow.verb.unwatch', 'Remove watchers') },
    { do: 'set', group: 'records', verb: t('flow.verb.set', 'Set'), glyph: 'edit', add: t('flow.add.set', 'Set a field') }, { do: 'create', group: 'records', verb: t('flow.verb.create', 'Make'), glyph: 'new', add: t('flow.add.create', 'Make a record') },
    { do: 'clone', group: 'records', verb: t('flow.verb.clone', 'Clone'), glyph: 'copy', add: t('flow.add.clone', 'Clone it') }, { do: 'link', group: 'records', verb: t('flow.verb.link', 'Link'), glyph: 'link', add: t('flow.add.link', 'Link it') },
    { do: 'unlink', group: 'records', verb: t('flow.verb.unlink', 'Unlink'), glyph: 'apart', add: t('flow.add.unlink', 'Unlink it') }, { do: 'delete', group: 'records', verb: t('flow.verb.delete', 'Delete'), glyph: 'delete', add: t('flow.add.delete', 'Delete it') },
    { do: 'wait', group: 'ways', verb: t('flow.verb.wait', 'Wait'), glyph: 'wait', add: t('flow.verb.wait', 'Wait') },
    { do: 'ask', group: 'ways', verb: t('flow.verb.ask', 'Ask'), glyph: 'ask', add: t('flow.add.ask', 'Ask for approval') }, { do: 'call', group: 'values', verb: t('flow.verb.call', 'Call'), glyph: 'out', add: t('flow.add.call', 'Call an address') },
    { do: 'elsewhere', group: 'values', verb: t('flow.verb.elsewhere', 'Do'), glyph: 'out', add: t('flow.add.elsewhere', 'Do in another app') },
    { do: 'branch', group: 'ways', verb: t('flow.branch', 'If'), glyph: 'if', add: '', old: true }, { do: 'if', group: 'ways', verb: t('flow.branch', 'If'), glyph: 'if', add: t('flow.branch', 'If') },
    { do: 'each', group: 'ways', verb: t('flow.verb.each', 'For each'), glyph: 'repeats', add: t('flow.verb.each', 'For each') },
    { do: 'find', group: 'values', verb: t('flow.verb.find', 'Look up'), glyph: 'search', add: t('flow.add.find', 'Look records up') }, { do: 'keep', group: 'values', verb: t('flow.verb.keep', 'Keep'), glyph: 'chart-number', add: t('flow.add.keep', 'Keep a value') },
    { do: 'log', group: 'values', verb: t('flow.verb.log', 'Log'), glyph: 'history', add: t('flow.add.log', 'Write to the log') },
  ];
  for (const [name, k] of Object.entries(own().steps)) {
    const same = all.findIndex(x => x.do === name);
    if (same >= 0) all.splice(same, 1);
    const at = all.findIndex(x => x.do === k.before);
    all.splice(at, 0, { do: name, verb: k.verb(), glyph: k.glyph, add: k.add(), on: k.on, app: k.app, group: k.group ?? all.at(at)!.group });
  }
  return all.filter(x => !own().without?.includes(x.do));
};
export const verbOf = (s: Step): string => ownStep(s.do)?.doing?.(s) ?? kind(s.do).verb;
export const kind = (name: string): StepKind => kinds().find(k => k.do === name) ?? { do: name, verb: name, glyph: 'flow', add: name, group: 'values' };

export type StartGroup = 'record' | 'time' | 'outside';
export interface Start { name: string; label: string; glyph: Meaning; group: StartGroup }
export const startGroups = (): [StartGroup, string][] => [['record', t('flow.start.record', 'What happens to it')], ['time', t('flow.start.time', 'Time, or by hand')], ['outside', t('flow.start.outside', 'From outside')]];
export const triggers = (object: string | undefined, kept = false): Start[] => {
  const all: Start[] = [
    { name: 'made', group: 'record', glyph: 'new', label: t('flow.on.made', 'is made') }, { name: 'changed', group: 'record', glyph: 'edit', label: t('flow.on.changed', 'changes') },
    { name: 'made_or_changed', group: 'record', glyph: 'edit', label: t('flow.on.either', 'is made or changes') }, { name: 'field_becomes', group: 'record', glyph: 'adjust', label: t('flow.on.becomes', 'changes a field to a value') },
    { name: 'date_near', group: 'time', glyph: 'date', label: t('flow.on.date', 'has a date coming or gone') }, { name: 'activity', group: 'record', glyph: 'chat', label: t('flow.on_activity', 'has an activity logged') },
    { name: 'by_hand', group: 'time', glyph: 'by-hand', label: t('flow.on_hand', 'is run by hand') }, { name: 'assigned', group: 'record', glyph: 'assign', label: t('flow.on.assigned', 'is assigned') },
    { name: 'linked', group: 'record', glyph: 'link', label: t('flow.on.linked', 'is linked') }, { name: 'unlinked', group: 'record', glyph: 'apart', label: t('flow.on.unlinked', 'is unlinked') },
    { name: 'time_of_day', group: 'time', glyph: 'repeats', label: object ? t('flow.on.timetable', 'on a timetable') : t('flow.on.time_alone', 'On a timetable') },
    { name: 'called', group: 'outside', glyph: 'web', label: object ? t('flow.on.called', 'when its address is called') : t('flow.on.called_alone', 'When its address is called') },
    { name: 'deleted', group: 'record', glyph: 'delete', label: t('flow.on_deleted', 'is deleted') }, { name: 'restored', group: 'record', glyph: 'undo', label: t('flow.on_restored', 'is restored') },
    { name: 'any_change', group: 'record', glyph: 'history', label: t('flow.on_any', 'is made, changed, deleted or restored') }, { name: 'set_up', group: 'outside', glyph: 'setup', label: t('flow.on.set_up', 'When a setting changes') },
  ];
  for (const [name, k] of Object.entries(own().triggers)) if ((!k.on || k.on.includes(object ?? '')) && (!k.app || !kept && linkedApps().some(a => a.slug === k.app))) all.splice(all.findIndex(x => x.name === k.before), 0, { name, label: k.label(), glyph: k.glyph, group: k.group ?? 'record' });
  return all.filter(({ name }) => (object ? name !== 'set_up' : ['time_of_day', 'called', ...(kept ? [] : ['set_up'])].includes(name)) && !own().without?.includes('on ' + name));
};
export const startGlyph = (v: { object?: string; trigger: string }): Meaning => ownTrigger(v.trigger)?.glyph ?? triggers(v.object).find(x => x.name === v.trigger)?.glyph ?? 'when';
export const settles = (): [string, string][] => [['company', t('flow.set.company', 'Company settings')], ...(own().settles?.() ?? [])];
export const asItIs = (trigger: string) => !['made', 'changed', 'made_or_changed', 'field_becomes', 'assigned', 'deleted', 'restored', 'any_change'].includes(trigger);
export const activities = (): [string, string][] => own().activities?.() ?? [['email_in', t('flow.mail_in', 'Mail in')], ['email_out', t('flow.mail_out', 'Mail out')], ['call', t('flow.call', 'Call')], ['meeting', t('flow.meeting', 'Meeting')], ['note', t('flow.note', 'Note')], ['chat_in', t('flow.chat_in', 'Slack in')], ['chat_out', t('flow.chat_out', 'Slack out')]];
export const oncePer = (): [string, string][] => [['', t('flow.once_each', 'Every time')], ['hour', t('flow.once_hour', 'An hour')], ['day', t('flow.once_day', 'A day')], ['week', t('flow.once_week', 'A week')]];
export const runsFor = (): [string, string][] => [['each', t('flow.runs_each', 'Each time')], ['once', t('flow.runs_once', 'Once')], ['day', t('flow.runs_day', 'Once a day')], ['week', t('flow.runs_week', 'Once a week')]];
