import { NgComponentOutlet } from '@angular/common';
import { HttpClient } from '@angular/common/http';
import { Component, DestroyRef, ElementRef, Injector, Type, afterNextRender, afterRenderEffect, computed, effect, inject, input, output, signal, untracked, viewChild } from '@angular/core';
import { chainCommands, setBlockType, toggleMark } from 'prosemirror-commands';
import { gapCursor } from 'prosemirror-gapcursor';
import { history } from 'prosemirror-history';
import { Fragment, Node, Slice } from 'prosemirror-model';
import { Command, EditorState, Plugin, Selection, TextSelection } from 'prosemirror-state';
import { tableEditing } from 'prosemirror-tables';
import { Decoration, DecorationSet, EditorView } from 'prosemirror-view';
import { firstValueFrom } from 'rxjs';
import { BytesPipe, Toasts } from '../../ui';
import { refusal } from '../api';
import { press } from '../chord';
import { Emoji, Emojis, Smile } from '../emoji/emoji';
import { EmojiPicker } from '../emoji/picker';
import { t } from '../i18n';
import { app } from '../manifest';
import { Face, Glyph, Info, Meaning } from '../marks/marks';
import { Pop } from '../marks/pop';
import { Doc, blank } from './doc';
import { Drafts, Held, Kept } from './drafts';
import { around, asList, asText, within } from './keys';
import type { Adding, Early, Found, Later, Pasted, Picker, Sent } from './line';
import { asCode, lineKeys, lineRules, typedInto } from './line-keys';
import { insert, linePaste } from './line-paste';
import { apart, finished, together } from './line-shape';
import { Names } from './names';
import { hrefOf, leafOf, linkAt, marked, place, spanOf } from './near';
import { nodeViews } from './nodes';
import { Put, Puts, code } from './paste';
import { ending } from './read';
import { schema } from './schema';

const { nodes, marks } = schema;
const asks: Record<Picker['sign'], RegExp> = {
  '@': /(?:^|[\s(])@((?:[\p{L}\p{N}._'’-]+(?: [\p{L}\p{N}._'’-]*)?)?)$/u, '#': /(?:^|[\s(])#([\p{L}\p{N}_-]*)$/u, ':': /(?:^|[^\p{L}\p{N}_:]):([\p{L}\p{N}_+'-]{2,})$/u, '/': /^\/([\p{L}\p{N}_-]*)$/u,
};
const smile = (is: string) => (is[0] === ':' ? { type: 'emoji', attrs: { name: is.slice(1, -1) } } : is);
const filesMost = 20;
const manyLines = 8;
let made = 0;

interface Asking { picker: Picker; words: string; from: number; to: number }

function askedIn(state: EditorState, pickers: Picker[]): Asking | undefined {
  const { $from, empty } = state.selection;
  if (!empty || $from.parent.type.spec.code || marks['code'].isInSet($from.marks())) return undefined;
  const before = $from.parent.textBetween(0, $from.parentOffset, undefined, '\ufffc');
  for (const picker of pickers) {
    const m = picker.sign === '/' && $from.before() > 0 ? null : asks[picker.sign].exec(before);
    if (m) return { picker, words: m[1], from: $from.pos - m[1].length - 1, to: $from.pos };
  }
  return undefined;
}

@Component({
  selector: 'app-line-write',
  imports: [BytesPipe, Emoji, EmojiPicker, Face, Glyph, Info, NgComponentOutlet, Pop],
  host: { '(focusin)': 'lands()', '(focusout)': 'here.set(host.contains($any($event).relatedTarget))' },
  template: `
    <div class="ln-box" #box [class.full]="full()" [class.here]="here()" (pointerdown)="pressed($event)">
      <ng-content select="[above]" />
      @if (barred()) {
        <div class="ln-bar" role="toolbar" [attr.aria-label]="t('editor.format', 'Format')">
          @for (part of tools; track $index) {
            @if ($index) {<hr />}
            @for (m of part; track m.name) {<button type="button" [class.on]="on(m.name)" [attr.aria-pressed]="on(m.name)" [attr.aria-label]="m.label" [title]="m.label + '  ' + m.keys" (click)="m.run()">@if (m.glyph) {<app-i [m]="m.glyph" [s]="16" />} @else {<b [class]="'ed-' + m.name">{{ m.letter }}</b>}</button>}
          }
          <hr /><button type="button" class="ed-kind" #kind aria-haspopup="menu" [attr.aria-label]="t('editor.turn_into', 'Turn into')" [title]="t('editor.turn_into', 'Turn into')" (click)="kindPop.toggle(kind)"><app-i m="heading" [s]="16" /><app-i m="opens" [s]="12" [b]="true" /></button>
        </div>
      }
      <div class="ln-row">
        @if (files().length) {
          <ul class="ln-files" [attr.aria-label]="t('line.files', 'Files to send')">
            @for (f of files(); track f) {
              <li [class.seen]="f.seen" [class.own]="!f.seen && draws()" [class.failed]="f.failed()" [title]="f.name">
                @if (f.seen) {<img [src]="f.seen" [alt]="f.name" (error)="unseen(f)" />}
                @else if (draws(); as part) {<ng-container *ngComponentOutlet="part; inputs: { held: f }" />}
                @else {<b>{{ ending(f.name) }}</b><span>{{ f.name }}</span>}
                @if (f.failed()) {<button type="button" class="ln-again" [attr.aria-label]="t('line.again', 'Try {name} again', { name: f.name })" [title]="t('common.try_again', 'Try again')" (click)="f.again!()"><app-i m="refresh" [s]="16" [b]="true" /></button>}
                @else if (!f.got()) {<span class="ln-part" role="progressbar" [attr.aria-label]="t('line.coming', 'Uploading {name}', { name: f.name })" aria-valuemin="0" aria-valuemax="100" [attr.aria-valuenow]="pct(f)"><i [style.width.%]="pct(f)"></i></span>}
                <button type="button" class="ln-off" [attr.aria-label]="t('line.take_off', 'Take off {name}', { name: f.name })" [title]="t('common.remove', 'Remove')" (click)="drop(f)"><app-i m="remove" [s]="12" [b]="true" /></button>
              </li>
            }
            @if (spared() || whole()) {<li class="ln-whole"><label><input type="checkbox" [checked]="whole()" (change)="goWhole($any($event.target).checked)" />{{ t('line.whole', 'Send original') }}</label><app-info [text]="whole() ? t('line.whole_is', 'They go as they were taken, with where, when and by what.') : t('line.whole_would', 'Made smaller for a screen, without where it was taken. The original is {size} more.', { size: (spared() | bytes) })" /></li>}
          </ul>
        }
        @if (put() || adds().length) {<button type="button" class="ln-t ln-plus" #plus [attr.aria-label]="t('line.attach', 'Attach')" [title]="t('line.attach', 'Attach')" (click)="adds().length ? addPop.toggle(plus) : browse()"><app-i m="add" /></button>}
        <div class="ln-words" #at></div>
        <div class="ln-tools">
          <button type="button" class="ln-t ln-aa" [class.on]="barred()" [attr.aria-pressed]="barred()" [attr.aria-label]="t('line.format', 'Formatting')" [title]="t('line.format', 'Formatting')" (click)="bars()"></button>
          <button type="button" class="ln-t" #smile aria-haspopup="dialog" [attr.aria-label]="t('editor.emoji', 'Emoji')" [title]="t('editor.emoji', 'Emoji')" (click)="emojiPop.toggle(smile)" (pointerenter)="emojis.load()"><app-i m="emoji" /></button>
          @if (named()) {<button type="button" class="ln-t ln-at" [attr.aria-label]="t('editor.mention', 'Mention')" [title]="t('editor.mention', 'Mention') + '  @'" (click)="sign('@')"><app-i m="mention" /></button>}
          <ng-content />
        </div>
        <div class="ln-send" [class.ready]="ready()">
          <button type="button" [disabled]="!ready()" [attr.aria-label]="does() || t('line.send', 'Send')" [title]="(does() || t('line.send', 'Send')) + '  ' + (sends() ? '↵' : press('↵'))" (click)="go()"><app-i [m]="does() ? 'done' : 'send'" [s]="18" /></button>
          @if (later().length) {<button type="button" class="ln-later" #chevron [disabled]="!ready()" aria-haspopup="menu" [attr.aria-label]="t('line.later', 'Schedule for later')" [title]="t('line.later', 'Schedule for later')" (click)="laterPop.toggle(chevron)"><app-i m="opens" [s]="14" [b]="true" /></button>}
        </div>
      </div>
      @if (over() > 0) {<p class="ln-over" role="alert">{{ t('line.over', '{n, plural, one {# letter} other {# letters}} too many for one message', { n: over() }) }}</p>}
      <ng-content select="[under]" />
      @if (put()) {<input type="file" hidden multiple #pick [attr.aria-label]="t('line.files', 'Files to send')" (change)="attach([...pick.files!]); pick.value = ''" />}
    </div>

    <app-pop #kindPop role="menu" (closed)="focus()">@for (k of kinds; track k.key) {<button type="button" role="menuitem" (click)="exec(k.run)"><app-i [m]="k.glyph" [s]="18" />{{ k.label }}</button>}</app-pop>
    <app-pop #addPop role="menu" (closed)="focus()">
      @if (put()) {<button type="button" role="menuitem" (click)="browse()"><app-i m="attach" [s]="18" />{{ t('line.file', 'A file from this device') }}</button>}
      @for (a of adds(); track a.key) {<button type="button" role="menuitem" (click)="a.run()"><app-i [m]="a.glyph" [s]="18" />{{ a.label }}</button>}
    </app-pop>
    <app-pop #laterPop role="menu" align="right" (closed)="focus()">@for (l of later(); track l.key) {<button type="button" role="menuitem" (click)="go(l.run)"><app-i [m]="l.glyph" [s]="18" />{{ l.label }}</button>}</app-pop>
    <app-pop #emojiPop role="dialog" look="pop ep-pop" align="right" [label]="t('editor.emoji', 'Emoji')" (closed)="focus()">
      @if (emojiPop.open()) {@defer (on immediate) {<app-emoji-picker (picked)="emojiPop.close(); puts({ key: '', label: '', puts: smiles($event) })" />} @placeholder {<div class="ep"></div>}}
    </app-pop>

    <div #list popover="manual" class="cpop cmenu under ln-asks" role="listbox" [attr.aria-label]="t('editor.choices', 'What to insert')" [id]="id" (pointerdown)="$event.preventDefault()">
      @for (c of choices(); track c.key; let i = $index) {
        <button type="button" role="option" tabindex="-1" [id]="id + i" [class.on]="i === chosen()" [attr.aria-selected]="i === chosen()" (pointermove)="chosen.set(i)" (click)="choose(c)">
          @if (asked()?.picker?.draw; as part) {<ng-container *ngComponentOutlet="part; inputs: { found: c }" />}
          @else {
            @if (c.person) {<app-face [name]="c.person" size="sm" [team]="!!c.team" />} @else if (c.emoji) {<app-emoji class="ed-face" [is]="c.emoji" />} @else if (c.glyph) {<app-i [m]="c.glyph" [s]="18" />}
            <span class="grow">{{ c.label }}</span>@if (c.typed) {<span class="ed-typed">{{ c.typed }}</span>}
          }
        </button>
      }
    </div>

    <div #tip popover="manual" class="cpop pop under ed-tip ln-link" (keydown.escape)="$event.stopPropagation(); $event.preventDefault(); linking.set(undefined); focus()">
      @if (linking(); as l) {
        <form (submit)="$event.preventDefault(); $event.stopPropagation(); setLink(said.value, href.value)">
          <input #said class="in" autocomplete="off" [attr.aria-label]="t('line.words', 'Words')" [placeholder]="t('line.words', 'Words')" [value]="l.text" />
          <input #href class="in" type="text" inputmode="url" autocomplete="off" [attr.aria-label]="t('editor.address', 'Address')" [placeholder]="'https://'" [value]="l.href" />
          <button class="btn sm">{{ t('common.save', 'Save') }}</button>
        </form>
      } @else if (link(); as l) {
        <a [href]="l.mark.attrs['href']" target="_blank" rel="noopener noreferrer"><span>{{ l.mark.attrs['href'] }}</span><app-i m="out" [s]="14" /></a>
        <button type="button" class="btn quiet sm icon" [attr.aria-label]="t('common.edit', 'Edit')" [title]="t('common.edit', 'Edit')" (pointerdown)="$event.preventDefault()" (click)="toLink()"><app-i m="edit" [s]="16" /></button>
        <button type="button" class="btn quiet sm icon" [attr.aria-label]="t('editor.unlink', 'Remove the link')" [title]="t('editor.unlink', 'Remove the link')" (pointerdown)="$event.preventDefault()" (click)="unlink()"><app-i m="remove" [s]="16" /></button>
      }
    </div>
  `,
})
export class LineWrite {
  readonly kept = input<Kept>();
  readonly place = input('');
  readonly placeholder = input('');
  readonly label = input('');
  readonly pickers = input<Picker[]>([]);
  readonly put = input<Puts>();
  readonly draws = input<Type<unknown>>();
  readonly adds = input<Adding[]>([]);
  readonly later = input<Later[]>([]);
  readonly sends = input(true);
  readonly does = input('');
  readonly most = input(40_000);
  readonly typed = output<Kept | undefined>();
  readonly send = output<Sent>();
  readonly typing = output();
  readonly pasted = output<Pasted | undefined>();
  readonly stands = output();
  private readonly http = inject(HttpClient);
  private readonly names = inject(Names);
  protected readonly emojis = inject(Emojis);
  private readonly drafts = inject(Drafts);
  private readonly toasts = inject(Toasts);
  private readonly injector = inject(Injector);
  protected readonly host = inject<ElementRef<HTMLElement>>(ElementRef).nativeElement;
  private readonly box = viewChild.required<ElementRef<HTMLElement>>('box');
  private readonly at = viewChild.required<ElementRef<HTMLElement>>('at');
  private readonly list = viewChild.required<ElementRef<HTMLElement>>('list');
  private readonly tip = viewChild.required<ElementRef<HTMLElement>>('tip');
  private readonly pick = viewChild<ElementRef<HTMLInputElement>>('pick');
  protected readonly t = t;
  protected readonly press = press;
  protected readonly ending = ending;
  protected readonly id = `ln${++made}`;

  private view?: EditorView;
  private plugins: Plugin[] = [];
  private reading?: Promise<unknown>;
  private stood = '';
  private toldAt = 0;
  private met = false;
  private looked?: Asking;
  private hurried?: Asking;
  private readonly state = signal<EditorState | undefined>(undefined, { equal: () => false });
  private readonly now = signal<Kept | undefined>(undefined);
  // Where what is on its way ends: what is typed until it is told that it went stays.
  private readonly going = signal<number | undefined>(undefined);
  private readonly dropped = signal(-1);
  protected readonly files = signal<Held[]>([]);
  protected readonly whole = signal(false);
  protected readonly spared = computed(() => this.files().reduce((n, f) => n + (f.got()?.spared ?? 0), 0));
  protected readonly here = signal(false);
  protected readonly chosen = signal(0);
  protected readonly choices = signal<Found[]>([]);
  protected readonly linking = signal<{ from: number; to: number; text: string; href: string } | undefined>(undefined);
  protected readonly barred = signal(localStorage.getItem(`${app.id}.formats`) === 'on');

  protected readonly smiles = smile;
  private readonly emoji: Picker = { sign: ':', find: async words => (await this.emojis.find(words, 24)).map((s: Smile): Found => ({ key: s.is, label: `:${s.names[0]}:`, emoji: this.emojis.put(s), puts: smile(this.emojis.put(s)) })) };
  private readonly signs = computed(() => (this.pickers().some(p => p.sign === ':') ? this.pickers() : [...this.pickers(), this.emoji]));
  protected readonly named = computed(() => this.pickers().some(p => p.sign === '@'));
  protected readonly asked = computed(() => { const s = this.state(), a = s && this.here() ? askedIn(s, this.signs()) : undefined; return a && a.from !== this.dropped() ? a : undefined; }, { equal: (a, b) => a?.from === b?.from && a?.words === b?.words && a?.picker === b?.picker });
  protected readonly link = computed(() => { const s = this.state(); return s && this.here() ? linkAt(s) : undefined; });
  protected readonly over = computed(() => { const doc = this.state()?.doc; return doc && doc.content.size > this.most() ? this.plain(doc).length - this.most() : 0; });
  protected readonly full = computed(() => !!this.now());
  protected readonly ready = computed(() => this.full() && this.over() <= 0 && this.going() === undefined && !this.files().some(f => f.failed()));

  protected readonly tools: { name: string; label: string; keys: string; letter?: string; glyph?: Meaning; run: () => void }[][] = [
    ([['strong', 'B', t('input.bold', 'Bold'), 'B'], ['em', 'I', t('editor.italic', 'Italic'), 'I'], ['underline', 'U', t('editor.underline', 'Underline'), 'U'], ['strike', 'S', t('editor.strike', 'Strikethrough'), '⇧X']] as const)
      .map(([name, letter, label, key]) => ({ name, letter, label, keys: press(key), run: () => this.exec(toggleMark(marks[name])) })),
    [{ name: 'link', label: t('input.link', 'Link'), glyph: 'link', keys: press('⇧U'), run: () => this.toLink() }],
    [
      { name: 'orderedList', label: t('editor.numbered', 'Numbered list'), glyph: 'numbered', keys: press('⇧7'), run: () => this.exec(asList(nodes['orderedList'])) },
      { name: 'bulletList', label: t('editor.bullets', 'Bullet list'), glyph: 'bullets', keys: press('⇧8'), run: () => this.exec(asList(nodes['bulletList'])) },
    ],
    [
      { name: 'blockquote', label: t('editor.quote', 'Quote'), glyph: 'quoted', keys: press('⇧9'), run: () => this.exec(within(nodes['blockquote'])) },
      { name: 'code', label: t('editor.code', 'Code'), glyph: 'code', keys: press('⇧C'), run: () => this.exec(toggleMark(marks['code'])) },
      { name: 'codeBlock', label: t('line.code_block', 'Code block'), glyph: 'panel', keys: press('⇧↵'), run: () => this.exec(asCode(this.leaf)) },
    ],
  ];
  protected readonly kinds: { key: string; label: string; glyph: Meaning; run: Command }[] = [
    { key: 'text', label: t('editor.text', 'Normal text'), glyph: 'note', run: setBlockType(nodes['paragraph']) },
    ...[t('line.big', 'Big heading'), t('line.medium', 'Medium heading'), t('line.small', 'Small heading')].map((label, i) => ({ key: label, label, glyph: 'heading' as const, run: asText(nodes['heading'], { level: i + 1 }) })),
    { key: 'rule', label: t('editor.rule', 'Divider'), glyph: 'line', run: (state, dispatch) => { dispatch?.(state.tr.replaceSelection(new Slice(Fragment.from([nodes['rule'].create(), nodes['paragraph'].create()]), 0, 1)).scrollIntoView()); return true; } },
  ];

  constructor() {
    afterNextRender(() => { this.open(); this.stands.emit(); });
    // Another place has its own words, and nothing of the last one's to undo.
    effect(() => { const kept = this.kept(), place = this.place(); if (this.view && (kept !== untracked(this.now) || place !== this.stood)) untracked(() => this.fill(kept, false)); });
    effect(() => { this.names.keys(); this.names.known(); this.placeholder(); this.label(); this.sends(); this.here(); if (this.view) untracked(() => this.view!.dispatch(this.view!.state.tr)); });
    // The names of emoji are there before the first message goes, for those typed whole.
    effect(() => { if (this.here() && !this.met) { this.met = true; this.waits(this.emojis.load().catch(() => {})); } });
    afterRenderEffect(() => {
      this.state();
      const list = this.list().nativeElement, shown = !!this.asked() && !!this.choices().length, box = this.box().nativeElement.getBoundingClientRect(), dom = this.view?.dom;
      list.style.width = `${Math.min(box.width, 420)}px`;
      place(list, shown ? box : undefined, true);
      if (!dom) return;
      dom.ariaExpanded = String(shown);
      if (shown) dom.setAttribute('aria-activedescendant', this.id + this.chosen()); else dom.removeAttribute('aria-activedescendant');
      document.getElementById(this.id + this.chosen())?.scrollIntoView({ block: 'nearest' });
    });
    afterRenderEffect(() => {
      const linking = this.linking(), tip = this.tip().nativeElement, sel = this.state()?.selection;
      place(tip, sel && (linking || this.link()) ? spanOf(this.view!, linking?.from ?? sel.from, linking?.to ?? sel.to) : undefined, true);
      if (linking) afterNextRender(() => tip.contains(document.activeElement) || tip.querySelectorAll('input')[linking.text ? 1 : 0]?.focus(), { injector: this.injector });
    });
    const moved = () => { if (this.view && (this.choices().length || this.link())) this.state.set(this.view.state); };
    addEventListener('scroll', moved, true);
    inject(DestroyRef).onDestroy(() => { removeEventListener('scroll', moved, true); this.view?.destroy(); });
  }

  private open() {
    const moves = (by: number): Command => () => { const n = this.choices().length; if (!this.asked() || !n) return false; this.chosen.update(i => (i + by + n) % n); return true; };
    const takes: Command = () => { const c = this.asked() && this.choices()[this.chosen()]; if (c) this.choose(c); return !!c; };
    // Enter right after the words of a sign whose choices are still on their way takes the first of them once they come.
    const waited: Command = () => { if (this.waiting) this.hurried = this.looked; return this.waiting; };
    this.plugins = [
      ...lineKeys(
        { 'ArrowDown': moves(1), 'ArrowUp': moves(-1), 'Enter': chainCommands(waited, takes), 'Tab': takes, 'Escape': () => { const a = this.asked(); if (!a || !this.choices().length) return false; this.dropped.set(a.from); return true; } },
        { sends: () => this.sends(), send: () => this.go(), link: () => this.toLink(), read: () => this.readMarkdown(), leaf: this.leaf }),
      lineRules, new Plugin({ props: { handlePaste: (view, e) => { this.pastes(view, e.clipboardData!); return false; } } }), linePaste({ put: files => !!this.put() && (this.attach(files), true), read: this.read, refused: e => this.refused(e), waits: on => this.waits(on) }),
      history(), gapCursor(), tableEditing(), new Plugin({ props: { decorations: state => marked(state, this.placeholder(), this.names) } }),
    ];
    this.view = new EditorView(this.at().nativeElement, {
      state: this.begun(undefined), nodeViews: nodeViews(a => this.names.called(a), this.emojis.face, draw => { const on = effect(draw, { injector: this.injector }); return () => on.destroy(); }),
      attributes: () => ({ class: 'rt', role: 'textbox', 'aria-multiline': 'true', 'aria-label': this.label(), 'aria-controls': this.id, enterkeyhint: this.sends() ? 'send' : 'enter' }),
      dispatchTransaction: tr => {
        const view = this.view!, state = view.state.apply(tr), going = this.going();
        view.updateState(state);
        if (going !== undefined) this.going.set(tr.mapping.map(going, -1));
        this.state.set(state);
        if (tr.docChanged) { this.linking.set(undefined); this.changed(); this.tells(); if (this.long) { this.long = false; this.pasted.emit(undefined); } }
        this.look();
      },
      handleKeyDown: (_, e) => { if (e.key === 'Escape' && this.asked() && this.choices().length) e.stopPropagation(); return false; },
      clipboardTextSerializer: slice => slice.content.textBetween(0, slice.content.size, '\n\n', this.leaf),
    });
    this.fill(this.kept(), false);
  }

  private readonly leaf = (n: Node) => leafOf(this.names)(n);
  private readonly read = (markdown: string) => firstValueFrom(this.http.post<Doc>('/api/rich', { markdown }));
  private plain(doc: Node) { return doc.textBetween(0, doc.content.size, '\n\n', this.leaf).trim(); }
  private refused(e: unknown) { this.toasts.show(refusal(e).lines.map(l => l.text).join(' ')); }
  private waits(on: Promise<unknown>) { const all: Promise<unknown> = Promise.all([this.reading, on]).then(() => { if (this.reading === all) this.reading = undefined; }); this.reading = all; }

  private begun(doc: Doc | undefined) {
    const read = doc && this.names.in(doc) ? Node.fromJSON(schema, doc) : nodes['doc'].create(null, nodes['paragraph'].create()), lines = read.copy(apart(read.content));
    return EditorState.create({ doc: lines, selection: Selection.atEnd(lines), plugins: this.plugins });
  }
  private shows(state: EditorState) { this.view!.updateState(state); this.state.set(state); this.look(); }

  fill(kept: Kept | undefined, own = true) {
    this.stood = this.place();
    this.going.set(undefined);
    this.files.set(kept?.files ?? []);
    this.files().filter(f => !f.got()).forEach(f => this.watch(f));
    this.shows(this.begun(kept?.doc));
    this.now.set(kept);
    if (own) { this.typed.emit(kept); this.focus(); }
  }

  begin(early: Early | undefined, focus: boolean) {
    if (early) {
      const before = typedInto(early.after ? typedInto(this.view!.state, '\n') : this.begun(undefined), early.text.slice(0, early.caret)), all = typedInto(before, early.text.slice(early.caret));
      this.shows(all.apply(all.tr.setSelection(TextSelection.near(all.doc.resolve(Math.min(before.selection.from, all.doc.content.size))))));
      this.changed();
    }
    if (focus) this.focus();
  }

  focus() { this.view!.focus(); }

  // A dialog that shuts over it gives it its focus back and not its caret, and until that is there it takes no letters.
  protected lands() {
    this.here.set(true);
    if (document.activeElement === this.view?.dom && !this.view!.dom.contains(getSelection()!.anchorNode)) this.focus();
  }

  private changed() {
    const { doc } = this.view!.state, json = doc.copy(together(doc.content)).toJSON() as Doc, files = this.files();
    this.now.set(blank(json) && !files.length ? undefined : { doc: json, files });
    this.typed.emit(this.now());
  }

  private tells() {
    if (!this.here() || !this.now() || Date.now() - this.toldAt < 3000) return;
    this.toldAt = Date.now();
    this.typing.emit();
  }

  go(by = (sent: Sent) => this.send.emit(sent)) {
    if (this.reading) return void this.reading.then(() => this.go(by));
    if (!this.ready()) return;
    const { doc } = this.view!.state, said = finished(doc), files = this.files(), place = this.place();
    this.going.set(Selection.atEnd(doc).to);
    by({ doc: said.toJSON() as Doc, plain: this.plain(said), files, went: (it = true) => this.went(it, doc, files, place) });
  }

  private went(it: boolean, doc: Node, files: Held[], place: string) {
    const { state, isDestroyed } = this.view!, elsewhere = isDestroyed || place !== this.place();
    if (elsewhere) { if (it && place) this.drafts.keep(place, undefined); return; }
    const upTo = this.going() ?? (state.doc.eq(doc) ? Selection.atEnd(doc).to : undefined);
    this.going.set(undefined);
    if (!it || upTo === undefined) return;
    const rest = state.tr.delete(0, upTo).doc;
    this.files.update(all => all.filter(f => !files.includes(f)));
    this.whole.set(false);
    this.shows(this.begun(blank(rest.toJSON()) ? undefined : (rest.toJSON() as Doc)));
    this.changed();
    this.toldAt = 0;
  }

  protected browse() { this.pick()!.nativeElement.click(); }
  attach(files: File[]) {
    const room = filesMost - this.files().length;
    if (files.length > room) this.toasts.show(t('line.files_most', '{n} files at most go with one message', { n: filesMost }));
    const more = files.slice(0, room).map(file => this.held(file));
    this.files.update(all => [...all, ...more]);
    more.forEach(f => this.watch(f));
    this.changed();
    this.focus();
  }
  private held(given: File, seen = given.type.startsWith('image/') ? URL.createObjectURL(given) : undefined): Held {
    const got = signal<Put | undefined>(undefined), part = signal(0), failed = signal(false), put = this.put()!, whole = this.whole();
    const go = () => { failed.set(false); part.set(0); const on = put(given, whole, n => part.set(n)).then(it => (got.set(it), it)); on.catch(() => failed.set(true)); return on; };
    const f: Held = { name: given.name, seen, given, got, part, failed, put: go(), again: () => { f.put = go(); this.watch(f); } };
    return f;
  }
  protected pct(f: Held) { return Math.floor(f.part() * 100); }
  // What was made smaller is put here once more, as it was picked, or the other way.
  protected goWhole(whole: boolean) {
    this.whole.set(whole);
    this.files.update(all => all.map(f => (f.given && f.got()?.picture ? this.held(f.given, f.seen) : f)));
    this.files().filter(f => !f.got()).forEach(f => this.watch(f));
    this.changed();
  }
  // A kind of picture this browser can't draw goes by its name.
  protected unseen(f: Held) { f.seen = undefined; this.files.update(all => [...all]); }
  private watch(f: Held) {
    f.put.then(() => { if (this.files().includes(f)) this.changed(); }, e => {
      if (!this.files().includes(f)) return;
      // One that is turned down would be again, and one that was cut off may come yet.
      const { status } = refusal(e);
      if (status >= 400 && status < 500 && status !== 408 && status !== 429) this.drop(f);
      this.refused(e);
    });
  }
  protected drop(f: Held) { this.files.update(all => all.filter(one => one !== f)); this.changed(); }

  // Once it stands in the box, as it was pasted or read.
  private long = false;
  private pastes(view: EditorView, data: DataTransfer) {
    const text = data.getData('text/plain'), was = view.state.doc, language = code(data)?.attrs['language'] ?? '';
    if (data.files.length || text.split('\n').length < manyLines) return;
    setTimeout(async () => {
      await this.reading;
      if (view.isDestroyed) return;
      const now = view.state.doc;
      this.pasted.emit({ text, language, back: () => { if (view.state.doc.eq(now)) view.dispatch(view.state.tr.replaceWith(0, now.content.size, was.content)); } });
      this.long = true;
    });
  }

  private waiting = false;
  private async look() {
    const a = this.asked();
    if (a === this.looked) return;
    this.looked = a;
    this.chosen.set(0);
    this.waiting = false;
    if (!a) return this.choices.set([]);
    const found = a.picker.find(a.words);
    if (!(found instanceof Promise)) return this.choices.set(found);
    this.waiting = true;
    const all = await found, hurried = this.hurried === a, still = this.looked === a;
    if (still) { this.waiting = false; this.choices.set(all); }
    if (!hurried) return;
    this.hurried = undefined;
    if (all.length) this.puts(all[0], a.from, a.to, a.picker.sign); else if (still) this.view!.someProp('handleKeyDown', heard => heard(this.view!, new KeyboardEvent('keydown', { key: 'Enter' })));
  }
  protected choose(c: Found) { const a = this.asked()!; if (c.emoji) this.emojis.use(c.key); this.puts(c, a.from, a.to, a.picker.sign); }
  protected puts(c: Found, from = this.view!.state.selection.from, to = this.view!.state.selection.to, sign = '') {
    const { state } = this.view!, spaced = /^\s/.test(state.doc.textBetween(to, state.doc.resolve(to).end())) ? '' : ' ';
    let { tr } = state;
    if (typeof c.puts === 'string') tr = tr.insertText(c.puts + spaced, from, to);
    else {
      const a = c.puts.attrs ?? {};
      if (a['person'] || a['team'] || a['record']) this.names.learn(a, (a['record'] ? sign : '') + c.label);
      tr = tr.replaceWith(from, to, [Node.fromJSON(schema, c.puts), ...(spaced ? [schema.text(spaced)] : [])]);
    }
    this.view!.dispatch(tr.scrollIntoView());
    this.focus();
  }
  protected sign(sign: string) {
    const { state } = this.view!, { $from } = state.selection;
    this.focus();
    this.view!.dispatch(state.tr.insertText((/[^\s(]$/.test($from.parent.textBetween(0, $from.parentOffset, undefined, '\ufffc')) ? ' ' : '') + sign));
  }

  protected bars() { this.barred.update(on => !on); localStorage.setItem(`${app.id}.formats`, this.barred() ? 'on' : 'off'); this.focus(); }
  protected exec(command: Command) { this.focus(); command(this.view!.state, this.view!.dispatch, this.view); }
  protected on(name: string) {
    const s = this.state();
    if (!s || name === 'link') return !!this.link();
    if (!marks[name]) return !!around(s, type => type.name === name);
    const { from, to, empty, $from } = s.selection;
    return empty ? !!marks[name].isInSet(s.storedMarks ?? $from.marks()) : s.doc.rangeHasMark(from, to, marks[name]);
  }

  protected toLink() {
    const { state } = this.view!, at = linkAt(state), { from, to } = state.selection.empty && at ? at : state.selection;
    this.linking.set({ from, to, text: state.doc.textBetween(from, to, ' ', this.leaf), href: at?.mark.attrs['href'] ?? '' });
  }
  protected setLink(text: string, typed: string) {
    const { from, to, text: was } = this.linking()!, href = hrefOf(typed.trim()), { tr } = this.view!.state, mark = marks['link'].create({ href });
    this.linking.set(undefined);
    if (href) this.view!.dispatch(from < to && text === was ? tr.removeMark(from, to, marks['link']).addMark(from, to, mark) : tr.replaceWith(from, to, schema.text(text || typed.trim(), [mark])));
    this.focus();
  }
  protected unlink() { const { from, to } = this.link()!; this.view!.dispatch(this.view!.state.tr.removeMark(from, to, marks['link'])); this.focus(); }

  // Signs typed or pasted as they stood are read: those chosen, or all there are.
  private readMarkdown() {
    const { state } = this.view!, { empty } = state.selection, from = empty ? 0 : state.selection.from, to = empty ? state.doc.content.size : state.selection.to;
    this.waits(this.read(state.doc.textBetween(from, to, '\n', this.leaf)).then(doc => insert(this.view!, doc, from, to), e => this.refused(e)));
  }

  // What is pressed round the words leaves the hand in them, and a phone its keyboard.
  protected pressed(e: Event) {
    const on = e.target as HTMLElement;
    if (on.closest(':is(.ln-words,a,input,label,select)')) return;
    e.preventDefault();
    if (!on.closest('button')) this.focus();
  }
}
