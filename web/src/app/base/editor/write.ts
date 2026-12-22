import { HttpClient } from '@angular/common/http';
import { Component, ElementRef, Injector, afterNextRender, afterRenderEffect, computed, effect, inject, input, output, signal, untracked, viewChild } from '@angular/core';
import { toggleMark } from 'prosemirror-commands';
import { dropCursor } from 'prosemirror-dropcursor';
import { gapCursor } from 'prosemirror-gapcursor';
import { history } from 'prosemirror-history';
import { Mark, Node, Slice } from 'prosemirror-model';
import { Command, EditorState, NodeSelection, Plugin, Selection, TextSelection } from 'prosemirror-state';
import { tableEditing } from 'prosemirror-tables';
import { Decoration, DecorationSet, EditorView } from 'prosemirror-view';
import { firstValueFrom } from 'rxjs';
import { Toasts } from '../../ui';
import { refusal } from '../api';
import { Day } from '../form/day';
import { fold } from '../format';
import { t } from '../i18n';
import { Face, Glyph } from '../marks/marks';
import { Pop } from '../marks/pop';
import { Choice, Corner, toChange, toInsert } from './choices';
import { Doc, colors, fromText } from './doc';
import type { Around, Person } from './editor';
import { findEmoji } from './emoji';
import { around, asList, asText, typedAs, written } from './keys';
import { Names } from './names';
import { nodeViews } from './nodes';
import { Taking, paste, send } from './paste';
import { safe, schema } from './schema';

type Sign = '/' | '@' | ':';
interface Asking { sign: Sign; from: number; to: number; q: string }

const { nodes, marks } = schema;
let made = 0;
const signs: [Sign, RegExp][] = [['/', /(?:^|\s)\/([\p{L}\p{N}][\p{L}\p{N} ]{0,24})?$/u], ['@', /(?:^|[\s(])@([\p{L}'’-]*(?: [\p{L}'’-]*)?)$/u], [':', /(?:^|\s):([a-z0-9_+-]*)$/]];

function askedIn(state: EditorState): Asking | undefined {
  const { $from, empty } = state.selection;
  if (!empty || !(state.selection instanceof TextSelection) || $from.parent.type.spec.code || marks['code'].isInSet($from.marks())) return undefined;
  const before = $from.parent.textBetween(0, $from.parentOffset, undefined, '\ufffc');
  for (const [sign, pattern] of signs) {
    const m = pattern.exec(before);
    if (m) return { sign, q: m[1] ?? '', from: $from.pos - (m[1] ?? '').length - 1, to: $from.pos };
  }
  return undefined;
}

@Component({
  selector: 'app-write',
  imports: [Day, Face, Glyph, Pop],
  host: { class: 'ed-w', '(focusin)': 'here.set(true)', '(focusout)': 'here.set(host.contains($any($event).relatedTarget))' },
  template: `
    <div class="ed-box">
      <div #at></div>
      @if (corner(); as c) {
        <button type="button" class="ed-corner" #cb [style.top.px]="cornerAt().top" [style.inset-inline-end.px]="cornerAt().end" aria-haspopup="menu" [attr.aria-label]="c.label" [title]="c.label" (pointerdown)="$event.preventDefault()" (click)="cornerPop.toggle(cb)">@if (c.glyph) {<app-i [m]="c.glyph" [s]="16" />} @else {{{ c.label }}}<app-i m="opens" [s]="12" [b]="true" /></button>
      }
      <div class="ed-foot" (pointerdown)="$event.preventDefault()">
        <button type="button" class="ed-plus" #plus [attr.aria-label]="t('editor.insert', 'Insert')" [title]="t('editor.insert_slash', 'Insert, or type /')" aria-haspopup="menu" (click)="insertPop.toggle(plus)"><app-i m="add" [s]="16" [b]="true" /></button>
        <ng-content />
      </div>
      @if (around().put) {<input type="file" hidden multiple #pick [attr.aria-label]="t('composer.files', 'Files to attach')" (change)="put([...pick.files!]); pick.value = ''" />}
    </div>
    <app-pop #cornerPop role="menu" align="right" [fits]="true" (closed)="resume()">
      @for (c of corner()?.choices ?? []; track c.key) {<button type="button" role="menuitem" [class.on]="c.on" (click)="run(c)">@if (c.glyph) {<app-i [m]="c.glyph" [s]="18" />}{{ c.label }}@if (c.on) {<app-i class="cur" m="done" [s]="16" />}</button>}
    </app-pop>
    <app-pop #insertPop role="menu" [fits]="true" (closed)="resume()">
      @if (insertPop.open()) {@for (c of all(); track c.key) {<button type="button" role="menuitem" (click)="run(c)"><app-i [m]="c.glyph!" [s]="18" /><span class="grow">{{ c.label }}</span>@if (c.typed) {<span class="ed-typed">{{ c.typed }}</span>}</button>}}
    </app-pop>

    <div #asks popover="manual" class="cpop cmenu under ed-asks" role="listbox" [attr.aria-label]="t('editor.choices', 'What to insert')" [id]="id" (pointerdown)="$event.preventDefault()">
      @for (c of choices(); track c.key; let i = $index) {
        <button type="button" role="option" [id]="id + i" [class.on]="i === on()" [attr.aria-selected]="i === on()" (pointermove)="on.set(i)" (click)="choose(c)">
          @if (c.person) {<app-face [name]="c.person" size="sm" [team]="!!c.team" />} @else if (c.emoji) {<span class="ed-face">{{ c.emoji }}</span>} @else {<app-i [m]="c.glyph!" [s]="18" />}
          <span class="grow">{{ c.label }}</span>@if (c.typed) {<span class="ed-typed">{{ c.typed }}</span>}
        </button>
      }
    </div>

    <div #bar popover="manual" class="cpop under ed-bar" role="toolbar" [attr.aria-label]="t('editor.format', 'Format')" (pointerdown)="$event.preventDefault()">
      @for (m of formats; track m.name) {<button type="button" [class.on]="has(m.name)" [attr.aria-pressed]="has(m.name)" [attr.aria-label]="m.label()" [title]="m.label() + '  ' + m.keys" (click)="exec(toggle(m.name))">@if (m.glyph) {<app-i [m]="m.glyph" [s]="16" />} @else {<b [class]="'ed-' + m.name">{{ m.letter }}</b>}</button>}
      <button type="button" [class.on]="has('link')" [attr.aria-label]="t('input.link', 'Link')" [title]="t('input.link', 'Link') + '  ' + press('K')" (click)="linking.set(true)"><app-i m="link" [s]="16" /></button>
      <button type="button" #ink aria-haspopup="menu" [attr.aria-label]="t('editor.colour', 'Colour')" [title]="t('editor.colour', 'Colour')" (click)="inkPop.toggle(ink)"><app-i m="colour" [s]="16" /></button>
      <button type="button" #kind class="ed-kind" aria-haspopup="menu" [attr.aria-label]="t('editor.turn_into', 'Turn into')" [title]="t('editor.turn_into', 'Turn into')" (click)="kindPop.toggle(kind)"><app-i m="heading" [s]="16" /><app-i m="opens" [s]="12" [b]="true" /></button>
    </div>
    <app-pop #kindPop role="menu" [under]="true" (closed)="resume()">@for (c of turns; track c.key) {<button type="button" role="menuitem" (pointerdown)="$event.preventDefault()" (click)="exec(c.run!)">@if (c.glyph) {<app-i [m]="c.glyph" [s]="18" />}<span class="grow">{{ c.label }}</span><span class="ed-typed">{{ c.typed }}</span></button>}</app-pop>
    <app-pop #inkPop role="menu" look="cmenu ed-swatches" [under]="true" (closed)="resume()">@for (c of inks; track c) {<button type="button" role="menuitem" [class]="c" [attr.aria-label]="inkName(c)" [title]="inkName(c)" (pointerdown)="$event.preventDefault()" (click)="paint(c)"><i></i></button>}</app-pop>

    <div #tip popover="manual" class="cpop pop under ed-tip" (keydown.escape)="$event.stopPropagation(); $event.preventDefault(); back()">
      @if (linking()) {
        <form (submit)="$event.preventDefault(); $event.stopPropagation(); setLink(href.value)"><input #href class="in" type="text" inputmode="url" autocomplete="off" [attr.aria-label]="t('editor.address', 'Address')" [placeholder]="'https://'" [value]="link()?.attrs?.['href'] ?? ''" (keydown.enter)="$event.preventDefault(); setLink(href.value)" /><button type="button" class="btn sm" (click)="setLink(href.value)">{{ t('common.done', 'Done') }}</button></form>
      } @else if (chip(); as c) {
        @if (c.type.name === 'date') {<app-day [label]="t('editor.date', 'Date')" [value]="c.attrs['day']" (changed)="$event && recast({ day: $event })" (done)="back()" />}
        @else {
          <input #st class="in" [attr.aria-label]="t('editor.status', 'Status')" maxlength="60" [value]="c.attrs['text']" (input)="st.value.trim() && recast({ text: st.value })" (keydown.enter)="$event.preventDefault(); back()" />
          <div class="ed-swatches" role="radiogroup" [attr.aria-label]="t('editor.colour', 'Colour')">@for (x of colors; track x) {<button type="button" role="radio" [class]="x" [attr.aria-checked]="c.attrs['color'] === x" [attr.aria-label]="inkName(x)" [title]="inkName(x)" (click)="recast({ color: x })"><i></i></button>}</div>
        }
      } @else if (link(); as l) {
        <a [href]="l.attrs['href']" target="_blank" rel="noopener noreferrer"><span>{{ l.attrs['href'] }}</span><app-i m="out" [s]="14" /></a>
        <button type="button" class="btn quiet sm icon" [attr.aria-label]="t('common.edit', 'Edit')" [title]="t('common.edit', 'Edit')" (pointerdown)="$event.preventDefault()" (click)="linking.set(true)"><app-i m="edit" [s]="16" /></button>
        <button type="button" class="btn quiet sm icon" [attr.aria-label]="t('editor.unlink', 'Remove the link')" [title]="t('editor.unlink', 'Remove the link')" (pointerdown)="$event.preventDefault()" (click)="setLink('')"><app-i m="remove" [s]="16" /></button>
      }
    </div>
  `,
})
export class Write {
  readonly value = input<Doc | null | undefined>();
  readonly label = input.required<string>();
  readonly hint = input('');
  readonly around = input.required<Around>();
  readonly first = input(false);
  readonly invalid = input(false);
  readonly changed = output<Doc>();
  private readonly http = inject(HttpClient);
  private readonly names = inject(Names);
  private readonly toasts = inject(Toasts);
  private readonly injector = inject(Injector);
  protected readonly host = inject<ElementRef<HTMLElement>>(ElementRef).nativeElement;
  private readonly at = viewChild.required<ElementRef<HTMLElement>>('at');
  private readonly asks = viewChild.required<ElementRef<HTMLElement>>('asks');
  private readonly bar = viewChild.required<ElementRef<HTMLElement>>('bar');
  private readonly tip = viewChild.required<ElementRef<HTMLElement>>('tip');
  private readonly pick = viewChild<ElementRef<HTMLInputElement>>('pick');
  protected readonly t = t;
  protected readonly press = press;
  protected readonly colors = colors;
  protected readonly inks = [...colors, ''];
  protected readonly id = `ed${++made}`;
  private readonly touch = matchMedia('(pointer: coarse)').matches;

  private view?: EditorView;
  private last?: Doc | null;
  private readonly state = signal<EditorState | undefined>(undefined, { equal: () => false });
  protected readonly here = signal(false);
  protected readonly on = signal(0);
  protected readonly linking = signal(false);
  private readonly dropped = signal(-1);
  private readonly people = signal<Person[]>([]);
  protected readonly choices = signal<Choice[]>([]);

  private readonly asked = computed(() => { const s = this.state(), a = s && askedIn(s); return a && this.here() && a.from !== this.dropped() ? a : undefined; }, { equal: (a, b) => a?.from === b?.from && a?.q === b?.q && a?.sign === b?.sign });
  protected readonly link = computed(() => { const s = this.state(); return s && linkAt(s)?.mark; });
  protected readonly chip = computed(() => { const s = this.state()?.selection; return s instanceof NodeSelection && ['date', 'status'].includes(s.node.type.name) ? s.node : undefined; });
  protected readonly corner = computed<Corner | undefined>(() => { const s = this.state(); return s && this.here() ? toChange(s, pos => this.view!.nodeDOM(pos) as HTMLElement | undefined) : undefined; });
  protected readonly cornerAt = computed(() => {
    const r = this.corner()!.at.getBoundingClientRect(), box = this.at().nativeElement.parentElement!.getBoundingClientRect();
    return { top: r.top - box.top - 12, end: Math.max(4, box.right - r.right + 6) };
  });
  private readonly picked = computed(() => { const s = this.state()?.selection; return this.here() && !!s && !s.empty && !(s instanceof NodeSelection) && !s.$from.parent.type.spec.code; });
  protected readonly all = computed(() => toInsert('', !!this.around().put));

  protected readonly formats = [
    { name: 'strong', letter: 'B', keys: press('B'), label: () => t('input.bold', 'Bold') }, { name: 'em', letter: 'I', keys: press('I'), label: () => t('editor.italic', 'Italic') },
    { name: 'underline', letter: 'U', keys: press('U'), label: () => t('editor.underline', 'Underline') }, { name: 'strike', letter: 'S', keys: press('⇧S'), label: () => t('editor.strike', 'Strikethrough') },
    { name: 'code', glyph: 'code' as const, keys: press('⇧M'), label: () => t('editor.code', 'Code') },
  ];
  protected readonly turns: Choice[] = [
    { key: 'text', label: t('editor.text', 'Normal text'), typed: '', run: (s, d) => (around(s, type => type.isInGroup('list')) ? asList(around(s, type => type.isInGroup('list'))!.node.type)(s, d) : asText(nodes['paragraph'])(s, d)) },
    ...toInsert('', false).filter(c => ['h1', 'h2', 'h3', 'bullets', 'numbered', 'tasks', 'quoted', 'code'].includes(c.key)),
  ];

  constructor() {
    afterNextRender(() => this.open());
    effect(() => {
      const v = this.value();
      if (this.view && v !== this.last) untracked(() => this.show(v));
    });
    effect(() => {
      const a = this.asked();
      untracked(() => this.offer(a));
    });
    afterRenderEffect(() => {
      const list = this.asks().nativeElement, a = this.asked(), n = this.choices().length, dom = this.view?.dom;
      const shown = !!a && !!n;
      place(list, shown ? this.view!.coordsAtPos(a.from) : undefined);
      if (!dom) return;
      dom.ariaExpanded = String(shown);
      if (shown) dom.setAttribute('aria-activedescendant', this.id + this.on()); else dom.removeAttribute('aria-activedescendant');
      document.getElementById(this.id + this.on())?.scrollIntoView({ block: 'nearest' });
    });
    afterRenderEffect(() => {
      this.state();
      const tip = this.linking() || !!this.chip() || (this.here() && !!this.link() && !this.picked()), sel = this.view?.state.selection;
      const at = sel && spanOf(this.view!, sel.from, sel.to);
      place(this.bar().nativeElement, this.picked() && !this.linking() ? at : undefined, !this.touch);
      place(this.tip().nativeElement, tip ? at : undefined);
      if (tip && (this.linking() || this.chip()?.type.name === 'status')) afterNextRender(() => { const el = this.tip().nativeElement.querySelector('input'); if (document.activeElement !== el) { el?.focus(); el?.select(); } }, { injector: this.injector });
    });
    const again = () => this.view && this.state.set(this.view.state);
    addEventListener('scroll', again, true);
    effect(onCleanup => onCleanup(() => { removeEventListener('scroll', again, true); this.view?.destroy(); }));
    effect(() => { this.names.keys(); this.names.known(); if (this.view) untracked(() => this.view!.dispatch(this.view!.state.tr)); });
  }

  private open() {
    const taking: Taking = {
      put: this.around().put, read: markdown => firstValueFrom(this.http.post<Doc>('/api/rich', { markdown })),
      refused: e => this.toasts.show(refusal(e).lines.map(l => l.text).join(' ')),
    };
    this.taking = taking;
    const redraw = new Plugin({ props: { decorations: state => this.decorated(state) } });
    const moves = (by: number): Command => () => { const n = this.choices().length; if (!this.asked() || !n) return false; this.on.update(i => (i + by + n) % n); return true; };
    const chosen: Command = () => { const c = this.asked() && this.choices()[this.on()]; if (!c) return false; this.choose(c); return true; };
    this.plugins = [
      ...written({
        'ArrowDown': moves(1), 'ArrowUp': moves(-1), 'Enter': chosen, 'Tab': chosen, 'mod-k': () => { this.linking.set(true); return true; },
        'Escape': () => { const a = this.asked(); if (!a || !this.choices().length) return false; this.dropped.set(a.from); return true; },
      }),
      typedAs, paste(taking), history(), dropCursor({ color: 'var(--accent-ink)', width: 2 }), gapCursor(), tableEditing(), redraw,
      new Plugin({ appendTransaction: (_, __, s) => (ends(s.doc) ? null : s.tr.insert(s.doc.content.size, nodes['paragraph'].create())) }),
    ];
    this.view = new EditorView(this.at().nativeElement, {
      state: this.read(this.value()), nodeViews: nodeViews(a => this.names.called(a), draw => { const on = effect(draw, { injector: this.injector }); return () => on.destroy(); }),
      attributes: { class: 'rt', role: 'textbox', 'aria-multiline': 'true', 'aria-label': this.label(), 'aria-controls': this.id },
      dispatchTransaction: tr => {
        const view = this.view!, state = view.state.apply(tr);
        view.updateState(state);
        if (tr.docChanged) { this.last = trimmed(state.doc); this.changed.emit(this.last); }
        if (tr.docChanged || tr.selectionSet) this.linking.set(false);
        this.state.set(state);
      },
      handleKeyDown: (_, e) => { if (e.key === 'Escape' && this.asked() && this.choices().length) e.stopPropagation(); return false; },
      handleClickOn: (view, _, node, pos, __, direct) => { if (!direct || !['date', 'status'].includes(node.type.name)) return false; view.dispatch(view.state.tr.setSelection(NodeSelection.create(view.state.doc, pos))); return true; },
      clipboardTextSerializer: slice => slice.content.textBetween(0, slice.content.size, '\n\n', leaf => this.leaf(leaf)),
    });
    this.last = this.value();
    this.state.set(this.view.state);
    if (this.first()) this.focus();
  }
  private taking?: Taking;
  private plugins: Plugin[] = [];

  private leaf(n: Node) { const a = n.attrs; return n.type.name === 'hardBreak' ? '\n' : n.type.name === 'mention' ? '@' + (a['name'] || this.names.called(a)) : (a['day'] ?? a['text'] ?? a['name'] ?? ''); }
  private read(doc: Doc | null | undefined) {
    const read = Node.fromJSON(schema, this.names.in(doc ?? fromText('')) && (doc ?? fromText('')));
    const whole = ends(read) ? read : read.copy(read.content.addToEnd(nodes['paragraph'].create()));
    return EditorState.create({ doc: whole, selection: Selection.atEnd(whole), plugins: this.plugins });
  }
  private show(doc: Doc | null | undefined) {
    this.last = doc;
    this.view!.updateState(this.read(doc));
    this.state.set(this.view!.state);
  }

  focus() {
    const view = this.view!;
    view.dispatch(view.state.tr.setSelection(Selection.atEnd(view.state.doc)));
    view.focus();
  }

  private decorated(state: EditorState) {
    const { doc } = state, out: Decoration[] = [];
    if (doc.childCount === 1 && doc.firstChild!.type === nodes['paragraph'] && !doc.firstChild!.content.size) out.push(Decoration.node(0, doc.firstChild!.nodeSize, { class: 'ed-ph', 'data-ph': this.hint() }));
    if (this.names.keys()) doc.descendants((n, pos) => { if (n.isText && !marks['code'].isInSet(n.marks)) for (const { key, at } of this.names.found(n.text!)) out.push(Decoration.inline(pos + at, pos + at + key.length, { class: 'rt-key' })); });
    return DecorationSet.create(doc, out);
  }

  private async offer(a: Asking | undefined) {
    this.on.set(0);
    if (!a) return this.choices.set([]);
    if (a.sign === '/') return this.choices.set(toInsert(a.q, !!this.around().put));
    const found: Choice[] = a.sign === '@' ? await this.colleagues(a.q) : (await findEmoji(a.q)).map(e => ({ key: e.emoji, label: e.names[0].replaceAll('_', ' '), emoji: e.emoji, run: (s, d) => { d?.(s.tr.insertText(e.emoji + ' ')); return true; } }));
    if (this.asked() === a) this.choices.set(found);
  }

  private async colleagues(q: string): Promise<Choice[]> {
    if (!this.people().length) this.people.set((await this.around().people?.()) ?? []);
    const words = fold(q);
    return this.people().filter(p => fold(p.name).startsWith(words) || fold(p.name).split(' ').some(w => w.startsWith(words))).slice(0, 8).map(p => ({
      key: `${p.team ? 't' : 'p'}${p.id}`, label: p.name, person: p.name, team: p.team,
      run: (s, d) => { this.names.learn(p); d?.(s.tr.replaceSelectionWith(nodes['mention'].create(p.team ? { team: p.id } : { person: p.id }), false).insertText(' ')); return true; },
    }));
  }

  protected choose(c: Choice) {
    const a = this.asked()!, view = this.view!;
    view.dispatch(view.state.tr.delete(a.from, a.to));
    this.run(c);
  }

  protected run(c: Choice) {
    const view = this.view!;
    view.focus();
    if (c.ask === 'file') return this.pick()!.nativeElement.click();
    if (c.ask === 'link') return this.linking.set(true);
    if (c.ask) { const { $from } = view.state.selection, before = $from.parent.textBetween(0, $from.parentOffset, undefined, '\ufffc'); return view.dispatch(view.state.tr.insertText((/\S$/.test(before) ? ' ' : '') + c.ask)); }
    c.run!(view.state, view.dispatch, view);
    setTimeout(() => this.tip().nativeElement.contains(document.activeElement) || view.focus());
  }

  protected resume() { this.view?.focus(); }
  protected exec(command: Command) { this.view!.focus(); command(this.view!.state, this.view!.dispatch, this.view); }
  protected toggle(mark: string) { return toggleMark(marks[mark]); }
  protected has(mark: string) { const s = this.state(); return !!s && s.doc.rangeHasMark(s.selection.from, s.selection.to, marks[mark]); }
  add(doc: Doc) {
    const view = this.view!, { state } = view, open = state.selection.$from.parent.content.size ? 0 : 1;
    view.dispatch(state.tr.replaceSelection(new Slice(Node.fromJSON(schema, doc).content, open, open)).scrollIntoView());
    view.focus();
  }
  put(files: File[]) { this.view!.focus(); send(this.view!, files, this.taking!, this.view!.state.selection.from); }
  protected back() { this.linking.set(false); const { view } = this; view!.dispatch(view!.state.tr.setSelection(Selection.near(view!.state.doc.resolve(view!.state.selection.to)))); view!.focus(); }

  protected inkName(c: string) { return ({ '': t('editor.no_colour', 'No colour'), neutral: t('editor.grey', 'Grey'), purple: t('editor.purple', 'Purple'), blue: t('editor.blue', 'Blue'), red: t('editor.red', 'Red'), yellow: t('editor.yellow', 'Yellow'), green: t('editor.green', 'Green') } as Record<string, string>)[c]; }
  protected paint(color: string) { this.exec((s, d) => { const { from, to } = s.selection, tr = s.tr.removeMark(from, to, marks['color']); d?.(color ? tr.addMark(from, to, marks['color'].create({ color })) : tr); return true; }); }

  protected recast(attrs: Record<string, unknown>) {
    const view = this.view!, { from } = view.state.selection, tr = view.state.tr.setNodeMarkup(from, null, { ...this.chip()!.attrs, ...attrs });
    view.dispatch(tr.setSelection(NodeSelection.create(tr.doc, from)));
  }

  protected setLink(typed: string) {
    const text = typed.trim(), href = !text || safe(text) ? text : /^[^\s@]+@[^\s@]+$/.test(text) ? `mailto:${text}` : `https://${text}`, view = this.view!, { state } = view;
    const { from, to } = state.selection.empty ? (linkAt(state) ?? state.selection) : state.selection, tr = state.tr.removeMark(from, to, marks['link']);
    if (href) from === to ? tr.insert(from, schema.text(text, [marks['link'].create({ href })])) : tr.addMark(from, to, marks['link'].create({ href }));
    view.dispatch(tr);
    this.linking.set(false);
    view.focus();
  }
}

const mac = /Mac|iP/.test(navigator.platform);
const press = (key: string) => (mac ? `⌘${key}` : t('editor.ctrl', 'Ctrl+{key}', { key }));

const ends = (doc: Node) => ['paragraph', 'heading'].includes(doc.lastChild!.type.name);

const trimmed = (doc: Node): Doc => {
  let to = doc.content.size;
  for (let n = doc.childCount - 1; n > 0 && doc.child(n).type === nodes['paragraph'] && !doc.child(n).content.size; n--) to -= 2;
  return doc.cut(0, to).toJSON();
};

function linkAt(state: EditorState): { mark: Mark; from: number; to: number } | undefined {
  const { $from } = state.selection, mark = marks['link'].isInSet($from.marks()) ?? ($from.nodeAfter && marks['link'].isInSet($from.nodeAfter.marks));
  if (!mark) return undefined;
  let from = $from.start(), to = from, found: { mark: Mark; from: number; to: number } | undefined;
  $from.parent.forEach((n, at) => {
    const on = mark.isInSet(n.marks), start = $from.start() + at;
    if (!on) from = start + n.nodeSize;
    else { to = start + n.nodeSize; if (from <= $from.pos && $from.pos <= to) found = { mark, from, to }; }
  });
  return found;
}

interface Spot { left: number; top: number; bottom: number }
function spanOf(view: EditorView, from: number, to: number): Spot {
  const a = view.coordsAtPos(from), b = view.coordsAtPos(to, -1);
  return { left: a.top === b.top ? a.left : Math.min(a.left, b.left), top: Math.min(a.top, b.top), bottom: Math.max(a.bottom, b.bottom) };
}

function place(el: HTMLElement, at: Spot | undefined, above = false) {
  if (!at) return void (el.matches(':popover-open') && el.hidePopover());
  if (!el.matches(':popover-open')) el.showPopover();
  const { offsetWidth: w, offsetHeight: h } = el, over = at.top - h - 8, under = at.bottom + 6, floor = visualViewport!.height + visualViewport!.offsetTop - 8;
  el.style.left = `${Math.max(8, Math.min(at.left, document.documentElement.clientWidth - w - 8))}px`;
  el.style.top = `${above ? (over > 60 ? over : under) : under + h > floor && over > 8 ? over : under}px`;
}
