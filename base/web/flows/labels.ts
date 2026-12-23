import { Component, computed, input, output, signal } from '@angular/core';
import { t } from '../i18n';
import { Add, Glyph } from '../marks/marks';

/** What a flow is found by among many. */
@Component({
  selector: 'app-flow-labels',
  imports: [Add, Glyph],
  host: { class: 'fl-tags', role: 'group', '[attr.aria-label]': 'title' },
  template: `
    @for (l of labels(); track l) {<span class="chip">{{ l }}<button type="button" class="x" [attr.aria-label]="t('flow.label_drop', 'Take the label {name} off', { name: l })" (click)="changed.emit(without(l))"><app-i m="remove" [s]="12" [b]="true" /></button></span>}
    @if (adding()) {
      <input class="chip chipin" #n maxlength="40" list="fl-known" [attr.aria-label]="t('flow.a_label', 'Label')" [placeholder]="t('flow.a_label', 'Label')" autofocus (keydown.enter)="add(n)" (keydown.escape)="n.value = ''; adding.set(false)" (blur)="add(n); adding.set(false)" />
      <datalist id="fl-known">@for (k of others(); track k) {<option [value]="k"></option>}</datalist>
    } @else {<button type="button" class="addb" (click)="adding.set(true)"><app-add>{{ t('flow.a_label', 'Label') }}</app-add></button>}
  `,
})
export class FlowLabels {
  readonly labels = input.required<string[]>();
  readonly known = input<string[]>([]);
  readonly changed = output<string[]>();
  protected readonly t = t;
  protected readonly title = t('flow.its_labels', 'Labels');
  protected readonly adding = signal(false);
  protected readonly others = computed(() => this.known().filter(k => !this.labels().includes(k)));
  protected without(label: string) { return this.labels().filter(l => l !== label); }
  protected add(box: HTMLInputElement) {
    const label = box.value.trim();
    box.value = '';
    if (label && !this.labels().includes(label)) this.changed.emit([...this.labels(), label]);
  }
}
