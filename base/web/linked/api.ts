import { HttpClient } from '@angular/common/http';
import { Service, inject, signal } from '@angular/core';
import { firstValueFrom } from 'rxjs';
import type { Sibling } from '../api';

/** A record of a linked app's, as that app tells of it to whoever looks: its words are text and nothing else. */
export interface There {
  id: number; kind: string; key?: string; title: string; status?: string; tone?: 'todo' | 'progress' | 'done'; is_over?: boolean;
  address: string; whose?: string; since?: string; note?: string; parted_at?: string;
}
export interface Bound { app: Sibling; kind: string; records: There[]; is_hidden?: boolean; is_lost?: boolean; is_silent?: boolean; may_bind?: boolean }
export interface Place extends Sibling { icon: string; here?: boolean }
export interface Found extends Place { asleep?: boolean; failed?: boolean; results: { title: string; address: string; kind: string; line: string }[] }
export interface Tool { name: string; title: string; about?: string; args?: { name: string; type: string; about?: string; is_needed?: boolean }[] }

@Service()
export class LinkedApi {
  private readonly http = inject(HttpClient);
  /** The person's other apps, which the host names only to an app it knows. */
  readonly places = signal<Place[]>([]);
  private asked?: Promise<void>;

  ask() { return (this.asked ??= firstValueFrom(this.http.get<Place[]>('/_llocal/apps')).then(all => this.places.set(all.filter(a => !a.here)), () => {})); }
  find(q: string, app = '') { return firstValueFrom(this.http.get<Found[]>('/_llocal/search', { params: { q, limit: 5, ...(app && { app }) } })); }

  bind(object: string, id: number, app: string, kind: string, there: number) { return firstValueFrom(this.http.post<There>(`/api/linked/${object}/${id}`, { app, kind, there })); }
  /** With no record there, it clears away what is linked no more. */
  part(object: string, id: number, app: string, kind: string, there = 0) { return firstValueFrom(this.http.post(`/api/linked/${object}/${id}/part`, { app, kind, there })); }
  findThere(app: string, kind: string, q: string) { return firstValueFrom(this.http.get<There[]>('/api/linked/find', { params: { app, kind, q } })); }
  tools(app: string, tool = '') { return firstValueFrom(this.http.get<Tool[]>('/api/linked/tools', { params: { app, tool } })); }
  sight() { return firstValueFrom(this.http.post<{ changed: boolean }>('/api/linked/sight', {})); }
}
