import { Component, ElementRef, ViewEncapsulation, computed, effect, input, output, signal, viewChild } from '@angular/core';
import { dayIn, dayOf, today } from '../format';
import { Glyph } from '../marks/marks';
import { t } from '../i18n';

/**
 * A day to fill in, written as the product writes one ("Dec 6"): typed ("dec 6", "12/6",
 * "tomorrow") or picked from the calendar behind its glyph. A typed day counts on Enter or
 * on leaving the field, a picked one at once; nothing is sent while typing.
 */
@Component({
  selector: 'app-day',
  styleUrl: './day.css',
  encapsulation: ViewEncapsulation.None,
  imports: [Glyph],
  host: { class: 'day' },
  template: `
    <input #t type="text" [attr.id]="for() || null" [attr.aria-label]="label() || null" autocomplete="off" [placeholder]="hint()" [class.invalid]="invalid() || wrong()"
      [attr.aria-invalid]="invalid() || wrong() || null" (input)="wrong.set(false)" (keydown.enter)="$event.preventDefault(); commit(t.value, true)" (blur)="commit(t.value, false)" />
    <button type="button" class="day-b" tabindex="-1" [attr.aria-label]="'Pick ' + (label() || 'a day')" (click)="open()"><app-i m="date" [s]="16" /></button>
    <input #p class="day-p" type="date" tabindex="-1" aria-hidden="true" [value]="value() ?? ''" (input)="p.value && pick(p.value)" (change)="p.value && p.value !== value() && pick(p.value)" />
  `,
})
export class Day {
  readonly value = input<string | null>(null);
  readonly for = input('');
  readonly label = input('');
  readonly invalid = input(false);
  /** The day, once it counts: as "2026-12-06", or null when emptied. */
  readonly changed = output<string | null>();
  /** Chosen: Enter, or a pick from the calendar. */
  readonly done = output();
  protected readonly wrong = signal(false);
  /** What a day typed looks like, said as a hint and never as a day: an empty field must not read as one filled in. */
  protected readonly hint = () => t('day.hint', 'A day, like {day}', { day: dayIn(today()) });
  protected readonly shown = computed(() => (this.value() ? dayIn(this.value()!) : ''));
  private readonly text = viewChild.required<ElementRef<HTMLInputElement>>('t');
  private readonly picker = viewChild.required<ElementRef<HTMLInputElement>>('p');

  constructor() {
    // What is being typed is never written over: the day is shown again only in a field left alone.
    effect(() => {
      const shown = this.shown(), el = this.text().nativeElement;
      if (document.activeElement !== el) el.value = shown;
    });
  }

  protected commit(typed: string, enter: boolean) {
    const day = dayOf(typed);
    if (day === undefined) return this.wrong.set(true);
    if (day !== this.value()) this.changed.emit(day);
    this.text().nativeElement.value = day ? dayIn(day) : '';
    if (enter) this.done.emit();
  }

  protected open() { this.picker().nativeElement.showPicker(); }

  protected pick(day: string) {
    this.wrong.set(false);
    this.text().nativeElement.value = dayIn(day);
    this.changed.emit(day);
    this.done.emit();
  }
}
