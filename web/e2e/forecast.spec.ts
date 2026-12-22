import { BrowserContext, expect, Page, test } from '@playwright/test';
import { frozen, hold, phone, shot } from './kit';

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

test('an Admin sets a quota in place', async ({ page }) => {
  await page.goto('/forecast?p=m1');
  await expect(figure(page, 1)).toBeVisible();
  await page.getByRole('button', { name: /^(Set a quota|Change the quota)$/ }).click();
  await page.locator('.fc-qf input').first().fill('90000');
  await page.getByRole('button', { name: 'Save quota' }).click();
  await expect(page.locator('.fc-figs')).toContainText('$90,000');
  await page.getByRole('button', { name: 'Change the quota' }).click();
  await page.locator('.fc-qf input').first().fill('');
  await page.getByRole('button', { name: 'Save quota' }).click();
  await expect(page.locator('.fc-figs')).not.toContainText('$90,000');
});

// What the team expects to close is one figure: the top's gap and the people's card read the
// manager's adjustment alike. Each person's quota is a figure with their share of it, set month
// by month from their row; whom the forecast covers is said.
test('a Manager reads one expected figure, and sets each person’s quota month by month', async ({ page, context }) => {
  await as(context, 'Tom Lindqvist');
  await page.goto('/forecast?t=1');
  const sum = page.locator('.fc-team .fc-sum');
  await expect(sum).toBeVisible();
  const minor = async (at: ReturnType<Page['locator']>) => Number((await at.innerText()).replace(/[^0-9]/g, '')) * 100;
  const f = await (await page.request.get(`/api/forecast?team=1&start=${(await (await page.request.get('/api/forecast')).json()).start}`)).json();
  expect(f.called).toBe(true);
  expect(await minor(sum)).toBe(f.expected);
  await expect(page.locator('.fc-figs')).toContainText('Adjusted');
  await expect(page.locator('.fc-gap .meta')).toHaveText(/^Adjusted (leaves|covers it)$/);
  const gap = f.quota - f.expected;
  await expect(page.locator('.fc-gap .delta')).toHaveText(gap > 0 ? `${money(gap)} to find` : `+${money(-gap)} over`);
  await expect(page.locator('.fc-who')).toContainText('Everyone in Sales');

  await page.goto('/forecast');
  await expect(page.locator('.fc-who')).toContainText('The people in Sales, the team you manage');
  const sam = page.locator('.fc-p', { hasText: 'Sam Idowu' });
  const quota = sam.getByRole('button', { name: 'Quota for Sam Idowu' });
  await expect(quota).toContainText(/\d+%\s*of \$[\d,]+/);
  await expect(page.locator('.fc-p', { hasText: 'Tom Lindqvist' }).getByRole('button', { name: /^Quota for/ })).toHaveCount(0);
  await sam.scrollIntoViewIfNeeded();
  await shot(page, '62m-forecast-team');
  await quota.click();
  const boxes = page.locator('.fc-qf input');
  await expect(boxes).toHaveCount(3);
  await shot(page, '62m-forecast-quota', !phone(), true);
  const was = await boxes.nth(2).inputValue();
  await boxes.nth(2).fill('');
  await page.getByRole('button', { name: 'Save quota' }).click();
  const months = async () => Object.keys((await (await page.request.get('/api/forecast?user=3')).json()).people[0].quotas).length;
  await expect.poll(months).toBe(2);
  await quota.click();
  await expect(boxes.nth(2)).toHaveValue('');
  await boxes.nth(2).fill(was);
  await page.getByRole('button', { name: 'Save quota' }).click();
  await expect.poll(months).toBe(3);
});

test('someone with nothing to forecast, waiting, and failed', async ({ page, context }) => {
  await as(context, 'Priya Shah');
  await page.goto('/forecast');
  await expect(page.locator('.fc-deals app-state')).toBeVisible();
  await expect(page.locator('.fc-cat')).toHaveCount(0);
  await expect(page.getByRole('button', { name: /Set|Change the quota/ })).toHaveCount(0);
  await shot(page, '02c-forecast-empty');

  await as(context, 'Maya Okafor');
  const release = await hold(page, /\/api\/forecast/);
  await page.goto('/forecast');
  await expect(page.locator('.fc-hero[role=status]')).toBeVisible();
  // The skeleton is the page's own shape: every bone inside its card, and the list as wide as the loaded one.
  const inside = await page.locator('.card[role=status]').evaluateAll(cards => cards.every(c => { const b = c.getBoundingClientRect(); return [...c.querySelectorAll('.skel')].every(s => s.getBoundingClientRect().right <= b.right + 0.5); }));
  expect(inside).toBe(true);
  await expect(page.locator('.fc-body')).toBeVisible();
  await shot(page, '02c-forecast-loading', false);
  await release();

  // Someone else's forecast this person may not see is no failure: nothing red, and the way back to their own.
  await as(context, 'Hannah Cole');
  const sam = people.indexOf('Sam Idowu') + 1;
  await page.goto(`/forecast?u=${sam}`);
  await expect(page.locator('app-state')).toContainText('isn’t yours to see');
  await expect(page.getByRole('alert')).toHaveCount(0);
  await expect(page.getByRole('button', { name: 'Show mine' })).toHaveClass(/primary/);
  // The picker names whose was asked for, struck behind the Hidden eye, never "Me"; Show mine switches it.
  await expect(page.getByRole('button', { name: /^Whose:/ })).toHaveAccessibleName('Whose: Sam, hidden from you');
  await shot(page, '02c-forecast-refused', false);
  await page.getByRole('button', { name: /^Whose:/ }).click();
  await expect(page.getByRole('menuitem')).toHaveText([/Me$/]);
  await page.keyboard.press('Escape');
  await as(context, 'Maya Okafor');
  await page.route(/\/api\/forecast/, r => r.fulfill({ status: 500, contentType: 'text/plain', body: 'Something went wrong in the CRM. If it keeps happening, its log says why: on llocal, in the logs on the app’s page; run on its own, in the server’s output.' }));
  await page.goto('/forecast');
  await expect(page.getByRole('alert')).toContainText('If it keeps happening, its log says why');
  await shot(page, '02c-forecast-failed', false);
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(phone() ? 390 : 1280);
});
