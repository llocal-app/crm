import { isPlatformBrowser } from '@angular/common';
import { Component, PLATFORM_ID, Service, inject, signal } from '@angular/core';
import { said } from './format';
import { Icon } from './icon';

interface Toast {
  id: number;
  message: string;
  undo?: () => void;
  commit?: () => unknown;
  timer?: ReturnType<typeof setTimeout>;
}

const SHOWN_FOR = 6000;

/**
 * Toasts say what just happened, at the bottom of the screen, for six seconds (longer while
 * the pointer or focus is on them). One that can be undone has an Undo button, and what it
 * undoes doesn't happen until the toast goes: commit runs then, unless Undo was pressed, and
 * at once if the page closes first. If commit fails, undo puts things back and a toast says why.
 *
 *   toasts.show(`Deleted ${quote(name)}`, { undo: () => .., commit: () => .. });   (Api.deleteLater does this)
 *   toasts.show('Saved');
 *   toasts.show("Couldn't save the change. Try again.");
 */
@Service()
export class Toasts {
  readonly shown = signal<Toast[]>([]);
  private next = 0;
  private paused = false;

  constructor() {
    if (isPlatformBrowser(inject(PLATFORM_ID))) addEventListener('pagehide', () => this.shown().forEach(t => this.end(t, false)));
  }

  show(message: string, action?: { undo: () => void; commit?: () => unknown }) {
    const toast: Toast = { id: ++this.next, message, ...action };
    this.shown().slice(0, -2).forEach(t => this.end(t, false));
    this.shown.update(all => [...all, toast]);
    this.time(toast);
  }

  /** Ends a toast: undone, or let go, which commits what it was holding back. */
  end(toast: Toast, undone: boolean) {
    clearTimeout(toast.timer);
    if (!this.shown().includes(toast)) return;
    this.shown.update(all => all.filter(t => t !== toast));
    if (undone) {
      toast.undo?.();
    } else if (toast.commit) {
      Promise.resolve()
        .then(toast.commit)
        .catch(e => {
          toast.undo?.();
          this.show(said(e));
        });
    }
  }

  pause(paused: boolean) {
    this.paused = paused;
    this.shown().forEach(t => (paused ? clearTimeout(t.timer) : this.time(t)));
  }

  private time(toast: Toast) {
    clearTimeout(toast.timer);
    if (!this.paused) toast.timer = setTimeout(() => this.end(toast, false), SHOWN_FOR);
  }
}

/** Where toasts appear: once, in the shell. */
@Component({
  selector: 'ui-toasts',
  imports: [Icon],
  host: {
    class: 'toasts',
    role: 'status',
    'aria-live': 'polite',
    '(pointerenter)': 'toasts.pause(true)',
    '(pointerleave)': 'toasts.pause(false)',
    '(focusin)': 'toasts.pause(true)',
    '(focusout)': 'toasts.pause(false)',
  },
  template: `
    @for (toast of toasts.shown(); track toast.id) {
      <div class="toast">
        <p>{{ toast.message }}</p>
        @if (toast.undo) {
          <button type="button" class="btn" (click)="toasts.end(toast, true)"><ui-icon name="undo" />Undo</button>
        }
        <button type="button" class="btn icon" aria-label="Dismiss" (click)="toasts.end(toast, false)"><ui-icon name="close" /></button>
      </div>
    }
  `,
})
export class ToastOutlet {
  protected readonly toasts = inject(Toasts);
}
