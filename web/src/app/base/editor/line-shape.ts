import { Fragment, Node, Slice } from 'prosemirror-model';
import { Transform } from 'prosemirror-transform';
import { emojiNamed } from '../emoji/emoji';
import { schema, smiled } from './schema';

const { nodes, marks } = schema;
const line = nodes['paragraph'];
const spoken = (n: Node | undefined) => n?.type === line && !!n.content.size;

// While it is written each line is a paragraph, so that a sign at its start is seen. Kept, the lines of a paragraph are one, and an empty line parts two.
export function apart(blocks: Fragment): Fragment {
  const out: Node[] = [];
  let before: Node | undefined;
  blocks.forEach(n => {
    if (n.type === nodes['blockquote']) out.push(n.copy(apart(n.content)));
    else if (!spoken(n)) out.push(n);
    else {
      if (spoken(before)) out.push(line.create());
      const lines: Node[][] = [[]];
      n.forEach(c => { if (c.type === nodes['hardBreak']) lines.push([]); else lines.at(-1)!.push(c); });
      out.push(...lines.map(l => line.create(null, l)));
    }
    if (n.type !== line || n.content.size) before = n;
  });
  return Fragment.from(out);
}

export function together(blocks: Fragment): Fragment {
  const out: Node[] = [];
  let blank = 0;
  const parted = (by: number) => { for (; by > 0; by--) out.push(line.create()); blank = 0; };
  blocks.forEach(n => {
    const last = out.at(-1);
    if (n.type === line && !n.content.size) return void blank++;
    if (spoken(n) && spoken(last)) {
      if (!blank) return void (out[out.length - 1] = last!.copy(last!.content.append(Fragment.from(nodes['hardBreak'].create())).append(n.content)));
      blank--;
    }
    parted(blank);
    out.push(n.type === nodes['blockquote'] ? n.copy(together(n.content)) : n);
  });
  parted(blank);
  return Fragment.from(out);
}

export const reshaped = (slice: Slice, by: (blocks: Fragment) => Fragment) =>
  slice.content.firstChild?.isInline ? new Slice(by(Fragment.from(line.create(null, slice.content))), 1, 1) : new Slice(by(slice.content), slice.openStart, slice.openEnd);

export const inLines = (text: string) => Slice.maxOpen(Fragment.from(text.split(/\r\n?|\n/).map(l => line.create(null, l ? schema.text(l) : undefined))));

const smileys: Record<string, string> = {
  ':)': '🙂', ':-)': '🙂', ';)': '😉', ';-)': '😉', ':(': '😞', ':-(': '😞', ':D': '😄', ':-D': '😄', ':P': '😛', ':p': '😛', ':-P': '😛', ':-p': '😛', ':o': '😮', ':O': '😮', ':|': '😐', ':/': '😕', ':-/': '😕', ":'(": '😢', '<3': '❤️', '</3': '💔',
};
const drawn = Object.keys(smileys).map(s => s.replace(/[()/|]/g, '\\$&')).join('|');
export const smiley = new RegExp(`(^|\\s)(${drawn})(?=\\s|$)`, 'g');
export const faceOf = (typed: string) => smileys[typed];
const bare = /(^|[\s(])((?:https?:\/\/|www\.)[^\s<>"]*[^\s<>".,;:!?)])/g;
const named = /(^|[^\p{L}\p{N}_:]):([\p{L}\p{N}_+'-]+(?:::skin-tone-[2-6])?):/gu;
export const addressed = (typed: string) => (typed.startsWith('www.') ? `https://${typed}` : typed);

const hollow = (n: Node): boolean => !n.isLeaf && n.type !== nodes['table'] && n.children.every(c => (c.isText ? !c.text!.trim() : c.type === nodes['hardBreak'] || (!c.isInline && hollow(c))));
function shorn(n: Node): Node {
  const all = [...n.children];
  while (all.length > 1 && hollow(all.at(-1)!)) all.pop();
  const last = all.at(-1);
  return n.copy(Fragment.from(last && ['blockquote', 'bulletList', 'orderedList', 'taskList', 'listItem', 'taskItem'].includes(last.type.name) ? [...all.slice(0, -1), shorn(last)] : all));
}

// Nobody types a space before Enter, so what a space would have made of the last words is made here.
export function finished(doc: Node): Node {
  const tr = new Transform(doc);
  doc.descendants((n, pos, on) => {
    if (!n.isText || on!.type.spec.code || n.marks.some(m => m.type === marks['code'] || m.type === marks['link'])) return;
    const all = (pattern: RegExp) => [...n.text!.matchAll(pattern)].map(m => ({ what: m[2], from: tr.mapping.map(pos + m.index + m[1].length), to: tr.mapping.map(pos + m.index + m[0].length) }));
    for (const { what, from, to } of all(bare)) tr.addMark(from, to, marks['link'].create({ href: addressed(what) }));
    for (const [pattern, face] of [[smiley, faceOf], [named, (name: string) => emojiNamed(name)]] as const) {
      for (const { what, from, to } of all(pattern).reverse()) if (face(what)) tr.replaceWith(from, to, smiled(face(what)!, n.marks));
    }
  });
  const blocks = [...shorn(tr.doc).children];
  while (blocks.length > 1 && hollow(blocks[0])) blocks.shift();
  return doc.copy(together(Fragment.from(blocks)));
}
