import { Component, ElementRef, ViewEncapsulation, effect, input, output, signal, viewChild } from '@angular/core';
import { t } from '../i18n';
import { Doc, fromText } from './doc';
import type { Put } from './paste';
import { Read } from './read';
import { Write } from './write';

export interface Person { id: number; name: string; team?: boolean }
export interface Around { put?: (file: File) => Promise<Put>; people?: () => Promise<Person[]> }

@Component({
  selector: 'app-editor',
  styleUrls: ['./read.css', './editor.css'],
  encapsulation: ViewEncapsulation.None,
  imports: [Read, Write],
  host: { class: 'ed', '[class.invalid]': 'invalid()', '[attr.autofocus]': "first() ? '' : null" },
  template: `
    @defer (on immediate) {
      <app-write #w [value]="value()" [label]="label()" [hint]="hint()" [around]="around()" [first]="first()" [invalid]="invalid()" (changed)="changed.emit($event)"><ng-content /></app-write>
    } @placeholder {
      @if (first() && (early() || !value())) {<textarea #at class="ed-box ed-early" [attr.aria-label]="label()" [placeholder]="hint()" (input)="early.set(true); changed.emit(fromText(at.value))"></textarea>}
      @else {<div class="ed-box">@if (value(); as doc) {<app-read [doc]="doc" />} @else {<p class="ed-ph">{{ hint() }}</p>}</div>}
    } @error {
      <p class="field-error" role="alert">{{ t('editor.not_loaded', 'The editor didn’t load. Check your connection, then open this again.') }}</p>
    }
  `,
})
export class Editor {
  readonly value = input<Doc | null | undefined>();
  readonly label = input.required<string>();
  readonly hint = input('');
  readonly around = input<Around>({});
  readonly first = input(false);
  readonly invalid = input(false);
  readonly changed = output<Doc>();
  protected readonly t = t;
  protected readonly fromText = fromText;
  protected readonly early = signal(false);
  private readonly at = viewChild<ElementRef<HTMLElement>>('at');
  // Naming Write's type here would load it with the page.
  private readonly w = viewChild<{ put(files: File[]): void; add(doc: Doc): void; focus(): void }>('w');
  constructor() { effect(() => this.at()?.nativeElement.focus()); }
  put(files: File[]) { this.w()?.put(files); }
  add(doc: Doc) { this.w()?.add(doc); }
  focus() { this.w()?.focus(); }
}
