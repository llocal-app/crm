import { NgTemplateOutlet } from '@angular/common';
import { Component, ViewEncapsulation, computed, effect, inject, input, signal, untracked, viewChild } from '@angular/core';
import { again } from './base/again';
import { Router, RouterLink } from '@angular/router';
import { Api, Rec, refusal } from './base/api';
import { ListApi } from './base/list/api';
import { Reader, RecordApi } from './base/record/api';
import { called, first, list, since, span, when } from './base/format';
import { plural } from './plural';
import { KeyRow, Keys, statusKey, told, typing } from './base/marks/keys';
import { Clock, Count, Face, Glyph, HeldClock, Key, Late, Priority, Rated, SkillMark, Status } from './base/marks/marks';
import { Merge } from './crm/merge';
import { Pop } from './base/marks/pop';
import { Shell } from './base/shell/shell';
import { State } from './base/marks/state';
import { CaseTeam, CaseView, Held, Macro, Support, Waits, counted, failed, promised, ranOut, ringOf, soon, waited } from './crm/support';
import { t } from './base/i18n';
import { Toasts, quote } from './ui';
import { sets, shared } from './crm/saved';

/** The views as they stand before their counts come. */
const placeholder: CaseView[] = [['mine', 'Mine'], ['unassigned', 'Unassigned'], ['skills', 'My skills'], ['open', 'All open'], ['breaching', 'At risk'], ['solved', 'Recently solved']].map(([name, label]) => ({ name, label, count: -1 }));
const causes: Record<Held['cause'], string> = { blocked: 'Blocked sender', automatic: 'Automatic reply', loop: 'Our own mail, come back', too_many: 'Too many at once' };
const empty: Record<string, [string, string]> = {
  mine: ['Nothing is waiting on you', 'A case you take, or are given, shows here.'], unassigned: ['Every case has someone', 'Cases your teams are given, with nobody on them yet, show here.'],
  skills: ['No case needs your skills', 'Cases nobody has yet that need skills you hold show here.'],
  open: ['No open cases', 'A case shows here from when it comes in until it is solved.'], breaching: ['Nothing is at risk', 'Cases late on a promise, or close to it, show here.'],
  solved: ['Nothing solved this week', 'Cases solved in the last 7 days show here.'],
};
/** A band of the queue: the cases whose clocks stand alike, under one line that says how. */
interface Band { key: 'late' | 'soon' | 'later' | 'open' | 'waiting' | 'all'; label: string; tone: '' | 'soon' | 'over'; rows: Rec[] }

/**
 * The case queue: the Cases tab as a desk. Its views with their counts; the cases in bands by
 * their clocks (late, the next four hours, later, waiting on the customer), each a row that
 * says its state by mark (priority, who waits, status, whose it is, time left) over the last
 * words said; take and assign without opening; many at once from the dark bar; and every act
 * on a key, listed behind one quiet "?". What others do arrives as it happens.
 */
@Component({
  selector: 'app-desk',
  styleUrls: ['./desk.css', './crm/desk.css'],
  encapsulation: ViewEncapsulation.None,
  imports: [Clock, Count, Face, Glyph, HeldClock, Key, Keys, Late, Merge, NgTemplateOutlet, Pop, Priority, Rated, RouterLink, SkillMark, State, Status],
  host: { '(document:keydown)': 'keyed($event)' },
  template: `
    @if (api.cat() && !o()) {
      <app-state m="bullets" line="There’s no such list, or it isn’t yours to see."><a class="btn" href="/">Go home</a></app-state>
    } @else {
    <div class="viewbar dq-bar">
      <!-- Whose queue: every team's, or one team's; the person's own teams first, each with its open cases. -->
      @if (switches()) {
        <button type="button" class="dq-team" #tb aria-haspopup="menu" [attr.aria-label]="t('desk.team_pick', 'Queue: {team}. Show another team’s', { team: teamLabel() })" (click)="openTeams(tb)">
          @if (team()) {<app-face [name]="teamLabel()" size="sm" [team]="true" />} @else {<app-i m="people" [s]="16" />}<span>{{ teamLabel() }}</span><app-i m="opens" [s]="12" [b]="true" />
        </button>
      }
      <nav class="views" aria-label="Views">
        @for (v of shown(); track v.name) {
          <a [class.on]="v.name === current()" [attr.aria-current]="v.name === current() ? 'true' : null" [routerLink]="[]" [queryParams]="{ view: v.name }">{{ v.label }}@if (v.count >= 0) {<app-count [n]="v.count" [tone]="v.name === 'breaching' && v.count ? 'soon' : ''" />} @else if (state() !== 'failed') {<span class="skel dq-n"></span>}</a>
        }
        <!-- Views of the person's own, and every list view, built with filters, columns and sort as any list's. -->
        @for (v of ownViews(); track v.id) {<a class="dq-ownv" [routerLink]="['/o', 'case', 'views']" [queryParams]="{ view: v.id }">{{ v.name }}</a>}
        @if (heldTab()) {
          <a class="dq-heldt" [class.on]="current() === 'held'" [attr.aria-current]="current() === 'held' ? 'true' : null" [routerLink]="[]" [queryParams]="{ view: 'held' }">{{ t('desk.held', 'Held mail') }}@if (views().length) {<app-count [n]="held().length" />} @else {<span class="skel dq-n"></span>}</a>
        }
        <a class="dq-lvt" routerLink="/o/case/views" [title]="t('desk.list_views_about', 'Filter, choose columns and sort, and save it as a view of your own')"><app-i m="filters" [s]="16" />{{ t('desk.list_views', 'List views') }}</a>
      </nav>
      <div class="viewbar-a">
        <app-keys [keys]="keys()" />
        @if (o()?.may?.create) {<button type="button" class="btn hide-phone" (click)="shell.new('case')"><app-i m="new" [s]="18" />{{ t('desk.new', 'New') }}</button>}
        @if (workable() && ordered().length) {<a class="btn primary dq-next" [routerLink]="['/o', 'case', ordered()[0]['id']]" [queryParams]="{ view: current() }" aria-label="Next case"><span>{{ t('desk.next', 'Next case') }}</span><app-key>⇧↵</app-key><app-i class="only-phone" m="then" [b]="true" /></a>}
        @else if (workable() && state() === 'loading') {<span class="btn dq-next dq-nexts" aria-hidden="true"><span>{{ t('desk.next', 'Next case') }}</span><app-key>⇧↵</app-key></span>}
      </div>
    </div>

    <!-- A case taken leaves a view that is not Mine: where it went, a press away. -->
    @if (took(); as k) {@if (k.view === current()) {<p class="dq-took" role="status"><app-i m="owner" [s]="16" /><span>{{ t('desk.took', '{number} is yours now, in Mine', { number: called(k.kase['number']) }) }}</span><a class="lk" [routerLink]="['/o', 'case', k.kase['id']]" [queryParams]="{ view: 'mine' }">{{ t('desk.took_open', 'Open it') }}</a></p>}}
    @if (current() === 'held') {
      @if (held().length) {
        <ul class="dq-held" aria-label="Held mail">
          @for (h of held(); track h.id) {
            <li class="card">
              <div class="dq-hh"><app-face [name]="h.from_name || h.from_address" /><div><b>{{ h.from_name || h.from_address }}</b><span class="meta">{{ h.from_address }} · to {{ h.mailbox }} · {{ when(h.received_at) }}</span></div></div>
              <p class="dq-hs">{{ h.subject || 'No subject' }}<span class="dq-hw">{{ cause(h) }}</span></p>
              <p class="dq-hb">{{ h.body }}</p>
              <div class="dq-ha">
                <button type="button" class="btn sm" [disabled]="busy()" (click)="release(h)"><app-i m="case" [s]="16" />Make it a case</button>
                <button type="button" class="btn quiet sm" [disabled]="busy()" (click)="discard(h, false)"><app-i m="delete" [s]="16" />Delete</button>
                <span class="grow"></span>
                <button type="button" class="btn quiet sm dq-block" [disabled]="busy()" aria-label="Block the sender" (click)="discard(h, true)"><app-i m="blocks" [s]="16" /><span class="hide-phone">Block the sender</span><span class="only-phone">{{ t('desk.block', 'Block') }}</span></button>
              </div>
            </li>
          }
        </ul>
      } @else if (!views().length && state() === 'loading') {
        <ul class="dq-held" role="status" aria-label="Loading"><li class="card"><div class="dq-hh"><span class="skel sq"></span><div class="skel-col"><span class="skel" [style.width.%]="30"></span><span class="skel" [style.width.%]="55"></span></div></div><span class="skel" [style.width.%]="45"></span><span class="skel" [style.width.%]="70"></span></li></ul>
      } @else {
        <div class="state"><span class="lg"><app-i m="mail" [s]="24" /></span><h2>No mail is held</h2><p>Automatic replies, blocked senders and loops wait here for 14 days.</p></div>
      }
    } @else if (state() === 'failed') {
      <div class="state" role="alert"><span class="lg"><app-i m="failed" [s]="24" /></span><h2>The cases didn’t load</h2><p>{{ problem() }}</p><button type="button" class="btn" (click)="load()"><app-i m="refresh" [s]="18" />Try again</button></div>
    } @else if (state() === 'loading') {
      <!-- What is coming, at its size: a band's line, then rows of two lines. -->
      <div class="sheet dq-skel" role="status" aria-label="Loading">
        <div class="dq-skb"><span class="skel" [style.width.px]="52"></span></div>
        @for (w of [34, 46, 28, 40, 36]; track $index) {<div class="dq-skr"><span class="skel-col"><span class="skel" [style.width.%]="w"></span><span class="skel" [style.width.%]="w + 24"></span></span><span class="skel-col dq-skc"><span class="skel" [style.width.px]="96"></span><span class="skel" [style.width.px]="128"></span></span><span class="skel dq-skp"></span><span class="skel" [style.width.px]="72"></span></div>}
      </div>
    } @else if (!rows().length) {
      <div class="state">
        <span class="lg"><app-i m="case" [s]="24" /></span><h2>{{ empties[current()][0] }}</h2><p>{{ empties[current()][1] }}</p>
        <!-- Nothing unowned of the agent's teams: where the rest of the unowned work is, and who takes it. -->
        @if (current() === 'unassigned') {<p>{{ t('desk.unassigned_elsewhere', 'A case with another team, nobody on it yet, waits for that team to take it: All open lists it with its team.') }}</p><a class="btn" [routerLink]="[]" [queryParams]="{ view: 'open' }">{{ t('desk.all_open', 'All open') }}</a>}
        @if (current() === 'mine' && count('unassigned')) {<a class="btn primary" [routerLink]="[]" [queryParams]="{ view: 'unassigned' }">{{ plural(count('unassigned'), 'case') }} with nobody yet</a>}
      </div>
    } @else {
      <div class="sheet dq hide-phone">
        <table class="dt" [attr.aria-label]="label()">
          <colgroup>@if (mayChange()) {<col class="dq-kc" />}<col class="dq-kp" /><col /><col class="dq-kw" /><col class="dq-ks" />@if (owned()) {<col class="dq-ko" />}<col class="dq-kt" /></colgroup>
          <thead>
            <tr>
              @if (mayChange()) {<th class="c-check"><input type="checkbox" aria-label="Select every case shown" [checked]="selected().size === rows().length" [class.mixed]="selected().size > 0 && selected().size < rows().length" (change)="tickAll()" /></th>}
              <th class="dq-p" [title]="t('desk.priority', 'Priority')"><app-i m="high" [s]="16" /><span class="sr-only">{{ t('desk.priority', 'Priority') }}</span></th><th>Subject</th><th>Customer</th><th>Status</th>
              @if (owned()) {<th>Owner</th>}
              <th class="r">{{ current() === 'solved' ? 'Solved' : t('desk.time_left', 'Time left') }}</th>
            </tr>
          </thead>
          @for (b of bands(); track b.key) {
            <tbody>
              @if (b.label) {
                <tr class="dq-band">
                  <th [attr.colspan]="mayChange() ? 2 : 1"></th>
                  <th [attr.colspan]="owned() ? 5 : 4" scope="rowgroup"><span class="dq-bl">{{ b.label }}<app-count [n]="b.rows.length" [tone]="b.tone" /></span></th>
                </tr>
              }
              @for (r of b.rows; track r['id']) {
                <tr [class.sel]="selected().has(r['id'])" [class.here]="r === ordered()[at()]" [class.live]="live().has(r['id'])" [class.urgent]="r['priority'] === 'Urgent'" [attr.aria-current]="r === ordered()[at()] ? 'true' : null" (click)="open(r, $event)">
                  @if (mayChange()) {<td class="c-check"><input type="checkbox" [attr.aria-label]="'Select ' + r['subject']" [checked]="selected().has(r['id'])" (click)="$event.stopPropagation()" (change)="tick(r['id'])" /></td>}
                  <td class="dq-p"><app-priority [level]="r['priority'] ?? 'Normal'" /></td>
                  <td class="dq-s">
                    <span class="dq-1">
                      <a class="name" [class.waits]="waits(r)" [routerLink]="['/o', 'case', r['id']]" [queryParams]="{ view: current() }">
                        @if (waits(r)) {<i class="dq-dot" role="img" [attr.aria-label]="t('desk.waits', 'The customer wrote last')" [title]="t('desk.waits', 'The customer wrote last')"></i>}
                        <span>{{ r['subject'] || 'No subject' }}</span>
                      </a>
                      <span class="meta">{{ called(r['number']) }}</span>
                      @if (skillsOf(r); as k) {<app-skill class="dq-sk" [title]="k.all">{{ k.shown }}</app-skill>}
                    </span>
                    <ng-container *ngTemplateOutlet="saidLine; context: { $implicit: r }" />
                  </td>
                  <td class="dq-c"><span class="dq-1">{{ customer(r) }}</span>@if (customer(r) !== r['account_id.name'] && r['account_id.name']) {<span class="dq-2 meta">{{ r['account_id.name'] }}</span>}</td>
                  <td class="dq-st"><app-status [tone]="api.tone(r['stage_id'])">{{ r['stage_id.name'] }}</app-status>@if (fix(r); as said) {<span class="dq-2 meta" [class.dq-fix]="r['fix'] === 'out'">{{ said }}</span>}</td>
                  @if (owned()) {
                    <td class="dq-o">
                      @if (r['_may']?.change) {
                        <button type="button" class="dq-own" #ob aria-haspopup="menu" [attr.aria-label]="'Owner: ' + ownerName(r) + '. Assign'" (click)="$event.stopPropagation(); assign(r, ob)"><app-face [name]="r['owner_id.name'] ?? r['owner_team_id.name']" size="sm" [team]="!r['owner_id.name'] && !!r['owner_team_id.name']" /><span>{{ ownerName(r) }}</span></button>
                        @if (takeable(r)) {<button type="button" class="btn sm dq-take" (click)="$event.stopPropagation(); take([r])">{{ t('case.take', 'Take') }}</button>}
                      } @else {
                        <span class="dq-own"><app-face [name]="r['owner_id.name'] ?? r['owner_team_id.name']" size="sm" [team]="!r['owner_id.name'] && !!r['owner_team_id.name']" /><span>{{ ownerName(r) }}</span></span>
                      }
                      @if (r['waits']; as w) {<span class="dq-2 dq-waits" [title]="waitsSaid(w)">{{ waitsSaid(w) }}</span>}
                    </td>
                  }
                  <td class="dq-tl r">
                    @if (current() === 'solved') {
                      <span class="dq-1 dq-when">{{ when(r['solved_at']) }}</span>
                      @if (r['satisfaction']; as rated) {<app-rated [bad]="rated === 'Bad'">{{ rated === 'Bad' ? t('case.bad', 'Bad') : t('case.good', 'Good') }}</app-rated>}
                    } @else if (left(r); as c) {
                      @if (c.late) {<app-late [title]="c.about">{{ c.words }}</app-late>} @else if (c.held) {<app-held [title]="c.about">{{ c.paused ?? c.words }}</app-held>} @else {<app-clock [p]="c.p" [soon]="c.soon" [title]="c.about">{{ c.words }}</app-clock>}
                    }
                  </td>
                </tr>
              }
            </tbody>
          }
        </table>
        @if (next()) {<button type="button" class="dq-more" [disabled]="paging()" (click)="more()">Show more</button>}
      </div>
      <ul class="dq-rows only-phone" [attr.aria-label]="label()">
        @for (b of bands(); track b.key) {
          @if (b.label) {<li class="dq-bandp"><span class="dq-bl">{{ b.label }}<app-count [n]="b.rows.length" [tone]="b.tone" /></span></li>}
          @for (r of b.rows; track r['id']) {
            <li class="dq-case" [class.live]="live().has(r['id'])" [class.urgent]="r['priority'] === 'Urgent'">
              <a [routerLink]="['/o', 'case', r['id']]" [queryParams]="{ view: current() }">
                <span class="dq-l1" [class.waits]="waits(r)"><app-priority [level]="r['priority'] ?? 'Normal'" />@if (waits(r)) {<i class="dq-dot" role="img" [attr.aria-label]="t('desk.waits', 'The customer wrote last')"></i>}<b>{{ r['subject'] || 'No subject' }}</b>
                  @if (current() === 'solved') {@if (r['satisfaction']; as rated) {<app-rated [bad]="rated === 'Bad'">{{ rated === 'Bad' ? t('case.bad', 'Bad') : t('case.good', 'Good') }}</app-rated>}} @else if (left(r); as c) {@if (c.late) {<app-late>{{ c.words }}</app-late>} @else if (c.held) {<app-held>{{ c.words }}</app-held>} @else {<app-clock [p]="c.p" [soon]="c.soon">{{ c.words }}</app-clock>}}
                </span>
                <ng-container *ngTemplateOutlet="saidLine; context: { $implicit: r }" />
                <span class="dq-l3"><span>{{ [customer(r), customer(r) !== r['account_id.name'] ? r['account_id.name'] : ''].filter(truthy).join(' · ') || called(r['number']) }}</span>
                  @if (fix(r); as said) {<span class="meta" [class.dq-fix]="r['fix'] === 'out'">{{ said }}</span>}
                  @if (r['waits']; as w) {<span class="dq-waits">{{ waitsSaid(w) }}</span>} @else if (skillsOf(r); as k) {<app-skill class="dq-sk">{{ k.shown }}</app-skill>}
                  @if (owned() && !takeable(r)) {<span class="dq-who"><app-face [name]="r['owner_id.name'] ?? r['owner_team_id.name']" size="sm" [team]="!r['owner_id.name'] && !!r['owner_team_id.name']" />{{ first(ownerName(r)) }}</span>}
                  <app-status [tone]="api.tone(r['stage_id'])">{{ r['stage_id.name'] }}</app-status>
                </span>
              </a>
              @if (r['_may']?.change && takeable(r)) {<button type="button" class="btn sm" (click)="take([r])">{{ t('case.take', 'Take') }}</button>}
            </li>
          }
        }
        @if (next()) {<li><button type="button" class="dq-more" [disabled]="paging()" (click)="more()">Show more</button></li>}
      </ul>
      <!-- A view that ends says so, and what it holds. -->
      @if (!next()) {<p class="dq-end"><app-i m="done" [s]="14" [b]="true" />{{ ends()[current()] }}</p>}
      <!-- What the marks say, once, at the foot: nothing on a row is told only by a hover. -->
      <p class="dq-key" [attr.aria-label]="t('desk.marks', 'What the marks mean')">
        <!-- An urgent row's dark edge is drawn beside its tile: shown, not named. -->
        <span><i class="dq-edge"></i><app-priority level="Urgent" />{{ t('desk.key_urgent_level', 'Urgent') }}</span>
        <span><app-priority level="High" />{{ t('desk.key_high', 'High') }}</span>
        <span><app-priority level="Low" />{{ t('desk.key_low', 'Low') }}</span>
        @if (current() !== 'solved') {
          <span><i class="dq-dot"></i>{{ t('desk.waits', 'The customer wrote last') }}</span>
          <span><app-clock [p]="70">{{ t('desk.key_time_counted', 'Time left on the promise, in the hours it counts') }}</app-clock></span>
          <span><app-clock [p]="30" [soon]="true">{{ t('desk.key_soon', '{n, plural, one {Due within # hour} other {Due within # hours}}', { n: soon / 60 }) }}</app-clock></span>
          <span><app-held>{{ t('desk.key_paused_as', 'Paused: {statuses}', { statuses: paused() }) }}</app-held></span>
        }
      </p>
    }
    <!-- The last thing said, by whose face: the customer's, or the colleague's who answered. -->
    <ng-template #saidLine let-r>
      @if (r['said']) {<span class="dq-said" [title]="saidBy(r)"><app-face [name]="r['said_by'] ?? customer(r)" size="sm" /><span>{{ r['said'] }}</span><time>{{ since(r['said_at']) }}</time></span>}
    </ng-template>

    @if (selected().size; as n) {
      <div class="bulk" role="toolbar" [attr.aria-label]="n + ' selected'">
        <span class="n">{{ n }}</span><span class="sum">selected</span>
        @if (!api.cat()?.alone) {
          <button type="button" (click)="take(picked())"><app-i m="owner" [s]="18" />Take</button>
          <button type="button" #ba aria-haspopup="menu" (click)="assign(undefined, ba)"><app-i m="assign" [s]="18" />Assign</button>
        }
        <button type="button" #bs aria-haspopup="menu" (click)="statusPop.toggle(bs)"><app-i m="done" [s]="18" />Status</button>
        <button type="button" #bp aria-haspopup="menu" (click)="priorityPop.toggle(bp)"><app-i m="high" [s]="18" />Priority</button>
        <button type="button" #bm aria-haspopup="dialog" (click)="openMacros(bm)"><app-i m="saved" [s]="18" />{{ t('desk.saved_reply', 'Saved reply') }}</button>
        @if (n === 2) {<button type="button" (click)="merging.set(true)"><app-i m="merge" [s]="18" />Merge</button>}
        <span class="sep"></span>
        <button type="button" class="x" aria-label="Clear the selection" (click)="selected.set(empty)"><app-i m="close" [s]="18" /></button>
      </div>
    }
    <app-pop #statusPop role="menu" label="Set the status">
      @for (st of statuses(); track st.id) {<button type="button" role="menuitem" (click)="setStatus(picked(), st.category)"><app-status [tone]="api.tone(st.id)">{{ st.name }}</app-status></button>}
    </app-pop>
    <app-pop #priorityPop role="menu" label="Set the priority">
      @for (p of priorities(); track p.value) {<button type="button" role="menuitem" (click)="change(picked(), { priority: p.value })"><app-priority [level]="p.value" />{{ p.label }}</button>}
    </app-pop>
    <!-- A saved reply sent on every case ticked: each with its own words filled in, after saying what it will do. -->
    <app-pop #macroPop look="pop dq-macros" [label]="t('desk.saved_reply', 'Saved reply')">
      @if (macroPop.open()) {
        @if (sending(); as m) {
          <div class="dq-mc">
            <p><b>{{ t('desk.reply_many', '{n, plural, one {Reply to # customer with {name}} other {Reply to # customers with {name}}}', { n: picked().length, name: quote(m.name) }) }}</b></p>
            @if (sets(api, m, teamNames()); as s) {<p class="meta">{{ t('desk.and_sets', 'and on each case, set {what}', { what: s }) }}</p>}
            <div class="pop-f"><button type="button" class="btn quiet sm" (click)="sending.set(undefined)">{{ t('common.back', 'Back') }}</button><button type="button" class="btn primary sm" [disabled]="busy()" (click)="sendMany(m)">{{ t('desk.send_all', 'Send') }}</button></div>
          </div>
        } @else {
          <div class="dk-list">
            @for (m of macros(); track m.id) {
              <button type="button" class="dq-mo" (click)="sending.set(m)"><b>{{ m.name }}</b><span class="meta">@if (sets(api, m, teamNames()); as s) {{{ t('saved.shared_sets', '{whose} · sets {what}', { whose: shared(api, m, teamNames()), what: s }) }}} @else {{{ shared(api, m, teamNames()) }}}</span></button>
            } @empty {<p class="meta">{{ macros() ? t('desk.no_saved', 'No saved reply yet') : '' }}</p>}
          </div>
        }
      }
    </app-pop>
    <app-pop #teamPop role="menu" look="cmenu dq-teams" [label]="t('desk.whose_queue', 'Whose queue')">
      @for (tm of teamList(); track tm.id; let i = $index) {
        @if (i === 1 || (i > 1 && !tm.mine && teamList()[i - 1].mine)) {<hr />}
        <button type="button" role="menuitemradio" [attr.aria-checked]="tm.id === team()" (click)="pickTeam(tm.id)">
          @if (tm.id) {<app-face [name]="tm.name" size="sm" [team]="true" />} @else {<app-i m="people" [s]="18" />}
          <span class="grow">{{ tm.id ? tm.name : t('desk.all_teams', 'All teams') }}</span><app-count [n]="tm.open" [title]="t('desk.team_open', '{n, plural, one {# open case} other {# open cases}}', { n: tm.open })" />
          @if (tm.id === team()) {<app-i m="done" [s]="16" [b]="true" />}
        </button>
      } @empty {<p class="meta">{{ t('common.loading', 'Loading') }}</p>}
    </app-pop>
    <app-pop #assignPop role="menu" label="Assign">
      <button type="button" role="menuitem" (click)="take(assigning())"><app-face [name]="api.me()?.name" size="sm" />Me</button>
      @if (teams().length) {<hr />}
      @for (tm of teams(); track tm['id']) {<button type="button" role="menuitem" (click)="change(assigning(), { owner_team_id: tm['id'], owner_id: null })"><app-face [name]="tm['name']" size="sm" [team]="true" />{{ tm['name'] }}</button>}
      @if (readers().length) {<hr />}
      @for (p of readers(); track p.id) {@if (p.id !== api.me()?.id) {<button type="button" role="menuitem" (click)="change(assigning(), { owner_id: p.id })"><app-face [name]="p.name" size="sm" />{{ p.name }}</button>}}
    </app-pop>
    @if (merging()) {<app-merge [from]="picked()[0]" [into]="picked()[1]" (closed)="merging.set(false)" (merged)="merging.set(false); selected.set(empty); load()" />}
    }
  `,
})
export class Desk {
  readonly view = input<string>();
  protected readonly api = inject(Api);
  private readonly records = inject(RecordApi);
  private readonly lists = inject(ListApi);
  protected readonly shell = inject(Shell);
  private readonly desk = inject(Support);
  private readonly router = inject(Router);
  private readonly toasts = inject(Toasts);
  private readonly assignPop = viewChild.required<Pop>('assignPop');
  private readonly teamPop = viewChild.required<Pop>('teamPop');
  private readonly macroPop = viewChild.required<Pop>('macroPop');
  protected readonly sets = sets;
  protected readonly shared = shared;
  protected readonly quote = quote;
  protected readonly macros = signal<Macro[] | undefined>(undefined);
  /** The saved reply picked for the ticked cases, waiting for Send. */
  protected readonly sending = signal<Macro | undefined>(undefined);
  protected readonly teamNames = computed(() => new Map(this.teams().map(x => [x['id'] as number, x['name'] as string])));
  private readonly keysPop = viewChild(Keys);
  protected readonly called = called;
  protected readonly when = when;
  protected readonly plural = plural;
  protected readonly empties = empty;
  protected readonly truthy = (v: unknown) => !!v;
  protected readonly empty = new Set<number>();
  protected readonly t = t;
  protected readonly soon = soon;
  protected readonly since = since;
  protected readonly first = first;
  /** The keys, with as many numbers as there are views to switch between. */
  protected readonly keys = computed<KeyRow[]>(() => [['J', 'Next row'], ['K', 'Previous row'], ['↵', 'Open it'], ['⇧ ↵', 'Open the first: Next case'], ['R', 'Open it and reply'], ['N', 'Open it and write a note'], ['T', 'Take it'], ['X', 'Select it'],
    ['', 'Submit as'], ['⌃ ⌥ O', 'Open'], ['⌃ ⌥ P', 'Pending'], ['⌃ ⌥ H', 'On hold'], ['⌃ ⌥ S', 'Solved'], [`1 – ${this.tabs().length}`, 'Switch view']]);
  /** What each view holds, said where it ends. */
  protected readonly ends = computed<Record<string, string>>(() => ({
    mine: t('desk.end_mine', 'All caught up after these'), unassigned: t('desk.end_unassigned', 'Every other case has someone'), open: t('desk.end_open', 'No other case is open'),
    skills: t('desk.end_skills', 'Every other case needs a skill you don’t hold, or has someone'),
    breaching: t('desk.end_breaching', 'Nothing else is late, or within four hours of it'), solved: t('desk.end_solved', 'Solved in the last 7 days'),
    fixed: t('desk.end_fixed', 'No other open case has its fix out'),
  }));

  protected readonly views = signal<CaseView[]>([]);
  /** Every team's open cases, then each team that holds cases, the person's own first. */
  protected readonly teamList = signal<CaseTeam[]>([]);
  protected readonly team = this.desk.team;
  /** The switch is there where any team holds cases, and more than one person uses the CRM. */
  protected readonly switches = computed(() => !this.api.cat()?.alone && (this.teamList().length > 1 || !!this.team()));
  protected readonly teamLabel = computed(() => (this.team() ? (this.teamList().find(x => x.id === this.team())?.name ?? this.teams().find(x => x['id'] === this.team())?.['name'] ?? '') : t('desk.all_teams', 'All teams')));
  /** Each skill's name, by its id: what a row's chip and a case's wait say. */
  private readonly skillNames = signal(new Map<number, string>());
  protected readonly rows = signal<Rec[]>([]);
  protected readonly next = signal('');
  protected readonly state = signal<'loading' | 'ready' | 'failed'>('loading');
  protected readonly problem = signal('');
  protected readonly paging = signal(false);
  protected readonly busy = signal(false);
  protected readonly selected = signal(new Set<number>());
  /** The row the keys act on: ringed whole. */
  protected readonly at = signal(0);
  protected readonly live = signal(new Set<number>());
  protected readonly held = signal<Held[]>([]);
  protected readonly merging = signal(false);
  protected readonly teams = signal<Rec[]>([]);
  protected readonly readers = signal<Reader[]>([]);
  protected readonly assigning = signal<Rec[]>([]);
  private readonly minute = signal(0);
  private loads = 0;

  protected readonly o = computed(() => this.api.object('case'));
  /** The list views of cases someone saved: each a tab, after the queue's own. */
  protected readonly ownViews = computed(() => (this.o()?.views ?? []).filter(v => !v.is_standard && (v.is_mine || v.layout === 'table')));
  protected readonly mayChange = computed(() => !!this.o()?.may.change);
  /** One person has no Mine and no Unassigned: every case is theirs. */
  protected readonly shown = computed(() => (this.views().length ? this.views() : placeholder.filter(v => v.name !== 'skills' || (this.api.browser && localStorage.getItem('crm.desk.skills') === '1'))).filter(v => !this.api.cat()?.alone || !['mine', 'unassigned', 'skills'].includes(v.name)));
  protected readonly current = computed(() => {
    const asked = this.view() ?? (this.api.browser ? localStorage.getItem('crm.desk') : null) ?? '';
    return asked === 'held' || this.shown().some(v => v.name === asked) ? asked : (this.shown()[0]?.name ?? 'open');
  });
  /** What support has to say to the customer: the fix is out, or none is coming. */
  protected fix(r: Rec) { return ['out', 'dropped'].includes(r['fix']) ? t('desk.fix', '{how, select, out {Fix is out} other {No fix coming}}', { how: r['fix'] }) : ''; }
  protected readonly label = computed(() => this.views().find(v => v.name === this.current())?.label ?? 'Cases');
  /** A view of cases to work through: every one but what is already solved. */
  protected readonly workable = computed(() => !['solved', 'held'].includes(this.current()));
  /** Whose each case is: not said where one person uses the CRM, nor on Mine, where every row is yours. */
  protected readonly owned = computed(() => !this.api.cat()?.alone && this.current() !== 'mine');
  protected readonly picked = computed(() => this.ordered().filter(r => this.selected().has(r['id'])));
  /** Held mail has its tab while any waits; before that is known, where any waited the last time. */
  protected readonly heldTab = computed(() => this.held().length > 0 || this.current() === 'held' || (!this.views().length && this.api.browser && localStorage.getItem('crm.desk.held') === '1'));
  /** The views a number key switches to, Held mail last. */
  private readonly tabs = computed(() => [...this.shown().map(v => v.name), ...(this.heldTab() ? ['held'] : [])]);
  /**
   * The cases in bands by their clocks: late, due in the next four hours, later, those under no
   * promise, and last those whose clocks are stopped while someone is waited on. What was solved
   * is one run, newest first.
   */
  /** The statuses whose cases wait, their clocks stopped, by the names an agent picks them by when sending: one name where it is chosen and where it is read. */
  protected readonly paused = computed(() => {
    const [a, b] = (this.api.pipeline('case')?.stages ?? []).filter(st => st.is_active && ['pending', 'on_hold'].includes(st.category)).map(st => st.name);
    return b ? t('desk.band_paused', '{a} and {b}', { a, b }) : a ?? '';
  });
  protected readonly bands = computed<Band[]>(() => {
    this.minute();
    const rows = this.rows();
    if (this.current() === 'solved') return [{ key: 'all', label: '', tone: '', rows }];
    const all: Band[] = [
      { key: 'late', label: t('desk.band_late', 'Late'), tone: 'over', rows: [] }, { key: 'soon', label: t('desk.band_soon', 'Next 4 hours'), tone: 'soon', rows: [] },
      { key: 'later', label: t('desk.band_later', 'Later'), tone: '', rows: [] }, { key: 'open', label: t('desk.band_none', 'No time promised'), tone: '', rows: [] },
      { key: 'waiting', label: this.paused(), tone: '', rows: [] },
    ];
    for (const r of rows) {
      const c = this.left(r), paused = ['pending', 'on_hold'].includes(this.api.stage(r['stage_id'])?.category ?? '');
      all.find(b => b.key === (!c ? (paused ? 'waiting' : 'open') : c.held ? 'waiting' : c.late ? 'late' : c.soon ? 'soon' : 'later'))!.rows.push(r);
    }
    return all.filter(b => b.rows.length);
  });
  /** The cases in the order they stand on the screen: what the keys walk, and Next case opens the first of. */
  protected readonly ordered = computed(() => this.bands().flatMap(b => b.rows));
  protected readonly statuses = computed(() => ['open', 'pending', 'on_hold', 'solved'].flatMap(c => (this.api.pipeline('case')?.stages ?? []).filter(s => s.is_active && s.category === c).slice(0, 1)));
  protected readonly priorities = computed(() => (this.api.field('case', 'priority')?.values ?? []).filter(v => v.is_active));

  constructor() {
    this.desk.fresh();
    effect(() => {
      const view = this.current();
      this.team();
      if (!this.o()) return;
      untracked(() => {
        if (view !== 'held') localStorage.setItem('crm.desk', view);
        // On a phone the tabs scroll: the one chosen is kept whole, clear of the fades.
        requestAnimationFrame(() => document.querySelector('.dq-bar .views a.on')?.scrollIntoView({ inline: 'center', block: 'nearest' }));
        this.rows.set([]); this.selected.set(this.empty); this.at.set(0); this.state.set('loading');
        this.load();
      });
    });
    const reread = again(() => this.load(true));
    const stop = this.api.onChange((object, id) => {
      if (object !== '*' && object !== 'case') return;
      if (id) this.live.update(s => new Set(s).add(id));
      reread();
    });
    // What a promise that counts open hours only has left is the server's to know: read again each minute while one runs here.
    const tick = setInterval(() => {
      this.minute.update(n => n + 1);
      if (this.rows().some(r => r['clock_in_hours'] && r['sla_due_at'])) reread();
    }, 60_000);
    effect(onCleanup => onCleanup(() => { stop(); clearInterval(tick); }));
  }

  protected count(view: string) { return this.views().find(v => v.name === view)?.count ?? 0; }
  protected cause(h: Held) { return causes[h.cause]; }
  /** Who a case is from: its contact, the name its form or mail gave, or else its account. */
  protected customer(r: Rec) { return (r['contact_id.name'] ?? r['supplied_name'] ?? r['account_id.name'] ?? '') as string; }
  /** Whose words the last ones are, and from when. */
  protected saidBy(r: Rec) { return t('desk.said_by', '{name}, {when}', { name: r['said_by'] ?? this.customer(r), when: since(r['said_at']) }); }
  protected tickAll() { this.selected.set(this.selected().size === this.rows().length ? this.empty : new Set(this.rows().map(r => r['id']))); }
  /** The customer spoke last, on a case still to be answered: by whose the last words are, never by their times, which can be one second. */
  protected waits(r: Rec) { return ['new', 'open'].includes(this.api.stage(r['stage_id'])?.category ?? '') && r['said_by'] == null; }
  protected ownerName(r: Rec) { return (r['owner_id.name'] ?? r['owner_team_id.name'] ?? 'Nobody yet') as string; }
  protected takeable(r: Rec) { return !this.api.cat()?.alone && r['owner_id'] == null && !this.api.closed('case', r); }
  /**
   * The case's first promise as the clock draws it: what it has left in the time it counts, running or stopped, as the case
   * says it, so a row never reads one figure and the case another. Stopped, the computer's row says so in words; a phone's has
   * the mark and its band. When it runs out by the wall, to plan by, is its title, its band and its amber.
   */
  protected left(r: Rec) {
    this.minute();
    const due = r['sla_due_at'] as string | null, held = r['clock_left'] as number | undefined, hours = !!r['clock_in_hours'];
    if (this.api.closed('case', r)) return undefined;
    const metric = r['clock_metric'] ?? '';
    if (!due) return held == null ? undefined : { late: held <= 0, held: true, soon: false, minutes: held, p: 0, words: promised(metric, held <= 0 ? 'late' : 'stopped', counted(Math.abs(held), hours)), paused: held > 0 ? t('case.left_paused', '{metric, select, resolution {Solve} other {Reply}}: {span} left · paused', { metric, span: counted(held, hours) }) : undefined, about: t('desk.stopped', 'Stopped while the customer is asked something') };
    const left = (Date.parse(due) - Date.now()) / 60_000, late = ranOut(held!, left);
    return { late, held: false, soon: !late && left <= soon, minutes: left, p: ringOf(held!, r['clock_minutes']), words: late ? promised(metric, 'late', counted(Math.max(1, -held!), hours)) : promised(metric, 'running', hours ? counted(held!, true) : span(left), hours), about: t('desk.due', 'Promised by {when}', { when: when(due) }) };
  }

  protected async load(quiet = false) {
    const mine = ++this.loads, view = this.current(), handing = this.desk.handing(), me = this.api.me()?.id;
    try {
      const [views, held, page] = await Promise.all([this.desk.views(), this.o()?.may.create ? this.desk.held().catch(() => []) : [], view === 'held' ? undefined : this.desk.queue(view, '', Math.max(50, quiet ? this.rows().length : 0))]);
      if (mine !== this.loads) return;
      // A case handed over a moment ago, its toast still holding the change back, has already left Mine: its count and its row
      // say so. Only where the server still has it as the person's, so a hand-over it has taken meanwhile is not taken twice.
      const away = handing.filter(h => h.was === me && h.values['owner_id'] !== me && page?.records.some(r => r['id'] === h.id && r['owner_id'] === me));
      this.views.set(views.map(v => (v.name === 'mine' ? { ...v, count: Math.max(0, v.count - away.length) } : v))); this.held.set(held);
      localStorage.setItem('crm.desk.held', held.length ? '1' : '');
      localStorage.setItem('crm.desk.skills', views.some(v => v.name === 'skills') ? '1' : '');
      if (page) {
        page.records = page.records.flatMap(r => {
          const h = handing.find(x => x.id === r['id']);
          return !h ? [r] : view === 'mine' && away.includes(h) ? [] : [{ ...r, ...h.values }];
        });
        this.rows.set(page.records); this.next.set(page.next ?? '');
        this.at.update(n => Math.max(0, Math.min(n, page.records.length - 1)));
        this.selected.update(s => new Set([...s].filter(id => page.records.some(r => r['id'] === id))));
      }
      this.state.set('ready');
      setTimeout(() => this.live.set(new Set()), 1300);
      if (!this.teams().length && !this.api.cat()?.alone) this.teams.set((await this.api.list('team', { fields: ['name'], limit: 200 })).records);
      if (!this.teamList().length && !this.api.cat()?.alone) this.teamList.set(await this.desk.teams());
      // A team that no longer holds cases is no queue: every team's stands instead.
      if (this.team() && this.teamList().length && !this.teamList().some(x => x.id === this.team())) await this.desk.choose(0);
      if (!this.skillNames().size && page?.records.some(r => r['skills']?.length)) this.skillNames.set(new Map((await this.desk.skills()).flatMap(k => k.skills.map(x => [x.id, x.name] as [number, string]))));
    } catch (e) {
      if (mine !== this.loads || quiet) return;
      this.problem.set(failed(e));
      this.state.set('failed');
    }
  }

  protected async more() {
    const view = this.current(), mine = this.loads;
    this.paging.set(true);
    try {
      const page = await this.desk.queue(view, this.next());
      if (view !== this.current() || mine !== this.loads) return;
      this.rows.update(all => [...all, ...page.records.filter(r => !all.some(x => x['id'] === r['id']))]);
      this.next.set(page.next ?? '');
    } finally {
      this.paging.set(false);
    }
  }

  protected open(r: Rec, e?: MouseEvent, write?: 'reply' | 'note') {
    if (e && (e.target as HTMLElement).closest('a, button, input')) return;
    this.router.navigate(['/o', 'case', r['id']], { queryParams: { view: this.current(), ...(write ? { write } : {}) } });
  }
  protected tick(id: number) {
    this.selected.update(s => {
      const out = new Set(s);
      out.has(id) ? out.delete(id) : out.add(id);
      return out;
    });
  }

  // ---- Acts on a row, or on every row ticked: each is the server's to allow.
  protected async assign(r: Rec | undefined, from: HTMLElement) {
    this.assigning.set(r ? [r] : this.picked());
    this.readers.set([]);
    this.assignPop().toggle(from);
    const first = this.assigning()[0];
    if (first) this.readers.set(await this.records.readers('case', first['id']));
  }
  /** The case last taken from a view it then leaves: that view says where it went. */
  protected readonly took = signal<{ kase: Rec; view: string } | undefined>(undefined);
  /**
   * Taken, each made the person's at once, with Undo in the toast. Someone who took one a moment sooner is named, and that
   * case stays theirs.
   */
  protected async take(rows: Rec[]) {
    const me = this.api.me()!.id, mine = rows.filter(r => r['owner_id'] !== me), got: Rec[] = [];
    let lost = '';
    for (const r of mine) {
      try {
        await this.records.take('case', r['id']);
        got.push(r);
      } catch (e) {
        lost ||= refusal(e).lines.map(l => l.text).join(' ');
      }
    }
    this.selected.set(this.empty);
    if (lost) this.toasts.show(lost);
    else if (got.length) this.toasts.show(got.length === 1 ? t('desk.took_one', 'You took {number}', { number: called(got[0]['number']) }) : t('desk.took_many', '{n, plural, one {You took # case} other {You took # cases}}', { n: got.length }), { undo: () => this.change(got, { owner_id: me }, true) });
    // Said only in the view it left, and only where that is not Mine, where it now stands.
    this.took.set(got.length === 1 && this.current() !== 'mine' ? { kase: got[0], view: this.current() } : undefined);
    await this.load(true);
  }
  protected async openTeams(from: HTMLElement) {
    this.teamPop().toggle(from);
    this.teamList.set(await this.desk.teams());
  }
  protected async pickTeam(id: number) {
    this.teamPop().close(false);
    if (id === this.team()) return;
    try {
      await this.desk.choose(id);
    } catch (e) {
      this.toasts.show(refusal(e).lines.map(l => l.text).join(' '));
    }
  }
  /** A row's skills, briefly: the first and how many more; all of them in its title. */
  protected skillsOf(r: Rec) {
    const names = ((r['skills'] ?? []) as number[]).map(id => this.skillNames().get(id)).filter((n): n is string => !!n);
    return names.length ? { shown: names.length > 1 ? t('desk.skill_and_more', '{skill} +{n}', { skill: names[0], n: names.length - 1 }) : names[0], all: list(names) } : undefined;
  }
  protected waitsSaid(w: Waits) { return waited(w, this.skillNames()); }
  protected async change(rows: Rec[], values: Rec, undoing = false) {
    if (!rows.length) return;
    try {
      // Given to someone else, a case may leave the agent's sight: each is asked for by itself, and answers that it was done.
      if ('owner_id' in values || 'owner_team_id' in values) for (const r of rows) await this.desk.submit(r['id'], { values: undoing ? { owner_id: r['owner_id'] ?? null, owner_team_id: r['owner_team_id'] ?? null } : values });
      else if (undoing) for (const r of rows) await this.api.change('case', r['id'], Object.fromEntries(Object.keys(values).map(k => [k, r[k] ?? null])), values);
      else await this.lists.bulk('case', rows.map(r => r['id']), { values });
      this.selected.set(this.empty);
      // Many at once can be taken back, each case to what it was.
      if (!undoing && rows.length > 1) this.toasts.show(t('desk.changed', '{n, plural, one {# case} other {# cases}} changed', { n: rows.length }), { undo: () => this.change(rows, values, true) });
      await this.load(true);
    } catch (e) {
      this.toasts.show(refusal(e).lines.map(l => l.text).join(' '));
    }
  }
  protected async setStatus(rows: Rec[], status: string, undoing = false) {
    if (!rows.length) return;
    try {
      for (const r of rows) await this.desk.submit(r['id'], { status: undoing ? String(r['stage_id']) : status });
      const name = this.statuses().find(s => s.category === status)?.name ?? '';
      // A status set on many at once can be taken back: each case goes back to the status it had.
      if (!undoing) this.toasts.show(rows.length === 1 ? t('desk.is_now', '{number} is {status}', { number: called(rows[0]['number']), status: name }) : t('desk.set_to', '{n, plural, one {# case} other {# cases}} set to {status}', { n: rows.length, status: name }), { undo: () => this.setStatus(rows, status, true) });
      this.selected.set(this.empty);
    } catch (e) {
      this.toasts.show(refusal(e).lines.map(l => l.text).join(' '));
    }
    await this.load(true);
  }
  protected async openMacros(from: HTMLElement) {
    this.sending.set(undefined);
    this.macroPop().toggle(from);
    if (!this.macros()) this.macros.set(await this.desk.macros());
  }
  /** One saved reply on every case ticked: its words filled in for each customer, what it sets, and a case nobody had taken. */
  protected async sendMany(m: Macro) {
    const rows = this.picked(), me = this.api.me()!.id;
    this.busy.set(true);
    try {
      for (const r of rows) {
        const said = await this.desk.applied(r['id'], m.id);
        await this.desk.submit(r['id'], { kind: said.text ? 'reply' : '', body: said.text, macro_id: m.id, values: r['owner_id'] == null && !this.api.cat()?.alone ? { owner_id: me } : undefined });
      }
      this.toasts.show(t('desk.sent_many', '{n, plural, one {Sent {name} on # case} other {Sent {name} on # cases}}', { n: rows.length, name: quote(m.name) }));
      this.macroPop().close(false);
      this.selected.set(this.empty);
    } catch (e) {
      this.toasts.show(refusal(e).lines.map(l => l.text).join(' '));
    } finally {
      this.busy.set(false);
      await this.load(true);
    }
  }
  protected async release(h: Held) {
    await this.heldAct(() => this.desk.release(h.id), 'It is a case now');
  }
  protected async discard(h: Held, block: boolean) {
    await this.heldAct(() => this.desk.discard(h.id, block), block ? `Deleted, and ${h.from_address} is blocked` : 'Deleted');
  }
  private async heldAct(what: () => Promise<unknown>, said: string) {
    this.busy.set(true);
    try {
      await what();
      this.toasts.show(said);
    } catch (e) {
      this.toasts.show(refusal(e).lines.map(l => l.text).join(' '));
    } finally {
      this.busy.set(false);
      await this.load(true);
    }
  }

  // ---- The keys.
  protected keyed(e: KeyboardEvent) {
    const rows = this.ordered(), row = rows[this.at()], on = this.picked().length ? this.picked() : row ? [row] : [], as = statusKey(e);
    if (this.current() === 'held' || document.querySelector('dialog[open]')) return;
    if (as) {
      e.preventDefault();
      return void this.setStatus(on.filter(r => r['_may']?.change), as);
    }
    if (typing(e) || e.metaKey || e.ctrlKey || e.altKey) return;
    const views = this.tabs(), does = this.keys().find(k => k[0] === e.key.toUpperCase())?.[1];
    if (does) told(this.toasts, e.key, does);
    switch (e.key) {
      case 'j': case 'ArrowDown': e.preventDefault(); return this.move(1);
      case 'k': case 'ArrowUp': e.preventDefault(); return this.move(-1);
      case 'Enter': e.preventDefault(); return void ((e.shiftKey ? rows[0] : row) && this.open(e.shiftKey ? rows[0] : row));
      case 'o': return void (row && this.open(row));
      case 'r': case 'n': return void (row && this.open(row, undefined, e.key === 'r' ? 'reply' : 'note'));
      case 't': return void (this.mayChange() && this.take(on));
      case 'x': return void (row && this.mayChange() && this.tick(row['id']));
      case '?': return this.keysPop()?.toggle();
      case '1': case '2': case '3': case '4': case '5': case '6': case '7': return void (views[+e.key - 1] && this.router.navigate([], { queryParams: { view: views[+e.key - 1] } }));
    }
  }
  private move(by: number) {
    this.at.update(n => Math.max(0, Math.min(this.ordered().length - 1, n + by)));
    requestAnimationFrame(() => document.querySelector('.dq tr.here')?.scrollIntoView({ block: 'nearest' }));
  }
}
