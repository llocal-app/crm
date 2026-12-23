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

// A day without its year is the next to come, or one not a month gone. This year's would be taken for next year's, unseen.
const yearOf = (m: number, d: number, now: Date) => [-1, 0, 1].map(n => now.getFullYear() + n).find(y => new Date(y, m, d) > now)!;

// A month or a quarter is the one that is not over yet, and comes to its first day, or to its last where something ends.
function dayInside(t: string, now: Date, ends: boolean) {
  const q = /^(?:(\d{4})[ -]?)?q([1-4])(?:[ /-]?(\d{4}))?$/.exec(t), on = /^(\d{4})-(\d{1,2})$/.exec(t), named = /^(\p{L}{3,})\.?(?: (\d{4}))?$/u.exec(t);
  const word = named && [...monthWords()].find(([k]) => k.startsWith(named[1]))?.[1];
  const [year, m, span] = q ? [q[1] ?? q[3], 3 * +q[2] - 2, 3] : on ? [on[1], +on[2], 1] : word ? [named[2], word, 1] : [undefined, 0, 1];
  if (m < 1 || m > 12) return undefined;
  const last = (y: number) => new Date(y, m - 1 + span, 0), y = year ? +year : now.getFullYear() + +(last(now.getFullYear()) < new Date(now.getFullYear(), now.getMonth(), now.getDate()));
  return isoDay(ends ? last(y) : new Date(y, m - 1, 1));
}

export function dayOf(text: string, ends = false, now = wall()): string | null | undefined {
  const t = text.trim().toLocaleLowerCase(lang()).replace(/,/g, ' ').replace(/\s+/g, ' ');
  if (!t) return null;
  const shift = [-1, 0, 1].find(n => t === relative().format(n, 'day').toLocaleLowerCase(lang()) || t === ['yesterday', 'today', 'tomorrow'][n + 1]);
  if (shift !== undefined) return isoDay(new Date(now.getFullYear(), now.getMonth(), now.getDate() + shift));
  const later = (days: number, months = 0) => isoDay(new Date(now.getFullYear(), now.getMonth() + months, now.getDate() + days));
  const weekday = weekdays().get(t.replace(/\.$/, '')), on = /^([+-]) ?(\d{1,3}) ?([dwm])$/.exec(t);
  if (weekday !== undefined) return later((weekday - now.getDay() + 6) % 7 + 1);
  if (on) { const n = +(on[1] + on[2]); return on[3] === 'm' ? later(0, n) : later(on[3] === 'w' ? 7 * n : n); }
  const month = (w: string) => monthWords().get(w) ?? [...monthWords()].find(([k]) => k.length >= 3 && k.startsWith(w.slice(0, 3)))?.[1] ?? 0;
  let x: RegExpExecArray | null, y = '', m = 0, d = 0;
  if ((x = /^(\d{4})-(\d{1,2})-(\d{1,2})$/.exec(t))) [y, m, d] = [x[1], +x[2], +x[3]];
  else if ((x = /^(\d{1,2})[/.](\d{1,2})(?:[/.](\d{2}|\d{4}))?$/.exec(t))) [m, d, y] = dayFirst() ? [+x[2], +x[1], x[3]] : [+x[1], +x[2], x[3]];
  else if ((x = /^(\p{L}{3,})\.? (\d{1,2})(?: (\d{4}))?$/u.exec(t))) [m, d, y] = [month(x[1]), +x[2], x[3]];
  else if ((x = /^(\d{1,2})\.? (\p{L}{3,})\.?(?: (\d{4}))?$/u.exec(t))) [d, m, y] = [+x[1], month(x[2]), x[3]];
  else return dayInside(t, now, ends);
  const at = new Date(y ? +y + (y.length === 2 ? 2000 : 0) : yearOf(m, d, now), m - 1, d);
  return m >= 1 && at.getMonth() === m - 1 && at.getDate() === d ? isoDay(at) : undefined;
}
