// The emoji there are, from emojibase-data (18.0.0 now) unpacked in a folder, written into web/emoji a group a paragraph, in one order:
//   node base/cmd/emoji/make.mjs <folder>
import { readFileSync, writeFileSync } from 'node:fs';

const from = process.argv[2], to = new URL('../../web/emoji/', import.meta.url);
const read = file => JSON.parse(readFileSync(`${from}/${file}`, 'utf8'));
const list = x => (x === undefined ? [] : [x].flat());
const [slack, github, plain] = ['iamcal', 'github', 'emojibase'].map(set => read(`en/shortcodes/${set}.json`));
const groups = [[0, 1], [3], [4], [6], [5], [7], [8], [9]];
const all = read('en/data.json').sort((a, b) => a.order - b.order), grouped = groups.map(these => all.filter(e => these.includes(e.group)));

const toned = emoji => emoji.replace(/(?<!\u200d(?=🤝))\p{Emoji_Modifier_Base}\ufe0f?/gu, person => person.replace('\ufe0f', '') + '🏽');
for (const e of all) {
  const medium = e.skins?.find(s => list(s.tone).every(t => t === 3)).emoji;
  if (medium && e.version < 18 && toned(e.emoji) !== medium) throw new Error(`${e.emoji} takes its tones some other way`);
}

const taken = new Set(Object.values(slack).flat());
const named = e => [...new Set([...list(slack[e.hexcode]), ...list(github[e.hexcode]).filter(n => !taken.has(n))])];
const names = new Map(all.map(e => [e, named(e).length ? named(e) : list(plain[e.hexcode])]));
const words = (e, said) => { const parts = new Set(said); return [...new Set((e.tags ?? []).flatMap(tag => tag.toLowerCase().split(/[\s-]+/)))].filter(w => w && !parts.has(w)).join(' '); };
const lines = line => grouped.map(group => group.map(line).join('\n')).join('\n\n');

const write = (name, line) => writeFileSync(new URL(name, to), JSON.stringify(lines(line)) + '\n');

write('faces.json', e => `${e.emoji}${e.skins ? '~' : ''}${e.version > 14 ? `^${Math.floor(e.version)}` : ''} ${names.get(e).join(' ')}|${words(e, names.get(e).flatMap(n => n.split(/[_-]/)))}`);
for (const lang of ['pl']) {
  const there = new Map(read(`${lang}/data.json`).map(e => [e.hexcode, e]));
  write(`words-${lang}.json`, e => { const said = there.get(e.hexcode); return `${said.label}|${words(said, said.label.toLowerCase().split(/[\s-]+/))}`; });
}
