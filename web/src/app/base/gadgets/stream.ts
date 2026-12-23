import { Component, computed, inject, input } from '@angular/core';
import { RouterLink } from '@angular/router';
import { Api, Field } from '../api';
import { called, doer, moment } from '../format';
import { parts, slot, t } from '../i18n';
import { ValueOf } from '../list/value';
import { Face } from '../marks/marks';

export interface Turned { field: string; old: unknown; new: unknown; was?: string; now?: string }
export interface Happening { at: string; by?: number; 'by.name'?: string; through?: string; object: string; record: number; name: string; did: string; said?: string; turned?: Turned[] }

@Component({
  selector: 'app-stream',
  imports: [Face, RouterLink, ValueOf],
  template: `
    @if (!data().length) {<p class="gd-none">{{ t('stream.none', 'Nothing has happened yet') }}</p>}
    <ol class="gd-stream">
      @for (h of data(); track $index) {
        <li>
          <app-face [name]="h['by.name'] || doer(h.through)" size="sm" />
          <p><span class="gd-l">@for (p of line(h); track $index) {@if (p.slot === 'who') {<b>{{ h['by.name'] || doer(h.through) || t('stream.someone', 'Someone') }}</b>} @else if (p.slot === 'record') {<a [routerLink]="['/o', h.object, h.record]">{{ called(h.name) }}</a>} @else {{{ p.text }}}}</span>
            @if (h.said) {<q>{{ h.said }}</q>}
            @for (c of shown(h); track c.field.name) {<span class="gd-turn"><span class="meta">{{ c.field.label }}</span>@if (c.told) {<app-value [object]="h.object" [field]="c.field" [rec]="c.now" [bare]="false" [plain]="true" />}</span>}
          </p>
          <time class="meta" [attr.datetime]="h.at">{{ moment(h.at) }}</time>
        </li>
      }
    </ol>
  `,
})
export class StreamBody {
  readonly data = input.required<Happening[]>();
  protected readonly t = t;
  protected readonly called = called;
  protected readonly doer = doer;
  protected readonly moment = moment;
  private readonly api = inject(Api);
  protected line(h: Happening) {
    const at = { who: slot('who'), record: slot('record') };
    if (h.did === 'made') return parts('stream.made', '{who} made {record}', at);
    if (h.did === 'said') return parts('stream.said', '{who} on {record}', at);
    if (h.did === 'restored') return parts('stream.restored', '{who} brought {record} back', at);
    return parts('stream.changed', '{who} changed {record}', at);
  }
  protected shown(h: Happening) {
    return (h.turned ?? []).flatMap(c => {
      const field = this.api.field(h.object, c.field) as Field | undefined;
      return field ? [{ field, told: c.new != null, now: { id: h.record, [c.field]: c.new, [c.field + '.name']: c.now } }] : [];
    }).slice(0, 4);
  }
}
