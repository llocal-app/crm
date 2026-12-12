import { Component, computed, inject, input, signal } from '@angular/core';
import { RouterLink } from '@angular/router';
import { Api, Rec, refusal } from './api';
import { when } from './crm/format';
import { Count, Glyph, Tile } from './crm/marks';
import { SetupApi, Waiting } from './setup-api';
import { TypeMark, kindOf } from './setup-types';
import { Toasts, quote } from './ui';

/**
 * Everything removed, in one place: the records in the Recycle Bin, and the fields and
 * objects taken out of Setup, which wait 30 days with their values and the day they go.
 * Restore brings any of them back in one press.
 */
@Component({
  selector: 'app-setup-removed',
  imports: [Count, Glyph, RouterLink, Tile, TypeMark],
  template: `
    <header class="su-head"><h1>Recycle Bin</h1></header>
    <nav class="views om-tabs" aria-label="Recycle Bin">
      <a [routerLink]="[]" [queryParams]="{ tab: null }" [class.on]="!fields()" [attr.aria-current]="!fields() ? 'page' : null">Records@if (bin()?.length; as n) {<crm-count [n]="n >= 50 ? '50+' : n" />}</a>
      <a [routerLink]="[]" [queryParams]="{ tab: 'fields' }" [class.on]="fields()" [attr.aria-current]="fields() ? 'page' : null">Fields and objects@if (rows()?.length; as n) {<crm-count [n]="n" />}</a>
    </nav>
    @if (failed()) {
      <div class="state" role="alert"><span class="lg"><crm-i m="failed" [s]="24" /></span><h2>The Recycle Bin didn’t load</h2><p>{{ failed() }}</p><button type="button" class="btn" (click)="load()"><crm-i m="refresh" [s]="18" />Try again</button></div>
    } @else if (!shown()) {
      <div class="sheet" role="status" aria-label="Loading">@for (r of [0, 1, 2]; track r) {<div class="skel-r"><span class="skel sq"></span><span class="skel" [style.width.%]="26 + r * 6"></span><span class="grow"></span><span class="skel" style="width:72px;height:24px"></span></div>}</div>
    } @else if (fields()) {
      @if (!rows()!.length) {
        <div class="state"><span class="lg"><crm-i m="undo" [s]="24" /></span><h2>Nothing waiting</h2><p>A field or object you remove waits here 30 days, to restore.</p></div>
      } @else {
        @for (g of fieldGroups(); track g.kind) {
          <h2 class="au-day rm-g">{{ g.label }}<span class="meta">{{ g.rows.length }}</span></h2>
          <ul class="sheet rmlist">
            @for (r of g.rows; track r.kind + r.id) {
              <li>
                @if (r.kind === 'field') {<app-tg [type]="r.type ?? 'text'" />} @else {<span class="su-o cu"><crm-i m="custom" [s]="14" /></span>}
                <span class="rm-t"><b>{{ r.label }}</b><span class="meta">{{ r.kind === 'field' ? kindOf(r.type ?? 'text').label + ' on ' + where(r.object) : 'With every record' }}</span></span>
                <span class="rm-d meta" [title]="'Goes for good ' + (when(r.goes_at) || 'soon')">Goes {{ when(r.goes_at) || 'soon' }}</span>
                <button type="button" class="btn quiet sm rm-r" [attr.aria-label]="'Restore ' + r.label" (click)="restore(r)"><crm-i m="undo" [s]="16" />Restore</button>
              </li>
            }
          </ul>
        }
      }
    } @else if (!bin()!.length) {
      <div class="state"><span class="lg"><crm-i m="bin" [s]="24" /></span><h2>Nothing in the Recycle Bin</h2><p>A record you delete waits here 30 days, to restore.</p></div>
    } @else {
      @for (g of binGroups(); track g.object) {
        <h2 class="au-day rm-g"><crm-tile [object]="g.object" size="xs" />{{ api.object(g.object)?.plural_label ?? g.object }}<span class="meta">{{ g.rows.length }}</span></h2>
        <ul class="sheet rmlist">
          @for (r of g.rows; track r['id']) {
            <li>
              <span class="rm-t"><b>{{ r['name'] }}</b><span class="meta">@if (!api.cat()?.alone && r['deleted_by.name']) {{{ r['deleted_by.name'] }} · }removed {{ when(r['deleted_at']) }}</span></span>
              <span class="rm-d meta" [title]="'Goes for good ' + when(goes(r['deleted_at']))">Goes {{ when(goes(r['deleted_at'])) }}</span>
              <button type="button" class="btn quiet sm rm-r" [attr.aria-label]="'Restore ' + r['name']" (click)="back(r)"><crm-i m="undo" [s]="16" />Restore</button>
            </li>
          }
        </ul>
      }
    }
  `,
})
export class SetupRemoved {
  readonly tab = input('');
  protected readonly api = inject(Api);
  private readonly setup = inject(SetupApi);
  private readonly toasts = inject(Toasts);
  protected readonly when = when;
  protected readonly kindOf = kindOf;
  protected readonly rows = signal<Waiting[] | undefined>(undefined);
  protected readonly bin = signal<Rec[] | undefined>(undefined);
  protected readonly failed = signal('');
  protected readonly fields = computed(() => this.tab() === 'fields');
  protected readonly shown = computed(() => (this.fields() ? this.rows() : this.bin()));
  /** What is removed, by kind: fields, then objects; the bin's records by their object. */
  protected readonly fieldGroups = computed(() => [['field', 'Fields'], ['object', 'Objects']].map(([kind, label]) => ({ kind, label, rows: (this.rows() ?? []).filter(r => r.kind === kind) })).filter(g => g.rows.length));
  protected readonly binGroups = computed(() => {
    const by = new Map<string, Rec[]>();
    for (const r of this.bin() ?? []) by.set(r['object'], [...(by.get(r['object']) ?? []), r]);
    return [...by].map(([object, rows]) => ({ object, rows }));
  });

  constructor() {
    if (this.api.browser) this.load();
  }
  /** The day a record in the bin goes for good: thirty days after it was deleted. */
  protected goes(deleted: string) { return new Date(new Date(deleted).getTime() + 30 * 86_400_000).toISOString(); }
  protected where(object: string) { return object === 'person' ? 'leads and contacts' : (this.api.object(object)?.plural_label ?? object).toLowerCase(); }
  protected async load() {
    this.failed.set('');
    try {
      const [rows, bin] = await Promise.all([this.setup.removed(), this.api.bin()]);
      this.rows.set(rows);
      this.bin.set(bin);
    } catch (e) {
      this.failed.set(refusal(e).lines[0].text);
    }
  }
  protected async restore(r: Waiting) {
    try {
      await (r.kind === 'field' ? this.setup.restoreField(r.id) : this.setup.restoreObject(r.object));
      this.rows.update(all => all!.filter(x => x !== r));
      this.toasts.show(`${quote(r.label)} is back`);
    } catch (e) {
      this.toasts.show(refusal(e).lines[0].text);
    }
  }
  /** A record comes back with what went with it; the row goes at once, and returns if the server refuses. */
  protected async back(r: Rec) {
    const before = this.bin();
    this.bin.update(rows => rows?.filter(x => x !== r));
    try {
      await this.api.restore(r['id']);
      this.toasts.show(`Restored ${quote(r['name'])}`);
    } catch (e) {
      this.bin.set(before);
      this.toasts.show(refusal(e).lines.map(l => l.text).join(' '));
    }
  }
}
