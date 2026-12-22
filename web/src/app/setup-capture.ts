import { Component, ViewEncapsulation, computed, inject, signal } from '@angular/core';
import { RouterLink } from '@angular/router';
import { Api, refusal } from './base/api';
import { t } from './base/i18n';
import { Toasts } from './ui';
import { CaptureRules, MailApi } from './mail-api';
import { Chips } from './crm/capture';
import { Dialog } from './base/form/form';
import { Glyph, Info } from './base/marks/marks';
import { State } from './base/marks/state';

/** The six steps every automatic write is judged by, first match wins: said once, behind the page's (i). */
const steps = () => [
  t('capture.step_internal', 'Internal: nobody outside the company is on it. Nothing is kept.'),
  t('capture.step_never', 'Never: an address or domain below, a person’s own, an account switched off, or what someone said isn’t sales. Nothing is kept.'),
  t('capture.step_noise', 'Noise: automatic and list mail, no-reply senders, the role addresses below, a meeting of over 25. Nothing is kept.'),
  t('capture.step_known', 'Known: a lead or contact is on it, or someone at an account’s domain. Kept on them, their account and its open deals.'),
  t('capture.step_two_way', 'Two-way: strangers the person wrote to, invited or met. Kept, theirs alone, to file or make a lead of.'),
  t('capture.step_held', 'Held: a stranger who wrote first. Waits 14 days in the person’s From outside list, then is deleted.'),
];

/**
 * Activity capture, in Setup: what the company's mail, calendars and Zoom meetings are judged
 * by before anything is kept. Its own domains, what is never captured, its role addresses that
 * are not sales, the accounts switched off; each list saved whole as it changes. Changing them
 * is not retroactive: one press, asked twice, takes out for good what they now leave out.
 */
@Component({
  selector: 'app-setup-capture',
  styleUrl: './crm/capture.css',
  encapsulation: ViewEncapsulation.None,
  imports: [Chips, Dialog, Glyph, Info, RouterLink, State],
  template: `
    <header class="su-head"><h1>{{ t('capture.title', 'Activity capture') }}</h1><crm-info [text]="steps().join(' ')" /></header>
    <p class="cp-lead">{{ t('capture.lead', 'Mail, calendar events and Zoom meetings with people outside the company are kept by themselves. Internal mail, noise and what is never captured are not.') }}</p>
    @if (failed(); as text) {
      <crm-state m="failed" tone="bad" [line]="text"><button type="button" class="btn" (click)="load()"><crm-i m="refresh" [s]="18" />{{ t('common.try_again', 'Try again') }}</button></crm-state>
    } @else if (!r()) {
      <div class="cp-cards" role="status" [attr.aria-label]="t('common.loading', 'Loading')">@for (b of [0, 1, 2, 3]; track b) {<div class="card cp-card"><span class="skel" style="width:40%"></span><span class="skel" style="width:80%"></span></div>}</div>
    } @else {
      @let rules = r()!;
      <div class="cp-cards">
        <section class="card cp-card" [attr.aria-label]="t('capture.domains', 'The company’s domains')">
          <h2><crm-i m="company" [s]="18" />{{ t('capture.domains', 'The company’s domains') }}<crm-info [text]="t('capture.domains_about', 'Mail only among these, the addresses of the people who use the CRM and each person’s own other addresses is internal. A domain is added here when a mailbox at it is connected.')" /></h2>
          <crm-chips [items]="rules.domains" m="web" [add]="t('capture.add_domain', 'Domain')" example="northwind.com" [label]="t('capture.domains', 'The company’s domains')" [none]="t('capture.no_domains', 'None yet')" (changed)="save({ domains: $event })" />
        </section>
        <section class="card cp-card" [attr.aria-label]="t('capture.never', 'Never capture')">
          <h2><crm-i m="blocks" [s]="18" />{{ t('capture.never', 'Never capture') }}<crm-info [text]="t('capture.never_about', 'Nothing to or from these is kept, for anyone: an address, or *@ and a domain. Each person adds their own in My mailbox.')" /></h2>
          <crm-chips [items]="rules.never" m="blocks" [add]="t('capture.add_never', 'Address or domain')" example="*@vendor.com" [label]="t('capture.never', 'Never capture')" [none]="t('capture.no_never', 'Nothing yet')" (changed)="save({ never: $event })" />
        </section>
        <section class="card cp-card" [attr.aria-label]="t('capture.roles', 'Role addresses that aren’t sales')">
          <h2><crm-i m="people" [s]="18" />{{ t('capture.roles', 'Role addresses that aren’t sales') }}<crm-info [text]="t('capture.roles_about', 'Mail to or from one of these at the company’s domains is left out, whoever it reaches: a job application to jobs@ is no sale.')" /></h2>
          <div class="cp-roles" role="group" [attr.aria-label]="t('capture.roles', 'Role addresses that aren’t sales')">
            @for (role of offered(); track role) {<button type="button" class="chip" [attr.aria-pressed]="rules.roles.includes(role)" (click)="toggle(role)">@if (rules.roles.includes(role)) {<crm-i m="done" [s]="14" [b]="true" />}{{ role }}&#64;</button>}
          </div>
          <crm-chips [items]="others()" [add]="t('capture.add_role', 'Another')" example="press" [label]="t('capture.roles_more', 'More role addresses')" (changed)="save({ roles: [...picked(), ...$event] })" />
        </section>
        <section class="card cp-card" [attr.aria-label]="t('capture.accounts', 'Accounts switched off')">
          <h2><crm-i m="account" [s]="18" />{{ t('capture.accounts', 'Accounts switched off') }}<crm-info [text]="t('capture.accounts_about', 'An account’s Capture Activity field: off, nothing with its people or its domain is kept. A Vendor is off unless someone switches it on.')" /></h2>
          <p class="cp-big"><b>{{ rules.accounts_off }}</b><span class="meta">{{ t('capture.accounts_off', '{n, plural, one {account keeps nothing} other {accounts keep nothing}}', { n: rules.accounts_off }) }}</span></p>
          <a class="btn sm" routerLink="/o/account"><crm-i m="account" [s]="16" />{{ t('capture.see_accounts', 'Accounts') }}</a>
        </section>
        <section class="card cp-card" [attr.aria-label]="t('capture.leave_out', 'Remove what the rules now leave out')">
          <h2><crm-i m="delete" [s]="18" />{{ t('capture.leave_out', 'Remove what the rules now leave out') }}</h2>
          <p>{{ t('capture.leave_out_said', 'A change here keeps out what comes next. This takes out what is already kept and the rules now leave out.') }}</p>
          <div><button type="button" class="btn sm" (click)="asking.set(true)">{{ t('capture.leave_out_go', 'Remove…') }}</button></div>
        </section>
      </div>
      <crm-dialog [open]="asking()" (closed)="asking.set(false)">
        <h2 head>{{ t('capture.leave_out', 'Remove what the rules now leave out') }}</h2>
        <div class="dialog-body cp-mine">
          <p class="cp-warn"><crm-i m="late" [s]="18" [b]="true" />{{ t('capture.leave_out_warn', 'Each message and meeting captured by itself that is internal, never captured or noise under today’s rules is deleted for good. It can’t be undone.') }}</p>
          <p class="cp-warn safe"><crm-i m="done" [s]="18" [b]="true" />{{ t('capture.leave_out_stays', 'What anyone filed by hand stays, and so does what was written in the CRM.') }}</p>
        </div>
        <footer class="dialog-foot"><button type="button" class="btn" (click)="asking.set(false)">{{ t('common.cancel', 'Cancel') }}</button><button type="button" class="btn ink" (click)="leaveOut()"><crm-i m="delete" [s]="18" />{{ t('capture.leave_out_do', 'Remove for good') }}</button></footer>
      </crm-dialog>
    }
  `,
})
export class SetupCapture {
  protected readonly t = t;
  protected readonly steps = steps;
  private readonly api = inject(Api);
  private readonly mail = inject(MailApi);
  private readonly toasts = inject(Toasts);
  protected readonly r = signal<CaptureRules | undefined>(undefined);
  protected readonly failed = signal('');
  protected readonly asking = signal(false);
  protected readonly offered = computed(() => this.r()?.offered_roles ?? []);
  /** The offered roles that are on, and the others typed in. */
  protected readonly picked = computed(() => (this.r()?.roles ?? []).filter(x => this.offered().includes(x)));
  protected readonly others = computed(() => (this.r()?.roles ?? []).filter(x => !this.offered().includes(x)));

  constructor() {
    if (this.api.browser) this.load();
  }

  protected async load() {
    this.failed.set('');
    try {
      this.r.set(await this.mail.captureRules());
    } catch (e) {
      this.failed.set(refusal(e).lines[0].text);
    }
  }
  /** Each list is saved whole the moment it changes; a refusal puts it back, with its sentence. */
  protected async save(change: Partial<Pick<CaptureRules, 'domains' | 'never' | 'roles'>>) {
    const was = this.r()!;
    this.r.set({ ...was, ...change });
    try {
      this.r.set(await this.mail.saveCaptureRules({ domains: was.domains, never: was.never, roles: was.roles, ...change }));
      this.toasts.show(t('capture.saved', 'Saved. It applies to what is captured from now on.'));
    } catch (e) {
      this.r.set(was);
      this.toasts.show(refusal(e).lines.map(l => l.text).join(' '));
    }
  }
  protected toggle(role: string) {
    const roles = this.r()!.roles;
    this.save({ roles: roles.includes(role) ? roles.filter(x => x !== role) : [...roles, role] });
  }
  protected async leaveOut() {
    this.asking.set(false);
    try {
      await this.mail.leaveOut();
      this.toasts.show(t('capture.leaving_out', 'Removing them now. The audit trail says it was done.'));
    } catch (e) {
      this.toasts.show(refusal(e).lines.map(l => l.text).join(' '));
    }
  }
}
