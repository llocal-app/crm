import { NgComponentOutlet, NgTemplateOutlet } from '@angular/common';
import { Component, ElementRef, computed, effect, inject, input, signal, untracked, viewChild } from '@angular/core';
import { toSignal } from '@angular/core/rxjs-interop';
import { ActivatedRoute, RouterLink } from '@angular/router';
import { map } from 'rxjs';
import { Toasts } from '../../ui';
import { again } from '../again';
import { Api, Field, Rec, refusal } from '../api';
import { Doc, blank, fromText, isDoc } from '../editor/doc';
import { draft, draftOf, drafted, undraft } from '../editor/draft';
import { Editor } from '../editor/editor';
import { Read } from '../editor/read';
import { Emoji } from '../emoji/emoji';
import { called, doer, list, moment, span, when } from '../format';
import { t } from '../i18n';
import { LinkedApi } from '../linked/api';
import { Agent, Face, FileMark, Glyph, Late, StageMark, TaskMark, Tile, Was, glyphFor } from '../marks/marks';
import { Pop } from '../marks/pop';
import { State } from '../marks/state';
import { Reaction, RecordApi } from '../record/api';
import type { RecordKind } from '../record/kind';
import { Item, keyOf, who, withReplies } from './kind';
import { linked } from './linked';
import { Reactions } from './reactions';

@Component({
  selector: 'app-timeline',
  imports: [Agent, Editor, Emoji, Face, FileMark, Glyph, Late, NgComponentOutlet, NgTemplateOutlet, Pop, Reactions, Read, RouterLink, StageMark, State, TaskMark, Tile, Was],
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
      @if (talk().tabs) {
        <div class="tl-tabs"><span class="seg" role="group" [attr.aria-label]="t('timeline.show_only', 'Show only')">@for (k of filters(); track k.key) {<button type="button" [class.on]="only() === k.key" [attr.aria-pressed]="only() === k.key" (click)="only.set(k.key); reread()">{{ k.word }}</button>}</span><ng-container *ngTemplateOutlet="orderT" /></div>
      } @else {
      <div class="tl-h"><span>{{ t('timeline.earlier', 'Earlier') }}</span>
        <span class="tl-f" role="group" [attr.aria-label]="t('timeline.show_only', 'Show only')">
          <app-i m="filters" [s]="14" class="tl-fg" [title]="t('timeline.show_only', 'Show only')" />
          @if (talk().narrow(); as n) {<button type="button" class="tl-own" [class.on]="own()" [attr.aria-pressed]="own()" (click)="own.set(!own()); reread()"><app-i [m]="n.glyph" [s]="16" /><span>{{ n.word }}</span>@if (own()) {<app-i m="remove" [s]="12" [b]="true" />}</button>}
          @for (k of filters(); track k.key) {
            <button type="button" [class.on]="only() === k.key" [attr.aria-pressed]="only() === k.key" (click)="only.set(only() === k.key ? '' : k.key); reread()"><app-i [m]="k.glyph" [s]="16" /><span>{{ k.word }}</span>@if (only() === k.key) {<app-i m="remove" [s]="12" [b]="true" />}</button>
          }
        </span>
        <ng-container *ngTemplateOutlet="orderT" />
      </div>
      }
      <ng-template #orderT><button type="button" class="tl-order" [attr.aria-label]="orderWord()" [title]="orderWord()" (click)="talk().turn()"><app-i [m]="talk().oldest() ? 'sorted-down' : 'sorted-up'" [s]="16" /></button></ng-template>
      @if (talk().oldest() && after()) {<button type="button" class="tl-older" [disabled]="more()" (click)="older()">{{ t('timeline.older', 'Show earlier ones') }}</button>}
      <ol class="tl" [attr.aria-label]="t('timeline.earlier', 'Earlier')">
        @for (i of past(); track i.key) {
          @if (i.part; as part) {<ng-container *ngComponentOutlet="part; inputs: { item: i, kind: kind(), last: $last }" />} @else {<ng-container *ngTemplateOutlet="oneT; context: { $implicit: i, first: i, last: $last }" />}
        } @empty {
          <li class="tl-none meta">{{ t('timeline.none', 'Nothing here yet') }}</li>
        }
      </ol>
      <ng-template #oneT let-i let-first="first" let-last="last">
          <li class="tl-i" [class.end]="last" [class.fresh]="i.fresh" [class.chg]="i.kind === 'change'" [class.linked]="i.id === comment() && i.kind !== 'change'" [id]="'said-' + i.key">
            @if (i.agent) {<span class="tl-n plain"><app-agent /></span>} @else if (i.face) {<span class="tl-n plain"><app-face [name]="i.face" [size]="i === first ? '' : 'sm'" /></span>} @else {<span class="tl-n"><app-i [m]="i.glyph" /></span>}
            <div class="tl-t">
              @if (i.tick) {<app-task [done]="true" />}
              <span class="x" [class.whole]="i.whole">
                @if (i.stages; as st) {
                  <span class="stagechange"><span class="stage"><app-stage [n]="api.dashes(st[0])" />{{ i.old }}</span><app-i m="then" [s]="12" [b]="true" /><span class="stage"><app-stage [n]="api.dashes(st[1])" /><b>{{ i.now }}</b></span></span>
                } @else if (i.bond) {
                  <span class="meta">{{ bonded(i) }}</span>
                } @else if (i.label) {
                  <span class="meta">{{ i.label }}</span>@if (i.old != null) {<app-was [old]="i.old">{{ i.now }}</app-was>} @else {<b>{{ i.now }}</b>}
                } @else if (i.link) {
                  <a [routerLink]="i.link"><b>{{ i.title }}</b></a>
                } @else if (i.gone) {
                  <span class="meta">{{ t('timeline.gone', 'Deleted') }}</span>
                } @else {
                  <b>{{ i.title }}</b>@if (i.tail) {, {{ i.tail }}}@if (i.quiet) {&ngsp;<span class="meta">{{ i.quiet }}</span>}@if (i.kind === 'note') {@if (linked.notes()[i.id]; as on) {&ngsp;<a class="tl-on" [href]="on.address">{{ t('timeline.on', 'on {what}', { what: on.key || on.title }) }}</a>} @else if (linked.sent()[i.id]; as app) {&ngsp;<span class="meta">{{ t('timeline.sent', 'said in {app} too', { app }) }}</span>}}
                }
              </span>
              @if (i.edited) {<span class="tl-edited">{{ t('timeline.edited', 'edited') }}</span>}
              @if (i.face && i.by) {<span class="tl-by">{{ i.by }}</span>}
              @if (i.reactions) {<a class="tl-when" [routerLink]="[]" [queryParams]="{ comment: i.id }" queryParamsHandling="merge" [title]="t('timeline.link_to', 'Link to this')"><time>{{ i.time }}</time></a>} @else {<time>{{ i.time }}</time>}
              @if (i.reactions && editing() !== i.key) {<button type="button" class="tl-more tl-react" #rb aria-haspopup="dialog" [attr.aria-label]="t('timeline.react', 'React')" [title]="t('timeline.react', 'React')" (click)="acting.set(i); reactPop.toggle(rb)"><app-i m="emoji" [s]="16" /></button>}
              @if (talk().replies && i.kind === 'note' && may() && editing() !== i.key) {<button type="button" class="tl-more tl-react" [attr.aria-label]="t('timeline.reply_to', 'Reply to {name}', { name: i.title })" [title]="t('timeline.reply', 'Reply')" (click)="answer(first)"><app-i m="reply" [s]="16" /></button>}
              @if (i.own && editing() !== i.key) {<button type="button" class="tl-more" #im aria-haspopup="menu" [attr.aria-label]="t('timeline.edit_or_delete', 'Edit or delete')" (click)="acting.set(i); itemMenu.toggle(im)"><app-i m="more" [s]="16" /></button>}
              @else if (i.more; as part) {<ng-container *ngComponentOutlet="part; inputs: { item: i, kind: kind() }" />}
            </div>
            @if ((i.by && !i.face) || (i.via && !i.again) || i.undo || i.beside || i.sort || i.files?.length) {
              <div class="tl-m">
                @if (i.sort) {<span class="tl-k">{{ i.sort }}</span>}
                @if (!i.again && i.via; as v) {<a class="via" [routerLink]="['/o', v.object, v.id]"><app-tile [object]="v.object" size="xs" />{{ v.name }}</a>}
                @if (i.by && !i.face) {<span>{{ i.by }}</span>}
                @for (f of i.files; track $index) {@if (f.url) {<a class="tl-out" [href]="f.url" target="_blank" rel="noopener noreferrer"><app-file [name]="f.name" />{{ f.name }}<app-i m="out" [s]="12" /></a>} @else {<span class="tl-out"><app-file [name]="f.name" />{{ f.name }}</span>}}
                @if (i.beside; as part) {<ng-container *ngComponentOutlet="part; inputs: { item: i, kind: kind(), past: true }" />}
                @if (i.undo && may()) {<button type="button" class="undo" (click)="undo(i)"><app-i m="undo" [s]="14" />{{ t('common.undo', 'Undo') }}</button>}
              </div>
            }
            @if (editing() === i.key) {
              <form class="tl-ed" [attr.aria-label]="t('timeline.edit_words', 'Change what it says')" (submit)="$event.preventDefault(); saveWords(i)" (keydown.meta.enter)="saveWords(i)" (keydown.control.enter)="saveWords(i)" (keydown.escape)="$event.stopPropagation(); edit()">
                <app-editor [value]="words()" [label]="t('timeline.words', 'What it says')" [around]="around()" [first]="true" (changed)="words.set($event)" />
                <div class="pop-f"><button type="button" class="btn quiet sm" (click)="edit()">{{ t('common.cancel', 'Cancel') }}</button><button class="btn primary sm" [disabled]="i.kind === 'note' && blank(words())">{{ t('common.save', 'Save') }}</button></div>
              </form>
            } @else if (i.body || i.subject || i.doc) {
              <div class="tl-b" [class.inote]="i.internal || i.audience">
                @if (i.internal || i.audience) {<app-i m="internal" [s]="14" />}
                @if (i === first && i.audience; as a) {<span class="tl-only">{{ t('composer.only', 'Only {name}', { name: a.name }) }}</span>}
                @if (i.subject) {<span class="s">{{ i.subject }}</span>}
                @if (i.doc) {<app-read [doc]="i.doc" [may]="!!i.own" [fold]="talk().fold" (ticked)="put(i, $event)" />}
                @else {<span class="tl-x" [class.open]="opened().has(i.key)" (click)="open(i.key)">@for (p of i.body; track $index) {@if (p.at) {<span class="at">{{ p.text }}</span>} @else if (p.path) {<a [routerLink]="p.path">{{ p.text }}</a>} @else if (p.href) {<a [href]="p.href" target="_blank" rel="noopener noreferrer">{{ p.text }}</a>} @else {{{ p.text }}}}</span>}
              </div>
            }
            @if (i.reactions?.length) {
              <div class="tl-rs">@for (r of i.reactions; track r.emoji) {<button type="button" class="tl-r" [class.on]="mine(r)" [attr.aria-pressed]="mine(r)" [title]="reacted(r)" [attr.aria-label]="reacted(r)" (click)="react(i, r.emoji)"><app-emoji [is]="r.emoji" />{{ r.people.length }}</button>}</div>
            }
            @if (i.replies?.length) {<ol class="tl-re">@for (r of i.replies; track r.key) {<ng-container *ngTemplateOutlet="oneT; context: { $implicit: r, first: i, last: $last }" />}</ol>}
            @if (answering() === i.key) {
              <form class="tl-ed" [attr.aria-label]="t('timeline.reply', 'Reply')" (submit)="$event.preventDefault(); reply(i)" (keydown.meta.enter)="reply(i)" (keydown.control.enter)="reply(i)" (keydown.escape)="$event.stopPropagation(); answer()">
                <app-editor [value]="words()" [label]="t('timeline.reply', 'Reply')" [hint]="t('timeline.reply_hint', 'Reply. @ names someone')" [around]="around()" [first]="true" (changed)="typed($event)" />
                <div class="pop-f"><button type="button" class="btn quiet sm" (click)="answer()">{{ t('common.cancel', 'Cancel') }}</button><button class="btn primary sm" [disabled]="blank(words())">{{ t('timeline.reply', 'Reply') }}</button></div>
              </form>
            }
          </li>
      </ng-template>
      <div #end class="tl-end" [hidden]="talk().oldest()">@if (more()) {<span class="dots" role="status" [attr.aria-label]="t('timeline.more', 'Loading more')"><i></i><i></i><i></i></span>}</div>
      <app-pop #reactPop look="pop ep-pop" align="right" [label]="t('timeline.react', 'React')">
        @if (reactPop.open()) {@defer (on immediate) {<app-reactions (picked)="reactPop.close(); react(acting()!, $event)" />}}
      </app-pop>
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
  private readonly route = inject(ActivatedRoute);
  protected readonly comment = toSignal(this.route.queryParamMap.pipe(map(q => Number(q.get('comment')) || undefined)));
  protected readonly api = inject(Api);
  protected readonly linked = inject(LinkedApi);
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
  protected readonly answering = signal('');
  protected readonly words = signal<Doc | undefined>(undefined);
  protected readonly blank = blank;
  protected readonly around = computed(() => this.records.around(this.object(), this.id(), this.past().flatMap(i => [i, ...(i.replies ?? [])]).find(i => i.key === (this.editing() || this.answering()))?.audience?.key));
  protected readonly orderWord = () => (this.talk().oldest() ? t('timeline.oldest_first', 'Oldest first. Show the newest first') : t('timeline.newest_first', 'Newest first. Show the oldest first'));
  protected readonly after = signal('');
  private readonly had = signal<Set<string> | undefined>(undefined);
  private readonly done = signal(new Set<string>());
  private readonly gone = signal(new Set<string>());
  private loads = 0;
  private found?: number;

  protected readonly filters = computed(() => this.talk().filters());
  private readonly kinds = computed(() => this.filters().find(k => k.key === this.only())?.kinds ?? []);
  private readonly lines = computed(() => {
    const had = this.had(), fresh = (key: string) => !!had && !had.has(key);
    const view = (r: Rec, next = false): Item => ({ ...(r['kind'] === 'change' ? this.change(r) : r['is_gone'] ? { key: keyOf(r), id: r['id'], kind: 'gone', glyph: 'delete', title: '', time: '', gone: true } : this.said(r)), fresh: fresh(keyOf(r)), link: next ? ['/o', r['kind'], r['id']] : undefined, replies: (r['replies'] as Rec[] | undefined)?.map(x => view(x)) });
    return this.talk().lines({ view, fresh: r => fresh(keyOf(r)) });
  });
  protected readonly coming = computed(() => this.once(this.lines().next).map(i => (this.done().has(i.key) ? { ...i, done: true } : i)));
  protected readonly past = computed(() => {
    const r = this.rec(), by = who(r['created_by.name'], r['created_by'], this.api.me()?.id), left = (i: Item) => !this.gone().has(i.key);
    const items = this.once(this.lines().past).map(i => ({ ...i, replies: i.replies?.filter(left) })).flatMap(i => (left(i) ? [i] : i.replies?.length ? [{ key: i.key, id: i.id, kind: 'gone', glyph: 'delete', title: '', time: '', gone: true, replies: i.replies } as Item] : []));
    const turned = (all: Item[]) => (this.talk().oldest() ? all.reverse() : all);
    if (this.after() || (this.kinds().length && !this.kinds().includes('change')) || !r['created_at']) return turned(items);
    return turned([...items, { key: 'made', id: 0, kind: 'made', face: this.talk().faces ? r['created_by.name'] : undefined, glyph: 'add', title: t('timeline.created', 'Created'), time: moment(r['created_at']), by: by && !this.api.cat()?.alone ? by : undefined } as Item]);
  });
  protected readonly empty = computed(() => !this.only() && this.may() && !this.asked() && this.rec()['next_step'] === null && !this.api.closed(this.object(), this.rec()));

  constructor() {
    effect(() => {
      this.kind();
      untracked(() => { this.only.set(this.talk().tabs ? this.filters()[0].key : ''); this.own.set(false); this.load(); });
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
    effect(() => {
      const past = this.talk().past(), to = this.comment();
      if (!past || !to || to === this.found) return;
      const at = withReplies(past).find(r => r['id'] === to && r['kind'] !== 'change');
      untracked(() => { if (!at) return void this.older(); this.found = to; setTimeout(() => document.getElementById('said-' + keyOf(at))?.scrollIntoView({ block: 'center' })); });
    });
  }

  private read(after = '') { return this.records.timeline(this.object(), this.id(), this.kinds(), after, this.own()); }
  protected reread() { this.talk().past.set(undefined); this.load(); }

  async load(live = false) {
    const mine = ++this.loads, talk = this.talk();
    this.failed.set('');
    try {
      const got = await this.read();
      await talk.reads(got.past);
      if (mine !== this.loads) return;
      const was = talk.past(), again = live && !!was;
      this.had.set(again ? new Set(withReplies([...was, ...talk.next()]).map(keyOf)) : undefined);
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

  protected async older() {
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

  private value(f: Field | undefined, v: any, name?: string | null | (string | null)[]): string {
    const unseen = () => t('timeline.unseen', 'one you can’t see');
    if (v == null || v === '') return t('timeline.empty', 'empty');
    if (Array.isArray(name)) return list(name.map(n => n ?? unseen()));
    if (name) return name;
    if (f?.lookup) return unseen();
    if (!f) return String(v);
    const kind = this.api.kind(f);
    if (kind === 'currency') return this.api.money(+v);
    if (kind === 'date' || kind === 'datetime') return when(String(v));
    if (kind === 'checkbox') return v === '1' || v === 1 || v === true ? t('common.yes', 'Yes') : t('common.no', 'No');
    if (kind === 'percent') return `${v}%`;
    if (kind === 'duration') return this.api.spelled(+v);
    return f.values?.find(x => x.value === v)?.label ?? String(v);
  }

  /** What became of a link to a record in another app, which is named to whoever may read it there. */
  protected bonded(i: Item) {
    const there = this.linked.named()[i.id], what = there ? `${there.key ?? ''} ${there.title}`.trim() : t('timeline.there', 'something in {app}', { app: i.bond!.app });
    return t('timeline.bond', '{did, select, made {Made {what} from it} parted {Unlinked {what}} gone {{what} was deleted there} back {{what} is back there} other {Linked {what}}}', { did: i.bond!.did, what });
  }

  private change(r: Rec): Item {
    const f = this.api.field(this.object(), r['field']), stage = f?.type === 'stage', path = stage && this.api.isPath(this.api.pipeline(this.object())), event = r['event'] as string;
    const through = r['through'] as string | null, by = who(r['changed_by.name'], r['changed_by'], this.api.me()?.id), changed = event === 'changed', answer = event === 'approval';
    const said: Record<string, string> = { created: t('timeline.created', 'Created'), deleted: t('timeline.deleted', 'Deleted'), restored: t('timeline.restored', 'Restored'), merged: r['new_value'] ? t('timeline.merged_into', 'Merged into') : t('timeline.merged', 'Merged'), unmerged: t('timeline.unmerged', 'Unmerged'), converted: t('timeline.converted', 'Converted') };
    const word = changed ? (f?.label ?? r['label'] ?? t('timeline.changed', 'Changed')) : answer ? (r['old_value'] === 'approved' ? t('timeline.approved', 'Approved') : r['old_value'] === 'changed' ? t('timeline.approved_changed', 'Changed what was approved') : t('timeline.declined', 'Declined')) : (said[event] ?? event);
    return {
      key: keyOf(r), id: r['id'], kind: 'change', face: this.talk().faces ? r['changed_by.name'] : undefined, agent: !!through, time: moment(r['at']), title: word, undo: !!r['can_undo'],
      glyph: stage ? glyphFor(this.object()) : r['field']?.startsWith('owner') ? 'owner' : f && this.api.kind(f).startsWith('date') ? 'date' : changed ? 'edit' : answer ? 'ask' : event === 'deleted' ? 'delete' : event === 'merged' ? 'merge' : event === 'bond' ? 'link' : 'undo',
      bond: event === 'bond' ? { did: r['new_value'], app: r['app'] } : undefined,
      stages: path && r['old_value'] != null && r['new_value'] != null ? [+r['old_value'], +r['new_value']] : undefined,
      label: word, old: changed ? this.value(f, r['old_value'], r['old_value.name']) : undefined, now: changed ? this.value(f, r['new_value'], r['new_value.name']) : event === 'merged' ? String(r['new_value'] ?? r['old_value']).replace(/^\d+ ?/, '') : answer && r['new_value'] ? (r['old_value'] === 'changed' ? String(r['new_value']).split(' ').map(name => this.api.field(this.object(), name)?.label ?? name).join(', ') : t('list.quoted', '“{q}”', { q: r['new_value'] })) : '',
      by: through?.startsWith('flow: ') && !by ? doer(through) : through ? t('timeline.through', '{name}, through {agent}', { name: by || t('timeline.someone', 'Someone'), agent: doer(through) }) : this.api.cat()?.alone ? undefined : by || undefined,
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
      key: keyOf(r), id: r['id'], kind: r['kind'], face: this.talk().faces ? r['created_by.name'] : undefined, glyph: 'note', words: String(r['body'] ?? ''), body, doc: isDoc(r['doc']) ? r['doc'] : undefined, audience: r['audience'] ?? undefined, reactions: r['reactions'], edited: !!r['updated_at'], via: r['via'] && { ...r['via'], name: called(r['via'].name) },
      own: this.may() && r['created_by'] != null && (r['created_by'] === me?.id || !!me?.is_admin), title: named ? r['subject'] : author || r['through'] || t('timeline.someone', 'Someone'),
      subject: note ? r['subject'] : undefined, time: length ? `${when(r['at'])} · ${length}` : moment(r['at']),
      quiet: !named && r['through'] && author ? t('timeline.through_it', 'through {agent}', { agent: r['through'] }) : undefined,
      by: !named || !author ? undefined : r['through'] ? t('timeline.through', '{name}, through {agent}', { name: author, agent: r['through'] }) : this.api.cat()?.alone ? undefined : author,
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

  private readonly draft = computed(() => draftOf(this.api, this.object(), this.id(), this.answering()));
  protected answer(i?: Item) {
    this.edit();
    this.answering.set(i?.key ?? '');
    this.words.set(i && drafted(this.draft())?.doc);
    this.page().replying.set(!!i);
  }
  protected typed(doc: Doc) { this.words.set(doc); blank(doc) ? undraft(this.draft()) : draft(this.draft(), { doc }); }
  protected async reply(i: Item) {
    if (blank(this.words())) return;
    const said = this.draft();
    try {
      await this.records.log(this.object(), this.id(), { kind: 'note', body: this.words(), answers: i.gone ? i.replies![0].id : i.id });
      undraft(said);
      if (this.draft() === said) this.answer();
      this.page().wrote();
    } catch (e) { this.refused(e); }
  }

  protected edit(i?: Item) {
    this.answering.set('');
    this.words.set(i && (i.doc ?? fromText(i.words ?? '')));
    this.editing.set(i?.key ?? '');
    this.page().replying.set(!!i);
  }
  protected async saveWords(i: Item) {
    if (i.kind === 'note' && blank(this.words())) return;
    if (await this.put(i, this.words()!) && this.editing() === i.key) this.edit();
  }
  protected async put(i: Item, doc: Doc) {
    try {
      await this.records.changeActivity(i.id, { body: blank(doc) ? '' : doc });
      this.load(true);
      return true;
    } catch (e) { this.refused(e); return false; }
  }

  protected mine(r: Reaction) { return r.people.some(p => p.id === this.api.me()?.id); }
  protected reacted(r: Reaction) { return t('timeline.reacted', '{names}: {emoji}', { names: list(r.people.map(p => who(p.name, p.id, this.api.me()?.id))), emoji: r.emoji }); }
  protected async react(i: Item, emoji: string) {
    try {
      await this.records.react(i.id, emoji, !i.reactions?.some(r => r.emoji === emoji && this.mine(r)));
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
