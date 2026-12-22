import { Component, ElementRef, ViewEncapsulation, computed, effect, inject, signal, untracked, viewChild } from '@angular/core';
import { RouterLink } from '@angular/router';
import { Api, Rec, refusal } from './base/api';
import { Dialog } from './base/form/form';
import { first, minuteOf, span, weekdayName } from './base/format';
import { Face, Glyph, Info } from './base/marks/marks';
import { LinkMark } from './base/marks/marks-setup';
import { State } from './base/marks/state';
import { BookingPage, Hours, MailApi, MeetingLink } from './mail-api';
import { Toasts, quote } from './ui';
import { t } from './base/i18n';

const week = [1, 2, 3, 4, 5, 6, 0];
/** The hours the week shows unless a page keeps hours outside them. */
const from = 6, to = 21;
/** A half hour of a day: its weekday and how many half hours into the day it starts. */
const key = (day: number, half: number) => `${day}-${half}`;
const meetings: [string, string][] = [['meet', 'Google Meet'], ['teams', 'Teams'], ['zoom', 'Zoom']];

/**
 * Booking pages: a link a stranger opens to pick a time with a person, or with a team whose
 * people take the meetings in turn. A page is set up beside itself as a stranger will see it:
 * every change is saved and the page beside follows. Its hours are a week to paint.
 */
@Component({
  selector: 'app-booking',
  styleUrls: ['./crm/mail.css', './crm/mailpages.css'],
  encapsulation: ViewEncapsulation.None,
  imports: [Dialog, Face, Glyph, Info, LinkMark, RouterLink, State],
  template: `
    <header class="mp-head">
      @if (open()) {<button type="button" class="btn quiet sm icon" aria-label="All booking pages" (click)="close()"><crm-i m="back" [s]="18" /></button>}
      <h1>{{ open()?.name || 'Booking pages' }}</h1>
      @if (!open()) {<crm-info text="A booking page shows a stranger only the times that are free, inside its hours. Booking makes the meeting with its link, makes or finds the lead, and mails a confirmation with links to move or cancel it." />}
      @if (open() && state()) {<span class="bk-state" role="status">@if (state() === 'saved') {<crm-i m="done" [s]="14" [b]="true" />Saved} @else {<span class="dots" aria-hidden="true"><i></i><i></i><i></i></span>Saving}</span>}
      <span class="grow"></span>
      @if (!open() && pages()?.length) {
        @if (teams().length) {<label class="btn bk-new"><crm-i m="add" [s]="18" />New page<select aria-label="New page" #np (change)="start(np.value); np.value = ''"><option value="">New page</option><option value="me">Mine</option>@for (t of teams(); track t['id']) {<option [value]="t['id']">{{ t['name'] }}, taken in turn</option>}</select></label>}
        @else {<button type="button" class="btn" (click)="start('me')"><crm-i m="add" [s]="18" />New page</button>}
      }
      @if (open(); as p) {<label class="swl">{{ p.is_active ? 'On' : 'Off' }}<input type="checkbox" role="switch" class="swi" aria-label="On" [checked]="p.is_active" (change)="set({ is_active: $any($event.target).checked })" /></label>}
    </header>
    @if (failed(); as text) {
      <div class="card"><crm-state m="failed" tone="bad" [line]="text"><button type="button" class="btn" (click)="load()"><crm-i m="refresh" [s]="18" />Try again</button></crm-state></div>
    } @else if (!pages()) {
      <div class="card mp-bone" role="status" aria-label="Loading">@for (w of [40, 64, 52]; track w) {<span class="skel" [style.width.%]="w"></span>}</div>
    } @else if (open(); as p) {
      <div class="seg tp-tabs only-phone" role="tablist" aria-label="Booking page"><button type="button" role="tab" [attr.aria-selected]="!viewing()" [class.on]="!viewing()" (click)="viewing.set(false)">Set up</button><button type="button" role="tab" [attr.aria-selected]="viewing()" [class.on]="viewing()" (click)="viewing.set(true)">The page</button></div>
      <div class="bk">
        <form class="card bk-form" [class.away]="viewing()" aria-label="Set up" (submit)="$event.preventDefault()">
          <div class="bk-two">
            <div class="field"><label for="bk-n">Name</label><input id="bk-n" maxlength="120" [value]="p.name" #n [class.invalid]="!!errors()['name']" (input)="set({ name: n.value })" /></div>
            <div class="field"><label for="bk-s">Address</label><span class="bk-slug" [class.invalid]="!!errors()['slug']"><span class="meta">/book/</span><input id="bk-s" maxlength="61" autocapitalize="off" spellcheck="false" [value]="p.slug" #sl (input)="set({ slug: sl.value.toLowerCase() })" /></span></div>
          </div>
          @if (errors()['name'] || errors()['slug'] || errors()['']; as e) {<p class="field-error" role="alert"><crm-i m="late" [s]="14" [b]="true" />{{ e }}</p>}
          <div class="field"><label for="bk-ab">What to expect</label><textarea id="bk-ab" class="bk-about" rows="2" maxlength="500" placeholder="A line or two the customer reads before picking a time" [value]="p.about" #ab (input)="set({ about: ab.value })"></textarea></div>
          <div class="bk-row"><span class="bk-l">With</span>
            @if (p.team_id) {<span class="chip"><crm-face [name]="teamName(p.team_id)" [team]="true" size="sm" />{{ teamName(p.team_id) }}</span><span class="bk-turn"><crm-i m="in-turn" [s]="14" />taken in turn</span>}
            @else {<span class="chip"><crm-face [name]="api.people().get(p.user_id!) ?? null" size="sm" />{{ api.people().get(p.user_id!) }}</span>}
          </div>
          <div class="bk-row" role="group" aria-label="Lengths"><span class="bk-l">Lengths</span>
            @for (m of lengthsOf(p); track m) {<button type="button" class="chip" [class.on]="p.minutes.includes(m)" [attr.aria-pressed]="p.minutes.includes(m)" (click)="length(m)">{{ span(m) }}</button>}
          </div>
          <div class="bk-hours">
            <div class="bk-row"><span class="bk-l">Hours</span>
              <span class="seg" role="radiogroup" aria-label="Whose hours">
                <button type="button" role="radio" [attr.aria-checked]="!own()" [class.on]="!own()" (click)="own() && companyHours()">The company’s</button>
                <button type="button" role="radio" [attr.aria-checked]="own()" [class.on]="own()" (click)="!own() && ownHours()">This page’s own</button>
              </span></div>
            <!-- How to keep the page to fewer hours than the company's, or more, said where the hours are. -->
            <p class="meta bk-how">{{ own() ? t('booking.hours_own', 'This page’s own hours: press or drag across the week to turn half hours on or off, or type them under it.') : t('booking.hours_company', 'The company’s hours. To offer fewer or other hours, press or drag across the week, or type them under it: they become this page’s own.') }}</p>
            <div class="bk-week" role="grid" aria-label="Hours, a week to paint" (pointerup)="brush = undefined" (pointerleave)="brush = undefined">
              <span></span>@for (d of week; track d) {<span class="bk-d" role="columnheader">{{ weekdayName(d) }}</span>}
              @for (h of hours(); track h) {
                <span class="bk-h">{{ minuteOf(h * 60) }}</span>
                @for (d of week; track d) {<span class="bk-hr">@for (half of [h * 2, h * 2 + 1]; track half) {<button type="button" role="gridcell" class="bk-c" [class.on]="cells().has(key(d, half))" [attr.aria-selected]="cells().has(key(d, half))" [attr.aria-label]="weekdayName(d) + ' ' + minuteOf(half * 30)" (pointerdown)="paint($event, d, half)" (pointerenter)="drag(d, half)" (keydown.space)="$event.preventDefault(); toggle(d, half)" (keydown.enter)="$event.preventDefault(); toggle(d, half)"></button>}</span>}
              }
            </div>
            <!-- A day's hours typed, or every weekday's at once: what a drag would paint. -->
            <div class="bk-type" role="group" [attr.aria-label]="t('booking.type_hours', 'Type the hours')">
              <label class="chip pickc"><select [attr.aria-label]="t('booking.which_days', 'Which days')" #td>@for (o of dayChoices(); track o[0]) {<option [value]="o[0]">{{ o[1] }}</option>}</select><crm-i m="opens" [s]="12" [b]="true" /></label>
              <label class="chip pickc"><select [attr.aria-label]="t('booking.from', 'From')" #tf>@for (m of halves; track m) {<option [value]="m" [selected]="m === 540">{{ minuteOf(m) }}</option>}</select><crm-i m="opens" [s]="12" [b]="true" /></label>
              <crm-i m="then" [s]="12" [b]="true" />
              <label class="chip pickc"><select [attr.aria-label]="t('booking.to', 'To')" #tt>@for (m of halves.slice(1); track m) {<option [value]="m" [selected]="m === 1020">{{ m === 1440 ? t('booking.midnight', 'Midnight') : minuteOf(m) }}</option>}<option value="1440">{{ t('booking.midnight', 'Midnight') }}</option></select><crm-i m="opens" [s]="12" [b]="true" /></label>
              <button type="button" class="btn sm" (click)="typeHours(td.value, +tf.value, +tt.value)">{{ t('booking.set_hours', 'Set') }}</button>
            </div>
          </div>
          <div class="bk-two">
            <div class="field"><label for="bk-g">Gap between<crm-info text="Kept free before and after each meeting, so two never meet end to end." /></label><select id="bk-g" #g (change)="set({ gap_minutes: +g.value })">@for (m of gaps; track m) {<option [value]="m" [selected]="m === p.gap_minutes">{{ m ? span(m) : 'Nothing' }}</option>}</select></div>
            <div class="field"><label for="bk-nt">Soonest</label><select id="bk-nt" #nt (change)="set({ notice_minutes: +nt.value })">@for (m of notices(); track m) {<option [value]="m" [selected]="m === p.notice_minutes">{{ m ? span(m) + ' ahead' : 'Right away' }}</option>}</select></div>
            <div class="field"><label for="bk-da">Farthest</label><select id="bk-da" #da (change)="set({ days_ahead: +da.value })">@for (d of aheads(); track d) {<option [value]="d" [selected]="d === p.days_ahead">{{ d }} days ahead</option>}</select></div>
          </div>
          <div class="bk-row" role="radiogroup" aria-label="Meeting link"><span class="bk-l">Link</span><span class="bk-links">
            <button type="button" role="radio" class="chip" [class.on]="p.meeting === 'none'" [attr.aria-checked]="p.meeting === 'none'" (click)="set({ meeting: 'none' })">No link</button>
            @for (m of meetings; track m[0]) {
              @let l = linkOf(p, m[0]);
              @if (l.state !== 'off' || p.meeting === m[0]) {
                <button type="button" role="radio" class="chip bk-link" [class.on]="p.meeting === m[0]" [attr.aria-checked]="p.meeting === m[0]" (click)="set({ meeting: m[0] })"><crm-link [state]="l.state === 'off' ? 'broken' : 'ok'" />{{ m[1] }}@if (l.state === 'practice') {<span class="bk-prac">practice</span>}</button>
              } @else if (fixAt(p, l); as at) {
                <a class="chip bk-link off" [routerLink]="at" [attr.aria-label]="m[1] + ': ' + l.why"><crm-link state="off" />{{ m[1] }}<span class="bk-prac">Set up first</span></a>
              } @else {
                <span class="chip bk-link off" role="radio" aria-checked="false" aria-disabled="true" [attr.aria-label]="m[1] + ': ' + l.why"><crm-link state="off" />{{ m[1] }}<span class="bk-prac">Not set up</span></span>
              }
            }
          </span>@if (practiced(p)) {<crm-info [text]="t('booking.practice_why', 'Practice: your calendar is a practice one, so a booking gets a link that looks real and leads nowhere. Connect Google (for Meet) or Microsoft 365 (for Teams) in My mailbox, and bookings get real links.')" />}</div>
          <div class="field"><label for="bk-pl">Where<crm-info text="For a meeting in person: the street or the site. It goes on the customer’s confirmation and on the meeting in the calendar." /></label><input id="bk-pl" maxlength="200" placeholder="A street or a site, when you meet in person" [value]="p.place" #pl (input)="set({ place: pl.value })" /></div>
          @if (errors()['meeting']; as e) {<p class="field-error bk-why" role="alert"><crm-i m="late" [s]="14" [b]="true" />{{ e }}</p>}
          @if (p.meeting !== 'none' && linkOf(p, p.meeting).state === 'off') {
            @let l = linkOf(p, p.meeting);
            <p class="cx-note bk-why" role="note"><crm-i m="late" [s]="14" [b]="true" /><span>{{ l.why }}@if (fixAt(p, l); as at) { <a [routerLink]="at">{{ l.fix === 'app' ? 'Set it up' : 'Connect it' }}</a>}</span></p>
          } @else if (p.meeting === 'zoom' && cutOff(p); as n) {
            <p class="cx-note bk-why" role="note"><crm-i m="late" [s]="14" [b]="true" /><span>{{ t('booking.zoom_longest', 'Zoom’s Basic plan ends a meeting after {n, plural, one {# minute} other {# minutes}}: a longer booking is cut off then.', { n }) }}</span></p>
          }
          <div class="field"><span class="field-label bk-qh"><span class="grow">Asks</span></span>
            <ol class="bk-qs">
              <li class="fixed"><span class="grow">Name</span><span class="meta">always</span></li>
              <li class="fixed"><span class="grow">Email</span><span class="meta">always</span></li>
              @for (q of p.questions; track $index; let i = $index) {
                <li><input class="grow" [attr.aria-label]="'Question ' + (i + 1)" placeholder="What to ask" maxlength="200" [value]="q.label" #ql (input)="question(i, { label: ql.value })" />
                  <label class="swl bk-req">{{ t('booking.required', 'Required') }}<input type="checkbox" role="switch" class="swi" [checked]="q.required" [attr.aria-label]="(q.label || 'Question ' + (i + 1)) + ' is required'" (change)="question(i, { required: $any($event.target).checked })" /></label>
                  <button type="button" class="btn quiet sm icon" [attr.aria-label]="'Stop asking ' + (q.label || 'question ' + (i + 1))" (click)="set({ questions: without(p.questions, i) })"><crm-i m="close" [s]="14" [b]="true" /></button></li>
              }
              @if (p.questions.length < 10) {<li class="bk-add"><button type="button" (click)="set({ questions: [...p.questions, { label: '', required: false }] })"><crm-i m="add" [s]="14" [b]="true" />Question</button></li>}
            </ol>
          </div>
          <div class="tp-foot"><button type="button" class="btn quiet sm" (click)="removing.set(true)"><crm-i m="delete" [s]="16" />Delete</button></div>
        </form>
        <section class="card bk-view" [class.away]="!viewing()" aria-label="The page, as a stranger sees it">
          @let at = framed() || p.url;
          <div class="bk-bar">@if (framed()) {<span class="bk-booked">{{ t('booking.its_page', 'The booking’s own page') }}</span>}<span class="bk-url" [title]="at">{{ shown(at) }}</span><button type="button" class="btn sm" (click)="copy(at)"><crm-i m="copy" [s]="16" />Copy</button><a class="btn quiet sm icon" [href]="at" target="_blank" rel="noopener" [attr.aria-label]="t('booking.open', 'Open it in a new tab')" [title]="t('booking.open', 'Open it in a new tab')"><crm-i m="out" [s]="16" /></a></div>
          @if (p.is_active) {<iframe class="bk-frame" #frame title="The page as a stranger sees it" (load)="followFrame()"></iframe>}
          @else {<crm-state m="event" line="Switched off: the address shows nothing" [small]="true" [flat]="true" />}
        </section>
      </div>
    } @else if (!pages()!.length) {
      <div class="card"><crm-state m="event" line="A link a stranger opens to pick a time with you"><button type="button" class="btn primary" (click)="start('me')"><crm-i m="add" [s]="18" />New page</button></crm-state></div>
    } @else {
      <ul class="bk-list">
        @for (p of pages(); track p.id) {
          <li class="card bk-item" [class.calm]="!p.is_active">
            <button type="button" class="bk-open" (click)="show(p)">
              @if (p.team_id) {<crm-face [name]="teamName(p.team_id)" [team]="true" />} @else {<crm-face [name]="api.people().get(p.user_id!) ?? null" />}
              <span class="tp-n"><b>{{ p.name }}</b><span class="meta">{{ lengthWords(p) }}</span><span class="bk-url" [title]="p.url">{{ shownUrl(p) }}</span></span>
            </button>
            <label class="swl bk-on">{{ p.is_active ? 'On' : 'Off' }}<input type="checkbox" role="switch" class="swi" [attr.aria-label]="p.name + ' is on'" [checked]="p.is_active" (change)="turn(p, $any($event.target).checked)" /></label>
            <button type="button" class="btn sm" [attr.aria-label]="'Copy the address of ' + p.name" (click)="copy(p.url)"><crm-i m="copy" [s]="16" />Copy</button>
          </li>
        }
      </ul>
    }
    <crm-dialog [open]="removing()" (closed)="removing.set(false)">
      <h2 head>Delete {{ quote(open()?.name ?? '') }}?</h2>
      <div class="dialog-body"><p>Its address stops working. Meetings already booked through it stay.</p></div>
      <footer class="dialog-foot"><button type="button" class="btn quiet" (click)="removing.set(false)">Cancel</button><button type="button" class="btn primary" (click)="remove()">Delete</button></footer>
    </crm-dialog>
  `,
})
export class Booking {
  protected readonly api = inject(Api);
  private readonly mail = inject(MailApi);
  private readonly toasts = inject(Toasts);
  private readonly frame = viewChild<ElementRef<HTMLIFrameElement>>('frame');
  protected readonly week = week;
  protected readonly lengths = [15, 30, 45, 60, 90, 120];
  protected readonly gaps = [0, 5, 10, 15, 30];
  protected readonly meetings = meetings;
  protected readonly key = key;
  protected readonly span = span;
  protected readonly minuteOf = minuteOf;
  protected readonly t = t;
  protected readonly weekdayName = weekdayName;
  protected readonly quote = quote;

  protected readonly pages = signal<BookingPage[] | undefined>(undefined);
  protected readonly teams = signal<Rec[]>([]);
  protected readonly failed = signal('');
  protected readonly open = signal<BookingPage | undefined>(undefined);
  protected readonly viewing = signal(false);
  protected readonly removing = signal(false);
  protected readonly state = signal<'' | 'saving' | 'saved'>('');
  protected readonly errors = signal<Record<string, string>>({});
  /** The hours painted since it was opened: the page's own from then on. */
  protected readonly painted = signal(false);
  private readonly version = signal(0);
  protected brush: boolean | undefined;
  private wait: ReturnType<typeof setTimeout> | undefined;

  /** The week as half hours that are on: a half hour is on when any of it is inside the page's hours. */
  protected readonly cells = computed(() => {
    const on = new Set<string>();
    for (const h of this.open()?.week ?? []) for (let half = Math.floor(h.from_minute / 30); half * 30 < h.to_minute; half++) on.add(key(h.weekday, half));
    return on;
  });
  /** The hours the week shows: the usual day, and any hour the page keeps beyond it. */
  protected readonly hours = computed(() => {
    const w = this.open()?.week ?? [], first = Math.min(from, ...w.map(h => Math.floor(h.from_minute / 60))), last = Math.max(to, ...w.map(h => Math.ceil(h.to_minute / 60)));
    return Array.from({ length: last - first }, (_, i) => first + i);
  });
  private readonly saved = signal('');
  protected readonly notices = computed(() => [...new Set([0, 60, 240, 1440, 2880, this.open()?.notice_minutes ?? 240])].sort((a, b) => a - b));
  protected readonly aheads = computed(() => [...new Set([7, 14, 21, 30, 60, this.open()?.days_ahead ?? 30])].sort((a, b) => a - b));

  constructor() {
    this.load();
    // The page beside is the page itself, read again after every save.
    effect(() => {
      const frame = this.frame()?.nativeElement, slug = this.saved(), version = this.version();
      if (frame && slug) frame.src = `/book/${slug}?v=${version}`;
      untracked(() => this.framed.set(''));
    });
    effect(() => {
      if (this.api.admin() && !this.api.cat()?.alone) untracked(() => this.api.list('team', { fields: ['name'], limit: 200 }).then(p => this.teams.set(p.records), () => undefined));
    });
  }

  protected async load() {
    this.failed.set('');
    try {
      this.pages.set(await this.mail.pages());
    } catch (e) {
      this.failed.set(refusal(e).lines[0].text);
    }
  }
  protected teamName(id: number) { return (this.teams().find(t => t['id'] === id)?.['name'] as string) ?? 'A team'; }
  protected lengthsOf(p: BookingPage) { return [...new Set([...this.lengths, ...p.minutes])].sort((a, b) => a - b); }
  protected lengthWords(p: BookingPage) { return p.minutes.map(m => span(m)).join(' · '); }
  /** How a page's bookings would get a link of a kind, as the server last said. */
  protected linkOf(p: BookingPage, kind: string): MeetingLink { return p.links?.find(l => l.kind === kind) ?? { kind, state: 'ready' }; }
  /** The minutes Zoom lets the page's meetings run, when one of its lengths is longer: 0 otherwise. */
  protected cutOff(p: BookingPage) { const n = this.linkOf(p, 'zoom').longest ?? 0; return n && p.minutes.some(m => m > n) ? n : 0; }
  /** Where a link that waits is put right: the company's app in Setup, for an Admin; the person's own calendar, for its own page. */
  protected fixAt(p: BookingPage, l: MeetingLink) { return l.fix === 'app' ? (this.api.admin() ? '/setup/connections' : null) : p.user_id === this.api.me()?.id ? '/connections' : null; }
  /** On or off from the list: the page as it is, with only that changed. */
  protected async turn(p: BookingPage, on: boolean) {
    try {
      await this.mail.savePage({ ...p, is_active: on, week: p.business_hours_id ? p.week : undefined });
      this.toasts.show(on ? `${p.name} is on` : `${p.name} is off: its address shows nothing`);
    } catch (e) {
      this.toasts.show(refusal(e).lines.map(l => l.text).join(' '));
    }
    await this.load();
  }
  protected shownUrl(p: BookingPage) { return this.shown(p.url); }
  protected shown(url: string) { return url.replace(/^https?:\/\//, ''); }
  /** Where the page beside has gone: a booking made in it has its own page, to come back to as its customer would. */
  protected readonly framed = signal('');
  protected followFrame() {
    const frame = this.frame()!.nativeElement, win = frame.contentWindow as typeof window, at = win.location;
    // Said at the CRM's own address, as the page's is: what a customer would be given.
    this.framed.set(at.pathname.startsWith('/book/manage/') ? new URL(this.open()!.url).origin + at.pathname : '');
    // On a phone the page beside is as tall as itself, so the screen scrolls and nothing in it is out of reach. The
    // frame is blank until its address is set.
    const main = win.document.querySelector('main');
    if (!main || !matchMedia('(max-width: 639.98px)').matches) return;
    new win.ResizeObserver(() => (frame.style.blockSize = `${Math.ceil(main.getBoundingClientRect().bottom + win.scrollY)}px`)).observe(main);
  }
  protected without<T>(list: T[], at: number) { return list.filter((_, i) => i !== at); }
  protected copy(text: string) { navigator.clipboard.writeText(text).then(() => this.toasts.show('Address copied'), () => this.toasts.show(t('booking.copy_failed', 'Couldn’t copy: select the address and copy it'))); }

  protected show(p: BookingPage) {
    this.errors.set({}); this.state.set(''); this.painted.set(false); this.viewing.set(false);
    this.saved.set(p.slug);
    this.open.set({ ...p, minutes: [...p.minutes], questions: p.questions.map(q => ({ ...q })) });
  }
  protected close() {
    this.open.set(undefined);
    this.load();
  }
  /** A new page is made at once, with the person's own name for its address, and then set up. */
  protected async start(whose: string) {
    const me = this.api.me()!, team = whose === 'me' ? undefined : +whose, base = (team ? this.teamName(team) : first(me.name)).toLowerCase().replace(/[^a-z0-9]+/g, '-').replace(/^-|-$/g, '') || 'meet';
    const taken = new Set(this.pages()?.map(p => p.slug));
    for (const slug of [base, `${base}-call`, `${base}-intro`, `${base}-${Date.now() % 1000}`].filter(x => !taken.has(x))) {
      try {
        const made = await this.mail.savePage({ slug: slug.padEnd(2, '0'), name: 'Intro call', team_id: team ?? null, minutes: [30], meeting: 'none' });
        await this.load();
        return this.show(this.pages()!.find(p => p.id === made.id)!);
      } catch (e) {
        const told = refusal(e);
        if (!told.lines.some(l => l.field === 'slug')) return this.toasts.show(told.lines.map(l => l.text).join(' '));
      }
    }
  }

  /** Every change is saved a moment after it, and the page beside is read again. */
  protected set(change: Partial<BookingPage>) {
    this.errors.set({});
    this.open.update(p => ({ ...p!, ...change }));
    this.state.set('saving');
    clearTimeout(this.wait);
    this.wait = setTimeout(() => this.save(), 500);
  }
  private async save() {
    const p = this.open();
    if (!p) return;
    try {
      await this.mail.savePage({ ...p, questions: p.questions.filter(q => q.label.trim()), week: p.business_hours_id || this.painted() ? p.week : undefined, business_hours_id: p.business_hours_id && !this.painted() ? p.business_hours_id : null });
      if (this.open()?.id !== p.id) return;
      this.saved.set(p.slug);
      this.version.update(n => n + 1);
      this.state.set('saved');
      this.open.update(now => ({ ...now!, url: now!.url.replace(/[^/]+$/, p.slug) }));
    } catch (e) {
      const errors: Record<string, string> = {};
      for (const line of refusal(e).lines) {
        const at = ['name', 'slug', 'meeting'].includes(line.field) ? line.field : '';
        errors[at] = errors[at] ? `${errors[at]} ${line.text}` : line.text;
      }
      this.errors.set(errors);
      this.state.set('');
    }
  }

  protected length(m: number) {
    const p = this.open()!, now = p.minutes.includes(m) ? p.minutes.filter(x => x !== m) : [...p.minutes, m].sort((a, b) => a - b);
    if (now.length) this.set({ minutes: now });
  }
  protected question(at: number, change: { label?: string; required?: boolean }) { this.set({ questions: this.open()!.questions.map((q, i) => (i === at ? { ...q, ...change } : q)) }); }

  // ---- The week, painted: a press sets a half hour on or off, and a drag paints the whole block
  // from where it began to where the pointer is, to what the first cell became.
  private from?: { day: number; half: number; was: Set<string> };
  protected paint(e: PointerEvent, day: number, half: number) {
    (e.target as HTMLElement).releasePointerCapture(e.pointerId);
    this.brush = !this.cells().has(key(day, half));
    this.from = { day, half, was: new Set(this.cells()) };
    this.fill(day, half, this.brush);
  }
  protected drag(day: number, half: number) {
    if (this.brush === undefined || !this.from) return;
    const cells = new Set(this.from.was), at = (d: number) => (d + 6) % 7;
    const [d0, d1] = [at(this.from.day), at(day)].sort((a, b) => a - b), [h0, h1] = [this.from.half, half].sort((a, b) => a - b);
    for (const d of week.filter(x => at(x) >= d0 && at(x) <= d1)) for (let h = h0; h <= h1; h++) this.brush ? cells.add(key(d, h)) : cells.delete(key(d, h));
    this.keep(cells);
  }
  protected toggle(day: number, half: number) { this.fill(day, half, !this.cells().has(key(day, half))); }
  /** Weekdays, or one day, open from one time to another and shut the rest of it. */
  protected typeHours(which: string, from: number, to: number) {
    if (to <= from) return this.toasts.show(t('booking.to_after', 'The end comes after the start.'));
    const cells = new Set(this.cells());
    for (const d of which === 'weekdays' ? [1, 2, 3, 4, 5] : [+which]) for (let h = 0; h < 48; h++) h * 30 >= from && h * 30 < to ? cells.add(key(d, h)) : cells.delete(key(d, h));
    this.keep(cells);
  }
  protected readonly halves = Array.from({ length: 48 }, (_, h) => h * 30);
  protected readonly dayChoices = computed<[string, string][]>(() => [['weekdays', t('booking.weekdays', 'Weekdays')], ...week.map(d => ['' + d, weekdayName(d)] as [string, string])]);
  protected practiced(p: BookingPage) { return this.meetings.some(m => this.linkOf(p, m[0]).state === 'practice'); }
  private fill(day: number, half: number, on: boolean) {
    const cells = new Set(this.cells());
    if (cells.has(key(day, half)) === on) return;
    on ? cells.add(key(day, half)) : cells.delete(key(day, half));
    this.keep(cells);
  }
  private keep(cells: Set<string>) {
    const out: Hours[] = [];
    for (const d of [0, 1, 2, 3, 4, 5, 6]) {
      for (let h = 0; h < 48; h++) {
        if (!cells.has(key(d, h))) continue;
        const last = out.at(-1);
        if (last && last.weekday === d && last.to_minute === h * 30) last.to_minute += 30;
        else out.push({ weekday: d, from_minute: h * 30, to_minute: h * 30 + 30 });
      }
    }
    this.painted.set(true);
    this.set({ week: out });
  }
  /** Hours of its own, starting from the week it keeps now. */
  protected readonly own = computed(() => !!this.open()?.business_hours_id || this.painted());
  protected ownHours() {
    this.painted.set(true);
    this.set({ week: this.open()!.week });
  }
  protected async companyHours() {
    this.painted.set(false);
    this.open.update(p => ({ ...p!, business_hours_id: null }));
    clearTimeout(this.wait);
    await this.save();
    const now = (await this.mail.pages()).find(p => p.id === this.open()?.id);
    if (now) this.open.update(p => ({ ...p!, week: now.week, business_hours_id: null }));
  }

  protected async remove() {
    this.removing.set(false);
    try {
      await this.mail.removePage(this.open()!.id);
      this.close();
    } catch (e) {
      this.toasts.show(refusal(e).lines.map(l => l.text).join(' '));
    }
  }
}
