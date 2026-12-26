import { Component, DestroyRef, ElementRef, ViewEncapsulation, computed, effect, inject, input, output, signal, untracked, viewChild } from '@angular/core';
import { again } from '../again';
import { Api, refusal } from '../api';
import { when } from '../format';
import { t } from '../i18n';
import { Face, Glyph } from '../marks/marks';
import { LinkedApi, Place, Talk } from './api';
import { Logo } from './logo';

const facesMost = 4;

/** What one app keeps of what is said about a record: its channel, and the threads about it folded beneath. */
@Component({
  selector: 'app-talk-in',
  imports: [Face, Glyph, Logo],
  host: { class: 'ltk' },
  styleUrl: './linked.css',
  encapsulation: ViewEncapsulation.None,
  template: `
    @if (channel(); as c) {
      <div class="ltk-h">
        <app-logo [of]="of()" /><a [href]="c.address">{{ c.title }}</a>
        @if (c.people.length) {<span class="avs" role="img" [attr.aria-label]="who()" [title]="who()">@for (name of names().slice(0, most); track $index) {<app-face [name]="name" size="sm" />}@if (rest(); as n) {<span class="meta">+{{ n }}</span>}</span>}
      </div>
      @if (c.line) {<p class="ltk-l"><span>{{ c.line }}</span>@if (c.at) {<time class="meta" [attr.datetime]="c.at">{{ when(c.at) }}</time>}</p>}
      <form class="ltk-w" (submit)="$event.preventDefault(); send(c)">
        <textarea #box rows="1" [attr.aria-label]="t('talk.write', 'Message {name}', { name: c.title })" [placeholder]="t('talk.write', 'Message {name}', { name: c.title })" (input)="some.set(!!box.value.trim())" (keydown.enter)="enter($event, c)"></textarea>
        <button type="submit" class="btn icon sm" [class.primary]="some()" [disabled]="!some() || busy()" [attr.aria-label]="t('line.send', 'Send')" [title]="t('line.send', 'Send')"><app-i m="send" [s]="16" /></button>
      </form>
      @if (wrong()) {<p class="ltk-e" role="alert"><app-i m="late" [s]="14" [b]="true" />{{ wrong() }}</p>}
    } @else {
      <a class="btn sm" [href]="begins()" [title]="t('talk.begin_in', 'Talk about this in {name}', { name: of().name })"><app-logo [of]="of()" />{{ t('talk.begin', 'Talk') }}</a>
    }
    @if (threads(); as all) {
      @if (all.length) {
        <button type="button" class="btn quiet sm ltk-m" [attr.aria-expanded]="unfolded()" (click)="unfolded.set(!unfolded())"><app-i [m]="unfolded() ? 'folds' : 'opens'" [s]="14" [b]="true" />{{ t('talk.threads', '{n, plural, one {# thread} other {# threads}}', { n: all.length }) }}</button>
        @if (unfolded()) {
          <ul>@for (x of all; track x.address) {<li><a [href]="x.address"><b>{{ x.title }}</b>@if (x.line) {<span>{{ x.line }}</span>}<span class="meta">@if (x.count) {{{ t('talk.messages', '{n, plural, one {# message} other {# messages}}', { n: x.count }) }}}@if (x.count && x.at) { · }@if (x.at) {{{ when(x.at) }}}</span></a></li>}</ul>
        }
      }
    }
  `,
})
export class TalkIn {
  readonly of = input.required<Place>();
  readonly said = input.required<Talk[]>();
  /** The record's address, as the app knows it. */
  readonly about = input.required<string>();
  readonly wrote = output();
  private readonly linked = inject(LinkedApi);
  private readonly box = viewChild<ElementRef<HTMLTextAreaElement>>('box');
  protected readonly t = t;
  protected readonly when = when;
  protected readonly most = facesMost;
  protected readonly channel = computed(() => this.said().find(x => x.kind === 'channel'));
  protected readonly threads = computed(() => this.said().filter(x => x !== this.channel()));
  protected readonly begins = computed(() => `${this.of().address}/about?${new URLSearchParams({ address: this.about() })}`);
  protected readonly names = signal<string[]>([]);
  protected readonly rest = computed(() => (this.channel()?.people.length ?? 0) - Math.min(this.names().length, facesMost));
  protected readonly who = computed(() => [...this.names(), ...(this.rest() && this.names().length <= facesMost ? [`+${this.rest()}`] : [])].join(', '));
  protected readonly unfolded = signal(false);
  protected readonly some = signal(false);
  protected readonly busy = signal(false);
  protected readonly wrong = signal('');

  constructor() {
    const people = computed(() => this.channel()?.people ?? [], { equal: (a, b) => a.join() === b.join() });
    effect(() => { const ids = people(); if (ids.length) this.linked.called(ids).then(names => this.names.set(names), () => undefined); });
  }

  protected enter(e: Event, to: Talk) {
    if ((e as KeyboardEvent).shiftKey || (e as KeyboardEvent).isComposing) return;
    e.preventDefault();
    this.send(to);
  }
  protected async send(to: Talk) {
    const box = this.box()!.nativeElement, words = box.value.trim();
    if (!words || this.busy()) return;
    this.busy.set(true);
    this.wrong.set('');
    try {
      await this.linked.say(to.address, words);
      box.value = '';
      this.some.set(false);
      this.wrote.emit();
    } catch (e) {
      this.wrong.set(refusal(e).lines.map(l => l.text).join(' '));
    } finally {
      this.busy.set(false);
    }
  }
}

/** What is said about a record in the linked apps that keep conversations. With none, nothing is drawn. */
@Component({
  selector: 'app-talk',
  imports: [TalkIn],
  host: { role: 'region', '[style.display]': 'all().length ? null : "none"', '[class.ltk-none]': '!some()', '[attr.aria-label]': 'title()' },
  template: `@for (a of all(); track a.address) {<app-talk-in [of]="a" [said]="a.said" [about]="about()" (wrote)="look()" />}`,
})
export class RecordTalk {
  readonly object = input.required<string>();
  readonly id = input.required<number>();
  private readonly linked = inject(LinkedApi);
  protected readonly title = () => t('talk.begin', 'Talk');
  protected readonly about = signal('');
  protected readonly all = signal<(Place & { said: Talk[] })[]>([]);
  protected readonly some = computed(() => this.all().some(a => a.said.length));
  protected readonly look = again(() => this.ask());

  constructor() {
    const api = inject(Api);
    effect(() => { this.object(); this.id(); untracked(() => { this.about.set(''); this.all.set([]); this.look(); }); });
    inject(DestroyRef).onDestroy(api.onChange(object => { if (object === 'rang' || object === '*') this.look(); }));
  }

  private async ask() {
    const object = this.object(), id = this.id();
    try {
      const about = this.about() || await this.linked.addressOf(object, id), said = await this.linked.talk(about);
      if (object !== this.object() || id !== this.id()) return;
      this.about.set(about);
      // One that is asleep keeps what it last said here, or the way in alone.
      this.all.set(said.filter(a => a.answer || this.linked.talkers().includes(a.slug))
        .map(a => ({ ...a, said: a.answer?.filter(x => x.kind !== 'direct') ?? this.all().find(w => w.address === a.address)?.said ?? [] })));
    } catch {
      // It was asked in passing: the page is whole without it.
    }
  }
}
