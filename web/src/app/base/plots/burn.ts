import { Component, computed } from '@angular/core';
import { ticks } from './paint';
import { Plot, TipBox, apart, daysAlong, endOf, figure, has, timeOf } from './plot';

@Component({
  selector: 'app-burn',
  imports: [TipBox],
  template: `
    @let g = drawn();
    <svg class="pl-svg" [attr.width]="w()" [attr.height]="h()" role="group" [attr.aria-label]="answer().values[0].label" (pointermove)="near($event)" (click)="press($event)">
      @for (o of g.off; track $index) {<rect class="off" [attr.x]="o.x" y="0" [attr.width]="o.w" [attr.height]="g.floor" />}
      @for (k of g.up; track k.at) {@if (!$first) {<line class="gl" [attr.x1]="g.left" [attr.x2]="w()" [attr.y1]="k.at" [attr.y2]="k.at" />}<text class="day up" [attr.x]="g.left - 8" [attr.y]="k.at + 4" text-anchor="end">{{ k.label }}</text>}
      <path class="under" [attr.d]="g.under" /><path class="floor" [attr.d]="'M' + g.left + ' ' + g.floor + 'H' + w()" />
      <path class="guide" [attr.d]="g.guide" /><path class="over" [attr.d]="g.line" />
      @for (m of g.marks; track $index) {<g class="mark" [class.late]="m.late"><path [attr.d]="'M' + m.x + ' 0V' + g.floor" />@if (!compact()) {<text [attr.x]="m.x + (m.before ? -6 : 6)" y="12" [attr.text-anchor]="m.before ? 'end' : 'start'">{{ m.label }}</text>}</g>}
      @for (c of g.changes; track $index) {<text class="step" [attr.x]="c.x + 6" [attr.y]="c.y - 6">{{ c.said }}</text>}
      @if (g.points[at()]; as p) {<line class="cross" [attr.x1]="p.mid" [attr.x2]="p.mid" y1="0" [attr.y2]="g.floor" /><circle class="on" [attr.cx]="p.mid" [attr.cy]="p.y" r="5" />}
      @if (g.last; as l) {<circle class="last" [attr.cx]="l.x" [attr.cy]="l.y" r="6" />}
      @for (d of g.days; track $index) {<text class="day" [attr.x]="d.x" [attr.y]="h() - 4" [attr.text-anchor]="d.anchor">{{ d.label }}</text>}
      @for (p of g.points; track $index) {@if (p.row.count) {<circle class="hit" tabindex="0" role="button" [attr.aria-label]="named(p.row, true) + ': ' + say(p.left)" [attr.cx]="p.mid" [attr.cy]="p.y" r="4" (keydown.enter)="pick([{ value: p.row.value }], named(p.row, true), p.row)" />}}
    </svg>
    @if (g.last; as l) {<p class="pl-now" [class.before]="l.before" [style.left.px]="l.x" [style.top.px]="l.top">@for (s of l.says; track $index) {<span [class.behind]="s.tone === 'late'">{{ s.text }}</span>}</p>}
    @if (g.named; as n) {<span class="pl-named" [style.left.px]="n.x" [style.top.px]="n.y">{{ answer().values[1].label }}</span>}
    @if (!g.named && !compact() && g.guide) {<p class="ch-keys" aria-hidden="true"><span><i class="line"></i>{{ answer().values[0].label }}</span><span><i class="usual"></i>{{ answer().values[1].label }}</span></p>}
    @if (tip(); as p) {<app-tip [of]="p" />}
  `,
})
export class Burn extends Plot {
  protected readonly drawn = computed(() => {
    const a = this.answer(), w = this.w(), floor = this.h() - 24, rows = a.rows.map(row => ({ row, at: endOf(row) })), marks = (a.marks ?? []).map(m => ({ m, at: endOf(m) }));
    const from = a.rows[0].on ? rows[0].at : timeOf(a.rows[0].value), to = Math.max(from + 1, ...[...rows, ...marks].map(r => r.at)), most = Math.max(1, ...a.rows.flatMap(r => [0, 1].filter(i => has(r, i)).map(i => figure(r, i)))) * 1.1;
    const high = this.compact() ? [] : ticks(most, a.values[0].kind).filter(v => v <= most).map(v => ({ v, label: this.say(v) })), left = high.length && Math.max(...high.map(k => k.label.length)) * 7 + 12;
    const x = (at: number) => left + ((w - left) * (at - from)) / (to - from), y = (v: number) => floor - (v / most) * (floor - 8);
    const points = rows.map((r, i) => ({ ...r, began: i ? rows[i - 1].at : from })).filter(r => has(r.row, 0)).map(({ row, at, began }) => ({ row, left: figure(row, 0), x0: x(began), x: x(at), mid: x((began + at) / 2), y: y(figure(row, 0)) }));
    const line = points.map((p, i) => `${i ? '' : `M${p.x0.toFixed(1)} ${p.y.toFixed(1)}`}V${p.y.toFixed(1)}H${p.x.toFixed(1)}`).join('');
    const guides = rows.filter(r => has(r.row, 1)).map(({ row, at }) => [x(at), y(figure(row, 1))]);
    const last = points.at(-1), mid = guides[Math.floor(guides.length * 0.72)];
    const says = a.says?.length ? a.says.slice(0, this.compact() ? 2 : 4) : last ? [{ text: `${this.say(last.left)} ${a.values[0].label.toLowerCase()}`, tone: '' }] : [];
    const wide = Math.max(0, ...says.map(s => s.text.length)) * 7.4 + 20, beside = !!last && last.x + wide > w;
    return {
      left, up: high.map(k => ({ at: y(k.v), label: k.label })), floor, points, line, under: last ? `${line}V${floor}H${points[0].x0}z` : '', guide: guides.map(([gx, gy], i) => `${i ? 'L' : 'M'}${gx.toFixed(1)} ${gy.toFixed(1)}`).join(''),
      off: (a.off ?? []).map(([f, u]) => [Math.max(left, x(timeOf(f))), Math.min(w, x(timeOf(u)))]).filter(([f, u]) => u > f).map(([f, u]) => ({ x: f, w: u - f })),
      changes: apart(points.filter(p => has(p.row, 2) && figure(p.row, 2)), p => p.x0, p => Math.abs(figure(p.row, 2)), this.compact() ? 3 : 12, last ? [last.x, ...(beside ? [last.x - wide / 2, last.x - wide] : [])] : []).map(p => ({ x: p.x0, y: p.y, said: (figure(p.row, 2) > 0 ? '+' : '−') + this.say(Math.abs(figure(p.row, 2))) })),
      marks: marks.filter(({ at }) => at >= from).map(({ m, at }) => ({ x: x(at), label: m.label, late: m.tone === 'late', before: x(at) > w - m.label.length * 7.4 - 12 })),
      last: last && { x: last.x, y: last.y, says, before: beside, top: beside ? Math.min(...points.filter(p => p.x > last.x - wide).map(p => p.y)) - 6 : last.y },
      named: mid && !this.compact() && last && mid[0] > last.x + wide ? { x: mid[0], y: mid[1] } : undefined,
      days: daysAlong(from, to, w - left).map(d => ({ ...d, x: left + d.at * (w - left) })),
    };
  });

  private day(e: MouseEvent) {
    const g = this.drawn(), px = e.clientX - (e.currentTarget as Element).getBoundingClientRect().left, i = g.points.findIndex(p => p.x >= px - 3);
    return i < 0 ? g.points.length - 1 : i;
  }
  protected near(e: PointerEvent) {
    const i = this.day(e), row = this.drawn().points[i]?.row;
    if (!row) return;
    this.at.set(i);
    this.hover(e, this.named(row, true), this.answer().values.flatMap((v, j) => (has(row, j) ? [{ label: v.label, value: this.say(figure(row, j), j, true) }] : [])));
  }
  protected press(e: MouseEvent) {
    const row = this.drawn().points[this.day(e)]?.row;
    if (row) this.pick([{ value: row.value }], this.named(row, true), row);
  }
}
