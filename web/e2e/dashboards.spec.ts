import { BrowserContext, expect, Page, test } from '@playwright/test';
import { frozen, hold, phone, shot, unique } from './kit';

frozen();

// Dashboards: the two a CRM starts with draw the quarter; one period and one "whose" change
// every tile; each person sees their own rows, and a tile over a field hidden from them says
// so; a tile opens the records behind a bar; and a dashboard is made, arranged and deleted.

const people = ['Maya Okafor', 'Tom Lindqvist', 'Sam Idowu', 'Luis Ortega', 'Priya Shah', 'Kai Wen', 'Hannah Cole', 'Ana Brandt'];
const as = (context: BrowserContext, name: string) =>
  context.addCookies([{ name: 'llocal_dev_as', value: String(people.indexOf(name)), url: test.info().project.use.baseURL! }]);
const money = (minor: number) => new Intl.NumberFormat('en-US', { style: 'currency', currency: 'USD', maximumFractionDigits: 0 }).format(Math.round(minor / 100));
const tile = (page: Page, name: string) => page.locator('.db-grid').getByRole('region', { name, exact: true });
/** Every tile has its answer: none is still a shape of what is coming. A busy machine may take longer than a wait's usual five seconds over a board's reports. */
const settled = async (page: Page) => {
  await expect(page.locator('.db-grid:not([role=status]) .db-tile').first()).toBeVisible({ timeout: 20_000 });
  await expect(page.locator('.db-grid .db-bone')).toHaveCount(0);
};
async function board(page: Page, template: string) {
  const list = await (await page.request.get('/api/dashboards')).json();
  return list.find((b: { template?: string }) => b.template === template);
}
/** What a tile's report answers, asked by the test itself. */
async function asked(page: Page, tileOf: { report_id: number }, more = '') {
  return (await page.request.get(`/api/reports/run?id=${tileOf.report_id}${more}`)).json();
}

test('Home says ahead or behind the quota just as the Sales dashboard does, and with no quota claims nothing', async ({ page, context }) => {
  const sales = await board(page, 'sales');
  await page.goto(`/dashboards/${sales.id}?w=mine`);
  await settled(page);
  const said = (await tile(page, 'Won').locator('.ch-delta').innerText()).trim();
  expect(said).toMatch(/ahead of pace|behind pace|On pace/);
  await page.goto('/');
  const verdict = page.locator(phone() ? '.h3-kpi .delta' : '.h3-pace .delta');
  await expect(verdict).toHaveText(said);

  // Ana, the newest, has no quota yet.
  await as(context, 'Ana Brandt');
  await page.goto('/');
  await expect(page.locator(phone() ? '.h3-kpi' : '#h-won').filter({ hasText: 'Won this quarter' })).toBeVisible();
  await page.waitForLoadState('networkidle');
  await expect(page.locator('.delta')).toHaveCount(0);
});

test('the Sales dashboard draws the quarter, and its period and whose change every tile', async ({ page }) => {
  const sales = await board(page, 'sales'), tiles = (await (await page.request.get(`/api/dashboards/${sales.id}`)).json()).tiles;
  const release = await hold(page, /\/api\/reports\/run/);
  await page.goto('/dashboards');
  await expect(page).toHaveURL(new RegExp(`/dashboards/${sales.id}$`));
  await expect(page.locator('.db-grid .db-bone').first()).toBeVisible();
  await shot(page, '20-dashboard-loading');
  await release();
  await settled(page);
  await expect(page.locator('.db-tile')).toHaveCount(tiles.length);
  // The first tile is what was won this quarter, against what was to be won; the others each a report's own figure.
  const won = await asked(page, tiles[0], '&period=this_quarter&target=quota');
  await expect(tile(page, 'Won').locator('.db-big')).toHaveText(money(won.totals.values[0]));
  // The target says it is a quota and how much of it is won; its (i) says whose quotas it adds up, and they add up to it.
  await expect(tile(page, 'Won').locator('.db-quota')).toContainText(`${Math.round(won.totals.values[0] / won.target * 100)}% of a ${money(won.target)} quota`);
  expect(won.quotas.reduce((t: number, q: { amount: number }) => t + q.amount, 0)).toBe(won.target);
  for (const q of won.quotas) await expect(tile(page, 'Won').locator('.db-quota .tip')).toHaveAttribute('aria-label', new RegExp(`${q.name} ${money(q.amount).replace('$', '\\$')}`));
  // Ahead, behind, or on pace when the gap is under a hundredth of the pace: green, amber, or ink.
  const gap = won.totals.values[0] - won.pace;
  const pace = tile(page, 'Won').locator('.ch-delta .delta');
  if (Math.abs(gap) < won.pace / 100) await expect(pace).toHaveText('On pace');
  else await expect(pace).toHaveText(gap > 0 ? /ahead of pace/ : /behind pace/);
  await expect(pace).toHaveClass(Math.abs(gap) < won.pace / 100 ? /plain/ : gap > 0 ? /good/ : /bad/);
  // An average says so, and is the average of every stay, its bars each a stage's: the same rule on every board.
  const stays = await asked(page, tiles.find((t: { report: { name: string } }) => t.report.name === 'Time in each stage'), '&period=this_quarter');
  await expect(tile(page, 'Time in each stage').locator('.db-fig')).toHaveText(new RegExp(`on average$`));
  const each = stays.rows.reduce((t: number, r: any) => t + r.values[0] * r.count, 0) / stays.count;
  expect(Math.abs(each - stays.totals.values[0])).toBeLessThan(stays.rows.length);
  const pipeline = await asked(page, tiles[1], '&period=this_quarter');
  await expect(tile(page, 'Pipeline closing').locator('.db-fig')).toHaveText(money(pipeline.totals.values[0]));
  await expect(tile(page, 'Pipeline closing').locator('.ch-row')).toHaveCount(pipeline.rows.length);
  // Each tile is shown once at either width: a phone has no row of figures over them to say them twice.
  await expect(page.locator('.db-sum')).toHaveCount(0);
  await expect(tile(page, 'Pipeline closing').locator('.db-fig')).toBeVisible();
  await shot(page, '20-dashboard');
  if (phone()) {
    await tile(page, 'Forecast by month').scrollIntoViewIfNeeded();
    await shot(page, '20-dashboard-tiles');
  }

  // Another period: every tile is asked again, over it.
  const runs: string[] = [];
  page.on('request', r => r.url().includes('/api/reports/run') && runs.push(r.url()));
  await page.getByRole('button', { name: /^Period:/ }).click();
  await page.getByRole('menuitem', { name: 'Last quarter' }).click();
  await expect(page).toHaveURL(/p=last_quarter/);
  await settled(page);
  // The old figures stand until the new ones come, so the tiles are counted as they are asked again.
  await expect.poll(() => runs.filter(u => u.includes('period=last_quarter')).length).toBe(tiles.length);
  const before = await asked(page, tiles[0], '&period=last_quarter&target=quota');
  await expect(tile(page, 'Won').locator('.db-big')).toHaveText(money(before.totals.values[0]));
  expect(before.totals.values[0]).not.toBe(won.totals.values[0]);

  // Whose: mine. Every tile again, and the figures are the person's own.
  runs.length = 0;
  await page.getByRole('button', { name: /^Whose:/ }).click();
  await page.getByRole('menuitem', { name: /Me$/ }).click();
  await expect(page).toHaveURL(/w=mine/);
  await settled(page);
  await expect.poll(() => runs.filter(u => u.includes('whose=mine') && u.includes('period=last_quarter')).length).toBe(tiles.length);
  const mine = await asked(page, tiles[1], '&period=last_quarter&whose=mine');
  if (mine.count) await expect(tile(page, 'Pipeline closing').locator('.db-fig')).toHaveText(money(mine.totals.values[0]));
  // Tiles with nothing in the period are said once, above the grid; none of them is headed $0.
  // And it names them, so the answer the person came for, nothing, is not folded away.
  if (await page.locator('.db-empty').count()) {
    await expect(page.locator('.db-empty')).toContainText(/nothing of yours last quarter/i);
    const shown = await page.locator('.db-tile').evaluateAll(ts => ts.map(t => t.getAttribute('aria-label')));
    const folded = tiles.map((t: { title: string; report: { name: string } }) => t.title || t.report.name).filter((n: string) => !shown.includes(n));
    if (folded.length && shown.length) for (const n of folded) await expect(page.locator('.db-empty')).toContainText(n);
  }
  expect(await page.locator('.db-none').count()).toBeLessThan(2);
  expect(await page.locator('.db-tile').evaluateAll(ts => ts.filter(t => t.querySelector('.db-none') && t.querySelector('.db-fig')).length)).toBe(0);
  await shot(page, '20-dashboard-mine');
});

test('each person’s dashboard is their own rows, and a tile over a hidden field says so', async ({ page, context }) => {
  const sales = await board(page, 'sales'), tiles = (await (await page.request.get(`/api/dashboards/${sales.id}`)).json()).tiles;
  const all = await asked(page, tiles[1], '&period=this_quarter');
  await page.goto(`/dashboards/${sales.id}`);
  await settled(page);
  await expect(tile(page, 'Pipeline closing').locator('.db-fig')).toHaveText(money(all.totals.values[0]));

  // Sam, in Sales, reads his own deals: the same dashboard, his figures.
  await as(context, 'Sam Idowu');
  const his = await asked(page, tiles[1], '&period=this_quarter');
  expect(his.totals.values[0]).toBeLessThan(all.totals.values[0]);
  await page.goto(`/dashboards/${sales.id}`);
  await settled(page);
  await expect(tile(page, 'Pipeline closing').locator('.db-fig')).toHaveText(money(his.totals.values[0]));
  await expect(page.getByRole('button', { name: 'Edit' })).toHaveCount(0);
  await shot(page, '20-dashboard-rep');

  // Amounts hidden from Sales: the tiles built on them keep their place, say so, and count what Sam may see.
  await as(context, 'Maya Okafor');
  expect((await page.request.patch('/api/setup/access/fields/opportunity/amount', { data: { roles: { sales: 'hidden' } } })).status()).toBe(204);
  try {
    await as(context, 'Sam Idowu');
    await page.goto(`/dashboards/${sales.id}`);
    await settled(page);
    await expect(page.locator('.db-tile')).toHaveCount(tiles.length);
    // Only the money is left out: the deals in each stage are still counted.
    await expect(tile(page, 'Pipeline closing').locator('.hid')).toContainText('Amount and Weighted');
    // The hero counts the deals won and lays them against nothing: a quota is money, hidden with it.
    const hero = tile(page, 'Won');
    await expect(hero.locator('.db-big')).toHaveText(/^[\d,]+ opportunit/);
    await expect(hero).not.toContainText(/ of |pace|\$/);
    await expect(tile(page, 'Pipeline closing').locator('.ch-row').first()).toBeVisible();
    await expect(tile(page, 'Time in each stage').locator('.ch-row').first()).toBeVisible();
    await expect(tile(page, 'Leads by source').locator('.ch-row').first()).toBeVisible();
    await shot(page, '20-dashboard-hidden');
  } finally {
    await as(context, 'Maya Okafor');
    expect((await page.request.patch('/api/setup/access/fields/opportunity/amount', { data: { roles: { sales: '' } } })).status()).toBe(204);
    // Hiding a field has search read its object again: that is done before the next test looks for a deal by its words.
    while ((await (await page.request.post('/api/work')).json()).more);
  }
});

test('the Support dashboard, a tile that fails alone, and the records behind a bar', async ({ page }) => {
  const support = await board(page, 'support'), tiles = (await (await page.request.get(`/api/dashboards/${support.id}`)).json()).tiles;
  await page.goto(`/dashboards/${support.id}`);
  await settled(page);
  const open = await asked(page, tiles[0]);
  await expect(tile(page, 'Open cases').locator('.db-fig')).toHaveText(`${open.count} cases`);
  await expect(tile(page, 'Breaches').locator('.ch-fig')).toContainText('breached');
  // More new cases than the week before is neither good nor bad by itself: ink, never green.
  for (const d of await tile(page, 'New cases by week').locator('.ch-delta .delta').all()) await expect(d).toHaveClass(/plain/);
  await expect(tile(page, 'Time to first reply and to solve').locator('.ch-plot')).toHaveCount(2);
  await expect(tile(page, 'Time to first reply and to solve')).toContainText('business hours');
  // Each tile says over what it counts: open now, or made in the period.
  await expect(tile(page, 'Open cases').locator('.db-when')).toHaveText('now');
  await expect(tile(page, 'Cases by status and priority').locator('.db-when')).toHaveText('made this quarter');
  await shot(page, '20-dashboard-support');
  if (phone()) {
    await tile(page, 'Time to first reply and to solve').scrollIntoViewIfNeeded();
    await shot(page, '20-dashboard-support-tiles');
  }

  // A bar of a tile opens the cases behind it.
  const first = tile(page, 'Open cases').locator('.ch-row').first();
  await first.scrollIntoViewIfNeeded();
  await first.click();
  const behind = page.getByRole('dialog').filter({ has: page.locator('.rp-drill') });
  await expect(behind.locator('.rp-dfig')).toContainText(`${open.rows[0].count} cases`);
  await expect(behind.locator('.rp-recs tbody tr').first()).toBeVisible();
  expect(await behind.locator('.rp-recs').evaluate(t => t.scrollWidth <= t.parentElement!.clientWidth + 1)).toBe(true);
  await expect(behind.locator('.rp-recs')).not.toContainText('00000');
  // Priority in a table is its word, Normal too: no cell is a bare mark or a blank.
  const priority = (await behind.locator('.rp-recs thead th').allInnerTexts()).indexOf('Priority');
  const seen = (cells: Element[]) => cells.map(c => { const x = c.cloneNode(true) as Element; x.querySelectorAll('.sr-only').forEach(s => s.remove()); return x.textContent!.trim(); });
  if (!phone() && priority >= 0) for (const p of await behind.locator(`.rp-recs tbody td:nth-child(${priority + 1})`).evaluateAll(seen)) expect(p).toMatch(/^(Low|Normal|High|Urgent)$/);
  await shot(page, '20-dashboard-drill', false);
  await behind.getByRole('button', { name: 'Close' }).click();

  // Ratings are Good and Bad and their shares; Good opens exactly the cases rated Good.
  const ratings = await asked(page, tiles[2], '&period=this_quarter');
  await expect(tile(page, 'Ratings').locator('.ch-arc').first()).toContainText('Good');
  await tile(page, 'Ratings').locator('.ch-arc').first().click();
  await expect(behind.locator('.rp-dfig')).toContainText(`${ratings.rows[0].count} case`);
  const listed = await (await page.request.get(`/api/reports/rows?id=${tiles[2].report_id}&period=this_quarter&limit=200&at=` + encodeURIComponent(JSON.stringify([{ value: 'Good' }])))).json();
  expect(listed.records.length).toBe(ratings.rows[0].count);
  await shot(page, '20-dashboard-ratings', false);
  await behind.getByRole('button', { name: 'Close' }).click();

  // One tile's report fails: that tile says so, and the others are whole.
  await page.route(new RegExp(`/api/reports/run\\?id=${tiles[1].report_id}&`), r => r.fulfill({ status: 500, body: 'Something went wrong in the CRM.' }));
  await page.reload();
  await settled(page);
  await expect(tile(page, 'Breaches')).toContainText('Didn’t load');
  await expect(tile(page, 'Open cases').locator('.ch-row').first()).toBeVisible();
  await shot(page, '20-dashboard-failed');
  // One too big to draw says so too; not photographed, as none of the demo's tiles could be.
  await page.route(new RegExp(`/api/reports/run\\?id=${tiles[2].report_id}&`), r => r.fulfill({ status: 400, body: 'Too many matches to read at once. Add a filter to narrow them.' }));
  await page.reload();
  await settled(page);
  await expect(tile(page, 'Ratings')).toContainText('Too much to draw quickly');
  await page.unrouteAll();
  await tile(page, 'Breaches').getByRole('button', { name: 'Try again' }).click();
  await expect(tile(page, 'Breaches').locator('.ch-fig')).toBeVisible();
});

test('a dashboard is made, its tiles added and arranged, saved, and deleted', async ({ page }) => {
  const name = unique('Monday stand-up');
  await page.goto('/dashboards');
  await settled(page);
  await page.getByRole('button', { name: /^Dashboard:/ }).click();
  await page.getByRole('menuitem', { name: 'New dashboard' }).last().click();
  await expect(page.getByText('Nothing on it yet')).toBeVisible();
  await shot(page, '20-dashboard-empty');
  for (const report of ['Pipeline by stage', 'Won by week', 'Leads by source']) {
    await page.getByRole('button', { name: 'Add a tile' }).click();
    await page.getByRole('dialog', { name: 'Add a tile' }).getByRole('button', { name: report, exact: true }).click();
    await expect(page.getByRole('dialog', { name: 'Add a tile' })).toBeHidden();
  }
  await page.getByLabel('The dashboard’s name').fill(name);
  await expect(page.locator('.db-tile')).toHaveCount(3);
  const order = () => page.locator('.db-tile').evaluateAll(els => els.map(e => e.getAttribute('aria-label')));
  expect(await order()).toEqual(['Pipeline by stage', 'Won by week', 'Leads by source']);
  if (phone()) {
    // On a phone a tile moves up or down a place.
    await page.getByRole('button', { name: 'Move Leads by source up' }).click();
  } else {
    // On a computer it is dragged by its grip onto the place it is to have, and made wider.
    const grip = (await tile(page, 'Leads by source').getByRole('button', { name: 'Drag to move' }).boundingBox())!;
    const to = (await tile(page, 'Won by week').boundingBox())!;
    await page.mouse.move(grip.x + grip.width / 2, grip.y + grip.height / 2);
    await page.mouse.down();
    await page.mouse.move(to.x + to.width / 2, to.y + 40, { steps: 10 });
    await page.mouse.up();
    await page.getByRole('button', { name: 'Width of Won by week: A third' }).click();
    await expect(page.getByRole('button', { name: 'Width of Won by week: Half' })).toBeVisible();
  }
  await expect.poll(order).toEqual(['Pipeline by stage', 'Leads by source', 'Won by week']);
  // A tile's title and its target are set here too.
  await page.getByRole('textbox', { name: 'Title of Won by week' }).fill('Won so far');
  await tile(page, 'Won so far').getByRole('switch', { name: 'Against the quota' }).click();
  // Ticked, the quota is drawn at once: the pace line stands in the picture.
  if (!phone()) await expect(tile(page, 'Won so far').locator('.ch-plot path.pj')).toBeVisible();
  // Every title is read whole where it is typed: none is cut by the tools beside it.
  const cut = await page.locator('input.db-title').evaluateAll(els => els.filter(e => (e as HTMLInputElement).scrollWidth > (e as HTMLInputElement).clientWidth + 1).map(e => (e as HTMLInputElement).value || (e as HTMLInputElement).placeholder));
  expect(cut).toEqual([]);
  await shot(page, '20-dashboard-edit');
  await page.getByRole('button', { name: 'Done' }).click();
  await expect(page.getByRole('button', { name: `Dashboard: ${name}` })).toBeVisible();
  await settled(page);
  expect(await order()).toEqual(['Pipeline by stage', 'Leads by source', 'Won so far']);
  const kept = (await (await page.request.get('/api/dashboards')).json()).find((b: { name: string }) => b.name === name);
  const tiles = (await (await page.request.get(`/api/dashboards/${kept.id}`)).json()).tiles;
  expect(tiles.find((t: { title: string }) => t.title === 'Won so far').chart.target).toBe('quota');

  // It is there when opened again, as it was arranged; then deleted, for the next run.
  await page.reload();
  await settled(page);
  expect(await order()).toEqual(['Pipeline by stage', 'Leads by source', 'Won so far']);
  await page.getByRole('button', { name: 'Edit' }).click();
  await page.getByRole('button', { name: 'Delete the dashboard' }).click();
  await page.getByRole('dialog').getByRole('button', { name: 'Delete' }).click();
  await settled(page);
  await page.getByRole('button', { name: /^Dashboard:/ }).click();
  await expect(page.getByRole('menuitem', { name })).toHaveCount(0);
});
