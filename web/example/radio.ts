import { HttpClient } from '@angular/common/http';
import { Service, computed, effect, inject, signal, untracked } from '@angular/core';
import { firstValueFrom } from 'rxjs';
import { Api } from '../src/app/base/api';
import { Installed } from '../src/app/base/installed/installed';
import { Unsent } from '../src/app/base/installed/unsent';

export interface Line { n: number; channel: number; by: string; body: string; client?: string }
export const channels = [{ id: 1, name: 'All boats' }, { id: 2, name: 'Fuel dock' }, { id: 3, name: 'Pilots' }, { id: 4, name: 'Slipway' }, { id: 5, name: 'Crane' }];

@Service()
export class Radio {
  private readonly api = inject(Api);
  private readonly http = inject(HttpClient);
  private readonly installed = inject(Installed);
  private readonly unsent = inject(Unsent);
  readonly lines = signal<Line[]>([]);
  readonly open = signal(0);
  private readonly read = signal<Record<number, number>>({});
  readonly waits = computed(() => channels.reduce((all, c) => all + this.unread(c.id), 0));

  constructor() {
    this.ask();
    this.api.onSaid((_object, _id, line: Line) => this.take([line]));
    this.api.onChange(object => object === '*' && this.ask());
    this.installed.badge(() => this.waits());
    const keep = () => this.lines().length && this.installed.put('/api/radio?since=0', this.lines());
    effect(() => { if (this.installed.keeps()) untracked(keep); });
    document.addEventListener('visibilitychange', () => document.hidden && keep());
  }

  private take(lines: Line[]) {
    this.lines.update(all => [...all, ...lines.filter(l => !all.some(x => x.n === l.n))].sort((a, b) => a.n - b.n));
    if (!document.hidden) this.reads();
  }
  private ask() { firstValueFrom(this.http.get<Line[]>('/api/radio', { params: { since: this.lines().at(-1)?.n ?? 0 } })).then(lines => this.take(lines)); }
  say(channel: number, body: string) { return this.unsent.send<Line>(`/api/radio/${channel}`, { body }).then(line => this.take([line])); }
  /** What was written there and hasn't gone. */
  readonly going = computed(() => this.unsent.all().filter(w => !this.lines().some(l => l.client === w.client)));
  unread(channel: number) { return this.lines().filter(l => l.channel === channel && l.n > (this.read()[channel] ?? 0)).length; }
  reads() {
    const at = this.open(), last = this.lines().at(-1)?.n ?? 0;
    if (!at || !this.unread(at)) return;
    this.read.update(all => ({ ...all, [at]: last }));
    this.installed.read(`radio:${at}`);
    this.http.post(`/api/heard/${at}`, {}).subscribe({ error: () => {} });
  }
}
