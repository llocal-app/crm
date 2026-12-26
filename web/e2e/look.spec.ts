import { expect, test } from '@playwright/test';
import { shot } from './kit';

test('light or dark, as the device says or as the person chose, from the first paint and wherever they sign in @both', async ({ page, browser, baseURL }) => {
  const html = page.locator('html');
  await page.emulateMedia({ colorScheme: 'dark' });
  // What the page is drawn in before its sheet has come.
  await page.route('**/styles-*.css', route => route.abort());
  await page.goto('/');
  await expect(html).toHaveCSS('color-scheme', 'dark');
  await page.unroute('**/styles-*.css');
  await page.reload();
  await page.emulateMedia({ colorScheme: 'light' });
  await expect(html).toHaveCSS('color-scheme', 'light');

  const theme = page.getByRole('group', { name: 'Theme' });
  const kept = page.waitForResponse(answer => answer.url().endsWith('/api/me/settings'));
  await page.locator('.tool.you').click();
  await expect(theme.getByRole('menuitemradio', { name: 'Device' })).toBeChecked();
  await shot(page, 'theme');
  await theme.getByRole('menuitemradio', { name: 'Dark' }).click();
  await expect(html).toHaveCSS('color-scheme', 'dark');
  await kept;
  await page.emulateMedia({ media: 'print' });
  await expect(html).toHaveCSS('color-scheme', 'light');

  const elsewhere = await browser.newPage({ baseURL, colorScheme: 'light' });
  await elsewhere.goto('/');
  await expect(elsewhere.locator('html')).toHaveCSS('color-scheme', 'dark');
  await elsewhere.locator('.tool.you').click();
  await elsewhere.getByRole('menuitemradio', { name: 'Device' }).click();
  await expect(elsewhere.locator('html')).toHaveCSS('color-scheme', 'light');
  await elsewhere.close();
});
