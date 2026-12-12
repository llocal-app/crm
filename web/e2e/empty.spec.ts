import { expect, test } from '@playwright/test';
import { shot } from './kit';

// A CRM with nothing in it, at CRM_EMPTY: Home is the first-run picture, and a list offers New.
test.skip(!process.env['CRM_EMPTY'], 'needs an empty CRM at CRM_EMPTY');
test.use({ baseURL: process.env['CRM_EMPTY'] });

test('first run, and a list with nothing yet', async ({ page }) => {
  await page.goto('/');
  await expect(page.getByRole('link', { name: 'Bring your agent' })).toBeVisible();
  await shot(page, '11a-first-run');
  await page.goto('/o/lead');
  await expect(page.locator('crm-state', { hasText: 'No leads yet' })).toBeVisible();
  await expect(page.getByRole('main').getByRole('button', { name: 'New lead' })).toHaveClass(/primary/);
  // One way to make the first: no New beside it, and nothing to filter, choose columns of or export.
  await expect(page.getByRole('main').getByRole('button', { name: 'New', exact: true })).toHaveCount(0);
  await expect(page.getByRole('button', { name: 'Add a filter' })).toBeHidden();
  // Leads come in by an import, the word a Salesforce user looks for, or by a form on the company's site.
  await expect(page.locator('crm-state').getByRole('link', { name: 'Import' })).toHaveAttribute('href', '/setup/import');
  await expect(page.locator('crm-state').getByRole('link', { name: 'Web forms' })).toHaveAttribute('href', '/setup/forms');
  await shot(page, '02-list-new');
});

test('Connections on a CRM with no key says what to do, and connects nothing', async ({ page }) => {
  await page.goto('/setup/connections');
  const nokey = page.getByRole('region', { name: 'No key yet' });
  await expect(nokey).toContainText('Nothing can be connected until this CRM has its key');
  // Said to whoever runs it: where the key goes, and that it is kept, since without it every connection is made again.
  await expect(nokey).toContainText('Set CRM_SEAL_KEY where the CRM starts, and keep a copy. Without it, every connection must be made again.');
  await expect(nokey).not.toContainText('nothing to do');
  // And each card says why its Set up waits, where the press would be.
  await expect(page.getByRole('region', { name: 'Google', exact: true })).toContainText('Waits for the key');
  await expect(page.getByRole('region', { name: 'Google', exact: true }).getByRole('button', { name: 'Set up' })).toBeDisabled();
  await expect(page.getByRole('alert')).toHaveCount(0);
  await expect(page.locator('.btn.primary:visible')).toHaveCount(0);
  expect(await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)).toBeLessThanOrEqual(0);
  await shot(page, '31-connections-nokey');
  // And the composer, there, says the same in a few words rather than failing on Send.
  await page.goto('/connections');
  await expect(page.getByRole('region', { name: 'Connect my mailbox' })).toContainText('First, connect the CRM');
  await expect(page.getByRole('button', { name: 'Try a practice mailbox' })).toHaveCount(0);
});
