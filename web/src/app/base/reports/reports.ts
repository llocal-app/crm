import { Component, ViewEncapsulation, computed, inject, input, signal } from '@angular/core';
import { RouterLink } from '@angular/router';
import { Api, refusal } from '../api';
import { Glyph, Tile } from '../marks/marks';
import { Mini } from '../plots/mini';
import { SharedMark, Star } from '../share/share';
import { ChartKind, ReportsApi, Saved, chosen, stages } from './api';
import { t } from '../i18n';

type Load = { state: 'loading' } | { state: 'ready'; reports: Saved[] } | { state: 'failed'; said: string };

@Component({
  selector: 'app-reports',
  imports: [Glyph, Mini, RouterLink, SharedMark, Star, Tile],
  styleUrl: './reports.css',
  encapsulation: ViewEncapsulation.None,
  template: `
    <div class="rs-head">
      <h1>{{ t('route.reports', 'Reports') }}</h1>
      <label class="rs-q"><app-i m="search" [s]="18" /><input type="search" [placeholder]="t('report.find', 'Find a report')" [attr.aria-label]="t('report.find', 'Find a report')" #q (input)="typed.set(q.value)" /></label>
      <a class="btn" routerLink="/reports/new"><app-i m="new" [s]="18" />{{ t('report.new', 'New report') }}</a>
    </div>
    @switch (load().state) {
      @case ('loading') {
        <div class="rs-grid" role="status" [attr.aria-label]="t('common.loading', 'Loading')">@for (r of [0, 1, 2, 3, 4, 5, 6, 7]; track r) {<div class="card rs-card"><span class="mini bone"></span><span class="skel" [style.width.%]="50 + (r % 3) * 12"></span><span class="skel" [style.width.%]="34"></span></div>}</div>
      }
      @case ('failed') {
        <div class="card state" role="alert"><app-i m="failed" [s]="24" /><h2>{{ t('report.not_loaded', 'The reports didn’t load') }}</h2><p>{{ said() }}</p><div class="state-a"><button type="button" class="btn" (click)="read()"><app-i m="refresh" [s]="18" />{{ t('common.try_again', 'Try again') }}</button></div></div>
      }
      @case ('ready') {
        @for (g of groups(); track g.name) {
          <section class="rs-folder" [attr.aria-label]="g.name">
            <h2>{{ g.name }}<span class="meta">{{ g.reports.length }}</span></h2>
            <div class="rs-grid">
              @for (r of g.reports; track r.id) {
                <a class="card rs-card" [routerLink]="['/reports', r.id]">
                  <app-mini [kind]="kindOf(r)" [object]="r.object" />
                  <b>{{ r.name }}</b>
                  <span class="meta"><app-tile [object]="r.object" size="xs" />{{ about(r) }}<span class="grow"></span>@if (!r.template) {<app-shared [of]="r.shared" />}</span>
                  <app-star kind="report" [id]="r.id" [name]="r.name" [starred]="!!r.is_starred" (changed)="starred(r, $event)" />
                </a>
              }
            </div>
          </section>
        }
        @if (typed() && !groups().length) {
          <div class="card state"><app-i m="report" [s]="24" /><p>{{ t('report.none_called', 'No report is called “{name}”.', { name: typed() }) }}</p><div class="state-a"><a class="btn primary" routerLink="/reports/new">{{ t('report.new', 'New report') }}</a></div></div>
        }
      }
    }
  `,
})
export class Reports {
  protected readonly t = t;
  private readonly api = inject(Api);
  private readonly reports = inject(ReportsApi);
  protected readonly load = signal<Load>({ state: 'loading' });
  protected readonly typed = signal('');
  protected readonly said = computed(() => (this.load().state === 'failed' ? (this.load() as { said: string }).said : ''));

  protected readonly groups = computed(() => {
    const l = this.load(), q = this.typed().trim().toLowerCase();
    if (l.state !== 'ready') return [];
    const found = l.reports.filter(r => r.name.toLowerCase().includes(q));
    const names = [...new Set(found.filter(r => r.folder).map(r => r.folder))];
    const own = found.filter(r => !r.folder && r.is_mine), others = found.filter(r => !r.folder && !r.is_mine), starred = found.filter(r => r.is_starred);
    return [...(starred.length ? [{ name: t('report.starred', 'Starred'), reports: starred }] : []), ...(own.length ? [{ name: t('setup.group_yours', 'Yours'), reports: own }] : []), ...(others.length ? [{ name: t('report.with_you', 'Shared with you'), reports: others }] : []), ...names.map(name => ({ name, reports: found.filter(r => r.folder === name) }))];
  });

  constructor() {
    if (this.api.browser) this.read();
  }

  protected async read() {
    this.load.set({ state: 'loading' });
    try {
      this.load.set({ state: 'ready', reports: (await this.reports.list()).reports });
    } catch (e) {
      this.load.set({ state: 'failed', said: refusal(e).lines.map(l => l.text).join(' ') });
    }
  }

  protected starred(r: Saved, on: boolean) { this.load.update(l => (l.state === 'ready' ? { ...l, reports: l.reports.map(x => (x.id === r.id ? { ...x, is_starred: on } : x)) } : l)); }

  protected kindOf(r: Saved): ChartKind {
    const own = this.reports.kinds().find(k => k.name === r.definition.kind);
    if (own) return own.chart;
    const d = r.definition, first = d.rows?.[0] ? this.reports.field(d, d.rows[0].field) : undefined;
    if (!d.chart && first && ['date', 'datetime'].includes(this.api.kind(first.field)) && d.rows![0].by !== 'age') return 'line';
    return chosen(d, undefined, this.api);
  }

  protected about(r: Saved) {
    const d = r.definition, object = this.api.object(d.object)?.plural_label ?? d.object, beside = d.with === 'history' ? stages() : this.reports.beside(d)?.label;
    return beside ? t('report.with', '{object} with {beside, lower}', { object, beside }) : object;
  }
}
