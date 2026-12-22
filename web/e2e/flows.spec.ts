import { expect, Page, test } from '@playwright/test';
import { phone, shot, unique } from './kit';

const json = (page: Page, path: string) => page.request.get(path).then(r => r.json());
const post = (page: Page, path: string, data: unknown = {}) => page.request.post(path, { data }).then(async r => (r.status() === 204 ? null : r.json()));

test('a flow with an If and a For each is built from its picture, run by hand with what it asks for, and read in its log', async ({ page }) => {
  test.setTimeout(120_000);
  const name = unique('Welcome everyone'), account = await post(page, '/api/records/account', { values: { name: unique('Harbor Foods') } });
  const contacts: number[] = [];
  for (const [last, email] of [['Reyes', 'ana@harbor.example'], ['Lund', 'bo@harbor.example'], ['Voss', null]]) contacts.push((await post(page, '/api/records/contact', { values: { last_name: unique(last!), email, account_id: account.id } })).id);

  await page.goto('/setup/flows/new');
  await page.getByRole('textbox', { name: 'Flow name' }).fill(name);
  await page.getByRole('button', { name: /^When/ }).click();
  await page.getByRole('combobox', { name: 'About' }).selectOption({ label: 'Accounts' });
  await page.getByRole('radio', { name: 'is run by hand' }).click();
  await page.getByRole('button', { name: 'Ask for something' }).click();
  await page.getByRole('textbox', { name: 'What is asked' }).fill('Reason');
  await page.getByRole('checkbox', { name: 'Needed' }).check();
  await shot(page, 'flows-by-hand', false);

  const add = async (into: string, kind: string) => {
    await page.getByRole('button', { name: into }).click();
    await page.getByRole('menuitem', { name: kind, exact: true }).click();
  };
  await add('Add a step', 'If');
  await page.getByRole('button', { name: 'Another kind of condition' }).click();
  await page.getByRole('menuitem', { name: 'Related records' }).click();
  await page.getByRole('combobox', { name: 'Related records' }).selectOption({ label: 'Contacts' });
  await add('Add to If', 'For each');
  await page.getByRole('combobox', { name: 'Which records' }).selectOption({ label: 'Contacts' });
  await page.getByRole('button', { name: 'Filter', exact: true }).click();
  await page.getByRole('textbox', { name: 'Find a field to filter by' }).fill('email');
  await page.getByRole('option', { name: 'Email', exact: true }).click();
  await page.getByRole('textbox', { name: 'Has the words' }).fill('harbor');
  await page.getByRole('button', { name: 'Add filter' }).click();
  await add('Add for each', 'Comment on it');
  await page.getByRole('textbox', { name: 'Comment' }).fill('Welcome, because of ');
  await page.getByRole('button', { name: 'Put in a value' }).click();
  await page.getByRole('menuitem', { name: 'Reason' }).click();
  await expect(page.getByRole('textbox', { name: 'Comment' })).toHaveValue('Welcome, because of {{input.reason}}');
  await page.getByRole('button', { name: 'Else', exact: true }).click();
  await add('Add to Else', 'Write to the log');
  await page.getByRole('textbox', { name: 'Line' }).fill('Nobody at {{Nmae}}');
  await expect(page.locator('.fw-open')).toHaveText([/If\s*some of its\s*contacts/, /For each\s*Contacts\s*where\s*Email\s*has “harbor”/, /Comment\s*“Welcome, because of/, /Log\s*“Nobody at/]);
  await shot(page, 'flows-tree', false);

  await page.getByRole('button', { name: 'Save', exact: true }).click();
  await expect(page.locator('.fw-step.bad .late').first()).toContainText('The merge field {{Nmae}}: Account has no field Nmae.');
  await page.getByRole('textbox', { name: 'Line' }).fill('Nobody at {{Name}}');
  await page.getByRole('button', { name: 'Save', exact: true }).click();
  await page.getByRole('button', { name: 'Switch it on' }).click();
  await expect(page.getByRole('switch', { name: 'On' })).toBeChecked();
  const id = Number(page.url().split('/').pop());

  await page.goto(`/o/account/${account.id}`);
  await page.getByRole('button', { name: /^More: / }).click();
  await page.getByRole('menuitem', { name: 'Run a flow' }).click();
  await page.getByRole('menuitem', { name }).click();
  const ask = page.getByRole('dialog', { name });
  await ask.getByRole('button', { name: 'Run it' }).click();
  await expect(ask.locator('.late')).toHaveText('Reason is needed.');
  await ask.getByRole('textbox', { name: 'Reason' }).fill('the move');
  await shot(page, 'flows-ask', false);
  await ask.getByRole('button', { name: 'Run it' }).click();
  await expect(page.locator('.toast')).toContainText('started on it');
  await expect.poll(async () => (await json(page, `/api/setup/flows/${id}/runs`))[0]?.outcome, { timeout: 15_000 }).toBe('done');

  await page.goto(`/setup/flows/${id}`);
  await page.getByRole('navigation', { name: 'Flow' }).getByText('Log').click();
  const run = page.locator('.rn > li', { hasText: account.name });
  await run.getByRole('button').first().click();
  await expect(run.locator('.rn-each li')).toHaveText([/Reyes.*Wrote “Welcome, because of the move”/, /Lund.*Wrote “Welcome, because of the move”/].reverse());
  await expect(page.locator('.rn-ch').first()).toContainText('switched it on');
  await shot(page, 'flows-log', false);
  await page.getByRole('link', { name: 'Flows', exact: true }).last().click();
  await page.getByRole('navigation', { name: 'Automation' }).getByRole('link', { name: 'Log' }).click();
  await expect(page.locator('.rn > li', { hasText: account.name })).toContainText(name);
  if (phone()) expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);

  await page.request.delete(`/api/setup/flows/${id}`);
  for (const c of contacts) await page.request.delete(`/api/records/contact/${c}`);
  await page.request.delete(`/api/records/account/${account.id}`);
});
