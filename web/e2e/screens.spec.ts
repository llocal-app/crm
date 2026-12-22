import { expect, test } from '@playwright/test';

// Create, edit, list and board at a phone's width, then the launcher and the bin.
test.describe.configure({ mode: 'serial' });
const last = `Quill${Date.now() % 100000}`;

test('create: what is missing is said under its field, then a contact with a lookup', { tag: '@phone' }, async ({ page }) => {
  await page.goto('/o/opportunity');
  await page.getByRole('main').getByRole('button', { name: 'New', exact: true }).click();
  const form = page.getByRole('dialog');
  await form.getByRole('button', { name: 'Save', exact: true }).click();
  await expect(form.getByText('Add the opportunity name.')).toBeVisible();
  await expect(form.getByText('2 to fix')).toBeVisible();
  await form.getByRole('button', { name: 'Close' }).click();

  await page.goto('/o/contact');
  await page.getByRole('main').getByRole('button', { name: 'New', exact: true }).click();
  await form.getByRole('textbox', { name: 'First name' }).fill('Ada');
  await form.getByRole('textbox', { name: 'Last name' }).fill(last);
  await form.getByRole('combobox', { name: 'Account' }).pressSequentially('bright');
  await page.getByRole('option', { name: /Brightwater Hotel Group/ }).click();
  await form.getByRole('button', { name: 'Save', exact: true }).click();
  await expect(form).toBeHidden();
  await page.goto(`/o/contact?scope=all&f=[]&q=${last}`);
  await expect(page.getByRole('link', { name: new RegExp(`Ada ${last}`) })).toBeVisible();
});

test('edit it, in the form and where a field stands', { tag: '@phone' }, async ({ page }) => {
  await page.goto(`/o/contact?scope=all&f=[]&q=${last}`);
  await page.getByRole('link', { name: new RegExp(`Ada ${last}`) }).click();
  await expect(page.getByRole('heading', { name: `Ada ${last}` })).toBeVisible();
  await page.getByRole('button', { name: /^More:/ }).click();
  await page.getByRole('menuitem', { name: 'Edit' }).click();
  const form = page.getByRole('dialog');
  await form.getByRole('textbox', { name: 'Title' }).fill('Head of Kitchens');
  await form.getByRole('button', { name: 'Save', exact: true }).click();
  await expect(form).toBeHidden();
  await expect(page.locator('.hd-sub')).toContainText('Head of Kitchens');
  await page.getByRole('link', { name: /^Details/ }).click();
  await page.getByRole('button', { name: 'Mobile' }).click();
  await page.getByRole('textbox', { name: 'Mobile' }).fill('(303) 555-0100');
  await page.getByRole('textbox', { name: 'Mobile' }).press('Enter');
  await expect(page.getByText('(303) 555-0100')).toBeVisible();
  await page.reload();
  await page.getByRole('link', { name: /^Details/ }).click();
  await expect(page.getByText('(303) 555-0100')).toBeVisible();
});

test('a list: views, ticking rows, and more rows as it scrolls', { tag: '@phone' }, async ({ page }) => {
  await page.goto('/o/opportunity');
  await page.getByRole('link', { name: 'All', exact: true }).click();
  const rows = page.locator('.plist li');
  await expect(rows).toHaveCount(50);
  await rows.last().scrollIntoViewIfNeeded();
  await expect.poll(() => rows.count()).toBeGreaterThan(50);
  await page.getByRole('link', { name: 'Mine', exact: true }).click();
  await expect(page.getByRole('link', { name: /Walk-in cooler replacement/ })).toBeVisible();
  await page.evaluate(() => scrollTo(0, 0));
  await rows.nth(0).getByRole('checkbox').check();
  await rows.nth(1).getByRole('checkbox').check();
  await expect(page.getByRole('toolbar', { name: '2 selected' })).toBeVisible();
  await page.getByRole('button', { name: 'Clear the selection' }).click();
  await expect(page.getByRole('toolbar')).toBeHidden();
  const horizontal = await page.evaluate(() => document.documentElement.scrollWidth > document.documentElement.clientWidth);
  expect(horizontal).toBe(false);
});

test('the board: a move a rule refuses is put back', { tag: '@phone' }, async ({ page }) => {
  await page.goto('/o/opportunity');
  await page.getByRole('link', { name: 'Mine', exact: true }).click();
  await page.getByRole('button', { name: 'As a board' }).click();
  const lacking = page.locator('.bcol:is([aria-label="Prospecting"], [aria-label="Qualification"], [aria-label="Proposal"]) .kc3', { has: page.locator('.nonext') }).first();
  const from = (await lacking.locator('xpath=ancestor::section[1]').getAttribute('aria-label'))!;
  const name = await lacking.locator('a.n').innerText();
  await page.getByRole('button', { name: `Move ${name}` }).click();
  await page.getByRole('menuitem', { name: 'Negotiation' }).click();
  await expect(page.getByText('Negotiation can’t start without a next step.')).toBeVisible();
  await page.getByRole('button', { name: 'Put it back' }).click();
  await expect(page.getByRole('region', { name: from }).getByText(name)).toBeVisible();
});

test('search goes anywhere, by the names other systems use too', { tag: '@phone' }, async ({ page }) => {
  await page.goto('/');
  await page.getByRole('button', { name: 'Search', exact: true }).click();
  const field = page.getByRole('combobox', { name: /Search everything/ });
  await field.fill('users');
  await expect(page.getByRole('option', { name: /People at llocal/ })).toBeVisible();
  await field.fill('validation');
  await expect(page.getByRole('option', { name: /Rules/ })).toBeVisible();
  await field.fill('recycle');
  await page.getByRole('option', { name: /Recycle Bin/ }).first().click();
  await expect(page).toHaveURL(/\/bin$/);
  await page.getByRole('button', { name: 'Search', exact: true }).click();
  await field.fill('Brightwater');
  await page.getByRole('option', { name: /Brightwater Hotel Group/ }).click();
  await expect(page.getByRole('heading', { name: 'Brightwater Hotel Group' })).toBeVisible();
});

test('the Recycle Bin: what is deleted waits there, and comes back', { tag: '@phone' }, async ({ page }) => {
  await page.goto(`/o/contact?scope=all&f=[]&q=${last}`);
  await page.getByRole('link', { name: new RegExp(`Ada ${last}`) }).click();
  await page.getByRole('button', { name: /^More:/ }).click();
  await page.getByRole('menuitem', { name: 'Delete' }).click();
  await page.getByRole('dialog').getByRole('button', { name: 'Delete' }).click();
  await expect(page).toHaveURL(/\/o\/contact$/);
  await page.getByRole('button', { name: 'More', exact: true }).click();
  await page.getByRole('menuitem', { name: 'Recycle Bin' }).click();
  await page.getByRole('button', { name: `Restore Ada ${last}` }).click();
  await expect(page.getByRole('button', { name: `Restore Ada ${last}` })).toBeHidden();
  await page.goto(`/o/contact?scope=all&f=[]&q=${last}`);
  await expect(page.getByRole('link', { name: new RegExp(`Ada ${last}`) })).toBeVisible();
  for (const c of (await (await page.request.get(`/api/records/contact?scope=all&limit=5&q=${last}`)).json()).records) await page.request.delete(`/api/records/contact/${c.id}`);
});
