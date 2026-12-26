import { Component, ElementRef, computed, inject, output, signal, viewChild } from '@angular/core';
import { Api, refusal } from '../api';
import { fold } from '../format';
import { t } from '../i18n';
import { Face, Glyph } from '../marks/marks';
import { based, redrawn } from '../pictures/shrink';
import { Emoji, Emojis } from './emoji';

const side = 128, most = 128 << 10;

/** The company's own emoji: one more, by its picture or as another name, and those there are. */
@Component({
  selector: 'app-own-emoji',
  imports: [Emoji, Face, Glyph],
  host: { style: 'display:contents' },
  template: `
    <div class="eo-h"><button type="button" class="btn quiet sm icon" [attr.aria-label]="t('common.back', 'Back')" [title]="t('common.back', 'Back')" (click)="done.emit()"><app-i m="back" [s]="16" [b]="true" /></button><h2>{{ t('emoji.add', 'Add emoji') }}</h2></div>
    @if (may()) {
      <form class="eo-f" (submit)="$event.preventDefault(); add(name.value)">
        <button type="button" class="eo-p" [attr.aria-label]="t('emoji.its_picture', 'Its picture')" [title]="t('emoji.picture_what', 'A square picture. A GIF of {n} KB at most moves.', { n: 128 })" (click)="file.click()">
          @if (seen()) {<img [src]="seen()" alt="" />} @else if (stands()) {<app-emoji [is]="stands()!" />} @else {<app-i m="picture" [s]="24" />}
        </button>
        <input #file type="file" hidden accept="image/*" (change)="take(file.files![0]); file.value = ''" />
        <div class="eo-w">
          <input #name class="in" autocomplete="off" autofocus [class.invalid]="wrong() === 'name'" [attr.aria-label]="t('common.name', 'Name')" [placeholder]="t('emoji.name_like', 'ship-it')" />
          @if (!seen()) {<input #other class="in" autocomplete="off" [class.invalid]="wrong() === 'means'" [attr.aria-label]="t('emoji.other', 'Or another name for')" [placeholder]="t('emoji.other_like', 'or another name for :tada:')" (input)="for(other.value)" />}
          @if (said()) {<p class="field-error" role="alert">{{ said() }}</p>}
        </div>
        <button class="btn primary sm" [disabled]="busy() || (!seen() && !stands())">{{ t('common.add', 'Add') }}</button>
      </form>
    }
    <ul class="eo-l" [attr.aria-label]="t('emoji.own', 'Your own')">
      @for (o of emojis.own(); track o.name) {
        <li><app-emoji [is]="o.means ?? ':' + o.name + ':'" /><span class="grow">:{{ o.name }}:</span>
          @if (o['created_by.name']; as by) {<app-face [name]="by" size="sm" [title]="t('emoji.by', 'Added by {name}', { name: by })" />}
          @if (api.admin() || o.created_by === api.me()?.id) {<button type="button" class="btn quiet sm icon" [attr.aria-label]="t('emoji.remove', 'Remove :{name}:', { name: o.name })" [title]="t('common.remove', 'Remove')" (click)="remove(o.name)"><app-i m="delete" [s]="16" /></button>}
        </li>
      }
    </ul>
  `,
})
export class OwnEmoji {
  readonly done = output();
  protected readonly api = inject(Api);
  protected readonly emojis = inject(Emojis);
  private readonly name = viewChild<ElementRef<HTMLInputElement>>('name');
  protected readonly t = t;
  protected readonly may = computed(() => this.api.admin() || !!this.api.cat()?.company.emoji_open);
  private readonly pictures = signal<{ picture: Blob; still?: Blob } | undefined>(undefined);
  protected readonly seen = signal('');
  protected readonly stands = signal<string | undefined>(undefined);
  protected readonly said = signal('');
  protected readonly wrong = signal('');
  protected readonly busy = signal(false);

  protected async take(file: File) {
    this.said.set('');
    const drawn = await redrawn(file, { whole: false, most: side }), picture = drawn?.file ?? file;
    if (!drawn || picture.size > most) return this.said.set(drawn ? t('emoji.large', 'That one is over {n} KB. Pick a smaller one.', { n: most >> 10 }) : t('emoji.unread', 'This browser can’t open that picture.'));
    this.pictures.set({ picture, still: drawn.moves ? drawn.small : undefined });
    this.seen.set(URL.createObjectURL(picture));
    const name = this.name()!.nativeElement;
    name.value ||= fold(file.name.replace(/\.\w+$/, '')).replace(/[^\p{L}\p{N}_-]+/gu, '-');
    name.focus();
  }

  protected for(typed: string) {
    const name = typed.trim().replace(/^:|:$/g, ''), one = this.emojis.named(name) ?? this.emojis.named(typed.trim());
    this.stands.set(one);
  }

  protected async add(typed: string) {
    const name = typed.trim().replace(/^:|:$/g, ''), of = this.pictures();
    if (this.emojis.named(name)) return this.refuse('name', t('emoji.taken', 'There’s a :{name}: already.', { name }));
    this.busy.set(true);
    this.refuse('', '');
    try {
      await this.emojis.add(of ? { name, picture: await based(of.picture), still: of.still && (await based(of.still)) } : { name, means: this.stands() });
      this.pictures.set(undefined);
      this.seen.set('');
      this.stands.set(undefined);
      this.name()!.nativeElement.form!.reset();
    } catch (e) {
      const [{ field, text }] = refusal(e).lines;
      this.refuse(field, text);
    }
    this.busy.set(false);
  }

  private refuse(field: string, text: string) { this.wrong.set(field); this.said.set(text); }
  protected remove(name: string) { this.emojis.remove(name).catch(e => this.refuse('', refusal(e).lines[0].text)); }
}
