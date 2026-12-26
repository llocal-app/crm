import { HttpClient } from '@angular/common/http';
import { Service, computed, inject, signal } from '@angular/core';
import { firstValueFrom } from 'rxjs';
import { Api } from '../api';
import { t } from '../i18n';
import { Attrs, DocNode, walk } from './doc';

export interface Named { name: string; link?: string; over?: boolean; kind?: string }

@Service()
export class Names {
  private readonly api = inject(Api);
  private readonly http = inject(HttpClient);
  readonly known = signal(new Map<string, Named | undefined>());
  private asking = new Set<string>();

  constructor() {
    // A record goes by the name it has now, for as long as it stands on the page.
    this.api.onChange((object, id) => { for (const what of this.known().keys()) if (object === '*' ? what.startsWith('record-') : what === `record-${id}`) this.again(what); });
  }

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
    if (!this.known().has(what)) this.again(what);
  }
  private again(what: string) {
    this.asking.add(what);
    queueMicrotask(() => this.send());
  }
  called(a: Attrs): string {
    if (!a['record']) return this.colleague(a) ?? this.known().get(at(a))?.name ?? '';
    const what = at(a), to = this.known().get(what);
    return to?.kind ? t('names.private', 'a private {thing, lower}', { thing: to.kind }) : (to?.name ?? (this.known().has(what) ? t('names.gone', 'something deleted') : ''));
  }
  link(a: Attrs) { return a['record'] ? this.known().get(at(a))?.link : undefined; }
  learn(a: Attrs, name: string) {
    this.known.update(all => new Map([...all, [at(a), { name }]]));
    if (a['record']) this.again(at(a));
  }

  private colleague(a: Attrs) { return a['person'] ? this.api.people().get(a['person']) : undefined; }

  private async send() {
    const ask = [...this.asking].slice(0, 100);
    if (!ask.length) return;
    ask.forEach(what => this.asking.delete(what));
    const found = await firstValueFrom(this.http.get<Record<string, Named>>('/api/names', { params: { of: ask.join(',') } }));
    this.known.update(all => new Map([...all, ...ask.map(what => [what, found[what]] as const)]));
  }
}

const at = (a: Attrs) => (a['record'] ? `record-${a['record']}` : a['team'] ? `team-${a['team']}` : `person-${a['person']}`);
