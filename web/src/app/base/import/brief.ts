import { NgComponentOutlet } from '@angular/common';
import { Component, Type, ViewEncapsulation, computed, resource, effect, signal, untracked } from '@angular/core';
import { RouterLink } from '@angular/router';
import { Dialog } from '../../ui';
import { refusal } from '../api';
import { dayIn, list, num, today } from '../format';
import { t } from '../i18n';
import { Glyph, Info, Tile } from '../marks/marks';
import { ImportRun, Mapping, Noted, Stays, UserMap, bytes, plainName } from '../setup/api';
import { own as setup } from '../setup/kind';
import { MoveActs } from './acts';
import { MoveMap } from './map';
import { SetupMove } from './move';
import { MoveDays } from './days';
import { MovePeople, joins } from './people';
import { MoveTrack, Step, Tone, pullPath } from './track';
import { own, vendor } from './vendors';

interface Kind { object: string; came: number; short: number; name: string }

/** A move whose file says most of it: it is checked as it comes in, and one page says what comes, what stays behind and who is not here. */
@Component({
  selector: 'app-move-brief',
  styleUrls: ['./import.css', './brief.css'],
  encapsulation: ViewEncapsulation.None,
  imports: [Dialog, Glyph, Info, MoveActs, MoveDays, MoveMap, MovePeople, MoveTrack, NgComponentOutlet, RouterLink, Tile],
  template: `
    @let p = plan();
    @let r = run();
    @let ch = check();
    <header class="su-head mv-head">
      <a class="btn quiet icon" routerLink="/setup/import" [attr.aria-label]="t('move.back', 'Back to Import')"><app-i m="back" [s]="18" /></a>
      <h1>{{ (r && vendor(r.kind)?.name()) || r?.file_name || t('setup.page.import', 'Import') }}</h1>@if (r?.is_pull) {<span class="meta mb-from">{{ r!.file_name }}</span>}
      @if (r && canUndo()) {<button type="button" class="btn quiet" (click)="ask()"><app-i m="undo" [s]="18" />{{ t('common.undo', 'Undo') }}@if (r.undo_until) {<span class="meta">{{ t('move.undo.until', 'until {day}', { day: dayIn(r.undo_until) }) }}</span>}</button>}
    </header>
    @if (failedLoad()) {
      <div class="state" role="alert"><span class="lg"><app-i m="failed" [s]="24" /></span><h2>{{ t('move.load_failed', 'This move didn’t load') }}</h2><p>{{ failedLoad() }}</p><button type="button" class="btn" (click)="load()"><app-i m="refresh" [s]="18" />{{ t('common.try_again', 'Try again') }}</button></div>
    } @else if (!r || !p) {
      <div class="mv" role="status" [attr.aria-label]="t('common.loading', 'Loading')"><div class="card"><span class="skel" style="width:70%"></span></div><div class="card">@for (b of [0, 1, 2]; track b) {<span class="skel" [style.width.%]="40 + b * 10"></span>}</div></div>
    } @else {
      <div class="mv mb">
        <app-move-track [steps]="path()" />
        @if (r.stuck_job) {
          <section class="card mb-now" role="alert">
            <h2><app-i m="wait" [s]="20" />{{ t('brief.stopped', 'Stopped') }}@if (r.progress; as pr) {<span class="meta">{{ t('move.part', '{done} of {total}', { done: num(pr.done.records), total: num(pr.of.records) }) }}</span>}</h2>
            <div class="mv-act"><button type="button" class="btn primary" [disabled]="saving()" (click)="retry()">{{ t('move.stuck.again', 'Carry on') }}</button>
              @if (r.is_dry_run) {<button type="button" class="btn" [disabled]="saving()" (click)="discard()">{{ t('move.discard', 'Discard this move') }}</button>}</div>
          </section>
        } @else if (r.state === 'failed') {
          <section class="card mb-now" role="alert">
            <h2><app-i m="failed" [s]="20" />{{ r.is_pull ? t('move.failed.pull', 'The pull stopped') : t('brief.unread', 'It can’t be read') }}</h2>
            <p>{{ r.error }}@if (r.is_key_refused) {&ngsp;{{ t('brief.goes_on', 'What it has read is kept: with a new key it goes on from there.') }}}</p>
            <div class="mv-act">
              @if (!r.is_pull) {<a class="btn primary" routerLink="/setup/import">{{ t('move.failed.another', 'Send another file') }}</a>}
              @else if (r.has_token && !r.is_key_refused) {<button type="button" class="btn primary" [disabled]="saving()" (click)="again()">{{ t('common.try_again', 'Try again') }}</button>}
              @else {<a class="btn primary" [routerLink]="['/setup/import/from', r.kind]">{{ t('brief.connect_again', 'Connect again') }}</a>}
              @if (!r.failed_in || r.failed_in === 'receiving') {<button type="button" class="btn quiet" [disabled]="saving()" (click)="discard()">{{ t('common.cancel', 'Cancel') }}</button>}
            </div>
          </section>
        } @else if (r.is_held) {
          @if (waits(); as it) {<ng-container *ngComponentOutlet="it; inputs: { plan: p, went, left }" />}
        } @else if (busy(); as doing) {
          <section class="card mb-now" role="status" aria-live="polite">
            <h2>{{ doing }}<span class="meta">{{ at() }}@if (done(); as d) {&ngsp;{{ t('move.part', '{done} of {total}', { done: num(d[0]), total: num(d[1]) }) }}}</span></h2>
            <span class="mv-bar"><i [style.width.%]="far()"></i></span>
            <div class="mv-act">
              @if (r.state === 'loading') {<button type="button" class="btn" [disabled]="saving()" (click)="stop()">{{ t('brief.stop', 'Stop') }}</button>}
              @if (r.state === 'receiving') {<button type="button" class="btn quiet" [disabled]="saving()" (click)="discard()">{{ t('common.cancel', 'Cancel') }}</button>}
              @if (cut()) {<span class="meta" role="alert">{{ t('move.cut', 'No answer just now. This page asks again by itself.') }}</span>} @else if (r.waiting) {<span class="meta">{{ r.waiting }}</span>} @else if (about(); as said) {<span class="meta">{{ said }}</span>}
            </div>
            <p class="meta">{{ leave(p) }}</p>
          </section>
        } @else if (r.state === 'undone' && r.undo) {
          <section class="card mb-now">
            <h2><app-i m="undo" [s]="20" />{{ t('move.state.undone', 'Undone') }}</h2>
            <p>{{ t('brief.undone', '{n, plural, =0 {Nothing it brought is left.} one {# record it brought is gone.} other {# records it brought are gone.}}', { n: r.undo.removed }) }}</p>
            @if (r.undo.kept) {<p>{{ stays(r.undo.stays ?? []) || t('brief.undone.kept', '{n, plural, one {# stays: changed here since, or something rests on it.} other {# stay: changed here since, or something rests on them.}}', { n: r.undo.kept }) }}</p>
              <ul class="mb-chips">@for (k of r.undo.stayed; track k.record_id) {@if (counted(k.object)) {<li><a class="rchip" [routerLink]="['/o', k.object, k.record_id]">{{ k.name }}</a></li>}}</ul>}
            <div class="mv-act"><a class="btn" routerLink="/setup/import">{{ t('move.undone.again', 'Start another move') }}</a></div>
          </section>
        }

        @if (ch && (r.state === 'ready' || r.state === 'done')) {
          <section class="card mb-comes" [attr.aria-label]="r.state === 'done' ? t('brief.came', 'What came') : t('brief.comes', 'What comes')">
            <h2>{{ r.state === 'done' ? t('brief.came', 'What came') : t('brief.comes', 'What comes') }}</h2>
            <ul class="mb-kinds">
              @for (k of tally(); track k.object) {
                <li [class.lead]="k.object === lead()"><span class="mb-mark">@if (k.object === 'activity') {<app-i m="note" [s]="20" />} @else if (k.object === 'file' || k.object === 'link') {<app-i m="attach" [s]="20" />} @else {<app-tile [object]="k.object" size="xs" />}</span>
                  <b>{{ num(k.came) }}</b><span class="meta">{{ k.name }}</span></li>
              }
            </ul>
            @if (later() && !comes()) {<p>{{ t('brief.nothing_new', 'Nothing is new there') }}</p>}
            @for (said of ch.remarks; track said) {<p class="meta">{{ said }}</p>}
            @if (asksDays()) {<app-move-days [dayFirst]="r.is_day_first" [busy]="saving() || r.state === 'done'" (said)="days($event)" />}
            @if (r.state === 'ready') {
              <div class="mv-act">
                @if (stale()) {<button type="button" class="btn primary" [disabled]="!!problems() || saving()" (click)="start(true)">{{ t('brief.again', 'Check again') }}</button>}
                @else if (!later() || comes()) {<button type="button" class="btn primary" [disabled]="saving() || !comes() || unsure()" (click)="start(false)">{{ later() ? t('brief.import.changed', 'Import what changed') : t('brief.import', 'Import {what}', { what: open(comes()) }) }}</button>}
                <span class="mb-room" [class.over]="p.need_bytes > p.free_bytes"><i><i [style.width.%]="pct(p.need_bytes, p.free_bytes)"></i></i><span class="meta">{{ t('brief.room', '{need} of {free} free', { need: bytes(p.need_bytes), free: bytes(p.free_bytes) }) }}</span></span>
              </div>
              @if (startFailed()) {<p class="form-error" role="alert">{{ startFailed() }}</p>}
              <p class="meta mb-calm">{{ t('brief.import.calm', 'You can undo it for 14 days. Nobody is told that it happened.') }} <button type="button" class="btn quiet small" [disabled]="saving()" (click)="discard()">{{ r.has_token && !later() && !keyless() ? t('brief.cancel_token', 'Cancel, and remove the token') : t('common.cancel', 'Cancel') }}</button></p>
            } @else if (seen(); as s) {
              <div class="mv-act"><a class="btn primary" [routerLink]="s.link">{{ s.label }}<app-i m="go" [s]="16" /></a></div>
            }
          </section>

          @if (counts(); as it) {<ng-container *ngComponentOutlet="it; inputs: { plan: p, check: ch }" />}

          @if (ch.here?.length) {
            <section class="card mb-stays" [attr.aria-label]="t('brief.here', 'Changed here too')">
              <h2>{{ t('brief.here', 'Changed here too') }}<span class="meta">{{ num(ch.here_count ?? ch.here!.length) }}</span><app-info [text]="t('brief.here.info', 'Changed on both sides since it came. What is named stays as it is here.')" /></h2>
              <ul class="mb-rows">@for (n of ch.here; track n.object + n.source_id) {<li><span class="mv-src"><a [routerLink]="['/o', objectOf(n), n.record_id]"><b>{{ n.name || idOf(n) }}</b></a></span><span>{{ (n.fields ?? []).join(', ') }}</span></li>}</ul>
              @if ((ch.here_count ?? 0) > ch.here!.length) {<p class="meta">{{ t('brief.first', 'The first {n}', { n: ch.here!.length }) }}</p>}
            </section>
          }

          @if (refused() || ch.kept_back) {
            <section class="card mb-stays" [attr.aria-label]="t('brief.stays', 'What stays behind')">
              <h2>{{ t('brief.stays', 'What stays behind') }}<span class="meta">{{ num(refused() + (ch.kept_back ?? 0)) }}</span><span class="grow"></span>
                @if (refused()) {<a class="btn quiet small" [href]="'/api/setup/imports/' + r.id + '/refused.csv'" download><app-i m="export" [s]="16" />{{ t('move.look.csv', 'All {n} as CSV', { n: num(refused()) }) }}</a>}</h2>
              @if (ch.kept_back; as n) {<p>{{ t('brief.kept_back', '{n, plural, one {# was kept from whoever made this file, so it isn’t in it.} other {# were kept from whoever made this file, so they aren’t in it.}}', { n }) }}</p>}
              <ul class="mb-rows">@for (n of behind(); track $index) {<li><span class="mv-src">@if (n.link) {<a [href]="n.link" target="_blank" rel="noopener"><b>{{ n.name }}</b></a>} @else {<b>{{ n.name }}</b>}@if (n.kind) {<span class="meta">{{ n.kind }}</span>}</span><span>{{ n.note }}</span></li>}</ul>
              @if (refused() > (ch.refused?.length ?? 0)) {<p class="meta">{{ t('move.look.first', 'The first {n} are here; the CSV has every one.', { n: ch.refused!.length }) }}</p>}
            </section>
          }

          @if (ch.left_out) {
            <section class="card mb-stays" [attr.aria-label]="t('brief.left', 'Not quite as it was')">
              <h2>{{ t('brief.left', 'Not quite as it was') }}<span class="meta">{{ num(ch.left_out) }}</span><app-info [text]="t('brief.left.info', 'These come without something: a value that couldn’t be read, or a file that couldn’t be had.')" /></h2>
              <ul class="mb-rows">@for (n of ch.left; track n.object + n.source_id) {<li><span class="mv-src">@if (n.link) {<a [href]="n.link" target="_blank" rel="noopener"><b>{{ n.name }}</b></a>} @else {<b>{{ n.name || idOf(n) }}</b>}<span class="meta">{{ kindOf(n) }}</span></span><span>{{ n.note }}</span></li>}</ul>
              @if (ch.left!.length === 20) {<p class="meta">{{ t('brief.first', 'The first {n}', { n: 20 }) }}</p>}
            </section>
          }

          @if (r.state === 'done' && r.is_pull && r.has_token) {
            <section class="card" [attr.aria-label]="t('brief.still', 'From now on, work here')">
              <h2>{{ t('brief.still', 'From now on, work here') }}</h2>
              <p>{{ t('brief.still.what', 'For what somebody still wrote there, pull again. It brings what is new or changed there, and leaves whatever was changed here too. What was deleted there stays here, and new boards, filters and settings don’t come.') }}</p>
              <div class="mv-act"><button type="button" class="btn" [disabled]="saving()" (click)="again()"><app-i m="refresh" [s]="16" />{{ t('move.pull_again', 'Pull again') }}</button><button type="button" class="btn quiet" [disabled]="saving()" (click)="finish()">{{ keyless() ? t('brief.finish', 'Nothing more to pull') : t('brief.remove_token', 'Remove the token') }}</button></div>
            </section>
          }

          @if (fresh().length) {
            <section class="card mb-fresh" [attr.aria-label]="t('brief.fresh', 'New here')">
              <h2>{{ t('brief.fresh', 'New here') }}<app-info [text]="r.state === 'done' ? t('brief.fresh.made', 'Made for this import. Undo takes them away again, unless something else uses them by then.') : t('brief.fresh.info', 'Not here yet, so the import makes them. Leave one out under Columns.')" /></h2>
              <ul class="mb-chips">@for (f of fresh(); track f[0] + f[1]) {<li class="mv-chip"><span class="meta">{{ f[0] }}</span>{{ f[1] }}</li>}</ul>
            </section>
          }

          <app-move-acts [check]="ch" [(keeps)]="keepOn" />

          @if (r.state === 'ready' && alike().length) {
            <section class="card mb-away" [attr.aria-label]="t('people.alike', 'Check who is who')">
              <h2>{{ t('people.alike', 'Check who is who') }}<span class="meta">{{ alike().length }}</span><app-info [text]="t('people.alike.info', 'Found by their name alone, or as you said. Somebody else can have the same name: change any that isn’t them.')" /></h2>
              <app-move-people [of]="alike()" [busy]="saving()" (given)="give($event.who, $event.to)" />
            </section>
          }
          @if (away().length) {
            <section class="card mb-away" [attr.aria-label]="t('brief.away', 'Not here yet')">
              <h2>{{ t('brief.away', 'Not here yet') }}<span class="meta">{{ away().length }}</span><app-info [text]="joins(away())" /></h2>
              <app-move-people [of]="away()" [busy]="saving()" [fixed]="r.state !== 'ready' && r.state !== 'done'" (given)="give($event.who, $event.to)" />
            </section>
          }
        }

        @if (map(); as m) {
          @if (r.state === 'mapping') {
            <section class="card mb-now">
              <h2>{{ problems() ? t('brief.unsaid', 'Say where what is red goes') : t('brief.said', 'Everything has its place') }}</h2>
              <div class="mv-act"><button type="button" class="btn primary" [disabled]="!!problems() || saving()" (click)="start(true)">{{ t('brief.check', 'Check it') }}</button>
                <button type="button" class="btn quiet" [disabled]="saving()" (click)="discard()">{{ t('common.cancel', 'Cancel') }}</button></div>
            </section>
          }
          @if (editable()) {
            <details class="mb-columns" [open]="!!problems()">
              <summary class="btn quiet">{{ t('brief.columns', 'Columns') }}<app-i m="opens" [s]="16" /></summary>
              <app-move-map [mapping]="m" [plan]="p" [run]="r" [editable]="true" [withPeople]="false" (changed)="edited($event)" />
            </details>
          }
        }
      </div>
    }
    <ui-dialog [heading]="t('brief.undo.ask', 'Undo this import?')" [open]="undoing()" (closed)="undoing.set(false)">
      <form class="dialog-form" (submit)="$event.preventDefault(); undo()">
        <div class="dialog-body"><p>{{ t('brief.undo.what', 'Everything it brought goes, and what it changed is put back. What someone has changed since stays.') }}</p>@if (stays(leaves()); as said) {<p><b>{{ said }}</b></p>}</div>
        <footer class="dialog-foot"><button type="button" class="btn" (click)="undoing.set(false)">{{ t('move.undo.keep', 'Keep it') }}</button><button type="submit" class="btn ink">{{ t('common.undo', 'Undo') }}</button></footer>
      </form>
    </ui-dialog>
  `,
})
export class MoveBrief extends SetupMove {
  protected override readonly asksSame = false;
  protected readonly open = own().open;
  protected readonly joins = joins;
  protected readonly keyless = computed(() => !vendor(this.run()?.kind ?? '')?.ways.some(w => w.boxes.length));
  protected readonly canUndo = computed(() => {
    const r = this.run();
    return !!r && !r.is_undoing && (r.state === 'done' && (r.undo_until ?? '') >= today() || !!r.stuck_job && !r.is_dry_run);
  });
  protected readonly later = computed(() => !!this.run()?.since_at);
  protected readonly tally = computed<Kind[]>(() => {
    const out = new Map<string, Kind>(), order = [...setup().core, 'activity', 'file', 'link'];
    for (const o of this.check()?.objects ?? []) {
      if (!o.object || o.object === 'setup' || !this.counted(o.object)) continue;
      const k = out.get(o.object) ?? { object: o.object, came: 0, short: 0, name: '' };
      k.came += o.made + o.updated + (this.later() ? 0 : o.unchanged);
      k.short += o.refused;
      out.set(o.object, k);
    }
    const at = (k: Kind) => (order.includes(k.object) ? order.indexOf(k.object) : order.length);
    const all = [...out.values()].filter(k => k.came).map(k => ({ ...k, name: this.said(k.object, k.came) })), linked = this.linked();
    if (linked) all.push({ object: 'link', came: linked, short: 0, name: t('brief.linked', '{n, plural, one {file kept as its link} other {files kept as links}}', { n: linked }) });
    return all.sort((a, b) => at(a) - at(b));
  });
  private readonly linked = computed(() => (this.check()?.objects ?? []).reduce((n, o) => n + (o.object === 'file' ? o.skipped : 0), 0));
  protected readonly lead = computed(() => setup().core[0]);
  protected readonly comes = computed(() => this.tally().find(k => k.object === this.lead())?.came ?? this.tally().reduce((n, k) => n + k.came, 0));
  protected readonly refused = computed(() => (this.check()?.objects ?? []).reduce((n, o) => n + o.refused, 0) + (this.check()?.refused ?? []).filter(n => n.object.startsWith('setup/')).length);
  // What has no name of its own is told together, by what kept it out.
  protected readonly behind = computed(() => {
    const out: { name: string; kind: string; note: string; link?: string }[] = [], nameless = new Map<string, Noted[]>();
    for (const n of this.check()?.refused ?? []) {
      if (n.name || !this.kindOf(n)) out.push({ name: n.name || this.idOf(n), kind: this.kindOf(n), note: n.note, link: n.link });
      else nameless.set(n.object + n.note, [...(nameless.get(n.object + n.note) ?? []), n]);
    }
    for (const all of nameless.values()) out.push(all.length === 1 ? { name: this.idOf(all[0]), kind: this.kindOf(all[0]), note: all[0].note } : { name: `${num(all.length)} ${this.kindOf(all[0], all.length)}`, kind: '', note: all[0].note });
    return out;
  });
  protected readonly away = computed<UserMap[]>(() => (this.plan()?.mapping?.users ?? []).filter(u => !u.is_team && !u.is_matched && !u.to));
  protected readonly alike = computed<UserMap[]>(() => (this.plan()?.mapping?.users ?? []).filter(u => u.matched_by === 'name' || (u.is_chosen && u.to)));
  protected readonly seen = computed(() => { const ch = this.check(); return ch && own().seen?.(ch); });
  // Labels and the like, whose number says nothing, by their names: they are new here all the same.
  private readonly beside = resource({
    params: () => { const ch = this.check(); return ch && { id: this.run()!.id, of: ch.objects.filter(o => o.object && o.made && !this.counted(o.object)) }; },
    loader: async ({ params }) => (await Promise.all(params.of.map(async o => {
      const names = (await this.setup.rows(params.id, o.source)).filter(r => r.state === 'made').map(r => r.name), kind = this.said(o.object, 1);
      return [...names.slice(0, 20), ...(o.made > 20 ? [t('brief.fresh.more', 'and {n} more', { n: o.made - Math.min(20, names.length) })] : [])].map((name): [string, string] => [kind, name]);
    }))).flat(),
  });
  private readonly madeBeside = computed(() => (this.beside.hasValue() ? this.beside.value() : []));
  protected readonly fresh = computed<[string, string][]>(() => {
    const field = t('brief.fresh.field', 'field'), stage = t('brief.fresh.status', 'status');
    if (this.run()?.state === 'done') return [...(this.plan()?.made ?? []).map((m): [string, string] => [m.value ? this.api.field(m.object, m.field!)?.label ?? field : m.field?.startsWith('stage:') ? stage : field, m.label]), ...this.madeBeside()];
    const out: [string, string][] = [];
    for (const om of this.map()?.objects ?? []) for (const fm of om.fields) {
      if (fm.make && fm.to) out.push([field, fm.label || fm.source]);
      for (const [name, to] of Object.entries(fm.values ?? {})) if (to === '+') out.push([stage, name]);
      for (const name of fm.adds ?? []) out.push([fm.label || fm.source, name]);
    }
    return [...out, ...this.madeBeside()];
  });
  protected readonly busy = computed(() => {
    const r = this.run();
    if (!r) return '';
    if (r.is_undoing) return t('move.state.undoing', 'Undoing');
    if (r.state === 'receiving') return r.is_pull ? t('brief.pulling', 'Reading {source}', { source: vendor(r.kind)?.name() ?? '' }) : t('move.state.reading', 'Reading');
    if (r.state === 'mapping' && this.saving()) return t('move.state.checking', 'Checking');
    if (r.state === 'loading' || r.state === 'checking') return r.is_dry_run ? t('move.state.checking', 'Checking') : t('brief.importing', 'Importing');
    return '';
  });
  protected readonly done = computed<[number, number] | undefined>(() => {
    const r = this.run(), p = r?.progress, pulling = r?.pulled?.find(s => !s.is_done);
    if (r?.state === 'receiving') return pulling?.total ? [pulling.fetched, pulling.total] : undefined;
    return p?.of.records ? [p.done.records, p.of.records] : undefined;
  });
  protected readonly at = computed(() => {
    const r = this.run(), step = r?.pulled?.find(s => !s.is_done)?.object;
    return r?.state === 'receiving' && step ? vendor(r.kind)?.steps?.[step]?.() ?? '' : '';
  });
  // A pull goes through its steps, each as far as it has counted.
  protected readonly far = computed(() => {
    const d = this.done(), steps = this.run()?.state === 'receiving' ? this.run()!.pulled ?? [] : [];
    return !steps.length ? (d ? this.pct(d[0], d[1]) : 100) : ((steps.filter(s => s.is_done).length + (d ? d[0] / d[1] : 0)) / steps.length) * 100;
  });
  protected readonly path = computed<Step[]>(() => {
    const r = this.run()!, s = r.state, mine = (tone: Tone, note = '') => ({ tone, note });
    const read = s === 'receiving' ? mine('now') : s === 'failed' && !this.map() ? mine('bad') : mine('ok');
    const checked = read.tone !== 'ok' ? mine('') : s === 'mapping' ? mine(this.problems() ? 'waits' : 'now') : (s === 'loading' || s === 'checking') && r.is_dry_run ? mine(r.stuck_job ? 'waits' : 'now') : mine('ok');
    const moved = checked.tone !== 'ok' ? mine('') : s === 'ready' ? mine('now') : s === 'done' ? mine('ok') : s === 'undone' ? mine('passed') : mine(r.stuck_job ? 'waits' : 'now');
    if (r.is_pull && own().waits && !r.since_at) return pullPath(r, checked.tone, moved.tone);
    return [{ id: 'in', name: r.is_pull ? t('move.step.pull', 'Pull') : t('brief.path.file', 'File'), ...read }, { id: 'trial', name: t('move.step.check', 'Check'), ...checked }, { id: 'move', name: t('setup.page.import', 'Import'), ...moved }];
  });
  private tried = 0;
  protected override days(first: boolean) { this.tried = 0; return super.days(first); }
  private readonly parts = signal<{ waits?: Type<unknown>; counts?: Type<unknown> }>({});
  protected readonly waits = computed(() => this.parts().waits);
  protected readonly counts = computed(() => (this.check()?.own ? this.parts().counts : undefined));
  protected readonly went = (run: ImportRun) => this.plan.update(p => ({ ...p!, run }));
  protected readonly left = () => this.discard();
  protected readonly about = computed(() => { const r = this.run(); return r?.state === 'receiving' ? own().about?.(r) ?? '' : ''; });

  constructor() {
    super();
    effect(() => {
      const p = this.plan();
      if (p?.run.state !== 'mapping' || p.problems || this.tried === p.run.id || !this.map()) return;
      this.tried = p.run.id;
      untracked(() => this.start(true));
    });
    effect(() => {
      const part = this.run()?.is_held ? 'waits' : this.check()?.own ? 'counts' : undefined;
      if (part && !this.parts()[part]) untracked(() => own()[part]?.().then(it => this.parts.update(all => ({ ...all, [part]: it }))));
    });
  }

  protected readonly leaves = signal<Stays[]>([]);
  protected ask() {
    this.undoing.set(true);
    return this.setup.undoLeaves(this.run()!.id).then(all => this.leaves.set(all), e => this.toasts.show(refusal(e).lines[0].text));
  }
  protected counted(object: string) { return !own().uncounted?.includes(object); }
  protected stays(all: Stays[]) {
    const what = all.filter(s => this.counted(s.object)), n = what.reduce((sum, s) => sum + s.records, 0);
    return n && t('brief.undo.stays', '{n, plural, one {{what} stays, with all that came on it: somebody worked there since, or something of yours rests on it.} other {{what} stay, with all that came on them: somebody worked there since, or something of yours rests on them.}}', { n, what: list(what.map(s => `${num(s.records)} ${this.said(s.object, s.records)}`)) });
  }
  private said(object: string, n: number) {
    if (object === 'activity') return t('brief.comments', '{n, plural, one {comment} other {comments}}', { n });
    if (object === 'file') return t('brief.files', '{n, plural, one {file} other {files}}', { n });
    const o = this.api.object(object);
    return ((n === 1 ? o?.label : o?.plural_label) ?? object).toLowerCase();
  }
  protected objectOf(n: Noted) { return this.check()?.objects.find(o => o.source === n.object)?.object ?? n.object; }
  // What was said on a row goes by the row's id and a digest of it.
  idOf = (n: Noted) => n.source_id.replace(/ [0-9a-f]{12}$/, '');
  protected kindOf(n: Noted, many = 1) {
    if (n.object.startsWith('setup/')) return plainName(n.object.slice(6)).toLowerCase();
    const object = this.check()?.objects.find(o => o.source === n.object)?.object; return object ? this.said(object, many) : '';
  }

  protected override async start(dry: boolean) {
    this.saving.set(true);
    this.startFailed.set('');
    try {
      const run = await this.setup.loadImport(this.run()!.id, dry, false, this.keepOn(), dry ? this.map() : undefined);
      this.plan.update(p => ({ ...p!, run, mapping: dry ? this.map()! : p!.mapping }));
      this.looked.set(undefined);
      this.check.set(undefined);
    } catch (e) {
      this.startFailed.set(refusal(e).lines.map(l => l.text).join(' '));
      this.toasts.show(this.startFailed());
      await this.overtaken(e);
    } finally {
      this.saving.set(false);
    }
  }
  protected async stop() {
    this.saving.set(true);
    try {
      const run = await this.setup.stopImport(this.run()!.id);
      this.plan.update(p => ({ ...p!, run }));
    } catch (e) {
      this.toasts.show(refusal(e).lines[0].text);
    } finally {
      this.saving.set(false);
    }
  }
  protected async give(u: UserMap, to: number) {
    if (this.run()?.state === 'done') {
      if (to) await this.setup.handWaiting(this.run()!.id, u.source, to).then(plan => this.plan.set(plan), e => this.toasts.show(refusal(e).lines[0].text));
      return;
    }
    const next: Mapping = structuredClone(this.map()!);
    next.users = this.plan()!.mapping.users.map(x => (x.source === u.source ? { ...x, to: to || undefined, is_chosen: true } : x));
    this.map.set(next);
    await this.start(true);
  }
}
