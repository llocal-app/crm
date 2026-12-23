import { Component, ViewEncapsulation, computed, effect, inject, input, output, signal, untracked } from '@angular/core';
import { RouterLink } from '@angular/router';
import { Api, refusal } from '../api';
import { t } from '../i18n';
import { Glyph, Info, Late } from '../marks/marks';
import { PasswordApi, Servers } from './api';

/** Connects a mailbox by its address: its servers are found first, and one that has a road of its own is sent there. */
@Component({
  selector: 'app-by-password',
  styleUrl: './mail.css',
  encapsulation: ViewEncapsulation.None,
  host: { class: 'bp' },
  imports: [Glyph, Info, Late, RouterLink],
  template: `
    @if (!at()) {
      <form class="bp-f" (submit)="$event.preventDefault(); find()">
        <div class="field"><label for="bp-a">{{ t('mail.address', 'Email address') }}</label>
          <input id="bp-a" type="email" autocomplete="email" autocapitalize="off" spellcheck="false" maxlength="254" [placeholder]="t('mail.address_example', 'you@example.com')" [value]="address()" (input)="address.set($any($event.target).value)" [attr.aria-invalid]="!!errors()['address'] || null" />
          @if (errors()['address']; as why) {<app-late role="alert">{{ why }}</app-late>}</div>
        @if (said()) {<app-late role="alert">{{ said() }}</app-late>}
        <div class="bp-go"><button class="btn primary" [disabled]="busy() || !address().trim()">{{ busy() ? t('mail.finding', 'Finding its server') : t('mail.next', 'Next') }}</button><ng-content /></div>
      </form>
    } @else {
      @let s = at()!;
      <div class="bp-who"><app-i m="mail" [s]="18" /><b>{{ address() }}</b>@if (s.name || s.imap; as where) {<span class="meta">{{ where }}</span>}<button type="button" class="btn quiet sm" (click)="again()">{{ t('mail.change', 'Change') }}</button></div>
      @if (s.by === 'forwarded') {
        <p class="bp-say">{{ t('mail.forwarded', 'Cloudflare passes this mail on to another mailbox. Connect that one, then add this address to it.') }}</p>
        <div class="bp-go"><button type="button" class="btn primary" (click)="address.set(''); again()">{{ t('mail.connect_that', 'Connect that mailbox') }}</button></div>
      }
      @if (s.by === 'google' || s.by === 'microsoft') {
        <p class="bp-say">{{ t('mail.own_road', '{name} signs you in on its own page, with no password here.', { name: s.name! }) }}</p>
        <div class="bp-go">
          @if (systems().includes(s.by)) {<button type="button" class="btn primary" (click)="road.emit(s.by)">{{ t('mail.sign_in_at', 'Sign in at {name}', { name: s.name! }) }}</button>}
          @else if (api.admin()) {<a class="btn primary" [routerLink]="setup()" [queryParams]="{ guide: s.by }">{{ t('mail.set_up_road', 'Set up {name}', { name: s.name! }) }}</a>}
          @else {<span class="meta">{{ t('mail.admin_first', 'An Admin sets {name} up first.', { name: s.name! }) }}</span>}
        </div>
      }
      @if (s.by === 'password' || s.by === 'ask') {
        <form class="bp-f" autocomplete="off" (submit)="$event.preventDefault(); connect()">
          @if (s.by === 'ask') {
            <p class="bp-say">{{ t('mail.not_found', 'Its servers weren’t found. Your mail company calls these the incoming and outgoing server.') }}</p>
            <p class="bp-say">{{ t('mail.only_forwards', 'It only forwards your mail? Connect the mailbox it goes to.') }}</p>
          }
          <p class="bp-say">{{ t('mail.opens_all', 'This password opens the whole mailbox.') }}{{ about() && ' ' + about() }}
            @if (narrower()) { <a [routerLink]="setup()" [queryParams]="{ guide: 'google' }">{{ t('mail.narrower', 'Google’s Personal type opens less.') }}</a>}</p>
          @if (servers() || s.by === 'ask') {
            <div class="bp-two">
              <div class="field"><label for="bp-i">{{ t('mail.imap', 'Incoming server') }}<app-info [text]="t('mail.imap_about', 'The one for IMAP, on port 993.')" /></label><input id="bp-i" autocapitalize="off" spellcheck="false" [placeholder]="t('mail.imap_example', 'imap.example.com')" [value]="imap()" (input)="imap.set($any($event.target).value)" [attr.aria-invalid]="!!errors()['imap'] || null" /></div>
              <div class="field"><label for="bp-s">{{ t('mail.smtp', 'Outgoing server') }}<app-info [text]="t('mail.smtp_about', 'The one for SMTP, on port 465. For 587, write it after the name: smtp.example.com:587.')" /></label><input id="bp-s" autocapitalize="off" spellcheck="false" [placeholder]="t('mail.smtp_example', 'smtp.example.com')" [value]="smtp()" (input)="smtp.set($any($event.target).value)" [attr.aria-invalid]="!!errors()['smtp'] || null" /></div>
              <div class="field"><label for="bp-u">{{ t('mail.user', 'User name, if not the address') }}</label><input id="bp-u" autocomplete="off" autocapitalize="off" spellcheck="false" maxlength="320" [value]="user()" (input)="user.set($any($event.target).value)" /></div>
            </div>
          }
          @for (why of [errors()['imap'], errors()['smtp']]; track $index) {@if (why) {<app-late role="alert">{{ why }}</app-late>}}
          @if (s.page) {<a class="btn bp-make" [href]="s.page" target="_blank" rel="noopener noreferrer"><app-i m="out" [s]="16" />{{ t('mail.make_password', 'Make an app password at {name}', { name: s.name! }) }}</a>}
          <div class="field"><label for="bp-p">{{ s.page ? t('mail.app_password', 'App password') : t('mail.password', 'Password') }}@if (s.page) {<app-info [text]="t('mail.app_password_about', 'A password {name} makes for one app, which you can end there at any time. Your own password doesn’t work here. It may ask you to turn on two-step sign-in first.', { name: s.name! })" />}</label>
            <input id="bp-p" type="password" autocomplete="off" maxlength="500" [value]="password()" (input)="password.set($any($event.target).value)" [attr.aria-invalid]="!!errors()['password'] || null" />
            @if (errors()['password']; as why) {<app-late role="alert">{{ why }}</app-late>}</div>
          @if (said()) {<app-late role="alert">{{ said() }}</app-late>}
          <div class="bp-go"><button class="btn primary" [disabled]="busy() || !password() || !imap().trim() || !smtp().trim()">{{ busy() ? t('mail.asking', 'Asking the mail server') : t('mail.connect_now', 'Connect') }}</button>
            @if (s.by === 'password' && !servers()) {<button type="button" class="btn quiet" (click)="servers.set(true)">{{ t('mail.servers', 'Servers') }}</button>}</div>
        </form>
      }
    }
  `,
})
export class ByPassword {
  readonly mailbox = input<'personal' | 'support'>('personal');
  readonly team = input<number>();
  /** The address of a mailbox connected before: only its password is asked again. */
  readonly known = input('');
  /** Who reads what it brings, said before the password is typed. */
  readonly about = input('');
  /** What the company's own apps can sign in to, and where an Admin sets one up. */
  readonly systems = input<string[]>([]);
  readonly setup = input('/setup/connections');
  readonly road = output<'google' | 'microsoft'>();
  readonly done = output<void>();
  protected readonly t = t;
  protected readonly api = inject(Api);
  private readonly mail = inject(PasswordApi);
  protected readonly address = signal('');
  protected readonly user = signal('');
  protected readonly password = signal('');
  protected readonly imap = signal('');
  protected readonly smtp = signal('');
  protected readonly at = signal<Servers | undefined>(undefined);
  protected readonly servers = signal(false);
  protected readonly busy = signal(false);
  protected readonly said = signal('');
  protected readonly errors = signal<Record<string, string>>({});
  protected readonly narrower = computed(() => !!this.at()?.page?.includes('google') && !!this.api.cat()?.alone && this.api.admin());

  constructor() {
    effect(() => {
      const known = this.known();
      if (known) untracked(() => { this.address.set(known); this.find(); });
    });
  }
  protected again() { this.at.set(undefined); this.password.set(''); this.said.set(''); this.errors.set({}); }
  protected find() {
    return this.ask(async () => {
      const s = await this.mail.servers(this.address());
      this.imap.set(s.imap);
      this.smtp.set(s.smtp);
      this.user.set(s.user ?? '');
      this.servers.set(false);
      this.at.set(s);
    });
  }
  protected connect() {
    return this.ask(async () => {
      await this.mail.connect(this.mailbox(), this.team(), this.address(), this.user(), this.password(), this.imap(), this.smtp());
      this.password.set('');
      this.done.emit();
    });
  }
  private async ask(work: () => Promise<void>) {
    this.busy.set(true);
    this.said.set('');
    this.errors.set({});
    try {
      await work();
    } catch (e) {
      const lines = refusal(e).lines, here = ['address', 'password', 'imap', 'smtp'];
      this.errors.set(Object.fromEntries(lines.filter(l => here.includes(l.field)).map(l => [l.field, l.text])));
      this.said.set(lines.filter(l => !here.includes(l.field)).map(l => l.text).join(' '));
      if (this.errors()['address']) this.at.set(undefined);
      if (this.errors()['imap'] || this.errors()['smtp']) this.servers.set(true);
    } finally {
      this.busy.set(false);
    }
  }
}
