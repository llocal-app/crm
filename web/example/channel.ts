import { Component, DestroyRef, computed, effect, inject, input, untracked } from '@angular/core';
import { RouterLink } from '@angular/router';
import { Api } from '../src/app/base/api';
import { Glyph } from '../src/app/base/marks/marks-shell';
import { InstalledSettings } from '../src/app/base/installed/mine';
import { Unsent } from '../src/app/base/installed/unsent';
import { Places } from '../src/app/base/shell/places';
import { Radio, channels } from './radio';

const head = `.head{display:flex;align-items:center;gap:8px;flex:none;min-height:56px;padding:0 20px;border-bottom:1px solid var(--rule)}.head h1,.head h2{flex:1;font-size:var(--b);font-weight:var(--weight-heavy)}`;

@Component({ template: `<p class="none">Pick a channel</p>`, styles: `.none{margin:auto;color:var(--ink-mute)}` })
export class Nobody {}

@Component({
  imports: [Glyph, RouterLink],
  template: `
    <header class="head">
      <button type="button" class="tool only-phone" aria-label="Back" (click)="places.back()"><app-i m="back" [s]="24" /></button>
      <h1>{{ name() }}</h1>
    </header>
    <ul class="scrolls lines" aria-label="Said">
      @for (l of lines(); track l.n) {<li><a routerLink="." [queryParams]="{ who: l.by }"><b>{{ l.by }}</b></a><span>{{ l.body }}</span></li>}
      @for (w of going(); track w.client) {
        <li class="going"><b>{{ api.me()?.name }}</b><span>{{ w.body['body'] }}</span>
          @if (w.why) {<span class="meta" role="alert">{{ w.why }}</span><button type="button" class="btn sm quiet" (click)="unsent.again(w.client)">Try again</button><button type="button" class="btn sm quiet" (click)="unsent.drop(w.client)">Delete</button>}
          @else if (api.offline()) {<span class="meta">Waits for a connection</span>}</li>
      }
    </ul>
    <form class="foot" (submit)="send($event, box)"><input #box class="in" [attr.aria-label]="'Say on ' + name()" [placeholder]="'Say on ' + name()" autocomplete="off" /></form>
  `,
  styles: [head, `.lines{padding:12px 20px}li{display:flex;align-items:baseline;gap:10px;padding:4px 0}.going>span{color:var(--ink-mute)}b{font-weight:var(--weight-strong)}.foot{flex:none;padding:8px 20px 16px}.head .tool{margin-inline-start:-12px}`],
})
export class Channel {
  readonly id = input.required<string>();
  protected readonly places = inject(Places);
  protected readonly radio = inject(Radio);
  protected readonly unsent = inject(Unsent);
  protected readonly api = inject(Api);
  protected readonly going = computed(() => this.radio.going().filter(w => w.path.endsWith(`/${this.id()}`)));
  protected readonly name = computed(() => channels.find(c => c.id === +this.id())!.name);
  protected readonly lines = computed(() => this.radio.lines().filter(l => l.channel === +this.id()));

  constructor() {
    effect(() => { this.radio.open.set(+this.id()); untracked(() => this.radio.reads()); });
    inject(DestroyRef).onDestroy(() => this.radio.open.set(0));
  }
  protected send(e: Event, box: HTMLInputElement) { e.preventDefault(); this.radio.say(+this.id(), box.value); box.value = ''; }
}

@Component({ imports: [InstalledSettings], template: `<h1>My settings</h1><app-installed />`, styles: `:host{display:grid;gap:16px;max-width:560px}` })
export class Settings {}

@Component({
  imports: [Glyph],
  template: `
    <header class="head"><h2>{{ of() }}</h2><button type="button" class="tool" aria-label="Close" (click)="places.back()"><app-i m="close" /></button></header>
    <p class="scrolls">Has said {{ count() }}</p>
  `,
  styles: [head, `p{padding:16px 20px}`],
})
export class Who {
  readonly of = input.required<string>();
  protected readonly places = inject(Places);
  private readonly radio = inject(Radio);
  protected readonly count = computed(() => this.radio.lines().filter(l => l.by === this.of()).length);
}
