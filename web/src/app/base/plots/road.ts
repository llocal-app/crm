import { Component, computed } from '@angular/core';
import { Bucket } from '../reports/api';
import { dayIn, daysTo, monthName, pct, until, wall } from '../format';
import { t } from '../i18n';
import { Glyph } from '../marks/marks';
import { Pop } from '../marks/pop';
import { Plot, has, figure, timeOf } from './plot';

@Component({
  selector: 'app-road',
  imports: [Glyph, Pop],
  template: `
    @let g = drawn();
    @if (narrow()) {
      <ol class="road-v">
        @for (m of g.marks; track $index) {
          @if (m.first) {<li class="now" aria-hidden="true"><span></span><i></i><b>{{ t('plot.today', 'Today') }}</b></li>}
          <li><button type="button" (click)="open(m.row)"><span>{{ m.day }}</span><i class="flag" [class]="m.state">@if (m.state === 'done') {<app-i m="done" [s]="12" [b]="true" />}</i><b>{{ m.row.label }}</b>@if (m.share != null) {<em>{{ m.share }}</em>}</button></li>
        }
      </ol>
    } @else {
      <div class="road" [style.height.px]="g.high">
        <i class="line" aria-hidden="true"></i><i class="gone" [style.width.%]="g.now" aria-hidden="true"></i>
        @for (m of g.months; track $index) {<span class="mon" [style.left.%]="m.x">{{ m.said }}</span>}
        @if (g.now > 0 && g.now < 100) {<span class="today" [style.left.%]="g.now">{{ t('plot.today', 'Today') }}</span>}
        @for (s of g.spots; track $index) {
          <div class="spot" [class.up]="s.up" [style.left.%]="s.x" [style.--lift.px]="s.lift">
            <span [class.start]="s.x < 12" [class.end]="s.x > 80">
              @for (m of s.marks.slice(0, s.marks.length > 2 ? 1 : 2); track $index) {<button type="button" [attr.aria-label]="m.row.label + ', ' + m.day" (click)="open(m.row)">{{ m.row.label }}</button>}
              <small>{{ s.marks[0].day }}@if (s.marks.length === 1 && s.marks[0].share != null) { · {{ s.marks[0].share }}} @else if (s.marks.length > 2) { · {{ t('chart.more', '{n, number} more', { n: s.marks.length - 1 }) }}}</small>
            </span>
            @if (s.marks.length === 1) {<button type="button" class="flag" [class]="s.marks[0].state" tabindex="-1" aria-hidden="true" (click)="open(s.marks[0].row)">@if (s.marks[0].state === 'done') {<app-i m="done" [s]="12" [b]="true" />}</button>}
            @else {
              <button type="button" class="flag many" #f aria-haspopup="menu" [attr.aria-label]="s.marks[0].day" (click)="all.toggle(f)">{{ s.marks.length }}</button>
              <app-pop #all role="menu">@for (m of s.marks; track $index) {<button type="button" role="menuitem" (click)="open(m.row)">{{ m.row.label }}<em class="k">{{ m.day }}</em></button>}</app-pop>
            }
          </div>
        }
      </div>
    }
  `,
})
export class Road extends Plot {
  private on(r: Bucket) { return r.on ?? (typeof r.values[0] === 'string' ? r.values[0] : undefined); }

  protected readonly drawn = computed(() => {
    const a = this.answer(), rows = a.rows.filter(r => this.on(r)).sort((p, q) => timeOf(this.on(p)) - timeOf(this.on(q))), w = this.w(), now = wall().getTime();
    const day = 86_400_000, ats = rows.map(r => timeOf(this.on(r))), low = Math.min(now, ...ats), high = Math.max(now, ...ats), pad = Math.max(3 * day, (high - low) * 0.06), from = low - pad, to = high + pad;
    const x = (at: number) => ((at - from) / (to - from)) * 100, ends = [[-1e9, -1e9], [-1e9, -1e9]], share = a.values.findIndex(v => v.kind === 'percent');
    let passed = false;
    const marks = rows.map((row, i) => {
      const at = ats[i], first = !passed && at > now, v = this.on(row)!, late = row.tone === 'late' || (!row.tone && daysTo(v) < 0 && a.kind);
      passed ||= first;
      return {
        row, x: x(at), first, state: ['done', 'good', 'won', 'solved', 'closed'].includes(row.tone ?? '') ? 'done' : late ? 'due' : 'ahead',
        day: dayIn(v) + (daysTo(v) > 1 && this.narrow() ? ` · ${until(v)}` : ''), share: share >= 0 && has(row, share) ? pct(figure(row, share) / 100) : null,
      };
    });
    const spots: { x: number; up: boolean; lift: number; marks: typeof marks }[] = [];
    for (const m of marks) {
      const near = spots.at(-1);
      if (near && ((m.x - near.x) / 100) * w < 26) { near.marks.push(m); continue; }
      const px = (m.x / 100) * w, half = Math.min(150, Math.max(m.row.label.length * 7.4, 70)) / 2 + 8, sides = [0, 1].flatMap(up => [0, 1].map(row => ({ up, row })));
      const spot = sides.find(s => px - half > ends[s.up][s.row]) ?? sides[spots.length % 4];
      ends[spot.up][spot.row] = px + half;
      spots.push({ x: m.x, up: !!spot.up, lift: spot.row * 52, marks: [m] });
    }
    const months = [];
    for (let d = new Date(new Date(from).getFullYear(), new Date(from).getMonth() + 1, 1), step = Math.max(1, Math.ceil((to - from) / (30 * day) / (w / 90))); d.getTime() < to; d = new Date(d.getFullYear(), d.getMonth() + step, 1)) months.push({ x: x(d.getTime()), said: monthName(d.getMonth() + 1) });
    return { marks, spots, months, now: x(now), high: spots.some(m => m.lift) ? 252 : 168 };
  });
  protected open(r: Bucket) { this.pick([{ value: r.value }], r.label || t('report.no_value', 'None'), r); }
}
