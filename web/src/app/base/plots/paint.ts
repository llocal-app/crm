import type { Key } from '../reports/api';

const tones: Record<string, string> = {
  won: 'var(--chart-good)', solved: 'var(--chart-good)', lost: 'var(--chart-mute)', closed: 'var(--chart-rest)', pending: 'var(--chart-warn)',
  on_hold: 'var(--chart-mute)', new: 'var(--accent-mark)', open: 'var(--chart-new)', good: 'var(--chart-good)', bad: 'var(--chart-mute)', late: 'var(--chart-warn)',
  todo: 'var(--chart-rest)', going: 'var(--accent-mark)', done: 'var(--chart-good)', plan: 'color-mix(in oklch,var(--accent-mark) 34%,var(--surface))',
};
export const blue = 'var(--accent-mark)', mute = 'var(--chart-mute)';
const toneOf = (k: Key, statuses: boolean) => (k.tone === 'open' && !statuses ? '' : (k.tone ?? ''));
const ramp = (n: number, i: number) => (n < 2 ? blue : `oklch(from var(--accent-mark) calc(var(--ramp) - ${((Math.min(0.4, 0.17 * (n - 1)) * i) / (n - 1)).toFixed(3)}) c h)`);
export const toned = (tone: string | undefined, or: string) => tones[tone ?? ''] ?? or;

export function paint(keys: Key[], series: boolean, tone: string): string[] {
  if (tone === 'late') return keys.map(() => 'var(--bad)');
  const statuses = keys.some(k => k.tone === 'new' || k.tone === 'pending' || k.tone === 'solved');
  const plain = keys.filter(k => k.value != null && !tones[toneOf(k, statuses)]).length;
  let at = 0;
  return keys.map(k => (k.value == null ? mute : tones[toneOf(k, statuses)] ?? (series ? ramp(plain, at++) : blue)));
}

export function ticks(most: number, kind: string, few = 3.2): number[] {
  if (most <= 0) return [0, 1];
  const want = most / few;
  let step = 10 ** Math.floor(Math.log10(want));
  step = [1, 2, 2.5, 5, 10].map(m => m * step).find(s => s >= want) ?? step * 10;
  if (kind === 'duration') step = [1, 5, 10, 15, 30, 60, 120, 240, 480, 720, 1440, 2880, 4320, 10080, 20160, 43200].find(s => s >= want) ?? step;
  if (kind === 'number' && step < 1) step = 1;
  const out = [];
  for (let v = 0; v < most + step * 0.999; v += step) out.push(v);
  return out;
}
