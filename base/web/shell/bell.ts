import { Component, ElementRef, ViewEncapsulation, afterNextRender, computed, effect, inject, input, signal, viewChild } from '@angular/core';
import { Router } from '@angular/router';
import { Api, Notice, refusal } from '../api';
import { again } from '../again';
import { Approvals } from '../record/approvals';
import { called, dayTime, daysTo, first, when } from '../format';
import { Part, parts, slot, t } from '../i18n';
import { Count, Face, Glyph, Late, Tile } from '../marks/marks';
import { Pop } from '../marks/pop';
import { SameBell, SameUndo } from '../same/bell';
import { State } from '../marks/state';

type Load = { state: 'idle' | 'loading' } | { state: 'ready'; notices: Notice[]; more: boolean } | { state: 'failed'; said: string };


/**
 * The bell: how many notices are unread, never in red, since nothing here is late; and the
 * panel, each notice one line (who, what, on which record, when), the unread ones marked.
 * Opening a notice's record reads it. New ones arrive over the live stream.
 */
@Component({
  selector: 'crm-bell',
  imports: [State, Approvals, Count, Face, Glyph, Late, Pop, SameBell, SameUndo, Tile],
  styleUrl: './bell.css',
  encapsulation: ViewEncapsulation.None,
  template: `
    <button type="button" class="tool bell" #bb [attr.aria-label]="t('bell.label', '{n, plural, =0 {Notifications} other {Notifications, # unread}}', { n: unread() })" [title]="t('bell.title', 'Notifications')" aria-haspopup="dialog" [attr.aria-expanded]="panel.open()" (click)="toggle(bb)">
      <crm-i m="bell" />@if (unread()) {<crm-count [n]="unread() > 99 ? '99+' : unread()" tone="new" />}
    </button>
    <crm-pop #panel look="pop bellpop" [role]="'dialog'" [label]="t('bell.title', 'Notifications')" align="right" (closed)="shut()">
      <div class="bp-h">
        <h2>{{ t('bell.title', 'Notifications') }}</h2>
        <!-- What the number on the bell counts, said once it is pressed. -->
        @if (unread()) {<span class="meta bp-n-said">{{ t('bell.unread', '{n, plural, one {# unread} other {# unread}}', { n: unread() }) }}</span>}
        @if (unread() && load().state === 'ready') {<button type="button" class="btn quiet sm" (click)="readAll()"><crm-i m="done" [s]="16" />{{ t('bell.read_all', 'Mark all read') }}</button>}
      </div>
      @if (open$()) {
        @defer {<crm-approvals [small]="true" (records)="asking.set($event)" />}
        @defer {<crm-same-bell (went)="panel.close(false)" />}
      }
      @switch (load().state) {
        @case ('failed') {
          <crm-state m="failed" tone="bad" [line]="said()" [flat]="true" [small]="true"><button type="button" class="btn sm" (click)="fetch()"><crm-i m="refresh" [s]="16" />{{ t('common.try_again', 'Try again') }}</button></crm-state>
        }
        @case ('ready') {
          @if (!notices().length) {
            @if (!asking().length) {<crm-state class="bp-none" m="bell" [line]="t('bell.none', 'Nothing new')" [flat]="true" [small]="true" />}
          } @else {
            <ul class="bp-list" role="list">
              @for (n of grouped(); track n.id) {
                @if (older() === n.id) {<li class="bp-rule" role="separator"><span class="meta">{{ t('bell.older', 'Older') }}</span></li>}
                <li>
                  <button type="button" class="bp-n" [class.unread]="!n.read_at" (click)="open(n)" [attr.aria-label]="t('bell.notice', '{line}, {when}{unread, select, yes {, unread} other {}}', { line: aloud(n), when: when(n.created_at), unread: n.read_at ? 'no' : 'yes' })">
                    @if (n['actor_id.name']) {<crm-face [name]="n['actor_id.name']" />} @else {<span class="bp-k"><crm-i [m]="n.kind === 'task_due' ? 'date' : n.kind === 'report' ? 'report' : n.kind === 'merged' ? 'merge' : n.kind === 'quote' ? 'quote' : n.kind === 'booking' ? 'event' : hook(n) ? 'out' : 'bell'" [s]="16" /></span>}
                    <span class="bp-t">
                      @for (p of line(n); track $index) {@if (p.slot === 'actor') {<b>{{ firstName(n['actor_id.name'] ?? '') }}</b>} @else if (p.slot === 'record') {<span class="bp-r">@if (n.object && n.object !== 'task') {<crm-tile [object]="n.object" size="xs" />}<span>{{ named(n) }}</span></span>} @else {{{ p.text }}}}
                      @if (late(n)) {<crm-late class="bp-late">{{ when(n.due_date!) }}</crm-late>}
                      @if (n.about) {<span class="bp-b">{{ called(n.about) }}</span>}
                      @if (meeting(n); as m) {@if (m.did === 'cancelled') {<s class="bp-b">{{ m.when }}</s>} @else {<span class="bp-b">{{ m.when }}</span>}}
                      @else if (n.body && n.kind !== 'quote' && !hook(n)) {<span class="bp-b">{{ n.body }}</span>}
                    </span>
                    <time [attr.datetime]="n.created_at">{{ when(n.created_at) }}</time>
                  </button>
                  @if (n.merge_id) {<crm-same-undo [merge]="n.merge_id" (undone)="fetch()" />}
                </li>
              }
            </ul>
            @if (more()) {<button type="button" class="bp-more" (click)="fetch(true)">{{ t('bell.more', 'More') }}</button>}
          }
        }
        @default {
          <ul class="bp-list" role="status" [attr.aria-label]="t('common.loading', 'Loading')">@for (r of [0, 1, 2]; track r) {<li class="bp-n bone"><span class="skel sq round"></span><span class="bp-t"><span class="skel" [style.width.%]="60 + r * 10"></span><span class="skel" [style.width.%]="40"></span></span></li>}</ul>
        }
      }
    </crm-pop>
  `,
})
export class Bell {
  private readonly api = inject(Api);
  private readonly router = inject(Router);
  protected readonly when = when;
  protected readonly t = t;
  protected readonly called = called;
  protected readonly unread = this.api.unread;
  protected readonly load = signal<Load>({ state: 'idle' });
  protected readonly open$ = signal(false);
  private readonly panel = viewChild.required<Pop>('panel');
  private readonly button = viewChild.required<ElementRef<HTMLElement>>('bb');
  /** It was tapped while it was still on its way: it opens as it arrives. */
  readonly tapped = input(false);
  /** The last read sent, and the newest whose answer (or a change made here) is on screen: an answer is shown unless a newer one already is. */
  private asked = 0;
  private shown = 0;
  private readonly live = again(() => this.fetch());

  /** The records whose approvals stand as cards at the top: their "asks you to approve" notice would say it twice. */
  protected readonly asking = signal<number[]>([]);
  protected readonly notices = computed(() => (this.load().state === 'ready' ? (this.load() as { notices: Notice[] }).notices : []).filter(n => !(n.kind === 'approval' && this.asking().includes(n.record_id ?? 0) && !/ (approved|rejected) it\./.test(n.body ?? ''))));
  /** A colleague doing the same on the same record again is one notice that says how many times; a task is told of once. */
  protected readonly grouped = computed(() => {
    const out: (Notice & { also: Notice[] })[] = [];
    for (const n of this.notices()) {
      const g = out.find(x => x.kind === n.kind && x.actor_id === n.actor_id && x.record_id === n.record_id && n.record_id != null);
      if (g) {
        g.also.push(n);
        if (!n.read_at) g.read_at = null;
      } else out.push({ ...n, also: [] });
    }
    // A task gone late and still unread is the most urgent line: it stands first, whatever day it came.
    return out.sort((a, b) => +this.urgent(b) - +this.urgent(a));
  });
  protected readonly more = computed(() => this.load().state === 'ready' && (this.load() as { more: boolean }).more);
  protected readonly said = computed(() => (this.load().state === 'failed' ? (this.load() as { said: string }).said : ''));

  constructor() {
    if (!this.api.browser) return;
    const stop = this.api.onChange(object => (object === 'notification' || object === '*') && this.open$() && this.live());
    effect(onCleanup => onCleanup(() => stop()));
    afterNextRender(() => this.tapped() && this.toggle(this.button().nativeElement));
  }

  /** The newest notices, or with older the page after those shown. */
  async fetch(older = false) {
    const mine = ++this.asked, sent = this.api.askUnread(), shown = this.notices();
    if (this.load().state !== 'ready') this.load.set({ state: 'loading' });
    try {
      const page = await this.api.bell(older ? shown.at(-1)?.id : undefined);
      this.api.tookUnread(sent, page.unread);
      if (mine < this.shown) return;
      this.shown = mine;
      this.load.set({ state: 'ready', notices: older ? [...shown, ...page.notifications] : page.notifications, more: page.notifications.length >= 50 });
    } catch (e) {
      if (mine === this.asked) this.load.set({ state: 'failed', said: refusal(e).lines.map(l => l.text).join(' ') });
    }
  }

  /** Opening the panel is what fetches it; it is kept fresh while it is open. */
  protected toggle(at: HTMLElement) {
    this.panel().toggle(at);
    this.open$.set(this.panel().open());
    if (this.open$()) this.fetch();
  }
  protected shut() { this.open$.set(false); }

  protected firstName(name: string) { return first(name); }
  /** What a notice is about, as people say it: a case by its subject, anything else by its name. */
  protected named(n: Notice) { return n.subject || called(n.name ?? ''); }
  /** A task still open after its day: the notice that it came due now says it is late, with the late mark and its day. */
  protected late(n: Notice) { return n.kind === 'task_due' && !!n.due_date && daysTo(n.due_date) < 0; }
  /** Where what is older begins, said once by a rule: the notices from before today with nothing unread after them, so nothing unread ever waits under it, at any hour. */
  protected readonly older = computed(() => {
    const all = this.grouped();
    let at = all.length;
    while (at > 0 && all[at - 1].read_at && daysTo(all[at - 1].created_at) < 0) at--;
    return at > 0 && at < all.length ? all[at].id : undefined;
  });
  private urgent(n: Notice) { return !n.read_at && this.late(n); }
  /**
   * What a notice says: who, what they did, to which record, as one sentence in the person's
   * language; a colleague doing it again says how many times. With elements, the name and the
   * record go in their places in it (line); as words alone, for a screen reader (said).
   */
  protected line(n: Notice & { also?: Notice[] }): Part[] {
    if (n.kind === 'mail_asked' && n.body === 'chat') return parts('bell.chat_asked', '{actor} asks for Slack, Teams or Zoom', { actor: slot('actor') });
    const hook = this.hook(n);
    if (hook) return parts('bell.hook_paused', '{name} is paused: its calls failed for a day', { name: hook.hook });
    const m = this.meeting(n);
    if (m) return parts('bell.booking', '{did, select, moved {{by, select, yes {{actor} moved {page} with {record}} other {{record} moved {page}}}} cancelled {{by, select, yes {{actor} cancelled {page} with {record}} other {{record} cancelled {page}}}} other {{by, select, yes {{actor} booked {page} with {record}} other {{record} booked {page}}}}}',
      { did: m.did, page: m.page, by: n['actor_id.name'] ? 'yes' : 'no', actor: slot('actor'), record: slot('record') });
    return parts('bell.line', '{kind, select, mentioned {{times, plural, =0 {{actor} mentioned you on {record}} other {{actor} mentioned you # times on {record}}}} assigned {{by, select, yes {{actor} gave you {record}} other {{record} is yours now}}} followed {{times, plural, =0 {{actor} updated {record}} other {{actor} made # changes to {record}}}} task_due {{late, select, yes {{record} is late} other {{record} is due}}} approval {{actor} asks you to approve {record}} sla_warning {Close to its promise: {record}} sla_breach {Missed its promise: {record}} flow {A flow: {record}} import {The move: {record}} failed_job {Didn’t finish: {record}} report {{by, select, yes {{actor} sent you {record}} other {Your report {record} is ready}}} merged {A rule merged a duplicate into {record}} mail_asked {{actor} asks for mail to be set up} quote {{answer, select, accepted {The customer accepted {record}} declined {The customer declined {record}} other {The customer asked about {record}}}} other {{actor} {record}}}',
      { kind: n.kind, answer: n.body ?? '', late: this.late(n) ? 'yes' : 'no', by: n['actor_id.name'] ? 'yes' : 'no', times: n.also?.length ? n.also.length + 1 : 0, actor: slot('actor'), record: slot('record') });
  }
  /** An address outside paused after a day of failing calls: its name, and the page that starts it again. */
  protected hook(n: Notice) { return n.kind === 'failed_job' && n.body?.startsWith('{"hook"') ? (JSON.parse(n.body) as { hook: string; id: number }) : undefined; }
  protected aloud(n: Notice & { also?: Notice[] }) {
    const words = this.line(n).map(p => (p.slot === 'actor' ? first(n['actor_id.name'] ?? '') : p.slot === 'record' ? this.named(n) : p.text)).join('');
    return [words, n.about ? called(n.about) : '', this.meeting(n)?.when ?? (n.kind === 'quote' || n.kind === 'mail_asked' || this.hook(n) ? '' : (n.body ?? ''))].filter(Boolean).join(' ');
  }
  /** A meeting booked on a page, moved or cancelled: what happened, on which page, and when it is (from when, for a move). */
  protected meeting(n: Notice) {
    if (n.kind !== 'booking') return undefined;
    const m = JSON.parse(n.body ?? '{}') as { did: string; page: string; at: string; was?: string };
    return { ...m, when: m.was ? t('bell.booking_moved', 'From {was} to {at}', { was: dayTime(m.was), at: dayTime(m.at) }) : dayTime(m.at) };
  }

  protected async open(n: Notice & { also: Notice[] }) {
    const ids = [n, ...n.also].filter(x => !x.read_at).map(x => x.id);
    if (ids.length) {
      this.load.update(l => (l.state === 'ready' ? { ...l, notices: l.notices.map(x => (ids.includes(x.id) ? { ...x, read_at: new Date().toISOString() } : x)) } : l));
      this.api.tookUnread(this.api.askUnread(), Math.max(0, this.unread() - ids.length));
      for (const id of ids) this.api.read(id).catch(() => this.api.countUnread());
    }
    this.panel().close(false);
    if (n.object && n.record_id != null) this.router.navigate(['/o', n.object, n.record_id]);
    else if (n.report_id != null) this.router.navigate(['/reports', n.report_id]);
    else if (n.kind === 'mail_asked') this.router.navigate(['/setup/connections']);
    else if (this.hook(n)) this.router.navigate(['/setup/api'], { queryParams: { hook: this.hook(n)!.id } });
  }

  protected async readAll() {
    const was = this.load(), unread = this.unread();
    const now = new Date().toISOString();
    this.load.update(l => (l.state === 'ready' ? { ...l, notices: l.notices.map(x => ({ ...x, read_at: x.read_at ?? now })) } : l));
    this.api.tookUnread(this.api.askUnread(), 0);
    this.shown = ++this.asked;
    try {
      await this.api.read();
    } catch {
      this.load.set(was);
      this.api.tookUnread(this.api.askUnread(), unread);
    }
  }
}
