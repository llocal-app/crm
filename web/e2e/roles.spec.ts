import { BrowserContext, expect, Page, test } from '@playwright/test';
import { readFileSync } from 'node:fs';
import { frozen, phone, shot } from './kit';

// The browser reads the time from the CRM’s clock: one now on every screen.
frozen();

// The CRM as each role sees it, in the world of several people (people.json, switched by
// llocal-dev's cookie): what a role may not do is not drawn, and what it may not see is absent.

const people = ['Maya Okafor', 'Tom Lindqvist', 'Sam Idowu', 'Luis Ortega', 'Priya Shah'];
const as = (context: BrowserContext, name: string) =>
  context.addCookies([{ name: 'llocal_dev_as', value: String(people.indexOf(name)), url: test.info().project.use.baseURL! }]);
const rows = (page: Page) => page.locator(phone() ? '.plist li' : '.dt tbody tr');

test('a Viewer sees no pencil, no New, no ticks or bulk acts and no Delete anywhere', async ({ page, context }) => {
  await as(context, 'Priya Shah');
  await page.goto('/o/account?as=list');
  await expect(rows(page).first()).toBeVisible();
  await expect(page.getByRole('button', { name: 'New', exact: true })).toHaveCount(0);
  await expect(page.locator('button.pen')).toHaveCount(0);
  if (!phone()) {
    // A quiet account says so on a computer, as on a phone.
    await expect(page.locator('.dt td.c-name .qt').first()).toContainText('quiet');
  }
  // No account in the list is a name with nothing beside it.
  const bare = encodeURIComponent(JSON.stringify(['type', 'industry', 'phone'].map(field => ({ field, op: 'blank' }))));
  expect((await (await page.request.get(`/api/records/account?scope=all&limit=200&fields=name&filter=${bare}`)).json()).records.map((r: { name: string }) => r.name)).toEqual([]);
  await shot(page, '02-list-viewer');
  // Nothing can be done with many at once: no row is ticked, and no bar rises.
  await expect(rows(page).first().getByRole('checkbox')).toHaveCount(0);

  await page.locator(phone() ? '.plist a' : '.dt a.name').first().click();
  await expect(page.getByRole('heading', { level: 1 })).toBeVisible();
  if (phone()) await page.getByRole('link', { name: /^Details/ }).click();
  await expect(page.getByRole('button', { name: 'Edit', exact: true })).toHaveCount(0);
  await expect(page.locator('button.pen, button.addb')).toHaveCount(0);
  await page.getByRole('button', { name: /^More:/ }).click();
  await expect(page.getByRole('menuitem', { name: 'Delete' })).toHaveCount(0);
  await expect(page.getByRole('menuitem', { name: 'Clone' })).toHaveCount(0);
  await page.keyboard.press('Escape');

  await page.goto('/o/opportunity?as=board');
  await expect(page.locator('.kmove')).toHaveCount(0);
  await page.goto('/bin');
  await expect(page.getByRole('button', { name: /^Restore/ })).toHaveCount(0);
});

test('a Sales rep has no Cases: not in the bar, More or the launcher, and not at its address', async ({ page, context }) => {
  await as(context, 'Sam Idowu');
  await page.goto('/');
  await expect(page.locator('.h3-hero h1')).toBeVisible();
  await shot(page, '01-home-rep');
  // Many deals: a stage's blocks stop at a dozen, and end before its total.
  for (const row of phone() ? [] : await page.locator('.h3-pipe .pl').all()) {
    expect(await row.locator('.trk i').count()).toBeLessThanOrEqual(12);
    // A block is a length and nothing else: no word or number is written inside one, however many deals it stands for;
    // how many deals a stage holds is the quiet number beside its name, the same for one deal as for fifty.
    expect((await row.locator('.trk i').allInnerTexts()).join('').trim()).toBe('');
    // A block that stands for many deals has their count beside it, outside it.
    if (await row.locator('.trk i.rest').count()) await expect(row.locator('.trk .pl-more')).toHaveText(/^\+\d+$/);
    await expect(row.locator('.pl-n > span').last()).toHaveText(/^\d+$/);
    const track = (await row.locator('.trk').boundingBox())!, total = (await row.locator(':scope > b').boundingBox())!;
    expect(track.x + track.width).toBeLessThanOrEqual(total.x);
  }
  if (phone()) {
    await expect(page.locator('.dock > a')).not.toContainText(['Cases']);
    await page.locator('.dock').getByRole('button', { name: 'More' }).click();
  } else {
    await expect(page.locator('.top-b a.otab')).not.toContainText(['Cases']);
    await page.locator('.top-b').getByRole('button', { name: 'More' }).click();
  }
  await expect(page.getByRole('menuitem', { name: 'Recycle Bin' }).last()).toBeVisible();
  await expect(page.getByRole('menuitem', { name: 'Cases' })).toHaveCount(0);
  await shot(page, '01-home-more-rep', false);
  await page.keyboard.press('Escape');
  await page.getByRole('button', { name: /^App:/ }).click();
  await expect(page.getByRole('menuitem', { name: 'Setup' })).toHaveCount(0);
  await page.keyboard.press('Escape');

  if (phone()) await page.getByRole('button', { name: 'Search', exact: true }).click();
  const field = page.getByRole('combobox', { name: /Search everything/ });
  await field.click();
  await field.pressSequentially('cases');
  await expect(page.getByText('Nothing called “cases”.')).toBeVisible();
  await page.keyboard.press('Escape');
  await page.goto('/o/case');
  await expect(page.locator('app-state', { hasText: 'There’s no such list' })).toBeVisible();
});

test('a field hidden from Support is absent from its columns, picker, record, form, filters and export', async ({ page, context }) => {
  await as(context, 'Luis Ortega');
  await page.goto('/o/account?as=list');
  await expect(rows(page).first()).toBeVisible();
  if (!phone()) {
    await expect(page.locator('.dt thead')).not.toContainText('Phone');
    // The head, being arranged, offers every field that could be a column: not this one.
    await page.getByRole('button', { name: 'Columns' }).click();
    await page.locator('.dt thead').getByRole('button', { name: 'Add a column' }).click();
    await expect(page.getByRole('menuitem').first()).toBeVisible();
    expect(await page.getByRole('menuitem').allInnerTexts()).not.toContain('Phone');
    await page.keyboard.press('Escape');
    await page.getByRole('button', { name: 'Columns' }).click();
    const [file] = await Promise.all([page.waitForEvent('download'), page.getByRole('button', { name: /^Export .*to CSV$/ }).click()]);
    expect(readFileSync((await file.path())!, 'utf8').split('\r\n')[0]).not.toContain('Phone');
  }
  await page.getByRole('button', { name: 'Add a filter' }).click();
  await expect(page.getByRole('listbox').last()).toBeVisible();
  await expect(page.getByRole('option', { name: 'Phone', exact: true })).toHaveCount(0);
  await page.keyboard.press('Escape');

  await page.locator(phone() ? '.plist a' : '.dt a.name').first().click();
  await expect(page.getByRole('heading', { level: 1 })).toBeVisible();
  if (phone()) await page.getByRole('link', { name: /^Details/ }).click();
  expect(await page.locator('.rc, .hd').allInnerTexts()).not.toContainEqual(expect.stringMatching(/Phone(?! Inquiry)/));
  // The account's own number is nowhere, as a link either; its people's numbers are theirs to show.
  const maya = await page.context().browser()!.newContext({ baseURL: test.info().project.use.baseURL });
  const own = (await (await maya.request.get(page.url().replace('/o/', '/api/records/') + '?fields=phone')).json()).phone as string;
  await maya.close();
  expect(own).toBeTruthy();
  await expect(page.locator(`a[href="tel:${own}"]`)).toHaveCount(0);
  const rec = await page.request.get(page.url().replace('/o/', '/api/records/')).then(r => r.json());
  expect(rec.phone).toBeUndefined();

  // Support may change an account, not make one: the edit form has no Phone either.
  await expect(page.getByRole('main').getByRole('button', { name: 'New', exact: true })).toHaveCount(0);
  if (phone()) {
    await page.getByRole('button', { name: /^More:/ }).click();
    await page.getByRole('menuitem', { name: 'Edit' }).click();
  } else {
    await page.getByRole('button', { name: 'Edit', exact: true }).click();
  }
  const form = page.getByRole('dialog', { name: 'Edit account' });
  await form.locator('.morefields').click();
  await expect(form.getByLabel('Phone', { exact: true })).toHaveCount(0);
  await form.getByRole('button', { name: 'Close' }).click();
});

test('a private record another rep owns is gone or not yours', async ({ page, context }) => {
  const theirs = await page.request.get('/api/records/opportunity?scope=mine&limit=1&fields=name').then(r => r.json());
  await as(context, 'Sam Idowu');
  await page.goto(`/o/opportunity/${theirs.records[0].id}`);
  await expect(page.getByRole('heading', { name: 'There’s no such opportunity' })).toBeVisible();
  await expect(page.getByRole('link', { name: 'All opportunities' })).toBeVisible();
});
