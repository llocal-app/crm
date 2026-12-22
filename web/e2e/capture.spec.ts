import { Locator, Page, expect, test } from '@playwright/test';
import { clear, flat, frozen, shot, unique } from './kit';

// Activity capture, as the demo's owner has it: Setup's rules (the company's domains, what is
// never captured, the role addresses that aren't sales, removing what the rules leave out), the
// From outside list with its three acts, Not sales on a timeline, and a Zoom guest guessed by
// name confirmed. What a test makes it makes on records of its own, and removes; the rules and
// a person's own are put back as they were.

frozen();

const box = 'maya@alderwoodkitchen.example';
/** The work a minute would bring, done now a slice at a time until what is waited for is there. */
async function work(page: Page, there: () => Promise<boolean>) {
  for (let i = 0, idle = 0; i < 150 && idle < 20; i++) {
    const more = (await page.request.post('/api/work', { data: {} }).then(r => r.json())).more;
    if (await there()) return;
    if (!more) { idle++; await page.waitForTimeout(200); }
  }
}
/** Every request a page made that failed: none may. */
function watch(page: Page) {
  const failed: string[] = [];
  page.on('response', r => { if (r.status() >= 400 && !r.url().includes('/_llocal/')) failed.push(`${r.status()} ${r.request().method()} ${r.url()}`); });
  return failed;
}
const mine: [string, number][] = [];
async function make(page: Page, object: string, values: Record<string, unknown>) {
  const r = await page.request.post(`/api/records/${object}`, { data: { values } });
  expect(r.ok(), await r.text()).toBe(true);
  const made = await r.json();
  mine.push([object, made.id]);
  return made as { id: number; name: string };
}
/** A line of the From outside list, by who it is with. */
const row = (page: Page, who: string) => page.getByRole('list', { name: 'From outside, not filed' }).locator('li.uf-row', { hasText: who });
/** On a phone a photograph is of the window: what it is named for is brought under the shell's bar first. */
const frame = async (page: Page, what: Locator) => { };

test.beforeEach(({ page }) => page.setDefaultTimeout(15_000));
test.afterEach(async ({ page }) => {
  for (const [object, id] of mine.splice(0).reverse()) await page.request.delete(`/api/records/${object}/${id}`);
});

test('From outside: a stranger’s mail filed to a record, one made a lead, and one not sales with its sender never captured again', async ({ page }) => {
  test.setTimeout(90_000);
  const failed = watch(page);
  const was = await page.request.get('/api/capture/mine').then(r => r.json());
  const stranger = `rosa.marin@${unique('greenleaf').toLowerCase()}catering.example`;
  try {
    // Home says what waits, in one line that opens the list.
    await page.goto('/');
    const home = page.locator('a.h3-out');
    await expect(home).toContainText('From outside');
    await expect(home.locator('app-count')).toHaveText('2');
    await frame(page, home);
    await shot(page, 'capture-home', false);
    await home.click();
    await expect(page).toHaveURL(/\/unfiled$/);
    // A third stranger writes while the list is open: it arrives in its place, held.
    await expect(page.getByRole('heading', { level: 1 })).toHaveText('From outside');
    await expect(row(page, 'Jordan Pike')).toContainText('Quote for a restaurant fit-out');
    await expect(row(page, 'Jordan Pike')).toContainText(/Goes in \d+ days/);
    await expect(row(page, 'Following up from the trade show')).toContainText('stays until filed');
    expect((await page.request.post('/api/practice/mail', { data: { to: box, from: stranger, name: 'Rosa Marin', subject: 'Our catering kitchen', text: 'Hello, could someone call me about a new catering kitchen?' } })).status()).toBe(204);
    await work(page, async () => (await page.request.get('/api/unfiled').then(r => r.text())).includes('Rosa Marin'));
    await expect(row(page, 'Rosa Marin')).toContainText('Our catering kitchen');
    await expect(page.locator('.btn.primary:visible')).toHaveCount(0);
    await flat(page);
    await shot(page, 'capture-unfiled');

    // Filed to a record of the test's own: it leaves the list, and the record it went to is one press away.
    const chen = await make(page, 'account', { name: unique('Chen Hospitality') });
    await row(page, 'Following up from the trade show').getByRole('button', { name: 'File' }).click();
    const dialog = page.getByRole('dialog');
    await dialog.getByRole('combobox').fill(chen.name.slice(0, 10));
    await dialog.getByRole('option', { name: new RegExp(chen.name) }).click();
    await expect(row(page, 'Following up from the trade show')).toHaveCount(0);
    const filed = page.locator('li.uf-row.done', { hasText: `Filed to ${chen.name}` });
    await expect(filed.getByRole('link', { name: 'Open' })).toHaveAttribute('href', `/o/account/${chen.id}`);
    expect(await page.request.get(`/api/records/account/${chen.id}/timeline`).then(r => r.text())).toContain('Following up from the trade show');

    // Made a lead, which it is then on.
    await row(page, 'Jordan Pike').getByRole('button', { name: 'Add as a lead' }).click();
    const made = page.locator('li.uf-row.done', { hasText: 'Jordan Pike is a lead now' });
    await expect(made).toBeVisible();
    const lead = Number((await made.getByRole('link', { name: 'Open' }).getAttribute('href'))!.split('/').pop());
    mine.push(['lead', lead]);
    const jordan = await page.request.get(`/api/records/lead/${lead}`).then(r => r.json());
    expect([jordan.last_name, jordan.email, jordan.company]).toEqual(['Pike', 'jordan@pikebuilders.example', 'Pikebuilders']);

    // Not sales, asked how far: just this, or its sender never again.
    const not = row(page, 'Rosa Marin').getByRole('button', { name: 'Not sales' });
    await not.click();
    const menu = page.getByRole('menu', { name: 'Not sales' });
    await expect(menu.getByRole('menuitem', { name: 'Just this' })).toBeVisible();
    await expect(menu.getByRole('menuitem', { name: `And never from ${stranger}` })).toBeVisible();
    await clear(page, not);
    await shot(page, 'capture-not-sales-menu', false, true);
    await menu.getByRole('menuitem', { name: `And never from ${stranger}` }).click();
    await expect(page.locator('li.uf-row.done', { hasText: `Nothing from ${stranger} is captured again` })).toBeVisible();
    await expect(row(page, 'Rosa Marin')).toHaveCount(0);
    expect((await page.request.get('/api/capture/mine').then(r => r.json())).never).toContain(stranger);
    // Gone for good: written again, it is not captured.
    expect((await page.request.post('/api/practice/mail', { data: { to: box, from: stranger, name: 'Rosa Marin', subject: 'Following up', text: 'Did my note reach you?' } })).status()).toBe(204);
    await work(page, async () => false);
    expect(await page.request.get('/api/unfiled').then(r => r.text())).not.toContain('Rosa Marin');
    await flat(page);
    await shot(page, 'capture-unfiled-done');
    // With nothing left, the list says so, with the way to what is captured.
    await page.reload();
    await expect(page.locator('app-state')).toContainText('Nothing from outside waits to be filed.');
    await expect(page.getByRole('link', { name: 'What is captured' })).toHaveAttribute('href', '/connections');
    await shot(page, 'capture-unfiled-empty');
    expect(failed).toEqual([]);
  } finally {
    await page.request.put('/api/capture/mine', { data: { addresses: was.addresses, never: was.never } });
  }
});
