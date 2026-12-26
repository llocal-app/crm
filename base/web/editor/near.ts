import type { Mark, Node } from 'prosemirror-model';
import type { EditorState } from 'prosemirror-state';
import { Decoration, DecorationSet, EditorView } from 'prosemirror-view';
import { mentioned } from './doc';
import type { Names } from './names';
import { safe, schema } from './schema';

const { nodes, marks } = schema;

export const hrefOf = (typed: string) => (!typed || safe(typed) ? typed : /^[^\s@]+@[^\s@]+$/.test(typed) ? `mailto:${typed}` : `https://${typed}`);

/** What stands for a part with no words of its own, among plain ones. */
export const leafOf = (names: Names) => (n: Node): string => { const a = n.attrs; return n.type.name === 'hardBreak' ? '\n' : n.type.name === 'mention' ? mentioned(a, x => names.called(x)) : n.type.name === 'emoji' ? `:${a['name']}:` : (a['day'] ?? a['text'] ?? a['name'] ?? ''); };

export function marked({ doc }: EditorState, hint: string, names: Names) {
  const out: Decoration[] = [];
  if (doc.childCount === 1 && doc.firstChild!.type === nodes['paragraph'] && !doc.firstChild!.content.size) out.push(Decoration.node(0, doc.firstChild!.nodeSize, { class: 'ed-ph', 'data-ph': hint }));
  if (names.keys()) doc.descendants((n, pos) => { if (n.isText && !marks['code'].isInSet(n.marks)) for (const { key, at } of names.found(n.text!)) out.push(Decoration.inline(pos + at, pos + at + key.length, { class: 'rt-key' })); });
  return DecorationSet.create(doc, out);
}

export function linkAt(state: EditorState): { mark: Mark; from: number; to: number } | undefined {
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

export interface Spot { left: number; top: number; bottom: number }
export function spanOf(view: EditorView, from: number, to: number): Spot {
  const a = view.coordsAtPos(from), b = view.coordsAtPos(to, -1);
  return { left: a.top === b.top ? a.left : Math.min(a.left, b.left), top: Math.min(a.top, b.top), bottom: Math.max(a.bottom, b.bottom) };
}

export function place(el: HTMLElement, at: Spot | undefined, above = false) {
  if (!at) return void (el.matches(':popover-open') && el.hidePopover());
  if (!el.matches(':popover-open')) el.showPopover();
  const { offsetWidth: w, offsetHeight: h } = el, over = at.top - h - 8, under = at.bottom + 6, floor = visualViewport!.height + visualViewport!.offsetTop - 8;
  el.style.left = `${Math.max(8, Math.min(at.left, document.documentElement.clientWidth - w - 8))}px`;
  el.style.top = `${above ? (over > 60 ? over : under) : under + h > floor && over > 8 ? over : under}px`;
}
