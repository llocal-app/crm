import type { Api, Obj } from '../api';
import type { Step, Way } from '../setup/api';

export type Place = (string | number)[];
export interface Branch { way: Way; at: Place; rows: Row[] }
export interface Row { i: number; step: Step; at: Place; object?: string; found?: string; made?: string; ways?: Branch[]; rows?: Row[] }

export const spliced = <T>(list: T[], at: number, drop: number, ...put: T[]) => [...list.slice(0, at), ...put, ...list.slice(at + drop)];

export const within = (held: any, at: Place, to: (was: any) => any): any =>
  !at.length ? to(held) : Array.isArray(held) ? held.map((x, i) => (i === at[0] ? within(x, at.slice(1), to) : x)) : { ...held, [at[0]]: within(held[at[0]], at.slice(1), to) };

export const joins = (api: Api, object: string): { over: string; to: Obj; label: string; many: boolean }[] => {
  const all = (api.cat()?.objects ?? []).filter(o => o.kind === 'record' || o.kind === 'detail');
  return [
    ...all.flatMap(o => o.fields.filter(f => f.type === 'lookup' && f.lookup === object).map(f => ({ over: `${o.name}:${f.name}`, to: o, label: o.fields.filter(x => x.lookup === object).length > 1 ? `${o.plural_label} (${f.label})` : o.plural_label, many: true }))),
    ...(api.object(object)?.fields ?? []).flatMap(f => { const to = all.find(o => o.name === f.lookup); return to ? [{ over: f.name, to, label: f.label, many: f.type !== 'lookup' }] : []; }),
  ];
};

export function sourceOf(api: Api, s: Step, at: { object?: string; found?: string; made?: string }): string | undefined {
  if (s.over === 'found') return at.found;
  if (s.over === 'made') return s.object || at.made;
  return s.over ? joins(api, at.object ?? '').find(j => j.over === s.over)?.to.name : s.object || undefined;
}

export function rowsOf(api: Api, steps: Step[], object: string | undefined): { rows: Row[]; all: Row[] } {
  const all: Row[] = [], seen: { found?: string; made?: string } = {};
  const walk = (list: Step[], at: Place, about: string | undefined): Row[] => list.map((step, n) => {
    const row: Row = { i: all.length, step, at: [...at, n], object: about, ...seen };
    all.push(row);
    if (step.do === 'find') seen.found = step.object;
    if (step.do === 'create') seen.made = step.object;
    if (step.do === 'clone') seen.made = about;
    if (step.do === 'if') row.ways = (step.ways ?? []).map((way, w) => ({ way, at: [...row.at, 'ways', w], rows: walk(way.steps, [...row.at, 'ways', w, 'steps'], about) }));
    if (step.do === 'each') row.rows = walk(step.steps ?? [], [...row.at, 'steps'], sourceOf(api, step, row));
    return row;
  });
  return { rows: walk(steps, [], object), all };
}

export const every = (steps: Step[]): Step[] => steps.flatMap(s => [s, ...(s.ways ?? []).flatMap(w => every(w.steps)), ...every(s.steps ?? [])]);

export function moved(steps: Step[], from: Place, to: Place): Step[] {
  if (from.every((x, i) => to[i] === x)) return steps;
  const held = from.reduce<any>((v, x) => v[x], steps) as Step, list = to.slice(0, -1), n = to.at(-1) as number;
  const put = within(steps, list, (l: Step[]) => spliced(l, n, 0, { ...held }));
  const take = (l: Step[]): Step[] => l.filter(s => s !== held).map(s => (s.ways || s.steps ? { ...s, ...(s.ways ? { ways: s.ways.map(w => ({ ...w, steps: take(w.steps) })) } : {}), ...(s.steps ? { steps: take(s.steps) } : {}) } : s));
  return take(put);
}
