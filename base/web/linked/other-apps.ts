import { Component, inject } from '@angular/core';
import { LinkedApi } from './api';
import { Logo } from './logo';

@Component({
  selector: 'app-other-apps',
  imports: [Logo],
  host: { style: 'display:contents' },
  template: `
    @if (linked.places().length) {
      <hr />
      @for (a of linked.places(); track a.address) {<a role="menuitem" [href]="a.address"><app-logo [of]="a" />{{ a.name }}</a>}
    }
  `,
})
export class OtherApps {
  protected readonly linked = inject(LinkedApi);
  constructor() { this.linked.ask(); }
}
