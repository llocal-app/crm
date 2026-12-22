import { isPlatformBrowser } from '@angular/common';
import { HttpClient, HttpErrorResponse, HttpHeaders, httpResource } from '@angular/common/http';
import { PLATFORM_ID, Service, computed, effect, inject, signal, untracked } from '@angular/core';
import { firstValueFrom } from 'rxjs';
import { browserZone, money, seconds, short, spelled, stalled, useDates, useZone } from './format';
import { lang, say, t, useLanguage } from './i18n';
import { app } from './manifest';
import type { Meaning } from './marks/marks-shell';

export type Rec = Record<string, any>;
export interface Value { value: string; label: string; color?: string; meaning?: string; is_default?: boolean; is_active: boolean; when?: string[] }
export interface Field {
  id: number; name: string; label: string; help?: string; blank?: string; type: string; lookup?: string; on_delete?: string; converts_to?: string; controlling_field?: string; kind?: string;
  formula_type?: string; rollup?: { fn: string; object: string; field?: string }; default_value?: string; scale?: number;
  problem?: string;
  is_required?: boolean; is_unique?: boolean; is_name?: boolean; is_read_only?: boolean; is_custom?: boolean; is_tracked?: boolean; is_indexed?: boolean; values?: Value[];
}
export interface Section { label: string; fields: string[] }
export interface Filter { field: string; op: string; value?: any }
export interface Share { with: string; whom?: string; edit?: boolean; name?: string }
export interface Standing { owner_id?: number; 'owner_id.name'?: string; is_mine: boolean; is_starred?: boolean; shared: Share[]; may_change: boolean; may_give?: boolean }
export interface View {
  id: number; name: string; is_mine?: boolean; scope: string; filters: Filter[]; columns: string[]; sort: string[];
  layout: string; board_field?: string; group_field?: string; is_standard?: boolean; owner_id?: number; shared?: Share[]; may_change?: boolean;
}
export interface Obj {
  id: number; name: string; kind: string; label: string; plural_label: string; name_field?: string; title_field?: string; parent_field?: string; is_custom?: boolean; default_access?: string;
  fields: Field[]; sections?: Section[]; views?: View[]; related?: { object: string; field: string }[];
  may: { create: boolean; change: boolean; delete: boolean }; read_only: string[]; hidden: string[];
  teams?: number[];
}
export interface Stage { id: number; name: string; category: string; probability?: number; guidance?: string; stall_days?: number; is_active: boolean; is_over?: boolean }
export interface Pipeline { id: number; object: string; name: string; is_default?: boolean; is_active: boolean; stages: Stage[] }
export interface Catalog {
  objects: Obj[]; pipelines: Pipeline[]; tabs: { app: string; object: string }[];
  company: { name: string; banner?: string; banner_url?: string; dates?: string; time_unit?: string; currency: string; currency_digits: number; time_zone: string; zone_unset?: boolean; fiscal_year_month: number; language: string; languages: string[]; week_start?: number; tax_rate?: number; day_from?: number; day_to?: number; workday: number; workdays: number };
  me: { id: number; name: string; roles: string[]; teams: number[] | null; is_admin: boolean; language: string; language_chosen: boolean; home_app: string; queue_team_id: number | null; starred_views: number[]; view_columns: Record<number, string[]> };
  alone: boolean;
  sample: number;
  sample_state?: 'loading' | 'checking' | 'done' | 'failed' | 'undoing' | 'stuck';
  keys?: string;
}
export interface Query { scope?: string; filters?: Filter[]; sort?: string[]; fields?: string[]; q?: string; after?: string; limit?: number }
export interface Page { records: Rec[]; next?: string }
export interface Group { value: any; label: string; count: number; sums?: Record<string, number | null>; records?: Rec[]; next?: string }
export interface Totals { count: number; sums?: Record<string, number | null>; groups?: Group[]; open?: boolean; uncounted?: boolean }
export interface Need { field?: string; label?: string; text: string; is_blocking: boolean; is_met: boolean; can_do_now: boolean }
export interface Tag { name: string; color: string }
export interface Place { kind: string; name: string; label: string; also?: string[]; within?: string; glyph?: Meaning; about?: string; says?: string }
export interface Hit { id: number; object: string; name: string; title?: string; said?: { item: number; kind: string; excerpt: string; at: string; by: string } }
export interface Recent extends Hit { at: number }
export interface Approval {
  id: number; record_id: number; object: string; name?: string; subject?: string; request: string; requested_by: number | null; 'requested_by.name': string | null; requested_at: string;
  approver_id: number | null; 'approver_id.name'?: string | null; approver_team_id: number | null; 'approver_team_id.name': string | null; flow: string | null; is_yours?: boolean;
  changed?: Record<string, [any, any]>;
  figure_field?: string; figure?: number | null;
}
export interface Notice { id: number; kind: string; record_id: number | null; report_id?: number | null; object?: string; name?: string; subject?: string; due_date?: string; about?: string; actor_id: number | null; 'actor_id.name': string | null; body?: string; created_at: string; read_at: string | null; merge_id?: number; page?: string; says?: any; teller?: string; flow?: FlowNews; ask?: Wish }
/** What became of a flow, for whoever looks after it, and what an Admin is asked for or has allowed. */
export interface FlowNews { id: number; name: string; page: string; did: 'failed' | 'broken' | 'held' | 'stopped'; step?: number; why: string; said?: { key: string; args?: Record<string, any> } }
export interface Wish { what: 'flow' | 'places' | 'letters'; address?: string; flow_id?: number; flow?: string; place?: string }


export const sentence = (label: string) => label.split(' ').map((w, i) => (i && /^[A-Z][a-z]+$/.test(w) ? w.toLowerCase() : w)).join(' ');
const worded = (all: Obj[]): Obj[] => all.map(o => ({ ...o, fields: o.fields.map(f => ({ ...f, label: sentence(f.label) })) }));

export function held<T>(answer: T): T {
  const said = (answer as { held?: string } | null)?.held;
  if (said) throw new HttpErrorResponse({ status: 202, error: said, headers: new HttpHeaders() });
  return answer;
}

// A refusal may Ask for what an Admin alone allows: addresses outside, or a flow's call.
export interface Refusal { status: number; lines: { field: string; text: string }[]; ask?: string }
export function refusal(e: unknown): Refusal {
  if (!(e instanceof HttpErrorResponse) || typeof e.error !== 'string' || !e.error.trim() || e.status === 0) {
    return { status: e instanceof HttpErrorResponse ? e.status : 0, lines: [{ field: '', text: e instanceof HttpErrorResponse && e.status === 0 ? t('api.unreachable', 'Couldn’t reach the {app}. Check your connection, then try again.') : t('api.failed', 'That didn’t work. Try again in a moment.') }] };
  }
  const fields = (e.headers.get('X-Fields') ?? '').split(','), said = e.headers.get('X-Said'), ask = e.headers.get('X-Ask') ?? undefined;
  if (said) {
    const m = JSON.parse(decodeURIComponent(said.replace(/\+/g, ' '))) as { pattern: string; args?: Record<string, unknown> };
    return { status: e.status, ask, lines: [{ field: fields[0] ?? '', text: say(m.pattern, m.args ?? {}) }] };
  }
  return { status: e.status, ask, lines: e.error.trim().split('\n').map((text, i) => ({ field: fields[i] ?? '', text })) };
}

@Service()
export class Api {
  private readonly http = inject(HttpClient);
  // Nothing is fetched while "/" is prerendered at build time: there is no server then.
  readonly browser = isPlatformBrowser(inject(PLATFORM_ID));

  readonly catalog = httpResource<Catalog>(() => (this.browser ? '/api/catalog' : undefined));
  private readonly zoned = effect(() => { if (this.catalog.hasValue()) { const { time_zone, dates } = this.catalog.value().company; useZone(time_zone); useDates(dates); } });
  private readonly placed = effect(() => {
    const c = this.catalog.hasValue() && this.catalog.value();
    if (c && c.company.zone_unset && c.me.is_admin && browserZone() !== c.company.time_zone) untracked(() => firstValueFrom(this.http.post('/api/setup/zone', { time_zone: browserZone() })).then(() => this.catalog.reload()));
  });
  readonly lang = lang;
  private readonly spoken = effect(() => {
    const language = this.catalog.hasValue() && this.catalog.value().me.language;
    if (language) untracked(() => useLanguage(language));
  });
  readonly who = httpResource<{ id: string; email: string; name: string }>(() => (this.browser ? '/_llocal/me' : undefined));
  readonly cat = computed<Catalog | undefined>(() => {
    if (!this.catalog.hasValue()) return undefined;
    const c = this.catalog.value();
    return { ...c, objects: worded(c.objects) };
  });
  private readonly users = httpResource<Page>(() => (this.browser ? '/api/records/user?limit=200&fields=name,email' : undefined));
  readonly people = computed(() => new Map((this.users.hasValue() ? this.users.value().records : []).map(u => [u['id'] as number, u['name'] as string])));
  readonly colleagues = computed(() => new Map((this.users.hasValue() ? this.users.value().records : []).filter(u => u['email']).map(u => [String(u['email']).toLowerCase(), u['name'] as string])));
  readonly me = computed(() => this.cat()?.me);
  readonly admin = computed(() => (this.catalog.hasValue() ? !!this.catalog.value().me.is_admin : this.catalog.status() === 'error' ? false : undefined));
  private readonly beside = signal<Obj[]>([]);
  adopt(objects: Obj[]) { this.beside.set(worded(objects)); }
  private readonly byName = computed(() => new Map([...this.beside(), ...(this.cat()?.objects ?? [])].map(o => [o.name, o])));
  private readonly stages = computed(() => new Map((this.cat()?.pipelines ?? []).flatMap(p => p.stages.map(s => [s.id, { stage: s, pipeline: p }] as const))));
  readonly recent = signal<Recent[]>(this.stored());
  readonly offline = signal(false);
  readonly unread = signal(0);
  private sentUnread = 0;
  private heardUnread = 0;

  constructor() {
    if (!this.browser) return;
    this.listen();
    effect(() => { if (this.cat()) untracked(() => this.countUnread()); });
    this.onChange(object => (object === 'notification' || object === '*') && this.countUnread());
    setInterval(() => !document.hidden && this.work(), 60_000);
  }
  async work() { while ((await firstValueFrom(this.http.post<{ more: boolean }>('/api/work', {}))).more); }

  object(name: string): Obj | undefined { return this.byName().get(name); }
  field(object: string, name: string): Field | undefined { return this.object(object)?.fields.find(f => f.name === name); }
  kind(f: Field): string {
    if (f.type === 'formula') return f.formula_type ?? 'text';
    if (f.type !== 'rollup') return f.type;
    const of = f.rollup?.field ? this.field(f.rollup.object, f.rollup.field) : undefined;
    return of ? this.kind(of) : 'number';
  }
  pipeline(object: string): Pipeline | undefined { return this.cat()?.pipelines.find(p => p.object === object && p.is_default) ?? this.cat()?.pipelines.find(p => p.object === object); }
  stage(id: number): Stage | undefined { return this.stages().get(id)?.stage; }
  stalled(r: Rec) { return stalled(r['last_activity_at'], this.stage(r['stage_id'])?.stall_days); }
  stallDays(object: string) { return Math.min(...(this.pipeline(object)?.stages ?? []).filter(s => s.category === 'open').map(s => s.stall_days ?? 14), 14); }
  isPath(p: Pipeline | undefined) { return !!p?.stages.some(s => s.category === 'won'); }
  dashes(id: number): readonly [number, number] | 'won' | 'lost' {
    const at = this.stages().get(id);
    if (!at) return [1, 4];
    if (at.stage.category === 'won' || at.stage.category === 'lost') return at.stage.category;
    const open = at.pipeline.stages.filter(s => (s.is_active || s === at.stage) && s.category !== 'won' && s.category !== 'lost');
    return [open.indexOf(at.stage) + 1, open.length];
  }
  valueDashes(object: string, value: string): readonly [number, number] | 'won' | 'lost' {
    const path = app.objects[object]!.path!, values = (this.field(object, path.field)?.values ?? []).filter(v => v.is_active);
    if (values.find(v => v.value === value)?.meaning === 'converted') return 'won';
    const lost = this.lostValue(object), open = values.filter(v => v.meaning !== 'converted' && v.value !== lost);
    return [value === lost ? 0 : open.findIndex(v => v.value === value) + 1, open.length];
  }
  lostValue(object: string) { const path = app.objects[object]!.path!; return this.field(object, path.field)?.values?.find(v => v.value.toLowerCase() === path.lost.value)?.value; }
  tone(id: number): string { const category = this.stage(id)?.category ?? ''; return app.tones?.[category] ?? category; }
  closed(object: string, r: Rec): boolean {
    if (r['is_closed'] != null) return !!r['is_closed'];
    const stage = this.object(object)?.fields.find(f => f.type === 'stage')?.name;
    if (stage && r[stage] != null) return !!this.stage(r[stage])?.is_over;
    return this.field(object, 'status')?.values?.find(v => v.value === r['status'])?.meaning === 'closed';
  }
  editable(o: Obj, f: Field, r?: Rec): boolean {
    return f.type !== 'rank' && o.may.change && r?.['_may']?.change !== false && !o.read_only.includes(f.name) && f.type !== 'formula' && f.type !== 'auto_number' && (!f.is_read_only || (f.type === 'rollup' && !!this.field(o.name, 'has_manual_' + f.name) && r?.['has_manual_' + f.name] !== false));
  }
  async setLanguage(language: string) { await firstValueFrom(this.http.patch('/api/me/settings', { language })); }
  money(minor: number, exact = false) { const c = this.cat()!.company; return money(minor, c.currency, c.currency_digits, exact); }
  short(minor: number) { const c = this.cat()!.company; return short(minor, c.currency, c.currency_digits); }
  private readonly lengths = () => { const c = this.cat()!.company; return { w: c.workday * c.workdays, d: c.workday, h: 3600, m: 60, s: 1 } as Record<string, number>; };
  spelled(seconds: number) { return spelled(seconds, this.lengths()); }
  seconds(text: string) { return seconds(/\d\s*$/.test(text) ? text + (this.cat()!.company.time_unit ?? '') : text, this.lengths()); }
  toMinor(units: number) { return Math.round(units * 10 ** this.cat()!.company.currency_digits); }
  fromMinor(minor: number) { return minor / 10 ** this.cat()!.company.currency_digits; }

  params(object: string, q: Query, more: Record<string, string> = {}) {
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
  change(object: string, id: number, values: Rec, was: Rec) { return firstValueFrom(this.http.patch<Rec>(`/api/records/${object}/${id}`, { values, was })).then(held); }
  remove(object: string, id: number) { return firstValueFrom(this.http.delete(`/api/records/${object}/${id}`)); }
  take(object: string, id: number) { return firstValueFrom(this.http.post<Rec>(`/api/records/${object}/${id}/take`, {})); }
  bulk(object: string, ids: number[], change: { values?: Rec; delete?: boolean }) { return firstValueFrom(this.http.post<{ held?: string[] } | null>(`/api/records/${object}/bulk`, { ids, ...change })).then(r => held(r && { held: r.held?.join(' ') })); }

  bin() { return firstValueFrom(this.http.get<Rec[]>('/api/bin')); }
  restore(id: number) { return firstValueFrom(this.http.post(`/api/bin/${id}/restore`, {})); }
  async saveView(object: string, view: Partial<View>) {
    const saved = await firstValueFrom(this.http.post<{ id: number }>(`/api/views/${object}`, view));
    this.catalog.reload();
    return saved.id;
  }
  starred() { return firstValueFrom(this.http.get<Hit[]>('/api/starred')); }
  search(q: string) { return firstValueFrom(this.http.get<{ go: Place[]; records: Hit[] }>('/api/search', { params: { q } })); }
  private readonly calls = signal<Record<string, string>>({});
  private readonly wanted = new Map<string, Set<number>>();
  /** What a record is called. One not known yet is asked for with whatever else is wanted at that moment, and blank until then. */
  called(object: string, id: number): string {
    if (object === 'user') return this.people().get(id) ?? '';
    const known = this.calls()[`${object}:${id}`];
    if (known === undefined && this.browser) {
      if (!this.wanted.size) setTimeout(() => this.callAll());
      this.wanted.set(object, (this.wanted.get(object) ?? new Set()).add(id));
    }
    return known ?? '';
  }
  knows(object: string, id: number, name: string) { this.calls.update(all => ({ ...all, [`${object}:${id}`]: name })); }
  private async callAll() {
    const all = [...this.wanted];
    this.wanted.clear();
    for (const [object, ids] of all) {
      const page = await this.list(object, { fields: ['name'], filters: [{ field: 'id', op: 'in', value: [...ids] }], limit: 200 }).catch(() => undefined);
      this.calls.update(known => ({ ...known, ...Object.fromEntries([...ids].map(id => [`${object}:${id}`, String(page?.records.find(r => r['id'] === id)?.['name'] ?? t('input.unseen', 'One you can’t see'))])) }));
    }
  }
  async names(object: string, q: string) { return (await firstValueFrom(this.http.get<{ records: Hit[] }>('/api/search', { params: { q, object, names: '1' } }))).records; }

  bell(before = 0, part = '', unread = false) { return firstValueFrom(this.http.get<{ notifications: Notice[]; unread: number; apart: number }>('/api/notifications', { params: { ...(before ? { before } : {}), ...(part ? { part } : {}), ...(unread ? { unread: 'yes' } : {}) } })); }
  countUnread() {
    const mine = this.askUnread();
    firstValueFrom(this.http.get<{ unread: number }>('/api/notifications/count')).then(n => this.tookUnread(mine, n.unread), () => {});
  }
  askUnread() { return ++this.sentUnread; }
  tookUnread(mine: number, unread: number) {
    if (mine < this.heardUnread) return;
    this.heardUnread = mine;
    this.unread.set(unread);
  }
  read(id?: number) { return firstValueFrom(this.http.post(id ? `/api/notifications/${id}/read` : '/api/notifications/read', {})); }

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

  async loadSample() {
    await firstValueFrom(this.http.post('/api/setup/sample', {}));
    this.catalog.reload();
  }
  async removeSample() {
    const run = await firstValueFrom(this.http.delete<{ is_undoing?: boolean }>('/api/setup/sample'));
    this.recent.set([]);
    localStorage.removeItem(`${app.id}.recent`);
    this.catalog.reload();
    return !run.is_undoing;
  }

  private readonly heard = new Set<(object: string, id?: number) => void>();
  onChange(hear: (object: string, id?: number) => void) {
    this.heard.add(hear);
    return () => this.heard.delete(hear);
  }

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
