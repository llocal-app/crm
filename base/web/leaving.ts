import { DestroyRef, Service, inject, signal } from '@angular/core';

/** What a page would lose: each part of one that holds something not saved says so, and leaving asks first. */
@Service()
export class Leaving {
  private readonly held = new Set<() => boolean>();
  private asked?: Promise<boolean>;
  readonly asking = signal<((go: boolean) => void) | undefined>(undefined);

  hold(unsaved: () => boolean, until: DestroyRef) {
    this.held.add(unsaved);
    until.onDestroy(() => this.held.delete(unsaved));
  }
  unload(e: Event) { if (this.loses()) e.preventDefault(); }
  private loses() { return [...this.held].some(unsaved => unsaved()); }

  /** The routes one step leaves ask together, and are answered once. */
  may(): boolean | Promise<boolean> {
    if (!this.loses()) return true;
    return (this.asked ??= new Promise(done => this.asking.set(go => { this.asked = undefined; this.asking.set(undefined); done(go); })));
  }
}

export const leaves = () => inject(Leaving).may();
