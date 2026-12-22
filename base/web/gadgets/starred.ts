import { Component, inject, input } from '@angular/core';
import { RouterLink } from '@angular/router';
import { Api } from '../api';
import { num } from '../format';
import { t } from '../i18n';
import { Glyph, Tile } from '../marks/marks';

export interface StarredView { id: number; object: string; name: string; count: number }

@Component({
  selector: 'app-starred',
  imports: [Glyph, RouterLink, Tile],
  template: `
    @if (!data().length) {<p class="gd-none"><app-i m="star" [s]="16" />{{ t('starred.none', 'Star a view and it is kept here') }}</p>}
    <ul class="gd-stars">
      @for (v of data(); track v.id) {<li><a [routerLink]="['/o', v.object]" [queryParams]="{ view: v.id }"><app-tile [object]="v.object" size="sm" /><span><b>{{ v.name }}</b><small class="meta">{{ api.object(v.object)?.plural_label }}</small></span><b class="n">{{ num(v.count) }}</b></a></li>}
    </ul>
  `,
})
export class StarredBody {
  readonly data = input.required<StarredView[]>();
  protected readonly api = inject(Api);
  protected readonly num = num;
  protected readonly t = t;
}
