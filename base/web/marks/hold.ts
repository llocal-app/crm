import { DestroyRef, Directive, ElementRef, afterNextRender, inject } from '@angular/core';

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
