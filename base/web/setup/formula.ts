import { Component, ElementRef, afterRenderEffect, computed, input, output, signal, viewChild } from '@angular/core';
import { Field } from '../api';
import { Glyph, Late } from '../marks/marks';
import { t } from '../i18n';

/** What a press puts in, by what the box is for: words that join tests, then functions, each written as typed. */
const joins = ['AND', 'OR', 'NOT'];
const asks = ['ISBLANK()', 'ISPICKVAL(, "")', 'TODAY()', 'CONTAINS(, "")'];
const before = ['ISCHANGED()', 'PRIORVALUE()', 'ISNEW()'];
const makes = ['IF(, , )', 'TODAY()', 'TEXT()', 'ROUND(, 2)', 'BLANKVALUE(, )'];

/** A field as a formula may name it: its label without its spaces ("Close date" is CloseDate), or its name where the label won't do. */
export function token(f: Field): string {
  const t = f.label.split(/\s+/).map(w => w.charAt(0).toUpperCase() + w.slice(1)).join('');
  return /^[A-Za-z]\w*$/.test(t) ? t : f.name;
}

/** A formula as its writer typed it: each field the machine stored by its name written back as its label. */
export function labelled(fields: Field[], text: string): string {
  const by = new Map(fields.map(f => [f.name.toLowerCase(), f]));
  return text.replace(/"(?:[^"\\]|\\.)*"|'(?:[^'\\]|\\.)*'|(\.?)\b([A-Za-z_]\w*)\b(?!\s*\()/g, (all, dot: string | undefined, word: string | undefined) => {
    const f = word && !dot ? by.get(word.toLowerCase()) : undefined;
    return f ? token(f) : all;
  });
}

/** A condition of the object's own, as it would be typed: a figure over a number and a choice that changed. */
export function exampleOf(fields: Field[], kind: (f: Field) => string): string {
  // From the fields the box offers first, so the example's fields are a press away under it.
  const near = fields.slice(0, 8), pick = (want: (f: Field) => boolean) => near.find(want) ?? fields.find(want);
  const figure = pick(f => ['currency', 'number'].includes(kind(f))), choice = pick(f => ['stage', 'picklist'].includes(f.type));
  return [figure && `${token(figure)} > 1000`, choice && `ISCHANGED(${token(choice)})`].filter(Boolean).join(' AND ');
}

/** AND and OR typed as words between values, as their symbols: the server reads both alike, and the words of a condition read the symbols. */
export function symbols(text: string): string {
  return text.replace(/"(?:[^"\\]|\\.)*"|'(?:[^'\\]|\\.)*'|\s(AND|OR)\s/gi, (all, w: string | undefined) => (!w ? all : w.toLowerCase() === 'and' ? ' && ' : ' || '));
}

/**
 * Where a formula or a condition is written. The server's sentence stands under the exact
 * character it is about, which is underlined where it was typed. Help comes when the box is
 * first pressed, and stays while the box stands: the fields that could go where the caret is,
 * narrowed by what is being typed, each a press to put it in. Leaving the box moves nothing.
 */
@Component({
  selector: 'app-formula',
  imports: [Glyph, Late],
  host: { class: 'fx' },
  template: `
    <div class="fx-box" #frame [class.clearable]="!!value()">
      <textarea #box class="mono" [rows]="rows()" spellcheck="false" autocapitalize="off" autocomplete="off" [id]="inputId()" [attr.aria-label]="label() || null" [placeholder]="placeholder()" [value]="value()" [class.invalid]="!!error()"
        [attr.aria-invalid]="!!error()" [attr.aria-describedby]="inputId() + '-says'" (input)="type(box)" (keyup)="caret.set(box.selectionStart)" (click)="caret.set(box.selectionStart)" (focus)="focused.set(true); caret.set(box.selectionStart)"></textarea>
      @if (error() && pos()) {<pre class="fx-m mono" aria-hidden="true">{{ parts()[0] }}<mark #at>{{ parts()[1] }}</mark>{{ parts()[2] }}</pre>}
      @if (value()) {<button type="button" class="fx-x" [attr.aria-label]="t('formula.clear', 'Clear it')" [title]="t('formula.clear', 'Clear it')" (pointerdown)="$event.preventDefault()" (click)="clear(box)"><crm-i m="close" [s]="12" [b]="true" /></button>}
    </div>
    <div class="fx-says" [id]="inputId() + '-says'" aria-live="polite" [style.--x.px]="x()">
      @if (error(); as e) {<crm-late [class.at]="!!pos()">{{ e }}</crm-late>} @else if (ok() && value().trim()) {<span class="fok"><crm-i m="done" [s]="14" [b]="true" />{{ ok() }}</span>}
    </div>
    @if (focused() && offers().length) {
      <div class="fx-offer" role="group" aria-label="Put a field in">@if (help()) {<span class="meta">{{ t('formula.fields', 'Fields') }}</span>}@for (f of offers(); track f.name) {<button type="button" class="chip" tabindex="-1" [title]="f.name" (pointerdown)="$event.preventDefault()" (click)="insert(box, token(f))">{{ f.label }}</button>}</div>
    }
    @if (help() && (focused() || !value().trim() || error())) {
      <div class="fx-help" role="group" [attr.aria-label]="t('formula.put_in', 'Put in')">
        @if (help() !== 'value') {<span class="meta">{{ t('formula.join', 'Join') }}</span>@for (w of joins; track w) {<button type="button" class="chip mono" tabindex="-1" (pointerdown)="$event.preventDefault()" (click)="put(box, w)">{{ w }}</button>}}
        <span class="meta">{{ t('formula.functions', 'Functions') }}</span>@for (w of functions(); track w) {<button type="button" class="chip mono" tabindex="-1" (pointerdown)="$event.preventDefault()" (click)="put(box, w)">{{ w.split('(')[0] }}</button>}
      </div>
      @if (!value().trim() && example()) {<p class="meta fx-eg">{{ t('formula.like', 'Like') }} <code class="mono">{{ example() }}</code></p>}
    }
  `,
})
export class FormulaBox {
  protected readonly token = token;
  readonly value = input.required<string>();
  readonly valueChange = output<string>();
  /** The fields a press can put in. */
  readonly fields = input<Field[]>([]);
  readonly error = input<string | undefined>('');
  /** The character the error is about, counted from 1. */
  readonly pos = input<number | undefined>(0);
  /** What to say when it reads well: "Reads well", "Gives a number". */
  readonly ok = input('');
  readonly rows = input(2);
  readonly inputId = input('fx');
  readonly label = input('');
  readonly placeholder = input('');
  /** What the box is for, which says what a press puts in under it: a condition (one that may ask what a save changed), or a value. */
  readonly help = input<'' | 'condition' | 'change' | 'value'>('');
  /** A whole one written as it would be typed, shown while the box is empty. */
  readonly example = input('');
  protected readonly t = t;
  protected readonly joins = joins;
  protected readonly functions = computed(() => (this.help() === 'value' ? makes : this.help() === 'change' ? [...before, ...asks] : asks));

  /**
   * Whether the box has had focus. Its help stays from then on, until the form it stands in
   * closes: folded when the box is left, everything under it would move up under the pointer
   * and a press aimed at it land elsewhere.
   */
  protected readonly focused = signal(false);
  protected readonly caret = signal(0);
  protected readonly x = signal(0);
  private readonly at = viewChild<ElementRef<HTMLElement>>('at');
  private readonly frame = viewChild.required<ElementRef<HTMLElement>>('frame');

  protected readonly parts = computed(() => {
    const t = [...this.value()], p = this.pos()!;
    return [t.slice(0, p - 1).join(''), t[p - 1] ?? ' ', t.slice(p).join('')];
  });
  /** The word being typed where the caret is. */
  private readonly word = computed(() => /[A-Za-z_][\w.]*$/.exec(this.value().slice(0, this.caret()))?.[0] ?? '');
  protected readonly offers = computed(() => {
    const w = this.word().toLowerCase(), all = this.fields();
    return (w ? all.filter(f => f.name.startsWith(w) || f.label.toLowerCase().replace(/\s+/g, '').startsWith(w) || f.label.toLowerCase().startsWith(w)) : all).slice(0, 8);
  });

  constructor() {
    // The sentence points at the character: where its underline is, measured once it is drawn.
    afterRenderEffect(() => {
      const at = this.at()?.nativeElement;
      this.x.set(at ? at.getBoundingClientRect().left - this.frame().nativeElement.getBoundingClientRect().left : 0);
    });
  }

  protected type(box: HTMLTextAreaElement) {
    this.caret.set(box.selectionStart);
    this.valueChange.emit(box.value);
  }

  protected clear(box: HTMLTextAreaElement) {
    box.value = '';
    box.focus();
    this.type(box);
  }

  /** Puts a word or a function where the caret is, spaced from what is around it, the caret inside a function's brackets. */
  protected put(box: HTMLTextAreaElement, what: string) {
    const from = box.selectionStart ?? box.value.length, to = box.selectionEnd ?? from, before = box.value.slice(0, from), after = box.value.slice(to);
    const word = /^[A-Z]+$/.test(what), text = (word && before && !/\s$/.test(before) ? ' ' : '') + what + (word ? ' ' : '');
    box.value = before + text + after;
    const caret = from + (word ? text.length : text.indexOf('(') + 1);
    box.focus();
    box.setSelectionRange(caret, caret);
    this.type(box);
  }

  /** Puts a field's name where the caret is, in place of the word being typed. */
  protected insert(box: HTMLTextAreaElement, name: string) {
    const end = box.selectionStart ?? box.value.length, from = end - this.word().length;
    box.value = box.value.slice(0, from) + name + box.value.slice(box.selectionEnd ?? end);
    box.focus();
    box.setSelectionRange(from + name.length, from + name.length);
    this.type(box);
  }
}
