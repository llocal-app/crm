import { Component, ViewEncapsulation, computed, effect, inject, input, signal, untracked } from '@angular/core';
import { RouterLink } from '@angular/router';
import { Api, Hit, refusal } from './base/api';
import { dayTime, list, span, when } from './base/format';
import { Dialog } from './base/form/form';
import { Lookup } from './base/form/input';
import { Glyph, Info, Late, Meaning, Tile } from './base/marks/marks';
import { State } from './base/marks/state';
import { t } from './base/i18n';
import { AlertLine, AlertLog, SetupApi, SlackReading, SlackRoom } from './base/setup/api';
import { Toasts } from './ui';

const kindGlyph: Record<SlackRoom['kind'], Meaning> = { shared: 'company', mpim: 'people', internal: 'chat' };
const kindWord = (k: SlackRoom['kind']) =>
  ({ shared: () => t('slack.kind_shared', 'Shared with another company'), mpim: () => t('slack.kind_mpim', 'Group message'), internal: () => t('slack.kind_own', 'Your company’s own') })[k]();
/** A channel by its name; a group message by who is in it, which Slack's own name for it lists (mpdm-maya--dana--li-1). */
export const roomName = (r: SlackRoom) => (r.kind === 'mpim' ? list(r.name.replace(/^mpdm-|-\d+$/g, '').split('--').filter(Boolean)) : '#' + r.name);

/**
 * The conversations the company's Slack app is in, on Slack's card: each with its kind, who
 * is outside in it, the account it lands on and why, and how its reading stands; tied to an
 * account, never read, or left to its members' domains, each a press.
 */
@Component({
  selector: 'app-slack-rooms',
  styleUrl: './crm/slack.css',
  encapsulation: ViewEncapsulation.None,
  imports: [Dialog, Glyph, Info, Late, Lookup, RouterLink, State, Tile],
  // Until Slack is connected and tested at the CRM's end too, nothing is read, so nothing is said.
  host: { class: 'sl', '[hidden]': 'reading() && !reading()!.ready' },
  template: `
    <h3 class="sl-h">{{ t('slack.conversations', 'Conversations') }}<app-info [text]="t('slack.conversations_about', 'The CRM reads the conversations its app is in. One with people from another company lands on the account their email domain belongs to: by domain. Any of them can be tied to an account: by hand.')" />
      @if (reading(); as d) {@if (d.rooms.length) {<span class="meta">{{ t('slack.n_read', '{n, plural, =0 {None read yet} one {# read} other {# read}}', { n: read() }) }}</span>}}</h3>
    @if (failed(); as text) {
      <app-state m="failed" tone="bad" [line]="text" [small]="true" [flat]="true"><button type="button" class="btn sm" (click)="load()"><app-i m="refresh" [s]="16" />{{ t('common.try_again', 'Try again') }}</button></app-state>
    } @else if (!reading()) {
      <div class="sl-rooms" role="status" [attr.aria-label]="t('common.loading', 'Loading')">@for (w of [38, 52, 30]; track w) {<div class="sl-r"><span class="skel sq24"></span><span class="skel" [style.width.%]="w"></span></div>}</div>
    } @else if (!reading()!.rooms.length) {
      <app-state m="chat" [line]="t('slack.none', 'The app isn’t in any conversation yet')" [small]="true" [flat]="true">
        <p class="meta">{{ t('slack.invite_how', 'In each channel to read, send this line, then press Test to see it here. A channel shared with a customer lands on their account.') }}</p>
        <div class="cx-copy sl-inv"><code>{{ invite() }}</code><button type="button" class="btn sm" [class.primary]="!calm()" [attr.aria-label]="t('slack.copy_invite', 'Copy the line')" (click)="copy(invite())"><app-i m="copy" [s]="16" />{{ t('common.copy', 'Copy') }}</button></div>
      </app-state>
    } @else {
      <ul class="sl-rooms" [attr.aria-label]="t('slack.conversations', 'Conversations')">
        @for (r of reading()!.rooms; track r.id) {
          <li class="sl-r" [class.rest]="!r.reads" [attr.aria-label]="name(r)">
            <span class="sl-k" [title]="kindWord(r.kind)"><app-i [m]="kindGlyph[r.kind]" [s]="16" /></span>
            <span class="sl-n"><b>{{ name(r) }}@if (r.is_private && r.kind !== 'mpim') {<app-i m="internal" [s]="14" [title]="t('slack.private', 'Private')" />}</b>
              <span class="meta sl-o"><span>{{ kindWord(r.kind) }}</span>@for (d of domains(r).shown; track d) {<span class="sl-d">{{ d }}</span>}@if (domains(r).more; as n) {<span class="sl-d">{{ domains(r).shown.length ? t('slack.n_more', '{n} more', { n }) : t('slack.n_outside', '{n} outside', { n }) }}</span>}</span></span>
            <span class="sl-a">
              @if (r.account_id && r.reason !== 'off') {
                <a class="rchip" [routerLink]="['/o', 'account', r.account_id]"><app-tile object="account" size="xs" /><span>{{ r['account_id.name'] }}</span></a>
                <span class="meta">{{ r.reason === 'put' ? t('slack.by_hand', 'by hand') : t('slack.by_domain', 'by domain') }}</span>
              } @else if (r.reason === 'off') {
                <span class="sl-rest"><app-i m="blocks" [s]="14" />{{ t('slack.never', 'Never read') }}</span>
              } @else {
                <span class="sl-rest">{{ t('slack.not_read', 'Not read') }}</span>
                @if (r.kind === 'internal') {<app-info [text]="t('slack.own_about', 'Tied to an account, everything said in this channel is kept on it, your colleagues’ words too.')" />}
              }
            </span>
            <span class="sl-s">
              @if (r.error) {<app-late>{{ r.error }}</app-late>}
              @else if (r.filling) {<span class="sl-busy"><span class="dots" aria-hidden="true"><i></i><i></i><i></i></span>{{ t('slack.reading_back', 'Reading back') }}</span>}
              @else if (r.reads && r.read_at) {<span class="meta">{{ readAgo(r.read_at) }}</span>}
              @else if (r.reads) {<span class="meta">{{ t('slack.not_yet', 'Not read yet') }}</span>}
              @if (r.reads && r.kept) {<span class="meta">{{ t('slack.kept', '{n, plural, one {# message kept} other {# messages kept}}', { n: r.kept }) }}</span>}
            </span>
            <span class="sl-do">
              <button type="button" class="btn sm" [class.quiet]="r.reads" (click)="tying.set(r)">{{ r.account_id && r.reason === 'put' ? t('slack.tie_other', 'Another account') : t('slack.tie', 'Tie to an account') }}</button>
              @if (r.reason !== 'off' && (r.reads || r.kind !== 'internal')) {<button type="button" class="btn quiet sm" (click)="put(r, { off: true })">{{ t('slack.never_read', 'Never read') }}</button>}
              @if (r.kind !== 'internal' && (r.reason === 'put' || r.reason === 'off')) {<button type="button" class="btn quiet sm" (click)="put(r, { auto: true })">{{ t('slack.auto', 'Let its domains decide') }}</button>}
            </span>
          </li>
        }
      </ul>
      <p class="sl-more"><span>{{ t('slack.invite_more', 'Another channel to read: send this line in it') }}</span><code>{{ invite() }}</code><button type="button" class="btn quiet sm" [attr.aria-label]="t('slack.copy_invite', 'Copy the line')" (click)="copy(invite())"><app-i m="copy" [s]="16" />{{ t('common.copy', 'Copy') }}</button></p>
    }
    <app-dialog [open]="!!tying()" (closed)="tying.set(undefined); refused.set('')">
      <h2 head>{{ t('slack.tie_head', 'Tie {name} to an account', { name: tying() ? name(tying()!) : '' }) }}</h2>
      <div class="dialog-body sl-tie">
        @if (tying()?.kind === 'internal') {<p class="cx-note"><app-i m="info" [s]="14" />{{ t('slack.own_kept', 'Everything said in {name} from now on is kept on the account, your colleagues’ words too.', { name: name(tying()!) }) }}</p>}
        <label class="meta" for="sl-pick">{{ t('slack.tie_where', 'Its threads land on this account’s timeline') }}</label>
        @if (tying()) {<app-lookup object="account" for="sl-pick" [autofocus]="true" [recents]="true" [invalid]="!!refused()" (picked)="tie($event)" />}
        @if (refused(); as e) {<app-late>{{ e }}</app-late>}
      </div>
    </app-dialog>
  `,
})
export class SlackRooms {
  /** The name the app has in Slack, which the line that invites it names. */
  readonly appName = input.required<string>();
  /** Another filled button is on the page: Copy stands back. */
  readonly calm = input(false);
  protected readonly t = t;
  protected readonly kindGlyph = kindGlyph;
  protected readonly kindWord = kindWord;
  protected readonly name = roomName;
  private readonly api = inject(Api);
  private readonly setup = inject(SetupApi);
  private readonly toasts = inject(Toasts);
  protected readonly reading = signal<SlackReading | undefined>(undefined);
  protected readonly failed = signal('');
  protected readonly tying = signal<SlackRoom | undefined>(undefined);
  protected readonly refused = signal('');
  protected readonly read = computed(() => (this.reading()?.rooms ?? []).filter(r => r.reads).length);
  protected readonly invite = computed(() => `/invite @${this.appName()}`);

  constructor() {
    this.load();
    const stop = this.api.onChange(object => (object === 'connection' || object === '*') && this.load());
    effect(onCleanup => onCleanup(stop));
  }
  async load() {
    this.failed.set('');
    try {
      this.reading.set(await this.setup.slackReading());
    } catch (e) {
      if (!this.reading()) this.failed.set(refusal(e).lines[0].text);
    }
  }
  /** Who is outside in it: their email domains, and how many more, or how many Slack hides. */
  protected domains(r: SlackRoom) {
    const all = [...new Set(r.outside.filter(a => a.includes('@')).map(a => a.split('@')[1].toLowerCase()))], hidden = r.outside.filter(a => !a.includes('@')).length;
    return { shown: all.slice(0, 2), more: all.slice(2).length + hidden };
  }
  protected readAgo(at: string) {
    const m = (Date.now() - Date.parse(at)) / 60_000;
    return m < 1 ? t('slack.read_now', 'Read just now') : m < 1440 ? t('slack.read_ago', 'Read {ago} ago', { ago: span(m) }) : t('slack.read_on', 'Read {when}', { when: when(at) });
  }
  protected copy(text: string) { navigator.clipboard.writeText(text).then(() => this.toasts.show(t('common.copied', 'Copied'))); }

  private took(r: SlackRoom) { this.reading.update(d => d && { ...d, rooms: d.rooms.map(x => (x.id === r.id ? r : x)) }); }
  protected async put(r: SlackRoom, tie: { off: true } | { auto: true }) {
    try {
      this.took(await this.setup.tieSlack(r.id, tie));
      this.toasts.show('off' in tie ? t('slack.off_done', '{name} is never read now. What it kept stays.', { name: this.name(r) }) : t('slack.auto_done', 'Its members’ domains decide where {name} lands', { name: this.name(r) }));
    } catch (e) {
      this.toasts.show(refusal(e).lines[0].text);
    }
  }
  protected async tie(hit: Hit | null) {
    const r = this.tying();
    if (!hit || !r) return;
    this.refused.set('');
    try {
      this.took(await this.setup.tieSlack(r.id, { account_id: hit.id }));
      this.tying.set(undefined);
      this.toasts.show(t('slack.tied', '{name} lands on {account} now', { name: this.name(r), account: hit.name }));
    } catch (e) {
      this.refused.set(refusal(e).lines.map(l => l.text).join(' '));
    }
  }
}

/** Each state of a line, as its chip names it. */
const states = (): [string, string][] => [['', t('alerts.all', 'All')], ['failed', t('alerts.failed', 'Failed')], ['held', t('alerts.held', 'Held back')]];

/**
 * The alert log: what the CRM posted to Slack, newest first, each line whether Slack took it
 * (and why not, in its words), about which record, from which flow or person, where it went
 * and when, with the way to it in Slack. A hundred at a time.
 */
@Component({
  selector: 'app-setup-alerts',
  styleUrl: './crm/slack.css',
  encapsulation: ViewEncapsulation.None,
  imports: [Glyph, Info, Late, RouterLink, State, Tile],
  template: `
    <a class="back" routerLink="/setup/connections"><app-i m="back" [s]="14" [b]="true" />{{ t('setup.page.connections', 'Connections') }}</a>
    <header class="su-head al-head"><h1>{{ t('alerts.title', 'Alert log') }}</h1><app-info [text]="t('alerts.about', 'Every message the CRM posted to Slack, from a flow or from someone: whether Slack took it, and why not. A flow told to post at most once a day for a record holds back the rest, and they are here too.')" />
      @if (log()?.failed_last_day; as n) {<app-late>{{ t('alerts.failed_day', '{n, plural, one {# failed in the last day} other {# failed in the last day}}', { n }) }}</app-late>}</header>
    <nav class="fwl-only" [attr.aria-label]="t('alerts.which', 'Which alerts')">
      @for (s of states(); track s[0]) {<a class="chip" routerLink="." [queryParams]="{ state: s[0] || null }" [class.on]="state() === s[0]" [attr.aria-current]="state() === s[0] ? 'page' : null">@if (s[0] === 'failed') {<app-i m="late" [s]="14" />} @else if (s[0] === 'held') {<app-i m="blocks" [s]="14" />}{{ s[1] }}</a>}
    </nav>
    @if (failed(); as text) {
      <app-state m="failed" tone="bad" [line]="text"><button type="button" class="btn" (click)="load()"><app-i m="refresh" [s]="18" />{{ t('common.try_again', 'Try again') }}</button></app-state>
    } @else if (!log()) {
      <div class="sheet" role="status" [attr.aria-label]="t('common.loading', 'Loading')">@for (r of [0, 1, 2]; track r) {<div class="skel-r"><span class="skel" style="width:64px"></span><span class="skel sq24"></span><span class="skel" [style.width.%]="24 + r * 8"></span></div>}</div>
    } @else if (!log()!.lines.length) {
      <app-state m="send" [line]="none()">@if (!state()) {<a class="btn primary" routerLink="/setup/flows">{{ t('alerts.to_flows', 'Slack alerts in Flows') }}</a>}</app-state>
    } @else {
      <ul class="sheet al" [attr.aria-label]="t('alerts.title', 'Alert log')">
        @for (l of log()!.lines; track l.id) {
          <li class="al-l" [class.bad]="l.state === 'failed'">
            <span class="al-m">
              @switch (l.state) {
                @case ('sent') {<span class="al-ok"><app-i m="done" [s]="14" [b]="true" />{{ t('alerts.sent', 'Sent') }}</span>}
                @case ('failed') {<app-late>{{ t('alerts.failed', 'Failed') }}</app-late>}
                @default {<span class="al-held"><app-i m="blocks" [s]="14" />{{ t('alerts.held', 'Held back') }}</span>}
              }
            </span>
            <div class="al-x">
              <p class="al-t">@if (l.record_id && l.object) {<a class="rchip" [routerLink]="['/o', l.object, l.record_id]"><app-tile [object]="l.object" size="xs" /><span>{{ l['record_id.name'] }}</span></a>} @else {<span class="meta">{{ t('alerts.gone', 'A record that is gone') }}</span>}
                <span class="al-to">{{ t('alerts.to', 'to {where}', { where: l.to_name }) }}</span></p>
              <p class="al-s meta">@if (l.flow_id) {<a [routerLink]="['/setup', 'flows', l.flow_id]"><app-i m="flow" [s]="14" />{{ l['flow_id.name'] }}</a>} @else if (l['sent_by.name']; as who) {<span>{{ l.through ? t('alerts.through', '{who}, through {agent}', { who, agent: l.through }) : who }}</span>}<time>{{ dayTime(l.sent_at) }}</time></p>
              @if (l.state !== 'sent' && l.error) {<p class="al-why">{{ l.error }}</p>}
            </div>
            @if (l.slack_url) {<a class="btn quiet sm al-open" [href]="l.slack_url" target="_blank" rel="noopener noreferrer"><app-i m="out" [s]="16" />{{ t('alerts.open', 'Open in Slack') }}</a>}
          </li>
        }
      </ul>
      @if (log()!.more) {<div class="al-more"><button type="button" class="btn" [disabled]="loading()" (click)="more()">{{ t('alerts.more', 'More') }}</button></div>}
    }
  `,
})
export class SetupAlerts {
  /** Which lines: '' for all, failed or held. */
  readonly state = input('');
  protected readonly t = t;
  protected readonly states = states;
  protected readonly dayTime = dayTime;
  private readonly api = inject(Api);
  private readonly setup = inject(SetupApi);
  private readonly toasts = inject(Toasts);
  protected readonly log = signal<AlertLog | undefined>(undefined);
  protected readonly failed = signal('');
  protected readonly loading = signal(false);
  protected readonly none = computed(() =>
    this.state() === 'failed' ? t('alerts.none_failed', 'Nothing failed') : this.state() === 'held' ? t('alerts.none_held', 'Nothing was held back') : t('alerts.none', 'Nothing has been posted to Slack yet'));

  constructor() {
    effect(() => {
      this.state();
      if (this.api.browser) untracked(() => this.load());
    });
  }
  protected async load() {
    this.failed.set('');
    this.log.set(undefined);
    try {
      this.log.set(await this.setup.slackAlerts(this.state()));
    } catch (e) {
      this.failed.set(refusal(e).lines[0].text);
    }
  }
  /** The next hundred, before the last line shown. */
  protected async more() {
    const was = this.log()!;
    this.loading.set(true);
    try {
      const next = await this.setup.slackAlerts(this.state(), was.lines.at(-1)!.id);
      this.log.set({ ...next, lines: [...was.lines, ...next.lines] as AlertLine[] });
    } catch (e) {
      this.toasts.show(refusal(e).lines[0].text);
    } finally {
      this.loading.set(false);
    }
  }
}
