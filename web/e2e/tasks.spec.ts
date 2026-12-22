import { BrowserContext, expect, test } from '@playwright/test';
import { frozen, hold, phone, shot } from './kit';

frozen();

// Tasks: one typed from the keyboard, completed in a tap and undone, then done for good; red
// only for the overdue; a repeat shown by its mark; each view and state.

const people = ['Maya Okafor', 'Tom Lindqvist', 'Sam Idowu', 'Luis Ortega', 'Priya Shah'];
const as = (context: BrowserContext, name: string) =>
  context.addCookies([{ name: 'llocal_dev_as', value: String(people.indexOf(name)), url: test.info().project.use.baseURL! }]);

test('a task added from the keyboard, completed, undone, then done', async ({ page }) => {
  await page.goto('/tasks');
  await expect(page.locator('.tk-row').first()).toBeVisible();
  // The day is counted once, by the server: what is still open today and what was ticked today. The bar says it at
  // both widths, the rows are exactly those, and Home says the same of the same day.
  const day = await (await page.request.get('/api/tasks?view=today&whose=mine')).json();
  const said = `${day.done} of ${day.total} done`;
  await expect(page.locator('.tk-share:visible .meta')).toHaveText(said);
  await expect(page.locator('.tk-row')).toHaveCount(day.total);
  await expect(page.locator('.tk-row.isdone')).toHaveCount(day.done);
  // Whom a task is with is a face, and a deal's stakes are a length beside its figure.
  const withAbel = page.locator('.tk-row', { hasText: 'Follow up on the proposal' });
  await expect(withAbel.locator('.tk-w app-face')).toHaveAttribute('aria-label', 'Abel Ortiz');
  await expect(withAbel.locator('.tk-amt')).toHaveText(/^\$[\d,]+$/);
  // What Today shows done was ticked today: Done says so, under today's own day.
  const ticked = await page.locator('.tk-row.isdone .s').allInnerTexts();
  expect(ticked.length).toBe(day.done);
  await page.getByRole('link', { name: 'Done', exact: true }).click();
  await expect(page.locator('.tk-row').first().locator('.tk-d')).toHaveText('Today');
  const first = await page.locator('.tk-row').evaluateAll(rows => { const next = rows.findIndex((r, i) => i > 0 && r.classList.contains('first')); return rows.slice(0, next < 0 ? rows.length : next).map(r => r.querySelector('.s')!.textContent!.trim()); });
  for (const subject of ticked) expect(first).toContain(subject.trim());
  await page.goto('/');
  await expect(page.locator('.h3-today .card-h .meta')).toHaveText(`${day.done} of ${day.total} tasks done`);
  await page.goto('/tasks');
  await expect(page.locator('.tk-row').first()).toBeVisible();
  await shot(page, '15-tasks');
  const subject = 'Call the installer about the walk-in';
  if (phone()) await page.getByRole('textbox', { name: 'Add a task' }).click();
  else await page.keyboard.press('n');
  await expect(page.getByRole('textbox', { name: 'Add a task' })).toBeFocused();
  await page.keyboard.type(subject);
  await page.keyboard.press('Enter');
  const row = page.locator('.tk-row', { hasText: subject });
  await expect(row).toBeVisible();
  await expect(row.locator('.late')).toHaveCount(0);

  const tick = row.getByRole('button', { name: `Done: ${subject}` });
  const at = () => page.locator('.tk-row').evaluateAll((rows, s) => rows.findIndex(r => r.textContent!.includes(s)), subject), was = await at();
  await tick.click();
  // Ticked here, it keeps its row, drawn done: Undo finds it where it was.
  expect(await at()).toBe(was);
  await expect(row.getByRole('button', { name: `Not done: ${subject}` })).toHaveAttribute('aria-pressed', 'true');
  await expect(row).toHaveClass(/isdone/);
  await shot(page, '15-tasks-done-undo', false);
  await expect(page.locator('.toast .btn', { hasText: 'Undo' }).locator('ui-icon')).toBeVisible();
  await page.getByRole('button', { name: 'Undo' }).click();
  await expect(tick).toHaveAttribute('aria-pressed', 'false');

  await tick.click();
  await page.getByRole('button', { name: 'Dismiss' }).click();
  await page.getByRole('link', { name: 'Done', exact: true }).click();
  await expect(page.locator('.tk-row', { hasText: subject })).toBeVisible();
  // Ticked a moment ago, it stands under Today, the day it was done; a day is said once, where its run starts.
  await expect(page.locator('.tk-row').first().locator('.tk-d')).toHaveText('Today');
  expect(await page.locator('.tk-row', { hasText: subject }).evaluate(r => { let at: Element | null = r; while (at && !at.classList.contains('first')) at = at.previousElementSibling; return at?.querySelector('.tk-d')?.textContent; })).toBe('Today');
  expect(new Set(await page.locator('.tk-d').allInnerTexts().then(all => all.filter(Boolean))).size).toBe(await page.locator('.tk-row.first').count());
  // The row just done carries the same ticked circle as every done row under it.
  await expect(page.locator('.tk-row', { hasText: subject }).locator('.tk.done .i')).toBeVisible();
  await expect(page.locator('.tk-row', { hasText: subject }).locator('.tk-tick')).not.toHaveClass(/just/);
  await shot(page, '15-tasks-done');
  // A hyphened word is never cut at its hyphen.
  expect(await page.locator('.tk-row', { hasText: subject }).locator('.s').evaluate(a => {
    const node = [...a.querySelectorAll('*'), a].flatMap(e => [...e.childNodes]).find(n => n.nodeType === 3 && n.textContent!.includes('walk-in'))!;
    const r = document.createRange(), at = node.textContent!.indexOf('walk-in');
    r.setStart(node, at); r.setEnd(node, at + 7);
    return r.getClientRects().length;
  })).toBe(1);
  const made = (await (await page.request.get(`/api/records/task?scope=all&limit=5&q=${encodeURIComponent(subject.trim())}`)).json()).records;
  for (const t of made) await page.request.delete(`/api/records/task/${t.id}`);
});

test('overdue is red, due today is not, and a repeat has its mark', async ({ page }) => {
  await page.goto('/tasks?view=overdue');
  const late = page.locator('.tk-row .late').first();
  await expect(late).toBeVisible();
  const red = await late.evaluate(el => getComputedStyle(el).color);
  await shot(page, '15-tasks-overdue');
  // A record's chip, its tile and its name, is never split across two lines.
  for (const chip of await page.locator('.tk-row .rchip').all()) expect(await chip.evaluate(c => new Set([...c.getClientRects()].map(r => Math.round(r.top))).size)).toBe(1);

  await page.goto('/tasks');
  const today = page.locator('.tk-row', { hasText: 'Send the revised quote' });
  await expect(today).toBeVisible();
  await expect(today.locator('.late')).toHaveCount(0);
  for (const c of await today.locator('*').evaluateAll(els => els.map(el => getComputedStyle(el).color))) expect(c).not.toBe(red);

  await page.goto('/tasks?view=upcoming');
  const repeat = page.locator('.tk-row', { hasText: 'Pipeline review' });
  await expect(repeat.locator('.tk-rep')).toHaveText('Repeats weekly');
  await expect(page.locator('.tk-row .late')).toHaveCount(0);
  await shot(page, '15-tasks-upcoming');
  await expect(page.locator('.tk-row', { hasText: 'Review the drawings' }).locator('.tk-k')).toBeVisible();
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(phone() ? 390 : 1280);
});

test('a Viewer sees tasks with nothing to add, and the waiting and failed states', async ({ page, context }) => {
  await as(context, 'Priya Shah');
  await page.goto('/tasks');
  await expect(page.locator('app-state')).toBeVisible();
  await expect(page.getByRole('textbox', { name: 'Add a task' })).toHaveCount(0);
  // Nothing of theirs today and nothing to add: the one way on is where their days are.
  await expect(page.locator('app-state').getByRole('link', { name: 'Open the calendar' })).toBeVisible();
  await shot(page, '15-tasks-empty');

  await as(context, 'Maya Okafor');
  const release = await hold(page, /\/api\/tasks/);
  await page.goto('/tasks');
  await expect(page.locator('.tk-list[role=status]')).toBeVisible();
  await shot(page, '15-tasks-loading', false);
  await release();

  await page.route(/\/api\/tasks/, r => r.fulfill({ status: 500, contentType: 'text/plain', body: 'Something went wrong in the CRM. If it keeps happening, its log says why: on llocal, in the logs on the app’s page; run on its own, in the server’s output.' }));
  await page.goto('/tasks?view=upcoming');
  await expect(page.getByRole('alert')).toContainText('If it keeps happening, its log says why');
  await shot(page, '15-tasks-failed', false);
});
