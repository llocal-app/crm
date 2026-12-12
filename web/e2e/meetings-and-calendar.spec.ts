import { BrowserContext, expect, Page, test } from '@playwright/test';
import { phone, shot, unique } from './kit';

// What the eighth round of walks found, made true or said where it is: a meeting moved or
// cancelled reaches its host and every card that names it; the customer is promised only what
// will happen; the booking settings say how to keep fewer hours; Email Opt Out is in a person's
// menu and their changes; the calendar opens at the working day; a manager's Home names who is
// furthest behind; a filter compares in words, opens to be changed and takes Enter; a new
// dashboard says it was made; a quote line says whether it is taxed. What a test makes it
// takes away again.

const people = ['Maya Okafor', 'Tom Lindqvist', 'Sam Idowu', 'Luis Ortega', 'Priya Shah', 'Kai Wen', 'Hannah Cole', 'Ana Brandt'];
const as = (context: BrowserContext, name: string) => context.addCookies([{ name: 'llocal_dev_as', value: String(people.indexOf(name)), url: test.info().project.use.baseURL! }]);
const fits = async (page: Page) => expect(await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)).toBeLessThanOrEqual(0);
const mine: [string, number][] = [];
async function make(page: Page, object: string, values: Record<string, unknown>) {
  const made = await page.request.post(`/api/records/${object}`, { data: { values } }).then(r => r.json());
  mine.push([object, made.id]);
  return made as { id: number };
}
/** The demo's own sequence, by its name: another spec's may stand before it in the list. */
const seeded = async (page: Page) => (await page.request.get('/api/sequences').then(r => r.json())).find((s: { name: string }) => s.name === 'New lead follow-up') as { id: number };
test.afterEach(async ({ page, context }) => {
  await as(context, 'Maya Okafor');
  for (const [object, id] of mine.splice(0).reverse()) await page.request.delete(`/api/records/${object}/${id}`);
});

test('a meeting the customer moves and cancels reaches its host, and every card says what became of it', async ({ page, context }) => {
  const name = unique('Robin Vale'), email = `${name.toLowerCase().replace(' ', '.')}@valebakery.example`;
  await as(context, 'Maya Okafor');
  const lead = await make(page, 'lead', { first_name: name.split(' ')[0], last_name: name.split(' ')[1], email, company: 'Vale Bakery' });
  const sequence = await seeded(page);
  await page.request.post(`/api/sequences/${sequence.id}/enrol`, { data: { people: [lead.id] } });

  // Booked by a colleague of hers on her page: she is told it was booked, not that something was handed to her.
  await as(context, 'Tom Lindqvist');
  await page.goto('/book/maya');
  await page.locator('.times .chip').first().click();
  await page.getByLabel('Your name').fill(name);
  await page.getByLabel('Your email').fill(email);
  await page.getByLabel('What are you planning?').fill('A proofing cabinet.');
  await page.getByLabel('Your company').fill('Vale Bakery');
  await page.getByRole('button', { name: 'Book it' }).click();
  await expect(page.getByRole('heading', { name: 'You’re booked' })).toBeVisible();
  // Her mail is a practice one, which goes to nobody: no confirmation is promised; the page says how to come back to it.
  await expect(page.locator('.ticket')).not.toContainText('on its way');
  await expect(page.locator('.ticket')).toContainText('Keep this page’s address');
  await fits(page);
  await shot(page, 'w8-booked');
  const manage = page.url().replace(/\?.*$/, '');

  // Moved: the page says so in words, from when to when.
  await page.goto(manage + '?move=1');
  await page.goto((await page.locator('nav.strip a').last().getAttribute('href'))!);
  await page.locator('.times button').nth(1).click();
  await expect(page.getByRole('heading', { name: 'Your meeting is moved' })).toBeVisible();
  await expect(page.locator('.ticket .was')).toHaveText(/^Moved from .+ \d{1,2}:\d\d [AP]M to .+ \d{1,2}:\d\d [AP]M$/);
  await fits(page);
  await shot(page, 'w8-moved');

  // The sequence the booking stopped names the meeting, at its new time.
  await as(context, 'Maya Okafor');
  const card = async () => (await page.request.get(`/api/records/lead/${lead.id}/enrolments`).then(r => r.json()))[0];
  expect((await card()).meeting).toMatchObject({ cancelled: false });

  await as(context, 'Tom Lindqvist');
  await page.goto(manage);
  await page.getByRole('button', { name: 'Cancel this meeting' }).click();
  await expect(page.getByRole('heading', { name: 'This meeting is cancelled' })).toBeVisible();

  // The host: her bell says it was cancelled, the lead's meetings say it moved and was cancelled, and the sequence's card says the meeting is cancelled.
  await as(context, 'Maya Okafor');
  await page.goto(`/o/lead/${lead.id}`);
  await page.getByRole('button', { name: /^Notifications/ }).click();
  const bell = page.getByRole('dialog', { name: 'Notifications' });
  // Tom, signed in, played the customer: the act is his, said as his.
  await expect(bell.locator('.bp-n').filter({ hasText: name }).first()).toContainText(`Tom cancelled Kitchen consultation with ${name}`);
  await expect(bell).not.toContainText(`${name} is yours now`);
  await shot(page, 'w8-bell', !phone(), true);
  await page.keyboard.press('Escape');
  expect((await card()).meeting).toMatchObject({ cancelled: true });
  const earlier = page.getByRole('list', { name: 'Earlier' });
  await expect(earlier).toContainText('Kitchen consultation cancelled');
  await expect(earlier).toContainText('Kitchen consultation moved');
  // Said whole, at either width: the move's times are never cut off.
  expect(await earlier.locator('.x.whole').evaluateAll(els => els.every(e => e.scrollWidth <= e.clientWidth + 1))).toBe(true);
  await earlier.getByText('Kitchen consultation cancelled').scrollIntoViewIfNeeded();
  await shot(page, 'w8-timeline', false);
  if (!phone()) await expect(page.getByText('Booked a meeting at step 1 of')).toContainText('since cancelled');
  const meetings = (await page.request.get(`/api/records/lead/${lead.id}/timeline?kind=meeting,event`).then(r => r.json())).past.filter((l: { event?: string }) => l.event === 'meeting');
  expect(meetings).toHaveLength(2);
});

test('the booking settings say how to keep fewer hours, a question says Required beside its switch, and a booking made beside them keeps its own address', async ({ page, context }) => {
  await as(context, 'Maya Okafor');
  // A booking page's address is the CRM's own, here a laptop's: shown as an install's would be.
  await page.route('**/api/booking-pages', async r => {
    if (r.request().method() !== 'GET') return r.continue();
    const got = await r.fetch();
    await r.fulfill({ response: got, body: (await got.text()).replace(/http:\/\/(?:localhost|127\.0\.0\.1):\d+/g, 'https://crm.alderwood.example') });
  });
  await page.goto('/booking');
  await page.locator('.bk-open', { hasText: 'Kitchen consultation' }).click();
  await expect(page.locator('.bk-how')).toContainText('press or drag across the week');
  await page.getByRole('button', { name: 'Question', exact: true }).click();
  const asked = page.getByRole('textbox', { name: 'Question 3' });
  await asked.fill('Which kitchen?');
  const required = page.locator('.bk-qs li').filter({ has: asked }).locator('.bk-req');
  await expect(required).toHaveText('Required');
  await expect(required.getByRole('switch')).toBeVisible();
  await page.locator('.bk-qs').scrollIntoViewIfNeeded();
  await fits(page);
  await shot(page, 'w8-booking-settings', false);
  await page.getByRole('button', { name: 'Stop asking Which kitchen?' }).click();
  await expect(page.getByRole('textbox', { name: 'Question 3' })).toHaveCount(0);
  await expect(page.locator('.bk-state')).toContainText('Saved');

  // Booked in the frame by its own host: its address stands in the bar, and she is told nothing of her own act.
  if (phone()) await page.getByRole('tab', { name: 'The page' }).click();
  const frame = page.frameLocator('iframe.bk-frame'), sky = unique('Sky Ash'), email = `${sky.toLowerCase().replace(' ', '.')}@ashbakery.example`;
  await frame.locator('.times .chip').first().click();
  await frame.getByLabel('Your name').fill(sky);
  await frame.getByLabel('Your email').fill(email);
  await frame.getByLabel('What are you planning?').fill('An oven.');
  await frame.getByLabel('Your company').fill('Ash Bakery');
  await frame.getByRole('button', { name: 'Book it' }).click();
  await expect(frame.getByRole('heading', { name: 'You’re booked' })).toBeVisible();
  await expect(page.locator('.bk-booked')).toHaveText('The booking’s own page');
  await expect(page.locator('.bk-bar .bk-url')).toContainText('/book/manage/');
  await fits(page);
  // On a phone the frame is as tall as the page in it: the screen scrolls to Cancel, the frame has nothing hidden.
  if (phone()) {
    await expect.poll(() => frame.locator('html').evaluate(h => h.scrollHeight - h.clientHeight)).toBeLessThanOrEqual(0);
    await frame.getByRole('button', { name: 'Cancel this meeting' }).scrollIntoViewIfNeeded();
  }
  await shot(page, 'w8-booked-in-frame');
  await frame.getByRole('button', { name: 'Cancel this meeting' }).click();
  await expect(frame.getByRole('heading', { name: 'This meeting is cancelled' })).toBeVisible();
  const lead = (await page.request.get(`/api/records/lead?scope=all&limit=5&q=${encodeURIComponent(email)}`).then(r => r.json())).records[0];
  mine.push(['lead', lead.id]);
  const notices = (await page.request.get('/api/notifications').then(r => r.json())).notifications;
  expect(notices.filter((n: { kind: string; record_id: number }) => n.record_id === lead.id)).toEqual([]);
});

test('Email Opt Out is in a person’s menu, kept in their changes with who and when, and found by its Salesforce name', async ({ page, context }) => {
  await as(context, 'Maya Okafor');
  const last = unique('Haddad');
  const lead = await make(page, 'lead', { first_name: 'Noor', last_name: last, email: `noor.${last.toLowerCase()}@haddadcafe.example`, company: 'Haddad Café' });
  await page.goto(`/o/lead/${lead.id}`);
  await page.getByRole('button', { name: /^More:/ }).click();
  const opt = page.getByRole('menuitemcheckbox', { name: /Email opt out/i });
  await expect(opt).toHaveAttribute('aria-checked', 'false');
  await shot(page, 'w8-optout-menu', !phone(), true);
  await opt.click();
  await expect(page.locator('.toast').first()).toContainText(/is on: no mail goes to/);
  await expect.poll(async () => (await page.request.get(`/api/records/lead/${lead.id}`).then(r => r.json())).has_opted_out_of_email).toBe(true);
  const changes = (await page.request.get(`/api/records/lead/${lead.id}/timeline?kind=change`).then(r => r.json())).past;
  expect(changes.find((c: { field?: string }) => c.field === 'has_opted_out_of_email')).toMatchObject({ 'changed_by.name': 'Maya Okafor', new_value: '1' });
  await page.getByRole('button', { name: /^More:/ }).click();
  await expect(page.getByRole('menuitemcheckbox', { name: /Email opt out/i })).toHaveAttribute('aria-checked', 'true');
  await page.keyboard.press('Escape');
  // Salesforce's words find where it is turned on.
  const found = await page.request.get(`/api/search?q=${encodeURIComponent('Email Opt Out')}`).then(r => r.json());
  expect(found.go.find((p: { name: string }) => p.name === 'lead').says).toContain('its menu (the three dots) turns all mail to them off');
  await page.goto('/');
  if (phone()) await page.getByRole('button', { name: 'Search', exact: true }).click();
  const field = page.getByRole('combobox', { name: /Search everything/ });
  await field.click();
  await field.pressSequentially('Email Opt Out');
  await expect(page.getByRole('option', { name: /Leads/ }).first()).toBeVisible();
  await shot(page, 'w8-optout-search', false, true);
});

test('the calendar opens at the working day, not at the hour it is at night', async ({ page, context }) => {
  test.skip(phone(), 'a phone’s day and week are lists of what is planned, with no hours to scroll');
  await as(context, 'Maya Okafor');
  const company = (await page.request.get('/api/catalog').then(r => r.json())).company;
  // Ten at night in the company's zone.
  const at = new Date(new Date().toLocaleString('en-US', { timeZone: company.time_zone }));
  const night = new Date(Date.now() + (22 - at.getHours()) * 3_600_000 - at.getMinutes() * 60_000);
  await page.clock.setFixedTime(night);
  await page.goto('/calendar?view=week');
  const scroller = page.locator('.cal-scroll');
  await expect(page.locator('.cal-hours span').first()).toBeAttached();
  const from = Math.floor((company.day_from ?? 480) / 60);
  await expect.poll(async () => scroller.evaluate((el, h) => {
    const label = [...el.querySelectorAll<HTMLElement>('.cal-hours span')][h], box = el.getBoundingClientRect(), at = label.getBoundingClientRect();
    return at.top >= box.top && at.bottom <= box.bottom;
  }, from)).toBe(true);
  await shot(page, 'w8-calendar-night', false);
});

test('a manager’s Home names who on the team is furthest behind their quota, a press from the forecast, which says why someone else is not there', async ({ page, context }) => {
  await as(context, 'Tom Lindqvist');
  await page.goto('/');
  const behind = page.locator(phone() ? 'a.h3-behind.only-phone' : '.h3-side a.h3-behind');
  await expect(behind).toContainText(/^Furthest behind their quota: .+, \d+% of it/);
  await behind.scrollIntoViewIfNeeded();
  await shot(page, 'w8-home-behind', !phone(), true);
  await behind.click();
  await expect(page).toHaveURL(/\/forecast\?t=\d+/);
  await page.getByRole('button', { name: /^Whose:/ }).click();
  await expect(page.locator('.fc-not')).toHaveText('Only your teams’ people are here. Someone else’s quota is set by an Admin, or they join your team at llocal.');
  await shot(page, 'w8-forecast-not', !phone(), true);
});

test('a number filter compares in words, any field is a filter without being a column, and Open only is a switch that is off', async ({ page, context }) => {
  await as(context, 'Tom Lindqvist');
  await page.goto('/o/opportunity?scope=all&f=[]');
  await expect(page.locator(phone() ? '.plist li' : '.dt tbody tr').first()).toBeVisible();
  // Open only, off: closed deals stand in the list; pressed, they go, and the stage's chip says Open.
  if (phone()) await page.getByRole('button', { name: 'Filter', exact: true }).click();
  await expect(page.getByRole('button', { name: 'Open only' })).toHaveAttribute('aria-pressed', 'false');
  await shot(page, 'w8-list-open-only', false);
  if (phone()) await page.getByRole('dialog', { name: 'Filters' }).getByRole('button', { name: 'Done' }).click();
  await page.getByRole('button', { name: 'Add a filter' }).first().click();
  const pick = page.getByRole('textbox', { name: 'Find a field to filter by' });
  await expect(pick).toHaveAttribute('placeholder', 'Find any field');
  await expect(page.locator('.fadd-hd').first()).toHaveText('Its columns');
  await expect(page.locator('.fadd-hd').nth(1)).toHaveText('Every other field');
  // Enter takes the first field that matches.
  await pick.fill('Amount');
  await pick.press('Enter');
  const ways = page.getByRole('radiogroup', { name: 'How it compares' });
  for (const w of ['More than', 'Less than', 'At least', 'At most', 'Between', 'Equals']) await expect(ways.getByRole('radio', { name: w })).toBeVisible();
  await ways.getByRole('radio', { name: 'More than' }).click();
  await page.getByLabel('More than', { exact: true }).fill('25000');
  await shot(page, 'w8-filter-compare', false, true);
  await page.getByRole('button', { name: 'Add filter' }).click();
  await expect.poll(() => decodeURIComponent(page.url())).toContain('"op":">"');
  if (phone()) await page.getByRole('button', { name: /^Filters/ }).filter({ hasText: 'Filters' }).click();
  await expect(page.getByRole('button', { name: /^Change the filter Amount more than \$25,000/ }).first()).toBeVisible();
  if (phone()) await page.getByRole('dialog', { name: 'Filters' }).getByRole('button', { name: 'Done' }).click();
  // Last activity, though no column, is a filter.
  await page.getByRole('button', { name: 'Add a filter' }).first().click();
  await page.getByRole('textbox', { name: 'Find a field to filter by' }).fill('Last activ');
  await expect(page.getByRole('option', { name: 'Last activity', exact: true })).toBeVisible();
});

test('a report’s filter chip opens to be changed, Enter takes a field, and a new dashboard says it was made with a way to open it', async ({ page, context }) => {
  test.skip(phone(), 'a phone builds behind Edit with the same wells and the same picker, which the list’s filter proves at its width');
  await as(context, 'Tom Lindqvist');
  await page.goto('/reports/new');
  await page.getByRole('button', { name: 'Opportunities' }).click();
  await page.getByRole('button', { name: 'Add to Rows' }).click();
  const find = page.getByPlaceholder('Find a field').first();
  await find.fill('Stage');
  await expect(page.locator('.fadd-opt.hot')).toHaveCount(1);
  await find.press('Enter');
  await expect(page.locator('.rp-well').filter({ hasText: 'Rows' }).locator('.rp-c')).toContainText('Stage');
  await page.getByRole('group', { name: 'Which records' }).getByRole('button', { name: 'Add a filter' }).click();
  await page.getByPlaceholder('Find any field').fill('Amount');
  await page.getByRole('option', { name: 'Amount', exact: true }).click();
  await page.getByRole('radio', { name: 'At least' }).click();
  await page.getByLabel('At least', { exact: true }).fill('25000');
  await page.getByRole('button', { name: 'Add filter' }).click();
  // The chip's body opens it filled in; changed to more than, it says so.
  await page.getByRole('group', { name: 'Which records' }).getByRole('button', { name: /^Change the filter Amount/ }).click();
  await expect(page.getByRole('radio', { name: 'At least' })).toHaveAttribute('aria-checked', 'true');
  await page.getByRole('radio', { name: 'More than' }).click();
  await page.getByRole('button', { name: 'Change filter' }).click();
  await expect(page.getByRole('group', { name: 'Which records' })).toContainText('more than $25,000');
  await expect(page.locator('.rp-well').filter({ hasText: 'Filters' }).locator('.chip')).toHaveCount(1);
  await shot(page, 'w8-report-filter', false);
  const named = unique('Big deals check');
  await page.getByRole('button', { name: 'Save', exact: true }).click();
  await page.getByLabel('Name', { exact: true }).fill(named);
  await page.locator('.savepop').getByRole('button', { name: 'Save', exact: true }).click();
  await expect(page).toHaveURL(/\/reports\/\d+/);
  const report = Number(page.url().match(/\/reports\/(\d+)/)![1]);
  await page.getByRole('button', { name: 'Add to dashboard' }).click();
  await page.getByRole('menuitem', { name: 'New dashboard' }).click();
  const board = unique('Team check');
  await page.getByLabel('Name of the new dashboard').fill(board);
  await page.getByRole('button', { name: 'Make it' }).click();
  await expect(page.locator('.rp-added')).toContainText(`Made ${board}, with this report on it`);
  await shot(page, 'w8-dashboard-made', false, true);
  await page.getByRole('link', { name: `Open ${board}` }).click();
  await expect(page).toHaveURL(/\/dashboards\/\d+/);
  const dashboard = Number(page.url().match(/\/dashboards\/(\d+)/)![1]);
  await expect(page.locator('main')).toContainText(named);
  await page.request.delete(`/api/dashboards/${dashboard}`);
  await page.request.delete(`/api/reports/${report}`);
});

test('a quote line says whether it is taxed, in words that cannot be read the other way', async ({ page, context }) => {
  await as(context, 'Maya Okafor');
  const quote = (await page.request.get('/api/records/quote?scope=all&limit=20&q=Deck%20oven').then(r => r.json())).records[0];
  await page.goto(`/o/quote/${quote.id}`);
  // A phone keeps the lines under Details.
  if (phone()) await page.getByRole('link', { name: 'Details' }).click();
  const tax = page.getByRole('region', { name: 'Lines' }).locator('.ln-tax').first();
  await expect(tax).toHaveText('Taxed');
  await expect(tax).toHaveAttribute('aria-pressed', 'true');
  await tax.scrollIntoViewIfNeeded();
  await shot(page, 'w8-quote-taxed', false);
  await tax.click();
  await expect(tax).toHaveText('Not taxed');
  await tax.click();
  await expect(tax).toHaveText('Taxed');
});

test('a sequence names the people in hand, and keys its dots right over them', async ({ page, context }) => {
  await as(context, 'Maya Okafor');
  const moreau = unique('Moreau'), brandt = unique('Brandt');
  const a = await make(page, 'lead', { first_name: 'Ines', last_name: moreau, email: `ines.${moreau.toLowerCase()}@moreau.example`, company: 'Moreau Deli' });
  const b = await make(page, 'lead', { first_name: 'Theo', last_name: brandt, email: `theo.${brandt.toLowerCase()}@brandt.example`, company: 'Brandt Diner' });
  await page.goto(`/sequences?people=${a.id},${b.id}`);
  await expect(page.locator('.sq-ask b')).toHaveText(/^Enrol Ines .+ and Theo .+$/);
  await shot(page, 'w8-seq-strip');
  const sequence = await seeded(page);
  await page.request.post(`/api/sequences/${sequence.id}/enrol`, { data: { people: [a.id] } });
  await page.goto(`/sequences?id=${sequence.id}`);
  const people = page.getByRole('region', { name: 'People' });
  await expect(people.locator('.sq-keyrow .sq-key')).toContainText('Still to come');
  if (!phone()) {
    const key = (await people.locator('.sq-keyrow .sq-key').boundingBox())!, dots = (await people.locator('.sq-rows li:not(.sq-keyrow) crm-run').first().boundingBox())!;
    expect(Math.abs(key.x - dots.x)).toBeLessThan(2);
  }
  await people.scrollIntoViewIfNeeded();
  await fits(page);
  await shot(page, 'w8-seq-people', false);
});
