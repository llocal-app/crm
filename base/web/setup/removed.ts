import { Component, computed, inject, input, signal } from '@angular/core';
import { RouterLink } from '@angular/router';
import { Api, Rec, refusal } from '../api';
import { brief, when } from '../format';
import { Count, Glyph, Tile } from '../marks/marks';
import { RecordApi } from '../record/api';
import { SetupApi, Waiting } from './api';
import { TypeMark, kindOf } from './types';
import { Toasts } from '../../ui';
import { own } from './kind';
import { t } from '../i18n';

@Component({
  selector: 'app-setup-removed',
  imports: [Count, Glyph, RouterLink, Tile, TypeMark],
  template: `
    <header class="su-head"><h1>{{ t('route.bin', 'Recycle Bin') }}</h1></header>
    <nav class="views om-tabs" [attr.aria-label]="t('route.bin', 'Recycle Bin')">
      <a [routerLink]="[]" [queryParams]="{ tab: null }" [class.on]="!fields()" [attr.aria-current]="!fields() ? 'page' : null">{{ t('launcher.records', 'Records') }}@if (bin()?.length; as n) {<app-count [n]="n >= 50 ? '50+' : n" />}</a>
      <a [routerLink]="[]" [queryParams]="{ tab: 'fields' }" [class.on]="fields()" [attr.aria-current]="fields() ? 'page' : null">{{ t('bin.fields_tab', 'Fields and objects') }}@if (rows()?.length; as n) {<app-count [n]="n" />}</a>
    </nav>
    @if (failed()) {
      <div class="state" role="alert"><span class="lg"><app-i m="failed" [s]="24" /></span><h2>{{ t('bin.failed', 'The Recycle Bin didn’t load') }}</h2><p>{{ failed() }}</p><button type="button" class="btn" (click)="load()"><app-i m="refresh" [s]="18" />{{ t('common.try_again', 'Try again') }}</button></div>
    } @else if (!shown()) {
      <div class="sheet" role="status" [attr.aria-label]="t('common.loading', 'Loading')">@for (r of [0, 1, 2]; track r) {<div class="skel-r"><span class="skel sq"></span><span class="skel" [style.width.%]="26 + r * 6"></span><span class="grow"></span><span class="skel" style="width:72px;height:24px"></span></div>}</div>
    } @else if (fields()) {
      @if (!rows()!.length) {
        <div class="state"><span class="lg"><app-i m="undo" [s]="24" /></span><h2>{{ t('bin.none', 'Nothing waiting') }}</h2><p>{{ t('bin.fields_why', 'A field or object you remove waits here 30 days, to restore.') }}</p></div>
      } @else {
        @for (g of fieldGroups(); track g.kind) {
          <h2 class="au-day rm-g">{{ g.label }}<span class="meta">{{ g.rows.length }}</span></h2>
          <ul class="sheet rmlist">
            @for (r of g.rows; track r.kind + r.id) {
              <li>
                @if (r.kind === 'field') {<app-tg [type]="r.type ?? 'text'" />} @else {<span class="su-o cu"><app-i m="custom" [s]="14" /></span>}
                <span class="rm-t"><b>{{ r.label }}</b><span class="meta">{{ r.kind === 'field' ? t('bin.field_on', '{type} on {objects}', { type: kindOf(r.type ?? 'text').label, objects: where(r.object) }) : t('bin.with_records', 'With every record') }}</span></span>
                <span class="rm-d meta" [title]="t('bin.goes_title', 'Goes for good {when}', { when: soon(r.goes_at) })">{{ t('bin.goes', 'Goes {when}', { when: soon(r.goes_at) }) }}</span>
                <button type="button" class="btn quiet sm rm-r" [attr.aria-label]="t('bin.restore_one', 'Restore {name}', { name: r.label })" (click)="restore(r)"><app-i m="undo" [s]="16" />{{ t('bin.restore', 'Restore') }}</button>
              </li>
            }
          </ul>
        }
      }
    } @else if (!bin()!.length) {
      <div class="state"><span class="lg"><app-i m="bin" [s]="24" /></span><h2>{{ t('bin.nothing', 'Nothing in the Recycle Bin') }}</h2><p>{{ t('bin.records_why', 'A record you delete waits here 30 days, to restore.') }}</p></div>
    } @else {
      @for (g of binGroups(); track g.object) {
        <h2 class="au-day rm-g"><app-tile [object]="g.object" size="xs" />{{ api.object(g.object)?.plural_label ?? g.object }}<span class="meta">{{ g.rows.length }}</span></h2>
        <ul class="sheet rmlist">
          @for (r of g.rows; track r['id']) {
            <li>
              <span class="rm-t"><b>{{ r['name'] }}</b><span class="meta">@if (!api.cat()?.alone && r['deleted_by.name']) {{{ r['deleted_by.name'] }} · }{{ t('bin.removed', 'removed {when}', { when: when(r['deleted_at']) }) }}</span></span>
              <span class="rm-d meta" [title]="t('bin.goes_title', 'Goes for good {when}', { when: when(goes(r['deleted_at'])) })">{{ t('bin.goes', 'Goes {when}', { when: when(goes(r['deleted_at'])) }) }}</span>
              <button type="button" class="btn quiet sm rm-r" [attr.aria-label]="t('bin.restore_one', 'Restore {name}', { name: r['name'] })" (click)="back(r)"><app-i m="undo" [s]="16" />{{ t('bin.restore', 'Restore') }}</button>
            </li>
          }
        </ul>
      }
    }
  `,
})
export class SetupRemoved {
  protected readonly t = t;
  readonly tab = input('');
  protected readonly api = inject(Api);
  private readonly setup = inject(SetupApi);
  private readonly records = inject(RecordApi);
  private readonly toasts = inject(Toasts);
  protected readonly when = when;
  protected readonly kindOf = kindOf;
  protected readonly rows = signal<Waiting[] | undefined>(undefined);
  protected readonly bin = signal<Rec[] | undefined>(undefined);
  protected readonly failed = signal('');
  protected readonly fields = computed(() => this.tab() === 'fields');
  protected readonly shown = computed(() => (this.fields() ? this.rows() : this.bin()));
  protected readonly fieldGroups = computed(() => [['field', t('formula.fields', 'Fields')], ['object', t('launcher.objects', 'Objects')]].map(([kind, label]) => ({ kind, label, rows: (this.rows() ?? []).filter(r => r.kind === kind) })).filter(g => g.rows.length));
  protected readonly binGroups = computed(() => {
    const by = new Map<string, Rec[]>();
    for (const r of this.bin() ?? []) by.set(r['object'], [...(by.get(r['object']) ?? []), r]);
    return [...by].map(([object, rows]) => ({ object, rows }));
  });

  constructor() {
    if (this.api.browser) this.load();
  }
  protected soon(at: string | null | undefined) { return when(at) || t('bin.soon', 'soon'); }
  protected goes(deleted: string) { return new Date(new Date(deleted).getTime() + 30 * 86_400_000).toISOString(); }
  protected where(object: string) { return object === own().shared?.name ? own().shared!.label() : this.api.object(object)?.plural_label ?? object; }
  protected async load() {
    this.failed.set('');
    try {
      const [rows, bin] = await Promise.all([this.setup.removed(), this.records.bin()]);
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
      this.toasts.show(t('bin.back', '“{name}” is back', { name: brief(r.label) }));
    } catch (e) {
      this.toasts.show(refusal(e).lines[0].text);
    }
  }
  protected async back(r: Rec) {
    const before = this.bin();
    this.bin.update(rows => rows?.filter(x => x !== r));
    try {
      await this.api.restore(r['id']);
      this.toasts.show(t('bin.restored', 'Restored “{name}”', { name: brief(r['name']) }));
    } catch (e) {
      this.bin.set(before);
      this.toasts.show(refusal(e).lines.map(l => l.text).join(' '));
    }
  }
}
