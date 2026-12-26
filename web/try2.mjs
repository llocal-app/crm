import { chromium } from '@playwright/test';
import { readFileSync } from 'node:fs';
const en = JSON.parse(readFileSync('/tmp/lane-pics/npm/eb/package/en/data.json')), flags = en.filter(e => e.group === 9 && (/[\u{1F1E6}-\u{1F1FF}]/u.test(e.emoji) || /\u{E007F}/u.test(e.emoji))).map(e => e.emoji);
const browser = await chromium.launch({ args: ['--no-proxy-server', '--allow-file-access-from-files'] }), page = await browser.newPage({ viewport: { width: 940, height: 900 } });
await page.goto('file:///tmp/lane-pics/npm/tools/flags.html');
await page.evaluate(f => { a.textContent = f; b.textContent = f; }, flags.join(' '));
await page.waitForTimeout(500);
await page.screenshot({ path: '/tmp/lane-pics/flags.png' });
await browser.close();
