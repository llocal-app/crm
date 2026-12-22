import { Component } from '@angular/core';
import { t } from '../i18n';
import { Info } from '../marks/marks';
import { FlowLog } from './log';
import { FlowsNav } from './nav';

@Component({
  selector: 'app-setup-flow-log',
  imports: [FlowLog, FlowsNav, Info],
  template: `
    <header class="su-head"><h1>{{ t('flow.page.log', 'Log') }}</h1><app-info [text]="t('flow.log.about', 'What every flow did, and each change made to one. Kept 90 days.')" /></header>
    <app-flows-nav />
    <app-flow-log />
  `,
})
export class SetupFlowLog {
  protected readonly t = t;
}
