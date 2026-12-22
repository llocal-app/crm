import { Component, ViewEncapsulation, input, output, viewChild } from '@angular/core';
import { t } from '../i18n';
import { Doc } from './doc';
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
  host: { class: 'ed', '[class.invalid]': 'invalid()' },
  template: `
    @defer (on immediate) {
      <app-write #w [value]="value()" [label]="label()" [hint]="hint()" [around]="around()" [first]="first()" [invalid]="invalid()" (changed)="changed.emit($event)"><ng-content /></app-write>
    } @placeholder {
      <div class="ed-box">@if (value(); as doc) {<app-read [doc]="doc" />} @else {<p class="ed-ph">{{ hint() }}</p>}</div>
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
  // Naming Write's type here would load it with the page.
  private readonly w = viewChild<{ put(files: File[]): void; add(doc: Doc): void; focus(): void }>('w');
  put(files: File[]) { this.w()?.put(files); }
  add(doc: Doc) { this.w()?.add(doc); }
  focus() { this.w()?.focus(); }
}
