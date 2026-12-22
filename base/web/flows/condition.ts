import { Component, computed, effect, inject, input, linkedSignal, output, signal, untracked } from '@angular/core';
import { Api, Field, Obj } from '../api';
import { Glyph, Late } from '../marks/marks';
import { FormulaBox, exampleOf, symbols } from '../setup/formula';

// A condition said as a sentence of chips: a field, a test, a value, joined by "and" or
// "or". Each line is written as the formula language for the server; a formula that is one
// of these shapes reads back into the lines, and any other stays in the formula box, which
// is the advanced road, one press away.

/** One line: the field, what is asked of it, and the value it is compared with. */
interface Line { field: string; test: string; value: string }
interface Test { k: string; say: string; value?: boolean }

const tests = {
  text: [{ k: 'is', say: 'is', value: true }, { k: 'not', say: 'is not', value: true }, { k: 'has', say: 'contains', value: true }, { k: 'empty', say: 'is empty' }, { k: 'filled', say: 'is filled in' }],
  number: [{ k: 'is', say: 'is', value: true }, { k: 'not', say: 'is not', value: true }, { k: '>', say: 'is over', value: true }, { k: '<', say: 'is under', value: true }, { k: '>=', say: 'is at least', value: true }, { k: '<=', say: 'is at most', value: true }, { k: 'empty', say: 'is empty' }, { k: 'filled', say: 'is filled in' }],
  date: [{ k: 'is', say: 'is', value: true }, { k: '<', say: 'is before', value: true }, { k: '>', say: 'is after', value: true }, { k: 'empty', say: 'is empty' }, { k: 'filled', say: 'is filled in' }],
  picklist: [{ k: 'is', say: 'is', value: true }, { k: 'not', say: 'is not', value: true }, { k: 'empty', say: 'is empty' }, { k: 'filled', say: 'is filled in' }],
  multi: [{ k: 'has', say: 'includes', value: true }, { k: 'empty', say: 'is empty' }, { k: 'filled', say: 'is filled in' }],
  checkbox: [{ k: 'yes', say: 'is ticked' }, { k: 'no', say: 'is not ticked' }],
  lookup: [{ k: 'empty', say: 'is empty' }, { k: 'filled', say: 'is filled in' }],
} satisfies Record<string, Test[]>;
const changed: Test = { k: 'changed', say: 'changed' };
const ops: Record<string, string> = { is: '=', not: '<>', '>': '>', '<': '<', '>=': '>=', '<=': '<=' };

const quote = (v: string) => `"${v.replace(/\\/g, '\\\\').replace(/"/g, '\\"')}"`;
const unquote = (v: string) => /^"((?:[^"\\]|\\.)*)"$/s.exec(v.trim())?.[1].replace(/\\(.)/g, '$1');
/** Splits at the top level only: never inside brackets or quotes. */
function split(text: string, by: string): string[] {
  const out: string[] = [];
  let depth = 0, inQuote = false, from = 0;
  for (let i = 0; i < text.length; i++) {
    const c = text[i];
    if (inQuote) inQuote = c === '\\' ? (i++, true) : c !== '"';
    else if (c === '"') inQuote = true;
    else if (c === '(') depth++;
    else if (c === ')') depth--;
    else if (!depth && text.startsWith(by, i)) {
      out.push(text.slice(from, i));
      from = i + by.length;
      i = from - 1;
    }
  }
  return [...out, text.slice(from)].map(s => s.trim());
}

@Component({
  selector: 'app-condition',
  imports: [FormulaBox, Glyph, Late],
  styles: `
    :host{display:grid;gap:8px;min-width:0}
    .cd-l{display:flex;flex-wrap:wrap;align-items:center;gap:6px;min-width:0}
    .cd-j{color:var(--ink-mute);font-size:var(--m);font-weight:var(--weight-medium);min-width:24px}
    select.chip,input.chip{width:auto;min-height:0;height:32px;border:0;font:inherit;max-width:100%;cursor:pointer;background-color:var(--surface)}
    select.chip{field-sizing:content;padding:0 28px 0 12px;background-image:url("data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' width='12' height='8' viewBox='0 0 12 8'%3E%3Cpath d='M1.5 1.75 6 6.25l4.5-4.5' fill='none' stroke='%235d6370' stroke-width='1.6' stroke-linecap='round' stroke-linejoin='round'/%3E%3C/svg%3E");background-repeat:no-repeat;background-position:right 11px center;background-size:10px 7px}
    select.chip.fd{color:var(--ink);font-weight:var(--weight-strong)}
    select.chip.ts{box-shadow:none;background-color:transparent;padding-left:4px;color:var(--ink-soft)}
    input.chip{cursor:text;width:9em;padding:0 12px;color:var(--ink)}
    input.chip:focus-visible,select.chip:focus-visible{box-shadow:inset 0 0 0 1.5px var(--accent-ink)}
    .chip.need{background-color:var(--accent-wash);box-shadow:inset 0 0 0 1px var(--accent-line);color:var(--accent-ink)}
    .cd-x{display:grid;place-items:center;width:28px;height:28px;border:0;border-radius:50%;background:none;color:var(--ink-mute);cursor:pointer}
    .cd-x:hover{background:var(--ground)}
    .cd-a{display:flex;flex-wrap:wrap;align-items:center;gap:4px 12px}
    .cd-a .btn{gap:6px}
    @media (max-width:640px){select.chip,input.chip{height:44px;font-size:16px}.cd-x{width:44px;height:44px}}
  `,
  template: `
    @if (writing()) {
      <app-formula [inputId]="inputId()" [rows]="rows()" [label]="label()" [help]="changes() ? 'change' : 'condition'" [example]="example()" [placeholder]="placeholder()" [value]="value()" (valueChange)="valueChange.emit($event)" [fields]="fields()" [error]="error()" [pos]="pos()" [ok]="ok()" />
      <div class="cd-a"><button type="button" class="btn quiet sm" [disabled]="!!value().trim() && !read(value())" [title]="value().trim() && !read(value()) ? 'This one is too tangled to say in words' : ''" (click)="toWords()"><crm-i m="bullets" [s]="16" />In words</button></div>
    } @else {
      <div role="group" [attr.aria-label]="label()">
        @for (l of lines(); track $index; let i = $index) {
          <div class="cd-l">
            @if (i === 1) {
              <select class="chip ts cd-j" [attr.aria-label]="'Every line, or any'" [value]="any() ? 'or' : 'and'" (change)="setAny($any($event.target).value === 'or')"><option value="and">and</option><option value="or">or</option></select>
            } @else if (i > 1) {<span class="cd-j">{{ any() ? 'or' : 'and' }}</span>}
            <select class="chip fd" [class.need]="!l.field" [attr.aria-label]="'Field ' + (i + 1)" [title]="l.field ? l.field : ''" (change)="setField(i, $any($event.target).value)">
              <option value="" [selected]="!l.field" disabled>a field</option>
              @for (f of fields(); track f.name) {<option [value]="f.name" [selected]="f.name === l.field">{{ f.label }}</option>}
            </select>
            @if (l.field) {
              <select class="chip ts" [attr.aria-label]="'What ' + labelOf(l.field) + ' is asked'" (change)="setTest(i, $any($event.target).value)">
                @for (t of testsOf(l.field); track t.k) {<option [value]="t.k" [selected]="t.k === l.test">{{ t.say }}</option>}
              </select>
              @if (needsValue(l)) {
                @if (choices(l.field); as cs) {
                  <select class="chip" [class.need]="!l.value" [attr.aria-label]="'The value ' + labelOf(l.field) + ' is compared with'" (change)="setValue(i, $any($event.target).value)">
                    <option value="" [selected]="!l.value" disabled>a value</option>
                    @for (c of cs; track c) {<option [value]="c" [selected]="c === l.value">{{ c }}</option>}
                  </select>
                } @else {
                  <input class="chip" [class.need]="!l.value" [type]="inputType(l.field)" [attr.inputmode]="inputType(l.field) === 'number' ? 'decimal' : null" [value]="l.value" placeholder="a value" [attr.aria-label]="'The value ' + labelOf(l.field) + ' is compared with'" (input)="setValue(i, $any($event.target).value)" />
                }
              }
            }
            @if (lines().length > 1) {<button type="button" class="cd-x" [attr.aria-label]="'Take line ' + (i + 1) + ' away'" (click)="drop(i)"><crm-i m="close" [s]="14" [b]="true" /></button>}
          </div>
        }
      </div>
      @if (error()) {<crm-late>{{ error() }}</crm-late>}
      <div class="cd-a">
        <button type="button" class="btn quiet sm" (click)="add()"><crm-i m="add" [s]="16" />{{ any() ? 'Or' : 'And' }}</button>
        <button type="button" class="btn quiet sm" (click)="writing.set(true)"><crm-i m="edit" [s]="16" />Write a formula</button>
      </div>
    }
  `,
})
export class Condition {
  readonly value = input.required<string>();
  readonly valueChange = output<string>();
  readonly object = input.required<Obj>();
  /** The fields it may ask about, in the order they are offered. */
  readonly fields = input<Field[]>([]);
  /** Whether "changed" may be asked: only where a save's before and after are both known. */
  readonly changes = input(false);
  readonly error = input<string | undefined>('');
  readonly pos = input<number | undefined>(0);
  readonly ok = input('');
  readonly rows = input(2);
  readonly inputId = input('cd');
  readonly label = input('');
  readonly placeholder = input('');
  /** Whether it opens on the formula box, with the lines a press away, rather than the reverse. */
  readonly formula = input(false);

  private readonly api = inject(Api);
  protected readonly example = computed(() => exampleOf(this.fields(), f => this.api.kind(f)));
  protected readonly writing = linkedSignal(() => this.formula());
  protected readonly lines = signal<Line[]>([{ field: '', test: '', value: '' }]);
  protected readonly any = signal(false);
  /** The formula these lines last wrote: a value that differs came from outside. */
  private wrote = '';
  private readonly byName = computed(() => new Map(this.object().fields.map(f => [f.name, f])));

  constructor() {
    effect(() => {
      const v = this.value();
      untracked(() => {
        if (v === this.wrote) return;
        const read = this.read(v);
        if (read) {
          this.lines.set(read.lines);
          this.any.set(read.any);
          this.wrote = v;
        } else if (v.trim()) this.writing.set(true);
      });
    });
  }

  protected labelOf(name: string) { return this.byName().get(name)?.label ?? name; }
  private kindOf(f: Field): keyof typeof tests {
    const k = this.api.kind(f);
    if (['number', 'currency', 'percent', 'auto_number'].includes(k)) return 'number';
    if (k === 'date' || k === 'datetime') return 'date';
    if (k === 'picklist' || k === 'stage') return 'picklist';
    if (k === 'multi_picklist') return 'multi';
    if (k === 'checkbox') return 'checkbox';
    if (k === 'lookup') return 'lookup';
    return 'text';
  }
  protected testsOf(name: string): Test[] {
    const f = this.byName().get(name);
    return f ? [...tests[this.kindOf(f)], ...(this.changes() ? [changed] : [])] : [];
  }
  protected needsValue(l: Line) { return !!this.testsOf(l.field).find(t => t.k === l.test)?.value; }
  protected choices(name: string): string[] | undefined {
    const f = this.byName().get(name)!;
    if (this.api.kind(f) === 'stage') return (this.api.pipeline(this.object().name)?.stages ?? []).map(s => s.name);
    return f.values?.length ? f.values.filter(v => v.is_active).map(v => v.value) : undefined;
  }
  protected inputType(name: string) {
    const k = this.kindOf(this.byName().get(name)!);
    return k === 'number' ? 'number' : k === 'date' ? 'date' : 'text';
  }

  protected setField(i: number, field: string) { this.edit(i, { field, test: this.testsOf(field)[0]?.k ?? '', value: '' }); }
  protected setTest(i: number, test: string) { this.edit(i, { test }); }
  protected setValue(i: number, value: string) { this.edit(i, { value }); }
  protected setAny(any: boolean) { this.any.set(any); this.emit(); }
  protected add() { this.lines.update(ls => [...ls, { field: '', test: '', value: '' }]); }
  protected drop(i: number) { this.lines.update(ls => ls.filter((_, j) => j !== i)); this.emit(); }
  private edit(i: number, patch: Partial<Line>) {
    this.lines.update(ls => ls.map((l, j) => (j === i ? { ...l, ...patch } : l)));
    this.emit();
  }

  /** From the formula box back to words: only offered when the formula is one of the shapes they say. */
  protected toWords() {
    const read = this.read(this.value()) ?? { lines: [{ field: '', test: '', value: '' }], any: false };
    this.lines.set(read.lines);
    this.any.set(read.any);
    this.wrote = this.value();
    this.writing.set(false);
  }

  /** The lines as a formula; a line not finished yet is left out. */
  private emit() {
    const parts = this.lines().map(l => this.write(l)).filter(Boolean);
    this.wrote = parts.length > 1 ? parts.join(this.any() ? ' || ' : ' && ') : parts[0] ?? '';
    this.valueChange.emit(this.wrote);
  }
  private write(l: Line): string {
    const f = this.byName().get(l.field);
    if (!f || !l.test) return '';
    const kind = this.kindOf(f), name = f.name, v = l.value.trim();
    switch (l.test) {
      case 'empty': return `ISBLANK(${name})`;
      case 'filled': return `NOT(ISBLANK(${name}))`;
      case 'changed': return `ISCHANGED(${name})`;
      case 'yes': return name;
      case 'no': return `NOT(${name})`;
      case 'has': return v ? (kind === 'multi' ? `INCLUDES(${name}, ${quote(v)})` : `CONTAINS(${name}, ${quote(v)})`) : '';
    }
    if (!v) return '';
    if (kind === 'picklist') return l.test === 'not' ? `NOT(ISPICKVAL(${name}, ${quote(v)}))` : `ISPICKVAL(${name}, ${quote(v)})`;
    const value = kind === 'number' ? String(this.api.kind(f) === 'percent' ? +(+v / 100).toFixed(6) : +v)
      : kind === 'date' ? `DATE(${v.split('-').map(Number).join(', ')})` : quote(v);
    return `${name} ${ops[l.test]} ${value}`;
  }

  /** A formula as lines, or undefined when it is not one of the shapes they say. */
  protected read(text: string): { lines: Line[]; any: boolean } | undefined {
    text = symbols(text).trim();
    if (!text) return { lines: [{ field: '', test: '', value: '' }], any: false };
    for (const [by, any] of [['||', true], ['&&', false]] as const) {
      const within = new RegExp(`^${any ? 'OR' : 'AND'}\\s*\\((.*)\\)$`, 'is').exec(text)?.[1];
      const parts = within !== undefined && split(within, ')').length === 1 ? split(within, ',') : split(text, by);
      if (parts.length > 1) {
        const lines = parts.map(p => this.line(p));
        return lines.every(l => l) ? { lines: lines as Line[], any } : undefined;
      }
    }
    const one = this.line(text);
    return one ? { lines: [one], any: false } : undefined;
  }
  private field(word: string): Field | undefined {
    const flat = (s: string) => s.toLowerCase().replace(/[_\s]/g, ''), w = word.trim().toLowerCase();
    return this.object().fields.find(f => f.name.toLowerCase() === w) ?? this.object().fields.find(f => flat((f as { alias?: string }).alias ?? '') === flat(w) || flat(f.label) === flat(w) || (!f.is_custom && flat(f.name) === flat(w)));
  }
  private line(text: string): Line | undefined {
    const call = (fn: string, s: string) => new RegExp(`^${fn}\\s*\\(\\s*(.*?)\\s*\\)$`, 'is').exec(s)?.[1];
    const has = (f: Field | undefined, test: string, value = '') => (f && this.testsOf(f.name).some(t => t.k === test) ? { field: f.name, test, value } : undefined);
    let m: string | undefined;
    const not = call('NOT', text);
    if (not !== undefined) {
      if ((m = call('ISBLANK', not)) !== undefined) return has(this.field(m), 'filled');
      if ((m = call('ISPICKVAL', not)) !== undefined) {
        const [f, v] = split(m, ',');
        return unquote(v ?? '') !== undefined ? has(this.field(f), 'not', unquote(v)!) : undefined;
      }
      return has(this.field(not), 'no');
    }
    if ((m = call('ISBLANK', text)) !== undefined) return has(this.field(m), 'empty');
    if ((m = call('ISCHANGED', text)) !== undefined) return has(this.field(m), 'changed');
    for (const fn of ['ISPICKVAL', 'INCLUDES', 'CONTAINS']) {
      if ((m = call(fn, text)) !== undefined) {
        const [f, v] = split(m, ',');
        return unquote(v ?? '') !== undefined ? has(this.field(f), fn === 'ISPICKVAL' ? 'is' : 'has', unquote(v)!) : undefined;
      }
    }
    for (const [op, test] of [['>=', '>='], ['<=', '<='], ['<>', 'not'], ['!=', 'not'], ['==', 'is'], ['=', 'is'], ['>', '>'], ['<', '<']]) {
      const sides = split(text, op);
      if (sides.length !== 2) continue;
      const f = this.field(sides[0]);
      if (!f) return undefined;
      const raw = sides[1], kind = this.kindOf(f);
      const date = /^DATE\s*\(\s*(\d{4})\s*,\s*(\d{1,2})\s*,\s*(\d{1,2})\s*\)$/i.exec(raw);
      const value = kind === 'number' && /^-?[\d.]+$/.test(raw) ? String(this.api.kind(f) === 'percent' ? +(+raw * 100).toFixed(4) : +raw)
        : kind === 'date' && date ? `${date[1]}-${date[2].padStart(2, '0')}-${date[3].padStart(2, '0')}` : kind === 'text' ? unquote(raw) : undefined;
      return value === undefined ? undefined : has(f, test, value);
    }
    const bare = this.field(text);
    return bare && this.kindOf(bare) === 'checkbox' ? has(bare, 'yes') : undefined;
  }
}
