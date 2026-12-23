import { Component, input, output } from '@angular/core';
import { Api, Field, Filter, Obj, linkedApps } from '../api';
import { hourOf, list, money, num } from '../format';
import { Args, Part, parts, slot, t } from '../i18n';
import { words as filtered } from '../list/filters';
import { Face } from '../marks/marks';
import { FlowSpec, Step, Way } from '../setup/api';
import { symbols } from '../setup/formula';
import { activities, kind, own, ownCondition, ownStep, ownTrigger, runsFor, settles, verbOf, wayOf } from './kinds';
import { Line, asked, kindOf, lineOf, testSaid, valueSaid } from './lines';
import { simple, timesSaid } from './times';
import { joins, sourceOf } from './tree';

export interface Word { k: 'text' | 'chip' | 'code' | 'person' | 'team' | 'need'; v: string; noun?: boolean }
export interface Names { user(id: number): string; team(id: number): string; role(name: string): string; webhook(id: number): string; own(kind: string): (id: number) => string; teams(id: number): string; slack(id: string, named?: string): string }

export const txt = (v: string): Word => ({ k: 'text', v });
export const chip = (v: string): Word => ({ k: 'chip', v });
export const need = (v: string): Word => ({ k: 'need', v });
export const lacks = (v: string): Word => ({ k: 'need', v, noun: true });
export const vowel = (word: string) => (/^[aeiou]/i.test(word) ? 'yes' : 'no');
export function told(words: Record<string, Word | Word[]>, say: (at: Args) => Part[]): Word[] {
  return say(Object.fromEntries(Object.keys(words).map(k => [k, slot(k)]))).flatMap(p => (p.slot ? words[p.slot] : p.text!.trim() ? txt(p.text!.trim()) : []));
}
export const slackName = (channels: { id: string; name: string }[] | undefined, id: string, named?: string) => {
  const name = channels?.find(x => x.id === id)?.name ?? named;
  return name ? '#' + name : t('flow.a_slack_channel', 'a Slack channel');
};

export function fieldOf(api: Api, o: Obj, path: string): { field: Field; label: string } | undefined {
  const parts = path.split('.'), flat = (s: string) => s.toLowerCase().replace(/[_\s]/g, '');
  let at: Obj | undefined = o, label = '';
  for (const [i, part] of parts.entries()) {
    const want = flat(part), last = i === parts.length - 1;
    const f: Field | undefined = at?.fields.find(x => flat(x.name) === want || flat((x as { alias?: string }).alias ?? '') === want || (!last && (flat(x.name) === want + 'id' || flat((x as { alias?: string }).alias ?? '') === want + 'id')))
      ?? (last ? at?.fields.find(x => flat(x.label) === want) : undefined);
    if (!f) return undefined;
    if (last) return { field: f, label: label ? `${label} ${f.label.toLowerCase()}` : f.label };
    label = f.label;
    at = f.lookup ? api.object(f.lookup) : undefined;
  }
  return undefined;
}

function split(text: string, by: string): string[] {
  const out: string[] = [];
  let depth = 0, quote = '', from = 0;
  for (let i = 0; i < text.length; i++) {
    const c = text[i];
    if (quote) quote = c === quote ? '' : quote;
    else if (c === '"' || c === "'") quote = c;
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
function balanced(text: string) {
  let depth = 0;
  for (const c of text) if ((depth += c === '(' ? 1 : c === ')' ? -1 : 0) < 0) return false;
  return depth === 0;
}
const inside = (text: string, fn: string) => (new RegExp(`^${fn}\\s*\\((.*)\\)$`, 'is').exec(text)?.[1] ?? undefined);
const ops: [string, () => string][] = [['>=', () => t('flow.op.least', 'is at least')], ['<=', () => t('flow.op.most', 'is at most')], ['<>', () => t('flow.op.not', 'is not')], ['!=', () => t('flow.op.not', 'is not')],
  ['==', () => t('flow.op.is', 'is')], ['=', () => t('flow.op.is', 'is')], ['>', () => t('flow.op.over', 'is over')], ['<', () => t('flow.op.under', 'is under')]];

function plain(api: Api, o: Obj, text: string): Word[] | undefined {
  text = symbols(text).trim();
  if (text.startsWith('(') && text.endsWith(')') && balanced(text.slice(1, -1))) return plain(api, o, text.slice(1, -1));
  for (const [by, word, fn] of [['||', t('flow.or', 'or'), 'OR'], ['&&', t('flow.and', 'and'), 'AND']] as const) {
    const parts = split(text, by).length > 1 ? split(text, by) : inside(text, fn) !== undefined ? split(inside(text, fn)!, ',') : [];
    if (parts.length > 1) {
      const said = parts.map(p => plain(api, o, p));
      return said.every(s => s) ? said.flatMap((s, i) => (i ? [txt(word), ...s!] : s!)) : undefined;
    }
  }
  const named = (path: string) => fieldOf(api, o, path.trim());
  const value = (raw: string, f?: Field): Word | undefined => {
    raw = raw.trim();
    const quoted = /^"(.*)"$|^'(.*)'$/s.exec(raw);
    if (quoted) return chip(quoted[1] ?? quoted[2] ?? '');
    if (/^-?[\d.]+$/.test(raw)) return chip(f && api.kind(f) === 'currency' ? money(+raw, api.cat()!.company.currency, 0) : f && api.kind(f) === 'percent' ? `${num(+raw * 100)}%` : raw);
    if (/^(true|false)$/i.test(raw)) return chip(yes(raw.toLowerCase() === 'true'));
    const was = inside(raw, 'PRIORVALUE');
    if (was !== undefined) return named(was) ? txt(t('flow.op.was', 'what it was')) : undefined;
    return named(raw) ? chip(named(raw)!.label) : undefined;
  };
  let m: string | undefined;
  if (/^ISNEW\s*\(\s*\)$/i.test(text)) return [txt(t('flow.op.new', 'it is new'))];
  if ((m = inside(text, 'ISCHANGED')) !== undefined && named(m)) return [chip(named(m)!.label), txt(t('flow.op.changed', 'changed'))];
  if ((m = inside(text, 'ISBLANK')) !== undefined && named(m)) return [chip(named(m)!.label), txt(t('flow.op.empty', 'is empty'))];
  if ((m = inside(text, 'NOT')) !== undefined) {
    const blank = inside(m.trim(), 'ISBLANK');
    if (blank !== undefined && named(blank)) return [chip(named(blank)!.label), txt(t('flow.op.filled', 'is filled in'))];
    return named(m) ? [txt(t('flow.op.isnt', 'it isn’t')), chip(named(m)!.label)] : undefined;
  }
  if ((m = inside(text, 'ISPICKVAL')) !== undefined) {
    const [path, v] = split(m, ',');
    return named(path) && v && value(v) ? [chip(named(path)!.label), txt(t('flow.op.is', 'is')), value(v)!] : undefined;
  }
  for (const [op, word] of ops) {
    const sides = split(text, op);
    if (sides.length !== 2) continue;
    const left = named(sides[0]), right = value(sides[1], left?.field);
    return left && right ? [chip(left.label), txt(word()), right] : undefined;
  }
  return named(text) ? [chip(named(text)!.label)] : undefined;
}
export function condition(api: Api, object: string | undefined, text: string): Word[] {
  const o = api.object(object ?? '');
  return (o && plain(api, o, text)) || [{ k: 'code', v: text }];
}

const joiner = (n: number) => (n ? [txt(t('flow.and', 'and'))] : []);
/** Conditions in words: `found`, those that say which records a step finds, as the list's own filters are said, but for a record's name. */
export function matches(api: Api, object: string | undefined, all: Filter[] | undefined, names: Names, found = false): Word[] {
  const o = api.object(object ?? '');
  return (all ?? []).flatMap((f, i) => [...joiner(i), ...matchWords(api, o, f, names, found)]);
}
function matchWords(api: Api, o: Obj | undefined, f: Filter, names: Names, found = false): Word[] {
  const its = ownCondition(f.field), l = its || found && !o?.fields.find(x => x.name === f.field)?.lookup ? undefined : lineOf(api, o, f);
  if (its) return its.says(f, api, names);
  if (l) return lineWords(api, o!, l);
  if (f.field === '@files') return [txt(f.op === 'some' ? t('flow.match.files', 'it has files') : t('flow.match.no_files', 'it has no files'))];
  if (f.field === '@person') {
    const what = f.op === 'in_team' ? names.team(+f.value) : f.op === 'has_role' ? names.role(f.value) : o?.fields.find(x => x.name === f.value)?.label ?? String(f.value ?? '');
    return told({ what: chip(what) }, at => parts('flow.match.person', 'whoever set it off {how, select, in_team {is in} has_role {is} is_not {is not its} other {is its}} {what}', { ...at, how: f.op }));
  }
  if (f.field.includes('{{')) return [chip(f.field), txt(comparing(f.op)), ...(['blank', 'not_blank'].includes(f.op) ? [] : [chip(String(f.value ?? ''))])];
  if (['some', 'all', 'none'].includes(f.op)) {
    const j = o && joins(api, o.name).find(x => x.over === f.field), inner = matches(api, j?.to.name, f.value as Filter[], names, true);
    return [txt(f.op === 'some' ? t('flow.match.some', 'some of its') : f.op === 'all' ? t('flow.match.all', 'all its') : t('flow.match.none', 'none of its')), chip(j?.label.toLowerCase() ?? f.field), ...(inner.length ? [txt(t('flow.where', 'where')), ...inner] : [])];
  }
  if (Array.isArray(f.value) && ['or', 'and', 'not'].includes(f.op)) return (f.value as Filter[]).flatMap((one, i) => [...(i || f.op === 'not' ? [txt(f.op === 'or' ? t('flow.or', 'or') : f.op === 'not' ? t('flow.match.not', 'not') : t('flow.and', 'and'))] : []), ...matchWords(api, o, one, names, found)]);
  const said = o ? filtered(api, o, f) : [f.field, String(f.value ?? '')];
  return [chip(said[0]), txt(said[1])];
}
function lineWords(api: Api, o: Obj, l: Line): Word[] {
  const f = o.fields.find(x => x.name === l.field)!, value = l.value.length ? l.value.flatMap((v, i) => [...(i ? [txt(t('flow.or', 'or'))] : []), chip(valueSaid(api, f, v))]) : [lacks(t('flow.need.value', 'a value'))];
  return [chip(f.label), txt(testSaid(kindOf(api, f), l.test)), ...(asked(l.test) ? value : [])];
}
export const comparing = (op: string) => ({ '=': t('flow.op.is', 'is'), '!=': t('flow.op.not', 'is not'), '>': t('flow.op.over', 'is over'), '<': t('flow.op.under', 'is under'), '>=': t('flow.op.least', 'is at least'), '<=': t('flow.op.most', 'is at most'),
  contains: t('flow.op.contains', 'contains'), matches: t('flow.op.matches', 'matches the pattern'), blank: t('flow.op.empty', 'is empty'), not_blank: t('flow.op.filled', 'is filled in') } as Record<string, string>)[op] ?? op;

export function asks(api: Api, object: string | undefined, w: Pick<Way, 'if' | 'match'>, names: Names): Word[] {
  const by = w.if?.trim() ? condition(api, object, w.if) : [], more = matches(api, object, w.match, names);
  return [...by, ...(by.length && more.length ? joiner(1) : []), ...more];
}

export function which(api: Api, s: Step, at: { object?: string; found?: string; made?: string }, names: Names): Word[] {
  const to = api.object(sourceOf(api, s, at) ?? ''), where = matches(api, to?.name, s.where, names, true);
  const what = s.over === 'found' ? txt(t('flow.each.found', 'of what was looked up')) : s.over === 'made' ? txt(t('flow.each.made', 'of what was just made'))
    : s.over ? chip(joins(api, at.object ?? '').find(j => j.over === s.over)?.label ?? s.over) : to ? chip(to.plural_label) : need(t('flow.need.which', 'Choose which records'));
  const way = wayOf(s, at.object);
  if (way) return way.step.where![0].value === s.where![0].value ? [chip(way.label()), ...matches(api, to?.name, s.where!.slice(1), names, true)] : where;
  return [what, ...(where.length ? [txt(t('flow.where', 'where')), ...where] : [])];
}

export function when(api: Api, spec: FlowSpec, names: Names): Word[] {
  const often = runsFor().find(r => r[0] === spec.runs && r[0] !== 'each');
  return [...starts(api, spec, names), ...(often ? [chip(t('flow.runs_chip', '{runs, select, once {once per record} day {once a day per record} other {once a week per record}}', { runs: often[0] }))] : [])];
}
function starts(api: Api, spec: FlowSpec, names: Names): Word[] {
  const d = spec.trigger_detail ?? {}, field = api.field(spec.object ?? '', d.field ?? ''), named = d.field && chip(field?.label ?? d.field);
  switch (spec.trigger) {
    case 'made': return [txt(t('flow.on.made', 'is made'))];
    case 'changed': return d.fields?.length ? told({ fields: d.fields.flatMap((f, i) => [...(i ? [txt(t('flow.or', 'or'))] : []), chip(api.field(spec.object ?? '', f)?.label ?? f)]) }, at => parts('flow.says.changes', 'changes its {fields}', at)) : [txt(t('flow.on.changed', 'changes'))];
    case 'assigned': return [txt(t('flow.on.assigned', 'is assigned'))];
    case 'linked': case 'unlinked': return [txt(spec.trigger === 'linked' ? t('flow.on.linked', 'is linked') : t('flow.on.unlinked', 'is unlinked')), ...(d.value ? [txt(t('flow.as', 'as')), chip(String(d.value))] : [])];
    case 'called': return [txt(spec.object ? t('flow.on.called', 'when its address is called') : t('flow.on.called_alone', 'When its address is called'))];
    case 'set_up': return d.kinds?.length ? told({ what: settles().filter(k => d.kinds!.includes(k[0])).flatMap((k, i) => [...(i ? [txt(t('flow.or', 'or'))] : []), chip(k[1])]) }, at => parts('flow.says.set_up', 'When something changes in {what}', at)) : [txt(t('flow.on.set_up', 'When a setting changes'))];
    case 'made_or_changed': return [txt(t('flow.on.either', 'is made or changes'))];
    case 'field_becomes': {
      if (!named) return told({ field: lacks(t('flow.need.field', 'a field')) }, at => parts('flow.says.becomes_any', 'changes {field} to a value', at));
      const [from, to] = [d.from, d.value].map(v => v != null && v !== ''), many = field && kindOf(api, field) === 'many';
      return told({ field: named, fields: named, from: valuesOf(api, field, d.from), value: valuesOf(api, field, d.value) }, at =>
        !from && !to ? parts('flow.says.changes', 'changes its {fields}', at)
        : many ? (!from ? parts('flow.says.gets', 'gets {value} in its {field}', at) : !to ? parts('flow.says.loses', 'loses {from} from its {field}', at) : parts('flow.says.swaps', 'gets {value} and loses {from} in its {field}', at))
        : !from ? parts('flow.says.becomes', 'changes {field} to {value}', at) : !to ? parts('flow.says.leaves', 'changes {field} from {from}', at) : parts('flow.says.becomes_from', 'changes {field} from {from} to {value}', at));
    }
    case 'date_near': {
      const n = Math.abs(d.days ?? 0), far = !n ? t('flow.says.on_day', 'on the day of') : d.days! > 0 ? t('flow.says.before', '{n, plural, one {# day} other {# days}} before', { n }) : t('flow.says.after', '{n, plural, one {# day} other {# days}} after', { n });
      return told({ far: chip(far), date: named || lacks(t('flow.need.date', 'a date')), hour: chip(hourOf((d.hour ?? 0) * 60)) }, at => parts('flow.says.date', 'is {far} {date} at {hour}', at));
    }
    case 'time_of_day': return [...(spec.object ? [txt(t('flow.is_looked_at', 'is looked at'))] : []), chip(timesSaid(simple(d), !spec.object)), ...(d.since ? [txt(t('flow.if_changed', 'if it changed since'))] : [])];
    case 'activity': {
      const kinds = d.kinds?.length ? d.kinds.flatMap((k, i) => [...(i ? [txt(t('flow.or', 'or'))] : []), chip(activities().find(a => a[0] === k)?.[1] ?? k)]) : [chip(t('flow.any_activity', 'any activity'))];
      const words = d.words?.length ? [txt(t('flow.saying', 'saying')), ...d.words.flatMap((w, i) => [...(i ? [txt(t('flow.or', 'or'))] : []), chip(w)])] : [];
      const many = d.at_least ? [chip(t('flow.at_least_n', '{n, plural, one {# time} other {at least # times}} in {days, plural, one {a day} other {# days}}', { n: d.at_least, days: d.days ?? 0 }))] : [];
      return [txt(t('flow.has', 'has')), ...kinds, ...words, ...many];
    }
    case 'by_hand': return [txt(t('flow.is_run_by_hand', 'is run by hand'))];
    case 'deleted': return [txt(t('flow.on_deleted', 'is deleted'))];
    case 'restored': return [txt(t('flow.on_restored', 'is restored'))];
    case 'any_change': return [txt(t('flow.on_any', 'is made, changed, deleted or restored'))];
  }
  return ownTrigger(spec.trigger)?.says(d, { name: names.own(spec.trigger), names, api, object: api.object(spec.object ?? '') }) ?? [txt(spec.trigger)];
}

const valuesOf = (api: Api, f: Field | undefined, v: unknown): Word[] => (Array.isArray(v) ? v : [v]).flatMap((one, i) => [...(i ? [txt(t('flow.or', 'or'))] : []), chip(one == null ? t('filters.empty', 'empty') : shownValue(api, f, one))]);

const pool = (s: Step, names: Names): Word => (s.here ? chip(own().kept!.people!()) : { k: 'team', v: names.team(s.round!) });
export function whom(s: Step, names: Names, api?: Api, o?: Obj): Word[] {
  if (s.person) return [chip(t('flow.who_did', 'whoever set it off'))];
  if (s.users?.length) return s.users.flatMap((u, i) => [...(i ? [txt(t('flow.or', 'or'))] : []), { k: 'person', v: names.user(u) } as Word]);
  if (s.field) return [chip((api && o && fieldOf(api, o, s.field)?.label) ?? s.field)];
  if (s.owner) return [chip(own().owner?.word() ?? t('flow.the_owner', 'the owner'))];
  if (s.manager) return [chip(t('flow.the_manager', 'the owner’s manager'))];
  if (s.user) return [{ k: 'person', v: names.user(s.user) }];
  if (s.round || s.here) return told({ team: pool(s, names) }, at => parts('flow.says.in_turn', '{team} in turn', at));
  if (s.team) return [{ k: 'team', v: names.team(s.team) }];
  if (s.role) return [chip(t('flow.every_role', 'every {role}', { role: names.role(s.role) }))];
  return [s.do === 'assign' ? lacks(own().kept ? t('flow.need.person', 'a person you choose') : t('flow.need.team', 'a team you choose')) : need(t('flow.need.whom', 'Choose whom'))];
}
const short = (text: string, n = 56) => (text.length > n ? text.slice(0, n - 1) + '…' : text);
const yes = (on: boolean) => (on ? t('audit.yes', 'yes') : t('audit.no', 'no'));

export function lasting(days = 0, hours = 0) {
  const d = days + Math.floor(hours / 24), h = hours % 24;
  return list([d ? t('flow.n_days', '{n, plural, one {# day} other {# days}}', { n: d }) : '', h ? t('flow.hours', '{n, plural, one {# hour} other {# hours}}', { n: h }) : ''].filter(Boolean));
}

export const flowValues = (): Record<string, string> => ({
  'person.name': t('flow.value.person', 'Who set it off'), now: t('flow.value.now', 'Now'), today: t('flow.value.today', 'Today'), 'record.url': t('flow.value.url', 'Its address'),
  'change.field': t('flow.value.changed', 'What changed'), 'change.from': t('flow.value.from', 'What it was'), 'change.to': t('flow.value.to', 'What it is now'),
  'comment.body': t('flow.value.comment', 'What was said'), 'comment.author.name': t('flow.value.author', 'Who said it'), 'sent.name': t('flow.value.sent', 'Something the call sent'),
  'setup.name': t('flow.value.set_name', 'What changed'), 'setup.did': t('flow.value.set_did', 'Made, changed or removed'),
  'answer.body': t('flow.value.answer', 'What the call answered'), 'answer.status': t('flow.value.status', 'Its status'), 'found.size': t('flow.value.count', 'How many were looked up'), 'made.last.url': t('flow.value.made', 'The address of what was made'),
});

/** What a value between braces is, as people read it: a field by its label, however it is reached, as {{issue.reporter.displayName}} is the Reporter. */
function valueNamed(api: Api, o: Obj | undefined, path: string): string {
  const known = flowValues()[path] ?? own().values?.[path]?.(), [of, ...rest] = path.split('.');
  if (known) return known;
  const label = o && [path, rest.join('.'), rest.slice(0, -1).join('.')].map(p => p && fieldOf(api, o, p)?.label).find(Boolean);
  if (label) return rest.length && /[A-Z]/.test(of) ? `${of.replace(/[A-Z]/g, c => ' ' + c.toLowerCase())}, ${label.toLowerCase()}` : label;
  return path.replace(/^input\.(.)(.*)$/, (_, a: string, b: string) => a.toUpperCase() + b.replace(/_/g, ' '));
}
function merged(api: Api, o: Obj | undefined, text: string): Word[] {
  const out: Word[] = [];
  for (const [i, part] of text.split(/\{\{\s*([^}]+?)\s*\}\}/).entries()) {
    if (i % 2) out.push(chip(valueNamed(api, o, part)));
    else if (part.trim()) out.push(txt(part.trim()));
  }
  return out;
}
export function quoted(api: Api, o: Obj | undefined, text: string): Word[] {
  const w = merged(api, o, text);
  if (!w.length) return w;
  if (w[0].k === 'text') w[0] = txt('“' + w[0].v);
  else w.unshift(txt('“'));
  const end = w.length - 1;
  if (w[end].k === 'text') w[end] = txt(w[end].v + '”');
  else w.push(txt('”'));
  return w;
}
export function shownValue(api: Api, f: Field | undefined, v: unknown): string {
  if (f?.type === 'stage' || f?.lookup) return list((Array.isArray(v) ? v : [v]).map(one => valueSaid(api, f, one)));
  if (f?.values?.length) return String(v).split(';').map(x => f.values!.find(o => o.value === x)?.label ?? x).join(', ');
  if (f && api.kind(f) === 'checkbox') return yes(v === true || v === 1 || v === 'true');
  return String(v);
}
function given(api: Api, o: Obj | undefined, v: unknown, field?: Field): Word | Word[] {
  if (typeof v === 'string' && v.includes('{{')) return merged(api, o, v);
  if (v === '' || v == null || Array.isArray(v) && !v.length) return lacks(t('flow.need.value', 'a value'));
  if (typeof v !== 'string' || !v.startsWith('=')) return chip(shownValue(api, field, v));
  const f = v.slice(1).trim(), days = /^TODAY\(\)\s*([+-])\s*(\d+)$/i.exec(f);
  if (/^id$/i.test(f)) return chip(t('flow.this_record', 'this record'));
  if (/^TODAY\(\)$/i.test(f)) return chip(t('flow.today', 'today'));
  if (days) return chip(days[1] === '+' ? t('flow.from_today', '{time} from today', { time: lasting(+days[2]) }) : t('flow.before_today', '{time} before today', { time: lasting(+days[2]) }));
  const named = o && fieldOf(api, o, f);
  return named ? chip(named.label) : { k: 'code', v: short(f, 40) };
}

export function does(api: Api, spec: FlowSpec, s: Step, names: Names, brief = false, seen: { found?: string; made?: string } = {}): Word[] {
  const its = api.object(spec.object ?? ''), and = txt(t('flow.and', 'and'));
  switch (s.do) {
    case 'set': case 'create': {
      const object = s.do === 'create' ? s.object : spec.object, o = api.object(object ?? '');
      const entries = Object.entries(s.values ?? {}).slice(0, brief ? (s.do === 'set' ? 1 : 0) : 4);
      const sets = entries.flatMap(([name, v], i) => {
        const f = o?.fields.find(x => x.name === name);
        return [...(i ? [and] : []), ...told({ field: chip(f?.label ?? name), value: given(api, o, v, f) }, at => parts('flow.says.set', '{field} to {value}', at))];
      });
      if (s.do === 'set') return sets.length ? sets : [need(t('flow.need.pick_field', 'Choose a field'))];
      return o ? [txt(t('flow.says.a_record', '{vowel, select, yes {an} other {a}} {object}', { vowel: vowel(o.label), object: o.label.toLowerCase() })), ...(sets.length ? [txt(t('flow.says.with', 'with')), ...sets] : [])] : [need(t('flow.need.pick_object', 'Choose what to make'))];
    }
    case 'tell': {
      const where = [...(s.slack ? [chip(names.slack(s.slack, s.slack_name))] : []), ...(s.teams ? [chip(names.teams(s.teams))] : [])];
      const who = where.length && !(s.user || s.owner || s.manager || s.team || s.role || s.person || s.field || s.users?.length) ? [] : [...whom(s, names, api, its), ...(s.in_slack ? [txt(t('flow.in_slack_too', 'in Slack too'))] : [])];
      const once = s.once_per && (s.slack || s.in_slack) ? [chip(t('flow.at_most_once', '{per, select, hour {at most once an hour} day {at most once a day} other {at most once a week}}', { per: s.once_per }))] : [];
      return [...who, ...(who.length && where.length ? [and] : []), ...where, ...(brief ? [] : s.message ? quoted(api, its, s.message) : [need(t('flow.need.message', 'Say what'))]), ...once];
    }
    case 'assign': return (s.round || s.here) && s.how === 'fewest'
      ? told({ team: pool(s, names) }, at => parts('flow.says.fewest', 'it to whoever in {team} has fewest open', at))
      : (s.round || s.here) && s.how === 'random' ? told({ team: pool(s, names) }, at => parts('flow.says.random', 'it to anyone in {team}, at random', at))
      : told({ whom: whom(s, names, api, its) }, at => parts('flow.says.assign', 'it to {whom}', at));
    case 'if': return [];
    case 'clone': {
      const sets = Object.keys(s.values ?? {}).length;
      return [txt(t('flow.says.clone', 'this {object, lower}{n, plural, =0 {} one {, with # field changed} other {, with # fields changed}}', { object: its?.label ?? '', n: sets }))];
    }
    case 'delete': return [txt(t('flow.says.delete', 'this {object, lower}', { object: its?.label ?? '' }))];
    case 'each': case 'link': case 'unlink': case 'find': {
      const words = which(api, s, { object: spec.object, ...seen }, names);
      return s.do === 'link' ? told({ which: words }, at => parts('flow.says.link', 'it to {which}', at)) : s.do === 'unlink' ? told({ which: words }, at => parts('flow.says.unlink', 'it from {which}', at)) : words;
    }
    case 'watch': case 'unwatch': return whom(s, names, api, its);
    case 'mail': if (!ownStep('mail')) return [...(s.address ? [chip(s.address)] : whom(s, names, api, its)), ...(brief ? [] : s.subject ? quoted(api, its, s.subject) : [need(t('flow.need.mail_subject', 'Give it a subject'))])]; break;
    case 'comment': case 'log': return s.message ? quoted(api, its, brief ? short(s.message) : s.message) : [need(t('flow.need.words', 'Say what to write'))];
    case 'keep': return s.name ? told({ name: chip(s.name), value: s.message?.startsWith('=') ? { k: 'code', v: short(s.message.slice(1), 40) } : merged(api, its, s.message ?? '') }, at => parts('flow.says.keep', '{value} as {name}', at)) : [need(t('flow.need.name', 'Give it a name'))];
    case 'wait': {
      const open = s.open_hours ? [txt(t('flow.counting_open', 'counting open hours'))] : [], long = s.days || s.hours ? chip(lasting(s.days, s.hours)) : need(t('flow.need.long', 'Say how long'));
      if (s.holds !== undefined) return [txt(t('flow.until_it', 'until')), ...(s.holds.trim() ? condition(api, spec.object, s.holds) : [need(t('flow.say_condition', 'Write the condition'))]), txt(t('flow.at_most', 'at most')), long, ...open];
      return s.until ? [txt(t('flow.until_it', 'until')), ...[given(api, its, '=' + s.until)].flat()] : [long, ...(long.k === 'chip' ? open : [])];
    }
    case 'branch': return s.if?.trim() ? condition(api, spec.object, s.if) : [need(t('flow.say_condition', 'Write the condition'))];
    case 'ask': return told({ whom: whom(s, names, api, its) }, at => parts('flow.says.ask', '{whom} to approve', at));
    case 'call': return [s.webhook ? chip(names.webhook(s.webhook)) : need(t('flow.need.address', 'Choose an address'))];
    case 'elsewhere': return s['tool'] ? told({ what: chip(s['title']), there: txt(linkedApps().find(a => a.slug === s['app'])?.name ?? s['app']) }, at => parts('flow.says.elsewhere', '{what} in {there}', at)) : [need(t('flow.need.tool', 'Choose what to do there'))];
  }
  return ownStep(s.do)?.says(s, { name: names.own(s.do), names, api, object: its, brief }) ?? [];
}

export function sentence(api: Api, spec: FlowSpec, names: Names, brief = true, short = false): Word[] {
  const o = api.object(spec.object ?? '');
  const criteria = short ? about(spec.criteria) : spec.criteria;
  const head: Word[] = o ? [txt(t('flow.says.when', 'When {vowel, select, yes {an} other {a}} {object}', { vowel: vowel(o.label), object: o.label.toLowerCase() })), ...when(api, spec, names)] : when(api, spec, names);
  const steps = saidSteps(api, spec, spec.steps, names, brief);
  const only = asks(api, spec.object, { if: criteria, match: spec.match }, names);
  const words = [...head, ...(only.length ? [txt(t('flow.and', 'and')), ...only] : []), txt(':'), ...steps];
  return words.map((w, i) => (w.k === 'text' && words[i + 1]?.v === ':' ? txt(w.v + ':') : w)).filter(w => w.v !== ':')
    .reduce<Word[]>((out, w) => (w.k === 'text' && out.at(-1)?.k === 'text' ? [...out.slice(0, -1), txt(`${out.at(-1)!.v} ${w.v}`)] : [...out, w]), []);
}
function saidSteps(api: Api, spec: FlowSpec, steps: Step[], names: Names, brief: boolean): Word[] {
  return steps.filter(s => !s.off).flatMap((s, i) => {
    const inside = s.do === 'each' ? { ...spec, object: sourceOf(api, s, { object: spec.object }) } : spec, first = i ? 'no' : 'yes', and = txt(t('flow.and', 'and'));
    if (s.do === 'if') return (s.ways ?? []).slice(0, 1).flatMap(w => [txt(t('flow.says.if', '{first, select, yes {} other {then }}if', { first })), ...asks(api, spec.object, w, names), ...saidSteps(api, spec, w.steps, names, brief), ...(s.ways!.length > 1 ? [txt(t('flow.says.if_not', 'or if not, something else'))] : [])]);
    const only = s.do === 'branch' ? [] : asks(api, spec.object, s, names);
    const on = s.on ? txt(t('flow.says.on', '{first, select, yes {} other {then }}{on, select, approved {if approved} rejected {if rejected} yes {if so} other {if not}}', { first, on: s.on })) : undefined;
    // What a step waits on comes before what it does: a sentence cut short may leave out the deed, never that it is held to something.
    const held = on ? [on, ...(only.length ? [and, ...only] : [])] : only.length ? [txt(t('flow.says.if', '{first, select, yes {} other {then }}if', { first })), ...only] : [];
    return [...held, txt(t('flow.says.step', '{first, select, yes {} other {then }}{verb, lower}', { first: held.length ? 'yes' : first, verb: verbOf(s) })), ...does(api, spec, s, names, brief), ...(s.steps?.length ? saidSteps(api, inside, s.steps, names, brief) : [])];
  });
}
function about(criteria: string): string {
  const parts: string[] = [];
  let depth = 0, from = 0;
  for (let i = 0; i < criteria.length; i++) {
    if (criteria[i] === '(') depth++;
    else if (criteria[i] === ')') depth--;
    else if (!depth && criteria.startsWith('&&', i)) (parts.push(criteria.slice(from, i)), (from = i + 2));
  }
  const kept = [...parts, criteria.slice(from)].filter(p => !/\b(ISNEW|ISCHANGED|PRIORVALUE)\s*\(/i.test(p));
  return kept.length ? kept.map(p => p.trim()).join(' && ') : criteria;
}
export function line(api: Api, spec: FlowSpec, names: Names): string {
  return sentence(api, spec, names).map(x => x.v).join(' ').replace(/“ /g, '“').replace(/ ([,.;:!?”])/g, '$1') + '.';
}

@Component({
  selector: 'app-words',
  imports: [Face],
  host: { class: 'fw-w' },
  template: `@for (w of words(); track $index) {@switch (w.k) {
    @case ('text') {<span>{{ w.v }}</span>} @case ('chip') {<span class="chip">{{ w.v }}</span>} @case ('code') {<code>{{ w.v }}</code>}
    @case ('person') {<span class="chip"><app-face [name]="w.v" size="sm" />{{ w.v }}</span>} @case ('team') {<span class="chip"><app-face [name]="w.v" size="sm" [team]="true" />{{ w.v }}</span>}
    @case ('need') {
      @if (choices()) {<select class="chip need" [attr.aria-label]="w.v" (change)="chose.emit(+$any($event.target).value)"><option value="0" selected disabled>{{ w.v }}</option>@for (c of choices(); track c.id) {<option [value]="c.id">{{ c.name }}</option>}</select>}
      @else {<span class="chip need">{{ w.v }}</span>}
    }
  }}`,
})
export class Words {
  readonly words = input.required<Word[]>();
  readonly choices = input<{ id: number; name: string }[]>();
  readonly chose = output<number>();
}
