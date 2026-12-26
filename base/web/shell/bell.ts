import { NgComponentOutlet } from '@angular/common';
import { HttpClient } from '@angular/common/http';
import { Component, ElementRef, ViewEncapsulation, afterNextRender, computed, effect, inject, input, signal, viewChild, Type } from '@angular/core';
import { Params, Router, RouterLink } from '@angular/router';
import { firstValueFrom } from 'rxjs';
import { Api, Notice, linkedApps, refusal } from '../api';
import { again } from '../again';
import { Approvals } from '../record/approvals';
import { called, daysTo, first, flowNamed, when } from '../format';
import type { Notice as There } from '../linked/api';
import { Bells, Theirs } from '../linked/bells';
import { Logo } from '../linked/logo';
import { Sight } from '../linked/sight';
import { Args, Part, parts, slot, t, told } from '../i18n';
import { app } from '../manifest';
import { Count, Face, Glyph, Late, Meaning, Tile } from '../marks/marks';
import { Pop } from '../marks/pop';
import { partOf } from '../parts';
import { SameBell, SameUndo } from '../same/bell';
import { State } from '../marks/state';

export interface NoticeKind { glyph?: Meaning; mark?: (n: Notice) => { is: Type<unknown>; with: Record<string, unknown> } | undefined; late?: (n: Notice) => boolean; line: (n: Notice, also?: Notice[]) => Part[]; under?: (n: Notice, also?: Notice[]) => { text: string; gone?: boolean } | undefined; opens?: { link: string[]; query?: Params } }
declare module '../parts' {
  interface Places { notice: NoticeKind }
}

const news = {
  failed: (at: Args) => parts('news.failed', '“{flow}” failed at step {n}', at), broken: (at: Args) => parts('news.broken', '“{flow}” can’t run any more', at),
  held: (at: Args) => parts('news.held', '“{flow}” is held back until tomorrow', at), stopped: (at: Args) => parts('news.stopped', '“{flow}” is switched off', at), work: (at: Args) => parts('news.work', '“{flow}” keeps failing', at),
};
const facts = (n: Notice) => app.objects[n.object ?? ''];
/** A line of the bell: one of this app's or of a linked app's, with those like it. */
type Row = Notice & { also: Notice[] } | { id: string; created_at: string; read_at: string | null; of: Theirs; told: There; also: There[] };
type Load = { state: 'idle' | 'loading' } | { state: 'ready'; notices: Notice[]; more: boolean } | { state: 'failed'; said: string };

@Component({
  selector: 'app-bell',
  imports: [State, Approvals, Count, Face, Glyph, Late, Logo, NgComponentOutlet, Pop, RouterLink, SameBell, SameUndo, Sight, Tile],
  styleUrl: './bell.css',
  encapsulation: ViewEncapsulation.None,
  template: `
    <button type="button" class="tool bell" #bb [attr.aria-label]="t('bell.label', '{n, plural, =0 {Notifications} other {Notifications, # unread}}', { n: unread() })" [title]="t('bell.title', 'Notifications')" aria-haspopup="dialog" [attr.aria-expanded]="panel.open()" (click)="toggle(bb)">
      <app-i m="bell" />@if (unread()) {<app-count [n]="unread() > 99 ? '99+' : unread()" tone="new" />}
    </button>
    @if (linkedApps().length) {<app-sight />}
    <app-pop #panel look="pop bellpop" [role]="'dialog'" [label]="t('bell.title', 'Notifications')" align="right" (closed)="shut()">
      <div class="bp-h">
        <h2>{{ t('bell.title', 'Notifications') }}</h2>
        @if (unread()) {<span class="meta bp-n-said">{{ t('bell.unread', '{n, plural, one {# unread} other {# unread}}', { n: unread() }) }}</span>}
        @if ((unread() || others()) && load().state === 'ready') {<button type="button" class="btn quiet sm" (click)="readAll()"><app-i m="done" [s]="16" />{{ t('bell.read_all', 'Mark all read') }}</button>}
        @if (hears; as at) {<a class="btn quiet sm icon" [routerLink]="at.link" [queryParams]="at.query" [attr.aria-label]="t('bell.choose', 'Choose what you are told of')" [title]="t('bell.choose', 'Choose what you are told of')" (click)="panel.close(false)"><app-i m="adjust" [s]="16" /></a>}
      </div>
      @if (apart) {
        <div class="bp-tabs">
          <div class="seg" role="tablist">@for (p of ['', 'apart']; track p) {<button type="button" role="tab" [class.on]="part() === p" [attr.aria-selected]="part() === p" (click)="turn(p)">{{ p ? apart() : t('bell.direct', 'Direct') }}@if (p && others()) {<app-count [n]="others() > 99 ? '99+' : others()" tone="new" />}</button>}</div>
          <button type="button" class="chip" [class.on]="only()" [attr.aria-pressed]="only()" (click)="only.set(!only()); again()">{{ t('bell.only_unread', 'Only unread') }}</button>
        </div>
      }
      @if (open$() && !part()) {
        @defer {<app-approvals [small]="true" (records)="asking.set($event)" />}
        @if (merges) {@defer {<app-same-bell (went)="panel.close(false)" />}}
      }
      @switch (load().state) {
        @case ('failed') {
          <app-state m="failed" tone="bad" [line]="said()" [flat]="true" [small]="true"><button type="button" class="btn sm" (click)="fetch()"><app-i m="refresh" [s]="16" />{{ t('common.try_again', 'Try again') }}</button></app-state>
        }
        @case ('ready') {
          @if (!part() && theirs.talks().length) {
            <div class="bp-talks">@for (a of theirs.talks(); track a.address) {
              <a class="bp-n bp-app" [href]="a.address" [attr.aria-label]="t('bell.talks', '{name}, {n} unread', { name: a.name, n: a.count })"><span class="bp-k"><app-i m="chat" [s]="16" /></span><b class="bp-t">{{ a.name }}</b><app-count [n]="a.count > 99 ? '99+' : a.count" /></a>
            }</div>
          }
          @if (!rows().length) {
            @if (!asking().length && !theirs.talks().length && !theirs.silent().length) {<app-state class="bp-none" m="bell" [line]="t('bell.none', 'Nothing new')" [flat]="true" [small]="true" />}
          } @else {
            <ul class="bp-list" role="list">
              @for (n of rows(); track n.id) {
                @if (older() === n.id) {<li class="bp-rule" role="separator"><span class="meta">{{ t('bell.older', 'Older') }}</span></li>}
                <li>
                  @if ('told' in n) {
                  <a class="bp-n" [class.unread]="!n.read_at" [href]="n.told.address" (click)="theirs.read(n.of, [n.told, ...n.also])" [attr.aria-label]="t('bell.notice', '{line}, {when}{unread, select, yes {, unread} other {}}', { line: n.of.name + ': ' + (n.told.title + ' ' + n.told.line).trim(), when: when(n.created_at), unread: n.read_at ? 'no' : 'yes' })">
                    <app-logo [of]="n.of" />
                    <span class="bp-t">{{ n.told.title }}@if (n.told.line) {<span class="bp-b">{{ n.told.line }}</span>}</span>
                    <time [attr.datetime]="n.created_at">{{ when(n.created_at) }}</time>
                  </a>
                  } @else {
                  <button type="button" class="bp-n" [class.unread]="!n.read_at" (click)="open(n)" [attr.aria-label]="t('bell.notice', '{line}, {when}{unread, select, yes {, unread} other {}}', { line: aloud(n), when: when(n.created_at), unread: n.read_at ? 'no' : 'yes' })">
                    @if (n['actor_id.name']) {<app-face [name]="n['actor_id.name']" />} @else {<span class="bp-k"><app-i [m]="glyph(n)" [s]="16" /></span>}
                    <span class="bp-t">
                      @for (p of line(n); track $index) {@if (p.slot === 'actor') {<b>{{ firstName(n['actor_id.name'] ?? '') }}</b>} @else if (p.slot === 'record') {<span class="bp-r"><i>@if (markOf(n); as m) {<ng-container *ngComponentOutlet="m.is; inputs: m.with" />} @else if (n.object && !facts[n.object]?.bare) {<app-tile [object]="n.object" size="xs" />}@if (keyed(n)) {<small>{{ n.name }}</small>}</i>@if (keyed(n)) { }<span>{{ named(n) }}</span></span>} @else {{{ p.text }}}}
                      @if (late(n)) {<app-late class="bp-late">{{ when(n.due_date!) }}</app-late>}
                      @if (n.about) {<span class="bp-b">{{ called(n.about) }}</span>}
                      @if (under(n); as u) {@if (u.gone) {<s class="bp-b">{{ u.text }}</s>} @else {<span class="bp-b">{{ u.text }}</span>}}
                    </span>
                    <time [attr.datetime]="n.created_at">{{ when(n.created_at) }}</time>
                  </button>
                  }
                  @if (n.also.length) {
                    <button type="button" class="bp-all" [attr.aria-expanded]="unfolded() === n.id" (click)="unfolded.set(unfolded() === n.id ? 0 : n.id)">{{ t('bell.folded', 'All {n, number}', { n: n.also.length + 1 }) }}<app-i [m]="unfolded() === n.id ? 'folds' : 'opens'" [s]="12" [b]="true" /></button>
                    @if (unfolded() === n.id) {<ul class="bp-each">@for (x of each(n); track x.id) {<li><span>{{ x.says }}</span><time [attr.datetime]="x.at">{{ when(x.at) }}</time></li>}</ul>}
                  }
                  @if ('merge_id' in n && n.merge_id) {<app-same-undo [merge]="n.merge_id" (undone)="fetch()" />}
                </li>
              }
            </ul>
            @if (more()) {<button type="button" class="bp-more" (click)="fetch(true)">{{ t('bell.more', 'More') }}</button>}
          }
          @for (a of part() ? [] : theirs.silent(); track a.address) {
            <a class="bp-n bp-app bp-silent" [href]="a.address" [title]="t('bell.silent_why', 'It hasn’t answered yet.')"><app-logo [of]="a" /><span class="bp-t"><b>{{ a.name }}</b> {{ t('bell.silent', 'Open to see what’s new') }}</span>@if (a.count) {<app-count [n]="a.count > 99 ? '99+' : a.count" />}</a>
          }
        }
        @default {
          <ul class="bp-list" role="status" [attr.aria-label]="t('common.loading', 'Loading')">@for (r of [0, 1, 2]; track r) {<li class="bp-n bone"><span class="skel sq round"></span><span class="bp-t"><span class="skel" [style.width.%]="60 + r * 10"></span><span class="skel" [style.width.%]="40"></span></span></li>}</ul>
        }
      }
    </app-pop>
  `,
})
export class Bell {
  private readonly api = inject(Api);
  private readonly http = inject(HttpClient);
  private readonly router = inject(Router);
  protected readonly when = when;
  protected readonly linkedApps = linkedApps;
  protected readonly t = t;
  protected readonly facts = app.objects;
  protected readonly called = called;
  protected readonly theirs = inject(Bells);
  protected readonly unread = computed(() => this.api.unread() + this.theirs.count());
  protected readonly load = signal<Load>({ state: 'idle' });
  protected readonly open$ = signal(false);
  private readonly panel = viewChild.required<Pop>('panel');
  private readonly button = viewChild.required<ElementRef<HTMLElement>>('bb');
  readonly tapped = input(false);
  private asked = 0;
  private shown = 0;
  private readonly live = again(() => this.fetch());
  protected readonly apart = app.apart;
  protected readonly part = signal('');
  protected readonly only = signal(false);
  protected readonly unfolded = signal<number | string>(0);
  protected readonly hears = app.hears;
  protected readonly merges = !!app.parts['same'];
  protected readonly others = signal(0);
  protected turn(part: string) {
    this.part.set(part);
    this.again();
  }
  protected again() {
    this.load.set({ state: 'loading' });
    this.fetch();
  }

  protected readonly asking = signal<number[]>([]);
  protected readonly notices = computed(() => (this.load().state === 'ready' ? (this.load() as { notices: Notice[] }).notices : []).filter(n => !(n.kind === 'approval' && this.asking().includes(n.record_id ?? 0) && !/ (approved|rejected) it\./.test(n.body ?? ''))));
  protected readonly grouped = computed(() => {
    const out: (Notice & { also: Notice[] })[] = [];
    for (const n of this.notices()) {
      const g = out.find(x => x.kind === n.kind && x.actor_id === n.actor_id && x.record_id === n.record_id && n.record_id != null);
      if (g) {
        g.also.push(n);
        if (!n.read_at) g.read_at = null;
      } else out.push({ ...n, also: [] });
    }
    return out.sort((a, b) => +this.urgent(b) - +this.urgent(a));
  });
  /** The linked apps' among this one's, by when they came; those from before the oldest here wait until more is asked for. */
  protected readonly rows = computed<Row[]>(() => {
    const own = this.grouped(), since = this.more() ? own.at(-1)!.created_at : '';
    const there: (Row & { told: There; of: Theirs; also: There[] })[] = [];
    for (const of of this.part() ? [] : this.theirs.told()) {
      for (const told of of.notices.filter(n => n.at >= since && !(this.only() && n.read))) {
        const like = there.find(x => x.of === of && x.told.address === told.address && x.told.title === told.title);
        if (like) {
          like.also.push(told);
          if (!told.read) like.read_at = null;
        } else there.push({ id: `${of.slug} ${told.id}`, created_at: told.at, read_at: told.read ? told.at : null, of, told, also: [] });
      }
    }
    return there.length ? [...own, ...there].sort((a, b) => +this.urgent(b) - +this.urgent(a) || b.created_at.localeCompare(a.created_at)) : own;
  });
  protected readonly more = computed(() => this.load().state === 'ready' && (this.load() as { more: boolean }).more);
  protected readonly said = computed(() => (this.load().state === 'failed' ? (this.load() as { said: string }).said : ''));

  constructor() {
    if (!this.api.browser) return;
    const stop = this.api.onChange(object => (object === 'notification' || object === '*') && this.open$() && this.live());
    effect(onCleanup => onCleanup(() => stop()));
    afterNextRender(() => this.tapped() && this.toggle(this.button().nativeElement));
  }

  private page(before = 0, part = '', unread = false) { return firstValueFrom(this.http.get<{ notifications: Notice[]; unread: number; apart: number }>('/api/notifications', { params: { ...(before ? { before } : {}), ...(part ? { part } : {}), ...(unread ? { unread: 'yes' } : {}) } })); }
  private had(id?: number) { return firstValueFrom(this.http.post(id ? `/api/notifications/${id}/read` : '/api/notifications/read', {})); }
  async fetch(older = false) {
    const mine = ++this.asked, sent = this.api.askUnread(), shown = this.notices();
    if (this.load().state !== 'ready') this.load.set({ state: 'loading' });
    try {
      const [page] = await Promise.all([this.page(older ? shown.at(-1)?.id : 0, this.apart ? this.part() || 'direct' : '', this.only()), app.parts['bell']?.()]);
      this.api.tookUnread(sent, page.unread);
      this.others.set(page.apart);
      if (mine < this.shown) return;
      this.shown = mine;
      this.load.set({ state: 'ready', notices: older ? [...shown, ...page.notifications] : page.notifications, more: page.notifications.length >= 50 });
    } catch (e) {
      if (mine === this.asked) this.load.set({ state: 'failed', said: refusal(e).lines.map(l => l.text).join(' ') });
    }
  }

  protected toggle(at: HTMLElement) {
    this.panel().toggle(at);
    this.open$.set(this.panel().open());
    if (this.open$()) {
      this.fetch();
      this.theirs.look();
    }
  }
  protected shut() { this.open$.set(false); }

  protected firstName(name: string) { return first(name); }
  protected named(n: Notice) { return n.subject || called(n.name ?? ''); }
  protected late(n: Notice) { return !!partOf('notice', n.kind)?.late?.(n); }
  protected readonly older = computed(() => {
    const all = this.rows();
    let at = all.length;
    while (at > 0 && all[at - 1].read_at && daysTo(all[at - 1].created_at) < 0) at--;
    return at > 0 && at < all.length ? all[at].id : undefined;
  });
  private urgent(n: Row) { return !n.read_at && 'kind' in n && this.late(n); }
  protected line(n: Notice & { also?: Notice[] }): Part[] {
    const kind = partOf('notice', n.kind), hook = this.hook(n), actor = slot('actor');
    if (n.flow) return news[n.flow.did]({ flow: n.flow.name, n: n.flow.step ?? 0 });
    if (n.ask) {
      const at = { actor, what: n.ask.what, address: n.ask.address ?? '', named: n.ask.flow ? 'yes' : 'no', flow: flowNamed(n.ask.flow ?? '') };
      return n.kind === 'allowed' ? parts('bell.allowed', '{what, select, letters {{actor} allowed letters to {address}} places {{actor} let {flow} reach several projects} other {{actor} let {flow} call an outside address}}', at)
        : parts('bell.asks', '{what, select, letters {{actor} asks you to allow letters to {address}{named, select, yes {, for {flow}} other {}}} places {{actor} asks for {flow} to reach several projects} other {{actor} asks you to let {flow} call an outside address}}', at);
    }
    if (n.teller) return parts('bell.teller', '{on, select, yes {{flow} tells you of {record}} other {{flow} tells you}}', { on: n.record_id ? 'yes' : 'no', flow: flowNamed(n.teller), record: slot('record') });
    if (kind) return kind.line(n, n.also);
    if (n.kind === 'said') return parts('bell.said', '{who} wrote on {record}', { who: n.body?.split('\n')[0] ?? '', record: slot('record') });
    if (hook) return parts('bell.hook_paused', '{name} is paused: its calls failed for a day', { name: hook.hook });
    if (n.kind === 'flow' && !n.record_id) return parts('bell.flow', 'A flow tells you');
    return parts('bell.line', '{kind, select, mentioned {{times, plural, =0 {{actor} mentioned you on {record}} other {{actor} mentioned you # times on {record}}}} assigned {{by, select, yes {{actor} gave you {record}} other {{record} is yours now}}} followed {{times, plural, =0 {{actor} updated {record}} other {{actor} made # changes to {record}}}} approval {{actor} asks you to approve {record}} flow {A flow: {record}} import {The move: {record}} failed_job {Didn’t finish: {record}} report {{by, select, yes {{actor} sent you {record}} other {Your report {record} is ready}}} merged {A rule merged a duplicate into {record}} other {{actor} {record}}}',
      { kind: n.kind, by: n['actor_id.name'] ? 'yes' : 'no', times: n.also?.length ? n.also.length + 1 : 0, actor: slot('actor'), record: slot('record') });
  }
  protected hook(n: Notice) { return n.kind === 'failed_job' && n.body?.startsWith('{"hook"') ? (JSON.parse(n.body) as { hook: string; id: number }) : undefined; }
  protected aloud(n: Notice & { also?: Notice[] }) {
    const words = this.line(n).map(p => (p.slot === 'actor' ? first(n['actor_id.name'] ?? '') : p.slot === 'record' ? this.named(n) : p.text)).join('');
    return [words, n.about ? called(n.about) : '', this.under(n)?.text].filter(Boolean).join(' ');
  }
  protected markOf(n: Notice) { return partOf('notice', n.kind)?.mark?.(n); }
  protected glyph(n: Notice) { return partOf('notice', n.kind)?.glyph ?? (n.flow || n.teller ? 'flow' : this.hook(n) ? 'out' : ({ report: 'report', merged: 'merge' } as Record<string, Meaning>)[n.kind] ?? 'bell'); }
  protected under(n: Notice & { also?: Notice[] }) {
    const kind = partOf('notice', n.kind), said = n.flow?.said;
    if (n.flow?.did === 'work') return { text: t('job.put_off', '{why} It is tried again, an hour later at the most.', said?.args) };
    if (n.flow) return { text: said ? told(said.key, n.flow.why, said.args) : n.flow.why };
    if (n.ask) return n.ask.place ? { text: n.ask.place } : undefined;
    if (n.kind === 'said') return { text: n.body!.split('\n').slice(1).join(' ') };
    return kind && !n.teller ? kind.under?.(n, n.also) : n.body && !this.hook(n) ? { text: n.body } : undefined;
  }
  /** What each of several says by itself. */
  protected each(n: Row) {
    if ('told' in n) return [n.told, ...n.also].map(x => ({ id: x.id, says: x.line || x.title, at: x.at }));
    return [n, ...n.also].map(x => { const one = { ...x, also: [] }; return { id: x.id, says: this.under(one)?.text || this.aloud(one), at: x.created_at }; });
  }
  protected keyed(n: Notice) { return !!n.subject && !!facts(n)?.keyed; }

  protected async open(n: Notice & { also: Notice[] }) {
    const ids = [n, ...n.also].filter(x => !x.read_at).map(x => x.id);
    if (ids.length) {
      this.load.update(l => (l.state === 'ready' ? { ...l, notices: l.notices.map(x => (ids.includes(x.id) ? { ...x, read_at: new Date().toISOString() } : x)) } : l));
      if (this.part()) this.others.update(n => Math.max(0, n - ids.length));
      else this.api.tookUnread(this.api.askUnread(), Math.max(0, this.api.unread() - ids.length));
      for (const id of ids) this.had(id).catch(() => this.api.countUnread());
    }
    this.panel().close(false);
    if (n.flow) this.router.navigateByUrl(n.flow.page);
    else if (n.object && n.record_id != null) this.router.navigate(['/o', n.object, n.record_id]);
    else if (n.report_id != null) this.router.navigate(['/reports', n.report_id]);
    else if (n.page) this.router.navigateByUrl(n.page);
    else {
      const hook = this.hook(n), opens = hook ? { link: ['/setup/api'], query: { hook: hook.id } } : partOf('notice', n.kind)?.opens;
      if (opens) this.router.navigate(opens.link, { queryParams: opens.query });
    }
  }

  protected async readAll() {
    const was = this.load(), unread = this.api.unread();
    for (const a of this.theirs.told()) if (a.count) this.theirs.read(a);
    const now = new Date().toISOString();
    this.load.update(l => (l.state === 'ready' ? { ...l, notices: l.notices.map(x => ({ ...x, read_at: x.read_at ?? now })) } : l));
    this.api.tookUnread(this.api.askUnread(), 0);
    this.others.set(0);
    this.shown = ++this.asked;
    try {
      await this.had();
    } catch {
      this.load.set(was);
      this.api.tookUnread(this.api.askUnread(), unread);
    }
  }
}
