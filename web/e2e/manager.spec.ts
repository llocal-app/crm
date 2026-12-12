import { APIRequestContext, expect, test } from '@playwright/test';
import { frozen, phone, shot } from './kit';

// The browser reads the time from the CRM’s clock: one now on every screen.
frozen();

// What a sales manager reaches for on a first day: open deals gone quiet for a month, the
// report behind a dashboard's tile reading what the tile read, a quote seen as its customer
// sees it and its deal brought in line, deals handed on, and Salesforce's words in search.
// What a test makes it takes away again.

const mine: [string, number][] = [];
async function make(request: APIRequestContext, object: string, values: Record<string, unknown>) {
  const rec = await request.post(`/api/records/${object}`, { data: { values } }).then(r => r.json());
  mine.push([object, rec.id]);
  return rec;
}
test.afterEach(async ({ request }) => {
  for (const [object, id] of mine.splice(0).reverse()) await request.delete(`/api/records/${object}/${id}`);
});
const fits = async (page: import('@playwright/test').Page) => expect(await page.evaluate(() => document.documentElement.scrollWidth > document.documentElement.clientWidth)).toBe(false);

test('a time filters by days back, as a person says them: more than 30 days ago, and on or before a day', async ({ page }) => {
  await page.goto('/o/opportunity?scope=all&f=[]');
  await expect(page.locator(phone() ? '.plist li' : '.dt tbody tr').first()).toBeVisible();
  const field = async () => {
    await page.getByRole('button', { name: 'Add a filter' }).first().click();
    await page.getByRole('textbox', { name: 'Find a field to filter by' }).fill('Last activ');
    await page.getByRole('option', { name: 'Last activity', exact: true }).click();
  };
  await field();
  const over = page.getByRole('button', { name: /^More than .* days ago$/ });
  await expect(over).toBeVisible();
  await expect(page.getByRole('button', { name: /^In the last .* days$/ })).toBeVisible();
  await over.click();
  await page.getByRole('spinbutton', { name: 'How many days' }).fill('20');
  // Every named span is there at both widths, and a day's two ends leave room for the day beside the calendar mark.
  const spans = page.locator('.fadd-list.spans .fadd-opt');
  await expect(spans).toContainText(['Today', 'This week', 'Last week', 'This month', 'Last month', 'This quarter', 'Last quarter']);
  if (phone()) for (const s of await spans.all()) await expect(s).toBeVisible();
  for (const day of await page.locator('.fadd-two input[type=date]').all()) {
    const room = await day.evaluate(i => { const c = getComputedStyle(i); return i.clientWidth - parseFloat(c.paddingLeft) - parseFloat(c.paddingRight); });
    expect(room, 'room for mm/dd/yyyy').toBeGreaterThanOrEqual(88);
  }
  await shot(page, '62m-filter-days', false, true);
  await page.getByRole('button', { name: 'Add filter' }).click();
  await expect(page).toHaveURL(/last_20_days/);
  if (phone()) {
    await page.getByRole('button', { name: /^Filters/ }).filter({ hasText: 'Filters' }).click();
    await expect(page.getByRole('dialog', { name: 'Filters' })).toContainText('more than 20 days ago');
    await shot(page, '62m-filter-chip');
    await page.keyboard.press('Escape');
  } else await expect(page.getByText(/more than 20 days ago/).first()).toBeVisible();
  await expect(page.getByText(/must be a time/)).toHaveCount(0);
  const quiet = await page.request.get(`/api/records/opportunity?scope=all&totals=&filter=${encodeURIComponent(JSON.stringify([{ field: 'last_activity_at', op: '<', value: 'last_20_days' }]))}`).then(r => r.json());
  expect(Number(quiet.count)).toBeGreaterThan(0);

  // A day picked is taken as the day it is, for a time as for a date.
  await page.goto('/o/opportunity?scope=all&f=[]');
  await field();
  await page.getByLabel('On or before').fill('2026-11-08');
  await page.getByRole('button', { name: 'Add filter' }).click();
  await expect(page).toHaveURL(/2026-11-08/);
  await expect(page.getByText(/must be a time/)).toHaveCount(0);
  await expect(page.getByRole('alert')).toHaveCount(0);
  await fits(page);
  await shot(page, '62m-filter-before');
});

test('a dashboard’s tile opens its report over the same period, and counts what the tile counted', async ({ page }) => {
  const list = await page.request.get('/api/reports').then(r => r.json());
  const report = list.reports.find((r: { name: string }) => r.name === 'Won and lost by reason');
  const tile = await page.request.get(`/api/reports/run?id=${report.id}&period=this_quarter`).then(r => r.json());
  const own = await page.request.get(`/api/reports/run?id=${report.id}`).then(r => r.json());
  await page.goto(`/reports/${report.id}?p=this_quarter`);
  const chip = page.locator('.rp-board');
  await expect(chip).toContainText('this quarter');
  await expect(chip).toContainText('as on the dashboard');
  await expect(page.locator('.rp-say')).not.toContainText('last 90 days');
  await expect(page.locator('body')).toContainText(`${tile.count} opportunities`);
  // The field finder at the foot of the builder is whole inside it, however far the panel is scrolled.
  if (!phone()) {
    const [find, panel] = [await page.getByLabel('Find a field to drag').boundingBox(), await page.locator('.rp-build').boundingBox()];
    expect(find!.y + find!.height).toBeLessThanOrEqual(panel!.y + panel!.height);
  }
  await shot(page, '62m-report-from-dashboard');
  // Its own period is one press back.
  await chip.click();
  await expect(page).not.toHaveURL(/p=this_quarter/);
  await expect(page.locator('.rp-board')).toHaveCount(0);
  await expect(page.locator('body')).toContainText(`${own.count} opportunities`);
});

test('a quote is seen as its customer sees it, says why its deal’s amount differs, and shows its acceptance at once', async ({ page, browser }) => {
  const account = (await page.request.get(`/api/records/account?scope=all&limit=20&q=${encodeURIComponent('Brightwater Hotel Group')}`).then(r => r.json())).records[0];
  const deal = await make(page.request, 'opportunity', { name: 'Ice machine, two bars', close_date: '2099-01-31', account_id: account.id, stage_id: 3, amount: 1_000_000 });
  const q = (await page.request.post(`/api/opportunities/${deal.id}/quote`, { data: { values: {} } }).then(r => r.json())).quote;
  mine.push(['quote', q.id]);
  await page.request.post(`/api/quotes/${q.id}/products`, { data: { lines: [{ name: 'Ice machine', unit_price: 1_250_000, quantity: 1 }] } });
  await page.request.post(`/api/quotes/${q.id}/link`);
  await page.goto(`/o/quote/${q.id}`);
  const note = page.locator('.ql-note').filter({ hasText: 'before tax and shipping' });
  await expect(note).toContainText('The deal says $10,000; this quote comes to $12,500');
  const see = page.getByRole('button', { name: 'See it as the customer' });
  await expect(see).toBeVisible();
  await shot(page, '62m-quote-customer-view');
  const [theirs] = await Promise.all([page.waitForEvent('popup'), see.click()]);
  await expect(theirs).toHaveURL(/\/quotes\//);
  await expect(theirs.getByRole('heading', { level: 1 })).toBeVisible();
  await theirs.close();
  // A colleague's look is no view.
  expect((await page.request.get(`/api/quotes/${q.id}/life`).then(r => r.json())).versions[0].views ?? 0).toBe(0);

  await note.getByRole('button', { name: 'Make the deal $12,500' }).click();
  await expect.poll(async () => (await page.request.get(`/api/records/opportunity/${deal.id}?fields=amount`).then(r => r.json())).amount).toBe(1_250_000);
  await expect(note).toHaveCount(0);

  // The customer accepts on their page; the quote's page says so without being read again.
  const link = await page.request.post(`/api/quotes/${q.id}/link`).then(r => r.json());
  const them = await browser.newContext({ viewport: page.viewportSize()!, isMobile: phone(), hasTouch: phone() });
  await them.addCookies([{ name: 'llocal_dev_as', value: '3', url: test.info().project.use.baseURL! }]);
  const customer = await them.newPage();
  await customer.goto(new URL(new URL(link.url).pathname, test.info().project.use.baseURL).toString());
  await customer.getByRole('textbox', { name: 'Your name' }).fill('Dana Reyes');
  await customer.getByRole('button', { name: 'Accept quote' }).click();
  await expect(customer.locator('.band.accepted')).toContainText('Accepted by Dana Reyes');
  await them.close();
  await expect(page.getByRole('list', { name: 'Where the quote is' }).locator('[aria-current=step]')).toContainText('Accepted', { timeout: 15_000 });
  await fits(page);
});

test('Salesforce’s words in search land on what does their job here', async ({ page, context }) => {
  await context.addCookies([{ name: 'llocal_dev_as', value: '1', url: test.info().project.use.baseURL! }]);
  for (const [typed, says] of [['quota', /Quotas: each person’s/], ['duplicate rules', /Duplicate rules: Duplicates/], ['list email', /List email: a sequence/], ['dashboard folders', /Dashboard folders are not here/],
    ['forecast categories', /Forecast categories:/], ['my team', /My team: the forecast/], ['stalled deals', /Stalled deals:/], ['report types', /Report types:/]] as [string, RegExp][]) {
    const found = await page.request.get(`/api/search?q=${encodeURIComponent(typed)}`).then(r => r.json());
    expect(JSON.stringify(found), typed).toMatch(says);
  }
});
