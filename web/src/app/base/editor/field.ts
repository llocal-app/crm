import { Component, ViewEncapsulation, computed, effect, inject, input, output, signal, untracked } from '@angular/core';
import { Toasts } from '../../ui';
import { Api, Field, Rec, refusal } from '../api';
import { when } from '../format';
import { t } from '../i18n';
import { Add, Face, Glyph } from '../marks/marks';
import { RecordApi } from '../record/api';
import { Doc, blank } from './doc';
import { Draft, draft, draftOf, drafted, undraft } from './draft';
import { Editor } from './editor';
import { Read } from './read';

@Component({
  selector: 'app-rich-field',
  styleUrl: './field.css',
  encapsulation: ViewEncapsulation.None,
  imports: [Add, Editor, Face, Glyph, Read],
  host: { class: 'rf' },
  template: `
    @if (editing(); as e) {
      <form [attr.aria-label]="field().label" (submit)="$event.preventDefault(); save()" (keydown.meta.enter)="save()" (keydown.control.enter)="save()" (keydown.escape)="$event.stopPropagation(); leave()">
        @if (theirs(); as r) {
          <div class="rf-theirs" role="alert">
            <p>{{ t('editor.theirs', 'Someone changed this while you were writing. It says now:') }}</p>
            <div class="rf-v">@if (r[field().name]; as doc) {<app-read [doc]="doc" [fold]="160" />} @else {<span class="meta">{{ t('timeline.empty', 'empty') }}</span>}</div>
            @if (r['updated_by.name']; as who) {<span class="meta rf-by"><app-face [name]="who" size="sm" />{{ who }} · {{ when(r['updated_at']) }}</span>}
            <button type="button" class="btn sm" (click)="useTheirs()">{{ t('about.use_theirs', 'Use theirs') }}</button>
          </div>
        }
        <app-editor [value]="e.doc" [label]="field().label" [hint]="hint() || t('editor.hint', 'Write, or type / to insert')" [around]="around()" [first]="true" [invalid]="!!error()" (changed)="typed($event)" />
        @if (error() && !theirs()) {<p class="field-error" role="alert"><app-i m="late" [s]="14" [b]="true" />{{ error() }}</p>}
        <div class="rf-f"><button class="btn primary" [disabled]="busy()">{{ theirs() ? t('about.keep_mine', 'Keep mine') : t('common.save', 'Save') }}</button><button type="button" class="btn quiet" (click)="cancel()">{{ t('common.cancel', 'Cancel') }}</button></div>
      </form>
    } @else {
      @if (value(); as doc) {
        <div class="rf-r" [class.can]="may()" (click)="pressed($event)"><app-read [doc]="doc" [may]="may()" [fold]="fold()" (ticked)="put($event, doc)" />@if (may()) {<button type="button" class="pen" [attr.aria-label]="t('table.edit', 'Edit {field, lower}', { field: field().label })" (click)="edit()"><app-i m="edit" [s]="12" [b]="true" /></button>}</div>
      } @else if (may() && !kept()) {
        <button type="button" class="addb" (click)="edit()"><app-add>{{ field().label }}</app-add></button>
      }
      @if (kept()) {
        <p class="rf-draft"><app-i m="edit" [s]="14" />{{ t('editor.draft', 'A draft is not saved yet') }}<button type="button" (click)="edit()">{{ t('editor.go_on', 'Go on') }}</button><button type="button" (click)="cancel()">{{ t('editor.throw_away', 'Throw it away') }}</button></p>
      }
    }
  `,
})
export class RichField {
  readonly object = input.required<string>();
  readonly rec = input.required<Rec>();
  readonly field = input.required<Field>();
  readonly may = input(false);
  readonly hint = input('');
  readonly fold = input(0);
  readonly open = input(false);
  readonly saved = output<Rec>();
  readonly closed = output();
  private readonly api = inject(Api);
  private readonly records = inject(RecordApi);
  private readonly toasts = inject(Toasts);
  protected readonly t = t;
  protected readonly when = when;

  private readonly id = computed(() => this.rec()['id'] as number);
  private readonly key = computed(() => draftOf(this.api, this.object(), this.id(), this.field().name));
  protected readonly around = computed(() => this.records.around(this.object(), this.id()));
  protected readonly value = computed(() => this.rec()[this.field().name] as Doc | null);
  protected readonly editing = signal<Draft | undefined>(undefined);
  protected readonly kept = signal<Draft | undefined>(undefined);
  protected readonly theirs = signal<Rec | undefined>(undefined);
  protected readonly error = signal('');
  protected readonly busy = signal(false);
  private now?: Doc;

  constructor() {
    effect(() => {
      const kept = drafted(this.key());
      untracked(() => { this.shut(); this.kept.set(kept); });
    });
    effect(() => { if (this.open()) untracked(() => this.editing() || this.edit()); });
  }

  edit() {
    const kept = this.kept() ?? { doc: this.value()!, was: this.value() };
    this.now = kept.doc;
    this.editing.set(kept);
  }

  protected pressed(e: MouseEvent) {
    if (this.may() && !(e.target as HTMLElement).closest('[href], button, summary, video') && getSelection()?.isCollapsed) this.edit();
  }

  protected typed(doc: Doc) {
    this.now = doc;
    draft(this.key(), { doc, was: this.editing()!.was });
  }

  protected leave() {
    this.kept.set(drafted(this.key()));
    this.shut();
  }

  protected cancel() {
    const kept = drafted(this.key());
    undraft(this.key());
    this.kept.set(undefined);
    this.shut();
    if (kept) this.toasts.show(t('editor.thrown_away', 'Threw away the draft'), { undo: () => { draft(this.key(), kept); this.kept.set(kept); } });
  }

  private shut() { if (this.editing()) this.closed.emit(); this.editing.set(undefined); this.theirs.set(undefined); this.error.set(''); }

  protected useTheirs() {
    undraft(this.key());
    this.kept.set(undefined);
    this.saved.emit(this.theirs()!);
    this.shut();
  }

  protected async save() {
    if (this.busy()) return;
    this.busy.set(true);
    const was = this.theirs() ? (this.theirs()![this.field().name] as Doc | null) : this.editing()!.was;
    try {
      if (await this.put(blank(this.now) ? null : this.now!, was)) { undraft(this.key()); this.kept.set(undefined); this.shut(); }
    } finally { this.busy.set(false); }
  }

  protected async put(doc: Doc | null, was: Doc | null | undefined) {
    const name = this.field().name;
    if (JSON.stringify(doc) === JSON.stringify(was ?? null)) return true;
    try {
      this.saved.emit(await this.api.change(this.object(), this.id(), { [name]: doc }, { [name]: was ?? null }));
      return true;
    } catch (e) {
      const told = refusal(e), text = told.lines.map(l => l.text).join(' ');
      if (!this.editing()) this.toasts.show(text);
      if (told.status === 409) {
        const fresh = await this.api.get(this.object(), this.id());
        if (this.editing()) this.theirs.set(fresh); else this.saved.emit(fresh);
      }
      this.error.set(text);
      return false;
    }
  }
}
