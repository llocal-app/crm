import { Component, computed, input } from '@angular/core';
import { hueOf } from '../marks/marks';

@Component({
  selector: 'app-mini',
  host: { class: 'mini', '[class.hued]': 'hue() != null', '[style.--h]': 'hue()', 'aria-hidden': 'true' },
  template: `
    <svg viewBox="0 0 96 56">
      @switch (kind()) {
        @case ('bars') {<rect x="8" y="9" width="62" height="8" rx="3" /><rect x="8" y="21" width="80" height="8" rx="3" /><rect x="8" y="33" width="46" height="8" rx="3" /><rect x="8" y="45" width="28" height="8" rx="3" class="soft" />}
        @case ('stacked') {<rect x="10" y="26" width="13" height="24" rx="2" /><rect x="10" y="14" width="13" height="10" rx="2" class="soft" /><rect x="31" y="18" width="13" height="32" rx="2" /><rect x="31" y="8" width="13" height="8" rx="2" class="soft" /><rect x="52" y="30" width="13" height="20" rx="2" /><rect x="52" y="20" width="13" height="8" rx="2" class="soft" /><rect x="73" y="12" width="13" height="38" rx="2" /><rect x="73" y="4" width="13" height="6" rx="2" class="soft" />}
        @case ('line') {<path class="area" d="M8 44 L28 36 L46 39 L64 22 L88 12 L88 52 L8 52 Z" /><path class="ln" d="M8 44 L28 36 L46 39 L64 22 L88 12" /><circle cx="88" cy="12" r="3.5" />}
        @case ('ring') {<circle class="track" cx="48" cy="28" r="18" /><circle class="arc" cx="48" cy="28" r="18" stroke-dasharray="72 113" transform="rotate(-90 48 28)" />}
        @case ('funnel') {<rect x="8" y="8" width="80" height="9" rx="3" /><rect x="18" y="21" width="60" height="9" rx="3" /><rect x="28" y="34" width="40" height="9" rx="3" /><rect x="38" y="47" width="20" height="7" rx="3" class="soft" />}
        @case ('number') {<rect x="18" y="16" width="60" height="16" rx="5" /><rect x="30" y="38" width="36" height="6" rx="3" class="soft" />}
        @case ('burn') {<path class="guide" d="M8 10 L88 50" /><path class="ln" d="M8 10 H22 V18 H38 V14 H50 V28 H64 V34" /><circle cx="64" cy="34" r="3.500" /><path class="soft-ln" d="M8 52 H88" />}
        @case ('rise') {<path class="guide" d="M8 16 H40 V10 H88" /><path class="ln" d="M8 48 H22 V40 H38 V30 H54 V22 H66" /><circle cx="66" cy="22" r="3.500" /><path class="soft-ln" d="M8 52 H88" />}
        @case ('pace') {<rect x="8" y="22" width="36" height="12" rx="4" /><rect x="47" y="22" width="41" height="12" rx="4" class="soft" /><path class="ln" d="M58 12 V44" />}
        @case ('bands') {<path class="area" d="M8 26 C28 22 40 24 60 14 S80 10 88 8 V52 H8z" /><path class="soft" d="M8 36 C30 34 46 34 62 26 S82 22 88 20 V52 H8z" /><path d="M8 46 C30 46 50 44 64 38 S82 34 88 32 V52 H8z" />}
        @case ('dots') {<path class="area" d="M8 30 C34 24 60 34 88 24 V44 C60 52 34 42 8 48z" /><path class="ln" d="M8 39 C34 33 60 43 88 34" /><circle class="soft" cx="20" cy="30" r="3" /><circle class="soft" cx="36" cy="44" r="3" /><circle class="soft" cx="52" cy="32" r="3" /><circle class="soft" cx="74" cy="44" r="3" /><circle cx="64" cy="9" r="4" />}
        @case ('bubbles') {<path class="soft-ln" d="M8 50 H88" /><circle class="soft" cx="22" cy="38" r="5" /><circle class="soft" cx="40" cy="30" r="8" /><circle class="soft" cx="76" cy="40" r="4" /><circle cx="62" cy="18" r="11" />}
        @case ('pairs') {<rect x="10" y="16" width="10" height="34" rx="2" class="soft" /><rect x="22" y="24" width="10" height="26" rx="2" /><rect x="40" y="10" width="10" height="40" rx="2" class="soft" /><rect x="52" y="20" width="10" height="30" rx="2" /><rect x="70" y="18" width="10" height="32" rx="2" class="soft" /><rect x="82" y="16" width="10" height="34" rx="2" />}
        @case ('heat') {@for (c of cells; track $index) {<rect [attr.x]="10 + ($index % 5) * 16" [attr.y]="6 + down($index, 5) * 15" width="13" height="12" rx="3" [attr.opacity]="c" />}}
        @case ('calendar') {<rect x="14" y="4" width="68" height="5" rx="2.500" class="soft" />@for (c of days; track $index) {<rect [attr.x]="14 + ($index % 7) * 10" [attr.y]="13 + down($index, 7) * 10" width="8" height="8" rx="2" [attr.opacity]="c" />}}
        @case ('road') {<path class="soft-ln" d="M8 28 H88" /><circle cx="20" cy="28" r="5" /><circle class="hole" cx="48" cy="28" r="4" /><circle class="hole" cx="76" cy="28" r="4" /><rect x="10" y="14" width="20" height="5" rx="2.500" class="soft" /><rect x="36" y="38" width="24" height="5" rx="2.500" class="soft" /><rect x="66" y="14" width="20" height="5" rx="2.500" class="soft" />}
        @case ('mine') {<circle cx="16" cy="12" r="4" /><rect x="26" y="9" width="52" height="6" rx="3" /><circle cx="16" cy="28" r="4" /><rect x="26" y="25" width="60" height="6" rx="3" class="soft" /><circle cx="16" cy="44" r="4" /><rect x="26" y="41" width="40" height="6" rx="3" class="soft" />}
        @case ('watched') {<path class="ln" d="M22 28 C34 12 62 12 74 28 C62 44 34 44 22 28z" /><circle cx="48" cy="28" r="7" />}
        @case ('stream') {<path class="soft-ln" d="M16 12 V46" /><circle cx="16" cy="11" r="5" /><rect x="28" y="8" width="54" height="6" rx="3" /><circle cx="16" cy="29" r="5" class="soft" /><rect x="28" y="26" width="42" height="6" rx="3" class="soft" /><circle cx="16" cy="47" r="5" class="soft" /><rect x="28" y="44" width="50" height="6" rx="3" class="soft" />}
        @case ('starred') {<path d="M20 5l3 6.200l6.800 1l-4.900 4.800l1.200 6.700L20 20.500l-6.100 3.200l1.200-6.700l-4.900-4.800l6.800-1z" /><rect x="38" y="11" width="46" height="6" rx="3" /><path class="soft" d="M20 31l3 6.200l6.800 1l-4.900 4.800l1.200 6.700L20 46.500l-6.100 3.200l1.200-6.700l-4.900-4.800l6.800-1z" /><rect x="38" y="37" width="34" height="6" rx="3" class="soft" />}
        @case ('note') {<rect x="12" y="8" width="44" height="7" rx="3.500" /><rect x="12" y="22" width="72" height="5" rx="2.500" class="soft" /><rect x="12" y="32" width="66" height="5" rx="2.500" class="soft" /><rect x="12" y="42" width="38" height="5" rx="2.500" class="soft" />}
        @default {<rect x="8" y="8" width="80" height="6" rx="3" /><rect x="8" y="20" width="80" height="6" rx="3" class="soft" /><rect x="8" y="32" width="80" height="6" rx="3" class="soft" /><rect x="8" y="44" width="52" height="6" rx="3" class="soft" />}
      }
    </svg>
  `,
})
export class Mini {
  readonly kind = input.required<string>();
  protected down(i: number, across: number) { return Math.floor(i / across); }
  protected readonly cells = [0.9, 0.35, 0.2, 0.55, 0.12, 0.4, 0.75, 0.3, 0.15, 0.5, 0.2, 0.45, 1, 0.3, 0.6];
  protected readonly days = [0.15, 0.15, 0.4, 0.15, 0.7, 0.15, 0.15, 0.3, 1, 0.15, 0.15, 0.5, 0.15, 0.15, 0.15, 0.4, 0.15, 0.8, 0.15, 0.15, 0.3, 0.15, 0.15, 0.6, 0.15, 0.15, 0.15, 0.15];
  readonly object = input('');
  protected readonly hue = computed(() => hueOf(this.object()));
}
