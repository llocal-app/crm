import { Component, ViewEncapsulation, computed, inject, signal } from '@angular/core';
import { RouterLink } from '@angular/router';
import { Api, Rec, refusal } from './base/api';
import { Dialog } from './base/form/form';
import { fullDay, hourSpan, monthName, nowIn, today, zoneLabel } from './base/format';
import { Add, Face, Glyph, Info, Late } from './base/marks/marks';
import { Holiday, Schedule, Support } from './crm/support';
import { t } from './base/i18n';
import { Week, zoneGroups } from './base/setup/week';
import { Toasts } from './ui';

/**
 * Business hours: every set the company keeps, the default first, each a card with its name,
 * its time zone and the time there now, its week to paint, the teams whose cases take it and the
 * response times that name it. Under them the holidays, each typed once and kept by the hours
 * pressed beside it. A name, a zone or a week waits for Save; the rest is kept as it is pressed.
 */
@Component({
  selector: 'app-setup-hours',
  styleUrls: ['./crm/support-setup.css'],
  encapsulation: ViewEncapsulation.None,
  imports: [Add, Dialog, Face, Glyph, Info, Late, RouterLink, Week],
  template: `
    <header class="su-head"><h1>{{ t('hours.title', 'Business hours') }}</h1><app-info [text]="t('hours.about', 'When the clocks of response times run. A case counts in its team’s hours, or in the default’s; someone may pick others on the case.')" />
      @if (all()) {<button type="button" class="btn" [class.primary]="!dirty()" (click)="add()"><app-i m="new" [s]="18" />{{ t('hours.new', 'New hours') }}</button>}
    </header>
    @if (failed()) {
      <div class="state" role="alert"><span class="lg"><app-i m="failed" [s]="24" /></span><h2>{{ t('hours.failed', 'The business hours didn’t load') }}</h2><p>{{ failed() }}</p><button type="button" class="btn" (click)="load()"><app-i m="refresh" [s]="18" />{{ t('common.try_again', 'Try again') }}</button></div>
    } @else if (!all()) {
      <div class="card hs skel-c" role="status" [attr.aria-label]="t('common.loading', 'Loading')"><span class="skel" [style.width.%]="30"></span><span class="skel block"></span></div>
    } @else {
      @for (s of all(); track s.id) {
        <section class="card hs" [attr.aria-label]="s.name || t('hours.new', 'New hours')">
          <div class="sl-h">
            <input class="sl-name" [attr.aria-label]="t('hours.name_label', 'Name')" [placeholder]="t('hours.name_label', 'Name')" [value]="s.name" #n (input)="set(s, { name: n.value })" [class.invalid]="wrong()[s.id]?.['name']" />
            @if (s.is_default) {
              <span class="chip hs-def" [title]="t('hours.default_about', 'A case counts in these hours when its team has none of its own.')">{{ t('hours.default', 'Default') }}</span>
            } @else if (s.id > 0) {
              <button type="button" class="btn quiet sm" (click)="makeDefault(s)">{{ t('hours.make_default', 'Make default') }}</button>
            }
            <span class="grow"></span>
            <label class="chip pickc hs-z" [title]="t('hours.zone_label', 'Time zone')"><app-i m="web" [s]="14" /><select [attr.aria-label]="t('hours.zone_of', 'Time zone of {name}', { name: s.name })" #z (change)="set(s, { time_zone: z.value })">@for (g of zones; track g.region) {<optgroup [label]="g.region">@for (o of g.zones; track o.id) {<option [value]="o.id" [selected]="o.id === s.time_zone">{{ o.label }}</option>}</optgroup>}</select><app-i m="opens" [s]="12" [b]="true" /></label>
            <span class="meta hs-now">{{ t('hours.now_there', '{time} there now', { time: now(s.time_zone) }) }}</span>
            @if (!s.is_default) {<button type="button" class="btn quiet sm icon" [attr.aria-label]="t('hours.remove_name', 'Remove {name}', { name: s.name })" [title]="t('hours.remove', 'Remove')" (click)="removing.set(s)"><app-i m="delete" [s]="16" /></button>}
          </div>
          @for (e of problems(s); track e) {<p class="field-error" role="alert"><app-late>{{ e }}</app-late></p>}
          <app-week [hours]="s.week" (hoursChange)="set(s, { week: $event })" />
          <p class="meta hs-sum">{{ total(s) }}</p>
          @if (s.id > 0) {
            <div class="hs-uses">
              <span class="hs-k"><app-i m="people" [s]="16" />{{ t('hours.teams', 'Teams') }}</span>
              @for (g of teamsOf(s); track g.id) {
                <span class="chip hs-team"><app-face [name]="g.name" size="sm" [team]="true" />{{ g.name }}<button type="button" class="hs-x" [attr.aria-label]="t('hours.team_off', 'Take {team} off these hours', { team: g.name })" [title]="t('hours.team_off', 'Take {team} off these hours', { team: g.name })" (click)="team(g.id, null)"><app-i m="remove" [s]="12" [b]="true" /></button></span>
              }
              @if (s.is_default) {<span class="meta">{{ t('hours.every_other_team', 'and every team with none of its own') }}</span>}
              @if (others(s).length) {
                <label class="chip pickc hs-add"><app-i m="add" [s]="14" [b]="true" /><select [attr.aria-label]="t('hours.add_team_to', 'Give a team {name}', { name: s.name })" #tm (change)="team(+tm.value, s.id); tm.value = ''"><option value="" selected>{{ t('hours.add_team', 'Team') }}</option>@for (g of others(s); track g.id) {<option [value]="g.id">{{ g.name }}{{ hoursName(g.id) ? ' · ' + hoursName(g.id) : '' }}</option>}</select></label>
              }
              <span class="grow"></span>
              <span class="meta">{{ t('hours.open_cases', '{n, plural, =0 {No open case counts in them} one {# open case counts in them} other {# open cases count in them}}', { n: s.open_cases }) }}</span>
            </div>
            @if (s.rules.length) {
              <div class="hs-uses"><span class="hs-k"><app-i m="promise" [s]="16" />{{ t('hours.named_by', 'Named by') }}</span>@for (r of s.rules; track r.id) {<a class="chip" routerLink="/setup/promises">{{ r.name }}</a>}</div>
            }
          }
        </section>
      } @empty {
        <div class="state"><span class="lg"><app-i m="date" [s]="24" /></span><h2>{{ t('hours.none_yet', 'No business hours yet') }}</h2><p>{{ t('hours.none_about', 'Until there are, every response time counts every hour, day and night.') }}</p><button type="button" class="btn primary" (click)="add()">{{ t('hours.make_first', 'Make the first') }}</button></div>
      }

      <section class="card sl hol" [attr.aria-label]="t('hours.holidays', 'Holidays')">
        <div class="sl-h"><h2>{{ t('hours.holidays', 'Holidays') }}</h2><app-info [text]="t('hours.holidays_about', 'No clock runs on a holiday, in the hours that keep it. A holiday is typed once: press the hours beside it that keep it.')" /><span class="grow"></span><span class="meta">{{ t('hours.holiday_count', '{n, plural, =0 {No holidays} one {# holiday} other {# holidays}}', { n: holidays().length }) }}</span></div>
        <div class="yr" role="img" [attr.aria-label]="t('hours.year', '{n, plural, =0 {The next twelve months, with no holiday} one {The next twelve months, with # holiday} other {The next twelve months, with # holidays}}', { n: ahead().length })">
          @for (m of months; track m; let k = $index) {<span [class.now]="k === 0">{{ m }}</span>}
          @for (h of ahead(); track h.id) {<i [style.left.%]="yearAt(h.start_date)" [style.width.%]="yearSpan(h)" [title]="h.name"></i>}
          <b [style.left]="'max(12px, ' + yearAt(today) + '%)'" [title]="t('hours.today', 'Today')"></b>
        </div>
        <ul class="hol-list">
          @for (h of holidays(); track h.id) {
            <li><app-i m="date" [s]="16" /><b>{{ h.name }}</b><span class="meta">{{ h.end_date !== h.start_date ? t('hours.days', '{from} to {to}', { from: day(h.start_date), to: day(h.end_date) }) : day(h.start_date) }}</span>
              @if (saved().length > 1) {
                <span class="hol-by" role="group" [attr.aria-label]="t('hours.kept_by', 'Kept by')">
                  @for (s of saved(); track s.id) {<button type="button" class="chip hol-k" [class.on]="h.business_hours_ids.includes(s.id)" [attr.aria-pressed]="h.business_hours_ids.includes(s.id)" (click)="keep(h, s)">@if (h.business_hours_ids.includes(s.id)) {<app-i m="done" [s]="12" [b]="true" />}{{ s.name }}</button>}
                </span>
              }
              <button type="button" class="btn quiet sm icon" [attr.aria-label]="t('hours.remove_name', 'Remove {name}', { name: h.name })" [title]="t('hours.remove', 'Remove')" (click)="unholiday(h)"><app-i m="remove" [s]="14" [b]="true" /></button></li>
          }
          <li class="hol-new">
            <form (submit)="$event.preventDefault(); holiday(hn, hd, he)">
              <input class="in" [attr.aria-label]="t('hours.holiday', 'Holiday')" [placeholder]="t('hours.a_holiday', 'A holiday')" #hn /><input class="in" type="date" [attr.aria-label]="t('hours.its_day', 'Its day')" #hd /><input class="in" type="date" [attr.aria-label]="t('hours.its_last_day', 'Its last day, if more than one')" [title]="t('hours.its_last_day', 'Its last day, if more than one')" #he />
              <button class="btn"><app-add>{{ t('hours.add', 'Add') }}</app-add></button>
            </form>
            @if (saved().length > 1) {<p class="meta hol-how">{{ t('hours.kept_by_all', 'A new holiday is kept by every set of hours.') }}</p>}
            @if (holWrong()) {<p class="field-error" role="alert"><app-late>{{ holWrong() }}</app-late></p>}
          </li>
        </ul>
      </section>
      @if (dirty()) {
        <div class="savebar" role="status"><span class="meta">{{ t('common.not_saved', 'Not saved') }}</span><button type="button" class="btn quiet" (click)="undo()">{{ t('common.undo', 'Undo') }}</button><button type="button" class="btn primary" [disabled]="busy()" (click)="save()">{{ t('common.save', 'Save') }}</button></div>
      }
      <app-dialog [open]="!!removing()" (closed)="removing.set(undefined)">
        <h2 head>{{ t('hours.remove_q', 'Remove {name}?', { name: removing()?.name ?? '' }) }}</h2>
        <div class="dialog-body"><p>{{ t('hours.remove_what', '{n, plural, =0 {No open case counts in them. A team that used them takes {fallback}, the default.} one {# open case counts in them. It will count in {fallback}, the default, and its clocks are worked out again; a team that used them takes the default too.} other {# open cases count in them. They will count in {fallback}, the default, and their clocks are worked out again; a team that used them takes the default too.}}', { n: removing()?.open_cases ?? 0, fallback: fallback() }) }}</p>
          @if (removing()?.rules?.length) {<p>{{ t('hours.remove_rules', 'The response times that named them count each case’s own hours.') }}</p>}</div>
        <footer class="dialog-foot"><button type="button" class="btn" (click)="removing.set(undefined)">{{ t('hours.keep', 'Keep them') }}</button><button type="button" class="btn ink" (click)="remove()">{{ t('hours.remove', 'Remove') }}</button></footer>
      </app-dialog>
    }
  `,
})
export class SetupHours {
  protected readonly api = inject(Api);
  private readonly desk = inject(Support);
  private readonly toasts = inject(Toasts);
  protected readonly t = t;
  protected readonly zones = zoneGroups(zoneLabel);
  protected readonly now = nowIn;
  protected readonly day = fullDay;
  protected readonly today = today();
  protected readonly months = Array.from({ length: 12 }, (_, k) => monthName(((new Date().getMonth() + k) % 12) + 1));

  protected readonly all = signal<Schedule[] | undefined>(undefined);
  private readonly kept = signal<Schedule[]>([]);
  protected readonly holidays = signal<Holiday[]>([]);
  private readonly teams = signal<Rec[]>([]);
  protected readonly failed = signal('');
  protected readonly busy = signal(false);
  protected readonly wrong = signal<Record<number, Record<string, string>>>({});
  protected readonly holWrong = signal('');
  protected readonly removing = signal<Schedule | undefined>(undefined);
  private made = 0;

  protected readonly dirty = computed(() => JSON.stringify(this.all() ?? []) !== JSON.stringify(this.kept()));
  /** The hours already kept, which a holiday or a team can be given. */
  protected readonly saved = computed(() => (this.all() ?? []).filter(s => s.id > 0));
  protected readonly fallback = computed(() => this.saved().find(s => s.is_default)?.name ?? '');

  constructor() {
    if (this.api.browser) this.load();
  }

  protected async load() {
    this.failed.set('');
    try {
      const [all, holidays, teams] = await Promise.all([this.desk.hours(), this.desk.holidays(), this.api.cat()?.alone ? { records: [] } : this.api.list('team', { fields: ['name'], limit: 200 })]);
      this.all.set(all); this.kept.set(structuredClone(all)); this.holidays.set(holidays); this.teams.set(teams.records);
    } catch (e) {
      this.failed.set(refusal(e).lines[0].text);
    }
  }

  protected total(s: Schedule) {
    const m = s.week.reduce((n, h) => n + h.to_minute - h.from_minute, 0);
    return m ? t('hours.a_week', '{span} a week', { span: hourSpan(m) }) : t('hours.closed_week', 'Closed all week: its clocks count every hour');
  }
  protected teamsOf(s: Schedule) { return s.team_ids.map(id => ({ id, name: String(this.teams().find(g => g['id'] === id)?.['name'] ?? '') })); }
  protected others(s: Schedule) { return this.teams().filter(g => !s.team_ids.includes(g['id'] as number)).map(g => ({ id: g['id'] as number, name: String(g['name']) })); }
  /** The hours a team takes now, where it is not the default. */
  protected hoursName(team: number) { return this.saved().find(s => s.team_ids.includes(team))?.name ?? ''; }
  protected problems(s: Schedule) { return [...new Set(Object.values(this.wrong()[s.id] ?? {}))]; }

  // ---- A name, a time zone, a week: on the page at once, kept on Save.
  protected set(s: Schedule, change: Partial<Schedule>) { this.all.update(all => all!.map(x => (x === s ? { ...x, ...change } : x))); }
  protected add() {
    const like = this.saved().find(s => s.is_default);
    this.all.update(all => [...(all ?? []), { id: --this.made, name: '', time_zone: like?.time_zone ?? this.api.cat()!.company.time_zone, week: structuredClone(like?.week ?? [1, 2, 3, 4, 5].map(weekday => ({ weekday, from_minute: 540, to_minute: 1020 }))),
      is_default: false, holiday_ids: [], team_ids: [], rules: [], open_cases: 0 }]);
  }
  protected undo() { this.all.set(structuredClone(this.kept())); this.wrong.set({}); }
  protected async save() {
    this.busy.set(true);
    const wrong: Record<number, Record<string, string>> = {};
    for (const s of this.all()!) {
      const was = this.kept().find(k => k.id === s.id);
      if (was && JSON.stringify(was) === JSON.stringify(s)) continue;
      try {
        await this.desk.saveHours({ id: s.id > 0 ? s.id : undefined, name: s.name, time_zone: s.time_zone, week: s.week });
      } catch (e) {
        wrong[s.id] = Object.fromEntries(refusal(e).lines.map(l => [l.field || 'name', l.text]));
      }
    }
    this.busy.set(false);
    this.wrong.set(wrong);
    if (Object.keys(wrong).length) return;
    await this.load();
    this.toasts.show(t('hours.saved', 'Saved. The clocks that count in these hours are being worked out again.'));
  }

  // ---- The default, a team's hours, removing: kept as they are pressed, and what waits for Save stays as it was typed.
  private async act(run: () => Promise<unknown>) {
    try {
      await run();
      const [all, holidays] = await Promise.all([this.desk.hours(), this.desk.holidays()]);
      const typed = new Map((this.all() ?? []).map(s => [s.id, s]));
      this.kept.set(structuredClone(all));
      this.all.set([...all.map(s => { const x = typed.get(s.id); return x ? { ...s, name: x.name, time_zone: x.time_zone, week: x.week } : s; }), ...(this.all() ?? []).filter(s => s.id < 0)]);
      this.holidays.set(holidays);
    } catch (e) {
      this.toasts.show(refusal(e).lines[0].text);
    }
  }
  protected makeDefault(s: Schedule) { return this.act(() => this.desk.makeDefault(s.id)); }
  protected team(team: number, hours: number | null) { return this.act(() => this.desk.teamHours(team, hours)); }
  protected async remove() {
    const s = this.removing()!;
    this.removing.set(undefined);
    if (s.id < 0) return this.all.update(all => all!.filter(x => x !== s));
    await this.act(() => this.desk.removeHours(s.id));
  }

  // ---- Holidays: kept as they are added, pressed and removed.
  private readonly yearFrom = new Date(new Date().getFullYear(), new Date().getMonth(), 1).getTime();
  protected yearAt(day: string) { return ((new Date(day + 'T00:00:00').getTime() - this.yearFrom) / 86_400_000 / 365) * 100; }
  protected yearSpan(h: Holiday) { return Math.max(0.7, ((Date.parse(h.end_date) - Date.parse(h.start_date)) / 86_400_000 + 1) / 3.65); }
  protected readonly ahead = computed(() => this.holidays().filter(h => this.yearAt(h.end_date) >= 0 && this.yearAt(h.start_date) < 100));
  protected async holiday(name: HTMLInputElement, day: HTMLInputElement, last: HTMLInputElement) {
    this.holWrong.set('');
    try {
      await this.desk.saveHoliday({ name: name.value, start_date: day.value, end_date: last.value || day.value });
      name.value = day.value = last.value = '';
      this.holidays.set(await this.desk.holidays());
    } catch (e) {
      this.holWrong.set(refusal(e).lines.map(l => l.text).join(' '));
    }
  }
  protected async keep(h: Holiday, s: Schedule) {
    const ids = h.business_hours_ids.includes(s.id) ? h.business_hours_ids.filter(x => x !== s.id) : [...h.business_hours_ids, s.id];
    try {
      await this.desk.saveHoliday({ ...h, business_hours_ids: ids });
      this.holidays.update(all => all.map(x => (x.id === h.id ? { ...x, business_hours_ids: ids } : x)));
    } catch (e) {
      this.toasts.show(refusal(e).lines[0].text);
    }
  }
  protected async unholiday(h: Holiday) {
    try {
      await this.desk.removeHoliday(h.id);
      this.holidays.update(all => all.filter(x => x.id !== h.id));
      this.toasts.show(t('hours.holiday_removed', 'Removed {name}', { name: h.name }), { undo: async () => { await this.desk.saveHoliday({ name: h.name, start_date: h.start_date, end_date: h.end_date, business_hours_ids: h.business_hours_ids }); this.holidays.set(await this.desk.holidays()); } });
    } catch (e) {
      this.toasts.show(refusal(e).lines[0].text);
    }
  }
}
