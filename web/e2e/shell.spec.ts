import { expect, test } from '@playwright/test';
import { frozen, shot } from './kit';

// The browser reads the time from the CRM’s clock: one now on every screen.
frozen();

test('Sales: the everyday tabs, and More with the rest, by what fits', async ({ page }) => {
  await page.goto('/');
  const bar = page.locator('.top-b');
  const shown = async () => bar.locator('a.otab:not(.over)').allInnerTexts();
  // The company's own objects' tabs, made by other tests, come after Dashboards.
  expect((await shown()).slice(0, 8)).toEqual(['Home', 'Leads', 'Accounts', 'Contacts', 'Opportunities', 'Tasks', 'Reports', 'Dashboards']);
  await bar.getByRole('button', { name: 'More' }).click();
  const menu = page.getByRole('menu').filter({ has: page.getByRole('menuitem', { name: 'Recycle Bin' }) }).first();
  await expect(menu.getByRole('menuitem', { name: 'Campaigns' })).toBeVisible();
  await expect(menu.getByRole('menuitem', { name: 'Products' })).toBeVisible();
  await page.keyboard.press('Escape');

  // Setup's tabs are its five main pages; the rest, and what does not fit, are under More.
  await page.setViewportSize({ width: 700, height: 900 });
  await page.goto('/setup');
  // The bar is Setup's before what spills over is read: until then it may still be the last app's.
  await expect(bar.locator('a.otab', { hasText: 'Object Manager' })).toBeAttached();
  const over = (await bar.locator('a.otab.over').allTextContents()).map(t => t.trim());
  await bar.getByRole('button', { name: 'More' }).click();
  for (const t of [...over, 'Storage', 'Audit trail']) await expect(page.getByRole('menuitem', { name: t, exact: true })).toBeVisible();
  const right = await bar.locator('.more-w').boundingBox();
  expect(right!.x + right!.width).toBeLessThanOrEqual(700);
  await page.goto('/');
});

test('the launcher: its key, an old system’s word, arrows, Enter and Escape', async ({ page }) => {
  await page.goto('/o/account');
  await expect(page.getByRole('link', { name: 'All', exact: true })).toBeVisible();
  await page.keyboard.press('ControlOrMeta+k');
  const field = page.getByRole('combobox', { name: /Search everything/ });
  await expect(field).toBeFocused();
  // One ring, the pill's: the field inside it draws none of its own.
  await expect(field).toHaveCSS('box-shadow', 'none');
  await field.pressSequentially('Validation Rules');
  const rules = page.getByRole('option', { name: /Rules/ }).first();
  await expect(rules).toContainText('Validation Rules');
  await expect(rules).toHaveAttribute('aria-selected', 'true');
  await shot(page, '07c-search-words', false);
  await field.fill('');
  // One search: typed a letter at a time, the rows of an earlier answer show first, and the last answer puts the choice back on its top row.
  await field.fill('bright');
  await expect(page.getByRole('option', { name: /Brightwater/ }).first()).toBeVisible();
  await shot(page, '07b-search-launcher', false);
  await page.keyboard.press('ArrowDown');
  await expect(page.getByRole('option').nth(1)).toHaveAttribute('aria-selected', 'true');
  await page.keyboard.press('ArrowUp');
  await page.keyboard.press('Escape');
  await expect(page.getByRole('listbox')).toBeHidden();
  await page.keyboard.press('ControlOrMeta+k');
  await field.pressSequentially('Brightwater Hotel');
  await expect(page.getByRole('option', { name: /Brightwater Hotel Group/ })).toBeVisible();
  await page.keyboard.press('ArrowDown');
  await page.keyboard.press('ArrowUp');
  await page.getByRole('option', { name: /Brightwater Hotel Group/ }).hover();
  await page.keyboard.press('Enter');
  await expect(page.getByRole('heading', { level: 1, name: 'Brightwater Hotel Group' })).toBeVisible();

  // It does what is typed too: what the record's page offers, and a new record from anywhere.
  await page.keyboard.press('ControlOrMeta+k');
  await field.pressSequentially('call');
  await expect(page.getByRole('option', { name: /^Log a call Brightwater/ })).toHaveAttribute('aria-selected', 'true');
  await shot(page, '07d-search-commands', false);
  await page.keyboard.press('Enter');
  await expect(page.locator('app-composer form')).toBeVisible();
  await page.keyboard.press('ControlOrMeta+k');
  await field.pressSequentially('new lead');
  await page.keyboard.press('Enter');
  await expect(page.getByRole('dialog').getByRole('heading', { name: 'New lead' })).toBeVisible();
});

test('the filter sheet, search and an account on a phone', { tag: '@phone' }, async ({ page }) => {
  await page.goto('/o/opportunity?as=list');
  await page.getByRole('link', { name: 'Mine', exact: true }).click();
  await page.goto(page.url() + '&f=' + encodeURIComponent(JSON.stringify([{ field: 'is_closed', op: '=', value: false }, { field: 'amount', op: '>=', value: 2000000 }])));
  await page.getByRole('button', { name: /^Filters/ }).click();
  // The two filters added; Mine is said by its view, not again as a chip.
  await expect(page.locator('.fsheet .chip')).toHaveCount(2);
  await shot(page, '02-list-filter');
  await page.keyboard.press('Escape');
  await page.goto('/search?q=brightwater');
  await expect(page.locator('.tophit')).toBeVisible();
  await expect(page.locator('.s-q')).toHaveText(/^\d+ results for “brightwater”$/);
  await expect(page.locator('.s-main section .hit', { hasText: 'Brightwater Hotel Group' }).filter({ has: page.locator('b', { hasText: /^Brightwater Hotel Group$/ }) })).toHaveCount(0);
  await expect(page.locator('.s-main .hit b', { hasText: 'Combi oven shows E-34 after cleaning' })).toBeVisible();
  await expect(page.locator('.s-main')).not.toContainText(/\d{4}-\d\d-\d\dT/);
  await shot(page, '07-search');
});

test('every glyph is drawn: the shell’s from the first load, every other with the screen that draws it', async ({ page }) => {
  for (const path of ['/', '/o/lead', '/o/case', '/setup/flows']) {
    await page.goto(path);
    await expect(page.locator('main app-i').filter({ visible: true }).first()).toBeVisible();
    await page.waitForLoadState('networkidle');
    const bare = await page.locator('app-i').evaluateAll(glyphs => glyphs.filter(g => getComputedStyle(g).maskImage === 'none').map(g => g.className));
    expect(bare, path).toEqual([]);
  }
});
