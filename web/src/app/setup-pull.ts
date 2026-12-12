import { Component, ViewEncapsulation, computed, effect, inject, input, signal, untracked } from '@angular/core';
import { Router, RouterLink } from '@angular/router';
import { Api, refusal } from './api';
import { Glyph, Late } from './crm/marks';
import { parts, slot, t } from './i18n';
import { Credentials, SetupApi, Vendor } from './setup-api';
import { MoveTrack, rebuilt, trackOf, vendorName, vendors } from './setup-move-track';
import { AgentLine } from './agent-line';
import { SampleNote } from './crm/sample-note';

interface Box { key: keyof Credentials; label: () => string; tip?: () => string; secret?: boolean; hint?: string }
interface Way { make: () => string; steps: () => string[]; note: () => string; boxes: Box[]; opens?: { label: () => string; at: (address: string) => string | undefined } }
/** What a pull brings: what it is called there, and where it lands here. */
type Brings = [() => string, () => string][];

/** What each system needs pasted, and where its admin makes it (docs/MOVING.md says the rest). */
const ways: Record<Vendor, Way> = {
  salesforce: {
    make: () => t('pull.sf.make', 'Make the key in Salesforce'),
    steps: () => [t('pull.sf.step1', 'In Salesforce Setup, open External Client App Manager, then New External Client App.'), t('pull.sf.step2', 'Enable OAuth and turn on the client credentials flow.'),
      t('pull.sf.step3', 'Name a run-as user who can read everything you move.'), t('pull.sf.step4', 'Copy its Consumer key and Consumer secret into the boxes below.')],
    note: () => t('pull.sf.note', 'Enterprise, Unlimited and Developer Edition have the API; Professional only with its API add-on.'),
    boxes: [
      { key: 'address', label: () => t('pull.sf.domain', 'My Domain'), hint: 'acme.my.salesforce.com', tip: () => t('pull.sf.domain.tip', 'Setup, then My Domain. It ends in .my.salesforce.com.') },
      { key: 'client_id', label: () => t('pull.sf.key', 'Consumer key'), secret: true },
      { key: 'secret', label: () => t('pull.sf.secret', 'Consumer secret'), secret: true },
    ],
    opens: { label: () => t('pull.sf.open', 'Open its Setup'), at: a => (/^[a-z0-9-]+(\.[a-z0-9-]+)*\.my\.salesforce\.com$/.test(a) ? `https://${a}/lightning/setup/SetupOneHome/home` : undefined) },
  },
  hubspot: {
    make: () => t('pull.hs.make', 'Make the key in HubSpot'),
    steps: () => [t('pull.hs.step1', 'In HubSpot, open Settings, then Integrations, then Service Keys.'),
      t('pull.hs.step2', 'Give it read scopes for contacts, companies, deals, tickets, owners, products, line items, quotes, lists, schemas and sales email.'), t('pull.hs.step3', 'Copy the key into the box below.')],
    note: () => t('pull.hs.note', 'A legacy private app’s token works too.'),
    boxes: [{ key: 'token', label: () => t('pull.hs.key', 'Service key'), secret: true }],
  },
  zendesk: {
    make: () => t('pull.zd.make', 'Make the key in Zendesk'),
    steps: () => [t('pull.zd.step1', 'In Zendesk Admin Center, open Apps and integrations, then APIs, then OAuth clients.'), t('pull.zd.step2', 'Make a client while signed in as an admin: its secret shows once.'),
      t('pull.zd.step3', 'Copy its identifier and secret into the boxes below.')],
    note: () => t('pull.zd.note', 'The CRM reads Zendesk as the admin who made the client.'),
    boxes: [
      { key: 'address', label: () => t('pull.zd.address', 'Zendesk address'), hint: 'acme.zendesk.com' },
      { key: 'client_id', label: () => t('pull.zd.id', 'Client identifier') },
      { key: 'secret', label: () => t('pull.zd.secret', 'Client secret'), secret: true },
    ],
    opens: { label: () => t('pull.zd.open', 'Open its OAuth clients'), at: a => {
      const host = a.includes('.') ? a : `${a}.zendesk.com`;
      return /^[a-z0-9-]+\.zendesk\.com$/.test(host) ? `https://${host}/admin/apps-integrations/apis/oauth-clients` : undefined;
    } },
  },
};
/** Zendesk's older way: an API token made before Zendesk retired them. */
const legacy: Way = {
  make: () => t('pull.zd.token.make', 'Find your API token in Zendesk'),
  steps: () => [t('pull.zd.token.step1', 'In Zendesk Admin Center, open Apps and integrations, then APIs.'), t('pull.zd.token.step2', 'Copy your Zendesk address, the email of the admin who made the token, and the token into the boxes below.')],
  note: () => t('pull.zd.token.note', 'Zendesk no longer makes new API tokens; one made before works until April 30, 2027.'),
  boxes: [
    { key: 'address', label: () => t('pull.zd.address', 'Zendesk address'), hint: 'acme.zendesk.com' },
    { key: 'email', label: () => t('pull.zd.email', 'Admin’s email'), hint: 'you@acme.com' },
    { key: 'token', label: () => t('pull.zd.token', 'API token'), secret: true },
  ],
};
/** What a pull from each system brings, object by object as that system names them, and where each lands here. */
const brings: Record<Vendor, Brings> = {
  salesforce: [
    [() => t('pull.sf.people.theirs', 'Account, Contact, Lead'), () => t('pull.sf.people', 'Accounts, contacts and leads; a converted lead joined to what it became')],
    [() => t('pull.sf.deals.theirs', 'Opportunity'), () => t('pull.sf.deals', 'Opportunities, with their contact roles and products; each stage is matched to a stage here, and you pick where one has no match')],
    [() => t('pull.sf.products.theirs', 'Product2, Pricebook2, PricebookEntry'), () => t('pull.sf.products', 'Products and price books')],
    [() => t('pull.sf.quotes.theirs', 'Quote, QuoteLineItem'), () => t('pull.sf.quotes', 'Quotes and their lines')],
    [() => t('pull.sf.campaigns.theirs', 'Campaign, CampaignMember'), () => t('pull.sf.campaigns', 'Campaigns and their members')],
    [() => t('pull.sf.cases.theirs', 'Case, CaseComment'), () => t('pull.sf.cases', 'Cases, with their comments; each status is matched to a status here')],
    [() => t('pull.sf.timeline.theirs', 'Task, Event, EmailMessage, Note'), () => t('pull.sf.timeline', 'Calls, meetings, mail and notes, on each record’s timeline')],
    [() => t('pull.sf.files.theirs', 'ContentVersion'), () => t('pull.sf.files', 'Files, on the records they hang on, up to 25 MB each; a larger one is listed for you')],
    [() => t('pull.sf.owners.theirs', 'User'), () => t('pull.sf.owners', 'Owners, matched to people here by email; someone not here yet keeps their records until they join')],
    [() => t('pull.sf.custom.theirs', 'Custom objects and fields (__c)'), () => t('pull.sf.custom', 'Your own objects and fields, made here as yours')],
  ],
  hubspot: [
    [() => t('pull.hs.companies.theirs', 'Companies'), () => t('pull.hs.companies', 'Accounts')],
    [() => t('pull.hs.contacts.theirs', 'Contacts'), () => t('pull.hs.contacts', 'Contacts, on their company’s account; one whose lifecycle stage is before Opportunity becomes a lead')],
    [() => t('pull.hs.deals.theirs', 'Deals'), () => t('pull.hs.deals', 'Opportunities, on their company’s account; each deal stage is matched to a stage here')],
    [() => t('pull.hs.tickets.theirs', 'Tickets'), () => t('pull.hs.tickets', 'Cases; each status is matched to a status here')],
    [() => t('pull.hs.products.theirs', 'Products, Line items, Quotes'), () => t('pull.hs.products', 'Products, an opportunity’s lines, and quotes')],
    [() => t('pull.hs.tasks.theirs', 'Tasks'), () => t('pull.hs.tasks', 'Tasks, on the records they are about')],
    [() => t('pull.hs.timeline.theirs', 'Notes, Calls, Emails, Meetings'), () => t('pull.hs.timeline', 'On each record’s timeline, with the files attached to them, up to 25 MB each')],
    [() => t('pull.hs.owners.theirs', 'Owners'), () => t('pull.hs.owners', 'Owners, matched to people here by email')],
    [() => t('pull.hs.custom.theirs', 'Custom objects, custom properties'), () => t('pull.hs.custom', 'Your own objects and properties, made here as yours')],
  ],
  zendesk: [
    [() => t('pull.zd.orgs.theirs', 'Organizations'), () => t('pull.zd.orgs', 'Accounts; one that is already here from another system is shown for you to say so')],
    [() => t('pull.zd.users.theirs', 'End users'), () => t('pull.zd.users', 'Contacts, on their organization’s account')],
    [() => t('pull.zd.tickets.theirs', 'Tickets'), () => t('pull.zd.tickets', 'Cases, with their priority, type and tags; each status is matched to a status here, and a good or bad rating comes with its comment')],
    [() => t('pull.zd.comments.theirs', 'Comments'), () => t('pull.zd.comments', 'The case’s conversation: public replies as replies the customer saw, internal ones as notes')],
    [() => t('pull.zd.files.theirs', 'Attachments'), () => t('pull.zd.files', 'Files on the case, up to 25 MB each; a larger one is listed for you')],
    [() => t('pull.zd.articles.theirs', 'Help center articles'), () => t('pull.zd.articles', 'Knowledge articles')],
    [() => t('pull.zd.agents.theirs', 'Agents, admins'), () => t('pull.zd.agents', 'Owners, matched to people here by email')],
    [() => t('pull.zd.custom.theirs', 'Ticket, organization and user fields'), () => t('pull.zd.custom', 'Your own fields, made here as yours')],
  ],
};
/** What stays behind. */
const stays: Record<Vendor, () => string> = {
  salesforce: () => t('pull.sf.stays', 'Field history is not moved; nor are Chatter posts, old-style attachments, or anything else not listed here.'),
  hubspot: () => t('pull.hs.stays', 'Workflows, sequences, forms, marketing email, reports and dashboards, and anything else not listed here.'),
  zendesk: () => t('pull.zd.stays', 'Help center categories and sections, chats and calls, and anything else not listed here.'),
};

/**
 * Connecting another system: the move's track with Connect now, where its admin makes the key
 * and what to turn on, said on the page; exactly what comes across, what is listed to rebuild
 * and what stays behind, before a key is asked for; the boxes to paste it in; and one filled
 * button that checks it and begins the pull. The key is sealed and never shown again.
 */
@Component({
  selector: 'app-setup-pull',
  styleUrls: ['./crm/import.css', './crm/pull.css'],
  encapsulation: ViewEncapsulation.None,
  imports: [AgentLine, Glyph, Late, MoveTrack, RouterLink, SampleNote],
  template: `
    @let v = vendor();
    @let w = way();
    <header class="su-head mv-head"><a class="btn quiet icon" routerLink="/setup/import" [attr.aria-label]="t('move.back', 'Back to Import')"><crm-i m="back" [s]="18" /></a><h1>{{ v ? t('pull.title', 'From {name}', { name: vendorName(v) }) : t('setup.page.import', 'Import') }}</h1></header>
    <div class="mv">
      @if (api.cat()?.sample) {<crm-sample-note />}
      @if (!v || !w) {
        <div class="state" role="alert"><span class="lg"><crm-i m="failed" [s]="24" /></span><h2>{{ t('pull.unknown', 'The CRM doesn’t pull from there') }}</h2><a class="btn primary" routerLink="/setup/import">{{ t('move.back', 'Back to Import') }}</a></div>
      } @else if (sealing() === undefined) {
        <div class="card" role="status" [attr.aria-label]="t('common.loading', 'Loading')">@for (b of [0, 1, 2]; track b) {<span class="skel" [style.width.%]="40 + b * 15"></span>}</div>
      } @else if (!sealing()) {
        <app-move-track [steps]="steps()" />
        <div class="card state" role="alert"><crm-i m="internal" [s]="24" /><h2>{{ t('pull.no_keys', 'This CRM can’t keep secrets yet') }}</h2>
          <p>{{ t('pull.no_keys.who', 'A key you paste is locked with a secret the CRM is given when it starts, and it has none. On llocal, ask llocal to switch keys on for this CRM; run by itself, whoever starts it sets one. Then come back here.') }}</p>
          <a class="btn primary" routerLink="/setup/import"><crm-i m="attach" [s]="18" />{{ t('pull.no_keys.file', 'Move by file instead') }}</a></div>
      } @else {
        <app-move-track [steps]="steps()" />
        <section class="card pl-how" [class.waits]="!!api.cat()?.sample" [attr.inert]="api.cat()?.sample ? '' : null" [attr.aria-label]="w.make()">
          <h2><span class="pl-num">1</span>{{ w.make() }}</h2>
          <ol>@for (s of w.steps(); track s) {<li>{{ s }}</li>}</ol>
          <p class="meta">{{ w.note() }}</p>
          <div class="pl-agent"><crm-agent-line [for]="v" /></div>
        </section>
        <form class="card pl-form" [class.waits]="!!api.cat()?.sample" [attr.inert]="api.cat()?.sample ? '' : null" (submit)="$event.preventDefault(); connect()" autocomplete="off" [attr.aria-label]="t('pull.paste', 'Paste it here')">
          <h2><span class="pl-num">2</span>{{ t('pull.paste', 'Paste it here') }}</h2>
          @for (b of w.boxes; track b.key) {
            <label>
              <span>{{ b.label() }}</span>@if (b.tip) {<span class="meta pl-tip">{{ b.tip() }}</span>}
              <input [type]="b.secret ? 'password' : 'text'" [name]="b.key" [placeholder]="b.hint ?? ''" spellcheck="false" autocapitalize="off" autocomplete="off"
                [class.invalid]="said()?.field === b.key" [attr.aria-invalid]="said()?.field === b.key" [value]="typed()[b.key] ?? ''" (input)="type(b.key, $any($event.target).value)" />
              @if (said()?.field === b.key) {<crm-late>{{ said()!.text }}</crm-late>}
            </label>
            @if (b.key === 'address' && opens(); as href) {<a class="btn quiet small pl-open" [href]="href" target="_blank" rel="noopener">{{ w.opens!.label() }}<crm-i m="go" [s]="14" /></a>}
          }
          @if (said() && !said()!.field) {<p class="form-error" role="alert">{{ said()!.text }}</p>}
          <div class="mv-act">
            <button type="submit" class="btn" [class.primary]="!api.cat()?.sample" [disabled]="!ready() || busy()"><crm-i [m]="busy() ? 'wait' : 'then'" [s]="18" />{{ busy() ? t('pull.checking', 'Checking the key') : t('pull.connect', 'Connect and pull') }}</button>
            <span class="pl-sealed"><crm-i m="promise" [s]="16" />{{ t('pull.sealed', 'Sealed, never shown again') }}</span>
          </div>
          <p class="meta">{{ t('pull.then', 'It pulls a copy, a page at a time within {name}’s limits, and changes nothing there. Nothing moves in until you have looked over the mapping and tried it.', { name: vendorName(v) }) }}</p>
          @if (v === 'zendesk') {<button type="button" class="btn small pl-switch" (click)="older.set(!older())">{{ older() ? t('pull.zd.use_oauth', 'Use an OAuth client instead') : t('pull.zd.have_token', 'I have an API token') }}</button>}
        </form>
        <section class="card pl-what" aria-labelledby="pl-what">
          <h2 id="pl-what">{{ t('pull.sf.what', 'What comes across') }}</h2>
          <p class="mv-cols" aria-hidden="true"><span>{{ vendorName(v) }}</span><span></span><span>{{ t('move.here', 'This CRM') }}</span></p>
          <ul>@for (x of brings(); track $index) {<li><span class="pl-theirs">{{ x[0]() }}</span><crm-i m="then" [s]="14" [b]="true" /><span>{{ x[1]() }}</span></li>}</ul>
          <dl class="pl-not">
            <dt>{{ t('pull.rebuild', 'Listed to rebuild here, not moved') }}</dt><dd>{{ rebuilt() }}</dd>
            <dt>{{ t('pull.stays', 'Stays behind') }}</dt><dd>{{ stays() }}</dd>
          </dl>
        </section>
        @if (v === 'salesforce') {
          <div class="pl-or"><crm-i m="doc" [s]="18" /><span>@for (p of noApi(); track $index) {@if (p.slot) {<b>{{ t('pull.sf.no_api.q', 'No API?') }}</b>} @else {{{ p.text }}}}</span><a class="btn small" routerLink="/setup/import" fragment="drop">{{ t('pull.sf.no_api.go', 'Drop its Data Export') }}<crm-i m="go" [s]="14" /></a></div>
        }
      }
    </div>
  `,
})
export class SetupPull {
  protected readonly t = t;
  protected readonly vendorName = vendorName;
  readonly from = input.required<string>();
  protected readonly api = inject(Api);
  private readonly setup = inject(SetupApi);
  private readonly router = inject(Router);
  protected readonly vendor = computed(() => vendors.find(v => v.id === this.from())?.id);
  protected readonly older = signal(false);
  protected readonly way = computed(() => (this.vendor() ? (this.older() && this.vendor() === 'zendesk' ? legacy : ways[this.vendor()!]) : undefined));
  protected readonly brings = computed(() => brings[this.vendor()!]);
  protected readonly rebuilt = computed(() => rebuilt[this.vendor()!]());
  protected readonly stays = computed(() => stays[this.vendor()!]());
  protected readonly steps = computed(() => trackOf(undefined, undefined, undefined, { from: this.vendor(), blocked: this.sealing() === false ? t('pull.track.no_keys', 'No key kept yet') : undefined }));
  protected readonly noApi = computed(() => parts('pull.sf.no_api', '{q} In Salesforce Setup, open Data Export: it makes a zip of CSV files. Drop it on Import as it is, your own fields and all.', { q: slot('q') }));
  protected readonly sealing = signal<boolean | undefined>(undefined);
  protected readonly typed = signal<Credentials>({});
  protected readonly said = signal<{ field: string; text: string } | undefined>(undefined);
  protected readonly busy = signal(false);
  protected readonly ready = computed(() => !!this.way()?.boxes.every(b => (this.typed()[b.key] ?? '').trim()));
  /** The page in the other system where its key is made, from the address typed: opened beside this one. */
  protected readonly opens = computed(() => {
    const a = (this.typed().address ?? '').trim().toLowerCase().replace(/^https?:\/\//, '').split('/')[0];
    return a ? this.way()?.opens?.at(a) : undefined;
  });

  constructor() {
    effect(() => {
      this.from();
      if (this.api.browser) untracked(() => this.setup.canPull().then(r => this.sealing.set(r.can_keep_keys), () => this.sealing.set(false)));
    });
  }
  protected type(key: keyof Credentials, value: string) {
    this.typed.update(v => ({ ...v, [key]: value }));
    if (this.said()?.field === key) this.said.set(undefined);
  }
  protected async connect() {
    this.busy.set(true);
    this.said.set(undefined);
    const c: Credentials = {}, boxes = this.way()!.boxes;
    for (const b of boxes) c[b.key] = this.typed()[b.key];
    try {
      const run = await this.setup.startPull(this.vendor()!, c);
      this.typed.set({});
      this.router.navigate(['/setup/import', run.id]);
    } catch (e) {
      const line = refusal(e).lines[0];
      this.said.set({ field: boxes.some(b => b.key === line.field) ? line.field : '', text: line.text });
    } finally {
      this.busy.set(false);
    }
  }
}
