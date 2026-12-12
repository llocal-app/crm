import { expect, test } from '@playwright/test';
import type { Page, Route } from '@playwright/test';
import { clear, phone, shot as photo } from './kit';

// Company data, filled in by the person's own AI agent from public pages: the card on Bring your
// agent with its line, and the line for one record on an account's or an open lead's menu.

const local = /http:\/\/(?:localhost|127\.0\.0\.1):\d+/g;
const site = 'https://crm.alderwood.example';
const sideways = (page: Page) => page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
const copied = (page: Page) => page.evaluate(() => navigator.clipboard.readText());
async function shot(page: Page, name: string) {
  if (!phone()) await page.evaluate(() => scrollTo(0, 0));
  await photo(page, name);
}
/** A record of the demo by its name. */
async function idOf(page: Page, object: string, name: string) {
  const filter = encodeURIComponent(JSON.stringify([{ field: object === 'lead' ? 'company' : 'name', op: '=', value: name }]));
  const got = await (await page.request.get(`/api/records/${object}?fields=name&filter=${filter}`)).json();
  return got.records[0].id as number;
}
async function more(page: Page) {
  const opener = page.getByRole('button', { name: /^More:/ });
  await opener.click();
  await expect(page.getByRole('menuitem', { name: 'Follow' })).toBeVisible();
  return opener;
}

test.beforeEach(async ({ context }) => {
  await context.grantPermissions(['clipboard-read', 'clipboard-write']).catch(() => undefined);
});

test('Bring your agent: a card beyond the checklist hands the agent its line', async ({ page }) => {
  await page.route('**/api/setup/agent', async (r: Route) => {
    const got = await r.fetch();
    await r.fulfill({ response: got, body: (await got.text()).replace(local, site) });
  });
  await page.goto('/setup/agent');
  const card = page.getByRole('region', { name: 'Fill in company data' });
  await expect(card).toContainText('Blank fields of accounts and leads, from public pages');
  // Not a step of the checklist: nothing ticks for it.
  await expect(page.getByRole('region', { name: 'Checklist' })).not.toContainText('company data');
  await expect(page.locator('.btn.primary:visible')).toHaveCount(1);
  expect(await sideways(page)).toBeLessThanOrEqual(0);
  if (phone()) await card.evaluate(e => { e.scrollIntoView({ block: 'center' }); });
  await shot(page, 'enrich-card');
  // What the agent will and won't do, behind its (i).
  await card.locator('button.tip').click();
  await expect(card.getByRole('tooltip')).toContainText('nothing about people is looked up');
  await page.keyboard.press('Escape');
  await expect(card.getByRole('tooltip')).toHaveCount(0);
  await card.getByRole('button', { name: 'Copy for your agent' }).click();
  await expect(page.getByText('Copied. Paste it into your AI agent.')).toBeVisible();
  expect(await copied(page)).toBe(`Use the skill at ${site}/skills/crm-enrich-companies to fill in the empty company fields of our accounts and leads in the CRM at ${site}, from public pages.`);
});

test('an account’s menu and an open lead’s hand the agent the line for that record', async ({ page, baseURL }) => {
  const account = await idOf(page, 'account', 'Copper Kettle Taproom');
  await page.goto(`/o/account/${account}`);
  await expect(page.getByRole('heading', { level: 1, name: 'Copper Kettle Taproom' })).toBeVisible();
  const opener = await more(page);
  const item = page.getByRole('menuitem', { name: 'Fill in company data with your agent' });
  await expect(item).toBeVisible();
  await clear(page, opener);
  expect(await sideways(page)).toBeLessThanOrEqual(0);
  await shot(page, 'enrich-menu');
  await item.click();
  await expect(page.getByText('Copied. Paste it into your AI agent.')).toBeVisible();
  await expect(page.getByRole('menuitem', { name: 'Follow' })).toBeHidden();
  expect(await copied(page)).toBe(`Use the skill at ${baseURL}/skills/crm-enrich-companies to fill in the empty company fields of Copper Kettle Taproom (${baseURL}/o/account/${account}) in the CRM at ${baseURL}, from public pages.`);

  // A lead is named by its company, never the person.
  const lead = await idOf(page, 'lead', 'Castillo Catering');
  await page.goto(`/o/lead/${lead}`);
  await expect(page.getByRole('heading', { level: 1, name: 'Renee Castillo' })).toBeVisible();
  await more(page);
  await page.getByRole('menuitem', { name: 'Fill in company data with your agent' }).click();
  const line = await copied(page);
  expect(line).toContain(`company fields of Castillo Catering (${baseURL}/o/lead/${lead})`);
  expect(line).not.toContain('Renee');

  // A lead marked unqualified is over: there is nothing to fill for it.
  const filter = encodeURIComponent(JSON.stringify([{ field: 'status', op: '=', value: 'Unqualified' }]));
  const over = (await (await page.request.get(`/api/records/lead?fields=name&filter=${filter}`)).json()).records[0].id;
  await page.goto(`/o/lead/${over}`);
  await expect(page.getByRole('heading', { level: 1 })).toBeVisible();
  await more(page);
  await expect(page.getByRole('menuitem', { name: 'Follow' })).toBeVisible();
  await expect(page.getByRole('menuitem', { name: 'Fill in company data with your agent' })).toHaveCount(0);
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
  if (phone()) await chosen.evaluate(e => e.scrollIntoView({ block: 'center' }));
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

test('a record’s values its agent filled each open on the pages they came from and the run', async ({ page }) => {
  const gaps = await tool(page, 'find_company_gaps', { object: 'account', limit: 1 });
  const one = gaps.records[0] as { id: number; name: string };
  const filled = await tool(page, 'fill_company_data', { object: 'account', id: one.id, asked: 'Fill in this account', values: { website: 'https://ridgeway.example', description: 'Caters weddings across the Front Range.' },
    sources: ['https://ridgeway.example/about'] });
  expect(filled.url).toMatch(new RegExp(`/o/account/${one.id}$`));
  await page.goto(`/o/account/${one.id}`);
  await expect(page.getByRole('heading', { level: 1, name: one.name })).toBeVisible();
  if (phone()) await page.getByRole('link', { name: 'Details' }).click();
  const spark = page.getByRole('button', { name: 'Filled by llocal-dev: where it came from' }).first();
  await expect(spark).toBeVisible();
  await spark.click();
  const pop = page.getByRole('dialog', { name: 'Where this came from' });
  await expect(pop).toContainText('Filled by llocal-dev');
  await expect(pop.getByRole('link', { name: /ridgeway\.example\/about/ })).toHaveAttribute('href', 'https://ridgeway.example/about');
  await clear(page, spark);
  expect(await sideways(page)).toBeLessThanOrEqual(0);
  await photo(page, 'agentpages-record', !phone(), true);
  await pop.getByRole('link', { name: 'See the run' }).click();
  await expect(page).toHaveURL(new RegExp(`/company-data/${filled.run}$`));
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Fill in this account');

  // The note on the account names its run too.
  await page.goto(`/o/account/${one.id}`);
  if (phone()) await page.getByRole('link', { name: 'Activity' }).click();
  await page.getByRole('link', { name: 'See the run' }).first().click();
  await expect(page).toHaveURL(new RegExp(`/company-data/${filled.run}$`));
});
