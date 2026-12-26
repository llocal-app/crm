import { Component, computed, inject } from '@angular/core';
import { Router, RouterLink, RouterLinkActive } from '@angular/router';
import { t } from '../i18n';
import { Glyph } from '../marks/marks-shell';
import { Shell } from './shell';

/** Setup's pages, as the list beside them. */
@Component({
  selector: 'app-setup-list',
  imports: [Glyph, RouterLink, RouterLinkActive],
  host: { style: 'display:contents' },
  template: `
    <div class="rail-head"><h2>{{ t('shell.setup', 'Setup') }}</h2></div>
    <nav class="scrolls rail-ways" [attr.aria-label]="t('shell.setup', 'Setup')">
      <a class="rail-way" [routerLink]="back()"><app-i m="back" [s]="18" />{{ t('shell.back_to', 'Back to {app}', { app: shell.nameOf(shell.was()) }) }}</a>
      @for (tab of tabs(); track tab.link.join('/')) {<a class="rail-way" [routerLink]="tab.link" routerLinkActive="on" ariaCurrentWhenActive="page" [routerLinkActiveOptions]="{ exact: !!tab.exact }"><app-i [m]="tab.glyph ?? (tab.exact ? 'setup' : 'doc')" [s]="18" />{{ tab.label }}</a>}
    </nav>
  `,
})
export class SetupList {
  protected readonly shell = inject(Shell);
  private readonly router = inject(Router);
  protected readonly t = t;
  protected readonly tabs = computed(() => [...this.shell.tabs(), ...this.shell.more()]);
  protected readonly back = computed(() => this.router.parseUrl(this.shell.before()));
}
