import { APIRequestContext, Browser, BrowserContext, Page, expect, test } from '@playwright/test';
import { frozen, phone, shot } from './kit';

// A third day at the desk, from what two agents from Zendesk got wrong on their first: the
// customer's other cases count what their page counts; a case solved and opened again owes its
// solution again; a paused promise says it counts open hours; the countdown names its response
// time; a priority that makes a case late says why; search puts open work first; the hand-over
// stays still as its note is written; saved replies open one way, and a new one goes into the
// reply; a note stays where it was written; a new case is with its maker's team; Unassigned says
// where other unowned work waits; a case taken says where it went; the merge's shapes are named;
// Home says what is late on the rest of the desk; and Zendesk's words lead somewhere. Cases a test
// makes are one more of the demo's customers', and are taken away when it ends.

frozen();

const base = () => test.info().project.use.baseURL!;
const LUIS = 3, KAI = 5;
const as = (context: BrowserContext, who: number) => context.addCookies([{ name: 'llocal_dev_as', value: String(who), url: base() }]);
const box = (page: Page, kind: 'Reply' | 'Internal note' = 'Reply') => page.getByRole('textbox', { name: kind, exact: true });
let admin: APIRequestContext;
const own: number[] = [], macros: number[] = [];
let tier1 = 0;
async function maya(browser: Browser) {
  admin = (await browser.newContext({ baseURL: base() })).request;
  tier1 = (await admin.get('/api/records/team?fields=name&limit=50').then(r => r.json())).records.find((t: any) => t.name === 'Tier 1').id;
}
async function hank() {
  return (await admin.get(`/api/records/contact?q=Hank&fields=name,account_id&limit=20`).then(r => r.json())).records.find((c: any) => c.name === 'Hank Sorensen');
}
/** A case Hank called in, Luis's in Tier 1 unless it says otherwise. */
async function ownCase(subject: string, more: Record<string, unknown> = {}) {
  const contact = await hank();
  const kase = await admin.post('/api/records/case', { data: { values: { subject, contact_id: contact.id, description: 'The dish machine drips from the door.', origin: 'Phone', owner_id: LUIS + 1, owner_team_id: tier1, ...more } } }).then(r => r.json());
  own.push(kase.id);
  return kase;
}
const caseNow = (id: number) => admin.get(`/api/records/case/${id}`).then(r => r.json());
const seeded = async (subject: string) => (await admin.get(`/api/records/case?q=${encodeURIComponent(subject)}&fields=subject,priority,owner_id,owner_team_id&limit=5`).then(r => r.json())).records.find((c: any) => c.subject === subject);
test.afterEach(async () => {
  for (const id of own.splice(0)) await admin.delete(`/api/records/case/${id}`);
  for (const id of macros.splice(0)) await admin.delete(`/api/macros/${id}`);
});

test('the customer’s other cases count what their page counts, the one merged in among them', async ({ page, context, browser }) => {
  await maya(browser);
  await as(context, LUIS);
  const ice = await seeded('Ice machine not dropping ice');
  await page.goto(`/o/case/${ice.id}`);
  if (phone()) await page.getByRole('link', { name: /^Customer/ }).click();
  const others = page.getByRole('region', { name: 'Other cases' });
  await expect(others.locator('.card-h')).toContainText('2');
  await expect(others).toContainText('Ice machine still broken');
  await expect(others).toContainText('Merged into this case');
  await expect(others).toContainText('Milk cooler lid hinge');
  await shot(page, 'd8-other-cases');
});

test('a case solved and opened again owes its solution, and a paused one says it counts open hours', async ({ page, context, browser }) => {
  await maya(browser);
  const kase = await ownCase('Dishwasher leaking');
  await as(context, LUIS);
  await page.goto(`/o/case/${kase.id}`);
  const head = page.locator('.cs-sub');
  // Waiting on the customer: what is left is counted in open hours, and said so.
  await admin.post(`/api/cases/${kase.id}/submit`, { data: { kind: 'reply', body: 'Could you send a photo of the door seal?', status: 'pending' } });
  await page.reload();
  await expect(head).toContainText(/Solve: .+ left · paused/);
  await shot(page, 'd8-paused');
  // Its response time, a press from the countdown: its name, each promise from when, and the marks.
  await head.getByRole('button', { name: /^Its promises, set by / }).click();
  const rule = page.locator('.cpop.cs-rule');
  await expect(rule).toContainText(/Response time: \S+/);
  await expect(rule).toContainText('Counted from when the case came in');
  await expect(rule).toContainText('left, paused while it’s Pending');
  await expect(rule.locator('.cs-rkey')).toContainText('Paused: Pending and On hold');
  await shot(page, 'd8-rule', false);
  await page.keyboard.press('Escape');
  // Solved, then opened again: the solution's promise runs again.
  await admin.post(`/api/cases/${kase.id}/submit`, { data: { status: 'solved' } });
  await page.reload();
  await page.getByRole('button', { name: 'Reopen' }).click();
  await expect(head).toContainText(/Solve(: | in | late by )/);
  await expect(head).not.toContainText('paused');
  await shot(page, 'd8-reopened');
});

test('a priority that makes a case late at once says why', async ({ page, context, browser }) => {
  await maya(browser);
  // The demo's prep table came in some forty minutes ago: urgent, its reply was due thirty minutes after.
  const kase = await seeded('Prep table arrived without its legs');
  await as(context, KAI);
  try {
    await page.goto(`/o/case/${kase.id}`);
    await page.getByRole('button', { name: /^Priority: Normal\. Change/ }).click();
    const urgent = page.getByRole('menuitem', { name: /^Urgent/ });
    await expect(urgent.locator('.cs-would')).toContainText('so late now');
    await urgent.click();
    await expect(page.locator('.toast')).toContainText(/^Urgent: Reply due 30m after it came in, so late now/);
    await shot(page, 'd8-urgent-late');
  } finally {
    await admin.patch(`/api/records/case/${kase.id}`, { data: { values: { priority: 'Normal' } } });
  }
});

test('search puts the open case before old solved ones', async ({ page, context }) => {
  await as(context, LUIS);
  await page.goto('/o/case?view=mine');
  if (phone()) await page.getByRole('button', { name: /^Search/ }).first().click();
  await page.getByRole('combobox', { name: /Search everything/ }).fill('freezer');
  const hits = page.locator('#launcher a.opt').filter({ hasText: 'Case ·' });
  await expect(hits.first()).toContainText('Walk-in freezer reads 20');
  await shot(page, 'd8-search-freezer', false);
});

test('the hand-over’s button stays where it is as the reason is written', async ({ page, context, browser }) => {
  await maya(browser);
  const kase = await ownCase('Dishwasher leaking');
  await as(context, LUIS);
  await page.goto(`/o/case/${kase.id}`);
  if (phone()) {
    await page.getByRole('button', { name: /^More: Hand over/ }).click();
    await page.getByRole('menuitem', { name: 'Hand over' }).click();
  } else await page.getByRole('button', { name: /^Owner: Luis Ortega/ }).click();
  const go = page.getByRole('button', { name: 'Hand over', exact: true });
  await page.locator('#cs-hn').evaluate(el => Promise.all(el.closest('.cpop')!.getAnimations({ subtree: true }).map(a => a.finished)));
  const before = (await go.boundingBox())!;
  await page.locator('#cs-hn').fill('Tax rate on the invoice is 8.1%, the account is exempt since March. Checked the account record, the exemption form is attached there, and billing says the invoice run used the old rate. Needs a credit note.');
  const after = (await go.boundingBox())!;
  expect(Math.round(after.y), 'Hand over stays where it was').toBe(Math.round(before.y));
  await shot(page, 'd8-hand-over', false);
});

test('saved replies open one way, and a new one goes into the reply being written', async ({ page, context, browser }) => {
  await maya(browser);
  const kase = await ownCase('Dishwasher leaking');
  await as(context, LUIS);
  await page.goto(`/o/case/${kase.id}`);
  await box(page).click();
  const opener = page.getByRole('button', { name: 'Saved replies' });
  await opener.click();
  const menu = page.locator('.cpop.dk-pop:popover-open');
  await expect(menu).toBeVisible();
  const sheet = async () => menu.evaluate(el => el.classList.contains('side'));
  expect(await sheet()).toBe(false);
  await menu.getByRole('menuitem', { name: /New saved reply/ }).click();
  const dialog = page.getByRole('dialog');
  await dialog.getByRole('textbox', { name: 'Name' }).fill('Relight steps');
  await dialog.getByRole('textbox', { name: /Reply text|Its words/ }).first().fill('Turn the valve to Pilot and hold it in for a minute.');
  const made = page.waitForResponse(r => r.url().endsWith('/api/macros') && r.request().method() === 'POST');
  await dialog.getByRole('button', { name: 'Save', exact: true }).click();
  macros.push((await (await made).json()).id);
  // Made here, it is in the reply now.
  await expect(box(page)).toHaveValue(/Turn the valve to Pilot/);
  await shot(page, 'd8-saved-made');
  // Opened again, longer, it opens the same way.
  await opener.click();
  await expect(menu).toBeVisible();
  expect(await sheet()).toBe(false);
  await expect(menu).toContainText('Relight steps');
  await shot(page, 'd8-saved-again', false);
});

test('a note stays on its case and a reply offers to stay; going on is the other press', async ({ page, context, browser }) => {
  await maya(browser);
  const kase = await ownCase('Dishwasher leaking');
  await ownCase('Hood light flickers');
  await as(context, LUIS);
  await page.goto(`/o/case/${kase.id}?view=mine`);
  await box(page).click();
  await box(page).fill('Asking for a photo.');
  await expect(page.getByRole('button', { name: /^Send and go to #/ })).toBeVisible();
  await expect(page.getByRole('button', { name: 'Send and stay' })).toBeVisible();
  await shot(page, 'd8-reply-stay');
  await page.getByRole('radio', { name: 'Note' }).click();
  await box(page, 'Internal note').fill('Door seal looks worn on the photo from last week.');
  await expect(page.getByRole('button', { name: 'Add note', exact: true })).toBeVisible();
  await expect(page.getByRole('button', { name: /^Add note and go to #/ })).toBeVisible();
  await shot(page, 'd8-note-stays');
  await page.getByRole('button', { name: 'Add note', exact: true }).click();
  await expect(page.locator('.cs-m.inner', { hasText: 'Door seal looks worn' })).toBeVisible();
  expect(page.url()).toContain(`/o/case/${kase.id}`);
});

test('the status sheet on a phone sets each status with a tap', async ({ page, context, browser }) => {
  test.skip(!phone(), 'a phone folds the statuses into a sheet');
  await maya(browser);
  const kase = await ownCase('Dishwasher leaking');
  await as(context, LUIS);
  await page.goto(`/o/case/${kase.id}`);
  await box(page).tap();
  await box(page).fill('Could you send a photo?');
  for (const status of ['Pending', 'On hold', 'Solved', 'Open']) {
    await page.getByRole('button', { name: /^Submit as .*Change/ }).tap();
    const item = page.getByRole('menuitem', { name: status });
    await item.tap();
    await expect(page.getByRole('button', { name: /^Submit as .*Change/ })).toHaveAttribute('aria-label', `Submit as ${status}. Change`);
  }
});

test('a new case is with its maker’s team, shown on the form', async ({ page, context, browser }) => {
  await maya(browser);
  await as(context, LUIS);
  await page.goto('/o/case?view=mine');
  if (phone()) await page.locator('.dq-bar, nav.dock, .tools').getByRole('button', { name: 'New', exact: true }).first().click();
  else await page.locator('.viewbar-a').getByRole('button', { name: 'New' }).click();
  if (phone()) await page.getByRole('menuitem', { name: /^Case/ }).click().catch(() => undefined);
  const dialog = page.getByRole('dialog');
  await dialog.getByRole('textbox', { name: 'Subject' }).fill('Dishwasher leaking');
  await expect(dialog.getByRole('combobox', { name: 'Owner' })).toHaveValue('Luis Ortega');
  await expect(dialog.getByRole('combobox', { name: 'Team' })).toHaveValue('Tier 1');
  await shot(page, 'd8-new-case-team');
  await dialog.getByRole('button', { name: 'Save', exact: true }).click();
  await expect(page).toHaveURL(/\/o\/case\/\d+/);
  const id = +page.url().match(/\/o\/case\/(\d+)/)![1];
  own.push(id);
  expect((await caseNow(id))['owner_team_id.name']).toBe('Tier 1');
});

test('Unassigned says where other unowned work waits, and a case taken says where it went', async ({ page, context, browser }) => {
  await maya(browser);
  const kase = await ownCase('Dishwasher leaking', { owner_id: null });
  await as(context, LUIS);
  await page.goto('/o/case?view=unassigned');
  const row = (phone() ? page.locator('.dq-rows > li') : page.locator('.dq tbody tr')).filter({ hasText: 'Dishwasher leaking' });
  await row.getByRole('button', { name: 'Take' }).click();
  const took = page.locator('.dq-took');
  await expect(took).toContainText(/#\d+ is yours now, in Mine/);
  await expect(took.getByRole('link', { name: 'Open it' })).toHaveAttribute('href', new RegExp(`/o/case/${kase.id}`));
  await shot(page, 'd8-took');
  // With nothing unowned of the agent's teams, the view says where the rest waits, and its tab counts none.
  await page.route(/\/api\/cases\?view=unassigned/, r => r.fulfill({ json: { records: [] } }));
  await page.route('**/api/cases/views', async r => {
    const views: { name: string; count: number }[] = await (await r.fetch()).json();
    await r.fulfill({ json: views.map(v => (v.name === 'unassigned' ? { ...v, count: 0 } : v)) });
  });
  await page.goto('/o/case?view=unassigned');
  await expect(page.locator('.state')).toContainText('waits for that team to take it');
  await expect(page.locator('.state').getByRole('link', { name: 'All open' })).toBeVisible();
  await expect(page.getByRole('navigation', { name: 'Views' }).getByRole('link', { name: /Unassigned/ })).toHaveText(/^Unassigned\s*0$/);
  await shot(page, 'd8-unassigned-empty');
});

test('the merge names its shapes', async ({ page, context, browser }) => {
  await maya(browser);
  const one = await ownCase('Dishwasher leaking'), two = await ownCase('Dishwasher still leaking');
  await as(context, LUIS);
  await page.goto(`/o/case/${one.id}`);
  await page.getByRole('button', { name: /^More: Hand over/ }).click();
  await page.getByRole('menuitem', { name: 'Merge' }).click();
  const dialog = page.getByRole('dialog');
  await dialog.getByText('Dishwasher still leaking').first().click();
  await expect(dialog.locator('.mg-key')).toContainText('Ours');
  await expect(dialog.locator('.mg-key')).toContainText('The customer’s');
  await expect(dialog.locator('.mg-key')).toContainText('Moves over');
  await shot(page, 'd8-merge-key');
  void two;
});

test('Home says what is late on the rest of the desk', async ({ page, context }) => {
  await as(context, KAI);
  await page.goto('/');
  await expect(page.locator('.h3-desk')).toContainText(/other cases? (is|are) late on the desk/);
  await page.locator('.h3-desk a').click();
  await expect(page).toHaveURL(/view=breaching/);
  await page.goto('/');
  // Their cases by status stand under Today on a phone as beside it on a computer.
  await expect(page.getByRole('region', { name: 'My cases' })).toBeVisible();
  await shot(page, 'd8-home-desk-late');
});

test('words from Zendesk lead to what does the job here', async ({ page, context }) => {
  await as(context, LUIS);
  await page.goto('/o/case?view=mine');
  if (phone()) await page.getByRole('button', { name: /^Search/ }).first().click();
  const field = page.getByRole('combobox', { name: /Search everything/ });
  for (const [typed, says] of [['time tracking', 'Time tracking is not here yet'], ['organization', 'Organizations: accounts'], ['SLA policy', 'SLA policy: a response time'], ['pending', 'Pending: a case waiting']]) {
    await field.fill(typed);
    await expect(page.locator('#launcher')).toContainText(says);
  }
  await field.fill('time tracking');
  await shot(page, 'd8-search-zendesk', false);
});
