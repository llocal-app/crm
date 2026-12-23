import { t } from './base/i18n';
import { HttpClient } from '@angular/common/http';
import { Service, inject, signal } from '@angular/core';
import { firstValueFrom } from 'rxjs';
import { Api } from './base/api';
import { FileInfo } from './base/record/api';
import { num } from './base/format';

/** A message as the composer sends it, and as the server fills it in. */
export interface Draft { record_id: number; person_id?: number; from?: string; to?: string[]; cc?: string[]; bcc?: string[]; subject?: string; body?: string; template_id?: number; file_ids?: number[]; reply_to?: number; send_at?: string; /** With no answer in so many days, a task to follow up. */ remind_days?: number; key?: string; quote_id?: number }
/** An address a mailbox writes as, with the name that goes beside it. */
export type { SendsAs } from './base/mail/api';
import type { SendsAs } from './base/mail/api';
export interface Drafted { from: string; system: string; /** Every address it could go from, the one it does first. */ writers: (SendsAs & { system: string })[]; to: string[]; cc: string[]; bcc: string[]; subject: string; body: string; unfilled: string[]; opted_out: string[] }
export interface Sent { id: number; send_at: string; says: string }
/** A message taken back before it went, as it was written, and the object of the record it was written on. */
export interface TakenBack extends Draft { object: string }
/** Where a quote's link goes in the words of the mail that sends it: made as the mail goes. */
export const quoteLink = '{{Quote.Link}}';
export interface Template { id: number; name: string; folder: string; object: string; subject: string; body: string; is_mine: boolean; updated_at: string }

/** Who a mail is from or to, as a thread names them. */
export interface Who { address: string; name: string; user_id?: number; contact_id?: number; seconds?: number; endpoint_id?: number; guess?: { id: number; name: string }; free?: boolean }
/** What a thread shows of one mail beside its words. */
export interface Mail {
  from?: Who; to: Who[]; cc: Who[]; bcc: Who[]; delivery: '' | 'waiting' | 'sent' | 'failed' | 'bounced'; send_at?: string; error: string;
  has_attachments: boolean; files: { id: number; name: string; size: number }[]; is_private: boolean; is_mine: boolean; system: string;
  /** The files a mail arrived with, by name: they stay at the provider, where its original opens them. */
  attached?: { name: string; size: number }[];
  /** Its mailbox has no web page: its files open through the CRM. */
  reads?: boolean;
  /** Your own, that could not be sent: it may be sent again. */
  again?: boolean;
  /** With no answer by then, a task comes to you. */
  remind_at?: string;
  /** A form's mail, which is its visitor's: the address that sent it. */
  through?: string;
}
export interface Offer { id: number; address: string; name: string; account_id: number; seen_at: string }

/** Activity capture's rules, the company's, in Setup: its own domains, what is never captured, the role addresses that are not sales. */
export interface CaptureRules { domains: string[]; never: string[]; roles: string[]; offered_roles: string[]; accounts_off: number }
/** A person's own capture rules: their other addresses, what they never capture, and the company's never list beside it. */
export interface MyCapture { addresses: string[]; never: string[]; company_never: string[] }
/** One thing captured that is on no record: a stranger's mail held a while, mail or a meeting kept to file, or an event with them. */
export interface Unfiled { kind: 'thread' | 'event'; id: number; item_id?: number; subject: string; address: string; name: string; said: string; at: string; count: number; held_until: string | null; meeting: boolean; free: boolean; chat?: boolean }
/** A finished Zoom meeting whose guests are known only by name: its host keeps it or forgets it. */
export interface ZoomAsk { id: number; topic: string; start_at: string; minutes: number; guests: string[]; asked_until: string }
export interface Outside { items: Unfiled[]; asks: ZoomAsk[] }
/** The record a thing was filed to or the lead made, if it went on one. */
export interface Decided { record_id?: number; object?: string }
/** Not sales, and never capture its sender again, or its sender's domain. */
export type Never = '' | 'address' | 'domain';

export interface App {
  kind: 'google' | 'microsoft' | 'slack' | 'zoom'; state: string; client_id: string; tenant?: string; has_secret: boolean; certificate?: string; tested_at: string | null; tested_as: string | null; app_name: string; return_address: string; scopes: string[]; notes: string[];
  manifest?: string; request_address?: string; cold_start?: { may_miss: boolean; awake: string };
  /** Slack: the permissions an app made from an older manifest still lacks, and the events the manifest subscribes. */
  lacks?: string[]; events?: string[];
}
export interface Channel { id: number; name: string; host: string; created_at: string; used_by: number }
export interface Teams { channels: Channel[]; notes: string[]; commands: boolean }
export interface Box { id: number; address: string; kind: string; team_id: number | null; is_active: boolean; synced_at: string | null; filled_back_to_at: string | null; fill_back_to_at: string | null; error: string; daily_limit: number | null; sequence_sent_today: number; kept_threads: number;
  sends_as: SendsAs[]; /** The addresses whose mail with people the CRM doesn't know is kept; null: all of it is. */ strangers: string[] | null; /** Anyone can have an address at its domain. */ free: boolean }
export interface Failure { id: number; mailbox_id: number | null; stream: string; slice_from: string; slice_to: string; error: string; tries: number; failed_at: string; retry_at: string | null }
export interface Conn { id: number; system: string; account: string; user_id: number | null; 'user_id.name': string | null; granted: string[]; state: 'connected' | 'failing' | 'reconnect' | 'disconnected'; error: string; connected_at: string; expires_at: string | null; disconnected_at: string | null; mailboxes: Box[]; failures: Failure[] }
export interface MailSettings { notice_mailbox_id: number | null; mail_days: number; personal_mail: string | null; sequence_daily_limit: number }
/** A system the company may be joined to, as anyone reads it. */
export interface Joined { kind: 'google' | 'microsoft' | 'slack' | 'teams' | 'zoom'; state: 'working' | 'failing' | 'off' }
/** The booking page behind an event, for its host: null when nobody booked it. */
export interface HostBooking { page: string; slug: string; may: boolean; mailed: boolean; url?: string }
export interface Connections { sealing: boolean; passwords: boolean; shared: boolean; systems: string[]; sequence_daily_limit: number; sequence_sends: { send_days: string; from_minute: number; to_minute: number }; mail_asked_at: string | null; chat_asked_at: string | null; joined: Joined[]; admins: string[]; apps?: App[]; teams?: Teams; settings?: MailSettings; connections: Conn[]; contact_offers: number }

export interface Step { id?: number; kind: 'mail' | 'task'; wait_days: number; email_template_id: number | null; is_reply: boolean; task_subject: string | null; task_type?: string | null; sent?: number; practice?: number; waiting?: number; replied?: number; booked?: number }
export interface Sequence { id: number; name: string; user_id: number | null; send_days: string; from_minute: number; to_minute: number; is_active: boolean; steps: Step[]; active_enrolments: number; stopped: Record<string, number>; among?: { id: number; steps_done: number }[] }
export interface Enrolee { id: number; person_id: number; object: string; name: string; state: 'active' | 'finished' | 'stopped'; stop_reason: string | null; steps_done: number; next_at: string | null; enrolled_at: string; user_id: number; meeting?: Booked; held: boolean }
/** The meeting a booking stopped a sequence with, as it stands now. */
export interface Booked { start_at: string; cancelled: boolean }
export interface Enrolment { id: number; sequence: string; state: string; stop_reason: string | null; next_at: string | null; user_id: number; sequence_id: number; steps_done: number; steps: number; meeting?: Booked; held: boolean }
export interface Enrolled { enrolled: number; skipped: { id: number; why: string }[] }

export interface Question { label: string; required: boolean }
export interface Hours { weekday: number; from_minute: number; to_minute: number }
export interface BookingPage { id: number; slug: string; name: string; user_id: number | null; team_id: number | null; minutes: number[]; business_hours_id: number | null; week: Hours[]; gap_minutes: number; notice_minutes: number; days_ahead: number; questions: Question[]; about: string; place: string; meeting: string; is_active: boolean; url: string; links?: MeetingLink[] }
/** Whether a page's bookings get a link of a kind: off says why, and whether the company's app (in Setup) or a host's own calendar puts it right. */
export interface MeetingLink { kind: string; state: 'ready' | 'practice' | 'off'; why?: string; fix?: 'app' | 'mailbox'; /** Minutes Zoom lets a meeting run for whom the page books: 40 on Basic. */ longest?: number }
/** What the company's Zoom does for the person: host their meetings (as the user an Admin linked them to), for how many minutes on their plan; to an Admin it can't host for, the account's only user. */
export interface ZoomHosting { host: boolean; as?: string; longest?: number; why?: string; only?: string }
/** The Zoom account's users, and each person here with the user who hosts their meetings: none when host is empty. */
export interface ZoomUser { email: string; name: string; basic: boolean }
export interface ZoomPeople { users: ZoomUser[]; people: { id: number; name: string; email: string; host: string; linked: boolean }[] }

/** What each system is called on a screen. */
export const systemName = (kind: string) => ({ google: 'Google', microsoft: 'Microsoft 365', imap: t('connections.by_password', 'By password'), standin: 'Practice mailbox', slack: 'Slack', teams: 'Microsoft Teams', zoom: 'Zoom' } as Record<string, string>)[kind] ?? kind;
/** A file's size as people say it. */
export const size = (bytes: number) => (bytes >= 1_048_576 ? `${num(Math.round(bytes / 104_857.6) / 10)} MB` : `${num(Math.max(1, Math.round(bytes / 1024)))} KB`);
/** The most a message carries: ten files, and what most mailboxes take. */
export const filesMost = 10, bytesMost = 25 * 1_048_576;
/** Where the browser comes back to after a mailbox is connected: kept for the one trip to Google or Microsoft. */
export const backKey = 'crm.connect.back';

/** Mail and calendar's part of the server (mail.go), for the screens that are not the first one loaded. */
@Service()
export class MailApi {
  private readonly http = inject(HttpClient);
  private readonly api = inject(Api);

  connections() { return firstValueFrom(this.http.get<Connections>('/api/connections')); }
  saveApp(kind: string, body: object) { return firstValueFrom(this.http.put<Connections>(`/api/setup/connections/${kind}`, body)); }
  /** Slack or Zoom: asks who the app is there, with the secrets pasted. */
  testApp(kind: string) { return firstValueFrom(this.http.post<Connections>(`/api/setup/connections/${kind}/test`, {})); }
  addTeams(name: string, url: string) { return firstValueFrom(this.http.post<{ id: number }>('/api/setup/teams', { name, url })); }
  testTeams(id: number) { return firstValueFrom(this.http.post(`/api/setup/teams/${id}/test`, {})); }
  removeTeams(id: number) { return firstValueFrom(this.http.delete(`/api/setup/teams/${id}`)); }
  saveSettings(s: MailSettings) { return firstValueFrom(this.http.put('/api/setup/mail', s)); }
  /** The address at Google or Microsoft to send the browser to. */
  start(kind: string, mailbox: 'personal' | 'support' | 'test', team?: number) { return firstValueFrom(this.http.post<{ url: string }>(`/api/connections/${kind}/start`, { mailbox, team_id: team ?? null })); }
  /** Leaves for Google or Microsoft to connect the person's own mailbox, and comes back to this page. */
  async connect(kind: string) {
    const to = await this.start(kind, 'personal');
    sessionStorage.setItem(backKey, location.pathname + location.search);
    location.assign(to.url);
  }
  /** Tells every Admin, once a day at most, that the person asks for mail to be set up. */
  askForMail(about: '' | 'chat' = '') { return firstValueFrom(this.http.post<{ asked_at: string }>('/api/connections/ask', { about })); }
  /** A booked meeting, from its event: the page it was booked on, and moving or cancelling it, which mails the booker. */
  eventBooking(id: number) { return firstValueFrom(this.http.get<HostBooking | null>(`/api/events/${id}/booking`)); }
  moveBooking(id: number, start: string) { return firstValueFrom(this.http.post(`/api/events/${id}/booking/move`, { start })); }
  cancelBooking(id: number) { return firstValueFrom(this.http.post(`/api/events/${id}/booking/cancel`, {})); }
  practice() { return firstValueFrom(this.http.post<{ id: number }>('/api/connections/practice', {})); }
  disconnect(id: number) { return firstValueFrom(this.http.delete(`/api/connections/${id}`)); }
  retry(failure: number) { return firstValueFrom(this.http.post(`/api/connections/failures/${failure}/retry`, {})); }
  /** Due work is the page's to ask for: mail just written goes now rather than at the next minute. */
  work() { this.http.post('/api/work', {}).subscribe({ error: () => undefined }); }

  /** The person's own signature, which goes under what they write. */
  async signature() { return (await firstValueFrom(this.http.get<{ signature: string }>('/api/me/settings'))).signature; }
  setSignature(signature: string) { return firstValueFrom(this.http.patch('/api/me/settings', { signature })); }

  offers() { return firstValueFrom(this.http.get<Offer[]>('/api/mail/offers')); }
  answerOffer(id: number, take: boolean) { return firstValueFrom(this.http.post<{ contact_id: number }>(`/api/mail/offers/${id}`, { take })); }
  draft(d: Draft) { return firstValueFrom(this.http.post<Drafted>('/api/mail/draft', d)); }
  send(d: Draft) { return firstValueFrom(this.http.post<Sent>('/api/mail/send', d)); }
  /** A quote's PDF, kept among its opportunity's files: the one already there when the quote has not changed. */
  quotePdf(id: number) { return firstValueFrom(this.http.post<FileInfo>(`/api/quotes/${id}/pdf`, {})); }
  takeBack(item: number) { return firstValueFrom(this.http.delete<TakenBack>(`/api/mail/${item}`)); }
  /** A message taken back, waiting where its composer reads it as it was written, with no time; the page it was written on opens it again. */
  readonly retaken = signal<{ record: number; object: string; reply: number; open: boolean } | undefined>(undefined);
  giveBack(d: TakenBack, names: [string, string][], record = d.record_id, at?: string) {
    localStorage.setItem(this.kept(record, d.reply_to), JSON.stringify({ from: d.from, remind: d.remind_days, to: d.to, cc: d.cc, bcc: d.bcc, subject: d.subject, body: d.body, files: d.file_ids, names, at }));
    this.retaken.set({ record, object: d.object, reply: d.reply_to || 0, open: true });
  }
  /** Put back to go at its time after all: its composer closes, and what was kept for it there goes. */
  async sendAgain(d: TakenBack, at: string, record = d.record_id) {
    this.retaken.set({ record, object: d.object, reply: d.reply_to || 0, open: false });
    localStorage.removeItem(this.kept(record, d.reply_to));
    await this.send({ ...d, send_at: at, key: crypto.randomUUID() });
  }
  /** The page to come back to once a mailbox is connected. */
  comeBack() { sessionStorage.setItem(backKey, location.pathname + location.search); }
  /** Where a letter the person has begun is kept. */
  kept(record: number, reply?: number | null) { return `crm.draft.${this.api.me()?.id}.mail.${record}.${reply || 0}`; }
  private readonly drafts = signal(0);
  /** A letter's draft was kept or let go. */
  drafted() { this.drafts.update(n => n + 1); }
  /** Whether a letter begun on a record, or on a message of its, is kept here unfinished. */
  unfinished(record: number, reply = 0) {
    this.drafts();
    return typeof localStorage !== 'undefined' && !!JSON.parse(localStorage.getItem(this.kept(record, reply)) ?? '{}').body?.trim();
  }
  sendOnceMore(item: number) { return firstValueFrom(this.http.post(`/api/mail/${item}/again`, null)); }
  forgetReminder(item: number) { return firstValueFrom(this.http.delete(`/api/mail/${item}/reminder`)); }
  private(item: number, on: boolean) { return firstValueFrom(this.http.post(`/api/mail/${item}/private`, { private: on })); }
  /** An address's mail is kept out of the CRM from now on. */
  ignore(address: string) { return firstValueFrom(this.http.post('/api/mail/ignore', { address, stop: true })); }
  saveToRecord(item: number, record: number) { return firstValueFrom(this.http.post<FileInfo>(`/api/mail/${item}/save`, { record_id: record })); }
  /** A thread or a meeting that came by itself, deleted for good as not sales; never, its sender or their domain too. */
  notSales(item: number, never: Never) { return firstValueFrom(this.http.post<Decided>(`/api/mail/${item}/not-sales`, { never })); }
  /** A Zoom guest known by name, guessed to be a contact: yes puts the meeting on them. */
  confirmGuest(item: number, endpoint: number, yes: boolean) { return firstValueFrom(this.http.post<Decided>(`/api/meetings/${item}/guests/${endpoint}`, { yes })); }

  captureRules() { return firstValueFrom(this.http.get<CaptureRules>('/api/setup/capture')); }
  saveCaptureRules(r: Pick<CaptureRules, 'domains' | 'never' | 'roles'>) { return firstValueFrom(this.http.put<CaptureRules>('/api/setup/capture', r)); }
  /** Starts taking out, for good, what the rules now leave out. */
  leaveOut() { return firstValueFrom(this.http.post<Decided>('/api/setup/capture/sweep', {})); }
  myCapture() { return firstValueFrom(this.http.get<MyCapture>('/api/capture/mine')); }
  saveMyCapture(r: Pick<MyCapture, 'addresses' | 'never'>) { return firstValueFrom(this.http.put<MyCapture>('/api/capture/mine', r)); }
  /** Of mail with people the CRM doesn't know, what is to or from these alone is kept in a mailbox of the person's own; null: all of it. */
  keepStrangers(mailbox: number, only: string[] | null) { return firstValueFrom(this.http.put(`/api/capture/mailboxes/${mailbox}`, { only })); }
  /** The person's From outside list. */
  unfiled() { return firstValueFrom(this.http.get<Outside>('/api/unfiled')); }
  decide(u: Pick<Unfiled, 'kind' | 'id'>, act: 'file' | 'lead' | 'not_sales', more: { record_id?: number; never?: Never } = {}) { return firstValueFrom(this.http.post<Decided>(`/api/unfiled/${u.kind}/${u.id}`, { act, ...more })); }
  answerZoom(id: number, keep: boolean) { return firstValueFrom(this.http.post<Decided>(`/api/unfiled/zoom/${id}`, { keep })); }

  templates() { return firstValueFrom(this.http.get<Template[]>('/api/templates')); }
  saveTemplate(t: Partial<Template>) { return firstValueFrom(t.id ? this.http.patch<{ id: number }>(`/api/templates/${t.id}`, t) : this.http.post<{ id: number }>('/api/templates', t)); }
  removeTemplate(id: number) { return firstValueFrom(this.http.delete(`/api/templates/${id}`)); }

  /** Every sequence; with people named, which of them each has in it now. */
  sequences(people: number[] = []) { return firstValueFrom(this.http.get<Sequence[]>('/api/sequences' + (people.length ? `?people=${people.join(',')}` : ''))); }
  saveSequence(s: Partial<Sequence>) { return firstValueFrom(s.id ? this.http.patch<{ id: number }>(`/api/sequences/${s.id}`, s) : this.http.post<{ id: number }>('/api/sequences', s)); }
  enrol(sequence: number, people: number[]) { return firstValueFrom(this.http.post<Enrolled>(`/api/sequences/${sequence}/enrol`, { people })); }
  people(sequence: number) { return firstValueFrom(this.http.get<{ people: Enrolee[]; hidden: number }>(`/api/sequences/${sequence}/people`)); }
  stop(enrolment: number) { return firstValueFrom(this.http.delete(`/api/enrolments/${enrolment}`)); }
  enrolments(object: string, id: number) { return firstValueFrom(this.http.get<Enrolment[]>(`/api/records/${object}/${id}/enrolments`)); }

  /** When the person, and the colleagues named, are free for a meeting of a length. */
  free(minutes: number, days = 7, colleagues: number[] = []) { return firstValueFrom(this.http.get<string[]>('/api/calendar/free', { params: { minutes, days, ...(colleagues.length ? { with: colleagues.join(',') } : {}) } })); }
  invite(event: number, users: number[], people: number[]) { return firstValueFrom(this.http.put(`/api/events/${event}/attendees`, { users, people })); }
  /** Whether the company's Zoom hosts the person's meetings; refused while Zoom isn't connected. */
  zoomHost() { return firstValueFrom(this.http.get<ZoomHosting>('/api/zoom/me')); }
  /** For an Admin: who Zoom hosts for, and a person's meetings hosted by one of the account's users (empty: their own address again). */
  zoomHosts() { return firstValueFrom(this.http.get<ZoomPeople>('/api/setup/zoom/hosts')); }
  linkZoom(user: number, email: string) { return firstValueFrom(this.http.put<ZoomPeople>(`/api/setup/zoom/hosts/${user}`, { zoom_email: email })); }
  /** A Zoom meeting for an event, hosted by its owner, its link put on the event. */
  zoom(event: number) { return firstValueFrom(this.http.post<{ meeting_url: string }>(`/api/events/${event}/zoom`, null)); }
  pages() { return firstValueFrom(this.http.get<BookingPage[]>('/api/booking-pages')); }
  savePage(p: Partial<BookingPage>) { return firstValueFrom(p.id ? this.http.patch<{ id: number }>(`/api/booking-pages/${p.id}`, p) : this.http.post<{ id: number }>('/api/booking-pages', p)); }
  removePage(id: number) { return firstValueFrom(this.http.delete(`/api/booking-pages/${id}`)); }

  /** A merge field as people read it: {{Lead.FirstName}} is the lead's "First name". */
  fieldLabel(token: string): string {
    const [head, ...rest] = token.replace(/^\{\{|\}\}$/g, '').split('.'), name = (rest.length ? rest.join('.') : head).toLowerCase().replace(/_/g, '');
    const o = rest.length ? this.api.cat()?.objects.find(x => x.name === head.toLowerCase() || x.label.replace(/ /g, '').toLowerCase() === head.toLowerCase()) : undefined;
    const f = (o ? [o] : (this.api.cat()?.objects ?? [])).flatMap(x => x.fields).find(x => x.name.replace(/_/g, '') === name);
    return f?.label ?? (rest.length ? rest.join('.') : head).replace(/([a-z])([A-Z])/g, '$1 $2');
  }
  /** A text in pieces, each merge field by its name, to draw as a chip. */
  parts(text: string) { return text.split(/(\{\{[^{}]+\}\})/).filter(Boolean).map(p => (p.startsWith('{{') ? { text: this.fieldLabel(p), field: true } : { text: p, field: false })); }
  /** The merge field that reads a field of an object: Lead, first_name is {{Lead.FirstName}}. */
  token(object: string, field: string) {
    const camel = (s: string) => s.split('_').map(w => w.charAt(0).toUpperCase() + w.slice(1)).join('');
    return `{{${camel(object)}.${field.endsWith('__c') ? field : camel(field)}}}`;
  }
}
