import { expect, Page, test } from '@playwright/test';
import { clear, frozen, hold, now, phone, shot, unique } from './kit';

// The browser reads the time from the CRM’s clock: one now on every screen.
frozen();

// The calendar: an event made by pressing a day in the month and found in its week; an event
// opened says when, where and who is coming; moving between periods; each view and state.

const iso = (d: Date) => `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;
const label = (d: Date) => `${d.toLocaleDateString('en-US', { weekday: 'short' })}, ${d.toLocaleDateString('en-US', { month: 'short', day: 'numeric' })}`;

/** A day later this month, not today or tomorrow, so its label is its date. */
function later() {
  const at = new Date(now()), last = new Date(at.getFullYear(), at.getMonth() + 1, 0).getDate();
  return new Date(at.getFullYear(), at.getMonth(), at.getDate() + 2 <= last ? Math.min(last, at.getDate() + 9) : at.getDate() - 3);
}

/**
 * The time the browser reads: the CRM's own where its clock is stopped (a photograph is of one
 * moment, the same on every screen), or else today at eleven, inside the working day whenever the run is.
 */
async function eleven(page: Page) {
  const at = new Date(now());
  if (!process.env['CRM_CLOCK']) at.setHours(11, 0, 0, 0);
  await page.clock.setFixedTime(at);
  return at;
}
/** What is past and what is to come is told between the stand-up's end, at ten, and the walk-through, at two. */
const midday = (at: Date) => at.getHours() * 60 + at.getMinutes() > 600 && at.getHours() < 14;

async function save(page: Page, subject: string) {
  const form = page.getByRole('dialog', { name: /New event/ });
  await expect(form).toBeVisible();
  await form.getByLabel('Subject').fill(subject);
  await form.getByRole('button', { name: 'Save', exact: true }).click();
  await expect(form).toHaveCount(0);
}

test('an event made from a day of the month is found in its week', async ({ page }) => {
  const day = later(), subject = unique('Walk-in survey ');
  await eleven(page);
  await page.goto('/calendar?view=month');
  await expect(page.locator('.cal-cell').first()).toBeVisible();
  await shot(page, '16-calendar-month');
  if (phone()) {
    await page.locator('.cal-cell', { has: page.getByRole('button', { name: new RegExp(`^${label(day)}`) }) }).click();
    await expect(page.locator('#cal-day-h')).toHaveText(label(day));
    await page.getByRole('button', { name: `New event on ${label(day)}` }).click();
  } else {
    await page.locator('.cal-cell', { has: page.getByRole('button', { name: new RegExp(`^${label(day)}`) }) }).hover();
    await page.getByRole('button', { name: `New event on ${label(day)}` }).click();
  }
  await save(page, subject);
  if (!phone()) await expect(page.locator('.cal-chip', { hasText: subject })).toBeVisible();
  else await expect(page.locator('.cal-day .cal-row', { hasText: subject })).toBeVisible();

  await page.goto(`/calendar?date=${iso(day)}`);
  const found = phone() ? page.locator('.cal-day .cal-row', { hasText: subject }) : page.locator('.cal-ev', { hasText: subject });
  await expect(found).toBeVisible();
  await expect(found).toContainText('9');
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(phone() ? 390 : 1280);
  const made = (await (await page.request.get(`/api/records/event?scope=all&limit=5&q=${encodeURIComponent(subject)}`)).json()).records;
  for (const e of made) await page.request.delete(`/api/records/event/${e.id}`);
});

test('an event opened says when, where and who is coming', async ({ page }) => {
  const at = await eleven(page);
  await page.goto('/calendar');
  const standup = phone() ? page.locator('.cal-row', { hasText: 'Team stand-up' }) : page.locator('.cal-ev', { hasText: 'Team stand-up' });
  await expect(standup).toBeVisible();
  if (!phone()) {
    // A block is as tall as its event: the walk-through's 45 minutes against the stand-up's 30.
    const tall = async (name: string) => (await page.locator('.cal-ev', { hasText: name }).boundingBox())!.height;
    expect((await tall('Site walk-through')) / (await tall('Team stand-up'))).toBeGreaterThan(1.35);
  }
  if (!phone()) {
    // The time now is a line in today's column, in view; past events rest grey, what is coming is blue with its record's hue and tile.
    const line = page.locator('.cal-col.today .cal-now');
    const walk = page.locator('.cal-ev', { hasText: 'Site walk-through' });
    if (midday(at)) {
      await expect(line).toBeInViewport();
      expect(await line.evaluate(el => el.offsetTop / 52)).toBeCloseTo(at.getHours() + at.getMinutes() / 60, 1);
      await expect(standup).toHaveClass(/past/);
      await expect(walk).not.toHaveClass(/past/);
    }
    await expect(walk).toHaveClass(/ o-/);
    await expect(walk.locator('.tile')).toBeVisible();
    // Each block stands inside its day's column with room on both sides.
    for (const ev of await page.locator('.cal-ev').all()) {
      const [b, col] = await ev.evaluate(el => [el.getBoundingClientRect(), el.parentElement!.getBoundingClientRect()].map(r => ({ l: r.left, r: r.right })));
      expect(b.l - col.l).toBeGreaterThanOrEqual(3);
      expect(col.r - b.r).toBeGreaterThanOrEqual(3);
    }
  }
  if (!phone()) {
    // A day's own tasks stand in its head as the hollow circles tasks are: as many as are open that day.
    const due = (await (await page.request.get('/api/tasks?view=today&whose=mine')).json()).records.filter((x: { completed_at: string | null }) => !x.completed_at).length;
    await expect(page.locator('.cal-dh.today .cal-tk i')).toHaveCount(Math.min(3, due));
  }
  await shot(page, '16-calendar-week');
  await standup.click();
  const who = page.getByRole('list', { name: 'Who is coming' });
  await expect(who).toContainText('Tom Lindqvist');
  await expect(who).toContainText('Sam Idowu');
  // Whoever made it comes to it: she stands first among who is coming, and an event this afternoon is said to be today.
  await expect(who.locator('li').first()).toHaveText(/Maya Okafor\s*Organizer/);
  await expect(page.locator('.cp-when').first()).toHaveText(/^Today, /);
  await clear(page, standup);
  await shot(page, '16-calendar-event', false);
  await page.keyboard.press('Escape');
  await expect(who).toHaveCount(0);
});

test('moving between periods keeps the grid, and the day view', async ({ page }) => {
  const at = await eleven(page);
  await page.goto('/calendar?view=month');
  const title = page.getByRole('heading', { level: 1 });
  await expect(title).not.toHaveText('');
  const first = await title.innerText();
  const height = await page.locator('.cal-month').evaluate(el => el.getBoundingClientRect().top);
  await page.getByRole('button', { name: 'Next month' }).click();
  await expect(title).not.toHaveText(first);
  expect(await page.locator('.cal-month').evaluate(el => el.getBoundingClientRect().top)).toBe(height);
  await page.getByRole('button', { name: 'Today', exact: true }).click();
  await expect(title).toHaveText(first);

  await page.getByRole('radio', { name: 'Week' }).click();
  const today = page.locator(phone() ? '.cal-day .cal-row' : '.cal-col.today .cal-ev');
  await expect(today.first()).toBeVisible();
  const inWeek = await today.count();
  await page.getByRole('radio', { name: 'Day' }).click();
  // A day is said once: its list on a phone, its hours on a computer.
  const event = (name: string) => page.locator(phone() ? '.cal-day .cal-row' : '.cal-ev', { hasText: name });
  // The day is said once, as the page's title: its list is its events.
  if (phone()) await expect(page.locator('#cal-day-h')).toHaveText('Events');
  else await expect(page.locator('.cal-day')).toBeHidden();
  await expect(page.locator('.cal-strip')).toHaveCount(0);
  await expect(event('Site walk-through')).toBeVisible();
  // The day shows what the week showed for it, each block wide enough to read, and the time now a line across.
  await expect(page.locator(phone() ? '.cal-day .cal-row' : '.cal-ev')).toHaveCount(inWeek);
  if (!phone()) {
    if (midday(at)) await expect(page.locator('.cal-now')).toBeInViewport();
    for (const ev of await page.locator('.cal-ev').all()) expect((await ev.boundingBox())!.width).toBeGreaterThan(300);
    // Beside the hours, the width is the day's: the event in hand, whole, and the day's open tasks. Its block is ringed.
    const rail = page.locator('.cal-rail');
    if (!midday(at)) await page.locator('.cal-ev', { hasText: 'Site walk-through' }).click();
    await expect(rail.locator('.cal-pick h2')).toHaveText('Site walk-through');
    await expect(rail.locator('.cal-pick')).toContainText('St. Anne’s Hospital');
    await expect(page.locator('.cal-ev.on')).toHaveText(/Site walk-through/);
    await expect(rail.locator('.cal-tasks li')).not.toHaveCount(0);
    const [hours, beside] = [await page.locator('.cal-time').boundingBox(), await rail.boundingBox()];
    expect(beside!.x).toBeGreaterThanOrEqual(hours!.x + hours!.width);
    expect(beside!.x + beside!.width).toBeLessThanOrEqual(1280);
    // Another event pressed is the one in hand, there, with no popover over the hours.
    await page.locator('.cal-ev', { hasText: 'Team stand-up' }).click();
    await expect(rail.locator('.cal-pick h2')).toHaveText('Team stand-up');
    await expect(page.locator('.cpop:popover-open')).toHaveCount(0);
    await page.locator('.cal-ev', { hasText: 'Site walk-through' }).click();
  }
  await shot(page, '16-calendar-day');
  const before = await page.getByRole('heading', { level: 1 }).innerText();
  await page.getByRole('button', { name: 'Next day' }).click();
  await expect(page.getByRole('heading', { level: 1 })).not.toHaveText(before);
  await expect(event('Measure the site')).toBeVisible();
});

test('the calendar waiting, empty and failed', async ({ page }) => {
  const release = await hold(page, /\/api\/calendar/);
  await page.goto('/calendar?view=month');
  await expect(page.locator('.cal-month.bone')).toBeVisible();
  // A month on its way is its grid and days with nothing drawn on them that could be taken for an event, and the three dots of
  // something working over its middle: never an empty month.
  await expect(page.locator('.cal-month').getByRole('status', { name: 'Loading' })).toBeVisible();
  // On a phone the grid's middle is a day: the dots stand in the middle of the day's list under it instead, never on a date.
  await expect(page.locator(phone() ? '.cal-day .cal-load .dots' : '.cal-month .cal-load .dots')).toBeVisible();
  if (phone()) await expect(page.locator('.cal-month .cal-load .dots')).toBeHidden();
  if (!phone()) {
    const [grid, dots] = [await page.locator('.cal-month').boundingBox(), await page.locator('.cal-month .cal-load .dots').boundingBox()];
    expect(Math.abs(dots!.x + dots!.width / 2 - (grid!.x + grid!.width / 2))).toBeLessThan(4);
  }
  await expect(page.locator('.cal-month :is(.cal-chip, .cal-dots, .cal-bone):visible')).toHaveCount(0);
  await expect(page.locator('.cal-none')).toHaveCount(0);
  await shot(page, '16-calendar-loading', false);
  await release();
  await expect(page.locator('.cal-month').getByRole('status', { name: 'Loading' })).toHaveCount(0);

  const far = new Date(new Date(now()).getFullYear() + 3, 2, 10);
  // A month that loaded with nothing in it says so.
  await page.goto(`/calendar?view=month&date=${iso(far)}`);
  await expect(page.locator('.cal-none')).toHaveText('Nothing this monthAdd one');
  // The day asked for is ringed at both widths, and Add one makes an event on it.
  await expect(page.locator('.cal-cell.chosen .cal-n')).toHaveText('10');
  expect(await page.locator('.cal-cell.chosen .cal-n').evaluate(el => getComputedStyle(el).boxShadow)).not.toBe('none');
  await shot(page, '16-calendar-month-empty', false);
  await page.goto(`/calendar?view=day&date=${iso(far)}`);
  const free = page.locator('.cal-free:visible');
  await expect(free).toHaveText('Nothing planned. Add one');
  // On a computer it is said once, beside the hours where the event in hand would stand, in view; the hours stay bare.
  if (!phone()) {
    await expect(free).toBeInViewport();
    await expect(page.locator('.cal-rail .cal-free')).toBeVisible();
    await expect(page.locator('.cal-grid .cal-free')).toBeHidden();
    await expect(page.locator('.cal-day')).toBeHidden();
  } else {
    // The day is said once, as the page's title: its list does not say it again.
    await expect(page.locator('#cal-day-h')).toHaveText('Events');
  }
  await shot(page, '16-calendar-day-empty', false);

  await page.route(/\/api\/calendar/, r => r.fulfill({ status: 500, contentType: 'text/plain', body: 'Something went wrong in the CRM. If it keeps happening, its log says why: on llocal, in the logs on the app’s page; run on its own, in the server’s output.' }));
  await page.goto('/calendar?view=week');
  await expect(page.getByRole('alert')).toContainText('If it keeps happening, its log says why');
  await shot(page, '16-calendar-failed', false);
});
