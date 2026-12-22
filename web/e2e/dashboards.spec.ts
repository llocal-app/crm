import { expect, Page, test } from '@playwright/test';
import { frozen, hold, shot, unique } from './kit';

frozen();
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

test('a dashboard is made, its tiles added and arranged, saved, and deleted', async ({ page }) => {
  const name = unique('Monday stand-up');
  await page.goto('/dashboards');
  await settled(page);
  await page.getByRole('button', { name: /^Dashboard:/ }).click();
  await page.getByRole('menuitem', { name: 'New dashboard' }).last().click();
  await expect(page.getByText('No tiles yet. Add one from a report.')).toBeVisible();
  await shot(page, '20-dashboard-empty');
  await page.getByRole('button', { name: 'Add a tile' }).click();
  await page.getByLabel('The dashboard’s name').fill(name);
  for (const report of ['Pipeline by stage', 'Won by week', 'Leads by source']) {
    await page.getByRole('button', { name: 'Add a tile' }).click();
    await page.getByRole('menuitem', { name: report, exact: true }).click();
  }
  await expect(page.locator('.db-tile')).toHaveCount(3);
  const order = () => page.locator('.db-tile').evaluateAll(els => els.map(e => e.getAttribute('aria-label')));
  expect(await order()).toEqual(['Pipeline by stage', 'Won by week', 'Leads by source']);
  // On a computer it is dragged by its grip onto the place it is to have, and made wider.
  const grip = (await tile(page, 'Leads by source').getByRole('button', { name: 'Drag to move' }).boundingBox())!;
  const to = (await tile(page, 'Won by week').boundingBox())!;
  await page.mouse.move(grip.x + grip.width / 2, grip.y + grip.height / 2);
  await page.mouse.down();
  await page.mouse.move(to.x + to.width / 2, to.y + 40, { steps: 10 });
  await page.mouse.up();
  await page.getByRole('button', { name: 'Width of Won by week: A third' }).click();
  await expect(page.getByRole('button', { name: 'Width of Won by week: Half' })).toBeVisible();
  await expect.poll(order).toEqual(['Pipeline by stage', 'Leads by source', 'Won by week']);
  // A tile's title and its target are set here too.
  await page.getByRole('textbox', { name: 'Title of Won by week' }).fill('Won so far');
  await tile(page, 'Won so far').getByRole('switch', { name: 'Against the quota' }).click();
  // Ticked, the quota is drawn at once: the pace line stands in the picture.
  await expect(tile(page, 'Won so far').locator('.ch-plot path.pj')).toBeVisible();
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
