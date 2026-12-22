import { Component, computed, effect, inject, input, model, signal, untracked } from '@angular/core';
import { Api, Field, Rec } from '../api';
import { InputOf } from '../form/input';
import { Req } from '../marks/marks';

let many = 0;

@Component({
  selector: 'app-asks',
  imports: [InputOf, Req],
  template: `@for (f of asks(); track f.name) {<div class="field"><label [for]="id + f.name">{{ f.label }}@if (f.is_required && told()[f.name] == null) {<app-req />}</label><app-input object="" [field]="f" [rec]="rec()" [for]="id + f.name" (changed)="put($event, f)" /></div>}`,
})
export class Asks {
  readonly asks = input.required<Field[]>();
  readonly told = model.required<Rec>();
  protected readonly id = `ask${++many}-`;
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

  protected put(change: Rec, f: Field) {
    const { [f.name]: value, ...names } = change;
    this.names.update(n => ({ ...n, ...names }));
    const { [f.name]: _, ...rest } = this.told();
    this.told.set(value == null ? rest : { ...rest, [f.name]: value });
  }
}
