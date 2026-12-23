import { expect, test } from '@playwright/test';
import { shot } from './kit';

/** A CRM with one person and nothing in it, and base's mailhost standing in for their Gmail. */
const at = process.env['CRM_PASSWORD_MAIL'];
test.skip(!at, 'needs a CRM for one person whose Gmail is base/cmd/mailhost, at CRM_PASSWORD_MAIL');
test.use({ baseURL: at });

test('a mailbox by its address and a password: refused, connected, read, written from, and another address with a server of its own', async ({ page }) => {
  const { email } = await page.request.get('/_llocal/me').then(r => r.json());
  const work = async () => { while ((await page.request.post('/api/work', { data: {} }).then(r => r.json())).more); };
  const fits = async (name: string) => {
    for (const width of [1280, 390]) {
      await page.setViewportSize({ width, height: width === 390 ? 844 : 800 });
      expect(await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)).toBeLessThanOrEqual(0);
      await shot(page, `${name}-${width}`);
    }
    await page.setViewportSize({ width: 1280, height: 800 });
  };
  await page.request.post('/api/records/lead', { data: { values: { first_name: 'Carol', last_name: 'Reed', company: 'Reed Shelves', email: 'carol@shop.example' } } });

  await page.goto('/connections');
  await fits('password-address');
  await page.getByLabel('Email address').fill('someone@routed.example');
  await page.getByRole('button', { name: 'Next', exact: true }).click();
  await expect(page.getByLabel('Incoming server')).toBeVisible();
  await page.getByRole('button', { name: 'Change', exact: true }).click();
  await page.getByLabel('Email address').fill(email);
  await page.getByRole('button', { name: 'Next', exact: true }).click();
  await expect(page.getByText('This password opens the whole mailbox.')).toBeVisible();
  await expect(page.getByRole('link', { name: 'Google’s Personal type opens less.' })).toHaveAttribute('href', '/setup/connections?guide=google');
  await fits('password-gmail');
  await page.getByLabel('App password').fill('not this one');
  await page.getByRole('button', { name: 'Connect', exact: true }).click();
  await expect(page.getByRole('alert')).toContainText('Make an app password there');
  await fits('password-refused');
  await page.getByLabel('App password').fill('practice only');
  await page.getByLabel('App password').blur();
  await expect(page.getByLabel('App password')).toHaveValue(/^•+$/);
  await page.getByRole('button', { name: 'Connect', exact: true }).click();
  await expect(page.locator('app-mailbox')).toContainText('Working');
  await work();
  await fits('password-connected');

  await page.getByRole('button', { name: 'Address', exact: true }).first().click();
  await page.getByLabel('Email address').fill('ada@pine.example');
  await page.getByText('It sends through a server of its own').click();
  await fits('password-own-server');
  await page.getByRole('button', { name: 'Cancel' }).click();

  await page.goto('/o/lead');
  await page.locator('.dt a.name', { hasText: 'Reed' }).click();
  await page.locator('.th-subj', { hasText: 'measurements' }).first().click();
  await expect(page.getByRole('link', { name: /plan\.txt/ }).first()).toHaveAttribute('href', /^https:\/\/mail\.google\.com\//);
  await fits('password-thread');

  await page.goto('/setup/connections');
  await page.getByRole('switch', { name: 'Mailboxes by password' }).click();
  await expect(page.getByRole('dialog')).toContainText(`${email} stops and its password is deleted`);
  await fits('password-off');
  await page.getByRole('button', { name: 'Stop them' }).click();
  await expect(page.getByRole('switch', { name: 'Mailboxes by password' })).not.toBeChecked();
});
