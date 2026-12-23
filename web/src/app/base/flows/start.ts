import { NgComponentOutlet, NgTemplateOutlet } from '@angular/common';
import { Component, computed, inject, signal } from '@angular/core';
import { Toasts } from '../../ui';
import { Api, Field, refusal } from '../api';
import { hourOf } from '../format';
import { Typed } from '../form/typed';
import { parts, slot, t } from '../i18n';
import { Face, Glyph, Info, Late } from '../marks/marks';
import { FlowInput, FlowSpec, SetupApi } from '../setup/api';
import { ShownOnce } from '../setup/outside';
import { Choose } from './choose';
import { FlowDraft } from './draft';
import { activities, own, ownTrigger, runsFor, settles, triggers } from './kinds';
import { kindOf, picks, valuesOf } from './lines';
import { Every, Times, dayName, detailed, simple } from './times';

@Component({
  selector: 'app-flow-start',
  imports: [Choose, Face, Glyph, Info, Late, NgComponentOutlet, NgTemplateOutlet, ShownOnce, Typed],
  host: { class: 'fs' },
  template: `
    <ng-content />
    @let s = draft.spec()!;
        <div class="fs-two">
          <div class="field"><label for="fw-o">{{ t('flow.page.about', 'About') }}</label><select id="fw-o" [disabled]="!!s.id" [title]="s.id ? t('flow.page.object_kept', 'A flow’s object can’t change: make a new flow') : ''" (change)="draft.edit({ object: $any($event.target).value || undefined, trigger: $any($event.target).value ? (s.trigger === 'time_of_day' ? 'made' : s.trigger) : 'time_of_day', trigger_detail: {}, steps: [] })"><option value="">{{ t('flow.page.no_record', 'No record') }}</option>@for (o of objects(); track o.name) {<option [value]="o.name" [selected]="s.object === o.name">{{ o.plural_label }}</option>}</select><ng-container *ngTemplateOutlet="bad; context: { $implicit: 'object' }" /></div>
        </div>
          <div class="field"><span class="field-label" id="fw-t">{{ s.object ? t('flow.page.starts', 'Starts when it') : t('flow.page.starts_alone', 'Starts') }}</span>
            @if (choosing()) {
              <div class="fs-starts" role="radiogroup" aria-labelledby="fw-t" [class.invalid]="draft.badAt('trigger')">
                @for (x of triggerList(); track x[0]) {<button type="button" role="radio" class="chip" [class.on]="s.trigger === x[0]" [attr.aria-checked]="s.trigger === x[0]" (click)="start(x[0])">{{ x[1] }}</button>}
              </div>
            } @else {
              <div class="fs-starts"><span class="chip on">{{ startSaid() }}</span><button type="button" id="fw-other" class="btn quiet sm" (click)="choosing.set(true)">{{ t('flow.page.other_start', 'Change') }}</button></div>
            }
            <ng-container *ngTemplateOutlet="bad; context: { $implicit: 'trigger' }" />
          </div>
        @switch (s.trigger) {
          @case ('field_becomes') {
            @let bf = becoming();
            <div class="fs-two">
              <div class="field"><label for="fw-f">{{ t('flow.page.field', 'Field') }}</label><select id="fw-f" [class.invalid]="draft.badAt('trigger_detail.field')" (change)="draft.detail({ field: $any($event.target).value, value: undefined, from: undefined })"><option value="">{{ t('in.choose', 'Choose') }}</option>@for (x of changeable(); track x.name) {<option [value]="x.name" [selected]="s.trigger_detail.field === x.name">{{ x.label }}</option>}</select><ng-container *ngTemplateOutlet="bad; context: { $implicit: 'trigger_detail.field' }" /></div>
              @if (bf && picked(api, bf)) {
                <div class="field"><span class="field-label">{{ several(bf) ? t('flow.page.loses', 'Loses') : t('flow.page.from', 'From') }}</span><app-choose [object]="draft.object()!" [field]="bf" [values]="held(s.trigger_detail.from)" [none]="t('flow.page.any', 'Anything')" [label]="t('flow.page.from', 'From')" [invalid]="draft.badAt('trigger_detail.from')" (changed)="draft.detail({ from: $event.length ? $event : undefined })" /><ng-container *ngTemplateOutlet="bad; context: { $implicit: 'trigger_detail.from' }" /></div>
                <div class="field"><span class="field-label">{{ several(bf) ? t('flow.page.gets', 'Gets') : t('flow.page.becomes', 'Becomes') }}</span><app-choose [object]="draft.object()!" [field]="bf" [values]="held(s.trigger_detail.value)" [none]="t('flow.page.any', 'Anything')" [label]="t('flow.page.becomes', 'Becomes')" [invalid]="draft.badAt('trigger_detail.value')" (changed)="draft.detail({ value: $event.length ? $event : undefined })" /><ng-container *ngTemplateOutlet="bad; context: { $implicit: 'trigger_detail.value' }" /></div>
              } @else {
                <div class="field"><label for="fw-v">{{ t('flow.page.becomes', 'Becomes') }}</label>
                  @if (bf?.type === 'checkbox') {<select id="fw-v" [class.invalid]="draft.badAt('trigger_detail.value')" (change)="draft.detail({ value: $any($event.target).value || undefined })"><option value="">{{ t('flow.page.any', 'Anything') }}</option>@for (x of yesNo; track x[0]) {<option [value]="x[0]" [selected]="s.trigger_detail.value + '' === x[0]">{{ x[1] }}</option>}</select>}
                  @else {<input id="fw-v" [type]="bf && kindOf(api, bf) === 'date' ? 'date' : 'text'" [placeholder]="t('flow.page.any', 'Anything')" [value]="s.trigger_detail.value ?? ''" [class.invalid]="draft.badAt('trigger_detail.value')" (input)="draft.detail({ value: $any($event.target).value || undefined })" />}
                  <ng-container *ngTemplateOutlet="bad; context: { $implicit: 'trigger_detail.value' }" />
                </div>
              }
            </div>
          }
          @case ('date_near') {
            <div class="fs-two">
              <div class="field"><label for="fw-d">{{ t('flow.page.date', 'Date') }}</label><select id="fw-d" [class.invalid]="draft.badAt('trigger_detail.field')" (change)="draft.detail({ field: $any($event.target).value })"><option value="">{{ t('in.choose', 'Choose') }}</option>@for (x of dates(); track x.name) {<option [value]="x.name" [selected]="s.trigger_detail.field === x.name">{{ x.label }}</option>}</select><ng-container *ngTemplateOutlet="bad; context: { $implicit: 'trigger_detail.field' }" /></div>
              <div class="field"><span class="field-label">{{ t('access.how_far', 'How far') }}</span><div class="fs-row"><input type="number" min="0" max="365" class="fs-n" [attr.aria-label]="t('flow.page.days', 'Days')" [typed]="abs(s.trigger_detail.days ?? 0)" (input)="draft.detail({ days: +$any($event.target).value * ((s.trigger_detail.days ?? 0) < 0 ? -1 : 1) })" />
                <div class="seg" role="radiogroup" [attr.aria-label]="t('flow.page.side', 'Before or after')">@for (b of sides(); track b[0]) {<button type="button" role="radio" [attr.aria-checked]="((s.trigger_detail.days ?? 0) < 0 ? -1 : 1) === b[0]" [class.on]="((s.trigger_detail.days ?? 0) < 0 ? -1 : 1) === b[0]" (click)="draft.detail({ days: abs(s.trigger_detail.days ?? 0) * +b[0] || +b[0] })">{{ b[1] }}</button>}</div></div><ng-container *ngTemplateOutlet="bad; context: { $implicit: 'trigger_detail.days' }" /></div>
            </div>
            <div class="field"><label for="fw-h">{{ t('flow.page.at', 'At') }}</label><select id="fw-h" class="fs-h" (change)="draft.detail({ hour: +$any($event.target).value })">@for (h of hours; track h) {<option [value]="h" [selected]="(s.trigger_detail.hour ?? 0) === h">{{ hour(h) }}</option>}</select></div>
          }
          @case ('changed') {
            <div class="field"><span class="field-label" id="fw-cf">{{ t('flow.page.which_fields', 'Which fields') }}<app-info [text]="t('flow.page.which_about', 'None chosen is any of them.')" /></span>
              <div class="fs-starts" role="group" aria-labelledby="fw-cf" [class.invalid]="draft.badAt('trigger_detail.fields')">@for (f of s.trigger_detail.fields ?? []; track f) {<span class="chip on">{{ labelOf(f) }}<button type="button" class="x" [attr.aria-label]="t('flow.page.drop_field', 'Drop {field}', { field: labelOf(f) })" (click)="pick(f)"><app-i m="close" [s]="12" [b]="true" /></button></span>}
                <select class="chip" [attr.aria-label]="t('flow.page.add_field', 'Add a field')" (change)="pick($any($event.target).value); $any($event.target).value = ''"><option value="">{{ t('flow.page.add_field', 'Add a field') }}</option>@for (x of draft.object()?.fields ?? []; track x.name) {@if ((!x.is_read_only || x.type === 'stage') && !s.trigger_detail.fields?.includes(x.name)) {<option [value]="x.name">{{ x.label }}</option>}}</select></div><ng-container *ngTemplateOutlet="bad; context: { $implicit: 'trigger_detail.fields' }" /></div>
          }
          @case ('assigned') {
            @if (who().length > 1) {<div class="field"><label for="fw-as">{{ t('flow.page.field', 'Field') }}</label><select id="fw-as" (change)="draft.detail({ field: $any($event.target).value === 'owner_id' ? undefined : $any($event.target).value })">@for (x of who(); track x.name) {<option [value]="x.name" [selected]="(s.trigger_detail.field ?? 'owner_id') === x.name">{{ x.label }}</option>}</select></div>}
          }
          @case ('linked') {<ng-container *ngTemplateOutlet="ties" />}
          @case ('unlinked') {<ng-container *ngTemplateOutlet="ties" />}
          @case ('time_of_day') {
            @let x = times();
            <div class="field"><span class="field-label" id="fw-ev">{{ t('flow.times.every', 'Every') }}</span>
              <div class="seg fs-seg" role="radiogroup" aria-labelledby="fw-ev">@for (e of everies; track e[0]) {<button type="button" role="radio" [class.on]="x.every === e[0]" [attr.aria-checked]="x.every === e[0]" (click)="time({ every: e[0], line: e[0] === 'cron' ? cronOf(x) : '' })">{{ e[1] }}</button>}</div></div>
            @if (x.every === 'week') {<div class="fs-starts" role="group" [attr.aria-label]="t('flow.times.on_days', 'On')">@for (d of week; track d) {<button type="button" role="checkbox" class="chip" [class.on]="x.days.includes(d)" [attr.aria-checked]="x.days.includes(d)" (click)="toggleDay(d)">{{ dayName(d) }}</button>}</div>}
            <div class="fs-row">
              @if (x.every === 'month') {<div class="field"><label for="fw-dm">{{ t('flow.times.on_day', 'On day') }}</label><input id="fw-dm" type="number" min="1" max="31" class="fs-n" [value]="x.day" (change)="time({ day: +$any($event.target).value || 1 })" /></div>}
              @if (x.every === 'hour') {<div class="field"><label for="fw-mi">{{ t('flow.times.past', 'Minutes past') }}</label><input id="fw-mi" type="number" min="0" max="59" class="fs-n" [value]="x.minute" (change)="time({ minute: +$any($event.target).value })" /></div>}
              @else if (x.every === 'cron') {<div class="field"><label for="fw-cr">{{ t('flow.times.cron', 'Cron line') }}<app-info [text]="t('flow.times.cron_about', 'Minute, hour, day, month, weekday, in the company’s time zone: 30 9 * * 1-5 is half past nine on weekdays.')" /></label><input id="fw-cr" class="mono" [value]="x.line" [class.invalid]="draft.badAt('trigger_detail.cron')" (input)="draft.detail({ cron: $any($event.target).value })" /><ng-container *ngTemplateOutlet="bad; context: { $implicit: 'trigger_detail.cron' }" /></div>}
              @else {<div class="field"><label for="fw-h">{{ t('flow.page.at', 'At') }}</label><input id="fw-h" type="time" class="fs-h" [value]="pad(x.hour) + ':' + pad(x.minute)" (change)="time({ hour: +$any($event.target).value.slice(0, 2), minute: +$any($event.target).value.slice(3, 5) })" /></div>}
            </div>
            @if (s.object) {<label class="fs-chk"><input type="checkbox" [checked]="!!s.trigger_detail.since" (change)="draft.detail({ since: $any($event.target).checked || undefined })" />{{ t('flow.times.since', 'Only what changed since the last time') }}</label>}
          }
          @case ('called') {
            @if (address(); as a) {<app-shown-once [label]="t('flow.address_once', 'Its address, shown this once')" [secret]="a" (done)="address.set('')" />}
            @else if (s.id) {<button type="button" class="btn fs-self" (click)="makeAddress()"><app-i m="link" [s]="16" />{{ t('flow.address_new', 'Make a new address') }}</button><p class="meta fw-else-how">{{ t('flow.address_about', 'Whoever has it can start the flow by a POST of JSON. A new one takes the place of the last.') }}</p>}
            @else {<p class="meta fw-else-how">{{ t('flow.address_after', 'Its address is made once the flow is saved.') }}</p>}
          }
          @case ('set_up') {
            <div class="field"><span class="field-label" id="fw-su">{{ t('flow.set.which', 'Of these') }}<app-info [text]="t('flow.set.about', 'None chosen is any of them. What somebody keeps to themselves starts nothing.')" /></span>
              <div class="fs-starts" role="group" aria-labelledby="fw-su" [class.invalid]="draft.badAt('trigger_detail.kinds')">@for (k of settles(); track k[0]) {<button type="button" role="checkbox" class="chip" [class.on]="!!s.trigger_detail.kinds?.includes(k[0])" [attr.aria-checked]="!!s.trigger_detail.kinds?.includes(k[0])" (click)="toggleKind(k[0])">{{ k[1] }}</button>}</div></div>
          }
          @case ('activity') {
            <div class="field"><span class="field-label" id="fw-k">{{ t('flow.kinds_label', 'Of these kinds') }}<app-info [text]="t('flow.kinds_about', 'None chosen is any of them. Mail kept to one person, and mail from a mailbox’s past brought in, starts nothing.')" /></span>
              <div class="fs-starts" role="group" aria-labelledby="fw-k" [class.invalid]="draft.badAt('trigger_detail.kinds')">@for (k of activities(); track k[0]) {<button type="button" role="checkbox" class="chip" [class.on]="!!s.trigger_detail.kinds?.includes(k[0])" [attr.aria-checked]="!!s.trigger_detail.kinds?.includes(k[0])" (click)="toggleKind(k[0])">{{ k[1] }}</button>}</div></div>
            <div class="field"><label for="fw-wd">{{ t('flow.says_any', 'Saying any of') }}<app-info [text]="t('flow.says_about', 'Whole words or phrases, in any case, in its subject or its own new words: cancel is not in cancellation. None: whatever it says.')" /></label>
              <div class="fs-words" [class.invalid]="draft.badAt('trigger_detail.words')">@for (w of s.trigger_detail.words ?? []; track $index) {<span class="chip">{{ w }}<button type="button" class="x" [attr.aria-label]="t('flow.drop_word', 'Drop {word}', { word: w })" (click)="dropWord($index)"><app-i m="close" [s]="12" [b]="true" /></button></span>}
                <input id="fw-wd" #wd [placeholder]="t('flow.word_eg', 'A word, then Enter')" (keydown.enter)="$event.preventDefault(); addWord(wd)" (keydown.,)="$event.preventDefault(); addWord(wd)" (blur)="addWord(wd)" /></div></div>
            <div class="field"><span class="field-label" id="fw-al">{{ t('flow.at_least_label', 'How many') }}<app-info [text]="like.counted()" /></span>
              <div class="fs-row fs-many" role="group" aria-labelledby="fw-al">@for (p of atLeast(); track $index) {
                @if (p.slot === 'n') {<input type="number" min="1" max="100" class="fs-n" [attr.aria-label]="t('flow.at_least', 'At least')" [typed]="s.trigger_detail.at_least ?? ''" [class.invalid]="draft.badAt('trigger_detail.at_least')" (input)="draft.detail({ at_least: +$any($event.target).value || undefined, days: +$any($event.target).value ? s.trigger_detail.days || 7 : undefined })" />}
                @else if (p.slot === 'days') {<input type="number" min="1" max="365" class="fs-n" [attr.aria-label]="t('flow.in_days', 'in days')" [disabled]="!s.trigger_detail.at_least" [typed]="s.trigger_detail.days ?? ''" (input)="draft.detail({ days: +$any($event.target).value || undefined })" />}
                @else {<span class="meta">{{ p.text }}</span>}
              }</div></div>
          }
          @case ('by_hand') {
            <p class="meta fw-else-how">{{ t('flow.hand_how', 'Only when someone runs it: Run a flow, in a record’s menu or on a list’s selection.') }}</p>
            <div class="field"><span class="field-label">{{ t('flow.inputs', 'Asks for') }}<app-info [text]="t('flow.inputs_about', 'Whoever runs it is asked these first. A step reads one as {name}.', { name: inputName })" /></span>
              @for (q of s.trigger_detail.inputs ?? []; track $index; let i = $index) {
                <div class="fs-row fs-ask"><input [attr.aria-label]="t('flow.input_label', 'What is asked')" [placeholder]="t('flow.input_label', 'What is asked')" [value]="q.label" [class.invalid]="draft.badAt('trigger_detail.inputs.' + i)" (input)="ask(i, { label: $any($event.target).value, name: nameOf($any($event.target).value, i) })" />
                  <select [attr.aria-label]="t('flow.input_kind_label', 'Its kind')" (change)="ask(i, { kind: $any($event.target).value })">@for (k of inputKinds; track k[0]) {<option [value]="k[0]" [selected]="q.kind === k[0]">{{ k[1] }}</option>}</select>
                  <label class="fs-chk"><input type="checkbox" [checked]="!!q.needed" (change)="ask(i, { needed: $any($event.target).checked || undefined })" />{{ t('flow.input_needed', 'Needed') }}</label>
                  <button type="button" class="btn quiet sm icon" [attr.aria-label]="t('flow.input_drop', 'Don’t ask this')" (click)="ask(i)"><app-i m="close" [s]="14" [b]="true" /></button>
                  @if (q.kind === 'choice') {<input class="fs-wide" [attr.aria-label]="t('flow.input_choices', 'Its choices, a comma between them')" [placeholder]="t('flow.input_choices', 'Its choices, a comma between them')" [value]="(q.choices ?? []).join(', ')" (change)="ask(i, { choices: listed($any($event.target).value) })" />}</div>
              }
              <button type="button" class="btn quiet sm fs-more" (click)="draft.detail({ inputs: [...(s.trigger_detail.inputs ?? []), { name: 'input_' + ((s.trigger_detail.inputs?.length ?? 0) + 1), label: '', kind: 'text' }] })"><app-i m="add" [s]="14" [b]="true" />{{ t('flow.input_add', 'Ask for something') }}</button></div>
          }
          @default {<ng-container *ngComponentOutlet="ownStart()?.part ?? null; inputs: { at: draft }" />}
        }
        @if (s.object) {
          <div class="field"><span class="field-label" id="fw-r">{{ t('flow.runs_label', 'Runs for a record') }}<app-info [text]="t('flow.runs_about', 'Each time its start is met; once ever; or at most once a calendar day or week. Run by hand, it keeps to this too.')" /></span>
            <div class="fs-starts" role="radiogroup" aria-labelledby="fw-r" [class.invalid]="draft.badAt('runs')">@for (r of runsFor(); track r[0]) {<button type="button" role="radio" class="chip" [class.on]="(s.runs ?? 'each') === r[0]" [attr.aria-checked]="(s.runs ?? 'each') === r[0]" (click)="draft.edit({ runs: r[0] === 'each' ? undefined : $any(r[0]) })">{{ r[1] }}</button>}</div></div>
          <div class="field"><span class="field-label" id="fw-rb">{{ t('flow.run_by_label', 'Run by hand by') }}<app-info [text]="t('flow.run_by_about', 'Admins always may. Whoever else holds a role ticked here may run it on records they may change.')" /></span>
            <div class="fs-starts" role="group" aria-labelledby="fw-rb" [class.invalid]="draft.badAt('run_by')"><span class="chip on" aria-disabled="true">{{ t('flow.admins', 'Admins') }}</span>@for (r of runRoles(); track r.name) {<button type="button" role="checkbox" class="chip" [class.on]="!!s.run_by?.includes(r.name)" [attr.aria-checked]="!!s.run_by?.includes(r.name)" (click)="toggleRole(r.name)">{{ r.title }}</button>}@for (g of picks().access?.teams ?? []; track g.id) {<button type="button" role="checkbox" class="chip" [class.on]="!!s.run_by_teams?.includes(g.id)" [attr.aria-checked]="!!s.run_by_teams?.includes(g.id)" (click)="toggleTeam(g.id)"><app-face [name]="g.name" size="sm" [team]="true" />{{ g.name }}</button>}</div></div>
        }
    @for (e of rest(); track e) {<app-late>{{ e }}</app-late>}
    <ng-template #bad let-at>@if (draft.said()[at]; as e) {<app-late>{{ e.text }}</app-late>}</ng-template>
    <ng-template #ties><div class="field"><label for="fw-tie">{{ t('flow.step.link_as', 'As') }}</label><input id="fw-tie" list="fw-ties" [placeholder]="t('flow.page.any', 'Anything')" [value]="s.trigger_detail.value ?? ''" (input)="draft.detail({ value: $any($event.target).value || undefined })" /><datalist id="fw-ties">@for (x of tied; track x) {<option [value]="x"></option>}</datalist></div></ng-template>
  `,
})
export class FlowStart {
  protected readonly draft = inject(FlowDraft);
  protected readonly api = inject(Api);
  private readonly setup = inject(SetupApi);
  private readonly toasts = inject(Toasts);
  protected readonly t = t;
  protected readonly activities = activities;
  protected readonly settles = settles;
  protected readonly runsFor = runsFor;
  protected readonly dayName = dayName;
  protected readonly like = own().words;
  protected readonly tied = own().ties ?? [];
  protected readonly inputName = '{{input.why}}';
  protected readonly abs = Math.abs;
  protected readonly hours = Array.from({ length: 24 }, (_, i) => i);
  protected readonly week = [1, 2, 3, 4, 5, 6, 0];
  protected readonly address = signal('');
  protected readonly picks = this.draft.picks;
  protected hour(h: number) { return hourOf(h * 60); }
  protected pad(n: number) { return String(n).padStart(2, '0'); }
  protected sides(): [number, string][] { return [[1, t('flow.page.days_before', 'days before')], [-1, t('flow.page.days_after', 'days after')]]; }
  protected atLeast() { return parts('flow.at_least_in', 'At least {n} in {days} days', { n: slot('n'), days: slot('days') }); }
  protected readonly everies: [Every, string][] = [['hour', t('flow.times.k_hour', 'Hour')], ['day', t('flow.times.k_day', 'Day')], ['week', t('flow.times.k_week', 'Week')], ['month', t('flow.times.k_month', 'Month')], ['cron', t('flow.times.k_cron', 'Cron')]];
  protected readonly inputKinds: [FlowInput['kind'], string][] = [['text', t('flow.input.text', 'Text')], ['number', t('flow.input.number', 'A number')], ['date', t('flow.input.date', 'A day')], ['yes', t('flow.input.yes', 'Yes or no')], ['choice', t('flow.input.choice', 'A choice')]];
  protected readonly objects = computed(() => (this.api.cat()?.objects ?? []).filter(o => o.kind === 'record'));
  protected readonly dates = computed(() => (this.draft.object()?.fields ?? []).filter(f => ['date', 'datetime'].includes(this.api.kind(f))));
  protected readonly who = computed(() => (this.draft.object()?.fields ?? []).filter(f => f.lookup === 'user' && !['created_by', 'updated_by'].includes(f.name)));
  protected readonly triggerList = computed(() => triggers(this.draft.spec()?.object, !!this.draft.spec()?.within?.length));
  protected readonly ownStart = computed(() => ownTrigger(this.draft.spec()?.trigger ?? ''));
  protected readonly runRoles = computed(() => (this.picks().access?.roles ?? []).filter(r => r.name !== 'admin'));
  protected readonly times = computed(() => simple(this.draft.spec()!.trigger_detail));
  protected readonly kindOf = kindOf;
  protected readonly picked = picks;
  protected readonly yesNo: [string, string][] = [['true', t('common.yes', 'Yes')], ['false', t('common.no', 'No')]];
  protected readonly choosing = signal(!this.draft.spec()!.id && this.draft.spec()!.trigger === 'made' && !this.draft.spec()!.steps.length);
  protected readonly startSaid = computed(() => this.triggerList().find(x => x[0] === this.draft.spec()!.trigger)?.[1] ?? this.draft.spec()!.trigger);
  protected readonly changeable = computed(() => (this.draft.object()?.fields ?? []).filter(x => (!x.is_read_only || x.type === 'stage') && x.type !== 'rank' && kindOf(this.api, x) !== 'words'));
  protected readonly becoming = computed(() => this.draft.object()?.fields.find(x => x.name === this.draft.spec()!.trigger_detail.field));
  protected several(f: Field) { return kindOf(this.api, f) === 'many'; }
  /** A status said by its name is the one of that name. */
  protected held(v: unknown): unknown[] {
    const f = this.becoming(), all = f?.type === 'stage' ? valuesOf(this.api, this.draft.object()!, f) : undefined;
    return (Array.isArray(v) ? v : v == null || v === '' ? [] : [v]).map(one => all?.find(x => x.label === one || String(x.value) === String(one))?.value ?? one);
  }
  private readonly shown = ['object', 'trigger', ...['field', 'from', 'value', 'days', 'fields', 'cron'].map(x => 'trigger_detail.' + x)];
  protected readonly rest = computed(() => Object.entries(this.draft.said()).filter(([k]) => ['trigger_detail', 'runs', 'run_by', 'run_by_teams'].some(p => k === p || k.startsWith(p + '.')) && !this.shown.includes(k)).map(([, v]) => v.text));
  protected start(trigger: string) {
    if (this.draft.spec()!.trigger !== trigger) this.draft.edit({ trigger, trigger_detail: this.starts(trigger) });
    this.choosing.set(false);
    setTimeout(() => document.getElementById('fw-other')?.focus());
  }

  protected starts(trigger: string): FlowSpec['trigger_detail'] { return trigger === 'date_near' ? { days: 1, hour: 9 } : trigger === 'time_of_day' ? { hour: 9, minute: 0 } : {}; }
  protected labelOf(field: string) { return this.draft.object()?.fields.find(f => f.name === field)?.label ?? field; }
  protected time(patch: Partial<Times>) { this.draft.detail(detailed({ ...this.times(), ...patch })); }
  protected cronOf(x: Times) { const d = detailed(x); return d.cron ?? `${d.minute ?? 0} ${d.hour ?? 0} * * *`; }
  protected toggleDay(d: number) { this.time({ days: this.flip(this.times().days, d) }); }
  private flip<T>(all: T[] | undefined, one: T): T[] { return all?.includes(one) ? all.filter(x => x !== one) : [...(all ?? []), one]; }
  protected pick(field: string) { if (field) this.draft.detail({ fields: this.flip(this.draft.spec()!.trigger_detail.fields, field) }); }
  protected toggleKind(k: string) { this.draft.detail({ kinds: this.flip(this.draft.spec()!.trigger_detail.kinds, k) }); }
  protected addWord(input: HTMLInputElement) {
    const w = input.value.trim(), now = this.draft.spec()!.trigger_detail.words ?? [];
    input.value = '';
    if (w && !now.some(x => x.toLowerCase() === w.toLowerCase())) this.draft.detail({ words: [...now, w] });
  }
  protected dropWord(i: number) { this.draft.detail({ words: (this.draft.spec()!.trigger_detail.words ?? []).filter((_, j) => j !== i) }); }
  protected toggleRole(role: string) { this.draft.edit({ run_by: this.flip(this.draft.spec()!.run_by, role) }); }
  protected toggleTeam(team: number) { this.draft.edit({ run_by_teams: this.flip(this.draft.spec()!.run_by_teams, team) }); }
  protected ask(i: number, patch?: Partial<FlowInput>) { this.draft.detail({ inputs: (this.draft.spec()!.trigger_detail.inputs ?? []).flatMap((q, n) => (n !== i ? [q] : patch ? [{ ...q, ...patch }] : [])) }); }
  protected nameOf(label: string, i: number) { return label.normalize('NFD').toLowerCase().replace(/[^a-z0-9]+/g, '_').replace(/^[^a-z]+|_+$/g, '').slice(0, 40) || `input_${i + 1}`; }
  protected listed(text: string) { return text.split(',').map(x => x.trim()).filter(Boolean); }
  protected async makeAddress() {
    try {
      this.address.set((await this.setup.flowAddress(this.draft.spec()!.id!)).address);
    } catch (e) {
      this.toasts.show(refusal(e).lines[0].text);
    }
  }
}
