import { APIRequestContext, Browser, BrowserContext, Page, expect, test } from '@playwright/test';
import { frozen, hold, phone, shot } from './kit';

// The support desk: the queue, a case with its conversation and reply dock, and what two
// agents see of each other. An agent clears a queue here without thinking about the tool, so
// each test is a piece of that day. The demo's desk is one world (seed_test.go): its customers
// are each one contact at their account, with the cases they have had. A case a test makes is
// one more of theirs, called in or mailed by one of them, made by Maya as the desk's phone and
// mail would and taken away when the test ends; the demo's own cases are only read.

// The browser reads the time from the CRM's clock, as the CRM itself does.
frozen();

const base = () => test.info().project.use.baseURL!;
const LUIS = 3;
const as = (context: BrowserContext, who: number) => context.addCookies([{ name: 'llocal_dev_as', value: String(who), url: base() }]);
const strip = (link: string) => link.replace(/^https?:\/\/[^/]+/, '');
const rows = (page: Page) => page.locator(phone() ? '.dq-rows > li.dq-case' : '.dq tbody tr:not(.dq-band)');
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
let tier1 = 0;
/** Maya, who makes what a test needs and takes it away. */
async function maya(browser: Browser) {
  made.admin = (await browser.newContext({ baseURL: base() })).request;
  const teams = (await made.admin.get('/api/records/team?fields=name&limit=50').then(r => r.json())).records;
  tier1 = teams.find((t: any) => t.name === 'Tier 1').id;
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
test.afterEach(async () => {
  for (const o of made.own.splice(0)) await made.admin.delete(`/api/records/case/${o.kase.id}`);
  for (const m of made.macros.splice(0)) await made.admin.delete(`/api/macros/${m}`);
});
const caseNow = (id: number) => made.admin.get(`/api/records/case/${id}`).then(r => r.json());
const talk = (id: number) => made.admin.get(`/api/cases/${id}/conversation`).then(r => r.json()).then(t => t.items as any[]);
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
const drawn = (page: Page) => page.evaluate(() => new Promise(done => requestAnimationFrame(() => requestAnimationFrame(done))));

test('one customer’s words are never drawn on another’s case, not even while a late answer arrives', async ({ page, context, browser }) => {
  await maya(browser);
  const steamer = (await ownCase('Steamer will not build pressure', { owner_id: LUIS + 1 })).kase;
  const slow = (await ownCase('Steamer still slow', { owner_id: LUIS + 1 })).kase;
  const mixer = (await ownCase('Mixer bowl will not lock', { owner_id: LUIS + 1 })).kase;
  await made.admin.post(`/api/cases/${slow.id}/merge`, { data: { into: steamer.id } });
  await as(context, LUIS);
  // A case with another merged into it shows what that one's customer said when it was made.
  await page.goto(`/o/case/${steamer.id}?view=mine`);
  await expect(said(page)).toContainText(told['Steamer still slow'][1]);
  await watchFor(page, mixer.subject, [told['Steamer still slow'][1], told['Steamer will not build pressure'][1], steamer.subject]);
  // On to another customer's case, as Next goes: nothing of the first is drawn on it.
  await within(page, `/o/case/${mixer.id}?view=mine`);
  await expect(page.getByRole('heading', { level: 1, name: mixer.subject })).toBeVisible();
  await expect(said(page)).toContainText(told['Mixer bowl will not lock'][1]);
  await drawn(page);
  expect(await page.evaluate(() => (window as any).leaked)).toBe('');

  // A change of status whose answer is late lands after the agent has moved on: it is never drawn on the case now open.
  await within(page, `/o/case/${steamer.id}?view=mine`);
  await expect(page.getByRole('heading', { level: 1, name: steamer.subject })).toBeVisible();
  const release = await hold(page, new RegExp(`/api/cases/${steamer.id}/submit`));
  await page.getByRole('button', { name: /^Status: Open/ }).click();
  await page.getByRole('menuitem', { name: 'On hold' }).click();
  await watchFor(page, mixer.subject, [told['Steamer still slow'][1], told['Steamer will not build pressure'][1], steamer.subject]);
  await within(page, `/o/case/${mixer.id}?view=mine`);
  await expect(said(page)).toContainText(told['Mixer bowl will not lock'][1]);
  const answered = page.waitForResponse(new RegExp(`/api/cases/${steamer.id}/submit`));
  await release();
  await answered;
  await drawn(page);
  await expect(page.getByRole('heading', { level: 1 })).toHaveText(mixer.subject);
  expect(await page.evaluate(() => (window as any).leaked)).toBe('');
  expect((await caseNow(steamer.id))['stage_id.name']).toBe('On hold');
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
  expect(firstLine.y - (head.y + head.height)).toBeLessThan(60);
  // The head is one line: number, status, priority and whose it is, each in words beside its mark, and its promises, which stand nowhere else.
  await expect(page.locator('.cs-sub .st')).toHaveText('New');
  await expect(page.locator('.cs-sub .cs-pr > span')).toHaveText('Urgent');
  await expect(page.locator('.cs-sub .cs-pr .pr.urgent')).toBeVisible();
  await expect(page.locator('.cs-sub .cs-own')).toHaveText('T1Tier 1');
  await expect(page.locator('.cs-sub').getByRole('button', { name: 'Take' })).toBeVisible();
  await expect(page.locator('.cs-sub app-clock')).toHaveText([/^Reply(: | in )/, /^Solve(: | in )/]);
  await expect(page.locator(':is(.sla, .late):visible')).toHaveCount(2);
  const marks = await page.locator('.cs-sub > *').evaluateAll(all => all.map(e => e.getBoundingClientRect()).map(r => r.top + r.height / 2));
  expect(Math.max(...marks) - Math.min(...marks), 'the marks stand on one line').toBeLessThan(6);
  // Their words wait on an answer: the dock's top edge says who waits and for how long.
  await expect(page.locator('.cs-wait')).toHaveText(/waiting \d+[mhd]/);
  await expect(page.locator('.cs-wait .av')).toHaveAttribute('title', 'Carla Mendes');
  // Nobody has it: the dock's edge says what answering will do, where the answer is written.
  await expect(page.locator('.cs-takes')).toHaveText('Answering takes it');
  // Sending will move this New case to Open, and the dock says so before it does: on a computer every status stands a press away.
  await expect(page.locator('.dk-from .was')).toHaveText('New');
  await expect(page.locator('.dk-as [aria-checked=true]')).toHaveText('Open');
  await expect(page.getByRole('radiogroup', { name: 'Submit as' }).getByRole('radio')).toHaveText(['Open', 'Pending', 'On hold', 'Solved']);
  // Beside it: who she is, where, and the case she had before. Nothing is said of what there is none of.
  const rail = page.getByRole('complementary', { name: 'Customer' });
  await expect(rail).toContainText('Carla Mendes');
  await expect(rail).toContainText('St. Anne’s Hospital');
  await expect(rail.getByRole('region', { name: 'Other cases' })).toContainText('Tray line belt squeals');
  await expect(rail).toContainText('1 of 1 good');
  await expect(rail).not.toContainText(/first case|Not rated/);
  await expect(page.locator('.cs-nav:visible .meta')).toHaveText(/^\d+ of \d+$/);
  await shot(page, '05-case-new');

  // A saved reply: its words go in with the customer's name; what it sets waits as a chip.
  await box(page).click();
  // A bookmark and a book are not acts everyone knows: on a computer each tool says what it opens.
  await expect(page.getByRole('button', { name: 'Saved replies' })).toHaveText('Saved replies');
  await expect(page.getByRole('button', { name: 'Insert an article' })).toHaveText('Articles');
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
  await expect(page.locator('.dk-as [aria-checked=true]')).toHaveText('Pending');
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
  await expect(page.locator('.cs-sub .cs-own')).toContainText('Tier 1');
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
  await expect(dialog.getByRole('button', { name: 'Cancel' })).toBeVisible();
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
  const others = page.getByRole('complementary', { name: 'Customer' }).getByRole('region', { name: 'Other cases' });
  await expect(others).toContainText('Steamer gasket order');
  await expect(others.locator('.rel-row', { hasText: two.kase.subject })).toContainText('Merged into this case');
  await shot(page, '05-case-merged');

  // The merge's toast has been read: it is put away before the next act.
  for (const d of await page.getByRole('button', { name: 'Dismiss' }).all()) await d.click();
  // Handed over, with a note for whoever takes it: from the owner's own mark, or the menu.
  await page.getByRole('button', { name: /^Owner: Luis Ortega/ }).click();
  await expect(page.getByRole('heading', { name: 'Hand over to' })).toBeVisible();
  await page.getByRole('radio', { name: 'Tier 2' }).click();
  await page.getByRole('combobox', { name: 'A person' }).selectOption({ label: 'Kai Wen' });
  const note = page.getByRole('textbox', { name: 'Note for Kai · only your team sees this' });
  await note.fill('Second visit: check the pressure relief valve.');
  // Its note is on the paper notes are on, dashed, with the caret in it too.
  expect(await page.locator('.cs-hn').evaluate(el => getComputedStyle(el).borderStyle)).toBe('dashed');
  // The panel hangs over the page and squeezes nothing: the conversation keeps its width, and Send its row.
  expect((await page.locator('.cs-main').boundingBox())!.width).toBeGreaterThan(600);
  const [tools, go] = await Promise.all([page.locator('.dk-tools'), page.locator('.dk-go')].map(l => l.boundingBox()));
  expect(Math.abs(tools!.y + tools!.height / 2 - (go!.y + go!.height / 2))).toBeLessThan(3);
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

test('a case on a phone is Conversation and Customer, with Send pinned; one that is gone says so', { tag: '@phone' }, async ({ page, context, browser }) => {
  await maya(browser);
  await as(context, LUIS);
  const clean = watch(page);
  const kase = (await (await context.request.get(`/api/records/case?q=${encodeURIComponent('Walk-in cooler alarm keeps sounding')}&fields=subject&limit=1`)).json()).records[0];
  const release = await hold(page, /\/api\/(records\/case\/\d+$|cases\/\d+\/conversation)/);
  await page.goto(`/o/case/${kase.id}?view=mine`);
  await expect(page.getByRole('status', { name: 'Loading' })).toBeVisible();
  // What waits holds the shape of what is coming: the tile, the title and its line of marks, the tabs on a phone, the dock.
  const shapes = { tile: (await page.locator('.cs-t .tile').boundingBox())!, title: (await page.locator('.cs-skh').boundingBox())!, marks: (await page.locator('.cs-skel .cs-sub').boundingBox())! };
  await expect(page.locator('.cs-tabs a')).toHaveText(['Conversation', 'Customer']);
  await shot(page, '05-case-loading');
  await release();
  await expect(page.getByRole('heading', { level: 1, name: 'Walk-in cooler alarm keeps sounding' })).toBeVisible();
  // Nothing jumped as it came: the tile, the title and the marks stand where their shapes stood.
  expect(Math.abs((await page.locator('.cs-t .tile').boundingBox())!.y - shapes.tile.y)).toBeLessThan(3);
  expect(Math.abs((await page.locator('.cs-t h1').boundingBox())!.y - shapes.title.y)).toBeLessThan(8);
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
  await page.getByRole('link', { name: 'Customer' }).click();
  const rail = page.getByRole('complementary', { name: 'Customer' });
  await expect(rail).toContainText('Rosa Silva');
  await expect(rail).toContainText('Tidewater Seafood');
  await expect(rail.locator('.cs-rated .rated')).toHaveText('1 of 1 good');
  await expect(rail.getByRole('region', { name: 'Other cases' })).toContainText('Reach-in door will not seal');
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
  await clean();
  await page.goto('/o/case/999999999');
  await expect(page.getByRole('heading', { name: 'There’s no such case' })).toBeVisible();
  await shot(page, '05-case-missing', false);
});
