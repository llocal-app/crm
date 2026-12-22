import { Component, input, output } from '@angular/core';
import { Api, Field, Obj } from '../api';
import { money } from '../format';
import { Face, Meaning } from '../marks/marks';
import { t } from '../i18n';
import { FlowSpec, Step } from '../setup/api';
import { symbols } from '../setup/formula';

// A flow is read as sentences: When, If, Then. This turns what the server keeps (a trigger
// and its detail, a formula, a step) into the words and chips of one sentence. A condition
// too tangled to say plainly is shown as it was written.

/** A piece of a sentence: plain words, a value in a chip, a formula as written, a person, a team, or what is still to be chosen. */
export interface Word { k: 'text' | 'chip' | 'code' | 'person' | 'team' | 'need'; v: string }
/** The names a sentence needs that the flow keeps only by number. */
export interface Names { user(id: number): string; team(id: number): string; role(name: string): string; template(id: number): string; webhook(id: number): string; form(id: number): string; skill(id: number): string; sequence(id: number): string; teams(id: number): string; slack(id: string, named?: string): string }

const txt = (v: string): Word => ({ k: 'text', v });
/** A Slack channel by its name: as Slack lists it now, else as the step kept it when it was picked. */
export const slackName = (channels: { id: string; name: string }[] | undefined, id: string, named?: string) => {
  const name = channels?.find(x => x.id === id)?.name ?? named;
  return name ? '#' + name : t('flow.a_slack_channel', 'a Slack channel');
};
const chip = (v: string): Word => ({ k: 'chip', v });

export const triggers = (): [string, string][] => [
  ['made', 'is made'], ['changed', 'changes'], ['made_or_changed', 'is made or changes'], ['field_becomes', 'changes a field to a value'],
  ['date_near', 'has a date coming or gone'], ['form', 'comes in by a form'], ['activity', t('flow.on_activity', 'has an activity logged')],
  ['response_time', t('flow.on_promise', 'has a promise warn or break')], ['by_hand', t('flow.on_hand', 'is run by hand')], ['time_of_day', 'Every day, at a time'],
  ['deleted', t('flow.on_deleted', 'is deleted')], ['restored', t('flow.on_restored', 'is restored')], ['any_change', t('flow.on_any', 'is made, changed, deleted or restored')],
];
/** The activities a flow may start on, as its chips name them. */
export const activities = (): [string, string][] => [['email_in', t('flow.mail_in', 'Mail in')], ['email_out', t('flow.mail_out', 'Mail out')], ['call', t('flow.call', 'Call')], ['meeting', t('flow.meeting', 'Meeting')], ['note', t('flow.note', 'Note')], ['chat_in', t('flow.chat_in', 'Slack in')], ['chat_out', t('flow.chat_out', 'Slack out')]];
/** How often Slack is told of one record, at most. */
export const oncePer = (): [string, string][] => [['', t('flow.once_each', 'Every time')], ['hour', t('flow.once_hour', 'An hour')], ['day', t('flow.once_day', 'A day')], ['week', t('flow.once_week', 'A week')]];
/** How often a flow runs for one record. */
export const runsFor = (): [string, string][] => [['each', t('flow.runs_each', 'Each time')], ['once', t('flow.runs_once', 'Once')], ['day', t('flow.runs_day', 'Once a day')], ['week', t('flow.runs_week', 'Once a week')]];
/** The promises a case keeps. */
export const metrics = (): [string, string][] => [['', t('flow.any_promise', 'Any promise')], ['first_reply', t('flow.first_reply', 'First reply')], ['next_reply', t('flow.next_reply', 'Next reply')], ['resolution', t('flow.resolution', 'Resolution')]];
/** What a step can do: its verb, its glyph, and how the Add menu names it. */
export const kinds = (): { do: string; verb: string; glyph: Meaning; add: string }[] => [
  { do: 'assign', verb: 'Assign', glyph: 'assign', add: 'Assign it' }, { do: 'tell', verb: 'Tell', glyph: 'tell', add: 'Tell someone' },
  { do: 'task', verb: 'Create', glyph: 'task', add: 'Create a task' },
  { do: 'set', verb: 'Set', glyph: 'edit', add: 'Set a field' }, { do: 'create', verb: 'Make', glyph: 'new', add: 'Make a record' },
  { do: 'mail', verb: 'Send', glyph: 'mail', add: 'Send an email' }, { do: 'wait', verb: 'Wait', glyph: 'wait', add: 'Wait' },
  { do: 'ask', verb: 'Ask', glyph: 'ask', add: 'Ask for approval' }, { do: 'call', verb: 'Call', glyph: 'out', add: 'Call an address' },
  { do: 'skills', verb: 'Needs', glyph: 'skill', add: 'Say what skills it needs' },
  { do: 'enrol', verb: t('flow.enrol', 'Enrol'), glyph: 'sequence', add: t('flow.add_enrol', 'Enrol in a sequence') },
  { do: 'branch', verb: t('flow.branch', 'If'), glyph: 'if', add: t('flow.add_branch', 'If, Otherwise') },
];
export const kind = (name: string) => kinds().find(k => k.do === name) ?? { do: name, verb: name, glyph: 'flow' as Meaning, add: name };
export const article = (word: string) => (/^[aeiou]/i.test(word) ? 'an' : 'a');
export const hour = (h: number, m = 0) => `${h % 12 || 12}${m ? ':' + String(m).padStart(2, '0') : ''} ${h < 12 ? 'AM' : 'PM'}`;

/** A field as a formula names it: by its name, or the name Salesforce gives it; through a lookup, "Contact.Email". */
function fieldOf(api: Api, o: Obj, path: string): { field: Field; label: string } | undefined {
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

/** Splits at the top level only: never inside brackets or quotes. */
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
/** Brackets that close what they open, never dipping below where they began. */
function balanced(text: string) {
  let depth = 0;
  for (const c of text) if ((depth += c === '(' ? 1 : c === ')' ? -1 : 0) < 0) return false;
  return depth === 0;
}
const inside = (text: string, fn: string) => (new RegExp(`^${fn}\\s*\\((.*)\\)$`, 'is').exec(text)?.[1] ?? undefined);
const ops: [string, string][] = [['>=', 'is at least'], ['<=', 'is at most'], ['<>', 'is not'], ['!=', 'is not'], ['==', 'is'], ['=', 'is'], ['>', 'is over'], ['<', 'is under']];

/** A condition in plain words, or undefined when it is not one of the shapes that read plainly. */
function plain(api: Api, o: Obj, text: string): Word[] | undefined {
  text = symbols(text).trim();
  if (text.startsWith('(') && text.endsWith(')') && balanced(text.slice(1, -1))) return plain(api, o, text.slice(1, -1));
  for (const [by, word, fn] of [['||', 'or', 'OR'], ['&&', 'and', 'AND']] as const) {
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
    if (/^-?[\d.]+$/.test(raw)) return chip(f && api.kind(f) === 'currency' ? money(+raw, api.cat()!.company.currency, 0) : f && api.kind(f) === 'percent' ? `${+(+raw * 100).toFixed(2)}%` : raw);
    if (/^(true|false)$/i.test(raw)) return chip(raw.toLowerCase() === 'true' ? 'yes' : 'no');
    const was = inside(raw, 'PRIORVALUE');
    if (was !== undefined) return named(was) ? txt('what it was') : undefined;
    return named(raw) ? chip(named(raw)!.label) : undefined;
  };
  let m: string | undefined;
  if (/^ISNEW\s*\(\s*\)$/i.test(text)) return [txt('it is new')];
  if ((m = inside(text, 'ISCHANGED')) !== undefined && named(m)) return [chip(named(m)!.label), txt('changed')];
  if ((m = inside(text, 'ISBLANK')) !== undefined && named(m)) return [chip(named(m)!.label), txt('is empty')];
  if ((m = inside(text, 'NOT')) !== undefined) {
    const blank = inside(m.trim(), 'ISBLANK');
    if (blank !== undefined && named(blank)) return [chip(named(blank)!.label), txt('is filled in')];
    return named(m) ? [txt('it isn’t'), chip(named(m)!.label)] : undefined;
  }
  if ((m = inside(text, 'ISPICKVAL')) !== undefined) {
    const [path, v] = split(m, ',');
    return named(path) && v && value(v) ? [chip(named(path)!.label), txt('is'), value(v)!] : undefined;
  }
  for (const [op, word] of ops) {
    const sides = split(text, op);
    if (sides.length !== 2) continue;
    const left = named(sides[0]), right = value(sides[1], left?.field);
    return left && right ? [chip(left.label), txt(word), right] : undefined;
  }
  return named(text) ? [chip(named(text)!.label)] : undefined;
}
/** A condition as a sentence's words; as it was written when it does not read plainly. */
export function condition(api: Api, object: string | undefined, text: string): Word[] {
  const o = api.object(object ?? '');
  return (o && plain(api, o, text)) || [{ k: 'code', v: text }];
}

/** When the flow starts, after "A lead" (or by itself, for a time of day), and how often for a record when not each time. */
export function when(api: Api, spec: FlowSpec, names: Names): Word[] {
  const often = runsFor().find(r => r[0] === spec.runs && r[0] !== 'each');
  return [...starts(api, spec, names), ...(often ? [chip(t('flow.runs_chip', '{runs, select, once {once per record} day {once a day per record} other {once a week per record}}', { runs: often[0] }))] : [])];
}
function starts(api: Api, spec: FlowSpec, names: Names): Word[] {
  const d = spec.trigger_detail ?? {}, label = (f?: string) => api.field(spec.object ?? '', f ?? '')?.label ?? f ?? '';
  switch (spec.trigger) {
    case 'made': return [txt('is made')];
    case 'changed': return [txt('changes')];
    case 'made_or_changed': return [txt('is made or changes')];
    case 'field_becomes': return d.field ? [txt('changes'), chip(label(d.field)), txt('to'), d.value === undefined || d.value === '' ? { k: 'need', v: 'a value' } : chip(shownValue(api, api.field(spec.object ?? '', d.field), d.value))] : [txt('changes'), { k: 'need', v: 'a field' }, txt('to a value')];
    case 'date_near': return [txt('is'), chip(!d.days ? 'on the day of' : `${Math.abs(d.days)} ${Math.abs(d.days) === 1 ? 'day' : 'days'} ${d.days > 0 ? 'before' : 'after'}`), d.field ? chip(label(d.field)) : { k: 'need', v: 'a date' }, txt('at'), chip(hour(d.hour ?? 0))];
    case 'form': return [txt('comes in by'), d.form ? chip(names.form(d.form)) : { k: 'need', v: 'a form' }];
    case 'time_of_day': return [txt('Every day at'), chip(hour(d.hour ?? 0, d.minute ?? 0))];
    case 'activity': {
      const kinds = d.kinds?.length ? d.kinds.flatMap((k, i) => [...(i ? [txt(t('flow.or', 'or'))] : []), chip(activities().find(a => a[0] === k)?.[1] ?? k)]) : [chip(t('flow.any_activity', 'any activity'))];
      const words = d.words?.length ? [txt(t('flow.saying', 'saying')), ...d.words.flatMap((w, i) => [...(i ? [txt(t('flow.or', 'or'))] : []), chip(w)])] : [];
      const many = d.at_least ? [chip(t('flow.at_least_n', '{n, plural, one {# time} other {at least # times}} in {days, plural, one {a day} other {# days}}', { n: d.at_least, days: d.days ?? 0 }))] : [];
      return [txt(t('flow.has', 'has')), ...kinds, ...words, ...many];
    }
    case 'response_time': return [txt(t('flow.has', 'has')), chip(d.metric ? metrics().find(m => m[0] === d.metric)![1] : t('flow.any_promise_lower', 'a promise')), txt(d.warning ? t('flow.warn', 'about to break') : t('flow.breaks', 'broken'))];
    case 'by_hand': return [txt(t('flow.is_run_by_hand', 'is run by hand'))];
    case 'deleted': return [txt(t('flow.on_deleted', 'is deleted'))];
    case 'restored': return [txt(t('flow.on_restored', 'is restored'))];
    case 'any_change': return [txt(t('flow.on_any', 'is made, changed, deleted or restored'))];
  }
  return [txt(spec.trigger)];
}

/** Whom a step is for. */
function whom(s: Step, names: Names): Word[] {
  if (s.owner) return [chip('the owner')];
  if (s.manager) return [chip('the owner’s manager')];
  if (s.user) return [{ k: 'person', v: names.user(s.user) }];
  if (s.round) return [{ k: 'team', v: names.team(s.round) }, txt('in turn')];
  if (s.team) return [{ k: 'team', v: names.team(s.team) }];
  if (s.role) return [chip(`every ${names.role(s.role)}`)];
  return [{ k: 'need', v: s.do === 'assign' ? 'a team you choose' : 'Choose whom' }];
}
const short = (text: string, n = 56) => (text.length > n ? text.slice(0, n - 1) + '…' : text);

/** How long, as people say it: "2 days", "1 day and 4 hours". */
export function lasting(days = 0, hours = 0) {
  const d = days + Math.floor(hours / 24), h = hours % 24, say = (n: number, w: string) => `${n} ${w}${n === 1 ? '' : 's'}`;
  return [d ? say(d, 'day') : '', h ? say(h, 'hour') : ''].filter(Boolean).join(' and ');
}

/** Words between double braces are the record's fields: each said as its chip, the rest as written. */
function merged(api: Api, o: Obj | undefined, text: string): Word[] {
  const out: Word[] = [];
  for (const [i, part] of text.split(/\{\{\s*([^}]+?)\s*\}\}/).entries()) {
    if (i % 2) out.push(chip((o && fieldOf(api, o, part)?.label) ?? part));
    else if (part.trim()) out.push(txt(part.trim()));
  }
  return out;
}
/** A message as a quote, its fields in chips: the marks join the words beside them. */
function quoted(api: Api, o: Obj | undefined, text: string): Word[] {
  const w = merged(api, o, text);
  if (!w.length) return w;
  if (w[0].k === 'text') w[0] = txt('“' + w[0].v);
  else w.unshift(txt('“'));
  const end = w.length - 1;
  if (w[end].k === 'text') w[end] = txt(w[end].v + '”');
  else w.push(txt('”'));
  return w;
}
/** A value as a record shows it: a stage by its name, a picklist value by its label, yes or no. */
export function shownValue(api: Api, f: Field | undefined, v: unknown): string {
  if (f?.type === 'stage') return api.stage(Number(v))?.name ?? String(v);
  if (f?.values?.length) return String(v).split(';').map(x => f.values!.find(o => o.value === x)?.label ?? x).join(', ');
  if (f && api.kind(f) === 'checkbox') return v === true || v === 1 || v === 'true' ? 'yes' : 'no';
  return String(v);
}
/** A value a step gives a field: a formula said plainly where it reads so, else as written. */
function given(api: Api, o: Obj | undefined, v: unknown, field?: Field): Word {
  if (v === '' || v == null) return { k: 'need', v: 'a value' };
  if (typeof v !== 'string' || !v.startsWith('=')) return chip(shownValue(api, field, v));
  const f = v.slice(1).trim(), days = /^TODAY\(\)\s*([+-])\s*(\d+)$/i.exec(f);
  if (/^id$/i.test(f)) return chip('this record');
  if (/^TODAY\(\)$/i.test(f)) return chip('today');
  if (days) return chip(days[1] === '+' ? `${lasting(+days[2])} from today` : `${lasting(+days[2])} before today`);
  const named = o && fieldOf(api, o, f);
  return named ? chip(named.label) : { k: 'code', v: short(f, 40) };
}

/** What a step does, after its verb. Brief, for a card: the gist, without its message or every value. */
export function does(api: Api, spec: FlowSpec, s: Step, names: Names, brief = false): Word[] {
  const own = api.object(spec.object ?? '');
  switch (s.do) {
    case 'set': case 'create': {
      const object = s.do === 'create' ? s.object : spec.object, o = api.object(object ?? '');
      const entries = Object.entries(s.values ?? {}).slice(0, brief ? (s.do === 'set' ? 1 : 0) : 4);
      const sets = entries.flatMap(([name, v], i) => [...(i ? [txt('and')] : []), chip(o?.fields.find(f => f.name === name)?.label ?? name), txt('to'), given(api, o, v, o?.fields.find(f => f.name === name))]);
      if (s.do === 'set') return sets.length ? sets : [{ k: 'need', v: 'Choose a field' }];
      return o ? [txt(`${article(o.label)} ${o.label.toLowerCase()}`), ...(sets.length ? [txt('with'), ...sets] : [])] : [{ k: 'need', v: 'Choose what to make' }];
    }
    case 'mail': {
      const to = s.to && own ? fieldOf(api, own, s.to) : undefined;
      return [s.template ? chip(names.template(s.template)) : { k: 'need', v: 'Choose an email' }, txt('to'), to ? chip(to.label) : s.to ? { k: 'code', v: s.to } : txt('its email')];
    }
    case 'tell': {
      // People, and the channels it posts to: a Slack channel and a Teams channel by their names.
      const where = [...(s.slack ? [chip(names.slack(s.slack, s.slack_name))] : []), ...(s.teams ? [chip(names.teams(s.teams))] : [])];
      const who = where.length && !(s.user || s.owner || s.manager || s.team || s.role) ? [] : [...whom(s, names), ...(s.in_slack ? [txt(t('flow.in_slack_too', 'in Slack too'))] : [])];
      const once = s.once_per && (s.slack || s.in_slack) ? [chip(t('flow.at_most_once', '{per, select, hour {at most once an hour} day {at most once a day} other {at most once a week}}', { per: s.once_per }))] : [];
      return [...who, ...(who.length && where.length ? [txt(t('flow.and', 'and'))] : []), ...where, ...(brief ? [] : s.message ? quoted(api, own, s.message) : [{ k: 'need', v: 'Say what' } as Word]), ...once];
    }
    case 'assign': return s.round && s.how === 'fewest' ? [txt('it to whoever in'), { k: 'team', v: names.team(s.round) }, txt('has fewest open')] : [txt('it to'), ...whom(s, names)];
    case 'skills': return s.skills?.length ? s.skills.flatMap((k, i) => [...(i ? [txt('and')] : []), chip(names.skill(k))]) : [{ k: 'need', v: 'Choose skills' }];
    case 'task': {
      const subject = s.message ? quoted(api, own, s.message) : [{ k: 'need', v: 'Say what the task is' } as Word];
      const due = s.days ? chip(`in ${lasting(s.days)}`) : chip('the same day');
      return [txt('a task'), ...(brief ? [] : subject), txt('for'), ...whom(s, names), ...(brief ? [] : [txt('due'), due]), txt(`tied to this ${own?.label.toLowerCase() ?? 'record'}`)];
    }
    case 'wait': {
      const open = s.open_hours ? [txt(t('flow.counting_open', 'counting open hours'))] : [];
      if (s.holds !== undefined) return [txt(t('flow.until_it', 'until')), ...(s.holds.trim() ? condition(api, spec.object, s.holds) : [{ k: 'need', v: t('flow.say_condition', 'Write the condition') } as Word]), txt(t('flow.at_most', 'at most')), s.days || s.hours ? chip(lasting(s.days, s.hours)) : { k: 'need', v: 'Say how long' }, ...open];
      return s.until ? [txt('until'), given(api, own, '=' + s.until)] : s.days || s.hours ? [chip(lasting(s.days, s.hours)), ...open] : [{ k: 'need', v: 'Say how long' }];
    }
    case 'enrol': return [txt(t('flow.them_in', 'them in')), s.sequence ? chip(names.sequence(s.sequence)) : { k: 'need', v: t('flow.choose_sequence', 'Choose a sequence') }];
    case 'branch': return s.if?.trim() ? condition(api, spec.object, s.if) : [{ k: 'need', v: t('flow.say_condition', 'Write the condition') }];
    case 'ask': return [...whom(s, names), txt('to approve')];
    case 'call': return [s.webhook ? chip(names.webhook(s.webhook)) : { k: 'need', v: 'Choose an address' }];
  }
  return [];
}

/** A whole flow as one sentence's words, for a list: "When a lead is made: assign it to Sales in turn." */
export function sentence(api: Api, spec: FlowSpec, names: Names, brief = true, short = false): Word[] {
  const o = api.object(spec.object ?? '');
  const criteria = short ? about(spec.criteria) : spec.criteria;
  const head: Word[] = o ? [txt(`When ${article(o.label)} ${o.label.toLowerCase()}`), ...when(api, spec, names)] : when(api, spec, names);
  const steps = spec.steps.flatMap((s, i) => [txt(`${i ? 'then ' : ''}${kind(s.do).verb.toLowerCase()}`), ...does(api, spec, s, names, brief)]);
  const words = [...head, ...(criteria.trim() ? [txt('and'), ...condition(api, spec.object, criteria)] : []), txt(':'), ...steps];
  // Words run together as one piece of text between chips, so they wrap as a sentence does.
  return words.map((w, i) => (w.k === 'text' && words[i + 1]?.v === ':' ? txt(w.v + ':') : w)).filter(w => w.v !== ':')
    .reduce<Word[]>((out, w) => (w.k === 'text' && out.at(-1)?.k === 'text' ? [...out.slice(0, -1), txt(`${out.at(-1)!.v} ${w.v}`)] : [...out, w]), []);
}
/** A condition without its parts that ask what the save changed, which only repeat when the flow starts. */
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
/** The same sentence as plain text. */
export function line(api: Api, spec: FlowSpec, names: Names): string {
  return sentence(api, spec, names).map(x => x.v).join(' ') + '.';
}

/** A sentence's words, drawn: values in chips, people as faces, formulas as written, and what is still to be chosen in blue. */
@Component({
  selector: 'app-words',
  imports: [Face],
  host: { class: 'fw-w' },
  template: `@for (w of words(); track $index) {@switch (w.k) {
    @case ('text') {<span>{{ w.v }}</span>} @case ('chip') {<span class="chip">{{ w.v }}</span>} @case ('code') {<code>{{ w.v }}</code>}
    @case ('person') {<span class="chip"><crm-face [name]="w.v" size="sm" />{{ w.v }}</span>} @case ('team') {<span class="chip"><crm-face [name]="w.v" size="sm" [team]="true" />{{ w.v }}</span>}
    @case ('need') {
      @if (choices()) {<select class="chip need" [attr.aria-label]="w.v" (change)="chose.emit(+$any($event.target).value)"><option value="0" selected disabled>{{ w.v }}</option>@for (c of choices(); track c.id) {<option [value]="c.id">{{ c.name }}</option>}</select>}
      @else {<span class="chip need">{{ w.v }}</span>}
    }
  }}`,
})
export class Words {
  readonly words = input.required<Word[]>();
  /** What may fill the one thing still to be chosen, which is then the picker itself. */
  readonly choices = input<{ id: number; name: string }[]>();
  readonly chose = output<number>();
}
