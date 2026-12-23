import { Component, DestroyRef, Directive, ElementRef, afterNextRender, computed, inject, input, output, signal } from '@angular/core';
import { Answer, At, Cell, Key, ReportsApi } from '../reports/api';
import { dayIn, isoDay, toDate } from '../format';
import { t } from '../i18n';

export interface Picked { at: At[]; label: string; cell: Cell }
export interface Tip { x: number; y: number; title: string; lines: { color?: string; label: string; value: string }[] }

const day = 86_400_000;
export const timeOf = (v: unknown) => toDate(String(v)).getTime();
// A day's row stands for the day as it ended, or as it was `on` a moment.
export const endOf = (k: Key) => { if (k.on) return timeOf(k.on); const d = toDate(String(k.value)); return new Date(d.getFullYear(), d.getMonth(), d.getDate() + 1).getTime(); };
export const has = (c: Cell | null | undefined, i: number): boolean => typeof c?.values[i] === 'number';
export const figure = (c: Cell, i: number) => c.values[i] as number;

@Component({
  selector: 'app-tip',
  host: { class: 'ch-tip', role: 'tooltip', '[style.left.px]': 'of().x', '[style.top.px]': 'of().y' },
  template: `<b>{{ of().title }}</b>@for (l of of().lines; track $index) {<span>@if (l.color) {<i [style.background]="l.color"></i>}{{ l.label }}<em>{{ l.value }}</em></span>}`,
})
export class TipBox { readonly of = input.required<Tip>(); }

@Directive({ host: { class: 'pl', '[class.sm]': 'compact()', '(pointerleave)': 'rest()' } })
export abstract class Plot {
  readonly answer = input.required<Answer>();
  readonly compact = input(false);
  readonly tall = input(1);
  readonly picked = output<Picked>();
  protected readonly reports = inject(ReportsApi);
  protected readonly host: HTMLElement = inject(ElementRef).nativeElement;
  protected readonly t = t;
  protected readonly tip = signal<Tip | undefined>(undefined);
  protected readonly at = signal(-1);
  private readonly width = signal(0);
  protected readonly w = computed(() => Math.max(220, this.width()));
  protected readonly h = computed(() => (this.compact() ? 168 : 280) + (this.tall() - 1) * 120);
  protected readonly narrow = computed(() => this.w() < 440);

  constructor() {
    const gone = inject(DestroyRef);
    afterNextRender(() => {
      const watch = new ResizeObserver(() => this.width.set(this.host.clientWidth));
      watch.observe(this.host);
      gone.onDestroy(() => watch.disconnect());
    });
  }

  protected rest() { this.tip.set(undefined); this.at.set(-1); }
  protected say(v: number | null | undefined, i = 0, full = false) { return this.reports.figure(v, this.answer().values[i]?.kind ?? 'number', full); }
  protected named(k: Key, long = false) { return this.reports.group(k, this.answer().levels[0], long); }

  protected pick(at: At[], label: string, cell: Cell | null | undefined) {
    this.rest();
    if (cell?.count) this.picked.emit({ at, label, cell });
  }

  protected hover(e: PointerEvent, title: string, lines: Tip['lines']) {
    if (e.pointerType === 'touch') return;
    const box = this.host.getBoundingClientRect();
    this.tip.set({ x: Math.max(0, Math.min(e.clientX - box.left + 14, box.width - 190)), y: Math.max(0, e.clientY - box.top - 12), title, lines });
  }

  protected nearest(e: MouseEvent, xs: number[]) {
    const px = e.clientX - (e.currentTarget as Element).getBoundingClientRect().left;
    return xs.reduce((best, x, i) => (Math.abs(x - px) < Math.abs(xs[best] - px) ? i : best), 0);
  }
}

export function daysAlong(from: number, to: number, room: number) {
  const years = [from, to, Date.now()].map(t => new Date(t).getFullYear()), wide = Math.min(...years) < Math.max(...years) ? 92 : 62;
  const days = Math.round((to - from) / day), fits = Math.max(1, Math.floor(room / wide));
  const step = [1, 2, 7, 14, 28, 56, 91, 182, 364].find(s => days / s <= fits) ?? 364 * 2, out: { at: number; label: string; anchor: string }[] = [];
  for (let d = new Date(from); d.getTime() <= to; d = new Date(d.getFullYear(), d.getMonth(), d.getDate() + step)) {
    const at = (d.getTime() - from) / (to - from || 1), label = dayIn(isoDay(d)), last = out.at(-1), end = (1 - at) * room < wide / 3;
    if (!last || (at - last.at) * room > (end ? label.length * 9.3 + 6 : wide * (out.length > 1 ? 0.9 : 1.35))) out.push({ at, label, anchor: !last ? 'start' : end ? 'end' : 'middle' });
  }
  return out;
}

export function apart<T>(all: T[], x: (one: T) => number, weight: (one: T) => number, most: number, taken: number[]): T[] {
  const kept: T[] = [], at = [...taken];
  for (const one of [...all].sort((a, b) => weight(b) - weight(a))) if (kept.length < most && at.every(k => Math.abs(k - x(one)) > 52)) { kept.push(one); at.push(x(one)); }
  return kept;
}
