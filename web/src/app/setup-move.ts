import { NgTemplateOutlet } from '@angular/common';
import { Component, DestroyRef, ViewEncapsulation, computed, effect, inject, input, signal, untracked } from '@angular/core';
import { Router, RouterLink } from '@angular/router';
import { Api, refusal } from './api';
import { dayIn, list, num, since, today } from './crm/format';
import { Glyph, Info, Late, Meaning, Tile } from './crm/marks';
import { LinkMark } from './crm/marks-setup';
import { t } from './i18n';
import { ImportCheck, ImportPlan, ImportRun, Made, Mapping, Match, SetupApi, bytes, plainName } from './setup-api';
import { MoveCheck } from './setup-move-check';
import { MoveMap } from './setup-move-map';
import { MoveTrack, rebuildKinds, rebuilt, sourceIn, sourceOf, titleOf, toMove, trackOf } from './setup-move-track';
import { Dialog, Toasts } from './ui';

/**
 * A move, from the moment it is here to its end: one track across the top, one card under it
 * that says where things stand and holds the one filled button, then the detail. While it
 * pulls, reads, tries, moves or checks, the card says what the work is doing and whether the
 * page may be left. Mapped, it is where an Admin decides. Moved, it is the proof: both sides
 * counted, the next thing to do, and Undo with its last day.
 */
@Component({
  selector: 'app-setup-move',
  styleUrls: ['./crm/import.css', './crm/pull.css'],
  encapsulation: ViewEncapsulation.None,
  imports: [Dialog, Glyph, Info, Late, LinkMark, MoveCheck, MoveMap, MoveTrack, NgTemplateOutlet, RouterLink, Tile],
  template: `
    @let p = plan();
    @let r = run();
    @let ch = check();
    <header class="su-head mv-head">
      <a class="btn quiet icon" routerLink="/setup/import" [attr.aria-label]="t('move.back', 'Back to Import')"><crm-i m="back" [s]="18" /></a>
      <h1>{{ r ? titleOf(r) : t('setup.page.import', 'Import') }}</h1>
      @if (r?.state === 'done' && !r!.is_undoing && r!.undo_until) {
        @if (undoable()) {
          <button type="button" class="btn quiet" (click)="undoing.set(true)"><crm-i m="undo" [s]="18" />{{ t('move.undo', 'Undo the move') }}<span class="meta">{{ t('move.undo.until', 'until {day}', { day: dayIn(r!.undo_until!) }) }}</span></button>
        } @else {<span class="meta mv-past">{{ t('move.undo.ended', 'Undo ended {day}', { day: dayIn(r!.undo_until!) }) }}</span>}
      }
    </header>
    @if (failedLoad()) {
      <div class="state" role="alert"><span class="lg"><crm-i m="failed" [s]="24" /></span><h2>{{ t('move.load_failed', 'This move didn’t load') }}</h2><p>{{ failedLoad() }}</p><button type="button" class="btn" (click)="load()"><crm-i m="refresh" [s]="18" />{{ t('common.try_again', 'Try again') }}</button></div>
    } @else if (!r || !p) {
      <div class="mv" role="status" [attr.aria-label]="t('common.loading', 'Loading')"><div class="card"><span class="skel" style="width:70%"></span></div><div class="card">@for (b of [0, 1, 2, 3]; track b) {<span class="skel" [style.width.%]="40 + b * 10"></span>}</div></div>
    } @else {
      <div class="mv">
        <app-move-track [steps]="steps()" />

        @if (r.stuck_job) {
          <section class="card mv-now waits" role="alert">
            <h2><crm-i m="failed" [s]="20" />{{ t('move.stuck', 'It stopped part-way') }}</h2>
            <p>{{ t('move.stuck.what', 'Nothing is lost and nothing is half-done: it carries on from where it was.') }}</p>
            <div class="mv-act"><button type="button" class="btn primary" [disabled]="saving()" (click)="retry()"><crm-i m="refresh" [s]="18" />{{ t('move.stuck.again', 'Carry on') }}</button>
              @if (r.is_dry_run) {<button type="button" class="btn" [disabled]="saving()" (click)="discard()"><crm-i m="delete" [s]="18" />{{ t('move.discard', 'Discard this move') }}</button>}</div>
          </section>
        } @else if (r.state === 'failed') {
          <section class="card mv-now" role="alert">
            <h2><crm-i m="failed" [s]="20" />{{ r.failed_in === 'receiving' || !r.failed_in ? (r.is_pull ? t('move.failed.pull', 'The pull stopped') : t('move.failed.read', 'It couldn’t be read')) : r.is_dry_run ? t('move.failed.trial', 'The trial stopped') : t('move.failed.move', 'The move stopped') }}</h2>
            <p>{{ r.error }}</p>
            <div class="mv-act">
              @if (r.is_pull && r.has_token && !r.is_key_refused) {
                <button type="button" class="btn primary" [disabled]="saving()" (click)="again()"><crm-i m="refresh" [s]="18" />{{ t('move.failed.again', 'Pull again') }}</button>
                <a class="btn" [routerLink]="['/setup/import/from', r.kind]"><crm-i m="then" [s]="18" />{{ t('move.failed.connect', 'Connect again') }}</a>
              } @else if (r.is_pull) {<a class="btn primary" [routerLink]="['/setup/import/from', r.kind]"><crm-i m="then" [s]="18" />{{ t('move.failed.connect', 'Connect again') }}</a>}
              @else {<a class="btn primary" routerLink="/setup/import"><crm-i m="attach" [s]="18" />{{ t('move.failed.another', 'Send another file') }}</a>}
              @if (r.failed_in !== 'checking' && (r.is_dry_run || r.failed_in === 'receiving' || !r.failed_in)) {<button type="button" class="btn" [disabled]="saving()" (click)="discard()"><crm-i m="delete" [s]="18" />{{ t('move.discard', 'Discard this move') }}</button>}
            </div>
          </section>
        } @else if (r.state === 'receiving' && r.pulled) {
          <section class="card mv-now" role="status" aria-live="polite" [attr.aria-label]="t('move.pulling', 'Pulling')">
            <h2>{{ t('move.pull.title', 'Pulling from {source}', { source: sourceIn(r) }) }}<span class="meta">{{ r.since_at ? t('move.pull.since', '{account}, what changed since {day}', { account: r.file_name, day: dayIn(r.since_at.slice(0, 10)) }) : r.file_name }}</span></h2>
            @if (r.pulled.length) {
              <ul class="mv-bars">
                @for (s of r.pulled; track s.object) {
                  <li [class.done]="s.is_done">
                    <span class="mv-what">@if (s.to && s.to !== 'activity' && s.to !== 'file') {<crm-tile [object]="s.to" size="xs" />} @else {<crm-i [m]="s.to === 'file' ? 'attach' : s.to === 'activity' ? 'note' : 'objects'" [s]="16" />}
                      <span class="mv-src"><b>{{ s.to ? label(s.to) : s.label || plainName(s.object) }}</b>@if (s.to) {<span class="meta">{{ t('move.from_what', 'from {what}', { what: s.label || plainName(s.object) }) }}</span>}</span></span>
                    <span class="mv-bar" [class.done]="s.is_done"><i [style.width.%]="s.is_done ? 100 : s.total ? pct(s.fetched, s.total) : 0"></i></span>
                    <span class="n">@if (s.is_done) {<crm-i m="done" [s]="12" [b]="true" />}{{ s.total !== null && s.fetched > s.total ? beyond(r, s.object, s.fetched, s.total) : s.total !== null ? t('move.part', '{done} of {total}', { done: num(s.fetched), total: num(s.total) }) : s.fetched || s.is_done ? num(s.fetched) : t('move.pull.to_come', 'to come') }}</span>
                  </li>
                }
              </ul>
            } @else {<p class="meta mv-leave"><span class="dots" aria-hidden="true"><i></i><i></i><i></i></span>{{ t('move.pull.describing', 'Reading what is there') }}</p>}
            @if (r.waiting) {<p class="mv-wait"><crm-i m="wait" [s]="16" />{{ r.waiting }}</p>}
            <p class="meta mv-leave">@if (!r.waiting && r.pulled.length) {<span class="dots" aria-hidden="true"><i></i><i></i><i></i></span>}{{ leave(p) }} {{ t('move.pull.next', 'When it ends, the mapping is here to look over: nothing moves before that.') }}</p>
          </section>
        } @else if (r.state === 'receiving') {
          <section class="card mv-now" role="status" aria-live="polite">
            @if (r.is_reading) {
              <h2>{{ t('move.reading', 'Reading the file') }}<span class="meta">{{ t('move.reading.rows', '{n, plural, one {# row so far} other {# rows so far}}', { n: r.progress?.rows ?? 0 }) }}</span></h2>
              <p class="meta mv-leave"><span class="dots" aria-hidden="true"><i></i><i></i><i></i></span>{{ leave(p) }}</p>
            } @else {
              <h2>{{ t('move.paused', 'The upload is paused') }}<span class="meta">{{ t('move.paused.sent', '{pct} of {size} is in', { pct: pct(r.received_bytes, r.total_bytes) + '%', size: bytes(r.total_bytes) }) }}</span></h2>
              <span class="mv-bar"><i [style.width.%]="pct(r.received_bytes, r.total_bytes)"></i></span>
              <p>{{ t('move.paused.how', 'Pick the same file again on Import and it carries on from here.') }}</p>
              <div class="mv-act"><a class="btn primary" routerLink="/setup/import"><crm-i m="attach" [s]="18" />{{ t('move.paused.go', 'Carry on sending it') }}</a></div>
            }
          </section>
        } @else if (r.is_undoing) {
          <section class="card mv-now" role="status" aria-live="polite">
            <h2>{{ t('move.undoing', 'Undoing the move') }}</h2>
            <p class="meta mv-leave"><span class="dots" aria-hidden="true"><i></i><i></i><i></i></span>{{ t('move.undoing.what', 'Removing what it made, the newest first.') }} {{ leave(p) }}</p>
          </section>
        } @else if (r.state === 'loading' || r.state === 'checking') {
          @let pr = r.progress;
          <section class="card mv-now mv-load" role="status" aria-live="polite" [attr.aria-label]="r.is_dry_run ? t('move.trying', 'Trying') : t('move.moving', 'Moving')">
            <h2>{{ doing(r) }}@if (pr && (phase(r) === 'records' || phase(r) === 'files')) {<span class="meta">{{ phase(r) === 'records' ? t('move.load.records', '{done} of {total, plural, one {# record} other {# records}}', { done: num(pr.done.records), total: pr.of.records }) : t('move.load.files', '{done} of {total, plural, one {# file} other {# files}}', { done: num(pr.done.files), total: pr.of.files }) }}</span>}</h2>
            <span class="mv-bar"><i [style.width.%]="pr ? (phase(r) === 'files' ? pct(pr.done.files, pr.of.files) : phase(r) === 'records' ? pct(pr.done.records, pr.of.records) : 100) : 0"></i></span>
            <ol class="mv-phases" [attr.aria-label]="t('move.phases', 'What it is doing')">
              @for (f of phases(r, p); track f.id) {<li [class]="f.tone">@if (f.tone === 'ok') {<crm-i m="done" [s]="12" [b]="true" />} @else if (f.tone === 'now') {<span class="dots" aria-hidden="true"><i></i><i></i><i></i></span>}{{ f.name }}</li>}
            </ol>
            <p class="meta mv-leave">@if (r.is_dry_run) {{{ t('move.load.trial', 'A trial: every step is done, and no record is kept.') }} } @else if (!r.has_flows_on) {{{ t('move.load.quiet', 'Flows and notifications are off until it ends.') }} }{{ leave(p) }}</p>
          </section>
        } @else if (r.state === 'mapping') {
          <section class="card mv-now" [attr.aria-label]="t('move.ready', 'Ready to try')">
            @let of = moves();
            <h2>{{ t('move.ready.title', '{n, plural, one {# record to move} other {# records to move}}', { n: of.records }) }}
              @if (of.activities) {<span class="mv-chip">{{ t('move.n_activities', '{n, plural, one {# activity} other {# activities}}', { n: of.activities }) }}</span>}
              @if (of.files) {<span class="mv-chip">{{ t('move.n_files', '{n, plural, one {# file} other {# files}}', { n: of.files }) }}</span>}</h2>
            @if (problems(); as n) {<p class="mv-fix"><crm-late>{{ t('move.fix_first', '{n, plural, one {Fix the 1 in red first} other {Fix the # in red first}}', { n }) }}</crm-late></p>}
            @else if (wasRed()) {<p class="mv-fix"><span class="mv-quiet"><crm-i m="done" [s]="14" [b]="true" />{{ t('move.fix_done', 'Nothing left in red') }}</span></p>}
            @if (short(); as n) {<p class="mv-watch">{{ t('move.ready.short', '{n, plural, one {What was read holds # record fewer than {source} counted} other {What was read holds # records fewer than {source} counted}}: the lines below say where.', { n, source: sourceIn(r) }) }}</p>}
            <p>{{ t('move.ready.what', 'Look over what goes where below, then try it. A trial does every step of the move and keeps no record, so you see what would come across, and what would not, before anything is here.') }}</p>
            @if (willMake(); as w) {<p class="mv-made"><span class="mv-flag new">{{ t('move.new', 'New') }}</span>{{ t('move.ready.makes_stay', 'Starting the trial or the move makes these in Setup, and they stay, even if you undo it: {what}.', { what: w }) }}</p>}
            <ng-container [ngTemplateOutlet]="same" />
            <ng-container [ngTemplateOutlet]="whose" />
            @if (touches()) {<p class="mv-made mv-undoes"><crm-i m="undo" [s]="16" />{{ t('move.ready.undo', 'Records already here keep what they have unless you chose to replace it, and Undo puts back what the move changes in them, unless someone changes them again here first.') }}</p>}
            <div class="mv-act">
              @if (problems(); as n) {<button type="button" class="btn primary" (click)="showRed()"><crm-i m="then" [s]="18" />{{ t('move.fix.show_n', '{n, plural, one {Show the 1 to fix} other {Show the # to fix}}', { n }) }}</button>}
              <button type="button" class="btn" [class.primary]="!problems()" [disabled]="!!problems() || saving()" (click)="start(true)"><crm-i m="records" [s]="18" />{{ t('move.start_trial', 'Start trial run') }}</button>
              <button type="button" class="btn" [disabled]="!!problems() || saving()" (click)="start(false)">{{ t('move.now', 'Move it now') }}</button>
            </div>
            @if (startFailed()) {<p class="form-error" role="alert">{{ startFailed() }}</p>}
            <ng-container [ngTemplateOutlet]="foot" />
          </section>
        } @else if (r.state === 'ready' && ch) {
          <section class="card mv-now mv-verdict" [class.look]="ch.look > 0" [attr.aria-label]="t('move.trial', 'The trial')">
            <p class="mv-line">@if (ch.look > 0) {<crm-i m="failed" [s]="24" />} @else {<crm-i m="done" [s]="24" [b]="true" />}{{ ch.line }}</p>
            @if (stale()) {<p class="mv-watch">{{ t('move.trial.stale', 'The mapping changed since this trial: what it says is of the mapping before.') }}</p>}
            <p>{{ t('move.trial.what', 'No record was kept: this is what a move would do, counted below. Move when it reads right.') }}</p>
            <ng-container [ngTemplateOutlet]="whose" />
            @if (madeNames(p); as w) {<p class="mv-made"><span class="mv-flag">{{ t('move.made_flag', 'Made for this move') }}</span>{{ t('move.trial.made', 'Made in Setup when the trial began, where they stay: {what}.', { what: w }) }}</p>}
            <ng-container [ngTemplateOutlet]="same" />
            @if (problems(); as n) {<p class="mv-fix"><crm-late>{{ t('move.fix_first', '{n, plural, one {Fix the 1 in red first} other {Fix the # in red first}}', { n }) }}</crm-late></p>}
            @else if (wasRed()) {<p class="mv-fix"><span class="mv-quiet"><crm-i m="done" [s]="14" [b]="true" />{{ t('move.fix_done', 'Nothing left in red') }}</span></p>}
            <div class="mv-act">
              @if (problems(); as n) {<button type="button" class="btn primary" (click)="showRed()"><crm-i m="then" [s]="18" />{{ t('move.fix.show_n', '{n, plural, one {Show the 1 to fix} other {Show the # to fix}}', { n }) }}</button>}
              @if (stale()) {
                <button type="button" class="btn" [class.primary]="!problems()" [disabled]="!!problems() || saving()" (click)="start(true)"><crm-i m="records" [s]="18" />{{ t('move.trial.again', 'Run the trial again') }}</button>
                <button type="button" class="btn" [disabled]="!!problems() || saving()" (click)="start(false)">{{ t('move.now', 'Move it now') }}</button>
              } @else {
                <button type="button" class="btn" [class.primary]="!problems()" [disabled]="!!problems() || saving()" (click)="start(false)"><crm-i m="then" [s]="18" />{{ t('move.move_n', '{n, plural, one {Move # record} other {Move # records}}', { n: toMove(moves(), ch, false) }) }}</button>
                <button type="button" class="btn" [disabled]="!!problems() || saving()" (click)="start(true)">{{ t('move.trial.again', 'Run the trial again') }}</button>
              }
              @if (ch.look > 0) {<a class="btn" href="#look" (click)="scroll($event, 'look')">{{ t('move.look_at', '{n, plural, one {Look at the 1} other {Look at the #}}', { n: ch.look }) }}</a>}
            </div>
            @if (startFailed()) {<p class="form-error" role="alert">{{ startFailed() }}</p>}
            <ng-container [ngTemplateOutlet]="foot" />
          </section>
        } @else if (r.state === 'done' && ch) {
          @let open = ch.look + ch.differ;
          <section class="card mv-now mv-verdict" id="check" [class.look]="open > 0" [attr.aria-label]="t('move.check', 'The check')">
            <p class="mv-line">@if (open > 0) {<crm-i m="failed" [s]="24" />} @else {<crm-i m="done" [s]="24" [b]="true" />}{{ ch.line }}</p>
            <div class="mv-sides2">
              <div><span class="meta">{{ sourceOf(r) }}</span><b class="mv-big">{{ num(ch.total) }}</b><span class="meta">{{ t('move.sides.there', '{n, plural, one {record there} other {records there}}', { n: ch.total }) }}</span></div>
              <span class="mv-join" [class.look]="open > 0"><crm-link [state]="open > 0 ? 'you' : 'ok'" [long]="true" /></span>
              <div><span class="meta">{{ t('move.here', 'This CRM') }}</span><b class="mv-big">{{ num(ch.records) }}</b><span class="meta mv-parts">@for (k of landed(ch); track k) {<span>{{ k }}</span>}</span></div>
            </div>
            @if (withThem(ch); as w) {<p class="mv-with">@for (o of w; track o) {<span class="mv-chip">{{ o }}</span>}</p>}
            <div class="mv-act">
              @if (open > 0) {<a class="btn primary" href="#look" (click)="scroll($event, ch.look ? 'look' : 'counted')"><crm-i m="then" [s]="18" />{{ t('move.look_at', '{n, plural, one {Look at the 1} other {Look at the #}}', { n: open }) }}</a>}
              @if (toRebuild(p); as n) {<a class="btn" [class.primary]="!open" [routerLink]="['/setup/import', r.id, 'rebuild']"><crm-i m="edit" [s]="18" />{{ t('move.rebuild_n', '{n, plural, one {See the 1 to rebuild} other {See the # to rebuild}}', { n }) }}</a>}
              @if (first(ch); as o) {<a class="btn" [class.primary]="!open && !toRebuild(p)" [routerLink]="['/o', o]" [queryParams]="{ scope: 'all' }">{{ t('move.open_all', 'All {plural}', { plural: label(o) }) }}<crm-i m="go" [s]="16" /></a>}
            </div>
            <p class="meta mv-counted">{{ t('move.check.how', 'Counted {when}, from what was here then, against what {source} said it had.', { source: sourceIn(r), when: since(ch.checked_at) }) }}
              <button type="button" class="btn quiet small" [disabled]="saving()" (click)="recount()"><crm-i m="refresh" [s]="16" />{{ t('move.check.again', 'Count again') }}</button></p>
          </section>
        } @else if (r.state === 'undone' && r.undo) {
          <section class="card mv-now" [attr.aria-label]="t('move.undone', 'Undone')">
            <p class="mv-line">{{ r.undo.line }}</p>
            @if (r.undo.kept_line) {
              <p>{{ r.undo.kept_line }}</p>
              <p class="mv-stayed">@for (k of r.undo.stayed ?? []; track k.record_id) {<a class="rchip" [routerLink]="['/o', k.object, k.record_id]">@if (six.includes(k.object)) {<crm-tile [object]="k.object" size="xs" />}<span>{{ k.name }}</span><span class="meta">{{ k.why === 'changed' ? t('move.undone.changed', 'changed here since') : t('move.undone.pointed', 'something here points at it') }}</span></a>}@if (r.undo.kept > (r.undo.stayed?.length ?? 0)) {<span class="meta">{{ t('move.undone.more', 'and {n} more', { n: num(r.undo.kept - r.undo.stayed!.length) }) }}</span>}</p>
            }
            @if (r.undo.restored) {<p>{{ t('move.undone.restored', '{n, plural, one {# record that was here before the move is back as it was} other {# records that were here before the move are back as they were}}.', { n: r.undo.restored }) }}</p>}
            @if (r.undo.touched) {<p>{{ t('move.undone.touched_since', '{n, plural, one {# record that was here before keeps what the move changed in it, as it was changed here again since} other {# records that were here before keep what the move changed in them, as they were changed here again since}}.', { n: r.undo.touched }) }}</p>}
            @if (r.undo.made?.length) {<p>{{ t('move.undone.made', 'Still in Setup, made for this move: {what}.', { what: names(r.undo.made!) }) }} <a routerLink="/setup/objects">{{ t('move.undone.objects', 'Remove them in Object Manager') }}</a></p>}
            @if (r.undo.setup) {<p>{{ t('move.undone.setup', '{n, plural, one {The # row of Setup it put back stays} other {The # rows of Setup it put back stay}}: flows, reports and the rest are changed where they live.', { n: r.undo.setup }) }}</p>}
            <div class="mv-act"><a class="btn" routerLink="/setup/import"><crm-i m="records" [s]="18" />{{ t('move.undone.again', 'Start another move') }}</a></div>
          </section>
        }

        @if (r.state === 'done' && r.is_pull) {
          <section class="card mv-switch" [attr.aria-label]="t('move.switch', 'Until the day you switch')">
            @if (r.has_token) {
              <h2><crm-i m="repeats" [s]="18" />{{ t('move.switch', 'Until the day you switch') }}</h2>
              <p>{{ t('move.switch.how', 'People may still be working in {source}. Pull what changed whenever you like, and once more on the day you switch; then make it read-only there. Finish removes the key this CRM pulls with, for good.', { source: sourceIn(r) }) }}</p>
              <div class="mv-act">
                <button type="button" class="btn" [disabled]="saving()" (click)="again()"><crm-i m="refresh" [s]="18" />{{ t('move.switch.pull', 'Pull what changed') }}</button>
                <button type="button" class="btn" [class.primary]="finishNext()" [disabled]="saving()" (click)="finishing.set(true)"><crm-i m="internal" [s]="18" />{{ t('move.switch.finish', 'Finish') }}</button>
              </div>
            } @else {
              <h2><crm-i m="done" [s]="18" [b]="true" />{{ t('move.finished', 'Finished') }}</h2>
              <p>{{ t('move.finished.what', 'The key this CRM pulled with is removed, and nothing more is pulled from {source}. What came across is here to stay.', { source: sourceIn(r) }) }}</p>
            }
          </section>
        }

        @if (matches().length && (r.state === 'mapping' || r.state === 'ready')) {
          <section class="card" id="same" [attr.aria-label]="t('move.same', 'Same accounts')">
            <h2>{{ t('move.same', 'Same accounts') }}<span class="meta">{{ matches().length }}</span>
              <crm-info [text]="t('move.same.info', 'Found by an id one system holds of the other, then by web domain, then by name. People are one by their email.')" /></h2>
            <p>{{ t('move.same.what_default', 'These are accounts another system brought already, each taken as the same: this system’s cases and people go on the account here, which keeps what it has and fills what it lacks. Press Another for one that isn’t.') }}</p>
            <ul class="pl-match">
              @for (m of matches(); track m.source_object + m.source_id) {
                <li>
                  <span class="mv-src"><b>{{ m.name }}</b><span class="meta">{{ sourceOf(r) }}</span></span>
                  <crm-i m="then" [s]="16" />
                  <span class="mv-src pl-here"><b>{{ m.record_name }}</b><span class="meta">{{ whyOf(m) }}</span></span>
                  <span class="pl-yes" role="group" [attr.aria-label]="t('move.same.is', 'Is {name} the same account as {here}?', { name: m.name || m.source_id, here: m.record_name })">
                    <button type="button" class="btn small" [attr.aria-pressed]="m.is_same !== false" [attr.aria-label]="t('move.same.yes_is', 'Yes, {name} is {here}', { name: m.name || m.source_id, here: m.record_name })" (click)="decide(m, true)">{{ t('move.same.yes', 'Same') }}</button>
                    <button type="button" class="btn small" [attr.aria-pressed]="m.is_same === false" [attr.aria-label]="t('move.same.no_is', 'No, {name} is another account', { name: m.name || m.source_id })" (click)="decide(m, false)">{{ t('move.same.no', 'Another') }}</button>
                  </span>
                </li>
              }
            </ul>
          </section>
        }

        @if (ch && (r.state === 'ready' || r.state === 'done')) {<app-move-check [check]="ch" [plan]="p" [run]="r" (recounted)="check.set($event); load(true)" />}

        @if (map(); as m) {
          @if (r.state !== 'receiving' && r.state !== 'failed') {<app-move-map [mapping]="m" [plan]="p" [run]="r" [editable]="editable()" [withPeople]="r.state !== 'done' && r.state !== 'undone'" (changed)="edited($event)" />}
        }

        @if (p.not_moved.length && r.state !== 'receiving' && !(r.state === 'failed' && (!r.failed_in || r.failed_in === 'receiving'))) {
          <a class="card pl-rebuild" [routerLink]="['/setup/import', r.id, 'rebuild']" [attr.aria-label]="t('move.rebuild', 'To rebuild')">
            <h2>{{ t('move.rebuild', 'To rebuild') }}<span class="meta">{{ p.not_moved.length }}</span><span class="grow"></span><crm-i m="go" [s]="16" /></h2>
            <p>{{ t('move.rebuild.what', 'What {source} did that is not a record doesn’t move. Each is listed with what it did, and what maps can be drafted here, switched off.', { source: sourceIn(r) }) }}</p>
            <span class="pl-kinds">@for (k of kinds(p); track k[0]) {<span><crm-i [m]="k[1]" [s]="14" />{{ k[0] }}<b>{{ k[2] }}</b></span>}</span>
          </a>
        } @else if (r.is_pull && r.state !== 'receiving' && r.state !== 'failed') {
          <p class="meta">{{ t('move.rebuild.none', 'Nothing to rebuild: {source} gave no rules, views or reports to list.', { source: sourceIn(r) }) }}</p>
        } @else if (r.kind === 'salesforce' && !r.is_pull && r.state !== 'receiving' && r.state !== 'failed') {
          <section class="card pl-rebuild" [attr.aria-label]="t('move.rebuild', 'To rebuild')">
            <h2>{{ t('move.rebuild', 'To rebuild') }}</h2>
            <p>{{ t('move.rebuild.file', 'A file carries records only, no rules or flows: so none of them came, and none is listed from it. What to rebuild here is what its Setup held: {what}', { what: rebuilt.salesforce() }) }}</p>
            <a class="btn small" routerLink="/setup/flows">{{ t('move.rebuild.flows', 'Open Flows') }}<crm-i m="go" [s]="14" /></a>
          </section>
        }
      </div>
    }
    <ng-template #same>
      @if (matches().length) {<p class="mv-made"><crm-i m="merge" [s]="16" />{{ t('move.same.line', '{n, plural, one {# account is one already here from {from}: it is joined, not made again.} other {# accounts are ones already here from {from}: each is joined, not made again.}}', { n: sameCount(), from: matches()[0].from }) }}
        <a class="btn quiet small" href="#same" (click)="scroll($event, 'same')">{{ t('move.same.see', 'Same accounts') }}<crm-i m="go" [s]="14" /></a></p>}
    </ng-template>
    <ng-template #whose>
      @if (plan()?.earlier?.length && editable()) {
        <label class="mv-whose"><span>{{ t('move.whose', 'This file doesn’t say which Salesforce it is from') }}</span>
          <select [attr.aria-label]="t('move.whose.ask', 'Which Salesforce this file is from')" [disabled]="saving()" (change)="fromWhom($any($event.target).value)">
            <option value="" [selected]="!isEarlier()">{{ t('move.whose.own', 'Another Salesforce: its ids match nothing here') }}</option>
            @for (x of plan()!.earlier!; track x.source) {<option [value]="x.source" [selected]="run()?.source === x.source">{{ t('move.whose.same', 'The same as the move of {day}: its ids find those records', { day: dayIn(x.started_at) }) }}</option>}
          </select>
        </label>
      }
    </ng-template>
    <ng-template #foot>
      @if (plan(); as p) {
        <div class="mv-foot">
          <span class="mv-room" [class.near]="p.need_bytes > p.free_bytes * 0.8" [class.over]="p.need_bytes > p.free_bytes"><crm-i m="doc" [s]="16" />{{ t('move.room', 'Takes about {need}; {free} is free', { need: bytes(p.need_bytes), free: bytes(p.free_bytes) }) }}</span>
          <label><input type="checkbox" role="switch" class="swi" [checked]="flowsOn()" (change)="flowsOn.set($any($event.target).checked)" />{{ t('move.flows_on', 'Flows run while it loads') }}<crm-info [text]="t('move.flows_on.info', 'Off, nothing is started or told while it loads: no flow, no notification, no mail. Scores, roll-ups and search are kept up either way.')" /></label>
        </div>
      }
    </ng-template>
    <ui-dialog [heading]="t('move.finish.ask', 'Finish the move?')" [open]="finishing()" (closed)="finishing.set(false)">
      <form class="dialog-form" (submit)="$event.preventDefault(); finish()">
        <div class="dialog-body"><p>{{ t('move.finish.what', 'The key this CRM pulls with is removed for good, and nothing more is pulled. What came across stays, and Undo stays until its last day.') }}</p></div>
        <footer class="dialog-foot"><button type="button" class="btn" (click)="finishing.set(false)">{{ t('move.finish.not_yet', 'Not yet') }}</button><button type="submit" class="btn ink"><crm-i m="internal" [s]="18" />{{ t('move.switch.finish', 'Finish') }}</button></footer>
      </form>
    </ui-dialog>
    <ui-dialog [heading]="t('move.undo.ask', 'Undo the move?')" [open]="undoing()" (closed)="undoing.set(false)">
      <form class="dialog-form" (submit)="$event.preventDefault(); undo()">
        <div class="dialog-body">
          <p>{{ t('move.undo.removes', '{n, plural, =0 {It removes what this move made, with the notes, calls and files that came with it, except a record changed here since, or one that something made here points at.} one {It removes the # record this move made, with the notes, calls and files that came with it, unless it was changed here since, or something made here points at it.} other {It removes the # records this move made, with the notes, calls and files that came with them, except any changed here since, or that something made here points at.}}', { n: madeHere() }) }}</p>
          @if (changedHere(); as n) {<p>{{ t('move.undo.puts_back', '{n, plural, one {It puts back as it was the # record that was here before and that the move changed, unless it was changed here again since.} other {It puts back as they were the # records that were here before and that the move changed, except any changed here again since.}}', { n }) }}</p>}
          <p>{{ t('move.undo.leaves', 'It also leaves, as they are now:') }}</p>
          <ul class="mv-leaves">
            <li>{{ t('move.undo.leaves.setup', 'the fields and objects it made in Setup') }}</li>
          </ul>
          <p>{{ t('move.undo.says', 'Once it is done, it says how many of each.') }}</p>
        </div>
        <footer class="dialog-foot"><button type="button" class="btn" (click)="undoing.set(false)">{{ t('move.undo.keep', 'Keep it') }}</button><button type="submit" class="btn ink"><crm-i m="undo" [s]="18" />{{ t('move.undo', 'Undo the move') }}</button></footer>
      </form>
    </ui-dialog>
  `,
})
export class SetupMove {
  readonly id = input.required<string>();
  protected readonly api = inject(Api);
  private readonly setup = inject(SetupApi);
  private readonly toasts = inject(Toasts);
  private readonly router = inject(Router);
  protected readonly t = t;
  protected readonly bytes = bytes;
  protected readonly num = num;
  protected readonly dayIn = dayIn;
  protected readonly since = since;
  protected readonly titleOf = titleOf;
  protected readonly sourceOf = sourceOf;
  protected readonly sourceIn = sourceIn;
  protected readonly plainName = plainName;
  protected readonly toMove = toMove;
  protected readonly rebuilt = rebuilt;
  protected readonly six = ['lead', 'contact', 'account', 'opportunity', 'case', 'campaign'];
  protected readonly plan = signal<ImportPlan | undefined>(undefined);
  protected readonly map = signal<Mapping | undefined>(undefined);
  protected readonly check = signal<ImportCheck | undefined>(undefined);
  protected readonly failedLoad = signal('');
  protected readonly startFailed = signal('');
  protected readonly saving = signal(false);
  protected readonly undoing = signal(false);
  protected readonly finishing = signal(false);
  protected readonly matches = signal<Match[]>([]);
  /** The mapping on the page as the server works it out, while it differs from the one kept: its counts and what is red. */
  protected readonly looked = signal<ImportPlan | undefined>(undefined);
  private asked = 0;
  protected readonly flowsOn = signal(false);
  /** The mapping on the page is not the one the server holds: it was changed here and not yet saved. */
  private readonly dirty = computed(() => !!this.map() && decided(this.map()!) !== decided(this.plan()?.mapping));
  protected readonly run = computed(() => this.plan()?.run);
  protected readonly editable = computed(() => this.run()?.state === 'mapping' || this.run()?.state === 'ready');
  /** A trial is of the mapping it ran with: changed since, it says nothing of what a move would do. */
  protected readonly stale = computed(() => this.run()?.state === 'ready' && this.dirty());
  protected readonly steps = computed(() => trackOf(this.run(), this.plan(), this.check(), { changed: this.stale(), looked: this.dirty() ? this.looked() : undefined }));
  protected readonly undoable = computed(() => (this.run()?.undo_until ?? '') >= today());
  /** The mapping as it stands on the page, worked out once, by the server: what is red, a line each, and what it moves. */
  private readonly current = computed(() => (this.dirty() ? this.looked() : undefined) ?? this.plan());
  protected readonly problems = computed(() => this.current()?.problems ?? 0);
  /** Something was red on this page: put right, its line stays, saying so, so nothing under it moves. */
  protected readonly wasRed = signal(false);
  protected readonly moves = computed(() => this.current()?.of ?? { records: 0, activities: 0, files: 0 });
  /** Whether the move may change records that are here already: the person is told Undo puts them back. */
  protected readonly touches = computed(() => (this.map()?.objects ?? []).some(om => (om.to || om.make) && om.count && om.here));
  /** The records that were here before and that the move changed: what Undo puts back. */
  protected readonly changedHere = computed(() => this.check()?.changed ?? 0);
  protected readonly sameCount = computed(() => this.matches().filter(m => m.is_same !== false).length);
  /** How many records fewer the file or the pull holds than its source said it had: what the check will hold it to. */
  protected readonly short = computed(() => (this.map()?.objects ?? []).reduce((n, om) => n + (om.said && (om.to || om.make) ? om.said - om.count : 0), 0));
  /** What starting will make in Setup, said before it is made: the objects, then the fields, by name. */
  protected readonly willMake = computed(() => {
    const objects = this.map()?.objects ?? [];
    const names = objects.filter(om => om.make).map(om => t('move.makes.object', 'the object {name} with its fields', { name: om.label || plainName(om.source) }));
    for (const om of objects) if (om.to && !om.make) for (const fm of om.fields) if (fm.make) names.push(t('move.makes.field', 'the field {name} on {object}', { name: fm.label || plainName(fm.source), object: this.label(om.to) }));
    for (const om of objects) for (const fm of om.fields) for (const [v, to] of Object.entries(fm.values ?? {})) if (to === '+') names.push(t('move.makes.stage', 'the stage {name} of {object}', { name: v, object: this.label(om.to) }));
    return names.length ? list(names.length > 6 ? [...names.slice(0, 5), t('move.people.more', '{n} more', { n: names.length - 5 })] : names) : '';
  });

  constructor() {
    effect(() => this.problems() && untracked(() => this.wasRed.set(true)));
    const destroyed = inject(DestroyRef);
    let alive = true;
    destroyed.onDestroy(() => (alive = false));
    effect(() => {
      const id = this.id();
      if (this.api.browser) untracked(() => this.load());
      void id;
    });
    // While it pulls, reads, loads, checks or undoes, the page asks for the work a slice at a
    // time, as an open page does, and shows where it got to. A run that only waits (for another
    // system's limit, or for a job that gave up) is looked at again every few seconds, not hammered.
    effect(() => {
      const r = this.run();
      if (!r || r.stuck_job || !(r.is_reading || (r.state === 'receiving' && r.pulled) || r.state === 'loading' || r.state === 'checking' || r.is_undoing)) return;
      untracked(async () => {
        const until = Date.now() + 1200;
        let worked = false;
        while (alive && Date.now() < until) {
          if (!(await this.setup.workOnce().catch(() => ({ more: false }))).more) break;
          worked = true;
        }
        if (!worked) await new Promise(done => setTimeout(done, 2500));
        if (alive) await this.load(true);
      });
    });
  }

  protected pct(a: number, b: number) { return b ? Math.min(100, Math.round((a / b) * 100)) : 0; }
  protected label(object: string) { return this.api.object(object)?.plural_label ?? (object === 'activity' ? t('move.activities', 'Activities') : object === 'file' ? t('move.files', 'Files') : object); }
  /** Whether the page may be left: the CRM's work runs on llocal's schedule, or only while a page is open. */
  protected leave(p: ImportPlan) {
    return p.runs_by_itself ? t('move.leave.yes', 'It works without stopping while this page is open. You can leave: it carries on by itself, a few minutes in every fifteen, and will be here when you come back.')
      : t('move.leave.no', 'Keep this page open: it carries on only while this CRM is open in a browser.');
  }
  protected phase(r: ImportRun) { return r.state === 'checking' ? 'checking' : (r.phase ?? 'records'); }
  /** What a load is doing now, in words. */
  protected doing(r: ImportRun) {
    switch (this.phase(r)) {
      case 'links': return t('move.doing.links', 'Joining what points at what');
      case 'files': return t('move.doing.files', 'Bringing the files');
      case 'setup': return t('move.doing.setup', 'Putting Setup back');
      case 'checking': return t('move.doing.checking', 'Counting both sides');
      default: return r.is_dry_run ? t('move.doing.trying', 'Trying the records') : t('move.doing.records', 'Moving the records');
    }
  }
  /** A load's own steps, in the order it does them: done, now or to come. */
  protected phases(r: ImportRun, p: ImportPlan) {
    const all: [string, string][] = [['records', t('move.phase.records', 'Records')], ['links', t('move.phase.links', 'Links between them')], ['files', t('move.phase.files', 'Files')],
      ['setup', t('move.phase.setup', 'Setup')], ['checking', t('move.phase.check', 'The check')]];
    const mine = all.filter(([id]) => (id !== 'files' || p.of.files > 0) && (id !== 'setup' || r.kind === 'bundle'));
    const at = mine.findIndex(([id]) => id === this.phase(r));
    return mine.map(([id, name], i) => ({ id, name, tone: i < at || at < 0 ? 'ok' : i === at ? 'now' : '' }));
  }
  /** How what came across landed, under the figure here: new, updated, joined. */
  protected landed(ch: ImportCheck) {
    const sum = (k: 'made' | 'updated' | 'unchanged' | 'merged' | 'skipped') => ch.objects.filter(o => o.object && !['activity', 'file', 'setup'].includes(o.object)).reduce((n, o) => n + o[k], 0);
    const twice = ch.objects.reduce((n, o) => n + (o.twice ?? 0), 0), joined = sum('merged') - ch.objects.reduce((n, o) => n + (o.twice_joined ?? 0), 0), updated = sum('updated') + sum('merged') - joined - twice;
    const parts = [sum('made') ? t('move.part.made', '{n} new', { n: sum('made') }) : '', updated ? t('move.part.changed', '{n} here changed', { n: updated }) : '',
      sum('unchanged') ? t('move.part.unchanged', '{n} as they were', { n: sum('unchanged') }) : '', joined ? t('move.part.merged', '{n} joined', { n: joined }) : '', twice ? t('move.part.twice', '{n} in the file twice', { n: twice }) : '',
      sum('skipped') ? t('move.part.skipped', '{n} left as here', { n: sum('skipped') }) : ''].filter(Boolean);
    return parts.length ? parts : [t('move.sides.here', '{n, plural, one {record here} other {records here}}', { n: ch.came })];
  }
  /** What came besides records, each named with its count: activities, files, and each part of setup. */
  protected withThem(ch: ImportCheck) {
    const sum = (object: string) => ch.objects.filter(o => o.object === object).reduce((n, o) => n + o.came, 0);
    const out = [sum('activity') ? t('move.n_activities', '{n, plural, one {# activity} other {# activities}}', { n: sum('activity') }) : '', sum('file') ? t('move.n_files', '{n, plural, one {# file} other {# files}}', { n: sum('file') }) : '',
      sum('setup') ? t('move.n_setup', '{n, plural, one {# row of Setup} other {# rows of Setup}}', { n: sum('setup') }) : ''].filter(Boolean);
    return out.length ? out : undefined;
  }
  /** The records a move made here, which Undo removes: what its check counted as new. */
  protected madeHere() { return (this.check()?.objects ?? []).filter(o => o.object && !['activity', 'file', 'setup'].includes(o.object)).reduce((n, o) => n + o.made, 0); }
  /** How many of what did not move are still to rebuild: those not drafted here yet. */
  protected toRebuild(p: ImportPlan) { return p.not_moved.filter((_, i) => !p.drafted?.[i] || p.drafted[i].startsWith('none')).length; }
  /** The object most of what came across is: where to go and look. */
  protected first(ch: ImportCheck) { return [...ch.objects].filter(o => o.came && this.api.object(o.object)?.kind === 'record').sort((a, b) => b.came - a.came)[0]?.object; }
  /** An object pulled beyond what its system counted: Zendesk counts no archived ticket. */
  protected beyond(r: ImportRun, object: string, fetched: number, total: number) {
    return r.kind === 'zendesk' && object === 'tickets' ? t('move.pull.archived', '{n} ({active} active, {archived} archived)', { n: num(fetched), active: num(total), archived: num(fetched - total) })
      : t('move.pull.beyond', '{n}, of {total} counted there', { n: num(fetched), total: num(total) });
  }
  /** A move that kept nothing, put away: a trial that stopped, or a file that couldn't be read. */
  protected async discard() {
    this.saving.set(true);
    try {
      await this.setup.forgetImport(this.run()!.id);
      this.router.navigate(['/setup/import']);
    } catch (e) {
      this.toasts.show(refusal(e).lines[0].text);
    } finally {
      this.saving.set(false);
    }
  }
  protected finishNext() { const ch = this.check(), p = this.plan(); return !!ch && !!p && !(ch.look + ch.differ) && !this.toRebuild(p); }
  /** What a mapping made, by name: an object by its own, a field with the object it is on; a made object's fields go without saying. */
  protected names(made: Made[]) {
    const objects = new Set(made.filter(x => !x.field).map(x => x.object));
    const all = made.filter(x => !x.field || !objects.has(x.object)).map(x => (x.field ? t('move.made.field', '{name} on {object}', { name: x.label, object: this.label(x.object) }) : x.label));
    return list(all.length > 6 ? [...all.slice(0, 5), t('move.people.more', '{n} more', { n: all.length - 5 })] : all);
  }
  protected madeNames(p: ImportPlan) { return p.made?.length ? this.names(p.made) : ''; }
  protected whyOf(m: Match) {
    const from = m.from || t('move.here', 'This CRM');
    return m.why === 'id' ? t('move.same.id', 'From {from}: its {field} holds this one’s id', { from, field: m.field || t('move.same.a_field', 'own field') })
      : m.why === 'domain' ? t('move.same.domain', 'From {from}: the same web domain', { from }) : t('move.same.name', 'From {from}: the same name', { from });
  }
  protected kinds(p: ImportPlan): [string, Meaning, number][] {
    const out = new Map<string, [string, Meaning, number]>();
    for (const a of p.not_moved) {
      const kind = a.kind in rebuildKinds ? a.kind : 'flow', [glyph, name] = rebuildKinds[kind];
      const k = out.get(kind) ?? [name(), glyph, 0];
      k[2]++;
      out.set(kind, k);
    }
    return [...out.values()];
  }
  protected scroll(e: Event, id: string) {
    e.preventDefault();
    document.getElementById(id)?.scrollIntoView({ behavior: 'smooth', block: 'start' });
  }
  /** Brings the first line in red into view, the fields opened if it is among them. */
  protected showRed() {
    const red = document.querySelector<HTMLElement>('.mv-rows li.red');
    red?.scrollIntoView({ behavior: 'smooth', block: 'center' });
    red?.querySelector('select')?.focus({ preventScroll: true });
  }

  protected async load(quietly = false) {
    if (!quietly) this.failedLoad.set('');
    try {
      const plan = await this.setup.importPlan(+this.id());
      const r = plan.run;
      const check = r.state === 'ready' || r.state === 'done' ? await this.setup.importCheck(r.id) : undefined;
      if ((r.state === 'mapping' || r.state === 'ready') && r.is_pull) this.matches.set(await this.setup.matches(r.id));
      const keep = this.dirty();
      this.plan.set(plan);
      this.check.set(check);
      if (!keep && plan.mapping?.objects) this.map.set(structuredClone(plan.mapping));
      this.flowsOn.set(r.has_flows_on);
    } catch (e) {
      // Said even when it was only looking again: a page that can't, never goes on looking busy.
      this.failedLoad.set(refusal(e).lines[0].text);
    }
  }
  protected isEarlier() { return !!this.plan()?.earlier?.some(x => x.source === this.run()?.source); }
  /** Whose an export that doesn't say is: of an earlier move's Salesforce, or another; the trial and the mapping follow it. */
  protected async fromWhom(source: string) {
    this.saving.set(true);
    try {
      const plan = await this.setup.setSource(this.run()!.id, source);
      this.plan.set(plan);
      this.looked.set(undefined);
      this.check.set(undefined);
      this.map.set(structuredClone(plan.mapping));
    } catch (e) {
      this.toasts.show(refusal(e).lines[0].text);
    } finally {
      this.saving.set(false);
    }
  }
  /** A change on the page: shown at once, and worked out by the server, which matches the fields of an object given a new target and counts what is red. */
  protected async edited(m: Mapping) {
    this.map.set(m);
    const asked = ++this.asked;
    try {
      const looked = await this.setup.lookAt(this.run()!.id, m);
      if (asked !== this.asked) return;
      this.looked.set(looked);
      this.map.set(looked.mapping);
    } catch (e) {
      if (asked === this.asked) this.toasts.show(refusal(e).lines[0].text);
    }
  }
  protected async retry() {
    this.saving.set(true);
    try {
      await this.setup.retryJob(this.run()!.stuck_job!);
      await this.load(true);
    } catch (e) {
      this.toasts.show(refusal(e).lines[0].text);
    } finally {
      this.saving.set(false);
    }
  }
  /** Counts both sides again, from what is here now: after a row that needed a look was put right. */
  protected async recount() {
    this.saving.set(true);
    try {
      this.check.set(await this.setup.recheckImport(this.run()!.id));
      await this.load(true);
    } catch (e) {
      this.toasts.show(refusal(e).lines[0].text);
    } finally {
      this.saving.set(false);
    }
  }
  protected async decide(m: Match, same: boolean) {
    try {
      this.matches.set(await this.setup.decideMatch(this.run()!.id, m, same));
    } catch (e) {
      this.toasts.show(refusal(e).lines[0].text);
    }
  }
  protected async again() {
    this.saving.set(true);
    try {
      const run = await this.setup.pullAgain(this.run()!.id);
      this.router.navigate(['/setup/import', run.id]);
    } catch (e) {
      this.toasts.show(refusal(e).lines[0].text);
    } finally {
      this.saving.set(false);
    }
  }
  protected async finish() {
    this.finishing.set(false);
    try {
      const run = await this.setup.finishImport(this.run()!.id);
      this.plan.update(p => ({ ...p!, run }));
    } catch (e) {
      this.toasts.show(refusal(e).lines[0].text);
    }
  }
  /** Saves the mapping as it stands, then starts the trial or the move. */
  protected async start(dry: boolean) {
    const r = this.run()!;
    this.saving.set(true);
    this.startFailed.set('');
    try {
      const saved = await this.setup.saveMapping(r.id, this.map()!);
      this.plan.set(saved);
      this.looked.set(undefined);
      this.map.set(structuredClone(saved.mapping));
      if (saved.run.state === 'mapping') this.check.set(undefined);
      if (saved.problems) return;
      const run = await this.setup.loadImport(r.id, dry, this.flowsOn());
      this.check.set(undefined);
      this.plan.update(p => ({ ...p!, run }));
    } catch (e) {
      this.startFailed.set(refusal(e).lines.map(l => l.text).join(' '));
    } finally {
      this.saving.set(false);
    }
  }
  protected async undo() {
    this.undoing.set(false);
    try {
      const run = await this.setup.undoImport(this.run()!.id);
      this.plan.update(p => ({ ...p!, run }));
    } catch (e) {
      this.toasts.show(refusal(e).lines[0].text);
    }
  }
}

/** What a mapping decides, and nothing the server works out about it: two mappings that decide the same are the same. */
function decided(m: Mapping | undefined) {
  return JSON.stringify([(m?.objects ?? []).map(o => [o.source, o.make ? '+' : o.to || '', o.duplicates ?? '', o.fill || '', Object.entries(o.defaults ?? {}).filter(([, v]) => v).sort(),
    o.fields.map(f => [f.source, f.make ? '+' : f.to || '', Object.entries(f.values ?? {}).sort()])]),
    (m?.users ?? []).map(u => [u.source, u.to ?? 0])]);
}
