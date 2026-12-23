import { Component, DestroyRef, inject } from '@angular/core';
import { Api } from '../api';
import { LinkedApi } from './api';

const minute = 60_000;

/** Keeps what the person may read in linked apps up to date while they are here. The bell holds it: every page has one, loaded after the first. */
@Component({ selector: 'app-sight', template: '' })
export class Sight {
  constructor() {
    const api = inject(Api), linked = inject(LinkedApi), destroy = inject(DestroyRef);
    let last = 0, soon: ReturnType<typeof setTimeout> | undefined;
    const counts = () => api.cat()?.objects.some(o => o.fields.some(f => f.is_bound));
    const look = () => {
      soon = undefined;
      last = Date.now();
      linked.sight().then(x => x.changed && counts() && api.stir(), () => {});
    };
    const every = setInterval(() => !document.hidden && Date.now() - last >= 4 * minute && look(), minute);
    destroy.onDestroy(() => { clearInterval(every); clearTimeout(soon); });
    destroy.onDestroy(api.onChange(object => { if (object === 'bond') soon ??= setTimeout(look, Math.max(0, last + minute + 1000 - Date.now())); }));
    look();
  }
}
