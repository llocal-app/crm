import { Component, input } from '@angular/core';
import { t } from '../i18n';

// What a company tells everyone, over every page.
@Component({
  selector: 'app-banner',
  host: { role: 'region', '[attr.aria-label]': "t('shell.banner', 'For everyone')" },
  template: `<span>{{ says() }}</span>@if (to()) {<a [href]="to()" target="_blank" rel="noopener">{{ t('shell.banner_more', 'Read more') }}</a>}`,
  styles: `:host{display:flex;flex-wrap:wrap;align-items:center;justify-content:center;gap:2px 14px;padding:9px var(--gutter);background:var(--night);color:var(--on-float);font-weight:var(--weight-medium);text-align:center;text-wrap:balance} a{text-decoration:underline;text-underline-offset:3px}`,
})
export class Banner {
  readonly says = input.required<string>();
  readonly to = input<string>();
  protected readonly t = t;
}
