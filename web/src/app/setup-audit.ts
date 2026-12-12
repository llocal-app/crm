import { Component, computed, inject, signal } from '@angular/core';
import { RouterLink } from '@angular/router';
import { Api, Rec, refusal } from './api';
import { first, isoDay, monthName, num, span, weekdayName, when } from './crm/format';
import { Agent, Face, Glyph, Meaning, Steps, Tile, Was } from './crm/marks';
import { AuditLine, Rights, SetupApi, stepsSaid, zoneName } from './setup-api';
import { t } from './i18n';
import { hour } from './setup-flow-words';
import { labelled } from './setup-formula';
import { Field } from './api';

const parts: Record<string, string> = {
  object: 'Objects', field: 'Fields', rule: 'Rules', sections: 'Sections', access: 'Access', pipeline: 'Pipelines', company: 'Company', scoring: 'Lead scoring',
  flow: 'Flows', webhook: 'Addresses', people: 'People', person: 'People',
};
const names: Record<string, string> = {
  label: 'Label', plural_label: 'Plural', help: 'Help', default_value: 'Starts as', is_required: 'Required', is_unique: 'Unique',
  warm: 'Warm from', hot: 'Hot from', rules: 'Rule', is_tracked: 'History', is_searchable: 'Searched', formula: 'Formula', values: 'Values', controlling_field: 'Shown by',
  name: 'Name', default_access: 'Sees', currency: 'Currency', time_zone: 'Time zone', hours: 'Hours', is_active: 'Running', version: 'Version',
};
/** The parts of Setup the trail's filter offers beside those above. */
const otherParts: Record<string, () => string> = {
  connection: () => t('audit.part_connection', 'Connections'), holiday: () => t('audit.part_holiday', 'Holidays'), sla: () => t('audit.part_sla', 'Response times'),
  duplicate_rule: () => t('audit.part_duplicates', 'Duplicate rules'), capture: () => t('audit.part_capture', 'Activity capture'),
};
/** What more of Setup's settings are called in the trail. */
const called: Record<string, () => string> = {
  fiscal_year_month: () => t('audit.fiscal_year_month', 'Fiscal year starts'), week_start: () => t('audit.week_start', 'Week starts'), tax_rate: () => t('audit.tax_rate', 'Tax rate'),
  quote_terms: () => t('audit.quote_terms', 'Quote terms'), is_indexed: () => t('audit.is_indexed', 'Filtered often'), languages: () => t('audit.languages', 'Languages'),
  first_reply_minutes: () => t('audit.first_reply', 'First reply within'), next_reply_minutes: () => t('audit.next_reply', 'Next reply within'),
  resolution_minutes: () => t('audit.resolution', 'Solved within'), warning_minutes: () => t('audit.warning', 'Warned before'), business_hours: () => t('audit.business_hours', 'In business hours'),
};
const verbs: Record<string, string> = { made: 'made', changed: 'changed', removed: 'removed', restored: 'restored', erased: 'erased' };
/** A field gone from the catalog, by the words its name was made from: "region__c" is "Region". */
const human = (name: string) => title(name.replace(/__c$/, '').replace(/_/g, ' '));
const title = (s: string) => s.charAt(0).toUpperCase() + s.slice(1);
const steps = (r: Rights | undefined) => [!!r?.read, !!r?.read && r.create, !!r?.read && r.edit, !!r?.read && r.delete];

interface Hours { weekday: number; from_minute: number; to_minute: number }
const days = ['Sun', 'Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat'];
/** A week's hours as the Company page says them: "Mon to Fri, 9 AM to 5 PM". */
function week(hours: Hours[]): string {
  if (!hours.length) return 'Closed every day';
  const span = (h: Hours) => `${hour(Math.floor(h.from_minute / 60), h.from_minute % 60)} to ${hour(Math.floor(h.to_minute / 60) % 24, h.to_minute % 60)}`;
  const runs: { from: number; to: number; span: string }[] = [];
  for (const h of [...hours].sort((a, b) => ((a.weekday + 6) % 7) - ((b.weekday + 6) % 7))) {
    const last = runs.at(-1);
    if (last && last.span === span(h) && (last.to + 1) % 7 === h.weekday) last.to = h.weekday;
    else runs.push({ from: h.weekday, to: h.weekday, span: span(h) });
  }
  return runs.map(r => `${days[r.from]}${r.to !== r.from ? ' to ' + days[r.to] : ''}, ${r.span}`).join('; ');
}
const right = (v: unknown) => (v === 'hidden' ? 'Hidden' : v === 'read_only' ? 'See' : 'Change');

/** A value as a diff says it: few words, never a structure; a month, a day, a length of time and a rate as people read them. */
function word(v: unknown, key = ''): string {
  if (key === 'week_start' && v === 0) return t('audit.week_lang', 'as each person’s language has it');
  if (v === null || v === undefined || v === '') return 'nothing';
  if (key === 'fiscal_year_month') return monthName(+v, true);
  if (key === 'week_start') return weekdayName(+v);
  if (key === 'tax_rate') return t('audit.percent', '{n}%', { n: num(+v) });
  if (key.endsWith('_minutes')) return span(+v);
  if (typeof v === 'boolean') return key === 'is_active' ? (v ? 'on' : 'off') : v ? 'yes' : 'no';
  if (Array.isArray(v)) return key === 'hours' ? week(v as Hours[]) : `${v.length} ${key || 'items'}`;
  if (key === 'time_zone') return zoneName(String(v));
  if (key === 'is_required') return v ? 'Always' : 'No';
  if (typeof v === 'object') return `${Object.keys(v as object).length} set`;
  if (key === 'default_access') return v === 'private' ? 'Own' : 'All';
  const text = String(v);
  return text.length > 36 ? text.slice(0, 34) + '…' : text;
}

/** What changed, from what to what: in words, or as the Access picture's own steps. */
export interface Change { what: string; was?: string; now?: string; steps?: [boolean[], boolean[]] }
/**
 * The trail with each run of changes one person made to one thing within a minute folded into
 * one line, from where it was before the first to where it was after the last.
 */
function fold(lines: AuditLine[]): AuditLine[] {
  const out: AuditLine[] = [];
  for (const l of lines) {
    const last = out.at(-1), d = l.detail as Rec | null, ld = last?.detail as Rec | null;
    if (last && l.operation === 'changed' && last.operation === 'changed' && last.area === l.area && last.target === l.target && last['user_id.name'] === l['user_id.name'] &&
      Date.parse(last.changed_at) - Date.parse(l.changed_at) < 60_000 && d && ld && 'was' in d && 'now' in ld) {
      out[out.length - 1] = { ...last, detail: { ...ld, was: d['was'] }, folded: true };
      continue;
    }
    out.push(l);
  }
  return out;
}

/** A line of the trail, taken apart: the verb, the thing (with its object's tile and where it is), the way there, and each change. */
export interface Told { verb: string; object?: string; glyph?: Meaning; thing: string; where?: string; link?: string[]; query?: Rec; changes: Change[] }

export function tell(l: AuditLine, api: Api): Told {
  const [head, rest] = l.target.split(/\.(.*)/s), o = api.object(head === 'person' ? 'lead' : head);
  const d = (l.detail ?? {}) as { was?: Rec | string | null; now?: Rec | string | null } & Rec;
  const was = (typeof d.was === 'object' && d.was) || {}, now = (typeof d.now === 'object' && d.now) || {};
  const lines = (k: string, a: unknown, b: unknown) => {
    // A scoring rule is kept as "its name · its points": said as "its name, +25".
    const say = (v: string) => (k === 'rules' ? v.replace(/ · (-?\d+)$/, (_, n: string) => `, ${+n < 0 ? n : '+' + n}`) : v);
    const [x, y] = [((a ?? []) as string[]).map(say), ((b ?? []) as string[]).map(say)], gone = x.filter(v => !y.includes(v)), come = y.filter(v => !x.includes(v));
    return Array.from({ length: Math.max(gone.length, come.length) }, (_, i) => ({ what: names[k] ?? title(k), was: gone[i] ?? 'nothing', now: come[i] ?? 'gone' }));
  };
  // A picklist's values are said by their words: the ones added, and the ones gone or renamed.
  const words = (v: unknown) => (Array.isArray(v) && v.length && v.every(x => x && typeof x === 'object' && 'value' in x) ? (v as { label?: string; value: string }[]).map(x => x.label || x.value) : v);
  const changed = (keys = Object.keys(now), say = word) => (l.operation !== 'changed' ? [] : keys.filter(k => JSON.stringify(was[k] ?? null) !== JSON.stringify(now[k] ?? null))
    .flatMap(k => {
      const [a, b] = [words(was[k]), words(now[k])];
      return Array.isArray(b) && typeof b[0] === 'string' ? lines(k, a, b)
        : [{ what: called[k]?.() ?? names[k] ?? title(k.replace(/_/g, ' ')), was: say(a ?? (typeof b === 'boolean' ? false : null), k), now: say(b, k) }];
    }));
  /** A field's own values in its words: a default by its picklist's word, money as money; the field it is shown by, and a formula's fields, by their labels. */
  const of = (f: Field | undefined) => (v: unknown, k = ''): string => {
    if (v != null && v !== '' && k === 'default_value' && f) {
      if (f.values?.length) return f.values.find(x => x.value === v)?.label ?? String(v);
      if (api.kind(f) === 'currency' && /^-?\d+$/.test(String(v))) return api.money(+v!);
    }
    if (v && k === 'controlling_field') return o?.fields.find(x => x.name === v)?.label ?? human(String(v));
    if (v && k === 'formula' && o) return word(labelled(o.fields, String(v)));
    return word(v, k);
  };
  const out: Told = { verb: verbs[l.operation] ?? l.operation, thing: l.target, changes: [] };
  switch (l.area) {
    case 'object':
      return { ...out, object: head, thing: o?.plural_label ?? (was['plural_label'] as string | undefined) ?? human(head), link: ['/setup', 'objects', head], changes: changed() };
    case 'field':
      return { ...out, object: o?.name, thing: o?.fields.find(f => f.name === rest)?.label ?? (was['label'] as string | undefined) ?? (now['label'] as string | undefined) ?? human(rest ?? head), where: head === 'person' ? 'Leads and contacts' : o?.plural_label ?? human(head), link: ['/setup', 'objects', o?.name ?? head], query: { field: rest }, changes: changed(undefined, of(o?.fields.find(f => f.name === rest))) };
    case 'rule':
      return { ...out, object: head, thing: rest ?? 'a rule', where: o?.plural_label, link: ['/setup', 'objects', head], query: { tab: 'rules' } };
    case 'sections': {
      type Sec = { label: string; fields: string[] };
      const named = (f: string) => o?.fields.find(x => x.name === f)?.label ?? human(f);
      // Where a field stands, in words: first in its section, or after the field before it.
      const place = (secs: unknown) => new Map(((secs ?? []) as Sec[]).flatMap(sec => sec.fields.map((f, i) => [f, i ? `${sec.label}, after ${named(sec.fields[i - 1])}` : `First in ${sec.label}`] as const)));
      const labels = (secs: unknown) => ((secs ?? []) as Sec[]).map(sec => sec.label);
      const [before, after] = [place(d.was), place(d.now)];
      // A reorder is said as the one field that moved, by its new neighbour: "Moved Next step below Forecast category".
      const order = (secs: unknown) => ((secs ?? []) as Sec[]).flatMap(sec => sec.fields.map(f => ({ f, sec: sec.label })));
      const [was, now] = [order(d.was), order(d.now)], same = (a: typeof was, b: typeof was) => a.length === b.length && a.every((x, i) => x.f === b[i].f && x.sec === b[i].sec);
      const one = now.find(x => was.some(y => y.f === x.f) && same(was.filter(y => y.f !== x.f), now.filter(y => y.f !== x.f)) && !same(was, now));
      const at = one && now.indexOf(one), prev = one && at! > 0 && now[at! - 1].sec === one.sec ? now[at! - 1] : undefined;
      const moved = one ? [{ what: 'Moved', was: 'nothing', now: prev ? `${named(one.f)} below ${named(prev.f)}` : `${named(one.f)} to the top of ${one.sec}` }]
        : [...new Set([...before.keys(), ...after.keys()])].filter(f => !before.has(f) || !after.has(f)).slice(0, 4).map(f => ({ what: named(f), was: before.has(f) ? 'on the page' : 'off the page', now: after.has(f) ? 'on the page' : 'off the page' }));
      if (!moved.length && !same(was, now)) moved.push({ what: 'Reordered', was: 'nothing', now: 'the fields' });
      const sections = [...labels(d.now).filter(l => !labels(d.was).includes(l)).map(l => ({ what: 'Section', was: 'nothing', now: l })),
        ...labels(d.was).filter(l => !labels(d.now).includes(l)).map(l => ({ what: 'Section', was: l, now: 'gone' }))];
      return { ...out, object: head, thing: 'The page', where: o?.plural_label, link: ['/setup', 'objects', head], query: { tab: 'sections' }, changes: [...sections, ...moved] };
    }
    case 'access': {
      const t: Told = { ...out, object: o ? head : undefined, glyph: o ? undefined : 'access', thing: rest ? o?.fields.find(f => f.name === rest)?.label ?? human(rest) : 'Access', where: o?.plural_label, link: ['/setup', 'access'] };
      if (rest) return { ...t, changes: [...new Set([...Object.keys(was), ...Object.keys(now)])].filter(role => right(was[role]) !== right(now[role])).map(role => ({ what: title(role), was: right(was[role]), now: right(now[role]) })) };
      const before = (was['rights'] ?? {}) as Record<string, Rights>, after = (now['rights'] ?? {}) as Record<string, Rights>;
      const sees = now['default_access'] && now['default_access'] !== was['default_access'] ? [{ what: 'Sees', was: word(was['default_access'], 'default_access'), now: word(now['default_access'], 'default_access') }] : [];
      const reach = (r: Rights | undefined) => (r?.view_all ? 'Every record' : 'Their own');
      const roles = Object.keys(after).filter(role => JSON.stringify(before[role] ?? null) !== JSON.stringify(after[role]));
      return { ...t, changes: [...sees, ...roles.map(role => (JSON.stringify(steps(before[role])) !== JSON.stringify(steps(after[role]))
        ? { what: title(role), steps: [steps(before[role]), steps(after[role])] as [boolean[], boolean[]] }
        : { what: title(role), was: reach(before[role]), now: reach(after[role]) }))] };
    }
    case 'pipeline': {
      type St = { name: string; probability?: number; category: string; is_active: boolean; needs: string[] };
      const before = ((was['stages'] ?? []) as St[]), after = ((now['stages'] ?? []) as St[]);
      const label = (f: string) => o?.fields.find(x => x.name === f)?.label ?? human(f);
      const at = (list: St[], n: string) => list.findIndex(x => x.name === n);
      const changes: Change[] = [];
      if (was['name'] && was['name'] !== now['name']) changes.push({ what: 'Name', was: String(was['name']), now: String(now['name']) });
      if (l.operation === 'changed' && was['is_active'] !== now['is_active']) changes.push({ what: 'Running', was: was['is_active'] ? 'on' : 'off', now: now['is_active'] ? 'on' : 'off' });
      for (const st of after) {
        const old = before.find(x => x.name === st.name);
        if (!old) { if (l.operation === 'changed') changes.push({ what: 'Stage', was: 'nothing', now: `${st.name}${st.probability != null ? ` at ${st.probability}%` : ''}` }); continue; }
        if (old.probability !== st.probability) changes.push({ what: `${st.name}’s chance`, was: `${old.probability ?? 0}%`, now: `${st.probability ?? 0}%` });
        if (old.is_active !== st.is_active) changes.push({ what: st.name, was: old.is_active ? 'on' : 'off', now: st.is_active ? 'on' : 'off' });
        for (const f of st.needs.filter(n => !old.needs.includes(n))) changes.push({ what: label(f), was: 'not required', now: `required from ${st.name}` });
        for (const f of old.needs.filter(n => !st.needs.includes(n))) changes.push({ what: label(f), was: `required from ${st.name}`, now: 'not required' });
      }
      for (const st of before.filter(x => at(after, x.name) < 0)) changes.push({ what: 'Stage', was: st.name, now: 'gone' });
      const common = after.filter(x => at(before, x.name) >= 0).map(x => x.name), order = before.filter(x => at(after, x.name) >= 0).map(x => x.name);
      for (const n of common.filter((n, i) => order[i] !== n && order.indexOf(n) - i !== 0).slice(0, 1)) changes.push({ what: n, was: `place ${order.indexOf(n) + 1}`, now: `place ${common.indexOf(n) + 1}` });
      return { ...out, object: head, thing: String(now['name'] ?? rest ?? 'A pipeline'), where: o?.plural_label, link: ['/setup', 'pipelines'], changes };
    }
    case 'company':
      return { ...out, glyph: 'calendar', thing: 'The company', link: ['/setup', 'company'], changes: changed() };
    case 'holiday':
      return { ...out, glyph: 'calendar', where: 'Holidays', link: ['/setup', 'company'] };
    case 'sla':
      return { ...out, glyph: 'promise', where: 'Response times', link: ['/setup', 'promises'], changes: changed() };
    case 'connection':
      return { ...out, glyph: 'web', where: 'Connections' };
    case 'scoring':
      return { ...out, glyph: 'chart-bars', thing: 'Lead scoring', link: ['/setup', 'scoring'], changes: changed() };
    case 'flow':
      return { ...out, glyph: 'flow', thing: l.target, where: 'Flows', link: ['/setup', 'flows'], changes: 'is_active' in d ? [{ what: 'Running', was: d['is_active'] ? 'off' : 'on', now: d['is_active'] ? 'on' : 'off' }] : [] };
    case 'duplicate_rule':
      return { ...out, object: o ? head : undefined, glyph: o ? undefined : 'merge', thing: rest ?? l.target, where: o?.plural_label, link: ['/setup', 'duplicates'] };
    case 'webhook':
      return { ...out, glyph: 'web', thing: l.target, where: 'Addresses', link: ['/setup', 'flows', 'webhooks'] };
  }
  return out;
}

/**
 * The audit trail: each change to Setup as a sentence (who, what they did, to what) with
 * what changed drawn as a diff, the old value struck and the new beside it; grouped by day,
 * filtered by who and by which part of Setup.
 */
@Component({
  selector: 'app-setup-audit',
  imports: [Agent, Face, Glyph, RouterLink, Steps, Tile, Was],
  template: `
    <header class="su-head"><h1>Audit trail</h1><span class="grow"></span>
      @if (lines()?.length) {
        <span class="au-who" role="group" [attr.aria-label]="t('audit.by', 'By')">
          <span class="meta">{{ t('audit.by', 'By') }}</span>
          <button type="button" class="au-p" [class.on]="!who()" [attr.aria-pressed]="!who()" (click)="who.set('')">{{ t('audit.everyone', 'Everyone') }}</button>
          @for (p of people(); track p) {<button type="button" class="au-p" [class.on]="who() === p" [attr.aria-pressed]="who() === p" [attr.aria-label]="'Only ' + p" [title]="p" (click)="who.set(who() === p ? '' : p)"><crm-face [name]="p" size="sm" /><span>{{ first(p) }}</span></button>}
        </span>
        <select class="au-part" aria-label="Which part of Setup" (change)="part.set($any($event.target).value)"><option value="">All of Setup</option>@for (a of areas(); track a) {<option [value]="a" [selected]="part() === a">{{ parts[a] ?? otherParts[a]?.() ?? a }}</option>}</select>
        <select class="au-part" aria-label="When" (change)="within.set(+$any($event.target).value)">@for (w of withins; track w[0]) {<option [value]="w[0]" [selected]="within() === w[0]">{{ w[1] }}</option>}</select>
      }
    </header>
    @if (who(); as w) {<p class="au-only meta" role="status">{{ t('audit.only', 'Only {person}’s changes are shown', { person: w }) }}<button type="button" class="btn quiet sm" (click)="who.set('')"><crm-i m="close" [s]="14" />{{ t('audit.show_everyone', 'Show everyone’s') }}</button></p>}
    @if (failed()) {
      <div class="state" role="alert"><span class="lg"><crm-i m="failed" [s]="24" /></span><h2>The audit trail didn’t load</h2><p>{{ failed() }}</p><button type="button" class="btn" (click)="load()"><crm-i m="refresh" [s]="18" />Try again</button></div>
    } @else if (!lines()) {
      <div role="status" aria-label="Loading"><p class="au-day"><span class="skel" style="width:48px"></span></p><div class="sheet">@for (r of [0, 1, 2, 3]; track r) {<div class="skel-r"><span class="skel sq round"></span><span class="skel" [style.width.%]="30 + r * 7"></span><span class="grow"></span><span class="skel" style="width:44px"></span></div>}</div></div>
    } @else if (!lines()!.length) {
      <div class="state"><span class="lg"><crm-i m="history" [s]="24" /></span><h2>No changes yet</h2><p>Every change to Setup is kept here: who, what and when.</p></div>
    } @else {
      @for (d of days(); track d.day) {
        <h2 class="au-day">{{ d.day }}</h2>
        <ul class="sheet audit">
          @for (x of d.lines; track x.l.id) {
            <li [class.open]="open() === x.l.id">
              @if (x.l.through) {<crm-agent [title]="'Through ' + x.l.through" />} @else {<crm-face [name]="x.l['user_id.name']" size="sm" />}
              <div class="au-t">
                <p><b>{{ x.l['user_id.name'] ?? 'Someone gone' }}</b> {{ x.t.verb }}
                  @if (x.t.link) {<a class="rchip" [routerLink]="x.t.link" [queryParams]="x.t.query">@if (x.t.object) {<crm-tile [object]="x.t.object" size="xs" />} @else if (x.t.glyph) {<crm-i [m]="x.t.glyph" [s]="14" />}<span>{{ x.t.thing }}</span></a>} @else {@if (x.t.glyph) {<crm-i [m]="x.t.glyph" [s]="14" />}<b>{{ x.t.thing }}</b>}
                  @if (x.t.where) {<span class="meta">{{ x.t.where }}</span>}
                  @if (x.back) {<span class="meta">and back</span>}
                  @if (x.l.through) {<span class="meta">through {{ x.l.through }}</span>}
                </p>
                @if (open() === x.l.id) {
                  <ul class="au-d">@for (c of x.t.changes; track c.what) {<li><span class="meta">{{ c.what }}</span>@if (c.steps) {<crm-steps [can]="c.steps[0]" /><crm-was [old]="stepsSaid(c.steps[0])"><crm-steps [can]="c.steps[1]" />{{ stepsSaid(c.steps[1]) }}</crm-was>} @else if (c.was === 'nothing') {<b>{{ c.now }}</b>} @else {<crm-was [old]="c.was!">{{ c.now }}</crm-was>}</li>}</ul>
                }
              </div>
              <time class="meta" [attr.datetime]="x.l.changed_at">{{ time(x.l.changed_at) }}</time>
              @if (x.t.changes.length) {<button type="button" class="btn quiet icon au-x" [attr.aria-expanded]="open() === x.l.id" [attr.aria-label]="'What changed: ' + x.t.thing" (click)="open.set(open() === x.l.id ? 0 : x.l.id)"><crm-i m="opens" [s]="16" /></button>} @else {<span class="au-x"></span>}
            </li>
          }
        </ul>
      } @empty {
        <div class="state"><h2>No changes like that</h2><button type="button" class="btn" (click)="who.set(''); part.set(''); within.set(0)">Show all</button></div>
      }
      @if (more()) {<button type="button" class="btn au-more" (click)="load(lines()!.at(-1)!.id)">Earlier</button>}
    }
  `,
})
export class SetupAudit {
  protected readonly t = t;
  protected readonly api = inject(Api);
  private readonly setup = inject(SetupApi);
  protected readonly parts = parts;
  protected readonly otherParts = otherParts;
  protected readonly stepsSaid = stepsSaid;
  protected readonly lines = signal<AuditLine[] | undefined>(undefined);
  protected readonly failed = signal('');
  protected readonly more = signal(false);
  protected readonly who = signal('');
  protected readonly part = signal('');
  /** How many days back the trail reaches; 0 is any time. */
  protected readonly within = signal(0);
  /** The line whose before and after are shown. */
  protected readonly open = signal(0);
  protected readonly withins: [number, string][] = [[0, 'Any time'], [1, 'Today'], [7, 'Last 7 days'], [30, 'Last 30 days']];

  protected readonly people = computed(() => [...new Set((this.lines() ?? []).map(l => l['user_id.name'] ?? 'Someone gone'))]);
  protected readonly first = first;
  protected readonly areas = computed(() => [...new Set((this.lines() ?? []).map(l => l.area))]);
  protected readonly days = computed(() => {
    const out: { day: string; lines: { l: AuditLine; t: Told; back: boolean }[] }[] = [];
    for (const l of fold(this.lines() ?? [])) {
      if ((this.who() && (l['user_id.name'] ?? 'Someone gone') !== this.who()) || (this.part() && l.area !== this.part())) continue;
      if (this.within() && isoDay(new Date(l.changed_at)) < isoDay(new Date(Date.now() - (this.within() - 1) * 86_400_000))) continue;
      const day = when(isoDay(new Date(l.changed_at)));
      if (out.at(-1)?.day !== day) out.push({ day, lines: [] });
      const t = tell(l, this.api);
      out.at(-1)!.lines.push({ l, t, back: !!l.folded && !t.changes.length });
    }
    return out;
  });

  constructor() {
    if (this.api.browser) this.load();
  }

  protected time(at: string) { return new Date(at).toLocaleTimeString('en-US', { hour: 'numeric', minute: '2-digit' }); }

  protected async load(before = 0) {
    this.failed.set('');
    try {
      const got = await this.setup.audit(before);
      this.lines.set(before ? [...this.lines()!, ...got] : got);
      this.more.set(got.length === 100);
    } catch (e) {
      this.failed.set(refusal(e).lines[0].text);
    }
  }
}
