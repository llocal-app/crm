import { NgTemplateOutlet } from '@angular/common';
import { Component, computed, effect, inject, input, output, signal, untracked } from '@angular/core';
import { Api, Field, Filter, Obj } from '../api';
import { Typed } from '../form/typed';
import { t } from '../i18n';
import { Glyph, Late } from '../marks/marks';
import { FormulaBox, exampleOf } from '../setup/formula';
import { Choose } from './choose';
import { Line, Test, askable, asked, blank, filtersOf, kindOf, linesIn, linesOf, picks, testSaid, testsOf, typed } from './lines';
import { FlowMatch } from './match';
import type { Said } from './step';

export interface Asked { formula: string; match: Filter[] }

/** What a flow or a step asks before it goes on: lines of fields first, then the other kinds, and a formula for the rest. */
@Component({
  selector: 'app-flow-if',
  imports: [Choose, FlowMatch, FormulaBox, Glyph, Late, NgTemplateOutlet, Typed],
  styleUrl: './condition.css',
  template: `
    @if (lines().length) {
      <div role="group" [attr.aria-label]="label()">
        @for (l of lines(); track $index; let i = $index) {
          @let f = fieldOf(l.field);
          <div class="cd-l">
            @if (i === 1) {
              <select class="chip ts cd-j" [attr.aria-label]="t('flow.cond.every', 'Every line, or any')" (change)="any.set($any($event.target).value === 'or'); emit()"><option value="and" [selected]="!any()">{{ t('flow.and', 'and') }}</option><option value="or" [selected]="any()">{{ t('flow.or', 'or') }}</option></select>
            } @else if (i > 1) {<span class="cd-j">{{ any() ? t('flow.or', 'or') : t('flow.and', 'and') }}</span>}
            <select class="chip fd" [class.need]="!l.field" [attr.aria-label]="t('flow.step.field_n', 'Field {n}', { n: i + 1 })" (change)="setField(i, $any($event.target).value)">
              <option value="" [selected]="!l.field" disabled>{{ t('flow.need.field', 'a field') }}</option>
              @for (x of offered(); track x.name) {<option [value]="x.name" [selected]="x.name === l.field">{{ x.label }}</option>}
            </select>
            @if (f) {
              <select class="chip ts" [attr.aria-label]="t('flow.cond.asked', 'What {field} is asked', { field: f.label })" (change)="edit(i, { test: $any($event.target).value })">
                @for (k of testsOf(api, f); track k) {<option [value]="k" [selected]="k === l.test">{{ testSaid(kindOf(api, f), k) }}</option>}
              </select>
              @if (asked(l.test)) {
                @if (picks(api, f)) {<app-choose [object]="object()" [field]="f" [values]="l.value" [label]="t('flow.cond.compared', 'The value {field} is compared with', { field: f.label })" (changed)="edit(i, { value: $event })" />}
                @else {<input class="chip" [class.need]="!l.value.length" [type]="inputType(f)" [attr.inputmode]="inputType(f) === 'number' ? 'decimal' : null" [typed]="typed(api, f, l.value[0])" [placeholder]="api.kind(f) === 'duration' ? '1h 30m' : t('flow.need.value', 'a value')" [attr.aria-label]="t('flow.cond.compared', 'The value {field} is compared with', { field: f.label })" (input)="write(i, f, $any($event.target).value)" />}
              }
            }
            <button type="button" class="cd-x" [attr.aria-label]="t('flow.cond.take', 'Take line {n} away', { n: i + 1 })" (click)="drop(i)"><app-i m="close" [s]="14" [b]="true" /></button>
            @for (e of wrongAt(i); track e) {<app-late class="cd-w">{{ e }}</app-late>}
          </div>
        }
      </div>
    }
    @if (kinds()) {<app-flow-match [object]="object().name" [all]="others()" [formula]="!writing()" [said]="saidOf()" (changed)="put({ others: $event })" (added)="tidy()" (written)="tidy(); writing.set(true)"><ng-container ngProjectAs="[last]"><ng-container *ngTemplateOutlet="written" /></ng-container><ng-container *ngTemplateOutlet="more" /></app-flow-match>}
    @else {<ng-container *ngTemplateOutlet="written" /><div class="cd-a"><ng-container *ngTemplateOutlet="more" />@if (!writing()) {<button type="button" class="btn quiet sm" (click)="tidy(); writing.set(true)"><app-i m="edit" [s]="16" />{{ t('flow.cond.formula', 'Write a formula') }}</button>}</div>}
    <ng-template #written>
      @if (writing()) {
        <div class="fs-m" role="group" [attr.aria-label]="t('flow.match.formula', 'A formula')"><div class="fs-mh"><b>{{ t('flow.match.formula', 'A formula') }}</b><span class="grow"></span><button type="button" class="btn quiet sm icon" [attr.aria-label]="t('flow.cond.no_formula', 'Take the formula away')" (click)="writing.set(false); put({ formula: '' }); checked.emit('')"><app-i m="close" [s]="14" [b]="true" /></button></div>
          <app-formula [inputId]="inputId()" [rows]="rows()" [label]="label()" [help]="changes() ? 'change' : 'condition'" [example]="example()" [placeholder]="placeholder()" [value]="formula()" (valueChange)="put({ formula: $event }); checked.emit($event)" [fields]="fields()" [error]="wrong()?.text" [pos]="wrong()?.pos" [ok]="ok()" /></div>
      }
    </ng-template>
    <ng-template #more>@if (told().length === lines().length) {<button type="button" class="btn quiet sm" (click)="add()"><app-i m="add" [s]="14" [b]="true" />{{ lines().length ? t('flow.cond.more', '{any, select, yes {Or} other {And}}', { any: any() ? 'yes' : 'no' }) : t('flow.cond.field', 'A field') }}</button>}</ng-template>
  `,
})
export class FlowIf {
  protected readonly t = t;
  readonly object = input.required<Obj>();
  readonly formula = input('');
  readonly match = input<Filter[]>([]);
  readonly fields = input<Field[]>([]);
  readonly changes = input(false);
  /** Whether it may ask of more than the record's own fields. */
  readonly kinds = input(true);
  /** What the server said of it: of the formula at '', and of each condition at its number. */
  readonly said = input<Said>({});
  readonly ok = input('');
  readonly rows = input(2);
  readonly inputId = input('cd');
  readonly label = input('');
  readonly placeholder = input('');
  readonly changed = output<Asked>();
  readonly checked = output<string>();

  protected readonly api = inject(Api);
  protected readonly testsOf = testsOf;
  protected readonly testSaid = testSaid;
  protected readonly kindOf = kindOf;
  protected readonly picks = picks;
  protected readonly asked = asked;
  protected readonly example = computed(() => exampleOf(this.fields(), f => this.api.kind(f)));
  protected readonly offered = computed(() => askable(this.api, this.object()));
  protected readonly writing = signal(false);
  protected readonly lines = signal<Line[]>([]);
  protected readonly any = signal(false);
  protected readonly others = signal<Filter[]>([]);
  protected readonly wrong = computed(() => this.said()['']);
  /** What others are wrong with is numbered after the lines, which come first or as one. */
  protected readonly saidOf = computed(() => {
    const before = this.any() && this.told().length > 1 ? 1 : this.told().length;
    return Object.fromEntries(Object.entries(this.said()).flatMap(([at, v]) => { const [n, ...rest] = at.split('.'); return at && +n >= before ? [[[+n - before, ...rest].join('.'), v]] : []; }));
  });
  protected readonly told = computed(() => this.lines().filter(l => l.field));
  private wrote = '\u0000';

  constructor() {
    effect(() => {
      const formula = this.formula(), match = this.match(), now = JSON.stringify([formula, match]);
      untracked(() => {
        if (now === this.wrote) return;
        this.wrote = now;
        const held = linesOf(this.api, this.object(), match), got = formula.trim() && !held.lines.length ? linesIn(this.api, this.object(), formula) : undefined, read = got?.lines.some(l => l.test === 'changed') ? undefined : got;
        this.lines.set(read?.lines ?? (held.lines.length || held.others.length || formula.trim() ? held.lines : [blank()]));
        this.any.set(read?.any ?? held.any);
        this.others.set(held.others);
        this.writing.set(!!formula.trim() && !read);
      });
    });
  }

  protected fieldOf(name: string) { return this.object().fields.find(f => f.name === name); }
  protected inputType(f: Field) { return this.api.kind(f) === 'duration' ? 'text' : ({ number: 'number', date: 'date' } as Record<string, string>)[kindOf(this.api, f)] ?? 'text'; }
  protected readonly typed = typed;
  protected write(i: number, f: Field, text: string) {
    const kind = this.api.kind(f), v = kind === 'duration' ? (this.api.seconds(text) ?? text) : kindOf(this.api, f) !== 'number' ? text : kind === 'currency' ? this.api.toMinor(+text) : +text;
    this.edit(i, { value: text.trim() ? [v] : [] });
  }
  protected wrongAt(i: number) {
    const n = this.lines().slice(0, i).filter(l => l.field).length, at = this.any() && this.told().length > 1 ? `0.value.${n}` : `${n}`;
    return this.lines()[i].field ? Object.entries(this.said()).filter(([k]) => k === at || k.startsWith(at + '.')).map(([, e]) => e.text) : [];
  }

  protected setField(i: number, name: string) { this.edit(i, { field: name, test: testsOf(this.api, this.fieldOf(name)!)[0], value: [] }); }
  protected add() { this.lines.update(ls => [...ls, blank()]); }
  protected drop(i: number) { this.lines.update(ls => ls.filter((_, j) => j !== i)); this.emit(); }
  protected tidy() { this.lines.set(this.told()); }
  protected edit(i: number, patch: Partial<Line>) { this.lines.update(ls => ls.map((l, j) => (j === i ? { ...l, ...patch, test: (patch.test ?? l.test) as Test } : l))); this.emit(); }
  protected put(to: { formula?: string; others?: Filter[] }) {
    if (to.others) this.others.set(to.others);
    this.emit(to.formula);
  }
  protected emit(formula = this.writing() ? this.formula() : '') {
    const match = filtersOf(this.api, this.object(), this.lines(), this.any(), this.others());
    this.wrote = JSON.stringify([formula, match]);
    this.changed.emit({ formula, match });
  }
}
