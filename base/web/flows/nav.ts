import { Component, inject, input } from '@angular/core';
import { RouterLink, RouterLinkActive } from '@angular/router';
import { Count } from '../marks/marks';
import { t } from '../i18n';
import { FlowPlace } from './place';

@Component({
  selector: 'app-flows-nav',
  imports: [Count, RouterLink, RouterLinkActive],
  template: `
    <nav class="views om-tabs" [attr.aria-label]="t('flows.automation', 'Automation')">
      <a [routerLink]="place.root()" routerLinkActive="on" ariaCurrentWhenActive="page" [routerLinkActiveOptions]="{ paths: 'exact', queryParams: 'ignored', matrixParams: 'ignored', fragment: 'ignored' }">{{ t('move.setup.flow', 'Flows') }}</a>
      <a [routerLink]="place.to('log')" routerLinkActive="on" ariaCurrentWhenActive="page">{{ t('flow.page.log', 'Log') }}</a>
      @if (!place.here()) {
        <a routerLink="/setup/flows/work" routerLinkActive="on" ariaCurrentWhenActive="page">{{ t('setup.page.work', 'Work') }}@if (gaveUp()) {<app-count [n]="gaveUp()" tone="over" />}</a>
        <a routerLink="/setup/api">{{ t('audit.part_addresses', 'Addresses') }}</a>
      }
    </nav>
  `,
})
export class FlowsNav {
  protected readonly place = inject(FlowPlace);
  protected readonly t = t;
  readonly gaveUp = input(0);
}
