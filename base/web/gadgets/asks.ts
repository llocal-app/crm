import { NgComponentOutlet } from '@angular/common';
import { Component, computed, effect, inject, input, model, signal, untracked } from '@angular/core';
import { Api, Field, Rec } from '../api';
import { InputOf } from '../form/input';
import { t } from '../i18n';
import { spanSaid } from '../list/filters';
import { Req } from '../marks/marks';
import { Picks } from './picks';
import { own } from '../reports/api';

let many = 0;

const spans = ['this_month', 'last_30_days', 'last_90_days', 'this_quarter', 'last_quarter', 'this_year', 'last_year'];

export const starts = (inputs: Field[]): Rec => Object.fromEntries(inputs.flatMap(f => { const v = f.values?.find(x => x.is_default) ?? (f.is_required && f.values?.length === 1 ? f.values[0] : undefined); return v ? [[f.name, v.value]] : []; }));
export const asked = (api: Api, inputs: Field[], during?: string, drawn = true): Field[] => [
  ...inputs,
  ...(during ? [{ id: 0, name: 'during', label: t('report.during', 'Over'), type: 'picklist', is_required: true, values: spans.map(x => ({ value: x, label: spanSaid(api, x), is_active: true })) }] : []),
  ...(drawn && own('*')?.query ? [{ id: 0, name: 'query', label: t('list.filters', 'Filters'), type: 'query' }] : []),
];

@Component({
  selector: 'app-asks',
  imports: [InputOf, NgComponentOutlet, Picks, Req],
  template: `@for (f of asks(); track f.name) {@if (f.type === 'query') {<div class="field wide"><span class="field-label">{{ f.label }}</span><ng-container *ngComponentOutlet="bar!; inputs: queried()" /></div>} @else if (f.type === 'multi_picklist') {<div class="field wide"><span class="field-label">{{ f.label }}</span><app-picks [of]="f" [held]="told()[f.name] ?? []" (changed)="several(f, $event)" /></div>} @else {<div class="field"><label [for]="id + f.name">{{ f.label }}@if (f.is_required && told()[f.name] == null) {<app-req />}</label><app-input object="" [field]="f" [rec]="rec()" [for]="id + f.name" (changed)="put($event, f)" /></div>}}`,
})
export class Asks {
  readonly asks = input.required<Field[]>();
  readonly told = model.required<Rec>();
  protected readonly id = `ask${++many}-`;
  protected readonly bar = own('*')?.query;
  protected readonly queried = computed(() => ({ query: this.told()['query'] ?? '', said: (query: string) => this.told.set({ ...this.told(), query: query || undefined }) }));
  private readonly api = inject(Api);
  private readonly names = signal<Rec>({});
  protected readonly rec = computed(() => ({ ...this.names(), ...this.told() }));

  constructor() {
    effect(() => {
      for (const f of this.asks()) {
        const id = this.told()[f.name], key = f.name + '.name', named = (name: unknown) => this.names.update(n => ({ ...n, [key]: name }));
        if (f.type !== 'lookup' || id == null || untracked(this.names)[key]) continue;
        const target = this.api.object(f.lookup!), name = target?.name_field ?? 'name';
        if (f.lookup === 'user' && this.api.people().has(id)) untracked(() => named(this.api.people().get(id)));
        else this.api.get(f.lookup!, id, [name]).then(r => named(r[name]), () => named('…'));
      }
    });
  }

  protected several(f: Field, values: string[] | null) { this.put({ [f.name]: values }, f); }
  protected put(change: Rec, f: Field) {
    const { [f.name]: value, ...names } = change;
    this.names.update(n => ({ ...n, ...names }));
    const { [f.name]: _, ...rest } = this.told();
    this.told.set(value == null ? rest : { ...rest, [f.name]: value });
  }
}
