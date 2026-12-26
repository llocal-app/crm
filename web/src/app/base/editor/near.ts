import type { Mark } from 'prosemirror-model';
import type { EditorState } from 'prosemirror-state';
import type { EditorView } from 'prosemirror-view';
import { schema } from './schema';

const { marks } = schema;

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
