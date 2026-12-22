import { Component, DestroyRef, ViewEncapsulation, computed, inject, signal } from '@angular/core';
import { RouterLink } from '@angular/router';
import { Api } from './api';
import { Agent, AgentLine, Line, doneBy, line, stepGlyph, stepName } from './agent-line';
import { dayIn } from './crm/format';
import { Glyph, Info } from './crm/marks';
import { State } from './crm/state';
import { t } from './i18n';
import { AgentStep } from './setup-api';
import { llocalPeople } from './setup-people';
import { pieces } from './mail-api';
import { Toasts } from './ui';

/** Where each step is done by hand: a screen of the CRM's, and for the team llocal's People page. */
const byHand: Record<AgentStep['key'], { link: string[]; query?: Record<string, string> }> = {
  data: { link: ['/setup/import'] }, mail: { link: ['/setup/connections'] }, chat: { link: ['/setup/connections'] },
  zoom: { link: ['/setup/connections'], query: { guide: 'zoom' } }, team: { link: [] },
};

/**
 * Bring your agent: the line to paste into any AI agent, which then sets the CRM up in the
 * person's own browser with the skills the CRM serves; and the checklist, which ticks itself
 * from what the CRM knows as the agent works. Each step has its own line, and "Do it yourself",
 * the same steps on the CRM's own screens.
 */
@Component({
  selector: 'app-setup-agent',
  styleUrls: ['./crm/agent.css'],
  encapsulation: ViewEncapsulation.None,
  imports: [AgentLine, Glyph, Info, RouterLink, State],
  template: `
    <header class="su-head"><h1>{{ t('agent.title', 'Bring your agent') }}</h1><crm-info [text]="t('agent.info', 'Your own AI agent sets this CRM up in your browser, with skills the CRM serves at /skills. It does each step that needs no person, and stops for you at sign-ins, codes, consent screens and anything with a price. It never reads a secret: it presses Copy there and pastes here, or asks you to.')" /></header>
    @if (agent.failed() && !a()) {
      <div class="card"><crm-state m="failed" tone="bad" [line]="agent.failed()"><button type="button" class="btn" (click)="agent.load()"><crm-i m="refresh" [s]="18" />{{ t('common.try_again', 'Try again') }}</button></crm-state></div>
    } @else if (!a()) {
      <div class="card ag-hero" role="status" [attr.aria-label]="t('common.loading', 'Loading')"><span class="skel ag-pic"></span><span class="ag-say"><span class="skel" style="width:40%"></span><span class="skel ag-line" style="height:46px"></span></span></div>
      <div class="card ag-list" aria-hidden="true">@for (b of [0, 1, 2, 3]; track b) {<div class="skel-r"><span class="skel circ22"></span><span class="skel sq24"></span><span class="skel" [style.width.%]="24 + b * 6"></span></div>}</div>
    } @else {
      @let ag = a()!;
      <section class="card ag-hero" [attr.aria-label]="t('agent.paste', 'Paste this into your AI agent')">
        <span class="ag-pic" aria-hidden="true"><crm-i m="agent" [s]="24" /></span>
        <div class="ag-say">
          <h2>{{ t('agent.paste', 'Paste this into your AI agent') }}</h2>
          <p class="ag-line">@for (p of pieces(all()); track $index) {{{ p }}<wbr />}</p>
          <p class="meta">{{ t('agent.stops', 'It stops for you at sign-ins, consent screens and prices, and never sees a secret.') }}</p>
        </div>
        <div class="ag-acts">
          <button type="button" class="btn primary" (click)="copy()"><crm-i m="copy" [s]="18" />{{ t('agent.copy_line', 'Copy') }}</button>
          <a class="btn quiet" href="/skills" target="_blank" rel="noopener"><crm-i m="out" [s]="16" />{{ t('agent.skills', 'The skills') }}</a>
          <a class="btn quiet" href="/skills/crm-skills.zip" download><crm-i m="export" [s]="16" />{{ t('agent.zip', 'As a zip') }}</a>
        </div>
      </section>
      @if (!ag.sealing) {
        <p class="card ag-warn"><crm-i m="internal" [s]="18" /><span>{{ t('agent.no_key', 'Nothing can be connected until this CRM has its key. A spreadsheet can still come in.') }}</span><a class="btn sm" routerLink="/setup/connections">{{ t('agent.no_key_how', 'What to do') }}</a></p>
      }
      <section class="card ag-list" [attr.aria-label]="t('agent.checklist', 'Checklist')">
        <header class="ag-lh"><h2>{{ t('agent.checklist', 'Checklist') }}</h2>
          <span class="ag-bar" aria-hidden="true">@for (s of ag.steps; track s.key) {<i [class.on]="s.done"></i>}</span>
          <span class="meta">{{ t('agent.progress', '{done} of {n} set up', { done: done(), n: ag.steps.length }) }}</span></header>
        <ol class="ag-steps">
          @for (s of ag.steps; track s.key) {
            <li [class.done]="s.done" [class.just]="just().includes(s.key)">
              <span class="ag-tick" aria-hidden="true">@if (s.done) {<crm-i m="done" [s]="14" [b]="true" />}</span>
              <span class="ag-g" aria-hidden="true"><crm-i [m]="stepGlyph[s.key]" [s]="20" /></span>
              <span class="ag-t"><b>{{ stepName(s.key) }}<span class="sr-only">, {{ s.done ? t('agent.is_done', 'done') : t('agent.not_yet', 'not yet') }}</span></b>@if (detail(s); as d) {<span class="meta">{{ d }}</span>}</span>
              <span class="ag-do">
                @if (!s.done) {<crm-agent-line [for]="s.key" [disabled]="!ag.sealing && s.key !== 'data' && s.key !== 'team'" />}
                @if (s.key === 'team') {
                  <a class="btn quiet sm" [href]="llocalPeople" target="_blank" rel="noopener">@if (!s.done) {<crm-i m="by-hand" [s]="16" />{{ t('agent.by_hand', 'Do it yourself') }}} @else {{{ t('agent.open', 'Open') }}}<crm-i m="out" [s]="12" [b]="true" /></a>
                } @else {
                  <a class="btn quiet sm" [routerLink]="byHand[s.key].link" [queryParams]="byHand[s.key].query">@if (!s.done) {<crm-i m="by-hand" [s]="16" />{{ t('agent.by_hand', 'Do it yourself') }}} @else {{{ t('agent.open', 'Open') }}}</a>
                }
              </span>
            </li>
          }
        </ol>
      </section>
      <section class="card ag-more" [attr.aria-label]="t('agent.enrich', 'Fill in company data')">
        <span class="ag-g" aria-hidden="true"><crm-i m="company" [s]="20" /></span>
        <span class="ag-t"><span class="ag-h"><b>{{ t('agent.enrich', 'Fill in company data') }}</b><crm-info [text]="t('agent.enrich_info', 'Your agent finds each company on the web by its website or email domain, and fills only blank fields: website, industry, employees, phone, address, a short description. A company it can’t be sure of is skipped, nothing about people is looked up, and each value is noted on the record with its pages and can be undone there. For one record, use its menu.')" /></span>
          <span class="meta">{{ t('agent.enrich_line', 'Blank fields of accounts and leads, from public pages') }}</span></span>
        <span class="ag-do"><crm-agent-line for="enrich" /><a class="btn quiet sm" routerLink="/company-data"><crm-i m="history" [s]="16" />{{ t('agent.enrich_runs', 'What it filled') }}</a></span>
      </section>
      <section class="card ag-more" [attr.aria-label]="t('agent.prospect', 'Prospecting')">
        <span class="ag-g" aria-hidden="true"><crm-i m="send" [s]="20" /></span>
        <span class="ag-t"><span class="ag-h"><b>{{ t('agent.prospect', 'Prospecting') }}</b><crm-info [text]="t('agent.prospect_info', 'Each rep’s agent takes their leads and contacts worth writing to now (a reply waiting, a form, a booking, a quote looked at, a stalled deal), researches each company from public pages and the person only by their role, and leaves a short email in your playbook’s voice on the rep’s Prospecting page. Nothing is sent until the rep sends it.')" /></span>
          <span class="meta">{{ t('agent.prospect_line', 'Your agent researches your leads and drafts emails you send') }}</span>
          <a class="meta" routerLink="/setup/prospecting">{{ t('agent.prospect_playbook', 'The playbook it writes from') }}</a></span>
        <span class="ag-do"><crm-agent-line for="prospect" /></span>
      </section>
      <section class="card ag-more" [attr.aria-label]="t('agent.cases', 'Answering cases')">
        <span class="ag-g" aria-hidden="true"><crm-i m="case" [s]="20" /></span>
        <span class="ag-t"><b>{{ t('agent.cases', 'Answering cases') }}</b>
          <span class="meta">{{ t('agent.cases_line', 'Your agent reads your open cases and drafts replies you approve') }}</span></span>
        <span class="ag-do"><crm-agent-line for="cases" /></span>
      </section>
    }
  `,
})
export class SetupAgent {
  protected readonly api = inject(Api);
  protected readonly agent = inject(Agent);
  private readonly toasts = inject(Toasts);
  protected readonly t = t;
  protected readonly stepGlyph = stepGlyph;
  protected readonly stepName = stepName;
  protected readonly byHand = byHand;
  protected readonly llocalPeople = llocalPeople;
  protected readonly pieces = pieces;
  protected readonly a = this.agent.got;
  protected readonly all = computed(() => line('all', this.a()!));
  protected readonly done = computed(() => this.a()!.steps.filter(s => s.done).length);
  /** The steps that ticked while the page was open: their mark arrives, and the person is told. */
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
          for (const k of ticked) this.toasts.show(t('agent.ticked', '{step} is set up', { step: stepName(k as AgentStep['key']) }));
        }
        if (this.a()) was = now;
      });
    read();
    // It ticks as the agent works: whatever changed, a moment later.
    const every = setInterval(() => !document.hidden && read(), 10_000);
    const stop = this.api.onChange(object => (object === 'connection' || object === '*') && read());
    inject(DestroyRef).onDestroy(() => (clearInterval(every), stop()));
  }

  protected detail(s: AgentStep) {
    if (s.key === 'team') return s.done ? t('agent.people', '{n, plural, one {# person} other {# people}}', { n: s.people ?? 0 }) : t('agent.only_you', 'Only you so far');
    if (!s.done) return '';
    return s.at ? t('agent.by_on', '{by} · {day}', { by: doneBy(s.by), day: dayIn(s.at) }) : doneBy(s.by);
  }

  protected copy(of: Line = 'all') {
    navigator.clipboard.writeText(line(of, this.a()!)).then(() => this.toasts.show(t('agent.copied', 'Copied. Paste it into your AI agent.')));
  }
}
