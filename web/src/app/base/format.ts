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
export const isoDay = (d: Date) => `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;
export const today = (on = 0) => { const d = wall(); return isoDay(new Date(d.getFullYear(), d.getMonth(), d.getDate() + on)); };

const made = new Map<string, any>();
function inLang<T>(name: string, make: (l: string) => T): T {
  const l = lang(), k = l + name;
  if (!made.has(k)) made.set(k, make(l));
  return made.get(k);
}
const clock = () => inLang('clock', l => new Intl.DateTimeFormat(l, { hour: 'numeric', minute: '2-digit' }));
const weekday = () => inLang('weekday', l => new Intl.DateTimeFormat(l, { weekday: 'short' }));
const weekdayLong = () => inLang('weekdayLong', l => new Intl.DateTimeFormat(l, { weekday: 'long' }));
const hourOnly = () => inLang('hourOnly', l => new Intl.DateTimeFormat(l, { hour: 'numeric' }));
const monthDay = () => inLang('monthDay', l => new Intl.DateTimeFormat(l, { month: 'short', day: 'numeric' }));
const full = () => inLang('full', l => new Intl.DateTimeFormat(l, { month: 'short', day: 'numeric', year: 'numeric' }));
const relative = () => inLang('relative', l => new Intl.RelativeTimeFormat(l, { numeric: 'auto' }));
const capital = (s: string) => s.charAt(0).toLocaleUpperCase(lang()) + s.slice(1);

export function when(v: string | null | undefined, now = wall()): string {
  if (!v) return '';
  const d = toDate(v), n = daysTo(v, now), timed = v.length > 10;
  if (n === 0 && timed) return clock().format(d);
  if (Math.abs(n) <= 1) return capital(relative().format(n, 'day'));
  if (n > 1 && n < 7) return weekday().format(d);
  return (d.getFullYear() === now.getFullYear() ? monthDay() : full()).format(d);
}

export const timeOf = (v: string) => clock().format(toDate(v));
export const dayTime = (v: string, inside = false) => (daysTo(v) === 0 ? timeOf(v) : `${(inside ? since : when)(v.slice(0, 10) === v ? v : isoDay(toDate(v)))} · ${timeOf(v)}`);
export const moment = (v: string) => { const n = daysTo(v); return n >= -1 && n < 7 ? dayTime(v) : when(v); };
export const weekdayName = (n: number, long = false) => (long ? weekdayLong() : weekday()).format(new Date(2026, 1, 1 + n));
export const minuteOf = (m: number) => clock().format(new Date(2026, 0, 1, Math.floor(m / 60) % 24, m % 60));
export const hourOf = (m: number) => (m % 60 ? clock() : hourOnly()).format(new Date(2026, 0, 1, Math.floor(m / 60) % 24, m % 60));
export const zoneLabel = (zone: string) => inLang('zone ' + zone, l => new Intl.DateTimeFormat(l, { timeZone: zone, timeZoneName: 'longGeneric' })).formatToParts(new Date()).find((p: Intl.DateTimeFormatPart) => p.type === 'timeZoneName')!.value as string;
export const nowIn = (zone: string) => inLang('now ' + zone, l => new Intl.DateTimeFormat(l, { timeZone: zone, hour: 'numeric', minute: '2-digit' })).format(new Date()) as string;
export function instant(at: Date): string {
  const want = Date.UTC(at.getFullYear(), at.getMonth(), at.getDate(), at.getHours(), at.getMinutes());
  let t = want;
  for (let i = 0; i < 2; i++) { const w = wall(new Date(t)); t += want - Date.UTC(w.getFullYear(), w.getMonth(), w.getDate(), w.getHours(), w.getMinutes()); }
  return new Date(t).toISOString().slice(0, 19) + 'Z';
}

export const called = (name: unknown) => (/^\d+$/.test(String(name)) ? '#' + String(name).replace(/^0+(?=\d)/, '') : String(name ?? ''));

export const dayIn = (v: string, now = wall()) => (toDate(v).getFullYear() === now.getFullYear() ? monthDay() : full()).format(toDate(v));

const monthWords = () => inLang('months', l => {
  const out = new Map<string, number>();
  for (const loc of new Set(['en', l])) for (const month of ['short', 'long'] as const) {
    const f = new Intl.DateTimeFormat(loc, { month });
    for (let m = 0; m < 12; m++) out.set(f.format(new Date(2026, m, 1)).toLocaleLowerCase(loc).replace(/\.$/, ''), m + 1);
  }
  return out;
});
const dayFirst = () => inLang('dayFirst', l => new Intl.DateTimeFormat(l).formatToParts(new Date(2026, 11, 6)).find(p => p.type === 'day' || p.type === 'month')!.type === 'day');

export function dayOf(text: string, now = wall()): string | null | undefined {
  const t = text.trim().toLocaleLowerCase(lang()).replace(/,/g, ' ').replace(/\s+/g, ' ');
  if (!t) return null;
  const shift = [-1, 0, 1].find(n => t === relative().format(n, 'day').toLocaleLowerCase(lang()) || t === ['yesterday', 'today', 'tomorrow'][n + 1]);
  if (shift !== undefined) return isoDay(new Date(now.getFullYear(), now.getMonth(), now.getDate() + shift));
  const month = (w: string) => monthWords().get(w) ?? [...monthWords()].find(([k]) => k.length >= 3 && k.startsWith(w.slice(0, 3)))?.[1] ?? 0;
  let x: RegExpExecArray | null, y = now.getFullYear(), m = 0, d = 0;
  if ((x = /^(\d{4})-(\d{1,2})-(\d{1,2})$/.exec(t))) [y, m, d] = [+x[1], +x[2], +x[3]];
  else if ((x = /^(\d{1,2})[/.](\d{1,2})(?:[/.](\d{2}|\d{4}))?$/.exec(t))) [m, d, y] = dayFirst() ? [+x[2], +x[1], x[3] ? +x[3] : y] : [+x[1], +x[2], x[3] ? +x[3] : y];
  else if ((x = /^(\p{L}{3,})\.? (\d{1,2})(?: (\d{4}))?$/u.exec(t))) [m, d, y] = [month(x[1]), +x[2], x[3] ? +x[3] : y];
  else if ((x = /^(\d{1,2})\.? (\p{L}{3,})\.?(?: (\d{4}))?$/u.exec(t))) [d, m, y] = [+x[1], month(x[2]), x[3] ? +x[3] : y];
  else return undefined;
  if (y < 100) y += 2000;
  const at = new Date(y, m - 1, d);
  return m >= 1 && at.getMonth() === m - 1 && at.getDate() === d ? isoDay(at) : undefined;
}

export function since(v: string, now = wall()) {
  const n = daysTo(v, now);
  return Math.abs(n) <= 1 && !(n === 0 && v.length > 10) ? relative().format(n, 'day') : when(v, now);
}

export const fullDay = (v: string) => full().format(toDate(v));

export function until(v: string, now = wall()): string {
  const n = daysTo(v, now);
  return n > 1 ? relative().format(n, 'day') : '';
}

const unit = (u: 'minute' | 'hour' | 'day', n: number) => inLang(u, l => new Intl.NumberFormat(l, { style: 'unit', unit: u, unitDisplay: 'narrow' })).format(n);
const both = (a: string, b: string) => inLang('units', l => new Intl.ListFormat(l, { type: 'unit', style: 'narrow' })).format([a, b]);

export function hourSpan(minutes: number): string {
  const m = Math.max(0, Math.round(minutes));
  if (m < 60) return unit('minute', m);
  return m % 60 ? both(unit('hour', Math.floor(m / 60)), unit('minute', m % 60)) : unit('hour', m / 60);
}

export function span(minutes: number): string {
  const m = Math.max(0, Math.round(minutes));
  if (m < 60) return unit('minute', m);
  if (m < 1440) return m % 60 ? both(unit('hour', Math.floor(m / 60)), unit('minute', m % 60)) : unit('hour', m / 60);
  const d = Math.floor(m / 1440), h = Math.floor((m % 1440) / 60);
  return d < 3 && h ? both(unit('day', d), unit('hour', h)) : unit('day', d);
}

export const age = (v: string, now = wall()) => (daysTo(v, now) < 0 ? unit('day', -daysTo(v, now)) : relative().format(0, 'day'));
export const quietDays = (v: string, now = wall()) => Math.max(0, -daysTo(v, now));
export const stalled = (v: string | null | undefined, days = 14) => !!v && quietDays(v) > days;

const monthShort = new Intl.DateTimeFormat('en-US', { month: 'short', timeZone: 'UTC' });
const monthLong = new Intl.DateTimeFormat('en-US', { month: 'long', timeZone: 'UTC' });
export const monthName = (m: number, long = false) => (long ? monthLong : monthShort).format(new Date(Date.UTC(2000, m - 1, 1)));
export const quarterStart = (d: Date, fiscal: number) => new Date(d.getFullYear(), d.getMonth() - ((d.getMonth() + 13 - fiscal) % 3), 1);

export function money(minor: number, currency = 'USD', digits = 2, exact = false): string {
  if (exact && minor % 10 ** digits) return inLang('moneyExact' + currency, l => new Intl.NumberFormat(l, { style: 'currency', currency, minimumFractionDigits: digits, maximumFractionDigits: digits })).format(minor / 10 ** digits);
  return inLang('money' + currency, l => new Intl.NumberFormat(l, { style: 'currency', currency, maximumFractionDigits: 0 })).format(Math.round(minor / 10 ** digits));
}

export function short(minor: number, currency = 'USD', digits = 2): string {
  const v = minor / 10 ** digits;
  return Math.abs(v) < 1000 ? money(minor, currency, digits) : inLang('short' + currency + (Math.abs(v) < 1e6), l => new Intl.NumberFormat(l, { style: 'currency', currency, notation: 'compact', maximumFractionDigits: Math.abs(v) < 1e6 ? 0 : 1, minimumFractionDigits: Math.abs(v) < 1e6 ? 0 : 1 })).format(v);
}

export const monthIn = (v: string, year = false) =>
  inLang('month' + year, l => new Intl.DateTimeFormat(l, year ? { month: 'short', year: 'numeric' } : { month: 'short' })).format(new Date(+v.slice(0, 4), +v.slice(5, 7) - 1, 1));

export const figureNum = (v: number, full = false) =>
  Math.abs(v) >= 10000 && !full ? inLang('compact', l => new Intl.NumberFormat(l, { notation: 'compact', maximumFractionDigits: 1 })).format(v) : num(v);

export const num = (v: number) => inLang('num', l => new Intl.NumberFormat(l, { maximumFractionDigits: 2 })).format(v);
export const pct = (v: number) => inLang('pct', l => new Intl.NumberFormat(l, { style: 'percent', maximumFractionDigits: 0 })).format(v);
export const list = (items: string[]) => inLang('list', l => new Intl.ListFormat(l, { type: 'conjunction' })).format(items);
export const collate = (a: string, b: string) => inLang('collate', l => new Intl.Collator(l, { numeric: true, sensitivity: 'base' })).compare(a, b);
export const fold = (s: string) => s.normalize('NFD').replace(/\p{M}/gu, '').replace(/ł/g, 'l').replace(/Ł/g, 'L').toLocaleLowerCase(lang());
export const weekStarts = (company?: number) => company ?? inLang('week', l => ((new Intl.Locale(l) as any).getWeekInfo?.() ?? (new Intl.Locale(l) as any).weekInfo)?.firstDay ?? 1);
export const plural = (n: number, one: string, many = one + 's') => `${num(n)} ${n === 1 ? one : many}`;
export const brief = (name: unknown) => { const n = String(name ?? ''); return n.length > 28 ? n.slice(0, 27).trimEnd() + '…' : n; };
export const lower = (s: string) => s.charAt(0).toLowerCase() + s.slice(1);
export const first = (name: string) => (/[\u3040-\u30ff\u3400-\u9fff\uac00-\ud7af]/.test(name) ? name.trim() : name.trim().split(/\s+/)[0] ?? '');
