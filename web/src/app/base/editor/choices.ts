import type { Node, NodeType } from 'prosemirror-model';
import { Command, EditorState, NodeSelection, TextSelection } from 'prosemirror-state';
import { addColumnAfter, addColumnBefore, addRowAfter, addRowBefore, deleteColumn, deleteRow, deleteTable, mergeCells, splitCell, toggleHeaderRow } from 'prosemirror-tables';
import { fold, today } from '../format';
import { t } from '../i18n';
import type { Meaning } from '../marks/marks';
import { Panel, panels } from './doc';
import { around, asList, asText, within } from './keys';
import { picked } from './paste';
import { panelGlyphs } from './read';
import { schema } from './schema';

const { nodes } = schema;

export interface Choice { key: string; label: string; glyph?: Meaning; person?: string; team?: boolean; emoji?: string; typed?: string; also?: string; on?: boolean; run?: Command; ask?: '@' | ':' | 'file' | 'link' | 'whole' }
export interface Corner { at: HTMLElement; label: string; glyph?: Meaning; choices: Choice[] }

export const panelNames: Record<Panel, () => string> = {
  info: () => t('editor.info', 'Info panel'), note: () => t('editor.note', 'Note panel'), success: () => t('editor.success', 'Success panel'),
  warning: () => t('editor.warning', 'Warning panel'), error: () => t('editor.error', 'Error panel'), decision: () => t('editor.decision', 'Decision'),
};

const puts = (make: () => Node, pick = false): Command => (state, dispatch) => {
  const tr = state.tr.replaceSelectionWith(make());
  if (pick) tr.setSelection(NodeSelection.create(tr.doc, tr.selection.from - 1));
  dispatch?.(tr.scrollIntoView());
  return true;
};

const table: Command = (state, dispatch) => {
  const row = (type: NodeType) => nodes['tableRow'].create(null, [1, 2, 3].map(() => type.createAndFill()!));
  const tr = state.tr.replaceSelectionWith(nodes['table'].create(null, [row(nodes['tableHeader']), row(nodes['tableCell']), row(nodes['tableCell'])]));
  const first = tr.mapping.map(state.selection.from, -1);
  dispatch?.(tr.setSelection(TextSelection.near(tr.doc.resolve(first))).scrollIntoView());
  return true;
};

export function toInsert(q: string, files: boolean): Choice[] {
  const heading = (level: number): Choice => ({ key: `h${level}`, label: t('editor.heading', 'Heading {n}', { n: level }), glyph: 'heading', typed: '#'.repeat(level), run: asText(nodes['heading'], { level }) });
  const all: Choice[] = [
    heading(1), heading(2), heading(3),
    { key: 'bullets', label: t('editor.bullets', 'Bullet list'), glyph: 'bullets', typed: '-', run: asList(nodes['bulletList']) },
    { key: 'numbered', label: t('editor.numbered', 'Numbered list'), glyph: 'numbered', typed: '1.', run: asList(nodes['orderedList']) },
    { key: 'tasks', label: t('editor.tasks', 'Action items'), also: 'checklist todo task', glyph: 'checklist', typed: '[]', run: asList(nodes['taskList']) },
    ...(files ? [{ key: 'file', label: t('editor.file', 'Picture, video or file'), also: 'image attachment upload', glyph: 'picture', ask: 'file' } as Choice] : []),
    { key: 'mention', label: t('editor.mention', 'Mention'), glyph: 'mention', typed: '@', ask: '@' },
    { key: 'table', label: t('editor.table', 'Table'), glyph: 'table', run: table },
    { key: 'code', label: t('editor.code', 'Code'), also: 'snippet', glyph: 'code', typed: '\x60\x60\x60', run: asText(nodes['codeBlock']) },
    { key: 'link', label: t('input.link', 'Link'), also: 'url', glyph: 'link', ask: 'link' },
    { key: 'quoted', label: t('editor.quote', 'Quote'), glyph: 'quoted', typed: '>', run: within(nodes['blockquote']) },
    ...panels.map((kind): Choice => ({ key: kind, label: panelNames[kind](), glyph: panelGlyphs[kind], typed: kind === 'decision' ? '<>' : undefined, run: within(nodes['panel'], { kind }) })),
    { key: 'expand', label: t('editor.expand', 'Expand'), also: 'fold details collapse section', glyph: 'folded', run: within(nodes['expand'], { title: '' }) },
    { key: 'rule', label: t('editor.rule', 'Divider'), also: 'line rule', glyph: 'line', typed: '---', run: puts(() => nodes['rule'].create()) },
    { key: 'date', label: t('editor.date', 'Date'), glyph: 'date', typed: '//', run: puts(() => nodes['date'].create({ day: today() }), true) },
    { key: 'status', label: t('editor.status', 'Status'), also: 'lozenge', glyph: 'status-mark', run: puts(() => nodes['status'].create({ text: t('editor.status_new', 'To do') }), true) },
    { key: 'emoji', label: t('editor.emoji', 'Emoji'), glyph: 'emoji', typed: ':', ask: ':' },
  ];
  const words = fold(q).trim();
  return all.filter(c => !words || fold(`${c.label} ${c.also ?? ''}`).split(/\s+/).some(w => w.startsWith(words)) || fold(c.label).startsWith(words));
}

const languages = ['', 'bash', 'c', 'c#', 'c++', 'css', 'diff', 'go', 'html', 'java', 'javascript', 'json', 'kotlin', 'markdown', 'php', 'python', 'ruby', 'rust', 'sql', 'swift', 'typescript', 'xml', 'yaml'];

export function toChange(state: EditorState, dom: (pos: number) => HTMLElement | undefined): Corner | undefined {
  const on = around(state, type => ['table', 'panel', 'codeBlock'].includes(type.name)), chosen = state.selection instanceof NodeSelection && state.selection.node.type === nodes['media'] ? state.selection : undefined;
  const pos = chosen?.from ?? on?.pos, node = chosen?.node ?? on?.node, at = pos === undefined ? undefined : dom(pos);
  if (!node || !at) return undefined;
  const set = (attrs: Record<string, unknown>): Command => (s, dispatch) => { dispatch?.(s.tr.setNodeMarkup(pos!, null, { ...node.attrs, ...attrs })); return true; };
  const remove: Choice = { key: 'remove', label: t('common.delete', 'Delete'), glyph: 'delete', run: (s, dispatch) => { dispatch?.(s.tr.delete(pos!, pos! + node.nodeSize)); return true; } };
  switch (node.type.name) {
    case 'media': return {
      at, label: t('editor.size', 'Size'), glyph: 'adjust',
      choices: [...([[240, t('editor.small', 'Small')], [480, t('editor.medium', 'Medium')], [0, t('editor.full', 'Its own size')]] as const).map(([width, label]) => ({ key: `w${width}`, label, on: node.attrs['width'] === width, run: set({ width }) })), ...(picked.has(node.attrs['file']) ? [{ key: 'whole', label: t('line.whole', 'Send original'), glyph: 'picture', ask: 'whole' } as Choice] : []), remove],
    };
    case 'panel': return { at, label: panelNames[node.attrs['kind'] as Panel](), glyph: panelGlyphs[node.attrs['kind'] as Panel], choices: [...panels.map(kind => ({ key: kind, label: panelNames[kind](), glyph: panelGlyphs[kind], on: node.attrs['kind'] === kind, run: set({ kind }) })), remove] };
    case 'codeBlock': {
      const now = node.attrs['language'] as string, none = t('editor.no_language', 'No language');
      return { at, label: now || none, choices: languages.map(language => ({ key: language, label: language || none, on: now === language, run: set({ language }) })) };
    }
  }
  const can = (key: string, label: string, run: Command, glyph?: Meaning): Choice[] => (run(state) ? [{ key, label, glyph, run }] : []);
  return {
    at, label: t('editor.table', 'Table'), glyph: 'table',
    choices: [
      ...can('below', t('editor.row_below', 'Add a row below'), addRowAfter), ...can('above', t('editor.row_above', 'Add a row above'), addRowBefore),
      ...can('after', t('editor.column_after', 'Add a column after'), addColumnAfter), ...can('before', t('editor.column_before', 'Add a column before'), addColumnBefore),
      ...can('header', t('editor.header_row', 'Header row'), toggleHeaderRow), ...can('merge', t('editor.merge', 'Merge cells'), mergeCells), ...can('split', t('editor.split', 'Split the cell'), splitCell),
      ...can('row', t('editor.delete_row', 'Delete the row'), deleteRow), ...can('column', t('editor.delete_column', 'Delete the column'), deleteColumn), ...can('table', t('editor.delete_table', 'Delete the table'), deleteTable, 'delete'),
    ],
  };
}
