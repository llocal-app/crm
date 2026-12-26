import { Component, computed, effect, inject, signal, ViewEncapsulation } from '@angular/core';
import { RouterLink } from '@angular/router';
import { t } from './base/i18n';
import { Api, Group, Rec, refusal } from './base/api';
import { ListApi } from './base/list/api';
import { Approvals } from './base/record/approvals';
import { FirstRun } from './crm/first-run';
import { called, daysTo, first, monthName, pct, quarterStart as fiscalQuarter, quietDays, span, today, wall, when } from './base/format';
import { plural } from './plural';
import { Age, Clock, Delta, Glyph, Hidden, Late, Priority, Share, StageMark, Status, TaskMark, Tile } from './base/marks/marks';
import { counted, promised, ranOut, ringOf, soon } from './crm/support';
import { againstPace } from './base/reports/pace';
import { ReportsApi } from './base/reports/api';
import { Forecast, SalesApi } from './sales-api';
import { again } from './base/again';
import { Shell } from './base/shell/shell';
import { Toasts } from './ui';
import { State } from './base/marks/state';
import { OutsideLink } from './crm/outside-link';

interface Item { kind: 'task' | 'event' | 'case'; rec: Rec; time: string; at: number; title: string; sub: string; done?: boolean; waiting?: boolean }
type Load<T> = { state: 'loading' | 'ready' | 'failed'; value?: T };

/**
 * Home: the one thing to do, then the day, then where the money is. The first thing is the
 * task that is overdue or due next, with the one filled button named for the act. Then Today
 * (tasks, events and cases in one list), my open opportunities a row a stage, and what was
 * won this quarter. With nothing in the CRM at all, it is the first-run picture.
 */
@Component({
  selector: 'app-home',
  styleUrl: './home.css',
  encapsulation: ViewEncapsulation.None,
  styles: `/* A phone has room for a title's second line before it cuts one. */
.h3-ag .nw{white-space:nowrap}
.pl .trk .pl-more{flex:none;margin-inline-start:4px;align-self:center;font-variant-numeric:tabular-nums}
/* Every row keeps the same room at its end for a lump's count, so the lengths still compare. */
.h3-pipe:has(.pl-more) .pl .trk{padding-inline-end:36px}
.h3-add{padding:20px var(--pad,20px)}
@media (max-width:639.98px){.h3-ag .ag b{white-space:normal}}
/* The amber of the blocks is keyed where the eye starts: the stalled count's mark is the block itself, in small. */
.blockkey .age>i{width:14px;height:10px;border-radius:3px}
/* What the blocks leave out: one blue block that says how many, one amber for the stalled. */
.pl .trk i.rest.stale{background:var(--chart-warn);color:var(--on-bright)}
.pl .trk i.rest{display:grid;place-items:center;min-width:34px;overflow:hidden;background:color-mix(in oklch,var(--accent-fill) 20%,var(--surface));color:var(--accent-ink);font-size:var(--m);font-style:normal;font-weight:var(--weight-strong);white-space:nowrap}`,
  imports: [State, Age, Approvals, Clock, Delta, FirstRun, Glyph, Hidden, Late, OutsideLink, Priority, RouterLink, Share, StageMark, Status, TaskMark, Tile],
  template: `
    @if (empty()) {
      @defer (on idle) {<app-outside-link />}
      <app-first-run (lead)="shell.new('lead')" />
    } @else if (api.cat()) {
      <app-approvals (pending)="asked.set($event)" />
      @if (hero(); as h) {
        <section class="h3-hero" aria-labelledby="h-hero">
          <div class="h3-hero-t">
            @if (h.late) {<p><app-late>{{ when(h.task['due_date']) }}</app-late></p>} @else if (h.next) {<p class="meta">Nothing due. Next, {{ when(h.task['due_date']).toLowerCase() }}:</p>}
            <h1 id="h-hero"><a [routerLink]="['/o', 'task', h.task['id']]">{{ h.task['subject'] }}</a></h1>
            @if (h.task['what_id'] != null) {
              <p class="h3-hero-m">
                <a class="rchip" [routerLink]="['/o', h.task['what_id.object'], h.task['what_id']]"><app-tile [object]="h.task['what_id.object']" size="xs" /><span>{{ h.task['what_id.name'] }}</span></a>
                @if (about(); as a) {@if (a.account) {<span class="soft">{{ a.account }}</span>}@if (a.amount != null) {<b>{{ api.money(a.amount) }}</b>}}
              </p>
            }
          </div>
          <div class="h3-hero-a">
            <button type="button" class="btn" (click)="done(h.task)"><app-i m="done" [s]="18" />Done</button>
            @if (act(); as a) {
              <a class="btn" [class.primary]="!asked()" [href]="a.href"><app-i [m]="a.glyph" [s]="18" />{{ a.word }}</a>
            } @else if (h.task['what_id'] != null) {
              <a class="btn" [class.primary]="!asked()" [routerLink]="['/o', h.task['what_id.object'], h.task['what_id']]"><span>Open {{ h.task['what_id.name'] }}</span></a>
            } @else {
              <a class="btn" [class.primary]="!asked()" [routerLink]="['/o', 'task', h.task['id']]">Open the task</a>
            }
          </div>
        </section>
      } @else if (caseHero(); as c) {
        <section class="h3-hero" aria-labelledby="h-hero">
          <div class="h3-hero-t">
            <!-- Why this case first, in a few words: the soonest promise of the person's, or the oldest of theirs waiting. -->
            <p class="h3-why">@if (clock(c, true); as k) {<app-clock [p]="k.p" [soon]="k.soon">{{ k.words }}</app-clock>} @else {<app-status [tone]="api.tone(c['stage_id'])">{{ api.stage(c['stage_id'])?.name }}</app-status>}<span class="meta">{{ !c['sla_due_at'] ? t('home.first_oldest', 'First: the oldest of yours waiting') : clock(c)?.p ? t('home.first_soonest', 'First: the soonest promise of yours') : t('home.first_late', 'First: late on its promise') }}</span></p>
            <h1 id="h-hero"><a [routerLink]="['/o', 'case', c['id']]">{{ c['subject'] ?? '#' + Number(c['number']) }}</a></h1>
            <p class="h3-hero-m"><span class="rchip"><app-tile object="case" size="xs" /><app-priority [level]="c['priority'] ?? 'Normal'" /><span>#{{ Number(c['number']) }}</span></span>@if (c['account_id.name']) {<span class="soft">{{ c['account_id.name'] }}</span>}</p>
            <!-- What is late that is not the person's: Home's first case is theirs, and At risk lists the whole desk's. -->
            @if (deskLate()) {<p class="h3-desk"><a [routerLink]="['/o', 'case']" [queryParams]="{ view: 'breaching' }"><app-late>{{ t('home.desk_late', '{n, plural, one {# other case is late on the desk} other {# other cases are late on the desk}}', { n: deskLate() }) }}</app-late><app-i m="go" [s]="14" [b]="true" /></a></p>}
          </div>
          <div class="h3-hero-a"><a class="btn" [class.primary]="!asked()" [routerLink]="['/o', 'case', c['id']]"><app-i m="case" [s]="18" />Open the case</a></div>
        </section>
      } @else if (tasks().state === 'ready') {
        <section class="h3-hero" aria-labelledby="h-hero"><div class="h3-hero-t">
          @if (comes(); as e) {
            <p class="meta">Nothing due. Next, {{ when(e['start_at']) }}:</p>
            <h1 id="h-hero"><a [routerLink]="['/o', 'event', e['id']]">{{ e['subject'] }}</a></h1>
          } @else {<h1 id="h-hero">Nothing due</h1>}
        </div></section>
      } @else if (tasks().state === 'loading') {
        <section class="h3-hero" role="status" aria-label="Loading"><div class="h3-hero-t"><span class="skel" [style.width.px]="90"></span><span class="skel tall" [style.width.%]="46"></span><span class="skel" [style.width.%]="30"></span></div></section>
      }

      @defer (on idle) {<app-outside-link />}
      <div class="h3" [class.solo]="!api.object('opportunity')">
        <section class="card h3-today" aria-labelledby="h-today">
          <div class="card-h"><h2 id="h-today">Today</h2>
            @if (ofToday().total) {<app-share [p]="ofToday().total ? (ofToday().done / ofToday().total) * 100 : 0" /><span class="meta">{{ t('home.tasks_done', '{done, number} of {total, plural, one {# task} other {# tasks}} done', { done: ofToday().done, total: ofToday().total }) }}</span>}
            @if (api.object('task')?.may?.create && !(nothingDue() && !items().length)) {<button type="button" class="btn quiet sm icon" aria-label="Add a task" title="Add a task" (click)="shell.new('task', { due_date: today }, true)"><app-i m="add" /></button>}
          </div>
          @if (tasks().state === 'failed') {
            <app-state m="failed" tone="bad" line="Today didn’t load." [flat]="true" [small]="true"><button type="button" class="btn sm" (click)="load()"><app-i m="refresh" [s]="16" />Try again</button></app-state>
          } @else if (tasks().state === 'loading') {
            <ul class="h3-ag" role="status" aria-label="Loading">@for (r of [0, 1, 2, 3]; track r) {<li><span class="skel circ"></span><span class="bones"><span class="skel" [style.width.%]="38 + r * 6"></span><span class="skel" [style.width.%]="20 + r * 4"></span></span></li>}</ul>
          } @else if (!items().length) {
            <!-- The page's head already says nothing is due: the day's card offers the one act, and does not say it again. -->
            @if (nothingDue() && api.object('task')?.may?.create) {<div class="h3-add"><button type="button" class="btn sm" (click)="shell.new('task', { due_date: today }, true)"><app-i m="add" [s]="16" />{{ t('home.add_task', 'Add a task') }}</button></div>}
            @else {<app-state m="date" line="Nothing today." [flat]="true" [small]="true" />}
          } @else {
            <ul class="h3-ag">
              @for (it of items(); track it.kind + it.rec['id']) {
                @if (it.waiting && !items()[$index - 1]?.waiting) {<li class="div"><span class="meta">Waiting</span></li>}
                @if ($index === nowAt()) {<li class="nowl" role="separator" [attr.aria-label]="t('home.now', 'Now')"></li>}
                <li [class.rest]="it.waiting" [class.isdone]="it.done">
                  <span class="k">
                    @if (it.kind === 'task') {
                      <button type="button" class="tkb" [attr.aria-label]="(it.done ? 'Not done: ' : 'Done: ') + it.title" (click)="done(it.rec)"><app-task [done]="!!it.done" /></button>
                    } @else {
                      <app-tile [object]="it.kind" size="xs" />
                    }
                  </span>
                  <a class="ag" [routerLink]="['/o', it.kind, it.rec['id']]"><b>@for (w of whole(it.title); track $index) {@if ($odd) {<span class="nw">{{ w }}</span>} @else {{{ w }}}}</b><span class="meta">@if (it.kind === 'case') {<app-priority [level]="it.rec['priority'] ?? 'Normal'" />}<span class="h3-sub">{{ it.sub }}</span></span></a>
                  <span class="e">
                    @if (it.kind === 'event') {<time>{{ it.time }}</time>}
                    @if (it.kind === 'case') {
                      @if (api.stage(it.rec['stage_id'])?.category !== 'open') {<app-status [tone]="api.tone(it.rec['stage_id'])">{{ api.stage(it.rec['stage_id'])?.name }}</app-status>}
                      @if (clock(it.rec); as c) {<app-clock [p]="c.p" [soon]="c.soon">{{ c.words }}</app-clock>}
                    }
                  </span>
                </li>
              }
              @if (nowAt() === items().length) {<li class="nowl" role="separator" [attr.aria-label]="t('home.now', 'Now')"></li>}
              @if (ofToday().more; as n) {<li class="over"><span class="k"></span><a class="ag" routerLink="/tasks" [queryParams]="{ view: 'overdue' }"><app-late>{{ overdue().more ? t('home.more_overdue_plus', '{n, number}+ more overdue', { n }) : t('home.more_overdue', '{n, number} more overdue', { n }) }}</app-late></a></li>}
            </ul>
          }
          @if (waits().length) {
            <ul class="h3-ag h3-wait">@for (w of waits(); track w.object) {<li class="over"><span class="k"></span><a class="ag wtl" [routerLink]="['/o', w.object]" [queryParams]="{ view: w.view }"><app-tile [object]="w.object" size="xs" /><app-i m="mail" [s]="14" />{{ t('home.waiting', '{n, plural, one {# {one, lower} waits on your reply} other {# {many, lower} wait on your reply}}', { n: w.n, one: w.label, many: w.plural }) }}</a></li>}</ul>
          }
        </section>

        <div class="h3-side">
          @if (caseMix(); as mix) {
            <section aria-labelledby="h-cases">
              <div class="h3-h"><h2 id="h-cases">My cases</h2><span class="grow"></span><b>{{ mix.total }}</b></div>
              <div class="card h3-mix">
                @for (m of mix.rows; track m.id) {
                  <a class="mx" routerLink="/o/case"><app-status [tone]="api.tone(m.id)">{{ m.name }}</app-status><span class="trk"><i [style.--w]="(m.count / mix.most) * 100"></i></span><b>{{ m.count }}</b></a>
                }
              </div>
            </section>
          } @else if (api.object('opportunity')) {
            <section aria-labelledby="h-pipe">
              <div class="h3-h"><h2 id="h-pipe">My open opportunities</h2><span class="grow"></span>
                @if (stalledCount(); as n) {<a class="watch blockkey" routerLink="/o/opportunity" [queryParams]="stalledLink()"><app-age [stale]="true">{{ t('home.stalled', '{n, number} stalled, quiet over {days, plural, one {# day} other {# days}}', { n, days: lists.stallDays('opportunity') }) }}</app-age></a>}
                @if (pipe().state === 'ready' && pipeTotal()) {@if (moneyHidden()) {<app-hidden />} @else {<b>{{ api.money(pipeTotal()) }}</b>}}
              </div>
              @if (pipe().state === 'failed') {
                <app-state m="failed" tone="bad" line="Your opportunities didn’t load." [flat]="true" [small]="true"><button type="button" class="btn sm" (click)="load()"><app-i m="refresh" [s]="16" />Try again</button></app-state>
              } @else if (pipe().state === 'loading') {
                <div class="h3-pipe" role="status" aria-label="Loading">@for (r of [70, 100, 55, 40]; track r) {<div class="pl"><span class="skel" [style.width.px]="40"></span><span class="skel" [style.width.px]="76"></span><span class="trk"><span class="skel bar" [style.width.%]="r * 0.8"></span></span><span class="skel" [style.width.px]="72"></span></div>}</div>
              } @else if (!pipeTotal()) {
                <app-state m="opp" line="No open opportunities." [small]="true">@if (api.object('opportunity')?.may?.create) {<button type="button" class="btn sm" (click)="shell.new('opportunity')"><app-i m="new" [s]="16" />New opportunity</button>}</app-state>
              } @else {
                <div class="h3-pipe">
                  @for (g of pipe().value!; track g.value) {
                    <a class="pl" routerLink="/o/opportunity" [queryParams]="stageLink(g)" [attr.aria-label]="g.label + ', ' + plural(g.count, 'deal') + (moneyHidden() ? '' : ', ' + api.money(sum(g)))">
                      <app-stage [n]="api.dashes(g.value)" /><span class="meta pl-n"><span>{{ g.label }}</span><span [title]="plural(g.count, 'deal')">{{ g.count }}</span></span>
                      <span class="trk">
                        @for (r of shown(g); track r['id']) {
                          <i [class]="isStalled(r) ? 'stale' : 'ok'" [style.--w]="(size(r) / widest()) * 100" [title]="r['name'] + (moneyHidden() ? '' : ', ' + api.money(r['amount'] ?? 0)) + (isStalled(r) ? ', ' + quiet(r) + 'd quiet' : '')"></i>
                        }
                        @if (rest(g); as m) {
                          @if (m.count) {<i class="rest" [style.--w]="(m.sum / widest()) * 100" [title]="plural(m.count, shown(g).length ? 'smaller deal' : 'deal') + (moneyHidden() ? '' : ', ' + api.money(m.sum))"></i>}
                          @if (m.quiet) {<i class="rest stale" [style.--w]="(m.quietSum / widest()) * 100" [title]="m.quiet + ' stalled' + (moneyHidden() ? '' : ', ' + api.money(m.quietSum))"></i>}
                          <!-- What the lumps hold is counted beside them, never written inside one. -->
                          <span class="pl-more meta">{{ t('home.more_deals', '+{n, number}', { n: m.count + m.quiet }) }}</span>
                        }
                      </span>
                      <b>{{ cash(sum(g)) }}</b>
                    </a>
                  }
                </div>
              }
            </section>
            <section aria-labelledby="h-won">
              <div class="h3-h"><h2 id="h-won">Won this quarter</h2><span class="grow"></span>@if (won().state === 'ready' && won().value!.total) {<b>{{ cash(won().value!.total) }}</b>}</div>
              @if (pace(); as p) {<p class="h3-pace">@if (target(); as tg) {<span class="meta">{{ t('home.of_your_target', 'of your {target} target', { target: tg }) }}</span>}<app-delta [tone]="p.tone">{{ p.text }}</app-delta></p>}
              @if (team(); as tm) {<a class="h3-pace h3-team" routerLink="/forecast" [queryParams]="{ t: myTeam() }"><span class="meta">{{ t('home.team_won_of', 'Your team: {won} of a {target} target', { won: api.short(tm.won), target: api.short(tm.target) }) }}</span><app-delta [tone]="tm.pace.tone">{{ tm.pace.text }}</app-delta></a>}
              @if (behind(); as b) {<a class="h3-pace h3-behind" routerLink="/forecast" [queryParams]="{ t: myTeam() }"><span class="meta">{{ t('home.furthest_behind', 'Furthest behind their quota: {name}, {pct} of it', { name: b.name, pct: b.pct }) }}</span><app-i m="go" [s]="12" [b]="true" /></a>}
              @if (won().state === 'ready' && won().value!.points.length > 1) {
                <svg class="chart" viewBox="0 0 440 150" role="img" [attr.aria-label]="'Won so far this quarter, ' + cash(won().value!.total)">
                  @for (t of wonChart().ticks; track t.y) {<line [attr.class]="$first ? 'ax' : 'gl'" x1="46" x2="430" [attr.y1]="t.y" [attr.y2]="t.y" /><text x="38" [attr.y]="t.y + 4" text-anchor="end">{{ t.label }}</text>}
                  @for (m of wonChart().months; track m.x) {<text [attr.x]="m.x" y="145">{{ m.label }}</text>}
                  <path class="ar" [attr.d]="wonChart().area" />@if (wonChart().pace; as p) {<path class="pj" [attr.d]="p.d" /><text class="pjt" [attr.x]="p.x" [attr.y]="p.y - 8" text-anchor="end">{{ t('chart.pace_line', 'quota pace') }}</text>}<path class="ln" [attr.d]="wonChart().line" /><circle class="pt" [attr.cx]="wonChart().end[0]" [attr.cy]="wonChart().end[1]" r="5" />
                </svg>
              } @else if (won().state === 'ready') {
                <app-state m="opp" line="Nothing won yet this quarter." [small]="true" />
              } @else if (won().state === 'loading') {
                <div class="chart-bone" role="status" aria-label="Loading"><span class="skel block"></span></div>
              }
            </section>
          }
        </div>
      </div>

      @if (api.object('opportunity') && pipe().state === 'ready' && !caseMix()) {
        @if (behind(); as b) {<a class="h3-behind only-phone" routerLink="/forecast" [queryParams]="{ t: myTeam() }"><span>{{ t('home.furthest_behind', 'Furthest behind their quota: {name}, {pct} of it', { name: b.name, pct: b.pct }) }}</span><app-i m="go" [s]="14" [b]="true" /></a>}
        <div class="h3-cards only-phone">
          <a class="card h3-kpi" routerLink="/o/opportunity" [queryParams]="{ scope: 'mine', f: openOnly }"><span class="meta">Open</span><b>{{ cash(pipeTotal()) }}</b>@if (stalledCount(); as n) {<span class="watch blockkey"><app-age [stale]="true">{{ t('home.stalled', '{n, number} stalled, quiet over {days, plural, one {# day} other {# days}}', { n, days: lists.stallDays('opportunity') }) }}</app-age></span>}</a>
          @if (won().state === 'ready') {
            <a class="card h3-kpi" routerLink="/o/opportunity" [queryParams]="{ scope: 'mine', f: wonOnly }"><span class="meta">Won this quarter</span><b>{{ cash(won().value!.total) }}</b>@if (target(); as tg) {<span class="meta">{{ t('home.of_your_target', 'of your {target} target', { target: tg }) }}</span>}@if (pace(); as p) {<app-delta [tone]="p.tone">{{ p.text }}</app-delta>}
              @if (team(); as tm) {<span class="meta">{{ t('home.team_won_short', 'Your team: {won} of {target}', { won: api.short(tm.won), target: api.short(tm.target) }) }}</span><app-delta [tone]="tm.pace.tone">{{ tm.pace.text }}</app-delta>}
              @if (won().value!.points.length > 1) {<svg class="spark" viewBox="0 0 120 30" aria-hidden="true"><polyline [attr.points]="spark()" /></svg>}
            </a>
          }
        </div>
      }
      @if (api.recent().length) {
        <section class="h3-recent" aria-labelledby="h-recent">
          <h2 id="h-recent" class="meta">Recent</h2>
          @for (r of api.recent().slice(0, 8); track r.id) {<a class="rchip" [routerLink]="['/o', r.object, r.id]"><app-tile [object]="r.object" size="xs" /><span>{{ called(r.name) }}</span></a>}
        </section>
      }
    } @else if (api.catalog.error()) {
      <app-state m="failed" tone="bad" line="The CRM didn’t load. Check your connection."><button type="button" class="btn" (click)="api.catalog.reload()"><app-i m="refresh" [s]="18" />Try again</button></app-state>
    }
  `,
})
export class Home {
  protected readonly api = inject(Api);
  protected readonly lists = inject(ListApi);
  private readonly reports = inject(ReportsApi);
  private readonly sales = inject(SalesApi);
  protected readonly shell = inject(Shell);
  private readonly toasts = inject(Toasts);
  protected readonly when = when;
  protected readonly called = called;
  protected readonly plural = plural;
  protected get today() { return today(); }
  protected readonly t = t;
  private readonly now = signal(Date.now());
  /** Something waits for this person's answer: Approve is then the view's filled button. */
  protected readonly asked = signal(false);

  /** The day's tasks are the server's Today, the same the Tasks tab counts: what is still open today and what was ticked today. */
  protected readonly tasks = signal<Load<{ tasks: Rec[]; day: Set<number>; events: Rec[]; cases: Rec[] }>>({ state: 'loading' });
  protected readonly pipe = signal<Load<Group[]>>({ state: 'loading' });
  protected readonly won = signal<Load<{ total: number; points: [number, number][]; start: Date; end: Date }>>({ state: 'loading' });
  /** The person's quota for the quarter, read as the Sales dashboard's hero reads it; with none, Home makes no claim. */
  private readonly quota = signal<{ amount: number; pace: number; from: string; to: string } | undefined>(undefined);
  /** What the quarter's target is, said beside how far behind or ahead of its pace the person is. */
  protected readonly target = computed(() => { const q = this.quota(); return q && !this.moneyHidden() ? this.api.short(q.amount) : undefined; });
  protected readonly pace = computed(() => {
    const q = this.quota(), w = this.won();
    return q && w.state === 'ready' ? againstPace(w.value!.total, q.pace, v => this.reports.figure(v, 'currency')) : undefined;
  });
  /** A Manager's team, won against its own target: said under their own, so whose each figure is never has to be guessed. */
  private readonly ofTeam = signal<{ won: number; target: number; pace: number } | undefined>(undefined);
  protected readonly team = computed(() => { const m = this.ofTeam(); return m && !this.moneyHidden() ? { ...m, pace: againstPace(m.won, m.pace, v => this.reports.figure(v, 'currency')) } : undefined; });
  /** The team a Manager manages, whose forecast is a press away. */
  protected readonly myTeam = computed(() => (this.api.me()?.roles.includes('manager') ? this.api.me()?.teams?.[0] : undefined));
  /** Who on the Manager's team has won the least of their quota this quarter, by its share. */
  protected readonly behind = signal<{ name: string; pct: string } | undefined>(undefined);
  protected readonly about = signal<{ account?: string; amount?: number } | undefined>(undefined);
  private readonly who = signal<Rec | undefined>(undefined);
  private readonly counted = signal<number | undefined>(undefined);
  private sampled?: number;
  /** The Tasks tab's Overdue, counted: more than a page of them is said as at least that many. */
  protected readonly overdue = signal({ n: 0, more: false });
  /** Cases late on their promises that are not the person's: said beside the person's own first case, a press from At risk. */
  protected readonly deskLate = signal(0);
  /** The person's records a customer's mail waits on, by object. */
  protected readonly waits = signal<Wait[]>([]);

  /** Nothing in the CRM at all: no deals, no tasks, no accounts or leads. */
  protected readonly empty = computed(() => this.counted() === 0 && this.tasks().state === 'ready' && !this.tasks().value!.tasks.length && this.pipe().state === 'ready' && !this.pipe().value!.length && !this.api.recent().length);

  private readonly open = computed(() => (this.tasks().value?.tasks ?? []).filter(t => !this.api.closed('task', t)));
  /** The case that most needs this person: the soonest running clock, then the newest without one. */
  private readonly urgent = computed(() => {
    const live = (this.tasks().value?.cases ?? []).filter(c => !['pending', 'on_hold'].includes(this.api.stage(c['stage_id'])?.category ?? ''));
    return [...live].sort((a, b) => (a['sla_due_at'] ? new Date(a['sla_due_at']).getTime() : 2e13) - (b['sla_due_at'] ? new Date(b['sla_due_at']).getTime() : 2e13) || (a['created_at'] < b['created_at'] ? -1 : 1))[0];
  });
  /** The one task that is overdue, or due next where no case waits; the headline never contradicts the list under it. */
  protected readonly hero = computed(() => {
    const t = this.open()[0];
    const h = t && { task: t, late: daysTo(t['due_date']) < 0, next: daysTo(t['due_date']) > 0 };
    return h && (h.late || !this.urgent()) ? h : undefined;
  });
  protected readonly caseHero = computed(() => (this.hero() ? undefined : this.urgent()));
  /** For someone whose work is cases and not deals: their open cases by status, in place of an empty pipeline. */
  protected readonly caseMix = computed(() => {
    const cases = this.tasks().value?.cases ?? [];
    if (!cases.length || this.pipe().state !== 'ready' || this.pipeTotal()) return undefined;
    const rows = (this.api.pipeline('case')?.stages ?? []).map(st => ({ id: st.id, name: st.name, count: cases.filter(c => c['stage_id'] === st.id).length })).filter(r => r.count);
    return { rows, total: cases.length, most: Math.max(...rows.map(r => r.count)) };
  });
  /** The head says only "Nothing due": no task, no case and nothing still to come today. */
  protected readonly nothingDue = computed(() => this.tasks().state === 'ready' && !this.hero() && !this.caseHero() && !this.comes());
  /** With nothing due, what comes next today. */
  protected readonly comes = computed(() => (this.tasks().value?.events ?? []).find(e => new Date(e['start_at']).getTime() > this.now()));
  protected readonly Number = Number;
  /** A title's words, a hyphened one apart, so a line never breaks at its hyphen ("E-34"). */
  protected whole(s: unknown) { return String(s ?? '').split(/(\S+-\S+)/); }
  /** The filled button is the act the task is: a call dials, an email opens one. */
  protected readonly act = computed(() => {
    const t = this.hero()?.task, who = this.who();
    if (!t || !who) return undefined;
    const name = first(String(who['first_name'] ?? who['name'] ?? ''));
    if (t['type'] === 'Call' && (who['phone'] || who['mobile'])) return { glyph: 'call' as const, word: `Call ${name}`, href: `tel:${who['phone'] || who['mobile']}` };
    if (t['type'] === 'Email' && who['email']) return { glyph: 'mail' as const, word: `Email ${name}`, href: `mailto:${who['email']}` };
    return undefined;
  });

  protected readonly items = computed<Item[]>(() => {
    const v = this.tasks().value;
    if (!v) return [];
    const hero = this.hero()?.task;
    const tasks = v.tasks.filter(t => v.day.has(t['id']) && t !== hero).map(t => ({ kind: 'task' as const, rec: t, time: '', at: this.api.closed('task', t) && !this.stay.has(t['id']) ? 3e13 : 0, title: t['subject'], sub: t['what_id.name'] ?? t['who_id.name'] ?? '', done: this.api.closed('task', t) }));
    const next = !hero && !this.caseHero() ? this.comes() : undefined;
    const events = v.events.filter(e => e !== next).map(e => ({ kind: 'event' as const, rec: e, time: when(e['start_at']), at: new Date(e['start_at']).getTime(), title: e['subject'], sub: [e['what_id.name'] ?? e['location'], span((new Date(e['end_at']).getTime() - new Date(e['start_at']).getTime()) / 60000)].filter(Boolean).join(' · ') }));
    const cases = v.cases.filter(c => c !== this.caseHero()).map(c => {
      const waiting = ['pending', 'on_hold'].includes(this.api.stage(c['stage_id'])?.category ?? '');
      return { kind: 'case' as const, rec: c, time: c['sla_due_at'] && !waiting ? when(c['sla_due_at']) : '', at: (waiting ? 4e13 : 0) + (c['sla_due_at'] ? new Date(c['sla_due_at']).getTime() : 2e13), title: c['subject'] ?? c['number'], sub: [c['priority'] !== 'Normal' && this.level(c['priority']), c['number'] && '#' + Number(c['number']), c['account_id.name']].filter(Boolean).join(' · '), waiting };
    });
    return [...tasks, ...events, ...cases].sort((a, b) => a.at - b.at);
  });
  /** The day's tasks counted, as the Tasks tab counts them; the overdue Today leaves out, as a row of their own. */
  protected readonly ofToday = computed(() => {
    const v = this.tasks().value, shown = (v?.tasks ?? []).filter(t => v!.day.has(t['id'])), hero = this.hero()?.task;
    return { total: shown.length, done: shown.filter(t => this.api.closed('task', t)).length, more: this.overdue().n - (this.hero()?.late ? 1 : 0) };
  });
  /** On a day with events, where the time now falls among what has a time (an event's start, a running case's due): the line is drawn after the last that has begun, before the first still to come. */
  protected readonly nowAt = computed(() => {
    const items = this.items(), now = this.now();
    if (!items.some(it => it.kind === 'event')) return -1;
    const timed = items.map((it, i) => (it.kind === 'event' || (it.kind === 'case' && !it.waiting && it.rec['sla_due_at']) ? i : -1)).filter(i => i >= 0);
    return timed.find(i => items[i].at > now) ?? timed.at(-1)! + 1;
  });

  protected readonly pipeTotal = computed(() => (this.pipe().value ?? []).reduce((n, g) => n + this.sum(g), 0));
  protected readonly widest = computed(() => Math.max(1, ...(this.pipe().value ?? []).map(g => this.sum(g))));
  protected readonly stalledCount = computed(() => (this.pipe().value ?? []).flatMap(g => g.records ?? []).filter(r => this.isStalled(r)).length);

  protected readonly openOnly = JSON.stringify([{ field: 'is_closed', op: '=', value: false }]);
  protected readonly wonOnly = JSON.stringify([{ field: 'is_won', op: '=', value: true }, { field: 'close_date', op: '=', value: 'this_quarter' }]);
  protected readonly spark = computed(() => {
    const w = this.won().value!, days = Math.max(1, w.points.at(-1)![0]), top = Math.max(1, w.total);
    return w.points.map(([d, v]) => `${((d / days) * 118 + 1).toFixed(1)},${(28 - (v / top) * 26).toFixed(1)}`).join(' ');
  });
  protected readonly wonChart = computed(() => {
    const w = this.won().value!, L = 46, R = 10, T = 10, B = 24, pw = 440 - L - R, ph = 150 - T - B;
    const days = (w.end.getTime() - w.start.getTime()) / 86_400_000, last = w.points.at(-1)!;
    // The pace is the straight line the quota needs, from nothing at the quarter's start to all of it at its end.
    const quota = this.quota()?.amount, top = nice(Math.max(...w.points.map(p => p[1]), quota ?? 0, 1));
    const X = (d: number) => +(L + (d / days) * pw).toFixed(1), Y = (v: number) => +(T + ph - (v / top) * ph).toFixed(1);
    const line = w.points.map(([d, v], i) => `${i ? 'L' : 'M'}${X(d)} ${Y(v)}`).join('');
    const months = [0, 1, 2].map(i => { const m = new Date(w.start.getFullYear(), w.start.getMonth() + i, 1); return { x: X((m.getTime() - w.start.getTime()) / 86_400_000), label: monthName(m.getMonth() + 1) }; });
    return { line, area: `${line}L${X(last[0])} ${Y(0)}L${X(0)} ${Y(0)}Z`, end: [X(last[0]), Y(last[1])], pace: quota === undefined ? undefined : { d: `M${X(0)} ${Y(0)}L${X(days)} ${Y(quota)}`, x: X(days), y: Y(quota) }, ticks: [0, top / 2, top].map(v => ({ y: Y(v), label: v ? (this.moneyHidden() ? String(Math.round(v)) : this.api.short(v)) : '0' })), months };
  });

  constructor() {
    if (!this.api.browser) return;
    effect(() => { if (this.api.cat()) this.load(); });
    // The hero's record says whose it is and what it is worth; its person, how to reach them.
    effect(() => {
      const t = this.hero()?.task;
      this.about.set(undefined);
      this.who.set(undefined);
      if (!t) return;
      if (t['what_id'] != null && this.api.object(t['what_id.object'])) {
        this.api.get(t['what_id.object'], t['what_id']).then(r => this.about.set({ account: r['account_id.name'] ?? undefined, amount: r['amount'] ?? undefined }), () => {});
      }
      if (t['who_id'] != null && this.api.object(t['who_id.object'])) this.api.get(t['who_id.object'], t['who_id']).then(r => this.who.set(r), () => {});
    });
    const live = again(() => this.load());
    const stop = this.api.onChange(object => ['task', 'event', 'case', 'opportunity', '*'].includes(object) && live());
    const minute = setInterval(() => this.now.set(Date.now()), 60_000);
    effect(onCleanup => onCleanup(() => { stop(); clearInterval(minute); }));
  }

  protected async load() {
    const api = this.api, tomorrow = today(1);
    const quarterStart = fiscalQuarter(wall(), api.cat()!.company.fiscal_year_month);
    const asked: Promise<unknown>[] = [];
    asked.push(Promise.all([
      api.object('task') ? api.list('task', { scope: 'mine', filters: [{ field: 'due_date', op: '<=', value: tomorrow }, { field: 'due_date', op: '>=', value: today(-60) }], fields: ['subject', 'type', 'due_date', 'status', 'who_id', 'what_id'], sort: ['due_date'], limit: 100 }) : { records: [] },
      api.object('event') ? api.list('event', { scope: 'mine', filters: [{ field: 'start_at', op: '=', value: 'today' }], fields: ['subject', 'start_at', 'end_at', 'location', 'what_id'], sort: ['start_at'], limit: 20 }) : { records: [] },
      api.object('case') ? api.list('case', { scope: 'mine', filters: [{ field: 'stage_id', op: 'in', value: (api.pipeline('case')?.stages ?? []).filter(s => ['new', 'open', 'pending', 'on_hold'].includes(s.category)).map(s => s.id) }], fields: ['number', 'subject', 'priority', 'stage_id', 'account_id', 'sla_due_at', 'created_at'], sort: ['sla_due_at'], limit: 12 }) : { records: [] },
      api.object('task') ? this.sales.tasks('today', 'mine') : { records: [] },
      api.object('task') ? this.sales.tasks('overdue', 'mine') : { records: [], next: undefined },
    ]).then(([tasks, events, cases, day, late]) => {
      // Today and the overdue are the Tasks tab's own views, so the two screens count alike: one ticked today that was due before is today's.
      const has = new Set(tasks.records.map(t => t['id'])), ids = new Set(day.records.map(t => t['id']));
      this.overdue.set({ n: late.records.length, more: !!late.next });
      this.tasks.set({ state: 'ready', value: { tasks: [...tasks.records.filter(t => t['due_date'] >= this.today || !api.closed('task', t) || ids.has(t['id'])), ...day.records.filter(t => !has.has(t['id']))], day: ids, events: events.records, cases: cases.records } });
    }, () => this.tasks.set({ state: 'failed' })));
    // The desk's late cases, the person's and everyone's: the At risk tab's Late, so Home never hides what is late elsewhere.
    if (api.object('case')) {
      const late = [{ field: 'is_closed', op: '=', value: false }, { field: 'sla_due_at', op: '<', value: new Date().toISOString().slice(0, 19) + 'Z' }];
      asked.push(Promise.all([api.totals('case', { filters: late }), api.totals('case', { scope: 'mine', filters: late })]).then(([all, mine]) => this.deskLate.set(all.count - mine.count), () => undefined));
    }
    // Where a customer wrote last and waits on the person: each object's own Waiting for reply view.
    const me = api.me()?.id;
    asked.push(Promise.all(['opportunity', 'lead', 'contact'].map(name => {
      const o = api.object(name), view = o?.views?.find(v => v.scope === 'waiting');
      return o && view && me != null ? api.totals(name, { scope: 'waiting', filters: [...view.filters, { field: 'owner_id', op: '=', value: me }] }).then(tt => ({ object: name, view: view.id, n: tt.count, label: o.label, plural: o.plural_label }), () => undefined) : undefined;
    })).then(all => this.waits.set(all.filter((w): w is Wait => !!w && w.n > 0))));
    if (!api.object('opportunity')) {
      this.pipe.set({ state: 'ready', value: [] });
      return Promise.all(asked);
    }
    asked.push(this.lists.board('opportunity', { scope: 'mine', filters: [{ field: 'is_closed', op: '=', value: false }], fields: ['name', 'amount', 'stage_id', 'last_activity_at', 'is_closed'], sort: ['-amount'] }, ['amount'], 'stage_id', 40)
      .then(b => this.pipe.set({ state: 'ready', value: (b.groups ?? []).filter(g => g.count) }), () => this.pipe.set({ state: 'failed' })));
    if (!this.moneyHidden()) {
      asked.push(this.reports.run({ object: 'opportunity', date: 'close_date', filters: [{ field: 'is_won', op: '=', value: true }], values: [{ fn: 'sum', field: 'amount' }] }, { period: 'this_quarter', whose: 'mine', target: 'quota' })
        .then(a => this.quota.set(a.target && a.pace != null ? { amount: a.target, pace: a.pace, from: a.from!, to: a.to! } : undefined), () => this.quota.set(undefined)));
      if (api.me()?.roles.includes('manager') && api.me()?.teams?.length) {
        asked.push(this.reports.run({ object: 'opportunity', date: 'close_date', filters: [{ field: 'is_won', op: '=', value: true }], values: [{ fn: 'sum', field: 'amount' }] }, { period: 'this_quarter', whose: 'my_teams', target: 'quota' })
          .then(a => this.ofTeam.set(a.target && a.pace != null ? { won: Number(a.totals?.values[0] ?? 0), target: a.target, pace: a.pace } : undefined), () => this.ofTeam.set(undefined)));
        asked.push(this.sales.forecast({ team: String(this.myTeam()) }).then(f => {
          const won = (p: Forecast['people'][number]) => (p.figures['closed']?.amount ?? 0) / p.quota!;
          const last = f.people.filter(p => p.quota).sort((a, b) => won(a) - won(b))[0];
          this.behind.set(last && f.people.length > 1 ? { name: last.id === api.me()?.id ? t('home.you', 'you') : last.name, pct: pct(won(last)) } : undefined);
        }, () => this.behind.set(undefined)));
      }
    }
    asked.push(api.list('opportunity', { scope: 'mine', filters: [{ field: 'is_won', op: '=', value: true }, { field: 'close_date', op: '=', value: 'this_quarter' }], fields: ['amount', 'close_date'], sort: ['close_date'], limit: 200 }).then(page => {
      let total = 0;
      const points: [number, number][] = [[0, 0]];
      for (const r of page.records) {
        total += this.moneyHidden() ? 1 : r['amount'] ?? 0;
        points.push([(new Date(r['close_date'] + 'T00:00:00').getTime() - quarterStart.getTime()) / 86_400_000, total]);
      }
      if (page.records.length) points.push([(Date.now() - quarterStart.getTime()) / 86_400_000, total]);
      this.won.set({ state: 'ready', value: { total, points, start: quarterStart, end: new Date(quarterStart.getFullYear(), quarterStart.getMonth() + 3, 1) } });
    }, () => this.won.set({ state: 'failed' })));
    // Sample data in or out changes what there is: counted again, so the first run comes and goes with it.
    if (this.counted() === undefined || api.cat()!.sample !== this.sampled) {
      this.sampled = api.cat()!.sample;
      Promise.all(['account', 'lead', 'opportunity', 'case'].filter(o => api.object(o)).map(o => api.totals(o, {}))).then(all => this.counted.set(all.reduce((n, t) => n + t.count, 0)), () => {});
    }
    return Promise.all(asked);
  }

  /** Where amounts are hidden from the person's role, deals are counted instead, and the money is the Hidden mark. */
  protected readonly moneyHidden = computed(() => !!this.api.object('opportunity')?.hidden.includes('amount'));
  protected sum(g: Group) { return this.moneyHidden() ? g.count : g.sums?.['amount'] ?? 0; }
  protected size(r: Rec) { return this.moneyHidden() ? 1 : r['amount'] ?? 0; }
  protected cash(n: number) { return this.moneyHidden() ? plural(n, 'deal') : this.api.money(n); }
  /** A stage's deals big enough to see, a block each as long as its amount; the many small ones are one block that says how many. */
  protected shown(g: Group) {
    const all = g.records ?? [], big = all.filter(r => this.size(r) >= this.widest() * 0.035).slice(0, 8);
    return big.length >= g.count - 1 ? all.slice(0, g.count) : big;
  }
  protected shownSum(g: Group) { return this.shown(g).reduce((n, r) => n + this.size(r), 0); }
  /** What the blocks leave out, as one blue block and one amber for the stalled among them. */
  protected rest(g: Group) {
    const shown = new Set(this.shown(g)), quiet = (g.records ?? []).filter(r => !shown.has(r) && this.isStalled(r));
    const quietSum = quiet.reduce((n, r) => n + this.size(r), 0);
    return g.count > shown.size ? { count: g.count - shown.size - quiet.length, sum: this.sum(g) - this.shownSum(g) - quietSum, quiet: quiet.length, quietSum } : undefined;
  }
  protected isStalled(r: Rec) { return this.api.stalled(r); }
  protected quiet(r: Rec) { return quietDays(r['last_activity_at']); }
  protected stageLink(g: Group) { return { scope: 'mine', f: JSON.stringify([{ field: 'stage_id', op: '=', value: g.value }]) }; }
  protected stalledLink() {
    return { scope: 'mine', f: JSON.stringify([{ field: 'is_closed', op: '=', value: false }, { field: 'last_activity_at', op: '<', value: new Date(Date.now() - Math.min(14, ...(this.api.pipeline('opportunity')?.stages ?? []).flatMap(s => s.stall_days ?? [])) * 86_400_000).toISOString().slice(0, 19) + 'Z' }]) };
  }

  /**
   * A case's clock: how much of its promised time is left, in the time the promise counts. The first case says it in the
   * case's own words, naming open hours; a row of the day, as the queue's row does.
   */
  protected clock(c: Rec, whole = false) {
    if (!c['sla_due_at']) return undefined;
    const left = (new Date(c['sla_due_at']).getTime() - this.now()) / 60000, late = ranOut(c['clock_left'], left), hours = !!c['clock_in_hours'], metric = c['clock_metric'] ?? '';
    return { p: late ? 0 : ringOf(c['clock_left'], c['clock_minutes']), soon: !late && left <= soon,
      words: late ? promised(metric, 'late', counted(Math.max(1, -c['clock_left']), hours)) : hours && whole ? t('case.left_hours', '{metric, select, resolution {Solve} other {Reply}}: {span} of open hours left', { metric, span: counted(c['clock_left'], true) })
        : promised(metric, 'running', hours ? counted(c['clock_left'], true) : span(left), hours) };
  }
  /** A priority as the company names it: said beside its mark, which alone a new agent would have to learn. */
  protected level(value: string) {
    return this.api.field('case', 'priority')?.values?.find(v => v.value === value)?.label ?? value;
  }

  /** Tasks ticked here keep their row, drawn done, until the person leaves or reads the page again: Undo finds it where it was. */
  private readonly stay = new Set<number>();
  /** The tick shows at once, with Undo; a refusal puts it back and says why. */
  protected async done(task: Rec) {
    const closing = !this.api.closed('task', task);
    if (closing) this.stay.add(task['id']);
    const status = closing ? this.api.field('task', 'status')!.values!.find(v => v.meaning === 'closed')!.value : (this.api.field('task', 'status')!.default_value ?? 'Not Started');
    const was = this.tasks(), late = this.overdue();
    if (task['due_date'] < this.today) this.overdue.set({ ...late, n: late.n + (closing ? -1 : 1) });
    // Ticked now, it is one of today's; opened again, it is today's only if today is its day.
    const day = new Set(was.value!.day);
    closing || task['due_date'] === this.today ? day.add(task['id']) : day.delete(task['id']);
    this.tasks.update(t => ({ ...t, value: { ...t.value!, day, tasks: t.value!.tasks.map(x => (x === task ? { ...x, status } : x)) } }));
    try {
      await this.api.change('task', task['id'], { status }, { status: task['status'] });
      if (closing) this.toasts.show(t('home.task_done', 'Done: {task}', { task: task['subject'] }), { undo: () => { const now = this.tasks().value?.tasks.find(x => x['id'] === task['id']); if (now && this.api.closed('task', now)) this.done(now); } });
    } catch (e) {
      this.tasks.set(was);
      this.overdue.set(late);
      this.toasts.show(refusal(e).lines.map(l => l.text).join(' '));
    }
  }
}

interface Wait { object: string; view: number; n: number; label: string; plural: string }

/** The next round figure a little above a chart's highest point, in whole currency units' minor parts: room over the target, and no more. */
function nice(v: number) {
  const over = v * 1.08, step = 10 ** Math.floor(Math.log10(over));
  // Tops whose half is round too, so the middle tick never reads as a rounded figure ($1.25M as "$1.3M").
  return [1, 2, 3, 4, 5, 6, 8, 10].map(m => m * step).find(n => n >= over)!;
}
