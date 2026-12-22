import { Component, computed, inject, signal } from '@angular/core';
import { RouterLink } from '@angular/router';
import { Api, refusal } from '../api';
import { num } from '../format';
import { Glyph, Info, Tile, hueOf } from '../marks/marks';
import { SetupApi, Storage, bytes, near, share, used } from './api';
import { t } from '../i18n';

@Component({
  selector: 'app-setup-storage',
  imports: [Glyph, Info, RouterLink, Tile],
  template: `
    <header class="su-head"><h1>{{ t('setup.page.storage', 'Storage') }}</h1><app-info [text]="t('storage.about', 'The room is what this app’s plan at llocal holds. Records live in one file; files people attach are kept once each, however many records hold them. A thousand kept mail messages take about 2.3 MB: their words only, while formatted mail and attachments stay at Google or Microsoft unless saved to a record.')" /></header>
    @if (failed()) {
      <div class="state" role="alert"><span class="lg"><app-i m="failed" [s]="24" /></span><h2>{{ t('storage.failed', 'Storage didn’t load') }}</h2><p>{{ failed() }}</p><button type="button" class="btn" (click)="load()"><app-i m="refresh" [s]="18" />{{ t('common.try_again', 'Try again') }}</button></div>
    } @else if (!s()) {
      <div class="stores" role="status" [attr.aria-label]="t('common.loading', 'Loading')">@for (c of [0, 1]; track c) {<div class="card store"><span class="skel" style="width:30%;height:32px"></span><span class="skel" style="width:100%;height:10px"></span>@for (r of [0, 1, 2, 3]; track r) {<span class="skel" [style.width.%]="30 + r * 6"></span>}</div>}</div>
    } @else {
      <div class="stores">
      <section class="card store" [class.near]="p() >= 80" [class.full]="p() >= 100">
        <p class="store-n"><b>{{ bytes(used()) }}</b>&ngsp;<span class="meta">{{ bounded() ? t('storage.used_of_room', 'used of {room}', { room: bytes(room()) }) : t('storage.used', 'used') }}</span>@if (bounded()) {<span class="grow"></span><span class="store-p">{{ p() }}%</span>}</p>
        @if (bounded()) {<span class="store-bar" role="img" [attr.aria-label]="t('storage.used_of', '{used} used of {room}', { used: bytes(used()), room: bytes(room()) })"><i class="s-db" [style.width.%]="part(s()!.database_bytes)"></i><i class="s-fs" [style.width.%]="part(s()!.files_bytes)"></i></span>}
        <ul class="store-k" [attr.aria-label]="t('storage.takes', 'What takes the room')">
          <li><i class="s-db"></i><span>{{ t('launcher.records', 'Records') }}</span><b>{{ bytes(s()!.database_bytes) }}</b></li>
          <li><i class="s-fs"></i><span>{{ t('storage.attached', '{n, plural, one {# file attached} other {# files attached}}', { n: s()!.files }) }}</span><b>{{ bytes(s()!.files_bytes) }}</b></li>
          @if (bounded()) {<li><i></i><span>{{ t('storage.free', 'Free') }}</span><b>{{ bytes(room() - used()) }}</b></li>}
        </ul>
        @if (p() >= 80) {
          <div class="store-warn" role="status"><p><app-i m="late" [s]="18" [b]="true" /><b>{{ p() >= 100 ? t('storage.full', 'Full: nothing new can be saved') : t('storage.near', 'Nearly full') }}</b></p><a class="btn sm" routerLink="/setup/bin">{{ t('storage.empty_bin', 'Empty the Recycle Bin') }}</a><a class="btn sm primary" href="/_llocal/app" target="_blank">{{ t('storage.larger', 'A larger plan') }}<app-i m="out" [s]="14" [b]="true" /></a></div>
        }
      </section>
      @if (mix().length) {
        <section class="card store" [attr.aria-label]="t('storage.by_object', 'The records, by object')">
          <p class="store-n"><b>{{ num(records()) }}</b>&ngsp;<span class="meta">{{ t('storage.records', '{n, plural, one {record} other {records}}', { n: records() }) }}</span></p>
          <span class="store-mix" role="img" [attr.aria-label]="t('storage.by_object_bar', 'Records by object')">@for (m of mix(); track m.name) {<i [class.hued]="m.hue != null" [style.--h]="m.hue" [style.flex-grow]="m.n" [title]="m.label + ': ' + m.n"></i>}</span>
          <ul class="store-o">@for (m of mix(); track m.name) {<li><app-tile [object]="m.name" size="xs" /><span>{{ m.label }}</span><b>{{ num(m.n) }}</b></li>}</ul>
        </section>
      }
      </div>
    }
  `,
})
export class SetupStorage {
  protected readonly t = t;
  private readonly api = inject(Api);
  private readonly setup = inject(SetupApi);
  protected readonly bytes = bytes;
  protected readonly num = num;
  protected readonly s = signal<Storage | undefined>(undefined);
  private readonly counts = computed(() => (this.s()?.objects ?? []).map(o => ({ name: o.object, label: o.label, n: o.count })));
  protected readonly failed = signal('');
  protected readonly used = computed(() => (this.s() ? used(this.s()!) : 0));
  protected readonly room = computed(() => this.s()?.room_bytes ?? 0);
  protected readonly p = computed(() => (this.s() ? share(this.s()!) : 0));
  protected readonly bounded = computed(() => !!this.s() && near(this.s()!));
  protected readonly records = computed(() => this.counts().reduce((n, c) => n + c.n, 0));
  protected readonly mix = computed(() => this.counts().filter(c => c.n).sort((a, b) => b.n - a.n).map(c => ({ ...c, hue: hueOf(c.name) })));

  constructor() {
    if (this.api.browser) this.load();
  }
  protected part(n: number) { return Math.max(n ? 0.6 : 0, (n / this.room()) * 100); }
  protected async load() {
    this.failed.set('');
    try {
      this.s.set(await this.setup.storage());
    } catch (e) {
      this.failed.set(refusal(e).lines[0].text);
    }
  }
}
