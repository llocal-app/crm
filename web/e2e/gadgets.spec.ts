import { BrowserContext, expect, Page, test } from '@playwright/test';
import { flat, frozen, phone, shot, unique } from './kit';

frozen();

// A dashboard over every kind of chart and gadget: put together from the gallery, set, moved and
// sized by the keyboard, shared with one person, starred and shown on a wall; at a phone's width,
// the same tiles one under another.

const as = (context: BrowserContext, at: number) => context.addCookies([{ name: 'llocal_dev_as', value: String(at), url: test.info().project.use.baseURL! }]);
const tile = (page: Page, name: string) => page.locator('.db-grid').getByRole('region', { name, exact: true });
const settled = async (page: Page) => {
  await expect(page.locator('.db-grid:not([role=status]) .db-tile').first()).toBeVisible({ timeout: 20_000 });
  await expect(page.locator('.db-grid .db-bone')).toHaveCount(0, { timeout: 20_000 });
};

const drawn = [
  { name: 'First reply against solving', definition: { object: 'case', rows: [{ field: 'priority' }], values: [{ fn: 'avg', field: 'first_reply_minutes', label: 'First reply' }, { fn: 'avg', field: 'solve_minutes', label: 'Solve' }], chart: 'pairs' }, mark: '.pl-svg .bar' },
  { name: 'Cases by person and priority', definition: { object: 'case', rows: [{ field: 'owner_id' }], across: { field: 'priority' }, values: [{ fn: 'count' }], chart: 'heat' }, mark: '.heat td:not(.sum) button' },
  { name: 'New cases by day', definition: { object: 'case', rows: [{ field: 'created_at', by: 'day' }], values: [{ fn: 'count' }], chart: 'calendar' }, mark: '.days-g button' },
  { name: 'Next close by owner', definition: { object: 'opportunity', rows: [{ field: 'owner_id' }], values: [{ fn: 'min', field: 'close_date', label: 'Next close' }], filters: [{ field: 'is_closed', op: '=', value: false }], chart: 'road' }, mark: '.flag' },
];
const computed = [{ name: 'Left to close', mark: '.pl-svg .guide' }, { name: 'Time to solve', mark: '.pl-svg .dot.far' }, { name: 'Pipeline over time', mark: '.pl-svg .band' }];

test('a dashboard of every chart: made from the gallery, arranged by keyboard, shared, and put on a wall', async ({ page, context }) => {
  test.setTimeout(90_000);
  const reports: number[] = [];
  for (const { name, definition } of drawn) reports.push((await (await page.request.post('/api/reports', { data: { name, folder: '', definition: { filters: [], ...definition } } })).json()).id);
  const board = unique('Every picture');
  let id: number;

  if (phone()) {
    const own = (object: string, kind: string) => ({ kind: 'report', settings: { definition: { object, kind } } });
    const tiles = [own('opportunity', 'left_to_close'), own('case', 'time_to_solve'), own('opportunity', 'pipeline_over_time'), ...reports.map(report_id => ({ report_id }))];
    id = (await (await page.request.post('/api/dashboards', { data: { name: board, folder: '', period: '', tiles } })).json()).id;
    await page.goto(`/dashboards/${id}`);
  } else {
    await page.goto('/dashboards');
    await page.getByRole('button', { name: /^Dashboard:/ }).click();
    await page.getByRole('menuitem', { name: 'New dashboard' }).click();
    await page.getByRole('button', { name: 'Add a tile' }).click();
    const gallery = page.getByRole('dialog', { name: 'Add a tile' });
    await expect(gallery.getByRole('button', { name: 'Note', exact: true })).toBeVisible();
    await shot(page, '21-gallery', false);
    for (const [i, name] of [...computed, ...drawn].map(x => x.name).concat('Note', 'My records', 'Activity').entries()) {
      if (i) await page.getByRole('button', { name: 'Add a tile' }).click();
      await gallery.getByRole('button', { name, exact: true }).click();
    }
    // A gadget that needs something asks for it where it stands.
    await tile(page, 'Note').getByLabel('Text').fill('**Monday** at nine');
    // The keyboard moves a tile by its grip and sizes it by its corner.
    await tile(page, 'Time to solve').getByRole('button', { name: 'Drag to move' }).press('ArrowLeft');
    await expect(page.locator('.db-tile').first()).toHaveAttribute('aria-label', 'Time to solve');
    await tile(page, 'New cases by day').getByRole('button', { name: /^Size of/ }).press('ArrowRight');
    await tile(page, 'Next close by owner').getByRole('button', { name: /^Size of/ }).press('ArrowRight');
    await expect(tile(page, 'New cases by day')).toHaveClass(/\bw2\b/);
    await page.getByLabel('The dashboard’s name').fill(board);
    await page.getByRole('button', { name: 'Done' }).click();
    await expect(page.getByRole('button', { name: `Dashboard: ${board}` })).toBeVisible();
    id = Number(page.url().match(/\/dashboards\/(\d+)/)![1]);
  }

  await settled(page);
  // Each is drawn, and has its figures as a table for who can't see it.
  for (const { name, mark } of [...computed, ...drawn]) {
    await expect(tile(page, name).locator(mark).first()).toBeAttached();
    expect(await tile(page, name).locator('table').first().locator('tbody tr').count(), name).toBeGreaterThan(1);
  }
  await flat(page);
  await shot(page, '21-every-chart');

  // A dot opens the case behind it, a cell of the heat map its cases, a day of the calendar that day's.
  const behind = page.getByRole('dialog').filter({ has: page.locator('.rp-drill') });
  await tile(page, 'Time to solve').locator('.dot.far').first().click();
  await expect(behind.locator('.rp-dfig')).toContainText('1 case');
  await expect(behind.locator('.rp-recs tbody tr')).toHaveCount(1);
  await behind.getByRole('button', { name: 'Close' }).click();
  const cell = tile(page, 'Cases by person and priority').locator('.heat td:not(.sum) button').first(), n = (await cell.innerText()).trim();
  await cell.click();
  await expect(behind.locator('.rp-dfig')).toContainText(`${n} case`);
  await behind.getByRole('button', { name: 'Close' }).click();
  if (phone()) {
    await tile(page, 'Next close by owner').scrollIntoViewIfNeeded();
    await expect(tile(page, 'Next close by owner').locator('.road-v .now')).toBeVisible();
    await shot(page, '21-road');
  } else {
    await expect(tile(page, 'Note').locator('strong')).toHaveText('Monday');
    await expect(tile(page, 'My records').locator('.gd-list tr').first()).toBeVisible();
    await expect(tile(page, 'Activity').locator('.gd-stream li').first()).toBeVisible();

    // Shared with Sam, who may open it and not change it, and finds it in his list.
    await page.getByRole('button', { name: 'Share', exact: true }).click();
    await page.getByRole('button', { name: 'Share with someone' }).click();
    await page.getByLabel('Find a person or a team').fill('sam');
    await page.getByLabel('Find a person or a team').press('Enter');
    await expect(page.getByRole('group', { name: 'Shared with' })).toContainText('Sam Idowu');
    await shot(page, '21-shared', false);
    await page.keyboard.press('Escape');
    await page.getByRole('button', { name: `Star ${board}` }).click();
    await expect(page.getByRole('button', { name: `Star ${board}` })).toHaveAttribute('aria-pressed', 'true');

    // On a wall, the shell gone, until Escape.
    await page.getByRole('button', { name: 'Copy, full screen and more' }).click();
    await page.getByRole('menuitem', { name: 'Full screen' }).click();
    await expect(page.locator('.db-wall').getByRole('heading', { name: board })).toBeVisible();
    await shot(page, '21-wall', false);
    await page.getByRole('button', { name: 'Leave full screen' }).click();
    await expect(page.locator('.db-wall')).toHaveCount(0);

    await as(context, 2);
    await page.goto('/dashboards');
    await page.getByRole('button', { name: /^Dashboard:/ }).click();
    await page.getByRole('menuitem', { name: board }).click();
    await settled(page);
    await expect(page.getByRole('button', { name: 'Edit', exact: true })).toHaveCount(0);
    // His report and hers are apart: a report she kept to herself is not on it for him.
    await expect(tile(page, 'Cases by person and priority')).toHaveCount(0);
    await as(context, 0);
  }
  await page.request.delete(`/api/dashboards/${id}`);
  for (const r of reports) await page.request.delete(`/api/reports/${r}`);
});
