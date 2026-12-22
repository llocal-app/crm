import { Component, computed, effect, inject, input, linkedSignal, output, signal, untracked } from '@angular/core';
import { Api, Field, Obj } from '../api';
import { Glyph, Late } from '../marks/marks';
import { FormulaBox, exampleOf } from '../setup/formula';
import { t } from '../i18n';
import { linesIn, typed } from './lines';

interface Line { field: string; test: string; value: string }

const tests = {
  text: ['is', 'not', 'has', 'empty', 'filled'], number: ['is', 'not', '>', '<', '>=', '<=', 'empty', 'filled'], date: ['is', '<', '>', 'empty', 'filled'],
  picklist: ['is', 'not', 'empty', 'filled'], multi: ['has', 'empty', 'filled'], checkbox: ['yes', 'no'], lookup: ['empty', 'filled'],
};
type Kind = keyof typeof tests;
const says = (kind: Kind, test: string): string => ({
  is: t('flow.op.is', 'is'), not: t('flow.op.not', 'is not'), has: kind === 'multi' ? t('flow.op.includes', 'includes') : t('flow.op.contains', 'contains'), empty: t('flow.op.empty', 'is empty'), filled: t('flow.op.filled', 'is filled in'),
  '>': kind === 'date' ? t('flow.op.after', 'is after') : t('flow.op.over', 'is over'), '<': kind === 'date' ? t('flow.op.before', 'is before') : t('flow.op.under', 'is under'), '>=': t('flow.op.least', 'is at least'), '<=': t('flow.op.most', 'is at most'),
  yes: t('flow.op.ticked', 'is ticked'), no: t('flow.op.not_ticked', 'is not ticked'), changed: t('flow.op.changed', 'changed'),
}[test]!);
const ops: Record<string, string> = { is: '=', not: '<>', '>': '>', '<': '<', '>=': '>=', '<=': '<=' };

const quote = (v: string) => `"${v.replace(/\\/g, '\\\\').replace(/"/g, '\\"')}"`;

/** A condition kept as a formula, said in words where they can say it. */
@Component({
  selector: 'app-condition',
  imports: [FormulaBox, Glyph, Late],
  styleUrl: './condition.css',
  template: `
    @if (writing()) {
      <app-formula [inputId]="inputId()" [rows]="rows()" [label]="label()" [help]="changes() ? 'change' : 'condition'" [example]="example()" [placeholder]="placeholder()" [value]="value()" (valueChange)="valueChange.emit($event)" [fields]="fields()" [error]="error()" [pos]="pos()" [ok]="ok()" />
      <div class="cd-a"><button type="button" class="btn quiet sm" [disabled]="!!value().trim() && !read(value())" [title]="value().trim() && !read(value()) ? t('flow.cond.tangled', 'This one is too tangled to say in words') : ''" (click)="toWords()"><app-i m="bullets" [s]="16" />{{ t('flow.cond.words', 'In words') }}</button></div>
    } @else {
      <div role="group" [attr.aria-label]="label()">
        @for (l of lines(); track $index; let i = $index) {
          <div class="cd-l">
            @if (i === 1) {
              <select class="chip ts cd-j" [attr.aria-label]="t('flow.cond.every', 'Every line, or any')" [value]="any() ? 'or' : 'and'" (change)="setAny($any($event.target).value === 'or')"><option value="and">{{ t('flow.and', 'and') }}</option><option value="or">{{ t('flow.or', 'or') }}</option></select>
            } @else if (i > 1) {<span class="cd-j">{{ any() ? t('flow.or', 'or') : t('flow.and', 'and') }}</span>}
            <select class="chip fd" [class.need]="!l.field" [attr.aria-label]="t('flow.step.field_n', 'Field {n}', { n: i + 1 })" [title]="l.field ? l.field : ''" (change)="setField(i, $any($event.target).value)">
              <option value="" [selected]="!l.field" disabled>{{ t('flow.need.field', 'a field') }}</option>
              @for (f of fields(); track f.name) {<option [value]="f.name" [selected]="f.name === l.field">{{ f.label }}</option>}
            </select>
            @if (l.field) {
              <select class="chip ts" [attr.aria-label]="t('flow.cond.asked', 'What {field} is asked', { field: labelOf(l.field) })" (change)="setTest(i, $any($event.target).value)">
                @for (k of testsOf(l.field); track k) {<option [value]="k" [selected]="k === l.test">{{ sayOf(l.field, k) }}</option>}
              </select>
              @if (needsValue(l)) {
                @if (choices(l.field); as cs) {
                  <select class="chip" [class.need]="!l.value" [attr.aria-label]="t('flow.cond.compared', 'The value {field} is compared with', { field: labelOf(l.field) })" (change)="setValue(i, $any($event.target).value)">
                    <option value="" [selected]="!l.value" disabled>{{ t('flow.need.value', 'a value') }}</option>
                    @for (c of cs; track c) {<option [value]="c" [selected]="c === l.value">{{ c }}</option>}
                  </select>
                } @else {
                  <input class="chip" [class.need]="!l.value" [type]="inputType(l.field)" [attr.inputmode]="inputType(l.field) === 'number' ? 'decimal' : null" [value]="l.value" [placeholder]="t('flow.need.value', 'a value')" [attr.aria-label]="t('flow.cond.compared', 'The value {field} is compared with', { field: labelOf(l.field) })" (input)="setValue(i, $any($event.target).value)" />
                }
              }
            }
            @if (lines().length > 1) {<button type="button" class="cd-x" [attr.aria-label]="t('flow.cond.take', 'Take line {n} away', { n: i + 1 })" (click)="drop(i)"><app-i m="close" [s]="14" [b]="true" /></button>}
          </div>
        }
      </div>
      @if (error()) {<app-late>{{ error() }}</app-late>}
      <div class="cd-a">
        <button type="button" class="btn quiet sm" (click)="add()"><app-i m="add" [s]="16" />{{ t('flow.cond.more', '{any, select, yes {Or} other {And}}', { any: any() ? 'yes' : 'no' }) }}</button>
        <button type="button" class="btn quiet sm" (click)="writing.set(true)"><app-i m="edit" [s]="16" />{{ t('flow.cond.formula', 'Write a formula') }}</button>
      </div>
    }
  `,
})
export class Condition {
  protected readonly t = t;
  readonly value = input.required<string>();
  readonly valueChange = output<string>();
  readonly object = input.required<Obj>();
  readonly fields = input<Field[]>([]);
  readonly changes = input(false);
  readonly error = input<string | undefined>('');
  readonly pos = input<number | undefined>(0);
  readonly ok = input('');
  readonly rows = input(2);
  readonly inputId = input('cd');
  readonly label = input('');
  readonly placeholder = input('');
  readonly formula = input(false);

  private readonly api = inject(Api);
  protected readonly example = computed(() => exampleOf(this.fields(), f => this.api.kind(f)));
  protected readonly writing = linkedSignal(() => this.formula());
  protected readonly lines = signal<Line[]>([{ field: '', test: '', value: '' }]);
  protected readonly any = signal(false);
  private wrote = '';
  private readonly byName = computed(() => new Map(this.object().fields.map(f => [f.name, f])));

  constructor() {
    effect(() => {
      const v = this.value();
      untracked(() => {
        if (v === this.wrote) return;
        const read = this.read(v);
        if (read) {
          this.lines.set(read.lines);
          this.any.set(read.any);
          this.wrote = v;
        } else if (v.trim()) this.writing.set(true);
      });
    });
  }

  protected labelOf(name: string) { return this.byName().get(name)?.label ?? name; }
  private kindOf(f: Field): Kind {
    const k = this.api.kind(f);
    if (['number', 'currency', 'percent', 'auto_number'].includes(k)) return 'number';
    if (k === 'date' || k === 'datetime') return 'date';
    if (k === 'picklist' || k === 'stage') return 'picklist';
    if (k === 'multi_picklist') return 'multi';
    if (k === 'checkbox') return 'checkbox';
    if (k === 'lookup') return 'lookup';
    return 'text';
  }
  protected testsOf(name: string): string[] {
    const f = this.byName().get(name);
    return f ? [...tests[this.kindOf(f)], ...(this.changes() ? ['changed'] : [])] : [];
  }
  protected sayOf(name: string, test: string) { return says(this.kindOf(this.byName().get(name)!), test); }
  protected needsValue(l: Line) { return l.test in ops || l.test === 'has'; }
  protected choices(name: string): string[] | undefined {
    const f = this.byName().get(name)!;
    if (this.api.kind(f) === 'stage') return (this.api.pipeline(this.object().name)?.stages ?? []).map(s => s.name);
    return f.values?.length ? f.values.filter(v => v.is_active).map(v => v.value) : undefined;
  }
  protected inputType(name: string) {
    const k = this.kindOf(this.byName().get(name)!);
    return k === 'number' ? 'number' : k === 'date' ? 'date' : 'text';
  }

  protected setField(i: number, field: string) { this.edit(i, { field, test: this.testsOf(field)[0] ?? '', value: '' }); }
  protected setTest(i: number, test: string) { this.edit(i, { test }); }
  protected setValue(i: number, value: string) { this.edit(i, { value }); }
  protected setAny(any: boolean) { this.any.set(any); this.emit(); }
  protected add() { this.lines.update(ls => [...ls, { field: '', test: '', value: '' }]); }
  protected drop(i: number) { this.lines.update(ls => ls.filter((_, j) => j !== i)); this.emit(); }
  private edit(i: number, patch: Partial<Line>) {
    this.lines.update(ls => ls.map((l, j) => (j === i ? { ...l, ...patch } : l)));
    this.emit();
  }

  protected toWords() {
    const read = this.read(this.value()) ?? { lines: [{ field: '', test: '', value: '' }], any: false };
    this.lines.set(read.lines);
    this.any.set(read.any);
    this.wrote = this.value();
    this.writing.set(false);
  }

  private emit() {
    const parts = this.lines().map(l => this.write(l)).filter(Boolean);
    this.wrote = parts.length > 1 ? parts.join(this.any() ? ' || ' : ' && ') : parts[0] ?? '';
    this.valueChange.emit(this.wrote);
  }
  private write(l: Line): string {
    const f = this.byName().get(l.field);
    if (!f || !l.test) return '';
    const kind = this.kindOf(f), name = f.name, v = l.value.trim();
    switch (l.test) {
      case 'empty': return `ISBLANK(${name})`;
      case 'filled': return `NOT(ISBLANK(${name}))`;
      case 'changed': return `ISCHANGED(${name})`;
      case 'yes': return name;
      case 'no': return `NOT(${name})`;
      case 'has': return v ? (kind === 'multi' ? `INCLUDES(${name}, ${quote(v)})` : `CONTAINS(${name}, ${quote(v)})`) : '';
    }
    if (!v) return '';
    if (kind === 'picklist') return l.test === 'not' ? `NOT(ISPICKVAL(${name}, ${quote(v)}))` : `ISPICKVAL(${name}, ${quote(v)})`;
    const value = kind === 'number' ? String(this.api.kind(f) === 'percent' ? +(+v / 100).toFixed(6) : +v)
      : kind === 'date' ? `DATE(${v.split('-').map(Number).join(', ')})` : quote(v);
    return `${name} ${ops[l.test]} ${value}`;
  }

  protected read(text: string): { lines: Line[]; any: boolean } | undefined {
    if (!text.trim()) return { lines: [{ field: '', test: '', value: '' }], any: false };
    const read = linesIn(this.api, this.object(), text), lines = read?.lines.map(l => ({ field: l.field, test: l.test as string, value: typed(this.api, this.byName().get(l.field)!, l.value[0]) }));
    return lines?.every(l => this.testsOf(l.field).includes(l.test)) ? { lines, any: read!.any } : undefined;
  }
}
