export type Attrs = Record<string, any>;
export interface Mark { type: string; attrs?: Attrs }
export interface DocNode { type: string; attrs?: Attrs; content?: DocNode[]; text?: string; marks?: Mark[] }
export interface Doc extends DocNode { type: 'doc' }

export const colors = ['neutral', 'purple', 'blue', 'red', 'yellow', 'green'] as const;
export const panels = ['info', 'note', 'success', 'warning', 'error', 'decision'] as const;
export type Panel = (typeof panels)[number];

const holding = ['mention', 'emoji', 'date', 'status', 'file', 'media', 'rule', 'table'];

export const isDoc = (v: unknown): v is Doc => (v as Doc | null)?.type === 'doc';

export const blank = (n: DocNode | null | undefined): boolean => !n || (!n.text?.trim() && !holding.includes(n.type) && (n.content ?? []).every(blank));

export function walk(n: DocNode, visit: (n: DocNode) => void) {
  visit(n);
  n.content?.forEach(c => walk(c, visit));
}

export const fromText = (text: string): Doc => ({
  type: 'doc',
  content: text.split(/\n{2,}/).map(part => {
    const content = part.split('\n').flatMap((line, i) => [...(i ? [{ type: 'hardBreak' }] : []), ...(line ? [{ type: 'text', text: line }] : [])]);
    return { type: 'paragraph', ...(content.length ? { content } : {}) };
  }),
});

/** A person or a team goes by @ and their name; a record's word is whole, its sign with it. */
export const mentioned = (a: Attrs, called: (a: Attrs) => string) => (a['record'] ? called(a) : '@' + (a['name'] || called(a)));

const lines = ['paragraph', 'heading', 'codeBlock', 'tableRow', 'rule', 'media'];

export function plain(n: DocNode, called: (a: Attrs) => string = () => ''): string {
  let out = '';
  walk(n, x => {
    if (lines.includes(x.type) && out) out += ' ';
    const a = x.attrs ?? {};
    out += x.text ?? (x.type === 'mention' ? mentioned(a, called) : x.type === 'emoji' ? `:${a['name']}:` : x.type === 'date' ? a['day'] : x.type === 'status' ? a['text'] : x.type === 'file' || x.type === 'media' ? (a['name'] ?? '') : x.type === 'hardBreak' ? ' ' : '');
  });
  return out.replace(/\s+/g, ' ').trim();
}

/** How many emoji it is of, where it is of nothing else. */
export function faces(n: DocNode): number {
  const inside = n.content?.length === 1 ? n.content[0].content : undefined, seen = inside?.map(x => (x.type === 'emoji' ? 1 : x.type === 'text' && !x.marks?.length && /^[\p{Extended_Pictographic}\p{Emoji_Component}\s]+$/u.test(x.text!) && /\p{Extended_Pictographic}|\p{Regional_Indicator}/u.test(x.text!) ? [...new Intl.Segmenter().segment(x.text!.replace(/\s+/g, ''))].length : x.type === 'text' && !x.text!.trim() ? 0 : NaN));
  return seen?.reduce((a, b) => a + b, 0) || 0;
}

export function ticked(doc: Doc, path: number[]): Doc {
  const at = (n: DocNode, [i, ...rest]: number[]): DocNode =>
    i === undefined ? { ...n, attrs: { done: !n.attrs?.['done'] } } : { ...n, content: n.content!.map((c, j) => (j === i ? at(c, rest) : c)) };
  return at(doc, path) as Doc;
}
