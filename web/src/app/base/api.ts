import { isPlatformBrowser } from '@angular/common';
import { HttpClient, HttpErrorResponse, HttpHeaders, httpResource } from '@angular/common/http';
import { PLATFORM_ID, Service, computed, effect, inject, signal, untracked } from '@angular/core';
import { firstValueFrom } from 'rxjs';
import { browserZone, money, short, stalled, useZone } from './format';
import { lang, say, t, useLanguage } from './i18n';
import { app } from './manifest';
import type { Meaning } from './marks/marks-shell';

/** A record as the server gives it: a value for each field, and `<lookup>.name` beside each lookup. */
export type Rec = Record<string, any>;
export interface Value { value: string; label: string; color?: string; meaning?: string; is_default?: boolean; is_active: boolean; when?: string[] }
export interface Field {
  id: number; name: string; label: string; help?: string; type: string; lookup?: string; on_delete?: string; converts_to?: string; controlling_field?: string;
  formula_type?: string; rollup?: { fn: string; object: string; field?: string }; default_value?: string; scale?: number;
  /** Why a job on the field gave up: a unique field whose index could not be made, for Setup to show. */
  problem?: string;
  is_required?: boolean; is_unique?: boolean; is_name?: boolean; is_read_only?: boolean; is_custom?: boolean; is_tracked?: boolean; is_indexed?: boolean; values?: Value[];
}
export interface Section { label: string; fields: string[] }
export interface Filter { field: string; op: string; value?: any }
export interface View {
  id: number; name: string; is_mine?: boolean; scope: string; filters: Filter[]; columns: string[]; sort: string[];
  layout: string; board_field?: string; is_standard?: boolean;
}
export interface Obj {
  id: number; name: string; kind: string; label: string; plural_label: string; name_field?: string; parent_field?: string; is_custom?: boolean; default_access?: string;
  fields: Field[]; sections?: Section[]; views?: View[]; related?: { object: string; field: string }[];
  /** What the person may do with its records, and the fields they may read but not change. */
  may: { create: boolean; change: boolean; delete: boolean }; read_only: string[]; hidden: string[];
  /** The teams its records may be with. */
  teams?: number[];
}
export interface Stage { id: number; name: string; category: string; probability?: number; guidance?: string; stall_days?: number; is_active: boolean }
export interface Pipeline { id: number; object: string; name: string; is_default?: boolean; is_active: boolean; stages: Stage[] }
export interface Catalog {
  objects: Obj[]; pipelines: Pipeline[]; tabs: { app: string; object: string }[];
  /** The company's own language, those it offers, and the day its week starts (1 Monday; absent: as each person's language has it). */
  company: { name: string; currency: string; currency_digits: number; time_zone: string; zone_unset?: boolean; fiscal_year_month: number; language: string; languages: string[]; week_start?: number; tax_rate?: number; day_from?: number; day_to?: number };
  /** language: the one the person reads the CRM in, their own choice or their browser's where the company offers it. */
  me: { id: number; name: string; roles: string[]; teams: number[] | null; is_admin: boolean; language: string; language_chosen: boolean; home_app: string; queue_team_id: number | null };
  /** One person uses this CRM: nothing about owners, teams or access is drawn. */
  alone: boolean;
  /** The move that brought the sample data, while it is in; 0 when it is not. */
  sample: number;
}
export interface Query { scope?: string; filters?: Filter[]; sort?: string[]; fields?: string[]; q?: string; after?: string; limit?: number }
export interface Page { records: Rec[]; next?: string }
export interface Group { value: any; label: string; count: number; sums?: Record<string, number | null>; records?: Rec[]; next?: string }
export interface Totals { count: number; sums?: Record<string, number | null>; groups?: Group[]; open?: boolean; uncounted?: boolean }
/** What a move to a stage asks for, and whether the person can see to it now. */
export interface Need { field?: string; label?: string; text: string; is_blocking: boolean; is_met: boolean; can_do_now: boolean }
export interface Tag { name: string; color: string }
export interface Place { kind: string; name: string; label: string; also?: string[]; within?: string; glyph?: Meaning; about?: string; says?: string }
export interface Hit { id: number; object: string; name: string; title?: string; said?: { item: number; kind: string; excerpt: string; at: string; by: string } }
export interface Recent extends Hit { at: number }
/** An approval waiting for an answer: who asks, of whom, about which record, in what words. */
export interface Approval {
  id: number; record_id: number; object: string; name?: string; request: string; requested_by: number | null; 'requested_by.name': string | null; requested_at: string;
  approver_id: number | null; 'approver_id.name'?: string | null; approver_team_id: number | null; 'approver_team_id.name': string | null; flow: string | null; is_yours?: boolean;
  /** The change that started the flow that asks: each field's value before and after, a lookup by name. */
  changed?: Record<string, [any, any]>;
  /** The record's money, by its field. */
  figure_field?: string; figure?: number | null;
}
/** A notice in the bell. One about a task carries the task's day while it is still open; one about a case, its subject. */
export interface Notice { id: number; kind: string; record_id: number | null; report_id?: number | null; object?: string; name?: string; subject?: string; due_date?: string; about?: string; actor_id: number | null; 'actor_id.name': string | null; body?: string; created_at: string; read_at: string | null; merge_id?: number }

/** "Close Date" as "Close date": only words that are plainly words are lowered, never an acronym. */
export const sentence = (label: string) => label.split(' ').map((w, i) => (i && /^[A-Z][a-z]+$/.test(w) ? w.toLowerCase() : w)).join(' ');

/**
 * A change an approval holds is not made: the record stays as it was until the approver says
 * yes. Every screen's save already says a refusal and puts the record back, so a held change
 * arrives the same way, with its sentence ("Sent to Tom Lindqvist to approve."), never as done.
 */
export function held<T>(answer: T): T {
  const said = (answer as { held?: string } | null)?.held;
  if (said) throw new HttpErrorResponse({ status: 202, error: said, headers: new HttpHeaders() });
  return answer;
}

/** What a refused write said: a sentence a line, each with the field it is about ('' for the whole record). */
export interface Refusal { status: number; lines: { field: string; text: string }[] }
export function refusal(e: unknown): Refusal {
  if (!(e instanceof HttpErrorResponse) || typeof e.error !== 'string' || !e.error.trim() || e.status === 0) {
    return { status: e instanceof HttpErrorResponse ? e.status : 0, lines: [{ field: '', text: e instanceof HttpErrorResponse && e.status === 0 ? t('api.unreachable', 'Couldn’t reach the CRM. Check your connection, then try again.') : t('api.failed', 'That didn’t work. Try again in a moment.') }] };
  }
  const fields = (e.headers.get('X-Fields') ?? '').split(','), said = e.headers.get('X-Said');
  if (said) {
    const m = JSON.parse(decodeURIComponent(said.replace(/\+/g, ' '))) as { pattern: string; args?: Record<string, unknown> };
    return { status: e.status, lines: [{ field: fields[0] ?? '', text: say(m.pattern, m.args ?? {}) }] };
  }
  return { status: e.status, lines: e.error.trim().split('\n').map((text, i) => ({ field: fields[i] ?? '', text })) };
}

/**
 * The CRM's server. No member is written for one object: each works on whatever the catalog
 * describes. A write that is refused throws; the caller shows why (refusal). What others
 * change arrives over GET /api/events, and a screen hears of it through onChange.
 */
@Service()
export class Api {
  private readonly http = inject(HttpClient);
  // Nothing is fetched while "/" is prerendered at build time: there is no server then.
  readonly browser = isPlatformBrowser(inject(PLATFORM_ID));

  readonly catalog = httpResource<Catalog>(() => (this.browser ? '/api/catalog' : undefined));
  private readonly zoned = effect(() => this.catalog.hasValue() && useZone(this.catalog.value().company.time_zone));
  /** A company never given a time zone takes its first Admin's browser's, which Setup shows and changes. */
  private readonly placed = effect(() => {
    const c = this.catalog.hasValue() && this.catalog.value();
    if (c && c.company.zone_unset && c.me.is_admin && browserZone() !== c.company.time_zone) untracked(() => firstValueFrom(this.http.post('/api/setup/zone', { time_zone: browserZone() })).then(() => this.catalog.reload()));
  });
  /** The language every screen is in: the one the server says is the person's. */
  readonly lang = lang;
  private readonly spoken = effect(() => {
    const language = this.catalog.hasValue() && this.catalog.value().me.language;
    if (language) untracked(() => useLanguage(language));
  });
  readonly who = httpResource<{ id: string; email: string; name: string }>(() => (this.browser ? '/_llocal/me' : undefined));
  /** The catalog, with each field's label in sentence case, as every screen writes words ("Close date"). */
  readonly cat = computed<Catalog | undefined>(() => {
    if (!this.catalog.hasValue()) return undefined;
    const c = this.catalog.value();
    return { ...c, objects: c.objects.map(o => ({ ...o, fields: o.fields.map(f => ({ ...f, label: sentence(f.label) })) })) };
  });
  /** The people who use the CRM, by their number: who an owner or a change's author is. */
  private readonly users = httpResource<Page>(() => (this.browser ? '/api/records/user?limit=200&fields=name,email' : undefined));
  readonly people = computed(() => new Map((this.users.hasValue() ? this.users.value().records : []).map(u => [u['id'] as number, u['name'] as string])));
  /** A colleague by their address: mail to one of them names them, as their face and name. */
  readonly colleagues = computed(() => new Map((this.users.hasValue() ? this.users.value().records : []).filter(u => u['email']).map(u => [String(u['email']).toLowerCase(), u['name'] as string])));
  readonly me = computed(() => this.cat()?.me);
  /** Whether the person is an Admin; undefined while the catalog loads. */
  readonly admin = computed(() => (this.catalog.hasValue() ? !!this.catalog.value().me.is_admin : this.catalog.status() === 'error' ? false : undefined));
  /** Objects a screen knows beside the catalog's: what a report can also be of. */
  private readonly beside = signal<Obj[]>([]);
  adopt(objects: Obj[]) { this.beside.set(objects.map(o => ({ ...o, fields: o.fields.map(f => ({ ...f, label: sentence(f.label) })) }))); }
  private readonly byName = computed(() => new Map([...this.beside(), ...(this.cat()?.objects ?? [])].map(o => [o.name, o])));
  private readonly stages = computed(() => new Map((this.cat()?.pipelines ?? []).flatMap(p => p.stages.map(s => [s.id, { stage: s, pipeline: p }] as const))));
  /** Records this person opened lately, on this device, newest first. */
  readonly recent = signal<Recent[]>(this.stored());
  /** The server cannot be reached; set by the stream of events, cleared when it opens again. */
  readonly offline = signal(false);
  /** The bell's count: the one number every screen and width shows. */
  readonly unread = signal(0);
  /** It is set only from an answer asked after the last it took, or after what was read here. */
  private sentUnread = 0;
  private heardUnread = 0;

  constructor() {
    if (!this.browser) return;
    this.listen();
    effect(() => { if (this.cat()) untracked(() => this.countUnread()); });
    this.onChange(object => (object === 'notification' || object === '*') && this.countUnread());
    // Due work is done a slice at a time while someone has the CRM open.
    setInterval(() => !document.hidden && this.work(), 60_000);
  }
  /** Does the work that is due now, a slice at a time: what a press just queued, without waiting for the minute. */
  async work() { while ((await firstValueFrom(this.http.post<{ more: boolean }>('/api/work', {}))).more); }

  // ---- The catalog, read.
  object(name: string): Obj | undefined { return this.byName().get(name); }
  field(object: string, name: string): Field | undefined { return this.object(object)?.fields.find(f => f.name === name); }
  /** What a field's value is, whatever worked it out: a formula's or a roll-up's own type. */
  kind(f: Field): string {
    if (f.type === 'formula') return f.formula_type ?? 'text';
    if (f.type !== 'rollup') return f.type;
    const of = f.rollup?.field ? this.field(f.rollup.object, f.rollup.field) : undefined;
    return of ? this.kind(of) : 'number';
  }
  pipeline(object: string): Pipeline | undefined { return this.cat()?.pipelines.find(p => p.object === object && p.is_default) ?? this.cat()?.pipelines.find(p => p.object === object); }
  stage(id: number): Stage | undefined { return this.stages().get(id)?.stage; }
  /** Nobody has touched it for longer than its stage allows. */
  stalled(r: Rec) { return stalled(r['last_activity_at'], this.stage(r['stage_id'])?.stall_days); }
  /** The fewest days quiet after which an open deal stalls, as its stages say: 14 unless one says less. */
  stallDays(object: string) { return Math.min(...(this.pipeline(object)?.stages ?? []).filter(s => s.category === 'open').map(s => s.stall_days ?? 14), 14); }
  /** A pipeline with a Won is a path of dashes; any other is a status, a word in a pill. */
  isPath(p: Pipeline | undefined) { return !!p?.stages.some(s => s.category === 'won'); }
  /** How far along its own pipeline a stage is, for the Stage mark: its place among the open stages and how many there are; or won or lost. */
  dashes(id: number): readonly [number, number] | 'won' | 'lost' {
    const at = this.stages().get(id);
    if (!at) return [1, 4];
    if (at.stage.category === 'won' || at.stage.category === 'lost') return at.stage.category;
    const open = at.pipeline.stages.filter(s => (s.is_active || s === at.stage) && s.category !== 'won' && s.category !== 'lost');
    return [open.indexOf(at.stage) + 1, open.length];
  }
  /** The same, for an object whose path is a picklist (Facts.path): the value it ends well in is won, the one it ends badly in all hollow. */
  valueDashes(object: string, value: string): readonly [number, number] | 'won' | 'lost' {
    const path = app.objects[object]!.path!, values = (this.field(object, path.field)?.values ?? []).filter(v => v.is_active);
    if (values.find(v => v.value === value)?.meaning === 'converted') return 'won';
    const lost = this.lostValue(object), open = values.filter(v => v.meaning !== 'converted' && v.value !== lost);
    return [value === lost ? 0 : open.findIndex(v => v.value === value) + 1, open.length];
  }
  lostValue(object: string) { const path = app.objects[object]!.path!; return this.field(object, path.field)?.values?.find(v => v.value.toLowerCase() === path.lost.value)?.value; }
  /** A status's tone, from its stage's category. */
  tone(id: number): string { return ({ on_hold: 'hold' } as Record<string, string>)[this.stage(id)?.category ?? ''] ?? this.stage(id)?.category ?? ''; }
  /** The record is over: won, lost, solved or closed, or a task that is done. */
  closed(object: string, r: Rec): boolean {
    if (r['is_closed'] != null) return !!r['is_closed'];
    if (r['stage_id'] != null) return ['won', 'lost', 'solved', 'closed'].includes(this.stage(r['stage_id'])?.category ?? '');
    return this.field(object, 'status')?.values?.find(v => v.value === r['status'])?.meaning === 'closed';
  }
  /**
   * Whether the person may change this field of this object's records, and of this record when it says (its _may).
   * What is added up from a record's lines (a deal's amount from its products) is typed only while it has none: the
   * record says so in has_manual_<field>.
   */
  editable(o: Obj, f: Field, r?: Rec): boolean {
    return o.may.change && r?.['_may']?.change !== false && !o.read_only.includes(f.name) && f.type !== 'formula' && f.type !== 'auto_number' && (!f.is_read_only || (f.type === 'rollup' && !!this.field(o.name, 'has_manual_' + f.name) && r?.['has_manual_' + f.name] !== false));
  }
  /** Keeps the person's choice of language for them, wherever they sign in. */
  async setLanguage(language: string) { await firstValueFrom(this.http.patch('/api/me/settings', { language })); }
  /** exact: a quote's money, to the cent where it has cents. */
  money(minor: number, exact = false) { const c = this.cat()!.company; return money(minor, c.currency, c.currency_digits, exact); }
  short(minor: number) { const c = this.cat()!.company; return short(minor, c.currency, c.currency_digits); }
  /** What is typed for an amount, as the whole minor units the server keeps, and back. */
  toMinor(units: number) { return Math.round(units * 10 ** this.cat()!.company.currency_digits); }
  fromMinor(minor: number) { return minor / 10 ** this.cat()!.company.currency_digits; }

  // ---- Records.
  /**
   * A read asks only for what the person may see: a field hidden from their role is left out of
   * what is fetched, summed, sorted and filtered, so no screen fails for a field it may not show.
   */
  private params(object: string, q: Query, more: Record<string, string> = {}) {
    const hidden = new Set(this.object(object)?.hidden ?? []), seen = (f: string) => !hidden.has(f.replace(/^-/, '').split('.')[0]);
    const p: Record<string, string> = { ...more };
    if (more['totals'] !== undefined) p['totals'] = more['totals'].split(',').filter(f => f && seen(f)).join(',');
    if (q.scope) p['scope'] = q.scope;
    const filters = q.filters?.filter(f => seen(f.field));
    if (filters?.length) p['filter'] = JSON.stringify(filters);
    const sort = q.sort?.filter(seen), fields = q.fields?.filter(seen);
    if (sort?.length) p['sort'] = sort.join(',');
    if (fields?.length) p['fields'] = fields.join(',');
    if (q.q) p['q'] = q.q;
    if (q.after) p['after'] = q.after;
    if (q.limit) p['limit'] = String(q.limit);
    return { params: p };
  }
  list(object: string, q: Query = {}) { return firstValueFrom(this.http.get<Page>(`/api/records/${object}`, this.params(object, q))); }
  totals(object: string, q: Query, sums: string[] = []) { return firstValueFrom(this.http.get<Totals>(`/api/records/${object}`, this.params(object, q, { totals: sums.join(',') }))); }
  board(object: string, q: Query, sums: string[], group: string, each = 20) { return firstValueFrom(this.http.get<Totals>(`/api/records/${object}`, this.params(object, q, { totals: sums.join(','), group, each: String(each) }))); }
  get(object: string, id: number, fields: string[] = []) { return firstValueFrom(this.http.get<Rec>(`/api/records/${object}/${id}`, { params: fields.length ? { fields: fields.join(',') } : {} })); }
  create(object: string, values: Rec) { return firstValueFrom(this.http.post<Rec>(`/api/records/${object}`, { values })); }
  /** was is what the person saw of each field they changed: the server refuses if it changed meanwhile. */
  change(object: string, id: number, values: Rec, was: Rec) { return firstValueFrom(this.http.patch<Rec>(`/api/records/${object}/${id}`, { values, was })).then(held); }
  remove(object: string, id: number) { return firstValueFrom(this.http.delete(`/api/records/${object}/${id}`)); }
  /** A record nobody has, made the person's: refused with who took it, when someone was a moment sooner. */
  take(object: string, id: number) { return firstValueFrom(this.http.post<Rec>(`/api/records/${object}/${id}/take`, {})); }
  bulk(object: string, ids: number[], change: { values?: Rec; delete?: boolean }) { return firstValueFrom(this.http.post<{ held?: string[] } | null>(`/api/records/${object}/bulk`, { ids, ...change })).then(r => held(r && { held: r.held?.join(' ') })); }

  // ---- What was said and what is next, on a record.

  // ---- Stages, and what only one object does.
  bin() { return firstValueFrom(this.http.get<Rec[]>('/api/bin')); }
  restore(id: number) { return firstValueFrom(this.http.post(`/api/bin/${id}/restore`, {})); }
  async saveView(object: string, view: Partial<View>) {
    const saved = await firstValueFrom(this.http.post<{ id: number }>(`/api/views/${object}`, view));
    this.catalog.reload();
    return saved.id;
  }
  async deleteView(id: number) { await firstValueFrom(this.http.delete(`/api/views/${id}`)); this.catalog.reload(); }
  /** "Search or go to": the places and the records what was typed is found in. */
  search(q: string) { return firstValueFrom(this.http.get<{ go: Place[]; records: Hit[] }>('/api/search', { params: { q } })); }
  /** A lookup's type-ahead: the records of one object whose names start with what was typed. */
  async names(object: string, q: string) { return (await firstValueFrom(this.http.get<{ records: Hit[] }>('/api/search', { params: { q, object, names: '1' } }))).records; }

  // ---- The forecast, tasks, the calendar and the bell.
  bell(before?: number) { return firstValueFrom(this.http.get<{ notifications: Notice[]; unread: number }>('/api/notifications', { params: before ? { before } : {} })); }
  countUnread() {
    const mine = this.askUnread();
    firstValueFrom(this.http.get<{ unread: number }>('/api/notifications/count')).then(n => this.tookUnread(mine, n.unread), () => {});
  }
  /** A turn to set the count: what is asked or read now outranks every answer asked before. */
  askUnread() { return ++this.sentUnread; }
  tookUnread(mine: number, unread: number) {
    if (mine < this.heardUnread) return;
    this.heardUnread = mine;
    this.unread.set(unread);
  }
  /** One notice read, or with no id every one. */
  read(id?: number) { return firstValueFrom(this.http.post(id ? `/api/notifications/${id}/read` : '/api/notifications/read', {})); }

  /** Opening a record: the server keeps it for Recently viewed, and this device for search's Recent. */
  seen(object: string, id: number, name: string) {
    this.http.post(`/api/records/${object}/${id}/view`, {}).subscribe();
    this.recent.update(all => [{ object, id, name, at: Date.now() }, ...all.filter(r => r.id !== id)].slice(0, 12));
    localStorage.setItem(`${app.id}.recent`, JSON.stringify(this.recent()));
  }
  forget(id: number) {
    this.recent.update(all => all.filter(r => r.id !== id));
    localStorage.setItem(`${app.id}.recent`, JSON.stringify(this.recent()));
  }
  private stored(): Recent[] { return this.browser ? JSON.parse(localStorage.getItem(`${app.id}.recent`) ?? '[]') : []; }

  /** Sample data in with one press, and out with one: each answers once it is done. What was opened of it goes from Recent with it. */
  async loadSample() {
    await firstValueFrom(this.http.post('/api/setup/sample', {}));
    this.catalog.reload();
  }
  async removeSample() {
    await firstValueFrom(this.http.delete('/api/setup/sample'));
    this.recent.set([]);
    localStorage.removeItem(`${app.id}.recent`);
    this.catalog.reload();
  }

  // ---- What others change.
  private readonly heard = new Set<(object: string, id?: number) => void>();
  /** Calls back when records of an object changed ('*' when everything may have); returns how to stop. */
  onChange(hear: (object: string, id?: number) => void) {
    this.heard.add(hear);
    return () => this.heard.delete(hear);
  }

  /**
   * GET /api/events: each message names what changed, "opportunity 1003", "opportunity" or
   * "catalog". When the stream opens again (after the app slept, or the page was in the
   * background) everything may have changed. A page in the background holds no stream open,
   * so the app can sleep.
   */
  private listen() {
    let events: EventSource | undefined;
    let opened = false;
    const open = () => {
      events = new EventSource('/api/events');
      events.onopen = () => {
        this.offline.set(false);
        if (opened) {
          this.catalog.reload();
          this.heard.forEach(h => h('*'));
        }
        opened = true;
      };
      events.onerror = () => this.offline.set(!navigator.onLine || events?.readyState === EventSource.CLOSED);
      events.onmessage = e => {
        const [object, id] = String(e.data).split(' ');
        if (object === 'catalog') this.catalog.reload();
        else this.heard.forEach(h => h(object, id ? Number(id) : undefined));
      };
    };
    document.addEventListener('visibilitychange', () => {
      if (document.hidden) {
        events?.close();
        events = undefined;
      } else if (!events) {
        open();
      }
    });
    addEventListener('offline', () => this.offline.set(true));
    if (!document.hidden) open();
  }
}
