import { DestroyRef, Service, effect, inject, signal } from '@angular/core';

/** What a page would lose: each part of one that holds something not saved says so, and leaving asks first. Once nothing would be lost any more, it goes. */
@Service()
export class Leaving {
  private readonly held = signal<(() => boolean)[]>([]);
  private asked?: Promise<boolean>;
  readonly asking = signal<((go: boolean) => void) | undefined>(undefined);

  constructor() {
    effect(() => {
      const go = this.asking();
      if (go && !this.loses()) go(true);
    });
  }

  hold(unsaved: () => boolean, until: DestroyRef) {
    this.held.update(all => [...all, unsaved]);
    until.onDestroy(() => this.held.update(all => all.filter(one => one !== unsaved)));
  }
  unload(e: Event) { if (this.loses()) e.preventDefault(); }
  private loses() { return this.held().some(unsaved => unsaved()); }

  /** The routes one step leaves ask together, and are answered once. */
  may(): boolean | Promise<boolean> {
    if (!this.loses()) return true;
    return (this.asked ??= new Promise(done => this.asking.set(go => { this.asked = undefined; this.asking.set(undefined); done(go); })));
  }
}

export const leaves = () => inject(Leaving).may();
