// What the first page needs of format.ts, which passes it on.
import { lang } from './i18n';

const day = 86_400_000;
const midnight = (d: Date) => new Date(d.getFullYear(), d.getMonth(), d.getDate());

let zone: Intl.DateTimeFormat | undefined;
export const useZone = (timeZone: string) => (zone = new Intl.DateTimeFormat('en', { timeZone, year: 'numeric', month: 'numeric', day: 'numeric', hour: 'numeric', minute: 'numeric', second: 'numeric', hourCycle: 'h23' }));
export const browserZone = () => new Intl.DateTimeFormat().resolvedOptions().timeZone;
export function wall(d = new Date()): Date {
  if (!zone) return d;
  const p = Object.fromEntries(zone.formatToParts(d).map(x => [x.type, +x.value]));
  return new Date(p['year'], p['month'] - 1, p['day'], p['hour'], p['minute'], p['second']);
}
export const toDate = (v: string) => (v.length === 10 ? new Date(+v.slice(0, 4), +v.slice(5, 7) - 1, +v.slice(8, 10)) : wall(new Date(v)));
export const daysTo = (v: string, now = wall()) => Math.round((midnight(toDate(v)).getTime() - midnight(now).getTime()) / day);

const made = new Map<string, any>();
export function inLang<T>(name: string, make: (l: string) => T): T {
  const l = lang(), k = l + name;
  if (!made.has(k)) made.set(k, make(l));
  return made.get(k);
}

export const fold = (s: string) => s.normalize('NFD').replace(/\p{M}/gu, '').replace(/ł/g, 'l').replace(/Ł/g, 'L').toLocaleLowerCase(lang());

export let order = '';
// useDates puts the day, month and year in a company's own order: the day first, or iso. Without one they are as the language has them.
export const useDates = (to = '') => (order = to);

export const quietDays = (v: string, now = wall()) => Math.max(0, -daysTo(v, now));
export const stalled = (v: string | null | undefined, days = 14) => !!v && quietDays(v) > days;

// spelled is a length of time in the units lengths has, the last of which says what is left as a part of itself.
export function spelled(seconds: number, lengths: Record<string, number>): string {
  const units = Object.keys(lengths), last = units.at(-1)!, said: string[] = [];
  for (const unit of units) {
    const n = unit === last ? Math.round((100 * seconds) / lengths[unit]) / 100 : Math.floor(seconds / lengths[unit]);
    if (n) said.push(inLang('part', l => new Intl.NumberFormat(l, { useGrouping: false, maximumFractionDigits: 2 })).format(n) + unit);
    seconds %= lengths[unit];
  }
  return said.join(' ') || (last === 'h' ? '0h' : '0m');
}

export function seconds(text: string, lengths: Record<string, number>): number | undefined {
  const parts = [...text.toLowerCase().matchAll(/(\d+(?:[.,]\d+)?)\s*([wdhms])/g)];
  if (!parts.length || text.toLowerCase().replace(/(\d+(?:[.,]\d+)?)\s*([wdhms])/g, '').trim()) return undefined;
  return Math.round(parts.reduce((sum, [, n, unit]) => sum + +n.replace(',', '.') * lengths[unit], 0));
}

export function money(minor: number, currency = 'USD', digits = 2, exact = false): string {
  if (exact && minor % 10 ** digits) return inLang('moneyExact' + currency, l => new Intl.NumberFormat(l, { style: 'currency', currency, minimumFractionDigits: digits, maximumFractionDigits: digits })).format(minor / 10 ** digits);
  return inLang('money' + currency, l => new Intl.NumberFormat(l, { style: 'currency', currency, maximumFractionDigits: 0 })).format(Math.round(minor / 10 ** digits));
}

export function short(minor: number, currency = 'USD', digits = 2): string {
  const v = minor / 10 ** digits;
  return Math.abs(v) < 1000 ? money(minor, currency, digits) : inLang('short' + currency + (Math.abs(v) < 1e6), l => new Intl.NumberFormat(l, { style: 'currency', currency, notation: 'compact', maximumFractionDigits: Math.abs(v) < 1e6 ? 0 : 1, minimumFractionDigits: Math.abs(v) < 1e6 ? 0 : 1 })).format(v);
}

export const weekStarts = (company?: number) => company ?? inLang('week', l => ((new Intl.Locale(l) as any).getWeekInfo?.() ?? (new Intl.Locale(l) as any).weekInfo)?.firstDay ?? 1);
