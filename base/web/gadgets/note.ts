import { Component, input } from '@angular/core';

@Component({ selector: 'app-gadget-note', template: `<div class="rich gd-note" [innerHTML]="data().html"></div>` })
export class NoteBody { readonly data = input.required<{ html: string }>(); }
