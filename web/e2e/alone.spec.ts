import { expect, test } from '@playwright/test';

test.skip(!process.env['CRM_EMPTY'], 'needs a CRM with nothing in it and one person, at CRM_EMPTY');
test.use({ baseURL: process.env['CRM_EMPTY'] });

test('one person, a CRM with nothing in it: the first run, a list with nothing yet, sample data in and out', async ({ page }) => {
  await page.goto('/o/lead');
  await expect(page.locator('app-state', { hasText: 'No leads yet' })).toBeVisible();
  await expect(page.getByRole('main').getByRole('button', { name: 'New lead' })).toHaveClass(/primary/);
  await page.goto('/setup/connections');
  await expect(page.getByRole('region', { name: 'Google', exact: true })).toBeVisible();
  await expect(page.getByRole('alert')).toHaveCount(0);

  await page.goto('/');
  await expect(page.getByRole('link', { name: 'Bring your agent' })).toHaveClass(/primary/);
  await page.getByRole('button', { name: 'Try with sample data' }).click();
  const bar = page.locator('.sample-in');
  await expect(bar).toContainText('Sample data is in');
  await expect(page.locator('#h-hero')).toHaveText('Call Dana Reyes about the delivery date');

  // Nothing about owners, people or access is drawn for one person.
  await page.goto('/o/opportunity?as=list');
  await expect(page.getByRole('link', { name: 'All', exact: true })).toBeVisible();
  await expect(page.getByRole('link', { name: 'Mine', exact: true })).toHaveCount(0);
  await expect(page.locator('.dt thead')).not.toContainText('Owner');
  await page.locator('.dt tbody tr').first().getByRole('checkbox').check();
  await expect(page.getByRole('toolbar').getByRole('button', { name: 'Owner' })).toHaveCount(0);
  await page.getByRole('button', { name: 'Clear the selection' }).click();
  await page.locator('.dt a.name').first().click();
  await page.getByRole('button', { name: /^More:/ }).click();
  await expect(page.getByRole('menuitem', { name: 'Clone' })).toBeVisible();
  await expect(page.getByRole('menuitem', { name: 'Change owner' })).toHaveCount(0);
  await page.keyboard.press('Escape');

  await page.goto('/setup/import');
  await page.locator('.mv-sample').getByRole('button', { name: 'Remove sample data' }).click();
  await expect(bar).toHaveCount(0);
  await expect(page.locator('.mv-runs')).toContainText('73 records removed');
  await page.goto('/');
  await expect(page.getByRole('button', { name: 'Try with sample data' })).toBeVisible();
});
