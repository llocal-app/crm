import { APIRequestContext, expect, Page, test } from '@playwright/test';
import { phone, shot } from './kit';

// What two salespeople new to the CRM ran into on their first day, each kept from happening
// again: a hand-over that said it failed when it worked, a close that a colleague's saved view
// threw away, an event with no length, an account that hid its won deal, a view's name that
// typing added to, a quiet amount that products replaced, marks nobody could read, and what a
// new person looked for within minutes. What a test makes it takes away again.

/** The salesperson the walks were made as: Sam, of Sales. llocal-dev signs a browser in as whoever this names. */
const asSam = (page: Page) => page.context().addCookies([{ name: 'llocal_dev_as', value: '2', url: test.info().project.use.baseURL! }]);
const mine: [string, number][] = [];
const views: number[] = [];
test.afterEach(async ({ request }) => {
  for (const [object, id] of mine.splice(0).reverse()) await request.delete(`/api/records/${object}/${id}`);
  for (const id of views.splice(0)) await request.delete(`/api/views/${id}`);
});
async function make(request: APIRequestContext, object: string, values: Record<string, unknown>) {
  const rec = await request.post(`/api/records/${object}`, { data: { values } }).then(r => r.json());
  mine.push([object, rec.id]);
  return rec;
}
const found = async (request: APIRequestContext, object: string, name: string) =>
  (await request.get(`/api/records/${object}?scope=all&limit=20&q=${encodeURIComponent(name)}`).then(r => r.json())).records.find((r: any) => r.name === name);
const visit = async (page: Page, object: string, id: number) => {
  await page.goto(`/o/${object}/${id}`);
  await expect(page.getByRole('heading', { level: 1 })).toBeVisible();
};
const details = async (page: Page) => { if (phone()) await page.getByRole('link', { name: 'Details' }).click(); };
const toast = (page: Page) => page.locator('.toast, [role=status].toasts, .toasts').last();

test('handing your own deal to a colleague says who has it now, and leaves for the list', async ({ page, request }) => {
  await asSam(page);
  // Made as Sam, so it is Sam's: Hannah's records are not Sam's to read.
  const deal = await page.request.post('/api/records/opportunity', { data: { values: { name: 'Hood vent, Sixth Street', stage_id: 2, close_date: '2027-02-01' } } }).then(r => r.json());
  mine.push(['opportunity', deal.id]);
  await visit(page, 'opportunity', deal.id);
  await page.getByRole('button', { name: /^More:/ }).click();
  await page.getByRole('menuitem', { name: 'Change owner' }).click();
  const box = page.getByRole('combobox', { name: 'New owner' });
  // The caret starts where the new owner is found: typing goes there.
  await expect(box).toBeFocused();
  await page.keyboard.type('Hann');
  await page.getByRole('option', { name: 'Hannah Cole' }).click();
  await shot(page, 'fd-handover');
  await page.getByRole('dialog').getByRole('button', { name: 'Hand over' }).click();
  // Held for the toast's moment, with Undo; once it has gone, it says who has it now.
  await expect(page.locator('.toast').filter({ hasText: 'Handed to Hannah Cole' }).getByRole('button', { name: 'Undo' })).toBeVisible();
  await expect(page.getByText('Hannah Cole has Hood vent, Sixth Street now')).toBeVisible({ timeout: 12_000 });
  await expect(page).toHaveURL(/\/o\/opportunity(\?|$)/);
  await expect(page.getByText('There’s no such opportunity')).toHaveCount(0);
  await expect(page.getByText('isn’t yours to see')).toHaveCount(0);
  await shot(page, 'fd-handed');
  expect((await request.get(`/api/records/opportunity/${deal.id}`).then(r => r.json()))['owner_id.name']).toBe('Hannah Cole');
});

test('a close in progress stays when a colleague saves a view meanwhile, and Close as won closes it', async ({ page, request }) => {
  const deal = await make(request, 'opportunity', { name: 'Ice machine, Grange Hall', stage_id: 5, close_date: '2027-02-01', next_step: 'Agree the install' });
  await visit(page, 'opportunity', deal.id);
  if (phone()) {
    await page.getByRole('button', { name: /^More:/ }).click();
    await page.getByRole('menuitem', { name: 'Close' }).click();
  } else {
    await page.getByRole('button', { name: 'Won / Lost' }).click();
  }
  const form = page.getByRole('form', { name: 'Close this record' });
  await form.getByText('Won', { exact: true }).click();
  // Someone else saves a view: every open page reads the catalog again.
  const read = page.waitForResponse(r => r.url().includes('/api/catalog'));
  const view = await request.post('/api/views/opportunity', { data: { name: 'Elsewhere', is_mine: true, scope: 'all', filters: [], columns: ['name'], sort: [], layout: 'table' } }).then(r => r.json());
  views.push(view.id);
  await read;
  await expect(form).toBeVisible();
  await expect(form.getByRole('radio', { name: 'Won' })).toBeChecked();
  await form.getByRole('button', { name: 'Close as won' }).click();
  await expect(form).toBeHidden();
  await expect(page.locator(phone() ? '.pth-mini' : '.ps.closing.now')).toContainText('Closed Won');
});

test('an event keeps its length when its start moves, and says before saving what it clashes with', async ({ page, request }) => {
  // A day later this month, so the month shows it.
  const now = new Date(), last = new Date(now.getFullYear(), now.getMonth() + 1, 0).getDate();
  const day = new Date(now.getFullYear(), now.getMonth(), now.getDate() + 2 <= last ? Math.min(last, now.getDate() + 9) : now.getDate() - 3);
  const at = (h: number) => new Date(day.getFullYear(), day.getMonth(), day.getDate(), h);
  const iso = (d: Date) => d.toISOString().slice(0, 19) + 'Z';
  const local = (d: Date) => `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}T${String(d.getHours()).padStart(2, '0')}:00`;
  const label = `${day.toLocaleDateString('en-US', { weekday: 'short' })}, ${day.toLocaleDateString('en-US', { month: 'short', day: 'numeric' })}`;
  await make(request, 'event', { subject: 'Intro call, Grange Hall', start_at: iso(at(10)), end_at: iso(at(11)) });
  await page.goto('/calendar?view=month');
  const cell = page.locator('.cal-cell', { has: page.getByRole('button', { name: new RegExp(`^${label}`) }) });
  if (phone()) await cell.click();
  else await cell.hover();
  await page.getByRole('button', { name: `New event on ${label}` }).click();
  const dialog = page.getByRole('dialog', { name: /New event/ });
  await dialog.getByLabel('Subject').fill('Site visit');
  await expect(dialog.getByRole('textbox', { name: 'End *' })).toHaveValue(local(at(10)));
  // Moved to ten: it keeps its hour, and the call at ten is said under its end.
  await dialog.getByRole('textbox', { name: 'Start *' }).fill(local(at(10)));
  await expect(dialog.getByRole('textbox', { name: 'End *' })).toHaveValue(local(at(11)));
  await expect(dialog.locator('.clash')).toContainText('At the same time as Intro call, Grange Hall');
  await shot(page, 'fd-event-clash');
  await dialog.getByRole('button', { name: 'Save', exact: true }).click();
  await expect(dialog).toBeHidden();
  const made = (await request.get(`/api/records/event?scope=all&limit=5&q=${encodeURIComponent('Site visit')}`).then(r => r.json())).records.find((r: any) => r.subject === 'Site visit');
  mine.push(['event', made.id]);
  expect(Date.parse(made.end_at) - Date.parse(made.start_at)).toBe(3_600_000);
});

test('an account lists all its deals: the open first, the won and lost a press away', async ({ page, request }) => {
  const account = await make(request, 'account', { name: 'Grange Hall Kitchen' });
  await make(request, 'opportunity', { name: 'Fryer bank, Grange Hall', account_id: account.id, stage_id: 3, close_date: '2027-02-01', amount: 1_200_000 });
  await make(request, 'opportunity', { name: 'Blast chiller, Grange Hall', account_id: account.id, stage_id: 6, close_date: '2026-11-02', amount: 7_180_000 });
  await visit(page, 'account', account.id);
  await details(page);
  const card = page.getByRole('region', { name: 'Opportunities' });
  await expect(card).toContainText('Fryer bank, Grange Hall');
  await expect(card.getByRole('link', { name: /Blast chiller/ })).toHaveCount(0);
  await card.getByRole('button', { name: /Won and lost/ }).click();
  await expect(card.getByRole('link', { name: /Blast chiller, Grange Hall/ })).toContainText('Closed Won');
  await shot(page, 'fd-account-deals');
});

test('saving a view: the name it offers is chosen, so typing replaces it', async ({ page, request }) => {
  await page.goto('/o/opportunity');
  await expect(page.locator(phone() ? '.plist' : '.dt').first()).toBeVisible();
  await page.goto(`/o/opportunity?scope=mine`);
  await page.getByRole('button', { name: 'Save as new' }).click();
  const name = page.getByLabel('Name', { exact: true });
  await expect(name).toBeFocused();
  await page.keyboard.type('Closing soon');
  await expect(name).toHaveValue('Closing soon');
  await shot(page, 'fd-save-view');
  await page.locator('.savepop').getByRole('button', { name: 'Save' }).click();
  await expect(page.getByText('Saved the view “Closing soon”')).toBeVisible();
  const o = (await request.get('/api/catalog').then(r => r.json())).objects.find((o: any) => o.name === 'opportunity');
  views.push(o.views.find((v: any) => v.name === 'Closing soon').id);
});

test('a product added to a deal with a typed amount says what the amount became and was, and Undo puts it back', async ({ page, request }) => {
  const deal = await make(request, 'opportunity', { name: 'Steam table line, Grange Hall', stage_id: 3, close_date: '2027-02-01', amount: 9_050_000 });
  await visit(page, 'opportunity', deal.id);
  await details(page);
  const products = page.getByRole('region', { name: 'Products' });
  const add = async () => {
    await products.getByRole('button', { name: 'Add products' }).click();
    await page.getByRole('searchbox', { name: 'Find a product' }).fill('Combi');
    await page.locator('.ln-pick li button').first().click();
  };
  await add();
  await expect(page.getByText(/The amount is now \$[\d,]+, the total of its products\. It was \$90,500\./)).toBeVisible();
  await shot(page, 'fd-amount-now');
  // Undo takes the product off and puts the typed amount back.
  await page.getByRole('button', { name: 'Undo' }).click();
  await expect(products.locator('.ln-r')).toHaveCount(0);
  await expect.poll(async () => (await request.get(`/api/records/opportunity/${deal.id}`).then(r => r.json())).amount).toBe(9_050_000);
  await expect(page.locator('.hd-amt').filter({ visible: true })).toHaveText('$90,500');
  // Added again and kept: the amount says it comes from its products, and a press says why and leads to them.
  await add();
  await expect(products.locator('.ln-r')).toHaveCount(1);
  if (phone()) await page.getByRole('link', { name: 'Activity' }).click();
  await page.getByRole('button', { name: /the total of its products$/ }).filter({ visible: true }).first().click();
  await expect(page.getByText('The amount is the total of its products. Change them to change it.')).toBeVisible();
  await expect(products).toBeInViewport();
  // Edit names the amount, and why it is not typed there.
  if (phone()) {
    await page.getByRole('button', { name: /^More:/ }).click();
    await page.getByRole('menuitem', { name: 'Edit' }).click();
  } else {
    await page.getByRole('button', { name: 'Edit', exact: true }).click();
  }
  await expect(page.getByRole('dialog').locator('.field.locked')).toContainText('The total of its products. Change them to change it.');
  await shot(page, 'fd-amount-edit');
});

test('a list names its tools on a computer; the filter glyph opens the filters; open deals are one press, and Export says how many', async ({ page }) => {
  await page.goto('/o/opportunity?scope=mine&f=[]');
  await expect(page.locator(phone() ? '.plist li' : '.dt tbody tr').first()).toBeVisible();
  if (!phone()) {
    for (const [name, word] of [['Columns', 'Columns'], ['As a list', 'List'], ['As a board', 'Board']]) await expect(page.getByRole('button', { name, exact: true }).filter({ visible: true })).toContainText(word);
    await expect(page.getByRole('button', { name: /^Export .*to CSV$/ })).toContainText(/Export [\d,]+/);
  }
  await page.getByRole('button', { name: 'Filter', exact: true }).first().click();
  if (phone()) await expect(page.getByRole('dialog', { name: 'Filters' })).toBeVisible();
  else await expect(page.locator('.cpop:popover-open app-filter-add')).toBeVisible();
  await page.keyboard.press('Escape');
  const all = Number((await page.request.get('/api/records/opportunity?scope=mine&totals=').then(r => r.json())).count);
  if (phone()) await page.getByRole('button', { name: 'Filter', exact: true }).first().click();
  await page.getByRole('button', { name: 'Open only' }).click();
  await expect(page).toHaveURL(/is_closed/);
  const open = Number((await page.request.get(`/api/records/opportunity?scope=mine&totals=&filter=${encodeURIComponent(JSON.stringify([{ field: 'is_closed', op: '=', value: false }]))}`).then(r => r.json())).count);
  expect(open).toBeLessThan(all);
  if (!phone()) await expect(page.getByRole('button', { name: /^Export .*to CSV$/ })).toContainText(`Export ${open.toLocaleString('en-US')}`);
  else {
    await page.getByRole('button', { name: /^Filters/ }).filter({ hasText: 'Filters' }).click();
    await expect(page.getByRole('dialog', { name: 'Filters' })).toContainText('Open');
  }
  await shot(page, 'fd-list-open');
});

test('a phone list sorts from its Filters sheet', async ({ page }) => {
  test.skip(!phone(), 'a computer sorts by the table’s head');
  await page.goto('/o/opportunity?scope=all&f=[]');
  await expect(page.locator('.plist li').first()).toBeVisible();
  await page.getByRole('button', { name: 'Filter', exact: true }).click();
  const sheet = page.getByRole('dialog', { name: 'Filters' });
  await sheet.getByLabel('Sort by').selectOption({ label: 'Amount' });
  await sheet.getByRole('radio', { name: 'Largest first' }).click();
  await shot(page, 'fd-phone-sort');
  await sheet.getByRole('button', { name: 'Done' }).click();
  await expect(page).toHaveURL(/s=-amount/);
  const amounts = await page.locator('.plist li .amt').evaluateAll(els => els.slice(0, 6).map(e => Number(e.textContent!.replace(/[^\d]/g, ''))));
  expect(amounts).toEqual([...amounts].sort((a, b) => b - a));
});

test('the timeline’s kinds read as filters: a funnel heads them, and the one shown says its name', async ({ page, request }) => {
  const deal = await make(request, 'opportunity', { name: 'Hood line, Grange Hall', stage_id: 2, close_date: '2027-02-01' });
  await request.post(`/api/records/opportunity/${deal.id}/activities`, { data: { kind: 'note', body: 'Wants it before the spring menu.' } });
  await visit(page, 'opportunity', deal.id);
  const kinds = page.getByRole('group', { name: 'Show only' });
  await expect(kinds.locator('.tl-fg')).toBeVisible();
  await kinds.getByRole('button', { name: 'Notes' }).click();
  await expect(kinds.getByRole('button', { name: 'Notes' })).toContainText('Notes');
  await shot(page, 'fd-timeline-only');
});

test('a lead’s status is moved by pressing it on a phone, and its score says on a press what earned it', async ({ page }) => {
  const lead = (await page.request.get(`/api/records/lead?scope=all&limit=5&q=${encodeURIComponent('Renee Castillo')}`).then(r => r.json())).records[0];
  await visit(page, 'lead', lead.id);
  // Moved on a lead of the test's own, so the demo's keeps its history as the seed made it.
  const own = await make(page.request, 'lead', { first_name: 'Ines', last_name: 'Okoro', company: 'Grange Hall Kitchen', status: 'Nurturing' });
  const score = page.locator(phone() ? '.pm-heat' : '.hd-strip .heat').filter({ visible: true });
  await score.click();
  const why = page.getByRole('dialog', { name: 'What the score is' });
  await expect(why).toContainText('82 of 100');
  await expect(why).toContainText('Owns the business');
  await shot(page, 'fd-lead-score');
  await page.keyboard.press('Escape');
  if (!phone()) return;
  await visit(page, 'lead', own.id);
  await page.getByRole('button', { name: /\. Move to another$/ }).click();
  const menu = page.getByRole('menu').filter({ hasText: 'Move to' });
  await expect(menu.getByRole('menuitem', { name: 'Working' })).toBeVisible();
  await shot(page, 'fd-lead-status');
  await menu.getByRole('menuitem', { name: 'Working' }).click();
  await expect(page.locator('.pth-mini')).toContainText('Working');
});

test('Home says the target the pace is against', async ({ page }) => {
  await page.goto('/');
  const said = page.locator(phone() ? '.h3-kpi' : '.h3-pace').filter({ hasText: /target/ });
  await expect(said).toContainText(/of your \$[\d.]+[KM]? target/);
  await expect(said).toContainText(/ahead of pace|behind pace/);
  await shot(page, 'fd-home-target');
});

test('a list’s marks say what they are: a phone row’s stage mark is named, beside where it belongs; the amber block is named over the amounts', async ({ page }) => {
  await page.goto('/o/opportunity?scope=all&f=[]');
  if (phone()) {
    // Line two is the stage's mark, named for whoever cannot see it, and the account whole: the one name a salesperson needs at a glance.
    const row = page.locator('.plist li').first();
    await expect(row.locator('app-stage')).toHaveAttribute('aria-label', /\w/);
    expect(await row.locator('.nx').evaluate(el => el.scrollWidth <= el.clientWidth + 1)).toBe(true);
  } else {
    await expect(page.locator('.dt tbody tr').first()).toBeVisible();
    if (await page.locator('.dt .amb.stale').count()) await expect(page.locator('.dt thead .amb-key')).toContainText('stalled');
  }
});

test('a note of your own is changed and deleted from its line; it waits in the Recycle Bin and comes back', async ({ page }) => {
  // As Sam: his bin holds what he deleted, not what other tests took away.
  await asSam(page);
  const lead = await make(page.request, 'lead', { first_name: 'Ines', last_name: 'Okoro', company: 'Grange Hall Kitchen', status: 'Working' });
  await page.request.post(`/api/records/lead/${lead.id}/activities`, { data: { kind: 'note', body: 'Met her at the trade show.' } });
  await visit(page, 'lead', lead.id);
  const earlier = page.getByRole('list', { name: 'Earlier' });
  const line = earlier.locator('.tl-i', { hasText: 'Met her at the trade show.' });
  // Its "…" stands on its line at every width: nothing waits for a pointer to hover.
  await expect(line.getByRole('button', { name: 'Edit or delete' })).toBeVisible();
  await line.getByRole('button', { name: 'Edit or delete' }).click();
  await shot(page, 'fd-note-menu');
  await page.getByRole('menuitem', { name: 'Edit' }).click();
  const words = earlier.getByRole('textbox', { name: 'What it says' });
  await words.fill('Met her at the trade show in Denver.');
  await shot(page, 'fd-note-edit');
  await earlier.getByRole('button', { name: 'Save' }).click();
  await expect(earlier).toContainText('Met her at the trade show in Denver.');
  const changed = earlier.locator('.tl-i', { hasText: 'in Denver' });
  await changed.getByRole('button', { name: 'Edit or delete' }).click();
  await page.getByRole('menuitem', { name: 'Delete' }).click();
  await expect(page.getByText('Deleted the note. It’s in the Recycle Bin.')).toBeVisible();
  await expect(earlier).not.toContainText('in Denver');
  await shot(page, 'fd-note-deleted');
  // The Recycle Bin has it, with what it was on, and Restore puts it back.
  await page.goto('/bin');
  const row = page.locator('.binrow', { hasText: 'in Denver' });
  await expect(row).toContainText('Note on Ines Okoro');
  await shot(page, 'fd-bin-note');
  await row.getByRole('button', { name: /^Restore/ }).click();
  await expect(page.getByText(/^Restored/)).toBeVisible();
  await visit(page, 'lead', lead.id);
  await expect(page.getByRole('list', { name: 'Earlier' })).toContainText('Met her at the trade show in Denver.');
});

test('two records ticked in a list are merged from the bar', async ({ page, request }) => {
  const a = await make(request, 'lead', { first_name: 'Odile', last_name: 'Marsh', company: 'Grange Hall Kitchen' });
  const b = await make(request, 'lead', { first_name: 'Odile', last_name: 'Marsh', company: 'Grange Hall Kitchen', email: 'odile@grangehall.example' });
  expect(a.id && b.id && a.id !== b.id).toBeTruthy();
  await page.goto(`/o/lead?scope=all&f=${encodeURIComponent(JSON.stringify([{ field: 'company', op: '=', value: 'Grange Hall Kitchen' }]))}`);
  const boxes = page.getByRole('checkbox', { name: 'Select Odile Marsh' }).filter({ visible: true });
  await expect(boxes).toHaveCount(2);
  for (const box of await boxes.all()) await box.check();
  const bar = page.getByRole('toolbar', { name: '2 selected' });
  if (phone()) {
    await bar.getByRole('button', { name: 'More' }).click();
    await page.getByRole('menuitem', { name: 'Merge' }).click();
  } else {
    await bar.getByRole('button', { name: 'Merge' }).click();
  }
  const dialog = page.getByRole('dialog', { name: 'Merge leads' });
  await expect(dialog).toBeVisible();
  await shot(page, 'fd-bulk-merge');
  await dialog.getByRole('button', { name: 'Merge', exact: true }).click();
  await dialog.getByRole('button', { name: 'Keep Odile Marsh, merge Odile Marsh into it' }).click();
  await expect(page.getByText(/^Merged into/)).toBeVisible();
  const left = (await Promise.all([a.id, b.id].map(id => request.get(`/api/records/lead/${id}`)))).filter(r => r.ok());
  expect(left).toHaveLength(1);
});
