import { Component, computed, input, model, output } from '@angular/core';
import { DayPipe, MonthPipe, addDays, dayOf, monthStart, toDate, today, weekStart } from './format';
import { Icon } from './icon';

let groups = 0;

/**
 * Narrows a list to one of two to four groups, side by side, in a toolbar:
 * <ui-segmented label="Show" [options]="shows" [(value)]="show" />. Its buttons are radio
 * buttons, so arrow keys move between them. Only for filtering: a form uses a select.
 */
@Component({
  selector: 'ui-segmented',
  template: `
    <fieldset class="segmented">
      <legend class="sr-only">{{ label() }}</legend>
      @for (option of options(); track option.value) {
        <label><input type="radio" [name]="name" [checked]="option.value === value()" (change)="value.set(option.value)" />{{ option.label }}</label>
      }
    </fieldset>
  `,
})
export class Segmented<T> {
  readonly label = input.required<string>();
  readonly options = input.required<readonly { value: T; label: string }[]>();
  readonly value = model.required<T>();
  protected readonly name = `choice-${++groups}`;
}

/** A search box over a list: <ui-search label="Search items" [(value)]="query" />. Escape clears it. */
@Component({
  selector: 'ui-search',
  imports: [Icon],
  template: `
    <div class="search">
      <ui-icon name="search" />
      <input type="search" [attr.aria-label]="label()" [placeholder]="placeholder()" [value]="value()" (input)="value.set(field.value)" (keydown.escape)="value.set('')" autocomplete="off" enterkeyhint="search" #field />
      @if (value()) {
        <button type="button" class="btn quiet icon clear" aria-label="Clear the search" (click)="value.set('')"><ui-icon name="close" /></button>
      }
    </div>
  `,
})
export class Search {
  readonly label = input.required<string>();
  readonly placeholder = input('Search');
  readonly value = model.required<string>();
}

/**
 * Steps through days, weeks or months, in a toolbar: ‹ the period › and a way back to the
 * current one. Its value is the period's first day: <ui-period unit="week" [(value)]="week" />.
 */
@Component({
  selector: 'ui-period',
  imports: [Icon],
  host: { class: 'period' },
  template: `
    <button type="button" class="btn quiet icon" [attr.aria-label]="'Previous ' + unit()" (click)="move(-1)"><ui-icon name="chevron-left" /></button>
    <span class="period-label" aria-live="polite">{{ text() }}</span>
    <button type="button" class="btn quiet icon" [attr.aria-label]="'Next ' + unit()" (click)="move(1)"><ui-icon name="chevron-right" /></button>
    @if (value() !== current()) {
      <button type="button" class="btn quiet" (click)="value.set(current())">{{ unit() === 'day' ? 'Today' : 'This ' + unit() }}</button>
    }
  `,
})
export class Period {
  readonly unit = input<'day' | 'week' | 'month'>('day');
  readonly value = model.required<string>();
  protected readonly current = computed(() => ({ day: today(), week: weekStart(today()), month: monthStart(today()) })[this.unit()]);
  protected readonly text = computed(() => {
    const v = this.value();
    if (this.unit() === 'day') return new DayPipe().transform(v);
    if (this.unit() === 'month') return new MonthPipe().transform(v);
    const [a, b] = [toDate(v), toDate(addDays(v, 6))];
    const short = (d: Date) => d.toLocaleDateString(undefined, { month: 'short', day: 'numeric' });
    return a.getMonth() === b.getMonth() ? `${short(a)} – ${b.getDate()}` : `${short(a)} – ${short(b)}`;
  });

  protected move(n: number) {
    const v = this.value();
    if (this.unit() === 'month') {
      const d = toDate(v);
      d.setMonth(d.getMonth() + n, 1);
      this.value.set(dayOf(d));
    } else {
      this.value.set(addDays(v, this.unit() === 'week' ? 7 * n : n));
    }
  }
}

/**
 * A count changed one at a time: − the count +. In a form, inside a ui-field, with
 * [formField]; in a row, each press is a write:
 * <ui-stepper label="Espresso beans" [value]="product.count" (valueChange)="setCount(product, $event)" />
 */
@Component({
  selector: 'ui-stepper',
  imports: [Icon],
  host: { class: 'stepper', role: 'group', '[attr.aria-label]': 'label() || null' },
  template: `
    <button type="button" class="btn quiet icon" aria-label="One fewer" [disabled]="min() !== undefined && (value() ?? 0) <= min()!" (click)="step(-1)"><ui-icon name="minus" /></button>
    <output class="num" aria-live="polite">{{ value() ?? 0 }}</output>
    <button type="button" class="btn quiet icon" aria-label="One more" [disabled]="max() !== undefined && (value() ?? 0) >= max()!" (click)="step(1)"><ui-icon name="plus" /></button>
  `,
})
export class Stepper {
  readonly value = model<number | null>(0);
  readonly label = input('');
  readonly min = input<number | undefined>(0);
  readonly max = input<number | undefined>(undefined);
  readonly touch = output();

  protected step(n: number) {
    this.value.set((this.value() ?? 0) + n);
    this.touch.emit();
  }
}

/**
 * Several of a few fixed choices, as checkboxes, inside a ui-field with [formField]; its value
 * is the chosen ones: <ui-choices [options]="days" [formField]="form.days" />.
 */
@Component({
  selector: 'ui-choices',
  host: { class: 'choices', role: 'group' },
  template: `
    @for (option of options(); track option) {
      <label class="chip"><input type="checkbox" [checked]="value().includes(option)" (change)="toggle(option)" (blur)="touch.emit()" />{{ option }}</label>
    }
  `,
})
export class Choices {
  readonly options = input.required<readonly string[]>();
  readonly value = model<string[]>([]);
  readonly touch = output();

  protected toggle(option: string) {
    this.value.set(this.value().includes(option) ? this.value().filter(o => o !== option) : this.options().filter(o => o === option || this.value().includes(o)));
  }
}

/** A person as their initials in a round tile: <ui-avatar [name]="person.name" />. */
@Component({
  selector: 'ui-avatar',
  host: { class: 'avatar', 'aria-hidden': 'true', '[class.small]': "size() === 'small'", '[class.large]': "size() === 'large'" },
  template: `{{ initials() }}`,
})
export class Avatar {
  readonly name = input.required<string>();
  readonly size = input<'small' | 'normal' | 'large'>('normal');
  protected readonly initials = computed(() => {
    const words = this.name().split('@')[0].split(/[\s._-]+/).filter(Boolean);
    const first = (w?: string) => (w ? Array.from(w)[0].toUpperCase() : '');
    return first(words[0]) + (words.length > 1 ? first(words.at(-1)) : '');
  });
}
