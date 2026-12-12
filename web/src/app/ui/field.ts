import { Component, ElementRef, afterNextRender, afterRenderEffect, computed, contentChild, inject, input, signal } from '@angular/core';
import { FormField, ValidationError } from '@angular/forms/signals';
import { ClockPipe, DayPipe, said } from './format';
import { Icon } from './icon';

let fields = 0;

/** The sentence for a field's first error: the validator's own message, or one for its kind. */
function sentence(e: ValidationError | undefined): string {
  if (!e) return '';
  if (e.message) return e.message;
  const limit = e as ValidationError & { maxLength?: number; minLength?: number; min?: number; max?: number };
  switch (e.kind) {
    case 'required': return 'Fill this in.';
    case 'maxLength': return `Keep it to ${limit.maxLength} characters or fewer.`;
    case 'minLength': return `Use at least ${limit.minLength} characters.`;
    case 'min': return `Enter ${limit.min} or more.`;
    case 'max': return `Enter ${limit.max} or less.`;
    case 'email': return 'Enter an email address, like name@example.com.';
    default: return 'Check this.';
  }
}

/**
 * A field: its label, one control (an input, select or textarea, or a ui-stepper or
 * ui-choices), a line of help, and, with [formField], its error once the person has left the
 * field or tried to save. A text box or text area that isn't required says "optional". A date
 * or a time shows as the app writes them ("Mon, Nov 30", "2:30 PM"), or "Pick a day".
 *
 *   <ui-field label="Title" help="What needs doing."><input [formField]="form.title" /></ui-field>
 */
@Component({
  selector: 'ui-field',
  imports: [Icon],
  host: { class: 'field' },
  template: `
    <label class="field-label" [id]="id + '-label'" [attr.for]="native() ? id : null">{{ label() }}@if (optional()) {<span class="optional">optional</span>}</label>
    <div class="field-control">
      <ng-content />
      @if (shown(); as text) {
        <span class="field-shown" [class.blank]="!value()" aria-hidden="true">{{ text }}</span>
      }
    </div>
    @if (error()) {
      <p class="field-error" [id]="id + '-note'"><ui-icon name="alert" />{{ error() }}</p>
    } @else if (help()) {
      <p class="field-help" [id]="id + '-note'">{{ help() }}</p>
    }
  `,
})
export class Field {
  readonly label = input.required<string>();
  readonly help = input('');
  private readonly control = contentChild(FormField);
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef);
  private readonly element = signal<HTMLElement | undefined>(undefined);
  protected readonly id = `field-${++fields}`;
  protected readonly native = computed(() => /^(INPUT|SELECT|TEXTAREA)$/.test(this.element()?.tagName ?? ''));
  private readonly type = computed(() => (this.element() as HTMLInputElement | undefined)?.type ?? '');
  protected readonly value = computed(() => this.control()?.state().value() as unknown);
  protected readonly optional = computed(() => {
    const state = this.control()?.state();
    return !!state && !state.required() && (/^(text|email|tel|url|number|date|time|textarea)$/.test(this.type()) || this.element()?.tagName === 'UI-UPLOAD');
  });
  protected readonly shown = computed(() => {
    if (!this.control() || (this.type() !== 'date' && this.type() !== 'time')) return '';
    const value = this.value() as string;
    if (this.type() === 'time') return value ? new ClockPipe().transform(value) : 'Pick a time';
    return value ? new DayPipe().transform(value) : 'Pick a day';
  });
  protected readonly error = computed(() => {
    const state = this.control()?.state();
    return state?.touched() ? sentence(state.errors()[0]) : '';
  });

  constructor() {
    afterNextRender(() => {
      const el = this.control()?.element ?? this.host.nativeElement.querySelector<HTMLElement>('.field-control > :first-child');
      if (!el) throw new Error(`ui-field "${this.label()}" holds no control: put an input, select or textarea in it.`);
      this.element.set(el);
    });
    afterRenderEffect(() => {
      const el = this.element();
      if (!el) return;
      el.id = this.id;
      if (!this.native()) el.setAttribute('aria-labelledby', this.id + '-label');
      el.setAttribute('aria-invalid', String(!!this.error()));
      if (this.error() || this.help()) el.setAttribute('aria-describedby', this.id + '-note');
      else el.removeAttribute('aria-describedby');
    });
  }
}

type Invalid = () => { errorSummary: () => readonly { fieldTree: () => { focusBoundControl(): void } }[] };

/**
 * A form's submission that saves. With a mistake in it, the person is put in the first field
 * to fix; when save throws, the form shows why, in the server's words (<p class="form-error">
 * under the fields), and stays open.
 *
 *   form(this.draft, schema, { submission: saving(() => this.api.addItem(this.draft())) })
 */
export function saving(save: () => Promise<unknown>) {
  return {
    action: async () => {
      try {
        await save();
        return undefined;
      } catch (e) {
        return { kind: 'server', message: said(e) };
      }
    },
    onInvalid: (form: Invalid) => form().errorSummary()[0]?.fieldTree().focusBoundControl(),
  };
}
