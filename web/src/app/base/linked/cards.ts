import { HttpClient } from '@angular/common/http';
import { Service, WritableSignal, computed, inject, signal } from '@angular/core';
import { firstValueFrom } from 'rxjs';
import { Api, Sibling, linkedApps } from '../api';
import { app } from '../manifest';
import { LinkedApi } from './api';

export type Tone = '' | 'todo' | 'progress' | 'done' | 'out' | 'dropped';
export interface Ask { name: string; title: string; kind: 'choice' | 'text' | 'words'; values: string[] }
export interface Act { tool: string; title: string; args: Record<string, unknown>; asks: Ask[] }
/** What an address shows whoever looks: words of the app it is of, which are text and nothing else. */
export interface Card { address: string; kind: string; key: string; title: string; status: string; tone: Tone; whose: { id: string; name: string } | null; facts: [string, string][]; acts: Act[] }
/** asked, and slow once that takes a while, as where its app was asleep; then here, hidden from whoever looks, or silent. */
export type State = 'asked' | 'slow' | 'here' | 'hidden' | 'silent';
export interface Shown { state: State; card?: Card }

const atOnce = 20, slowly = 2_000, longest = 12_000;

/** The cards of the addresses on a page: those on the screen are asked for together, and kept until something says they are stale. */
@Service()
export class Cards {
  private readonly http = inject(HttpClient);
  private readonly linked = inject(LinkedApi);
  private readonly kept = new Map<string, WritableSignal<Shown>>();
  private readonly seen = new Map<string, number>();
  private readonly stale = new Set<string>();
  private readonly due = new Set<string>();
  private readonly here = globalThis.location?.origin ?? '';
  private readonly own = computed<Sibling>(() => ({ slug: app.id, name: app.name, address: this.here }));

  constructor() {
    const api = inject(Api);
    api.onChange(object => {
      const told = object.startsWith('card ') ? object.slice(5) : '', ours = !!api.object(object) || object === 'activity';
      for (const [address, shown] of this.kept) if (object === '*' || (told ? address === told || shown().card?.address === told : ours && this.isOwn(address))) this.old(address);
    });
  }

  of(address: string) {
    let shown = this.kept.get(address);
    if (!shown) this.kept.set(address, (shown = signal<Shown>({ state: 'asked' })));
    return shown.asReadonly();
  }
  /** Whose address it is, of the apps this person has: none for one that is linked no more. */
  app(address: string): Sibling | undefined {
    const at = URL.parse(address, this.here || undefined)?.origin;
    return at === this.here ? this.own() : [...this.linked.places(), ...linkedApps()].find(p => URL.parse(p.address)?.origin === at);
  }
  isOwn(address: string) { return address.startsWith('/') || address.startsWith(this.here + '/'); }

  comes(address: string) {
    this.linked.ask();
    this.seen.set(address, (this.seen.get(address) ?? 0) + 1);
    if (this.stale.has(address) || ['asked', 'silent'].includes(this.of(address)().state)) this.ask(address);
  }
  goes(address: string) { this.seen.set(address, (this.seen.get(address) ?? 1) - 1); }
  again(address: string) {
    this.kept.get(address)?.update(was => (was.card ? was : { state: 'asked' }));
    this.ask(address);
  }
  private old(address: string) {
    this.stale.add(address);
    if (this.seen.get(address)) this.ask(address);
  }

  private ask(address: string) {
    if (!this.due.size) setTimeout(() => {
      const all = [...this.due];
      this.due.clear();
      for (const own of [true, false]) for (let some = all.filter(a => this.isOwn(a) === own); some.length; some = some.slice(atOnce)) this.askFor(some.slice(0, atOnce), own);
    });
    this.due.add(address);
  }
  private async askFor(some: string[], own: boolean) {
    for (const address of some) this.stale.delete(address);
    const put = (address: string, next: (was: Shown) => Shown) => this.kept.get(address)!.update(next);
    const slow = setTimeout(() => some.forEach(a => put(a, was => (was.state === 'asked' ? { state: 'slow' } : was))), slowly);
    // What doesn't answer is left out, one or all of them.
    const read = own
      ? firstValueFrom(this.http.get<(Card | null)[]>('/api/cards', { params: { addresses: some } })).then(cards => Object.fromEntries(some.map((a, i) => [a, cards[i]])))
      : firstValueFrom(this.http.get<Record<string, Card | null>>('/_llocal/cards', { params: { address: some } }));
    const said: Record<string, Card | null> = await Promise.race([read.catch(() => ({})), new Promise<{}>(done => setTimeout(() => done({}), longest))]);
    clearTimeout(slow);
    for (const address of some) {
      const card = said[address];
      // One that doesn't answer is shown as it was last, and asked for once more when it is next seen.
      if (card === undefined) this.stale.add(address);
      put(address, was => (card ? { state: 'here', card } : card === null ? { state: 'hidden' } : was.card ? was : { state: 'silent' }));
    }
  }
}
