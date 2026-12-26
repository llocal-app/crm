import { Component, ElementRef, Type, ViewEncapsulation, afterNextRender, computed, effect, inject, input, output, signal, untracked, viewChild } from '@angular/core';
import { t } from '../i18n';
import type { Meaning } from '../marks/marks-shell';
import { Doc, DocNode, fromText } from './doc';
import { Drafts, Held, Kept } from './drafts';
import { LineWrite } from './line-write';
import type { Put } from './paste';
import { Read } from './read';

/** One of what a sign offers. `puts` is what stands in its place once chosen: words, or a mention. `of` is for the picker's own `draw`. */
export interface Found { key: string; label: string; typed?: string; glyph?: Meaning; person?: string; team?: boolean; emoji?: string; puts: string | DocNode; of?: unknown }
/** `find` gives what a sign offers for the words after it, best first: from memory, so that Enter right after them chooses. `draw` is a component that takes one as `found`. */
export interface Picker { sign: '@' | '#' | ':' | '/'; find: (words: string) => Found[] | Promise<Found[]>; draw?: Type<unknown> }
/** What the plus offers beside a file. */
export interface Adding { key: string; label: string; glyph: Meaning; run: () => void }
/** What is sent. The box is emptied once it is told that it went, and keeps it all when told that it did not. */
export interface Sent { doc: Doc; plain: string; files: Held[]; went: (it?: boolean) => void }

// The box itself comes beside the page: asked for as soon as a page that has one is read, not once it is drawn.
if (typeof document !== 'undefined') import('./line-write').catch(() => {});

const touch = typeof matchMedia !== 'undefined' && matchMedia('(pointer: coarse)').matches;
const words = (doc: Doc) => doc.content!.map(p => (p.content ?? []).map(n => n.text ?? '\n').join('')).join('\n\n');

/** What was typed before the box stood, where in it the hand was, and whether it comes after what is there. */
export interface Early { text: string; caret: number; after: boolean }
// Naming the box's own type here would load it with the page.
interface Box { begin(early: Early | undefined, focus: boolean): void; go(): void; focus(): void; attach(files: File[]): void; fill(kept: Kept | undefined): void }

@Component({
  selector: 'app-line',
  styleUrls: ['./read.css', './editor.css', './line.css'],
  encapsulation: ViewEncapsulation.None,
  imports: [LineWrite, Read],
  host: { class: 'ln', '[class.early]': '!open()' },
  template: `
    @if (!open()) {
      <div class="ln-box" [class.plus]="put() || adds().length">
        @if (rich(); as doc) {<app-read [doc]="doc" />}
        <textarea #early class="ln-early" rows="1" [attr.aria-label]="label() || placeholder()" [placeholder]="rich() ? '' : placeholder()" [readOnly]="hurried()" (input)="typedEarly(early.value)" (compositionstart)="composing = true" (compositionend)="composing = false; begin()" (keydown)="pressed($event, early.value)"></textarea>
      </div>
    }
    @defer (on immediate) {
      <app-line-write #w [kept]="kept()" [placeholder]="placeholder()" [label]="label() || placeholder()" [pickers]="pickers()" [put]="put()" [adds]="adds()" [sends]="sends()" [most]="most()"
        (typed)="typed($event)" (send)="send.emit($event)" (typing)="typing.emit()" (stands)="stands = true; begin()"><ng-content /></app-line-write>
    } @error {
      <p class="field-error" role="alert">{{ t('editor.not_loaded', 'The editor didn’t load. Check your connection, then open this again.') }}</p>
    }
  `,
})
export class Line {
  readonly placeholder = input('');
  readonly label = input('');
  readonly pickers = input<Picker[]>([]);
  /** Where it is written: what is typed there is kept until it is sent. */
  readonly draft = input('');
  /** What it begins with, where that is no draft: a message being changed. */
  readonly value = input<Doc>();
  readonly put = input<(file: File) => Promise<Put>>();
  readonly adds = input<Adding[]>([]);
  readonly enter = input<'sends' | 'breaks'>('sends');
  readonly first = input(false);
  readonly most = input(40_000);
  readonly send = output<Sent>();
  /** Someone is writing: said at once, and every three seconds while they go on. */
  readonly typing = output();
  protected readonly t = t;
  private readonly drafts = inject(Drafts);
  private readonly early = viewChild<ElementRef<HTMLTextAreaElement>>('early');
  private readonly w = viewChild<Box>('w');
  protected readonly open = signal(false);
  protected readonly hurried = signal(false);
  private readonly touched = signal(false);
  private readonly now = signal<Kept | undefined>(undefined);
  protected stands = false;
  protected composing = false;
  // A thumb has no Shift: there Enter is a line, and the arrow sends.
  protected readonly sends = computed(() => this.enter() === 'sends' && !touch);
  protected readonly kept = computed<Kept | undefined>(() => (this.draft() ? this.drafts.of(this.draft()) : this.value() && { doc: this.value()!, files: [] }));
  /** More than plain words, which are read above what is typed until the box stands. */
  protected readonly rich = computed(() => { const doc = this.kept()?.doc; return doc && JSON.stringify(fromText(words(doc))) !== JSON.stringify(doc) ? doc : undefined; });
  /** Nothing is written in it: an arrow up may go to the last message, and an undo take it back. */
  readonly bare = computed(() => !this.now());

  constructor() {
    effect(() => {
      const box = this.early()?.nativeElement, doc = this.kept()?.doc;
      if (box && !untracked(this.touched)) box.value = doc && !this.rich() ? words(doc) : '';
    });
    effect(() => { if (!this.open()) this.now.set(this.kept()); });
    afterNextRender(() => { if (this.first()) this.focus(); });
  }

  focus() { if (this.open()) this.w()!.focus(); else this.early()?.nativeElement.focus(); }
  attach(files: File[]) { this.w()?.attach(files); }
  /** Puts what was sent back into it, as an undo does. */
  fill(kept: Kept) { this.w()?.fill(kept); }

  protected typed(kept: Kept | undefined) {
    this.now.set(kept);
    if (this.draft()) this.drafts.keep(this.draft(), kept);
  }

  protected typedEarly(text: string) {
    this.touched.set(true);
    if (!this.rich()) this.typed(text.trim() ? { doc: fromText(text), files: this.kept()?.files ?? [] } : undefined);
  }

  protected pressed(e: KeyboardEvent, text: string) {
    if (e.key !== 'Enter' || e.shiftKey || e.altKey || e.isComposing || !(this.sends() || e.ctrlKey || e.metaKey)) return;
    e.preventDefault();
    if (text.trim() || this.kept()) this.hurried.set(true);
  }

  // Words that are still being put together, as every word is on a phone, are waited for.
  protected begin() {
    const w = this.w(), box = this.early()?.nativeElement;
    if (!w || !box || !this.stands || this.composing) return;
    w.begin(this.touched() ? { text: box.value, caret: box.selectionStart, after: !!this.rich() } : undefined, document.activeElement === box);
    this.open.set(true);
    if (this.hurried()) w.go();
  }
}
