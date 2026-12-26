import { HttpClient } from '@angular/common/http';
import { Component, ViewEncapsulation, computed, effect, inject, signal, untracked } from '@angular/core';
import { Api } from '../api';
import { t } from '../i18n';
import { app } from '../manifest';
import { Glyph } from '../marks/marks-shell';
import { Installed } from './installed';
import { InstallSteps } from './steps';

/** Stands under every page of an app that installs. It offers that once, to somebody who has used the app a while; from then on it is in their settings. */
@Component({
  selector: 'app-installs',
  imports: [Glyph, InstallSteps],
  styleUrl: './installed.css',
  encapsulation: ViewEncapsulation.None,
  template: `
    @if (offers()) {
      <section class="ins" [attr.aria-label]="t('install.offer', 'Install {app}')">
        <span class="mark"><app-i [m]="app.mark" /></span>
        <div><b>{{ t('install.offer', 'Install {app}') }}</b><span class="meta">{{ t('install.why', 'A window of its own, and word of what waits for you while it is closed.') }}</span></div>
        <button type="button" class="tool" [attr.aria-label]="t('install.not_now', 'Not now')" (click)="offers.set(false)"><app-i m="close" /></button>
        @if (installed.way() === 'steps') {<app-install-steps />} @else {<button type="button" class="btn primary" (click)="install()">{{ t('install.act', 'Install') }}</button>}
      </section>
    }
  `,
})
export class Installs {
  private readonly api = inject(Api);
  private readonly http = inject(HttpClient);
  protected readonly installed = inject(Installed);
  protected readonly t = t;
  protected readonly app = app;
  protected readonly offers = signal(false);
  private readonly where = this.installed.isHand ? 'phone' : 'computer';
  private readonly may = computed(() => !!this.api.cat()?.installs?.offer && ['press', 'steps'].includes(this.installed.way() ?? '') && !this.api.me()!.install_offered!.includes(this.where));

  constructor() {
    this.installed.start();
    const offer = effect(() => {
      if (!this.may()) return;
      offer.destroy();
      untracked(() => {
        this.offers.set(true);
        this.http.patch('/api/me/settings', { install_offered: ['phone', 'computer'].filter(one => one === this.where || this.api.me()!.install_offered!.includes(one)).join(' ') }).subscribe();
      });
    });
  }

  protected async install() { await this.installed.install(); this.offers.set(false); }
}
