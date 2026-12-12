import { expect, test } from '@playwright/test';
import { phone } from './kit';

// One person, at CRM_ALONE: nothing about owners, people or access is drawn.
test.skip(!process.env['CRM_ALONE'], 'needs a CRM with one person at CRM_ALONE');
test.use({ baseURL: process.env['CRM_ALONE'] });

test('alone: no Mine, no owner, no Change owner, no people or access to go to', async ({ page }) => {
  await page.goto('/o/opportunity?as=list');
  await expect(page.getByRole('link', { name: 'All', exact: true })).toBeVisible();
  await expect(page.getByRole('link', { name: 'Mine', exact: true })).toHaveCount(0);
  if (!phone()) await expect(page.locator('.dt thead')).not.toContainText('Owner');
  await page.locator(phone() ? '.plist li' : '.dt tbody tr').first().getByRole('checkbox').check();
  await expect(page.getByRole('toolbar').getByRole('button', { name: 'Owner' })).toHaveCount(0);
  await page.getByRole('button', { name: 'Clear the selection' }).click();
  await page.locator(phone() ? '.plist a' : '.dt a.name').first().click();
  await page.getByRole('button', { name: /^More:/ }).click();
  await expect(page.getByRole('menuitem', { name: 'Change owner' })).toHaveCount(0);
  await page.keyboard.press('Escape');
  if (phone()) await page.getByRole('button', { name: 'Search', exact: true }).click();
  const field = page.getByRole('combobox', { name: /Search everything/ });
  await field.click();
  await field.pressSequentially('users');
  await expect(page.getByText('Nothing called “users”.')).toBeVisible();
  await field.fill('');
  await field.pressSequentially('profiles');
  await expect(page.getByRole('option', { name: /Access/ })).toHaveCount(0);
});
