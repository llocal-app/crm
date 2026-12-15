import { Component, ViewEncapsulation, computed, input } from '@angular/core';
import { dayIn, num } from './crm/format';
import { Glyph, Meaning } from './crm/marks';
import { t } from './i18n';
import { ImportCheck, ImportPlan, ImportRun, Kinds, Mapping, Vendor, bytes } from './setup-api';

// The move's one spine: the same track on every screen of it, whatever the source. Where the
// person is, what is done and what is next, each step with its figure, all worked out here from
// the run, its plan and its check, so no two screens of a move can say different things of it.

/** The systems the CRM pulls from itself: by name, in words, never by a logo or one of the CRM's own marks. */
export const vendorName = (id: string) =>
  ({ salesforce: t('move.from.salesforce', 'Salesforce'), hubspot: t('move.from.hubspot', 'HubSpot'), zendesk: t('move.from.zendesk', 'Zendesk') })[id];
export const vendors = (['salesforce', 'hubspot', 'zendesk'] as const).map(id => ({ id, get name() { return vendorName(id)!; } }));

/** What a move came from, as its name stands alone: "Salesforce", or the name a bundle gives itself. */
export const sourceOf = (r: ImportRun) => vendorName(r.kind) ?? (r.kind === 'spreadsheet' ? t('move.from.sheet', 'The spreadsheet') : r.from || t('move.from.file', 'The file'));
/** The same, as it reads inside a sentence: "what the spreadsheet said it had". */
export const sourceIn = (r: ImportRun) => vendorName(r.kind) ?? (r.kind === 'spreadsheet' ? t('move.from.sheet.in', 'the spreadsheet') : r.from || t('move.from.file.in', 'the file'));

/** The objects of a mapping that hold something to bring, and how many field lines they have: what the Fields card lists is what the track counts. */
export const heldOf = (m: Mapping) => m.objects.filter(om => om.count || om.said || om.unread || om.problem);
export const fieldsOf = (m: Mapping) => heldOf(m).reduce((n, om) => n + (om.to || om.make ? om.fields.length : 0), 0);

/** A move is called by where it came from and when: "From Salesforce, Dec 6". */
export function titleOf(r: ImportRun) {
  if (r.kind === 'sample') return t('move.title.sample', 'Sample data, {day}', { day: dayIn(r.started_at) });
  const source = vendorName(r.kind) ?? r.from ?? '';
  return t('move.title', '{kind, select, sheet {From a spreadsheet, {day}} file {From a file, {day}} other {From {source}, {day}}}',
    { kind: r.kind === 'spreadsheet' ? 'sheet' : source ? 'named' : 'file', source, day: dayIn(r.started_at) });
}

/** A run's state as a word, and its tone. */
export function stateOf(r: ImportRun): [string, string] {
  if (r.is_undoing) return [t('move.state.undoing', 'Undoing'), 'pending'];
  if (r.stuck_job) return [t('move.state.stopped', 'Stopped'), 'pending'];
  if (r.state === 'receiving' && r.pulled) return r.waiting ? [t('move.state.waiting', 'Waiting'), 'hold'] : [t('move.state.pulling', 'Pulling'), 'open'];
  if (r.state === 'receiving') return r.is_reading ? [t('move.state.reading', 'Reading'), 'open'] : [t('move.state.paused', 'Paused'), 'hold'];
  switch (r.state) {
    case 'mapping': return [t('move.state.to_map', 'To map'), 'new'];
    case 'ready': return [t('move.state.tried', 'Tried'), 'open'];
    case 'loading': return [r.is_dry_run ? t('move.state.trying', 'Trying') : t('move.state.moving', 'Moving'), 'pending'];
    case 'checking': return [t('move.state.checking', 'Checking'), 'pending'];
    case 'done': return [t('move.state.moved', 'Moved'), 'solved'];
    case 'undone': return [t('move.state.undone', 'Undone'), 'closed'];
    default: return [t('move.state.failed', 'Failed'), ''];
  }
}

/** What a move brings, by kind, from a pull's steps while there is no mapping yet. */
export const pulledKinds = (r: ImportRun): [Kinds, Kinds] => {
  const of: Kinds = { records: 0, activities: 0, files: 0 }, done: Kinds = { records: 0, activities: 0, files: 0 };
  for (const s of r.pulled ?? []) {
    const k = s.to === 'activity' ? 'activities' : s.to === 'file' ? 'files' : s.to ? 'records' : undefined;
    if (!k) continue;
    done[k] += s.fetched;
    of[k] += s.total ?? s.fetched;
  }
  return [of, done];
};

/** Each kind of thing the old system did that does not move as a record: its mark and its name. */
export const rebuildKinds: Record<string, [Meaning, () => string]> = {
  flow: ['flow', () => t('move.kind.flow', 'Automations')], rule: ['rules', () => t('move.kind.rule', 'Validation rules')], approval: ['ask', () => t('move.kind.approval', 'Approvals')],
  view: ['records', () => t('move.kind.view', 'Views and lists')], report: ['report', () => t('move.kind.report', 'Reports')], dashboard: ['dashboard', () => t('move.kind.dashboard', 'Dashboards')],
  sequence: ['mail', () => t('move.kind.sequence', 'Sequences')], template: ['mail', () => t('move.kind.template', 'Email templates')],
  macro: ['reply', () => t('move.kind.macro', 'Saved replies')], sla: ['promise', () => t('move.kind.sla', 'Response times')], form: ['web', () => t('move.kind.form', 'Forms')], team: ['people', () => t('move.kind.team', 'Teams')],
};

/** A pull that listed nothing to rebuild: what the person's agent still reads there, by the rebuild skill, for each system. */
export const agentReads = (r: ImportRun) =>
  t('rebuild.agent_reads', 'Your agent can still read the {kind, select, hubspot {workflows, sequences, forms, reports and dashboards} salesforce {flows, rules, approvals, email templates, reports and dashboards} zendesk {triggers, automations, macros, SLA policies, views and ticket forms} other {automations, forms and reports}} in {source} and rebuild them here, switched off.',
    { kind: r.kind, source: sourceIn(r) });

/** What a system does that does not move as records but is listed, each with what it did, to rebuild here. */
export const rebuilt: Record<Vendor, () => string> = {
  salesforce: () => t('pull.sf.rebuild', 'Validation rules, flows and Process Builder, approval processes, list views, reports and dashboards.'),
  hubspot: () => t('pull.hs.rebuild', 'Lists, as views.'),
  zendesk: () => t('pull.zd.rebuild', 'Macros, SLA policies, views, triggers, automations and ticket forms; and each group, to make as a team.'),
};
export type Tone = 'ok' | 'now' | 'waits' | 'bad' | 'passed' | '';
export interface Step { id: 'in' | 'read' | 'map' | 'trial' | 'move' | 'check' | 'finish'; name: string; tone: Tone; note: string }

const records = (n: number) => t('move.n_records', '{n, plural, one {# record} other {# records}}', { n });
const part = (done: number, total: number) => t('move.part', '{done} of {total}', { done: num(done), total: num(total) });

/** How many records a move will bring: the trial's records once it has one that stands, else what the mapping moves. One figure for the track, the card and the button. */
export const toMove = (of: Kinds, check?: ImportCheck, changed?: boolean) => (check?.is_trial && !changed ? check.records : of.records);

/**
 * The track of a move: Connect or Upload, Pull or Read, Map, Trial run, Move, Check, and for a
 * pull Finish. With no run yet it is the track of a move about to begin from a system (`from`)
 * or a file (`sending`: how much of it is in). `looked` is the mapping as the page holds it,
 * worked out: what it moves and what is red, before it is kept.
 */
export function trackOf(r: ImportRun | undefined, plan?: ImportPlan, check?: ImportCheck, begin?: { from?: string; sent?: number; size?: number; paused?: boolean; changed?: boolean; blocked?: string; looked?: ImportPlan }): Step[] {
  const pull = r ? !!r.is_pull : !!begin?.from;
  const names = {
    in: pull ? t('move.step.connect', 'Connect') : t('move.step.upload', 'Upload'), read: pull ? t('move.step.pull', 'Pull') : t('move.step.read', 'Read'),
    map: t('move.step.map', 'Map'), trial: t('move.step.trial', 'Trial run'), move: t('move.step.move', 'Move'), check: t('move.step.check', 'Check'), finish: t('move.step.finish', 'Finish'),
  };
  const ids: Step['id'][] = pull ? ['in', 'read', 'map', 'trial', 'move', 'check', 'finish'] : ['in', 'read', 'map', 'trial', 'move', 'check'];
  const steps = Object.fromEntries(ids.map(id => [id, { id, name: names[id], tone: '', note: '' } as Step])) as Record<Step['id'], Step>;
  const set = (id: Step['id'], tone: Tone, note = '') => { if (steps[id]) Object.assign(steps[id], { tone, note }); };
  // A step that waits on someone or something is amber, not blue: paused, waiting on a limit, or stopped part-way.
  const out = () => ids.map(id => (r?.stuck_job && steps[id].tone === 'now' ? { ...steps[id], tone: 'waits' as Tone, note: t('move.track.stopped', 'Stopped') } : steps[id]));
  if (!r) {
    const sent = begin?.size ? t('move.track.sent', '{pct} sent', { pct: Math.min(100, Math.round(((begin.sent ?? 0) / begin.size) * 100)) + '%' }) : '';
    set('in', begin?.paused || begin?.blocked ? 'waits' : 'now', begin?.blocked || (begin?.paused ? t('move.track.paused', 'Paused') : sent));
    return out();
  }
  const mapped = !!plan?.mapping?.objects?.length, of = begin?.looked?.of ?? plan?.of ?? { records: 0, activities: 0, files: 0 }, red = begin?.looked?.problems ?? plan?.problems ?? 0;
  const sending = r.state === 'receiving' && !r.pulled && !r.is_reading;
  // Undone, nothing of the move stands: the rail is back where it began, and says when.
  if (r.state === 'undone') {
    set('move', 'passed', r.undo?.undone_at ? t('move.track.undone_on', 'Undone {day}', { day: dayIn(r.undo.undone_at) }) : t('move.state.undone', 'Undone'));
    return out();
  }
  set('in', sending ? 'waits' : 'ok', sending ? t('move.track.paused', 'Paused') : !pull && r.total_bytes ? bytes(r.total_bytes) : '');
  if (sending) return out();
  if (r.state === 'receiving' || (r.state === 'failed' && !mapped)) {
    const [, got] = pulledKinds(r);
    const note = r.state === 'failed' ? t('move.track.stopped', 'Stopped') : r.waiting ? t('move.track.waiting', 'Waiting') : pull ? (got.records ? records(got.records) : '') : t('move.track.rows', '{n, plural, one {# row} other {# rows}}', { n: r.progress?.rows ?? 0 });
    set('read', r.state === 'failed' ? 'bad' : r.waiting ? 'waits' : 'now', note);
    return out();
  }
  set('read', 'ok', records(of.records));
  const fields = plan?.mapping ? fieldsOf(plan.mapping) : 0;
  if (r.state === 'mapping') {
    set('map', 'now', red ? t('move.track.to_fix', '{n} to fix', { n: red }) : '');
    return out();
  }
  set('map', 'ok', t('move.track.fields', '{n, plural, one {# field} other {# fields}}', { n: fields }));
  const p = r.progress, moving = r.state === 'loading' || r.state === 'checking';
  if (moving && r.is_dry_run) {
    set('trial', 'now', p ? part(p.done.records, p.of.records) : '');
    return out();
  }
  // A trial that stopped is where the track stops: nothing claims a move was tried.
  if (r.state === 'failed' && r.is_dry_run) {
    set('trial', 'bad', t('move.track.stopped', 'Stopped'));
    return out();
  }
  set('trial', r.is_tried ? 'ok' : 'passed', r.is_tried ? (begin?.changed ? t('move.track.changed', 'Mapping changed since') : t('move.track.nothing_kept', 'No record kept')) : t('move.track.skipped', 'Skipped'));
  if (r.state === 'ready') {
    set('move', 'now', records(toMove(of, check, begin?.changed)));
    return out();
  }
  if (r.state === 'loading') {
    set('move', 'now', p ? part(p.done.records, p.of.records) : '');
    return out();
  }
  if (r.state === 'failed') {
    set('move', 'bad', t('move.track.stopped', 'Stopped'));
    return out();
  }
  set('move', 'ok', check ? (check.records !== check.came ? records(check.records) : part(check.came, check.total)) : '');
  if (r.state === 'checking' || !check) {
    set('check', 'now', t('move.track.counting', 'Counting'));
    return out();
  }
  // Finished, the journey is over: what the check left to look at still waits on someone, in amber, and nothing is the step to do.
  const open = check.look + check.differ, finished = pull && !r.has_token;
  set('check', !open ? 'ok' : finished ? 'waits' : 'now', open ? t('move.track.to_look', '{n} to look at', { n: num(open) }) : t('move.track.all_there', 'All there'));
  if (pull) set('finish', finished ? 'ok' : open ? '' : 'now', finished ? t('move.track.key_removed', 'Key removed') : '');
  return out();
}

/** A step's state in a word, for whoever can't see its mark. */
const said = (tone: Tone) => ({ ok: t('move.said.done', 'Done'), now: t('move.said.now', 'Now'), waits: t('move.said.held', 'Waiting'), bad: t('move.said.failed', 'Failed'), passed: t('move.said.skipped', 'Passed over'), '': t('move.said.later', 'Not yet') })[tone];

/**
 * The track, drawn: a rail of nodes, each a step with its name and its figure. Done is a green
 * tick, now a blue node, failed a red diamond, passed over a grey dash, not reached a small
 * grey dot: what a flow's run is drawn with, so the product teaches one shape.
 */
@Component({
  selector: 'app-move-track',
  styleUrl: './crm/move-track.css',
  encapsulation: ViewEncapsulation.None,
  imports: [Glyph],
  template: `
    <ol class="mv-track" [attr.aria-label]="t('move.track', 'The move, step by step')" [style.--n]="steps().length">
      @for (s of steps(); track s.id) {
        <li [class]="s.tone" [attr.aria-current]="s.tone === 'now' || s.tone === 'waits' ? 'step' : null">
          <span class="mv-node">@if (s.tone === 'ok') {<crm-i m="done" [s]="12" [b]="true" />}</span>
          <b>{{ s.name }}</b><span class="sr-only">{{ said(s.tone) }}</span>
          @if (s.note) {<span class="meta">{{ s.note }}</span>}
        </li>
      }
    </ol>
    @if (here(); as h) {<p class="mv-here" [class]="'mv-here ' + h.tone" aria-hidden="true"><b>{{ h.name }}</b>@if (h.note) {<span>{{ h.note }}</span>}<span class="meta">{{ h.place }}</span></p>}
  `,
})
export class MoveTrack {
  readonly steps = input.required<Step[]>();
  protected readonly t = t;
  protected readonly said = said;
  /** On a phone there is no room under each node: the step the person is at is said under the rail. */
  protected readonly here = computed(() => {
    const steps = this.steps(), at = steps.find(s => s.tone === 'now' || s.tone === 'waits' || s.tone === 'bad') ?? [...steps].reverse().find(s => s.tone === 'ok' || s.tone === 'passed');
    return at && { ...at, place: t('move.track.place', 'Step {n} of {of}', { n: steps.indexOf(at) + 1, of: steps.length }) };
  });
}
