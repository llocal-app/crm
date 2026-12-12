import { expect, Page, test } from '@playwright/test';
import { phone, shot, unique } from './kit';

// API and webhooks, as an Admin wiring the CRM to something outside: calls out with their log,
// a paused address started again and every change of an object sent; an address that takes
// data in, made from a pasted sample and tried before it is saved, shown once, and what arrived
// at it; and a key for a machine, shown once, used, and revoked. What a test makes it removes.

/** What the server answers, at the address a company's CRM has rather than the test's own. */
async function atItsAddress(page: Page, match: string) {
  await page.route(match, async r => {
    if (r.request().method() !== 'POST') return r.fallback();
    const got = await r.fetch();
    await r.fulfill({ response: got, body: (await got.text()).replace(/http:\/\/(127\.0\.0\.1|localhost):\d+/g, 'https://crm.alderwoodkitchen.example') });
  });
}
const ago = (minutes: number) => new Date(Date.now() - minutes * 60_000).toISOString();
const json = (page: Page, path: string) => page.request.get(path).then(r => r.json());

/** No sideways scroll, measured against the page's own width. */
async function fits(page: Page) {
  expect(await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)).toBeLessThanOrEqual(0);
}

test('calls out: how each address stands, its log with Resend, a paused one started again, and every change of an object sent', async ({ page }) => {
  const hooks = [
    { id: 71, name: 'Warehouse', url: 'https://hooks.example.com', is_active: true, created_at: ago(9000), used_by: 2, called_at: ago(4), waiting: 1, sends: ['lead', 'account'] },
    { id: 72, name: 'Billing', url: 'https://billing.example.com', is_active: true, created_at: ago(9000), used_by: 1, called_at: ago(30), call_error: 'Billing answered 503, not a success.', failing_since: ago(1500), paused_at: ago(30), waiting: 3, sends: [] },
  ];
  const calls = [
    { id: 9, ref: '812.0', about: 'Send leads to Warehouse', flow_run_id: 812, flow_id: 3, record_id: null, state: 'waiting', tries: 2, status: 503, error: 'Warehouse answered 503, not a success.', created_at: ago(20), tried_at: ago(6), next_at: new Date(Date.now() + 24 * 60_000).toISOString() },
    { id: 8, ref: '811.0', about: 'Send leads to Warehouse', flow_run_id: 811, flow_id: 3, record_id: null, state: 'sent', tries: 1, status: 204, created_at: ago(64), tried_at: ago(64), next_at: null },
    { id: 7, ref: '790.0', about: 'Send accounts to Warehouse', flow_run_id: 790, flow_id: 4, record_id: null, state: 'failed', tries: 1, status: 404, error: 'Warehouse answered 404, not a success.', created_at: ago(300), tried_at: ago(300), next_at: null },
  ];
  const asked: string[] = [];
  await page.route('**/api/setup/webhooks', r => r.fulfill({ json: hooks }));
  await page.route('**/api/setup/webhooks/*/deliveries*', r => r.fulfill({ json: r.request().url().includes('/72/') ? [{ ...calls[0], id: 20, ref: '900.0', about: 'Charge on won deals', state: 'held', tries: 5, next_at: null }] : calls }));
  await page.route(/\/api\/setup\/(deliveries\/\d+\/resend|webhooks\/\d+\/(start|changes))$/, r => {
    const path = new URL(r.request().url()).pathname;
    asked.push(path);
    // Started again, the address is no longer paused, and what was held goes.
    if (path.endsWith('/start')) Object.assign(hooks[1], { paused_at: undefined, failing_since: undefined, call_error: undefined, called_at: ago(0), waiting: 0 });
    return r.fulfill({ status: path.endsWith('changes') ? 200 : 204, json: { flows: [9] } });
  });
  await page.goto('/setup/api');
  await expect(page.getByRole('heading', { name: 'API and webhooks' })).toBeVisible();
  const warehouse = page.locator('.ox-l > li', { hasText: 'Warehouse' }), billing = page.locator('.ox-l > li', { hasText: 'Billing' });
  await expect(warehouse.locator('.lnk')).toHaveClass(/ok/);
  await expect(warehouse).toContainText('1 call waits');
  await expect(warehouse.locator('.ox-sends .chip')).toHaveText(['Leads', 'Accounts']);
  await expect(billing).toContainText(/Paused .*: it failed for a day/);
  // The paused address is what needs the Admin: Start again is the one filled button.
  await expect(page.locator('main .btn.primary:visible')).toHaveText(['Start again']);
  await fits(page);
  await shot(page, 'hooks-out');

  await warehouse.getByRole('button', { name: /^Warehouse/ }).click();
  const log = warehouse.locator('.ox-log li');
  await expect(log).toHaveCount(3);
  await expect(log.nth(0)).toContainText(/Next try .* · 2 tries/);
  await expect(log.nth(1)).toContainText('Answered 204');
  await expect(log.nth(2)).toContainText('Warehouse answered 404, not a success.');
  // A call waiting to be tried again goes by itself: only the others have Resend.
  await expect(log.nth(0).getByRole('button', { name: 'Resend' })).toHaveCount(0);
  await fits(page);
  await shot(page, 'hooks-out-log');
  await log.nth(2).getByRole('button', { name: 'Resend' }).click();
  await expect(page.getByText('Sent again')).toBeVisible();

  await billing.getByRole('button', { name: 'Start again' }).click();
  await expect(page.getByText('“Billing” is called again')).toBeVisible();
  await warehouse.getByRole('button', { name: 'Send changes' }).click();
  const pick = warehouse.getByRole('group', { name: 'Send changes' });
  await expect(pick.getByRole('checkbox', { name: 'Leads' })).toHaveCount(0);
  await pick.getByRole('checkbox', { name: 'Contacts' }).click();
  await expect(pick.getByRole('checkbox', { name: 'Contacts' })).toHaveAttribute('aria-checked', 'true');
  await fits(page);
  await shot(page, 'hooks-out-send');
  await pick.getByRole('button', { name: 'Send their changes' }).click();
  await expect(page.getByText('Their changes go to “Warehouse” from now on')).toBeVisible();
  expect(asked).toEqual(['/api/setup/deliveries/7/resend', '/api/setup/webhooks/72/start', '/api/setup/webhooks/71/changes']);
});

test('addresses in: made from a pasted sample, tried before it is saved, shown once, posted to, and what arrived', async ({ page }) => {
  test.setTimeout(90_000);
  const name = unique('Website orders');
  await page.goto('/setup/api/in');
  const none = (await json(page, '/api/setup/inbound')).length === 0;
  if (none) {
    await expect(page.getByRole('heading', { name: 'No addresses in yet' })).toBeVisible();
    await shot(page, 'hooks-in-empty');
  }
  await page.getByRole('button', { name: 'New address' }).first().click();
  await page.getByRole('textbox', { name: 'Name' }).fill(name);
  await page.getByRole('combobox', { name: 'Writes', exact: true }).selectOption({ label: 'Leads' });
  await expect(page.getByRole('radio', { name: 'Make or change' })).toHaveAttribute('aria-checked', 'true');
  await page.getByRole('combobox', { name: /^Finds the record by/ }).selectOption({ label: 'Email' });
  const email = "kim.lee@initech.example";
  await page.getByRole('textbox', { name: /^What it sends/ }).fill(JSON.stringify({ order: 1182, email, company: 'Initech', last_name: 'Lee', first_name: 'Kim' }, null, 1));
  // What the sample names that the lead has is mapped by itself; the Admin adds a value it always gets.
  const rows = page.locator('.ox-m');
  await expect(rows).toHaveCount(4);
  await page.getByRole('button', { name: 'Field', exact: true }).click();
  await rows.nth(4).getByRole('combobox', { name: 'Field' }).selectOption({ label: 'Lead source' });
  await rows.nth(4).getByRole('combobox', { name: 'From' }).selectOption({ label: 'Always the value…' });
  await rows.nth(4).getByRole('textbox', { name: 'Value' }).fill('Web');
  await page.getByRole('button', { name: 'Try', exact: true }).click();
  const trial = page.getByRole('region', { name: 'What the sample would write' });
  await expect(trial).toContainText('It would make a lead');
  await expect(trial.locator('dt')).toHaveText(['Email', 'Company', 'Last name', 'First name', 'Lead source']);
  await expect(page.locator('main .btn.primary:visible')).toHaveText(['Save address']);
  await fits(page);
  await shot(page, 'hooks-in-trial');

  await atItsAddress(page, '**/api/setup/inbound');
  await page.getByRole('button', { name: 'Save address' }).click();
  const once = page.getByRole('region', { name: 'Its address, shown this once' });
  const address = await once.getByRole('textbox').inputValue();
  expect(address).toMatch(/\/in\/[\w-]{30,}$/);
  await expect(page.locator('main .btn.primary:visible')).toHaveText(['Copy']);
  await shot(page, 'hooks-in-shown');
  await once.getByRole('button', { name: 'Done' }).click();
  await expect(page.getByRole('main')).not.toContainText(address);

  const posted = await page.request.post(new URL(address).pathname, { data: { order: 1182, email, company: 'Initech', last_name: 'Lee', first_name: 'Kim' } });
  expect(posted.status()).toBe(200);
  const made = (await posted.json()) as { outcome: string; id: number };
  expect(made.outcome).toBe('made');
  expect((await page.request.post(new URL(address).pathname, { data: { order: 1183, company: 'Nobody' } })).status()).toBe(400);
  await page.reload();
  const row = page.locator('.ox-l > li', { hasText: name });
  await expect(row).toContainText('Makes or changes leads by Email');
  await expect(row).toContainText('1 made today');
  await expect(row).toContainText('1 refused today');
  await row.getByRole('button', { name: new RegExp(`^${name}`) }).click();
  const lines = row.locator('.ox-log li');
  await expect(lines).toHaveCount(2);
  await expect(lines.nth(0)).toContainText('Refused');
  await expect(lines.nth(0)).toContainText('What arrived says nothing that finds the record to change.');
  await expect(lines.nth(1).getByRole('link', { name: /Kim Lee/ })).toBeVisible();
  await fits(page);
  await shot(page, 'hooks-in-log');

  await row.getByRole('button', { name: `Remove ${name}` }).click();
  await row.getByRole('button', { name: 'Remove', exact: true }).click();
  await expect(page.locator('.ox-l > li', { hasText: name })).toHaveCount(0);
  await page.request.delete(`/api/records/lead/${made.id}`);
});

test('keys: one made for a machine and shown once, used through the API, and revoked', async ({ page }) => {
  const name = unique('Warehouse system');
  await page.goto('/setup/api/keys');
  if ((await json(page, '/api/setup/keys')).length === 0) {
    await expect(page.getByRole('heading', { name: 'No keys yet' })).toBeVisible();
    await shot(page, 'hooks-keys-empty');
  }
  await page.getByRole('button', { name: 'New key' }).first().click();
  await page.getByRole('textbox', { name: 'The machine that uses it' }).fill(name);
  await page.getByRole('combobox', { name: /^Its access/ }).selectOption({ label: 'Viewer' });
  await atItsAddress(page, '**/api/setup/keys');
  await page.getByRole('button', { name: 'Make the key' }).click();
  const once = page.getByRole('region', { name: 'Its key, shown this once' });
  const key = await once.getByRole('textbox').inputValue();
  expect(key).toMatch(/^crm_[\w-]{30,}$/);
  await expect(once).toContainText('https://crm.alderwoodkitchen.example/api/v1');
  await fits(page);
  await shot(page, 'hooks-keys-shown');
  await once.getByRole('button', { name: 'Done' }).click();
  const row = page.locator('.ox-l > li', { hasText: name });
  await expect(row).toContainText('Never used');
  await expect(row.locator('code')).toHaveText(`…${key.slice(-4)}`);

  const asked = await page.request.get('/api/v1/records/lead?limit=1', { headers: { Authorization: `Bearer ${key}` } });
  expect(asked.status()).toBe(200);
  expect((await page.request.post('/api/v1/records/lead', { headers: { Authorization: `Bearer ${key}` }, data: { values: { last_name: 'No' } } })).status()).toBe(403);
  await page.reload();
  await expect(row).toContainText(/Used /);
  await fits(page);
  await shot(page, 'hooks-keys');

  await row.getByRole('button', { name: `Revoke ${name}` }).click();
  await expect(row).toContainText('The machine using it stops at once.');
  await row.getByRole('button', { name: 'Revoke', exact: true }).click();
  await expect(page.locator('.ox-l > li', { hasText: name })).toHaveCount(0);
  expect((await page.request.get('/api/v1/records/lead?limit=1', { headers: { Authorization: `Bearer ${key}` } })).status()).toBe(401);
  if (phone()) return;
  // An agent's secret is shown once at the page its answer opened: a code already used says so.
  await page.goto('/setup/api/keys?shown=0123456789abcdef0123456789abcdef');
  await expect(page.getByRole('alert')).toContainText('It was shown already, or half an hour passed');
});
