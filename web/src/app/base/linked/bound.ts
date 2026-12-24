import { NgTemplateOutlet } from '@angular/common';
import { httpResource } from '@angular/common/http';
import { Component, DestroyRef, ViewEncapsulation, computed, effect, inject, input, signal, untracked } from '@angular/core';
import { Api, refusal } from '../api';
import { fullDay, waited } from '../format';
import { t } from '../i18n';
import { Glyph, Hidden, Status } from '../marks/marks';
import { Toasts } from '../../ui/toasts';
import { steady } from '../steady';
import { Bound, LinkedApi, There } from './api';
import { Logo } from './logo';

const tones: Record<string, string> = { progress: 'new', done: 'solved', out: 'solved', dropped: 'closed' };

@Component({
  selector: 'app-bound',
  imports: [Glyph, Hidden, Logo, NgTemplateOutlet, Status],
  host: { class: 'bnd' },
  styleUrl: './linked.css',
  encapsulation: ViewEncapsulation.None,
  template: `
    <ng-template #row let-b="b" let-r="r">
      <div class="bnd-r" [class.over]="r.is_over || r.parted_at">
        <app-logo [of]="b.app" />
        <span class="bnd-k">{{ r.key }}</span>
        <a class="bnd-t" [href]="r.address" [attr.aria-label]="((r.key ?? '') + ' ' + r.title).trim()">{{ r.title }}</a>
        @if (r.whose) {<span class="bnd-w">{{ r.whose }}</span>}
        @if (r.since && !r.is_over && !r.parted_at) {<span class="bnd-s" [title]="t('bound.since', 'Since {day}', { day: day(r.since) })">{{ waited(r.since) }}</span>}
        @if (r.parted_at) {<app-status tone="closed">{{ t('bound.parted', 'Unlinked') }}</app-status>} @else if (r.status) {<app-status [tone]="r.look ?? tones[r.tone] ?? ''">{{ r.status }}</app-status>}
        @if (b.may_bind) {<button type="button" class="kd bnd-x" [attr.aria-label]="t('bound.part', 'Unlink {what}', { what: r.key || r.title })" [title]="t('flow.verb.unlink', 'Unlink')" (click)="part(b, r)"><app-i m="remove" [s]="14" [b]="true" /></button>}
        @if (r.note) {<p class="bnd-n">{{ r.note }}</p>}
      </div>
    </ng-template>
    @for (b of bound(); track b.app.slug + b.kind) {
      @for (r of split(b).first; track r.id) {<ng-container *ngTemplateOutlet="row; context: { b, r }" />}
      @if (split(b).past; as past) {
        <button type="button" class="btn quiet sm bnd-f" [attr.aria-expanded]="unfolded()" (click)="unfolded.set(!unfolded())"><app-i [m]="unfolded() ? 'folds' : 'opens'" [s]="14" [b]="true" />{{ folds()!(past.length) }}</button>
        @if (unfolded()) {@for (r of past; track r.id) {<ng-container *ngTemplateOutlet="row; context: { b, r }" />}}
      }
      @if (b.is_hidden) {<div class="bnd-r"><app-logo [of]="b.app" /><app-hidden>{{ t('bound.hidden', 'Hidden') }}</app-hidden></div>}
      @for (name of b.lost; track $index) {<div class="bnd-r over"><app-logo [of]="b.app" /><span class="bnd-t">{{ name ? t('bound.lost_one', '{name} was deleted there', { name }) : t('bound.lost', 'What was linked here is gone') }}</span>@if ($last && b.may_bind) {<button type="button" class="kd bnd-x" [attr.aria-label]="t('common.clear', 'Clear')" [title]="t('common.clear', 'Clear')" (click)="clear(b)"><app-i m="remove" [s]="14" [b]="true" /></button>}</div>}
      @if (b.is_silent) {<div class="bnd-r"><app-logo [of]="b.app" /><button type="button" class="btn quiet sm" (click)="all.reload()"><app-i m="refresh" [s]="16" />{{ t('found.failed', '{name} didn’t answer. Try again', { name: b.app.name }) }}</button></div>}
    }
  `,
})
export class BoundLines {
  readonly object = input.required<string>();
  readonly id = input.required<number>();
  /** What those over are folded away under, while others are not over. */
  readonly folds = input<(n: number) => string>();
  private readonly linked = inject(LinkedApi);
  private readonly toasts = inject(Toasts);
  protected readonly t = t;
  protected readonly waited = waited;
  protected readonly day = fullDay;
  protected readonly tones = tones;
  protected readonly unfolded = signal(false);
  readonly all = steady(httpResource<Bound[]>(() => `/api/linked/${this.object()}/${this.id()}`));
  readonly bound = computed(() => (this.all.hasValue() ? this.all.value() : []));
  /** How many the reader is shown, and whether there is anything to show at all. */
  readonly shown = computed(() => this.bound().flatMap(b => b.records).filter(r => !r.parted_at && !this.gone().has(r.id)).length);
  readonly some = computed(() => this.bound().some(b => b.records.length || b.is_hidden || b.lost?.length || b.is_silent));
  protected readonly gone = signal(new Set<number>());

  constructor() {
    const api = inject(Api);
    effect(() => { const all = this.bound(); untracked(() => this.linked.tell(all)); });
    inject(DestroyRef).onDestroy(api.onChange((object, id) => {
      if (object !== '*' && (object !== this.object() || id !== this.id())) return;
      this.all.reload();
      // What the other app is to be told of it goes now, not at the next tick.
      if (this.some()) api.work();
    }));
  }

  protected split(b: Bound) {
    const all = b.records.filter(r => !this.gone().has(r.id)), over = all.filter(r => r.is_over || r.parted_at);
    return this.folds() && over.length && over.length < all.length ? { first: all.filter(r => !over.includes(r)), past: over } : { first: all };
  }
  protected part(b: Bound, r: There) {
    const hide = (on: boolean) => this.gone.update(was => { const now = new Set(was); on ? now.add(r.id) : now.delete(r.id); return now; });
    const { object, id } = { object: this.object(), id: this.id() };
    hide(true);
    this.toasts.show(t('bound.did_part', 'Unlinked {what}', { what: r.key || r.title }), { undo: () => hide(false), commit: () => this.linked.part(object, id, b.app.slug, b.kind, r.id) });
  }
  protected clear(b: Bound) { this.linked.part(this.object(), this.id(), b.app.slug, b.kind).then(() => this.all.reload(), e => this.toasts.show(refusal(e).lines[0].text)); }
}
