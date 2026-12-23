import { NgComponentOutlet } from '@angular/common';
import { Component, computed, inject, input, output, signal } from '@angular/core';
import { Api, Filter } from '../api';
import { t } from '../i18n';
import { Glyph, Late } from '../marks/marks';
import { Pop } from '../marks/pop';
import { own, ownCondition } from './kinds';
import { FlowPicks } from './picks';
import { FlowWhere } from './source';
import type { Said } from './step';
import { joins, spliced } from './tree';
import { people } from './whom';
import { Words, comparing, matches } from './words';

const fresh: Record<string, Filter> = { related: { field: '', op: 'some', value: [] }, person: { field: '@person', op: 'in_team', value: '' }, files: { field: '@files', op: 'some' }, values: { field: '', op: '=', value: '' } };

@Component({
  selector: 'app-flow-match',
  imports: [FlowWhere, Glyph, Late, NgComponentOutlet, Pop, Words],
  host: { class: 'fs-match' },
  template: `
    @for (f of all(); track $index; let i = $index) {
      <div class="fs-m">
        @if (sortOf(f); as sort) {
          <div class="fs-mh"><b>{{ sayOf(sort) }}</b><span class="grow"></span><button type="button" class="btn quiet sm icon" [attr.aria-label]="t('flow.match.drop', 'Drop this condition')" (click)="changed.emit(spliced(all(), i, 1))"><app-i m="close" [s]="14" [b]="true" /></button></div>
          @switch (sort) {
            @case ('related') {
              <div class="fs-row">
                <select [attr.aria-label]="t('flow.match.how_many', 'How many')" (change)="put(i, { op: $any($event.target).value })">@for (o of quantities; track o[0]) {<option [value]="o[0]" [selected]="f.op === o[0]">{{ o[1] }}</option>}</select>
                <select [attr.aria-label]="t('flow.match.related', 'Related records')" (change)="put(i, { field: $any($event.target).value, value: [] })"><option value="">{{ t('in.choose', 'Choose') }}</option>@for (j of related(); track j.over) {<option [value]="j.over" [selected]="f.field === j.over">{{ j.label }}</option>}</select>
              </div>
              @if (relatedTo(f); as o) {<app-flow-where [object]="o" [filters]="f.value ?? []" (changed)="put(i, { value: $event })" />}
            }
            @case ('person') {
              <div class="fs-row">
                <select [attr.aria-label]="t('flow.match.person_how', 'How')" (change)="put(i, { op: $any($event.target).value, value: '' })">@for (o of ways; track o[0]) {<option [value]="o[0]" [selected]="f.op === o[0]">{{ o[1] }}</option>}</select>
                <select [attr.aria-label]="t('flow.match.person_what', 'Which')" (change)="put(i, { value: f.op === 'in_team' ? +$any($event.target).value : $any($event.target).value })"><option value="">{{ t('in.choose', 'Choose') }}</option>@for (o of whoOf(f); track o[0]) {<option [value]="o[0]" [selected]="f.value + '' === o[0] + ''">{{ o[1] }}</option>}</select>
              </div>
            }
            @case ('files') {
              <select [attr.aria-label]="t('flow.match.files_label', 'Files')" (change)="put(i, { op: $any($event.target).value })"><option value="some" [selected]="f.op === 'some'">{{ t('flow.match.has_files', 'It has some') }}</option><option value="none" [selected]="f.op === 'none'">{{ t('flow.match.has_none', 'It has none') }}</option></select>
            }
            @case ('values') {
              <div class="fs-cmp">
                <input [placeholder]="eg" [attr.aria-label]="t('flow.match.first', 'First value')" [value]="f.field" (input)="put(i, { field: $any($event.target).value })" />
                <select [attr.aria-label]="t('flow.match.compared', 'Compared how')" (change)="put(i, { op: $any($event.target).value })">@for (o of comparisons; track o) {<option [value]="o" [selected]="f.op === o">{{ comparing(o) }}</option>}</select>
                @if (!['blank', 'not_blank'].includes(f.op)) {<input [attr.aria-label]="t('flow.match.second', 'Second value')" [value]="f.value ?? ''" (input)="put(i, { value: $any($event.target).value })" />}
              </div>
            }
            @default {<ng-container *ngComponentOutlet="ownCondition(sort)!.part; inputs: { filter: f, put: putting(i) }" />}
          }
        } @else {
          <div class="fs-mh"><app-words [words]="inWords(f)" /><span class="grow"></span><button type="button" class="btn quiet sm icon" [attr.aria-label]="t('flow.match.drop', 'Drop this condition')" (click)="changed.emit(spliced(all(), i, 1))"><app-i m="close" [s]="14" [b]="true" /></button></div>
        }
        @for (e of wrongAt(i); track e) {<app-late>{{ e }}</app-late>}
      </div>
    }
    <ng-content select="[last]" />
    <div class="fs-kinds"><ng-content />
      @for (k of beside(); track k) {<button type="button" class="btn quiet sm" (click)="add(k)"><app-i m="search" [s]="14" />{{ sayOf(k) }}</button>}
      <button type="button" class="btn quiet sm" #b aria-haspopup="menu" (click)="menu.toggle(b)"><app-i m="add" [s]="14" [b]="true" />{{ t('flow.match.more', 'Another kind of condition') }}</button></div>
    <app-pop #menu role="menu" [label]="t('flow.match.more', 'Another kind of condition')">
      @for (k of sorts(); track k) {<button type="button" role="menuitem" (click)="add(k)">{{ sayOf(k) }}</button>}
      @if (formula()) {<button type="button" role="menuitem" (click)="written.emit()">{{ t('flow.match.formula', 'A formula') }}</button>}
    </app-pop>
  `,
})
export class FlowMatch {
  readonly object = input<string>();
  readonly all = input<Filter[]>([]);
  readonly said = input<Said>({});
  /** Whether a formula is offered, after the rest. */
  readonly formula = input(false);
  readonly changed = output<Filter[]>();
  readonly added = output();
  readonly written = output();
  private readonly api = inject(Api);
  private readonly picking = inject(FlowPicks);
  protected readonly t = t;
  protected readonly comparing = comparing;
  protected readonly spliced = spliced;
  protected readonly eg = '{{Name}}';
  protected readonly comparisons = ['=', '!=', '>', '<', '>=', '<=', 'contains', 'matches', 'blank', 'not_blank'];
  protected readonly quantities: [string, string][] = [['some', t('flow.match.q_some', 'Some of')], ['all', t('flow.match.q_all', 'All of')], ['none', t('flow.match.q_none', 'None of')]];
  protected readonly ways: [string, string][] = [['in_team', t('flow.match.in_team', 'is in the team')], ['has_role', t('flow.match.has_role', 'holds the role')], ['is', t('flow.match.is', 'is the record’s')], ['is_not', t('flow.match.is_not', 'is not the record’s')]];
  protected readonly related = computed(() => joins(this.api, this.object() ?? ''));
  private readonly own = computed(() => Object.entries(own().conditions ?? {}).filter(([, c]) => c.many !== 'only' && (!c.on || c.on.includes(this.object() ?? ''))));
  protected readonly beside = computed(() => this.own().filter(([name, c]) => c.beside && !this.all().some(f => f.field === name)).map(([name]) => name));
  protected readonly sorts = computed(() => [...this.own().filter(([, c]) => !c.beside).map(([name]) => name), ...(this.object() ? ['related', 'person', 'files', 'values'] : ['person', 'values'])].filter(k => !own().without?.includes('if ' + k)));
  protected readonly ownCondition = ownCondition;
  protected sayOf(k: string) { return ownCondition(k)?.add() ?? { related: t('flow.match.related', 'Related records'), person: t('flow.match.person_label', 'Whoever set it off'), files: t('flow.match.files_label', 'Files'), values: t('flow.match.values', 'Two values') }[k]; }
  protected sortOf(f: Filter) { return ownCondition(f.field) ? f.field : f.field === '@person' ? 'person' : f.field === '@files' ? 'files' : ['some', 'all', 'none'].includes(f.op) ? 'related' : f.field.includes('{{') || !f.field ? 'values' : undefined; }
  protected relatedTo(f: Filter) { return this.related().find(j => j.over === f.field)?.to; }
  protected whoOf(f: Filter): [string | number, string][] {
    const a = this.picking.picks().access;
    if (f.op === 'in_team') return (a?.teams ?? []).map(g => [g.id, g.name]);
    if (f.op === 'has_role') return (a?.roles ?? []).map(r => [r.name, r.title]);
    return [['owner_id', this.api.field(this.object() ?? '', 'owner_id')?.label ?? ''], ...people(this.api, this.object())];
  }
  protected wrongAt(i: number) { return Object.entries(this.said()).filter(([k]) => k === `${i}` || k.startsWith(`${i}.`)).map(([, e]) => e.text); }
  protected inWords(f: Filter) { return matches(this.api, this.object(), [f], this.picking.names()); }
  protected put(i: number, patch: Partial<Filter>) { this.changed.emit(this.all().map((f, n) => (n === i ? { ...f, ...patch } : f))); }
  protected putting(i: number) { return (patch: Partial<Filter>) => this.put(i, patch); }
  protected add(k: string) {
    this.added.emit();
    this.changed.emit([...this.all(), fresh[k] ?? { field: k, op: '=', ...ownCondition(k)!.fresh }]);
  }
}
