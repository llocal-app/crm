import { Page, expect, test } from '@playwright/test';
import { clear, phone, shot, unique } from './kit';

// Several sets of business hours: a second set made in another time zone, given to a team, a
// holiday kept by one set only, a response time that counts the case's own, and a case of that
// team saying which hours it counts and in which zone. What a test makes it takes away again.

/** Nothing the page asked of the CRM failed, and nothing scrolls sideways. */
function watch(page: Page) {
  const failed: string[] = [];
  page.on('response', r => { if (r.status() >= 400 && /\/api\//.test(r.url())) failed.push(`${r.status()} ${r.url()}`); });
  return async () => {
    expect(failed, 'no request failed').toEqual([]);
    expect(await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth), 'nothing scrolls sideways').toBeLessThanOrEqual(0);
  };
}

test('Setup home shows each set of hours by name and zone, and Company leads to them all', async ({ page }) => {
  const clean = watch(page);
  await page.goto('/setup');
  const tile = page.locator('.su-t', { has: page.getByRole('link', { name: 'Business hours' }) });
  await expect(tile).toContainText('Company');
  await expect(tile).toContainText('Default · Mountain Time');
  await tile.scrollIntoViewIfNeeded();
  await shot(page, 'hours-setup-tile', false);
  await page.goto('/setup/company');
  const hours = page.getByRole('region', { name: 'Hours' });
  await hours.getByRole('link', { name: 'Every set of hours' }).scrollIntoViewIfNeeded();
  await shot(page, 'hours-company', false);
  await hours.getByRole('link', { name: 'Every set of hours' }).click();
  await expect(page.getByRole('heading', { name: 'Business hours' })).toBeVisible();
  await clean();
});


test('a second set of hours in another zone, given to a team, and a case of that team naming the hours it counts', async ({ page }) => {
  test.setTimeout(90_000);
  const clean = watch(page);
  const name = unique('Europe');
  const teams = (await page.request.get('/api/records/team?fields=name').then(r => r.json())).records as { id: number; name: string }[];
  const tier2 = teams.find(g => g.name === 'Tier 2')!;
  const holidays = new Set((await page.request.get('/api/setup/holidays').then(r => r.json())).map((h: { id: number }) => h.id));
  let made: number | undefined, kase: number | undefined;
  try {
    await page.goto('/setup/hours');
    const company = page.getByRole('region', { name: 'Company' });
    await expect(company.locator('.hs-def')).toHaveText('Default');
    await expect(company).toContainText('and every team with none of its own');
    await expect(page.locator('.btn.primary:visible')).toHaveText('New hours');
    // Today's mark on the year of holidays is a whole triangle, clear of the strip's rounded corner.
    const strip = (await page.locator('.yr').boundingBox())!, today = (await page.locator('.yr b').boundingBox())!;
    expect(today.x).toBeGreaterThanOrEqual(strip.x + 6);
    await shot(page, 'hours-one');

    // A second set, its week the default's to start with, in Berlin's time.
    await page.getByRole('button', { name: 'New hours' }).click();
    // The new card is there before anything is typed: typed sooner, it would land in the default's.
    await expect(page.locator('section.hs')).toHaveCount(2);
    const fresh = page.locator('section.hs').nth(1);
    await fresh.getByRole('textbox', { name: 'Name' }).fill(name);
    await fresh.getByRole('combobox', { name: `Time zone of ${name}` }).selectOption('Europe/Berlin');
    await expect(fresh).toContainText(/there now/);
    await expect(fresh.getByRole('slider', { name: 'Monday opens' })).toHaveAttribute('aria-valuetext', '9 AM');
    await expect(page.locator('.btn.primary:visible')).toHaveText('Save');
    await page.getByRole('button', { name: 'Save', exact: true }).click();
    await expect(page.getByText('Not saved')).toHaveCount(0);
    made = (await page.request.get('/api/setup/hours').then(r => r.json())).find((s: { name: string }) => s.name === name).id;
    const europe = page.getByRole('region', { name });
    await expect(europe.getByRole('button', { name: 'Make default' })).toBeVisible();
    await expect(europe).toContainText('No open case counts in them');

    // Given to Tier 2: a case Tier 2 is handed from now on counts in it.
    await europe.getByRole('combobox', { name: `Give a team ${name}` }).selectOption({ label: 'Tier 2' });
    await expect(europe.locator('.hs-team')).toHaveText(/Tier 2$/);
    await expect(company.locator('.hs-team', { hasText: 'Tier 2' })).toHaveCount(0);

    // A holiday typed once, kept by the new set only: a press on the default's chip leaves it out.
    const year = new Date().getFullYear() + 1;
    const days = page.getByRole('region', { name: 'Holidays' });
    await days.getByRole('textbox', { name: 'Holiday' }).fill('Day of German Unity');
    await days.getByLabel('Its day', { exact: true }).fill(`${year}-10-03`);
    await days.getByRole('button', { name: 'Add' }).click();
    const unity = days.getByRole('listitem').filter({ hasText: 'Day of German Unity' });
    await expect(unity.getByRole('button', { name: name })).toHaveAttribute('aria-pressed', 'true');
    await unity.getByRole('button', { name: 'Company' }).click();
    await expect(unity.getByRole('button', { name: 'Company' })).toHaveAttribute('aria-pressed', 'false');
    // Its day and last day are whole at every width, side by side on a phone.
    for (const day of await days.locator('input[type=date]').all()) expect(await day.evaluate(i => i.scrollWidth <= i.clientWidth + 1)).toBe(true);
    const [d1, d2] = await Promise.all(['Its day', 'Its last day, if more than one'].map(n => days.getByLabel(n, { exact: true }).boundingBox()));
    expect(Math.abs(d1!.y - d2!.y)).toBeLessThan(2);
    const kept = (await page.request.get('/api/setup/holidays').then(r => r.json())).find((h: { name: string }) => h.name === 'Day of German Unity');
    expect(kept.business_hours_ids).toEqual([made]);
    // On a phone the set's foot, with its team, is what is photographed.
    await europe.locator(phone() ? '.hs-uses' : '.sl-h').first().evaluate((e, block) => e.scrollIntoView({ block }), phone() ? 'center' : 'start');
    await shot(page, 'hours-two');

    // Response times say which hours a promise counts: each case's own, or a set by name.
    await page.goto('/setup/promises');
    const standard = page.getByRole('region', { name: 'Standard' });
    await expect(standard.getByRole('combobox', { name: 'Which business hours' })).toHaveValue('');
    await expect(page.getByRole('link', { name: /Holidays/ })).toHaveAttribute('href', '/setup/hours');
    await shot(page, 'hours-promises');

    // A case with Tier 2 counts Europe's hours, and its promises say so, in Berlin's zone.
    kase = (await page.request.post('/api/records/case', { data: { values: { subject: 'Oven door won’t close', owner_team_id: tier2.id, owner_id: null } } }).then(r => r.json())).id;
    await page.goto(`/o/case/${kase}`);
    const opener = page.getByRole('button', { name: /^Its promises, set by / });
    await opener.click();
    const rule = page.locator('.cpop.cs-rule');
    const hours = rule.getByRole('combobox', { name: 'Business hours' });
    await expect(hours.locator('option:checked')).toHaveText(name);
    await expect(rule).toContainText('Central European Time');
    await expect(rule).toContainText('Times here are Mountain Time');
    await clear(page, opener);
    await shot(page, 'hours-case', false);
    // Chosen by hand on the case: its promises are worked out in the company's hours at once.
    await hours.selectOption({ label: 'Company' });
    await expect(rule).toContainText('Mountain Time');
    await expect(rule).not.toContainText('Times here are');
    await expect(hours.locator('option:checked')).toHaveText('Company');
    await shot(page, 'hours-case-chosen', false);
  } finally {
    // Off the case first: a page still open on it would ask for it once it is gone.
    await page.goto('about:blank');
    if (kase) await page.request.delete(`/api/records/case/${kase}`);
    for (const h of await page.request.get('/api/setup/holidays').then(r => r.json())) if (!holidays.has(h.id)) await page.request.delete(`/api/setup/holidays/${h.id}`);
    if (made) await page.request.delete(`/api/setup/hours/${made}`);
  }
  await clean();
});

test('the default stays; removing other hours says first where their cases go', async ({ page }) => {
  const clean = watch(page);
  const name = unique('Night desk');
  const made = (await page.request.post('/api/setup/hours', { data: { name, time_zone: 'Asia/Singapore', week: [1, 2, 3, 4, 5].map(weekday => ({ weekday, from_minute: 480, to_minute: 960 })) } }).then(r => r.json())).id;
  try {
    await page.goto('/setup/hours');
    // The default has no Remove: another must be the default first.
    await expect(page.getByRole('region', { name: 'Company' }).getByRole('button', { name: /^Remove/ })).toHaveCount(0);
    const night = page.getByRole('region', { name });
    await night.getByRole('button', { name: `Remove ${name}` }).click();
    const dialog = page.getByRole('dialog');
    await expect(dialog).toContainText(`Remove ${name}?`);
    await expect(dialog).toContainText('No open case counts in them. A team that used them takes Company, the default.');
    await shot(page, 'hours-remove', false);
    await dialog.getByRole('button', { name: 'Remove', exact: true }).click();
    await expect(night).toHaveCount(0);
  } finally {
    await page.request.delete(`/api/setup/hours/${made}`);
  }
  await clean();
});
