import { HttpClient, httpResource } from '@angular/common/http';
import { Component, ViewEncapsulation, effect, inject, linkedSignal, signal, untracked } from '@angular/core';
import { firstValueFrom } from 'rxjs';
import { Api, refusal } from '../api';
import { moment } from '../format';
import { t } from '../i18n';
import { Glyph } from '../marks/marks';
import { Device, Installed } from './installed';
import { InstallSteps } from './steps';

/** What a person says of the app on their devices, in their settings: whether it is installed, tells them there, shows the words, and keeps what they read. */
@Component({
  selector: 'app-installed',
  imports: [Glyph, InstallSteps],
  styleUrl: './installed.css',
  encapsulation: ViewEncapsulation.None,
  host: { class: 'ins-mine' },
  template: `
    @if (api.cat()?.installs) {
      <section class="card">
        <h2>{{ t('install.here', 'On this device') }}</h2>
        @if (here.isApp) {
          <p><app-i m="done" [s]="18" />{{ t('install.is', '{app, upper} is installed.') }}</p>
        } @else if (here.way() === 'press') {
          <p><span>{{ t('install.why', 'A window of its own, and word of what waits for you while it is closed.') }}</span><button type="button" class="btn sm" (click)="here.install()">{{ t('install.act', 'Install') }}</button></p>
        } @else if (here.way() === 'steps') {
          <p>{{ t('install.why', 'A window of its own, and word of what waits for you while it is closed.') }}</p><app-install-steps />
        } @else if (here.way() === 'menu') {
          <p>{{ t('install.menu', 'To install it, choose Add to Dock in Safari’s File menu.') }}</p>
        }
        @if (here.isApp || here.keeps() || here.rings() !== 'never') {
          <label><span>{{ t('install.keep', 'Keep what I read, for when there is no connection') }}</span><input type="checkbox" class="ins-sw" role="switch" [checked]="here.keeps()" [disabled]="here.isApp" (change)="does(here.keep(!here.keeps()))" /></label>
        }
        @switch (here.rings()) {
          @case ('never') {<p>{{ t('push.never', 'This browser has no notifications.') }}</p>}
          @case ('first') {<p>{{ t('push.first', 'Notifications come once it is on your Home Screen.') }}</p>}
          @case ('blocked') {<p><app-i m="blocks" [s]="18" />{{ t('push.blocked', 'Your browser blocks its notifications. Allow them for this site in the browser’s settings.') }}</p>}
          @default {
            <label><span>{{ t('push.here', 'Notify me here, with {app} closed') }}</span><input type="checkbox" class="ins-sw" role="switch" [checked]="here.rings() === 'on'" (change)="does(here.rings() === 'on' ? here.turnOff() : here.turnOn())" /></label>
          }
        }
        @if (here.device()) {
          <p><button type="button" class="btn sm" [disabled]="tries() === 'sent'" (click)="attempt()">{{ t('push.send_try', 'Send a test') }}</button>
            <span role="status">@switch (tries()) {@case ('sent') {{{ t('push.sent', 'Sent.') }}} @case ('came') {<app-i m="done" [s]="16" />{{ t('push.came', 'It arrived.') }}} @case ('late') {{{ t('push.late', 'It hasn’t arrived. Look whether this device lets your browser notify you.') }}}}</span></p>
        }
        @if (wrong()) {<p class="field-error" role="alert">{{ wrong() }}</p>}
      </section>
      @if (devices().length) {
        <section class="card">
          <h2>{{ t('push.devices', 'Devices that notify you') }}</h2>
          <ul>
            @for (d of devices(); track d.id) {
              <li><app-i [m]="d.system === 'iPhone' || d.system === 'Android' ? 'call' : 'web'" [s]="18" /><div><b>{{ name(d) }}</b><span class="meta">{{ d.id === here.device() ? t('push.this', 'This device') : d.is_lost ? t('push.lost', 'Open {app} there once to turn it on again') : t('push.seen', 'Last opened {when}', { when: moment(d.seen_at) }) }}</span></div>
                <button type="button" class="tool" [attr.aria-label]="t('push.remove', 'Remove {device}', { device: name(d) })" (click)="remove(d)"><app-i m="close" /></button></li>
            }
          </ul>
          <label><span>{{ t('push.words', 'Show the words in notifications') }}</span><input type="checkbox" class="ins-sw" role="switch" [checked]="words()" (change)="show(!words())" /></label>
        </section>
      }
    }
  `,
})
export class InstalledSettings {
  protected readonly api = inject(Api);
  private readonly http = inject(HttpClient);
  protected readonly here = inject(Installed);
  protected readonly t = t;
  protected readonly moment = moment;
  protected readonly wrong = signal('');
  protected readonly tries = signal<'' | 'sent' | 'came' | 'late'>('');
  protected readonly words = linkedSignal(() => this.api.me()?.push_words !== false);
  private readonly all = httpResource<{ devices: Device[] }>(() => { this.here.device(); return this.api.cat()?.installs ? '/api/push' : undefined; });
  protected readonly devices = () => (this.all.hasValue() ? this.all.value().devices : []);

  constructor() { effect(() => { if (this.here.came()?.topic === 'try') untracked(() => this.tries.set('came')); }); }

  protected name(d: Device) {
    if (!d.browser) return t('push.some', 'A browser');
    return t('push.device', '{browser} on {system}', { browser: d.browser, system: d.system || t('push.some_device', 'a device') });
  }

  protected async does(doing: Promise<unknown>) {
    this.wrong.set('');
    await doing.catch(e => this.wrong.set(refusal(e).lines.map(l => l.text).join(' ')));
  }
  protected remove(d: Device) { return this.does(d.id === this.here.device() ? this.here.turnOff() : firstValueFrom(this.http.delete(`/api/push/${d.id}`)).then(() => this.all.reload())); }
  protected show(words: boolean) { this.words.set(words); return this.does(firstValueFrom(this.http.patch('/api/me/settings', { push_words: words }))); }

  protected attempt() {
    this.tries.set('sent');
    setTimeout(() => this.tries.update(now => (now === 'sent' ? 'late' : now)), 15_000);
    return this.does(firstValueFrom(this.http.post(`/api/push/${this.here.device()}/try`, {})).catch(e => { this.tries.set(''); throw e; }));
  }
}
