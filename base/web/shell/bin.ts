import { Component, ViewEncapsulation, inject, signal } from '@angular/core';
import { Api, Rec, refusal } from '../api';
import { RecordApi } from '../record/api';
import { brief, when } from '../format';
import { Glyph, Share, Tile } from '../marks/marks';
import { Toasts } from '../../ui';
import { t } from '../i18n';
import { State } from '../marks/state';

@Component({
  selector: 'app-bin',
  styleUrl: './bin.css',
  encapsulation: ViewEncapsulation.None,
  imports: [State, Glyph, Share, Tile],
  template: `
    <header class="phead"><h1>{{ t('route.bin', 'Recycle Bin') }}</h1>@if (rows()?.length; as n) {<span class="meta">{{ t('bin.to_restore', '{n, number} to restore', { n }) }}</span>}</header>
    @if (failed()) {
      <app-state m="failed" tone="bad" [line]="failed()!"><button type="button" class="btn" (click)="load()"><app-i m="refresh" [s]="18" />{{ t('common.try_again', 'Try again') }}</button></app-state>
    } @else if (!rows()) {
      <div class="sheet skel-t" role="status" [attr.aria-label]="t('common.loading', 'Loading')">@for (r of [0, 1, 2, 3, 4]; track r) {<div class="skel-r"><span class="skel sq"></span><span class="skel" [style.width.%]="24 + r * 5"></span><span class="skel" [style.width.%]="10"></span></div>}</div>
    } @else if (!rows()!.length) {
      <app-state m="bin" [line]="t('bin.empty', 'Nothing in the bin. What you delete waits here 30 days.')" />
    } @else {
      <div class="sheet">
        @for (r of rows(); track (r['kind'] ? 'a' : 'r') + r['id']) {
          <div class="binrow">
            @if (r['kind']) {
              <span class="b-g"><app-i [m]="r['kind'] === 'call' ? 'call' : r['kind'] === 'meeting' ? 'meeting' : 'note'" [s]="18" /></span>
              <span class="b-t"><b>{{ r['said'] || kindWord(r) }}</b><span class="meta">@if (r['on']; as on) {{{ t('bin.kind_on', '{kind} on {record}', { kind: kindWord(r), record: on.name }) }}} @else {{{ kindWord(r) }}}@if (!api.cat()?.alone) { · {{ r['deleted_by.name'] }}} · {{ when(r['deleted_at']) }}</span></span>
            } @else {
              <app-tile [object]="r['object']" />
              <span class="b-t"><b>{{ r['name'] }}</b><span class="meta">{{ api.object(r['object'])?.label }}@if (!api.cat()?.alone) { · {{ r['deleted_by.name'] }}} · {{ when(r['deleted_at']) }}</span></span>
            }
            <span class="b-left" [title]="t('bin.gone', 'Deleted for good {when}', { when: when(gone(r)) })"><app-share [p]="Math.round(left(r) / 30 * 100)" /><span class="meta">{{ t('bin.left', '{n}d left', { n: left(r) }) }}</span></span>
            @if (r['kind'] || api.object(r['object'])?.may?.delete) {<button type="button" class="btn sm" [attr.aria-label]="t('bin.restore_named', 'Restore {name}', { name: r['name'] ?? r['said'] })" (click)="restore(r)"><app-i m="undo" [s]="16" />{{ t('bin.restore', 'Restore') }}</button>}
          </div>
        }
      </div>
    }
  `,
})
export class Bin {
  protected readonly api = inject(Api);
  private readonly records = inject(RecordApi);
  private readonly toasts = inject(Toasts);
  protected readonly when = when;
  protected readonly Math = Math;
  protected readonly rows = signal<Rec[] | undefined>(undefined);
  protected readonly failed = signal('');
  protected readonly t = t;
  protected kindWord(r: Rec) { return ({ call: t('bin.call', 'Call'), meeting: t('bin.meeting', 'Meeting') } as Record<string, string>)[r['kind']] ?? t('bin.note', 'Note'); }

  constructor() {
    if (this.api.browser) this.load();
  }

  protected gone(r: Rec) { return new Date(new Date(r['deleted_at']).getTime() + 30 * 86_400_000).toISOString(); }
  protected left(r: Rec) { return Math.max(0, Math.ceil((new Date(this.gone(r)).getTime() - Date.now()) / 86_400_000)); }

  protected async load() {
    this.failed.set('');
    try {
      const [records, talk] = await Promise.all([this.records.bin(), this.records.activityBin()]);
      this.rows.set([...records, ...talk].sort((a, b) => String(b['deleted_at']).localeCompare(String(a['deleted_at']))));
    } catch (e) {
      this.failed.set(refusal(e).lines[0].text);
    }
  }

  protected async restore(r: Rec) {
    const before = this.rows();
    this.rows.update(rows => rows?.filter(x => x !== r));
    try {
      await (r['kind'] ? this.records.restoreActivity(r['id']) : this.api.restore(r['id']));
      this.toasts.show(t('bin.restored', 'Restored “{name}”', { name: brief(r['name'] ?? r['said']) }));
    } catch (e) {
      this.rows.set(before);
      this.toasts.show(refusal(e).lines.map(l => l.text).join(' '));
    }
  }
}
