import { BrowserContext, Locator, Page, expect, test } from '@playwright/test';
import { frozen, now, phone, shot as take, unique } from './kit';

// The pages of mail and meetings: templates written beside a real record, a sequence drawn as
// its path with people enrolled and one who answers, a booking page set up beside itself, and
// Connections from nothing to a tested connection. What a test makes it removes, or makes
// under a name of its own.

const people = ['Maya Okafor', 'Tom Lindqvist', 'Sam Idowu', 'Luis Ortega', 'Priya Shah', 'Kai Wen', 'Hannah Cole', 'Ana Brandt'];
const as = (context: BrowserContext, name: string) =>
  context.addCookies([{ name: 'llocal_dev_as', value: String(people.indexOf(name)), url: test.info().project.use.baseURL! }]);
const box = 'maya@alderwoodkitchen.example';
const fits = async (page: Page) => expect(await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)).toBeLessThanOrEqual(0);
/**
 * The work a minute would bring, done now a slice at a time until what is waited for is there:
 * mail written goes, mail arrived is read, a sequence's step is taken.
 */
async function work(page: Page, there: () => Promise<boolean>) {
  for (let i = 0, idle = 0; i < 150 && idle < 20; i++) {
    const more = (await page.request.post('/api/work', { data: {} }).then(r => r.json())).more;
    if (await there()) return;
    if (!more) { idle++; await page.waitForTimeout(200); }
  }
}
/** A photograph of the page at rest: what was said in passing has been put away. */
async function shot(page: Page, name: string, whole?: boolean) {
  // Under an open sheet or dialog it cannot be pressed, and is behind the veil anyway.
  if (!(await page.locator('dialog[open]').count())) {
    for (const b of await page.locator('.toast').getByRole('button', { name: 'Dismiss' }).all()) await b.click();
    await expect(page.locator('.toast')).toHaveCount(0);
  }
  // A computer's whole page is taken from its top, so the pinned bar stands where it belongs.
  if (!phone() && whole !== false) await page.evaluate(() => scrollTo(0, 0));
  await take(page, name, whole);
}
const has = (l: Locator, text: string) => async () => (await l.count()) > 0 && (await l.first().innerText()).includes(text);
function watch(page: Page) {
  const failed: string[] = [];
  page.on('response', r => { if (r.status() >= 400 && !r.url().includes('/_llocal/')) failed.push(`${r.status()} ${r.request().method()} ${r.url()}`); });
  return failed;
}
const mine: [string, number][] = [];
async function make(page: Page, object: string, values: Record<string, unknown>) {
  const r = await page.request.post(`/api/records/${object}`, { data: { values } });
  expect(r.ok(), await r.text()).toBe(true);
  const made = await r.json();
  mine.push([object, made.id]);
  return made as { id: number; name: string };
}
test.afterEach(async ({ page }) => {
  for (const [object, id] of mine.splice(0).reverse()) await page.request.delete(`/api/records/${object}/${id}`);
});
frozen();
test.beforeEach(async ({ page, context }) => {
  // A press that can't land says so in seconds, with what it waited for.
  page.setDefaultTimeout(15_000);
  await context.grantPermissions(['clipboard-read', 'clipboard-write']).catch(() => undefined);
});

test('a template is written beside a real record, its merge fields picked as chips', async ({ page }) => {
  const failed = watch(page);
  await page.goto('/templates');
  await expect(page.getByRole('heading', { name: 'Templates', level: 1 })).toBeVisible();
  const list = page.getByRole('navigation', { name: 'Templates' });
  await expect(list.getByRole('button', { name: /First hello/ })).toBeVisible();
  if (phone()) { await fits(page); await shot(page, '28-templates-list'); }
  await list.getByRole('button', { name: /First hello/ }).click();
  // The demo's shared template: its merge fields are chips, and the preview is a real lead's mail.
  const form = page.getByRole('form', { name: 'Template' });
  await expect(form.getByRole('textbox', { name: 'Name' })).toHaveValue('First hello');
  await expect(form.getByRole('textbox', { name: 'Subject' }).locator('.mf')).toHaveText('First name');
  await expect(form.getByRole('textbox', { name: 'Words' }).locator('.mf')).toHaveCount(2);
  const preview = page.getByRole('region', { name: 'Preview' });
  if (!phone()) await expect(preview.locator('.tp-mb')).toContainText('Thanks for looking at us for');
  // The sequence that sends it is named whole where there is room.
  expect(await form.locator('.tp-used .chip span').evaluate(e => e.scrollWidth <= e.clientWidth)).toBe(true);
  // Whose fields it merges is the object tiles alone; the preview is drawn as the mail it is, from and to.
  await expect(form.getByRole('group', { name: 'Whose fields it merges' }).locator('.chip', { hasText: 'No merge fields' })).toHaveCount(0);
  await expect(form.getByRole('button', { name: 'No merge fields' })).toBeVisible();
  await expect(form.getByRole('button', { name: 'Close' })).toBeVisible();
  // Every field says what it is where it stands: the subject, and whose fields it merges.
  await expect(form.locator('.tp-sl .tp-l')).toHaveText('Subject');
  await expect(form.getByRole('group', { name: 'Whose fields it merges' }).locator('.tp-l')).toHaveText('Merges from');
  await fits(page);
  await shot(page, '28-templates');
  if (phone()) await page.getByRole('tab', { name: 'Preview' }).click();
  await expect(preview.locator('.tp-mb')).toContainText('Thanks for looking at us for');
  await expect(preview.locator('.tp-ms')).not.toContainText('{{');
  await expect(preview.locator('.tp-ms .mf')).toHaveCount(0);
  await expect(preview.locator('.tp-hd')).toContainText('From');
  if (phone()) { await shot(page, '28-templates-preview'); await page.getByRole('tab', { name: 'Edit' }).click(); await page.getByRole('button', { name: 'All templates' }).click(); }

  // A new one, the person's own: named, its fields a contact's, a field put in as a chip where the caret stands.
  const name = unique('Install dates');
  await page.getByRole('button', { name: 'New template' }).click();
  await form.getByRole('textbox', { name: 'Name' }).fill(name);
  await form.getByRole('textbox', { name: 'Subject' }).click();
  await page.keyboard.type('Install dates, ');
  await form.getByRole('group', { name: 'Put in a merge field' }).getByRole('button', { name: 'First name' }).click();
  await form.getByRole('textbox', { name: 'Words' }).click();
  await page.keyboard.type('Hello ');
  await form.getByRole('group', { name: 'Put in a merge field' }).getByRole('button', { name: 'First name' }).click();
  await page.keyboard.type(', the crew can start in January. As ');
  await form.getByRole('group', { name: 'Put in a merge field' }).getByRole('button', { name: 'Title' }).click();
  await page.keyboard.type(' you may want the plan first.');
  await expect(form.getByRole('textbox', { name: 'Words' }).locator('.mf')).toHaveCount(2);
  // On a phone the merge fields stand just above the pinned foot, never under it.
  if (phone()) {
    const chips = (await form.getByRole('group', { name: 'Put in a merge field' }).boundingBox())!, foot = (await form.locator('.tp-foot').boundingBox())!;
    expect(chips.y + chips.height).toBeLessThanOrEqual(foot.y + 1);
  }
  if (phone()) await page.getByRole('tab', { name: 'Preview' }).click();
  await expect(preview.locator('.tp-ms')).toContainText(/Install dates, \w+/);
  await expect(preview.locator('.tp-mb')).toContainText('the crew can start in January');
  // Back to writing: the merge fields stand ready above the foot.
  if (phone()) { await page.getByRole('tab', { name: 'Edit' }).click(); await form.getByRole('textbox', { name: 'Words' }).click(); }
  await fits(page);
  await shot(page, '28-templates-new');
  await form.getByRole('button', { name: 'Save template' }).click();
  await expect(list.getByRole('button', { name: new RegExp(name) })).toHaveCount(phone() ? 0 : 1);
  await expect(form.getByRole('button', { name: 'Save', exact: true })).toBeDisabled();

  // Shared with everyone by putting it in a folder; then removed.
  await form.getByRole('radio', { name: 'Everyone' }).click();
  await expect(form.getByLabel('Folder')).toHaveValue('Sales');
  await form.getByRole('button', { name: 'Save', exact: true }).click();
  await expect(form.getByRole('button', { name: 'Save', exact: true })).toBeDisabled();
  const saved = (await page.request.get('/api/templates').then(r => r.json())).find((t: { name: string }) => t.name === name);
  expect(saved).toMatchObject({ folder: 'Sales', object: 'contact', subject: 'Install dates, {{Contact.FirstName}}' });
  await form.getByRole('button', { name: 'Delete' }).click();
  await page.getByRole('dialog').getByRole('button', { name: 'Delete' }).click();
  await expect(page.getByRole('dialog')).toBeHidden();
  expect((await page.request.get('/api/templates').then(r => r.json())).some((t: { name: string }) => t.name === name)).toBe(false);
  expect(failed).toEqual([]);
});

test('a sequence is drawn as its path; three people are enrolled, one answers and stops, one is stopped by hand', async ({ page }) => {
  test.setTimeout(90_000);
  const failed = watch(page);
  const word = unique('Dish room');
  const template = await page.request.post('/api/templates', { data: { name: `${word} nudge`, object: 'contact', subject: 'Your dish room, {{Contact.FirstName}}', body: 'Hi {{Contact.FirstName}},\n\nIs the dish room still on your list for this winter?' } }).then(r => r.json());
  const domain = `${word.toLowerCase().replace(/[^a-z0-9]/g, '')}.example`;
  const three = [];
  for (const [first, last] of [['Priya', 'Raman'], ['Jonas', 'Weber'], ['Dara', 'Whitcombe']]) three.push(await make(page, 'contact', { first_name: first, last_name: last, email: `${first.toLowerCase()}@${last.toLowerCase()}-${domain}` }));
  try {
    await page.goto('/sequences');
    await expect(page.getByRole('heading', { name: 'Sequences', level: 1 })).toBeVisible();
    await expect(page.getByRole('link', { name: /New lead follow-up/ }).first()).toBeVisible();
    await fits(page);
    await shot(page, '29-sequences');

    // Built: a mail, a task two days on, a mail in the same thread three days after that.
    await page.getByRole('button', { name: 'New sequence' }).click();
    const steps = page.getByRole('region', { name: 'Steps' });
    await page.getByRole('textbox', { name: 'Name' }).fill(`${word} follow-up`);
    // A step is edited under its path on a computer, and in a sheet over it on a phone.
    const ed = phone() ? page.getByRole('dialog') : steps;
    const done = async () => { if (phone()) await ed.getByRole('button', { name: 'Done' }).click(); };
    if (phone()) await steps.getByRole('button', { name: /^Step 1:/ }).click();
    await ed.getByLabel('Template').selectOption({ label: `${word} nudge` });
    await done();
    await steps.getByRole('button', { name: 'Add a step' }).click();
    await ed.getByRole('radio', { name: 'Task' }).click();
    await ed.getByRole('textbox', { name: 'What is to be done' }).fill('Call about the dish room');
    await ed.getByRole('button', { name: 'A day sooner' }).click();
    await expect(ed.locator('.sq-stepper b')).toHaveText('2 days later');
    await done();
    await steps.getByRole('button', { name: 'Add a step' }).click();
    await expect(ed.getByLabel('Template')).toHaveValue(String(template.id));
    await expect(ed.getByRole('switch', { name: 'In the same thread' })).toBeChecked();
    // Its template is a plain button away.
    await expect(ed.getByRole('link', { name: 'Edit it' })).toHaveClass(/\bbtn\b/);
    await done();
    await expect(page.getByRole('dialog')).toHaveCount(0);
    // A new sequence writes to nobody at night or at the weekend: it sends in the company's working days and hours.
    const sends = page.getByRole('region', { name: 'When it sends' });
    const company = (await page.request.get('/api/connections').then(r => r.json())).sequence_sends;
    expect(company.send_days).not.toMatch(/[06]/);
    await expect(sends.getByLabel('From')).toHaveValue(String(company.from_minute));
    await expect(sends.getByLabel('To', { exact: true })).toHaveValue(String(company.to_minute));
    for (const day of ['Sat', 'Sun']) await expect(sends.getByRole('button', { name: day })).toHaveAttribute('aria-pressed', 'false');
    await page.getByRole('button', { name: 'Save', exact: true }).click();
    await expect(page.getByRole('button', { name: 'Add people' }).first()).toBeVisible();
    await expect(page.getByRole('region', { name: 'What stops it' })).toContainText('Reply');
    // Each of the four says it is on, and how many it stopped.
    for (const x of ['Reply', 'Bounce', 'Booking', 'Unsubscribe']) await expect(page.getByRole('region', { name: 'What stops it' }).getByLabel(`${x}: on, 0 stopped`)).toBeVisible();
    await expect(sends.getByRole('heading')).toContainText('in the sender’s time');
    // A phone edits a step in a sheet: no step is ringed as chosen while none is open.
    if (phone()) await expect(steps.locator('.sq-node.on')).toHaveCount(0);
    await expect(page.getByRole('region', { name: 'A day’s number' })).toContainText('today');
    // Each wait is drawn as long as it is: a day is a day's length; the task's words are not cut.
    const legs = await steps.locator('.sq-path .sq-step:not(.sq-more) .sq-wait').evaluateAll(els => els.map(e => e.getBoundingClientRect()[e.closest('.sq-path')!.clientWidth > 600 ? 'width' : 'height']));
    expect(Math.abs((legs[1] - legs[0]) / 2 - (legs[2] - legs[1]))).toBeLessThan(1);
    expect(legs[2] / legs[1]).toBeGreaterThan(1.25);
    expect(await steps.locator('.sq-cap b', { hasText: 'Call about the dish room' }).evaluate(e => e.scrollWidth <= e.clientWidth && e.scrollHeight <= e.clientHeight)).toBe(true);
    await fits(page);
    await shot(page, '29-sequence');
    // Nothing floats on the back link's line: the switch and Add people stand in a row of their own on a phone.
    if (phone()) {
      const back = (await page.getByRole('link', { name: 'All sequences' }).boundingBox())!, on = (await page.getByRole('switch', { name: 'On' }).boundingBox())!;
      expect(on.y).toBeGreaterThan(back.y + back.height - 1);
    }
    // Then every day at any hour, so the proof does not wait for Monday morning: one press, and it says All day.
    for (const day of ['Sat', 'Sun']) await sends.getByRole('button', { name: day }).click();
    await sends.getByRole('button', { name: 'All day' }).click();
    await expect(sends.locator('.sq-allday')).toHaveText('All day');
    await expect(sends).not.toContainText('Midnight');
    await page.getByRole('button', { name: 'Save', exact: true }).click();
    await expect(page.getByRole('button', { name: 'Save', exact: true })).toHaveCount(0);
    await page.locator('.toast').getByRole('button', { name: 'Dismiss' }).click();
    await expect(page.locator('.toast')).toHaveCount(0);

    // Three people are found by name and enrolled.
    await page.getByRole('button', { name: 'Add people' }).first().click();
    const dialog = page.getByRole('dialog');
    for (const p of three) {
      await dialog.getByRole('searchbox').fill(p.name.split(' ')[1]);
      await dialog.getByRole('option', { name: p.name }).click();
    }
    await expect(dialog.getByRole('button', { name: 'Enrol 3' })).toBeEnabled();
    await shot(page, '29-sequence-enrol', false);
    await dialog.getByRole('button', { name: 'Enrol 3' }).click();
    await expect(dialog).toContainText('3 people enrolled');
    await dialog.getByRole('button', { name: 'Done' }).click();
    // The first goes at once, the others two minutes apart: a step counts what went, and says what is about to go and that a practice mailbox sent it to nobody.
    // Mail goes two minutes after the mailbox's last sequence mail, so after mail an earlier test sent, the first may still wait: whatever has gone, the three are all there, and what went went to nobody.
    const step = steps.locator('.sq-step').first(), count = (text: string, word: RegExp) => +(word.exec(text)?.[1] ?? 0);
    const rows = page.getByRole('region', { name: 'People' }).getByRole('listitem');
    await expect(rows).toHaveCount(3);
    // The minute's work is asked for while it is waited on, as the page itself would.
    await expect.poll(async () => { await page.request.post('/api/work', { data: {} }); const s = await step.innerText(); return count(s, /(\d+) sent/) + count(s, /(\d+) about to go/); }, { timeout: 30_000 }).toBe(3);
    const said = await step.innerText();
    expect(count(said, /(\d+) to nobody/)).toBe(count(said, /(\d+) sent/));

    // One of them answers: her sequence stops, and the step says so. Another is stopped by hand.
    // She answers the mail that went to her: the first enrolled is the first mailed, the others two minutes apart.
    const hers = async () => (await page.request.get(`/api/records/contact/${three[0].id}/timeline`).then(r => r.json())).past.find((r: { kind: string }) => r.kind === 'email');
    await work(page, async () => (await hers())?.mail?.delivery === 'sent');
    const sent = await hers();
    expect(sent.mail.delivery).toBe('sent');
    expect((await page.request.post('/api/practice/mail', { data: { to: box, from: `priya@raman-${domain}`, name: 'Priya Raman', subject: 'Re: Your dish room, Priya', text: 'Yes, it is. Can we talk next week?', reply_to: sent.id } })).status()).toBe(204);
    await work(page, has(rows.filter({ hasText: 'Priya Raman' }), 'Replied'));
    await expect(rows.filter({ hasText: 'Priya Raman' })).toContainText('Replied');
    await expect(steps.locator('.sq-step').first()).toContainText('1 replied');
    await rows.filter({ hasText: 'Jonas Weber' }).getByRole('button', { name: 'Stop for Jonas Weber' }).click();
    await expect(rows.filter({ hasText: 'Jonas Weber' })).toContainText('Stopped by hand');
    // Stopped by hand rests; a reply ends it well: two marks, two colours.
    const mark = (who: string, m: string) => rows.filter({ hasText: who }).locator(`.run i.${m}`);
    await expect(mark('Jonas Weber', 'stop')).toHaveCount(1);
    await expect(mark('Priya Raman', 'end')).toHaveCount(1);
    await expect(mark('Priya Raman', 'stop')).toHaveCount(0);
    expect(await mark('Jonas Weber', 'stop').evaluate(e => getComputedStyle(e).backgroundColor)).not.toBe(await mark('Priya Raman', 'end').evaluate(e => getComputedStyle(e).backgroundColor));
    await expect(rows.filter({ hasText: 'Dara Whitcombe' })).toContainText(/Step \d of \d/);
    // The step's count and the day's agree: Jonas's mail had not gone when he was stopped, so it never will.
    const sentNow = +(await steps.locator('.sq-step').first().locator('.meta').first().innerText()).split(' ')[0];
    await expect(page.getByRole('region', { name: 'A day’s number' }).locator('.sq-big b')).toHaveText(String(sentNow));
    await expect(page.getByRole('region', { name: 'People' })).toContainText('1 in it now');
    await fits(page);
    // Each of the four stops has room for its word and its number.
    expect(await page.locator('.sq-stops li').evaluateAll(ls => ls.filter(l => l.scrollWidth > l.clientWidth).length)).toBe(0);
    await shot(page, '29-sequence-run');

    // It is no newsletter tool, and says so kindly: a list of more than 250 is not enrolled.
    let pages = 0;
    await page.route(/\/api\/records\/lead\?.*limit=100/, r => r.fulfill({ json: { records: Array.from({ length: 100 }, (_, i) => ({ id: 900000 + pages * 100 + i, name: `Lead ${i}` })), next: pages++ < 3 ? 'more' : undefined } }));
    await page.getByRole('button', { name: 'Add people' }).first().click();
    await dialog.getByLabel('Everyone in a list').selectOption({ index: 1 });
    await expect(dialog.getByRole('heading', { name: '250 at a time' })).toBeVisible();
    await expect(dialog.getByRole('button', { name: 'Keep the first 250' })).toBeVisible();
    // The picture shows the number: of 300 picked, 250 kept is 50 of its 60 marks.
    await expect(dialog.locator('.sq-crowd i')).toHaveCount(60);
    await expect(dialog.locator('.sq-crowd i.kept')).toHaveCount(50);
    // And the sum: at the mailbox's number a day, how long the 250 take.
    await expect(dialog).toContainText(/At 100 a day, the first 250 take 3 days to go out\./);
    await shot(page, '29-sequence-kind', false);
    // A phone's sheet has its one action, and its × to put it away.
    if (phone()) await dialog.getByRole('button', { name: 'Close' }).click();
    else { await dialog.getByRole('button', { name: 'Pick fewer' }).click(); await dialog.getByRole('button', { name: 'Cancel' }).click(); }
    await page.unroute(/\/api\/records\/lead\?.*limit=100/);
    expect(failed).toEqual([]);

    // From a record: a contact's own menu leads here with the person in hand.
    await page.goto(`/o/contact/${three[2].id}`);
    await page.getByRole('button', { name: /^More:/ }).click();
    await page.getByRole('menuitem', { name: 'Add to a sequence' }).click();
    await expect(page.getByRole('status').filter({ hasText: /Enrol \S.*Pick the sequence/ })).toBeVisible();
    // The sequence she is in says so, and where she is in it, with no Enrol here; another still offers it.
    const daras = page.locator('.sq-item', { hasText: `${word} follow-up` });
    await expect(daras.getByRole('note')).toHaveText('Dara Whitcombe is in it · step 2 of 3');
    await expect(daras.getByRole('button', { name: 'Enrol here' })).toHaveCount(0);
    await expect(page.locator('.sq-item', { hasText: 'New lead follow-up' }).getByRole('button', { name: 'Enrol here' })).toBeVisible();
    await shot(page, '29-sequences-enrol');
    // And where a person is in one, their own timeline says so, with Stop.
    await page.goto(`/o/contact/${three[2].id}`);
    await expect(page.getByRole('list', { name: 'Next' })).toContainText(`${word} follow-up`);

    // Dara opens the link in the mail waiting for her: it shows whose address it is, then what stops.
    const link = (await page.request.get(`/api/records/contact/${three[2].id}/timeline`).then(r => r.json())).past.map((p: { body?: string }) => /\/unsubscribe\/[\w-]+/.exec(p.body ?? '')?.[0]).find(Boolean);
    expect(link).toBeTruthy();
    await page.goto(link);
    await expect(page.getByRole('heading', { name: 'Unsubscribe?' })).toBeVisible();
    await expect(page.locator('.whose')).toHaveText(`d•••@whitcombe-${domain}`);
    expect(await page.locator('.state .mk').evaluate(e => getComputedStyle(e).color)).toBe('rgb(93, 99, 112)');
    await fits(page);
    await shot(page, '25-unsubscribe');
    await page.getByRole('button', { name: 'Unsubscribe' }).click();
    await expect(page.getByRole('heading', { name: 'You’re unsubscribed' })).toBeVisible();
    await expect(page.locator('.state')).toContainText('still arrives');
    // Done looks done: a green tick, not the question's glyph, and a way to say it was a mistake.
    expect(await page.locator('.state .mk').evaluate(e => getComputedStyle(e).color)).toBe('rgb(22, 121, 74)');
    await expect(page.getByRole('link', { name: 'Write to Alderwood Kitchen Co.' })).toHaveAttribute('href', /^mailto:/);
    await fits(page);
    await shot(page, '25-unsubscribed');
  } finally {
    const made = (await page.request.get('/api/sequences').then(r => r.json())).find((s: { name: string }) => s.name === `${word} follow-up`);
    if (made) {
      for (const p of (await page.request.get(`/api/sequences/${made.id}/people`).then(r => r.json())).people) if (p.state === 'active') await page.request.delete(`/api/enrolments/${p.id}`);
      await page.request.patch(`/api/sequences/${made.id}`, { data: { ...made, is_active: false } });
    }
  }
});

test('a booking page is set up beside itself as a stranger sees it', async ({ page }) => {
  const failed = watch(page);
  // The page's address is the CRM's own, here a laptop's: shown as an install's would be.
  await page.route('**/api/booking-pages', async r => {
    if (r.request().method() !== 'GET') return r.continue();
    const got = await r.fetch();
    await r.fulfill({ response: got, body: (await got.text()).replace(/http:\/\/(?:localhost|127\.0\.0\.1):\d+/g, 'https://crm.alderwood.example') });
  });
  await page.goto('/booking');
  await expect(page.getByRole('heading', { name: 'Booking pages', level: 1 })).toBeVisible();
  const kitchen = page.locator('.bk-open', { hasText: 'Kitchen consultation' });
  await expect(kitchen).toBeVisible();
  // Its address is its second line, at every width.
  await expect(kitchen.locator('.bk-url')).toBeVisible();
  await expect(kitchen.locator('.bk-url')).toContainText('/book/maya');
  // Each page says whether it is on, and is switched from here; its name and address stay whole.
  await expect(page.getByRole('switch', { name: 'Kitchen consultation is on' })).toBeChecked();
  expect(await kitchen.locator('.tp-n b').evaluate(e => e.scrollWidth <= e.clientWidth)).toBe(true);
  await fits(page);
  await shot(page, '30-booking-settings-list');
  await page.getByRole('button', { name: 'Copy the address of Kitchen consultation' }).click();
  expect(await page.evaluate(() => navigator.clipboard.readText())).toMatch(/\/book\/maya$/);

  await kitchen.click();
  const form = page.getByRole('form', { name: 'Set up' });
  const frame = page.frameLocator('iframe.bk-frame');
  if (phone()) await page.getByRole('tab', { name: 'The page' }).click();
  await expect(frame.getByRole('heading', { name: 'Kitchen consultation' })).toBeVisible();
  if (phone()) { await fits(page); await shot(page, '30-booking-settings-page'); await page.getByRole('tab', { name: 'Set up' }).click(); }
  if (phone()) {
    const back = (await page.getByRole('button', { name: 'All booking pages' }).boundingBox())!, on = (await page.getByRole('switch', { name: 'On' }).boundingBox())!;
    expect(on.y).toBeGreaterThan(back.y + back.height - 1);
  }
  await expect(form.getByRole('radio', { name: 'The company’s' })).toHaveAttribute('aria-checked', 'true');
  // Each kind of link says whether bookings will get one: Maya's practice calendar makes practice links; Zoom waits to be set up, one press away.
  const links = form.getByRole('radiogroup', { name: 'Meeting link' });
  await expect(links.getByRole('radio', { name: /Google Meet/ })).toContainText('practice');
  await expect(links.getByRole('link', { name: /^Zoom:/ })).toHaveAttribute('href', '/setup/connections');
  await expect(links.getByRole('link', { name: /^Zoom:/ })).toContainText('Set up first');
  if (!phone()) await expect(frame.locator('.who .meta')).toContainText('Video call');
  await fits(page);
  await shot(page, '30-booking-settings');

  // A change is saved, and the page beside follows it.
  const saved = () => page.waitForResponse(r => r.url().includes('/api/booking-pages/') && r.request().method() === 'PATCH');
  let wait = saved();
  await form.getByRole('button', { name: '45m' }).click();
  await wait;
  await expect(page.getByRole('status').filter({ hasText: 'Saved' })).toBeVisible();
  if (phone()) await page.getByRole('tab', { name: 'The page' }).click();
  await expect(frame.getByRole('link', { name: '45 minutes', exact: true })).toBeVisible();
  if (phone()) await page.getByRole('tab', { name: 'Set up' }).click();

  // Its hours are a week to paint: a press sets a half hour, and they are then the page's own.
  const week = form.getByRole('grid', { name: 'Hours, a week to paint' });
  const early = week.getByRole('gridcell', { name: 'Sat 10:30 AM' });
  await expect(early).toHaveAttribute('aria-selected', 'false');
  wait = saved();
  await early.click();
  await expect(early).toHaveAttribute('aria-selected', 'true');
  await expect(form.getByRole('radio', { name: 'This page’s own' })).toHaveAttribute('aria-checked', 'true');
  await wait;
  await expect(page.getByRole('status').filter({ hasText: 'Saved' })).toBeVisible();
  expect((await page.request.get('/api/booking-pages').then(r => r.json())).find((p: { slug: string }) => p.slug === 'maya').week).toContainEqual({ weekday: 6, from_minute: 630, to_minute: 660 });
  await shot(page, '30-booking-settings-hours');
  wait = saved();
  await form.getByRole('radio', { name: 'The company’s' }).click();
  await wait;
  await expect(form.getByRole('radio', { name: 'The company’s' })).toHaveAttribute('aria-checked', 'true');
  await expect(early).toHaveAttribute('aria-selected', 'false');
  wait = saved();
  await form.getByRole('button', { name: '45m' }).click();
  await wait;
  expect((await page.request.get('/api/booking-pages').then(r => r.json())).find((p: { slug: string }) => p.slug === 'maya')).toMatchObject({ minutes: [30, 60], business_hours_id: null });

  // A page of one's own is made in a press, and removed.
  await page.getByRole('button', { name: 'All booking pages' }).click();
  await page.getByRole('combobox', { name: 'New page' }).selectOption('me');
  await expect(page.getByRole('heading', { name: 'Intro call', level: 1 })).toBeVisible();
  await expect(form.getByLabel('Address')).toHaveValue(/^maya-/);
  await form.getByRole('button', { name: 'Delete' }).click();
  await page.getByRole('dialog').getByRole('button', { name: 'Delete' }).click();
  await expect(kitchen).toBeVisible();
  await expect(page.locator('.bk-open', { hasText: 'Intro call' })).toHaveCount(0);
  expect(failed).toEqual([]);
});

test('Connections: the company’s Google app is set up step by step, tested, and a mailbox connected', async ({ page }) => {
  const real = await page.request.get('/api/setup/connections').then(r => r.json());
  const back = real.apps[0].return_address as string, fresh = !real.apps[0].client_id;
  // The return address is the CRM's own, here a laptop's: shown as an install's would be.
  const shown = (text: string) => text.replaceAll(back, 'https://crm.alderwood.example/api/connect/return');
  await page.route('**/api/connections', async r => { const got = await r.fetch(); await r.fulfill({ response: got, body: shown(await got.text()) }); });
  await page.goto('/setup/connections');
  await expect(page.getByRole('heading', { name: 'Connections', level: 1 })).toBeVisible();
  const google = page.getByRole('region', { name: 'Google', exact: true });
  await expect(page.getByRole('region', { name: 'Microsoft 365', exact: true })).toContainText('Not set up');
  await expect(page.getByRole('region', { name: 'Support inbox' })).toContainText('support@alderwoodkitchen.example');
  await expect(page.getByRole('region', { name: 'Mailboxes' })).toContainText(box);
  if (fresh) {
    await expect(google).toContainText('Not set up');
    await expect(page.locator('.btn.primary:visible')).toHaveCount(1);
    await expect(google.getByRole('button', { name: 'Set up' })).toHaveClass(/primary/);
  }
  await fits(page);
  await shot(page, '31-connections');

  // The path: what to enter at Google, each value one press to copy, and what a gmail.com address means, said first.
  // With nothing set up the first press is Set up; an app set up and not yet tested opens its path by itself.
  const guide = page.getByRole('region', { name: 'Set up Google' });
  if (fresh) await google.getByRole('button', { name: 'Set up' }).click();
  else if (real.apps[0].state === 'ready') await google.getByRole('button', { name: 'How it is set up' }).click();
  await expect(guide).toContainText('every 7 days');
  await expect(guide).toContainText('https://crm.alderwood.example/api/connect/return');
  // For someone who has never opened a console: where to press, a button to the page, permissions in words, and the setting their kind of account can choose.
  await expect(guide.getByRole('link', { name: 'Open Google Cloud' })).toHaveAttribute('href', /^https:\/\/console\.cloud\.google\.com\//);
  await expect(guide.getByRole('link', { name: 'Open Clients' })).toHaveAttribute('target', '_blank');
  await expect(guide.getByLabel('Permissions')).toContainText('Read mail');
  // Each beside the name Google's Data access lists it by, without the address before it.
  await expect(guide.getByLabel('Permissions')).toContainText('gmail.readonly');
  await expect(guide.getByLabel('Permissions')).toContainText('userinfo.email');
  await expect(guide).not.toContainText('googleapis.com/auth');
  await expect(guide).toContainText('With a gmail.com address Internal can’t be picked: pick External');
  // A project in another organisation is External too, never made internal; one kept already will do; Google's new agent box stays unticked.
  await expect(guide).toContainText('never Make internal then');
  await expect(guide).toContainText('or pick one the company keeps for it');
  await expect(guide).toContainText('Leave “Use this client for an AI-powered agent” unticked');
  await expect(guide.getByRole('button', { name: 'Copy all', exact: true })).toBeVisible();
  // Every part Google's Get started asks for is named, in its order, and the secret is downloaded while it is shown.
  for (const part of ['App information', 'Audience', 'Contact information', 'Finish']) await expect(guide.locator('.cx-fields dt', { hasText: part })).toBeVisible();
  await expect(guide).toContainText('user support email');
  await expect(guide).toContainText('User Data Policy');
  await expect(guide).toContainText('Download JSON at once');
  await guide.getByRole('button', { name: 'Copy the return address' }).click();
  expect(await page.evaluate(() => navigator.clipboard.readText())).toBe('https://crm.alderwood.example/api/connect/return');
  await fits(page);
  await shot(page, '31-connections-guide');

  // A file that is no client file, dropped on its box, is refused in words; the real one, set on the box as an agent
  // sets it, is taken, and the path moves on to Test. Either way the step being worked on stays where it was on the
  // screen, though the steps above it fold.
  const step = guide.locator('.cx-steps > li', { hasText: 'Bring back its client file' });
  await step.evaluate(e => e.scrollIntoView({ block: 'center' }));
  const at = async () => Math.round((await step.boundingBox())!.y);
  let was = await at();
  const drop = await page.evaluateHandle(() => { const t = new DataTransfer(); t.items.add(new File(['{"installed": {}}'], 'notes.json', { type: 'application/json' })); return t; });
  await guide.locator('.cx-drop').dispatchEvent('drop', { dataTransfer: drop });
  // The refusal stands at the file it is about, and that step stays the one marked the Admin's.
  await expect(guide.locator('.cx-steps > li.now h3')).toHaveText('Bring back its client file');
  await expect(guide.locator('.cx-steps > li.now').getByRole('alert')).toContainText('client file');
  await expect.poll(async () => Math.abs((await at()) - was)).toBeLessThanOrEqual(2);
  await shot(page, '31-connections-refused');
  // A computer's photograph is taken from the page's top: the step is brought back to where the person works on it.
  await step.evaluate(e => e.scrollIntoView({ block: 'center' }));
  was = await at();
  const client = { web: { client_id: '104312-alderwood.apps.googleusercontent.com', project_id: 'alderwood-crm', client_secret: 'GOCSPX-for-the-screens-only', redirect_uris: [back] } };
  await guide.getByLabel('The client file').setInputFiles({ name: 'client_secret_104312.json', mimeType: 'application/json', buffer: Buffer.from(JSON.stringify(client)) });
  await expect(guide).toContainText('104312-alderwood.apps.googleusercontent.com');
  await expect(guide.locator('.cx-steps > li').first().locator('.cx-unfold')).toBeVisible();
  await expect.poll(async () => Math.abs((await at()) - was)).toBeLessThanOrEqual(2);
  // The client's own page at Google, from the project and the id its file named.
  await expect(step.getByRole('link', { name: 'Open its client at Google' })).toHaveAttribute('href', 'https://console.cloud.google.com/auth/clients/104312-alderwood.apps.googleusercontent.com?project=alderwood-crm');
  // Waiting for its test is said once, as the card's state, with one Test to press: the guide's.
  await expect(google).toContainText('Test it');
  await expect(google).not.toContainText('not tested yet');
  await expect(page.getByRole('button', { name: 'Test', exact: true })).toHaveCount(1);
  await expect(guide.getByRole('button', { name: 'Test', exact: true })).toHaveClass(/primary/);
  // What Google asks there is said before it is met: Select all, and Continue past its unverified screen.
  await expect(guide.locator('.cx-steps > li.now .cx-note')).toContainText('tick Select all');
  await fits(page);
  await shot(page, '31-connections-test');

  // Test leaves for Google. The sign-in there and the exchange behind it are the server's own tests' (against their
  // stand-in for Google); here the browser's leg is walked and the tested state is drawn from what the server would say.
  await page.route('https://accounts.google.com/**', r => r.fulfill({ contentType: 'text/html', body: '<title>Sign in</title>' }));
  await guide.getByRole('button', { name: 'Test', exact: true }).click();
  await page.waitForURL(/accounts\.google\.com.*redirect_uri=/);
  await page.unroute('**/api/connections');
  await page.route('**/api/connections', async r => {
    const got = await r.fetch(), d = await got.json();
    d.apps[0] = { ...d.apps[0], state: 'ready', tested_as: box, tested_at: new Date(now()).toISOString().slice(0, 19) + 'Z' };
    await r.fulfill({ response: got, body: shown(JSON.stringify({ ...d, systems: ['google'] })) });
  });
  await page.goBack();
  await page.goto('/connections?connected=0');
  await expect(page).toHaveURL(/\/setup\/connections/);
  await expect(page.getByRole('region', { name: 'Google', exact: true })).toContainText('Working');
  // Back from the test, the card it was for is in sight with how it stands in focus.
  await expect(page.getByRole('region', { name: 'Google', exact: true }).locator('.cx-box > :last-child')).toBeFocused();
  await expect(page.getByRole('region', { name: 'Google', exact: true })).toContainText(`Tested as ${box}`);
  // How to undo it is in sight on the card: the client's page at Google, where it is deleted.
  await expect(page.getByRole('region', { name: 'Google', exact: true }).getByRole('link', { name: 'Undo at Google' })).toHaveAttribute('href', /\/auth\/clients\/104312-alderwood\.apps\.googleusercontent\.com\?project=alderwood-crm$/);
  // One clock: with the CRM's held, the test's stamp is the moment the mailboxes were last checked, at that same clock.
  if (process.env['CRM_CLOCK']) {
    const checked = (await page.getByRole('region', { name: 'Mailboxes' }).getByText(/^Checked /).first().innerText()).replace('Checked ', '');
    await expect(page.getByRole('region', { name: 'Google', exact: true })).toContainText(`Tested as ${box} ${checked}`);
  }
  await page.getByRole('region', { name: 'Google', exact: true }).getByRole('button', { name: 'How it is set up' }).click();
  await expect(guide.getByRole('button', { name: 'Connect my mailbox' })).toBeEnabled();
  await fits(page);
  await shot(page, '31-connections-tested');
});

test('Connections with no key: nothing can be connected, and the page says what to do', async ({ page }) => {
  await page.route('**/api/connections', async r => { const got = await r.fetch(); await r.fulfill({ response: got, json: { ...(await got.json()), sealing: false, systems: [] } }); });
  await page.goto('/setup/connections');
  const nokey = page.getByRole('region', { name: 'No key yet' });
  await expect(nokey).toContainText('Nothing can be connected until this CRM has its key');
  await expect(nokey).toContainText('CRM_SEAL_KEY');
  await expect(page.getByRole('region', { name: 'Microsoft 365', exact: true }).getByRole('button', { name: 'Set up' })).toBeDisabled();
  await expect(page.locator('.btn.primary:visible')).toHaveCount(0);
  await expect(page.getByRole('alert')).toHaveCount(0);
  await fits(page);
});

test('My mailbox: connected and working, needing its person, failing and why, and not connected yet', async ({ page, context }) => {
  await page.goto('/connections');
  await expect(page.getByRole('heading', { name: 'My mailbox', level: 1 })).toBeVisible();
  const mailbox = page.getByRole('region', { name: box });
  // A practice mailbox says so where Working would stand: what it sends goes to nobody.
  await expect(mailbox).toContainText('goes to nobody');
  await expect(mailbox).not.toContainText('Working');
  await expect(mailbox).toContainText('threads kept');
  await expect(mailbox).toContainText('Practice mailbox');
  await expect(page.getByRole('textbox', { name: 'Signature' })).toHaveValue(/^Maya Okafor/);
  const checked = (await mailbox.getByText(/^Checked /).innerText()).replace('Checked ', '');
  await fits(page);
  await shot(page, '31-mailbox');

  // A mailbox whose connection Google no longer honours, and one with a week of mail that failed: drawn from what the server would say.
  await page.route('**/api/connections', async r => {
    const got = await r.fetch(), d = await got.json(), mine = d.connections.find((c: { account: string }) => c.account === box);
    const week = { id: 1, mailbox_id: mine.mailboxes[0].id, stream: 'mail', slice_from: '2026-11-08T12:00:00Z', slice_to: '2026-11-15T12:00:00Z', error: 'Google had a problem on its side: Backend Error.', tries: 5, failed_at: '2026-12-05T10:00:00Z', retry_at: null };
    d.connections = [{ ...mine, system: 'google', granted: ['https://www.googleapis.com/auth/gmail.readonly', 'https://www.googleapis.com/auth/gmail.send', 'https://www.googleapis.com/auth/calendar.events'], failures: [week],
      mailboxes: [{ ...mine.mailboxes[0], kept_threads: 212, filled_back_to_at: '2026-10-20T00:00:00Z', fill_back_to_at: '2026-09-07T00:00:00Z' }] }];
    await r.fulfill({ response: got, json: d });
  });
  await page.reload();
  await expect(mailbox).toContainText('Failing');
  await expect(mailbox.getByRole('button', { name: 'Try again' })).toBeVisible();
  // What failed and why, in Google's words, where it is read.
  await expect(mailbox.locator('.cx-fail')).toContainText('Couldn’t read mail Nov 8 to Nov 15');
  await expect(mailbox.locator('.cx-fail')).toContainText('Google had a problem on its side: Backend Error.');
  await expect(mailbox).toContainText('First sync');
  await fits(page);
  await shot(page, '31-mailbox-failing');
  await page.unroute('**/api/connections');
  await page.route('**/api/connections', async r => {
    const got = await r.fetch(), d = await got.json(), mine = d.connections.find((c: { account: string }) => c.account === box);
    d.connections = [{ ...mine, system: 'google', state: 'reconnect', error: 'Google no longer accepts this connection: connect it again.' }];
    await r.fulfill({ response: got, json: { ...d, systems: ['google'] } });
  });
  await page.reload();
  await expect(mailbox).toContainText('Needs you');
  await expect(mailbox.getByRole('button', { name: 'Connect again' })).toHaveClass(/primary/);
  await shot(page, '31-mailbox-reconnect');
  await page.unroute('**/api/connections');

  // Someone with no mailbox: told what waits on their Admin; once the company's app is there, one press connects.
  await as(context, 'Ana Brandt');
  await page.goto('/connections');
  await expect(page.getByRole('region', { name: 'Connect my mailbox' })).toContainText('The CRM isn’t connected to Google or Microsoft\u00a0365 yet');
  // One way of naming who sets it up: the line names no one, the button and what it did say Admin alike.
  await expect(page.getByRole('region', { name: 'Connect my mailbox' })).not.toContainText('Your Admin hasn');
  // One press tells the Admins (the engine's own test proves their bell and mail), and the page says it was sent.
  await expect(page.getByRole('button', { name: 'Ask an Admin' })).toHaveClass(/primary/);
  await fits(page);
  await shot(page, '31-mailbox-none');
  let asked = '';
  await page.route('**/api/connections/ask', r => { asked = new Date(now()).toISOString().slice(0, 19) + 'Z'; return r.fulfill({ json: { asked_at: asked } }); });
  await page.route('**/api/connections', async r => { const got = await r.fetch(); await r.fulfill({ response: got, json: { ...(await got.json()), mail_asked_at: asked || null } }); });
  await page.getByRole('button', { name: 'Ask an Admin' }).click();
  await expect(page.getByRole('region', { name: 'Connect my mailbox' }).getByRole('status')).toContainText('Your Admins were asked');
  // Stamped by the CRM's clock, as everything else on these pages is.
  if (process.env['CRM_CLOCK']) await expect(page.getByRole('region', { name: 'Connect my mailbox' }).getByRole('status')).toContainText(`Your Admins were asked · ${checked}`);
  await expect(page.getByRole('button', { name: 'Ask an Admin' })).toHaveCount(0);
  await fits(page);
  await shot(page, '31-mailbox-asked');
  await page.unrouteAll({ behavior: 'ignoreErrors' });
  await page.route('**/api/connections', async r => { const got = await r.fetch(); await r.fulfill({ response: got, json: { ...(await got.json()), systems: ['google'] } }); });
  await page.route('**/api/connections/google/start', r => r.fulfill({ json: { url: 'https://accounts.google.com/o/oauth2/v2/auth?client_id=demo' } }));
  await page.route('https://accounts.google.com/**', r => r.fulfill({ contentType: 'text/html', body: '<title>Sign in</title>' }));
  await page.reload();
  await expect(page.getByRole('button', { name: 'Connect my mailbox' })).toHaveClass(/primary/);
  await fits(page);
  await shot(page, '31-mailbox-connect');
  // And from the person's own menu it is one press: it leaves for Google at once.
  await page.getByRole('button', { name: 'Ana Brandt' }).click();
  await page.getByRole('menuitem', { name: 'My mailbox' }).click();
  await page.waitForURL(/accounts\.google\.com/);
});
