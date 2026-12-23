import { expect, Page, test } from '@playwright/test';
import { clear, frozen, shot, unique } from './kit';

// The browser reads the time from the CRM’s clock: one now on every screen.
frozen();

// A list: export, the columns, saving a view, the bar that rises with ticked rows and
// everything on it, the failed and empty states, and New from every object's list.

const rows = (page: Page) => page.locator('.dt tbody tr');
const tick = (page: Page, n: number) => rows(page).nth(n).getByRole('checkbox').check();
const bar = (page: Page) => page.getByRole('toolbar');

test('saving a changed view: as a new one for only me, then updating it, then for everyone', async ({ page }) => {
  const name = 'Amount $50,000 or more';
  await page.goto('/o/opportunity');
  await page.getByRole('link', { name: 'All', exact: true }).click();
  await page.goto(page.url() + '&f=' + encodeURIComponent(JSON.stringify([{ field: 'amount', op: '>=', value: 5000000 }])));
  await page.getByRole('button', { name: 'Save as new' }).click();
  const form = page.getByRole('form', { name: 'Save this view' });
  await expect(form.getByLabel('Name')).toHaveValue(name);
  await expect(form.getByRole('group', { name: 'Shared with' })).toContainText('Only me');
  await clear(page, page.getByRole('button', { name: 'Save as new' }));
  // It hangs from its button over the table, which keeps its width and every column whole.
  await expect(page.locator('.cpop.side')).toHaveCount(0);
  expect(await page.locator('.sheet:has(>table.dt)').evaluate(s => s.scrollWidth <= s.clientWidth + 1 && Math.round(s.getBoundingClientRect().right) === Math.round(document.querySelector('.filterbar')!.getBoundingClientRect().right))).toBe(true);
  await shot(page, '02-list-save', false);
  await expect(page.locator('.savepop').getByRole('heading', { name: 'Save this view' })).toBeVisible();
  await form.getByRole('button', { name: 'Save', exact: true }).click();
  await expect(page.getByText(`Saved the view “${name}”`)).toBeVisible();
  await expect(page.getByRole('link', { name, exact: true }).or(page.getByRole('menuitem', { name, exact: true }))).toHaveCount(1);
  await expect(page.getByRole('button', { name: 'Save as new' })).toBeHidden();

  await page.goto(page.url().replace(/&?f=[^&]*/, '') + '&f=' + encodeURIComponent(JSON.stringify([{ field: 'amount', op: '>=', value: 8000000 }])));
  await expect(page.getByRole('button', { name: 'Save as new' })).toBeVisible();
  await page.getByRole('button', { name: 'Save', exact: true }).click();
  await expect(page.getByText(`Updated “${name}”`)).toBeVisible();
  await expect(page.locator('.chip', { hasText: '$80,000 or more' }).first()).toBeAttached();

  await page.goto(page.url() + '&scope=mine');
  await page.getByRole('button', { name: 'Save as new' }).click();
  await form.getByLabel('Name').fill(name + ', everyone’s');
  await form.getByRole('button', { name: 'Share with someone' }).click();
  await form.getByRole('button', { name: 'Everyone', exact: true }).click();
  await form.getByRole('button', { name: 'Save', exact: true }).click();
  await expect(page.getByText(`Saved the view “${name}, everyone’s”`)).toBeVisible();
  const views = await page.request.get('/api/catalog').then(r => r.json());
  const saved = views.objects.find((o: any) => o.name === 'opportunity').views.filter((v: any) => v.name.startsWith(name));
  expect(saved.map((v: any) => [v.name, (v.shared ?? []).map((s: any) => s.with)])).toEqual(expect.arrayContaining([[name, []], [name + ', everyone’s', ['everyone']]]));
  for (const v of saved) await page.request.delete(`/api/views/${v.id}`);
});

test('rows stay under the hand that changes them', async ({ page }) => {
  const name = unique('Held'), row = (n: string) => rows(page).filter({ hasText: `${name} ${n}` });
  for (const n of ['A', 'B', 'C']) expect((await page.request.post('/api/records/account', { data: { values: { name: `${name} ${n}`, industry: 'Hospitality' } } })).ok()).toBe(true);
  await page.goto(`/o/account?scope=all&q=${name}&cols=name,phone&s=name&f=${encodeURIComponent(JSON.stringify([{ field: 'phone', op: 'blank' }]))}`);
  await expect(page.locator('.dt tfoot')).toContainText('3 accounts');
  const stood = await row('B').boundingBox();
  await row('A').locator('td[data-f=phone]').dblclick();
  await expect(row('A').locator('.cell-edit input')).toBeFocused();
  await page.keyboard.type('+15550100');
  await page.keyboard.press('Enter');
  await expect(page.locator('.dt tfoot')).toContainText('2 accounts');
  await expect(row('A')).toContainText('555');
  expect(await row('B').boundingBox()).toEqual(stood);
  await page.mouse.move(0, 0);
  await expect(row('A')).toHaveCount(0);
});

test('the bulk bar: owner, a field, a campaign and delete, undone', async ({ page }) => {
  await page.goto('/o/lead?scope=all&f=[]');
  await tick(page, 0);
  await tick(page, 1);
  await shot(page, '02-list-bulk', false);
  const top = rows(page).nth(0).locator('a.name'), first = await top.innerText();
  // Owner.
  await bar(page).getByRole('button', { name: 'Owner' }).click();
  await page.getByRole('combobox', { name: 'Owner' }).pressSequentially('Tom');
  await page.getByRole('option', { name: /Tom Lindqvist/ }).click();
  await page.getByRole('button', { name: 'Change 2' }).click();
  await expect(page.getByText('Changed 2 leads').last()).toBeVisible();
  await expect(bar(page)).toBeHidden();

  // A field.
  await tick(page, 0);
  await tick(page, 1);
  await bar(page).getByRole('button', { name: 'Edit' }).click();
  await page.getByRole('option', { name: 'Rating' }).click();
  await page.getByRole('combobox', { name: 'Rating' }).selectOption('Hot');
  await page.getByRole('button', { name: 'Change 2' }).click();
  await expect(page.getByText('Changed 2 leads').last()).toBeVisible();

  // A campaign.
  await tick(page, 0);
  await tick(page, 1);
  await bar(page).getByRole('button', { name: 'Campaign' }).click();
  const campaign = 'Spring tasting';
  await page.getByRole('combobox', { name: 'Add to campaign' }).pressSequentially(campaign);
  await page.getByRole('option', { name: `New campaign “${campaign}”` }).click();
  await page.getByRole('dialog').getByRole('button', { name: 'Save', exact: true }).click();
  await expect(page.getByText(`Added 2 to ${campaign}`)).toBeVisible();
  await expect(bar(page)).toBeHidden();
  const made = await page.request.get(`/api/records/campaign?scope=all&q=${encodeURIComponent(campaign)}&fields=name`).then(r => r.json());
  for (const c of made.records) await page.request.delete(`/api/records/campaign/${c.id}`);

  // Delete, then Undo.
  await tick(page, 0);
  await bar(page).getByRole('button', { name: 'Delete' }).click();
  await page.getByRole('dialog').getByRole('button', { name: 'Delete 1' }).click();
  await expect(page.getByText('Deleted 1 lead')).toBeVisible();
  await expect(top).not.toHaveText(first);
  await page.getByRole('button', { name: 'Undo' }).click();
  await expect(top).toHaveText(first);
});
