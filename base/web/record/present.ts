import { Component, DestroyRef, effect, inject, input, signal } from '@angular/core';
import { Api } from '../api';
import { t } from '../i18n';
import { Face } from '../marks/marks';
import { Present, RecordApi } from './api';

@Component({
  selector: 'app-present',
  imports: [Face],
  host: { class: 'avs lap', 'aria-live': 'polite' },
  template: `@for (p of others(); track p.id) {<span class="here" role="img" [attr.aria-label]="said(p)" [title]="said(p)"><app-face [name]="p.name" size="sm" />@if (p.typing) {<span class="dots" aria-hidden="true"><i></i><i></i><i></i></span>}</span>}`,
  styles: `.here{position:relative;display:inline-flex;border-radius:50%}.here .dots{position:absolute;inset:auto auto -7px 50%;translate:-50% 0;scale:.6}`,
})
export class Here {
  readonly object = input.required<string>();
  readonly id = input.required<number>();
  readonly typing = input('');
  protected readonly others = signal<Present[]>([]);

  constructor() {
    const api = inject(Api), records = inject(RecordApi);
    const here = () => { if (!document.hidden) records.here(this.object(), this.id(), this.typing()).catch(() => undefined); };
    const look = () => records.present(this.object(), this.id()).then(all => this.others.set(all), () => undefined);
    effect(onCleanup => {
      const object = this.object(), id = this.id();
      look();
      onCleanup(() => { this.others.set([]); records.left(object, id).catch(() => undefined); });
    });
    effect(here);
    const beat = setInterval(here, 20_000), stop = api.onChange((what, id) => { if (what === '*' || (what === 'presence' && id === this.id())) look(); });
    inject(DestroyRef).onDestroy(() => { clearInterval(beat); stop(); });
  }

  protected said(p: Present) { return p.typing ? t('present.writing', '{name} is writing here', { name: p.name }) : t('present.here', '{name} has this open', { name: p.name }); }
}
