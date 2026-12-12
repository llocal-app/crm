import { APIRequestContext, Browser, BrowserContext, Page, expect, test } from '@playwright/test';
import { frozen, phone, shot } from './kit';

// A customer raises a second problem on an open case, and the agent splits it off from the
// message's own menu: a sheet asks the new case's subject (filled from the message), which of
// the customer's later messages go with it, whose it is and how pressing; the case then keeps
// a line where each message stood, and the new one begins with where it came from. Undo in the
// toast puts it all back. Cases a test makes are one more of the demo's customers', taken away
// when it ends.

frozen();

const base = () => test.info().project.use.baseURL!;
const LUIS = 3;
const as = (context: BrowserContext, who: number) => context.addCookies([{ name: 'llocal_dev_as', value: String(who), url: base() }]);
const said = (page: Page) => page.getByRole('log', { name: 'Conversation' });
const ICE = 'Also, the ice machine in the bar is leaking onto the floor.', PUDDLE = 'The puddle by the ice machine is bigger this morning.';
let admin: APIRequestContext;
const own: number[] = [];
test.afterEach(async () => {
  for (const id of own.splice(0)) await admin.delete(`/api/records/case/${id}`);
});

/** Priya's case about the steamer, taken by phone, with Tier 1 and answered; and what she wrote after on her page: the ice machine, twice. */
async function steamer(browser: Browser) {
  admin = (await browser.newContext({ baseURL: base() })).request;
  const tier1 = (await admin.get('/api/records/team?fields=name&limit=50').then(r => r.json())).records.find((t: any) => t.name === 'Tier 1').id;
  const priya = (await admin.get(`/api/records/contact?q=${encodeURIComponent('Priya Nair')}&fields=name,account_id&limit=20`).then(r => r.json())).records.find((c: any) => c.name === 'Priya Nair');
  const kase = await admin.post('/api/records/case', { data: { values: { subject: 'Steamer will not build pressure', contact_id: priya.id, account_id: priya.account_id, origin: 'Phone',
    description: 'The steamer on the banquet line runs but never gets up to pressure.', owner_id: LUIS + 1, owner_team_id: tier1 } } }).then(r => r.json());
  own.push(kase.id);
  expect((await admin.post(`/api/cases/${kase.id}/reply`, { data: { body: 'A technician comes Thursday morning.' } })).ok()).toBe(true);
  const page = new URL((await admin.get(`/api/cases/${kase.id}/customer-links`).then(r => r.json())).request).pathname;
  for (const body of [ICE, PUDDLE]) expect((await admin.post(page, { form: { body }, maxRedirects: 0 })).status()).toBe(303);
  return { kase, tier1 };
}

/** The sheet, opened from the menu of Priya's first message about the ice machine. */
async function sheet(page: Page) {
  const ice = said(page).locator('.cs-m.theirs', { hasText: ICE });
  await ice.getByRole('button', { name: 'More: Split into a new case' }).click();
  await page.getByRole('menuitem', { name: 'Split into a new case' }).click();
  return page.getByRole('dialog', { name: 'Split into a new case' });
}

test('a second problem on a case is split into a case of its own, which begins where it came from', async ({ page, context, browser }) => {
  const { kase, tier1 } = await steamer(browser);
  await as(context, LUIS);
  await page.goto(`/o/case/${kase.id}`);
  // Each of the customer's messages has its menu; what the case was taken with by phone is no message to take.
  const ice = said(page).locator('.cs-m.theirs', { hasText: ICE });
  await expect(said(page).locator('.cs-m.theirs').getByRole('button', { name: 'More: Split into a new case' })).toHaveCount(2);
  await ice.getByRole('button', { name: 'More: Split into a new case' }).click();
  const item = page.getByRole('menuitem', { name: 'Split into a new case' });
  await expect(item).toBeVisible();
  // On a computer the menu stands beside the message, never over it.
  if (!phone()) {
    const m = (await page.locator('.cpop:popover-open').boundingBox())!, b = (await ice.boundingBox())!;
    expect(m.x >= b.x + b.width || m.x + m.width <= b.x || m.y >= b.y + b.height || m.y + m.height <= b.y).toBe(true);
  }
  await shot(page, 'split-menu');
  await item.click();

  // The sheet: the subject from the message, that message ticked and the later one offered, the case's team with nobody yet, its priority.
  const dialog = page.getByRole('dialog', { name: 'Split into a new case' });
  await expect(dialog.getByRole('textbox', { name: 'Subject' })).toHaveValue(ICE);
  const takes = dialog.getByRole('checkbox');
  await expect(takes).toHaveCount(2);
  await expect(takes.nth(0)).toBeChecked();
  await expect(takes.nth(1)).not.toBeChecked();
  await expect(dialog.getByRole('combobox', { name: 'Team' })).toHaveValue(String(tier1));
  await expect(dialog.getByRole('combobox', { name: 'Person' }).locator('option:checked')).toHaveText('Anyone in Tier 1');
  await expect(dialog.getByRole('radio', { name: 'Normal' })).toBeChecked();
  await dialog.getByText(PUDDLE).click();
  await expect(takes.nth(1)).toBeChecked();
  await dialog.getByRole('textbox', { name: 'Subject' }).fill('Ice machine leaking in the bar');
  await dialog.getByRole('radiogroup', { name: 'Priority' }).locator('label', { hasText: 'High' }).click();
  await expect(dialog.getByRole('radio', { name: 'High' })).toBeChecked();
  await shot(page, 'split-sheet');
  await dialog.getByRole('button', { name: 'Split', exact: true }).click();
  await expect(dialog).toHaveCount(0);

  // The case keeps what the customer said as it was taken and a line where each moved message stood, and says it was split, by whom.
  const toast = page.locator('.toast', { hasText: /^Split into #\d+/ });
  await expect(toast.getByRole('button', { name: 'Undo' })).toBeVisible();
  const number = (await toast.textContent())!.match(/#(\d+)/)![1];
  await expect(said(page)).toContainText('never gets up to pressure');
  await expect(said(page).locator('.cs-m.theirs')).toHaveCount(1);
  const lines = said(page).locator('.cs-ev', { hasText: `Moved to #${number}` });
  await expect(lines).toHaveCount(2);
  await expect(said(page).locator('.cs-ev', { hasText: `Split into #${number} by you` })).toBeVisible();
  // What she waited on an answer to went with it: here, nobody waits.
  await expect(page.locator('.cs-wait')).toHaveCount(0);
  await shot(page, 'split-after');

  // The line opens the new case: it begins with where it came from, holds what moved, and is with Tier 1, nobody on it yet, High.
  await lines.first().getByRole('link', { name: `#${number}` }).click();
  await expect(page.locator('.cs-t h1')).toHaveText('Ice machine leaking in the bar');
  own.push(+page.url().split('/').pop()!.split('?')[0]);
  await expect(said(page).locator('.cs-ev').first()).toContainText(`Split from #${Number(kase.number)} by you`);
  await expect(said(page).locator('.cs-m.theirs')).toHaveCount(2);
  await expect(said(page).locator('.cs-m.theirs').first()).toContainText(ICE);
  await expect(page.locator('.cs-sub .cs-own')).toContainText('Tier 1');
  await expect(page.locator('.cs-sub')).toContainText('High');
  // Priya waits on it, since she wrote the first of what it took.
  await expect(page.locator('.cs-wait')).toBeVisible();
  await shot(page, 'split-new');
  // And it leads back.
  await said(page).locator('.cs-ev').first().getByRole('link', { name: `#${Number(kase.number)}` }).click();
  await expect(page.locator('.cs-t h1')).toHaveText('Steamer will not build pressure');
});

test('Undo in the toast puts every message back and the new case is gone', async ({ page, context, browser }) => {
  const { kase } = await steamer(browser);
  await as(context, LUIS);
  await page.goto(`/o/case/${kase.id}`);
  const dialog = await sheet(page);
  await dialog.getByText(PUDDLE).click();
  await dialog.getByRole('button', { name: 'Split', exact: true }).click();
  const toast = page.locator('.toast', { hasText: /^Split into #\d+/ });
  await expect(said(page).locator('.cs-ev', { hasText: 'Moved to' })).toHaveCount(2);
  const number = Number((await toast.textContent())!.match(/#(\d+)/)![1]);
  const made = (await admin.get(`/api/records/case?fields=number&filter=${encodeURIComponent(`split_from_id = ${kase.id}`)}`).then(r => r.json())).records[0];
  expect(Number(made.number)).toBe(number);
  await toast.getByRole('button', { name: 'Undo' }).click();
  await expect(said(page).locator('.cs-ev', { hasText: 'Moved to' })).toHaveCount(0);
  await expect(said(page).locator('.cs-m.theirs')).toHaveCount(3);
  await expect(said(page).locator('.cs-ev', { hasText: 'Split into' })).toHaveCount(0);
  await expect(page.locator('.cs-wait')).toBeVisible();
  await shot(page, 'split-undone');
  expect((await admin.get(`/api/records/case/${made.id}`)).status()).toBe(404);
});
