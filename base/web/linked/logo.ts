import { Component, ViewEncapsulation, computed, inject, input } from '@angular/core';
import type { Sibling } from '../api';
import { LinkedApi } from './api';

/** An app's own icon, or its first letter. */
@Component({
  selector: 'app-logo',
  host: { class: 'logo', 'aria-hidden': 'true', '[title]': 'of().name' },
  styleUrl: './linked.css',
  encapsulation: ViewEncapsulation.None,
  template: `@if (icon(); as src) {<img [src]="src" alt="" />} @else {{{ of().name[0] }}}`,
})
export class Logo {
  readonly of = input.required<Sibling>();
  private readonly linked = inject(LinkedApi);
  protected readonly icon = computed(() => this.linked.places().find(p => p.address === this.of().address)?.icon);
  constructor() { this.linked.ask(); }
}
