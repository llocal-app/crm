import { Component, DestroyRef, ViewEncapsulation, computed, effect, inject, signal, untracked } from '@angular/core';
import { ActivatedRoute, Router, RouterLink } from '@angular/router';
import { Api, refusal } from './base/api';
import { again } from './base/again';
import { when } from './base/format';
import { Age, Face, Glyph, Info, Status, Tile } from './base/marks/marks';
import { RunMark } from './base/marks/marks-setup';
import { State } from './base/marks/state';
import { t } from './base/i18n';
import { Prospect, ProspectState, Prospects, ProspectingApi, cues, prospectLine, stateOrder, states } from './prospecting-api';
import { Toasts } from './ui';

/**
 * Prospecting: what the rep's own AI agent is doing with their leads and contacts, as it
 * happens. Each person it works is a row with where they are (researching, a draft waiting for
 * the rep, sent, replied, skipped) on the path's dots, and opens to why now, the email to read,
 * change, Send or Discard, and what the agent found with the pages it read. Ticked drafts go
 * with Send all. Nothing goes until the rep sends it.
 */
@Component({
  selector: 'app-prospecting',
  styleUrl: './prospecting.css',
  encapsulation: ViewEncapsulation.None,
  imports: [Age, Face, Glyph, Info, RouterLink, RunMark, State, Status, Tile],
  template: `
    <header class="pr-head">
      @if (open()) {<button type="button" class="btn quiet sm icon only-phone" [attr.aria-label]="t('prospect.back', 'Back')" (click)="pick(undefined)"><app-i m="back" [s]="18" /></button>}
      <h1>{{ t('prospect.title', 'Prospecting') }}</h1>
      <app-info [text]="t('prospect.info', 'Your own AI agent works your leads and contacts: it picks who is worth writing to now, researches each company from public pages and their role only, and leaves you a short email here. Nothing is sent until you send it.')" />
      <span class="grow"></span>
      @if (whose().length > 1) {
        <select class="pr-whose" [attr.aria-label]="t('prospect.whose', 'Whose')" [value]="owner() ?? ''" (change)="setOwner($any($event.target).value)">
          @for (p of whose(); track p.id) {<option [value]="p.id === me() ? '' : p.id">{{ p.id === me() ? t('prospect.mine', 'Mine') : p.name }}</option>}
        </select>
      }
      @if (mine()) {<button type="button" class="btn" [class.primary]="empty()" [class.hide-phone]="!!open()" (click)="copy()"><app-i m="agent" [s]="18" />{{ t('agent.copy', 'Copy for your agent') }}</button>}
    </header>
    @if (data()?.playbook === false) {
      <p class="pr-book"><app-i m="saved" [s]="18" /><span>{{ t('prospect.page_no_playbook', 'Your agent writes from the company’s playbook, and there is none yet.') }}</span>
        @if (api.admin()) {<a class="btn sm" routerLink="/setup/prospecting">{{ t('prospect.write_playbook', 'Write the playbook') }}</a>} @else {<span class="meta">{{ t('prospect.ask_admin', 'An Admin writes it in Setup.') }}</span>}</p>
    }
    @if (failed(); as said) {
      <div class="card"><app-state m="failed" tone="bad" [line]="said"><button type="button" class="btn" (click)="load()"><app-i m="refresh" [s]="18" />{{ t('common.try_again', 'Try again') }}</button></app-state></div>
    } @else if (!data()) {
      <div class="prs" role="status" [attr.aria-label]="t('common.loading', 'Loading')">
        <div class="card pr-list">@for (r of [0, 1, 2, 3]; track r) {<div class="pr-row bone"><span class="skel circ"></span><span class="pr-t"><span class="skel" [style.width.%]="50 + r * 8"></span><span class="skel" [style.width.%]="30"></span></span></div>}</div>
        <div class="card pr-main hide-phone">@for (w of [40, 70, 90, 60]; track w) {<span class="skel" [style.width.%]="w"></span>}</div>
      </div>
    } @else if (empty() && !mine()) {
      <div class="card"><app-state m="agent" [line]="t('prospect.empty_theirs', 'Nobody’s agent has worked their leads and contacts in the last 30 days.')" /></div>
    } @else if (empty()) {
      <div class="card"><app-state m="agent" [line]="t('prospect.empty', 'Your agent’s drafts wait here for you to send.')">
        <p class="meta pr-how">{{ t('prospect.empty_how', 'Copy the line above into your AI agent. It takes your leads and contacts worth writing to now and leaves a draft for each.') }}</p>
      </app-state></div>
    } @else {
      <div class="pr-chips" role="group" [attr.aria-label]="t('prospect.show', 'Show')">
        @for (s of chips(); track s.key) {
          <button type="button" class="chip" [class.on]="only() === s.key" [attr.aria-pressed]="only() === s.key" (click)="only.set(s.key)">{{ s.word }}<span class="meta">{{ s.n }}</span></button>
        }
      </div>
      <div class="prs" [class.opened]="!!open()">
        <div class="pr-side">
          @if (ticked().length) {
            <div class="pr-bulk" role="region" [attr.aria-label]="t('prospect.ticked_region', 'Ticked drafts')">
              <app-face [name]="api.me()?.name" [yours]="true" size="sm" />
              <span>{{ t('prospect.ticked', '{n, plural, one {# draft ticked} other {# drafts ticked}}', { n: ticked().length }) }}</span>
              <button type="button" class="btn quiet sm" (click)="ticked.set([])">{{ t('prospect.untick', 'Clear') }}</button>
              <span class="grow"></span>
              <button type="button" class="btn primary" [disabled]="busy()" (click)="send(ticked())"><app-i m="send" [s]="18" />{{ t('prospect.send_all', 'Send all') }}</button>
            </div>
          }
          <ul class="card pr-list" [attr.aria-label]="t('prospect.people', 'People')">
            @for (p of shown(); track p.id) {
              <li [class.on]="p.id === open()?.id" [class.fresh]="fresh().includes(p.id)">
                @if (p.state === 'waiting' && mine()) {
                  <label class="pr-tick"><input type="checkbox" [checked]="ticked().includes(p.id)" (change)="tick(p.id)" [attr.aria-label]="t('prospect.tick', 'Tick {name}', { name: p.name })" /></label>
                } @else {<span class="pr-tick"></span>}
                <button type="button" class="pr-row" [attr.aria-current]="p.id === open()?.id ? 'true' : null" (click)="pick(p.id)">
                  <app-tile [object]="p.object" size="sm" />
                  <span class="pr-t"><b>{{ p.name }}</b><span class="meta">{{ role(p) }}</span>
                    <span class="pr-st">@if (p.state === 'researching') {<span class="dots" aria-hidden="true"><i></i><i></i><i></i></span>}<app-status [tone]="states[p.state].tone">{{ states[p.state].word() }}</app-status>@if (p.cue; as c) {<span class="meta pr-cue">{{ cues[c].word() }}</span>}</span>
                  </span>
                  <app-run class="hide-phone" [dots]="states[p.state].dots" [label]="states[p.state].word()" />
                </button>
              </li>
            } @empty {
              <li class="pr-none"><app-state m="done" [small]="true" [flat]="true" [line]="t('prospect.none_here', 'Nobody here')" /></li>
            }
          </ul>
        </div>
        <div class="pr-main">
          @if (open(); as p) {
            <section class="card pr-one" [attr.aria-label]="p.name">
              <div class="pr-who">
                <app-tile [object]="p.object" />
                <span class="pr-t"><a class="pr-name" [routerLink]="['/o', p.object, p.person_id]">{{ p.name }}</a><span class="meta">{{ role(p) }}</span></span>
                <span class="pr-where"><app-run [dots]="states[p.state].dots" [label]="states[p.state].word()" /><app-status [tone]="states[p.state].tone">{{ states[p.state].word() }}</app-status></span>
              </div>
              @if (p.cue || p.state !== 'skipped') {<p class="pr-why">
                @if (p.cue; as c) {<span class="pr-cuechip">@if (cues[c].m; as m) {<app-i [m]="m" [s]="14" />} @else {<app-age [stale]="true"></app-age>}{{ cues[c].word() }}</span>}
                @if (p.why && p.state !== 'skipped') {<span>{{ p.why }}</span>}
              </p>}
              @if (p.stopped) {<p class="pr-warn"><app-i m="blocks" [s]="16" />{{ t('prospect.page_stopped', 'Its sequence stopped for them since this was drafted ({why}). Discard it.', { why: p.stopped }) }}</p>}
              @if (p.state === 'skipped') {
                <p class="pr-skip"><app-i m="apart" [s]="16" />{{ t('prospect.skipped_because', 'Skipped: {why}', { why: p.why }) }}</p>
              } @else if (p.subject) {
                <div class="pr-mail">
                  <p class="pr-to"><span class="meta">{{ t('prospect.to', 'To') }}</span><span>{{ p.to ?? p.name }}</span>
                    @if (p.sequence) {<span class="pr-seq"><app-i m="sequence" [s]="14" />{{ p.state === 'waiting' ? t('prospect.held_in', 'First step of {sequence}, held until you send', { sequence: p.sequence }) : p.sequence }}</span>}
                    @if (p.reply_to) {<span class="pr-seq"><app-i m="reply" [s]="14" />{{ t('prospect.in_thread', 'In their thread') }}</span>}</p>
                  @if (p.state === 'waiting' && mine()) {
                    <label class="sr-only" for="pr-s">{{ t('prospect.subject_label', 'Subject') }}</label>
                    <input id="pr-s" class="pr-subject" [value]="subject()" (input)="subject.set($any($event.target).value)" maxlength="255" />
                    <label class="sr-only" for="pr-b">{{ t('prospect.words', 'Words') }}</label>
                    <textarea id="pr-b" class="pr-body" rows="9" [value]="body()" (input)="body.set($any($event.target).value)"></textarea>
                    @if (wrong()) {<p class="form-error" role="alert"><app-i m="late" [s]="16" />{{ wrong() }}</p>}
                    <div class="pr-acts">
                      <button type="button" class="btn" [disabled]="busy()" (click)="discard(p)"><app-i m="delete" [s]="18" />{{ t('prospect.discard', 'Discard') }}</button>
                      <span class="grow"></span>
                      @if (changed()) {<button type="button" class="btn" [disabled]="busy()" (click)="save(p)">{{ t('common.save', 'Save') }}</button>}
                      <button type="button" class="btn" [class.primary]="!ticked().length" [disabled]="busy()" (click)="send([p.id])"><app-i m="send" [s]="18" />{{ t('prospect.send', 'Send') }}</button>
                    </div>
                  } @else {
                    <p class="pr-subject read">{{ p.subject }}</p>
                    <p class="pr-body read">{{ p.body }}</p>
                    @if (p.decided_at) {<p class="meta">{{ (p.state === 'discarded' ? t('prospect.discarded_on', 'Discarded {when}', { when: when(p.decided_at) }) : t('prospect.sent_on', 'Sent {when}', { when: when(p.decided_at) })) }}</p>}
                  }
                </div>
              } @else if (p.state === 'researching') {
                <p class="pr-busy"><span class="dots" aria-hidden="true"><i></i><i></i><i></i></span>{{ t('prospect.researching', 'Your agent is reading about {company} now.', { company: p.company ?? p.name }) }}</p>
              }
              @if (p.found || p.sources.length) {
                <div class="pr-found">
                  <h2><app-i m="agent" [s]="16" />{{ t('prospect.found_title', 'What your agent found') }}</h2>
                  @if (p.found) {<p>{{ p.found }}</p>}
                  @if (p.sources.length) {
                    <ul class="pr-pages" [attr.aria-label]="t('prospect.pages', 'Pages read')">@for (s of p.sources; track s) {<li><a [href]="s" target="_blank" rel="noopener noreferrer"><app-i m="out" [s]="14" />{{ host(s) }}</a></li>}</ul>
                  }
                  <a class="meta pr-note" [routerLink]="['/o', p.object, p.person_id]">{{ t('prospect.note_on', 'Kept as a note on {name}', { name: p.name }) }}<app-i m="go" [s]="12" [b]="true" /></a>
                </div>
              }
            </section>
          } @else {
            <div class="card pr-pick hide-phone"><app-state m="mail" [flat]="true" [line]="t('prospect.pick', 'Pick someone to read what your agent wrote')" /></div>
          }
        </div>
      </div>
    }
  `,
})
export class Prospecting {
  protected readonly api = inject(Api);
  private readonly calls = inject(ProspectingApi);
  private readonly toasts = inject(Toasts);
  private readonly router = inject(Router);
  private readonly route = inject(ActivatedRoute);
  protected readonly t = t;
  protected readonly when = when;
  protected readonly states = states;
  protected readonly cues = cues;

  protected readonly data = signal<Prospects | undefined>(undefined);
  protected readonly failed = signal('');
  protected readonly owner = signal<number | undefined>(undefined);
  protected readonly at = signal<number | undefined>(undefined);
  protected readonly only = signal<ProspectState | 'all'>('all');
  protected readonly ticked = signal<number[]>([]);
  protected readonly subject = signal('');
  protected readonly body = signal('');
  protected readonly busy = signal(false);
  protected readonly wrong = signal('');
  /** People who arrived or moved since the page was read: their row is tinted a moment. */
  protected readonly fresh = signal<number[]>([]);

  protected readonly me = computed(() => this.api.me()?.id);
  protected readonly mine = computed(() => !this.owner() || this.owner() === this.me());
  protected readonly empty = computed(() => !!this.data() && !this.data()!.people.length);
  protected readonly shown = computed(() => (this.data()?.people ?? []).filter(p => this.only() === 'all' || p.state === this.only()));
  protected readonly open = computed(() => (this.data()?.people ?? []).find(p => p.id === this.at()));
  protected readonly changed = computed(() => { const p = this.open(); return !!p && (this.subject() !== p.subject || this.body() !== p.body); });
  protected readonly chips = computed(() => {
    const d = this.data();
    return [...stateOrder.filter(s => d?.counts[s]).map(s => ({ key: s, word: states[s].word(), n: d!.counts[s]! })), { key: 'all' as const, word: t('prospect.all', 'Everyone'), n: d?.people.length ?? 0 }];
  });
  /** Whose pages the person may open: their own, and for an Admin or a Manager, their colleagues'. */
  protected readonly whose = computed(() => {
    const me = this.api.me();
    if (!me || this.api.cat()?.alone || !(me.is_admin || me.roles.includes('manager'))) return [];
    return [{ id: me.id, name: me.name }, ...[...this.api.people()].filter(([id]) => id !== me.id).map(([id, name]) => ({ id, name }))];
  });

  constructor() {
    if (!this.api.browser) return;
    const q = this.route.snapshot.queryParamMap;
    this.owner.set(Number(q.get('owner')) || undefined);
    this.at.set(Number(q.get('id')) || undefined);
    this.load(true);
    const live = again(() => this.load());
    const stop = this.api.onChange(object => (object === 'prospect' || object === 'playbook' || object === '*') && live());
    inject(DestroyRef).onDestroy(stop);
    // The draft opened is the one written in its boxes; another arriving live leaves what is typed alone.
    effect(() => {
      const p = this.open();
      untracked(() => { this.subject.set(p?.subject ?? ''); this.body.set(p?.body ?? ''); this.wrong.set(''); });
    });
  }

  protected async load(first = false) {
    try {
      const was = new Map((this.data()?.people ?? []).map(p => [p.id, p.state]));
      const d = await this.calls.page(this.owner());
      this.data.set(d);
      this.failed.set('');
      if (first) {
        if (d.counts.waiting && !this.at()) this.only.set('waiting');
        if (!this.at() && matchMedia('(min-width: 640px)').matches) this.at.set(this.shown()[0]?.id);
      } else {
        const moved = d.people.filter(p => was.get(p.id) !== p.state).map(p => p.id);
        if (moved.length) {
          this.fresh.set(moved);
          setTimeout(() => this.fresh.set([]), 1200);
        }
      }
      this.ticked.update(ids => ids.filter(id => d.people.some(p => p.id === id && p.state === 'waiting')));
    } catch (e) {
      this.failed.set(refusal(e).lines[0].text);
    }
  }

  protected pick(id: number | undefined) {
    this.at.set(id);
    this.router.navigate([], { queryParams: { id: id ?? null }, queryParamsHandling: 'merge', replaceUrl: true });
  }

  protected setOwner(value: string) {
    this.owner.set(Number(value) || undefined);
    this.ticked.set([]);
    this.at.set(undefined);
    this.data.set(undefined);
    this.router.navigate([], { queryParams: { owner: this.owner() ?? null, id: null }, replaceUrl: true });
    this.load(true);
  }

  protected tick(id: number) { this.ticked.update(ids => (ids.includes(id) ? ids.filter(x => x !== id) : [...ids, id])); }

  /** Who they are at work: their title and company, as a list view's quiet line says them. */
  protected role(p: Prospect) { return [p.title, p.company].filter(Boolean).join(' · '); }

  /** A page read, as its host and path. */
  protected host(page: string) {
    const u = new URL(page);
    return u.host + (u.pathname === '/' ? '' : u.pathname);
  }

  protected copy() {
    navigator.clipboard.writeText(prospectLine(location.origin)).then(() => this.toasts.show(t('agent.copied', 'Copied. Paste it into your AI agent.')));
  }

  protected async save(p: Prospect) {
    this.busy.set(true);
    this.wrong.set('');
    try {
      await this.calls.change(p.id, this.subject(), this.body());
      await this.load();
      this.toasts.show(t('prospect.saved', 'Saved'));
    } catch (e) {
      this.wrong.set(refusal(e).lines.map(l => l.text).join(' '));
    } finally {
      this.busy.set(false);
    }
  }

  protected async send(ids: number[]) {
    this.busy.set(true);
    this.wrong.set('');
    try {
      const p = this.open();
      if (p && ids.includes(p.id) && this.changed()) await this.calls.change(p.id, this.subject(), this.body());
      const out = await this.calls.send(ids);
      if (out.refused.length) this.wrong.set(out.refused.map(r => r.why).join(' '));
      if (out.sent.length) this.toasts.show(t('prospect.sent_n', '{n, plural, one {Sent} other {# sent}}', { n: out.sent.length }));
      this.ticked.update(ids => ids.filter(id => !out.sent.includes(id)));
      await this.load();
    } catch (e) {
      this.wrong.set(refusal(e).lines.map(l => l.text).join(' '));
    } finally {
      this.busy.set(false);
    }
  }

  protected async discard(p: Prospect) {
    this.busy.set(true);
    try {
      await this.calls.discard(p.id);
      this.toasts.show(t('prospect.discarded', 'Discarded'));
      await this.load();
    } catch (e) {
      this.wrong.set(refusal(e).lines.map(l => l.text).join(' '));
    } finally {
      this.busy.set(false);
    }
  }
}
