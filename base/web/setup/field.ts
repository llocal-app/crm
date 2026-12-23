import { Component, ElementRef, computed, effect, inject, input, output, signal, untracked, viewChild } from '@angular/core';
import { Router } from '@angular/router';
import { Api, Field, Obj, Value, refusal } from '../api';
import { Dialog } from '../form/form';
import { Glyph, Info, Needs, Phrase, Req, StageMark, Swatch } from '../marks/marks';
import { AccessSettings, Checked, Conversion, FieldSpec, SetupApi } from './api';
import { FormulaBox, labelled } from './formula';
import { SeeAs, refWords } from './see-as';
import { insertable } from './rules';
import { Kind, TypeMark, common, gives, kindOf, rest, typeOf } from './types';
import { Toasts } from '../../ui';
import { brief, dayIn, minuteOf, num, pct, wall } from '../format';
import { bold, parts, t } from '../i18n';
import { madeField } from '../record/fresh';
import { partOf } from '../parts';
import { own } from './kind';

let kept: { at: string; form: Form; place: number; type: string } | undefined;

type Right = 'hidden' | 'see' | 'change';
const rank: Record<Right, number> = { hidden: 0, see: 1, change: 2 };
type Draft = Value & { was?: string };
const eve = () => `${wall().getFullYear()}-12-18`;
const colors = ['', 'v1', 'v2', 'v3'];
const roleTitle = (r: string) => r.charAt(0).toUpperCase() + r.slice(1);

interface Form {
  label: string; help: string; type: string; scope: string; lookup: string; ondelete: string; values: Draft[]; controlling: string;
  formula: string; gives: string; format: string; rollObject: string; rollLookup: string; rollFn: string; rollField: string; rollFilter: string;
  required: 'no' | 'always' | 'stage'; stage: number | null; unique: boolean; tracked: boolean; indexed: boolean; fallback: string; rights: Record<string, Right>;
}

@Component({
  selector: 'app-field-panel',
  imports: [Dialog, FormulaBox, Glyph, Info, Needs, Phrase, Req, SeeAs, StageMark, Swatch, TypeMark],
  host: { class: 'card nf3', role: 'dialog', '[attr.aria-label]': 'field() ? field()!.label : "New field"', '(keydown.escape)': 'escape($event)' },
  template: `
    <div class="nf3-h">
      <h2>@if (field(); as f) {{{ f.label }}} @else {{{ t('setup.field.new', 'New field') }}}</h2>
      <button type="button" class="btn quiet sm icon" [attr.aria-label]="t('common.close', 'Close')" (click)="leave()"><app-i m="close" /></button>
    </div>
    @if (asking()) {
      <div class="card nf3-ask" role="alertdialog" [attr.aria-label]="t('setup.field.ask_close', 'Close without saving?')">
        <p><b>{{ t('setup.field.ask_close', 'Close without saving?') }}</b></p>
        <p class="meta">{{ t('setup.field.ask_kept', 'What you typed stays here until you choose.') }}</p>
        <div class="nf3-f"><button type="button" class="btn quiet" (click)="leave()">{{ t('setup.field.discard', 'Close it') }}</button><button type="button" class="btn" #keepOn (click)="asking.set(false)">{{ t('setup.field.keep_editing', 'Keep editing') }}</button></div>
      </div>
    }
    @if (field() && access() && !api.cat()?.alone && step() === 'form') {<app-see-as [object]="object()" [field]="field()!.name" [access]="access()!" [soon]="soon()" />}

    @if (step() === 'type' || step() === 'retype') {
      <div class="nf3-types" role="radiogroup" [attr.aria-label]="t('setup.field.kind', 'Type')">
        @for (k of common; track k.type) {
          <button type="button" class="ty" role="radio" [attr.aria-checked]="pickedType() === k.type" [class.on]="pickedType() === k.type" [disabled]="step() === 'retype' && !retypable(k.type)" (click)="chooseType(k)"><app-tg [type]="k.type" />{{ k.label }}</button>
        }
      </div>
      @if (more() || rest.some(k => k.type === pickedType())) {
        <div class="ty-chips" role="radiogroup" [attr.aria-label]="t('setup.field.more_types', 'More types')">
          @for (k of rest; track k.type) {
            @if (step() === 'type' || retypable(k.type)) {
              <button type="button" class="chip" role="radio" [attr.aria-checked]="pickedType() === k.type" [class.on]="pickedType() === k.type" (click)="chooseType(k)"><app-tg [type]="k.type" />{{ k.label }}</button>
            }
          }
        </div>
      } @else {
        <button type="button" class="ty-more" (click)="more.set(true)">{{ t('setup.field.more', '{n} more', { n: rest.length }) }}<app-i m="opens" [s]="12" [b]="true" /></button>
      }
      @if (step() === 'retype') {
        @if (conversion(); as c) {
          <div class="conv" [class.ok]="c.in_place || !c.lost" role="status">
            @if (c.in_place) {
              <p><app-i m="done" [s]="16" [b]="true" /><b>{{ t('setup.field.in_place', 'Changes in place') }}</b></p><p class="meta">{{ t('setup.field.in_place_why', 'Every value stays as it is.') }}</p>
            } @else {
              <p class="conv-n"><app-phrase [of]="parts('setup.field.converts', '{n} of {all, plural, one {# value} other {# values}} convert', { n: bold(c.values - c.lost), all: c.values })" /></p>
              <span class="conv-bar" role="img" [attr.aria-label]="(c.values - c.lost) + ' of ' + c.values + ' convert'"><i [style.width.%]="c.values ? ((c.values - c.lost) / c.values) * 100 : 100"></i></span>
              @if (c.lost) {
                <p class="meta">{{ t('setup.field.lost', 'These stay with the old field, which waits 30 days in the Recycle Bin:') }}</p>
                <ul class="conv-ex">@for (x of c.examples; track $index) {<li><s>{{ x.value }}</s><span class="meta">{{ x.count }} {{ x.count === 1 ? 'record' : 'records' }}</span></li>}</ul>
              }
              @if (c.picklist_values?.length) {<p class="meta">{{ t('setup.field.its_values', 'Its values: {values}', { values: some(c.picklist_values!) }) }}</p>}
            }
          </div>
        } @else if (pickedType() !== field()?.type) {
          <div class="conv" role="status" [attr.aria-label]="t('setup.field.reading', 'Reading the values')"><span class="skel" style="width:60%"></span><span class="skel" style="width:100%;height:8px"></span></div>
        }
      }
      @if (problem()) {<p class="form-error" role="alert"><app-i m="late" [s]="18" />{{ problem() }}</p>}
      <div class="nf3-f">
        @if (step() === 'retype') {
          <button type="button" class="btn quiet" (click)="step.set('form'); conversion.set(undefined)">{{ t('common.back', 'Back') }}</button>
          <button type="button" class="btn primary" [disabled]="!conversion() || busy()" (click)="retype()">{{ t('setup.field.change_to', 'Change to {type, lower}', { type: kindOf(pickedType()).label }) }}</button>
        } @else {
          <button type="button" class="btn quiet hide-phone" (click)="leave()">{{ t('common.cancel', 'Cancel') }}</button>
          <button type="button" class="btn primary" [disabled]="!pickedType()" (click)="step.set('form')">{{ t('common.next', 'Next') }}</button>
        }
      </div>
    } @else {
      <div class="nf3-form">
        <div class="ty-row">
          <span class="ty-now"><app-tg [type]="form().type" />{{ kindOf(form().type).label }}</span>
          @if (!field()) {
            <button type="button" class="btn quiet sm" (click)="step.set('type')">{{ t('setup.field.change', 'Change') }}</button>
          } @else if (field()!.is_custom && retypable('text', true)) {
            <button type="button" class="btn quiet sm" (click)="startRetype()">{{ t('setup.field.change_type', 'Change type') }}</button>
          }
        </div>
        @if (fills(); as c) {<p class="nf3-md"><app-i m="then" [s]="16" />{{ t('setup.field.converts_to', 'Convert copies it to the new {object, lower}’s {field}', c) }}</p>}
        <div class="field"><label [for]="id + 'l'">{{ t('setup.field.label', 'Label') }}</label><input [id]="id + 'l'" #first [value]="form().label" (input)="set('label', $any($event.target).value)" [class.invalid]="said('label')" /></div>
        @if (field(); as f) {
          <p class="nf3-api"><span class="meta">{{ t('setup.field.api_name', 'API name') }}</span><code #api>{{ f.name }}</code>
            <button type="button" class="btn quiet sm" [attr.aria-label]="t('setup.fields.copy_api_of', 'Copy the API name {name}', { name: f.name })" (click)="copyName(f.name, api)">@switch (copied()) {
              @case ('yes') {<app-i m="done" [s]="14" [b]="true" /><span role="status">{{ t('setup.field.copied', 'Copied') }}</span>}
              @case ('no') {<app-i m="late" [s]="14" [b]="true" /><span role="status">{{ t('setup.field.not_copied', 'Not copied') }}</span>}
              @default {<app-i m="copy" [s]="14" />{{ t('setup.field.copy', 'Copy') }}}
            }</button></p>
        }
        @if (shared(); as both) {
          <div class="field"><span class="field-label">{{ t('setup.field.for', 'For') }}</span>
            <div class="seg" role="radiogroup" [attr.aria-label]="t('setup.field.for', 'For')">
              @for (s of [...both.on, both.name]; track s) {<button type="button" role="radio" [attr.aria-checked]="form().scope === s" [class.on]="form().scope === s" (click)="set('scope', s)">{{ api.object(s)?.plural_label ?? t('setup.field.both', 'Both') }}</button>}
            </div>
          </div>
        }

        @if (linked() && (!field() || form().ondelete)) {
          @if (!field()) {
            <div class="field"><label [for]="id + 'k'">{{ t('setup.field.points', 'Points at') }}</label>
              <select [id]="id + 'k'" [value]="form().lookup" (change)="set('lookup', $any($event.target).value)"><option value="">{{ t('setup.field.pick_object', 'Choose an object') }}</option>@for (o of targets(); track o.name) {<option [value]="o.name">{{ o.label }}</option>}</select>
            </div>
          }
          <div class="field"><span class="field-label" [id]="id + 'od'">{{ t('setup.field.on_delete', 'When the {object} it points at is deleted', { object: (api.object(form().lookup)?.label ?? t('setup.field.record', 'record')).toLowerCase() }) }}</span>
            @if (form().type === 'master_detail') {
              <p class="nf3-md"><app-i m="lookup" [s]="16" />{{ t('setup.field.master_detail', 'Master-detail: this record belongs to it, goes to the Recycle Bin with it and comes back with it.') }}</p>
            } @else if (field()) {
              <p class="nf3-md">{{ ondeleteSaid(form().ondelete) }}</p>
            } @else {
              <div class="seg od" role="radiogroup" [attr.aria-labelledby]="id + 'od'">
                @for (d of ondeletes; track d[0]) {<button type="button" role="radio" [attr.aria-checked]="form().ondelete === d[0]" [class.on]="form().ondelete === d[0]" (click)="set('ondelete', d[0])">{{ d[1]() }}</button>}
              </div>
              @if (form().ondelete === 'cascade') {<span class="meta">{{ t('setup.field.cascade_said', 'It goes to the Recycle Bin with what it points at, and comes back with it.') }}</span>}
            }
          </div>
        }
        @switch (form().type) {
          @case ('formula') {
            <div class="field"><label [for]="id + 'f'">{{ t('setup.type.formula', 'Formula') }}<app-info [text]="t('setup.field.formula_about', 'A field goes in by its label without its spaces (Budget left as BudgetLeft), or with a press on it below. Functions are those of Salesforce: IF, AND, TODAY, TEXT, ROUND and more.')" /></label>
              <app-formula [inputId]="id + 'f'" [rows]="3" help="value" [value]="form().formula" (valueChange)="set('formula', $event)" [fields]="insertable()" [error]="check()?.error" [pos]="check()?.pos" [ok]="check()?.gives ? t('setup.field.gives_is', 'Gives {type}', { type: givesWord(form().gives) }) : ''" />
            </div>
            @if (!field()) {
              <div class="field"><span class="field-label">{{ t('setup.field.gives', 'Gives') }}</span>
                <div class="seg wrap" role="radiogroup" [attr.aria-label]="t('setup.field.gives', 'Gives')">@for (g of gives; track g.value) {<button type="button" role="radio" [attr.aria-checked]="form().gives === g.value" [class.on]="form().gives === g.value" (click)="set('gives', g.value)">{{ g.label }}</button>}</div>
              </div>
            }
          }
          @case ('rollup') {
            @if (!field()) {
              <div class="field"><label [for]="id + 'r'">{{ t('setup.field.of', 'Of') }}</label>
                <select [id]="id + 'r'" [value]="form().rollObject + '.' + form().rollLookup" (change)="rollFrom($any($event.target).value)"><option value=".">{{ t('setup.field.pick_records', 'Choose records') }}</option>@for (c of children(); track c.object + c.lookup) {<option [value]="c.object + '.' + c.lookup">{{ c.label }}</option>}</select>
              </div>
              <div class="field"><span class="field-label">{{ t('setup.field.what', 'What') }}</span>
                <div class="seg" role="radiogroup" [attr.aria-label]="t('setup.field.what', 'What')">@for (fn of rollFns(); track fn[0]) {<button type="button" role="radio" [attr.aria-checked]="form().rollFn === fn[0]" [class.on]="form().rollFn === fn[0]" (click)="set('rollFn', fn[0])">{{ fn[1] }}</button>}</div>
              </div>
              @if (form().rollFn !== 'count') {
                <div class="field"><label [for]="id + 'rf'">{{ t('formula.field', 'Field') }}</label>
                  <select [id]="id + 'rf'" [value]="form().rollField" (change)="set('rollField', $any($event.target).value)"><option value="">{{ t('setup.field.pick_field', 'Choose a field') }}</option>@for (f of summable(); track f.name) {<option [value]="f.name">{{ f.label }}</option>}</select>
                </div>
              }
              <div class="field"><label [for]="id + 'rw'">{{ t('setup.field.only_where', 'Only where') }}<app-info [text]="onlyAbout()" /></label>
                <input [id]="id + 'rw'" class="mono" [value]="form().rollFilter" (input)="set('rollFilter', $any($event.target).value)" [placeholder]="t('setup.field.every_record', 'Every record')" />
              </div>
            }
          }
          @case ('auto_number') {
            @if (!field()) {
              <div class="field"><label [for]="id + 'n'">{{ t('setup.field.format', 'Format') }}<app-info [text]="t('setup.field.format_about', 'Zeros in braces are the number: {pattern} gives P-0001, P-0002.', { pattern: 'P-{0000}' })" /></label><input [id]="id + 'n'" class="mono" [value]="form().format" (input)="set('format', $any($event.target).value)" /></div>
            }
          }
        }

        @if (picklist()) {
          <div class="field"><span class="field-label">{{ t('setup.field.values', 'Values') }}</span>
            <ul class="vals" role="list">
              @for (v of form().values; track $index; let i = $index) {
                <li [class.off]="!v.is_active" draggable="true" (dragstart)="drag = i" (dragover)="$event.preventDefault()" (drop)="drop(i)">
                  <button type="button" class="vgrip" [attr.aria-label]="t('setup.field.move_value', 'Move {name} up or down with the arrow keys', { name: v.label || t('setup.field.a_value', 'value') })" (keydown)="moveKey($event, i)"><app-i m="drag" [s]="16" /></button>
                  <button type="button" class="vsw" [attr.aria-label]="t('setup.field.colour_of', 'Colour of {name}', { name: v.label || t('setup.field.a_value', 'value') })" (click)="recolor(i)"><app-swatch [c]="v.color" /></button>
                  <input class="v" [value]="v.label" [attr.aria-label]="t('setup.field.value_n', 'Value {n}', { n: i + 1 })" (input)="relabel(i, $any($event.target).value)" (keydown.enter)="$event.preventDefault(); nextValue(i, $any($event.target))" />
                  @if (v.was && v.was !== v.label) {<span class="meta was-n" [title]="t('setup.field.was_why', 'Records with it keep it, under the new name')">{{ t('setup.field.was', 'was {name}', { name: v.was }) }}</span>}
                  @if (twin(i); as w) {<span class="vtwin" role="status"><app-i m="warns" [s]="14" />{{ t('setup.field.value_twin', 'Like {other}', { other: w }) }}</span>}
                  @if (field() && v.was) {
                    <button type="button" class="vx" [attr.aria-label]="t('setup.field.retire_one', '{on, select, yes {Retire} other {Bring back}} {name}', { on: v.is_active ? 'yes' : 'no', name: v.label })" [title]="v.is_active ? t('setup.field.retire_why', 'Retire: records keep it, nobody picks it again') : t('common.bring_back', 'Bring back')" (click)="retire(i)"><app-i [m]="v.is_active ? 'close' : 'undo'" [s]="12" [b]="true" /></button>
                  } @else {
                    <button type="button" class="vx" [attr.aria-label]="t('setup.field.remove_one', 'Remove {name}', { name: v.label || t('setup.field.a_value', 'value') })" (click)="drop(i, true)"><app-i m="close" [s]="12" [b]="true" /></button>
                  }
                </li>
              }
              <li class="add"><button type="button" (click)="addValue()"><app-i m="add" [s]="12" [b]="true" />{{ t('setup.field.value', 'Value') }}</button><span class="meta vkey"><app-swatch c="v1" />{{ t('setup.field.swatch_says', 'Press a square to colour a value') }}</span></li>
            </ul>
            @if (twins()) {<p class="meta vtwin-s" role="status">{{ t('setup.field.twins_said', 'Two values differ only in capitals or spaces. Both are kept if you save; remove one if it is a slip.') }}</p>}
          </div>
          @if (controls().length) {
            <div class="field"><label [for]="id + 'c'">{{ t('setup.field.shown_by', 'Values shown by') }}<app-info [text]="t('setup.field.shown_about', 'Pick a field, then tick which of these values show for each of its values.')" /></label>
              <select [id]="id + 'c'" [value]="form().controlling" (change)="set('controlling', $any($event.target).value)"><option value="">{{ t('setup.field.always_all', 'Always every value') }}</option>@for (c of controls(); track c.name) {<option [value]="c.name">{{ c.label }}</option>}</select>
            </div>
            @if (controller(); as c) {
              <div class="dep" role="table" [attr.aria-label]="t('setup.field.which_show', 'Which values show for each {field}', { field: c.label })">
                <div class="dep-r dep-h" role="row"><span role="columnheader"></span>@for (cv of activeOf(c); track cv.value) {<span role="columnheader" [title]="cv.label">{{ cv.label }}</span>}</div>
                @for (v of form().values; track $index; let i = $index) {
                  @if (v.is_active) {
                    <div class="dep-r" role="row"><span role="rowheader">{{ v.label }}</span>
                      @for (cv of activeOf(c); track cv.value) {<span role="cell"><input type="checkbox" [checked]="shows(v, cv.value)" [attr.aria-label]="v.label + ' when ' + c.label + ' is ' + cv.label" (change)="toggleWhen(i, cv.value)" /></span>}
                    </div>
                  }
                }
              </div>
            }
          }
        }

        @if (typed()) {
          <div class="field"><span class="field-label">{{ t('marks.required', 'Required') }}</span>
            <div class="seg" role="radiogroup" [attr.aria-label]="t('marks.required', 'Required')">
              <button type="button" role="radio" [attr.aria-checked]="form().required === 'no'" [class.on]="form().required === 'no'" [disabled]="owned()" (click)="set('required', 'no')">{{ t('common.no', 'No') }}</button>
              <button type="button" role="radio" [attr.aria-checked]="form().required === 'always'" [class.on]="form().required === 'always'" (click)="set('required', 'always')">{{ t('setup.field.req_always', 'Always') }}</button>
              @if (stages().length) {<button type="button" role="radio" [attr.aria-checked]="form().required === 'stage'" [class.on]="form().required === 'stage'" [disabled]="owned()" (click)="set('required', 'stage')">{{ t('setup.field.req_stage', 'From a stage') }}</button>}
            </div>
            @if (owned()) {<span class="meta">{{ t('setup.field.md_required', 'Always: each one belongs to its {object, lower}.', { object: api.object(form().lookup)?.label ?? t('setup.field.record', 'record') }) }}</span>}
            @if (form().required !== 'stage' && reminder(); as st) {<span class="meta nf3-why"><app-needs kind="reminds">{{ t('setup.field.reminder', '{stage} only reminds of it: set in Pipelines', { stage: st }) }}</app-needs></span>}
            @if (form().required === 'stage') {
              <div class="stagepicks" role="radiogroup" [attr.aria-label]="t('setup.field.which_stage', 'From which stage')">
                @for (s of stages(); track s.id) {<button type="button" class="chip" role="radio" [attr.aria-checked]="form().stage === s.id" [class.on]="form().stage === s.id" (click)="set('stage', s.id)"><app-stage [n]="api.dashes(s.id)" />{{ s.name }}</button>}
              </div>
            }
          </div>
          @if (uniqueable()) {
            <label class="nf3-sw"><span><app-i m="yes" [s]="16" [b]="true" />{{ t('setup.field.no_twins', 'No two the same') }}<app-info [text]="t('setup.field.no_twins_why', 'No two records may hold the same value.')" /></span><input type="checkbox" role="switch" class="swi" [checked]="form().unique" (change)="set('unique', $any($event.target).checked)" /></label>
          }
        }

        @if (!api.cat()?.alone && roles().length) {
          <div class="field"><span class="field-label">{{ typed() ? t('setup.field.who', 'Who may see and change it') : t('setup.field.who_sees', 'Who may see it') }}</span>
            @if (!typed()) {<span class="meta nf3-why">{{ t('setup.field.worked_out', 'It is worked out, so nobody changes it by hand.') }}</span>}
            <ul class="nf3-acc">
              <li><span>{{ t('access.admin', 'Admin') }}<span class="meta nf3-with">{{ t('setup.field.always', 'always') }}</span></span><span class="seg dim" [attr.aria-label]="typed() ? t('setup.field.admin_change', 'Admin: change, always') : t('setup.field.admin_see', 'Admin: see, always')"><span>{{ t('setup.field.hidden', 'Hidden') }}</span><span [class.on]="!typed()">{{ t('setup.field.see', 'See') }}</span>@if (typed()) {<span class="on">{{ t('setup.field.change', 'Change') }}</span>}</span></li>
              @for (r of roles(); track r) {
                @if (natural(r) === 'hidden') {
                  <li class="nf3-shut"><span>{{ roleTitle(r) }}<span class="meta nf3-with">{{ t('setup.field.cant_open', 'can’t open {plural, lower}', { plural: object().plural_label }) }}</span></span></li>
                } @else if (withOf(r); as w) {
                  <li><span>{{ roleTitle(r) }}<span class="meta nf3-with">{{ t('setup.field.with', 'with {field}', { field: w.label }) }}</span></span><span class="seg dim" [attr.aria-label]="t('setup.field.hidden_with', '{role}: hidden with {field}', { role: roleTitle(r), field: w.label })" [title]="t('setup.field.hidden_why', 'Hidden because {field} is hidden from {role}. It shows again when {field} does.', { field: w.label, role: roleTitle(r) })">@for (x of offered(r); track x) {<span [class.on]="x === 'hidden'">{{ x === 'hidden' ? t('setup.field.hidden', 'Hidden') : x === 'see' ? t('setup.field.see', 'See') : t('setup.field.change', 'Change') }}</span>}</span></li>
                } @else {
                  <li><span>{{ roleTitle(r) }}@if (typed() && natural(r) === 'see') {<span class="meta nf3-with">{{ t('setup.field.cant_change', 'can’t change {plural, lower}', { plural: object().plural_label }) }}</span>}</span>
                    <span class="seg" role="radiogroup" [attr.aria-label]="roleTitle(r)">
                      @for (w of offered(r); track w) {<button type="button" role="radio" [attr.aria-checked]="right(r) === w" [class.on]="right(r) === w" (click)="setRight(r, w)">{{ w === 'hidden' ? t('setup.field.hidden', 'Hidden') : w === 'see' ? t('setup.field.see', 'See') : t('setup.field.change', 'Change') }}</button>}
                    </span>
                  </li>
                  @if (leaks(r).length) {
                    <li class="nf3-leak" role="status"><span><app-i m="late" [s]="16" [b]="true" />{{ t('setup.field.leaks', '{role} still sees {fields}', { role: roleTitle(r), fields: refWords(leaks(r), object().name) }) }}</span>
                      <label class="nf3-also"><input type="checkbox" role="switch" class="swi" [checked]="!!alsoHide()[r]" [attr.aria-label]="t('setup.field.hide_from', 'Hide them from {role} too', { role: roleTitle(r) })" (change)="hideToo(r, $any($event.target).checked)" /><span>{{ t('setup.field.hide_too', 'Hide them too') }}</span></label>
                    </li>
                  }
                }
              }
            </ul>
          </div>
        }

        @if (typed()) {
          <label class="nf3-sw"><span><app-i m="history" [s]="16" />{{ t('setup.field.keep_history', 'Keep history') }}</span><input type="checkbox" role="switch" class="swi" [checked]="form().tracked" (change)="set('tracked', $any($event.target).checked)" /></label>
          <label class="nf3-sw"><span><app-i m="filters" [s]="16" />{{ t('audit.is_indexed', 'Filtered often') }}<app-info [text]="t('setup.field.indexed_about', 'Lists and reports that filter or sort by it answer faster: it is given an index, which is made in the background.')" /></span><input type="checkbox" role="switch" class="swi" [checked]="form().indexed" (change)="set('indexed', $any($event.target).checked)" /></label>
          <div class="field"><label [for]="id + 'd'">{{ t('setup.field.starts_as', 'Starts as') }}<app-info [text]="t('setup.field.starts_about', 'What a new record holds, unless someone types another. A formula starts with =, like =TODAY() + 30.')" /></label><input [id]="id + 'd'" [value]="form().fallback" (input)="set('fallback', $any($event.target).value)" [placeholder]="t('people.nothing', 'Nothing')" [class.invalid]="said('default_value')" /></div>
        }
        @if (!field() && object().sections?.length) {
          <div class="field"><span class="field-label">{{ t('setup.field.on_page', 'On the page') }}</span>
            <div class="nf3-page" role="radiogroup" [attr.aria-label]="t('setup.field.which_section', 'Which section it goes in')">
              @for (sec of object().sections; track sec.label; let si = $index) {
                <button type="button" role="radio" class="nf3-sec" [class.on]="place() === si" [attr.aria-checked]="place() === si" (click)="place.set(si)">
                  <b>{{ sec.label }}</b>
                  <span class="nf3-slots">@for (x of sec.fields.slice(0, 4); track x) {<i></i>}@if (place() === si) {<span class="chip need">{{ form().label || t('setup.field.new', 'New field') }}</span>}</span>
                </button>
              }
            </div>
          </div>
        }
        <div class="field"><label [for]="id + 'h'">{{ t('setup.field.help', 'Help') }}<app-info [text]="t('setup.field.help_about', 'Shown behind an (i) beside the field.')" /></label><input [id]="id + 'h'" [value]="form().help" (input)="set('help', $any($event.target).value)" [placeholder]="t('flow.none', 'None')" /></div>

        @if (sample()) {<div class="nf3-prev" [attr.aria-label]="t('setup.field.will_look', 'How it will look')"><span class="meta">{{ form().label || t('setup.field.label', 'Label') }}@if (form().required === 'always') {<app-req />}</span>@if (sample()) {<span class="pv" [attr.title]="check()?.sample_of ? t('setup.field.on_sample', 'On {name}', { name: check()!.sample_of }) : null">{{ sample() }}</span>}</div>}

        @if (problem()) {<p class="form-error" role="alert"><app-i m="late" [s]="18" />{{ problem() }}</p>}
      </div>
      <app-dialog [open]="!!field()?.is_custom && removing()" (closed)="removing.set(false)">
        <h2 head>{{ t('common.remove', 'Remove') }} {{ field()?.label }}?</h2>
        <div class="dialog-body rm-q">
          @if (breaks().length) {
            <p class="meta">{{ t('setup.field.breaks', 'These stop working until it comes back:') }}</p>
            <ul class="rm-b">@for (b of breaks(); track b.what + b.name) {<li><span class="meta">{{ b.what }}</span><span class="chip">{{ b.name }}</span></li>}</ul>
          }
          <p class="meta">{{ t('setup.field.remove_why', 'It waits 30 days in the Recycle Bin, then goes with every value. Until then it comes back in one press.') }}</p>
        </div>
        <footer class="dialog-foot"><button type="button" class="btn" (click)="removing.set(false)">{{ t('move.undo.keep', 'Keep it') }}</button><button type="button" class="btn ink" [disabled]="busy()" (click)="remove()">{{ t('common.remove', 'Remove') }}</button></footer>
      </app-dialog>
      @if (!removing()) {
        <div class="nf3-f">
          @if (field()?.is_custom) {<button type="button" class="btn quiet rm" (click)="askRemove()"><app-i m="delete" [s]="16" />{{ t('common.remove', 'Remove') }}</button>}
          @if (missing(); as m) {<span class="meta nf3-why" role="status">{{ m }}</span>}
          <button type="button" class="btn quiet hide-phone" (click)="leave()">{{ t('common.cancel', 'Cancel') }}</button>
          <button type="button" class="btn primary" [disabled]="busy() || !ready()" (click)="save()">{{ field() ? t('common.save', 'Save') : t('setup.field.add', 'Add field') }}</button>
        </div>
      }
    }
  `,
})
export class FieldPanel {
  readonly object = input.required<Obj>();
  readonly field = input<Field | undefined>(undefined);
  readonly access = input<AccessSettings | undefined>(undefined);
  readonly draft = input(false);
  readonly closed = output();
  readonly saved = output<string>();
  readonly drafting = output<{ label: string; type: string } | undefined>();

  protected readonly api = inject(Api);
  private readonly setup = inject(SetupApi);
  private readonly toasts = inject(Toasts);
  private readonly router = inject(Router);
  protected readonly common = common;
  protected readonly rest = rest;
  protected readonly parts = parts;
  protected readonly bold = bold;
  protected some(values: string[]) { return [...values.slice(0, 8), ...(values.length > 8 ? [`+${values.length - 8}`] : [])].join(', '); }
  protected readonly ondeletes: [string, () => string][] = [
    ['clear', () => t('setup.field.od_clear', 'Keep this, empty the link')], ['cascade', () => t('setup.field.od_cascade', 'Delete this too')], ['restrict', () => t('setup.field.od_restrict', 'Don’t allow it')],
  ];
  protected ondeleteSaid(d: string) { return this.ondeletes.find(x => x[0] === d)![1](); }
  protected readonly gives = gives();
  protected readonly kindOf = kindOf;
  protected readonly roleTitle = roleTitle;
  protected readonly rights: Right[] = ['hidden', 'see', 'change'];
  protected readonly id = `nf${Math.random().toString(36).slice(2, 7)}`;
  private readonly first = viewChild<ElementRef<HTMLInputElement>>('first');

  protected readonly step = signal<'type' | 'form' | 'retype'>('type');
  protected readonly more = signal(false);
  protected readonly pickedType = signal('');
  protected readonly form = signal<Form>(this.blank(''));
  protected readonly check = signal<Checked | undefined>(undefined);
  protected readonly conversion = signal<Conversion | undefined>(undefined);
  protected readonly problem = signal('');
  private readonly fields = signal<string[]>([]);
  protected readonly busy = signal(false);
  protected readonly removing = signal(false);
  protected readonly place = signal(0);
  private readonly stops = signal<{ id: number; name: string }[]>([]);
  protected readonly breaks = computed(() => {
    const f = this.field(), o = this.object();
    if (!f) return [];
    const names = new RegExp(`\\b${f.name}\\b`, 'i');
    return [
      ...((o as { rules?: { name: string; criteria: string }[] }).rules ?? []).filter(r => names.test(r.criteria)).map(r => ({ what: t('audit.rule', 'Rule'), name: r.name })),
      ...o.fields.filter(x => x.name !== f.name && names.test((x as { formula?: string }).formula ?? '')).map(x => ({ what: t('setup.type.formula', 'Formula'), name: x.label })),
      ...(o.sections ?? []).filter(sec => sec.fields.includes(f.name)).map(sec => ({ what: t('audit.section', 'Section'), name: sec.label })),
      ...this.stops().map(x => ({ what: t('setup.page.flow', 'Flow'), name: x.name })),
    ];
  });
  protected drag = -1;
  private checking = 0;

  protected readonly roles = computed(() => (this.access()?.roles ?? []).map(r => r.name).filter(r => r !== 'admin'));
  protected readonly shared = computed(() => (!this.field() && own().shared?.on.includes(this.object().name) ? own().shared : undefined));
  protected readonly fills = computed(() => {
    const to = this.field()?.converts_to;
    if (!to) return undefined;
    const [object, name] = to.split('.');
    return { object: this.api.object(object)?.label ?? object, field: this.api.field(object, name)?.label ?? name };
  });
  protected readonly linked = computed(() => ['lookup', 'master_detail'].includes(this.form().type));
  protected readonly owned = computed(() => this.form().type === 'master_detail' && !this.field());
  protected readonly picklist = computed(() => ['picklist', 'multi_picklist'].includes(this.form().type) && !(this.field() as { values_field?: string })?.values_field);
  protected readonly typed = computed(() => !['formula', 'rollup', 'auto_number'].includes(this.form().type) && !this.field()?.is_read_only);
  protected readonly uniqueable = computed(() => ['text', 'number', 'email', 'phone', 'url'].includes(this.form().type) && (!this.field() || !!this.field()!.is_custom));
  protected readonly targets = computed(() => (this.api.cat()?.objects ?? []).filter(o => o.kind === 'record'));
  protected readonly stages = computed(() => {
    const p = this.api.pipeline(this.object().name), kind = partOf('stages', this.object().name)!;
    return p ? p.stages.filter(s => s.is_active && !(kind.odds && s.category === kind.done)) : [];
  });
  protected readonly copied = signal<'' | 'yes' | 'no'>('');
  protected async copyName(name: string, from: HTMLElement) {
    const done = await navigator.clipboard.writeText(name).then(() => true, () => false);
    if (!done) getSelection()?.selectAllChildren(from);
    this.copied.set(done ? 'yes' : 'no');
    setTimeout(() => this.copied.set(''), 2000);
  }
  protected readonly reminder = computed(() => {
    const f = this.field(), p = f && this.api.pipeline(this.object().name);
    return p?.stages.find(s => (s as { needs?: { field: string; is_blocking: boolean }[] }).needs?.some(n => n.field === f!.name && !n.is_blocking))?.name ?? '';
  });
  protected readonly children = computed(() => (this.api.cat()?.objects ?? []).flatMap(o =>
    o.fields.filter(f => f.type === 'lookup' && f.lookup === this.object().name).map(f => ({ object: o.name, lookup: f.name, label: o.fields.length && o.fields.filter(x => x.type === 'lookup' && x.lookup === this.object().name).length > 1 ? `${o.plural_label} by ${f.label}` : o.plural_label }))));
  protected readonly summable = computed(() => (this.api.object(this.form().rollObject)?.fields ?? []).filter(f => ['number', 'currency', 'percent', 'date', 'datetime'].includes(f.type)));
  protected readonly controls = computed(() => this.object().fields.filter(f => f.type === 'picklist' && f.name !== this.field()?.name));
  protected readonly controller = computed(() => this.controls().find(c => c.name === this.form().controlling));
  protected readonly ready = computed(() => {
    const f = this.form();
    if (!f.label.trim()) return false;
    if (this.field()) return true;
    switch (f.type) {
      case 'lookup': case 'master_detail': return !!f.lookup;
      case 'formula': return !!f.formula.trim() && !this.check()?.error;
      case 'rollup': return !!f.rollObject && (f.rollFn === 'count' || !!f.rollField);
      case 'picklist': case 'multi_picklist': return f.values.some(v => v.label.trim());
    }
    return true;
  });
  protected readonly missing = computed(() => {
    const f = this.form();
    if (this.ready() || this.field()) return '';
    if (!f.label.trim()) return t('setup.field.needs_label', 'Give it a label');
    switch (f.type) {
      case 'lookup': case 'master_detail': return t('setup.field.needs_target', 'Choose what it points at');
      case 'formula': return this.check()?.error ? t('setup.field.needs_formula_fixed', 'Put the formula right') : t('setup.field.needs_formula', 'Write its formula');
      case 'rollup': return t('setup.field.needs_rollup', 'Choose what it adds up');
      case 'picklist': case 'multi_picklist': return t('setup.field.needs_value', 'Give it a value');
    }
    return '';
  });
  protected readonly dirty = computed(() => {
    const f = this.field(), x = this.form();
    if (this.step() === 'type' || JSON.stringify(x) === this.after()?.form) return false;
    if (f) return JSON.stringify(x) !== JSON.stringify(this.from(f, this.object()));
    return !!(x.label.trim() || x.help || x.fallback || x.lookup || x.formula.trim() || x.rollObject || x.values.some(v => v.label.trim()));
  });
  protected readonly asking = signal(false);
  private readonly after = signal<{ field?: Field; access?: AccessSettings; form: string } | undefined>(undefined);
  private readonly keepOn = viewChild<ElementRef<HTMLButtonElement>>('keepOn');
  protected readonly t = t;
  protected onlyAbout() { return t('setup.field.only_about', 'A condition on each record counted, like ISPICKVAL(Status, "Active"). Leave it empty to take every one.'); }

  protected escape(e: Event) {
    if ((e.target as HTMLElement).closest('app-dialog, .cpop')) return;
    e.stopPropagation();
    if (this.asking()) return this.asking.set(false);
    if (!this.dirty()) return this.closed.emit();
    this.asking.set(true);
    setTimeout(() => this.keepOn()?.nativeElement.focus());
  }

  leave() {
    if (this.dirty()) {
      const f = this.field(), at = `${this.object().name} ${f?.name ?? 'new'}`, label = this.form().label.trim();
      kept = { at, form: this.form(), place: this.place(), type: this.pickedType() };
      this.toasts.show(f ? t('setup.field.closed_changes', 'Closed without saving {label}', { label: f.label }) : label ? t('setup.field.closed_new', 'Closed without adding {label}', { label }) : t('setup.field.closed_blank', 'Closed without adding the new field'), {
        undo: () => this.router.navigate(['/setup', 'objects', at.split(' ')[0]], { queryParams: { tab: 'fields', field: at.split(' ')[1], draft: 1 } }),
      });
    }
    this.asking.set(false);
    this.closed.emit();
  }

  protected readonly sample = computed(() => {
    const f = this.form();
    switch (f.type) {
      case 'picklist': case 'multi_picklist': return f.values.find(v => v.is_active && v.label)?.label ?? '—';
      case 'currency': return this.api.cat() ? this.api.money(1250000) : '$12,500';
      case 'number': return num(1250);
      case 'percent': return pct(0.6);
      case 'date': return dayIn(eve());
      case 'datetime': return `${dayIn(eve())}, ${minuteOf(900)}`;
      case 'checkbox': return '✓';
      case 'email': return 'dana@acme.example';
      case 'phone': return '(555) 010-0100';
      case 'url': return 'acme.example';
      case 'lookup': case 'master_detail': return this.api.object(f.lookup)?.label ?? '—';
      case 'auto_number': return f.format.replace(/\{(0+)\}/, (_, z: string) => '1'.padStart(z.length, '0'));
      case 'formula': return this.worked();
      case 'rollup': return '';
    }
    return '';
  });

  private readonly about = computed(() => `${this.object().name} ${this.field()?.name ?? ''} ${this.field()?.type ?? ''}`);

  constructor() {
    effect(() => {
      this.about();
      untracked(() => {
        const f = this.field(), o = this.object();
        this.problem.set('');
        this.removing.set(false);
        this.asking.set(false);
        this.after.set(undefined);
        this.conversion.set(undefined);
        this.check.set(undefined);
        const back = this.draft() && kept?.at === `${o.name} ${f?.name ?? 'new'}` ? kept : undefined;
        kept = undefined;
        if (back) {
          this.step.set('form');
          this.pickedType.set(back.type);
          this.form.set(back.form);
          this.place.set(back.place);
          if (back.form.type === 'formula') this.recheck();
          return;
        }
        if (!f) {
          this.step.set('type');
          this.pickedType.set('');
          this.form.set(this.blank(''));
          return;
        }
        this.step.set('form');
        this.pickedType.set(f.type);
        this.form.set(this.from(f, o));
        if (f.type === 'formula') this.recheck();
      });
    });
    effect(() => {
      const f = this.field(), a = this.access(), at = this.after();
      if (!at || !f || (f === at.field && a === at.access)) return;
      untracked(() => {
        if (JSON.stringify(this.form()) !== at.form) return this.after.set(undefined);
        const form = this.from(f, this.object());
        this.form.set(form);
        this.after.set({ field: f, access: a, form: JSON.stringify(form) });
      });
    });
    effect(() => {
      if (this.field() || this.step() === 'type') return this.drafting.emit(undefined);
      this.drafting.emit({ label: this.form().label, type: this.form().type });
    });
    effect(() => {
      if (this.step() === 'form') setTimeout(() => this.first()?.nativeElement.focus());
    });
  }

  private blank(type: string): Form {
    const rights: Record<string, Right> = {};
    for (const r of this.roles?.() ?? []) rights[r] = 'change';
    return {
      label: '', help: '', type, scope: own().shared?.name ?? '', lookup: '', ondelete: 'clear', values: [], controlling: '', formula: '', gives: 'number', format: '{0000}',
      rollObject: '', rollLookup: '', rollFn: 'count', rollField: '', rollFilter: '', required: 'no', stage: null, unique: false, tracked: false, indexed: false, fallback: '', rights,
    };
  }

  private from(f: Field & { help?: string; default_value?: string; is_unique?: boolean; formula?: string }, o: Obj): Form {
    const access = this.access()?.objects.find(x => x.object === o.name)?.fields[f.name] ?? {};
    const rights: Record<string, Right> = {};
    for (const r of this.roles()) rights[r] = access[r] === 'hidden' ? 'hidden' : access[r] === 'read_only' ? 'see' : 'change';
    const need = this.stages().find(s => (s as { needs?: { field: string; is_blocking: boolean }[] }).needs?.some(n => n.field === f.name && n.is_blocking));
    return {
      ...this.blank(typeOf(f)), label: f.label, lookup: f.lookup ?? '', ondelete: f.on_delete ?? '', help: f.help ?? '', values: (f.values ?? []).map(v => ({ ...v, was: v.label })), controlling: f.controlling_field ?? '',
      formula: labelled(o.fields, f.formula ?? ''), gives: f.formula_type ?? 'number', required: f.is_required ? 'always' : need ? 'stage' : 'no', stage: need?.id ?? null,
      unique: !!f.is_unique, tracked: !!f.is_tracked, indexed: !!f.is_indexed, fallback: f.default_value ?? '', rights,
    };
  }

  protected set<K extends keyof Form>(key: K, value: Form[K]) {
    this.form.update(f => ({ ...f, [key]: value }));
    this.problem.set('');
    if (key === 'formula' || key === 'gives') this.recheck();
    if (key === 'controlling' && value) this.form.update(f => ({ ...f, values: f.values.map(v => ({ ...v, when: [] })) }));
  }

  protected said(field: string) { return this.fields().includes(field); }

  protected chooseType(k: Kind) {
    this.pickedType.set(k.type);
    if (this.step() === 'retype') {
      this.conversion.set(undefined);
      this.problem.set('');
      if (k.type === this.field()!.type) return;
      this.setup.conversion(this.object().name, this.field()!.name, k.type).then(c => this.pickedType() === k.type && this.conversion.set(c), e => this.problem.set(refusal(e).lines[0].text));
      return;
    }
    const label = this.form().label, owned = k.type === 'master_detail';
    if (owned) return this.form.set({ ...this.blank(k.type), label, ondelete: 'cascade', required: 'always' }), this.step.set('form');
    this.form.set({ ...this.blank(k.type), label, values: ['picklist', 'multi_picklist'].includes(k.type) ? [{ value: '', label: '', is_active: true, color: colors[1] }] : [] });
    this.step.set('form');
  }

  protected rollFns() { return [['count', t('setup.field.count', 'Count')], ['sum', t('setup.field.sum', 'Sum')], ['min', t('setup.field.least', 'Least')], ['max', t('setup.field.most', 'Most')]]; }
  protected retypable(type: string, any = false) {
    const can = ['text', 'long_text', 'email', 'phone', 'url', 'number', 'currency', 'percent', 'date', 'datetime', 'checkbox', 'picklist', 'multi_picklist'];
    return can.includes(this.field()?.type ?? '') && (any || (can.includes(type) && type !== this.field()?.type));
  }

  protected startRetype() {
    this.pickedType.set('');
    this.more.set(true);
    this.step.set('retype');
  }

  protected async retype() {
    this.busy.set(true);
    try {
      const was = kindOf(this.field()!.type).label.toLowerCase();
      await this.setup.changeType(this.object().name, this.field()!.name, this.pickedType());
      this.toasts.show(t('setup.field.retyped', '“{name}” changed from {was} to {now, lower}', { name: brief(this.field()!.label), was, now: kindOf(this.pickedType()).label }));
      this.saved.emit(this.field()!.name);
      this.step.set('form');
    } catch (e) {
      this.problem.set(refusal(e).lines[0].text);
    } finally {
      this.busy.set(false);
    }
  }

  private recheck() {
    const n = ++this.checking, f = this.form();
    if (!f.formula.trim()) return this.check.set(undefined);
    setTimeout(async () => {
      if (n !== this.checking) return;
      const c = await this.setup.check(this.object().name, f.formula, f.gives).catch(e => ({ error: refusal(e).lines[0].text }));
      if (n === this.checking) this.check.set(c);
    }, 250);
  }
  protected readonly insertable = computed(() => insertable(this.object(), this.field()?.name).filter(f => f.type !== 'lookup'));
  private worked(): string {
    const v = this.check()?.sample, c = this.api.cat();
    if (v === undefined || v === null || !c) return '';
    switch (this.form().gives) {
      case 'currency': return this.api.money(Math.round(+v * 10 ** c.company.currency_digits));
      case 'percent': return `${num(+v * 100)}%`;
      case 'number': return num(+v);
      case 'checkbox': return v ? '✓' : '—';
      case 'date': return dayIn(String(v));
    }
    return String(v);
  }
  protected givesWord(g: string) { return gives().find(x => x.value === g)?.label ?? g; }

  protected rollFrom(both: string) {
    const [object, lookup] = both.split('.');
    this.form.update(f => ({ ...f, rollObject: object, rollLookup: lookup, rollField: '' }));
  }

  private values(change: (values: Draft[]) => Draft[]) { this.form.update(f => ({ ...f, values: change([...f.values]) })); }
  protected addValue() {
    this.values(v => [...v, { value: '', label: '', is_active: true, color: colors[1 + (v.length % 3)] }]);
    setTimeout(() => (document.querySelectorAll<HTMLInputElement>('.vals input.v')).forEach((el, i, all) => i === all.length - 1 && el.focus()));
  }
  protected relabel(i: number, label: string) { this.values(v => v.map((x, j) => (j === i ? { ...x, label } : x))); }
  protected nextValue(i: number, at: HTMLInputElement) {
    if (i === this.form().values.length - 1) this.addValue();
    setTimeout(() => (at.closest('.vals')!.querySelectorAll<HTMLInputElement>('input.v')[i + 1])?.focus());
  }
  protected twin(i: number) {
    const flat = (l: string) => l.toLowerCase().replace(/[^\p{L}\p{N}]/gu, ''), vs = this.form().values, me = flat(vs[i]?.label ?? '');
    return me ? vs.slice(0, i).find(v => flat(v.label) === me)?.label ?? '' : '';
  }
  protected readonly twins = computed(() => this.form().values.some((_, i) => this.twin(i)));
  protected recolor(i: number) { this.values(v => v.map((x, j) => (j === i ? { ...x, color: colors[(colors.indexOf(x.color ?? '') + 1) % colors.length] } : x))); }
  protected retire(i: number) { this.values(v => v.map((x, j) => (j === i ? { ...x, is_active: !x.is_active } : x))); }
  protected drop(i: number, remove = false) {
    if (remove) return this.values(v => v.filter((_, j) => j !== i));
    if (this.drag < 0 || this.drag === i) return;
    const from = this.drag;
    this.drag = -1;
    this.values(v => {
      const [moved] = v.splice(from, 1);
      v.splice(i, 0, moved);
      return v;
    });
  }
  protected moveKey(e: KeyboardEvent, i: number) {
    const to = e.key === 'ArrowUp' ? i - 1 : e.key === 'ArrowDown' ? i + 1 : -1;
    if (to < 0 || to >= this.form().values.length) return;
    e.preventDefault();
    this.drag = i;
    this.drop(to);
    setTimeout(() => document.querySelectorAll<HTMLButtonElement>('.vals .vgrip')[to]?.focus());
  }
  protected activeOf(f: Field) { return (f.values ?? []).filter(v => v.is_active); }
  protected shows(v: Draft, when: string) { return !v.when?.length || v.when.includes(when); }
  protected toggleWhen(i: number, when: string) {
    const all = this.activeOf(this.controller()!).map(v => v.value);
    this.values(v => v.map((x, j) => {
      if (j !== i) return x;
      const now = x.when?.length ? x.when : all;
      const next = now.includes(when) ? now.filter(w => w !== when) : [...now, when];
      return { ...x, when: next.length === all.length ? [] : next };
    }));
  }

  protected natural(role: string): Right {
    const r = this.access()?.objects.find(x => x.object === this.object().name)?.rights[role];
    return r && !r.read ? 'hidden' : (r && !r.edit) || !this.typed() ? 'see' : 'change';
  }
  protected right(role: string): Right {
    const picked = this.form().rights[role], most = this.natural(role);
    return rank[picked] < rank[most] ? picked : most;
  }
  protected readonly rank = rank;
  protected offered(role: string) { return this.rights.filter(w => rank[w] <= rank[this.natural(role)]); }
  protected readonly refWords = refWords;
  private readonly acc = computed(() => this.access()?.objects.find(x => x.object === this.object().name));
  protected withOf(role: string) { return this.field() ? this.acc()?.hidden_with?.[this.field()!.name]?.[role] : undefined; }
  protected leaks(role: string) {
    const f = this.field();
    if (!f || this.right(role) !== 'hidden') return [];
    return (this.acc()?.worked_from?.[f.name] ?? []).filter(x => x.seen_by?.includes(role));
  }
  protected readonly alsoHide = signal<Record<string, boolean>>({});
  protected hideToo(role: string, on: boolean) { this.alsoHide.update(a => ({ ...a, [role]: on })); }
  protected readonly soon = computed(() => {
    const f = this.field(), o = this.object(), out: Record<string, string[]> = {};
    if (!f) return out;
    const derived = Object.entries(this.acc()?.worked_from ?? {}).filter(([, refs]) => refs.some(x => x.object === o.name && x.field === f.name)).map(([n]) => `${o.name}.${n}`);
    for (const r of this.roles()) {
      if (this.right(r) === 'hidden') out[r] = [`${o.name}.${f.name}`, ...derived, ...(this.alsoHide()[r] ? this.leaks(r).map(x => `${x.object}.${x.field}`) : [])];
    }
    return out;
  });
  protected setRight(role: string, right: Right) { this.form.update(f => ({ ...f, rights: { ...f.rights, [role]: right } })); }

  private sent(values: Draft[]) {
    return values.filter(v => v.label.trim()).map(({ was, ...v }) => ({ ...v, label: v.label.trim(), value: v.value || v.label.trim() }));
  }

  protected async save() {
    this.busy.set(true);
    this.problem.set('');
    this.fields.set([]);
    const f = this.form(), o = this.object();
    try {
      let name = this.field()?.name, object = o.name;
      if (!this.field()) {
        const spec: FieldSpec = { object: this.shared() ? f.scope : o.name, label: f.label.trim(), type: this.linked() ? 'lookup' : f.type, help: f.help || undefined, is_required: f.required === 'always', is_unique: f.unique, is_tracked: f.tracked, is_indexed: f.indexed || undefined, default_value: f.fallback || undefined };
        if (this.linked()) (spec.lookup = f.lookup), (spec.on_delete = f.ondelete);
        if (this.picklist()) (spec.values = this.sent(f.values)), (spec.controlling_field = f.controlling || undefined);
        if (f.type === 'formula') (spec.formula = f.formula), (spec.formula_type = f.gives);
        if (f.type === 'auto_number') spec.format = f.format;
        if (f.type === 'rollup') spec.rollup = { fn: f.rollFn, object: f.rollObject, lookup: f.rollLookup, field: f.rollFn === 'count' ? undefined : f.rollField, filter: f.rollFilter || undefined };
        name = (await this.setup.makeField(spec)).name;
        for (const at of this.shared()?.name === spec.object ? this.shared()!.on : [o.name]) madeField(at, name!);
        if (this.place() > 0 && o.sections?.[this.place()]) {
          const secs = o.sections.map((sec, i) => ({ ...sec, fields: [...sec.fields.filter(x => x !== name), ...(i === this.place() ? [name!] : [])] }));
          await this.setup.saveSections(o.name, secs);
        }
      } else {
        const was = this.from(this.field()!, o), patch: Record<string, unknown> = {};
        if (f.label !== was.label) patch['label'] = f.label.trim();
        if (f.help !== was.help) patch['help'] = f.help;
        if (f.fallback !== was.fallback) patch['default_value'] = f.fallback;
        if ((f.required === 'always') !== (was.required === 'always')) patch['is_required'] = f.required === 'always';
        if (f.unique !== was.unique) patch['is_unique'] = f.unique;
        if (f.tracked !== was.tracked) patch['is_tracked'] = f.tracked;
        if (f.indexed !== was.indexed) patch['is_indexed'] = f.indexed;
        if (f.formula !== was.formula) patch['formula'] = f.formula;
        if (this.picklist() && (JSON.stringify(f.values) !== JSON.stringify(was.values) || f.controlling !== was.controlling)) {
          patch['values'] = this.sent(f.values);
          patch['controlling_field'] = f.controlling;
        }
        if (Object.keys(patch).length) await this.setup.changeField(object, name!, patch);
      }
      const access = this.access()?.objects.find(x => x.object === o.name)?.fields[name!] ?? {};
      const roles: Record<string, string> = {};
      for (const r of this.roles()) {
        const want = this.right(r) === this.natural(r) ? '' : { hidden: 'hidden', see: 'read_only', change: '' }[this.right(r)];
        if (want !== (access[r] ?? '')) roles[r] = want;
      }
      if (Object.keys(roles).length) await this.setup.setFieldAccess(object, name!, roles);
      const more = new Map<string, Record<string, string>>();
      for (const r of this.roles()) {
        if (!this.alsoHide()[r]) continue;
        for (const x of this.leaks(r)) more.set(`${x.object}.${x.field}`, { ...more.get(`${x.object}.${x.field}`), [r]: 'hidden' });
      }
      for (const [at, given] of more) await this.setup.setFieldAccess(at.split('.')[0], at.split('.')[1], given);
      await this.requireFrom(name!, f);
      this.toasts.show(this.field() ? t('setup.field.saved_one', 'Saved “{name}”', { name: brief(f.label) }) : t('setup.field.added', 'Added “{name}”', { name: brief(f.label) }));
      if (this.field()) this.after.set({ field: this.field(), access: this.access(), form: JSON.stringify(f) });
      this.saved.emit(name!);
    } catch (e) {
      const r = refusal(e);
      this.fields.set(r.lines.map(l => l.field));
      this.problem.set(r.lines.map(l => l.text).join(' '));
    } finally {
      this.busy.set(false);
    }
  }

  private async requireFrom(name: string, f: Form) {
    const object = this.object().name;
    if (!this.stages().length) return;
    const pipes = await this.setup.pipelines(object);
    for (const p of pipes) {
      const from = p.stages.findIndex(s => s.id === f.stage);
      let changed = false;
      const stages = p.stages.map((s, i) => {
        const need = s.needs?.find(n => n.field === name), want = f.required === 'stage' && from >= 0 && i >= from && s.category !== 'lost';
        if (!!need?.is_blocking === want) return s;
        if (!want && need && !need.is_blocking) return s;
        changed = true;
        return { ...s, needs: want ? [...(s.needs ?? []).filter(n => n.field !== name), { field: name, is_blocking: true }] : s.needs!.filter(n => n.field !== name) };
      });
      if (changed) await this.setup.savePipeline({ ...p, stages: stages.map(({ open, ...s }) => s) });
    }
  }

  protected async askRemove() {
    try {
      this.stops.set(await this.setup.flowsWithout(this.object().name, this.field()!.name));
      this.removing.set(true);
    } catch (e) {
      this.problem.set(refusal(e).lines[0].text);
    }
  }

  protected async remove() {
    this.busy.set(true);
    const f = this.field()!;
    try {
      await this.setup.removeField(this.object().name, f.name);
      this.toasts.show(t('setup.field.waits', '“{name}” waits 30 days in the Recycle Bin', { name: brief(f.label) }), { undo: () => this.restore(f) });
      this.closed.emit();
    } catch (e) {
      this.problem.set(refusal(e).lines[0].text);
      this.removing.set(false);
    } finally {
      this.busy.set(false);
    }
  }

  private async restore(f: Field) {
    const waiting = (await this.setup.removed()).find(w => w.kind === 'field' && w.name === f.name);
    if (waiting) await this.setup.restoreField(waiting.id);
  }
}

