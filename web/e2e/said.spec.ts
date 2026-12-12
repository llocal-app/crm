import { expect, test } from '@playwright/test';
import { shot } from './kit';

// Search finds a record by what was said on it: a note's words, with the words around them.

test('search finds a record by words in its notes', async ({ page }) => {
  await page.goto('/search?q=' + encodeURIComponent('board meets'));
  const said = page.getByRole('region', { name: 'In what was said' });
  await expect(said.locator('.said').first()).toBeVisible();
  await expect(said).toContainText('board meets');
  // One row for the one note, with who wrote it and when, and each record it sits on as a chip.
  await expect(said.locator('.said')).toHaveCount(1);
  await expect(said.locator('.sd-on .chip')).toHaveCount(2);
  await expect(said.locator('.sd-t .m')).not.toBeEmpty();
  expect(await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)).toBeLessThanOrEqual(0);
  await shot(page, '25-search-said');
});
