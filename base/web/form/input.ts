import { HttpClient } from '@angular/common/http';
import { Component, ViewEncapsulation, computed, effect, inject, input, output, signal, untracked, viewChild } from '@angular/core';
import { Api, Field, Hit, Rec } from '../api';
import { namesLike } from '../names';
import { blank } from '../editor/doc';
import { Editor } from '../editor/editor';
import { Day } from './day';
import { Rating, Slider, scale } from './scale';
import { Typed, numberIn, written } from './typed';
import { Add, Face, Glyph, Key, Tile } from '../marks/marks';
import { Match } from '../marks/match';
import { Pop } from '../marks/pop';
import { t } from '../i18n';

@Component({
  selector: 'app-lookup',
  styleUrl: './input.css',
  encapsulation: ViewEncapsulation.None,
  imports: [Add, Face, Glyph, Key, Match, Pop, Tile],
  template: `
    <div class="lk" #box>
      <app-i m="search" [s]="18" />
      <input #inp [id]="for()" [attr.autofocus]="autofocus() || null" [value]="text()" [class.invalid]="invalid()" [attr.aria-invalid]="invalid() || null" [placeholder]="t('input.search', 'Search {what}', { what: (target()?.plural_label ?? '').toLowerCase() })"
        role="combobox" aria-autocomplete="list" [attr.aria-expanded]="pop.open()" autocomplete="off"
        (input)="typed(inp.value, box)" (focus)="inp.select(); focused(box)" (keydown)="key($event, box)" (blur)="left()" />
      @if (id()) {
        <button type="button" class="lk-x" [attr.aria-label]="t('common.clear', 'Clear')" (click)="pick(null); inp.focus()"><app-i m="remove" [s]="12" [b]="true" /></button>
      }
    </div>
    <app-pop #pop look="pop lk-pop" role="listbox" [label]="target()?.plural_label ?? ''" [hold]="true" [under]="true">
      @for (hit of hits(); track hit.id; let i = $index) {
        <button type="button" class="opt" role="option" [class.on]="i === at()" [attr.aria-selected]="i === at()" (pointerdown)="$event.preventDefault()" (click)="pick(hit)">
          @if (hit.object === 'user') {<app-face [name]="hit.name" size="sm" />} @else {<app-tile [object]="hit.object" />}<span><span class="t"><app-match [text]="hit.name" [q]="text()" /></span></span>
          @if (i === at()) {<app-key>↵</app-key>}
        </button>
      }
      @if (!hits().length) {
        <p class="meta lk-none">{{ t('input.none', 'No match') }}</p>
      }
      @if (offers()) {
        <button type="button" class="opt newopt" role="option" [class.on]="at() === hits().length" [attr.aria-selected]="at() === hits().length" (pointerdown)="$event.preventDefault()" (click)="made()">
          <app-add /><span class="t">{{ t('input.new', 'New {object} “{name}”', { object: target()!.label.toLowerCase(), name: text().trim() }) }}</span>
        </button>
      }
    </app-pop>
  `,
})
export class Lookup {
  protected readonly t = t;
  readonly object = input.required<string>();
  readonly id = input<number | null>(null);
  readonly name = input<string | null>(null);
  readonly for = input('');
  readonly invalid = input(false);
  readonly makes = input(false);
  readonly among = input<{ id: number; name: string }[]>();
  readonly without = input<number[]>([]);
  readonly clears = input(false);
  readonly autofocus = input(false);
  readonly recents = input(false);
  readonly picked = output<Hit | null>();
  readonly make = output<string>();
  protected readonly api = inject(Api);
  private readonly http = inject(HttpClient);
  protected readonly text = signal('');
  protected readonly hits = signal<Hit[]>([]);
  protected readonly at = signal(0);
  protected readonly pop = viewChild.required(Pop);
  protected readonly target = computed(() => this.api.object(this.object()));
  protected readonly creatable = computed(() => this.makes() && !!this.target()?.may.create && this.target()!.kind === 'record');
  protected readonly offers = computed(() => {
    const name = this.text().trim(), named = this.target()?.fields.find(f => f.name === this.target()!.name_field);
    return this.creatable() && !!name && !(named?.is_unique && this.hits().some(h => h.name.toLowerCase() === name.toLowerCase()));
  });
  protected readonly everyone = computed(() => (this.among() ?? (this.object() === 'user' ? [...this.api.people()].map(([id, name]) => ({ id, name })) : undefined))?.filter(p => !this.without().includes(p.id)).map((p): Hit => ({ id: p.id, object: this.object(), name: p.name })));
  protected readonly lately = computed(() => (this.recents() ? this.api.recent().filter(r => r.object === this.object()).slice(0, 6) : []));
  private asked = 0;

  constructor() {
    effect(() => {
      const name = this.name() ?? '';
      untracked(() => this.text.set(name));
    });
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
    const hits = all ? all.filter(h => h.name.toLowerCase().includes(words)) : words ? (await namesLike(this.http, this.object(), q.trim())).filter(h => !this.without().includes(h.id)).slice(0, 6) : this.lately();
    if (mine !== this.asked) return;
    this.hits.set(hits);
    this.at.set(said ? 0 : Math.max(0, hits.findIndex(h => h.id === this.id())));
    words || all || hits.length ? this.pop().show(box) : this.pop().close(false);
  }

  protected focused(box: HTMLElement) {
    if (this.everyone()) return void this.typed('', box, false);
    if (this.text() || !this.lately().length) return;
    requestAnimationFrame(async () => {
      await Promise.allSettled(box.closest('dialog')?.getAnimations().map(a => a.finished) ?? []);
      if (!this.text()) this.typed('', box, false);
    });
  }

  protected key(e: KeyboardEvent, box: HTMLElement) {
    const n = this.hits().length + (this.offers() ? 1 : 0);
    if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
      e.preventDefault();
      if (!this.pop().open()) return void this.typed(this.text(), box);
      this.at.update(i => (i + (e.key === 'ArrowDown' ? 1 : n - 1)) % Math.max(n, 1));
    } else if (e.key === 'Enter' && this.pop().open()) {
      e.preventDefault();
      e.stopPropagation();
      const hit = this.hits()[this.at()];
      if (hit) this.pick(hit);
      else if (n) this.made();
    }
  }

  protected made() {
    const name = this.text().trim();
    this.pop().close(false);
    if (this.clears()) this.text.set('');
    this.make.emit(name);
  }

  protected pick(hit: Hit | null) {
    this.pop().close(false);
    this.text.set(this.clears() ? '' : (hit?.name ?? ''));
    this.picked.emit(hit);
  }

  protected left() {
    this.pop().close(false);
    if (this.text() !== (this.name() ?? '')) this.text() ? this.text.set(this.name() ?? '') : this.picked.emit(null);
  }
}

@Component({
  selector: 'app-several',
  imports: [Glyph, Lookup],
  host: { class: 'sv', role: 'group', '(keydown.backspace)': 'back($event)' },
  template: `
    @for (r of held(); track r.id) {<span class="chip">{{ r.name ?? t('input.unseen', 'One you can’t see') }}<button type="button" [attr.aria-label]="t('input.take_off', 'Take off {name}', { name: r.name ?? '' })" (click)="keep(r.id)"><app-i m="remove" [s]="12" [b]="true" /></button></span>}
    <app-lookup [object]="object()" [for]="for()" [among]="among()" [without]="ids()" [clears]="true" [invalid]="invalid()" [makes]="nameAlone()" (picked)="$event && add($event)" (make)="make($event)" />
  `,
})
export class Several {
  readonly object = input.required<string>();
  readonly ids = input.required<number[]>();
  readonly names = input<(string | null)[]>([]);
  readonly among = input<{ id: number; name: string }[]>();
  readonly for = input('');
  readonly invalid = input(false);
  readonly makes = input(false);
  readonly changed = output<{ id: number; name: string | null }[]>();
  private readonly api = inject(Api);
  protected readonly t = t;
  protected readonly held = computed(() => this.ids().map((id, i) => ({ id, name: this.names()[i] ?? null })));
  protected readonly nameAlone = computed(() => {
    const o = this.api.object(this.object());
    return this.makes() && !!o?.fields.every(f => !f.is_required || f.name === o.name_field);
  });

  protected keep(without: number) { this.changed.emit(this.held().filter(r => r.id !== without)); }
  protected add(hit: { id: number; name: string }) { this.changed.emit([...this.held(), { id: hit.id, name: hit.name }]); }
  protected async make(name: string) {
    const o = this.api.object(this.object())!, made = await this.api.create(o.name, { [o.name_field!]: name });
    this.add({ id: made['id'], name: made[o.name_field!] });
  }
  protected back(e: Event) {
    const at = e.target as HTMLInputElement, last = this.held().at(-1);
    if (at.tagName === 'INPUT' && !at.value && last) this.keep(last.id);
  }
}

const ending = /(^|_)(close|due|expiration|end)_date$/;
const pad = (n: number) => String(n).padStart(2, '0');
const toLocal = (iso: string) => { const d = new Date(iso); return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`; };
const toUTC = (local: string) => new Date(local).toISOString().slice(0, 19) + 'Z';

@Component({
  selector: 'app-input',
  styleUrl: './input.css',
  encapsulation: ViewEncapsulation.None,
  imports: [Day, Editor, Lookup, Rating, Several, Slider, Typed],
  template: `
    @let f = field();
    @let v = rec()[f.name];
    @switch (control()) {
      @case ('lookup') {
        <app-lookup [object]="f.lookup!" [for]="for()" [id]="v" [name]="rec()[f.name + '.name']" [invalid]="invalid()" [makes]="makes()" [among]="among()"
          (picked)="looked($event); done.emit()" (make)="make.emit($event)" />
      }
      @case ('several') {
        <app-several [object]="f.lookup!" [for]="for()" [ids]="v ?? []" [names]="rec()[f.name + '.name'] ?? []" [invalid]="invalid()" [makes]="true" [among]="among()" (changed)="several($event)" />
      }
      @case ('duration') {
        <input #l [id]="for()" autocomplete="off" placeholder="2h 30m" [typed]="v == null ? '' : typeof v === 'number' ? api.spelled(v, true) : v" [class.invalid]="invalid()" [attr.aria-invalid]="invalid() || null"
          (input)="emit(l.value.trim() ? (api.seconds(l.value) ?? l.value) : null)" (keydown.enter)="done.emit()" />
      }
      @case ('select') {
        <select #s [id]="for()" [class.invalid]="invalid()" [attr.aria-invalid]="invalid() || null" (change)="emit(s.value === '' ? null : f.type === 'stage' ? +s.value : s.value); picked()"
          (keydown)="key($event)" (pointerdown)="pointed()">
          <option value="" [selected]="v == null">{{ f.blank }}</option>
          @for (o of options(); track o.value) {
            <option [value]="o.value" [selected]="o.value == v">{{ o.label }}</option>
          }
        </select>
      }
      @case ('one') {
        <div class="manypick listed" role="radiogroup" [attr.aria-label]="f.label">
          @for (o of options(); track o.value) {<label><input type="radio" [name]="for() || f.name" [checked]="v === o.value" (change)="emit(o.value); done.emit()" />{{ o.label }}</label>}
        </div>
      }
      @case ('many') {
        <div class="manypick" [class.listed]="f.kind === 'checkboxes'" role="group" [attr.aria-label]="f.label">
          @for (o of options(); track o.value) {
            <label [class.chip]="f.kind !== 'checkboxes'" [class.on]="v?.includes(o.value)"><input type="checkbox" [class.sr-only]="f.kind !== 'checkboxes'" [checked]="v?.includes(o.value)" (change)="emit(many(v, '' + o.value))" />{{ o.label }}</label>
          }
        </div>
      }
      @case ('checkbox') { <input type="checkbox" [id]="for()" [checked]="!!v" #c (change)="emit(c.checked); done.emit()" /> }
      @case ('long') { <textarea #t [id]="for()" rows="3" [value]="v ?? ''" [class.invalid]="invalid()" (input)="emit(t.value || null)"></textarea> }
      @case ('rich') { <app-editor [value]="v" [label]="f.label" [hint]="t('editor.hint', 'Write, or type / to insert')" [invalid]="invalid()" (changed)="emit(blank($event) ? null : $event)" /> }
      @case ('date') { <app-day [for]="for()" [value]="v" [ends]="ending.test(f.name)" [invalid]="invalid()" (changed)="emit($event)" (done)="done.emit()" /> }
      @case ('datetime') { <input #dt type="datetime-local" [id]="for()" [typed]="v ? local(v) : ''" [class.invalid]="invalid()" (input)="emit(dt.value ? utc(dt.value) : null)" (change)="picked()" (keydown)="key($event)" (pointerdown)="pointed()" /> }
      @case ('rating') { <app-rating [may]="true" [label]="f.label" [value]="v" (changed)="emit($event); done.emit()" /> }
      @case ('slider') { <app-slider [may]="true" [for]="for()" [label]="f.label" [value]="v" (changed)="emit($event)" /> }
      @case ('number') {
        <input #n [id]="for()" inputmode="decimal" autocomplete="off" [typed]="v == null ? '' : typeof v !== 'number' ? v : written(kind() === 'currency' ? api.fromMinor(v) : v)" [class.invalid]="invalid()" [attr.aria-invalid]="invalid() || null"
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
  protected readonly ending = ending;
  readonly object = input.required<string>();
  readonly field = input.required<Field>();
  readonly rec = input.required<Rec>();
  readonly for = input('');
  readonly invalid = input(false);
  readonly makes = input(false);
  readonly among = input<{ id: number; name: string }[]>();
  readonly changed = output<Rec>();
  readonly done = output();
  readonly make = output<string>();
  protected readonly api = inject(Api);
  protected readonly t = t;
  protected readonly blank = blank;
  protected readonly local = toLocal;
  protected readonly utc = toUTC;
  protected readonly written = written;
  protected readonly kind = computed(() => this.api.kind(this.field()));

  protected readonly control = computed(() => {
    const k = this.field().type === 'rollup' ? this.kind() : this.field().type;
    return scale(this.field()) ?? ({ lookup: 'lookup', multi_lookup: 'several', duration: 'duration', picklist: this.field().kind === 'radio' ? 'one' : 'select', stage: 'select', multi_picklist: 'many', checkbox: 'checkbox', long_text: 'long', rich_text: 'rich', date: 'date', datetime: 'datetime', number: 'number', percent: 'number', currency: 'number', decimal: 'number' } as Record<string, string>)[k] ?? 'text';
  });

  protected readonly options = computed(() => {
    const f = this.field();
    if (f.type === 'stage') return (this.api.pipeline(this.object())?.stages ?? []).filter(s => s.is_active || s.id === this.rec()[f.name]).map(s => ({ value: s.id as number | string, label: s.name }));
    const by = f.controlling_field ? this.rec()[f.controlling_field] : undefined;
    return (f.values ?? []).filter(v => (v.is_active || v.value === this.rec()[f.name]) && (!f.controlling_field || !v.when?.length || v.when.includes(by))).map(v => ({ value: v.value as number | string, label: v.label }));
  });

  protected keyed = false;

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

  protected several(all: { id: number; name: string | null }[]) {
    const name = this.field().name;
    this.changed.emit({ [name]: all.length ? all.map(r => r.id) : null, [name + '.name']: all.map(r => r.name) });
  }

  protected emit(value: unknown) {
    this.changed.emit({ [this.field().name]: value });
  }

  protected number(text: string) {
    const n = numberIn(text);
    return text.trim() === '' ? null : Number.isNaN(n) ? text : this.kind() === 'currency' ? this.api.toMinor(n) : n;
  }

  protected many(held: string[] | null, value: string) {
    const all = held ?? [];
    return all.includes(value) ? all.filter(v => v !== value) : [...all, value];
  }
}
