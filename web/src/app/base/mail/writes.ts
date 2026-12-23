import { Component, ViewEncapsulation, inject, input, output, signal } from '@angular/core';
import { refusal } from '../api';
import { t } from '../i18n';
import { Add, Glyph, Info, Late } from '../marks/marks';
import { Secret } from '../marks/secret';
import { PasswordApi, SendsAs } from './api';

/** The addresses a mailbox by password writes as, each through the mailbox's server or one of its own. */
@Component({
  selector: 'app-writes-as',
  styleUrl: './mail.css',
  encapsulation: ViewEncapsulation.None,
  host: { class: 'wa' },
  imports: [Add, Glyph, Info, Late, Secret],
  template: `
    <div class="wa-l" role="group" [attr.aria-label]="t('mail.writes_as', 'Writes as')"><span class="wa-h">{{ t('mail.writes_as', 'Writes as') }}<app-info [text]="t('mail.writes_as_about', 'A new mail goes from the first, an answer from the address it was written to.')" /></span>
      @for (s of addresses(); track s.address) {<span class="chip" [class.on]="s.is_default && !s.error && addresses().length > 1" [title]="s.name">@if (s.is_default || s.error) {{{ s.address }}} @else {<button type="button" class="wa-first" [title]="t('mail.make_first', 'Have new mail go from this one')" (click)="first(s.address)">{{ s.address }}</button>}@if (s.address !== own()) {<button type="button" class="x" [attr.aria-label]="t('mail.write_as_no_more', 'Stop writing as {address}', { address: s.address })" (click)="drop(s.address)"><app-i m="close" [s]="12" /></button>}</span>}
      @if (!adding()) {<button type="button" class="addb" (click)="adding.set(true)"><app-add>{{ t('mail.address_more', 'Address') }}</app-add></button>}</div>
    @for (s of addresses(); track s.address) {@if (s.error) {<app-late>{{ s.address }}: {{ s.error }}</app-late>}}
    @if (adding()) {
      <form class="wa-f" autocomplete="off" (submit)="$event.preventDefault(); add($any($event.target))">
        <div class="bp-two">
          <div class="field"><label for="wa-a">{{ t('mail.address', 'Email address') }}</label><input id="wa-a" name="address" type="email" autocapitalize="off" spellcheck="false" maxlength="254" [placeholder]="t('mail.address_example', 'you@example.com')" /></div>
          <div class="field"><label for="wa-n">{{ t('mail.name_on_it', 'Name on it') }}</label><input id="wa-n" name="name" maxlength="200" /></div>
        </div>
        <label class="bp-note"><input type="checkbox" [checked]="server()" (change)="server.set(!server())" />{{ t('mail.server_of_its_own', 'It sends through a server of its own') }}<app-info [text]="t('mail.server_of_its_own_about', 'Such as Amazon SES. Make a key there for this address alone. Without one it goes through this mailbox’s server, which must allow the address.')" /></label>
        @if (server()) {
          <div class="bp-two">
            <div class="field"><label for="wa-s">{{ t('mail.smtp', 'Outgoing server') }}</label><input id="wa-s" name="smtp" autocapitalize="off" spellcheck="false" [placeholder]="t('mail.smtp_example', 'smtp.example.com')" /></div>
            <div class="field"><label for="wa-u">{{ t('mail.user', 'User name, if not the address') }}</label><input id="wa-u" name="user" autocomplete="off" autocapitalize="off" spellcheck="false" maxlength="320" /></div>
            <div class="field"><label for="wa-p">{{ t('mail.password', 'Password') }}</label><input id="wa-p" maxlength="500" (appSecret)="password.set($event)" /></div>
          </div>
        }
        @if (gmail() && !server()) {<p class="bp-say">{{ t('mail.gmail_as', 'Gmail must know it first, or it puts your own address in its place.') }} <a [href]="'https://mail.google.com/mail/?authuser=' + own() + '#settings/accounts'" target="_blank" rel="noopener noreferrer">{{ t('mail.gmail_send_as', 'Send mail as, in Gmail') }}</a></p>}
        @if (said()) {<app-late role="alert">{{ said() }}</app-late>}
        <div class="bp-go"><button class="btn primary sm" [disabled]="busy()">{{ t('mail.write_as_add', 'Add') }}</button><button type="button" class="btn quiet sm" (click)="adding.set(false)">{{ t('mail.cancel', 'Cancel') }}</button></div>
      </form>
    }
  `,
})
export class WritesAs {
  readonly mailbox = input.required<number>();
  readonly own = input.required<string>();
  /** It sends through Gmail, which takes only an address it knows. */
  readonly gmail = input(false);
  readonly addresses = input.required<SendsAs[]>();
  readonly changed = output<void>();
  protected readonly t = t;
  private readonly mail = inject(PasswordApi);
  protected readonly adding = signal(false);
  protected readonly server = signal(false);
  private readonly password = signal('');
  protected readonly busy = signal(false);
  protected readonly said = signal('');

  protected add(form: HTMLFormElement) {
    const typed = new FormData(form), of = (field: string) => String(typed.get(field) ?? '');
    return this.ask(async () => {
      await this.mail.writeAs(this.mailbox(), of('address'), of('name'), of('smtp'), of('user'), this.server() ? this.password() : '');
      this.password.set('');
      this.adding.set(false);
      this.server.set(false);
    });
  }
  protected first(address: string) { return this.ask(() => this.mail.writeFirst(this.mailbox(), address)); }
  protected drop(address: string) { return this.ask(() => this.mail.writeAsNoMore(this.mailbox(), address)); }
  private async ask(work: () => Promise<unknown>) {
    this.busy.set(true);
    this.said.set('');
    try {
      await work();
      this.changed.emit();
    } catch (e) {
      this.said.set(refusal(e).lines.map(l => l.text).join(' '));
    } finally {
      this.busy.set(false);
    }
  }
}
