import { BrowserContext, expect, Page, test } from '@playwright/test';
import { frozen, shot } from './kit';

// The browser reads the time from the CRM’s clock: one now on every screen.
frozen();

// The forecast: its figures are sums of the deals behind them, a deal put in another
// category moves the bar, a Manager sees their team with their own call, and someone with
// nothing to forecast sees an empty one with nothing to change.

const people = ['Maya Okafor', 'Tom Lindqvist', 'Sam Idowu', 'Luis Ortega', 'Priya Shah', 'Kai Wen', 'Hannah Cole'];
const as = (context: BrowserContext, name: string) =>
  context.addCookies([{ name: 'llocal_dev_as', value: String(people.indexOf(name)), url: test.info().project.use.baseURL! }]);
const money = (minor: number) => new Intl.NumberFormat('en-US', { style: 'currency', currency: 'USD', maximumFractionDigits: 0 }).format(Math.round(minor / 100));
const figure = (page: Page, n: number) => page.locator(`.fc-figs > div:nth-child(${n}) b`);

/** The person's deals closing in the period, summed by category by the test itself. */
async function sums(page: Page) {
  const f = await (await page.request.get('/api/forecast')).json();
  const filter = JSON.stringify([{ field: 'close_date', op: '>=', value: f.start }, { field: 'close_date', op: '<', value: f.end }]);
  const list = await (await page.request.get(`/api/records/opportunity?scope=mine&limit=200&fields=amount,forecast_category&filter=${encodeURIComponent(filter)}`)).json();
  expect(list.next).toBeUndefined();
  const by: Record<string, number> = {};
  for (const d of list.records) by[d.forecast_category] = (by[d.forecast_category] ?? 0) + (d.amount ?? 0);
  return by;
}

test('the figures are the deals summed, and a category changed in place moves the bar', async ({ page }) => {
  await page.goto('/forecast');
  await expect(figure(page, 1)).toBeVisible();
  const by = await sums(page);
  await expect(figure(page, 1)).toHaveText(money(by['closed'] ?? 0));
  await expect(figure(page, 2)).toHaveText(money(by['commit'] ?? 0));
  await expect(figure(page, 3)).toHaveText(money(by['best_case'] ?? 0));
  await expect(page.locator('.fc-gap .delta')).toHaveText(/to find|over/);
  await shot(page, '02c-forecast');

  const commit = page.locator('.fc-hero .fc-trk > i.c');
  const before = await commit.evaluate(el => parseFloat((el as HTMLElement).style.width));
  const chip = page.getByRole('button', { name: /^Category of .+: Commit$/ }).first();
  const name = (await chip.getAttribute('aria-label'))!.replace(/^Category of (.+): Commit$/, '$1');
  await chip.click();
  await page.getByRole('menuitem', { name: 'Best case' }).click();
  await expect.poll(() => commit.evaluate(el => parseFloat((el as HTMLElement).style.width))).toBeLessThan(before);
  await expect.poll(async () => (await sums(page))['commit'] ?? 0).toBeLessThan(by['commit']);
  await expect(figure(page, 2)).toHaveText(money((await sums(page))['commit'] ?? 0));

  // Put back, for the next run.
  await page.getByRole('button', { name: `Category of ${name}: Best case` }).click();
  await page.getByRole('menuitem', { name: 'Commit' }).click();
  await expect.poll(async () => (await sums(page))['commit'] ?? 0).toBe(by['commit']);
  await expect(figure(page, 2)).toHaveText(money(by['commit']));
});

test('a Manager sees their team, each with a bar, and sets their own call in place', async ({ page, context }) => {
  await as(context, 'Tom Lindqvist');
  await page.goto('/forecast');
  const sam = page.locator('.fc-p', { hasText: 'Sam Idowu' });
  await expect(sam).toBeVisible();
  await expect(sam.locator('.fc-bar')).toBeVisible();
  await expect(sam.locator('.called')).toBeVisible();
  await expect(page.locator('.fc-p', { hasText: 'Tom Lindqvist' }).getByRole('button', { name: /^Your call/ })).toHaveCount(0);
  // A person's figure is their own deals and nobody else's; the team's is its rows added up, so a
  // manager's own never holds their reports'. The head is the manager's own, and Whose says so.
  await expect(page.getByRole('button', { name: /^Whose:/ })).toHaveAccessibleName('Whose: Me');
  const f = await (await page.request.get('/api/forecast')).json();
  const own = async (name: string) => {
    const filter = JSON.stringify([{ field: 'close_date', op: '>=', value: f.start }, { field: 'close_date', op: '<', value: f.end }, { field: 'owner_id', op: 'in', value: [people.indexOf(name) + 1] }, { field: 'forecast_category', op: 'in', value: ['closed', 'commit'] }]);
    const list = await (await page.request.get(`/api/records/opportunity?scope=all&limit=200&fields=amount&filter=${encodeURIComponent(filter)}`)).json();
    expect(list.next).toBeUndefined();
    return list.records.reduce((n: number, d: { amount?: number }) => n + (d.amount ?? 0), 0);
  };
  const tom = page.locator('.fc-p', { hasText: 'Tom Lindqvist' });
  const [toms, sams] = [await own('Tom Lindqvist'), await own('Sam Idowu')];
  expect(toms).toBeGreaterThan(0);
  expect(sams).toBeGreaterThan(0);
  await expect(tom.locator('.fig b')).toHaveText(money(toms));
  await expect(sam.locator('.called')).toHaveAttribute('title', `Their own deals: ${money(sams)}`);
  await expect(sam.locator('.fig .meta')).toHaveText('Adjusted by you');
  const minor = async (at: ReturnType<Page['locator']>) => Number((await at.innerText()).replace(/[^0-9]/g, '')) * 100;
  expect(await minor(page.locator('.fc-team .fc-sum'))).toBe(toms + (await minor(sam.locator('.called'))));
  expect(await page.locator('.fc-figs > div:nth-child(1) b').innerText()).not.toBe(await page.locator('.fc-team .fc-sum').innerText());
  // Every bar is drawn on one scale, so two people's lengths compare as their sums do.
  const length = (row: typeof sam) => row.locator('.fc-trk > i').evaluateAll(parts => parts.reduce((n, i) => n + i.getBoundingClientRect().width, 0));
  const inPlay = async (name: string) => {
    const g = (await (await page.request.get(`/api/forecast?user=${people.indexOf(name) + 1}`)).json()).figures;
    return g.closed.amount + g.commit.amount + g.best_case.amount;
  };
  expect((await length(sam)) / (await length(tom))).toBeCloseTo((await inPlay('Sam Idowu')) / (await inPlay('Tom Lindqvist')), 1);
  await sam.scrollIntoViewIfNeeded();
  await shot(page, '02c-forecast-team');

  // The call is Tom's to change: typed in place, and taken away by emptying it.
  const was = await sam.locator('.called').innerText();
  await sam.getByRole('button', { name: 'Your call for Sam Idowu' }).click();
  const box = sam.getByRole('spinbutton');
  await box.fill('123456');
  await box.press('Enter');
  await expect(sam.locator('.called')).toHaveText('$123,456');
  await sam.getByRole('button', { name: 'Your call for Sam Idowu' }).click();
  await sam.getByRole('spinbutton').fill(String(Number(was.replace(/[$,]/g, ''))));
  await sam.getByRole('spinbutton').press('Enter');
  await expect(sam.locator('.called')).toHaveText(was);

  // The team is also a choice of whose.
  await page.getByRole('button', { name: /^Whose:/ }).click();
  await page.getByRole('menuitem', { name: 'Sales' }).click();
  await expect(page.locator('.fc-p')).toHaveCount(2);
  await expect(page.getByRole('button', { name: 'Change the quota' })).toHaveCount(0);
});
