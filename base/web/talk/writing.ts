import { Component, Directive, ElementRef, afterNextRender, computed, effect, inject, input, resource, signal, viewChild } from '@angular/core';
import { refusal } from '../api';
import { Editor } from '../editor/editor';
import { press } from '../chord';
import { t } from '../i18n';
import { Glyph, Key } from '../marks/marks';
import { Pop } from '../marks/pop';
import { RecordApi } from '../record/api';
import type { RecordKind } from '../record/kind';

@Component({
  selector: 'app-writing-kinds',
  imports: [Glyph],
  host: { class: 'seg cmpf-k', role: 'radiogroup', '[attr.aria-label]': "t('composer.kinds', 'What to write')" },
  template: `
    @let on = kind().page.writing;
    <button type="button" role="radio" [class.on]="on() === 'note'" [attr.aria-checked]="on() === 'note'" [attr.aria-label]="kind().talk.words().write" (click)="on.set('note')"><app-i m="note" [s]="18" /><span>{{ kind().talk.words().one }}</span></button>
    @for (k of kind().talk.writes(); track k.key) {<button type="button" role="radio" [class.on]="on() === k.key" [attr.aria-checked]="on() === k.key" [attr.aria-label]="k.act" (click)="on.set(k.key)"><app-i [m]="k.glyph" [s]="18" /><span>{{ k.word }}</span></button>}
  `,
})
export class WritingKinds {
  readonly kind = input.required<RecordKind>();
  protected readonly t = t;
}

@Directive({ selector: '[appDrop]', host: { '[class.over]': 'over()', '(dragover)': 'drag($event)', '(dragleave)': 'over.set(false)', '(drop)': 'dropped($event)' } })
export class Drop {
  readonly appDrop = input.required<RecordKind>();
  protected readonly over = signal(false);
  protected drag(e: DragEvent) {
    if (![...(e.dataTransfer?.items ?? [])].some(i => i.kind === 'file')) return;
    e.preventDefault();
    this.over.set(true);
  }
  protected dropped(e: DragEvent) {
    this.over.set(false);
    if (e.defaultPrevented) return;
    e.preventDefault();
    this.appDrop().talk.attach(e.dataTransfer?.files ?? null);
  }
}

@Component({
  selector: 'app-writing',
  imports: [Drop, Glyph, Key, WritingKinds],
  host: { style: 'display:contents' },
  template: `
    <form class="cmpf" [appDrop]="kind()" [attr.aria-label]="label()" (submit)="$event.preventDefault(); go()" (keydown.meta.enter)="go()" (keydown.control.enter)="go()" (keydown.escape)="$event.stopPropagation(); close()">
      @if (sheet()) {<app-writing-kinds [kind]="kind()" />}
      @if (errors()['']; as e) {<p class="form-error" role="alert"><app-i m="late" [s]="18" />{{ e }}</p>}
      <ng-content />
      <div class="cmpf-f">
        <button type="button" class="btn quiet sm" (click)="close()">{{ t('common.cancel', 'Cancel') }}</button>
        <ng-content select="[beside]" />
        @if (attach()) {<button type="button" class="btn quiet sm icon" [attr.aria-label]="t('composer.attach', 'Attach a file')" [title]="t('composer.attach', 'Attach a file')" (click)="pick.click()"><app-i m="attach" [s]="18" /></button>}
        <span class="grow"></span>
        <button class="btn primary" [disabled]="busy()">{{ label() }}<app-key>{{ press('↵') }}</app-key></button>
      </div>
      <input type="file" hidden multiple #pick [attr.aria-label]="t('composer.files', 'Files to attach')" (change)="kind().talk.attach(pick.files); pick.value = ''" />
    </form>
  `,
})
export class WritingForm {
  readonly kind = input.required<RecordKind>();
  readonly label = input.required<string>();
  readonly send = input.required<() => Promise<Record<string, string> | void>>();
  readonly sheet = input(false);
  readonly attach = input(false);
  readonly errors = signal<Record<string, string>>({});
  protected readonly busy = signal(false);
  protected readonly t = t;
  protected readonly press = press;

  constructor() {
    const host = inject<ElementRef<HTMLElement>>(ElementRef);
    afterNextRender(() => host.nativeElement.querySelector<HTMLElement>('[data-first]')?.focus());
  }
  protected close() { this.kind().page.writing.set(''); }

  protected async go() {
    if (this.busy()) return;
    this.busy.set(true);
    this.errors.set({});
    try {
      const wrong = await this.send()();
      if (wrong) return this.errors.set(wrong);
      this.close();
      this.kind().page.wrote();
    } catch (e) {
      const errors: Record<string, string> = {};
      for (const line of refusal(e).lines) {
        const key = ['body', 'mentions', 'subject'].includes(line.field) ? line.field : '';
        errors[key] = errors[key] ? `${errors[key]} ${line.text}` : line.text;
      }
      this.errors.set(errors);
    } finally {
      this.busy.set(false);
    }
  }
}

@Component({
  selector: 'app-note-box',
  imports: [Editor, Glyph, Pop],
  host: { style: 'display:contents' },
  template: `
    <app-editor [value]="talk().body()" [label]="label()" [hint]="hint()" [around]="around()" [first]="true" [invalid]="!!error()" (changed)="talk().typed($event)">
      @if (kept().length || talk().beyond().length) {<button type="button" class="chip nb-who" #who [class.kept]="talk().audience()" aria-haspopup="menu" (click)="pop.toggle(who)"><app-i [m]="talk().audience() ? 'internal' : talk().passes() ? 'out' : 'everyone'" [s]="14" />{{ talk().audience() ? t('composer.only', 'Only {name}', { name: talk().audience()!.name }) : talk().passes() ? talk().passes()!.word : t('composer.anyone', 'Everyone who sees this') }}<app-i m="opens" [s]="12" [b]="true" /></button>}
    </app-editor>
    <app-pop #pop role="menu" align="right" [label]="t('composer.who_reads', 'Who may read it')">
      <button type="button" role="menuitem" [class.on]="!talk().audience() && !talk().passes()" (click)="talk().keepTo()"><app-i m="everyone" [s]="18" />{{ t('composer.anyone', 'Everyone who sees this') }}</button>
      @for (b of talk().beyond(); track b.app) {<button type="button" role="menuitem" [class.on]="talk().passes()?.app === b.app" (click)="talk().keepTo(undefined, b)"><app-i m="out" [s]="18" />{{ b.word }}</button>}
      @if (kept().length) {<hr />}
      @for (a of kept(); track a.key) {<button type="button" role="menuitem" [class.on]="talk().audience()?.key === a.key" (click)="talk().keepTo(a)"><app-i m="internal" [s]="18" />{{ a.name }}</button>}
    </app-pop>
    @if (error()) {<p class="field-error" role="alert"><app-i m="late" [s]="14" [b]="true" />{{ error() }}</p>}
  `,
})
export class NoteBox {
  readonly kind = input.required<RecordKind>();
  readonly label = input.required<string>();
  readonly hint = input.required<string>();
  readonly error = input<string>();
  private readonly records = inject(RecordApi);
  private readonly editor = viewChild.required(Editor);
  protected readonly t = t;
  protected readonly talk = computed(() => this.kind().talk);
  private readonly on = computed(() => ({ object: this.kind().page.object(), id: this.kind().page.rec()!['id'] as number }));
  protected readonly around = computed(() => this.records.around(this.on().object, this.on().id, this.talk().audience()?.key));
  protected readonly audiences = resource({ params: () => this.on(), loader: ({ params }) => this.records.audiences(params.object, params.id) });
  protected readonly kept = computed(() => (this.audiences.hasValue() ? this.audiences.value() : []));

  constructor() {
    effect(onCleanup => {
      const talk = this.talk(), editor = this.editor();
      talk.putting = files => editor.put(files);
      onCleanup(() => (talk.putting = undefined));
    });
  }
}
