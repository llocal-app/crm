import { Component, computed } from '@angular/core';
import { Cell } from '../reports/api';
import { paint } from './paint';
import { Plot, TipBox, daysAlong, timeOf } from './plot';

@Component({
  selector: 'app-bands',
  imports: [TipBox],
  template: `
    @let g = drawn();
    <svg class="pl-svg" [attr.width]="w()" [attr.height]="h()" role="group" [attr.aria-label]="answer().across?.label ?? ''" (pointermove)="near($event)">
      @for (b of g.bands; track $index) {<path class="band" [attr.d]="b.d" [attr.fill]="b.color" (click)="press($event, b.column)" />}
      <path class="floor" [attr.d]="'M0 ' + g.floor + 'H' + g.room" />
      @if (g.xs[at()]; as x) {<line class="cross" [attr.x1]="x" [attr.x2]="x" y1="0" [attr.y2]="g.floor" />}
      @for (b of g.bands; track $index) {@if (b.said) {<text class="name" [attr.x]="g.room + 8" [attr.y]="b.said.y">{{ b.said.text }}</text>}}
      @for (d of g.days; track $index) {<text class="day" [attr.x]="d.x" [attr.y]="h() - 4" [attr.text-anchor]="d.anchor">{{ d.label }}</text>}
      @for (b of g.bands; track $index) {<circle class="hit" tabindex="0" role="button" [attr.aria-label]="b.label + ': ' + b.now" [attr.cx]="g.room - 6" [attr.cy]="b.middle" r="4" (keydown.enter)="open(answer().rows.length - 1, b.column)" />}
    </svg>
    @if (!g.all) {<p class="ch-keys" aria-hidden="true">@for (b of g.bands; track $index) {<span><i [style.background]="b.color"></i>{{ b.label }}</span>}</p>}
    @if (tip(); as p) {<app-tip [of]="p" />}
  `,
})
export class Bands extends Plot {
  private num(c: Cell | null | undefined) { return c ? (typeof c.values[0] === 'number' ? c.values[0] : c.count) : 0; }

  protected readonly drawn = computed(() => {
    const a = this.answer(), rows = a.rows, keys = a.columns ?? [], colors = paint(keys, true, ''), floor = this.h() - 24;
    const labels = keys.map(k => this.reports.group(k, a.across)), side = this.narrow() ? 0 : Math.min(150, Math.max(...labels.map(l => l.length), 4) * 7.2 + 44), room = this.w() - side;
    const at = rows.map(r => timeOf(String(r.value).length === 7 ? r.value + '-01' : r.value)), from = at[0], to = Math.max(from + 1, at[at.length - 1]);
    const xs = at.map(v => (room * (v - from)) / (to - from)), most = Math.max(1, ...rows.map(r => keys.reduce((s, _, i) => s + this.num(r.cells?.[i]), 0))) * 1.04;
    const base = rows.map(() => 0), y = (v: number) => floor - (v / most) * (floor - 6);
    let below = Infinity;
    const bands = keys.map((_, i) => keys.length - 1 - i).map(column => {
      const low = [...base], line = (vs: number[], back = false) => { const ps = vs.map((v, i) => `${xs[i].toFixed(1)} ${y(v).toFixed(1)}`); return (back ? ps.reverse() : ps).join('L'); };
      rows.forEach((r, i) => (base[i] += this.num(r.cells?.[column])));
      const end = rows.length - 1, now = base[end] - low[end], middle = y((base[end] + low[end]) / 2), textY = Math.min(middle + 4, below - 15);
      const said = side && now > 0 && textY > 10 ? { y: (below = textY), text: `${this.say(now)} ${labels[column]}` } : undefined;
      return { column, color: colors[column], label: labels[column], now: this.say(now), middle, said, d: `M${line([...base])}L${line(low, true)}z` };
    });
    return { bands, floor, room, xs, all: bands.every(b => b.said || b.now === '0'), days: daysAlong(from, to, room).map(d => ({ x: d.at * room, label: d.label, anchor: d.at === 0 ? 'start' : d.at > 0.96 ? 'end' : 'middle' })) };
  });

  protected near(e: PointerEvent) {
    const g = this.drawn(), i = this.nearest(e, g.xs), row = this.answer().rows[i];
    this.at.set(i);
    this.hover(e, this.named(row, true), [...g.bands].reverse().map(b => ({ color: b.color, label: b.label, value: this.say(this.num(row.cells?.[b.column]), 0, true) })));
  }
  protected press(e: MouseEvent, column: number) {
    const px = e.clientX - this.host.getBoundingClientRect().left, xs = this.drawn().xs;
    this.open(xs.reduce((best, x, i) => (Math.abs(x - px) < Math.abs(xs[best] - px) ? i : best), 0), column);
  }
  protected open(i: number, column: number) {
    const a = this.answer(), row = a.rows[i], key = a.columns![column];
    this.pick([{ value: row.value }, null, { value: key.value }], `${this.named(row, true)} · ${this.reports.group(key, a.across)}`, row.cells?.[column]);
  }
}
