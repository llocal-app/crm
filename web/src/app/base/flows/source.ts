import { Component, computed, inject, input, output } from '@angular/core';
import { Api, Filter } from '../api';
import { t } from '../i18n';
import { FilterAdd } from '../list/filters';
import { Glyph, Late } from '../marks/marks';
import { Pop } from '../marks/pop';
import { Step } from '../setup/api';
import { FlowPicks } from './picks';
import type { Said } from './step';
import { Row, joins, sourceOf, spliced } from './tree';
import { Words, matches } from './words';

@Component({
  selector: 'app-flow-where',
  imports: [FilterAdd, Glyph, Pop, Words],
  host: { class: 'fs-where' },
  template: `
    @for (f of filters(); track $index) {<span class="chip fs-cond"><app-words [words]="said(f)" /><button type="button" class="x" [attr.aria-label]="t('flow.where_drop', 'Drop this filter')" (click)="changed.emit(spliced(filters(), $index, 1))"><app-i m="close" [s]="12" [b]="true" /></button></span>}
    <button type="button" class="btn quiet sm" #b (click)="adder.toggle(b)"><app-i m="add" [s]="14" [b]="true" />{{ t('flow.where_add', 'Filter') }}</button>
    <app-pop #adder role="dialog" [label]="t('flow.where_add', 'Filter')" look="pop">@if (adder.open()) {<app-filter-add [object]="object()" (add)="changed.emit([...filters(), ...$event]); adder.close()" />}</app-pop>
  `,
})
export class FlowWhere {
  readonly object = input.required<NonNullable<ReturnType<Api['object']>>>();
  readonly filters = input<Filter[]>([]);
  readonly changed = output<Filter[]>();
  private readonly api = inject(Api);
  private readonly names = inject(FlowPicks).names;
  protected readonly t = t;
  protected readonly spliced = spliced;
  protected said(f: Filter) { return matches(this.api, this.object().name, [f], this.names()); }
}

@Component({
  selector: 'app-flow-source',
  imports: [FlowWhere, Late],
  host: { style: 'display:contents' },
  template: `
    @let s = step();
    <div class="field"><label [for]="id() + 'src'">{{ label() || t('flow.source.which', 'Which records') }}</label><select [id]="id() + 'src'" [class.invalid]="!!said()['over']" (change)="choose($any($event.target).value)"><option value="">{{ t('in.choose', 'Choose') }}</option>
      @if (related().length) {<optgroup [label]="t('flow.source.its', 'Tied to this {object, lower}', { object: api.object(row().object ?? '')?.label })">@for (j of related(); track j.over) {<option [value]="'over:' + j.over" [selected]="s.over === j.over">{{ j.label }}</option>}</optgroup>}
      @if (row().found || row().made) {<optgroup [label]="t('flow.source.before', 'From a step before')">@if (row().found) {<option value="over:found" [selected]="s.over === 'found'">{{ t('flow.source.found', 'What was looked up') }}</option>}@if (row().made) {<option value="over:made" [selected]="s.over === 'made'">{{ t('flow.source.made', 'What was just made') }}</option>}</optgroup>}
      <optgroup [label]="t('flow.source.query', 'Every one a filter finds')">@for (o of objects(); track o.name) {<option [value]="'object:' + o.name" [selected]="!s.over && s.object === o.name">{{ o.plural_label }}</option>}</optgroup>
    </select>@if (said()['over']; as e) {<app-late>{{ e.text }}</app-late>}</div>
    @if (to(); as o) {<div class="field"><span class="field-label">{{ t('flow.where_label', 'Where') }}</span><app-flow-where [object]="o" [filters]="s.where ?? []" (changed)="patch.emit({ where: $event.length ? $event : undefined })" />@for (e of wrong(); track e) {<app-late>{{ e }}</app-late>}</div>}
    @if (many()) {
      <div class="fs-row">
        <div class="field"><label [for]="id() + 'srt'">{{ t('flow.source.sort', 'In order of') }}</label><select [id]="id() + 'srt'" (change)="patch.emit({ sort: $any($event.target).value || undefined })"><option value="">{{ t('flow.source.name', 'Name') }}</option>@for (f of sorts(); track f.name) {<option [value]="f.name" [selected]="s.sort === f.name">{{ f.label }}</option><option [value]="'-' + f.name" [selected]="s.sort === '-' + f.name">{{ t('flow.source.down', '{field}, highest first', { field: f.label }) }}</option>}</select></div>
        <div class="field"><label [for]="id() + 'mst'">{{ t('flow.source.most', 'At most') }}</label><input [id]="id() + 'mst'" type="number" min="1" max="1000" class="fs-n" [placeholder]="s.do === 'each' ? '1000' : '100'" [value]="s.most || ''" (input)="patch.emit({ most: +$any($event.target).value || undefined })" /></div>
      </div>
    }
  `,
})
export class FlowSource {
  readonly step = input.required<Step>();
  readonly row = input.required<Row>();
  readonly said = input<Said>({});
  readonly id = input('src');
  readonly label = input('');
  readonly patch = output<Partial<Step>>();
  protected readonly api = inject(Api);
  protected readonly t = t;
  protected readonly related = computed(() => (this.step().do === 'find' ? [] : joins(this.api, this.row().object ?? '')));
  protected readonly objects = computed(() => (this.api.cat()?.objects ?? []).filter(o => o.kind === 'record'));
  protected readonly to = computed(() => this.api.object(sourceOf(this.api, this.step(), this.row()) ?? ''));
  protected readonly sorts = computed(() => (this.to()?.fields ?? []).filter(f => ['number', 'currency', 'percent', 'date', 'datetime'].includes(this.api.kind(f))));
  protected readonly many = computed(() => !!this.to() && (!this.step().over || this.step().over!.includes(':') || ['found', 'made'].includes(this.step().over!)));
  protected readonly wrong = computed(() => Object.entries(this.said()).filter(([k]) => k.startsWith('where')).map(([, e]) => e.text));
  protected choose(v: string) {
    const [how, ...rest] = v.split(':'), over = how === 'over' ? rest.join(':') : undefined;
    this.patch.emit({ over, object: how === 'object' ? rest[0] : undefined, where: undefined, sort: undefined });
  }
}
