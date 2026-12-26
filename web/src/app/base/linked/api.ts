import { HttpClient } from '@angular/common/http';
import { Service, inject, signal } from '@angular/core';
import { firstValueFrom } from 'rxjs';
import type { Sibling } from '../api';
import type { Act } from './cards';

/** A record of a linked app's, as that app tells of it to whoever looks: its words are text and nothing else. */
export interface There {
  id: number; kind: string; key?: string; title: string; status?: string; look?: string; tone?: 'todo' | 'progress' | 'done' | 'out' | 'dropped' | 'same'; is_over?: boolean;
  address: string; whose?: string; since?: string; note?: string; parted_at?: string; ends?: { at: string; tone: string }[];
}
/** `named` and `notes` are by the lines of the record's history and by its notes, and `sent` are the notes said there too. */
export interface Bound {
  app: Sibling; kind: string; records: There[]; is_hidden?: boolean; lost?: string[]; is_silent?: boolean; may_bind?: boolean;
  named?: Record<number, There>; notes?: Record<number, There>; sent?: number[];
}
/** The look of a status by what it amounts to in its own app. */
export const tones: Record<string, string> = { progress: 'new', done: 'solved', out: 'solved', dropped: 'closed' };
export interface Place extends Sibling { icon: string; here?: boolean }
export interface Found extends Place { asleep?: boolean; failed?: boolean; results: { title: string; address: string; kind: string; line: string }[] }
export interface Tool { name: string; title: string; about?: string; args?: { name: string; type: string; about?: string; is_needed?: boolean }[] }

@Service()
export class LinkedApi {
  private readonly http = inject(HttpClient);
  readonly places = signal<Place[]>([]);
  /** Of the records open so far: what a line of history and a note are of, and the app a note went to too. */
  readonly named = signal<Record<number, There>>({});
  readonly notes = signal<Record<number, There>>({});
  readonly sent = signal<Record<number, string>>({});
  tell(all: Bound[]) {
    for (const b of all) {
      this.named.update(was => ({ ...was, ...b.named }));
      this.notes.update(was => ({ ...was, ...b.notes }));
      this.sent.update(was => ({ ...was, ...Object.fromEntries((b.sent ?? []).map(id => [id, b.app.name])) }));
    }
  }
  private asked?: Promise<void>;
  /** Whether the host has said which apps there are. */
  readonly known = signal(false);

  ask() { return (this.asked ??= firstValueFrom(this.http.get<Place[]>('/_llocal/apps')).then(all => this.places.set(all.filter(a => !a.here)), () => {}).then(() => this.known.set(true))); }
  find(q: string, app = '', limit = 5) { return firstValueFrom(this.http.get<Found[]>('/_llocal/search', { params: { q, limit, ...(app && { app }) } })); }
  /** Whether the person may open an app: the host names only those to them. */
  opens(slug: string) { return this.places().some(p => p.slug === slug); }

  /** With no record there, it clears away what is linked no more. */
  part(object: string, id: number, app: string, kind: string, there = 0) { return firstValueFrom(this.http.post(`/api/linked/${object}/${id}/part`, { app, kind, there })); }
  findThere(app: string, kind: string, q: string) { return firstValueFrom(this.http.get<There[]>('/api/linked/find', { params: { app, kind, q } })); }
  tools(app: string, tool = '') { return firstValueFrom(this.http.get<Tool[]>('/api/linked/tools', { params: { app, tool } })); }
  act(address: string, act: Act, given: Record<string, unknown>) { return firstValueFrom(this.http.post<{ says: string }>('/api/linked/act', { address, act, given })); }
  sight() { return firstValueFrom(this.http.post<{ changed: boolean }>('/api/linked/sight', {})); }
}
