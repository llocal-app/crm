import { expect, Page, test } from '@playwright/test';
import { readFileSync } from 'node:fs';
import { frozen, clear, phone, shot } from './kit';

// The browser reads the time from the CRM’s clock: one now on every screen.
frozen();

// A list: export, the columns, saving a view, the bar that rises with ticked rows and
// everything on it, the failed and empty states, and New from every object's list.

const rows = (page: Page) => page.locator(phone() ? '.plist li' : '.dt tbody tr');
const tick = (page: Page, n: number) => rows(page).nth(n).getByRole('checkbox').check();
const bar = (page: Page) => page.getByRole('toolbar');

test('CSV export is the whole view, the columns shown, as a spreadsheet reads them', async ({ page }) => {
  test.skip(phone(), 'Export is on a computer');
  await page.goto('/o/opportunity?scope=all&f=[]');
  await expect(rows(page).first()).toBeVisible();
  const [file] = await Promise.all([page.waitForEvent('download'), page.getByRole('button', { name: /^Export .*to CSV$/ }).click()]);
  expect(file.suggestedFilename()).toMatch(/^Opportunities - .+\.csv$/);
  const lines = readFileSync((await file.path())!, 'utf8').replace(/^﻿/, '').trim().split('\r\n');
  const total = await page.locator('.dt tfoot td').nth(1).innerText();
  expect(lines[0]).toContain('"Opportunity name"');
  expect(lines.length - 1).toBe(Number(total.replace(/\D/g, '')));
  expect(lines[1]).not.toMatch(/\$|null|undefined/);
  await expect(page.getByText(`Exported ${(lines.length - 1).toLocaleString("en-US")} opportunities`)).toBeVisible();
});

test('the table’s head is where its columns are arranged: what it shows is what is ticked', async ({ page }) => {
  test.skip(phone(), 'A phone shows two-line rows, not columns');
  await page.goto('/o/opportunity');
  await page.getByRole('link', { name: 'All', exact: true }).click();
  const head = page.locator('.dt thead'), sheet = page.locator('.sheet:has(>table.dt)'), columns = page.getByRole('button', { name: 'Columns' });
  const wide = (await sheet.boundingBox())!.width, was = await head.locator('.th-b').allInnerTexts();
  await columns.click();
  await expect(columns).toHaveAttribute('aria-pressed', 'true');
  // Nothing opens beside the table or over it: the table keeps its width, and every column but the name has its cross.
  await expect(page.locator('.cpop:popover-open')).toHaveCount(0);
  expect((await sheet.boundingBox())!.width).toBe(wide);
  await expect(head.locator('.th-x')).toHaveCount(was.length - 1);
  await expect(head.getByRole('button', { name: 'Hide opportunity name' })).toHaveCount(0);
  // A cross takes a column off where it stands; the plus at the head's end offers exactly the fields that are not
  // columns, and one picked stands whole in the table at once.
  await head.getByRole('button', { name: 'Hide owner' }).click();
  const kept = was.filter(c => c !== 'Owner');
  await expect(head.locator('.th-b')).toHaveText(kept);
  const add = head.getByRole('button', { name: 'Add a column' });
  await add.click();
  const offered = await page.getByRole('menuitem').allInnerTexts();
  expect(offered.filter(f => kept.includes(f))).toEqual([]);
  expect(offered).toContain('Owner');
  await clear(page, add);
  // Photographed as the head is changed: a way out of every column, and the ones that could come in.
  await shot(page, '02-list-columns', false);
  await page.getByRole('menuitem', { name: 'Probability' }).click();
  await expect(head.locator('.th-b')).toHaveText([...kept, 'Probability']);
  const whole = await sheet.evaluate(s => { const a = s.getBoundingClientRect(); return [...s.querySelectorAll('thead th')].every(th => th.getBoundingClientRect().left >= a.left - 1 && th.getBoundingClientRect().right <= a.right + 1); });
  expect(whole, 'every column the head names stands whole in the table').toBe(true);
  await expect(page.getByRole('button', { name: 'Save as new' })).toBeVisible();
  // More columns than the window holds: the table scrolls sideways under its ticks and names, which stay, the column
  // just added is in view, and where more of it waits the edge fades.
  for (const more of ['Owner', 'Next step', 'Created']) {
    await add.click();
    await page.getByRole('menuitem', { name: more, exact: true }).click();
  }
  await expect(sheet).toHaveClass(/\bwide\b/);
  await expect(head.getByRole('button', { name: 'Created', exact: true })).toBeInViewport({ ratio: 1 });
  expect(await sheet.evaluate(s => { const a = s.getBoundingClientRect(), n = s.querySelector('td.c-name')!.getBoundingClientRect(); return n.left >= a.left && n.right <= a.right; })).toBe(true);
  await sheet.evaluate(s => (s.scrollLeft = 0));
  await expect(sheet).toHaveClass(/\brest\b/);
  for (const off of ['created', 'next step', 'owner', 'probability']) await head.getByRole('button', { name: `Hide ${off}` }).click();
  await add.click();
  await page.getByRole('menuitem', { name: 'Owner', exact: true }).click();
  await expect(head.locator('.th-b')).toHaveText([...kept, 'Owner']);
  await columns.click();
  await expect(head.locator('.th-x')).toHaveCount(0);
});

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
  if (!phone()) {
    await expect(page.locator('.cpop.side')).toHaveCount(0);
    expect(await page.locator('.sheet:has(>table.dt)').evaluate(s => s.scrollWidth <= s.clientWidth + 1 && Math.round(s.getBoundingClientRect().right) === Math.round(document.querySelector('.filterbar')!.getBoundingClientRect().right))).toBe(true);
  }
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

test('a change made while the list is scrolled far keeps every row scrolled to', async ({ page }) => {
  // Seven pages scrolled into view one after another, then read again: slow on a busy machine.
  test.setTimeout(60_000);
  await page.goto('/o/lead?scope=all&f=[]');
  await expect(rows(page).first()).toBeVisible();
  await expect.poll(async () => {
    await page.evaluate(() => scrollTo(0, document.body.scrollHeight));
    return rows(page).count();
  }, { intervals: [100], timeout: 30_000 }).toBeGreaterThan(300);
  const had = await rows(page).count();
  // The fewest rows on the screen from here on, as the change is read again.
  await page.evaluate(sel => {
    const w = window as unknown as { fewest: number };
    w.fewest = document.querySelectorAll(sel).length;
    new MutationObserver(() => (w.fewest = Math.min(w.fewest, document.querySelectorAll(sel).length))).observe(document.body, { childList: true, subtree: true });
  }, phone() ? '.plist li' : '.dt tbody tr');
  const lead = (await (await page.request.get('/api/records/lead?scope=all&limit=1&fields=description')).json()).records[0];
  const change = (to: string | null, was: string | null) => page.request.patch(`/api/records/lead/${lead.id}`, { data: { values: { description: to }, was: { description: was } } });
  const read = page.waitForResponse(r => /\/api\/records\/lead\?/.test(r.url()) && !r.url().includes('after='));
  expect((await change('Asked for a callback.', lead.description ?? null)).ok()).toBe(true);
  try {
    await read;
    await expect.poll(() => rows(page).count()).toBeGreaterThanOrEqual(had);
    expect(await page.evaluate(() => (window as unknown as { fewest: number }).fewest)).toBeGreaterThanOrEqual(had);
  } finally {
    await change(lead.description ?? null, 'Asked for a callback.');
  }
});

test('the bulk bar: owner, a field, a campaign and delete, and it covers nothing', async ({ page }) => {
  // Every one of the 705 leads is scrolled into view, fifty at a time, each page asked for as
  // the last comes into view: fourteen reads one after another, slow on a busy machine.
  test.setTimeout(90_000);
  await page.goto('/o/lead?scope=all&f=[]');
  await expect(rows(page).first()).toBeVisible();
  await tick(page, 0);
  await tick(page, 1);
  await expect(bar(page)).toBeVisible();
  // At the very end of the list, its last row and its foot stand clear of the bar.
  // Scrolled until every lead is drawn: counted against the list's own total, not a pause.
  const total = (await page.request.get('/api/records/lead?scope=all&totals=').then(r => r.json())).count;
  await expect.poll(async () => {
    await page.evaluate(() => scrollTo(0, document.body.scrollHeight));
    return rows(page).count();
  }, { intervals: [100], timeout: 60_000 }).toBe(total);
  // The last page may have landed after the last scroll: to the end once more, now that all are drawn.
  await page.evaluate(() => new Promise(done => { scrollTo(0, document.body.scrollHeight); requestAnimationFrame(() => requestAnimationFrame(done)); }));
  const last = await rows(page).nth((await rows(page).count()) - 1).boundingBox();
  const top = await bar(page).boundingBox();
  expect(last!.y + last!.height).toBeLessThanOrEqual(top!.y + 1);
  if (!phone()) {
    const foot = await page.locator('.dt tfoot').boundingBox();
    expect(foot!.y + foot!.height).toBeLessThanOrEqual(top!.y + 1);
  }
  expect(total).toBeGreaterThan(2);
  await page.evaluate(() => scrollTo(0, 0));
  await shot(page, '02-list-bulk', false);

  // The bar's acts, on the list as it opens: with every lead drawn the browser under test stalls for seconds at a time, and a toast is gone before it is asked for.
  await page.reload();
  await tick(page, 0);
  await tick(page, 1);
  const first = await rows(page).nth(0).innerText();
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
  if (phone()) {
    await bar(page).getByRole('button', { name: 'More' }).click();
    await page.getByRole('menuitem', { name: 'Campaign' }).click();
  } else {
    await bar(page).getByRole('button', { name: 'Campaign' }).click();
  }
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
  if (phone()) {
    await bar(page).getByRole('button', { name: 'More' }).click();
    await page.getByRole('menuitem', { name: 'Delete' }).click();
  } else {
    await bar(page).getByRole('button', { name: 'Delete' }).click();
  }
  await page.getByRole('dialog').getByRole('button', { name: 'Delete 1' }).click();
  await expect(page.getByText('Deleted 1 lead')).toBeVisible();
  await expect(rows(page).nth(0)).not.toHaveText(first);
  await page.getByRole('button', { name: 'Undo' }).click();
  await expect(rows(page).nth(0)).toContainText(first.split('\n')[0]);
});

test('a bulk change the server refuses goes back, and says why', async ({ page }) => {
  await page.goto('/o/lead?scope=all&f=[]');
  await tick(page, 0);
  const before = await rows(page).nth(0).innerText();
  await page.route(/\/bulk$/, r => r.fulfill({ status: 403, contentType: 'text/plain', body: 'You may not change these leads.' }));
  await bar(page).getByRole('button', { name: 'Edit' }).click();
  await page.getByRole('option', { name: 'Rating' }).click();
  await page.getByRole('combobox', { name: 'Rating' }).selectOption('Cold');
  await page.getByRole('button', { name: 'Change 1' }).click();
  await expect(page.getByText('You may not change these leads.')).toBeVisible();
  expect(await rows(page).nth(0).innerText()).toBe(before);
});

test('a slow read: the first rows without a total, or the server’s own sentence and its way out', async ({ page }) => {
  await page.goto('/o/opportunity?scope=all&f=[]');
  await expect(rows(page).first()).toBeVisible();
  const said = 'Too many matches to read at once. Add a filter to narrow them.';
  // Counting every match runs out of time: the first rows show, with no total that had to be counted.
  await page.route(/\/api\/records\/opportunity\?.*totals=/, r => r.fulfill({ status: 400, contentType: 'text/plain', body: said }));
  await page.goto('/o/opportunity?scope=all&q=cooler');
  await expect(rows(page).first()).toBeVisible();
  // The foot says what can be said whole: how many are shown, and what is still open among them.
  const foot = page.getByText(/^The first \d+ · \$[\d,]+ open · Add a filter to see the rest$/).locator('visible=true');
  await expect(foot).toBeVisible();
  await expect(page.getByText(/\d+ opportunities$/)).toHaveCount(0);
  await expect(page.getByRole('alert')).toHaveCount(0);
  await shot(page, '02-list-slow');
  // The read itself runs out in the order asked for: it is asked again in the order rows are kept, and the first found show.
  await page.route(/\/api\/records\/opportunity\?/, r => (/[?&]sort=id(&|$)/.test(r.request().url()) ? r.continue() : r.fulfill({ status: 400, contentType: 'text/plain', body: said })));
  await page.goto('/o/opportunity?scope=all&q=cooler&f=[]');
  await expect(rows(page).first()).toBeVisible();
  await expect(foot).toBeVisible();
  await expect(page.getByRole('alert')).toHaveCount(0);
  await shot(page, '02-list-slow-none');
  // Even that runs out: no failure, nothing red, and the filter that narrows it is the next act.
  await page.unroute(/\/api\/records\/opportunity\?/);
  await page.route(/\/api\/records\/opportunity\?/, r => r.fulfill({ status: 400, contentType: 'text/plain', body: said }));
  await page.goto('/o/opportunity?scope=all&q=cooler&f=[]');
  const state = page.locator('app-state');
  await expect(state).toContainText(said);
  await expect(page.getByRole('alert')).toHaveCount(0);
  await expect(state.getByRole('button', { name: 'Add a filter' })).toHaveClass(/primary/);
  await shot(page, '02-list-slow-out');
  await page.unroute(/\/api\/records\/opportunity\?/);
  await page.unroute(/\/api\/records\/opportunity\?.*totals=/);
});

test('an empty list: no match says so and clears; a new object offers New', async ({ page }) => {
  await page.goto('/o/opportunity?scope=all&q=zamboni');
  // What was searched for is said as words, not as a filter's chip.
  await expect(page.locator('app-state')).toContainText('No opportunities with “zamboni”');
  // New keeps its place over a search that found nothing, plain as ever: making the record is the likely next step.
  await expect(page.getByRole('main').getByRole('button', { name: 'New', exact: true })).toHaveCount(1);
  await expect(page.getByRole('main').getByRole('button', { name: 'New', exact: true })).not.toHaveClass(/primary/);
  // Nothing to write, so no export is offered; the plus beside the funnel says it adds a filter, never a record.
  await expect(page.getByRole('button', { name: /^Export/ })).toHaveCount(0);
  await expect(page.getByRole('button', { name: 'Add a filter' })).toHaveText('Filter');
  await shot(page, '02-list-empty');
  await page.getByRole('button', { name: 'Clear filters' }).click();
  await expect(rows(page).first()).toBeVisible();
});

test('New from every object’s list opens its form', async ({ page }) => {
  const catalog = await page.request.get('/api/catalog').then(r => r.json());
  for (const t of catalog.tabs.filter((t: any) => t.app === 'sales' || t.app === 'service')) {
    const o = catalog.objects.find((x: any) => x.name === t.object);
    if (!o?.may.create) continue;
    await page.goto(`/o/${o.name}`);
    // A phone's queue keeps its one round button for the next case: a new case is the bar's +.
    if (phone() && o.name === 'case') {
      await page.getByRole('button', { name: 'New', exact: true }).click();
      await page.getByRole('menuitem', { name: 'Case', exact: true }).click();
    } else await page.getByRole('main').getByRole('button', { name: 'New', exact: true }).click();
    await expect(page.getByRole('dialog').getByRole('heading', { name: `New ${o.label.toLowerCase()}` })).toBeVisible();
    await page.getByRole('dialog').getByRole('button', { name: 'Close' }).click();
    await expect(page.getByRole('dialog')).toBeHidden();
  }
});

test('a failure on the server: its one sentence, and Try again', async ({ page }) => {
  await page.route(/\/api\/records\/opportunity\?/, r => r.fulfill({ status: 500, contentType: 'text/plain', body: 'Something went wrong in the CRM. If it keeps happening, tell its Admin.' }));
  await page.goto('/o/opportunity?scope=all&f=[]');
  await expect(page.getByRole('alert')).toContainText('Something went wrong in the CRM. If it keeps happening, tell its Admin.');
  await page.unroute(/\/api\/records\/opportunity\?/);
  await page.getByRole('alert').getByRole('button', { name: 'Try again' }).click();
  await expect(page.locator(phone() ? '.plist li' : '.dt tbody tr').first()).toBeVisible();
});

test('a phone row says where it belongs, a done task is ticked, and nothing empty leaves a dot', async ({ page }) => {
  test.skip(!phone(), 'A phone’s two-line rows');
  await page.goto('/o/task?scope=all&f=[]&q=' + encodeURIComponent('Book the site visit'));
  const first = page.locator('.plist li').first();
  await expect(first.locator('.nxp').first()).not.toBeEmpty();
  await page.goto('/o/task?scope=all&f=' + encodeURIComponent(JSON.stringify([{ field: 'status', op: '=', value: 'Completed' }])));
  await expect(page.locator('.plist li').first().locator('app-task.done')).toBeVisible();
  await page.goto('/o/opportunity?scope=all&f=' + encodeURIComponent(JSON.stringify([{ field: 'is_won', op: '=', value: true }])));
  await expect(page.locator('.plist li').first()).toBeVisible();
  for (const part of await page.locator('.plist .nxp').all()) await expect(part).not.toBeEmpty();
  // An account belongs to nothing: its phone is the way to it.
  await page.goto('/o/account?scope=all&f=[]');
  await expect(page.locator('.plist li').first().locator('.nxp').first()).toHaveText(/\(\d{3}\) 555-\d{4}/);
});

test('accounts: each one’s open pipeline is a figure to scan, its deals as blocks as long as their amounts', async ({ page }) => {
  test.skip(phone(), 'a phone’s row is two lines');
  await page.goto('/o/account?scope=all&f=[]');
  await expect(page.locator('.dt th.c-open')).toHaveText('Open');
  const cell = page.locator('.dt td.c-open', { has: page.locator('.mix') }).first();
  await expect(cell).toContainText(/^\$[\d,]+$/);
  expect(await cell.locator('.mix i').count()).toBeGreaterThan(0);
});
