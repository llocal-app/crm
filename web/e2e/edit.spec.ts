import { expect, Page, Request, test } from '@playwright/test';
import { phone } from './kit';

// Changing a cell where it stands: nothing is sent while typing; Enter, a pick or leaving the
// cell sends the value once; Escape puts it back. The cell opens on a double-click, the pencil
// or Enter, with what it holds chosen so typing replaces it.

test.use({ locale: 'en-US' });

// A deal of the test's own, so the demo's records keep only their own history.
const deal = 'Ice machine lease';
let made: number | undefined;
test.afterEach(async ({ request }) => {
  if (made) await request.delete(`/api/records/opportunity/${made}`);
  made = undefined;
});

async function row(page: Page) {
  made = (await page.request.post('/api/records/opportunity', { data: { values: { name: deal, stage_id: 4, close_date: '2027-02-12', amount: 640000, next_step: 'Send the lease terms' } } }).then(r => r.json())).id;
  await page.goto(`/o/opportunity?scope=all&f=[]&q=${encodeURIComponent(deal)}&cols=name,account_id,close_date,next_step,owner_id`);
  const row = page.locator('.dt tbody tr', { hasText: deal });
  await expect(row).toBeVisible();
  return row;
}

function patches(page: Page) {
  const sent: any[] = [];
  page.on('request', (r: Request) => r.method() === 'PATCH' && r.url().includes('/api/records/opportunity/') && sent.push(r.postDataJSON().values));
  return sent;
}

test('a day typed into a cell, a key at a time, is sent once, as typed', async ({ page }) => {
  test.skip(phone(), 'A phone has rows, not cells');
  const r = await row(page);
  const cell = r.locator('td[data-f="close_date"]');
  const id = await cell.getAttribute('data-id');
  const was = (await page.request.get(`/api/records/opportunity/${id}?fields=close_date`).then(x => x.json())).close_date;
  const sent = patches(page);
  try {
    await cell.dblclick();
    const day = cell.locator('crm-day input[type=text]');
    await expect(day).toBeFocused();
    await page.keyboard.type('12/28/2026', { delay: 40 });
    await page.waitForTimeout(400);
    expect(sent).toEqual([]);
    await page.keyboard.press('Enter');
    await expect.poll(() => sent.length).toBe(1);
    expect(sent[0]).toEqual({ close_date: '2026-12-28' });
    await expect(cell).toContainText('Dec 28');

    // Escape puts it back, and sends nothing.
    await cell.dblclick();
    await page.keyboard.type('01/15/2027', { delay: 20 });
    await page.keyboard.press('Escape');
    await expect(cell.locator('input')).toHaveCount(0);
    await expect(cell).toContainText('Dec 28');
    await page.waitForTimeout(300);
    expect(sent).toHaveLength(1);
  } finally {
    await page.request.patch(`/api/records/opportunity/${id}`, { data: { values: { close_date: was }, was: { close_date: '2026-12-28' } } });
  }
});

test('text typed into a cell replaces what it held, and is sent on leaving it', async ({ page }) => {
  test.skip(phone(), 'A phone has rows, not cells');
  const r = await row(page);
  const cell = r.locator('td[data-f="next_step"]');
  const id = await cell.getAttribute('data-id');
  const was = (await page.request.get(`/api/records/opportunity/${id}?fields=next_step`).then(x => x.json())).next_step;
  const sent = patches(page);
  try {
    await cell.focus();
    await page.keyboard.press('Enter');
    const box = cell.locator('input');
    await expect(box).toBeFocused();
    await page.keyboard.type('Confirm the install window', { delay: 10 });
    expect(sent).toEqual([]);
    await r.locator('td[data-f="account_id"]').click({ position: { x: 4, y: 4 } });
    await expect.poll(() => sent.length).toBe(1);
    expect(sent[0]).toEqual({ next_step: 'Confirm the install window' });
  } finally {
    await page.request.patch(`/api/records/opportunity/${id}`, { data: { values: { next_step: was }, was: { next_step: 'Confirm the install window' } } });
  }
});

test('an owner column shows the face and the name, and the owner picker lists everyone', async ({ page }) => {
  test.skip(phone(), 'A phone has rows, not cells');
  const r = await row(page);
  const cell = r.locator('td[data-f="owner_id"]');
  await expect(cell).toContainText('Maya Okafor');
  await expect(cell.getByRole('img', { name: 'Maya Okafor' })).toBeVisible();
  await cell.dblclick();
  await expect(page.getByRole('option')).toHaveText([/^Ana Brandt/, 'Hannah Cole', 'Kai Wen', 'Luis Ortega', 'Maya Okafor', 'Priya Shah', 'Sam Idowu', 'Tom Lindqvist']);
  await page.keyboard.press('Escape');
  await page.keyboard.press('Escape');
  await expect(cell.locator('input')).toHaveCount(0);
});

test('Owner added as a column shows, in Mine too', async ({ page }) => {
  test.skip(phone(), 'A phone has rows, not columns');
  await page.goto('/o/opportunity?as=list');
  await page.getByRole('link', { name: 'Mine', exact: true }).click();
  await expect(page.locator('.dt thead')).not.toContainText('Owner');
  await page.getByRole('button', { name: 'Columns' }).click();
  await page.locator('.dt thead').getByRole('button', { name: 'Add a column' }).click();
  await page.getByRole('menuitem', { name: 'Owner', exact: true }).click();
  await expect(page.locator('.dt thead').getByRole('button', { name: 'Owner', exact: true })).toBeVisible();
  await expect(page.locator('.dt tbody tr').first()).toContainText('Maya Okafor');
});
