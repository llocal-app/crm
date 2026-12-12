import { expect, test } from '@playwright/test';
import { frozen, clear, hold, phone, shot, unique } from './kit';

// The browser reads the time from the CRM’s clock: one now on every screen.
frozen();

// Every screen and state, opened as a person would, and photographed when SHOTS is set.

test('home, and its More', async ({ page }) => {
  await page.goto('/');
  // Run as the seed says, the person signed in is the demo's own: their day is full.
  await expect(page.locator('.h3-hero h1')).toHaveText('Call Dana Reyes about the delivery date');
  await expect(page.locator(phone() ? '.h3-kpi' : '.h3-pipe .pl').first()).toBeVisible();
  if (phone()) {
    await page.getByRole('navigation', { name: 'Sales' }).last().getByRole('button', { name: 'More' }).click();
  } else {
    await page.locator('.top-b').getByRole('button', { name: 'More' }).click();
  }
  // Each place has a glyph of its own; only the company's own objects share theirs, as every custom object does.
  const menu = page.locator('.cpop:popover-open');
  await expect(menu.getByRole('menuitem', { name: 'Recycle Bin' })).toBeVisible();
  const glyphs = (await menu.locator('[role=menuitem] crm-i').evaluateAll(all => all.map(i => i.className))).filter(c => !c.includes('i-table'));
  expect(new Set(glyphs).size).toBe(glyphs.length);
  await expect(menu.getByRole('menuitem', { name: 'Forecast' }).locator('crm-i')).not.toHaveClass(/i-chart\b/);
  await clear(page, page.locator('.top-b').getByRole('button', { name: 'More' }));
  await shot(page, '01-home-more', false);
  if (phone()) {
    // Scrolled to its end, the sheet's last row stands whole above its foot.
    await menu.evaluate(el => el.scrollTo({ top: el.scrollHeight }));
    const [sheet, bin] = [await menu.boundingBox(), await menu.getByRole('menuitem', { name: 'Recycle Bin' }).boundingBox()];
    expect(bin!.y + bin!.height).toBeLessThanOrEqual(sheet!.y + sheet!.height);
    await shot(page, '01-home-more-end', false);
  }
});

test('the loading states hold the shape of what is coming', async ({ page }) => {
  let release = await hold(page, /\/api\/records\//);
  await page.goto('/');
  await expect(page.locator('.h3-hero[role=status]')).toBeVisible();
  await shot(page, '01-home-loading', false);
  await release();

  await page.goto('/o/opportunity?view=&as=list');
  release = await hold(page, /\/api\/records\/opportunity\?/);
  await page.goto('/o/opportunity?as=list');
  await expect(page.locator('.skel-t[role=status]')).toBeVisible();
  await shot(page, '02-list-loading', false);
  await release();

  release = await hold(page, /\/api\/records\/opportunity\?/);
  await page.goto('/o/opportunity?as=board');
  await expect(page.locator('.brd[role=status]')).toBeVisible();
  await shot(page, '03-board-loading', false);
  await release();
  await page.goto('/o/opportunity?as=list');

  release = await hold(page, /\/api\/records\/opportunity\/\d+/);
  await page.goto('/o/opportunity');
  await page.locator(phone() ? '.plist a' : '.dt .c-name a').first().click().catch(() => undefined);
  await expect(page.locator('.skel-hd[role=status]')).toBeVisible();
  await shot(page, '04-record-loading', false);
  // A phone's path, waiting, is a rounded bar in its card, never a square-cut one.
  if (phone()) expect(await page.locator('.skel.pathbone').evaluate(el => getComputedStyle(el, '::before').borderRadius)).not.toBe('0px');
  await release();
});

test('a new contact', async ({ page }) => {
  await page.goto('/o/contact');
  await page.getByRole('main').getByRole('button', { name: 'New', exact: true }).click();
  const form = page.getByRole('dialog', { name: 'New contact' });
  await expect(form).toBeVisible();
  // A person needs a name or an email, either: said once, in the head, beside the dashed circle their face
  // will fill, and never as a row of asterisks on the fields.
  await expect(form.locator('.req')).toHaveCount(1);
  await expect(form.locator('.dialog-who .meta')).toHaveText('*A name or an email');
  await expect(form.locator('.dialog-head .av.none')).toBeVisible();
  await expect(form.locator('.field .req')).toHaveCount(0);
  // Nothing written yet, nothing is filled: Save is the act that works once something is.
  const save = form.getByRole('button', { name: 'Save', exact: true });
  await expect(save).not.toHaveClass(/primary/);
  await page.waitForTimeout(300);
  await shot(page, '06-new-contact', false);
  // Saved with neither, nothing is made, and the form says so where the name goes.
  await form.getByRole('button', { name: 'Save', exact: true }).click();
  await expect(form.getByRole('alert')).toHaveText('Add a name or an email.');
  await expect(form).toBeVisible();
  // An email alone is enough: the head draws who it is so far.
  const address = `rosa@${unique('vidalcatering')}.example`;
  await form.getByRole('textbox', { name: 'Email' }).fill(address);
  await expect(form.locator('.dialog-who .meta')).toHaveText(address);
  await expect(form.locator('.dialog-head .av')).not.toHaveClass(/none/);
  await expect(form.getByRole('alert')).toHaveCount(0);
  await form.getByRole('textbox', { name: 'First name' }).fill('Rosa');
  await form.getByRole('textbox', { name: 'Last name' }).fill('Vidal');
  await expect(form.locator('.dialog-who .meta')).toHaveText('Rosa Vidal');
  await expect(form.locator('.dialog-head .av')).toHaveText('RV');
  await expect(save).toHaveClass(/primary/);
  await shot(page, '06-new-contact-named', false);
  await form.getByRole('button', { name: 'Save', exact: true }).click();
  await expect(form).toBeHidden();
  const made = (await (await page.request.get(`/api/records/contact?scope=all&limit=5&q=${encodeURIComponent(address)}`)).json()).records;
  expect(made).toHaveLength(1);
  for (const r of made) await page.request.delete(`/api/records/contact/${r.id}`);
});

test('the Recycle Bin gives back what was deleted', async ({ page }) => {
  const made = await page.request.post('/api/records/account', { data: { values: { name: 'Gone Grill' } } }).then(r => r.json());
  await page.request.delete(`/api/records/account/${made.id}`);
  await page.goto('/bin');
  // Newest first: the one just deleted.
  await page.getByRole('button', { name: `Restore ${made.name}` }).first().click();
  await expect(page.getByText(`Restored “${made.name}”`)).toBeVisible();
  await page.goto(`/o/account/${made.id}`);
  await expect(page.getByRole('heading', { level: 1, name: made.name })).toBeVisible();
  await page.request.delete(`/api/records/account/${made.id}`);
});

test('a list, the board and search results', async ({ page }) => {
  await page.goto('/o/opportunity?as=list');
  await page.getByRole('link', { name: 'Mine', exact: true }).click();
  await expect(page.locator(phone() ? '.plist li' : '.dt tbody tr').first()).toBeVisible();
  // The lit Mine says whose they are: no Owner Me chip says it again.
  await expect(page.getByRole('link', { name: 'Mine', exact: true })).toHaveAttribute('aria-current', 'true');
  await expect(page.getByRole('button', { name: 'Remove the filter Owner Me' })).toHaveCount(0);
  expect(await page.locator(phone() ? '.plist li' : '.dt tbody tr').count()).toBeGreaterThan(10);
  // A phone row's second line is its stage mark and one thing.
  if (phone()) expect(Math.max(...(await page.locator('.plist .l2 .nx').evaluateAll(all => all.map(n => n.children.length))))).toBeLessThanOrEqual(1);
  await shot(page, '02-list');
  // A phone keeps every act of the list's bar: the views past the row scroll into reach, Open only and
  // the export are in the filters' sheet, and the rows have no columns to arrange.
  if (phone()) {
    const views = page.getByRole('navigation', { name: 'Views' });
    expect(await views.evaluate(v => getComputedStyle(v).overflowX === 'auto' && v.scrollWidth > v.clientWidth)).toBe(true);
    await views.locator('.vmore').scrollIntoViewIfNeeded();
    await expect(views.locator('.vmore')).toBeInViewport();
    await page.getByRole('button', { name: 'Filter', exact: true }).click();
    const sheet = page.getByRole('dialog', { name: 'Filters' });
    await expect(sheet.getByRole('button', { name: 'Open only' })).toBeVisible();
    await expect(sheet.getByRole('button', { name: /^Export \d+ opportunities to CSV$/ })).toBeVisible();
    await shot(page, '02-list-sheet');
    await sheet.getByRole('button', { name: 'Done' }).click();
  }
  await page.goto('/o/opportunity?as=board');
  await expect(page.locator('.kc3').first()).toBeVisible();
  if (!phone()) await shot(page, '03-board');
  await page.goto('/o/opportunity?as=list');
  await page.goto('/search?q=brightwater');
  await expect(page.locator('.tophit')).toBeVisible();
  // The account leading carries its sums, each behind its tile; every group offers All; an event's day is said once.
  await expect(page.locator('.tophit .th-s')).toHaveText(/\$[\d,]+ open\d+ open cases?/);
  await expect(page.locator('.tophit .th-s crm-tile')).toHaveCount(2);
  const groups = page.locator('.s-main section .s-h:has(crm-tile)');
  await expect(groups.first()).toBeVisible();
  for (const h of await groups.all()) await expect(h.locator('.s-all')).toHaveText(/^All \d+$/);
  const event = page.locator('.s-main .hit', { hasText: 'Kitchen walk with the chef' });
  expect(await event.evaluate(h => h.querySelector('.m')!.textContent!.includes(h.querySelector('.h-d')!.textContent!.trim()))).toBe(false);
  // What is still open comes before what is closed, the most pressing first: no open case waits behind All.
  const cases = page.locator('.s-main section', { has: page.getByRole('heading', { name: 'Cases', exact: true }) });
  const said = await cases.locator('.hit .h-e').allInnerTexts();
  const shut = said.findIndex(w => /Solved|Closed/.test(w));
  if (shut >= 0) expect(said.slice(shut).every(w => /Solved|Closed/.test(w))).toBe(true);
  await expect(cases.locator('.hit').first()).not.toContainText(/Solved|Closed/);
  await shot(page, '07-search');
});
