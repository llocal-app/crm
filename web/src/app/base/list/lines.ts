import { Field, Filter, Group, Obj, Query, Rec } from '../api';

export interface Bunch extends Group { ids: number[]; open: boolean }
export interface Kids { count: number; ids?: number[] }
export interface Line { key: string; row?: Rec; depth?: number; kids?: number; bunch?: Bunch; more?: Bunch; under?: Rec }

export const parentOf = (o: Obj | undefined): Field | undefined => o?.fields.find(f => f.type === 'lookup' && f.lookup === o.name);
export const groupable = (f: Field, kind: string) => ['stage', 'picklist', 'checkbox', 'lookup'].includes(kind) && f.type !== 'multi_lookup' && !f.name.startsWith('has_manual_');

const holds = (op: string) => ['or', 'and', 'not'].includes(op);
const through = (parent: string, f: Filter): Filter => (holds(f.op) ? { ...f, value: (f.value as Filter[]).map(x => through(parent, x)) } : { ...f, field: `${parent}.${f.field}` });
const named = (f: Filter): boolean => (holds(f.op) ? (f.value as Filter[]).every(named) : !!f.field);

export function roots(parent: string, q: Query): Filter[] | undefined {
  const whose: Filter[] | undefined = ({ all: [], mine: [{ field: 'owner_id', op: '=', value: 'me' }], my_teams: [{ field: 'owner_team_id', op: '=', value: 'mine' }] } as Record<string, Filter[]>)[q.scope ?? 'all'];
  if (!whose || q.q || !(q.filters ?? []).every(named)) return undefined;
  return [...(q.filters ?? []), { field: '', op: 'not', value: [{ field: `${parent}.id`, op: 'not_blank' }, ...[...whose, ...(q.filters ?? [])].map(f => through(parent, f))] }];
}

export function linesOf(rows: Rec[], bunches: Bunch[] | undefined, kids: Map<number, Kids> | undefined, opened: Set<number>, tops: number[] | undefined): Line[] {
  if (bunches) {
    const of = new Map(rows.map(r => [r['id'] as number, r]));
    return bunches.flatMap(b => {
      const key = String(b.value);
      return [{ key: 'g' + key, bunch: b }, ...(b.open ? [...b.ids.flatMap(id => (of.has(id) ? [{ key: String(id), row: of.get(id), depth: 0 }] : [])), ...(b.next || (b.count > b.ids.length) ? [{ key: 'm' + key, more: b }] : [])] : [])];
    });
  }
  if (!kids || !tops) return rows.map(row => ({ key: String(row['id']), row }));
  const of = new Map(rows.map(r => [r['id'] as number, r])), out: Line[] = [];
  const lay = (ids: number[], depth: number, over: Set<number>) => {
    for (const id of ids) {
      const row = of.get(id), k = kids.get(id);
      if (!row || over.has(id)) continue;
      out.push({ key: String(id), row, depth, kids: k?.count ?? 0 });
      if (!opened.has(id)) continue;
      lay(k?.ids ?? [], depth + 1, new Set(over).add(id));
      out.push({ key: 'u' + id, under: row, depth: depth + 1 });
    }
  };
  lay(tops, 0, new Set());
  return out;
}
