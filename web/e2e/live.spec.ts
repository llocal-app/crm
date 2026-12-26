import { Page, expect, test } from '@playwright/test';
import { unique } from './kit';

test.skip(!process.env['CRM_EMPTY'], 'needs a CRM with nothing in it and one person, at CRM_EMPTY');
test.use({ baseURL: process.env['CRM_EMPTY'] });

const asked = (page: Page) => { const all: string[] = []; page.on('request', r => all.push(`${r.method()} ${new URL(r.url()).pathname}`)); return all; };

test('an open record asks for nothing while nothing happens, and hears at once what does', async ({ page }) => {
  await page.clock.install();
  const made = await page.request.post('/api/records/account', { data: { values: { name: unique('Tern') } } }), { id } = await made.json();
  await page.goto(`/o/account/${id}`);
  await expect(page.getByRole('heading', { level: 1 })).toContainText('Tern');
  while ((await (await page.request.post('/api/work', { data: {} })).json()).more);
  await page.waitForLoadState('networkidle');
  await page.clock.runFor(5_000);
  await page.waitForLoadState('networkidle');
  const requests = asked(page);
  // Leads are scored again each hour: that is work, and it is asked for then.
  await page.clock.runFor('45:00');
  expect(requests).toEqual([]);

  const other = await page.context().newPage(), name = unique('Gull');
  await other.request.patch(`/api/records/account/${id}`, { data: { values: { name } } });
  await expect(page.getByRole('heading', { level: 1 })).toContainText(name);
});
