import { DestroyRef, EnvironmentInjector, Signal, computed, createEnvironmentInjector, inject, runInInjectionContext, untracked } from '@angular/core';

export interface Places {}

const parts = new Map<string, unknown>();

export const add = <P extends keyof Places>(place: P, object: string, part: Places[P]) => { parts.set(`${place} ${object}`, part); };
export const partOf = <P extends keyof Places>(place: P, object: string) => (parts.get(`${place} ${object}`) ?? parts.get(`${place} *`)) as Places[P] | undefined;

export function made<T>(key: () => string, make: (object: string) => T): Signal<T> {
  const parent = inject(EnvironmentInjector);
  let last: EnvironmentInjector | undefined;
  inject(DestroyRef).onDestroy(() => last?.destroy());
  return computed(() => {
    const [object] = key().split(' ');
    return untracked(() => {
      last?.destroy();
      last = createEnvironmentInjector([], parent);
      return runInInjectionContext(last, () => make(object));
    });
  });
}
