import { Component, input } from '@angular/core';
import { Dialog } from '../../ui/dialog';
import { t } from '../i18n';

@Component({
  selector: 'app-leave',
  imports: [Dialog],
  template: `
    <ui-dialog [heading]="t('leave.title', 'Leave without saving?')" [open]="true" (closed)="answer()(false)">
      <div class="dialog-body"><p>{{ t('leave.line', 'What you changed here is not saved.') }}</p></div>
      <footer class="dialog-foot"><button type="button" class="btn quiet" (click)="answer()(false)">{{ t('leave.stay', 'Stay') }}</button><button type="button" class="btn danger" (click)="answer()(true)">{{ t('leave.go', 'Leave') }}</button></footer>
    </ui-dialog>`,
})
export class Leave {
  readonly answer = input.required<(go: boolean) => void>();
  protected readonly t = t;
}
