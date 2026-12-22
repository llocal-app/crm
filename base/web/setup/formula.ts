import { Component, ElementRef, afterRenderEffect, computed, input, output, signal, viewChild } from '@angular/core';
import { Field } from '../api';
import { Glyph, Late } from '../marks/marks';
import { t } from '../i18n';

const joins = ['AND', 'OR', 'NOT'];
const asks = ['ISBLANK()', 'ISPICKVAL(, "")', 'TODAY()', 'CONTAINS(, "")'];
const before = ['ISCHANGED()', 'PRIORVALUE()', 'ISNEW()'];
const makes = ['IF(, , )', 'TODAY()', 'TEXT()', 'ROUND(, 2)', 'BLANKVALUE(, )'];

export function token(f: Field): string {
  const t = f.label.split(/\s+/).map(w => w.charAt(0).toUpperCase() + w.slice(1)).join('');
  return /^[A-Za-z]\w*$/.test(t) ? t : f.name;
}

export function labelled(fields: Field[], text: string): string {
  const by = new Map(fields.map(f => [f.name.toLowerCase(), f]));
  return text.replace(/"(?:[^"\\]|\\.)*"|'(?:[^'\\]|\\.)*'|(\.?)\b([A-Za-z_]\w*)\b(?!\s*\()/g, (all, dot: string | undefined, word: string | undefined) => {
    const f = word && !dot ? by.get(word.toLowerCase()) : undefined;
    return f ? token(f) : all;
  });
}

export function exampleOf(fields: Field[], kind: (f: Field) => string): string {
  const near = fields.slice(0, 8), pick = (want: (f: Field) => boolean) => near.find(want) ?? fields.find(want);
  const figure = pick(f => ['currency', 'number'].includes(kind(f))), choice = pick(f => ['stage', 'picklist'].includes(f.type));
  return [figure && `${token(figure)} > 1000`, choice && `ISCHANGED(${token(choice)})`].filter(Boolean).join(' AND ');
}

export function symbols(text: string): string {
  return text.replace(/"(?:[^"\\]|\\.)*"|'(?:[^'\\]|\\.)*'|\s(AND|OR)\s/gi, (all, w: string | undefined) => (!w ? all : w.toLowerCase() === 'and' ? ' && ' : ' || '));
}

@Component({
  selector: 'app-formula',
  imports: [Glyph, Late],
  host: { class: 'fx' },
  template: `
    <div class="fx-box" #frame [class.clearable]="!!value()">
      <textarea #box class="mono" [rows]="rows()" spellcheck="false" autocapitalize="off" autocomplete="off" [id]="inputId()" [attr.aria-label]="label() || null" [placeholder]="placeholder()" [value]="value()" [class.invalid]="!!error()"
        [attr.aria-invalid]="!!error()" [attr.aria-describedby]="inputId() + '-says'" (input)="type(box)" (keyup)="caret.set(box.selectionStart)" (click)="caret.set(box.selectionStart)" (focus)="focused.set(true); caret.set(box.selectionStart)"></textarea>
      @if (error() && pos()) {<pre class="fx-m mono" aria-hidden="true">{{ parts()[0] }}<mark #at>{{ parts()[1] }}</mark>{{ parts()[2] }}</pre>}
      @if (value()) {<button type="button" class="fx-x" [attr.aria-label]="t('formula.clear', 'Clear it')" [title]="t('formula.clear', 'Clear it')" (pointerdown)="$event.preventDefault()" (click)="clear(box)"><app-i m="close" [s]="12" [b]="true" /></button>}
    </div>
    <div class="fx-says" [id]="inputId() + '-says'" aria-live="polite" [style.--x.px]="x()">
      @if (error(); as e) {<app-late [class.at]="!!pos()">{{ e }}</app-late>} @else if (ok() && value().trim()) {<span class="fok"><app-i m="done" [s]="14" [b]="true" />{{ ok() }}</span>}
    </div>
    @if (focused() && offers().length) {
      <div class="fx-offer" role="group" [attr.aria-label]="t('formula.put', 'Put a field in')">@if (help()) {<span class="meta">{{ t('formula.fields', 'Fields') }}</span>}@for (f of offers(); track f.name) {<button type="button" class="chip" tabindex="-1" [title]="f.name" (pointerdown)="$event.preventDefault()" (click)="insert(box, token(f))">{{ f.label }}</button>}</div>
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
  readonly fields = input<Field[]>([]);
  readonly error = input<string | undefined>('');
  readonly pos = input<number | undefined>(0);
  readonly ok = input('');
  readonly rows = input(2);
  readonly inputId = input('fx');
  readonly label = input('');
  readonly placeholder = input('');
  readonly help = input<'' | 'condition' | 'change' | 'value'>('');
  readonly example = input('');
  protected readonly t = t;
  protected readonly joins = joins;
  protected readonly functions = computed(() => (this.help() === 'value' ? makes : this.help() === 'change' ? [...before, ...asks] : asks));

  protected readonly focused = signal(false);
  protected readonly caret = signal(0);
  protected readonly x = signal(0);
  private readonly at = viewChild<ElementRef<HTMLElement>>('at');
  private readonly frame = viewChild.required<ElementRef<HTMLElement>>('frame');

  protected readonly parts = computed(() => {
    const t = [...this.value()], p = this.pos()!;
    return [t.slice(0, p - 1).join(''), t[p - 1] ?? ' ', t.slice(p).join('')];
  });
  private readonly word = computed(() => /[A-Za-z_][\w.]*$/.exec(this.value().slice(0, this.caret()))?.[0] ?? '');
  protected readonly offers = computed(() => {
    const w = this.word().toLowerCase(), all = this.fields();
    return (w ? all.filter(f => f.name.startsWith(w) || f.label.toLowerCase().replace(/\s+/g, '').startsWith(w) || f.label.toLowerCase().startsWith(w)) : all).slice(0, 8);
  });

  constructor() {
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

  protected put(box: HTMLTextAreaElement, what: string) {
    const from = box.selectionStart ?? box.value.length, to = box.selectionEnd ?? from, before = box.value.slice(0, from), after = box.value.slice(to);
    const word = /^[A-Z]+$/.test(what), text = (word && before && !/\s$/.test(before) ? ' ' : '') + what + (word ? ' ' : '');
    box.value = before + text + after;
    const caret = from + (word ? text.length : text.indexOf('(') + 1);
    box.focus();
    box.setSelectionRange(caret, caret);
    this.type(box);
  }

  protected insert(box: HTMLTextAreaElement, name: string) {
    const end = box.selectionStart ?? box.value.length, from = end - this.word().length;
    box.value = box.value.slice(0, from) + name + box.value.slice(box.selectionEnd ?? end);
    box.focus();
    box.setSelectionRange(from + name.length, from + name.length);
    this.type(box);
  }
}
