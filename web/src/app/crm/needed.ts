import { Component, computed, input, output } from '@angular/core';
import { Field, Rec } from '../base/api';
import { InputOf } from '../base/form/input';
import { Info, Req } from '../base/marks/marks';
import { Need } from './support';

export const blankOf = (needs: Need[], rec: Rec) => needs.filter(n => rec[n.name] == null || rec[n.name] === '' || (Array.isArray(rec[n.name]) && !rec[n.name].length));

/** The fields a project of the linked app asks of every issue, drawn as this app draws its own. */
@Component({
  selector: 'app-needed',
  imports: [Info, InputOf, Req],
  host: { style: 'display:contents' },
  template: `
    @for (f of fields(); track f.name) {
      <div class="field"><label [for]="'nd-' + f.name">{{ f.label }}<app-req />@if (f.help) {<app-info [text]="f.help" />}</label>
        <app-input object="case" [field]="f" [rec]="rec()" [for]="'nd-' + f.name" [invalid]="missing().includes(f.name)" (changed)="changed.emit({ ...rec(), ...$event })" /></div>
    }`,
})
export class Needed {
  readonly needs = input.required<Need[]>();
  readonly rec = input.required<Rec>();
  readonly missing = input<string[]>([]);
  readonly changed = output<Rec>();
  protected readonly fields = computed(() => this.needs().map((n, i) => ({ id: -1 - i, ...n, is_required: true }) as Field));
}
