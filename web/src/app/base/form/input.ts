import { Component, ElementRef, ViewEncapsulation, computed, effect, inject, input, output, signal, untracked, viewChild } from '@angular/core';
import { Api, Field, Hit, Rec } from '../api';
import { Day } from './day';
import { Add, Glyph, Key, Tile } from '../marks/marks';
import { Match } from '../marks/match';
import { Pop } from '../marks/pop';

/**
 * A lookup: type and the records whose names start with it show under the field; the last
 * choice makes a new one from what was typed. Arrow keys move, Enter picks.
 *
 *   <app-lookup [object]="'account'" [id]="draft.account_id" [name]="draft['account_id.name']" (picked)="set($event)" (make)="newAccount($event)" />
 */
@Component({
  selector: 'app-lookup',
  styleUrl: './input.css',
  encapsulation: ViewEncapsulation.None,
  imports: [Add, Glyph, Key, Match, Pop, Tile],
  template: `
    <div class="lk" #box>
      <app-i m="search" [s]="18" />
      <input #inp [id]="for()" [attr.autofocus]="autofocus() || null" [value]="text()" [class.invalid]="invalid()" [attr.aria-invalid]="invalid() || null" [placeholder]="'Search ' + (target()?.plural_label ?? 'records').toLowerCase()"
        role="combobox" aria-autocomplete="list" [attr.aria-expanded]="pop.open()" autocomplete="off"
        (input)="typed(inp.value, box)" (focus)="inp.select(); focused(box)" (keydown)="key($event, box)" (blur)="left()" />
      @if (id()) {
        <button type="button" class="lk-x" aria-label="Clear" (click)="pick(null); inp.focus()"><app-i m="remove" [s]="12" [b]="true" /></button>
      }
    </div>
    <app-pop #pop look="pop lk-pop" role="listbox" [hold]="true" [under]="true">
      @for (hit of hits(); track hit.id; let i = $index) {
        <button type="button" class="opt" role="option" [class.on]="i === at()" [attr.aria-selected]="i === at()" (pointerdown)="$event.preventDefault()" (click)="pick(hit)">
          <app-tile [object]="hit.object" /><span><span class="t"><app-match [text]="hit.name" [q]="text()" /></span></span>
          @if (i === at()) {<app-key>↵</app-key>}
        </button>
      }
      @if (!hits().length) {
        <p class="meta lk-none">No match</p>
      }
      @if (creatable() && text().trim()) {
        <button type="button" class="opt newopt" role="option" [class.on]="at() === hits().length" [attr.aria-selected]="at() === hits().length" (pointerdown)="$event.preventDefault()" (click)="pop.close(false); make.emit(text().trim())">
          <app-add /><span class="t">New {{ target()!.label.toLowerCase() }} “{{ text().trim() }}”</span>
        </button>
      }
    </app-pop>
  `,
})
export class Lookup {
  /** The object looked up to: one the catalog names, or "record" or "person" for any of several. */
  readonly object = input.required<string>();
  readonly id = input<number | null>(null);
  readonly name = input<string | null>(null);
  readonly for = input('');
  readonly invalid = input(false);
  /** Whoever holds the field makes a record from what was typed: "New" is offered. */
  readonly makes = input(false);
  /** For a person: only these are offered, instead of everyone who may open the CRM. */
  readonly people = input<{ id: number; name: string }[]>();
  /** It takes the focus when its dialog opens. */
  readonly autofocus = input(false);
  /** Before anything is typed, the records of its object opened lately on this device are offered, as Salesforce's recent items are. */
  readonly recents = input(false);
  readonly picked = output<Hit | null>();
  /** "New" inside the lookup: what was typed, for the screen to make a record from. */
  readonly make = output<string>();
  protected readonly api = inject(Api);
  protected readonly text = signal('');
  protected readonly hits = signal<Hit[]>([]);
  protected readonly at = signal(0);
  protected readonly pop = viewChild.required(Pop);
  protected readonly target = computed(() => this.api.object(this.object()));
  protected readonly creatable = computed(() => this.makes() && !!this.target()?.may.create && this.target()!.kind === 'record');
  /** The people who may open the CRM, visited or not: all of them are offered by name, before anything is typed. */
  protected readonly everyone = computed(() => (this.object() === 'user' ? (this.people() ?? [...this.api.people()].map(([id, name]) => ({ id, name }))).map((p): Hit => ({ id: p.id, object: 'user', name: p.name })) : undefined));
  protected readonly lately = computed(() => (this.recents() ? this.api.recent().filter(r => r.object === this.object()).slice(0, 6) : []));
  private asked = 0;

  constructor() {
    effect(() => {
      const name = this.name() ?? '';
      untracked(() => this.text.set(name));
    });
    // Who may be picked can arrive after something was typed: what is open is read against them again.
    effect(() => {
      const all = this.everyone();
      untracked(() => {
        if (!all || !this.pop().open()) return;
        const words = this.text().trim().toLowerCase();
        this.hits.set(all.filter(h => h.name.toLowerCase().includes(words)));
      });
    });
  }

  protected async typed(q: string, box: HTMLElement, said = true) {
    if (said) this.text.set(q);
    const mine = ++this.asked, all = this.everyone(), words = q.trim().toLowerCase();
    const hits = all ? all.filter(h => h.name.toLowerCase().includes(words)) : words ? (await this.api.names(this.object(), q.trim())).slice(0, 6) : this.lately();
    if (mine !== this.asked) return;
    this.hits.set(hits);
    this.at.set(0);
    words || all || hits.length ? this.pop().show(box) : this.pop().close(false);
  }

  protected focused(box: HTMLElement) {
    if (this.everyone()) return void this.typed('', box, false);
    if (this.text() || !this.lately().length) return;
    // Focused as its dialog opens: the list waits for the dialog to come to rest (a phone's sheet rises), so it hangs under the field.
    requestAnimationFrame(async () => {
      await Promise.allSettled(box.closest('dialog')?.getAnimations().map(a => a.finished) ?? []);
      if (!this.text()) this.typed('', box, false);
    });
  }

  protected key(e: KeyboardEvent, box: HTMLElement) {
    const n = this.hits().length + (this.creatable() && this.text().trim() ? 1 : 0);
    if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
      e.preventDefault();
      if (!this.pop().open()) return void this.typed(this.text(), box);
      this.at.update(i => (i + (e.key === 'ArrowDown' ? 1 : n - 1)) % Math.max(n, 1));
    } else if (e.key === 'Enter' && this.pop().open()) {
      e.preventDefault();
      e.stopPropagation();
      const hit = this.hits()[this.at()];
      if (hit) this.pick(hit);
      else if (n) { this.pop().close(false); this.make.emit(this.text().trim()); }
    }
  }

  protected pick(hit: Hit | null) {
    this.pop().close(false);
    this.text.set(hit?.name ?? '');
    this.picked.emit(hit);
  }

  /** Leaving with words that were not picked puts the field back to what it holds. */
  protected left() {
    this.pop().close(false);
    if (this.text() !== (this.name() ?? '')) this.text() ? this.text.set(this.name() ?? '') : this.picked.emit(null);
  }
}

/** Simple rich text: bold, a list, a link. What it holds is HTML, which the server cuts down to a safe few tags. */
@Component({
  selector: 'app-rich',
  styleUrl: './input.css',
  encapsulation: ViewEncapsulation.None,
  imports: [Glyph],
  host: { class: 'richbox' },
  template: `
    <div class="rich-tools">
      <button type="button" class="btn quiet sm icon" aria-label="Bold" (pointerdown)="$event.preventDefault()" (click)="run('bold')"><b>B</b></button>
      <button type="button" class="btn quiet sm icon" aria-label="Bulleted list" (pointerdown)="$event.preventDefault()" (click)="run('insertUnorderedList')"><app-i m="bullets" [s]="18" /></button>
      <button type="button" class="btn quiet sm icon" aria-label="Link" (pointerdown)="$event.preventDefault()" (click)="link()"><app-i m="link" [s]="18" /></button>
    </div>
    <div #box class="rich in" contenteditable="true" role="textbox" aria-multiline="true" [attr.aria-label]="label()" (input)="changed.emit(box.innerHTML)"></div>
  `,
})
export class Rich {
  readonly value = input<string | null>('');
  readonly label = input('');
  readonly changed = output<string>();
  private readonly box = viewChild.required<ElementRef<HTMLElement>>('box');

  constructor() {
    effect(() => {
      const el = this.box().nativeElement, v = this.value() ?? '';
      if (el.innerHTML !== v && document.activeElement !== el) el.innerHTML = v;
    });
  }

  protected run(command: string, value?: string) {
    document.execCommand(command, false, value);
    this.changed.emit(this.box().nativeElement.innerHTML);
  }

  protected link() {
    const picked = getSelection()?.toString().trim() ?? '';
    if (/^(https?:\/\/|mailto:)\S+$/.test(picked)) this.run('createLink', picked);
    else if (/^[\w-]+(\.[\w-]+)+\S*$/.test(picked)) this.run('createLink', 'https://' + picked);
  }
}

const pad = (n: number) => String(n).padStart(2, '0');
/** A moment as <input type="datetime-local"> holds it, in this browser's zone, and back to UTC. */
const toLocal = (iso: string) => { const d = new Date(iso); return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`; };
const toUTC = (local: string) => new Date(local).toISOString().slice(0, 19) + 'Z';

/**
 * The control a field is filled in with, by its type: a picklist offers its values (only
 * those its controlling field allows), a stage its pipeline's stages, a lookup searches,
 * money is typed in whole units. It holds nothing itself: what is typed goes out as
 * (changed), with a lookup's name beside its id.
 *
 *   <app-input [object]="'contact'" [field]="f" [rec]="draft()" (changed)="set($event)" />
 */
@Component({
  selector: 'app-input',
  styleUrl: './input.css',
  encapsulation: ViewEncapsulation.None,
  imports: [Day, Lookup, Rich],
  template: `
    @let f = field();
    @let v = rec()[f.name];
    @switch (control()) {
      @case ('lookup') {
        <app-lookup [object]="f.lookup!" [for]="for()" [id]="v" [name]="rec()[f.name + '.name']" [invalid]="invalid()" [makes]="makes()" [people]="people()"
          (picked)="looked($event); done.emit()" (make)="make.emit($event)" />
      }
      @case ('select') {
        <select #s [id]="for()" [class.invalid]="invalid()" [attr.aria-invalid]="invalid() || null" (change)="emit(s.value === '' ? null : f.type === 'stage' ? +s.value : s.value); picked()"
          (keydown)="key($event)" (pointerdown)="pointed()">
          <option value="" [selected]="v == null"></option>
          @for (o of options(); track o.value) {
            <option [value]="o.value" [selected]="o.value == v">{{ o.label }}</option>
          }
        </select>
      }
      @case ('many') {
        <div class="manypick" role="group">
          @for (o of options(); track o.value) {
            <label class="chip" [class.on]="v?.includes(o.value)"><input type="checkbox" class="sr-only" [checked]="v?.includes(o.value)" (change)="emit(many(v, '' + o.value))" />{{ o.label }}</label>
          }
        </div>
      }
      @case ('checkbox') { <input type="checkbox" [id]="for()" [checked]="!!v" #c (change)="emit(c.checked); done.emit()" /> }
      @case ('long') { <textarea #t [id]="for()" rows="3" [value]="v ?? ''" [class.invalid]="invalid()" (input)="emit(t.value || null)"></textarea> }
      @case ('rich') { <app-rich [value]="v" [label]="f.label" (changed)="emit($event || null)" /> }
      @case ('date') { <app-day [for]="for()" [value]="v" [invalid]="invalid()" (changed)="emit($event)" (done)="done.emit()" /> }
      @case ('datetime') { <input #dt type="datetime-local" [id]="for()" [value]="v ? local(v) : ''" [class.invalid]="invalid()" (input)="emit(dt.value ? utc(dt.value) : null)" (change)="picked()" (keydown)="key($event)" (pointerdown)="pointed()" /> }
      @case ('number') {
        <input #n [id]="for()" inputmode="decimal" autocomplete="off" [value]="v == null ? '' : kind() === 'currency' ? api.fromMinor(v) : v" [class.invalid]="invalid()" [attr.aria-invalid]="invalid() || null"
          (input)="emit(number(n.value))" (keydown.enter)="done.emit()" />
      }
      @default {
        <input #x [id]="for()" [type]="kind() === 'email' ? 'email' : kind() === 'phone' ? 'tel' : kind() === 'url' ? 'url' : 'text'" autocomplete="off" [value]="v ?? ''"
          [class.invalid]="invalid()" [attr.aria-invalid]="invalid() || null" (input)="emit(x.value || null)" (keydown.enter)="done.emit()" />
      }
    }
  `,
})
export class InputOf {
  readonly object = input.required<string>();
  readonly field = input.required<Field>();
  readonly rec = input.required<Rec>();
  readonly for = input('');
  readonly invalid = input(false);
  /** The caller answers (make) with a new record: a lookup offers "New". */
  readonly makes = input(false);
  /** A person lookup offers only these. */
  readonly people = input<{ id: number; name: string }[]>();
  /** Every change, as it is typed: the caller holds it. */
  readonly changed = output<Rec>();
  /** The value is chosen: Enter in a one-line control, or a pick with the pointer (a day from the calendar, a value from a list, a lookup's match, a tick). Typing a day or walking a list with the arrows is not one. */
  readonly done = output();
  readonly make = output<string>();
  protected readonly api = inject(Api);
  protected readonly local = toLocal;
  protected readonly utc = toUTC;
  protected readonly kind = computed(() => this.api.kind(this.field()));

  protected readonly control = computed(() => {
    const k = this.field().type === 'rollup' ? this.kind() : this.field().type;
    return ({ lookup: 'lookup', picklist: 'select', stage: 'select', multi_picklist: 'many', checkbox: 'checkbox', long_text: 'long', rich_text: 'rich', date: 'date', datetime: 'datetime', number: 'number', percent: 'number', currency: 'number' } as Record<string, string>)[k] ?? 'text';
  });

  /** A picklist's values still offered, less those its controlling field's value rules out; a stage's pipeline. */
  protected readonly options = computed(() => {
    const f = this.field();
    if (f.type === 'stage') return (this.api.pipeline(this.object())?.stages ?? []).filter(s => s.is_active || s.id === this.rec()[f.name]).map(s => ({ value: s.id as number | string, label: s.name }));
    const by = f.controlling_field ? this.rec()[f.controlling_field] : undefined;
    return (f.values ?? []).filter(v => (v.is_active || v.value === this.rec()[f.name]) && (!f.controlling_field || !v.when?.length || v.when.includes(by))).map(v => ({ value: v.value as number | string, label: v.label }));
  });

  /** Keys were used since the pointer last was: a change is typing, not a pick. */
  protected keyed = false;

  /** The pointer is used: what changes next is a pick. Nothing is returned, so the press is the browser's own and the control takes focus. */
  protected pointed() { this.keyed = false; }

  protected key(e: KeyboardEvent) {
    if (e.key === 'Enter') return this.done.emit();
    if (e.key !== 'Tab' && e.key !== 'Escape') this.keyed = true;
  }

  protected picked() {
    if (!this.keyed) this.done.emit();
  }

  protected looked(hit: Hit | null) {
    const name = this.field().name;
    this.changed.emit({ [name]: hit?.id ?? null, [name + '.name']: hit?.name ?? null, [name + '.object']: hit?.object ?? null });
  }

  protected emit(value: unknown) {
    this.changed.emit({ [this.field().name]: value });
  }

  protected number(text: string) {
    const n = Number(text.replace(/[$,%\s]/g, ''));
    return text.trim() === '' ? null : Number.isNaN(n) ? text : this.kind() === 'currency' ? this.api.toMinor(n) : n;
  }

  protected many(held: string[] | null, value: string) {
    const all = held ?? [];
    return all.includes(value) ? all.filter(v => v !== value) : [...all, value];
  }
}
