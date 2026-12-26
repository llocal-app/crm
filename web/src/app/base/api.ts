import { isPlatformBrowser } from '@angular/common';
import { HttpClient, HttpErrorResponse, HttpHeaders, httpResource } from '@angular/common/http';
import { PLATFORM_ID, Service, computed, effect, inject, linkedSignal, signal, untracked } from '@angular/core';
import { firstValueFrom } from 'rxjs';
import { browserZone, money, seconds, short, spelled, stalled, useDates, useZone } from './format-shell';
import { lang, say, t, useLanguage } from './i18n';
import { app } from './manifest';
import type { Meaning } from './marks/marks-shell';
import { steady } from './steady';

export type Rec = Record<string, any>;
export interface Value { value: string; label: string; color?: string; meaning?: string; is_default?: boolean; is_active: boolean; when?: string[] }
export interface Field {
  id: number; name: string; label: string; help?: string; blank?: string; type: string; lookup?: string; on_delete?: string; converts_to?: string; controlling_field?: string; kind?: string;
  formula_type?: string; rollup?: { fn: string; object: string; field?: string }; default_value?: string; scale?: number;
  problem?: string;
  /** The one record it belongs to, and what it is called there, where another place has one of its name. */
  place?: { id: number; name: string }; short?: string;
  is_bound?: boolean; is_required?: boolean; is_unique?: boolean; is_name?: boolean; is_read_only?: boolean; is_custom?: boolean; is_tracked?: boolean; is_indexed?: boolean; values?: Value[];
}
export interface Section { label: string; fields: string[] }
export interface Filter { field: string; op: string; value?: any }
export interface Share { with: string; whom?: string; edit?: boolean; name?: string; shut?: number }
export interface Standing { owner_id?: number; 'owner_id.name'?: string; is_mine: boolean; is_starred?: boolean; shared: Share[]; may_change: boolean; may_give?: boolean; of?: string }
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
export interface Stage { id: number; name: string; place?: { id: number; name: string }; category: string; probability?: number; guidance?: string; stall_days?: number; is_active: boolean; is_over?: boolean }
export interface Pipeline { id: number; object: string; name: string; is_default?: boolean; is_active: boolean; stages: Stage[] }
export interface Catalog {
  objects: Obj[]; pipelines: Pipeline[]; tabs: { app: string; object: string }[];
  company: { name: string; banner?: string; banner_url?: string; dates?: string; time_unit?: string; time_shown?: string; currency: string; currency_digits: number; time_zone: string; zone_unset?: boolean; fiscal_year_month: number; language: string; languages: string[]; week_start?: number; tax_rate?: number; day_from?: number; day_to?: number; workday: number; workdays: number; emoji_open: boolean };
  me: { id: number; name: string; roles: string[]; teams: number[] | null; is_admin: boolean; time_zone: string | null; language: string; language_chosen: boolean; look: 'light' | 'dark' | null; home_app: string; csv_separator: ',' | ';'; queue_team_id: number | null; starred_views: number[]; view_columns: Record<number, string[]>; emoji: { tone?: number; used?: Record<string, number> }; push_words?: boolean; install_offered?: string };
  alone: boolean;
  sample: number;
  sample_state?: 'loading' | 'checking' | 'done' | 'failed' | 'undoing' | 'stuck';
  keys?: string;
  linked?: Sibling[];
  /** The app can be installed at this address; `offer` once the person has used it a while. */
  installs?: { offer: boolean };
}
export interface Sibling { slug: string; name: string; address: string }
export interface Query { scope?: string; filters?: Filter[]; sort?: string[]; fields?: string[]; q?: string; after?: string; limit?: number }
export interface Page { records: Rec[]; next?: string }
export interface Group { value: any; label: string; count: number; sums?: Record<string, number | null>; records?: Rec[]; next?: string }
export interface Totals { count: number; sums?: Record<string, number | null>; groups?: Group[]; open?: boolean; uncounted?: boolean }
export interface Need { field?: string; label?: string; text: string; is_blocking: boolean; is_met: boolean; can_do_now: boolean }
export interface Tag { name: string; color: string }
export interface Place { kind: string; name: string; label: string; also?: string[]; within?: string; glyph?: Meaning; about?: string; says?: string; thing?: string; id?: number }
export interface Hit { id: number; object: string; name: string; title?: string; said?: { item: number; kind: string; excerpt: string; at: string; by: string } }
export interface Found { go: Place[]; records: Hit[] }
export interface Recent extends Hit { at: number }
export interface Approval {
  id: number; record_id: number; object: string; name?: string; subject?: string; request: string; requested_by: number | null; 'requested_by.name': string | null; requested_at: string;
  approver_id: number | null; 'approver_id.name'?: string | null; approver_team_id: number | null; 'approver_team_id.name': string | null; flow: string | null; is_yours?: boolean;
  changed?: Record<string, [any, any]>;
  figure_field?: string; figure?: number | null;
}
export interface Notice { id: number; kind: string; record_id: number | null; report_id?: number | null; object?: string; name?: string; subject?: string; due_date?: string; about?: string; actor_id: number | null; 'actor_id.name': string | null; body?: string; created_at: string; read_at: string | null; merge_id?: number; page?: string; says?: any; teller?: string; flow?: FlowNews; ask?: Wish }
/** What became of a flow, for whoever looks after it, and what an Admin is asked for or has allowed. */
export interface FlowNews { id: number; name: string; page: string; did: 'failed' | 'broken' | 'held' | 'stopped' | 'work'; step?: number; why: string; said?: { key: string; args?: Record<string, any> } }
export interface Wish { what: 'flow' | 'places' | 'letters'; address?: string; flow_id?: number; flow?: string; place?: string }


/** The apps linked to this one, as its host says: with none, nothing of them is drawn. */
export const linkedApps = signal<Sibling[]>([]);

export const sentence = (label: string) => label.split(' ').map((w, i) => (i && /^[A-Z][a-z]+$/.test(w) ? w.toLowerCase() : w)).join(' ');
const worded = (all: Obj[], at?: number): Obj[] => all.map(o => ({ ...o, fields: o.fields.map(f => ({ ...f, label: sentence(f.short && f.place?.id === at ? f.short : f.label) })) }));

export function held<T>(answer: T): T {
  const said = (answer as { held?: string } | null)?.held;
  if (said) throw new HttpErrorResponse({ status: 202, error: said, headers: new HttpHeaders() });
  return answer;
}

// A refusal may Ask for what an Admin alone allows: addresses outside, or a flow's call.
export interface Refusal { status: number; lines: { field: string; text: string }[]; ask?: string; fields?: string[] }
export function refusal(e: unknown): Refusal {
  if (!(e instanceof HttpErrorResponse) || typeof e.error !== 'string' || !e.error.trim() || e.status === 0) {
    return { status: e instanceof HttpErrorResponse ? e.status : 0, lines: [{ field: '', text: e instanceof HttpErrorResponse && e.status === 0 ? t('api.unreachable', 'Couldn’t reach {app}. Check your connection, then try again.') : t('api.failed', 'That didn’t work. Try again in a moment.') }] };
  }
  const fields = (e.headers.get('X-Fields') ?? '').split(','), said = e.headers.get('X-Said'), ask = e.headers.get('X-Ask') ?? undefined;
  if (said) {
    const m = JSON.parse(decodeURIComponent(said.replace(/\+/g, ' '))) as { pattern: string; args?: Record<string, unknown> };
    return { status: e.status, ask, fields, lines: [{ field: fields[0] ?? '', text: say(m.pattern, m.args ?? {}) }] };
  }
  return { status: e.status, ask, lines: e.error.trim().split('\n').map((text, i) => ({ field: fields[i] ?? '', text })) };
}

const lately = (all: Recent[], one: Recent) => [one, ...all.filter(r => r.id !== one.id)].slice(0, 12);

@Service()
export class Api {
  private readonly http = inject(HttpClient);
  // Nothing is fetched while "/" is prerendered at build time: there is no server then.
  readonly browser = isPlatformBrowser(inject(PLATFORM_ID));

  readonly catalog = steady(httpResource<Catalog>(() => (this.browser ? '/api/catalog' : undefined)));
  private readonly zoned = effect(() => { if (this.catalog.hasValue()) { const { me, company } = this.catalog.value(); useZone(me.time_zone ?? company.time_zone); useDates(company.dates); } });
  private readonly placed = effect(() => {
    const c = this.catalog.hasValue() && this.catalog.value();
    if (c && c.company.zone_unset && c.me.is_admin && browserZone() !== c.company.time_zone) untracked(() => firstValueFrom(this.http.post('/api/setup/zone', { time_zone: browserZone() })).then(() => this.catalog.reload()));
  });
  readonly lang = lang;
  private readonly spoken = effect(() => {
    const language = this.catalog.hasValue() && this.catalog.value().me.language;
    if (language) untracked(() => useLanguage(language));
  });
  private readonly joined = effect(() => linkedApps.set(this.cat()?.linked ?? []));
  readonly who = httpResource<{ id: string; email: string; name: string }>(() => (this.browser ? '/_llocal/me' : undefined));
  /** The record whose own fields go by their short names, as whoever is in it knows them. */
  readonly at = signal<number | undefined>(undefined);
  private readonly within = computed(() => { const at = this.at(); return this.catalog.hasValue() && this.catalog.value().objects.some(o => o.fields.some(f => f.place?.id === at)) ? at : undefined; });
  readonly cat = computed<Catalog | undefined>(() => {
    if (!this.catalog.hasValue()) return undefined;
    const c = this.catalog.value();
    return { ...c, objects: worded(c.objects, this.within()) };
  });
  readonly users = httpResource<Page>(() => (this.browser ? '/api/records/user?limit=200&fields=name,email' : undefined));
  readonly people = computed(() => new Map((this.users.hasValue() ? this.users.value().records : []).map(u => [u['id'] as number, u['name'] as string])));
  readonly me = computed(() => this.cat()?.me);
  readonly admin = computed(() => (this.catalog.hasValue() ? !!this.catalog.value().me.is_admin : this.catalog.status() === 'error' ? false : undefined));
  private readonly beside = signal<Obj[]>([]);
  adopt(objects: Obj[]) { this.beside.set(worded(objects)); }
  private readonly byName = computed(() => new Map([...this.beside(), ...(this.cat()?.objects ?? [])].map(o => [o.name, o])));
  private readonly stages = computed(() => new Map((this.cat()?.pipelines ?? []).flatMap(p => p.stages.map(s => [s.id, { stage: s, pipeline: p }] as const))));
  // A person's own words and what they opened last are kept by their number. All else a browser keeps, how things look to them and where
  // they were, goes when somebody else comes to it; and so does what once was kept for whoever came.
  private readonly whose = effect(() => {
    const me = this.me()?.id;
    for (const kept of me ? [localStorage, sessionStorage] : []) {
      const was = kept.getItem('whose');
      if (was === `${me}`) continue;
      for (const at of Object.keys(kept)) if (was ? !/\.(recent|draft|unsent)\.\d/.test(at) : /\.(recent$|draft\.[a-z])/.test(at)) kept.removeItem(at);
      kept.setItem('whose', `${me}`);
    }
  });
  private readonly recentAt = computed(() => (this.me() ? `${app.id}.recent.${this.me()!.id}` : ''));
  // What is opened before it is known who they are goes with theirs.
  readonly recent = linkedSignal<string, Recent[]>({ source: this.recentAt,
    computation: (at, was) => (was && !was.source ? was.value : []).reduceRight(lately, at ? JSON.parse(localStorage.getItem(at) ?? '[]') : []) });
  private readonly remembered = effect(() => { if (this.recentAt()) localStorage.setItem(this.recentAt(), JSON.stringify(this.recent())); });
  readonly offline = signal(false);
  readonly unread = signal(0);
  private sentUnread = 0;
  private heardUnread = 0;

  constructor() {
    if (!this.browser) return;
    this.listen();
    effect(() => { if (this.cat()) untracked(() => this.countUnread()); });
    this.onChange(object => (object === 'notification' || object === '*') && this.countUnread());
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
  isPath(p: Pipeline | undefined) { return !!p?.stages.some(s => s.category === 'won'); }
  dashes(id: number): readonly [number, number] | 'won' | 'lost' {
    const at = this.stages().get(id);
    if (!at) return [1, 4];
    if (at.stage.category === 'won' || at.stage.category === 'lost') return at.stage.category;
    const open = at.pipeline.stages.filter(s => (s.is_active || s === at.stage) && s.category !== 'won' && s.category !== 'lost');
    return [open.indexOf(at.stage) + 1, open.length];
  }
  tone(id: number): string { const category = this.stage(id)?.category ?? ''; return app.tones?.[category] ?? category; }
  closed(object: string, r: Rec): boolean {
    if (r['is_closed'] != null) return !!r['is_closed'];
    if (r[app.objects[object]?.over ?? '']) return true;
    const stage = this.object(object)?.fields.find(f => f.type === 'stage')?.name;
    if (stage && r[stage] != null) return !!this.stage(r[stage])?.is_over;
    return this.field(object, 'status')?.values?.find(v => v.value === r['status'])?.meaning === 'closed';
  }
  editable(o: Obj, f: Field, r?: Rec): boolean {
    return f.type !== 'rank' && o.may.change && r?.['_may']?.change !== false && !o.read_only.includes(f.name) && f.type !== 'formula' && f.type !== 'auto_number' && (!f.is_read_only || (f.type === 'rollup' && !!this.field(o.name, 'has_manual_' + f.name) && r?.['has_manual_' + f.name] !== false));
  }
  setLanguage(language: string) { return firstValueFrom(this.http.patch('/api/me/settings', { language })); }
  money(minor: number, exact = false) { const c = this.cat()!.company; return money(minor, c.currency, c.currency_digits, exact); }
  short(minor: number) { const c = this.cat()!.company; return short(minor, c.currency, c.currency_digits); }
  private readonly lengths = () => { const c = this.cat()!.company; return { w: c.workday * c.workdays, d: c.workday, h: 3600, m: 60, s: 1 } as Record<string, number>; };
  /** A length of time as the company has them written, or to the second, to be typed over. */
  spelled(seconds: number, exactly = false) { const all = this.lengths(), units = exactly ? '' : this.cat()!.company.time_shown; return spelled(seconds, units ? Object.fromEntries([...units].map(u => [u, all[u]])) : all); }
  seconds(text: string) { return seconds(/\d\s*$/.test(text) ? text + (this.cat()!.company.time_unit ?? '') : text, this.lengths()); }
  toMinor(units: number) { return Math.round(units * 10 ** this.cat()!.company.currency_digits); }
  fromMinor(minor: number) { return minor / 10 ** this.cat()!.company.currency_digits; }

  params(object: string, q: Query, more: Record<string, string> = {}) {
    const hidden = new Set(this.object(object)?.hidden ?? []), seen = (f: string) => !hidden.has(f.replace(/^-/, '').split('.')[0]);
    const p: Record<string, string> = { ...more };
    if (more['totals'] !== undefined) p['totals'] = more['totals'].split(',').filter(f => f && seen(f)).join(',');
    if (q.scope) p['scope'] = q.scope;
    const filters = q.filters?.filter(f => !f.field || seen(f.field));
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
  get(object: string, id: number, fields: string[] = []) { return firstValueFrom(this.http.get<Rec>(`/api/records/${object}/${id}`, { params: fields.length ? { fields: fields.join(',') } : {} })); }
  create(object: string, values: Rec) { return firstValueFrom(this.http.post<Rec>(`/api/records/${object}`, { values })); }
  change(object: string, id: number, values: Rec, was: Rec) { return firstValueFrom(this.http.patch<Rec>(`/api/records/${object}/${id}`, { values, was })).then(held); }
  remove(object: string, id: number) { return firstValueFrom(this.http.delete(`/api/records/${object}/${id}`)); }

  restore(id: number) { return firstValueFrom(this.http.post(`/api/bin/${id}/restore`, {})); }
  starred() { return firstValueFrom(this.http.get<Found>('/api/starred')); }
  search(q: string) { return firstValueFrom(this.http.get<Found>('/api/search', { params: { q } })); }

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

  seen(object: string, id: number, name: string) {
    this.http.post(`/api/records/${object}/${id}/view`, {}).subscribe();
    this.recent.update(all => lately(all, { object, id, name, at: Date.now() }));
  }
  forget(id: number) { this.recent.update(all => all.filter(r => r.id !== id)); }

  private readonly heard = new Set<(object: string, id?: number) => void>();
  onChange(hear: (object: string, id?: number) => void) {
    this.heard.add(hear);
    return () => this.heard.delete(hear);
  }

  private readonly saying = new Set<(object: string, id: number, say: any) => void>();
  /** What the app's server says to open pages in words of its own. After a cut too long to make up for, onChange hears '*' instead. */
  onSaid(hear: (object: string, id: number, say: any) => void) {
    this.saying.add(hear);
    return () => this.saying.delete(hear);
  }

  stir() { this.heard.forEach(h => h('*')); }

  /** This page's own name, by which the server knows whose stream ends with what it has open. */
  readonly page = Math.random().toString(36).slice(2);
  /** How often its stream has opened, 0 while it never has: what a page says of itself it says again each time. */
  readonly opened = signal(0);

  private listen() {
    let events: EventSource | undefined, last = '', wait = 0, again: ReturnType<typeof setTimeout>, due: ReturnType<typeof setTimeout>;
    const all = () => { this.catalog.reload(); this.stir(); };
    const work = () => this.work().catch(() => { due = setTimeout(work, 60_000); });
    const shut = () => { clearTimeout(again); clearTimeout(due); events?.close(); events = undefined; };
    const open = () => {
      shut();
      const mine = events = new EventSource(`/api/events?page=${this.page}${last && `&since=${last}`}`);
      const hears = (event: string, hear: (e: MessageEvent<string>) => void) => mine.addEventListener(event, e => { last = e.lastEventId || last; hear(e); });
      mine.onopen = () => {
        wait = 0;
        this.offline.set(false);
        if (this.opened() && !last) all();
        this.opened.update(n => n + 1);
      };
      // One that was refused, as while the host starts again, is not tried again by the browser.
      mine.onerror = () => {
        const refused = mine.readyState === EventSource.CLOSED;
        if (!navigator.onLine || refused) this.offline.set(true);
        if (refused) again = setTimeout(open, wait = Math.min(2 * wait + 2000, 60_000));
      };
      hears('message', e => {
        // "bond 5 issue 7" is of the issue 7, told only to those who read what moved on in the linked app.
        const said = e.data.replace(/^bond \d+ /, ''), [object, id] = said.startsWith('card ') ? [said] : said.split(' ');
        if (object === 'catalog') this.catalog.reload();
        else this.heard.forEach(h => h(object, id ? Number(id) : undefined));
      });
      hears('said', e => { const { object, id, say } = JSON.parse(e.data); this.saying.forEach(h => h(object, id, say)); });
      // The host says so where somebody has something new in another app of theirs, or nothing any more.
      hears('rang', () => this.heard.forEach(h => h('rang')));
      hears('missed', all);
      hears('at', () => {});
      hears('due', e => { clearTimeout(due); due = setTimeout(work, Math.min(+e.data, 2 ** 31 - 1)); });
    };
    document.addEventListener('visibilitychange', () => {
      if (!document.hidden) { if (!events || events.readyState === EventSource.CLOSED) open(); }
      else if (!app.awake) shut();
    });
    addEventListener('offline', () => this.offline.set(true));
    // A stream that outlived the cut never opens again to say so.
    addEventListener('online', () => { if (events?.readyState === EventSource.OPEN) this.offline.set(false); else if (events) open(); });
    if (!document.hidden || app.awake) open();
  }
}
