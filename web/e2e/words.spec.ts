import { expect, test } from '@playwright/test';
import { phone } from './kit';

// What a customer reads, held to it: counts that match what is shown, a case's number as #N,
// days as the product writes them, sheets as wide as a phone, and red only for what failed.

test('Home counts the tasks it shows', async ({ page }) => {
  await page.goto('/');
  const said = page.locator('.h3-today .card-h .meta');
  await expect(said).toHaveText(/^\d+ of \d+ tasks? done$/);
  const [, total] = (await said.innerText()).match(/of (\d+)/)!;
  // Today's count is of today: the card's tasks, and the one above it unless that one is another day’s (late, or what comes next).
  const first = await page.locator('.h3-hero h1 a[href*="/o/task/"]').count(), another = await page.locator('.h3-hero-t > p:not(.h3-hero-m)').count();
  expect(Number(total)).toBe((await page.locator('.h3-ag .tkb').count()) + (first && !another ? 1 : 0));
});

test('a case is #N wherever its number stands, and the bell says it by its subject', async ({ page, context, browser }) => {
  // Maya names Luis on a case of his: his bell says which case by what it is about.
  await context.addCookies([{ name: 'llocal_dev_as', value: '3', url: test.info().project.use.baseURL! }]);
  const kase = (await (await page.request.get('/api/records/case?limit=1&fields=subject,number')).json()).records[0];
  const maya = await browser.newContext({ baseURL: test.info().project.use.baseURL });
  expect((await maya.request.post(`/api/records/case/${kase.id}/activities`, { data: { kind: 'note', body: 'The part is on the van.', mentions: [4] } })).ok()).toBe(true);
  await maya.close();
  await page.goto('/');
  await page.locator('button.bell').click();
  await expect(page.locator('.bp-list')).toContainText(kase.subject);
  await expect(page.locator('.bp-list')).not.toContainText(/\b0{3,}\d/);
  await page.getByRole('button', { name: 'Mark all read' }).click();
});

test('a day in a form reads Dec 6, and is typed or picked', async ({ page }) => {
  const deal = (await (await page.request.get('/api/records/opportunity?scope=all&limit=5&q=Walk-in%20cooler%20replacement')).json()).records[0];
  await page.goto(`/o/opportunity/${deal.id}`);
  if (phone()) {
    await page.locator('.actbar .notef').click();
    await page.getByRole('radio', { name: 'Log a call' }).click();
  } else await page.getByRole('button', { name: 'Log a call' }).click();
  const due = page.getByRole('textbox', { name: 'Follow-up due' });
  await expect(due).toHaveValue(/^[A-Z][a-z]{2} \d{1,2}(, \d{4})?$/);
  await due.fill('feb 3');
  await due.press('Tab');
  await expect(due).toHaveValue(/^Feb 3(, \d{4})?$/);
  await due.fill('31/31');
  await due.press('Enter');
  await expect(due).toHaveAttribute('aria-invalid', 'true');
  await page.locator('.day-p').first().evaluate((el: HTMLInputElement) => { el.value = '2027-03-09'; el.dispatchEvent(new Event('change', { bubbles: true })); });
  await expect(due).toHaveValue('Mar 9, 2027');
  if (phone()) expect((await page.getByRole('dialog').boundingBox())!.width).toBe(390);
});

test('too many matches is a filter to add, not a failure', async ({ page }) => {
  await page.route(/\/api\/records\/opportunity\?/, r => r.fulfill({ status: 400, contentType: 'text/plain', body: 'Too many matches to read at once. Add a filter to narrow them.' }));
  await page.goto('/o/opportunity?as=list');
  await expect(page.locator('app-state', { hasText: /Too many matches/ }).getByRole('button', { name: 'Add a filter' })).toBeVisible();
  await expect(page.getByRole('alert')).toHaveCount(0);
  await expect(page.locator('main')).not.toContainText('didn’t load');
});

test('a phone row says one thing under its name', async ({ page }) => {
  test.skip(!phone(), 'drawn for a phone');
  await page.goto('/o/opportunity?as=list');
  await page.getByRole('link', { name: 'Mine', exact: true }).click();
  await expect(page.locator('.plist li').first()).toBeVisible();
  for (const n of await page.locator('.plist .nx').evaluateAll(els => els.map(e => e.querySelectorAll('.nxp').length))) expect(n).toBeLessThanOrEqual(1);
});
