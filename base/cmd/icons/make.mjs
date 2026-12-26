// An app's icons, drawn from its mark: the glyph of that name in a sheet of glyphs, white on the app's colour. In the app's folder that
// has Playwright, as web/:
//   node ../base/cmd/icons/make.mjs src/app/crm/glyphs.css crm '#2f5bd3' src/icons
import { mkdirSync, readFileSync, writeFileSync } from 'node:fs';
import { createRequire } from 'node:module';

const [sheet, mark, accent, to] = process.argv.slice(2);
const found = readFileSync(sheet, 'utf8').match(new RegExp(`\\.i-${mark}\\{--i:url\\("data:image/svg\\+xml,([^"]+)"`));
if (!found) throw new Error(`${sheet} has no glyph .i-${mark}`);
const glyph = decodeURIComponent(found[1]).replaceAll("'black'", "'#fff'");
const { chromium } = createRequire(`${process.cwd()}/`)('playwright');
const browser = await chromium.launch(), page = await browser.newPage();
mkdirSync(to, { recursive: true });

/** How large, how much of it the mark is, and how round its corners are; a system that cuts an icon to its own shape gets it square. */
for (const [name, size, part, round] of [['192', 192, 0.61, 0.29], ['512', 512, 0.61, 0.29], ['maskable', 512, 0.46, 0], ['apple', 180, 0.58, 0], ['mark', 192, 0.84]]) {
  await page.setViewportSize({ width: size, height: size });
  await page.setContent(`<style>body{margin:0}main{height:100vh;display:grid;place-items:center;border-radius:${100 * (round ?? 0)}%;background:${round === undefined ? 'none' : `oklch(from ${accent} min(l, 0.52) c h)`}}svg{width:${100 * part}vw;height:${100 * part}vw}</style><main>${glyph}</main>`);
  writeFileSync(`${to}/icon-${name}.png`, await page.screenshot({ omitBackground: true }));
}
await browser.close();
