import { Component, computed } from '@angular/core';
import { Bucket, Cell, Key } from '../reports/api';
import { t } from '../i18n';
import { toned } from './paint';
import { Plot, TipBox } from './plot';

interface Bar { cell: Cell | null | undefined; v: number; column?: Key }

// Names too long for their room lose what they all begin with, but for its last word.
function apartOf(names: string[], room: number) {
  const words = names.map(n => n.split(' '));
  let same = 0;
  while (names.length > 1 && words.every(w => w.length > same + 1 && w[same] === words[0][same])) same++;
  return same > 1 && names.some(n => n.length > room) ? words.map(w => w.slice(same - 1).join(' ')) : names;
}

@Component({
  selector: 'app-pairs',
  imports: [TipBox],
  template: `
    @let g = drawn();
    <svg class="pl-svg" [class.on-card]="compact()" [attr.width]="w()" [attr.height]="h()" role="group" [attr.aria-label]="g.names.join(', ')">
      @if (g.usual; as u) {<path class="guide" [attr.d]="'M0 ' + u.y + 'H' + w()" />}
      @for (p of g.pairs; track $index) {
        <g (pointermove)="over($event, p.row, p.bars)">
          <rect class="slot" [attr.x]="p.x" y="0" [attr.width]="g.slot" [attr.height]="g.floor" />
          @for (b of p.bars; track $index) {
            <path class="bar" tabindex="0" role="button" [attr.aria-label]="p.name + ', ' + g.names[$index] + ': ' + say(b.v, g.figs[$index], true)" [attr.d]="b.d" [attr.fill]="g.colors[$index]" (click)="open(p.row, b, p.name)" (keydown.enter)="open(p.row, b, p.name)" />
            @if (g.wide || $index === 1 && (!g.tight || b.v === g.most)) {<text class="fig" [class.first]="$index === 0" [attr.x]="g.wide ? b.x + ($index ? -1 : 1) * g.half : b.x" [attr.y]="b.y - 6" [attr.text-anchor]="!g.wide ? 'middle' : $index ? 'start' : 'end'">{{ say(b.v, g.figs[$index]) }}</text>}
          }
          @if (p.said) {<text class="day" [attr.x]="p.x + g.slot / 2" [attr.y]="h() - 4" text-anchor="middle">{{ p.said }}</text>}
        </g>
      }
      <path class="floor" [attr.d]="'M0 ' + g.floor + 'H' + w()" />
    </svg>
    <p class="ch-keys" aria-hidden="true">@for (n of g.names; track $index) {<span><i [style.background]="g.colors[$index]"></i>{{ n }}</span>}@if (g.usual; as u) {<span><i class="usual"></i>{{ u.said }}</span>}</p>
    @if (tip(); as p) {<app-tip [of]="p" />}
  `,
})
export class Pairs extends Plot {
  protected readonly drawn = computed(() => {
    const a = this.answer(), two = a.columns?.length === 2 && a.values.length < 2, figs = two ? [0, 0] : [0, 1], floor = this.h() - 24, w = this.w();
    const names = two ? a.columns!.map(c => this.reports.group(c, a.across)) : a.values.slice(0, 2).map(v => v.label);
    const colors = two ? a.columns!.map((c, i) => toned(c.tone, toned(i ? '' : 'plan', 'var(--accent-mark)'))) : a.values.slice(0, 2).map((v, i) => toned(v.tone, toned(i ? '' : 'plan', 'var(--accent-mark)')));
    const of = (r: Bucket): Bar[] => figs.map((f, i) => { const cell = two ? r.cells?.[i] : r, v = a.values.length ? cell?.values[f] : cell?.count; return { cell, v: typeof v === 'number' ? v : 0, column: two ? a.columns![i] : undefined }; });
    const all = a.rows.map(row => ({ row, bars: of(row) })), usual = a.usual;
    const most = Math.max(1e-9, ...all.flatMap(p => p.bars.map(b => b.v)), typeof usual === 'number' ? usual : 0), y = (v: number) => floor - (v / most) * (floor - 24);
    const slot = w / Math.max(1, all.length), bw = Math.min(34, slot * 0.34), every = Math.ceil(54 / slot);
    const tails = apartOf(all.map(p => this.named(p.row)), Math.floor((slot * every) / 7));
    const bar = (x: number, v: number) => { const top = y(v), r = Math.min(4, bw / 2, floor - top); return `M${x} ${floor}V${top + r}q0 ${-r} ${r} ${-r}h${bw - 2 * r}q${r} 0 ${r} ${r}V${floor}z`; };
    return {
      floor, slot, names, colors, figs, most, tight: Math.max(...all.map(p => this.say(p.bars[1]?.v ?? 0, figs[1]).length)) * 7 + 6 > slot, wide: slot > 110, half: bw / 2,
      pairs: all.map(({ row, bars }, i) => {
        const x = slot * i, mid = x + slot / 2, name = this.named(row), short = tails[i];
        return { row, x, name, said: i % every === 0 ? (short.length * 7 > slot * every ? short.slice(0, Math.max(3, Math.floor((slot * every) / 7) - 1)) + '…' : short) : '', bars: bars.map((b, j) => ({ ...b, x: mid + (j ? 1 : -1) * (bw / 2 + 1), y: y(b.v), d: bar(j ? mid + 1 : mid - 1 - bw, b.v) })) };
      }),
      usual: typeof usual === 'number' ? { y: y(usual), said: t('plot.average', '{figure} on average', { figure: this.say(usual) }) } : undefined,
    };
  });

  protected over(e: PointerEvent, row: Bucket, bars: Bar[]) {
    const g = this.drawn();
    this.hover(e, this.named(row, true), bars.map((b, i) => ({ color: g.colors[i], label: g.names[i], value: this.say(b.v, g.figs[i], true) })));
  }
  protected open(row: Bucket, b: Bar, name: string) {
    this.pick(b.column ? [{ value: row.value }, null, { value: b.column.value }] : [{ value: row.value }], b.column ? `${name} · ${this.reports.group(b.column, this.answer().across)}` : name, b.cell);
  }
}
