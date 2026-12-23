import { Component, computed, inject, signal } from '@angular/core';
import { Api, refusal } from '../api';
import { t } from '../i18n';
import { Toasts } from '../../ui';
import { Glyph } from '../marks/marks';
import { SetupApi } from '../setup/api';

@Component({
  selector: 'app-sample-note',
  imports: [Glyph],
  template: `
    <div class="mv-sample" role="note">
      <p><app-i m="records" [s]="18" />{{ t('sample.first', 'Sample data is in: remove it first, so what you move in is never mixed with it.') }}</p>
      <button type="button" class="btn primary" [disabled]="removing()" (click)="remove()">@if (removing()) {<span class="dots" aria-hidden="true"><i></i><i></i><i></i></span>}{{ removing() ? t('sample.removing', 'Removing…') : t('sample.remove', 'Remove sample data') }}</button>
    </div>
  `,
})
export class SampleNote {
  private readonly api = inject(Api);
  private readonly setup = inject(SetupApi);
  private readonly toasts = inject(Toasts);
  protected readonly t = t;
  protected readonly asked = signal(false);
  protected readonly removing = computed(() => this.asked() || this.api.cat()?.sample_state === 'undoing');

  protected async remove() {
    this.asked.set(true);
    try {
      if (await this.setup.removeSample()) this.toasts.show(t('sample.removed', 'Removed the sample data'));
    } catch (e) {
      this.toasts.show(refusal(e).lines.map(l => l.text).join(' '));
    }
    this.asked.set(false);
  }
}
