import { Component, ViewEncapsulation, computed, input, output } from '@angular/core';
import { Field } from '../api';
import { t } from '../i18n';
import { Glyph } from '../marks/marks';
import { Pop } from '../marks/pop';

// Several of what is offered, in the order they were chosen.
@Component({
  selector: 'app-picks',
  styleUrl: '../form/input.css',
  encapsulation: ViewEncapsulation.None,
  imports: [Glyph, Pop],
  host: { class: 'sv', role: 'group', '[attr.aria-label]': 'of().label' },
  template: `
    @for (v of chosen(); track v.value) {<span class="chip">{{ v.label }}<button type="button" [attr.aria-label]="t('input.take_off', 'Take off {name}', { name: v.label })" (click)="keep(v.value)"><app-i m="remove" [s]="12" [b]="true" /></button></span>}
    @if (rest().length) {
      <button type="button" class="btn quiet icon sm" #b aria-haspopup="menu" [attr.aria-label]="t('picks.add', 'Add to {what}', { what: of().label })" [title]="t('picks.add', 'Add to {what}', { what: of().label })" (click)="menu.toggle(b)"><app-i m="add" [s]="14" [b]="true" /></button>
      <app-pop #menu role="menu" [fits]="true" [label]="of().label">@for (v of rest(); track v.value) {<button type="button" role="menuitem" (click)="changed.emit([...held(), v.value])">{{ v.label }}</button>}</app-pop>
    }`,
})
export class Picks {
  readonly of = input.required<Field>();
  readonly held = input.required<string[]>();
  readonly changed = output<string[] | null>();
  protected readonly t = t;
  protected readonly chosen = computed(() => this.held().flatMap(one => this.of().values?.find(v => v.value === one) ?? []));
  protected readonly rest = computed(() => (this.of().values ?? []).filter(v => !this.held().includes(v.value)));
  protected keep(without: string) { const left = this.held().filter(v => v !== without); this.changed.emit(left.length ? left : null); }
}
