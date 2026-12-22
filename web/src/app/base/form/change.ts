import { Component, DestroyRef, ElementRef, ViewEncapsulation, afterNextRender, computed, effect, inject, input, output, signal, untracked } from '@angular/core';
import { Toasts } from '../../ui';
import { Api, Field, Rec, refusal } from '../api';
import { when } from '../format';
import { t } from '../i18n';
import { ValueOf } from '../list/value';
import { Face, Glyph } from '../marks/marks';
import { InputOf } from './input';

@Component({
  selector: 'app-change',
  styleUrl: './change.css',
  encapsulation: ViewEncapsulation.None,
  imports: [Face, Glyph, InputOf, ValueOf],
  host: { class: 'fe', '(keydown.escape)': '$event.stopPropagation(); field().type === "multi_lookup" ? save() : leave()', '(focusout)': 'left($event)' },
  template: `
    @if (saving()) {
      <app-value [object]="object()" [field]="field()" [rec]="draft()" [long]="true" />
    } @else {
      <app-input [object]="object()" [field]="field()" [rec]="draft()" [for]="for()" [among]="among()" [invalid]="!!error()" (changed)="typed($event)" (done)="save()" />
      @if (theirs(); as r) {
        <div class="fe-c" role="alert" [title]="error()">
          <span class="sr-only">{{ error() }}</span>
          <dl class="fe-v">
            <dt>{{ t('about.yours', 'Yours') }}</dt><dd>@if (has(draft())) {<app-value [object]="object()" [field]="field()" [rec]="draft()" [long]="true" [plain]="true" />} @else {{{ t('timeline.empty', 'empty') }}}</dd>
            <dt>{{ t('about.theirs', 'Theirs') }}</dt><dd><b>@if (has(r)) {<app-value [object]="object()" [field]="field()" [rec]="r" [long]="true" [plain]="true" />} @else {{{ t('timeline.empty', 'empty') }}}</b>@if (r['updated_by.name']; as who) {<span class="meta"><app-face [name]="who" size="sm" />{{ who }} · {{ when(r['updated_at']) }}</span>}</dd>
          </dl>
          <span class="fe-b"><button type="button" class="btn sm primary" [attr.aria-label]="theirWord()" (click)="leave()">{{ t('about.use_theirs', 'Use theirs') }}</button><button type="button" class="btn sm" (click)="save()">{{ t('about.keep_mine', 'Keep mine') }}</button></span>
        </div>
      } @else if (error()) {<p class="field-error" role="alert"><app-i m="late" [s]="14" [b]="true" />{{ error() }}</p>}
    }
  `,
})
export class Change {
  readonly object = input.required<string>();
  readonly rec = input.required<Rec>();
  readonly field = input.required<Field>();
  readonly for = input('');
  readonly among = input<{ id: number; name: string }[]>();
  readonly saved = output<Rec>();
  readonly closed = output();
  readonly asking = output<boolean>();
  private readonly api = inject(Api);
  private readonly toasts = inject(Toasts);
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef);
  protected readonly t = t;
  protected readonly when = when;
  protected readonly draft = signal<Rec>({});
  protected readonly theirs = signal<Rec | undefined>(undefined);
  protected readonly error = signal('');
  protected readonly saving = signal(false);
  private was: Rec = {};
  private gone = false;
  protected readonly theirWord = computed(() => {
    const f = this.field(), v = this.theirs()?.[f.name];
    return !f.values && f.type !== 'lookup' && (typeof v === 'string' || typeof v === 'number') && String(v).length <= 24 ? t('about.use', 'Use {value}', { value: String(v) }) : t('about.use_theirs', 'Use theirs');
  });

  constructor() {
    effect(() => { this.field(); untracked(() => { this.was = this.rec(); this.draft.set({ ...this.was }); }); });
    effect(() => this.asking.emit(!!this.theirs()));
    inject(DestroyRef).onDestroy(() => { this.gone = true; });
    afterNextRender(() => this.focus());
  }

  private focus() {
    const el = this.host.nativeElement.querySelector<HTMLInputElement>(':is(input, select, textarea, [contenteditable])');
    el?.focus();
    if (el?.select && !['checkbox', 'date', 'datetime-local', 'radio'].includes(el.type)) el.select();
  }

  protected has(r: Rec) { const v = r[this.field().name]; return v != null && v !== '' && !(Array.isArray(v) && !v.length); }
  protected typed(change: Rec) { this.draft.update(d => ({ ...d, ...change })); }

  protected left(e: FocusEvent) {
    const to = e.relatedTarget as HTMLElement | null;
    if (!this.host.nativeElement.contains(to) && !to?.closest('.cpop') && !this.host.nativeElement.querySelector('.day [aria-invalid]')) this.save();
  }

  protected async save() {
    if (this.saving() || this.gone) return;
    const { name } = this.field(), was = this.theirs() ?? this.was, now = this.draft();
    if (JSON.stringify(now[name] ?? null) === JSON.stringify(was[name] ?? null)) return this.closed.emit();
    this.saving.set(true);
    try {
      this.saved.emit(await this.api.change(this.object(), was['id'], { [name]: now[name] ?? null }, { [name]: was[name] ?? null }));
      this.closed.emit();
    } catch (e) {
      const told = refusal(e), said = told.lines.map(l => l.text).join(' ');
      if (this.gone) return void this.toasts.show(said);
      if (told.status === 409) {
        const fresh = await this.api.get(this.object(), was['id']);
        this.theirs.set(fresh);
        this.saved.emit(fresh);
      }
      this.error.set(said);
      this.saving.set(false);
      setTimeout(() => this.focus());
    }
  }

  protected leave() {
    this.gone = true;
    this.closed.emit();
  }
}
