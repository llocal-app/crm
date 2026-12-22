import { Component, ElementRef, ViewEncapsulation, afterNextRender, computed, effect, inject, input, signal, viewChild } from '@angular/core';
import { Params, Router } from '@angular/router';
import { Api, Notice, refusal } from '../api';
import { again } from '../again';
import { Approvals } from '../record/approvals';
import { called, daysTo, first, when } from '../format';
import { Part, parts, slot, t } from '../i18n';
import { app } from '../manifest';
import { Count, Face, Glyph, Late, Meaning, Tile } from '../marks/marks';
import { Pop } from '../marks/pop';
import { partOf } from '../parts';
import { SameBell, SameUndo } from '../same/bell';
import { State } from '../marks/state';

export interface NoticeKind { glyph?: Meaning; late?: (n: Notice) => boolean; line: (n: Notice) => Part[]; under?: (n: Notice) => { text: string; gone?: boolean } | undefined; opens?: { link: string[]; query?: Params } }
declare module '../parts' {
  interface Places { notice: NoticeKind }
}

type Load = { state: 'idle' | 'loading' } | { state: 'ready'; notices: Notice[]; more: boolean } | { state: 'failed'; said: string };

@Component({
  selector: 'app-bell',
  imports: [State, Approvals, Count, Face, Glyph, Late, Pop, SameBell, SameUndo, Tile],
  styleUrl: './bell.css',
  encapsulation: ViewEncapsulation.None,
  template: `
    <button type="button" class="tool bell" #bb [attr.aria-label]="t('bell.label', '{n, plural, =0 {Notifications} other {Notifications, # unread}}', { n: unread() })" [title]="t('bell.title', 'Notifications')" aria-haspopup="dialog" [attr.aria-expanded]="panel.open()" (click)="toggle(bb)">
      <app-i m="bell" />@if (unread()) {<app-count [n]="unread() > 99 ? '99+' : unread()" tone="new" />}
    </button>
    <app-pop #panel look="pop bellpop" [role]="'dialog'" [label]="t('bell.title', 'Notifications')" align="right" (closed)="shut()">
      <div class="bp-h">
        <h2>{{ t('bell.title', 'Notifications') }}</h2>
        @if (unread()) {<span class="meta bp-n-said">{{ t('bell.unread', '{n, plural, one {# unread} other {# unread}}', { n: unread() }) }}</span>}
        @if ((unread() || others()) && load().state === 'ready') {<button type="button" class="btn quiet sm" (click)="readAll()"><app-i m="done" [s]="16" />{{ t('bell.read_all', 'Mark all read') }}</button>}
      </div>
      @if (apart) {
        <div class="bp-tabs">
          <div class="seg" role="tablist">@for (p of ['', 'apart']; track p) {<button type="button" role="tab" [class.on]="part() === p" [attr.aria-selected]="part() === p" (click)="turn(p)">{{ p ? apart() : t('bell.direct', 'Direct') }}@if (p && others()) {<app-count [n]="others() > 99 ? '99+' : others()" tone="new" />}</button>}</div>
          <button type="button" class="chip" [class.on]="only()" [attr.aria-pressed]="only()" (click)="only.set(!only()); again()">{{ t('bell.only_unread', 'Only unread') }}</button>
        </div>
      }
      @if (open$() && !part()) {
        @defer {<app-approvals [small]="true" (records)="asking.set($event)" />}
        @defer {<app-same-bell (went)="panel.close(false)" />}
      }
      @switch (load().state) {
        @case ('failed') {
          <app-state m="failed" tone="bad" [line]="said()" [flat]="true" [small]="true"><button type="button" class="btn sm" (click)="fetch()"><app-i m="refresh" [s]="16" />{{ t('common.try_again', 'Try again') }}</button></app-state>
        }
        @case ('ready') {
          @if (!notices().length) {
            @if (!asking().length) {<app-state class="bp-none" m="bell" [line]="t('bell.none', 'Nothing new')" [flat]="true" [small]="true" />}
          } @else {
            <ul class="bp-list" role="list">
              @for (n of grouped(); track n.id) {
                @if (older() === n.id) {<li class="bp-rule" role="separator"><span class="meta">{{ t('bell.older', 'Older') }}</span></li>}
                <li>
                  <button type="button" class="bp-n" [class.unread]="!n.read_at" (click)="open(n)" [attr.aria-label]="t('bell.notice', '{line}, {when}{unread, select, yes {, unread} other {}}', { line: aloud(n), when: when(n.created_at), unread: n.read_at ? 'no' : 'yes' })">
                    @if (n['actor_id.name']) {<app-face [name]="n['actor_id.name']" />} @else {<span class="bp-k"><app-i [m]="glyph(n)" [s]="16" /></span>}
                    <span class="bp-t">
                      @for (p of line(n); track $index) {@if (p.slot === 'actor') {<b>{{ firstName(n['actor_id.name'] ?? '') }}</b>} @else if (p.slot === 'record') {<span class="bp-r">@if (n.object && !facts[n.object]?.bare) {<app-tile [object]="n.object" size="xs" />}<span>{{ named(n) }}</span></span>} @else {{{ p.text }}}}
                      @if (late(n)) {<app-late class="bp-late">{{ when(n.due_date!) }}</app-late>}
                      @if (n.about) {<span class="bp-b">{{ called(n.about) }}</span>}
                      @if (under(n); as u) {@if (u.gone) {<s class="bp-b">{{ u.text }}</s>} @else {<span class="bp-b">{{ u.text }}</span>}}
                    </span>
                    <time [attr.datetime]="n.created_at">{{ when(n.created_at) }}</time>
                  </button>
                  @if (n.merge_id) {<app-same-undo [merge]="n.merge_id" (undone)="fetch()" />}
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
    </app-pop>
  `,
})
export class Bell {
  private readonly api = inject(Api);
  private readonly router = inject(Router);
  protected readonly when = when;
  protected readonly t = t;
  protected readonly facts = app.objects;
  protected readonly called = called;
  protected readonly unread = this.api.unread;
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
  protected readonly more = computed(() => this.load().state === 'ready' && (this.load() as { more: boolean }).more);
  protected readonly said = computed(() => (this.load().state === 'failed' ? (this.load() as { said: string }).said : ''));

  constructor() {
    if (!this.api.browser) return;
    const stop = this.api.onChange(object => (object === 'notification' || object === '*') && this.open$() && this.live());
    effect(onCleanup => onCleanup(() => stop()));
    afterNextRender(() => this.tapped() && this.toggle(this.button().nativeElement));
  }

  async fetch(older = false) {
    const mine = ++this.asked, sent = this.api.askUnread(), shown = this.notices();
    if (this.load().state !== 'ready') this.load.set({ state: 'loading' });
    try {
      const [page] = await Promise.all([this.api.bell(older ? shown.at(-1)?.id : 0, this.apart ? this.part() || 'direct' : '', this.only()), app.parts['bell']?.()]);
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
    if (this.open$()) this.fetch();
  }
  protected shut() { this.open$.set(false); }

  protected firstName(name: string) { return first(name); }
  protected named(n: Notice) { return n.subject || called(n.name ?? ''); }
  protected late(n: Notice) { return !!partOf('notice', n.kind)?.late?.(n); }
  protected readonly older = computed(() => {
    const all = this.grouped();
    let at = all.length;
    while (at > 0 && all[at - 1].read_at && daysTo(all[at - 1].created_at) < 0) at--;
    return at > 0 && at < all.length ? all[at].id : undefined;
  });
  private urgent(n: Notice) { return !n.read_at && this.late(n); }
  protected line(n: Notice & { also?: Notice[] }): Part[] {
    const kind = partOf('notice', n.kind), hook = this.hook(n);
    if (kind) return kind.line(n);
    if (hook) return parts('bell.hook_paused', '{name} is paused: its calls failed for a day', { name: hook.hook });
    if (n.page) return n.page.startsWith('/setup/mail') ? parts('bell.ask_address', '{actor} asks you to allow letters to {address}', { actor: slot('actor'), address: new URLSearchParams(n.page.split('?')[1]).get('allow') }) : parts('bell.ask_flow', '{actor} asks you to have a flow call an outside address', { actor: slot('actor') });
    if (n.kind === 'flow' && !n.record_id) return parts('bell.flow', 'A flow tells you');
    return parts('bell.line', '{kind, select, mentioned {{times, plural, =0 {{actor} mentioned you on {record}} other {{actor} mentioned you # times on {record}}}} assigned {{by, select, yes {{actor} gave you {record}} other {{record} is yours now}}} followed {{times, plural, =0 {{actor} updated {record}} other {{actor} made # changes to {record}}}} approval {{actor} asks you to approve {record}} flow {A flow: {record}} import {The move: {record}} failed_job {Didn’t finish: {record}} report {{by, select, yes {{actor} sent you {record}} other {Your report {record} is ready}}} merged {A rule merged a duplicate into {record}} other {{actor} {record}}}',
      { kind: n.kind, by: n['actor_id.name'] ? 'yes' : 'no', times: n.also?.length ? n.also.length + 1 : 0, actor: slot('actor'), record: slot('record') });
  }
  protected hook(n: Notice) { return n.kind === 'failed_job' && n.body?.startsWith('{"hook"') ? (JSON.parse(n.body) as { hook: string; id: number }) : undefined; }
  protected aloud(n: Notice & { also?: Notice[] }) {
    const words = this.line(n).map(p => (p.slot === 'actor' ? first(n['actor_id.name'] ?? '') : p.slot === 'record' ? this.named(n) : p.text)).join('');
    return [words, n.about ? called(n.about) : '', this.under(n)?.text].filter(Boolean).join(' ');
  }
  protected glyph(n: Notice) { return partOf('notice', n.kind)?.glyph ?? (this.hook(n) ? 'out' : ({ report: 'report', merged: 'merge' } as Record<string, Meaning>)[n.kind] ?? 'bell'); }
  protected under(n: Notice) {
    const kind = partOf('notice', n.kind);
    return kind ? kind.under?.(n) : n.body && !this.hook(n) && !n.page ? { text: n.body } : undefined;
  }

  protected async open(n: Notice & { also: Notice[] }) {
    const ids = [n, ...n.also].filter(x => !x.read_at).map(x => x.id);
    if (ids.length) {
      this.load.update(l => (l.state === 'ready' ? { ...l, notices: l.notices.map(x => (ids.includes(x.id) ? { ...x, read_at: new Date().toISOString() } : x)) } : l));
      if (this.part()) this.others.update(n => Math.max(0, n - ids.length));
      else this.api.tookUnread(this.api.askUnread(), Math.max(0, this.unread() - ids.length));
      for (const id of ids) this.api.read(id).catch(() => this.api.countUnread());
    }
    this.panel().close(false);
    if (n.object && n.record_id != null) this.router.navigate(['/o', n.object, n.record_id]);
    else if (n.report_id != null) this.router.navigate(['/reports', n.report_id]);
    else if (n.page) this.router.navigateByUrl(n.page);
    else {
      const hook = this.hook(n), opens = hook ? { link: ['/setup/api'], query: { hook: hook.id } } : partOf('notice', n.kind)?.opens;
      if (opens) this.router.navigate(opens.link, { queryParams: opens.query });
    }
  }

  protected async readAll() {
    const was = this.load(), unread = this.unread();
    const now = new Date().toISOString();
    this.load.update(l => (l.state === 'ready' ? { ...l, notices: l.notices.map(x => ({ ...x, read_at: x.read_at ?? now })) } : l));
    this.api.tookUnread(this.api.askUnread(), 0);
    this.others.set(0);
    this.shown = ++this.asked;
    try {
      await this.api.read();
    } catch {
      this.load.set(was);
      this.api.tookUnread(this.api.askUnread(), unread);
    }
  }
}
