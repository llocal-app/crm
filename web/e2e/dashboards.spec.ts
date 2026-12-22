import { expect, Page, test } from '@playwright/test';
import { flat, frozen, hold, shot, unique } from './kit';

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

const drawn = [
  { name: 'First reply against solving', definition: { object: 'case', rows: [{ field: 'priority' }], values: [{ fn: 'avg', field: 'first_reply_minutes', label: 'First reply' }, { fn: 'avg', field: 'solve_minutes', label: 'Solve' }], chart: 'pairs' }, mark: '.pl-svg .bar' },
  { name: 'Cases by person and priority', definition: { object: 'case', rows: [{ field: 'owner_id' }], across: { field: 'priority' }, values: [{ fn: 'count' }], chart: 'heat' }, mark: '.heat td:not(.sum) button' },
  { name: 'New cases by day', definition: { object: 'case', rows: [{ field: 'created_at', by: 'day' }], values: [{ fn: 'count' }], chart: 'calendar' }, mark: '.days-g button' },
  { name: 'Next close by owner', definition: { object: 'opportunity', rows: [{ field: 'owner_id' }], values: [{ fn: 'min', field: 'close_date', label: 'Next close' }], filters: [{ field: 'is_closed', op: '=', value: false }], chart: 'road' }, mark: '.flag' },
];
const computed = [{ name: 'Left to close', mark: '.pl-svg .guide' }, { name: 'Time to solve', mark: '.pl-svg .dot.far' }, { name: 'Pipeline over time', mark: '.pl-svg .band' }];

const all = [...computed, ...drawn];
const kept = async (page: Page) => Promise.all(drawn.map(({ name, definition }) => page.request.post('/api/reports', { data: { name, folder: '', definition: { filters: [], ...definition } } }).then(r => r.json()).then(r => r.id as number)));

test('a dashboard of every chart: made from the gallery, arranged, saved, shared, put on a wall and deleted', async ({ page, context }) => {
  const reports = await kept(page), name = unique('Every picture');
  await page.goto('/dashboards');
  await settled(page);
  await page.getByRole('button', { name: /^Dashboard:/ }).click();
  await page.getByRole('menuitem', { name: 'New dashboard' }).last().click();
  await expect(page.getByText('Nothing on it yet')).toBeVisible();
  await shot(page, '20-dashboard-empty');
  const gallery = page.getByRole('dialog', { name: 'Add a tile' });
  for (const [i, one] of ['Won by week', ...all.map(x => x.name), 'Note', 'My records', 'Activity'].entries()) {
    await page.getByRole('button', { name: 'Add a tile' }).click();
    if (!i) await shot(page, '21-gallery', false);
    await gallery.getByRole('button', { name: one, exact: true }).click();
    await expect(gallery).toBeHidden();
  }
  await page.getByLabel('The dashboard’s name').fill(name);
  await tile(page, 'Note').getByLabel('Text').fill('**Monday** at nine');

  // Moved by its grip onto the place it is to have, or by the arrow keys; made wider by either.
  const first = () => page.locator('.db-tile').evaluateAll(els => els.slice(0, 3).map(e => e.getAttribute('aria-label')));
  expect(await first()).toEqual(['Won by week', 'Left to close', 'Time to solve']);
  const grip = (await tile(page, 'Left to close').getByRole('button', { name: 'Drag to move' }).boundingBox())!, to = (await tile(page, 'Won by week').boundingBox())!;
  await page.mouse.move(grip.x + grip.width / 2, grip.y + grip.height / 2);
  await page.mouse.down();
  await page.mouse.move(to.x + to.width / 2, to.y + 40, { steps: 10 });
  await page.mouse.up();
  await expect.poll(first).toEqual(['Left to close', 'Won by week', 'Time to solve']);
  await tile(page, 'Time to solve').getByRole('button', { name: 'Drag to move' }).press('ArrowLeft');
  await expect.poll(first).toEqual(['Left to close', 'Time to solve', 'Won by week']);
  await tile(page, 'New cases by day').getByRole('button', { name: /^Size of/ }).press('ArrowRight');
  await expect(tile(page, 'New cases by day')).toHaveClass(/\bw2\b/);
  await page.getByRole('button', { name: /^Width of Next close by owner/ }).click();
  await page.getByRole('textbox', { name: 'Title of Won by week' }).fill('Won so far');
  await tile(page, 'Won so far').getByRole('switch', { name: 'Against the quota' }).click();
  await expect(tile(page, 'Won so far').locator('.ch-plot path.pj')).toBeVisible();
  await page.getByRole('button', { name: 'Done' }).click();
  await expect(page.getByRole('button', { name: `Dashboard: ${name}` })).toBeVisible();

  // Opened again, it is as it was arranged, and every picture is drawn, each with its table.
  await page.reload();
  await settled(page);
  expect(await first()).toEqual(['Left to close', 'Time to solve', 'Won so far']);
  await expect(tile(page, 'Won so far').locator('.ch-plot path.pj')).toBeVisible();
  for (const { name, mark } of all) {
    await expect(tile(page, name).locator(mark).first()).toBeAttached();
    expect(await tile(page, name).locator('table').first().locator('tbody tr').count(), name).toBeGreaterThan(1);
  }
  await expect(tile(page, 'Note').locator('strong')).toHaveText('Monday');
  await expect(tile(page, 'My records').locator('.gd-list tr').first()).toBeVisible();
  await expect(tile(page, 'Activity').locator('.gd-stream li').first()).toBeVisible();
  await flat(page);
  await shot(page, '21-every-chart');
  const behind = page.getByRole('dialog').filter({ has: page.locator('.rp-drill') });
  await tile(page, 'Time to solve').locator('.dot.far').first().click();
  await expect(behind.locator('.rp-dfig')).toContainText('1 case');
  await expect(behind.locator('.rp-recs tbody tr')).toHaveCount(1);
  await behind.getByRole('button', { name: 'Close' }).click();

  await page.getByRole('button', { name: 'Share', exact: true }).click();
  await page.getByRole('button', { name: 'Share with someone' }).click();
  await page.getByLabel('Find a person or a team').fill('sam');
  await page.getByLabel('Find a person or a team').press('Enter');
  await expect(page.getByRole('group', { name: 'Shared with' })).toContainText('Sam Idowu');
  await shot(page, '21-shared', false);
  await page.keyboard.press('Escape');
  await page.getByRole('button', { name: `Star ${name}` }).click();
  await expect(page.getByRole('button', { name: `Star ${name}` })).toHaveAttribute('aria-pressed', 'true');
  await page.getByRole('button', { name: 'Copy, full screen and more' }).click();
  await page.getByRole('menuitem', { name: 'Full screen' }).click();
  await expect(page.locator('.db-wall').getByRole('heading', { name })).toBeVisible();
  await shot(page, '21-wall', false);
  await page.getByRole('button', { name: 'Leave full screen' }).click();
  await expect(page.locator('.db-wall')).toHaveCount(0);

  // Who it is shared with opens it, changes nothing, and is shown no report that is not theirs to open.
  const as = (at: string) => context.addCookies([{ name: 'llocal_dev_as', value: at, url: test.info().project.use.baseURL! }]);
  await as('2');
  await page.reload();
  await settled(page);
  await expect(page.getByRole('button', { name: 'Edit', exact: true })).toHaveCount(0);
  await expect(tile(page, 'Cases by person and priority')).toHaveCount(0);
  await as('0');
  await page.reload();
  await settled(page);
  await page.getByRole('button', { name: 'Edit', exact: true }).click();
  await page.getByRole('button', { name: 'Delete the dashboard' }).click();
  await page.getByRole('dialog').getByRole('button', { name: 'Delete' }).click();
  await settled(page);
  await page.getByRole('button', { name: /^Dashboard:/ }).click();
  await expect(page.getByRole('menuitem', { name })).toHaveCount(0);
  for (const r of reports) await page.request.delete(`/api/reports/${r}`);
});

test('every chart fits a phone, the road down it, and a square opens what is behind it', { tag: '@phone' }, async ({ page }) => {
  const reports = await kept(page);
  const own = (object: string, kind: string) => ({ kind: 'report', settings: { definition: { object, kind } } });
  const tiles = [own('opportunity', 'left_to_close'), own('case', 'time_to_solve'), own('opportunity', 'pipeline_over_time'), ...reports.map(report_id => ({ report_id }))];
  const { id } = await page.request.post('/api/dashboards', { data: { name: unique('Every picture'), folder: '', period: '', tiles } }).then(r => r.json());
  await page.goto(`/dashboards/${id}`);
  await settled(page);
  for (const { name, mark } of all) await expect(tile(page, name).locator(mark).first()).toBeAttached();
  await flat(page);
  await shot(page, '21-every-chart');
  const cell = tile(page, 'Cases by person and priority').locator('.heat td:not(.sum) button').first(), n = (await cell.innerText()).trim();
  await cell.click();
  const behind = page.getByRole('dialog').filter({ has: page.locator('.rp-drill') });
  await expect(behind.locator('.rp-dfig')).toContainText(`${n} case`);
  await behind.getByRole('button', { name: 'Close' }).click();
  await tile(page, 'Next close by owner').scrollIntoViewIfNeeded();
  await expect(tile(page, 'Next close by owner').locator('.road-v .now')).toBeVisible();
  await page.request.delete(`/api/dashboards/${id}`);
  for (const r of reports) await page.request.delete(`/api/reports/${r}`);
});
