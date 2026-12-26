import { Component, computed, inject, signal } from '@angular/core';
import { NgComponentOutlet } from '@angular/common';
import { RouterLink } from '@angular/router';
import { Api, refusal } from '../api';
import { Typed } from '../form/typed';
import { monthName, nowIn, num, wall, zoneLabel } from '../format';
import { Glyph, Info } from '../marks/marks';
import { own } from './kind';
import { Week, zoneGroups } from './week';
import { Company, SetupApi } from './api';
import { lang, t } from '../i18n';
import { Toasts } from '../../ui';

const intl = Intl as unknown as { supportedValuesOf(k: string): string[] };
@Component({
  selector: 'app-setup-company',
  imports: [Glyph, Info, NgComponentOutlet, RouterLink, Typed, Week],
  template: `
    <header class="su-head"><h1>{{ t('setup.page.company', 'Company') }}</h1></header>
    @if (failed()) {
      <div class="state" role="alert"><span class="lg"><app-i m="failed" [s]="24" /></span><h2>{{ t('company.failed', 'The company’s settings didn’t load') }}</h2><p>{{ failed() }}</p><button type="button" class="btn" (click)="load()"><app-i m="refresh" [s]="18" />{{ t('common.try_again', 'Try again') }}</button></div>
    } @else if (!c()) {
      <div class="co2" role="status" [attr.aria-label]="t('common.loading', 'Loading')"><div class="card co">@for (r of [0, 1, 2]; track r) {<span class="skel" style="width:30%"></span><span class="skel" style="height:40px"></span>}</div><div class="card co">@for (r of [0, 1, 2, 3, 4, 5, 6]; track r) {<span class="skel" style="height:14px"></span>}</div></div>
    } @else {
      <form class="co2" (submit)="$event.preventDefault(); save()">
        <section class="card co">
          <div class="field"><label for="co-n">{{ t('common.name', 'Name') }}</label><input id="co-n" [value]="c()!.name" (input)="set({ name: $any($event.target).value })" /></div>
          <div class="field"><label for="co-c">{{ t('company.currency_word', 'Currency') }}<app-info [text]="t('company.currency_about', 'Amounts already saved keep their numbers: they are not converted.')" /></label>
            <select id="co-c" (change)="set({ currency: $any($event.target).value })" [class.invalid]="said() === 'currency'">@for (x of currencies; track x.code) {<option [value]="x.code" [selected]="x.code === c()!.currency">{{ x.label }}</option>}</select>
          </div>
          <div class="field"><label for="co-z">{{ t('company.zone_word', 'Time zone') }}<span class="grow"></span><span class="co-now">{{ t('company.now', '{time} now', { time: now() }) }}</span></label>
            <select id="co-z" (change)="set({ time_zone: $any($event.target).value })">@for (g of zones; track g.region) {<optgroup [label]="g.region">@for (z of g.zones; track z.id) {<option [value]="z.id" [selected]="z.id === c()!.time_zone">{{ z.label }}</option>}</optgroup>}</select>
          </div>
          <div class="field"><label for="co-f">{{ t('company.file', 'Largest attachment, in MB') }}<app-info [text]="t('company.file_about', '2048, which is 2 GB, is the most. A file never takes more than the room there is, which Storage shows.')" /></label><input id="co-f" type="number" min="1" max="2048" [typed]="c()!.largest_file" [class.invalid]="said() === 'largest_file'" (input)="set({ largest_file: +$any($event.target).value })" /></div>
          <label class="co-sw">{{ t('company.emoji', 'Everyone may add emoji') }}<input type="checkbox" role="switch" class="swi" [checked]="c()!.emoji_open" (change)="set({ emoji_open: $any($event.target).checked })" /></label>
        </section>
        <section class="card co" [attr.aria-label]="t('company.hours', 'Hours')">
          <p class="field-label">{{ t('company.hours', 'Hours') }}@if (own.hours; as h) {<app-info [text]="h.info()" />}<span class="grow"></span><span>{{ total() }}</span>@if (own.hours; as h) {<a class="co-all" [routerLink]="h.link">{{ h.all() }}</a>}</p>
          <p class="meta co-how">{{ t('company.hours_how', 'Drag a bar or its ends. Press a closed day to open it.') }}</p>
          <app-week [hours]="c()!.hours" (hoursChange)="set({ hours: $event })" />
        </section>
        <section class="card co" aria-labelledby="co-y">
          <p class="field-label" id="co-y">{{ t('company.fiscal_year', 'Fiscal year') }}@if (own.year; as said) {<app-info [text]="said()" />}<span class="grow"></span><span>{{ yearSaid() }}</span></p>
          <div class="fy" role="radiogroup" [attr.aria-label]="t('company.year_month', 'The month the year starts in')">
            @for (m of months(); track m.n) {
              <button type="button" role="radio" [class]="'fy-m q' + m.q" [class.first]="m.first" [class.start]="m.n === c()!.fiscal_year_month" [class.now]="m.now" [attr.aria-checked]="m.n === c()!.fiscal_year_month" [attr.tabindex]="m.n === c()!.fiscal_year_month ? 0 : -1" [attr.aria-label]="m.long" (click)="set({ fiscal_year_month: m.n })" (keydown)="stepMonth($event)">
                <span class="fy-q">@if (m.first) {Q{{ m.q }}}</span><b>{{ m.short }}</b>
              </button>
            }
          </div>
          <p class="meta co-how fy-key">{{ t('company.fiscal_how', 'Press the month it starts in.') }}<span><i class="fy-dot" aria-hidden="true"></i>{{ t('company.this_month', 'This month') }}</span></p>
        </section>
        <ng-container *ngComponentOutlet="own.company ?? null; inputs: { page: this }" />
        @if (dirty()) {
          <div class="savebar" role="status">@if (problem()) {<span class="form-error"><app-i m="late" [s]="16" />{{ problem() }}</span>} @else {<span class="meta">{{ t('common.not_saved', 'Not saved') }}</span>}
            <button type="button" class="btn quiet" (click)="c.set(saved()); problem.set('')">{{ t('common.undo', 'Undo') }}</button><button class="btn primary" [disabled]="busy()">{{ t('common.save', 'Save') }}</button></div>
        }
      </form>
    }
  `,
})
export class SetupCompany {
  protected readonly api = inject(Api);
  private readonly setup = inject(SetupApi);
  private readonly toasts = inject(Toasts);
  protected readonly t = t;
  protected readonly own = own();
  protected readonly currencies = intl.supportedValuesOf('currency').map(code => {
    const sign = new Intl.NumberFormat(lang(), { style: 'currency', currency: code, currencyDisplay: 'narrowSymbol' }).formatToParts(0).find(p => p.type === 'currency')!.value;
    return { code, label: `${code} · ${new Intl.DisplayNames([lang()], { type: 'currency' }).of(code)}${sign === code ? '' : ` (${sign})`}` };
  });
  protected readonly zones = zoneGroups(zoneLabel);
  readonly c = signal<Company | undefined>(undefined);
  readonly saved = signal<Company | undefined>(undefined);
  protected readonly failed = signal('');
  protected readonly problem = signal('');
  readonly said = signal('');
  protected readonly busy = signal(false);
  protected readonly dirty = computed(() => JSON.stringify(this.c()) !== JSON.stringify(this.saved()));
  protected readonly now = computed(() => nowIn(this.c()!.time_zone));
  protected readonly months = computed(() => {
    const start = this.c()!.fiscal_year_month, now = wall().getMonth() + 1;
    return Array.from({ length: 12 }, (_, i) => {
      const n = i + 1, at = (n - start + 12) % 12;
      return { n, short: monthName(n), long: monthName(n, true), q: Math.floor(at / 3) + 1, first: at % 3 === 0, now: n === now };
    });
  });
  protected readonly yearSaid = computed(() => `${monthName(this.c()!.fiscal_year_month)} – ${monthName(((this.c()!.fiscal_year_month + 10) % 12) + 1)}`);
  protected stepMonth(e: KeyboardEvent) {
    const by = ['ArrowRight', 'ArrowDown'].includes(e.key) ? 1 : ['ArrowLeft', 'ArrowUp'].includes(e.key) ? -1 : 0;
    if (!by) return;
    e.preventDefault();
    const n = ((this.c()!.fiscal_year_month - 1 + by + 12) % 12) + 1;
    this.set({ fiscal_year_month: n });
    ((e.currentTarget as HTMLElement).parentElement!.children[n - 1] as HTMLElement).focus();
  }
  protected readonly total = computed(() => {
    const m = this.c()!.hours.reduce((n, h) => n + h.to_minute - h.from_minute, 0);
    return m ? t('company.week_hours', '{n}h a week', { n: num(Math.round(m / 6) / 10) }) : t('company.closed_week', 'Closed all week');
  });

  constructor() {
    if (this.api.browser) this.load();
  }

  protected async load() {
    this.failed.set('');
    try {
      const c = await this.setup.company();
      this.saved.set(c);
      this.c.set(structuredClone(c));
    } catch (e) {
      this.failed.set(refusal(e).lines[0].text);
    }
  }

  set(patch: object) { this.c.update(c => ({ ...c!, ...patch })); this.problem.set(''); }

  protected async save() {
    this.busy.set(true);
    try {
      const c = await this.setup.setCompany(this.c()!);
      this.saved.set(c);
      this.c.set(structuredClone(c));
      this.toasts.show(t('company.done', 'Saved the company'));
    } catch (e) {
      const r = refusal(e);
      this.said.set(r.lines[0].field);
      this.problem.set(r.lines.map(l => l.text).join(' '));
    } finally {
      this.busy.set(false);
    }
  }
}
