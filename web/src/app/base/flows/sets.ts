import { Component, computed, inject, input } from '@angular/core';
import { Api, Field } from '../api';
import { Typed } from '../form/typed';
import { t } from '../i18n';
import { Glyph, Info, Late } from '../marks/marks';
import { Choose } from './choose';
import type { FlowStep } from './step';

/** The fields a step sets, each with its value: on the record at hand, or on one of another object it makes. */
@Component({
  selector: 'app-flow-sets',
  imports: [Choose, Glyph, Info, Late, Typed],
  host: { style: 'display:contents' },
  template: `
    @let f = at();
    @let s = f.step();
    <div class="field"><span class="field-label">{{ label() || (s.do === 'set' ? t('flow.verb.set', 'Set') : t('flow.step.with', 'With')) }}<app-info [text]="t('flow.step.formula_about', 'A value that starts with = is a formula on the record: =TODAY() + 2.')" /></span>
      <ul class="fs-v">
        @for (v of values(); track v[0]; let i = $index) {
          <li><select [attr.aria-label]="t('flow.step.field_n', 'Field {n}', { n: i + 1 })" (change)="rename(v[0], $any($event.target).value)">@for (f of settable(); track f.name) {@if (f.name === v[0] || !taken(f.name)) {<option [value]="f.name" [selected]="f.name === v[0]">{{ f.label }}</option>}}</select>
            @if (options(v[0]); as c) {
              <select [attr.aria-label]="t('flow.step.value_of', 'Value of {field}', { field: v[0] })" (change)="value(v[0], $any($event.target).value)">@for (x of c; track x[0]) {<option [value]="x[0]" [selected]="shown(v[0], v[1]) === x[0]">{{ x[1] }}</option>}</select>
            } @else if (pointing(v[0], v[1]); as p) {
              <span class="fs-pick"><app-choose [object]="to()!" [field]="p" [values]="held(v[1])" [one]="p.type === 'lookup'" [all]="true" [label]="t('flow.step.value_of', 'Value of {field}', { field: p.label })" [invalid]="!!f.bad('values.' + v[0])" (changed)="give(v[0], p.type === 'lookup' ? $event[0] : $event)" />
              <button type="button" class="btn quiet sm icon" [attr.aria-label]="t('flow.cond.formula', 'Write a formula')" [title]="t('flow.cond.formula', 'Write a formula')" (click)="give(v[0], '=')"><app-i m="edit" [s]="14" /></button></span>
            } @else {
              <input [attr.aria-label]="t('flow.step.value_of', 'Value of {field}', { field: v[0] })" [placeholder]="t('flow.step.value_eg', 'A value, or =a formula')" [typed]="shown(v[0], v[1])" [class.invalid]="!!f.bad('values.' + v[0])" (input)="value(v[0], $any($event.target).value)" />
            }
            <button type="button" class="btn quiet sm icon" [attr.aria-label]="t('flow.step.drop', 'Drop {field}', { field: v[0] })" (click)="rename(v[0], '')"><app-i m="close" [s]="14" [b]="true" /></button>
            @if (f.bad('values.' + v[0]); as e) {<app-late>{{ e.text }}</app-late>}
          </li>
        }
        @if (free().length) {<li><button type="button" class="btn quiet sm" (click)="value(free()[0].name, '')"><app-i m="add" [s]="14" [b]="true" />{{ t('in.add_field', 'Field') }}</button>@if (f.bad('values'); as e) {<app-late>{{ e.text }}</app-late>}</li>}
      </ul>
    </div>
  `,
})
export class FlowSets {
  readonly at = input.required<FlowStep>();
  readonly into = input('');
  readonly label = input('');
  private readonly api = inject(Api);
  protected readonly t = t;
  protected readonly to = computed(() => this.api.object((this.into() || this.at().spec().object) ?? ''));
  protected readonly settable = computed(() => (this.to()?.fields ?? []).filter(f => !f.is_read_only && !['formula', 'rollup', 'auto_number', 'stage'].includes(f.type)));
  protected readonly values = computed(() => Object.entries(this.at().step().values ?? {}));
  protected readonly free = computed(() => this.settable().filter(f => !this.taken(f.name)));

  protected taken(name: string) { return name in (this.at().step().values ?? {}); }
  private field(name: string): Field | undefined { return this.to()?.fields.find(f => f.name === name); }
  protected options(name: string): [string, string][] | undefined {
    const f = this.field(name);
    if (f?.type === 'checkbox') return [['true', t('common.yes', 'Yes')], ['false', t('common.no', 'No')]];
    return f?.values?.length ? [['', t('in.choose', 'Choose')], ...f.values.filter(v => v.is_active).map(v => [v.value, v.label] as [string, string])] : undefined;
  }
  /** A field that points at records, until a formula or a name is written in place of one picked. */
  protected pointing(name: string, v: unknown) { const f = this.field(name); return f?.lookup && (typeof v !== 'string' || !v) ? f : undefined; }
  protected held(v: unknown): unknown[] { return Array.isArray(v) ? v : v === '' || v == null ? [] : [v]; }
  protected give(name: string, v: unknown) { this.at().patch({ values: { ...this.at().step().values, [name]: v } }); }
  protected shown(name: string, v: unknown): string {
    const f = this.field(name);
    return typeof v === 'number' && f && this.api.kind(f) === 'currency' ? String(this.api.fromMinor(v)) : String(v ?? '');
  }
  protected value(name: string, text: string) {
    const f = this.field(name), kind = f ? this.api.kind(f) : '';
    const v: unknown = text.startsWith('=') || text === '' ? text : f?.type === 'checkbox' ? text === 'true' : kind === 'currency' && !isNaN(+text) ? this.api.toMinor(+text) : ['number', 'percent'].includes(kind) && !isNaN(+text) ? +text : text;
    this.give(name, v);
  }
  protected rename(from: string, to: string) {
    this.at().patch({ values: Object.fromEntries(this.values().flatMap(([k, v]) => (k !== from ? [[k, v]] : to ? [[to, '']] : []))) });
  }
}
