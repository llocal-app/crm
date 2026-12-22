import { Component, computed } from '@angular/core';
import { Bucket } from '../reports/api';
import { dayIn, daysTo, monthName, pct, until, wall } from '../format';
import { t } from '../i18n';
import { Glyph } from '../marks/marks';
import { Plot, has, figure, timeOf } from './plot';

@Component({
  selector: 'app-road',
  imports: [Glyph],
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
        @for (m of g.marks; track $index) {
          <button type="button" class="mark" [class.up]="m.up" [style.left.%]="m.x" [style.--lift.px]="m.lift" [attr.aria-label]="m.row.label + ', ' + m.day" (click)="open(m.row)">
            <span [style.text-align]="m.x > 80 ? 'end' : m.x < 12 ? 'start' : 'center'" [class.start]="m.x < 12" [class.end]="m.x > 80"><b>{{ m.row.label }}</b><small>{{ m.day }}@if (m.share != null) { · {{ m.share }}}</small></span>
            <i class="flag" [class]="m.state">@if (m.state === 'done') {<app-i m="done" [s]="12" [b]="true" />}</i>
          </button>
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
      const at = ats[i], px = (x(at) / 100) * w, half = Math.min(150, Math.max(row.label.length * 7.4, 70)) / 2 + 8, sides = [0, 1].flatMap(up => [0, 1].map(row => ({ up, row })));
      const spot = sides.find(s => px - half > ends[s.up][s.row]) ?? sides[i % 4], first = !passed && at > now;
      passed ||= first;
      ends[spot.up][spot.row] = px + half;
      const v = this.on(row)!, late = row.tone === 'late' || (!row.tone && daysTo(v) < 0 && a.kind), state = ['done', 'good', 'won', 'solved', 'closed'].includes(row.tone ?? '') ? 'done' : late ? 'due' : 'ahead';
      return { row, x: x(at), up: !!spot.up, lift: spot.row * 44, first, state, day: dayIn(v) + (daysTo(v) > 1 && this.narrow() ? ` · ${until(v)}` : ''), share: share >= 0 && has(row, share) ? pct(figure(row, share) / 100) : null };
    });
    const months = [];
    for (let d = new Date(new Date(from).getFullYear(), new Date(from).getMonth() + 1, 1), step = Math.max(1, Math.ceil((to - from) / (30 * day) / (w / 90))); d.getTime() < to; d = new Date(d.getFullYear(), d.getMonth() + step, 1)) months.push({ x: x(d.getTime()), said: monthName(d.getMonth() + 1) });
    return { marks, months, now: x(now), high: marks.some(m => m.lift) ? 244 : 156 };
  });
  protected open(r: Bucket) { this.pick([{ value: r.value }], r.label || t('report.no_value', 'None'), r); }
}
