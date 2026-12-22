import { Component, Directive, ElementRef, afterNextRender, computed, inject, input, resource, signal } from '@angular/core';
import { Api, refusal } from '../api';
import { t } from '../i18n';
import { Face, Glyph, Key } from '../marks/marks';
import { RecordApi } from '../record/api';
import type { RecordKind } from '../record/kind';

@Component({
  selector: 'app-writing-kinds',
  imports: [Glyph],
  host: { class: 'seg cmpf-k', role: 'radiogroup', '[attr.aria-label]': "t('composer.kinds', 'What to write')" },
  template: `
    @let on = kind().page.writing;
    <button type="button" role="radio" [class.on]="on() === 'note'" [attr.aria-checked]="on() === 'note'" [attr.aria-label]="t('composer.note', 'Write a note')" (click)="on.set('note')"><app-i m="note" [s]="18" /><span>{{ t('composer.k_note', 'Note') }}</span></button>
    @for (k of kind().talk.writes(); track k.key) {<button type="button" role="radio" [class.on]="on() === k.key" [attr.aria-checked]="on() === k.key" [attr.aria-label]="k.act" (click)="on.set(k.key)"><app-i [m]="k.glyph" [s]="18" /><span>{{ k.word }}</span></button>}
  `,
})
export class WritingKinds {
  readonly kind = input.required<RecordKind>();
  protected readonly t = t;
}

@Directive({ selector: '[appDrop]', host: { '[class.over]': 'over()', '(dragover)': 'drag($event)', '(dragleave)': 'over.set(false)', '(drop)': '$event.preventDefault(); over.set(false); appDrop().talk.attach($event.dataTransfer?.files ?? null)' } })
export class Drop {
  readonly appDrop = input.required<RecordKind>();
  protected readonly over = signal(false);
  protected drag(e: DragEvent) {
    if (![...(e.dataTransfer?.items ?? [])].some(i => i.kind === 'file')) return;
    e.preventDefault();
    this.over.set(true);
  }
}

@Component({
  selector: 'app-writing',
  imports: [Drop, Glyph, Key, WritingKinds],
  host: { style: 'display:contents' },
  template: `
    <form class="cmpf" [appDrop]="kind()" [attr.aria-label]="label()" (submit)="$event.preventDefault(); go()" (keydown.meta.enter)="go()" (keydown.control.enter)="go()" (keydown.escape)="$event.stopPropagation(); close()">
      @if (sheet()) {<app-writing-kinds [kind]="kind()" />}
      @if (errors()['']; as e) {<p class="form-error" role="alert"><app-i m="late" [s]="18" />{{ e }}</p>}
      <ng-content />
      <div class="cmpf-f">
        <button type="button" class="btn quiet sm" (click)="close()">{{ t('common.cancel', 'Cancel') }}</button>
        <ng-content select="[beside]" />
        @if (attach()) {<button type="button" class="btn quiet sm icon" [attr.aria-label]="t('composer.attach', 'Attach a file')" [title]="t('composer.attach', 'Attach a file')" (click)="pick.click()"><app-i m="attach" [s]="18" /></button>}
        <span class="grow"></span>
        <button class="btn primary" [disabled]="busy()">{{ label() }}<app-key>⌘↵</app-key></button>
      </div>
      <input type="file" hidden multiple #pick [attr.aria-label]="t('composer.files', 'Files to attach')" (change)="kind().talk.attach(pick.files); pick.value = ''" />
    </form>
  `,
})
export class WritingForm {
  readonly kind = input.required<RecordKind>();
  readonly label = input.required<string>();
  readonly send = input.required<() => Promise<Record<string, string> | void>>();
  readonly sheet = input(false);
  readonly attach = input(false);
  readonly errors = signal<Record<string, string>>({});
  protected readonly busy = signal(false);
  protected readonly t = t;

  constructor() {
    const host = inject<ElementRef<HTMLElement>>(ElementRef);
    afterNextRender(() => host.nativeElement.querySelector<HTMLElement>('[data-first]')?.focus());
  }
  protected close() { this.kind().page.writing.set(''); }

  protected async go() {
    if (this.busy()) return;
    this.busy.set(true);
    this.errors.set({});
    try {
      const wrong = await this.send()();
      if (wrong) return this.errors.set(wrong);
      this.close();
      this.kind().page.wrote();
    } catch (e) {
      const errors: Record<string, string> = {};
      for (const line of refusal(e).lines) {
        const key = ['body', 'mentions', 'subject'].includes(line.field) ? line.field : '';
        errors[key] = errors[key] ? `${errors[key]} ${line.text}` : line.text;
      }
      this.errors.set(errors);
    } finally {
      this.busy.set(false);
    }
  }
}

@Component({
  selector: 'app-note-box',
  imports: [Face, Glyph, Key],
  host: { style: 'display:contents' },
  template: `
    <div class="cmpf-w">
      <textarea class="cmpf-box" data-first rows="3" #box [attr.aria-label]="label()" [placeholder]="hint()" [value]="talk().body()" [class.invalid]="!!error()" (input)="typed(box)" (keydown)="key($event, box)" (blur)="asking.set(undefined)"></textarea>
      @if (matches().length) {
        <div class="pop atpop" role="listbox" [attr.aria-label]="t('composer.colleagues', 'Colleagues')">
          @for (p of matches(); track p.id; let i = $index) {
            <button type="button" class="opt" role="option" [class.on]="i === at()" [attr.aria-selected]="i === at()" (pointerdown)="$event.preventDefault()" (click)="mention(p, box)"><app-face [name]="p.name" size="sm" /><span><span class="t">{{ p.name }}</span></span>@if (i === at()) {<app-key>↵</app-key>}</button>
          }
        </div>
      }
    </div>
    @if (error()) {<p class="field-error" role="alert"><app-i m="late" [s]="14" [b]="true" />{{ error() }}</p>}
  `,
})
export class NoteBox {
  readonly kind = input.required<RecordKind>();
  readonly label = input.required<string>();
  readonly hint = input.required<string>();
  readonly error = input<string>();
  private readonly api = inject(Api);
  private readonly records = inject(RecordApi);
  protected readonly t = t;
  protected readonly talk = computed(() => this.kind().talk);
  protected readonly asking = signal<string | undefined>(undefined);
  protected readonly at = signal(0);
  private readonly readers = resource({ params: () => ({ object: this.kind().page.object(), id: this.kind().page.rec()!['id'] as number }), loader: ({ params }) => this.records.readers(params.object, params.id) });
  protected readonly matches = computed(() => {
    const q = this.asking(), me = this.api.me()?.id;
    if (q === undefined || !this.readers.hasValue()) return [];
    return this.readers.value().filter(p => p.reads && p.id !== me && (p.name.toLowerCase().startsWith(q) || p.name.toLowerCase().split(' ').some(w => w.startsWith(q)))).slice(0, 5);
  });

  protected typed(box: HTMLTextAreaElement) {
    this.talk().body.set(box.value);
    this.asking.set(/(?:^|\s)@([\p{L}'-]*(?: [\p{L}'-]*)?)$/u.exec(box.value.slice(0, box.selectionStart))?.[1].toLowerCase());
    this.at.set(0);
  }

  protected key(e: KeyboardEvent, box: HTMLTextAreaElement) {
    const found = this.matches();
    if (!found.length) return;
    if (e.key === 'ArrowDown' || e.key === 'ArrowUp') this.at.update(i => (i + (e.key === 'ArrowDown' ? 1 : found.length - 1)) % found.length);
    else if ((e.key === 'Enter' && !e.metaKey && !e.ctrlKey) || e.key === 'Tab') this.mention(found[this.at()], box);
    else if (e.key === 'Escape') { e.stopPropagation(); this.asking.set(undefined); } else return;
    e.preventDefault();
  }

  protected mention(p: { id: number; name: string }, box: HTMLTextAreaElement) {
    const upTo = box.value.slice(0, box.selectionStart), text = `${upTo.slice(0, upTo.lastIndexOf('@'))}@${p.name} `;
    box.value = text + box.value.slice(box.selectionStart);
    box.setSelectionRange(text.length, text.length);
    this.talk().named.set(p.id, p.name);
    this.talk().body.set(box.value);
    this.asking.set(undefined);
    box.focus();
  }
}
