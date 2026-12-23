import { Component, DestroyRef, ViewEncapsulation, computed, inject, signal } from '@angular/core';
import { RouterLink } from '@angular/router';
import { Api } from '../api';
import { Agent, AgentLine, line, own, pieces } from './line';
import { dayIn } from '../format';
import { Glyph, Info, Meaning } from '../marks/marks';
import { State } from '../marks/state';
import { t } from '../i18n';
import type { Said } from '../manifest';
import { vendor } from '../import/vendors';
import { AgentSetup, AgentStep } from '../setup/api';
import { llocalPeople } from '../setup/people';
import { Toasts } from '../../ui';

const steps = (): Record<string, { glyph: Meaning; name: Said }> => ({ ...own().steps, team: { glyph: 'people' as Meaning, name: () => t('agent.step.team', 'Invite your team') } });
const doneBy = (by = '') => (by === 'spreadsheet' ? t('move.from.sheet', 'The spreadsheet') : vendor(by)?.name() ?? own().by(by) ?? t('move.from.file', 'The file'));

@Component({
  selector: 'app-setup-agent',
  styleUrls: ['./agent.css'],
  encapsulation: ViewEncapsulation.None,
  imports: [AgentLine, Glyph, Info, RouterLink, State],
  template: `
    <header class="su-head"><h1>{{ t('agent.title', 'Bring your agent') }}</h1><app-info [text]="t('agent.info', 'Your own AI agent sets this app up in your browser, with skills {app} serves at /skills. It does each step that needs no person, and stops for you at sign-ins, codes, consent screens and anything with a price. It never reads a secret: you press Copy there and paste here.')" /></header>
    @if (agent.failed() && !a()) {
      <div class="card"><app-state m="failed" tone="bad" [line]="agent.failed()"><button type="button" class="btn" (click)="agent.load()"><app-i m="refresh" [s]="18" />{{ t('common.try_again', 'Try again') }}</button></app-state></div>
    } @else if (!a()) {
      <div class="card ag-hero" role="status" [attr.aria-label]="t('common.loading', 'Loading')"><span class="skel ag-pic"></span><span class="ag-say"><span class="skel" style="width:40%"></span><span class="skel ag-line" style="height:46px"></span></span></div>
      <div class="card ag-list" aria-hidden="true">@for (b of [0, 1, 2, 3]; track b) {<div class="skel-r"><span class="skel circ22"></span><span class="skel sq24"></span><span class="skel" [style.width.%]="24 + b * 6"></span></div>}</div>
    } @else {
      @let ag = a()!;
      <section class="card ag-hero" [attr.aria-label]="t('agent.paste', 'Paste this into your AI agent')">
        <span class="ag-pic" aria-hidden="true"><app-i m="agent" [s]="24" /></span>
        <div class="ag-say">
          <h2>{{ t('agent.paste', 'Paste this into your AI agent') }}</h2>
          <p class="ag-line">@for (p of pieces(all()); track $index) {{{ p }}<wbr />}</p>
          <p class="meta">{{ t('agent.stops', 'It stops for you at sign-ins, consent screens and prices, and never sees a secret.') }}</p>
        </div>
        <div class="ag-acts">
          <button type="button" class="btn primary" (click)="copy()"><app-i m="copy" [s]="18" />{{ t('agent.copy_line', 'Copy') }}</button>
          <a class="btn quiet" href="/skills" target="_blank" rel="noopener"><app-i m="out" [s]="16" />{{ t('agent.skills', 'The skills') }}</a>
          <a class="btn quiet" [href]="zip(ag)" download><app-i m="export" [s]="16" />{{ t('agent.zip', 'As a zip') }}</a>
        </div>
      </section>
      @if (!ag.sealing) {
        <p class="card ag-warn"><app-i m="internal" [s]="18" /><span>{{ t('agent.no_key', 'Nothing can be connected until this app has its key. A spreadsheet can still come in.') }} {{ t('agent.no_key_how', 'llocal sets {key} when it installs {app}: if it isn’t under Keys on the app’s page there, an owner adds it, a random value of 32 characters or more. Running it yourself, start it with one.', { key: ag.key }) }}</span></p>
      }
      <section class="card ag-list" [attr.aria-label]="t('agent.checklist', 'Checklist')">
        <header class="ag-lh"><h2>{{ t('agent.checklist', 'Checklist') }}</h2>
          <span class="ag-bar" aria-hidden="true">@for (s of ag.steps; track s.key) {<i [class.on]="s.done"></i>}</span>
          <span class="meta">{{ t('agent.progress', '{done} of {n} set up', { done: done(), n: ag.steps.length }) }}</span></header>
        <ol class="ag-steps">
          @for (s of ag.steps; track s.key) {
            <li [class.done]="s.done" [class.just]="just().includes(s.key)">
              <span class="ag-tick" aria-hidden="true">@if (s.done) {<app-i m="done" [s]="14" [b]="true" />}</span>
              <span class="ag-g" aria-hidden="true"><app-i [m]="stepGlyph(s.key)" [s]="20" /></span>
              <span class="ag-t"><b>{{ stepName(s.key) }}<span class="sr-only">, {{ s.done ? t('agent.is_done', 'done') : t('agent.not_yet', 'not yet') }}</span></b>@if (detail(s); as d) {<span class="meta">{{ d }}</span>}</span>
              <span class="ag-do">
                @if (!s.done) {<app-agent-line [for]="s.key" [disabled]="!ag.sealing && s.key !== 'team' && !byHand[s.key].keyless" />}
                @if (s.key === 'team') {
                  <a class="btn quiet sm" [href]="llocalPeople" target="_blank" rel="noopener">@if (!s.done) {<app-i m="by-hand" [s]="16" />{{ t('agent.by_hand', 'Do it yourself') }}} @else {{{ t('agent.open', 'Open') }}}<app-i m="out" [s]="12" [b]="true" /></a>
                } @else {
                  <a class="btn quiet sm" [routerLink]="byHand[s.key].link" [queryParams]="byHand[s.key].query">@if (!s.done) {<app-i m="by-hand" [s]="16" />{{ t('agent.by_hand', 'Do it yourself') }}} @else {{{ t('agent.open', 'Open') }}}</a>
                }
              </span>
            </li>
          }
        </ol>
      </section>
      @for (j of jobs; track j.line) {
        <section class="card ag-more" [attr.aria-label]="j.title()">
          <span class="ag-g" aria-hidden="true"><app-i [m]="j.glyph" [s]="20" /></span>
          <span class="ag-t"><span class="ag-h"><b>{{ j.title() }}</b>@if (j.info; as info) {<app-info [text]="info()" />}</span>
            <span class="meta">{{ j.what() }}</span>@if (j.page && !j.page.glyph) {<a class="meta" [routerLink]="j.page.link">{{ j.page.name() }}</a>}</span>
          <span class="ag-do"><app-agent-line [for]="j.line" />@if (j.page?.glyph; as g) {<a class="btn quiet sm" [routerLink]="j.page!.link"><app-i [m]="g" [s]="16" />{{ j.page!.name() }}</a>}</span>
        </section>
      }
    }
  `,
})
export class SetupAgent {
  protected readonly api = inject(Api);
  protected readonly agent = inject(Agent);
  private readonly toasts = inject(Toasts);
  protected readonly t = t;
  protected readonly byHand = own().steps;
  protected zip(ag: AgentSetup) { return new URL(ag.zip).pathname; }
  protected readonly jobs = own().jobs;
  protected stepGlyph(key: string) { return steps()[key].glyph; }
  protected stepName(key: string) { return steps()[key].name(); }
  protected readonly llocalPeople = llocalPeople;
  protected readonly pieces = pieces;
  protected readonly a = this.agent.got;
  protected readonly all = computed(() => line('all', this.a()!));
  protected readonly done = computed(() => this.a()!.steps.filter(s => s.done).length);
  protected readonly just = signal<string[]>([]);

  constructor() {
    if (!this.api.browser) return;
    let was: string[] | undefined;
    const read = () =>
      this.agent.load().then(() => {
        const now = this.a()?.steps.filter(s => s.done).map(s => s.key) ?? [];
        const ticked = was ? now.filter(k => !was!.includes(k)) : [];
        if (ticked.length) {
          this.just.update(j => [...j, ...ticked]);
          for (const k of ticked) this.toasts.show(t('agent.ticked', '{step} is set up', { step: this.stepName(k) }));
        }
        if (this.a()) was = now;
      });
    read();
    const every = setInterval(() => !document.hidden && read(), 10_000);
    const stop = this.api.onChange(object => (object === 'connection' || object === '*') && read());
    inject(DestroyRef).onDestroy(() => (clearInterval(every), stop()));
  }

  protected detail(s: AgentStep) {
    if (s.key === 'team') return s.done ? t('agent.people', '{n, plural, one {# person} other {# people}}', { n: s.people ?? 0 }) : t('agent.only_you', 'Only you so far');
    if (!s.done) return '';
    return s.at ? t('agent.by_on', '{by} · {day}', { by: doneBy(s.by), day: dayIn(s.at) }) : doneBy(s.by);
  }

  protected copy() {
    navigator.clipboard.writeText(line('all', this.a()!)).then(() => this.toasts.show(t('agent.copied', 'Copied. Paste it into your AI agent.')));
  }
}
