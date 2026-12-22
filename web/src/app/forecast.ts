import { Component, ViewEncapsulation, computed, effect, inject, input, signal, untracked, viewChild } from '@angular/core';
import { Router, RouterLink } from '@angular/router';
import { Api, Rec, refusal } from './base/api';
import { daysTo, first, isoDay, monthName, pct, when } from './base/format';
import { plural } from './plural';
import { t } from './base/i18n';
import { Delta, Face, Glyph, Hidden, Late, StageMark } from './base/marks/marks';
import { Pop } from './base/marks/pop';
import { Figures, Forecast, SalesApi } from './sales-api';
import { Shell } from './base/shell/shell';
import { Toasts } from './ui';
import { State } from './base/marks/state';

interface Period { key: string; label: string; months: 1 | 3; shift: number }
const periods: Period[] = [
  { key: 'q0', label: 'This quarter', months: 3, shift: 0 },
  { key: 'q1', label: 'Next quarter', months: 3, shift: 3 },
  { key: 'q-1', label: 'Last quarter', months: 3, shift: -3 },
  { key: 'm0', label: 'This month', months: 1, shift: 0 },
  { key: 'm1', label: 'Next month', months: 1, shift: 1 },
];
/** The categories a deal can be put in by hand, in the order the forecast reads them. */
const placed = ['commit', 'best_case', 'pipeline', 'omitted'];

type Load = { state: 'loading' } | { state: 'ready'; value: Forecast } | { state: 'failed'; said: string; status: number };

/**
 * The forecast: one bar of won, commit and best case against the quota, the same four as
 * figures, and what is left to find; the deals behind it, each put in its category where it
 * stands; and for a team, each person's own bar, with the manager's own call over their
 * figure. A period and whose: me, a person, a team. Setting a quota or a call is in place.
 */
@Component({
  selector: 'app-forecast',
  imports: [State, Delta, Face, Glyph, Hidden, Late, Pop, RouterLink, StageMark],
  styleUrl: './forecast.css',
  encapsulation: ViewEncapsulation.None,
  template: `
    <div class="fc-head">
      <h1>Forecast</h1>
      <div class="fc-pick">
        <button type="button" class="btn" #pb aria-haspopup="menu" [attr.aria-label]="'Period: ' + period().label" (click)="pm.toggle(pb)"><app-i m="date" [s]="18" />{{ period().label }}<app-i m="opens" [s]="14" [b]="true" /></button>
        <app-pop #pm role="menu">
          @for (p of periods; track p.key) {<button type="button" role="menuitem" [class.on]="p === period()" (click)="go({ p: p.key })">{{ p.label }}</button>}
        </app-pop>
        @if (!api.cat()?.alone) {
          <button type="button" class="btn" #wb aria-haspopup="menu" [attr.aria-label]="'Whose: ' + whose().name + (refused() ? ', hidden from you' : '')" (click)="wm.toggle(wb)">@if (refused()) {<app-i m="hidden" [s]="18" /><s class="fc-hid">{{ whose().name }}</s>} @else {<app-face [name]="whose().face" size="sm" [team]="!!team()" />{{ whose().name }}}<app-i m="opens" [s]="14" [b]="true" /></button>
          <app-pop #wm role="menu" align="right">
            <button type="button" role="menuitem" [class.on]="!u() && !team()" (click)="go({ u: null, t: null })"><app-face [name]="api.me()?.name" size="sm" />Me</button>
            @if (teams().length) {
              <hr />
              @for (g of teams(); track g['id']) {<button type="button" role="menuitem" [class.on]="+team()! === g['id']" (click)="go({ t: g['id'], u: null })"><app-face [name]="g['name']" size="sm" [team]="true" />{{ g['name'] }}</button>}
            }
            @if (others().length) {
              <hr />
              @for (p of others(); track p.id) {<button type="button" role="menuitem" [class.on]="+u()! === p.id" (click)="go({ u: p.id, t: null })"><app-face [name]="p.name" size="sm" />{{ p.name }}</button>}
            }
            <!-- Who is not here, and why: said where a Manager looks for them. -->
            @if (!api.admin() && manages().length) {<hr /><p class="meta fc-not" role="note">{{ t('forecast.not_listed', 'Only your teams’ people are here. Someone else’s quota is set by an Admin, or they join your team at llocal.') }}</p>}
          </app-pop>
        }
      </div>
    </div>

    @switch (load().state) {
      @case ('loading') {
        <section class="card fc-hero" role="status" aria-label="Loading">
          <span class="fc-bar"><span class="fc-trk bone"></span></span>
          <div class="fc-figs">@for (w of [90, 70, 70, 80, 90]; track $index) {<div><span class="skel" [style.width.px]="48"></span><span class="skel tall" [style.width.%]="w"></span></div>}</div>
        </section>
        <div class="fc-body">
          <section class="card fc-deals" role="status" aria-label="Loading">@for (r of [0, 1, 2, 3]; track r) {<div class="fc-deal"><span class="nm"><span class="skel" [style.width.%]="40 + r * 6"></span><span class="skel" [style.width.%]="28"></span></span><span class="am"></span><span class="s"><span class="skel" [style.width.px]="44"></span></span><span class="d"><span class="skel" [style.width.px]="40"></span></span><span class="a"><span class="skel" [style.width.px]="64"></span></span><span class="skel fc-cat" [style.width.px]="88"></span></div>}</section>
        </div>
      }
      @case ('failed') {
        @if (refused()) {
          <app-state m="hidden" line="That forecast isn’t yours to see." [attr.title]="said()"><button type="button" class="btn primary" (click)="go({ u: null, t: null })">Show mine</button></app-state>
        } @else {
          <app-state m="failed" tone="bad" [line]="said() || 'The forecast didn’t load.'">
            @if (u() || team()) {<button type="button" class="btn" (click)="go({ u: null, t: null })">Show mine</button>} @else {<button type="button" class="btn" (click)="read()"><app-i m="refresh" [s]="18" />Try again</button>}
          </app-state>
        }
      }
      @case ('ready') {
        @let f = value()!;
        @if (f.quota || f.deals.length || f.figures.closed.count || f.figures.pipeline.count) {
        <section class="card fc-hero" aria-label="Against the quota">
          @if (hidden()) {
            <p class="fc-hid"><app-hidden>Amounts are hidden from your role</app-hidden></p>
            <div class="fc-figs">
              <div class="won"><span class="meta">Won</span><b>{{ plural(f.figures.closed.count, 'deal') }}</b></div>
              <div><span class="meta">Commit</span><b>{{ plural(f.figures.commit.count, 'deal') }}</b></div>
              <div><span class="meta">Best case</span><b>{{ plural(f.figures.best_case.count, 'deal') }}</b></div>
            </div>
          } @else {
            @let b = bar(f.figures, f.quota);
            <div class="fc-bar" [class.hide]="!f.quota && !f.figures.closed.count && !f.figures.commit.count && !f.figures.best_case.count" role="img" [attr.aria-label]="barLabel()">
              <span class="fc-trk"><i class="w" [style.width.%]="b.won"></i><i class="c" [style.width.%]="b.commit"></i><i class="b" [style.width.%]="b.best"></i></span>
              @if (f.quota) {<span class="q" [style.left.%]="b.quota"></span>}
            </div>
            <div class="fc-figs">
              <div class="won"><span class="meta"><i class="fc-key w"></i>Won</span><b>{{ api.money(amount(f.figures, 'closed')) }}</b></div>
              <div><span class="meta"><i class="fc-key c"></i>Commit</span><b>{{ api.money(amount(f.figures, 'commit')) }}</b></div>
              <div><span class="meta"><i class="fc-key b"></i>Best case</span><b>{{ api.money(amount(f.figures, 'best_case')) }}</b></div>
              @if (f.quota) {
                <div><span class="meta"><i class="fc-key q"></i>Quota</span>
                  <b class="fc-ed">{{ api.money(f.quota) }}@if (mayQuota()) {<button type="button" class="pen" #hq aria-label="Change the quota" title="Change the quota" (click)="quotaOf(heroWho(), hq)"><app-i m="edit" [s]="14" /></button>}</b>
                </div>
              } @else if (mayQuota()) {
                <div><span class="meta"><i class="fc-key q"></i>Quota</span><button type="button" class="fc-set" #hs (click)="quotaOf(heroWho(), hs)"><app-i m="add" [s]="14" [b]="true" />{{ t('forecast.set_quota', 'Set a quota') }}</button></div>
              }
              @if (f.called) {
                <div><span class="meta"><app-i m="edit" [s]="12" />{{ t('forecast.adjusted', 'Adjusted') }}</span><b [title]="t('forecast.adjusted_why', 'Won and commit, with a manager’s adjustment in place of a person’s own deals')">{{ api.money(f.expected ?? 0) }}</b></div>
              }
              @if (f.quota) {
                @let gap = gapShown();
                <div class="fc-gap"><span class="meta">{{ t('forecast.gap', '{called, select, yes {{over, select, yes {Adjusted covers it} other {Adjusted leaves}}} other {{over, select, yes {Commit covers it} other {Commit leaves}}}}', { called: f.called ? 'yes' : 'no', over: gap > 0 ? 'no' : 'yes' }) }}</span>
                  <b>@if (gap > 0) {<app-delta tone="bad">{{ api.money(gap) }} to find</app-delta>} @else {<app-delta tone="good">+{{ api.money(-gap) }} over</app-delta>}</b>
                </div>
              }
            </div>
          }
        </section>
        }

        @if (crewRows().length) {
          @let sum = crewSum();
          <section class="card fc-team" aria-labelledby="fc-team-h">
            <div class="card-h">
              @if (!team()) {<app-face [name]="crewName()" size="sm" [team]="true" />}
              <h2 id="fc-team-h">{{ crewName() }}</h2>
              @if (!hidden()) {<b class="fc-sum" [attr.title]="sum.called ? t('forecast.team_called', 'Counts your calls. Their own deals: {own}', { own: api.money(sum.own) }) : null">@if (sum.called) {<app-i m="edit" [s]="12" />}{{ api.money(sum.shown) }}</b>}
              <span class="meta">{{ t('forecast.won_commit', 'won and commit') }}</span>
            </div>
            <p class="meta fc-who">{{ team() ? t('forecast.covers_team', 'Everyone in {team}.', { team: whose().name }) : t('forecast.covers_quota', 'The people in {team}, the team you manage. Someone on no team of yours, like a new hire, has their quota set by an Admin, or joins your team at llocal.', { team: crewName() }) }}
              <a [href]="'/_llocal/app?tab=people'" target="_blank">{{ t('forecast.teams_at_llocal', 'Teams at llocal') }}<app-i m="out" [s]="12" [b]="true" /></a></p>
            <ul>
              @for (p of crewRows(); track p.id) {
                @let b = bar(p.figures, p.quota, sum.scale);
                @let mine = amount(p.figures, 'closed') + amount(p.figures, 'commit');
                <li class="fc-p">
                  <app-face [name]="p.name" />
                  <a class="n" [routerLink]="[]" [queryParams]="{ u: p.id, t: null }" queryParamsHandling="merge">{{ p.name }}</a>
                  <span class="fc-bar sm" role="img" [attr.aria-label]="p.name + ': won ' + api.money(amount(p.figures, 'closed')) + ', commit ' + api.money(amount(p.figures, 'commit')) + (p.quota ? ', quota ' + api.money(p.quota) : '')">
                    <span class="fc-trk"><i class="w" [style.width.%]="b.won"></i><i class="c" [style.width.%]="b.commit"></i><i class="b" [style.width.%]="b.best"></i></span>
                    @if (p.quota) {<span class="q" [style.left.%]="b.quota"></span>}
                  </span>
                  @if (!hidden()) {
                    @if (mayQuotaOf(p.id)) {
                      <button type="button" class="fc-quota" #qb [attr.aria-label]="t('forecast.quota_of', 'Quota for {name}', { name: p.name })" (click)="quotaOf(p, qb)">@if (p.quota) {<b>{{ pct(amount(p.figures, 'closed') / p.quota) }}</b><span class="meta">{{ t('forecast.of_quota', 'of {quota}', { quota: api.money(p.quota) }) }}</span>} @else {<span class="meta">{{ t('forecast.no_quota', 'No quota') }}</span>}<app-i m="edit" [s]="12" /></button>
                    } @else {
                      <span class="fc-quota">@if (p.quota) {<b>{{ pct(amount(p.figures, 'closed') / p.quota) }}</b><span class="meta">{{ t('forecast.of_quota', 'of {quota}', { quota: api.money(p.quota) }) }}</span>} @else {<span class="meta">{{ t('forecast.no_quota', 'No quota') }}</span>}</span>
                    }
                  }
                  <span class="fig">
                    @if (editing() === p.id) {
                      <input class="fc-in" type="number" inputmode="numeric" min="0" step="1" autofocus [attr.aria-label]="'Your call for ' + p.name" [value]="p.call ? api.fromMinor(p.call.amount) : api.fromMinor(mine)" (keydown.enter)="saveCall(p.id, ci.value)" (keydown.escape)="editing.set(undefined)" (blur)="saveCall(p.id, ci.value)" #ci />
                    } @else if (hidden()) {
                      <app-hidden />
                    } @else if (p.call) {
                      <span class="meta">{{ t('forecast.adjusted_by', '{whose, select, mine {Adjusted by you} other {Adjusted by {name}}}', { whose: p.call.called_by === api.me()?.id ? 'mine' : 'theirs', name: first(p.call['called_by.name']) }) }}</span>
                      @if (mayCall(p.id)) {
                        <button type="button" class="called" [attr.aria-label]="'Your call for ' + p.name" [title]="t('forecast.own', 'Their own deals: {own}', { own: api.money(mine) })" (click)="editing.set(p.id)"><app-i m="edit" [s]="12" />{{ api.money(p.call.amount) }}</button>
                      } @else {
                        <b class="called" [title]="t('forecast.own', 'Their own deals: {own}', { own: api.money(mine) })"><app-i m="edit" [s]="12" />{{ api.money(p.call.amount) }}</b>
                      }
                    } @else {
                      <b>{{ api.money(mine) }}</b>
                    }
                    @if (mayCall(p.id) && editing() !== p.id && !hidden() && !p.call) {<button type="button" class="pen" [attr.aria-label]="'Your call for ' + p.name" [title]="'Your call for ' + p.name" (click)="editing.set(p.id)"><app-i m="edit" [s]="14" /></button>}
                  </span>
                </li>
              }
            </ul>
          </section>
        }

        <app-pop #qpop look="pop" role="dialog" [label]="t('forecast.quota_of', 'Quota for {name}', { name: quotaFor()?.name ?? '' })" (closed)="quotaFor.set(undefined)">
          @if (quotaFor(); as q) {
            <form class="fc-qf" (submit)="$event.preventDefault(); saveQuotas()">
              <h3>{{ t('forecast.quota_of', 'Quota for {name}', { name: q.name }) }}</h3>
              @for (m of q.months; track m.month) {
                <div class="field"><label [for]="'q' + m.month">{{ monthName(+m.month.slice(5, 7), true) }}</label><input class="in" [id]="'q' + m.month" type="number" inputmode="numeric" min="0" step="1" [value]="m.amount" (input)="m.amount = $any($event.target).value" [placeholder]="t('forecast.no_quota', 'No quota')" /></div>
              }
              <p class="meta">{{ t('forecast.quota_empty', 'Leave a month empty for no quota.') }}</p>
              <div class="pop-f"><span class="grow"></span><button class="btn primary sm">{{ t('forecast.save_quota', 'Save quota') }}</button></div>
            </form>
          }
        </app-pop>

        <div class="fc-body">
          <section class="card fc-deals" aria-label="The deals behind it">
            @if (!f.deals.length && !f.figures.pipeline.count) {
              <app-state m="opp" [line]="'No deals close ' + period().label.toLowerCase() + '.'" [flat]="true">
                @if (period().key !== 'q1') {<button type="button" class="btn sm" (click)="go({ p: 'q1' })">See next quarter</button>} @else if (api.object('opportunity')?.may?.create) {<button type="button" class="btn sm" (click)="shell.new('opportunity')"><app-i m="new" [s]="16" />New opportunity</button>}
              </app-state>
            } @else {
              @for (g of groups(); track g.key) {
                <h2 class="fc-gh"><span>{{ g.label }}</span>@if (!hidden()) {<span class="meta">{{ api.money(amount(f.figures, g.key)) }}</span>}</h2>
                <ul>
                  @for (d of shown(g); track d['id']) {
                    <li class="fc-deal" [class.lit]="d['id'] === moved()">
                      <span class="nm"><a class="n" [routerLink]="['/o', 'opportunity', d['id']]">{{ d['name'] }}</a>@if (d['account_id.name']) {<span class="meta">{{ d['account_id.name'] }}</span>}</span>
                      <span class="am" aria-hidden="true">@if (!hidden()) {<i [class]="g.key" [style.--w]="share(d)"></i>}</span>
                      <span class="s"><app-stage [n]="api.dashes(d['stage_id'])" [label]="d['stage_id.name']" /><span class="meta">{{ d['stage_id.name'] }}</span></span>
                      <span class="d meta">@if (late(d)) {<app-late>{{ when(d['close_date']) }}</app-late>} @else {{{ when(d['close_date']) }}}</span>
                      @if (!hidden()) {<b class="a">{{ api.money(d['amount'] ?? 0) }}</b>}
                      @if (canPlace(d)) {
                        <button type="button" class="btn sm fc-cat" #cb aria-haspopup="menu" [attr.aria-label]="'Category of ' + d['name'] + ': ' + label(d['forecast_category'])" (click)="cm.toggle(cb)">{{ label(d['forecast_category']) }}<app-i m="opens" [s]="14" [b]="true" /></button>
                        <app-pop #cm role="menu" align="right">
                          @for (c of placed; track c) {<button type="button" role="menuitem" [class.on]="c === d['forecast_category']" (click)="place(d, c)">{{ label(c) }}</button>}
                        </app-pop>
                      } @else {
                        <span class="fc-cat meta">{{ label(d['forecast_category']) }}</span>
                      }
                    </li>
                  }
                  @if (g.deals.length > shown(g).length) {<li><button type="button" class="fc-more" (click)="unfold(g.key)">{{ g.deals.length - shown(g).length }} more<app-i m="opens" [s]="14" [b]="true" /></button></li>}
                </ul>
              }
              <a class="fc-pipe" routerLink="/o/opportunity" [queryParams]="pipeLink()">
                <b>Pipeline</b><span class="meta">@if (!hidden()) {{{ api.money(amount(f.figures, 'pipeline')) }} · }{{ plural(f.figures.pipeline.count, 'deal') }}</span>
                <app-i m="go" [s]="18" />
              </a>
            }
          </section>

        </div>
      }
    }
  `,
})
export class ForecastPage {
  protected readonly api = inject(Api);
  private readonly sales = inject(SalesApi);
  protected readonly shell = inject(Shell);
  private readonly router = inject(Router);
  private readonly toasts = inject(Toasts);
  protected readonly periods = periods;
  protected readonly placed = placed;
  protected readonly when = when;
  protected readonly plural = plural;
  protected readonly t = t;
  protected readonly first = first;
  protected readonly pct = pct;
  protected readonly monthName = monthName;
  /** Whose quota is open to be set, month by month in the period, as typed. */
  protected readonly quotaFor = signal<{ id: number; name: string; months: { month: string; amount: string }[] } | undefined>(undefined);
  private readonly qpop = viewChild<Pop>('qpop');

  /** The address says which period and whose: ?p=q0, ?u=<person>, ?t=<team>. */
  readonly p = input<string>();
  readonly u = input<string>();
  readonly team = input<string>(undefined, { alias: 't' });

  protected readonly load = signal<Load>({ state: 'loading' });
  /** A Manager's team beside their own forecast. */
  private readonly crew = signal<Forecast | undefined>(undefined);
  protected readonly teams = signal<Rec[]>([]);
  /** What is being typed in place: the quota, or a person's call by their number. */
  protected readonly editing = signal<number | undefined>(undefined);
  /** The deal just put in another category, lit for a moment. */
  protected readonly moved = signal<number | undefined>(undefined);
  /** The groups opened past their first few. */
  private readonly unfolded = signal<string[]>([]);
  private asked = 0;

  protected readonly period = computed(() => periods.find(p => p.key === this.p()) ?? periods[0]);
  protected readonly value = computed(() => (this.load().state === 'ready' ? (this.load() as { value: Forecast }).value : undefined));
  protected readonly said = computed(() => (this.load().state === 'failed' ? (this.load() as { said: string }).said : ''));
  /** Failed because this person may not see whose forecast was asked: not a failure, a forecast that is not theirs. */
  protected readonly refused = computed(() => this.load().state === 'failed' && (this.load() as { status: number }).status === 403);
  protected readonly hidden = computed(() => !!this.value()?.hidden.includes('amount'));
  protected readonly manages = computed(() => (this.api.me()?.roles.includes('manager') ? (this.api.me()?.teams ?? []) : []));
  protected readonly others = computed(() => {
    const me = this.api.me();
    if (!me) return [];
    const ids = me.is_admin ? [...this.api.people().keys()] : this.refused() ? [] : (this.crew()?.people ?? this.value()?.people ?? []).map(p => p.id);
    return [...new Set(ids)].filter(id => id !== me.id).map(id => ({ id, name: this.api.people().get(id) ?? '' })).filter(p => p.name);
  });
  protected readonly whose = computed(() => {
    if (this.team()) {
      const name = this.teams().find(g => g['id'] === +this.team()!)?.['name'] ?? 'Team';
      return { name, face: name };
    }
    if (this.u() && +this.u()! !== this.api.me()?.id) {
      const name = this.api.people().get(+this.u()!) ?? '';
      return { name: name.split(' ')[0] || 'Them', face: name };
    }
    return { name: 'Me', face: this.api.me()?.name };
  });
  /** Each person as a row: the team chosen, or the team a Manager manages beside their own. */
  protected readonly crewRows = computed(() => (this.team() ? (this.value()?.people ?? []) : (this.crew()?.people ?? [])));
  protected readonly crewName = computed(() => (this.team() ? 'People' : (this.teams().find(g => this.manages().includes(g['id']))?.['name'] ?? 'Team')));
  /**
   * The team's figure is its rows added up, each person's own won and commit or the call set over
   * it: what is shown, their own deals alone, whether a call is in it, and the one scale every
   * row's bar is drawn on, so their lengths compare.
   */
  protected readonly crewSum = computed(() => {
    const rows = this.crewRows().map(p => ({ own: this.amount(p.figures, 'closed') + this.amount(p.figures, 'commit'), call: p.call?.amount, all: this.amount(p.figures, 'closed') + this.amount(p.figures, 'commit') + this.amount(p.figures, 'best_case'), quota: p.quota ?? 0 }));
    return {
      shown: (this.team() ? this.value() : this.crew())?.expected ?? 0, own: rows.reduce((n, r) => n + r.own, 0), called: rows.some(r => r.call != null),
      scale: Math.max(1, ...rows.map(r => Math.max(r.all, r.quota * 1.04))),
    };
  });
  /** Whose quota and calls this person may set: an Admin's anyone's, a Manager's their team's. */
  private readonly mates = computed(() => new Set([...(this.crew()?.people ?? []), ...(this.team() ? (this.value()?.people ?? []) : [])].map(p => p.id)));
  protected readonly mayQuota = computed(() => {
    const me = this.api.me(), who = this.u() ? +this.u()! : me?.id;
    return !this.team() && !!me && (me.is_admin || (who !== me.id && this.mates().has(who!) && this.manages().length > 0));
  });
  protected readonly groups = computed(() => {
    const deals = this.value()?.deals ?? [];
    return [
      { key: 'commit' as const, label: this.label('commit'), deals: deals.filter(d => d['forecast_category'] === 'commit') },
      { key: 'best_case' as const, label: this.label('best_case'), deals: deals.filter(d => d['forecast_category'] === 'best_case') },
    ].filter(g => g.deals.length);
  });
  protected readonly barLabel = computed(() => {
    const f = this.value()!;
    return `Won ${this.api.money(this.amount(f.figures, 'closed'))}, commit ${this.api.money(this.amount(f.figures, 'commit'))}, best case ${this.api.money(this.amount(f.figures, 'best_case'))}` + (f.quota ? `, against a quota of ${this.api.money(f.quota)}` : '');
  });
  protected readonly pipeLink = computed(() => {
    const f = this.value()!, filters: Rec[] = [{ field: 'forecast_category', op: '=', value: 'pipeline' }, { field: 'close_date', op: '>=', value: f.start }, { field: 'close_date', op: '<', value: f.end }];
    if (this.u() || this.team()) filters.push({ field: 'owner_id', op: 'in', value: f.people.map(p => p.id) });
    return { scope: this.u() || this.team() ? 'all' : 'mine', f: JSON.stringify(filters) };
  });

  /** What commit leaves to find, counted to its new figure when a deal changes category, as the bar grows. */
  protected readonly gapShown = signal(0);
  private counting = 0;

  constructor() {
    if (!this.api.browser) return;
    effect(() => {
      const f = this.value();
      if (!f?.quota) return;
      const to = f.quota - (f.expected ?? 0), from = untracked(this.gapShown), start = performance.now();
      cancelAnimationFrame(this.counting);
      if (!from || matchMedia('(prefers-reduced-motion: reduce)').matches) return this.gapShown.set(to);
      const step = (t: number) => {
        const k = Math.min(1, (t - start) / 480), eased = 1 - (1 - k) ** 3;
        this.gapShown.set(Math.round(from + (to - from) * eased));
        if (k < 1) this.counting = requestAnimationFrame(step);
      };
      this.counting = requestAnimationFrame(step);
    });
    effect(() => {
      this.period();
      this.u();
      this.team();
      if (this.api.cat()) untracked(() => this.read());
    });
    effect(() => {
      const me = this.api.me();
      if (!me || this.api.cat()?.alone || (!me.is_admin && !this.manages().length)) return;
      this.api.list('team', { fields: ['name'], limit: 200 }).then(p => this.teams.set(me.is_admin ? p.records : p.records.filter(g => this.manages().includes(g['id']))), () => {});
    });
    const stop = this.api.onChange(object => ['opportunity', '*'].includes(object) && this.read());
    effect(onCleanup => onCleanup(() => stop()));
  }

  protected go(q: Rec) {
    this.editing.set(undefined);
    this.router.navigate([], { queryParams: q, queryParamsHandling: 'merge' });
  }

  protected async read() {
    const mine = ++this.asked, p = this.period(), now = new Date();
    const q: Record<string, string> = { start: isoDay(new Date(now.getFullYear(), now.getMonth() + p.shift, 1)), months: String(p.months) };
    if (this.team()) q['team'] = this.team()!;
    else if (this.u()) q['user'] = this.u()!;
    const team = !this.team() && !this.u() ? this.manages()[0] : undefined;
    try {
      const [f, crew] = await Promise.all([this.sales.forecast(q), team ? this.sales.forecast({ ...q, team: String(team) }) : undefined]);
      if (mine !== this.asked) return;
      this.crew.set(crew);
      this.load.set({ state: 'ready', value: f });
    } catch (e) {
      if (mine === this.asked) this.load.set({ state: 'failed', said: refusal(e).lines.map(l => l.text).join(' '), status: refusal(e).status });
    }
  }

  /** A deal's amount as a length, against the largest behind the bar: the bar's own pieces, a row each. */
  private readonly most = computed(() => Math.max(1, ...this.groups().flatMap(g => g.deals.map(d => +(d['amount'] ?? 0)))));
  protected share(d: Rec) { return (100 * +(d['amount'] ?? 0)) / this.most(); }
  protected shown(g: { key: string; deals: Rec[] }) { return this.unfolded().includes(g.key) || g.deals.length <= 8 ? g.deals : g.deals.slice(0, 6); }
  protected unfold(key: string) { this.unfolded.update(k => [...k, key]); }
  protected late(d: Rec) { return daysTo(d['close_date']) < 0; }

  protected amount(f: Figures, c: keyof Figures) { return f[c].amount ?? 0; }

  /** Each part's share of the track, which is the quota or what is in play, whichever is more. */
  protected bar(f: Figures, quota: number | null, scale = 0) {
    const won = this.amount(f, 'closed'), commit = this.amount(f, 'commit'), best = this.amount(f, 'best_case');
    scale ||= Math.max(1, won + commit + best, (quota ?? 0) * 1.04);
    return { won: (won / scale) * 100, commit: (commit / scale) * 100, best: (best / scale) * 100, quota: ((quota ?? 0) / scale) * 100 };
  }

  protected label(c: string) {
    const v = this.api.field('opportunity', 'forecast_category')?.values?.find(x => x.value === c);
    return v ? v.label.charAt(0) + v.label.slice(1).toLowerCase() : c;
  }

  protected mayQuotaOf(id: number) {
    const me = this.api.me()!;
    return me.is_admin || (id !== me.id && this.manages().length > 0 && this.mates().has(id));
  }

  protected mayCall(id: number) {
    const me = this.api.me()!;
    return id !== me.id && (me.is_admin || (this.manages().length > 0 && this.mates().has(id)));
  }

  protected canPlace(d: Rec) {
    const o = this.api.object('opportunity'), f = this.api.field('opportunity', 'forecast_category');
    return !!o && !!f && this.api.editable(o, f, d);
  }

  /** A deal put in another category: the bar moves at once, and back if the server refuses. */
  protected async place(d: Rec, c: string) {
    const was = d['forecast_category'];
    if (was === c) return;
    const before = this.load(), f = this.value()!, amount = d['amount'] ?? 0;
    const figures = structuredClone(f.figures);
    for (const [k, by] of [[was, -1], [c, 1]] as const) {
      figures[k as keyof Figures] = { count: figures[k as keyof Figures].count + by, ...(this.hidden() ? {} : { amount: this.amount(figures, k as keyof Figures) + by * amount }) };
    }
    const counts = (k: string) => (k === 'closed' || k === 'commit' ? 1 : 0), owner = f.people.find(p => p.id === d['owner_id']);
    const expected = owner?.call || f.expected == null ? f.expected : f.expected + (counts(c) - counts(was)) * amount;
    this.load.set({ state: 'ready', value: { ...f, figures, expected, deals: f.deals.map(x => (x === d ? { ...x, forecast_category: c } : x)) } });
    this.moved.set(d['id']);
    setTimeout(() => this.moved.set(undefined), 1200);
    try {
      await this.api.change('opportunity', d['id'], { forecast_category: c }, { forecast_category: was });
    } catch (e) {
      this.load.set(before);
      this.toasts.show(refusal(e).lines.map(l => l.text).join(' '));
    }
  }

  /** The person the top of the forecast is of. */
  protected heroWho() {
    const id = this.u() ? +this.u()! : this.api.me()!.id;
    return this.value()!.people.find(p => p.id === id) ?? { id, name: this.api.people().get(id) ?? '', quotas: {} as Record<string, number> };
  }

  /** A person's quota opened to be set, a box for each month of the period. */
  protected quotaOf(p: { id: number; name: string; quotas: Record<string, number> }, opener: HTMLElement) {
    const f = this.value()!, [y, m] = f.start.split('-').map(Number);
    const months = Array.from({ length: f.months }, (_, i) => isoDay(new Date(y, m - 1 + i, 1))).map(month => ({ month, amount: p.quotas[month] != null ? String(this.api.fromMinor(p.quotas[month])) : '' }));
    this.quotaFor.set({ id: p.id, name: p.name, months });
    setTimeout(() => this.qpop()?.show(opener));
  }

  protected async saveQuotas() {
    const q = this.quotaFor()!, before: Record<string, number> = (this.team() ? this.value() : this.crew() ?? this.value())!.people.find(p => p.id === q.id)?.quotas ?? this.heroWho().quotas;
    this.qpop()?.close();
    try {
      for (const m of q.months) {
        const amount = m.amount.trim() === '' ? null : this.api.toMinor(Math.max(0, +m.amount));
        if (amount !== (before[m.month] ?? null)) await this.sales.quota(q.id, m.month, amount);
      }
      this.read();
    } catch (e) {
      this.toasts.show(refusal(e).lines.map(l => l.text).join(' '));
    }
  }

  protected async saveCall(id: number, typed: string) {
    if (this.editing() !== id) return;
    this.editing.set(undefined);
    const f = this.team() ? this.value()! : this.crew()!, p = f.people.find(x => x.id === id)!;
    const mine = this.amount(p.figures, 'closed') + this.amount(p.figures, 'commit');
    const amount = typed.trim() === '' ? null : this.api.toMinor(Math.max(0, +typed));
    if (amount === (p.call?.amount ?? mine) || (amount === null && !p.call)) return;
    try {
      await this.sales.call(id, f.start, f.months, amount === mine ? null : amount);
      this.read();
    } catch (e) {
      this.toasts.show(refusal(e).lines.map(l => l.text).join(' '));
    }
  }
}
