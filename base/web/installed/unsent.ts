import { HttpClient, HttpErrorResponse } from '@angular/common/http';
import { Service, computed, effect, inject, signal, untracked } from '@angular/core';
import { firstValueFrom } from 'rxjs';
import { Api, refusal } from '../api';
import { app } from '../manifest';

/** Something written that hasn't gone: it waits for a connection, or was refused and why. */
export interface Waits { client: string; path: string; body: Record<string, unknown>; at: number; why?: string }

const isAway = (e: unknown) => e instanceof HttpErrorResponse && (e.status === 0 || (e.status > 501 && e.status < 505)), isOut = (e: unknown) => e instanceof HttpErrorResponse && e.status === 401;

/**
 * What is written goes at once, in the order it was written, or once there is a connection, by whichever page is open then. Each has a
 * name, `client`, in what is sent: a route that is given one again answers as it did the first time, or a line cut off is said twice.
 */
@Service()
export class Unsent {
  private readonly http = inject(HttpClient);
  private readonly api = inject(Api);
  private readonly at = computed(() => `${app.id}.unsent.${this.api.me()?.id}`);
  private readonly told = new Map<string, (answer: unknown) => void>();
  readonly all = signal<Waits[]>([]);
  private wait = 0;

  constructor() {
    if (!this.api.browser) return;
    effect(() => { if (this.api.me()) untracked(() => this.all.set(this.kept())); });
    effect(() => { if (this.api.opened() && this.api.me()) untracked(() => this.go()); });
    addEventListener('storage', e => { if (e.key === this.at()) this.all.set(this.kept()); });
    addEventListener('online', () => this.go());
  }

  /** The answer comes once it has gone: never, where it is refused or the page closes first. */
  send<T>(path: string, body: Record<string, unknown>): Promise<T> {
    const client = crypto.randomUUID();
    this.keep(all => [...all, { client, path, body: { client, ...body }, at: Date.now() }]);
    this.go();
    return new Promise(done => this.told.set(client, done as (answer: unknown) => void));
  }
  again(client: string) { this.keep(all => all.map(one => (one.client === client ? { ...one, why: undefined } : one))); this.go(); }
  drop(client: string) { this.keep(all => all.filter(one => one.client !== client)); }

  private kept(): Waits[] { return JSON.parse(localStorage.getItem(this.at()) ?? '[]'); }
  private keep(to: (all: Waits[]) => Waits[]) {
    const all = to(this.kept());
    if (all.length) localStorage.setItem(this.at(), JSON.stringify(all)); else localStorage.removeItem(this.at());
    this.all.set(all);
  }

  private go() {
    return navigator.locks.request(this.at(), async () => {
      for (let one; (one = this.kept().find(w => !w.why)); ) {
        const { client, path, body } = one;
        try {
          const answer = await firstValueFrom(this.http.post(path, body));
          this.told.get(client)?.(answer);
          this.told.delete(client);
          this.drop(client);
          this.wait = 0;
        } catch (e) {
          if (isOut(e)) return;
          if (isAway(e)) return void setTimeout(() => this.go(), this.wait = Math.min(2 * this.wait + 2000, 60_000));
          this.keep(all => all.map(w => (w.client === client ? { ...w, why: refusal(e).lines.map(l => l.text).join(' ') } : w)));
        }
      }
    });
  }
}
