import { Page, expect, test } from '@playwright/test';
import { shot } from './kit';

/** A CRM for one person with nothing in it, and base's mailhost standing in for their Gmail, its fourth port at CRM_MAILHOST. */
const at = process.env['CRM_MAIL_AFTER'], host = process.env['CRM_MAILHOST'];
test.skip(!at || !host, 'needs an empty CRM for one person at CRM_MAIL_AFTER, whose Gmail is base/cmd/mailhost, at CRM_MAILHOST');
test.use({ baseURL: at });
test.setTimeout(180_000);

const work = async (page: Page) => { while ((await page.request.post('/api/work', { data: {} }).then(r => r.json())).more); };
const both = async (page: Page, name: string) => {
  for (const width of [1280, 390]) {
    await page.setViewportSize({ width, height: width === 390 ? 844 : 800 });
    expect(await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth), `${name} at ${width}`).toBeLessThanOrEqual(0);
    await shot(page, `${name}-${width}`);
  }
  await page.setViewportSize({ width: 1280, height: 800 });
};
const arrive = (page: Page, from: string, to: string, subject: string) => page.request.get(`${host}/arrive?${new URLSearchParams({ from, to, subject, text: `${subject}, please.` })}`);

test('one person’s mail from the first letter on: a stranger seen before anything is here, a letter begun with no mailbox, business mail alone, an address Gmail doesn’t know, a letter that couldn’t go', async ({ page }) => {
  const { email } = await page.request.get('/_llocal/me').then(r => r.json()), own = 'ada@pine.example';
  const connect = async (password: string) => {
    await page.getByLabel('App password').fill(password);
    await page.getByRole('button', { name: 'Connect', exact: true }).click();
  };

  // A letter begun with no mailbox leads to My mailbox, and back once there is one.
  const lead = await page.request.post('/api/records/lead', { data: { values: { first_name: 'Carol', last_name: 'Reed', company: 'Reed Shelves', email: 'carol@shop.example' } } }).then(r => r.json());
  await page.goto(`/o/lead/${lead.id}`);
  await page.getByRole('button', { name: /^Email/ }).first().click();
  await page.getByPlaceholder('Subject').or(page.getByLabel('Subject')).first().fill('Your shelves');
  await page.locator('[contenteditable]').first().fill('They are ready.');
  await both(page, 'after-no-mailbox');
  await page.getByRole('link', { name: 'Connect my mailbox' }).click();
  await expect(page).toHaveURL(/\/connections$/);
  await page.getByLabel('Email address').fill('sam@kitchen.example');
  await page.getByRole('button', { name: 'Next', exact: true }).click();
  await expect(page.getByLabel('Incoming server')).toBeVisible();
  await expect(page.getByText('It only forwards your mail?', { exact: false })).toBeVisible();
  await both(page, 'after-unknown-host');
  await page.getByRole('button', { name: 'Change', exact: true }).click();
  await page.getByLabel('Email address').fill(email);
  await page.getByRole('button', { name: 'Next', exact: true }).click();
  await connect('my own');
  await expect(page.getByRole('alert')).toContainText('Make an app password there');
  await connect('practice only');
  await expect(page).toHaveURL(new RegExp(`/o/lead/${lead.id}`));
  await expect(page.getByRole('button', { name: 'Unfinished letter' }).first()).toBeVisible();
  await both(page, 'after-unfinished');

  // Only to… asks for the business's address first; one added later is business too.
  await page.goto('/connections');
  await page.getByRole('radio', { name: 'Only to…' }).click();
  await expect(page.getByText('Nothing changes until you add one')).toBeVisible();
  await both(page, 'after-only-to');
  await page.getByLabel('Your business’s address or domain').fill('orders@pine.example');
  await page.keyboard.press('Enter');
  await expect(page.locator('.cp-c', { hasText: 'orders@pine.example' })).toBeVisible();
  await page.getByRole('group', { name: 'Writes as' }).getByRole('button', { name: 'Address', exact: true }).click();
  await page.getByLabel('Email address').fill(own);
  await expect(page.getByRole('link', { name: 'Send mail as, in Gmail' })).toBeVisible();
  await both(page, 'after-own-address');
  await page.getByRole('button', { name: 'Add', exact: true }).click();
  await expect(page.locator('.cp-c', { hasText: /^(\*@)?pine\.example$/ })).toBeVisible();

  // Someone new writes to it: the bell rings, and Home and More lead there.
  await arrive(page, 'Lee Park <lee@park.example>', own, 'A bench for our cafe');
  // Its next look is minutes away: saving what it keeps has it look at once.
  const box = (await page.request.get('/api/connections').then(r => r.json())).connections[0].mailboxes[0];
  await page.request.put(`/api/capture/mailboxes/${box.id}`, { data: { only: box.strangers } });
  await work(page);
  await page.goto('/');
  await page.getByRole('button', { name: /^Notifications/ }).click();
  await expect(page.getByRole('dialog', { name: 'Notifications' })).toContainText('Lee Park wrote to you, from outside');
  await both(page, 'after-stranger');
  await page.keyboard.press('Escape');
  await page.getByRole('button', { name: /^More/ }).first().click();
  await expect(page.getByRole('menuitem', { name: 'From outside' }).or(page.getByRole('link', { name: 'From outside' })).first()).toBeVisible();

  // Gmail doesn't know the address: after one letter it is stopped, and said to be.
  await page.goto(`/o/lead/${lead.id}`);
  await page.getByRole('button', { name: 'Unfinished letter' }).first().click();
  await page.getByLabel('Remind me').selectOption('3');
  await page.getByRole('button', { name: /^Send/ }).first().click();
  await expect(page.getByText('Sent', { exact: true }).or(page.getByText('Sending', { exact: true })).first()).toBeVisible();
  await work(page);
  await page.reload();
  await expect(page.locator('.th-remind')).toContainText('Reminder');
  await both(page, 'after-reminder');
  await page.getByRole('button', { name: 'Take the reminder back' }).click();
  await expect(page.locator('.th-remind')).toHaveCount(0);
  await page.goto('/connections');
  await expect(page.locator('app-writes-as')).toContainText(`Gmail sent it from ${email} instead`);
  await both(page, 'after-replaced');

  // A letter to nobody is told, and is sent again from its thread.
  await page.request.post('/api/mail/send', { data: { record_id: lead.id, to: ['nobody@shop.example'], subject: 'Oak', body: 'To nobody.' } });
  await work(page);
  await page.goto(`/o/lead/${lead.id}`);
  await expect(page.getByRole('button', { name: 'Send again' })).toBeVisible();
  await both(page, 'after-not-sent');

  // The password changes: only it is asked again, and what waited goes.
  await page.request.get(`${host}/password?is=another`);
  await page.request.post('/api/mail/send', { data: { record_id: lead.id, subject: 'Oak', body: 'This one waits.' } });
  await work(page);
  await page.reload();
  await expect(page.getByText('It goes once its mailbox is connected again.')).toBeVisible();
  await page.goto('/connections');
  await page.getByRole('button', { name: 'Connect again' }).click();
  await both(page, 'after-connect-again');
  await connect('another');
  await expect(page.locator('app-mailbox')).toContainText('Working');
  await work(page);
  await page.goto(`/o/lead/${lead.id}`);
  await expect(page.getByText('It goes once its mailbox is connected again.')).toHaveCount(0);
  await page.request.get(`${host}/password?is=${encodeURIComponent('practice only')}`);
});

test('a stranger’s mail is on Home before any record is here', async ({ page }) => {
  test.skip(!process.env['CRM_MAIL_FIRST'], 'needs an empty CRM with that mailbox connected, at CRM_MAIL_FIRST');
  await page.goto(process.env['CRM_MAIL_FIRST']!);
  await expect(page.locator('#h-first')).toBeVisible();
  await expect(page.locator('.h3-out')).toContainText('From outside');
  await both(page, 'after-first-stranger');
});
