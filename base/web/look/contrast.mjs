import { readFileSync } from 'node:fs';
import { dirname, join, resolve } from 'node:path';
import { chromium } from '@playwright/test';

// Holds every pair of a word and what it stands on to 4.5, and of a mark to 3, in both looks and under any accent. Run from an app's
// web folder; what it is given names pairs of the app's own, as "ink / column", and "~" for a mark's: -v says what each comes to.
const sheet = file => readFileSync(file, 'utf8').replace(/@import "(\.[^"]+)";/g, (_, at) => sheet(join(dirname(file), at)));
const css = sheet(resolve('src/styles.css'));
const accents = [/--accent: ([^;]+);/.exec(css)[1], '#0f766e', '#16a34a', '#ca8a04', '#ea580c', '#e11d48', '#7c3aed', '#db2777', '#0891b2', '#4f46e5', '#facc15'];
const each = (words, grounds) => words.flatMap(w => grounds.map(on => [w, on]));
const plain = ['ground', 'surface', 'ground < wash', 'surface < wash', 'surface < wash-strong', 'ground < wash-strong'], chosen = ['accent-wash', 'accent-tint'];
const hues = [0, 40, 80, 120, 160, 200, 240, 280, 320];
const own = mark => process.argv.slice(2).filter(a => a.includes(mark)).map(a => a.split(mark).map(s => s.trim()));

const words = [
  ...each(['ink', 'ink-soft', 'ink-mute'], [...plain, ...chosen]), ...each(['accent-ink'], [...plain.slice(0, 5), ...chosen]),
  ...each(['ink', 'ink-soft'], ['raised', 'neutral-wash', 'good-wash', 'warn-wash', 'bad-wash', 'info-wash']), ['placeholder', 'surface'], ['raised-mute', 'raised'],
  ...each(['good', 'warn', 'bad'], ['ground', 'surface', 'accent-wash']), ...['good', 'warn', 'bad', 'info', 'violet'].map(c => [c, `${c}-wash`]), ['info', 'surface'],
  ...each(['surface'], ['ink', 'good', 'warn', 'bad']), ...each(['on-accent'], ['accent-fill', 'accent-fill-hover', 'night']),
  ...each(['on-float', 'on-float-soft', 'on-float-mute'], ['float']), ['on-float', 'night'], ['on-bright', 'chart-warn'], ...each(['on-paper', 'on-paper-mute'], ['paper']),
  ...hues.map(h => [`hue-ink:${h}`, `hue-wash:${h}`]), ...own('/'),
];
const marks = [['edge', 'surface'], ...each(['accent-mark', 'focus', 'good', 'bad'], ['ground', 'surface']), ['accent-ink', 'accent-tint'], ...hues.map(h => [`hue-strong:${h}`, `hue-pale:${h}`]), ...own('~')];

const browser = await chromium.launch({ args: ['--no-proxy-server'] }), page = await browser.newPage();
await page.route('**/*', route => route.abort());
await page.setContent(`<style>${css}</style><canvas width="1" height="1"></canvas>`);
let faint = 0;
for (const look of ['light', 'dark']) for (const accent of accents) {
  const measured = await page.evaluate(([look, accent, pairs]) => {
    document.documentElement.dataset.look = look;
    document.documentElement.style.setProperty('--accent', accent);
    const c = document.querySelector('canvas').getContext('2d', { willReadFrequently: true }), probe = document.body;
    const said = name => { const [token, hue] = name.split(':'); probe.style.color = hue ? `oklch(var(--${token}) ${hue})` : `var(--${token})`; return getComputedStyle(probe).color; };
    const drawn = layers => { c.clearRect(0, 0, 1, 1); for (const l of layers) { c.fillStyle = said(l); c.fillRect(0, 0, 1, 1); } return [...c.getImageData(0, 0, 1, 1).data].slice(0, 3); };
    const light = rgb => rgb.map(v => v / 255).map(v => (v <= 0.04045 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4)).reduce((n, v, i) => n + v * [0.2126, 0.7152, 0.0722][i], 0);
    return pairs.map(([on, under]) => { const base = under.split(' < '), a = light(drawn([...base, on])), b = light(drawn(base)); return (Math.max(a, b) + 0.05) / (Math.min(a, b) + 0.05); });
  }, [look, accent, [...words, ...marks]]);
  [...words, ...marks].forEach(([on, under], i) => {
    const least = i < words.length ? 4.5 : 3;
    if (measured[i] < least) faint++;
    if (measured[i] < least || process.argv.includes('-v')) console.log(`${look}, ${accent}: ${on} on ${under} is ${measured[i].toFixed(2)}${measured[i] < least ? `, less than ${least}` : ''}`);
  });
}
await browser.close();
console.log(faint ? `${faint} too faint` : `${words.length + marks.length} pairs hold in both looks, under ${accents.length} accents`);
process.exit(faint ? 1 : 0);
