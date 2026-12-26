import { Fragment, Node, Slice } from 'prosemirror-model';
import { Plugin, PluginKey } from 'prosemirror-state';
import { Decoration, DecorationSet, EditorView } from 'prosemirror-view';
import type { Doc } from './doc';
import { make } from './read';
import { safe, schema } from './schema';

/** What a file became here. Of a picture that was drawn again, spared is how many bytes that saved. */
export interface Put { file: number; name: string; shown: boolean; picture?: { width: number; height: number; moves?: boolean }; spared?: number }
export type Puts = (file: File, whole?: boolean, tell?: (part: number) => void) => Promise<Put>;
export interface Taking { put?: Puts; read: (markdown: string) => Promise<Doc>; refused: (e: unknown) => void }

/** The pictures made smaller on this page, as they were picked, by the file each became. */
export const picked = new Map<number, File>();

const { nodes, marks } = schema;
const coming = new PluginKey<DecorationSet>('coming');
export const markdown = /^(#{1,6} |[-*+] |\d+[.)] |> |```|\|.+\|\s*$|---\s*$)|\*\*\S|~~\S|\[[^\]\n]+\]\((https?:|mailto:)/m;
export const formatted = /<(p|h[1-6]|ul|ol|table|strong|b|em|i|a|blockquote|img)\b/i;

export function code(data: DataTransfer) {
  const from = data.getData('vscode-editor-data');
  return from && data.getData('text/plain').includes('\n') ? nodes['codeBlock'].create({ language: JSON.parse(from).mode ?? '' }, schema.text(data.getData('text/plain').replace(/\r\n?/g, '\n'))) : undefined;
}

export const paste = (take: Taking) => new Plugin({
  key: coming,
  state: {
    init: () => DecorationSet.empty,
    apply(tr, set) {
      const { add, gone } = (tr.getMeta(coming) ?? {}) as { add?: Decoration; gone?: object };
      set = set.map(tr.mapping, tr.doc);
      if (add) set = set.add(tr.doc, [add]);
      return gone ? set.remove(set.find(undefined, undefined, spec => spec['id'] === gone)) : set;
    },
  },
  props: {
    decorations(state) { return this.getState(state); },
    transformPastedHTML: html => html.replace(/<img\b[^>]*>/gi, img => {
      const el = new DOMParser().parseFromString(img, 'text/html').querySelector('img')!;
      if (el.hasAttribute('data-media') || !/^https?:/.test(el.src)) return el.hasAttribute('data-media') ? img : '';
      const a = document.createElement('a');
      a.href = el.src;
      a.textContent = el.alt || el.src;
      return a.outerHTML;
    }),
    handlePaste(view, e) {
      const data = e.clipboardData!, html = data.getData('text/html'), text = data.getData('text/plain'), files = [...data.files];
      if (view.state.selection.$from.parent.type.spec.code) return false;
      if (files.length && take.put && !new DOMParser().parseFromString(html, 'text/html').body.textContent!.trim()) return send(view, files, take, view.state.selection.from);
      const block = code(data);
      if (block) return view.dispatch(view.state.tr.replaceSelectionWith(block).scrollIntoView()), true;
      if (safe(text.trim()) && !/\s/.test(text.trim())) return link(view, text.trim());
      if (formatted.test(html) || !markdown.test(text)) return false;
      const { from, to } = view.state.selection;
      take.read(text).then(doc => {
        const read = Node.fromJSON(schema, doc), only = read.childCount === 1 && read.firstChild!.type === nodes['paragraph'];
        view.dispatch(view.state.tr.replaceRange(from, to, only ? new Slice(read.firstChild!.content, 0, 0) : new Slice(read.content, 0, 0)).scrollIntoView());
      }, take.refused);
      return true;
    },
    handleDrop(view, e) {
      const files = [...(e.dataTransfer?.files ?? [])], at = view.posAtCoords({ left: e.clientX, top: e.clientY });
      if (!files.length || !take.put) return false;
      e.preventDefault();
      return send(view, files, take, at?.pos ?? view.state.selection.from);
    },
  },
});

export function link(view: EditorView, href: string) {
  const { state } = view, { from, to, empty } = state.selection, mark = marks['link'].create({ href });
  view.dispatch(empty ? state.tr.replaceSelectionWith(schema.text(href, [mark]), false) : state.tr.addMark(from, to, mark));
  return true;
}

export function send(view: EditorView, files: File[], take: Taking, at: number) {
  for (const file of files) {
    const id = {}, bone = make('span', 'ed-coming', make('i'), file.name);
    view.dispatch(view.state.tr.setMeta(coming, { add: Decoration.widget(at, bone, { id }) }));
    const where = () => coming.getState(view.state)!.find(undefined, undefined, spec => spec['id'] === id)[0]?.from;
    take.put!(file).then(got => {
      if (got.spared) picked.set(got.file, file);
      const pos = where();
      if (pos === undefined || view.isDestroyed) return;
      const tr = view.state.tr.setMeta(coming, { gone: id }), name = got.name, node = got.shown ? nodes['media'].create({ file: got.file, name }) : nodes['file'].create({ file: got.file, name });
      if (got.shown) {
        const $at = tr.doc.resolve(pos), empty = $at.parent.type === nodes['paragraph'] && !$at.parent.content.size;
        view.dispatch(empty ? tr.replaceWith($at.before(), $at.after(), Fragment.from([node, nodes['paragraph'].create()])) : tr.insert($at.depth ? $at.after() : pos, node));
      } else view.dispatch(tr.insert(pos, [node, schema.text(' ')]));
    }, e => {
      if (!view.isDestroyed) view.dispatch(view.state.tr.setMeta(coming, { gone: id }));
      take.refused(e);
    });
  }
  return true;
}
