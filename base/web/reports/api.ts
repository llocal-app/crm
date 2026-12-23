import { HttpClient } from '@angular/common/http';
import { Service, Type, inject, signal } from '@angular/core';
import type { Router } from '@angular/router';
import { firstValueFrom } from 'rxjs';
import { Api, Field, Filter, Obj, Page, Rec, Share, Standing, sentence } from '../api';
import { dayIn, figureNum, hourSpan, inLang, list, moment, monthIn, pct, span, toDate, today } from '../format';
import { t } from '../i18n';
import type { Said } from '../manifest';
import { partOf } from '../parts';

declare module '../parts' {
  interface Places { report: ReportKind }
}

const dayCount = (n: number, long = false) => inLang('days' + long, l => new Intl.NumberFormat(l, { style: 'unit', unit: 'day', unitDisplay: long ? 'long' : 'narrow', maximumFractionDigits: 1 })).format(n);

export interface Point { of: number | Definition; def: Definition; answer: Answer; at: At[]; count: number; period?: string; whose?: string }
// `boarded` is what making a dashboard and putting something on it are called, `query` the bar an app's own query language is written in, and `opens` its own way to the records behind a point, which may say something of them.
export interface ReportKind { quota?: string; hours?: Said; boards?: Record<string, string>; boarded?: { create: Said; add: Said }; period?: string; query?: Type<unknown>; pictures?: Record<string, string>; opens?: (router: Router, reports: ReportsApi, point: Point) => Promise<string | undefined> }
export const own = (object: string) => partOf('report', object);

export interface By { field: string; by?: string }
export interface Measure { fn: string; field?: string; since?: string; label?: string }
export const plotted = ['burn', 'bands', 'dots', 'bubbles', 'pairs', 'heat', 'calendar', 'road'] as const;
export type ChartKind = 'number' | 'bars' | 'stacked' | 'line' | 'ring' | 'funnel' | 'table' | (typeof plotted)[number];
export interface Definition {
  object: string; with?: string; columns?: string[]; filters?: Filter[]; scope?: string; date?: string;
  rows?: By[]; across?: By | null; values?: Measure[]; sort?: string; chart?: ChartKind | ''; running?: boolean;
  kind?: string; inputs?: Rec; during?: string; query?: string;
}
export interface Saved extends Standing { id: number; name: string; folder: string; template?: string; object: string; definition: Definition; updated_at: string }
export interface Kind { name: string; title: string; about: string; how?: string; object: string; chart: ChartKind; during?: string; inputs: Field[] }

export interface Key { value: any; label: string; tone?: string; color?: string; on?: string }
export interface Cell { count: number; values: (number | string | null)[]; of?: (number | null)[]; query?: string }
export interface Bucket extends Key, Cell { cells?: (Cell | null)[]; children?: Bucket[] }
export interface Level { field: string; label: string; kind: string; by?: string; several?: boolean }
export interface Figure { label: string; kind: string; fn: string; field?: string; hours?: string; tone?: string }
export interface Answer {
  object: string; lists: string; noun: [string, string]; count: number; levels: Level[]; across?: Level; columns?: Key[];
  values: Figure[]; rows: Bucket[]; totals: Cell | null; down?: (Cell | null)[]; hidden?: string[]; unseen?: string[]; sampled?: boolean;
  report?: Saved; from?: string; to?: string; target?: number | null; pace?: number | null; quotas?: { name: string; amount: number }[];
  apart?: (Cell & { tone: 'open' | 'won' | 'lost' })[];
  kind?: string; chart?: ChartKind; inputs?: Rec; during?: string; says?: { text: string; tone?: string }[]; off?: [string, string][]; marks?: Key[]; usual?: number;
}
export type At = { value: any } | null;
export const bare = (v: Figure) => v.fn === 'count' && !v.field && /^Count$/.test(v.label);

export interface Tile { id?: number; kind: string; report_id?: number; settings: Rec; title: string; called?: string; how?: string; chart: { chart?: ChartKind; target?: string; tone?: string; about?: string }; width: number; height: number; report?: Saved }
export interface Dashboard extends Standing { id: number; name: string; folder: string; template?: string; is_start?: boolean; period: string; tiles: Tile[] | null; left_out?: number }
export interface Gadget { name: string; title: string; about: string; inputs: Field[] }
export interface Sending { every: 'day' | 'week' | 'month'; hour: number; weekday: number; recipients: number[]; next_at?: string; mail: boolean }

export const cuts = (): [string, string][] => [['day', t('report.cut_day', 'Day')], ['week', t('report.cut_week', 'Week')], ['month', t('report.cut_month', 'Month')], ['quarter', t('report.cut_quarter', 'Quarter')], ['year', t('report.cut_year', 'Year')], ['age', t('report.cut_age', 'How long ago')]];
export const fns = (): [string, string][] => [['sum', t('report.sum', 'Sum')], ['avg', t('report.avg', 'Average')], ['min', t('report.min', 'Least')], ['max', t('report.max', 'Most')], ['share', t('report.share', 'Share')]];
export const stages = () => t('report.in_stage', 'Time in each stage');
export const nouns = (a: Answer) => a.noun[1].charAt(0).toUpperCase() + a.noun[1].slice(1);
export const allOf = (api: Api) => (api.me()?.is_admin ? t('list.everyone', 'Everyone') : t('report.all_seen', 'All I can see'));
export const hiddenSaid = (a: Answer) => t('report.hidden_from', '{names} {n, plural, one {is} other {are}} hidden from your role', { names: list(a.hidden!), n: a.hidden!.length });
export const none = () => t('report.no_value', 'None');
export const count = () => t('report.count', 'Count');
export const counted = (n: number, noun?: [string, string]) => (noun ? t('table.count', '{n, plural, one {# {one, lower}} other {# {many, lower}}}', { n, one: noun[0], many: noun[1] }) : t('report.records', '{n, plural, one {# record} other {# records}}', { n }));

@Service()
export class ReportsApi {
  private readonly http = inject(HttpClient);
  private readonly api = inject(Api);

  constructor() {
    if (this.api.browser) this.http.get<Obj[]>('/api/reports/objects').subscribe(o => this.api.adopt(o));
  }

  private asked(of: number | Definition, more: Record<string, string | undefined> = {}) {
    const params: Record<string, string> = typeof of === 'number' ? { id: String(of) } : { definition: JSON.stringify(of) };
    for (const [k, v] of Object.entries(more)) if (v) params[k] = v;
    return params;
  }
  readonly kinds = signal<Kind[]>([]);
  async list() {
    const all = await firstValueFrom(this.http.get<{ reports: Saved[]; folders: string[]; kinds: Kind[] }>('/api/reports'));
    this.kinds.set(all.kinds);
    return all;
  }
  get(id: number) { return firstValueFrom(this.http.get<Saved>(`/api/reports/${id}`)); }
  save(report: { id?: number; name: string; folder: string; definition: Definition; shared?: Share[] }) {
    return firstValueFrom(report.id ? this.http.put<Saved>(`/api/reports/${report.id}`, report) : this.http.post<Saved>('/api/reports', report));
  }
  remove(id: number) { return firstValueFrom(this.http.delete(`/api/reports/${id}`)); }
  async run(of: number | Definition, more: { period?: string; whose?: string; sample?: string; target?: string } = {}) {
    const a = await firstValueFrom(this.http.get<Answer>('/api/reports/run', { params: this.asked(of, more) }));
    const said = <T extends { label: string }>(x: T) => ({ ...x, label: sentence(x.label) });
    return { ...a, levels: a.levels.map(said), across: a.across && said(a.across), values: a.values.map(v => ({ ...said(v), ...(bare(v) ? { label: count() } : {}) })), hidden: a.hidden?.map(sentence), unseen: a.unseen?.map(sentence) };
  }
  rows(of: number | Definition, at: At[] | undefined, more: { period?: string; whose?: string; after?: string; sort?: string; limit?: string } = {}) {
    return firstValueFrom(this.http.get<Page>('/api/reports/rows', { params: this.asked(of, { ...more, at: at ? JSON.stringify(at) : undefined }) }));
  }
  exportLink(of: number | Definition, figures: boolean, more: { period?: string; whose?: string } = {}) {
    return '/api/reports/export?' + new URLSearchParams(this.asked(of, { ...more, what: figures ? 'figures' : undefined })).toString();
  }
  schedule(id: number) { return firstValueFrom(this.http.get<{ schedule: Sending | null; may: number[] }>(`/api/reports/${id}/schedule`)); }
  setSchedule(id: number, s: Partial<Sending>) { return firstValueFrom(this.http.put<{ schedule: Sending | null } | null>(`/api/reports/${id}/schedule`, s)); }

  dashboards() { return firstValueFrom(this.http.get<Dashboard[]>('/api/dashboards')); }
  dashboard(id: number) { return firstValueFrom(this.http.get<Dashboard>(`/api/dashboards/${id}`)); }
  saveDashboard(d: { id?: number; name?: string; folder?: string; tiles: (Omit<Tile, 'report'> | { id?: number })[]; had?: number[]; period?: string; shared?: Share[] }) {
    return firstValueFrom(d.id ? this.http.put<Dashboard>(`/api/dashboards/${d.id}`, d) : this.http.post<Dashboard>('/api/dashboards', d));
  }
  removeDashboard(id: number) { return firstValueFrom(this.http.delete(`/api/dashboards/${id}`)); }
  startWith(id: number, on: boolean) { return firstValueFrom(on ? this.http.post(`/api/dashboards/${id}/start`, {}) : this.http.delete(`/api/dashboards/${id}/start`)); }
  async gadgets() {
    const all = await firstValueFrom(this.http.get<{ gadgets: Gadget[]; reports: Kind[] }>('/api/gadgets'));
    this.kinds.set(all.reports);
    return all;
  }
  gadget(kind: string, settings: Rec) { return firstValueFrom(this.http.get<unknown>(`/api/gadgets/${kind}`, { params: { settings: JSON.stringify(settings) } })); }
  addTile(dashboard: number, tile: { report_id: number } | { kind: 'report'; settings: { definition: Definition }; title?: string; width?: number }) { return firstValueFrom(this.http.post(`/api/dashboards/${dashboard}/tiles`, tile)); }

  beside(def: Definition): { object: Obj; label: string; prefix: string } | undefined {
    const o = this.api.object(def.object);
    if (!o || !def.with || def.with === 'history') return undefined;
    const [child, lookup] = def.with.split('.');
    if (lookup) {
      const x = this.api.object(child);
      return x ? { object: x, label: x.plural_label, prefix: child + '.' } : undefined;
    }
    const f = o.fields.find(x => x.name === def.with), x = f?.lookup ? this.api.object(f.lookup) : undefined;
    return x && f ? { object: x, label: f.label, prefix: f.name + '.' } : undefined;
  }

  field(def: Definition, name: string): { field: Field; label: string; object: string } | undefined {
    const o = this.api.object(def.object);
    if (!o) return undefined;
    if (name.startsWith('history.')) {
      const stay: Record<string, Field> = {
        'history.stage': { id: 0, name: 'stage', label: t('report.stage_in', 'Stage in'), type: 'stage' }, 'history.days': { id: 0, name: 'days', label: t('report.days_in', 'Days in stage'), type: 'number' },
        'history.entered_at': { id: 0, name: 'entered_at', label: t('report.entered', 'Entered'), type: 'datetime' },
      };
      return stay[name] ? { field: stay[name], label: stay[name].label, object: def.object } : undefined;
    }
    const b = this.beside(def);
    if (b && name.startsWith(b.prefix)) {
      const f = b.object.fields.find(x => x.name === name.slice(b.prefix.length));
      return f ? { field: f, label: t('report.beside', '{object} {field, lower}', { object: b.object.label, field: f.label }), object: b.object.name } : undefined;
    }
    const f = o.fields.find(x => x.name === name);
    return f ? { field: f, label: f.label, object: o.name } : undefined;
  }

  figure(value: number | string | null | undefined, kind: string, full = false): string {
    if (value == null) return '–';
    if (typeof value === 'string') return /^\d{4}-\d\d-\d\d/.test(value) ? dayIn(value.slice(0, 10)) : value;
    switch (kind) {
      case 'currency': return full ? this.api.money(value) : this.api.short(value);
      case 'duration': return span(value);
      case 'hours': return hourSpan(value);
      case 'days': return dayCount(value, full);
      case 'percent': return pct(value / 100);
    }
    return figureNum(value, full);
  }

  headline(a: Answer, i = 0): string {
    const v = a.values[i], n = a.totals?.values[i];
    if (!v || (v.fn === 'count' && v.label === count())) return counted(a.count, a.noun);
    const text = this.figure(n, v.kind, true);
    if (v.fn === 'avg') return t('report.on_average', '{figure} on average', { figure: text });
    if (v.fn !== 'count') return text;
    const words = v.label.toLowerCase();
    return t('report.n_of', '{figure} {what}', { figure: text, what: n === 1 ? words.replace(/s$/, '') : words });
  }

  group(key: Key, level: Level | undefined, long = false): string {
    if (key.value == null) return none();
    const v = String(/^\d{4}-/.test(String(key.value)) ? key.value : key.on ?? key.value);
    if (level?.kind === 'datetime') return key.label ? t('report.what_when', '{what} · {when}', { what: key.label, when: moment(v) }) : moment(v);
    if (level?.kind === 'date' && key.label && key.label !== key.value) return t('report.what_when', '{what} · {when}', { what: key.label, when: dayIn(v) });
    if (level?.kind === 'date' && level.by !== 'age') {
      const thisYear = v.slice(0, 4) === today().slice(0, 4);
      switch (level.by) {
        case 'year': return v;
        case 'quarter': return thisYear && !long ? t('report.quarter', 'Q{n}', { n: v.slice(6) }) : t('report.quarter_of', 'Q{n} {year}', { n: v.slice(6), year: v.slice(0, 4) });
        case 'month': return monthIn(v, !thisYear || long);
        default: return long && level.by === 'week' ? t('report.week_of', 'Week of {day}', { day: dayIn(v) }) : dayIn(v);
      }
    }
    return key.label || v;
  }
}

export function chosen(def: Definition, answer: Answer | undefined, api: Api): ChartKind {
  if (def.chart) return def.chart;
  if (def.kind) return answer?.chart ?? 'number';
  const rows = def.rows ?? [];
  if (!rows.length && !def.across) return def.values?.length || !def.columns?.length ? 'number' : 'table';
  const first = answer?.levels[0];
  if (first?.kind === 'date' && first.by !== 'age') return def.across && (answer?.columns?.length ?? 0) > 3 ? 'stacked' : 'line';
  if (def.across || rows.length > 1) return 'stacked';
  const whole = !def.values?.length || ['count', 'sum'].includes(def.values[0].fn);
  if (whole && answer && ['picklist', 'checkbox'].includes(first?.kind ?? '') && ringable(answer)) return 'ring';
  return 'bars';
}

export function ringable(a: Answer, fig = 0): boolean {
  const parts = a.rows.map(r => (a.values.length ? Number(r.values[fig]) || 0 : r.count)).filter(v => v > 0);
  return parts.length >= 2 && parts.length <= 5 && Math.max(...parts) >= 1.5 * Math.min(...parts);
}

export function unadded(a: Answer, fig = 0): boolean {
  if (a.values[fig]?.kind !== 'currency') return false;
  const kinds = new Set((a.columns ?? []).map(c => (c.tone === 'won' || c.tone === 'lost' ? c.tone : 'open')));
  return !!a.apart?.length || (kinds.size > 1 && (kinds.has('won') || kinds.has('lost')));
}

export function flows(def: Definition, api: Api): boolean {
  const stage = api.object(def.object)?.fields.find(f => f.type === 'stage');
  return !!stage && def.rows?.length === 1 && def.rows[0].field === stage.name && !def.across && !def.with && api.isPath(api.pipeline(def.object)) && (!def.values?.length || (def.values.length === 1 && def.values[0].fn === 'count' && !def.values[0].field));
}

export function unfinished(key: Key, level: Level | undefined): boolean {
  if (level?.kind !== 'date' || !level.by || level.by === 'age' || key.value == null) return false;
  const v = String(key.value), now = today();
  switch (level.by) {
    case 'day': return v === now;
    case 'week': return v <= now && now < isoAfter(v, 7);
    case 'month': return now.startsWith(v);
    case 'year': return now.startsWith(v);
    case 'quarter': return now.slice(0, 4) === v.slice(0, 4) && Math.ceil(+now.slice(5, 7) / 3) === +v.slice(6);
  }
  return false;
}
const isoAfter = (v: string, days: number) => { const d = toDate(v); d.setDate(d.getDate() + days); return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`; };

export function hundred(values: number[]): number[] {
  const sum = values.reduce((s, v) => s + Math.max(0, v), 0);
  if (!sum) return values.map(() => 0);
  const exact = values.map(v => (Math.max(0, v) / sum) * 100), out = exact.map(Math.floor);
  let left = 100 - out.reduce((s, v) => s + v, 0);
  for (const i of exact.map((v, i) => i).sort((a, b) => exact[b] - Math.floor(exact[b]) - (exact[a] - Math.floor(exact[a])))) if (left-- > 0) out[i]++;
  return out;
}
