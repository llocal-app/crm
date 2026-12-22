import { Component, ElementRef, computed, inject, input, output, signal, viewChild } from '@angular/core';
import { Api, Rec, refusal } from '../api';
import { t } from '../i18n';
import { Glyph } from '../marks/marks';
import { Shell } from '../shell/shell';

@Component({
  selector: 'app-make',
  imports: [Glyph],
  host: { class: 'mk' },
  template: `
    @let o = target();
    @if (o) {
      @if (typing()) {
        <app-i m="add" [s]="14" [b]="true" />
        <input #box class="mk-in" autocomplete="off" [attr.aria-label]="t('make.name', 'Name of the new {object, lower}', { object: o.label })" [placeholder]="t('make.what', 'What is it called?')" [attr.aria-invalid]="wrong() ? true : null" [disabled]="busy()"
          (keydown.enter)="$event.preventDefault(); add(box.value)" (keydown.escape)="$event.stopPropagation(); stop()" (keydown)="$event.stopPropagation()" (blur)="!box.value.trim() && stop()" />
        @if (wrong()) {<span class="field-error" role="alert">{{ wrong() }}</span>} @else {<span class="meta hide-phone">{{ t('make.enter', 'Enter adds it') }}</span>}
      } @else {
        <button type="button" [class.sm]="small()" [attr.aria-label]="t('list.new_one', 'New {object, lower}', { object: o.label })" (click)="start()"><app-i m="add" [s]="14" [b]="true" />@if (!small()) {{{ t('list.new_one', 'New {object, lower}', { object: o.label }) }}}</button>
      }
    }
  `,
})
export class Make {
  readonly object = input.required<string>();
  readonly preset = input<Rec>({});
  readonly small = input(false);
  readonly made = output<Rec>();
  protected readonly t = t;
  private readonly api = inject(Api);
  private readonly shell = inject(Shell);
  private readonly box = viewChild<ElementRef<HTMLInputElement>>('box');
  protected readonly typing = signal(false);
  protected readonly busy = signal(false);
  protected readonly wrong = signal('');
  protected readonly target = computed(() => { const o = this.api.object(this.object()); return o?.may.create ? o : undefined; });
  private readonly name = computed(() => this.target()!.fields.find(f => f.is_name));

  start() {
    const o = this.target()!, name = this.name();
    const asks = !name || name.type !== 'text' || o.fields.some(f => f.is_required && f !== name && !f.default_value && !f.values?.some(v => v.is_default) && f.type !== 'stage' && this.preset()[f.name] == null && this.api.editable(o, f));
    if (asks) return this.shell.new(o.name, this.preset(), true);
    this.typing.set(true);
    setTimeout(() => this.box()?.nativeElement.focus());
  }
  protected stop() { this.typing.set(false); this.wrong.set(''); }
  protected async add(typed: string) {
    if (!typed.trim() || this.busy()) return;
    this.busy.set(true);
    this.wrong.set('');
    try {
      const values = Object.fromEntries(Object.entries(this.preset()).filter(([k]) => !k.includes('.')));
      this.made.emit(await this.api.create(this.object(), { ...values, [this.name()!.name]: typed.trim() }));
      if (this.box()) this.box()!.nativeElement.value = '';
    } catch (e) {
      this.wrong.set(refusal(e).lines.map(l => l.text).join(' '));
    } finally {
      this.busy.set(false);
      setTimeout(() => this.box()?.nativeElement.focus());
    }
  }
}
