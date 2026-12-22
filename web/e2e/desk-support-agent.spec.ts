import { APIRequestContext, Browser, BrowserContext, Page, expect, test } from '@playwright/test';
import { frozen, now, phone, shot } from './kit';

// A second day at the desk, as agents from another desk found it: a support agent opens in
// Service; a hand-over to a team goes to the team and says the agent still sees it; Enter and
// Escape stay inside the list they are in; a case takes its contact's account and its form
// stays still as it fills; a priority says what it does to the promises before it is picked;
// Send says where it goes and leaves a way back; the queue says which promise its time is;
// possible duplicates show on the case; a saved reply goes on many cases; and a view of one's
// own is saved from the queue. Cases a test makes are one more of the demo's customers', and
// everything a test makes is taken away when it ends.

// The browser reads the time from the CRM's clock, as the CRM itself does.
frozen();

const base = () => test.info().project.use.baseURL!;
const LUIS = 3;
const as = (context: BrowserContext, who: number) => context.addCookies([{ name: 'llocal_dev_as', value: String(who), url: base() }]);
const box = (page: Page, kind: 'Reply' | 'Internal note' = 'Reply') => page.getByRole('textbox', { name: kind, exact: true });
const bands = (page: Page) => page.locator(phone() ? '.dq-rows > li.dq-bandp' : '.dq tbody tr.dq-band').locator('.dq-bl');
const told: Record<string, [who: string, account: string, said: string]> = {
  'Steamer will not build pressure': ['Priya Nair', 'Brightwater Hotel Group', 'The steamer on the banquet line runs but never gets up to pressure.'],
  'Steamer still slow': ['Priya Nair', 'Brightwater Hotel Group', 'Following up: still no pressure this morning, and the banquet is at noon.'],
  'Mixer bowl will not lock': ['Theo Abbott', 'Blue Door Bakery', 'The bowl on the 20-quart mixer will not lock in place since it was dropped.'],
  'Hood fan rattles': ['Owen Brandt', 'Elm Street Bistro', 'The hood fan over the fryers rattles on high and smells hot after an hour.'],
  'Griddle heats unevenly': ['Ines Halvorsen', 'Bridger Bowl Lodge', 'The left side of the griddle is much cooler than the right.'],
};
let admin: APIRequestContext;
const own: number[] = [], macros: number[] = [];
/** A view is its maker's own: they take it away. */
const views: { as: APIRequestContext; id: number }[] = [];
let tier1 = 0;
async function maya(browser: Browser) {
  admin = (await browser.newContext({ baseURL: base() })).request;
  tier1 = (await admin.get('/api/records/team?fields=name&limit=50').then(r => r.json())).records.find((t: any) => t.name === 'Tier 1').id;
}
async function contactOf(name: string, account: string) {
  return (await admin.get(`/api/records/contact?q=${encodeURIComponent(name)}&fields=name,account_id&limit=20`).then(r => r.json())).records.find((c: any) => c.name === name && c['account_id.name'] === account);
}
/** A case one of the demo's customers called in, given to Luis in Tier 1 unless it says otherwise. */
async function ownCase(subject: string, more: Record<string, unknown> = {}) {
  const [name, account, words] = told[subject];
  const contact = await contactOf(name, account);
  const kase = await admin.post('/api/records/case', { data: { values: { subject, contact_id: contact.id, account_id: contact.account_id, description: words, origin: 'Phone', owner_id: LUIS + 1, owner_team_id: tier1, ...more } } }).then(r => r.json());
  own.push(kase.id);
  return kase;
}
const caseNow = (id: number) => admin.get(`/api/records/case/${id}`).then(r => r.json());
const n = (k: any) => Number(k.number);
test.afterEach(async () => {
  for (const id of own.splice(0)) await admin.delete(`/api/records/case/${id}`);
  for (const id of macros.splice(0)) await admin.delete(`/api/macros/${id}`);
  for (const v of views.splice(0)) expect((await v.as.delete(`/api/views/${v.id}`)).ok()).toBe(true);
});

test('a support agent opens in Service, and after that in the app they last used', async ({ page, context }) => {
  await as(context, LUIS);
  await page.goto('/');
  await expect(page.getByRole('button', { name: 'App: Service' })).toBeVisible();
  await expect(page.getByRole('navigation', { name: 'Service' }).first().getByRole('link', { name: 'Cases' })).toBeVisible();
  // Home says why its first case is first.
  await expect(page.locator('.h3-why .meta')).toHaveText(/^First: (the soonest promise of yours|late on its promise|the oldest of yours waiting)$/);
  await shot(page, '07-home-service');
  await page.getByRole('button', { name: 'App: Service' }).click();
  await page.getByRole('menuitem', { name: 'Sales' }).click();
  await page.reload();
  await expect(page.getByRole('button', { name: 'App: Sales' })).toBeVisible();
});

test('a hand-over to a team goes to the team, says the agent still sees it, and Escape on the person list leaves only the list', async ({ page, context, browser }) => {
  await maya(browser);
  const kase = await ownCase('Hood fan rattles');
  await as(context, LUIS);
  await page.goto(`/o/case/${kase.id}?view=mine`);
  if (phone()) {
    await page.getByRole('button', { name: /^More: Hand over/ }).click();
    await page.getByRole('menuitem', { name: 'Hand over' }).click();
  } else await page.getByRole('button', { name: /^Owner: Luis Ortega/ }).click();
  await page.getByRole('radio', { name: 'Tier 2' }).click();
  // The team picked, the case goes to the team: nobody on it yet, and the note is for the team.
  const person = page.getByRole('combobox', { name: 'A person' });
  await expect(person).toHaveValue('');
  await expect(person.locator('option:checked')).toHaveText('Anyone in Tier 2');
  const note = page.getByRole('textbox', { name: 'Note for Tier 2 · only your team sees this' });
  await expect(note).toBeVisible();
  await expect(page.locator('.cs-sight')).toHaveText('You’ll still see it, and find it by its number');
  // Escape on the person list leaves that list; the hand-over stays, Tier 2 still picked.
  await person.focus();
  await page.keyboard.press('Escape');
  await expect(note).toBeVisible();
  await expect(page.getByRole('radio', { name: 'Tier 2' })).toHaveAttribute('aria-checked', 'true');
  await note.fill('The fan motor needs a visit: Tier 2 books them.');
  await shot(page, '07-hand-team');
  await page.getByRole('button', { name: 'Hand over', exact: true }).click();
  // As Send does, he goes on to his next case, told who has this one now; Undo brings him back to it, and nothing was handed.
  const told = page.locator('.toast', { hasText: `Tier 2 has #${n(kase)} now` });
  await expect(told).toBeVisible();
  await expect(page).toHaveURL(new RegExp(`/o/case/(?!${kase.id}\\b)\\d+\\?view=mine$`));
  await told.getByRole('button', { name: 'Undo' }).click();
  await expect(page.getByRole('heading', { level: 1, name: kase.subject })).toBeVisible();
  expect((await caseNow(kase.id))['owner_id.name']).toBe('Luis Ortega');
  // Handed again, and let go.
  if (phone()) {
    await page.getByRole('button', { name: /^More: Hand over/ }).click();
    await page.getByRole('menuitem', { name: 'Hand over' }).click();
  } else await page.getByRole('button', { name: /^Owner: Luis Ortega/ }).click();
  await page.getByRole('radio', { name: 'Tier 2' }).click();
  await page.getByRole('textbox', { name: 'Note for Tier 2 · only your team sees this' }).fill('The fan motor needs a visit: Tier 2 books them.');
  await page.getByRole('button', { name: 'Hand over', exact: true }).click();
  await page.locator('.toast', { hasText: `Tier 2 has #${n(kase)} now` }).getByRole('button', { name: 'Dismiss' }).click();
  await expect.poll(async () => { const it = await caseNow(kase.id); return [it['owner_id.name'] ?? null, it['owner_team_id.name']]; }).toEqual([null, 'Tier 2']);
  // Still Luis's to read: the next case's bar leads back to it, whose it is now said in its head, and its number finds it.
  const back = page.locator('.cs-did');
  await expect(back).toContainText(`Handed #${n(kase)} to Tier 2`);
  await back.click();
  await expect(page.getByRole('heading', { level: 1, name: kase.subject })).toBeVisible();
  await expect(page.locator('.cs-sub')).toContainText('Tier 2');
  // Where the reply box was, why there is none now.
  await expect(page.locator('.cs-ro')).toHaveText('Tier 2 has it now: you can read it and find it, not answer it');
  await shot(page, '07-handed-still-seen');
  await page.goto(`/search?q=${encodeURIComponent('#' + n(kase))}`);
  await expect(page.locator('main')).toContainText(kase.subject);
});

test('a saved reply is written with Enter staying in its lists, the whole box taking the caret, and a word when it is saved', async ({ page, context, browser }) => {
  await maya(browser);
  await as(context, LUIS);
  await page.goto('/saved-replies');
  await page.getByRole('button', { name: 'New saved reply' }).click();
  const dialog = page.getByRole('dialog');
  await dialog.getByRole('textbox', { name: 'Name' }).fill('Relight steps');
  const words = dialog.getByRole('textbox', { name: 'Reply text' });
  await dialog.getByRole('button', { name: 'Put in First name' }).click();
  // A press on the empty foot of the box puts the caret after the chip, and what is typed lands there.
  const at = (await words.boundingBox())!;
  await page.mouse.click(at.x + at.width / 2, at.y + at.height - 10);
  await page.keyboard.type(', turn the valve to Pilot and hold it in.');
  await expect(words).toContainText('turn the valve to Pilot and hold it in.');
  // Enter in a list picks there; the form stays open, nothing saved.
  const status = dialog.getByRole('combobox', { name: 'Status' });
  await status.selectOption({ label: 'Pending' });
  await status.focus();
  await page.keyboard.press('Enter');
  await expect(dialog).toBeVisible();
  // Escape in the list leaves the list, not the form.
  await status.focus();
  await page.keyboard.press('Escape');
  await expect(dialog).toBeVisible();
  expect((await (await context.request.get('/api/macros')).json()).some((m: any) => m.name === 'Relight steps')).toBe(false);
  if (!phone()) await expect(dialog.locator('.sv-whose')).toContainText('Only you');
  await shot(page, '07-saved-new');
  await dialog.getByRole('button', { name: 'Save', exact: true }).click();
  await expect(page.getByText('Saved the reply “Relight steps”')).toBeVisible();
  const saved = (await (await context.request.get('/api/macros')).json()).find((m: any) => m.name === 'Relight steps');
  macros.push(saved.id);
  expect(saved.actions[0].text).toBe('{{Contact.FirstName}}, turn the valve to Pilot and hold it in.');
  // Its row says whom it is for and what it sets, in words.
  await expect(page.getByRole('list', { name: 'Saved replies' }).locator('li', { hasText: 'Relight steps' })).toContainText('Only you · sets Status Pending');
});

test('a new case takes its contact’s account, and nothing on its form moves as the contact is picked', async ({ page, context, browser }) => {
  await maya(browser);
  await as(context, LUIS);
  await page.goto('/o/case?view=mine');
  if (phone()) await page.locator('.dq-bar, nav.dock, .tools').getByRole('button', { name: 'New', exact: true }).first().click();
  else await page.locator('.viewbar-a').getByRole('button', { name: 'New' }).click();
  if (phone()) await page.getByRole('menuitem', { name: /^Case/ }).click().catch(() => undefined);
  const dialog = page.getByRole('dialog');
  await dialog.getByRole('textbox', { name: 'Subject' }).fill('Dishwasher leaking');
  const more = dialog.getByRole('button', { name: /Description and more/ });
  // Measured where it rests, once it has risen into place. On a computer the list of matches moves nothing; on a
  // phone the sheet rises to give it room, and the pick moves nothing from where it was seen.
  await dialog.evaluate(el => Promise.all(el.getAnimations({ subtree: true }).map(a => a.finished)));
  let before = (await more.boundingBox())!;
  const contact = dialog.getByRole('combobox', { name: 'Contact' });
  await contact.click();
  await contact.pressSequentially('Hank');
  const hank = page.getByRole('option', { name: /Hank Sorensen/ });
  await expect(hank).toBeVisible();
  if (phone()) before = (await more.boundingBox())!;
  await hank.click();
  await expect(contact).toHaveValue('Hank Sorensen');
  await page.waitForTimeout(300);
  const after = (await more.boundingBox())!;
  expect(Math.round(after.y), 'Description and more stays where it was').toBe(Math.round(before.y));
  // Whom it goes to is on the form: the person who makes it, until a team is picked, which gives it to the team.
  const person = dialog.getByRole('combobox', { name: 'Owner' }), team = dialog.getByRole('combobox', { name: 'Team' });
  await expect(person).toHaveValue('Luis Ortega');
  await team.click();
  await team.pressSequentially('Tier 2');
  await page.getByRole('option', { name: /^Tier 2/ }).click();
  await expect(person).toHaveValue('');
  await more.click();
  await expect(dialog.getByRole('combobox', { name: 'Account' })).toHaveValue('Riverside School District');
  await shot(page, '07-new-case-account');
  await dialog.getByRole('button', { name: 'Save', exact: true }).click();
  await expect(page).toHaveURL(/\/o\/case\/\d+/);
  const id = +page.url().match(/\/o\/case\/(\d+)/)![1];
  own.push(id);
  const made = await caseNow(id);
  expect([made['account_id.name'], made['owner_team_id.name'], made['owner_id'] ?? null]).toEqual(['Riverside School District', 'Tier 2', null]);
});

test('a priority says what it does to the promises before it is picked; a Normal case shows its own', async ({ page, context, browser }) => {
  await maya(browser);
  const kase = await ownCase('Griddle heats unevenly');
  await as(context, LUIS);
  await page.goto(`/o/case/${kase.id}?view=mine`);
  const normal = page.getByRole('button', { name: 'Priority: Normal. Change' });
  await expect(normal).toBeVisible();
  await normal.click();
  const urgent = page.getByRole('menuitem', { name: /^Urgent/ });
  await expect(urgent.locator('.cs-would')).toHaveText(/^Reply(: \d| in \d| due .* after it came in, so late now)/);
  await expect(page.getByRole('menuitem', { name: /^Low/ }).locator('.cs-would')).toHaveText(/^(Reply|Solve)(: | in )/);
  // The company promises High what it promises Normal: the menu says so once, rather than one time twice.
  await expect(page.getByRole('menuitem', { name: /^High/ }).locator('.cs-would')).toHaveText('Same as Normal');
  await shot(page, '07-priority-promises');
  // Asking wrote nothing.
  expect((await caseNow(kase.id)).priority).toBe('Normal');
  await urgent.click();
  await expect(page.getByRole('button', { name: 'Priority: Urgent. Change' })).toBeVisible();
});

test('Send says which case it goes on to; the next one leads back to what was sent; the dock says exactly where a reply goes', async ({ page, context, browser }) => {
  await maya(browser);
  const one = await ownCase('Mixer bowl will not lock');
  await ownCase('Steamer will not build pressure');
  await as(context, LUIS);
  await page.goto(`/o/case/${one.id}?view=mine`);
  await box(page).click();
  await expect(page.locator('.dk-road')).toHaveText('Not mailed: no mailbox is connected. Theo reads it on their page');
  await box(page).fill('A new bowl clamp ships today.');
  const send = page.getByRole('button', { name: /^Send and go to #\d+$/ });
  await expect(send).toBeVisible();
  const next = (await send.getAttribute('aria-label'))!.match(/#(\d+)$/)![1];
  await shot(page, '07-send-names-next');
  await send.click();
  await expect(page).toHaveURL(new RegExp(`/o/case/(?!${one.id}\\b)\\d+`));
  expect(Number((await caseNow(+page.url().match(/\/o\/case\/(\d+)/)![1])).number)).toBe(+next);
  const back = page.locator('.cs-did');
  await expect(back).toContainText(`Reply sent on #${n(one)}`);
  await shot(page, '07-sent-way-back');
  await back.click();
  await expect(page.getByRole('heading', { level: 1, name: one.subject })).toBeVisible();
  await expect(page.getByRole('log', { name: 'Conversation' })).toContainText('A new bowl clamp ships today.');
  // How each message came is said in words beside its mark.
  await expect(page.locator('.cs-via').first()).toHaveText('by phone');
});

test('the queue says which promise each time is, what the ring means, and how priorities differ', async ({ page, context }) => {
  await as(context, LUIS);
  await page.goto('/o/case?view=open');
  const times = page.locator(phone() ? '.dq-rows .dq-l1 :is(.sla,.late,.held)' : '.dq-tl');
  await expect(times.first()).toBeVisible();
  for (const text of await times.allInnerTexts()) if (text.trim()) expect(text.trim()).toMatch(/^(Reply|Solve)( in | late by |: )/);
  const key = page.getByLabel('What the marks mean');
  for (const words of ['Time left on the promise', 'Due within 4 hours', 'Paused: Pending and On hold']) await expect(key).toContainText(words);
  // At risk is exactly what the queue draws red or amber: the Late band and the Next 4 hours band, every clock in the
  // second amber, and no clock after them.
  const counted = async (band: string) => +((await bands(page).filter({ hasText: new RegExp(`^${band}\\s*\\d`) }).locator('.count').allInnerTexts())[0] ?? 0);
  const [late, soon, later] = [await counted('Late'), await counted('Next 4 hours'), await counted('Later')];
  await expect(page.getByRole('navigation', { name: 'Views' }).getByRole('link', { name: /^At risk/ }).locator('.count')).toHaveText(String(late + soon));
  const list = page.locator(phone() ? '.dq-rows' : '.dq');
  await expect(list.locator('app-clock.low')).toHaveCount(soon);
  await expect(list.locator('app-clock:not(.low)')).toHaveCount(later);
  // High is a grey tile, Low an outlined one: told apart at a glance.
  const tile = (level: string) => page.locator(`${phone() ? '.dq-rows' : '.dq'} .pr.${level}`).first();
  const [high, low] = await Promise.all([tile('high').evaluate(el => getComputedStyle(el).backgroundColor), tile('low').evaluate(el => getComputedStyle(el).boxShadow)]);
  expect(high).not.toBe('rgba(0, 0, 0, 0)');
  expect(low).toContain('inset');
  await shot(page, '07-queue-promises');
});

test('a case shows its customer’s other open cases as possible duplicates, the merge a press away', async ({ page, context, browser }) => {
  await maya(browser);
  const first = await ownCase('Steamer will not build pressure');
  const second = await ownCase('Steamer still slow');
  await as(context, LUIS);
  await page.goto(`/o/case/${second.id}?view=mine`);
  if (phone()) await page.getByRole('link', { name: 'Customer' }).click();
  const twins = page.getByRole('region', { name: 'Possible duplicates' });
  await expect(twins).toContainText(first.subject);
  await shot(page, '07-duplicates');
  await twins.getByRole('button', { name: 'Merge' }).click();
  const dialog = page.getByRole('dialog');
  await expect(dialog).toContainText(`#${n(first)}`);
  await dialog.getByRole('button', { name: /^Merge/ }).click();
  await expect.poll(async () => (await caseNow(second.id)).merged_into_id).toBe(first.id);
});

test('one saved reply goes on every case ticked, each with its own customer’s name, after saying what it will do', async ({ page, context, browser }) => {
  test.skip(phone(), 'the queue’s rows are ticked on a computer');
  await maya(browser);
  const one = await ownCase('Hood fan rattles');
  const two = await ownCase('Mixer bowl will not lock');
  await as(context, LUIS);
  await page.goto('/o/case?view=mine');
  for (const k of [one, two]) await page.locator('.dq tbody tr', { hasText: k.subject }).getByRole('checkbox').check();
  await page.getByRole('toolbar').getByRole('button', { name: 'Saved reply' }).click();
  await page.locator('.dq-macros').getByRole('button', { name: /Ask for the model and serial/ }).click();
  await expect(page.locator('.dq-mc')).toContainText('Reply to 2 customers with “Ask for the model and serial”');
  await shot(page, '07-bulk-saved-reply');
  await page.locator('.dq-mc').getByRole('button', { name: 'Send' }).click();
  await expect(page.getByText('Sent “Ask for the model and serial” on 2 cases')).toBeVisible();
  for (const [k, first] of [[one, 'Owen'], [two, 'Theo']] as const) {
    const items = (await admin.get(`/api/cases/${k.id}/conversation`).then(r => r.json())).items;
    expect(items.at(-1).body).toContain(`Hi ${first}, could you send the model and serial number?`);
    expect((await caseNow(k.id)).type).toBe('Problem');
  }
});

test('a view of one’s own is built from the queue with filters and saved as new, and stands among the queue’s tabs', async ({ page, context, browser }) => {
  await maya(browser);
  await as(context, LUIS);
  await page.goto('/o/case?view=mine');
  await page.getByRole('link', { name: 'List views' }).click();
  await expect(page).toHaveURL(/\/o\/case\/views/);
  await expect(page.getByRole('navigation', { name: 'Views' })).toContainText('All');
  if (phone()) {
    await page.getByRole('button', { name: 'Filter', exact: true }).click();
    await page.locator('.fsheet').getByRole('button', { name: 'Open only' }).click();
    if (await page.locator('.fsheet').isVisible()) await page.locator('.fsheet').getByRole('button', { name: 'Done' }).click();
  } else await page.getByRole('button', { name: 'Open only' }).click();
  await page.getByRole('button', { name: /^Save as new/ }).click();
  await page.getByRole('textbox', { name: 'Name' }).fill('Open cases');
  await shot(page, '07-own-view-save');
  await page.getByRole('button', { name: 'Save', exact: true }).last().click();
  await expect(page.getByRole('navigation', { name: 'Views' })).toContainText('Open cases');
  const saved = (await (await context.request.get('/api/catalog')).json()).objects.find((o: any) => o.name === 'case').views.find((v: any) => v.name === 'Open cases');
  views.push({ as: context.request, id: saved.id });
  await page.goto('/o/case?view=mine');
  const tab = page.locator('.dq-ownv', { hasText: 'Open cases' });
  await expect(tab).toBeVisible();
  await shot(page, '07-own-view-tab');
  await tab.click();
  await expect(page).toHaveURL(new RegExp(`/o/case/views\\?view=${saved.id}`));
});

test('a promise the bell says was missed is late on the queue, and the bell dates it when the case says it ran out', async ({ page, context }) => {
  await as(context, LUIS);
  await page.goto('/o/case?view=mine');
  // The demo's invoice came by the form and was never answered: its first reply ran out half a working hour ago, at any hour.
  const invoice = (await (await context.request.get('/api/cases?view=mine&limit=200')).json()).records.find((r: any) => r.subject === 'Invoice shows the wrong tax rate');
  const missed = (await (await context.request.get('/api/notifications?limit=100')).json()).notifications.find((m: any) => m.kind === 'sla_breach' && m.record_id === invoice.id);
  expect(missed.created_at, 'missed when the case says it ran out').toBe(invoice.sla_due_at);
  const row = page.locator(phone() ? '.dq-rows > li.dq-case' : '.dq tbody tr:not(.dq-band)').filter({ hasText: invoice.subject });
  await expect(row.locator('.late')).toHaveText(/^Reply late by /);
});

test('the bell says what its number counts once it is pressed', async ({ page, context }) => {
  await as(context, LUIS);
  await page.goto('/o/case?view=mine');
  const bell = page.getByRole('button', { name: /^Notifications, \d+ unread$/ });
  const count = +(await bell.getAttribute('aria-label'))!.match(/(\d+) unread/)![1];
  await bell.click();
  await expect(page.locator('.bp-n-said')).toHaveText(`${count} unread`);
  await shot(page, '07-bell-says');
});
