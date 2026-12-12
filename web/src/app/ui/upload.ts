import { Component, ElementRef, computed, effect, inject, input, model, output, signal, viewChild } from '@angular/core';
import { BytesPipe, Sentence, said } from './format';
import { Icon } from './icon';
import { Toasts } from './toasts';

/** What a file field holds: the address of the photo or file the record has, a File just picked, or null. */
export type FileValue = string | File | null;

// What each kind lets the person pick; a phone offers its camera for either. The server decides
// by the bytes (kit.Photos, kit.Documents).
const accepts = {
  photo: 'image/*',
  file: 'image/*,application/pdf,text/plain,text/csv,.pdf,.txt,.csv,.md,.docx,.xlsx,.pptx',
};
const unreadable = 'This browser can’t open that photo. Pick a JPEG or PNG photo.';

/** Whether an address is a photo's: what the kit stores as one ends in its kind. */
const isPhoto = (address: string) => /^data:image\/|\.(jpe?g|png|webp|gif)$/i.test(address);
const extension = (name: string) => /\.([^./]+)$/.exec(name)?.[1] ?? '';

/**
 * A picked file, ready to send. A photo is drawn again as a JPEG at most 1600 pixels on its
 * longest side, the right way up, so it is small and carries no place or camera details; any
 * other file goes as it is, up to 10 MB. What can't be sent throws a Sentence.
 */
export async function prepare(file: File, kind: 'photo' | 'file'): Promise<File> {
  if (!/^image\/(?!svg)/.test(file.type)) {
    if (kind === 'photo') throw new Sentence('That kind of photo can’t be added here. Pick a JPEG, PNG, WebP or GIF photo.');
    if (file.size > 10 << 20) throw new Sentence('That file is over 10 MB, the most this app takes. Pick a smaller one.');
    return file;
  }
  const picture = await createImageBitmap(file, { imageOrientation: 'from-image' }).catch(() => {
    throw new Sentence(unreadable);
  });
  const scale = Math.min(1, 1600 / Math.max(picture.width, picture.height));
  const canvas = document.createElement('canvas');
  canvas.width = Math.round(picture.width * scale);
  canvas.height = Math.round(picture.height * scale);
  const draw = canvas.getContext('2d')!;
  draw.fillStyle = 'white'; // what shows through a see-through picture
  draw.fillRect(0, 0, canvas.width, canvas.height);
  draw.drawImage(picture, 0, 0, canvas.width, canvas.height);
  picture.close();
  const jpeg = await new Promise<Blob | null>(done => canvas.toBlob(done, 'image/jpeg', 0.85));
  if (!jpeg) throw new Sentence(unreadable);
  return new File([jpeg], file.name.replace(/\.[^.]*$/, '') + '.jpg', { type: 'image/jpeg' });
}

/**
 * A photo or a file in a form, inside a ui-field with [formField]: add one (a phone offers its
 * camera), see it, replace it, remove it. Api sends it once the record is saved.
 *
 *   <ui-field label="Photo"><ui-upload [formField]="form.photo" /></ui-field>
 *   <ui-field label="Receipt"><ui-upload kind="file" [formField]="form.receipt" /></ui-field>
 */
@Component({
  selector: 'ui-upload',
  imports: [BytesPipe, Icon],
  host: { class: 'upload', role: 'group' },
  template: `
    <input #picker type="file" class="sr-only" tabindex="-1" aria-hidden="true" [accept]="accepts[kind()]" (change)="pick(picker)" />
    @if (value(); as current) {
      <div class="upload-shown">
        @if (photo()) {
          <img class="upload-photo" [src]="shown()" alt="" />
        } @else if (picked(); as file) {
          <span class="upload-file"><ui-icon name="file" /><span class="upload-name">{{ file.name }}<span class="meta">{{ file.size | bytes }}</span></span></span>
        } @else {
          <a class="upload-file" [href]="current" download><ui-icon name="file" /><span class="upload-name">Download the {{ kind() }}</span></a>
        }
        <span class="upload-actions">
          <button type="button" class="btn small" (click)="picker.click()" (blur)="touch.emit()" #first>Replace</button>
          <button type="button" class="btn small quiet" (click)="value.set(null); touch.emit()">Remove</button>
        </span>
      </div>
    } @else {
      <button type="button" class="upload-add" (click)="picker.click()" (blur)="touch.emit()" #first>
        <ui-icon [name]="kind() === 'photo' ? 'camera' : 'file'" />{{ kind() === 'photo' ? 'Add a photo' : 'Add a file' }}
      </button>
    }
    @if (problem()) {
      <p class="field-error" role="alert"><ui-icon name="alert" />{{ problem() }}</p>
    }
  `,
})
export class Upload {
  readonly value = model<FileValue>(null);
  readonly kind = input<'photo' | 'file'>('photo');
  readonly touch = output();
  protected readonly accepts = accepts;
  protected readonly problem = signal('');
  protected readonly shown = signal('');
  protected readonly picked = computed(() => { const v = this.value(); return v instanceof File ? v : undefined; });
  protected readonly photo = computed(() => { const v = this.value(); return v instanceof File ? v.type.startsWith('image/') : isPhoto(v ?? ''); });
  private readonly first = viewChild<ElementRef<HTMLButtonElement>>('first');

  constructor() {
    // A picked photo shows from the browser's copy, let go once it is replaced.
    effect(onCleanup => {
      const v = this.value();
      if (!(v instanceof File)) return this.shown.set(v ?? '');
      const address = URL.createObjectURL(v);
      this.shown.set(address);
      onCleanup(() => URL.revokeObjectURL(address));
    });
  }

  /** Where a form puts the person when this field needs fixing. */
  focus() {
    this.first()?.nativeElement.focus();
  }

  protected async pick(picker: HTMLInputElement) {
    const file = picker.files?.[0];
    picker.value = '';
    if (!file) return;
    this.problem.set('');
    try {
      this.value.set(await prepare(file, this.kind()));
    } catch (e) {
      this.problem.set(said(e));
    }
    this.touch.emit();
  }
}

/**
 * Adds a file to a record at once, from the head of the record's section of files: picks one (a
 * phone offers its camera) and sends it with send, a member of Api. What can't be sent shows in
 * a toast.
 *
 *   <ui-file-button label="Add a file" [send]="addFile" />
 */
@Component({
  selector: 'ui-file-button',
  imports: [Icon],
  template: `
    <input #picker type="file" class="sr-only" tabindex="-1" aria-hidden="true" [accept]="accepts[kind()]" (change)="pick(picker)" />
    <button type="button" class="btn quiet" [disabled]="busy()" (click)="picker.click()"><ui-icon name="plus" />{{ busy() ? 'Adding…' : label() }}</button>
  `,
})
export class FileButton {
  readonly label = input.required<string>();
  readonly kind = input<'photo' | 'file'>('file');
  readonly send = input.required<(file: File) => Promise<unknown>>();
  private readonly toasts = inject(Toasts);
  protected readonly accepts = accepts;
  protected readonly busy = signal(false);

  protected async pick(picker: HTMLInputElement) {
    const file = picker.files?.[0];
    picker.value = '';
    if (!file) return;
    this.busy.set(true);
    try {
      await this.send()(await prepare(file, this.kind()));
    } catch (e) {
      this.toasts.show(said(e));
    } finally {
      this.busy.set(false);
    }
  }
}

/**
 * A record's photo, small: at a row's start, across a card's top, or as a fact. With no photo, a
 * blank tile; a file that isn't a photo shows its kind, from its name.
 *
 *   <ui-thumb [src]="api.itemPhoto(item)" />
 *   <ui-thumb [src]="api.itemFileAddress(file)" [name]="file.name" />
 */
@Component({
  selector: 'ui-thumb',
  imports: [Icon],
  host: { class: 'thumb', 'aria-hidden': 'true' },
  template: `
    @if (!src()) {
      <ui-icon name="image" />
    } @else if (photo()) {
      <img [src]="src()" alt="" loading="lazy" decoding="async" />
    } @else {
      <span class="thumb-kind">{{ kind() }}</span>
    }
  `,
})
export class Thumb {
  readonly src = input('');
  readonly name = input('');
  protected readonly photo = computed(() => isPhoto(this.src()));
  protected readonly kind = computed(() => (extension(this.name()) || extension(this.src())).slice(0, 4).toUpperCase());
}
