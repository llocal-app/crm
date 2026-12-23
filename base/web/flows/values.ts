import { Component, computed, inject, input } from '@angular/core';
import { Api } from '../api';
import { t } from '../i18n';
import { Pop } from '../marks/pop';
import { insertable } from '../setup/rules';
import { FlowDraft } from './draft';
import { own } from './kinds';
import type { Row } from './tree';
import { flowValues } from './words';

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
    const known = flowValues(), flowOnes = (...names: string[]) => names.map(n => [n, known[n]] as [string, string]);
    const more: [string, string][] = [
      ...flowOnes('person.name', 'now', 'today', ...(o ? ['record.url'] : []), ...(changed ? ['change.field', 'change.from', 'change.to'] : []), ...(s.trigger === 'activity' ? ['comment.body', 'comment.author.name'] : []), ...(s.trigger === 'called' ? ['sent.name'] : []), ...(s.trigger === 'set_up' ? ['setup.name', 'setup.did'] : [])),
      ...(s.trigger_detail.inputs ?? []).map(i => [`input.${i.name}`, i.label] as [string, string]),
      ...before.filter(x => x.do === 'keep' && x.name).map(x => [x.name!, x.name!] as [string, string]),
      ...flowOnes(...(before.some(x => x.do === 'call' && x.answer) ? ['answer.body', 'answer.status'] : []), ...(row?.found ? ['found.size'] : []), ...(row?.made ? ['made.last.url'] : [])),
      ...Object.entries(own().values ?? {}).map(([name, said]) => [name, said()] as [string, string]),
      ...(row?.found ? [['#found', t('flow.value.lines', 'What was looked up, one a line')] as [string, string]] : []),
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
