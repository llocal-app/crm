import { Component, ViewEncapsulation, computed, inject, input, resource } from '@angular/core';
import { t } from '../i18n';
import { Count, Glyph } from '../marks/marks';
import { Match } from '../marks/match';
import { Found, LinkedApi } from './api';
import { Logo } from './logo';

/** What the person's other apps answer to a search, under this app's own results. */
@Component({
  selector: 'app-results-there',
  imports: [Count, Glyph, Logo, Match],
  styleUrl: './linked.css',
  encapsulation: ViewEncapsulation.None,
  template: `
    @for (a of all(); track a.address) {
      @if (a.results.length || a.asleep || a.failed) {
        <section class="rth" [id]="'rth-' + a.slug">
          <h2><app-logo [of]="a" />{{ a.name }}@if (a.results.length) {<app-count [n]="a.results.length" />}</h2>
          @if (a.results.length) {<div class="sheet">@for (r of a.results; track r.address) {<a [href]="r.address"><b><app-match [text]="r.title" [q]="q()" /></b><span class="meta">{{ r.kind }}{{ r.line && ' · ' + r.line }}</span><app-i m="out" [s]="14" /></a>}</div>}
          @if (a.asleep) {<button type="button" class="btn quiet sm" (click)="again(a)">{{ t('found.asleep', 'Look in {name} too', { name: a.name }) }}</button>}
          @if (a.failed) {<button type="button" class="btn quiet sm" (click)="again(a)">{{ t('found.failed', '{name} didn’t answer. Try again', { name: a.name }) }}</button>}
        </section>
      }
    }`,
})
export class ResultsThere {
  readonly q = input.required<string>();
  private readonly linked = inject(LinkedApi);
  protected readonly t = t;
  private readonly found = resource({
    params: () => (this.linked.places().length && this.q().trim().length > 1 ? this.q().trim() : undefined),
    loader: ({ params }) => this.linked.find(params, '', 20).catch(() => [] as Found[]),
  });
  readonly all = computed(() => this.found.value() ?? []);
  /** How many there are, and whether that is known yet. */
  readonly count = computed(() => this.all().reduce((n, a) => n + a.results.length, 0));
  readonly looking = computed(() => this.found.isLoading());

  constructor() { this.linked.ask(); }

  /** Brings an app's answers into view: they stand after this app's own. */
  show(a: Found) { document.getElementById('rth-' + a.slug)?.scrollIntoView({ behavior: 'smooth', block: 'center' }); }

  protected async again(a: Found) {
    const [now] = await this.linked.find(this.q().trim(), a.name, 20);
    if (now) this.found.update(all => all?.map(x => (x.address === a.address ? now : x)));
  }
}
