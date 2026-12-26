import { baseKeymap, chainCommands, lift, splitBlock, toggleMark } from 'prosemirror-commands';
import { redo, undo } from 'prosemirror-history';
import { InputRule, inputRules, textblockTypeInputRule, undoInputRule, wrappingInputRule } from 'prosemirror-inputrules';
import { keymap } from 'prosemirror-keymap';
import type { Node } from 'prosemirror-model';
import { liftListItem, sinkListItem, splitListItem } from 'prosemirror-schema-list';
import { Command, EditorState, Plugin, Selection, TextSelection, Transaction } from 'prosemirror-state';
import { goToNextCell } from 'prosemirror-tables';
import type { EditorView } from 'prosemirror-view';
import { emojiNamed } from './emoji';
import { also, around, asList, atStart, backwards, inItem, indent, leavesCode, linking, mark, within } from './keys';
import { addressed, faceOf, inLines } from './line-shape';
import { schema } from './schema';

const { nodes, marks } = schema;
const inCode = (state: EditorState) => !!state.selection.$from.parent.type.spec.code;
const inQuote = (state: EditorState) => state.selection.$from.depth > 1 && state.selection.$from.node(-1).type === nodes['blockquote'];

const codeLine: Command = (state, dispatch) => inCode(state) && (dispatch?.(state.tr.insertText('\n').scrollIntoView()), true);

const leavesQuote: Command = (state, dispatch) => {
  const { $from, empty } = state.selection;
  if (!empty || !inQuote(state) || $from.parent.content.size) return false;
  const on = $from.node(-1), at = $from.index(-1), over = at > 0 && at === on.childCount - 1 && on.child(at - 1);
  if (!over || over.type !== nodes['paragraph'] || over.content.size) return false;
  dispatch?.(also(state, state.tr.delete($from.before() - over.nodeSize, $from.before()), lift).scrollIntoView());
  return true;
};

const nextLine: Command = (state, dispatch, view) => splitBlock(state, dispatch && (tr => {
  const on = state.storedMarks ?? (state.selection.$to.parentOffset ? state.selection.$from.marks() : []);
  dispatch(tr.ensureMarks(on.filter(m => !m.type.spec.code)).scrollIntoView());
}), view);

/** Another line: the next one of a list, a quote or code, and out of it where its last ones are empty. */
export const breaks = chainCommands(leavesCode, codeLine, inItem(type => splitListItem(type, type === nodes['taskItem'] ? { done: false } : undefined)), inItem(liftListItem), leavesQuote, nextLine);

const unquoted: Command = (state, dispatch) => atStart(state) && inQuote(state) && state.selection.$from.parent.type === nodes['paragraph'] && lift(state, dispatch);
const back = chainCommands(unquoted, backwards);

/** Lines chosen are one block of code, and code is lines again. */
export const asCode = (leaf: (n: Node) => string): Command => (state, dispatch) => {
  const { $from, $to } = state.selection, range = $from.blockRange($to);
  if (!range) return false;
  const [from, to] = inCode(state) ? [$from.before(), $from.after()] : [range.start, range.end], text = state.doc.textBetween(from, to, '\n', leaf), said = (t: string) => (t ? schema.text(t) : undefined);
  const tr = state.tr.replaceWith(from, to, inCode(state) ? text.split('\n').map(l => nodes['paragraph'].create(null, said(l))) : nodes['codeBlock'].create(null, said(text)));
  dispatch?.(tr.setSelection(Selection.near(tr.doc.resolve(tr.mapping.map(to)), -1)).scrollIntoView());
  return true;
};

// Nothing stands after code, a quote or a list that ends the box, so the arrow that leaves it makes the line it goes to.
const beyond = (ends: (state: EditorState, view: EditorView) => boolean): Command => (state, dispatch, view) => {
  const { $from, empty } = state.selection;
  if (!empty || ['paragraph', 'heading'].includes($from.node(1)?.type.name) || $from.end() + $from.depth < state.doc.content.size || !ends(state, view!)) return false;
  const tr = state.tr.insert(state.doc.content.size, nodes['paragraph'].create());
  dispatch?.(tr.setSelection(Selection.atEnd(tr.doc)).scrollIntoView());
  return true;
};

const offCode: Command = (state, dispatch) => {
  const { $from, empty } = state.selection, on = state.storedMarks ?? $from.marks();
  if (!empty || $from.parentOffset < $from.parent.content.size || !marks['code'].isInSet(on)) return false;
  dispatch?.(state.tr.setStoredMarks(marks['code'].removeFromSet(on)));
  return true;
};

export interface Doing { sends: () => boolean; send: () => void; link: () => void; read: () => void; leaf: (n: Node) => string }

// Only Mod+Enter sends out of code, where Enter is a line of it.
export const lineKeys = (first: Record<string, Command>, does: Doing) => {
  const run = (act: () => void): Command => () => (act(), true), code = asCode(does.leaf);
  return [
    keymap(first),
    keymap({
      'Enter': (state, dispatch, view) => (does.sends() && !inCode(state) ? run(does.send) : breaks)(state, dispatch, view),
      'Mod-Enter': run(does.send), 'Shift-Enter': breaks, 'Alt-Enter': breaks, 'Mod-Shift-Enter': code,
      'Mod-z': chainCommands(undoInputRule, undo), 'Shift-Mod-z': redo, 'Mod-y': redo,
      'Mod-b': toggleMark(marks['strong']), 'Mod-i': toggleMark(marks['em']), 'Mod-u': toggleMark(marks['underline']), 'Mod-Shift-x': toggleMark(marks['strike']), 'Mod-Shift-c': toggleMark(marks['code']),
      // With Ctrl and Alt held Windows gives the letter as the shift leaves it.
      'Mod-Alt-Shift-c': code, 'Mod-Alt-Shift-C': code, 'Mod-Shift-u': run(does.link), 'Mod-Shift-f': run(does.read),
      'Mod-Shift-7': asList(nodes['orderedList']), 'Mod-Shift-8': asList(nodes['bulletList']), 'Mod-Shift-9': within(nodes['blockquote']),
      'Backspace': back, 'ArrowDown': beyond((_, view) => view.endOfTextblock('down')), 'ArrowRight': chainCommands(offCode, beyond(({ selection: { $from } }) => $from.parentOffset === $from.parent.content.size)),
      'Tab': chainCommands(goToNextCell(1), inItem(sinkListItem), indent), 'Shift-Tab': chainCommands(goToNextCell(-1), inItem(liftListItem)),
    }),
    keymap(baseKeymap),
    // A phone's keyboard names no key, only what is about to go.
    new Plugin({ props: { handleDOMEvents: { beforeinput: (view, e) => e.inputType === 'deleteContentBackward' && back(view.state, view.dispatch) && (e.preventDefault(), true) } } }),
  ];
};

const coded = (before: string) => before.split('\x60').length % 2 === 0;
const rules = [
  ...[1, 2, 3].map(level => textblockTypeInputRule(new RegExp(`^#{${level}}\\s$`), nodes['heading'], { level })),
  wrappingInputRule(/^[-*]\s$/, nodes['bulletList']),
  wrappingInputRule(/^(\d{1,2})\.\s$/, nodes['orderedList'], m => ({ start: +m[1] }), (m, node) => node.childCount + node.attrs['start'] === +m[1]),
  wrappingInputRule(/^>\s$/, nodes['blockquote']),
  textblockTypeInputRule(/^\x60{3}$/, nodes['codeBlock']),
  mark('**', marks['strong'], coded), mark('*', marks['strong'], coded), mark('_', marks['em'], coded), mark('~', marks['strike'], coded), mark('\x60', marks['code']),
  linking(/\[([^\]]+)\]\((\S+)\)$/, m => ({ text: m[1], href: m[2] })),
  linking(/(^|[\s(])((?:https?:\/\/|www\.)[^\s<>"]*[^\s<>".,;:!?)])\s$/, m => ({ before: m[1], text: m[2], href: addressed(m[2]), after: ' ' })),
  new InputRule(/(^|\s)(\S{2,3})\s$/, (state, m, from, to) => (faceOf(m[2]) ? state.tr.insertText(`${m[1]}${faceOf(m[2])} `, from, to) : null)),
  new InputRule(/(^|[^\w:]):([a-z0-9_+-]+):$/, (state, m, from, to) => { const face = emojiNamed(m[2]); return face ? state.tr.insertText(m[1] + face, from, to) : null; }),
];
rules.forEach(rule => (rule.inCodeMark = false));
export const lineRules = inputRules({ rules });

/** The state words typed one after another would have left, for those typed before there was a box to hear them. */
export function typedInto(state: EditorState, text: string): EditorState {
  const view = { state, composing: false, dispatch(tr: Transaction) { this.state = this.state.apply(tr); } }, heard = lineRules.props.handleTextInput!;
  if (text.length > 4000) return state.apply(state.tr.replaceSelection(inLines(text)));
  for (const sign of text) {
    const { from, to } = view.state.selection;
    if (sign === '\n') breaks(view.state, tr => view.dispatch(tr));
    else if (!heard.call(lineRules, view as unknown as EditorView, from, to, sign, () => view.state.tr)) view.dispatch(view.state.tr.insertText(sign, from, to));
  }
  return view.state;
}
