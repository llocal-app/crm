import { Component, inject } from '@angular/core';
import { RouterLink, RouterLinkActive } from '@angular/router';
import { Count, Glyph } from '../src/app/base/marks/marks-shell';
import { Radio, channels } from './radio';

@Component({
  imports: [Count, Glyph, RouterLink, RouterLinkActive],
  host: { style: 'display:contents' },
  template: `
    <div class="rail-head"><h2>Radio</h2></div>
    <nav class="scrolls rail-ways" aria-label="Channels">
      @for (c of channels; track c.id) {
        @let n = radio.unread(c.id);
        <a class="rail-way" [class.unread]="n" [routerLink]="['/radio', c.id]" routerLinkActive="on" ariaCurrentWhenActive="page"><app-i m="bell" [s]="18" />{{ c.name }}@if (n) {<app-count [n]="n" tone="new" />}</a>
      }
    </nav>
  `,
})
export class Channels {
  protected readonly radio = inject(Radio);
  protected readonly channels = channels;
}
