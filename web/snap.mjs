// snap.mjs <path> <out.png> [person index] [width] [full|view] [js to run before]: a quick look at one page.
import { chromium } from '@playwright/test';
const [, , path, out, who = '0', width = '1280', mode = 'full', act = ''] = process.argv;
const base = process.env.CRM_URL ?? 'http://localhost:8330';
const phone = +width < 640;
const browser = await chromium.launch();
const context = await browser.newContext({ viewport: { width: +width, height: phone ? 844 : 900 }, deviceScaleFactor: 1, hasTouch: phone, isMobile: phone });
await context.addCookies([{ name: 'llocal_dev_as', value: who, url: base }]);
const page = await context.newPage();
page.on('console', m => m.type() === 'error' && console.log('console:', m.text()));
page.on('pageerror', e => console.log('pageerror:', e.message));
await page.goto(base + path);
await page.waitForLoadState('networkidle');
if (act) { await eval(`(async () => { ${act} })()`); await page.waitForTimeout(400); }
await page.screenshot({ path: out, fullPage: mode === 'full', animations: 'disabled' });
await browser.close();
