import { expect, test } from '@playwright/test';
import type { Locator, Page } from '@playwright/test';
import { shot } from './kit';

// What a person works on stays where it is on the screen: Import's card a file is dropped on, whose
// progress is its own, nothing coming in above it; and the From Salesforce page's
// boxes, as a key is pasted and refused. The server's answers are its own, the upload's pieces
// held unanswered so the track stands while it is measured. Nothing here is kept.

test.beforeEach(async ({ context }) => {
  await context.grantPermissions(['clipboard-read', 'clipboard-write']).catch(() => undefined);
});
const y = async (l: Locator) => Math.round((await l.boundingBox())!.y);
const noSideways = async (page: Page) => expect(await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)).toBeLessThanOrEqual(0);

test('Import keeps the card a file is dropped on where it was while it sends', async ({ page }) => {
  const csv = 'First Name,Last Name,Email\nNora,Quinn,nora@pantry.example\n';
  await page.route('**/api/setup/imports', r => (r.request().method() === 'POST' ? r.fulfill({ json: { id: 987654, file_name: 'leads.csv', state: 'receiving', received_bytes: 0, total_bytes: csv.length } }) : r.continue()));
  await page.route('**/api/setup/imports/987654/upload**', () => undefined);
  await page.goto('/setup/import');
  const card = page.getByRole('region', { name: 'From a file' });
  await expect(card.getByRole('button', { name: 'Choose a file' })).toBeVisible();
  await expect(page.locator('app-move-track')).toHaveCount(0);
  await card.evaluate(e => e.scrollIntoView({ block: 'center' }));
  const was = await y(card);
  await card.locator('input[type=file]').setInputFiles({ name: 'leads.csv', mimeType: 'text/csv', buffer: Buffer.from(csv) });
  await expect(card.getByRole('status', { name: 'Sending leads.csv' })).toBeVisible();
  await expect(card.getByRole('progressbar')).toBeVisible();
  await expect(page.locator('app-move-track')).toHaveCount(0);
  await expect.poll(async () => Math.abs((await y(card)) - was)).toBeLessThanOrEqual(2);
  await noSideways(page);
  await shot(page, 'inplace-import-sending', false);
  await page.unrouteAll({ behavior: 'ignoreErrors' });
});

test('From Salesforce keeps its boxes where they were as a key is pasted and refused', async ({ page }) => {
  await page.route('**/api/setup/pulls', r => (r.request().method() === 'POST'
    ? r.fulfill({ status: 400, headers: { 'X-Fields': 'secret' }, contentType: 'text/plain; charset=utf-8', body: 'Salesforce didn’t take the consumer secret: copy it again from the app’s Consumer Key and Secret.\n' })
    : r.continue()));
  await page.goto('/setup/import/from/salesforce');
  const form = page.getByRole('form', { name: 'Paste it here' });
  await expect(form.getByRole('button', { name: 'Connect and pull' })).toBeDisabled();
  await form.evaluate(e => e.scrollIntoView({ block: 'center' }));
  const was = await y(form);
  await form.getByRole('textbox', { name: 'My Domain' }).fill('alderwood.my.salesforce.com');
  await form.getByLabel('Consumer key').fill('3MVG9-for-the-screens-only');
  await page.evaluate(() => navigator.clipboard.writeText('for-the-screens-only-0123456789'));
  await form.getByLabel('Consumer secret').focus();
  await page.keyboard.press('ControlOrMeta+V');
  await expect(form.getByLabel('Consumer secret')).toHaveValue('for-the-screens-only-0123456789');
  expect(Math.abs((await y(form)) - was)).toBeLessThanOrEqual(2);
  await form.getByRole('button', { name: 'Connect and pull' }).click();
  await expect(form.getByLabel('Consumer secret')).toHaveAttribute('aria-invalid', 'true');
  await expect(form).toContainText('Salesforce didn’t take the consumer secret');
  await expect.poll(async () => Math.abs((await y(form)) - was)).toBeLessThanOrEqual(2);
  await noSideways(page);
  await page.unrouteAll({ behavior: 'ignoreErrors' });
});
