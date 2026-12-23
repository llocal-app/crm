import { Component, ViewEncapsulation, computed, effect, inject, input, signal, untracked } from '@angular/core';
import { Router, RouterLink } from '@angular/router';
import { Api, refusal } from '../api';
import { Glyph, Late } from '../marks/marks';
import { slot, t } from '../i18n';
import { Credentials, SetupApi } from '../setup/api';
import { MoveTrack, pullPath, trackOf } from './track';
import { Box, own, vendor } from './vendors';
import { AgentLine } from '../agent/line';
import { SampleNote } from './sample-note';
import { Secret } from '../marks/secret';

@Component({
  selector: 'app-setup-pull',
  styleUrls: ['./import.css', './pull.css'],
  encapsulation: ViewEncapsulation.None,
  imports: [AgentLine, Glyph, Late, MoveTrack, RouterLink, SampleNote, Secret],
  template: `
    @let v = vendor();
    @let w = way();
    <header class="su-head mv-head"><a class="btn quiet icon" routerLink="/setup/import" [attr.aria-label]="t('move.back', 'Back to Import')"><app-i m="back" [s]="18" /></a><h1>{{ v ? t('pull.title', 'From {name}', { name: v.name() }) : t('setup.page.import', 'Import') }}</h1></header>
    <div class="mv">
      @if (api.cat()?.sample) {<app-sample-note />}
      @if (!v || !w) {
        <div class="state" role="alert"><span class="lg"><app-i m="failed" [s]="24" /></span><h2>{{ t('pull.unknown', 'The {app} doesn’t pull from there') }}</h2><a class="btn primary" routerLink="/setup/import">{{ t('move.back', 'Back to Import') }}</a></div>
      } @else if (sealing() === undefined) {
        <div class="card" role="status" [attr.aria-label]="t('common.loading', 'Loading')">@for (b of [0, 1, 2]; track b) {<span class="skel" [style.width.%]="40 + b * 15"></span>}</div>
      } @else if (!sealing()) {
        <app-move-track [steps]="steps()" />
        <div class="card state" role="alert"><app-i m="internal" [s]="24" /><h2>{{ t('pull.no_keys', 'This {app} can’t keep secrets yet') }}</h2>
          <p>{{ t('pull.no_keys.who', 'A key you paste is locked with a secret the {app} is given when it starts, and it has none. On llocal, ask llocal to switch keys on for this {app}; run by itself, whoever starts it sets one. Then come back here.') }}</p>
          <a class="btn primary" routerLink="/setup/import"><app-i m="attach" [s]="18" />{{ t('pull.no_keys.file', 'Move by file instead') }}</a></div>
      } @else {
        <app-move-track [steps]="steps()" />
        <section class="card pl-how" [class.waits]="!!api.cat()?.sample" [attr.inert]="api.cat()?.sample ? '' : null" [attr.aria-label]="w.make()">
          <h2><span class="pl-num">1</span>{{ w.make() }}</h2>
          <ol>@for (s of w.steps(); track s) {<li>{{ s }}</li>}</ol>
          <p class="meta">{{ w.note() }}</p>
          @if (w.opens?.anywhere) {<div class="pl-agent"><a class="btn small" [href]="opens()" target="_blank" rel="noopener">{{ w.opens!.label() }}<app-i m="out" [s]="14" /></a></div>}
          <div class="pl-agent"><app-agent-line [for]="from()" /></div>
        </section>
        <form class="card pl-form" [class.waits]="!!api.cat()?.sample" [attr.inert]="api.cat()?.sample ? '' : null" (submit)="$event.preventDefault(); connect()" autocomplete="off" [attr.aria-label]="paste()">
          <h2><span class="pl-num">2</span>{{ paste() }}</h2>
          @for (b of w.boxes; track b.key) {
            <label>
              <span>{{ b.label() }}</span>@if (b.tip) {<span class="meta pl-tip">{{ b.tip() }}</span>}
              @if (b.secret) {
                <input (appSecret)="type(b.key, $event)" [name]="b.key" [placeholder]="b.hint ?? ''" [class.invalid]="wrong(b.key)" [attr.aria-invalid]="wrong(b.key)" />
              } @else {
                <input type="text" [name]="b.key" [placeholder]="b.hint ?? ''" spellcheck="false" autocapitalize="off" autocomplete="off"
                  [class.invalid]="wrong(b.key)" [attr.aria-invalid]="wrong(b.key)" [value]="typed()[b.key] ?? ''" (input)="type(b.key, $any($event.target).value)" />
              }
              @if (said()?.fields?.[0] === b.key) {<app-late role="alert">{{ said()!.text }}</app-late>}
            </label>
            @if (link(b); as href) {<a class="btn quiet small pl-open" [href]="href" target="_blank" rel="noopener">{{ b.opens!.label() }}<app-i m="out" [s]="14" /></a>}
            @if (b.key === 'address' && !w.opens?.anywhere && opens(); as href) {<a class="btn quiet small pl-open" [href]="href" target="_blank" rel="noopener">{{ w.opens!.label() }}<app-i m="go" [s]="14" /></a>}
          }
          @if (said() && !said()!.fields.length) {<p class="form-error" role="alert">{{ said()!.text }}</p>}
          <div class="mv-act">
            <button type="submit" class="btn" [class.primary]="!api.cat()?.sample" [disabled]="!ready() || busy()"><app-i [m]="busy() ? 'wait' : 'then'" [s]="18" />{{ busy() ? t('pull.checking', 'Checking the key') : t('pull.connect', 'Connect and pull') }}</button>
            @if (w.boxes.length) {<span class="pl-sealed"><app-i m="promise" [s]="16" />{{ t('pull.sealed', 'Sealed, never shown again') }}</span>}
          </div>
          <p class="meta">{{ v.then?.() ?? t('pull.then', 'It pulls a copy, a page at a time within {name}’s limits, and changes nothing there. Nothing moves in until you have looked over the mapping and tried it.', { name: v.name() }) }}</p>
          @if (w.other) {<button type="button" class="btn small pl-switch" (click)="at.set(at() + 1)">{{ w.other() }}</button>}
        </form>
        <section class="card pl-what" aria-labelledby="pl-what">
          <h2 id="pl-what">{{ t('pull.sf.what', 'What comes across') }}</h2>
          <p class="mv-cols" aria-hidden="true"><span>{{ v.name() }}</span><span></span><span>{{ t('move.here', 'Here') }}</span></p>
          <ul>@for (x of v.brings; track $index) {<li><span class="pl-theirs">{{ x[0]() }}</span><app-i m="then" [s]="14" [b]="true" /><span>{{ x[1]() }}</span></li>}</ul>
          <dl class="pl-not">
            <dt>{{ t('pull.rebuild', 'Listed to rebuild here, not moved') }}</dt><dd>{{ v.rebuild() }}</dd>
            <dt>{{ t('pull.stays', 'Stays behind') }}</dt><dd>{{ v.stays() }}</dd>
          </dl>
        </section>
        @if (v.file; as f) {
          <div class="pl-or"><app-i m="doc" [s]="18" /><span>@for (p of f.how(slot('q')); track $index) {@if (p.slot) {<b>{{ f.ask() }}</b>} @else {{{ p.text }}}}</span><a class="btn small" routerLink="/setup/import" fragment="drop">{{ f.go() }}<app-i m="go" [s]="14" /></a></div>
        }
      }
    </div>
  `,
})
export class SetupPull {
  protected readonly t = t;
  protected readonly slot = slot;
  readonly from = input.required<string>();
  protected readonly api = inject(Api);
  private readonly setup = inject(SetupApi);
  private readonly router = inject(Router);
  protected readonly vendor = computed(() => vendor(this.from()));
  protected readonly at = signal(0);
  protected readonly way = computed(() => this.vendor()?.ways[this.at() % this.vendor()!.ways.length]);
  protected readonly steps = computed(() => own().waits ? pullPath() : trackOf(undefined, undefined, undefined, { from: this.vendor() && this.from(), blocked: this.sealing() === false ? t('pull.track.no_keys', 'No key kept yet') : undefined }));
  protected readonly sealing = signal<boolean | undefined>(undefined);
  protected readonly typed = signal<Credentials>({});
  protected readonly said = signal<{ fields: string[]; text: string } | undefined>(undefined);
  protected readonly busy = signal(false);
  protected readonly paste = computed(() => this.way()?.boxes.length ? t('pull.paste', 'Paste it here') : t('pull.begin', 'Then begin'));
  protected readonly ready = computed(() => !!this.way()?.boxes.every(b => (this.typed()[b.key] ?? '').trim()));
  protected readonly opens = computed(() => {
    const a = (this.typed().address ?? '').trim().toLowerCase().replace(/^https?:\/\//, '').split('/')[0];
    return a || this.way()?.opens?.anywhere ? this.way()?.opens?.at(a) : undefined;
  });

  constructor() {
    effect(() => {
      this.from();
      if (this.api.browser) untracked(() => this.setup.canPull().then(r => this.sealing.set(r.can_keep_keys), () => this.sealing.set(false)));
    });
  }
  protected type(key: keyof Credentials, value: string) {
    this.typed.update(v => ({ ...v, [key]: value }));
    if (this.wrong(key)) this.said.set(undefined);
  }
  protected link(b: Box) { return b.opens?.at((this.typed()[b.key] ?? '').trim()); }
  protected wrong(key: string) { return !!this.said()?.fields.includes(key); }
  protected async connect() {
    this.busy.set(true);
    this.said.set(undefined);
    const c: Credentials = {}, boxes = this.way()!.boxes;
    for (const b of boxes) c[b.key] = this.typed()[b.key];
    try {
      const run = await this.setup.startPull(this.from(), c);
      this.typed.set({});
      this.router.navigate(['/setup/import', run.id]);
    } catch (e) {
      const { lines, fields } = refusal(e);
      this.said.set({ fields: (fields ?? lines.map(l => l.field)).filter(f => boxes.some(b => b.key === f)), text: lines[0].text });
    } finally {
      this.busy.set(false);
    }
  }
}
