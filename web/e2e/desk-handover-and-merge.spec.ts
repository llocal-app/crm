import { APIRequestContext, Browser, BrowserContext, Page, expect, test } from '@playwright/test';
import { frozen, hold, phone, shot } from './kit';

// What tripped agents from another desk on their first day, each a piece of a day at the
// desk: a case never shows another customer's words, even for a moment; a hand-over waits for
// its reason; a case is found by its number; a new case is saved by a press, never by Enter;
// a merge across customers says so and keeps the higher priority; and every mark says what it
// is. Cases a test makes are one more of the demo's customers', taken away when it ends.

// The browser reads the time from the CRM's clock, as the CRM itself does.
frozen();

const base = () => test.info().project.use.baseURL!;
const LUIS = 3, KAI = 5;
const as = (context: BrowserContext, who: number) => context.addCookies([{ name: 'llocal_dev_as', value: String(who), url: base() }]);
const said = (page: Page) => page.getByRole('log', { name: 'Conversation' });
const box = (page: Page, kind: 'Reply' | 'Internal note' = 'Reply') => page.getByRole('textbox', { name: kind, exact: true });
const told: Record<string, [who: string, account: string, said: string]> = {
  'Steamer will not build pressure': ['Priya Nair', 'Brightwater Hotel Group', 'The steamer on the banquet line runs but never gets up to pressure.'],
  'Steamer still slow': ['Priya Nair', 'Brightwater Hotel Group', 'Following up: still no pressure this morning, and the banquet is at noon.'],
  'Mixer bowl will not lock': ['Theo Abbott', 'Blue Door Bakery', 'The bowl on the 20-quart mixer will not lock in place since it was dropped.'],
  'Hood fan rattles': ['Owen Brandt', 'Elm Street Bistro', 'The hood fan over the fryers rattles on high and smells hot after an hour.'],
  'Blast chiller stops mid-cycle': ['Dana Reyes', 'Brightwater Hotel Group', 'The blast chiller stops halfway through a cycle and says the door is open. It is shut.'],
  'Griddle heats unevenly': ['Ines Halvorsen', 'Bridger Bowl Lodge', 'The left side of the griddle is much cooler than the right.'],
};
let admin: APIRequestContext;
const own: number[] = [];
const macros: number[] = [];
const contacts: number[] = [];
let tier1 = 0, tier2 = 0;
async function maya(browser: Browser) {
  admin = (await browser.newContext({ baseURL: base() })).request;
  const teams = (await admin.get('/api/records/team?fields=name&limit=50').then(r => r.json())).records;
  tier1 = teams.find((t: any) => t.name === 'Tier 1').id;
  tier2 = teams.find((t: any) => t.name === 'Tier 2').id;
}
/** A case one of the demo's customers called in, given to Tier 1, and to someone when it says so. */
async function ownCase(subject: string, more: Record<string, unknown> = {}) {
  const [name, account, words] = told[subject];
  const contact = (await admin.get(`/api/records/contact?q=${encodeURIComponent(name)}&fields=name,account_id&limit=20`).then(r => r.json())).records.find((c: any) => c.name === name && c['account_id.name'] === account);
  const kase = await admin.post('/api/records/case', { data: { values: { subject, contact_id: contact.id, account_id: contact.account_id, description: words, origin: 'Phone', owner_id: null, owner_team_id: tier1, ...more } } }).then(r => r.json());
  own.push(kase.id);
  return kase;
}
const caseNow = (id: number) => admin.get(`/api/records/case/${id}`).then(r => r.json());
const n = (k: any) => Number(k.number);
/** Goes to an address inside the app the way its own links do: the page is not loaded again. */
const within = (page: Page, path: string) => page.evaluate(p => { history.pushState({}, '', p); dispatchEvent(new PopStateEvent('popstate')); }, path);
/** From now on, whether words were ever drawn on the page while the head named another case. */
const watchFor = (page: Page, subject: string, words: string[]) =>
  page.evaluate(([subject, words]) => {
    (window as any).leaked = '';
    const look = () => {
      const head = document.querySelector('.cs-t h1')?.textContent ?? '', talk = document.querySelector('[role=log]')?.textContent ?? '';
      if (head.includes(subject as string)) for (const w of words as string[]) if (talk.includes(w) || head.includes(w)) (window as any).leaked ||= w;
    };
    new MutationObserver(look).observe(document.body, { subtree: true, childList: true, characterData: true });
  }, [subject, words] as const);
/** Where a test made cases private to their teams, every case in support is readable again after it, as the demo has it. */
let privately = false;
test.afterEach(async () => {
  if (privately) expect((await admin.patch('/api/setup/access/objects/case', { data: { default_access: 'read' } })).ok()).toBe(true);
  privately = false;
  for (const id of own.splice(0)) await admin.delete(`/api/records/case/${id}`);
  for (const id of macros.splice(0)) await admin.delete(`/api/macros/${id}`);
  for (const id of contacts.splice(0)) await admin.delete(`/api/records/contact/${id}`);
});

test('one customer’s words are never drawn on another’s case, not even while a late answer arrives', async ({ page, context, browser }) => {
  await maya(browser);
  const steamer = await ownCase('Steamer will not build pressure', { owner_id: LUIS + 1 });
  const slow = await ownCase('Steamer still slow', { owner_id: LUIS + 1 });
  const mixer = await ownCase('Mixer bowl will not lock', { owner_id: LUIS + 1 });
  await admin.post(`/api/cases/${slow.id}/merge`, { data: { into: steamer.id } });
  await as(context, LUIS);
  // A case with another merged into it shows what that one's customer said when it was made.
  await page.goto(`/o/case/${steamer.id}?view=mine`);
  await expect(said(page)).toContainText(told['Steamer still slow'][2]);
  await watchFor(page, mixer.subject, [told['Steamer still slow'][2], told['Steamer will not build pressure'][2], steamer.subject]);
  // On to another customer's case, as Next goes: nothing of the first is drawn on it.
  await within(page, `/o/case/${mixer.id}?view=mine`);
  await expect(page.getByRole('heading', { level: 1, name: mixer.subject })).toBeVisible();
  await expect(said(page)).toContainText(told['Mixer bowl will not lock'][2]);
  await page.waitForTimeout(500);
  expect(await page.evaluate(() => (window as any).leaked)).toBe('');

  // A change of status whose answer is late lands after the agent has moved on: it is never drawn on the case now open.
  await within(page, `/o/case/${steamer.id}?view=mine`);
  await expect(page.getByRole('heading', { level: 1, name: steamer.subject })).toBeVisible();
  const release = await hold(page, new RegExp(`/api/cases/${steamer.id}/submit`));
  await page.getByRole('button', { name: /^Status: Open/ }).click();
  await page.getByRole('menuitem', { name: 'On hold' }).click();
  await watchFor(page, mixer.subject, [told['Steamer still slow'][2], told['Steamer will not build pressure'][2], steamer.subject]);
  await within(page, `/o/case/${mixer.id}?view=mine`);
  await expect(said(page)).toContainText(told['Mixer bowl will not lock'][2]);
  const answered = page.waitForResponse(new RegExp(`/api/cases/${steamer.id}/submit`));
  await release();
  await answered;
  await page.waitForTimeout(800);
  await expect(page.getByRole('heading', { level: 1 })).toHaveText(mixer.subject);
  expect(await page.evaluate(() => (window as any).leaked)).toBe('');
  expect((await caseNow(steamer.id))['stage_id.name']).toBe('On hold');
});

test('a hand-over waits for its reason, and a case handed out of sight says who has it now', async ({ page, context, browser }) => {
  await maya(browser);
  // A company whose cases are private to their teams: a case handed to another team leaves the agent's sight.
  expect((await admin.patch('/api/setup/access/objects/case', { data: { default_access: 'private' } })).ok()).toBe(true);
  privately = true;
  const kase = await ownCase('Blast chiller stops mid-cycle', { owner_id: LUIS + 1 });
  await as(context, LUIS);
  await page.goto(`/o/case/${kase.id}?view=mine`);
  if (phone()) {
    await page.getByRole('button', { name: /^More: Hand over/ }).click();
    await page.getByRole('menuitem', { name: 'Hand over' }).click();
  } else await page.getByRole('button', { name: /^Owner: Luis Ortega/ }).click();
  await page.getByRole('radio', { name: 'Tier 2' }).click();
  // With a team picked, nobody yet means anyone in it.
  const person = page.getByRole('combobox', { name: 'A person' });
  await expect(person.locator('option').first()).toHaveText('Anyone in Tier 2');
  await person.selectOption({ label: 'Kai Wen' });
  // Enter on the person picked goes on to the note: nothing is handed over yet.
  await person.focus();
  await page.keyboard.press('Enter');
  const note = page.getByRole('textbox', { name: 'Note for Kai · only your team sees this' });
  await expect(note).toBeFocused();
  // That he will no longer see it is said before it goes.
  await expect(page.locator('.cs-sight')).toHaveText('Once it’s theirs, you won’t see it');
  expect((await caseNow(kase.id))['owner_id.name']).toBe('Luis Ortega');
  await note.fill('Same fault as last month: the door switch. Needs a visit.');
  await shot(page, '06-hand');
  await page.getByRole('button', { name: 'Hand over', exact: true }).click();
  // As Send does, he goes on to the next case of his queue, told who has this one now, with Undo while it is held.
  const told = page.locator('.toast', { hasText: `Kai Wen · Tier 2 has #${n(kase)} now` });
  await expect(told.getByRole('button', { name: 'Undo' })).toBeVisible();
  await expect(page).toHaveURL(new RegExp(`/o/case/(?!${kase.id}\\b)\\d+\\?view=mine$`));
  await expect(page.getByRole('heading', { level: 1 })).not.toHaveText(kase.subject);
  await shot(page, '06-handed-next');
  // Let go, the toast hands it over, with its note.
  await told.getByRole('button', { name: 'Dismiss' }).click();
  await expect.poll(async () => { const it = await caseNow(kase.id); return [it['owner_id.name'], it['owner_team_id.name']]; }).toEqual(['Kai Wen', 'Tier 2']);
  const talk = (await admin.get(`/api/cases/${kase.id}/conversation`).then(r => r.json())).items;
  expect(talk.at(-1).body).toBe('Same fault as last month: the door switch. Needs a visit.');
  // Tier 2 is not Luis's: back to it, it says who has it now, once, and why it is not there.
  await page.goBack();
  await expect(page.getByRole('heading', { name: 'Kai Wen · Tier 2 has this case now' })).toBeVisible();
  await expect(page.getByText('It’s no longer yours to see.')).toBeVisible();
  await shot(page, '06-handed');
});

test('a case is found by its number, and called by its subject', async ({ page, context, browser }) => {
  await maya(browser);
  const kase = await ownCase('Hood fan rattles', { owner_id: LUIS + 1 });
  await as(context, LUIS);
  await page.goto('/o/case?view=mine');
  if (phone()) await page.getByRole('button', { name: /^Search/ }).first().click();
  const field = page.getByRole('combobox', { name: /Search everything/ });
  for (const typed of [`${n(kase)}`, `#${n(kase)}`]) {
    await field.fill(typed);
    const hit = page.locator('#launcher a.opt', { hasText: kase.subject });
    await expect(hit).toBeVisible();
    await expect(hit).toContainText(`Case · #${n(kase)}`);
  }
  await shot(page, '06-search-number', false);
  await page.keyboard.press('Escape');
  await page.goto(`/search?q=${n(kase)}`);
  await expect(page.locator('main')).toContainText(kase.subject);
});

test('a new case is saved by a press, never by Enter; one with no customer leads to where the contact is added', async ({ page, context, browser }) => {
  await maya(browser);
  await as(context, LUIS);
  await page.goto('/o/case?view=mine');
  if (phone()) await page.getByRole('button', { name: 'New', exact: true }).first().click();
  else await page.locator('.viewbar-a').getByRole('button', { name: 'New' }).click();
  if (phone()) await page.getByRole('menuitem', { name: /^Case/ }).click().catch(() => undefined);
  const filter = encodeURIComponent(JSON.stringify([{ field: 'subject', op: '=', value: 'Dishwasher leaking' }]));
  const before = (await admin.get(`/api/records/case?filter=${filter}`).then(r => r.json())).records.length;
  const dialog = page.getByRole('dialog');
  const subject = dialog.getByRole('textbox', { name: 'Subject' });
  await subject.fill('Dishwasher leaking');
  await subject.press('Enter');
  // Enter moved on: the dialog is still open and nothing was saved.
  await expect(dialog).toBeVisible();
  await expect(subject).not.toBeFocused();
  expect((await admin.get(`/api/records/case?filter=${filter}`).then(r => r.json())).records).toHaveLength(before);
  await dialog.getByRole('button', { name: phone() ? 'Close' : 'Cancel' }).click();

  // A case with no customer finds one where it is missing: a contact picked in the customer's card, which brings their account.
  const bare = await admin.post('/api/records/case', { data: { values: { subject: 'Dishwasher leaking', owner_id: LUIS + 1, owner_team_id: tier1 } } }).then(r => r.json());
  own.push(bare.id);
  await page.goto(`/o/case/${bare.id}`);
  const card = async () => { if (phone()) await page.getByRole('link', { name: 'Customer' }).click(); };
  await card();
  await page.getByRole('button', { name: 'Add a contact' }).click();
  const find = page.getByRole('combobox', { name: 'Contact' });
  await expect(find).toBeFocused();
  await expect(page.getByRole('dialog')).toHaveCount(0);
  await find.pressSequentially('Hank');
  await expect(page.getByRole('option', { name: /Hank Sorensen/ })).toBeVisible();
  // What was typed can be a new contact, offered last.
  await expect(page.getByRole('option').last()).toContainText('New contact “Hank”');
  await shot(page, '06-add-contact');
  await page.getByRole('option', { name: /Hank Sorensen/ }).click();
  await expect.poll(async () => { const it = await caseNow(bare.id); return [it['contact_id.name'], it['account_id.name']]; }).toEqual(['Hank Sorensen', 'Riverside School District']);
  await expect(page.locator('.cs-cust')).toContainText('Hank Sorensen');
  await shot(page, '06-add-contact-picked');

  // Someone not yet a contact is made from the name typed, and is the case's customer once saved.
  const other = await admin.post('/api/records/case', { data: { values: { subject: 'Ice bin door cracked', owner_id: LUIS + 1, owner_team_id: tier1 } } }).then(r => r.json());
  own.push(other.id);
  await page.goto(`/o/case/${other.id}`);
  await card();
  await page.getByRole('button', { name: 'Add a contact' }).click();
  await page.getByRole('combobox', { name: 'Contact' }).pressSequentially('Rhea Lindqvist');
  await page.getByRole('option', { name: 'New contact “Rhea Lindqvist”' }).click();
  await expect(dialog.getByRole('textbox', { name: 'Last name' })).toHaveValue('Lindqvist');
  await shot(page, '06-add-contact-new');
  await dialog.getByRole('button', { name: 'Save', exact: true }).click();
  await expect.poll(async () => (await caseNow(other.id))['contact_id.name']).toBe('Rhea Lindqvist');
  contacts.push((await caseNow(other.id)).contact_id);
});

test('a merge across customers says so and asks, and the case that stays keeps the higher priority', async ({ page, context, browser }) => {
  await maya(browser);
  const high = await ownCase('Griddle heats unevenly', { owner_id: LUIS + 1, priority: 'High' });
  const urgent = await ownCase('Mixer bowl will not lock', { owner_id: LUIS + 1, priority: 'Urgent' });
  await as(context, LUIS);
  await page.goto(`/o/case/${urgent.id}`);
  await page.getByRole('button', { name: /^More: Hand over/ }).click();
  await page.getByRole('menuitem', { name: 'Merge' }).click();
  const dialog = page.getByRole('dialog');
  await dialog.getByRole('searchbox', { name: 'Find a case' }).fill(`${n(high)}`);
  await dialog.getByRole('option', { name: new RegExp(high.subject) }).click();
  await expect(dialog.getByRole('alert')).toContainText('These are two customers’ cases: Theo Abbott and Ines Halvorsen.');
  await expect(dialog).toContainText(`#${n(high)} becomes Urgent, the higher of the two`);
  await shot(page, '06-merge-apart');
  await dialog.getByRole('button', { name: 'Merge anyway' }).click();
  await expect(page.getByText(`Merged into #${n(high)}, now Urgent`)).toBeVisible();
  expect((await caseNow(high.id)).priority).toBe('Urgent');
});

test('priority changes where it is shown; a note added says so on its case; the solved case offers a follow-up', async ({ page, context, browser }) => {
  await maya(browser);
  const one = await ownCase('Griddle heats unevenly', { owner_id: LUIS + 1, priority: 'High' });
  const two = await ownCase('Hood fan rattles', { owner_id: LUIS + 1 });
  await as(context, LUIS);
  await page.goto(`/o/case/${one.id}?view=mine`);
  await page.getByRole('button', { name: 'Priority: High. Change' }).click();
  // Each level says what it promises; one that promises what the level before it does says so, not the same time twice.
  await expect(page.getByRole('menuitem', { name: /^Normal/ }).locator('.cs-would')).toHaveText(/^Reply(: | in | due )/);
  await expect(page.getByRole('menuitem', { name: /^High/ }).locator('.cs-would')).toHaveText('Same as Normal');
  await shot(page, '06-priority');
  await page.getByRole('menuitem', { name: 'Urgent' }).click();
  await expect(page.getByRole('button', { name: 'Priority: Urgent. Change' })).toBeVisible();
  expect((await caseNow(one.id)).priority).toBe('Urgent');
  // A Normal case says nothing of its priority: the menu sets it.
  await page.goto(`/o/case/${two.id}?view=mine`);
  await page.getByRole('button', { name: /^More: Hand over/ }).click();
  await page.getByRole('menuitem', { name: 'Priority' }).click();
  await page.getByRole('menuitem', { name: 'High' }).click();
  await expect(page.getByRole('button', { name: 'Priority: High. Change' })).toBeVisible();

  // A note, and on, which is the choice beside Add note: the toast says the note was added, on the case it was added to.
  await page.goto(`/o/case/${one.id}?view=mine`);
  await box(page).click();
  await page.getByRole('radio', { name: 'Note' }).click();
  await box(page, 'Internal note').fill('Asked the bakery for a photo of the burner.');
  await page.getByRole('button', { name: /^Add note and go to/ }).click();
  await expect(page.locator('.toast', { hasText: `Note added to #${n(one)}` })).toBeVisible();

  // Solved, the case offers a follow-up: a case of its own, with this one as its parent.
  await admin.post(`/api/cases/${two.id}/solve`, { data: { body: 'Tightened the fan cage.' } });
  await page.goto(`/o/case/${two.id}`);
  await expect(page.locator('.dk.done')).toContainText(/Solved /);
  await shot(page, '06-solved');
  await page.getByRole('button', { name: 'Follow-up case' }).click();
  const dialog = page.getByRole('dialog');
  await expect(dialog.getByRole('textbox', { name: 'Subject' })).toHaveValue(`Follow-up: ${two.subject}`);
  await dialog.getByRole('button', { name: 'Save', exact: true }).click();
  await expect(page.getByText(new RegExp(`follows up #${n(two)}$`))).toBeVisible();
  const made = +page.url().match(/\/o\/case\/(\d+)/)![1];
  own.push(made);
  expect((await caseNow(made)).parent_id).toBe(two.id);
});

test('every mark of the queue is said at its foot; many changed at once can be undone; ticked rows keep their tints', async ({ page, context, browser }) => {
  await maya(browser);
  const one = await ownCase('Griddle heats unevenly', { owner_id: LUIS + 1 });
  const two = await ownCase('Hood fan rattles', { owner_id: LUIS + 1 });
  await as(context, LUIS);
  await page.goto('/o/case?view=mine');
  const key = page.getByLabel('What the marks mean');
  for (const words of ['Urgent', 'High', 'Low', 'The customer wrote last', 'Time left on the promise', 'Due within 4 hours', 'Paused: Pending and On hold']) await expect(key).toContainText(words);
  // An urgent row's dark edge is drawn in the key beside its tile.
  await expect(key.locator('.dq-edge')).toBeVisible();
  if (phone()) return shot(page, '06-queue-key');
  for (const subject of [one.subject, two.subject]) await page.locator('.dq tbody tr', { hasText: subject }).getByRole('checkbox').check();
  // A ticked row keeps its status's tint.
  const chip = page.locator('.dq tbody tr', { hasText: one.subject }).locator('.st');
  expect(await chip.evaluate(el => getComputedStyle(el).backgroundColor)).not.toBe('rgb(255, 255, 255)');
  await shot(page, '06-queue-ticked');
  await page.getByRole('button', { name: 'Clear the selection' }).click();
  // A single key typed with nothing focused says what it did, and where every key is listed.
  await page.keyboard.press('j');
  await expect(page.getByText('J is a shortcut: Next row. Shortcuts lists them all')).toBeVisible();
  await expect(page.getByRole('button', { name: 'Keyboard shortcuts' })).toContainText('Shortcuts');
  await page.getByRole('button', { name: 'Dismiss' }).click();
  for (const subject of [one.subject, two.subject]) await page.locator('.dq tbody tr', { hasText: subject }).getByRole('checkbox').check();
  await page.getByRole('toolbar').getByRole('button', { name: 'Status' }).click();
  await page.getByRole('menuitem', { name: 'Pending' }).click();
  await expect(page.getByText('2 cases set to Pending')).toBeVisible();
  await shot(page, '06-queue-undo');
  await page.getByRole('button', { name: 'Undo' }).click();
  await expect.poll(async () => [(await caseNow(one.id))['stage_id.name'], (await caseNow(two.id))['stage_id.name']]).toEqual(['Open', 'Open']);
  // Searched for, the keys lead to the queue, where Shortcuts lists them, and the line says so.
  await page.getByRole('combobox', { name: /Search everything/ }).fill('keyboard shortcuts');
  const place = page.locator('#launcher a.opt', { hasText: 'Keyboard shortcuts' });
  await expect(place).toContainText('? lists them on the queue and on a case');
  await place.click();
  await expect(page).toHaveURL(/\/o\/case/);
  await page.getByRole('button', { name: 'Keyboard shortcuts' }).click();
  await expect(page.locator('.cpop.keys')).toContainText('Next row');
});

test('the customer’s ratings open to the cases rated; a picture never hides the newest message; the reply tools say what they are', async ({ page, context }) => {
  await as(context, LUIS);
  const ice = (await (await context.request.get(`/api/records/case?filter=${encodeURIComponent(JSON.stringify([{ field: 'subject', op: '=', value: 'Ice machine not dropping ice' }]))}&fields=subject`)).json()).records[0];
  await page.goto(`/o/case/${ice.id}`);
  if (phone()) await page.getByRole('link', { name: 'Customer' }).click();
  await page.getByRole('button', { name: /Their ratings/ }).click();
  const pop = page.locator('.cpop.cs-ratings');
  await expect(pop).toContainText('Milk cooler lid hinge');
  await shot(page, '06-ratings');
  // A case named both here and under Other cases carries one date, with its word, in both.
  const rated = new Map<string, string>();
  for (const row of await pop.locator('.rel-row').all()) rated.set(await row.locator('.t').innerText(), await row.locator('.m').innerText());
  await page.keyboard.press('Escape');
  let both = 0;
  for (const row of await page.getByRole('region', { name: 'Other cases' }).locator('.rel-row').all()) {
    const subject = await row.locator('.t').innerText();
    if (!rated.has(subject)) continue;
    both++;
    expect(await row.locator('.m').innerText()).toBe(rated.get(subject));
    expect(rated.get(subject)).toMatch(/ · Solved /);
  }
  expect(both, 'a case is named in both places').toBeGreaterThan(0);

  // The cooler's case has a photo in the customer's words: it opens at our newest reply, whole, above the dock.
  const cooler = (await (await context.request.get(`/api/records/case?filter=${encodeURIComponent(JSON.stringify([{ field: 'subject', op: '=', value: 'Walk-in cooler alarm keeps sounding' }]))}&fields=subject`)).json()).records[0];
  await page.goto(`/o/case/${cooler.id}`);
  await expect.poll(() => page.locator('.cs-img').evaluate((img: HTMLImageElement) => img.complete && img.naturalWidth > 0)).toBe(true);
  const last = said(page).locator('.cs-m').last();
  await expect(last).toContainText('That gap is the gasket');
  await expect.poll(async () => {
    const [m, dock] = await Promise.all([last.boundingBox(), page.locator('.cs-foot').boundingBox()]);
    return m!.y + m!.height <= dock!.y + 2;
  }, { message: 'the newest message stands whole above the dock' }).toBe(true);
  // The first message shown under "N earlier" stands under its day's line: its own, or, where that is out of sight above
  // it, the same line under the pill.
  const first = said(page).locator('.cs-m:not(.cut)').first();
  const day = await first.evaluate(m => { for (let e = m.previousElementSibling; e; e = e.previousElementSibling) if (e.classList.contains('cs-day')) return e.classList.contains('cut') ? e.textContent!.trim() : ''; return ''; });
  if (day) await expect(page.locator('.cs-dayup > span')).toHaveText(day);
  else await expect(page.locator('.cs-dayup')).toHaveCount(0);
  await shot(page, '06-photo');

  // The bookmark and the book say what they are, on a phone too.
  await box(page).click();
  await expect(page.locator('.dk-tool', { hasText: 'Saved replies' })).toBeVisible();
  await expect(page.locator('.dk-tool', { hasText: 'Articles' })).toBeVisible();
  await shot(page, '06-dock-tools');
});

test('saved replies have a place of their own, and one sets the status and gives the case to a person', async ({ page, context, browser }) => {
  await maya(browser);
  await as(context, LUIS);
  await page.goto('/saved-replies');
  const list = page.getByRole('list', { name: 'Saved replies' });
  await expect(list).toContainText('Ask for the model and serial');
  await expect(list.locator('li', { hasText: 'Ask for the model and serial' })).toContainText('Everyone');
  await expect(list.locator('li', { hasText: 'Book field service' })).toContainText('Tier 1 team');
  await expect(list.locator('li', { hasText: 'Glad it works' })).toContainText('Only you');
  await shot(page, '06-saved-replies');
  await page.getByRole('button', { name: 'New saved reply' }).click();
  const dialog = page.getByRole('dialog');
  await dialog.getByRole('textbox', { name: 'Name' }).fill('Relight steps');
  const words = dialog.getByRole('textbox', { name: 'Reply text' });
  await words.click();
  await words.pressSequentially('Turn the valve to Pilot, hold it in and press the igniter.');
  await dialog.getByRole('combobox', { name: 'Status' }).selectOption({ label: 'Pending' });
  await dialog.getByRole('combobox', { name: 'Person' }).selectOption({ label: 'Kai Wen' });
  await shot(page, '06-saved-new');
  await dialog.getByRole('button', { name: 'Save', exact: true }).click();
  await expect(dialog).toHaveCount(0);
  const row = list.locator('li', { hasText: 'Relight steps' });
  await expect(row).toContainText('Only you');
  await expect(row).toContainText('Status Pending');
  await expect(row).toContainText('to Kai Wen');
  const saved = (await (await context.request.get('/api/macros')).json()).find((m: any) => m.name === 'Relight steps');
  macros.push(saved.id);
});
