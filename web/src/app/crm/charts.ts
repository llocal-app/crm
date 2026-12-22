import { Component, ElementRef, ViewEncapsulation, afterRenderEffect, computed, inject, input, output, signal } from '@angular/core';
import { Api } from '../api';
import { Answer, At, Cell, ChartKind, Key, ReportsApi, hundred, ringable, unadded, unfinished } from '../reports-api';
import { monthName, num, plural, toDate } from './format';
import { Delta, Glyph, Late } from './marks';
import { againstPace } from './pace';
import { t } from '../i18n';

/** What was pressed on a chart: the group, or the cell of a group and a column, and its figures. */
export interface Picked { at: At[]; label: string; cell: Cell }

interface Part { label: string; value: number; color: string; cell: Cell; at: At[]; tone?: string }
/** none: its figure has nothing to be worked from (an average of no records); partial: its stretch of days is not over. */
interface Mark { label: string; value: number; color: string; cell: Cell; at: At[]; parts: Part[]; second?: string; none: boolean; partial: boolean; tone?: string }
interface Series { label: string; color: string }
interface Tip { x: number; y: number; title: string; lines: { color?: string; label: string; value: string }[] }

/** What a group's meaning is drawn in: a stage's category or a picklist value's. Anything else is the data's one blue. */
const tones: Record<string, string> = {
  won: 'var(--chart-good)', solved: 'var(--chart-good)', lost: 'var(--chart-mute)', closed: '#cdd1d9', pending: 'var(--chart-warn)',
  on_hold: 'var(--chart-mute)', new: 'var(--accent-fill)', open: 'var(--chart-new)', good: 'var(--chart-good)', bad: 'var(--chart-mute)',
};
const blue = 'var(--accent-fill)', mute = 'var(--chart-mute)';
/** A status that is open is pale beside New; a path's open stages are the data itself. */
const toneOf = (k: Key, statuses: boolean) => (k.tone === 'open' && !statuses ? '' : (k.tone ?? ''));
/**
 * Several series with no meaning of their own: one blue from light to deep, in their order. The
 * lightest is 3:1 on white and, for up to four parts, each is 1.65:1 or more from its neighbour,
 * so Low, Normal, High and Urgent are told apart without counting off the legend.
 */
const ramp = (n: number, i: number) => (n < 2 ? blue : `oklch(from var(--accent-fill) ${(0.67 - (0.4 * i) / (n - 1)).toFixed(3)} c h)`);

function paint(keys: Key[], series: boolean, tone: string): string[] {
  if (tone === 'late') return keys.map(() => 'var(--bad)');
  const statuses = keys.some(k => k.tone === 'new' || k.tone === 'pending' || k.tone === 'solved');
  const plain = keys.filter(k => k.value != null && !tones[toneOf(k, statuses)]).length;
  let at = 0;
  return keys.map(k => (k.value == null ? mute : tones[toneOf(k, statuses)] ?? (series ? ramp(plain, at++) : blue)));
}

/** Round ticks from nothing to just over the most: three or four of them. A length of time steps in minutes, hours and days. */
function ticks(most: number, kind: string): number[] {
  if (most <= 0) return [0, 1];
  const want = most / 3.2;
  let step = 10 ** Math.floor(Math.log10(want));
  step = [1, 2, 2.5, 5, 10].map(m => m * step).find(s => s >= want) ?? step * 10;
  if (kind === 'duration') step = [1, 5, 10, 15, 30, 60, 120, 240, 480, 720, 1440, 2880, 4320, 10080, 20160, 43200].find(s => s >= want) ?? step;
  if (kind === 'number' && step < 1) step = 1;
  const out = [];
  for (let v = 0; v < most + step * 0.999; v += step) out.push(v);
  return out;
}

/** The highest and lowest a run of segments stands between two xs, where it passes there at all. */
function reach(line: number[][], from: number, to: number): [number, number] | undefined {
  let lo = Infinity, hi = -Infinity;
  for (let i = 1; i < line.length; i++) {
    const [ax, ay] = line[i - 1], [bx, by] = line[i];
    for (const x of [Math.max(from, ax), Math.min(to, bx)]) {
      if (x < ax || x > bx || x < from || x > to) continue;
      const at = bx === ax ? ay : ay + ((by - ay) * (x - ax)) / (bx - ax);
      lo = Math.min(lo, at);
      hi = Math.max(hi, at);
    }
  }
  return lo <= hi ? [lo, hi] : undefined;
}

/**
 * Where words about a point stand: after it, before it, above it, below it, then above or below
 * all the line passes there; the first place that keeps clear of every line and other words and
 * stays in the plot. Where the whole sentence fits nowhere near the point, its short form is tried.
 */
function beside(p: number[], says: [string, number][], lines: number[][][], words: number[][], [x0, x1, y0, y1]: number[]) {
  const [px, py] = p;
  for (const [said, wide] of says) {
    const lefts = lines.map(l => reach(l, px - 8 - wide, px - 8)).filter(r => !!r);
    const lo = Math.min(py, ...lefts.map(r => r[0])), hi = Math.max(py, ...lefts.map(r => r[1]));
    const near: [string, number, number][] = [['start', px + 10, py + 4], ['end', px - 10, py + 4], ['end', px - 8, py - 10], ['end', px - 8, py + 20]];
    const far: [string, number, number][] = [['end', px - 8, lo - 10], ['end', px - 8, hi + 18]];
    const clear = ([anchor, x, y]: [string, number, number]) => {
      const [a, b] = anchor === 'start' ? [x, x + wide] : [x - wide, x];
      return a >= x0 && b <= x1 && y - 11 >= y0 && y + 3 <= y1 && lines.every(l => { const r = reach(l, a, b); return !r || r[1] < y - 15 || r[0] > y + 7; }) && words.every(([c, d, e, f]) => d < a || c > b || f < y - 11 || e > y + 3);
    };
    const spot = near.find(clear) ?? (said === says[says.length - 1][0] ? far.find(clear) : undefined);
    if (spot) return { anchor: spot[0], x: spot[1], y: spot[2], said };
  }
  return { anchor: 'end', x: px - 8, y: py - 10, said: says[0][0] };
}

let pen: CanvasRenderingContext2D | undefined;

/**
 * A report's answer, drawn: one number, bars, stacked bars (columns over days), a line, a
 * ring, a funnel. Labels stand on the marks where they fit; colour is a group's meaning or
 * the data's one blue. Hovering shows a figure, pressing a mark gives it to (picked), and
 * the same figures are a table for a screen reader.
 *
 *   <crm-chart [answer]="a" kind="bars" (picked)="open($event)" />
 */
@Component({
  selector: 'crm-chart',
  imports: [Delta, Glyph, Late],
  encapsulation: ViewEncapsulation.None,
  host: { class: 'ch', '[class.sm]': 'compact()', '(pointerleave)': 'tip.set(undefined); at.set(0)' },
  template: `
    @let a = answer();
    @let m = model();
    @switch (drawn()) {
      @case ('number') {
        <div class="ch-num" [class.bad]="tone() === 'late' && m.total > 0">
          <button type="button" class="ch-fig" [disabled]="!a.count" [attr.aria-label]="m.name + ': ' + say(m.total)" (click)="pick([], m.name, a.totals!)">
            @if (tone() === 'late' && m.total > 0) {<crm-late>{{ reports.headline(a, figure()) }}</crm-late>} @else {{{ reports.headline(a, figure()) }}}
          </button>
          @if (target(); as t) {
            <span class="meta">of {{ say(t, true) }}</span>
          } @else if (m.marks.length && m.marks.length <= 4) {
            <span class="ch-split">@for (k of m.marks; track $index) {<button type="button" (click)="pick(k.at, k.label, k.cell)"><b>{{ say(k.value) }}</b> {{ k.label }}</button>}</span>
          }
        </div>
      }
      @case ('bars') {
        @if (m.seconds) {<p class="ch-sh" aria-hidden="true">{{ a.values[1].label }}</p>}
        <ul class="ch-rows" [class.two]="m.seconds">
          @for (k of shown(); track $index) {
            <li>
              <button type="button" class="ch-row" [attr.aria-label]="k.label + ': ' + say(k.value) + ', ' + noun(k.cell.count)" (click)="pick(k.at, k.label, k.cell)" (pointermove)="hover($event, k.label, [{ label: m.name, value: avg(k.cell, say(k.value, true)) }, { label: nouns(), value: count(k.cell.count) }])">
                <span class="ch-l" [class.nil]="k.label === 'None'">{{ k.label }}</span>
                <svg class="ch-b" aria-hidden="true"><rect [attr.width]="pct(k.value, m.most)" height="100%" rx="4" [attr.fill]="k.color" /></svg>
                <b class="ch-v">{{ k.none ? '–' : say(k.value) }}</b>
                @if (m.seconds) {<span class="ch-s">{{ k.second }}</span>}
              </button>
            </li>
          }
        </ul>
        @if (m.marks.length > shown().length) {<button type="button" class="ch-more" (click)="all.set(true)">{{ m.marks.length - shown().length }} more<crm-i m="opens" [s]="14" [b]="true" /></button>}
      }
      @case ('funnel') {
        <ol class="ch-rows ch-funnel two">
          @for (f of steps(); track $index) {
            <li>
              <button type="button" class="ch-row" [attr.aria-label]="f.mark.label + ': ' + say(f.reached) + ' reached it'" (click)="pick(f.mark.at, f.mark.label, f.mark.cell)"
                (pointermove)="hover($event, f.mark.label, [{ label: 'Reached', value: say(f.reached, true) }])">
                <span class="ch-l">{{ f.mark.label }}</span>
                <svg class="ch-b" aria-hidden="true"><rect [attr.x]="pct(steps()[0].reached - f.reached, steps()[0].reached * 2)" [attr.width]="pct(f.reached, steps()[0].reached)" height="100%" rx="4" [attr.fill]="f.mark.color" /></svg>
                <b class="ch-v">{{ say(f.reached) }}</b>
                <span class="ch-s ch-conv" title="Of those that reached the stage before">@if (!$first) {<crm-i m="then" [s]="12" [b]="true" />{{ share(f.reached, steps()[$index - 1].reached) }}}</span>
              </button>
            </li>
          }
        </ol>
      }
      @case ('stacked') {
        <ul class="ch-rows">
          @for (k of shown(); track $index) {
            @if (rested() && done(k)) {
              <li class="ch-row ch-rest" [class.first]="!done(shown()[$index - 1])">
                <span class="ch-l">{{ k.label }}</span><span class="ch-b"></span>
                <button type="button" class="ch-v" [attr.aria-label]="k.label" (click)="pick(k.at, k.label, k.cell)">{{ say(k.value) }}</button>
              </li>
            } @else {
            <li class="ch-row">
              <span class="ch-l" [class.nil]="k.label === 'None'">{{ k.label }}</span>
              <svg class="ch-b" role="group" [attr.aria-label]="k.label">
                @for (p of spread(k, rested() ? openMost() : m.most); track $index) {
                  <rect class="ch-p" tabindex="0" role="button" [attr.aria-label]="k.label + ', ' + p.part.label + ': ' + say(p.part.value)" [attr.x]="p.x + '%'" [attr.width]="p.w + '%'" height="100%" [attr.fill]="p.part.color"
                    (click)="pick(p.part.at, k.label + ' · ' + p.part.label, p.part.cell)" (keydown.enter)="pick(p.part.at, k.label + ' · ' + p.part.label, p.part.cell)"
                    (pointermove)="hover($event, k.label, [{ color: p.part.color, label: p.part.label, value: say(p.part.value, true) }, { label: nouns(), value: count(p.part.cell.count) }])" />
                }
              </svg>
              <button type="button" class="ch-v" [attr.aria-label]="k.label" (click)="pick(k.at, k.label, k.cell)">{{ apart() ? '' : say(k.value) }}</button>
            </li>
            }
          }
        </ul>
        @if (m.marks.length > shown().length) {<button type="button" class="ch-more" (click)="all.set(true)">{{ m.marks.length - shown().length }} more<crm-i m="opens" [s]="14" [b]="true" /></button>}
        <p class="ch-keys" aria-hidden="true">@for (s of m.legend; track $index) {<span><i [style.background]="s.color"></i>{{ s.label }}</span>}</p>
      }
      @case ('columns') {
        @let g = plot();
        <svg class="ch-plot" [attr.width]="g.w" [attr.height]="g.h" role="group" [attr.aria-label]="m.name">
          @for (t of g.ticks; track t.y) {<line [attr.class]="$first ? 'ax' : 'gl'" [attr.x1]="g.left" [attr.x2]="g.w - g.right" [attr.y1]="t.y" [attr.y2]="t.y" /><text class="yt" [attr.x]="g.left - 8" [attr.y]="t.y + 4" text-anchor="end">{{ t.label }}</text>}
          @for (c of g.columns; track $index) {
            @for (p of c.parts; track $index) {
              <rect class="ch-p" [class.ch-sofar]="c.mark.partial" [attr.stroke]="c.mark.partial ? p.part.color : null" tabindex="0" role="button" [attr.aria-label]="c.mark.label + ', ' + p.part.label + ': ' + say(p.part.value)" [attr.x]="c.x" [attr.y]="p.y" [attr.width]="c.w" [attr.height]="p.h" [attr.fill]="p.part.color"
                (click)="pick(p.part.at, c.mark.label + ' · ' + p.part.label, p.part.cell)" (keydown.enter)="pick(p.part.at, c.mark.label + ' · ' + p.part.label, p.part.cell)" (pointermove)="hover($event, c.mark.label, tipOf(c.mark))" />
            }
            @if (c.said) {<text class="xt" [attr.x]="c.x + c.w / 2" [attr.y]="g.h - 4" text-anchor="middle">{{ c.text }}</text>}
            @if (c.note; as n) {<text class="pjt" [attr.x]="n.x" [attr.y]="n.y" text-anchor="middle">{{ n.said }}</text>}
            @if (c.top && !(c.mark.partial && c.won != null) && !apart()) {<text class="vt" [attr.x]="c.x + c.w / 2" [attr.y]="c.y - 6" text-anchor="middle">{{ say(c.mark.value) }}</text>}
          }
        </svg>
        <p class="ch-keys" aria-hidden="true">@for (s of m.legend; track $index) {<span><i [style.background]="s.color"></i>{{ s.label }}</span>}</p>
      }
      @case ('line') {
        @let g = plot();
        <svg class="ch-plot" [attr.width]="g.w" [attr.height]="g.h" role="group" [attr.aria-label]="m.name" (pointermove)="near($event)" (click)="pickNear($event)">
          @for (t of g.ticks; track t.y) {<line [attr.class]="$first ? 'ax' : 'gl'" [attr.x1]="g.left" [attr.x2]="g.w - g.right" [attr.y1]="t.y" [attr.y2]="t.y" /><text class="yt" [attr.x]="g.left - 8" [attr.y]="t.y + 4" text-anchor="end">{{ t.label }}</text>}
          @for (x of g.xs; track $index) {<text class="xt" [attr.x]="x.x" [attr.y]="g.h - 4" [attr.text-anchor]="x.anchor">{{ x.label }}</text>}
          @if (g.area) {<path class="ar" [attr.d]="g.area" />}
          @if (g.pace; as p) {<path class="pj" [attr.d]="p.d" /><text class="pjt" [attr.x]="p.x" [attr.y]="p.y" text-anchor="end">{{ paceSaid() }}</text>}
          @for (l of g.lines; track $index) {
            <path class="ln" [attr.d]="l.d" [attr.stroke]="l.color" />
            @if (l.sofar) {<path class="ln ch-sofar" [attr.d]="l.sofar" [attr.stroke]="l.color" />}
            @if (l.end) {<circle class="pt" [attr.cx]="l.end[0]" [attr.cy]="l.end[1]" r="4.5" [attr.fill]="l.color" />}
            @if (g.lines.length > 1 && l.end) {<text class="lt" [attr.x]="l.end[0] - 8" [attr.y]="l.end[1] + l.dy" text-anchor="end" [attr.fill]="l.ink">{{ l.label }}</text>}
          }
          @if (g.after; as p) {<text class="pjt" [attr.x]="p.x" [attr.y]="p.y" [attr.text-anchor]="p.anchor">{{ p.said }}</text>}
          @if (g.points[at() - 1]; as p) {<line class="gd" [attr.x1]="p.x" [attr.x2]="p.x" [attr.y1]="g.top" [attr.y2]="g.h - g.bottom" />}
          @for (p of g.points; track $index) {<circle class="hit" tabindex="0" role="button" [attr.aria-label]="p.mark.label + ': ' + say(p.mark.value)" [attr.cx]="p.x" [attr.cy]="p.y" r="3" (keydown.enter)="pick(p.mark.at, p.mark.label, p.mark.cell)" />}
        </svg>
      }
      @case ('ring') {
        <div class="ch-ring">
          <svg viewBox="0 0 120 120" role="group" [attr.aria-label]="m.name">
            @for (s of arcs(); track $index) {
              <circle class="ch-p" tabindex="0" role="button" [attr.aria-label]="s.mark.label + ': ' + say(s.mark.value)" cx="60" cy="60" r="46" fill="none" stroke-width="16" [attr.stroke]="s.mark.color" [attr.stroke-dasharray]="s.dash" [attr.stroke-dashoffset]="s.offset"
                transform="rotate(-90 60 60)" (click)="pick(s.mark.at, s.mark.label, s.mark.cell)" (keydown.enter)="pick(s.mark.at, s.mark.label, s.mark.cell)" (pointermove)="hover($event, s.mark.label, [{ label: m.name, value: say(s.mark.value, true) }, { label: nouns(), value: count(s.mark.cell.count) }])" />
            }
            @if (good(); as g) {<text x="60" y="62" text-anchor="middle" class="ct">{{ g }}%</text><text x="60" y="76" text-anchor="middle" class="cn">{{ t('chart.good', 'good') }}</text>}
            @else {<text x="60" y="64" text-anchor="middle" class="cn">{{ m.name }}</text>}
          </svg>
          <ul>
            @for (k of m.marks; track $index) {
              <li><button type="button" class="ch-arc" (click)="pick(k.at, k.label, k.cell)">@if (k.tone === 'bad') {<crm-i m="unhappy" [s]="14" />} @else {<i [style.background]="k.color"></i>}<span class="ch-l" [class.nil]="k.label === 'None'">{{ k.label }}</span><b>{{ say(k.value) }}</b><span class="meta">{{ shares()[$index] }}%</span></button></li>
            }
          </ul>
        </div>
      }
    }
    @if (delta(); as d) {<p class="ch-delta"><crm-delta [tone]="d.tone">{{ d.text }}</crm-delta></p>}
    @if (tip(); as t) {
      <div class="ch-tip" role="tooltip" [style.left.px]="t.x" [style.top.px]="t.y"><b>{{ t.title }}</b>@for (l of t.lines; track $index) {<span>@if (l.color) {<i [style.background]="l.color"></i>}{{ l.label }}<em>{{ l.value }}</em></span>}</div>
    }
    <div class="sr-only"><table>
      <caption>{{ m.name }}</caption>
      <thead><tr><th scope="col">{{ a.levels[0]?.label ?? '' }}</th>@for (s of m.series; track $index) {<th scope="col">{{ s.label }}</th>}<th scope="col">{{ m.series.length ? 'Total' : m.name }}</th></tr></thead>
      <tbody>
        @for (k of m.marks; track $index) {<tr><th scope="row">{{ k.label }}</th>@for (p of padded(k, m.series); track $index) {<td>{{ p ? say(p.value, true) : '' }}</td>}<td>{{ k.none ? '–' : say(upTo($index), true) }}</td></tr>}
        @if (!m.marks.length) {<tr><th scope="row">All</th><td>{{ say(m.total, true) }}</td></tr>}
      </tbody>
    </table></div>
  `,
})
export class Chart {
  private readonly api = inject(Api);
  protected readonly reports = inject(ReportsApi);
  private readonly host: ElementRef<HTMLElement> = inject(ElementRef);

  readonly answer = input.required<Answer>();
  readonly kind = input.required<ChartKind>();
  /** Which of the report's figures is drawn: the first, unless said. */
  readonly figure = input(0);
  /** A line adds each point to those before it. */
  readonly running = input(false);
  /** "late": what it counts is overdue, the one red. */
  readonly tone = input('');
  /** A dashboard's tile: fewer rows, a lower plot. */
  readonly compact = input(false);
  readonly picked = output<Picked>();

  protected readonly tip = signal<Tip | undefined>(undefined);
  protected readonly all = signal(false);
  /** The point of a line the pointer is nearest, counted from one. */
  protected readonly at = signal(0);
  private readonly width = signal(0);

  constructor() {
    afterRenderEffect(onCleanup => {
      const el = this.host.nativeElement, watch = new ResizeObserver(() => this.width.set(el.clientWidth));
      watch.observe(el);
      onCleanup(() => watch.disconnect());
    });
  }

  private num(cell: Cell | null | undefined): number {
    if (!cell) return 0;
    const v = cell.values[this.figure()];
    return this.answer().values.length ? (typeof v === 'number' ? v : 0) : cell.count;
  }
  private none(cell: Cell): boolean { return !!this.answer().values.length && typeof cell.values[this.figure()] !== 'number'; }
  private readonly figureKind = computed(() => this.answer().values[this.figure()]?.kind ?? 'number');
  protected say(v: number, full = false) { return this.reports.figure(v, this.figureKind(), full); }
  protected noun(n: number) { return plural(n, this.answer().noun[0], this.answer().noun[1]); }
  /** An average worked from fewer records than its group counts says how many, as the table does. */
  protected avg(c: Cell, said: string) { const n = c.of?.[this.figure()]; return n == null ? said : t('chart.avg_of', '{figure}, average of {n, number}', { figure: said, n }); }
  protected nouns() { const n = this.answer().noun[1]; return n.charAt(0).toUpperCase() + n.slice(1); }
  protected count(n: number) { return num(n); }
  /** Money of open, won and lost stages side by side: no one figure adds them. */
  protected readonly apart = computed(() => unadded(this.answer(), this.figure()));
  protected paceSaid() { return t('chart.pace_line', 'quota pace'); }
  /** The word at a line's last point, whose stretch is not over: what a running line has reached by today, or how far into its stretch the rest are. */
  private today() {
    const a = this.answer();
    if (this.running()) return t('chart.figure_today', '{figure, lower} by today', { figure: a.values[this.figure()]?.label ?? a.noun[1] });
    return t('chart.stretch_so_far', '{by, select, day {today so far} week {this week so far} month {this month so far} quarter {this quarter so far} year {this year so far} other {so far}}', { by: a.levels[0]?.by ?? '' });
  }
  protected sofar() { return t('chart.soFar', 'so far'); }
  /** How wide words are drawn in a plot's own type (12px, medium). */
  private wide(said: string) {
    pen ??= document.createElement('canvas').getContext('2d')!;
    pen.font = `500 12px ${getComputedStyle(this.host.nativeElement).fontFamily}`;
    return pen.measureText(said).width;
  }
  protected wonShort(won: number) { return t('chart.wonShort', '{won} so far', { won: this.say(won) }); }
  protected wonSoFar(won: number) { return t('chart.wonSoFar', '{won} won so far', { won: this.say(won) }); }
  /** Each part's share of a ring, adding up to a hundred. */
  protected readonly shares = computed(() => hundred(this.model().marks.map(k => k.value)));
  /** A ring of ratings says in its hole the share that were good. */
  protected readonly good = computed(() => { const i = this.model().marks.findIndex(k => k.tone === 'good'); return i < 0 ? undefined : this.shares()[i]; });
  protected readonly t = t;
  protected pct(v: number, of: number) { return `${of > 0 ? Math.max(0, Math.min(100, (v / of) * 100)) : 0}%`; }
  protected share(v: number, of: number) { return of > 0 ? `${Math.round((v / of) * 100)}%` : ''; }
  protected readonly target = computed(() => this.answer().target ?? undefined);

  /** The answer as marks: a mark a group, with its parts where there is a field across, a second grouping, or several figures on a line. */
  protected readonly model = computed(() => {
    const a = this.answer(), level = a.levels[0];
    const name = (a.values[this.figure()]?.label ?? (a.noun[1].charAt(0).toUpperCase() + a.noun[1].slice(1))) + (this.running() ? ' so far' : '');
    const inner = a.columns ? undefined : [...new Map(a.rows.flatMap(r => r.children ?? []).map(c => [c.value, c as Key])).values()];
    // What is certain stands at the base of a stack: won, then the rest in their order.
    const all = a.columns ?? inner ?? [], keys = [...all.filter(k => k.tone === 'won'), ...all.filter(k => k.tone !== 'won')], colors = paint(keys, true, this.tone());
    const series: Series[] = keys.map((k, i) => ({ label: this.reports.group(k, a.across ?? a.levels[1]), color: colors[i] }));
    const own = paint(a.rows, this.kind() === 'ring', this.tone());
    const second = this.figure() === 0 ? a.values[1] : undefined;
    const marks: Mark[] = a.rows.map((r, i) => {
      const at: At[] = [{ value: r.value }], label = this.reports.group(r, level);
      let parts: Part[] = [];
      if (a.columns) parts = keys.flatMap((c, j) => { const i = a.columns!.indexOf(c), cell = r.cells?.[i]; return cell ? [{ label: series[j].label, value: this.num(cell), color: series[j].color, cell, at: [{ value: r.value }, null, { value: c.value }], tone: c.tone }] : []; });
      else if (inner?.length) parts = (r.children ?? []).map(c => { const j = inner.findIndex(k => k.value === c.value); return { label: series[j].label, value: this.num(c), color: series[j].color, cell: c, at: [{ value: r.value }, { value: c.value }] }; });
      return { label, value: this.num(r), color: own[i], cell: r, at, parts, second: second?.kind === 'percent' && r.values[1] != null ? this.reports.figure(r.values[1], 'percent') : undefined, none: this.none(r), partial: unfinished(r, level), tone: r.tone };
    });
    const stacked = this.drawn() === 'stacked' || this.drawn() === 'columns';
    const most = Math.max(0, ...marks.map(k => (stacked ? k.parts.reduce((s, p) => s + Math.max(0, p.value), 0) : k.value)));
    // A share that is nothing in every group says nothing: it is left off.
    // The legend reads in the table's order, whatever is stacked at the base.
    const legend = all.map(k => series[keys.indexOf(k)]);
    return { name, marks, series, legend, most, total: this.num(a.totals), seconds: marks.some(k => k.second) && a.rows.some(r => Number(r.values[1]) > 0) };
  });

  /** How the kind asked for is drawn: stacked bars over days stand up as columns; a kind with nothing to group is the one number. */
  protected readonly drawn = computed(() => {
    const a = this.answer(), k = this.kind();
    if (!a.rows.length || k === 'number' || k === 'table') return 'number';
    if (k === 'ring' && !ringable(a, this.figure())) return 'bars';
    // A funnel is drawn only from what reached each stage, never from where records are now.
    if (k === 'funnel' && a.levels[0]?.by !== 'reached') return 'bars';
    if (k === 'stacked') return a.levels[0]?.kind === 'date' && a.levels[0].by !== 'age' ? 'columns' : a.columns || a.rows.some(r => r.children?.length) ? 'stacked' : 'bars';
    return k;
  });
  /** Statuses that are done: beside the open ones they are a quiet total, and the open work is drawn on its own scale. */
  protected done(k: Mark | undefined) { return !!k && (k.tone === 'solved' || k.tone === 'closed'); }
  protected readonly rested = computed(() => { const ms = this.model().marks; return ms.some(k => this.done(k)) && ms.some(k => !this.done(k) && !!k.tone); });
  protected readonly openMost = computed(() => Math.max(1, ...this.model().marks.filter(k => !this.done(k)).map(k => k.parts.reduce((s, p) => s + Math.max(0, p.value), 0))));
  protected readonly shown = computed(() => (this.all() ? this.model().marks : this.model().marks.slice(0, this.compact() ? 6 : 12)));

  /**
   * A stacked bar's parts, each from where the last ended, as shares of the longest bar: every
   * row at its true length. A part too thin to see is widened to be seen, and what it gains is
   * taken from the row's largest part, so the row stays as long as its figure.
   */
  protected spread(k: Mark, most: number) {
    const parts = k.parts.filter(p => p.value > 0), sum = parts.reduce((s, p) => s + p.value, 0);
    if (!most || !sum) return [];
    // Six pixels at the least, the bar being about half the chart's width.
    const row = (sum / most) * 100, seen = Math.min(Math.max(1.6, 1200 / Math.max(1, this.width())), row / parts.length);
    const ws = parts.map(p => Math.max(seen, (p.value / most) * 100)), big = ws.indexOf(Math.max(...ws));
    ws[big] -= ws.reduce((s, w) => s + w, 0) - row;
    let x = 0;
    return parts.map((part, i) => {
      const at = x;
      x += ws[i];
      return { part, x: at, w: Math.max(0, ws[i] - 0.4) };
    });
  }
  /** A group's figure as the chart means it: with those before it added, where it runs on. */
  protected upTo(i: number) { const m = this.model().marks; return this.running() ? m.slice(0, i + 1).reduce((s, k) => s + k.value, 0) : m[i].value; }
  protected padded(k: Mark, series: Series[]) { return series.map(s => k.parts.find(p => p.label === s.label)); }
  protected tipOf(k: Mark) { return [...k.parts.filter(p => p.value).map(p => ({ color: p.color, label: p.label, value: this.say(p.value, true) })), { label: 'Total', value: this.say(k.value, true) }]; }

  /** A funnel's steps: each stage of the path by how many reached it, as the server counts them from each record's history. */
  protected readonly steps = computed(() => this.model().marks.filter(k => (k.cell as any).value != null).map(mark => ({ mark, reached: mark.value })));

  /** A ring's arcs: each group's share of the whole, one after the other. */
  protected readonly arcs = computed(() => {
    const m = this.model(), round = 2 * Math.PI * 46, sum = m.marks.reduce((s, k) => s + Math.max(0, k.value), 0);
    let before = 0;
    return m.marks.filter(k => k.value > 0).map(mark => {
      const len = (mark.value / sum) * round, offset = -before;
      before += len;
      return { mark, dash: `${Math.max(0, len - 1.5)} ${round}`, offset };
    });
  });

  /** A plot with axes: columns over days, or lines, drawn at the width it has, so its words stay their size. */
  protected readonly plot = computed(() => {
    const a = this.answer(), m = this.model(), kind = this.figureKind(), line = this.drawn() === 'line';
    const w = Math.max(240, this.width()), h = this.compact() ? 150 : 240, top = 18, bottom = 26;
    let values = m.marks.map(k => k.value);
    if (line && this.running()) values = values.map((_, i) => values.slice(0, i + 1).reduce((s, v) => s + v, 0));
    const several = line && m.series.length > 0;
    const stacks = m.marks.map(k => k.parts.reduce((s, p) => s + Math.max(0, p.value), 0));
    const most = Math.max(1e-9, ...(line ? (several ? m.marks.flatMap(k => k.parts.map(p => p.value)) : values) : stacks), this.target() ?? 0);
    const tk = ticks(most, kind), top$ = tk[tk.length - 1];
    const labels = tk.map(v => (v ? this.reports.figure(v, kind) : '0'));
    const left = Math.max(...labels.map(l => l.length)) * 7 + 14, right = line ? 14 : 6;
    const y = (v: number) => h - bottom - (v / top$) * (h - top - bottom);
    const out = { w, h, top, bottom, left, right, ticks: tk.map((v, i) => ({ y: y(v), label: labels[i] })), columns: [] as any[], lines: [] as any[], xs: [] as any[], points: [] as any[], area: '', pace: undefined as undefined | { d: string; x: number; y: number }, after: undefined as undefined | { x: number; y: number; anchor: string; said: string } };
    const n = m.marks.length, room = w - left - right;
    if (!line) {
      // Where months crowd, each keeps its place with its first letter.
      const slot = room / Math.max(1, n), cw = Math.min(56, slot * 0.68), initials = a.levels[0]?.by === 'month' && slot < 32, every = initials ? 1 : Math.ceil((a.levels[0]?.by === 'month' ? 32 : 52) / slot);
      out.columns = m.marks.map((mark, i) => {
        let from = 0;
        const parts = mark.parts.filter(p => p.value > 0).map(part => { const y1 = y(from + part.value), ph = y(from) - y1; from += part.value; return { part, y: y1, h: Math.max(0, ph - 1) }; });
        // A stretch not over yet is so far only in what is won: the rest of its column is still to come.
        const won = mark.partial && mark.parts.some(p => p.tone === 'won') ? mark.parts.filter(p => p.tone === 'won').reduce((s, p) => s + p.value, 0) : undefined;
        return { mark, x: left + slot * i + (slot - cw) / 2, w: cw, y: y(from), parts, won, said: i % every === 0, top: slot > 46 && from > 0, narrow: slot < 90, text: initials ? monthName(+String((mark.cell as any).value).slice(5, 7)).charAt(0) : a.levels[0]?.by === 'month' && slot < 64 ? monthName(+String((mark.cell as any).value).slice(5, 7)) : mark.label };
      });
      // A stretch not over says so over its column, whole, inside the plot, above every column its words pass over and off the grid's lines.
      for (const c of out.columns.filter(c => c.mark.partial)) {
        const said = c.won == null ? this.sofar() : c.narrow ? this.wonShort(c.won) : this.wonSoFar(c.won), half = this.wide(said) / 2 + 2;
        const x = Math.min(Math.max(c.x + c.w / 2, left + half), w - right - half), under = out.columns.filter(o => o.x < x + half && o.x + o.w > x - half);
        const y0 = Math.max(12, Math.min(...under.map(o => o.y)) - (c.top ? 20 : 6)), grid = out.ticks.find(t => t.y > y0 - 12 && t.y < y0 + 4);
        c.note = { x, said, y: grid ? grid.y - 4 : y0 };
      }
      return out;
    }
    // A line over a period stands where its days fall in it, so the stretch to come stays empty; otherwise its points are evenly apart.
    const from = a.from ? toDate(a.from).getTime() : 0, to = a.to ? toDate(a.to).getTime() : 0, level = a.levels[0];
    const timed = !!from && to > from && level?.kind === 'date' && ['day', 'week', 'month'].includes(level.by ?? '') && m.marks.every(k => k.cell && /^\d{4}-\d\d/.test(String((k.cell as any).value)));
    const day = (k: Mark) => { const v = String((k.cell as any).value); return toDate(v.length === 7 ? v + '-01' : v).getTime(); };
    const x = (i: number) => (timed ? left + Math.max(0, Math.min(1, (day(m.marks[i]) - from) / (to - from))) * room : n < 2 ? left + room / 2 : left + (room * i) / (n - 1));
    // A point with nothing to work from is no point: the line breaks there. A stretch not over
    // yet is drawn apart, dashed, as so far.
    const done = (i: number) => !m.marks[i].none && !m.marks[i].partial;
    const path = (vs: number[], keep = done) => { let pen = 'M'; return vs.map((v, i) => { if (!keep(i)) { pen = 'M'; return ''; } const at = `${pen}${x(i).toFixed(1)} ${y(v).toFixed(1)}`; pen = 'L'; return at; }).join(' '); };
    const last = n - 1, sofar = (vs: number[]) => (n > 1 && m.marks[last].partial && !m.marks[last].none && !m.marks[last - 1].none ? `M${x(last - 1).toFixed(1)} ${y(vs[last - 1]).toFixed(1)} L${x(last).toFixed(1)} ${y(vs[last]).toFixed(1)}` : '');
    out.points = m.marks.flatMap((mark, i) => (mark.none ? [] : [{ mark: { ...mark, value: values[i] }, x: x(i), y: y(values[i]) }]));
    if (several) {
      out.lines = m.series.map((s, j) => {
        const vs = m.marks.map(k => k.parts.find(p => p.label === s.label)?.value ?? 0), lastAt = vs.length - 1;
        return { d: path(vs), sofar: sofar(vs), color: s.color, ink: j === m.series.length - 1 ? 'var(--ink-mute)' : 'var(--accent-ink)', label: s.label, end: n ? [x(lastAt), y(vs[lastAt])] : undefined, dy: 0 };
      });
      // Each line's name stands at its end, the upper above its line and the lower below.
      const ends = out.lines.filter(l => l.end).sort((p, q) => p.end[1] - q.end[1]);
      ends.forEach((l, i) => (l.dy = i === 0 ? -9 : 18));
    } else if (n) {
      const ends = m.marks.map((k, i) => i).filter(i => !m.marks[i].none), lastAt = ends[ends.length - 1] ?? 0;
      out.lines = [{ d: path(values), sofar: sofar(values), color: blue, end: ends.length ? [x(lastAt), y(values[lastAt])] : undefined, label: '', ink: '', dy: 0 }];
      const whole = ends.filter(done);
      if (whole.length && whole.length === ends.filter(i => !m.marks[i].partial).length && whole[whole.length - 1] - whole[0] === whole.length - 1)
        out.area = `${path(values)} L${x(whole[whole.length - 1]).toFixed(1)} ${y(0)} L${x(whole[0]).toFixed(1)} ${y(0)} Z`;
    }
    const t = this.target();
    if (t && timed) {
      // Its words stand over the line's end, or under the line where what is won runs through them.
      const end = left + room, start = end - this.wide(this.paceSaid()), won = reach(out.points.map(p => [p.x, p.y]), start, end);
      const under = won && won[1] > y(t) - 21 && won[0] < y(t) - 3;
      out.pace = { d: `M${left} ${y(0)} L${end} ${y(t)}`, x: end, y: under ? reach([[left, y(0)], [end, y(t)]], start, end)![1] + 16 : y(t) - 8 };
    }
    if (!several && n && m.marks[last].partial && !m.marks[last].none) {
      const says = [this.today(), this.sofar()].map(s => [s, this.wide(s) + 2] as [string, number]);
      out.after = beside([x(last), y(values[last])], says, [out.points.map(p => [p.x, p.y]), ...(out.pace ? [[[left, y(0)], [left + room, y(t!)]]] : [])],
        out.pace ? [[out.pace.x - this.wide(this.paceSaid()), out.pace.x, out.pace.y - 11, out.pace.y + 3]] : [], [left, w - 2, 0, h - bottom]);
    }
    if (timed) {
      for (let d = new Date(from); d.getTime() < to; d = new Date(d.getFullYear(), d.getMonth() + 1, 1)) {
        const at = left + ((d.getTime() - from) / (to - from)) * room;
        if (to - from > 45 * 864e5 && at <= left + room - 24) out.xs.push({ x: at, anchor: 'start', label: monthName(d.getMonth() + 1) });
      }
    }
    if (!out.xs.length) {
      const every = Math.max(1, Math.ceil(64 / (room / Math.max(1, n - 1))));
      out.xs = m.marks.flatMap((k, i) => ((n - 1 - i) % every === 0 ? [{ x: x(i), anchor: i === 0 && n > 1 ? 'start' : i === n - 1 && n > 1 ? 'end' : 'middle', label: k.label }] : []));
    }
    return out;
  });

  /** Where a line last went against where it was before: faster or slower for a time, more or less for anything else. */
  protected readonly delta = computed(() => {
    const a = this.answer(), m = this.model();
    if (this.drawn() === 'number' && this.target() == null) return undefined;
    const t = this.target();
    if (t != null && a.from && a.to && ['line', 'number'].includes(this.drawn())) {
      if (a.pace == null) return undefined;
      return againstPace(m.total, a.pace, v => this.say(v));
    }
    // Only stretches that are over are compared, and only two side by side that both have a figure.
    const whole = m.marks.filter(k => !k.partial);
    if (this.drawn() !== 'line' || this.running() || whole.length < 2 || m.series.length > 1) return undefined;
    const last = whole[whole.length - 1], before = whole[whole.length - 2], gap = last.value - before.value, kind = this.figureKind();
    if (last.none || before.none || m.marks.indexOf(last) - m.marks.indexOf(before) !== 1) return undefined;
    if (!gap || a.levels[0]?.kind !== 'date') return undefined;
    const unit = { day: 'the day', week: 'the week', month: 'the month', quarter: 'the quarter', year: 'the year' }[a.levels[0].by ?? ''] ?? 'the one';
    // Faster is better; more or fewer of anything else is neither by itself, so it is ink.
    if (kind === 'duration') return { tone: gap < 0 ? 'good' as const : 'bad' as const, text: `${this.say(Math.abs(gap))} ${gap < 0 ? 'faster' : 'slower'} than ${unit} before` };
    return { tone: 'plain' as const, text: `${gap > 0 ? '+' : '−'}${this.say(Math.abs(gap))} on ${unit} before` };
  });

  protected pick(at: At[], label: string, cell: Cell) {
    this.tip.set(undefined);
    if (cell.count) this.picked.emit({ at, label, cell });
  }

  /** The figure under the pointer, beside it: never under the finger, never off the chart's edge. */
  protected hover(e: PointerEvent, title: string, lines: Tip['lines']) {
    if (e.pointerType === 'touch') return;
    const box = this.host.nativeElement.getBoundingClientRect();
    this.tip.set({ x: Math.max(8, Math.min(e.clientX - box.left + 14, box.width - 190)), y: Math.max(0, e.clientY - box.top - 12), title, lines });
  }

  /** A line's nearest point to the pointer: its guide, its figure. */
  protected near(e: PointerEvent) {
    const g = this.plot(), box = (e.currentTarget as Element).getBoundingClientRect(), px = e.clientX - box.left;
    if (!g.points.length) return;
    let best = 0;
    g.points.forEach((p, i) => { if (Math.abs(p.x - px) < Math.abs(g.points[best].x - px)) best = i; });
    this.at.set(best + 1);
    const p = g.points[best], m = this.model();
    this.hover(e, p.mark.label, m.series.length ? p.mark.parts.map((x: Part) => ({ color: x.color, label: x.label, value: this.say(x.value, true) })) : [{ label: m.name, value: this.avg(p.mark.cell, this.say(p.mark.value, true)) }, { label: this.nouns(), value: this.count(p.mark.cell.count) }]);
  }
  protected pickNear(e: MouseEvent) {
    const g = this.plot(), box = (e.currentTarget as Element).getBoundingClientRect(), px = e.clientX - box.left;
    if (!g.points.length) return;
    const p = g.points.reduce((a, b) => (Math.abs(b.x - px) < Math.abs(a.x - px) ? b : a));
    this.pick(p.mark.at, p.mark.label, p.mark.cell);
  }
}
