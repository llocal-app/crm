import { HttpClient } from '@angular/common/http';
import { Service, effect, inject, signal, untracked } from '@angular/core';
import { firstValueFrom } from 'rxjs';
import { Api } from '../api';

/** Nothing is as the device says. */
export type Choice = 'light' | 'dark' | null;

/** The look a person chose, light or dark, in an app whose index.html shows both. */
@Service()
export class Look {
  private readonly api = inject(Api);
  private readonly http = inject(HttpClient);
  readonly isOffered = typeof document !== 'undefined' && !!document.documentElement.dataset['look'];
  readonly choice = signal<Choice>(this.isOffered ? (localStorage.getItem('look') as Choice) : null);

  constructor() {
    if (this.isOffered) effect(() => { if (this.api.catalog.hasValue()) { const { look } = this.api.catalog.value().me; untracked(() => this.keep(look)); } });
  }

  choose(look: Choice) {
    this.keep(look);
    return firstValueFrom(this.http.patch('/api/me/settings', { look }));
  }

  private keep(look: Choice) {
    if (look) localStorage.setItem('look', look); else localStorage.removeItem('look');
    this.choice.set(look);
    // The page's own script shows it, as it does what another tab chose.
    dispatchEvent(new StorageEvent('storage'));
  }
}
