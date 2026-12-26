import { NgComponentOutlet, NgTemplateOutlet } from '@angular/common';
import { Component, DestroyRef, ElementRef, Signal, ViewEncapsulation, computed, effect, inject, input, resource, signal, untracked, viewChild } from '@angular/core';
import { Title } from '@angular/platform-browser';
import { Router, RouterLink } from '@angular/router';
import { Toasts } from '../../ui';
import { again } from '../again';
import { Api, Need, Rec, Stage, linkedApps, refusal } from '../api';
import { lostValue, valueDashes } from '../marks/path';
import { Dialog, RecordForm } from '../form/form';
import { InputOf } from '../form/input';
import { age, brief, called, dayTime, daysTo, lower, pct, since, span, timeOf, today, until, when } from '../format';
import { t } from '../i18n';
import { RecordTalk } from '../linked/talk';
import { summary } from '../list/table';
import { ValueOf } from '../list/value';
import { app } from '../manifest';
import { Age, Agent, Face, Glyph, Hidden, Info, Late, Likely, Meaning, Needs, Priority, StageMark, Status, Tile } from '../marks/marks';
import { Pop } from '../marks/pop';
import { State } from '../marks/state';
import { made, partOf } from '../parts';
import { SameLine } from '../same/line';
import { SameMerge } from '../same/merge';
import { Command, Commands } from '../shell/commands';
import { Shell } from '../shell/shell';
import { Composer } from '../talk/composer';
import { TimelineOf } from '../talk/timeline';
import { About } from './about';
import { Next, Past, Path, RecordApi, RelatedList } from './api';
import { Approvals } from './approvals';
import { Closed, Closing } from './closing';
import { Act, Doing, RecordKind, RecordView, Way } from './kind';
import { RunFlow } from './run-flow';

interface Step { key: string | number; name: string; state: 'done' | 'now' | 'next'; days?: number; stage?: Stage; value?: string }
type Move = Omit<Act, 'key' | 'filled'> & { quiet?: boolean };

@Component({
  selector: 'app-record',
  styleUrl: './record.css',
  encapsulation: ViewEncapsulation.None,
  imports: [About, Age, Agent, Approvals, Closing, Composer, Dialog, Face, Glyph, Hidden, Info, InputOf, Late, Likely, Needs, NgComponentOutlet, NgTemplateOutlet, Pop, Priority, RecordForm, RecordTalk, RouterLink, RunFlow, SameLine, SameMerge, StageMark, State, Status, Tile, TimelineOf, ValueOf],
  template: `
    @if (o(); as o) {
      <a class="back" [routerLink]="['/o', o.name]"><app-i m="back" [s]="14" [b]="true" />{{ o.plural_label }}</a>
      @if (rec(); as r) {
        <section class="card hd" [attr.data-object]="o.name" [attr.aria-label]="o.label">
          <div class="hd-top">
            <app-tile [object]="o.name" size="lg" />
            <div class="hd-t">
              <h1>{{ title() }}</h1>
              <div class="hd-sub">
                @if (number(); as n) {<span>{{ n }}</span>}
                @if (quiet().text; as w) {<span>{{ w }}</span>}
                @for (l of links(); track l.id) {<a [routerLink]="['/o', l.object, l.id]"><app-tile [object]="l.object" size="xs" />{{ l.name }}</a>}
                @if (owner(); as ow) {
                  @if (mayChange()) {
                    <button type="button" class="hd-own" [attr.aria-label]="t('record.owner_hand', 'Owner: {name}. Hand over', { name: ow.name })" [title]="t('record.hand_over', 'Hand over')" (click)="startHand()"><app-face [name]="ow.face" size="sm" [team]="ow.team" />{{ ow.name }}<app-i m="opens" [s]="12" [b]="true" /></button>
                  } @else {
                    <span class="hd-own"><app-face [name]="ow.face" size="sm" [team]="ow.team" />{{ ow.name }}</span>
                  }
                }
              </div>
            </div>
            <div class="hd-strip">
              @if (reach().length) {
                <span class="hd-reach">@for (b of reach(); track b.href) {@if (!dialed(b.href)) {@if (b.run; as run) {<button type="button" class="rbtn" [attr.aria-label]="b.label" [title]="b.title" (click)="run()"><app-i [m]="b.glyph" [s]="18" /><span>{{ b.word }}</span></button>} @else {<a class="rbtn" [href]="b.href" [attr.aria-label]="b.label" [title]="b.title"><app-i [m]="b.glyph" [s]="18" /><span>{{ b.word }}</span></a>}}}</span>
              }
              @if (kind().head; as part) {<ng-container *ngComponentOutlet="part; inputs: { kind: kind(), mini: false }" />}
              @if (status(); as st) {
                @if (mayChange()) {
                  <button type="button" class="stbtn" #sb aria-haspopup="menu" [attr.aria-label]="t('record.status_change', 'Status: {name}. Change', { name: st.name })" (click)="statuses.toggle(sb)"><app-status [tone]="api.tone(st.id)">{{ st.name }}</app-status><app-i m="opens" [s]="12" [b]="true" /></button>
                } @else {
                  <app-status [tone]="api.tone(st.id)">{{ st.name }}</app-status>
                }
                @if (r['priority'] && r['priority'] !== 'Normal') {<span class="fx"><app-priority [level]="r['priority']" />{{ r['priority'] }}</span>}
              }
              @if (stale(); as d) {<button type="button" class="fx quietb" #qb aria-haspopup="dialog" [title]="quietWhy()" (click)="whyQuiet.toggle(qb)"><app-age [stale]="true">{{ t('record.quiet', '{span} quiet', { span: d }) }}</app-age></button>}
              @if (likely(); as p) {<app-likely [p]="p.p" [title]="p.why" />}
              @if (kind().day; as part) {<ng-container *ngComponentOutlet="part; inputs: { kind: kind() }" />} @else if (day(); as d) {
                @if (d.late) {<app-late [title]="d.label">{{ d.when }}</app-late>} @else {<span class="fx" [title]="d.label"><app-i m="date" [s]="16" />{{ d.when }}@if (d.until) {<span class="meta">{{ d.until }}</span>}@if (d.agent) {<app-agent [mini]="true" [title]="t('record.by_agent', 'Moved by an agent')" />}</span>}
              }
              @for (f of extra(); track f.name) {
                <span class="fx" [title]="f.label"><app-value [object]="o.name" [field]="f" [rec]="r" [long]="true" [bare]="true" />@if (api.kind(f) === 'number' || api.kind(f) === 'percent') {<span class="meta">{{ lower(f.label) }}</span>}</span>
              }
              @if (amount(); as a) {
                @if (a.hidden) {<app-hidden />} @else if (a.lines && kind().total; as part) {<ng-container *ngComponentOutlet="part; inputs: { kind: kind(), text: a.text }" />} @else {<b class="hd-amt" [title]="a.label">{{ a.text }}</b>}
              }
            </div>
            <div class="hd-a">
              @if (!steps().length) {<ng-container *ngTemplateOutlet="actsT; context: { $implicit: acts(), cls: 'btn hide-phone' }" />}
              @for (d of kind().beside(); track d.word) {<a class="btn hide-phone" [href]="d.href" target="_blank" rel="noopener"><app-i [m]="d.glyph" [s]="18" /><span>{{ d.word }}</span></a>}
              @if (mayChange()) {<button type="button" class="btn icon hide-phone" [attr.aria-label]="t('common.edit', 'Edit')" [title]="t('common.edit', 'Edit')" (click)="editing.set(true)"><app-i m="edit" [s]="18" /></button>} @else {<span class="hd-ro meta hide-phone" [title]="t('record.view_only_why', 'Your role may read this record, not change it.')">{{ t('record.view_only', 'View only') }}</span>}
              <button type="button" class="btn icon" #mb [attr.aria-label]="t('record.more', 'More: Change owner, Clone, Follow, Delete')" aria-haspopup="menu" (click)="menu.toggle(mb)"><app-i m="more" /></button>
              <app-pop #menu role="menu" align="right">
                @if (mayChange()) {<button type="button" role="menuitem" class="only-phone" (click)="editing.set(true)"><app-i m="edit" [s]="18" />{{ t('common.edit', 'Edit') }}</button>}
                @if (mayChange() && s().owner && !api.cat()?.alone) {<button type="button" role="menuitem" (click)="startHand()"><app-i m="owner" [s]="18" />{{ t('record.change_owner', 'Change owner') }}</button>}
                <ng-container *ngTemplateOutlet="doingsT; context: { $implicit: doings().first }" />
                @if (o.may.create) {<button type="button" role="menuitem" (click)="clone(r)"><app-i m="copy" [s]="18" />{{ t('record.clone', 'Clone') }}</button>}
                <ng-container *ngTemplateOutlet="doingsT; context: { $implicit: doings().then }" />
                @if (mayChange()) {<button type="button" role="menuitem" (click)="runner.show(mb)"><app-i m="by-hand" [s]="18" />{{ t('flow.run_a_flow', 'Run a flow') }}</button>}
                <button type="button" role="menuitem" (click)="follow()"><app-i m="follow" [s]="18" />{{ following() ? t('record.unfollow', 'Unfollow') : t('record.follow', 'Follow') }}</button>
                @if (steps().length && mayChange() && !ended()) {<button type="button" role="menuitem" class="only-phone" (click)="startClose(); closer.show(mb)"><app-i m="blocks" [s]="18" />{{ facts()?.lost?.act() ?? t('record.close', 'Close') }}</button>}
                @if (doings().last.length) {<hr /><ng-container *ngTemplateOutlet="doingsT; context: { $implicit: doings().last }" />}
                @if (r['_may']?.delete && !waits() && merges()) {<button type="button" role="menuitem" (click)="merging.set(true)"><app-i m="merge" [s]="18" />{{ t('record.merge', 'Merge') }}</button>}
                @if (r['_may']?.delete && !waits()) {<hr /><button type="button" role="menuitem" (click)="deleting.set(true)"><app-i m="delete" [s]="18" />{{ t('common.delete', 'Delete') }}</button>}
              </app-pop>
              <app-pop #statuses role="menu" align="right">
                @for (st of statusList(); track st.id) {<button type="button" role="menuitem" [class.on]="st.id === status()?.id" (click)="move(st)"><app-status [tone]="api.tone(st.id)">{{ st.name }}</app-status></button>}
              </app-pop>
            </div>
          </div>
          <app-run-flow #runner [object]="o.name" [ids]="[r['id']]" />
          @if (kind().under; as part) {<ng-container *ngComponentOutlet="part; inputs: { kind: kind() }" />}
          @if (steps().length) {
            <div class="pth-row">
              @if (pipelines() > 1) {<span class="pth-of" [title]="t('list.pipeline_word', 'Pipeline')">{{ pipe()?.name }}</span>}
              <div class="pth-col">
                <ol class="pth" [class.closing]="closer.open()" [class.ended]="ended()" [class.won]="won()" [style.--at]="here()" [style.--of]="steps().length + 1" [style.grid-template-columns]="columns()" [attr.aria-label]="t('record.path', 'Path')" [attr.aria-description]="t('record.path_at', 'Stage {at} of {of}, {stage}', { at: at(), of: steps().length + 1, stage: stageName() })">
                  @for (st of steps(); track st.key) {
                    <li class="ps" [class.done]="st.state === 'done'" [class.now]="st.state === 'now'" [class.just]="st.key === justDone()" [attr.aria-current]="st.state === 'now' ? 'step' : null">
                      <button type="button" class="ps-b" [disabled]="!mayChange() || st.state === 'now' || converted()" [title]="st.state === 'now' || !mayChange() ? '' : t('record.move_to_stage', 'Move to {stage}', { stage: st.name })" (click)="go(st)">@if (st.state === 'done') {<app-i m="done" [s]="14" [b]="true" />} @else if (st.state === 'now') {<app-stage [n]="mark()" />}{{ st.name }}@if (st.days != null) {<small>{{ daysIn(st.days) }}</small>}</button>
                    </li>
                  }
                  <li class="ps closing" [class.now]="ended()" [class.picked]="closer.open()">
                    <button type="button" class="ps-b" #cl [disabled]="!mayChange() || ended()" aria-haspopup="dialog" (click)="startClose(); closer.toggle(cl)">@if (ended()) {<app-stage [n]="mark()" />}{{ ended() ? stageName() : endWord() }}</button>
                  </li>
                </ol>
                @if (hung().length || guide()) {
                  <ul class="hng" [style.--at]="at() - 1" [style.--of]="steps().length + 1" [attr.aria-label]="hung().length ? t('record.before', 'Before {stage}', { stage: ahead() }) : stageName()">
                    <ng-container *ngTemplateOutlet="guideT" /><ng-container *ngTemplateOutlet="needsT; context: { fill: true }" />
                  </ul>
                }
              </div>
              <div class="pth-acts"><ng-container *ngTemplateOutlet="actsT; context: { $implicit: ends(), cls: 'btn' }" /><ng-container *ngTemplateOutlet="restT; context: { word: t('record.stage_complete', 'Mark stage complete'), cls: 'btn msc' }" /></div>
            </div>
            <div class="pth-mini">
              @if (mayChange() && !converted()) {
                <button type="button" class="pm-st" #pm aria-haspopup="menu" [attr.aria-label]="t('record.stage_move', '{stage}. Move to another', { stage: stageName() })" (click)="stagesPop.toggle(pm)"><app-stage [n]="mark()" /><span>{{ stageName() }}</span>@if (nowDays() != null) {<small>{{ daysIn(nowDays()!) }}</small>}<app-i m="opens" [s]="12" [b]="true" /></button>
                <app-pop #stagesPop role="menu">
                  <p class="cmenu-h">{{ t('record.move_to', 'Move to') }}</p>
                  @for (st of steps(); track st.key) {
                    <button type="button" role="menuitem" [class.on]="st.state === 'now' && !ended()" [attr.aria-current]="st.state === 'now' && !ended() ? 'true' : null" [disabled]="st.state === 'now' && !ended()" (click)="stagesPop.close(); go(st)">@if (st.stage) {<app-stage [n]="api.dashes(st.stage.id)" />} @else {<app-stage [n]="valueDashes(api, object(), st.value!)" />}{{ st.name }}@if (st.state === 'now' && !ended()) {<app-i m="done" [s]="16" class="cur" />}</button>
                  }
                  @if (!ended()) {<button type="button" role="menuitem" (click)="stagesPop.close(false); startClose(); closer.show(pm)"><app-stage [n]="0" />{{ endWord() }}</button>}
                </app-pop>
              } @else {
                <app-stage [n]="mark()" /><span>{{ stageName() }}</span>@if (nowDays() != null) {<small>{{ daysIn(nowDays()!) }}</small>}
              }
              <span class="grow"></span>
              <ng-container *ngTemplateOutlet="actsT; context: { $implicit: spare(), cls: 'btn sm' }" /><ng-container *ngTemplateOutlet="restT; context: { word: t('record.complete', 'Complete'), cls: 'btn sm msc' }" />
              @if (!spare().length && kind().head; as part) {<ng-container *ngComponentOutlet="part; inputs: { kind: kind(), mini: true }" />}
            </div>
            @if (hung().length > (leads() ? 1 : 0) || guide()) {<ul class="hng-m" [attr.aria-label]="hung().length ? t('record.before', 'Before {stage}', { stage: ahead() }) : stageName()"><ng-container *ngTemplateOutlet="guideT" /><ng-container *ngTemplateOutlet="needsT; context: { fill: false, pinned: true }" /></ul>}
          }
          @if (merges()) {@defer (on idle) {<app-same-line [object]="o.name" [id]="r['id']" />}}
        </section>
        <ng-template #guideT>
          @if (guide(); as g) {<li class="guide"><app-i m="note" [s]="14" /><span [title]="g.line" dir="auto">{{ g.line }}</span>@if (g.more) {<app-info [text]="g.more" [below]="true" [(open)]="guideOpen" />}</li>
            @if (g.more && guideOpen()) {<li class="guide-more" role="note" dir="auto">{{ g.more }}</li>}}
        </ng-template>
        <ng-template #needsT let-fill="fill" let-pinned="pinned">
          @for (n of hung(); track n.field ?? n.text) {
            @if (!(pinned && n === leads())) {
            <li [class.just]="n.field === justMet()">
              @if (n.is_met && valueOf(n) && mayChange()) {
                <button type="button" class="needb said" #nb [title]="valueOf(n)" (click)="fix(n, nb)"><app-needs kind="done">{{ metWord(n) }}</app-needs></button>
              } @else if (n.is_met) {
                <app-needs kind="done" [title]="valueOf(n)">{{ metWord(n) }}</app-needs>
              } @else if (fill && n === leads()) {
                <button type="button" class="btn sm needf" [class.primary]="!hushed()" #nb [title]="n.text" (click)="fix(n, nb)">{{ needWord(n) }}</button>
              } @else if (n.can_do_now && mayChange()) {
                <button type="button" class="needb" #nb [title]="n.text" (click)="fix(n, nb)"><app-needs [kind]="n.is_blocking ? 'blocks' : 'reminds'">{{ needWord(n) }}</app-needs></button>
              } @else {
                <app-needs [kind]="n.is_blocking ? 'blocks' : 'reminds'" [title]="n.text">{{ needWord(n) }}</app-needs>
              }
            </li>
            }
          }
        </ng-template>
        <ng-template #restT let-word="word" let-cls="cls">
          @if (blocked(); as b) {<span class="msc-w"><button type="button" [class]="cls" disabled aria-describedby="msc-why" [title]="b.text"><app-i m="blocks" [s]="18" /><span>{{ word }}</span></button><small id="msc-why" class="msc-why">{{ whyNot(b) }}</small></span>}
        </ng-template>
        <ng-template #actsT let-list let-cls="cls">
          @for (a of list; track a.key) {
            @if (a.href) {
              <a [class]="cls" [class.primary]="a.filled && !hushed()" [href]="a.href" [title]="a.about ?? ''" [attr.aria-label]="a.name">@if (a.glyph) {<app-i [m]="a.glyph" [s]="18" />}<span>{{ a.word }}</span></a>
            } @else if (a.link) {
              <a [class]="cls" [class.primary]="a.filled && !hushed()" [routerLink]="a.link" [title]="a.about ?? ''" [attr.aria-label]="a.name">@if (a.glyph) {<app-i [m]="a.glyph" [s]="18" />}<span>{{ a.word }}</span></a>
            } @else {
              <button type="button" [class]="cls" [class.primary]="a.filled && !hushed()" #ab [title]="a.about ?? ''" [attr.aria-label]="a.name" (click)="a.run(ab)">@if (a.glyph) {<app-i [m]="a.glyph" [s]="18" />}<span>{{ a.word }}</span></button>
            }
          }
        </ng-template>
        <ng-template #doingsT let-list>
          @for (d of list; track d.word) {
            @if (d.href) {<a role="menuitem" [class.only-phone]="d.phone" [href]="d.href" target="_blank" rel="noopener"><app-i [m]="d.glyph" [s]="18" />{{ d.word }}</a>}
            @else if (d.link) {<a role="menuitem" [routerLink]="d.link" [queryParams]="d.query"><app-i [m]="d.glyph" [s]="18" />{{ d.word }}</a>}
            @else if (d.on != null) {<button type="button" role="menuitemcheckbox" class="optm" [attr.aria-checked]="d.on" (click)="d.run()"><app-i [m]="d.glyph" [s]="18" /><span class="grow">{{ d.word }}</span>@if (d.on) {<app-i m="done" [s]="16" [b]="true" />}</button>}
            @else {<button type="button" role="menuitem" (click)="d.run()"><app-i [m]="d.glyph" [s]="18" />{{ d.word }}</button>}
          }
        </ng-template>
        <app-pop #whyQuiet look="pop quietpop" [role]="'dialog'" [label]="t('record.quiet_label', 'Quiet')" align="right"><p>{{ quietWhy() }}</p></app-pop>
        <app-pop #closer look="pop closepop" align="right">
          @if (closer.open()) {<app-closing [object]="o.name" [rec]="r" [options]="closers()" [asked]="asked()" [refused]="closing()" (closed)="close($event)" (cancel)="closer.close()" />}
        </app-pop>
        <app-pop #fixer look="pop fixpop" align="right">
          @if (fixing(); as n) {
            @if (api.field(o.name, n.field ?? ''); as f) {
              <form class="clf" [attr.aria-label]="needWord(n)" (submit)="$event.preventDefault(); fixed(n)">
                <div class="field"><label for="fix-f">{{ f.label }}</label><app-input [object]="o.name" [field]="f" [rec]="held()" for="fix-f" [invalid]="!!fixError()" (changed)="held.set(merge($event))" (done)="fixed(n)" />
                  @if (fixError()) {<p class="field-error" role="alert"><app-i m="late" [s]="14" [b]="true" />{{ fixError() }}</p>} @else if (n.text !== needWord(n)) {<p class="meta">{{ n.text }}</p>}
                </div>
                @if (wanted(); as w) {<p class="stagechange fix-to" [title]="t('record.then_moves', 'Then it moves to {stage}', { stage: w.name })"><span class="stage"><app-stage [n]="mark()" />{{ stageName() }}</span><app-i m="then" [s]="12" [b]="true" /><span class="stage"><app-stage [n]="api.dashes(w.id)" /><b>{{ w.name }}</b></span></p>}
                <div class="pop-f"><button type="button" class="btn quiet sm" (click)="fixer.close()">{{ t('common.cancel', 'Cancel') }}</button><button class="btn primary sm" [disabled]="held()[f.name] == null || held()[f.name] === ''">{{ needWord(n) }}</button></div>
              </form>
            }
          }
        </app-pop>

        @if (kind().above; as part) {<ng-container *ngComponentOutlet="part; inputs: { kind: kind(), at: 'only-phone' }" />}
        <app-approvals [record]="[o.name, r['id']]" (pending)="waits.set($event)" />
        <nav class="rtabs" [attr.aria-label]="t('record.sections', 'Sections')">
          <a href="" [class.on]="tab() === 'activity'" (click)="$event.preventDefault(); tab.set('activity')">{{ t('record.activity', 'Activity') }}</a>
          <a href="" [class.on]="tab() === 'details'" (click)="$event.preventDefault(); tab.set('details')">{{ t('record.details', 'Details') }}</a>
        </nav>
        @if (linkedApps().length && phone()) {@defer (on idle) {<app-talk class="card" [class.brief]="tab() === 'activity'" [object]="o.name" [id]="r['id']" />}}

        <div class="rc" [class.details]="tab() === 'details'">
          <div class="rc-main">
            @if (mayChange() && !phone() && !kind().talk.oldest()) {<app-composer [kind]="kind()" />}
            <app-timeline [kind]="kind()" [asked]="pathAsks().includes('next_step')" />
            @if (mayChange() && !phone() && kind().talk.oldest()) {<app-composer [kind]="kind()" />}
          </div>
          <aside class="rc-side" #side>
            @if (linkedApps().length && !phone()) {@defer (on idle) {<app-talk class="card" [object]="o.name" [id]="r['id']" />}}
            @if (kind().above; as part) {<ng-container *ngComponentOutlet="part; inputs: { kind: kind(), at: 'hide-phone' }" />}
            @if (kind().side; as part) {<ng-container *ngComponentOutlet="part; inputs: { kind: kind() }" />}
            <app-about [kind]="kind()" [head]="inHead()" [asked]="pathAsks()" [tick]="tick()" (saved)="rec.set($event)" (asking)="asking.set($event)" />
          </aside>
        </div>

        @if (bar().length || (mayChange() && phone())) {
          <div class="actbar">
            @if (mayChange()) {<button type="button" class="notef" [attr.aria-label]="t('composer.note', 'Write a note')" (click)="writing.set('note')"><app-i m="note" [s]="18" /><span class="nf-l">{{ t('composer.note', 'Write a note') }}</span><span class="nf-s">{{ t('record.note_short', 'Note') }}</span></button>}
            @for (b of reach(); track b.href; let i = $index) {@if (!dialed(b.href)) {@if (b.run; as run) {<button type="button" class="rbtn" [class.worded]="i === 0" [attr.aria-label]="b.label" (click)="run()"><app-i [m]="b.glyph" [s]="18" />@if (i === 0) {<span class="rb-l">{{ b.long }}</span><span class="rb-s">{{ b.short }}</span>}</button>} @else {<a class="rbtn" [class.worded]="i === 0" [href]="b.href" [attr.aria-label]="b.label"><app-i [m]="b.glyph" [s]="18" />@if (i === 0) {<span class="rb-l">{{ b.long }}</span><span class="rb-s">{{ b.short }}</span>}</a>}}}
            <ng-container *ngTemplateOutlet="actsT; context: { $implicit: bar(), cls: 'btn' }" />
          </div>
        }
        @if (phone()) {
          <app-dialog [open]="!!writing()" (closed)="writing.set('')">
            <h2 head>{{ title() }}</h2>
            @if (writing()) {<app-composer [kind]="kind()" [sheet]="true" />}
          </app-dialog>
        }

        <app-record-form [object]="o.name" [rec]="r" [(open)]="editing" (saved)="took($event)" />
        @if (kind().foot; as part) {<ng-container *ngComponentOutlet="part; inputs: { kind: kind() }" />}
        @if (merging()) {@defer {<app-same-merge [object]="o.name" [from]="r" (merged)="mergedInto($event.keep_id)" (closed)="merging.set(false)" />}}
        <app-dialog [open]="owning()" (closed)="owning.set(false)">
          <h2 head>{{ t('record.hand_over', 'Hand over') }}</h2>
          <div class="dialog-body">@if (owning() && s().owner; as f) {<div class="field"><label for="newowner">{{ t('record.new_owner', 'New owner') }}</label><app-input [object]="o.name" [field]="f" [rec]="held()" [among]="owners.hasValue() ? owners.value() : []" for="newowner" (changed)="held.set($event)" />
            @if (held()['owner_id.name']; as who) {<p class="meta hand-told"><app-i m="bell" [s]="14" />{{ t('record.hand_told', '{name} is told in their notifications.', { name: who }) }}</p>}</div>
            @if (kind().along; as part) {<ng-container *ngComponentOutlet="part; inputs: { kind: kind() }" />}
          }</div>
          <footer class="dialog-foot"><button type="button" class="btn quiet" (click)="owning.set(false)">{{ t('common.cancel', 'Cancel') }}</button><button type="button" class="btn primary" [disabled]="held()['owner_id'] == null" (click)="changeOwner()">{{ t('record.hand_over', 'Hand over') }}</button></footer>
        </app-dialog>
        <app-dialog [open]="deleting()" (closed)="deleting.set(false)">
          <h2 head>{{ t('record.delete_q', 'Delete “{name}”?', { name: brief(title()) }) }}</h2>
          <div class="dialog-body"><p>{{ t('record.delete_said', 'It goes to the Recycle Bin with what belongs to it, and can be restored from there.') }}</p></div>
          <footer class="dialog-foot"><button type="button" class="btn quiet" (click)="deleting.set(false)">{{ t('common.cancel', 'Cancel') }}</button><button type="button" class="btn primary" (click)="remove()">{{ t('common.delete', 'Delete') }}</button></footer>
        </app-dialog>
      } @else if (problem(); as p) {
        <div class="state" [attr.role]="p.gone ? null : 'alert'">
          @if (p.gone) {<span class="ghost" aria-hidden="true"><app-tile [object]="o.name" size="lg" /><i></i><i></i></span>} @else {<span class="lg"><app-i m="failed" [s]="24" /></span>}
          <h2>{{ p.gone ? t('record.no_such', 'There’s no such {object, lower}', { object: o.label }) : t('record.failed', 'The {object, lower} didn’t load', { object: o.label }) }}</h2><p>{{ p.gone ? t('record.no_such_why', 'It may have been deleted, or it isn’t yours to see.') : p.text }}</p>
          @if (p.gone) {<div class="state-a"><a class="btn primary" [routerLink]="['/o', o.name]">{{ t('record.all_of', 'All {plural, lower}', { plural: o.plural_label }) }}</a><a class="btn" routerLink="/bin"><app-i m="bin" [s]="18" />{{ t('record.look_in_bin', 'Look in the Recycle Bin') }}</a></div>} @else {<button type="button" class="btn" (click)="load()"><app-i m="refresh" [s]="18" />{{ t('common.try_again', 'Try again') }}</button>}
        </div>
      } @else {
        <section class="card hd skel-hd" role="status" [attr.aria-label]="t('common.loading', 'Loading')">
          <div class="hd-top"><span class="skel sq lg"></span><span class="skel-col"><span class="skel tall" [style.width.px]="280"></span><span class="skel" [style.width.px]="160"></span></span></div>
          @if (stageField() || facts()) {<span class="skel pathbone"></span>}
        </section>
        <nav class="rtabs bone" aria-hidden="true"><span class="skel" [style.width.px]="64"></span><span class="skel" [style.width.px]="54"></span></nav>
        <div class="rc">
          <div class="rc-main"><span class="skel cmpbone hide-phone"></span><div class="tl-bone">@for (w of [46, 72, 58]; track w) {<span class="tl-i"><span class="skel sq round"></span><span class="skel" [style.width.%]="w"></span></span>}</div></div>
          <aside class="rc-side"><section class="card skel-c"><span class="skel" [style.width.%]="80"></span><span class="skel" [style.width.%]="65"></span><span class="skel" [style.width.%]="72"></span></section></aside>
        </div>
      }
    } @else if (api.cat()) {
      <app-state m="records" [line]="t('record.nothing_here', 'There’s nothing at this address.')"><a class="btn" routerLink="/">{{ t('common.go_home', 'Go home') }}</a></app-state>
    }
  `,
})
export class RecordPage implements RecordView {
  readonly object = input.required<string>();
  readonly id = input.required<string>();
  protected readonly api = inject(Api);
  protected readonly valueDashes = valueDashes;
  protected readonly linkedApps = linkedApps;
  private readonly records = inject(RecordApi);
  private readonly shell = inject(Shell);
  private readonly router = inject(Router);
  private readonly toasts = inject(Toasts);
  private readonly tabTitle = inject(Title);
  protected readonly lower = lower;
  protected readonly t = t;
  protected readonly brief = brief;
  protected readonly when = when;
  private readonly closerPop = viewChild<Pop>('closer');
  private readonly fixerPop = viewChild<Pop>('fixer');
  private readonly timeline = viewChild(TimelineOf);
  private readonly side = viewChild<ElementRef<HTMLElement>>('side');

  protected readonly o = computed(() => this.api.object(this.object()));
  private readonly known = computed(() => !!this.o());
  readonly rec = signal<Rec | undefined>(undefined);
  protected readonly problem = signal<{ gone: boolean; text: string } | undefined>(undefined);
  readonly related = signal<RelatedList[] | undefined>(undefined);
  private readonly path = signal<Path | undefined>(undefined);
  readonly next = signal<Next | undefined>(undefined);
  private readonly past = signal<Past[]>([]);
  protected readonly following = signal(false);
  protected readonly tab = signal<'activity' | 'details'>('activity');
  readonly writing = signal('');
  readonly replying = signal(false);
  readonly tick = signal(0);
  readonly sum = signal<number | undefined>(undefined);
  protected readonly editing = signal(false);
  protected readonly owning = signal(false);
  protected readonly deleting = signal(false);
  protected readonly merging = signal(false);
  protected readonly asking = signal(false);
  protected readonly waits = signal(false);
  protected readonly held = signal<Rec>({});
  protected readonly owners = resource({ params: () => (this.owning() ? { object: this.object(), id: +this.id() } : undefined), loader: ({ params }) => this.records.readers(params.object, params.id) });
  private readonly refused = signal<Need[]>([]);
  protected readonly wanted = signal<Stage | undefined>(undefined);
  protected readonly closing = signal<Need[]>([]);
  protected readonly fixing = signal<Need | undefined>(undefined);
  protected readonly fixError = signal('');
  protected readonly justDone = signal<string | number | undefined>(undefined);
  protected readonly justMet = signal('');
  protected readonly guideOpen = signal(false);
  protected readonly phone = signal(this.api.browser && matchMedia('(max-width: 639.98px)').matches);
  private loads = 0;

  protected readonly kind: Signal<RecordKind> = made(() => `${this.object()} ${this.id()}`, (object): RecordKind => new (partOf('record', object) ?? RecordKind)(this));
  protected readonly facts = computed(() => app.objects[this.object()]?.path);
  protected readonly merges = computed(() => !!app.parts['same'] && !!this.o()?.fields.some(f => f.name === 'owner_id'));
  protected readonly mayChange = computed(() => !!this.o()?.may.change && this.rec()?.['_may']?.change !== false && !this.waits());
  readonly may = this.mayChange;
  protected readonly hushed = computed(() => this.replying() || this.asking() || this.waits() || this.editing() || this.owning() || this.deleting() || this.kind().busy() || !!this.writing() || !!this.closerPop()?.open() || !!this.fixerPop()?.open());

  protected readonly s = computed(() => summary(this.api, this.o()!));
  private readonly nameField = computed(() => this.s().name?.name ?? 'id');
  private readonly told = computed(() => (this.s().name?.type === 'auto_number' ? this.s().rest.find(f => f.type === 'text') : undefined));
  readonly title = computed(() => String(this.rec()?.[this.told()?.name ?? this.nameField()] ?? ''));
  protected readonly number = computed(() => (this.told() && this.rec() ? called(this.rec()![this.nameField()]) : ''));
  protected readonly quiet = computed(() => this.kind().quiet());
  protected readonly links = computed(() => {
    const r = this.rec(), f = this.s().sub;
    return f && r?.[f.name] != null ? [{ id: r[f.name] as number, object: (r[f.name + '.object'] ?? f.lookup) as string, name: r[f.name + '.name'] as string }] : [];
  });
  protected readonly owner = computed(() => {
    const r = this.rec();
    if (!r || this.api.cat()?.alone) return undefined;
    const person = r['owner_id.name'] as string | null, team = r['owner_team_id.name'] as string | null;
    return person || team ? { face: person ?? team!, team: !person, name: [person, team].filter(Boolean).join(' · ') } : undefined;
  });
  protected readonly reach = computed<Way[]>(() => (this.rec() ? this.kind().reach() : []));
  protected readonly stageField = computed(() => this.o()?.fields.find(f => f.type === 'stage'));
  protected readonly pipe = computed(() => this.api.cat()?.pipelines.find(p => p.object === this.object() && p.stages.some(st => st.id === this.rec()?.['stage_id'])) ?? this.api.pipeline(this.object()));
  protected readonly isPath = computed(() => this.api.isPath(this.pipe()));
  protected readonly mark = computed(() => (this.isPath() ? this.api.dashes(this.rec()?.[this.stageField()!.name]) : valueDashes(this.api, this.object(), this.valueNow())));
  private readonly stageNow = computed(() => (this.stageField() && this.rec() ? this.api.stage(this.rec()![this.stageField()!.name]) : undefined));
  protected readonly status = computed(() => (this.isPath() ? undefined : this.stageNow()));
  protected readonly statusList = computed(() => (this.pipe()?.stages ?? []).filter(st => st.is_active));
  protected readonly stale = computed(() => { const r = this.rec(); return r && this.api.stalled(r) && !this.api.closed(this.object(), r) ? age(r['last_activity_at']) : ''; });
  protected readonly quietWhy = computed(() => this.kind().stalls(this.stale(), this.api.stage(this.rec()?.['stage_id'])?.stall_days ?? 14));
  protected readonly likely = computed(() => {
    const r = this.rec(), f = this.api.field(this.object(), 'probability');
    if (!r || !f || r['probability'] == null || this.o()!.hidden.includes('probability') || this.api.closed(this.object(), r)) return undefined;
    const p = pct(r['probability'] / 100);
    return { p: r['probability'] as number, why: r['expected_revenue'] != null ? t('record.likely_weighted', '{p} likely · {amount} weighted', { p, amount: this.api.money(r['expected_revenue']) }) : t('record.likely', '{p} likely', { p }) };
  });
  protected readonly day = computed(() => {
    const r = this.rec(), f = this.s().date;
    if (!r || !f || r[f.name] == null || this.told()) return undefined;
    const v = String(r[f.name]), end = r['end_at'] as string | undefined, late = /^(close|due|expiration|end)_date$/.test(f.name) && daysTo(v) < 0 && !this.api.closed(this.object(), r);
    const said = v.length <= 10 ? when(v) : f.name === 'start_at' && end ? t('record.from_to', '{from} – {to}', { from: dayTime(v), to: timeOf(end) }) : dayTime(v);
    return { label: f.label, when: said, until: until(v), late, agent: !!this.kind().talk.past()?.some(x => x['kind'] === 'change' && x['through'] && x['field'] === f.name) };
  });
  protected readonly amount = computed(() => {
    const r = this.rec(), f = this.s().amount;
    if (!r || !f) return undefined;
    if (this.o()!.hidden.includes(f.name)) return { hidden: true, label: f.label, text: '', lines: false };
    const sum = this.sum();
    return sum ?? r[f.name] != null ? { hidden: false, label: f.label, text: this.api.money(sum ?? r[f.name], app.objects[this.object()]?.exact), lines: sum != null || r['has_manual_' + f.name] === false } : undefined;
  });
  protected readonly extra = computed(() => {
    const said = new Set([...this.quiet().fields, this.s().sub?.name, this.told()?.name, 'priority', 'email', 'phone', 'status', 'type', ...(this.s().date?.name === 'start_at' ? ['end_at'] : [])]);
    return this.kind().leads ? this.s().rest.filter(f => !said.has(f.name) && this.rec()?.[f.name] != null && this.rec()?.[f.name] !== '').slice(0, 2) : [];
  });
  protected readonly inHead = computed(() => {
    const s = this.s();
    return new Set([this.nameField(), this.told()?.name, s.amount?.name, this.stageField()?.name, s.date && !this.told() ? s.date.name : undefined, s.sub?.name, ...this.quiet().fields, ...this.extra().map(f => f.name), ...this.kind().known(),
      ...(this.likely() ? ['probability'] : []), ...(this.status() ? ['priority'] : []), 'owner_id', 'owner_team_id'].filter((n): n is string => !!n));
  });
  protected readonly doings = computed(() => {
    const all = this.kind().menu();
    return { first: all.filter(d => d.at === 'first'), then: all.filter(d => !d.at), last: all.filter(d => d.at === 'last') };
  });

  protected readonly pipelines = computed(() => (this.api.cat()?.pipelines ?? []).filter(p => p.object === this.object() && p.is_active).length);
  private readonly valueNow = computed(() => String(this.rec()?.[this.facts()?.field ?? ''] ?? ''));
  protected readonly converted = computed(() => !!this.facts() && !!this.rec()?.[this.facts()!.at]);
  private readonly lost = computed(() => !!this.facts() && this.valueNow() === lostValue(this.api, this.object()));
  readonly ended = computed(() => (this.facts() ? this.converted() || this.lost() : ['won', 'lost'].includes(this.stageNow()?.category ?? '')));
  protected readonly won = computed(() => (this.facts() ? this.converted() : this.stageNow()?.category === 'won'));
  protected readonly stageName = computed(() => (this.facts() ? (this.converted() ? this.facts()!.won() : this.valueWord(this.valueNow())) : (this.stageNow()?.name ?? '')));
  protected readonly closers = computed(() => (this.isPath() ? (this.pipe()?.stages ?? []).filter(st => st.is_active && (st.category === 'won' || st.category === 'lost')) : []));
  protected readonly endWord = computed(() => (this.facts() ? (this.converted() ? this.facts()!.won() : this.facts()!.lost.word()) : this.closers().map(c => (c.category === 'won' ? t('record.won', 'Won') : t('record.lost', 'Lost'))).join(' / ')));
  protected readonly asked = computed(() => Object.fromEntries((this.path()?.stages ?? []).map(st => [st.id, st.needs])));
  private readonly valueDays = computed(() => {
    const r = this.rec(), days = new Map<string, number>();
    if (!r) return days;
    const moves = this.past().filter(p => p.field === this.facts()!.field).reverse();
    let at = moves.length ? String(moves[0].old_value) : this.valueNow(), since = new Date(r['created_at']).getTime();
    for (const m of [...moves, undefined]) {
      const til = m ? new Date(m.changed_at).getTime() : Date.now();
      days.set(at, (days.get(at) ?? 0) + (til - since) / 86_400_000);
      if (m) { at = String(m.new_value); since = til; }
    }
    return days;
  });
  protected readonly steps = computed<Step[]>(() => {
    if (!this.rec()) return [];
    const ended = this.ended(), state = (i: number, at: number) => (ended || i < at ? 'done' : i === at ? 'now' : 'next');
    if (this.facts()) {
      const open = (this.api.field(this.object(), this.facts()!.field)?.values ?? []).filter(v => v.is_active && v.meaning !== 'converted' && v.value !== lostValue(this.api, this.object()));
      const at = open.findIndex(v => v.value === this.valueNow()), days = this.valueDays();
      return open.map((v, i) => ({ key: v.value, name: v.label, value: v.value, state: state(i, at), days: days.has(v.value) && (i <= at || ended) ? Math.round(days.get(v.value)!) : undefined }));
    }
    const now = this.stageNow();
    if (!now || !this.isPath()) return [];
    const spent = new Map((this.path()?.stages ?? []).map(st => [st.id, st.days])), stages = this.pipe()!.stages.filter(st => (st.is_active || st.id === now.id) && st.category !== 'won' && st.category !== 'lost');
    const at = stages.indexOf(now);
    return stages.map((stage, i) => ({ key: stage.id, name: stage.name, stage, state: state(i, at), days: spent.get(stage.id) && (i <= at || ended) ? Math.round(spent.get(stage.id)!) : i === at && spent.has(stage.id) ? 0 : undefined }));
  });
  protected readonly here = computed(() => (this.closerPop()?.open() ? this.steps().length : this.at() - 1));
  protected readonly columns = computed(() => [...this.steps(), 0].map((_, i) => (i === this.here() ? '1.5fr' : '1fr')).join(' '));
  protected readonly at = computed(() => (this.ended() ? this.steps().length + 1 : this.steps().findIndex(st => st.state === 'now') + 1));
  protected readonly nowDays = computed(() => this.steps().find(st => st.state === 'now')?.days);
  protected daysIn(n: number) { return n ? span(n * 1440) : since(today()); }
  protected readonly hung = computed<Need[]>(() => {
    const to = this.wanted()?.id ?? this.next()?.act?.stage_id, ahead = this.path()?.stages?.find(st => st.id === to)?.needs ?? [];
    const told = this.refused().filter(n => !ahead.some(a => a.field && a.field === n.field));
    return this.ended() || this.closerPop()?.open() ? [] : [...ahead.map(a => ({ ...a, is_met: a.is_met && !this.refused().some(n => n.field === a.field) })), ...told];
  });
  protected readonly ahead = computed(() => this.wanted()?.name ?? this.next()?.act?.stage ?? t('record.next_stage', 'the next stage'));
  protected readonly guide = computed(() => {
    const [line, ...rest] = (this.ended() || this.closerPop()?.open() ? '' : (this.stageNow()?.guidance ?? '')).trim().split('\n');
    return line ? { line: line.trim(), more: rest.join('\n').trim() } : undefined;
  });
  protected readonly pathAsks = computed(() => this.hung().flatMap(n => (!n.is_met && n.field ? [n.field] : [])));
  protected readonly blocked = computed(() => this.hung().find(n => n.is_blocking && !n.is_met));
  protected readonly leads = computed(() => (this.acts().some(a => a.key === 'need' && a.filled) ? this.fixNeed() : undefined));
  protected readonly ends = computed(() => this.acts().filter(a => a.key !== 'need'));

  private readonly stageAct = computed<Move | undefined>(() => {
    const act = this.next()?.act, r = this.rec();
    if (!r || !this.mayChange()) return undefined;
    if (this.status()) {
      const all = this.statusList(), solved = all.find(st => st.category === 'solved'), open = all.find(st => st.category === 'open');
      if (this.api.closed(this.object(), r)) return open && { word: t('record.reopen', 'Reopen'), run: () => this.move(open), quiet: true };
      return solved && { word: t('record.solve', 'Solve'), glyph: 'done', run: () => this.move(solved) };
    }
    if (!act || this.ended()) return undefined;
    const complete = { word: t('record.stage_complete', 'Mark stage complete'), short: t('record.complete', 'Complete'), glyph: 'done' as Meaning };
    if (act.kind === 'close') return { ...complete, run: from => { this.startClose(); this.closerPop()!.show(from); } };
    if (act.kind !== 'move') return this.kind().step(act);
    const to = this.api.stage(act.stage_id!);
    return to && { ...complete, run: () => this.move(to) };
  });
  private readonly fixNeed = computed(() => (this.mayChange() ? this.hung().find(n => n.is_blocking && !n.is_met && n.can_do_now && n.field) : undefined));
  readonly acts: Signal<Act[]> = computed(() => {
    const due = this.kind().due(), stage = this.stageAct(), need = this.fixNeed(), out: Act[] = due ? [due] : [];
    if (this.blocked()) { if (need && !due) out.push({ key: 'need', word: this.needWord(need), run: from => this.fix(need, from), filled: true }); }
    else if (stage) out.push({ ...stage, key: 'stage', filled: !due && !stage.quiet });
    return this.kind().also(out);
  });
  protected readonly bar = computed(() => (this.steps().length ? this.acts().filter(a => a.filled).slice(0, 1) : this.acts()));
  protected dialed(href: string) { return this.acts().some(a => a.filled && a.href === href); }
  protected readonly spare = computed(() => this.acts().filter(a => !a.filled).map(a => (a.short ? { ...a, name: a.word, word: a.short } : a)));

  private readonly more = viewChild<ElementRef<HTMLElement>>('mb');
  // What the page offers in its head and its menu, by name.
  private readonly commands = computed<Command[]>(() => {
    const r = this.rec(), o = this.o(), may = this.mayChange(), me = this.api.me()!, says = this.title();
    if (!r || !o) return [];
    const does = (label: string, glyph: Meaning, run: () => void) => ({ label, glyph, says, run });
    const doing = ({ word, glyph, link, query, run }: Doing) => (link ? [does(word, glyph, () => this.router.navigate(link, { queryParams: query }))] : run ? [does(word, glyph, run)] : []);
    return [
      ...this.acts().flatMap(a => (a.run ? [does(a.name ?? a.word, a.glyph ?? 'done', () => a.run!(this.more()!.nativeElement))] : [])),
      ...(may ? [does(this.kind().talk.words().write, 'note', () => this.writing.set('note')), ...this.kind().talk.writes().map(w => does(w.act, w.glyph, () => this.writing.set(w.key))), does(t('common.edit', 'Edit'), 'edit', () => this.editing.set(true))] : []),
      ...(may && this.s().owner && !this.api.cat()?.alone ? [
        ...(r['owner_id'] === me.id ? [] : [does(t('record.assign_me', 'Assign to me'), 'owner', () => { this.held.set({ owner_id: me.id, 'owner_id.name': me.name }); this.changeOwner(); })]),
        { ...does(t('record.change_owner', 'Change owner'), 'owner', () => this.startHand()), also: t('record.owner_also', 'assign hand over') },
      ] : []),
      ...this.kind().menu().flatMap(doing),
      ...(o.may.create ? [does(t('record.clone', 'Clone'), 'copy', () => this.clone(r))] : []),
      does(this.following() ? t('record.unfollow', 'Unfollow') : t('record.follow', 'Follow'), 'follow', () => this.follow()),
    ];
  });

  constructor() {
    inject(Commands).add(this.commands, inject(DestroyRef));
    effect(() => {
      this.kind();
      if (!this.known()) return;
      untracked(() => {
        this.rec.set(undefined); this.related.set(undefined); this.path.set(undefined); this.next.set(undefined); this.past.set([]);
        this.refused.set([]); this.wanted.set(undefined); this.closing.set([]); this.sum.set(undefined); this.replying.set(false);
        this.tab.set('activity'); this.writing.set('');
        this.load(true);
      });
    });
    effect(() => {
      if (this.rec() && this.o()) this.tabTitle.setTitle(`${this.title()} · ${app.name}`);
    });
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
      const narrow = matchMedia('(max-width: 639.98px)'), turned = () => { if (!untracked(this.writing)) this.phone.set(narrow.matches); };
      narrow.addEventListener('change', turned);
      effect(onCleanup => onCleanup(() => narrow.removeEventListener('change', turned)));
      effect(() => { if (!this.writing()) turned(); else if (!this.phone()) this.tab.set('activity'); });
    }
  }

  async load(first = false) {
    const mine = ++this.loads, object = this.object(), id = +this.id(), kind = this.kind();
    this.problem.set(undefined);
    try {
      const rec = await kind.read(id);
      if (mine !== this.loads) return;
      this.rec.set(rec);
      if (first) this.api.seen(object, id, this.title());
      const [related, path, next, past, own, following] = await Promise.all([
        this.records.related(object, id), this.stageField() ? this.records.path(object, id) : undefined, this.records.next(object, id), this.facts() ? this.records.history(object, id) : [],
        kind.load(rec), first ? this.records.following(object, id) : undefined,
      ]);
      if (mine !== this.loads) return;
      own?.();
      this.related.set(related); this.path.set(path); this.next.set(next); this.past.set(past);
      if (following) this.following.set(following.following);
      this.tick.update(n => n + 1);
    } catch (e) {
      if (mine !== this.loads || this.rec()) return;
      const told = refusal(e);
      if (told.status === 404) this.api.forget(id);
      this.problem.set({ gone: told.status === 404 || told.status === 403, text: told.lines[0].text });
    }
  }

  took(rec: Rec | void) {
    if (rec) this.rec.set(rec);
    this.load();
  }
  wrote() {
    this.timeline()?.load(true);
    this.load();
  }
  details() { this.tab.set('details'); }

  protected mergedInto(id: number) {
    this.merging.set(false);
    if (id === +this.id()) this.wrote();
    else this.router.navigate(['/o', this.object(), id]);
  }
  protected merge(change: Rec) { return { ...this.held(), ...change }; }

  private valueWord(value: string) { return this.api.field(this.object(), this.facts()!.field)?.values?.find(v => v.value === value)?.label ?? value; }
  protected whyNot(n: Need) {
    const f = this.api.field(this.object(), n.field ?? '');
    return f ? t('record.needs_field', 'Needs {field, lower}', { field: f.label }) : n.text;
  }
  protected valueOf(n: Need) {
    const f = this.api.field(this.object(), n.field ?? ''), v = f && this.rec()?.[f.name];
    return !f || v == null || v === '' || f.type === 'checkbox' ? '' : f.type === 'lookup' ? String(this.rec()?.[f.name + '.name'] ?? '') : f.values?.find(x => x.value === v)?.label ?? (['date', 'datetime'].includes(this.api.kind(f)) ? when(v) : String(v));
  }
  protected metWord(n: Need) { const v = this.valueOf(n); return v ? t('record.need_value', '{field}: {value}', { field: this.needWord(n), value: v }) : this.needWord(n); }
  protected needWord(n: Need) {
    const f = this.api.field(this.object(), n.field ?? '');
    return !f ? n.text : n.is_met || f.type === 'checkbox' ? f.label : t('record.add_the', 'Add the {field, lower}', { field: f.label });
  }

  protected async go(st: Step) {
    if (!st.stage) return void this.setValue(st.value!);
    if (!(await this.move(st.stage)) && this.refused().length) this.toasts.show(this.refused().map(n => n.text).join(' '));
  }

  protected async move(to: Stage, values: Rec = {}): Promise<boolean> {
    const f = this.stageField()!, was = this.rec()!;
    try {
      const got = await this.records.move(this.object(), was['id'], to.id, values, { [f.name]: was[f.name] });
      if (!got.moved) {
        this.wanted.set(to);
        this.refused.set(got.needs ?? []);
        return false;
      }
      this.refused.set([]); this.wanted.set(undefined);
      this.justDone.set(was[f.name]);
      this.took(got.record);
      return true;
    } catch (e) {
      this.say(e);
      return false;
    }
  }

  private async setValue(value: string, more: Rec = {}): Promise<Need[]> {
    const was = this.rec()!, { field } = this.facts()!;
    try {
      const got = await this.api.change(this.object(), was['id'], { [field]: value, ...more }, { [field]: was[field] });
      this.justDone.set(was[field]);
      this.took(got);
      return [];
    } catch (e) {
      const told = refusal(e);
      if (told.status !== 400) this.say(e);
      return told.lines.map(l => ({ field: l.field, text: l.text, is_blocking: true, is_met: false, can_do_now: true }));
    }
  }

  protected startClose() {
    this.closing.set([]);
    this.refused.set([]); this.wanted.set(undefined);
  }

  protected async close(as: Closed) {
    const id = this.rec()!['id'] as number;
    if (!as.stage) {
      const needs = await this.setValue(lostValue(this.api, this.object())!, as.values);
      if (needs.length) return this.closing.set(needs);
    } else if (!(await this.move(as.stage, as.values))) {
      this.closing.set(this.refused());
      return this.refused.set([]);
    }
    this.closerPop()!.close();
    if (as.note) {
      await this.records.log(this.object(), id, { kind: 'note', body: as.note });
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

  protected async fixed(n: Need, value: unknown = this.held()[n.field!]) {
    const to = this.wanted(), was = this.rec()!;
    if (value == null || value === '') return;
    this.justMet.set(n.field!);
    if (to) {
      if (await this.move(to, { [n.field!]: value })) return this.fixerPop()!.close();
      if (!this.refused().some(x => x.field === n.field)) {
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

  protected clone(r: Rec) {
    const o = this.o()!, copy: Rec = {};
    for (const f of o.fields) {
      if (!this.api.editable(o, f) || r[f.name] == null || f.name.startsWith('owner_')) continue;
      copy[f.name] = r[f.name];
      if (f.type === 'lookup') { copy[f.name + '.name'] = r[f.name + '.name']; copy[f.name + '.object'] = r[f.name + '.object']; }
    }
    this.shell.new(o.name, copy);
  }

  protected async follow() {
    const on = !this.following();
    this.following.set(on);
    try {
      await this.records.follow(this.object(), +this.id(), on);
      this.toasts.show(on ? t('about.following', 'Following') : t('record.unfollowed', 'No longer following'));
      this.tick.update(n => n + 1);
    } catch (e) {
      this.following.set(!on);
      this.toasts.show(refusal(e).lines[0].text);
    }
  }

  protected startHand() {
    this.held.set({});
    this.owning.set(true);
    this.kind().handing();
    setTimeout(() => document.getElementById('newowner')?.focus());
  }

  protected changeOwner() {
    const was = this.rec()!, to = this.held(), o = this.o()!, id = was['id'], name = String(to['owner_id.name'] ?? ''), along = this.kind().hand();
    const here = () => this.object() === o.name && this.rec()?.['id'] === id, record = this.title();
    this.owning.set(false);
    this.rec.set({ ...was, ...to });
    this.toasts.show(t('record.handed', 'Handed to {name}', { name }), {
      undo: () => { if (here()) this.rec.set(was); },
      commit: async () => {
        const got = await this.api.change(o.name, id, { owner_id: to['owner_id'] }, { owner_id: was['owner_id'] });
        await along?.(to['owner_id']);
        if (got['out_of_sight']) {
          this.api.forget(id);
          this.toasts.show(t('record.handed_away', '{name} has {record} now', { name, record }));
          if (here()) this.router.navigate(['/o', o.name]);
        } else if (here()) this.took(got);
      },
    });
  }

  protected async remove() {
    const r = this.rec()!, o = this.o()!;
    this.deleting.set(false);
    try {
      await this.api.remove(o.name, r['id']);
      this.api.forget(r['id']);
      this.toasts.show(t('record.deleted', 'Deleted “{name}”', { name: brief(this.title()) }), { undo: async () => { await this.api.restore(r['id']); this.router.navigate(['/o', o.name, r['id']]); } });
      this.router.navigate(['/o', o.name]);
    } catch (e) {
      this.say(e);
    }
  }
  private say(e: unknown) { this.toasts.show(refusal(e).lines.map(l => l.text).join(' ')); }
}
