import { expect, Page, test } from '@playwright/test';
import { hold, phone, shot } from './kit';

// Sample data, on a CRM with nothing in it (CRM_EMPTY): the first run offers it beside the way
// in; one press loads a small company that fills Home and both ready-made dashboards; every
// screen says it is in, each record is tagged Sample, and Import says a move waits for it; one
// press takes it out, and the first run is back.
test.skip(!process.env['CRM_EMPTY'], 'needs an empty CRM at CRM_EMPTY');
test.use({ baseURL: process.env['CRM_EMPTY'] });

const noSideways = async (page: Page) => expect(await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)).toBeLessThanOrEqual(0);
async function board(page: Page, template: string) {
  const list = await (await page.request.get('/api/dashboards')).json();
  return list.find((b: { template?: string }) => b.template === template);
}
const settled = async (page: Page) => {
  await expect(page.locator('.db-grid:not([role=status]) .db-tile').first()).toBeVisible({ timeout: 20_000 });
  await expect(page.locator('.db-grid .db-bone')).toHaveCount(0);
};

test('sample data comes in with one press, says so everywhere, fills the dashboards, and goes with one', async ({ page }) => {
  test.setTimeout(120_000);
  await page.goto('/');
  const tryIt = page.getByRole('button', { name: 'Try with sample data' });
  await expect(tryIt).toBeVisible();
  // The way in keeps the one filled button; the sample is the quieter road beside it, and says what it is.
  await expect(page.getByRole('link', { name: 'Bring your agent' })).toHaveClass(/primary/);
  await expect(tryIt).not.toHaveClass(/primary/);
  await expect(page.locator('.fr-try')).toContainText('A made-up company to look round. One press takes it out again.');
  await noSideways(page);
  await shot(page, 'sample-first-run');

  // Refused, the reason is said under the press.
  await page.route('**/api/setup/sample', r => r.fulfill({ status: 409, contentType: 'text/plain', body: 'Sample data goes only into a CRM with nothing in it yet, and this one has records.' }));
  await tryIt.click();
  await expect(page.locator('.fr-try .late')).toHaveText('Sample data goes only into a CRM with nothing in it yet, and this one has records.');
  await noSideways(page);
  await shot(page, 'sample-refused');
  await page.unroute('**/api/setup/sample');

  // While it loads, the press says so and can't be pressed twice.
  const release = await hold(page, /\/api\/setup\/sample$/);
  await tryIt.click();
  const loading = page.getByRole('button', { name: 'Loading sample data…' });
  await expect(loading).toBeDisabled();
  await shot(page, 'sample-loading');
  await release();

  // In: the bar says so on every screen, and Home is a working day.
  const bar = page.locator('.sample-in');
  await expect(bar).toContainText('Sample data is in', { timeout: 20_000 });
  await expect(bar).toContainText('What you add yourself stays when it goes.');
  await expect(page.locator('#h-hero')).toHaveText('Call Dana Reyes about the delivery date');
  await expect(page.locator('app-first-run')).toHaveCount(0);
  await noSideways(page);
  await shot(page, 'sample-home');

  // A record of it carries the mark, among its tags: on a phone, under Details.
  await page.goto('/o/account');
  await page.getByRole('link', { name: 'Brightwater Hotel Group' }).first().click();
  await expect(page.locator('h1')).toContainText('Brightwater Hotel Group');
  if (phone()) await page.getByRole('link', { name: 'Details', exact: true }).click();
  const mark = page.locator('.chip.tagc', { hasText: 'Sample' });
  await mark.scrollIntoViewIfNeeded();
  await expect(mark).toBeVisible();
  await expect(bar).toBeVisible();
  await noSideways(page);
  await shot(page, 'sample-record', !phone(), true);

  // Both ready-made dashboards are drawn from it.
  for (const template of ['sales', 'support']) {
    await page.goto(`/dashboards/${(await board(page, template)).id}`);
    await settled(page);
    // Every tile has something to draw; the one that counts breaches says none are late, there being no promise yet to break.
    await expect(page.locator('.db-empty')).toHaveCount(0);
    await expect(page.locator('.db-grid .db-none')).toHaveText(template === 'support' ? ['None late'] : []);
    await noSideways(page);
    await shot(page, `sample-dashboard-${template}`);
  }

  // Each system's page and Import say why a move waits, and lead to Remove: the note holds the
  // one filled button, and the ways in stay where they are, waiting.
  const note = page.locator('.mv-sample');
  await page.goto('/setup/import/from/salesforce');
  await expect(note).toContainText('Sample data is in: remove it first, so what you move in is never mixed with it.');
  await expect(note.getByRole('button', { name: 'Remove sample data' })).toHaveClass(/primary/);
  await expect(page.locator('.pl-form')).toHaveAttribute('inert', '');
  await expect(page.locator('main .btn.primary:visible')).toHaveCount(1);
  await noSideways(page);
  await shot(page, 'sample-pull');

  await page.goto('/setup/import');
  await expect(note.getByRole('button', { name: 'Remove sample data' })).toHaveClass(/primary/);
  await expect(page.locator('.mv-ways')).toHaveAttribute('inert', '');
  await expect(page.locator('.mv-choose')).toBeVisible();
  await expect(page.locator('.mv-choose')).not.toHaveClass(/primary/);
  await expect(page.locator('main .btn.primary:visible')).toHaveCount(1);
  await expect(page.locator('.mv-runs')).toContainText('Sample data');
  await noSideways(page);
  await shot(page, 'sample-import');

  // Removed there, the page is as it always is, in place: the ways open, Choose a file filled again.
  await note.getByRole('button', { name: 'Remove sample data' }).click();
  await expect(note).toHaveCount(0, { timeout: 20_000 });
  await expect(page).toHaveURL(/\/setup\/import$/);
  await expect(page.locator('.mv-ways')).not.toHaveAttribute('inert');
  await expect(page.locator('.mv-choose')).toHaveClass(/primary/);
  await expect(bar).toHaveCount(0);
  await expect(page.getByText('Removed the sample data')).toBeVisible();
  await expect(page.locator('.mv-runs')).toContainText('73 records removed');
  await noSideways(page);
  await shot(page, 'sample-import-removed');

  // In again, and out from the band on any screen: Home again, with the way in.
  await page.goto('/');
  await page.getByRole('button', { name: 'Try with sample data' }).click();
  await expect(bar).toContainText('Sample data is in', { timeout: 20_000 });
  await page.goto('/o/opportunity');
  await bar.getByRole('button', { name: 'Remove sample data' }).click();
  await expect(page.getByRole('heading', { name: 'Your agent moves you in' })).toBeVisible({ timeout: 20_000 });
  await expect(bar).toHaveCount(0);
  await expect(page.getByText('Removed the sample data')).toBeVisible();
  await expect(page.getByRole('button', { name: 'Try with sample data' })).toBeVisible();
  await noSideways(page);
  await shot(page, 'sample-removed');
});
