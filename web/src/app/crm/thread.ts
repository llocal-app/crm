import { Component, ElementRef, ViewEncapsulation, computed, effect, inject, input, output, resource, signal, viewChild } from '@angular/core';
import { Api, refusal } from '../base/api';
import { Attendee, SalesApi } from '../sales-api';
import { Mail, MailApi, Never, Who, size } from '../mail-api';
import { NotSales, goneSaid } from './capture';
import { t } from '../base/i18n';
import { linked, unlinked } from '../base/talk/linked';
import { Toasts, quote } from '../ui';
import { first as firstOf, span, when } from '../base/format';
import { MailComposer, ReplyTo } from './mail';
import { Count, Face, FileMark, Glyph, Info, Late, Tile } from '../base/marks/marks';
import { RouterLink } from '@angular/router';
import { Pop } from '../base/marks/pop';

/** One mail of a thread, as the timeline worked it out from what the server gave. */
export interface Msg { id: number; out: boolean; who: string; face: string; at: string; time: string; body: string; url?: string; mail: Mail; fresh?: boolean }
/** A thread on a record: its mails oldest first, and why it is on this record. */
export interface ThreadView { conversation: number; subject: string; items: Msg[]; reason: string; via?: { id: number; object: string; name: string }; time: string; /** An answer of ours is written and goes later. */ going?: boolean }

/** They wrote last, not long ago, in a conversation the person is part of, and no answer of ours waits to go: answering them is what is owed. */
export const owed = (t: ThreadView) => { const last = t.items.at(-1); return !!last && !last.out && !t.going && t.items.some(m => m.mail.is_mine) && Date.now() - Date.parse(last.at) < 14 * 86_400_000; };

/**
 * A mail thread on a record's timeline, read as a thread: who wrote, when, and only what each
 * message added. The newest is whole and the ones before it a line each, opened by a press.
 * Under a mail of ours stands whether it went (one that goes later waits under Next, not here);
 * a reply starts from any message and stays in the thread. A thread only its owner reads says so with the lock.
 *
 *   <app-thread [thread]="t" object="opportunity" [id]="39" [may]="true" (changed)="load(true)" />
 */
@Component({
  selector: 'app-thread',
  styleUrl: './mail.css',
  encapsulation: ViewEncapsulation.None,
  imports: [Count, Face, FileMark, Glyph, Info, Late, MailComposer, NotSales, Pop, RouterLink, Tile],
  template: `
    @let t = thread();
    @if (yours()) {<span class="tl-n plain"><app-face [name]="api.me()!.name" [yours]="true" /></span>} @else {<span class="tl-n"><app-i m="mail" /></span>}
    <div class="tl-t th-h">
      <button type="button" class="x th-subj" [attr.aria-expanded]="all()" [attr.aria-label]="(all() ? 'Fold ' : 'Open all of ') + (t.subject || 'this thread')" (click)="all.set(!all())"><b>{{ t.subject || 'No subject' }}</b></button>
      @if (t.items.length > 1) {<app-count [n]="t.items.length" [title]="t.items.length + ' messages'" />}
      @if (object() === 'account' && t.via; as v) {<a class="via" [routerLink]="['/o', v.object, v.id]"><app-tile [object]="v.object" size="xs" />{{ v.name }}</a>}
      @if (yours()) {<span class="th-turn">{{ yourTurn() }}</span>}
      @if (isPrivate() && !api.cat()?.alone) {
        @if (mine()) {<button type="button" class="th-priv" aria-pressed="true" aria-label="Share with the team" title="Only you read this thread. Press to share it with the team" (click)="setPrivate(false)"><app-i m="internal" [s]="14" />{{ onlyYou() }}<span class="th-share">{{ share() }}</span></button>}
        @else {<span class="th-priv" title="Only you read this thread"><app-i m="internal" [s]="14" />{{ onlyYou() }}</span>}
      }
      <app-info [text]="why()" [title]="why()" (click)="said.set(!said())" />
      <time>{{ t.time }}</time>
    </div>
    @if (said()) {<p class="th-why" role="note">{{ why() }}</p>}
    <div class="th-b">
      @for (m of t.items; track m.id) {
        @if (shown(m, $last)) {
          <article class="th-m" [class.ours]="m.out" [class.fresh]="m.fresh" [attr.aria-label]="'From ' + m.who + ', ' + m.time">
            <header class="th-mh">
              <app-face [name]="m.face" size="sm" /><b>{{ m.who }}</b><span class="meta th-to" [title]="everyone(m)"><span class="hide-phone">{{ toLine(m) }}</span><span class="only-phone">{{ toLine(m, true) }}</span></span><span class="grow"></span><time>{{ m.time }}</time>
              @if (may()) {<button type="button" class="th-act" [attr.aria-label]="'Reply to ' + m.who" title="Reply" (click)="reply(m)"><app-i m="reply" [s]="16" /></button>}
              @if (m.url || mine() || !m.out || captured(m)) {<button type="button" class="th-act" #ob [attr.aria-label]="'More for the message from ' + m.who" title="More" aria-haspopup="menu" (click)="picked.set(m); opener = ob; mmenu.toggle(ob)"><app-i m="more" [s]="16" /></button>}
            </header>
            <p class="th-x">@for (p of linked(m.body); track $index) {@if (p.href) {<a [href]="p.href" target="_blank" rel="noopener noreferrer">{{ p.text }}</a>} @else {{{ p.text }}}}</p>
            @if (m.mail.files.length || m.mail.has_attachments) {
              <div class="th-files">
                @for (f of m.mail.files; track f.id) {<a class="chip" [href]="'/api/files/' + f.id" target="_blank" rel="noopener"><app-file [name]="f.name" /><span class="ml-n">{{ f.name }}</span><span class="meta">{{ size(f.size) }}</span></a>}
                @if (!m.mail.files.length) {
                  <!-- Each file it came with by name; they stay at the provider, so a press opens the original there. -->
                  @for (a of m.mail.attached ?? []; track $index) {
                    @if (m.url) {<a class="chip" [href]="m.url" target="_blank" rel="noopener noreferrer" [title]="opens(m)"><app-file [name]="a.name" /><span class="ml-n">{{ a.name }}</span><span class="meta">{{ size(a.size) }}</span></a>}
                    @else if (m.mail.reads) {<a class="chip" [href]="'/api/mail/' + m.id + '/files/' + $index" download rel="noopener"><app-file [name]="a.name" /><span class="ml-n">{{ a.name }}</span><span class="meta">{{ size(a.size) }}</span></a>}
                    @else {<span class="chip"><app-file [name]="a.name" /><span class="ml-n">{{ a.name }}</span><span class="meta">{{ size(a.size) }}</span></span>}
                  } @empty {<span class="chip"><app-i m="attach" [s]="14" />Has attachments</span>}
                  @if (m.mail.is_mine) {<button type="button" class="btn quiet sm" (click)="save(m)">Save to record</button>}
                }
              </div>
            }
            @if (m.out) {
              <p class="th-d">
                @switch (state(m)) {
                  @case ('sent') {<span class="th-ok"><app-i m="done" [s]="14" [b]="true" />Sent</span>}
                  @case ('practice') {<span class="th-prac"><span class="chip ml-prac">{{ practiceWord() }}</span>{{ keptNobody() }}</span>}
                  @case ('sending') {<span class="dots" aria-hidden="true"><i></i><i></i><i></i></span><span>Sending</span>@if (m.mail.error) {<span class="meta">{{ m.mail.error }}</span>}}
                  @case ('failed') {<app-late [title]="m.mail.error">Not sent</app-late>@if (m.mail.error) {<span class="meta">{{ m.mail.error }}</span>}@if (m.mail.again) {<button type="button" class="btn sm" (click)="again(m)">{{ againWord() }}</button>}}
                  @case ('bounced') {<app-late>Bounced</app-late><span class="meta">Check the address</span>}
                }
                @if (m.mail.remind_at; as at) {<span class="chip th-remind"><app-i m="wait" [s]="14" />{{ reminds(at) }}<button type="button" class="x" [attr.aria-label]="forgetWord()" [title]="forgetWord()" (click)="forget(m)"><app-i m="close" [s]="12" /></button></span>}
              </p>
            }
          </article>
        } @else {
          <button type="button" class="th-l" [class.ours]="m.out" [attr.aria-label]="'Open the message from ' + m.who + ', ' + m.time" (click)="unfold(m)">
            <app-face [name]="m.face" size="sm" /><b>{{ m.who }}</b><span class="th-p">{{ unlinked(m.body) }}</span>@if (m.mail.has_attachments) {<app-i m="attach" [s]="14" />}<time>{{ m.time }}</time>
          </button>
        }
      }
      @if (replying(); as r) {
        <app-mail [object]="object()" [id]="id()" [reply]="r" (done)="replying.set(undefined); changed.emit()" (closed)="replying.set(undefined)" (filed)="changed.emit()" />
      }
    </div>
    <app-pop #mmenu role="menu" align="right">
      @if (picked(); as m) {
        @if (m.url && opens(m); as word) {<a role="menuitem" [href]="m.url" target="_blank" rel="noopener noreferrer"><app-i m="out" [s]="18" />{{ word }}</a>}
        @if (m.mail.is_mine) {<button type="button" role="menuitem" (click)="save(m)"><app-i m="export" [s]="18" />Save to record</button>}
        @if (!m.out && m.mail.from; as f) {<button type="button" role="menuitem" (click)="ignore(f)"><app-i m="blocks" [s]="18" />Stop keeping mail from {{ f.address }}</button>}
        @if (mine() && !api.cat()?.alone) {<button type="button" role="menuitem" (click)="setPrivate(!isPrivate())"><app-i [m]="isPrivate() ? 'people' : 'internal'" [s]="18" />{{ isPrivate() ? 'Share with the team' : 'Only I read this thread' }}</button>}
        @if (captured(m)) {<hr /><button type="button" role="menuitem" class="danger" (click)="unsell()"><app-i m="delete" [s]="18" />{{ notSalesWord() }}</button>}
      }
    </app-pop>
    <app-not-sales #ns [address]="outsider()?.address ?? ''" [free]="outsider()?.free ?? false" (chose)="notSales($event)" />
  `,
})
export class Thread {
  readonly thread = input.required<ThreadView>();
  readonly object = input.required<string>();
  readonly id = input.required<number>();
  /** The person may write on the record: a reply starts here. */
  readonly may = input(false);
  /** Something here changed what the timeline shows. */
  readonly changed = output();
  /** A reply is being written here, or no longer: its Send is then the view's one filled button. */
  readonly writing = output<boolean>();
  private readonly mail = inject(MailApi);
  private readonly toasts = inject(Toasts);
  protected readonly api = inject(Api);
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef);
  protected readonly practiceWord = computed(() => t('mail.practice', 'Practice'));
  protected readonly keptNobody = computed(() => t('mail.kept_nobody', 'Kept here, sent to nobody'));
  protected readonly yourTurn = computed(() => t('mail.your_turn', 'Your turn'));
  protected readonly size = size;
  protected readonly onlyYou = computed(() => t('mail.only_you_read', 'Only you read it'));
  protected readonly share = computed(() => t('mail.share', 'Share'));
  protected readonly all = signal(false);
  /** Why the thread is on this record, said under its head while asked for. */
  protected readonly said = signal(false);
  private readonly opened = signal(new Set<number>());
  protected readonly replying = signal<ReplyTo | undefined>(undefined);
  private readonly told = effect(() => this.writing.emit(!!this.replying()));
  protected readonly picked = signal<Msg | undefined>(undefined);
  protected readonly isPrivate = computed(() => this.thread().items.some(m => m.mail.is_private));
  /** A thread with a mail from the person's own mailbox is theirs to keep to themselves, or to share. */
  protected readonly mine = computed(() => this.thread().items.some(m => m.mail.is_mine));
  /** It waits for the person: the node is theirs, and the words beside it say so. */
  protected readonly yours = computed(() => owed(this.thread()));
  protected readonly why = computed(() => {
    const t = this.thread(), via = t.via?.name;
    switch (t.reason) {
      case 'put': return 'Here because it was written from this record.';
      case 'participant': return 'Here because this person wrote it or was written to.';
      case 'account': return via ? `Here because ${via} is one of this account’s people.` : 'Here because one of this account’s people is on it.';
      case 'opportunity': return via ? `Here because it is with ${via}, whose open deal this is.` : 'Here because it is with the account of this open deal.';
      case 'domain': return 'Here because it came from this account’s domain.';
      case 'case': return 'Here because it is this case’s mail.';
      default: return 'Here because this record came from it.';
    }
  });

  protected shown(m: Msg, last: boolean) { return last || this.all() || this.opened().has(m.id) || !!m.fresh; }
  protected unfold(m: Msg) { this.opened.update(s => new Set(s).add(m.id)); }
  /** Whom a message went to; on a phone by their first name, which fits the line whole. */
  protected toLine(m: Msg, short = false) {
    const to = m.mail.to, name = to[0] && (to[0].name || to[0].address), first = name && short ? firstOf(name) : name, more = to.length + m.mail.cc.length - 1;
    const said = !first ? '' : more > 0 ? `to ${first} and ${more} more` : `to ${first}`;
    return m.mail.through ? t('mail.to_through', '{to}, through {address}', { to: said, address: m.mail.through }) : said;
  }
  protected everyone(m: Msg) {
    const list = (word: string, of: Who[]) => (of.length ? [`${word}: ${of.map(w => w.address).join(', ')}`] : []);
    return [...list('To', m.mail.to), ...list('Cc', m.mail.cc), ...list('Bcc', m.mail.bcc)].join('\n');
  }
  protected state(m: Msg) {
    const d = m.mail.delivery;
    // A practice mailbox keeps what is written and sends it to nobody: it never says Sent.
    return d === 'waiting' ? 'sending' : (d || 'sent') === 'sent' && m.mail.system === 'standin' ? 'practice' : d || 'sent';
  }
  protected readonly linked = linked;
  protected againWord() { return t('mail.send_again', 'Send again'); }
  protected reminds(at: string) { return t('mail.reminds', 'Reminder {when}', { when: when(at) }); }
  protected forgetWord() { return t('mail.forget_reminder', 'Take the reminder back'); }
  protected readonly unlinked = unlinked;
  protected opens(m: Msg) { return ({ google: 'Open in Gmail', imap: 'Open in Gmail', microsoft: 'Open in Outlook' } as Record<string, string>)[m.mail.system] ?? ''; }

  /** A reply to any message of the thread: to who wrote it, or for one of ours to whom it went. */
  protected reply(m: Msg) {
    this.replying.set({ id: m.id, subject: this.thread().subject, who: m.out ? (m.mail.to[0]?.name || m.mail.to[0]?.address || '') : m.who, to: m.out ? m.mail.to : m.mail.from ? [m.mail.from] : [], cc: m.mail.cc });
  }
  /** A reply taken back opens again on the message it answers, as it was written; put back to go, it closes. */
  reopen(id: number, open: boolean) {
    if (!open) return this.replying.set(undefined);
    this.reply(this.thread().items.find(m => m.id === id)!);
    setTimeout(() => this.host.nativeElement.querySelector('app-mail')?.scrollIntoView({ block: 'center' }));
  }
  /** The person answers whoever wrote last, from wherever on the page they asked to: the reply opens here and comes into view. */
  answer() {
    this.reply(this.thread().items.at(-1)!);
    setTimeout(() => this.host.nativeElement.querySelector('app-mail')?.scrollIntoView({ block: 'center' }));
  }
  private async act(work: () => Promise<unknown>, said?: string) {
    try {
      await work();
      if (said) this.toasts.show(said);
      this.changed.emit();
    } catch (e) {
      this.toasts.show(refusal(e).lines.map(l => l.text).join(' '));
    }
  }
  // ---- Not sales: mail that came by itself through a mailbox, deleted for good and never captured again.
  private readonly ns = viewChild.required(NotSales);
  /** The message's own More, which the Not sales menu opens from once its menu closes. */
  protected opener?: HTMLElement;
  protected readonly notSalesWord = computed(() => t('capture.not_sales', 'Not sales'));
  /** Captured, not written here: through the person's own mailbox, or any for an Admin; a case's mail is the desk's. */
  protected captured(m: Msg) { return this.object() !== 'case' && !!m.mail.system && !m.mail.delivery && (m.mail.is_mine || !!this.api.me()?.is_admin); }
  /** Who outside it is with: whoever wrote one that came in, or whom one of ours went to. */
  protected readonly outsider = computed(() => { const m = this.picked(); return m && (m.out ? m.mail.to[0] : m.mail.from); });
  protected unsell() { setTimeout(() => this.opener && this.ns().open(this.opener)); }
  protected async notSales(never: Never) {
    const m = this.picked();
    if (!m) return;
    try {
      await this.mail.notSales(m.id, never);
      this.toasts.show(goneSaid(never, this.outsider()?.address ?? ''));
      this.changed.emit();
    } catch (e) {
      this.toasts.show(refusal(e).lines.map(l => l.text).join(' '));
    }
  }
  protected again(m: Msg) { this.act(() => this.mail.sendOnceMore(m.id)); }
  protected forget(m: Msg) { this.act(() => this.mail.forgetReminder(m.id), t('mail.reminder_gone', 'No reminder comes')); }
  protected setPrivate(on: boolean) { this.act(() => this.mail.private(this.thread().items[0].id, on), on ? 'Only you read this thread now' : 'Your team reads this thread now'); }
  protected ignore(from: Who) { this.act(() => this.mail.ignore(from.address), `Mail from ${from.address} is no longer kept`); }
  protected async save(m: Msg) {
    try {
      const file = await this.mail.saveToRecord(m.id, this.id());
      this.toasts.show(`Saved ${quote(file.name)} to this record`);
      this.changed.emit();
    } catch (e) {
      this.toasts.show(refusal(e).lines.map(l => l.text).join(' '));
    }
  }
}

const answered: Record<string, (name: string) => string> = {
  accepted: n => `${n} is coming`, declined: n => `${n} declined`, tentative: n => `${n} may come`, none: n => `${n} hasn’t answered`,
};

/**
 * Who is asked to an event, as faces: each ticked when they said yes and struck when they
 * said no, with how many are coming in words; and the way into the meeting.
 *
 *   <app-guests [event]="12" [url]="r.meeting_url" [past]="false" />
 */
@Component({
  selector: 'app-guests',
  styleUrl: './mail.css',
  encapsulation: ViewEncapsulation.None,
  imports: [Face, Glyph],
  template: `
    @if (url() && !past()) {<a class="chip gs-join" [href]="url()" target="_blank" rel="noopener noreferrer"><app-i m="meeting" [s]="14" />Join</a>}
    @if (list().length) {
      <span class="gs" role="group" [attr.aria-label]="said()">
        @for (a of list().slice(0, 5); track a.endpoint_id) {
          <span class="gs-f" [class.yes]="a.response === 'accepted'" [class.no]="a.response === 'declined'" [title]="answer(a)"><app-face [name]="a.name || a.address" size="sm" />@if (a.response === 'accepted') {<app-i m="done" [s]="12" [b]="true" />}</span>
        }
        <span>{{ said() }}</span>
      </span>
    }
  `,
})
export class Guests {
  readonly event = input.required<number>();
  readonly url = input<string | null>(null);
  readonly past = input(false);
  private readonly api = inject(Api);
  private readonly sales = inject(SalesApi);
  private readonly asked = resource({ params: () => this.event(), loader: ({ params }) => this.sales.attendees(params).catch(() => [] as Attendee[]) });
  constructor() {
    // Who is asked changes after the event is made, and answers arrive from their calendars.
    const stop = this.api.onChange((object, id) => (object === '*' || (object === 'event' && (!id || id === this.event()))) && this.asked.reload());
    effect(onCleanup => onCleanup(stop));
  }
  protected readonly list = computed(() => (this.asked.hasValue() ? this.asked.value() : []));
  protected readonly said = computed(() => {
    const all = this.list().length, yes = this.list().filter(a => a.response === 'accepted').length;
    return this.past() ? `${yes} of ${all} said yes` : `${yes} of ${all} coming`;
  });
  protected answer(a: Attendee) { return (answered[a.response] ?? answered['none'])(a.name || a.address); }
}

/** Who came to a meeting that was held, each by how long they stayed. */
@Component({
  selector: 'app-came',
  styleUrl: './mail.css',
  encapsulation: ViewEncapsulation.None,
  host: { class: 'came' },
  imports: [Face, Glyph],
  template: `<span class="gs" role="group" [attr.aria-label]="who().length + ' came'">@for (w of who().slice(0, 5); track w.address) {<span class="gs-f yes" [title]="stayed(w)"><app-face [name]="w.name || w.address" size="sm" /></span>}<span>{{ who().length }} came</span></span>
    @for (w of guessed(); track w.endpoint_id) {
      <span class="gs-guess" role="group" [attr.aria-label]="guessed_(w)"><app-face [name]="w.guess!.name" size="sm" /><b>{{ guessed_(w) }}</b>
        <button type="button" class="btn sm" (click)="confirm(w, true)"><app-i m="done" [s]="14" [b]="true" />{{ confirmWord() }}</button><button type="button" class="btn quiet sm" (click)="confirm(w, false)">{{ notThemWord() }}</button></span>
    }`,
})
export class Came {
  readonly who = input.required<Who[]>();
  /** The meeting: a guest Zoom knows only by name, guessed to be a contact, is confirmed on it. */
  readonly item = input(0);
  readonly changed = output();
  private readonly mail = inject(MailApi);
  private readonly toasts = inject(Toasts);
  /** Who came by name alone and may be a contact at the meeting's account: said as a question until someone answers. */
  protected readonly guessed = computed(() => (this.item() ? this.who().filter(w => w.guess && w.endpoint_id) : []));
  protected readonly confirmWord = computed(() => t('meeting.confirm', 'Confirm'));
  protected readonly notThemWord = computed(() => t('meeting.not_them', 'Not them'));
  protected guessed_(w: Who) { return t('meeting.guess', '{name}?', { name: w.guess!.name }); }
  protected stayed(w: Who) { return w.seconds ? `${w.name || w.address} · ${span(w.seconds / 60)}` : w.name || w.address; }
  protected async confirm(w: Who, yes: boolean) {
    try {
      await this.mail.confirmGuest(this.item(), w.endpoint_id!, yes);
      if (yes) this.toasts.show(t('meeting.confirmed', 'The meeting is on {name} now', { name: w.guess!.name }));
      this.changed.emit();
    } catch (e) {
      this.toasts.show(refusal(e).lines.map(l => l.text).join(' '));
    }
  }
}
