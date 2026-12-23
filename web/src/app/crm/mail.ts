import { NgTemplateOutlet } from '@angular/common';
import { Component, ElementRef, ViewEncapsulation, computed, effect, inject, input, output, signal, untracked, viewChild } from '@angular/core';
import { RouterLink } from '@angular/router';
import { Api, refusal } from '../base/api';
import { FileInfo, RecordApi } from '../base/record/api';
import { Draft, Drafted, MailApi, Template, Who, bytesMost, filesMost, quoteLink, size } from '../mail-api';
import { t } from '../base/i18n';
import { Toasts } from '../ui';
import { dayTime, first, instant, since, timeOf, wall } from '../base/format';
import { Face, FileMark, Glyph, Info, Key, Share } from '../base/marks/marks';
import { State } from '../base/marks/state';
import { mergeField, putWords, readWords } from '../base/form/words';

/** The message a reply answers: its thread is kept, and who it goes to is who wrote it. */
export interface ReplyTo { id: number; subject: string; who: string; to: Who[]; cc: Who[] }
type Line = 'to' | 'cc' | 'bcc';
/** What is written, kept on the device; with at, it was taken back from going then. */
interface Kept { from?: string; remind?: number; to: string[]; cc: string[]; bcc: string[]; subject: string; body: string; files: number[]; names: [string, string][]; at?: string; /** when it was last written to */ kept?: string; /** the words a template put in */ tpl?: string }
const address = /^[^\s@,;<>]+@[^\s@,;<>]+\.[^\s@,;<>]+$/;

/**
 * Mail from a record, written where the record is: To already holds who it is for, Cc and
 * Bcc wait behind their words, a template drops in with its merge fields filled (one the
 * record has nothing for is a chip to write over), files come from the record or the
 * computer under the limit said beside them, and Send has "later" at its side: two presses
 * pick the time. What is written is kept on the device until it goes; it goes once.
 *
 *   <app-mail object="opportunity" [id]="39" [people]="contacts" (done)="reload()" (closed)="kind.set('')" />
 */
/** A phone number in the signature is kept on one line as it is written in: its hyphens and the space after its area code do not break. What is sent is as typed. */
const together = (s: string) => s.replace(/(\d)-(?=\d)/g, '$1\u2011').replace(/\)\s(?=\d)/g, ')\u00a0');
const apart = (s: string) => s.replace(/(\d)\u2011(?=\d)/g, '$1-').replace(/\)\u00a0(?=\d)/g, ') ');

@Component({
  selector: 'app-mail',
  styleUrl: './mail.css',
  encapsulation: ViewEncapsulation.None,
  imports: [Face, FileMark, Glyph, Info, Key, NgTemplateOutlet, RouterLink, Share, State],
  template: `
    <form class="ml" #form [class.over]="over()" [attr.aria-label]="reply() ? 'Reply' : 'Email'" (submit)="$event.preventDefault(); send()" (keydown.meta.enter)="send()" (keydown.control.enter)="send()" (keydown.escape)="escape($event)"
      (dragover)="drag($event)" (dragleave)="over.set(false)" (drop)="drop($event)">
      @if (failed(); as text) {
        <app-state m="failed" tone="bad" [line]="text" [small]="true" [flat]="true"><button type="button" class="btn sm" (click)="open()"><app-i m="refresh" [s]="16" />Try again</button></app-state>
      } @else if (!ready()) {
        <div class="ml-bone" role="status" aria-label="Loading"><span class="skel" style="width:38%"></span><span class="skel" style="width:62%"></span><span class="skel" style="width:100%;height:72px"></span></div>
      } @else {
        <!-- Taken back from going later: it says when it was to go, and puts it back to go then in one press. -->
        <!-- A draft kept from before says so, and goes in one press: nothing written comes back unseen. -->
        @if (keptFrom(); as k) {<p class="ml-kept" role="status"><app-i m="saved" [s]="14" /><span>{{ t('mail.kept_draft', 'Your draft from {when}', { when: dayTime(k, true) }) }}</span><button type="button" class="btn quiet sm" (click)="throwAway()">{{ t('mail.throw_away', 'Throw it away') }}</button></p>}
        @if (wasAt(); as w) {<p class="ml-was"><app-i m="date" [s]="14" /><span>{{ t('mail.was_to_go_at', 'Was to go {when}', { when: dayTime(w, true) }) }}</span><button type="button" class="chip" [disabled]="busy()" (click)="send(w)">{{ t('mail.send_at', 'Send at {time}', { time: timeOf(w) }) }}</button></p>}
        @if (writers().length > 1) {
          <div class="ml-row"><span class="ml-l">{{ t('mail.from_label', 'From') }}</span><label class="chip pickc"><select [attr.aria-label]="t('mail.from_label', 'From')" (change)="from.set($any($event.target).value); touch()">@for (w of writers(); track w.address) {<option [value]="w.address" [selected]="w.address === from()">{{ w.address }}</option>}</select><app-i m="opens" [s]="12" [b]="true" /></label></div>
        }
        @for (l of lines(); track l) {
          <div class="ml-row" [class.bad]="l === 'to' && !!errors()['to']">
            <span class="ml-l">{{ label[l] }}</span>
            <div class="ml-chips" (click)="focusIn($event, l)">
              @for (a of list(l)(); track a) {
                <span class="chip ml-c" [class.watch]="out().has(a)" [title]="out().has(a) ? 'Asked for no automatic mail. What you write yourself still goes.' : a">
                  <app-face [name]="nameOf(a)" size="sm" /><span class="ml-n">{{ nameOf(a) }}</span>
                  @if (out().has(a)) {<span class="ml-out">{{ t('mail.only_written', 'only mail you write') }}</span>}
                  <button type="button" class="ml-x" [attr.aria-label]="'Take ' + (nameOf(a)) + ' off'" (click)="take(l, a)"><app-i m="remove" [s]="12" [b]="true" /></button>
                </span>
              }
              <input class="ml-in" type="email" inputmode="email" autocomplete="off" autocapitalize="off" spellcheck="false" [attr.data-line]="l" [attr.aria-label]="label[l]" [placeholder]="list(l)().length ? '' : hint[l]"
                #box (keydown)="addKey($event, l, box)" (blur)="add(l, box)" (paste)="pasted($event, l, box)" />
              @if (l === 'to') {
                @for (p of offer(); track p.id) {<button type="button" class="chip ml-sug" [attr.aria-label]="'Add ' + p.name" (click)="$event.stopPropagation(); addPerson(p)"><app-i m="add" [s]="12" [b]="true" />{{ p.name }}</button>}
              }
            </div>
            @if (l === 'to' && (!showCc() || !showBcc())) {
              <span class="ml-more">@if (!showCc()) {<button type="button" class="one" (click)="reveal('cc')">Cc</button>}@if (!showBcc()) {<button type="button" class="one" (click)="reveal('bcc')">Bcc</button>}<button type="button" class="both" aria-label="Cc and Bcc" title="Cc and Bcc" (click)="reveal('bcc'); reveal('cc')"><app-i m="opens" [s]="14" [b]="true" /></button></span>
            }
          </div>
        }
        @if (errors()['to']; as e) {<p class="field-error" role="alert"><app-i m="late" [s]="14" [b]="true" />{{ e }}</p>}
        @if (!reply()) {<input class="ml-s" aria-label="Subject" placeholder="Subject" maxlength="255" [value]="subject()" #subj [class.invalid]="!!errors()['subject']" (input)="subject.set(subj.value); touch()" />}
        @if (errors()['subject']; as e) {<p class="field-error" role="alert"><app-i m="late" [s]="14" [b]="true" />{{ e }}</p>}
        <div class="ml-b" #body role="textbox" aria-multiline="true" aria-label="Message" contenteditable="plaintext-only" data-ph="Write your message" [class.ph]="blank()" [class.invalid]="!!errors()['body']" (input)="typed()"></div>
        @if (gaps().length) {
          <p class="ml-gap" role="status"><span>Nothing on this record for</span>@for (g of gaps(); track g) {<button type="button" class="mf" (click)="goTo(g)">{{ gapName(g) }}</button>}<span>Write over it.</span></p>
        }
        @if (errors()['body'] || errors()['']; as e) {<p class="field-error" role="alert"><app-i m="late" [s]="14" [b]="true" />{{ e }}</p>}
        @if (files().length || adding()) {
          <div class="ml-files" [class.over]="heavy()">
            @for (f of files(); track f.id) {
              <span class="chip ml-file"><app-file [name]="f.name" /><span class="ml-n">{{ f.name }}</span><span class="meta">{{ size(f.size) }}</span>
                <button type="button" class="ml-x" [attr.aria-label]="'Take ' + f.name + ' off'" (click)="detach(f.id)"><app-i m="remove" [s]="12" [b]="true" /></button></span>
            }
            @if (adding()) {<span class="dots" role="status" aria-label="Adding the file"><i></i><i></i><i></i></span>}
            <span class="ml-lim" [title]="'A message carries ' + filesMost + ' files and ' + size(bytesMost) + ' at most'"><app-share [p]="weight()" />
              @if (heavy()) {<b>Over {{ size(bytesMost) }}: take a file off</b>} @else if (weight() >= 75) {<span>{{ files().length }} of {{ filesMost }} · {{ size(bytes()) }} of {{ size(bytesMost) }}</span>}</span>
          </div>
        }
        @if (inPlace() === 'templates') {<div class="ml-place" role="group" aria-label="Templates"><ng-container *ngTemplateOutlet="tlist" /></div>}
        @if (inPlace() === 'files') {<div class="ml-place" role="group" aria-label="Attach a file"><ng-container *ngTemplateOutlet="flist" /></div>}
        @if (laterOpen()) {
          <div class="ml-later" role="group" aria-label="Send later">
            @for (p of presets(); track p.at) {<button type="button" class="chip" [disabled]="busy()" (click)="send(p.at)"><b>{{ p.label }}</b> <span>{{ p.time }}</span></button>}
            <span class="ml-at">
              <button type="button" class="chip" [class.on]="!!picked()" (click)="dt.showPicker()"><b>{{ picked() ? when(picked()) : 'Another time' }}</b><app-i m="event" [s]="14" /></button>
              <input type="datetime-local" aria-label="Another time" tabindex="-1" #dt [min]="soonest()" (input)="picked.set(dt.value)" />
            </span>
            @if (picked()) {<button type="button" class="chip on ml-then" [disabled]="busy()" (click)="send(custom(picked()))">{{ t('mail.send_at', 'Send at {time}', { time: timeOf(custom(picked())) }) }}</button>}
          </div>
        }
        <div class="ml-f">
          <button type="button" class="btn quiet sm" (click)="cancel()">Cancel</button>
          <!-- The clip is known everywhere; the bookmark is not, so on a computer it says what it holds. -->
          <button type="button" class="btn quiet sm ml-tpl" aria-label="Templates" [attr.aria-expanded]="inPlace() === 'templates'" (click)="openTemplates()"><app-i m="saved" [s]="18" /><span class="hide-phone">{{ t('mail.template', 'Template') }}</span></button>
          <button type="button" class="btn quiet sm icon" aria-label="Attach a file" title="Attach a file" [attr.aria-expanded]="inPlace() === 'files'" (click)="openFiles()"><app-i m="attach" [s]="18" /></button>
          @if (from()) {
            <label class="btn quiet sm ml-chase" [class.on]="remind()" [title]="t('mail.remind_about', 'With no answer by then, a task to follow up comes to you')"><app-i m="wait" [s]="18" /><span [class.hide-phone]="!remind()">{{ remind() ? t('mail.remind_set', '{n, plural, one {Remind in # day} other {Remind in # days}}', { n: remind() }) : t('mail.remind_label', 'Remind me') }}</span>
              <select [attr.aria-label]="t('mail.remind_label', 'Remind me')" (change)="remind.set(+$any($event.target).value); touch()">@for (n of [0, 1, 3, 7, 14]; track n) {<option [value]="n" [selected]="n === remind()">{{ t('mail.remind_in', '{n, plural, =0 {No reminder} one {If no answer in # day} other {If no answer in # days}}', { n }) }}</option>}</select></label>
          }
          <span class="grow"></span>
          @if (from()) {
            <span class="ml-from">@if (writers().length < 2) {<span class="ml-addr" [title]="'Goes from ' + from()">{{ from() }}</span>}@if (system() === 'standin') {<span class="ml-pn"><span class="chip ml-prac">Practice</span>{{ t('mail.goes_nobody', 'goes to nobody') }}<app-info text="A practice mailbox: what you send is kept on the record and goes to nobody. Connect Google or Microsoft 365 to send for real." /></span>}</span>
            <span class="ml-send">
              <button class="btn primary" [disabled]="busy()"><app-i class="only-phone" m="send" [s]="18" /><span>Send</span><app-key>⌘↵</app-key></button>
              <button type="button" class="btn primary ml-lt" aria-label="Send later" title="Send later" [attr.aria-expanded]="laterOpen()" [disabled]="busy()" (click)="can() ? later() : lacking()"><span>{{ t('mail.later', 'Later') }}</span><app-i [m]="laterOpen() ? 'folds' : 'opens'" [s]="14" [b]="true" /></button>
            </span>
          } @else {
            <span class="ml-nobox"><app-i m="mail" [s]="16" />No mailbox connected<app-info [text]="t('mail.kept', 'What you write is kept on this device until a mailbox is connected.')" /></span>
            @for (k of systems(); track k) {<button type="button" class="btn" [class.primary]="$first" (click)="connect(k)">{{ systems().length > 1 ? connectTo(k) : 'Connect my mailbox' }}</button>}
            @if (!systems().length) {
              @if (api.admin()) {<a class="btn primary" routerLink="/setup/connections">Set up mail</a>} @else if (askedAt()) {<span class="ml-asked" role="status"><app-i m="done" [s]="14" [b]="true" />{{ t('mail.asked', 'Your Admins were asked · {when}', { when: since(askedAt()!) }) }}</span>} @else {<button type="button" class="btn primary" (click)="ask()">{{ t('mail.ask', 'Ask an Admin') }}</button>}
            }
          }
        </div>
      }
    </form>
    <ng-template #tlist>
        <input class="in" type="search" autofocus aria-label="Find a template" placeholder="Find a template" [value]="q()" #tq (input)="q.set(tq.value)" (keydown.enter)="found()[0] && use(found()[0])" />
        <div class="ml-list" role="listbox" aria-label="Templates">
          @for (t of found(); track t.id) {
            @if (t.folder !== found()[$index - 1]?.folder || $first) {<p class="ml-fold">{{ t.folder || 'Mine' }}</p>}
            <button type="button" class="opt" role="option" (click)="use(t)"><app-i m="saved" [s]="16" /><span><span class="t">{{ t.name }}</span><span class="m">@for (p of mail.parts(t.subject); track $index) {@if (p.field) {<span class="mf fill">{{ p.text }}</span>} @else {{{ p.text }}}}</span></span></button>
          } @empty {
            <p class="ml-none">{{ templates() ? (q() ? 'No template has these words' : 'No template for this yet') : '' }}</p>
          }
        </div>
        <hr />
        <a class="ml-all" routerLink="/templates" (click)="shut()"><span class="grow">{{ t('mail.all_templates', 'All templates') }}</span><app-i m="go" [s]="14" [b]="true" /></a>
    </ng-template>
    <ng-template #flist>
        <div class="ml-list" role="listbox" aria-label="Files on this record">
          @for (f of onRecord() ?? []; track f.id) {
            <button type="button" class="opt" role="option" [class.on]="attached().includes(f.id)" [attr.aria-selected]="attached().includes(f.id)" [disabled]="!attached().includes(f.id) && attached().length >= filesMost" (click)="toggle(f)">
              <app-file [name]="f.name" /><span><span class="t">{{ f.name }}</span><span class="m">{{ size(f.size) }}</span></span>@if (attached().includes(f.id)) {<app-i m="done" [s]="14" [b]="true" />}</button>
          } @empty {
            <p class="ml-none">{{ onRecord() ? 'No files on this record yet' : '' }}</p>
          }
        </div>
        <hr />
        <button type="button" class="ml-all" [disabled]="attached().length >= filesMost" (click)="shut(); pick.click()"><span class="grow">From your computer</span><span class="meta">{{ filesMost }} files, {{ size(bytesMost) }}</span></button>
    </ng-template>
    <input type="file" hidden multiple #pick aria-label="Files to attach" (change)="upload(pick.files); pick.value = ''" />
  `,
})
export class MailComposer {
  readonly object = input.required<string>();
  readonly id = input.required<number>();
  /** The record's own people: the first is who a new mail is for, the rest are offered. */
  readonly people = input<{ id: number; name: string }[]>([]);
  /** The message this answers; without one it starts a thread. */
  readonly reply = input<ReplyTo>();
  /** A quote it sends: its words, its PDF attached, and its link put in as it goes, which shares it. */
  readonly quote = input<number>();
  /** It was sent, or will be at its time: the timeline is read again. */
  readonly done = output();
  readonly closed = output();
  /** A file from the computer went on the record. */
  readonly filed = output();
  protected readonly api = inject(Api);
  private readonly records = inject(RecordApi);
  protected readonly mail = inject(MailApi);
  private readonly toasts = inject(Toasts);
  private readonly bodyEl = viewChild<ElementRef<HTMLElement>>('body');
  private readonly formEl = viewChild<ElementRef<HTMLFormElement>>('form');
  protected readonly label: Record<Line, string> = { to: 'To', cc: 'Cc', bcc: 'Bcc' };
  protected readonly hint: Record<Line, string> = { to: 'Who it is to', cc: 'Who else reads it', bcc: 'Who else reads it, unseen' };
  protected readonly size = size;
  protected readonly t = t;
  protected readonly filesMost = filesMost;
  protected readonly bytesMost = bytesMost;

  protected readonly ready = signal(false);
  protected readonly failed = signal('');
  protected readonly busy = signal(false);
  protected readonly over = signal(false);
  protected readonly adding = signal(false);
  protected readonly from = signal('');
  protected readonly writers = signal<Drafted['writers']>([]);
  protected readonly system = computed(() => this.writers().find(w => w.address === this.from())?.system ?? '');
  /** In how many days with no answer the person is reminded; 0: not at all. */
  protected readonly remind = signal(0);
  protected readonly systems = signal<string[]>([]);
  /** When this person asked their Admins to set mail up, if they have in the last day. */
  protected readonly askedAt = signal<string | null>(null);
  protected readonly since = since;
  protected readonly to = signal<string[]>([]);
  protected readonly cc = signal<string[]>([]);
  protected readonly bcc = signal<string[]>([]);
  protected readonly showCc = signal(false);
  protected readonly showBcc = signal(false);
  protected readonly subject = signal('');
  protected readonly body = signal('');
  protected readonly names = signal(new Map<string, string>());
  /** Whom an address is: a person of the record's, a colleague, or else the address itself. */
  protected nameOf(a: string) { return this.names().get(a) ?? this.api.colleagues().get(a.toLowerCase()) ?? a; }
  /** The addresses whose people asked for no automatic mail. */
  protected readonly out = signal(new Set<string>());
  protected readonly attached = signal<number[]>([]);
  protected readonly onRecord = signal<FileInfo[] | undefined>(undefined);
  protected readonly templates = signal<Template[] | undefined>(undefined);
  protected readonly q = signal('');
  protected readonly picked = signal('');
  /** When it was to go, for a message taken back: still to come, it can be put back to go then. */
  protected readonly wasAt = signal('');
  protected readonly dayTime = dayTime;
  protected readonly timeOf = timeOf;
  /** The times to send it later at stand over the foot, opened by the chevron beside Send. */
  protected readonly laterOpen = signal(false);
  protected readonly inPlace = signal<'' | 'templates' | 'files'>('');
  protected readonly errors = signal<Record<string, string>>({});
  /** The people already written to, by their number: the rest are offered beside To. */
  private readonly asked = signal(new Set<number>());
  private signature = '';
  private touched = false;
  /** The words the last template put in: another template takes their place, never doubles them. */
  private tpl = '';
  /** When the draft that came back was kept, while it is the one on screen. */
  protected readonly keptFrom = signal('');
  /** One key a message: sent twice with it, a message goes once. */
  private key = crypto.randomUUID();

  protected readonly lines = computed<Line[]>(() => ['to', ...(this.showCc() ? ['cc' as const] : []), ...(this.showBcc() ? ['bcc' as const] : [])]);
  /** The record's other people, a press each: never one who is already on a line, as after a kept draft comes back. */
  protected readonly offer = computed(() => {
    if (this.reply()) return [];
    const here = new Set([...this.to(), ...this.cc(), ...this.bcc()].map(a => this.names().get(a)));
    return this.people().filter(p => !this.asked().has(p.id) && !here.has(p.name)).slice(0, 3);
  });
  protected readonly files = computed(() => this.attached().flatMap(id => this.onRecord()?.find(f => f.id === id) ?? []));
  protected readonly bytes = computed(() => this.files().reduce((n, f) => n + f.size, 0));
  protected readonly heavy = computed(() => this.bytes() > bytesMost);
  protected readonly weight = computed(() => Math.min(100, Math.round(Math.max(this.attached().length / filesMost, this.bytes() / bytesMost) * 100)));
  /** The merge fields the record had nothing for, still standing in the subject or the words. */
  protected readonly gaps = computed(() => [...new Set(`${this.subject()}\n${this.body()}`.match(mergeField) ?? [])].filter(g => !(this.quote() && g === quoteLink)));
  /** Nothing is written yet but the person's own signature: the caret's line says what goes there. */
  protected readonly blank = computed(() => { const said = this.body().trimEnd(); return !(this.signature && said.endsWith(this.signature) ? said.slice(0, -this.signature.length) : said).trim(); });
  protected readonly can = computed(() => !!this.to().length && !!this.subject().trim() && !this.blank() && !this.gaps().length && !this.heavy());
  /** Whose fields a template may merge here: the record's own, and its person's. */
  private readonly person = computed(() => (['lead', 'contact'].includes(this.object()) ? { id: this.id(), object: this.object() } : this.people().length ? { id: this.people()[0].id, object: 'contact' } : undefined));
  protected readonly found = computed(() => {
    const q = this.q().trim().toLowerCase(), of = new Set(['', this.object(), this.person()?.object]);
    return (this.templates() ?? []).filter(t => of.has(t.object) && (!q || `${t.name} ${t.subject}`.toLowerCase().includes(q))).sort((a, b) => +!!a.folder - +!!b.folder || a.folder.localeCompare(b.folder));
  });
  /** Later, in two presses: the times people mean, by the company's clock. */
  protected readonly presets = computed(() => {
    const now = wall(), day = (on: number, hour: number) => instant(new Date(now.getFullYear(), now.getMonth(), now.getDate() + on, hour, 0));
    const monday = ((8 - now.getDay()) % 7) || 7;
    const all = [
      ...(now.getHours() < 12 ? [{ label: 'This afternoon', at: day(0, 13) }] : now.getHours() < 16 ? [{ label: 'End of the day', at: day(0, 17) }] : []),
      { label: 'Tomorrow morning', at: day(1, 8) }, { label: 'Tomorrow afternoon', at: day(1, 13) },
      // On a Monday, Monday is today: the chip says which Monday it means.
      ...(monday > 1 ? [{ label: monday === 7 ? t('mail.next_monday', 'Next Monday morning') : 'Monday morning', at: day(monday, 8) }] : []),
    ];
    return all.map(p => ({ ...p, time: timeOf(p.at) }));
  });
  private readonly store = computed(() => `crm.draft.mail.${this.id()}.${this.reply()?.id ?? 0}${this.quote() ? `.q${this.quote()}` : ''}`);

  constructor() {
    effect(() => {
      this.object(); this.id(); this.reply();
      untracked(() => this.open());
    });
    // The record's people may arrive after the composer opened: the first is who it is for, while nothing was typed.
    effect(() => {
      const first = this.people()[0];
      if (first && this.ready()) untracked(() => { if (!this.touched && !this.reply() && !this.to().length && !this.asked().size) this.addPerson(first, false); });
    });
    // The words are drawn once the box is there: after loading, and when a template or a kept draft puts them in.
    effect(() => {
      const el = this.bodyEl()?.nativeElement;
      if (el && this.ready()) untracked(() => { this.put(this.body()); this.focus(); });
    });
  }

  protected list(l: Line) { return l === 'to' ? this.to : l === 'cc' ? this.cc : this.bcc; }
  protected connectTo(kind: string) { return kind === 'google' ? 'Connect Google' : 'Connect Microsoft 365'; }
  protected soonest() { const d = new Date(Date.now() + 300_000); return new Date(d.getTime() - d.getTimezoneOffset() * 60_000).toISOString().slice(0, 16); }
  protected custom(local: string) { return new Date(local).toISOString().slice(0, 19) + 'Z'; }
  protected when(local: string) { return dayTime(this.custom(local)); }
  /** Opens or puts away the times to send it later at, and brings them into sight over the foot. */
  protected later() {
    this.inPlace.set('');
    this.laterOpen.set(!this.laterOpen());
    setTimeout(() => this.formEl()?.nativeElement.querySelector('.ml-later')?.scrollIntoView({ block: 'nearest' }));
  }
  /** A picker opens in place over the foot, at every width: never a menu hung over the timeline, never a second sheet over the words. */
  private show(what: 'templates' | 'files') {
    this.laterOpen.set(false);
    this.inPlace.set(this.inPlace() === what ? '' : what);
    setTimeout(() => this.formEl()?.nativeElement.querySelector('.ml-place')?.scrollIntoView({ block: 'nearest' }));
  }
  protected shut() { this.inPlace.set(''); }

  /** Opens on what was being written here, or on a new message filled in by the server: who it is for, the signature, where it goes from. */
  protected async open() {
    const r = this.reply(), first = this.person();
    this.ready.set(false); this.failed.set(''); this.errors.set({});
    const kept: Partial<Kept> = JSON.parse(localStorage.getItem(this.store()) ?? '{}');
    this.touched = !!kept.body;
    this.tpl = kept.tpl ?? '';
    this.keptFrom.set(kept.body ? (kept.kept ?? new Date().toISOString()) : '');
    this.wasAt.set(kept.at && Date.parse(kept.at) > Date.now() + 60_000 ? kept.at : '');
    try {
      // What was kept is the person's own words: only who it goes to is asked of the server again, never the words.
      const d = await this.mail.draft({ record_id: this.id(), reply_to: r?.id, ...(kept.to || r || !first ? {} : { person_id: first.id }), to: kept.to ?? r?.to.map(w => w.address) ?? [], cc: kept.cc ?? r?.cc.map(w => w.address) ?? [], bcc: kept.bcc ?? [], quote_id: this.quote() });
      d.body = together(d.body);
      // A quote's words come filled in: only a message begun from nothing is its signature alone.
      this.signature = this.quote() ? '' : d.body.trim();
      const names = new Map<string, string>(kept.names ?? []);
      for (const w of [...(r?.to ?? []), ...(r?.cc ?? [])]) if (w.name) names.set(w.address, w.name);
      if (!kept.to && !r && first && d.to[0]) names.set(d.to[0], this.people().find(p => p.id === first.id)?.name ?? d.to[0]);
      this.names.set(names);
      this.asked.set(new Set(!kept.to && !r && first ? [first.id] : []));
      this.writers.set(d.writers); this.from.set(d.writers.find(w => w.address === kept.from)?.address ?? d.from); this.remind.set(kept.remind ?? 0); this.to.set(d.to); this.cc.set(d.cc); this.bcc.set(d.bcc); this.out.set(new Set(d.opted_out));
      this.showCc.set(!!d.cc.length); this.showBcc.set(!!d.bcc.length);
      this.subject.set(kept.subject ?? (r ? (/^re:/i.test(r.subject) ? r.subject : `Re: ${r.subject}`) : d.subject));
      this.body.set(together(kept.body ?? d.body));
      this.attached.set(kept.files ?? []);
      // A quote goes with its PDF, made for it as it is now: what the words say is attached is.
      const pdf = this.quote() && !kept.files ? await this.mail.quotePdf(this.quote()!) : undefined;
      if (pdf) { this.attached.set([pdf.id]); this.filed.emit(); }
      if (kept.files?.length || pdf) this.onRecord.set(await this.records.files(this.object(), this.id()));
      if (!d.from) { const c = await this.mail.connections(); this.systems.set(c.systems); this.askedAt.set(c.mail_asked_at); }
      this.ready.set(true);
    } catch (e) {
      this.failed.set(refusal(e).lines[0].text);
    }
  }

  private focus() {
    const form = this.formEl()?.nativeElement;
    if (!form) return;
    if (!this.to().length) return form.querySelector<HTMLElement>('.ml-in')?.focus();
    if (!this.subject().trim() && !this.reply()) return form.querySelector<HTMLElement>('.ml-s')?.focus();
    const el = this.bodyEl()!.nativeElement;
    el.focus();
    getSelection()?.setPosition(el, 0);
  }

  // ---- The words: plain text, with a chip where a merge field found nothing to say.
  private put(text: string) {
    const el = this.bodyEl()?.nativeElement;
    if (el) putWords(el, text, token => (this.quote() && token === quoteLink ? { label: t('mail.quote_link', 'Link to the quote'), title: t('mail.quote_link_title', 'The customer’s link to the quote, made as the mail goes'), fill: true } : { label: this.gapName(token), title: 'Nothing on this record for this merge field: write over it' }));
    this.body.set(text);
  }
  /** An empty merge field says whose it is when it is the person written to's: Nadia’s title, not Title. */
  protected gapName(token: string) {
    const field = this.mail.fieldLabel(token), head = token.replace(/^\{\{/, '').split('.')[0].toLowerCase();
    const to = this.to()[0], who = to && ['contact', 'lead'].includes(head) ? first(this.names().get(to) ?? '') : '';
    return who ? t('mail.whose_field', '{who}’s {field, lower}', { who, field }) : field;
  }
  protected typed() { this.body.set(readWords(this.bodyEl()!.nativeElement)); this.touch(); }
  /** Goes to an empty merge field: its chip in the words is selected to be written over, or the subject. */
  protected goTo(token: string) {
    const chip = [...this.bodyEl()!.nativeElement.querySelectorAll<HTMLElement>('.mf')].find(c => c.dataset['f'] === token);
    if (!chip) return this.formEl()!.nativeElement.querySelector<HTMLInputElement>('.ml-s')?.select();
    const range = document.createRange();
    range.selectNode(chip);
    this.bodyEl()!.nativeElement.focus();
    getSelection()!.removeAllRanges();
    getSelection()!.addRange(range);
  }

  /** What is written is kept on this device from the first change until it is sent. */
  protected touch() {
    this.touched = true;
    this.errors.set({});
    const d: Kept = { from: this.from(), remind: this.remind(), to: this.to(), cc: this.cc(), bcc: this.bcc(), subject: this.subject(), body: this.body(), files: this.attached(), names: [...this.names()], at: this.wasAt() || undefined, kept: new Date().toISOString(), tpl: this.tpl || undefined };
    localStorage.setItem(this.store(), JSON.stringify(d));
  }

  // ---- Who it is to.
  protected focusIn(e: Event, l: Line) {
    if (e.target === e.currentTarget) this.formEl()!.nativeElement.querySelector<HTMLElement>(`.ml-in[data-line=${l}]`)?.focus();
  }
  protected reveal(l: 'cc' | 'bcc') {
    (l === 'cc' ? this.showCc : this.showBcc).set(true);
    setTimeout(() => this.formEl()?.nativeElement.querySelector<HTMLElement>(`.ml-in[data-line=${l}]`)?.focus());
  }
  protected addKey(e: KeyboardEvent, l: Line, box: HTMLInputElement) {
    if (e.key === 'Backspace' && !box.value && this.list(l)().length) return this.take(l, this.list(l)().at(-1)!);
    if (!['Enter', ',', ';', ' '].includes(e.key) || e.metaKey || e.ctrlKey) return;
    if (box.value.trim() || e.key !== 'Enter') e.preventDefault();
    this.add(l, box);
  }
  protected pasted(e: ClipboardEvent, l: Line, box: HTMLInputElement) {
    const found = (e.clipboardData?.getData('text') ?? '').split(/[\s,;<>]+/).filter(a => address.test(a));
    if (!found.length) return;
    e.preventDefault();
    for (const a of found) { box.value = a; this.add(l, box); }
  }
  protected add(l: Line, box: HTMLInputElement) {
    const a = box.value.trim().toLowerCase().replace(/[,;]$/, '');
    if (!a) return;
    if (!address.test(a)) return this.errors.set({ to: 'An email address, like dana@acme.com.' });
    box.value = '';
    if ([...this.to(), ...this.cc(), ...this.bcc()].includes(a)) return;
    this.list(l).update(all => [...all, a]);
    this.touch();
    this.optedOut();
  }
  protected take(l: Line, a: string) {
    this.list(l).update(all => all.filter(x => x !== a));
    this.touch();
  }
  /** One of the record's people, added by name: the server says their address. */
  protected async addPerson(p: { id: number; name: string }, typed = true) {
    try {
      const d = await this.mail.draft({ record_id: this.id(), person_id: p.id, to: this.to() });
      const a = d.to.find(x => !this.to().includes(x));
      this.asked.update(s => new Set(s).add(p.id));
      if (!a) return this.toasts.show(`${p.name} has no email address`);
      this.names.update(m => new Map(m).set(a, p.name));
      this.to.set(d.to);
      this.out.set(new Set([...this.out(), ...d.opted_out]));
      if (typed) this.touch();
    } catch (e) {
      this.toasts.show(refusal(e).lines[0].text);
    }
  }
  private async optedOut() {
    const d = await this.mail.draft({ record_id: this.id(), to: this.to(), cc: this.cc(), bcc: this.bcc() }).catch(() => undefined);
    if (d) this.out.set(new Set(d.opted_out));
  }

  // ---- A template: its words go in with its merge fields filled; what was already written stays under them.
  protected async openTemplates() {
    this.q.set('');
    this.show('templates');
    if (!this.templates()) this.templates.set(await this.mail.templates().catch(() => []));
  }
  protected async use(t: Template) {
    this.shut();
    try {
      const d = await this.mail.draft({ record_id: this.id(), person_id: t.object && t.object !== this.object() ? this.person()?.id : undefined, template_id: t.id, to: this.to(), cc: this.cc(), bcc: this.bcc() });
      d.body = together(d.body);
      const words = this.signature && d.body.endsWith(this.signature) ? d.body.slice(0, -this.signature.length).trimEnd() : d.body;
      // What the template before put in goes; what the person wrote stays under the new words.
      const rest = this.tpl && this.body().includes(this.tpl) ? this.body().replace(this.tpl, '').replace(/^\n+/, '') : this.body(), mine = rest.replace(this.signature, '').trim();
      if (!this.subject().trim() || !this.reply()) this.subject.set(d.subject);
      this.tpl = words;
      this.put(mine ? `${words}\n\n${rest}` : d.body);
      this.touch();
      this.focus();
    } catch (e) {
      this.toasts.show(refusal(e).lines.map(l => l.text).join(' '));
    }
  }

  // ---- Files: from the record, or from the computer onto the record and then here.
  protected async openFiles() {
    this.show('files');
    this.onRecord.set(await this.records.files(this.object(), this.id()).catch(() => []));
  }
  protected toggle(f: FileInfo) {
    this.attached.update(all => (all.includes(f.id) ? all.filter(x => x !== f.id) : [...all, f.id]));
    this.touch();
  }
  protected detach(id: number) { this.attached.update(all => all.filter(x => x !== id)); this.touch(); }
  protected drag(e: DragEvent) {
    if (!e.dataTransfer?.types.includes('Files')) return;
    e.preventDefault();
    this.over.set(true);
  }
  protected drop(e: DragEvent) {
    e.preventDefault();
    this.over.set(false);
    this.upload(e.dataTransfer?.files ?? null);
  }
  protected async upload(list: FileList | null) {
    for (const file of Array.from(list ?? [])) {
      if (this.attached().length >= filesMost) { this.toasts.show(`A message carries ${filesMost} files at most`); break; }
      this.adding.set(true);
      try {
        const got = await this.records.addFile(this.object(), this.id(), file);
        this.onRecord.update(all => [...(all ?? []), got]);
        this.attached.update(all => [...all, got.id]);
        this.filed.emit();
        this.touch();
      } catch (e) {
        this.toasts.show(refusal(e).lines.map(l => l.text).join(' '));
      } finally {
        this.adding.set(false);
      }
    }
  }

  /** Asks the Admins, and puts the person back in their words: the press they made is gone from under them. */
  protected async ask() {
    try { this.askedAt.set((await this.mail.askForMail()).asked_at); this.bodyEl()?.nativeElement.focus(); } catch (e) { this.toasts.show(refusal(e).lines[0].text); }
  }
  protected async connect(kind: string) {
    try { await this.mail.connect(kind); } catch (e) { this.toasts.show(refusal(e).lines[0].text); }
  }

  /** Escape puts the later times away first, then the composer. */
  protected escape(e: Event) {
    e.stopPropagation();
    if (this.laterOpen()) return this.laterOpen.set(false);
    if (this.inPlace()) return this.inPlace.set('');
    this.cancel();
  }
  /** The kept draft goes, and a new message starts. */
  protected throwAway() {
    localStorage.removeItem(this.store());
    this.touched = false;
    this.tpl = '';
    this.open();
  }
  /** Put away: what was written stays on the device for next time. */
  protected cancel() {
    if (!this.touched) localStorage.removeItem(this.store());
    this.closed.emit();
  }

  /** Sends it now, or at a time. It goes once: the key is the message's own, and nothing is sent while one send is on its way. */
  /** Send pressed with something missing: it says what where it is missing, and the caret goes there. Send is never a button that cannot be pressed for a reason it keeps to itself. */
  protected lacking() {
    const form = this.formEl()!.nativeElement, at = (line: string, text: string, where: string) => { this.errors.set({ [line]: text }); form.querySelector<HTMLElement>(where)?.focus(); };
    if (!this.to().length) return at('to', t('mail.need_to', 'Add who it is to'), '.ml-in[data-line=to]');
    if (!this.subject().trim()) return at('subject', t('mail.need_subject', 'Add a subject'), '.ml-s');
    if (this.blank()) return at('body', t('mail.need_words', 'Write your message'), '.ml-b');
    if (this.gaps().length) this.goTo(this.gaps()[0]);
  }

  protected async send(at?: string) {
    if (this.busy() || !this.from()) return;
    if (!this.can()) return this.lacking();
    const d: Draft = { record_id: this.id(), from: this.from(), remind_days: this.remind(), to: this.to(), cc: this.cc(), bcc: this.bcc(), subject: this.subject().trim(), body: apart(this.body().trimEnd()), file_ids: this.attached(), reply_to: this.reply()?.id, send_at: at, key: this.key, quote_id: this.quote() };
    this.busy.set(true);
    this.errors.set({});
    try {
      const sent = await this.mail.send(d);
      localStorage.removeItem(this.store());
      this.key = crypto.randomUUID();
      this.touched = false;
      this.laterOpen.set(false); this.inPlace.set(''); this.picked.set(''); this.wasAt.set('');
      if (at) {
        const names = [...this.names()], record = this.id();
        this.toasts.show(t('mail.goes', 'Goes {when}', { when: dayTime(sent.send_at, true) }), { undo: async () => this.mail.giveBack(await this.mail.takeBack(sent.id), names, record, sent.send_at) });
      } else {
        this.mail.work();
      }
      this.done.emit();
    } catch (e) {
      const errors: Record<string, string> = {};
      for (const line of refusal(e).lines) {
        const key = ['to', 'subject', 'body'].includes(line.field) ? line.field : '';
        errors[key] = errors[key] ? `${errors[key]} ${line.text}` : line.text;
      }
      this.errors.set(errors);
    } finally {
      this.busy.set(false);
    }
  }
}
