import { Component, DestroyRef, ElementRef, Injector, ViewEncapsulation, afterNextRender, computed, effect, inject, input, signal, untracked, viewChild } from '@angular/core';
import { Toasts } from '../../ui/toasts';
import { refusal } from '../api';
import { t } from '../i18n';
import { Face, Glyph, Hidden, Status } from '../marks/marks';
import { Pop } from '../marks/pop';
import { LinkedApi, tones } from './api';
import { Act, Cards } from './cards';
import { Logo } from './logo';

/** What an address shows wherever it is pasted, as whoever looks may see it, and what they may do to it from here. */
@Component({
  selector: 'app-card',
  imports: [Face, Glyph, Hidden, Logo, Pop, Status],
  styleUrl: './linked.css',
  encapsulation: ViewEncapsulation.None,
  host: { class: 'lcd', '[class.small]': 'small()', '[class.plain]': '!card()', '[attr.aria-busy]': 'waits() || null' },
  template: `
    @if (app(); as a) {<app-logo [of]="a" />} @else {<app-i m="link" [s]="16" />}
    @if (card(); as c) {
      @if (c.key || !small()) {<span class="lcd-k">{{ c.key || c.kind }}</span>}
      <a class="lcd-t" [href]="c.address" [attr.aria-label]="[c.kind, c.key, c.title].join(' ').trim()">{{ c.title || c.kind }}</a>
      @if (c.whose && !small()) {<app-face [name]="c.whose.name" size="sm" [title]="c.whose.name" />}
      @if (c.status) {<app-status [tone]="tones[c.tone] ?? ''">{{ c.status }}</app-status>}
      @if (!small()) {
        @if (c.facts.length) {<dl class="lcd-f">@for (f of c.facts; track $index) {<div><dt>{{ f[0] }}</dt><dd>{{ f[1] }}</dd></div>}</dl>}
        @if (acts().length && !filling()) {
          <div class="lcd-a">@for (a of acts(); track $index) {<button type="button" class="btn sm" #b [disabled]="busy()" [attr.aria-haspopup]="chooses(a) ? 'menu' : null" (click)="begin(a, b)">{{ a.title }}@if (chooses(a)) {<app-i m="opens" [s]="12" [b]="true" />}</button>}</div>
        }
        @if (filling(); as a) {
          <form class="lcd-w" (submit)="$event.preventDefault(); send(a)" (keydown.escape)="filling.set(undefined)">
            @for (k of a.asks; track k.name) {
              <label><span>{{ k.title }}</span>
                @switch (k.kind) {
                  @case ('choice') {<select [name]="k.name" #box (change)="given[k.name] = box.value"><option value=""></option>@for (v of k.values; track v) {<option>{{ v }}</option>}</select>}
                  @case ('words') {<textarea [name]="k.name" #box rows="2" (input)="given[k.name] = box.value" (keydown.control.enter)="send(a)" (keydown.meta.enter)="send(a)"></textarea>}
                  @default {<input [name]="k.name" #box (input)="given[k.name] = box.value" />}
                }
              </label>
            }
            <div class="lcd-a"><button type="submit" class="btn sm primary" [disabled]="busy()">{{ a.title }}</button><button type="button" class="btn quiet sm" (click)="filling.set(undefined)">{{ t('common.cancel', 'Cancel') }}</button></div>
          </form>
        }
        @if (wrong()) {<p class="lcd-e" role="alert"><app-i m="late" [s]="14" [b]="true" />{{ wrong() }}</p>}
      }
    } @else if (lost()) {
      <a class="lcd-t" [href]="address()">{{ says() }}</a><span class="lcd-s">{{ t('card.unlinked', 'No longer linked') }}</span>
    } @else {
      @switch (shown().state) {
        @case ('hidden') {<app-hidden>{{ t('bound.hidden', 'Hidden') }}</app-hidden>}
        @case ('silent') {<button type="button" class="btn quiet sm" (click)="cards.again(address())"><app-i m="refresh" [s]="16" />{{ t('found.failed', '{name} didn’t answer. Try again', { name: app()?.name }) }}</button>}
        @default {
          <a class="lcd-t" [href]="address()">{{ says() }}</a>
          @if (shown().state === 'slow' && app()) {<span class="lcd-s">{{ t('card.waking', 'Waking up') }}</span>}
        }
      }
    }
    <app-pop #pop role="menu" [label]="choosing()?.title ?? null">
      @if (choosing(); as a) {@for (v of a.asks[0].values; track v) {<button type="button" role="menuitem" (click)="pop.close(); choose(a, v)">{{ v }}</button>}}
    </app-pop>
  `,
})
export class LinkCard {
  readonly address = input.required<string>();
  /** One line, among words: with no facts and nothing to do. */
  readonly small = input(false);
  protected readonly cards = inject(Cards);
  private readonly linked = inject(LinkedApi);
  private readonly toasts = inject(Toasts);
  private readonly pop = viewChild.required<Pop>('pop');
  protected readonly t = t;
  protected readonly tones = tones;
  protected readonly shown = computed(() => this.cards.of(this.address())());
  protected readonly card = computed(() => this.shown().card);
  protected readonly waits = computed(() => ['asked', 'slow'].includes(this.shown().state));
  protected readonly app = computed(() => this.cards.app(this.address()));
  /** Of an app this person has no more, or never had: a link is still a link. */
  protected readonly lost = computed(() => !this.app() && this.linked.known() && !this.waits());
  /** What its app offers is done over the link to it, so a card of this app's own offers nothing. */
  protected readonly acts = computed(() => (this.cards.isOwn(this.address()) ? [] : this.card()?.acts ?? []));
  protected readonly says = computed(() => {
    const at = URL.parse(this.address(), document.baseURI), last = at?.searchParams.get('issue') ?? at?.pathname.split('/').at(-1) ?? '';
    return /[a-z]/i.test(last) && /\d/.test(last) ? decodeURIComponent(last) : (this.app()?.name ?? at?.host ?? this.address());
  });
  protected readonly choosing = signal<Act | undefined>(undefined);
  protected readonly filling = signal<Act | undefined>(undefined);
  protected readonly busy = signal(false);
  protected readonly wrong = signal('');
  protected given: Record<string, unknown> = {};

  constructor() {
    const host = inject<ElementRef<HTMLElement>>(ElementRef).nativeElement, there = signal(false), injector = inject(Injector);
    afterNextRender(() => {
      const looks = new IntersectionObserver(all => there.set(all.at(-1)!.isIntersecting), { rootMargin: '100px' });
      looks.observe(host);
      gone.onDestroy(() => looks.disconnect());
    });
    const gone = inject(DestroyRef);
    effect(onCleanup => {
      const address = this.address();
      if (!there()) return;
      untracked(() => this.cards.comes(address));
      onCleanup(() => this.cards.goes(address));
    });
    effect(() => { if (this.filling()) afterNextRender(() => host.querySelector<HTMLElement>('.lcd-w [name]')?.focus(), { injector }); });
  }

  protected chooses(a: Act) { return a.asks.length === 1 && a.asks[0].kind === 'choice'; }
  protected begin(a: Act, button: HTMLElement) {
    this.wrong.set('');
    this.given = {};
    if (!a.asks.length) this.press(a, {});
    else if (this.chooses(a)) { this.choosing.set(a); this.pop().toggle(button); }
    else this.filling.set(a);
  }
  protected choose(a: Act, value: string) { this.press(a, { [a.asks[0].name]: value }); }
  protected send(a: Act) { this.press(a, this.given); }
  protected async press(a: Act, given: Record<string, unknown>) {
    if (this.busy()) return;
    this.busy.set(true);
    this.wrong.set('');
    try {
      const { says } = await this.linked.act(this.address(), a, given);
      this.filling.set(undefined);
      if (says) this.toasts.show(says);
      this.cards.again(this.address());
    } catch (e) {
      this.wrong.set(refusal(e).lines.map(l => l.text).join(' '));
    } finally {
      this.busy.set(false);
    }
  }
}
