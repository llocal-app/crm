import { Component, ViewEncapsulation, input, output } from '@angular/core';
import { dayIn } from '../format';
import { t } from '../i18n';

/** Which day 5/12/2026 is, in a sheet that could be read both ways. Nothing is pressed until somebody says. */
@Component({
  selector: 'app-move-days',
  styleUrl: './brief.css',
  encapsulation: ViewEncapsulation.None,
  template: `
    <div class="mb-days" role="group" [attr.aria-label]="t('brief.days', '5/12/2026 is')"><span>{{ t('brief.days', '5/12/2026 is') }}</span>
      <span class="mv-seg">@for (w of ways; track w[1]) {<button type="button" [attr.aria-pressed]="dayFirst() === w[0]" [disabled]="busy()" (click)="said.emit(w[0])">{{ dayIn(w[1]) }}</button>}</span></div>
    @if (dayFirst() === undefined) {<p class="form-error">{{ t('brief.days.why', 'The dates in this file can be read both ways. Say which it is, and it can be imported.') }}</p>}`,
})
export class MoveDays {
  readonly dayFirst = input<boolean>();
  readonly busy = input(false);
  readonly said = output<boolean>();
  protected readonly t = t;
  protected readonly dayIn = dayIn;
  protected readonly ways: [boolean, string][] = [[true, '2026-12-05'], [false, '2026-05-12']];
}
