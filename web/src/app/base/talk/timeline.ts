import { NgComponentOutlet } from '@angular/common';
import { Component, ElementRef, computed, effect, inject, input, signal, untracked, viewChild } from '@angular/core';
import { RouterLink } from '@angular/router';
import { Toasts } from '../../ui';
import { again } from '../again';
import { Api, Field, Rec, refusal } from '../api';
import { called, moment, span, when } from '../format';
import { t } from '../i18n';
import { Agent, Face, FileMark, Glyph, Late, StageMark, TaskMark, Tile, Was, glyphFor } from '../marks/marks';
import { Pop } from '../marks/pop';
import { State } from '../marks/state';
import { RecordApi } from '../record/api';
import type { RecordKind } from '../record/kind';
import { Item, keyOf, who } from './kind';
import { linked } from './linked';

@Component({
  selector: 'app-timeline',
  imports: [Agent, Face, FileMark, Glyph, Late, NgComponentOutlet, Pop, RouterLink, StageMark, State, TaskMark, Tile, Was],
  template: `
    @if (failed(); as text) {
      <app-state m="failed" tone="bad" [line]="text" [small]="true"><button type="button" class="btn sm" (click)="load()"><app-i m="refresh" [s]="16" />{{ t('common.try_again', 'Try again') }}</button></app-state>
    } @else if (!talk().past()) {
      <div class="tl-bone" role="status" [attr.aria-label]="t('common.loading', 'Loading')">
        @for (w of [46, 72, 58]; track w) {<span class="tl-i"><span class="skel sq round"></span><span class="skel" [style.width.%]="w"></span></span>}
      </div>
    } @else {
      @if (coming().length || empty()) {
        <p class="tl-h">{{ t('timeline.next', 'Next') }}</p>
        <ol class="tl" [attr.aria-label]="t('timeline.next', 'Next')">
          @for (i of coming(); track i.key) {
            @if (i.part; as part) {<ng-container *ngComponentOutlet="part; inputs: { item: i, kind: kind(), last: $last }" />} @else {
              <li class="tl-i" [class.end]="$last" [class.fresh]="i.fresh" [class.isdone]="i.done">
                <span class="tl-n"><app-i [m]="i.glyph" /></span>
                <div class="tl-t">
                  @if (i.tick && may()) {<button type="button" class="tkb" [attr.aria-label]="t('timeline.tick', 'Done: {title}', { title: i.title })" [disabled]="i.done" (click)="complete(i)"><app-task [done]="!!i.done" /></button>}
                  <a class="x" [routerLink]="i.link"><b>{{ i.title }}</b></a>
                  @if (i.overdue) {<app-late>{{ i.time }}</app-late>} @else {<time>{{ i.time }}</time>}
                </div>
                @if (i.who || (i.via && !i.again) || i.meta?.length || i.beside || i.sort) {
                  <div class="tl-m">
                    @if (i.sort) {<span class="tl-k">{{ i.sort }}</span>}
                    @if (!i.again && i.via; as v) {<a class="via" [routerLink]="['/o', v.object, v.id]"><app-tile [object]="v.object" size="xs" />{{ v.name }}</a>}
                    @if (i.who) {<span class="who"><app-face [name]="i.who" size="sm" />{{ i.who }}</span>}
                    @for (m of i.meta; track m) {<span>{{ m }}</span>}
                    @if (i.beside; as part) {<ng-container *ngComponentOutlet="part; inputs: { item: i, kind: kind(), past: false }" />}
                  </div>
                }
              </li>
            }
          } @empty {
            <li class="tl-none"><span class="nonext">{{ t('timeline.no_next', 'No next step') }}</span></li>
          }
        </ol>
      }
      @if (talk().offers(); as part) {<ng-container *ngComponentOutlet="part; inputs: { kind: kind() }" />}
      <div class="tl-h"><span>{{ t('timeline.earlier', 'Earlier') }}</span>
        <span class="tl-f" role="group" [attr.aria-label]="t('timeline.show_only', 'Show only')">
          <app-i m="filters" [s]="14" class="tl-fg" [title]="t('timeline.show_only', 'Show only')" />
          @if (talk().narrow(); as n) {<button type="button" class="tl-own" [class.on]="own()" [attr.aria-pressed]="own()" (click)="own.set(!own()); reread()"><app-i [m]="n.glyph" [s]="16" /><span>{{ n.word }}</span>@if (own()) {<app-i m="remove" [s]="12" [b]="true" />}</button>}
          @for (k of filters(); track k.key) {
            <button type="button" [class.on]="only() === k.key" [attr.aria-pressed]="only() === k.key" (click)="only.set(only() === k.key ? '' : k.key); reread()"><app-i [m]="k.glyph" [s]="16" /><span>{{ k.word }}</span>@if (only() === k.key) {<app-i m="remove" [s]="12" [b]="true" />}</button>
          }
        </span>
      </div>
      <ol class="tl" [attr.aria-label]="t('timeline.earlier', 'Earlier')">
        @for (i of past(); track i.key) {
          @if (i.part; as part) {<ng-container *ngComponentOutlet="part; inputs: { item: i, kind: kind(), last: $last }" />} @else {
          <li class="tl-i" [class.end]="$last" [class.fresh]="i.fresh" [class.chg]="i.kind === 'change'">
            @if (i.agent) {<span class="tl-n plain"><app-agent /></span>} @else {<span class="tl-n"><app-i [m]="i.glyph" /></span>}
            <div class="tl-t">
              @if (i.tick) {<app-task [done]="true" />}
              <span class="x" [class.whole]="i.whole">
                @if (i.stages; as st) {
                  <span class="stagechange"><span class="stage"><app-stage [n]="api.dashes(st[0])" />{{ i.old }}</span><app-i m="then" [s]="12" [b]="true" /><span class="stage"><app-stage [n]="api.dashes(st[1])" /><b>{{ i.now }}</b></span></span>
                } @else if (i.label) {
                  <span class="meta">{{ i.label }}</span>@if (i.old != null) {<app-was [old]="i.old">{{ i.now }}</app-was>} @else {<b>{{ i.now }}</b>}
                } @else if (i.link) {
                  <a [routerLink]="i.link"><b>{{ i.title }}</b></a>
                } @else {
                  <b>{{ i.title }}</b>@if (i.tail) {, {{ i.tail }}}@if (i.quiet) {&ngsp;<span class="meta">{{ i.quiet }}</span>}
                }
              </span>
              <time>{{ i.time }}</time>
              @if (i.own && editing() !== i.key) {<button type="button" class="tl-more" #im aria-haspopup="menu" [attr.aria-label]="t('timeline.edit_or_delete', 'Edit or delete')" (click)="acting.set(i); itemMenu.toggle(im)"><app-i m="more" [s]="16" /></button>}
              @else if (i.more; as part) {<ng-container *ngComponentOutlet="part; inputs: { item: i, kind: kind() }" />}
            </div>
            @if (i.by || (i.via && !i.again) || i.undo || i.beside || i.sort || i.files?.length) {
              <div class="tl-m">
                @if (i.sort) {<span class="tl-k">{{ i.sort }}</span>}
                @if (!i.again && i.via; as v) {<a class="via" [routerLink]="['/o', v.object, v.id]"><app-tile [object]="v.object" size="xs" />{{ v.name }}</a>}
                @if (i.by) {<span>{{ i.by }}</span>}
                @for (f of i.files; track $index) {@if (f.url) {<a class="tl-out" [href]="f.url" target="_blank" rel="noopener noreferrer"><app-file [name]="f.name" />{{ f.name }}<app-i m="out" [s]="12" /></a>} @else {<span class="tl-out"><app-file [name]="f.name" />{{ f.name }}</span>}}
                @if (i.beside; as part) {<ng-container *ngComponentOutlet="part; inputs: { item: i, kind: kind(), past: true }" />}
                @if (i.undo && may()) {<button type="button" class="undo" (click)="undo(i)"><app-i m="undo" [s]="14" />{{ t('common.undo', 'Undo') }}</button>}
              </div>
            }
            @if (editing() === i.key) {
              <form class="tl-ed" [attr.aria-label]="t('timeline.edit_words', 'Change what it says')" (submit)="$event.preventDefault(); saveWords(i, box.value)" (keydown.escape)="$event.stopPropagation(); edit()">
                <textarea #box rows="3" [attr.aria-label]="t('timeline.words', 'What it says')" [value]="i.words ?? ''" (keydown.meta.enter)="saveWords(i, box.value)" (keydown.control.enter)="saveWords(i, box.value)"></textarea>
                <div class="pop-f"><button type="button" class="btn quiet sm" (click)="edit()">{{ t('common.cancel', 'Cancel') }}</button><button class="btn primary sm" [disabled]="i.kind === 'note' && !box.value.trim()">{{ t('common.save', 'Save') }}</button></div>
              </form>
            } @else if (i.body || i.subject) {
              <div class="tl-b" [class.inote]="i.internal">
                @if (i.internal) {<app-i m="internal" [s]="14" />}
                @if (i.subject) {<span class="s">{{ i.subject }}</span>}
                <span class="tl-x" [class.open]="opened().has(i.key)" (click)="open(i.key)">@for (p of i.body; track $index) {@if (p.at) {<span class="at">{{ p.text }}</span>} @else if (p.path) {<a [routerLink]="p.path">{{ p.text }}</a>} @else if (p.href) {<a [href]="p.href" target="_blank" rel="noopener noreferrer">{{ p.text }}</a>} @else {{{ p.text }}}}</span>
              </div>
            }
          </li>
          }
        } @empty {
          <li class="tl-none meta">{{ t('timeline.none', 'Nothing here yet') }}</li>
        }
      </ol>
      <div #end class="tl-end">@if (more()) {<span class="dots" role="status" [attr.aria-label]="t('timeline.more', 'Loading more')"><i></i><i></i><i></i></span>}</div>
      <app-pop #itemMenu role="menu" align="right">
        <button type="button" role="menuitem" (click)="itemMenu.close(); edit(acting()!)"><app-i m="edit" [s]="18" />{{ t('common.edit', 'Edit') }}</button>
        <hr />
        <button type="button" role="menuitem" (click)="itemMenu.close(); remove(acting()!)"><app-i m="delete" [s]="18" />{{ t('common.delete', 'Delete') }}</button>
      </app-pop>
    }
  `,
})
export class TimelineOf {
  readonly kind = input.required<RecordKind>();
  readonly asked = input(false);
  protected readonly api = inject(Api);
  private readonly records = inject(RecordApi);
  private readonly toasts = inject(Toasts);
  protected readonly t = t;
  protected readonly talk = computed(() => this.kind().talk);
  protected readonly page = computed(() => this.kind().page);
  protected readonly may = computed(() => this.page().may());
  private readonly rec = computed(() => this.page().rec()!);
  private readonly object = computed(() => this.page().object());
  private readonly id = computed(() => this.rec()['id'] as number);
  private readonly end = viewChild<ElementRef<HTMLElement>>('end');

  protected readonly failed = signal('');
  protected readonly only = signal('');
  protected readonly own = signal(false);
  protected readonly more = signal(false);
  protected readonly opened = signal(new Set<string>());
  protected readonly acting = signal<Item | undefined>(undefined);
  protected readonly editing = signal('');
  private readonly after = signal('');
  private readonly had = signal<Set<string> | undefined>(undefined);
  private readonly done = signal(new Set<string>());
  private readonly gone = signal(new Set<string>());
  private loads = 0;

  protected readonly filters = computed(() => this.talk().filters());
  private readonly lines = computed(() => {
    const had = this.had(), fresh = (key: string) => !!had && !had.has(key);
    return this.talk().lines({ view: (r, next = false) => ({ ...(r['kind'] === 'change' ? this.change(r) : this.said(r)), fresh: fresh(keyOf(r)), link: next ? ['/o', r['kind'], r['id']] : undefined }), fresh: r => fresh(keyOf(r)) });
  });
  protected readonly coming = computed(() => this.once(this.lines().next).map(i => (this.done().has(i.key) ? { ...i, done: true } : i)));
  protected readonly past = computed(() => {
    const r = this.rec(), by = who(r['created_by.name'], r['created_by'], this.api.me()?.id), items = this.once(this.lines().past).filter(i => !this.gone().has(i.key));
    if (this.after() || (this.only() && this.only() !== 'change') || !r['created_at']) return items;
    return [...items, { key: 'made', id: 0, kind: 'made', glyph: 'add', title: t('timeline.created', 'Created'), time: moment(r['created_at']), by: by && !this.api.cat()?.alone ? by : undefined } as Item];
  });
  protected readonly empty = computed(() => !this.only() && this.may() && !this.asked() && this.rec()['next_step'] === null && !this.api.closed(this.object(), this.rec()));

  constructor() {
    effect(() => {
      this.kind();
      untracked(() => { this.only.set(''); this.own.set(false); this.load(); });
    });
    const live = again(() => this.load(true));
    const stop = this.api.onChange((object, id) => { if (this.talk().hears.includes(object) || (object === this.object() && (!id || id === this.id()))) live(); });
    effect(onCleanup => onCleanup(stop));
    effect(onCleanup => {
      const end = this.end()?.nativeElement;
      if (!end) return;
      const seen = new IntersectionObserver(([e]) => e.isIntersecting && this.older(), { rootMargin: '400px' });
      seen.observe(end);
      onCleanup(() => seen.disconnect());
    });
  }

  private read(after = '') { return this.records.timeline(this.object(), this.id(), this.filters().find(k => k.key === this.only())?.kinds, after, this.own()); }
  protected reread() { this.talk().past.set(undefined); this.load(); }

  async load(live = false) {
    const mine = ++this.loads, talk = this.talk();
    this.failed.set('');
    try {
      const got = await this.read();
      await talk.reads(got.past);
      if (mine !== this.loads) return;
      const was = talk.past(), again = live && !!was;
      this.had.set(again ? new Set([...was, ...talk.next()].map(keyOf)) : undefined);
      this.done.set(new Set());
      this.gone.set(new Set());
      const keys = new Set(got.past.map(keyOf)), edge = got.after ? ((got.past.at(-1)?.['at'] as string | undefined) ?? '') : undefined;
      if (!again) this.after.set(got.after ?? '');
      talk.next.set(got.next);
      talk.past.set(!again || edge === undefined ? got.past : [...got.past, ...was.filter(r => !keys.has(keyOf(r)) && r['at'] <= edge)]);
    } catch (e) {
      if (mine === this.loads && !talk.past()) this.failed.set(refusal(e).lines[0].text);
    }
  }

  private async older() {
    if (!this.after() || this.more()) return;
    const mine = this.loads;
    this.more.set(true);
    try {
      const got = await this.read(this.after());
      if (mine !== this.loads) return;
      this.had.set(undefined);
      this.after.set(got.after ?? '');
      this.talk().past.update(all => [...all!, ...got.past]);
    } finally {
      this.more.set(false);
    }
  }

  private once(items: Item[]): Item[] {
    const self = this.talk().narrow() ? { id: this.id(), object: this.object(), name: this.page().title() } : undefined;
    const out = items.map((i, n) => (!i.via && self && items[n - 1]?.via ? { ...i, via: self } : i));
    return out.map((i, n) => ({ ...i, again: !!i.via && out[n - 1]?.via?.id === i.via.id }));
  }

  protected open(key: string) { this.opened.update(s => new Set(s).add(key)); }

  private value(f: Field | undefined, v: any, name?: string): string {
    if (v == null || v === '') return t('timeline.empty', 'empty');
    if (name) return name;
    if (!f) return String(v);
    const kind = this.api.kind(f);
    if (kind === 'currency') return this.api.money(+v);
    if (kind === 'date' || kind === 'datetime') return when(String(v));
    if (kind === 'checkbox') return v === '1' || v === 1 || v === true ? t('common.yes', 'Yes') : t('common.no', 'No');
    if (kind === 'percent') return `${v}%`;
    return f.values?.find(x => x.value === v)?.label ?? String(v);
  }

  private change(r: Rec): Item {
    const f = this.api.field(this.object(), r['field']), stage = f?.type === 'stage', path = stage && this.api.isPath(this.api.pipeline(this.object())), event = r['event'] as string;
    const through = r['through'] as string | null, by = who(r['changed_by.name'], r['changed_by'], this.api.me()?.id), changed = event === 'changed', answer = event === 'approval';
    const said: Record<string, string> = { created: t('timeline.created', 'Created'), deleted: t('timeline.deleted', 'Deleted'), restored: t('timeline.restored', 'Restored'), merged: t('timeline.merged', 'Merged'), unmerged: t('timeline.unmerged', 'Unmerged'), converted: t('timeline.converted', 'Converted') };
    const word = changed ? (f?.label ?? r['label'] ?? t('timeline.changed', 'Changed')) : answer ? (r['old_value'] === 'approved' ? t('timeline.approved', 'Approved') : t('timeline.declined', 'Declined')) : (said[event] ?? event);
    return {
      key: keyOf(r), id: r['id'], kind: 'change', agent: !!through, time: moment(r['at']), title: word, undo: !!r['can_undo'],
      glyph: stage ? glyphFor(this.object()) : r['field']?.startsWith('owner') ? 'owner' : f && this.api.kind(f).startsWith('date') ? 'date' : changed ? 'edit' : answer ? 'ask' : event === 'deleted' ? 'delete' : event === 'merged' ? 'merge' : 'undo',
      stages: path && r['old_value'] != null && r['new_value'] != null ? [+r['old_value'], +r['new_value']] : undefined,
      label: word, old: changed ? this.value(f, r['old_value'], r['old_value.name']) : undefined, now: changed ? this.value(f, r['new_value'], r['new_value.name']) : answer && r['new_value'] ? t('list.quoted', '“{q}”', { q: r['new_value'] }) : '',
      by: through ? t('timeline.through', '{name}, through {agent}', { name: by || t('timeline.someone', 'Someone'), agent: through }) : this.api.cat()?.alone ? undefined : by || undefined,
    };
  }

  private said(r: Rec): Item {
    const me = this.api.me(), author = who(r['created_by.name'], r['created_by'], me?.id), names = (r['mentions'] as { name: string }[] | null ?? []).map(m => '@' + m.name), note = r['kind'] === 'note';
    const split = names.length ? new RegExp(`(${names.map(n => n.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')).join('|')})`) : undefined, ours = globalThis.location?.origin + '/';
    const body = r['body'] ? (split ? String(r['body']).split(split) : [String(r['body'])]).filter(Boolean)
      .flatMap(text => (names.includes(text) ? [{ text, at: true }] : linked(text).flatMap(p => {
        const path = p.href?.startsWith(ours) ? p.href.slice(ours.length - 1) : undefined;
        return p.href && !path && p.text !== p.href ? [{ text: p.text + ': ' }, { text: p.href, href: p.href }] : [{ text: p.text, href: p.href, path }];
      }))) : undefined;
    const length = r['duration_seconds'] ? span(r['duration_seconds'] / 60) : '', named = !note && r['subject'];
    return {
      key: keyOf(r), id: r['id'], kind: r['kind'], glyph: 'note', words: String(r['body'] ?? ''), body, via: r['via'] && { ...r['via'], name: called(r['via'].name) },
      own: this.may() && r['created_by'] != null && (r['created_by'] === me?.id || !!me?.is_admin), title: named ? r['subject'] : author || t('timeline.someone', 'Someone'),
      subject: note ? r['subject'] : undefined, time: length ? `${when(r['at'])} · ${length}` : moment(r['at']),
      by: r['through'] && author ? t('timeline.through', '{name}, through {agent}', { name: author, agent: r['through'] }) : named && author && !this.api.cat()?.alone ? author : undefined,
    };
  }

  protected async complete(i: Item) {
    this.done.update(s => new Set(s).add(i.key));
    try {
      await i.tick!();
      setTimeout(() => { this.load(true); this.page().load(); }, 450);
    } catch (e) {
      this.done.set(new Set());
      this.refused(e);
    }
  }

  protected edit(i?: Item) {
    this.editing.set(i?.key ?? '');
    this.page().replying.set(!!i);
    if (i) setTimeout(() => document.querySelector<HTMLTextAreaElement>('.tl-ed textarea')?.focus());
  }
  protected async saveWords(i: Item, words: string) {
    if (i.kind === 'note' && !words.trim()) return;
    try {
      await this.records.changeActivity(i.id, { body: words });
      this.edit();
      this.load(true);
    } catch (e) { this.refused(e); }
  }
  protected async remove(i: Item) {
    this.gone.update(s => new Set(s).add(i.key));
    try {
      await this.records.deleteActivity(i.id);
      this.toasts.show(this.talk().deleted(i), {
        undo: async () => {
          await this.records.restoreActivity(i.id).catch(e => this.refused(e));
          this.load(true);
        },
      });
      this.page().load();
    } catch (e) {
      this.gone.set(new Set());
      this.refused(e);
    }
  }
  protected async undo(i: Item) {
    try {
      this.page().took(await this.records.undo(this.object(), this.id(), i.id));
      this.load(true);
    } catch (e) { this.refused(e); }
  }
  private refused(e: unknown) { this.toasts.show(refusal(e).lines.map(l => l.text).join(' ')); }
}
