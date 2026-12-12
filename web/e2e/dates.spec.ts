import { expect, test } from '@playwright/test';
import { unique } from './kit';

// "Today" is the company's day in the company's time zone (the demo company is in Denver),
// wherever a day is suggested, labelled or compared, whatever the browser's own clock says:
// here a browser on UTC, at 10:30 PM in Denver, when UTC is already tomorrow.
test.use({ timezoneId: 'UTC' });

const denver = (d: Date) => new Intl.DateTimeFormat('en-CA', { timeZone: 'America/Denver', year: 'numeric', month: '2-digit', day: '2-digit' }).format(d);
const short = (ymd: string) => new Intl.DateTimeFormat('en-US', { month: 'short', day: 'numeric', timeZone: 'UTC' }).format(new Date(`${ymd}T12:00:00Z`));

test('at 10:30 PM in Denver, today is still Denver’s day: in a day field’s hint, in what “today” types, and in a new task’s day', async ({ page }) => {
  const day = denver(new Date());
  const offset = new Intl.DateTimeFormat('en-US', { timeZone: 'America/Denver', timeZoneName: 'longOffset' }).formatToParts(new Date()).find(p => p.type === 'timeZoneName')!.value.replace('GMT', '');
  await page.clock.setFixedTime(new Date(`${day}T22:30:00${offset}`));
  await page.goto('/o/opportunity');
  await page.getByRole('main').getByRole('button', { name: 'New', exact: true }).click();
  const form = page.getByRole('dialog');
  const close = form.getByRole('textbox', { name: 'Close date' });
  await expect(close).toHaveAttribute('placeholder', `A day, like ${short(day)}`);
  await close.fill('today');
  await close.press('Tab');
  await expect(close).toHaveValue(short(day));
  await form.getByRole('button', { name: 'Close' }).click();

  await page.goto('/tasks');
  const subject = unique('Check the hood filters');
  await page.getByRole('textbox', { name: 'Add a task' }).fill(subject);
  await page.getByRole('textbox', { name: 'Add a task' }).press('Enter');
  const made = page.locator('.tk-row', { hasText: subject });
  await expect(made).toBeVisible();
  const task = (await (await page.request.get(`/api/records/task?scope=all&limit=5&q=${encodeURIComponent(subject)}&fields=subject,due_date`)).json()).records[0];
  expect(task.due_date).toBe(day);
  await page.request.delete(`/api/records/task/${task.id}`);
});
