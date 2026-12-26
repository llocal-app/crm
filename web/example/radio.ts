import { HttpClient } from '@angular/common/http';
import { Service, computed, inject, signal } from '@angular/core';
import { firstValueFrom } from 'rxjs';
import { Api } from '../src/app/base/api';

export interface Line { n: number; channel: number; by: string; body: string }
export const channels = [{ id: 1, name: 'All boats' }, { id: 2, name: 'Fuel dock' }, { id: 3, name: 'Pilots' }];

@Service()
export class Radio {
  private readonly api = inject(Api);
  private readonly http = inject(HttpClient);
  readonly lines = signal<Line[]>([]);
  readonly open = signal(0);
  private readonly read = signal<Record<number, number>>({});
  readonly waits = computed(() => channels.reduce((all, c) => all + this.unread(c.id), 0));

  constructor() {
    this.ask();
    this.api.onSaid((_object, _id, line: Line) => this.take([line]));
    this.api.onChange(object => object === '*' && this.ask());
  }

  private take(lines: Line[]) {
    this.lines.update(all => [...all, ...lines.filter(l => !all.some(x => x.n === l.n))].sort((a, b) => a.n - b.n));
    if (!document.hidden) this.reads();
  }
  private ask() { firstValueFrom(this.http.get<Line[]>('/api/radio', { params: { since: this.lines().at(-1)?.n ?? 0 } })).then(lines => this.take(lines)); }
  say(channel: number, body: string) { return firstValueFrom(this.http.post(`/api/radio/${channel}`, { body })); }
  unread(channel: number) { return this.lines().filter(l => l.channel === channel && l.n > (this.read()[channel] ?? 0)).length; }
  reads() { const last = this.lines().at(-1)?.n ?? 0; if (this.open()) this.read.update(all => ({ ...all, [this.open()]: last })); }
}
