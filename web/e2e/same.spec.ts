import { BrowserContext, Page, expect, test } from '@playwright/test';
import { hold, phone, shot, unique } from './kit';

// The same record twice: the warning as a person types, a rule that blocks, the queue cleared
// by keys, a merge from a record's menu with a value flipped, undo from the toast and from the
// record, a rule made of chips and swept, a rule switched off, and a pair kept from someone
// who may not read it. Every new page: no sideways scroll, no failed request.

const people = ['Maya Okafor', 'Tom Lindqvist', 'Sam Idowu', 'Luis Ortega', 'Priya Shah'];
const as = (context: BrowserContext, name: string) =>
  context.addCookies([{ name: 'llocal_dev_as', value: String(people.indexOf(name)), url: test.info().project.use.baseURL! }]);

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

test('what waits is one number everywhere, a group of pairs one decision: the queue, the bell, the rules and Setup', async ({ page, context }) => {
  for (const who of ['Maya Okafor', 'Luis Ortega']) {
    await as(context, who);
    const groups = ((await (await page.request.get('/api/same/pairs?limit=100')).json()).groups as unknown[]).length;
    expect((await (await page.request.get('/api/same/figures')).json()).waiting, who).toBe(groups);
    await page.goto('/duplicates');
    await expect(page.locator('h1', { hasText: 'Duplicates' })).toBeVisible();
    if (groups) await expect(page.locator('.dq-head app-count')).toHaveText(String(groups));
    // The list is one row a decision: a group of three records is one row that says so.
    if (groups && !phone()) {
      await expect(page.locator('.dq-list > li')).toHaveCount(groups);
      const many = ((await (await page.request.get('/api/same/pairs?limit=100')).json()).groups as { records: unknown[] }[]).find(g => g.records.length > 2);
      if (many) await expect(page.locator('.dq-list > li').filter({ hasText: `${many.records.length} records` })).toHaveCount(1);
    }
    await page.goto('/');
    await expect(async () => {
      await page.locator('button.bell').click();
      await expect(page.locator('.bellpop')).toBeVisible({ timeout: 2000 });
    }).toPass();
    if (groups) await expect(page.locator('.bp-dup')).toContainText(groups === 1 ? 'A possible duplicate to check' : `${groups} possible duplicates to check`);
    if (who !== 'Maya Okafor') continue;
    // Photographed here, before any pair is answered: each says the queue's own number.
    await expect(page.locator('.bp-list li').filter({ hasText: 'A rule merged a duplicate into' }).first()).toBeVisible();
    // Only what happened is told: no test's notes, deleted after, linger as mentions.
    await expect(page.locator('.bp-list li').filter({ hasText: /mentioned you \d+ times/ })).toHaveCount(0);
    await shot(page, '34-same-bell', false);
    await page.goto('/setup');
    await expect(page.locator('app-setup-same-tile .sst-w b')).toHaveText(String(groups));
    // The pipelines stand on one line, so their columns share one scale: each as tall as its count.
    const cols = await page.locator('.su-cols > span').evaluateAll(els => els.map(e => [+e.querySelector('small')!.textContent!, e.querySelector('i')!.getBoundingClientRect().height]));
    const [tallest] = [...cols].sort((a, b) => b[0] - a[0]);
    for (const [n, h] of cols) if (n > tallest[0] / 10) expect(Math.abs(h / tallest[1] - n / tallest[0])).toBeLessThan(0.05);
    await page.locator('app-setup-same-tile').scrollIntoViewIfNeeded();
    await shot(page, '34-same-setup-tile', false);
    await expect(page.getByRole('list', { name: 'Needs you' })).toContainText(`${groups} possible duplicates wait`);
    await expect(page.getByText('Nothing needs you')).toHaveCount(0);
    await page.goto('/setup/duplicates');
    await expect(page.locator('.sm-n.waits b')).toHaveText(String(groups));
    await expect(page.getByRole('switch', { name: 'Same email is on' }).first()).toBeVisible();
    await shot(page, '34-same-rules');
  }
});

test('a contact typed with an address already here shows the match, which opens', async ({ page }) => {
  const failed = failures(page);
  await page.goto('/o/contact');
  await page.getByRole('main').getByRole('button', { name: 'New', exact: true }).click();
  const form = page.getByRole('dialog', { name: 'New contact' });
  await form.getByRole('textbox', { name: 'First name' }).fill('Priya');
  await form.getByRole('textbox', { name: 'Last name' }).fill('Nair');
  await form.getByRole('textbox', { name: 'Email' }).fill('Priya.Nair@brightwaterhotelgroup.example');
  const said = form.getByText('Priya Nair is already here: saving merges this into it.');
  await expect(said).toBeVisible();
  // The record it will join, as itself: its name, its account and the address it matched on; and the press says what it does.
  const card = form.locator('.dupe-c');
  await expect(card).toContainText('Priya Nair');
  await expect(card).toContainText('Brightwater Hotel Group');
  await expect(card).toContainText('Priya.Nair@brightwaterhotelgroup.example');
  await expect(form.getByRole('button', { name: 'Save and merge', exact: true })).toBeVisible();
  // The address is at a known account's domain: the account is offered.
  await expect(form.getByText('Works at Brightwater Hotel Group?')).toBeVisible();
  await shot(page, '34-same-typing', false);
  await form.locator('.dupe-c').getByRole('button', { name: 'Open' }).click();
  await expect(form).toBeHidden();
  await expect(page).toHaveURL(/\/o\/contact\/\d+$/);
  await expect(page.getByRole('heading', { level: 1, name: 'Priya Nair' })).toBeVisible();
  expect(failed).toEqual([]);
});

test('a rule that blocks says so under the field, and Save says why it won’t', async ({ page }) => {
  const name = unique('One phone per account');
  const rule = await post(page, '/api/same/rules', { object: 'account', name, action: 'block', parts: [{ fields: ['phone'], how: 'phone' }] });
  try {
    // What is here is swept for the new rule first: then it knows Golden Wok's number.
    for (let more = true; more; ) more = (await post(page, '/api/work', {})).more;
    await page.goto('/o/account');
    await page.getByRole('main').getByRole('button', { name: 'New', exact: true }).click();
    const form = page.getByRole('dialog', { name: 'New account' });
    await form.getByRole('textbox', { name: 'Account name' }).fill('Golden Wok Express');
    await form.getByRole('textbox', { name: 'Phone' }).fill('303.555.0229');
    await expect(form.getByText('Golden Wok has this phone. Accounts can’t share one.')).toBeVisible();
    // The rule that stops it is named where the refusal is, and is a press from the rules.
    await expect(form.getByRole('link', { name: `By the rule “${name}”` })).toHaveAttribute('href', '/setup/duplicates');
    const save = form.getByRole('button', { name: 'Save', exact: true });
    await expect(save).toBeDisabled();
    await expect(save).toHaveAttribute('title', 'One like it is already here');
    // Every way to save is stopped.
    await expect(form.getByRole('button', { name: 'Save and new' })).toBeDisabled();
    await shot(page, '34-same-blocked', false);
    await form.getByRole('textbox', { name: 'Phone' }).fill('303.555.0230');
    await expect(save).toBeEnabled();
    await form.getByRole('button', { name: phone() ? 'Close' : 'Cancel' }).click();
    await expect(form).toBeHidden();
    // Every rule that can stop a save stands on the rules page, under its object, with the mark of one that blocks.
    await page.goto('/setup/duplicates');
    const blocking = page.getByRole('region', { name: 'Accounts' }).locator('li').filter({ hasText: name });
    await expect(blocking.locator('.sr-do.block')).toBeVisible();
    await expect(blocking).toContainText('Blocks the save');
    await blocking.scrollIntoViewIfNeeded();
    await shot(page, '34-same-rules-blocks', false);
  } finally {
    await page.request.delete(`/api/same/rules/${rule.id}`);
  }
});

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
    if (phone()) {
      await expect(chip.locator('.sp-hl')).toBeHidden();
      await chip.click();
    }
    await expect(chip.locator('.sp-hl')).toBeVisible();
    await expect(chip.locator('.sp-hl')).not.toBeEmpty();
    if (phone()) await shot(page, '34-same-named');
    if (phone()) await chip.click();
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

  if (!phone()) {
    await page.getByRole('button', { name: 'Keyboard shortcuts' }).click();
    await expect(page.getByText('Not the same', { exact: true }).last()).toBeVisible();
    await shot(page, '34-same-queue-keys', false);
    await page.keyboard.press('Escape');
  }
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

test('the queue empty, waiting and failed', async ({ page }) => {
  await page.route(/\/api\/same\/pairs(\?|$)/, r => r.fulfill({ json: { groups: [] } }));
  await page.goto('/duplicates');
  await expect(page.getByText('Nothing waits. The rules will put any new pair here.')).toBeVisible();
  await shot(page, '34-same-queue-empty');
  await page.unroute(/\/api\/same\/pairs(\?|$)/);

  const release = await hold(page, /\/api\/same\/pairs(\?|$)/);
  await page.goto('/duplicates');
  await expect(page.getByRole('status', { name: 'Loading' }).first()).toBeVisible();
  await shot(page, '34-same-queue-loading');
  await release();

  await page.route(/\/api\/same\/pairs(\?|$)/, r => r.fulfill({ status: 500, body: 'The queue could not be read.' }));
  await page.goto('/duplicates');
  await expect(page.getByText('The queue could not be read.')).toBeVisible();
  await expect(page.getByRole('button', { name: 'Try again' })).toBeVisible();
  await shot(page, '34-same-queue-failed');
});

test('two picked from a record’s menu merge with the result shown and a value flipped, and the record’s own line undoes it', async ({ page }) => {
  const failed = failures(page);
  const last = unique('Ostrow');
  const one = await post(page, '/api/records/contact', { values: { first_name: 'Lena', last_name: last, title: 'Pastry cook', phone: '(406) 555-0291' } });
  const two = await post(page, '/api/records/contact', { values: { first_name: 'Lena', last_name: last, title: 'Head baker', email: 'lena@sweetgrassbakery.example' } });
  // The older one's title is the newer change, made after the second exists: whatever second each was made in.
  expect((await page.request.patch(`/api/records/contact/${one.id}`, { data: { values: { title: 'Pastry chef' }, was: { title: 'Pastry cook' } } })).ok()).toBe(true);
  await page.goto(`/o/contact/${one.id}`);
  await page.getByRole('button', { name: /^More: / }).click();
  await page.getByRole('menuitem', { name: 'Merge' }).click();
  const dialog = page.getByRole('dialog', { name: 'Merge contacts' });
  await dialog.getByRole('searchbox').fill(`Lena ${last}`);
  await dialog.getByRole('option').filter({ hasText: `Lena ${last}` }).first().click();
  // The older stays, with its own title, until the other's is pressed.
  const flip = dialog.getByRole('button', { name: /^Title: Pastry chef, from 1\. Take the other one/ });
  await flip.click();
  await expect(dialog.getByRole('button', { name: /^Title: Head baker, from 2\. Take the other one/ })).toBeVisible();
  expect(await sideways(page)).toBeLessThanOrEqual(0);
  await shot(page, '34-same-merge', false);
  await dialog.getByRole('button', { name: 'Merge', exact: true }).click();
  await dialog.getByRole('button', { name: `Keep Lena ${last}, merge Lena ${last} into it` }).click();
  await expect(dialog).toBeHidden();
  await expect(page.getByText(/^Merged into/)).toBeVisible();
  await expect(page).toHaveURL(new RegExp(`/o/contact/${one.id}$`));
  // The two had one name: the line names the one absorbed as another of it, and is the one Undo.
  const line = page.locator('app-same-line');
  await expect(line.getByText(`Merged in another Lena ${last}`)).toBeVisible();
  await expect(line).not.toContainText(`Merged in Lena ${last}`);
  // One toast, with its Undo, whichever way the merge was made.
  await expect(page.locator('.toast').getByRole('button', { name: 'Undo' })).toHaveCount(1);
  expect((await (await page.request.get(`/api/records/contact/${one.id}`)).json()).title).toBe('Head baker');
  await expect(page.getByRole('main').getByText('Head baker').first()).toBeVisible();
  await shot(page, '34-same-merged');

  // Undone from the record's line, which says first what an undo can't put back.
  await line.getByRole('button', { name: 'Undo' }).click();
  await expect(page.getByText(/Anything added since stays on the one that stayed/)).toBeVisible();
  await page.getByRole('button', { name: 'Undo the merge' }).click();
  await expect(page.getByText(`“Lena ${last}” is back`)).toBeVisible();
  expect((await page.request.get(`/api/records/contact/${two.id}`)).ok()).toBe(true);
  await expect(line.getByText(/^Merged in/)).toBeHidden();

  // From two ticked in a list there is no line: the toast holds Undo.
  const made = await post(page, '/api/same/merge', { object: 'contact', keep_id: one.id, lose_id: two.id });
  await post(page, `/api/same/merges/${made.merge_id}/undo`, {});
  expect(failed).toEqual([]);
  for (const r of [one, two]) await page.request.delete(`/api/records/contact/${r.id}`);

  // The demo's own merge, Tom's of two days ago: the line, and what an undo says before it is pressed.
  const wok = (await (await page.request.get(`/api/records/account?fields=name&q=${encodeURIComponent('Golden Wok')}&limit=5`)).json()).records.find((r: { name: string }) => r.name === 'Golden Wok');
  await page.goto(`/o/account/${wok.id}`);
  const theirs = page.locator('app-same-line');
  await expect(theirs.getByText('Merged in Golden Wok Restaurant')).toBeVisible();
  await theirs.getByRole('button', { name: 'Undo' }).click();
  await expect(page.getByText(/Anything added since stays on the one that stayed/)).toBeVisible();
  await shot(page, '34-same-undo', false);
  await page.getByRole('button', { name: 'Cancel' }).click();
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

test('every sentence the rule editor can make reads as one', async ({ page }) => {
  test.skip(phone(), 'the words are the same at either width');
  // Every object, way to compare and field, each drawn for two frames before it is read: a few
  // hundred sentences, which take most of a minute when the machine is busy.
  test.setTimeout(90_000);
  await page.goto('/setup/duplicates');
  await page.getByRole('button', { name: 'New rule', exact: true }).click();
  const form = page.getByRole('form', { name: 'New rule' });
  await expect(form).toBeVisible();
  // Each object, each way to compare, each field that way allows: the sentence the editor reads.
  const said: string[] = await form.evaluate(async f => {
    const tick = () => new Promise(r => requestAnimationFrame(() => requestAnimationFrame(r)));
    const pick = async (label: string, value: string) => {
      const s = f.querySelector<HTMLSelectElement>(`select[aria-label="${label}"]`)!;
      s.value = value;
      s.dispatchEvent(new Event('change'));
      await tick();
    };
    const out: string[] = [];
    for (const o of [...f.querySelector<HTMLSelectElement>('select[aria-label="Records"]')!.options].map(x => x.value)) {
      await pick('Records', o);
      for (const how of [...f.querySelector<HTMLSelectElement>('select[aria-label="How 1"]')!.options].map(x => x.value)) {
        await pick('How 1', how);
        for (const field of [...f.querySelector<HTMLSelectElement>('select[aria-label="Field 1"]')!.options].filter(x => !x.disabled).map(x => x.value)) {
          await pick('Field 1', field);
          await pick('How 1', how);
          const line = f.querySelector('.sr-line')!;
          const text = [...line.children].filter(c => c.tagName !== 'BUTTON').map(c => (c instanceof HTMLSelectElement ? c.selectedOptions[0]?.text ?? '' : c.querySelectorAll('select').length ? [...c.querySelectorAll('select')].map(s => s.selectedOptions[0]?.text).join(' ') : c.textContent ?? '').trim()).filter(Boolean).join(' ');
          out.push(text);
        }
      }
    }
    return out;
  });
  expect(said.length).toBeGreaterThan(50);
  const grammar = /^Two [a-z][a-z ]* are the same when their \S.* (?:is the same (?:address|number|name|company name|[a-z][A-Za-z ]*)|is at the same domain|is the same)$/;
  expect(said.filter(s => !grammar.test(s))).toEqual([]);
  // A lookup compared exactly names what it points at (the object's own word, as the company wrote it); a company's name is a name.
  expect(said.filter(s => / is the same company$/.test(s))).toEqual([]);
  expect(said).toContain('Two contacts are the same when their Account is the same account');
});

test('someone who may not read a record of a pair never sees the pair', async ({ page, context }) => {
  await as(context, 'Luis Ortega');
  const failed = failures(page);
  const groups = (await (await page.request.get('/api/same/pairs?limit=100')).json()).groups as { records: { _object: string }[] }[];
  expect(groups.some(g => g.records.some(r => r._object === 'lead'))).toBe(false);
  await page.goto('/duplicates');
  await expect(page.locator('h1', { hasText: 'Duplicates' })).toBeVisible();
  await expect(page.getByText('Ingrid Holm')).toHaveCount(0);
  expect(await sideways(page)).toBeLessThanOrEqual(0);
  expect(failed).toEqual([]);
});

test('the bell offers what waits, and a rule’s own merge is undone from its line; Setup and search lead here', async ({ page }) => {
  const failed = failures(page);
  const places = (await (await page.request.get('/api/search?q=dedupe')).json()).go as { name: string; kind: string }[];
  expect(places.some(p => p.kind === 'page' && p.name === 'duplicates')).toBe(true);
  expect(((await (await page.request.get('/api/search?q=matching')).json()).go as { name: string }[]).some(p => p.name === 'duplicates')).toBe(true);

  await page.goto('/setup');
  const tile = page.locator('app-setup-same-tile');
  await expect(tile.getByText(/^\d+ on$/)).toBeVisible();

  expect((await (await page.request.get('/api/same/figures')).json()).waiting).toBeGreaterThan(0);
  await page.goto('/');
  // The bell's panel comes in once the page is idle: until then its button is a stand-in.
  await expect(async () => {
    await page.locator('button.bell').click();
    await expect(page.getByRole('link', { name: /possible duplicates? to check/i })).toBeVisible({ timeout: 2000 });
  }).toPass();
  const line = page.locator('.bp-list li').filter({ hasText: 'A rule merged a duplicate into' }).first();
  await expect(line).toBeVisible();
  await line.getByRole('button', { name: 'Undo' }).click();
  await expect(page.getByText('Merge undone: both are back')).toBeVisible();
  await expect(page.locator('.bp-list li').filter({ hasText: 'A rule merged a duplicate into Theo Marsh' })).toHaveCount(0);
  const wait = page.getByRole('link', { name: /possible duplicates? to check/i });
  if (!(await wait.isVisible())) await page.locator('button.bell').click();
  await wait.click();
  await expect(page).toHaveURL(/\/duplicates$/);
  expect(failed).toEqual([]);
});
