import { NgComponentOutlet } from '@angular/common';
import { Component, Type, computed, inject, input } from '@angular/core';
import { RouterLink } from '@angular/router';
import { Api, Field, Rec } from '../api';
import { valueDashes } from '../marks/path';
import { Doc, plain } from '../editor/doc';
import { Rating, Slider, scale } from '../form/scale';
import { age, called, daysTo, list, num, stalled, until, when } from '../format';
import { t } from '../i18n';
import { app } from '../manifest';
import { Age, Face, Glyph, Hidden, Late, Likely, Priority, StageMark, Status, Swatch } from '../marks/marks';
import { partOf } from '../parts';

declare module '../parts' {
  interface Places { value: Record<string, Drawn> }
}

export interface Drawn { is: Type<unknown>; edits?: boolean }

export const drawn = (object: string, field: string): Drawn | undefined => partOf('value', object)?.[field];

export const deadline = /^(close|due|expiration|end)_date$|_due_at$/;

@Component({
  selector: 'app-value',
  imports: [NgComponentOutlet, Age, Face, Glyph, Hidden, Late, Likely, Priority, Rating, RouterLink, Slider, StageMark, Status, Swatch],
  template: `
    @let f = field();
    @let v = rec()[f.name];
    @switch (shape()) {
      @case ('drawn') { <ng-container *ngComponentOutlet="own()!.is; inputs: { rec: rec() }" /> }
      @case ('hidden') { <app-hidden /> }
      @case ('nonext') { <span class="nonext">{{ t('timeline.no_next', 'No next step') }}</span> }
      @case ('empty') {}
      @case ('name') { <a class="name" [routerLink]="['/o', object(), rec()['id']]">{{ called(v) }}</a> }
      @case ('face') { <span class="who"><app-face [name]="named()" size="sm" [team]="f.lookup === 'team'" />@if (!bare()) {{{ named() }}}</span> }
      @case ('lookup') { <a class="lkv" [routerLink]="['/o', target(), v]">{{ named() }}</a> }
      @case ('stage') { <span class="stage"><app-stage [n]="api.dashes(v)" [label]="stageName()" /><span class="meta">{{ stageName() }}</span></span> }
      @case ('path') { <span class="stage"><app-stage [n]="valueDashes(api, object(), v)" [label]="label()" /><span class="meta">{{ label() }}</span></span> }
      @case ('status') { <app-status [tone]="api.tone(v)">{{ stageName() }}</app-status> }
      @case ('currency') {{{ api.money(v, facts()?.exact) }}}
      @case ('likely') { <app-likely [p]="v" /> }
      @case ('percent') {{{ v }}%}
      @case ('number') {{{ num(v) }}}
      @case ('rating') { <app-rating [value]="v" /> }
      @case ('slider') { <app-slider [value]="v" /> }
      @case ('late') { <app-late>{{ when(v) }}</app-late> }
      @case ('date') { {{ when(v) }}@if (long() && until(v)) { <span class="meta">{{ until(v) }}</span>} }
      @case ('age') { <app-age [stale]="stale()" [title]="stale() ? t('value.quiet_title', 'No call, mail, meeting or note for {span}', { span: age(v) }) : ''">{{ age(v) }}{{ long() && stale() ? ' quiet' : '' }}</app-age> }
      @case ('priority') { <app-priority [level]="v" />@if (long()) { {{ label() }}} }
      @case ('checkbox') { @if (v) {<app-i m="yes" [s]="16" [b]="true" /><span class="sr-only">{{ t('common.yes', 'Yes') }}</span>} @else if (long()) {<span class="meta">{{ t('common.no', 'No') }}</span>} }
      @case ('email') { <a class="lkv mid" [href]="'mailto:' + v" [title]="v"><span>{{ v.slice(0, v.indexOf('@')) }}</span><wbr /><span>{{ v.slice(v.indexOf('@')) }}</span></a> }
      @case ('phone') { <a class="lkv" [href]="'tel:' + v">{{ v }}</a> }
      @case ('url') { <a class="lkv" [href]="v" target="_blank" rel="noopener">{{ v }}</a> }
      @case ('pick') { <span class="pick"><app-swatch [c]="color()" />{{ label() }}</span> }
      @case ('rich') { <span class="rich">{{ text(v) }}</span> }
      @default {{{ label() }}}
    }
  `,
})
export class ValueOf {
  readonly object = input.required<string>();
  readonly field = input.required<Field>();
  readonly rec = input.required<Rec>();
  readonly long = input(false);
  readonly bare = input(false);
  readonly plain = input(false);
  protected readonly api = inject(Api);
  protected readonly valueDashes = valueDashes;
  protected readonly when = when;
  protected readonly until = until;
  protected readonly age = age;
  protected readonly t = t;
  protected readonly stale = computed(() => stalled(this.rec()[this.field().name], this.api.stage(this.rec()['stage_id'])?.stall_days));
  protected readonly num = num;
  protected text(doc: Doc) { return plain(doc, a => this.api.people().get(a['person']) ?? ''); }
  protected readonly called = called;

  protected readonly facts = computed(() => app.objects[this.object()]);
  protected readonly named = computed(() => called(this.rec()[this.field().name + '.name']));
  protected readonly target = computed(() => (this.rec()[this.field().name + '.object'] as string | undefined) ?? this.field().lookup!);
  protected readonly stageName = computed(() => this.api.stage(this.rec()[this.field().name])?.name ?? '');
  protected readonly label = computed(() => {
    const f = this.field(), v = this.rec()[f.name];
    if (f.type === 'lookup') return this.named();
    const names = this.rec()[f.name + '.name'];
    if (Array.isArray(names)) return list(names.filter(Boolean));
    if (this.api.kind(f) === 'duration') return this.api.spelled(v);
    if (Array.isArray(v)) return v.map(x => f.values?.find(o => o.value === x)?.label ?? x).join(', ');
    return f.values?.find(o => o.value === v)?.label ?? v;
  });

  protected readonly color = computed(() => this.field().values?.find(o => o.value === this.rec()[this.field().name])?.color);

  protected readonly own = computed(() => drawn(this.object(), this.field().name));
  protected readonly shape = computed(() => {
    const f = this.field(), r = this.rec(), v = r[f.name], kind = this.api.kind(f);
    if (this.api.object(this.object())?.hidden.includes(f.name)) return 'hidden';
    if (this.own() && !this.plain()) return 'drawn';
    if (v == null && f.lookup === 'user' && r[f.name + '.name']) return 'face';
    if (v == null || v === '' || (Array.isArray(v) && !v.length)) return f.name === 'next_step' && !this.api.closed(this.object(), r) ? 'nonext' : 'empty';
    if (f.is_name) return this.plain() ? 'text' : 'name';
    if (kind === 'lookup') return f.lookup === 'user' || f.lookup === 'team' ? 'face' : this.api.object(this.target()) && !this.plain() ? 'lookup' : 'text';
    if (kind === 'stage') return this.api.isPath(this.api.pipeline(this.object())) ? 'stage' : 'status';
    if (kind === 'percent') return f.name === 'probability' ? 'likely' : 'percent';
    if (scale(f)) return scale(f);
    if (kind === 'date' || kind === 'datetime') {
      if (f.name === 'last_activity_at') return 'age';
      return deadline.test(f.name) && daysTo(v) < 0 && !this.api.closed(this.object(), r) ? 'late' : 'date';
    }
    if (kind === 'picklist' && f.name === 'priority') return 'priority';
    if (this.facts()?.path?.field === f.name) return 'path';
    if (kind === 'rich_text') return 'rich';
    if (kind === 'picklist' && this.color()) return 'pick';
    if (this.plain() && ['email', 'phone', 'url'].includes(kind)) return 'text';
    return kind === 'decimal' ? 'number' : ['currency', 'number', 'checkbox', 'email', 'phone', 'url'].includes(kind) ? kind : 'text';
  });
}
