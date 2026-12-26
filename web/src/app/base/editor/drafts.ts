import { HttpClient } from '@angular/common/http';
import { Service, Signal, computed, effect, inject, signal, untracked } from '@angular/core';
import { firstValueFrom } from 'rxjs';
import { Api } from '../api';
import { app } from '../manifest';
import type { Doc } from './doc';
import type { Put } from './paste';
import { fileAt } from './read';

/** A file beside what is being written: `seen` is a picture of it at once, and `got` what it became here once it has come. */
export interface Held { name: string; seen?: string; put: Promise<Put>; got: Signal<Put | undefined> }
export interface Kept { doc: Doc; files: Held[] }
interface Said { doc: Doc; files: Put[] }

const pause = 3000;
const said = ({ doc, files }: Kept) => ({ doc, files: files.flatMap(f => f.got() ?? []) });
const same = (a: Kept, b: Kept) => JSON.stringify(said(a)) === JSON.stringify(said(b));
const held = (put: Put): Held => ({ name: put.name, seen: put.shown ? fileAt(put.file) : undefined, put: Promise.resolve(put), got: signal(put) });
const kept = ({ doc, files }: Said): Kept => ({ doc, files: files.map(held) });
const without = <T>(all: Map<string, T>, place: string) => new Map([...all].filter(([at]) => at !== place));

/** What is written and not sent, by its place: in the page at each letter, and on the server once the hand rests, so it goes on at another device. */
@Service()
export class Drafts {
  private readonly http = inject(HttpClient);
  private readonly api = inject(Api);
  private readonly there = signal(new Map<string, Kept>());
  /** What the server hasn't been told of yet; undefined is one that is over. */
  private readonly here = signal(new Map<string, Kept | undefined>());
  private readonly waits = new Map<string, ReturnType<typeof setTimeout>>();
  private readonly going = new Set<string>();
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
    if (!one && !this.there().has(place) && !this.going.has(place)) return this.forget(place);
    this.here.update(all => new Map(all).set(place, one));
    localStorage.setItem(this.mine() + place, JSON.stringify(one ? said(one) : null));
    this.later(place, one ? pause : 0);
  }

  private begin() {
    const mine = this.mine();
    for (const at of Object.keys(localStorage)) {
      if (!at.startsWith(mine)) continue;
      const place = at.slice(mine.length), was = JSON.parse(localStorage.getItem(at)!) as Said | null;
      this.here.update(all => new Map(all).set(place, was ? kept(was) : undefined));
    }
    this.again();
  }

  private again() {
    this.ask().catch(() => {}); // With no line it is asked once there is one again.
    for (const place of this.here().keys()) if (!this.waits.has(place)) this.tell(place);
  }

  private async ask() {
    const at = this.told, all = await firstValueFrom(this.http.get<(Said & { place: string })[]>('/api/drafts'));
    if (at !== this.told || this.going.size) return void this.ask();
    const was = this.there();
    this.there.set(new Map(all.map(one => { const now = kept(one), old = was.get(one.place); return [one.place, old && same(old, now) ? old : now]; })));
  }

  private later(place: string, after = pause) {
    clearTimeout(this.waits.get(place));
    this.waits.set(place, setTimeout(() => this.tell(place), after));
  }

  private async tell(place: string, leaving = false) {
    clearTimeout(this.waits.get(place));
    this.waits.delete(place);
    if (this.going.has(place)) return;
    const one = this.here().get(place), at = `/api/drafts/${encodeURIComponent(place)}`;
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
