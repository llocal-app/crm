import { Component, ViewEncapsulation, input, model } from '@angular/core';
import { t } from '../i18n';
import { Info } from '../marks/marks';
import { ImportCheck } from '../setup/api';

/** What comes and would act by itself: flows, which wait to be switched on, and whoever outside is written to. */
@Component({
  selector: 'app-move-acts',
  styleUrl: './brief.css',
  encapsulation: ViewEncapsulation.None,
  imports: [Info],
  template: `
    @if (check().flows; as flows) {
      <section class="card mb-acts" [attr.aria-label]="t('setup.page.flows', 'Flows')">
        <h2>{{ t('setup.page.flows', 'Flows') }}<span class="meta">{{ flows.length }}</span><app-info [text]="t('acts.flows.info', 'They come switched off. Switch on what should run here from the start.')" /></h2>
        <ul class="mb-rows">@for (f of flows; track $index) {
          <li><b>{{ f.name }}</b>
            @if (check().is_trial && f.was_on) {<input type="checkbox" role="switch" class="swi" [attr.aria-label]="t('acts.flows.on', 'Switch on {name}', { name: f.name })" [checked]="keeps().includes(f.id)" (change)="keep(f.id, $any($event.target).checked)" />}
            @else {<span class="meta end">{{ f.is_on ? t('acts.on', 'On') : t('acts.off', 'Off') }}</span>}</li>
        }</ul>
      </section>
    }
    @if (check().outside; as outside) {
      <section class="card mb-acts" [attr.aria-label]="t('acts.outside', 'Written to outside')">
        <h2>{{ t('acts.outside', 'Written to outside') }}<span class="meta">{{ outside.length }}</span><app-info [text]="t('acts.outside.info', 'Addresses outside the company that these would write to.')" /></h2>
        <ul class="mb-rows">@for (o of outside; track o.address) {<li><b>{{ o.address }}</b><span class="meta">{{ o.from.join(', ') }}</span></li>}</ul>
      </section>
    }
  `,
})
export class MoveActs {
  readonly check = input.required<ImportCheck>();
  readonly keeps = model<number[]>([]);
  protected readonly t = t;

  protected keep(id: number, on: boolean) {
    this.keeps.update(all => (on ? [...all, id] : all.filter(x => x !== id)));
  }
}
