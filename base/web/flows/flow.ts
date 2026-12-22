import { NgComponentOutlet } from '@angular/common';
import { Component, ElementRef, computed, effect, inject, input, signal, untracked, viewChild } from '@angular/core';
import { Router, RouterLink } from '@angular/router';
import { Hold } from '../marks/hold';
import { Api, Hit, refusal } from '../api';
import { brief, dayTime, hourOf, list, since, span, when } from '../format';
import { Lookup } from '../form/input';
import { Add, Count, Glyph, Info, Late, Phrase, Tile } from '../marks/marks';
import { RunDot, RunMark } from '../marks/marks-setup';
import { Pop } from '../marks/pop';
import { Checked, Done, Flow, FlowSpec, FlowVersion, Run, SetupApi, Step, runDots, skipped } from '../setup/api';
import { exampleOf, token } from '../setup/formula';
import { startOn } from '../setup/kind';
import { Condition } from './condition';
import { activities, asItIs, kind, kinds, own, ownTrigger, runsFor, triggers } from './kinds';
import { FlowPicks } from './picks';
import { FlowStep, Said } from './step';
import { Words, condition, does, need, vowel, when as whenWords } from './words';
import { bold, parts, slot, t } from '../i18n';
import { insertable } from '../setup/rules';
import { Toasts } from '../../ui';

type Open = number | 'when' | 'if' | 'stop' | null;

@Component({
  selector: 'app-setup-flow',
  imports: [Add, Count, Condition, FlowStep, Glyph, Hold, Info, Late, Lookup, NgComponentOutlet, Phrase, Pop, RouterLink, RunMark, Tile, Words],
  template: `
    <a class="back" routerLink="/setup/flows"><app-i m="back" [s]="14" [b]="true" />{{ t('move.setup.flow', 'Flows') }}</a>
    @if (failed()) {
      <div class="state" role="alert"><span class="lg"><app-i m="failed" [s]="24" /></span><h2>{{ t('flow.page.failed', 'The flow didn’t load') }}</h2><p>{{ failed() }}</p><div class="state-a"><button type="button" class="btn" (click)="load()"><app-i m="refresh" [s]="18" />{{ t('common.try_again', 'Try again') }}</button><a class="btn quiet" routerLink="/setup/flows">{{ t('flow.page.all', 'All flows') }}</a></div></div>
    } @else if (!spec()) {
      <div class="fw" role="status" [attr.aria-label]="t('common.loading', 'Loading')"><div><span class="skel" style="width:260px;height:26px;margin-bottom:28px"></span><ol class="fw-rail">@for (r of [0, 1, 2, 3]; track r) {<li class="fw-step"><span class="fw-node"></span><div class="fw-card bone"><span class="skel" style="width:44px"></span><span class="skel" [style.width.%]="30 + r * 9"></span></div></li>}</ol></div></div>
    } @else {
      @let s = spec()!;
      @let f = flow();
      <header class="fw-head">
        <div class="fw-ht" #ht>
          <input class="fw-name" [value]="s.name" [placeholder]="t('flow.page.name_it', 'Name the flow')" [attr.aria-label]="t('flow.page.name', 'Flow name')" [class.invalid]="!!said()['name']" (input)="edit({ name: $any($event.target).value })" />
          <p class="fw-state">
            @if (f) {
              <label class="pp-on" [title]="blocked() && !f.is_active ? blocked() : ''"><input type="checkbox" role="switch" class="swi" [checked]="f.is_active" [disabled]="!f.is_active && (!!blocked() || dirty())" [attr.aria-label]="t('pipelines.on', 'On')" (change)="turn($any($event.target).checked)" /><span>{{ f.is_active ? t('pipelines.on', 'On') : t('pipelines.off', 'Off') }}</span></label>
              @if (f.is_active && f.live_version) {<span class="meta">{{ t('flow.page.version', 'Version {n}', { n: f.live_version }) }}</span>}
              @if (f.failed_last_day) {<app-late>{{ t('flow.page.failed_day', '{n, plural, one {# run} other {# runs}} failed in the last day', { n: f.failed_last_day }) }}</app-late>}
              @if (f.waiting_runs) {<span class="meta">{{ t('flow.page.waiting', '{n, number} waiting', { n: f.waiting_runs }) }}</span>}
              @if (f.last_run_at) {<span class="meta">{{ t('flow.page.last_ran', 'Last ran {when}', { when: since(f.last_run_at) }) }}</span>}
            } @else {
              <span class="meta">{{ t('flow.page.unsaved', 'Not saved yet') }}</span>
            }
            @if (said()['name']; as e) {<app-late>{{ e.text }}</app-late>}
          </p>
        </div>
        <span class="grow"></span>
        <div class="fw-acts">
          <a class="fw-pin only-phone" [class.gone]="!headGone()" routerLink="/setup/flows" [attr.aria-label]="t('flow.page.back', 'Back to Flows')"><app-i m="back" [s]="16" [b]="true" /><b>{{ s.name || t('flows.new', 'New flow') }}</b><span class="meta">{{ f ? (f.is_active ? t('pipelines.on', 'On') : t('pipelines.off', 'Off')) : t('flow.page.unsaved', 'Not saved yet') }}</span></a>
          @if (s.object) {<button type="button" class="btn" [class.on]="trying()" [attr.aria-pressed]="trying()" (click)="trying.set(!trying()); tried.set(undefined); quiet()">{{ t('flow.page.try', 'Try it') }}</button>}
          <button type="button" class="btn" [class.primary]="dirty() && !wrong()" [disabled]="!dirty() || busy()" [title]="wrong()" (click)="save()">{{ t('common.save', 'Save') }}</button>
        </div>
      </header>

      @if (f && waits(); as v) {
        <section class="fw-ver" [class.stop]="!!v.problems?.length || !!unfinished().length" [attr.aria-label]="t('flow.page.saved', 'The saved version')">
          <p><app-phrase [of]="parts('flow.page.not_running', '{version} is saved and not running.{live, plural, =0 {} other { Version # still is.}}', { version: bold(t('flow.page.version', 'Version {n}', { n: v.number })), live: f.is_active ? f.live_version ?? 0 : 0 })" /></p>
          @if (v.problems?.length || unfinished().length) {<ul>@for (p of v.problems ?? []; track p) {<li><app-i m="blocks" [s]="16" />{{ p }}</li>}@for (u of unfinished(); track u.at) {<li><app-i m="blocks" [s]="16" /><button type="button" class="fw-fix" (click)="open.set(u.at)">{{ u.text }}</button></li>}</ul>}
          @else {<button type="button" class="btn" [class.primary]="!dirty()" [disabled]="dirty() || busy()" [title]="dirty() ? t('flow.page.save_first', 'Save first') : ''" (click)="turn(true)">{{ t('flow.page.run_version', '{on, select, yes {Run version {n}} other {Switch it on}}', { on: f.is_active ? 'yes' : 'no', n: v.number }) }}</button>}
        </section>
      }
      @if (switchSaid()) {<p class="form-error" role="alert"><app-i m="late" [s]="18" />{{ switchSaid() }}</p>}

      @if (f) {
        <nav class="views fw-tabs only-phone" [attr.aria-label]="t('flow.page.flow', 'Flow')"><a [class.on]="tab() === 'steps'" [attr.aria-current]="tab() === 'steps' ? 'page' : null" (click)="tab.set('steps')" tabindex="0" (keydown.enter)="tab.set('steps')">{{ t('flow.page.steps', 'Steps') }}</a><a [class.on]="tab() === 'runs'" [attr.aria-current]="tab() === 'runs' ? 'page' : null" (click)="tab.set('runs')" tabindex="0" (keydown.enter)="tab.set('runs')">{{ t('flow.page.runs', 'Runs') }}@if (runs()?.length; as n) {<app-count [n]="n" />}</a></nav>
      }

      <div class="fw" [class.runs]="tab() === 'runs'">
        <div class="fw-main">
          @if (trying()) {
            <section class="fw-try" [attr.aria-label]="t('flow.page.try', 'Try it')">
              <label [for]="'fw-try'">{{ t('flow.page.try_on', 'Try it on {vowel, select, yes {an} other {a}} {object}', { vowel: vowel(object()!.label), object: object()!.label.toLowerCase() }) }}</label><app-info [text]="t('flow.page.try_about', 'What each step would do to this record as it is now. Nothing is written, sent or asked.')" />
              <app-lookup for="fw-try" [object]="s.object!" [id]="sample()?.id ?? null" [name]="sample()?.name ?? null" (picked)="tryOn($event)" />
              @if (triedSaid()) {<app-late>{{ triedSaid() }}</app-late>} @else if (tried() && !tried()!.length) {<span class="meta">{{ t('flow.page.no_steps', 'It has no steps to try.') }}</span>}
            </section>
          }
          <ol class="fw-rail">
            <li class="fw-step" [class.open]="open() === 'when'" [class.bad]="badAt('trigger') || badAt('object')">
              <span class="fw-node dark" [title]="t('flow.node_when', 'When: how the flow starts')" (click)="toggle('when')"><app-i m="when" [s]="18" /></span>
              <div class="fw-card">
                <button type="button" class="fw-line" [attr.aria-expanded]="open() === 'when'" (click)="toggle('when')"><span class="fw-k">{{ t('flow.when_promise', 'When') }}</span>
                  <span class="fw-s">@if (object(); as o) {<span class="fw-o"><app-tile [object]="o.name" size="xs" /><b>{{ t('flow.page.a_record', '{vowel, select, yes {An} other {A}} {object}', { vowel: vowel(o.label), object: o.label.toLowerCase() }) }}</b></span>}<app-words [words]="whenWords()" /></span>
                  <app-i [m]="open() === 'when' ? 'folds' : 'opens'" [s]="16" [b]="true" /></button>
                @if (open() === 'when') {
                  <div class="fs">
                    <div class="fs-two">
                      <div class="field"><label for="fw-o">{{ t('flow.page.about', 'About') }}</label><select id="fw-o" [disabled]="!!s.id" [title]="s.id ? t('flow.page.object_kept', 'A flow’s object can’t change: make a new flow') : ''" (change)="edit({ object: $any($event.target).value || undefined, trigger: $any($event.target).value ? (s.trigger === 'time_of_day' ? 'made' : s.trigger) : 'time_of_day', trigger_detail: {}, steps: [] })"><option value="">{{ t('flow.page.no_record', 'No record') }}</option>@for (o of objects(); track o.name) {<option [value]="o.name" [selected]="s.object === o.name">{{ o.plural_label }}</option>}</select></div>
                    </div>
                    @if (s.object) {
                      <div class="field"><span class="field-label" id="fw-t">{{ t('flow.page.starts', 'Starts when it') }}</span>
                        <div class="fs-starts" role="radiogroup" aria-labelledby="fw-t" [class.invalid]="badAt('trigger')">
                          @for (x of triggerList(); track x[0]) {<button type="button" role="radio" class="chip" [class.on]="s.trigger === x[0]" [attr.aria-checked]="s.trigger === x[0]" (click)="s.trigger !== x[0] && edit({ trigger: x[0], trigger_detail: starts(x[0]) })">{{ x[1] }}</button>}
                        </div>
                      </div>
                    }
                    @switch (s.trigger) {
                      @case ('field_becomes') {
                        <div class="fs-two">
                          <div class="field"><label for="fw-f">{{ t('flow.page.field', 'Field') }}</label><select id="fw-f" [class.invalid]="badAt('trigger_detail.field')" (change)="detail({ field: $any($event.target).value, value: undefined })"><option value="">{{ t('in.choose', 'Choose') }}</option>@for (x of object()?.fields ?? []; track x.name) {@if (!x.is_read_only || x.type === 'stage') {<option [value]="x.name" [selected]="s.trigger_detail.field === x.name">{{ x.label }}</option>}}</select></div>
                          <div class="field"><label for="fw-v">{{ t('flow.page.becomes', 'Becomes') }}</label>
                            @if (becomes(); as c) {<select id="fw-v" [class.invalid]="badAt('trigger_detail.value')" (change)="detail({ value: $any($event.target).value })"><option value="">{{ t('in.choose', 'Choose') }}</option>@for (x of c; track x[0]) {<option [value]="x[0]" [selected]="s.trigger_detail.value + '' === x[0]">{{ x[1] }}</option>}</select>}
                            @else {<input id="fw-v" [value]="s.trigger_detail.value ?? ''" [class.invalid]="badAt('trigger_detail.value')" (input)="detail({ value: $any($event.target).value })" />}
                          </div>
                        </div>
                      }
                      @case ('date_near') {
                        <div class="fs-two">
                          <div class="field"><label for="fw-d">{{ t('flow.page.date', 'Date') }}</label><select id="fw-d" [class.invalid]="badAt('trigger_detail.field')" (change)="detail({ field: $any($event.target).value })"><option value="">{{ t('in.choose', 'Choose') }}</option>@for (x of dates(); track x.name) {<option [value]="x.name" [selected]="s.trigger_detail.field === x.name">{{ x.label }}</option>}</select></div>
                          <div class="field"><span class="field-label">{{ t('access.how_far', 'How far') }}</span><div class="fs-row"><input type="number" min="0" max="365" class="fs-n" [attr.aria-label]="t('flow.page.days', 'Days')" [value]="abs(s.trigger_detail.days ?? 0)" (input)="detail({ days: +$any($event.target).value * ((s.trigger_detail.days ?? 0) < 0 ? -1 : 1) })" />
                            <div class="seg" role="radiogroup" [attr.aria-label]="t('flow.page.side', 'Before or after')">@for (b of sides(); track b[0]) {<button type="button" role="radio" [attr.aria-checked]="((s.trigger_detail.days ?? 0) < 0 ? -1 : 1) === b[0]" [class.on]="((s.trigger_detail.days ?? 0) < 0 ? -1 : 1) === b[0]" (click)="detail({ days: abs(s.trigger_detail.days ?? 0) * +b[0] || +b[0] })">{{ b[1] }}</button>}</div></div></div>
                        </div>
                        <div class="field"><label for="fw-h">{{ t('flow.page.at', 'At') }}</label><select id="fw-h" class="fs-h" (change)="detail({ hour: +$any($event.target).value })">@for (h of hours; track h) {<option [value]="h" [selected]="(s.trigger_detail.hour ?? 0) === h">{{ hour(h) }}</option>}</select></div>
                      }
                      @case ('time_of_day') {
                        <div class="field"><label for="fw-h">{{ t('flow.page.at', 'At') }}</label><input id="fw-h" type="time" class="fs-h" [value]="pad(s.trigger_detail.hour ?? 0) + ':' + pad(s.trigger_detail.minute ?? 0)" (change)="detail({ hour: +$any($event.target).value.slice(0, 2), minute: +$any($event.target).value.slice(3, 5) })" /></div>
                      }
                      @case ('activity') {
                        <div class="field"><span class="field-label" id="fw-k">{{ t('flow.kinds_label', 'Of these kinds') }}<app-info [text]="t('flow.kinds_about', 'None chosen is any of them. Mail kept to one person, and mail from a mailbox’s past brought in, starts nothing.')" /></span>
                          <div class="fs-starts" role="group" aria-labelledby="fw-k" [class.invalid]="badAt('trigger_detail.kinds')">@for (k of activities(); track k[0]) {<button type="button" role="checkbox" class="chip" [class.on]="!!s.trigger_detail.kinds?.includes(k[0])" [attr.aria-checked]="!!s.trigger_detail.kinds?.includes(k[0])" (click)="toggleKind(k[0])">{{ k[1] }}</button>}</div></div>
                        <div class="field"><label for="fw-wd">{{ t('flow.says_any', 'Saying any of') }}<app-info [text]="t('flow.says_about', 'Whole words or phrases, in any case, in its subject or its own new words: cancel is not in cancellation. None: whatever it says.')" /></label>
                          <div class="fs-words" [class.invalid]="badAt('trigger_detail.words')">@for (w of s.trigger_detail.words ?? []; track $index) {<span class="chip">{{ w }}<button type="button" class="x" [attr.aria-label]="t('flow.drop_word', 'Drop {word}', { word: w })" (click)="dropWord($index)"><app-i m="close" [s]="12" [b]="true" /></button></span>}
                            <input id="fw-wd" #wd [placeholder]="t('flow.word_eg', 'A word, then Enter')" (keydown.enter)="$event.preventDefault(); addWord(wd)" (keydown.,)="$event.preventDefault(); addWord(wd)" (blur)="addWord(wd)" /></div></div>
                        <div class="field"><span class="field-label" id="fw-al">{{ t('flow.at_least_label', 'How many') }}<app-info [text]="like.counted()" /></span>
                          <div class="fs-row fs-many" role="group" aria-labelledby="fw-al">@for (p of atLeast(); track $index) {
                            @if (p.slot === 'n') {<input type="number" min="1" max="100" class="fs-n" [attr.aria-label]="t('flow.at_least', 'At least')" [value]="s.trigger_detail.at_least ?? ''" [class.invalid]="badAt('trigger_detail.at_least')" (input)="detail({ at_least: +$any($event.target).value || undefined, days: +$any($event.target).value ? s.trigger_detail.days || 7 : undefined })" />}
                            @else if (p.slot === 'days') {<input type="number" min="1" max="365" class="fs-n" [attr.aria-label]="t('flow.in_days', 'in days')" [disabled]="!s.trigger_detail.at_least" [value]="s.trigger_detail.days ?? ''" (input)="detail({ days: +$any($event.target).value || undefined })" />}
                            @else {<span class="meta">{{ p.text }}</span>}
                          }</div></div>
                      }
                      @case ('by_hand') {
                        <p class="meta fw-else-how">{{ t('flow.hand_how', 'Only when someone runs it: Run a flow, in a record’s menu or on a list’s selection.') }}</p>
                      }
                      @default {<ng-container *ngComponentOutlet="ownStart()?.part ?? null; inputs: { at: this }" />}
                    }
                    @if (s.object) {
                      <div class="field"><span class="field-label" id="fw-r">{{ t('flow.runs_label', 'Runs for a record') }}<app-info [text]="t('flow.runs_about', 'Each time its start is met; once ever; or at most once a calendar day or week. Run by hand, it keeps to this too.')" /></span>
                        <div class="fs-starts" role="radiogroup" aria-labelledby="fw-r" [class.invalid]="badAt('runs')">@for (r of runsFor(); track r[0]) {<button type="button" role="radio" class="chip" [class.on]="(s.runs ?? 'each') === r[0]" [attr.aria-checked]="(s.runs ?? 'each') === r[0]" (click)="edit({ runs: r[0] === 'each' ? undefined : $any(r[0]) })">{{ r[1] }}</button>}</div></div>
                      <div class="field"><span class="field-label" id="fw-rb">{{ t('flow.run_by_label', 'Run by hand by') }}<app-info [text]="t('flow.run_by_about', 'Admins always may. Whoever else holds a role ticked here may run it on records they may change.')" /></span>
                        <div class="fs-starts" role="group" aria-labelledby="fw-rb" [class.invalid]="badAt('run_by')"><span class="chip on" aria-disabled="true">{{ t('flow.admins', 'Admins') }}</span>@for (r of runRoles(); track r.name) {<button type="button" role="checkbox" class="chip" [class.on]="!!s.run_by?.includes(r.name)" [attr.aria-checked]="!!s.run_by?.includes(r.name)" (click)="toggleRole(r.name)">{{ r.title }}</button>}</div></div>
                    }
                    @for (e of saidUnder(['object', 'trigger', 'trigger_detail', 'runs', 'run_by']); track e) {<app-late>{{ e }}</app-late>}
                  </div>
                }
              </div>
            </li>

            @if (s.object && (s.criteria || open() === 'if')) {
              <li class="fw-step" [class.open]="open() === 'if'" [class.bad]="!!said()['criteria']">
                <span class="fw-node" [title]="t('flow.node_if', 'If: only when its condition holds')" (click)="toggle('if')"><app-i [m]="'if'" [s]="18" /></span>
                <div class="fw-card">
                  <button type="button" class="fw-line" [attr.aria-expanded]="open() === 'if'" (click)="toggle('if')"><span class="fw-k">{{ t('flow.branch', 'If') }}</span><span class="fw-s"><app-words [words]="ifWords()" /></span><span class="fw-else">{{ t('flow.page.else_stop', 'else stop') }}</span><app-i [m]="open() === 'if' ? 'folds' : 'opens'" [s]="16" [b]="true" /></button>
                  @if (tried()?.[0]?.step === -1) {<p class="fw-would stop"><app-i m="blocks" [s]="14" />{{ tried()![0].did }}</p>}
                  @if (open() === 'if') {
                    <div class="fs" appHold>
                      @if (becomesHint(); as h) {
                        <p class="fw-hint" role="status"><app-i m="when" [s]="14" /><span>{{ ifWord(h) }}</span><button type="button" class="btn sm" (click)="toBecomes(h)">{{ onlyWord(h) }}</button></p>
                      }
                      <app-condition inputId="fw-if" [rows]="2" [label]="t('flow.branch', 'If')" [formula]="true" [object]="object()!" [changes]="!asItIs(s.trigger)" [value]="s.criteria" (valueChange)="edit({ criteria: $event }); check('criteria', $event, true)" [fields]="fields()" [error]="said()['criteria']?.text" [pos]="said()['criteria']?.pos" [ok]="read()['criteria'] === s.criteria ? t('formula.reads_well', 'Reads well') : ''" />
                      <p class="meta fw-else-how">{{ t('flow.else_how', 'Otherwise the flow stops here. For steps that run in one case and not another, give each step its own Only if.') }}</p>
                      <div class="fs-f"><span class="grow"></span><app-info [text]="t('flow.page.changes_about', 'ISCHANGED(field), PRIORVALUE(field) and ISNEW() ask what the save changed.')" /><button type="button" class="btn quiet sm" (click)="edit({ criteria: '' }); open.set(null)"><app-i m="delete" [s]="16" />{{ t('common.remove', 'Remove') }}</button></div>
                    </div>
                  }
                </div>
              </li>
            } @else if (s.object) {
              <li class="fw-gap"><button type="button" (click)="open.set('if')"><app-add>{{ t('flow.step.only_if', 'Only if') }}</app-add></button>@if (s.stop_when === undefined) {<button type="button" (click)="edit({ stop_when: '' }); open.set('stop')"><app-add>{{ t('flow.stop_when', 'Stop when') }}</app-add></button>}</li>
            }
            @if (s.object && s.stop_when !== undefined) {
              <li class="fw-step" [class.open]="open() === 'stop'" [class.bad]="!!said()['stop_when']">
                <span class="fw-node" [title]="t('flow.node_stop', 'Stop when: a run under way ends once its record meets this')" (click)="toggle('stop')"><app-i m="blocks" [s]="18" /></span>
                <div class="fw-card">
                  <button type="button" class="fw-line" [attr.aria-expanded]="open() === 'stop'" (click)="toggle('stop')"><span class="fw-k">{{ t('flow.stop_when', 'Stop when') }}</span><span class="fw-s"><app-words [words]="stopWords()" /></span><app-i [m]="open() === 'stop' ? 'folds' : 'opens'" [s]="16" [b]="true" /></button>
                  @if (open() === 'stop') {
                    <div class="fs" appHold>
                      <app-condition inputId="fw-stop" [rows]="2" [label]="t('flow.stop_when', 'Stop when')" [formula]="true" [object]="object()!" [changes]="false" [value]="s.stop_when" (valueChange)="edit({ stop_when: $event }); check('stop_when', $event, false)" [fields]="fields()" [error]="said()['stop_when']?.text" [pos]="said()['stop_when']?.pos" [ok]="read()['stop_when'] === s.stop_when ? t('formula.reads_well', 'Reads well') : ''" />
                      <p class="meta fw-else-how">{{ t('flow.stop_how', 'A run under way ends once its record meets this: as the record is saved, as an activity is logged on it, and before each step. What it did stays done.') }}</p>
                      <div class="fs-f"><span class="grow"></span><button type="button" class="btn quiet sm" (click)="edit({ stop_when: undefined }); open.set(null)"><app-i m="delete" [s]="16" />{{ t('common.remove', 'Remove') }}</button></div>
                    </div>
                  }
                </div>
              </li>
            } @else if (s.object && (s.criteria || open() === 'if')) {
              <li class="fw-gap"><button type="button" (click)="edit({ stop_when: '' }); open.set('stop')"><app-add>{{ t('flow.stop_when', 'Stop when') }}</app-add></button></li>
            }

            @for (st of s.steps; track $index; let i = $index) {
              @if (st.on && s.steps[i - 1]?.on !== st.on) {<li class="fw-fork"><span class="fw-node sm"><app-i [m]="'if'" [s]="14" /></span><span>{{ forkWord(st.on) }}</span></li>}
              <li class="fw-step" [class.sub]="!!st.on" [class.open]="open() === i" [class.bad]="stepBad(i)" [class.todo]="!stepBad(i) && needs(i)" [class.over]="over() === i" draggable="true" (dragstart)="dragged = i" (dragend)="dragged = -1; over.set(-1)" (dragover)="overStep($event, i)" (drop)="drop(i)">
                <span class="fw-node" [title]="needOf(i) || t('flow.node_step', 'Step {n}: {kind}', { n: i + 1, kind: kind(st.do).verb })" (click)="toggle(i)"><app-i [m]="kind(st.do).glyph" [s]="18" /><span class="fw-num" aria-hidden="true">{{ i + 1 }}</span></span>
                <div class="fw-card">
                  <div class="fw-line">
                    <button type="button" class="vgrip" [attr.aria-label]="t('flow.page.move_step', 'Move step {n} with the arrow keys', { n: i + 1 })" (keydown)="moveKey($event, i)"><app-i m="drag" [s]="14" /></button>
                    <button type="button" class="fw-open" [attr.aria-expanded]="open() === i" [attr.aria-label]="t('flow.node_step', 'Step {n}: {kind}', { n: i + 1, kind: kind(st.do).verb })" (click)="toggle(i)"><span class="fw-k">{{ t('flow.page.then', 'Then') }}<small class="fw-kn">@for (p of stepN(); track $index) {@if (p.slot) {<span class="fw-numk">{{ i + 1 }}</span>} @else {{{ p.text }}}}</small></span>
                      <span class="fw-s"><b>{{ kind(st.do).verb }}</b><app-words [words]="stepWords()[i]" />@if (st.if && st.do !== 'branch') {<span class="fw-if"><span>{{ t('flow.page.if', 'if') }}</span><app-words [words]="ifOf(st.if)" /></span>}</span>
                      <app-i [m]="open() === i ? 'folds' : 'opens'" [s]="16" [b]="true" /></button>
                  </div>
                  @if (st.do === 'ask' && i === 0 && ['changed', 'made_or_changed', 'field_becomes'].includes(s.trigger)) {<p class="meta fw-holds"><app-i m="blocks" [s]="14" />{{ t('flow.page.holds', 'Holds the change until answered') }}</p>}
                  @if (!stepBad(i) && stepNeed(i); as n) {<p class="fw-would todo"><app-i m="warns" [s]="14" />{{ n }}</p>}
                  @if (failedHere() === i && lastFailed(); as r) {<p class="fw-would bad"><app-late>{{ r.fix || r.error }}</app-late></p>}
                  @if (triedAt(i); as d) {<p class="fw-would" [class.bad]="!!d.error" [class.skip]="!!skipped(d)">@if (d.error) {<app-late>{{ d.error }}</app-late>} @else {<app-i [m]="skipped(d) ? 'more' : 'then'" [s]="14" [b]="true" />{{ d.did }}}</p>}
                  @if (open() === i) {<app-flow-step appHold [step]="st" [spec]="s" [picks]="picks()" [said]="saidOf(i)" [read]="read()['steps.' + i + '.if'] ?? ''" [after]="afterOf(i)" (stepChange)="setStep(i, $event)" (removed)="removeStep(i)" (typed)="check('steps.' + i + '.if', $event, false)" />}
                </div>
              </li>
            }
            <li class="fw-addrow">
              <button type="button" class="fw-add" #ab aria-haspopup="menu" (click)="adder.toggle(ab)"><span class="fw-node dash"><app-i m="add" [s]="18" /></span>{{ t('flow.page.add', 'Add a step') }}</button>
              @if (said()['steps']; as e) {<app-late>{{ e.text }}</app-late>}
            </li>
          </ol>
          <app-pop #adder role="menu" [label]="t('flow.page.add', 'Add a step')">
            @for (k of kinds(); track k.do) {@if ((s.object || ['wait', 'call', 'tell', 'create'].includes(k.do)) && (!k.on || k.on.includes(s.object ?? ''))) {<button type="button" role="menuitem" (click)="addStep(k.do)"><app-i [m]="k.glyph" [s]="18" />{{ k.add }}</button>}}
          </app-pop>
        </div>

        @if (f) {
          <aside class="card fw-runs" [attr.aria-label]="t('flow.page.runs', 'Runs')">
            <div class="card-h hide-phone"><h2>{{ t('flow.page.runs', 'Runs') }}</h2>@if (runs()?.length) {<span class="n">{{ t('flow.page.last_n', '{n, plural, =20 {The last 20} other {#}}', { n: runs()!.length }) }}</span>}</div>
            @if (key().length) {<p class="rn-key" [attr.aria-label]="t('flow.key', 'What a run’s dots say')">@for (k of key(); track k[0]) {<span><app-run [dots]="[k[0]]" />{{ k[1] }}</span>}</p>}
            @if (runsFailed()) {
              <div class="state small" role="alert"><p>{{ runsFailed() }}</p><button type="button" class="btn sm" (click)="loadRuns()"><app-i m="refresh" [s]="16" />{{ t('common.try_again', 'Try again') }}</button></div>
            } @else if (!runs()) {
              <ul class="rn" role="status" [attr.aria-label]="t('common.loading', 'Loading')">@for (r of [0, 1, 2]; track r) {<li class="rn-bone"><span class="skel" style="width:96px"></span><span class="grow"></span><span class="skel" style="width:70px"></span></li>}</ul>
            } @else if (!runs()!.length) {
              <div class="state small"><app-run [dots]="noDots" [label]="t('flow.page.no_runs', 'No runs yet')" /><p>{{ f.is_active ? t('flow.page.not_run', 'It hasn’t run yet.') : t('flow.no_runs', 'No runs yet.') }}</p></div>
            } @else {
              <ul class="rn">
                @for (r of runs(); track r.id) {
                  <li [class.failed]="r.state === 'failed'">
                    <button type="button" class="rn-h" [attr.aria-expanded]="seen() === r.id" (click)="seen.set(seen() === r.id ? 0 : r.id)">
                      <span class="rn-t"><b>{{ r.name || (r.record_id ? t('flow.page.hidden', 'A record you may not see') : t('flow.page.no_record', 'No record')) }}</b><span class="meta">{{ when(r.started_at) }}</span></span>
                      <app-run [dots]="runDots(r)" [label]="r.state" />
                      <span class="rn-e">
                        @switch (r.state) {
                          @case ('done') {<span class="meta">{{ t('common.done', 'Done') }}</span>}
                          @case ('failed') {<app-late>{{ t('alerts.failed', 'Failed') }}</app-late>}
                          @case ('stopped') {<span class="meta">{{ t('flow.stopped', 'Stopped') }}</span>}
                          @case ('waiting') {<span class="rn-w"><app-i [m]="r.wake_at ? 'wait' : 'ask'" [s]="14" />{{ r.wake_at ? left(r.wake_at) : t('flow.page.answer', 'An answer') }}</span>}
                          @default {<span class="meta">{{ t('setup.run.running', 'Running') }}</span>}
                        }
                      </span>
                    </button>
                    @if (r.state === 'failed') {
                      <div class="rn-fail">
                        @if (r.fix) {
                          <p><b>{{ r.fix }}</b><br /><span class="meta">{{ t('flow.page.refused', 'The save was refused: “{why}”', { why: r.error }) }}</span></p>
                        } @else {
                          <p>{{ t('flow.step_n', 'Step {n}', { n: r.next_step + 1 }) }}@if (s.steps[r.next_step] && r.version === latest()?.number) { · {{ kind(s.steps[r.next_step].do).verb }}}<br />{{ r.error }}</p>
                        }
                        <div class="rn-a">
                          @if (r.fix || !r.can_retry) {
                            <button type="button" class="btn sm" [class.primary]="act() === 'fix' && r === lastFailed()" (click)="fix(r)">{{ t('flow.page.fix', 'Fix step {n}', { n: r.next_step + 1 }) }}</button>
                            <button type="button" class="btn sm" [disabled]="!r.can_retry" [title]="r.retry_blocked ?? ''" (click)="retry(r)">{{ t('common.try_again', 'Try again') }}</button>
                          } @else {
                            @if (r.record_id && r.object) {<a class="btn sm" [class.primary]="act() === 'fix' && r === lastFailed()" [routerLink]="['/o', r.object, r.record_id]">{{ t('flow.page.open', 'Open the {object, lower}', { object: api.object(r.object)?.label }) }}</a>}
                            <button type="button" class="btn sm" [class.primary]="act() === 'fix' && r === lastFailed() && !(r.record_id && r.object)" (click)="retry(r)">{{ t('common.try_again', 'Try again') }}</button>
                          }
                        </div>
                        @if (!r.can_retry && r.retry_blocked) {<p class="meta">{{ r.retry_blocked }}</p>}
                      </div>
                    } @else if (r.state === 'waiting' && seen() !== r.id) {
                      <p class="rn-wait meta">{{ waitsFor(r) }}</p>
                    }
                    @if (seen() === r.id) {
                      <p class="rn-why"><app-i m="when" [s]="14" /><span>{{ startedWhy(r) }}</span></p>
                      <ol class="rn-steps">
                        @for (line of trace(r); track $index; let i = $index) {
                          <li [class.bad]="line.bad" [class.skip]="line.skip"><span class="rn-n">{{ i + 1 }}</span><span class="rn-d">@for (d of line.done; track $index) {@if (d.error) {<app-late>{{ d.fix || d.error }}</app-late>} @else {<span>{{ did(d) }}</span>}
                            @if (d.record_id && d.object && d.name) {<a class="rchip" [routerLink]="['/o', d.object, d.record_id]"><app-tile [object]="d.object" size="xs" /><span>{{ d.name }}</span></a>}
                            @if (d.sent; as c) {<a [class]="'rn-sent ' + c.state" routerLink="/setup/api" [queryParams]="{ hook: hookOf(r, d) }"><app-i [m]="c.state === 'sent' ? 'done' : c.state === 'failed' ? 'late' : c.state === 'held' ? 'held' : 'wait'" [s]="14" [b]="true" />{{ sentNow(c) }}</a>}} @empty {<span class="meta">{{ t('flow.page.not_reached', 'Not reached') }}</span>}</span></li>
                        }
                      </ol>
                      @if (r.state === 'stopped' && r.steps.at(-1)?.held; as held) {
                        <p class="rn-why"><app-i m="blocks" [s]="14" /><span>@for (p of whyStopped(); track $index) {@if (p.slot) {<app-words [words]="ifOf(held)" />} @else {{{ p.text }}}}</span></p>
                      } @else if (r.state === 'done') {
                        <p class="rn-why"><app-i m="done" [s]="14" /><span>{{ t('flow.why_done', 'It ran to its last step.') }}</span></p>
                      }
                      @if (r.record_id && r.object && r.name || r.version !== latest()?.number) {<p class="rn-foot meta">@if (r.version !== latest()?.number) {<span>{{ t('flow.page.ran_version', 'Ran version {n}', { n: r.version }) }}</span>}<span class="grow"></span>@if (r.record_id && r.object && r.name) {<a [routerLink]="['/o', r.object, r.record_id]">{{ t('flow.page.open', 'Open the {object, lower}', { object: api.object(r.object)?.label }) }}</a>}</p>}
                    }
                  </li>
                }
              </ul>
            }
          </aside>
        }
      </div>
    }
  `,
})
export class SetupFlow {
  readonly id = input('');
  readonly tabName = input('', { alias: 'tab' });
  readonly step = input('');

  protected readonly api = inject(Api);
  private readonly setup = inject(SetupApi);
  private readonly picking = inject(FlowPicks);
  private readonly router = inject(Router);
  private readonly toasts = inject(Toasts);
  protected readonly kinds = kinds;
  protected readonly activities = activities;
  protected readonly like = own().words;
  protected readonly asItIs = asItIs;
  protected readonly runsFor = runsFor;
  protected readonly kind = kind;
  protected readonly vowel = vowel;
  protected readonly hour = (h: number) => hourOf(h * 60);
  protected readonly when = when;
  protected readonly since = since;
  protected readonly runDots = runDots;
  protected readonly abs = Math.abs;
  protected readonly hours = Array.from({ length: 24 }, (_, i) => i);
  protected readonly noDots: RunDot[] = ['', '', '', ''];
  protected pad(n: number) { return String(n).padStart(2, '0'); }

  protected readonly flow = signal<Flow | undefined>(undefined);
  readonly spec = signal<FlowSpec | undefined>(undefined);
  protected readonly picks = this.picking.picks;
  protected readonly failed = signal('');
  protected readonly said = signal<Said>({});
  protected readonly read = signal<Record<string, string>>({});
  protected readonly switchSaid = signal('');
  protected readonly busy = signal(false);
  protected readonly open = signal<Open>(null);
  protected readonly tab = signal<'steps' | 'runs'>('steps');
  protected readonly runs = signal<Run[] | undefined>(undefined);
  protected readonly runsFailed = signal('');
  protected readonly seen = signal(0);
  protected readonly trying = signal(false);
  protected readonly sample = signal<Hit | undefined>(undefined);
  protected readonly tried = signal<Done[] | undefined>(undefined);
  protected readonly triedSaid = signal('');
  protected readonly over = signal(-1);
  protected dragged = -1;
  private checking = 0;

  protected readonly latest = computed<FlowVersion | undefined>(() => this.flow()?.versions?.[0]);
  private readonly savedSpec = computed(() => (this.latest() ? canon(clean(this.latest()!)) : ''));
  protected readonly dirty = computed(() => !!this.spec() && canon(clean(this.spec()!)) !== this.savedSpec());
  protected readonly waits = computed(() => {
    const f = this.flow(), v = this.latest();
    return f && v && (!f.is_active || f.live_version !== v.number) ? v : undefined;
  });
  protected readonly blocked = computed(() => this.latest()?.problems?.[0] ?? '');
  protected readonly object = computed(() => this.api.object(this.spec()?.object ?? ''));
  protected readonly objects = computed(() => (this.api.cat()?.objects ?? []).filter(o => o.kind === 'record'));
  protected readonly fields = computed(() => (this.object() ? insertable(this.object()!) : []));
  protected readonly example = computed(() => exampleOf(this.fields(), f => this.api.kind(f)));
  protected readonly t = t;
  protected readonly parts = parts;
  protected readonly skipped = skipped;
  protected sides(): [number, string][] { return [[1, t('flow.page.days_before', 'days before')], [-1, t('flow.page.days_after', 'days after')]]; }
  protected atLeast() { return parts('flow.at_least_in', 'At least {n} in {days} days', { n: slot('n'), days: slot('days') }); }
  protected stepN() { return parts('flow.step_n', 'Step {n}', { n: slot('n') }); }
  protected whyStopped() { return parts('flow.why_stopped', 'Stopped: its record met {condition}', { condition: slot('condition') }); }
  protected readonly bold = bold;
  protected readonly dates = computed(() => (this.object()?.fields ?? []).filter(f => ['date', 'datetime'].includes(this.api.kind(f))));
  protected readonly triggerList = computed(() => triggers(this.spec()?.object));
  protected readonly ownStart = computed(() => ownTrigger(this.spec()?.trigger ?? ''));
  readonly startChoices = computed(() => this.picks().own[this.spec()!.trigger] ?? []);
  private readonly names = this.picking.names;
  protected readonly stopWords = computed(() => (this.spec()!.stop_when?.trim() ? condition(this.api, this.spec()!.object, this.spec()!.stop_when!) : [need(t('flow.say_condition', 'Write the condition'))]));
  protected readonly runRoles = computed(() => (this.picks().access?.roles ?? []).filter(r => r.name !== 'admin'));
  protected readonly whenWords = computed(() => whenWords(this.api, this.spec()!, this.names()));
  protected readonly ifWords = computed(() => (this.spec()!.criteria.trim() ? condition(this.api, this.spec()!.object, this.spec()!.criteria) : [need(t('flow.say_condition', 'Write the condition'))]));
  protected readonly stepWords = computed(() => this.spec()!.steps.map(s => does(this.api, this.spec()!, s, this.names())));
  protected readonly becomes = computed<[string, string][] | undefined>(() => {
    const f = this.object()?.fields.find(x => x.name === this.spec()!.trigger_detail.field);
    if (f?.type === 'stage') return (this.api.cat()?.pipelines ?? []).filter(p => p.object === this.object()!.name).flatMap(p => p.stages.map(st => [String(st.id), st.name] as [string, string]));
    if (f?.type === 'checkbox') return [['true', t('common.yes', 'Yes')], ['false', t('common.no', 'No')]];
    return f?.values?.length ? f.values.filter(v => v.is_active).map(v => [v.value, v.label]) : undefined;
  });
  protected readonly becomesHint = computed(() => {
    const s = this.spec(), o = this.object();
    if (!s || !o || !['changed', 'made_or_changed'].includes(s.trigger)) return undefined;
    const m = /^\s*ISPICKVAL\s*\(\s*([\w.]+)\s*,\s*"([^"]*)"\s*\)\s*$/i.exec(s.criteria) ?? /^\s*([\w.]+)\s*==?\s*"([^"]*)"\s*$/.exec(s.criteria);
    const f = m && o.fields.find(x => ['stage', 'picklist'].includes(x.type) && [x.name.toLowerCase(), token(x).toLowerCase(), ((x as { alias?: string }).alias ?? '').toLowerCase()].includes(m[1].toLowerCase()));
    if (!f) return undefined;
    const stage = f.type === 'stage' ? (this.api.cat()?.pipelines ?? []).filter(p => p.object === o.name).flatMap(p => p.stages).find(st => st.name === m![2]) : undefined;
    const value = f.type === 'stage' ? (stage ? String(stage.id) : undefined) : f.values?.find(v => v.value === m![2] || v.label === m![2])?.value;
    return value === undefined ? undefined : { field: f.name, label: f.label, value, said: m![2] };
  });
  protected ifWord(h: { label: string; said: string }) { return t('flow.runs_while', 'It runs at every save while {field} is {value}.', { field: h.label, value: h.said }); }
  protected onlyWord(h: { label: string; said: string }) { return t('flow.only_when_moves', 'Only when it changes to {value}', { value: h.said }); }
  protected toBecomes(h: { field: string; value: string }) {
    this.edit({ trigger: 'field_becomes', trigger_detail: { field: h.field, value: h.value }, criteria: '' });
    this.check('criteria', '', true);
    this.open.set('when');
  }
  protected readonly lastFailed = computed(() => this.runs()?.find(r => r.state === 'failed'));
  protected readonly failedHere = computed(() => (this.lastFailed() && this.runs()![0] === this.lastFailed() && this.lastFailed()!.version === this.latest()?.number && !this.dirty() ? this.lastFailed()!.next_step : -1));
  protected readonly unfinished = computed(() => this.stepWords().flatMap((w, i) => w.filter(x => x.k === 'need').slice(0, 1).map(x => ({ at: i, text: x.noun ? t('flow.page.step_needs', 'Step {n} still needs {what}', { n: i + 1, what: x.v }) : t('flow.page.step_say', 'Step {n}: {what, lower}', { n: i + 1, what: x.v }) }))));
  protected needs(i: number) { return this.unfinished().some(u => u.at === i); }
  protected stepNeed(i: number) {
    const x = this.stepWords()[i]?.find(w => w.k === 'need');
    return x?.noun ? t('flow.step_still_needs', 'Still needs {what}', { what: x.v }) : x?.v ?? '';
  }
  protected readonly key = computed(() => {
    const words: [RunDot, string][] = [['ok', t('flow.dot_done', 'done')], ['now', t('flow.dot_now', 'here now')], ['bad', t('flow.dot_failed', 'failed here')],
      ['skip', t('flow.dot_skipped', 'passed over')], ['', t('flow.dot_not_reached', 'not reached')]];
    const used = new Set((this.runs() ?? []).flatMap(r => runDots(r)));
    return words.filter(([d]) => used.has(d));
  });
  private readonly head = viewChild<ElementRef<HTMLElement>>('ht');
  protected readonly headGone = signal(false);
  protected quiet() { for (const x of this.toasts.shown()) if (!x.undo) this.toasts.end(x, false); }
  protected needOf(i: number) { return this.unfinished().find(u => u.at === i)?.text ?? ''; }
  protected readonly wrong = computed(() => Object.values(this.said())[0]?.text ?? this.unfinished()[0]?.text ?? '');
  protected readonly act = computed(() => (this.dirty() ? 'save' : this.waits() && !this.waits()!.problems?.length ? 'switch' : this.lastFailed() && this.runs()![0] === this.lastFailed() ? 'fix' : ''));

  constructor() {
    const ready = computed(() => !!this.api.cat());
    effect(() => {
      this.id();
      if (this.api.browser && ready()) untracked(() => this.load());
    });
    effect(() => {
      if (this.tabName() === 'runs') this.tab.set('runs');
    });
    effect(onCleanup => {
      const el = this.head()?.nativeElement;
      if (!el) return;
      const seen = new IntersectionObserver(([e]) => this.headGone.set(!e.isIntersecting), { rootMargin: '-120px 0px 0px 0px' });
      seen.observe(el);
      onCleanup(() => seen.disconnect());
    });
    if (this.api.browser) {
      let soon: ReturnType<typeof setTimeout> | undefined;
      const stop = this.api.onChange(() => {
        clearTimeout(soon);
        soon = setTimeout(() => this.flow() && this.refresh(), 600);
      });
      effect(onCleanup => onCleanup(() => { stop(); clearTimeout(soon); }));
    }
  }

  protected async load() {
    this.failed.set('');
    this.said.set({});
    const s = this.setup;
    this.picking.load();
    if (this.id() === 'new' || !this.id()) {
      this.flow.set(undefined);
      this.spec.set({ name: '', object: startOn('flow', this.objects())?.name, trigger: 'made', trigger_detail: {}, criteria: '', steps: [] });
      this.open.set(null);
      return;
    }
    try {
      this.took(await s.flow(+this.id()));
      if (this.step()) this.open.set(+this.step());
      this.loadRuns();
    } catch (e) {
      this.failed.set(refusal(e).lines[0].text);
    }
  }
  private took(f: Flow) {
    this.flow.set(f);
    this.spec.set(structuredClone(clean(f.versions![0])));
  }
  protected async loadRuns() {
    this.runsFailed.set('');
    try {
      this.runs.set(await this.setup.runs(+this.id()));
    } catch (e) {
      this.runsFailed.set(refusal(e).lines[0].text);
    }
  }
  private async refresh() {
    const f = await this.setup.flow(this.flow()!.id).catch(() => undefined);
    if (f) this.flow.set(f);
    this.loadRuns();
  }

  protected edit(patch: Partial<FlowSpec>) {
    this.spec.update(s => ({ ...s!, ...patch }));
    this.tried.set(undefined);
    this.said.update(all => Object.fromEntries(Object.entries(all).filter(([k]) => !Object.keys(patch).some(p => k === p || k.startsWith(p + '.')))));
  }
  detail(patch: Partial<FlowSpec['trigger_detail']>) { this.edit({ trigger_detail: { ...this.spec()!.trigger_detail, ...patch } }); }
  protected starts(trigger: string): FlowSpec['trigger_detail'] { return trigger === 'date_near' ? { days: 1, hour: 9 } : trigger === 'time_of_day' ? { hour: 9, minute: 0 } : {}; }
  protected toggleKind(k: string) {
    const now = this.spec()!.trigger_detail.kinds ?? [];
    this.detail({ kinds: now.includes(k) ? now.filter(x => x !== k) : [...now, k] });
  }
  protected addWord(input: HTMLInputElement) {
    const w = input.value.trim(), now = this.spec()!.trigger_detail.words ?? [];
    input.value = '';
    if (w && !now.some(x => x.toLowerCase() === w.toLowerCase())) this.detail({ words: [...now, w] });
  }
  protected dropWord(i: number) { this.detail({ words: (this.spec()!.trigger_detail.words ?? []).filter((_, j) => j !== i) }); }
  protected toggleRole(role: string) {
    const now = this.spec()!.run_by ?? [];
    this.edit({ run_by: now.includes(role) ? now.filter(x => x !== role) : [...now, role] });
  }
  protected toggle(what: Open) { this.open.set(this.open() === what ? null : what); }
  protected setStep(i: number, st: Step) {
    this.spec.update(s => ({ ...s!, steps: s!.steps.map((x, j) => (j === i ? st : x)) }));
    this.tried.set(undefined);
    this.said.update(all => Object.fromEntries(Object.entries(all).filter(([k]) => !k.startsWith(`steps.${i}`) || k === `steps.${i}.if`)));
  }
  protected addStep(kind: string) {
    const after = this.spec()!.steps.at(-1)?.on;
    const last = this.spec()!.steps.at(-1), on = last?.do === 'branch' ? 'yes' : kind === 'branch' && (after === 'yes' || after === 'no') ? undefined : after;
    this.spec.update(s => ({ ...s!, steps: [...s!.steps, { do: kind, ...(kind === 'wait' ? { days: 1 } : kind === 'task' ? { owner: true } : kind === 'branch' ? { if: '' } : {}), ...(on ? { on } : {}) }] }));
    this.said.update(all => Object.fromEntries(Object.entries(all).filter(([k]) => k !== 'steps')));
    this.open.set(this.spec()!.steps.length - 1);
  }
  protected removeStep(i: number) {
    this.spec.update(s => ({ ...s!, steps: s!.steps.filter((_, j) => j !== i) }));
    this.said.update(all => Object.fromEntries(Object.entries(all).filter(([k]) => !k.startsWith('steps.'))));
    this.open.set(null);
  }
  protected afterOf(i: number) {
    const before = this.spec()!.steps.slice(0, i);
    return { ask: before.some(s => s.do === 'ask'), branch: before.some(s => s.do === 'branch') };
  }
  protected forkWord(on: string) { return { approved: t('flow.if_approved', 'If approved'), rejected: t('flow.if_rejected', 'If rejected'), yes: t('flow.if_yes', 'If it holds'), no: t('flow.if_no', 'Otherwise') }[on] ?? on; }
  protected overStep(e: Event, i: number) {
    if (this.dragged < 0) return;
    e.preventDefault();
    this.over.set(i);
  }
  protected drop(to: number) {
    const from = this.dragged;
    this.dragged = -1;
    this.over.set(-1);
    if (from < 0 || from === to) return;
    const steps = [...this.spec()!.steps];
    steps.splice(to, 0, steps.splice(from, 1)[0]);
    this.spec.update(s => ({ ...s!, steps }));
    this.said.update(all => Object.fromEntries(Object.entries(all).filter(([k]) => !k.startsWith('steps.'))));
    this.open.set(null);
    this.tried.set(undefined);
  }
  protected moveKey(e: KeyboardEvent, i: number) {
    const to = e.key === 'ArrowUp' ? i - 1 : e.key === 'ArrowDown' ? i + 1 : -1;
    if (to < 0 || to >= this.spec()!.steps.length) return;
    e.preventDefault();
    this.dragged = i;
    this.drop(to);
    setTimeout(() => document.querySelectorAll<HTMLElement>('.fw-rail .fw-line .vgrip')[to]?.focus());
  }

  badAt(place: string) { return !!this.said()[place]; }
  protected stepBad(i: number) { return this.failedHere() === i || Object.keys(this.said()).some(k => k === `steps.${i}` || k.startsWith(`steps.${i}.`)) || !!this.triedAt(i)?.error; }
  protected saidOf(i: number): Said {
    const at = `steps.${i}`;
    return Object.fromEntries(Object.entries(this.said()).filter(([k]) => k === at || k.startsWith(at + '.')).map(([k, v]) => [k.slice(at.length + 1), v]));
  }
  protected saidUnder(places: string[]) { return Object.entries(this.said()).filter(([k]) => places.some(p => k === p || k.startsWith(p + '.'))).map(([, v]) => v.text); }
  protected ifOf(text: string) { return condition(this.api, this.spec()!.object, text); }
  private refused(e: unknown) {
    const out: Said = {};
    for (const l of refusal(e).lines) {
      const [, place, pos] = /^(.*?)(?::(\d+))?$/.exec(l.field)!;
      out[place] ??= { text: l.text, pos: pos ? +pos : undefined };
    }
    this.said.set(out);
    const first = Object.keys(out)[0] ?? '', step = /^steps\.(\d+)/.exec(first);
    const when = first.startsWith('trigger') || ['object', 'runs', 'run_by'].includes(first);
    this.open.set(step ? +step[1] : first === 'criteria' ? 'if' : first === 'stop_when' ? 'stop' : when ? 'when' : this.open());
    if (!first || (!step && !when && !['criteria', 'stop_when', 'name', 'steps'].includes(first))) this.switchSaid.set(refusal(e).lines.map(l => l.text).join(' '));
    this.tab.set('steps');
  }
  protected check(place: string, text: string, rule: boolean) {
    const n = ++this.checking;
    setTimeout(async () => {
      if (n !== this.checking) return;
      const c: Checked = text.trim() ? await this.setup.check(this.spec()!.object!, text, 'checkbox', rule && !asItIs(this.spec()!.trigger)).catch(e => ({ error: refusal(e).lines[0].text })) : {};
      if (n !== this.checking) return;
      this.said.update(all => ({ ...Object.fromEntries(Object.entries(all).filter(([k]) => k !== place)), ...(c.error ? { [place]: { text: c.error, pos: c.pos } } : {}) }));
      this.read.update(all => ({ ...all, [place]: c.error ? '' : text }));
    }, 250);
  }

  protected async save() {
    this.busy.set(true);
    this.switchSaid.set('');
    try {
      const f = await this.setup.saveFlow(clean({ ...this.spec()!, id: this.flow()?.id }));
      const made = !this.flow();
      this.took(f);
      this.said.set({});
      this.open.set(null);
      this.quiet();
      if (made) this.router.navigate(['/setup', 'flows', f.id], { replaceUrl: true });
    } catch (e) {
      this.refused(e);
    } finally {
      this.busy.set(false);
    }
  }
  protected async turn(on: boolean) {
    this.busy.set(true);
    this.switchSaid.set('');
    try {
      const f = await this.setup.switchFlow(this.flow()!.id, on);
      this.flow.set(f);
      this.toasts.show(t('flow.page.turned', '“{name}” {on, select, yes {is on, running version {n}} other {is off}}', { name: brief(f.name), on: on ? 'yes' : 'no', n: f.live_version }));
    } catch (e) {
      this.flow.update(f => ({ ...f! }));
      this.refused(e);
      if (!Object.keys(this.said()).length) this.switchSaid.set(refusal(e).lines.map(l => l.text).join(' '));
    } finally {
      this.busy.set(false);
    }
  }

  protected async tryOn(hit: Hit | null) {
    this.sample.set(hit ?? undefined);
    this.tried.set(undefined);
    this.triedSaid.set('');
    this.quiet();
    if (!hit) return;
    try {
      this.tried.set(await this.setup.tryFlow(clean(this.spec()!), hit.id));
      this.said.set({});
    } catch (e) {
      this.refused(e);
      this.triedSaid.set(Object.keys(this.said()).length ? t('flow.page.cant_try', 'It can’t be tried until what is marked is put right.') : refusal(e).lines[0].text);
    }
  }
  protected triedAt(i: number) { return this.tried()?.find(d => d.step === i); }

  protected left(until: string) { return span((new Date(until).getTime() - Date.now()) / 60_000); }
  protected waitsFor(r: Run) {
    const last = r.steps.at(-1);
    if (last?.waiting && last.step === r.next_step) return t('flow.waits_holds', 'Waits until its condition holds, until {when} at most', { when: since(last.waiting) });
    return r.wake_at ? t('flow.waits_until', 'Waits until {when}', { when: since(r.wake_at) }) : t('flow.waits_answer', '{did}, {when}. It waits for the answer.', { did: last?.did ?? t('flow.asked', 'Asked for an answer'), when: since(last?.at ?? r.started_at) });
  }
  protected sentNow(c: NonNullable<Done['sent']>) {
    return t('flow.sent_now', '{state, select, sent {Delivered{tries, plural, one {} other {, on try #}}} waiting {Tried again by itself, next {next}} held {Held: its address is paused} other {Not delivered}}',
      { state: c.state, tries: c.tries, next: c.next_at ? dayTime(c.next_at, true) : '' });
  }
  protected hookOf(r: Run, d: Done) { return this.flow()?.versions?.find(v => v.number === r.version)?.steps[d.step]?.webhook ?? null; }
  protected startedWhy(r: Run) {
    const c = r.cause ?? {}, who = r['started_by.name'] ?? '', o = this.api.object(r.object ?? '');
    if (c.hand) return t('flow.why_hand', 'Run by hand by {who}', { who: who || t('flow.someone', 'someone') });
    if (c.event === 'deleted' || c.event === 'restored') return t('flow.why_binned', '{event, select, deleted {It was deleted} other {It was restored}}{by, select, yes {, by {who}} other {}}.', { event: c.event, by: who ? 'yes' : 'no', who });
    switch (r.trigger) {
      case 'activity': return t('flow.why_activity', '{kind, select, email_in {Mail came in} email_out {Mail went out} call {A call was logged} meeting {A meeting was logged} other {A note was logged}}{said, select, yes {, saying {words}} other {}}{count, plural, =0 {} other {: # such in its days}}.',
        { kind: c.kind ?? '', said: c.words?.length ? 'yes' : 'no', words: list((c.words ?? []).map(w => `“${w}”`)), count: c.count ?? 0 });
      case 'date_near': case 'time_of_day': return t('flow.why_clock', 'Its day and hour came.');
      case 'by_hand': return t('flow.why_hand', 'Run by hand by {who}', { who: who || t('flow.someone', 'someone') });
    }
    const its = ownTrigger(r.trigger);
    if (its) return its.why(r);
    const fields = (r.changed ?? []).map(f => o?.fields.find(x => x.name === f)?.label ?? f);
    return fields.length ? t('flow.why_changed', '{fields} changed{by, select, yes {, by {who}} other {}}.', { fields: list(fields), by: who ? 'yes' : 'no', who }) : t('flow.why_made', 'It was made{by, select, yes {, by {who}} other {}}.', { by: who ? 'yes' : 'no', who });
  }
  protected trace(r: Run) {
    return Array.from({ length: r.step_count }, (_, i) => {
      const done = r.steps.filter(d => d.step === i);
      return { done, bad: done.some(d => !!d.error), skip: done.some(d => !!skipped(d)) };
    });
  }
  protected did(d: Done) { return d.held !== undefined ? t('flow.stopped_here', 'Stopped here') : (d.did ?? '').replace(/\d{4}-\d\d-\d\dT[\d:]+Z/, at => when(at)); }
  protected fix(r: Run) {
    this.tab.set('steps');
    this.open.set(r.next_step);
    setTimeout(() => document.querySelectorAll<HTMLElement>('.fw-rail .fw-open')[r.next_step]?.scrollIntoView({ block: 'center', behavior: 'smooth' }));
  }
  protected async retry(r: Run) {
    try {
      const again = await this.setup.retryRun(r.id);
      this.runs.update(all => all?.map(x => (x.id === r.id ? again : x)));
      this.toasts.show(t('flow.page.again', 'Trying it again'));
      await this.setup.runNow();
      this.refresh();
    } catch (e) {
      this.toasts.show(refusal(e).lines[0].text);
    }
  }
}

function canon(v: unknown): string {
  return JSON.stringify(v, (_, x) => (x && typeof x === 'object' && !Array.isArray(x) ? Object.fromEntries(Object.entries(x).sort(([a], [b]) => a.localeCompare(b))) : x));
}

function clean(s: FlowSpec): FlowSpec {
  const tidy = (st: Step): Step => Object.fromEntries(Object.entries(st).filter(([, v]) => v !== undefined && v !== '' && v !== false && v !== 0 && !(typeof v === 'object' && v !== null && !Object.keys(v).length))) as unknown as Step;
  const kept = (v: unknown) => v !== undefined && v !== '' && v !== 0 && v !== false && !(Array.isArray(v) && !v.length);
  return {
    id: s.id, name: s.name.trim(), object: s.object || undefined, trigger: s.trigger, trigger_detail: Object.fromEntries(Object.entries(s.trigger_detail ?? {}).filter(([, v]) => kept(v))), criteria: s.criteria ?? '', steps: (s.steps ?? []).map(tidy),
    runs: s.runs && s.runs !== 'each' ? s.runs : undefined, stop_when: s.stop_when?.trim() ? s.stop_when : undefined, run_by: s.run_by?.length ? s.run_by : undefined,
  };
}
