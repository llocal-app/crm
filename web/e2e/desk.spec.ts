import { APIRequestContext, Browser, BrowserContext, Page, expect, test } from '@playwright/test';
import { frozen, hold, now, phone, shot } from './kit';

// The support desk: the queue, a case with its conversation and reply dock, and what two
// agents see of each other. An agent clears a queue here without thinking about the tool, so
// each test is a piece of that day. The demo's desk is one world (seed_test.go): its customers
// are each one contact at their account, with the cases they have had. A case a test makes is
// one more of theirs, called in or mailed by one of them, made by Maya as the desk's phone and
// mail would and taken away when the test ends; the demo's own cases are only read.

// The browser reads the time from the CRM's clock, as the CRM itself does.
frozen();

const base = () => test.info().project.use.baseURL!;
const LUIS = 3, KAI = 5;
const as = (context: BrowserContext, who: number) => context.addCookies([{ name: 'llocal_dev_as', value: String(who), url: base() }]);
const strip = (link: string) => link.replace(/^https?:\/\/[^/]+/, '');
const rows = (page: Page) => page.locator(phone() ? '.dq-rows > li.dq-case' : '.dq tbody tr:not(.dq-band)');
const bands = (page: Page) => page.locator(phone() ? '.dq-rows > li.dq-bandp' : '.dq tbody tr.dq-band').locator('.dq-bl');
const said = (page: Page) => page.getByRole('log', { name: 'Conversation' });
const box = (page: Page, kind: 'Reply' | 'Internal note' = 'Reply') => page.getByRole('textbox', { name: kind, exact: true });
/** The status a send submits as: one press on a computer, where each stands beside Send; on a phone, picked from the button's second half. */
async function submitAs(page: Page, status: string) {
  if (!phone()) return page.getByRole('radio', { name: `Submit as ${status}`, exact: true }).click();
  await page.getByRole('button', { name: /^Submit as / }).click();
  await page.getByRole('menuitem', { name: status, exact: true }).click();
}

/** Opened, a phone's dock stays on the bar and grows upward: the conversation keeps all the room above it, with no empty band between. */
async function onTheBar(page: Page) {
  const gap = async (a: string, b: string) => { const [x, y] = await Promise.all([page.locator(a).boundingBox(), page.locator(b).boundingBox()]); return x && y ? y.y - (x.y + x.height) : 999; };
  await expect.poll(() => gap('.dk', 'nav.dock').then(Math.abs), { message: 'the open dock stands on the bar' }).toBeLessThan(2);
  await expect.poll(() => gap('.cs-talk', '.dk'), { message: 'nothing but the conversation, and who else is writing, above the dock' }).toBeLessThan(72);
}

/** Every request a page makes of the CRM while a test watches it, with those that failed; and that nothing scrolls sideways. */
function watch(page: Page) {
  const failed: string[] = [];
  page.on('response', r => { if (r.status() >= 400 && /\/api\//.test(r.url())) failed.push(`${r.status()} ${r.request().method()} ${r.url()}`); });
  return async () => {
    expect(failed, 'no request failed').toEqual([]);
    expect(await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth), 'nothing scrolls sideways').toBeLessThanOrEqual(0);
  };
}

interface Own { contact: any; kase: any }
const made: { admin: APIRequestContext; own: Own[]; macros: number[] } = { admin: undefined as never, own: [], macros: [] };
let tier1 = 0, tier2 = 0;
/** Maya, who makes what a test needs and takes it away. */
async function maya(browser: Browser) {
  made.admin = (await browser.newContext({ baseURL: base() })).request;
  const teams = (await made.admin.get('/api/records/team?fields=name&limit=50').then(r => r.json())).records;
  tier1 = teams.find((t: any) => t.name === 'Tier 1').id;
  tier2 = teams.find((t: any) => t.name === 'Tier 2').id;
  return made.admin;
}
/** Who rang or wrote about each case, and what they said: each of the demo's customers has one such day, and no two tell one story. */
const told: Record<string, [who: string, said: string]> = {
  'Dish machine floods the floor': ['Wade Vance', 'Water pours from under the dish machine on every cycle. The dish room floor is flooded.'],
  'Slicer blade guard cracked': ['Mei Tanaka', 'The guard on the slicer cracked when it was cleaned last night. We stopped using it.'],
  'Combi oven stuck on E-34': ['Carla Mendes', 'It shows E-34 after every cleaning cycle and will not start. Four hundred lunches come out of it tomorrow.'],
  'Rinse arm will not turn': ['Jules Park', 'The top rinse arm in the glass washer has stopped spinning. Pint glasses come out with soap on them.'],
  'Hood fan rattles': ['Owen Brandt', 'The hood fan over the fryers rattles on high and smells hot after an hour.'],
  'Blast chiller stops mid-cycle': ['Dana Reyes', 'The blast chiller stops halfway through a cycle and says the door is open. It is shut.'],
  'Steam table not holding heat': ['Hank Sorensen', 'The steam table on the lunch line drops to 120°F within an hour of service starting.'],
  'Steamer will not build pressure': ['Priya Nair', 'The steamer on the banquet line runs but never gets up to pressure.'],
  'Steamer still slow': ['Priya Nair', 'Following up: still no pressure this morning, and the banquet is at noon.'],
  'Griddle heats unevenly': ['Ines Halvorsen', 'The left side of the griddle is much cooler than the right.'],
  'Mixer bowl will not lock': ['Theo Abbott', 'The bowl on the 20-quart mixer will not lock in place since it was dropped.'],
  'Proofer will not hold humidity': ['Theo Abbott', 'The proofer drops to 40% humidity overnight and the morning dough skins over.'],
  'Fryer pilot goes out mid-service': ['Pia Price', 'The pilot on the right fryer goes out every hour or so. We relight it and it holds for a while.'],
  'Fryer basket hinge snapped': ['Marcus Lee', 'A basket hinge snapped off during the lunch rush. Can you send a new basket?'],
  'Fryer oil gauge reads empty': ['Rosa Silva', 'The oil gauge on fryer two reads empty although the vat is full.'],
};
/** Where each of them works: a name alone may be someone else's too. */
const works: Record<string, string> = {
  'Wade Vance': 'Summit Senior Living', 'Mei Tanaka': 'Maple & Rye', 'Carla Mendes': 'St. Anne’s Hospital', 'Jules Park': 'Copper Kettle Brewing', 'Owen Brandt': 'Elm Street Bistro',
  'Dana Reyes': 'Brightwater Hotel Group', 'Hank Sorensen': 'Riverside School District', 'Priya Nair': 'Brightwater Hotel Group', 'Ines Halvorsen': 'Bridger Bowl Lodge', 'Theo Abbott': 'Blue Door Bakery',
  'Pia Price': 'Northgate Food Court', 'Marcus Lee': 'Brightwater Hotel Group', 'Rosa Silva': 'Tidewater Seafood',
};
/** One of the demo's customers, by name: the contact Sales and the desk both know, at their account. The one the desk writes to has the address their company's mail has. */
async function customer(name: string) {
  const found = (await made.admin.get(`/api/records/contact?q=${encodeURIComponent(name)}&fields=name,email,account_id&limit=20`).then(r => r.json())).records
    .filter((c: any) => c.name === name && c['account_id.name'] === works[name] && String(c.email).startsWith(name.toLowerCase().replace(' ', '.')));
  expect(found, `${name} is one contact at ${works[name]}`).toHaveLength(1);
  return found[0];
}
/** A case one of the customers called in, filed under their account and given to a team with nobody on it yet, as the desk's mail gives one. */
async function ownCase(subject: string, more: Record<string, unknown> = {}): Promise<Own> {
  const contact = await customer(told[subject][0]);
  const kase = await made.admin.post('/api/records/case', { data: { values: { subject, contact_id: contact.id, account_id: contact.account_id, description: told[subject][1], origin: 'Phone', owner_id: null, owner_team_id: tier1, ...more } } }).then(r => r.json());
  const own = { contact, kase };
  made.own.push(own);
  return own;
}
/** A case one of the customers mailed in through the demo's practice mailbox, as real mail would make it. */
async function mailedCase(subject: string): Promise<Own> {
  const contact = await customer(told[subject][0]);
  expect((await made.admin.post('/api/practice/mail', { data: { to: 'support@alderwoodkitchen.example', from: contact.email, name: contact.name, subject, text: told[subject][1] } })).ok()).toBe(true);
  const filter = encodeURIComponent(JSON.stringify([{ field: 'subject', op: '=', value: subject }]));
  let kase: any;
  await expect.poll(async () => {
    await made.admin.post('/api/work', { data: {} });
    return (kase = (await made.admin.get(`/api/records/case?filter=${filter}&fields=number,subject,contact_id,account_id,origin,stage_id`).then(r => r.json())).records[0])?.id;
  }, { timeout: 20_000 }).toBeTruthy();
  const own = { contact, kase };
  made.own.push(own);
  return own;
}
test.afterEach(async () => {
  for (const o of made.own.splice(0)) await made.admin.delete(`/api/records/case/${o.kase.id}`);
  for (const m of made.macros.splice(0)) await made.admin.delete(`/api/macros/${m}`);
});
const caseNow = (id: number) => made.admin.get(`/api/records/case/${id}`).then(r => r.json());
const talk = (id: number) => made.admin.get(`/api/cases/${id}/conversation`).then(r => r.json()).then(t => t.items as any[]);

test('the queue: five views with their counts, the cases in bands by their clocks, a breach, take without opening, many at once', async ({ page, context, browser }) => {
  await maya(browser);
  const one = await ownCase('Dish machine floods the floor', { priority: 'Urgent' });
  const two = await ownCase('Slicer blade guard cracked', { priority: 'High' });
  await as(context, LUIS);
  const clean = watch(page);
  const release = await hold(page, /\/api\/cases/);
  await page.goto('/o/case?view=mine');
  await expect(page.getByRole('status', { name: 'Loading' })).toBeVisible();
  // What waits holds the shape of what is coming: every tab, Held mail among them once it has been seen, and the filled button's place.
  const views = page.getByRole('navigation', { name: 'Views' });
  await expect(views.locator('a:not(.dq-lvt)')).toHaveCount(await page.evaluate(() => localStorage.getItem('crm.desk.held')) === '1' ? 6 : 5);
  await expect(page.locator('.dq-nexts')).toBeVisible();
  const waiting = { tabs: (await views.boundingBox())!, next: (await page.locator('.dq-nexts').boundingBox())! };
  await shot(page, '21-desk-loading');
  await release();

  for (const v of ['Mine', 'Unassigned', 'All open', 'At risk', 'Recently solved']) await expect(views.getByRole('link', { name: new RegExp('^' + v) })).toBeVisible();
  await expect(rows(page).first()).toBeVisible();
  // Nothing moved as it came: the tabs and the filled button stand where their shapes stood.
  const next = (await page.getByRole('link', { name: 'Next case' }).boundingBox())!;
  expect(Math.abs((await views.boundingBox())!.y - waiting.tabs.y)).toBeLessThan(2);
  if (!phone()) expect(Math.abs(next.x + next.width - (waiting.next.x + waiting.next.width))).toBeLessThan(2);
  // Mine is the agent's own: no row says whose it is, and no column is headed Owner.
  await expect(rows(page).locator(phone() ? '.dq-l3 .av' : '.dq-o')).toHaveCount(0);
  if (!phone()) {
    await expect(page.locator('.dq thead th').filter({ hasText: /\S/ })).toHaveText(['Priority', 'Subject', 'Customer', 'Status', 'Time left']);
    await expect(page.locator('.dq thead th:visible').filter({ hasText: 'Time left' })).toBeVisible();
    // A new case is one press from the queue, as it was; it is not the filled button.
    await expect(page.locator('.viewbar-a').getByRole('button', { name: 'New' })).not.toHaveClass(/primary/);
    // Every case shown is ticked in one press.
    await page.getByRole('checkbox', { name: 'Select every case shown' }).check();
    await expect(page.getByRole('toolbar', { name: `${await rows(page).count()} selected` })).toBeVisible();
    await page.getByRole('button', { name: 'Clear the selection' }).click();
  }
  await expect(page.locator('.btn.primary:visible')).toHaveCount(1);
  await expect(page.getByRole('link', { name: 'Next case' })).toBeVisible();
  // The clock orders the queue into bands: what is late first, then the next four hours, later, and last what waits on a customer.
  const order = ['Late', 'Next 4 hours', 'Later', 'Pending and On hold'];
  const shown = (await bands(page).allInnerTexts()).map(b => b.replace(/\s*\d+$/, '').trim());
  expect(shown.length).toBeGreaterThanOrEqual(3);
  expect(shown).toEqual(order.filter(b => shown.includes(b)));
  expect(shown[0]).toBe('Late');
  expect(shown.at(-1)).toBe('Pending and On hold');
  // Each band counts its own, and together they are the view.
  expect((await bands(page).locator('.count').allInnerTexts()).reduce((n, c) => n + +c, 0)).toBe(await rows(page).count());
  // Every case under a promise shows its clock, and every time says what it is a time of: which promise, and how long.
  const clocks = rows(page).locator(phone() ? '.dq-l1 :is(.late, .sla)' : '.dq-tl :is(.late, .sla)');
  await expect(clocks).toHaveCount(await rows(page).count());
  await expect(clocks.first()).toHaveClass(/late/);
  for (const words of await clocks.allInnerTexts()) expect(words.trim()).toMatch(phone() ? /^(Reply|Solve)( in | late by |: .* left$)/ : /^(Reply|Solve)( in | late by |: .* left( · paused)?$)/);
  // A case someone has is never New, and each says the last words said on it, by the face of who said them.
  for (const status of await rows(page).locator('.st').allInnerTexts()) expect(status).not.toBe('New');
  await expect(rows(page).locator('.dq-said')).toHaveCount(await rows(page).count());
  const cooler = rows(page).filter({ hasText: 'Walk-in cooler alarm keeps sounding' });
  await expect(cooler.locator('.dq-said')).toContainText('Thanks Rosa. That gap is the gasket.');
  await expect(cooler.locator('.dq-said .av')).toHaveAttribute('title', 'Kai Wen');
  // When they were said is on the line, not behind it.
  await expect(cooler.locator('.dq-said time')).toHaveText(/\S/);
  // Urgent is an ink edge down its row, seen without reading.
  const urgent = rows(page).filter({ hasText: 'Walk-in freezer reads 20°F' });
  expect(await urgent.locator(phone() ? ':scope' : 'td:first-child').first().evaluate(e => getComputedStyle(e).boxShadow)).toMatch(/inset/);
  // The view ends, and says what it held.
  await expect(page.locator('.dq-end')).toHaveText('All caught up after these');
  if (phone()) {
    // A phone's row keeps what the computer's does: the clock on its first line, its status, and its title whole to two lines.
    await expect(rows(page).locator('.dq-l3 app-status')).toHaveCount(await rows(page).count());
    for (const row of await rows(page).all()) expect(await row.locator('.dq-l1 b').evaluate(b => b.scrollHeight <= b.clientHeight + 1 && b.scrollWidth <= b.clientWidth + 1), 'a title is not cut').toBe(true);
  }
  await shot(page, '21-desk');

  // A breach shows: what ran out is first, with the late mark and by how much.
  await views.getByRole('link', { name: /^At risk/ }).click();
  // On a phone the tabs scroll under a fade at each edge, and the chosen one is brought to the middle, whole.
  if (phone()) {
    const centred = async () => { const on = (await views.locator('a.on').boundingBox())!, strip = (await views.boundingBox())!; return on.x >= strip.x + 16 && on.x + on.width <= strip.x + strip.width - 28 && Math.abs(on.x + on.width / 2 - (strip.x + strip.width / 2)) < 60; };
    await expect.poll(centred).toBe(true);
  }
  await expect(rows(page).first().locator('.late')).toContainText(/late/);
  await expect(page.locator('.dq-end')).toHaveText('Nothing else is late, or within four hours of it');
  await shot(page, '21-desk-breaching');

  // Unassigned: the team's cases with nobody on them. The customer spoke last, so each carries the dot; each is New.
  await views.getByRole('link', { name: /^Unassigned/ }).click();
  const row = rows(page).filter({ hasText: one.kase.subject });
  await expect(row).toBeVisible();
  if (!phone()) await expect(row.locator('.dq-o')).toContainText('Tier 1');
  await expect(row.locator('.dq-dot')).toBeVisible();
  await expect(row.locator('.pr')).toHaveAttribute('title', 'Urgent priority');
  // Read once the view has settled: a row the queue is still drawing from a moment before is not what the view holds.
  await expect.poll(async () => [...new Set(await rows(page).locator('.st').allInnerTexts())]).toEqual(['New']);
  await shot(page, '21-desk-unassigned');
  await row.getByRole('button', { name: 'Take' }).click();
  await expect(row).toHaveCount(0);
  // Taken, it is his and Open.
  expect([(await caseNow(one.kase.id))['owner_id.name'], (await caseNow(one.kase.id))['stage_id.name']]).toEqual(['Luis Ortega', 'Open']);

  // Recently solved says how each was rated, in the customer's word.
  await views.getByRole('link', { name: /^Recently solved/ }).click();
  await expect(rows(page).filter({ hasText: 'Glasses come out spotty' }).locator('.rated')).toHaveText('Good');
  await expect(rows(page).filter({ hasText: 'Gasket not in the box' }).locator('.rated')).toHaveText('Bad');
  await expect(bands(page)).toHaveCount(0);
  await shot(page, '21-desk-solved');

  if (!phone()) {
    // Assigned without opening, from the owner's own mark: given to Kai, it is Open, never New.
    await views.getByRole('link', { name: /^Unassigned/ }).click();
    const other = rows(page).filter({ hasText: two.kase.subject });
    await other.getByRole('button', { name: /^Owner: Tier 1/ }).click();
    await page.getByRole('menuitem', { name: 'Kai Wen' }).click();
    await expect(other).toHaveCount(0);
    expect([(await caseNow(two.kase.id))['owner_id.name'], (await caseNow(two.kase.id))['stage_id.name']]).toEqual(['Kai Wen', 'Open']);
    // Many at once: two ticked, and the dark bar sets both Pending.
    await views.getByRole('link', { name: /^All open/ }).click();
    // In a view of everyone's, whose each is is said under Owner: a face and its name; a team's square and name stand with Take.
    await expect(page.locator('.dq thead')).toContainText('Owner');
    await expect(rows(page).filter({ hasText: two.kase.subject }).locator('.dq-o')).toHaveText('KWKai Wen');
    await expect(rows(page).filter({ hasText: 'Fryer won’t light after cleaning' }).or(rows(page).filter({ hasText: "Fryer won't light after cleaning" })).getByRole('button', { name: 'Take' })).toBeVisible();
    for (const subject of [one.kase.subject, two.kase.subject]) await rows(page).filter({ hasText: subject }).getByRole('checkbox').check();
    await expect(page.getByRole('toolbar', { name: '2 selected' })).toBeVisible();
    await expect(page.getByRole('toolbar').getByRole('button', { name: 'Merge' })).toBeVisible();
    // A ticked row's status keeps a fill of its own on the row's wash.
    const tickedRow = rows(page).filter({ hasText: one.kase.subject });
    expect(await tickedRow.locator('.st').evaluate(e => getComputedStyle(e).backgroundColor)).not.toBe(await tickedRow.locator('td').first().evaluate(e => getComputedStyle(e).backgroundColor));
    await shot(page, '21-desk-bulk', false);
    await page.getByRole('toolbar').getByRole('button', { name: 'Status' }).click();
    await page.getByRole('menuitem', { name: 'Pending' }).click();
    await expect(rows(page).filter({ hasText: one.kase.subject }).locator('.st')).toHaveText('Pending');
    expect((await caseNow(two.kase.id))['stage_id.name']).toBe('Pending');
    // The keys are behind one quiet "?", and nowhere else on the page; a number for every tab.
    await expect(page.getByText('Previous row')).toBeHidden();
    await page.keyboard.press('?');
    await expect(page.getByText('Open it and reply')).toBeVisible();
    await expect(page.locator('.keys dd', { hasText: 'Switch view' }).locator('xpath=preceding-sibling::dt')).toHaveText(`1–${await views.locator('a:not(.dq-lvt, .dq-ownv):visible').count()}`);
    // The list of keys lies over the page: the table keeps its width and no title is cut by it.
    const table = (await page.locator('.dq').boundingBox())!;
    expect(table.width).toBeGreaterThan(page.viewportSize()!.width - 80);
    await shot(page, '21-desk-keys', false);
    await page.keyboard.press('Escape');
    // Held mail is the last tab, its number however many views stand before it.
    await page.keyboard.press(String(await views.locator('a:not(.dq-lvt, .dq-ownv):visible').count()));
    await expect(page.getByRole('list', { name: 'Held mail' })).toBeVisible();
  }
  await clean();
});

test('Home leads an agent with what presses most, and its eyebrow reads as a sentence does', async ({ page, context }) => {
  await as(context, LUIS);
  await page.goto('/');
  // A case of his is late, so his Home never opens on "Nothing due": the hero is that case with its clock, or a task that is overdue.
  const hero = page.locator('.h3-hero');
  await expect(hero.getByRole('heading', { level: 1 }).getByRole('link')).toHaveAttribute('href', /\/o\/(case|task)\/\d+/);
  await expect(hero.locator('.h3-hero-t > p').first()).toHaveText(/^[A-Z0-9]/);
  await expect(hero.locator('.h3-hero-t > p').first()).not.toHaveText(/^Nothing due/);
});

test('held mail waits in the queue: who sent it, why it waits, and what to do with it', async ({ page, context }) => {
  await as(context, LUIS);
  const clean = watch(page);
  await page.goto('/o/case?view=mine');
  await page.getByRole('navigation', { name: 'Views' }).getByRole('link', { name: /^Held mail/ }).click();
  const held = page.getByRole('list', { name: 'Held mail' }).getByRole('listitem').first();
  await expect(held).toContainText('Out of office');
  await expect(held).toContainText('Automatic reply');
  for (const act of ['Make it a case', 'Delete', 'Block the sender']) await expect(held.getByRole('button', { name: act, exact: true })).toBeVisible();
  // What to do with it is one row at every width.
  const acts = await Promise.all(['Make it a case', 'Delete', 'Block the sender'].map(a => held.getByRole('button', { name: a, exact: true }).boundingBox()));
  expect(Math.max(...acts.map(a => a!.y)) - Math.min(...acts.map(a => a!.y))).toBeLessThan(4);
  await shot(page, '21-desk-held');
  // Deleting and blocking asks the server once and says what it did; the demo's own held mail is kept.
  let asked = '';
  await page.route('**/api/suspended/*', r => (r.request().method() === 'DELETE' ? ((asked = r.request().url()), r.fulfill({ status: 204 })) : r.continue()));
  await held.getByRole('button', { name: 'Block the sender' }).click();
  await expect(page.getByText(/is blocked/)).toBeVisible();
  expect(asked).toContain('block=true');
  await clean();
});

test('an agent takes a case, reads, replies with a saved reply and an article, submits as Pending and lands on the next', async ({ page, context, browser }) => {
  await maya(browser);
  const one = await ownCase('Combi oven stuck on E-34', { priority: 'Urgent' });
  const two = await ownCase('Rinse arm will not turn', { priority: 'Urgent' });
  await as(context, LUIS);
  const clean = watch(page);
  await page.goto('/o/case?view=unassigned');
  await rows(page).filter({ hasText: one.kase.subject }).getByRole('link').first().click();
  await expect(page.getByRole('heading', { level: 1, name: one.kase.subject })).toBeVisible();
  // What the customer said starts the conversation, on their side, by their face; who they are stands beside it.
  await expect(said(page).locator('.cs-m.theirs')).toContainText('Four hundred lunches');
  await expect(said(page).locator('.cs-m.theirs > .av')).toHaveAttribute('title', 'Carla Mendes');
  // The conversation starts under the head: no empty band above it.
  const head = (await page.locator('.cs-t').boundingBox())!, firstLine = (await said(page).locator('.cs-day').first().boundingBox())!;
  expect(firstLine.y - (head.y + head.height)).toBeLessThan(phone() ? 90 : 60);
  // The head is one line: number, status, priority and whose it is, each in words beside its mark, and its promises, which stand nowhere else.
  await expect(page.locator('.cs-sub .st')).toHaveText('New');
  await expect(page.locator('.cs-sub .cs-pr > span')).toHaveText('Urgent');
  await expect(page.locator('.cs-sub .cs-pr .pr.urgent')).toBeVisible();
  await expect(page.locator('.cs-sub .cs-own')).toHaveText('T1Tier 1');
  await expect(page.locator('.cs-sub').getByRole('button', { name: 'Take' })).toBeVisible();
  await expect(page.locator('.cs-sub app-clock')).toHaveText([/^Reply(: | in )/, /^Solve(: | in )/]);
  await expect(page.locator(':is(.sla, .late):visible')).toHaveCount(2);
  if (!phone()) {
    const marks = await page.locator('.cs-sub > *').evaluateAll(all => all.map(e => e.getBoundingClientRect()).map(r => r.top + r.height / 2));
    expect(Math.max(...marks) - Math.min(...marks), 'the marks stand on one line').toBeLessThan(6);
  }
  // Their words wait on an answer: the dock's top edge says who waits and for how long.
  await expect(page.locator('.cs-wait')).toHaveText(/waiting \d+[mhd]/);
  await expect(page.locator('.cs-wait .av')).toHaveAttribute('title', 'Carla Mendes');
  // Nobody has it: the dock's edge says what answering will do, where the answer is written.
  await expect(page.locator('.cs-takes')).toHaveText('Answering takes it');
  // Sending will move this New case to Open, and the dock says so before it does: on a computer every status stands a press away.
  await expect(page.locator(phone() ? '.dk-asb .was' : '.dk-from .was')).toHaveText('New');
  await expect(page.locator(phone() ? '.dk-asb .st' : '.dk-as [aria-checked=true]')).toHaveText('Open');
  if (!phone()) await expect(page.getByRole('radiogroup', { name: 'Submit as' }).getByRole('radio')).toHaveText(['Open', 'Pending', 'On hold', 'Solved']);
  if (phone()) await page.getByRole('link', { name: 'Customer' }).click();
  // Beside it: who she is, where, and the case she had before. Nothing is said of what there is none of.
  const rail = page.getByRole('complementary', { name: 'Customer' });
  await expect(rail).toContainText('Carla Mendes');
  await expect(rail).toContainText('St. Anne’s Hospital');
  await expect(rail.getByRole('region', { name: 'Other cases' })).toContainText('Tray line belt squeals');
  await expect(rail).toContainText('1 of 1 good');
  await expect(rail).not.toContainText(/first case|Not rated/);
  if (phone()) await page.getByRole('link', { name: 'Conversation' }).click();
  await expect(page.locator('.cs-nav:visible .meta')).toHaveText(/^\d+ of \d+$/);
  await shot(page, '05-case-new');

  // A saved reply: its words go in with the customer's name; what it sets waits as a chip.
  await box(page).click();
  if (phone()) await onTheBar(page);
  // A bookmark and a book are not acts everyone knows: on a computer each tool says what it opens.
  if (!phone()) {
    await expect(page.getByRole('button', { name: 'Saved replies' })).toHaveText('Saved replies');
    await expect(page.getByRole('button', { name: 'Insert an article' })).toHaveText('Articles');
  }
  await page.getByRole('button', { name: 'Saved replies' }).click();
  await expect(page.getByRole('menuitem', { name: /Ask for the model and serial/ })).toContainText('Type Problem');
  await shot(page, '05-case-saved');
  await page.getByRole('menuitem', { name: /Ask for the model and serial/ }).click();
  await expect(box(page)).toHaveValue(/^Hi Carla, could you send the model and serial number\?/);
  const chip = page.getByLabel('Saved reply in use');
  await expect(chip).toContainText('Ask for the model and serial');
  await expect(chip).toContainText('Type');
  await expect(chip).toContainText('Problem');
  // An article, found from the case's own subject and put in as its link; its text is one more press, in words.
  await page.getByRole('button', { name: 'Insert an article' }).click();
  const article = page.getByRole('menuitem', { name: /Clear an E-34 error on a combi oven/ }).first();
  await expect(article).toBeVisible();
  await expect(page.getByRole('menuitem', { name: 'Insert the text of Clear an E-34 error on a combi oven' })).toHaveText('As text');
  await shot(page, '05-case-article');
  await article.click();
  // It waits as its title, linked, beside the words: no path is ever in the draft.
  await expect(page.getByLabel('Articles to send').getByRole('link', { name: 'Clear an E-34 error on a combi oven' })).toHaveAttribute('href', '/help/articles/clear-an-e-34-error-on-a-combi-oven');
  await expect(box(page)).not.toHaveValue(/\/help\//);
  // It says once, in the dock, how the reply reaches her: she called, so on her page.
  await expect(page.locator('.dk-road')).toHaveText(/^Not mailed: no mailbox is connected\. \S+ reads it on their page$/);

  // Submit as Pending: one filled button, and it goes on to the next case of the view.
  await submitAs(page, 'Pending');
  await expect(page.locator('.btn.primary:visible')).toHaveCount(1);
  await expect(page.locator(phone() ? '.dk-asb .st' : '.dk-as [aria-checked=true]')).toHaveText('Pending');
  if (phone()) await onTheBar(page);
  await shot(page, '05-case-reply');
  await page.getByRole('button', { name: /^Send and go to #\d+$/ }).click();
  await expect(page.getByRole('heading', { level: 1, name: two.kase.subject })).toBeVisible();
  await expect(page).toHaveURL(new RegExp(`/o/case/${two.kase.id}\\?view=unassigned`));
  await expect(box(page)).toHaveValue('');

  const after = await caseNow(one.kase.id), items = await talk(one.kase.id);
  expect([after['stage_id.name'], after['type'], after['owner_id.name']]).toEqual(['Pending', 'Problem', 'Luis Ortega']);
  expect(items.filter(i => i.kind === 'reply')).toHaveLength(1);
  // On the agent's screen it reads as its title, linked; the move it made is on the reply, and we spoke last, so nobody waits.
  await page.goto(`/o/case/${one.kase.id}`);
  // It is his now, and the head says so by name at every width, his team beside it where there is room.
  await expect(page.locator('.cs-sub .cs-own')).toContainText('Luis Ortega');
  if (!phone()) await expect(page.locator('.cs-sub .cs-own')).toContainText('Tier 1');
  await expect(said(page).locator('.cs-m.ours').getByRole('link', { name: 'Clear an E-34 error on a combi oven' })).toBeVisible();
  await expect(said(page)).not.toContainText('/help/');
  await expect(said(page).locator('.cs-m.ours .cs-moved .st')).toHaveText('Pending');
  await expect(said(page).locator('.cs-m.ours > .av')).toHaveAttribute('title', 'Luis Ortega');
  await expect(page.locator('.cs-wait')).toHaveCount(0);
  // The customer reads it on their page.
  const links = await made.admin.get(`/api/cases/${one.kase.id}/customer-links`).then(r => r.json());
  const theirs = await (await browser.newContext({ baseURL: base() })).newPage();
  await theirs.goto(strip(links.request));
  await expect(theirs.getByText('could you send the model and serial number?')).toBeVisible();
  // The article is its title, linked; the page says who acts next in a customer's words, under the number the desk knows it by.
  await expect(theirs.getByRole('link', { name: 'Clear an E-34 error on a combi oven' })).toHaveAttribute('href', '/help/articles/clear-an-e-34-error-on-a-combi-oven');
  await expect(theirs.locator('.pill')).toHaveText('Waiting for your reply');
  await expect(theirs.locator('.head .meta')).toHaveText(new RegExp(`^#${Number(one.kase.number)} · `));
  await theirs.context().close();
  await clean();
});

test('a note is another thing at a glance, a draft survives a reload, sending cannot send twice, and a note never reaches the customer', async ({ page, context, browser }) => {
  await maya(browser);
  const own = await ownCase('Hood fan rattles', { owner_id: LUIS + 1 });
  // Made with its owner, it is Open from the first.
  expect(own.kase['stage_id.name']).toBe('Open');
  await as(context, LUIS);
  const clean = watch(page);
  await page.goto(`/o/case/${own.kase.id}`);
  // Send is the view's one filled button, and with nothing written it says so where the words go.
  await expect(page.locator('.btn.primary:visible')).toHaveCount(1);
  await page.getByRole('button', { name: /^Send/ }).click();
  await expect(page.getByRole('alert')).toHaveText('Write the reply, or pick another status.');
  await expect(box(page)).toBeFocused();
  await page.getByRole('radio', { name: 'Note' }).click();
  await box(page, 'Internal note').fill('The bearing was replaced in March, so this is the motor mount. ');
  // A colleague is named by picking them: the note will tell Kai.
  await box(page, 'Internal note').pressSequentially('@Ka');
  await page.getByRole('option', { name: /Kai Wen/ }).click();
  await expect(box(page, 'Internal note')).toHaveText(/motor mount\. @Kai Wen $/);
  // The dock turns to the paper notes are on.
  await expect(page.locator('app-reply')).toHaveClass(/dk-note/);
  // (Its ground eases from white: asked until it has left it.)
  await expect(page.locator('.dk')).not.toHaveCSS('background-color', 'rgb(255, 255, 255)');
  if (phone()) await onTheBar(page);
  await shot(page, '05-case-note');

  // A reload, and what was being written is still there, still a note.
  await page.reload();
  await expect(box(page, 'Internal note')).toHaveText(/^The bearing was replaced in March/);
  await expect(page.getByRole('radio', { name: 'Note' })).toBeChecked();

  // Sent with two presses of the key: it is written once. With no view to go on to, it stays.
  await box(page, 'Internal note').press('ControlOrMeta+Enter');
  await box(page).press('ControlOrMeta+Enter').catch(() => undefined);
  const note = said(page).locator('.cs-m.inner');
  await expect(note).toContainText('The bearing was replaced in March');
  // The draft came through a reload, and it still names Kai: a mention is told by the note's words.
  await expect(note.locator('.rt-at')).toHaveText('@Kai Wen');
  expect((await talk(own.kase.id)).find(i => i.kind === 'note').mentions.map((m: any) => m.name)).toEqual(['Kai Wen']);
  await expect(box(page)).toHaveValue('');
  expect((await talk(own.kase.id)).filter(i => i.kind === 'note')).toHaveLength(1);
  // Shape, ground and place: the note is the full width; a reply is not.
  await box(page).fill('Thanks Owen. We will send a technician on Tuesday.');
  await page.getByRole('button', { name: /^Send/ }).click();
  const reply = said(page).locator('.cs-m.ours');
  await expect(reply).toContainText('We will send a technician on Tuesday.');
  // How it reached him is said once, in the dock: under the reply only if it had gone another way or failed.
  await expect(reply.locator('.cs-road')).toHaveCount(0);
  await expect(page.locator('.dk-road')).toHaveText(/^Not mailed: no mailbox is connected\. \S+ reads it on their page$/);
  // Nothing moved the case, so no message claims to have: a status stands over a message only when it changed there.
  await expect(said(page).locator('.cs-moved')).toHaveCount(0);
  // A face at the outer corner of each: his at the left of his words, ours at the right of ours.
  const [his, ours] = await Promise.all([said(page).locator('.cs-m.theirs > .av'), reply.locator(':scope > .av')].map(f => f.boundingBox()));
  const [hisWords, ourWords] = await Promise.all([said(page).locator('.cs-m.theirs .cs-say'), reply.locator('.cs-say')].map(f => f.boundingBox()));
  expect(his!.x + his!.width).toBeLessThanOrEqual(hisWords!.x);
  expect(ours!.x).toBeGreaterThanOrEqual(ourWords!.x + ourWords!.width);
  const [n, r, log] = [await note.locator('.cs-say').boundingBox(), await reply.boundingBox(), await said(page).boundingBox()];
  expect(n!.x + n!.width, 'the note runs to the far edge').toBeGreaterThan(log!.x + log!.width - 24);
  expect(n!.width).toBeGreaterThan(log!.width * 0.8);
  expect(r!.width).toBeLessThan(log!.width * 0.9);
  expect(await note.locator('.cs-say').evaluate(el => getComputedStyle(el).borderStyle)).toBe('dashed');
  await shot(page, '05-case');

  const links = await made.admin.get(`/api/cases/${own.kase.id}/customer-links`).then(x => x.json());
  const theirs = await (await browser.newContext({ baseURL: base() })).newPage();
  await theirs.goto(strip(links.request));
  await expect(theirs.getByText('We will send a technician on Tuesday.')).toBeVisible();
  await expect(theirs.getByText('bearing')).toHaveCount(0);
  await theirs.context().close();
  await clean();
});

test('two agents on one case see each other, and a reply arriving does not eat a draft', async ({ page, context, browser }) => {
  await maya(browser);
  const own = await ownCase('Blast chiller stops mid-cycle', { owner_id: LUIS + 1 });
  await as(context, LUIS);
  const clean = watch(page);
  await page.goto(`/o/case/${own.kase.id}`);
  await expect(page.getByRole('heading', { level: 1, name: own.kase.subject })).toBeVisible();
  const theirs = await browser.newContext({ baseURL: base(), viewport: page.viewportSize()! });
  await as(theirs, KAI);
  const kai = await theirs.newPage();
  await kai.goto(`/o/case/${own.kase.id}`);
  const here = page.locator('.cs-here');
  await expect(here).toContainText('Kai is looking too');
  await expect(kai.locator('.cs-here')).toContainText('Luis is looking too');

  await box(page).fill('Hi Dana, I am checking the door sensor log now and will');
  await box(kai).pressSequentially('We have seen this');
  await expect(here).toContainText('Kai is replying to this customer too');
  await expect(here).toHaveClass(/clash/);
  await expect(here.getByRole('button', { name: 'Leave it to Kai' })).toBeVisible();
  if (phone()) await onTheBar(page);
  await shot(page, '05-case-presence');
  // Kai's reply lands on Luis's screen as he types; what Luis has written is untouched.
  await box(kai).fill('We have seen this after a defrost cycle. It clears by itself in ten minutes.');
  await kai.getByRole('button', { name: /^Send/ }).click();
  await expect(said(page).locator('.cs-m.ours').last()).toContainText('It clears by itself in ten minutes.');
  await expect(said(page).locator('.cs-m.ours').last()).toContainText('Kai Wen');
  await expect(box(page)).toHaveValue('Hi Dana, I am checking the door sensor log now and will');
  await expect(here).not.toContainText('writing');
  await theirs.close();
  await expect(here).not.toContainText('Kai');
  await box(page).fill('');
  await clean();
});

test('a customer replies from their page and the solved case is back in the queue, saying why', async ({ page, context, browser }) => {
  await maya(browser);
  const own = await ownCase('Steam table not holding heat', { owner_id: LUIS + 1 });
  await made.admin.post(`/api/cases/${own.kase.id}/solve`, { data: { body: 'Hi Hank, a new element is on its way; it plugs in under the wells.' } });
  await as(context, LUIS);
  const clean = watch(page);
  await page.goto(`/o/case/${own.kase.id}`);
  // Solved: the dock is one line, and Reopen; that it is solved is said by its status, once.
  await expect(page.getByRole('button', { name: 'Reopen' })).toBeVisible();
  await expect(box(page)).toHaveCount(0);
  await expect(page.locator('.dk.done .st')).toHaveCount(0);
  if (phone()) expect((await page.getByRole('button', { name: 'Reopen' }).boundingBox())!.x + (await page.getByRole('button', { name: 'Reopen' }).boundingBox())!.width).toBeLessThanOrEqual(page.viewportSize()!.width - 15);
  await shot(page, '05-case-solved');

  // The customer's own page is the same case: its number and our answer.
  const links = await made.admin.get(`/api/cases/${own.kase.id}/customer-links`).then(r => r.json());
  const theirs = await (await browser.newContext({ baseURL: base() })).newPage();
  await theirs.goto(strip(links.request));
  await expect(theirs.locator('.head .meta')).toHaveText(new RegExp(`^#${Number(own.kase.number)} · `));
  await expect(theirs.locator('.msg.ours').last()).toContainText('it plugs in under the wells');
  await theirs.getByText('Reply to reopen').click();
  await theirs.getByRole('textbox', { name: 'Your reply' }).fill('The new element trips the breaker.');
  await theirs.getByRole('button', { name: 'Send and reopen' }).click();
  await expect(theirs.locator('.msg.mine').last()).toContainText('trips the breaker');
  await expect(theirs.locator('.pill')).toHaveText("We're on it");
  await theirs.context().close();

  // It arrives where the agent is, without a reload: their words, the status, and why it is back.
  await expect(said(page).locator('.cs-m.theirs').last()).toContainText('trips the breaker');
  await expect(page.getByRole('button', { name: /^Status: Open/ })).toBeVisible();
  // Why it is back is a tag beside the status, never inside the control that changes it.
  await expect(page.locator('.cs-again')).toContainText('Reopened');
  await expect(page.locator('.stbtn .cs-again')).toHaveCount(0);
  // Their message says what it did: Solved, then Open; and he waits again.
  await expect(said(page).locator('.cs-m.theirs').last().locator('.cs-moved .st')).toHaveText(['Solved', 'Open']);
  await expect(page.locator('.cs-wait')).toBeVisible();
  await expect(box(page)).toBeVisible();
  await shot(page, '05-case-reopened');
  await page.goto('/o/case?view=mine');
  const row = rows(page).filter({ hasText: own.kase.subject });
  await expect(row).toBeVisible();
  await expect(row.locator('.dq-dot')).toBeVisible();
  await expect(row.locator('.dq-said')).toContainText('trips the breaker');
  await clean();
});

test('a colleague’s case says whose it is in words, and is taken in one press from its head; on a phone, from its menu', async ({ page, context, browser }) => {
  await maya(browser);
  const one = await ownCase('Proofer will not hold humidity', { owner_id: KAI + 1 });
  await as(context, LUIS);
  const clean = watch(page);
  await page.goto(`/o/case/${one.kase.id}`);
  await expect(page.locator('.cs-sub .cs-own')).toContainText('Kai Wen');
  await expect(page.locator('.cs-sub .cs-own')).toContainText('Tier 1');
  // It has someone: answering it takes nothing, and nothing says it would.
  await expect(page.locator('.cs-takes')).toHaveCount(0);
  if (phone()) {
    await page.getByRole('button', { name: /^More: Hand over, Follow/ }).click();
    await page.getByRole('menuitem', { name: 'Take' }).click();
  } else await page.locator('.cs-sub').getByRole('button', { name: 'Take' }).click();
  await expect(page.locator('.cs-sub .cs-own')).toContainText('Luis Ortega');
  expect((await caseNow(one.kase.id))['owner_id.name']).toBe('Luis Ortega');
  await clean();
});

test('two cases are merged after a picture of what will happen; a case is linked to its parent; a case is handed over', async ({ page, context, browser }) => {
  await maya(browser);
  const one = await ownCase('Steamer will not build pressure', { owner_id: LUIS + 1 });
  const two = await ownCase('Steamer still slow', { owner_id: LUIS + 1 });
  await made.admin.post(`/api/cases/${one.kase.id}/reply`, { data: { body: 'Hi Priya, run the descale cycle and tell us what the gauge reads.' } });
  await made.admin.post(`/api/cases/${two.kase.id}/reply`, { data: { body: 'Is this the steamer the gaskets were for?' } });
  await as(context, LUIS);
  const clean = watch(page);
  await page.goto(`/o/case/${two.kase.id}`);
  const more = page.getByRole('button', { name: /^More: Hand over, Follow/ });
  await more.click();
  await page.getByRole('menuitem', { name: 'Merge' }).click();
  // The customer's other case is offered before anything is typed.
  const dialog = page.getByRole('dialog');
  await dialog.getByRole('option', { name: new RegExp(one.kase.subject) }).click();
  const picture = dialog.getByRole('img', { name: /is folded into/ });
  await expect(picture).toContainText(two.kase.subject);
  await expect(picture.locator('.mg-c.goes')).toContainText('Closed');
  // One bar a message, each side's own: what she said and what we answered, on the case that goes and the one that stays.
  await expect(picture.locator('.mg-c.stays .mg-bubbles i')).toHaveCount(4);
  await expect(picture.locator('.mg-c.stays .mg-bubbles i.moved')).toHaveCount(2);
  await expect(dialog).toContainText('It can’t be undone');
  await expect(dialog.getByRole('button', { name: `Keep #${Number(two.kase.number)} instead` })).toBeVisible();
  // Another case can still be picked at every width; a sheet's way out is its own.
  await expect(dialog.getByRole('button', { name: 'Pick another case' })).toBeVisible();
  await expect(dialog.getByRole('button', { name: phone() ? 'Close' : 'Cancel' })).toBeVisible();
  // It counts what it draws: her words and ours, on the case that goes.
  await expect(dialog.locator('.mg-says')).toContainText(`2 messages of #${Number(two.kase.number)} show on #${Number(one.kase.number)}`);
  await expect(page.locator('.btn.primary:visible')).toHaveCount(1);
  await shot(page, '05-case-merge');
  await dialog.getByRole('button', { name: 'Merge', exact: true }).click();
  // The one that stays opens, with both conversations and a line that says so.
  await expect(page.getByRole('heading', { level: 1, name: one.kase.subject })).toBeVisible();
  await expect(said(page).locator('.cs-ev', { hasText: 'merged' })).toHaveText(new RegExp(`You merged #${Number(two.kase.number)} into this case`));
  await expect(said(page).locator('.cs-m.ours')).toHaveCount(2);
  await expect(said(page).locator('.cs-m.ours', { hasText: 'the gaskets were for' })).toContainText(`from #${Number(two.kase.number)}`);
  // What Priya said when each case was made is here too, the merged one's after this one's and saying where it came from.
  const theirs = said(page).locator('.cs-m.theirs');
  await expect(theirs).toHaveCount(2);
  await expect(theirs.nth(0)).toContainText(told[one.kase.subject][1]);
  await expect(theirs.nth(1)).toContainText(told[two.kase.subject][1]);
  await expect(theirs.nth(1)).toContainText(`from #${Number(two.kase.number)}`);
  expect((await caseNow(two.kase.id))['stage_id.name']).toBe('Closed');
  // The case folded in is this one now: beside it it stands among her other cases, said to be merged here, so they count as her page counts them.
  if (phone()) await page.getByRole('link', { name: 'Customer' }).click();
  const others = page.getByRole('complementary', { name: 'Customer' }).getByRole('region', { name: 'Other cases' });
  await expect(others).toContainText('Steamer gasket order');
  await expect(others.locator('.rel-row', { hasText: two.kase.subject })).toContainText('Merged into this case');
  if (phone()) await page.getByRole('link', { name: 'Conversation' }).click();
  await shot(page, '05-case-merged');

  // The merge's toast has been read: it is put away before the next act.
  for (const d of await page.getByRole('button', { name: 'Dismiss' }).all()) await d.click();
  // Handed over, with a note for whoever takes it: from the owner's own mark, or the menu.
  if (phone()) {
    await more.click();
    await page.getByRole('menuitem', { name: 'Hand over' }).click();
  } else await page.getByRole('button', { name: /^Owner: Luis Ortega/ }).click();
  await expect(page.getByRole('heading', { name: 'Hand over to' })).toBeVisible();
  await page.getByRole('radio', { name: 'Tier 2' }).click();
  await page.getByRole('combobox', { name: 'A person' }).selectOption({ label: 'Kai Wen' });
  const note = page.getByRole('textbox', { name: 'Note for Kai · only your team sees this' });
  await note.fill('Second visit: check the pressure relief valve.');
  // Its note is on the paper notes are on, dashed, with the caret in it too.
  expect(await page.locator('.cs-hn').evaluate(el => getComputedStyle(el).borderStyle)).toBe('dashed');
  if (!phone()) {
    // The panel hangs over the page and squeezes nothing: the conversation keeps its width, and Send its row.
    expect((await page.locator('.cs-main').boundingBox())!.width).toBeGreaterThan(600);
    const [tools, go] = await Promise.all([page.locator('.dk-tools'), page.locator('.dk-go')].map(l => l.boundingBox()));
    expect(Math.abs(tools!.y + tools!.height / 2 - (go!.y + go!.height / 2))).toBeLessThan(3);
  }
  await expect(page.locator('.btn.primary:visible')).toHaveCount(1);
  await shot(page, '05-case-hand');
  await page.getByRole('button', { name: 'Hand over', exact: true }).click();
  // Tier 2 is not Luis's team, but every case is his to read: it is theirs at once on screen, said with Undo while it is
  // held, then theirs, and still in his sight, saying whose it is.
  const handed = page.locator('.toast', { hasText: `Kai Wen · Tier 2 has #${Number(one.kase.number)} now` });
  await expect(handed.getByRole('button', { name: 'Undo' })).toBeVisible();
  await expect(page.locator('.cs-sub')).toContainText('Kai Wen');
  await handed.getByRole('button', { name: 'Dismiss' }).click();
  await expect.poll(async () => { const it = await caseNow(one.kase.id); return [it['owner_id.name'], it['owner_team_id.name']]; }).toEqual(['Kai Wen', 'Tier 2']);
  await expect(page.locator('.cs-sub')).toContainText('Kai Wen');
  expect((await talk(one.kase.id)).at(-1).body).toBe('Second visit: check the pressure relief valve.');
  await clean();
});

test('a saved reply is made where it is used: its words with the case’s own as chips, and what it sets', async ({ page, context, browser }) => {
  await maya(browser);
  const own = await ownCase('Griddle heats unevenly', { owner_id: LUIS + 1 });
  await as(context, LUIS);
  const clean = watch(page);
  await page.goto(`/o/case/${own.kase.id}`);
  await box(page).click();
  await page.getByRole('button', { name: 'Saved replies' }).click();
  await page.getByRole('menuitem', { name: 'New saved reply' }).click();
  const dialog = page.getByRole('dialog');
  const name = 'Thermostat check';
  await dialog.getByRole('textbox', { name: 'Name' }).fill(name);
  const words = dialog.getByRole('textbox', { name: 'Reply text' });
  await words.click();
  await words.pressSequentially('Hi ');
  await dialog.getByRole('button', { name: 'Put in First name' }).click();
  await words.pressSequentially(', please check the thermostat dial on case ');
  await dialog.getByRole('button', { name: 'Put in Case number' }).click();
  await expect(words.locator('.mf')).toHaveText(['First name', 'Case number']);
  await dialog.getByRole('combobox', { name: 'Priority' }).selectOption({ label: 'High' });
  await dialog.getByRole('textbox', { name: 'Tag' }).fill('thermostat');
  await shot(page, '05-case-saved-new');
  await dialog.getByRole('button', { name: 'Save', exact: true }).click();
  await expect(dialog).toHaveCount(0);
  const saved = (await (await context.request.get('/api/macros')).json()).find((m: any) => m.name === name);
  made.macros.push(saved.id);
  expect(saved.actions[0].text).toBe('Hi {{Contact.FirstName}}, please check the thermostat dial on case {{CaseNumber}}');
  // Made here, it is in use at once: the chips are the customer's name and the case's number, and what it sets is shown before it does.
  await expect(box(page)).toHaveValue(new RegExp(`^Hi Ines, please check the thermostat dial on case 0*${Number(own.kase.number)}$`));
  await expect(page.getByLabel('Saved reply in use')).toContainText('High');
  await page.getByRole('button', { name: 'Don’t apply the saved reply' }).click();
  await box(page).fill('');
  await clean();
});

test('a case’s clocks and mail: a breach, a stopped clock, a practice mailbox that never says Mailed, and each way real mail ends', async ({ page, context, browser }) => {
  await maya(browser);
  await as(context, LUIS);
  const clean = watch(page);
  // His own most overdue case, which is late at any hour: late is in the head, in the one red, and nowhere else; the way back says where the agent came from.
  const late = (await (await context.request.get('/api/cases?view=mine&limit=1')).json()).records[0];
  await page.goto(`/o/case/${late.id}?view=breaching`);
  await expect(page.locator('.cs-sub .late')).toContainText(/late by/);
  await expect(page.locator('.late:visible')).toHaveCount(1);
  await expect(page.locator('.back')).toContainText('At risk');
  await expect(said(page).locator('.cs-m').first()).toBeVisible();
  // It was given to him and never answered, so it is Open and its customer waits; it came by the form, so it is answered on its page.
  await expect(page.locator('.cs-sub .st')).toHaveText('Open');
  await expect(page.locator('.cs-wait')).toBeVisible();
  await shot(page, '05-case-breached');
  if (phone()) await box(page).click();
  await expect(page.locator('.dk-road')).toHaveText(/^Not mailed: no mailbox is connected\. \S+ reads it on their page$/);

  // A case that came in by mail to the demo's practice mailbox, answered and waiting on the customer: the clock is two bars and the time left.
  const own = await mailedCase('Mixer bowl will not lock');
  expect([own.kase.origin, own.kase['account_id.name']]).toEqual(['Email', 'Blue Door Bakery']);
  await made.admin.post(`/api/cases/${own.kase.id}/reply`, { data: { body: 'Hi Theo, is the bowl seated on both pins?', status: 'pending', values: { owner_id: LUIS + 1 } } });
  await made.admin.post('/api/work', { data: {} });
  await page.goto(`/o/case/${own.kase.id}`);
  // The head has one clock, the same at every width: the stopped one.
  await expect(page.locator('.cs-sub :is(.sla, .late)')).toHaveCount(1);
  await expect(page.locator('.cs-sub .sla.held')).toContainText(/left/);
  await expect(said(page).locator('.cs-m.ours')).toHaveCount(1);
  await expect(said(page).locator('.cs-m.ours .cs-road')).toHaveCount(0);
  await expect(said(page)).not.toContainText(/Mailed|On their page/);
  await shot(page, '05-case-pending');
  // The dock says once that this goes through a practice mailbox, in Setup's words; no reply repeats it, and none says Mailed.
  if (phone()) await box(page).click();
  await expect(page.locator('.dk-road')).toContainText('Not mailed: a practice mailbox mails nobody');
  await expect(page.locator('.dk-road').getByRole('button')).toHaveAttribute('aria-label', /stays inside this CRM/);

  // Whatever became of a practice mailbox's mail, it reached nobody: a reply through it is never Mailed, Not delivered or Bounced.
  let fate = 'bounced';
  await page.route('**/api/cases/*/conversation*', async route => {
    const got = await (await route.fetch()).json();
    for (const i of got.items) if (i.kind === 'reply') i.mail = fate;
    await route.fulfill({ json: got });
  });
  for (fate of ['bounced', 'failed', 'sent']) {
    await page.reload();
    await expect(said(page).locator('.cs-m.ours')).toHaveCount(1);
    await expect(said(page).locator('.cs-m.ours :is(.cs-road, .cs-fail)')).toHaveCount(0);
    await expect(said(page)).not.toContainText(/Mailed|Bounced|Not delivered/);
  }
  await page.unroute('**/api/cases/*/conversation*');

  // With the support address joined to a real mailbox, each reply says how its mail ended; drawn here from what the server would say then,
  // on a case of its own, so no one case tells two stories of its mail. Every reply of the case went the one way: by mail.
  const real = await mailedCase('Proofer will not hold humidity');
  await made.admin.post(`/api/cases/${real.kase.id}/reply`, { data: { body: 'Hi Theo, is the water pan full, and does the fan run?', status: 'pending', values: { owner_id: LUIS + 1 } } });
  await page.goto(`/o/case/${real.kase.id}`);
  await page.route('**/api/cases/*/conversation*', async route => {
    const got = await (await route.fetch()).json(), reply = got.items.find((i: any) => i.kind === 'reply');
    Object.assign(reply, { mail: 'sent', system: 'google' });
    got.items = [...got.items, ...(['sent', 'failed', 'bounced', 'waiting'] as const).map((mail, k) => ({ ...reply, id: reply.id + 1000 + k, occurred_at: new Date(Date.parse(reply.occurred_at) + (k + 1) * 10_000).toISOString().slice(0, 19) + 'Z', mail, body: { sent: 'The new bowl clamp left our warehouse this morning.', failed: 'It is part 2114, and your warranty covers it.', bounced: 'Fitting it takes ten minutes; the steps are in the box.', waiting: 'A technician can come on Thursday at 9 if you would rather.' }[mail] }))];
    await route.fulfill({ json: got });
  });
  await page.route('**/api/cases/*/customer-links', async route => route.fulfill({ json: { ...(await (await route.fetch()).json()), mail: 'support@alderwoodkitchen.example', mail_system: 'google' } }));
  await page.reload();
  const replies = said(page).locator('.cs-m.ours');
  await expect(replies).toHaveCount(5);
  // The dock says exactly where a reply goes: to the customer's address, from the mailbox's.
  if (phone()) {
    await box(page).click();
    await expect(page.locator('.dk-road')).toHaveText(/^Mailed to \S+@\S+, from support@alderwoodkitchen\.example$/);
    await box(page).blur();
  } else await expect(page.locator('.dk-road')).toHaveText(/^Mailed to \S+@\S+, from support@alderwoodkitchen\.example$/);
  // What was mailed, as the dock says replies are, says nothing more; what is on its way, or did not arrive, says so.
  await expect(replies.nth(0).locator('.cs-road')).toHaveCount(0);
  await expect(replies.nth(1).locator('.cs-road')).toHaveCount(0);
  await expect(replies.nth(2).locator('.late')).toHaveText('Not delivered');
  await expect(replies.nth(3).locator('.late')).toHaveText('Bounced');
  await expect(replies.nth(4)).toContainText('Sending');
  await expect(said(page)).not.toContainText(/On their page|Practice mailbox/);
  // A reply that did not arrive offers the next step on itself, in words: send it again, or check the address.
  for (const k of [2, 3]) {
    // On a phone the last messages that fit stand under "N earlier": read back to this one.
    await replies.nth(k).evaluate(m => m.scrollIntoView({ block: 'center' }));
    await expect(replies.nth(k).getByRole('button', { name: 'Try again' })).toHaveText('Try again');
    await expect(replies.nth(k).getByRole('link', { name: 'Check the address' })).toHaveText('Check the address');
    const [again, check, mark] = await Promise.all([replies.nth(k).getByRole('button', { name: 'Try again' }), replies.nth(k).getByRole('link', { name: 'Check the address' }), replies.nth(k).locator('.cs-fail .late')].map(l => l.boundingBox()));
    expect(Math.abs(check!.y - again!.y)).toBeLessThan(2);
    expect(again!.y).toBeGreaterThanOrEqual(mark!.y - 6);
  }
  await said(page).evaluate(t => t.scrollTo({ top: t.scrollHeight }));
  await shot(page, '05-case-mail');
  await page.unroute('**/api/cases/*/conversation*');
  // The last reply says its mail went, the answer to "did it go out?"; the ones before it need not.
  await page.route('**/api/cases/*/conversation*', async route => {
    const got = await (await route.fetch()).json(), reply = got.items.find((i: any) => i.kind === 'reply');
    Object.assign(reply, { mail: 'sent', system: 'google' });
    got.items = [...got.items, { ...reply, id: reply.id + 1000, occurred_at: new Date(Date.parse(reply.occurred_at) + 10_000).toISOString().slice(0, 19) + 'Z', body: 'The new bowl clamp left our warehouse this morning.' }];
    await route.fulfill({ json: got });
  });
  await page.reload();
  await expect(replies).toHaveCount(2);
  await expect(replies.nth(0).locator('.cs-road')).toHaveCount(0);
  await expect(replies.nth(1).locator('.cs-road')).toHaveText('Mailed');
  await page.unroute('**/api/cases/*/conversation*');
  await page.unroute('**/api/cases/*/customer-links');
  await clean();
});

test('a queue or a case that does not load says what to do once, beside Try again', async ({ page, context }) => {
  await as(context, LUIS);
  const failed = { status: 500, contentType: 'text/plain', body: 'Something went wrong in the CRM. Try again, and tell its Admin if it keeps happening.' };
  await page.route(/\/api\/cases\?/, r => r.fulfill(failed));
  await page.goto('/o/case?view=mine');
  const alert = page.getByRole('alert');
  await expect(alert).toContainText('The cases didn’t load');
  await expect(alert).toContainText('If it keeps happening, tell an Admin.');
  await expect(alert.getByText(/try again/i)).toHaveCount(1);
  // What failed is not drawn as still coming: no view's count waits as a grey bar.
  await expect(page.getByRole('navigation', { name: 'Views' }).locator('.skel')).toHaveCount(0);
  await shot(page, '21-desk-failed');
  await page.unroute(/\/api\/cases\?/);
  const kase = (await (await context.request.get('/api/cases?view=mine&limit=1')).json()).records[0];
  await page.route(new RegExp(`/api/records/case/${kase.id}($|\\?)`), r => r.fulfill(failed));
  await page.goto(`/o/case/${kase.id}?view=mine`);
  await expect(alert).toContainText('The case didn’t load');
  await expect(alert.getByText(/try again/i)).toHaveCount(1);
  await shot(page, '05-case-failed');
});

test('a queue clock empties against its own promise, and is amber within four hours of running out, as At risk counts it', async ({ page, context }) => {
  await as(context, LUIS);
  const at = (minutes: number) => new Date(now() + minutes * 60_000).toISOString().slice(0, 19) + 'Z';
  // Drawn from what the server would say: two cases made long ago, a working day's promise each, one with five hours of it left and one with three.
  await page.route('**/api/cases?view=mine*', async route => {
    const got = await (await route.fetch()).json();
    got.records = got.records.slice(0, 2).map((r: any, k: number) => ({ ...r, created_at: '2026-01-05T09:00:00Z', sla_due_at: at(k ? 180 : 300), clock_minutes: 480, clock_left: k ? 180 : 300 }));
    await route.fulfill({ json: got });
  });
  await page.goto('/o/case?view=mine');
  const clocks = rows(page).locator('app-clock');
  await expect(clocks).toHaveCount(2);
  // Each ring is as full as its counted time left against its promise; only the one within four hours is amber, whatever its fill.
  const filled = async (p: number) => { for (const c of await clocks.all()) if (+(await c.locator('.ring').evaluate(e => getComputedStyle(e).getPropertyValue('--p'))) === p) return c; throw new Error(`no ring ${p}% full`); };
  await expect(await filled(63)).not.toHaveClass(/low/);
  const soon = await filled(38);
  await expect(soon).toHaveClass(/low/);
  await expect(soon).toHaveCSS('color', await page.evaluate(() => { const e = document.createElement('i'); e.style.color = 'var(--warn)'; document.body.append(e); const c = getComputedStyle(e).color; e.remove(); return c; }));
  // A running clock is a stopwatch, its crown at twelve: never the task's hollow circle, however full.
  await expect(soon.locator('.ring path')).toHaveCount(1);
});

test('a case’s ring is one drawing: the queue and the case fill it alike, by counted time against its promise', async ({ page, context }) => {
  await as(context, LUIS);
  // The demo's yearly service is promised within a working week, most of it gone: by the hours its promise counts it is
  // under a quarter, while the clock on the wall, with a night ahead of it, says there is far more. At any hour of any day.
  const r = (await (await context.request.get('/api/cases?view=mine&limit=100')).json()).records.find((c: any) => c.subject === 'Yearly service for the combi ovens');
  const wall = (Date.parse(r.sla_due_at) - now()) / 60_000 / r.clock_minutes * 100, counted = r.clock_left / r.clock_minutes * 100;
  expect(counted, 'under a quarter by counted time').toBeLessThan(25);
  expect(wall, 'and far more by the wall').toBeGreaterThan(50);
  await page.goto('/o/case?view=mine');
  const row = rows(page).filter({ hasText: r.subject });
  const inQueue = await row.locator('app-clock .ring').evaluate(e => getComputedStyle(e).getPropertyValue('--p'));
  expect(Math.abs(+inQueue - counted)).toBeLessThan(2);
  // Its colour is the wall's, as At risk's is: more than a day away, it is calm, nearly empty as it is.
  await expect(row.locator('app-clock')).not.toHaveClass(/low/);
  await page.goto(`/o/case/${r.id}`);
  const head = page.locator('.cs-sub app-clock');
  await expect(head).not.toHaveClass(/low/);
  expect(await head.locator('.ring').evaluate(e => getComputedStyle(e).getPropertyValue('--p'))).toBe(inQueue);
});

test('the dock holds at every width its column can take: Send never leaves its row, nothing overlaps, and everything is inside', async ({ page, context }) => {
  test.skip(phone(), 'a phone’s dock is its own rows, at one width');
  await as(context, LUIS);
  // His own most overdue case, late at any hour, with a status that moves it.
  const late = (await (await context.request.get('/api/cases?view=mine&limit=1')).json()).records[0];
  const widths = new Set<number>();
  for (const w of [640, 680, 720, 760, 800, 860, 920, 1024, 1100, 1180, 1280, 1440]) {
    await page.setViewportSize({ width: w, height: 900 });
    await page.goto(`/o/case/${late.id}?view=breaching`);
    await box(page).fill('Hi Wade, you are right: the corrected invoice is on its way.');
    // Every status is one press at every width.
    await page.getByRole('radio', { name: 'Submit as Solved', exact: true }).click();
    await expect(page.locator('.dk-as [aria-checked=true]')).toHaveText('Solved');
    // The keys open over the page and move nothing in it.
    for (const sheet of [false, true]) {
      if (sheet) {
        await page.locator('app-keys button').click();
        await expect(page.getByText('Send: a reply goes on to the next case, a note stays')).toBeVisible();
      }
      const got = await page.evaluate(() => {
        const dk = document.querySelector('.dk')!.getBoundingClientRect();
        const parts = [...document.querySelectorAll('.dk :is(.dk-kind, .dk-to, .dk-w, .dk-tools, .dk-st, .dk-go, .dk-road)')]
          .map(e => ({ name: e.className || e.tagName, r: e.getBoundingClientRect() })).filter(p => p.r.width);
        return { column: Math.round(document.querySelector('.cs-main')!.getBoundingClientRect().width), dk: { l: dk.left, r: dk.right, t: dk.top, b: dk.bottom }, parts: parts.map(p => ({ name: p.name, l: p.r.left, r: p.r.right, t: p.r.top, b: p.r.bottom })) };
      });
      widths.add(got.column);
      const at = `${got.column}px`;
      for (const p of got.parts) expect(p.l >= got.dk.l && p.r <= got.dk.r && p.t >= got.dk.t && p.b <= got.dk.b, `${p.name} is inside the dock at ${at}`).toBe(true);
      for (const [i, a] of got.parts.entries()) for (const b of got.parts.slice(i + 1)) expect(a.l < b.r - 1 && b.l < a.r - 1 && a.t < b.b - 1 && b.t < a.b - 1, `${a.name} and ${b.name} overlap at ${at}`).toBe(false);
      // Send is the last act in the dock, with only the line that says where the reply goes under it, and shares its row
      // with the tools: it never wraps away. The statuses stand beside it, or whole on the row above where the dock is narrow.
      const road = got.parts.at(-1)!, send = got.parts.at(-2)!, tools = got.parts.find(p => p.name.includes('dk-tools'))!, statuses = got.parts.find(p => p.name.includes('dk-st'))!;
      expect([send.name, road.name]).toEqual([expect.stringContaining('dk-go'), 'dk-road']);
      expect(road.t, `where it goes is said under Send at ${at}`).toBeGreaterThanOrEqual(send.b - 1);
      expect(Math.abs((send.t + send.b) / 2 - (tools.t + tools.b) / 2), `Send keeps its row at ${at}`).toBeLessThan(3);
      expect(send.r, `Send is at the dock’s end at ${at}`).toBeGreaterThan(got.dk.r - 20);
      expect(statuses.b <= send.t + 1 || Math.abs((statuses.t + statuses.b) / 2 - (send.t + send.b) / 2) < 3, `the statuses are on Send’s row or the one above at ${at}`).toBe(true);
      if (sheet) await page.keyboard.press('Escape');
    }
    await box(page).fill('');
  }
  expect(widths.size, 'a dozen column widths').toBeGreaterThanOrEqual(10);
  expect(Math.min(...widths), 'down to the narrowest a computer’s window gives').toBeLessThanOrEqual(364);
});

test('a case on a phone is Conversation and Customer, with Send pinned; one that is gone says so', async ({ page, context, browser }) => {
  await maya(browser);
  await as(context, LUIS);
  const clean = watch(page);
  const kase = (await (await context.request.get(`/api/records/case?q=${encodeURIComponent('Walk-in cooler alarm keeps sounding')}&fields=subject&limit=1`)).json()).records[0];
  const release = await hold(page, /\/api\/(records\/case\/\d+$|cases\/\d+\/conversation)/);
  await page.goto(`/o/case/${kase.id}?view=mine`);
  await expect(page.getByRole('status', { name: 'Loading' })).toBeVisible();
  // What waits holds the shape of what is coming: the tile, the title and its line of marks, the tabs on a phone, the dock.
  const shapes = { tile: (await page.locator('.cs-t .tile').boundingBox())!, title: (await page.locator('.cs-skh').boundingBox())!, marks: (await page.locator('.cs-skel .cs-sub').boundingBox())! };
  if (phone()) await expect(page.locator('.cs-tabs a')).toHaveText(['Conversation', 'Customer']);
  await shot(page, '05-case-loading');
  await release();
  await expect(page.getByRole('heading', { level: 1, name: 'Walk-in cooler alarm keeps sounding' })).toBeVisible();
  // Nothing jumped as it came: the tile, the title and the marks stand where their shapes stood.
  expect(Math.abs((await page.locator('.cs-t .tile').boundingBox())!.y - shapes.tile.y)).toBeLessThan(3);
  expect(Math.abs((await page.locator('.cs-t h1').boundingBox())!.y - shapes.title.y)).toBeLessThan(8);
  if (!phone()) expect(Math.abs((await page.locator('.cs-sub').boundingBox())!.y - shapes.marks.y)).toBeLessThan(8);
  // Only the conversation scrolls: the page itself is the height of the screen.
  expect(await page.evaluate(() => document.documentElement.scrollHeight - innerHeight)).toBeLessThanOrEqual(1);
  await expect(said(page).locator('.cs-m.inner')).toContainText('Sounds like the door gasket');
  // It opens at the newest whole message: nothing stands cut at the top edge, and a pill says how much is above.
  const cut = () => said(page).evaluate(log => {
    const view = log.getBoundingClientRect();
    return [...log.children].filter(m => { const r = m.getBoundingClientRect(); return r.top < view.top - 1 && r.bottom > view.top + 1 && getComputedStyle(m).visibility !== 'hidden'; }).length;
  });
  expect(await cut(), 'messages cut by the top edge').toBe(0);
  if (await said(page).evaluate(t => t.scrollTop > 4)) await expect(page.locator('.cs-upper')).toHaveText(/^\d+ earlier$/);
  // Rosa wrote to the demo's practice mailbox: the dock says so once, in Setup's words, and no answer says Mailed.
  if (!phone()) await expect(page.locator('.dk-road')).toContainText('Not mailed: a practice mailbox mails nobody');
  await expect(said(page).locator('.cs-road')).toHaveCount(0);
  await expect(said(page)).not.toContainText('Mailed');
  // Kai answered last, on a case that is Luis's: nobody waits, and the one clock is the promise to solve it.
  await expect(page.locator('.cs-wait')).toHaveCount(0);
  await expect(page.locator(':is(.sla, .late):visible')).toHaveCount(1);
  await shot(page, '05-case-demo');
  // Rosa's first message is above, a press away, with the photo she sent in the words it came with; the whole conversation is here, so no Earlier is offered.
  await expect(page.locator('.cs-earlier')).toHaveCount(0);
  const opening = said(page).locator('.cs-m.theirs', { hasText: 'beeping since last night' });
  if (await page.locator('.cs-upper').count()) {
    await page.locator('.cs-upper').click();
    await expect(page.locator('.cs-upper')).toHaveCount(0);
  }
  await opening.scrollIntoViewIfNeeded();
  await expect(opening).toBeInViewport();
  await expect(opening.locator('.cs-say .cs-img')).toBeVisible();
  // Read back to where it began: the day it came stands over it, and what follows runs on under a fade.
  await said(page).evaluate(t => t.scrollTo({ top: 0, behavior: 'instant' }));
  await expect.poll(() => said(page).evaluate(t => t.scrollTop)).toBe(0);
  await expect(page.locator('.cs-talkw')).toHaveClass(/runs-under/);
  await expect(page.locator('.cs-talkw')).not.toHaveClass(/runs-on/);
  await shot(page, '05-case-photo');
  await said(page).evaluate(t => t.scrollTo({ top: t.scrollHeight }));
  // Beside it: who she is and where, how she rated the case before, and that case.
  if (phone()) await page.getByRole('link', { name: 'Customer' }).click();
  const rail = page.getByRole('complementary', { name: 'Customer' });
  await expect(rail).toContainText('Rosa Silva');
  await expect(rail).toContainText('Tidewater Seafood');
  await expect(rail.locator('.cs-rated .rated')).toHaveText('1 of 1 good');
  await expect(rail.getByRole('region', { name: 'Other cases' })).toContainText('Reach-in door will not seal');
  if (phone()) {
    await expect(page.getByRole('button', { name: 'Reply', exact: true })).toHaveClass(/primary/);
    await shot(page, '05-case-customer');
    await page.getByRole('link', { name: 'Conversation' }).click();
    // The dock is one line, the status and Send as one button, above the bar; the customer is the other tab.
    await expect(page.locator('.dk')).toBeVisible();
    const dock = (await page.locator('.dk').boundingBox())!, bar = (await page.locator('nav.dock').boundingBox())!;
    expect(dock.y + dock.height).toBeLessThanOrEqual(bar.y + 1);
    expect(dock.height).toBeLessThan(80);
    await page.getByRole('link', { name: 'Customer' }).click();
    await page.getByRole('button', { name: 'Reply', exact: true }).click();
    await expect(box(page)).toBeFocused();
    // Writing keeps the conversation in sight: the last two messages whole above the dock, which stands on the bar.
    await page.waitForTimeout(300);
    const seen = await said(page).evaluate(log => {
      const view = log.getBoundingClientRect();
      return [...log.querySelectorAll('.cs-m')].filter(m => { const r = m.getBoundingClientRect(); return r.top >= view.top - 1 && r.bottom <= view.bottom + 1 && getComputedStyle(m).visibility !== 'hidden'; }).length;
    });
    expect(seen, 'messages in view while writing').toBeGreaterThanOrEqual(2);
    expect(await cut(), 'messages cut by the top edge while writing').toBe(0);
    await onTheBar(page);
    await expect(page.locator('.dk-road')).toContainText('Not mailed: a practice mailbox mails nobody');
    await shot(page, '05-case-dock');
    await box(page).blur();
  }
  await clean();
  await page.goto('/o/case/999999999');
  await expect(page.getByRole('heading', { name: 'There’s no such case' })).toBeVisible();
  await shot(page, '05-case-missing', false);
});

test('the keyboard alone clears three cases: next, reply, note, and submit as each status', async ({ page, context, browser }) => {
  await maya(browser);
  // Urgent cases of Tier 2's, where Kai is alone: they lead his Unassigned.
  const subjects = ['Fryer pilot goes out mid-service', 'Fryer basket hinge snapped', 'Fryer oil gauge reads empty'];
  const own: Own[] = [];
  for (const s of subjects) own.push(await ownCase(s, { priority: 'Urgent', owner_team_id: tier2 }));
  // A phone makes the same three cases, so every case photographed after this has the same number at both widths.
  test.skip(phone(), 'a phone has no keys');
  await as(context, KAI);
  const clean = watch(page);
  await page.goto('/o/case?view=unassigned');
  await expect(rows(page).first()).toContainText(subjects[0]);
  // J and K walk the rows; the one they act on is ringed whole.
  await page.keyboard.press('j');
  await expect(rows(page).nth(1)).toHaveClass(/here/);
  await page.keyboard.press('k');
  await expect(rows(page).first()).toHaveClass(/here/);
  await page.keyboard.press('Enter');
  await expect(page.getByRole('heading', { level: 1, name: subjects[0] })).toBeVisible();

  // One: R, the words, and solved, which goes on to the next.
  await page.keyboard.press('r');
  await expect(box(page)).toBeFocused();
  await page.keyboard.type('Relight the pilot and hold the valve for thirty seconds.');
  await page.keyboard.press('Control+Alt+KeyS');
  await expect(page.getByRole('heading', { level: 1, name: subjects[1] })).toBeVisible();
  // Two: a reply, waiting on the customer.
  await page.keyboard.press('r');
  await page.keyboard.type('Which fryer is it, left or right?');
  await page.keyboard.press('Control+Alt+KeyP');
  await expect(page.getByRole('heading', { level: 1, name: subjects[2] })).toBeVisible();
  // Three: taken with T, which makes it his and Open; a note, and left open.
  await page.keyboard.press('t');
  await expect(page.getByRole('button', { name: /^Owner: Kai Wen/ })).toBeVisible();
  await expect(page.locator('.cs-sub .st')).toHaveText('Open');
  await page.keyboard.press('n');
  await expect(box(page, 'Internal note')).toBeFocused();
  await page.keyboard.type('Needs a new thermocouple: book Tier 2.');
  await page.keyboard.press('Control+Alt+KeyO');
  await expect(page.getByRole('heading', { level: 1, name: subjects[2] })).toHaveCount(0);

  const [a, b, c] = await Promise.all(own.map(o => caseNow(o.kase.id)));
  expect([a['stage_id.name'], b['stage_id.name'], c['stage_id.name']]).toEqual(['Solved', 'Pending', 'Open']);
  expect([a['owner_id.name'], b['owner_id.name'], c['owner_id.name']]).toEqual(['Kai Wen', 'Kai Wen', 'Kai Wen']);
  // Every word typed after R and N landed in the box: none was lost to the page while the caret was on its way.
  expect((await talk(a.id)).filter(i => i.kind === 'reply').map(i => i.body)).toEqual(['Relight the pilot and hold the valve for thirty seconds.']);
  expect((await talk(b.id)).filter(i => i.kind === 'reply').map(i => i.body)).toEqual(['Which fryer is it, left or right?']);
  expect((await talk(c.id)).filter(i => i.kind === 'note' && i.body.startsWith('Needs a new thermocouple'))).toHaveLength(1);
  // The keys are listed behind "?", over the page: the conversation keeps its width under them. U goes back to the queue.
  await page.goto(`/o/case/${own[2].kase.id}?view=mine`);
  await expect(page.getByRole('heading', { level: 1, name: subjects[2] })).toBeVisible();
  const before = (await page.locator('.cs-main').boundingBox())!.width;
  await page.keyboard.press('?');
  await expect(page.getByText('Send: a reply goes on to the next case, a note stays')).toBeVisible();
  expect((await page.locator('.cs-main').boundingBox())!.width).toBe(before);
  await shot(page, '05-case-keys', false);
  await page.keyboard.press('Escape');
  await page.keyboard.press('u');
  await expect(page).toHaveURL(/\/o\/case\?view=mine/);
  await clean();
});
