import { Component, input } from '@angular/core';
import { Doc } from '../editor/doc';
import { Read } from '../editor/read';

@Component({ selector: 'app-gadget-note', imports: [Read], template: `<app-read [doc]="data().doc" />` })
export class NoteBody { readonly data = input.required<{ doc: Doc }>(); }
