import { BrowserContext, expect, Page, test } from '@playwright/test';
import { hold, phone, shot, unique } from './kit';

/** Setup home's rows each end at the grid's edge: no hole, however many tiles. */
async function filled(page: Page) {
  const gaps = await page.locator('.su').evaluate(su => {
    const right = su.getBoundingClientRect().right, rows = new Map<number, number>();
    for (const t of su.querySelectorAll('.su-t')) { const r = t.getBoundingClientRect(); rows.set(Math.round(r.top), Math.max(rows.get(Math.round(r.top)) ?? 0, r.right)); }
    return [...rows.values()].filter(r => right - r > 2).length;
  });
  expect(gaps, 'a row of Setup home that leaves a hole').toBe(0);
}

// Setup as pictures an Admin can work in: the cockpit; a pipeline built stage by stage, and a
// record's path that follows it; a threshold dragged in lead scoring, the counts moving
// before anything is saved; a form whose preview follows what is edited; the week's hours
// dragged; the audit trail's diffs; and what is removed, in one place.

const people = ['Maya Okafor', 'Tom Lindqvist', 'Sam Idowu', 'Luis Ortega', 'Priya Shah'];
const as = (context: BrowserContext, name: string) =>
  context.addCookies([{ name: 'llocal_dev_as', value: String(people.indexOf(name)), url: test.info().project.use.baseURL! }]);
const json = (page: Page, path: string) => page.request.get(path).then(r => r.json());
/** One of Setup home's tiles, by its section's name. */
const tile = (page: Page, name: string) => page.locator('.su-t', { has: page.getByRole('link', { name, exact: true }) });

test('Setup’s home is a cockpit: what needs the Admin, each tile says where its section stands, and the one search finds any setting', async ({ page }) => {
  const release = await hold(page, /\/api\/setup\/(storage|access|pipelines|scoring|forms|company|audit|flows)/);
  await page.goto('/setup');
  await expect(page.locator('.su-t [role=status]').first()).toBeVisible();
  await shot(page, '08a-setup-loading', false);
  await release();
  // The demo's cases come in through a practice mailbox, and its possible duplicates wait for a person: the two things that need the Admin.
  const waiting = (await json(page, '/api/same/figures')).waiting;
  const needs = page.getByRole('list', { name: 'Needs you' }).getByRole('listitem');
  await expect(needs).toHaveCount(2);
  await expect(needs.filter({ hasText: 'Support has no real mailbox' }).getByRole('link', { name: 'Connect a mailbox' })).toHaveAttribute('href', '/connections');
  await expect(needs.filter({ hasText: `${waiting} possible duplicates wait` }).getByRole('link', { name: 'Open Duplicates in Sales' })).toHaveAttribute('href', '/duplicates');
  await expect(page.locator('.allok')).toHaveCount(0);
  // Each pipeline's columns are its open stages, as tall as what is in them now, the count on each.
  const sales = (await json(page, '/api/setup/pipelines/opportunity'))[0];
  const open = sales.stages.filter((s: { is_active: boolean; category: string }) => s.is_active && s.category === 'open');
  const shape = page.locator('.su-pl', { hasText: 'Sales' });
  await expect(shape.locator('.su-cols small')).toHaveText(open.map((s: { open: number }) => String(s.open)));
  await expect(shape).toContainText(`${open.reduce((n: number, s: { open: number }) => n + s.open, 0)} open`);
  // The flows that ship are six, all off; the leads fall into three bands that add up.
  await expect(tile(page, 'Flows').locator('.su-n')).toContainText('0 on');
  await expect(tile(page, 'Lead scoring').locator('.su-n b')).toHaveCount(3);
  const bands = (await tile(page, 'Lead scoring').locator('.su-n b').allInnerTexts()).map(Number);
  const leads = (await json(page, '/api/records/lead?totals=')).count;
  expect(bands.reduce((a, b) => a + b, 0)).toBe(leads);
  await expect(tile(page, 'Company')).toContainText('Mountain Time');
  // Every object Object Manager lists is counted and drawn here, the six core ones named under their tiles.
  const listed = (await json(page, '/api/catalog')).objects.filter((o: { kind: string }) => o.kind === 'record' || o.kind === 'detail');
  const om = tile(page, 'Object Manager');
  await expect(om.locator('.su-n')).toContainText(`${listed.length} objects`);
  await expect(om.locator('.su-six small')).toHaveText(['Leads', 'Contacts', 'Accounts', 'Opportunities', 'Cases', 'Campaigns']);
  await expect(om.locator('.su-objs .su-om')).toHaveCount(listed.length - 6);
  await expect(tile(page, 'Flows').locator('.su-n')).toContainText('12 off');
  await expect(page.locator('main input[type=search]')).toHaveCount(0);
  await filled(page);
  await shot(page, '08a-setup');
  // Two tiles more, as other sections will bring, still leave no hole.
  await page.locator('.su').evaluate(su => { for (const n of [0, 1]) su.append(su.querySelector(':scope > .su-t:not(.wide4)')!.cloneNode(true)); });
  await filled(page);
  await page.reload();
  await expect(needs).toHaveCount(2);

  // One search box: the shell's. It finds a setting by its name, or by the word Salesforce uses for it.
  if (phone()) await page.getByRole('button', { name: 'Search', exact: true }).click();
  const field = page.getByRole('combobox', { name: /Search everything/ });
  for (const [typed, place] of [['workflow rules', 'Flows'], ['validation rules', 'Rules'], ['business hours', 'Business hours'], ['outbound mess', 'Addresses to call']]) {
    await field.fill('');
    await field.pressSequentially(typed);
    await expect(page.getByRole('option', { name: new RegExp(place) }).first()).toBeVisible();
  }
  await shot(page, '08a-setup-find', false);
  await page.keyboard.press('Enter');
  await expect(page).toHaveURL(/\/setup\/api$/);

  // A tile that could not be read says so, and offers to try again.
  await page.route('**/api/setup/storage', r => r.abort());
  await page.goto('/setup');
  await expect(tile(page, 'Storage').getByRole('button', { name: 'Try again' })).toBeVisible();
  await shot(page, '08a-setup-failed', false);
  await page.unroute('**/api/setup/storage');
});

test('Object Manager: a field reads as a sentence under its columns, moves with the arrow keys, and the sections are drawn as the page', async ({ page }) => {
  await page.goto('/setup/objects/opportunity');
  const row = (name: string) => page.locator('.fl li', { has: page.getByRole('button', { name, exact: true }) });
  await expect(row('Close date')).toContainText('Date');
  if (!phone()) {
    await expect(page.locator('.fl-head')).toHaveText(/Field\s*Required\s*Unique\s*History\s*Hidden from/);
    await expect(row('Closed reason')).toContainText('from Closed Lost');
    // Lost to only reminds at Closed Lost, as Pipelines draws it, and the list says so in the same words.
    await expect(row('Lost to')).toContainText('reminder at Closed Lost');
    await expect(row('Lost to')).not.toContainText('from Closed Lost');
    // Each field's API name stands in its row, and a press copies it.
    await expect(row('Close date').locator('.api')).toHaveText('close_date');
    // A field's place is its place on the record's page: the arrow keys on its grip move it there, saved at once.
    const names = () => page.locator('.fl .name').allInnerTexts();
    const before = await names(), at = before.indexOf('Next step');
    await row('Next step').getByRole('button', { name: /Move Next step/ }).focus();
    await page.keyboard.press('ArrowUp');
    await expect(page.getByText('Moved “Next step”')).toBeVisible();
    await expect.poll(async () => (await names()).indexOf('Next step')).toBe(at - 1);
    await page.getByRole('button', { name: 'Undo' }).click();
    await expect.poll(async () => (await names()).indexOf('Next step')).toBe(at);
  }
  // The count is the Fields tab's own: as many as it lists, whichever tab is open.
  const fieldsListed = String(await page.locator('.fl .name').count());
  await expect(page.locator('.om-tabs a').first().locator('.count')).toHaveText(fieldsListed);
  await expect(page.locator('.om-head')).not.toContainText(/\d+ fields/);
  await shot(page, '08b-fields');
  // The box over the fields finds one by a word of its label or of its API name.
  const find = page.getByRole('searchbox', { name: 'Find a field' });
  await find.fill('close_date');
  await expect(page.locator('.fl .name')).toHaveText(['Close date']);
  await find.fill('reason');
  await expect(page.locator('.fl .name')).toHaveText(['Closed reason']);
  await find.fill('zzz');
  await expect(page.locator('.fl-none')).toHaveText('No field matches “zzz”');
  await shot(page, '08b-fields-find', false);
  await find.fill('');
  await page.goto('/setup/objects/opportunity?tab=sections');
  await expect(page.locator('.sec-g .sf').first()).toBeVisible();
  // Two to a row, as a record's page shows them; one to a row on a phone.
  const [a, b] = await Promise.all([page.locator('.sec-g .sf').nth(0).boundingBox(), page.locator('.sec-g .sf').nth(1).boundingBox()]);
  expect(phone() ? b!.y > a!.y : Math.abs(b!.y - a!.y) < 2 && b!.x > a!.x).toBe(true);
  // What is on no section waits in the dashed tray under the last, counted, each a press to put it on the page.
  const tray = page.locator('.sec.tray');
  await expect(tray).toContainText(/\d+ fields? not on the page/);
  await expect(tray.locator('.chip')).toContainText([/Manual amount/i]);
  await expect(page.locator('.om-tabs a').first().locator('.count')).toHaveText(fieldsListed);
  await shot(page, '08b-sections');
  await page.getByRole('button', { name: /More for the section Details/ }).click();
  await expect(page.getByRole('menuitem', { name: /Remove/ })).toContainText(/\d+ fields leave the page/);
  await page.keyboard.press('Escape');
  await page.goto('/setup/objects/opportunity?tab=columns');
  await expect(page.locator(phone() ? '.cols li' : '.colh li').first()).toBeVisible();
  if (!phone()) await expect(page.locator('.colr')).toHaveCount(3);
  await shot(page, '08b-columns');
});

test('Access: whose records a role reaches stands in its cell, and is set there', async ({ page }) => {
  const was = (await json(page, '/api/setup/access')).objects.find((o: { object: string }) => o.object === 'opportunity').rights.sales;
  try {
    let release = await hold(page, /\/api\/setup\/access/);
    await page.goto('/setup/access');
    await expect(page.locator('.acc-bone')).toBeVisible();
    await shot(page, '08c-access-loading', false);
    await release();
    if (phone()) await page.getByRole('tab', { name: 'Sales' }).click();
    const cell = () => (phone() ? page.locator('.acc-p').getByRole('button', { name: /^Opportunities: / }) : page.getByRole('button', { name: /^Sales, Opportunities: / }));
    await expect(cell()).toHaveAttribute('aria-label', /their own records/i);
    if (!phone()) {
      await expect(page.getByRole('button', { name: /^Manager, Opportunities: / })).toHaveAttribute('aria-label', /their teams’ records/i);
      await expect(page.getByRole('button', { name: /^Support, Accounts: / })).toHaveAttribute('aria-label', /Phone hidden/);
      await expect(page.locator('.c-admin').first()).toContainText('everything, always');
    }
    // What belongs to a record has a row too, under it, saying whose way it follows: no cell to press.
    const quotes = page.locator(phone() ? '.acc-p li.acc-follow' : '.acc-t tr.acc-follow', { hasText: 'Quotes' });
    await expect(quotes).toContainText('as their opportunity');
    await expect(quotes.getByRole('button')).toHaveCount(0);
    await shot(page, '08c-access');
    const heads = () => page.locator('.acc-t thead th[scope=col] > b').evaluateAll(bs => bs.map(b => Math.round(b.getBoundingClientRect().top)));
    const before = phone() ? [] : await heads();
    await cell().click();
    // The cell being set is marked, the menu is titled with its role and object, and the matrix keeps its shape beside it.
    await expect(page.locator('.cpop:popover-open').getByRole('heading', { name: 'Sales · Opportunities' })).toBeVisible();
    await expect(phone() ? cell() : cell().locator('xpath=..')).toHaveClass(/editing/);
    if (!phone()) {
      expect(new Set(await heads()).size).toBe(1);
      expect(await heads()).toEqual(before);
    }
    await shot(page, '08c-access-level', false);
    await page.getByRole('menuitem', { name: 'See everyone’s, change only their own', exact: true }).click();
    await expect(cell()).toHaveAttribute('aria-label', /A colleague’s: see\./);
    await expect.poll(async () => (await json(page, '/api/setup/access')).objects.find((o: { object: string }) => o.object === 'opportunity').rights.sales.view_all).toBe(true);
    await cell().click();
    await page.getByRole('menuitem', { name: 'Their own', exact: true }).click();
    await expect(cell()).toHaveAttribute('aria-label', /their own records/i);
    // Each face over a role is named, and opens what that person may do; People, a press away, says where roles are given.
    if (!phone()) await expect(page.getByRole('link', { name: 'Sam Idowu' }).first()).toHaveAttribute('href', /^\/setup\/people\/\d+$/);
    await expect(page.getByRole('link', { name: 'People', exact: true })).toHaveAttribute('href', '/setup/people');

    await page.route('**/api/setup/access', r => r.fulfill({ status: 500, body: 'Something went wrong in the CRM. If it keeps failing, its page at llocal shows why.' }));
    await page.goto('/setup/access');
    await expect(page.getByRole('alert')).toContainText('Access didn’t load');
    await expect(page.getByRole('alert')).not.toContainText('Admin');
    await expect(page.getByRole('alert')).toContainText('If it keeps failing, its page at llocal shows why.');
    await expect(page.getByRole('alert')).not.toContainText('log');
    await shot(page, '08c-access-failed', false);
    await page.unroute('**/api/setup/access');
  } finally {
    // Sales' reach on opportunities as it was, set back whatever failed, and the work it queues done.
    await page.request.patch('/api/setup/access/objects/opportunity', { data: { rights: { sales: was } } });
    while ((await (await page.request.post('/api/work', { data: {} })).json()).more);
  }
});

test('a pipeline is built stage by stage on its own path, and a record’s path follows it', async ({ page }) => {
  test.setTimeout(90_000);
  const name = unique('Rentals');
  await page.goto('/setup/pipelines');
  await expect(page.locator('.pp').first()).toBeVisible();
  // Nothing is a dropdown, and every stage is whole at this width: none is clipped and nothing scrolls sideways.
  await expect(page.locator('.pp select')).toHaveCount(0);
  const card = (await page.locator('.pp').first().boundingBox())!;
  for (const seg of await page.locator('.pp').first().locator('.pp-seg').all()) {
    const b = (await seg.boundingBox())!;
    expect(b.x >= card.x && b.x + b.width <= card.x + card.width + 1).toBe(true);
  }
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth)).toBe(true);
  if (!phone()) await expect(page.locator('.pp').first().locator('.pp-z.first')).toHaveText(['Pipeline', 'Best case', 'Commit', 'Closed', 'Not forecast']);
  await shot(page, '08d-pipelines');

  const had = await page.locator('.pp').count();
  await page.getByRole('button', { name: 'New pipeline' }).click();
  await expect(page.locator('.pp')).toHaveCount(had + 1);
  const pipe = page.locator('.pp').last();
  await pipe.getByRole('textbox', { name: /Pipeline \d name/ }).fill(name);
  const stage = (n: number) => pipe.getByRole('textbox', { name: `Stage ${n}`, exact: true });
  await stage(1).fill('Enquiry');
  for (const [n, called] of [[2, 'Site visit'], [3, 'Terms agreed']] as const) {
    await pipe.getByRole('button', { name: `Add a stage to ${name}` }).click();
    // The new stage is drawn before it is typed into: until then that place still holds the row after it.
    await expect(stage(n)).toHaveValue(/^Stage \d+$/);
    await stage(n).fill(called);
  }
  await expect(pipe.locator('.pp-s')).toHaveCount(5);
  // How likely a deal is at a stage: its disc opens a slider.
  await pipe.getByRole('button', { name: /How likely a deal in Site visit/ }).click();
  const slider = page.getByRole('slider', { name: 'How likely, in percent, at Site visit' });
  await slider.focus();
  await page.keyboard.press('ArrowRight');
  await expect(pipe.getByRole('button', { name: /How likely a deal in Site visit is won: 55%/ })).toBeVisible();
  await page.keyboard.press('Escape');
  // What a stage needs hangs under it; its forecast category is the band over it.
  await pipe.getByRole('button', { name: 'More for Terms agreed' }).click();
  await page.getByRole('menuitem', { name: 'Commit', exact: true }).click();
  await pipe.getByRole('button', { name: 'More for Terms agreed' }).click();
  await page.getByRole('menuitem', { name: 'Require a field' }).click();
  await page.getByRole('menuitem', { name: 'Next step', exact: true }).click();
  await expect(pipe.locator('.pp-s').nth(2).locator('.pp-needs')).toContainText('Next step');
  // What was just changed is above the save bar, never under it.
  await pipe.locator('.pp-s').nth(2).locator('.pp-needs').evaluate(el => el.scrollIntoView({ block: 'nearest' }));
  await expect.poll(async () => {
    const need = (await pipe.locator('.pp-s').nth(2).locator('.pp-needs').boundingBox())!, bar = (await page.locator('.savebar').boundingBox())!;
    return need.y + need.height <= bar.y;
  }).toBe(true);
  await shot(page, '08d-pipelines-changed');
  await page.getByRole('button', { name: 'Save', exact: true }).click();
  await expect(page.locator('.savebar')).toBeHidden();
  await expect(page.locator('.pp').last().getByRole('textbox', { name: 'Stage 3', exact: true })).toHaveValue('Terms agreed');

  // A record put on it has its stages as its path, in order, ending Won / Lost.
  const made = (await json(page, '/api/setup/pipelines/opportunity')).find((p: { name: string }) => p.name === name);
  expect(made.stages.map((s: { name: string }) => s.name)).toEqual(['Enquiry', 'Site visit', 'Terms agreed', 'Won', 'Lost']);
  const deal = await page.request.post('/api/records/opportunity', { data: { values: { name: unique('Tent hire'), close_date: '2027-06-30', stage_id: made.stages[0].id } } }).then(r => r.json());
  await page.goto(`/o/opportunity/${deal.id}`);
  await expect(page.getByRole('heading', { level: 1 })).toContainText('Tent hire');
  if (phone()) await expect(page.locator('.pth-mini')).toContainText('Enquiry');
  else await expect(page.locator('.pth .ps')).toHaveText([/Enquiry/, /Site visit/, /Terms agreed/, /Won \/ Lost/]);
  await shot(page, '08d-pipelines-record', false);

  await page.goto('/setup/pipelines');
  if (!phone()) await page.getByRole('tab', { name: 'Cases' }).click();
  else await page.getByRole('tab', { name: 'Cases' }).click();
  await expect(page.locator('.pp-s.c-pending')).toBeVisible();
  // Each "+" stands in the gap between two stages and covers no stage's menu or name.
  const covered = await page.locator('.pp-track').first().evaluate(track => {
    const meets = (a: DOMRect, b: DOMRect) => a.left < b.right && b.left < a.right && a.top < b.bottom && b.top < a.bottom;
    const others = [...track.querySelectorAll<HTMLElement>('.pp-seg button, .pp-seg textarea')].map(e => e.getBoundingClientRect());
    return [...track.querySelectorAll<HTMLElement>('.pp-plus')].filter(p => others.some(o => meets(p.getBoundingClientRect(), o))).length;
  });
  expect(covered).toBe(0);
  await shot(page, '08d-pipelines-cases');
  // It is switched off again, so nothing that follows meets a second pipeline.
  await page.request.put('/api/setup/pipelines', { data: { ...made, is_active: false, stages: made.stages.map(({ open, ...s }: { open: number }) => s) } });
  await page.request.delete(`/api/records/opportunity/${deal.id}`);

  await page.route('**/api/setup/pipelines/*', r => r.fulfill({ status: 500, body: 'Something went wrong in the CRM. If it keeps failing, its page at llocal shows why.' }));
  await page.goto('/setup/pipelines');
  await expect(page.getByRole('alert')).toContainText('Pipelines didn’t load');
  await expect(page.getByRole('alert')).not.toContainText('Admin');
  await shot(page, '08d-pipelines-failed', false);
  await page.unroute('**/api/setup/pipelines/*');
});

test('lead scoring: a threshold dragged on the picture moves the counts before anything is saved, and each rule says how many leads it touches', async ({ page }) => {
  const release = await hold(page, /\/api\/setup\/scoring/);
  await page.goto('/setup/scoring');
  await expect(page.locator('.sc-pic[role=status]')).toBeVisible();
  await shot(page, '08g-scoring-loading', false);
  await release();
  const band = (name: string) => page.locator(`.sc-bands .${name} > b`);
  await expect(page.locator('.sc-bands > .meta')).toContainText('leads');
  const count = async (name: string) => Number((await band(name).innerText()).split(/\s/).at(-1));
  const [hot, warm, cold] = [await count('hot'), await count('warm'), await count('cold')];
  expect(hot + warm + cold).toBe((await json(page, '/api/records/lead?totals=')).count);
  // Every rule is a line with how many leads it touches.
  const spread = await page.request.post('/api/setup/scoring/spread', { data: { rules: (await json(page, '/api/setup/scoring')).rules } }).then(r => r.json());
  await expect(page.locator('.score li').first().locator('.sc-t')).toContainText(`${spread.touches[0]} lead`);
  // Each rule rests as its sentence, in chips, by the labels people see: Lead source is Web; none is a stack of controls.
  await expect(page.locator('.score li').first().locator('.sc-s .rl-c')).toHaveText(/Lead source\s*is\s*Web/);
  await expect(page.locator('.score select, .score app-condition')).toHaveCount(0);
  expect(await page.locator('.score').evaluate(el => [...el.querySelectorAll('*')].filter(e => !(e instanceof HTMLOptionElement) && e.childElementCount === 0).map(e => (e as HTMLInputElement).value ?? e.textContent).join(' '))).not.toMatch(/__c|ISPICKVAL|ISBLANK|CONTAINS\(/);
  await shot(page, '08g-scoring');

  // Warm, dragged down the scores to 25: more leads are warm, fewer cold, and nothing is saved yet.
  const line = page.getByRole('slider', { name: 'Warm begins at' });
  if (phone()) {
    await line.focus();
    for (let i = 0; i < 3; i++) await page.keyboard.press('Shift+ArrowLeft');
  } else {
    const chart = (await page.locator('.sc-chart').boundingBox())!, at = (await line.boundingBox())!, top = Number(await line.getAttribute('aria-valuemax'));
    await page.mouse.move(at.x + at.width / 2, at.y + 60);
    await page.mouse.down();
    await page.mouse.move(chart.x + (25 / top) * chart.width, at.y + 60, { steps: 6 });
    await page.mouse.up();
  }
  await expect(line).toHaveAttribute('aria-valuenow', '25');
  const inBand = spread.scores.filter(([s]: [number, number]) => s >= 25 && s < 70).reduce((n: number, [, c]: [number, number]) => n + c, 0);
  expect(inBand).toBeGreaterThan(warm);
  await expect(band('warm')).toContainText(String(inBand));
  await expect(band('warm').locator('.was')).toHaveText(String(warm));
  await expect(page.locator('.savebar')).toContainText('Not saved');
  expect((await json(page, '/api/setup/scoring')).warm).toBe(40);
  // A rule's points changed: the server works the picture out again from what is on the page.
  const again = page.waitForResponse(r => r.url().endsWith('/api/setup/scoring/spread') && r.request().method() === 'POST');
  await page.getByRole('spinbutton', { name: /Points for/ }).first().fill('60');
  await again;
  await expect(band('hot')).not.toHaveText(String(hot));
  await shot(page, '08g-scoring-changed');
  // Pressed, a rule opens into its chips, one line (wrapping as words do on a phone), every chip the same pill.
  await page.locator('.score li').nth(1).locator('.sc-s').click();
  const chips = page.locator('.score li').nth(1).locator('app-condition .cd-l').first();
  await expect(chips.getByRole('combobox', { name: 'Field 1' }).locator('option:checked')).toHaveText('Title');
  const tops = await chips.locator('select, input').evaluateAll(els => els.map(e => Math.round(e.getBoundingClientRect().top)));
  expect(new Set(tops).size).toBeLessThanOrEqual(phone() ? 2 : 1);
  // A condition written wrong, as a formula: the sentence is under the character it is about, Save stands back and names the rule, and nothing hides under the bar.
  await page.locator('.score li').nth(1).getByRole('button', { name: 'Write a formula' }).click();
  const cond = page.locator('.score li').nth(1).getByRole('textbox', { name: /^When / });
  await cond.fill('titel = "Owner"');
  await expect(page.locator('.score li').nth(1).locator('.fx-says .late')).toContainText('no field');
  await expect(page.locator('.score li').nth(1).locator('.fx-m mark')).toHaveText('t');
  await expect(page.locator('.savebar')).toContainText('Owns the business can’t be read yet');
  await expect(page.locator('.savebar .btn.primary')).toHaveCount(0);
  await expect(page.locator('.savebar').getByRole('button', { name: 'Save' })).toBeDisabled();
  await expect.poll(async () => {
    const said = (await page.locator('.score li').nth(1).locator('.fx-says').boundingBox())!, bar = (await page.locator('.savebar').boundingBox())!;
    return said.y + said.height <= bar.y;
  }).toBe(true);
  // On a phone too, the rule's points and its name stand on one line.
  const [pts, name] = await Promise.all([page.locator('.score li').nth(1).locator('.pts').boundingBox(), page.locator('.score li').nth(1).locator('.sc-n').boundingBox()]);
  expect(Math.abs(pts!.y - name!.y)).toBeLessThan(12);
  await shot(page, '08g-scoring-wrong', false);
  await page.getByRole('button', { name: 'Undo' }).click();
  await expect(band('warm')).toHaveText(String(warm));
  await expect(page.locator('.savebar')).toBeHidden();
});

test('a form is edited beside itself as its visitor will see it, and its link and embed code copy in one press', async ({ page, context }) => {
  await context.grantPermissions(['clipboard-read', 'clipboard-write']).catch(() => undefined);
  const name = unique('Talk to us');
  await page.goto('/setup/forms');
  await page.getByRole('button', { name: 'New form' }).first().click();
  if (phone()) await page.getByRole('tab', { name: 'Preview' }).click();
  const seen = page.locator('.fm-prev app-form-view');
  await expect(seen.locator('label')).toHaveText([/Email \*/]);
  if (phone()) await page.getByRole('tab', { name: 'Edit' }).click();
  await page.getByRole('textbox', { name: 'Name', exact: true }).fill(name);
  for (const more of ['Last name', 'Company']) {
    await page.getByRole('button', { name: 'Field', exact: true }).click();
    await page.getByRole('menuitem', { name: more, exact: true }).click();
  }
  await page.getByRole('switch', { name: 'Company is required' }).check();
  await page.getByRole('textbox', { name: /Consent line/ }).fill('You may write to me about my enquiry.');
  // The last field asked moves up with the arrow keys on its grip.
  await page.getByRole('button', { name: /^Move Company/ }).focus();
  await page.keyboard.press('ArrowUp');
  if (phone()) await page.getByRole('tab', { name: 'Preview' }).click();
  await expect(seen.locator('label')).toHaveText([/Email \*/, /Company \*/, /Last name$/, /You may write to me/]);
  await expect(seen).toContainText('Send');
  await shot(page, '08g-form-new');
  if (phone()) await page.getByRole('tab', { name: 'Edit' }).click();
  await page.getByRole('button', { name: 'Save form' }).click();
  const card = page.locator('.formsl li', { hasText: name });
  await expect(card.locator('app-form-view label').first()).toContainText('Email');
  await card.getByRole('button', { name: 'Copy embed code' }).click();
  await expect(page.getByText('Copied the code')).toBeVisible();
  const saved = (await json(page, '/api/setup/forms')).find((f: { name: string }) => f.name === name);
  const copied = await page.evaluate(() => navigator.clipboard.readText()).catch(() => saved.snippet);
  expect(copied).toBe(saved.snippet);
  expect(copied).toContain('<iframe');
  await card.getByRole('button', { name: 'Copy link' }).click();
  await expect(page.getByText('Copied the link')).toBeVisible();
  // One toast at a time: the newest stands where the last stood.
  await expect(page.locator('.toast').filter({ visible: true })).toHaveCount(1);
  // Every form's miniature is one height, and its fields are cased as the form's fields are: "First name".
  expect(new Set(await page.locator('.fl-mini').evaluateAll(els => els.map(e => Math.round(e.getBoundingClientRect().height)))).size).toBe(1);
  expect((await page.locator('.formsl .fv label').allInnerTexts()).filter(l => /\b[a-z]+ [A-Z][a-z]/.test(l) || /^[A-Z][a-z]+ [A-Z][a-z]+/.test(l))).toEqual([]);
  await shot(page, '08g-forms');
  // The visitor's own page asks the same, in the same order.
  const real = await page.request.get(saved.link).then(r => r.text());
  expect(real.indexOf('Company')).toBeLessThan(real.indexOf('Last name'));
  expect(real).toContain('You may write to me about my enquiry.');
  // A visitor sends it: the lead has an owner (the form's maker, Maya) and is scored at once, 25 for coming from the web.
  const email = `${unique('wren')}@juniper.example`.toLowerCase();
  expect((await page.request.post(saved.link, { form: { email, company: 'Juniper Catering', last_name: 'Wren', consent: 'true' } })).status()).toBe(200);
  const lead = (await json(page, `/api/records/lead?scope=all&fields=score,owner_id&filter=${encodeURIComponent(JSON.stringify([{ field: 'email', op: '=', value: email }]))}`)).records[0];
  expect(lead['owner_id.name']).toBe('Maya Okafor');
  expect(lead.score).toBe(25);
  await page.request.delete(`/api/records/lead/${lead.id}`);
  await page.request.patch(`/api/setup/forms/${saved.id}`, { data: { ...saved, is_active: false } });
});

test('the company’s hours are a week to read at a glance and to drag; its currency and time zone are picked by name', async ({ page }) => {
  await page.goto('/setup/company');
  await expect(page.getByRole('combobox', { name: /Currency/ })).toHaveValue('USD');
  await expect(page.getByRole('combobox', { name: /Currency/ }).locator('option:checked')).toHaveText('USD · US Dollar ($)');
  await expect(page.getByRole('combobox', { name: /Time zone/ }).locator('option:checked')).toHaveText('Denver · Mountain Time');
  await expect(page.locator('.co-now')).toHaveText(/^\d{1,2}:\d\d [AP]M now$/);
  const day = (d: string) => page.locator('.wk-day', { hasText: d });
  await expect(day('Mon').locator('.wk-t')).toHaveText('9 AM – 5 PM');
  await expect(day('Sat').locator('.wk-t')).toHaveText('Closed');
  await shot(page, '08e-company');
  // An end moves a quarter of an hour with an arrow key.
  await page.getByRole('slider', { name: 'Monday opens' }).focus();
  await page.keyboard.press('ArrowLeft');
  await page.keyboard.press('ArrowLeft');
  await expect(day('Mon').locator('.wk-t')).toHaveText('8:30 AM – 5 PM');
  // The bar is dragged whole: Tuesday, two hours later.
  const bar = (await day('Tue').locator('.wk-bar').boundingBox())!, track = (await day('Tue').locator('.wk-track').boundingBox())!;
  await page.mouse.move(bar.x + bar.width / 2, bar.y + bar.height / 2);
  await page.mouse.down();
  await page.mouse.move(bar.x + bar.width / 2 + (track.width * 2) / 24, bar.y + bar.height / 2, { steps: 5 });
  await page.mouse.up();
  await expect(day('Tue').locator('.wk-t')).toHaveText('11 AM – 7 PM');
  // A closed day opens with a press on its track.
  await page.getByRole('button', { name: 'Open Saturday' }).click();
  await expect(day('Sat').locator('.wk-t')).toHaveText('9 AM – 5 PM');
  await expect(page.locator('.co[aria-label=Hours] .field-label')).toContainText('48.5h a week');
  await expect(page.locator('.savebar')).toContainText('Not saved');
  await shot(page, '08e-company-changed');
  // One day's hours go to every working day in one press.
  await page.getByRole('button', { name: 'The same hours on every working day as Monday' }).click();
  await expect(day('Thu').locator('.wk-t')).toHaveText('8:30 AM – 5 PM');
  await expect(day('Sat').locator('.wk-t')).toHaveText('8:30 AM – 5 PM');
  await page.getByRole('button', { name: 'Undo' }).click();
  await expect(day('Tue').locator('.wk-t')).toHaveText('9 AM – 5 PM');
  await expect(page.locator('.savebar')).toBeHidden();

  await page.route('**/api/setup/company', r => r.fulfill({ status: 500, body: 'Something went wrong in the CRM. If it keeps failing, its page at llocal shows why.' }));
  await page.goto('/setup/company');
  await expect(page.getByRole('alert')).toContainText('didn’t load');
  await expect(page.getByRole('alert')).not.toContainText('Admin');
  await shot(page, '08e-company-failed', false);
  await page.unroute('**/api/setup/company');
});

test('storage is one picture; the audit trail shows what changed as a diff; what is removed is in one place; About says its version', async ({ page, context }) => {
  let release = await hold(page, /\/api\/setup\/storage/);
  await page.goto('/setup/storage');
  await expect(page.locator('.stores[role=status] .store')).toHaveCount(2);
  await shot(page, '08f-storage-loading', false);
  await release();
  await expect(page.locator('.store-o li').first()).toBeVisible();
  const counted = (await page.locator('.store-o b').allInnerTexts()).map(t => Number(t.replace(/,/g, '')));
  expect(counted).toEqual([...counted].sort((a, b) => b - a));
  expect(counted[0]).toBe((await json(page, '/api/records/opportunity?totals=')).count);
  // Every object is counted: the quotes and the price book too, not only the six tiles.
  await expect(page.locator('.store-o')).toContainText('Quotes');
  await expect(page.locator('.store-o')).toContainText('Price Books');
  await shot(page, '08f-storage');
  const real = await json(page, '/api/setup/storage');
  await page.route('**/api/setup/storage', r => r.fulfill({ json: { ...real, room_bytes: Math.round((real.database_bytes + real.files_bytes) / 0.88) } }));
  await page.goto('/setup/storage');
  await expect(page.locator('.store-warn')).toContainText('Nearly full');
  await expect(page.locator('.store-warn').getByRole('link', { name: /A larger plan/ })).toBeVisible();
  await shot(page, '08f-storage-near');
  await page.unroute('**/api/setup/storage');

  // A change made now is a sentence with what changed from what to what.
  const label = unique('Territory'), renamed = 'Sales ' + label.toLowerCase();
  const made = await page.request.post('/api/setup/fields', { data: { object: 'account', label, type: 'text' } }).then(r => r.json());
  await page.request.patch(`/api/setup/fields/account/${made.name}`, { data: { label: renamed } });
  const viewer = (await json(page, '/api/setup/access')).objects.find((o: { object: string }) => o.object === 'case').rights.viewer;
  try {
    await page.request.patch('/api/setup/access/objects/case', { data: { rights: { viewer: { read: true, create: true, edit: false, delete: false, view_all: false, modify_all: false } } } });
    await page.goto('/setup/audit');
    const line = page.locator('.audit > li', { hasText: renamed }).first();
    // An event is one line; what it changed from and to waits behind a press.
    await expect(line.locator('.was')).toHaveCount(0);
    // Its own line is measured: another test's long label may wrap a line of its own on a phone.
    expect(await line.locator('.au-t').evaluate(e => e.getBoundingClientRect().height)).toBeLessThan(phone() ? 80 : 34);
    await line.getByRole('button', { name: /^What changed/ }).click();
    await expect(line.locator('.was')).toHaveText(label);
    // Every line names who made it, beside the face, even where one person made every change.
    await expect(line.locator('.au-t > p')).toHaveText(/^Maya Okafor changed/);
    await expect(line.locator('.av')).toBeVisible();
    const rights = page.locator('.audit > li', { hasText: 'Cases' }).filter({ hasText: 'Access' }).filter({ has: page.getByRole('button', { name: /^What changed/ }) }).first();
    await rights.getByRole('button', { name: /^What changed/ }).click();
    await expect(rights.locator('.au-d .steps').first()).toBeVisible();
    await expect(rights).toContainText('Viewer');
    // A setting moved there and back within a minute by one person is one line.
    await expect(page.locator('.audit > li', { hasText: 'Opportunities' }).filter({ hasText: 'and back' }).first()).toBeVisible();
    await expect(page.locator('.au-day').first()).toHaveText('Today');
    await page.getByRole('combobox', { name: 'Which part of Setup' }).selectOption({ label: 'Access' });
    await expect(page.locator('.audit > li', { hasText: renamed })).toHaveCount(0);
    await page.getByRole('button', { name: 'Only Maya Okafor' }).click();
    await expect(rights).toBeVisible();
    await page.getByRole('combobox', { name: 'When' }).selectOption({ label: 'Today' });
    await expect(rights).toBeVisible();
    await page.getByRole('combobox', { name: 'When' }).selectOption({ label: 'Any time' });
    await page.getByRole('combobox', { name: 'Which part of Setup' }).selectOption({ label: 'All of Setup' });
    // A field removed long ago is named in words, never by the name its column has; a field moved on its page says where, never a position.
    // A list a day: a run that crosses midnight has two.
    await expect(page.locator('.audit').filter({ hasText: '__c' })).toHaveCount(0);
    await expect(page.locator('.audit').filter({ hasText: / · \d+\b/ })).toHaveCount(0);
    await expect(page.locator('.audit').filter({ hasText: ', after ' })).toHaveCount(0);
    await shot(page, '08g-audit');
  } finally {
    await page.request.patch('/api/setup/access/objects/case', { data: { rights: { viewer } } });
    while ((await (await page.request.post('/api/work', { data: {} })).json()).more);
  }

  // Removed: the records of the Recycle Bin, and Setup's own fields and objects, as two tabs of one page.
  const gone = await page.request.post('/api/records/account', { data: { values: { name: unique('Larkspur Bakery') } } }).then(r => r.json());
  await page.request.delete(`/api/records/account/${gone.id}`);
  await page.request.delete(`/api/setup/fields/account/${made.name}`);
  await page.goto('/setup/bin');
  const row = page.locator('.rmlist li', { hasText: gone.name });
  await expect(row).toBeVisible();
  await shot(page, '08h-removed-records');
  await row.getByRole('button', { name: /Restore/ }).click();
  await expect(row).toBeHidden();
  expect((await page.request.get(`/api/records/account/${gone.id}`)).status()).toBe(200);
  await page.getByRole('link', { name: /Fields and objects/ }).click();
  await expect(page.locator('.rmlist li', { hasText: renamed })).toContainText('Goes');
  await page.request.delete(`/api/records/account/${gone.id}`);

  await page.goto('/setup/about');
  await expect(page.locator('.about-l div', { hasText: 'Version' }).locator('dd')).toHaveText(/^\d+\.\d+\.\d+( · built [A-Z][a-z]{2} \d{1,2}, \d{4})?( · [0-9a-f]{7})?$/);
  await expect(page.locator('.about-l div', { hasText: 'Built on' })).toContainText(/kit v\d/);
  await shot(page, '08h-about');
  await as(context, 'Maya Okafor');
});

test('no page of Setup scrolls sideways, and each can be walked with the keyboard to a control whose focus shows', async ({ page }) => {
  test.setTimeout(90_000);
  const flow = (await json(page, '/api/setup/flows'))[0].id;
  for (const path of ['/setup', '/setup/objects/opportunity', '/setup/objects/opportunity?tab=sections', '/setup/objects/opportunity?tab=rules', '/setup/access', '/setup/pipelines', '/setup/company', '/setup/storage',
    '/setup/audit', '/setup/scoring', '/setup/forms', '/setup/bin', '/setup/about', '/setup/flows', `/setup/flows/${flow}`, '/setup/flows/new', '/setup/flows/work', '/setup/api', '/setup/api/in', '/setup/api/keys']) {
    await page.goto(path);
    await expect(page.locator('main h1, main .fw-name').first()).toBeVisible();
    await page.waitForLoadState('networkidle');
    expect(await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth), path).toBeLessThanOrEqual(0);
    // Tab reaches something inside the page, and what has focus is ringed, tinted or outlined.
    await page.locator('main').focus();
    let shown = false;
    for (let i = 0; i < 6 && !shown; i++) {
      await page.keyboard.press('Tab');
      shown = await page.evaluate(() => {
        const el = document.activeElement as HTMLElement | null;
        if (!el || !el.closest('main')) return false;
        const seen = (x: Element) => { const c = getComputedStyle(x); return (c.outlineStyle !== 'none' && parseFloat(c.outlineWidth) > 0) || c.boxShadow !== 'none'; };
        return seen(el) || !!el.closest('li, .su-t, .fw-card, label, .field') && [el.closest('li, .su-t, .fw-card, label, .field')!].some(seen);
      });
    }
    expect(shown, path).toBe(true);
  }
});

test('every tab, every place under More and every tile of Setup leads to a page that is there, in the shell’s order', async ({ page }) => {
  test.setTimeout(90_000);
  await page.goto('/setup');
  await expect(page.locator('.su-t').first()).toBeVisible();
  const links = new Set<string>();
  if (phone()) {
    for (const a of await page.locator('.dock a').all()) links.add((await a.getAttribute('href'))!);
    await page.locator('.dock').getByRole('button', { name: 'More' }).click();
    for (const a of await page.locator('.cpop:popover-open a[role=menuitem]').all()) links.add((await a.getAttribute('href'))!);
    await page.keyboard.press('Escape');
  } else {
    await expect(page.locator('.top-b .otab:not(.om)')).toHaveText(['Home', 'Object Manager', 'Flows', 'Pipelines', 'Access', 'Connections', 'Import']);
    for (const a of await page.locator('.top-b a.otab').all()) links.add((await a.getAttribute('href'))!);
    await page.locator('.top-b').getByRole('button', { name: 'More' }).click();
    const more = page.locator('.cpop:popover-open a[role=menuitem]');
    await expect(more.last()).toHaveText('Recycle Bin');
    await expect(more.last()).toHaveAttribute('href', '/setup/bin');
    for (const a of await more.all()) links.add((await a.getAttribute('href'))!);
    await page.keyboard.press('Escape');
  }
  for (const a of await page.locator('.su-t h2 a').all()) links.add((await a.getAttribute('href'))!);
  expect(links.size).toBeGreaterThan(10);
  // One name for where removed things wait, on every page of Setup.
  await expect(page.locator('main')).not.toContainText(/\bRemoved\b/);
  for (const link of links) {
    await page.goto(link);
    await expect(page.locator('main h1').first(), link).toBeVisible();
    await expect(page.locator('main'), link).not.toContainText('There’s nothing at this address');
    await expect(page.locator('main'), link).not.toContainText(/\bRemoved\b/);
  }
});
