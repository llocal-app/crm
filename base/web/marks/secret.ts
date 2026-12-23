import { Directive, ElementRef, inject, output } from '@angular/core';

/** A box for a secret. It hands on what is put in it and shows dots in its place, so an agent that reads the page finds none, nor does the clipboard. */
@Directive({
  selector: 'input[appSecret]',
  host: { type: 'password', autocomplete: 'off', autocapitalize: 'off', spellcheck: 'false', '(paste)': 'paste($event)', '(input)': 'typed()', '(focus)': 'box.select()', '(blur)': 'hide()' },
})
export class Secret {
  readonly appSecret = output<string>();
  protected readonly box = inject<ElementRef<HTMLInputElement>>(ElementRef).nativeElement;
  protected paste(e: ClipboardEvent) {
    e.preventDefault();
    this.box.value = e.clipboardData!.getData('text/plain').trim();
    this.typed();
    this.hide();
    navigator.clipboard.writeText('').catch(() => undefined);
  }
  protected typed() {
    this.box.value = this.box.value.replaceAll('•', '');
    this.appSecret.emit(this.box.value);
  }
  protected hide() { this.box.value = '•'.repeat(Math.min(this.box.value.length, 24)); }
}
