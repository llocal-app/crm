import { Component, effect, inject, input, signal, untracked } from '@angular/core';
import { t } from '../i18n';
import { Glyph, Key } from '../marks/marks';
import { Match } from '../marks/match';
import { Launcher } from '../shell/launcher';
import { Found, LinkedApi } from './api';
import { Logo } from './logo';

@Component({
  selector: 'app-found-there',
  imports: [Glyph, Key, Logo, Match],
  host: { style: 'display:contents' },
  template: `
    @for (a of found(); track a.address) {
      @if (a.results.length || a.asleep || a.failed) {<p class="l-h l-app"><app-logo [of]="a" />{{ a.name }}</p>}
      @for (r of a.results; track r.address) {
        @let on = l.rows()[l.at()]?.away === r.address;
        <a class="opt" role="option" [class.on]="on" [attr.aria-selected]="on" [href]="r.address" (pointermove)="point(r.address)">
          <span class="lg"><app-i m="out" /></span>
          <span><span class="t"><app-match [text]="r.title" [q]="q()" /></span><span class="m keep">{{ r.kind }}{{ r.line && ' · ' + r.line }}</span></span>
          @if (on) {<app-key>↵</app-key>}
        </a>
      }
      @if (a.asleep) {<button type="button" class="opt l-ask" (click)="again(a)">{{ t('found.asleep', 'Look in {name} too', { name: a.name }) }}</button>}
      @if (a.failed) {<button type="button" class="opt l-ask" (click)="again(a)">{{ t('found.failed', '{name} didn’t answer. Try again', { name: a.name }) }}</button>}
    }
  `,
})
export class FoundThere {
  readonly q = input.required<string>();
  protected readonly l = inject(Launcher);
  protected readonly t = t;
  private readonly linked = inject(LinkedApi);
  protected readonly found = signal<Found[]>([]);

  constructor() {
    this.linked.ask();
    effect(onCleanup => {
      const q = this.q().trim(), some = this.linked.places().length > 0;
      this.found.set([]);
      this.l.elsewhere.set(undefined);
      if (!this.linked.known()) return;
      if (!some || q.length < 2) return untracked(() => this.show([]));
      let live = true;
      const wait = setTimeout(() => this.linked.find(q).then(all => live && this.show(all), () => live && this.show([])), 500);
      onCleanup(() => { live = false; clearTimeout(wait); });
    });
  }

  private show(all: Found[]) {
    this.found.set(all);
    this.l.elsewhere.set(all.flatMap(a => a.results.map(r => ({ away: r.address }))));
    if (this.l.entered && !this.l.waiting()) this.l.enter(this.l.entered);
  }
  protected point(address: string) { this.l.at.set(this.l.rows().findIndex(r => r.away === address)); }
  protected async again(a: Found) {
    const q = this.q(), [now] = await this.linked.find(q.trim(), a.name);
    if (q === this.q() && now) this.show(this.found().map(x => (x.address === a.address ? now : x)));
  }
}
