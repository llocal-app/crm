import { NgComponentOutlet } from '@angular/common';
import { Component, computed, inject, input } from '@angular/core';
import { plain } from '../editor/doc';
import { t } from '../i18n';
import { Glyph } from '../marks/marks';
import { RecordApi } from '../record/api';
import type { RecordKind } from '../record/kind';
import { Drop, NoteBox, WritingForm } from './writing';

@Component({
  selector: 'app-composer',
  imports: [Drop, Glyph, NgComponentOutlet, NoteBox, WritingForm],
  template: `
    @let on = kind().page.writing;
    @if (!on()) {
      <div class="cmp" [appDrop]="kind()">
        <input class="cmp-in" readonly [value]="drafted()" [placeholder]="t('composer.note', 'Write a note')" [attr.aria-label]="t('composer.note', 'Write a note')" (focus)="on.set('note')" />
        <button type="button" class="kd" [attr.aria-label]="t('composer.attach', 'Attach a file')" [title]="t('composer.attach', 'Attach a file')" (click)="pick.click()"><app-i m="attach" [s]="18" /></button>
        @for (k of kind().talk.writes(); track k.key) {<button type="button" class="kd worded" [attr.aria-label]="k.act" [title]="k.act" (click)="on.set(k.key)"><app-i [m]="k.glyph" [s]="18" /><span>{{ k.word }}</span></button>}
      </div>
      <input type="file" hidden multiple #pick [attr.aria-label]="t('composer.files', 'Files to attach')" (change)="kind().talk.attach(pick.files); pick.value = ''" />
    } @else if (part(); as part) {
      <ng-container *ngComponentOutlet="part; inputs: { kind: kind(), sheet: sheet() }" />
    } @else {
      <app-writing #w [kind]="kind()" [sheet]="sheet()" [label]="t('composer.add_note', 'Add note')" [attach]="true" [send]="send">
        <app-note-box [kind]="kind()" [label]="t('composer.k_note', 'Note')" [hint]="t('composer.note_hint', 'Write a note. @ names a colleague')" [error]="w.errors()['body'] || w.errors()['mentions']" />
      </app-writing>
    }
  `,
})
export class Composer {
  readonly kind = input.required<RecordKind>();
  readonly sheet = input(false);
  private readonly records = inject(RecordApi);
  protected readonly t = t;
  protected readonly part = computed(() => this.kind().talk.writes().find(k => k.key === this.kind().page.writing())?.part);
  protected readonly drafted = computed(() => { const doc = this.kind().talk.body(); return doc ? plain(doc) : ''; });
  protected readonly send = async () => {
    const { talk, page } = this.kind();
    await this.records.log(page.object(), page.rec()!['id'], { kind: 'note', ...talk.said() });
    talk.clear();
  };
}
