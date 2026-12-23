import { BrowserContext, expect, Page, test } from '@playwright/test';
import { quietly, shot, unique } from './kit';

// Setup, as an Admin with no help: a custom object with its fields, found everywhere; a rule
// that stops a save; a picklist value renamed with its records; a type changed after its
// preview; a field hidden from a role; a field removed and restored. And none of it for
// anyone who is not an Admin.

const people = ['Maya Okafor', 'Tom Lindqvist', 'Sam Idowu', 'Luis Ortega', 'Priya Shah'];
const as = (context: BrowserContext, name: string) =>
  context.addCookies([{ name: 'llocal_dev_as', value: String(people.indexOf(name)), url: test.info().project.use.baseURL! }]);
const panel = (page: Page) => page.locator('app-field-panel');
/** Does the work a change queued (search made again after access changed), as an open page does each minute. */
async function settle(page: Page) {
  while ((await page.request.post('/api/work', { data: {} }).then(r => r.json())).more);
}

/** Makes a field through the panel: its type's tile, its label, then whatever more is asked. */
async function addField(page: Page, type: string, label: string, more?: (p: ReturnType<typeof panel>) => Promise<void>) {
  await page.getByRole('button', { name: 'New field' }).filter({ visible: true }).first().click();
  const tile = panel(page).getByRole('radio', { name: type, exact: true });
  await expect(panel(page).getByRole('radio', { name: 'Text', exact: true })).toBeVisible();
  if (!(await tile.isVisible())) await panel(page).getByRole('button', { name: /more/ }).click();
  await tile.click();
  await panel(page).getByRole('textbox', { name: 'Label', exact: true }).fill(label);
  if (more) await more(panel(page));
  await panel(page).getByRole('button', { name: 'Add field' }).click();
  await expect(page.locator('.fl').getByRole('button', { name: label, exact: true })).toBeVisible();
}

test('an Admin makes Project with six fields, a lookup, a formula and a roll-up, and finds it everywhere', async ({ page }) => {
  test.setTimeout(120_000);
  const catalog = await page.request.get('/api/catalog').then(r => r.json());
  const label = catalog.objects.some((o: { name: string }) => o.name === 'project__c') ? unique('Project') : 'Project';
  await page.goto('/setup');
  await page.getByRole('link', { name: /Object Manager/ }).first().click();
  await page.getByRole('link', { name: 'New object' }).click();
  const dialog = page.getByRole('dialog');
  await dialog.getByRole('textbox', { name: 'One is a' }).fill(label);
  await shot(page, '08b-new-object', false);
  await dialog.getByRole('button', { name: 'Make it' }).click();
  await expect(page.getByRole('heading', { level: 1, name: label })).toBeVisible();
  const object = page.url().split('/objects/')[1].split('?')[0];

  await addField(page, 'Money', 'Budget');
  await addField(page, 'Picklist', 'Phase', async p => {
    const values = p.locator('.vals input.v');
    await values.first().fill('Planned');
    await p.getByRole('button', { name: 'Value', exact: true }).click();
    await values.nth(1).fill('Active');
    await p.getByRole('button', { name: 'Value', exact: true }).click();
    await values.nth(2).fill('Done');
  });
  await addField(page, 'Lookup', 'Account', p => p.getByRole('combobox', { name: 'Points at' }).selectOption('account').then(() => undefined));
  await addField(page, 'Date', 'Starts');
  await addField(page, 'Formula', 'Budget left', async p => {
    await p.getByRole('textbox', { name: /Formula/ }).fill('Budget * 0.8 +');
    // A field is named by its label; the server's sentence says what is wrong, under the character it is about.
    await expect(p.locator('.fx-says .late')).toHaveText('Nothing follows +: put a value or a field after it, or take it away.');
    await expect(p.locator('.fx-m mark')).toHaveText('+');
    await shot(page, '08b-formula-wrong', false);
    // Help is there when wanted: typing the start of a field's name offers it, and a press puts it in.
    await p.getByRole('textbox', { name: /Formula/ }).fill('');
    await p.getByRole('textbox', { name: /Formula/ }).pressSequentially('Bud');
    await p.locator('.fx-offer').getByRole('button', { name: 'Budget', exact: true }).click();
    await p.getByRole('textbox', { name: /Formula/ }).pressSequentially(' * 0.8');
    await p.getByRole('radio', { name: 'Money' }).click();
    await expect(p.locator('.fok')).toContainText('Gives Money');
  });
  // Saved, it is said one way, Money, and its formula comes back as it was typed: labels, never names.
  await expect(page.locator('.fl .fl-r', { hasText: 'Budget left' }).locator('.c-label .meta')).toHaveText(/^Formula · Money/);
  await page.locator('.fl').getByRole('button', { name: 'Budget left', exact: true }).click();
  await expect(panel(page).getByRole('textbox', { name: /Formula/ })).toHaveValue('Budget * 0.8');
  await expect(panel(page).locator('.fok')).toContainText('Gives Money');
  await shot(page, '08b-object-manager');

  // The roll-up lives on Account: the sum of its projects' budgets.
  await page.goto('/setup/objects/account');
  await addField(page, 'Roll-up', `${label} budgets`, async p => {
    await p.getByRole('combobox', { name: 'Of' }).selectOption({ label: `${label}s` });
    await p.getByRole('radio', { name: 'Sum' }).click();
    await p.getByRole('combobox', { name: 'Field' }).selectOption({ label: 'Budget' });
  });

  // A tab in Sales, list views, search.
  await page.goto('/');
  const tab = page.locator('.top-b a.otab', { hasText: `${label}s` });
  if (await tab.isVisible()) await tab.click();
  else await page.goto(`/o/${object}`);
  await expect(page.getByRole('link', { name: 'All', exact: true })).toBeVisible();
  await expect(page.getByRole('link', { name: 'Mine', exact: true })).toBeVisible();
  await page.keyboard.press('ControlOrMeta+k');
  await page.getByRole('combobox', { name: /Search everything/ }).pressSequentially(`${label}s`);
  await expect(page.getByRole('option', { name: new RegExp(`${label}s`) }).first()).toBeVisible();
  await page.keyboard.press('Escape');

  // A record through the generic screens, then a rule that stops a save, beside its field.
  await page.goto(`/o/${object}`);
  await page.getByRole('main').getByRole('button', { name: /^New/ }).first().click();
  let form = page.getByRole('dialog', { name: `New ${label.toLowerCase()}` });
  await form.getByRole('textbox', { name: `${label} name` }).fill('Kitchen refit');
  // A custom object's own fields are on its form already: More is only there for what is left.
  await expect(form.getByRole('textbox', { name: `${label} name` })).toBeVisible();
  if (await form.locator('.morefields').count()) await form.locator('.morefields').click();
  await form.getByRole('combobox', { name: 'Phase' }).selectOption('Planned');
  await form.getByRole('button', { name: 'Save', exact: true }).click();
  await page.getByRole('link', { name: 'Kitchen refit' }).first().click();
  await expect(page.getByRole('heading', { level: 1, name: 'Kitchen refit' })).toBeVisible();

  await page.goto(`/setup/objects/${object}?tab=rules`);
  await page.getByRole('button', { name: 'New rule' }).first().click();
  const rule = page.locator('.rulef');
  await rule.getByRole('textbox', { name: 'Name' }).fill('Budget is never below zero');
  // The condition is a sentence of chips: a field, what it is, a value.
  await rule.getByRole('combobox', { name: 'Field 1' }).selectOption({ label: 'Budget' });
  await rule.getByRole('combobox', { name: 'What Budget is asked' }).selectOption({ label: 'is under' });
  await rule.getByRole('spinbutton', { name: 'The value Budget is compared with' }).fill('0');
  await expect(rule.locator('.fok')).toHaveCount(0);
  await rule.getByRole('textbox', { name: 'Say' }).fill('A budget can’t be below zero.');
  await rule.getByRole('combobox', { name: 'Beside' }).selectOption({ label: 'Budget' });
  await rule.getByRole('combobox').last().pressSequentially('Kitchen');
  await page.getByRole('option', { name: /Kitchen refit/ }).click();
  await expect(rule.locator('.tried')).toContainText('through');
  // People see labels: no field's API name stands on the rule.
  expect(await rule.evaluate(el => [...el.querySelectorAll('*')].filter(e => !(e instanceof HTMLOptionElement) && e.childElementCount === 0).map(e => e.textContent).join(' '))).not.toMatch(/__c|ISPICKVAL|ISBLANK/);
  await shot(page, '08b-rule');
  await rule.getByRole('button', { name: 'Save rule' }).click();
  await expect(page.locator('.rulel')).toContainText('Budget is never below zero');
  await expect(page.locator('.rulel li', { hasText: 'Budget is never below zero' }).locator('.rl-c')).toHaveText(/Budget\s*is under\s*\$0/);

  await page.goto(`/o/${object}`);
  await page.getByRole('main').getByRole('button', { name: /^New/ }).first().click();
  form = page.getByRole('dialog', { name: `New ${label.toLowerCase()}` });
  await form.getByRole('textbox', { name: `${label} name` }).fill('Overspent');
  if (await form.locator('.morefields').count()) await form.locator('.morefields').click();
  await form.getByLabel('Budget').fill('-5');
  await form.getByRole('button', { name: 'Save', exact: true }).click();
  await expect(form.locator('.field', { has: page.getByText('Budget', { exact: true }) }).locator('.field-error')).toHaveText('A budget can’t be below zero.');
  await form.getByRole('button', { name: 'Close' }).click();

  // A renamed value keeps its records.
  await page.goto(`/setup/objects/${object}?field=phase__c`);
  await panel(page).locator('.vals input.v').first().fill('Scheduled');
  await expect(panel(page).locator('.was-n')).toHaveText('was Planned');
  await shot(page, '08b-picklist-rename');
  await panel(page).getByRole('button', { name: 'Save' }).click();
  const after = await page.request.get(`/api/records/${object}?fields=name,phase__c`).then(r => r.json());
  await expect.poll(async () => (await page.request.get(`/api/catalog`).then(r => r.json())).objects.find((o: { name: string }) => o.name === object).fields.find((f: { name: string }) => f.name === 'phase__c').values[0].label).toBe('Scheduled');
  expect(after.records.find((r: { name: string }) => r.name === 'Kitchen refit').phase__c).toBe('Planned');

  // Removing the object waits too, and takes its tab with it; the roll-up that sums it goes first.
  await page.goto(`/setup/objects/${object}`);
  await page.getByRole('button', { name: 'Object', exact: true }).click();
  await page.getByRole('menuitem', { name: 'Remove' }).click();
  await expect(page.locator('.rmq')).toContainText('30 days');
  await page.request.delete(`/api/setup/fields/account/${label.toLowerCase()}_budgets__c`);
  await page.locator('.rmq').getByRole('button', { name: 'Remove' }).click();
  await expect(page).toHaveURL(/\/setup\/objects$/);
  await page.goto('/setup/bin?tab=fields');
  await expect(page.locator('.rmlist li', { hasText: `${label}s` })).toHaveCount(1);
});

test('a type change is previewed against the records, then made', async ({ page }) => {
  const made = await page.request.post('/api/setup/fields', { data: { object: 'account', label: unique('Seats'), type: 'text' } }).then(r => r.json());
  try {
    const accounts = await page.request.get('/api/records/account?limit=4&fields=name').then(r => r.json());
    for (const [i, v] of ['12', '40', 'about ten', '7.5'].entries()) {
      await page.request.patch(`/api/records/account/${accounts.records[i].id}`, { data: { values: { [made.name]: v }, was: {} } });
    }
    await page.goto(`/setup/objects/account?field=${made.name}`);
    await panel(page).getByRole('button', { name: 'Change type' }).click();
    await panel(page).getByRole('radio', { name: 'Number', exact: true }).click();
    await expect(panel(page).locator('.conv-n')).toHaveText('3 of 4 values convert');
    await expect(panel(page).locator('.conv-ex')).toContainText('about ten');
    await shot(page, '08b-type-change');
    await panel(page).getByRole('button', { name: 'Change to number' }).click();
    await expect(panel(page).locator('.ty-now')).toContainText('Number');
    await settle(page);
    const after = await page.request.get(`/api/records/account/${accounts.records[1].id}?fields=${made.name}`).then(r => r.json());
    expect(after[made.name]).toBe(40);
  } finally {
    await page.request.delete(`/api/setup/fields/account/${made.name}`);
    await settle(page);
  }
});

test('a removed field waits with the day it goes, and comes back in one press', async ({ page }) => {
  const label = unique('Fax number');
  const made = await page.request.post('/api/setup/fields', { data: { object: 'contact', label, type: 'text' } }).then(r => r.json());
  try {
    await page.goto(`/setup/objects/contact?field=${made.name}`);
    await panel(page).getByRole('button', { name: 'Remove' }).click();
    // A dialog over the page, titled with what goes and listing what breaks, wholly in view.
    const ask = page.getByRole('dialog', { name: `Remove ${label}?` });
    await expect(ask).toContainText('30 days');
    await expect(ask).toBeInViewport({ ratio: 1 });
    await quietly(ask.getByRole('button', { name: 'Keep it' }), ask.getByRole('button', { name: 'Remove', exact: true }));
    await shot(page, '08b-remove-field', false);
    await ask.getByRole('button', { name: 'Remove', exact: true }).click();
    await expect(page.locator('.fl')).not.toContainText(label);
    await page.goto('/setup/bin?tab=fields');
    const row = page.locator('.rmlist li', { hasText: label });
    await expect(row).toContainText(/Goes/);
    await shot(page, '08h-removed');
    await row.getByRole('button', { name: /Restore/ }).click();
    await expect(row).toBeHidden();
    await page.goto('/setup/objects/contact');
    await expect(page.locator('.fl')).toContainText(label);
  } finally {
    await page.request.delete(`/api/setup/fields/contact/${made.name}`);
  }
});

test('at a phone: a field is made in the sheet, and Access is read one role at a time', { tag: '@phone' }, async ({ page }) => {
  await page.goto('/setup/objects/lead');
  await page.getByRole('button', { name: 'New field' }).filter({ visible: true }).click();
  await shot(page, '08b-new-field', false);
  await panel(page).getByRole('radio', { name: 'Checkbox', exact: true }).click();
  const label = unique('Met at a trade show');
  try {
    await panel(page).getByRole('textbox', { name: 'Label', exact: true }).fill(label);
    await panel(page).getByRole('radio', { name: 'Leads' }).click();
    await shot(page, '08b-new-field-form', false);
    await panel(page).getByRole('button', { name: 'Add field' }).click();
    await expect(page.locator('.fl', { hasText: label })).toBeVisible();
    await expect(page.locator('.fl .fl-r', { hasText: label })).toContainText('leads only');
    await page.goto('/setup/access');
    await page.getByRole('tab', { name: 'Sales' }).click();
    await expect(page.locator('.acc-p li').first()).toBeVisible();
    await shot(page, '08c-access');
  } finally {
    const made = (await page.request.get('/api/catalog').then(r => r.json())).objects.find((o: { name: string }) => o.name === 'lead').fields.find((f: { label: string }) => f.label === label);
    if (made) await page.request.delete(`/api/setup/fields/lead/${made.name}`);
  }
});

test('someone who is not an Admin sees none of Setup: the gear, its addresses, its places, its tools', async ({ page, context }) => {
  await as(context, 'Sam Idowu');
  await page.goto('/');
  await expect(page.locator('.h3-hero, .first, main h1').first()).toBeVisible();
  await expect(page.getByRole('link', { name: 'Setup', exact: true })).toHaveCount(0);
  for (const url of ['/setup', '/setup/objects/account', '/setup/access', '/setup/pipelines', '/setup/flows', '/setup/flows/1', '/setup/flows/work']) {
    await page.goto(url);
    await expect(page).toHaveURL(/\/$/);
    await expect(page.getByText('Setup is for an Admin.', { exact: false }).first()).toBeVisible();
  }
  await shot(page, '08h-not-an-admin', false);
  const field = page.getByRole('combobox', { name: /Search everything/ });
  await field.click();
  await field.pressSequentially('Validation Rules');
  await expect(page.getByRole('option', { name: /Rules/ })).toHaveCount(0);
  const tool = await page.request.post('/api/setup/fields', { data: { object: 'account', label: 'Sneaky', type: 'text' } });
  expect(tool.status()).toBe(403);
  for (const path of ['/api/setup/flows', '/api/setup/work', '/api/setup/webhooks', '/api/setup/templates', '/api/setup/about']) expect((await page.request.get(path)).status()).toBe(403);
  await as(context, 'Maya Okafor');
});
