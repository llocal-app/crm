import { DOMOutputSpec, Mark, MarkSpec, Node, NodeSpec, Schema } from 'prosemirror-model';
import { dayIn } from '../format';
import { fileAt } from '../pictures/picture';
import { Attrs, colors, mentioned, panels } from './doc';
import { isVideo } from './read';

export const safe = (href: string) => /^(https?:\/\/[^\s/]|mailto:\S|tel:\S)/i.test(href);

const data = (el: HTMLElement) => JSON.parse(el.dataset['at']!) as Attrs;
const atom = (type: string, attrs: Attrs, dom: (n: Node) => DOMOutputSpec): NodeSpec => ({
  inline: true, group: 'inline', atom: true, attrs, toDOM: dom,
  parseDOM: [{ tag: `[data-chip=${type}]`, getAttrs: data }],
});
const chipped = (type: string, n: Node, cls: string, text: string): DOMOutputSpec => ['span', { class: cls, 'data-chip': type, 'data-at': JSON.stringify(n.attrs) }, text];
const holder = (tag: string, group = 'block'): NodeSpec => ({ content: 'block+', group, defining: true, parseDOM: [{ tag }], toDOM: () => [tag, 0] });
const spans = (el: HTMLTableCellElement) => ({ colspan: el.colSpan, rowspan: el.rowSpan });
const cell = (tag: 'td' | 'th', role: string): NodeSpec => ({
  content: 'block+', tableRole: role, isolating: true, attrs: { colspan: { default: 1 }, rowspan: { default: 1 }, colwidth: { default: null } },
  parseDOM: [{ tag, getAttrs: el => spans(el as HTMLTableCellElement) }],
  toDOM: n => [tag, { colspan: n.attrs['colspan'], rowspan: n.attrs['rowspan'] }, 0],
});

const nodes: Record<string, NodeSpec> = {
  doc: { content: 'block+' },
  paragraph: { content: 'inline*', group: 'block', parseDOM: [{ tag: 'p' }], toDOM: () => ['p', 0] },
  heading: {
    content: 'inline*', group: 'block', defining: true, attrs: { level: { default: 1 } },
    parseDOM: [1, 2, 3, 4, 5, 6].map(level => ({ tag: `h${level}`, attrs: { level } })), toDOM: n => [`h${n.attrs['level']}`, 0],
  },
  taskList: { content: 'taskItem+', group: 'block list', parseDOM: [{ tag: 'ul.rt-tasks' }, { tag: 'ul.contains-task-list' }], toDOM: () => ['ul', { class: 'rt-tasks' }, 0] },
  bulletList: { content: 'listItem+', group: 'block list', parseDOM: [{ tag: 'ul' }], toDOM: () => ['ul', 0] },
  orderedList: {
    content: 'listItem+', group: 'block list', attrs: { start: { default: 1 } },
    parseDOM: [{ tag: 'ol', getAttrs: el => ({ start: (el as HTMLOListElement).start }) }], toDOM: n => ['ol', { start: n.attrs['start'] }, 0],
  },
  taskItem: {
    content: 'block+', defining: true, attrs: { done: { default: false } },
    parseDOM: [{ tag: 'li', context: 'taskList/', priority: 60, getAttrs: el => ({ done: !!el.querySelector('input:checked, [aria-checked=true]') }) }],
    toDOM: n => ['li', ['span', { role: 'checkbox', 'aria-checked': String(n.attrs['done']) }], ['div', 0]],
  },
  listItem: holder('li', ''),
  codeBlock: {
    content: 'text*', group: 'block', marks: '', code: true, defining: true, attrs: { language: { default: '' } },
    parseDOM: [{ tag: 'pre', preserveWhitespace: 'full', getAttrs: el => ({ language: /language-([\w+#.-]+)/.exec(el.innerHTML)?.[1] ?? '' }) }, { tag: '.rt-lang', ignore: true }],
    toDOM: n => ['pre', ['code', n.attrs['language'] ? { class: `language-${n.attrs['language']}` } : {}, 0]],
  },
  blockquote: holder('blockquote'),
  panel: {
    content: 'block+', group: 'block', defining: true, attrs: { kind: { default: 'info' } },
    parseDOM: [{ tag: 'div[data-panel]', contentElement: ':scope > div', getAttrs: el => (panels.includes(el.dataset['panel'] as never) ? { kind: el.dataset['panel'] } : false) }],
    toDOM: n => ['div', { class: `rt-panel ${n.attrs['kind']}`, 'data-panel': n.attrs['kind'] }, ['span'], ['div', 0]],
  },
  expand: {
    content: 'block+', group: 'block', defining: true, isolating: true, attrs: { title: { default: '' } },
    parseDOM: [{ tag: 'details', contentElement: el => (el as HTMLElement).querySelector<HTMLElement>(':scope > div') ?? (el as HTMLElement), getAttrs: el => ({ title: el.querySelector('summary')?.textContent?.trim() ?? '' }) }, { tag: 'summary', ignore: true }],
    toDOM: n => ['details', ['summary', n.attrs['title']], ['div', 0]],
  },
  rule: { group: 'block', parseDOM: [{ tag: 'hr' }], toDOM: () => ['hr'] },
  table: { content: 'tableRow+', group: 'block', tableRole: 'table', isolating: true, parseDOM: [{ tag: 'table' }], toDOM: () => ['div', { class: 'rt-table' }, ['table', ['tbody', 0]]] },
  tableRow: { content: '(tableHeader | tableCell)*', tableRole: 'row', parseDOM: [{ tag: 'tr' }], toDOM: () => ['tr', 0] },
  tableHeader: cell('th', 'header_cell'),
  tableCell: cell('td', 'cell'),
  media: {
    group: 'block', atom: true, draggable: true, attrs: { file: {}, name: { default: '' }, width: { default: 0 } },
    parseDOM: [{ tag: '[data-media]', getAttrs: data }],
    toDOM: n => [isVideo(n.attrs['name']) ? 'video' : 'img', { 'data-media': '', 'data-at': JSON.stringify(n.attrs), src: fileAt(n.attrs['file']), alt: n.attrs['name'] }],
  },
  text: { group: 'inline' },
  hardBreak: { inline: true, group: 'inline', selectable: false, linebreakReplacement: true, parseDOM: [{ tag: 'br' }], toDOM: () => ['br'] },
  mention: atom('mention', { person: { default: 0 }, team: { default: 0 }, record: { default: 0 }, name: { default: '' }, called: { default: '' } }, n => chipped('mention', n, 'rt-at', mentioned(n.attrs, a => a['called']))),
  emoji: atom('emoji', { name: {} }, n => chipped('emoji', n, '', `:${n.attrs['name']}:`)),
  date: atom('date', { day: {} }, n => chipped('date', n, 'rt-date', dayIn(n.attrs['day']))),
  status: atom('status', { text: { default: '' }, color: { default: 'neutral' } }, n => chipped('status', n, `rt-status ${n.attrs['color']}`, n.attrs['text'])),
  file: atom('file', { file: {}, name: { default: '' } }, n => chipped('file', n, 'rt-file', n.attrs['name'])),
};

const simple = (tag: string, ...more: NonNullable<MarkSpec['parseDOM']>): MarkSpec => ({ parseDOM: [{ tag }, ...more], toDOM: () => [tag, 0] });

const marks: Record<string, MarkSpec> = {
  link: {
    attrs: { href: {} }, inclusive: false, toDOM: m => ['a', { href: m.attrs['href'], rel: 'noopener noreferrer' }, 0],
    parseDOM: [{ tag: 'a.rt-key', skip: true }, { tag: 'a[href]', getAttrs: el => (safe((el as HTMLAnchorElement).href) ? { href: (el as HTMLAnchorElement).href } : false) }],
  },
  strong: simple('strong', { tag: 'b', getAttrs: el => (el.style.fontWeight === 'normal' ? false : null) }, { tag: ':is(span,p):not([data-chip])', consuming: false, getAttrs: el => (/^(bold(er)?|[6-9]\d\d)$/.test(el.style.fontWeight) ? null : false) }),
  em: simple('em', { tag: 'i' }, { style: 'font-style=italic' }),
  underline: simple('u', { tag: 'ins' }),
  strike: simple('s', { tag: 'del' }, { tag: 'strike' }, { style: 'text-decoration=line-through' }),
  sub: { ...simple('sub'), excludes: 'sub sup' },
  sup: { ...simple('sup'), excludes: 'sub sup' },
  color: {
    attrs: { color: {} }, toDOM: m => ['span', { class: `rt-ink ${m.attrs['color']}`, 'data-ink': m.attrs['color'] }, 0],
    parseDOM: [{ tag: 'span[data-ink]', getAttrs: el => (colors.includes(el.dataset['ink'] as never) ? { color: el.dataset['ink'] } : false) }],
  },
  code: { ...simple('code', { tag: 'kbd' }, { tag: 'tt' }), code: true },
};

export const schema = new Schema({ nodes, marks });

/** An emoji as it stands among words: a letter, or one of the company's own by its name. */
export const smiled = (is: string, marks?: readonly Mark[]) => (is[0] === ':' ? schema.nodes['emoji'].create({ name: is.slice(1, -1) }, null, marks) : schema.text(is, marks));
