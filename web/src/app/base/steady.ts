import { ResourceRef, effect, signal, untracked } from '@angular/core';

export type Read = Pick<ResourceRef<unknown>, 'reload' | 'isLoading'>;

// A resource passes over being asked again while it loads, and would go on showing what stood before. This one asks once more when that has come.
export function steady<T extends Read>(read: T): T {
  const missed = signal(false), reload = read.reload.bind(read);
  effect(() => { if (missed() && !read.isLoading()) untracked(() => { missed.set(false); reload(); }); });
  read.reload = () => { const asked = reload(); missed.set(!asked); return asked; };
  return read;
}
