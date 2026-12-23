import type { Api, Field, Filter, Obj } from '../api';
import { collate, either, num } from '../format';
import { t } from '../i18n';
import { symbols } from '../setup/formula';
import { called } from './called';

/** A condition said in words: a field, what is asked of it, and what it is compared with. */
export interface Line { field: string; test: Test; value: unknown[] }
export type Test = 'changed' | 'is' | 'not' | 'has' | 'hasnt' | '>' | '<' | '>=' | '<=' | 'empty' | 'filled' | 'yes' | 'no';
type Kind = 'text' | 'words' | 'number' | 'date' | 'pick' | 'many' | 'checkbox';

const tests: Record<Kind, Test[]> = {
  text: ['is', 'not', 'has', 'hasnt', 'empty', 'filled'], words: ['has', 'hasnt', 'empty', 'filled'], number: ['is', 'not', '>', '<', '>=', '<=', 'empty', 'filled'], date: ['is', '<', '>', 'empty', 'filled'],
  pick: ['is', 'not', 'empty', 'filled'], many: ['has', 'hasnt', 'empty', 'filled'], checkbox: ['yes', 'no'],
};
export const blank = (): Line => ({ field: '', test: 'is', value: [] });

export function kindOf(api: Api, f: Field): Kind {
  const k = api.kind(f);
  if (['number', 'currency', 'percent', 'auto_number', 'decimal', 'duration'].includes(k)) return 'number';
  if (k === 'date' || k === 'datetime') return 'date';
  if (['picklist', 'stage', 'lookup'].includes(k)) return 'pick';
  if (k === 'multi_picklist' || k === 'multi_lookup') return 'many';
  if (k === 'checkbox') return 'checkbox';
  return k === 'long_text' || k === 'rich_text' ? 'words' : 'text';
}
export const testsOf = (api: Api, f: Field) => tests[kindOf(api, f)];
export const picks = (api: Api, f: Field | undefined) => !!f && ['pick', 'many'].includes(kindOf(api, f));
export const asked = (test: Test) => !['empty', 'filled', 'yes', 'no', 'changed'].includes(test);

export function testSaid(kind: Kind, test: Test): string {
  return {
    changed: t('flow.op.changed', 'changed'), is: t('flow.op.is', 'is'), not: t('flow.op.not', 'is not'), has: kind === 'many' ? t('flow.op.includes', 'includes') : t('flow.op.contains', 'contains'), hasnt: kind === 'many' ? t('flow.op.leaves_out', 'does not include') : t('flow.op.lacks', 'does not contain'),
    empty: t('flow.op.empty', 'is empty'), filled: t('flow.op.filled', 'is filled in'), yes: t('flow.op.ticked', 'is ticked'), no: t('flow.op.not_ticked', 'is not ticked'),
    '>': kind === 'date' ? t('flow.op.after', 'is after') : t('flow.op.over', 'is over'), '<': kind === 'date' ? t('flow.op.before', 'is before') : t('flow.op.under', 'is under'), '>=': t('flow.op.least', 'is at least'), '<=': t('flow.op.most', 'is at most'),
  }[test];
}

/** The fields a line may ask of, by name. */
export function askable(api: Api, o: Obj): Field[] {
  return o.fields.filter(f => !f.name.startsWith('has_manual_') && !['rank', 'names'].includes(f.type)).sort((a, b) => collate(a.label, b.label));
}

/** What a field may hold, where its values are a list of its own. */
export function valuesOf(api: Api, o: Obj, f: Field): { value: unknown; label: string; of?: string }[] | undefined {
  const paths = (api.cat()?.pipelines ?? []).filter(p => p.object === o.name);
  if (f.type === 'stage') return paths.flatMap(p => p.stages.map(s => ({ value: s.id, label: s.name, of: paths.length > 1 ? p.name : undefined })));
  return f.values?.length ? f.values.filter(v => v.is_active).map(v => ({ value: v.value, label: v.label })) : undefined;
}

/** One value in words. A record's name is asked for as it is first wanted. */
export function valueSaid(api: Api, f: Field | undefined, v: unknown): string {
  if (!f || v === '' || v == null) return String(v ?? '');
  if (f.lookup && /^\d+$/.test(String(v))) return called(api, f.lookup, Number(v));
  if (f.type === 'stage') return api.stage(Number(v))?.name ?? String(v);
  if (api.kind(f) === 'duration' && typeof v === 'number') return api.spelled(v);
  if (api.kind(f) === 'currency') return api.money(Number(v));
  if (api.kind(f) === 'percent') return `${num(Number(v))}%`;
  return f.values?.find(x => x.value === v)?.label ?? String(v);
}
/** One value as it is typed. */
export function typed(api: Api, f: Field, v: unknown): string {
  if (typeof v !== 'number') return kindOf(api, f) === 'date' ? String(v ?? '').slice(0, 10) : String(v ?? '');
  return f.type === 'stage' ? api.stage(v)?.name ?? '' : api.kind(f) === 'duration' ? api.spelled(v) : String(api.kind(f) === 'currency' ? api.fromMinor(v) : v);
}
export const valuesSaid = (api: Api, f: Field | undefined, all: unknown[]) => either(all.map(v => valueSaid(api, f, v)));

export function filterOf(l: Line, many: boolean): Filter {
  const { field, value } = l, one = value.length > 1 ? undefined : value[0];
  const any = (op: string): Filter => (value.length > 1 ? { field, op: 'in', value } : { field, op, value: one }), none = (f: Filter) => ({ op: 'not', value: [f] }) as unknown as Filter;
  switch (l.test) {
    case 'empty': return { field, op: 'blank' };
    case 'filled': return { field, op: 'not_blank' };
    case 'yes': case 'no': return { field, op: '=', value: l.test === 'yes' };
    case 'is': return any('=');
    case 'not': return value.length > 1 ? none(any('=')) : { field, op: '!=', value: one };
    case 'has': return many ? any('includes') : { field, op: 'contains', value: one };
    case 'hasnt': return none(filterOf({ ...l, test: 'has' }, many));
  }
  return { field, op: l.test, value: one };
}

export function lineOf(api: Api, o: Obj | undefined, f: Filter): Line | undefined {
  if (f.op === 'not' && Array.isArray(f.value) && f.value.length === 1) {
    const inner = lineOf(api, o, f.value[0]);
    return inner?.test === 'is' ? { ...inner, test: 'not' } : inner?.test === 'has' ? { ...inner, test: 'hasnt' } : undefined;
  }
  const field = o?.fields.find(x => x.name === f.field);
  if (!field || typeof f.value === 'string' && /^=|\{\{|^me$/.test(f.value)) return undefined;
  const kind = kindOf(api, field), value = Array.isArray(f.value) ? f.value : f.value == null || f.value === '' ? [] : [f.value];
  const test = ({ blank: 'empty', not_blank: 'filled', '!=': 'not', contains: 'has', includes: 'has', in: kind === 'many' ? 'has' : 'is', '=': kind === 'checkbox' ? (f.value === true || f.value === 1 ? 'yes' : 'no') : 'is' } as Record<string, Test>)[f.op] ?? f.op;
  return tests[kind].includes(test as Test) ? { field: field.name, test: test as Test, value: kind === 'checkbox' ? [] : value } : undefined;
}

/** Several lines, all of which hold or any of which does, among what else is asked. */
export function linesOf(api: Api, o: Obj | undefined, all: Filter[]): { lines: Line[]; any: boolean; others: Filter[] } {
  const group = all.find(f => f.op === 'or' && Array.isArray(f.value) && f.value.every((x: Filter) => lineOf(api, o, x)));
  if (group) return { lines: group.value.map((x: Filter) => lineOf(api, o, x)!), any: true, others: all.filter(f => f !== group) };
  const read = all.map(f => lineOf(api, o, f));
  return { lines: read.filter(l => !!l), any: false, others: all.filter((_, i) => !read[i]) };
}
export function filtersOf(api: Api, o: Obj, lines: Line[], any: boolean, others: Filter[]): Filter[] {
  const said = lines.filter(l => l.field).map(l => filterOf(l, kindOf(api, o.fields.find(f => f.name === l.field)!) === 'many'));
  return [...(any && said.length > 1 ? [{ op: 'or', value: said } as unknown as Filter] : said), ...others];
}

const unquote = (v: string) => /^"((?:[^"\\]|\\.)*)"$/s.exec(v.trim())?.[1].replace(/\\(.)/g, '$1');
function split(text: string, by: string): string[] {
  const out: string[] = [];
  let depth = 0, inQuote = false, from = 0;
  for (let i = 0; i < text.length; i++) {
    const c = text[i];
    if (inQuote) inQuote = c === '\\' ? (i++, true) : c !== '"';
    else if (c === '"') inQuote = true;
    else if (c === '(') depth++;
    else if (c === ')') depth--;
    else if (!depth && text.startsWith(by, i)) {
      out.push(text.slice(from, i));
      from = i + by.length;
      i = from - 1;
    }
  }
  return [...out, text.slice(from)].map(s => s.trim());
}

/** A formula as lines, where it says no more than lines can: 'changed' is one a formula alone asks. */
export function linesIn(api: Api, o: Obj, text: string): { lines: Line[]; any: boolean } | undefined {
  text = symbols(text).trim();
  for (const [by, any] of [['||', true], ['&&', false]] as const) {
    const within = new RegExp(`^${any ? 'OR' : 'AND'}\\s*\\((.*)\\)$`, 'is').exec(text)?.[1];
    const parts = within !== undefined && split(within, ')').length === 1 ? split(within, ',') : split(text, by);
    if (parts.length > 1) {
      const lines = parts.map(p => lineIn(api, o, p));
      return lines.every(l => l) ? { lines: lines as Line[], any } : undefined;
    }
  }
  const one = lineIn(api, o, text);
  return one ? { lines: [one], any: false } : undefined;
}
function lineIn(api: Api, o: Obj, text: string): Line | undefined {
  const flat = (s: string) => s.toLowerCase().replace(/[_\s]/g, ''), call = (fn: string, s: string) => new RegExp(`^${fn}\\s*\\(\\s*(.*?)\\s*\\)$`, 'is').exec(s)?.[1];
  const named = (word: string) => o.fields.find(f => f.name.toLowerCase() === word.trim().toLowerCase()) ?? o.fields.find(f => flat((f as { alias?: string }).alias ?? '') === flat(word) || flat(f.label) === flat(word) || (!f.is_custom && flat(f.name) === flat(word)));
  const has = (f: Field | undefined, test: Test, value: unknown[] = []) => (f && testsOf(api, f).includes(test) ? { field: f.name, test, value } : undefined);
  let m: string | undefined;
  const not = call('NOT', text);
  if (not !== undefined) {
    if ((m = call('ISBLANK', not)) !== undefined) return has(named(m), 'filled');
    const inner = lineIn(api, o, not), to = inner && ({ is: 'not', has: 'hasnt', yes: 'no' } as Partial<Record<Test, Test>>)[inner.test];
    return to && { ...inner, test: to };
  }
  if ((m = call('ISBLANK', text)) !== undefined) return has(named(m), 'empty');
  if ((m = call('ISCHANGED', text)) !== undefined && named(m)) return { field: named(m)!.name, test: 'changed', value: [] };
  for (const fn of ['ISPICKVAL', 'INCLUDES', 'CONTAINS']) {
    if ((m = call(fn, text)) === undefined) continue;
    const [name, raw] = split(m, ','), f = named(name), said = unquote(raw ?? '');
    const value = f && said !== undefined ? (valuesOf(api, o, f)?.find(v => v.value === said || v.label === said)?.value ?? (picks(api, f) ? undefined : said)) : undefined;
    return value === undefined ? undefined : has(f, fn === 'ISPICKVAL' ? 'is' : 'has', [value]);
  }
  for (const [op, test] of [['>=', '>='], ['<=', '<='], ['<>', 'not'], ['!=', 'not'], ['==', 'is'], ['=', 'is'], ['>', '>'], ['<', '<']] as [string, Test][]) {
    const sides = split(text, op), f = sides.length === 2 ? named(sides[0]) : undefined;
    if (sides.length !== 2) continue;
    if (!f) return undefined;
    const raw = sides[1], kind = kindOf(api, f), day = /^DATE\s*\(\s*(\d{4})\s*,\s*(\d{1,2})\s*,\s*(\d{1,2})\s*\)$/i.exec(raw);
    if (kind === 'number' && /^-?[\d.]+$/.test(raw)) return has(f, test, [api.kind(f) === 'percent' ? +(+raw * 100).toFixed(4) : api.kind(f) === 'currency' ? api.toMinor(+raw) : +raw]);
    if (kind === 'date' && day) return has(f, test, [`${day[1]}-${day[2].padStart(2, '0')}-${day[3].padStart(2, '0')}`]);
    return kind === 'text' && unquote(raw) !== undefined ? has(f, test, [unquote(raw)]) : undefined;
  }
  const bare = named(text);
  return bare && kindOf(api, bare) === 'checkbox' ? has(bare, 'yes') : undefined;
}
