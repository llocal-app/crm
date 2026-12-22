import { expect, test } from '@playwright/test';
import type { Page } from '@playwright/test';
import { shot as photo } from './kit';
const sideways = (page: Page) => page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
async function shot(page: Page, name: string) {
  await page.evaluate(() => scrollTo(0, 0));
  await photo(page, name);
}

test.beforeEach(async ({ context }) => {
  await context.grantPermissions(['clipboard-read', 'clipboard-write']).catch(() => undefined);
});

/** A tool of the CRM's, called as the test person's agent through the CRM's door: what it answered. */
async function tool(page: Page, name: string, args: Record<string, unknown>) {
  const res = await page.request.post('/_mcp', { data: { jsonrpc: '2.0', id: 1, method: 'tools/call', params: { name, arguments: args } } });
  const got = await res.json();
  expect(got.result.isError, got.result.content[0].text).toBeFalsy();
  return JSON.parse(got.result.content[0].text);
}

test('a run’s page fills in as the agent works: what it filled from where, what waits for the person, what it skipped; Undo and a choice there', async ({ page }) => {
  const gaps = await tool(page, 'find_company_gaps', { object: 'account', limit: 4 });
  const [first, second, third] = gaps.records as { id: number; name: string }[];
  const industries: string[] = gaps.fields.find((f: { name: string }) => f.name === 'industry').values;
  const filled = await tool(page, 'fill_company_data', { object: 'account', id: first.id, asked: 'Fill in our accounts in Colorado', planned: 3,
    values: { website: 'https://brightline.example', employees: 140, description: 'Runs four kitchens and a bakery.' }, sources: ['https://brightline.example/about', 'https://brightline.example/locations'] });
  // The run's page, as the agent opens it.
  expect(filled.run_url).toMatch(/\/company-data\/\d+$/);
  await page.goto(new URL(filled.run_url).pathname);
  const hero = page.locator('.cd-hero');
  await expect(hero.getByRole('heading', { level: 1 })).toHaveText('Fill in our accounts in Colorado');
  await expect(hero).toContainText('Working');
  await expect(hero).toContainText('1 of 3 looked at');
  const done = page.getByRole('region', { name: 'Filled' });
  const line = done.getByRole('article', { name: first.name });
  await expect(line).toContainText('Runs four kitchens and a bakery.');
  await expect(line.getByRole('link', { name: /brightline\.example\/about/ })).toHaveAttribute('href', 'https://brightline.example/about');

  // Live: a company the agent is unsure of, and one it skipped, arrive without a reload.
  await tool(page, 'fill_company_data', { object: 'account', id: second.id, run: filled.run, skipped: 'Two companies by that name in Colorado', matches: [
    { name: `${second.name} Inc.`, values: { website: 'https://first-match.example', industry: industries[0] }, sources: ['https://first-match.example'] },
    { name: `${second.name} Group`, values: { website: 'https://second-match.example' }, sources: ['https://second-match.example/about'] }] });
  await tool(page, 'fill_company_data', { object: 'account', id: third.id, run: filled.run, skipped: 'Nothing published about it' });
  const waits = page.getByRole('region', { name: 'To choose' });
  await expect(waits.getByRole('article', { name: second.name })).toContainText('Two companies by that name in Colorado');
  await expect(page.getByRole('region', { name: 'Skipped' })).toContainText('Nothing published about it');
  await expect(hero).toContainText('3 of 3 looked at');
  expect(await sideways(page)).toBeLessThanOrEqual(0);
  await shot(page, 'agentpages-run');

  // One value taken back, where it stands.
  await line.getByRole('button', { name: 'Undo Employees' }).click();
  await expect(line.locator('[data-state=undone]')).toContainText('Undone');
  // The person chooses which company it is: it is filled, as theirs, and said so.
  await waits.getByRole('article', { name: second.name }).getByRole('button', { name: 'This one' }).last().click();
  await expect(page.getByRole('region', { name: 'To choose' })).toHaveCount(0);
  const chosen = done.getByRole('article', { name: second.name });
  await expect(chosen).toContainText('chose this company');
  await expect(chosen).toContainText('second-match.example');
  await shot(page, 'agentpages-run-chosen');

  // Every run, newest first, with its figures.
  await page.goto('/company-data');
  const row = page.getByRole('link', { name: /Fill in our accounts in Colorado/ });
  await expect(row).toContainText('2 filled');
  await expect(row).toContainText('1 skipped');
  expect(await sideways(page)).toBeLessThanOrEqual(0);
  await shot(page, 'agentpages-runs');

  // The whole run taken back, after it says what that does.
  await row.click();
  await page.getByRole('button', { name: 'Undo the run' }).click();
  await expect(page.getByRole('dialog')).toContainText('What someone changed since stays.');
  await page.getByRole('dialog').getByRole('button', { name: 'Undo the run' }).click();
  await expect(page.getByText(/taken back/).first()).toBeVisible();
  await expect(page.getByRole('button', { name: 'Undo the run' })).toHaveCount(0);
});
