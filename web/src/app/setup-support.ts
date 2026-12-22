import { t } from './i18n';
import { Component, ViewEncapsulation, computed, inject, signal } from '@angular/core';
import { RouterLink } from '@angular/router';
import { Api, Rec, refusal } from './api';
import { Dialog } from './crm/form';
import { hourSpan, span, zoneLabel } from './crm/format';
import { Add, Face, Glyph, Info, Late, Was } from './crm/marks';
import { LinkMark } from './crm/marks-setup';
import { Held, Mailbox, Policy, Schedule, Support, mailStands, practice } from './crm/support';
import { Hours } from './setup-api';
import { clock } from './setup-company';
import { Toasts, quote } from './ui';

const names = ['Sun', 'Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat'];
type Metric = 'first_reply_minutes' | 'next_reply_minutes' | 'resolution_minutes';
const clocks: [Metric, string][] = [['first_reply_minutes', 'First reply'], ['next_reply_minutes', 'Each later reply'], ['resolution_minutes', 'Solved']];

/** How long, as it is typed: "30m", "2h", "1h 30m", "2d"; a bare number is minutes. Undefined when it is no length. */
export function minutesOf(text: string): number | null | undefined {
  const t = text.trim().toLowerCase();
  if (!t) return null;
  if (/^\d+$/.test(t)) return +t;
  const m = /^(?:(\d+)\s*d)?\s*(?:(\d+)\s*h)?\s*(?:(\d+)\s*m)?$/.exec(t);
  const n = m ? +(m[1] ?? 0) * 1440 + +(m[2] ?? 0) * 60 + +(m[3] ?? 0) : 0;
  return n > 0 ? n : undefined;
}
/** Where a clock that starts at a moment runs, and when it runs out: only in the hours given, or around the clock with none. Moments are minutes from the midnight that starts a day of the week. */
export function runs(hours: Hours[] | null, firstDay: number, start: number, need: number): { parts: [number, number][]; end: number } {
  if (!hours) return { parts: [[start, start + need]], end: start + need };
  const parts: [number, number][] = [];
  let t = start, left = need;
  for (let day = Math.floor(start / 1440); left > 0 && day < 90; day++) {
    for (const h of hours.filter(x => x.weekday === (firstDay + day) % 7).sort((a, b) => a.from_minute - b.from_minute)) {
      const from = Math.max(t, day * 1440 + h.from_minute), to = day * 1440 + h.to_minute, take = Math.min(left, to - from);
      if (take <= 0) continue;
      parts.push([from, from + take]);
      left -= take;
      t = from + take;
      if (!left) break;
    }
  }
  return { parts, end: t };
}
/** A stretch of the picture's axis: open time at its full width, a closed stretch (a night, a weekend) squeezed to a sliver, since no clock runs in it. */
export interface Stretch { from: number; to: number; x: number; w: number; open: boolean }
export function axis(hours: Hours[] | null, firstDay: number, days: number): Stretch[] {
  if (!hours) return Array.from({ length: days }, (_, k) => ({ from: k * 1440, to: (k + 1) * 1440, x: k * 1440, w: 1440, open: true }));
  const out: Stretch[] = [], shut = (from: number, to: number, x: number) => ({ from, to, x, w: to - from >= 1440 ? 150 : 70, open: false });
  let t = 0, x = 0;
  for (let d = 0; d < days; d++) {
    for (const h of hours.filter(o => o.weekday === (firstDay + d) % 7).sort((a, b) => a.from_minute - b.from_minute)) {
      const from = d * 1440 + h.from_minute, to = d * 1440 + h.to_minute;
      if (from > t) x += out[out.push(shut(t, from, x)) - 1].w;
      if (to > t) x += out[out.push({ from: Math.max(from, t), to, x, w: to - Math.max(from, t), open: true }) - 1].w;
      t = Math.max(t, to);
    }
  }
  if (t < days * 1440) out.push(shut(t, days * 1440, x));
  return out;
}
/** Where a moment stands on the axis, and the moment a place on it is. */
const place = (a: Stretch[], t: number) => { const s = a.find(z => t <= z.to) ?? a.at(-1)!; return s.x + (Math.max(0, Math.min(t, s.to) - s.from) / (s.to - s.from)) * s.w; };
const momentAt = (a: Stretch[], x: number) => { const s = a.find(z => x <= z.x + z.w) ?? a.at(-1)!; return s.from + (Math.max(0, x - s.x) / s.w) * (s.to - s.from); };
/** Which cases a promise fits, where it is one of the plain kinds: every case, or one value of a picklist. */
const fits = (criteria: string) => {
  const m = /^ISPICKVAL\((\w+),\s*"([^"]*)"\)$/.exec(criteria.trim());
  return !criteria.trim() ? { field: '', value: '' } : m ? { field: m[1], value: m[2] } : undefined;
};

/**
 * Response times: each promise drawn as what it means. A week with the hours it counts (each
 * case's own, drawn as the default's, or hours it names); a case arriving at a moment that can
 * be dragged; and its clocks as lengths from there, solid where a clock runs and a thread where
 * it stops, each ending at the hour the promise runs out. Under them the way to the holidays,
 * which are kept with the business hours.
 */
@Component({
  selector: 'app-setup-promises',
  styleUrl: './crm/support-setup.css',
  encapsulation: ViewEncapsulation.None,
  imports: [Dialog, Glyph, Info, Late, RouterLink, Was],
  template: `
    <header class="su-head"><h1>Response times</h1><crm-info text="A case takes the first promise it fits, top to bottom. Its clocks stop while it is Pending or On hold, and run again when the customer writes." />
      @if (all()) {<button type="button" class="btn" [class.primary]="!dirty()" (click)="add()"><crm-i m="new" [s]="18" />New promise</button>}
    </header>
    @if (failed()) {
      <div class="state" role="alert"><span class="lg"><crm-i m="failed" [s]="24" /></span><h2>The promises didn’t load</h2><p>{{ failed() }}</p><button type="button" class="btn" (click)="load()"><crm-i m="refresh" [s]="18" />Try again</button></div>
    } @else if (!all()) {
      <div class="card sl skel-c" role="status" aria-label="Loading"><span class="skel" [style.width.%]="30"></span><span class="skel block"></span></div>
    } @else {
      @if (!schedules().length) {
        <p class="attn1"><crm-i m="date" [s]="18" /><span>{{ t('promises.no_hours', 'There are no business hours yet, so every clock runs around the clock.') }}</span><a class="btn sm" routerLink="/setup/hours">{{ t('promises.set_hours', 'Set the hours') }}</a></p>
      }
      @for (p of all(); track p.id; let i = $index) {
        <section class="card sl" [class.off]="!p.is_active" [attr.aria-label]="p.name || 'New promise'">
          <div class="sl-h">
            <input class="sl-name" aria-label="Name" placeholder="Name" [value]="p.name" #n (input)="set(p, { name: n.value })" [class.invalid]="wrong()[p.id]?.['name']" />
            <span class="soft">for</span>
            <label class="chip pickc"><select aria-label="Which cases it fits" #w (change)="fit(p, w.value)">
              <option value="" [selected]="kind(p) === ''">{{ i === all()!.length - 1 && all()!.length > 1 ? 'every other case' : 'every case' }}</option>
              @for (o of choices(); track o.key) {<option [value]="o.key" [selected]="kind(p) === o.key">{{ o.label }}</option>}
              @if (kind(p) === 'formula') {<option value="formula" selected>cases that fit a formula</option>}
            </select><crm-i m="opens" [s]="12" [b]="true" /></label>
            <span class="grow"></span>
            <div class="seg sl-when" role="radiogroup" aria-label="When its clocks run" [title]="schedules().length ? '' : t('promises.hours_first', 'Set the business hours first')">
              <button type="button" role="radio" [class.on]="!p.business_hours" [attr.aria-checked]="!p.business_hours" (click)="set(p, { business_hours: false, business_hours_id: null })">24/7</button>
              <button type="button" role="radio" [class.on]="p.business_hours" [attr.aria-checked]="p.business_hours" [disabled]="!schedules().length" (click)="set(p, { business_hours: true })">Business hours</button>
            </div>
            @if (p.business_hours && schedules().length > 1) {
              <label class="chip pickc"><select [attr.aria-label]="t('promises.which_hours', 'Which business hours')" #bh (change)="set(p, { business_hours_id: bh.value ? +bh.value : null })"><option value="" [selected]="!p.business_hours_id">{{ t('promises.case_hours', 'each case’s own') }}</option>@for (s of schedules(); track s.id) {<option [value]="s.id" [selected]="s.id === p.business_hours_id">{{ s.name }}</option>}</select><crm-i m="opens" [s]="12" [b]="true" /></label>
            }
            <label class="swl">On<input type="checkbox" role="switch" class="swi" [checked]="p.is_active" (change)="set(p, { is_active: $any($event.target).checked })" /></label>
            <button type="button" class="btn quiet sm icon" [attr.aria-label]="'Remove ' + p.name" title="Remove" (click)="removing.set(p)"><crm-i m="delete" [s]="16" /></button>
          </div>
          @if (kind(p) === 'formula') {<input class="in sl-f" aria-label="Formula" [value]="p.criteria" #f (input)="set(p, { criteria: f.value })" [class.invalid]="wrong()[p.id]?.['criteria']" />}
          @for (e of problems(p); track e) {<p class="field-error" role="alert"><crm-late>{{ e }}</crm-late></p>}
          <div class="sl-pic">
            <div class="sl-labels">
              @for (c of clocks; track c[0]) {
                <label class="sl-l"><span>{{ c[1] }} within@if (was(p, c[0]); as old) {<crm-was class="sl-was" [old]="old" />}</span><input class="sl-len" [attr.aria-label]="c[1] + ' within'" placeholder="none" [value]="p[c[0]] == null ? '' : long(p, p[c[0]]!)" #len (change)="length(p, c[0], len)" [class.invalid]="wrong()[p.id]?.[c[0]]" />
                  @if (drawn(p, c[0]); as d) {<b>by {{ moment(d.end) }}</b>}
                </label>
              }
            </div>
            <div class="sl-track">
              <div class="sl-days" aria-hidden="true">@for (d of dayMarks(p); track $index) {<span [class.shut]="d.shut" [style.left.%]="d.x" [style.width.%]="d.w">{{ d.label }}</span>}</div>
              <div class="sl-rows" #rows>
                <div class="sl-ground" aria-hidden="true">@for (z of axisOf(p); track z.from) {<i [class.shut]="!z.open" [style.left.%]="left(p, z.x)" [style.width.%]="pct(p, z.w)">@if (z.open && z.from < 1440 && hoursOf(p)) {<small>{{ hour(z.from) }}</small><small>{{ hour(z.to) }}</small>}</i>}</div>
                <button type="button" class="sl-at" role="slider" [style.left.%]="at(p, arrives())" aria-label="When the case arrives" [attr.aria-valuenow]="arrives()" aria-valuemin="0" aria-valuemax="10065" [attr.aria-valuetext]="moment(arrives())" (pointerdown)="grab($event, p, rows)" (keydown)="nudge($event)"><span>{{ moment(arrives()) }}</span></button>
                @for (c of clocks; track c[0]) {
                  <div class="sl-bar" role="img" [attr.aria-label]="drawn(p, c[0]) ? c[1] + ' by ' + moment(drawn(p, c[0])!.end) : c[1] + ': no promise'">
                    <small class="sl-cap only-phone">{{ c[1] }}</small>
                    @if (drawn(p, c[0]); as d) {
                      <i class="thread" [style.left.%]="at(p, arrives())" [style.width.%]="at(p, d.end) - at(p, arrives())"></i>
                      @for (part of d.parts; track part[0]) {<i class="runs" [style.left.%]="at(p, part[0])" [style.width.%]="at(p, part[1]) - at(p, part[0])"></i>}
                      <i class="ends" [style.left.%]="at(p, d.end)"></i>
                    }
                  </div>
                }
              </div>
            </div>
          </div>
          <div class="sl-foot"><span class="sl-key"><i class="runs"></i>the clock runs</span>@if (waits(p)) {<span class="sl-key"><i class="thread"></i>it waits</span>}@if (hoursOf(p)) {<span class="sl-key"><i class="shut"></i>closed</span>}<span class="grow"></span>
            <label class="sl-warn">Warn<input class="sl-len" aria-label="Warn this long before" [value]="span(p.warning_minutes)" #wn (change)="warn(p, wn)" />before</label>
          </div>
        </section>
      } @empty {
        <div class="state"><span class="lg"><crm-i m="promise" [s]="24" /></span><h2>No promise yet</h2><p>Say how soon a case is answered and solved. Each case then carries a clock, and whoever has it is told before it runs out.</p><button type="button" class="btn primary" (click)="add()">Make the first promise</button></div>
      }

      <a class="card smail sm-held" routerLink="/setup/hours">
        <crm-i m="date" [s]="20" /><div><h2>{{ t('promises.holidays', 'Holidays') }}</h2><p class="soft">{{ t('promises.holidays_where', 'No clock runs on them. They are kept with the business hours, each set its own.') }}</p></div>
        <span class="sm-n">{{ t('promises.holiday_count', '{n, plural, =0 {None} one {# holiday} other {# holidays}}', { n: holidays() }) }}</span><crm-i m="go" [s]="16" [b]="true" />
      </a>
      @if (dirty()) {
        <div class="savebar" role="status"><span class="meta">Not saved</span><button type="button" class="btn quiet" (click)="undo()">Undo</button><button type="button" class="btn primary" [disabled]="busy()" (click)="save()">Save</button></div>
      }
      <crm-dialog [open]="!!removing()" (closed)="removing.set(undefined)">
        <h2 head>Remove {{ quote(removing()?.name ?? '') }}?</h2>
        <div class="dialog-body"><p>Its cases are fitted to the promises that remain, and their clocks are worked out again.</p></div>
        <footer class="dialog-foot"><button type="button" class="btn" (click)="removing.set(undefined)">Keep it</button><button type="button" class="btn ink" (click)="remove()">Remove</button></footer>
      </crm-dialog>
    }
  `,
})
export class SetupPromises {
  protected readonly api = inject(Api);
  private readonly desk = inject(Support);
  private readonly toasts = inject(Toasts);
  protected readonly t = t;
  protected readonly names = names;
  protected readonly clocks = clocks;
  protected readonly span = span;
  /** A promise's length as it is written: in hours where it counts only the hours the company is open, since a day there is not 24 of them. */
  protected long(p: Policy, minutes: number) { return p.business_hours ? hourSpan(minutes) : span(minutes); }
  protected readonly quote = quote;

  protected readonly all = signal<Policy[] | undefined>(undefined);
  private readonly kept = signal<Policy[]>([]);
  protected readonly schedules = signal<Schedule[]>([]);
  protected readonly holidays = signal(0);
  protected readonly failed = signal('');
  protected readonly busy = signal(false);
  protected readonly wrong = signal<Record<number, Record<string, string>>>({});
  protected readonly removing = signal<Policy | undefined>(undefined);
  /** When the example case arrives: minutes from Monday's midnight. Friday at 4 PM shows a weekend. */
  protected readonly arrives = signal(4 * 1440 + 16 * 60);
  private made = 0;

  protected readonly dirty = computed(() => JSON.stringify(this.all() ?? []) !== JSON.stringify(this.kept()));
  /** The plain kinds of case a promise can be for: each value of Priority and of Type. */
  protected readonly choices = computed(() => ['priority', 'type'].flatMap(name => (this.api.field('case', name)?.values ?? []).filter(v => v.is_active).map(v => ({ key: `${name}:${v.value}`, label: name === 'priority' ? `${v.label.toLowerCase()} cases` : `cases of type ${v.label.toLowerCase()}` }))));

  constructor() {
    this.load();
  }

  protected async load() {
    this.failed.set('');
    try {
      const [all, schedules, holidays] = await Promise.all([this.desk.promises(), this.desk.hours(), this.desk.holidays()]);
      this.all.set(all); this.kept.set(structuredClone(all)); this.schedules.set(schedules); this.holidays.set(holidays.length);
    } catch (e) {
      this.failed.set(refusal(e).lines[0].text);
    }
  }

  // ---- The picture: a week from Monday, longer when a promise runs past it. Open time is drawn at its full width and closed time as slivers.
  /** The week a promise's clocks count: the hours it names, or for each case's own the default's. None for every hour. */
  protected hoursOf(p: Policy): Hours[] | null {
    const week = p.business_hours ? this.schedules().find(s => (p.business_hours_id ? s.id === p.business_hours_id : s.is_default))?.week : undefined;
    return week?.length ? week : null;
  }
  protected drawn(p: Policy, metric: Metric) { return p[metric] == null ? undefined : runs(this.hoursOf(p), 1, this.arrives(), p[metric]!); }
  /** A clock that stops somewhere on its way: only then does the legend name the wait. */
  protected waits(p: Policy) { return clocks.some(c => { const d = this.drawn(p, c[0]); return !!d && d.parts.reduce((n, [a, b]) => n + b - a, 0) < d.end - this.arrives(); }); }
  /** A day past the last clock's own, so the picture's end is the night or the weekend after it, drawn as one. */
  private days(p: Policy) { return Math.max(7, Math.min(21, 1 + Math.max(...clocks.map(c => Math.ceil(((this.drawn(p, c[0])?.end ?? 0) + 1) / 1440))))); }
  private readonly axes = new Map<string, Stretch[]>();
  protected axisOf(p: Policy) {
    const days = this.days(p), key = `${JSON.stringify(this.hoursOf(p))}${days}`;
    if (!this.axes.has(key)) this.axes.set(key, axis(this.hoursOf(p), 1, days));
    return this.axes.get(key)!;
  }
  /** The stretch of the axis drawn: from a little before the case arrives to a little after its last clock runs out, so the clocks fill the picture. Held still while the arrival is dragged. */
  private readonly held = signal<[number, number] | undefined>(undefined);
  private view(p: Policy): [number, number] {
    const held = this.held();
    if (held) return held;
    const a = this.axisOf(p), from = place(a, this.arrives()), to = place(a, Math.max(this.arrives() + 60, ...clocks.map(c => this.drawn(p, c[0])?.end ?? 0))), pad = Math.max(90, (to - from) * 0.14);
    // Never past the axis's own end: beyond it there is no day to draw.
    return [Math.max(0, from - pad * 1.4), Math.min(a.at(-1)!.x + a.at(-1)!.w, to + pad)];
  }
  protected pct(p: Policy, width: number) { const [lo, hi] = this.view(p); return (width / (hi - lo)) * 100; }
  protected left(p: Policy, x: number) { return this.pct(p, x - this.view(p)[0]); }
  protected at(p: Policy, t: number) { return this.left(p, place(this.axisOf(p), t)); }
  /** Each day's name over where it starts; days nothing is open are named over the sliver they are squeezed into. */
  protected dayMarks(p: Policy) {
    const a = this.axisOf(p), out: { label: string; x: number; w: number; shut: boolean }[] = [];
    for (const z of a) {
      const first = Math.ceil(z.from / 1440), day = (k: number) => names[(1 + k) % 7];
      if (z.open && (z.from % 1440 === 0 || !a.some(o => o.open && o.to <= z.from && Math.floor(o.from / 1440) === Math.floor(z.from / 1440)))) out.push({ label: day(Math.floor(z.from / 1440)), x: this.left(p, z.x), w: this.pct(p, z.w), shut: false });
      else if (!z.open && z.to - z.from >= 1440) {
        const whole = Array.from({ length: Math.floor(z.to / 1440) - first }, (_, k) => first + k).filter(k => !a.some(o => o.open && Math.floor(o.from / 1440) === k));
        if (whole.length) out.push({ label: whole.length > 2 ? `${day(whole[0])}–${day(whole.at(-1)!)}` : whole.map(day).join(' '), x: this.left(p, z.x), w: this.pct(p, z.w), shut: true });
      }
    }
    // A day that starts before the picture is named at its left edge.
    return out.filter(d => d.x + d.w > 4 && d.x < 96).map(d => (d.x < 0 ? { ...d, w: d.w + d.x, x: 0 } : d));
  }
  protected hour(m: number) { return clock(m % 1440); }
  protected moment(m: number) { return `${names[(1 + Math.floor(m / 1440)) % 7]} ${clock(Math.round(m) % 1440)}`; }
  protected grab(e: PointerEvent, p: Policy, rows: HTMLElement) {
    const [lo, hi] = this.view(p);
    this.held.set([lo, hi]);
    const move = (ev: PointerEvent) => {
      const box = rows.getBoundingClientRect(), t = momentAt(this.axisOf(p), lo + Math.max(0, Math.min(1, (ev.clientX - box.left) / box.width)) * (hi - lo));
      this.arrives.set(Math.max(0, Math.min(7 * 1440 - 15, Math.round(t / 15) * 15)));
    };
    const up = () => { removeEventListener('pointermove', move); removeEventListener('pointerup', up); this.held.set(undefined); };
    e.preventDefault();
    (e.currentTarget as HTMLElement).focus();
    addEventListener('pointermove', move);
    addEventListener('pointerup', up);
  }
  protected nudge(e: KeyboardEvent) {
    const by = ({ ArrowLeft: -30, ArrowRight: 30, ArrowDown: -1440, ArrowUp: 1440, PageDown: -1440, PageUp: 1440 } as Record<string, number>)[e.key];
    if (!by) return;
    e.preventDefault();
    this.arrives.update(m => Math.max(0, Math.min(7 * 1440 - 15, m + by)));
  }

  /** A length changed and not saved yet: what it was, beside what it is now. */
  protected was(p: Policy, key: 'first_reply_minutes' | 'next_reply_minutes' | 'resolution_minutes') {
    const kept = this.kept().find(k => k.id === p.id)?.[key];
    return kept != null && kept !== p[key] ? this.long(p, kept) : '';
  }
  // ---- Changing a promise: on the page at once, kept on Save.
  protected set(p: Policy, change: Partial<Policy>) { this.all.update(all => all!.map(x => (x === p ? { ...x, ...change } : x))); }
  protected kind(p: Policy) {
    const f = fits(p.criteria);
    return !f ? 'formula' : f.field ? (this.choices().some(c => c.key === `${f.field}:${f.value}`) ? `${f.field}:${f.value}` : 'formula') : '';
  }
  protected fit(p: Policy, key: string) {
    const [field, value] = key.split(':');
    this.set(p, { criteria: key ? `ISPICKVAL(${field}, "${value}")` : '' });
  }
  protected length(p: Policy, metric: Metric, input: HTMLInputElement) {
    const m = minutesOf(input.value);
    if (m === undefined) return void (input.value = p[metric] == null ? '' : this.long(p, p[metric]!));
    this.set(p, { [metric]: m });
  }
  protected warn(p: Policy, input: HTMLInputElement) {
    const m = minutesOf(input.value);
    if (!m) return void (input.value = span(p.warning_minutes));
    this.set(p, { warning_minutes: m });
  }
  protected problems(p: Policy) { return [...new Set(Object.values(this.wrong()[p.id] ?? {}))]; }
  protected add() {
    const first = !(this.all() ?? []).length;
    this.all.update(all => [...(all ?? []).slice(0, first ? 0 : -1), { id: --this.made, name: first ? 'Standard' : '', position: 0, criteria: first ? '' : 'ISPICKVAL(priority, "Urgent")', first_reply_minutes: first ? 120 : 30, next_reply_minutes: null,
      resolution_minutes: first ? 480 : 240, warning_minutes: 30, business_hours: !!this.schedules().length, business_hours_id: null, is_active: true }, ...(first ? [] : (all ?? []).slice(-1))]);
  }
  protected undo() { this.all.set(structuredClone(this.kept())); this.wrong.set({}); }
  protected async save() {
    this.busy.set(true);
    const wrong: Record<number, Record<string, string>> = {};
    for (const [i, p] of this.all()!.entries()) {
      const was = this.kept().find(k => k.id === p.id), now = { ...p, position: i + 1 };
      if (was && JSON.stringify(was) === JSON.stringify(now)) continue;
      try {
        await this.desk.savePromise({ ...now, id: p.id > 0 ? p.id : undefined });
      } catch (e) {
        wrong[p.id] = Object.fromEntries(refusal(e).lines.map(l => [l.field || 'name', l.text]));
      }
    }
    this.busy.set(false);
    this.wrong.set(wrong);
    if (Object.keys(wrong).length) return;
    await this.load();
    this.toasts.show('Saved. Every open case’s clocks are being worked out again.');
  }
  protected async remove() {
    const p = this.removing()!;
    this.removing.set(undefined);
    if (p.id < 0) return this.all.update(all => all!.filter(x => x !== p));
    try {
      await this.desk.removePromise(p.id);
      this.all.update(all => all!.filter(x => x.id !== p.id));
      this.kept.update(all => all.filter(x => x.id !== p.id));
    } catch (e) {
      this.toasts.show(refusal(e).lines[0].text);
    }
  }
}

/**
 * Support mail: whether a mailbox is connected, which addresses customers write to, and which
 * team each one's cases go to. Until one is connected the page says what happens to a reply: it
 * is kept on the case, and the customer reads it on their own page.
 */
@Component({
  selector: 'app-setup-mail',
  styleUrl: './crm/support-setup.css',
  encapsulation: ViewEncapsulation.None,
  imports: [Face, Glyph, Info, LinkMark, RouterLink],
  template: `
    <header class="su-head"><h1>Support mail</h1></header>
    @if (failed()) {
      <div class="state" role="alert"><span class="lg"><crm-i m="failed" [s]="24" /></span><h2>The mailboxes didn’t load</h2><p>{{ failed() }}</p><button type="button" class="btn" (click)="load()"><crm-i m="refresh" [s]="18" />Try again</button></div>
    } @else if (!boxes()) {
      <div class="card smail skel-c" role="status" aria-label="Loading"><span class="skel" [style.width.%]="40"></span><span class="skel block"></span></div>
    } @else {
      @let mail = stands();
      <section class="card smail" aria-label="Mail">
        <div class="sm-now"><crm-link [state]="mail.link" [long]="true" /><div><h2>{{ mail.head }}</h2><p class="soft">{{ mail.about }}</p></div><span class="grow"></span><a class="btn" [class.primary]="mail.link !== 'ok'" routerLink="/connections"><crm-i m="mail" [s]="18" />Connect a mailbox</a></div>
        <div class="sm-road" role="img" [attr.aria-label]="mail.link === 'ok' ? t('setup.mail_road', 'A reply is kept on the case, shown on the customer’s page and mailed to them') : t('setup.mail_road_none', 'Until a mailbox is connected, a reply is kept on the case and shown on the customer’s page; it is not mailed')">
          <span class="sm-node"><crm-i m="reply" [s]="18" /><b>A reply</b></span>
          <i class="sm-line"></i>
          <span class="sm-node on"><crm-i m="case" [s]="18" /><b>Kept on the case</b></span>
          <i class="sm-line"></i>
          <span class="sm-node on"><crm-i m="web" [s]="18" /><b>On the customer’s page</b><span class="meta">their link, with a reply box</span></span>
          <i class="sm-line" [class.dead]="mail.link !== 'ok'"></i>
          <span class="sm-node" [class.on]="mail.link === 'ok'" [class.dead]="mail.link !== 'ok'"><crm-i m="mail" [s]="18" /><b>By mail</b>@if (mail.link !== 'ok') {<span class="meta">not yet</span>}</span>
        </div>
        @if (mail.link !== 'ok') {
          <p class="sm-in soft"><crm-i m="web" [s]="16" /><span>Customers reach you through a <a routerLink="/setup/forms">form</a> and their page. A case is made from each.</span></p>
        }
      </section>
      @if (boxes()!.length) {
        <section class="card smail" aria-label="Addresses">
          <div class="sl-h"><h2>Addresses</h2><crm-info text="A practice mailbox stands in for a real one inside this CRM: its mail never leaves, and nothing reaches it from outside. It is for trying out which team an address’s cases go to." /></div>
          <ul class="sm-list">
            @for (m of boxes(); track m.id) {
              <li [class.off]="!m.is_active">
                <crm-i m="mail" [s]="18" /><b>{{ m.address }}</b>
                @if (m.system === 'standin') {<span class="chip">Practice mailbox<crm-info [text]="practice" /></span>} @else {<span class="chip">{{ m.system }}</span>}
                <crm-i m="then" [s]="14" [b]="true" />
                <label class="chip pickc"><crm-face [name]="team(m.team_id)" size="sm" [team]="true" /><select [attr.aria-label]="'The team ' + m.address + ' goes to'" #tm (change)="change(m, { team_id: tm.value ? +tm.value : null })"><option value="" [selected]="m.team_id == null">No team</option>@for (g of teams(); track g['id']) {<option [value]="g['id']" [selected]="g['id'] === m.team_id">{{ g['name'] }}</option>}</select><crm-i m="opens" [s]="12" [b]="true" /></label>
                <span class="grow"></span>
                <label class="swl">On<input type="checkbox" role="switch" class="swi" [checked]="m.is_active" [attr.aria-label]="m.address + ' is on'" (change)="change(m, { is_active: $any($event.target).checked })" /></label>
                <!-- With a team, its cases can go straight to someone on it, as a form's team does. -->
                @if (m.team_id != null) {
                  <div class="sm-give">
                    <label class="swl"><input type="checkbox" role="switch" class="swi" [checked]="!!m.give_out" [attr.aria-label]="t('setup.mail_give_label', 'Give out {address}’s cases automatically', { address: m.address })" (change)="change(m, { give_out: $any($event.target).checked ? 'turn' : '' })" />{{ t('setup.mail_give', 'Give out automatically') }}</label>
                    @if (m.give_out) {
                      <div class="seg" role="radiogroup" [attr.aria-label]="t('flow.how', 'How')">
                        <button type="button" role="radio" [class.on]="m.give_out === 'turn'" [attr.aria-checked]="m.give_out === 'turn'" (click)="change(m, { give_out: 'turn' })"><crm-i m="in-turn" [s]="16" />{{ t('flow.in_turn', 'In turn') }}</button>
                        <button type="button" role="radio" [class.on]="m.give_out === 'fewest'" [attr.aria-checked]="m.give_out === 'fewest'" (click)="change(m, { give_out: 'fewest' })">{{ t('flow.fewest', 'Fewest open') }}</button>
                      </div>
                    }
                    <crm-info [text]="t('setup.mail_give_about', 'Each case its mail makes goes at once to someone in {team}: in turn, or to whoever has fewest open, of those here who hold every skill it needs and are under their most open cases at once. With nobody, it waits in the team’s queue, saying what for, and goes to the first who can take it. Off, it stays with the team until someone takes it.', { team: team(m.team_id) ?? '' })" />
                  </div>
                }
              </li>
            }
          </ul>
        </section>
      }
      <a class="card smail sm-held" [routerLink]="['/o', 'case']" [queryParams]="{ view: 'held' }">
        <crm-i m="blocks" [s]="20" /><div><h2>Held mail</h2><p class="soft">Automatic replies, blocked senders and loops wait 14 days to be released or deleted.</p></div>
        <span class="sm-n">{{ held().length ? held().length + ' waiting' : 'None' }}</span><crm-i m="go" [s]="16" [b]="true" />
      </a>
    }
  `,
})
export class SetupMail {
  protected readonly t = t;
  protected readonly practice = practice;
  protected readonly api = inject(Api);
  private readonly desk = inject(Support);
  private readonly toasts = inject(Toasts);
  protected readonly plural = (n: number, one: string, many: string) => `${n} ${n === 1 ? one : many}`;
  protected readonly boxes = signal<Mailbox[] | undefined>(undefined);
  protected readonly stands = computed(() => mailStands(this.boxes() ?? []));
  protected readonly held = signal<Held[]>([]);
  protected readonly teams = signal<Rec[]>([]);
  protected readonly failed = signal('');

  constructor() {
    this.load();
  }
  protected team(id: number | null) { return this.teams().find(t => t['id'] === id)?.['name'] as string | undefined; }
  protected async load() {
    this.failed.set('');
    try {
      const [boxes, held, teams] = await Promise.all([this.desk.mailboxes(), this.desk.held().catch(() => []), this.api.cat()?.alone ? { records: [] } : this.api.list('team', { fields: ['name'], limit: 200 })]);
      this.boxes.set(boxes); this.held.set(held); this.teams.set(teams.records);
    } catch (e) {
      this.failed.set(refusal(e).lines[0].text);
    }
  }
  protected async change(m: Mailbox, to: { team_id?: number | null; is_active?: boolean; give_out?: '' | 'turn' | 'fewest' }) {
    try {
      const team = 'team_id' in to ? to.team_id : m.team_id;
      await this.desk.saveMailbox({ id: m.id, team_id: team, is_active: to.is_active ?? m.is_active, give_out: team == null ? '' : to.give_out ?? m.give_out ?? '' });
    } catch (e) {
      this.toasts.show(refusal(e).lines[0].text);
    }
    await this.load();
  }
}

/**
 * Setup home's three tiles for support: the promises as lengths, the business hours each by its
 * name and time zone, and where mail stands.
 *
 *   <app-setup-support-tiles />
 */
@Component({
  selector: 'app-setup-support-tiles',
  styleUrl: './crm/support-setup.css',
  encapsulation: ViewEncapsulation.None,
  imports: [Add, Glyph, LinkMark, RouterLink],
  host: { style: 'display:contents' },
  template: `
    <section class="card su-t">
      <h2><a routerLink="/setup/promises"><crm-i m="promise" [s]="18" />Response times</a></h2>
      <div class="su-p">
        @if (promises(); as all) {
          @for (p of all.slice(0, 3); track p.id) {
            <span class="st-p" [class.calm]="!p.is_active"><b>{{ p.name }}</b><span class="st-b" role="img" [attr.aria-label]="said(p)"><i [style.width.%]="len(p.first_reply_minutes)"></i><i class="solve" [style.width.%]="len(p.resolution_minutes)"></i></span><span class="meta">{{ said(p) }}</span></span>
          } @empty {
            <crm-add>Promise</crm-add>
          }
        } @else {
          <span class="skel" style="width:70%"></span><span class="skel" style="width:50%"></span>
        }
      </div>
    </section>
    <section class="card su-t">
      <h2><a routerLink="/setup/hours"><crm-i m="date" [s]="18" />{{ t('setup.page.hours', 'Business hours') }}</a></h2>
      <div class="su-p">
        @if (schedules(); as all) {
          @for (s of all.slice(0, 3); track s.id) {
            <span class="st-h"><b>{{ s.name }}</b><span class="meta">{{ s.is_default ? t('setup.hours_default_in', 'Default · {zone}', { zone: zone(s.time_zone) }) : zone(s.time_zone) }}</span></span>
          } @empty {
            <crm-add>{{ t('setup.hours_add', 'Hours') }}</crm-add>
          }
        } @else {
          <span class="skel" style="width:60%"></span><span class="skel" style="width:40%"></span>
        }
      </div>
    </section>
    <section class="card su-t wide-p">
      <h2><a routerLink="/setup/mail"><crm-i m="mail" [s]="18" />Support mail</a></h2>
      <div class="su-p">
        @if (mail(); as m) {
          <crm-link [state]="m.link" [long]="true" />
          <p class="su-n"><span>{{ m.head }}</span>@if (held(); as n) {<span>{{ t('setup.mail_held', '{n, plural, one {# message held for you to look at} other {# messages held for you to look at}}', { n }) }}</span>}</p>
        } @else {
          <span class="skel" style="width:60%"></span>
        }
      </div>
    </section>
  `,
})
export class SupportTiles {
  private readonly desk = inject(Support);
  protected readonly t = t;
  protected readonly promises = signal<Policy[] | undefined>(undefined);
  protected readonly schedules = signal<Schedule[] | undefined>(undefined);
  protected readonly mail = signal<ReturnType<typeof mailStands> | undefined>(undefined);
  protected readonly held = signal(0);
  protected readonly zone = zoneLabel;
  private readonly longest = computed(() => Math.max(1, ...(this.promises() ?? []).map(p => p.resolution_minutes ?? p.first_reply_minutes ?? 0)));

  constructor() {
    this.desk.promises().then(p => this.promises.set(p), () => this.promises.set([]));
    this.desk.hours().then(h => this.schedules.set(h), () => this.schedules.set([]));
    this.desk.mailboxes().then(b => this.mail.set(mailStands(b)), () => this.mail.set(mailStands([])));
    this.desk.held().then(h => this.held.set(h.length), () => undefined);
  }
  protected len(m: number | null) { return m ? Math.max(4, (m / this.longest()) * 100) : 0; }
  protected said(p: Policy) { const len = p.business_hours ? hourSpan : span; return [p.first_reply_minutes ? `reply in ${len(p.first_reply_minutes)}` : '', p.resolution_minutes ? `solved in ${len(p.resolution_minutes)}` : ''].filter(Boolean).join(' · '); }
}
