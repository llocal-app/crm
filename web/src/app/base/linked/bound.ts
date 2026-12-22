import { httpResource } from '@angular/common/http';
import { Component, DestroyRef, ViewEncapsulation, computed, inject, input, signal } from '@angular/core';
import { Api, refusal } from '../api';
import { age, fullDay } from '../format';
import { t } from '../i18n';
import { Glyph, Hidden, Status } from '../marks/marks';
import { Toasts } from '../../ui/toasts';
import { Bound, LinkedApi, There } from './api';
import { Logo } from './logo';

const tones = { todo: '', progress: 'new', done: 'solved' };

/** What is linked to a record in other apps, as each of them says it stands for whoever looks. */
@Component({
  selector: 'app-bound',
  imports: [Glyph, Hidden, Logo, Status],
  host: { class: 'bnd' },
  styleUrl: './linked.css',
  encapsulation: ViewEncapsulation.None,
  template: `
    @for (b of bound(); track b.app.slug + b.kind) {
      @for (r of b.records; track r.id) {
        @if (!gone().has(r.id)) {
          <div class="bnd-r" [class.over]="r.is_over || r.parted_at">
            <app-logo [of]="b.app" />
            <span class="bnd-k">{{ r.key }}</span>
            <a class="bnd-t" [href]="r.address" [attr.aria-label]="((r.key ?? '') + ' ' + r.title).trim()">{{ r.title }}</a>
            @if (r.whose) {<span class="bnd-w">{{ r.whose }}</span>}
            @if (r.since && !r.is_over && !r.parted_at) {<span class="bnd-s" [title]="t('bound.since', 'Since {day}', { day: day(r.since) })">{{ age(r.since) }}</span>}
            @if (r.parted_at) {<app-status tone="closed">{{ t('bound.parted', 'Unlinked') }}</app-status>} @else if (r.status) {<app-status [tone]="tones[r.tone ?? 'todo']">{{ r.status }}</app-status>}
            @if (b.may_bind) {<button type="button" class="kd bnd-x" [attr.aria-label]="t('bound.part', 'Unlink {what}', { what: r.key || r.title })" [title]="t('flow.verb.unlink', 'Unlink')" (click)="part(b, r)"><app-i m="remove" [s]="14" [b]="true" /></button>}
            @if (r.note) {<p class="bnd-n">{{ r.note }}</p>}
          </div>
        }
      }
      @if (b.is_hidden) {<div class="bnd-r"><app-logo [of]="b.app" /><app-hidden>{{ t('bound.hidden', 'Hidden') }}</app-hidden></div>}
      @if (b.is_lost) {<div class="bnd-r over"><app-logo [of]="b.app" /><span class="bnd-w">{{ t('bound.lost', 'What was linked here is gone') }}</span>@if (b.may_bind) {<button type="button" class="kd bnd-x" [attr.aria-label]="t('common.clear', 'Clear')" [title]="t('common.clear', 'Clear')" (click)="clear(b)"><app-i m="remove" [s]="14" [b]="true" /></button>}</div>}
      @if (b.is_silent) {<div class="bnd-r"><app-logo [of]="b.app" /><button type="button" class="btn quiet sm" (click)="all.reload()"><app-i m="refresh" [s]="16" />{{ t('found.failed', '{name} didn’t answer. Try again', { name: b.app.name }) }}</button></div>}
    }
  `,
})
export class BoundLines {
  readonly object = input.required<string>();
  readonly id = input.required<number>();
  private readonly linked = inject(LinkedApi);
  private readonly toasts = inject(Toasts);
  protected readonly t = t;
  protected readonly age = age;
  protected readonly day = fullDay;
  protected readonly tones: Record<string, string> = tones;
  readonly all = httpResource<Bound[]>(() => `/api/linked/${this.object()}/${this.id()}`);
  readonly bound = computed(() => (this.all.hasValue() ? this.all.value() : []));
  /** How many the reader is shown, and whether there is anything to show at all. */
  readonly shown = computed(() => this.bound().flatMap(b => b.records).filter(r => !r.parted_at && !this.gone().has(r.id)).length);
  readonly some = computed(() => this.bound().some(b => b.records.length || b.is_hidden || b.is_lost || b.is_silent));
  protected readonly gone = signal(new Set<number>());

  constructor() {
    const api = inject(Api);
    inject(DestroyRef).onDestroy(api.onChange((object, id) => {
      if (object !== '*' && (object !== this.object() || id !== this.id())) return;
      this.all.reload();
      // What the other app is to be told of it goes now, not at the next tick.
      if (this.some()) api.work();
    }));
  }

  protected part(b: Bound, r: There) {
    const hide = (on: boolean) => this.gone.update(was => { const now = new Set(was); on ? now.add(r.id) : now.delete(r.id); return now; });
    const { object, id } = { object: this.object(), id: this.id() };
    hide(true);
    this.toasts.show(t('bound.did_part', 'Unlinked {what}', { what: r.key || r.title }), { undo: () => hide(false), commit: () => this.linked.part(object, id, b.app.slug, b.kind, r.id) });
  }
  protected clear(b: Bound) { this.linked.part(this.object(), this.id(), b.app.slug, b.kind).then(() => this.all.reload(), e => this.toasts.show(refusal(e).lines[0].text)); }
}
