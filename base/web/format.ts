import { daysTo, inLang, order, toDate, wall } from './format-shell';
import { lang, t } from './i18n';

export * from './format-shell';

export const isoDay = (d: Date) => `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;
export const today = (on = 0) => { const d = wall(); return isoDay(new Date(d.getFullYear(), d.getMonth(), d.getDate() + on)); };

const clock = () => inLang('clock', l => new Intl.DateTimeFormat(l, { hour: 'numeric', minute: '2-digit' }));
const weekday = () => inLang('weekday', l => new Intl.DateTimeFormat(l, { weekday: 'short' }));
const weekdayLong = () => inLang('weekdayLong', l => new Intl.DateTimeFormat(l, { weekday: 'long' }));
const hourOnly = () => inLang('hourOnly', l => new Intl.DateTimeFormat(l, { hour: 'numeric' }));
export const dated = (l: string) => (order === 'iso' ? 'sv' : order && l === 'en' ? 'en-GB' : l);
const monthDay = () => inLang('monthDay' + order, l => new Intl.DateTimeFormat(order === 'iso' ? l : dated(l), { month: 'short', day: 'numeric' }));
const full = () => inLang('full' + order, l => new Intl.DateTimeFormat(dated(l), order === 'iso' ? { dateStyle: 'short' } : { month: 'short', day: 'numeric', year: 'numeric' }));
export const relative = () => inLang('relative', l => new Intl.RelativeTimeFormat(l, { numeric: 'auto' }));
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

/** How long since a moment, by the clock: the hours of today and yesterday, then whole days. */
export function waited(v: string) {
  const minutes = Math.max(1, (Date.now() - Date.parse(v)) / 60_000);
  return minutes < 1440 ? span(minutes) : unit('day', Math.floor(minutes / 1440));
}
export const age = (v: string, now = wall()) => (daysTo(v, now) < 0 ? unit('day', -daysTo(v, now)) : relative().format(0, 'day'));

export const weekdayLetter = (d: number) => inLang('weekdayLetter', l => new Intl.DateTimeFormat(l, { weekday: 'narrow' })).format(new Date(2023, 0, 1 + d)) as string;
export const monthName = (m: number, long = false) => inLang('monthName' + long, l => new Intl.DateTimeFormat(l, { month: long ? 'long' : 'short' })).format(new Date(2000, m - 1, 1)) as string;
export const quarterStart = (d: Date, fiscal: number) => new Date(d.getFullYear(), d.getMonth() - ((d.getMonth() + 13 - fiscal) % 3), 1);

export const monthIn = (v: string, year = false) =>
  inLang('month' + year, l => new Intl.DateTimeFormat(l, year ? { month: 'short', year: 'numeric' } : { month: 'short' })).format(new Date(+v.slice(0, 4), +v.slice(5, 7) - 1, 1));

export const figureNum = (v: number, full = false) =>
  Math.abs(v) >= 10000 && !full ? inLang('compact', l => new Intl.NumberFormat(l, { notation: 'compact', maximumFractionDigits: 1 })).format(v) : num(v);

export const num = (v: number) => inLang('num', l => new Intl.NumberFormat(l, { maximumFractionDigits: 2 })).format(v);
export const pct = (v: number) => inLang('pct', l => new Intl.NumberFormat(l, { style: 'percent', maximumFractionDigits: 0 })).format(v);
export const list = (items: string[]) => inLang('list', l => new Intl.ListFormat(l, { type: 'conjunction' })).format(items);
const byItself = 'flow: ';
/** What did it, where that wasn't a person's own hand: a flow by its name, as everywhere. */
export const doer = (through?: string | null) => (through?.startsWith(byItself) ? flowNamed(through.slice(byItself.length)) : through ?? '');
export const flowNamed = (flow: string) => t('flow.named', '“{flow}”', { flow });
export const either = (items: string[]) => inLang('either', l => new Intl.ListFormat(l, { type: 'disjunction' })).format(items);
export const collate = (a: string, b: string) => inLang('collate', l => new Intl.Collator(l, { numeric: true, sensitivity: 'base' })).compare(a, b);
export const fold = (s: string) => s.normalize('NFD').replace(/\p{M}/gu, '').replace(/ł/g, 'l').replace(/Ł/g, 'L').toLocaleLowerCase(lang());
export const brief = (name: unknown) => { const n = String(name ?? ''); return n.length > 28 ? n.slice(0, 27).trimEnd() + '…' : n; };
export const lower = (s: string) => s.charAt(0).toLowerCase() + s.slice(1);
export const first = (name: string) => (/[\u3040-\u30ff\u3400-\u9fff\uac00-\ud7af]/.test(name) ? name.trim() : name.trim().split(/\s+/)[0] ?? '');
