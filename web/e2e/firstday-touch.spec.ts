import { APIRequestContext, BrowserContext, Locator, Page, expect, test } from '@playwright/test';
import { hold, phone, shot } from './kit';

// What a third round of salespeople new to the CRM ran into: things that moved under the
// finger (the More menu, the filter sheet, a list read again under a press, a ticked task, a
// column added), a quiet screen that left them guessing, and what someone from Salesforce
// looked for. What a test makes it takes away again.

const people = ['Maya Okafor', 'Tom Lindqvist', 'Sam Idowu', 'Luis Ortega', 'Priya Shah', 'Kai Wen', 'Hannah Cole', 'Ana Brandt'];
const as = (context: BrowserContext, name: string) => context.addCookies([{ name: 'llocal_dev_as', value: String(people.indexOf(name)), url: test.info().project.use.baseURL! }]);
const mine: [string, number][] = [];
test.afterEach(async ({ request }) => {
  for (const [object, id] of mine.splice(0).reverse()) await request.delete(`/api/records/${object}/${id}`);
});
async function make(request: APIRequestContext, object: string, values: Record<string, unknown>) {
  const rec = await request.post(`/api/records/${object}`, { data: { values } }).then(r => r.json());
  mine.push([object, rec.id]);
  return rec;
}
const rows = (page: Page) => page.locator(phone() ? '.plist li' : '.dt tbody tr');
const views = (page: Page) => page.getByRole('navigation', { name: 'Views' });
/** More, wherever it stands: the bar's end on a computer, the dock's last on a phone. */
async function more(page: Page) {
  await page.locator(phone() ? 'nav.dock' : 'nav.top-b').getByRole('button', { name: 'More' }).click();
  const menu = page.locator('.cpop:popover-open').filter({ has: page.getByRole('menuitem', { name: 'Recycle Bin' }) });
  await expect(menu).toBeVisible();
  return menu;
}
const words = async (menu: Locator) => (await menu.getByRole('menuitem').allInnerTexts()).map(w => w.replace(/\s+/g, ' ').trim());

test('More keeps one order in every app, and a place of another app says which', async ({ page, context }) => {
  await as(context, 'Tom Lindqvist');
  await page.goto('/');
  let menu = await more(page);
  const sales = await words(menu);
  // The places every app shares come in the design's order, and in the same place, wherever the person is.
  const shared = ['Forecast', 'Calendar', 'Campaigns', 'Products', 'Price Books'];
  expect(sales.filter(w => shared.includes(w))).toEqual(shared);
  expect(sales).toContain('Cases In Service');
  await shot(page, 'fd3-more-sales');
  await page.keyboard.press('Escape');
  menu = await more(page);
  expect(await words(menu)).toEqual(sales);
  await page.keyboard.press('Escape');
  await expect(menu).toBeHidden();
  await page.getByRole('button', { name: /^App:/ }).click();
  await page.getByRole('menuitem', { name: 'Service', exact: true }).click();
  menu = await more(page);
  const service = await words(menu);
  expect(service.filter(w => shared.includes(w))).toEqual(shared);
  expect(service).toContain('Opportunities In Sales');
  // On a phone, where the dock leaves different tabs in each app, the shared places stand first: the same rows in both.
  if (phone()) expect(service.slice(0, shared.length)).toEqual(sales.slice(0, shared.length));
  await shot(page, 'fd3-more-service');
  await page.keyboard.press('Escape');
  await expect(menu).toBeHidden();
  await page.getByRole('button', { name: /^App:/ }).click();
  await page.getByRole('menuitem', { name: 'Sales', exact: true }).click();
});

test('opening another app’s object from More says the app changed, and Undo goes back', async ({ page, context }) => {
  await as(context, 'Tom Lindqvist');
  await page.goto('/');
  await expect(page.getByRole('button', { name: 'App: Sales' })).toBeVisible();
  const menu = await more(page);
  await menu.getByRole('menuitem', { name: /^Cases/ }).click();
  await expect(page).toHaveURL(/\/o\/case/);
  const told = page.locator('.toast').filter({ hasText: 'Switched to Service to open Cases' });
  await expect(told).toBeVisible();
  await expect(page.getByRole('button', { name: 'App: Service' })).toBeVisible();
  await shot(page, 'fd3-switched');
  await told.getByRole('button', { name: 'Undo' }).click();
  await expect(page).toHaveURL(/\/$/);
  await expect(page.getByRole('button', { name: 'App: Sales' })).toBeVisible();
});

test('the filter sheet keeps its acts and its edge where they are while what it holds changes', async ({ page, context }) => {
  test.skip(!phone(), 'a computer’s filters are chips in a row');
  await as(context, 'Sam Idowu');
  await page.goto('/o/opportunity');
  await views(page).getByRole('link', { name: 'Mine' }).click();
  await expect(rows(page).first()).toBeVisible();
  // In the view's own order, with no way to sort it yet: picking a field is what adds one.
  await page.goto(page.url() + '&s=');
  await expect(rows(page).first()).toBeVisible();
  await page.getByRole('button', { name: 'Filter', exact: true }).click();
  const sheet = page.getByRole('dialog', { name: 'Filters' });
  await expect(sheet).toBeVisible();
  await sheet.evaluate(el => Promise.all(el.getAnimations().map(a => a.finished)));
  const where = async () => ({ edge: Math.round((await sheet.boundingBox())!.y), add: await sheet.getByRole('button', { name: 'Add filter' }).boundingBox(), done: await sheet.getByRole('button', { name: 'Done' }).boundingBox(), sort: await sheet.getByLabel('Sort by').boundingBox() });
  const was = await where();
  await sheet.getByRole('button', { name: 'Open only' }).tap();
  await expect(sheet.getByRole('button', { name: /^Change the filter Stage Open/ })).toBeVisible();
  expect(await where()).toEqual(was);
  await sheet.getByLabel('Sort by').selectOption({ label: 'Amount' });
  await expect(sheet.getByRole('radio', { name: 'Largest first' })).toBeVisible();
  expect(await where()).toEqual(was);
  await shot(page, 'fd3-filter-sheet');
  await sheet.getByRole('button', { name: /^Remove the filter Stage Open/ }).tap();
  await expect(sheet.getByRole('button', { name: 'Open only' })).toBeVisible();
  expect(await where()).toEqual(was);
});

test('a press opens the record that was under the finger when it began, even if the list changes under it', async ({ page, context }) => {
  test.skip(!phone(), 'a mouse’s press that ends on another row is no click at all, by the browser’s own rule');
  await as(context, 'Sam Idowu');
  await page.goto('/o/opportunity');
  await views(page).getByRole('link', { name: 'All' }).click();
  await expect(rows(page).nth(4)).toBeVisible();
  // Mine is read slowly: the rows of All stand, faded, until its own come.
  const release = await hold(page, /\/api\/records\/opportunity\?/);
  await views(page).getByRole('link', { name: 'Mine' }).click();
  await expect(page.locator('crm-table.reading')).toBeAttached();
  const third = rows(page).nth(2), name = await third.locator('a b').innerText(), id = Number(await third.getAttribute('data-row'));
  const box = (await third.locator('a').boundingBox())!, x = box.x + box.width / 2, y = box.y + box.height / 2;
  await page.waitForTimeout(250);
  await shot(page, 'fd3-list-reading');
  const touch = await page.context().newCDPSession(page);
  await touch.send('Input.dispatchTouchEvent', { type: 'touchStart', touchPoints: [{ x, y }] });
  await release();
  await expect(page.locator('crm-table.reading')).toHaveCount(0);
  await expect(rows(page).nth(2).locator('a b')).not.toHaveText(name);
  await touch.send('Input.dispatchTouchEvent', { type: 'touchEnd', touchPoints: [] });
  await expect(page).toHaveURL(new RegExp(`/o/opportunity/${id}$`));
  await expect(page.getByRole('heading', { level: 1 })).toHaveText(name);
});

test('a task ticked on Home keeps its row, drawn done, and Undo is offered', async ({ page, context }) => {
  await as(context, 'Maya Okafor');
  await page.goto('/');
  const today = page.locator('.h3-today');
  const first = 'Follow up on the proposal', tick = today.getByRole('button', { name: `Done: ${first}` });
  await expect(tick).toBeVisible();
  const order = async () => (await today.locator('li .ag b').allInnerTexts());
  const before = await order();
  await tick.click();
  const row = today.locator('li', { hasText: first });
  await expect(row).toHaveClass(/isdone/);
  expect(await order()).toEqual(before);
  const told = page.locator('.toast').filter({ hasText: `Done: ${first}` });
  await expect(told).toBeVisible();
  await shot(page, 'fd3-home-ticked');
  await told.getByRole('button', { name: 'Undo' }).click();
  await expect(row).not.toHaveClass(/isdone/);
  expect(await order()).toEqual(before);
});

test('a task ticked on Tasks keeps its row, drawn done, until the page is left', async ({ page, context }) => {
  await as(context, 'Maya Okafor');
  await page.goto('/tasks');
  const subjects = () => page.locator('.tk-list .tk-row .tk-t .s').allInnerTexts();
  // A task whose deal may go without a next step: one that is its Negotiation's last would be refused by the demo's own rule.
  const name = 'Follow up on the proposal', open = page.getByRole('button', { name: `Done: ${name}` });
  await expect(open).toBeVisible();
  const before = await subjects();
  await open.click();
  const told = page.locator('.toast').filter({ hasText: `Done: ${name}` });
  await expect(told).toBeVisible();
  expect(await subjects()).toEqual(before);
  await shot(page, 'fd3-tasks-ticked');
  // Once the toast has gone the tick is kept, and the row is still where it was.
  await expect(told).toBeHidden({ timeout: 10_000 });
  const again = page.getByRole('button', { name: `Not done: ${name}` });
  await expect(again).toBeVisible();
  expect(await subjects()).toEqual(before);
  await again.click();
  await expect(page.getByRole('button', { name: `Done: ${name}` })).toBeVisible();
});

test('a column added keeps every column whole, its head with it, however the table scrolls', async ({ page, context }) => {
  test.skip(phone(), 'a phone’s list has no columns');
  await as(context, 'Sam Idowu');
  await page.goto('/o/opportunity');
  await views(page).getByRole('link', { name: 'Mine' }).click();
  await expect(rows(page).first()).toBeVisible();
  await page.getByRole('button', { name: 'Columns' }).click();
  for (const field of ['Next step', 'Probability', 'Forecast category', 'Lead source', 'Created']) {
    await page.getByRole('button', { name: 'Add a column' }).click();
    await page.getByRole('menuitem', { name: field, exact: true }).click();
    await expect(page.locator(`.dt thead th[data-f]`).filter({ hasText: field })).toBeAttached();
  }
  const whole = () => page.locator('.sheet').evaluate(async sheet => {
    await new Promise(r => setTimeout(r, 400));
    const heads = [...sheet.querySelectorAll<HTMLElement>('thead th')], name = heads.find(h => !h.classList.contains('c-check'))!, edge = name.getBoundingClientRect().right;
    return heads.filter(h => !h.classList.contains('c-check') && h !== name).map(h => h.getBoundingClientRect()).filter(r => r.left < edge - 1 && r.right > edge + 1).length;
  });
  expect(await whole()).toBe(0);
  // Scrolled along to the column added, the names cast an edge over the columns gone under them.
  await expect(page.locator('.sheet')).toHaveClass(/along/);
  await expect(page.locator('.dt thead th.c-check + th')).not.toHaveCSS('box-shadow', 'none');
  await shot(page, 'fd3-columns-added');
  await page.locator('.sheet').evaluate(sheet => sheet.scrollBy({ left: 37 }));
  expect(await whole()).toBe(0);
  await page.getByRole('button', { name: 'Columns' }).click();
  expect(await whole()).toBe(0);
  await expect(page.locator('.dt thead th[data-f=account_id]')).toBeAttached();
});

const found = async (page: Page, object: string, name: string) =>
  (await page.request.get(`/api/records/${object}?scope=all&limit=20&q=${encodeURIComponent(name)}`).then(r => r.json())).records.find((r: { name: string }) => r.name === name) as { id: number };
const visit = async (page: Page, object: string, id: number) => { await page.goto(`/o/${object}/${id}`); await expect(page.getByRole('heading', { level: 1 })).toBeVisible(); };
const stages = async (page: Page) => new Map<string, number>((await page.request.get('/api/catalog').then(r => r.json())).pipelines.flatMap((p: { stages: { name: string; id: number }[] }) => p.stages.map(s => [s.name, s.id])));

test('Home says whose target it is, and a manager sees his team’s beside his own', async ({ page, context }) => {
  await as(context, 'Tom Lindqvist');
  await page.goto('/');
  const won = page.locator(phone() ? '.h3-kpi' : '.h3-side').filter({ hasText: 'Won this quarter' });
  await expect(won).toContainText(/of your \$[\d.]+[KM]? target/);
  await expect(won).toContainText(/Your team: \$[\d.,]+[KM]? of/);
  await won.evaluate(e => e.scrollIntoView({ block: 'center' }));
  await shot(page, 'fd3-home-targets');
  await as(context, 'Sam Idowu');
  await page.goto('/');
  await expect(won).toContainText(/of your \$[\d.]+[KM]? target/);
  await expect(won).not.toContainText('Your team');
});

test('a saved view says whose records it holds, changed there; the Owner column can be added to Mine', async ({ page, context }) => {
  await as(context, 'Sam Idowu');
  await page.goto('/o/opportunity');
  await views(page).getByRole('link', { name: 'Mine' }).click();
  await expect(rows(page).first()).toBeVisible();
  // The lit Mine says it: no chip says it again.
  await expect(page.getByRole('button', { name: /^Whose records:/ })).toHaveCount(0);
  if (!phone()) {
    await page.getByRole('button', { name: 'Columns' }).click();
    await page.getByRole('button', { name: 'Add a column' }).click();
    await page.getByRole('menuitem', { name: 'Owner', exact: true }).click();
    await expect(page.locator('.dt thead th[data-f=owner_id]')).toBeVisible();
    await expect(rows(page).first().locator('td[data-f=owner_id]')).toContainText('Sam Idowu');
    await page.getByRole('button', { name: 'Columns' }).click();
  }
  await views(page).getByRole('link', { name: /more/ }).click();
  await page.getByRole('menuitem', { name: 'My pipeline' }).click();
  const whose = page.getByRole('button', { name: 'Whose records: Mine. Change' });
  await expect(whose).toBeVisible();
  await expect(whose).toContainText('Mine');
  await shot(page, 'fd3-view-whose');
  await whose.click();
  await page.getByRole('menuitem', { name: 'Everyone’s' }).click();
  await expect(page).toHaveURL(/scope=all/);
  await expect(page.getByRole('button', { name: 'Whose records: Everyone’s. Change' })).toBeVisible();
  await expect(page.getByRole('button', { name: 'Save as new' })).toBeVisible();
  // On a phone the chips have a row of their own: none runs under New.
  if (phone()) expect(await page.locator('.fchips').evaluate(e => e.scrollWidth <= e.clientWidth + 1)).toBe(true);
});

test('open is said once: no Open only beside a stage that is open', async ({ page }) => {
  test.skip(phone(), 'a phone’s filters are in a sheet, said once by the same rule');
  const stage = await stages(page);
  const at = (filters: object[]) => page.goto(`/o/opportunity?scope=all&f=${encodeURIComponent(JSON.stringify(filters))}`);
  await at([{ field: 'stage_id', op: 'in', value: [stage.get('Negotiation')] }]);
  await expect(rows(page).first()).toBeVisible();
  await expect(page.getByRole('button', { name: 'Open only' })).toHaveCount(0);
  await shot(page, 'fd3-open-once');
  await at([{ field: 'stage_id', op: 'in', value: [stage.get('Negotiation'), stage.get('Closed Won')] }]);
  await expect(rows(page).first()).toBeVisible();
  await expect(page.getByRole('button', { name: 'Open only' })).toBeVisible();
});

test('a deal won wears the colour of done on its path', async ({ page, request }) => {
  test.skip(phone(), 'a phone draws the stage as its card, with the green bar of won');
  const stage = await stages(page);
  const deal = await make(request, 'opportunity', { name: 'Ice machine, Grange Hall', amount: 840000, stage_id: stage.get('Closed Won'), close_date: '2026-11-02' });
  await visit(page, 'opportunity', deal.id);
  const path = page.getByRole('list', { name: 'Path' });
  await expect(path).toHaveClass(/won/);
  await expect(path.locator('.ps.closing .ps-b')).toHaveCSS('color', 'rgb(22, 121, 74)');
  await shot(page, 'fd3-won-path', false);
});

test('marks say what they are: the kinds over a timeline, a task’s kind, products’ amount, quiet, the later beside Send', async ({ page }) => {
  const walk = await found(page, 'opportunity', 'Walk-in cooler replacement');
  await visit(page, 'opportunity', walk.id);
  const kinds = page.getByRole('group', { name: 'Show only' });
  for (const word of ['Notes', 'Mail', 'Calls', 'Meetings', 'Tasks', 'Changes']) await expect(kinds.getByRole('button', { name: word, exact: true })).toContainText(word);
  // A task says its kind in words beside the glyph its node draws.
  await expect(page.getByRole('list', { name: 'Next', exact: true }).locator('.tl-k').first()).toHaveText('Call');
  await expect(page.locator('button.hd-amt.from').filter({ visible: true }).first()).toContainText('from products');
  await shot(page, 'fd3-timeline-kinds');
  const oven = await found(page, 'opportunity', 'Deck oven upgrade');
  await visit(page, 'opportunity', oven.id);
  const quiet = page.locator('button.quietb').filter({ visible: true }).first();
  if (await quiet.count()) {
    await quiet.click();
    await expect(page.getByRole('dialog', { name: 'Quiet' })).toContainText(/No call, mail, meeting or note for \d+d\. At this stage a deal stalls after 14 days\./);
    await shot(page, 'fd3-quiet');
    await page.keyboard.press('Escape');
  }
  // The chevron joined to Send says what it does; a practice mailbox says where its mail goes.
  if (phone()) { await page.getByRole('button', { name: 'Write a note' }).click(); await page.getByRole('radio', { name: 'Write an email' }).click(); }
  else await page.getByRole('button', { name: 'Write an email', exact: true }).click();
  const form = page.getByRole('form', { name: 'Email' });
  await expect(form.getByRole('button', { name: 'Send later' })).toContainText('Later');
  await expect(form.locator('.ml-from')).toContainText(/Practice\s*goes to nobody/);
  await shot(page, 'fd3-composer-foot');
  await form.getByRole('button', { name: 'Cancel' }).click();
});

test('an account’s history is its people’s and deals’ too, each line naming where it came from, and its own on a press', async ({ page }) => {
  const group = await found(page, 'account', 'Brightwater Hotel Group');
  await visit(page, 'account', group.id);
  const earlier = page.getByRole('list', { name: 'Earlier' });
  await expect(earlier.locator('.via').first()).toBeVisible();
  await expect(earlier).toContainText('Walk-in cooler replacement');
  await expect(earlier).toContainText('Harbor Street is on the Gold service plan');
  await shot(page, 'fd3-account-history');
  await page.getByRole('button', { name: 'This account only' }).click();
  await expect(page.getByRole('button', { name: 'This account only' })).toHaveAttribute('aria-pressed', 'true');
  await expect(earlier).toContainText('Harbor Street is on the Gold service plan');
  await expect(earlier.locator('.via')).toHaveCount(0);
  await shot(page, 'fd3-account-own');
});

test('a hand-over is undone from its toast, and nothing is handed', async ({ page, context }) => {
  await as(context, 'Sam Idowu');
  const deal = await page.request.post('/api/records/opportunity', { data: { values: { name: 'Ice machine, Seventh Street', stage_id: (await stages(page)).get('Qualification'), close_date: '2027-02-01' } } }).then(r => r.json());
  mine.push(['opportunity', deal.id]);
  await visit(page, 'opportunity', deal.id);
  // A phone's stage card says the stage's whole name beside Complete.
  if (phone()) expect(await page.locator('.pm-st>span').evaluate(e => e.scrollWidth <= e.clientWidth + 1)).toBe(true);
  await page.locator('button.hd-own').filter({ visible: true }).first().click();
  await page.keyboard.type('Hann');
  await page.getByRole('option', { name: 'Hannah Cole' }).click();
  await page.getByRole('dialog').getByRole('button', { name: 'Hand over' }).click();
  const told = page.locator('.toast').filter({ hasText: 'Handed to Hannah Cole' });
  await expect(told.getByRole('button', { name: 'Undo' })).toBeVisible();
  await shot(page, 'fd3-handed-undo');
  await told.getByRole('button', { name: 'Undo' }).click();
  await expect(page.locator('.hd-own').filter({ visible: true }).first()).toContainText('Sam Idowu');
  await page.waitForTimeout(7000);
  expect((await page.request.get(`/api/records/opportunity/${deal.id}`).then(r => r.json()))['owner_id.name']).toBe('Sam Idowu');
  await expect(page).toHaveURL(new RegExp(`/o/opportunity/${deal.id}$`));
});

test('Export says it writes a spreadsheet as CSV before it starts', async ({ page }) => {
  test.skip(phone(), 'Export is on a computer');
  await page.goto('/o/opportunity');
  await expect(rows(page).first()).toBeVisible();
  await expect(page.getByRole('button', { name: /^Export .*to CSV$/ })).toContainText(/Export [\d,]+ as CSV/);
});

test('every salesperson and the manager has a day: today’s call, one overdue, a deal closing soon, and someone waiting', async ({ page, context }) => {
  for (const [who, waits] of [['Hannah Cole', true], ['Ana Brandt', false], ['Tom Lindqvist', true]] as const) {
    await as(context, who);
    await page.goto('/');
    const today = page.locator('.h3-today');
    await expect(today.locator('li .ag').first()).toBeVisible();
    await expect(page.locator('.h3-hero crm-late').first()).toBeVisible();
    if (waits) await expect(page.locator('.h3-wait')).toContainText(/waits? on your reply/);
    await shot(page, `fd3-day-${who.split(' ')[0].toLowerCase()}`);
    await page.goto('/o/opportunity');
    await views(page).getByRole('link', { name: 'Mine' }).click();
    await expect(rows(page).nth(10)).toBeVisible();
  }
  // Ana has no mailbox: her customer left a voicemail, and the call back is hers to make.
  await as(context, 'Ana Brandt');
  await page.goto('/tasks');
  await expect(page.getByRole('link', { name: 'Call back about the lead time' })).toBeVisible();
});

test('the bell’s duplicates line says what waits and what to do', async ({ page }) => {
  await page.goto('/');
  await expect(async () => {
    await page.locator('button.bell').click();
    await expect(page.getByRole('link', { name: /possible duplicates to check/ })).toBeVisible({ timeout: 2000 });
  }).toPass();
  await shot(page, 'fd3-bell-duplicates');
});

test('a lead’s status reads as a control on a phone, and an account’s call says whom it calls', async ({ page }) => {
  test.skip(!phone(), 'a computer draws the path and the head’s own Call');
  const lead = await make(page.request, 'lead', { first_name: 'Odile', last_name: 'Ferraro', company: 'Ferraro Kitchen', status: 'New' });
  await visit(page, 'lead', lead.id);
  await expect(page.getByRole('button', { name: /^New\. Move to another$/ })).toHaveCSS('box-shadow', /inset/);
  await shot(page, 'fd3-lead-status');
  const lodge = await found(page, 'account', 'Brightwater Hotel Group');
  await visit(page, 'account', lodge.id);
  const bar = page.locator('.actbar'), worded = bar.locator('.rbtn.worded');
  await expect(worded).toHaveAccessibleName('Call Brightwater Hotel Group');
  await expect(worded).toHaveText('Main line', { useInnerText: true });
  // The note field, the main line and the contact's call sit side by side, each whole.
  await expect(bar.locator('.btn.primary')).toHaveText('Call Dana');
  const [n, w, p] = await Promise.all([bar.locator('.notef'), worded, bar.locator('.btn.primary')].map(l => l.boundingBox()));
  expect(n!.x + n!.width).toBeLessThanOrEqual(w!.x);
  expect(w!.x + w!.width).toBeLessThanOrEqual(p!.x);
  expect(w!.height).toBeLessThan(56);
  for (const l of [bar.locator('.notef .nf-s'), worded.locator('.rb-s'), bar.locator('.btn.primary')]) expect(await l.evaluate(e => e.scrollWidth <= e.clientWidth + 1)).toBe(true);
  await shot(page, 'fd3-account-call');
});

test('a phone’s week says how many more tasks a day holds, and the day chosen lists them', async ({ page }) => {
  test.skip(!phone(), 'a computer’s week writes its tasks in each day’s head');
  await page.goto('/calendar?view=week');
  const strip = page.getByRole('group', { name: 'Days' });
  await expect(strip).toBeVisible();
  const busy = strip.locator('button').filter({ has: page.locator('.cal-tk i') }).first();
  if (await busy.count()) {
    await busy.click();
    await expect(page.locator('.cal-tasks').filter({ visible: true }).first()).toBeVisible();
  }
  await shot(page, 'fd3-week-tasks');
});
