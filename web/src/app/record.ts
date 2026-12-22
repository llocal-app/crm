import { NgTemplateOutlet } from '@angular/common';
import { again } from './crm/again';
import { Component, ElementRef, ViewEncapsulation, computed, effect, inject, input, resource, signal, untracked, viewChild } from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { Title } from '@angular/platform-browser';
import { Router, RouterLink } from '@angular/router';
import { AccountSummary, Api, Match, Need, Next, Past, Path, Rec, RelatedList, Stage, refusal } from './api';
import { appName } from './app';
import { About, numbered, sentence } from './crm/about';
import { Approvals } from './crm/approvals';
import { Closed, Closing } from './crm/closing';
import { Composer, Kind } from './crm/composer';
import { Convert } from './crm/convert';
import { Dial } from './crm/dial';
import { Dialog, RecordForm } from './crm/form';
import { age, dayTime, daysTo, first, fullDay, instant, lower, num, pct, span, timeOf, until, when } from './crm/format';
import { FreeTimes } from './crm/free';
import { parts, slot, t } from './i18n';
import { InputOf } from './crm/input';
import { Age, Agent, Clock, Face, Glyph, Hidden, Info, Late, Likely, Meaning, Needs, Priority, Score, StageMark, Status, Tile } from './crm/marks';
import { Pop } from './crm/pop';
import { RunFlow } from './crm/run-flow';
import { QuoteAct, QuoteLifeOf } from './crm/quote-life';
import { SameLine } from './crm/same-line';
import { SameMerge } from './crm/same-merge';
import { Shell } from './crm/shell';
import { summary } from './crm/table';
import { Talking, TimelineOf } from './crm/timeline';
import { ValueOf } from './crm/value';
import { Enrolment, HostBooking, MailApi } from './mail-api';
import { SalesApi } from './sales-api';
import { Toasts, quote } from './ui';
import { State } from './crm/state';

interface Step { key: string | number; name: string; state: 'done' | 'now' | 'next'; days?: number; stage?: Stage; value?: string }
/** One button where the next act stands: at the path's end, in the head of a record with no path, in a phone's pinned bar. */
interface Act { key: string; word: string; short?: string; name?: string; glyph?: Meaning; href?: string; link?: (string | number)[]; run?: (from: HTMLElement) => void; filled: boolean; about?: string }

/**
 * A record of any object: where a rep or a support agent spends the day. The head is one
 * card that is the record: its tile, its name, whose it is, the few values that matter each
 * by its mark, and where it has stages its path, with the one filled button at the path's
 * end. Under it, what is next and what happened in the wide column, under one line to write
 * in; beside it what it is, who and what belong to it, each changed where it stands.
 */
@Component({
  selector: 'app-record',
  styleUrl: './crm/record.css',
  encapsulation: ViewEncapsulation.None,
  imports: [State, About, Age, Agent, Approvals, Clock, Closing, Composer, Convert, Dialog, Face, Glyph, Hidden, Info, InputOf, Late, Likely, Needs, NgTemplateOutlet, Pop, Priority, QuoteLifeOf, RecordForm, RouterLink, RunFlow, SameLine, SameMerge, Score, StageMark, Status, Tile, TimelineOf, ValueOf, FreeTimes],
  template: `
    @if (o(); as o) {
      <a class="back" [routerLink]="['/o', o.name]"><crm-i m="back" [s]="14" [b]="true" />{{ o.plural_label }}</a>
      @if (rec(); as r) {
        <section class="card hd" [class.doc]="o.name === 'quote'" [attr.aria-label]="o.label">
          <div class="hd-top">
            <crm-tile [object]="o.name" size="lg" />
            <div class="hd-t">
              <h1>{{ title() }}</h1>
              <div class="hd-sub">
                @if (number(); as n) {<span>{{ n }}</span>}
                @if (quiet(); as w) {<span>{{ w }}</span>}
                @for (l of links(); track l.id) {<a [routerLink]="['/o', l.object, l.id]"><crm-tile [object]="l.object" size="xs" />{{ l.name }}</a>}
                @if (owner(); as ow) {
                  @if (mayChange()) {
                    <button type="button" class="hd-own" [attr.aria-label]="t('record.owner_hand', 'Owner: {name}. Hand over', { name: ow.name })" [title]="t('record.hand_over', 'Hand over')" (click)="startHand()"><crm-face [name]="ow.face" size="sm" [team]="ow.team" />{{ ow.name }}<crm-i m="opens" [s]="12" [b]="true" /></button>
                  } @else {
                    <span class="hd-own"><crm-face [name]="ow.face" size="sm" [team]="ow.team" />{{ ow.name }}</span>
                  }
                }
              </div>
            </div>
            <div class="hd-strip">
              @if (reach().length) {
                <span class="hd-reach">@for (b of reach(); track b.href) {@if (!dialed(b.href)) {@if (writes(b)) {<button type="button" class="rbtn" [attr.aria-label]="b.label" [title]="b.title" (click)="composing.set('mail')"><crm-i [m]="b.glyph" [s]="18" /><span>{{ b.word }}</span></button>} @else {<a class="rbtn" [href]="b.href" [attr.aria-label]="b.label" [title]="b.title"><crm-i [m]="b.glyph" [s]="18" /><span>{{ b.glyph === 'call' && mainLine() ? b.short : b.word }}</span></a>}}}</span>
              }
              @if (heat(); as h) {<button type="button" class="fx heat" #hb aria-haspopup="dialog" [attr.aria-label]="h.label" (click)="whyHeat.toggle(hb)">@if (h.score != null) {<crm-score [n]="h.score" />} @else {<span class="meta">{{ h.why }}</span>}<b>{{ h.word }}</b>@if (h.score != null) {<span class="meta">{{ t('record.scores', 'scores {n, number}', { n: h.score }) }}</span>}</button>}
              @if (sums(); as sm) {
                @if (sm.hidden) {<crm-hidden>{{ t('record.amounts', 'Amounts') }}</crm-hidden>} @else if (sm.open) {<a class="fx" [routerLink]="['/o', 'opportunity']" [queryParams]="sm.query"><crm-tile object="opportunity" size="xs" />{{ api.money(sm.open) }}<span class="meta">{{ t('table.open_sum', 'open') }}</span></a>}
                @if (sm.cases) {<a class="fx" [routerLink]="['/o', 'case']" [queryParams]="sm.query"><crm-tile object="case" size="xs" />@for (p of parts('record.open_cases', '{n, plural, one {{count} open case} other {{count} open cases}}', { n: sm.cases, count: slot('count') }); track $index) {@if (p.slot) {{{ num(sm.cases) }}} @else {<span class="meta">{{ p.text }}</span>}}</a>}
              }
              @if (status(); as st) {
                @if (mayChange()) {
                  <button type="button" class="stbtn" #sb aria-haspopup="menu" [attr.aria-label]="t('record.status_change', 'Status: {name}. Change', { name: st.name })" (click)="statuses.toggle(sb)"><crm-status [tone]="api.tone(st.id)">{{ st.name }}</crm-status><crm-i m="opens" [s]="12" [b]="true" /></button>
                } @else {
                  <crm-status [tone]="api.tone(st.id)">{{ st.name }}</crm-status>
                }
                @if (r['priority'] && r['priority'] !== 'Normal') {<span class="fx"><crm-priority [level]="r['priority']" />{{ r['priority'] }}</span>}
              }
              @if (clock(); as c) {<crm-clock [p]="c.p" [title]="c.label">{{ c.words }}</crm-clock>}
              @if (stale(); as d) {<button type="button" class="fx quietb" #qb aria-haspopup="dialog" [title]="quietWhy()" (click)="whyQuiet.toggle(qb)"><crm-age [stale]="true">{{ t('record.quiet', '{span} quiet', { span: d }) }}</crm-age></button>}
              @if (likely(); as p) {<crm-likely [p]="p.p" [title]="p.why" />}
              @if (day(); as d) {
                @if (d.late && o.name === 'quote') {<span class="fx ql-ran" [title]="d.label"><crm-i m="date" [s]="16" />{{ t('record.quote_expired', 'Expired {day}', { day: fullDay(r['expiration_date']) }) }}</span>} @else if (d.late) {<crm-late [title]="d.label">{{ d.when }}</crm-late>} @else {<span class="fx" [title]="d.label"><crm-i m="date" [s]="16" />@if (o.name === 'quote') {<span class="meta">{{ t('record.good_until', 'Good until') }}</span>}{{ d.when }}@if (d.until) {<span class="meta">{{ d.until }}</span>}@if (d.agent) {<crm-agent [mini]="true" [title]="t('record.by_agent', 'Moved by an agent')" />}</span>}
              }
              @for (f of extra(); track f.name) {
                <span class="fx" [title]="f.label"><crm-value [object]="o.name" [field]="f" [rec]="r" [long]="true" [bare]="true" />@if (api.kind(f) === 'number' || api.kind(f) === 'percent') {<span class="meta">{{ lower(f.label) }}</span>}</span>
              }
              @if (amount(); as a) {
                @if (a.hidden) {<crm-hidden />} @else if (a.lines) {<button type="button" class="hd-amt from" [attr.aria-label]="t('record.amount_from', '{amount}, the total of its products', { amount: a.text })" [title]="t('record.amount_from_title', 'The total of its products')" (click)="toLines()"><crm-i m="product" [s]="16" />{{ a.text }}<span class="meta">{{ t('record.from_products', 'from products') }}</span></button>} @else {<b class="hd-amt" [title]="a.label">{{ a.text }}</b>}
              }
            </div>
            <div class="hd-a">
              @if (!steps().length) {<ng-container *ngTemplateOutlet="actsT; context: { $implicit: acts(), cls: 'btn hide-phone' }" />}
              @if (o.name === 'quote') {<a class="btn hide-phone" [href]="'/api/quotes/' + r['id'] + '/page'" target="_blank" rel="noopener"><crm-i m="export" [s]="18" /><span>{{ t('record.print_quote', 'Print or save as PDF') }}</span></a>}
              @if (mayChange()) {<button type="button" class="btn icon hide-phone" [attr.aria-label]="t('common.edit', 'Edit')" [title]="t('common.edit', 'Edit')" (click)="editing.set(true)"><crm-i m="edit" [s]="18" /></button>} @else {<span class="hd-ro meta hide-phone" [title]="t('record.view_only_why', 'Your role may read this record, not change it.')">{{ t('record.view_only', 'View only') }}</span>}
              <button type="button" class="btn icon" #mb [attr.aria-label]="t('record.more', 'More: Change owner, Clone, Follow, Delete')" aria-haspopup="menu" (click)="menu.toggle(mb)"><crm-i m="more" /></button>
              <crm-pop #menu role="menu" align="right">
                @if (mayChange()) {<button type="button" role="menuitem" class="only-phone" (click)="editing.set(true)"><crm-i m="edit" [s]="18" />{{ t('common.edit', 'Edit') }}</button>}
                @if (mayChange() && s().owner && !api.cat()?.alone) {<button type="button" role="menuitem" (click)="startHand()"><crm-i m="owner" [s]="18" />{{ t('record.change_owner', 'Change owner') }}</button>}
                @if (o.name === 'quote') {
                  <a role="menuitem" class="only-phone" [href]="'/api/quotes/' + r['id'] + '/page'" target="_blank" rel="noopener"><crm-i m="export" [s]="18" />{{ t('record.print_quote', 'Print or save as PDF') }}</a>
                }
                @if (booking()?.may && !over()) {
                  <button type="button" role="menuitem" (click)="moving.set(true)"><crm-i m="event" [s]="18" />{{ t('record.booking_move', 'Move the meeting') }}</button>
                  <button type="button" role="menuitem" (click)="cancelling.set(true)"><crm-i m="remove" [s]="18" />{{ t('record.booking_cancel', 'Cancel the meeting') }}</button>
                }
                @if (booking()?.url; as url) {<a role="menuitem" [href]="url" target="_blank" rel="noopener"><crm-i m="out" [s]="18" />{{ t('record.booking_page', 'Their page for this meeting') }}</a>}
                @if (o.may.create) {<button type="button" role="menuitem" (click)="clone(r)"><crm-i m="copy" [s]="18" />{{ t('record.clone', 'Clone') }}</button>}
                @if (mayChange() && (o.name === 'lead' || o.name === 'contact')) {<a role="menuitem" routerLink="/sequences" [queryParams]="{ people: r['id'] }"><crm-i m="send" [s]="18" />{{ t('record.add_to_sequence', 'Add to a sequence') }}</a>}
                @if (mayChange() && (o.name === 'account' || o.name === 'lead' && !ended())) {<button type="button" role="menuitem" (click)="enrich(r)"><crm-i m="agent" [s]="18" />{{ t('record.enrich', 'Fill in company data with your agent') }}</button>}
                @if (mayChange() && api.field(o.name, 'has_opted_out_of_email'); as f) {
                  <button type="button" role="menuitemcheckbox" class="optm" [attr.aria-checked]="!!r['has_opted_out_of_email']" (click)="optOut(r, f.label)"><crm-i m="blocks" [s]="18" /><span class="grow">{{ f.label }}</span>@if (r['has_opted_out_of_email']) {<crm-i m="done" [s]="16" [b]="true" />}</button>
                }
                @if (mayChange()) {<button type="button" role="menuitem" (click)="runner.show(mb)"><crm-i m="by-hand" [s]="18" />{{ t('flow.run_a_flow', 'Run a flow') }}</button>}
                <button type="button" role="menuitem" (click)="follow()"><crm-i m="follow" [s]="18" />{{ following() ? t('record.unfollow', 'Unfollow') : t('record.follow', 'Follow') }}</button>
                @if (steps().length && mayChange() && !ended()) {<button type="button" role="menuitem" class="only-phone" (click)="startClose(); closer.show(mb)"><crm-i m="blocks" [s]="18" />{{ o.name === 'lead' ? t('record.unqualified', 'Mark unqualified') : t('record.close', 'Close') }}</button>}
                @if (api.admin() && (o.name === 'lead' || o.name === 'contact')) {<hr /><a role="menuitem" routerLink="/setup/erase" [queryParams]="{ object: o.name, id: r['id'] }"><crm-i m="hidden" [s]="18" />Erase for a privacy request</a>}
                @if (r['_may']?.delete && !waits() && owned()) {<button type="button" role="menuitem" (click)="merging.set(true)"><crm-i m="merge" [s]="18" />{{ t('record.merge', 'Merge') }}</button>}
                @if (r['_may']?.delete && !waits()) {<hr /><button type="button" role="menuitem" (click)="deleting.set(true)"><crm-i m="delete" [s]="18" />{{ t('common.delete', 'Delete') }}</button>}
              </crm-pop>
              <crm-run-flow #runner [object]="o.name" [ids]="[r['id']]" />
              <crm-pop #statuses role="menu" align="right">
                @for (st of statusList(); track st.id) {<button type="button" role="menuitem" [class.on]="st.id === status()?.id" (click)="move(st)"><crm-status [tone]="api.tone(st.id)">{{ st.name }}</crm-status></button>}
              </crm-pop>
            </div>
          </div>
          @if (o.name === 'quote') {<crm-quote-life [rec]="r" [may]="mayChange()" [tick]="tick()" (act)="quoteAct.set($event)" (lines)="tab.set('details')" (changed)="load()" />}
          @if (steps().length) {
            <div class="pth-row">
              @if (pipelines() > 1) {<span class="pth-of" title="Pipeline">{{ pipe()?.name }}</span>}
              <div class="pth-col">
                <ol class="pth" [class.closing]="closer.open()" [class.ended]="ended()" [class.won]="won()" [style.--at]="here()" [style.--of]="steps().length + 1" [style.grid-template-columns]="columns()" aria-label="Path" [attr.aria-description]="'Stage ' + at() + ' of ' + (steps().length + 1) + ', ' + stageName()">
                  @for (st of steps(); track st.key) {
                    <li class="ps" [class.done]="st.state === 'done'" [class.now]="st.state === 'now'" [class.just]="st.key === justDone()" [attr.aria-current]="st.state === 'now' ? 'step' : null">
                      <button type="button" class="ps-b" [disabled]="!mayChange() || st.state === 'now' || converted()" [title]="st.state === 'now' || !mayChange() ? '' : 'Move to ' + st.name" (click)="go(st)">@if (st.state === 'done') {<crm-i m="done" [s]="14" [b]="true" />} @else if (st.state === 'now') {<crm-stage [n]="mark()" />}{{ st.name }}@if (st.days != null) {<small>{{ st.days ? st.days + 'd' : 'today' }}</small>}</button>
                    </li>
                  }
                  <li class="ps closing" [class.now]="ended()" [class.picked]="closer.open()">
                    <button type="button" class="ps-b" #cl [disabled]="!mayChange() || ended()" aria-haspopup="dialog" (click)="startClose(); closer.toggle(cl)">@if (ended()) {<crm-stage [n]="mark()" />}{{ ended() ? stageName() : endWord() }}</button>
                  </li>
                </ol>
                @if (hung().length || guide()) {
                  <ul class="hng" [style.--at]="at() - 1" [style.--of]="steps().length + 1" [attr.aria-label]="hung().length ? 'Before ' + ahead() : stageName()">
                    <ng-container *ngTemplateOutlet="guideT" /><ng-container *ngTemplateOutlet="needsT; context: { fill: true }" />
                  </ul>
                }
              </div>
              <div class="pth-acts"><ng-container *ngTemplateOutlet="actsT; context: { $implicit: ends(), cls: 'btn' }" /><ng-container *ngTemplateOutlet="restT; context: { word: t('record.stage_complete', 'Mark stage complete'), cls: 'btn msc' }" /></div>
            </div>
            <div class="pth-mini">
              @if (mayChange() && !converted()) {
                <!-- Where the path is not drawn, the stage itself is pressed to move it, as a board's card is. -->
                <button type="button" class="pm-st" #pm aria-haspopup="menu" [attr.aria-label]="t('record.stage_move', '{stage}. Move to another', { stage: stageName() })" (click)="stagesPop.toggle(pm)"><crm-stage [n]="mark()" /><span>{{ stageName() }}</span>@if (nowDays() != null) {<small>{{ nowDays() ? nowDays() + 'd' : 'today' }}</small>}<crm-i m="opens" [s]="12" [b]="true" /></button>
                <crm-pop #stagesPop role="menu">
                  <p class="cmenu-h">{{ t('record.move_to', 'Move to') }}</p>
                  @for (st of steps(); track st.key) {
                    <button type="button" role="menuitem" [class.on]="st.state === 'now' && !ended()" [attr.aria-current]="st.state === 'now' && !ended() ? 'true' : null" [disabled]="st.state === 'now' && !ended()" (click)="stagesPop.close(); go(st)">@if (st.stage) {<crm-stage [n]="api.dashes(st.stage.id)" />} @else {<crm-stage [n]="api.leadDashes(st.value!)" />}{{ st.name }}@if (st.state === 'now' && !ended()) {<crm-i m="done" [s]="16" class="cur" />}</button>
                  }
                  @if (!ended()) {<button type="button" role="menuitem" (click)="stagesPop.close(false); startClose(); closer.show(pm)"><crm-stage [n]="0" />{{ endWord() }}</button>}
                </crm-pop>
              } @else {
                <crm-stage [n]="mark()" /><span>{{ stageName() }}</span>@if (nowDays() != null) {<small>{{ nowDays() ? nowDays() + 'd' : 'today' }}</small>}
              }
              <span class="grow"></span>
              <ng-container *ngTemplateOutlet="actsT; context: { $implicit: spare(), cls: 'btn sm' }" /><ng-container *ngTemplateOutlet="restT; context: { word: t('record.complete', 'Complete'), cls: 'btn sm msc' }" />
              @if (!spare().length && heat(); as h) {<button type="button" class="fx pm-heat" #ph aria-haspopup="dialog" [attr.aria-label]="h.label" (click)="whyHeat.toggle(ph)">@if (h.score != null) {<crm-score [n]="h.score" />} @else {<span class="meta">{{ h.why }}</span>}<b>{{ h.word }}</b>@if (h.score != null) {<span class="meta">{{ t('record.scores', 'scores {n, number}', { n: h.score }) }}</span>}</button>}
            </div>
            <!-- On a phone the need that leads is the pinned act and the stage card's reason: its line is not said a third time here. -->
            @if (hung().length > (leads() ? 1 : 0) || guide()) {<ul class="hng-m" [attr.aria-label]="hung().length ? 'Before ' + ahead() : stageName()"><ng-container *ngTemplateOutlet="guideT" /><ng-container *ngTemplateOutlet="needsT; context: { fill: false, pinned: true }" /></ul>}
          }
          @if (owned()) {@defer (on idle) {<crm-same-line [object]="o.name" [id]="r['id']" />}}
        </section>
        <ng-template #guideT>
          <!-- The rest of the guidance unfolds under its line, in the card, pushing what is below down: never a popover over the page. -->
          @if (guide(); as g) {<li class="guide"><crm-i m="note" [s]="14" /><span [title]="g.line" dir="auto">{{ g.line }}</span>@if (g.more) {<crm-info [text]="g.more" [below]="true" [(open)]="guideOpen" />}</li>
            @if (g.more && guideOpen()) {<li class="guide-more" role="note" dir="auto">{{ g.more }}</li>}}
        </ng-template>
        <ng-template #needsT let-fill="fill" let-pinned="pinned">
          @for (n of hung(); track n.field ?? n.text) {
            @if (!(pinned && n === leads())) {
            <li [class.just]="n.field === justMet()">
              @if (n.is_met && valueOf(n) && mayChange()) {
                <!-- A need met by a value says the value, and a press changes it there. -->
                <button type="button" class="needb said" #nb [title]="valueOf(n)" (click)="fix(n, nb)"><crm-needs kind="done">{{ metWord(n) }}</crm-needs></button>
              } @else if (n.is_met) {
                <crm-needs kind="done" [title]="valueOf(n)">{{ metWord(n) }}</crm-needs>
              } @else if (fill && n === leads()) {
                <button type="button" class="btn sm needf" [class.primary]="!hushed()" #nb [title]="n.text" (click)="fix(n, nb)">{{ needWord(n) }}</button>
              } @else if (n.can_do_now && mayChange()) {
                <button type="button" class="needb" #nb [title]="n.text" (click)="fix(n, nb)"><crm-needs [kind]="n.is_blocking ? 'blocks' : 'reminds'">{{ needWord(n) }}</crm-needs></button>
              } @else {
                <crm-needs [kind]="n.is_blocking ? 'blocks' : 'reminds'" [title]="n.text">{{ needWord(n) }}</crm-needs>
              }
            </li>
            }
          }
        </ng-template>
        <ng-template #restT let-word="word" let-cls="cls">
          @if (blocked(); as b) {<span class="msc-w"><button type="button" [class]="cls" disabled aria-describedby="msc-why" [title]="b.text"><crm-i m="blocks" [s]="18" /><span>{{ word }}</span></button><small id="msc-why" class="msc-why">{{ whyNot(b) }}</small></span>}
        </ng-template>
        <ng-template #actsT let-list let-cls="cls">
          @for (a of list; track a.key) {
            @if (a.href) {
              <a [class]="cls" [class.primary]="a.filled && !hushed()" [href]="a.href" [title]="a.about ?? ''" [attr.aria-label]="a.name">@if (a.glyph) {<crm-i [m]="a.glyph" [s]="18" />}<span>{{ a.word }}</span></a>
            } @else if (a.link) {
              <a [class]="cls" [class.primary]="a.filled && !hushed()" [routerLink]="a.link" [title]="a.about ?? ''" [attr.aria-label]="a.name">@if (a.glyph) {<crm-i [m]="a.glyph" [s]="18" />}<span>{{ a.word }}</span></a>
            } @else {
              <button type="button" [class]="cls" [class.primary]="a.filled && !hushed()" #ab [title]="a.about ?? ''" [attr.aria-label]="a.name" (click)="a.run(ab)">@if (a.glyph) {<crm-i [m]="a.glyph" [s]="18" />}<span>{{ a.word }}</span></button>
            }
          }
        </ng-template>
        <crm-pop #whyQuiet look="pop heatpop quietpop" [role]="'dialog'" [label]="t('record.quiet_label', 'Quiet')" align="right"><p>{{ quietWhy() }}</p></crm-pop>
        <crm-pop #whyHeat look="pop heatpop" [role]="'dialog'" [label]="t('record.score_why', 'What the score is')" align="right">
          @if (heat(); as h) {
            <p class="heat-t">@if (h.score != null) {<crm-score [n]="h.score" />}<b>{{ h.word }}</b>@if (h.score != null) {<span class="meta">{{ t('record.score_of', '{n, number} of 100', { n: h.score }) }}</span>}</p>
            @if (h.reasons.length) {
              <ul class="heat-r">@for (x of h.reasons; track x.name) {<li><span>{{ x.name }}</span><b>{{ x.points > 0 ? '+' : '' }}{{ num(x.points) }}</b></li>}</ul>
            } @else {<p class="meta">{{ h.why }}</p>}
          }
        </crm-pop>
        <crm-pop #closer look="pop closepop" align="right">
          @if (closer.open()) {<crm-closing [object]="o.name" [rec]="r" [options]="closers()" [asked]="asked()" [refused]="closing()" (closed)="close($event)" (cancel)="closer.close()" />}
        </crm-pop>
        <crm-pop #fixer look="pop fixpop" align="right">
          @if (fixing(); as n) {
            @if (api.field(o.name, n.field ?? ''); as f) {
              <form class="clf" [attr.aria-label]="needWord(n)" (submit)="$event.preventDefault(); fixed(n)">
                <div class="field"><label for="fix-f">{{ f.label }}</label><crm-input [object]="o.name" [field]="f" [rec]="held()" for="fix-f" [invalid]="!!fixError()" (changed)="held.set(merge($event))" (done)="fixed(n)" />
                  @if (fixError()) {<p class="field-error" role="alert"><crm-i m="late" [s]="14" [b]="true" />{{ fixError() }}</p>} @else if (n.text !== needWord(n)) {<p class="meta">{{ n.text }}</p>}
                </div>
                @if (wanted(); as w) {<p class="stagechange fix-to" [title]="t('record.then_moves', 'Then it moves to {stage}', { stage: w.name })"><span class="stage"><crm-stage [n]="mark()" />{{ stageName() }}</span><crm-i m="then" [s]="12" [b]="true" /><span class="stage"><crm-stage [n]="api.dashes(w.id)" /><b>{{ w.name }}</b></span></p>}
                <div class="pop-f"><button type="button" class="btn quiet sm" (click)="fixer.close()">{{ t('common.cancel', 'Cancel') }}</button><button class="btn primary sm" [disabled]="held()[f.name] == null || held()[f.name] === ''">{{ needWord(n) }}</button></div>
              </form>
            }
          }
        </crm-pop>

        @for (m of matches(); track m.id) {
          <a class="card match only-phone" [routerLink]="['/o', m.object, m.id]"><crm-tile [object]="m.object" /><span class="m-t"><b>{{ m.name }}</b><span class="meta">Possible match · {{ why(m) }}</span></span><crm-i m="go" [s]="14" [b]="true" /></a>
        }
        <crm-approvals [record]="[o.name, r['id']]" (pending)="waits.set($event)" />
        <nav class="rtabs" aria-label="Sections">
          <a href="" [class.on]="tab() === 'activity'" (click)="$event.preventDefault(); tab.set('activity')">Activity</a>
          <a href="" [class.on]="tab() === 'details'" (click)="$event.preventDefault(); tab.set('details')">Details</a>
        </nav>

        <div class="rc" [class.details]="tab() === 'details'">
          <div class="rc-main">
            @if (mayChange() && !phone()) {
              <crm-composer [object]="o.name" [id]="r['id']" [people]="people()" [calling]="calling()" [open]="coming()" [internal]="internal()" [(kind)]="composing" (done)="wrote()" (filed)="tick.set(tick() + 1)" />
            }
            <crm-timeline [object]="o.name" [id]="r['id']" [rec]="r" [opening]="said()" [may]="mayChange()" [internal]="internal()" [asked]="pathAsks().includes('next_step')" (next)="coming.set($event)" (agent)="byAgent.set($event)" (changed)="took($event)" (writing)="replying.set($event)" (talking)="talking.set($event)" (owed)="owedTo.set($event)" />
          </div>
          <aside class="rc-side" #side>
            @for (m of matches(); track m.id) {
              <a class="card match hide-phone" [routerLink]="['/o', m.object, m.id]"><crm-tile [object]="m.object" /><span class="m-t"><b>{{ m.name }}</b><span class="meta">Possible match · {{ why(m) }}</span></span><crm-i m="go" [s]="14" [b]="true" /></a>
            }
            @if (customer(); as c) {
              <section class="card cust" aria-label="Customer">
                <div class="rel-row"><crm-face [name]="c['name']" size="lg" /><a [routerLink]="['/o', 'contact', c['id']]"><span class="t">{{ c['name'] }}</span>@if (c['title']) {<span class="m">{{ c['title'] }}</span>}</a>
                  @if (c['email']) {<a class="rbtn" [href]="'mailto:' + c['email']" [attr.aria-label]="'Email ' + c['name']" [title]="c['email']"><crm-i m="mail" [s]="18" /></a>}
                  @if (c['phone'] || c['mobile']; as n) {<a class="rbtn" [href]="'tel:' + n" [attr.aria-label]="'Call ' + c['name']" [title]="n"><crm-i m="call" [s]="18" /></a>}
                </div>
              </section>
            }
            @if (enrolments().length) {
              <section class="card seqs" [attr.aria-label]="t('record.sequences', 'Sequences')">
                <div class="card-h"><h2>{{ t('record.sequences', 'Sequences') }}</h2></div>
                @for (n of enrolments(); track n.id) {
                  <div class="rel-row seq-row">
                    <crm-i m="send" [s]="18" />
                    <a [routerLink]="['/sequences']" [queryParams]="{ id: n.sequence_id }"><span class="t">{{ n.sequence }}</span><span class="m">{{ inSequence(n) }}</span></a>
                    @if (n.state === 'active' && (n.user_id === api.me()?.id || api.admin())) {<button type="button" class="btn quiet sm end" [attr.aria-label]="t('record.sequence_stop_for', 'Stop {sequence} for {name}', { sequence: n.sequence, name: title() })" (click)="stopSequence(n)">{{ t('record.sequence_stop', 'Stop') }}</button>}
                  </div>
                }
              </section>
            }
            <crm-about [object]="o.name" [rec]="r" [related]="related()" [account]="account()" [head]="inHead()" [asked]="pathAsks()" [tick]="tick()" [talking]="talking()" (saved)="rec.set($event)" (reload)="load()" (lines)="lineSum.set($event)" (asking)="asking.set($event)" />
          </aside>
        </div>

        @if (bar().length || (mayChange() && phone())) {
          <div class="actbar">
            @if (mayChange()) {<button type="button" class="notef" [attr.aria-label]="internal() ? 'Internal note' : 'Write a note'" (click)="composing.set('note')"><crm-i m="note" [s]="18" /><span class="nf-l">{{ internal() ? 'Internal note' : 'Write a note' }}</span><span class="nf-s">{{ t('record.note_short', 'Note') }}</span></button>}
            <!-- The first way to reach them says whom it reaches; the envelope beside it needs no second name. -->
            @for (b of reach(); track b.href; let i = $index) {@if (!dialed(b.href)) {@if (writes(b)) {<button type="button" class="rbtn" [class.worded]="i === 0" [attr.aria-label]="b.label" (click)="composing.set('mail')"><crm-i [m]="b.glyph" [s]="18" />@if (i === 0) {<span class="rb-l">{{ b.long }}</span><span class="rb-s">{{ b.short }}</span>}</button>} @else {<a class="rbtn" [class.worded]="i === 0" [href]="b.href" [attr.aria-label]="b.label"><crm-i [m]="b.glyph" [s]="18" />@if (i === 0) {<span class="rb-l">{{ b.long }}</span><span class="rb-s">{{ b.short }}</span>}</a>}}}
            <ng-container *ngTemplateOutlet="actsT; context: { $implicit: bar(), cls: 'btn' }" />
          </div>
        }
        @if (phone()) {
          <crm-dialog [open]="!!composing()" (closed)="composing.set('')">
            <h2 head>{{ title() }}</h2>
            @if (composing()) {<crm-composer [object]="o.name" [id]="r['id']" [people]="people()" [calling]="calling()" [open]="coming()" [internal]="internal()" [sheet]="true" [(kind)]="composing" (done)="wrote()" (filed)="tick.set(tick() + 1)" />}
          </crm-dialog>
        }

        <crm-record-form [object]="o.name" [rec]="r" [(open)]="editing" (saved)="took($event)" />
        @if (o.name === 'lead') {<crm-convert [lead]="r" [(open)]="converting" />}
        @if (merging()) {@defer {<crm-same-merge [object]="o.name" [from]="r" (merged)="mergedInto($event.keep_id)" (closed)="merging.set(false)" />}}
        <crm-dialog [open]="owning()" (closed)="owning.set(false)">
          <h2 head>Hand over</h2>
          <div class="dialog-body">@if (owning() && s().owner; as f) {<div class="field"><label for="newowner">New owner</label><crm-input [object]="o.name" [field]="f" [rec]="held()" [people]="owners.hasValue() ? owners.value() : []" for="newowner" (changed)="held.set($event)" />
            @if (held()['owner_id.name']; as who) {<p class="meta hand-told"><crm-i m="bell" [s]="14" />{{ t('record.hand_told', '{name} is told in their notifications.', { name: who }) }}</p>}</div>
            @if (openTasks().length) {<label class="hand-tasks"><input type="checkbox" [checked]="moveTasks()" (change)="moveTasks.set(!moveTasks())" />{{ t('record.hand_tasks', '{n, plural, one {Hand over its open task too} other {Hand over its # open tasks too}}', { n: openTasks().length }) }}</label>}
          }</div>
          <footer class="dialog-foot"><button type="button" class="btn quiet" (click)="owning.set(false)">Cancel</button><button type="button" class="btn primary" [disabled]="held()['owner_id'] == null" (click)="changeOwner()">Hand over</button></footer>
        </crm-dialog>
        @if (booking(); as b) {
          <crm-dialog [open]="moving()" (closed)="moving.set(false)">
            <h2 head>{{ t('record.booking_move', 'Move the meeting') }}</h2>
            <div class="dialog-body bk-move">
              <p class="meta">{{ b.mailed ? t('record.booking_move_said', '{name} is mailed the new time, with their link to move or cancel it.', { name: whoBooked() }) : t('record.booking_move_unmailed', '{name} isn’t mailed: your mail goes to nobody yet.', { name: whoBooked() }) }}</p>
              @if (moveByHand()) {
                <label class="chip pickc"><input type="datetime-local" [attr.aria-label]="t('record.booking_starts', 'Starts')" #mv (change)="moveTo.set(mv.value ? instantOf(mv.value) : '')" /></label>
              } @else {
                <crm-free [minutes]="length()" [value]="moveTo()" (picked)="moveTo.set($event)" />
              }
              <button type="button" class="btn quiet sm" (click)="moveByHand.set(!moveByHand())">{{ moveByHand() ? t('record.booking_free', 'Free times') : t('record.booking_other', 'Another time') }}</button>
              @if (moveError()) {<p class="field-error" role="alert"><crm-i m="late" [s]="14" [b]="true" />{{ moveError() }}</p>}
            </div>
            <footer class="dialog-foot"><button type="button" class="btn quiet" (click)="moving.set(false)">{{ t('common.cancel', 'Cancel') }}</button><button type="button" class="btn primary" [disabled]="!moveTo()" (click)="moveMeeting()">{{ t('record.booking_move_to', 'Move it') }}</button></footer>
          </crm-dialog>
          <crm-dialog [open]="cancelling()" (closed)="cancelling.set(false)">
            <h2 head>{{ t('record.booking_cancel_q', 'Cancel this meeting?') }}</h2>
            <div class="dialog-body"><p>{{ b.mailed ? t('record.booking_cancel_said', '{name} is mailed that it is cancelled, with a link to book another time. It leaves your calendar, and the event goes to the Recycle Bin.', { name: whoBooked() }) : t('record.booking_cancel_unmailed', 'It leaves your calendar, and the event goes to the Recycle Bin. {name} isn’t mailed: your mail goes to nobody yet.', { name: whoBooked() }) }}</p></div>
            <footer class="dialog-foot"><button type="button" class="btn quiet" (click)="cancelling.set(false)">{{ t('record.booking_keep', 'Keep it') }}</button><button type="button" class="btn primary" (click)="cancelMeeting()">{{ t('record.booking_cancel', 'Cancel the meeting') }}</button></footer>
          </crm-dialog>
        }
        <crm-dialog [open]="deleting()" (closed)="deleting.set(false)">
          <h2 head>Delete {{ quote(title()) }}?</h2>
          <div class="dialog-body"><p>It goes to the Recycle Bin with what belongs to it, and can be restored from there.</p></div>
          <footer class="dialog-foot"><button type="button" class="btn quiet" (click)="deleting.set(false)">Cancel</button><button type="button" class="btn primary" (click)="remove()">Delete</button></footer>
        </crm-dialog>
      } @else if (problem(); as p) {
        <div class="state" [attr.role]="p.gone ? null : 'alert'">
          @if (p.gone) {<span class="ghost" aria-hidden="true"><crm-tile [object]="o.name" size="lg" /><i></i><i></i></span>} @else {<span class="lg"><crm-i m="failed" [s]="24" /></span>}
          <h2>{{ p.gone ? 'There’s no such ' + lower(o.label) : 'The ' + lower(o.label) + ' didn’t load' }}</h2><p>{{ p.gone ? 'It may have been deleted, or it isn’t yours to see.' : p.text }}</p>
          @if (p.gone) {<div class="state-a"><a class="btn primary" [routerLink]="['/o', o.name]">All {{ lower(o.plural_label) }}</a><a class="btn" routerLink="/bin"><crm-i m="bin" [s]="18" />{{ t('record.look_in_bin', 'Look in the Recycle Bin') }}</a></div>} @else {<button type="button" class="btn" (click)="load()"><crm-i m="refresh" [s]="18" />Try again</button>}
        </div>
      } @else {
        <section class="card hd skel-hd" role="status" aria-label="Loading">
          <div class="hd-top"><span class="skel sq lg"></span><span class="skel-col"><span class="skel tall" [style.width.px]="280"></span><span class="skel" [style.width.px]="160"></span></span></div>
          @if (stageField() || o.name === 'lead') {<span class="skel pathbone"></span>}
        </section>
        <!-- A phone's tabs stand where they will: the page does not jump when the record lands. -->
        <nav class="rtabs bone" aria-hidden="true"><span class="skel" [style.width.px]="64"></span><span class="skel" [style.width.px]="54"></span></nav>
        <div class="rc">
          <div class="rc-main"><span class="skel cmpbone hide-phone"></span><div class="tl-bone">@for (w of [46, 72, 58]; track w) {<span class="tl-i"><span class="skel sq round"></span><span class="skel" [style.width.%]="w"></span></span>}</div></div>
          <aside class="rc-side"><section class="card skel-c"><span class="skel" [style.width.%]="80"></span><span class="skel" [style.width.%]="65"></span><span class="skel" [style.width.%]="72"></span></section></aside>
        </div>
      }
    } @else if (api.cat()) {
      <crm-state m="records" line="There’s nothing at this address."><a class="btn" routerLink="/">Go home</a></crm-state>
    }
  `,
})
export class RecordPage {
  readonly object = input.required<string>();
  readonly id = input.required<string>();
  protected readonly api = inject(Api);
  private readonly shell = inject(Shell);
  private readonly router = inject(Router);
  private readonly toasts = inject(Toasts);
  private readonly mail = inject(MailApi);
  private readonly sales = inject(SalesApi);
  private readonly tabTitle = inject(Title);
  protected readonly lower = lower;
  protected readonly t = t;
  protected readonly parts = parts;
  protected readonly slot = slot;
  protected readonly num = num;
  protected readonly when = when;
  protected readonly fullDay = fullDay;
  protected readonly quote = quote;
  private readonly closerPop = viewChild<Pop>('closer');
  private readonly fixerPop = viewChild<Pop>('fixer');
  private readonly timeline = viewChild(TimelineOf);

  protected readonly o = computed(() => this.api.object(this.object()));
  private readonly known = computed(() => !!this.o());
  protected readonly rec = signal<Rec | undefined>(undefined);
  protected readonly problem = signal<{ gone: boolean; text: string } | undefined>(undefined);
  protected readonly related = signal<RelatedList[] | undefined>(undefined);
  protected readonly account = signal<AccountSummary | undefined>(undefined);
  private readonly path = signal<Path | undefined>(undefined);
  private readonly next = signal<Next | undefined>(undefined);
  private readonly past = signal<Past[]>([]);
  private readonly score = signal<{ score: number; rating: string; reasons: { name: string; points: number }[] } | undefined>(undefined);
  protected readonly matches = signal<Match[]>([]);
  /** What is coming on it, as its timeline has it: its open tasks, the overdue first, then its events. */
  protected readonly coming = signal<Rec[]>([]);
  /** The fields an agent changed, among what the timeline shows. */
  protected readonly byAgent = signal(new Set<string>());
  /** The person a task is with, or a case is from: read for how to reach them. */
  private readonly person = signal<Rec | undefined>(undefined);
  protected readonly following = signal(false);
  protected readonly tab = signal<'activity' | 'details'>('activity');
  protected readonly composing = signal<Kind>('');
  private readonly dial = inject(Dial);
  /** Whom the call just made is with, for the log that opens on it. */
  protected readonly calling = signal<number | undefined>(undefined);
  protected readonly editing = signal(false);
  protected readonly owning = signal(false);
  protected readonly deleting = signal(false);
  protected readonly merging = signal(false);
  /** A meeting booked on a booking page: its page, and whether the person may move or cancel it. */
  protected readonly booking = signal<HostBooking | null>(null);
  protected readonly moving = signal(false);
  protected readonly cancelling = signal(false);
  protected readonly moveTo = signal('');
  protected readonly moveByHand = signal(false);
  protected readonly moveError = signal('');
  protected readonly instantOf = (local: string) => instant(new Date(local));
  protected readonly over = computed(() => !!this.rec()?.['start_at'] && Date.parse(this.rec()!['start_at']) < Date.now());
  protected readonly length = computed(() => { const r = this.rec(); return r?.['start_at'] && r['end_at'] ? Math.round((Date.parse(r['end_at']) - Date.parse(r['start_at'])) / 60_000) : 30; });
  protected readonly whoBooked = computed(() => String(this.rec()?.['who_id.name'] ?? this.title()));
  /** The sequences a lead or contact is or was in, with where they are. */
  protected readonly enrolments = signal<Enrolment[]>([]);
  protected mergedInto(id: number) {
    this.merging.set(false);
    if (id === +this.id()) this.wrote();
    else this.router.navigate(['/o', this.object(), id]);
  }
  /** Records with owners can be the same record twice: merged, and the merge undone. */
  protected readonly owned = computed(() => !!this.o()?.fields.some(f => f.name === 'owner_id'));
  protected readonly converting = signal(false);
  /** What a quote's life offers next: Send, its link, Mark won. */
  protected readonly quoteAct = signal<QuoteAct | undefined>(undefined);
  protected readonly held = signal<Rec>({});
  /** Whom it may be handed to: those who may read it, or would as its owner. */
  protected readonly owners = resource({ params: () => (this.owning() ? { object: this.object(), id: +this.id() } : undefined), loader: ({ params }) => this.api.readers(params.object, params.id) });
  /** What a refused move said it needs, and the stage that was asked for. */
  private readonly refused = signal<Need[]>([]);
  protected readonly wanted = signal<Stage | undefined>(undefined);
  /** What a refused close said, for the form that asked. */
  protected readonly closing = signal<Need[]>([]);
  protected readonly fixing = signal<Need | undefined>(undefined);
  protected readonly fixError = signal('');
  /** The stage just completed: its tick draws. */
  protected readonly justDone = signal<string | number | undefined>(undefined);
  protected readonly tick = signal(0);
  /** The contacts the record's mail is with: a deal offers the ones it has not named among its people. */
  protected readonly talking = signal<Talking[]>([]);
  private readonly side = viewChild<ElementRef<HTMLElement>>('side');
  /** A phone's width: the composer is a sheet from the pinned bar. */
  protected readonly phone = signal(this.api.browser && matchMedia('(max-width: 639.98px)').matches);
  private loads = 0;

  /** What the person may do with this record: the object's right, and the record's own (its _may). */
  /** While it waits for an approval nobody changes it, so nothing that would is offered. */
  protected readonly mayChange = computed(() => !!this.o()?.may.change && this.rec()?.['_may']?.change !== false && !this.waits());
  /** Something is open over the page with a confirm of its own: its button is the one filled. */
  /** The record waits for an approval: nothing on it can be done until the answer, so its own button stands back. */
  protected readonly waits = signal(false);
  /** A field someone else changed meanwhile waits for the person's choice. */
  protected readonly asking = signal(false);
  /** A reply is being written in a thread of the timeline: its Send is the one filled. */
  protected readonly replying = signal(false);
  protected readonly hushed = computed(() => this.replying() || this.asking() || this.waits() || this.editing() || this.owning() || this.deleting() || this.converting() || !!this.composing() || !!this.closerPop()?.open() || !!this.fixerPop()?.open());

  // ---- The head.
  protected readonly s = computed(() => summary(this.api, this.o()!));
  private readonly nameField = computed(() => this.s().name?.name ?? 'id');
  /** A record known by a number (a case) is called by what it is about; its number is quiet. */
  private readonly told = computed(() => (this.s().name?.type === 'auto_number' ? this.s().rest.find(f => f.type === 'text') : undefined));
  protected readonly title = computed(() => String(this.rec()?.[this.told()?.name ?? this.nameField()] ?? ''));
  protected readonly number = computed(() => (this.told() && this.rec() ? numbered(this.rec()![this.nameField()]) : ''));
  private said1(name: string) {
    const f = this.api.field(this.object(), name), v = this.rec()?.[name];
    const label = f?.values?.find(x => x.value === v)?.label;
    return !f || v == null || v === '' ? '' : label ? sentence(label) : String(v);
  }
  /** The quiet line's own words, where the object has them: a person's title and company, an account's trade and town. */
  private readonly quietFields = computed<string[]>(() => {
    const o = this.o()!, has = (n: string) => o.fields.some(f => f.name === n);
    if (o.name === 'lead' || o.name === 'contact') return ['title', 'company'].filter(has);
    if (o.name === 'account') return ['industry', 'billing_city', 'billing_state'];
    if (o.name === 'quote') return [];
    return this.s().sub || this.told() ? [] : this.s().rest.filter(f => ['text', 'picklist'].includes(this.api.kind(f))).slice(0, 2).map(f => f.name);
  });
  protected readonly quiet = computed(() => {
    const said = (n: string) => this.said1(n);
    if (this.object() === 'account') return [said('industry'), [said('billing_city'), said('billing_state')].filter(Boolean).join(', ')].filter(Boolean).join(' · ');
    if (this.object() === 'lead') return [said('title'), said('company')].filter(Boolean).join(', ');
    return this.quietFields().map(said).filter(Boolean).join(' · ');
  });
  /** Where it belongs: the records its lists lead with, each a link. */
  private readonly linkFields = computed(() => {
    const o = this.o()!, sub = this.s().sub;
    const more = o.name === 'case' ? o.fields.filter(f => f.name === 'contact_id' || f.name === 'account_id') : [];
    return [...new Set([...more, ...(sub ? [sub] : [])])];
  });
  protected readonly links = computed(() => this.linkFields().flatMap(f => (this.rec()?.[f.name] != null ? [{ id: this.rec()![f.name] as number, object: (this.rec()![f.name + '.object'] ?? f.lookup) as string, name: this.rec()![f.name + '.name'] as string }] : [])));
  protected readonly owner = computed(() => {
    const r = this.rec();
    if (!r || this.api.cat()?.alone) return undefined;
    const person = r['owner_id.name'] as string | null, team = r['owner_team_id.name'] as string | null;
    return person || team ? { face: person ?? team!, team: !person, name: [person, team].filter(Boolean).join(' · ') } : undefined;
  });
  /** A person is reached from the head: one press calls, one writes. */
  protected readonly reach = computed(() => {
    const r = this.rec();
    // A person is called by their first name; an account by its own, at its main number.
    if (!r || !['lead', 'contact', 'account'].includes(this.object())) return [];
    // On a phone's bar an account's number says Call, as its head does, and beside another act that it is the main line.
    const account = this.object() === 'account', phone = r['phone'] || r['mobile'], name = account ? String(r['name'] ?? '') : first(String(r['first_name'] ?? r['name'] ?? ''));
    const call = t('record.call', 'Call {name}', { name }), mail = t('record.email', 'Email {name}', { name });
    return [...(phone ? [{ href: `tel:${phone}`, glyph: 'call' as Meaning, word: t('record.call_word', 'Call'), label: call, long: account ? t('record.call_word', 'Call') : call, short: account ? t('record.main_line', 'Main line') : call, title: String(phone) }] : []), ...(r['email'] ? [{ href: `mailto:${r['email']}`, glyph: 'mail' as Meaning, word: t('record.email_word', 'Email'), label: mail, long: mail, short: mail, title: String(r['email']) }] : [])];
  });
  /** An account's number beside a call to one of its people says it is the main line, so the two never read as one act twice. */
  protected readonly mainLine = computed(() => this.object() === 'account' && this.acts().some(a => a.glyph === 'call'));
  /** A lead's score in words, with what earned it behind it; without one, the rating someone gave it. */
  protected readonly heat = computed(() => {
    const sc = this.score(), rating = this.said1('rating');
    if (sc && (sc.score || sc.reasons.length)) return { word: sc.rating, score: sc.score, reasons: sc.reasons, why: '', label: t('record.score_label', '{word}, scores {n, number}. What earned it', { word: sc.rating, n: sc.score }) };
    return this.object() === 'lead' && rating ? { word: rating, score: undefined, reasons: [], why: t('record.rating', 'Rating'), label: t('record.rating_label', 'Rating: {word}', { word: rating }) } : undefined;
  });
  protected readonly sums = computed(() => {
    const a = this.account();
    if (!a || this.object() !== 'account') return undefined;
    const query = { scope: 'all', f: JSON.stringify([{ field: 'account_id', op: '=', value: a.account['id'], name: a.account['name'] }, { field: 'is_closed', op: '=', value: false }]) };
    return { open: a.opportunities?.sums?.['amount'] ?? 0, hidden: a.hidden.includes('amount') && !!a.opportunities?.count, cases: a.cases?.count ?? 0, query };
  });
  protected readonly stageField = computed(() => this.o()?.fields.find(f => f.type === 'stage'));
  /** The pipeline the record is on: its stage's own, or the object's default while it has no stage. */
  protected readonly pipe = computed(() => this.api.cat()?.pipelines.find(p => p.object === this.object() && p.stages.some(st => st.id === this.rec()?.['stage_id'])) ?? this.api.pipeline(this.object()));
  protected readonly isPath = computed(() => this.api.isPath(this.pipe()));
  /** The stage's own mark: its dashes on a path, a lead's on its statuses. */
  protected readonly mark = computed(() => (this.isPath() ? this.api.dashes(this.rec()?.[this.stageField()!.name]) : this.api.leadDashes(this.rec()?.['status'])));
  private readonly stageNow = computed(() => (this.stageField() && this.rec() ? this.api.stage(this.rec()![this.stageField()!.name]) : undefined));
  /** A pipeline with no Won is a status: a word in a pill, changed from the head. */
  protected readonly status = computed(() => (this.isPath() ? undefined : this.stageNow()));
  protected readonly statusList = computed(() => (this.pipe()?.stages ?? []).filter(st => st.is_active));
  protected readonly clock = computed(() => {
    const r = this.rec(), due = r?.['sla_due_at'] as string | undefined;
    if (!due || this.api.closed(this.object(), r!)) return undefined;
    const left = (new Date(due).getTime() - Date.now()) / 60_000, whole = (new Date(due).getTime() - new Date(r!['created_at']).getTime()) / 60_000;
    return { p: left <= 0 ? 0 : Math.max(1, Math.round((left / whole) * 100)), words: left <= 0 ? t('record.late_by', 'late by {span}', { span: span(-left) }) : t('record.left', '{span} left', { span: span(left) }), label: t('record.solve_by', 'Solve by {when}', { when: when(due) }) };
  });
  /** Nobody has touched it for longer than its stage allows: how long, for the Stalled mark. */
  protected readonly stale = computed(() => { const r = this.rec(); return r && this.api.stalled(r) && !this.api.closed(this.object(), r) ? age(r['last_activity_at']) : ''; });
  /** What quiet means, said on a press and under the pointer: nobody has touched it, for longer than its stage allows. */
  protected readonly quietWhy = computed(() => t('record.quiet_why', 'No call, mail, meeting or note for {span}. At this stage a deal stalls after {n, plural, one {# day} other {# days}}.', { span: this.stale(), n: this.api.stage(this.rec()?.['stage_id'])?.stall_days ?? 14 }));
  protected readonly likely = computed(() => {
    const r = this.rec(), f = this.api.field(this.object(), 'probability');
    if (!r || !f || r['probability'] == null || this.o()!.hidden.includes('probability') || this.api.closed(this.object(), r)) return undefined;
    return { p: r['probability'] as number, why: r['expected_revenue'] != null ? t('record.likely_weighted', '{p} likely · {amount} weighted', { p: pct(r['probability'] / 100), amount: this.api.money(r['expected_revenue']) }) : t('record.likely', '{p} likely', { p: pct(r['probability'] / 100) }) };
  });
  protected readonly day = computed(() => {
    const r = this.rec(), f = this.s().date;
    if (!r || !f || r[f.name] == null || this.told()) return undefined;
    // A quote the CRM marked Expired, at its quiet hour, is closed by that and still says it ran out: the head never says "Good until" a day gone by.
    const v = String(r[f.name]), late = /^(close|due|expiration|end)_date$/.test(f.name) && daysTo(v) < 0 && (!this.api.closed(this.object(), r) || this.object() === 'quote' && r['status'] === 'Expired');
    // A moment says its time of day; a meeting from its start to its end.
    const end = this.rec()?.['end_at'] as string | undefined, said = v.length > 10 ? (f.name === 'start_at' && end ? t('record.from_to', '{from} – {to}', { from: dayTime(v), to: timeOf(end) }) : dayTime(v)) : when(v);
    return { label: f.label, when: said, until: until(v), late, agent: this.byAgent().has(f.name) };
  });
  protected readonly amount = computed(() => {
    const r = this.rec(), f = this.s().amount;
    if (!r || !f) return undefined;
    if (this.o()!.hidden.includes(f.name)) return { hidden: true, label: f.label, text: '', lines: false };
    // A deal that has products has one amount, their total: the head follows the lines as they are typed, before they are saved.
    const sum = this.object() === 'opportunity' ? this.lineSum() : undefined;
    return sum ?? r[f.name] != null ? { hidden: false, label: f.label, text: this.api.money(sum ?? r[f.name], this.object() === 'quote'), lines: sum != null || r['has_manual_' + f.name] === false } : undefined;
  });
  protected readonly lineSum = signal<number | undefined>(undefined);
  /** For an object the CRM has no words of its own for: what its lists lead with. */
  protected readonly extra = computed(() => {
    const said = new Set([...this.quietFields(), ...this.linkFields().map(f => f.name), this.told()?.name, 'priority', 'email', 'phone', 'status', 'type', ...(this.object() === 'event' ? ['end_at'] : [])]);
    return ['lead', 'contact', 'account', 'opportunity', 'case'].includes(this.object()) ? [] : this.s().rest.filter(f => !said.has(f.name) && this.rec()?.[f.name] != null && this.rec()?.[f.name] !== '').slice(0, 2);
  });
  protected readonly inHead = computed(() => {
    const person = ['lead', 'contact'].includes(this.object()), s = this.s();
    return new Set([this.nameField(), this.told()?.name, s.amount?.name, this.stageField()?.name, s.date && !this.told() ? s.date.name : undefined, ...this.quietFields(), ...this.linkFields().map(f => f.name), ...this.extra().map(f => f.name),
      ...(person ? ['first_name', 'last_name', 'status', ...(this.heat()?.score != null ? ['rating', 'score'] : this.heat() ? ['rating'] : [])] : []), ...(this.likely() ? ['probability'] : []), ...(this.status() ? ['priority'] : []),
      ...(this.said() ? ['description'] : []), ...(this.object() === 'quote' ? ['status', 'tax', 'shipping', 'terms', 'phone'] : []), 'owner_id', 'owner_team_id'].filter((n): n is string => !!n));
  });
  /** What the customer wrote, on a case: where its conversation starts. */
  protected readonly said = computed(() => {
    const r = this.rec();
    return this.object() === 'case' && r?.['description'] ? { who: (r['contact_id.name'] ?? 'The customer') as string, text: String(r['description']) } : undefined;
  });
  protected readonly internal = computed(() => this.object() === 'case');
  protected readonly customer = computed(() => (this.object() === 'case' ? this.person() : undefined));
  /** Whom a call may have been with: the record's own people. */
  protected readonly people = computed(() => {
    const r = this.rec()!, roles = this.related()?.find(l => l.object === 'opportunity_contact_role')?.records ?? [];
    if (['lead', 'contact'].includes(this.object())) return [{ id: r['id'] as number, name: this.title() }];
    if (this.object() === 'account') return (this.account()?.people?.records ?? []).map(p => ({ id: p['id'] as number, name: p['name'] as string }));
    const one = r['contact_id'] != null ? [{ id: r['contact_id'] as number, name: r['contact_id.name'] as string }] : [];
    return [...one, ...roles.map(x => ({ id: x['contact_id'] as number, name: x['contact_id.name'] as string }))];
  });

  // ---- The path.
  protected readonly pipelines = computed(() => (this.api.cat()?.pipelines ?? []).filter(p => p.object === this.object() && p.is_active).length);
  protected readonly stageName = computed(() => (this.object() === 'lead' ? String(this.rec()?.['converted_at'] ? 'Converted' : (this.rec()?.['status'] ?? '')) : (this.stageNow()?.name ?? '')));
  protected readonly converted = computed(() => this.object() === 'lead' && !!this.rec()?.['converted_at']);
  /** It is over: won or lost, or a lead converted or unqualified. */
  protected readonly ended = computed(() => (this.object() === 'lead' ? this.converted() || this.rec()?.['status'] === 'Unqualified' : ['won', 'lost'].includes(this.stageNow()?.category ?? '')));
  /** Won, or a lead converted: the path's end is drawn in the colour of what was done. */
  protected readonly won = computed(() => (this.object() === 'lead' ? !!this.converted() : this.stageNow()?.category === 'won'));
  protected readonly closers = computed(() => (this.isPath() ? (this.pipe()?.stages ?? []).filter(st => st.is_active && (st.category === 'won' || st.category === 'lost')) : []));
  protected readonly endWord = computed(() => (this.object() === 'lead' ? (this.converted() ? 'Converted' : 'Unqualified') : this.closers().map(c => (c.category === 'won' ? 'Won' : 'Lost')).join(' / ')));
  protected readonly asked = computed(() => Object.fromEntries((this.path()?.stages ?? []).map(st => [st.id, st.needs])));
  /** A lead's days in each status, from its history; the one it is in counts to now. */
  private readonly leadDays = computed(() => {
    const r = this.rec(), days = new Map<string, number>();
    if (!r) return days;
    const moves = this.past().filter(p => p.field === 'status').reverse();
    let at = moves.length ? String(moves[0].old_value) : String(r['status']), since = new Date(r['created_at']).getTime();
    for (const m of [...moves, undefined]) {
      const til = m ? new Date(m.changed_at).getTime() : Date.now();
      days.set(at, (days.get(at) ?? 0) + (til - since) / 86_400_000);
      if (m) { at = String(m.new_value); since = til; }
    }
    return days;
  });
  protected readonly steps = computed<Step[]>(() => {
    const r = this.rec();
    if (!r) return [];
    if (this.object() === 'lead') {
      const open = (this.api.field('lead', 'status')?.values ?? []).filter(v => v.is_active && v.meaning !== 'converted' && v.value !== 'Unqualified');
      const at = open.findIndex(v => v.value === r['status']), days = this.leadDays();
      return open.map((v, i) => ({ key: v.value, name: v.label, value: v.value, state: this.ended() || i < at ? 'done' : i === at ? 'now' : 'next', days: days.has(v.value) && (i <= at || this.ended()) ? Math.round(days.get(v.value)!) : undefined }));
    }
    const now = this.stageNow();
    if (!now || !this.isPath()) return [];
    const spent = new Map((this.path()?.stages ?? []).map(st => [st.id, st.days])), stages = this.pipe()!.stages.filter(st => (st.is_active || st.id === now.id) && st.category !== 'won' && st.category !== 'lost');
    const at = stages.indexOf(now);
    return stages.map((stage, i) => ({ key: stage.id, name: stage.name, stage, state: this.ended() || i < at ? 'done' : i === at ? 'now' : 'next', days: spent.get(stage.id) && (i <= at || this.ended()) ? Math.round(spent.get(stage.id)!) : i === at && spent.has(stage.id) ? 0 : undefined }));
  });
  /** The step the tint stands under, counted from nought: the one the record is at, or the last while it is being closed. It has half a step more room, for the stage's mark. */
  protected readonly here = computed(() => (this.closerPop()?.open() ? this.steps().length : this.at() - 1));
  protected readonly columns = computed(() => [...this.steps(), 0].map((_, i) => (i === this.here() ? '1.5fr' : '1fr')).join(' '));
  protected readonly at = computed(() => (this.ended() ? this.steps().length + 1 : this.steps().findIndex(st => st.state === 'now') + 1));
  protected readonly nowDays = computed(() => this.steps().find(st => st.state === 'now')?.days);
  /** What the next stage asks for, known ahead of the move, and what a refused move said. */
  protected readonly needs = computed<Need[]>(() => {
    const ahead = this.wanted() ? (this.path()?.stages?.find(st => st.id === this.wanted()!.id)?.needs ?? []) : (this.path()?.stages?.find(st => st.id === this.next()?.act?.stage_id)?.needs ?? []);
    const told = this.refused().filter(n => !ahead.some(a => a.field && a.field === n.field));
    return this.ended() || this.closerPop()?.open() ? [] : [...ahead.map(a => ({ ...a, is_met: a.is_met && !this.refused().some(n => n.field === a.field) })), ...told];
  });
  /** The stage whose needs hang under the path, by name: the one asked for, or the one the stage's act leads to. */
  protected readonly ahead = computed(() => this.wanted()?.name ?? this.next()?.act?.stage ?? 'the next stage');
  /** What to do in the stage it is in, as Setup wrote it: its first line at a glance, the rest behind an (i). */
  protected readonly guideOpen = signal(false);
  protected readonly guide = computed(() => {
    const [line, ...rest] = (this.ended() || this.closerPop()?.open() ? '' : (this.stageNow()?.guidance ?? '')).trim().split('\n');
    return line ? { line: line.trim(), more: rest.join('\n').trim() } : undefined;
  });
  /** The first need that stops the move. */
  /** What the path asks for under its step: said there, so not offered again beside it. */
  protected readonly pathAsks = computed(() => this.needs().flatMap(n => (!n.is_met && n.field ? [n.field] : [])));
  protected readonly blocked = computed(() => this.needs().find(n => n.is_blocking && !n.is_met));
  /** The needs hung under the step, each with its act in place, ticking as it is met. */
  protected readonly hung = this.needs;
  /** The need whose act is the view's filled button: on a computer it is filled where it hangs, on a phone in the pinned bar. */
  protected readonly leads = computed(() => (this.acts().some(a => a.key === 'need' && a.filled) ? this.fixNeed() : undefined));
  /** What stands at the path's end: every act but a need's, which is done where it hangs. */
  protected readonly ends = computed(() => this.acts().filter(a => a.key !== 'need'));
  /** The need just met here: its tick draws, once. */
  protected readonly justMet = signal('');

  // ---- The one filled button is what the person would do now: the next step when one is due (overdue or today);
  // otherwise the stage's act, or while a need blocks it, that need's. The stage act stands plain beside a due step.
  private readonly task = computed(() => {
    const n = this.next(), t = n?.overdue ?? n?.next_task;
    return t?.['due_date'] && daysTo(t['due_date']) <= 0 ? t : undefined;
  });
  private readonly taskAct = computed<Act | undefined>(() => {
    const task = this.task();
    if (!task) return undefined;
    const who = task['who_id'] === this.rec()?.['id'] ? this.rec() : this.person()?.['id'] === task['who_id'] ? this.person() : undefined;
    const name = first(String(who?.['first_name'] ?? task['who_id.name'] ?? '')), phone = who?.['phone'] || who?.['mobile'];
    const base = { key: 'task', filled: true, about: `${task['subject']} · ${when(task['due_date'])}` };
    if (task['type'] === 'Call' && phone) return { ...base, glyph: 'call', word: t('record.call', 'Call {name}', { name }), href: `tel:${phone}` };
    // An email is written here, on the record, to whoever the task is with.
    if (task['type'] === 'Email' && this.mayChange()) return { ...base, glyph: 'mail', word: name ? t('record.email', 'Email {name}', { name }) : t('record.write_email', 'Write the email'), run: () => this.composing.set('mail') };
    return { ...base, glyph: 'task', word: String(task['subject']), link: ['/o', 'task', task['id']] };
  });
  private readonly stageAct = computed<{ word: string; short?: string; glyph?: Meaning; run: (from: HTMLElement) => void; quiet?: boolean } | undefined>(() => {
    const act = this.next()?.act, r = this.rec();
    if (!r || !this.mayChange()) return undefined;
    if (this.status()) {
      const all = this.statusList(), solved = all.find(st => st.category === 'solved'), open = all.find(st => st.category === 'open');
      if (this.api.closed(this.object(), r)) return open && { word: 'Reopen', run: () => this.move(open), quiet: true };
      return solved && { word: 'Solve', glyph: 'done', run: () => this.move(solved) };
    }
    if (!act || this.ended()) return undefined;
    if (act.kind === 'convert') return act.can_run ? { word: 'Convert', run: () => this.converting.set(true) } : undefined;
    // In a phone's stage card the stage is named beside the button, so one word says it.
    const complete = { word: t('record.stage_complete', 'Mark stage complete'), short: t('record.complete', 'Complete'), glyph: 'done' as Meaning };
    if (act.kind === 'close') return { ...complete, run: from => { this.startClose(); this.closerPop()!.show(from); } };
    const to = this.api.stage(act.stage_id!);
    return to && { ...complete, run: () => this.move(to) };
  });
  private readonly fixNeed = computed(() => (this.mayChange() ? this.needs().find(n => n.is_blocking && !n.is_met && n.can_do_now && n.field) : undefined));
  /** Someone wrote last in a thread here and waits for the person's answer: who. Answering them is what is owed, before anything else. */
  protected readonly owedTo = signal<string | undefined>(undefined);
  private readonly replyAct = computed<Act | undefined>(() => {
    const who = this.owedTo();
    return who && this.mayChange() ? { key: 'reply', filled: true, glyph: 'reply', word: t('record.reply_to', 'Reply to {name}', { name: first(who) }), run: () => this.timeline()?.answer() } : undefined;
  });
  protected readonly acts = computed<Act[]>(() => {
    const due = this.replyAct() ?? this.taskAct(), stage = this.stageAct(), need = this.fixNeed(), out: Act[] = due ? [due] : [];
    // Blocked, the need is the button only while nothing is due: beside a reply owed or a due step it hangs under the path, and Mark stage complete says it waits.
    if (this.blocked()) { if (need && !due) out.push({ key: 'need', word: this.needWord(need), run: from => this.fix(need, from), filled: true }); }
    else if (stage) out.push({ key: 'stage', word: stage.word, short: stage.short, glyph: stage.glyph, run: stage.run, filled: !due && !stage.quiet });
    // A contact with nothing more pressing is called: the same filled Call on every one with a phone.
    const call = this.object() === 'contact' && !out.some(a => a.filled) ? this.reach().find(b => b.glyph === 'call') : undefined;
    if (call) out.unshift({ key: 'call', filled: true, glyph: 'call', word: call.label, href: call.href });
    const q = this.quoteAct();
    if (q) out.push({ ...q, filled: q.filled && !out.some(a => a.filled) });
    return out;
  });
  /** A phone's pinned bar holds the filled one; its stage card holds the other, plain. */
  protected readonly bar = computed(() => (this.steps().length ? this.acts().filter(a => a.filled).slice(0, 1) : this.acts()));
  /** A way to reach the person the filled button already is: not drawn again beside it. */
  protected dialed(href: string) { return this.acts().some(a => a.filled && a.href === href); }
  protected readonly spare = computed(() => this.acts().filter(a => !a.filled).map(a => (a.short ? { ...a, name: a.word, word: a.short } : a)));

  constructor() {
    // Read afresh for another record, never because the catalog was read again (a colleague saved a view): what is open on the page stays open.
    effect(() => {
      this.object(); this.id();
      if (!this.known()) return;
      untracked(() => {
        this.rec.set(undefined); this.related.set(undefined); this.account.set(undefined); this.path.set(undefined); this.next.set(undefined); this.past.set([]);
        this.score.set(undefined); this.matches.set([]); this.coming.set([]); this.person.set(undefined); this.byAgent.set(new Set());
        this.refused.set([]); this.wanted.set(undefined); this.closing.set([]); this.owedTo.set(undefined); this.lineSum.set(undefined);
        this.tab.set('activity'); this.composing.set('');
        this.load(true);
      });
    });
    effect(() => {
      if (this.rec() && this.o()) this.tabTitle.setTitle(`${this.title()} · ${appName}`);
    });
    // Mail taken back before it went opens again in the composer of the record it was written on, as it was written; put back to go, it closes.
    effect(() => {
      const r = this.mail.retaken(), rec = this.rec();
      if (!r || r.reply || !rec) return;
      untracked(() => {
        if (r.record !== rec['id']) return void this.router.navigate(['/o', r.object, r.record]);
        this.composing.set(r.open ? 'mail' : '');
        this.mail.retaken.set(undefined);
      });
    });
    // A call made from here is written down here: the log opens for whoever has the number, unless something is being written already.
    this.dial.called.pipe(takeUntilDestroyed()).subscribe(number => {
      if (this.composing() || !this.mayChange()) return;
      const whose = [this.rec(), this.person(), ...(this.account()?.people?.records ?? [])].find(p => p && [p['phone'], p['mobile']].includes(number))?.['id'];
      this.calling.set(this.people().some(p => p.id === whose) ? whose : 0);
      this.composing.set('call');
    });
    effect(() => {
      if (!this.composing()) this.calling.set(undefined);
      // Where the page is one column, what is being written stands under Activity.
      else if (!this.phone()) this.tab.set('activity');
    });
    // The person a task is with is read once, for their number and address.
    effect(() => {
      const t = this.task(), who = t?.['who_id'] as number | undefined, r = this.rec();
      if (!who || who === r?.['id'] || this.object() === 'case' || !this.api.object(t!['who_id.object'])) return;
      untracked(async () => { if (this.person()?.['id'] !== who) this.person.set(await this.api.get(t!['who_id.object'], who, ['first_name', 'name', 'phone', 'mobile', 'email'])); });
    });
    // Someone else changed this record, or something that points at it: it is read again.
    const live = again(() => this.load());
    const stop = this.api.onChange((object, id) => {
      if (object === '*' || (object === this.object() && (!id || id === +this.id())) || this.o()?.related?.some(r => r.object === object)) live();
    });
    effect(onCleanup => onCleanup(stop));
    effect(onCleanup => {
      const el = this.side()?.nativeElement;
      if (!el || !this.api.browser) return;
      const seen = new ResizeObserver(() => el.style.setProperty('--tall', `${el.offsetHeight}px`));
      seen.observe(el);
      onCleanup(() => seen.disconnect());
    });
    if (this.api.browser) {
      // While something is being written the page keeps the composer it has: a window that narrows, or a tablet that turns, never rebuilds it mid-sentence.
      const narrow = matchMedia('(max-width: 639.98px)'), turned = () => { if (!untracked(this.composing)) this.phone.set(narrow.matches); };
      narrow.addEventListener('change', turned);
      effect(onCleanup => onCleanup(() => narrow.removeEventListener('change', turned)));
      effect(() => { if (!this.composing()) turned(); });
    }
  }

  protected async load(first = false) {
    const mine = ++this.loads, object = this.object(), id = +this.id();
    this.problem.set(undefined);
    try {
      // An account is read with its people, its open deals and its open cases in one go.
      const sum = object === 'account' ? await this.api.account(id) : undefined, rec = sum?.account ?? (await this.api.get(object, id));
      if (mine !== this.loads) return;
      this.rec.set(rec);
      if (first) this.api.seen(object, id, this.title());
      const staged = !!this.stageField(), lead = object === 'lead', of = object === 'case' && rec['account_id'] != null && this.api.object('account') ? (rec['account_id'] as number) : 0;
      const [related, path, next, past, score, offer, account, customer, following] = await Promise.all([
        this.api.related(object, id), staged ? this.sales.path(object, id) : undefined, this.sales.next(object, id), lead ? this.api.history(object, id) : undefined,
        lead && this.api.field('lead', 'score') ? this.sales.score(id) : undefined, lead && !rec['converted_at'] ? this.sales.convertOffer(id) : undefined,
        of ? this.api.account(of).catch(() => undefined) : sum, object === 'case' && rec['contact_id'] != null ? this.api.get('contact', rec['contact_id'], ['name', 'title', 'email', 'phone', 'mobile']).catch(() => undefined) : undefined,
        first ? this.api.following(object, id) : undefined,
      ]);
      if (mine !== this.loads) return;
      this.account.set(account); this.related.set(related); this.path.set(path); this.next.set(next); this.past.set(past ?? []); this.score.set(score);
      this.matches.set([...(offer?.accounts ?? []), ...(offer?.contacts ?? [])]);
      if (customer) this.person.set(customer);
      if (following) this.following.set(following.following);
      this.tick.update(n => n + 1);
      // A booked meeting's page, and a person's sequences: each is asked only where it can be.
      if (object === 'event') this.mail.eventBooking(id).then(b => mine === this.loads && this.booking.set(b), () => this.booking.set(null));
      if (object === 'lead' || object === 'contact') this.mail.enrolments(object, id).then(n => mine === this.loads && this.enrolments.set(n), () => this.enrolments.set([]));
    } catch (e) {
      if (mine !== this.loads || this.rec()) return;
      const told = refusal(e);
      if (told.status === 404) this.api.forget(id);
      this.problem.set({ gone: told.status === 404 || told.status === 403, text: told.lines[0].text });
    }
  }

  /** The record as the server now has it, from whatever changed it here. */
  protected took(rec: Rec | void) {
    if (rec) this.rec.set(rec);
    this.load();
  }

  /** The header's Email writes in the CRM, where it is kept on the record: the composer opens. A mail program is only for who may not write here. */
  protected writes(b: { glyph: string }) { return b.glyph === 'mail' && this.mayChange(); }

  /** Where a person is in a sequence, in words: the step they are at, or why it ended. */
  protected inSequence(n: Enrolment) {
    if (n.state === 'finished') return t('record.sequence_finished', 'Finished, {n, plural, one {# step} other {# steps}}', { n: n.steps });
    if (n.stop_reason === 'booked' && n.meeting) return n.meeting.cancelled ? t('record.sequence_booked_cancelled', 'Booked a meeting at step {at} of {of}, since cancelled', { at: Math.max(1, n.steps_done), of: n.steps })
      : t('record.sequence_booked', 'Booked a meeting for {when} at step {at} of {of}', { when: dayTime(n.meeting.start_at), at: Math.max(1, n.steps_done), of: n.steps });
    if (n.state === 'stopped') return t('record.sequence_stopped', '{why, select, replied {Replied} bounced {Bounced} booked {Booked a meeting} unsubscribed {Unsubscribed} support_mailbox {Its address became a support mailbox} other {Stopped by hand}} at step {at} of {of}', { why: n.stop_reason ?? '', at: Math.max(1, n.steps_done), of: n.steps });
    if (n.held) return t('sequences.held', 'Held: its first mail waits on Prospecting');
    return n.next_at ? t('record.sequence_next', 'Step {at} of {of} · {when}', { at: Math.min(n.steps_done + 1, n.steps), of: n.steps, when: dayTime(n.next_at) }) : t('record.sequence_at', 'Step {at} of {of}', { at: Math.min(n.steps_done + 1, n.steps), of: n.steps });
  }
  protected async stopSequence(n: Enrolment) {
    try {
      await this.mail.stop(n.id);
      this.toasts.show(t('record.sequence_stopped_toast', 'Stopped {sequence} for {name}', { sequence: n.sequence, name: this.title() }));
      this.enrolments.set(await this.mail.enrolments(this.object(), +this.id()));
    } catch (e) {
      this.toasts.show(refusal(e).lines.map(l => l.text).join(' '));
    }
  }

  protected async moveMeeting() {
    this.moveError.set('');
    try {
      await this.mail.moveBooking(+this.id(), this.moveTo());
      this.moving.set(false);
      this.toasts.show(this.booking()?.mailed ? t('record.booking_moved', 'Moved to {when}. {name} is told.', { when: dayTime(this.moveTo(), true), name: this.whoBooked() }) : t('record.booking_moved_only', 'Moved to {when}.', { when: dayTime(this.moveTo(), true) }));
      this.mail.work();
      this.wrote();
    } catch (e) {
      this.moveError.set(refusal(e).lines.map(l => l.text).join(' '));
    }
  }
  protected async cancelMeeting() {
    try {
      await this.mail.cancelBooking(+this.id());
      this.cancelling.set(false);
      this.toasts.show(this.booking()?.mailed ? t('record.booking_cancelled', 'Cancelled. {name} is told.', { name: this.whoBooked() }) : t('record.booking_cancelled_only', 'Cancelled.'));
      this.mail.work();
      this.router.navigate(['/calendar']);
    } catch (e) {
      this.toasts.show(refusal(e).lines.map(l => l.text).join(' '));
    }
  }

  protected wrote() {
    this.timeline()?.load(true);
    this.load();
  }

  protected why(m: Match) { return ({ domain: 'same domain', name: 'same name', email: 'same email', contact: 'named on the lead' } as Record<string, string>)[m.why] ?? m.why; }
  protected merge(change: Rec) { return { ...this.held(), ...change }; }

  // ---- The path: a move is the server's to allow. Refused, what it needs hangs under the step, each a task done there.
  /** Why the stage cannot be completed, in a few words beside the act that waits. */
  protected whyNot(n: Need) {
    const f = this.api.field(this.object(), n.field ?? '');
    return f ? t('record.needs_field', 'Needs {field, lower}', { field: f.label }) : n.text;
  }

  /** What a met need holds, where a value meets it: a next step's words, a date, a choice. */
  protected valueOf(n: Need) {
    const f = this.api.field(this.object(), n.field ?? ''), v = f && this.rec()?.[f.name];
    return !f || v == null || v === '' || f.type === 'checkbox' ? '' : f.type === 'lookup' ? String(this.rec()?.[f.name + '.name'] ?? '') : f.values?.find(x => x.value === v)?.label ?? (['date', 'datetime'].includes(this.api.kind(f)) ? when(v) : String(v));
  }
  protected metWord(n: Need) { const v = this.valueOf(n); return v ? t('record.need_value', '{field}: {value}', { field: this.needWord(n), value: v }) : this.needWord(n); }

  protected needWord(n: Need) {
    const f = this.api.field(this.object(), n.field ?? '');
    return !f ? n.text : n.is_met || f.type === 'checkbox' ? f.label : `Add the ${lower(f.label)}`;
  }

  /** A step pressed on the path moves there; one that is blocked says why, never nothing. */
  protected async go(st: Step) {
    if (!st.stage) return void this.setStatus(st.value!);
    if (!(await this.move(st.stage)) && this.refused().length) this.toasts.show(this.refused().map(n => n.text).join(' '));
  }

  protected async move(to: Stage, values: Rec = {}): Promise<boolean> {
    const f = this.stageField()!, was = this.rec()!;
    try {
      const got = await this.sales.move(this.object(), was['id'], to.id, values, { [f.name]: was[f.name] });
      if (!got.moved) {
        this.wanted.set(to);
        this.refused.set(got.needs ?? []);
        return false;
      }
      this.refused.set([]); this.wanted.set(undefined);
      this.justDone.set(was[f.name]);
      // What follows the stage (how likely, the forecast) is the server's: the head draws what it answered.
      this.rec.set(got.record);
      this.load();
      return true;
    } catch (e) {
      this.toasts.show(refusal(e).lines.map(l => l.text).join(' '));
      return false;
    }
  }

  private async setStatus(status: string, more: Rec = {}): Promise<Need[]> {
    const was = this.rec()!;
    try {
      this.rec.set(await this.api.change('lead', was['id'], { status, ...more }, { status: was['status'] }));
      this.justDone.set(was['status']);
      this.load();
      return [];
    } catch (e) {
      const told = refusal(e);
      if (told.status !== 400) this.toasts.show(told.lines.map(l => l.text).join(' '));
      return told.lines.map(l => ({ field: l.field, text: l.text, is_blocking: true, is_met: false, can_do_now: true }));
    }
  }

  protected startClose() {
    this.closing.set([]);
    this.refused.set([]); this.wanted.set(undefined);
  }

  /** Closing: the popover stays until the server takes it, and says what it still needs under the field. */
  protected async close(as: Closed) {
    const id = this.rec()!['id'] as number;
    if (!as.stage) {
      const needs = await this.setStatus('Unqualified', as.values);
      if (needs.length) return this.closing.set(needs);
    } else if (!(await this.move(as.stage, as.values))) {
      this.closing.set(this.refused());
      return this.refused.set([]);
    }
    this.closerPop()!.close();
    if (as.note) {
      await this.api.log(this.object(), id, { kind: 'note', body: as.note });
      this.timeline()?.load(true);
    }
  }

  protected async fix(n: Need, from: HTMLElement) {
    const f = this.api.field(this.object(), n.field ?? '');
    if (!f) return;
    this.held.set({});
    this.fixError.set('');
    this.fixing.set(n);
    if (f.type === 'checkbox') return void this.fixed(n, true);
    this.fixerPop()!.show(from);
  }

  /** A need met where the person stands: the field is saved, and the move they asked for goes with it. */
  protected async fixed(n: Need, value: unknown = this.held()[n.field!]) {
    const to = this.wanted(), was = this.rec()!;
    if (value == null || value === '') return;
    this.justMet.set(n.field!);
    if (to) {
      if (await this.move(to, { [n.field!]: value })) return this.fixerPop()!.close();
      if (!this.refused().some(x => x.field === n.field)) {
        // This need is met; what else the move needs hangs under the step.
        this.rec.set(await this.api.change(this.object(), was['id'], { [n.field!]: value }, {}));
        return this.fixerPop()!.close();
      }
      return this.fixError.set(this.refused().find(x => x.field === n.field)!.text);
    }
    try {
      this.rec.set(await this.api.change(this.object(), was['id'], { [n.field!]: value }, { [n.field!]: was[n.field!] ?? null }));
      this.fixerPop()!.close();
      this.load();
    } catch (e) {
      this.fixError.set(refusal(e).lines.map(l => l.text).join(' '));
    }
  }

  /** The amount follows its products: a press says so where the person looks, and takes them to the products. */
  protected toLines() {
    this.toasts.show(t('record.amount_why', 'The amount is the total of its products. Change them to change it.'));
    this.tab.set('details');
    setTimeout(() => document.querySelector<HTMLElement>('section.ln')?.scrollIntoView({ block: 'center', behavior: 'smooth' }));
  }

  // ---- The "…" menu.
  /** The line that asks the person's own AI agent to fill this account's or lead's blank company fields from public pages: a lead by its company, never the person. */
  protected enrich(r: Rec) {
    const crm = location.origin, name = this.object() === 'lead' ? (r['company'] ?? this.title()) : this.title();
    const line = t('agent.line.enrich_one', 'Use the skill at {skill} to fill in the empty company fields of {name} ({link}) in the CRM at {crm}, from public pages.',
      { skill: `${crm}/skills/crm-enrich-companies`, name, link: `${crm}/o/${this.object()}/${r['id']}`, crm });
    navigator.clipboard.writeText(line).then(() => this.toasts.show(t('agent.copied', 'Copied. Paste it into your AI agent.')));
  }

  protected clone(r: Rec) {
    const o = this.o()!, copy: Rec = {};
    for (const f of o.fields) {
      if (!this.api.editable(o, f) || r[f.name] == null || f.name.startsWith('owner_')) continue;
      copy[f.name] = r[f.name];
      if (f.type === 'lookup') { copy[f.name + '.name'] = r[f.name + '.name']; copy[f.name + '.object'] = r[f.name + '.object']; }
    }
    this.shell.new(o.name, copy);
  }

  /** Email Opt Out, from the menu as from the field: no mail of any kind goes to them while it is on, and their changes keep who turned it and when. */
  protected async optOut(was: Rec, label: string) {
    const on = !was['has_opted_out_of_email'];
    try {
      this.rec.set(await this.api.change(this.object(), was['id'], { has_opted_out_of_email: on }, { has_opted_out_of_email: was['has_opted_out_of_email'] ?? false }));
      this.toasts.show(on ? t('record.opted_out', '{label} is on: no mail goes to {name}', { label, name: this.title() }) : t('record.opted_in', '{label} is off: {name} can be mailed again', { label, name: this.title() }));
      this.load();
    } catch (e) {
      this.toasts.show(refusal(e).lines.map(l => l.text).join(' '));
    }
  }
  protected async follow() {
    const on = !this.following();
    this.following.set(on);
    try {
      await this.api.follow(this.object(), +this.id(), on);
      this.toasts.show(on ? 'Following' : 'No longer following');
      this.tick.update(n => n + 1);
    } catch (e) {
      this.following.set(!on);
      this.toasts.show(refusal(e).lines[0].text);
    }
  }

  /** The record's open tasks its owner has: handed over with it unless the person says not, as Salesforce's transfer does. */
  protected readonly openTasks = signal<number[]>([]);
  protected readonly moveTasks = signal(true);

  /** Hand over: the caret starts where the new owner is found. */
  protected startHand() {
    this.held.set({});
    this.owning.set(true);
    this.openTasks.set([]);
    this.moveTasks.set(true);
    const r = this.rec()!, about = ['lead', 'contact'].includes(this.object()) ? 'who_id' : 'what_id';
    if (this.api.object('task') && r['owner_id'] != null) this.api.list('task', { scope: 'all', fields: ['subject'], limit: 200, filters: [{ field: about, op: '=', value: r['id'] }, { field: 'completed_at', op: 'blank' }, { field: 'owner_id', op: '=', value: r['owner_id'] }] })
      .then(p => this.openTasks.set(p.records.map(x => x['id'])), () => this.openTasks.set([]));
    setTimeout(() => document.getElementById('newowner')?.focus());
  }

  /**
   * Handed over at once on screen, with Undo: the change is held for the toast's moment, so the
   * new owner is told only once it has gone. One handed to someone whose records the person may
   * not read then leaves for the list, if they are still on it.
   */
  protected changeOwner() {
    const was = this.rec()!, to = this.held(), o = this.o()!, id = was['id'], name = String(to['owner_id.name'] ?? ''), tasks = this.moveTasks() ? this.openTasks() : [];
    const here = () => this.object() === o.name && this.rec()?.['id'] === id, record = this.title();
    this.owning.set(false);
    this.rec.set({ ...was, ...to });
    this.toasts.show(t('record.handed', 'Handed to {name}', { name }), {
      undo: () => { if (here()) this.rec.set(was); },
      commit: async () => {
        const got = await this.api.change(o.name, id, { owner_id: to['owner_id'] }, { owner_id: was['owner_id'] });
        if (tasks.length) await this.api.bulk('task', tasks, { values: { owner_id: to['owner_id'] } });
        if (got['out_of_sight']) {
          this.api.forget(id);
          this.toasts.show(t('record.handed_away', '{name} has {record} now', { name, record }));
          if (here()) this.router.navigate(['/o', o.name]);
        } else if (here()) {
          this.rec.set(got);
          this.load();
        }
      },
    });
  }

  protected async remove() {
    const r = this.rec()!, o = this.o()!;
    this.deleting.set(false);
    try {
      await this.api.remove(o.name, r['id']);
      this.api.forget(r['id']);
      this.toasts.show(`Deleted ${quote(this.title())}`, { undo: async () => { await this.api.restore(r['id']); this.router.navigate(['/o', o.name, r['id']]); } });
      this.router.navigate(['/o', o.name]);
    } catch (e) {
      this.toasts.show(refusal(e).lines.map(l => l.text).join(' '));
    }
  }
}
