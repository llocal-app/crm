import { Component, computed, inject, input } from '@angular/core';
import { Api } from '../api';
import { t } from '../i18n';
import { Pop } from '../marks/pop';
import { insertable } from '../setup/rules';
import { FlowDraft } from './draft';
import type { Row } from './tree';

@Component({
  selector: 'app-flow-values',
  imports: [Pop],
  host: { class: 'fs-ins' },
  template: `
    <button type="button" class="btn quiet sm" #b aria-haspopup="menu" [attr.aria-label]="t('flow.value.insert', 'Put in a value')" [title]="t('flow.value.insert', 'Put in a value')" (click)="menu.toggle(b)">{{ braces }}</button>
    <app-pop #menu role="menu" [label]="t('flow.value.insert', 'Put in a value')" align="right" [fits]="true">
      @for (g of groups(); track g[0]) {<p class="cmenu-head">{{ g[0] }}</p>@for (v of g[1]; track v[0]) {<button type="button" role="menuitem" (click)="put(v[0])">{{ v[1] }}</button>}}
    </app-pop>
  `,
})
export class FlowValues {
  readonly into = input.required<HTMLInputElement | HTMLTextAreaElement>();
  readonly row = input<Row>();
  private readonly api = inject(Api);
  private readonly draft = inject(FlowDraft);
  protected readonly t = t;
  protected readonly braces = '{ }';
  protected readonly groups = computed<[string, [string, string][]][]>(() => {
    const s = this.draft.spec()!, row = this.row(), o = this.api.object(row?.object ?? s.object ?? ''), of = (name: string | undefined) => this.api.object(name ?? '');
    const before = this.draft.tree().all.filter(r => r.i < (row?.i ?? 0)).map(r => r.step), changed = ['changed', 'made_or_changed', 'field_becomes', 'assigned', 'any_change'].includes(s.trigger);
    const more: [string, string][] = [
      ['person.name', t('flow.value.person', 'Who set it off')], ['now', t('flow.value.now', 'Now')], ['today', t('flow.value.today', 'Today')], ...(o ? [['record.url', t('flow.value.url', 'Its address')] as [string, string]] : []),
      ...(changed ? [['change.field', t('flow.value.changed', 'What changed')], ['change.from', t('flow.value.from', 'What it was')], ['change.to', t('flow.value.to', 'What it is now')]] as [string, string][] : []),
      ...(s.trigger === 'activity' ? [['comment.body', t('flow.value.comment', 'What was said')], ['comment.author.name', t('flow.value.author', 'Who said it')]] as [string, string][] : []),
      ...(s.trigger === 'called' ? [['sent.name', t('flow.value.sent', 'Something the call sent')]] as [string, string][] : []),
      ...(s.trigger_detail.inputs ?? []).map(i => [`input.${i.name}`, i.label] as [string, string]),
      ...before.filter(x => x.do === 'keep' && x.name).map(x => [x.name!, x.name!] as [string, string]),
      ...(before.some(x => x.do === 'call' && x.answer) ? [['answer.body', t('flow.value.answer', 'What the call answered')], ['answer.status', t('flow.value.status', 'Its status')]] as [string, string][] : []),
      ...(row?.found ? [['found.size', t('flow.value.count', 'How many were looked up')], ['#found', t('flow.value.lines', 'What was looked up, one a line')]] as [string, string][] : []),
      ...(row?.made ? [['made.last.url', t('flow.value.made', 'The address of what was made')]] as [string, string][] : []),
    ];
    const about = row && row.object !== s.object ? of(s.object) : undefined;
    return [
      ...(o ? [[o.label, insertable(o).slice(0, 40).map(f => [f.name, f.label])] as [string, [string, string][]]] : []),
      ...(about ? [[about.label, insertable(about).slice(0, 20).map(f => [`trigger.record.${f.name}`, f.label])] as [string, [string, string][]]] : []),
      [t('flow.value.flow', 'The flow'), more],
    ];
  });
  protected put(name: string) {
    const el = this.into(), text = name === '#found' ? '{{#found}}{{name}} {{url}}\n{{/}}' : `{{${name}}}`, at = el.selectionStart ?? el.value.length;
    el.setRangeText(text, at, el.selectionEnd ?? at, 'end');
    el.dispatchEvent(new Event('input', { bubbles: true }));
    el.focus();
  }
}
