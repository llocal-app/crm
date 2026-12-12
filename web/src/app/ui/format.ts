import { HttpErrorResponse } from '@angular/common/http';
import { Pipe, PipeTransform } from '@angular/core';

// How the app writes days, times, durations, numbers, money and counts: one way everywhere, in
// the reader's own locale and time zone. Screens use these pipes, never Angular's date or
// number pipes and never a format of their own. A day is "2026-12-31", a time of day "14:30"
// (both local wall time, as a person chose them), a moment the server's UTC timestamp, a
// duration whole minutes.

const DAY = 86_400_000;

/** A day ("2026-12-12") or a moment ("2026-12-12T09:30:00Z") as a Date in local time. */
export function toDate(value: string): Date {
  const day = /^(\d{4})-(\d{2})-(\d{2})$/.exec(value);
  return day ? new Date(+day[1], +day[2] - 1, +day[3]) : new Date(value);
}

/** A Date as a day, "2026-12-12". */
export function dayOf(d: Date): string {
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;
}

/** Today, "2026-12-12": what a day column and a date input take. */
export function today(): string {
  return dayOf(new Date());
}

/** The day n days after day (n may be negative). */
export function addDays(day: string, n: number): string {
  const d = toDate(day);
  d.setDate(d.getDate() + n);
  return dayOf(d);
}

/** The Monday of day's week. */
export function weekStart(day: string): string {
  return addDays(day, -((toDate(day).getDay() + 6) % 7));
}

/** The first day of day's month. */
export function monthStart(day: string): string {
  return day.slice(0, 8) + '01';
}

function daysFromToday(d: Date): number {
  return Math.round((toDate(dayOf(d)).getTime() - toDate(today()).getTime()) / DAY);
}

/**
 * A day: "Today", "Tomorrow", "Yesterday", "Thu, Dec 3", or "Dec 3, 2025" in another year.
 * After a word, in a sentence: {{ item.due | day: 'mid' }} gives "today", "tomorrow".
 */
@Pipe({ name: 'day' })
export class DayPipe implements PipeTransform {
  transform(value: string | null | undefined, place: 'start' | 'mid' = 'start'): string {
    if (!value) return '';
    const d = toDate(value);
    const near = ['Yesterday', 'Today', 'Tomorrow'][daysFromToday(d) + 1];
    if (near) return place === 'mid' ? near.toLowerCase() : near;
    const thisYear = d.getFullYear() === new Date().getFullYear();
    return d.toLocaleDateString(undefined, thisYear ? { weekday: 'short', month: 'short', day: 'numeric' } : { year: 'numeric', month: 'short', day: 'numeric' });
  }
}

/** A month: "November 2026", from any day in it. {{ month | month }} */
@Pipe({ name: 'month' })
export class MonthPipe implements PipeTransform {
  transform(value: string | null | undefined): string {
    return value ? toDate(value.slice(0, 7) + '-01').toLocaleDateString(undefined, { month: 'long', year: 'numeric' }) : '';
  }
}

/** A time of day a person chose, "14:30", as "2:30 PM". {{ booking.time | clock }} */
@Pipe({ name: 'clock' })
export class ClockPipe implements PipeTransform {
  transform(value: string | null | undefined): string {
    return value ? new Date(2000, 0, 1, +value.slice(0, 2), +value.slice(3, 5)).toLocaleTimeString(undefined, { hour: 'numeric', minute: '2-digit' }) : '';
  }
}

/** A moment the server recorded: "2:05 PM" today, else "Thu, Dec 3, 2:05 PM". At {{ item.created_at | time }} */
@Pipe({ name: 'time' })
export class TimePipe implements PipeTransform {
  transform(value: string | null | undefined): string {
    if (!value) return '';
    const d = toDate(value);
    const clock = d.toLocaleTimeString(undefined, { hour: 'numeric', minute: '2-digit' });
    return daysFromToday(d) === 0 ? clock : `${new DayPipe().transform(dayOf(d))}, ${clock}`;
  }
}

/** How long ago, after a word: "just now", "5 minutes ago", "3 hours ago", then the day. Added {{ item.created_at | ago }} */
@Pipe({ name: 'ago' })
export class AgoPipe implements PipeTransform {
  transform(value: string | null | undefined): string {
    if (!value) return '';
    const minutes = Math.round((Date.now() - toDate(value).getTime()) / 60_000);
    const words = new Intl.RelativeTimeFormat(undefined, { numeric: 'auto' });
    if (minutes < 1) return 'just now';
    if (minutes < 60) return words.format(-minutes, 'minute');
    if (minutes < 12 * 60) return words.format(-Math.round(minutes / 60), 'hour');
    return new DayPipe().transform(dayOf(toDate(value)), 'mid');
  }
}

/** A duration in whole minutes: "45 min", "1 h", "1 h 30 min". {{ service.minutes | duration }} */
@Pipe({ name: 'duration' })
export class DurationPipe implements PipeTransform {
  transform(minutes: number | null | undefined): string {
    if (minutes == null) return '';
    const h = Math.floor(minutes / 60), m = minutes % 60;
    return [h ? `${h} h` : '', m || !h ? `${m} min` : ''].filter(Boolean).join(' ');
  }
}

/** A number, grouped, with at most `digits` decimals: 1,284.5. {{ total | num }} */
@Pipe({ name: 'num' })
export class NumPipe implements PipeTransform {
  transform(value: number | null | undefined, digits = 2): string {
    return value == null ? '' : value.toLocaleString(undefined, { maximumFractionDigits: digits });
  }
}

/** A change, with its sign: "+4", "−3", "0". {{ change | signed }} */
@Pipe({ name: 'signed' })
export class SignedPipe implements PipeTransform {
  transform(value: number | null | undefined): string {
    if (value == null) return '';
    const n = Math.abs(value).toLocaleString(undefined, { maximumFractionDigits: 2 });
    return value > 0 ? `+${n}` : value < 0 ? `−${n}` : n;
  }
}

/** An amount of money: $1,284.50. {{ price | money }}, {{ price | money: 'EUR' }}, or whole: {{ total | money: 'USD' : 0 }} */
@Pipe({ name: 'money' })
export class MoneyPipe implements PipeTransform {
  transform(value: number | null | undefined, currency = 'USD', digits?: number): string {
    return value == null ? '' : value.toLocaleString(undefined, { style: 'currency', currency, minimumFractionDigits: digits, maximumFractionDigits: digits });
  }
}

/** A count of things: "No items", "1 item", "12 items". {{ n | count: 'item' }}, or {{ n | count: 'person': 'people' }} */
@Pipe({ name: 'count' })
export class CountPipe implements PipeTransform {
  transform(n: number, one: string, many = one + 's'): string {
    return n === 0 ? `No ${many}` : `${n.toLocaleString()} ${n === 1 ? one : many}`;
  }
}

/** A record's name in a sentence: in curly quotes, cut at 28 characters. `Deleted ${quote(item.title)}` */
export function quote(name: string): string {
  return `“${name.length > 28 ? name.slice(0, 27).trimEnd() + '…' : name}”`;
}

/** A sentence for the person that the page itself says, as said() gives it: throw new Sentence('..'). */
export class Sentence extends Error {}

/** A file's size: "830 KB", "2.4 MB". {{ file.size | bytes }} */
@Pipe({ name: 'bytes' })
export class BytesPipe implements PipeTransform {
  transform(n: number): string {
    if (n < 1024) return `${n} bytes`;
    if (n < 1024 * 1024) return `${Math.round(n / 1024).toLocaleString()} KB`;
    return `${(n / 1024 / 1024).toLocaleString(undefined, { maximumFractionDigits: 1 })} MB`;
  }
}

/** The sentence a failed call came back with: the server's own words, or what to do. */
export function said(e: unknown): string {
  if (e instanceof Sentence) return e.message;
  if (e instanceof HttpErrorResponse) {
    if (typeof e.error === 'string' && e.error.trim() && e.status < 500) return e.error.trim();
    if (e.status === 0) return "Couldn’t reach the app. Check your connection, then try again.";
  }
  return "That didn’t work. Try again in a moment.";
}
