import { BrowserContext, expect, test } from '@playwright/test';
import { frozen, shot } from './kit';

// The browser reads the time from the CRM’s clock: one now on every screen.
frozen();

// The bell: a mention made by someone else arrives without a reload, opening it reads it, and
// the count is never red; mark all read; empty, waiting and failed.

const people = ['Maya Okafor', 'Tom Lindqvist', 'Sam Idowu', 'Luis Ortega', 'Priya Shah'];
const as = (context: BrowserContext, name: string) =>
  context.addCookies([{ name: 'llocal_dev_as', value: String(people.indexOf(name)), url: test.info().project.use.baseURL! }]);

test('a mention arrives live, and opening it reads it', async ({ page, context, browser }) => {
  await as(context, 'Tom Lindqvist');
  await page.goto('/');
  const bell = page.locator('button.bell');
  await expect(bell).toBeVisible();
  const count = async () => ((await bell.locator('.count').count()) ? Number(await bell.locator('.count').textContent()) : 0);
  // What the bell says once its count has come, not before: the server's own number.
  const before = (await (await page.request.get('/api/notifications/count')).json()).unread as number;
  await expect.poll(count).toBe(before);

  // Maya, in a browser of her own, mentions Tom on one of his deals.
  const maya = await browser.newContext({ baseURL: test.info().project.use.baseURL });
  await as(maya, 'Maya Okafor');
  const filter = encodeURIComponent(JSON.stringify([{ field: 'owner_id', op: '=', value: 2 }, { field: 'is_closed', op: '=', value: false }]));
  // A deal of each width's own, so a run of both through one CRM never finds the other's mention grouped with this one.
  const deal = (await (await maya.request.get(`/api/records/opportunity?scope=all&fields=name&limit=2&filter=${filter}`)).json()).records[0];
  const said = await maya.request.post(`/api/records/opportunity/${deal.id}/activities`, { data: { kind: 'note', body: 'Can you look at the delivery date with me?', mentions: [2] } });
  expect(said.ok()).toBe(true);

  await expect.poll(count).toBe(before + 1);
  const red = await page.evaluate(() => getComputedStyle(document.querySelector('.tool.bell .count')!).backgroundColor);
  expect(red).not.toMatch(/rgb\((1[5-9]\d|2\d\d), ?([0-7]?\d), ?([0-7]?\d)\)/);
  await bell.click();
  const line = page.getByRole('button', { name: new RegExp(`^Maya mentioned you on ${deal.name}.*unread$`) }).first();
  await expect(line).toBeVisible();
  await shot(page, '17-bell-live', false);
  await line.click();
  await expect(page).toHaveURL(new RegExp(`/o/opportunity/${deal.id}$`));
  await expect.poll(count).toBe(before);

  await bell.click();
  await expect(page.getByRole('button', { name: new RegExp(`^Maya mentioned you on ${deal.name}`) }).first()).not.toHaveAccessibleName(/unread$/);
  await page.keyboard.press('Escape');
  // The note taken away again takes its notice with it: the bell tells of nothing that is gone.
  expect((await maya.request.delete(`/api/activities/${(await said.json()).id}`)).ok()).toBe(true);
  await maya.close();
  await bell.click();
  await expect(page.getByRole('button', { name: new RegExp(`^Maya mentioned you on ${deal.name}`) })).toHaveCount(0);
  await page.keyboard.press('Escape');
});
