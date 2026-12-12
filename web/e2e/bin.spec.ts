import { expect, test } from '@playwright/test';
import { frozen, shot } from './kit';

// The browser reads the time from the CRM’s clock: one now on every screen.
frozen();

// The Recycle Bin as a salesperson who has deleted nothing has it: an Admin's holds what everyone deleted, the notes other tests take away included.
test('the Recycle Bin, empty', async ({ page }) => {
  await page.context().addCookies([{ name: 'llocal_dev_as', value: '2', url: test.info().project.use.baseURL! }]);
  await page.goto('/bin');
  await expect(page.locator('crm-state', { hasText: 'Nothing in the bin' })).toBeVisible();
  await shot(page, '14-bin');
});

// Photographed only, after the empty bin: what it deletes waits in the bin, which has no way to empty it by hand.
test('the Recycle Bin with what was deleted in it, each to restore', async ({ page }) => {
  test.skip(!process.env['SHOTS'], 'a picture only');
  const made: number[] = [];
  for (const [first, last] of [['Nadia', 'Ferro'], ['Owen', 'Castell']]) {
    const c = await (await page.request.post('/api/records/contact', { data: { values: { first_name: first, last_name: last } } })).json();
    await page.request.delete(`/api/records/contact/${c.id}`);
    made.push(c.id);
  }
  await page.goto('/bin');
  await expect(page.getByRole('button', { name: 'Restore Nadia Ferro' })).toBeVisible();
  // Each row says how long it has left before it goes for good, as words and a share of the 30 days.
  const row = page.locator('.binrow', { hasText: 'Nadia Ferro' });
  await expect(row.locator('.b-left')).toHaveText('30d left');
  await expect(row.locator('.b-left .share')).toBeVisible();
  await shot(page, '14-bin-records');
  await page.getByRole('button', { name: 'Restore Nadia Ferro' }).click();
  await expect(page.getByRole('button', { name: 'Restore Nadia Ferro' })).toBeHidden();
  await page.request.delete(`/api/records/contact/${made[0]}`);
});
