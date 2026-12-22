import { DestroyRef, Directive, ElementRef, afterNextRender, inject } from '@angular/core';

/**
 * Keeps an open form at the tallest it has been since it opened, so what stands under it (Add a
 * step) does not jump up as help under a box narrows while a person types, and is where they saw it.
 */
@Directive({ selector: '[appHold]' })
export class Hold {
  constructor() {
    const el = inject(ElementRef).nativeElement as HTMLElement, destroy = inject(DestroyRef);
    afterNextRender(() => {
      let most = 0;
      const seen = new ResizeObserver(() => {
        if (el.offsetHeight > most) el.style.minHeight = `${(most = el.offsetHeight)}px`;
      });
      seen.observe(el);
      destroy.onDestroy(() => seen.disconnect());
    });
  }
}
