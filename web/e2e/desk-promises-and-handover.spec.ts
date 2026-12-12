import { APIRequestContext, Browser, BrowserContext, Page, expect, test } from '@playwright/test';
import { hold, phone, shot, unique } from './kit';
import { at } from './move';
import { zip } from './zip';

// What short re-walks found, put right where it was found: a promise says one figure, running or
// paused, solved and opened again; a status sheet on a phone takes a tap where its words are; a
// hand-over leaves Mine at once and its note is in the thread; the desk's search leads with
// cases; a new case says how it came in; braces in a saved reply are said before it is saved;
// the move's stage pickers stay still as their red goes, its empty links are named, what it
// brought with the records is listed, and a second run says nothing changed; Setup's Copy says
// whether it copied, a day field's hint is no day, a merge says in which record a value changed
// last, and Open Duplicates names its app. What a test makes it takes away.

const base = () => test.info().project.use.baseURL!;
const LUIS = 3, KAI = 5;
const as = (context: BrowserContext, who: number) => context.addCookies([{ name: 'llocal_dev_as', value: String(who), url: base() }]);
const box = (page: Page) => page.getByRole('textbox', { name: 'Reply', exact: true });
let admin: APIRequestContext;
const own: number[] = [], macros: number[] = [];
let tier1 = 0;
async function maya(browser: Browser) {
  admin = (await browser.newContext({ baseURL: base() })).request;
  tier1 = (await admin.get('/api/records/team?fields=name&limit=50').then(r => r.json())).records.find((t: any) => t.name === 'Tier 1').id;
}
/** A case Hank called in, Luis's in Tier 1. */
async function ownCase(subject: string) {
  const hank = (await admin.get('/api/records/contact?q=Hank&fields=name&limit=20').then(r => r.json())).records.find((c: any) => c.name === 'Hank Sorensen');
  const kase = await admin.post('/api/records/case', { data: { values: { subject, contact_id: hank.id, description: 'The dish machine drips from the door.', origin: 'Phone', owner_id: LUIS + 1, owner_team_id: tier1 } } }).then(r => r.json());
  own.push(kase.id);
  return kase;
}
const caseNow = (id: number) => admin.get(`/api/records/case/${id}`).then(r => r.json());
test.afterEach(async () => {
  for (const id of own.splice(0)) await admin.delete(`/api/records/case/${id}`);
  for (const id of macros.splice(0)) await admin.delete(`/api/macros/${id}`);
});

/** A length of time as the clocks write it, in minutes: "4h 40m", "38m", "12h". */
const minutes = (said: string) => [...said.matchAll(/(\d+)\s*([dhm])/g)].reduce((n, [, v, u]) => n + +v * { d: 1440, h: 60, m: 1 }[u as 'd' | 'h' | 'm'], 0);
/** The solve promise's figure and words, as the case's head says it. */
async function solve(page: Page) {
  const promises = page.locator('.cs-sub .cs-prom');
  await expect(promises).toContainText(/Solve(: | in )/);
  const words = (await promises.innerText()).replace(/\s+/g, ' ');
  const m = /Solve(?: in |: )((?:\d+[dhm] ?)+)(of open hours )?(?:left)?( · paused)?/.exec(words);
  expect(m, `the head says ${words}`).not.toBeNull();
  return { left: minutes(m![1]), hours: !!m![2], paused: !!m![3] };
}

test('a promise says one figure running, paused, and solved and opened again', async ({ page, context, browser }) => {
  await maya(browser);
  const kase = await ownCase('Dishwasher leaking');
  await as(context, LUIS);
  await page.goto(`/o/case/${kase.id}`);
  const running = await solve(page);
  expect(running.paused).toBe(false);
  await shot(page, 'r8-clock-running');
  // Home says its first case's promise in the same words and measure.
  await page.goto('/');
  await expect(page.locator('.h3-why crm-clock')).toHaveText(/^(Reply|Solve)(: .+ left| in | late by )/);
  await shot(page, 'r8-clock-home');
  await page.goto(`/o/case/${kase.id}`);
  // Waiting on the customer, the same figure, said paused.
  await admin.post(`/api/cases/${kase.id}/submit`, { data: { kind: 'reply', body: 'Could you send a photo of the door seal?', status: 'pending' } });
  await page.reload();
  const paused = await solve(page);
  expect(paused).toMatchObject({ paused: true, hours: running.hours });
  expect(Math.abs(paused.left - running.left)).toBeLessThanOrEqual(2);
  await shot(page, 'r8-clock-paused');
  // Its panel says what is left and, while it runs, when it runs out by the wall.
  await page.getByRole('button', { name: /^Its promises, set by / }).click();
  await expect(page.locator('.cpop.cs-rule')).toContainText(/left, paused while it’s Pending/);
  await page.keyboard.press('Escape');
  // The queue says the same figure: paused in words on a computer, by its bars and band on a phone.
  await page.goto('/o/case?view=mine');
  const row = (phone() ? page.locator('.dq-rows > li') : page.locator('.dq tbody tr')).filter({ hasText: 'Dishwasher leaking' });
  await expect(row.locator('.sla.held')).toHaveText(phone() ? /^Solve: .+ left$/ : /^Solve: .+ left · paused$/);
  expect(Math.abs(minutes(await row.locator('.sla.held').innerText()) - running.left)).toBeLessThanOrEqual(2);
  await row.scrollIntoViewIfNeeded();
  await shot(page, 'r8-clock-queue', false);
  // Solved, then opened again: the solve promise runs on from what it had counted, so the figure is where it was.
  await admin.post(`/api/cases/${kase.id}/submit`, { data: { status: 'solved' } });
  await page.goto(`/o/case/${kase.id}`);
  await page.getByRole('button', { name: 'Reopen' }).click();
  await expect(page.locator('.cs-sub .cs-prom')).toContainText(/Solve(: | in )/);
  await expect(page.locator('.cs-sub .cs-prom')).not.toContainText('paused');
  const again = await solve(page);
  expect(again.paused).toBe(false);
  expect(Math.abs(again.left - running.left)).toBeLessThanOrEqual(2);
});

test.describe('a phone, tapped as a person taps', () => {
  test.use({ deviceScaleFactor: 1 });
  test('Pending in the status sheet takes a tap at its words', async ({ page, context }) => {
    test.skip(!phone(), 'a phone folds the statuses into a sheet');
    await as(context, KAI);
    const kase = (await page.request.get('/api/records/case?q=Dough+sheeter&fields=subject&limit=5').then(r => r.json())).records.find((c: any) => c.subject === 'Dough sheeter belt keeps slipping');
    await page.goto(`/o/case/${kase.id}`);
    const tap = async (at: { x: number; y: number; width: number; height: number } | null, dx?: number) => {
      await page.touchscreen.tap(at!.x + (dx ?? at!.width / 2), at!.y + at!.height / 2);
      await page.waitForLoadState('networkidle');
    };
    await tap(await box(page).boundingBox());
    await page.keyboard.type('Hi Theo, thanks for the update.');
    await page.keyboard.press('Shift+Enter');
    await page.keyboard.type('Please send a photo of the belt when it arrives.');
    const chip = page.getByRole('button', { name: /^Submit as .*Change/ });
    await tap(await chip.boundingBox());
    const pending = page.locator('.cpop:popover-open').getByRole('menuitem', { name: 'Pending' });
    await expect(pending).toBeVisible();
    // Once the sheet has risen into place, as the walk saw it: tapped where its word is drawn, as the walk tapped it.
    await page.locator('.cpop:popover-open').evaluate(el => Promise.all(el.getAnimations({ subtree: true }).map(a => a.finished)));
    await tap(await pending.locator('crm-status').boundingBox());
    await expect(chip).toHaveAttribute('aria-label', 'Submit as Pending. Change');
    await page.evaluate(() => localStorage.clear());
  });
});

test('a hand-over leaves Mine at once, and its note is in the thread while the toast holds it', async ({ page, context, browser }) => {
  await maya(browser);
  const kase = await ownCase('Dishwasher leaking');
  await as(context, LUIS);
  await page.goto('/o/case?view=mine');
  const mine = page.locator('.dq-bar .views a').filter({ hasText: 'Mine' });
  await expect(mine.locator('crm-count')).toHaveText(/\d+/);
  const before = +(await mine.locator('crm-count').innerText());
  await page.goto(`/o/case/${kase.id}`);
  // The hand-over waits on its toast: held here, so the queue below reads the server as it was.
  const release = await hold(page, /\/api\/cases\/\d+\/submit$/);
  if (phone()) {
    await page.getByRole('button', { name: /^More: Hand over/ }).click();
    await page.getByRole('menuitem', { name: 'Hand over' }).click();
  } else await page.getByRole('button', { name: /^Owner: Luis Ortega/ }).click();
  await page.getByRole('radio', { name: 'Tier 2' }).click();
  await page.locator('#cs-hn').fill('Tax rate on the invoice is wrong; the exemption form is on the account.');
  await page.getByRole('button', { name: 'Hand over', exact: true }).click();
  // What went with it is in the thread at once: the hand-over's line and its note.
  const talk = page.getByRole('log', { name: 'Conversation' });
  await expect(talk.locator('.cs-ev', { hasText: 'You gave it to Tier 2' })).toBeVisible();
  await expect(talk.locator('.cs-m.inner', { hasText: 'the exemption form is on the account' })).toBeVisible();
  await shot(page, 'r8-handed-thread');
  // The queue, while the toast still holds the hand-over: Mine has one less, and not this case.
  await page.getByRole('link', { name: 'Cases', exact: true }).filter({ visible: true }).first().click();
  await expect(page).toHaveURL(/\/o\/case(\?|$)/);
  await expect(mine.locator('crm-count')).toHaveText(String(before - 1));
  await expect(page.locator('.dq tbody tr, .dq-rows > li').filter({ visible: true }).filter({ hasText: 'Dishwasher leaking' })).toHaveCount(0);
  await shot(page, 'r8-handed-mine', false);
  await release();
  await expect.poll(async () => (await caseNow(kase.id))['owner_team_id.name'], { timeout: 15_000 }).toBe('Tier 2');
  await expect(mine.locator('crm-count')).toHaveText(String(before - 1));
});

test('on the desk, search leads with cases, and Enter opens the top one', async ({ page, context }) => {
  await as(context, LUIS);
  await page.goto('/o/case?view=mine');
  if (phone()) await page.getByRole('button', { name: /^Search/ }).first().click();
  const field = page.getByRole('combobox', { name: /Search everything/ });
  await field.fill('ice machine');
  await expect(page.locator('#launcher a.opt').first()).toContainText('Case ·');
  await shot(page, 'r8-search-cases', false);
  await field.press('Enter');
  await expect(page).toHaveURL(/\/o\/case\/\d+/);
});

test('a new case asks how it came in, by phone unless changed', async ({ page, context, browser }) => {
  await maya(browser);
  await as(context, LUIS);
  await page.goto('/o/case?view=mine');
  if (phone()) await page.locator('.dq-bar, nav.dock, .tools').getByRole('button', { name: 'New', exact: true }).first().click();
  else await page.locator('.viewbar-a').getByRole('button', { name: 'New' }).click();
  if (phone()) await page.getByRole('menuitem', { name: /^Case/ }).click().catch(() => undefined);
  const dialog = page.getByRole('dialog');
  await dialog.getByRole('textbox', { name: 'Subject' }).fill('Dishwasher leaking');
  await expect(dialog.getByRole('combobox', { name: 'Origin' })).toHaveValue('Phone');
  await shot(page, 'r8-new-case-origin', false);
  await dialog.getByRole('button', { name: 'Save', exact: true }).click();
  await expect(page).toHaveURL(/\/o\/case\/\d+/);
  const id = +page.url().match(/\/o\/case\/(\d+)/)![1];
  own.push(id);
  expect((await caseNow(id))['origin']).toBe('Phone');
});

test('a saved reply with words in braces says so before it is saved, and puts in the one meant', async ({ page, context, browser }) => {
  await maya(browser);
  const kase = await ownCase('Fryer pilot keeps going out');
  await as(context, LUIS);
  await page.goto(`/o/case/${kase.id}`);
  await box(page).click();
  await page.getByRole('button', { name: 'Saved replies' }).click();
  await page.locator('.cpop.dk-pop:popover-open').getByRole('menuitem', { name: /New saved reply/ }).click();
  const dialog = page.getByRole('dialog');
  await dialog.getByRole('textbox', { name: 'Name' }).fill(unique('Relight steps'));
  const words = dialog.getByRole('textbox', { name: 'Reply text' });
  await words.fill('Hi {first name}, turn the valve to Pilot and hold it in for a minute.');
  const said = dialog.locator('.sv-brace').first();
  await expect(said).toHaveText(/“\{first name\}” reaches the customer as typed, braces and all\./);
  // Save, once, holds and says what the next press does.
  await dialog.getByRole('button', { name: 'Save', exact: true }).click();
  await expect(dialog.getByText('Save again to keep it as typed.')).toBeVisible();
  await shot(page, 'r8-saved-braces', false);
  // Whose it is stands under its label: on a phone the sheet scrolls to it, and nothing lies over it.
  const whose = dialog.locator('.sv-whose');
  await whose.scrollIntoViewIfNeeded();
  await expect(whose).toContainText('Only you');
  expect(await whose.evaluate(e => { const r = e.getBoundingClientRect(); return e.contains(document.elementFromPoint(r.x + 8, r.y + r.height / 2)); })).toBe(true);
  await dialog.getByRole('button', { name: 'Use First name instead' }).click();
  await expect(dialog.locator('.sv-brace')).toHaveCount(0);
  await expect(words.locator('.mf')).toHaveText('First name');
  const made = page.waitForResponse(r => r.url().endsWith('/api/macros') && r.request().method() === 'POST');
  await dialog.getByRole('button', { name: 'Save', exact: true }).click();
  const got = await (await made).json();
  macros.push(got.id);
  const kept = (await page.request.get('/api/macros').then(r => r.json())).find((m: any) => m.id === got.id);
  expect(kept.actions[0].text).toBe('Hi {{Contact.FirstName}}, turn the valve to Pilot and hold it in for a minute.');
});

const lines = (rows: object[]) => rows.map(r => JSON.stringify(r)).join('\n') + '\n';
/** Two accounts, one of them under a parent the file lacks; three deals at stages not here; and two tasks that come as activities. */
function bundle(tag: string) {
  return zip({
    'manifest.json': JSON.stringify({
      version: 1, source: `salesforce:00Dr8${tag}`, name: 'Salesforce', users: [{ id: 'u1', name: 'Tom Lindqvist', email: 'tom@alderwoodkitchen.example' }],
      objects: [
        { name: 'Account', count: 2, fields: [{ name: 'Name', type: 'text' }, { name: 'ParentId', type: 'lookup', lookup: 'Account' }] },
        { name: 'Opportunity', count: 3, fields: [{ name: 'Name', type: 'text' }, { name: 'Amount', type: 'currency' }, { name: 'CloseDate', type: 'date' }, { name: 'StageName', type: 'stage' }, { name: 'AccountId', type: 'lookup', lookup: 'Account' }] },
        { name: 'Task', count: 2, becomes: 'activity', fields: [{ name: 'Subject', type: 'text' }, { name: 'Description', type: 'long_text' }, { name: 'ActivityDate', type: 'datetime' }, { name: 'WhatId', type: 'lookup', lookup: '*' }] },
      ],
      pipelines: [{ object: 'Opportunity', field: 'StageName', name: 'Sales', stages: [{ name: 'Value Proposition', category: 'open' }, { name: 'Id. Decision Makers', category: 'open' }, { name: 'Negotiation/Review', category: 'open' }] }],
    }),
    'objects/Account.ndjson': lines([
      { id: '001A', fields: { Name: `Quarry Kitchen${tag}` }, owner: 'u1' },
      { id: '001B', fields: { Name: `Mesa Canteen${tag}` }, refs: { ParentId: '001Z' }, owner: 'u1' },
    ]),
    'objects/Opportunity.ndjson': lines([
      { id: '006A', fields: { Name: `Quarry walk-in${tag}`, Amount: 31000, CloseDate: '2027-03-01', StageName: 'Value Proposition' }, refs: { AccountId: '001A' }, owner: 'u1' },
      { id: '006B', fields: { Name: `Mesa hood${tag}`, Amount: 12000, CloseDate: '2027-04-01', StageName: 'Id. Decision Makers' }, refs: { AccountId: '001B' }, owner: 'u1' },
      { id: '006C', fields: { Name: `Ridge fryers${tag}`, Amount: 8000, CloseDate: '2027-05-01', StageName: 'Negotiation/Review' }, refs: { AccountId: '001A' }, owner: 'u1' },
    ]),
    'objects/Task.ndjson': lines([
      { id: '00TA', fields: { Subject: 'Walked the walk-in', Description: 'Wants a quote.', ActivityDate: '2026-11-03T15:00:00Z' }, refs: { WhatId: 'Opportunity:006A' }, created_by: 'u1' },
      { id: '00TB', fields: { Subject: 'Measured the hood', Description: 'Twelve feet.', ActivityDate: '2026-11-10T10:00:00Z' }, refs: { WhatId: 'Opportunity:006B' }, created_by: 'u1' },
    ]),
  });
}
async function drop(page: Page, buffer: Buffer) {
  await page.goto('/setup/import');
  await page.locator('.mv-drop input[type=file]').setInputFiles({ name: 'salesforce.zip', mimeType: 'application/zip', buffer });
  await page.waitForURL(/\/setup\/import\/\d+$/, { timeout: 20_000 });
}
async function undo(page: Page) {
  await page.getByRole('button', { name: /Undo the move/ }).click();
  await page.getByRole('dialog').getByRole('button', { name: 'Undo the move' }).click();
  await expect(page.getByRole('region', { name: 'Undone' })).toBeVisible({ timeout: 30_000 });
}

test('the move: pickers stay still, empty links are named, activities are listed, and a second run says nothing changed', async ({ page }) => {
  test.setTimeout(180_000);
  // Its names are the company's own in a photograph, and marked by run otherwise.
  const tag = unique('');
  await drop(page, bundle(tag));
  await at(page, 'Map', '3 to fix');
  const pickers = ['Value Proposition', 'Id. Decision Makers', 'Negotiation/Review'].map(s => page.getByRole('combobox', { name: `The stage ${s} becomes` }));
  await expect(pickers[0]).toBeVisible({ timeout: 20_000 });
  // What the count of records here counts is said: all of them, not those like a row.
  await expect(page.getByRole('region', { name: 'Objects' })).toContainText(/Accounts here now, all told: [\d,]+/);
  // Each red picker set in turn, as it is seen: nothing under it moves on the screen as its red goes.
  for (const [i, stage] of ['Proposal', 'Qualification', 'Prospecting'].entries()) {
    const next = pickers[i + 1] ?? page.getByRole('region', { name: 'Fields' }).locator('li').last();
    await pickers[i].scrollIntoViewIfNeeded();
    const top = () => next.evaluate(el => Math.round(el.getBoundingClientRect().top));
    const was = await top();
    await pickers[i].selectOption(stage);
    await expect(pickers[i]).toHaveValue(stage);
    await expect(page.locator('.mv-fix').first()).toHaveText(i < 2 ? `Fix the ${2 - i} in red first` : 'Nothing left in red');
    expect(await top()).toBe(was);
  }
  await expect(page.getByRole('region', { name: 'Fields' }).getByText('No stage of that name here: it becomes the one picked')).toHaveCount(3);
  await pickers[2].scrollIntoViewIfNeeded();
  await shot(page, 'r8-move-stages', false);
  await page.getByRole('button', { name: 'Start trial run' }).click();
  await expect(page.locator('.mv-line')).toHaveText(/would come across/, { timeout: 30_000 });
  // The link the file can't fill, named a press away.
  const counted = page.getByRole('region', { name: 'Counted' });
  await expect(counted).toContainText('1 link would be left empty, pointing at what doesn’t come.');
  await counted.getByRole('button', { name: 'Which ones' }).click();
  const empties = counted.getByRole('list', { name: 'The links left empty' });
  await expect(empties.locator('li')).toHaveCount(1);
  await expect(empties.locator('li')).toContainText(`Mesa Canteen${tag}`);
  await expect(empties.locator('li .meta')).toHaveText(/^Parent \S+: 001Z, which doesn’t come$/i);
  await empties.scrollIntoViewIfNeeded();
  await shot(page, 'r8-move-empty-links', false);
  await page.getByRole('button', { name: /^Move \d+ records$/ }).click();
  await expect(page.locator('.mv-line')).toHaveText('All 5 records came across.', { timeout: 30_000 });
  // What came with the records is listed one by one too: the two tasks, as activities.
  await counted.locator('li', { has: page.locator('b', { hasText: /^Activities$/ }) }).getByRole('button', { name: 'List them, one by one' }).click();
  await expect(counted.getByRole('list', { name: 'Each of Activities' }).locator('li b')).toHaveText(['Walked the walk-in', 'Measured the hood']);
  await counted.getByRole('list', { name: 'Each of Activities' }).scrollIntoViewIfNeeded();
  await shot(page, 'r8-move-activities', false);
  const first = page.url();

  // The same file again: every record matched one here and nothing changed, and its line in the list says so.
  await drop(page, bundle(tag));
  await expect(page.getByRole('button', { name: 'Start trial run' })).toBeEnabled({ timeout: 20_000 });
  await page.getByRole('button', { name: 'Move it now' }).click();
  await expect(page.locator('.mv-line')).toHaveText('All 5 records came across, each matching one already here: nothing changed.', { timeout: 30_000 });
  const second = page.url();
  await page.goto('/setup/import');
  const moves = page.getByRole('list', { name: 'Moves so far' });
  await expect(moves.locator('li').first()).toContainText('nothing changed');
  await shot(page, 'r8-move-again', false);
  for (const url of [second, first]) {
    await page.goto(url);
    await undo(page);
  }
});

test('Setup: Copy says whether it copied, for two seconds where it was pressed', async ({ page, context }) => {
  await context.grantPermissions(['clipboard-read', 'clipboard-write']);
  await page.goto('/setup/objects/account');
  await page.getByRole('button', { name: 'Industry', exact: true }).filter({ visible: true }).first().click();
  // The field's sheet, once it is open: until it is, the list's own Copy is in view, and it goes when the sheet narrows the list.
  const copy = page.getByRole('dialog', { name: 'Industry' }).getByRole('button', { name: /^Copy the API name industry$/ });
  await copy.click();
  const status = copy.locator('[role=status]');
  await expect(status).toHaveText('Copied');
  const shown = Date.now();
  await shot(page, 'r8-copied', false);
  await expect(status).toHaveCount(0, { timeout: 5000 });
  expect(Date.now() - shown, 'Copied stays long enough to be seen').toBeGreaterThanOrEqual(1500);
  expect(await page.evaluate(() => navigator.clipboard.readText())).toBe('industry');
  // Where the browser won't let it copy, it says so, and the name is selected to copy by hand.
  await context.clearPermissions();
  await page.evaluate(() => Object.defineProperty(navigator.clipboard, 'writeText', { value: () => Promise.reject(new Error('denied')) }));
  await copy.click();
  await expect(status).toHaveText('Not copied');
  expect(await page.evaluate(() => getSelection()?.toString())).toBe('industry');
  await shot(page, 'r8-not-copied', false);
});

test('Setup: a day field’s hint is no day; a merge says where a value changed last; Open Duplicates names its app', async ({ page }) => {
  await page.goto('/o/opportunity');
  await page.getByRole('main').getByRole('button', { name: 'New', exact: true }).filter({ visible: true }).first().click();
  await expect(page.getByRole('dialog').getByRole('textbox', { name: 'Close date' })).toHaveAttribute('placeholder', /^A day, like [A-Z][a-z]{2} \d{1,2}$/);
  await shot(page, 'r8-day-hint', false);
  await page.getByRole('dialog').getByRole('button', { name: 'Close' }).click();
  await page.goto('/duplicates');
  const result = page.getByRole('region', { name: 'As it will be' });
  await expect(result.locator('.sp-rather').first()).toHaveText(/^changed last, in record [12]$/);
  await result.locator('.sp-rather').first().scrollIntoViewIfNeeded();
  await shot(page, 'r8-merge-changed-last', false);
  await page.goto('/setup');
  const open = page.getByRole('list', { name: 'Needs you' }).getByRole('link', { name: /^Open Duplicates in / });
  await expect(open).toHaveText('Open Duplicates in Sales');
  await shot(page, 'r8-setup-duplicates', false);
});
