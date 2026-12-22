import { Page, expect, test } from '@playwright/test';
import { shot, unique } from './kit';

/** Requests the page made that failed, but those a test fails on purpose. */
function failures(page: Page) {
  const failed: string[] = [];
  page.on('response', r => { if (r.status() >= 400 && r.url().includes('/api/') && r.request().method() !== 'POST') failed.push(`${r.status()} ${r.url()}`); });
  return failed;
}
const sideways = (page: Page) => page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
const post = async (page: Page, url: string, data: unknown) => {
  const r = await page.request.post(url, { data });
  expect(r.ok(), await r.text()).toBe(true);
  return r.json();
};

test('the queue is cleared by keys: one merged, one not the same, which never comes back', async ({ page }) => {
  const failed = failures(page);
  await page.goto('/duplicates');
  const pick = page.locator('.sp');
  await expect(pick).toBeVisible();
  await expect(page.locator('.dq-why')).toBeVisible();
  expect(await sideways(page)).toBeLessThanOrEqual(0);
  // Which stays is one choice of two, the chosen one marked.
  await expect(page.locator('.sp-pick input[type=radio]')).toHaveCount(2);
  await expect(page.locator('.sp-pick input:checked')).toHaveCount(1);
  await expect(page.locator('.sp-h.stays .sp-stay')).toHaveText('This one stays');
  await expect(page.locator('.sp-h:not(.stays) .sp-keep')).toHaveText('Keep this one instead');
  // The record as it will be is on the screen before Merge, each value marked with where it comes from.
  const result = page.getByRole('region', { name: 'As it will be' });
  await expect(result).toBeVisible();
  expect(await result.locator('.sp-mark').count()).toBeGreaterThan(0);
  // Carla's two addresses differ: the one at her hospital is the address, and the other is kept too.
  const email = result.locator('dl>div').filter({ hasText: 'Email' });
  await expect(email.locator('.sp-a')).toContainText('carla.mendes@stanneshospital.example');
  await expect(email.locator('.sp-too')).toContainText('Kept as another address');
  await expect(email.locator('.sp-too')).toContainText('cmendes@fastmail.example');
  // What the merge lets go is said where one looks: the other title, struck under the one that stays keeps, with why it may be the one to take.
  await expect(result.locator('dl>div').filter({ hasText: 'Title' }).locator('.sp-lost s')).toHaveText('Dietary manager');
  await expect(result.locator('dl>div').filter({ hasText: 'Title' }).locator('.sp-rather')).toHaveText(/^changed last, in record [12]$/);
  // The result is the whole picture: the two side by side wait behind one press.
  await expect(page.locator('.sp-v')).toHaveCount(0);
  // What hangs on a record is named at a computer; on a phone its chips are marks and counts, and a press names them.
  const chip = page.locator('.sp-hg').first();
  if (await chip.count()) {
    await expect(chip.locator('.sp-hl')).toBeVisible();
    await expect(chip.locator('.sp-hl')).not.toBeEmpty();
  }
  await shot(page, '34-same-queue');
  await page.getByRole('button', { name: 'Compare all fields' }).click();
  await expect(page.locator('.sp-v').first()).toBeVisible();
  // A row a field: the two values side by side at either width, on one line each.
  const sides = await page.evaluate(() => [...document.querySelectorAll('.sp>.sp-l:not(.sp-corner)')].map(l => {
    const [a, b] = [l.nextElementSibling!, l.nextElementSibling!.nextElementSibling!].map(x => x.getBoundingClientRect());
    return Math.abs(a.top - b.top) < 1 && a.right <= b.left + 1 ? true : `${l.textContent} ${l.nextElementSibling!.outerHTML.slice(0, 300)} ${[a.top, b.top, a.right, b.left]}`;
  }));
  expect(sides.length).toBeGreaterThan(2);
  expect(sides.every(x => x === true), JSON.stringify(sides)).toBe(true);
  const talls = await page.evaluate(() => [...document.querySelectorAll('.sp-v .sp-x')].filter(x => x.scrollHeight >= 30).map(x => `${x.scrollHeight} ${x.outerHTML.slice(0, 300)}`));
  expect(talls.length, JSON.stringify(talls)).toBe(0);
  await shot(page, '34-same-compare');
  const figures = async () => (await page.request.get('/api/same/figures')).json();
  const waiting = async () => (await figures()).waiting as number;
  const before = await waiting();
  // Every pair the month found is in one of the tally's parts: answering one moves it from waiting, never out of the sum.
  const sum = (f: any) => f.merged_by_rules + f.merged_by_people + f.kept_apart + f.waiting;
  const all = sum(await figures()), apart = (await figures()).kept_apart;

  await page.getByRole('button', { name: 'Keyboard shortcuts' }).click();
  await expect(page.getByText('Not the same', { exact: true }).last()).toBeVisible();
  await shot(page, '34-same-queue-keys', false);
  await page.keyboard.press('Escape');
  const hrefs = () => page.evaluate(() => [...document.querySelectorAll('.sp-name')].map(a => a.getAttribute('href')!).join());
  const first = await hrefs();
  // M asks first, saying which stays and which goes into it; M again merges.
  await page.keyboard.press('m');
  await expect(page.getByRole('button', { name: /^Keep .+ into it/ })).toBeVisible();
  await page.keyboard.press('m');
  await expect(page.getByText(/^Merged into/)).toBeVisible();
  await expect.poll(waiting).toBeLessThan(before);
  // The next pair once it is drawn whole: between the two, the pair in hand has no records on the screen.
  await expect.poll(async () => { const h = await hrefs(); return h.split(',').length === 2 && h !== first; }).toBe(true);
  const current = await page.evaluate(() => [...document.querySelectorAll('.sp-name')].map(a => a.getAttribute('href')!.split('/').pop()));
  const after = await waiting();
  // The merge's own reload is done before the next answer.
  await expect(page.getByRole('button', { name: /^Not the same/ })).toBeEnabled();
  await page.keyboard.press('n');
  await expect(page.getByText('Not the same: they won’t be paired again')).toBeVisible();
  await expect.poll(waiting).toBe(after - 1);
  await expect.poll(async () => (await figures()).kept_apart).toBe(apart + 1);
  expect(sum(await figures())).toBe(all);

  // A change to either, which runs the rules again, does not pair them again.
  const [a, b] = current.map(Number);
  const obj = await page.evaluate(() => document.querySelector('.sp-name')!.getAttribute('href')!.split('/')[2]);
  const rec = await (await page.request.get(`/api/records/${obj}/${b}`)).json();
  expect((await page.request.patch(`/api/records/${obj}/${b}`, { data: { values: { description: 'Checked by hand.' }, was: { description: rec.description ?? null } } })).ok()).toBe(true);
  for (let more = true; more; ) more = (await post(page, '/api/work', {})).more;
  const groups = (await (await page.request.get('/api/same/pairs?limit=100')).json()).groups as { pairs: { records: number[] }[] }[];
  expect(groups.flatMap(g => g.pairs).some(p => p.records.includes(a) && p.records.includes(b))).toBe(false);
  expect(await sideways(page)).toBeLessThanOrEqual(0);
  expect(failed).toEqual([]);
});

test('a rule made of chips is swept over what is here and fills the queue; a rule switched off', async ({ page }) => {
  const failed = failures(page);
  const site = `https://www.harvest${Date.now() % 1000000}farms.example`;
  const made = [];
  for (const [first, last] of [['Ada', 'Brook'], ['Ruth', 'Calder']]) made.push(await post(page, '/api/records/lead', { values: { first_name: first, last_name: last, company: `${first}’s Farm`, website: site } }));
  await page.goto('/setup/duplicates');
  await expect(page.locator('.sm-fig')).toBeVisible();
  await expect(page.getByRole('switch', { name: 'Same email is on' }).first()).toBeVisible();
  expect(await sideways(page)).toBeLessThanOrEqual(0);

  await page.getByRole('button', { name: 'New rule', exact: true }).click();
  const form = page.getByRole('form', { name: 'New rule' });
  await form.getByRole('combobox', { name: 'Records' }).selectOption('lead');
  await form.getByRole('combobox', { name: 'Field 1' }).selectOption({ label: 'Website' });
  await expect(form.getByRole('combobox', { name: 'How 1' })).toHaveValue('domain');
  await expect(form.getByRole('textbox', { name: 'Name' })).toHaveValue('Same website');
  // Merging by itself is greyed, and the picture says why.
  await expect(form.locator('label.sr-opt').filter({ hasText: 'Merges by itself' })).toContainText('Only an email, on a lead or a contact, merges by itself');
  const name = unique('Same website');
  await form.getByRole('textbox', { name: 'Name' }).fill(name);
  await form.locator('label.sr-opt').filter({ hasText: 'Asks a person' }).click();
  await shot(page, '34-same-rule-new');
  await form.getByRole('button', { name: 'Save rule' }).click();
  await expect(form).toBeHidden();
  const rule = page.getByRole('region', { name: 'Leads' }).locator('.sr-list>li').filter({ hasText: name });
  await expect(rule).toBeVisible();
  // The sweep runs while the page is open, and what it finds waits in the queue.
  await expect(rule.locator('.sr-guard b')).toBeVisible({ timeout: 20_000 });
  await expect.poll(async () => ((await (await page.request.get('/api/same/pairs?object=lead&limit=100')).json()).groups as { pairs: { rule: string }[] }[]).flatMap(g => g.pairs).some(p => p.rule === name), { timeout: 20_000 }).toBe(true);

  // Off: its switch says so, and it stays.
  await rule.getByRole('switch').click();
  await expect(page.getByText(`${name} is off`)).toBeVisible();
  const rules = (await (await page.request.get('/api/same/rules')).json()).rules as { id: number; object: string; name: string; is_active: boolean }[];
  const mine = rules.find(r => r.object === 'lead' && r.name === name)!;
  expect(mine.is_active).toBe(false);
  // A rule the CRM came with is switched off, never removed: it has no Remove.
  const standard = page.locator('.sr-list>li').filter({ hasText: 'Same phone' }).first();
  await standard.locator('.sr-t').click();
  await expect(page.getByRole('button', { name: 'Remove' })).toHaveCount(0);
  await page.getByRole('button', { name: 'Cancel' }).click();
  expect(failed).toEqual([]);
  await page.request.delete(`/api/same/rules/${mine.id}`);
  for (const r of made) await page.request.delete(`/api/records/lead/${r.id}`);
});
