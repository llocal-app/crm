import { Component, input, output } from '@angular/core';
import { Glyph } from '../marks/marks';
import type { Meaning } from '../marks/marks-shell';

/** What a flow may start on or do, in its groups. */
@Component({
  selector: 'app-flow-menu',
  imports: [Glyph],
  host: { style: 'display:contents' },
  template: `@for (g of of(); track g[0]) {@if (g[1].length) {<div class="fw-kg" role="group" [attr.aria-label]="g[0]"><p class="cmenu-head" aria-hidden="true">{{ g[0] }}</p>@for (k of g[1]; track k.name) {<button type="button" role="menuitem" [class.on]="k.name === on()" (click)="chose.emit(k.name)"><app-i [m]="k.glyph" [s]="18" />{{ k.label }}</button>}</div>}}`,
})
export class FlowMenu {
  readonly of = input.required<(readonly [string, { name: string; label: string; glyph: Meaning }[]])[]>();
  readonly on = input('');
  readonly chose = output<string>();
}
