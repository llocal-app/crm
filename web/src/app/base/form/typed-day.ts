import { dated, inLang, isoDay, relative, wall } from '../format';
import { lang } from '../i18n';

const monthWords = () => inLang('months', l => {
  const out = new Map<string, number>();
  for (const loc of new Set(['en', l])) for (const month of ['short', 'long'] as const) {
    const f = new Intl.DateTimeFormat(loc, { month });
    for (let m = 0; m < 12; m++) out.set(f.format(new Date(2026, m, 1)).toLocaleLowerCase(loc).replace(/\.$/, ''), m + 1);
  }
  return out;
});
const weekdays = () => inLang('weekdays', l => {
  const out = new Map<string, number>();
  for (const loc of new Set(['en', l])) for (const weekday of ['short', 'long'] as const) {
    const f = new Intl.DateTimeFormat(loc, { weekday });
    for (let d = 0; d < 7; d++) out.set(f.format(new Date(2026, 1, 1 + d)).toLocaleLowerCase(loc).replace(/\.$/, ''), d);
  }
  return out;
});
const dayFirst = () => inLang('dayFirst' + dated(lang()), l => new Intl.DateTimeFormat(dated(l)).formatToParts(new Date(2026, 11, 6)).find(p => p.type === 'day' || p.type === 'month')!.type === 'day');

export function dayOf(text: string, now = wall()): string | null | undefined {
  const t = text.trim().toLocaleLowerCase(lang()).replace(/,/g, ' ').replace(/\s+/g, ' ');
  if (!t) return null;
  const shift = [-1, 0, 1].find(n => t === relative().format(n, 'day').toLocaleLowerCase(lang()) || t === ['yesterday', 'today', 'tomorrow'][n + 1]);
  if (shift !== undefined) return isoDay(new Date(now.getFullYear(), now.getMonth(), now.getDate() + shift));
  const later = (days: number, months = 0) => isoDay(new Date(now.getFullYear(), now.getMonth() + months, now.getDate() + days));
  const weekday = weekdays().get(t.replace(/\.$/, '')), on = /^([+-]) ?(\d{1,3}) ?([dwm])$/.exec(t);
  if (weekday !== undefined) return later((weekday - now.getDay() + 6) % 7 + 1);
  if (on) { const n = +(on[1] + on[2]); return on[3] === 'm' ? later(0, n) : later(on[3] === 'w' ? 7 * n : n); }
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
