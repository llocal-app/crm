import { Component, ViewEncapsulation, computed, inject, signal } from '@angular/core';
import { Title } from '@angular/platform-browser';
import { appName } from './base/shell/app';
import { Api, refusal } from './base/api';
import { Face, Glyph, Info } from './base/marks/marks';
import { SavedReply, sets, shared, worded } from './crm/saved';
import { State } from './base/marks/state';
import { Macro, Support } from './crm/support';
import { Shell } from './base/shell/shell';
import { t } from './base/i18n';

/**
 * Saved replies, in a place of their own: each the agent may use, who it is shared with in
 * words, what it sets when it is sent and how its words begin; made and changed here as in a
 * case's reply box, where they are used.
 */
@Component({
  selector: 'app-saved-replies',
  styleUrls: ['./crm/case.css', './crm/mailpages.css'],
  encapsulation: ViewEncapsulation.None,
  imports: [Face, Glyph, Info, SavedReply, State],
  template: `
    <header class="mp-head">
      <h1>{{ t('saved.title', 'Saved replies') }}</h1><app-info [text]="t('saved.about', 'Words an agent sends often, put into a case’s reply with Saved replies. One can also set the status, fields, a tag and who has the case when the reply is sent. Elsewhere they are called macros.')" />
      <span class="grow"></span>
      @if (all()?.length) {<button type="button" class="btn" (click)="editing.set({})"><app-i m="add" [s]="18" />{{ t('saved.new', 'New saved reply') }}</button>}
    </header>
    @if (failed(); as text) {
      <app-state m="failed" tone="bad" [line]="text"><button type="button" class="btn" (click)="load()"><app-i m="refresh" [s]="18" />{{ t('common.try_again', 'Try again') }}</button></app-state>
    } @else if (!all()) {
      <div class="card mp-bone" role="status" [attr.aria-label]="t('common.loading', 'Loading')">@for (w of [40, 64, 52]; track w) {<span class="skel" [style.width.%]="w"></span>}</div>
    } @else if (!all()!.length) {
      <app-state m="saved" [line]="t('saved.none', 'Words you send often, written once')"><button type="button" class="btn primary" (click)="editing.set({})"><app-i m="add" [s]="18" />{{ t('saved.new', 'New saved reply') }}</button></app-state>
    } @else {
      <input class="in sr-find" type="search" [attr.aria-label]="t('saved.find', 'Find a saved reply')" [placeholder]="t('saved.find', 'Find a saved reply')" #q (input)="words.set(q.value)" />
      <ul class="card sr-list" [attr.aria-label]="t('saved.title', 'Saved replies')">
        @for (m of found(); track m.id) {
          <li>
            @if (m.whose === 'mine') {<app-face [name]="api.me()?.name" size="sm" />} @else if (m.whose === 'team') {<app-face [name]="teams().get(m.team_id!) ?? ''" size="sm" [team]="true" />} @else {<span class="sr-all"><app-i m="everyone" [s]="18" /></span>}
            <div class="sr-t">
              <b>{{ m.name }}</b>
              <span class="meta">@if (sets(api, m, teams()); as s) {{{ t('saved.shared_sets', '{whose} · sets {what}', { whose: shared(api, m, teams()), what: s }) }}} @else {{{ shared(api, m, teams()) }}}</span>
              @if (words_(m); as w) {<p class="sr-w">{{ w }}</p>}
            </div>
            @if (m.whose === 'mine' || api.me()?.is_admin) {<button type="button" class="btn quiet sm icon" [attr.aria-label]="t('saved.edit', 'Edit {name}', { name: m.name })" [title]="t('common.edit', 'Edit')" (click)="editing.set(m)"><app-i m="edit" [s]="16" /></button>}
          </li>
        } @empty {
          <li class="sr-none">{{ t('saved.no_match', 'No saved reply has these words') }}</li>
        }
      </ul>
    }
    @if (editing(); as e) {<app-saved-reply [macro]="e" (closed)="editing.set(undefined)" (saved)="editing.set(undefined); load()" />}
  `,
  styles: `
    .in.sr-find{width:min(100%,360px);margin-block-end:var(--space-3)}
    .sr-list{display:grid;padding:4px 0;margin:0;list-style:none}
    .sr-list>li{display:flex;align-items:flex-start;gap:12px;padding:12px var(--pad)}
    .sr-list>li+li{border-top:1px solid var(--rule)}
    .sr-t{flex:1;display:grid;gap:3px;min-width:0}
    .sr-t .meta{display:flex;flex-wrap:wrap;align-items:center;gap:4px}
    .sr-w{margin:2px 0 0;color:var(--ink-soft);overflow:hidden;text-overflow:ellipsis;white-space:nowrap}
    .sr-all{display:grid;place-items:center;color:var(--ink-mute)}
    .sr-list>li>:first-child{flex:none;width:28px;height:28px}
    .sr-none{color:var(--ink-mute)}
  `,
})
export class SavedReplies {
  protected readonly api = inject(Api);
  private readonly desk = inject(Support);
  protected readonly t = t;
  protected readonly sets = sets;
  protected readonly shared = shared;
  protected readonly all = signal<Macro[] | undefined>(undefined);
  protected readonly teams = signal(new Map<number, string>());
  protected readonly failed = signal('');
  protected readonly words = signal('');
  protected readonly editing = signal<Partial<Macro> | undefined>(undefined);
  protected readonly found = computed(() => {
    const q = this.words().trim().toLowerCase();
    return (this.all() ?? []).filter(m => !q || m.name.toLowerCase().includes(q) || m.actions.some(a => a.text?.toLowerCase().includes(q)));
  });

  constructor() {
    // Saved replies are the desk's: the Service app is open over them.
    inject(Shell).open('service');
    inject(Title).setTitle(`${t('saved.title', 'Saved replies')} · ${appName}`);
    this.load();
  }

  protected words_(m: Macro) { return worded(m.actions.filter(a => a.do === 'text').map(a => a.text).join(' ')); }

  protected async load() {
    this.failed.set('');
    try {
      const [all, teams] = await Promise.all([this.desk.macros(), this.api.cat()?.alone ? undefined : this.api.list('team', { fields: ['name'], limit: 200 })]);
      if (teams) this.teams.set(new Map(teams.records.map(x => [x['id'], x['name']])));
      this.all.set(all);
    } catch (e) {
      this.failed.set(refusal(e).lines[0].text);
    }
  }
}
