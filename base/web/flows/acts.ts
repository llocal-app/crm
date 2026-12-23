import { Component, inject, input } from '@angular/core';
import { NgTemplateOutlet } from '@angular/common';
import { Api } from '../api';
import { t } from '../i18n';
import { Glyph, Info, Late } from '../marks/marks';
import { Refused } from '../marks/refused';
import { own } from './kinds';
import { FlowPicks } from './picks';
import { FlowSource } from './source';
import type { FlowStep } from './step';
import { FlowValues } from './values';
import { FlowWhom } from './whom';

@Component({
  selector: 'app-flow-act',
  imports: [FlowSource, FlowValues, FlowWhom, Glyph, Info, Late, NgTemplateOutlet, Refused],
  host: { style: 'display:contents' },
  template: `
    @let f = at();
    @let s = f.step();
    @switch (s.do) {
      @case ('mail') {
        <div class="seg fs-seg" role="radiogroup" [attr.aria-label]="t('flow.step.to', 'To')">@for (m of tos; track m[0]) {<button type="button" role="radio" [attr.aria-checked]="(s.address !== undefined) === m[0]" [class.on]="(s.address !== undefined) === m[0]" (click)="f.toWhom(''); f.patch({ address: m[0] ? '' : undefined })">{{ m[1] }}</button>}</div>
        @if (f.picks().mails; as m) {@if (s.address === undefined ? !m.people : !m.outside) {<p class="fw-hint" role="status"><app-i m="mail" [s]="14" /><span>{{ t('flow.step.no_mailbox', 'Nothing is mailed yet: no mailbox is connected') }}</span>@if (api.admin()) {<a class="btn sm" href="/setup/mail" target="_blank" (click)="picking.loadOnReturn()">{{ t('flow.step.connect', 'Connect one') }}</a>}</p>}}
        @if (s.address === undefined) {<app-flow-whom [at]="f" [label]="t('flow.step.to', 'To')" />} @else {
          <div class="field"><label [for]="f.id + 'to'">{{ t('flow.step.address_to', 'Address') }}</label><span class="fs-inp"><input #a [id]="f.id + 'to'" [value]="s.address" (input)="f.patch({ address: a.value })" [class.invalid]="!!f.bad('address')" /><app-flow-values [into]="a" [row]="f.row()" /></span>@if (f.bad('address'); as e) {@if (e.asks; as a) {<app-refused [of]="a.of" [flow]="a.flow" [hold]="a.hold" (allowed)="a.again()" />} @else {<app-late>{{ e.text }}</app-late>}}</div>
        }
        <div class="field"><label [for]="f.id + 'sb'">{{ t('move.act.subject', 'Subject') }}</label><span class="fs-inp"><input #b [id]="f.id + 'sb'" [value]="s.subject ?? ''" (input)="f.patch({ subject: b.value })" [class.invalid]="!!f.bad('subject')" /><app-flow-values [into]="b" [row]="f.row()" /></span>@if (f.bad('subject'); as e) {<app-late>{{ e.text }}</app-late>}</div>
        <ng-container *ngTemplateOutlet="words; context: { $implicit: t('flow.step.words', 'Message') }" />
        @if (lists && f.row()?.found) {<label class="fs-chk"><input type="checkbox" [checked]="!!s.list" (change)="f.patch({ list: $any($event.target).checked || undefined })" />{{ t('flow.step.list', 'List what was looked up under it') }}</label>}
      }
      @case ('comment') {<ng-container *ngTemplateOutlet="words; context: { $implicit: t('flow.verb.comment', 'Comment') }" />}
      @case ('log') {<ng-container *ngTemplateOutlet="words; context: { $implicit: t('flow.step.line', 'Line') }" />}
      @case ('watch') {<app-flow-whom [at]="f" />}
      @case ('unwatch') {<app-flow-whom [at]="f" />}
      @case ('each') {<app-flow-source [step]="s" [row]="f.row()!" [said]="f.said()" [id]="f.id" (patch)="f.patch($event)" />}
      @case ('find') {
        <app-flow-source [step]="s" [row]="f.row()!" [said]="f.said()" [id]="f.id" (patch)="f.patch($event)" />
        <p class="meta">{{ t('flow.find_how', 'Later steps read them as {found}, or do something for each.', { found }) }}</p>
      }
      @case ('link') {<ng-container *ngTemplateOutlet="tie" />}
      @case ('unlink') {<ng-container *ngTemplateOutlet="tie" />}
      @case ('keep') {
        <div class="field"><label [for]="f.id + 'n'">{{ t('flow.step.name', 'Name') }}</label><input [id]="f.id + 'n'" [value]="s.name ?? ''" [class.invalid]="!!f.bad('name')" (input)="f.patch({ name: $any($event.target).value.trim() })" />@if (f.bad('name'); as e) {<app-late>{{ e.text }}</app-late>}</div>
        <ng-container *ngTemplateOutlet="words; context: { $implicit: t('flow.step.value', 'Value, or =a formula') }" />
      }
      @case ('delete') {<p class="meta">{{ t('flow.delete_how', 'It goes to the Recycle Bin.') }}</p>}
    }
    <ng-template #tie>
      <app-flow-source [step]="s" [row]="f.row()!" [said]="f.said()" [id]="f.id" [label]="t('flow.step.link_to', 'To')" (patch)="f.patch($event)" />
      @if (s.do === 'link') {<div class="field"><label [for]="f.id + 'as'">{{ t('flow.step.link_as', 'As') }}</label><input [id]="f.id + 'as'" [attr.list]="f.id + 'ties'" [value]="s.name ?? ''" (input)="f.patch({ name: $any($event.target).value || undefined })" /><datalist [id]="f.id + 'ties'">@for (x of ties; track x) {<option [value]="x"></option>}</datalist></div>}
    </ng-template>
    <ng-template #words let-label>
      <div class="field"><label [for]="f.id + 'm'">{{ label }}<app-info [text]="f.merge" /></label><span class="fs-inp"><textarea #m [id]="f.id + 'm'" [rows]="s.do === 'mail' ? 5 : 2" [value]="s.message ?? ''" [class.invalid]="!!f.bad('message')" (input)="f.patch({ message: m.value })"></textarea><app-flow-values [into]="m" [row]="f.row()" /></span>@if (f.bad('message'); as e) {<app-late>{{ e.text }}</app-late>}</div>
    </ng-template>
  `,
})
export class FlowAct {
  readonly at = input.required<FlowStep>();
  protected readonly api = inject(Api);
  protected readonly picking = inject(FlowPicks);
  protected readonly t = t;
  protected readonly found = '{{found}}';
  protected readonly ties = own().ties ?? [];
  protected readonly lists = own().lists;
  protected readonly tos: [boolean, string][] = [[false, t('flow.step.to_people', 'People here')], [true, t('flow.step.to_address', 'An address')]];
}
