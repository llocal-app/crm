import { BrowserContext, expect, Page, test } from '@playwright/test';
import { phone, quietly, shot, unique } from './kit';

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
  test.skip(phone(), 'Made once, at a computer; a phone makes a field below');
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
  await expect(page.locator('.fl li', { hasText: 'Budget left' }).locator('.c-label .meta')).toHaveText(/^Formula · Money/);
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
  test.skip(phone(), 'Once, at a computer');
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

test('a field hidden from Support is absent for a Support agent, on the list and the record', async ({ page, context }) => {
  test.skip(phone(), 'Set once; read at both widths in the next test');
  const tag = unique('Margin');
  const made = await page.request.post('/api/setup/fields', { data: { object: 'account', label: tag, type: 'percent' } }).then(r => r.json());
  try {
    await page.request.post(`/api/views/account`, { data: {} }).catch(() => undefined);
    await page.goto(`/setup/objects/account?field=${made.name}`);
    const support = panel(page).locator('.nf3-acc li', { hasText: 'Support' });
    await support.getByRole('radio', { name: 'Hidden' }).click();
    await panel(page).getByRole('button', { name: 'Save' }).click();
    await expect(page.locator('.fl li', { hasText: tag }).locator('.c-hid')).toContainText('Support');
    await settle(page);
    await as(context, 'Luis Ortega');
    await page.goto(`/o/account?fields=name,${made.name}`);
    await expect(page.getByRole('main')).not.toContainText(tag);
    const one = await page.request.get('/api/records/account?limit=1&fields=name').then(r => r.json());
    await page.goto(`/o/account/${one.records[0].id}`);
    await expect(page.getByRole('heading', { level: 1 })).toBeVisible();
    await expect(page.getByRole('main')).not.toContainText(tag);
  } finally {
    await as(context, 'Maya Okafor');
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

test('at a phone: a field is made in the sheet, and Access is read one role at a time', async ({ page }) => {
  test.skip(!phone(), 'The phone’s own way');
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
    await expect(page.locator('.fl li', { hasText: label })).toContainText('leads only');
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
  if (phone()) await page.getByRole('button', { name: 'Search', exact: true }).click();
  const field = page.getByRole('combobox', { name: /Search everything/ });
  await field.click();
  await field.pressSequentially('Validation Rules');
  await expect(page.getByRole('option', { name: /Rules/ })).toHaveCount(0);
  const tool = await page.request.post('/api/setup/fields', { data: { object: 'account', label: 'Sneaky', type: 'text' } });
  expect(tool.status()).toBe(403);
  for (const path of ['/api/setup/flows', '/api/setup/work', '/api/setup/webhooks', '/api/setup/templates', '/api/setup/about']) expect((await page.request.get(path)).status()).toBe(403);
  await as(context, 'Maya Okafor');
});

test('storage is one quota, said as “of” only when the company could come near it: Setup’s home and the Storage page agree', async ({ page }) => {
  const s = await page.request.get('/api/setup/storage').then(r => r.json());
  const units = ['bytes', 'KB', 'MB', 'GB', 'TB'];
  let n = s.room_bytes, i = 0;
  while (n >= 1000 && i < units.length - 1) (n /= 1000), i++;
  const near = s.database_bytes + s.files_bytes >= s.room_bytes / 100;
  const room = `of ${n < 10 ? n.toFixed(1) : Math.round(n)} ${units[i]}`;
  await page.goto('/setup');
  await expect(page.locator('.su-t', { hasText: 'Storage' }).locator('.su-big .meta')).toHaveText(near ? room : 'used');
  await expect(page.locator('.su-t', { hasText: 'Storage' }).locator('.su-bar')).toHaveCount(near ? 1 : 0);
  await page.goto('/setup/storage');
  await expect(page.locator('.store-n .meta').first()).toHaveText(near ? `used ${room}` : 'used');
  await expect(page.locator('.store-bar')).toHaveCount(near ? 1 : 0);
});

test('each name an admin sees is its object’s alone: one Product, one Closed, and a label taken is refused with a sentence', async ({ page }) => {
  await page.goto('/setup/objects/opportunity');
  await expect(page.locator('.fl .c-label .name').first()).toBeVisible();
  const names = await page.locator('.fl .c-label .name').allInnerTexts();
  expect(names.length).toBeGreaterThan(10);
  expect(names.filter((n, i) => names.indexOf(n) !== i)).toEqual([]);
  const objects = (await page.request.get('/api/catalog').then(r => r.json())).objects.map((o: { label: string }) => o.label);
  expect(objects.filter((n: string, i: number) => objects.indexOf(n) !== i)).toEqual([]);
  await page.getByRole('button', { name: 'New field' }).filter({ visible: true }).first().click();
  await panel(page).getByRole('radio', { name: 'Checkbox', exact: true }).click();
  await panel(page).getByRole('textbox', { name: 'Label', exact: true }).fill('Closed');
  await panel(page).getByRole('button', { name: 'Add field' }).click();
  await expect(panel(page)).toContainText('Opportunities already have a field labelled Closed.');
});

test('“See it as” is a real record’s page as the role is given it, laid out as that page; on a computer the role’s column keeps its width', async ({ page }) => {
  await page.goto('/setup/access');
  const roles = ['Manager', 'Sales', 'Support', 'Viewer'];
  for (const role of roles) {
    const read = page.waitForResponse(r => r.url().includes('as_role='));
    if (phone()) {
      await page.locator('.rolebar').getByRole('tab', { name: role, exact: true }).click();
      await page.getByRole('button', { name: `See it as ${role}` }).click();
    } else {
      await page.locator('.seeas-c').getByRole('button', { name: role, exact: true }).click();
    }
    await read;
    const preview = page.getByRole('region', { name: 'Preview' });
    await expect(preview).toContainText(`A record as ${role} is given it`);
    // A page, not a second copy of the picture: a record's name, its sections and their fields.
    await expect(preview.locator('.seen-pg h3')).toBeVisible();
    await expect(preview.locator('.seen-pg h4').first()).toBeVisible();
    await expect(preview.locator('.seen-f dt').first()).toBeVisible();
    await expect(preview.locator('.steps')).toHaveCount(0);
    if (!phone()) {
      const widths = await page.locator('.acc-t thead th[scope=col]').evaluateAll(ths => ths.map(th => Math.round(th.getBoundingClientRect().width)));
      expect(Math.max(...widths) - Math.min(...widths)).toBeLessThanOrEqual(2);
      const cells = await page.locator('.acc-t td.as-on').evaluateAll(tds => tds.map(td => Math.round(td.getBoundingClientRect().width)));
      expect(new Set(cells).size).toBe(1);
    }
    if (role === 'Support') {
      // What Access keeps from Support is the Hidden mark on its account page.
      await preview.getByRole('tab', { name: 'Accounts' }).click();
      await expect(preview.locator('.seen-f > div', { has: page.locator('dt', { hasText: /^Phone$/ }) }).locator('.hid')).toBeVisible();
    }
    if (role === 'Sales') {
      // Read as one who holds Sales, never as the Admin who asks: a deal of their own, with only
      // the acts the server allows on that very record.
      await expect(preview.locator('.seen-who')).toContainText('Ana Brandt');
      await preview.getByRole('tab', { name: 'Opportunities' }).click();
      const got = (await page.request.get('/api/records/opportunity?as_role=sales&limit=1&fields=name,owner_id').then(r => r.json())).records[0];
      if (got) {
        await expect(preview.locator('.seen-pg h3')).toHaveText(got.name);
        await expect(preview.locator('.seen-f > div', { has: page.locator('dt', { hasText: /^Owner$/ }) })).toContainText('Ana Brandt');
        await expect(preview.locator('.seen-acts').getByText('Edit', { exact: true })).toHaveCount(got._may.change ? 1 : 0);
        await expect(preview.locator('.seen-acts').getByText('Delete', { exact: true })).toHaveCount(got._may.delete ? 1 : 0);
      } else {
        await expect(preview).toContainText('Sales reaches no opportunities yet');
      }
      // The head that stays over the rows is drawn whole while the page scrolls under it: its faded roles fade their words, never their ground.
      if (!phone()) {
        const heads = await page.locator('.acc-t thead th').evaluateAll(ths => ths.map(th => { const c = getComputedStyle(th); return { opacity: c.opacity, ground: c.backgroundColor, image: c.backgroundImage }; }));
        for (const h of heads) {
          expect(h.opacity).toBe('1');
          expect(h.ground === 'rgba(0, 0, 0, 0)' || /rgba\(.*, 0\.\d+\)/.test(h.ground)).toBe(false);
        }
      }
      await shot(page, '08c-access-as');
    }
    await preview.getByRole('button', { name: 'Leave' }).click();
    await expect(preview).toBeHidden();
  }
});

test('a new field offers each role only what it may already do with the object, and says why the rest is not there; a formula is Change for nobody', async ({ page }) => {
  await page.goto('/setup/objects/opportunity');
  await page.getByRole('button', { name: 'New field' }).filter({ visible: true }).first().click();
  await panel(page).getByRole('radio', { name: 'Text', exact: true }).click();
  const role = (name: string) => panel(page).getByRole('radiogroup', { name, exact: true });
  const row = (name: string) => panel(page).locator('.nf3-acc li').filter({ has: page.locator(':scope > span:first-child', { hasText: new RegExp(`^${name}`) }) });
  await expect(role('Sales').getByRole('radio', { name: 'Change' })).toHaveAttribute('aria-checked', 'true');
  await expect(role('Viewer').getByRole('radio', { name: 'See' })).toHaveAttribute('aria-checked', 'true');
  await expect(role('Viewer').getByRole('radio', { name: 'Change' })).toHaveCount(0);
  await expect(row('Viewer')).toContainText('can’t change opportunities');
  // Support may not open opportunities: one line says so, with no segments to set.
  await expect(role('Support')).toHaveCount(0);
  await expect(row('Support')).toHaveText(/^Support\s*can’t open opportunities$/);
  await expect(row('Admin')).toContainText('always');
  await page.goto('/setup/objects/opportunity?field=new');
  const formula = panel(page).getByRole('radio', { name: 'Formula', exact: true });
  if (!(await formula.isVisible())) await panel(page).getByRole('button', { name: /more/ }).click();
  await formula.click();
  await expect(panel(page)).toContainText('Who may see it');
  await expect(panel(page)).toContainText('It is worked out, so nobody changes it by hand.');
  await expect(row('Admin').locator('.on')).toHaveText('See');
  for (const r of ['Manager', 'Sales', 'Viewer']) await expect(role(r).getByRole('radio')).toHaveText(['Hidden', 'See']);
  await expect(panel(page).getByRole('radio', { name: 'Change' })).toHaveCount(0);
  await expect(role('Sales').getByRole('radio', { name: 'See' })).toHaveAttribute('aria-checked', 'true');
});

test('Object Manager loading is Setup’s shell and the shape of a field list; an object that is not there says so in words, never its address, with the list offered', async ({ page }) => {
  let release = () => {};
  const held = new Promise<void>(r => (release = r));
  await page.route('**/api/catalog', async r => { await held; await r.continue(); });
  await page.goto('/setup/objects/opportunity');
  await expect(page.getByRole('button', { name: 'App: Setup' })).toBeVisible();
  await expect(page.locator('.objm[role="status"]')).toBeVisible();
  await shot(page, '08b-objects-loading', false);
  release();
  await expect(page.getByRole('heading', { level: 1, name: 'Opportunity' })).toBeVisible();
  await page.unroute('**/api/catalog');
  await page.goto('/setup/objects/nothing');
  await expect(page.getByRole('heading', { level: 2 })).toHaveText('That object isn’t here');
  await expect(page.locator('main')).not.toContainText('nothing');
  await expect(page.getByRole('link', { name: 'Recycle Bin' }).last()).toHaveAttribute('href', '/setup/bin?tab=fields');
  await shot(page, '08b-no-object', false);
  await page.getByRole('link', { name: 'All objects' }).click();
  await expect(page).toHaveURL(/\/setup\/objects$/);
});

test('the fields a formula box offers come when it is pressed, narrowed by what is typed, and never scroll sideways', async ({ page }) => {
  const whole = async (box: ReturnType<Page['locator']>) => {
    await expect(page.locator('.fx-offer')).toHaveCount(0);
    await box.click();
    const strip = page.locator('.fx-offer').filter({ visible: true }).first();
    await expect(strip.locator('.chip').first()).toBeVisible();
    expect(await strip.evaluate(el => el.scrollWidth <= el.clientWidth + 1)).toBe(true);
    const frame = (await strip.boundingBox())!;
    for (const chip of await strip.locator('.chip').all()) {
      const b = (await chip.boundingBox())!;
      expect(b.x >= frame.x - 1 && b.x + b.width <= frame.x + frame.width + 1).toBe(true);
    }
    await box.pressSequentially('amo');
    await expect(strip.locator('.chip')).toHaveText(['Amount']);
  };
  await page.goto('/setup/objects/opportunity?tab=rules');
  await page.getByRole('button', { name: 'New rule' }).first().click();
  // A new rule starts as a sentence: the field to pick in a dashed chip; a formula is one press away.
  await page.getByRole('combobox', { name: 'Field 1' }).selectOption({ label: 'Amount' });
  await expect(page.getByRole('combobox', { name: 'What Amount is asked' })).toHaveValue('is');
  await expect(page.locator('.rulel li').first().locator('.rl-c')).not.toContainText(/Stage\.|ISPICKVAL|ISBLANK|__c/);
  await shot(page, '08b-rule-new');
  await page.getByRole('button', { name: 'Write a formula', exact: true }).click();
  await whole(page.getByRole('textbox', { name: /Stop the save when/ }));
  await page.goto('/setup/objects/opportunity?field=new');
  const formula = panel(page).getByRole('radio', { name: 'Formula', exact: true });
  if (!(await formula.isVisible())) await panel(page).getByRole('button', { name: /more/ }).click();
  await formula.click();
  await whole(panel(page).getByRole('textbox', { name: /Formula/ }));
});

test('each Setup view has the one filled button an Admin most likely wants next, and none where nothing is to be done', async ({ page }) => {
  // Twelve of Setup's pages opened one after another: on a busy machine more than half a minute.
  test.setTimeout(60_000);
  const one = async (path: string, name: string | RegExp | null) => {
    await page.goto(path);
    await expect(page.locator('main h1').first()).toBeVisible();
    await page.waitForTimeout(300);
    const filled = page.locator('main .btn.primary:visible, main .fab.primary:visible');
    if (name === null) return expect(filled).toHaveCount(0);
    await expect(filled).toHaveCount(1);
    await expect(filled).toHaveText(name);
  };
  await one('/setup/objects', /New object/);
  await one('/setup/objects/opportunity', /New field/);
  await one('/setup/objects/opportunity?tab=rules', /New rule/);
  await one('/setup/objects/opportunity?tab=sections', null);
  await one('/setup/pipelines', /New pipeline/);
  await one('/setup/company', null);
  await page.locator('main input').first().fill('Alderwood Kitchen Company');
  await expect(page.locator('main .btn.primary:visible')).toHaveText('Save');
  await one('/setup/forms', /New form/);
  await one('/setup/access', null);
  await one('/setup/flows', /New flow/);
  await one('/setup/scoring', /For a field/);
  await one('/setup/storage', null);
  await one('/setup/audit', null);
});

test('a new lead form asks the sender’s email, required, from the start', async ({ page }) => {
  await page.goto('/setup/forms');
  await page.getByRole('button', { name: 'New form' }).first().click();
  const row = (name: string) => page.locator('.ff li', { hasText: name });
  await expect(row('Email').getByRole('switch', { name: 'Email is required' })).toBeChecked();
});

test('lead scoring with no rules yet says what a rule does, and offers the first', async ({ page }) => {
  await page.route('**/api/setup/scoring', r => (r.request().method() === 'GET' ? r.fulfill({ json: { rules: [], activities: [], warm: 40, hot: 70 } }) : r.continue()));
  await page.route('**/api/setup/scoring/spread', r => r.fulfill({ json: { records: 705, scores: [[0, 705]], touches: [], sampled: false } }));
  await page.goto('/setup/scoring');
  await expect(page.locator('main .btn.primary:visible')).toHaveCount(1);
  await shot(page, '08g-scoring-empty', false);
  await page.unroute('**/api/setup/scoring/spread');
  await page.unroute('**/api/setup/scoring');
});

test('a figure hidden from a role takes what it is worked out from into account: the panel says what still shows, See it as shows a real record, and what hides with it says so', async ({ page }) => {
  test.skip(phone(), 'Set once, at a computer');
  try {
    await page.goto('/setup/objects/opportunity?field=amount');
    await panel(page).getByRole('radiogroup', { name: 'Sales', exact: true }).getByRole('radio', { name: 'Hidden' }).click();
    // Amount is summed from its products: Sales still sees them, and may hide them in the same save.
    const leak = panel(page).locator('.nf3-leak');
    await expect(leak).toContainText('Sales still sees');
    await expect(panel(page).getByRole('switch', { name: 'Hide them from Sales too' })).not.toBeChecked();
    // See it as stands at the top of the panel, and draws a real record as Sales is given it.
    const seeAs = panel(page).getByRole('radiogroup', { name: 'See it as' });
    await expect(seeAs).toBeInViewport();
    await seeAs.getByRole('radio', { name: 'Sales' }).click();
    const preview = panel(page).getByRole('region', { name: 'Preview' });
    await expect(preview.locator('.sa3-h b')).not.toBeEmpty();
    await expect(preview.locator('li', { hasText: 'Amount' }).first()).toContainText(/after Save/i);
    await panel(page).getByRole('button', { name: 'Save', exact: true }).click();
    // Saved before the page is left: leaving sooner would cancel the save.
    await expect(page.getByText('Saved “Amount”')).toBeVisible();
    // What is worked out from Amount hides with it, and every screen says so.
    await page.goto('/setup/objects/opportunity');
    await expect(page.locator('.fl li', { hasText: 'Expected revenue' }).locator('.c-hid')).toContainText('Sales with Amount');
    await page.goto('/setup/objects/opportunity?field=expected_revenue');
    await expect(panel(page).locator('.nf3-acc li', { hasText: 'Sales' }).first()).toContainText('with Amount');
    await page.goto('/setup/access');
    await expect(page.getByRole('button', { name: /^Sales, Opportunities: / })).toHaveAttribute('aria-label', /Expected revenue \(with Amount\) hidden/);
  } finally {
    await page.request.patch('/api/setup/access/fields/opportunity/amount', { data: { roles: { sales: '' } } });
    await settle(page);
  }
});

test('a new field lands in the section its maker picks, drawn on the page as it is made', async ({ page }) => {
  await page.goto('/setup/objects/account?field=new');
  await panel(page).getByRole('radio', { name: 'Checkbox', exact: true }).click();
  const label = unique('Has a loading dock');
  await panel(page).getByRole('textbox', { name: 'Label', exact: true }).fill(label);
  const sections = panel(page).getByRole('radiogroup', { name: 'Which section it goes in' }).getByRole('radio');
  await expect(sections.first()).toHaveAttribute('aria-checked', 'true');
  await sections.nth(1).click();
  await expect(sections.nth(1)).toContainText(label);
  await panel(page).getByRole('button', { name: 'Add field' }).click();
  await expect(page.locator('.fl').getByRole('button', { name: label, exact: true })).toBeVisible();
  const account = (await page.request.get('/api/catalog').then(r => r.json())).objects.find((o: { name: string }) => o.name === 'account');
  const made = account.fields.find((f: { label: string }) => f.label === label);
  expect(account.sections[1].fields).toContain(made.name);
  expect(account.sections[0].fields).not.toContain(made.name);
  await page.request.delete(`/api/setup/fields/account/${made.name}`);
});
