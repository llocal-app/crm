import { Injectable, computed, inject, signal } from '@angular/core';
import { Api, refusal } from '../api';
import { t } from '../i18n';
import { Checked, Done, FlowSpec, Run, SetupApi, Step, Way } from '../setup/api';
import { insertable } from '../setup/rules';
import { asItIs, ownStep } from './kinds';
import { FlowPicks } from './picks';
import type { Said } from './step';
import { Place, Row, moved, rowsOf, within } from './tree';
import { Word, asks, does, need } from './words';

export type Open = number | 'when' | 'if' | 'stop' | 'terms' | null;

export const isElse = (w: Way) => w.if === undefined && !w.match;

@Injectable()
export class FlowDraft {
  private readonly api = inject(Api);
  private readonly setup = inject(SetupApi);
  private readonly picking = inject(FlowPicks);
  readonly picks = this.picking.picks;
  readonly names = this.picking.names;
  readonly spec = signal<FlowSpec | undefined>(undefined);
  readonly said = signal<Said>({});
  readonly read = signal<Record<string, string>>({});
  readonly tried = signal<Done[] | undefined>(undefined);
  readonly failure = signal<Run | undefined>(undefined);
  readonly open = signal<Open>(null);
  readonly way = signal(0);
  private checking = 0;

  readonly object = computed(() => this.api.object(this.spec()?.object ?? ''));
  readonly fields = computed(() => (this.object() ? insertable(this.object()!) : []));
  readonly startChoices = computed(() => this.picks().own[this.spec()!.trigger] ?? []);
  readonly tree = computed(() => rowsOf(this.api, this.spec()?.steps ?? [], this.spec()?.object));
  readonly words = computed(() => this.tree().all.map(r => does(this.api, this.scope(r), r.step, this.names(), false, r)));
  readonly unfinished = computed<{ at: Open; text: string }[]>(() => {
    const s = this.spec(), lacks = (at: Open, w: Pick<Way, 'if' | 'match'>) => asks(this.api, s?.object, w, this.names()).filter(x => x.k === 'need').slice(0, 1).map(x => ({ at, text: at === 'if' ? t('flow.page.if_needs', 'Its If still needs {what}', { what: x.v }) : t('flow.page.stop_needs', 'Its Stop when still needs {what}', { what: x.v }) }));
    return s ? [...lacks('if', { if: s.criteria, match: s.match }), ...lacks('stop', { if: s.stop_when, match: s.stop_match }), ...this.tree().all.flatMap(r => { const text = this.lack(r); return text ? [{ at: r.i, text }] : []; })] : [];
  });

  scope(r: Row): FlowSpec { return { ...this.spec()!, object: r.object }; }
  wayWords(r: Row, w: Way): Word[] {
    const words = asks(this.api, r.object, w, this.names());
    return words.length ? words : [need(t('flow.say_condition', 'Write the condition'))];
  }
  lacking(r: Row): Word | undefined {
    if (r.step.off) return undefined;
    return [...(r.step.do === 'if' ? r.ways!.filter(b => !isElse(b.way)).flatMap(b => this.wayWords(r, b.way)) : this.words()[r.i] ?? []), ...asks(this.api, r.object, r.step, this.names())].find(w => w.k === 'need');
  }
  lack(r: Row): string {
    const x = this.lacking(r), n = r.i + 1;
    return !x ? '' : x.noun ? t('flow.page.step_needs', 'Step {n} still needs {what}', { n, what: x.v }) : t('flow.page.step_say', 'Step {n}: {what, lower}', { n, what: x.v });
  }

  edit(patch: Partial<FlowSpec>) {
    this.spec.update(s => ({ ...s!, ...patch }));
    this.tried.set(undefined);
    this.said.update(all => Object.fromEntries(Object.entries(all).filter(([k]) => !Object.keys(patch).some(p => k === p || k.startsWith(p + '.')))));
  }
  detail(patch: Partial<FlowSpec['trigger_detail']>) { this.edit({ trigger_detail: { ...this.spec()!.trigger_detail, ...patch } }); }
  badAt(place: string) { return !!this.said()[place]; }
  under(places: string[]) { return Object.entries(this.said()).filter(([k]) => places.some(p => k === p || k.startsWith(p + '.'))).map(([, v]) => v.text); }
  toggle(what: Open, way = 0) {
    const same = this.open() === what && this.way() === way;
    this.way.set(way);
    this.open.set(same ? null : what);
  }

  setStep(row: Row, st: Step) {
    this.spec.update(s => ({ ...s!, steps: within(s!.steps, row.at, () => st) }));
    this.tried.set(undefined);
    this.said.update(all => Object.fromEntries(Object.entries(all).filter(([k]) => !k.startsWith(`steps.${row.i}`) || k === `steps.${row.i}.if`)));
  }
  add(kind: string, into: Place) {
    const list = into.reduce<any>((v, x) => v[x], this.spec()!.steps) as Step[], last = list.at(-1);
    const step: Step = { do: kind, ...(kind === 'wait' ? { days: 1 } : kind === 'if' ? { ways: [{ if: '', steps: [] }] } : kind === 'each' ? { steps: [] } : ownStep(kind)?.fresh), ...(last?.on ? { on: last.on } : {}) };
    this.steps(within(this.spec()!.steps, into, l => [...l, step]));
    this.way.set(0);
    this.open.set(this.tree().all.find(r => r.step === step)!.i);
  }
  remove(row: Row) { this.steps(within(this.spec()!.steps, row.at.slice(0, -1), (l: Step[]) => l.filter(s => s !== row.step))); }
  move(from: Row, to: Place) { this.steps(moved(this.spec()!.steps, from.at, to)); }
  private steps(steps: Step[]) {
    this.spec.update(s => ({ ...s!, steps }));
    this.said.update(all => Object.fromEntries(Object.entries(all).filter(([k]) => !k.startsWith('steps'))));
    this.tried.set(undefined);
    this.open.set(null);
  }

  /** Saves the flow with the step at a place passed over, until an Admin has answered. The page sets it. */
  hold!: (place: string) => Promise<number>;
  // again is what was refused, for once an Admin has allowed it.
  refused(e: unknown, again: () => void): string {
    const out: Said = {}, of = refusal(e), lines = of.lines;
    for (const l of lines) {
      const [, place, pos] = /^(.*?)(?::(\d+))?$/.exec(l.field)!;
      out[place] ??= { text: l.text, pos: pos ? +pos : undefined, asks: of.ask ? { of, flow: this.spec()!.id ?? 0, again, hold: place.startsWith('steps.') ? () => this.hold(place) : undefined } : undefined };
    }
    this.said.set(out);
    setTimeout(() => document.querySelector('.fs .late, .fw-name.invalid')?.scrollIntoView({ block: 'center', behavior: 'smooth' }), 60);
    const first = Object.keys(out)[0] ?? '';
    return this.show(first) || first === 'name' || first === 'steps' ? '' : lines.map(l => l.text).join(' ');
  }
  /** Opens the part of it a place is in. */
  show(place: string): boolean {
    const step = /^steps\.(\d+)(?:\.ways\.(\d+))?/.exec(place);
    const when = place.startsWith('trigger') || ['object', 'runs', 'run_by', 'run_by_teams'].includes(place), terms = ['as_person', 'about', 'within', 'holds'].includes(place) || place.startsWith('roles');
    const at: Open = step ? +step[1] : place === 'criteria' || place.startsWith('match') ? 'if' : place.startsWith('stop_') ? 'stop' : when ? 'when' : terms ? 'terms' : null;
    if (at === null) return false;
    this.way.set(+(step?.[2] ?? 0));
    this.open.set(at);
    return true;
  }

  check(place: string, text: string, rule: boolean, object = this.spec()!.object!) {
    const n = ++this.checking;
    setTimeout(async () => {
      if (n !== this.checking) return;
      const c: Checked = text.trim() ? await this.setup.check(object, text, 'checkbox', rule && !asItIs(this.spec()!.trigger)).catch(e => ({ error: refusal(e).lines[0].text })) : {};
      if (n !== this.checking) return;
      this.said.update(all => ({ ...Object.fromEntries(Object.entries(all).filter(([k]) => k !== place)), ...(c.error ? { [place]: { text: c.error, pos: c.pos } } : {}) }));
      this.read.update(all => ({ ...all, [place]: c.error ? '' : text }));
    }, 250);
  }
}

export function clean(s: FlowSpec): FlowSpec {
  const kept = (v: unknown) => v !== undefined && v !== '' && v !== 0 && v !== false && !(typeof v === 'object' && v !== null && !Object.keys(v).length);
  const tidy = (st: Step): Step => ({
    ...(Object.fromEntries(Object.entries(st).filter(([, v]) => kept(v))) as unknown as Step),
    ...(st.ways ? { ways: st.ways.map(w => ({ ...(w.if ? { if: w.if } : {}), ...(w.match?.length ? { match: w.match } : {}), steps: w.steps.map(tidy) })) } : {}), ...(st.steps ? { steps: st.steps.map(tidy) } : {}),
  });
  return {
    id: s.id, name: s.name.trim(), object: s.object || undefined, trigger: s.trigger, trigger_detail: Object.fromEntries(Object.entries(s.trigger_detail ?? {}).filter(([, v]) => kept(v))), criteria: s.criteria ?? '', steps: (s.steps ?? []).map(tidy),
    runs: s.runs && s.runs !== 'each' ? s.runs : undefined, stop_when: s.stop_when?.trim() ? s.stop_when : undefined, stop_match: s.stop_match?.length ? s.stop_match : undefined, run_by: s.run_by?.length ? s.run_by : undefined,
    match: s.match?.length ? s.match : undefined, as_person: s.as_person || undefined, roles: s.roles?.length ? s.roles : undefined, alone: s.alone || undefined, run_by_teams: s.run_by_teams?.length ? s.run_by_teams : undefined,
    within: s.within?.length ? s.within : undefined, holds: s.holds?.length ? s.holds : undefined, about: s.about?.trim() || undefined, ready: s.ready,
  };
}
