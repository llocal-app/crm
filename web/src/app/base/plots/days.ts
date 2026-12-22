import { Component, computed, inject, signal } from '@angular/core';
import { Api } from '../api';
import { Bucket } from '../reports/api';
import { fullDay, isoDay, monthName, num, toDate, today, weekStarts, weekdayLetter } from '../format';
import { Glyph } from '../marks/marks';
import { Plot, figure, has } from './plot';

const next = (month: string, by: number) => { const d = new Date(+month.slice(0, 4), +month.slice(5, 7) - 1 + by, 1); return isoDay(d).slice(0, 7); };

@Component({
  selector: 'app-days',
  imports: [Glyph],
  template: `
    @for (m of months(); track m.month) {
      <div class="days" role="group" [attr.aria-label]="m.name">
        <p>@if ($first) {<button type="button" [attr.aria-label]="t('common.before', 'The month before')" (click)="by.set(by() - 1)"><app-i m="back" [s]="14" [b]="true" /></button>}<b>{{ m.name }}</b>@if ($last) {<button type="button" [attr.aria-label]="t('common.after', 'The month after')" (click)="by.set(by() + 1)"><app-i m="go" [s]="14" [b]="true" /></button>}</p>
        <div class="days-g">
          @for (l of letters(); track $index) {<span class="wk" aria-hidden="true">{{ l }}</span>}
          @for (d of m.days; track d.day) {
            @if (d.row; as r) {<button type="button" [style.grid-column]="$first ? m.from : null" [class.now]="d.day === now" [class.deep]="d.heat > .95" [style.--heat]="d.heat" [attr.aria-label]="full(d.day) + ': ' + fig(r)" (click)="pick([{ value: r.value }], full(d.day), r)"><small>{{ $index + 1 }}</small><b>{{ fig(r) }}</b></button>}
            @else {<span [style.grid-column]="$first ? m.from : null" [class.now]="d.day === now"><small>{{ $index + 1 }}</small></span>}
          }
        </div>
      </div>
    }
  `,
})
export class Days extends Plot {
  private readonly api = inject(Api);
  protected readonly now = today();
  protected readonly full = fullDay;
  protected readonly by = signal(0);
  private readonly first = computed(() => weekStarts(this.api.cat()?.company.week_start) % 7);
  protected readonly letters = computed(() => [0, 1, 2, 3, 4, 5, 6].map(i => weekdayLetter((this.first() + i) % 7)));
  protected fig(r: Bucket) { return has(r, 0) ? this.say(figure(r, 0)) : num(r.count); }
  private value(r: Bucket) { return has(r, 0) ? figure(r, 0) : r.count; }

  protected readonly months = computed(() => {
    const rows = this.answer().rows.filter(r => r.value), of = new Map(rows.map(r => [String(r.value), r])), all = [...new Set(rows.map(r => String(r.value).slice(0, 7)))].sort();
    const here = this.now.slice(0, 7), open = all.includes(here) || !all.length ? here : all.find(m => m > here) ?? all[all.length - 1];
    const most = Math.max(1e-9, ...rows.map(r => this.value(r))), n = this.compact() || this.w() < 560 ? 1 : this.w() < 860 ? 2 : 3;
    return Array.from({ length: n }, (_, i) => next(open, this.by() + i)).map(month => {
      const d = toDate(month + '-01'), count = new Date(d.getFullYear(), d.getMonth() + 1, 0).getDate();
      return {
        month, name: `${monthName(d.getMonth() + 1, true)} ${d.getFullYear()}`, from: ((d.getDay() - this.first() + 7) % 7) + 1,
        days: Array.from({ length: count }, (_, i) => { const day = `${month}-${String(i + 1).padStart(2, '0')}`, row = of.get(day); return { day, row, heat: row ? Math.max(0.12, this.value(row) / most) : 0 }; }),
      };
    });
  });
}
