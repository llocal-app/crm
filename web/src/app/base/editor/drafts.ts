import { HttpClient } from '@angular/common/http';
import { Service, Signal, computed, effect, inject, signal, untracked } from '@angular/core';
import { firstValueFrom } from 'rxjs';
import { Api } from '../api';
import { app } from '../manifest';
import { smallAt } from '../pictures/picture';
import type { Doc } from './doc';
import type { Put } from './paste';

/** Given is the file as it was picked, while this page is the one it was picked on. Part is how much of it is there, and failed that it didn't come: again has it sent anew. */
export interface Held { name: string; seen?: string; put: Promise<Put>; got: Signal<Put | undefined>; given?: File; part: Signal<number>; failed: Signal<boolean>; again?: () => void }
export interface Kept { doc: Doc; files: Held[] }
interface Said { doc: Doc; files: Put[] }

const pause = 3000;
const said = ({ doc, files }: Kept) => ({ doc, files: files.flatMap(f => { const got = f.got(); return got ? [{ file: got.file, name: got.name, shown: got.shown }] : []; }) });
const same = (a: Kept, b: Kept) => JSON.stringify(said(a)) === JSON.stringify(said(b));
/** One that is kept here already, as a box holds it. */
export const held = (put: Put): Held => ({ name: put.name, seen: put.shown ? smallAt(put.file) : undefined, put: Promise.resolve(put), got: signal(put), part: signal(1), failed: signal(false) });
const kept = ({ doc, files }: Said): Kept => ({ doc, files: files.map(held) });
const without = <T>(all: Map<string, T>, place: string) => new Map([...all].filter(([at]) => at !== place));

@Service()
export class Drafts {
  private readonly http = inject(HttpClient);
  private readonly api = inject(Api);
  private readonly there = signal(new Map<string, Kept>());
  // What the server hasn't been told of yet; undefined is one that is over.
  private readonly here = signal(new Map<string, Kept | undefined>());
  private readonly waits = new Map<string, ReturnType<typeof setTimeout>>();
  private readonly going = new Set<string>();
  private readonly found = new Map<string, number>();
  private told = 0;
  private readonly me = computed(() => this.api.me()?.id);
  private readonly mine = computed(() => `${app.id}.draft.${this.me()}.`);
  readonly places = computed(() => [...new Map([...this.there(), ...this.here()])].filter(([, one]) => one).map(([place]) => place));

  constructor() {
    effect(() => { if (this.me()) untracked(() => this.begin()); });
    this.api.onChange(object => { if (object === 'draft' || object === '*') this.again(); });
    document.addEventListener('visibilitychange', () => { if (document.hidden) for (const place of this.waits.keys()) this.tell(place, true); });
  }

  of(place: string): Kept | undefined { return this.here().has(place) ? this.here().get(place) : this.there().get(place); }

  keep(place: string, one: Kept | undefined) {
    this.found.delete(place);
    if (!one && !this.there().has(place) && !this.going.has(place)) return this.forget(place);
    this.here.update(all => new Map(all).set(place, one));
    localStorage.setItem(this.mine() + place, JSON.stringify({ ...(one && said(one)), at: Date.now() }));
    this.later(place, one ? pause : 0);
  }

  private begin() {
    const mine = this.mine(), here = new Map<string, Kept | undefined>();
    for (const at of Object.keys(localStorage).filter(at => at.startsWith(mine))) {
      const place = at.slice(mine.length), was = JSON.parse(localStorage.getItem(at)!) as { at: number } & Partial<Said>;
      here.set(place, was.doc ? kept(was as Said) : undefined);
      this.found.set(place, was.at);
    }
    this.here.set(here);
    this.again();
  }

  private again() {
    this.ask().then(() => { for (const place of this.here().keys()) if (!this.waits.has(place)) this.tell(place); }, () => {}); // With no line it is asked once there is one again.
  }

  private async ask(): Promise<void> {
    const at = this.told, all = await firstValueFrom(this.http.get<(Said & { place: string; changed_at: string })[]>('/api/drafts'));
    if (at !== this.told || this.going.size) return this.ask();
    const was = this.there();
    this.there.set(new Map(all.map(one => { const now = kept(one), old = was.get(one.place); return [one.place, old && same(old, now) ? old : now]; })));
    // What this browser never told, and another has since written over, is the older of the two.
    for (const one of all) if (Date.parse(one.changed_at) > this.found.get(one.place)!) this.forget(one.place);
    this.found.clear();
  }

  private later(place: string, after = pause) {
    clearTimeout(this.waits.get(place));
    this.waits.set(place, setTimeout(() => this.tell(place), after));
  }

  private async tell(place: string, leaving = false) {
    clearTimeout(this.waits.get(place));
    this.waits.delete(place);
    if (this.going.has(place)) return;
    const one = this.here().get(place), at = `/api/drafts/${place}`;
    this.going.add(place);
    try {
      await firstValueFrom(one ? this.http.put(at, said(one), { keepalive: leaving }) : this.http.delete(at, { keepalive: leaving }));
      this.there.update(all => (one ? new Map(all).set(place, one) : without(all, place)));
    } catch {
      return; // It is still in the page, and goes with the next word or once there is a line again.
    } finally {
      this.going.delete(place);
      this.told++;
    }
    if (this.here().get(place) === one) this.forget(place);
    else if (!this.waits.has(place)) this.later(place, this.here().get(place) ? pause : 0);
  }

  private forget(place: string) {
    this.here.update(all => without(all, place));
    localStorage.removeItem(this.mine() + place);
  }
}
