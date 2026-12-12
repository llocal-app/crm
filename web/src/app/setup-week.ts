import { Component, model } from '@angular/core';
import { hourOf, weekdayName } from './crm/format';
import { Glyph } from './crm/marks';
import { t } from './i18n';
import { Hours } from './setup-api';

type Part = 'from' | 'to' | 'both';
const intl = Intl as unknown as { supportedValuesOf(k: string): string[] };

/** Every time zone by its city and the name people call it, under its part of the world, UTC first. */
export function zoneGroups(named: (zone: string) => string) {
  const by = new Map<string, { id: string; label: string }[]>([['UTC', [{ id: 'UTC', label: `UTC · ${named('UTC')}` }]]]);
  for (const id of intl.supportedValuesOf('timeZone')) {
    const region = id.split('/')[0];
    if (id !== 'UTC') by.set(region, [...(by.get(region) ?? []), { id, label: `${id.split('/').at(-1)!.replace(/_/g, ' ')} · ${named(id)}` }]);
  }
  return [...by].map(([region, zones]) => ({ region, zones }));
}

/**
 * A week of business hours to paint: a day a row from Monday, its hours a bar on the day's
 * track, moved by dragging the bar or either end, or by the arrow keys on an end; a closed day
 * pressed to open it, a day's switch to close it, and a day's hours given to every open day.
 *
 *   <app-week [(hours)]="week" />
 */
@Component({
  selector: 'app-week',
  imports: [Glyph],
  template: `
    <div class="wk">
      <p class="wk-axis" aria-hidden="true"><span></span><span class="wk-ticks">@for (h of [6, 12, 18]; track h) {<i [style.left.%]="h / 0.24">{{ clock(h * 60) }}</i>}</span></p>
      @for (d of order; track d) {
        <div class="wk-day" [class.off]="!day(d)">
          <input type="checkbox" role="switch" class="swi" [checked]="!!day(d)" [attr.aria-label]="t('week.open_day', '{day} is a working day', { day: long(d) })" (change)="toggle(d, $any($event.target).checked)" />
          <b>{{ short(d) }}</b>
          <span class="wk-track">
            @if (day(d); as h) {
              <span class="wk-bar" [style.left.%]="h.from_minute / 14.4" [style.width.%]="(h.to_minute - h.from_minute) / 14.4" (pointerdown)="grab($event, d, 'both')">
                <button type="button" class="wk-end" role="slider" [attr.aria-label]="t('week.opens', '{day} opens', { day: long(d) })" [attr.aria-valuenow]="h.from_minute" [attr.aria-valuetext]="clock(h.from_minute)" aria-valuemin="0" aria-valuemax="1440" (pointerdown)="grab($event, d, 'from')" (keydown)="nudge($event, d, 'from')"></button>
                <button type="button" class="wk-end to" role="slider" [attr.aria-label]="t('week.closes', '{day} closes', { day: long(d) })" [attr.aria-valuenow]="h.to_minute" [attr.aria-valuetext]="clock(h.to_minute)" aria-valuemin="0" aria-valuemax="1440" (pointerdown)="grab($event, d, 'to')" (keydown)="nudge($event, d, 'to')"></button>
              </span>
            } @else {
              <button type="button" class="wk-open" [attr.aria-label]="t('week.open', 'Open {day}', { day: long(d) })" (click)="toggle(d, true)"></button>
            }
          </span>
          <span class="wk-t">@if (day(d); as h) {{{ t('week.from_to', '{from} – {to}', { from: clock(h.from_minute), to: clock(h.to_minute) }) }}} @else {{{ t('week.closed', 'Closed') }}}</span>
          @if (day(d) && hours().length > 1) {<button type="button" class="btn quiet sm icon wk-copy" [attr.aria-label]="t('week.copy_from', 'The same hours on every working day as {day}', { day: long(d) })" [title]="t('week.copy', 'The same hours on every working day')" (click)="copyDay(d)"><crm-i m="copy" [s]="16" /></button>} @else {<span></span>}
        </div>
      }
    </div>
  `,
})
export class Week {
  readonly hours = model.required<Hours[]>();
  protected readonly t = t;
  protected readonly order = [1, 2, 3, 4, 5, 6, 0];
  protected readonly clock = hourOf;
  protected short(d: number) { return weekdayName(d); }
  protected long(d: number) { return weekdayName(d, true); }

  protected day(i: number): Hours | undefined { return this.hours().find(h => h.weekday === i); }
  protected toggle(i: number, on: boolean) {
    const rest = this.hours().filter(h => h.weekday !== i);
    this.hours.set(on ? [...rest, { weekday: i, from_minute: 540, to_minute: 1020 }].sort((a, b) => a.weekday - b.weekday) : rest);
  }
  /** A day's hours given to every other working day, in one press. */
  protected copyDay(i: number) {
    const h = this.day(i)!;
    this.hours.set(this.hours().map(x => ({ weekday: x.weekday, from_minute: h.from_minute, to_minute: h.to_minute })));
  }
  /** A day's hours, moved: an end by itself (never past the other, at least half an hour apart), or the whole bar. */
  private shift(i: number, part: Part, by: number, h = this.day(i)!) {
    const snap = (m: number) => Math.round(m / 15) * 15;
    let from = h.from_minute, to = h.to_minute;
    if (part === 'from') from = Math.max(0, Math.min(to - 30, snap(from + by)));
    else if (part === 'to') to = Math.min(1440, Math.max(from + 30, snap(to + by)));
    else {
      const d = Math.max(-from, Math.min(1440 - to, snap(by)));
      from += d;
      to += d;
    }
    this.hours.set(this.hours().map(x => (x.weekday === i ? { weekday: i, from_minute: from, to_minute: to } : x)));
  }
  protected grab(e: PointerEvent, i: number, part: Part) {
    e.stopPropagation();
    e.preventDefault();
    const el = e.currentTarget as HTMLElement, track = el.closest('.wk-track')!.getBoundingClientRect(), from = e.clientX, was = { ...this.day(i)! };
    el.setPointerCapture(e.pointerId);
    if (part !== 'both') el.focus();
    const drag = (m: PointerEvent) => this.shift(i, part, ((m.clientX - from) / track.width) * 1440, was);
    const drop = () => { el.removeEventListener('pointermove', drag); el.removeEventListener('pointerup', drop); el.removeEventListener('pointercancel', drop); };
    el.addEventListener('pointermove', drag);
    el.addEventListener('pointerup', drop);
    el.addEventListener('pointercancel', drop);
  }
  protected nudge(e: KeyboardEvent, i: number, part: Part) {
    const by = e.key === 'ArrowLeft' || e.key === 'ArrowDown' ? -1 : e.key === 'ArrowRight' || e.key === 'ArrowUp' ? 1 : 0;
    if (!by) return;
    e.preventDefault();
    this.shift(i, part, by * (e.shiftKey ? 60 : 15));
  }
}
