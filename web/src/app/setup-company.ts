import { Component, computed, inject, signal } from '@angular/core';
import { RouterLink } from '@angular/router';
import { Api, refusal } from './api';
import { monthName, wall } from './crm/format';
import { Glyph, Info } from './crm/marks';
import { Week } from './setup-week';
import { Company, SetupApi, zoneName } from './setup-api';
import { t } from './i18n';
import { Toasts } from './ui';

const intl = Intl as unknown as { supportedValuesOf(k: string): string[] };
/** A time of day from minutes: "9 AM", "5:30 PM". */
export function clock(m: number): string {
  const h = Math.floor(m / 60) % 24, min = m % 60;
  return `${h % 12 || 12}${min ? ':' + String(min).padStart(2, '0') : ''} ${h < 12 ? 'AM' : 'PM'}`;
}

/**
 * The company: its name, its currency and its time zone, each picked by the name people
 * know it by; and the hours it works, drawn as a week: a day a row, its hours a bar on the
 * day's track, moved by dragging the bar or either of its ends, or with the arrow keys.
 */
@Component({
  selector: 'app-setup-company',
  imports: [Glyph, Info, RouterLink, Week],
  template: `
    <header class="su-head"><h1>Company</h1></header>
    @if (failed()) {
      <div class="state" role="alert"><span class="lg"><crm-i m="failed" [s]="24" /></span><h2>The company’s settings didn’t load</h2><p>{{ failed() }}</p><button type="button" class="btn" (click)="load()"><crm-i m="refresh" [s]="18" />Try again</button></div>
    } @else if (!c()) {
      <div class="co2" role="status" aria-label="Loading"><div class="card co">@for (r of [0, 1, 2]; track r) {<span class="skel" style="width:30%"></span><span class="skel" style="height:40px"></span>}</div><div class="card co">@for (r of [0, 1, 2, 3, 4, 5, 6]; track r) {<span class="skel" style="height:14px"></span>}</div></div>
    } @else {
      <form class="co2" (submit)="$event.preventDefault(); save()">
        <section class="card co">
          <div class="field"><label for="co-n">Name</label><input id="co-n" [value]="c()!.name" (input)="set({ name: $any($event.target).value })" /></div>
          <div class="field"><label for="co-c">Currency<crm-info text="Amounts already saved keep their numbers: they are not converted." /></label>
            <select id="co-c" (change)="set({ currency: $any($event.target).value })" [class.invalid]="said() === 'currency'">@for (x of currencies; track x.code) {<option [value]="x.code" [selected]="x.code === c()!.currency">{{ x.label }}</option>}</select>
          </div>
          <div class="field"><label for="co-z">Time zone<span class="grow"></span><span class="co-now">{{ now() }} now</span></label>
            <select id="co-z" (change)="set({ time_zone: $any($event.target).value })">@for (g of zones; track g.region) {<optgroup [label]="g.region">@for (z of g.zones; track z.id) {<option [value]="z.id" [selected]="z.id === c()!.time_zone">{{ z.label }}</option>}</optgroup>}</select>
          </div>
        </section>
        <section class="card co" aria-label="Hours">
          <p class="field-label">Hours<crm-info [text]="t('company.hours_about', 'The default business hours: a case counts in them unless its team has hours of its own. Each set of hours keeps its own time zone and holidays.')" /><span class="grow"></span><span>{{ total() }}</span><a class="co-all" routerLink="/setup/hours">{{ t('company.every_hours', 'Every set of hours') }}</a></p>
          <p class="meta co-how">{{ t('company.hours_how', 'Drag a bar or its ends. Press a closed day to open it.') }}</p>
          <app-week [hours]="c()!.hours" (hoursChange)="set({ hours: $event })" />
        </section>
        <section class="card co" aria-labelledby="co-y">
          <p class="field-label" id="co-y">{{ t('company.fiscal_year', 'Fiscal year') }}<crm-info text="The month the company’s year starts in. Its quarters count from it: the forecast, Home’s “Won this quarter”, and every report’s and dashboard’s this quarter, last quarter and this year." /><span class="grow"></span><span>{{ yearSaid() }}</span></p>
          <div class="fy" role="radiogroup" aria-label="The month the year starts in">
            @for (m of months(); track m.n) {
              <button type="button" role="radio" [class]="'fy-m q' + m.q" [class.first]="m.first" [class.start]="m.n === c()!.fiscal_year_month" [class.now]="m.now" [attr.aria-checked]="m.n === c()!.fiscal_year_month" [attr.tabindex]="m.n === c()!.fiscal_year_month ? 0 : -1" [attr.aria-label]="m.long" (click)="set({ fiscal_year_month: m.n })" (keydown)="stepMonth($event)">
                <span class="fy-q">@if (m.first) {Q{{ m.q }}}</span><b>{{ m.short }}</b>
              </button>
            }
          </div>
          <p class="meta co-how fy-key">{{ t('company.fiscal_how', 'Press the month it starts in.') }}<span><i class="fy-dot" aria-hidden="true"></i>{{ t('company.this_month', 'This month') }}</span></p>
        </section>
        <section class="card co" aria-label="Quotes">
          <div class="field"><label for="co-t">Quote terms<crm-info text="Every new quote starts with these terms, and its page shows them under the totals. A quote can change its own." /></label>
            <textarea id="co-t" rows="5" placeholder="Prices hold until the date above. Half is due with the order." [value]="c()!.quote_terms" (input)="set({ quote_terms: $any($event.target).value })"></textarea>
          </div>
          <div class="field"><label for="co-r">{{ t('company.tax_rate', 'Sales tax') }}<crm-info [text]="t('company.tax_rate_about', 'Every quote adds it on its lines. A customer or a line marked tax exempt pays none, and its quote says so. A quote already sent keeps the tax it was sent with.')" /></label>
            <span class="co-pct"><input id="co-r" inputmode="decimal" [value]="c()!.tax_rate" [class.invalid]="said() === 'tax_rate'" (input)="set({ tax_rate: +$any($event.target).value.replace(',', '.') })" /><span aria-hidden="true">%</span></span>
          </div>
        </section>
        <section class="card co" aria-labelledby="co-d">
          <p class="field-label" id="co-d">{{ t('company.documents', 'On documents') }}<crm-info [text]="t('company.documents_about', 'What every quote is signed with: your mark, your address as you write it, how to reach you, and your registration or tax number.')" /></p>
          <div class="co-logo">
            <span class="co-mark">@if (c()!.has_logo) {<img [src]="'/api/setup/company/logo?v=' + logoAt()" [alt]="t('company.logo', 'Logo')" />} @else {<b>{{ (c()!.name || '?').slice(0, 1).toUpperCase() }}</b>}</span>
            <label class="btn sm">{{ c()!.has_logo ? t('company.logo_change', 'Change logo') : t('company.logo_add', 'Add a logo') }}<input type="file" accept="image/png,image/jpeg,image/webp,image/gif" hidden (change)="logo($any($event.target).files?.[0]); $any($event.target).value = ''" /></label>
            @if (c()!.has_logo) {<button type="button" class="btn quiet sm" (click)="logo(null)">{{ t('company.logo_remove', 'Remove') }}</button>}
            @if (logoSaid()) {<span class="form-error" role="alert"><crm-i m="late" [s]="16" />{{ logoSaid() }}</span>}
          </div>
          <div class="field"><label for="co-a">{{ t('company.address', 'Address') }}</label><textarea id="co-a" rows="3" [value]="c()!.document_address" [class.invalid]="said() === 'document_address'" (input)="set({ document_address: $any($event.target).value })"></textarea></div>
          <div class="field"><label for="co-p">{{ t('company.phone', 'Phone') }}</label><input id="co-p" type="tel" [value]="c()!.document_phone" (input)="set({ document_phone: $any($event.target).value })" /></div>
          <div class="field"><label for="co-e">{{ t('company.email', 'Email') }}</label><input id="co-e" type="email" [value]="c()!.document_email" [class.invalid]="said() === 'document_email'" (input)="set({ document_email: $any($event.target).value })" /></div>
          <div class="field"><label for="co-x">{{ t('company.tax_number', 'Registration or tax number') }}</label><input id="co-x" [value]="c()!.document_tax_number" (input)="set({ document_tax_number: $any($event.target).value })" /></div>
        </section>
        @if (dirty()) {
          <div class="savebar" role="status">@if (problem()) {<span class="form-error"><crm-i m="late" [s]="16" />{{ problem() }}</span>} @else {<span class="meta">Not saved</span>}
            <button type="button" class="btn quiet" (click)="c.set(saved()); problem.set('')">Undo</button><button class="btn primary" [disabled]="busy()">Save</button></div>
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
  protected readonly logoSaid = signal('');
  protected readonly logoAt = signal(Date.now());
  /** A logo is put on documents at once, apart from the form's Save: it is a file, not a field. */
  protected async logo(file: File | null | undefined) {
    if (file === undefined) return;
    this.logoSaid.set('');
    try {
      await this.setup.setLogo(file);
      this.logoAt.set(Date.now());
      for (const sig of [this.c, this.saved]) sig.update(c => ({ ...c!, has_logo: !!file }));
    } catch (e) {
      this.logoSaid.set(refusal(e).lines[0].text);
    }
  }
  /** Every currency by its code, its name and its sign: "USD · US Dollar ($)". */
  protected readonly currencies = intl.supportedValuesOf('currency').map(code => {
    const sign = new Intl.NumberFormat('en', { style: 'currency', currency: code, currencyDisplay: 'narrowSymbol' }).formatToParts(0).find(p => p.type === 'currency')!.value;
    return { code, label: `${code} · ${new Intl.DisplayNames(['en'], { type: 'currency' }).of(code)}${sign === code ? '' : ` (${sign})`}` };
  });
  /** Every time zone by the name people call it and its city, under its part of the world. */
  protected readonly zones = (() => {
    const by = new Map<string, { id: string; label: string }[]>([['UTC', [{ id: 'UTC', label: 'UTC · Coordinated Universal Time' }]]]);
    for (const id of intl.supportedValuesOf('timeZone')) {
      const region = id.split('/')[0];
      if (id !== 'UTC') by.set(region, [...(by.get(region) ?? []), { id, label: `${id.split('/').at(-1)!.replace(/_/g, ' ')} · ${zoneName(id)}` }]);
    }
    return [...by].map(([region, zones]) => ({ region, zones }));
  })();
  protected readonly c = signal<Company | undefined>(undefined);
  protected readonly saved = signal<Company | undefined>(undefined);
  protected readonly failed = signal('');
  protected readonly problem = signal('');
  protected readonly said = signal('');
  protected readonly busy = signal(false);
  protected readonly dirty = computed(() => JSON.stringify(this.c()) !== JSON.stringify(this.saved()));
  protected readonly now = computed(() => new Intl.DateTimeFormat('en-US', { timeZone: this.c()!.time_zone, hour: 'numeric', minute: '2-digit' }).format(new Date()));
  /** The twelve months in the calendar's order, each tinted by the quarter of the company's year it falls in. */
  protected readonly months = computed(() => {
    const start = this.c()!.fiscal_year_month, now = wall().getMonth() + 1;
    return Array.from({ length: 12 }, (_, i) => {
      const n = i + 1, at = (n - start + 12) % 12;
      return { n, short: monthName(n), long: monthName(n, true), q: Math.floor(at / 3) + 1, first: at % 3 === 0, now: n === now };
    });
  });
  /** Where the year runs, in words: "Feb – Jan". */
  protected readonly yearSaid = computed(() => `${monthName(this.c()!.fiscal_year_month)} – ${monthName(((this.c()!.fiscal_year_month + 10) % 12) + 1)}`);
  /** The arrow keys move the year's start a month at a time, as a radio group's do. */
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
    return m ? `${+(m / 60).toFixed(1)}h a week` : 'Closed all week';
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

  protected set(patch: Partial<Company>) { this.c.update(c => ({ ...c!, ...patch })); this.problem.set(''); }

  protected async save() {
    this.busy.set(true);
    try {
      const c = await this.setup.setCompany(this.c()!);
      this.saved.set(c);
      this.c.set(structuredClone(c));
      this.toasts.show('Saved the company');
    } catch (e) {
      const r = refusal(e);
      this.said.set(r.lines[0].field);
      this.problem.set(r.lines.map(l => l.text).join(' '));
    } finally {
      this.busy.set(false);
    }
  }
}
