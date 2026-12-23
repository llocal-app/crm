import { Component, ViewEncapsulation, input, linkedSignal, output } from '@angular/core';
import type { Field } from '../api';
import { t } from '../i18n';

let made = 0;

export const scale = (f: Field) => (f.type === 'number' && (f.kind === 'rating' || f.kind === 'slider') ? f.kind : undefined);

/** A rating, one to five: read, or given with one press or its digit. The one it has pressed again takes it away. */
@Component({
  selector: 'app-rating',
  styleUrl: './scale.css',
  encapsulation: ViewEncapsulation.None,
  host: { class: 'app-rating', '[class.may]': 'may()' },
  template: `
    @if (may()) {
      <span role="radiogroup" [attr.aria-label]="label()" (keydown)="typed($event)">
        @for (n of five; track n) {<label [class.on]="n <= (value() ?? 0)" [title]="n"><input type="radio" class="sr-only" [name]="name" [checked]="n === value()" [attr.aria-label]="n" (change)="changed.emit(n)" (click)="again(n)" /><i></i></label>}
      </span>
    } @else {<span role="img" [attr.aria-label]="t('value.of_five', '{n} of 5', { n: value() })" [title]="t('value.of_five', '{n} of 5', { n: value() })">@for (n of five; track n) {<i [class.on]="n <= (value() ?? 0)"></i>}</span>}`,
})
export class Rating {
  readonly value = input<number | null>();
  readonly label = input('');
  readonly may = input(false);
  readonly changed = output<number | null>();
  protected readonly t = t;
  protected readonly five = [1, 2, 3, 4, 5];
  protected readonly name = `rating-${++made}`;
  protected again(n: number) { if (n === this.value()) this.changed.emit(null); }
  protected typed(e: KeyboardEvent) {
    const takes = ['Backspace', 'Delete', '0'].includes(e.key), n = this.five.find(n => `${n}` === e.key);
    if (!takes && !n) return;
    e.preventDefault();
    e.stopPropagation();
    if ((n ?? null) !== (this.value() ?? null)) this.changed.emit(n ?? null);
  }
}

/** A number from 0 to 100 on its track, given when it is let go. */
@Component({
  selector: 'app-slider',
  styleUrl: './scale.css',
  encapsulation: ViewEncapsulation.None,
  host: { class: 'app-slider', '[class.unset]': 'now() == null', '[style.--at.%]': 'now() ?? 0' },
  template: `
    @if (may()) {<input type="range" min="0" max="100" #r [id]="for()" [attr.aria-label]="label() || null" [value]="now() ?? 0" (input)="now.set(+r.value)" (change)="changed.emit(+r.value)" (keydown.backspace)="changed.emit(null)" (keydown.delete)="changed.emit(null)" />}
    @else {<i></i>}
    <output [attr.for]="for()">{{ now() ?? '–' }}</output>`,
})
export class Slider {
  readonly value = input<number | null>();
  readonly label = input('');
  readonly for = input('');
  readonly may = input(false);
  readonly changed = output<number | null>();
  protected readonly now = linkedSignal(() => this.value());
}
