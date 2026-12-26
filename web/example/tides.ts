import { Component, inject } from '@angular/core';
import { Glyph } from '../src/app/base/marks/marks-shell';
import { Places } from '../src/app/base/shell/places';

const days = Array.from({ length: 40 }, (_, i) => ({ day: i + 1, high: `${6 + (i % 6)}:${10 + (i % 5) * 10}`, by: `${(1.8 + (i % 7) / 10).toFixed(1)} m` }));

@Component({
  host: { style: 'display:contents' },
  template: `
    <div class="rail-head"><h2>Tides</h2></div>
    <ul class="scrolls rail-ways">@for (d of days; track d.day) {<li><b>Day {{ d.day }}</b><span class="meta">High water {{ d.high }}, {{ d.by }}</span></li>}</ul>
  `,
  styles: `li{display:grid;padding:8px;border-radius:9px}b{font-weight:var(--weight-strong)}`,
})
export class Days { protected readonly days = days; }

@Component({
  imports: [Glyph],
  template: `<button type="button" class="tool only-phone" aria-label="Back" (click)="places.back()"><app-i m="back" [s]="24" /></button><p>Pick a day</p>`,
  styles: `p{margin:auto;color:var(--ink-mute)}`,
})
export class Tides { protected readonly places = inject(Places); }
