import { APIRequestContext, expect, Page, test } from '@playwright/test';
import { frozen, now, phone, shot } from './kit';

// What a second round of salespeople new to the CRM ran into: a saved view that seemed lost, a
// filter chip that went when it was pressed to be changed, a tab that moved under the pointer,
// counts that seemed to disagree, quiet places that left them guessing, and what someone from
// Salesforce looked for. What a test makes it takes away again.

const asSam = (page: Page) => page.context().addCookies([{ name: 'llocal_dev_as', value: '2', url: test.info().project.use.baseURL! }]);
const mine: [string, number][] = [];
const views: number[] = [];
// The browser reads the time from the CRM’s clock: a customer’s wait is the same on every screen.
frozen();
test.afterEach(async ({ request }) => {
  for (const [object, id] of mine.splice(0).reverse()) await request.delete(`/api/records/${object}/${id}`);
  for (const id of views.splice(0)) await request.delete(`/api/views/${id}`);
});
async function make(request: APIRequestContext, object: string, values: Record<string, unknown>) {
  const rec = await request.post(`/api/records/${object}`, { data: { values } }).then(r => r.json());
  mine.push([object, rec.id]);
  return rec;
}
const visit = async (page: Page, object: string, id: number) => {
  await page.goto(`/o/${object}/${id}`);
  await expect(page.getByRole('heading', { level: 1 })).toBeVisible();
};

test('a saved view is the one shown after Save, with its own tab', async ({ page, request }) => {
  await asSam(page);
  await page.goto('/o/opportunity');
  await page.getByRole('navigation', { name: 'Views' }).getByRole('link', { name: 'Mine' }).click();
  await expect(page.locator(phone() ? '.plist li' : '.dt tbody tr').first()).toBeVisible();
  if (phone()) await page.getByRole('button', { name: 'Filter', exact: true }).click();
  await page.getByRole('button', { name: 'Open only' }).click();
  if (phone()) await page.getByRole('dialog', { name: 'Filters' }).getByRole('button', { name: 'Done' }).click();
  // Mine is everyone's own: what changed in it is saved as a new view.
  await expect(page.getByRole('button', { name: 'Save', exact: true })).toHaveCount(0);
  await page.getByRole('button', { name: 'Save as new' }).click();
  const form = page.getByRole('form', { name: 'Save this view' });
  await form.getByLabel('Name').fill('Closing soon');
  await form.getByRole('button', { name: 'Save', exact: true }).click();
  await expect(form).toBeHidden();
  const tab = page.getByRole('navigation', { name: 'Views' }).getByRole('link', { name: 'Closing soon' });
  await expect(tab).toHaveAttribute('aria-current', 'true');
  await expect(tab).toBeInViewport({ ratio: 0.9 });
  const id = Number(new URL(page.url()).searchParams.get('view'));
  views.push(id);
  expect(id).toBeGreaterThan(0);
  expect((await page.request.get('/api/catalog').then(r => r.json())).objects.find((o: any) => o.name === 'opportunity').views.some((v: any) => v.id === id && v.name === 'Closing soon')).toBe(true);
  await shot(page, 'fd2-view-saved');
  // Changed again, a view of one's own offers Save, which keeps it there, and Save as new.
  await page.goto(page.url() + '&s=-amount');
  await expect(page.getByRole('button', { name: 'Save as new' })).toBeVisible();
  await shot(page, 'fd2-view-changed');
  await page.getByRole('button', { name: 'Save', exact: true }).click();
  await expect(page.getByText('Updated “Closing soon”')).toBeVisible();
  await expect(tab).toHaveAttribute('aria-current', 'true');
  expect((await page.request.get('/api/catalog').then(r => r.json())).objects.find((o: any) => o.name === 'opportunity').views.find((v: any) => v.id === id).sort).toEqual(['-amount']);
});

test('a filter chip opens to be changed, and its cross takes it off', async ({ page }) => {
  await page.goto('/o/opportunity');
  await expect(page.locator(phone() ? '.plist li' : '.dt tbody tr').first()).toBeVisible();
  const sheet = page.getByRole('dialog', { name: 'Filters' });
  const filters = async () => { if (phone() && !(await sheet.isVisible())) { await page.getByRole('button', { name: 'Filter', exact: true }).click(); await expect(sheet).toBeVisible(); } };
  await filters();
  await page.getByRole('button', { name: 'Open only' }).click();
  await filters();
  await page.getByRole('button', { name: 'Change the filter Stage Open' }).click();
  const negotiation = page.getByRole('checkbox', { name: 'Negotiation' });
  // Open is the open stages, ticked: one is left.
  await expect(negotiation).toBeChecked();
  await expect(page.getByRole('checkbox', { name: 'Closed Won' })).not.toBeChecked();
  await shot(page, 'fd2-filter-edit');
  const ticked = page.locator('crm-filter-add input[type=checkbox]:checked');
  const others = page.locator('crm-filter-add label', { has: page.locator('input:checked') }).filter({ hasNotText: 'Negotiation' });
  while (await others.count()) await others.first().locator('input').uncheck();
  await expect(ticked).toHaveCount(1);
  await page.getByRole('button', { name: 'Change filter' }).click();
  await filters();
  await expect(page.getByRole('button', { name: 'Change the filter Stage Negotiation' })).toBeVisible();
  await expect(page.getByRole('button', { name: 'Change the filter Stage Open' })).toHaveCount(0);
  expect(JSON.parse(new URL(page.url()).searchParams.get('f')!)).toEqual([{ field: 'stage_id', op: '=', value: expect.any(Number) }]);
  await page.getByRole('button', { name: 'Remove the filter Stage Negotiation' }).click();
  await expect(page.getByRole('button', { name: /^Change the filter/ })).toHaveCount(0);
});

test('an object an Admin makes joins the tabs at their end: no tab moves under the pointer', async ({ page, request }) => {
  await page.goto('/');
  const bar = page.locator(phone() ? 'nav.dock' : 'nav.top-b');
  await expect(bar.getByRole('link', { name: phone() ? /Home/ : 'Home', exact: !phone() })).toBeVisible();
  const before = await bar.getByRole('link').allInnerTexts();
  const at = async () => Object.fromEntries(await bar.getByRole('link').evaluateAll(as => as.map(a => [a.textContent!.trim(), Math.round(a.getBoundingClientRect().left)])));
  const where = await at();
  // An Admin elsewhere makes an object with a tab in Sales: this page hears of it. Drawn from what the server would say,
  // so no object is left behind in Setup's trail.
  const plural = 'Site visits';
  await page.route('**/api/catalog', async r => {
    const got = await r.fetch(), c = await got.json(), like = c.objects.find((o: any) => o.name === 'account');
    c.objects.push({ ...like, id: 9999, name: 'site_visit__c', label: 'Site visit', plural_label: plural, is_custom: true });
    c.tabs.push({ app: 'sales', object: 'site_visit__c' });
    await r.fulfill({ response: got, json: c });
  });
  const read = page.waitForResponse(r => r.url().endsWith('/api/catalog'));
  const view = await request.post('/api/views/opportunity', { data: { name: 'Elsewhere', is_mine: true, scope: 'all', filters: [], columns: ['name'], sort: [], layout: 'table' } }).then(r => r.json());
  views.push(view.id);
  await read;
  if (!phone()) await expect(bar.locator('a', { hasText: plural })).toBeAttached();
  const after = await bar.getByRole('link').allInnerTexts();
  expect(after.slice(0, before.length)).toEqual(before);
  const then = await at();
  for (const [tab, x] of Object.entries(where)) expect(then[tab], tab).toBe(x);
});

test('the time of a new event takes what is typed after it is pressed', async ({ page }) => {
  // A press that the page's own handler answered with false was the browser's no longer: the box never took focus, and typing went to Subject.
  const today = new Date(now()), day = new Date(today.getFullYear(), today.getMonth(), today.getDate() < 20 ? today.getDate() + 3 : today.getDate() - 3);
  const label = `${day.toLocaleDateString('en-US', { weekday: 'short' })}, ${day.toLocaleDateString('en-US', { month: 'short', day: 'numeric' })}`;
  await page.goto('/calendar?view=month');
  const cell = page.locator('.cal-cell', { has: page.getByRole('button', { name: new RegExp(`^${label}`) }) });
  if (phone()) await cell.click();
  else await cell.hover();
  await page.getByRole('button', { name: `New event on ${label}` }).click();
  const dialog = page.getByRole('dialog', { name: /New event/ });
  const subject = dialog.getByLabel('Subject'), start = dialog.getByRole('textbox', { name: 'Start *' });
  await subject.fill('Site visit');
  if (phone()) await start.tap(); else await start.click();
  await expect(start).toBeFocused();
  await page.keyboard.type('10');
  await expect(subject).toHaveValue('Site visit');
  await page.keyboard.press('Escape');
});

test('Home and Tasks count today’s tasks and the overdue alike', async ({ page }) => {
  await asSam(page);
  await page.goto('/');
  const today = page.locator('.h3-today');
  await expect(today.getByText(/of \d+ tasks? done/)).toBeVisible();
  const home = Number(/of (\d+) tasks? done/.exec(await today.innerText())![1]);
  const more = /(\d+) more overdue/.exec(await page.locator('main').innerText());
  await page.goto('/tasks');
  await expect(page.getByText(/\d+ of \d+ done/).filter({ visible: true }).first()).toBeVisible();
  const tasks = Number(/\d+ of (\d+) done/.exec(await page.locator('main').innerText())![1]);
  expect(home).toBe(tasks);
  // What is overdue is counted once on Tasks, in the late pill on its tab.
  const overdue = Number(await page.getByRole('navigation', { name: 'Which tasks' }).getByRole('link', { name: /^Overdue/ }).locator('crm-count').innerText());
  expect(Number(more![1]) + 1, 'the overdue on Home, beside the one it leads with').toBe(overdue);
});

test('every product line shows where its discount goes, and Discount says its unit', async ({ page, request }) => {
  const deal = await make(request, 'opportunity', { name: 'Walk-in cooler, Grange Hall', stage_id: 3, close_date: '2027-02-01' });
  const added = await request.post(`/api/opportunities/${deal.id}/products`, { data: { lines: [{ name: 'Walk-in cooler', unit_price: 1_890_000, quantity: 1 }] } });
  expect(added.ok()).toBe(true);
  await visit(page, 'opportunity', deal.id);
  if (phone()) await page.getByRole('link', { name: 'Details' }).click();
  const off = page.getByRole('button', { name: 'Add a discount to Walk-in cooler' });
  await off.scrollIntoViewIfNeeded();
  await page.mouse.move(0, 0);
  await expect(off).toBeVisible();
  expect(await off.evaluate(b => getComputedStyle(b).opacity)).toBe('1');
  await shot(page, 'fd2-line-discount');
  // The line's own page says what its figures are, and its form says Discount is a percent.
  await page.getByRole('link', { name: 'Walk-in cooler', exact: true }).click();
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Walk-in cooler');
  await expect(page.locator('.hd-strip')).toContainText(/0%\s*discount/);
  if (phone()) await page.getByRole('button', { name: /^More:/ }).click();
  await page.getByRole(phone() ? 'menuitem' : 'button', { name: 'Edit', exact: true }).filter({ visible: true }).first().click();
  await expect(page.getByRole('dialog').getByText('Discount (%)')).toBeVisible();
  await shot(page, 'fd2-line-edit');
});

test('an account with no contacts says so with Add, and its head offers Call at its number', async ({ page, request }) => {
  const account = await make(request, 'account', { name: 'Cedar Hollow Lodge', phone: '(307) 555-0199' });
  await visit(page, 'account', account.id);
  const call = page.getByRole('link', { name: 'Call Cedar Hollow Lodge' }).filter({ visible: true });
  await expect(call).toHaveAttribute('href', 'tel:(307) 555-0199');
  if (!phone()) await expect(call).toContainText('Call');
  // With no other call beside it, a phone's bar says Call as the head does, and the note field says itself whole.
  else {
    await expect(call).toHaveText('Call', { useInnerText: true });
    await expect(page.locator('.actbar .notef')).toHaveText('Write a note', { useInnerText: true });
  }
  await shot(page, 'fd2-account-call');
  if (phone()) await page.getByRole('link', { name: 'Details' }).click();
  const people = page.getByRole('region', { name: 'People' });
  await expect(people).toContainText('No contacts yet');
  await shot(page, 'fd2-account-nobody');
  await people.getByRole('button', { name: 'Add contact' }).click();
  await expect(page.getByRole('dialog', { name: /New contact/ })).toBeVisible();
});

test('a list says over its amounts what an amber block is, where the eye starts', async ({ page }) => {
  test.skip(phone(), 'a phone’s rows say “quiet” in words and draw no block');
  await page.goto('/o/opportunity?scope=all&f=[]');
  await expect(page.locator('.dt tbody tr').first()).toBeVisible();
  await expect(page.locator('.dt .amb.stale').first()).toBeVisible();
  await expect(page.locator('.dt thead th[data-f=amount] .amb-key')).toContainText('stalled');
  await expect(page.locator('.dt thead th[data-f=amount] .amb-key')).toBeInViewport();
  await shot(page, 'fd2-list-key', false);
});

test('a record’s marks read plainly: the kinds of entry by their words, the owner as a control, a score with its word', async ({ page, request }) => {
  const lead = await make(request, 'lead', { first_name: 'Alexa', last_name: 'Engstrom', company: 'Engstrom Grill', status: 'Working', rating: 'Hot' });
  await visit(page, 'lead', lead.id);
  if (phone()) {
    await page.getByRole('button', { name: 'Write a note' }).click();
    const kinds = page.getByRole('radiogroup', { name: 'What to write' });
    for (const word of ['Note', 'Email', 'Call', 'Task', 'Event']) await expect(kinds.getByRole('radio').filter({ hasText: word })).toBeVisible();
    await shot(page, 'fd2-kinds');
    await page.keyboard.press('Escape');
  } else {
    for (const [name, word] of [['Write an email', 'Email'], ['Log a call', 'Call'], ['Add a task', 'Task'], ['Add an event', 'Event']]) await expect(page.getByRole('button', { name, exact: true })).toContainText(word);
    const owner = page.getByRole('button', { name: /^Owner: .*\. Hand over$/ });
    await expect(owner.locator('.i')).toBeVisible();
    await shot(page, 'fd2-kinds');
  }
  // A rating with no score says it is a rating, not a button's word.
  await expect(page.getByRole('button', { name: 'Rating: Hot' }).filter({ visible: true })).toContainText('Rating');
});

test('a phone’s week names the marks under its days', async ({ page }) => {
  test.skip(!phone(), 'a computer’s week writes its events out');
  await page.goto('/calendar?view=week');
  await expect(page.locator('.cal-key')).toContainText('Your open tasks');
  await expect(page.locator('.cal-key')).toContainText('Events');
  await shot(page, 'fd2-week-key');
});

test('closing a deal sets its close date to today, says so and lets it be changed; won asks no reason', async ({ page, request }) => {
  const deal = await make(request, 'opportunity', { name: 'Combi oven, Grange Hall', stage_id: 5, close_date: '2027-03-17', next_step: 'Sign' });
  await visit(page, 'opportunity', deal.id);
  if (phone()) {
    await page.getByRole('button', { name: /^More:/ }).click();
    await page.getByRole('menuitem', { name: 'Close' }).click();
  } else await page.getByRole('button', { name: 'Won / Lost' }).click();
  const form = page.getByRole('form', { name: 'Close this record' });
  await form.getByText('Won', { exact: true }).click();
  await expect(form.getByText('Reason')).toHaveCount(0);
  await expect(form).toContainText('Set to today, the day it closed. It said Mar 17');
  await shot(page, 'fd2-close-won');
  await form.getByRole('button', { name: 'Close as won' }).click();
  await expect(form).toBeHidden();
  const today = await page.evaluate(() => { const d = new Date(); return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`; });
  await expect.poll(async () => (await request.get(`/api/records/opportunity/${deal.id}`).then(r => r.json())).close_date).toBe(today);
});

test('closing a deal lost asks why', async ({ page, request }) => {
  const deal = await make(request, 'opportunity', { name: 'Hood vent, Grange Hall', stage_id: 4, close_date: '2027-03-17' });
  await visit(page, 'opportunity', deal.id);
  if (phone()) {
    await page.getByRole('button', { name: /^More:/ }).click();
    await page.getByRole('menuitem', { name: 'Close' }).click();
  } else await page.getByRole('button', { name: 'Won / Lost' }).click();
  const form = page.getByRole('form', { name: 'Close this record' });
  await form.getByText('Lost', { exact: true }).click();
  await expect(form.getByLabel('Reason')).toBeVisible();
  await expect(form.getByText('Close date', { exact: true })).toBeVisible();
  await shot(page, 'fd2-close-lost');
});

test('handing over a deal says the new owner is told, takes its open tasks too, and the bell tells them', async ({ page, request }) => {
  await asSam(page);
  const deal = await page.request.post('/api/records/opportunity', { data: { values: { name: 'Ice machine, Sixth Street', stage_id: 2, close_date: '2027-02-01' } } }).then(r => r.json());
  mine.push(['opportunity', deal.id]);
  const task = await page.request.post('/api/tasks', { data: { subject: 'Send the spec sheet', what_id: deal.id, due_date: '2027-01-10' } }).then(r => r.json());
  mine.push(['task', task.id]);
  await visit(page, 'opportunity', deal.id);
  await page.getByRole('button', { name: /^More:/ }).click();
  await page.getByRole('menuitem', { name: 'Change owner' }).click();
  await page.keyboard.type('Hann');
  await page.getByRole('option', { name: 'Hannah Cole' }).click();
  const dialog = page.getByRole('dialog');
  await expect(dialog).toContainText('Hannah Cole is told in their notifications.');
  const along = dialog.getByRole('checkbox', { name: 'Hand over its open task too' });
  await expect(along).toBeChecked();
  await shot(page, 'fd2-handover');
  await dialog.getByRole('button', { name: 'Hand over' }).click();
  await expect(page.getByText('Hannah Cole has Ice machine, Sixth Street now')).toBeVisible({ timeout: 12_000 });
  const of = async (id: number) => (await request.get(`/api/records/task/${id}`).then(r => r.json()))['owner_id.name'];
  await expect.poll(() => of(task.id)).toBe('Hannah Cole');
  // Hannah's bell says the deal is hers.
  await page.context().addCookies([{ name: 'llocal_dev_as', value: '6', url: test.info().project.use.baseURL! }]);
  const bell = await page.request.get('/api/notifications').then(r => r.json());
  expect(JSON.stringify(bell)).toContain('Ice machine, Sixth Street');
});

test('where a customer wrote last: a view of the list, marked on its rows, and a line on Home', async ({ page }) => {
  await asSam(page);
  await page.goto('/');
  const line = page.locator('.h3-wait a').filter({ hasText: /waits? on your reply/ }).first();
  await expect(line).toBeVisible();
  await shot(page, 'fd2-home-waiting');
  await line.click();
  await expect(page.getByRole('navigation', { name: 'Views' }).getByRole('link', { name: 'Waiting for reply' })).toHaveAttribute('aria-current', 'true');
  const row = page.locator(phone() ? '.plist li' : '.dt tbody tr').first();
  await expect(row.locator('.wt')).toContainText(/Waits \d+[mhd]/);
  await shot(page, 'fd2-list-waiting');
  await row.locator('a').first().click();
  await expect(page.getByText('Lead time on the order')).toBeVisible();
  await shot(page, 'fd2-record-waiting');
});

test('the demo’s salespeople have a practice mailbox, and a deal’s To suggests its person', async ({ page }) => {
  await asSam(page);
  await page.goto('/o/opportunity');
  await page.getByRole('navigation', { name: 'Views' }).getByRole('link', { name: 'Mine' }).click();
  await page.locator(phone() ? '.plist li a' : '.dt tbody tr a').first().click();
  await expect(page.getByRole('heading', { level: 1 })).toBeVisible();
  if (phone()) { await page.getByRole('button', { name: 'Write a note' }).click(); await page.getByRole('radio', { name: 'Write an email' }).click(); }
  else await page.getByRole('button', { name: 'Write an email', exact: true }).click();
  await expect(page.getByText('No mailbox connected')).toHaveCount(0);
  await expect(page.getByText('Practice', { exact: true }).first()).toBeVisible();
  await expect(page.locator('.ml-row').first().locator('.ml-c').first()).toBeVisible();
  await shot(page, 'fd2-mail-practice');
});
