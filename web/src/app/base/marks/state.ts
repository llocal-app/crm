import { Component, ViewEncapsulation, input } from '@angular/core';
import { Glyph, Meaning } from './marks';

@Component({
  selector: 'app-state',
  styleUrl: './state.css',
  encapsulation: ViewEncapsulation.None,
  imports: [Glyph],
  host: { class: 'cst', '[class.card]': '!flat()', '[class.small]': 'small()', '[attr.role]': 'tone() === "bad" ? "alert" : null' },
  template: `<span class="cst-t" [class.bad]="tone() === 'bad'" [class.watch]="tone() === 'watch'"><ng-content select="[tile]" />@if (m(); as g) {<app-i [m]="g" [s]="small() ? 18 : 24" />}</span><p>{{ line() }}</p><ng-content />`,
})
export class State {
  readonly m = input<Meaning>();
  readonly line = input.required<string>();
  readonly tone = input<'' | 'bad' | 'watch'>('');
  readonly flat = input(false);
  readonly small = input(false);
}
