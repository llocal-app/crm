import { Page, expect, test } from '@playwright/test';
import { phone, shot } from './kit';

// Setup for support: promises drawn on a week, the way to the holidays, and where mail stands. What a test
// changes it puts back, so the demo's promises are as the seed made them.

/** Nothing the page asked of the CRM failed, and nothing scrolls sideways. */
function watch(page: Page) {
  const failed: string[] = [];
  page.on('response', r => { if (r.status() >= 400 && /\/api\//.test(r.url())) failed.push(`${r.status()} ${r.url()}`); });
  return async () => {
    expect(failed, 'no request failed').toEqual([]);
    expect(await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth), 'nothing scrolls sideways').toBeLessThanOrEqual(0);
  };
}

test('response times are drawn as what they mean: a week, a case arriving, and each clock running and waiting', async ({ page }) => {
  const clean = watch(page);
  await page.goto('/setup/promises');
  const policies = await page.request.get('/api/setup/sla').then(r => r.json());
  const days = new Set((await page.request.get('/api/setup/holidays').then(r => r.json())).map((h: { id: number }) => h.id));
  try {
    const standard = page.getByRole('region', { name: 'Standard' });
    // A case arriving Friday at 4 PM, with two hours promised in business hours, is answered by Monday at 10.
    await expect(standard.getByRole('slider', { name: 'When the case arrives' })).toHaveAttribute('aria-valuetext', 'Fri 4 PM');
    await expect(standard.getByRole('img', { name: 'First reply by Mon 10 AM' })).toBeVisible();
    await expect(standard.getByRole('img', { name: 'Solved by Mon 4 PM' })).toBeVisible();
    // The clock is solid where it runs (Friday's last hour, Monday morning) and a thread across the weekend.
    await expect(standard.getByRole('img', { name: 'First reply by Mon 10 AM' }).locator('.runs')).toHaveCount(2);
    await expect(page.locator('.btn.primary:visible')).toHaveText('New promise');
    // The picture is the stretch the clocks run in: the arrival near its left, the last ring near its right.
    const track = (await standard.locator('.sl-rows').boundingBox())!, arrival = (await standard.locator('.sl-at').boundingBox())!, end = (await standard.locator('.sl-bar .ends').last().boundingBox())!;
    expect(arrival.x - track.x).toBeLessThan(track.width * 0.25);
    expect(end.x - track.x).toBeGreaterThan(track.width * 0.75);
    // When the clocks run is one choice of two, beside the promise's own On; the legend names only what is drawn.
    const urgent = page.getByRole('region', { name: 'Urgent' });
    await expect(urgent.getByRole('radiogroup', { name: 'When its clocks run' }).getByRole('radio', { name: '24/7' })).toBeChecked();
    await expect(standard.getByRole('radiogroup', { name: 'When its clocks run' }).getByRole('radio', { name: 'Business hours' })).toBeChecked();
    // Three promises, each with its own On: urgent round the clock, what can wait within a working week, and the rest.
    await expect(page.getByRole('switch')).toHaveCount(3);
    await expect(page.getByRole('region', { name: 'No rush' }).getByRole('radiogroup', { name: 'When its clocks run' }).getByRole('radio', { name: 'Business hours' })).toBeChecked();
    await expect(urgent.locator('.sl-foot')).not.toContainText('it waits');
    await expect(standard.locator('.sl-foot')).toContainText('it waits');
    await shot(page, '23-service-setup');

    // The arrival is moved with the keys, and every clock follows: Wednesday at 4 PM needs no weekend.
    const at = standard.getByRole('slider', { name: 'When the case arrives' });
    await at.focus();
    await page.keyboard.press('ArrowDown');
    await page.keyboard.press('ArrowDown');
    await expect(at).toHaveAttribute('aria-valuetext', 'Wed 4 PM');
    await expect(standard.getByRole('img', { name: 'First reply by Thu 10 AM' })).toBeVisible();
    await page.keyboard.press('PageUp');
    await page.keyboard.press('PageUp');

    // A length typed the way lengths are written changes the picture at once, and waits for Save.
    const first = standard.getByRole('textbox', { name: 'First reply within' });
    await first.fill('4h');
    await first.press('Tab');
    await expect(standard.getByRole('img', { name: 'First reply by Mon 12 PM' })).toBeVisible();
    await expect(page.getByText('Not saved')).toBeVisible();
    // What changed says what it was, where it stands: 2h, struck, beside the 4h typed.
    await expect(standard.locator('.sl-l', { hasText: 'First reply within' }).locator('.was')).toHaveText('2h');
    await expect(standard.locator('.was')).toHaveCount(1);
    await expect(page.locator('.btn.primary:visible')).toHaveText('Save');
    await page.getByText('Not saved').scrollIntoViewIfNeeded();
    await page.evaluate(() => (document.activeElement as HTMLElement | null)?.blur());
    // A phone shows the changed length or the bar that saves it, not both: the photograph is of the length.
    if (phone()) await standard.locator('.sl-l', { hasText: 'First reply within' }).evaluate(e => e.scrollIntoView({ block: 'center' }));
    await shot(page, '23-service-setup-changed', false);
    await page.getByRole('button', { name: 'Save', exact: true }).click();
    await expect(page.getByText('Not saved')).toHaveCount(0);
    expect((await page.request.get('/api/setup/sla').then(r => r.json())).find((p: any) => p.name === 'Standard').first_reply_minutes).toBe(240);
    // Put back as it was.
    await first.fill('2h');
    await first.press('Tab');
    await page.getByRole('button', { name: 'Save', exact: true }).click();
    await expect(page.getByText('Not saved')).toHaveCount(0);
    expect((await page.request.get('/api/setup/sla').then(r => r.json())).find((p: any) => p.name === 'Standard').first_reply_minutes).toBe(120);
    // What is no length is not taken.
    await first.fill('soon');
    await first.press('Tab');
    await expect(first).toHaveValue('2h');
    await expect(page.getByText('Not saved')).toHaveCount(0);

    // The holidays are kept with the business hours, a line away, with how many there are.
    const holidays = page.getByRole('link', { name: /Holidays/ });
    await expect(holidays).toContainText('2 holidays');
    await holidays.click();
    await expect(page).toHaveURL(/\/setup\/hours$/);
    await expect(page.getByRole('region', { name: 'Holidays' }).getByRole('listitem').filter({ hasText: 'Christmas Day' })).toBeVisible();
  } finally {
    // The promises and holidays as they were, whatever failed above.
    for (const p of policies) await page.request.patch(`/api/setup/sla/${p.id}`, { data: p });
    for (const h of await page.request.get('/api/setup/holidays').then(r => r.json())) if (!days.has(h.id)) await page.request.delete(`/api/setup/holidays/${h.id}`);
  }
  await clean();
});

test('support mail says where mail stands: joined, to be connected again, or switched off', async ({ page }) => {
  const clean = watch(page);
  // A real mailbox made up beside the demo's practice one, as the CRM lists it.
  const real = { system: 'google', state: 'connected', is_active: true };
  await page.route('**/api/setup/mailboxes', async route => {
    const list = await route.fetch().then(r => r.json());
    await route.fulfill({ json: [{ ...list[0], id: 9001, address: 'help@alderwoodkitchen.example', give_out: null, ...real }, ...list] });
  });
  await page.goto('/setup/mail');
  const main = page.locator('main');
  await expect(page.getByRole('heading', { name: 'A mailbox is connected', exact: true })).toBeVisible();
  await expect(page.getByRole('img', { name: 'A reply is kept on the case, shown on the customer’s page and mailed to them' })).toBeVisible();
  await expect(main).not.toContainText('No mailbox');
  await expect(main).not.toContainText('not yet');
  await expect(page.locator('.sm-node.dead')).toHaveCount(0);
  await expect(page.locator('.btn.primary:visible')).toHaveCount(0);
  await shot(page, '23-service-setup-mail-on');
  await page.goto('/setup');
  const tile = page.locator('section', { has: page.getByRole('heading', { name: 'Support mail' }) });
  await expect(tile).toContainText('A mailbox is connected');
  // Its sign-in ended, as a gmail.com address's does after 7 days.
  real.state = 'reconnect';
  await page.reload();
  await expect(tile).toContainText('A mailbox must be connected again');
  await page.goto('/setup/mail');
  await expect(page.getByRole('heading', { name: 'A mailbox must be connected again' })).toBeVisible();
  await expect(page.getByRole('link', { name: 'Connect a mailbox' })).toHaveAttribute('href', '/connections');
  await shot(page, '23-service-setup-mail-again');
  Object.assign(real, { state: 'connected', is_active: false });
  await page.reload();
  await expect(page.getByRole('heading', { name: 'The mailbox is switched off' })).toBeVisible();
  await clean();
});

test('support mail says plainly that no mailbox is connected, and what happens to a reply until one is', async ({ page }) => {
  const clean = watch(page);
  await page.goto('/setup/mail');
  await expect(page.getByRole('heading', { name: 'No mailbox is connected yet' })).toBeVisible();
  await expect(page.getByRole('img', { name: /kept on the case and shown on the customer’s page; it is not mailed/ })).toBeVisible();
  // The demo's address is a practice one, and says so in the words its replies use; the team its cases go to is set here. No roadmap words.
  await expect(page.locator('main')).not.toContainText('Connections is built');
  const address = page.getByRole('region', { name: 'Addresses' }).getByRole('listitem');
  await expect(address).toContainText('support@alderwoodkitchen.example');
  await expect(address).toContainText('Practice mailbox');
  await expect(address.getByRole('button', { name: /^A practice mailbox: its mail stays inside this CRM/ })).toBeVisible();
  await expect(address.getByRole('combobox')).toHaveValue(/\d+/);
  // The page about mail is where mail is connected: its one filled button, as Setup Home's banner offers it.
  await expect(page.locator('.btn.primary:visible')).toHaveCount(1);
  await expect(page.getByRole('link', { name: 'Connect a mailbox' })).toHaveAttribute('href', '/connections');
  // By mail is drawn dashed with "not yet", never struck as if it had been removed.
  expect(await page.locator('.sm-node.dead b').evaluate(b => getComputedStyle(b).textDecorationLine)).toBe('none');
  await shot(page, '23-service-setup-mail');
  // With a team, an address can give its cases out at once: off until it is turned on, then in turn or to whoever has fewest open.
  const give = address.getByRole('switch', { name: /^Give out support@alderwoodkitchen\.example’s cases automatically$/ });
  await expect(give).not.toBeChecked();
  await expect(address.getByRole('radiogroup')).toHaveCount(0);
  const mailboxes = async () => (await page.request.get('/api/setup/mailboxes').then(r => r.json()))[0].give_out;
  try {
    await give.check();
    await expect(address.getByRole('radio', { name: 'In turn' })).toHaveAttribute('aria-checked', 'true');
    expect(await mailboxes()).toBe('turn');
    await address.getByRole('radio', { name: 'Fewest open' }).click();
    await expect(address.getByRole('radio', { name: 'Fewest open' })).toHaveAttribute('aria-checked', 'true');
    expect(await mailboxes()).toBe('fewest');
    await expect(page.locator('.btn.primary:visible')).toHaveCount(1);
    await shot(page, 'teams-mail-give');
    await give.uncheck();
    await expect(address.getByRole('radiogroup')).toHaveCount(0);
    expect(await mailboxes()).toBeNull();
  } finally {
    const [box] = await page.request.get('/api/setup/mailboxes').then(r => r.json());
    await page.request.patch(`/api/setup/mailboxes/${box.id}`, { data: { team_id: box.team_id, give_out: '' } });
  }
  await page.getByRole('link', { name: /Held mail/ }).click();
  await expect(page.getByRole('list', { name: 'Held mail' })).toBeVisible();
  await clean();

  // Setup's home has a tile for each, and its More names them.
  await page.goto('/setup');
  await expect(page.getByRole('link', { name: 'Response times' }).first()).toBeVisible();
  await expect(page.getByRole('link', { name: 'Support mail' }).first()).toBeVisible();
  // Red only for what failed: a mailbox not joined yet is grey, duplicates that wait for a person amber.
  const needs = page.getByRole('list', { name: 'Needs you' });
  await expect(needs.locator('li.off')).toContainText('Support has no real mailbox');
  await expect(needs.locator('li.ask')).toContainText('possible duplicates wait');
  await expect(needs.locator('li.bad')).toHaveCount(0);
  await page.getByRole('link', { name: 'Response times' }).first().scrollIntoViewIfNeeded();
  await shot(page, '23-service-setup-home', false);
  if (!phone()) {
    await page.getByRole('combobox', { name: /Search everything/ }).click();
    await page.getByRole('combobox', { name: /Search everything/ }).pressSequentially('SLA');
    await expect(page.getByRole('option', { name: /^Response times/ })).toBeVisible();
    await page.keyboard.press('Escape');
  }
});
