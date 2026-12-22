import { expect, Page, test } from '@playwright/test';
import { frozen, now, shot, unique } from './kit';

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
  await page.locator('.cal-cell', { has: page.getByRole('button', { name: new RegExp(`^${label(day)}`) }) }).hover();
  await page.getByRole('button', { name: `New event on ${label(day)}` }).click();
  await save(page, subject);
  await expect(page.locator('.cal-chip', { hasText: subject })).toBeVisible();

  await page.goto(`/calendar?date=${iso(day)}`);
  const found = page.locator('.cal-ev', { hasText: subject });
  await expect(found).toBeVisible();
  await expect(found).toContainText('9');
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(1280);
  const made = (await (await page.request.get(`/api/records/event?scope=all&limit=5&q=${encodeURIComponent(subject)}`)).json()).records;
  for (const e of made) await page.request.delete(`/api/records/event/${e.id}`);
});
