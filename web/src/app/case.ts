import { NgTemplateOutlet } from '@angular/common';
import { again } from './base/again';
import { Component, ElementRef, ViewEncapsulation, afterRenderEffect, computed, effect, inject, input, signal, untracked, viewChild } from '@angular/core';
import { Title } from '@angular/platform-browser';
import { Router, RouterLink } from '@angular/router';
import { Api, Rec, Stage, linkedApps, refusal } from './base/api';
import { FileInfo, Past, Present, Reader, RecordApi, RelatedList } from './base/record/api';
import { AccountSummary, SalesApi } from './sales-api';
import { app } from './base/manifest';
import { About } from './base/record/about';
import { Dialog, RecordForm } from './base/form/form';
import { called, dayTime, daysTo, first, isoDay, list, nowIn, since, span, timeOf, toDate, when, zoneLabel } from './base/format';
import { KeyRow, Keys, statusKey, told, typing } from './base/marks/keys';
import { Clock, Count, Face, FileMark, Glyph, HeldClock, Info, Late, Meaning, Met, Priority, Rated, SkillMark, Status, Tile, Was } from './base/marks/marks';
import { Lookup } from './base/form/input';
import { LinkedApi, There } from './base/linked/api';
import { BoundLines } from './base/linked/bound';
import { RecordTalk } from './base/linked/talk';
import { Escalate } from './crm/escalate';
import { CasePick, Merge } from './crm/merge';
import { Pop } from './base/marks/pop';
import { RunFlow } from './base/record/run-flow';
import { CaseAbout } from './crm/record/case';
import { Read } from './base/editor/read';
import { ReplyDock } from './crm/reply';
import { Split } from './crm/split';
import { Answer, CaseRef, CaseSkill, Clock as Promised, Handing, Links, Place, Routed, Said, SkillType, Support, Waits, counted, dated, drawn, failed, practice, pressing, soon, waited } from './crm/support';
import { Part, parts, slot, t } from './base/i18n';
import { BytesPipe, Toasts, quote } from './ui';

interface Seg { t: string; href?: string; at?: boolean }
/** One line of the conversation: a day, a message of one of the three kinds, or something that happened. */
interface Entry {
  key: string; at: string; kind: 'day' | 'customer' | 'reply' | 'note' | 'event' | 'rating';
  label?: string; item?: Said; who?: string; face?: string; lead?: Seg[]; quoted?: string; to?: Stage; from?: string; via?: { glyph: Meaning; label: string };
  glyph?: Meaning; text?: string; was?: Stage; now?: Stage; change?: { label: string; old: string; now: string }; answer?: Answer; fresh?: boolean;
  /** A line naming another case: its words, the case's place among them, and the case. */
  parts?: Part[]; go?: { id: number; label: string }; issue?: { label: string; href?: string };
  /** The time said, where it is not the time the line stands at; and the line that stands first, whenever it happened. */
  when?: string; first?: boolean;
}
const byTime = (a: Said, b: Said) => (a.occurred_at < b.occurred_at ? -1 : a.occurred_at > b.occurred_at ? 1 : a.id - b.id);
const views: Record<string, string> = { mine: 'Mine', unassigned: 'Unassigned', open: 'All open', breaching: 'At risk', fixed: 'Fix is out', solved: 'Recently solved' };
const origins: Record<string, Meaning> = { Email: 'mail', Web: 'web', Phone: 'call', Chat: 'chat' };
/** The cases this agent handed out of their own sight, with whom each went to: coming back to one says so. */
function handed(id: number, to?: string): string | undefined {
  const all: Record<number, string> = JSON.parse(sessionStorage.getItem('crm.handed') ?? '{}');
  if (to !== undefined) sessionStorage.setItem('crm.handed', JSON.stringify({ ...all, [id]: to }));
  return to ?? all[id];
}

/**
 * A message's words: links are links, a colleague named in a note stands out. An article put
 * in is its title on a line, then its path at the help center: the title is the link.
 */
function segs(text: string, names: string[] = []): Seg[] {
  const out: Seg[] = [], named = names.map(n => '@' + n.replace(/[.*+?^${}()|[\]\\]/g, '\\$&'));
  const find = new RegExp(`^([^\\n:]{1,160}): (/help/articles/\\S+)$|(https?://[^\\s<>"]*[^\\s<>".,;:!?)]|(?<![^\\s(])/help/[^\\s<>"]*[^\\s<>".,;:!?)])${named.length ? `|(${named.join('|')})` : ''}`, 'gm');
  let last = 0;
  for (let m = find.exec(text); m; m = find.exec(text)) {
    if (m.index > last) out.push({ t: text.slice(last, m.index) });
    out.push(m[1] ? { t: m[1], href: m[2] } : m[3] ? { t: m[3].startsWith('/') ? 'the article' : m[3], href: m[3] } : { t: m[4], at: true });
    last = find.lastIndex;
  }
  return last < text.length ? [...out, { t: text.slice(last) }] : out;
}
/** What a mail quotes of the one before is folded under its own words. */
function fold(body: string): [string, string] {
  const lines = body.split('\n'), at = lines.findIndex((l, i) => l.startsWith('>') || (/^On .+ wrote:$/.test(l.trim()) && (lines.slice(i + 1).find(x => x.trim()) ?? '').startsWith('>')));
  return at < 1 ? [body, ''] : [lines.slice(0, at).join('\n').trimEnd(), lines.slice(at).join('\n')];
}

/**
 * A case: the screen a support agent lives in. The conversation in the middle, oldest first,
 * and only it scrolls; the reply dock at its foot; the customer beside. Whose it is, the
 * menu and Next with the case's place in the view the agent came from stand over the
 * subject. What others do arrives as it happens: who is looking, who is writing, a reply
 * that lands, and none of it touches what is being typed.
 */
@Component({
  selector: 'app-case',
  styleUrls: ['./base/record/record.css', './crm/case.css'],
  encapsulation: ViewEncapsulation.None,
  imports: [About, BoundLines, BytesPipe, CasePick, Clock, Count, Dialog, Escalate, Face, FileMark, Glyph, HeldClock, Info, Keys, Late, Lookup, Merge, Met, NgTemplateOutlet, Pop, Priority, Rated, Read, RecordForm, RecordTalk, ReplyDock, RouterLink, RunFlow, SkillMark, Split, Status, Tile, Was],
  host: { class: 'cs', '[class.side]': 'tab() === "customer"', '(document:keydown)': 'keyed($event)' },
  template: `
    <div class="cs-bar">
      <a class="back" [routerLink]="['/o', 'case']" [queryParams]="view() ? { view: view() } : {}"><app-i m="back" [s]="14" [b]="true" />{{ viewName() }}</a>
      <!-- What Send and next did, on the case it was done to, a press away from the one it went on to. -->
      @if (did(); as d) {@if (d.id !== +id()) {<a class="cs-did" [routerLink]="['/o', 'case', d.id]" [queryParams]="view() ? { view: view() } : {}" [title]="d.words"><app-i m="undo" [s]="14" /><span>{{ d.words }}</span></a>}}
      <span class="grow"></span>
      @if (place(); as p) {<ng-container *ngTemplateOutlet="nav; context: { $implicit: p }" />} @else if (view() && !rec() && !problem()) {<span class="skel cs-navs"></span>}
      <app-keys [keys]="keys" />
    </div>
    <ng-template #nav let-p>
      <span class="cs-nav" aria-label="Place in the view">
        <a class="btn sm icon quiet" [class.off]="!p.previous_id" [attr.aria-disabled]="!p.previous_id" [routerLink]="['/o', 'case', p.previous_id || id()]" [queryParams]="{ view: view() }" aria-label="Previous case" title="Previous case"><app-i m="back" [s]="16" /></a>
        <span class="meta">{{ p.here ? t('case.place', '{here} of {count}', { here: p.here, count: p.count }) : t('case.left', '{count} left', { count: p.count }) }}</span>
        <a class="btn sm icon quiet" [class.off]="!p.id" [attr.aria-disabled]="!p.id" [routerLink]="['/o', 'case', p.id || id()]" [queryParams]="{ view: view() }" aria-label="Next case" title="Next case"><app-i m="go" [s]="16" /></a>
      </span>
    </ng-template>
    <ng-template #undelivered let-i let-words="words" let-why="why">
      <span class="cs-fail"><app-late [title]="why">{{ words }}</app-late>
        @if (may()) {
          <span class="cs-acts">
            <button type="button" class="cs-act" [disabled]="resending()" (click)="resend(i)">{{ t('case.try_again', 'Try again') }}</button>
            @if (who()?.id; as c) {<a class="cs-act" [routerLink]="['/o', 'contact', c]">{{ t('case.check_address', 'Check the address') }}</a>} @else {<button type="button" class="cs-act" (click)="editing.set(true)">{{ t('case.check_address', 'Check the address') }}</button>}
          </span>
        }
      </span>
    </ng-template>
    @if (rec(); as r) {
      <header class="cs-t">
        <app-tile object="case" size="lg" />
        <div>
          <h1>{{ r['subject'] || 'No subject' }}</h1>
          <!-- One line: its number, status, priority, whose it is, and its promises, each said here and nowhere else. -->
          <div class="cs-sub">
            <span>{{ called(r['number']) }}</span>
            @if (may() && !r['merged_into_id']) {
              <button type="button" class="stbtn" #sb aria-haspopup="menu" [attr.aria-label]="'Status: ' + r['stage_id.name'] + '. Change'" (click)="statuses.toggle(sb)"><app-status [tone]="api.tone(r['stage_id'])">{{ r['stage_id.name'] }}</app-status><app-i m="opens" [s]="12" [b]="true" /></button>
            } @else {
              <app-status [tone]="api.tone(r['stage_id'])">{{ r['stage_id.name'] }}</app-status>
            }
            @if (again(); as a) {<span class="cs-again" [title]="a.about"><app-i m="refresh" [s]="12" [b]="true" />{{ t('case.reopened', 'Reopened') }}</span>}
            <!-- Priority changes where it is shown, as the status beside it does; a Normal case shows it too, where it may be changed. -->
            @if (may() && !r['merged_into_id']) {
              <button type="button" class="stbtn cs-pr" #pb aria-haspopup="menu" [attr.aria-label]="t('case.priority_change', 'Priority: {level}. Change', { level: r['priority'] ?? 'Normal' })" (click)="pickPriority(pb)"><app-priority [level]="r['priority'] ?? 'Normal'" /><span>{{ r['priority'] ?? 'Normal' }}</span><app-i m="opens" [s]="12" [b]="true" /></button>
            } @else if (r['priority'] && r['priority'] !== 'Normal') {
              <span class="cs-pr"><app-priority [level]="r['priority']" /><span aria-hidden="true">{{ r['priority'] }}</span></span>
            }
            @if (owner(); as ow) {
              <span class="cs-whose">
                @if (may()) {
                  <button type="button" class="cs-own" #ob aria-haspopup="dialog" [attr.aria-label]="'Owner: ' + ow.name + '. Hand over'" [title]="t('case.hand_over', 'Hand over')" (click)="handOpen(ob)"><app-face [name]="ow.face" size="sm" [team]="ow.team" /><span>{{ ow.person ?? ow.name }}</span>@if (ow.person && ow.teamName) {<span class="cs-team">{{ ow.teamName }}</span>}<app-i m="opens" [s]="12" [b]="true" /></button>
                } @else {
                  <span class="cs-own" [attr.aria-label]="'Owner: ' + ow.name"><app-face [name]="ow.face" size="sm" [team]="ow.team" /><span>{{ ow.person ?? ow.name }}</span>@if (ow.person && ow.teamName) {<span class="cs-team">{{ ow.teamName }}</span>}</span>
                }
                @if (may() && canTake()) {<button type="button" class="btn sm cs-take" [class.hide-phone]="r['owner_id'] != null" (click)="take()">{{ t('case.take', 'Take') }}</button>}
              </span>
            }
            <!-- What it needs of whoever takes it, and while nobody can yet, what it waits for. -->
            @if (routed(); as rt) {
              @if (rt.waits && r['owner_id'] == null) {<span class="cs-waits">{{ waitsSaid(rt.waits) }}</span>}
              @if (may() && !r['merged_into_id'] && (rt.skills.length || hasSkills())) {
                <button type="button" class="stbtn cs-skills" #kb aria-haspopup="menu" [attr.aria-label]="t('case.skills_change', 'Skills it needs: {skills}. Change', { skills: skillsSaid() })" (click)="skillPop.toggle(kb)">
                  @for (k of rt.skills; track k.skill) {<app-skill [title]="dropSaid(k)">{{ skillName(k.skill) }}</app-skill>} @empty {<span class="cs-addsk"><app-i m="add" [s]="12" [b]="true" />{{ t('case.skills', 'Skills') }}</span>}
                  <app-i m="opens" [s]="12" [b]="true" />
                </button>
              } @else {
                @for (k of rt.skills; track k.skill) {<app-skill [title]="dropSaid(k)">{{ skillName(k.skill) }}</app-skill>}
              }
            }
            <!-- Its promises, and one press away the response time that set them: what was promised, and from when. -->
            @if (clocks().length) {
              <button type="button" class="stbtn cs-prom" #cb aria-haspopup="dialog" [attr.aria-label]="t('case.rule_open', 'Its promises, set by {rule}', { rule: rule() })" (click)="openRules(cb)">
                <!-- The chevron goes with the last promise, so a phone that wraps them never leaves it on a line alone. -->
                @for (c of pressing(); track c.metric; let last = $last) {
                  @switch (c.d.state) {
                    @case ('late') {<app-late class="cs-late">{{ c.d.words }}@if (last) {<app-i class="cs-opens" m="opens" [s]="12" [b]="true" />}</app-late>}
                    @case ('stopped') {<app-held>{{ c.d.words }}@if (last) {<app-i class="cs-opens" m="opens" [s]="12" [b]="true" />}</app-held>}
                    @default {<app-clock [p]="c.d.p" [soon]="c.d.soon">{{ c.d.words }}@if (last) {<app-i class="cs-opens" m="opens" [s]="12" [b]="true" />}</app-clock>}
                  }
                } @empty {@if (replied(); as d) {
                  @if (d.over) {<span>{{ d.words }}</span>} @else {<app-met>{{ d.words }}</app-met>}
                }<app-i m="opens" [s]="12" [b]="true" />}
              </button>
            }
          </div>
        </div>
        <button type="button" class="btn icon cs-more" #mb aria-label="More: Hand over, Follow, Merge, Their page, Edit, Delete" aria-haspopup="menu" (click)="menu.toggle(mb)"><app-i m="more" /></button>
      </header>
      <nav class="rtabs cs-tabs" aria-label="Sections">
        <a href="" [class.on]="tab() === 'talk'" (click)="$event.preventDefault(); tab.set('talk')">{{ t('case.tab_talk', 'Conversation') }}</a>
        <a href="" [class.on]="tab() === 'customer'" (click)="$event.preventDefault(); tab.set('customer')">{{ t('case.tab_customer', 'Customer') }}@if (twins().length) {<app-count [n]="twins().length" tone="soon" [title]="t('case.twins', 'Possible duplicates')" />}</a>
        @if (place(); as p) {<ng-container *ngTemplateOutlet="nav; context: { $implicit: p }" />}
      </nav>

      <div class="cs-b">
        <div class="cs-main">
        @if (linkedApps().length && phone && tab() === 'talk') {@defer (on idle) {<app-talk class="card brief" object="case" [id]="r['id']" />}}
        <div class="cs-talkw" [class.runs-on]="above()" [class.runs-under]="under()">
          <!-- It opens at the newest whole message: what came before is above, a press or a scroll away. -->
          <!-- Where the day's own line of the first message shown is out of sight above it, that line stands at the top, the pill beside its name. -->
          @if (dayed(); as d) {
            <div class="cs-day cs-dayup"><span>{{ d }}</span>@if (before(); as n) {<ng-container *ngTemplateOutlet="upper; context: { $implicit: n }" />}</div>
          } @else if (before(); as n) {<ng-container *ngTemplateOutlet="upper; context: { $implicit: n }" />}
          <ng-template #upper let-n><button type="button" class="cs-upper" (click)="up(talk)"><app-i m="sorted-up" [s]="14" [b]="true" />{{ t('case.before', '{n} earlier', { n }) }}</button></ng-template>
          <div class="cs-talk" #talk role="log" aria-label="Conversation" (scroll)="scrolled(talk)">
            @if (earlier()) {<button type="button" class="cs-earlier" [disabled]="paging()" (click)="older(talk)"><app-i m="folds" [s]="14" [b]="true" />{{ t('common.earlier', 'Earlier') }}</button>}
            @for (e of feed(); track e.key) {
              @switch (e.kind) {
                @case ('day') {<div class="cs-day">{{ e.label }}</div>}
                @case ('event') {
                  <div class="cs-ev">
                    @if (e.glyph) {<app-i [m]="e.glyph" [s]="14" />}
                    @if (e.parts) {<span>@for (p of e.parts; track $index) {@if (p.slot && e.issue; as is) {@if (is.href) {<a [href]="is.href">{{ is.label }}</a>} @else {{{ is.label }}}} @else if (p.slot) {<a [routerLink]="['/o', 'case', e.go!.id]">{{ e.go!.label }}</a>} @else {{{ p.text }}}}</span>} @else {<span>{{ e.text }}</span>}
                    @if (e.now) {@if (e.was) {<app-status [tone]="api.tone(e.was.id)">{{ e.was.name }}</app-status><app-i m="then" [s]="12" [b]="true" />}<app-status [tone]="api.tone(e.now.id)">{{ e.now.name }}</app-status>}
                    @if (e.change; as c) {<span>{{ c.label }}</span><app-was [old]="c.old">{{ c.now }}</app-was>}
                    <time>{{ e.when ?? time(e.at) }}</time>
                  </div>
                }
                @case ('rating') {
                  <div class="cs-ev"><app-rated [bad]="!e.answer!.is_good">{{ e.answer!.is_good ? t('case.rated_good', 'Rated Good') : t('case.rated_bad', 'Rated Bad') }}</app-rated>@if (e.answer!.remark) {<q>{{ e.answer!.remark }}</q>}<time>{{ time(e.at) }}</time></div>
                }
                @default {
                  <article class="cs-m" [class.theirs]="e.kind === 'customer'" [class.ours]="e.kind === 'reply'" [class.inner]="e.kind === 'note'" [class.fresh]="e.fresh" [attr.aria-label]="(e.kind === 'note' ? 'Internal note by ' : e.kind === 'reply' ? 'Reply by ' : 'From ') + e.who">
                    <!-- A face at the outer corner of each: who spoke last reads from the edges. -->
                    @if (e.face) {<app-face [name]="e.face" size="sm" />} @else {<span class="cs-auto"><app-i m="flow" [s]="14" /></span>}
                    <div class="cs-who">
                      <b>{{ e.who }}</b><time>{{ time(e.at) }}</time>
                      @if (e.via; as v) {<span class="cs-via"><app-i [m]="v.glyph" [s]="14" />{{ v.label }}</span>}
                      @if (e.kind === 'note' && e.item) {@if (linked.notes()[e.item.id]; as on) {<a class="cs-on" [href]="on.address">{{ t('timeline.on', 'on {what}', { what: on.key || on.title }) }}</a>} @else if (linked.sent()[e.item.id]; as app) {<span>{{ t('timeline.sent', 'said in {app} too', { app }) }}</span>}}
                      @if (e.from) {<span>{{ t('case.from_case', 'from {number}', { number: e.from }) }}</span>}
                      @if (e.to; as st) {<span class="cs-moved">@if (e.was; as w) {<app-status [tone]="api.tone(w.id)">{{ w.name }}</app-status>}<app-i m="then" [s]="12" [b]="true" /><app-status [tone]="api.tone(st.id)">{{ st.name }}</app-status></span>}
                      @if (e.kind === 'customer' && e.item && e.item.case_id === r['id'] && splittable()) {<button type="button" class="btn sm icon quiet cs-mm" #mb2 aria-haspopup="menu" [attr.aria-label]="t('case.message_more', 'More: Split into a new case')" (click)="messageMenu(mb2, e.item)"><app-i m="more" [s]="16" /></button>}
                    </div>
                    <div class="cs-say">
                      @if (e.kind === 'note') {<app-i m="internal" [s]="16" />}
                      <div>@if (e.item?.doc; as doc) {<app-read [doc]="doc" />} @else {<p>@for (s of e.lead; track $index) {@if (s.href) {<a [href]="s.href" target="_blank" rel="noopener">{{ s.t }}</a>} @else if (s.at) {<span class="at">{{ s.t }}</span>} @else {{{ s.t }}}}</p>}@if (e.quoted) {@if (unfolded().has(e.key)) {<p class="cs-q">{{ e.quoted }}</p>} @else {<button type="button" class="cs-quoted" aria-label="Show what it quotes" title="Show what it quotes" (click)="unfold(e.key)"><app-i m="more" [s]="14" /></button>}}
                        <!-- A picture is shown where it arrived, in the words it came with. -->
                        @for (f of filed(e); track f.id) {@if (shown(f)) {<a class="cs-pic" [href]="'/api/files/' + f.id" target="_blank" rel="noopener" [title]="f.name"><img class="cs-img" [src]="'/api/files/' + f.id" [alt]="f.name" (error)="unshown(f.id)" (load)="drew()" /></a>}}
                      </div>
                    </div>
                    @if (attached(e).length) {
                      <div class="cs-files">
                        @for (f of attached(e); track f.id) {<a class="cs-file" [href]="'/api/files/' + f.id" target="_blank" rel="noopener"><app-file [name]="f.name" /><span>{{ f.name }}</span><span class="meta">{{ f.size | bytes }}</span></a>}
                      </div>
                    }
                    <!-- How a reply reached the customer is said under it only when it is not how replies go now, or when it did not arrive. -->
                    @if (e.kind === 'reply') {
                      @switch (told(e.item!)) {
                        @case ('practice') {<span class="cs-road" [title]="practice"><app-i m="mail" [s]="12" />{{ t('case.practice', 'Practice mailbox') }}</span>}
                        @case ('sent') {<span class="cs-road" [title]="t('case.mailed_about', 'Sent to the customer by mail')"><app-i m="mail" [s]="12" />{{ t('case.mailed', 'Mailed') }}</span>}
                        @case ('waiting') {<span class="cs-road" [title]="t('case.sending_about', 'Goes out by mail within a minute')"><span class="dots"><i></i><i></i><i></i></span>{{ t('case.sending', 'Sending') }}</span>}
                        @case ('failed') {<ng-container *ngTemplateOutlet="undelivered; context: { $implicit: e.item, words: t('case.not_delivered', 'Not delivered'), why: t('case.not_delivered_about', 'The mail did not go out. The customer can still read it on their page.') }" />}
                        @case ('bounced') {<ng-container *ngTemplateOutlet="undelivered; context: { $implicit: e.item, words: t('case.bounced', 'Bounced'), why: t('case.bounced_about', 'Their mail server sent it back: the address may be wrong. The customer can still read it on their page.') }" />}
                        @case ('page') {<span class="cs-road" [title]="t('case.page_about', 'Not sent by mail. The customer reads it on their page.')"><app-i m="web" [s]="12" />{{ t('case.their_page', 'On their page') }}</span>}
                      }
                    }
                  </article>
                }
              }
            } @empty {
              @if (talked()) {<p class="cs-ev"><span>{{ t('case.nothing_said', 'Nothing has been said yet') }}</span></p>}
            }
          </div>
          @if (unseen()) {<button type="button" class="cs-newer" (click)="bottom(true)"><app-i m="sorted-down" [s]="14" [b]="true" />{{ t('case.new_message', 'New message') }}</button>}
        </div>
        <div class="cs-foot">
          <!-- The dock's top edge: who waits on an answer and for how long, and who else is here. -->
          <div class="cs-here" [class.clash]="here().clash" [attr.role]="here().clash ? 'alert' : null" aria-live="polite">
            @if (!here().clash && waiting(); as w) {<span class="cs-wait" [title]="w.about"><app-face [name]="w.name" size="sm" />{{ w.words }}</span>}
            @if (takes() && !here().words) {<span class="cs-takes">{{ t('case.takes', 'Answering takes it') }}</span>}
            @if (here().words) {
              @if (!here().clash) {<span class="grow"></span>}
              @for (p of here().clash ? writers() : present(); track p.id) {<app-face [name]="p.name" size="sm" />}
              @if (here().writing) {<span class="dots"><i></i><i></i><i></i></span>}
              <span>{{ here().words }}</span>
              @if (here().clash && may() && writers()[0]; as w) {
                <span class="grow"></span>
                @if (w.id !== rec()?.['owner_id']) {<button type="button" class="btn sm" (click)="giveTo(w)">Leave it to {{ first(w.name) }}</button>}
              }
            }
          </div>
          @if (may()) {
            @for (k of [r['id']]; track k) {
              <app-reply [kase]="r" [mended]="escalates()" [links]="links()" [customer]="reach()" [onward]="place()?.id ? called(place()!.number ?? '') : ''" [quiet]="hand.open() || merging() || editing() || deleting()" (sent)="sent($event)" (typing)="saying($event)" (followUp)="followingUp.set(true)">
                @if (r['merged_into_id']) {<a merged class="lkv" [routerLink]="['/o', 'case', r['merged_into_id']]"><b>{{ called(r['merged_into_id.name']) }}</b></a>}
              </app-reply>
            }
            <div class="dk-mini">
              <button type="button" class="notef" (click)="write('note')"><app-i m="internal" [s]="18" />{{ t('case.internal_note', 'Internal note') }}</button>
              <button type="button" class="btn primary" (click)="write('reply')"><app-i m="reply" [s]="18" />{{ t('case.reply', 'Reply') }}</button>
            </div>
          } @else {
            <!-- Read, not answered: why there is no reply box, said where it would be. -->
            <p class="cs-ro">{{ t('case.read_only', '{whose} has it now: you can read it and find it, not answer it', { whose: owner()?.name ?? '' }) }}</p>
          }
        </div>
        </div>
        <aside class="cs-side" aria-label="Customer">
          @if (twins().length) {
            <section class="card cs-twins" [attr.aria-label]="t('case.twins', 'Possible duplicates')">
              <div class="card-h"><h2><app-i m="merge" [s]="16" />{{ t('case.twins', 'Possible duplicates') }}</h2><app-info [text]="t('case.twins_about', 'Other open cases from the same customer, with words of the subject in common. Merging folds this case into the one you pick; it can’t be undone.')" /></div>
              @for (c of twins(); track c['id']) {
                <div class="rel-row"><a [routerLink]="['/o', 'case', c['id']]"><span class="t">{{ c['subject'] }}</span><span class="m">{{ called(c['number']) }} · {{ dated(c) }}</span></a><button type="button" class="btn sm" (click)="mergeInto.set(c); merging.set(true)">{{ t('case.merge_into', 'Merge') }}</button></div>
              }
            </section>
          }
          <section class="card cs-cust">
            @if (who(); as c) {
              <div class="rel-row lead">
                <app-face [name]="c.name" size="lg" />
                <div>@if (c.id) {<a class="t" [routerLink]="['/o', 'contact', c.id]">{{ c.name }}</a>} @else {<span class="t">{{ c.name }}</span>}<span class="m">{{ c.title || c.email }}</span></div>
                @if (c.email) {<a class="rbtn" [href]="'mailto:' + c.email" [attr.aria-label]="'Email ' + c.name" [title]="c.email"><app-i m="mail" [s]="18" /></a>}
                @if (c.phone) {<a class="rbtn" [href]="'tel:' + c.phone" [attr.aria-label]="'Call ' + c.name" [title]="c.phone"><app-i m="call" [s]="18" /></a>}
              </div>
            } @else {
              <!-- A customer is added where they are missing: a contact found by name, or made from what was typed. -->
              <div class="rel-row lead"><app-face [name]="null" size="lg" />
                @if (picking()) {
                  <div class="cs-pickc"><label class="sr-only" for="cs-pickc">{{ t('case.contact', 'Contact') }}</label><app-lookup object="contact" for="cs-pickc" [makes]="true" (picked)="$event ? setContact($event.id) : picking.set(false)" (make)="making.set($event)" /></div>
                } @else {
                  <div><span class="t">{{ t('case.no_customer', 'No customer yet') }}</span>@if (may()) {<button type="button" class="lk cs-addc" (click)="pickContact()">{{ t('case.add_a_contact', 'Add a contact') }}</button>}</div>
                }
              </div>
            }
            @if (r['account_id.name']) {
              <a class="rel-row" [routerLink]="['/o', 'account', r['account_id']]"><app-tile object="account" size="sm" /><div><span class="t">{{ r['account_id.name'] }}</span>@if (account()?.account?.['industry'] || account()?.account?.['billing_city']) {<span class="m">{{ [account()!.account['industry'], account()!.account['billing_city']].filter(truthy).join(' · ') }}</span>}</div><app-i m="go" [s]="14" [b]="true" /></a>
            }
            @if (answer(); as a) {
              <div class="cs-rating"><app-rated [bad]="!a.is_good">{{ a.is_good ? t('case.good', 'Good') : t('case.bad', 'Bad') }}<span class="meta">{{ t('case.this_case', 'this case') }}</span></app-rated>@if (a.remark) {<q>{{ a.remark }}</q>}</div>
            }
            @if (rated(); as g) {
              <!-- Their ratings open to which cases they were on and what the customer wrote. -->
              <button type="button" class="rel-row cs-rated" #rb aria-haspopup="dialog" (click)="ratings(rb)"><span class="meta">{{ t('case.their_ratings', 'Their ratings') }}</span><app-rated [bad]="g.good * 2 < g.of">{{ t('case.good_of', '{good} of {of} good', { good: g.good, of: g.of }) }}</app-rated><app-i m="opens" [s]="12" [b]="true" /></button>
            }
          </section>
          @if (tracked()) {
            <section class="card cs-iss" [attr.aria-label]="t('case.issues', 'Issues')" [style.display]="bound.some() || hands() ? null : 'none'">
              <div class="card-h"><h2>{{ t('case.issues', 'Issues') }}</h2>@if (hands()) {
                @if (escalates()) {<button type="button" class="kd" [attr.aria-label]="t('escalate.another', 'Link another issue')" [title]="t('escalate.another', 'Link another issue')" (click)="escalating.set(true)"><app-i m="add" [s]="18" /></button>} @else {<button type="button" class="btn sm" (click)="escalating.set(true)">{{ t('escalate.go', 'Escalate') }}</button>}
              }</div>
              <app-bound #bound object="case" [id]="r['id']" />
            </section>
          }
          @if (linkedApps().length && !(phone && tab() === 'talk')) {@defer (on idle; when phone) {<app-talk class="card" object="case" [id]="r['id']" />}}
          @if (rest().length) {
            <section class="card" aria-label="Other cases">
              <div class="card-h"><h2>{{ t('case.other_cases', 'Other cases') }}</h2><app-count [n]="otherCount() - twins().length" /></div>
              @for (c of rest(); track c['id']) {
                <a class="rel-row" [routerLink]="['/o', 'case', c['id']]"><div><span class="t">{{ c['subject'] }}</span><span class="m">{{ called(c['number']) }} · {{ c['merged_into_id'] === r['id'] ? t('case.merged_here', 'Merged into this case') : c['split_from_id'] === r['id'] ? t('case.split_here', 'Split from this case') : r['split_from_id'] === c['id'] ? t('case.split_source', 'This case was split from it') : dated(c) }}</span></div><span class="end"><app-status [tone]="api.tone(c['stage_id'])">{{ c['stage_id.name'] }}</app-status></span></a>
              }
              @if (otherCount() - twins().length > rest().length && r['contact_id']) {<a class="rel-row cs-all" [routerLink]="['/o', 'contact', r['contact_id']]">{{ t('case.all_their_cases', 'All {n} on {name}’s page', { n: otherCount() + 1, name: first(r['contact_id.name'] ?? '') }) }}</a>}
            </section>
          }
          <app-about [kind]="about" [head]="inHead" [tick]="tick()" [calm]="true" (saved)="rec.set($event)" />
        </aside>
      </div>

      @if (escalating()) {@defer (on immediate) {<app-escalate [kase]="r" (made)="escalated($event)" (closed)="escalating.set(false)" />}}
      @if (merging()) {<app-merge [from]="r" [into]="mergeInto()" [offer]="offerable()" (closed)="merging.set(false); mergeInto.set(undefined)" (merged)="merged($event)" />}
      @if (followingUp()) {<app-record-form object="case" [preset]="followUp(r)" [open]="true" (openChange)="followingUp.set(false)" (saved)="followed($event)" />}
      @if (splitting(); as m) {<app-split [kase]="r" [messages]="from(m)" [opening]="opening()" [teams]="teams()" [people]="readers()" (made)="split($event)" (closed)="splitting.set(undefined)" />}
      @if (making(); as name) {<app-record-form object="contact" [preset]="newContact(r, name)" [open]="true" (openChange)="making.set(undefined)" (saved)="setContact($event['id'])" />}
      <app-record-form object="case" [rec]="r" [(open)]="editing" (saved)="rec.set($event); load()" />
      <app-dialog [open]="deleting()" (closed)="deleting.set(false)">
        <h2 head>Delete {{ quote(r['subject'] ?? '') }}?</h2>
        <div class="dialog-body"><p>It goes to the Recycle Bin with its conversation, and can be restored from there.</p></div>
        <footer class="dialog-foot"><button type="button" class="btn quiet" (click)="deleting.set(false)">Cancel</button><button type="button" class="btn primary" (click)="remove()">Delete</button></footer>
      </app-dialog>
    } @else if (problem(); as p) {
      <div class="state" [attr.role]="p.gone ? null : 'alert'">
        @if (p.gone) {<span class="ghost" aria-hidden="true"><app-tile object="case" size="lg" /><i></i><i></i></span>} @else {<span class="lg"><app-i m="failed" [s]="24" /></span>}
        @if (p.to) {
          <h2>{{ t('case.has_it_now', '{name} has this case now', { name: p.to }) }}</h2><p>{{ t('case.no_longer_yours', 'It’s no longer yours to see.') }}</p>
        } @else {
          <h2>{{ p.gone ? 'There’s no such case' : 'The case didn’t load' }}</h2><p>{{ p.gone ? 'It may have been deleted, or it isn’t yours to see.' : p.text }}</p>
        }
        @if (p.gone) {<a class="btn" [routerLink]="['/o', 'case']">All cases</a>} @else {<button type="button" class="btn" (click)="load()"><app-i m="refresh" [s]="18" />Try again</button>}
      </div>
    } @else {
      <!-- What is coming, at its size: the head with its line of marks, the tabs on a phone, the conversation, the dock and the customer beside. -->
      <header class="cs-t cs-skel" role="status" aria-label="Loading"><app-tile object="case" size="lg" /><div><span class="skel cs-skh"></span><div class="cs-sub"><span class="skel" [style.width.px]="34"></span><span class="skel cs-skp"></span><span class="skel cs-skf"></span><span class="skel" [style.width.px]="92"></span></div></div><span class="skel cs-skm"></span></header>
      <nav class="rtabs cs-tabs" aria-hidden="true"><a class="on">{{ t('case.tab_talk', 'Conversation') }}</a><a>{{ t('case.tab_customer', 'Customer') }}</a></nav>
      <div class="cs-b">
        <div class="cs-main"><div class="cs-talkw"><div class="cs-talk">@for (w of [38, 52, 30]; track w; let i = $index) {<span class="skel block cs-skb" [style.width.%]="w" [style.align-self]="i === 1 ? 'flex-end' : 'flex-start'"></span>}</div></div>
        <div class="cs-foot"><div class="cs-here"></div><span class="skel block cs-skd"></span></div></div>
        <aside class="cs-side"><section class="card skel-c cs-skc"><span class="skel sq lg"></span><span class="skel-col"><span class="skel" [style.width.%]="60"></span><span class="skel" [style.width.%]="40"></span></span></section><section class="card skel-c"><span class="skel" [style.width.%]="30"></span><span class="skel" [style.width.%]="70"></span><span class="skel" [style.width.%]="55"></span></section></aside>
      </div>
    }
    <app-pop #menu role="menu" align="right">
      @if (rec(); as r) {
        @if (may() && !api.cat()?.alone) {<button type="button" role="menuitem" (click)="handOpen(mb()!)"><app-i m="assign" [s]="18" />{{ t('case.hand_over', 'Hand over') }}</button>}
        @if (may() && canTake()) {<button type="button" role="menuitem" class="only-phone" (click)="take()"><app-i m="owner" [s]="18" />{{ t('case.take', 'Take') }}</button>}
        <button type="button" role="menuitem" (click)="follow()"><app-i m="follow" [s]="18" />{{ following() ? 'Unfollow' : 'Follow' }}</button>
        @if (may()) {<button type="button" role="menuitem" (click)="runner.show(mb()!.nativeElement)"><app-i m="by-hand" [s]="18" />{{ t('flow.run_a_flow', 'Run a flow') }}</button>}
        @if (may() && !r['merged_into_id']) {
          <button type="button" role="menuitem" (click)="pickPriority(mb()!.nativeElement)"><app-i m="high" [s]="18" />{{ t('case.priority', 'Priority') }}</button>
          @if (hands()) {<button type="button" role="menuitem" (click)="escalating.set(true)"><app-i m="out" [s]="18" />{{ t('escalate.go', 'Escalate') }}</button>}
          <button type="button" role="menuitem" (click)="merging.set(true)"><app-i m="merge" [s]="18" />Merge</button>
          <button type="button" role="menuitem" (click)="parent.show(mb()!.nativeElement)"><app-i m="link" [s]="18" />{{ r['parent_id'] ? 'Change the parent case' : 'Link to a parent case' }}</button>
        }
        @if (links(); as l) {<a role="menuitem" [href]="l.request" target="_blank" rel="noopener"><app-i m="out" [s]="18" />Their page</a>}
        @if (may()) {<button type="button" role="menuitem" (click)="editing.set(true)"><app-i m="edit" [s]="18" />Edit</button>}
        @if (r['_may']?.delete) {<hr /><button type="button" role="menuitem" (click)="deleting.set(true)"><app-i m="delete" [s]="18" />Delete</button>}
      }
    </app-pop>
    <app-run-flow #runner object="case" [ids]="[+id()]" />
    <!-- A customer's message's menu: beside the message, never over it. -->
    <app-pop #mmenu role="menu" align="side">
      @if (pointed(); as m) {<button type="button" role="menuitem" (click)="splitting.set(m)"><app-i m="split-off" [s]="18" />{{ t('case.split', 'Split into a new case') }}</button>}
    </app-pop>
    <app-pop #priorities role="menu" look="cmenu cs-prs" [label]="t('case.priority', 'Priority')">
      @if (rec(); as r) {
        @for (v of levels(); track v.value) {
          <button type="button" role="menuitem" [class.on]="v.value === (r['priority'] ?? 'Normal')" (click)="prioritize(v.value)">
            <span class="cs-prm"><app-priority [level]="v.value" /></span><span class="cs-prl"><span>{{ v.label }}</span>@if (promises().get(v.value); as w) {<span class="cs-would" [class.late]="w.late">{{ w.words }}</span>}</span>
            @if (v.value === (r['priority'] ?? 'Normal')) {<app-i class="cs-now" m="done" [s]="14" [b]="true" />}
          </button>
        }
      }
    </app-pop>
    <!-- The skills it needs: each a tick, saved as it is pressed. -->
    <app-pop #skillPop role="menu" look="cmenu cs-skillp" [label]="t('case.skills_needs', 'Skills it needs')">
      @if (routed(); as rt) {
        <p class="meta cs-skw">{{ t('case.skills_who', 'Given only to someone who holds every one ticked') }}</p>
        @for (k of skillKinds(); track k.id) {
          <p class="cs-skt">{{ k.name }}</p>
          @for (x of k.skills; track x.id) {
            @if (x.is_active || has(x.id)) {<button type="button" role="menuitemcheckbox" [attr.aria-checked]="has(x.id)" [disabled]="busySkills()" (click)="toggleSkill(x.id)"><app-i m="skill" [s]="16" /><span class="grow">{{ x.name }}</span>@if (has(x.id)) {<app-i m="done" [s]="16" [b]="true" />}</button>}
          }
        }
      }
    </app-pop>
    <app-pop #statuses role="menu">
      @if (rec(); as r) {
        @for (st of statusList(); track st.id) {<button type="button" role="menuitem" [class.on]="st.id === r['stage_id']" (click)="move(st)"><app-status [tone]="api.tone(st.id)">{{ st.name }}</app-status></button>}
      }
    </app-pop>
    <app-pop #hand look="pop cs-hand" align="right" label="Hand over">
      @if (rec(); as r) {
        @if (hand.open()) {
          <form (submit)="$event.preventDefault(); handOver(); hand.close()" (keydown.enter)="handKey($event, hn)">
            <h2 class="cs-hh">{{ t('case.hand_over_to', 'Hand over to') }}</h2>
            @if (teams().length) {
              <span class="cmenu-h">Team</span>
              <div role="radiogroup" aria-label="Team">
                @for (tm of teams(); track tm['id']) {<button type="button" class="opt" role="radio" [class.on]="toTeam() === tm['id']" [attr.aria-checked]="toTeam() === tm['id']" (click)="pickTeam(tm['id'])"><app-face [name]="tm['name']" size="sm" [team]="true" /><span><span class="t">{{ tm['name'] }}</span></span></button>}
              </div>
            }
            <span class="cmenu-h">Person</span>
            <label class="chip pickc"><app-face [name]="api.people().get(toUser() ?? 0)" size="sm" /><select aria-label="A person" #pu (change)="toUser.set(pu.value ? +pu.value : null)" (keydown.escape)="$event.stopPropagation(); pu.blur()"><option value="" [selected]="toUser() == null">{{ toTeam() ? t('case.anyone_in', 'Anyone in {team}', { team: teamName(toTeam()) }) : 'Nobody yet' }}</option>@for (p of readers(); track p.id) {<option [value]="p.id" [selected]="toUser() === p.id">{{ p.name }}</option>}</select><app-i m="opens" [s]="12" [b]="true" /></label>
            <label class="cmenu-h" for="cs-hn">{{ t('case.note_for', 'Note for {name} · only your team sees this', { name: first(api.people().get(toUser() ?? 0) ?? '') || teamName(toTeam()) || t('case.them', 'them') }) }}</label>
            <div class="cs-hn"><app-i m="internal" [s]="14" /><textarea id="cs-hn" rows="2" [placeholder]="t('case.why_handed', 'Why it goes to them, and what was tried')" #hn (input)="handNote.set(hn.value)"></textarea></div>
            @if (sight(); as s) {<p class="cs-sight">{{ s === 'keeps' ? t('case.still_see', 'You’ll still see it, and find it by its number') : t('case.wont_see', 'Once it’s theirs, you won’t see it') }}</p>}
            <div class="pop-f"><button type="button" class="btn quiet sm" (click)="hand.close()">Cancel</button><button class="btn primary sm" [disabled]="toUser() === (r['owner_id'] ?? null) && toTeam() === (r['owner_team_id'] ?? null)">Hand over</button></div>
          </form>
        }
      }
    </app-pop>
    <app-pop #rpop look="pop cs-ratings" align="right" [label]="t('case.their_ratings', 'Their ratings')">
      @if (rpop.open()) {
        <h2 class="cs-hh">{{ t('case.their_ratings', 'Their ratings') }}</h2>
        @for (c of ratedCases(); track c['id']) {
          <a class="rel-row" [routerLink]="['/o', 'case', c['id']]" (click)="rpop.close()">
            <div><span class="t">{{ c['subject'] }}</span><app-rated [bad]="c['satisfaction'] === 'Bad'">{{ c['satisfaction'] === 'Bad' ? t('case.bad', 'Bad') : t('case.good', 'Good') }}</app-rated><span class="m">{{ called(c['number']) }} · {{ dated(c) }}</span>@if (remarks().get(c['id']); as q) {<q>{{ q }}</q>}</div>
          </a>
        }
      }
    </app-pop>
    <app-pop #rulep look="pop cs-rule" align="right" [label]="t('case.rule_title', 'Response time: {rule}', { rule: rule() })">
      @if (rulep.open() && rec(); as r) {
        <h2 class="cs-hh">{{ t('case.rule_title', 'Response time: {rule}', { rule: rule() }) }}</h2>
        <!-- Which hours its clocks count, by name and time zone; the case's own may be changed here. Due times stay in the zone every screen keeps. -->
        @if (clocks()[0]?.in_hours) {
          <div class="cs-hrs">
            <app-i m="date" [s]="16" />
            @if (may() && clocks()[0].is_case_hours && schedules().length > 1) {
              <label class="chip pickc"><select [attr.aria-label]="t('case.hours', 'Business hours')" #hp (change)="setHours(hp.value)">@for (s of schedules(); track s['id']) {<option [value]="s['id']" [selected]="s['id'] === r['business_hours_id']">{{ s['name'] }}</option>}<option value="">{{ t('case.hours_team', 'Its team’s') }}</option></select><app-i m="opens" [s]="12" [b]="true" /></label>
            } @else {
              <b>{{ clocks()[0].hours }}</b>
            }
            <span class="meta">{{ t('case.hours_zone', '{zone} · {time} there', { zone: zoneOf(clocks()[0].time_zone!), time: nowIn(clocks()[0].time_zone!) }) }}</span>
          </div>
          <p class="meta">{{ clocks()[0].time_zone === api.cat()?.company?.time_zone ? t('case.rule_hours_only', 'Counts these hours only: nights, weekends and their holidays don’t count.') : t('case.rule_hours_away', 'Counts these hours only: nights, weekends and their holidays don’t count. Times here are {zone}.', { zone: zoneOf(api.cat()!.company.time_zone) }) }}</p>
        } @else {
          <p class="meta">{{ t('case.rule_all_hours', 'Counts every hour, day and night.') }}</p>
        }
        @for (c of clocks(); track c.metric + c.started_at) {
          <div class="cs-rl">
            <b>{{ t('case.rule_line', '{metric, select, first_reply {First reply} next_reply {Next reply} other {Solved}} within {span}', { metric: c.metric, span: span(c.target_minutes) }) }}</b>
            <span class="meta">{{ t('case.rule_from', '{metric, select, next_reply {Counted from when they wrote, {when}} other {Counted from when the case came in, {when}}}', { metric: c.metric, when: since(c.started_at) }) }}</span>
            <span class="cs-rls">@switch (drawnOf(c).state) {
              @case ('stopped') {{{ t('case.rule_left_paused', '{span} left, paused while it’s {status}', { span: counted(c.left_minutes, c.in_hours), status: r['stage_id.name'] }) }}}
              @case ('running') {{{ t('case.rule_left_due', '{span} left, due {when}', { span: counted(c.left_minutes, c.in_hours), when: dayTime(c.due_at!, true) }) }}}
              @default {{{ drawnOf(c).words }}}
            }</span>
          </div>
        }
        <!-- The marks the head and the queue draw the promises with, said once here as at the foot of the queue. -->
        <p class="cs-rkey" [attr.aria-label]="t('desk.marks', 'What the marks mean')">
          <app-clock [p]="70">{{ t('desk.key_time_counted', 'Time left on the promise, in the hours it counts') }}</app-clock>
          <app-clock [p]="30" [soon]="true">{{ t('desk.key_soon', '{n, plural, one {Due within # hour} other {Due within # hours}}', { n: soonH }) }}</app-clock>
          <app-held>{{ t('desk.key_paused_as', 'Paused: {statuses}', { statuses: paused() }) }}</app-held>
          <app-late>{{ t('case.key_late', 'Late') }}</app-late>
        </p>
        @if (api.me()?.is_admin) {<a class="lk" routerLink="/setup/promises" (click)="rulep.close()">{{ t('case.rule_all', 'Every response time') }}</a>}
      }
    </app-pop>
    <app-pop #parent look="pop cs-parent" align="right" label="Parent case">
      @if (rec(); as r) {
        @if (parent.open()) {
          <app-case-pick [not]="[r['id']]" [offer]="offerable()" (picked)="link($event['id']); parent.close()" />
          @if (r['parent_id']) {<hr /><button type="button" class="dk-new" (click)="link(null); parent.close()"><app-i m="remove" [s]="14" [b]="true" />&nbsp;Unlink from {{ called(r['parent_id.name']) }}</button>}
        }
      }
    </app-pop>
  `,
})
export class CasePage {
  readonly id = input.required<string>();
  /** The queue's view the agent came from: Next and "3 of 12" follow it. */
  readonly view = input<string>();
  /** What to start writing as the case opens: reply or note, from the queue's keys. */
  readonly write_ = input<string>(undefined, { alias: 'write' });
  protected readonly api = inject(Api);
  private readonly records = inject(RecordApi);
  private readonly sales = inject(SalesApi);
  private readonly desk = inject(Support);
  private readonly router = inject(Router);
  private readonly toasts = inject(Toasts);
  private readonly tabTitle = inject(Title);
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef);
  private readonly talkEl = viewChild<ElementRef<HTMLElement>>('talk');
  private readonly dock = viewChild(ReplyDock);
  private readonly keysPop = viewChild(Keys);
  private readonly handPop = viewChild.required<Pop>('hand');
  private readonly priorityPop = viewChild.required<Pop>('priorities');
  /** The case's skills and what it waits for in its team's queue; the kinds of skill, to name and pick them. */
  protected readonly routed = signal<Routed | undefined>(undefined);
  protected readonly skillKinds = signal<SkillType[]>([]);
  protected readonly busySkills = signal(false);
  protected readonly hasSkills = computed(() => this.skillKinds().some(k => k.skills.some(x => x.is_active)));
  protected readonly skillsSaid = computed(() => list((this.routed()?.skills ?? []).map(k => this.skillName(k.skill))) || t('case.skills_none', 'none'));
  protected readonly mb = viewChild<ElementRef<HTMLElement>>('mb');
  protected readonly t = t;
  protected readonly linkedApps = linkedApps;
  protected readonly called = called;
  protected readonly quote = quote;
  protected readonly truthy = (v: unknown) => !!v;
  protected readonly keys: KeyRow[] = [['R', 'Reply'], ['N', 'Internal note'], ['⌘ ↵', 'Send: a reply goes on to the next case, a note stays'], ['⇧ ⌘ ↵', 'Send the other way'], ['', 'Submit as'], ['⌃ ⌥ O', 'Open'], ['⌃ ⌥ P', 'Pending'], ['⌃ ⌥ H', 'On hold'], ['⌃ ⌥ S', 'Solved'],
    ['', 'Go'], ['J', 'Next case'], ['K', 'Previous case'], ['T', 'Take it'], ['U', 'Back to the queue']];
  protected readonly inHead = new Set(['number', 'subject', 'stage_id', 'priority', 'contact_id', 'account_id', 'owner_id', 'owner_team_id', 'description', 'sla_due_at', 'satisfaction', 'merged_into_id', 'split_from_id',
    'customer_replied_at', 'agent_replied_at', 'first_replied_at', 'solved_at', 'closed_at', 'supplied_email', 'supplied_name']);

  protected readonly rec = signal<Rec | undefined>(undefined);
  protected readonly problem = signal<{ gone: boolean; text: string; to?: string } | undefined>(undefined);
  private readonly items = signal<Said[]>([]);
  protected readonly earlier = signal(0);
  protected readonly talked = signal(false);
  protected readonly paging = signal(false);
  private readonly past = signal<Past[]>([]);
  private readonly answers = signal<Answer[]>([]);
  protected readonly clocks = signal<Promised[]>([]);
  /** The business hours a case may count in, read when its promises are first opened. */
  protected readonly schedules = signal<Rec[]>([]);
  protected readonly zoneOf = zoneLabel;
  protected readonly nowIn = nowIn;
  protected readonly links = signal<Links | undefined>(undefined);
  protected readonly place = signal<Place | undefined>(undefined);
  protected readonly present = signal<Present[]>([]);
  private readonly contact = signal<Rec | undefined>(undefined);
  protected readonly account = signal<AccountSummary | undefined>(undefined);
  protected readonly related = signal<RelatedList[] | undefined>(undefined);
  protected readonly others = signal<Rec[]>([]);
  /** How many other cases the customer has, those merged into this one among them: the count their page gives, less this case. */
  protected readonly otherCount = signal(0);
  protected readonly ratedCases = signal<Rec[]>([]);
  protected readonly remarks = signal(new Map<number, string>());
  private readonly ratingsPop = viewChild.required<Pop>('rpop');
  protected readonly rulePop = viewChild.required<Pop>('rulep');
  /** The response time that set the case's promises, by its name. */
  protected readonly rule = computed(() => this.clocks().find(c => c.rule)?.rule ?? '');
  protected readonly drawnOf = drawn;
  protected readonly soonH = soon / 60;
  /** The statuses that pause a case's clocks, by their names. */
  protected readonly paused = computed(() => {
    const [a, b] = this.statusList().filter(st => ['pending', 'on_hold'].includes(st.category)).map(st => st.name);
    return b ? t('desk.band_paused', '{a} and {b}', { a, b }) : a ?? '';
  });
  protected readonly span = span;
  protected readonly counted = counted;
  protected readonly dayTime = dayTime;
  protected readonly since = since;
  protected readonly readers = signal<Reader[]>([]);
  protected readonly teams = signal<Rec[]>([]);
  protected readonly following = signal(false);
  protected readonly tab = signal<'talk' | 'customer'>('talk');
  protected readonly phone = this.api.browser && matchMedia('(max-width: 639.98px)').matches;
  protected readonly tick = signal(0);
  protected readonly merging = signal(false);
  protected readonly escalating = signal(false);
  protected readonly linked = inject(LinkedApi);
  protected readonly tracked = computed(() => linkedApps().some(a => a.slug === 'projects'));
  /** Whether this case is theirs to escalate, and the app it goes to theirs to open. */
  protected readonly hands = computed(() => this.tracked() && this.may() && !this.rec()?.['merged_into_id'] && this.linked.opens('projects'));
  private readonly bound = viewChild<BoundLines>('bound');
  protected readonly escalates = computed(() => !!this.bound()?.shown());
  /** The possible duplicate the merge was asked for from: it starts picked. */
  protected readonly mergeInto = signal<Rec | undefined>(undefined);
  /** What Send and next did, on which case: said in the bar of the one it went on to, a press from it. */
  protected readonly did = signal<{ id: number; words: string } | undefined>(undefined);
  /** For each priority, the promise that would press most under it, and which promise that is: said in the menu before one is picked. */
  protected readonly would = signal(new Map<string, { words: string; late: boolean; is: string }>());
  /** What each priority promises, in the menu's order: one that promises just what the level before it does says so, so the menu shows what a choice would change. */
  protected readonly promises = computed(() => {
    const levels = this.levels(), would = this.would(), out = new Map<string, { words: string; late: boolean }>();
    levels.forEach((v, i) => {
      const w = would.get(v.value), before = i ? would.get(levels[i - 1].value) : undefined;
      if (w) out.set(v.value, before?.is === w.is ? { words: t('case.same_as', 'Same as {level}', { level: levels[i - 1].label }), late: false } : w);
    });
    return out;
  });
  protected readonly editing = signal(false);
  protected readonly followingUp = signal(false);
  /** The customer's message a split starts at, while its sheet is open. */
  protected readonly splitting = signal<Said | undefined>(undefined);
  /** The message whose menu is open. */
  protected readonly pointed = signal<Said | undefined>(undefined);
  private readonly messagePop = viewChild.required<Pop>('mmenu');
  /** The customer's card looks for a contact, in place. */
  protected readonly picking = signal(false);
  /** A new contact being made from the name typed there. */
  protected readonly making = signal<string | undefined>(undefined);
  protected readonly deleting = signal(false);
  protected readonly unfolded = signal(new Set<string>());
  /** Pictures that would not draw: each is its file instead. */
  protected readonly broken = signal(new Set<number>());
  /** The conversation runs on above what is on screen. */
  protected readonly above = signal(false);
  /** More of the conversation runs on below what is in view. */
  protected readonly under = signal(false);
  /** At the newest message, how many messages stand above the first whole one: they are out of sight, never shown cut. */
  protected readonly before = signal(0);
  /** The day of the first message shown, where that day's line is out of sight above it: "N earlier" stands on its line. */
  protected readonly dayed = signal<string | undefined>(undefined);
  /** A message arrived below what is on screen. */
  protected readonly unseen = signal(false);
  private readonly fresh = signal(new Set<number>());
  /** A hand-over a toast still holds back, drawn in the conversation as it will be: its line, and the note that goes with it. */
  private readonly handNow = signal<{ id: number; at: string; to: string; note: string } | undefined>(undefined);
  protected readonly toUser = signal<number | null>(null);
  protected readonly toTeam = signal<number | null>(null);
  protected readonly handNote = signal('');
  /** The clocks are worked out each minute from what the server last said. */
  private readonly minute = signal(0);
  private saidTyping: '' | 'reply' | 'note' = '';
  private loads = 0;
  private pinned = true;
  /** The case was handed to someone else and is no longer the agent's to read: nothing more is asked of it. */
  private away = false;

  protected readonly may = computed(() => !!this.api.object('case')?.may.change && this.rec()?.['_may']?.change !== false);
  protected readonly about = new CaseAbout({ object: signal('case'), rec: this.rec, related: this.related, may: this.may, load: () => this.load() }, this.account);
  protected readonly viewName = computed(() => views[this.view() ?? ''] ?? 'Cases');
  /** Whose it is, as one mark: the person's face, else the team's square, else nobody yet; its name and team are the mark's own words. */
  protected readonly owner = computed(() => {
    const r = this.rec();
    if (!r || this.api.cat()?.alone) return undefined;
    const person = r['owner_id.name'] as string | null, team = r['owner_team_id.name'] as string | null;
    return { face: person ?? team, team: !person && !!team, person, teamName: team, name: [person, team].filter(Boolean).join(' · ') || 'Nobody yet' };
  });
  /** The customer wrote last and waits on an answer: who, and for how long, on the dock's top edge. */
  protected readonly waiting = computed(() => {
    this.minute();
    const r = this.rec(), who = this.who();
    if (!r || !who || !this.talked() || !['new', 'open'].includes(this.api.stage(r['stage_id'])?.category ?? '')) return undefined;
    // By whose the last words are, never by their times, which can be one second: with nothing said yet, theirs as the case was made.
    const last = this.items().filter(i => i.kind === 'customer' || i.kind === 'reply').sort(byTime).at(-1);
    if (last && last.kind !== 'customer') return undefined;
    const theirs = last?.occurred_at ?? (r['created_at'] as string);
    // Today, how long; from an earlier day, since when: a night or a weekend is not time the promise counts, and "2d 18h" beside "late by 30m" reads as a contradiction.
    const words = daysTo(theirs) === 0 ? t('case.waiting', 'waiting {span}', { span: span(Math.max(1, (Date.now() - Date.parse(theirs)) / 60_000)) }) : t('case.waiting_since', 'waiting since {when}', { when: since(theirs) });
    return { name: who.name, words, about: t('case.waiting_about', '{name} wrote last, {when}', { name: first(who.name), when: since(theirs) }) };
  });
  /** Nobody has the case: answering it takes it, said where the answer is written. */
  protected readonly takes = computed(() => this.may() && this.canTake() && this.rec()?.['owner_id'] == null);
  /** How a reply written now would reach the customer: what the dock says once, so a reply says it only when it went another way. */
  private readonly way = computed(() => {
    const l = this.links();
    return !l ? '' : l.mail_system === 'standin' ? 'practice' : l.mail ? 'sent' : 'page';
  });
  protected readonly canTake = computed(() => !this.api.cat()?.alone && this.rec()?.['owner_id'] !== this.api.me()?.id && !this.api.closed('case', this.rec()!));
  protected readonly levels = computed(() => (this.api.field('case', 'priority')?.values ?? []).filter(v => v.is_active));
  protected readonly statusList = computed(() => (this.api.cat()?.pipelines.find(p => p.stages.some(s => s.id === this.rec()?.['stage_id']))?.stages ?? []).filter(s => s.is_active));
  /** The first reply, once it went: how long it took, in the hours that count. */
  protected readonly replied = computed(() => {
    const c = this.clocks().find(x => x.metric === 'first_reply' && x.met_at);
    return c && { ...drawn(c), over: c.is_breached };
  });
  /** The promises still to keep, the one that presses most first: the reply's, and the solution's. Each stops alike while the customer is asked something, so then one says it. */
  protected readonly pressing = computed(() => {
    this.minute();
    const all = pressing(this.clocks()).slice(0, 2).map(c => ({ metric: c.metric, d: drawn(c) }));
    return all.every(c => c.d.state === 'stopped') ? all.slice(0, 1) : all;
  });
  /** Why a solved case is back: the customer wrote, and nobody has answered yet. */
  protected readonly again = computed(() => {
    const r = this.rec(), last = this.past().find(p => p.field === 'stage_id'), cat = (v: unknown) => this.api.stage(+(v as string))?.category ?? '';
    if (!r || !last || cat(last.old_value) !== 'solved' || !['mail', 'customer'].includes(last.through ?? '') || this.api.closed('case', r) || (r['agent_replied_at'] ?? '') > last.changed_at) return undefined;
    return { about: t('case.reopened_about', 'It was solved until {name} wrote again, {when}', { name: first(this.who()?.name ?? '') || t('case.the_customer', 'the customer'), when: since(last.changed_at) }) };
  });
  /** Who the customer is: the contact where it is the agent's to read, else what their mail or the form said. */
  protected readonly who = computed(() => {
    const r = this.rec()!, c = this.contact(), from = this.items().find(i => i.kind === 'customer');
    if (c) return { id: c['id'] as number, name: c['name'] as string, title: c['title'] as string | null, email: c['email'] as string | null, phone: (c['phone'] || c['mobile']) as string | null };
    const name = r['contact_id.name'] || r['supplied_name'] || from?.from_name || from?.from || r['supplied_email'];
    return name ? { id: 0, name: name as string, title: null, email: (r['supplied_email'] || from?.from || null) as string | null, phone: null } : undefined;
  });
  protected readonly reach = computed(() => (this.who()?.email ? { name: this.who()!.name, email: this.who()!.email! } : undefined));
  protected readonly answer = computed(() => this.answers().at(-1));
  /** How the customer's last ratings went, when there is more to say than this case's own. */
  protected readonly rated = computed(() => {
    const all = this.ratedCases();
    return all.length > (this.answer() ? 1 : 0) ? { good: all.filter(c => c['satisfaction'] === 'Good').length, of: all.length } : undefined;
  });
  protected readonly writers = computed(() => this.present().filter(p => p.typing === 'reply'));
  /** The customer's other cases still open whose subjects share a word with this one's: possibly the same matter written twice. */
  protected readonly twins = computed(() => {
    const r = this.rec(), words = (s: unknown) => String(s ?? '').toLowerCase().split(/[^\p{L}\p{N}]+/u).filter(w => w.length > 3), mine = new Set(words(r?.['subject']));
    if (!r || !this.may() || r['merged_into_id']) return [];
    return this.others().filter(c => c['merged_into_id'] !== r['id'] && ['new', 'open', 'pending', 'on_hold'].includes(this.api.stage(c['stage_id'])?.category ?? '') && words(c['subject']).some(w => mine.has(w)));
  });
  /** Their other cases, less those already shown as possible duplicates: none is said twice. */
  /** What may be merged or linked to: their other cases, less those already folded into this one. */
  protected readonly offerable = computed(() => this.others().filter(c => c['merged_into_id'] !== this.rec()?.['id']));
  protected readonly rest = computed(() => this.others().filter(c => !this.twins().includes(c)));
  /** Whether the agent will still see the case once it is handed over: said before it goes, where it changes whose it is. */
  protected readonly sight = computed(() => {
    const me = this.api.me(), r = this.rec(), team = this.toTeam(), user = this.toUser();
    if (!me || !r || user === me.id || (user === (r['owner_id'] ?? null) && team === (r['owner_team_id'] ?? null))) return undefined;
    return me.is_admin || ['read', 'edit'].includes(this.api.object('case')?.default_access ?? '') || (team != null && !!me.teams?.includes(team)) ? 'keeps' : me.roles.includes('manager') ? undefined : 'loses';
  });
  protected readonly first = first;
  /** Who else is here, in one line; a reply being written by someone else is worth a second look before sending one. */
  protected readonly here = computed(() => {
    const all = this.present(), writing = all.filter(p => p.typing), names = (list: Present[]) => list.map(p => first(p.name)).join(' and ');
    if (writing.length) {
      const clash = writing.some(p => p.typing === 'reply');
      return { writing: true, clash, words: clash ? `${names(writing)} ${writing.length > 1 ? 'are' : 'is'} replying to this customer too` : `${names(writing)} ${writing.length > 1 ? 'are' : 'is'} writing a note` };
    }
    return { writing: false, clash: false, words: all.length ? `${names(all)} ${all.length > 1 ? 'are' : 'is'} looking too` : '' };
  });

  /** The conversation as it is drawn: days, the three kinds of message, and what happened between them. */
  protected readonly feed = computed<Entry[]>(() => {
    const r = this.rec();
    if (!r) return [];
    const me = this.api.me()?.id, items = this.items(), out: Entry[] = [], cust = this.who()?.name ?? 'The customer', fresh = this.fresh();
    const stage = (v: unknown) => this.api.stage(+(v as string)), person = (v: unknown) => this.api.people().get(+(v as string)) ?? 'someone';
    const told = new Set<Past>(), mine = this.api.me()?.name;
    // A status set in the same act as a message is said on that message, once: ours as what it was submitted as, the
    // customer's as what their writing did. Where two messages share the moment, the reply has it.
    const movedBy = new Map<number, Past>();
    for (const p of this.past()) {
      if (p.field !== 'stage_id') continue;
      const at = items.filter(i => i.kind !== 'moved' && i.occurred_at === p.changed_at && !movedBy.has(i.id) && (i.kind === 'customer' ? ['mail', 'customer'].includes(p.through ?? '') : p.changed_by === i.created_by));
      const by = at.filter(i => i.kind !== 'note').at(-1) ?? at.at(-1);
      if (by) movedBy.set(by.id, p);
    }
    for (const i of items) {
      // Where a split took one of the customer's messages, a line says where it went, in its place.
      if (i.kind === 'moved') {
        const to = i.moved_to;
        out.push({ key: 'i' + i.id, at: i.occurred_at, kind: 'event', glyph: 'split-off', ...(to?.id ? { parts: parts('case.moved_to', 'Moved to {number}', { number: slot('n') }), go: { id: to.id, label: called(to.number) } } : { text: t('case.moved_away', 'Moved to another case') }) });
        continue;
      }
      // The other case's own line about the merge is said once, by this one's.
      if (i.kind === 'note' && i.case_id !== r['id'] && /^Merged into #\d+\.$/.test(i.body)) continue;
      const merged = /^(?:#\d+ was merged into this case|Merged into #\d+)\.$/.exec(i.body), by = i.created_by === me ? 'You' : (i['created_by.name'] ?? '');
      if (i.kind === 'note' && merged) {
        out.push({ key: 'i' + i.id, at: i.occurred_at, kind: 'event', glyph: 'merge', text: `${by || 'Someone'} merged ${i.body.replace(/^#0*(\d+) was merged into this case\.$/, '#$1 into this case').replace(/^Merged into #0*(\d+)\.$/, 'this into #$1')}` });
        continue;
      }
      const theirs = i.kind === 'customer', moved = movedBy.get(i.id);
      // Only a status is said on the message; a hand-over or a priority made with it keeps its own line.
      for (const p of this.past()) if (p.field === 'stage_id' && p.changed_at === i.occurred_at && (theirs ? p === moved : p.changed_by === i.created_by)) told.add(p);
      const [lead, quoted] = fold(i.body);
      out.push({
        key: 'i' + i.id, at: i.occurred_at, kind: i.kind, item: i, fresh: fresh.has(i.id), quoted,
        who: i.kind === 'customer' ? i.from_name || cust : by || (i.via === 'flow' ? 'Automatic reply' : i.kind === 'note' && i.through ? i.through : 'Us'), lead: segs(lead, (i.mentions ?? []).map(m => m.name)),
        face: i.kind === 'customer' ? i.from_name || cust : i.created_by === me ? mine : (i['created_by.name'] ?? (i.kind === 'note' && i.via !== 'flow' ? i.through?.split(' · ')[0] : undefined)),
        to: moved ? stage(moved.new_value) : undefined, was: moved && theirs ? stage(moved.old_value) : undefined, from: i.case_id !== r['id'] ? this.numbers().get(i.case_id) : undefined,
        via: i.kind === 'customer' ? (i.via === 'email' ? { glyph: 'mail', label: t('case.via_mail', 'by mail') } : { glyph: 'web', label: t('case.via_page', 'on their page') }) : i.via === 'flow' ? { glyph: 'flow', label: t('case.via_flow', 'sent by a flow') } : undefined,
      });
    }
    // What the customer said, where no message of theirs carries it: a case taken by phone starts with it, and so does each case merged into this one.
    for (const c of [...this.absorbed()].reverse().concat(r)) {
      const opening = String(c['description'] ?? '').trim();
      if (opening && !this.earlier() && !items.some(i => i.kind === 'customer' && i.case_id === c['id'] && i.body.trim() === opening) && this.talked()) {
        const origin = origins[c['origin']] ?? 'note';
        out.unshift({ key: 'opening' + c['id'], at: c['created_at'], kind: 'customer', who: cust, face: cust, lead: segs(opening), quoted: '', from: c === r ? undefined : called(c['number']), via: { glyph: origin, label: c['origin'] ? t('case.via_origin', 'by {origin, lower}', { origin: c['origin'] }) : t('case.via_written', 'written down as it was made') } });
      }
    }
    const routes: Entry[] = [];
    for (const p of this.past()) {
      if (told.has(p) || (this.earlier() && p.changed_at < (items[0]?.occurred_at ?? ''))) continue;
      const who = p.changed_by === me ? 'You' : (p['changed_by.name'] ?? ''), key = `h${p.changed_at}${p.field}`;
      if (p.field === 'stage_id' && stage(p.new_value)) {
        const mail = ['mail', 'customer'].includes(p.through ?? '');
        out.push({ key, at: p.changed_at, kind: 'event', text: mail ? `${first(cust)} wrote` : who || (p.through === 'upkeep' ? 'Closed by itself' : 'A flow'), was: stage(p.old_value), now: stage(p.new_value) });
      } else if (p.event === 'routing') {
        routes.push({ key: key + p.new_value, at: p.changed_at, kind: 'event', glyph: 'skill', text: this.routedSaid(JSON.parse(String(p.new_value ?? '{}')), who) });
      } else if (p.field === 'owner_id' && p.through === 'routing' && p.new_value != null) {
        routes.push({ key, at: p.changed_at, kind: 'event', glyph: 'assign', text: t('case.route_given_to', 'Given to {name} once they could take it', { name: +p.new_value === me ? t('case.you_lower', 'you') : person(p.new_value) }) });
      } else if (p.field === 'owner_id') {
        const to = p.new_value == null ? '' : person(p.new_value);
        // Given to a team with nobody on it yet is one act, said once, by the team's line.
        if (!to && this.past().some(q => q.field === 'owner_team_id' && q.new_value != null && q.changed_at === p.changed_at && q.changed_by === p.changed_by)) continue;
        out.push({ key, at: p.changed_at, kind: 'event', glyph: 'assign', text: !to ? `${who || 'A flow'} let it go` : +p.new_value === p.changed_by ? `${who} took it` : `${who || 'A flow'} gave it to ${+p.new_value === me ? 'you' : to}` });
      } else if (p.field === 'owner_team_id' && p.new_value != null) {
        out.push({ key, at: p.changed_at, kind: 'event', glyph: 'assign', text: `${who || 'A flow'} gave it to ${this.teams().find(t => t['id'] === +p.new_value)?.['name'] ?? 'a team'}` });
      } else if (p.field === 'priority') {
        out.push({ key, at: p.changed_at, kind: 'event', text: who || 'A flow', change: { label: 'Priority', old: String(p.old_value ?? 'None'), now: String(p.new_value ?? 'None') } });
      } else if (p.event === 'bond') {
        const it = this.linked.named()[p.id], did = String(p.new_value);
        out.push({ key: 'b' + p.id, at: p.changed_at, kind: 'event', glyph: did === 'made' ? 'out' : 'link', issue: { label: it?.key ?? t('case.an_issue', 'an issue'), href: it?.address },
          parts: parts('case.bond', '{did, select, made {{who} escalated it: {issue}} parted {{who} unlinked {issue}} gone {{issue} was deleted there} back {{issue} is back there} other {{who} linked {issue}}}', { did, who: who || p.through || t('approval.a_flow', 'A flow'), issue: slot('n') }) });
      } else if (p.event === 'split') {
        // Split into another case, said when it was; split from one, said first, as the case begins.
        const into = p.new_value != null, [other, number] = String(into ? p.new_value : p.old_value).split(' '), by = p.changed_by === me ? 'you' : 'other', name = p['changed_by.name'] ?? '';
        const said = into ? parts('case.split_into', '{by, select, you {Split into {number} by you} other {Split into {number} by {who}}}', { by, who: name, number: slot('n') })
          : parts('case.split_from', '{by, select, you {Split from {number} by you} other {Split from {number} by {who}}}', { by, who: name, number: slot('n') });
        out.push({ key, at: p.changed_at, kind: 'event', glyph: 'split-off', parts: said, go: { id: +other, label: number ? called(number) : '#' }, first: !into });
      }
    }
    for (const is of this.bound()?.bound().flatMap(b => b.records) ?? []) for (const end of is.ends ?? []) {
      if (this.earlier() && end.at < (items[0]?.occurred_at ?? '')) continue;
      out.push({ key: `e${is.id}${end.at}${end.tone}`, at: end.at, kind: 'event', glyph: end.tone === 'dropped' ? 'remove' : end.tone === 'same' ? 'link' : 'done', issue: { label: is.key ?? is.title, href: is.address },
        parts: parts('case.ended', '{how, select, out {The fix is out: {issue}} dropped {{issue} was closed without a fix} same {{issue} was closed as the same as another} other {{issue} is done, and not out yet}}', { how: end.tone, issue: slot('n') }) });
    }
    // What routing did in one moment reads in the order it happened: the history comes newest first.
    out.push(...routes.reverse());
    for (const a of this.answers()) out.push({ key: 'r' + a.answered_at, at: a.answered_at, kind: 'rating', answer: a });
    const h = this.handNow();
    if (h && h.id === r['id']) {
      out.push({ key: 'handing', at: h.at, kind: 'event', glyph: 'assign', text: h.to ? t('case.handing_to', 'You gave it to {name}', { name: h.to }) : t('case.handing_none', 'You let it go') });
      if (h.note) out.push({ key: 'handing-note', at: h.at, kind: 'note', who: t('case.you', 'You'), face: mine, lead: segs(h.note), quoted: '' });
    }
    out.sort((a, b) => (a.at < b.at ? -1 : a.at > b.at ? 1 : 0));
    // A case a split made begins with where it came from, under the day of its first message, with the moment it was split.
    const lead = out.findIndex(e => e.first);
    if (lead >= 0) {
      const [split] = out.splice(lead, 1), start = out[0]?.at ?? split.at;
      if (!this.earlier()) out.unshift({ ...split, at: start, when: isoDay(toDate(split.at)) === isoDay(toDate(start)) ? timeOf(split.at) : dayTime(split.at) });
    }
    const days: Entry[] = [];
    let day = '';
    for (const e of out) {
      const d = isoDay(toDate(e.at));
      if (d !== day) days.push({ key: 'd' + d, at: e.at, kind: 'day', label: when(d) });
      day = d;
      days.push(e);
    }
    return days;
  });
  /** The numbers of the cases merged into this one, for the messages that came with them. */
  private readonly numbers = signal(new Map<number, string>());
  /** The cases merged into this one: their numbers, and what their customers said when each was made. */
  private readonly absorbed = signal<Rec[]>([]);

  constructor() {
    this.linked.ask();
    effect(() => {
      this.id();
      if (!this.api.cat()) return;
      untracked(() => {
        this.rec.set(undefined); this.items.set([]); this.earlier.set(0); this.talked.set(false); this.past.set([]); this.answers.set([]); this.clocks.set([]); this.links.set(undefined);
        this.place.set(undefined); this.present.set([]); this.contact.set(undefined); this.account.set(undefined); this.related.set(undefined); this.others.set([]); this.ratedCases.set([]);
        this.unfolded.set(new Set()); this.fresh.set(new Set()); this.unseen.set(false); this.tab.set('talk'); this.pinned = true; this.saidTyping = '';
        // What was drawn of the case before is the other case's: none of it stays, not its merged cases' first words, nor who may read it.
        this.absorbed.set([]); this.numbers.set(new Map()); this.readers.set([]); this.following.set(false); this.remarks.set(new Map());
        this.load(true);
      });
    });
    effect(() => {
      const r = this.rec();
      if (r) this.tabTitle.setTitle(`${r['subject'] ?? called(r['number'])} · ${app.name}`);
    });
    // The agent is here as long as the page's stream is open; leaving a case says so.
    const on = computed(() => (this.rec() && untracked(this.may) ? +this.id() : 0));
    effect(onCleanup => { const id = on(); if (id) onCleanup(() => { this.records.left('case', id).catch(() => undefined); }); });
    effect(() => { if (on() && this.api.opened()) untracked(() => this.records.here('case', on(), this.saidTyping).catch(() => undefined)); });
    const live = again(() => this.load());
    const stop = this.api.onChange((object, id) => {
      if (object === 'presence' && id === +this.id()) return void this.records.present('case', id).then(p => this.present.set(p), () => undefined);
      if (object === '*' || (object === 'case' && (!id || id === +this.id()))) live();
    });
    effect(onCleanup => onCleanup(stop));
    if (this.api.browser) {
      const fit = () => this.host.nativeElement.style.setProperty('--cs-top', `${Math.round(this.host.nativeElement.getBoundingClientRect().top + scrollY)}px`);
      const watch = new ResizeObserver(fit);
      watch.observe(document.querySelector('.top') ?? document.body);
      addEventListener('resize', fit);
      const minute = setInterval(() => this.minute.update(n => n + 1), 60_000);
      effect(onCleanup => onCleanup(() => {
        removeEventListener('resize', fit);
        watch.disconnect();
        clearInterval(minute);
      }));
      // Each minute the clocks are read again: the hours that count are the server's to know.
      effect(() => {
        const id = untracked(this.id);
        if (this.minute() && untracked(this.rec)) this.desk.clocks(+id).then(c => id === this.id() && this.clocks.set(c), () => undefined);
      });
    }
    // The newest message stays in view as the dock grows under it.
    effect(onCleanup => {
      const el = this.talkEl()?.nativeElement;
      if (!el) return;
      const watch = new ResizeObserver(() => { this.trim(el); if (this.pinned) el.scrollTop = el.scrollHeight; });
      watch.observe(el);
      onCleanup(() => watch.disconnect());
    });
    // The newest message stays in view while the agent has not scrolled away from it.
    afterRenderEffect(() => {
      this.feed(); this.tab();
      const el = this.talkEl()?.nativeElement;
      if (el) this.trim(el);
      if (el && this.pinned) el.scrollTop = el.scrollHeight;
    });
  }

  protected time(at: string) { return timeOf(at); }
  protected readonly dated = dated;
  protected readonly practice = practice;
  /** How a reply went: on the customer's page, through a practice mailbox (whose mail reaches nobody, so it is never mailed, late or bounced), or by mail and how that ended. */
  private road(i: Said) { return i.mail === 'none' || !i.mail ? 'page' : i.system === 'standin' ? 'practice' : i.mail; }
  /**
   * What is said under a reply: that it is on its way or did not arrive, the way it went where that is not how the
   * dock says replies go now, and, under the last one, that its mail went: the answer to "did it go out?".
   */
  protected told(i: Said) {
    const went = this.road(i);
    return ['waiting', 'failed', 'bounced'].includes(went) || (this.way() && went !== this.way()) || (went === 'sent' && i.id === this.lastReply()) ? went : '';
  }
  private readonly lastReply = computed(() => this.items().filter(i => i.kind === 'reply').at(-1)?.id);
  /** A file that is shown as its picture, where it arrived. */
  protected shown(f: FileInfo) { return f.is_inline && !this.broken().has(f.id); }
  protected attached(e: Entry) { return this.filed(e).filter(f => !this.shown(f)); }
  protected filed(e: Entry) { const doc = JSON.stringify(e.item?.doc ?? ''); return (e.item?.files ?? []).filter(f => !doc.includes(`"file":${f.id}`)); }
  protected teamName(id: number | null) { return this.teams().find(x => x['id'] === id)?.['name'] as string | undefined; }
  /** Hand over opens under the head's menu whichever asked for it, the owner's mark or the menu: over the customer beside, never over the conversation. */
  protected handOpen(from: ElementRef<HTMLElement> | HTMLElement) {
    this.startHand();
    this.handPop().toggle('nativeElement' in from ? from.nativeElement : from, this.mb()!.nativeElement);
  }
  protected readonly resending = signal(false);
  /** A reply that did not reach the customer goes out again, to the address the case has now. */
  protected async resend(i: Said) {
    this.resending.set(true);
    await this.act(async () => {
      await this.desk.resend(+this.id(), i.id);
      this.toasts.show('Sending it again');
    });
    this.resending.set(false);
  }
  protected unfold(key: string) { this.unfolded.update(s => new Set(s).add(key)); }
  protected unshown(file: number) { this.broken.update(s => new Set(s).add(file)); }
  /** A picture drawn after the case opened grows its message: resting at the newest, the case stays there. */
  protected drew() {
    const el = this.talkEl()?.nativeElement;
    if (!el || !this.pinned) return;
    this.trim(el);
    el.scrollTop = el.scrollHeight;
  }
  /** The customer's ratings, opened: each case they rated, how, and what they wrote. */
  protected async ratings(from: HTMLElement) {
    const id = this.id(), all = this.ratedCases();
    this.ratingsPop().toggle(from);
    if (this.remarks().size) return;
    const said = await Promise.all(all.map(c => this.desk.ratings(c['id']).then(a => [c['id'], a.at(-1)?.remark ?? ''] as const, () => [c['id'], ''] as const)));
    if (id === this.id()) this.remarks.set(new Map(said));
  }

  protected async load(first = false) {
    if (this.away && !first) return;
    const mine = ++this.loads, id = +this.id(), view = this.view();
    this.away = false;
    this.problem.set(undefined);
    try {
      const [rec, talk, clocks, past, answers, routed] = await Promise.all([this.api.get('case', id), this.desk.conversation(id), this.desk.clocks(id), this.records.history('case', id), this.desk.ratings(id),
        this.api.cat()?.alone ? undefined : this.desk.routing(id).catch(() => undefined)]);
      if (mine !== this.loads) return;
      const had = new Set(this.items().map(i => i.id)), me = this.api.me()?.id;
      const added = talk.items.filter(i => !had.has(i.id));
      if (!first && added.length) {
        this.fresh.update(s => new Set([...s, ...added.filter(i => i.created_by !== me).map(i => i.id)]));
        if (!this.pinned && added.some(i => i.created_by !== me)) this.unseen.set(true);
      }
      // Pages read earlier stay; the newest page is as the server has it now.
      this.items.update(old => [...old.filter(i => !talk.items.some(n => n.id === i.id) && i.id < (talk.items[0]?.id ?? 0)), ...talk.items]);
      if (first || !had.size) this.earlier.set(talk.earlier ?? 0);
      this.rec.set(rec); this.clocks.set(clocks); this.past.set(past); this.answers.set(answers); this.talked.set(true); this.routed.set(routed);
      if (routed && !this.skillKinds().length) this.desk.skills().then(k => this.skillKinds.set(k), () => undefined);
      if (first) {
        this.api.seen('case', id, String(rec['subject'] ?? called(rec['number'])));
        if (this.write_() === 'reply' || this.write_() === 'note') setTimeout(() => this.dock()?.focus(this.write_() as 'reply' | 'note'));
      }
      const [place, links, related, following, present] = await Promise.all([
        view ? this.desk.place(view, id, this.desk.seen(view)) : undefined, this.may() ? this.desk.links(id).catch(() => undefined) : undefined, this.records.related('case', id),
        first ? this.records.following('case', id) : undefined, this.may() ? this.records.present('case', id).catch(() => []) : [],
      ]);
      if (mine !== this.loads) return;
      this.place.set(place); this.links.set(links); this.related.set(related); this.present.set(present);
      if (following) this.following.set(following.following);
      this.tick.update(n => n + 1);
      await this.beside(rec, mine);
    } catch (e) {
      if (mine !== this.loads || this.rec()) return;
      const told = refusal(e);
      if (told.status === 404) this.api.forget(id);
      const gone = told.status === 404 || told.status === 403;
      this.problem.set({ gone, text: failed(e), to: gone ? handed(id) : undefined });
    }
  }

  /** The customer, their account, their other cases and how their last ratings went. */
  private async beside(rec: Rec, mine: number) {
    const contact = rec['contact_id'] as number | null, account = rec['account_id'] as number | null;
    const theirs = contact != null ? [{ field: 'contact_id', op: '=', value: contact }] : account != null ? [{ field: 'account_id', op: '=', value: account }] : undefined;
    const fields = ['number', 'subject', 'stage_id', 'updated_at', 'created_at', 'solved_at', 'contact_id', 'account_id', 'merged_into_id', 'split_from_id', 'description'];
    const [person, sum, others, rated, merged, count] = await Promise.all([
      contact != null && rec['contact_id.name'] ? this.api.get('contact', contact, ['name', 'title', 'email', 'phone', 'mobile']).catch(() => undefined) : undefined,
      account != null && rec['account_id.name'] && this.api.object('account') ? this.sales.account(account).catch(() => undefined) : undefined,
      theirs ? this.api.list('case', { filters: theirs, fields, sort: ['-updated_at'], limit: 6 }) : undefined,
      theirs ? this.api.list('case', { filters: [...theirs, { field: 'satisfaction', op: 'not_blank' }], fields: ['satisfaction', 'subject', 'number', 'solved_at', 'created_at'], sort: ['-solved_at'], limit: 5 }) : undefined,
      this.items().some(i => i.case_id !== rec['id']) ? this.api.list('case', { filters: [{ field: 'merged_into_id', op: '=', value: rec['id'] }], fields: ['number', 'description', 'origin', 'created_at'], limit: 20 }) : undefined,
      theirs ? this.api.totals('case', { filters: theirs }) : undefined,
    ]);
    if (mine !== this.loads) return;
    this.contact.set(person); this.account.set(sum); this.others.set((others?.records ?? []).filter(c => c['id'] !== rec['id']).slice(0, 5)); this.otherCount.set(Math.max(0, (count?.count ?? 1) - 1)); this.ratedCases.set(rated?.records ?? []);
    if (merged) { this.numbers.set(new Map(merged.records.map(c => [c['id'], called(c['number'])]))); this.absorbed.set(merged.records); }
    if (!this.teams().length && !this.api.cat()?.alone) this.teams.set((await this.api.list('team', { fields: ['name'], limit: 200 })).records);
  }

  // ---- The conversation's scroll: pinned to the newest until the agent reads back.
  protected scrolled(el: HTMLElement) {
    const below = el.scrollHeight - el.scrollTop - el.clientHeight;
    this.pinned = below < 80;
    this.above.set(!this.pinned && el.scrollTop > 4);
    this.under.set(below > 4);
    if (this.pinned) this.unseen.set(false);
    this.trim(el);
  }
  /**
   * Resting at the newest message, nothing stands cut at the top edge and nothing is left empty under the head: the
   * last messages that fit whole start under a pill that says how many are above them, and the room they do not
   * fill goes under the last one, where the dock closes up over it (a phone's dock stays on its bar). Scrolled away
   * from the newest, everything shows.
   */
  private trim(el: HTMLElement) {
    if (!this.pinned) {
      for (const m of el.children) m.classList.remove('cut');
      this.before.set(0);
      this.dayed.set(undefined);
      return;
    }
    const rows = [...el.children] as HTMLElement[], box = rows.map(m => m.getBoundingClientRect()), style = getComputedStyle(el);
    const foot = parseFloat(style.getPropertyValue('--foot')) || 0, room = el.clientHeight - foot, end = box.at(-1)?.bottom ?? 0;
    // From the first row after which all fits under the pill; only where a whole message is left to read: one
    // taller than the screen is never hidden.
    let from = rows.length && end - box[0].top > room - parseFloat(style.paddingTop) ? rows.findIndex((_, i) => i > 0 && end - box[i].top <= room - 36) : 0;
    if (from < 0 || !rows.slice(from).some(m => m.classList.contains('cs-m'))) from = 0;
    rows.forEach((m, i) => m.classList.toggle('cut', i < from));
    this.before.set(rows.slice(0, from).filter(m => m.classList.contains('cs-m')).length);
    // The pill stands on the line of the first shown message's day where that day's own line is out of sight.
    const shown = rows.findIndex((m, i) => i >= from && m.classList.contains('cs-m')), day = rows.slice(0, shown).map(m => m.classList.contains('cs-day')).lastIndexOf(true);
    this.dayed.set(from && day >= 0 && day < from ? rows[day].textContent!.trim() : undefined);
    (el.closest('.cs-main') as HTMLElement).style.setProperty('--void', `${from ? Math.max(0, room - 36 - (end - box[from].top)) : 0}px`);
  }
  protected up(el: HTMLElement) {
    this.pinned = false;
    el.scrollTo({ top: Math.max(0, el.scrollTop - el.clientHeight * 0.8), behavior: 'smooth' });
  }
  protected bottom(smooth = false) {
    const el = this.talkEl()?.nativeElement;
    el?.scrollTo({ top: el.scrollHeight, behavior: smooth ? 'smooth' : 'auto' });
    this.unseen.set(false);
    this.above.set(false);
  }
  protected async older(el: HTMLElement) {
    const id = this.id();
    this.paging.set(true);
    try {
      const page = await this.desk.conversation(+id, this.earlier()), from = el.scrollHeight - el.scrollTop;
      if (id !== this.id()) return;
      this.pinned = false;
      this.items.update(old => [...page.items, ...old]);
      this.earlier.set(page.earlier ?? 0);
      requestAnimationFrame(() => (el.scrollTop = el.scrollHeight - from));
    } finally {
      this.paging.set(false);
    }
  }

  // ---- The dock.
  protected saying(kind: '' | 'reply' | 'note') {
    if (kind === this.saidTyping) return;
    this.saidTyping = kind;
    this.records.here('case', +this.id(), kind).catch(() => undefined);
  }
  /** R and N put the caret in the box at once, so what is typed next is never lost; from a phone's Customer tab, as soon as the dock is back. */
  protected write(kind: 'reply' | 'note') {
    if (this.tab() === 'talk') return this.dock()?.focus(kind);
    this.tab.set('talk');
    setTimeout(() => this.dock()?.focus(kind));
  }
  /** Sent: on to the next case of the view, or the queue when that was its last; staying, the conversation takes it. */
  protected async sent(done: { kase: Rec | null; stay: boolean; said?: '' | 'reply' | 'note' }) {
    const view = this.view(), r = done.kase, was = this.rec()!;
    this.pinned = true;
    this.away = !r;
    if (r && (done.stay || !view)) {
      this.rec.set(r);
      return void this.load();
    }
    // What was done, on the case it was done to: the next case is on the screen by the time this is read.
    const number = called((r ?? was)['number']), status = r?.['stage_id.name'] ?? '';
    const words = !r ? t('case.with_someone', '{number} is with someone else now', { number })
      : done.said === 'note' ? t('case.note_added', 'Note added to {number}', { number })
      : done.said === 'reply' ? t('case.reply_sent', 'Reply sent on {number} · {status}', { number, status })
      : t('case.is_now', '{number} is {status}', { number, status });
    this.toasts.show(words);
    if (!view) return void this.router.navigate(['/o', 'case']);
    if (r) this.did.set({ id: was['id'], words });
    await this.onward(was);
  }
  /** On to the next case of the view not yet worked on, or back to the view after its last: where Send goes, and a hand-over. */
  private async onward(was: Rec) {
    const view = this.view()!;
    // Done before the case's place in the view was read: it is read now, so a fast hand still lands on the next case.
    const next = (this.place() ?? (await this.desk.place(view, was['id'], this.desk.seen(view)).catch(() => undefined)))?.id;
    this.desk.worked(view, was['id']);
    this.router.navigate(next ? ['/o', 'case', next] : ['/o', 'case'], { queryParams: { view } });
  }

  // ---- The head: status, priority, whose it is, and the menu.
  protected async move(to: Stage) {
    await this.act(async () => (await this.desk.submit(+this.id(), { status: String(to.id) })).case);
  }
  /** The priority menu, each level with what it would do to the promises, asked as it opens. */
  protected pickPriority(from: ElementRef<HTMLElement> | HTMLElement) {
    const r = this.rec()!, id = r['id'], now = this.pressing()[0]?.d, first = pressing(this.clocks())[0];
    // Which promise a clock is, whenever it was read: the same promise runs out at the same moment, or is stopped with the same time left.
    const is = (c?: Promised) => (c ? `${c.metric} ${c.due_at ?? c.left_minutes}` : '');
    // The level it has says the promise as it runs now; each other one, what it would be.
    this.would.set(new Map([[r['priority'] ?? 'Normal', now ? { words: now.words, late: now.state === 'late', is: is(first) } : { words: t('case.would_none', 'No promise'), late: false, is: '' }]]));
    this.priorityPop().toggle('nativeElement' in from ? from.nativeElement : from);
    for (const v of this.levels()) {
      if (v.value === (r['priority'] ?? 'Normal')) continue;
      this.desk.clocksAt(id, v.value).then(clocks => {
        if (id !== this.rec()?.['id']) return;
        const c = pressing(clocks)[0], d = c && drawn(c), at = c?.metric === 'next_reply' ? 'wrote' : 'came';
        const said = !c ? { words: t('case.would_none', 'No promise'), late: false, is: '' } : d!.state === 'late'
          ? { words: t('case.would_late', '{metric, select, resolution {Solve} other {Reply}} due {span} after {at, select, wrote {they wrote} other {it came in}}, so late now', { metric: c.metric, span: span(c.target_minutes), at }), late: true, is: is(c) }
          : { words: d!.words, late: false, is: is(c) };
        this.would.update(m => new Map(m).set(v.value, said));
      }, () => undefined);
    }
  }
  protected async prioritize(level: string) {
    const r = this.rec()!, would = this.would().get(level);
    await this.act(() => this.api.change('case', r['id'], { priority: level }, { priority: r['priority'] ?? null }));
    // Late the moment it is made: said with why, since the promise counts from when the case came in, not from now.
    if (would?.late && level !== (r['priority'] ?? 'Normal')) this.toasts.show(t('case.late_now', '{level}: {words}', { level: this.levels().find(v => v.value === level)?.label ?? level, words: would.words }));
  }
  /** Its promises, opened: for someone who may change the case, the hours it may count in are read the first time. */
  protected openRules(at: HTMLElement) {
    this.rulePop().toggle(at);
    if (this.may() && !this.schedules().length) this.api.list('business_hours', { fields: ['name'], limit: 50 }).then(p => this.schedules.set(p.records), () => undefined);
  }
  /** The case's hours chosen here, or its team's again: its promises come back worked out in them. */
  protected async setHours(value: string) {
    const id = +this.id();
    try {
      this.clocks.set(await this.desk.caseHours(id, value ? +value : null));
      this.rec.set(await this.api.get('case', id));
    } catch (e) {
      this.toasts.show(refusal(e).lines[0].text);
    }
  }

  /** Taken from a colleague, it is handed over; taken from its team's queue, it is the person's at once, with Undo, unless someone was a moment sooner, who is named. */
  protected async take() {
    const r = this.rec()!, me = this.api.me()!.id;
    if (!this.may() || !this.canTake()) return;
    if (r['owner_id'] != null) return this.act(async () => (await this.desk.submit(r['id'], { values: { owner_id: me }, was: { owner_id: r['owner_id'] ?? null } })).case);
    await this.act(async () => {
      const got = await this.records.take('case', r['id']);
      this.toasts.show(t('desk.took_one', 'You took {number}', { number: called(r['number']) }), { undo: () => this.act(async () => (await this.desk.submit(r['id'], { values: { owner_id: null }, was: { owner_id: me } })).case) });
      return got;
    });
  }
  /** The skills ticked are saved at once: whoever takes it holds every one. */
  protected async toggleSkill(id: number) {
    const now = this.routed()!.skills.map(k => k.skill), want = now.includes(id) ? now.filter(x => x !== id) : [...now, id];
    this.busySkills.set(true);
    try {
      this.routed.set(await this.desk.setSkills(+this.id(), want));
      this.records.history('case', +this.id()).then(p => this.past.set(p), () => undefined);
    } catch (e) {
      this.toasts.show(refusal(e).lines.map(l => l.text).join(' '));
    } finally {
      this.busySkills.set(false);
    }
  }
  protected has(id: number) { return !!this.routed()?.skills.some(k => k.skill === id); }
  /** What routing did, as a line of the case's history: skills given or taken off, a wait and what for, optional skills dropped. */
  private routedSaid(w: { given?: number[]; taken?: number[]; dropped?: number[]; rule?: number; named?: string; waits?: Waits['waits']; lacking?: number[]; team?: number }, who: string) {
    const names = (ids: number[] = []) => list(ids.map(id => this.skillName(id)).filter(Boolean));
    if (w.waits) return t('case.route_waits', '{why, select, skills {Waits in {team} for {skills}} full {Waits in {team}: everyone is full} away {Waits in {team}: everyone is away} other {Waits in {team}: nobody there works cases}}', { why: w.waits, team: this.teamName(w.team ?? null) ?? '', skills: names(w.lacking) });
    if (w.dropped) return t('case.route_dropped', 'Stopped waiting for {skills}', { skills: names(w.dropped) });
    if (w.taken) return t('case.route_taken', 'No longer needs {skills}', { skills: names(w.taken) });
    if (w.rule) return t('case.route_rule', 'Needs {skills}: {rule}', { skills: names(w.given), rule: w.named ?? '' });
    return t('case.route_added', '{who} added {skills}', { who: who || t('approval.a_flow', 'A flow'), skills: names(w.given) });
  }
  protected skillName(id: number) { return this.skillKinds().flatMap(k => k.skills).find(x => x.id === id)?.name ?? ''; }
  /** An optional skill says until when it is wanted. */
  protected dropSaid(k: CaseSkill) { return k.drop_at ? t('case.skill_until', 'Wanted until {when}, then dropped while nobody has it', { when: when(k.drop_at) }) : ''; }
  protected waitsSaid(w: Waits) { return waited(w, new Map(this.skillKinds().flatMap(k => k.skills.map(x => [x.id, x.name] as [number, string])))); }
  /** Someone else is already replying: the case is theirs, and this agent's draft stays on the device. */
  protected async giveTo(p: Present) {
    await this.act(async () => {
      const got = await this.desk.submit(+this.id(), { values: { owner_id: p.id } });
      this.toasts.show(`${first(p.name)} has it`);
      return got.case;
    });
  }
  /** A team picked hands the case to the team, nobody on it yet; a person is picked after, if anyone. */
  protected pickTeam(id: number) {
    const on = this.toTeam() !== id;
    this.toTeam.set(on ? id : null);
    if (on) this.toUser.set(null);
  }
  protected startHand() {
    const r = this.rec()!;
    this.toUser.set(r['owner_id'] ?? null); this.toTeam.set(r['owner_team_id'] ?? null); this.handNote.set('');
    this.records.readers('case', r['id']).then(p => r['id'] === +this.id() && this.readers.set(p));
  }
  /** In the hand-over, Enter never hands it over: from the team or the person it goes on to the note, and only Hand over sends. */
  protected handKey(e: Event, note: HTMLTextAreaElement) {
    const at = e.target as HTMLElement;
    if (at === note || at.tagName === 'BUTTON' && (at as HTMLButtonElement).type === 'submit') return;
    e.preventDefault();
    note.focus();
  }
  /**
   * Handed over, with a note for whoever takes it, at once on screen and with Undo: like a record's, it is held for the
   * toast's moment, which says who has it now. From a view the agent goes on to its next case as Send goes, and while the
   * case is still theirs to read, that one's bar leads back. Given to a team they are not in, it is no longer theirs to read,
   * and coming back to it says who has it.
   */
  protected handOver() {
    const note = this.handNote().trim(), r = this.rec()!, view = this.view(), id = r['id'] as number, number = called(r['number']);
    const user = this.toUser(), team = this.toTeam(), person = this.api.people().get(user ?? 0), teamName = this.teamName(team);
    const to = [person, teamName].filter(Boolean).join(' · '), here = () => +this.id() === id;
    const leaving: Handing = { id, was: r['owner_id'] ?? null, values: { owner_id: user, 'owner_id.name': person ?? null, owner_team_id: team, 'owner_team_id.name': teamName ?? null } };
    this.desk.handing.update(all => [...all.filter(h => h.id !== id), leaving]);
    this.handNow.set({ id, at: new Date().toISOString().slice(0, 19) + 'Z', to, note });
    this.toasts.show(to ? t('case.handed_away', '{name} has {number} now', { name: to, number }) : t('case.handed_nobody', 'Nobody has {number} now', { number }), {
      undo: () => {
        this.desk.handing.update(all => all.filter(h => h !== leaving));
        this.handNow.set(undefined);
        if (here()) this.rec.set(r);
        else this.router.navigate(['/o', 'case', id], { queryParams: view ? { view } : {} });
      },
      commit: async () => {
        const got = await this.desk.submit(id, { kind: note ? 'note' : '', body: note, values: { owner_id: user, owner_team_id: team } });
        this.desk.handing.update(all => all.filter(h => h !== leaving));
        if (!got.case) {
          this.api.forget(id);
          handed(id, to);
          if (here()) {
            this.away = true;
            this.router.navigate(['/o', 'case'], { queryParams: view ? { view } : {} });
          }
        } else if (here()) {
          this.rec.set(got.case);
          await this.load();
        } else if (view) this.did.set({ id, words: t('case.handed_on', 'Handed {number} to {name}', { number, name: to || t('case.nobody_yet', 'nobody yet') }) });
        this.handNow.update(n => (n?.id === id ? undefined : n));
      },
    });
    if (view) return void this.onward(r);
    this.rec.set({ ...r, ...leaving.values });
  }
  protected pickContact() {
    this.picking.set(true);
    setTimeout(() => document.getElementById('cs-pickc')?.focus());
  }
  /** A contact picked, or just made, is the case's customer, and brings their account where the case names none. */
  protected async setContact(id: number) {
    const r = this.rec()!;
    this.picking.set(false);
    await this.act(async () => {
      const account = r['account_id'] == null ? (await this.api.get('contact', id, ['account_id']))['account_id'] : null;
      return this.api.change('case', r['id'], { contact_id: id, ...(account ? { account_id: account } : {}) }, { contact_id: null, ...(account ? { account_id: null } : {}) });
    });
  }
  /** A contact made from a name typed in the customer's card: at the case's account, with the address its customer wrote from. */
  protected newContact(r: Rec, name: string): Rec {
    const [given, ...family] = name.split(' ');
    return { ...(family.length ? { first_name: given, last_name: family.join(' ') } : { last_name: name }), ...(r['supplied_email'] ? { email: r['supplied_email'] } : {}),
      ...(r['account_id'] ? { account_id: r['account_id'], 'account_id.name': r['account_id.name'] } : {}) };
  }
  /** A follow-up to a case that is over: the same customer, its subject, and this case as its parent. */
  protected followUp(r: Rec): Rec {
    return { subject: t('case.follow_up_subject', 'Follow-up: {subject}', { subject: r['subject'] ?? '' }), parent_id: r['id'], 'parent_id.name': r['number'], contact_id: r['contact_id'], 'contact_id.name': r['contact_id.name'], account_id: r['account_id'], 'account_id.name': r['account_id.name'] };
  }
  protected followed(made: Rec) {
    this.followingUp.set(false);
    this.toasts.show(t('case.followed_up', '{number} follows up {parent}', { number: called(made['number']), parent: called(this.rec()!['number']) }));
    this.router.navigate(['/o', 'case', made['id']]);
  }
  protected async link(parent: number | null) {
    const r = this.rec()!;
    await this.act(() => this.api.change('case', r['id'], { parent_id: parent }, { parent_id: r['parent_id'] ?? null }));
  }
  /** An act on the case: what it answers is drawn only while the same case is open, so a late answer never lands on another. */
  private async act(what: () => Promise<Rec | null | void>) {
    const id = this.id();
    try {
      const got = await what();
      if (id !== this.id()) return;
      if (got && !got['out_of_sight']) this.rec.set(got);
      this.load();
    } catch (e) {
      this.toasts.show(refusal(e).lines.map(l => l.text).join(' '));
    }
  }
  /** The customer's own messages on this case, in the order they were written. */
  private readonly theirs = computed(() => this.items().filter(i => i.kind === 'customer' && i.case_id === this.rec()?.['id']).sort(byTime));
  /** The message the case was opened by: its customer's first, where the case's description is its words or it has none. Taken by a split, it is copied. */
  protected readonly opening = computed(() => {
    const first = this.theirs()[0], told = String(this.rec()?.['description'] ?? '').trim();
    return first && !this.earlier() && (!told || first.body.trim() === told) ? first.id : 0;
  });
  /** A customer's message is split off a case that holds more than one of theirs (what they said as it was taken among them), by someone who may change it and make cases. */
  protected readonly splittable = computed(() => {
    const r = this.rec(), told = String(r?.['description'] ?? '').trim();
    if (!r || !this.may() || !this.api.object('case')?.may.create || r['merged_into_id']) return false;
    return !!this.earlier() || this.theirs().length + (told && !this.theirs().some(i => i.body.trim() === told) ? 1 : 0) > 1;
  });
  /** What a split from a message offers to take: that one, and what the customer wrote after it. */
  protected from(m: Said) { return this.theirs().filter(i => byTime(i, m) >= 0); }
  protected messageMenu(button: HTMLElement, m: Said) {
    this.pointed.set(m);
    this.messagePop().toggle(button, button.closest('article') ?? button);
    if (!this.readers().length && !this.api.cat()?.alone) this.records.readers('case', +this.id()).then(p => m.case_id === +this.id() && this.readers.set(p), () => undefined);
  }
  /** Split: said with Undo, while the conversation already shows the lines where the messages stood. */
  protected split(made: CaseRef) {
    const from = +this.id();
    this.splitting.set(undefined);
    this.toasts.show(t('case.split_done', 'Split into {number}', { number: called(made.number) }), {
      undo: async () => {
        try {
          await this.desk.unsplit(made.id);
          this.api.forget(made.id);
          if (+this.id() === from) this.load();
          else this.router.navigate(['/o', 'case', from], { queryParams: this.view() ? { view: this.view() } : {} });
        } catch (e) {
          this.toasts.show(refusal(e).lines.map(l => l.text).join(' '));
        }
      },
    });
    this.load();
  }
  protected escalated(issue: There) {
    this.escalating.set(false);
    this.toasts.show(t('escalate.made', '{key} is linked to this case', { key: issue.key ?? '' }));
  }
  protected merged(stays: number) {
    this.merging.set(false);
    if (stays === +this.id()) return void this.load();
    this.router.navigate(['/o', 'case', stays], { queryParams: this.view() ? { view: this.view() } : {} });
  }
  protected async follow() {
    const on = !this.following();
    this.following.set(on);
    try {
      await this.records.follow('case', +this.id(), on);
      this.toasts.show(on ? 'Following' : 'No longer following');
      this.tick.update(n => n + 1);
    } catch (e) {
      this.following.set(!on);
      this.toasts.show(refusal(e).lines[0].text);
    }
  }
  protected async remove() {
    const r = this.rec()!;
    this.deleting.set(false);
    try {
      await this.api.remove('case', r['id']);
      this.api.forget(r['id']);
      this.toasts.show(`Deleted ${quote(r['subject'] ?? '')}`, { undo: async () => { await this.api.restore(r['id']); this.router.navigate(['/o', 'case', r['id']]); } });
      this.router.navigate(['/o', 'case'], { queryParams: this.view() ? { view: this.view() } : {} });
    } catch (e) {
      this.toasts.show(refusal(e).lines.map(l => l.text).join(' '));
    }
  }

  // ---- The keys, for people who never touch the mouse.
  protected keyed(e: KeyboardEvent) {
    const as = statusKey(e), view = this.view() ? { view: this.view() } : {};
    if (as && !document.querySelector('dialog[open]')) {
      e.preventDefault();
      return this.dock()?.sendAs(as);
    }
    if (typing(e) || e.metaKey || e.ctrlKey || e.altKey || !this.rec()) return;
    const does = this.keys.find(k => k[0] === e.key.toUpperCase())?.[1];
    if (does) told(this.toasts, e.key, does);
    switch (e.key) {
      case 'r': case 'n': e.preventDefault(); return this.may() ? this.write(e.key === 'r' ? 'reply' : 'note') : undefined;
      case 'j': return void (this.place()?.id && this.router.navigate(['/o', 'case', this.place()!.id], { queryParams: view }));
      case 'k': return void (this.place()?.previous_id && this.router.navigate(['/o', 'case', this.place()!.previous_id], { queryParams: view }));
      case 't': return void this.take();
      case 'u': return void this.router.navigate(['/o', 'case'], { queryParams: view });
      case '?': return this.keysPop()?.toggle();
    }
  }
}
