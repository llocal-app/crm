import { readFile } from 'node:fs/promises';
import { extname, join } from 'node:path';
import { expect, Page } from '@playwright/test';

const kinds: Record<string, string> = { '.html': 'text/html', '.js': 'text/javascript', '.css': 'text/css', '.woff2': 'font/woff2' };

/** The box's own page, as `ng build box` made it, on the CRM that runs. */
export async function open(page: Page, { query = '', parts = Promise.resolve() } = {}) {
  await page.route('**/box/**', async r => {
    const name = new URL(r.request().url()).pathname.slice(5) || 'index.html';
    if (name.startsWith('chunk-')) await parts;
    await r.fulfill({ body: await readFile(join('dist/box', name)), contentType: kinds[extname(name)] });
  });
  await page.goto(`/box/${query}`);
}
export const stands = (page: Page) => expect(page.locator('.ln:not(.early)')).toBeVisible();
export const words = (page: Page) => page.getByRole('textbox', { name: /^Message #/ });
