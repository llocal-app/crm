import { Component, computed } from '@angular/core';
import { Bucket } from '../reports/api';
import { ticks } from './paint';
import { Plot, TipBox, figure, has } from './plot';

const largest = 22;

@Component({
  selector: 'app-bubbles',
  imports: [TipBox],
  template: `
    @let g = drawn();
    <svg class="pl-svg" [attr.width]="w()" [attr.height]="h()" role="group" [attr.aria-label]="answer().noun[1]">
      @for (k of g.up; track k.at) {<line class="gl" [attr.x1]="g.left" [attr.x2]="w()" [attr.y1]="k.at" [attr.y2]="k.at" /><text class="day" [attr.x]="g.left - 8" [attr.y]="k.at + 4" text-anchor="end">{{ k.label }}</text>}
      @for (b of g.all; track $index) {
        <circle class="dot" [class.far]="b.row.tone === 'late'" tabindex="0" role="button" [attr.aria-label]="b.row.label + ': ' + b.says" [attr.cx]="b.x" [attr.cy]="b.y" [attr.r]="b.r" (click)="open(b.row)" (keydown.enter)="open(b.row)" (pointermove)="over($event, b.row)" />
      }
      @for (k of g.along; track k.at) {<text class="day" [attr.x]="k.at" [attr.y]="h() - 4" [attr.text-anchor]="$first ? 'start' : $last ? 'end' : 'middle'">{{ k.label }}</text>}
    </svg>
    <p class="ch-keys" aria-hidden="true"><span>→ {{ answer().values[0].label }}</span><span>↑ {{ answer().values[1].label }}</span><span><i class="dot"></i>{{ answer().values[2].label }}</span></p>
    @if (tip(); as p) {<app-tip [of]="p" />}
  `,
})
export class Bubbles extends Plot {
  protected readonly drawn = computed(() => {
    const a = this.answer(), rows = a.rows.filter(r => has(r, 0) && has(r, 1)), floor = this.h() - 24, most = (i: number) => Math.max(1, ...rows.map(r => figure(r, i)));
    const axis = (i: number, few: number) => ticks(most(i), 'number', few), across = axis(0, this.narrow() ? 3 : 6), high = axis(1, 2.4), said = high.map(v => this.say(v, 1)), left = Math.max(...said.map(s => s.length)) * 7 + 12;
    const x = (v: number) => left + largest + (v / across.at(-1)!) * (this.w() - left - 2 * largest), y = (v: number) => floor - largest / 2 - (v / high.at(-1)!) * (floor - largest * 1.5), heaviest = most(2);
    return {
      left, up: high.map((v, i) => ({ at: y(v), label: said[i] })), along: across.map(v => ({ at: x(v), label: this.say(v) })),
      // The large lie under the small, so none is out of reach.
      all: rows.map(row => ({ row, x: x(figure(row, 0)), y: y(figure(row, 1)), r: 4 + (largest - 4) * Math.sqrt(figure(row, 2) / heaviest), says: a.values.map((v, i) => `${v.label} ${this.say(figure(row, i), i, true)}`).join(', ') })).sort((p, q) => q.r - p.r),
    };
  });
  protected over(e: PointerEvent, r: Bucket) { this.hover(e, r.label, this.answer().values.map((v, i) => ({ label: v.label, value: this.say(figure(r, i), i, true) }))); }
  protected open(r: Bucket) { this.pick([{ value: r.value }], r.label, r); }
}
