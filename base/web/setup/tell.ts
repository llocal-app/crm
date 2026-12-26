import type { Api, Field, Rec } from '../api';
import { hourOf, monthName, num, span, weekdayName, zoneLabel } from '../format';
import { t } from '../i18n';
import type { Said } from '../manifest';
import type { Meaning } from '../marks/marks';
import type { AuditLine, Hours, Rights } from './api';
import { labelled } from './formula';
import { Area, own } from './kind';

export interface Change { what: string; was?: string; now?: string; steps?: [boolean[], boolean[]] }
export interface Told { verb: string; object?: string; glyph?: Meaning; thing: string; where?: string; link?: string[]; query?: Rec; changes: Change[] }

const pages: Record<string, Area> = {
  object: { label: () => t('launcher.objects', 'Objects') },
  field: { label: () => t('formula.fields', 'Fields') },
  rule: { label: () => t('audit.part_rules', 'Rules') },
  sections: { label: () => t('audit.part_sections', 'Sections') },
  access: { label: () => t('setup.page.access', 'Access') },
  export: { label: () => t('setup.page.export', 'Export') },
  pipeline: { label: () => t('setup.page.pipelines', 'Pipelines') },
  duplicate_rule: { label: () => t('audit.part_duplicates', 'Duplicate rules') },
  people: { label: () => t('setup.page.people', 'People') },
  person: { label: () => t('setup.page.people', 'People') },
  company: { label: () => t('setup.page.company', 'Company'), glyph: 'calendar', thing: () => t('audit.the_company', 'The company'), link: ['/setup', 'company'] },
  flow: { label: () => t('setup.page.flows', 'Flows'), glyph: 'flow', where: () => t('setup.page.flows', 'Flows'), link: ['/setup', 'flows'] },
  webhook: { label: () => t('audit.part_addresses', 'Addresses'), glyph: 'web', where: () => t('audit.part_addresses', 'Addresses'), link: ['/setup', 'flows', 'webhooks'], quiet: true },
  emoji: { label: () => t('editor.emoji', 'Emoji'), glyph: 'emoji', quiet: true },
};
export const area = (name: string): Area | undefined => own().areas[name] ?? pages[name];

const names: Record<string, Said> = {
  label: () => t('setup.field.label', 'Label'), plural_label: () => t('audit.plural', 'Plural'), help: () => t('setup.field.help', 'Help'), default_value: () => t('setup.field.starts_as', 'Starts as'),
  is_required: () => t('marks.required', 'Required'), is_unique: () => t('setup.fields.unique', 'Unique'), is_tracked: () => t('setup.fields.history', 'History'), is_searchable: () => t('audit.is_searchable', 'Searched'),
  is_indexed: () => t('audit.is_indexed', 'Filtered often'), formula: () => t('setup.type.formula', 'Formula'), values: () => t('setup.field.values', 'Values'), controlling_field: () => t('audit.controlling', 'Shown by'),
  name: () => t('common.name', 'Name'), default_access: () => t('audit.sees', 'Sees'), currency: () => t('company.currency_word', 'Currency'), time_zone: () => t('company.zone_word', 'Time zone'), hours: () => t('company.hours', 'Hours'),
  is_active: () => t('audit.running', 'Running'), version: () => t('about.version', 'Version'), languages: () => t('audit.languages', 'Languages'),
  fiscal_year_month: () => t('audit.fiscal_year_month', 'Fiscal year starts'), week_start: () => t('audit.week_start', 'Week starts'), largest_file: () => t('company.file', 'Largest attachment, in MB'), emoji_open: () => t('company.emoji', 'Everyone may add emoji'),
};
const verbs: Record<string, Said> = {
  made: () => t('audit.made', 'made'), changed: () => t('audit.changed', 'changed'), removed: () => t('audit.removed', 'removed'), restored: () => t('audit.restored', 'restored'), erased: () => t('audit.erased', 'erased'),
};
const title = (s: string) => s.charAt(0).toUpperCase() + s.slice(1);
const human = (name: string) => title(name.replace(/__c$/, '').replace(/_/g, ' '));
const nameOf = (key: string) => (own().words[key] ?? names[key])?.() ?? human(key);
const steps = (r: Rights | undefined) => [!!r?.read, !!r?.read && r.create, !!r?.read && r.edit, !!r?.read && r.delete];
const gone = () => t('audit.gone', 'gone');
const onOff = (v: unknown) => (v ? t('audit.on', 'on') : t('audit.off', 'off'));
const right = (v: unknown) => (v === 'hidden' ? t('setup.field.hidden', 'Hidden') : v === 'read_only' ? t('setup.field.see', 'See') : t('setup.field.change', 'Change'));

function week(hours: Hours[]): string {
  if (!hours.length) return t('audit.closed', 'Closed every day');
  const said = (h: Hours) => t('audit.range', '{from} to {to}', { from: hourOf(h.from_minute), to: hourOf(h.to_minute) });
  const runs: { from: number; to: number; span: string }[] = [];
  for (const h of [...hours].sort((a, b) => ((a.weekday + 6) % 7) - ((b.weekday + 6) % 7))) {
    const last = runs.at(-1);
    if (last && last.span === said(h) && (last.to + 1) % 7 === h.weekday) last.to = h.weekday;
    else runs.push({ from: h.weekday, to: h.weekday, span: said(h) });
  }
  return runs.map(r => `${r.to === r.from ? weekdayName(r.from) : t('audit.range', '{from} to {to}', { from: weekdayName(r.from), to: weekdayName(r.to) })}, ${r.span}`).join('; ');
}

function word(v: unknown, key = ''): string {
  if (key === 'week_start' && v === 0) return t('audit.week_lang', 'as each person’s language has it');
  if (v === null || v === undefined || v === '') return t('audit.nothing', 'nothing');
  if (key === 'fiscal_year_month') return monthName(+v, true);
  if (key === 'week_start') return weekdayName(+v);
  if (key === 'tax_rate') return t('audit.percent', '{n}%', { n: num(+v) });
  if (key.endsWith('_minutes')) return span(+v);
  if (typeof v === 'boolean') return key === 'is_active' ? onOff(v) : v ? t('audit.yes', 'yes') : t('audit.no', 'no');
  if (key === 'hours') return week(v as Hours[]);
  if (Array.isArray(v)) return t('audit.items', '{n, plural, one {# item} other {# items}}', { n: v.length });
  if (key === 'time_zone') return zoneLabel(String(v));
  if (typeof v === 'object') return t('audit.set', '{n} set', { n: Object.keys(v as object).length });
  if (key === 'default_access') return v === 'private' ? t('audit.own', 'Own') : t('audit.all_records', 'All');
  const text = String(v);
  return text.length > 36 ? text.slice(0, 34) + '…' : text;
}

interface Section { label: string; fields: string[] }
function moved(was: Section[], now: Section[], named: (field: string) => string): Change[] {
  const order = (secs: Section[]) => secs.flatMap(sec => sec.fields.map(f => ({ f, sec: sec.label })));
  const same = (a: ReturnType<typeof order>, b: ReturnType<typeof order>) => a.length === b.length && a.every((x, i) => x.f === b[i].f && x.sec === b[i].sec);
  const [a, b] = [order(was), order(now)], what = t('launcher.sections', 'Sections');
  const section = t('audit.section', 'Section'), labels = (secs: Section[]) => secs.map(sec => sec.label);
  const out: Change[] = [...labels(now).filter(l => !labels(was).includes(l)).map(l => ({ what: section, now: l })), ...labels(was).filter(l => !labels(now).includes(l)).map(l => ({ what: section, was: l, now: gone() }))];
  if (same(a, b)) return out;
  const at = b.findIndex(x => a.some(y => y.f === x.f) && same(a.filter(y => y.f !== x.f), b.filter(y => y.f !== x.f)));
  if (at >= 0) {
    const field = named(b[at].f), above = b[at - 1]?.sec === b[at].sec ? b[at - 1] : undefined;
    return [...out, { what: t('audit.moved', 'Moved'), now: above ? t('audit.moved_below', '{field} below {other}', { field, other: named(above.f) }) : t('audit.moved_top', '{field} to the top of {section}', { field, section: b[at].sec }) }];
  }
  const has = (secs: typeof a, f: string) => secs.some(x => x.f === f), page = (on: boolean) => (on ? t('audit.on_page', 'on the page') : t('audit.off_page', 'off the page'));
  const placed = [...new Set([...a, ...b].map(x => x.f))].filter(f => has(a, f) !== has(b, f)).slice(0, 4).map(f => ({ what: named(f), was: page(has(a, f)), now: page(has(b, f)) }));
  return [...out, ...(placed.length ? placed : [{ what: t('audit.reordered', 'Reordered'), now: t('audit.the_fields', 'the fields') }])];
}

interface Stage { name: string; probability?: number; category: string; is_active: boolean; needs: string[] }
function restaged(was: Stage[], now: Stage[], label: (field: string) => string): Change[] {
  const out: Change[] = [], stage = t('audit.stage', 'Stage'), in_ = (list: Stage[], n: string) => list.some(x => x.name === n), pct = (n = 0) => t('audit.percent', '{n}%', { n });
  for (const st of now) {
    const old = was.find(x => x.name === st.name);
    if (!old) { out.push({ what: stage, now: st.probability == null ? st.name : t('audit.stage_at', '{stage} at {n}%', { stage: st.name, n: st.probability }) }); continue; }
    if (old.probability !== st.probability) out.push({ what: t('audit.chance', '{stage}’s chance', { stage: st.name }), was: pct(old.probability), now: pct(st.probability) });
    if (old.is_active !== st.is_active) out.push({ what: st.name, was: onOff(old.is_active), now: onOff(st.is_active) });
    const need = t('audit.required_from', 'required from {stage}', { stage: st.name }), free = t('audit.not_required', 'not required');
    for (const f of st.needs.filter(n => !old.needs.includes(n))) out.push({ what: label(f), was: free, now: need });
    for (const f of old.needs.filter(n => !st.needs.includes(n))) out.push({ what: label(f), was: need, now: free });
  }
  for (const st of was.filter(x => !in_(now, x.name))) out.push({ what: stage, was: st.name, now: gone() });
  const kept = now.filter(x => in_(was, x.name)).map(x => x.name), order = was.filter(x => in_(now, x.name)).map(x => x.name), first = kept.find((n, i) => order[i] !== n);
  const place = (list: string[]) => t('audit.place', 'place {n}', { n: list.indexOf(first!) + 1 });
  return first ? [...out, { what: first, was: place(order), now: place(kept) }] : out;
}

export function tell(l: AuditLine, api: Api): Told {
  const [head, rest] = l.target.split(/\.(.*)/s), shared = own().shared, both = head === shared?.name, o = api.object(both ? shared!.on[0] : head);
  const d = (l.detail ?? {}) as Rec, was = (typeof d['was'] === 'object' && d['was']) || {}, now = (typeof d['now'] === 'object' && d['now']) || {};
  const field = (name: string) => o?.fields.find(f => f.name === name), label = (name: string) => field(name)?.label ?? human(name);
  const words = (v: unknown) => (Array.isArray(v) && v.length && v.every(x => x && typeof x === 'object' && 'value' in x) ? (v as { label?: string; value: string }[]).map(x => x.label || x.value) : v);
  const lines = (k: string, a: unknown, b: unknown) => {
    const say = (v: string) => (k === 'rules' ? v.replace(/ · (-?\d+)$/, (_, n: string) => `, ${+n < 0 ? n : '+' + n}`) : v);
    const [x, y] = [((a ?? []) as string[]).map(say), ((b ?? []) as string[]).map(say)], left = x.filter(v => !y.includes(v)), come = y.filter(v => !x.includes(v));
    return Array.from({ length: Math.max(left.length, come.length) }, (_, i) => ({ what: nameOf(k), was: left[i], now: come[i] ?? gone() }));
  };
  const changed = (say = word) => (l.operation !== 'changed' ? [] : Object.keys(now).filter(k => JSON.stringify(was[k] ?? null) !== JSON.stringify(now[k] ?? null)).flatMap(k => {
    const a = words(was[k]) ?? (typeof now[k] === 'boolean' ? false : null), b = words(now[k]);
    return Array.isArray(b) && typeof (b[0] ?? (a as string[] | null)?.[0]) === 'string' ? lines(k, a, b) : [{ what: nameOf(k), was: a === null || a === '' ? undefined : say(a, k), now: say(b, k) }];
  }));
  const valued = (f: Field | undefined) => (v: unknown, k = ''): string => {
    if (v && k === 'default_value' && f) return f.values?.find(x => x.value === v)?.label ?? (api.kind(f) === 'currency' && /^-?\d+$/.test(String(v)) ? api.money(+v) : word(v, k));
    if (v && k === 'controlling_field') return label(String(v));
    return v && k === 'formula' && o ? word(labelled(o.fields, String(v))) : word(v, k);
  };
  const running = (a: unknown, b: unknown) => ({ what: nameOf('is_active'), was: onOff(a), now: onOff(b) });
  const out: Told = { verb: verbs[l.operation]?.() ?? l.operation, thing: l.target, changes: [] };
  switch (own().areas[l.area] ? '' : l.area) {
    case 'object':
      return { ...out, object: head, thing: o?.plural_label ?? was['plural_label'] ?? human(head), link: ['/setup', 'objects', head], changes: changed() };
    case 'field':
      return { ...out, object: o?.name, thing: field(rest)?.label ?? was['label'] ?? now['label'] ?? human(rest ?? head), where: both ? shared!.label() : o?.plural_label ?? human(head), link: ['/setup', 'objects', o?.name ?? head], query: { field: rest }, changes: changed(valued(field(rest))) };
    case 'rule':
      return { ...out, object: head, thing: rest ?? t('audit.a_rule', 'a rule'), where: o?.plural_label, link: ['/setup', 'objects', head], query: { tab: 'rules' } };
    case 'sections':
      return { ...out, object: head, thing: t('audit.the_page', 'The page'), where: o?.plural_label, link: ['/setup', 'objects', head], query: { tab: 'sections' }, changes: moved(d['was'] ?? [], d['now'] ?? [], label) };
    case 'access': {
      const at: Told = { ...out, object: o && head, glyph: o ? undefined : 'access', thing: rest ? label(rest) : t('setup.page.access', 'Access'), where: o?.plural_label, link: ['/setup', 'access'] };
      if (rest) return { ...at, changes: [...new Set([...Object.keys(was), ...Object.keys(now)])].filter(role => right(was[role]) !== right(now[role])).map(role => ({ what: title(role), was: right(was[role]), now: right(now[role]) })) };
      const before: Record<string, Rights> = was['rights'] ?? {}, after: Record<string, Rights> = now['rights'] ?? {}, sees = 'default_access';
      const reach = (r: Rights | undefined) => (r?.view_all ? t('audit.every_record', 'Every record') : t('audit.their_own', 'Their own'));
      return { ...at, changes: [...(now[sees] && now[sees] !== was[sees] ? [{ what: nameOf(sees), was: word(was[sees], sees), now: word(now[sees], sees) }] : []),
        ...Object.keys(after).filter(role => JSON.stringify(before[role] ?? null) !== JSON.stringify(after[role])).map((role): Change => {
          const both: [boolean[], boolean[]] = [steps(before[role]), steps(after[role])];
          return JSON.stringify(both[0]) === JSON.stringify(both[1]) ? { what: title(role), was: reach(before[role]), now: reach(after[role]) } : { what: title(role), steps: both };
        })] };
    }
    case 'pipeline':
      return { ...out, object: head, thing: String(now['name'] ?? rest ?? t('audit.a_pipeline', 'A pipeline')), where: o?.plural_label, link: ['/setup', 'pipelines'], changes: l.operation !== 'changed' ? [] : [
        ...(was['name'] && was['name'] !== now['name'] ? [{ what: nameOf('name'), was: String(was['name']), now: String(now['name']) }] : []),
        ...(was['is_active'] !== now['is_active'] ? [running(was['is_active'], now['is_active'])] : []), ...restaged(was['stages'] ?? [], now['stages'] ?? [], label)] };
    case 'flow':
      return { ...out, ...page(l), changes: 'is_active' in d ? [running(!d['is_active'], d['is_active'])] : [] };
    case 'duplicate_rule':
      return { ...out, object: o && head, glyph: o ? undefined : 'merge', thing: rest ?? l.target, where: o?.plural_label, link: ['/setup', 'duplicates'] };
  }
  const at = area(l.area);
  return at?.glyph ? { ...out, ...page(l), changes: at.quiet ? [] : changed() } : out;
}

const page = (l: AuditLine) => { const { glyph, link, thing, where } = area(l.area)!; return { glyph, link, thing: thing?.() ?? l.target, where: where?.() }; };
