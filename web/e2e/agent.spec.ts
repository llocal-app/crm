import { expect, test } from '@playwright/test';
import type { Page, Route } from '@playwright/test';
import { phone, shot as photo } from './kit';

// Bring your agent: the line to paste into any AI agent, at the CRM's own address; the checklist,
// which ticks itself as the work is done; each step's own line and "Do it yourself"; and the
// same line on the cards where each thing is set up by hand.

const local = /http:\/\/(?:localhost|127\.0\.0\.1):\d+/g;
const site = 'https://crm.alderwood.example';
const shown = (text: string) => text.replace(local, site);
async function shot(page: Page, name: string) {
  if (!phone()) await page.evaluate(() => scrollTo(0, 0));
  await photo(page, name);
}
const sideways = (page: Page) => page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
const copied = (page: Page) => page.evaluate(() => navigator.clipboard.readText());

/** The checklist as the CRM answers it, at the address a company's CRM has, and with what a test changes in it. */
async function checklist(page: Page, change: (steps: { key: string; done: boolean; by?: string }[]) => void = () => undefined) {
  await page.unroute('**/api/setup/agent');
  await page.route('**/api/setup/agent', async (r: Route) => {
    const got = await r.fetch();
    const body = JSON.parse(shown(await got.text()));
    change(body.steps);
    await r.fulfill({ response: got, body: JSON.stringify(body) });
  });
}

test.beforeEach(async ({ context }) => {
  await context.grantPermissions(['clipboard-read', 'clipboard-write']).catch(() => undefined);
});

test('Bring your agent: one line to paste, and a checklist that ticks itself', async ({ page }) => {
  // The checklist is read again every ten seconds while the page is open: the test waits for one.
  test.setTimeout(60_000);
  await checklist(page);
  await page.goto('/setup/agent');
  await expect(page.getByRole('heading', { name: 'Bring your agent', level: 1 })).toBeVisible();
  const hero = page.getByRole('region', { name: 'Paste this into your AI agent' });
  await expect(hero).toContainText(`Use the skills at ${site}/skills to set up the CRM at ${site}. Start with crm-agent-setup.`);
  // Said where the person looks: what the agent will and won't do.
  await expect(hero).toContainText('never sees a secret');
  await expect(hero.getByRole('link', { name: 'The skills' })).toHaveAttribute('href', '/skills');
  await expect(hero.getByRole('link', { name: 'As a zip' })).toHaveAttribute('href', '/skills/crm-skills.zip');
  // Run by itself the CRM has no team to invite: four steps, none done in the demo.
  const list = page.getByRole('region', { name: 'Checklist' });
  const steps = list.getByRole('listitem');
  await expect(steps.locator('b')).toHaveText([/^Bring your data/, /^Email and calendar/, /^Slack or Teams/, /^Zoom/]);
  await expect(list).toContainText('0 of 4 set up');
  await expect(page.locator('.btn.primary:visible')).toHaveCount(1);
  expect(await sideways(page)).toBeLessThanOrEqual(0);
  await shot(page, 'ag-agent');

  await hero.getByRole('button', { name: 'Copy', exact: true }).click();
  await expect(page.getByText('Copied. Paste it into your AI agent.')).toBeVisible();
  expect(await copied(page)).toBe(`Use the skills at ${site}/skills to set up the CRM at ${site}. Start with crm-agent-setup.`);
  const zoom = steps.filter({ hasText: 'Zoom' });
  await zoom.getByRole('button', { name: 'Copy for your agent' }).click();
  expect(await copied(page)).toBe(`Use the skill at ${site}/skills/crm-connect-zoom to connect Zoom to the CRM at ${site}.`);
  await steps.filter({ hasText: 'Bring your data' }).getByRole('button', { name: 'Copy for your agent' }).click();
  expect(await copied(page)).toContain('Ask me where they are now.');

  // An agent connects Teams: a moment later the step ticks where the person is looking, and they are told.
  await checklist(page, s => Object.assign(s.find(x => x.key === 'chat')!, { done: true, by: 'teams' }));
  const chat = steps.filter({ hasText: 'Slack or Teams' });
  await expect(chat).toHaveClass(/done/, { timeout: 15_000 });
  await expect(chat).toContainText('Microsoft Teams');
  await expect(chat.getByRole('button', { name: 'Copy for your agent' })).toHaveCount(0);
  await expect(chat.getByRole('link', { name: 'Open' })).toHaveAttribute('href', '/setup/connections');
  await expect(page.getByText('Slack or Teams is set up')).toBeVisible();
  await expect(list).toContainText('1 of 4 set up');
  if (phone()) await list.evaluate(e => { e.scrollIntoView({ block: 'start' }); scrollBy(0, -80); });
  await shot(page, 'ag-ticked');

  // Do it yourself is the same step on the CRM's own screens.
  await zoom.getByRole('link', { name: 'Do it yourself' }).click();
  await expect(page).toHaveURL(/\/setup\/connections\?guide=zoom$/);
  await expect(page.getByRole('region', { name: 'Set up Zoom' })).toBeVisible();
});

test('answering cases has its card, and its line starts an agent that isn’t connected yet', async ({ page }) => {
  await checklist(page);
  await page.goto('/setup/agent');
  const card = page.getByRole('region', { name: 'Answering cases' });
  await expect(card).toContainText('Your agent reads your open cases and drafts replies you approve');
  await expect(page.locator('.btn.primary:visible')).toHaveCount(1);
  expect(await sideways(page)).toBeLessThanOrEqual(0);
  await card.evaluate(e => { e.scrollIntoView({ block: 'center' }); });
  await photo(page, 'ag-cases');
  await card.getByRole('button', { name: 'Copy for your agent' }).click();
  await expect(page.getByText('Copied. Paste it into your AI agent.')).toBeVisible();
  expect(await copied(page)).toBe(`Go through my open cases in the CRM at ${site}, most urgent first: read each one, draft a reply from our saved replies and articles, and show me before anything goes to a customer. Start with the skill at ${site}/skills/crm-agent-setup.`);
});

test('the same line on Setup, Connections and Import, where each is done by hand', async ({ page }) => {
  await checklist(page);
  await page.goto('/setup');
  // Setup's home leads with it while a step is left.
  const tile = page.locator('.su-t', { has: page.getByRole('link', { name: 'Bring your agent', exact: true }) });
  await expect(tile).toContainText('0 of 4 set up');
  await expect(page.locator('.su-t').first()).toHaveClass(/su-ag/);
  await shot(page, 'ag-setup');

  await page.goto('/setup/connections');
  const slack = page.getByRole('region', { name: 'Slack', exact: true });
  await expect(page.locator('.btn.primary:visible')).toHaveCount(1);
  expect(await sideways(page)).toBeLessThanOrEqual(0);
  if (phone()) await slack.evaluate(e => { e.scrollIntoView({ block: 'start' }); scrollBy(0, -80); });
  await shot(page, 'ag-connections');
  await slack.getByRole('button', { name: 'Copy for your agent' }).click();
  expect(await copied(page)).toBe(`Use the skill at ${site}/skills/crm-connect-slack to connect Slack to the CRM at ${site}.`);
  await page.getByRole('region', { name: 'Microsoft Teams' }).getByRole('button', { name: 'Copy for your agent' }).click();
  expect(await copied(page)).toContain('/skills/crm-connect-microsoft to connect Microsoft Teams');

  await page.goto('/setup/import');
  await expect(page.getByRole('region', { name: 'From another system' }).getByRole('button', { name: 'Copy for your agent' })).toBeEnabled();
  expect(await sideways(page)).toBeLessThanOrEqual(0);
  await shot(page, 'ag-import');
  await page.getByRole('region', { name: 'From a file' }).getByRole('button', { name: 'Copy for your agent' }).click();
  expect(await copied(page)).toBe(`Use the skill at ${site}/skills/crm-import-spreadsheet to bring a spreadsheet into the CRM at ${site}.`);
  await page.getByRole('region', { name: 'From another system' }).getByRole('button', { name: 'Copy for your agent' }).click();
  expect(await copied(page)).toContain('to move our records into the CRM');

  await page.goto('/setup/import/from/salesforce');
  const make = page.getByRole('region', { name: 'Make the key in Salesforce' });
  await expect(make.getByRole('button', { name: 'Copy for your agent' })).toBeEnabled();
  expect(await sideways(page)).toBeLessThanOrEqual(0);
  if (phone()) await make.evaluate(e => { e.scrollIntoView({ block: 'start' }); scrollBy(0, -80); });
  await shot(page, 'ag-pull');
  await make.getByRole('button', { name: 'Copy for your agent' }).click();
  expect(await copied(page)).toBe(`Use the skill at ${site}/skills/crm-migrate-salesforce to move us from Salesforce into the CRM at ${site}.`);
});
