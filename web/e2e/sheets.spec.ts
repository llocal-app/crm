import { expect, Locator, Page, test } from '@playwright/test';
import { phone } from './kit';

// A phone's sheets: each the screen's whole width, as tall as what it holds, and never a
// sheet over a sheet. A lookup's matches hang under its field inside the sheet it is in.

test.beforeEach(() => test.skip(!phone(), 'Sheets are a phone’s'));

async function whole(page: Page, sheet: Locator) {
  await expect(sheet).toBeVisible();
  await page.waitForTimeout(300);
  const box = (await sheet.boundingBox())!, width = page.viewportSize()!.width;
  expect(box.x).toBe(0);
  expect(box.width).toBe(width);
  expect(box.y + box.height).toBeCloseTo(page.viewportSize()!.height, 0);
  expect(box.height).toBeLessThan(page.viewportSize()!.height * 0.8);
}

test('the filter sheet and the save sheet are whole width, with a title and a way out', async ({ page }) => {
  await page.goto('/o/opportunity?as=list');
  await page.getByRole('link', { name: 'All', exact: true }).click();
  await page.goto(page.url() + '&f=' + encodeURIComponent(JSON.stringify([{ field: 'amount', op: '>=', value: 5000000 }])));
  await page.getByRole('button', { name: /^Filters/ }).click();
  const filters = page.getByRole('dialog', { name: 'Filters' });
  await whole(page, filters);
  await expect(filters.getByRole('heading', { name: 'Filters' })).toBeVisible();
  await expect(page.locator('.newbtn')).toBeHidden();
  await filters.getByRole('button', { name: 'Add filter' }).click();
  await expect(filters).toBeHidden();
  await expect(page.getByRole('textbox', { name: 'Find a field to filter by' })).toBeVisible();
  await page.keyboard.press('Escape');

  await page.getByRole('button', { name: 'Save as new' }).click();
  const save = page.locator('.cpop.savepop');
  await whole(page, save);
  await expect(save.getByLabel('Name')).toHaveValue('Amount $50,000 or more');
});

test('the new contact sheet is whole width, and its lookup hangs from the field, never as a second sheet or over Save', async ({ page }) => {
  await page.goto('/o/contact');
  await page.getByRole('main').getByRole('button', { name: 'New', exact: true }).click();
  const form = page.getByRole('dialog', { name: 'New contact' });
  await whole(page, form);
  const account = form.getByRole('combobox', { name: 'Account' });
  await account.pressSequentially('Bright');
  const matches = page.getByRole('listbox').filter({ visible: true });
  await expect(matches.getByRole('option', { name: /Brightwater Hotel Group/ })).toBeVisible();
  // It hangs from the field, above it where under it would cover Save.
  const field = (await account.boundingBox())!, list = (await matches.boundingBox())!, foot = (await form.locator('.dialog-foot').boundingBox())!;
  expect(list.y >= field.y + field.height - 1 || list.y + list.height <= field.y + 1).toBe(true);
  expect(list.y + list.height).toBeLessThanOrEqual(foot.y + 1);
  expect(list.x).toBeGreaterThanOrEqual(0);
  expect(list.x + list.width).toBeLessThanOrEqual(page.viewportSize()!.width);
  await account.press('Escape');
});
