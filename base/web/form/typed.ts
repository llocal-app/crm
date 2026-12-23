import { Directive, ElementRef, effect, inject, input, signal } from '@angular/core';
import { inLang } from '../format-shell';

/** A box that is read as one types in it. What is typed stands as it was typed, and is spelled out once the box is left. */
@Directive({ selector: 'input[typed]', host: { '(input)': 'typing.set(true)', '(blur)': 'typing.set(false)' } })
export class Typed {
  readonly typed = input.required<string | number>();
  protected readonly typing = signal(false);
  constructor() {
    const box = inject<ElementRef<HTMLInputElement>>(ElementRef).nativeElement;
    effect(() => { if (!this.typing()) box.value = `${this.typed()}`; });
  }
}

const comma = () => inLang('comma', l => (1.5).toLocaleString(l).includes(','));

/** A number as it is written in the reader's language: 7,5 is seven and a half where a comma is the decimal mark. */
export function numberIn(text: string): number {
  const said = text.replace(/[$%\s]/g, '');
  return Number(comma() && said.lastIndexOf(',') > said.lastIndexOf('.') ? said.replaceAll('.', '').replace(',', '.') : said.replaceAll(',', ''));
}
export const written = (n: number) => (comma() ? `${n}`.replace('.', ',') : `${n}`);
