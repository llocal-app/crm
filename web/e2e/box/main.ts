import { HttpClient, provideHttpClient } from '@angular/common/http';
import { Component, computed, inject, signal } from '@angular/core';
import { bootstrapApplication } from '@angular/platform-browser';
import { provideRouter } from '@angular/router';
import { Api } from '../../src/app/base/api';
import type { Person } from '../../src/app/base/editor/editor';
import { Found, Later, Line, Picker, Sent } from '../../src/app/base/editor/line';
import { Read } from '../../src/app/base/editor/read';
import { useLanguage } from '../../src/app/base/i18n';
import { Manifest, defineApp } from '../../src/app/base/manifest';
import { Pictures } from '../../src/app/base/pictures/picture';
import { ready } from '../../src/app/base/pictures/shrink';
import { FileInfo, RecordApi } from '../../src/app/base/record/api';
import { ToastOutlet } from '../../src/app/ui';

// A page with nothing on it but the box, for box.spec.ts and emoji.spec.ts, which serve it beside a CRM that runs.
defineApp({ id: 'box', name: 'Box', noun: () => 'box', mark: 'chat', glyphs: [], words: {}, apps: {}, objects: {}, brings: {}, more: [], mine: [], setup: [], setupRoutes: async () => [], parts: {} } satisfies Manifest);

const channels = ['general', 'sales', 'menu-ideas', 'suppliers'], asked = new URLSearchParams(location.search);

@Component({
  selector: 'app-root',
  imports: [Line, Pictures, Read, ToastOutlet],
  styles: `:host{display:flex;flex-direction:column;height:100dvh;background:var(--surface)} nav{display:flex;gap:4px;padding:8px 16px;border-bottom:1px solid var(--rule)} ol{flex:1;display:grid;align-content:end;gap:12px;padding:16px;overflow:auto} app-line{margin:0 16px 16px}`,
  template: `
    <nav>@for (c of channels; track c) {<button type="button" class="btn quiet sm" [class.on]="c === place()" (click)="place.set(c)">#{{ c }}</button>}</nav>
    <ol>@for (m of said(); track $index) {<li><app-read [doc]="m.doc" [large]="true" />@if (picturesOf(m); as all) {@if (all.length) {<app-pictures [files]="all" />}}</li>}</ol>
    @if (api.me()) {
      <app-line #line [placeholder]="'Message #' + place()" [draft]="'channel:' + place()" [pickers]="pickers" [put]="put()" [later]="later" [enter]="enter" [first]="true" (send)="sent($event)" (typing)="typing.set(typing() + 1)" (keydown.arrowup)="line.bare() ? again(line) : undefined" />
    }
    <ui-toasts />
  `,
})
class Root {
  protected readonly api = inject(Api);
  private readonly records = inject(RecordApi);
  protected readonly channels = channels;
  protected readonly enter = asked.get('enter') === 'breaks' ? 'breaks' : 'sends';
  protected readonly place = signal(channels[0]);
  protected readonly said = signal<Sent[]>([]);
  protected readonly typing = signal(0);
  private readonly around = signal<ReturnType<RecordApi['around']> | undefined>(undefined);
  protected readonly later: Later[] = [{ key: 'tomorrow', label: 'Tomorrow at 9:00', glyph: 'wait', run: sent => this.sent(sent) }];
  private people: Person[] = [];
  private readonly companies = signal<{ id: number; name: string }[]>([]);
  protected readonly put = computed(() => this.around()?.put);
  protected readonly pickers: Picker[] = [
    { sign: '@', find: words => this.people.filter(p => p.name.toLowerCase().split(' ').some(w => w.startsWith(words.toLowerCase())) || p.name.toLowerCase().startsWith(words.toLowerCase())).slice(0, 8)
      .map((p): Found => ({ key: `${p.team ? 't' : 'p'}${p.id}`, label: p.name, person: p.name, team: p.team, puts: { type: 'mention', attrs: p.team ? { team: p.id } : { person: p.id } } })) },
    { sign: '#', find: words => asked.has('records') ? this.companies().filter(c => c.name.toLowerCase().startsWith(words.toLowerCase())).map(c => ({ key: `${c.id}`, label: c.name, glyph: 'chart-number', puts: { type: 'mention', attrs: { record: c.id } } })) : channels.filter(c => c.startsWith(words.toLowerCase())).map(c => ({ key: c, label: c, glyph: 'chart-number', puts: `#${c}` })) },
    { sign: '/', find: words => [['shrug', 'Adds a shrug'], ['remind', 'Reminds you']].filter(([c]) => c.startsWith(words)).map(([c, does]) => ({ key: c, label: `/${c}`, typed: does, puts: `/${c}` })) },
  ];

  constructor() {
    Object.assign(window, { box: { said: this.said, typing: this.typing, ready, useLanguage } });
    inject(HttpClient).get<{ records: { id: number; name: string }[] }>('/api/records/account?limit=20&fields=name').subscribe(async ({ records }) => {
      const [one] = records;
      this.companies.set(records);
      const around = this.records.around('account', one.id);
      this.people = await around.people!();
      this.around.set(around);
    });
  }
  protected picturesOf(m: Sent) { return m.files.flatMap(f => { const got = f.got(); return got?.shown ? [{ id: got.file, name: got.name, picture: got.picture } as FileInfo] : []; }); }
  protected sent(m: Sent) {
    if (m.plain.includes('no line')) return m.went(false);
    this.said.update(all => [...all, m]);
    m.went();
  }
  protected again(line: Line) { const last = this.said().at(-1); if (last) line.fill(last); }
}

bootstrapApplication(Root, { providers: [provideHttpClient(), provideRouter([])] });
