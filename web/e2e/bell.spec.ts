import { BrowserContext, expect, test } from '@playwright/test';
import { frozen, clear, hold, now, phone, shot } from './kit';

// The browser reads the time from the CRM’s clock: one now on every screen.
frozen();

// The bell: a mention made by someone else arrives without a reload, opening it reads it, and
// the count is never red; mark all read; empty, waiting and failed.

const people = ['Maya Okafor', 'Tom Lindqvist', 'Sam Idowu', 'Luis Ortega', 'Priya Shah'];
const as = (context: BrowserContext, name: string) =>
  context.addCookies([{ name: 'llocal_dev_as', value: String(people.indexOf(name)), url: test.info().project.use.baseURL! }]);

test('a mention arrives live, and opening it reads it', async ({ page, context, browser }) => {
  await as(context, 'Tom Lindqvist');
  await page.goto('/');
  const bell = page.locator('button.bell');
  await expect(bell).toBeVisible();
  const count = async () => ((await bell.locator('.count').count()) ? Number(await bell.locator('.count').textContent()) : 0);
  // What the bell says once its count has come, not before: the server's own number.
  const before = (await (await page.request.get('/api/notifications/count')).json()).unread as number;
  await expect.poll(count).toBe(before);

  // Maya, in a browser of her own, mentions Tom on one of his deals.
  const maya = await browser.newContext({ baseURL: test.info().project.use.baseURL });
  await as(maya, 'Maya Okafor');
  const filter = encodeURIComponent(JSON.stringify([{ field: 'owner_id', op: '=', value: 2 }, { field: 'is_closed', op: '=', value: false }]));
  // A deal of each width's own, so a run of both through one CRM never finds the other's mention grouped with this one.
  const deal = (await (await maya.request.get(`/api/records/opportunity?scope=all&fields=name&limit=2&filter=${filter}`)).json()).records[phone() ? 1 : 0];
  const said = await maya.request.post(`/api/records/opportunity/${deal.id}/activities`, { data: { kind: 'note', body: 'Can you look at the delivery date with me?', mentions: [2] } });
  expect(said.ok()).toBe(true);

  await expect.poll(count).toBe(before + 1);
  const red = await page.evaluate(() => getComputedStyle(document.querySelector('.tool.bell .count')!).backgroundColor);
  expect(red).not.toMatch(/rgb\((1[5-9]\d|2\d\d), ?([0-7]?\d), ?([0-7]?\d)\)/);
  await bell.click();
  const line = page.getByRole('button', { name: new RegExp(`^Maya mentioned you on ${deal.name}.*unread$`) }).first();
  await expect(line).toBeVisible();
  await shot(page, '17-bell-live', false);
  await line.click();
  await expect(page).toHaveURL(new RegExp(`/o/opportunity/${deal.id}$`));
  await expect.poll(count).toBe(before);

  await bell.click();
  await expect(page.getByRole('button', { name: new RegExp(`^Maya mentioned you on ${deal.name}`) }).first()).not.toHaveAccessibleName(/unread$/);
  await page.keyboard.press('Escape');
  // The note taken away again takes its notice with it: the bell tells of nothing that is gone.
  expect((await maya.request.delete(`/api/activities/${(await said.json()).id}`)).ok()).toBe(true);
  await maya.close();
  await bell.click();
  await expect(page.getByRole('button', { name: new RegExp(`^Maya mentioned you on ${deal.name}`) })).toHaveCount(0);
  await page.keyboard.press('Escape');
});

test('mark all read', async ({ page, browser }) => {
  const tom = await browser.newContext({ baseURL: test.info().project.use.baseURL });
  await as(tom, 'Tom Lindqvist');
  const filter = encodeURIComponent(JSON.stringify([{ field: 'owner_id', op: '=', value: 2 }]));
  const deal = (await (await tom.request.get(`/api/records/opportunity?scope=all&fields=name&limit=2&filter=${filter}`)).json()).records[phone() ? 1 : 0];
  const note = await tom.request.post(`/api/records/opportunity/${deal.id}/activities`, { data: { kind: 'note', body: 'Your view?', mentions: [1] } });
  expect(note.ok()).toBe(true);
  const noteId = (await note.json()).id;
  await tom.close();

  await page.goto('/');
  const bell = page.locator('button.bell');
  await expect(bell.locator('.count')).toBeVisible();
  // Home and its bell are photographed at one moment, so the count they show is the same count.
  await expect(page.locator('.h3-hero h1')).toHaveText('Call Dana Reyes about the delivery date');
  await expect(page.locator(phone() ? '.h3-kpi' : '.h3-pipe .pl').first()).toBeVisible();
  // The time now, by the CRM's clock, stands after what has begun and before what is still to come.
  const today = await page.locator('.h3-today .h3-ag > li').evaluateAll(all => all.map(li => (li.classList.contains('nowl') ? 'now' : li.textContent!.includes('Team stand-up') ? 'stand-up' : li.textContent!.includes('Site walk-through') ? 'walk' : '')));
  const clock = new Date(now()), hour = clock.getHours() + clock.getMinutes() / 60;
  if (today.includes('stand-up')) expect(today.indexOf('stand-up') < today.indexOf('now')).toBe(hour >= 9.5);
  if (today.includes('walk')) expect(today.indexOf('walk') < today.indexOf('now')).toBe(hour >= 14);
  await shot(page, '01-home');
  const count = await bell.locator('.count').innerText();
  await bell.click();
  await expect(page.locator('.bp-n.unread').first()).toBeVisible();
  await expect(bell.locator('.count')).toHaveText(count);
  // The late call, unread, stands first, with any other task gone late and unread; the rest newest first, whatever order the notices were written in.
  await expect(page.locator('.bp-n').first()).toContainText('Call Dana Reyes about the delivery date is late');
  const times = await page.locator('.bp-n').evaluateAll(all => all.filter(n => !(n.classList.contains('unread') && n.querySelector('.late'))).map(n => n.querySelector('time')!.getAttribute('datetime')));
  expect(times.length).toBeGreaterThan(1);
  expect(times).toEqual([...times].sort().reverse());
  // The count on the bell is the unread lines above Older: nothing unread waits under it.
  const above = await page.locator('.bp-list > li').evaluateAll(all => { const at = all.findIndex(li => li.classList.contains('bp-rule')); return (at < 0 ? all : all.slice(0, at)).filter(li => li.querySelector('.bp-n.unread')).length; });
  expect(above).toBe(Number(count));
  await clear(page, bell);
  if (!phone()) {
    // It opens under the bell, a layer over Home, which keeps its width: never a panel that pushes the page aside.
    await expect(page.locator('.cpop.side')).toHaveCount(0);
    const [panel, at, main] = [await page.locator('.bellpop').boundingBox(), await bell.boundingBox(), await page.locator('main').boundingBox()];
    expect(panel!.y).toBeGreaterThanOrEqual(at!.y + at!.height);
    expect(panel!.height).toBeLessThanOrEqual(900 * 0.7 + 1);
    expect(main!.x + main!.width).toBeGreaterThan(1200);
  }
  // The call that was due yesterday and is still open is said to be late, not due, with the late mark and its day: the
  // notice reads the task as it is now. Its time is when it came due, which was yesterday.
  const late = page.locator('.bp-n', { hasText: 'Call Dana Reyes about the delivery date' });
  await expect(late).toContainText('Call Dana Reyes about the delivery date is late');
  await expect(late).not.toContainText('is due');
  await expect(late.locator('.late')).toHaveText('Yesterday');
  await expect(late.locator('time')).toHaveText('Yesterday');
  // What a task is about is said under it, so two tasks of one name are never two of the same line.
  await expect(late.locator('.bp-b').first()).toHaveText('Walk-in cooler replacement');
  // What came before today stands under a rule, once; nothing above it is older than today but the late call.
  const rule = page.locator('.bp-rule');
  await expect(rule).toHaveCount(1);
  await expect(rule).toHaveText('Older');
  const order = await page.locator('.bp-list > li').evaluateAll(all => all.map(li => (li.classList.contains('bp-rule') ? 'rule' : li.textContent!.includes('Call Dana Reyes about the delivery date') ? 'late' : 'notice')));
  expect(order[0]).toBe('late');
  expect(order.indexOf('rule')).toBeGreaterThan(order.indexOf('late'));
  // A case is named by what it is about, never by its number alone.
  for (const said of await page.locator('.bp-n .bp-t').allInnerTexts()) expect(said).not.toMatch(/#\d+\s*$/);
  await shot(page, '17-bell', false);
  // The late call where it stands; the panel's head stays where it is as its lines pass under.
  const panel = page.getByRole('dialog', { name: 'Notifications' });
  await late.scrollIntoViewIfNeeded();
  await expect(panel.getByRole('heading')).toBeInViewport();
  await shot(page, '17-bell-late', false);
  await late.evaluate(el => { for (let up = el.parentElement; up; up = up.parentElement) up.scrollTop = 0; });
  await page.getByRole('button', { name: 'Mark all read' }).click();
  await expect(page.locator('.bp-n.unread')).toHaveCount(0);
  await expect(bell.locator('.count')).toHaveCount(0);
  await shot(page, '17-bell-read', false);
  await page.keyboard.press('Escape');
  expect((await page.request.delete(`/api/activities/${noteId}`)).ok()).toBe(true);
});

test('a tap on the bell before its code has come opens it when it comes', async ({ page }) => {
  // A busy machine: the page is not idle for a long while, and the bell waits on idle to load.
  await page.addInitScript(() => { window.requestIdleCallback = () => 0; });
  await page.goto('/');
  await expect(page.getByRole('heading', { level: 1 })).toBeVisible();
  await page.locator('button.bell').click();
  await expect(page.getByRole('dialog', { name: 'Notifications' }).locator('.bp-n:not(.bone)').first()).toBeVisible();
  await page.keyboard.press('Escape');
});

test('notices keep arriving faster than the bell is answered: it still shows them', async ({ page, browser }) => {
  // Each answer takes longer than the next notice takes to come.
  await page.route(/\/api\/notifications(\?|$)/, async r => { await new Promise(done => setTimeout(done, 2000)); await r.continue(); });
  await page.goto('/');
  await expect(page.getByRole('heading', { level: 1 })).toBeVisible();
  const tom = await browser.newContext({ baseURL: test.info().project.use.baseURL });
  await as(tom, 'Tom Lindqvist');
  const filter = encodeURIComponent(JSON.stringify([{ field: 'owner_id', op: '=', value: 2 }]));
  const deal = (await (await tom.request.get(`/api/records/opportunity?scope=all&fields=name&limit=1&filter=${filter}`)).json()).records[0];
  let going = true;
  const made: number[] = [];
  const mentions = (async () => {
    while (going) {
      // What a colleague in a hurry writes, one thought a note: deleted after, they wait in the Recycle Bin as notes do.
      const said = ['Can you check the delivery date?', 'The chef asked about the warranty.', 'They want the install before the holidays.', 'Is the hood in the price?', 'Their GM signs on Fridays.', 'Send me the drawings when you can.'];
      made.push((await (await tom.request.post(`/api/records/opportunity/${deal.id}/activities`, { data: { kind: 'note', body: said[made.length % said.length], mentions: [1] } })).json()).id);
      await new Promise(done => setTimeout(done, 250));
    }
  })();
  try {
    await page.locator('button.bell').click();
    await expect(page.locator('.bp-n:not(.bone)').first()).toBeVisible();
  } finally {
    going = false;
    await mentions;
    for (const id of made) await tom.request.delete(`/api/activities/${id}`);
    await tom.close();
  }
  // Each note deleted took its notice with it: nothing of them is left to count, or to show.
  expect((await page.request.get('/api/notifications').then(r => r.json())).notifications.filter((n: any) => n.kind === 'mentioned' && n.record_id === deal.id)).toEqual([]);
  await expect(page.locator('.bp-n').filter({ hasText: deal.name })).toHaveCount(0, { timeout: 15_000 });
});

test('the bell empty, waiting and failed', async ({ page, context }) => {
  await page.route(/\/api\/notifications(\?|$)/, r => r.fulfill({ json: { notifications: [], unread: 0 } }));
  // Possible duplicates wait for Maya, who may merge them: that is something new, and the panel does not say "Nothing new" under it.
  await page.goto('/');
  await expect(page.getByRole('heading', { level: 1 })).toBeVisible();
  await page.locator('button.bell').click();
  await expect(page.getByRole('link', { name: /possible duplicates? to check/ })).toBeVisible();
  await expect(page.getByText('Nothing new')).toBeHidden();
  await page.keyboard.press('Escape');
  // Priya only reads: no merge waits on her, so she is never asked to make one.
  await as(context, 'Priya Shah');
  await page.reload();
  await expect(page.getByRole('heading', { level: 1 })).toBeVisible();
  await page.locator('button.bell').click();
  await expect(page.getByText('Nothing new')).toBeVisible();
  await expect(page.getByRole('link', { name: /possible duplicates? to check/ })).toHaveCount(0);
  // Small as it is, it keeps off Home's filled button, a link like any other.
  await clear(page, page.locator('button.bell'));
  await shot(page, '17-bell-empty', false);
  // The hero's eyebrow starts as a sentence does, as every hero's does. Priya only reads, so nothing is hers to be
  // due and her hero may have none; an agent's, which always has one, is held to this in desk.spec.
  const eyebrow = page.locator('.h3-hero-t > p:not(.h3-hero-m)');
  if (await eyebrow.count()) await expect(eyebrow.first()).toHaveText(/^[A-Z0-9]/);
  await page.keyboard.press('Escape');
  await page.unroute(/\/api\/notifications(\?|$)/);

  const release = await hold(page, /\/api\/notifications(\?|$)/);
  await page.reload();
  await expect(page.getByRole('heading', { level: 1 })).toBeVisible();
  await page.locator('button.bell').click();
  await expect(page.locator('.bp-list[role=status]')).toBeVisible();
  // Nothing is offered to be marked read before anything has been read.
  await expect(page.getByRole('button', { name: 'Mark all read' })).toHaveCount(0);
  await clear(page, page.locator('button.bell'));
  await shot(page, '17-bell-loading', false);
  await page.keyboard.press('Escape');
  await release();

  await page.route(/\/api\/notifications(\?|$)/, r => r.fulfill({ status: 500, contentType: 'text/plain', body: 'Something went wrong in the CRM. If it keeps happening, tell its Admin.' }));
  await page.reload();
  await expect(page.getByRole('heading', { level: 1 })).toBeVisible();
  await page.locator('button.bell').click();
  await expect(page.getByRole('alert')).toContainText('If it keeps happening, tell its Admin.');
  await clear(page, page.locator('button.bell'));
  await shot(page, '17-bell-failed', false);
  expect(phone() ? await page.locator('.bellpop').evaluate(el => el.getBoundingClientRect().height < innerHeight * 0.8) : true).toBe(true);
});
