import { Component, ViewEncapsulation, computed, effect, inject, signal } from '@angular/core';
import { RouterLink } from '@angular/router';
import { Api } from '../base/api';
import { t } from '../base/i18n';
import { MailApi, Outside } from '../mail-api';
import { again } from '../base/again';
import { daysTo } from '../base/format';
import { Count, Face, Glyph } from '../base/marks/marks';

/**
 * Home's line to From outside: there only while something captured with people not in the
 * CRM waits to be filed, with how many and who; the next to go is said in amber once it is
 * two days off. Read after the page is up, and again as the list changes.
 */
@Component({
  selector: 'app-outside-link',
  styleUrl: './capture.css',
  encapsulation: ViewEncapsulation.None,
  imports: [Count, Face, Glyph, RouterLink],
  template: `
    @if (n()) {
      <a class="card h3-out" routerLink="/unfiled">
        <span class="uf-g"><app-i m="mail" [s]="18" /></span>
        <span class="h3o-t"><b>{{ t('unfiled.title', 'From outside') }}</b><span class="meta" [class.uf-held]="soon()" [class.near]="soon()">{{ soon() ? t('home.outside_soon', '{n, plural, one {# goes within two days unless filed} other {# go within two days unless filed}}', { n: soon() }) : t('home.outside_waits', 'Not on any record yet') }}</span></span>
        <span class="avs" aria-hidden="true">@for (w of who(); track w) {<app-face [name]="w" size="sm" />}</span>
        <app-count [n]="n()" />
        <app-i m="go" [s]="14" [b]="true" />
      </a>
    }
  `,
})
export class OutsideLink {
  private readonly api = inject(Api);
  private readonly mail = inject(MailApi);
  protected readonly t = t;
  private readonly data = signal<Outside | undefined>(undefined);
  protected readonly n = computed(() => (this.data()?.items.length ?? 0) + (this.data()?.asks.length ?? 0));
  protected readonly who = computed(() => [...new Set((this.data()?.items ?? []).map(u => u.name || u.address).filter(Boolean))].slice(0, 3));
  protected readonly soon = computed(() => (this.data()?.items ?? []).filter(u => u.held_until && daysTo(u.held_until) <= 2).length);

  constructor() {
    if (!this.api.browser) return;
    const read = again(() => this.mail.unfiled().then(d => this.data.set(d), () => undefined));
    read();
    const stop = this.api.onChange(object => (object === 'unfiled' || object === '*') && read());
    effect(onCleanup => onCleanup(stop));
  }
}
