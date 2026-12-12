import { HttpClient } from '@angular/common/http';
import { Service, inject } from '@angular/core';
import { firstValueFrom } from 'rxjs';
import { Api, Field, Filter, Obj, Page, sentence } from './api';
import { dayIn, figureNum, monthIn, pct, plural, span, toDate, today } from './crm/format';
import { t } from './i18n';

/** A report as it is kept: a question asked of an object's records. */
export interface By { field: string; by?: string }
export interface Measure { fn: string; field?: string; since?: string; label?: string }
export type ChartKind = 'number' | 'bars' | 'stacked' | 'line' | 'ring' | 'funnel' | 'table';
export interface Definition {
  object: string; with?: string; columns?: string[]; filters?: Filter[]; scope?: string; date?: string;
  rows?: By[]; across?: By | null; values?: Measure[]; sort?: string; chart?: ChartKind | ''; running?: boolean;
}
export interface Saved { id: number; name: string; folder: string; is_mine: boolean; template?: string; object: string; definition: Definition; may_change: boolean; updated_at: string }

/** A report's answer: a row for each group, its figures, its figure in each column across, and the totals. */
export interface Key { value: any; label: string; tone?: string; color?: string }
/** of: for each average, how many records had a value to average, where fewer than count did. */
export interface Cell { count: number; values: (number | string | null)[]; of?: (number | null)[] }
export interface Bucket extends Key, Cell { cells?: (Cell | null)[]; children?: Bucket[] }
export interface Level { field: string; label: string; kind: string; by?: string }
export interface Figure { label: string; kind: string; fn: string; field?: string; hours?: string }
export interface Answer {
  object: string; lists: string; noun: [string, string]; count: number; levels: Level[]; across?: Level; columns?: Key[];
  values: Figure[]; rows: Bucket[]; totals: Cell | null; down?: (Cell | null)[]; hidden?: string[]; unseen?: string[]; sampled?: boolean;
  report?: Saved; from?: string; to?: string; target?: number | null; pace?: number | null; quotas?: { name: string; amount: number }[];
  /** Open, won and lost stages' totals each alone, where the rows are stages of more than one. */
  apart?: (Cell & { tone: 'open' | 'won' | 'lost' })[];
}
/** One group's value, to read the rows behind it; null in a list is any. */
export type At = { value: any } | null;

export interface Tile { id?: number; report_id: number; title: string; chart: { chart?: ChartKind; target?: string; tone?: string }; width: number; height: number; report?: Saved }
export interface Dashboard { id: number; name: string; folder: string; is_mine: boolean; template?: string; may_change: boolean; tiles: Tile[] | null; left_out?: number }
export interface Sending { every: 'day' | 'week' | 'month'; hour: number; weekday: number; recipients: number[]; next_at?: string; mail: boolean }

/** How a day is cut when records are grouped by one. */
export const cuts: [string, string][] = [['day', 'Day'], ['week', 'Week'], ['month', 'Month'], ['quarter', 'Quarter'], ['year', 'Year'], ['age', 'How long ago']];
/** What a figure is worked out with, in a few words. */
export const fns: [string, string][] = [['sum', 'Sum'], ['avg', 'Average'], ['min', 'Least'], ['max', 'Most'], ['share', 'Share']];

/** Reports and dashboards: kept, run as the person looking, read row by row, exported and sent. */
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
  list() { return firstValueFrom(this.http.get<{ reports: Saved[]; folders: string[] }>('/api/reports')); }
  get(id: number) { return firstValueFrom(this.http.get<Saved>(`/api/reports/${id}`)); }
  save(report: { id?: number; name: string; folder: string; definition: Definition }) {
    return firstValueFrom(report.id ? this.http.put<Saved>(`/api/reports/${report.id}`, report) : this.http.post<Saved>('/api/reports', report));
  }
  remove(id: number) { return firstValueFrom(this.http.delete(`/api/reports/${id}`)); }
  /** A report's answer, its words written as every screen writes a label ("Close date"). */
  async run(of: number | Definition, more: { period?: string; whose?: string; sample?: string; target?: string } = {}) {
    const a = await firstValueFrom(this.http.get<Answer>('/api/reports/run', { params: this.asked(of, more) }));
    const said = <T extends { label: string }>(x: T) => ({ ...x, label: sentence(x.label) });
    return { ...a, levels: a.levels.map(said), across: a.across && said(a.across), values: a.values.map(said), hidden: a.hidden?.map(sentence), unseen: a.unseen?.map(sentence) };
  }
  rows(of: number | Definition, at: At[] | undefined, more: { period?: string; whose?: string; after?: string; sort?: string; limit?: string } = {}) {
    return firstValueFrom(this.http.get<Page>('/api/reports/rows', { params: this.asked(of, { ...more, at: at ? JSON.stringify(at) : undefined }) }));
  }
  /** Where a report's CSV is: its records, or with figures its groups. */
  exportLink(of: number | Definition, figures: boolean, more: { period?: string; whose?: string } = {}) {
    return '/api/reports/export?' + new URLSearchParams(this.asked(of, { ...more, what: figures ? 'figures' : undefined })).toString();
  }
  schedule(id: number) { return firstValueFrom(this.http.get<{ schedule: Sending | null; may: number[] }>(`/api/reports/${id}/schedule`)); }
  setSchedule(id: number, s: Partial<Sending>) { return firstValueFrom(this.http.put<{ schedule: Sending | null } | null>(`/api/reports/${id}/schedule`, s)); }

  dashboards() { return firstValueFrom(this.http.get<Dashboard[]>('/api/dashboards')); }
  dashboard(id: number) { return firstValueFrom(this.http.get<Dashboard>(`/api/dashboards/${id}`)); }
  saveDashboard(d: { id?: number; name: string; folder: string; tiles: Tile[] }) {
    return firstValueFrom(d.id ? this.http.put<Dashboard>(`/api/dashboards/${d.id}`, d) : this.http.post<Dashboard>('/api/dashboards', d));
  }
  removeDashboard(id: number) { return firstValueFrom(this.http.delete(`/api/dashboards/${id}`)); }
  addTile(dashboard: number, report_id: number) { return firstValueFrom(this.http.post(`/api/dashboards/${dashboard}/tiles`, { report_id })); }

  // ---- A report's names, read against the catalog.

  /** The object a report's rows come from beside its own: what "with" names, and how. */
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

  /** A field a report names: its own, one of the object beside it, or of a stay in a stage. */
  field(def: Definition, name: string): { field: Field; label: string; object: string } | undefined {
    const o = this.api.object(def.object);
    if (!o) return undefined;
    if (name.startsWith('history.')) {
      const stay: Record<string, Field> = {
        'history.stage': { id: 0, name: 'stage', label: 'Stage in', type: 'stage' }, 'history.days': { id: 0, name: 'days', label: 'Days in stage', type: 'number' },
        'history.entered_at': { id: 0, name: 'entered_at', label: 'Entered', type: 'datetime' },
      };
      return stay[name] ? { field: stay[name], label: stay[name].label, object: def.object } : undefined;
    }
    const b = this.beside(def);
    if (b && name.startsWith(b.prefix)) {
      const f = b.object.fields.find(x => x.name === name.slice(b.prefix.length));
      return f ? { field: f, label: `${b.object.label} ${f.label.toLowerCase()}`, object: b.object.name } : undefined;
    }
    const f = o.fields.find(x => x.name === name);
    return f ? { field: f, label: f.label, object: o.name } : undefined;
  }

  /** What a figure reads as: "Sum of amount", "Count", or its own words. */
  measured(def: Definition, m: Measure): string {
    if (m.label) return m.label;
    if (m.fn === 'count' && !m.field) return 'Count';
    const f = this.field(def, m.field ?? '')?.label ?? m.field ?? '';
    return `${fns.find(x => x[0] === m.fn)?.[1] ?? m.fn} of ${f.charAt(0).toLowerCase() + f.slice(1)}`;
  }

  // ---- One way to write a figure and a group, on a chart and in a table.

  /** A figure by its kind: money shortened on a chart and in full in a table; minutes as a span; a percent. */
  figure(value: number | string | null | undefined, kind: string, full = false): string {
    if (value == null) return '–';
    if (typeof value === 'string') return /^\d{4}-\d\d-\d\d/.test(value) ? dayIn(value.slice(0, 10)) : value;
    switch (kind) {
      case 'currency': return full ? this.api.money(value) : this.api.short(value);
      case 'duration': return span(value);
      case 'percent': return pct(value / 100);
    }
    return figureNum(value, full);
  }

  /** A report's one figure with the words it needs: money says itself, a count says of what ("425 leads", "3 late"). */
  headline(a: Answer, i = 0): string {
    const v = a.values[i], n = a.totals?.values[i];
    if (!v || (v.fn === 'count' && v.label === 'Count')) return plural(a.count, a.noun[0], a.noun[1]);
    const text = this.figure(n, v.kind, true);
    if (v.fn === 'avg') return t('report.on_average', '{figure} on average', { figure: text });
    if (v.fn !== 'count') return text;
    const words = v.label.toLowerCase();
    return `${text} ${n === 1 ? words.replace(/s$/, '') : words}`;
  }

  /** A group as it reads: a month as "Dec", a week by its first day, nothing as "None". */
  group(key: Key, level: Level | undefined, long = false): string {
    if (key.value == null) return 'None';
    const v = String(key.value);
    if (level?.kind === 'date' && level.by !== 'age') {
      const thisYear = v.slice(0, 4) === today().slice(0, 4);
      switch (level.by) {
        case 'year': return v;
        case 'quarter': return thisYear && !long ? v.slice(5) : `${v.slice(5)} ${v.slice(0, 4)}`;
        case 'month': return monthIn(v, !thisYear || long);
        default: return (long && level.by === 'week' ? 'Week of ' : '') + dayIn(v);
      }
    }
    return key.label || v;
  }
}

/**
 * The chart a report's shape asks for: one number where nothing is grouped, a line over
 * days, a funnel down a path's stages, stacked bars where there is a field across, a ring
 * for a few parts of a whole, bars otherwise, and a table where there are no figures at all.
 */
export function chosen(def: Definition, answer: Answer | undefined, api: Api): ChartKind {
  if (def.chart) return def.chart;
  const rows = def.rows ?? [];
  if (!rows.length && !def.across) return def.values?.length || !def.columns?.length ? 'number' : 'table';
  const first = answer?.levels[0];
  if (first?.kind === 'date' && first.by !== 'age') return def.across && (answer?.columns?.length ?? 0) > 3 ? 'stacked' : 'line';
  if (def.across || rows.length > 1) return 'stacked';
  const whole = !def.values?.length || ['count', 'sum'].includes(def.values[0].fn);
  if (whole && answer && ['picklist', 'checkbox'].includes(first?.kind ?? '') && ringable(answer)) return 'ring';
  return 'bars';
}

/** A ring only where its parts can be told apart: two to five of them, the largest at least half again the smallest. */
export function ringable(a: Answer, fig = 0): boolean {
  const parts = a.rows.map(r => (a.values.length ? Number(r.values[fig]) || 0 : r.count)).filter(v => v > 0);
  return parts.length >= 2 && parts.length <= 5 && Math.max(...parts) >= 1.5 * Math.min(...parts);
}

/** Money that is no one figure added up: what is won or lost beside what may yet be (stages, a forecast's categories), down the rows or across. */
export function unadded(a: Answer, fig = 0): boolean {
  if (a.values[fig]?.kind !== 'currency') return false;
  const kinds = new Set((a.columns ?? []).map(c => (c.tone === 'won' || c.tone === 'lost' ? c.tone : 'open')));
  return !!a.apart?.length || (kinds.size > 1 && (kinds.has('won') || kinds.has('lost')));
}

/** A funnel is a flow: a path's records counted by their stage, each stage drawn by how many got at least that far. */
export function flows(def: Definition, api: Api): boolean {
  const stage = api.object(def.object)?.fields.find(f => f.type === 'stage');
  return !!stage && def.rows?.length === 1 && def.rows[0].field === stage.name && !def.across && !def.with && api.isPath(api.pipeline(def.object)) && (!def.values?.length || (def.values.length === 1 && def.values[0].fn === 'count' && !def.values[0].field));
}

/** A day's group whose stretch is not over yet: this week, this month. Its figure is so far, not whole. */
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

/** Shares that add up to a hundred: each rounded down, then the largest remainders rounded up. */
export function hundred(values: number[]): number[] {
  const sum = values.reduce((s, v) => s + Math.max(0, v), 0);
  if (!sum) return values.map(() => 0);
  const exact = values.map(v => (Math.max(0, v) / sum) * 100), out = exact.map(Math.floor);
  let left = 100 - out.reduce((s, v) => s + v, 0);
  for (const i of exact.map((v, i) => i).sort((a, b) => exact[b] - Math.floor(exact[b]) - (exact[a] - Math.floor(exact[a])))) if (left-- > 0) out[i]++;
  return out;
}
