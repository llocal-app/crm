import { Component, ViewEncapsulation, computed, input } from '@angular/core';
import { dayIn, num } from '../format';
import { Glyph, Meaning } from '../marks/marks';
import { t } from '../i18n';
import { ImportCheck, ImportPlan, ImportRun, Kinds, Mapping, bytes } from '../setup/api';
import { vendor } from './vendors';

export const sourceOf = (r: ImportRun) => vendor(r.kind)?.name() ?? (r.kind === 'spreadsheet' ? t('move.from.sheet', 'The spreadsheet') : r.from || t('move.from.file', 'The file'));
export const sourceIn = (r: ImportRun) => vendor(r.kind)?.name() ?? (r.kind === 'spreadsheet' ? t('move.from.sheet.in', 'the spreadsheet') : r.from || t('move.from.file.in', 'the file'));

export const heldOf = (m: Mapping) => m.objects.filter(om => om.count || om.said || om.unread || om.problem);
export const fieldsOf = (m: Mapping) => heldOf(m).reduce((n, om) => n + (om.to || om.make ? om.fields.length : 0), 0);

export function titleOf(r: ImportRun) {
  if (r.kind === 'sample') return t('move.title.sample', 'Sample data, {day}', { day: dayIn(r.started_at) });
  const source = vendor(r.kind)?.name() ?? r.from ?? '';
  return t('move.title', '{kind, select, sheet {From a spreadsheet, {day}} file {From a file, {day}} other {From {source}, {day}}}',
    { kind: r.kind === 'spreadsheet' ? 'sheet' : source ? 'named' : 'file', source, day: dayIn(r.started_at) });
}

export function stateOf(r: ImportRun): [string, string] {
  if (r.is_undoing) return [t('move.state.undoing', 'Undoing'), 'pending'];
  if (r.stuck_job) return [t('move.state.stopped', 'Stopped'), 'pending'];
  if (r.is_held) return [t('move.state.held', 'Waits for you'), 'hold'];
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

export const rebuildKinds: Record<string, [Meaning, () => string]> = {
  flow: ['flow', () => t('move.kind.flow', 'Automations')], rule: ['rules', () => t('move.kind.rule', 'Validation rules')], approval: ['ask', () => t('move.kind.approval', 'Approvals')],
  view: ['records', () => t('move.kind.view', 'Views and lists')], report: ['report', () => t('move.kind.report', 'Reports')], dashboard: ['dashboard', () => t('move.kind.dashboard', 'Dashboards')],
  sequence: ['mail', () => t('move.kind.sequence', 'Sequences')], template: ['mail', () => t('move.kind.template', 'Email templates')],
  macro: ['reply', () => t('move.kind.macro', 'Saved replies')], sla: ['promise', () => t('move.kind.sla', 'Response times')], form: ['web', () => t('move.kind.form', 'Forms')], team: ['people', () => t('move.kind.team', 'Teams')],
};

export const agentReads = (r: ImportRun) => t('rebuild.agent_reads', 'Your agent can still read the {what} in {source} and rebuild them here, switched off.', { what: vendor(r.kind)?.reads() ?? t('rebuild.reads_any', 'automations, forms and reports'), source: sourceIn(r) });

export type Tone = 'ok' | 'now' | 'waits' | 'bad' | 'passed' | '';
export interface Step { id: 'in' | 'read' | 'map' | 'trial' | 'move' | 'check' | 'finish'; name: string; tone: Tone; note: string }

const records = (n: number) => t('move.n_records', '{n, plural, one {# record} other {# records}}', { n });
const part = (done: number, total: number) => t('move.part', '{done} of {total}', { done: num(done), total: num(total) });

export const toMove = (of: Kinds, check?: ImportCheck, changed?: boolean) => (check?.is_trial && !changed ? check.records : of.records);

export function trackOf(r: ImportRun | undefined, plan?: ImportPlan, check?: ImportCheck, begin?: { from?: string; sent?: number; size?: number; paused?: boolean; changed?: boolean; blocked?: string; looked?: ImportPlan }): Step[] {
  const pull = r ? !!r.is_pull : !!begin?.from;
  const names = {
    in: pull ? t('move.step.connect', 'Connect') : t('move.step.upload', 'Upload'), read: pull ? t('move.step.pull', 'Pull') : t('move.step.read', 'Read'),
    map: t('move.step.map', 'Map'), trial: t('move.step.trial', 'Trial run'), move: t('move.step.move', 'Move'), check: t('move.step.check', 'Check'), finish: t('move.step.finish', 'Finish'),
  };
  const ids: Step['id'][] = pull ? ['in', 'read', 'map', 'trial', 'move', 'check', 'finish'] : ['in', 'read', 'map', 'trial', 'move', 'check'];
  const steps = Object.fromEntries(ids.map(id => [id, { id, name: names[id], tone: '', note: '' } as Step])) as Record<Step['id'], Step>;
  const set = (id: Step['id'], tone: Tone, note = '') => { if (steps[id]) Object.assign(steps[id], { tone, note }); };
  const out = () => ids.map(id => (r?.stuck_job && steps[id].tone === 'now' ? { ...steps[id], tone: 'waits' as Tone, note: t('move.track.stopped', 'Stopped') } : steps[id]));
  if (!r) {
    const sent = begin?.size ? t('move.track.sent', '{pct} sent', { pct: Math.min(100, Math.round(((begin.sent ?? 0) / begin.size) * 100)) + '%' }) : '';
    set('in', begin?.paused || begin?.blocked ? 'waits' : 'now', begin?.blocked || (begin?.paused ? t('move.track.paused', 'Paused') : sent));
    return out();
  }
  const mapped = !!plan?.mapping?.objects?.length, of = begin?.looked?.of ?? plan?.of ?? { records: 0, activities: 0, files: 0 }, red = begin?.looked?.problems ?? plan?.problems ?? 0;
  const sending = r.state === 'receiving' && !r.pulled && !r.is_reading;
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
  const open = check.look + check.differ, finished = pull && !r.has_token;
  set('check', !open ? 'ok' : finished ? 'waits' : 'now', open ? t('move.track.to_look', '{n} to look at', { n: num(open) }) : t('move.track.all_there', 'All there'));
  if (pull) set('finish', finished ? 'ok' : open ? '' : 'now', finished ? t('move.track.key_removed', 'Key removed') : '');
  return out();
}

/** The way of a pull that tells what it found and waits before it brings anything. */
export function pullPath(r?: ImportRun, checked: Tone = '', moved: Tone = ''): Step[] {
  const looked = !!r?.pulled?.[0]?.is_done || !!r && r.state !== 'receiving' && r.state !== 'failed', read = r?.state === 'failed' ? 'bad' : 'now';
  const step = (id: Step['id'], name: string, tone: Tone) => ({ id, name, tone, note: '' });
  return [step('in', t('move.step.connect', 'Connect'), r ? 'ok' : 'now'), step('map', t('brief.path.look', 'First look'), !r ? '' : r.is_held ? 'waits' : looked ? 'ok' : read),
    step('read', t('move.step.pull', 'Pull'), !looked || r!.is_held ? '' : r!.state === 'receiving' || r!.state === 'failed' ? read : 'ok'), step('trial', t('move.step.check', 'Check'), checked), step('move', t('setup.page.import', 'Import'), moved)];
}

const said = (tone: Tone) => ({ ok: t('move.said.done', 'Done'), now: t('move.said.now', 'Now'), waits: t('move.said.held', 'Waiting'), bad: t('move.said.failed', 'Failed'), passed: t('move.said.skipped', 'Passed over'), '': t('move.said.later', 'Not yet') })[tone];

@Component({
  selector: 'app-move-track',
  styleUrl: './track.css',
  encapsulation: ViewEncapsulation.None,
  imports: [Glyph],
  template: `
    <ol class="mv-track" [attr.aria-label]="t('move.track', 'The move, step by step')" [style.--n]="steps().length">
      @for (s of steps(); track s.id) {
        <li [class]="s.tone" [attr.aria-current]="s.tone === 'now' || s.tone === 'waits' ? 'step' : null">
          <span class="mv-node">@if (s.tone === 'ok') {<app-i m="done" [s]="12" [b]="true" />}</span>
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
  protected readonly here = computed(() => {
    const steps = this.steps(), at = steps.find(s => s.tone === 'now' || s.tone === 'waits' || s.tone === 'bad') ?? [...steps].reverse().find(s => s.tone === 'ok' || s.tone === 'passed');
    return at && { ...at, place: t('move.track.place', 'Step {n} of {of}', { n: steps.indexOf(at) + 1, of: steps.length }) };
  });
}
