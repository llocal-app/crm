import { expect, Locator, Page, test } from '@playwright/test';
import { frozen, shot, unique } from './kit';

// The browser reads the time from the CRM’s clock: one now on every screen.
frozen();

// The board: a card dragged, a drag a stage refuses, a card moved by keys, and on a phone by
// its sheet.

const card = (page: Page, name: string) => page.locator('.kc3', { has: page.getByRole('link', { name, exact: true }) });
const column = (page: Page, stage: string) => page.getByRole('region', { name: stage, exact: true });

const head = (page: Page, stage: string) => column(page, stage).locator('.bcol-n');

const stages = ['Prospecting', 'Qualification', 'Proposal', 'Negotiation'];

/**
 * A deal of the test's own, with a next step, in the first stage, and the stage after it: the
 * company's deals keep the way they came, so a funnel of how far deals got never counts a test's move.
 */
const own: number[] = [];
const reached = async (page: Page) =>
  (await page.request.get(`/api/reports/run?definition=${encodeURIComponent(JSON.stringify({ object: 'opportunity', rows: [{ field: 'stage_id' }], chart: 'funnel' }))}`).then(r => r.json())).rows.map((r: { count: number }) => r.count);
async function movable(page: Page) {
  const name = unique('Ice bin swap');
  const made = await page.request.post('/api/records/opportunity', { data: { values: { name, stage_id: 1, amount: 420000, close_date: new Date(Date.now() + 86_400_000).toISOString().slice(0, 10), next_step: 'Measure the alcove' } } }).then(r => r.json());
  own.push(made.id);
  await page.reload();
  await expect(column(page, stages[0]).getByRole('link', { name, exact: true })).toBeAttached();
  return { name, from: stages[0], to: stages[1] };
}
test.afterEach(async ({ request }) => {
  for (const id of own.splice(0)) await request.delete(`/api/records/opportunity/${id}`);
});

async function board(page: Page) {
  await page.goto('/o/opportunity?as=board');
  await page.getByRole('link', { name: 'Mine', exact: true }).click();
  await expect(page.getByRole('link', { name: 'Mine', exact: true })).toHaveAttribute('aria-current', 'true');
  await page.waitForLoadState('networkidle');
  await expect(page.locator('.kc3').first()).toBeVisible();
}

/** A card held over a stage's column, or over a strip. */
async function drag(page: Page, name: string, stage: string | Locator) {
  const from = await card(page, name).boundingBox();
  await page.mouse.move(from!.x + 20, from!.y + from!.height - 12);
  await page.mouse.down();
  const to = await (typeof stage === 'string' ? column(page, stage) : stage).boundingBox();
  // Held over the column's cards, clear of the heads that count it.
  const y = Math.min(to!.y + 300, to!.y + to!.height - 16);
  await page.mouse.move(to!.x + to!.width / 2, y - 20, { steps: 8 });
  await page.mouse.move(to!.x + to!.width / 2, y, { steps: 4 });
}

test('a card dragged to the next stage moves, and stays moved', async ({ page }) => {
  await board(page);
  const before = await reached(page);
  const { name, from, to } = await movable(page);
  const count = async (stage: string) => parseInt(await head(page, stage).locator('.meta').innerText(), 10);
  const [left, joined] = [await count(from), await count(to)];
  await drag(page, name, to);
  await expect(page.locator('.kc3.drag')).toBeVisible();
  await expect(page.locator('.slot')).toBeVisible();
  // A head counts the cards its column would hold: one fewer where the card was lifted from, one more under it.
  expect(await count(from)).toBe(left - 1);
  expect(await count(to)).toBe(joined + 1);
  expect(await column(page, from).locator('.kc3').count()).toBe(Math.min(left - 1, 20));
  await shot(page, '03-board-drag', false, true);
  await page.mouse.up();
  await expect(column(page, to).getByRole('link', { name, exact: true })).toBeVisible();
  await page.reload();
  const moved = column(page, to).getByRole('link', { name, exact: true });
  await expect(moved).toBeVisible();
  // Gone again, it leaves no trace in how far the company's deals got.
  await page.request.delete(`/api/records/opportunity/${own.pop()}`);
  expect(await reached(page)).toEqual(before);
});

test('what a stage needs, supplied in the form, saves with the move in one go: the card stands where it was dropped', async ({ page }) => {
  await board(page);
  const name = unique('Hood swap');
  own.push((await (await page.request.post('/api/records/opportunity', { data: { values: { name, stage_id: 1, amount: 980000, close_date: new Date(Date.now() + 30 * 86_400_000).toISOString().slice(0, 10) } } })).json()).id);
  await page.reload();
  await expect(column(page, 'Prospecting').locator('.kc3', { has: page.getByRole('link', { name, exact: true }) }).locator('.nonext')).toBeVisible();
  await drag(page, name, 'Negotiation');
  await page.mouse.up();
  const need = page.getByRole('alertdialog', { name: /needs/ });
  await expect(need).toContainText('can’t start without a next step');
  await need.getByRole('button', { name: 'Add the next step' }).click();
  // The form asks for the need, and says where the deal goes.
  const form = page.getByRole('dialog', { name: 'Edit opportunity' });
  await expect(form.locator('.field')).toHaveCount(2);
  await expect(form.getByRole('combobox', { name: 'Stage' }).locator('option:checked')).toHaveText('Negotiation');
  await shot(page, '03-board-needs-form');
  const changes: unknown[] = [];
  page.on('request', r => { if (r.method() === 'PATCH' && r.url().endsWith(`/api/records/opportunity/${own[0]}`)) changes.push(r.postDataJSON().values); });
  await form.getByRole('textbox', { name: 'Next step' }).fill('Send the hood drawings');
  await form.getByRole('button', { name: 'Save' }).click();
  await expect(form).toBeHidden();
  await expect(column(page, 'Negotiation').locator('.landed')).toHaveCount(0);
  await expect(column(page, 'Negotiation').getByRole('link', { name, exact: true })).toBeVisible();
  await expect(column(page, 'Prospecting').getByRole('link', { name, exact: true })).toHaveCount(0);
  expect(changes).toEqual([{ next_step: 'Send the hood drawings', stage_id: 5 }]);
  await page.reload();
  await expect(column(page, 'Negotiation').getByRole('link', { name, exact: true })).toBeVisible();
  const saved = await (await page.request.get(`/api/records/opportunity/${own[0]}?fields=stage_id,next_step,probability,forecast_category`)).json();
  expect([saved['stage_id.name'], saved.next_step, saved.probability, saved.forecast_category]).toEqual(['Negotiation', 'Send the hood drawings', 80, 'commit']);
});

test('on a phone: one column and the edge of the next, a strip of stages, and Move to in a sheet', { tag: '@phone' }, async ({ page }) => {
  await board(page);
  await shot(page, '03-board');
  const strip = page.getByRole('navigation', { name: 'Stage' });
  const { name, from, to } = await movable(page);
  await strip.getByRole('button', { name: new RegExp(from) }).click();
  await column(page, from).locator('.kc3', { has: page.getByRole('link', { name, exact: true }) }).getByRole('button', { name: `Move ${name}` }).click();
  await expect(page.getByRole('menuitem', { name: to })).toBeVisible();
  await shot(page, '03-board-move');
  await page.getByRole('menuitem', { name: to }).click();
  await expect(column(page, to).getByRole('link', { name, exact: true })).toBeAttached();
  const wide = await page.evaluate(() => document.documentElement.scrollWidth > document.documentElement.clientWidth);
  expect(wide).toBe(false);
  // Put back, so the demo's board is as it was for the pictures after this one.
  const moved = (await (await page.request.get(`/api/records/opportunity?scope=all&q=${encodeURIComponent(name)}&fields=name&limit=5`)).json()).records.find((r: { name: string }) => r.name === name);
  expect((await (await page.request.post(`/api/records/opportunity/${moved.id}/move`, { data: { stage: from } })).json()).moved).toBe(true);
});
