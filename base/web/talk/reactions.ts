import { Component, output, signal } from '@angular/core';
import { findEmoji, reactions } from '../editor/emoji';
import { t } from '../i18n';

@Component({
  selector: 'app-reactions',
  host: { style: 'display:contents' },
  template: `
    <input class="in" #q type="search" autofocus [attr.aria-label]="t('timeline.find_emoji', 'Find an emoji')" [placeholder]="t('timeline.find_emoji', 'Find an emoji')" (input)="find(q.value)" (keydown.enter)="found()[0] && picked.emit(found()[0].emoji)" />
    <div class="tl-rg">@for (e of found(); track e.emoji) {<button type="button" [attr.aria-label]="e.name" [title]="e.name" (click)="picked.emit(e.emoji)">{{ e.emoji }}</button>}</div>
  `,
})
export class Reactions {
  readonly picked = output<string>();
  protected readonly t = t;
  protected readonly found = signal(reactions.map(emoji => ({ emoji, name: emoji })));
  protected async find(typed: string) {
    const q = typed.trim().toLowerCase();
    this.found.set(q ? (await findEmoji(q)).slice(0, 30).map(e => ({ emoji: e.emoji, name: e.names[0].replaceAll('_', ' ') })) : reactions.map(emoji => ({ emoji, name: emoji })));
  }
}
