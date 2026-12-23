import { NgComponentOutlet } from '@angular/common';
import { Component, computed, inject, input } from '@angular/core';
import { Api } from '../api';
import { fromText, plain } from '../editor/doc';
import { t } from '../i18n';
import { Face, Glyph } from '../marks/marks';
import { RecordApi } from '../record/api';
import type { RecordKind } from '../record/kind';
import { Drop, NoteBox, WritingForm } from './writing';

@Component({
  selector: 'app-composer',
  imports: [Drop, Face, Glyph, NgComponentOutlet, NoteBox, WritingForm],
  template: `
    @let on = kind().page.writing;
    @if (!on()) {
      <div class="cmp" [appDrop]="kind()">
        @if (kind().talk.faces) {<app-face [name]="api.me()?.name ?? ''" size="sm" />}
        <input #stub class="cmp-in" [readonly]="!!drafted()" [value]="drafted()" [placeholder]="words().write" [attr.aria-label]="words().write" (focus)="on.set('note')" (input)="kind().talk.typed(fromText(stub.value))" />
        <button type="button" class="kd" [attr.aria-label]="t('composer.attach', 'Attach a file')" [title]="t('composer.attach', 'Attach a file')" (click)="pick.click()"><app-i m="attach" [s]="18" /></button>
        @for (k of kind().talk.writes(); track k.key) {<button type="button" class="kd worded" [attr.aria-label]="k.act" [title]="k.act" (click)="on.set(k.key)"><app-i [m]="k.glyph" [s]="18" /><span>{{ k.word }}</span></button>}
      </div>
      <input type="file" hidden multiple #pick [attr.aria-label]="t('composer.files', 'Files to attach')" (change)="kind().talk.attach(pick.files); pick.value = ''" />
    } @else if (part(); as part) {
      <ng-container *ngComponentOutlet="part; inputs: { kind: kind(), sheet: sheet() }" />
    } @else {
      <app-writing #w [kind]="kind()" [sheet]="sheet()" [label]="words().add" [attach]="true" [send]="send">
        <app-note-box [kind]="kind()" [label]="words().one" [hint]="words().hint" [error]="w.errors()['body'] || w.errors()['mentions']" />
      </app-writing>
    }
  `,
})
export class Composer {
  readonly kind = input.required<RecordKind>();
  readonly sheet = input(false);
  protected readonly api = inject(Api);
  private readonly records = inject(RecordApi);
  protected readonly t = t;
  protected readonly fromText = fromText;
  protected readonly words = computed(() => this.kind().talk.words());
  protected readonly part = computed(() => this.kind().talk.writes().find(k => k.key === this.kind().page.writing())?.part);
  protected readonly drafted = computed(() => { const doc = this.kind().talk.body(); return doc ? plain(doc) : ''; });
  protected readonly send = async () => {
    const { talk, page } = this.kind();
    await this.records.log(page.object(), page.rec()!['id'], { kind: 'note', ...talk.said() });
    talk.clear();
  };
}
