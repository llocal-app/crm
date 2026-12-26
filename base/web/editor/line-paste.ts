import { Node, Slice } from 'prosemirror-model';
import { Plugin } from 'prosemirror-state';
import type { EditorView } from 'prosemirror-view';
import { emojiNamed } from '../emoji/emoji';
import type { Doc } from './doc';
import { apart, inLines, reshaped, together } from './line-shape';
import { code, formatted, link, markdown } from './paste';
import { safe, schema } from './schema';

export interface Takes { put: (files: File[]) => boolean; read: (markdown: string) => Promise<Doc>; refused: (e: unknown) => void; waits: (on: Promise<void>) => void }

const coded = /(^|[\s(])\x60[^\x60\n]+\x60(?=$|[\s).,:;!?])/m;
const face = /^(:[\p{L}\p{N}_+'-]+(?:::skin-tone-[2-6])?:|\p{Extended_Pictographic}\S*)$/u;
const listed = (n: ChildNode | null): n is HTMLElement => n instanceof HTMLElement && n.matches('ul,ol');
const flat = (el: Element | null) => el instanceof HTMLElement && el.tagName === 'P' && (/^0/.test(el.style.marginBottom) || /^Mso/.test(el.className));

function goesOn(above: HTMLElement, list: HTMLElement, deep: number) {
  const last = above.lastElementChild!, within = last.lastElementChild;
  if (deep && listed(within)) goesOn(within, list, deep - 1);
  else if (deep) last.append(list);
  else if (above.tagName !== list.tagName) above.after(list);
  else { above.append(...list.children); list.remove(); }
}

// A program that writes letters and papers gives each line a paragraph with no room round it, and a chat its emoji as pictures and a list within a list as one beside it.
function tidy(html: string) {
  const page = new DOMParser().parseFromString(html, 'text/html');
  for (const img of page.querySelectorAll('img')) {
    const alt = img.dataset['stringifyEmoji'] ?? img.alt;
    if (face.test(alt)) img.replaceWith(emojiNamed(alt.slice(1, -1)) ?? alt);
    else if (/^https?:/.test(img.src)) img.replaceWith(Object.assign(page.createElement('a'), { href: img.src, textContent: img.alt || img.src }));
    else img.remove();
  }
  for (const list of page.querySelectorAll<HTMLElement>(':is(ul,ol)[data-indent]')) {
    const above = list.previousSibling;
    if (listed(above)) goesOn(above, list, Number(list.dataset['indent']));
  }
  for (const p of page.querySelectorAll('p')) {
    for (let next = p.nextElementSibling; flat(p) && (flat(next) || next?.tagName === 'BR'); next = p.nextElementSibling) {
      p.append(page.createElement('br'), ...(next!.tagName === 'BR' ? [] : next!.childNodes));
      next!.remove();
    }
  }
  return page.head.innerHTML + page.body.innerHTML;
}

export function insert(view: EditorView, doc: Doc, from = view.state.selection.from, to = view.state.selection.to) {
  const { content } = Node.fromJSON(schema, doc), open = content.childCount === 1 && content.firstChild!.type === schema.nodes['paragraph'] ? 1 : 0;
  view.dispatch(view.state.tr.replaceRange(from, to, reshaped(new Slice(content, open, open), apart)).scrollIntoView());
}

export function linePaste(take: Takes) {
  let lined = false, plainly = false;
  return new Plugin({
    props: {
      transformPastedText: (text, plain) => { lined = true; plainly = plain; return text; },
      transformPastedHTML: html => { plainly = false; return tidy(html); },
      clipboardTextParser: text => inLines(text),
      transformPasted: slice => { const as = lined ? slice : reshaped(slice, apart); lined = false; return as; },
      transformCopied: slice => reshaped(slice, together),
      handlePaste(view, e) {
        const data = e.clipboardData!, html = data.getData('text/html'), text = data.getData('text/plain'), files = [...data.files];
        if (view.state.selection.$from.parent.type.spec.code) return false;
        if (files.length && !new DOMParser().parseFromString(html, 'text/html').body.textContent!.trim() && take.put(files)) return true;
        if (plainly) return false;
        const block = code(data);
        if (block) return view.dispatch(view.state.tr.replaceSelectionWith(block).scrollIntoView()), true;
        if (safe(text.trim()) && !/\s/.test(text.trim())) return link(view, text.trim());
        if (formatted.test(html) || !(markdown.test(text) || coded.test(text))) return false;
        const { from, to } = view.state.selection;
        take.waits(take.read(text).then(doc => insert(view, doc, from, to), take.refused));
        return true;
      },
      handleDrop(_, e) {
        const files = [...(e.dataTransfer?.files ?? [])];
        if (!files.length || !take.put(files)) return false;
        e.preventDefault();
        return true;
      },
    },
  });
}
