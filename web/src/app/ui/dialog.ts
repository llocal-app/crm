import { Component, ElementRef, afterRenderEffect, input, output, viewChild } from '@angular/core';
import { Icon } from './icon';

let dialogs = 0;

/**
 * A dialog over the page: centred on a computer, a sheet from the bottom on a phone. It is the
 * browser's own <dialog>, so focus stays inside it and Escape closes it, as do its close
 * button and a click outside it. Whatever closes it, (closed) says so: set the state that
 * opened it back.
 *
 *   <ui-dialog heading="New item" [open]="open()" (closed)="open.set(false)">
 *     <form class="dialog-form">
 *       <div class="dialog-body">..fields..</div>
 *       <footer class="dialog-foot">..buttons..</footer>
 *     </form>
 *   </ui-dialog>
 */
@Component({
  selector: 'ui-dialog',
  imports: [Icon],
  template: `
    <dialog #dialog class="dialog" [attr.aria-labelledby]="id" (close)="closed.emit()" (pointerdown)="down = $event.target" (click)="outside($event)">
      <header class="dialog-head">
        <h2 [id]="id">{{ heading() }}</h2>
        <button type="button" class="btn quiet icon" aria-label="Close" (click)="dialog.close()"><ui-icon name="close" /></button>
      </header>
      <ng-content />
    </dialog>
  `,
})
export class Dialog {
  readonly heading = input.required<string>();
  readonly open = input.required<boolean>();
  readonly closed = output();
  private readonly dialog = viewChild.required<ElementRef<HTMLDialogElement>>('dialog');
  protected readonly id = `dialog-${++dialogs}`;
  protected down: EventTarget | null = null;

  constructor() {
    afterRenderEffect(() => {
      const d = this.dialog().nativeElement;
      if (this.open() && !d.open) d.showModal();
      if (!this.open() && d.open) d.close();
    });
  }

  /** A click that starts and ends on the dialog itself, outside its content, closes it. */
  protected outside(e: MouseEvent) {
    const d = this.dialog().nativeElement;
    if (e.target === d && this.down === d) d.close();
  }
}
