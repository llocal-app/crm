import type { Doc } from '../base/editor/doc';
import { HttpClient } from '@angular/common/http';
import { Service, computed, inject, signal } from '@angular/core';
import { firstValueFrom } from 'rxjs';
import type { There } from '../base/linked/api';
import { Api, Page, Rec, Value, refusal } from '../base/api';
import { FileInfo } from '../base/record/api';
import { hourSpan, list, since, span, when } from '../base/format';
import { t } from '../base/i18n';

/**
 * A promise's time in words that say which promise it is: `Reply in 25m`, `Solve late by 20m`, `Solve: 8h left`. What is left
 * is its counted time, running or stopped, so the figure never jumps when the case waits; only a promise that counts every
 * hour says it as `in`, since only there is the clock on the wall the same.
 */
export function promised(metric: string, state: 'late' | 'stopped' | 'running', time: string, hours = false) {
  return state === 'late' ? t('desk.late_by', '{metric, select, resolution {Solve late by {time}} other {Reply late by {time}}}', { metric, time })
    : state === 'stopped' || hours ? t('desk.stopped_left', '{metric, select, resolution {Solve: {time} left} other {Reply: {time} left}}', { metric, time })
    : t('desk.due_in', '{metric, select, resolution {Solve in {time}} other {Reply in {time}}}', { metric, time });
}
/** A promise's counted time: in hours where it counts open hours only, since a day of them is not a day. */
export const counted = (minutes: number, hours = false) => (hours ? hourSpan(minutes) : span(minutes));

/** How full a promise's ring is: its counted time left against its length, the same wherever a case's clock is drawn. */
export const ringOf = (left: number, whole: number) => Math.max(1, Math.min(100, Math.round((left / whole) * 100)));
/** How soon, in minutes by the clock on the wall, a promise runs out for its case to be at risk: amber, in the queue's Next 4 hours and in At risk. */
export const soon = 4 * 60;
/**
 * Whether a running promise has run out: by the server's counted time, which the bell is told by, or by the clock on the
 * wall since it was read. Either one says so first, so the row never says there is time left on a promise the bell says
 * was missed.
 */
export const ranOut = (counted: number, wall: number) => counted <= 0 || wall <= 0;

/** Why a desk page did not load, said over its Try again button: a refusal's own words, or, where the CRM failed or could not be reached, what to do next, so the button is not said twice. */
export function failed(e: unknown) {
  const r = refusal(e);
  return r.status >= 500 ? t('desk.failed_server', 'Something went wrong in the CRM. If it keeps happening, tell an Admin.') : r.status === 0 ? t('desk.failed_reach', 'Couldn’t reach the CRM. Check your connection.') : r.lines[0].text;
}
/** A case named beside another, dated with its word, the same date wherever it is named: when it was solved, or else when it came in. */
export const dated = (c: Rec) => (c['solved_at'] ? t('case.solved_at', 'Solved {when}', { when: since(c['solved_at']) }) : t('case.opened_at', 'Opened {when}', { when: since(c['created_at']) }));
export interface CaseView { name: string; label: string; count: number }
/** The case after one in a view, the one before it, and its place: "3 of 12". */
export interface Place { id: number; position: number; count: number; here: number; previous_id: number; number?: string }
/** One thing said on a case: the customer's message, our reply (and how it reached them), an internal note, or the line where a split took one of the customer's to another case. */
export interface Said {
  id: number; kind: 'customer' | 'reply' | 'note' | 'moved'; via: string; body: string; subject?: string | null; occurred_at: string; created_by: number | null; 'created_by.name': string | null; through: string | null;
  from: string | null; from_name: string | null; to: string[]; cc: string[]; mail?: 'sent' | 'waiting' | 'failed' | 'bounced' | 'none'; system?: string; files: FileInfo[]; case_id: number;
  doc?: Doc; mentions: { id: number; name: string }[] | null; moved_to?: CaseRef;
}
/** A case by its id and number: the one a split made, and where a message went (its number only to someone who may read it). */
export interface CaseRef { id: number; number: string }
export interface Conversation { items: Said[]; earlier?: number }
export interface Clock { metric: 'first_reply' | 'next_reply' | 'resolution'; target_minutes: number; started_at: string; due_at: string | null; is_stopped: boolean; left_minutes: number; used_minutes: number; met_at: string | null; is_breached: boolean; rule?: string; in_hours?: boolean; hours?: string; time_zone?: string; is_case_hours?: boolean }
/** A case being handed over: whose it was, and the owner and team it goes to. */
export interface Handing { id: number; was: number | null; values: Rec }
export interface Step { do: 'text' | 'set' | 'tag' | 'assign'; text?: string; values?: Rec; tag?: string; user?: number; team?: number }
export interface Macro { id: number; name: string; whose: 'mine' | 'team' | 'everyone'; team_id: number | null; actions: Step[] }
/** What a saved reply would do to a case: its words with the case's own filled in, and what it sets when sent. */
export interface Applied { text: string; values: Rec; tags: string[]; owner_id: number | null; owner_team_id: number | null }
export interface Escalation { project: string; type: string; priority: string; summary: string; description: Doc; fields?: Rec }
/** What a project asks of every issue of a type, beside what an escalation always says. */
export interface Need { name: string; label: string; type: string; help?: string; values?: Value[] }
/** The projects of the linked app the person may make issues in, and what the one chosen asks for. */
export interface Where { project: string; type: string; projects: { key: string; name: string; types: string[] }[]; priorities: string[]; needs: Need[] }
/** An escalation filled in from its case, whose files stay with it. */
export interface Escalating extends Where { summary: string; description: Doc; priority: string; files?: number }
export interface Submission { kind?: 'reply' | 'note' | ''; passes?: boolean; body?: string | Doc; cc?: string[]; file_ids?: number[]; status?: string; values?: Rec; was?: Rec; macro_id?: number }
/** Where a case's customer reads it, and the address a reply is mailed from: absent while replies are only kept on the case and their page. */
export interface Links { request: string; rating?: string; mail?: string; mail_system?: string }
export interface Answer { is_good: boolean; remark: string; answered_at: string }
export interface Version { id: number; number: number; title: string; body: Doc | null; created_at: string; 'created_by.name': string | null; is_published: boolean }
export interface Held { id: number; mailbox: string; cause: 'blocked' | 'automatic' | 'loop' | 'too_many'; from_address: string; from_name: string; subject: string; body: string; received_at: string }
export interface Policy { id: number; name: string; position: number; criteria: string; first_reply_minutes: number | null; next_reply_minutes: number | null; resolution_minutes: number | null; warning_minutes: number; business_hours: boolean; business_hours_id: number | null; is_active: boolean }
export interface Holiday { id: number; name: string; start_date: string; end_date: string; business_hours_ids: number[] }
/** A set of business hours: its week in its own time zone, and what uses it. */
export interface Schedule { id: number; name: string; time_zone: string; week: { weekday: number; from_minute: number; to_minute: number }[]; is_default: boolean; holiday_ids: number[]; team_ids: number[]; rules: { id: number; name: string }[]; open_cases: number }
/** What a practice mailbox is, said the same wherever its mail is shown. */
export const practice = 'A practice mailbox: its mail stays inside this CRM and reaches nobody. Connect a Google or Microsoft mailbox in Connections and replies go out by mail.';

/** A team that holds cases, as the queue's switcher shows it; id 0 is every team. */
export interface CaseTeam { id: number; name: string; open: number; mine: boolean }
export interface Skill { id: number; skill_type_id: number; name: string; is_active: boolean; people?: number[] }
export interface SkillType { id: number; name: string; is_active: boolean; skills: Skill[] }
/** Why a case waits in its team's queue: nobody here holds its skills (lacking says which), everyone who does is full, everyone is away, or nobody there works cases. */
export interface Waits { waits: 'skills' | 'full' | 'away' | 'nobody'; lacking: number[]; team_id?: number; since_at?: string }
export interface CaseSkill { skill: number; rule_id?: number; drop_at?: string }
export interface Routed { skills: CaseSkill[]; waits: Waits | null }

/** What a case waits for in its team's queue, in words: `Waits for Spanish`, `Everyone is full`. */
export function waited(w: Waits, names: Map<number, string>) {
  switch (w.waits) {
    case 'skills': return t('desk.waits_for', 'Waits for {skills}', { skills: list(w.lacking.map(id => names.get(id) ?? '').filter(Boolean)) });
    case 'full': return t('desk.waits_full', 'Everyone is full');
    case 'away': return t('desk.waits_away', 'Everyone is away');
    default: return t('desk.waits_nobody', 'Nobody there works cases');
  }
}

export interface Mailbox { id: number; address: string; team_id: number | null; 'team_id.name': string | null; give_out: 'turn' | 'fewest' | null; system: string; state: string; is_active: boolean; error: string; synced_at: string | null }

/** Where support mail stands, by its real mailboxes, since a practice one mails nobody: joined, to be connected again, switched off, or none yet. */
export function mailStands(boxes: Mailbox[]): { link: 'ok' | 'you' | 'off'; head: string; about: string } {
  const real = boxes.filter(m => m.system !== 'standin'), on = real.filter(m => m.is_active), n = on.filter(m => m.state === 'connected').length;
  if (n) return { link: 'ok', head: t('setup.mail_on', '{n, plural, one {A mailbox is connected} other {# mailboxes are connected}}', { n }), about: t('setup.mail_on_about', 'Mail that comes in becomes a case, and replies go out by mail.') };
  if (on.length) return { link: 'you', head: t('setup.mail_again', 'A mailbox must be connected again'), about: t('setup.mail_again_about', 'Its sign-in ended. Until it is connected again, nothing is sent or fetched by mail.') };
  if (real.some(m => m.state === 'connected')) return { link: 'off', head: t('setup.mail_paused', 'The mailbox is switched off'), about: t('setup.mail_paused_about', 'Until it is on, nothing is sent or fetched by mail.') };
  return { link: 'off', head: t('setup.mail_none', 'No mailbox is connected yet'), about: t('setup.mail_none_about', 'Until one is, nothing is sent or fetched by mail.') };
}

/** What the queue lists of a case: its fields, and the last thing its customer and we said to each other (said, said_by, said_at). */
export const caseFields = ['number', 'subject', 'priority', 'stage_id', 'contact_id', 'account_id', 'owner_id', 'owner_team_id', 'sla_due_at', 'updated_at', 'created_at', 'solved_at', 'customer_replied_at', 'agent_replied_at', 'satisfaction', 'supplied_name', 'said'];

/** A promise as its mark draws it: how full the ring is, and the words beside it. */
export interface Drawn { state: 'running' | 'stopped' | 'met' | 'late'; p: number; soon: boolean; words: string; about: string }
const verbs = { first_reply: 'Reply', next_reply: 'Reply', resolution: 'Solve' } as const;
/**
 * One clock, by the rule of a number and a mark: `Reply in 25m`, `Solve: 3h 20m of open hours left`, the same with `· paused`
 * while it is stopped, `Replied in 14m`, `Reply late by 20m`. What is left and how late are both the time the promise counts,
 * running or stopped, so the figure never jumps as the case waits or is opened again; when it runs out by the wall is its
 * `about`, and the response time's panel says it.
 */
export function drawn(c: Clock, now = Date.now()): Drawn {
  const verb = verbs[c.metric], promised = `${c.metric === 'resolution' ? 'Solved' : c.metric === 'first_reply' ? 'First reply' : 'Next reply'} promised within ${span(c.target_minutes)}`;
  if (c.met_at) return { state: 'met', p: 0, soon: false, words: `${verb === 'Reply' ? 'Replied' : 'Solved'} ${c.used_minutes < 1 ? 'at once' : 'in ' + span(c.used_minutes)}`, about: c.is_breached ? `${promised}: ${span(c.used_minutes - c.target_minutes)} over` : promised };
  const rest = counted(c.left_minutes, c.in_hours);
  if (c.is_stopped || !c.due_at) return { state: 'stopped', p: 0, soon: false, words: c.in_hours ? t('case.left_paused_hours', '{metric, select, resolution {Solve} other {Reply}}: {span} of open hours left · paused', { metric: c.metric, span: rest }) : t('case.left_paused', '{metric, select, resolution {Solve} other {Reply}}: {span} left · paused', { metric: c.metric, span: rest }), about: `${promised}. Stopped while the customer is asked something` };
  const left = (Date.parse(c.due_at) - now) / 60_000, due = `${promised}, by ${when(c.due_at)}`;
  if (ranOut(c.left_minutes, left)) return { state: 'late', p: 0, soon: false, words: `${verb} late by ${counted(Math.max(1, -c.left_minutes), c.in_hours)}`, about: due };
  return { state: 'running', p: ringOf(c.left_minutes, c.target_minutes), soon: left <= soon, words: c.in_hours ? t('case.left_hours', '{metric, select, resolution {Solve} other {Reply}}: {span} of open hours left', { metric: c.metric, span: rest }) : `${verb} in ${span(left)}`, about: due };
}
/** The clocks to act on, soonest first: a reply's, then the solution's. */
export const pressing = (clocks: Clock[]) => clocks.filter(c => !c.met_at).sort((a, b) => a.left_minutes - b.left_minutes);

/**
 * The support desk's server: what a case, a saved reply, an article and a mailbox do that no
 * other record does. The case itself is read and changed through Api like any record.
 */
@Service()
export class Support {
  private readonly http = inject(HttpClient);
  private readonly api = inject(Api);
  /** Cases handed over that a toast still holds back: the queue reads them as handed already. */
  readonly handing = signal<Handing[]>([]);
  /** The team whose cases the queue shows, as the person last chose it: 0 for every team. Next case follows it. */
  private readonly chosen = signal<number | undefined>(undefined);
  readonly team = computed(() => this.chosen() ?? this.api.me()?.queue_team_id ?? 0);
  /** The kinds of skill and their skills, read once: what a case's chips name. */
  private known?: Promise<SkillType[]>;
  private byTeam(): Record<string, number> { return this.team() ? { team: this.team() } : {}; }

  /** The queue shows one team's cases, or every team's, and remembers it for the person. */
  async choose(team: number) {
    this.chosen.set(team);
    await firstValueFrom(this.http.patch('/api/me/settings', { queue_team_id: team || null }));
  }
  teams() { return firstValueFrom(this.http.get<CaseTeam[]>('/api/cases/teams')); }
  skills(again = false) { return (!again && this.known) || (this.known = firstValueFrom(this.http.get<SkillType[]>('/api/routing/skills'))); }
  routing(id: number) { return firstValueFrom(this.http.get<Routed>(`/api/cases/${id}/routing`)); }
  setSkills(id: number, skills: number[]) { return firstValueFrom(this.http.put<Routed>(`/api/cases/${id}/skills`, { skills })); }

  views() { return firstValueFrom(this.http.get<CaseView[]>('/api/cases/views', { params: this.byTeam() })); }
  queue(view: string, after = '', limit = 50) { return firstValueFrom(this.http.get<Page>('/api/cases', { params: { view, fields: [...caseFields, ...(this.api.field('case', 'fix') ? ['fix'] : [])].join(','), limit, ...this.byTeam(), ...(after ? { after } : {}) } })); }
  place(view: string, after: number, seen: number[] = []) { return firstValueFrom(this.http.get<Place>('/api/cases/next', { params: { view, after, ...this.byTeam(), ...(seen.length ? { seen: seen.join(',') } : {}) } })); }
  conversation(id: number, before = 0) { return firstValueFrom(this.http.get<Conversation>(`/api/cases/${id}/conversation`, { params: before ? { before } : {} })); }
  clocks(id: number) { return firstValueFrom(this.http.get<Clock[]>(`/api/cases/${id}/clocks`)); }
  /** The promises the case would run at another priority, written nowhere: what the change would do, said before it is made. */
  clocksAt(id: number, priority: string) { return firstValueFrom(this.http.get<Clock[]>(`/api/cases/${id}/clocks`, { params: { priority } })); }
  ratings(id: number) { return firstValueFrom(this.http.get<Answer[]>(`/api/cases/${id}/ratings`)); }
  links(id: number) { return firstValueFrom(this.http.get<Links>(`/api/cases/${id}/customer-links`)); }
  /** The reply box's one act. The case comes back as it is now, or null when the act gave it to someone and it is no longer the person's to read. */
  submit(id: number, s: Submission) { return firstValueFrom(this.http.post<{ submitted: { item_id?: number; mail?: string }; case: Rec | null }>(`/api/cases/${id}/submit`, s)); }
  resend(id: number, item: number) { return firstValueFrom(this.http.post(`/api/cases/${id}/replies/${item}/resend`, {})); }
  merge(id: number, into: number) { return firstValueFrom(this.http.post<Rec>(`/api/cases/${id}/merge`, { into })); }
  split(id: number, item_ids: number[], values: Rec) { return firstValueFrom(this.http.post<CaseRef>(`/api/cases/${id}/split`, { item_ids, values })); }
  whereTo(project: string, type: string) { return firstValueFrom(this.http.get<Where>('/api/escalation', { params: { project, type } })); }
  issuesLike(id: number) { return firstValueFrom(this.http.get<There[]>(`/api/cases/${id}/issues`)); }
  linkIssue(id: number, key: string, words: Doc) { return firstValueFrom(this.http.post<There>(`/api/cases/${id}/issues`, { key, words })); }
  escalating(id: number) { return firstValueFrom(this.http.get<Escalating>(`/api/cases/${id}/escalate`)); }
  escalate(id: number, e: Escalation) { return firstValueFrom(this.http.post<There>(`/api/cases/${id}/escalate`, e)); }
  unsplit(id: number) { return firstValueFrom(this.http.post<Rec>(`/api/cases/${id}/split/undo`, {})); }

  macros() { return firstValueFrom(this.http.get<Macro[]>('/api/macros')); }
  applied(id: number, macro: number) { return firstValueFrom(this.http.get<Applied>(`/api/cases/${id}/macros/${macro}`)); }
  saveMacro(m: Partial<Macro>) { return firstValueFrom(m.id ? this.http.patch<{ id: number }>(`/api/macros/${m.id}`, m) : this.http.post<{ id: number }>('/api/macros', m)); }
  removeMacro(id: number) { return firstValueFrom(this.http.delete(`/api/macros/${id}`)); }

  articles(q: string, limit = 6) { return firstValueFrom(this.http.get<Page>('/api/articles/search', { params: { q, limit } })); }
  insert(id: number) { return firstValueFrom(this.http.get<{ title: string; text: string; url?: string }>(`/api/articles/${id}/insert`)); }
  versions(id: number) { return firstValueFrom(this.http.get<Version[]>(`/api/articles/${id}/versions`)); }
  publish(id: number) { return firstValueFrom(this.http.post<Rec>(`/api/articles/${id}/publish`, {})); }
  unpublish(id: number) { return firstValueFrom(this.http.post<Rec>(`/api/articles/${id}/unpublish`, {})); }

  held() { return firstValueFrom(this.http.get<Held[]>('/api/suspended')); }
  release(id: number) { return firstValueFrom(this.http.post(`/api/suspended/${id}/release`, {})); }
  discard(id: number, block = false) { return firstValueFrom(this.http.delete(`/api/suspended/${id}`, { params: block ? { block: 'true' } : {} })); }

  promises() { return firstValueFrom(this.http.get<Policy[]>('/api/setup/sla')); }
  savePromise(p: Partial<Policy>) { return firstValueFrom(p.id ? this.http.patch<{ id: number }>(`/api/setup/sla/${p.id}`, p) : this.http.post<{ id: number }>('/api/setup/sla', p)); }
  removePromise(id: number) { return firstValueFrom(this.http.delete(`/api/setup/sla/${id}`)); }
  holidays() { return firstValueFrom(this.http.get<Holiday[]>('/api/setup/holidays')); }
  saveHoliday(h: Partial<Holiday>) { return firstValueFrom(h.id ? this.http.patch<{ id: number }>(`/api/setup/holidays/${h.id}`, h) : this.http.post<{ id: number }>('/api/setup/holidays', h)); }
  removeHoliday(id: number) { return firstValueFrom(this.http.delete(`/api/setup/holidays/${id}`)); }
  hours() { return firstValueFrom(this.http.get<Schedule[]>('/api/setup/hours')); }
  saveHours(s: Partial<Schedule>) { return firstValueFrom(s.id ? this.http.patch<{ id: number }>(`/api/setup/hours/${s.id}`, s) : this.http.post<{ id: number }>('/api/setup/hours', s)); }
  removeHours(id: number) { return firstValueFrom(this.http.delete(`/api/setup/hours/${id}`)); }
  makeDefault(id: number) { return firstValueFrom(this.http.post(`/api/setup/hours/${id}/default`, {})); }
  teamHours(team: number, hours: number | null) { return firstValueFrom(this.http.put(`/api/setup/teams/${team}/hours`, { business_hours_id: hours })); }
  /** A case's hours chosen by hand, or with none its team's again: its promises come back worked out in them. */
  caseHours(id: number, hours: number | null) { return firstValueFrom(this.http.put<Clock[]>(`/api/cases/${id}/hours`, { business_hours_id: hours })); }
  mailboxes() { return firstValueFrom(this.http.get<Mailbox[]>('/api/setup/mailboxes')); }
  saveMailbox(m: { id?: number; address?: string; team_id?: number | null; is_active?: boolean; give_out?: '' | 'turn' | 'fewest' }) { return firstValueFrom(m.id ? this.http.patch<{ id: number }>(`/api/setup/mailboxes/${m.id}`, m) : this.http.post<{ id: number }>('/api/setup/mailboxes', m)); }

  /** The run through a view: the cases already worked on since the queue was last open, which Next passes over. */
  seen(view: string): number[] { const run = JSON.parse(sessionStorage.getItem('crm.run') ?? '{}'); return run.view === view ? run.seen : []; }
  worked(view: string, id: number) { sessionStorage.setItem('crm.run', JSON.stringify({ view, seen: [...new Set([...this.seen(view), id])] })); }
  fresh() { sessionStorage.removeItem('crm.run'); }
}
