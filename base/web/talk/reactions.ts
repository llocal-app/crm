import { Component, inject, output } from '@angular/core';
import { Emoji, Emojis } from '../emoji/emoji';
import { EmojiPicker } from '../emoji/picker';

@Component({
  selector: 'app-reactions',
  imports: [Emoji, EmojiPicker],
  host: { style: 'display:contents' },
  template: `
    <div class="tl-rg">@for (is of often; track is) {<button type="button" [attr.aria-label]="is" [title]="emojis.label(is)" (click)="emojis.use(is); picked.emit(is)"><app-emoji [is]="is" /></button>}</div>
    <app-emoji-picker (picked)="picked.emit($event)" />
  `,
})
export class Reactions {
  readonly picked = output<string>();
  protected readonly emojis = inject(Emojis);
  protected readonly often = this.emojis.often(6);
}
