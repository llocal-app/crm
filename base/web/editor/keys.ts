import { baseKeymap, chainCommands, exitCode, lift, setBlockType, toggleMark, wrapIn } from 'prosemirror-commands';
import { redo, undo } from 'prosemirror-history';
import { InputRule, inputRules, textblockTypeInputRule, undoInputRule, wrappingInputRule } from 'prosemirror-inputrules';
import { keymap } from 'prosemirror-keymap';
import { MarkType, NodeType } from 'prosemirror-model';
import { liftListItem, sinkListItem, splitListItem, wrapInList } from 'prosemirror-schema-list';
import { Command, EditorState, Selection, TextSelection, Transaction } from 'prosemirror-state';
import { goToNextCell } from 'prosemirror-tables';
import { today } from '../format';
import { Attrs } from './doc';
import { emojiNamed } from './emoji';
import { safe, schema } from './schema';

const { nodes, marks } = schema;
const isList = (type: NodeType) => type.isInGroup('list');

export function around(state: EditorState, is: (type: NodeType) => boolean) {
  const { $from } = state.selection;
  for (let d = $from.depth; d > 0; d--) if (is($from.node(d).type)) return { node: $from.node(d), pos: $from.before(d), depth: d };
  return undefined;
}

function also(state: EditorState, tr: Transaction, command: Command) {
  command(state.apply(tr), more => {
    more.steps.forEach(step => tr.step(step));
    tr.setSelection(Selection.fromJSON(tr.doc, more.selection.toJSON()));
  });
  return tr;
}

export const asText = (type: NodeType, attrs?: Attrs): Command => (state, dispatch) => {
  const on = state.selection.$from.parent;
  return setBlockType(on.hasMarkup(type, attrs) ? nodes['paragraph'] : type, attrs)(state, dispatch);
};

export const asList = (type: NodeType): Command => (state, dispatch) => {
  const list = around(state, isList);
  if (!list) return wrapInList(type)(state, dispatch);
  if (list.node.type === type) return liftListItem(list.node.child(0).type)(state, dispatch);
  if (!dispatch) return true;
  const item = type === nodes['taskList'] ? nodes['taskItem'] : nodes['listItem'], items = list.node.children.map(i => item.create(null, i.content));
  const tr = state.tr.replaceWith(list.pos, list.pos + list.node.nodeSize, type.create(null, items));
  dispatch(tr.setSelection(TextSelection.create(tr.doc, state.selection.anchor, state.selection.head)));
  return true;
};

export const within = (type: NodeType, attrs?: Attrs): Command => (state, dispatch) => {
  const on = around(state, t => t === type);
  if (!on) return wrapIn(type, attrs)(state, dispatch);
  if (on.node.hasMarkup(type, attrs ?? on.node.attrs)) return lift(state, dispatch);
  dispatch?.(state.tr.setNodeMarkup(on.pos, null, attrs));
  return true;
};

const atStart = (state: EditorState) => state.selection.empty && state.selection.$from.parentOffset === 0;

const backwards: Command = (state, dispatch) => {
  if (!atStart(state)) return false;
  const { $from } = state.selection, first = $from.depth > 1 && $from.index(-1) === 0, on = $from.node(-1);
  if ($from.parent.type !== nodes['paragraph']) return setBlockType(nodes['paragraph'])(state, dispatch);
  if (first && (on.type === nodes['listItem'] || on.type === nodes['taskItem'])) return liftListItem(on.type)(state, dispatch);
  return first && !on.type.spec['tableRole'] && on.type !== nodes['expand'] ? lift(state, dispatch) : false;
};

const fenced: Command = (state, dispatch) => {
  const { $from, empty } = state.selection, m = /^```([\w+#.-]*)$/.exec($from.parent.textContent);
  if (!empty || !m || $from.parent.type !== nodes['paragraph']) return false;
  dispatch?.(state.tr.delete($from.start(), $from.end()).setBlockType($from.start(), $from.start(), nodes['codeBlock'], { language: m[1] }));
  return true;
};

const leavesCode: Command = (state, dispatch) => {
  const { $from, empty } = state.selection;
  if (!empty || !$from.parent.type.spec.code || $from.parentOffset < $from.parent.content.size || !$from.parent.textContent.endsWith('\n\n')) return false;
  dispatch?.(also(state, state.tr.delete($from.pos - 2, $from.pos), exitCode));
  return true;
};

const below: Command = (state, dispatch, view) => {
  const { $head, empty } = state.selection, last = $head.after(1) === state.doc.content.size, holds = $head.node(1).type;
  if (!empty || !last || holds === nodes['paragraph'] || holds === nodes['heading'] || !view?.endOfTextblock('down')) return false;
  if ($head.index(0) !== state.doc.childCount - 1 || $head.pos < $head.end(1) - $head.depth) return false;
  const tr = state.tr.insert($head.after(1), nodes['paragraph'].create());
  dispatch?.(tr.setSelection(TextSelection.create(tr.doc, $head.after(1) + 1)).scrollIntoView());
  return true;
};

const newLine: Command = (state, dispatch) => {
  if (state.selection.$from.parent.type.spec.code) return exitCode(state, dispatch);
  dispatch?.(state.tr.replaceSelectionWith(nodes['hardBreak'].create()).scrollIntoView());
  return true;
};

const indent: Command = (state, dispatch) => {
  if (!state.selection.$from.parent.type.spec.code) return false;
  dispatch?.(state.tr.insertText('\t'));
  return true;
};

const plainly: Command = (state, dispatch) => {
  const { from, to } = state.selection;
  dispatch?.(state.tr.removeMark(from, to).setStoredMarks([]));
  return true;
};

const inItem = (command: (type: NodeType) => Command) => chainCommands(command(nodes['listItem']), command(nodes['taskItem']));
const { ['Mod-Enter']: _, ...base } = baseKeymap;

export const written = (more: Record<string, Command>) => [
  keymap(more),
  keymap({
    'Mod-z': undo, 'Mod-y': redo, 'Shift-Mod-z': redo,
    'Mod-b': toggleMark(marks['strong']), 'Mod-i': toggleMark(marks['em']), 'Mod-u': toggleMark(marks['underline']), 'Mod-Shift-s': toggleMark(marks['strike']),
    'Mod-Shift-m': toggleMark(marks['code']), 'Mod-e': toggleMark(marks['code']), 'Mod-Shift-,': toggleMark(marks['sub']), 'Mod-Shift-.': toggleMark(marks['sup']), 'Mod-\\': plainly,
    'Mod-Alt-0': setBlockType(nodes['paragraph']),
    ...Object.fromEntries([1, 2, 3, 4, 5, 6].map(level => [`Mod-Alt-${level}`, asText(nodes['heading'], { level })])),
    'Mod-Shift-7': asList(nodes['orderedList']), 'Mod-Shift-8': asList(nodes['bulletList']), 'Mod-Shift-9': within(nodes['blockquote']),
    'Enter': chainCommands(fenced, leavesCode, inItem(type => splitListItem(type, type === nodes['taskItem'] ? { done: false } : undefined))),
    'Shift-Enter': newLine, 'Backspace': chainCommands(undoInputRule, backwards), 'ArrowDown': below,
    'Tab': chainCommands(goToNextCell(1), inItem(sinkListItem), indent), 'Shift-Tab': chainCommands(goToNextCell(-1), inItem(liftListItem)),
  }),
  keymap(base),
];

const mark = (sign: string, type: MarkType) => {
  const c = sign[0] === '*' ? '\\*' : sign[0], s = c.repeat(sign.length);
  return new InputRule(new RegExp(`(^|[^\\w${c}])${s}([^${c}\\s](?:[^${c}]*[^${c}\\s])?)${s}$`), (state, m, start, end) => {
    const from = start + m[1].length, to = end - sign.length + 1;
    return state.tr.delete(to, end).delete(from, from + sign.length).addMark(from, to - sign.length, type.create()).removeStoredMark(type);
  });
};

const linking = (pattern: RegExp, of: (m: RegExpMatchArray) => { text: string; href: string; before?: string; after?: string }) => new InputRule(pattern, (state, m, start, end) => {
  const { text, href, before = '', after = '' } = of(m), on = state.doc.resolve(start).marks();
  if (!safe(href)) return null;
  const tr = state.tr.replaceWith(start + before.length, end, schema.text(text, marks['link'].create({ href }).addToSet(on)));
  return after ? tr.insertText(after) : tr.removeStoredMark(marks['link']);
});

const smileys: Record<string, string> = { ':)': '🙂', ':-)': '🙂', ':(': '🙁', ':D': '😃', ';)': '😉', ':P': '😛', '<3': '❤️', '(y)': '👍', '(n)': '👎', '(/)': '✅', '(x)': '❌', '(!)': '⚠️' };
const escaped = Object.keys(smileys).map(s => s.replace(/[()/]/g, '\\$&')).join('|');

const emojis = [
  new InputRule(new RegExp(`(^|\\s)(${escaped})\\s$`), (state, m, start, end) => state.tr.insertText(`${m[1]}${smileys[m[2]]} `, start, end)),
  new InputRule(/(^|\s):([a-z0-9_+-]+):$/, (state, m, start, end) => { const found = emojiNamed(m[2]); return found ? state.tr.insertText(m[1] + found, start, end) : null; }),
];

const tasks = new InputRule(/^\[([ xX]?)\]\s$/, (state, m, start, end) => {
  if (around(state, isList)?.node.type === nodes['taskList']) return null;
  const tr = also(state, state.tr.delete(start, end), asList(nodes['taskList'])), item = around(state.apply(tr), t => t === nodes['taskItem']);
  return item ? tr.setNodeMarkup(item.pos, null, { done: /x/i.test(m[1]) }) : null;
});

export const typedAs = inputRules({
  rules: [
    ...[1, 2, 3, 4, 5, 6].map(level => textblockTypeInputRule(new RegExp(`^#{${level}}\\s$`), nodes['heading'], { level })),
    tasks,
    wrappingInputRule(/^\s*[-*+]\s$/, nodes['bulletList']),
    wrappingInputRule(/^(\d{1,9})[.)]\s$/, nodes['orderedList'], m => ({ start: +m[1] }), (m, node) => node.childCount + node.attrs['start'] === +m[1]),
    wrappingInputRule(/^\s*>\s$/, nodes['blockquote']),
    wrappingInputRule(/^<>\s$/, nodes['panel'], { kind: 'decision' }),
    textblockTypeInputRule(/^```([\w+#.-]*)\s$/, nodes['codeBlock'], m => ({ language: m[1] })),
    new InputRule(/^(---|___|\*\*\*)$/, (state, _, start) => {
      const { $from } = state.selection;
      return $from.depth === 1 || $from.node(-1).type.spec.content === 'block+' ? state.tr.replaceWith($from.before(), $from.after(), [nodes['rule'].create(), nodes['paragraph'].create()]) : null;
    }),
    new InputRule(/(^|\s)\/\/$/, (state, m, start, end) => state.tr.replaceWith(start + m[1].length, end, nodes['date'].create({ day: today() }))),
    mark('**', marks['strong']), mark('__', marks['strong']), mark('*', marks['em']), mark('_', marks['em']), mark('~~', marks['strike']), mark('`', marks['code']),
    linking(/\[([^\]]+)\]\((\S+)\)$/, m => ({ text: m[1], href: m[2] })),
    linking(/(^|\s)((?:https?:\/\/|www\.)[^\s<>"]*[^\s<>".,;:!?)])\s$/, m => ({ before: m[1], text: m[2], href: m[2].startsWith('www.') ? `https://${m[2]}` : m[2], after: ' ' })),
    ...emojis,
  ],
});
