import { Component, DestroyRef, inject } from '@angular/core';
import { Api } from '../api';
import { LinkedApi } from './api';

const minute = 60_000;

/** Keeps what counts linked records fresh for whoever looks: the other app is asked which of them they may read. */
@Component({ selector: 'app-sight', template: '' })
export class Sight {
  constructor() {
    const api = inject(Api), linked = inject(LinkedApi), destroy = inject(DestroyRef);
    let last = 0, soon: ReturnType<typeof setTimeout> | undefined;
    const look = async () => {
      soon = undefined;
      last = Date.now();
      if ((await linked.sight()).changed) api.stir();
    };
    const every = setInterval(() => !document.hidden && Date.now() - last >= 4 * minute && look(), minute);
    destroy.onDestroy(() => { clearInterval(every); clearTimeout(soon); });
    destroy.onDestroy(api.onChange(object => { if (object === 'bond') soon ??= setTimeout(look, Math.max(0, last + minute + 1000 - Date.now())); }));
    look();
  }
}
