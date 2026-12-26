import { Service, computed, effect, inject, signal, untracked } from '@angular/core';
import { again } from '../again';
import { Api, linkedApps } from '../api';
import { LinkedApi, Notice, Place } from './api';

/** A linked app's bell. One that keeps conversations is its number alone, which is in no count here. */
export interface Theirs extends Place { count: number; notices: Notice[]; talks: boolean }

/** The person's bells in the linked apps, as each last said it. */
@Service()
export class Bells {
  private readonly linked = inject(LinkedApi);
  private readonly all = signal<Theirs[]>([]);
  readonly told = computed(() => this.all().filter(a => !a.talks));
  readonly talks = computed(() => this.all().filter(a => a.talks && a.count));
  readonly count = computed(() => this.told().reduce((n, a) => n + a.count, 0));
  private known?: Promise<boolean>;
  readonly look = again(() => this.ask());

  constructor() {
    const api = inject(Api), apps = computed(() => linkedApps().map(a => a.address).join());
    // Nobody heard what rang before the page's stream opened.
    effect(() => { if (apps() || api.opened()) untracked(this.look); });
    api.onChange(object => object === 'rang' && this.look());
  }

  private async ask() {
    if (!linkedApps().length) return this.all.set([]);
    const said = await this.linked.bells().catch(() => undefined);
    if (!said || (said.some(a => a.answer?.count && !this.linked.talkers().includes(a.slug)) && !(await (this.known ??= this.whoTalks())))) return;
    const was = this.all();
    this.all.set(said.flatMap(a => (a.answer ? { ...a, ...a.answer, talks: this.linked.talkers().includes(a.slug) } : was.find(w => w.address === a.address) ?? [])));
  }

  /** Which of them keep conversations is known by asking what is said about a page, whichever it is. */
  private whoTalks() { return this.linked.talk(location.origin + '/').then(() => true, () => { this.known = undefined; return false; }); }

  /** Marks one read where it was made, or all of them. */
  async read(of: Theirs, one?: Notice) {
    this.all.update(all => all.map(a => (a.address !== of.address ? a : { ...a, count: one ? a.count - +!one.read : 0, notices: a.notices.map(n => (!one || n.id === one.id ? { ...n, read: true } : n)) })));
    await this.linked.read(of.slug, one?.id ?? 0).catch(() => undefined);
    this.look();
  }
}
