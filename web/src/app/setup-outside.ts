import { Component, ViewEncapsulation, computed, inject, input, output, signal } from '@angular/core';
import { ActivatedRoute, Router, RouterLink, RouterLinkActive } from '@angular/router';
import { Api, Field, Obj, refusal } from './api';
import { dayTime, since, when } from './crm/format';
import { Glyph, Info, Late, Meaning, Tile } from './crm/marks';
import { LinkMark } from './crm/marks-setup';
import { parts, slot, t } from './i18n';
import { Arrival, Delivery, Inbound, InboundSpec, MachineKey, Mapped, Role, SetupApi, Trial, Webhook } from './setup-api';
import { Toasts, quote } from './ui';

// API and webhooks: how a company wires the CRM to anything outside, both ways. Calls out are
// the addresses its flows call, each with a log of its calls; addresses in take data from
// outside into records; keys let a machine use the API. A secret is shown once, with Copy, and
// never again: also when the company's agent made it, on the page its answer opened.

/** The three pages' head and tabs, each a picture of which way data goes. */
@Component({
  selector: 'app-outside-nav',
  imports: [Glyph, Info, RouterLink, RouterLinkActive],
  template: `
    <header class="su-head"><h1>{{ t('outside.title', 'API and webhooks') }}</h1><crm-info [text]="t('outside.about', 'Wire the CRM to anything outside, both ways: flows call addresses of yours, addresses here take data in, and a key lets a machine use the API.')" /><span class="grow"></span>
      <a class="btn quiet" href="/skills/integrations.md" target="_blank" rel="noopener"><crm-i m="knowledge" [s]="18" />{{ t('outside.guide', 'Guide') }}</a><ng-content /></header>
    <nav class="views om-tabs ox-tabs" [attr.aria-label]="t('outside.title', 'API and webhooks')">
      <a routerLink="/setup/api" routerLinkActive="on" ariaCurrentWhenActive="page" [routerLinkActiveOptions]="{ paths: 'exact', queryParams: 'ignored', matrixParams: 'ignored', fragment: 'ignored' }"><crm-i m="out" [s]="16" />{{ t('outside.out', 'Calls out') }}</a>
      <a routerLink="/setup/api/in" routerLinkActive="on" ariaCurrentWhenActive="page"><crm-i m="export" [s]="16" />{{ t('outside.in', 'Addresses in') }}</a>
      <a routerLink="/setup/api/keys" routerLinkActive="on" ariaCurrentWhenActive="page"><crm-i m="access" [s]="16" />{{ t('outside.keys', 'Keys') }}</a>
    </nav>
  `,
})
export class OutsideNav {
  protected readonly t = t;
}

/** Which way data goes, drawn: the CRM, a line, and the outside, with what crosses. */
@Component({
  selector: 'app-outside-pic',
  imports: [Glyph],
  host: { class: 'ox-pic', 'aria-hidden': 'true' },
  template: `@if (way() === 'out') {<span class="ox-node crm"><crm-i m="crm" [s]="18" /></span><i class="ox-wire"></i><crm-i m="go" [s]="14" [b]="true" /><span class="ox-node"><crm-i m="web" [s]="18" /></span>}
    @else {<span class="ox-node"><crm-i [m]="way() === 'in' ? 'web' : 'access'" [s]="18" /></span><i class="ox-wire"></i><crm-i m="go" [s]="14" [b]="true" /><span class="ox-node crm"><crm-i m="crm" [s]="18" /></span>}`,
})
export class OutsidePic {
  readonly way = input.required<'out' | 'in' | 'key'>();
}

/** A secret shown this once, with Copy as the filled button; what to do with it after, under it. */
@Component({
  selector: 'app-shown-once',
  imports: [Glyph],
  template: `
    <section class="card wh-made ox-made" [attr.aria-label]="label()">
      @if (name()) {<p><crm-i m="done" [s]="18" [b]="true" /><span>@for (p of ready(); track $index) {@if (p.slot) {<b>{{ name() }}</b>} @else {{{ p.text }}}}</span></p>}
      <div class="field"><label for="ox-s">{{ label() }}</label>
        <div class="wh-sec"><textarea id="ox-s" class="mono" rows="1" readonly [value]="secret()" (focus)="$any($event.target).select()"></textarea><button type="button" class="btn primary" (click)="copy(secret())"><crm-i m="copy" [s]="18" />{{ t('outside.copy', 'Copy') }}</button></div></div>
      <ng-content />
      <div class="nf3-f"><button type="button" class="btn quiet" (click)="done.emit()">{{ t('outside.done', 'Done') }}</button></div>
    </section>
  `,
})
export class ShownOnce {
  private readonly toasts = inject(Toasts);
  protected readonly t = t;
  readonly name = input('');
  readonly label = input.required<string>();
  readonly secret = input.required<string>();
  readonly done = output();
  protected readonly ready = computed(() => parts('outside.ready', '{name} is ready.', { name: slot('name') }));
  protected async copy(text: string) {
    await navigator.clipboard.writeText(text);
    this.toasts.show(t('outside.copied', 'Copied'));
  }
}

/** What a page shows once: a secret made here, or one an agent made, which its answer's url opens with ?shown=. */
function showing() {
  const route = inject(ActivatedRoute), router = inject(Router), setup = inject(SetupApi), api = inject(Api);
  const made = signal<{ name: string; secret: string; api?: string } | undefined>(undefined), gone = signal('');
  const code = route.snapshot.queryParamMap.get('shown');
  if (code && api.browser) {
    router.navigate([], { queryParams: { shown: null }, queryParamsHandling: 'merge', replaceUrl: true });
    setup.shown(code).then(s => made.set({ name: '', secret: s.secret, api: s.api }), e => gone.set(refusal(e).lines[0].text));
  }
  return { made, gone };
}

/** Who makes or changes records, as a select names it: a role by its title. */
const roleName = (roles: Role[], name: string) => roles.find(r => r.name === name)?.title ?? name;

/**
 * Calls out: the addresses a flow's Call step may call, each a name and a web address outside,
 * which gets the record as JSON, signed. Each shows how its last call went; pressed, its log:
 * every call, where it stands (sent, tried again by itself, held, failed), its tries and the
 * last answer, with Resend. An address that failed for a day is paused, and Start again is the
 * filled button. Send changes makes the flows that send every change of some objects to it.
 */
@Component({
  selector: 'app-setup-out',
  styleUrl: './crm/outside.css',
  encapsulation: ViewEncapsulation.None,
  imports: [Glyph, Info, Late, LinkMark, OutsideNav, OutsidePic, RouterLink, ShownOnce, Tile],
  template: `
    <app-outside-nav>@if (!adding() && !made() && hooks()?.length) {<button type="button" class="btn" [class.primary]="!paused().length" (click)="start()"><crm-i m="add" [s]="18" />{{ t('out.new', 'New address') }}</button>}</app-outside-nav>
    @if (made(); as m) {
      <app-shown-once [name]="m.name" [label]="t('out.secret', 'Its secret, shown this once')" [secret]="m.secret" (done)="made.set(undefined)">
        <p class="meta ox-how">{{ t('out.signed', 'Each call is signed with it: X-CRM-Signature is sha256= and the HMAC-SHA256, keyed with this secret, of X-CRM-Timestamp, a dot and the body.') }}</p>
      </app-shown-once>
    } @else if (gone()) {
      <p class="card ox-gone" role="alert"><crm-late>{{ gone() }}</crm-late></p>
    } @else if (adding()) {
      <form class="card wh-form" (submit)="$event.preventDefault(); save(n.value, u.value)" [attr.aria-label]="t('out.new', 'New address')">
        <div class="field"><label for="wh-n">{{ t('out.name', 'Name') }}</label><input id="wh-n" #n [placeholder]="t('out.name_eg', 'Warehouse system')" autofocus [class.invalid]="said() === 'name'" [attr.aria-invalid]="said() === 'name'" (input)="said() === 'name' && clear()" />@if (said() === 'name') {<crm-late>{{ problem() }}</crm-late>}</div>
        <div class="field"><label for="wh-u">{{ t('out.address', 'Address') }}<crm-info [text]="t('out.address_about', 'A web address outside this CRM, like https://hooks.example.com/crm. A flow’s Call step sends it the record as JSON.')" /></label><input id="wh-u" #u type="url" class="mono" [placeholder]="'https://'" [class.invalid]="said() === 'url'" [attr.aria-invalid]="said() === 'url'" (input)="said() === 'url' && clear()" />@if (said() === 'url') {<crm-late>{{ problem() }}</crm-late>}</div>
        @if (problem() && said() !== 'name' && said() !== 'url') {<crm-late>{{ problem() }}</crm-late>}
        <div class="nf3-f"><button type="button" class="btn quiet" (click)="adding.set(false)">{{ t('out.cancel', 'Cancel') }}</button><button class="btn" [class.primary]="!problem()" [disabled]="busy()" [title]="problem()">{{ t('out.save', 'Save address') }}</button></div>
      </form>
    }
    @if (failed()) {
      <div class="state" role="alert"><span class="lg"><crm-i m="failed" [s]="24" /></span><h2>{{ t('out.failed', 'The addresses didn’t load') }}</h2><p>{{ failed() }}</p><button type="button" class="btn" (click)="load()"><crm-i m="refresh" [s]="18" />{{ t('outside.again', 'Try again') }}</button></div>
    } @else if (!hooks()) {
      <div class="sheet" role="status" [attr.aria-label]="t('outside.loading', 'Loading')">@for (r of [0, 1]; track r) {<div class="skel-r"><span class="skel sq"></span><span class="skel" style="width:22%"></span><span class="skel" style="width:34%"></span></div>}</div>
    } @else if (!shown().length && !adding() && !made()) {
      <div class="state"><app-outside-pic way="out" /><h2>{{ t('out.none', 'No addresses yet') }}</h2><p>{{ t('out.none_about', 'A flow can call an address of yours with the record, signed with a secret only you two know, and try again by itself until it answers.') }}</p><button type="button" class="btn primary" (click)="start()">{{ t('out.new', 'New address') }}</button></div>
    } @else if (shown().length && !made()) {
      <ul class="sheet wh-l ox-l">
        @for (h of shown(); track h.id) {
          <li [class.open]="open() === h.id">
            <div class="ox-row">
              <crm-link [state]="h.paused_at ? 'broken' : !h.called_at ? 'off' : h.call_error ? 'broken' : 'ok'" [title]="h.paused_at ? t('out.paused_title', 'Paused: it failed for a day') : !h.called_at ? t('out.not_called', 'Not called yet') : h.call_error ? t('out.last_failed_title', 'The last call failed: {error}', { error: h.call_error }) : t('out.last_worked', 'The last call worked')" />
              <div class="ox-main">
              <button type="button" class="wh-n ox-n" [attr.aria-expanded]="open() === h.id" (click)="toggle(h)"><b>{{ h.name }}</b><code [title]="h.url">{{ h.url.replace('https://', '') }}</code>
                <span class="wh-u">@if (h.paused_at) {<crm-late>{{ t('out.paused', 'Paused {when}: it failed for a day', { when: since(h.paused_at) }) }}</crm-late>}
                  @else if (h.call_error) {<crm-late>{{ t('out.last_failed', 'Last call failed {when}', { when: since(h.called_at!) }) }}</crm-late>}
                  @else {<span class="meta">{{ h.called_at ? t('out.last_called', 'Last called {when}', { when: since(h.called_at) }) : t('out.not_called', 'Not called yet') }}</span>}
                  @if (h.waiting) {<span class="ox-wait">{{ t('out.waiting', '{n, plural, one {# call waits} other {# calls wait}}', { n: h.waiting }) }}</span>}
                  <span class="meta">{{ h.used_by ? t('out.used_by', 'Used by {n, plural, one {# flow} other {# flows}}', { n: h.used_by }) : t('out.unused', 'No flow calls it') }}</span></span></button>
            <div class="ox-sends">
              @for (o of h.sends; track o) {<a class="chip" routerLink="/setup/flows" [title]="t('out.sends_title', 'Every change of its records is sent here, by a flow')"><crm-tile [object]="o" size="xs" />{{ plural(o) }}</a>}
              @if (choosing() === h.id) {
                <span class="ox-pick" role="group" [attr.aria-label]="t('out.send_changes', 'Send changes')">
                  @for (o of others(h); track o.name) {<button type="button" role="checkbox" class="chip" [class.on]="picked().includes(o.name)" [attr.aria-checked]="picked().includes(o.name)" (click)="pick(o.name)"><crm-tile [object]="o.name" size="xs" />{{ o.plural_label }}</button>}
                  <button type="button" class="btn sm quiet" (click)="choosing.set(0)">{{ t('out.cancel', 'Cancel') }}</button><button type="button" class="btn sm primary" [disabled]="!picked().length || busy()" (click)="send(h)">{{ t('out.send', 'Send their changes') }}</button>
                </span>
              } @else {
                <button type="button" class="btn sm quiet" (click)="choose(h)"><crm-i m="repeats" [s]="16" />{{ t('out.send_changes', 'Send changes') }}</button><crm-info [text]="t('out.send_changes_about', 'Every time a record of the objects you pick is made, changed, deleted or restored, a flow sends it here. It is a flow like any other: find it in Flows.')" />
              }
            </div>
              </div>
              <span class="ox-acts">
              @if (removing() === h.id) {
                <span class="wh-q"><span class="meta">{{ h.used_by ? t('out.remove_fails', 'The steps of {n, plural, one {# flow} other {# flows}} that call it will fail.', { n: h.used_by }) : t('out.unused', 'No flow calls it') }}</span><button type="button" class="btn sm quiet" (click)="removing.set(0)">{{ t('outside.keep', 'Keep') }}</button><button type="button" class="btn sm" (click)="remove(h)">{{ t('outside.remove', 'Remove') }}</button></span>
              } @else {
                @if (h.paused_at) {<button type="button" class="btn sm" [class.primary]="h.id === paused()[0]?.id && !choosing()" (click)="resume(h)"><crm-i m="refresh" [s]="16" />{{ t('out.start_again', 'Start again') }}</button>}
                <button type="button" class="btn quiet sm icon" [attr.aria-label]="t('out.remove', 'Remove {name}', { name: h.name })" [title]="t('out.remove', 'Remove {name}', { name: h.name })" (click)="removing.set(h.id)"><crm-i m="delete" [s]="16" /></button>
              }
              </span>
            </div>
            @if (open() === h.id) {
              <div class="ox-log" [attr.aria-label]="t('out.log', 'Calls to {name}', { name: h.name })">
                @if (calls() === undefined) {<p class="meta" role="status">{{ t('outside.loading', 'Loading') }}</p>}
                @else if (!calls()!.length) {<p class="meta">{{ t('out.no_calls', 'Nothing called it yet.') }}</p>}
                @else {
                  <ul>
                    @for (d of calls(); track d.id) {
                      <li [class]="'ox-' + d.state">
                        <crm-i [m]="mark[d.state]" [s]="16" [b]="true" />
                        <span class="ox-c"><span class="ox-what"><b>{{ d.about }}</b>@if (d.name) {<a [routerLink]="['/o', d.object, d.record_id]"><crm-tile [object]="d.object!" size="xs" />{{ d.name }}</a>}</span>
                          <span class="meta">{{ stands(d) }}</span>@if (d.error && d.state !== 'sent') {<span class="ox-err">{{ d.error }}</span>}</span>
                        <span class="ox-t meta" [title]="when(d.created_at)">{{ since(d.created_at) }}</span>
                        <span class="ox-act">@if (d.state !== 'held' && d.state !== 'waiting') {<button type="button" class="btn sm quiet" (click)="resend(h, d)"><crm-i m="refresh" [s]="14" />{{ t('out.resend', 'Resend') }}</button>}</span>
                      </li>
                    }
                  </ul>
                  @if (more()) {<button type="button" class="btn sm quiet" (click)="older(h)">{{ t('outside.older', 'Older') }}</button>}
                }
              </div>
            }
          </li>
        }
      </ul>
    }
  `,
})
export class SetupOut {
  private readonly api = inject(Api);
  private readonly setup = inject(SetupApi);
  private readonly toasts = inject(Toasts);
  protected readonly t = t;
  protected readonly since = since;
  protected readonly when = when;
  protected readonly mark: Record<Delivery['state'], Meaning> = { sent: 'done', waiting: 'wait', held: 'held', failed: 'late' };
  protected readonly hooks = signal<Webhook[] | undefined>(undefined);
  protected readonly shown = computed(() => (this.hooks() ?? []).filter(h => h.is_active));
  protected readonly paused = computed(() => this.shown().filter(h => h.paused_at));
  protected readonly adding = signal(false);
  protected readonly removing = signal(0);
  protected readonly failed = signal('');
  protected readonly problem = signal('');
  protected readonly said = signal('');
  protected readonly busy = signal(false);
  protected readonly open = signal(0);
  protected readonly calls = signal<Delivery[] | undefined>(undefined);
  protected readonly more = signal(false);
  protected readonly choosing = signal(0);
  protected readonly picked = signal<string[]>([]);
  private readonly once = showing();
  protected readonly made = this.once.made;
  protected readonly gone = this.once.gone;

  constructor() {
    if (this.api.browser) this.load();
    const hook = inject(ActivatedRoute).snapshot.queryParamMap.get('hook');
    if (hook) this.open.set(+hook);
    if (hook && this.api.browser) this.setup.deliveries(+hook).then(d => this.took(d, false), () => this.calls.set([]));
  }
  protected async load() {
    this.failed.set('');
    try {
      this.hooks.set(await this.setup.webhooks());
    } catch (e) {
      this.failed.set(refusal(e).lines[0].text);
    }
  }
  protected plural(object: string) { return this.api.object(object)?.plural_label ?? object; }
  /** The objects that can be sent and are not yet. */
  protected others(h: Webhook) { return (this.api.cat()?.objects ?? []).filter(o => o.kind === 'record' && !h.sends.includes(o.name)); }
  protected start() { this.clear(); this.made.set(undefined); this.adding.set(true); }
  protected clear() { this.problem.set(''); this.said.set(''); }
  protected async save(name: string, url: string) {
    this.busy.set(true);
    this.problem.set('');
    try {
      const { secret } = await this.setup.saveWebhook(name, url);
      this.adding.set(false);
      this.made.set({ name: name.trim(), secret });
      await this.load();
    } catch (e) {
      const r = refusal(e);
      this.said.set(r.lines[0].field);
      this.problem.set(r.lines[0].text);
    } finally {
      this.busy.set(false);
    }
  }
  protected async remove(h: Webhook) {
    try {
      await this.setup.removeWebhook(h.id);
      this.removing.set(0);
      this.toasts.show(t('out.removed', 'Removed {name}', { name: quote(h.name) }));
      await this.load();
    } catch (e) {
      this.toasts.show(refusal(e).lines[0].text);
    }
  }
  protected async resume(h: Webhook) {
    try {
      await this.setup.startWebhook(h.id);
      this.toasts.show(t('out.started', '{name} is called again', { name: quote(h.name) }));
      await this.load();
      if (this.open() === h.id) this.took(await this.setup.deliveries(h.id), false);
    } catch (e) {
      this.toasts.show(refusal(e).lines[0].text);
    }
  }
  protected async toggle(h: Webhook) {
    if (this.open() === h.id) return this.open.set(0);
    this.open.set(h.id);
    this.calls.set(undefined);
    try {
      this.took(await this.setup.deliveries(h.id), false);
    } catch (e) {
      this.calls.set([]);
      this.toasts.show(refusal(e).lines[0].text);
    }
  }
  private took(d: Delivery[], older: boolean) {
    this.calls.set(older ? [...(this.calls() ?? []), ...d] : d);
    this.more.set(d.length >= 20);
  }
  protected async older(h: Webhook) { this.took(await this.setup.deliveries(h.id, this.calls()!.at(-1)!.id), true); }
  protected async resend(h: Webhook, d: Delivery) {
    try {
      await this.setup.resend(d.id);
      this.toasts.show(t('out.resent', 'Sent again'));
      this.took(await this.setup.deliveries(h.id), false);
    } catch (e) {
      this.toasts.show(refusal(e).lines[0].text);
    }
  }
  /** Where a call stands, in a few words: its answer and tries, or when it is tried next. */
  protected stands(d: Delivery) {
    return t('out.call', '{state, select, sent {Answered {status}} waiting {Next try {next}} held {Held while paused} other {{status, select, none {No answer} other {Answered {status}}}}}{tries, plural, =0 {} one { · # try} other { · # tries}}',
      { state: d.state, status: d.status ?? 'none', next: d.next_at ? dayTime(d.next_at, true) : '', tries: d.tries });
  }
  protected choose(h: Webhook) { this.picked.set([]); this.choosing.set(h.id); }
  protected pick(object: string) { this.picked.update(p => (p.includes(object) ? p.filter(x => x !== object) : [...p, object])); }
  protected async send(h: Webhook) {
    this.busy.set(true);
    try {
      await this.setup.sendChanges(h.id, this.picked());
      this.choosing.set(0);
      this.toasts.show(t('out.sending', 'Their changes go to {name} from now on', { name: quote(h.name) }));
      await this.load();
    } catch (e) {
      this.toasts.show(refusal(e).lines[0].text);
    } finally {
      this.busy.set(false);
    }
  }
}

/** One leaf of a sample, as a path and the value at it: data.email, items.0.sku. */
function leaves(value: unknown, at = '', out: [string, string][] = []): [string, string][] {
  if (value && typeof value === 'object') {
    const entries = Array.isArray(value) ? value.slice(0, 1).map((v, i) => [String(i), v] as const) : Object.entries(value);
    for (const [k, v] of entries) leaves(v, at ? `${at}.${k}` : k, out);
  } else if (at) out.push([at, value === null ? '' : String(value)]);
  return out;
}
const flat = (s: string) => s.toLowerCase().replace(/[^a-z0-9]/g, '');

/**
 * Addresses in: each an address outside systems post JSON to, for one object, which makes or
 * changes its records as the mapping says, through the CRM's access, rules, duplicate rules
 * and flows. A new one is made by pasting what the sender posts and picking, for each field, where
 * in it the value is; Try shows what the sample would write before anything is saved. Its
 * address is shown once. Pressed, an address shows its log: each record made or changed, or
 * refused and why.
 */
@Component({
  selector: 'app-setup-in',
  styleUrl: './crm/outside.css',
  encapsulation: ViewEncapsulation.None,
  imports: [Glyph, Info, Late, OutsideNav, OutsidePic, RouterLink, ShownOnce, Tile],
  template: `
    <app-outside-nav>@if (!editing() && !made() && list()?.length) {<button type="button" class="btn primary" (click)="edit()"><crm-i m="add" [s]="18" />{{ t('in.new', 'New address') }}</button>}</app-outside-nav>
    @if (made(); as m) {
      <app-shown-once [name]="m.name" [label]="t('in.address', 'Its address, shown this once')" [secret]="m.secret" (done)="made.set(undefined)">
        <p class="meta ox-how">{{ t('in.post_here', 'Paste it into the sender as where to POST, as JSON: one record, or a list of up to 100.') }}</p>
      </app-shown-once>
    } @else if (gone()) {
      <p class="card ox-gone" role="alert"><crm-late>{{ gone() }}</crm-late></p>
    } @else if (editing(); as s) {
      <form class="card ox-form" (submit)="$event.preventDefault(); save()" [attr.aria-label]="editingId() ? t('in.change', 'Change {name}', { name: s.name }) : t('in.new', 'New address')">
        <div class="ox-two">
          <div class="field"><label for="in-n">{{ t('in.name', 'Name') }}</label><input id="in-n" [value]="s.name" [placeholder]="t('in.name_eg', 'Website orders')" [class.invalid]="!!bad('name')" (input)="patch({ name: $any($event.target).value })" />@if (bad('name'); as b) {<crm-late>{{ b }}</crm-late>}</div>
          <div class="field"><label for="in-o">{{ t('in.object', 'Writes') }}</label><select id="in-o" (change)="patch({ object: $any($event.target).value, key_field: '', mapping: [] }); suggest()">@for (o of objects(); track o.name) {<option [value]="o.name" [selected]="s.object === o.name">{{ o.plural_label }}</option>}</select></div>
        </div>
        <div class="field"><span class="field-label" id="in-m">{{ t('in.how', 'What it does') }}</span>
          <div class="seg" role="radiogroup" aria-labelledby="in-m">@for (m of modes(); track m[0]) {<button type="button" role="radio" [attr.aria-checked]="s.mode === m[0]" [class.on]="s.mode === m[0]" (click)="patch({ mode: m[0] })">{{ m[1] }}</button>}</div></div>
        <div class="ox-two">
          @if (s.mode !== 'create') {
            <div class="field"><label for="in-k">{{ t('in.key', 'Finds the record by') }}<crm-info [text]="t('in.key_about', 'What arrives says which record to change by this: an email, a field no two records share, the CRM’s own id, or the id the sending system gives it, which the address remembers.')" /></label>
              <select id="in-k" [class.invalid]="!!bad('key_field')" (change)="keyed($any($event.target).value)"><option value="">{{ t('in.choose', 'Choose') }}</option>@for (k of keys(); track k[0]) {<option [value]="k[0]" [selected]="s.key_field === k[0]">{{ k[1] }}</option>}</select>@if (bad('key_field'); as b) {<crm-late>{{ b }}</crm-late>}</div>
          }
          <div class="field"><label for="in-r">{{ t('in.role', 'Writes as') }}<crm-info [text]="t('in.role_about', 'The role whose access it has. What it makes is yours unless it says another owner, and its history says it came in by this address.')" /></label>
            <select id="in-r" (change)="patch({ role: $any($event.target).value })">@for (r of roles(); track r.name) {<option [value]="r.name" [selected]="s.role === r.name">{{ r.title }}</option>}</select></div>
        </div>
        <div class="field"><label for="in-s">{{ t('in.sample', 'What it sends') }}<crm-info [text]="t('in.sample_about', 'Paste one post as the sender sends it. Then pick where each field is in it, and Try to see what it would write.')" /></label>
          <textarea id="in-s" class="mono ox-sample" rows="4" [value]="sample()" [placeholder]="example" (input)="sampled($any($event.target).value)"></textarea>@if (unread()) {<crm-late>{{ unread() }}</crm-late>}</div>
        <div class="ox-map" role="group" [attr.aria-label]="t('in.mapping', 'Fields')">
          @for (m of s.mapping; track $index; let i = $index) {
            <div class="ox-m">
              <select [attr.aria-label]="t('in.field', 'Field')" [class.invalid]="!!bad('mapping.' + i + '.field')" (change)="setRow(i, { field: $any($event.target).value })"><option value="">{{ t('in.choose_field', 'Field') }}</option>@if (m.field === 'id' || m.field === 'outside_id') {<option [value]="m.field" selected>{{ m.field === 'id' ? t('in.key_id', 'The CRM’s id') : t('in.key_outside', 'Its id in the sending system') }}</option>}
                  @for (f of writable(); track f.name) {<option [value]="f.name" [selected]="m.field === f.name">{{ f.label }}</option>}</select>
              <crm-i m="back" [s]="16" />
              @if (m.from !== undefined) {
                <select [attr.aria-label]="t('in.from', 'From')" [class.invalid]="!!bad('mapping.' + i + '.from')" (change)="$any($event.target).value === '=' ? setRow(i, { from: undefined, value: '' }) : setRow(i, { from: $any($event.target).value })"><option value="">{{ t('in.choose_from', 'Where in it') }}</option>
                  @for (p of paths(); track p[0]) {<option [value]="p[0]" [selected]="m.from === p[0]">{{ p[0] }}{{ p[1] ? ' · ' + p[1].slice(0, 24) : '' }}</option>}
                  @if (m.from && !hasPath(m.from)) {<option [value]="m.from" selected>{{ m.from }}</option>}<option value="=">{{ t('in.always', 'Always the value…') }}</option></select>
              } @else {
                <input [attr.aria-label]="t('in.value', 'Value')" [value]="m.value ?? ''" [placeholder]="t('in.value', 'Value')" (input)="setRow(i, { value: $any($event.target).value })" />
              }
              <button type="button" class="btn quiet sm icon" [attr.aria-label]="t('in.drop', 'Drop this field')" [title]="t('in.drop', 'Drop this field')" (click)="dropRow(i)"><crm-i m="close" [s]="14" /></button>
            </div>
          }
          <button type="button" class="btn sm quiet" (click)="addRow()"><crm-i m="add" [s]="16" />{{ t('in.add_field', 'Field') }}</button>
          @if (bad('mapping'); as b) {<crm-late>{{ b }}</crm-late>}
        </div>
        <details class="ox-sig" [open]="!!s.signature_header">
          <summary>{{ t('in.signature', 'Check the sender’s signature') }}</summary>
          <p class="meta">{{ t('in.signature_about', 'When the sender signs what it posts with a secret you both hold: a header holding HMAC-SHA256 of the body, in hex or base64, with or without sha256= before it.') }}</p>
          <div class="ox-two">
            <div class="field"><label for="in-h">{{ t('in.header', 'Header') }}</label><input id="in-h" class="mono" [value]="s.signature_header" [placeholder]="'X-Signature'" [class.invalid]="!!bad('signature_header')" (input)="patch({ signature_header: $any($event.target).value })" />@if (bad('signature_header'); as b) {<crm-late>{{ b }}</crm-late>}</div>
            <div class="field"><label for="in-k2">{{ t('in.secret', 'Secret') }}</label><input id="in-k2" type="password" autocomplete="off" [value]="s.secret ?? ''" [placeholder]="editingId() && s.signature_header ? t('in.kept', 'Kept, sealed') : ''" [class.invalid]="!!bad('secret')" (input)="patch({ secret: $any($event.target).value })" />@if (bad('secret'); as b) {<crm-late>{{ b }}</crm-late>}</div>
          </div>
        </details>
        @if (trial(); as tr) {
          <section [class]="'ox-trial ox-' + tr.outcome" [attr.aria-label]="t('in.would', 'What the sample would write')" aria-live="polite">
            <p class="ox-out"><crm-i [m]="tr.outcome === 'refused' ? 'late' : tr.outcome === 'made' ? 'add' : 'edit'" [s]="16" [b]="true" />
              {{ t('in.outcome', '{outcome, select, made {It would make a {label, lower}} changed {It would change {name}} other {It would be refused}}', { outcome: tr.outcome, label: label(s.object), name: tr.name ?? '' }) }}</p>
            @if (tr.values.length) {<dl>@for (v of tr.values; track v.field) {<div><dt>{{ api.field(editing()!.object, v.field)?.label ?? v.label }}</dt><dd>{{ v.shown }}</dd></div>}</dl>}
            @for (l of tr.said ?? []; track $index) {<crm-late>{{ l.Text }}</crm-late>}
          </section>
        }
        @if (problem()) {<crm-late>{{ problem() }}</crm-late>}
        <div class="nf3-f"><button type="button" class="btn quiet" (click)="editing.set(undefined)">{{ t('out.cancel', 'Cancel') }}</button>
          <button type="button" class="btn" [disabled]="busy() || !sample()" [title]="sample() ? '' : t('in.paste_first', 'Paste what it sends first')" (click)="try()"><crm-i m="by-hand" [s]="16" />{{ t('in.try', 'Try') }}</button>
          <button class="btn" [class.primary]="!!trial() && trial()!.outcome !== 'refused'" [disabled]="busy()">{{ t('in.save', 'Save address') }}</button></div>
      </form>
    }
    @if (failed()) {
      <div class="state" role="alert"><span class="lg"><crm-i m="failed" [s]="24" /></span><h2>{{ t('in.failed', 'The addresses didn’t load') }}</h2><p>{{ failed() }}</p><button type="button" class="btn" (click)="load()"><crm-i m="refresh" [s]="18" />{{ t('outside.again', 'Try again') }}</button></div>
    } @else if (!list()) {
      <div class="sheet" role="status" [attr.aria-label]="t('outside.loading', 'Loading')">@for (r of [0, 1]; track r) {<div class="skel-r"><span class="skel sq"></span><span class="skel" style="width:22%"></span><span class="skel" style="width:34%"></span></div>}</div>
    } @else if (!list()!.length && !editing() && !made()) {
      <div class="state"><app-outside-pic way="in" /><h2>{{ t('in.none', 'No addresses in yet') }}</h2><p>{{ t('in.none_about', 'Give Zapier, Make, n8n, a form elsewhere or your own code an address, and what it posts becomes records here.') }}</p><button type="button" class="btn primary" (click)="edit()">{{ t('in.new', 'New address') }}</button></div>
    } @else if (list()!.length && !made() && !editing()) {
      <ul class="sheet wh-l ox-l">
        @for (a of list(); track a.id) {
          <li [class.open]="open() === a.id">
            <div class="ox-row">
              <crm-tile [object]="a.object" />
              <button type="button" class="wh-n ox-n" [attr.aria-expanded]="open() === a.id" (click)="toggle(a)"><b>{{ a.name }}</b>
                <span class="meta">{{ t('in.does', '{mode, select, create {Makes {plural, lower}} update {Changes {plural, lower} by {key}} other {Makes or changes {plural, lower} by {key}}} as {role}', { mode: a.mode, plural: plural(a.object), key: keyName(a), role: roleName(a.role) }) }}@if (a.signature_header) { · <crm-i m="internal" [s]="12" [b]="true" />{{ t('in.signed', 'signed') }}}</span>
                <span class="wh-u">
                  <span class="meta">{{ a.arrived_at ? t('in.last', 'Last post {when}', { when: since(a.arrived_at) }) : t('in.never', 'Nothing arrived yet') }}</span>
                  @if (a.last_day?.['made']) {<span class="ox-n-made">{{ t('in.made_n', '{n} made today', { n: a.last_day!['made'] }) }}</span>}
                  @if (a.last_day?.['changed']) {<span class="ox-n-changed">{{ t('in.changed_n', '{n} changed today', { n: a.last_day!['changed'] }) }}</span>}
                  @if (a.last_day?.['refused']) {<crm-late>{{ t('in.refused_n', '{n} refused today', { n: a.last_day!['refused'] }) }}</crm-late>}
                </span></button>
              <span class="ox-acts">
              @if (asking()?.id === a.id) {
                <span class="wh-q"><span class="meta">{{ asking()!.what === 'remove' ? t('in.remove_says', 'What posts to it is refused from then on.') : t('in.new_says', 'The address it has now stops at once.') }}</span>
                  <button type="button" class="btn sm quiet" (click)="asking.set(undefined)">{{ t('outside.keep', 'Keep') }}</button><button type="button" class="btn sm" (click)="asking()!.what === 'remove' ? remove(a) : rotate(a)">{{ asking()!.what === 'remove' ? t('outside.remove', 'Remove') : t('in.replace', 'Replace it') }}</button></span>
              } @else {
                <button type="button" class="btn quiet sm" (click)="asking.set({ id: a.id, what: 'rotate' })" [title]="t('in.rotate_title', 'If the address may have leaked: a new one, and the old stops')"><crm-i m="refresh" [s]="16" />{{ t('in.rotate', 'Replace address') }}</button>
                <button type="button" class="btn quiet sm icon" [attr.aria-label]="t('in.edit', 'Change {name}', { name: a.name })" [title]="t('in.edit', 'Change {name}', { name: a.name })" (click)="edit(a)"><crm-i m="edit" [s]="16" /></button>
                <button type="button" class="btn quiet sm icon" [attr.aria-label]="t('out.remove', 'Remove {name}', { name: a.name })" [title]="t('out.remove', 'Remove {name}', { name: a.name })" (click)="asking.set({ id: a.id, what: 'remove' })"><crm-i m="delete" [s]="16" /></button>
              }
              </span>
            </div>
            @if (open() === a.id) {
              <div class="ox-log" [attr.aria-label]="t('in.log', 'What arrived at {name}', { name: a.name })">
                @if (log() === undefined) {<p class="meta" role="status">{{ t('outside.loading', 'Loading') }}</p>}
                @else if (!log()!.length) {<p class="meta">{{ t('in.nothing', 'Nothing arrived yet. Post to its address, and each record shows here.') }}</p>}
                @else {
                  <ul>
                    @for (l of log(); track l.id) {
                      <li [class]="'ox-' + l.outcome">
                        <crm-i [m]="l.outcome === 'refused' ? 'late' : l.outcome === 'made' ? 'add' : 'edit'" [s]="16" [b]="true" />
                        <span class="ox-c"><span class="ox-what">{{ t('in.line', '{outcome, select, made {Made} changed {Changed} other {Refused}}', { outcome: l.outcome }) }}@if (l.name) {<a [routerLink]="['/o', l.object, l.record_id]"><crm-tile [object]="l.object!" size="xs" />{{ l.name }}</a>}</span>
                          @if (l.said) {<span class="ox-err">{{ l.said }}</span>}
                          <details class="ox-body"><summary>{{ t('in.arrived', 'What arrived') }}</summary><pre>{{ l.body }}</pre></details></span>
                        <span class="ox-t meta" [title]="when(l.arrived_at)">{{ since(l.arrived_at) }}</span>
                      </li>
                    }
                  </ul>
                  @if (more()) {<button type="button" class="btn sm quiet" (click)="older(a)">{{ t('outside.older', 'Older') }}</button>}
                }
              </div>
            }
          </li>
        }
      </ul>
    }
  `,
})
export class SetupIn {
  protected readonly api = inject(Api);
  private readonly setup = inject(SetupApi);
  private readonly toasts = inject(Toasts);
  protected readonly t = t;
  protected readonly since = since;
  protected readonly when = when;
  protected readonly list = signal<Inbound[] | undefined>(undefined);
  protected readonly roles = signal<Role[]>([]);
  protected readonly failed = signal('');
  protected readonly editing = signal<InboundSpec | undefined>(undefined);
  protected readonly editingId = signal(0);
  protected readonly sample = signal('');
  protected readonly unread = signal('');
  protected readonly trial = signal<Trial | undefined>(undefined);
  protected readonly problems = signal<{ field: string; text: string }[]>([]);
  protected readonly problem = signal('');
  protected readonly busy = signal(false);
  protected readonly open = signal(0);
  protected readonly log = signal<Arrival[] | undefined>(undefined);
  protected readonly more = signal(false);
  protected readonly asking = signal<{ id: number; what: 'remove' | 'rotate' } | undefined>(undefined);
  private readonly once = showing();
  protected readonly made = this.once.made;
  protected readonly gone = this.once.gone;
  protected readonly example = '{ "email": "dana@example.com", "name": "Dana Reyes" }';
  protected readonly modes = () => [['create', t('in.mode_create', 'Make')], ['update', t('in.mode_update', 'Change')], ['upsert', t('in.mode_upsert', 'Make or change')]] as ['create' | 'update' | 'upsert', string][];
  protected readonly objects = computed(() => (this.api.cat()?.objects ?? []).filter(o => o.kind === 'record'));
  private readonly object = computed(() => this.api.object(this.editing()?.object ?? ''));
  protected readonly writable = computed(() => (this.object()?.fields ?? []).filter(f => !f.is_read_only && !['formula', 'rollup', 'auto_number'].includes(f.type)));
  protected readonly keys = computed<[string, string][]>(() => [
    ...(this.object()?.fields ?? []).filter(f => f.type === 'email' || f.is_unique).map(f => [f.name, f.label] as [string, string]),
    ['id', t('in.key_id', 'The CRM’s id')], ['outside_id', t('in.key_outside', 'Its id in the sending system')],
  ]);
  protected readonly paths = computed(() => {
    try {
      const v = JSON.parse(this.sample());
      return leaves(Array.isArray(v) ? v[0] : v);
    } catch {
      return [];
    }
  });

  constructor() {
    if (!this.api.browser) return;
    this.load();
    this.setup.access().then(a => this.roles.set(a.roles), () => {});
    const id = inject(ActivatedRoute).snapshot.queryParamMap.get('id');
    if (id) this.open.set(+id);
    if (id) this.setup.inboundLog(+id).then(l => this.took(l, false), () => this.log.set([]));
  }
  protected async load() {
    this.failed.set('');
    try {
      this.list.set(await this.setup.inbound());
    } catch (e) {
      this.failed.set(refusal(e).lines[0].text);
    }
  }
  protected plural(object: string) { return this.api.object(object)?.plural_label ?? object; }
  protected label(object: string) { return this.api.object(object)?.label ?? object; }
  protected roleName(name: string) { return roleName(this.roles(), name); }
  protected keyName(a: Inbound) {
    return a.key_field === 'id' ? t('in.key_id', 'The CRM’s id') : a.key_field === 'outside_id' ? t('in.key_outside', 'Its id in the sending system') : this.api.field(a.object, a.key_field ?? '')?.label ?? a.key_field ?? '';
  }
  protected hasPath(p: string) { return this.paths().some(x => x[0] === p); }
  protected bad(field: string) { return this.problems().find(p => p.field === field)?.text; }

  protected edit(a?: Inbound) {
    this.made.set(undefined);
    this.problems.set([]);
    this.problem.set('');
    this.trial.set(undefined);
    this.editingId.set(a?.id ?? 0);
    const first = this.objects().find(o => o.name === 'lead') ?? this.objects()[0];
    this.editing.set(a ? { name: a.name, object: a.object, mode: a.mode, key_field: a.key_field ?? '', mapping: a.mapping.map(m => ({ ...m })), role: a.role, signature_header: a.signature_header ?? '' }
      : { name: '', object: first?.name ?? 'lead', mode: 'upsert', key_field: 'email', mapping: [], role: 'sales', signature_header: '' });
    this.sample.set('');
  }
  protected patch(p: Partial<InboundSpec>) { this.editing.update(s => s && { ...s, ...p }); this.trial.set(undefined); }
  protected setRow(i: number, p: Partial<Mapped>) {
    this.editing.update(s => s && { ...s, mapping: s.mapping.map((m, j) => (j === i ? { field: m.field, ...('from' in p || 'value' in p ? {} : { from: m.from, value: m.value }), ...p } : m)) });
    this.trial.set(undefined);
  }
  protected addRow() { this.editing.update(s => s && { ...s, mapping: [...s.mapping, { field: '', from: '' }] }); }
  protected dropRow(i: number) { this.editing.update(s => s && { ...s, mapping: s.mapping.filter((_, j) => j !== i) }); this.trial.set(undefined); }
  protected keyed(key: string) {
    this.patch({ key_field: key });
    if ((key === 'id' || key === 'outside_id') && !this.editing()!.mapping.some(m => m.field === key))
      this.editing.update(s => s && { ...s, mapping: [{ field: key, from: '' }, ...s.mapping] });
  }
  protected sampled(text: string) {
    this.sample.set(text);
    this.trial.set(undefined);
    try {
      JSON.parse(text);
      this.unread.set('');
      this.suggest();
    } catch {
      this.unread.set(text.trim() ? t('in.not_json', 'That isn’t JSON yet: paste one post as the sender sends it.') : '');
    }
  }
  /** Each field whose name a leaf of the sample has, mapped to it, while nothing is mapped yet. */
  protected suggest() {
    const s = this.editing();
    if (!s || s.mapping.some(m => m.field)) return;
    const mapping: Mapped[] = [];
    for (const [path] of this.paths()) {
      const leaf = flat(path.split('.').at(-1)!);
      const f = this.writable().find(x => !mapping.some(m => m.field === x.name) && (flat(x.name) === leaf || flat(x.label) === leaf || flat(x.name.replace(/_id$/, '')) === leaf));
      if (f) mapping.push({ field: f.name, from: path });
    }
    if (mapping.length) this.patch({ mapping });
  }
  private spec(): InboundSpec {
    const s = this.editing()!;
    return { ...s, mapping: s.mapping.filter(m => m.field) };
  }
  protected async try() {
    this.busy.set(true);
    this.problems.set([]);
    try {
      this.trial.set(await this.setup.tryInbound(this.spec(), JSON.parse(this.sample())));
    } catch (e) {
      this.refused(e);
    } finally {
      this.busy.set(false);
    }
  }
  protected async save() {
    this.busy.set(true);
    this.problems.set([]);
    this.problem.set('');
    try {
      const id = this.editingId(), s = this.spec();
      const saved = await this.setup.saveInbound(s, id || undefined);
      this.editing.set(undefined);
      if ('address' in saved) this.made.set({ name: s.name, secret: saved.address as string });
      else this.toasts.show(t('in.saved', 'Saved {name}', { name: quote(s.name) }));
      await this.load();
    } catch (e) {
      this.refused(e);
    } finally {
      this.busy.set(false);
    }
  }
  private refused(e: unknown) {
    const lines = refusal(e).lines;
    this.problems.set(lines.map(l => ({ field: l.field, text: l.text })));
    const shown = ['name', 'key_field', 'signature_header', 'secret', 'mapping'];
    this.problem.set(lines.filter(l => !shown.includes(l.field) && !l.field.startsWith('mapping.')).map(l => l.text).join(' '));
  }
  protected async toggle(a: Inbound) {
    if (this.open() === a.id) return this.open.set(0);
    this.open.set(a.id);
    this.log.set(undefined);
    try {
      this.took(await this.setup.inboundLog(a.id), false);
    } catch (e) {
      this.log.set([]);
      this.toasts.show(refusal(e).lines[0].text);
    }
  }
  private took(l: Arrival[], older: boolean) {
    this.log.set(older ? [...(this.log() ?? []), ...l] : l);
    this.more.set(l.length >= 20);
  }
  protected async older(a: Inbound) { this.took(await this.setup.inboundLog(a.id, this.log()!.at(-1)!.id), true); }
  protected async remove(a: Inbound) {
    try {
      await this.setup.removeInbound(a.id);
      this.asking.set(undefined);
      this.toasts.show(t('out.removed', 'Removed {name}', { name: quote(a.name) }));
      await this.load();
    } catch (e) {
      this.toasts.show(refusal(e).lines[0].text);
    }
  }
  protected async rotate(a: Inbound) {
    try {
      const { address } = await this.setup.newAddress(a.id);
      this.asking.set(undefined);
      this.made.set({ name: a.name, secret: address });
    } catch (e) {
      this.toasts.show(refusal(e).lines[0].text);
    }
  }
}

/**
 * Keys: each a named machine's key with one of the CRM's roles, which it calls the API at
 * /api/v1 with. Made, the key is shown once with Copy, with the address to call and the header
 * to send it in; listed after, only its last four characters, who made it and when it was last
 * used. Revoking asks first, and stops the machine at once.
 */
@Component({
  selector: 'app-setup-keys',
  styleUrl: './crm/outside.css',
  encapsulation: ViewEncapsulation.None,
  imports: [Glyph, Info, Late, OutsideNav, OutsidePic, ShownOnce],
  template: `
    <app-outside-nav>@if (!adding() && !made() && keys()?.length) {<button type="button" class="btn primary" (click)="start()"><crm-i m="add" [s]="18" />{{ t('apikeys.new', 'New key') }}</button>}</app-outside-nav>
    @if (made(); as m) {
      <app-shown-once [name]="m.name" [label]="t('apikeys.key', 'Its key, shown this once')" [secret]="m.secret" (done)="made.set(undefined)">
        <dl class="ox-use">
          <div><dt>{{ t('apikeys.call', 'Call') }}</dt><dd><code>{{ m.api }}</code><button type="button" class="btn sm quiet icon" [attr.aria-label]="t('apikeys.copy_address', 'Copy the address')" [title]="t('apikeys.copy_address', 'Copy the address')" (click)="copy(m.api!)"><crm-i m="copy" [s]="14" /></button></dd></div>
          <div><dt>{{ t('apikeys.send', 'Send') }}</dt><dd><code>{{ t('apikeys.header', 'Authorization: Bearer crm_…') }}</code></dd></div>
          <div><dt>{{ t('apikeys.routes', 'Routes') }}</dt><dd><a href="/api/openapi" target="_blank" rel="noopener">{{ t('apikeys.openapi', 'OpenAPI') }}<crm-i m="out" [s]="12" [b]="true" /></a></dd></div>
        </dl>
      </app-shown-once>
    } @else if (gone()) {
      <p class="card ox-gone" role="alert"><crm-late>{{ gone() }}</crm-late></p>
    } @else if (adding()) {
      <form class="card wh-form" (submit)="$event.preventDefault(); save(n.value, r.value)" [attr.aria-label]="t('apikeys.new', 'New key')">
        <div class="field"><label for="k-n">{{ t('apikeys.name', 'The machine that uses it') }}</label><input id="k-n" #n [placeholder]="t('apikeys.name_eg', 'Zapier')" autofocus [class.invalid]="said() === 'name'" (input)="said() === 'name' && problem.set('')" />@if (said() === 'name') {<crm-late>{{ problem() }}</crm-late>}</div>
        <div class="field"><label for="k-r">{{ t('apikeys.role', 'Its access') }}<crm-info [text]="t('apikeys.role_about', 'One of the CRM’s roles: the machine may do what it may, no more. Its records are yours unless it names another owner, and history says they came through its key.')" /></label>
          <select id="k-r" #r>@for (x of roles(); track x.name) {<option [value]="x.name" [selected]="x.name === 'sales'">{{ x.title }}</option>}</select></div>
        @if (problem() && said() !== 'name') {<crm-late>{{ problem() }}</crm-late>}
        <div class="nf3-f"><button type="button" class="btn quiet" (click)="adding.set(false)">{{ t('out.cancel', 'Cancel') }}</button><button class="btn primary" [disabled]="busy()">{{ t('apikeys.save', 'Make the key') }}</button></div>
      </form>
    }
    @if (failed()) {
      <div class="state" role="alert"><span class="lg"><crm-i m="failed" [s]="24" /></span><h2>{{ t('apikeys.failed', 'The keys didn’t load') }}</h2><p>{{ failed() }}</p><button type="button" class="btn" (click)="load()"><crm-i m="refresh" [s]="18" />{{ t('outside.again', 'Try again') }}</button></div>
    } @else if (!keys()) {
      <div class="sheet" role="status" [attr.aria-label]="t('outside.loading', 'Loading')">@for (r of [0, 1]; track r) {<div class="skel-r"><span class="skel sq"></span><span class="skel" style="width:22%"></span><span class="skel" style="width:34%"></span></div>}</div>
    } @else if (!keys()!.length && !adding() && !made()) {
      <div class="state"><app-outside-pic way="key" /><h2>{{ t('apikeys.none', 'No keys yet') }}</h2><p>{{ t('apikeys.none_about', 'A key lets a machine use the CRM’s API with one role’s access: Zapier, a warehouse system, your own code.') }}</p><button type="button" class="btn primary" (click)="start()">{{ t('apikeys.new', 'New key') }}</button></div>
    } @else if (keys()!.length && !made()) {
      <ul class="sheet wh-l ox-l">
        @for (k of keys(); track k.id) {
          <li><div class="ox-row">
            <span class="ox-node sm"><crm-i m="access" [s]="16" /></span>
            <span class="wh-n"><b>{{ k.name }}</b><span class="ox-k"><span class="ox-role">{{ roleName(k.role) }}</span><code>…{{ k.hint }}</code></span>
              <span class="wh-u"><span class="meta">{{ k.used_at ? t('apikeys.used', 'Used {when}', { when: since(k.used_at) }) : t('apikeys.unused', 'Never used') }}</span><span class="meta">{{ k['created_by.name'] ? t('apikeys.made_by', 'Made by {who}, {when}', { who: k['created_by.name'], when: when(k.created_at) }) : when(k.created_at) }}</span></span></span>
            <span class="ox-acts">
            @if (revoking() === k.id) {
              <span class="wh-q"><span class="meta">{{ t('apikeys.revoke_says', 'The machine using it stops at once.') }}</span><button type="button" class="btn sm quiet" (click)="revoking.set(0)">{{ t('outside.keep', 'Keep') }}</button><button type="button" class="btn sm" (click)="revoke(k)">{{ t('apikeys.revoke', 'Revoke') }}</button></span>
            } @else {
              <button type="button" class="btn quiet sm icon" [attr.aria-label]="t('apikeys.revoke_name', 'Revoke {name}', { name: k.name })" [title]="t('apikeys.revoke_name', 'Revoke {name}', { name: k.name })" (click)="revoking.set(k.id)"><crm-i m="delete" [s]="16" /></button>
            }
            </span>
          </div></li>
        }
      </ul>
    }
  `,
})
export class SetupKeys {
  private readonly api = inject(Api);
  private readonly setup = inject(SetupApi);
  private readonly toasts = inject(Toasts);
  protected readonly t = t;
  protected readonly since = since;
  protected readonly when = when;
  protected readonly keys = signal<MachineKey[] | undefined>(undefined);
  protected readonly roles = signal<Role[]>([]);
  protected readonly adding = signal(false);
  protected readonly revoking = signal(0);
  protected readonly failed = signal('');
  protected readonly problem = signal('');
  protected readonly said = signal('');
  protected readonly busy = signal(false);
  private readonly once = showing();
  protected readonly made = this.once.made;
  protected readonly gone = this.once.gone;

  constructor() {
    if (!this.api.browser) return;
    this.load();
    this.setup.access().then(a => this.roles.set(a.roles), () => {});
  }
  protected async load() {
    this.failed.set('');
    try {
      this.keys.set(await this.setup.keys());
    } catch (e) {
      this.failed.set(refusal(e).lines[0].text);
    }
  }
  protected roleName(name: string) { return roleName(this.roles(), name); }
  protected start() { this.problem.set(''); this.said.set(''); this.made.set(undefined); this.adding.set(true); }
  protected async save(name: string, role: string) {
    this.busy.set(true);
    this.problem.set('');
    try {
      const { key, api } = await this.setup.makeKey(name, role);
      this.adding.set(false);
      this.made.set({ name: name.trim(), secret: key, api });
      await this.load();
    } catch (e) {
      const r = refusal(e);
      this.said.set(r.lines[0].field);
      this.problem.set(r.lines.map(l => l.text).join(' '));
    } finally {
      this.busy.set(false);
    }
  }
  protected async copy(text: string) {
    await navigator.clipboard.writeText(text);
    this.toasts.show(t('outside.copied', 'Copied'));
  }
  protected async revoke(k: MachineKey) {
    try {
      await this.setup.revokeKey(k.id);
      this.revoking.set(0);
      this.toasts.show(t('apikeys.revoked', 'Revoked {name}', { name: quote(k.name) }));
      await this.load();
    } catch (e) {
      this.toasts.show(refusal(e).lines[0].text);
    }
  }
}
