import { expect, Page, test } from '@playwright/test';
import { frozen, phone, shot } from './kit';

// The browser reads the time from the CRM’s clock: one now on every screen.
frozen();

// The shell: the tabs and More, the launcher on its key, keys in menus, focus that is always
// seen, and search on a phone.

/** Tabbing through a screen: each stop shows that it has focus. */
async function focusShows(page: Page, stops: number) {
  for (let i = 0; i < stops; i++) {
    await page.keyboard.press('Tab');
    const seen = await page.evaluate(() => {
      const el = document.activeElement as HTMLElement;
      if (!el || el === document.body) return 'nothing';
      const s = getComputedStyle(el);
      // The search field's focus is the ring of the pill around it.
      return s.outlineStyle !== 'none' && s.outlineWidth !== '0px' ? '' : s.boxShadow !== 'none' || el.closest('.gsearch:focus-within') ? '' : el.outerHTML.slice(0, 120);
    });
    expect(seen, `stop ${i + 1}`).toBe('');
  }
}

test('Sales: the everyday tabs, and More with the rest, by what fits', async ({ page }) => {
  test.skip(phone(), 'A phone has its own bar');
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

test('Service: Home, Cases, Knowledge, Contacts, Accounts, Reports and Dashboards, then More', async ({ page }) => {
  await page.goto('/');
  await page.getByRole('button', { name: /^App:/ }).click();
  await page.getByRole('menuitem', { name: 'Service' }).click();
  if (phone()) {
    await expect(page.locator('.dock > a')).toHaveText(['Home', 'Cases', 'Knowledge', 'Contacts']);
  } else {
    await expect(page.locator('.top-b a.otab:not(.over)')).toHaveText(['Home', 'Cases', 'Knowledge', 'Contacts', 'Accounts', 'Reports', 'Dashboards']);
  }
  await page.getByRole('button', { name: /^App:/ }).click();
  await page.getByRole('menuitem', { name: 'Sales' }).click();
});

test('a case opened from Sales is shown in Service, the app with a tab for it; an account stays where it is', async ({ page }) => {
  await page.goto('/');
  await expect(page.getByRole('button', { name: 'App: Sales' })).toBeVisible();
  const kase = (await page.request.get('/api/records/case?scope=all&limit=1&fields=subject').then(r => r.json())).records[0];
  await page.goto(`/o/case/${kase.id}`);
  await expect(page.getByRole('heading', { level: 1 })).toBeVisible();
  await expect(page.getByRole('button', { name: 'App: Service' })).toBeVisible();
  const account = (await page.request.get('/api/records/account?scope=all&limit=1&fields=name').then(r => r.json())).records[0];
  await page.goto(`/o/account/${account.id}`);
  await expect(page.getByRole('heading', { level: 1 })).toBeVisible();
  await expect(page.getByRole('button', { name: 'App: Service' })).toBeVisible();
  await page.getByRole('button', { name: /^App:/ }).click();
  await page.getByRole('menuitem', { name: 'Sales' }).click();
  await expect(page.getByRole('button', { name: 'App: Sales' })).toBeVisible();
});

test('the launcher: its key, an old system’s word, arrows, Enter and Escape', async ({ page }) => {
  await page.goto('/o/account');
  await expect(page.getByRole('link', { name: 'All', exact: true })).toBeVisible();
  if (phone()) {
    await page.getByRole('button', { name: 'Search', exact: true }).click();
  } else {
    await page.keyboard.press('ControlOrMeta+k');
  }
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
  if (!phone()) {
    await page.keyboard.press('ControlOrMeta+k');
    await field.pressSequentially('Brightwater Hotel');
    await expect(page.getByRole('option', { name: /Brightwater Hotel Group/ })).toBeVisible();
    await page.keyboard.press('ArrowDown');
    await page.keyboard.press('ArrowUp');
    await page.getByRole('option', { name: /Brightwater Hotel Group/ }).hover();
    await page.keyboard.press('Enter');
    await expect(page.getByRole('heading', { level: 1, name: 'Brightwater Hotel Group' })).toBeVisible();
  }
});

test('People at llocal goes to the host’s own address for people', async ({ page }) => {
  await page.goto('/');
  if (phone()) await page.getByRole('button', { name: 'Search', exact: true }).click();
  const field = page.getByRole('combobox', { name: /Search everything/ });
  await field.click();
  await field.pressSequentially('users');
  await expect(page.getByRole('option', { name: /People at llocal/ })).toHaveAttribute('href', '/_llocal/app?tab=people');
});

test('menus: arrows walk the items, Escape closes and gives focus back', async ({ page }) => {
  await page.goto('/o/opportunity');
  const you = page.getByRole('button', { name: 'Maya Okafor' });
  await page.getByRole('button', { name: 'New', exact: true }).first().click();
  const items = page.getByRole('menu').filter({ has: page.getByRole('menuitem', { name: /Lead/ }) }).getByRole('menuitem');
  await expect(items.first()).toBeFocused();
  await page.keyboard.press('ArrowDown');
  await expect(items.nth(1)).toBeFocused();
  await page.keyboard.press('ArrowUp');
  await page.keyboard.press('ArrowUp');
  await expect(items.last()).toBeFocused();
  await page.keyboard.press('Escape');
  await expect(page.getByRole('button', { name: 'New', exact: true }).first()).toBeFocused();
  await you.click();
  await expect(page.getByRole('menuitem', { name: 'My mailbox' })).toBeFocused();
  await page.keyboard.press('ArrowDown');
  // Which app calls is a computer's to choose: a phone's arrows pass it by.
  if (!phone()) {
    await expect(page.getByRole('menuitem', { name: 'Call with' })).toBeFocused();
    await page.keyboard.press('ArrowDown');
  }
  await expect(page.getByRole('menuitem', { name: 'Sign out' })).toBeFocused();
  await page.keyboard.press('Escape');
  await expect(you).toBeFocused();
});

test('focus is always seen: home, a list, a board, a record, search and the bin', async ({ page }) => {
  test.skip(phone(), 'A phone is touched, not tabbed');
  for (const url of ['/', '/o/opportunity?as=list', '/o/opportunity?as=board', '/search?q=brightwater', '/bin']) {
    await page.goto(url);
    await page.waitForLoadState('networkidle');
    await focusShows(page, 14);
  }
  await page.goto('/o/opportunity?as=list');
  await page.locator('.dt a.name').first().click();
  await expect(page.getByRole('heading', { level: 1 })).toBeVisible();
  await focusShows(page, 14);
});

test('the filter sheet, search and an account on a phone', async ({ page }) => {
  test.skip(!phone(), 'Drawn for a phone');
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

test('the search dim covers the whole window on a short page', async ({ page }) => {
  test.skip(phone(), 'a phone’s search is a page of its own');
  await page.goto('/bin');
  await expect(page.getByRole('heading', { name: 'Recycle Bin' })).toBeVisible();
  await page.getByRole('combobox', { name: /Search everything/ }).click();
  await page.getByRole('combobox', { name: /Search everything/ }).fill('bright');
  const dim = await page.locator('.lscrim').boundingBox();
  const view = page.viewportSize()!;
  expect(dim).toEqual({ x: 0, y: 0, width: view.width, height: view.height });
});

test('a page opens at its top, not where the last page was left', async ({ page }) => {
  await page.goto('/o/account?scope=all&f=[]');
  const rows = page.locator(phone() ? '.plist li a' : '.dt tbody tr a.name');
  await expect(rows.first()).toBeVisible();
  await page.evaluate(() => scrollTo(0, 1200));
  await expect.poll(() => page.evaluate(() => scrollY)).toBeGreaterThan(0);
  await rows.nth(20).click();
  await expect(page).toHaveURL(/\/o\/account\/\d+/);
  await expect.poll(() => page.evaluate(() => scrollY)).toBe(0);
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
