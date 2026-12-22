import type { Gemoji } from 'gemoji';

let all: Gemoji[] | undefined;
const often = ['👍', '❤️', '🎉', '😄', '👀', '✅', '🙏', '🚀'];

export const reactions = often.slice(0, 6);
export const emojiNamed = (name: string) => all?.find(e => e.names.includes(name))?.emoji;

export async function findEmoji(q: string): Promise<Gemoji[]> {
  all ??= (await import('gemoji')).gemoji;
  if (!q) return often.flatMap(o => all!.filter(e => e.emoji === o));
  const rank = (e: Gemoji) => (e.names.some(n => n === q) ? 0 : e.names.some(n => n.startsWith(q)) ? 1 : e.tags.some(n => n.startsWith(q)) ? 2 : e.names.some(n => n.includes(q)) ? 3 : 4);
  return all.map(e => [rank(e), e] as const).filter(([n]) => n < 4).sort(([a], [b]) => a - b).slice(0, 48).map(([, e]) => e);
}
