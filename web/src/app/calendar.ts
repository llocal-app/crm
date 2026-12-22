import { Component, ElementRef, ViewEncapsulation, afterRenderEffect, computed, effect, inject, input, signal, viewChild, untracked } from '@angular/core';
import { Router, RouterLink } from '@angular/router';
import { Api, Rec, refusal } from './base/api';
import { Attendee, SalesApi } from './sales-api';
import { isoDay, span, wall } from './base/format';
import { NgTemplateOutlet } from '@angular/common';
import { t } from './base/i18n';
import { Toasts } from './ui';
import { Count, Face, Glyph, TaskMark, Tile, hueOf } from './base/marks/marks';
import { Pop } from './base/marks/pop';
import { Shell } from './base/shell/shell';
import { State } from './base/marks/state';

type View = 'day' | 'week' | 'month';
interface Ev { rec: Rec; start: Date; end: Date; allDay: boolean; past: boolean; theirs: boolean }
interface Placed { ev: Ev; top: number; height: number; lane: number; lanes: number }
type Load = { state: 'loading' } | { state: 'ready'; key: string; events: Ev[]; busy?: boolean } | { state: 'failed'; said: string };

/** An hour's height in the time grid, in pixels. */
const hour = 52;
const dayMs = 86_400_000;
const clock = new Intl.DateTimeFormat('en-US', { hour: 'numeric', minute: '2-digit' });
const hourLabel = new Intl.DateTimeFormat('en-US', { hour: 'numeric' });
const monthName = new Intl.DateTimeFormat('en-US', { month: 'long' });
const short = new Intl.DateTimeFormat('en-US', { month: 'short', day: 'numeric' });
const dayName = new Intl.DateTimeFormat('en-US', { weekday: 'short' });
const midnight = (d: Date) => new Date(d.getFullYear(), d.getMonth(), d.getDate());
const addDays = (d: Date, n: number) => new Date(d.getFullYear(), d.getMonth(), d.getDate() + n);
const fromDay = (v: string) => new Date(+v.slice(0, 4), +v.slice(5, 7) - 1, +v.slice(8, 10));
const stamp = (d: Date) => d.toISOString().slice(0, 19) + 'Z';

/**
 * The calendar: a day, a week or a month, mine or my team's. An event shows its time, its
 * place and, opened, who is coming. Pressing a free slot or a day makes an event there.
 * Moving between periods keeps the grid where it is and the events until the next have come.
 * On a phone the month is a compact grid with marks for the days that have events and the
 * chosen day's events under it; the week is a strip of days over the chosen day's list.
 */
@Component({
  selector: 'app-calendar',
  imports: [State, Count, Face, Glyph, NgTemplateOutlet, Pop, RouterLink, TaskMark, Tile],
  styleUrl: './calendar.css',
  encapsulation: ViewEncapsulation.None,
  host: { '[class.cal-host]': 'true' },
  template: `
    <div class="cal-head">
      <h1>{{ title() }}</h1>
      @if (view() === 'month' && load().state === 'ready' && !busy() && !weeks().some(w => w.some(d => d.inMonth && d.events.length))) {<p class="cal-none hide-phone">Nothing this month@if (mayAdd()) {<button type="button" class="link" (click)="add(chosenDate())">Add one</button>}</p>}
      <div class="cal-nav">
        <button type="button" class="btn icon" [attr.aria-label]="'Previous ' + view()" [title]="'Previous ' + view()" (click)="step(-1)"><app-i m="back" [s]="18" /></button>
        <button type="button" class="btn" [class.off]="showsToday()" (click)="go({ date: null })">Today</button>
        <button type="button" class="btn icon" [attr.aria-label]="'Next ' + view()" [title]="'Next ' + view()" (click)="step(1)"><app-i m="go" [s]="18" /></button>
      </div>
      <div class="seg" role="radiogroup" aria-label="Show">
        @for (v of views; track v) {<button type="button" role="radio" [class.on]="v === view()" [attr.aria-checked]="v === view()" (click)="go({ view: v === 'week' ? null : v })">{{ v.charAt(0).toUpperCase() + v.slice(1) }}</button>}
      </div>
      @if (team()) {
        <div class="seg" role="radiogroup" aria-label="Whose">
          <button type="button" role="radio" [class.on]="whose() === 'mine'" [attr.aria-checked]="whose() === 'mine'" (click)="go({ whose: null })">Mine</button>
          <button type="button" role="radio" [class.on]="whose() === 'team'" [attr.aria-checked]="whose() === 'team'" (click)="go({ whose: 'team' })">Team’s</button>
        </div>
      }
    </div>

    @if (load().state === 'failed') {
      <app-state m="failed" tone="bad" [line]="said() || 'The calendar didn’t load.'">@if (whose() === 'team') {<button type="button" class="btn" (click)="go({ whose: null })">Show mine</button>} @else {<button type="button" class="btn" (click)="read()"><app-i m="refresh" [s]="18" />Try again</button>}</app-state>
    } @else {
      <div class="cal" [class.busy]="busy()" [attr.aria-busy]="busy()">
        @if (view() === 'month') {
          <div class="card cal-month" [class.bone]="load().state === 'loading'">
            @if (load().state === 'loading') {<span class="cal-load" role="status" aria-label="Loading"><span class="dots"><i></i><i></i><i></i></span></span>}
            <div class="cal-wd" aria-hidden="true">@for (d of weekdays; track $index) {<span><span class="hide-phone">{{ d }}</span><span class="only-phone">{{ d.charAt(0) }}</span></span>}</div>
            <div class="cal-weeks" [style.--weeks]="weeks().length">
              @for (w of weeks(); track $index) {
                @for (d of w; track d.key) {
                  <div class="cal-cell" [class.out]="!d.inMonth" [class.today]="d.today" [class.chosen]="d.key === chosen()" (click)="pressDay($event, d.date)">
                    <button type="button" class="cal-n" [attr.aria-label]="dayLabel(d.date) + (d.events.length ? ', ' + d.events.length + (d.events.length === 1 ? ' event' : ' events') : '')" [attr.aria-pressed]="d.key === chosen()" (click)="$event.stopPropagation(); choose(d.date)">{{ d.date.getDate() }}</button>
                    @if (d.events.length) {<span class="cal-dots" aria-hidden="true">@for (e of d.events.slice(0, 3); track $index) {<i></i>}</span>}
                    <ul class="cal-list hide-phone">
                      @for (e of d.events.slice(0, d.events.length > 3 ? 2 : 3); track e.rec['id']) {
                        <li><button type="button" class="cal-chip" [class.all]="e.allDay" [class.past]="e.past" [class.theirs]="e.theirs" #ch (click)="$event.stopPropagation(); open(e, ch)">@if (!e.allDay) {<time>{{ clock(e.start) }}</time>}<span>{{ e.rec['subject'] }}</span></button></li>
                      }
                      @if (d.events.length > 3) {<li><button type="button" class="cal-more" (click)="$event.stopPropagation(); go({ view: 'day', date: d.key })">{{ d.events.length - 2 }} more</button></li>}
                    </ul>
                    <button type="button" class="cal-add hide-phone" [attr.aria-label]="'New event on ' + dayLabel(d.date)" title="New event" (click)="$event.stopPropagation(); add(d.date)"><app-i m="add" [s]="14" [b]="true" /></button>
                  </div>
                }
              }
            </div>
          </div>
        } @else {
          @if (view() !== 'day') {
          <div class="cal-strip only-phone" role="group" aria-label="Days">
            @for (d of days(); track d.key) {
              <button type="button" [attr.data-day]="d.key" [class.today]="d.today" [class.chosen]="d.key === chosen()" [attr.aria-pressed]="d.key === chosen()" [attr.aria-label]="dayLabel(d.date)" (click)="choose(d.date)">
                <span class="meta">{{ weekdays[d.date.getDay()].charAt(0) }}</span><b>{{ d.date.getDate() }}</b><ng-container *ngTemplateOutlet="tkT; context: { $implicit: d.key }" /><span class="cal-dots">@for (e of d.events.slice(0, 3); track $index) {<i></i>}</span>
              </button>
            }
          </div>
          <p class="cal-key only-phone"><span class="cal-tk"><i></i></span>{{ t('calendar.key_tasks', 'Your open tasks') }}<span class="cal-dots"><i></i></span>{{ t('calendar.key_events', 'Events') }}</p>
          }
          <!-- The circles in a day's head are read by the same key the phone's strip has, said once over the week. -->
          @if (view() === 'week' && days().some(d => tasksOn(d.key).length)) {<p class="cal-key wide hide-phone"><span class="cal-tk"><i></i></span>{{ t('calendar.key_tasks', 'Your open tasks') }}</p>}
          <div class="cal-dayw hide-phone" [class.one]="view() === 'day'">
          <div class="card cal-time" [class.one]="view() === 'day'" [class.bone]="load().state === 'loading'">
            @if (load().state === 'loading') {<span class="cal-load" role="status" aria-label="Loading"><span class="dots"><i></i><i></i><i></i></span></span>}
            <div class="cal-th" [class.hide]="view() === 'day'" [style.--cols]="days().length">
              <span></span>
              @for (d of days(); track d.key) {
                <button type="button" class="cal-dh" [attr.data-day]="d.key" [class.today]="d.today" [attr.aria-label]="dayLabel(d.date)" (click)="go({ view: 'day', date: d.key })"><span class="meta">{{ weekdays[d.date.getDay()] }}</span><b>{{ d.date.getDate() }}</b><ng-container *ngTemplateOutlet="tkT; context: { $implicit: d.key }" /></button>
              }
            </div>
            @if (alldays()) {
              <div class="cal-allday" [style.--cols]="days().length">
                <span class="meta">All day</span>
                @for (d of days(); track d.key) {
                  <div>@for (e of d.allDay; track e.rec['id']) {<button type="button" class="cal-chip all" #ca (click)="open(e, ca)"><span>{{ e.rec['subject'] }}</span></button>}</div>
                }
              </div>
            }
            <div class="cal-scroll" #scroller>
              <div class="cal-grid" [style.--cols]="days().length" [style.--hour.px]="hourPx">
                <div class="cal-hours" aria-hidden="true">@for (h of hours; track h) {<span [style.top.px]="h * hourPx">{{ h ? hourName(h) : '' }}</span>}</div>
                @for (d of days(); track d.key) {
                  <div class="cal-col" [class.today]="d.today" (click)="pressSlot($event, d.date)">
                    @for (p of d.placed; track p.ev.rec['id']) {
                      <button type="button" class="cal-ev" [class]="hue(p.ev) != null ? 'o-' + p.ev.rec['what_id.object'] : ''" [style.--h]="hue(p.ev)" [class.past]="p.ev.past" [class.theirs]="p.ev.theirs" [class.tiny]="p.height < 34" [class.tall]="p.height >= 64" [class.on]="view() === 'day' && p.ev === shown()" [title]="p.height < 34 && view() === 'week' ? range(p.ev) : ''" #eb
                        [style.top.px]="p.top" [style.height.px]="p.height" [style.--lines]="lines(p.height)" [style.left]="'calc(' + (p.lane / p.lanes) * 100 + '% + 4px)'" [style.width]="'calc(' + 100 / p.lanes + '% - 8px)'"
                        [attr.aria-label]="p.ev.rec['subject'] + ', ' + range(p.ev) + (p.ev.rec['location'] ? ', ' + p.ev.rec['location'] : '')"
                        (click)="$event.stopPropagation(); open(p.ev, eb)">
                        <b>@if (p.ev.rec['what_id'] != null) {<app-tile [object]="p.ev.rec['what_id.object']" size="xs" />}<span>{{ p.ev.rec['subject'] }}</span></b><span>{{ clock(p.ev.start) }}@if (p.ev.rec['location']) { · {{ p.ev.rec['location'] }}}</span>
                      </button>
                    }
                    @if (d.today) {<i class="cal-now" [style.top.px]="nowTop()"></i>}
                  </div>
                }
                @if (view() === 'day' && load().state === 'ready' && !chosenEvents().length) {
                  <button type="button" class="cal-free in" [style.top.px]="8 * hourPx" [style.height.px]="hourPx" [disabled]="!mayAdd()" (click)="add(chosenDate())"><app-i m="event" [s]="18" /><span>Nothing planned.@if (mayAdd()) {{{ ' ' }}<span class="link">Add one</span>}</span></button>
                }
              </div>
            </div>
          </div>
          @if (view() === 'day') {
            <!-- Beside the day's hours: the event in hand, whole, and what else the day asks for. -->
            <aside class="cal-rail">
              @if (shown(); as e) {
                <section class="card cal-pick" [attr.aria-label]="e.rec['subject']"><ng-container *ngTemplateOutlet="evT; context: { $implicit: e }" /></section>
              } @else if (load().state === 'ready') {
                <button type="button" class="card cal-free" [disabled]="!mayAdd()" (click)="add(chosenDate())"><app-i m="event" [s]="18" /><span>Nothing planned.@if (mayAdd()) {{{ ' ' }}<span class="link">Add one</span>}</span></button>
              }
              <ng-container *ngTemplateOutlet="dayTasksT" />
            </aside>
          }
          </div>
        }

        <section class="card cal-day only-phone" aria-labelledby="cal-day-h">
          <div class="card-h"><h2 id="cal-day-h">{{ view() === 'day' ? t('calendar.events', 'Events') : dayLabel(chosenDate()) }}</h2>
            @if (mayAdd()) {<button type="button" class="btn quiet sm icon" [attr.aria-label]="'New event on ' + dayLabel(chosenDate())" title="New event" (click)="add(chosenDate())"><app-i m="add" /></button>}
          </div>
          @if (load().state === 'loading') {
            <span class="cal-load" aria-hidden="true"><span class="dots"><i></i><i></i><i></i></span></span>
            <ul role="status" aria-label="Loading">@for (r of [0, 1, 2]; track r) {<li class="cal-row"><span class="skel" [style.width.px]="52"></span><span class="skel" [style.width.%]="40 + r * 10"></span></li>}</ul>
          } @else if (!chosenEvents().length) {
            <button type="button" class="cal-free" [disabled]="!mayAdd()" (click)="add(chosenDate())"><app-i m="event" [s]="18" /><span>Nothing planned.@if (mayAdd()) {{{ ' ' }}<span class="link">Add one</span>}</span></button>
          } @else {
            <ul>
              @for (e of chosenEvents(); track e.rec['id']) {
                <li><button type="button" class="cal-row" [class.past]="e.past" #rb (click)="open(e, rb)">
                  <time>@if (e.allDay) {All day} @else {{{ clock(e.start) }}<span class="meta">{{ span((e.end.getTime() - e.start.getTime()) / 60000) }}</span>}</time>
                  <span class="cal-rt"><b>{{ e.rec['subject'] }}</b>@if (sub(e); as s) {<span class="meta">{{ s }}</span>}</span>
                  @if (e.theirs) {<app-face [name]="e.rec['owner_id.name']" size="sm" />}
                </button></li>
              }
            </ul>
          }
        </section>
        <!-- A phone's day lists its open tasks under its events: the circles over the day are these. -->
        <div class="only-phone"><ng-container *ngTemplateOutlet="dayTasksT" /></div>
      </div>
    }

    <ng-template #dayTasksT>
      @if (tasksOn(chosen()).length) {
        <section class="card cal-tasks" [attr.aria-label]="t('calendar.tasks', 'Tasks')">
          <div class="card-h"><h2>{{ t('calendar.tasks', 'Tasks') }}</h2><app-count [n]="tasksOn(chosen()).length" /></div>
          <ul>
            @for (x of tasksOn(chosen()); track x['id']) {
              <li><button type="button" class="tkb" [attr.aria-label]="t('calendar.task_done', 'Done: {task}', { task: x['subject'] })" (click)="tick(x)"><app-task /></button><a class="cal-rt" [routerLink]="['/o', 'task', x['id']]"><b>{{ x['subject'] }}</b>@if (x['what_id.name'] ?? x['who_id.name']; as about) {<span class="meta">{{ about }}</span>}</a></li>
            }
          </ul>
        </section>
      }
    </ng-template>
    <app-pop #pop look="pop calpop" align="side" [label]="picked()?.rec?.['subject'] ?? null" (closed)="picked.set(undefined)">
      @if (picked(); as e) {<ng-container *ngTemplateOutlet="evT; context: { $implicit: e }" />}
    </app-pop>
    <ng-template #tkT let-day>@if (tasksOn(day).length; as n) {<span class="cal-tk" [title]="t('calendar.tasks_due', '{n, plural, one {# task due} other {# tasks due}}', { n })">@for (x of tasksOn(day).slice(0, 3); track x['id']) {<i></i>}@if (n > 3) {<small>{{ t('calendar.more_tasks', '+{n, number}', { n: n - 3 }) }}</small>}</span>}</ng-template>
    <ng-template #evT let-e>
      <div class="cp">
        <h2>{{ e.rec['subject'] }}</h2>
        <p class="cp-when"><app-i m="date" [s]="16" />{{ range(e) }}</p>
        @if (e.rec['location']) {<p class="cp-where">{{ e.rec['location'] }}</p>}
        @if (e.rec['what_id'] != null) {<a class="rchip" [routerLink]="['/o', e.rec['what_id.object'], e.rec['what_id']]"><app-tile [object]="e.rec['what_id.object']" size="xs" /><span>{{ e.rec['what_id.name'] }}</span></a>}
        @if (coming().length) {
          <ul class="cp-who" aria-label="Who is coming">
            @if (hosts(e)) {<li><app-face [name]="e.rec['owner_id.name']" size="sm" /><span>{{ e.rec['owner_id.name'] }}</span><span class="meta">{{ t('calendar.organizer', 'Organizer') }}</span></li>}
            @for (a of coming(); track a.endpoint_id) {<li [class.no]="a.response === 'declined'"><app-face [name]="a.name || a.address" size="sm" /><span>{{ a.name || a.address }}</span>@if (answer(a.response); as word) {<span class="meta">{{ word }}</span>}</li>}
          </ul>
        }
        <div class="pop-f"><a class="btn sm" [routerLink]="['/o', 'event', e.rec['id']]" (click)="pop.close(false)">Open</a></div>
      </div>
    </ng-template>
  `,
})
export class Calendar {
  protected readonly api = inject(Api);
  private readonly sales = inject(SalesApi);
  private readonly shell = inject(Shell);
  private readonly toasts = inject(Toasts);
  private readonly router = inject(Router);
  protected readonly views: View[] = ['day', 'week', 'month'];
  protected readonly weekdays = ['Sun', 'Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat'];
  protected readonly hours = Array.from({ length: 24 }, (_, i) => i);
  protected readonly hourPx = hour;
  protected readonly span = span;

  /** The address says what: ?view=month&date=2026-12-18&whose=team. */
  readonly viewParam = input<string>(undefined, { alias: 'view' });
  readonly dateParam = input<string>(undefined, { alias: 'date' });
  readonly whoseParam = input<string>(undefined, { alias: 'whose' });

  protected readonly t = t;
  protected readonly load = signal<Load>({ state: 'loading' });
  /** The person's own open tasks due in the days shown: a day's are hollow circles in its head, and a list beside its hours. */
  private readonly tasks = signal<Rec[]>([]);
  protected tasksOn(day: string) { return this.tasks().filter(x => x['due_date'] === day); }
  /** The event in hand beside a day's hours: the one pressed, or else the next still to come, or the day's last. */
  protected readonly shown = computed(() => {
    const all = this.chosenEvents(), picked = this.picked();
    return picked && all.includes(picked) ? picked : (all.find(e => !e.past) ?? all.at(-1));
  });
  /** Whoever made the event comes to it, though no invitation says so: they stand first among who is coming. */
  protected hosts(e: Ev) { return !!e.rec['owner_id.name'] && !this.coming().some(a => a.user_id === e.rec['owner_id']); }
  protected readonly picked = signal<Ev | undefined>(undefined);
  protected readonly coming = signal<Attendee[]>([]);
  private readonly now = signal(wall());
  private readonly pop = viewChild.required<Pop>('pop');
  private readonly scroller = viewChild<ElementRef<HTMLElement>>('scroller');
  private scrolled = '';
  private asked = 0;

  protected readonly view = computed<View>(() => (['day', 'month'].includes(this.viewParam() ?? '') ? (this.viewParam() as View) : 'week'));
  protected readonly whose = computed(() => (this.whoseParam() === 'team' && this.team() ? 'team' : 'mine'));
  protected readonly team = computed(() => !this.api.cat()?.alone && !!this.api.me()?.teams?.length);
  protected readonly mayAdd = computed(() => !!this.api.object('event')?.may.create);
  protected readonly chosenDate = computed(() => (/^\d{4}-\d{2}-\d{2}$/.test(this.dateParam() ?? '') ? fromDay(this.dateParam()!) : midnight(this.now())));
  protected readonly chosen = computed(() => isoDay(this.chosenDate()));
  /** What is fetched: the same for every day chosen within one month or week. */
  private readonly key = computed(() => {
    const d = this.chosenDate(), v = this.view();
    const anchor = v === 'month' ? new Date(d.getFullYear(), d.getMonth(), 1) : v === 'week' ? addDays(d, -d.getDay()) : d;
    return `${v} ${isoDay(anchor)} ${this.whose()}`;
  });
  protected readonly said = computed(() => (this.load().state === 'failed' ? (this.load() as { said: string }).said : ''));
  protected readonly busy = computed(() => this.load().state === 'ready' && !!(this.load() as { busy?: boolean }).busy);
  private readonly events = computed(() => (this.load().state === 'ready' ? (this.load() as { events: Ev[] }).events : []));
  protected readonly showsToday = computed(() => {
    const t = midnight(this.now()), d = this.chosenDate();
    return this.view() === 'month' ? t.getMonth() === d.getMonth() && t.getFullYear() === d.getFullYear() : this.view() === 'week' ? isoDay(addDays(t, -t.getDay())) === isoDay(addDays(d, -d.getDay())) : isoDay(t) === isoDay(d);
  });

  protected readonly title = computed(() => {
    const d = this.chosenDate(), year = d.getFullYear() !== this.now().getFullYear() ? ` ${d.getFullYear()}` : '';
    if (this.view() === 'month') return monthName.format(d) + year;
    if (this.view() === 'day') return `${dayName.format(d)}, ${short.format(d)}${year && "," + year}`;
    const from = addDays(d, -d.getDay()), to = addDays(from, 6);
    return `${short.format(from)} – ${from.getMonth() === to.getMonth() ? to.getDate() : short.format(to)}${year}`;
  });

  protected readonly weeks = computed(() => {
    const d = this.chosenDate(), first = new Date(d.getFullYear(), d.getMonth(), 1), last = new Date(d.getFullYear(), d.getMonth() + 1, 0);
    const from = addDays(first, -first.getDay()), count = Math.round((addDays(last, 6 - last.getDay()).getTime() - from.getTime()) / dayMs) + 1;
    const days = Array.from({ length: count }, (_, i) => this.dayOf(addDays(from, i), d.getMonth()));
    return Array.from({ length: count / 7 }, (_, w) => days.slice(w * 7, w * 7 + 7));
  });
  protected readonly days = computed(() => {
    const d = this.chosenDate();
    if (this.view() === 'day') return [this.dayOf(d)];
    const from = addDays(d, -d.getDay());
    return Array.from({ length: 7 }, (_, i) => this.dayOf(addDays(from, i)));
  });
  protected readonly alldays = computed(() => this.days().some(d => d.allDay.length));
  protected readonly chosenEvents = computed(() => this.on(this.chosenDate()));
  protected readonly nowTop = computed(() => (this.now().getHours() * 60 + this.now().getMinutes()) * (hour / 60));

  constructor() {
    if (!this.api.browser) return;
    effect(() => {
      this.key();
      if (this.api.cat()) untracked(() => this.read());
    });
    // Today is the company's day, known once the catalog says where the company is.
    effect(() => { if (this.api.cat()) untracked(() => this.now.set(wall())); });
    const stop = this.api.onChange(object => (['event', '*'].includes(object) ? this.read() : object === 'task' && this.due()));
    const minute = setInterval(() => this.now.set(wall()), 60_000);
    effect(onCleanup => onCleanup(() => { stop(); clearInterval(minute); }));
    // The time grid opens at the working day (the company's hours, else eight), or at the period's first event if it starts earlier.
    afterRenderEffect(() => {
      const el = this.scroller()?.nativeElement, key = this.key();
      if (!el || this.load().state !== 'ready' || this.scrolled === key) return;
      this.scrolled = key;
      const c = this.api.cat()?.company, from = (c?.day_from ?? 480) / 60, to = (c?.day_to ?? 1080) / 60;
      const first = Math.min(from, ...this.days().flatMap(d => d.placed.map(p => p.top / hour)));
      // Where today is shown during the working day, the time now is in view too; at night it opens at the working day.
      const at = this.nowTop() / hour, now = this.days().some(d => d.today) && at >= from && at <= to ? at : first, fits = el.clientHeight / hour - 1.5;
      el.scrollTop = Math.max(0, Math.floor(now > first + fits ? now - fits / 2 : first) - 0.5) * hour;
    });
  }

  protected go(q: Rec) {
    this.router.navigate([], { queryParams: q, queryParamsHandling: 'merge' });
  }

  protected step(by: number) {
    const d = this.chosenDate(), v = this.view();
    const next = v === 'month' ? new Date(d.getFullYear(), d.getMonth() + by, Math.min(d.getDate(), new Date(d.getFullYear(), d.getMonth() + by + 1, 0).getDate())) : addDays(d, by * (v === 'week' ? 7 : 1));
    this.go({ date: isoDay(next) });
  }

  protected choose(d: Date) {
    if (isoDay(d) === this.chosen() && innerWidth < 640 && this.view() !== 'day') return this.add(d);
    if (innerWidth >= 640 && this.view() === 'month') return this.go({ view: 'day', date: isoDay(d) });
    this.go({ date: isoDay(d) });
  }

  async read() {
    const mine = ++this.asked, key = this.key(), was = this.load();
    if (was.state === 'ready') this.load.set({ ...was, busy: was.key !== key });
    try {
      const page = await this.sales.calendar(this.view(), this.chosen(), this.whose());
      if (mine !== this.asked) return;
      const now = this.now(), me = this.api.me()?.id;
      const events = page.records.map(r => {
        const allDay = !!r['is_all_day'];
        const day = (v: string) => new Date(+v.slice(0, 4), +v.slice(5, 7) - 1, +v.slice(8, 10));
        const start = allDay ? day(r['start_at']) : new Date(r['start_at']), end = allDay ? day(r['end_at']) : new Date(r['end_at']);
        return { rec: r, start, end, allDay, past: end < now, theirs: r['owner_id'] !== me };
      });
      this.load.set({ state: 'ready', key, events });
      if (this.view() === 'day' && !this.pop().open()) this.who(this.shown());
      this.due();
    } catch (e) {
      if (mine === this.asked) this.load.set({ state: 'failed', said: refusal(e).lines.map(l => l.text).join(' ') });
    }
  }

  /** The events on a day: all-day ones first, then by time. */
  private on(d: Date) {
    const from = d.getTime(), to = addDays(d, 1).getTime();
    return this.events().filter(e => (e.allDay ? e.start.getTime() <= from && (e.end.getTime() > from || e.end.getTime() === e.start.getTime()) : e.start.getTime() < to && e.end.getTime() > from)).sort((a, b) => +b.allDay - +a.allDay || a.start.getTime() - b.start.getTime());
  }

  private dayOf(date: Date, month?: number) {
    const events = this.on(date), timed = events.filter(e => !e.allDay);
    return { date, key: isoDay(date), today: isoDay(date) === isoDay(this.now()), inMonth: month === undefined || date.getMonth() === month, events, allDay: events.filter(e => e.allDay), placed: this.place(date, timed) };
  }

  /** Timed events in the grid: side by side where they overlap, each as wide as its cluster allows. */
  private place(d: Date, evs: Ev[]): Placed[] {
    const out: Placed[] = [], from = d.getTime(), to = addDays(d, 1).getTime();
    let cluster: Placed[] = [], ends: number[] = [], until = 0;
    const close = () => cluster.forEach(p => (p.lanes = ends.length));
    for (const ev of evs) {
      const s = Math.max(ev.start.getTime(), from), e = Math.min(ev.end.getTime(), to);
      if (s >= until) {
        close();
        cluster = [];
        ends = [];
      }
      let lane = ends.findIndex(x => x <= s);
      if (lane < 0) lane = ends.push(e) - 1;
      else ends[lane] = e;
      const p = { ev, top: ((s - from) / 3_600_000) * hour, height: Math.max(22, ((e - s) / 3_600_000) * hour - 2), lane, lanes: 1 };
      cluster.push(p);
      out.push(p);
      until = Math.max(until, e);
    }
    close();
    return out;
  }

  /** How many lines of time and place a block as tall as this has room for, under its subject. */
  protected lines(height: number) { return Math.max(1, Math.floor((height - 26) / 15)); }
  protected hue(e: Ev) { return hueOf(e.rec['what_id.object']); }

  protected clock(d: Date) { return clock.format(d).replace(':00', ''); }
  protected hourName(h: number) { return hourLabel.format(new Date(2000, 0, 1, h)); }
  protected dayLabel(d: Date) {
    const n = Math.round((midnight(d).getTime() - midnight(this.now()).getTime()) / dayMs);
    return n === 0 ? 'Today' : n === 1 ? 'Tomorrow' : n === -1 ? 'Yesterday' : `${dayName.format(d)}, ${short.format(d)}`;
  }
  protected range(e: Ev) {
    if (e.allDay) return `${this.dayLabel(e.start)}, all day`;
    return `${this.dayLabel(e.start)}, ${this.clock(e.start)} – ${this.clock(e.end)}`;
  }
  protected sub(e: Ev) { return [e.rec['location'], e.rec['what_id.name'] ?? e.rec['who_id.name']].filter(Boolean).join(' · '); }
  protected answer(r: string) { return ({ accepted: 'Coming', declined: 'Not coming', tentative: 'Maybe' } as Record<string, string>)[r] ?? ''; }

  /** A day on a computer keeps the event in hand beside its hours; anywhere else it opens by its block. */
  protected open(e: Ev, at: HTMLElement) {
    this.picked.set(e);
    if (this.view() !== 'day' || innerWidth < 960) this.pop().show(at);
    this.who(e);
  }

  private who(e: Ev | undefined) {
    this.coming.set([]);
    if (e && (e.rec['subject'] !== 'Busy' || !e.theirs)) this.sales.attendees(e.rec['id']).then(a => (this.picked() ?? this.shown()) === e && this.coming.set(a), () => {});
  }

  /** The tasks of the days shown, read with them. */
  private async due() {
    if (this.view() === 'month' || !this.api.object('task')) return this.tasks.set([]);
    const days = this.days();
    const page = await this.api.list('task', { scope: 'mine', filters: [{ field: 'due_date', op: '>=', value: days[0].key }, { field: 'due_date', op: '<=', value: days.at(-1)!.key }, { field: 'completed_at', op: 'blank', value: null }], fields: ['subject', 'type', 'due_date', 'status', 'what_id', 'who_id'], sort: ['due_date'], limit: 100 }).catch(() => ({ records: [] as Rec[] }));
    this.tasks.set(page.records);
  }

  /** A task ticked beside its day is done, and leaves the day. */
  protected async tick(task: Rec) {
    this.tasks.update(all => all.filter(x => x !== task));
    try {
      await this.sales.complete(task['id']);
    } catch (e) {
      this.tasks.update(all => [...all, task]);
      this.toasts.show(refusal(e).lines.map(l => l.text).join(' '));
    }
  }

  /** A new event at a time pressed in the grid, or on a day at nine. */
  protected add(d: Date, minutes = 9 * 60) {
    if (!this.mayAdd()) return;
    const start = new Date(d.getFullYear(), d.getMonth(), d.getDate(), 0, minutes);
    this.shell.new('event', { start_at: stamp(start), end_at: stamp(new Date(start.getTime() + 3_600_000)) }, true);
  }

  protected pressDay(e: MouseEvent, d: Date) {
    if (innerWidth < 640) return this.choose(d);
    if (e.target === e.currentTarget) this.add(d);
  }

  protected pressSlot(e: MouseEvent, d: Date) {
    if (e.target !== e.currentTarget) return;
    this.add(d, Math.floor(e.offsetY / (hour / 2)) * 30);
  }
}
