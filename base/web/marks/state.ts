import { Component, ViewEncapsulation, input } from '@angular/core';
import { Glyph, Meaning } from './marks';

/**
 * Every empty, failed or refused state in the app, drawn one way: a tinted tile with its glyph,
 * one line, and at most one action, inside the content's own card (`flat` when it already
 * stands in one). A failure's tile is red, the one red; everything else is at rest.
 *
 *   <crm-state m="failed" tone="bad" line="Tasks didn’t load."><button class="btn">Try again</button></crm-state>
 */
@Component({
  selector: 'crm-state',
  styleUrl: './state.css',
  encapsulation: ViewEncapsulation.None,
  imports: [Glyph],
  host: { class: 'cst', '[class.card]': '!flat()', '[class.small]': 'small()', '[attr.role]': 'tone() === "bad" ? "alert" : null' },
  template: `<span class="cst-t" [class.bad]="tone() === 'bad'" [class.watch]="tone() === 'watch'"><ng-content select="[tile]" />@if (m(); as g) {<crm-i [m]="g" [s]="small() ? 18 : 24" />}</span><p>{{ line() }}</p><ng-content />`,
})
export class State {
  readonly m = input<Meaning>();
  readonly line = input.required<string>();
  readonly tone = input<'' | 'bad' | 'watch'>('');
  readonly flat = input(false);
  readonly small = input(false);
}
