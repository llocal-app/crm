import { NgComponentOutlet } from '@angular/common';
import { Component, ViewEncapsulation, computed, inject, input, output } from '@angular/core';
import { RouterLink } from '@angular/router';
import { list, lower, num, pct } from '../format';
import { gadgetKind } from '../gadgets/kind';
import { t } from '../i18n';
import { Glyph, Hidden, Info } from '../marks/marks';
import { Picked } from '../plots/plot';
import { Answer, ChartKind, ReportsApi, Tile, hiddenSaid, nouns, own, unadded } from './api';
import { Chart } from './charts';

export type Load = { state: 'loading' } | { state: 'ready'; value: unknown } | { state: 'failed'; said: string; status: number; field?: string };
export const hero = (it: Tile, k: ChartKind) => it.width === 4 && k === 'line' && (it.report?.definition.values?.length ?? 0) < 2;
export const multi = (k: ChartKind, a: Answer | undefined) => k === 'line' && !!a && a.values.length > 1 && !a.columns;

@Component({
  selector: 'app-tile-body',
  imports: [Chart, Glyph, Hidden, Info, NgComponentOutlet, RouterLink],
  encapsulation: ViewEncapsulation.None,
  template: `
    @let l = load();
    @switch (l?.state) {
      @case ('ready') {
        @if (tile().kind !== 'report') {
          <div class="db-gadget"><ng-container *ngComponentOutlet="body()!; inputs: given()" /></div>
        } @else {
        @let a = answer()!;
        @if (a.hidden?.length) {
          <div class="db-state"><app-hidden>{{ hiddenSaid(a) }}</app-hidden></div>
        } @else if (!a.count && !a.rows.length || !a.count && !a.kind) {
          <div class="db-state"><span class="db-none">@if (tile().chart.tone === 'late') {<app-i m="done" [s]="16" [b]="true" />{{ t('dash.none_late', 'None late') }}} @else {{{ quiet() }}}</span>@if (a.unseen?.length) {<app-hidden>{{ named(a.unseen!) }}</app-hidden>}</div>
        } @else {
          @if (big()) {<div class="db-hl"><b class="db-big">{{ reports.headline(a) }}</b>@if (a.target) {<span class="meta db-quota">{{ ofQuota(a) }}<app-info [text]="quotasOf(a)" /></span>}</div>}
          @if (lines()) {
            <div class="db-multis">
              @for (v of a.values; track $index) {
                <div><p class="db-multi"><span class="meta">{{ v.label }}@if (v.hours) {<span class="db-hours" [title]="own(a.lists)?.hours?.() ?? ''"> · {{ t('report.hours', 'business hours') }}</span>}</span><b>{{ reports.figure(a.totals!.values[$index], v.kind) }}</b></p>
                  <app-chart [answer]="a" kind="line" [figure]="$index" [compact]="true" (picked)="picked.emit($event)" /></div>
              }
            </div>
          } @else {
            <app-chart [answer]="a" [kind]="kind()" [running]="!!tile().report?.definition?.running" [tone]="tile().chart.tone ?? ''" [compact]="!big()" [tall]="tile().height" (picked)="picked.emit($event)" />
          }
          @if (foot(); as f) {<p class="db-foot"><span class="meta">{{ f[0] }}</span><b>{{ f[1] }}</b></p>}
          @if (a.unseen?.length) {<p class="db-foot"><app-hidden>{{ named(a.unseen!) }}</app-hidden></p>}
        }
        }
      }
      @case ('failed') {
        @if (status() === 400 && gone()) {
          @if (tile().report_id) {<div class="db-state"><app-i m="report" [s]="20" /><span>{{ t('dash.field_gone', 'A field it reads is gone') }}</span><a class="btn sm" [routerLink]="['/reports', tile().report_id]">{{ t('dash.fix', 'Fix the report') }}</a></div>}
          @else {<div class="db-state"><app-i m="adjust" [s]="20" /><span>{{ failed() }}</span>@if (mine()) {<button type="button" class="btn sm" (click)="set.emit()">{{ t('dash.set', 'Set it up') }}</button>}</div>}
        } @else if (status() === 400) {
          <div class="db-state"><app-i m="slow" [s]="20" /><span>{{ t('report.too_much', 'Too much to draw quickly') }}</span>@if (tile().report_id) {<a class="btn sm" [routerLink]="['/reports', tile().report_id]">{{ t('dash.narrow', 'Narrow the report') }}</a>}</div>
        } @else if (status() === 403 || status() === 404) {
          <div class="db-state"><app-hidden>{{ t('dash.not_yours', 'Not yours to see') }}</app-hidden></div>
        } @else {
          <div class="db-state" role="alert"><app-i m="failed" [s]="20" /><span>{{ t('setup.tile.failed_load', 'Didn’t load') }}</span><button type="button" class="btn sm" (click)="again.emit()"><app-i m="refresh" [s]="16" />{{ t('common.try_again', 'Try again') }}</button></div>
        }
      }
      @default {
        <div class="db-bone" role="status" [attr.aria-label]="t('common.loading', 'Loading')">
          @if (kind() === 'line') {<svg viewBox="0 0 200 60" preserveAspectRatio="none" aria-hidden="true"><path d="M0 50 L50 40 L100 44 L150 24 L200 14" /></svg>}
          @else if (kind() === 'number') {<span class="skel block"></span>}
          @else {@for (w of [70, 100, 84, 46]; track $index) {<span class="skel bar" [style.width.%]="w"></span>}}
        </div>
      }
    }
  `,
})
export class TileBody {
  readonly tile = input.required<Tile>();
  readonly load = input<Load>();
  readonly kind = input.required<ChartKind>();
  readonly period = input('');
  readonly mine = input(false);
  readonly picked = output<Picked>();
  readonly again = output();
  readonly set = output();
  protected readonly reports = inject(ReportsApi);
  protected readonly t = t;
  protected readonly own = own;
  protected readonly named = list;
  protected readonly hiddenSaid = hiddenSaid;
  protected readonly answer = computed(() => { const l = this.load(); return l?.state === 'ready' ? (l.value as Answer) : undefined; });
  protected readonly big = computed(() => hero(this.tile(), this.kind()));
  protected readonly lines = computed(() => multi(this.kind(), this.answer()));
  protected readonly body = computed(() => gadgetKind(this.tile().kind)?.body);
  protected readonly given = computed(() => ({ data: (this.load() as { value: unknown }).value, ...(gadgetKind(this.tile().kind)?.sized ? { width: this.tile().width } : {}) }));
  protected status() { const l = this.load(); return l?.state === 'failed' ? l.status : 0; }
  protected failed() { const l = this.load(); return l?.state === 'failed' ? l.said : ''; }
  protected gone() { const l = this.load(); return l?.state === 'failed' ? l.field : undefined; }
  protected quiet() { return !this.period() || this.tile().report?.definition.date === '-' ? t('dash.nothing_show', 'Nothing to show') : t('dash.nothing', 'Nothing {period}', { period: lower(this.period()) }); }
  protected ofQuota(a: Answer) {
    return t('dash.of_quota', '{share} of a {target} quota', { share: pct(Number(a.totals?.values[0] ?? 0) / a.target!), target: this.reports.figure(a.target, 'currency', true) });
  }
  protected quotasOf(a: Answer) {
    return t('dash.quotas', 'Quotas for {period, lower}: {people}, added up.', { period: this.period(), people: list((a.quotas ?? []).map(q => t('dash.quota_of', '{name} {amount}', { name: q.name, amount: this.reports.figure(q.amount, 'currency', true) }))) });
  }
  protected foot(): [string, string] | undefined {
    const a = this.answer()!, k = this.kind();
    if (a.kind || k === 'number' || (k === 'line' && !a.columns)) return undefined;
    if (a.values.length > 1 && a.totals?.values[1] != null && !unadded(a, 1)) return [a.values[1].label, this.reports.figure(a.totals.values[1], a.values[1].kind)];
    return a.values.length && a.values[0].fn !== 'count' ? [nouns(a), num(a.count)] : undefined;
  }
}
