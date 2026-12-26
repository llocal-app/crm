import type { Node } from 'prosemirror-model';
import type { EditorView, NodeView, NodeViewConstructor } from 'prosemirror-view';
import { t } from '../i18n';
import { Attrs, DocNode, Panel, mentioned } from './doc';
import { chip, glyph, make, media, panelGlyphs } from './read';

const typing = (e: Event) => e.target instanceof HTMLInputElement;

const change = (view: EditorView, pos: () => number | undefined, node: Node, attrs: Attrs) => view.dispatch(view.state.tr.setNodeMarkup(pos()!, null, { ...node.attrs, ...attrs }));

export const nodeViews = (called: (a: Attrs) => string, face: (is: string) => Element | string, watch: (draw: () => void) => () => void): Record<string, NodeViewConstructor> => ({
  taskItem: (node, view, pos): NodeView => {
    const box = make('button', 'rt-box') as HTMLButtonElement, contentDOM = make('div'), dom = make('li', '', box, contentDOM);
    box.type = 'button';
    box.contentEditable = 'false';
    box.role = 'checkbox';
    box.ariaLabel = t('editor.done', 'Done');
    box.onpointerdown = e => e.preventDefault();
    const draw = () => { box.replaceChildren(...(node.attrs['done'] ? [glyph('done', 14)] : [])); box.ariaChecked = String(node.attrs['done']); dom.className = node.attrs['done'] ? 'done' : ''; };
    box.onclick = () => change(view, pos, node, { done: !node.attrs['done'] });
    draw();
    return { dom, contentDOM, update: next => { if (next.type !== node.type) return false; node = next; draw(); return true; }, ignoreMutation: m => !contentDOM.contains(m.target) };
  },
  panel: (node): NodeView => {
    const mark = make('span'), contentDOM = make('div'), dom = make('div', '', mark, contentDOM);
    mark.contentEditable = 'false';
    const draw = () => { dom.className = `rt-panel ${node.attrs['kind']}`; dom.dataset['panel'] = node.attrs['kind']; mark.className = glyph(panelGlyphs[node.attrs['kind'] as Panel]).className; };
    draw();
    return { dom, contentDOM, update: next => { if (next.type !== node.type) return false; node = next; draw(); return true; } };
  },
  codeBlock: (node): NodeView => {
    const contentDOM = make('code'), dom = make('div', 'rt-code ed-code', make('pre', '', contentDOM));
    return { dom, contentDOM, update: next => next.type === node.type };
  },
  expand: (node, view, pos): NodeView => {
    const title = document.createElement('input'), contentDOM = make('div'), dom = make('div', 'rt-fold ed-fold', glyph('opens', 16), title, contentDOM);
    title.value = node.attrs['title'];
    title.placeholder = title.ariaLabel = t('editor.fold_title', 'Give it a title');
    title.oninput = () => change(view, pos, node, { title: title.value });
    title.onkeydown = e => { if (e.key === 'Enter' || e.key === 'ArrowDown') { e.preventDefault(); view.focus(); } };
    return { dom, contentDOM, update: next => { if (next.type !== node.type) return false; node = next; return true; }, stopEvent: typing, ignoreMutation: m => !contentDOM.contains(m.target) };
  },
  media: (node, view, pos): NodeView => {
    const dom = make('div', 'ed-media'), draw = () => {
      const grip = make('span', 'ed-grip'), shown = media(node.attrs), el = shown.querySelector<HTMLElement>('img, video')!;
      shown.querySelector('a')?.removeAttribute('href');
      grip.onpointerdown = e => {
        e.preventDefault();
        e.stopPropagation();
        grip.setPointerCapture(e.pointerId);
        const from = e.clientX, was = el.offsetWidth;
        let width = was;
        grip.onpointermove = m => el.setAttribute('width', String((width = Math.max(80, Math.min(Math.round(was + m.clientX - from), dom.offsetWidth)))));
        grip.onpointerup = () => { grip.onpointermove = grip.onpointerup = null; if (width !== was) change(view, pos, node, { width }); };
      };
      shown.append(grip);
      dom.replaceChildren(shown);
    };
    draw();
    return { dom, update: next => { if (next.type !== node.type) return false; if (!next.sameMarkup(node)) { node = next; draw(); } return true; }, stopEvent: e => (e.target as HTMLElement).className === 'ed-grip', ignoreMutation: () => true };
  },
  mention: (node): NodeView => {
    const dom = make('span', 'rt-at');
    return { dom, destroy: watch(() => (dom.textContent = mentioned(node.attrs, called))), ignoreMutation: () => true };
  },
  emoji: (node): NodeView => {
    const dom = make('span');
    return { dom, destroy: watch(() => dom.replaceChildren(face(`:${node.attrs['name']}:`))), ignoreMutation: () => true };
  },
  ...Object.fromEntries(['date', 'status', 'file'].map(type => [type, (node: Node): NodeView => {
    const dom = chip(node.toJSON() as DocNode, called) as HTMLElement;
    dom.removeAttribute('href');
    return { dom };
  }])),
});
