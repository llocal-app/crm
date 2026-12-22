import { Component, computed, effect, inject, input, output, signal, untracked } from '@angular/core';
import { Api, Field, Need, Rec, Stage } from '../base/api';
import { t } from '../base/i18n';
import { lower, today, when } from '../base/format';
import { InputOf } from '../base/form/input';
import { Glyph } from '../base/marks/marks';

export interface Closed { stage?: Stage; values: Rec; note: string }

/**
 * How a record ends, from the last step of its path: Won or Lost, and Lost asks why and to
 * whom and takes a note; a lead is only ever ended Unqualified here, so it is asked its
 * reason and nothing is drawn as a choice. What the server still needs is said under the
 * field it is about.
 *
 *   <crm-closing object="opportunity" [rec]="rec" [options]="closers" [asked]="needs" (closed)="close($event)" (cancel)="pop.close()" />
 */
@Component({
  selector: 'crm-closing',
  imports: [Glyph, InputOf],
  template: `
    <form class="clf" [attr.aria-label]="options().length ? 'Close this record' : 'Mark this lead unqualified'" (submit)="$event.preventDefault(); done()">
      <b class="clf-t">@if (options().length) {Close {{ name() }}} @else {Mark {{ name().split(' ')[0] }} unqualified}</b>
      @if (options().length > 1) {
        <div class="cv-opts" role="radiogroup" aria-label="How it ended">
          @for (c of options(); track c.id) {
            <label class="cv-opt" [class.on]="how()?.id === c.id"><input type="radio" class="sr-only" name="as" [checked]="how()?.id === c.id" (change)="how.set(c)" /><span class="radio" [class.on]="how()?.id === c.id"></span><b>{{ word(c) }}</b></label>
          }
        </div>
      }
      @for (f of asks(); track f.name) {
        <div class="field">
          <label [for]="'cl-' + f.name">{{ f.name.endsWith('reason') ? 'Reason' : f.label }}</label>
          @if (f.type === 'picklist') {
            <select [id]="'cl-' + f.name" #s [class.invalid]="!!said()[f.name]" (change)="set(f, s.value)">
              <option value="" disabled hidden [selected]="!held()[f.name]">Pick a reason</option>
              @for (v of f.values; track v.value) {@if (v.is_active) {<option [value]="v.value" [selected]="held()[f.name] === v.value">{{ v.label }}</option>}}
            </select>
          } @else {
            <crm-input [object]="object()" [field]="f" [rec]="held()" [for]="'cl-' + f.name" [invalid]="!!said()[f.name]" (changed)="held.set(merge($event))" />
          }
          @if (said()[f.name]; as e) {<p class="field-error" role="alert"><crm-i m="late" [s]="14" [b]="true" />{{ e }}</p>}
          @else if (f.name === 'close_date' && rec()['close_date'] && rec()['close_date'] !== held()['close_date']) {<p class="meta">{{ held()['close_date'] === today ? t('closing.today', 'Set to today, the day it closed. It said {day}.', { day: when(rec()['close_date']) }) : t('closing.was', 'It said {day}.', { day: when(rec()['close_date']) }) }}</p>}
        </div>
      }
      @if (asks().length) {<div class="field"><input aria-label="A note" placeholder="Add a note" [value]="note()" #n (input)="note.set(n.value)" /></div>}
      @if (said()['']; as e) {<p class="form-error" role="alert"><crm-i m="late" [s]="18" />{{ e }}</p>}
      <div class="pop-f"><button type="button" class="btn quiet sm" (click)="cancel.emit()">Cancel</button><button class="btn primary sm" [disabled]="!ready()">{{ confirm() }}</button></div>
    </form>
  `,
})
export class Closing {
  readonly object = input.required<string>();
  readonly rec = input.required<Rec>();
  /** The stages it can end in: won and lost. None for a lead, which ends unqualified. */
  readonly options = input<Stage[]>([]);
  /** What each ending asks for, as the path says it ahead of the move, by the stage's id. */
  readonly asked = input<Record<number, Need[]>>({});
  /** What a refused close still needs, each sentence with its field. */
  readonly refused = input<Need[]>([]);
  readonly closed = output<Closed>();
  readonly cancel = output();
  private readonly api = inject(Api);

  protected readonly how = signal<Stage | undefined>(undefined);
  protected readonly held = signal<Rec>({});
  protected readonly note = signal('');
  private readonly id = computed(() => this.rec()['id'] as number);
  private readonly ends = computed(() => this.options().map(o => o.id).join());
  protected readonly name = computed(() => String(this.rec()[this.api.object(this.object())?.name_field ?? 'name'] ?? ''));
  /** The fields this ending asks for: a lost deal's reason and to whom, a lead's reason. */
  protected readonly asks = computed<Field[]>(() => {
    const o = this.api.object(this.object())!, as = this.how(), field = (n?: string) => o.fields.filter(f => f.name === n && this.api.editable(o, f, this.rec()));
    if (!this.options().length) return field('unqualified_reason');
    if (!as) return [];
    const needs = this.asked()[as.id] ?? (as.category === 'lost' ? [{ field: 'closed_reason' } as Need] : []);
    // A deal closes today: its close date says so, and can be changed here.
    return [...new Set([...[...needs, ...this.refused()].flatMap(n => field(n.field)), ...field('close_date')])];
  });
  private readonly must = computed(() => (this.options().length ? (this.asked()[this.how()?.id ?? 0] ?? []).filter(n => n.is_blocking).map(n => n.field) : ['unqualified_reason']));
  protected readonly ready = computed(() => (!this.options().length || !!this.how()) && this.asks().every(f => !this.must().includes(f.name) || (this.held()[f.name] != null && this.held()[f.name] !== '')));
  protected readonly said = computed(() => {
    const names = this.asks().map(f => f.name), out: Record<string, string> = {};
    for (const n of this.refused()) {
      const key = n.field && names.includes(n.field) ? n.field : '';
      if (this.held()[key] == null || !key) out[key] = out[key] ? `${out[key]} ${n.text}` : n.text;
    }
    return out;
  });
  protected readonly confirm = computed(() => (!this.options().length ? 'Mark unqualified' : this.how() ? `Close as ${lower(this.word(this.how()!))}` : 'Close'));

  constructor() {
    // Each record starts the choice afresh, and nothing is chosen for the person: Won or Lost is theirs to press.
    // The same stages read again (the catalog was) keep what was chosen.
    effect(() => {
      this.ends(); this.id();
      untracked(() => { const options = this.options(); this.how.set(options.length === 1 ? options[0] : undefined); this.held.set({}); this.note.set(''); });
    });
    effect(() => {
      if (this.how() && this.api.object(this.object())?.fields.some(f => f.name === 'close_date')) untracked(() => this.held.update(h => (h['close_date'] ? h : { ...h, close_date: today() })));
    });
    effect(() => {
      const options = this.options(), how = untracked(this.how);
      if (how) untracked(() => this.how.set(options.find(o => o.id === how.id)));
    });
  }

  protected readonly t = t;
  protected readonly when = when;
  protected get today() { return today(); }

  protected word(c: Stage) { return c.category === 'won' ? 'Won' : c.category === 'lost' ? 'Lost' : c.name; }
  protected set(f: Field, value: string) { this.held.update(h => ({ ...h, [f.name]: value || null })); }
  protected merge(change: Rec) { return { ...this.held(), ...change }; }

  protected done() {
    if (!this.ready()) return;
    const values: Rec = {};
    for (const f of this.asks()) if (this.held()[f.name] != null && this.held()[f.name] !== '') values[f.name] = this.held()[f.name];
    this.closed.emit({ stage: this.how(), values, note: this.note().trim() });
  }
}
