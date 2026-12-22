import { Component, ElementRef, ViewEncapsulation, afterRenderEffect, computed, effect, inject, input, output, resource, signal, untracked } from '@angular/core';
import { MailApi } from '../mail-api';
import { Api } from '../base/api';
import { t } from '../base/i18n';
import { first, isoDay, list, num, timeOf, toDate, weekdayName, when } from '../base/format';
import { Face } from '../base/marks/marks';

/**
 * When everyone asked is free, as a strip to pick from: the days that have a free time, and
 * under the chosen day its times. The soonest is picked to begin with. The times are read
 * from the calendars of the person and the colleagues named, and their events here.
 *
 *   <crm-free [minutes]="30" [colleagues]="[4]" [value]="start()" (picked)="start.set($event)" />
 */
@Component({
  selector: 'crm-free',
  styleUrl: './mail.css',
  encapsulation: ViewEncapsulation.None,
  imports: [Face],
  template: `
    @if (!days()) {
      <div class="fr-times" role="status" aria-label="Finding free times">@for (w of [64, 64, 64, 64]; track $index) {<span class="skel" [style.width.px]="w" style="height:32px;border-radius:999px"></span>}</div>
    } @else if (!days()!.length) {
      <p class="fr-no">No free time in the next two weeks</p>
    } @else {
      <!-- Whose free time it is: the person's own and the colleagues asked, whose calendars are read. -->
      <p class="fr-who"><span class="avs">@for (n of whose(); track $index) {<crm-face [name]="n" size="sm" />}</span><span class="meta">{{ whoseSaid() }}</span></p>
      <div class="fr-days" role="tablist" aria-label="Day">
        @for (d of days(); track d.day) {<button type="button" role="tab" [class.on]="d.day === day()" [attr.aria-selected]="d.day === day()" [attr.aria-label]="d.label" (click)="pickDay(d)"><span class="meta">{{ d.weekday }}</span><b>{{ d.date }}</b></button>}
      </div>
      <div class="fr-times" role="radiogroup" aria-label="Free times">
        @for (t of times(); track t) {<button type="button" role="radio" class="chip" [class.on]="t === value()" [attr.aria-checked]="t === value()" (click)="picked.emit(t)">{{ timeOf(t) }}</button>}
      </div>
    }
  `,
})
export class FreeTimes {
  readonly minutes = input.required<number>();
  readonly colleagues = input<number[]>([]);
  readonly value = input('');
  readonly picked = output<string>();
  private readonly mail = inject(MailApi);
  private readonly api = inject(Api);
  protected readonly timeOf = timeOf;
  protected readonly t = t;
  /** Whose calendars the times are read from: the person's, then the colleagues asked. */
  protected readonly whose = computed(() => [this.api.me()?.name ?? '', ...this.colleagues().map(id => this.api.people().get(id) ?? '')].filter(Boolean));
  /** Whose free time, by name: "When you and Tom are free". */
  protected readonly whoseSaid = computed(() => {
    const others = this.whose().slice(1).map(first);
    return others.length ? t('free.with', 'When you and {others} are free', { others: list(others) }) : t('free.you', 'When you are free');
  });
  private readonly free = resource({ params: () => ({ minutes: this.minutes(), colleagues: this.colleagues() }), loader: ({ params }) => this.mail.free(params.minutes, 14, params.colleagues).catch(() => [] as string[]) });
  /** The first eight days with a free time, each with its times by the company's clock. */
  protected readonly days = computed(() => {
    if (!this.free.hasValue()) return undefined;
    const by = new Map<string, string[]>();
    for (const t of this.free.value()) by.set(isoDay(toDate(t)), [...(by.get(isoDay(toDate(t))) ?? []), t]);
    // Each day written one way, its weekday over its date, so a strip never mixes names and dates.
    return [...by].slice(0, 8).map(([day, times]) => ({ day, times, label: when(day), weekday: weekdayName(toDate(day).getDay()), date: num(toDate(day).getDate()) }));
  });
  protected readonly day = signal('');
  protected readonly times = computed(() => this.days()?.find(d => d.day === this.day())?.times ?? []);

  constructor() {
    // The chosen day stands in view in a strip that slides, however the strip was drawn again (a colleague asked reads the times anew).
    const host = inject<ElementRef<HTMLElement>>(ElementRef);
    afterRenderEffect(() => {
      this.day(); this.days();
      const strip = host.nativeElement.querySelector<HTMLElement>('.fr-days'), on = strip?.querySelector<HTMLElement>('.on');
      if (!strip || !on) return;
      const [a, b] = [on.getBoundingClientRect(), strip.getBoundingClientRect()];
      strip.scrollBy({ left: a.left + a.width / 2 - (b.left + b.width / 2) });
    });
    // What is free is known: the soonest is picked, unless a time still free was picked already.
    effect(() => {
      const days = this.days();
      if (!days?.length) return;
      untracked(() => {
        const held = days.find(d => d.times.includes(this.value()));
        this.day.set((held ?? days[0]).day);
        if (!held) this.picked.emit(days[0].times[0]);
      });
    });
  }

  protected pickDay(d: { day: string; times: string[] }) {
    this.day.set(d.day);
    this.picked.emit(d.times[0]);
  }
}
