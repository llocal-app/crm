import { Service, computed, effect, inject, signal, untracked } from '@angular/core';
import { again } from '../again';
import { Api, linkedApps } from '../api';
import { app } from '../manifest';
import { LinkedApi, Notice, Place } from './api';

// One that has said nothing since the page opened is silent, and its number is what it said before.
/** A linked app's bell. One that keeps conversations is its number alone, which is in no count here. */
export interface Theirs extends Place { count: number; notices: Notice[]; talks: boolean; silent?: boolean }

/** The person's bells in the linked apps, as each last said it. */
@Service()
export class Bells {
  private readonly api = inject(Api);
  private readonly linked = inject(LinkedApi);
  private readonly all = signal<Theirs[]>([]);
  readonly told = computed(() => this.all().filter(a => !a.talks));
  readonly talks = computed(() => this.all().filter(a => a.talks && a.count && !a.silent));
  readonly silent = computed(() => this.all().filter(a => a.silent));
  readonly count = computed(() => this.told().reduce((n, a) => n + a.count, 0));
  private known?: Promise<boolean>;
  readonly look = again(() => this.ask());

  constructor() {
    const apps = computed(() => linkedApps().map(a => a.address).join());
    // Nobody heard what rang before the page's stream opened.
    effect(() => { if (apps() || this.api.opened()) untracked(this.look); });
    this.api.onChange(object => object === 'rang' && this.look());
  }

  private kept() { return `${app.id}.bells.${this.api.me()!.id}`; }

  private async ask() {
    if (!linkedApps().length) return this.all.set([]);
    if (!this.all().length) this.all.set(JSON.parse(localStorage.getItem(this.kept()) ?? '[]'));
    const said = await this.linked.bells().catch(() => undefined);
    if (!said || (said.some(a => a.answer?.count && !this.linked.talkers().includes(a.slug)) && !(await (this.known ??= this.whoTalks())))) return;
    const was = this.all();
    this.all.set(said.map(a => {
      const talks = this.linked.talkers().includes(a.slug);
      return a.answer ? { ...a, ...a.answer, talks } : was.find(w => w.address === a.address) ?? { ...a, count: 0, notices: [], talks, silent: true };
    }));
    this.keep();
  }

  private keep() { localStorage.setItem(this.kept(), JSON.stringify(this.all().map(({ slug, name, address, icon, count, talks }) => ({ slug, name, address, icon, count, talks, notices: [], silent: true })))); }

  /** Which of them keep conversations is known by asking what is said about a page, whichever it is. */
  private whoTalks() { return this.linked.talk(location.origin + '/').then(() => true, () => { this.known = undefined; return false; }); }

  /** Marks these read where they were made, or all of them. */
  async read(of: Theirs, these?: Notice[]) {
    const ids = these?.filter(n => !n.read).map(n => n.id);
    this.all.update(all => all.map(a => (a.address !== of.address ? a : { ...a, count: ids ? a.count - ids.length : 0, notices: a.notices.map(n => (!ids || ids.includes(n.id) ? { ...n, read: true } : n)) })));
    this.keep();
    await Promise.all((ids ?? [0]).map(id => this.linked.read(of.slug, id).catch(() => undefined)));
    this.look();
  }
}
