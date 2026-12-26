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
  host: { class: 'ltk', '[class.ltk-chip]': 'chip()' },
  styleUrl: './linked.css',
  encapsulation: ViewEncapsulation.None,
  template: `
    @let c = channel();
    @if (chip()) {
      <a class="btn quiet sm" [class.ltk-s]="silent()" [href]="c?.address ?? begins()" [title]="silent() ? opens() : c ? c.line : begin()"><app-i m="chat" [s]="16" /><span>{{ silent() ? of().name : c?.title ?? t('talk.begin', 'Talk') }}</span></a>
    } @else if (silent()) {
      <a class="ltk-c ltk-s" [href]="begins()"><app-logo [of]="of()" /><span><b>{{ of().name }}</b> {{ opens() }}</span></a>
    } @else {
    @if (c) {
      <a class="ltk-c" [href]="c.address">
        <app-logo [of]="of()" /><b>{{ c.title }}</b>
        @if (c.people.length) {<span class="avs" role="img" [attr.aria-label]="who()" [title]="who()">@for (name of names().slice(0, most); track $index) {<app-face [name]="name" size="sm" />}@if (rest(); as n) {<span class="meta">+{{ n }}</span>}</span>}
        @if (c.line) {<span class="ltk-l">{{ c.line }}</span>@if (c.at) {<time class="meta" [attr.datetime]="c.at">{{ when(c.at) }}</time>}}
      </a>
      <form class="ltk-w" (submit)="$event.preventDefault(); send(c)">
        <textarea #box rows="1" [attr.aria-label]="t('talk.write', 'Message {name}', { name: c.title })" [placeholder]="t('talk.write', 'Message {name}', { name: c.title })" (input)="some.set(!!box.value.trim())" (keydown.enter)="enter($event, c)"></textarea>
        <button type="submit" class="btn icon sm" [class.primary]="some()" [disabled]="!some() || busy()" [attr.aria-label]="t('line.send', 'Send')" [title]="t('line.send', 'Send')"><app-i m="send" [s]="16" /></button>
      </form>
      @if (wrong()) {<p class="ltk-e" role="alert"><app-i m="late" [s]="14" [b]="true" />{{ wrong() }}</p>}
    } @else {
      <a class="btn sm" [href]="begins()" [title]="begin()"><app-i m="chat" [s]="16" />{{ t('talk.begin', 'Talk') }}</a>
    }
    @if (threads(); as all) {
      @if (all.length) {
        <button type="button" class="btn quiet sm ltk-m" [attr.aria-expanded]="unfolded()" (click)="unfolded.set(!unfolded())"><app-i [m]="unfolded() ? 'folds' : 'opens'" [s]="14" [b]="true" />{{ t('talk.threads', '{also, select, yes {{n, plural, one {Also in {title}} other {Also in # threads}}} other {{n, plural, one {In {title}} other {In # threads}}}}', { also: c ? 'yes' : 'no', n: all.length, title: all[0].title }) }}</button>
        @if (unfolded()) {
          <ul>@for (x of all; track x.address) {<li><a [href]="x.address"><b>{{ x.title }}</b>@if (x.line) {<span>{{ x.line }}</span>}<span class="meta">@if (x.count) {{{ t('talk.messages', '{n, plural, one {# message} other {# messages}}', { n: x.count }) }}}@if (x.count && x.at) { · }@if (x.at) {{{ when(x.at) }}}</span></a></li>}</ul>
        }
      }
    }
    }
  `,
})
export class TalkIn {
  readonly of = input.required<Place>();
  readonly said = input.required<Talk[]>();
  /** Nothing is known of what is said there: the app is asleep, slow or refuses. */
  readonly silent = input(false);
  /** A name to press and nothing more, for a row that has other things to say. */
  readonly chip = input(false);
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
  protected readonly begin = () => t('talk.begin_in', 'Talk about this in {name}', { name: this.of().name });
  protected readonly opens = () => t('talk.silent', 'Open to see what’s said here');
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

/** What is said about a record in the linked apps that keep conversations. With none, nothing is drawn. As `brief` it is the channel and its last words alone. */
@Component({
  selector: 'app-talk',
  imports: [TalkIn],
  host: { '[attr.role]': 'chip() ? null : "region"', '[style.display]': 'all().length ? null : "none"', '[class.ltk-none]': '!some()', '[attr.aria-label]': 'chip() ? null : title()' },
  template: `@for (a of all(); track a.address) {<app-talk-in [of]="a" [said]="a.said" [silent]="a.silent" [chip]="chip()" [about]="about()" (wrote)="look()" />}`,
})
export class RecordTalk {
  readonly object = input.required<string>();
  readonly id = input.required<number>();
  readonly chip = input(false);
  private readonly linked = inject(LinkedApi);
  protected readonly title = () => t('talk.begin', 'Talk');
  protected readonly about = signal('');
  protected readonly all = signal<(Place & { said: Talk[]; silent: boolean })[]>([]);
  protected readonly some = computed(() => this.all().some(a => a.silent || a.said.length));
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
      const was = this.all();
      this.all.set(said.filter(a => a.answer || this.linked.talkers().includes(a.slug))
        .map(a => (a.answer ? { ...a, said: a.answer.filter(x => x.kind !== 'direct'), silent: false } : was.find(w => w.address === a.address) ?? { ...a, said: [], silent: true })));
    } catch {
      // It was asked in passing: the page is whole without it.
    }
  }
}
