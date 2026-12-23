import { Component, input } from '@angular/core';
import type { FlowDraft } from '../../base/flows/draft';
import { t } from '../../base/i18n';

export const promises = (): [string, string][] => [['', t('flow.any_promise', 'Any promise')], ['first_reply', t('flow.first_reply', 'First reply')], ['next_reply', t('flow.next_reply', 'Next reply')], ['resolution', t('flow.resolution', 'Resolution')]];

@Component({
  selector: 'app-form-start',
  host: { style: 'display:contents' },
  template: `
    @let s = at().spec()!;
    <div class="field"><label for="fw-fm">{{ t('flow.start.form', 'Form') }}</label><select id="fw-fm" [class.invalid]="at().badAt('trigger_detail.form')" (change)="at().detail({ form: +$any($event.target).value })"><option value="0">{{ t('in.choose', 'Choose') }}</option>@for (x of at().startChoices(); track x.id) {@if (x.object === s.object) {<option [value]="x.id" [selected]="s.trigger_detail['form'] === x.id">{{ x.name }}</option>}}</select></div>
  `,
})
export class FormStart {
  readonly at = input.required<FlowDraft>();
  protected readonly t = t;
}

@Component({
  selector: 'app-promise-start',
  host: { style: 'display:contents' },
  template: `
    @let d = at().spec()!.trigger_detail;
    <div class="fs-two">
      <div class="field"><label for="fw-m">{{ t('flow.promise', 'Promise') }}</label><select id="fw-m" [class.invalid]="at().badAt('trigger_detail.metric')" (change)="at().detail({ metric: $any($event.target).value || undefined })">@for (m of promises; track m[0]) {<option [value]="m[0]" [selected]="(d['metric'] ?? '') === m[0]">{{ m[1] }}</option>}</select></div>
      <div class="seg" role="radiogroup" [attr.aria-label]="t('flow.when_promise', 'When')">@for (b of [false, true]; track b) {<button type="button" role="radio" [class.on]="!!d['warning'] === b" [attr.aria-checked]="!!d['warning'] === b" (click)="at().detail({ warning: b || undefined })">{{ b ? t('flow.on_warning', 'It warns') : t('flow.on_breach', 'It breaks') }}</button>}</div>
    </div>
    <p class="meta fw-else-how">{{ t('flow.promise_once', 'Once for each case and promise, when the bell tells its owner.') }}</p>
  `,
})
export class PromiseStart {
  readonly at = input.required<FlowDraft>();
  protected readonly t = t;
  protected readonly promises = promises();
}

export const issueTo = (): [string, string][] => [['', t('flow.issue_any', 'Any')], ['todo', t('flow.issue_todo', 'To do')], ['progress', t('flow.issue_progress', 'In progress')], ['done', t('flow.issue_done', 'Done')], ['dropped', t('flow.issue_dropped', 'Closed without a fix')]];

@Component({
  selector: 'app-issue-start',
  host: { style: 'display:contents' },
  template: `<div class="field"><span class="field-label" id="fw-it">{{ t('flow.issue_becomes', 'It becomes') }}</span><div class="seg fs-seg" role="radiogroup" aria-labelledby="fw-it">@for (x of to; track x[0]) {<button type="button" role="radio" [class.on]="(at().spec()!.trigger_detail['to'] ?? '') === x[0]" [attr.aria-checked]="(at().spec()!.trigger_detail['to'] ?? '') === x[0]" (click)="at().detail({ to: x[0] || undefined })">{{ x[1] }}</button>}</div></div>`,
})
export class IssueStart {
  readonly at = input.required<FlowDraft>();
  protected readonly t = t;
  protected readonly to = issueTo();
}
