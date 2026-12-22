import { Component, DestroyRef, ViewEncapsulation, computed, effect, inject, input, signal, untracked } from '@angular/core';
import { RouterLink } from '@angular/router';
import { Api, Rec, refusal } from './base/api';
import { Dialog } from './base/form/form';
import { dayIn, dayTime, list } from './base/format';
import { Count, Face, Glyph, Info, Tile } from './base/marks/marks';
import { State } from './base/marks/state';
import { ValueOf } from './base/list/value';
import { CompanyMatch, EnrichApi, LineState, Run, RunLine, pageName } from './enrich-api';
import { t } from './base/i18n';
import { Toasts } from './ui';

/** A value as the page draws it: its field, a record that holds it, and how it stands. */
interface Shown { id?: number; field: string; label: string; rec: Rec; state?: 'in' | 'undone' | 'changed'; replaced?: boolean }

/**
 * Company data: what the person's own AI agent filled in from public pages, run by run, as a
 * vendor's enrichment history shows it. The runs, newest first, each with who asked, through
 * which agent, what for and how far it got; and a run's page, live while the agent works: the
 * companies it was unsure of, waiting for the person to choose, then what it filled, each value
 * with the pages it came from and Undo, then what it skipped and why. Each reader sees only the
 * records they may read.
 */
@Component({
  selector: 'app-company-data',
  styleUrl: './company-data.css',
  encapsulation: ViewEncapsulation.None,
  imports: [Count, Dialog, Face, Glyph, Info, RouterLink, State, Tile, ValueOf],
  template: `
    @if (!id()) {
      <header class="cd-head">
        <h1>{{ t('enrich.page.title', 'Company data') }}</h1>
        <crm-info [text]="t('enrich.page.info', 'Your own AI agent fills in blank company fields of accounts and leads from public pages. Each run is here as it works: what it filled and from which pages, what it skipped and why, and the companies it wasn’t sure of, for you to choose. Undo takes back a value, a record or a whole run.')" />
        <span class="grow"></span>
        <button type="button" class="btn sm" [class.primary]="runs()?.length === 0" (click)="copy()"><crm-i m="agent" [s]="16" />{{ t('agent.copy', 'Copy for your agent') }}</button>
      </header>
      @if (failed()) {
        <crm-state m="failed" tone="bad" [line]="failed()"><button type="button" class="btn" (click)="load()"><crm-i m="refresh" [s]="18" />{{ t('common.try_again', 'Try again') }}</button></crm-state>
      } @else if (!runs()) {
        <div class="sheet cd-runs" role="status" [attr.aria-label]="t('common.loading', 'Loading')">@for (b of [0, 1, 2]; track b) {<div class="cd-run bone"><span class="skel sq"></span><span class="skel" [style.width.%]="30 + b * 8"></span></div>}</div>
      } @else if (!runs()!.length) {
        <crm-state m="company" [line]="t('enrich.none_yet', 'Nothing filled yet. Copy the line for your agent and paste it in: each run shows here as it works.')" />
      } @else {
        <ol class="sheet cd-runs">
          @for (r of runs(); track r.id) {
            <li><a class="cd-run" [routerLink]="['/company-data', r.id]">
              <span class="cd-g" [class.live]="working(r)" aria-hidden="true"><crm-i m="agent" [s]="18" /></span>
              <span class="cd-t"><b dir="auto">{{ titleOf(r) }}</b><span class="meta">{{ byLine(r) }}</span></span>
              <span class="cd-n">
                @if (working(r)) {<span class="cd-live">{{ t('enrich.working', 'Working') }}</span>}
                <span class="cd-bar" aria-hidden="true">@for (s of segments(r); track s.state) {<i [class]="s.state" [style.flex-grow]="s.n"></i>}</span>
                <span class="cd-chips">@for (s of figures(r); track s.state) {<span class="chip" [class]="'chip ' + s.state">{{ s.word }}</span>}</span>
              </span>
              <crm-i m="go" [s]="14" [b]="true" />
            </a></li>
          }
        </ol>
      }
    } @else {
      <a class="cd-back" routerLink="/company-data"><crm-i m="back" [s]="14" [b]="true" />{{ t('enrich.page.title', 'Company data') }}</a>
      @if (gone()) {
        <crm-state m="company" [line]="t('enrich.no_such_run', 'There’s no such run, or none of what it looked at is yours to see.')"><a class="btn" routerLink="/company-data">{{ t('enrich.all_runs', 'Every run') }}</a></crm-state>
      } @else if (failed()) {
        <crm-state m="failed" tone="bad" [line]="failed()"><button type="button" class="btn" (click)="load()"><crm-i m="refresh" [s]="18" />{{ t('common.try_again', 'Try again') }}</button></crm-state>
      } @else if (!run()) {
        <section class="card cd-hero" role="status" [attr.aria-label]="t('common.loading', 'Loading')"><span class="skel cd-pic"></span><span class="cd-say"><span class="skel tall" style="width:50%"></span><span class="skel" style="width:30%"></span></span></section>
      } @else {
        @let r = run()!;
        <section class="card cd-hero" [attr.aria-label]="titleOf(r)">
          <span class="cd-pic" [class.live]="working(r)" aria-hidden="true"><crm-i m="agent" [s]="24" /></span>
          <div class="cd-say">
            <h1 dir="auto">{{ titleOf(r) }}</h1>
            <p class="cd-by">@if (!alone() && r['user_id.name']) {<crm-face [name]="r['user_id.name']" size="sm" />}<span class="meta">{{ byLine(r) }}</span></p>
          </div>
          <div class="cd-now">
            @if (working(r)) {<span class="cd-live" role="status">{{ t('enrich.working', 'Working') }}</span>} @else {<span class="meta">{{ t('enrich.last_worked', 'Last worked {when}', { when: dayTime(r.worked_at) }) }}</span>}
            @if (undoable()) {<button type="button" class="btn quiet sm" (click)="asking.set(true)"><crm-i m="undo" [s]="16" />{{ t('enrich.undo_run', 'Undo the run') }}</button>}
          </div>
          <div class="cd-prog">
            <span class="cd-bar big" aria-hidden="true">@for (s of segments(r); track s.state) {<i [class]="s.state" [style.flex-grow]="s.n"></i>}</span>
            <span class="cd-chips">
              <span class="meta">{{ r.planned ? t('enrich.of_planned', '{n, number} of {of, number} looked at', { n: looked(r), of: r.planned }) : t('enrich.looked', '{n, plural, one {# record looked at} other {# records looked at}}', { n: looked(r) }) }}</span>
              @for (s of figures(r); track s.state) {<span [class]="'chip ' + s.state">{{ s.word }}</span>}
            </span>
          </div>
        </section>

        @if (!lines().length) {
          <crm-state m="agent" [line]="working(r) ? t('enrich.first_coming', 'Your agent is reading its first company. Each record shows here as it’s done.') : t('enrich.nothing_seen', 'Nothing of this run is yours to see.')" />
        }
        @if (waiting().length) {
          <section class="cd-sec" [attr.aria-label]="t('enrich.to_choose', 'To choose')">
            <h2>{{ t('enrich.to_choose', 'To choose') }}<crm-count [n]="waiting().length" tone="soon" /><crm-info [text]="t('enrich.to_choose_info', 'Your agent found more than one company this could be, or wasn’t sure of the one it found. Nothing is filled until you choose; None of these leaves the record as it is.')" /></h2>
            @for (l of waiting(); track l.id) {
              <article class="card cd-line unsure" [class.fresh]="fresh().has(l.id)" [attr.aria-label]="nameOf(l)">
                <header class="cd-lh"><crm-tile [object]="l.object" size="sm" /><a class="cd-name" [routerLink]="['/o', l.object, l.record_id]" dir="auto">{{ nameOf(l) }}</a><time class="meta">{{ dayTime(l.looked_at) }}</time></header>
                @if (l.reason) {<p class="cd-why" dir="auto"><crm-i m="ask" [s]="16" /><span>{{ l.reason }}</span></p>}
                <div class="cd-matches">
                  @for (m of l.matches; track $index; let i = $index) {
                    <div class="cd-match">
                      <b dir="auto">{{ m.name }}</b>
                      <dl class="cd-vals">@for (v of matchValues(l, m); track v.field) {<div><dt>{{ v.label }}</dt><dd><crm-value [object]="l.object" [field]="field(l, v.field)" [rec]="v.rec" [long]="true" /></dd></div>}
                        @if (m.domains?.length) {<div><dt>{{ t('enrich.email_domains', 'Email domains') }}</dt><dd>@for (d of m.domains; track d) {<span class="chip">{{ d }}</span>}</dd></div>}</dl>
                      @if (m.sources?.length) {<p class="cd-src"><span class="meta">{{ t('enrich.from', 'From') }}</span>@for (s of m.sources; track s) {<a class="chip" [href]="s" target="_blank" rel="noopener noreferrer">{{ pageName(s) }}<crm-i m="out" [s]="12" [b]="true" /></a>}</p>}
                      @if (l.may_change) {<button type="button" class="btn sm" [disabled]="busy().has(l.id)" (click)="take(l, i, m)"><crm-i m="done" [s]="16" [b]="true" />{{ t('enrich.this_one', 'This one') }}</button>}
                    </div>
                  }
                </div>
                @if (l.may_change) {<div class="cd-acts"><button type="button" class="btn quiet sm" [disabled]="busy().has(l.id)" (click)="reject(l)"><crm-i m="close" [s]="16" />{{ t('enrich.none_of_these', 'None of these') }}</button></div>}
              </article>
            }
          </section>
        }
        @if (filled().length) {
          <section class="cd-sec" [attr.aria-label]="t('enrich.filled', 'Filled')">
            <h2>{{ t('enrich.filled', 'Filled') }}<crm-count [n]="filled().length" /></h2>
            @for (l of filled(); track l.id) {
              <article class="card cd-line" [class.fresh]="fresh().has(l.id)" [attr.aria-label]="nameOf(l)">
                <header class="cd-lh"><crm-tile [object]="l.object" size="sm" /><a class="cd-name" [routerLink]="['/o', l.object, l.record_id]" dir="auto">{{ nameOf(l) }}</a>
                  <time class="meta">{{ dayTime(l.looked_at) }}</time>
                  @if (l.can_undo) {<button type="button" class="btn quiet sm cd-u" [disabled]="busy().has(l.id)" [attr.aria-label]="t('enrich.undo_record', 'Undo all on {name}', { name: nameOf(l) })" (click)="undoLine(l)"><crm-i m="undo" [s]="16" /><span>{{ t('enrich.undo_all', 'Undo all') }}</span></button>}
                </header>
                @if (l['decided_by.name']; as who) {<p class="cd-who meta">{{ alone() ? t('enrich.you_chose', 'You chose this company') : t('enrich.chose', '{name} chose this company', { name: who }) }}</p>}
                <dl class="cd-vals">
                  @for (v of valuesOf(l); track v.field + v.id) {
                    <div [attr.data-state]="v.state">
                      <dt>{{ v.label }}</dt>
                      <dd>
                        <span class="cd-v"><crm-value [object]="l.object" [field]="field(l, v.field)" [rec]="v.rec" [long]="true" /></span>
                        @if (v.state === 'undone') {<span class="meta">{{ t('enrich.undone', 'Undone') }}</span>}
                        @else if (v.state === 'changed') {<span class="meta">{{ t('enrich.changed', 'Changed since') }}</span>}
                        @else if (v.replaced) {<span class="meta">{{ t('enrich.replaced', 'Replaced what was there') }}</span>}
                      </dd>
                      @if (v.state === 'in' && l.may_change && v.id) {<button type="button" class="btn quiet sm cd-u" [disabled]="busy().has(l.id)" [attr.aria-label]="t('enrich.undo_value', 'Undo {field}', { field: v.label })" (click)="undoValue(l, v)"><crm-i m="undo" [s]="16" /><span>{{ t('enrich.undo', 'Undo') }}</span></button>}
                    </div>
                  }
                  @if (l.domains.length) {
                    <div><dt>{{ t('enrich.email_domains', 'Email domains') }}</dt><dd>@for (d of l.domains; track d.domain) {<span class="chip" [class.gone]="!d.is_there">{{ d.domain }}</span>}</dd></div>
                  }
                </dl>
                @if (l.sources.length) {<p class="cd-src"><span class="meta">{{ t('enrich.from', 'From') }}</span>@for (s of l.sources; track s) {<a class="chip" [href]="s" target="_blank" rel="noopener noreferrer">{{ pageName(s) }}<crm-i m="out" [s]="12" [b]="true" /></a>}</p>}
                @if (kept(l); as k) {<p class="cd-kept meta">{{ k }}</p>}
              </article>
            }
          </section>
        }
        @if (skipped().length) {
          <section class="cd-sec" [attr.aria-label]="t('enrich.skipped', 'Skipped')">
            <h2>{{ t('enrich.skipped', 'Skipped') }}<crm-count [n]="skipped().length" /></h2>
            <ul class="card cd-skips">
              @for (l of skipped(); track l.id) {
                <li [class.fresh]="fresh().has(l.id)">
                  <crm-tile [object]="l.object" size="sm" />
                  <span class="cd-t"><a class="cd-name" [routerLink]="['/o', l.object, l.record_id]" dir="auto">{{ nameOf(l) }}</a><span class="meta" dir="auto">{{ whySkipped(l) }}</span></span>
                  <time class="meta">{{ dayTime(l.looked_at) }}</time>
                </li>
              }
            </ul>
          </section>
        }
        <crm-dialog [open]="asking()" (closed)="asking.set(false)">
          <h2 head>{{ t('enrich.undo_run_q', 'Undo this run?') }}</h2>
          <div class="dialog-body"><p>{{ t('enrich.undo_run_said', 'Each value it filled that is still as it left it goes back to what was there before, and the email domains it added come off. What someone changed since stays.') }}</p></div>
          <footer class="dialog-foot"><button type="button" class="btn quiet" (click)="asking.set(false)">{{ t('common.cancel', 'Cancel') }}</button><button type="button" class="btn primary" (click)="undoRun()">{{ t('enrich.undo_run', 'Undo the run') }}</button></footer>
        </crm-dialog>
      }
    }
  `,
})
export class CompanyData {
  readonly id = input<string>();
  protected readonly api = inject(Api);
  private readonly enrich = inject(EnrichApi);
  private readonly toasts = inject(Toasts);
  protected readonly t = t;
  protected readonly dayTime = dayTime;
  protected readonly pageName = pageName;
  protected readonly runs = signal<Run[] | undefined>(undefined);
  protected readonly run = signal<Run | undefined>(undefined);
  protected readonly failed = signal('');
  protected readonly gone = signal(false);
  protected readonly asking = signal(false);
  /** The lines being acted on: their buttons rest until the server answers. */
  protected readonly busy = signal(new Set<number>());
  /** The lines that arrived since the page opened: each comes in lit, as a timeline's new line does. */
  protected readonly fresh = signal(new Set<number>());
  private known?: Set<number>;
  protected readonly alone = computed(() => !!this.api.cat()?.alone);
  protected readonly lines = computed(() => this.run()?.lines ?? []);
  protected readonly waiting = computed(() => this.lines().filter(l => l.state === 'unsure'));
  protected readonly filled = computed(() => this.lines().filter(l => l.state === 'filled'));
  protected readonly skipped = computed(() => this.lines().filter(l => l.state === 'skipped'));
  protected readonly undoable = computed(() => this.lines().some(l => l.can_undo));

  constructor() {
    if (!this.api.browser) return;
    effect(() => {
      this.id();
      untracked(() => {
        this.run.set(undefined);
        this.known = undefined;
        this.fresh.set(new Set());
        this.load();
      });
    });
    // Live while the agent works: what changed is read again a moment later, and a run said to be
    // working is looked at again each half minute, so it stops saying so when the agent stops.
    let soon: ReturnType<typeof setTimeout> | undefined;
    const again = () => {
      clearTimeout(soon);
      soon = setTimeout(() => this.load(), 250);
    };
    const stop = this.api.onChange((object, id) => {
      if (object === '*' || object === 'enrichment' && (!this.id() || !id || String(id) === this.id())) again();
    });
    const every = setInterval(() => !document.hidden && (this.run()?.is_working || this.runs()?.some(r => r.is_working)) && this.load(), 30_000);
    inject(DestroyRef).onDestroy(() => (stop(), clearInterval(every), clearTimeout(soon)));
  }

  protected async load() {
    try {
      if (!this.id()) {
        this.runs.set(await this.enrich.runs());
      } else {
        const got = await this.enrich.run(Number(this.id()));
        const ids = (got.lines ?? []).map(l => l.id);
        if (this.known) this.fresh.update(f => new Set([...f, ...ids.filter(id => !this.known!.has(id))]));
        this.known = new Set(ids);
        this.run.set(got);
      }
      this.failed.set('');
      this.gone.set(false);
    } catch (e) {
      const r = refusal(e);
      if (r.status === 404) this.gone.set(true);
      else this.failed.set(r.lines[0].text);
    }
  }

  /** A run is called by what the person asked for; one asked without words, by when it began. */
  protected titleOf(r: Run) { return r.asked || t('enrich.run_on', 'Company data, {day}', { day: dayIn(r.started_at) }); }
  /** Who asked, through which agent, and when it began: who only where there is anyone else. */
  protected byLine(r: Run) {
    const when = dayTime(r.started_at), agent = r.through ?? '';
    if (this.alone() || !r['user_id.name']) return agent ? t('enrich.through_when', 'Through {agent} · {when}', { agent, when }) : when;
    return agent ? t('enrich.who_through_when', '{who}, through {agent} · {when}', { who: r['user_id.name'], agent, when }) : t('enrich.who_when', '{who} · {when}', { who: r['user_id.name'], when });
  }
  protected looked(r: Run) { return r.counts.filled + r.counts.unsure + r.counts.skipped; }
  /** Working: the agent filled lately, and has not yet looked at all it was asked to. */
  protected working(r: Run) { return r.is_working && !(r.planned && this.looked(r) >= r.planned); }
  /** The run drawn as one bar: filled green, waiting amber, skipped grey, and what is still to look at empty. */
  protected segments(r: Run) {
    const rest = Math.max(0, (r.planned ?? 0) - this.looked(r));
    return [{ state: 'filled', n: r.counts.filled }, { state: 'unsure', n: r.counts.unsure }, { state: 'skipped', n: r.counts.skipped }, { state: 'rest', n: rest }].filter(s => s.n);
  }
  protected figures(r: Run): { state: LineState; word: string }[] {
    const words: Record<LineState, (n: number) => string> = {
      filled: n => t('enrich.n_filled', '{n, number} filled', { n }), unsure: n => t('enrich.n_unsure', '{n, number} to choose', { n }), skipped: n => t('enrich.n_skipped', '{n, number} skipped', { n }),
    };
    return (['filled', 'unsure', 'skipped'] as LineState[]).filter(s => r.counts[s]).map(state => ({ state, word: words[state](r.counts[state]) }));
  }

  /** A lead is known by its company here, as the agent found it: its name follows. */
  protected nameOf(l: RunLine) { return l.object === 'lead' && l.company ? t('enrich.lead_at', '{company} · {name}', { company: l.company, name: l.name }) : l.name; }
  protected field(l: RunLine, name: string) { return this.api.field(l.object, name)!; }
  protected valuesOf(l: RunLine): Shown[] {
    return l.values.filter(v => this.api.field(l.object, v.field)).map(v => ({ id: v.id, field: v.field, label: this.field(l, v.field).label, state: v.state, replaced: v.old_value != null,
      rec: { [v.field]: v.value, [v.field + '.name']: v['value.name'] } }));
  }
  protected matchValues(l: RunLine, m: CompanyMatch): Shown[] {
    return Object.entries(m.values).filter(([name]) => this.api.field(l.object, name)).map(([name, value]) => ({ field: name, label: this.field(l, name).label, rec: { [name]: value } }));
  }
  protected kept(l: RunLine) {
    const names = l.kept.map(k => (k === 'domains' ? t('enrich.email_domains', 'Email domains') : this.api.field(l.object, k)?.label)).filter((x): x is string => !!x);
    return names.length ? t('enrich.kept', '{n, plural, one {Left as it was, filled already: {fields}} other {Left as they were, filled already: {fields}}}', { n: names.length, fields: list(names) }) : '';
  }
  protected whySkipped(l: RunLine) {
    if (l.decided_at) return this.alone() ? t('enrich.you_none', 'You said it’s none of those found') : t('enrich.none_said', '{name} said it’s none of those found', { name: l['decided_by.name'] ?? '' });
    return l.reason || this.kept(l) || t('enrich.nothing_found', 'Nothing found');
  }

  private async act(l: RunLine, does: () => Promise<unknown>, said: (got: any) => string) {
    this.busy.update(b => new Set(b).add(l.id));
    try {
      const got = await does();
      this.toasts.show(said(got));
      await this.load();
    } catch (e) {
      this.toasts.show(refusal(e).lines[0].text);
    } finally {
      this.busy.update(b => { const n = new Set(b); n.delete(l.id); return n; });
    }
  }
  protected undoValue(l: RunLine, v: Shown) { return this.act(l, () => this.enrich.undoValue(v.id!), () => t('enrich.value_undone', '{field} taken back', { field: v.label })); }
  protected undoLine(l: RunLine) { return this.act(l, () => this.enrich.undoLine(l.id), u => this.undoneSaid(u)); }
  protected take(l: RunLine, i: number, m: CompanyMatch) { return this.act(l, () => this.enrich.take(l.id, i), () => t('enrich.taken', '{name} filled from {company}', { name: this.nameOf(l), company: m.name })); }
  protected reject(l: RunLine) { return this.act(l, () => this.enrich.reject(l.id), () => t('enrich.rejected', '{name} left as it was', { name: this.nameOf(l) })); }
  protected async undoRun() {
    this.asking.set(false);
    try {
      this.toasts.show(this.undoneSaid(await this.enrich.undoRun(this.run()!.id)));
      await this.load();
    } catch (e) {
      this.toasts.show(refusal(e).lines[0].text);
    }
  }
  private undoneSaid(u: { undone: number; left: number }) {
    return u.left
      ? t('enrich.undone_left', '{n, number} taken back. {left, plural, one {# left: changed since, or not yours to change} other {# left: changed since, or not yours to change}}', { n: u.undone, left: u.left })
      : t('enrich.undone_n', '{n, plural, one {# value taken back} other {# values taken back}}', { n: u.undone });
  }

  /** The line that asks the person's own AI agent to fill the company data of every account and lead. */
  protected copy() {
    const crm = location.origin;
    const line = t('agent.line.enrich', 'Use the skill at {skill} to fill in the empty company fields of our accounts and leads in the CRM at {crm}, from public pages.', { skill: `${crm}/skills/crm-enrich-companies`, crm });
    navigator.clipboard.writeText(line).then(() => this.toasts.show(t('agent.copied', 'Copied. Paste it into your AI agent.')));
  }
}
