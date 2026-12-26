import { Component, ElementRef, ViewEncapsulation, computed, effect, inject, input } from '@angular/core';
import { t } from '../i18n';
import type { FileInfo } from '../record/api';

export const fileAt = (id: number) => `/api/files/${id}`;
/** A small one of a picture, or the picture itself where it has none. */
export const smallAt = (id: number) => `/api/files/${id}/small`;

/** One that moves stands still at its first frame for whoever asked for less motion, until the button beside it is pressed. */
export function moving(img: HTMLImageElement, id: number) {
  const button = document.createElement('button');
  let on = !matchMedia('(prefers-reduced-motion: reduce)').matches;
  const still = () => {
    const first = document.createElement('canvas');
    first.width = img.naturalWidth;
    first.height = img.naturalHeight;
    first.getContext('2d')!.drawImage(img, 0, 0);
    img.src = first.toDataURL('image/webp');
  };
  const show = () => {
    button.ariaPressed = String(on);
    button.ariaLabel = button.title = on ? t('picture.stop', 'Stop it moving') : t('picture.play', 'Have it move');
    img.onload = on ? null : () => { img.onload = null; still(); };
    img.src = on ? fileAt(id) : smallAt(id);
  };
  button.type = 'button';
  button.className = 'pic-gif';
  button.textContent = 'GIF';
  button.onclick = e => { e.preventDefault(); e.stopPropagation(); on = !on; show(); };
  show();
  return button;
}

/** A picture as a list shows it: the small one, in the room it will take before it has come. Pressed, it opens whole. */
@Component({ selector: 'app-picture', template: '', styleUrl: './pictures.css', encapsulation: ViewEncapsulation.None })
export class Picture {
  readonly file = input.required<FileInfo>();
  // Asked for again, it is the same file: one that was pressed to move goes on.
  private readonly one = computed(() => this.file(), { equal: (a, b) => a.id === b.id && a.name === b.name });
  constructor() {
    const host = inject<ElementRef<HTMLElement>>(ElementRef).nativeElement;
    effect(() => {
      const { id, name, media_type, picture } = this.one(), open = document.createElement('a'), img = document.createElement('img'), moves = picture ? picture.moves : media_type === 'image/gif';
      open.href = fileAt(id);
      open.target = '_blank';
      open.rel = 'noopener';
      open.title = name;
      img.alt = name;
      img.loading = 'lazy';
      img.decoding = 'async';
      if (picture) { img.width = picture.width; img.height = picture.height; host.style.setProperty('--shape', String(picture.width / picture.height)); }
      // What is drawn on nothing is seen on white, whatever the look.
      img.addEventListener('load', () => img.classList.add('come'), { once: true });
      open.append(img);
      if (!moves) img.src = smallAt(id);
      host.replaceChildren(open, ...(moves ? [moving(img, id)] : []));
    });
  }
}

/** Several sent together: one by itself in its own shape, more as tiles. */
@Component({
  selector: 'app-pictures',
  imports: [Picture],
  host: { role: 'group', '[class.one]': 'files().length === 1', '[attr.aria-label]': 'label()' },
  template: `@for (f of files(); track f.id) {<app-picture [file]="f" />}`,
})
export class Pictures {
  readonly files = input.required<FileInfo[]>();
  protected label() { return t('picture.many', '{n, plural, one {# picture} other {# pictures}}', { n: this.files().length }); }
}
