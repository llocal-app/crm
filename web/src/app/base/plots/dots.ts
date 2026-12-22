import { Component, computed } from '@angular/core';
import { Bucket } from '../reports/api';
import { t } from '../i18n';
import { ticks } from './paint';
import { Plot, TipBox, daysAlong, figure, has, timeOf } from './plot';

@Component({
  selector: 'app-dots',
  imports: [TipBox],
  template: `
    @let g = drawn();
    <svg class="pl-svg" [attr.width]="w()" [attr.height]="h()" role="group" [attr.aria-label]="answer().values[0].label">
      @for (k of g.ticks; track k.y) {<line class="gl" [attr.x1]="g.left" [attr.x2]="w()" [attr.y1]="k.y" [attr.y2]="k.y" /><text class="day" [attr.x]="g.left - 8" [attr.y]="k.y + 4" text-anchor="end">{{ k.label }}</text>}
      <path class="spread" [attr.d]="g.spread" /><path class="over" [attr.d]="g.line" />
      @for (d of g.dots; track $index) {
        <circle class="dot" [class.far]="d.row.tone === 'late'" tabindex="0" role="button" [attr.aria-label]="d.row.label + ': ' + say(d.v, 0, true)" [attr.cx]="d.x" [attr.cy]="d.y" [attr.r]="d.row.tone === 'late' ? 5.5 : 4.5"
          (click)="open(d.row)" (keydown.enter)="open(d.row)" (pointermove)="over($event, d.row)" />
      }
      @if (g.usual; as u) {<text class="name" [attr.x]="w()" [attr.y]="u.y" text-anchor="end">{{ u.said }}</text>}
      @for (d of g.days; track $index) {<text class="day" [attr.x]="d.x" [attr.y]="h() - 4" [attr.text-anchor]="d.anchor">{{ d.label }}</text>}
    </svg>
    <p class="ch-keys" aria-hidden="true"><span><i class="dot"></i>{{ answer().noun[0] }}</span><span><i class="line"></i>{{ answer().values[1]?.label }}</span>@if (g.late) {<span><i class="dot far"></i>{{ t('plot.unusual', 'Unusually long') }}</span>}</p>
    @if (tip(); as p) {<app-tip [of]="p" />}
  `,
})
export class Dots extends Plot {
  protected readonly drawn = computed(() => {
    const a = this.answer(), rows = a.rows.filter(r => has(r, 0)), h = this.h(), floor = h - 24, w = this.w();
    const tk = ticks(Math.max(1e-9, ...rows.map(r => figure(r, 0))), a.values[0].kind, 2.4), top = tk[tk.length - 1], said = tk.map(v => (v ? this.say(v) : '0'));
    const left = Math.max(...said.map(s => s.length)) * 7 + 12, at = (r: Bucket) => timeOf(r.on ?? r.value), from = Math.min(...rows.map(at)), to = Math.max(from + 1, ...rows.map(at));
    const x = (r: Bucket) => left + 6 + ((w - left - 12) * (at(r) - from)) / (to - from), y = (v: number) => floor - (Math.min(v, top) / top) * (floor - 10);
    const along = rows.filter(r => has(r, 1)).sort((p, q) => at(p) - at(q)), path = (i: number, of = along) => of.map((r, n) => `${n ? 'L' : ''}${x(r).toFixed(1)} ${y(Math.max(0, figure(r, i))).toFixed(1)}`).join('');
    const end = along.at(-1);
    return {
      left, late: rows.some(r => r.tone === 'late'), ticks: tk.map((v, i) => ({ y: y(v), label: said[i] })), line: end ? 'M' + path(1) : '',
      spread: end && has(end, 2) && has(end, 3) ? `M${path(3)}L${path(2, [...along].reverse())}z` : '',
      dots: [...rows].sort((p, q) => +(p.tone === 'late') - +(q.tone === 'late')).map(row => ({ row, v: figure(row, 0), x: x(row), y: y(figure(row, 0)) })),
      usual: end && { y: y(figure(end, 1)) - 8, said: t('plot.usually', 'usually {figure}', { figure: this.say(figure(end, 1)) }) },
      days: daysAlong(from, to, w - left).map(d => ({ x: left + 6 + d.at * (w - left - 12), label: d.label, anchor: d.at === 0 ? 'start' : d.at > 0.94 ? 'end' : 'middle' })),
    };
  });
  protected over(e: PointerEvent, r: Bucket) { this.hover(e, r.label, this.answer().values.flatMap((v, i) => (has(r, i) ? [{ label: v.label, value: this.say(figure(r, i), i, true) }] : []))); }
  protected open(r: Bucket) { this.pick([{ value: r.value }], r.label, r); }
}
