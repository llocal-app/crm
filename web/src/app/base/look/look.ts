import { HttpClient } from '@angular/common/http';
import { Service, computed, effect, inject, signal, untracked } from '@angular/core';
import { firstValueFrom } from 'rxjs';
import { Api } from '../api';

/** Nothing is as the device says. */
export type Choice = 'light' | 'dark' | null;

const page = typeof document === 'undefined' ? undefined : document.documentElement;
const kept = () => { try { return localStorage.getItem('look') as Choice; } catch { return null; } };

/** Light or dark: an app whose index.html sets `data-look` before the first paint has both, any other stays light. */
@Service()
export class Look {
  private readonly api = inject(Api);
  private readonly http = inject(HttpClient);
  private readonly device = signal<'light' | 'dark'>('light');
  readonly isOffered = !!page?.dataset['look'];
  readonly choice = signal<Choice>(kept());
  readonly now = computed(() => this.choice() ?? this.device());

  constructor() {
    if (!this.isOffered) return;
    const dark = matchMedia('(prefers-color-scheme: dark)'), asks = () => this.device.set(dark.matches ? 'dark' : 'light');
    asks();
    dark.addEventListener('change', asks);
    addEventListener('storage', e => { if (e.key === 'look') this.choice.set(kept()); });
    effect(() => { if (this.api.catalog.hasValue()) { const { look } = this.api.catalog.value().me; untracked(() => this.keep(look)); } });
    effect(() => {
      page!.dataset['look'] = this.now();
      for (const bar of document.querySelectorAll<HTMLMetaElement>('meta[name=theme-color]')) bar.content = getComputedStyle(page!).backgroundColor;
    });
  }

  choose(look: Choice) {
    this.keep(look);
    return firstValueFrom(this.http.patch('/api/me/settings', { look }));
  }

  private keep(look: Choice) {
    this.choice.set(look);
    try { if (look) localStorage.setItem('look', look); else localStorage.removeItem('look'); } catch {}
  }
}
