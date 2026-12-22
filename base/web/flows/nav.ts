import { Component, input } from '@angular/core';
import { RouterLink, RouterLinkActive } from '@angular/router';
import { Count } from '../marks/marks';
import { t } from '../i18n';

@Component({
  selector: 'app-flows-nav',
  imports: [Count, RouterLink, RouterLinkActive],
  template: `
    <nav class="views om-tabs" [attr.aria-label]="t('flows.automation', 'Automation')">
      <a routerLink="/setup/flows" routerLinkActive="on" ariaCurrentWhenActive="page" [routerLinkActiveOptions]="{ paths: 'exact', queryParams: 'ignored', matrixParams: 'ignored', fragment: 'ignored' }">{{ t('move.setup.flow', 'Flows') }}</a>
      <a routerLink="/setup/flows/log" routerLinkActive="on" ariaCurrentWhenActive="page">{{ t('flow.page.log', 'Log') }}</a>
      <a routerLink="/setup/flows/work" routerLinkActive="on" ariaCurrentWhenActive="page">{{ t('setup.page.work', 'Work') }}@if (gaveUp()) {<app-count [n]="gaveUp()" tone="over" />}</a>
      <a routerLink="/setup/api">{{ t('audit.part_addresses', 'Addresses') }}</a>
    </nav>
  `,
})
export class FlowsNav {
  protected readonly t = t;
  readonly gaveUp = input(0);
}
