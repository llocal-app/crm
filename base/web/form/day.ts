import { Component, ElementRef, ViewEncapsulation, computed, effect, input, output, signal, viewChild } from '@angular/core';
import { dayIn, today } from '../format';
import { dayOf } from './typed-day';
import { Glyph } from '../marks/marks';
import { lang, t } from '../i18n';

const friday = () => new Intl.DateTimeFormat(lang(), { weekday: 'long' }).format(new Date(2026, 1, 6)).toLocaleLowerCase(lang());

@Component({
  selector: 'app-day',
  styleUrl: './day.css',
  encapsulation: ViewEncapsulation.None,
  imports: [Glyph],
  host: { class: 'day' },
  template: `
    <input #text type="text" [attr.id]="for() || null" [attr.aria-label]="label() || null" autocomplete="off" [placeholder]="hint()" [class.invalid]="invalid() || wrong()"
      [attr.aria-invalid]="invalid() || wrong() || null" (input)="wrong.set(false)" (keydown.enter)="$event.preventDefault(); commit(text.value, true)" (blur)="commit(text.value, false)" />
    <button type="button" class="day-b" tabindex="-1" [attr.aria-label]="t('day.pick', '{label, select, none {Pick a day} other {Pick {label}}}', { label: label() || 'none' })" (click)="open()"><app-i m="date" [s]="16" /></button>
    <input #p class="day-p" type="date" tabindex="-1" aria-hidden="true" [value]="value() ?? ''" (input)="p.value && pick(p.value)" (change)="p.value && p.value !== value() && pick(p.value)" />
    @if (wrong()) {<p class="field-error" role="alert"><app-i m="late" [s]="14" [b]="true" />{{ t('day.unread', 'Write a day, like {day}', { day: hint() }) }}</p>}
  `,
})
export class Day {
  protected readonly t = t;
  readonly value = input<string | null>(null);
  readonly for = input('');
  readonly label = input('');
  readonly invalid = input(false);
  /** A month or a quarter typed is meant to its last day. */
  readonly ends = input(false);
  readonly changed = output<string | null>();
  readonly done = output();
  protected readonly wrong = signal(false);
  protected readonly hint = () => t('day.hint', '{friday}, +3d or {day}', { friday: friday(), day: dayIn(today()) });
  protected readonly shown = computed(() => (this.value() ? dayIn(this.value()!) : ''));
  private readonly text = viewChild.required<ElementRef<HTMLInputElement>>('text');
  private readonly picker = viewChild.required<ElementRef<HTMLInputElement>>('p');

  constructor() {
    effect(() => {
      const shown = this.shown(), el = this.text().nativeElement;
      if (document.activeElement !== el) el.value = shown;
    });
  }

  protected commit(typed: string, enter: boolean) {
    const day = typed === this.shown() ? this.value() : dayOf(typed, this.ends());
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
