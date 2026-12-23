import { DestroyRef } from '@angular/core';

/** Calls `gone` once whoever works in an element is elsewhere: their pointer has left it, or what they press or type in is outside it. */
export function whenGone(host: HTMLElement, gone: () => void, until: DestroyRef) {
  const outside = (e: Event) => { const at = e.target as Element; if (!host.contains(at) && !at.closest?.('.cpop')) gone(); };
  host.addEventListener('pointerleave', e => { if (e.pointerType !== 'touch') gone(); });
  document.addEventListener('focusin', outside);
  document.addEventListener('pointerdown', outside);
  until.onDestroy(() => { document.removeEventListener('focusin', outside); document.removeEventListener('pointerdown', outside); });
}
