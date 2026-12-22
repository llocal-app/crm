import { BrowserContext, expect, Locator, Page, test } from '@playwright/test';
import { phone, shot, unique } from './kit';

// What a salesperson from HubSpot ran into on her first day with mail, each kept from happening
// again: a booking that left the customer on a blank page, a meeting nobody could move or
// cancel and whose page had no time, an Email button that did nothing, a draft kept out of
// sight that a template then doubled, a bubble over Send, a practice mailbox that said Working,
// a hours grid painted a cell at a time, a box that would not tick, marks without words, and
// Slack, Teams and her old words that search could not find. What a test makes it takes away.

const people = ['Maya Okafor', 'Tom Lindqvist', 'Sam Idowu', 'Luis Ortega', 'Priya Shah', 'Kai Wen', 'Hannah Cole', 'Ana Brandt'];
const as = (context: BrowserContext, name: string) => context.addCookies([{ name: 'llocal_dev_as', value: String(people.indexOf(name)), url: test.info().project.use.baseURL! }]);
// Against the window's own width: a phone's innerWidth grows with whatever sticks out, so it would never tell.
const fits = async (page: Page) => expect(await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)).toBeLessThanOrEqual(0);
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
test.beforeEach(async ({ page }) => {
  page.setDefaultTimeout(15_000);
  // A booking page's address is the CRM's own, here a laptop's: shown as an install's would be.
  await page.route('**/api/booking-pages', async r => {
    if (r.request().method() !== 'GET') return r.continue();
    const got = await r.fetch();
    await r.fulfill({ response: got, body: (await got.text()).replace(/http:\/\/(?:localhost|127\.0\.0\.1):\d+/g, 'https://crm.alderwood.example') });
  });
});
const toasts = (page: Page) => page.locator('.toast');
async function rest(page: Page) {
  for (const b of await toasts(page).getByRole('button', { name: 'Dismiss' }).all()) await b.click().catch(() => undefined);
}

test('a customer booked beside the settings ends on their own page, with the time, Move and Cancel; the host moves and cancels it from the event', async ({ page }) => {
  await page.goto('/booking');
  await page.locator('.bk-open', { hasText: 'Kitchen consultation' }).click();
  if (phone()) await page.getByRole('tab', { name: 'The page' }).click();
  const frame = page.frameLocator('iframe.bk-frame');
  await frame.locator('.times .chip').first().click();
  await frame.getByLabel('Your name').fill('Rowan Avery');
  await frame.getByLabel('Your email').fill('rowan@averybakehouse.example');
  await frame.getByLabel('What are you planning?').fill('A second oven line.');
  await frame.getByLabel('Your company').fill('Avery Bakehouse');
  await frame.getByRole('button', { name: 'Book it' }).click();
  // Not a blank frame: the booker's own page, naming the time, with Move and Cancel.
  await expect(frame.getByRole('heading', { name: 'You’re booked' })).toBeVisible();
  await expect(frame.locator('.ticket')).toContainText(/\d{1,2}:\d\d [AP]M/);
  await expect(frame.getByRole('link', { name: 'Move' }).or(frame.getByRole('button', { name: 'Move' }))).toBeVisible();
  await expect(frame.getByText('Cancel this meeting')).toBeVisible();
  // Her mail is a practice one, which goes to nobody: no confirmation is promised, and the booking's own address stands in the bar, to come back to.
  await expect(frame.locator('.ticket')).not.toContainText('on its way');
  await expect(frame.locator('.ticket')).toContainText('Keep this page’s address');
  await expect(page.locator('.bk-booked')).toHaveText('The booking’s own page');
  await expect(page.locator('.bk-bar .bk-url')).toContainText('/book/manage/');
  await fits(page);
  // On a phone the frame is as tall as the page in it: the screen scrolls to Cancel, the frame has nothing hidden.
  if (phone()) {
    await expect.poll(() => frame.locator('html').evaluate(h => h.scrollHeight - h.clientHeight)).toBeLessThanOrEqual(0);
    await frame.getByRole('button', { name: 'Cancel this meeting' }).scrollIntoViewIfNeeded();
  }
  await shot(page, 'mail6-booked-in-frame');

  // The host's event: its head says the time of day, and its menu moves or cancels it.
  const events = await page.request.get('/api/records/event?scope=all&limit=5&q=Rowan').then(r => r.json());
  const event = events.records.find((r: { name?: string; subject?: string }) => /Rowan Avery/.test(r.subject ?? r.name ?? ''));
  await page.goto(`/o/event/${event.id}`);
  await expect(page.getByRole('heading', { level: 1 })).toContainText('Rowan Avery');
  await expect(page.locator('.hd-strip')).toContainText(/\d{1,2}:\d\d [AP]M – \d{1,2}:\d\d [AP]M/);
  await page.getByRole('button', { name: /^More:/ }).click();
  await expect(page.getByRole('menuitem', { name: 'Move the meeting' })).toBeVisible();
  await expect(page.getByRole('menuitem', { name: 'Cancel the meeting' })).toBeVisible();
  await shot(page, 'mail6-event-menu', true, true);
  await page.getByRole('menuitem', { name: 'Move the meeting' }).click();
  const move = page.getByRole('dialog');
  // Her mail goes to nobody, so the dialog says the customer is not mailed.
  await expect(move).toContainText('isn’t mailed');
  await move.getByRole('radio').nth(1).click();
  await shot(page, 'mail6-event-move');
  await move.getByRole('button', { name: 'Move it' }).click();
  await expect(toasts(page).first()).toContainText('Moved to');
  await expect(toasts(page).first()).not.toContainText('is told');
  await rest(page);
  await page.getByRole('button', { name: /^More:/ }).click();
  await page.getByRole('menuitem', { name: 'Cancel the meeting' }).click();
  await expect(page.getByRole('dialog')).toContainText('Recycle Bin');
  await page.getByRole('dialog').getByRole('button', { name: 'Cancel the meeting' }).click();
  await expect(page).toHaveURL(/\/calendar/);
  const lead = (await page.request.get('/api/records/lead?scope=all&limit=5&q=Rowan').then(r => r.json())).records[0];
  if (lead) mine.push(['lead', lead.id]);
});

test('the composer: the header’s Email writes here, a kept draft says so and goes, a template takes the place of the one before, and no bubble covers Send', async ({ page }) => {
  const lead = await make(page, 'lead', { first_name: 'Odile', last_name: 'Ferrand', company: 'Ferrand Brasserie', email: 'odile@ferrandbrasserie.example' });
  await page.goto(`/o/lead/${lead.id}`);
  await expect(page.getByRole('heading', { level: 1 })).toBeVisible();
  // The head's Email (the bar's, on a phone) opens the composer: it is not a mail program's link.
  await page.getByRole('button', { name: 'Email Odile' }).filter({ visible: true }).first().click();
  const form = page.getByRole('form', { name: 'Email' });
  await expect(form).toBeVisible();
  const words = form.getByRole('textbox', { name: 'Message' });
  const pick = async () => {
    await form.getByRole('button', { name: 'Templates' }).click();
    await form.getByRole('listbox', { name: 'Templates' }).getByRole('option').first().click();
  };
  await pick();
  await expect(words).toContainText('Odile');
  const once = (await words.innerText()).trim();
  expect(once.length).toBeGreaterThan(10);
  await form.getByRole('button', { name: 'Cancel' }).click();
  await page.getByRole('button', { name: 'Email Odile' }).filter({ visible: true }).first().click();
  // What was put away comes back saying so, and the same template again leaves one copy of its words.
  await expect(form.getByRole('status').filter({ hasText: 'Your draft from' })).toBeVisible();
  await pick();
  await expect(words).toContainText('Odile');
  expect((await words.innerText()).trim()).toBe(once);
  if (!phone()) {
    // A bubble shows over Send while the pointer is on its (i), and lets the press through.
    await form.locator('.ml-from crm-info button').hover();
    await expect(form.locator('.ipop')).toBeVisible();
    expect(await form.locator('.ipop').evaluate(e => getComputedStyle(e).pointerEvents)).toBe('none');
    // The pointer leaves: the bubble goes, and the composer stays as it was.
    await page.mouse.move(0, 0);
    await expect(form.locator('.ipop')).toHaveCount(0);
  }
  await shot(page, 'mail6-composer-kept', false);
  await form.getByRole('button', { name: 'Throw it away' }).click();
  await expect(form.getByText('Your draft from')).toHaveCount(0);
  await expect(words).not.toContainText(once.slice(0, 20));
  await form.getByRole('button', { name: 'Cancel' }).click();
});

test('a practice mailbox says it delivers to nobody; Slack, Teams and Zoom are found by anyone, with whose they are and a way to ask', async ({ page, context }) => {
  await page.goto('/connections');
  const keeps = page.getByRole('list', { name: 'What is kept' });
  await expect(keeps).toContainText('Nothing is added to mail you write');
  await expect(keeps).toContainText('a link to unsubscribe');
  await expect(page.getByRole('region', { name: 'maya@alderwoodkitchen.example' })).toContainText('goes to nobody');
  await fits(page);
  await shot(page, 'mail6-mailbox');

  // Someone who is no Admin types Slack: it is a place, with what it does here.
  await as(context, 'Sam Idowu');
  await page.goto('/o/lead');
  await expect(page.getByRole('link', { name: 'All', exact: true })).toBeVisible();
  if (phone()) await page.getByRole('button', { name: 'Search', exact: true }).click();
  else await page.keyboard.press('ControlOrMeta+k');
  const field = page.getByRole('combobox', { name: /Search everything/ });
  await field.pressSequentially('Slack');
  await expect(page.locator('#launcher').getByRole('option', { name: /Connections/ })).toBeVisible();
  await shot(page, 'mail6-search-slack', false);
  await page.locator('#launcher').getByRole('option', { name: /Connections/ }).click();
  await expect(page).toHaveURL(/\/joined$/);
  const list = page.getByRole('list', { name: 'Connections' });
  for (const name of ['Slack', 'Microsoft Teams', 'Zoom']) await expect(list.getByRole('listitem').filter({ hasText: name })).toBeVisible();
  await expect(list.getByRole('listitem').filter({ hasText: 'Slack' })).toContainText('Flows post messages');
  const whose = page.getByRole('region', { name: 'Who changes these' });
  await expect(whose).toContainText('Maya Okafor');
  await fits(page);
  await shot(page, 'mail6-joined');
  await whose.getByRole('button', { name: 'Ask an Admin' }).click();
  await expect(whose.getByRole('status')).toContainText('Your Admins were asked');

  // A word from elsewhere, searched in full: the place that does its job, or that it is left out on purpose.
  await page.goto('/search?q=' + encodeURIComponent('email tracking'));
  await expect(page.locator('.s-place')).toContainText('left out on purpose');
  await fits(page);
  await shot(page, 'mail6-search-tracking');
});

test('booking hours: a drag paints the block it covers, and weekdays’ hours are typed in one go', async ({ page }) => {
  const was = (await page.request.get('/api/booking-pages').then(r => r.json())).find((p: { slug: string }) => p.slug === 'maya');
  try {
    await page.goto('/booking');
    await page.locator('.bk-open', { hasText: 'Kitchen consultation' }).click();
    const form = page.getByRole('form', { name: 'Set up' });
    const week = form.getByRole('grid', { name: 'Hours, a week to paint' });
    const saved = () => page.waitForResponse(r => r.url().includes('/api/booking-pages/') && r.request().method() === 'PATCH');
    if (!phone()) {
      // From an open cell, dragged across: every cell of the block goes off, not just those the pointer crossed.
      const from = (await week.getByRole('gridcell', { name: 'Mon 9:00 AM' }).boundingBox())!, to = (await week.getByRole('gridcell', { name: 'Wed 10:30 AM' }).boundingBox())!;
      await page.mouse.move(from.x + 4, from.y + 4);
      await page.mouse.down();
      await page.mouse.move(to.x + to.width - 4, to.y + to.height - 4, { steps: 6 });
      await page.mouse.up();
      for (const cell of ['Mon 9:00 AM', 'Mon 10:30 AM', 'Tue 9:30 AM', 'Tue 10:00 AM', 'Wed 9:00 AM', 'Wed 10:30 AM']) await expect(week.getByRole('gridcell', { name: cell })).toHaveAttribute('aria-selected', 'false');
      await expect(week.getByRole('gridcell', { name: 'Thu 9:00 AM' })).toHaveAttribute('aria-selected', 'true');
    }
    const typed = form.getByRole('group', { name: 'Type the hours' });
    await typed.getByRole('combobox', { name: 'Which days' }).selectOption('weekdays');
    await typed.getByRole('combobox', { name: 'From' }).selectOption('600');
    await typed.getByRole('combobox', { name: 'To' }).selectOption('900');
    const wait = saved();
    await typed.getByRole('button', { name: 'Set' }).click();
    await wait;
    const now = (await page.request.get('/api/booking-pages').then(r => r.json())).find((p: { slug: string }) => p.slug === 'maya');
    for (const d of [1, 2, 3, 4, 5]) expect(now.week.filter((h: { weekday: number }) => h.weekday === d)).toEqual([{ weekday: d, from_minute: 600, to_minute: 900 }]);
    await expect(week.getByRole('gridcell', { name: 'Tue 2:30 PM' })).toHaveAttribute('aria-selected', 'true');
    await expect(week.getByRole('gridcell', { name: 'Tue 3:00 PM' })).toHaveAttribute('aria-selected', 'false');
    // Practice on a link says what it means in one press.
    await form.getByRole('radiogroup', { name: 'Meeting link' }).locator('crm-info button').click();
    const tip = form.getByRole('radiogroup', { name: 'Meeting link' }).locator('.ipop');
    await expect(tip).toContainText('leads nowhere');
    // Inside the window, whatever the width, and still when the pointer leaves it: never off its edge.
    await page.mouse.move(0, 0);
    await expect.poll(() => tip.evaluate(el => { const r = el.getBoundingClientRect(); return r.left >= 0 && r.right <= document.documentElement.clientWidth && r.top >= 0 && r.bottom <= innerHeight; })).toBe(true);
    await fits(page);
    await shot(page, 'mail6-booking-hours');
  } finally {
    await page.request.patch(`/api/booking-pages/${was.id}`, { data: { ...was, week: was.business_hours_id ? was.week : undefined } });
  }
});

test('a person’s record: Email opt out ticks in one press, and their sequences stand there with the step and Stop; a sequence keys its dots and takes a call step', async ({ page }) => {
  // Its own person and its own sequence, whatever ran before it on this CRM: a retry or the other width never finds them already stopped.
  const last = unique('Kessler'), name = unique('Trade show follow-up');
  const lead = await make(page, 'lead', { first_name: 'Bram', last_name: last, company: 'Kessler Diner', email: `bram@${last.toLowerCase()}diner.example` });
  // A template of its own, with no merge fields: the first one listed may merge a contact's, which a lead's mail can't be drafted from.
  const template = await page.request.post('/api/templates', { data: { name: unique('Good to meet you'), object: '', subject: 'Good to meet you at the show', body: 'Good to meet you at the trade show. Is next week a good time to talk?' } }).then(r => r.json());
  const made = await page.request.post('/api/sequences', { data: { name, send_days: '0123456', from_minute: 0, to_minute: 1440,
    steps: [{ kind: 'mail', wait_days: 0, email_template_id: template.id }, { kind: 'task', wait_days: 2, task_subject: 'Call about the show', task_type: 'Call' }] } });
  expect(made.ok(), await made.text()).toBe(true);
  const seq = await made.json();
  // However it ends, the sequence is off after it: an active one would mail on into the tests after this.
  try {
    const enrolled = await page.request.post(`/api/sequences/${seq.id}/enrol`, { data: { people: [lead.id] } }).then(r => r.json());
    expect(enrolled.enrolled, JSON.stringify(enrolled)).toBe(1);
    await page.request.post('/api/work', { data: {} });
    const now = await page.request.get(`/api/records/lead/${lead.id}/enrolments`).then(r => r.json());
    expect(now[0]?.state, JSON.stringify(now)).toBe('active');

    await page.goto(`/o/lead/${lead.id}`);
    await expect(page.getByRole('heading', { level: 1 })).toBeVisible();
    if (phone()) await page.getByRole('link', { name: 'Details' }).click();
    const seqs = page.getByRole('region', { name: 'Sequences' });
    await expect(seqs).toContainText(name);
    await expect(seqs).toContainText(/Step \d of 2/);
    await page.getByRole('button', { name: 'All fields' }).click();
    await page.getByRole('button', { name: 'Email opt out' }).click();
    await expect.poll(async () => (await page.request.get(`/api/records/lead/${lead.id}`).then(r => r.json())).has_opted_out_of_email).toBe(true);
    await expect(page.getByRole('switch', { name: 'Email opt out' })).toHaveAttribute('aria-checked', 'true');
    // The sequence's mail on the timeline ends with the word Unsubscribe, never its long signed address.
    if (!phone()) await expect(page.locator('main')).not.toContainText('/unsubscribe/');
    await shot(page, 'mail6-record-sequences');
    await page.getByRole('switch', { name: 'Email opt out' }).click();
    await expect.poll(async () => (await page.request.get(`/api/records/lead/${lead.id}`).then(r => r.json())).has_opted_out_of_email).toBe(false);

    // The sequence's own page: a key to the dots, words for the step, and a call as a step.
    await page.goto(`/sequences?id=${seq.id}`);
    const people = page.getByRole('region', { name: 'People' });
    for (const word of ['Done', 'Next', 'Stopped', 'Still to come']) await expect(people.locator('.sq-key')).toContainText(word);
    await expect(people.getByRole('listitem').filter({ hasText: `Bram ${last}` })).toContainText(/Step \d of 2/);
    await page.getByRole('button', { name: /^Step 2:/ }).click();
    const what = page.getByRole('radiogroup', { name: 'What it does' });
    await expect(what.getByRole('radio', { name: 'Call' })).toHaveAttribute('aria-checked', 'true');
    await fits(page);
    await shot(page, 'mail6-sequence');
    if (phone()) await page.getByRole('dialog').getByRole('button', { name: 'Done' }).click();

    // Stop, from the person's record.
    await page.goto(`/o/lead/${lead.id}`);
    if (phone()) await page.getByRole('link', { name: 'Details' }).click();
    await page.getByRole('region', { name: 'Sequences' }).getByRole('button', { name: `Stop ${name} for Bram ${last}` }).click();
    await expect(page.getByRole('region', { name: 'Sequences' })).toContainText('Stopped by hand');

    // Stopped because the address it sent from became a support mailbox, it says that, here and on the sequence's page.
    for (const path of [`**/api/records/lead/${lead.id}/enrolments`, `**/api/sequences/${seq.id}/people`])
      await page.route(path, async r => { const got = await r.fetch(); await r.fulfill({ response: got, body: (await got.text()).replace('"by_hand"', '"support_mailbox"') }); });
    await page.goto(`/o/lead/${lead.id}`);
    if (phone()) await page.getByRole('link', { name: 'Details' }).click();
    const said = page.getByRole('region', { name: 'Sequences' });
    const why = said.getByText(/^Its address became a support mailbox at step 1 of 2$/), where = people.getByRole('listitem').filter({ hasText: `Bram ${last}` }).locator('.sq-where');
    const whole = async (l: Locator) => expect(await l.evaluate(e => e.scrollWidth - e.clientWidth), 'cut short').toBeLessThanOrEqual(0);
    await expect(why).toBeVisible();
    await whole(why);
    await said.evaluate(e => e.scrollIntoView({ block: 'center' }));
    await fits(page);
    await shot(page, 'mail6-record-support');
    await page.goto(`/sequences?id=${seq.id}`);
    await expect(where).toHaveText('The sender’s address became a support mailbox');
    await whole(where);
    await where.evaluate(e => e.scrollIntoView({ block: 'center' }));
    await fits(page);
    await shot(page, 'mail6-sequence-support');
  } finally {
    await page.request.patch(`/api/sequences/${seq.id}`, { data: { name, is_active: false, steps: [{ kind: 'mail', wait_days: 0, email_template_id: template.id }] } });
  }
});
