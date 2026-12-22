import { HttpClient } from '@angular/common/http';
import { Service, computed, inject, signal } from '@angular/core';
import { firstValueFrom } from 'rxjs';
import { Api } from '../api';
import { Attrs, DocNode, walk } from './doc';

export interface Named { name: string; link?: string; over?: boolean }

@Service()
export class Names {
  private readonly api = inject(Api);
  private readonly http = inject(HttpClient);
  readonly known = signal(new Map<string, Named | undefined>());
  private asking = new Set<string>();

  readonly keys = computed(() => {
    const keys = this.api.cat()?.keys;
    return keys ? new RegExp(`(^|[^\\p{L}\\p{N}_/&=.-])(${keys})(?![\\p{L}\\p{N}_])`, 'gu') : undefined;
  });

  in(doc: DocNode) {
    walk(doc, n => {
      if (n.type === 'mention' && !n.attrs!['name'] && !this.colleague(n.attrs!)) this.ask(at(n.attrs!));
      if (n.text) this.found(n.text);
    });
    return this;
  }
  found(text: string) {
    const out: { key: string; at: number; to: Named }[] = [];
    for (const m of (this.keys() && text.matchAll(this.keys()!)) || []) {
      const to = this.known().get(m[2]);
      if (to) out.push({ key: m[2], at: m.index + m[1].length, to }); else this.ask(m[2]);
    }
    return out;
  }
  private ask(what: string) {
    if (this.known().has(what)) return;
    this.asking.add(what);
    queueMicrotask(() => this.send());
  }
  called(a: Attrs): string { return this.colleague(a) ?? this.known().get(at(a))?.name ?? ''; }
  learn(p: { id: number; name: string; team?: boolean }) { this.known.update(all => new Map([...all, [at(p.team ? { team: p.id } : { person: p.id }), { name: p.name }]])); }

  private colleague(a: Attrs) { return a['person'] ? this.api.people().get(a['person']) : undefined; }

  private async send() {
    const ask = [...this.asking].slice(0, 100);
    if (!ask.length) return;
    ask.forEach(what => this.asking.delete(what));
    const found = await firstValueFrom(this.http.get<Record<string, Named>>('/api/names', { params: { of: ask.join(',') } }));
    this.known.update(all => new Map([...all, ...ask.map(what => [what, found[what]] as const)]));
  }
}

const at = (a: Attrs) => (a['team'] ? `team-${a['team']}` : `person-${a['person']}`);
