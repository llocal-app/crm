import { Component, ElementRef, computed, effect, inject, input, output, signal, untracked, viewChild, viewChildren } from '@angular/core';
import { RouterLink } from '@angular/router';
import { again } from '../again';
import { Api, Field, Rec, refusal } from '../api';
import { RecordApi } from '../record/api';
import { Enrolment, Mail, MailApi, Never, Offer, Who } from '../../mail-api';
import { Toasts } from '../../ui';
import { t } from '../i18n';
import { called, dayTime, daysTo, since, span, toDate, when } from '../format';
import { Agent, Face, FileMark, Glyph, Late, Meaning, StageMark, TaskMark, Tile, Was, glyphFor } from '../marks/marks';
import { Pop } from '../marks/pop';
import { State } from '../marks/state';
import { SalesApi } from '../../sales-api';
import { Came, Guests, Msg, Thread, ThreadView, linked, owed } from '../../crm/thread';
import { NotSales, goneSaid } from '../../crm/capture';

const clock = new Intl.DateTimeFormat('en-US', { hour: 'numeric', minute: '2-digit' });
/** A moment on a timeline: today by its time, yesterday and the week to come by the day and its time, then the date. */
export function moment(v: string): string {
  const n = daysTo(v);
  return n === 0 ? clock.format(toDate(v)) : n >= -1 && n < 7 ? `${when(v)} · ${clock.format(toDate(v))}` : when(v);
}

const you = () => t('timeline.you', 'You');

/** Mail written to go later has not happened yet: it waits under Next until it goes. */
const waits = (r: Rec) => r['kind'] === 'email' && r['mail']?.delivery === 'waiting' && Date.parse(r['mail'].send_at ?? '') - Date.now() > 90_000;
/** One of the record's own people that its mail is with, and in how many of its mails. */
export interface Talking { id: number; name: string; mails: number }

/** A line's key among what the server gave: a task, an event and a change by their own ids, everything said by its item's. */
const keyOf = (r: Rec) => `${['task', 'event', 'change'].includes(r['kind']) ? r['kind'] : 'item'}${r['id']}`;

/** One line of a timeline, worked out once from what the server gave. */
interface Item {
  key: string; id: number; kind: string; glyph: Meaning; agent?: boolean;
  title: string; tail?: string; time: string; overdue?: boolean;
  subject?: string; body?: { text: string; at: boolean; href?: string; path?: string }[]; internal?: boolean;
  by?: string; who?: string; meta?: string[]; via?: { id: number; object: string; name: string };
  link?: (string | number)[]; task?: boolean; done?: boolean;
  label?: string; old?: string; now?: string; stages?: [number, number]; undo?: boolean;
  fresh?: boolean;
  /** A mail thread: every message of one conversation, at the place of its newest. */
  thread?: ThreadView;
  /** Mail that goes later: what it says, to whom, and the way to take it back. */
  later?: Msg;
  /** The record it belongs to is the one the line above it named: said once. */
  again?: boolean;
  /** An event: who is asked to it and the way into its meeting. */
  event?: { url: string | null }; came?: Who[];
  /** A note, call or meeting the person wrote here (or any, for an Admin): changed and deleted from its line. */
  own?: boolean; words?: string;
  /** A task's kind in words, beside the glyph its node draws: a call, an email, a meeting. */
  sort?: string;
  /** Said whole, on as many lines as it takes: a meeting's times are never cut off. */
  whole?: boolean;
  /** A Zoom meeting or a Slack message captured by itself, which its host, its writer or an Admin may take out as not sales; who outside was on it. */
  zoom?: boolean; with?: string; free?: boolean;
  /** A message from Slack: the conversation it was said in, its files (links there), and its own link there. */
  place?: string; files?: { name: string; url?: string }[]; slack?: string;
}

const kinds: [string, string, Meaning, string[]][] = [
  ['note', 'Notes', 'note', ['note']], ['mail', 'Mail', 'mail', ['email']], ['call', 'Calls', 'call', ['call']], ['meeting', 'Meetings', 'event', ['meeting', 'event']],
  ['task', 'Tasks', 'task', ['task']], ['change', 'Changes', 'history', ['change']],
];
const glyphOf: Record<string, Meaning> = { note: 'note', call: 'call', meeting: 'meeting', email: 'mail', chat: 'chat', sms: 'chat', form: 'web', event: 'event', Call: 'call', Email: 'mail', Meeting: 'meeting' };

/**
 * What is next on a record, then what happened, newest first: one rail of round nodes, a
 * glyph a kind. A task is done with one press. More of the past arrives as the end is
 * reached; what someone else does arrives as they do it and slides in.
 *
 *   <app-timeline object="opportunity" [id]="39" [rec]="rec" (next)="coming.set($event)" (changed)="reload()" />
 */
@Component({
  selector: 'app-timeline',
  imports: [State, Agent, Came, Face, FileMark, Glyph, Guests, Late, NotSales, Pop, RouterLink, StageMark, TaskMark, Thread, Tile, Was],
  template: `
    @if (failed(); as text) {
      <app-state m="failed" tone="bad" [line]="text" [small]="true"><button type="button" class="btn sm" (click)="load()"><app-i m="refresh" [s]="16" />Try again</button></app-state>
    } @else if (!past()) {
      <div class="tl-bone" role="status" aria-label="Loading">
        @for (w of [46, 72, 58]; track w) {<span class="tl-i"><span class="skel sq round"></span><span class="skel" [style.width.%]="w"></span></span>}
      </div>
    } @else {
      @if (coming().length || empty() || running().length) {
        <p class="tl-h">Next</p>
        <ol class="tl" aria-label="Next">
          @for (n of running(); track n.id) {
            <li class="tl-i" [class.end]="$last && !coming().length">
              <span class="tl-n"><app-i m="send" /></span>
              <div class="tl-t"><a class="x" routerLink="/sequences"><b>{{ n.sequence }}</b></a>@if (n.next_at) {<time>next step {{ since(n.next_at) }}</time>}</div>
              <div class="tl-m"><span>Stops when they reply</span>@if (may()) {<button type="button" class="undo" (click)="stop(n)">Stop</button>}</div>
            </li>
          }
          @for (i of coming(); track i.key) {
            @if (i.thread; as th) {
              <li class="tl-i th" [class.end]="$last" [class.fresh]="i.fresh"><app-thread [thread]="th" [object]="object()" [id]="id()" [may]="may()" (changed)="load()" (writing)="writing.emit($event)" /></li>
            } @else {
            <li class="tl-i" [class.end]="$last" [class.fresh]="i.fresh" [class.isdone]="i.done" [class.goes]="!!i.later">
              <span class="tl-n"><app-i [m]="i.glyph" /></span>
              @if (i.later; as m) {
                <div class="tl-t"><span class="x"><b>{{ i.title }}</b></span><span class="meta tl-to">{{ i.tail }}</span><time class="tl-goes"><app-i m="date" [s]="14" />{{ i.time }}</time></div>
                <div class="tl-m">
                  @if (m.mail.is_private) {<span class="who"><app-i m="internal" [s]="14" />{{ t('mail.only_you_read', 'Only you read it') }}</span>}
                  @for (f of m.mail.files; track f.id) {<span>{{ f.name }}</span>}
                  @if (m.mail.is_mine && may()) {<button type="button" class="undo" (click)="takeBack(i)"><app-i m="undo" [s]="14" />{{ t('mail.take_back', 'Take back') }}</button>}
                </div>
                <div class="tl-b later"><span class="tl-x" [class.open]="opened().has(i.key)" (click)="open(i.key)">@for (p of linked(m.body); track $index) {@if (p.href) {<a [href]="p.href" target="_blank" rel="noopener noreferrer">{{ p.text }}</a>} @else {{{ p.text }}}}</span></div>
              } @else {
              <div class="tl-t">
                @if (i.task) {
                  @if (may()) {<button type="button" class="tkb" [attr.aria-label]="'Done: ' + i.title" [disabled]="i.done" (click)="complete(i)"><app-task [done]="!!i.done" /></button>}
                }
                <a class="x" [routerLink]="i.link"><b>{{ i.title }}</b></a>
                @if (i.overdue) {<app-late>{{ i.time }}</app-late>} @else {<time>{{ i.time }}</time>}
              </div>
              @if (i.who || (i.via && !i.again) || i.meta?.length || i.event || i.sort) {
                <div class="tl-m">
                  @if (i.sort) {<span class="tl-k">{{ i.sort }}</span>}
                  @if (!i.again && i.via; as v) {<a class="via" [routerLink]="['/o', v.object, v.id]"><app-tile [object]="v.object" size="xs" />{{ v.name }}</a>}
                  @if (i.who) {<span class="who"><app-face [name]="i.who" size="sm" />{{ i.who }}</span>}
                  @for (m of i.meta; track m) {<span>{{ m }}</span>}
                  @if (i.event; as ev) {<app-guests [event]="i.id" [url]="ev.url" />}
                </div>
              }
              }
            </li>
            }
          } @empty {
            @if (!running().length) {<li class="tl-none"><span class="nonext">No next step</span></li>}
          }
        </ol>
      }
      @if (offers().length) {
        <ul class="tl of" aria-label="Not contacts yet">
          @for (o of offers(); track o.id) {
            <li class="tl-i end">
              <span class="tl-n plain"><app-face [name]="made().has(o.id) ? (o.name || o.address) : null" size="sm" /></span>
              <div class="tl-t"><span class="x"><b>{{ o.name || o.address }}</b></span>
                @if (made().get(o.id); as contact) {<a class="of-made" [routerLink]="['/o', 'contact', contact]"><app-i m="done" [s]="14" [b]="true" />Contact made</a>}
                @else if (mayAdd()) {<button type="button" class="btn sm" (click)="take(o)"><app-i m="add" [s]="16" />Add contact</button><button type="button" class="btn quiet sm icon" [attr.aria-label]="'Not a contact: ' + (o.name || o.address)" title="Not a contact" (click)="wave(o)"><app-i m="close" [s]="14" [b]="true" /></button>}
              </div>
              <div class="tl-m"><span>{{ t('timeline.offer_wrote', 'Wrote {when} · {address}', { when: since(o.seen_at), address: o.address }) }}</span></div>
            </li>
          }
        </ul>
      }
      <div class="tl-h"><span>Earlier</span>
        <!-- Filters, not ways to add: the funnel heads them, and the kind shown says its name with the cross that shows everything again. -->
        <span class="tl-f" role="group" [attr.aria-label]="t('timeline.show_only', 'Show only')">
          <app-i m="filters" [s]="14" class="tl-fg" [title]="t('timeline.show_only', 'Show only')" />
          <!-- An account's timeline is its people's and its deals' too, each line naming where it came from; this shows the account's own. -->
          @if (object() === 'account') {<button type="button" class="tl-own" [class.on]="own()" [attr.aria-pressed]="own()" (click)="ownOnly()"><app-i m="company" [s]="16" /><span>{{ t('timeline.own', 'This account only') }}</span>@if (own()) {<app-i m="remove" [s]="12" [b]="true" />}</button>}
          @for (k of kinds; track k[0]) {
            <button type="button" [class.on]="only() === k[0]" [attr.aria-pressed]="only() === k[0]" (click)="filter(k[0])"><app-i [m]="k[2]" [s]="16" /><span>{{ k[1] }}</span>@if (only() === k[0]) {<app-i m="remove" [s]="12" [b]="true" />}</button>
          }
        </span>
      </div>
      <ol class="tl" aria-label="Earlier">
        @for (i of past(); track i.key) {
          @if (i.thread; as th) {
            <li class="tl-i th" [class.end]="$last" [class.fresh]="i.fresh"><app-thread [thread]="th" [object]="object()" [id]="id()" [may]="may()" (changed)="load()" (writing)="writing.emit($event)" /></li>
          } @else {
          @if (i.kind === 'made' && opening(); as c) {
            <li class="tl-i tl-msg"><span class="tl-n plain"><app-face [name]="c.who" size="sm" /></span><div class="msg-b"><div class="msg-h"><b>{{ c.who }}</b><time>{{ i.time }}</time></div><p>{{ c.text }}</p></div></li>
          }
          <li class="tl-i" [class.end]="$last" [class.fresh]="i.fresh" [class.chg]="i.kind === 'change'">
            @if (i.agent) {<span class="tl-n plain"><app-agent /></span>} @else {<span class="tl-n"><app-i [m]="i.glyph" /></span>}
            <div class="tl-t">
              @if (i.task) {<app-task [done]="true" />}
              <span class="x" [class.whole]="i.whole">
                @if (i.stages; as st) {
                  <span class="stagechange"><span class="stage"><app-stage [n]="api.dashes(st[0])" />{{ i.old }}</span><app-i m="then" [s]="12" [b]="true" /><span class="stage"><app-stage [n]="api.dashes(st[1])" /><b>{{ i.now }}</b></span></span>
                } @else if (i.label) {
                  <span class="meta">{{ i.label }}</span>@if (i.old != null) {<app-was [old]="i.old">{{ i.now }}</app-was>} @else {<b>{{ i.now }}</b>}
                } @else if (i.link) {
                  <a [routerLink]="i.link"><b>{{ i.title }}</b></a>
                } @else {
                  <b>{{ i.title }}</b>@if (i.tail) {, {{ i.tail }}}@if (i.place) {&ngsp;<span class="meta">{{ t('timeline.in_channel', 'in {channel}', { channel: i.place }) }}</span>}
                }
              </span>
              <time>{{ i.time }}</time>
              @if (i.own && editing() !== i.key) {<button type="button" class="tl-more" #im aria-haspopup="menu" [attr.aria-label]="t('timeline.edit_or_delete', 'Edit or delete')" (click)="acting.set(i); itemMenu.toggle(im)"><app-i m="more" [s]="16" /></button>}
              @else if (i.zoom) {<button type="button" class="tl-more" #zm aria-haspopup="menu" [attr.aria-label]="t('capture.not_sales', 'Not sales')" [title]="t('capture.not_sales', 'Not sales')" (click)="unselling.set(i); zns.open(zm)"><app-i m="more" [s]="16" /></button>}
            </div>
            @if (i.by || (i.via && !i.again) || i.undo || i.event || i.came || i.sort || i.files?.length || i.slack) {
              <div class="tl-m">
                @if (i.sort) {<span class="tl-k">{{ i.sort }}</span>}
                @if (!i.again && i.via; as v) {<a class="via" [routerLink]="['/o', v.object, v.id]"><app-tile [object]="v.object" size="xs" />{{ v.name }}</a>}
                @if (i.by) {<span>{{ i.by }}</span>}
                @for (f of i.files; track $index) {@if (f.url) {<a class="tl-out" [href]="f.url" target="_blank" rel="noopener noreferrer"><app-file [name]="f.name" />{{ f.name }}<app-i m="out" [s]="12" /></a>} @else {<span class="tl-out"><app-file [name]="f.name" />{{ f.name }}</span>}}
                @if (i.slack) {<a class="tl-out" [href]="i.slack" target="_blank" rel="noopener noreferrer"><app-i m="out" [s]="14" />{{ t('timeline.open_slack', 'Open in Slack') }}</a>}
                @if (i.event; as ev) {<app-guests [event]="i.id" [url]="ev.url" [past]="true" />}
                @if (i.came; as who) {<app-came [who]="who" [item]="i.id" (changed)="load(true)" />}
                @if (i.undo && may()) {<button type="button" class="undo" (click)="undo(i)"><app-i m="undo" [s]="14" />Undo</button>}
              </div>
            }
            @if (editing() === i.key) {
              <form class="tl-ed" [attr.aria-label]="t('timeline.edit_words', 'Change what it says')" (submit)="$event.preventDefault(); saveWords(i, box.value)" (keydown.escape)="$event.stopPropagation(); stopEditing()">
                <textarea #box rows="3" [attr.aria-label]="t('timeline.words', 'What it says')" [value]="i.words ?? ''" (keydown.meta.enter)="saveWords(i, box.value)" (keydown.control.enter)="saveWords(i, box.value)"></textarea>
                <div class="pop-f"><button type="button" class="btn quiet sm" (click)="stopEditing()">{{ t('common.cancel', 'Cancel') }}</button><button class="btn primary sm" [disabled]="i.kind === 'note' && !box.value.trim()">{{ t('common.save', 'Save') }}</button></div>
              </form>
            } @else if (i.body || i.subject) {
              <div class="tl-b" [class.inote]="i.internal">
                @if (i.internal) {<app-i m="internal" [s]="14" />}
                @if (i.subject) {<span class="s">{{ i.subject }}</span>}
                <span class="tl-x" [class.open]="opened().has(i.key)" (click)="open(i.key)">@for (p of i.body; track $index) {@if (p.at) {<span class="at">{{ p.text }}</span>} @else if (p.path) {<a [routerLink]="p.path">{{ p.text }}</a>} @else if (p.href) {<a [href]="p.href" target="_blank" rel="noopener noreferrer">{{ p.text }}</a>} @else {{{ p.text }}}}</span>
              </div>
            }
          </li>
          }
        } @empty {
          <li class="tl-none meta">Nothing here yet</li>
        }
      </ol>
      <div #end class="tl-end">@if (more()) {<span class="dots" role="status" aria-label="Loading more"><i></i><i></i><i></i></span>}</div>
      <app-not-sales #zns [address]="unselling()?.with ?? ''" [free]="!!unselling()?.free" (chose)="notSales($event)" />
      <app-pop #itemMenu role="menu" align="right">
        <button type="button" role="menuitem" (click)="itemMenu.close(); startEditing(acting()!)"><app-i m="edit" [s]="18" />{{ t('common.edit', 'Edit') }}</button>
        <hr />
        <button type="button" role="menuitem" (click)="itemMenu.close(); remove(acting()!)"><app-i m="delete" [s]="18" />{{ t('common.delete', 'Delete') }}</button>
      </app-pop>
    }
  `,
})
export class TimelineOf {
  readonly object = input.required<string>();
  readonly id = input.required<number>();
  /** The record, for when it was made and by whom. */
  readonly rec = input.required<Rec>();
  /** The person may write on it: a task is done here, a change taken back. */
  readonly may = input(false);
  /** Where a conversation starts: what the customer wrote, in its place in time. */
  readonly opening = input<{ who: string; text: string }>();
  /** A case's notes are internal: customers never see them. */
  readonly internal = input(false);
  /** The record's path already asks for its next step, where it hangs: Next does not say it is missing as well. */
  readonly asked = input(false);
  /** What is coming, as the server gave it: the page's filled button is picked from it. */
  readonly next = output<Rec[]>();
  /** The fields an agent changed, among the changes shown. */
  readonly agent = output<Set<string>>();
  /** A reply is being written in a thread here, or no longer. */
  readonly writing = output<boolean>();
  /** Something here changed the record or its tasks. */
  readonly changed = output<Rec | void>();
  /** The contacts the record's mail is with, most written to first. */
  readonly talking = output<Talking[]>();
  /** Whoever wrote last in a thread that waits for the person's answer; nobody when none does. */
  readonly owed = output<string | undefined>();
  private readonly threads = viewChildren(Thread);
  protected readonly t = t;
  protected readonly api = inject(Api);
  private readonly records = inject(RecordApi);
  private readonly mail = inject(MailApi);
  private readonly sales = inject(SalesApi);
  private readonly toasts = inject(Toasts);
  protected readonly kinds = kinds;
  protected readonly since = since;
  protected readonly linked = linked;
  /** Senders nobody knows at this account's domain, each offered as a contact. */
  protected readonly offers = signal<Offer[]>([]);
  protected readonly made = signal(new Map<number, number>());
  protected readonly mayAdd = computed(() => !!this.api.object('contact')?.may.create);
  /** The sequences a lead or contact is in now. */
  protected readonly running = signal<Enrolment[]>([]);
  /** The past as the server gave it, newest first: threads are made of it each time it grows. */
  private recs: Rec[] = [];
  private readonly end = viewChild<ElementRef<HTMLElement>>('end');

  protected readonly coming = signal<Item[]>([]);
  protected readonly past = signal<Item[] | undefined>(undefined);
  protected readonly failed = signal('');
  protected readonly only = signal('');
  protected readonly more = signal(false);
  protected readonly opened = signal(new Set<string>());
  private after = '';
  private loads = 0;
  /** The person's own signature, read once a record has mail: it is left off their messages here. */
  private signature: string | undefined;
  /** An open record with stages and nothing coming says so, in amber. */
  protected readonly empty = computed(() => !this.only() && this.may() && !this.asked() && this.rec()['next_step'] === null && !this.api.closed(this.object(), this.rec()));

  constructor() {
    effect(() => {
      this.object(); this.id();
      untracked(() => {
        this.past.set(undefined);
        this.coming.set([]);
        this.only.set(''); this.own.set(false);
        this.offers.set([]); this.made.set(new Map()); this.running.set([]);
        this.load();
      });
    });
    // What anyone writes or does on it arrives as they do: the first page is read again and what is new slides in.
    const live = again(() => this.load(true));
    const stop = this.api.onChange((object, id) => {
      if (object !== '*' && object !== 'activity' && object !== 'task' && object !== 'event' && object !== 'sequence' && !(object === this.object() && (!id || id === this.id()))) return;
      live();
    });
    effect(onCleanup => onCleanup(stop));
    // A reply taken back opens again in its thread, as it was written; put back to go, it closes.
    effect(() => {
      const r = this.mail.retaken(), th = r?.reply ? this.threads().find(th => th.thread().items.some(m => m.id === r.reply)) : undefined;
      if (th) untracked(() => { th.reopen(r!.reply, r!.open); this.mail.retaken.set(undefined); });
    });
    effect(onCleanup => {
      const end = this.end()?.nativeElement;
      if (!end) return;
      const seen = new IntersectionObserver(([e]) => e.isIntersecting && this.older(), { rootMargin: '400px' });
      seen.observe(end);
      onCleanup(() => seen.disconnect());
    });
  }

  private wanted() { return kinds.find(k => k[0] === this.only())?.[3] ?? []; }

  /** Reads the first page. A live read keeps the pages already here and marks what is new. */
  async load(live = false) {
    const mine = ++this.loads;
    this.failed.set('');
    try {
      const t = await this.records.timeline(this.object(), this.id(), this.wanted(), '', this.own());
      if (mine !== this.loads) return;
      const was = new Set(this.coming().map(i => i.key)), had = new Set(this.recs.map(keyOf)), keys = new Set(t.past.map(keyOf)), again = live && !!this.past();
      if (again) {
        // What was read before is kept only beyond this page's end: inside it, what the server no longer has is gone.
        const edge = t.after ? ((t.past.at(-1)?.['at'] as string | undefined) ?? '') : undefined;
        this.recs = edge === undefined ? t.past : [...t.past, ...this.recs.filter(r => !keys.has(keyOf(r)) && r['at'] <= edge)];
      } else {
        this.after = t.after ?? '';
        this.recs = t.past;
      }
      if (this.signature === undefined && this.recs.some(r => r['mail'])) this.signature = (await this.mail.signature().catch(() => '')).trim();
      if (mine !== this.loads) return;
      // Mail that goes later takes its place in time among what is next.
      const at = (r: Rec) => String(r['start_at'] ?? r['mail']?.send_at ?? r['due_date'] ?? '9'), coming = [...t.next];
      for (const r of this.recs.filter(waits)) coming.splice(coming.filter(x => at(x) <= at(r)).length, 0, r);
      this.place(this.build(again ? had : undefined), coming.map(r => this.view(r, true)).map(i => ({ ...i, fresh: again && !was.has(i.key) })));
      this.talking.emit(this.with());
      this.beside();
      this.next.emit(t.next);
      this.agent.emit(new Set(t.past.filter(r => r['kind'] === 'change' && r['through']).map(r => r['field'] as string)));
    } catch (e) {
      if (mine === this.loads && !this.past()) this.failed.set(refusal(e).lines[0].text);
    }
  }

  private async older() {
    if (!this.after || this.more()) return;
    const mine = this.loads;
    this.more.set(true);
    try {
      const t = await this.records.timeline(this.object(), this.id(), this.wanted(), this.after, this.own());
      if (mine !== this.loads) return;
      this.after = t.after ?? '';
      this.recs = [...this.recs, ...t.past];
      this.place(this.build());
    } finally {
      this.more.set(false);
    }
  }

  /** A thread that waits for the person's answer stands first under Next, as the thing to do; everything else that was said is the past. */
  private place(lines: Item[], next = this.coming().filter(i => !i.thread)) {
    const due = lines.filter(i => i.thread && owed(i.thread));
    this.coming.set(this.once([...due, ...next]));
    this.past.set(this.ended(lines.filter(i => !due.includes(i))));
    this.owed.emit(due[0]?.thread!.items.at(-1)!.who);
  }

  /** The reply to whoever is owed one opens in their thread. */
  answer() { this.threads().find(th => owed(th.thread()))?.answer(); }

  /** The lines of the past: each thread's mails gathered where its newest stands, everything else a line of its own. */
  private build(had?: Set<string>): Item[] {
    const out: Item[] = [], threads = new Map<number, Item>(), going = new Set(this.recs.filter(waits).map(r => r['conversation_id'] as number));
    for (const r of this.recs) {
      const fresh = !!had && !had.has(keyOf(r));
      if (waits(r)) continue;
      if (r['kind'] !== 'email' || !r['mail']) { out.push({ ...this.view(r, false), fresh }); continue; }
      const conversation = r['conversation_id'] as number;
      let line = threads.get(conversation);
      if (!line) {
        line = { key: `thread${conversation}`, id: conversation, kind: 'email', glyph: 'mail', title: '', time: moment(r['at']),
          thread: { conversation, subject: r['subject'] ?? '', items: [], reason: r['reason'] ?? '', via: r['via'] && { ...r['via'], name: called(r['via'].name) }, time: moment(r['at']), going: going.has(conversation) } };
        threads.set(conversation, line);
        out.push(line);
      }
      line.thread!.items.unshift(this.msg(r, fresh));
      line.fresh ||= fresh;
    }
    return this.once(out);
  }

  /**
   * A record a run of lines belongs to is named on the first of them, and again only when it
   * changes: on an account's, a line of its own after another record's run names the account,
   * so it is never read as a part of that run.
   */
  private once(items: Item[]): Item[] {
    const self = this.object() === 'account' ? { id: this.id(), object: 'account', name: String(this.rec()['name'] ?? '') } : undefined;
    const out = items.map((i, n) => (!i.via && self && items[n - 1]?.via ? { ...i, via: self } : i));
    return out.map((i, n) => ({ ...i, again: !!i.via && out[n - 1]?.via?.id === i.via.id }));
  }

  /** Whom the record's mail is with: each contact once, by how many of its mails they are on. */
  private with(): Talking[] {
    const found = new Map<number, Talking>();
    for (const r of this.recs) {
      const mail = r['mail'] as Mail | undefined;
      for (const w of mail ? new Map([...(mail.from ? [mail.from] : []), ...mail.to, ...mail.cc].map(w => [w.contact_id, w])).values() : []) {
        if (w.contact_id) found.set(w.contact_id, { id: w.contact_id, name: w.name, mails: (found.get(w.contact_id)?.mails ?? 0) + 1 });
      }
    }
    return [...found.values()].sort((a, b) => b.mails - a.mails);
  }

  private msg(r: Rec, fresh: boolean): Msg {
    const mail = r['mail'] as Mail, out = r['direction'] === 'out', me = this.api.me(), from = mail.from?.name || mail.from?.address || '';
    const mine = out && (r['created_by'] === me?.id || mail.from?.user_id === me?.id), ours = (r['created_by.name'] as string | null) ?? from;
    // A message is only what it added: under the person's own, their signature is not said again each time.
    const said = String(r['body'] ?? '').trimEnd(), body = mine && this.signature && said.endsWith(this.signature) ? said.slice(0, -this.signature.length).trimEnd() : said;
    return { id: r['id'], out, who: mine ? you() : out ? ours : from || 'Someone', face: mine ? me!.name : out ? ours : from, at: r['at'], time: moment(r['at']), body, url: r['url'] ?? undefined, mail, fresh };
  }

  /** What stands beside the past: on an account, senders nobody knows yet; on a person, the sequences they are in. */
  private async beside() {
    const object = this.object(), id = this.id();
    if (object === 'account') this.offers.set((await this.mail.offers().catch(() => [])).filter(o => o.account_id === id || this.made().has(o.id)));
    if (object === 'lead' || object === 'contact') this.running.set((await this.mail.enrolments(object, id).catch(() => [])).filter(n => n.state === 'active'));
  }

  protected async take(o: Offer) {
    try {
      const got = await this.mail.answerOffer(o.id, true);
      this.made.update(m => new Map(m).set(o.id, got.contact_id));
      this.changed.emit();
    } catch (e) {
      this.toasts.show(refusal(e).lines.map(l => l.text).join(' '));
    }
  }
  protected async wave(o: Offer) {
    this.offers.update(all => all.filter(x => x.id !== o.id));
    await this.mail.answerOffer(o.id, false).catch(() => undefined);
  }
  protected async stop(n: Enrolment) {
    try {
      await this.mail.stop(n.id);
      this.running.update(all => all.filter(x => x.id !== n.id));
      this.toasts.show(`Taken out of ${n.sequence}`);
    } catch (e) {
      this.toasts.show(refusal(e).lines.map(l => l.text).join(' '));
    }
  }

  /** The past ends with the record being made. */
  private ended(items: Item[]): Item[] {
    const r = this.rec(), by = this.who(r['created_by.name'], r['created_by']);
    if (this.after || (this.only() && this.only() !== 'change') || !r['created_at']) return items;
    return [...items, { key: 'made', id: 0, kind: 'made', glyph: 'add', title: 'Created', time: moment(r['created_at']), by: by && !this.api.cat()?.alone ? by : undefined }];
  }

  protected filter(kind: string) {
    this.only.update(k => (k === kind ? '' : kind));
    this.past.set(undefined);
    this.load();
  }
  /** An account's own lines only, or again with its people's and its deals'. */
  protected readonly own = signal(false);
  protected ownOnly() {
    this.own.update(o => !o);
    this.past.set(undefined);
    this.load();
  }

  protected open(key: string) { this.opened.update(s => new Set(s).add(key)); }

  private said(f: Field | undefined, v: any, name?: string): string {
    if (v == null || v === '') return 'empty';
    if (name) return name;
    if (!f) return String(v);
    const kind = this.api.kind(f);
    if (kind === 'currency') return this.api.money(+v);
    if (kind === 'date' || kind === 'datetime') return when(String(v));
    if (kind === 'checkbox') return v === '1' || v === 1 || v === true ? 'Yes' : 'No';
    if (kind === 'percent') return `${v}%`;
    return f.values?.find(x => x.value === v)?.label ?? String(v);
  }

  /** Who did it, as a timeline says it: the person reading is "You" on every line, whatever the line is. */
  private who(name: string | null, id: number | null) { return id != null && id === this.api.me()?.id ? you() : (name ?? ''); }

  private view(r: Rec, next: boolean): Item {
    const alone = !!this.api.cat()?.alone, here = this.id();
    if (waits(r)) {
      const m = this.msg(r, false), to = m.mail.to.map(w => w.name || w.address);
      return { key: keyOf(r), id: r['id'], kind: 'later', glyph: 'send', title: r['subject'] || t('mail.no_subject', 'No subject'), tail: to.length ? t('mail.to', 'to {who}', { who: to[0] }) : '', time: t('mail.goes', 'Goes {when}', { when: dayTime(m.mail.send_at!, true) }), later: m };
    }
    const about = r['what_id'] != null && r['what_id'] !== here && this.api.object(r['what_id.object']) ? { id: r['what_id'], object: r['what_id.object'], name: called(r['what_id.name']) } : undefined;
    if (r['kind'] === 'task') {
      const whom = r['who_id'] != null && r['who_id'] !== here ? String(r['who_id.name'] ?? '') : '', who = whom && !String(r['subject']).includes(whom.split(' ')[0]) ? whom : undefined;
      const sort = glyphOf[r['type']] ? (this.api.field('task', 'type')?.values?.find(v => v.value === r['type'])?.label ?? r['type']) : undefined;
      return { key: `task${r['id']}`, id: r['id'], kind: 'task', glyph: glyphOf[r['type']] ?? 'task', task: true, title: r['subject'], link: ['/o', 'task', r['id']], via: about, who: next ? who : undefined, sort,
        time: next ? when(r['due_date']) : moment(r['at']), overdue: !!r['overdue'], by: next || alone ? undefined : this.who(r['owner_id.name'], r['owner_id']) };
    }
    if (r['kind'] === 'event') {
      const minutes = (new Date(r['end_at']).getTime() - new Date(r['start_at']).getTime()) / 60_000;
      return { key: `event${r['id']}`, id: r['id'], kind: 'event', glyph: 'event', title: r['subject'], link: ['/o', 'event', r['id']], via: about, who: next && r['who_id'] !== here ? r['who_id.name'] : undefined,
        time: next ? dayTime(r['start_at']) : `${dayTime(r['start_at'])} · ${span(minutes)}`, meta: next ? [span(minutes), ...(r['location'] ? [r['location']] : [])] : undefined, event: { url: r['meeting_url'] ?? null } };
    }
    if (r['kind'] === 'change' && r['event'] === 'meeting') {
      // A meeting booked on a page, moved or cancelled: its time before, the page's name, and its time after.
      const [at, ...page] = String(r['old_value']).split(' '), to = r['new_value'] as string | null, by = this.who(r['changed_by.name'], r['changed_by']);
      return { key: `change${r['id']}`, id: r['id'], kind: 'change', time: moment(r['at']), glyph: 'event', title: page.join(' '), whole: true,
        label: to ? t('timeline.meeting_moved', '{page} moved', { page: page.join(' ') }) : t('timeline.meeting_cancelled', '{page} cancelled', { page: page.join(' ') }),
        old: to ? dayTime(at) : undefined, now: dayTime(to ?? at), by: r['changed_by'] != null ? by : t('timeline.by_booker', 'By the customer, from their booking link') };
    }
    if (r['kind'] === 'change') {
      const f = this.api.field(this.object(), r['field']), stage = f?.type === 'stage', path = stage && this.api.isPath(this.api.pipeline(this.object()));
      const through = r['through'] as string | null, by = this.who(r['changed_by.name'], r['changed_by']);
      const answer = r['event'] === 'approval';
      const word = r['event'] === 'changed' ? (f?.label ?? r['label'] ?? 'Changed') : answer ? (r['old_value'] === 'approved' ? 'Approved' : 'Declined') : r['event'].charAt(0).toUpperCase() + r['event'].slice(1);
      return { key: `change${r['id']}`, id: r['id'], kind: 'change', agent: !!through, time: moment(r['at']), title: word, undo: !!r['can_undo'],
        glyph: stage ? glyphFor(this.object()) : r['field']?.startsWith('owner') ? 'owner' : f && this.api.kind(f).startsWith('date') ? 'date' : r['event'] === 'changed' ? 'edit' : answer ? 'ask' : r['event'] === 'deleted' ? 'delete' : r['event'] === 'merged' ? 'merge' : 'undo',
        stages: path && r['old_value'] != null && r['new_value'] != null ? [+r['old_value'], +r['new_value']] : undefined,
        label: word, old: r['event'] === 'changed' ? this.said(f, r['old_value'], r['old_value.name']) : undefined, now: r['event'] === 'changed' ? this.said(f, r['new_value'], r['new_value.name']) : answer && r['new_value'] ? `“${r['new_value']}”` : '',
        by: through ? `${by || 'Someone'}, through ${through}` : alone ? undefined : by || undefined };
    }
    // What was said: a note, a call, a meeting, and what arrives through a channel.
    const author = this.who(r['created_by.name'], r['created_by']), names = (r['mentions'] as { name: string }[] | null ?? []).map(m => '@' + m.name);
    const split = names.length ? new RegExp(`(${names.map(n => n.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')).join('|')})`) : undefined;
    // An address in what was said is a link: one to a page of this CRM opens here, any other in a tab of its own.
    const ours = globalThis.location?.origin + '/';
    const body = r['body'] ? (split ? String(r['body']).split(split) : [String(r['body'])]).filter(Boolean)
      .flatMap(text => (names.includes(text) ? [{ text, at: true }] : linked(text).flatMap(p => {
        const path = p.href?.startsWith(ours) ? p.href.slice(ours.length - 1) : undefined;
        // A line that names an address elsewhere ("Website: https://…") keeps the address in sight; one of this CRM's pages goes by its name.
        return p.href && !path && p.text !== p.href ? [{ text: p.text + ': ', at: false }, { text: p.href, at: false, href: p.href }] : [{ text: p.text, at: false, href: p.href, path }];
      }))) : undefined;
    const length = r['duration_seconds'] ? span(r['duration_seconds'] / 60) : '';
    const named = r['kind'] !== 'note' && r['subject'];
    const own = this.may() && ['note', 'call', 'meeting'].includes(r['kind']) && r['created_by'] != null && (r['created_by'] === this.api.me()?.id || !!this.api.me()?.is_admin);
    // A meeting Zoom gave, not one logged here: its host or an Admin may say it isn't sales.
    const came = (r['attended'] as Who[] | null) ?? undefined, outside = came?.find(w => !w.user_id && w.address.includes('@'));
    const zoom = r['kind'] === 'meeting' && r['created_by'] == null && !!came && this.may() && (!!this.api.me()?.is_admin || came.some(w => w.user_id === this.api.me()?.id));
    if (r['kind'] === 'chat') {
      // A message from Slack: who wrote it, where, its words and files, and the way to it there. One that arrived may be taken out as not sales by an Admin or its writer.
      const from = r['from'] as Who | undefined, mine = !!from?.user_id && from.user_id === this.api.me()?.id;
      return { key: `item${r['id']}`, id: r['id'], kind: 'chat', glyph: 'chat', agent: false, title: mine ? you() : from?.name || from?.address || t('timeline.someone', 'Someone'), place: r['subject'] || undefined,
        time: moment(r['at']), body, files: (r['attached'] as { name: string; url?: string }[] | null) ?? [], slack: r['url'] ?? undefined, via: r['via'] && { ...r['via'], name: called(r['via'].name) },
        zoom: r['created_by'] == null && this.may() && (!!this.api.me()?.is_admin || mine), with: from && !from.user_id && from.address.includes('@') ? from.address : undefined, free: from?.free };
    }
    return { key: `item${r['id']}`, id: r['id'], kind: r['kind'], glyph: glyphOf[r['kind']] ?? 'note', agent: false, came: r['attended'], own, zoom, with: outside?.address, free: outside?.free, words: String(r['body'] ?? ''), via: r['via'] && { ...r['via'], name: called(r['via'].name) }, body, internal: r['kind'] === 'note' && (this.internal() || r['via']?.object === 'case'),
      title: named ? r['subject'] : author || 'Someone', tail: r['outcome'] ? String(r['outcome']).toLowerCase() : undefined, subject: r['kind'] === 'note' ? r['subject'] : undefined,
      time: length ? `${when(r['at'])} · ${length}` : moment(r['at']), by: r['through'] && author ? `${author}, through ${r['through']}` : named && author && !alone ? author : undefined };
  }

  /** One press: the tick draws, the task is done, and what is next moves on. */
  protected async complete(i: Item) {
    this.coming.update(all => all.map(x => (x.key === i.key ? { ...x, done: true } : x)));
    try {
      await this.sales.complete(i.id);
      setTimeout(() => { this.load(true); this.changed.emit(); }, 450);
    } catch (e) {
      this.coming.update(all => all.map(x => (x.key === i.key ? { ...x, done: false } : x)));
      this.toasts.show(refusal(e).lines.map(l => l.text).join(' '));
    }
  }

  /**
   * Mail that has not gone is taken back: it leaves Next, nothing is sent, and it is in its
   * composer again as it was written, with no time. A reply opens again in its thread here; a
   * new message in the composer of the record it was written on. Undo puts it back to go then.
   */
  protected async takeBack(i: Item) {
    const m = i.later!, at = m.mail.send_at!;
    try {
      const d = await this.mail.takeBack(i.id), here = d.reply_to ? this.id() : d.record_id;
      this.mail.giveBack(d, [...m.mail.to, ...m.mail.cc].filter(w => w.name).map(w => [w.address, w.name] as [string, string]), here, at);
      await this.load(true);
      // A phone's composer is a sheet over the page, where a toast's Undo cannot be reached: there it says it, and puts it back, itself.
      if (!matchMedia('(max-width: 639.98px)').matches) this.toasts.show(t('mail.taken_back', 'Taken back'), { undo: () => this.mail.sendAgain(d, at, here).then(() => this.load(true), e => this.toasts.show(refusal(e).lines.map(l => l.text).join(' '))) });
    } catch (e) {
      this.toasts.show(refusal(e).lines.map(l => l.text).join(' '));
    }
  }

  // ---- A note, call or meeting of the person's own: its words changed where they stand, or it deleted into the Recycle Bin, with Undo.
  protected readonly acting = signal<Item | undefined>(undefined);
  protected readonly editing = signal('');
  protected startEditing(i: Item) {
    this.editing.set(i.key);
    this.writing.emit(true);
    setTimeout(() => document.querySelector<HTMLTextAreaElement>('.tl-ed textarea')?.focus());
  }
  protected stopEditing() {
    this.editing.set('');
    this.writing.emit(false);
  }
  protected async saveWords(i: Item, words: string) {
    if (i.kind === 'note' && !words.trim()) return;
    try {
      await this.records.changeActivity(i.id, { body: words });
      this.stopEditing();
      this.load(true);
    } catch (e) {
      this.toasts.show(refusal(e).lines.map(l => l.text).join(' '));
    }
  }
  protected async remove(i: Item) {
    const was = this.past();
    this.past.update(all => all?.filter(x => x.key !== i.key));
    try {
      await this.records.deleteActivity(i.id);
      const said = { note: t('timeline.deleted_note', 'Deleted the note. It’s in the Recycle Bin.'), call: t('timeline.deleted_call', 'Deleted the call. It’s in the Recycle Bin.') } as Record<string, string>;
      this.toasts.show(said[i.kind] ?? t('timeline.deleted_meeting', 'Deleted the meeting. It’s in the Recycle Bin.'), {
        undo: async () => {
          try { await this.records.restoreActivity(i.id); } catch (e) { this.toasts.show(refusal(e).lines.map(l => l.text).join(' ')); }
          this.load(true);
        },
      });
      this.changed.emit();
    } catch (e) {
      this.past.set(was);
      this.toasts.show(refusal(e).lines.map(l => l.text).join(' '));
    }
  }

  /** A Zoom meeting taken out as not sales: gone for good, and its guest never captured again when that was asked. */
  protected readonly unselling = signal<Item | undefined>(undefined);
  protected async notSales(never: Never) {
    const i = this.unselling();
    if (!i) return;
    this.past.update(all => all?.filter(x => x.key !== i.key));
    try {
      await this.mail.notSales(i.id, never);
      this.toasts.show(goneSaid(never, i.with ?? ''));
    } catch (e) {
      this.toasts.show(refusal(e).lines.map(l => l.text).join(' '));
    }
    this.load(true);
  }

  protected async undo(i: Item) {
    try {
      this.changed.emit(await this.records.undo(this.object(), this.id(), i.id));
      this.load(true);
    } catch (e) {
      this.toasts.show(refusal(e).lines.map(l => l.text).join(' '));
    }
  }
}
