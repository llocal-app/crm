import { expect, test } from '@playwright/test';
import { shot } from './kit';

test.skip(!process.env['CRM_EMPTY'], 'needs a CRM with nothing in it and one person, at CRM_EMPTY');
test.use({ baseURL: process.env['CRM_EMPTY'] });

test('one person, a CRM with nothing in it: the first run, a list with nothing yet, sample data in and out', async ({ page }) => {
  await page.goto('/o/lead');
  await expect(page.locator('app-state', { hasText: 'No leads yet' })).toBeVisible();
  await expect(page.getByRole('main').getByRole('button', { name: 'New lead' })).toHaveClass(/primary/);
  await page.goto('/setup/connections');
  await expect(page.getByRole('region', { name: 'Google', exact: true })).toBeVisible();
  await expect(page.getByRole('alert')).toHaveCount(0);

  await page.goto('/');
  await expect(page.getByRole('link', { name: 'Bring your agent' })).toHaveClass(/primary/);
  await page.getByRole('button', { name: 'Try with sample data' }).click();
  const bar = page.locator('.sample-in');
  await expect(bar).toContainText('Sample data is in');
  await expect(page.locator('#h-hero')).toHaveText('Call Dana Reyes about the delivery date');

  // Nothing about owners, people or access is drawn for one person.
  await page.goto('/o/opportunity?as=list');
  await expect(page.getByRole('link', { name: 'All', exact: true })).toBeVisible();
  await expect(page.getByRole('link', { name: 'Mine', exact: true })).toHaveCount(0);
  await expect(page.locator('.dt thead')).not.toContainText('Owner');
  await page.locator('.dt tbody tr').first().getByRole('checkbox').check();
  await expect(page.getByRole('toolbar').getByRole('button', { name: 'Owner' })).toHaveCount(0);
  await page.getByRole('button', { name: 'Clear the selection' }).click();
  await page.locator('.dt a.name').first().click();
  await page.getByRole('button', { name: /^More:/ }).click();
  await expect(page.getByRole('menuitem', { name: 'Clone' })).toBeVisible();
  await expect(page.getByRole('menuitem', { name: 'Change owner' })).toHaveCount(0);
  await page.keyboard.press('Escape');

  await page.goto('/setup/import');
  await page.locator('.mv-sample').getByRole('button', { name: 'Remove sample data' }).click();
  await expect(bar).toHaveCount(0);
  await expect(page.locator('.mv-runs')).toContainText('75 records removed');
  await page.goto('/');
  await expect(page.getByRole('button', { name: 'Try with sample data' })).toBeVisible();
});

test('one Gmail that writes as an address of one’s own too: a lead rings and a relative doesn’t, only business is kept, an answer leaves from where it was written to', async ({ page }) => {
  const own = 'ada@pine.example', { email } = await page.request.get('/_llocal/me').then(r => r.json());
  const post = async (path: string, data: object) => {
    const r = await page.request.post(path, { data });
    expect(r.ok(), await r.text()).toBe(true);
    return r;
  };
  const fits = async () => expect(await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)).toBeLessThanOrEqual(0);
  await post('/api/connections/practice', { others: [own] });
  await post('/api/records/lead', { values: { first_name: 'Carol', last_name: 'Reed', company: 'Reed Shelves', email: 'carol@shop.example' } });
  for (const [to, from, name, subject, text] of [
    [own, 'carol@shop.example', 'Carol Reed', 'Shelves for the back room', 'Hi Ada,\n\nCould you come and measure on Thursday?\n\nCarol'],
    [own, 'lee@park.example', 'Lee Park', 'A bench', 'Do you make benches too?'],
    [email, 'mum@home.example', 'Mum', 'Sunday', 'Lunch at one. Bring cake.'],
  ]) await post('/api/practice/mail', { to, from, name, subject, text });
  while ((await post('/api/work', {}).then(r => r.json())).more);

  // Of strangers' mail, only what is business stays.
  await page.goto('/unfiled');
  await expect(page.getByRole('main')).toContainText('Mum');
  await page.goto('/connections');
  const box = page.getByRole('region', { name: email });
  await expect(box.getByRole('group', { name: 'Writes as' })).toContainText(own);
  await box.getByRole('radio', { name: 'Only to…' }).click();
  await expect(box.getByRole('group', { name: 'Only to…' })).toContainText('pine.example');
  await page.getByRole('button', { name: 'Dismiss' }).click();
  await shot(page, 'my-mailbox');
  await page.goto('/unfiled');
  await expect(page.getByRole('main')).toContainText('Lee Park');
  await expect(page.getByRole('main')).not.toContainText('Mum');

  await page.getByRole('button', { name: 'Notifications, 1 unread' }).click();
  await expect(page.getByRole('button', { name: /^Carol Reed wrote to you/ })).toBeVisible();
  await shot(page, 'bell');
  await page.getByRole('button', { name: /^Carol Reed wrote to you/ }).click();
  await page.getByRole('button', { name: 'Reply to Carol', exact: true }).click();
  const reply = page.getByRole('form', { name: 'Reply' });
  await expect(reply.getByLabel('From')).toHaveValue(own);
  await reply.getByRole('textbox', { name: 'Message' }).pressSequentially('Hi Carol, Thursday at ten?');
  await reply.getByLabel('Remind me').selectOption('3');
  await shot(page, 'composer');

  await page.setViewportSize({ width: 390, height: 844 });
  await reply.evaluate(e => e.scrollIntoView({ block: 'center' }));
  await fits();
  await shot(page, 'composer-phone', false);
  await reply.getByRole('button', { name: /^Send(?! later)/ }).click();
  await expect(reply).toHaveCount(0);
  await expect(page.locator('app-thread')).toContainText('Thursday at ten?');
  await page.goto('/connections');
  await expect(box.getByRole('group', { name: 'Writes as' })).toBeVisible();
  await fits();
  await shot(page, 'my-mailbox-phone', false);
  // One person with a gmail.com address is offered the app that asks for them alone, and signs in at Google once.
  await page.setViewportSize({ width: 1280, height: 900 });
  await page.goto('/setup/connections?guide=google');
  const guide = page.getByRole('region', { name: 'Set up Google' });
  await expect(guide.getByRole('radio', { name: 'Me alone, on gmail.com' })).toBeChecked();
  await expect(guide.getByRole('button', { name: 'Test', exact: true })).toHaveCount(0);
});
