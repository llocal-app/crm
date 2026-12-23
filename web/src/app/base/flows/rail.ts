import { NgTemplateOutlet } from '@angular/common';
import { Component, computed, inject } from '@angular/core';
import { Api, linkedApps } from '../api';
import { parts, slot, t } from '../i18n';
import { Add, Glyph, Late, Tile } from '../marks/marks';
import { Hold } from '../marks/hold';
import { Pop } from '../marks/pop';
import { Done, skipped } from '../setup/api';
import { FlowDraft, isElse } from './draft';
import { asItIs, groups, kind, kinds, verbOf } from './kinds';
import { FlowIf } from './if';
import { linesIn, linesOf, valuesSaid } from './lines';
import { FlowMatch } from './match';
import { FlowStart } from './start';
import { FlowStep, Said } from './step';
import { FlowTerms } from './terms';
import { Branch, Place, Row, spliced } from './tree';
import { Word, Words, asks, need, vowel, when } from './words';

@Component({
  selector: 'app-flow-rail',
  imports: [Add, FlowIf, FlowMatch, FlowStart, FlowStep, FlowTerms, Glyph, Hold, Late, NgTemplateOutlet, Pop, Tile, Words],
  host: { style: 'display:contents' },
  template: `
    @let s = draft.spec()!;
    @let open = draft.open();
    <ol class="fw-rail">
      @if (open === 'terms') {<li class="fw-step open fw-terms"><span class="fw-node"><app-i m="owner" [s]="18" /></span><div class="fw-card"><button type="button" class="fw-line" aria-expanded="true" (click)="draft.toggle('terms')"><span class="fw-s"><b>{{ t('flow.terms', 'How it acts') }}</b></span><app-i m="folds" [s]="16" [b]="true" /></button><app-flow-terms><ng-container *ngTemplateOutlet="top; context: { $implicit: t('flow.terms', 'How it acts') }" /></app-flow-terms></div></li>}
      <li class="fw-step" [class.open]="open === 'when'" [class.bad]="draft.badAt('trigger') || draft.badAt('object')">
        <span class="fw-node dark" [title]="t('flow.node_when', 'When: how the flow starts')" (click)="draft.toggle('when')"><app-i m="when" [s]="18" /></span>
        <div class="fw-card">
          <button type="button" class="fw-line" [attr.aria-expanded]="open === 'when'" (click)="draft.toggle('when')"><span class="fw-k">{{ t('flow.when_promise', 'When') }}</span>
            <span class="fw-s">@if (draft.object(); as o) {<span class="fw-o"><app-tile [object]="o.name" size="xs" /><b>{{ t('flow.page.a_record', '{vowel, select, yes {An} other {A}} {object}', { vowel: vowel(o.label), object: o.label.toLowerCase() }) }}</b></span>}<app-words [words]="whenWords()" /></span>
            <app-i [m]="open === 'when' ? 'folds' : 'opens'" [s]="16" [b]="true" /></button>
          @if (open === 'when') {<app-flow-start><ng-container *ngTemplateOutlet="top; context: { $implicit: t('flow.when_promise', 'When') }" /></app-flow-start>}
        </div>
      </li>

      @if (s.criteria || s.match || open === 'if') {
        <li class="fw-step" [class.open]="open === 'if'" [class.bad]="draft.under(['criteria', 'match']).length">
          <span class="fw-node" [title]="t('flow.node_if', 'If: only when its condition holds')" (click)="draft.toggle('if')"><app-i [m]="'if'" [s]="18" /></span>
          <div class="fw-card">
            <button type="button" class="fw-line" [attr.aria-expanded]="open === 'if'" (click)="draft.toggle('if')"><span class="fw-k">{{ t('flow.branch', 'If') }}</span><span class="fw-s"><app-words [words]="ifWords()" /></span><span class="fw-else">{{ t('flow.page.else_stop', 'else stop') }}</span><app-i [m]="open === 'if' ? 'folds' : 'opens'" [s]="16" [b]="true" /></button>
            @if (draft.tried()?.[0]?.step === -1) {<p class="fw-would stop"><app-i m="blocks" [s]="14" />{{ draft.tried()![0].did }}</p>}
            @if (open === 'if') {
              <div class="fs" appHold>
                <ng-container *ngTemplateOutlet="top; context: { $implicit: t('flow.branch', 'If') }" />
                @if (becomesHint(); as h) {<p class="fw-hint" role="status"><app-i m="when" [s]="14" /><span>{{ ifWord(h) }}</span><button type="button" class="btn sm" (click)="toBecomes(h)">{{ onlyWord(h) }}</button></p>}
                @if (draft.object(); as o) {<app-flow-if inputId="fw-if" [label]="t('flow.branch', 'If')" [object]="o" [changes]="!asItIs(s.trigger)" [formula]="s.criteria" [match]="s.match ?? []" (changed)="draft.edit({ criteria: $event.formula, match: $event.match.length ? $event.match : undefined })" (checked)="draft.check('criteria', $event, true)" [fields]="draft.fields()" [said]="saidIn('criteria', 'match')" [ok]="readsWell('criteria', s.criteria)" />}
                @else {<app-flow-match [all]="s.match ?? []" [said]="saidIn('', 'match')" (changed)="draft.edit({ match: $event.length ? $event : undefined })" />}
                <div class="fs-f"><span class="grow"></span><button type="button" class="btn quiet sm" (click)="draft.edit({ criteria: '', match: undefined }); draft.open.set(null)"><app-i m="delete" [s]="16" />{{ t('common.remove', 'Remove') }}</button></div>
              </div>
            }
          </div>
        </li>
      } @else {
        <li class="fw-gap"><button type="button" (click)="draft.open.set('if')"><app-add>{{ t('flow.step.only_if', 'Only if') }}</app-add></button>@if (s.object && !stopping()) {<button type="button" (click)="draft.edit({ stop_when: '' }); draft.open.set('stop')"><app-add>{{ t('flow.stop_when', 'Stop when') }}</app-add></button>}</li>
      }
      @if (s.object && stopping()) {
        <li class="fw-step" [class.open]="open === 'stop'" [class.bad]="draft.under(['stop_when', 'stop_match']).length">
          <span class="fw-node" [title]="t('flow.node_stop', 'Stop when: a run under way ends once its record meets this')" (click)="draft.toggle('stop')"><app-i m="blocks" [s]="18" /></span>
          <div class="fw-card">
            <button type="button" class="fw-line" [attr.aria-expanded]="open === 'stop'" (click)="draft.toggle('stop')"><span class="fw-k">{{ t('flow.stop_when', 'Stop when') }}</span><span class="fw-s"><app-words [words]="stopWords()" /></span><app-i [m]="open === 'stop' ? 'folds' : 'opens'" [s]="16" [b]="true" /></button>
            @if (open === 'stop') {
              <div class="fs" appHold>
                <ng-container *ngTemplateOutlet="top; context: { $implicit: t('flow.stop_when', 'Stop when') }" />
                <app-flow-if inputId="fw-stop" [label]="t('flow.stop_when', 'Stop when')" [object]="draft.object()!" [kinds]="false" [formula]="s.stop_when ?? ''" [match]="s.stop_match ?? []" (changed)="draft.edit({ stop_when: $event.formula, stop_match: $event.match.length ? $event.match : undefined })" (checked)="draft.check('stop_when', $event, false)" [fields]="draft.fields()" [said]="saidIn('stop_when', 'stop_match')" [ok]="readsWell('stop_when', s.stop_when)" />
                <p class="meta fw-else-how">{{ t('flow.stop_how', 'A run under way ends once its record meets this: as the record is saved, as an activity is logged on it, and before each step. What it did stays done.') }}</p>
                <div class="fs-f"><span class="grow"></span><button type="button" class="btn quiet sm" (click)="draft.edit({ stop_when: undefined, stop_match: undefined }); draft.open.set(null)"><app-i m="delete" [s]="16" />{{ t('common.remove', 'Remove') }}</button></div>
              </div>
            }
          </div>
        </li>
      } @else if (s.object && (s.criteria || s.match || open === 'if')) {
        <li class="fw-gap"><button type="button" (click)="draft.edit({ stop_when: '' }); draft.open.set('stop')"><app-add>{{ t('flow.stop_when', 'Stop when') }}</app-add></button></li>
      }
      <ng-container *ngTemplateOutlet="list; context: { $implicit: draft.tree().rows }" />
      <li class="fw-addrow">
        <button type="button" class="fw-add" #ab aria-haspopup="menu" (click)="into = []; adder.toggle(ab)"><span class="fw-node dash"><app-i m="add" [s]="18" /></span>{{ t('flow.page.add', 'Add a step') }}</button>
        @if (draft.said()['steps']; as e) {<app-late>{{ e.text }}</app-late>}
      </li>
    </ol>

    <ng-template #list let-rows>
      @for (r of $any(rows); track $index; let n = $index) {
        @let st = r.step;
        @let i = r.i;
        @let k = kind(st.do);
        @if (st.on && $any(rows)[n - 1]?.step.on !== st.on) {<li class="fw-fork"><span class="fw-node sm"><app-i [m]="'if'" [s]="14" /></span><span>{{ forkWord(st.on) }}</span></li>}
        <li class="fw-step" [class.sub]="!!st.on" [class.open]="open === i && (st.do !== 'if' || !draft.way())" [class.bad]="bad(r)" [class.todo]="!bad(r) && !!draft.lack(r)" [class.off]="st.off" [class.over]="over === r" draggable="true" (dragstart)="$event.stopPropagation(); dragged = r" (dragend)="dragged = over = undefined" (dragover)="hover($event, r)" (drop)="drop($event, r)">
          <span class="fw-node" [title]="draft.lack(r) || t('flow.node_step', 'Step {n}: {kind}', { n: i + 1, kind: k.verb })" (click)="draft.toggle(i)"><app-i [m]="k.glyph" [s]="18" /><span class="fw-num" aria-hidden="true">{{ i + 1 }}</span></span>
          <div class="fw-card">
            <div class="fw-line">
              <button type="button" class="vgrip" [attr.aria-label]="t('flow.page.move_step', 'Move step {n} with the arrow keys', { n: i + 1 })" (keydown)="moveKey($event, r, $any(rows).length)"><app-i m="drag" [s]="14" /></button>
              <button type="button" class="fw-open" [attr.aria-expanded]="open === i" [attr.aria-label]="t('flow.node_step', 'Step {n}: {kind}', { n: i + 1, kind: k.verb })" (click)="draft.toggle(i)"><span class="fw-k">{{ t('flow.page.then', 'Then') }}<small class="fw-kn">@for (p of stepN; track $index) {@if (p.slot) {<span class="fw-numk">{{ i + 1 }}</span>} @else {{{ p.text }}}}</small></span>
                <span class="fw-s"><b>{{ verbOf(st) }}</b>@if (st.off) {<span class="chip fw-off">{{ t('pipelines.off', 'Off') }}</span>}@if (st.do === 'if') {<app-words [words]="draft.wayWords(r, r.ways[0].way)" />} @else {<app-words [words]="draft.words()[i]" />}@if ((st.if || st.match?.length) && st.do !== 'branch') {<span class="fw-if"><span>{{ t('flow.page.if', 'if') }}</span><app-words [words]="onlyIf(r)" /></span>}</span>
                <app-i [m]="open === i ? 'folds' : 'opens'" [s]="16" [b]="true" /></button>
            </div>
            @if (st.do === 'ask' && i === 0 && ['changed', 'made_or_changed', 'field_becomes'].includes(s.trigger)) {<p class="meta fw-holds"><app-i m="blocks" [s]="14" />{{ t('flow.page.holds', 'Holds the change until answered') }}</p>}
            @if (!bad(r) && still(r); as x) {<p class="fw-would todo"><app-i m="warns" [s]="14" />{{ x }}</p>}
            @if (failedHere(r); as f) {<p class="fw-would bad"><app-late>{{ f.fix || f.error }}</app-late></p>}
            @for (d of triedAt(i); track $index) {<p class="fw-would" [class.bad]="d.error || d.wrong" [class.skip]="!!skipped(d)">@if (d.error) {<app-late>{{ t('flow.page.would_refuse', 'It would be refused: “{why}”', { why: d.error }) }}</app-late>} @else if (d.wrong) {<app-late>{{ didSay(d) }}</app-late>} @else {<app-i [m]="skipped(d) ? 'more' : 'then'" [s]="14" [b]="true" />{{ didSay(d) }}}</p>}
            @if (open === i && st.do !== 'if') {<app-flow-step appHold [step]="st" [spec]="draft.scope(r)" [row]="r" [picks]="draft.picks()" [said]="saidOf(i)" [read]="draft.read()['steps.' + i + '.if'] ?? ''" [after]="afterOf($any(rows), n)" (stepChange)="draft.setStep(r, $event)" (removed)="draft.remove(r)" (typed)="draft.check('steps.' + i + '.if', $event, false, r.object)"><ng-container *ngTemplateOutlet="top; context: { $implicit: k.verb }" /></app-flow-step>}
            @if (open === i && st.do === 'if' && !draft.way()) {<ng-container *ngTemplateOutlet="way; context: { $implicit: r, w: 0 }" />}
          </div>
          @if (r.rows) {<div class="fw-in"><ol class="fw-rail"><ng-container *ngTemplateOutlet="list; context: { $implicit: r.rows }" /><ng-container *ngTemplateOutlet="more; context: { $implicit: [...r.at, 'steps'], label: t('flow.add_each', 'Add for each') }" /></ol></div>}
          @for (b of r.ways ?? []; track $index; let w = $index) {
            @if (w) {
              <div class="fw-way" [class.open]="open === i && draft.way() === w"><span class="fw-node sm"><app-i [m]="'if'" [s]="14" /></span><div class="fw-card">
                <button type="button" class="fw-line" [attr.aria-expanded]="open === i && draft.way() === w" (click)="draft.toggle(i, w)"><span class="fw-s"><b>{{ isElse(b.way) ? t('flow.else', 'Else') : t('flow.else_if', 'Else if') }}</b>@if (!isElse(b.way)) {<app-words [words]="draft.wayWords(r, b.way)" />}</span><app-i [m]="open === i && draft.way() === w ? 'folds' : 'opens'" [s]="16" [b]="true" /></button>
                @if (open === i && draft.way() === w) {<ng-container *ngTemplateOutlet="way; context: { $implicit: r, w }" />}
              </div></div>
            }
            <div class="fw-in"><ol class="fw-rail"><ng-container *ngTemplateOutlet="list; context: { $implicit: b.rows }" /><ng-container *ngTemplateOutlet="more; context: { $implicit: [...b.at, 'steps'], label: isElse(b.way) ? t('flow.add_else', 'Add to Else') : w ? t('flow.add_else_if', 'Add to Else if') : t('flow.add_if', 'Add to If') }" /></ol></div>
          }
          @if (st.do === 'if') {<div class="fw-gap fw-ways"><button type="button" (click)="addWay(r, false)"><app-add>{{ t('flow.else_if', 'Else if') }}</app-add></button>@if (!hasElse(r)) {<button type="button" (click)="addWay(r, true)"><app-add>{{ t('flow.else', 'Else') }}</app-add></button>}</div>}
        </li>
      }
    </ng-template>

    <ng-template #top let-title><header class="fs-top"><b>{{ title }}</b><button type="button" class="btn quiet sm icon" [attr.aria-label]="t('common.close', 'Close')" (click)="draft.open.set(null)"><app-i m="close" [s]="16" [b]="true" /></button></header></ng-template>
    <ng-template #more let-at let-label="label"><li class="fw-addrow"><button type="button" class="fw-add sm" #ib aria-haspopup="menu" (click)="into = $any(at); adder.toggle(ib)"><span class="fw-node dash sm"><app-i m="add" [s]="14" /></span>{{ label }}</button></li></ng-template>

    <ng-template #way let-r let-w="w">
      @let y = $any(r).step.ways[w];
      <div class="fs" appHold>
        <ng-container *ngTemplateOutlet="top; context: { $implicit: w ? (isElse(y) ? t('flow.else', 'Else') : t('flow.else_if', 'Else if')) : t('flow.branch', 'If') }" />
        @if (!isElse(y)) {
          @let at = wayAt(r, w);
          @if (api.object($any(r).object); as o) {<app-flow-if inputId="fw-way" [rows]="1" [label]="t('flow.branch', 'If')" [object]="o" [formula]="y.if ?? ''" [match]="y.match ?? []" (changed)="setWay(r, w, { if: $event.formula, match: $event.match.length ? $event.match : undefined })" (checked)="draft.check(at + '.if', $event, false, $any(r).object)" [fields]="fieldsOf(r)" [said]="saidIn(at + '.if', at + '.match')" [ok]="readsWell(at + '.if', y.if)" />}
          @else {<app-flow-match [all]="y.match ?? []" [said]="saidIn('', at + '.match')" (changed)="setWay(r, w, { match: $event.length ? $event : undefined })" />}
          @if (draft.said()[at]; as e) {<app-late>{{ e.text }}</app-late>}
        } @else {<p class="meta">{{ t('flow.else_about', 'What runs when nothing above it held.') }}</p>}
        <div class="fs-f"><span class="grow"></span><button type="button" class="btn quiet sm" (click)="dropWay(r, w)"><app-i m="delete" [s]="16" />{{ t('common.remove', 'Remove') }}</button></div>
      </div>
    </ng-template>

    <app-pop #adder role="menu" [label]="t('flow.page.add', 'Add a step')" look="cmenu fw-kinds" [fits]="true">
      @for (g of offered(); track g[0]) {<div class="fw-kg" role="group" [attr.aria-label]="g[0]"><p class="cmenu-head" aria-hidden="true">{{ g[0] }}</p>@for (k of g[1]; track k.do) {@if (!(['wait', 'ask', 'each'].includes(k.do) && inEach())) {<button type="button" role="menuitem" (click)="draft.add(k.do, into)"><app-i [m]="k.glyph" [s]="18" />{{ k.add }}</button>}}</div>}
    </app-pop>
  `,
})
export class FlowRail {
  protected readonly draft = inject(FlowDraft);
  protected readonly api = inject(Api);
  protected readonly t = t;
  protected readonly kind = kind;
  protected readonly verbOf = verbOf;
  protected readonly vowel = vowel;
  protected readonly asItIs = asItIs;
  protected readonly skipped = skipped;
  protected readonly didSay = didSay;
  protected readonly stepN = parts('flow.step_n', 'Step {n}', { n: slot('n') });
  protected into: Place = [];
  protected dragged?: Row;
  protected over?: Row;

  protected readonly offered = computed(() => {
    const object = this.draft.spec()?.object, about = ['assign', 'comment', 'watch', 'unwatch', 'set', 'clone', 'link', 'unlink', 'delete', 'ask'];
    const all = kinds().filter(k => !k.old && (k.do !== 'elsewhere' || linkedApps().length) && (!k.app || linkedApps().some(a => a.slug === k.app)) && (object || !about.includes(k.do)) && (!k.on || k.on.includes(object ?? '')));
    return groups().map(g => [g[1], all.filter(k => k.group === g[0])] as const);
  });
  protected inEach() { return this.into.length > 0 && this.draft.tree().all.some(r => r.step.do === 'each' && r.at.every((x, n) => this.into[n] === x)); }

  protected readonly whenWords = computed(() => when(this.api, this.draft.spec()!, this.draft.names()));
  private wanted(words: Word[]) { return words.length ? words : [need(t('flow.say_condition', 'Write the condition'))]; }
  protected readonly ifWords = computed(() => this.wanted(asks(this.api, this.draft.spec()!.object, { if: this.draft.spec()!.criteria, match: this.draft.spec()!.match }, this.draft.names())));
  protected readonly stopping = computed(() => this.draft.spec()!.stop_when !== undefined || !!this.draft.spec()!.stop_match);
  protected readonly stopWords = computed(() => this.wanted(asks(this.api, this.draft.spec()!.object, { if: this.draft.spec()!.stop_when, match: this.draft.spec()!.stop_match }, this.draft.names())));
  /** What was said of a condition: of its formula at '', and of each of the rest at its number. */
  protected saidIn(formula: string, match: string): Said {
    const all = this.draft.said(), inner = Object.entries(all).filter(([k]) => k.startsWith(match + '.')).map(([k, v]) => [k.slice(match.length + 1), v]);
    return { ...Object.fromEntries(inner), ...(all[formula] ? { '': all[formula] } : {}) };
  }
  protected readsWell(at: string, formula: string | undefined) { return formula && this.draft.read()[at] === formula ? t('formula.reads_well', 'Reads well') : ''; }
  protected onlyIf(r: Row) { return asks(this.api, r.object, r.step, this.draft.names()); }
  protected readonly isElse = isElse;
  protected hasElse(r: Row) { return (r.ways?.length ?? 0) > 1 && isElse(r.ways!.at(-1)!.way); }
  protected fieldsOf(r: Row) { return this.api.object(r.object ?? '')?.fields ?? []; }
  protected wayAt(r: Row, w: number) { return `steps.${r.i}.ways.${w}`; }

  protected addWay(r: Row, otherwise: boolean) {
    const ways = r.step.ways!, end = this.hasElse(r) ? ways.length - 1 : ways.length;
    this.draft.setStep(r, { ...r.step, ways: spliced(ways, end, 0, otherwise ? { steps: [] } : { if: '', steps: [] }) });
    this.draft.way.set(end);
    this.draft.open.set(otherwise ? null : r.i);
  }
  protected setWay(r: any, w: number, patch: object) { this.draft.setStep(r, { ...r.step, ways: r.step.ways.map((y: object, n: number) => (n === w ? { ...y, ...patch } : y)) }); }
  protected dropWay(r: Row, w: number) {
    if (!w) return this.draft.remove(r);
    this.draft.setStep(r, { ...r.step, ways: spliced(r.step.ways!, w, 1) });
    this.draft.open.set(null);
  }

  protected still(r: Row) { const x = this.draft.lacking(r); return x?.noun ? t('flow.step_still_needs', 'Still needs {what}', { what: x.v }) : x?.v ?? ''; }
  protected failedHere(r: Row) { return this.draft.failure()?.next_step === r.i ? this.draft.failure() : undefined; }
  protected triedAt(i: number) { return this.draft.tried()?.filter(d => d.step === i) ?? []; }
  protected bad(r: Row) { return !!this.failedHere(r) || Object.keys(this.draft.said()).some(k => k === `steps.${r.i}` || k.startsWith(`steps.${r.i}.`)) || this.triedAt(r.i).some(d => d.error || d.wrong); }
  protected saidOf(i: number): Said {
    const at = `steps.${i}`;
    return Object.fromEntries(Object.entries(this.draft.said()).filter(([k]) => k === at || k.startsWith(at + '.')).map(([k, v]) => [k.slice(at.length + 1), v]));
  }
  protected afterOf(rows: Row[], n: number) {
    const before = rows.slice(0, n).map(r => r.step);
    return { ask: before.some(s => s.do === 'ask'), branch: before.some(s => s.do === 'branch') };
  }
  protected forkWord(on: string) { return { approved: t('flow.if_approved', 'If approved'), rejected: t('flow.if_rejected', 'If rejected'), yes: t('flow.if_yes', 'If it holds'), no: t('flow.if_no', 'Otherwise') }[on] ?? on; }

  protected hover(e: Event, r: Row) {
    if (!this.dragged) return;
    e.preventDefault();
    e.stopPropagation();
    this.over = r;
  }
  protected drop(e: Event, r: Row) {
    e.stopPropagation();
    if (this.dragged && this.dragged !== r) this.draft.move(this.dragged, r.at);
    this.dragged = this.over = undefined;
  }
  protected moveKey(e: KeyboardEvent, r: Row, count: number) {
    const n = r.at.at(-1) as number, to = e.key === 'ArrowUp' ? n - 1 : e.key === 'ArrowDown' ? n + 2 : -1;
    if (to < 0 || to > count) return;
    e.preventDefault();
    this.draft.move(r, [...r.at.slice(0, -1), to]);
    const now = this.draft.tree().all.find(x => x.at.length === r.at.length && x.at.at(-1) === (to > n ? n + 1 : to) && x.at.slice(0, -1).join() === r.at.slice(0, -1).join())!.i;
    setTimeout(() => document.querySelectorAll<HTMLElement>('.fw-rail .fw-line .vgrip')[now]?.focus());
  }

  protected readonly becomesHint = computed(() => {
    const s = this.draft.spec(), o = this.draft.object();
    if (!s || !o || !['changed', 'made_or_changed'].includes(s.trigger)) return undefined;
    const held = s.criteria.trim() ? linesIn(this.api, o, s.criteria) : linesOf(this.api, o, s.match ?? []), l = held?.lines[0], f = o.fields.find(x => x.name === l?.field);
    if (!l || !f || l.test !== 'is' || !l.value.length || !['stage', 'picklist'].includes(f.type) || held!.lines.length > 1 || (s.criteria.trim() ? s.match : linesOf(this.api, o, s.match ?? []).others)?.length) return undefined;
    return { field: f.name, label: f.label, value: l.value, said: valuesSaid(this.api, f, l.value) };
  });
  protected ifWord(h: { label: string; said: string }) { return t('flow.runs_while', 'It runs at every save while {field} is {value}.', { field: h.label, value: h.said }); }
  protected onlyWord(h: { label: string; said: string }) { return t('flow.only_when_moves', 'Only when it changes to {value}', { value: h.said }); }
  protected toBecomes(h: { field: string; value: unknown[] }) {
    this.draft.edit({ trigger: 'field_becomes', trigger_detail: { field: h.field, value: h.value }, criteria: '', match: undefined });
    this.draft.check('criteria', '', true);
    this.draft.open.set('when');
  }
}

export const didSay = (d: Done) => (d.said ? t(d.said.key, d.did ?? '', d.said.args) : d.did ?? '');
