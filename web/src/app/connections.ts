import { HttpClient } from '@angular/common/http';
import { Component, Injector, ViewEncapsulation, afterEveryRender, afterNextRender, computed, effect, inject, input, output, signal, untracked } from '@angular/core';
import { ActivatedRoute, Router, RouterLink } from '@angular/router';
import { Api, Rec, refusal } from './base/api';
import { whyRefused } from './base/came-back';
import { dayIn, dayTime, list, since, when } from './base/format';
import { plural } from './plural';
import { Dialog } from './base/form/form';
import { Add, Face, Glyph, Info, Late, Meaning, Share } from './base/marks/marks';
import { LinkMark } from './base/marks/marks-setup';
import { Secret } from './base/marks/secret';
import { State } from './base/marks/state';
import { App, Box, Channel, Conn, Connections as Data, Failure, MailApi, MailSettings, MyCapture, ZoomPeople, backKey, systemName } from './mail-api';
import { Chips } from './crm/capture';
import { Toasts } from './ui';
import { t } from './base/i18n';
import { AgentLine, pieces } from './base/agent/line';
import { SlackRooms } from './slack';
import { PasswordApi } from './base/mail/api';
import { ByPassword } from './base/mail/password';
import { WritesAs } from './base/mail/writes';

/** What was granted, in words: what each system calls it is behind the word. */
const grants: [RegExp, string[]][] = [
  [/gmail\.readonly|Mail\.Read/i, ['Read mail']], [/gmail\.send|Mail\.Send/i, ['Send mail']], [/calendar\.events|Calendars\./i, ['Calendar']], [/freebusy/i, ['Free and busy']], [/^mail$/, ['Read mail', 'Send mail']], [/^calendar$/, ['Calendar']],
  [/^(openid|email|profile|User\.Read)$/, ['Know who signed in']], [/^offline_access$/, ['Stay connected']],
  [/^chat:write/, ['Post messages']], [/^users:read/, ['Know people by email']], [/^user:read:list_users/, ['See users']], [/^user:read:user/, ['See a user']], [/^commands$/, ['/crm']], [/^links:/, ['Link previews']], [/^channels:read$/, ['See channels']],
  [/^meeting:write/, ['Make meetings']], [/^meeting:update/, ['Move meetings']], [/^meeting:delete/, ['Cancel meetings']],[/participants|^report:read/, ['Who came']], [/^cloud_recording/, ['Recordings']],
];
const granted = (scopes: string[]) => [...new Set(scopes.flatMap(s => grants.find(g => g[0].test(s))?.[1] ?? []))];
/** Each permission in words beside its name at the provider, as its console lists it and searches by. */
const scoped = (scopes: string[]) => scopes.map(s => [grants.find(g => g[0].test(s))?.[1][0] ?? s, s.replace('https://www.googleapis.com/auth/', '').replace(/^email$/, 'userinfo.email')] as const);
/**
 * Making the company's app, for someone who has never opened a developer console: each step
 * where to press and what to choose, with a button to the right page there, and what to paste.
 */
type How = { say: string; open?: [string, string][]; paste?: 'name' | 'return' | 'scopes' | 'manifest'; fields?: [string, string][] };
const apis = (): [string, string][] => [[t('google.open_gmail', 'Open the Gmail API'), 'https://console.cloud.google.com/apis/library/gmail.googleapis.com'], [t('google.open_calendar', 'Open the Calendar API'), 'https://console.cloud.google.com/apis/library/calendar-json.googleapis.com']];
/** Google's app for one person alone: its Personal type, which nobody checks and which never ends. */
const howAlone = (): How[] => [
  { say: t('google.personal_open', 'Sign in to Google as the gmail.com address you write from: only that one can connect. On this page of Google’s, press Personal mode onboarding page.'), open: [[t('google.personal_page', 'Open Google’s page'), 'https://support.google.com/cloud/answer/15544987']] },
  { say: t('google.personal_client', 'Application type: Web application. Under Authorized redirect URIs press Add URI and paste this. Leave “Use this client for an AI-powered agent” unticked. Press Create, then Download JSON at once: Google shows its secret only then, and puts the file in your Downloads.'), paste: 'return' },
  { say: t('google.enable', 'In the project that made, press Enable on the Gmail API, then on the Google Calendar API.'), open: apis() },
];
const how: Record<string, How[]> = {
  google: [
    { say: 'Make a project for the CRM, or pick one the company keeps for it. Any name will do.', open: [['Open Google Cloud', 'https://console.cloud.google.com/projectcreate']] },
    { say: 'Press Enable on the Gmail API, then on the Google Calendar API.', open: apis() },
    { say: 'Press Get started and fill in each part in turn, then press Create. A project that has a sign-in screen already: give it this name under Branding.', open: [['Open the sign-in setup', 'https://console.cloud.google.com/auth/overview']], paste: 'name',
      fields: [['App information', 'This name, and your own address as the user support email.'], ['Audience', 'Internal when every mailbox is in the Google Workspace the project is in. For several people with gmail.com addresses pick External, and once the app is made press Publish app under Audience: until then each must connect again every 7 days. External too when the project is in another organisation, and never Make internal then: Google would refuse the mailboxes.'],
        ['Contact information', 'Your own address: Google writes there about the app.'], ['Finish', 'Tick that you agree to Google’s User Data Policy.']] },
    { say: 'Press Add or remove scopes, paste these under Manually add scopes, then Update and Save.', open: [['Open Data access', 'https://console.cloud.google.com/auth/scopes']], paste: 'scopes' },
    { say: 'Press Create client. Application type: Web application. Under Authorized redirect URIs press Add URI and paste this. Leave “Use this client for an AI-powered agent” unticked. Press Create, then Download JSON at once: Google shows its secret only then, and puts the file in your Downloads.', open: [['Open Clients', 'https://console.cloud.google.com/auth/clients/create']], paste: 'return' },
  ],
  microsoft: [
    { say: 'Press New registration and give the app this name. Supported account types: Accounts in this organizational directory only.', open: [['Open Microsoft Entra', 'https://entra.microsoft.com/#view/Microsoft_AAD_RegisteredApps/ApplicationsListBlade']], paste: 'name' },
    { say: 'Redirect URI: pick Web and paste this. Press Register.', paste: 'return' },
    { say: 'Under API permissions press Add a permission, Microsoft Graph, Delegated permissions, and tick these. Then press Grant admin consent.', paste: 'scopes' },
  ],
  slack: [
    { say: 'In Create new app, press Paste a manifest, then Continue. Paste this over what is in the editor, pick your workspace, and press Next.', open: [['Open Slack', 'https://api.slack.com/apps?new_app=1']], paste: 'manifest' },
    { say: 'On Review your app, press Create and Install: Slack makes the app and installs it at once. Where your workspace asks an admin to approve apps, it waits for them.' },
  ],
  zoom: [
    { say: 'Pick Server-to-Server OAuth App, press Create, and give it this name. Making it needs a Zoom admin.', open: [['Open Zoom Marketplace', 'https://marketplace.zoom.us/develop/create']], paste: 'name' },
    { say: 'On Information, fill in a short description, the company’s name, and the developer contact’s name and email: Zoom activates the app only with them.' },
    { say: 'On Scopes press Add Scopes, search for each of these by Zoom’s name for it, and add it. Then on Activation press Activate your app.', paste: 'scopes' },
  ],
};
/** Which step of a guide each field is on: a refusal about a field keeps its step the one shown. */
const fieldStep: Record<string, string> = { client_file: 'file', tenant: 'ids', bot_token: 'secrets', signing_secret: 'secrets', account_id: 'zoomids', client_secret: 'zoomids', url: 'channel', name: 'channel' };
/** A Slack app's id, alone or in the address of one of its pages, as the server takes it. */
const slackApp = /(?:^|\/)(A[0-9A-Z]{8,14})(?:$|[/?#])/;
const free = /@(gmail|googlemail)\.com$/i;
/** Where mail and calendars come from; Slack and Zoom are joined in Setup, not as a mailbox. */
const mailKinds = ['google', 'microsoft', 'imap', 'standin'];
/** A stretch the CRM reads again by itself waits; one it gave up on, or any on a connection that is failing, is failed. */
const waits = (c: Conn, f: Failure) => !!f.retry_at && c.state === 'connected';
const linkOf = (c: Conn) => (c.state === 'connected' ? (c.failures.some(f => !waits(c, f)) || c.mailboxes.some(m => m.error) ? 'broken' : 'ok') : c.state === 'reconnect' ? 'you' : c.state === 'failing' ? 'broken' : 'off');
/** What kind of thing each system carries, drawn beside its link. */
const kindOf: Record<string, Meaning> = { google: 'mail', microsoft: 'mail', imap: 'mail', standin: 'mail', support: 'case', slack: 'chat', teams: 'chat', zoom: 'meeting' };

/** What a stretch that failed could not read, as one sentence for each kind of stream. */
const unread = (f: Failure, from: string, to: string) =>
  f.stream === 'meetings' ? `Couldn’t read meetings ${from} to ${to}` : f.stream === 'calendar' ? `Couldn’t read the calendar ${from} to ${to}` : `Couldn’t read mail ${from} to ${to}`;

/**
 * A stretch of a sync that failed: waiting, in amber, while the CRM reads it again by itself;
 * failed, in red with Try again, once it gave up or its connection fails. Never both. Either
 * way why is said under it, in the provider's own words.
 */
@Component({
  selector: 'app-stretch',
  imports: [Glyph, Late],
  host: { class: 'cx-fail' },
  template: `
    @let f = failure();
    @if (waiting()) {<span class="cx-wait"><app-i m="wait" [s]="14" [b]="true" />{{ unread(f, dayIn(f.slice_from), dayIn(f.slice_to)) }} · again {{ when(f.retry_at!) }}</span>}
    @else {<app-late>{{ unread(f, dayIn(f.slice_from), dayIn(f.slice_to)) }}</app-late><span class="grow"></span>
      <button type="button" class="btn sm" (click)="retry.emit(f)"><app-i m="refresh" [s]="16" />Try again</button>}
    @if (f.error) {<span class="cx-reason">{{ f.error }}</span>}
  `,
})
export class Stretch {
  readonly failure = input.required<Failure>();
  readonly waiting = input.required<boolean>();
  readonly retry = output<Failure>();
  protected readonly when = when;
  protected readonly dayIn = dayIn;
  protected readonly unread = unread;
}

/**
 * One connected mailbox: its link mark and address, what it is joined to, how its reading
 * stands (working, needs its person, failing and why), what was granted, and each stretch of
 * a sync that failed with Try again.
 */
@Component({
  selector: 'app-mailbox',
  imports: [Add, Chips, Face, Glyph, Info, Late, LinkMark, Share, Stretch, WritesAs],
  template: `
    @let c = conn();
    <div class="cx-box" [class.gone]="c.state === 'disconnected'">
      <app-link [state]="link()" />
      <div class="cx-who"><b>@for (p of pieces(c.account); track $index) {{{ p }}<wbr />}</b>
        <span class="meta">{{ systemName(c.system) }}@if (who() && c['user_id.name']) { · {{ c['user_id.name'] }}}@for (m of c.mailboxes; track m.id) {@if (m.kind === 'support') { · Support}}</span></div>
      <span class="grow"></span>
      @switch (c.state) {
        @case ('connected') {
          @if (link() !== 'ok') {<app-late>Failing</app-late>} @else if (waiting()) {<span class="cx-waits"><app-i m="wait" [s]="14" [b]="true" />Waiting</span>} @else if (c.system === 'standin') {<span class="cx-prac"><span class="chip ml-prac">{{ t('mail.practice', 'Practice') }}</span>{{ t('mail.goes_nobody', 'goes to nobody') }}</span>} @else {<span class="cx-ok"><app-i m="done" [s]="14" [b]="true" />Working</span>}
        }
        @case ('reconnect') {<span class="cx-you"><app-face [name]="api.me()?.name" [yours]="true" />Needs you</span>}
        @case ('failing') {<app-late>Failing</app-late>}
        @default {<span class="meta">Disconnected {{ when(c.disconnected_at ?? c.connected_at) }}</span>}
      }
    </div>
    @if (c.state === 'disconnected' && c.error) {<p class="cx-why"><app-i m="late" [s]="14" [b]="true" />{{ c.error }}</p>}
    @if (c.state !== 'disconnected') {
      @if (c.system === 'standin') {<p class="cx-note"><app-i m="info" [s]="14" />{{ t('connections.practice_said', 'What you send from it is kept on the record and goes to nobody. To connect your own, disconnect it first.') }}</p>}
      @if (c.error) {<p class="cx-why"><app-i m="late" [s]="14" [b]="true" />{{ c.error }}</p>}
      @for (m of c.mailboxes; track m.id) {
        @if (m.error) {<p class="cx-why"><app-i m="late" [s]="14" [b]="true" />{{ m.error }}</p>}
        <p class="cx-facts"><span>{{ plural(m.kept_threads, 'thread') }} kept</span><span>{{ m.synced_at ? 'Checked ' + dayTime(m.synced_at) : 'Not checked yet' }}</span>
          @if (filling(m); as p) {<span class="cx-fill"><app-share [p]="p" />First sync {{ p }}%</span>}</p>
        @if (!who() && m.kind === 'personal') {
          @if (c.system === 'imap') {<app-writes-as [mailbox]="m.id" [own]="m.address" [gmail]="c.granted.includes('vouched')" [addresses]="m.sends_as" />}
          @else if (m.sends_as.length > 1 || c.system === 'google') {
            <div class="cx-as" role="group" [attr.aria-label]="t('mail.writes_as', 'Writes as')"><span class="cx-l">{{ t('mail.writes_as', 'Writes as') }}<app-info [text]="t('mail.writes_as_about', 'A new mail goes from the first, an answer from the address it was written to.')" /></span>
              @for (s of m.sends_as; track s.address) {<span class="chip" [title]="s.name">{{ s.address }}</span>}
              @if (c.system === 'google') {<a class="addb" [href]="'https://mail.google.com/mail/?authuser=' + c.account + '#settings/accounts'" target="_blank" rel="noopener noreferrer" [title]="t('mail.write_as_about', 'In Gmail’s settings, under Send mail as. It is here a minute after.')"><app-add>{{ t('mail.write_as', 'Address, in Gmail') }}</app-add></a>}</div>
          }
          @if (m.free || m.strangers) {
            <div class="cx-as"><span class="cx-l">{{ t('capture.strangers', 'Strangers’ mail') }}<app-info [text]="t('capture.strangers_about', 'Mail with someone who isn’t in the CRM. With people who are, it is kept either way.')" /></span>
              <span class="seg" role="radiogroup" [attr.aria-label]="t('capture.strangers', 'Strangers’ mail')">@for (all of [true, false]; track all) {<button type="button" role="radio" [attr.aria-checked]="all === !m.strangers" [class.on]="all === !(m.strangers || asking())" (click)="keep(m, all)">{{ all ? t('capture.strangers_all', 'Keep it all') : t('capture.strangers_only', 'Only to…') }}</button>}</span>
              @if (asking() && !m.strangers) {<app-chips [items]="[]" m="mail" [open]="true" [add]="t('capture.business', 'Your business’s address or domain')" example="you@business.example" [label]="t('capture.strangers_only', 'Only to…')" (changed)="asking.set(false); strangers.emit([m, $event])" />
                <span class="meta">{{ t('capture.asks_first', 'Nothing changes until you add one') }}</span>}
              @if (m.strangers; as only) {<app-chips [items]="named(only)" m="mail" [add]="t('capture.add_never', 'Address or domain')" example="you@business.example" [label]="t('capture.strangers_only', 'Only to…')" [none]="t('capture.strangers_none', 'None is kept')" (changed)="strangers.emit([m, $event])" />}</div>
          }
        }
      }
      @if (c.system === 'imap' && !who() && c.state === 'connected' && c.mailboxes[0]?.kind === 'personal') {<p class="cx-facts"><span>{{ t('connections.no_calendar', 'Mail only: a calendar comes with Google or Microsoft 365.') }}</span></p>}
      @if (c.expires_at) {<p class="cx-note"><app-i m="repeats" [s]="14" />{{ t('google.ends', 'Connect again by {when}', { when: when(c.expires_at) }) }}<app-info [text]="t('google.ends_about', 'Google ends a sign-in after 7 days while the app is in Testing. Publish the app there, or make one of type Personal, and it stays.')" /></p>}
      @for (f of c.failures; track f.id) {<app-stretch [failure]="f" [waiting]="waits(c, f)" (retry)="retry.emit(f)" />}
      <div class="cx-acts">
        <span class="cx-tags" aria-label="Granted">@for (g of granted(c.granted); track g) {<span>{{ g }}</span>}</span>
        <span class="cx-do">
          @if (c.state === 'reconnect' && mine()) {<button type="button" class="btn primary sm" (click)="again.emit(c)">Connect again</button>}
          <button type="button" class="btn quiet sm" (click)="disconnect.emit(c)">Disconnect</button>
        </span>
      </div>
    }
  `,
})
export class Mailbox {
  readonly conn = input.required<Conn>();
  /** Among everyone's: whose it is is said. */
  readonly who = input(false);
  readonly disconnect = output<Conn>();
  readonly again = output<Conn>();
  readonly retry = output<Failure>();
  /** Which strangers' mail one of its mailboxes keeps, as the person changed it. */
  readonly strangers = output<[Box, string[] | null]>();
  protected readonly api = inject(Api);
  protected readonly t = t;
  protected readonly systemName = systemName;
  protected readonly pieces = pieces;
  protected readonly granted = granted;
  /** The domains of their own it writes from: where business mail comes. */
  protected business(m: Box) { return [...new Set(m.sends_as.map(s => s.address.split('@')[1]))].filter(d => d !== m.address.split('@')[1]); }
  /** A domain by its name, as it is typed: the server keeps it as *@ and the domain. */
  protected named(only: string[]) { return only.map(o => o.replace('*@', '')); }
  /** Only to… was pressed with no address of a business's known: it is asked for before anything goes. */
  protected readonly asking = signal(false);
  protected keep(m: Box, all: boolean) {
    this.asking.set(!all && !m.strangers && !this.business(m).length);
    if (all !== !m.strangers && !this.asking()) this.strangers.emit([m, all ? null : this.business(m)]);
  }
  protected readonly when = when;
  protected readonly dayTime = dayTime;
  protected readonly plural = plural;
  protected readonly link = computed(() => linkOf(this.conn()));
  protected readonly waits = waits;
  protected readonly waiting = computed(() => this.conn().failures.some(f => waits(this.conn(), f)));
  protected readonly mine = computed(() => this.conn().user_id === this.api.me()?.id);
  /** How far a first sync has read back, of how far it goes; nothing once it is done. */
  protected filling(m: Box) {
    if (!m.fill_back_to_at || !m.filled_back_to_at || m.filled_back_to_at <= m.fill_back_to_at) return 0;
    const from = Date.parse(m.fill_back_to_at), to = Date.parse(m.synced_at ?? new Date().toISOString()), got = Date.parse(m.filled_back_to_at);
    return Math.round(Math.max(1, Math.min(99, ((to - got) / Math.max(1, to - from)) * 100)));
  }
}

/** What both of Connections' pages do with a mailbox: read them, and act on one. */
abstract class Page {
  protected readonly t = t;
  protected readonly api = inject(Api);
  protected readonly mail = inject(MailApi);
  protected readonly toasts = inject(Toasts);
  private readonly injector = inject(Injector);
  protected readonly data = signal<Data | undefined>(undefined);
  protected readonly failed = signal('');
  protected readonly said = signal('');
  /** The system's card an act was pressed in, by its id: what was refused is said there, not at the page's top. */
  protected readonly saidIn = signal('');
  /** What was pressed, dropped on or changed last: the card it is in is the one being worked on. */
  private pressed?: HTMLElement;
  press(e: Event) { this.pressed = e.target as HTMLElement; }
  /** What was refused about a field, said at that field. */
  protected readonly errors = signal<Record<string, string>>({});
  protected readonly systemName = systemName;
  protected readonly pieces = pieces;

  protected async load() {
    this.failed.set('');
    try {
      this.data.set(await this.mail.connections());
    } catch (e) {
      if (!this.data()) this.failed.set(refusal(e).lines[0].text);
    }
  }
  /**
   * An act, and what came of it, with what was worked on held where it stood on the screen: the
   * step of a path it was in, or else its card, however the cards and steps around it grew,
   * folded or moved, through every change drawn while it lasts.
   */
  protected async act(work: () => Promise<unknown>, done?: string) {
    const at = this.pressed, card = at?.closest<HTMLElement>('.card'), still = at?.closest<HTMLElement>('.cx-steps > li') ?? card;
    const top = still?.getBoundingClientRect().top ?? 0;
    const holding = still && afterEveryRender(() => still.isConnected && scrollBy({ top: still.getBoundingClientRect().top - top, behavior: 'instant' }), { injector: this.injector });
    this.pressed = undefined;
    this.said.set('');
    this.saidIn.set(card?.matches('.cx-sys') ? card.id : '');
    this.errors.set({});
    try {
      await work();
      if (done) this.toasts.show(done);
      await this.load();
    } catch (e) {
      const lines = refusal(e).lines;
      this.errors.set(Object.fromEntries(lines.filter(l => l.field).map(l => [l.field, l.text])));
      this.said.set(lines.filter(l => !l.field).map(l => l.text).join(' '));
    }
    if (card) afterNextRender(() => { holding?.destroy(); this.result(card); }, { injector: this.injector });
  }
  /** What came of an act takes the focus once what had it is gone: a field refused, the sentence that says why, or its working state. */
  private result(card: HTMLElement) {
    if (!card.isConnected) return;
    const refused = card.querySelector<HTMLElement>('[aria-invalid=true]');
    const result = refused ?? card.querySelector<HTMLElement>('[role=alert]') ?? card.querySelector<HTMLElement>('.cx-ok');
    if (!result || (!refused && card.contains(document.activeElement))) return;
    if (!refused) result.tabIndex = -1;
    result.focus({ preventScroll: true });
  }
  /** Leaves for Google or Microsoft, and comes back to this page: from a test or a support mailbox, to its card. */
  /** Where the person was sent here from, to connect a mailbox: they go back there once one is. */
  protected readonly from = signal('');
  protected go(kind: string, mailbox: 'personal' | 'support' | 'test', team?: number) {
    this.act(async () => {
      const to = await this.mail.start(kind, mailbox, team);
      sessionStorage.setItem(backKey, mailbox === 'personal' && this.from() || location.pathname + (mailbox === 'personal' ? '' : mailbox === 'support' ? '#cx-support' : '#cx-' + kind));
      location.assign(to.url);
    });
  }
  protected disconnect(c: Conn) { this.act(() => this.mail.disconnect(c.id), `Disconnected ${c.account}`); }
  protected retry(f: Failure) { this.act(async () => { await this.mail.retry(f.id); this.mail.work(); }, 'Reading it again'); }
  protected connectTo(kind: string) { return kind === 'google' ? 'Connect Google' : 'Connect Microsoft 365'; }
}

/**
 * A person's own mailbox and calendar: one press connects it, and from then on mail and
 * meetings with the people in the CRM are kept without anyone logging them.
 */
@Component({
  selector: 'app-connections',
  styleUrls: ['./crm/mail.css', './crm/mailpages.css'],
  encapsulation: ViewEncapsulation.None,
  host: { '(click)': 'press($event)', '(change)': 'press($event)' },
  imports: [ByPassword, Chips, Face, Glyph, Info, LinkMark, Mailbox, RouterLink, State],
  template: `
    <header class="mp-head"><h1>My mailbox</h1><app-info text="Connect the mailbox you write to customers from. Mail and meetings with people in the CRM then land on their records, and what you write here goes from your own address." /></header>
    @if (failed(); as text) {
      <div class="card"><app-state m="failed" tone="bad" [line]="text"><button type="button" class="btn" (click)="load()"><app-i m="refresh" [s]="18" />Try again</button></app-state></div>
    } @else if (!data()) {
      <div class="card mp-bone" role="status" aria-label="Loading">@for (w of [40, 64]; track w) {<span class="skel" [style.width.%]="w"></span>}</div>
    } @else {
      @if (said()) {<p class="card cx-said" role="alert"><app-i m="late" [s]="18" />{{ said() }}</p>}
      <div class="cx-mine">
        @for (c of mine(); track c.id) {
          <section class="card cx-card" [attr.aria-label]="c.account"><app-mailbox [conn]="c" (disconnect)="disconnect($event)" (retry)="retry($event)" (again)="$event.system === 'imap' ? known.set($event.account) : go($event.system, 'personal')" (strangers)="strangers($event)" />
            @if (known() === c.account) {<app-by-password [known]="c.account" [about]="api.cat()?.alone ? '' : reads()" [systems]="data()!.systems" (road)="go($event, 'personal')" (done)="joined()" />}</section>
        }
        @if (!live()) {
          <section class="card cx-card cx-start" aria-label="Connect my mailbox">
            <div class="cx-pic" aria-hidden="true"><app-face [name]="api.me()?.name" size="lg" /><app-link state="off" [long]="true" /><span class="cx-dest"><app-i m="mail" [s]="20" /></span></div>
            @if (byPassword() && data()!.sealing) {
              <p class="cx-line">{{ t('connections.lands', 'Mail with customers lands on their records') }}</p>
              <app-by-password [about]="api.cat()?.alone ? '' : reads()" [systems]="data()!.systems" (road)="go($event, 'personal')" (done)="joined()">
                @if (data()!.systems.length) {<button type="button" class="btn quiet" (click)="typing.set(false)">{{ t('connections.sign_in_instead', 'Sign in instead') }}</button>}
                @else if (api.admin()) {<button type="button" class="btn quiet" (click)="practice()">Try a practice mailbox</button>}
              </app-by-password>
            } @else if (data()!.systems.length) {
              <p class="cx-line">Mail and meetings with customers land on their records</p>
              <div class="cx-go">@for (k of data()!.systems; track k) {<button type="button" class="btn" [class.primary]="$first" (click)="go(k, 'personal')">{{ data()!.systems.length > 1 ? connectTo(k) : 'Connect my mailbox' }}</button>}
                @if (data()!.passwords) {<button type="button" class="btn quiet" (click)="typing.set(true)">{{ t('connections.with_password', 'With a password') }}</button>}</div>
            } @else if (api.admin()) {
              <p class="cx-line">First, connect the CRM to your company’s Google or Microsoft&nbsp;365</p>
              <div class="cx-go"><a class="btn primary" routerLink="/setup/connections">Set up mail</a>@if (data()!.sealing) {<button type="button" class="btn quiet" (click)="practice()">Try a practice mailbox</button>}</div>
            } @else {
              <p class="cx-line">The CRM isn’t connected to Google or Microsoft&nbsp;365 yet</p>
              <div class="cx-go">@if (data()!.mail_asked_at; as at) {<span class="cx-ok" role="status"><app-i m="done" [s]="14" [b]="true" />Your Admins were asked · {{ since(at) }}</span>} @else {<button type="button" class="btn primary" (click)="ask()">Ask an Admin</button>}</div>
            }
          </section>
        }
        <section class="card cx-card" aria-label="Signature">
          <h2 class="cx-h">Signature<span class="meta">under every mail you write here</span></h2>
          <textarea class="cx-sig" aria-label="Signature" rows="3" placeholder="Your name, and how to reach you" maxlength="4000" [value]="signature()" #sg (change)="saveSignature(sg.value)"></textarea>
        </section>
        @if (myCapture(); as m) {
          <section class="card cx-card" [attr.aria-label]="t('capture.mine', 'Never captured for you')">
            <h2 class="cx-h">{{ t('capture.mine', 'Never captured for you') }}<app-info [text]="t('capture.mine_about', 'Your own rules, beside the company’s. They keep out what comes next; what is kept already stays until you take it out as not sales.')" /></h2>
            <div class="cp-mine">
              <h3>{{ t('capture.my_addresses', 'Your other addresses') }}<app-info [text]="t('capture.my_addresses_about', 'Mail between these and the company is internal, so it is never kept: a personal address you forward from, say.')" /></h3>
              <app-chips [items]="m.addresses" m="mail" [add]="t('capture.add_address', 'Address')" example="you@home.example" [label]="t('capture.my_addresses', 'Your other addresses')" [none]="t('capture.none_yet', 'None yet')" (changed)="saveMine({ addresses: $event })" />
              <h3>{{ t('capture.my_never', 'Never capture') }}</h3>
              <app-chips [items]="m.never" m="blocks" [add]="t('capture.add_never', 'Address or domain')" example="*@vendor.com" [label]="t('capture.my_never', 'Never capture')" [none]="t('capture.none_yet', 'None yet')" (changed)="saveMine({ never: $event })" />
              @if (m.company_never.length) {
                <h3>{{ t('capture.company_never', 'Never, for everyone') }}<app-info [text]="t('capture.company_never_about', 'Set by an Admin in Setup’s Activity capture.')" /></h3>
                <app-chips [items]="m.company_never" m="blocks" [may]="false" [add]="t('capture.add_never', 'Address or domain')" [label]="t('capture.company_never', 'Never, for everyone')" />
              }
            </div>
          </section>
        }
        <ul class="card cx-keeps" aria-label="What is kept">
          <li><app-i m="promise" [s]="18" /><span>{{ t('capture.keeps_outside', 'Mail and meetings with people outside the company are kept') }}<span class="cx-sub">{{ t('capture.keeps_not', 'Mail among colleagues, automatic mail and what is never captured are not.') }}</span></span></li>
          <li><app-i m="promise" [s]="18" /><span>{{ t('capture.keeps_held', 'A stranger’s first mail waits 14 days for you to file it') }}<a class="cx-sub" routerLink="/unfiled">{{ t('unfiled.title', 'From outside') }}</a></span></li>
          @if (!api.cat()?.alone) {<li><app-i m="promise" [s]="18" /><span>{{ data()!.shared ? t('connections.read_by_all', 'Whoever may read a record reads the mail on it.') : t('connections.yours', 'A thread from your mailbox is yours until you share it') }}@if (data()!.shared) {<span class="cx-sub">{{ t('connections.keep_one', 'You can keep a thread to yourself.') }}</span>}</span></li>}
          <li><app-i m="promise" [s]="18" /><span>{{ t('connections.nothing_added', 'Nothing is added to mail you write, and nothing is tracked') }}<span class="cx-sub">{{ t('connections.unsubscribe_line', 'A sequence’s mail ends with one line: a link to unsubscribe.') }}</span></span></li>
        </ul>
        <a class="card cx-joined-link" routerLink="/joined"><app-i m="chat" [s]="18" /><span class="grow">{{ t('connections.joined_link', 'Slack, Teams and Zoom') }}</span><app-i m="go" [s]="14" [b]="true" /></a>
      </div>
    }
  `,
})
export class Connections extends Page {
  private readonly router = inject(Router);
  protected readonly mine = computed(() => (this.data()?.connections ?? []).filter(c => c.user_id === this.api.me()?.id && c.mailboxes.some(m => m.kind === 'personal')).filter((c, i, all) => c.state !== 'disconnected' || !all.some(x => x.state !== 'disconnected')).slice(0, 3));
  protected readonly live = computed(() => this.mine().some(c => c.state !== 'disconnected'));
  /** With an app of the company's to sign in through, that comes first, and a password when asked for. */
  protected readonly typing = signal(false);
  protected readonly byPassword = computed(() => this.data()!.passwords && (this.typing() || !this.data()!.systems.length));
  /** The mailbox whose password is asked again. */
  protected readonly known = signal('');
  protected readonly signature = signal('');
  /** The person's own capture rules, with the company's never list beside them. */
  protected readonly myCapture = signal<MyCapture | undefined>(undefined);

  constructor() {
    super();
    this.mail.myCapture().then(m => this.myCapture.set(m), () => undefined);
    // Word of the mailbox may come before the form's own answer, which goes with the form.
    effect(() => {
      const back = this.from();
      if (back && this.mine().some(c => c.state === 'connected')) untracked(() => { this.from.set(''); this.mail.work(); this.router.navigateByUrl(back); });
    });
    const http = inject(HttpClient);
    inject(ActivatedRoute).queryParamMap.subscribe(q => {
      if (!q.keys.length && this.data()) return;
      const back = sessionStorage.getItem(backKey), start = q.get('connect') === '1';
      sessionStorage.removeItem(backKey);
      // Back from Google or Microsoft: what happened is said, and the person is back where they started.
      if (q.get('refused')) whyRefused(http, q.get('refused')!).then(why => (back && back !== '/connections' ? this.toasts.show(why) : this.said.set(why)));
      else if (q.get('connected')) this.toasts.show(q.get('connected') === '0' ? 'The test passed' : 'Mailbox connected');
      if (!q.get('refused') && !q.get('connected')) this.from.set(back ?? '');
      if (back && back !== '/connections' && (q.get('refused') || q.get('connected'))) return void this.router.navigateByUrl(back, { replaceUrl: true });
      if (q.keys.length) this.router.navigate([], { queryParams: {}, replaceUrl: true });
      this.load().then(() => {
        // One press from the person's own menu: with one system to connect to and nothing connected, it starts.
        if (start && !this.live() && this.data()?.systems.length === 1) this.go(this.data()!.systems[0], 'personal');
      });
    });
    this.mail.signature().then(s => this.signature.set(s), () => undefined);
    const stop = this.api.onChange(object => (object === 'connection' || object === '*') && this.load());
    effect(onCleanup => onCleanup(stop));
  }
  protected joined() { this.act(async () => { this.known.set(''); this.mail.work(); }, t('connections.joined', 'Mailbox connected')); }
  /** Who reads the mail a personal mailbox brings, by the company's setting. */
  protected reads() { return this.data()!.shared ? t('connections.read_by_all', 'Whoever may read a record reads the mail on it.') : t('connections.read_by_you', 'Only you read what it brings, until you share it.'); }
  protected practice() { this.act(async () => { await this.mail.practice(); this.mail.work(); }, 'Practice mailbox connected'); }
  protected ask() { this.act(() => this.mail.askForMail(), 'Your Admins were asked'); }
  protected readonly since = since;
  /** Each list saved whole as it changes; a refusal puts it back, with its sentence. */
  protected async saveMine(change: Partial<Pick<MyCapture, 'addresses' | 'never'>>) {
    const was = this.myCapture()!;
    this.myCapture.set({ ...was, ...change });
    try {
      this.myCapture.set(await this.mail.saveMyCapture({ addresses: was.addresses, never: was.never, ...change }));
      this.toasts.show(t('capture.saved', 'Saved. It applies to what is captured from now on.'));
    } catch (e) {
      this.myCapture.set(was);
      this.toasts.show(refusal(e).lines.map(l => l.text).join(' '));
    }
  }
  protected strangers([box, only]: [Box, string[] | null]) { this.act(async () => { await this.mail.keepStrangers(box.id, only); this.mail.work(); }, only ? t('capture.strangers_saved', 'Saved. The rest left From outside.') : t('capture.strangers_back', 'Saved. Your mail is read back again.')); }
  protected saveSignature(text: string) { this.act(async () => { await this.mail.setSignature(text.trim()); this.signature.set(text.trim()); }, 'Signature saved'); }
}

/** What each system the company may be joined to does here, in a line. */
const joinedDoes: Record<string, () => string> = {
  google: () => t('joined.google', 'Mail and calendars, from Google'),
  microsoft: () => t('joined.microsoft', 'Mail and calendars, from Microsoft 365'),
  slack: () => t('joined.slack', 'Flows post messages to channels and people; /crm finds records from Slack'),
  teams: () => t('joined.teams', 'Flows post cards to channels'),
  zoom: () => t('joined.zoom', 'Meeting links on booking pages and events, and who came'),
};

/**
 * What the company is joined to, for anyone: each system, how it stands and what it posts.
 * Who may change it is said, and one press asks them; an Admin goes on to Setup's Connections.
 */
@Component({
  selector: 'app-joined',
  styleUrls: ['./crm/mail.css', './crm/mailpages.css'],
  encapsulation: ViewEncapsulation.None,
  imports: [Face, Glyph, LinkMark, RouterLink, State],
  template: `
    <header class="mp-head"><h1>{{ t('joined.title', 'Connections') }}</h1></header>
    @if (failed(); as text) {
      <div class="card"><app-state m="failed" tone="bad" [line]="text"><button type="button" class="btn" (click)="load()"><app-i m="refresh" [s]="18" />{{ t('common.try_again', 'Try again') }}</button></app-state></div>
    } @else if (!data()) {
      <div class="card mp-bone" role="status" aria-label="Loading">@for (w of [40, 64]; track w) {<span class="skel" [style.width.%]="w"></span>}</div>
    } @else {
      <ul class="card cx-joined" [attr.aria-label]="t('joined.title', 'Connections')">
        @for (j of data()!.joined; track j.kind) {
          <li>
            <app-link [state]="j.state === 'working' ? 'ok' : j.state === 'failing' ? 'broken' : 'off'" />
            <span class="cx-who"><b>{{ systemName(j.kind) }}</b><span class="meta">{{ does(j.kind) }}</span></span>
            @if (j.state === 'working') {<span class="cx-ok"><app-i m="done" [s]="14" [b]="true" />{{ t('joined.working', 'Working') }}</span>}
            @else if (j.state === 'failing') {<span class="cx-bad">{{ t('joined.failing', 'Failing') }}</span>}
            @else {<span class="meta">{{ t('joined.off', 'Not set up') }}</span>}
          </li>
        }
      </ul>
      <section class="card cx-whose" [attr.aria-label]="t('joined.whose', 'Who changes these')">
        @if (api.admin()) {
          <p>{{ t('joined.yours', 'You are an Admin: these are yours to set up.') }}</p>
          <a class="btn primary" routerLink="/setup/connections">{{ t('joined.setup', 'Set up in Connections') }}</a>
        } @else {
          <p class="cx-admins"><span class="avs">@for (a of data()!.admins.slice(0, 4); track a) {<app-face [name]="a" size="sm" />}</span>
            <span>{{ t('joined.admins', '{n, plural, one {Your Admin, {names}, sets these up in Setup.} other {Your Admins, {names}, set these up in Setup.}}', { n: data()!.admins.length, names: data()!.admins.join(', ') }) }}</span></p>
          @if (data()!.chat_asked_at; as at) {<span class="cx-ok" role="status"><app-i m="done" [s]="14" [b]="true" />{{ t('joined.asked', 'Your Admins were asked · {when}', { when: since(at) }) }}</span>}
          @else {<button type="button" class="btn primary" (click)="ask()">{{ t('mail.ask', 'Ask an Admin') }}</button>}
        }
      </section>
    }
  `,
})
export class Joined {
  protected readonly api = inject(Api);
  private readonly mail = inject(MailApi);
  private readonly toasts = inject(Toasts);
  protected readonly t = t;
  protected readonly since = since;
  protected readonly systemName = systemName;
  protected readonly data = signal<Data | undefined>(undefined);
  protected readonly failed = signal('');
  constructor() { this.load(); }
  protected does(kind: string) { return joinedDoes[kind]?.() ?? ''; }
  protected async load() {
    this.failed.set('');
    try { this.data.set(await this.mail.connections()); } catch (e) { this.failed.set(refusal(e).lines[0].text); }
  }
  protected async ask() {
    try {
      const at = (await this.mail.askForMail('chat')).asked_at;
      this.data.update(d => d && { ...d, chat_asked_at: at });
      this.toasts.show(t('joined.asked_toast', 'Your Admins were asked'));
    } catch (e) {
      this.toasts.show(refusal(e).lines[0].text);
    }
  }
}

type Step = { key: string; title: string; done: boolean };

/**
 * Who the company's Zoom hosts meetings for, on Zoom's card: everyone whose address isn't one of
 * the account's users, each with the user to host as, picked in one press; on an account of one
 * user, that user offered at once. Those linked by hand stand here too, to change. It only
 * advises: while Zoom doesn't answer, the card's own state says why, and nothing is shown here.
 */
@Component({
  selector: 'app-zoom-hosts',
  imports: [Face, Glyph, Info],
  host: { class: 'zh', '[hidden]': '!shown().length' },
  template: `
    @if (data(); as d) {@if (shown().length) {
      <h3 class="zh-h">{{ t('zoom.hosts', 'Who hosts') }}<app-info [text]="t('zoom.hosts_about', 'Zoom hosts a person’s meetings as the user in the company’s account with their address. Anyone else is linked here to one of its users: their meeting links are made for that user.')" />
        <span class="meta">{{ t('zoom.hosted', '{n} of {all} hosted', { n: d.people.length - unhosted(), all: d.people.length }) }}</span></h3>
      <ul class="zh-l" [attr.aria-label]="t('zoom.hosts', 'Who hosts')">
        @for (p of shown(); track p.id) {
          <li [attr.aria-label]="p.name"><app-face [name]="p.name" size="sm" /><span class="cx-who"><b>{{ p.name }}</b><span class="meta">{{ p.host ? t('zoom.hosted_as', 'Hosted as {email}', { email: p.host }) : t('zoom.no_host', 'Zoom can’t host their meetings') }}</span></span>
            @if (!p.host && d.users.length === 1) {<button type="button" class="btn sm" [class.primary]="!calm()" (click)="link(p.id, d.users[0].email)">{{ t('zoom.host_as', 'Host as {email}', { email: d.users[0].email }) }}</button>}
            @else {<label class="chip pickc"><select [attr.aria-label]="t('zoom.user_for', 'Zoom user for {name}', { name: p.name })" (change)="link(p.id, $any($event.target).value)"><option value="">{{ t('zoom.none', 'No Zoom user') }}</option>@for (u of d.users; track u.email) {<option [value]="u.email" [selected]="u.email === p.host">{{ u.email }}</option>}</select><app-i m="opens" [s]="12" [b]="true" /></label>}
          </li>
        }
      </ul>
    }}
  `,
})
export class ZoomHosts {
  /** Another filled button is on the page: Host as stands back. */
  readonly calm = input(false);
  protected readonly t = t;
  private readonly api = inject(Api);
  private readonly mail = inject(MailApi);
  private readonly toasts = inject(Toasts);
  protected readonly data = signal<ZoomPeople | undefined>(undefined);
  /** Whoever Zoom can't host, and whoever was linked by hand. */
  protected readonly shown = computed(() => (this.data()?.people ?? []).filter(p => !p.host || p.linked));
  protected readonly unhosted = computed(() => (this.data()?.people ?? []).filter(p => !p.host).length);
  constructor() {
    this.load();
    const stop = this.api.onChange(object => (object === 'connection' || object === '*') && this.load());
    effect(onCleanup => onCleanup(stop));
  }
  private load() { this.mail.zoomHosts().then(d => this.data.set(d), () => this.data.set(undefined)); }
  protected async link(user: number, email: string) {
    try {
      this.data.set(await this.mail.linkZoom(user, email));
      this.toasts.show(email ? t('zoom.linked', 'Their meetings are hosted as {email} now', { email }) : t('zoom.unlinked', 'Zoom knows them by their own address again'));
    } catch (e) {
      this.toasts.show(refusal(e).lines.map(l => l.text).join(' '));
    }
  }
}

/**
 * Connections, in Setup: what the CRM is joined to, each system a card with its link mark,
 * what it is joined to and how it stands. Setting up the company's own Google or Microsoft
 * app is a path of a few steps that shows exactly what to enter there, each value one press
 * to copy, and takes back the client file or shows the certificate to upload.
 */
@Component({
  selector: 'app-setup-connections',
  styleUrls: ['./crm/mail.css', './crm/mailpages.css'],
  encapsulation: ViewEncapsulation.None,
  host: { '(click)': 'press($event)', '(drop)': 'press($event)', '(change)': 'press($event)' },
  imports: [AgentLine, ByPassword, Dialog, Face, Glyph, Info, Late, LinkMark, Mailbox, RouterLink, Secret, SlackRooms, State, Stretch, ZoomHosts],
  template: `
    <header class="su-head"><h1>Connections</h1><app-info text="Mail, calendars, chat and meetings come through apps your company makes at Google or Microsoft, Slack and Zoom, so nothing passes through anyone else. An Admin sets each up once; then each person connects their own mailbox." /></header>
    @if (failed(); as text) {
      <div class="card"><app-state m="failed" tone="bad" [line]="text"><button type="button" class="btn" (click)="load()"><app-i m="refresh" [s]="18" />Try again</button></app-state></div>
    } @else if (!data()) {
      <div class="cx-cards" role="status" aria-label="Loading">@for (b of [1, 2, 3]; track b) {<div class="card cx-card mp-bone"><span class="skel" style="width:46%"></span><span class="skel" style="width:70%"></span></div>}</div>
    } @else {
      @let d = data()!;
      @if (said() && !guide() && !saidIn()) {<p class="card cx-said" role="alert"><app-i m="late" [s]="18" />{{ said() }}</p>}
      @if (!d.sealing) {
        <section class="card cx-nokey" aria-label="No key yet">
          <span class="cx-keypic" aria-hidden="true"><app-i m="internal" [s]="24" /></span>
          <div><h2>Nothing can be connected until this CRM has its key<app-info text="Every token and secret is sealed before it is stored, with a key that is never in the data folder, so a backup holds no secret." /></h2>
            <p class="meta">Set CRM_SEAL_KEY where the CRM starts, and keep a copy. Without it, every connection must be made again.</p>
            <div class="cx-copy"><code>export CRM_SEAL_KEY="$(openssl rand -hex 32)"</code><button type="button" class="btn sm" (click)="copy(keyLine)"><app-i m="copy" [s]="16" />Copy</button></div></div>
        </section>
      }
      <div class="cx-cards">
        @for (a of mailApps(); track a.kind) {
          <section class="card cx-card cx-sys" [id]="'cx-' + a.kind" [class.on]="guide() === a.kind" [attr.aria-label]="systemName(a.kind)">
            <div class="cx-box"><span class="cx-pair" aria-hidden="true"><app-i [m]="kindOf[a.kind]" [s]="18" /><app-link [state]="appLink(a)" /></span><div class="cx-who"><b>{{ systemName(a.kind) }}<app-info [text]="'Mail and calendar, through your company’s own app at ' + systemName(a.kind) + ', made once.'" /></b><span class="meta">Mail and calendar</span></div><span class="grow"></span>
              @switch (appLink(a)) {
                @case ('ok') {<span class="cx-ok"><app-i m="done" [s]="14" [b]="true" />Working</span>}
                @case ('you') {<span class="cx-you"><app-face [name]="api.me()?.name" [yours]="true" />{{ alone() ? t('google.people_one', 'Connect your mailbox') : t('joined.test_it', 'Test it') }}</span>}
                @case ('broken') {<app-late>Failing</app-late>}
                @default {<span class="meta">{{ d.sealing ? 'Not set up' : 'Waits for the key' }}</span>}
              }
            </div>
            <p class="cx-facts">
              @if (a.state !== 'failing' && a.tested_as) {<span>Tested as <b>{{ a.tested_as }}</b> {{ when(a.tested_at!) }}</span>}
              @if (boxes(a.kind); as n) {<span>{{ plural(n, 'mailbox', 'mailboxes') }}</span>}
            </p>
            @if (said() && saidIn() === 'cx-' + a.kind) {<p class="cx-said" role="alert"><app-i m="late" [s]="18" />{{ said() }}</p>}
            <div class="cx-acts">
              @if (a.client_id && guide() !== a.kind && !alone()) {<button type="button" class="btn sm" [class.primary]="nextTest() === a && !guide() && d.sealing" [disabled]="!d.sealing" (click)="go(a.kind, 'test')">Test</button>}
              @if (appLink(a) === 'ok' && clientPage(a); as href) {<a class="btn quiet sm" [href]="href" target="_blank" rel="noopener noreferrer" [title]="t('google.undo_about', 'Its client at Google Cloud: delete it there and every mailbox stops. Each one disconnects under Mailboxes too.')"><app-i m="out" [s]="16" />{{ t('google.undo', 'Undo at Google') }}</a>}
              <span class="grow"></span>
              @if (appLink(a) !== 'ok') {<app-agent-line [for]="a.kind" [disabled]="!d.sealing" />}
              <button type="button" class="btn sm" [class.primary]="first(a) && !guide()" [disabled]="!d.sealing" [title]="d.sealing ? '' : 'Waits for the key'" [attr.aria-expanded]="guide() === a.kind" (click)="guide.set(guide() === a.kind ? '' : a.kind)">{{ a.client_id ? 'How it is set up' : 'Set up' }}</button>
            </div>
          </section>
        }
        <section class="card cx-card cx-sys" id="cx-support" aria-label="Support inbox">
          <div class="cx-box"><span class="cx-pair" aria-hidden="true"><app-i m="case" [s]="18" /><app-link [state]="support().length ? (supportBroken() ? 'broken' : 'ok') : 'off'" /></span><div class="cx-who"><b>Support inbox<app-info text="An address your customers write to: each new mail opens a case, and replies stay in its thread." /></b><span class="meta">Mail that becomes cases</span></div><span class="grow"></span>
            @if (support().length) {@if (supportBroken()) {<app-late>Failing</app-late>} @else {<span class="cx-ok"><app-i m="done" [s]="14" [b]="true" />Working</span>}} @else {<span class="meta">{{ d.sealing ? 'Not connected yet' : 'Waits for the key' }}</span>}</div>
          @if (supportBoxes().length) {
            <ul class="cx-sup" aria-label="Support mailboxes">@for (m of supportBoxes(); track m.id) {<li><a routerLink="/setup/mail" [attr.aria-label]="m.address + ', its settings'"><span class="cx-who"><b>{{ m.address }}</b><span class="meta">{{ m.team_id ? 'Cases go to ' + teamName(m.team_id) : 'Cases go to no team' }}</span></span><app-i m="go" [s]="14" [b]="true" /></a></li>}</ul>
          }
          <div class="cx-acts"><span class="grow"></span>
            @if (d.sealing && (d.systems.length || d.passwords)) {<button type="button" class="btn sm" (click)="adding.set(true)"><app-i m="add" [s]="16" />{{ support().length ? 'Connect another support mailbox' : 'Connect a support mailbox' }}</button>}
            @else {<a class="btn quiet sm" routerLink="/setup/mail">Support mail settings</a>}
          </div>
        </section>
        @for (a of chatApps(); track a.kind) {
          @let c = joined(a.kind);
          <section class="card cx-card cx-sys" [id]="'cx-' + a.kind" [class.on]="guide() === a.kind" [class.wide]="reads(a) || updating(a)" [attr.aria-label]="systemName(a.kind)">
            <div class="cx-box"><span class="cx-pair" aria-hidden="true"><app-i [m]="kindOf[a.kind]" [s]="18" /><app-link [state]="appLink(a)" /></span><div class="cx-who"><b>{{ systemName(a.kind) }}<app-info [text]="(a.kind === 'slack' ? 'Messages and /crm in Slack' : 'Meeting links, and who came') + ', through your company’s own app at ' + systemName(a.kind) + ', made once.'" /></b><span class="meta">{{ a.kind === 'slack' ? 'Messages and /crm' : 'Meetings' }}</span></div><span class="grow"></span>
              @switch (appLink(a)) {
                @case ('ok') {<span class="cx-ok"><app-i m="done" [s]="14" [b]="true" />Working</span>}
                @case ('you') {<span class="cx-you"><app-face [name]="api.me()?.name" [yours]="true" />Test it</span>}
                @case ('broken') {<app-late>Failing</app-late>}
                @default {<span class="meta">{{ d.sealing ? 'Not set up' : 'Waits for the key' }}</span>}
              }
            </div>
            @if (a.state !== 'failing' && a.tested_as) {<p class="cx-facts"><span>Tested as <b>{{ a.tested_as }}</b> {{ when(a.tested_at!) }}</span></p>}
            @if (c?.error; as why) {@if (c!.state === 'connected') {<p class="cx-note"><app-i m="info" [s]="14" />{{ why }}</p>} @else {<p class="cx-why"><app-i m="late" [s]="14" [b]="true" />{{ why }}</p>}}
            @for (f of c?.failures ?? []; track f.id) {<app-stretch [failure]="f" [waiting]="waits(c!, f)" (retry)="retry($event)" />}
            @if (c && chips(a, c).length) {<p class="cx-tags" aria-label="Granted">@for (g of chips(a, c); track g) {<span>{{ g }}</span>}</p>}
            @if (updating(a)) {
              <!-- An app made before the CRM read conversations: the three steps that bring it up to date, then Test. -->
              <p class="cx-note"><app-i m="info" [s]="14" />{{ t('slack.update_app', 'Update the app to read conversations') }}</p>
              <ol class="cx-upd" [attr.aria-label]="t('slack.update_app', 'Update the app to read conversations')">
                <li><span>{{ t('slack.update_copy', 'Copy the manifest') }}</span><button type="button" class="btn sm" [class.primary]="!guide() && !nextTest()" [attr.aria-label]="t('slack.copy_manifest', 'Copy manifest')" (click)="copy(a.manifest!)"><app-i m="copy" [s]="16" />{{ t('common.copy', 'Copy') }}</button></li>
                <li><span>{{ t('slack.update_paste', 'At Slack, on the app’s App Manifest page, paste it over what is there and press Save Changes') }}</span><a class="btn sm" [href]="slackPage(a, 'app-manifest') || 'https://api.slack.com/apps'" target="_blank" rel="noopener noreferrer"><app-i m="out" [s]="16" />{{ t('slack.open', 'Open Slack') }}</a></li>
                <li><span>{{ t('slack.update_reinstall', 'Press Reinstall to Workspace, then Allow') }}</span></li>
                <li><span>{{ t('slack.update_test', 'Then test it here') }}</span><button type="button" class="btn sm" [disabled]="!d.sealing" (click)="test(a.kind)">{{ t('connections.test', 'Test') }}</button></li>
              </ol>
            }
            @if (reads(a)) {<app-slack-rooms [appName]="a.app_name" [calm]="!!guide() || !!nextTest()" />}
            @if (a.kind === 'zoom' && appLink(a) === 'ok') {<app-zoom-hosts [calm]="!!guide() || !!nextTest()" />}
            @if (said() && saidIn() === 'cx-' + a.kind) {<p class="cx-said" role="alert"><app-i m="late" [s]="18" />{{ said() }}</p>}
            <div class="cx-acts">
              @if (c?.state === 'reconnect') {<button type="button" class="btn sm" [class.primary]="!guide()" [disabled]="!d.sealing" (click)="guide.set(a.kind); change(a.kind)">Paste them again</button>}
              @else if (a.has_secret && guide() !== a.kind && !updating(a)) {<button type="button" class="btn sm" [class.primary]="nextTest() === a && !guide() && d.sealing" [disabled]="!d.sealing" (click)="test(a.kind)">Test</button>}
              @if (a.kind === 'slack' && a.has_secret) {<a class="btn quiet sm" routerLink="/setup/alerts"><app-i m="history" [s]="16" />{{ t('alerts.title', 'Alert log') }}</a>}
              <span class="grow"></span>
              @if (c) {<button type="button" class="btn quiet sm" (click)="disconnect(c)">{{ t('connections.disconnect', 'Disconnect') }}</button>}
              @if (appLink(a) !== 'ok') {<app-agent-line [for]="a.kind" [disabled]="!d.sealing" />}
              <button type="button" class="btn sm" [disabled]="!d.sealing" [title]="d.sealing ? '' : 'Waits for the key'" [attr.aria-expanded]="guide() === a.kind" (click)="guide.set(guide() === a.kind ? '' : a.kind)">{{ a.has_secret ? 'How it is set up' : 'Set up' }}</button>
            </div>
          </section>
        }
        @if (d.teams; as tm) {
          <section class="card cx-card cx-sys" id="cx-teams" [class.on]="guide() === 'teams'" aria-label="Microsoft Teams">
            <div class="cx-box"><span class="cx-pair" aria-hidden="true"><app-i m="chat" [s]="18" /><app-link [state]="tm.channels.length ? 'ok' : 'off'" /></span><div class="cx-who"><b>Microsoft Teams<app-info text="Flows post cards to a channel, through a workflow made in that channel." /></b><span class="meta">Cards in channels</span></div><span class="grow"></span>
              @if (tm.channels.length) {<span class="cx-ok"><app-i m="done" [s]="14" [b]="true" />Working</span>} @else {<span class="meta">{{ d.sealing ? 'Not set up' : 'Waits for the key' }}</span>}</div>
            @if (tm.channels.length) {<p class="cx-tags" aria-label="Channels">@for (ch of tm.channels.slice(0, 3); track ch.id) {<span>#{{ ch.name }}</span>}@if (tm.channels.length > 3) {<span>{{ plural(tm.channels.length - 3, 'more channel', 'more channels') }}</span>}</p>}
            <div class="cx-acts">
              <span class="grow"></span>
              <app-agent-line for="teams" [disabled]="!d.sealing" />
              <button type="button" class="btn sm" [disabled]="!d.sealing" [title]="d.sealing ? '' : 'Waits for the key'" [attr.aria-expanded]="guide() === 'teams'" (click)="guide.set(guide() === 'teams' ? '' : 'teams')">{{ tm.channels.length ? 'Channels' : 'Set up' }}</button>
            </div>
          </section>
        }
      </div>

      @if (guided(); as a) {
        <section class="card cx-guide" [attr.aria-label]="'Set up ' + systemName(a.kind)">
          <header class="cx-gh"><h2>{{ systemName(a.kind) }}, step by step</h2><span class="grow"></span><button type="button" class="btn quiet sm icon" aria-label="Close" (click)="guide.set('')"><app-i m="close" [s]="16" [b]="true" /></button></header>
          @switch (a.kind) {
            @case ('google') {<div class="cx-row"><span class="cx-l">{{ t('google.for', 'The app is for') }}</span><span class="seg" role="radiogroup" [attr.aria-label]="t('google.for', 'The app is for')">@for (one of [true, false]; track one) {<button type="button" role="radio" [attr.aria-checked]="one === personal()" [class.on]="one === personal()" (click)="picked.set(one)">{{ one ? t('google.for_me', 'Me alone, on gmail.com') : t('google.for_company', 'A company') }}</button>}</span></div>}
            @case ('microsoft') {<p class="cx-note"><app-i m="info" [s]="14" />Work accounts in your Microsoft 365 connect. Personal outlook.com accounts can’t.</p>}
            @case ('zoom') {@if (a.state !== 'failing') {<p class="cx-note"><app-i m="info" [s]="14" />Who came, recordings and transcripts need Zoom Pro or higher. Meeting links work on every plan.</p>}}
          }
          <ol class="cx-steps">
            @for (s of steps(a); track s.key; let i = $index) {
              <li [class.done]="s.done" [class.now]="i === at(a)" [class.bad]="s.key === 'test' && a.state === 'failing'">
                <span class="cx-n">@if (s.key === 'test' && a.state === 'failing') {<app-i m="late" [s]="16" [b]="true" />} @else if (s.done) {<app-i m="done" [s]="14" [b]="true" />} @else if (i === at(a)) {<app-face [name]="api.me()?.name" [yours]="true" />} @else {<i></i>}</span>
                <div class="cx-step">
                  @if (folded(s, i, a)) {<h3><button type="button" class="cx-unfold" [attr.aria-expanded]="false" (click)="unfold(s.key)">{{ s.title }}<app-i m="opens" [s]="12" [b]="true" /></button></h3>}
                  @else {<h3>{{ s.title }}</h3>
                  @switch (s.key) {
                    @case ('make') {
                      <ol class="cx-how">
                        @for (h of path(a); track $index) {
                          <li><p>{{ h.say }}</p>
                            @if (h.fields) {<dl class="cx-fields">@for (f of h.fields; track f[0]) {<dt>{{ f[0] }}</dt><dd>{{ f[1] }}</dd>}</dl>}
                            @if (h.open) {<div class="cx-go">@for (o of h.open; track o[1]) {<a class="btn sm" [href]="o[1]" target="_blank" rel="noopener noreferrer"><app-i m="out" [s]="16" />{{ o[0] }}</a>}</div>}
                            @switch (h.paste) {
                              @case ('name') {<div class="cx-copy"><span class="meta">Name</span><code>{{ a.app_name }}</code><button type="button" class="btn sm" [attr.aria-label]="'Copy the name'" (click)="copy(a.app_name)"><app-i m="copy" [s]="16" />Copy</button></div>}
                              @case ('return') {<div class="cx-copy"><span class="meta">Return address</span><code>@for (p of pieces(a.return_address); track $index) {{{ p }}<wbr />}</code><button type="button" class="btn sm" [attr.aria-label]="'Copy the return address'" (click)="copy(a.return_address)"><app-i m="copy" [s]="16" />Copy</button></div>}
                              @case ('scopes') {<div class="cx-copy tall"><span class="meta">Permissions@if (a.kind === 'microsoft') {<app-info [text]="'As ' + systemName(a.kind) + ' names them: ' + a.scopes.join(', ')" />}</span>
                                @if (a.kind !== 'microsoft') {<span class="cx-scopes named" aria-label="Permissions">@for (x of scoped(a.scopes); track x[1]) {<span class="chip">{{ x[0] }}<code>{{ x[1] }}</code></span>}</span>}
                                @else {<span class="cx-scopes" aria-label="Permissions">@for (g of granted(a.scopes); track g) {<span class="chip">{{ g }}</span>}</span>}<button type="button" class="btn sm" (click)="copy(a.scopes.join(a.kind === 'google' ? ', ' : ' '))"><app-i m="copy" [s]="16" />Copy all</button></div>}
                              @case ('manifest') {
                                <div class="cx-copy"><span class="meta">Manifest<app-info [text]="'The app’s name, its permissions, /crm and where Slack sends events: ' + returnOf(a.manifest!)" /></span><code><app-i m="doc" [s]="14" /> manifest.json</code><button type="button" class="btn sm" [class.primary]="i === at(a)" aria-label="Copy manifest" (click)="copy(a.manifest!)"><app-i m="copy" [s]="16" />Copy</button></div>
                              }
                            }
                          </li>
                        }
                      </ol>
                    }
                    @case ('secrets') {
                      <p class="meta">{{ t('slack.secrets_how', 'Each is on a page of its own at Slack, beside its Copy. Open it in a tab beside this one, press Copy there, and paste it here.') }}</p>
                      @if (a.has_secret && changing() !== a.kind) {
                        <div class="cx-kept"><span class="cx-seal"><app-i m="internal" [s]="14" />Bot User OAuth Token</span><span class="cx-seal"><app-i m="internal" [s]="14" />Signing Secret</span><span class="meta">Kept, sealed</span><span class="grow"></span><button type="button" class="btn sm" [class.quiet]="i !== at(a)" [class.primary]="i === at(a)" (click)="change(a.kind)">Change</button></div>
                      } @else {
                      <form class="cx-ids" (submit)="$event.preventDefault(); saveSecrets('slack', { client_id: ai.value, bot_token: held()['bot_token'], signing_secret: held()['signing_secret'] }, bt, ss)">
                        <div class="field"><div class="cx-lh"><label for="cx-ai">{{ t('slack.app_id', 'App ID') }}</label><app-info [text]="t('slack.app_id_about', 'On the app’s Basic Information page at Slack. The address of any of the app’s pages has it too: paste that, and the links below open the pages with each secret.')" /></div>
                          <input id="cx-ai" #ai [value]="a.client_id" autocomplete="off" spellcheck="false" [placeholder]="t('slack.app_id_hint', 'A0… or the app’s address at Slack')" [attr.aria-invalid]="!!errors()['client_id']" (input)="appTyped.set(ai.value)" />@if (errors()['client_id']; as e) {<p class="field-error" role="alert"><app-i m="late" [s]="14" [b]="true" />{{ e }}</p>}</div>
                        <div class="field"><div class="cx-lh"><label for="cx-bt">Bot User OAuth Token</label>@if (slackPage(a, 'install-on-team'); as href) {<a class="cx-open" [href]="href" target="_blank" rel="noopener noreferrer"><app-i m="out" [s]="14" />{{ t('slack.open_install', 'Open Install App') }}</a>}</div>
                          <input id="cx-bt" #bt (appSecret)="hold('bot_token', $event)" [attr.aria-invalid]="!!errors()['bot_token']" [placeholder]="a.has_secret ? 'Kept, sealed' : 'xoxb-…'" />@if (errors()['bot_token']; as e) {<p class="field-error" role="alert"><app-i m="late" [s]="14" [b]="true" />{{ e }}</p>}</div>
                        <div class="field"><div class="cx-lh"><label for="cx-ss">Signing Secret</label>@if (slackPage(a, 'general'); as href) {<a class="cx-open" [href]="href" target="_blank" rel="noopener noreferrer"><app-i m="out" [s]="14" />{{ t('slack.open_basic', 'Open Basic Information') }}</a>}</div>
                          <input id="cx-ss" #ss (appSecret)="hold('signing_secret', $event)" [attr.aria-invalid]="!!errors()['signing_secret']" [placeholder]="a.has_secret ? 'Kept, sealed' : ''" />@if (errors()['signing_secret']; as e) {<p class="field-error" role="alert"><app-i m="late" [s]="14" [b]="true" />{{ e }}</p>}</div>
                        <button class="btn" [class.primary]="i === at(a)">Save and test</button>
                      </form>
                      }
                    }
                    @case ('zoomids') {
                      <p class="meta">{{ a.notes[1] }}</p>
                      @if (a.has_secret && changing() !== a.kind) {
                        <div class="cx-kept"><span class="cx-seal">Account ID <b>{{ tail(a.tenant) }}</b></span><span class="cx-seal">Client ID <b>{{ tail(a.client_id) }}</b></span><span class="cx-seal"><app-i m="internal" [s]="14" />Client Secret</span><span class="meta">Kept, sealed</span><span class="grow"></span><button type="button" class="btn sm" [class.quiet]="i !== at(a)" [class.primary]="i === at(a)" (click)="change(a.kind)">Change</button></div>
                      } @else {
                      <form class="cx-ids" (submit)="$event.preventDefault(); saveSecrets('zoom', { account_id: za.value, client_id: zc.value, client_secret: held()['client_secret'] }, zs)">
                        <div class="field"><label for="cx-za">Account ID</label><input id="cx-za" #za [value]="a.tenant ?? ''" autocomplete="off" spellcheck="false" [attr.aria-invalid]="!!errors()['account_id']" />@if (errors()['account_id']; as e) {<p class="field-error" role="alert"><app-i m="late" [s]="14" [b]="true" />{{ e }}</p>}</div>
                        <div class="field"><label for="cx-zc">Client ID</label><input id="cx-zc" #zc [value]="a.client_id" autocomplete="off" spellcheck="false" [attr.aria-invalid]="!!errors()['client_id']" />@if (errors()['client_id']; as e) {<p class="field-error" role="alert"><app-i m="late" [s]="14" [b]="true" />{{ e }}</p>}</div>
                        <div class="field"><label for="cx-zs">Client Secret</label><input id="cx-zs" #zs (appSecret)="hold('client_secret', $event)" [attr.aria-invalid]="!!errors()['client_secret']" [placeholder]="a.has_secret ? 'Kept, sealed' : ''" />@if (errors()['client_secret']; as e) {<p class="field-error" role="alert"><app-i m="late" [s]="14" [b]="true" />{{ e }}</p>}</div>
                        <button class="btn" [class.primary]="i === at(a)">Save and test</button>
                      </form>
                      }
                    }
                    @case ('file') {
                      <label class="cx-drop" [class.over]="over()" (dragover)="$event.preventDefault(); over.set(true)" (dragleave)="over.set(false)" (drop)="$event.preventDefault(); over.set(false); file($event.dataTransfer?.files?.[0])">
                        <app-i m="doc" [s]="20" /><span>@if (a.client_id) {<b>{{ a.client_id }}</b>} @else {<b>Drop the client file Google gave you</b>}<span class="meta">{{ a.client_id ? 'Drop another to change it' : 'or choose it in Downloads: client_secret_….json' }}</span></span>
                        <input type="file" accept="application/json,.json" aria-label="The client file" [attr.aria-invalid]="!!errors()['client_file']" (change)="file($any($event.target).files[0]); $any($event.target).value = ''" /></label>
                      @if (errors()['client_file']; as e) {<p class="field-error" role="alert"><app-i m="late" [s]="14" [b]="true" />{{ e }}</p>}
                      @if (clientPage(a); as href) {<div class="cx-go"><a class="btn sm" [href]="href" target="_blank" rel="noopener noreferrer"><app-i m="out" [s]="16" />{{ t('google.open_client', 'Open its client at Google') }}</a></div>}
                    }
                    @case ('ids') {
                      <form class="cx-ids" (submit)="$event.preventDefault(); saveApp('microsoft', { tenant: tn.value, client_id: ci.value })">
                        <div class="field"><label for="cx-tn">Directory (tenant) ID</label><input id="cx-tn" #tn [value]="a.tenant ?? ''" placeholder="72f988bf-86f1-41af-91ab-2d7cd011db47" spellcheck="false" [attr.aria-invalid]="!!errors()['tenant']" />@if (errors()['tenant']; as e) {<p class="field-error" role="alert"><app-i m="late" [s]="14" [b]="true" />{{ e }}</p>}</div>
                        <div class="field"><label for="cx-ci">Application (client) ID</label><input id="cx-ci" #ci [value]="a.client_id" placeholder="8e1f2c3a-4b5d-4e6f-8a9b-0c1d2e3f4a5b" spellcheck="false" [attr.aria-invalid]="!!errors()['client_id']" />@if (errors()['client_id']; as e) {<p class="field-error" role="alert"><app-i m="late" [s]="14" [b]="true" />{{ e }}</p>}</div>
                        <button class="btn" [class.primary]="i === at(a)">Save</button>
                      </form>
                    }
                    @case ('cert') {
                      <p class="meta">{{ a.notes[1] }}</p>
                      @if (a.certificate) {<div class="cx-copy"><app-i m="doc" [s]="18" /><code>crm-certificate.pem</code><a class="btn sm" [class.primary]="i === at(a)" [href]="pem(a.certificate)" download="crm-certificate.pem"><app-i m="export" [s]="16" />Download</a></div>}
                    }
                    @case ('test') {
                      @if (chatty(a)) {
                        <p class="meta">The CRM asks {{ systemName(a.kind) }} who the app is there.@if (a.kind === 'slack' && a.cold_start?.may_miss) {<app-info [text]="'If Slack ever says the CRM didn’t answer in time, the CRM was asleep: its answer still comes a moment later. ' + a.cold_start!.awake + ' never starts cold.'" />}</p>
                        <div class="cx-go"><button type="button" class="btn" [class.primary]="i === at(a)" [disabled]="!a.has_secret" (click)="test(a.kind)">{{ a.tested_as ? 'Test again' : 'Test' }}</button>@if (a.state === 'ready' && a.tested_as) {<span class="cx-ok"><app-i m="done" [s]="14" [b]="true" />{{ a.tested_as }}</span>}</div>
                        @if (a.state === 'failing' && joined(a.kind)?.error; as why) {<p class="cx-why"><app-i m="late" [s]="14" [b]="true" />{{ why }}</p>}
                        @else if (a.state === 'failing') {<p class="cx-why"><app-i m="late" [s]="14" [b]="true" />The last test failed. Test again once it is fixed there.</p>}
                        @if (a.kind === 'slack' && a.state === 'ready') {
                          @if (reachable(a)) {<p class="meta">Last, at Slack: under Event Subscriptions, press Verify beside the Request URL.</p>
                            <div class="cx-go"><a class="btn sm" [href]="slackPage(a, 'event-subscriptions') || 'https://api.slack.com/apps'" target="_blank" rel="noopener noreferrer"><app-i m="out" [s]="16" />{{ slackPage(a, 'event-subscriptions') ? t('slack.open_events', 'Open Event Subscriptions') : t('slack.open', 'Open Slack') }}</a></div>}
                          @else {<p class="cx-note"><app-i m="info" [s]="14" />{{ t('slack.local', 'Slack can’t reach this CRM at its address: /crm, link previews and Verify wait for it at a public https address. Alerts work, and the conversations its app is in are read on Test and every few minutes.') }}</p>}
                        }
                      } @else {
                        <p class="meta">Sign in as yourself there once. Nothing is kept from it but that it worked.</p>
                        @if (a.kind === 'google') {<p class="cx-note"><app-i m="info" [s]="14" />{{ consent() }}</p>}
                        <div class="cx-go"><button type="button" class="btn" [class.primary]="i === at(a)" [disabled]="!a.client_id" (click)="go(a.kind, 'test')">{{ a.tested_as ? 'Test again' : 'Test' }}</button>@if (a.state === 'ready' && a.tested_as) {<span class="cx-ok"><app-i m="done" [s]="14" [b]="true" />{{ a.tested_as }}</span>}</div>
                      }
                      @if (said() && !saidIn()) {<p class="cx-said" role="alert"><app-i m="late" [s]="18" />{{ said() }}</p>}
                    }
                    @case ('people') {
                      @if (!alone()) {<p class="meta">Each person finds My mailbox in their own menu, and in the composer the first time they write.</p>}
                      @else if (a.kind === 'google') {<p class="cx-note"><app-i m="info" [s]="14" />{{ consent() }}</p>}
                      <div class="cx-go"><button type="button" class="btn" [class.primary]="i === at(a)" [disabled]="alone() ? !a.client_id : a.state !== 'ready'" (click)="go(a.kind, 'personal')">Connect my mailbox</button></div>
                    }
                  }}
                </div>
              </li>
            }
          </ol>
        </section>
      } @else if (guide() === 'teams' && d.teams; as tm) {
        <section class="card cx-guide" aria-label="Set up Microsoft Teams">
          <header class="cx-gh"><h2>Microsoft Teams, step by step</h2><span class="grow"></span><button type="button" class="btn quiet sm icon" aria-label="Close" (click)="guide.set('')"><app-i m="close" [s]="16" [b]="true" /></button></header>
          <ol class="cx-steps">
            @let refused = !!errors()['url'] || !!errors()['name'];
            <li [class.done]="tm.channels.length" [class.now]="!tm.channels.length && !refused">
              <span class="cx-n">@if (tm.channels.length) {<app-i m="done" [s]="14" [b]="true" />} @else if (!refused) {<app-face [name]="api.me()?.name" [yours]="true" />} @else {<i></i>}</span>
              <div class="cx-step"><h3>In the channel, make a workflow</h3><p class="meta">{{ tm.notes[0] }}</p><p class="meta">{{ tm.notes[2] }}</p>
                <div class="cx-go"><a class="btn sm" href="https://teams.microsoft.com/" target="_blank" rel="noopener noreferrer"><app-i m="out" [s]="16" />Open Teams</a></div></div>
            </li>
            <li [class.done]="tm.channels.length" [class.now]="refused">
              <span class="cx-n">@if (tm.channels.length) {<app-i m="done" [s]="14" [b]="true" />} @else if (refused) {<app-face [name]="api.me()?.name" [yours]="true" />} @else {<i></i>}</span>
              <div class="cx-step"><h3>@if (tm.channels.length) {Add another channel} @else {Paste its link here}</h3>
                <form class="cx-ids" (submit)="$event.preventDefault(); addChannel(cn.value, held()['url'] ?? '', $any($event.target))">
                  <div class="field"><label for="cx-cn">Channel name</label><input id="cx-cn" #cn autocomplete="off" placeholder="Sales wins" [attr.aria-invalid]="!!errors()['name']" />@if (errors()['name']; as e) {<p class="field-error" role="alert"><app-i m="late" [s]="14" [b]="true" />{{ e }}</p>}</div>
                  <div class="field"><label for="cx-cu">Webhook link from the channel’s workflow</label><input id="cx-cu" #cu (appSecret)="hold('url', $event)" placeholder="https://….environment.api.powerplatform.com/…" [attr.aria-invalid]="!!errors()['url']" />@if (errors()['url']; as e) {<p class="field-error" role="alert"><app-i m="late" [s]="14" [b]="true" />{{ e }}</p>}</div>
                  <button class="btn" [class.primary]="!tm.channels.length">Add</button>
                </form>
                @if (said() && !saidIn()) {<p class="cx-said" role="alert"><app-i m="late" [s]="18" />{{ said() }}</p>}
              </div>
            </li>
          </ol>
          @if (tm.channels.length) {
            <ul class="cx-chans" aria-label="Teams channels">
              @for (ch of tm.channels; track ch.id) {
                <li><app-link state="ok" /><div class="cx-who"><b>#{{ ch.name }}<app-info [text]="'Posted through ' + ch.host" /></b><span class="meta">{{ ch.used_by ? plural(ch.used_by, 'flow posts here', 'flows post here') : 'No flow posts here yet' }}</span></div><span class="grow"></span>
                  <button type="button" class="btn sm" [attr.aria-label]="'Test ' + ch.name" (click)="testChannel(ch)">Test</button><button type="button" class="btn quiet sm" [attr.aria-label]="'Remove ' + ch.name" (click)="removeChannel(ch)">Remove</button></li>
              }
            </ul>
          }
        </section>
      }

      <section class="card cx-all" aria-label="Mailboxes">
        <header class="cx-gh"><h2>Mailboxes</h2><span class="meta">{{ plural(live().length, 'connected', 'connected') }}</span></header>
        @for (c of live(); track c.id) {
          <div class="cx-one"><app-mailbox [conn]="c" [who]="true" (disconnect)="disconnect($event)" (retry)="retry($event)" (again)="again($event)" /></div>
        } @empty {
          <app-state m="mail" line="Nobody has connected a mailbox yet" [small]="true" [flat]="true">@if (d.sealing && !d.systems.length) {<button type="button" class="btn quiet sm" (click)="practice()">Try a practice mailbox</button>}</app-state>
        }
      </section>

      @if (settings(); as s) {
        <section class="card cx-set" aria-label="Mail settings">
          <header class="cx-gh"><h2>How mail is kept</h2></header>
          <div class="cx-row"><span class="cx-l">{{ t('connections.passwords', 'Mailboxes by password') }}<app-info [text]="t('connections.passwords_about', 'Anyone may connect a mailbox with its address and a password, which opens all of it. It is kept sealed. Switched off, those connected stop and their passwords are deleted.')" /></span><input type="checkbox" role="switch" class="swi" [attr.aria-label]="t('connections.passwords', 'Mailboxes by password')" [checked]="d.passwords" (change)="allow($any($event.target))" /></div>
          <div class="cx-row"><span class="cx-l">First sync reads back</span><span class="seg" role="radiogroup" aria-label="A first sync reads back">@for (n of [30, 90, 365]; track n) {<button type="button" role="radio" [attr.aria-checked]="s.mail_days === n" [class.on]="s.mail_days === n" (click)="setting({ mail_days: n })">{{ n }} days</button>}</span></div>
          @if (!api.cat()?.alone) {<div class="cx-row"><span class="cx-l">Who sees a person’s mail<app-info text="Its owner alone: a thread is its owner’s until they share it. Everyone: it is read by whoever may read the record it is on. Either way a person can make a thread private." /></span><span class="seg" role="radiogroup" aria-label="Mail from a person’s own mailbox">
            <button type="button" role="radio" [attr.aria-checked]="s.personal_mail !== 'shared'" [class.on]="s.personal_mail !== 'shared'" (click)="setting({ personal_mail: 'owner' })">Its owner alone</button>
            <button type="button" role="radio" [attr.aria-checked]="s.personal_mail === 'shared'" [class.on]="s.personal_mail === 'shared'" (click)="setting({ personal_mail: 'shared' })">Everyone on the record</button></span></div>}
          <div class="cx-row"><span class="cx-l">{{ t('capture.title', 'Activity capture') }}<app-info [text]="t('capture.row_about', 'What is kept of mail, calendars and Zoom: the company’s domains, what is never captured, role addresses that aren’t sales.')" /></span><a class="btn sm" routerLink="/setup/capture">{{ t('capture.rules', 'Capture rules') }}</a></div>
          <div class="cx-row"><span class="cx-l">Sequence mail a day<app-info text="How many sequence mails each mailbox sends in a day, unless it has a number of its own." /></span><input class="chip chipin cx-num" type="number" inputmode="numeric" min="1" max="2000" aria-label="Sequence mail a day, each mailbox" [value]="s.sequence_daily_limit" #lim (change)="setting({ sequence_daily_limit: +lim.value })" /></div>
          <div class="cx-row"><span class="cx-l">Notices sent from<app-info text="The mailbox the CRM’s own notices and scheduled reports go out from." /></span><label class="chip pickc"><select aria-label="Notices and reports go from" #nb (change)="setting({ notice_mailbox_id: +nb.value || null })"><option value="">The first support mailbox</option>@for (m of mailboxes(); track m.id) {<option [value]="m.id" [selected]="m.id === s.notice_mailbox_id">{{ m.address }}</option>}</select><app-i m="opens" [s]="12" [b]="true" /></label></div>
        </section>
      }
      <app-dialog [open]="stopping()" (closed)="stopping.set(false)">
        <h2 head>{{ t('connections.passwords_stop', 'Stop mailboxes by password?') }}</h2>
        <div class="dialog-body"><p>{{ t('connections.passwords_stop_said', '{n, plural, one {{names} stops and its password is deleted.} other {{names} stop and their passwords are deleted.}} Mail already kept stays.', { n: byPassword().length, names: list(byPassword()) }) }}</p></div>
        <footer class="dialog-foot"><button type="button" class="btn quiet" (click)="stopping.set(false)">{{ t('mail.cancel', 'Cancel') }}</button><button type="button" class="btn danger" (click)="stopping.set(false); allowed(false)">{{ t('connections.passwords_stop_do', 'Stop them') }}</button></footer>
      </app-dialog>
      <app-dialog [open]="adding()" (closed)="adding.set(false); known.set('')">
        <h2 head>{{ support().length ? 'Connect another support mailbox' : 'Connect a support mailbox' }}</h2>
        <div class="dialog-body cx-addbox">
          @if (teams().length) {
            <div class="field"><label for="cx-st">Its cases go to</label><select id="cx-st" #team (change)="supportTeam.set(+team.value || undefined)"><option value="">No team</option>@for (t of teams(); track t['id']) {<option [value]="t['id']" [selected]="t['id'] === supportTeam()">{{ t['name'] }}</option>}</select></div>
          }
          @if (data()?.passwords && adding()) {<app-by-password mailbox="support" [known]="known()" [team]="supportTeam()" [systems]="data()!.systems" (road)="go($event, 'support', supportTeam())" (done)="supportJoined()" />}
          @else {<p class="meta">You sign in there as the support address, and its new mail becomes cases.</p>}
        </div>
        <footer class="dialog-foot"><button type="button" class="btn quiet" (click)="adding.set(false)">Cancel</button>
          @for (k of data()?.systems ?? []; track k) {<button type="button" class="btn" [class.primary]="$first && !data()?.passwords" (click)="go(k, 'support', supportTeam())">{{ data()?.passwords || (data()?.systems?.length ?? 0) > 1 ? 'Connect at ' + systemName(k) : 'Connect' }}</button>}</footer>
      </app-dialog>
    }
  `,
})
export class SetupConnections extends Page {
  protected readonly when = when;
  protected readonly kindOf = kindOf;
  protected readonly waits = waits;
  /** Support mail being connected: its team, then its system. */
  protected readonly supportTeam = signal<number | undefined>(undefined);
  /** The saved values being changed, of Slack or Zoom. */
  protected readonly changing = signal('');
  /** The finished steps of a path opened again. */
  private readonly unfolded = signal<string[]>([]);
  protected readonly plural = plural;
  protected readonly keyLine = 'export CRM_SEAL_KEY="$(openssl rand -hex 32)"';
  protected readonly guide = signal('');
  protected readonly over = signal(false);
  protected readonly teams = signal<Rec[]>([]);
  protected readonly granted = granted;
  protected readonly scoped = scoped;
  /** One person here: connecting their mailbox is the test of the app, so they sign in there once. */
  protected readonly alone = computed(() => !!this.api.cat()?.alone);
  protected consent() { return t('google.consent', 'At Google, tick Select all. If Google says it hasn’t verified the app, the app is your own: press Continue.'); }
  /** Google's app is of its Personal type: offered first to one person with a gmail.com address, until they pick. */
  protected readonly picked = signal<boolean | undefined>(undefined);
  protected readonly personal = computed(() => this.picked() ?? (this.alone() && this.api.who.hasValue() && free.test(this.api.who.value().email)));
  protected path(a: App) { return a.kind === 'google' && this.personal() ? howAlone() : how[a.kind]; }
  protected readonly guided = computed(() => this.data()?.apps?.find(a => a.kind === this.guide()));
  protected readonly mailApps = computed(() => (this.data()?.apps ?? []).filter(a => !this.chatty(a)));
  protected readonly chatApps = computed(() => (this.data()?.apps ?? []).filter(a => this.chatty(a)));
  /** The one card whose Test is the next act: the first app made and not yet tested. */
  protected readonly nextTest = computed(() => (this.data()?.apps ?? []).find(a => this.appLink(a) === 'you'));
  protected readonly live = computed(() => (this.data()?.connections ?? []).filter(c => c.state !== 'disconnected' && mailKinds.includes(c.system)));
  protected readonly support = computed(() => this.live().filter(c => c.mailboxes.some(m => m.kind === 'support')));
  protected readonly supportBroken = computed(() => this.support().some(c => linkOf(c) !== 'ok'));
  protected readonly mailboxes = computed(() => this.live().filter(c => c.state === 'connected').flatMap(c => c.mailboxes));
  protected readonly settings = computed(() => this.data()?.settings);

  constructor() {
    super();
    const at = inject(ActivatedRoute).snapshot, q = at.queryParamMap, injector = inject(Injector);
    this.load().then(() => {
      // Back from a test or a save, the path opens where it stands; with nothing set up, at the first system.
      const apps = this.mailApps();
      if (q.get('guide')) this.guide.set(q.get('guide')!);
      else if (this.data()?.sealing && apps.length && !apps.some(a => a.state === 'ready')) this.guide.set(apps.find(a => a.client_id)?.kind ?? '');
      // Back from a test at Google or Microsoft, or from connecting a support mailbox: its card is in sight, how it stands in focus.
      if (at.fragment?.startsWith('cx-')) afterNextRender(() => {
        const card = document.getElementById(at.fragment!), state = card?.querySelector<HTMLElement>('.cx-box > :last-child');
        card?.scrollIntoView({ block: 'center', behavior: 'instant' });
        if (state) { state.tabIndex = -1; state.focus({ preventScroll: true }); }
      }, { injector });
    });
    effect(() => {
      if (this.api.admin() && !this.api.cat()?.alone) untracked(() => this.api.list('team', { fields: ['name'], limit: 200 }).then(p => this.teams.set(p.records), () => undefined));
    });
    const stop = this.api.onChange(object => (object === 'connection' || object === '*') && this.load());
    effect(onCleanup => onCleanup(stop));
    // What was refused is about the path it was said on: another path opens without it.
    effect(() => { this.guide(); untracked(() => { this.said.set(''); this.errors.set({}); this.changing.set(''); this.appTyped.set(''); this.held.set({}); }); });
  }

  /** Slack's App ID as it is being typed or pasted, alone or in an address of the app's. */
  protected readonly appTyped = signal('');
  /** A page of the company's app at Slack, by its id as typed or as kept: empty while neither is known. */
  protected slackPage(a: App, page: string) {
    const id = slackApp.exec(this.appTyped())?.[1] ?? slackApp.exec(a.client_id)?.[1];
    return id ? `https://api.slack.com/apps/${id}/${page}` : '';
  }
  /** Slack calls the CRM only at a public https address: an IP, a bare name or plain http it can't reach. */
  protected reachable(a: App) {
    const at = new URL(a.request_address!);
    return at.protocol === 'https:' && at.hostname.includes('.') && !/^[\d.]+$|^\[/.test(at.hostname);
  }
  /** What was granted, in words; link previews only where Slack can reach the CRM to ask for them. */
  protected chips(a: App, c: Conn) { return granted(c.granted).filter(g => g !== 'Link previews' || a.kind !== 'slack' || this.reachable(a)); }
  /** Google's client's own page, from the project and client its file named: its redirect URIs, its secrets, and Delete. */
  protected clientPage(a: App) { return a.kind === 'google' && a.client_id && a.tenant ? `https://console.cloud.google.com/auth/clients/${a.client_id}?project=${a.tenant}` : ''; }
  /** What was put in the boxes for secrets, by its field: the boxes themselves show dots, and hold nothing else. */
  protected readonly held = signal<Record<string, string>>({});
  protected hold(field: string, secret: string) { this.held.update(h => ({ ...h, [field]: secret })); }

  /** Slack and Zoom are set up by pasting secrets back and tested by the CRM asking; mail by signing in. */
  protected chatty(a: App) { return a.kind === 'slack' || a.kind === 'zoom'; }
  protected made(a: App) { return this.chatty(a) ? a.has_secret : !!a.client_id; }
  protected appLink(a: App) { return !this.made(a) ? 'off' : a.state === 'ready' ? 'ok' : a.state === 'failing' ? 'broken' : 'you'; }
  /** Slack tested with an app made from an older manifest: it must be updated there to read conversations. */
  protected updating(a: App) { return a.kind === 'slack' && this.appLink(a) === 'ok' && !!a.lacks?.length; }
  /** Slack tested and lacking nothing: the conversations it reads stand on its card. */
  protected reads(a: App) { return a.kind === 'slack' && this.appLink(a) === 'ok' && !a.lacks?.length && !!this.joined('slack'); }
  /** Nothing is set up anywhere yet: the first system's Set up is the next act. */
  protected first(a: App) { const apps = this.data()?.apps ?? []; return !apps.some(x => this.made(x)) && apps[0] === a && !!this.data()?.sealing; }
  /** Slack's or Zoom's connection, once a Test made it. */
  protected joined(kind: string) { return this.data()?.connections.find(c => c.system === kind && c.state !== 'disconnected'); }
  protected boxes(kind: string) { return this.live().filter(c => c.system === kind).length; }
  protected steps(a: App): Step[] {
    const tested = a.state === 'ready', mine = this.live().some(c => c.system === a.kind && c.user_id === this.api.me()?.id);
    // Slack or Zoom no longer taking what was pasted: pasting it again is the step to do.
    const kept = a.has_secret && this.joined(a.kind)?.state !== 'reconnect';
    if (a.kind === 'slack') return [{ key: 'make', title: 'At Slack, make the app from its manifest', done: a.has_secret }, { key: 'secrets', title: 'Paste back its two secrets', done: kept }, { key: 'test', title: 'Test it', done: tested }];
    if (a.kind === 'zoom') return [{ key: 'make', title: 'At Zoom’s App Marketplace, build the app', done: a.has_secret }, { key: 'zoomids', title: 'Bring back its three values', done: kept }, { key: 'test', title: 'Test it', done: tested }];
    const last = (this.alone() ? [{ key: 'people', title: t('google.people_one', 'Connect your mailbox'), done: mine && tested }] : [{ key: 'test', title: 'Test it', done: tested }, { key: 'people', title: t('google.people', 'Everyone connects their own mailbox'), done: mine }]) as Step[];
    return a.kind === 'google'
      ? [{ key: 'make', title: 'At Google Cloud, make the app', done: !!a.client_id }, { key: 'file', title: 'Bring back its client file', done: !!a.client_id }, ...last]
      : [{ key: 'make', title: 'At Microsoft Entra, register the app', done: !!a.client_id }, { key: 'ids', title: 'Bring back its two IDs', done: !!a.client_id }, { key: 'cert', title: 'Upload the certificate there', done: tested }, ...last];
  }
  /** The step that is the Admin's to do now: the first not done. */
  protected at(a: App) {
    const steps = this.steps(a), wrong = Object.keys(this.errors()).map(f => (f === 'client_id' ? (a.kind === 'zoom' ? 'zoomids' : a.kind === 'slack' ? 'secrets' : 'ids') : fieldStep[f])).find(Boolean);
    const there = steps.findIndex(s => s.key === wrong);
    return there >= 0 ? there : steps.findIndex(s => !s.done);
  }
  /** A finished step's instructions fold to its ticked line while another is the one to do. */
  protected folded(s: Step, i: number, a: App) { return s.key === 'make' && s.done && i !== this.at(a) && !this.unfolded().includes(a.kind + s.key); }
  protected unfold(key: string) { this.unfolded.update(k => [...k, this.guide() + key]); }
  /** An ID as it is shown once saved: its last four. */
  /** Changing what was saved: its fields open, the first ready to type in. */
  protected change(kind: string) {
    this.changing.set(kind);
    setTimeout(() => document.querySelector<HTMLInputElement>('.cx-guide .cx-ids input')?.focus());
  }
  /** A support mailbox being connected: its team is picked first, then where it signs in. */
  protected readonly adding = signal(false);
  protected readonly supportBoxes = computed(() => this.support().flatMap(c => c.mailboxes.filter(m => m.kind === 'support')));
  protected teamName(id: number) { return (this.teams().find(t => t['id'] === id)?.['name'] as string) ?? 'a team'; }
  protected tail(id?: string) { return id ? '••••' + id.slice(-4) : ''; }
  protected returnOf(manifest: string) { return (JSON.parse(manifest)?.settings?.event_subscriptions?.request_url as string) ?? ''; }
  protected copy(text: string) { navigator.clipboard.writeText(text).then(() => this.toasts.show('Copied')); }
  protected pem(cert: string) { return 'data:application/x-pem-file;charset=utf-8,' + encodeURIComponent(cert); }
  protected async file(f?: File) { if (f) this.saveApp('google', { client_file: await f.text() }); }
  protected saveApp(kind: string, body: object) { this.act(async () => { this.data.set(await this.mail.saveApp(kind, body)); }, 'Saved'); }
  /** A secret is kept sealed and never shown again: its field empties once it is saved. */
  protected saveSecrets(kind: string, body: object, ...secrets: HTMLInputElement[]) {
    this.act(async () => {
      this.data.set(await this.mail.saveApp(kind, body));
      for (const f of secrets) f.value = '';
      this.held.set({});
      this.changing.set('');
      this.data.set(await this.mail.testApp(kind));
    }, 'Saved, sealed, and the test passed');
  }
  protected test(kind: string) { this.act(async () => { this.data.set(await this.mail.testApp(kind)); }, 'The test passed'); }
  protected addChannel(name: string, url: string, form: HTMLFormElement) { this.act(async () => { await this.mail.addTeams(name, url); form.reset(); this.held.set({}); }, `${name} added`); }
  protected testChannel(ch: Channel) { this.act(() => this.mail.testTeams(ch.id), `A card was sent to ${ch.name}`); }
  protected removeChannel(ch: Channel) { this.act(() => this.mail.removeTeams(ch.id), `${ch.name} removed`); }
  protected readonly byPassword = computed(() => this.live().filter(c => c.system === 'imap').map(c => c.account));
  protected readonly list = list;
  /** The support mailbox whose password is asked again. */
  protected readonly known = signal('');
  protected readonly stopping = signal(false);
  private readonly passwords = inject(PasswordApi);
  private readonly router = inject(Router);
  protected allow(box: HTMLInputElement) {
    if (box.checked || !this.byPassword().length) return void this.allowed(box.checked);
    box.checked = true;
    this.stopping.set(true);
  }
  protected allowed(on: boolean) { return this.act(() => this.passwords.allow(on), on ? t('connections.passwords_on', 'Mailboxes by password are on') : t('connections.passwords_off', 'Mailboxes by password are off')); }
  protected supportJoined() { this.act(async () => { this.adding.set(false); this.known.set(''); this.mail.work(); }, t('connections.joined', 'Mailbox connected')); }
  protected again(c: Conn) {
    if (c.system !== 'imap') this.go(c.system, 'personal');
    else if (c.mailboxes[0].kind !== 'support') this.router.navigateByUrl('/connections');
    else {
      this.known.set(c.account);
      this.adding.set(true);
    }
  }
  protected setting(change: Partial<MailSettings>) { this.act(() => this.mail.saveSettings({ ...this.settings()!, ...change })); }
  protected practice() { this.act(async () => { await this.mail.practice(); this.mail.work(); }, 'Practice mailbox connected'); }
}
