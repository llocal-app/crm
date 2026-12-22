import { hourOf, list } from '../format';
import { lang, t } from '../i18n';
import type { Detail } from '../setup/api';

export type Every = 'hour' | 'day' | 'week' | 'month' | 'cron';
export interface Times { every: Every; hour: number; minute: number; days: number[]; day: number; line: string }

export function simple(d: Detail): Times {
  const out: Times = { every: 'day', hour: d.hour ?? 0, minute: d.minute ?? 0, days: [1], day: 1, line: d.cron ?? '' };
  if (!d.cron) return out;
  const [minute, hour, day, month, week] = d.cron.trim().split(/\s+/), n = (x: string) => /^\d+$/.test(x);
  if (!n(minute) || month !== '*') return { ...out, every: 'cron' };
  if (hour === '*' && day === '*' && week === '*') return { ...out, every: 'hour', minute: +minute };
  const at = { ...out, hour: +hour, minute: +minute };
  if (!n(hour)) return { ...out, every: 'cron' };
  if (day === '*' && /^[0-6](-[0-6])?(,[0-6](-[0-6])?)*$/.test(week)) return { ...at, every: 'week', days: week.split(',').flatMap(r => { const [from, to = from] = r.split('-').map(Number); return [0, 1, 2, 3, 4, 5, 6].filter(d => d >= from && d <= to); }) };
  if (n(day) && week === '*') return { ...at, every: 'month', day: +day };
  return { ...at, every: day === '*' && week === '*' ? 'day' : 'cron' };
}

export function detailed(x: Times): Pick<Detail, 'cron' | 'hour' | 'minute'> {
  const at = `${x.minute} ${x.hour}`;
  switch (x.every) {
    case 'day': return { cron: undefined, hour: x.hour, minute: x.minute };
    case 'hour': return { cron: `${x.minute} * * * *`, hour: undefined, minute: undefined };
    case 'week': return { cron: `${at} * * ${[...x.days].sort().join(',')}`, hour: undefined, minute: undefined };
    case 'month': return { cron: `${at} ${x.day} * *`, hour: undefined, minute: undefined };
  }
  return { cron: x.line, hour: undefined, minute: undefined };
}

export const dayName = (d: number, style: 'short' | 'long' = 'short') => new Intl.DateTimeFormat(lang(), { weekday: style, timeZone: 'UTC' }).format(new Date(Date.UTC(2023, 0, 1 + d)));

export function timesSaid(x: Times, first: boolean): string {
  const time = hourOf(x.hour * 60 + x.minute), way = first ? 'yes' : 'no';
  switch (x.every) {
    case 'hour': return t('flow.times.hour', '{first, select, yes {Every} other {every}} hour at {minute} past', { first: way, minute: x.minute });
    case 'week': return `${x.days}` === '1,2,3,4,5' ? t('flow.times.workdays', 'Monday to Friday at {time}', { time }) : t('flow.times.week', '{first, select, yes {Every} other {every}} {days} at {time}', { first: way, days: list(x.days.map(d => dayName(d, 'long'))), time });
    case 'month': return t('flow.times.month', '{first, select, yes {On} other {on}} day {day} of the month at {time}', { first: way, day: x.day, time });
    case 'cron': return x.line;
  }
  return t('flow.times.day', '{first, select, yes {Every} other {every}} day at {time}', { first: way, time });
}
