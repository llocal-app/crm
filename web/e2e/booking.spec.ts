import { Page, expect, test } from '@playwright/test';
import { phone, shot } from './kit';

// What a stranger sees of meetings, signed out: a person's booking page, a time picked, the
// booking behind its link (added to a calendar, moved, cancelled), a time just taken, a page
// with nothing free, a page that isn't there, and unsubscribing. A booking a test makes it
// cancels; a page it makes it removes.

// The visitor is in another zone than the company: the page is drawn in theirs, said in words.
test.use({ timezoneId: 'America/New_York' });
const good = 'rgb(22, 121, 74)', rest = 'rgb(93, 99, 112)';
const colour = (page: Page, mark: string) => page.locator(mark).evaluate(e => getComputedStyle(e).color);
/** A page a stranger can't go on from: what happened, and the company's own address, never the CRM's Help. */
async function reach(page: Page) {
  await expect(page.getByRole('link', { name: 'Write to Alderwood Kitchen Co.' })).toHaveAttribute('href', /^mailto:/);
  await expect(page.locator('a[href^="/help"], a.brand')).toHaveCount(0);
}

/** Nothing scrolls sideways, and every tap target is 44 pixels high. */
async function fits(page: Page) {
  expect(await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)).toBeLessThanOrEqual(0);
  const small = await page.locator('a.chip, button, .btn').evaluateAll(els => els.filter(e => (e as HTMLElement).offsetHeight > 0 && (e as HTMLElement).offsetHeight < 44).map(e => e.textContent));
  expect(small).toEqual([]);
}

test('a stranger books a time, moves it and cancels it', async ({ page }) => {
  await page.goto('/book/maya');
  await expect(page.getByRole('heading', { name: 'Kitchen consultation' })).toBeVisible();
  await expect(page.locator('.times .chip').first()).toBeVisible();
  await expect(page).toHaveURL(/tz=America%2FNew_York/);
  // The zone is the visitor's to change, and the times follow it.
  const zone = page.getByLabel('Time zone');
  await expect(zone).toHaveValue('America/New_York');
  await expect(zone.locator('option:checked')).toHaveText('New York time');
  // A computer shows the month with its free days marked and the chosen day's times beside it; a phone a strip of days.
  if (phone()) await expect(page.getByRole('navigation', { name: 'Days' }).locator('a.on')).toBeVisible();
  else {
    await expect(page.locator('.cal .grid a.on')).toBeVisible();
    const cal = (await page.locator('.cal').boundingBox())!, times = (await page.locator('.times').boundingBox())!;
    expect(times.x).toBeGreaterThan(cal.x + cal.width);
    // The card sits under the company's name, not floated down the window; the title on one line.
    expect((await page.locator('section.card').boundingBox())!.y).toBeLessThan(160);
    expect(await page.locator('.side h1').evaluate(e => e.getClientRects().length && (e as HTMLElement).offsetHeight < 40)).toBe(true);
  }
  await expect(page.locator('.times .chip').first()).toHaveText(/^\d{1,2}:\d\d [AP]M$/);
  // What to expect stands beside the times.
  await expect(page.locator('.side .about')).toContainText('Bring a sketch');
  // One length, said once: in the chips, which say it as the settings do.
  await expect(page.locator('.who .meta')).not.toContainText('30');
  await expect(page.getByRole('group', { name: 'Length' })).toContainText('30 minutes');
  await fits(page);
  await shot(page, '25-book');
  const first = await page.locator('.times .chip').first().getAttribute('href');
  await zone.selectOption('Asia/Tokyo');
  await expect(page).toHaveURL(/tz=Asia%2FTokyo/);
  await expect(page.getByLabel('Time zone').locator('option:checked')).toHaveText('Tokyo time');
  expect(await page.locator('.times .chip').first().getAttribute('href')).not.toBe(first);
  await page.getByLabel('Time zone').selectOption('America/New_York');
  await expect(page).toHaveURL(/tz=America%2FNew_York/);

  await page.locator('.times .chip').first().click();
  await expect(page.getByRole('button', { name: 'Book it' })).toBeVisible();
  await fits(page);
  await shot(page, '25-book-time');
  const form = page.url();

  await page.getByLabel('Your name').fill('Jordan Ellis');
  await page.getByLabel('Your email').fill('jordan@harborgrill.example');
  await page.getByLabel('What are you planning?').fill('A second line for our grill.');
  await page.getByLabel('Your company').fill('Harbor Grill');
  await page.getByRole('button', { name: 'Book it' }).click();
  await expect(page.getByRole('heading', { name: 'You’re booked' })).toBeVisible();
  // The day as a calendar's leaf, the time large, the length in words.
  await expect(page.locator('.leaf')).toBeVisible();
  await expect(page.locator('.ticket')).toContainText('30 minutes');
  // What was booked is said on the ticket, under its time.
  await expect(page.locator('.ticket .what')).toHaveText('Kitchen consultation');
  await fits(page);
  // One filled button; the booking goes into the booker's own calendar as a file; Cancel is not a button beside Move.
  await expect(page.locator('.btn.fill')).toHaveCount(1);
  await expect(page.getByRole('link', { name: 'Add to calendar' })).toBeVisible();
  await expect(page.getByRole('button', { name: 'Cancel this meeting' })).not.toHaveClass(/btn/);
  expect(await colour(page, '.state .mk')).toBe(good);
  await shot(page, '25-booked');
  const manage = page.url().replace(/\?.*$/, '');
  const file = await page.request.get(manage + '/meeting.ics');
  expect(file.headers()['content-type']).toContain('text/calendar');
  expect(await file.text()).toContain('SUMMARY:Kitchen consultation with Maya Okafor');
  if (!phone()) {
    // On a computer the card stands in the middle of the window, not at its top with the rest empty under it.
    const card = (await page.locator('section.card').boundingBox())!, tall = page.viewportSize()!.height;
    expect(Math.abs(card.y + card.height / 2 - tall / 2)).toBeLessThan(tall * 0.2);
  }

  // The same time again is taken.
  await page.goto(form);
  await page.getByLabel('Your name').fill('Sam Hart');
  await page.getByLabel('Your email').fill('sam@harborgrill.example');
  await page.getByLabel('What are you planning?').fill('Ovens.');
  await page.getByRole('button', { name: 'Book it' }).click();
  // Taken: the free times again, on that page, the taken one not among them.
  // It names the time that went, and rings the nearest that is free.
  await expect(page.getByRole('alert')).toHaveText(/^\d{1,2}:\d\d [AP]M was just taken\. Pick another\.$/);
  await expect(page.locator('.times .chip.near')).toHaveCount(1);
  await expect(page.locator('.times .chip').first()).toBeVisible();
  await expect(page.getByRole('heading', { name: 'Kitchen consultation' })).toBeVisible();
  await fits(page);
  await shot(page, '25-book-taken');
  await page.locator('.times .chip').first().click();
  await expect(page.getByRole('button', { name: 'Book it' })).toBeVisible();

  await page.goto(manage + '?move=1');
  await expect(page.locator('.times button').first()).toBeVisible();
  // What is being moved stays in sight: the page, its host, and the time it is now, struck, on one line.
  await expect(page.getByRole('heading', { name: 'Kitchen consultation' })).toBeVisible();
  expect(await page.locator('.now s').evaluate(e => e.getClientRects().length)).toBe(1);
  await fits(page);
  await shot(page, '25-book-move');
  // Today's last free time may be the only one left: the furthest day offered has all of its own, whatever the hour now.
  await page.goto((await page.locator('nav.strip a').last().getAttribute('href'))!);
  await page.locator('.times button').nth(1).click();
  await expect(page.getByRole('button', { name: 'Cancel this meeting' })).toBeVisible();
  await page.getByRole('button', { name: 'Cancel this meeting' }).click();
  await expect(page.getByRole('heading', { name: 'This meeting is cancelled' })).toBeVisible();
  expect(await colour(page, '.state .mk')).toBe(rest);
  await expect(page.getByRole('link', { name: 'Book another time' })).toHaveAttribute('href', /^\/book\/maya\?tz=/);
  await fits(page);
  await shot(page, '25-book-cancelled');
});

test('a page with nothing free, one that isn’t there, a link that isn’t ours, and unsubscribing', async ({ page }) => {
  const made = await page.request.post('/api/booking-pages', { data: { slug: 'maya-later', name: 'Site visit', minutes: [120], notice_minutes: 20000, days_ahead: 7, place: 'At your kitchen' } }).then(r => r.json());
  try {
    await page.goto('/book/maya-later');
    await expect(page.getByRole('heading', { name: 'No free times right now' })).toBeVisible();
    // Where a meeting in person happens is said beside it.
    await expect(page.locator('.side .where')).toHaveText('At your kitchen');
    await reach(page);
    await fits(page);
    await shot(page, '25-book-none');
  } finally {
    await page.request.delete(`/api/booking-pages/${made.id}`);
  }
  await page.goto('/book/nobody-here');
  await expect(page.getByRole('heading', { name: 'This page isn’t here' })).toBeVisible();
  await expect(page.locator('.state')).toContainText('the page was turned off');
  await reach(page);
  await shot(page, '25-book-gone');
  await page.goto('/book/manage/12-0123456789abcdef0123456789abcdef');
  await expect(page.getByRole('heading', { name: 'This link isn’t one we sent' })).toBeVisible();
  await reach(page);
  await shot(page, '25-book-link');
  // A link the CRM never signed says so at once, and names nobody.
  await page.goto('/unsubscribe/12-0123456789abcdef0123456789abcdef');
  await expect(page.getByRole('heading', { name: 'This link isn’t one we sent' })).toBeVisible();
  await reach(page);
  await shot(page, '25-unsubscribe-link');
});
