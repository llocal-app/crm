import { Component, ElementRef, ViewEncapsulation, afterRenderEffect, computed, inject, input, output, signal, viewChild } from '@angular/core';
import { Router } from '@angular/router';
import { Api } from '../api';
import { dayIn } from '../format';
import { t } from '../i18n';
import { Emojis, pictured } from '../emoji/emoji';
import { Glyph, Meaning, drawing } from '../marks/marks';
import { fileAt, moving } from '../pictures/picture';
import { Attrs, Doc, DocNode, Panel, faces, mentioned, ticked } from './doc';
import { Names } from './names';

const tags: Record<string, string> = {
  paragraph: 'p', bulletList: 'ul', orderedList: 'ol', taskList: 'ul', listItem: 'li', blockquote: 'blockquote', rule: 'hr', tableRow: 'tr', tableHeader: 'th', tableCell: 'td', hardBreak: 'br',
  strong: 'strong', em: 'em', underline: 'u', strike: 's', sub: 'sub', sup: 'sup', code: 'code',
};
export const panelGlyphs: Record<Panel, Meaning> = { info: 'info', note: 'note', success: 'done', warning: 'warning', error: 'blocks', decision: 'decision' };
export const isVideo = (name: string) => /\.(mp4|webm|m4v|mov|ogv)$/i.test(name);

export function make(tag: string, cls = '', ...inside: (Node | string)[]) {
  const el = document.createElement(tag);
  if (cls) el.className = cls;
  el.append(...inside);
  return el;
}
export const glyph = (m: Meaning, size = 18) => make('span', `i i-${drawing(m)} s${size}`);
export const ending = (name: string) => (/\.(\w{1,4})$/.exec(name)?.[1] ?? '').toUpperCase();

// What the editor reads back when a person copies from here into it.
const copied = (el: HTMLElement, data: Record<string, string>) => { Object.assign(el.dataset, data); return el; };

interface Drawing { called(a: Attrs): string; link(a: Attrs): string | undefined; found: Names['found']; smiles: Emojis['found']; face(is: string): Element | string; me?: number; tick?: (path: number[]) => void }

function drawAll(nodes: DocNode[] | undefined, path: number[], d: Drawing) { return (nodes ?? []).map((n, i) => draw(n, [...path, i], d)); }

function draw(n: DocNode, path: number[], d: Drawing): Node {
  const a = n.attrs ?? {}, inside = () => drawAll(n.content, path, d);
  switch (n.type) {
    case 'heading': return make(`h${a['level']}`, '', ...inside());
    case 'orderedList': {
      const el = make('ol', '', ...inside()) as HTMLOListElement;
      el.start = a['start'] ?? 1;
      return el;
    }
    case 'taskList': return make('ul', 'rt-tasks', ...inside());
    case 'taskItem': return task(a, path, d, inside());
    case 'codeBlock': return code(n);
    case 'panel': return copied(make('div', `rt-panel ${a['kind']}`, glyph(panelGlyphs[a['kind'] as Panel]), make('div', '', ...inside())), { panel: a['kind'] });
    case 'expand': return make('details', 'rt-fold', make('summary', '', a['title'] || t('editor.fold_untitled', 'More')), make('div', '', ...inside()));
    case 'table': return make('div', 'rt-table', make('table', '', make('tbody', '', ...inside())));
    case 'tableHeader': case 'tableCell': {
      const el = make(tags[n.type], '', ...inside()) as HTMLTableCellElement;
      el.colSpan = a['colspan'] ?? 1;
      el.rowSpan = a['rowspan'] ?? 1;
      return el;
    }
    case 'media': return copied(media(a), { media: '', at: JSON.stringify(a) });
    case 'text': case 'mention': case 'emoji': case 'date': case 'status': case 'file': return phrase(n, d);
  }
  return make(tags[n.type], '', ...inside());
}

function task(a: Attrs, path: number[], d: Drawing, inside: Node[]) {
  const box = make('button', 'rt-box', ...(a['done'] ? [glyph('done', 14)] : [])) as HTMLButtonElement, body = make('div', '', ...inside);
  box.type = 'button';
  box.role = 'checkbox';
  box.ariaChecked = String(!!a['done']);
  box.ariaLabel = body.textContent;
  box.disabled = !d.tick;
  box.onclick = () => d.tick!(path);
  return make('li', a['done'] ? 'done' : '', box, body);
}

function code(n: DocNode) {
  const text = (n.content ?? []).map(c => c.text).join(''), copy = make('button', 'rt-copy', glyph('copy', 16)) as HTMLButtonElement, language = n.attrs?.['language'];
  copy.type = 'button';
  copy.ariaLabel = copy.title = t('editor.copy_code', 'Copy');
  copy.onclick = () => navigator.clipboard.writeText(text).then(() => { copy.replaceChildren(glyph('done', 16)); setTimeout(() => copy.replaceChildren(glyph('copy', 16)), 1500); });
  const pre = make('pre', '', make('code', language ? `language-${language}` : '', text));
  // Its long lines are read by scrolling, which the arrows do once it has the focus.
  pre.tabIndex = 0;
  return make('div', 'rt-code', ...(language ? [make('span', 'rt-lang', language)] : []), copy, pre);
}

export function media(a: Attrs) {
  const name = a['name'] ?? '', el = document.createElement(isVideo(name) ? 'video' : 'img');
  el.src = fileAt(a['file']);
  if (a['width']) el.width = a['width'];
  if (el instanceof HTMLVideoElement) { el.controls = true; el.preload = 'metadata'; el.ariaLabel = name; return make('div', 'rt-media', el); }
  el.alt = name;
  el.loading = 'lazy';
  return make('div', 'rt-media', link(el.src, '', el), ...(/\.gif$/i.test(name) ? [moving(el, a['file'])] : []));
}

function link(href: string, cls: string, ...inside: (Node | string)[]) {
  const el = make('a', cls, ...inside) as HTMLAnchorElement;
  el.href = href;
  if (!href.startsWith('/') || href.startsWith('/api/')) { el.target = '_blank'; el.rel = 'noopener noreferrer'; }
  return el;
}

export function chip(n: DocNode, called: (a: Attrs) => string, me?: number, to?: string) {
  const a = n.attrs ?? {};
  switch (n.type) {
    case 'mention': return to ? link(to, 'rt-at', called(a)) : make('span', `rt-at${me && a['person'] === me ? ' rt-me' : ''}`, mentioned(a, called));
    case 'date': return make('time', 'rt-date', dayIn(a['day']));
    case 'status': return make('span', `rt-status ${a['color']}`, a['text']);
  }
  return link(fileAt(a['file']), 'rt-file', make('b', '', ending(a['name'] ?? '')), a['name'] ?? '');
}

function phrase(n: DocNode, d: Drawing): Node {
  const plainly = !n.marks?.some(m => m.type === 'link' || m.type === 'code');
  let out: Node = n.type === 'emoji' ? copied(make('span', '', d.face(`:${n.attrs!['name']}:`)), { chip: 'emoji', at: JSON.stringify(n.attrs) }) : n.type !== 'text' ? copied(chip(n, d.called, d.me, d.link(n.attrs ?? {})), { chip: n.type, at: JSON.stringify(n.attrs ?? {}) }) : plainly ? keyed(n.text!, d) : document.createTextNode(n.text!);
  for (const m of [...(n.marks ?? [])].reverse()) out = m.type === 'link' ? link(ours(m.attrs!['href']), '', out) : m.type === 'color' ? copied(make('span', `rt-ink ${m.attrs!['color']}`, out), { ink: m.attrs!['color'] }) : make(tags[m.type], '', out);
  return out;
}

const ours = (href: string) => (href.startsWith(location.origin + '/') ? href.slice(location.origin.length) : href);

function keyed(text: string, d: Drawing): Node {
  const out = document.createDocumentFragment();
  let at = 0;
  const keys = d.found(text).map(({ key, at, to }) => ({ key, at, el: () => Object.assign(link(to.link!, `rt-key${to.over ? ' over' : ''}`, key), { title: to.name }) }));
  for (const { key, at: from, el } of [...keys, ...d.smiles(text).map(({ key, at, is }) => ({ key, at, el: () => d.face(is) }))].sort((a, b) => a.at - b.at)) {
    out.append(text.slice(at, from), el());
    at = from + key.length;
  }
  out.append(text.slice(at));
  return out;
}

@Component({
  selector: 'app-read',
  styleUrls: ['./read.css', '../emoji/emoji.css', '../pictures/pictures.css'],
  encapsulation: ViewEncapsulation.None,
  imports: [Glyph],
  host: { class: 'rt-host' },
  template: `
    <div #box class="rt" [class.rt-faces]="alone()" [class.cut]="cut() && !open()" [style.--fold.px]="fold() || null" (click)="go($event)"></div>
    @if (cut()) {<button type="button" class="rt-more" [attr.aria-expanded]="open()" (click)="open.set(!open())"><app-i [m]="open() ? 'folds' : 'opens'" [s]="12" [b]="true" />{{ open() ? t('editor.less', 'Show less') : t('editor.more', 'Show all') }}</button>}
  `,
})
export class Read {
  readonly doc = input.required<Doc>();
  readonly may = input(false);
  readonly fold = input(0);
  /** Draws a message that is of emoji alone large. */
  readonly large = input(false);
  readonly ticked = output<Doc>();
  private readonly api = inject(Api);
  private readonly names = inject(Names);
  private readonly emojis = inject(Emojis);
  private readonly router = inject(Router);
  private readonly box = viewChild.required<ElementRef<HTMLElement>>('box');
  protected readonly alone = computed(() => { const n = this.large() ? faces(this.doc()) : 0; return n > 0 && n <= 23; });
  protected readonly cut = signal(false);
  protected readonly open = signal(false);
  protected readonly t = t;
  private readonly drawing = computed<Drawing>(() => {
    const doc = this.doc(), names = this.names.in(doc);
    return { called: a => names.called(a), link: a => names.link(a), found: text => names.found(text), smiles: text => this.emojis.found(text), face: this.emojis.face, me: this.api.me()?.id, tick: this.may() ? path => this.ticked.emit(ticked(doc, path)) : undefined };
  });

  constructor() {
    afterRenderEffect(() => {
      const el = this.box().nativeElement;
      el.replaceChildren(...drawAll(this.doc().content, [], this.drawing()));
      this.cut.set(!!this.fold() && el.scrollHeight > this.fold() + 48);
    });
  }

  protected go(e: MouseEvent) {
    const to = (e.target as HTMLElement).closest('a')?.getAttribute('href');
    if (!to?.startsWith('/') || to.startsWith('/api/') || e.metaKey || e.ctrlKey || e.shiftKey) return;
    e.preventDefault();
    this.router.navigateByUrl(to);
  }
}
