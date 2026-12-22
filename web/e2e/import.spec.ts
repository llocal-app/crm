import { Locator, Page, expect, test } from '@playwright/test';
import { flat, hold, phone, quietly, shot, unique, wordless } from './kit';
import { at, filled, part, step, whole } from './move';
import { zip } from './zip';

// The move, as an Admin takes it with no help: a small bundle from the drop through its
// mapping (one stage to fix), a trial, the move, the check and Undo, with one track across
// every screen and every figure agreeing with the last; a sheet whose rows are people already
// here; an upload cut off and carried on; what is refused; and Export.

const lines = (rows: object[]) => rows.map(r => JSON.stringify(r)).join('\n') + '\n';

/**
 * A width's own words: as they are in a photograph, marked by the width otherwise, so that the second width's run in the same CRM
 * meets nothing the first left (a source's kept mapping, an object or a field the first made, which stay).
 */
const ours = (word: string) => (process.env['SHOTS'] ? word : `${word} ${test.info().project.name.slice(0, 1)}`);

function bundle(source: string, mail: (who: string) => string, made = { visit: 'Visit', visits: 'Visits', region: 'Region' }) {
  // A field whose name there is a field's here is matched to it: the Data Export's own Region is Region__c.
  const region = made.region === 'Region' ? 'Region__c' : `${made.region.replace(/\W+/g, '_')}__c`;
  return zip({
    'manifest.json': JSON.stringify({
      version: 1, source, name: 'Salesforce',
      users: [{ id: 'u1', name: 'Tom Lindqvist', email: 'tom@alderwoodkitchen.example' }, { id: 'u2', name: 'Erin Voss', email: 'erin@granite.example' }],
      objects: [
        { name: 'Account', count: 3, fields: [{ name: 'Name', type: 'text' }, { name: 'Industry', type: 'picklist', values: ['Hospitality', 'Retail'] }, { name: 'AnnualRevenue', type: 'currency' },
          { name: region, label: made.region, type: 'picklist', values: ['North', 'South'], is_custom: true }] },
        { name: 'Contact', count: 3, fields: [{ name: 'FirstName', type: 'text' }, { name: 'LastName', type: 'text' }, { name: 'Email', type: 'email' }, { name: 'AccountId', type: 'lookup', lookup: 'Account' }] },
        { name: 'Opportunity', count: 3, fields: [{ name: 'Name', type: 'text' }, { name: 'Amount', type: 'currency' }, { name: 'CloseDate', type: 'date' }, { name: 'StageName', type: 'stage' },
          { name: 'AccountId', type: 'lookup', lookup: 'Account' }] },
        { name: 'Visit__c', label: made.visit, plural_label: made.visits, count: 2, is_custom: true, fields: [{ name: 'Name', type: 'text' }, { name: 'Visited__c', label: 'Visited', type: 'date', is_custom: true },
          { name: 'Account__c', label: 'Account', type: 'lookup', lookup: 'Account', is_custom: true }] },
        { name: 'Task', count: 2, becomes: 'activity', fields: [{ name: 'Subject', type: 'text' }, { name: 'Type', type: 'picklist' }, { name: 'Description', type: 'long_text' },
          { name: 'ActivityDate', type: 'datetime' }, { name: 'WhoId', type: 'lookup', lookup: '*' }] },
      ],
      pipelines: [{ object: 'Opportunity', field: 'StageName', name: 'Sales', stages: [{ name: 'Prospecting', category: 'open' }, { name: 'Site Survey', category: 'open' }, { name: 'Closed Won', category: 'won' }] }],
      automations: [{ name: 'Big deal alert', kind: 'flow', object: 'Opportunity', does: 'Mails the owner’s manager when a deal over $50,000 is made.' },
        { name: 'Pipeline by rep', kind: 'report', does: 'Sums open deals by owner and stage.' }],
    }),
    'objects/Account.ndjson': lines([
      { id: '001A', fields: { Name: 'Granite Works', Industry: 'Retail', AnnualRevenue: 2500000, [region]: 'North' }, owner: 'u1', created_at: '2024-03-11T09:00:00Z' },
      { id: '001B', fields: { Name: 'Lakeside Diner', Industry: 'Hospitality', AnnualRevenue: 640000.5, [region]: 'South' }, owner: 'u2' },
      { id: '001C', fields: { Name: 'Harbor Grill', Industry: 'Hospitality', [region]: 'South' }, owner: 'u1' },
    ]),
    'objects/Contact.ndjson': lines([
      { id: '003A', fields: { FirstName: 'Lou', LastName: 'Park', Email: mail('lou') }, refs: { AccountId: '001A' }, owner: 'u1' },
      { id: '003B', fields: { FirstName: 'Ines', LastName: 'Moreau', Email: mail('ines') }, refs: { AccountId: '001B' }, owner: 'u2' },
      { id: '003C', fields: { FirstName: 'Lou', LastName: 'Park', Email: mail('lou').toUpperCase() }, refs: { AccountId: '001A' } },
    ]),
    'objects/Opportunity.ndjson': lines([
      { id: '006A', fields: { Name: 'Granite cold room', Amount: 42000, CloseDate: '2027-02-26', StageName: 'Prospecting' }, refs: { AccountId: '001A' }, owner: 'u1' },
      { id: '006B', fields: { Name: 'Diner hood refit', Amount: 18500.5, CloseDate: '2027-03-31', StageName: 'Site Survey' }, refs: { AccountId: '001B' }, owner: 'u2' },
      { id: '006C', fields: { Name: 'Grill line', Amount: 27300, CloseDate: '2026-10-30', StageName: 'Closed Won' }, refs: { AccountId: '001C' }, owner: 'u1' },
    ]),
    'objects/Visit__c.ndjson': lines([
      { id: 'a01A', fields: { Name: 'Kitchen walk-through', Visited__c: '2026-11-03' }, refs: { Account__c: '001A' }, owner: 'u1' },
      { id: 'a01B', fields: { Name: 'Hood survey', Visited__c: '2026-11-10' }, refs: { Account__c: '001B' }, owner: 'u2' },
    ]),
    'objects/Task.ndjson': lines([
      { id: '00TA', fields: { Subject: 'Walked the cold room', Type: 'Call', Description: 'Wants a quote by Friday.', ActivityDate: '2026-11-03T15:00:00Z' }, refs: { WhoId: 'Contact:003A' }, created_by: 'u1' },
      { id: '00TB', fields: { Subject: 'Hood measurements', Type: 'Meeting', Description: 'Twelve feet, two fans.', ActivityDate: '2026-11-10T10:00:00Z' }, refs: { WhoId: 'Contact:003B' }, created_by: 'u2' },
    ]),
  });
}

const drop = (page: Page) => page.locator('.mv-drop input[type=file]');
async function upload(page: Page, name: string, buffer: Buffer, mimeType = 'application/zip') {
  await page.goto('/setup/import');
  await expect(page.getByRole('button', { name: 'Choose a file' })).toBeVisible();
  await drop(page).setInputFiles({ name, mimeType, buffer });
  await page.waitForURL(/\/setup\/import\/\d+$/, { timeout: 20_000 });
}

/** Every choice of a card shares one left edge and one width. */
async function oneEdge(card: Locator) {
  const boxes = await card.locator('.mv-rows select').evaluateAll(els => els.map(e => { const r = e.getBoundingClientRect(); return `${Math.round(r.left)} ${Math.round(r.width)}`; }));
  expect(boxes.length).toBeGreaterThan(1);
  expect(new Set(boxes).size, `the choices' edges: ${boxes.join(', ')}`).toBe(1);
}

test('a bundle comes across: mapping, a trial, the move, the check, Undo', async ({ page }) => {
  test.setTimeout(150_000);
  await page.goto('/setup/import');
  await expect(page.getByRole('button', { name: 'Choose a file' })).toBeVisible();
  // Where a move begins says each way in: the three systems, and the three kinds of file.
  await expect(page.getByRole('list', { name: 'Where from' }).getByRole('link')).toHaveText(['Salesforce', 'HubSpot', 'Zendesk']);
  await expect(page.getByRole('region', { name: 'From a file' }).locator('.mv-takes b')).toHaveText(['Salesforce’s Data Export', 'A spreadsheet', 'A bundle']);
  await filled(page, 'Choose a file');
  await flat(page);
  await whole(page, '24-import');

  const tag = unique('x'), mark = tag === 'x' ? '' : tag;
  const made = { visit: ours('Visit'), visits: ours('Visits'), region: ours('Region') };
  await upload(page, 'salesforce.zip', bundle(`salesforce:00D${tag}`, who => `${who}${mark}@granite.example`, made));
  // The mapping, mostly decided: one stage there has none here, and it is red.
  const stage = page.getByRole('combobox', { name: 'The stage Site Survey becomes' });
  await expect(stage).toBeVisible({ timeout: 20_000 });
  // Titled by where it came from and when, never by the file's name; no other system's ids or API names.
  await expect(page.getByRole('heading', { level: 1 })).toHaveText(/^From Salesforce, [A-Z][a-z]{2} \d{1,2}$/);
  await at(page, 'Map', '1 to fix');
  await expect(step(page, 'Read').locator('.meta')).toHaveText('11 records', { useInnerText: false });
  // What is to move is counted as the check will count it: records, with the activities apart.
  const ready = page.getByRole('region', { name: 'Ready to try' });
  await expect(ready.getByRole('heading')).toContainText('11 records to move');
  await expect(ready.getByRole('heading')).toContainText('2 activities');
  await expect(page.getByRole('button', { name: 'Start trial run' })).toBeDisabled();
  await expect(page.getByText('Fix the 1 in red first')).toBeVisible();
  // While a line is red the one filled button is the way to it, never a start that can't be pressed.
  await filled(page, 'Show the 1 to fix');
  // What starting will make in Setup is said before it is made, by name.
  await expect(ready.locator('.mv-made:not(.mv-undoes)')).toContainText(`Starting the trial or the move makes these in Setup, and they stay, even if you undo it: the object ${made.visit} with its fields and the field ${made.region} on Accounts.`);
  // The room it takes is the move's own: a handful of records is not megabytes.
  await expect(ready.locator('.mv-room')).toHaveText(/^Takes about [\d.]+ (bytes|KB); /);
  // What is new is marked New on its line; a picklist that grows says by which choices.
  const objects = page.getByRole('region', { name: 'Objects' }), fields = page.getByRole('region', { name: 'Fields' });
  await expect(objects.locator('li', { hasText: made.visit }).locator('.mv-flag')).toHaveText('New');
  await expect(fields.locator('li', { hasText: made.region }).locator('.mv-flag')).toHaveText('New');
  await expect(fields.getByText('Site Survey', { exact: true })).toBeVisible();
  await wordless(page);
  await oneEdge(objects);
  await oneEdge(fields);
  // What is noted of a line stays inside its card.
  for (const card of [objects, fields]) expect(await card.evaluate(c => [...c.querySelectorAll('.mv-notes, .mv-flag')].filter(n => n.getBoundingClientRect().right > c.getBoundingClientRect().right - 8).length)).toBe(0);
  await flat(page);
  await whole(page, '24-import-mapping');
  await part(page, objects, '24-import-mapping-objects');
  await part(page, fields, '24-import-mapping-fields');
  // Only the lines worth a look show at first; every line is a press away.
  await fields.getByRole('button', { name: /^All/ }).click();
  await expect(fields.getByRole('combobox', { name: 'What Annual revenue fills' })).toHaveValue('annual_revenue');
  await oneEdge(fields);
  await part(page, fields, '24-import-mapping-all');
  await fields.getByRole('button', { name: /^To look at/ }).click();
  // While something is red, showing it is the one filled button, and brings the red line to hand.
  await filled(page, 'Show the 1 to fix');
  await page.getByRole('button', { name: 'Show the 1 to fix' }).click();
  await expect(stage).toBeFocused();
  await stage.selectOption('Qualification');
  await expect(page.getByRole('button', { name: 'Start trial run' })).toBeEnabled();
  await filled(page, 'Start trial run');

  // The trial, held while it tries: the card says what it is doing, and its bar agrees with its count.
  let release = await hold(page, /\/api\/work$/);
  await page.getByRole('button', { name: 'Start trial run' }).click();
  const working = page.locator('.mv-load');
  await expect(working.getByRole('heading')).toContainText('Trying the records');
  await expect(working.getByRole('heading')).toContainText('0 of 11 records');
  expect(await working.locator('.mv-bar i').evaluate(i => (i as HTMLElement).style.width)).toBe('0%');
  await at(page, 'Trial run', '0 of 11');
  await expect(page.locator('main .btn.primary:visible')).toHaveCount(0);
  await shot(page, '24-import-trying', !phone(), true);
  await release();
  // Records are counted as records: the two tasks come as activities, named apart; and the
  // second Lou Park of the file is no record more. The track, the line, the ledger and the
  // button say one count.
  await expect(page.locator('.mv-line')).toHaveText('All 11 rows would come across, as 10 records.', { timeout: 30_000 });
  await at(page, 'Move', '10 records');
  await expect(step(page, 'Trial run').locator('.meta')).toHaveText('No record kept', { useInnerText: false });
  await filled(page, 'Move 10 records');
  const counted = page.getByRole('region', { name: 'Counted' });
  await expect(counted.getByRole('heading')).toHaveText('What would come across');
  await expect(counted.locator('.mv-sumrow .n')).toHaveText(['11', '10']);
  await expect(counted.locator('li', { hasText: 'Activities' }).locator('.n')).toHaveText(['2', '2']);
  // What the mapping made is said where it now is.
  await expect(page.getByRole('region', { name: 'The trial' }).locator('.mv-made')).toContainText(`Made in Setup when the trial began, where they stay: ${made.visits}`);
  await wordless(page);
  await flat(page);
  await whole(page, '24-import-dry');
  // A trial is of the mapping it ran with: changed since, the page says so and offers the trial again; put back, the trial stands.
  const tasks = page.getByRole('combobox', { name: 'What Task becomes' });
  await tasks.selectOption('');
  await expect(page.getByText('The mapping changed since this trial')).toBeVisible();
  await filled(page, 'Run the trial again');
  await expect(step(page, 'Trial run').locator('.meta')).toHaveText('Mapping changed since', { useInnerText: false });
  await tasks.selectOption('activity');
  await expect(page.getByText('The mapping changed since this trial')).toHaveCount(0);
  await filled(page, 'Move 10 records');

  // The move, held while it loads: what it is doing, how far, and whether the page may be left.
  release = await hold(page, /\/api\/work$/);
  await page.getByRole('button', { name: 'Move 10 records' }).click();
  await expect(working.getByRole('heading')).toContainText('Moving the records');
  await expect(working.getByRole('heading')).toContainText('0 of 11 records');
  expect(await working.locator('.mv-bar i').evaluate(i => (i as HTMLElement).style.width)).toBe('0%');
  await expect(working.locator('.mv-phases li')).toHaveText(['Records', 'Links between them', 'Setup', 'The check']);
  await expect(working.getByText('Keep this page open')).toBeVisible();
  await at(page, 'Move', '0 of 11');
  // While it moves the mapping is a record, not a form.
  await expect(page.locator('.mv-rows select')).toHaveCount(0);
  await shot(page, '24-import-loading', !phone(), true);
  await release();
  await expect(page.locator('.mv-line')).toHaveText('All 11 rows came across, as 10 records.', { timeout: 30_000 });

  // The check: both sides at a glance, then every count on one grid, and the next thing to do.
  const check = page.getByRole('region', { name: 'The check' });
  await expect(check.locator('.mv-sides2 .mv-big')).toHaveText(['11', '10']);
  await expect(check.locator('.mv-with .mv-chip')).toHaveText(['2 activities']);
  await expect(step(page, 'Move').locator('.meta')).toHaveText('10 records', { useInnerText: false });
  await expect(step(page, 'Check').locator('.meta')).toHaveText('All there', { useInnerText: false });
  await expect(page.getByRole('list', { name: 'The move, step by step' }).locator('li.ok')).toHaveCount(6);
  await filled(page, 'See the 2 to rebuild');
  // It opens every one of them, not only the mover's own.
  await expect(check.getByRole('link', { name: 'All Accounts' })).toHaveAttribute('href', /\/o\/account\?scope=all$/);
  await expect(counted.getByRole('heading')).toHaveText('Counted');
  await expect(counted.locator('.mv-sumrow .n')).toHaveText(['11', '10']);
  for (const [name, there, here] of [['Accounts', '3', '3'], ['Contacts', '3', '2'], ['Opportunities', '3', '3'], [made.visits, '2', '2'], ['Activities', '2', '2']])
    await expect(counted.locator('li', { has: page.locator('b', { hasText: new RegExp(`^${name}$`) }) }).locator(':scope > .n')).toHaveText([there, here]);
  await expect(counted.locator('li', { hasText: 'Contacts' })).toContainText('2 new');
  // The second Lou Park of the file is said to be that, in the same words a sheet's second row is.
  await expect(counted.locator('li', { hasText: 'Contacts' })).toContainText('1 in the file twice');
  await expect(counted.locator('li', { hasText: 'Contacts' })).not.toContainText('joined');
  // Money to the cent, on both sides, stage by stage and in total.
  const pipeline = page.getByRole('region', { name: 'Open pipeline' });
  await expect(pipeline.locator('li', { hasText: 'Qualification' }).locator('.n')).toHaveText(['$18,500.50', '$18,500.50']);
  await expect(pipeline.locator('.mv-sumrow .n')).toHaveText(['$60,500.50', '$60,500.50']);
  await expect(page.getByRole('region', { name: 'Money, in total' }).locator('li', { hasText: 'Annual Revenue' }).locator('.n')).toHaveText(['$3,140,000.50', '$3,140,000.50']);
  await expect(page.getByRole('button', { name: /Undo the move/ })).toBeVisible();
  // A sampled record's values read the same on both sides where they are the same: money as money, a link by its name.
  const sample = page.getByRole('region', { name: 'A record, side by side' });
  for (const row of await sample.locator('.mv-pair li:not(.mv-hd):not(.off)').all()) {
    const [there, here] = await row.locator(':scope > span:not(.lb)').allInnerTexts();
    expect(here.trim()).toBe(there.trim());
  }
  await expect(sample).not.toContainText(/\d{5,}/);
  // Whose records: the person matched, and the one whose records wait for them.
  const owners = page.getByRole('region', { name: 'Whose records' });
  await expect(owners.getByRole('heading')).toContainText('1 of 2 matched to a person here');
  await expect(owners.locator('li', { hasText: 'Erin Voss' })).toContainText('their records wait under their name until they join');
  // The row folded into Lou Park is named as Lou Park, in a card of its own: a row joined is nothing to look at.
  await expect(page.getByRole('region', { name: 'Joined to another record' }).getByText('Lou Park', { exact: true })).toBeVisible();
  await expect(page.getByRole('region', { name: 'Joined to another record' })).toContainText('In the file more than once, with one email: one person here, who kept their own values');
  await expect(page.getByRole('region', { name: 'Needs a look' })).toHaveCount(0);
  // The mapping is now a record of what was done: no choice left to make, and what was made is marked.
  const went = page.getByRole('region', { name: 'What went where' });
  await expect(went.locator('select')).toHaveCount(0);
  await expect(went.locator('li:not(.sub)', { hasText: made.visits })).toContainText('Made for this move');
  await wordless(page);
  await flat(page);
  await whole(page, '24-import-check');
  await part(page, counted, '24-import-check-counted');
  await part(page, pipeline, '24-import-check-money');
  await part(page, sample, '24-import-check-sample');
  await part(page, owners, '24-import-check-people');
  await part(page, page.getByRole('region', { name: 'Joined to another record' }), '24-import-check-joined');
  if ((await page.getByRole('button', { name: /Another of/ }).count()) > 0) {
    const first = await sample.locator('.mv-who b').innerText();
    await page.getByRole('button', { name: /Another of/ }).click();
    await expect(sample.locator('.mv-who b')).not.toHaveText(first);
  }
  await page.locator('.mv-fold summary').click();
  await expect(page.locator('.mv-fold li', { hasText: made.region })).toContainText('Made for this move');
  await part(page, went, '24-import-record');

  // What it made is everywhere a record is; one of them is changed here by hand, so Undo keeps it.
  await page.goto('/o/account?q=Granite+Works');
  await expect(page.getByText('Granite Works').filter({ visible: true }).first()).toBeVisible();
  const granite = (await page.request.get('/api/records/account?q=Granite+Works&fields=phone').then(r => r.json())).records.reduce((a: { id: number }, b: { id: number }) => (b.id > a.id ? b : a));
  expect((await page.request.patch(`/api/records/account/${granite.id}`, { data: { values: { phone: '555-0101' }, was: { phone: granite.phone ?? null } } })).status()).toBe(200);
  await page.goBack();

  // Undo, asked first, saying what it leaves: the way out stays on a phone, and Undo is not the filled blue.
  await page.getByRole('button', { name: /Undo the move/ }).click();
  await expect(page.getByRole('dialog')).toBeVisible();
  await expect(page.getByRole('dialog')).toContainText('the fields and objects it made in Setup');
  await quietly(page.getByRole('dialog').getByRole('button', { name: 'Keep it' }), page.getByRole('dialog').getByRole('button', { name: 'Undo the move' }));
  await shot(page, '24-import-undo-ask', false);
  await page.getByRole('dialog').getByRole('button', { name: 'Undo the move' }).click();
  // Then the page says one true thing: what went, what stayed and why, and what Undo never takes back; no step still claims the move.
  const undone = page.getByRole('region', { name: 'Undone' });
  await expect(undone.locator('.mv-line')).toHaveText('Removed 9 records, and the 2 activities that came with them.', { timeout: 30_000 });
  await expect(undone.getByText('Kept 1 record changed here since.')).toBeVisible();
  await expect(undone.getByRole('link', { name: /Granite Works/ })).toBeVisible();
  await expect(undone).toContainText(`Still in Setup, made for this move: ${made.visits}`);
  await expect(undone.getByRole('link', { name: 'Remove them in Object Manager' })).toBeVisible();
  await expect(page.getByRole('list', { name: 'The move, step by step' }).locator('li.ok, li.now')).toHaveCount(0);
  await expect(step(page, 'Move').locator('.meta')).toHaveText(/^Undone [A-Z][a-z]{2} \d{1,2}$/, { useInnerText: false });
  await expect(page.getByText(/came across/).filter({ visible: true })).toHaveCount(0);
  await expect(page.getByRole('region', { name: 'The check' })).toHaveCount(0);
  await expect(page.getByRole('button', { name: /Undo the move/ })).toHaveCount(0);
  await flat(page);
  await whole(page, '24-import-undo');
  await page.goto('/setup/import');
  const moves = page.getByRole('list', { name: 'Moves so far' });
  await expect(moves.getByText('Undone').first()).toBeVisible();
  // Undone, its line in the list says what Undo did, not what the move had.
  await expect(moves.locator('li', { hasText: 'Undone' }).first()).toContainText('9 records removed');
  await whole(page, '24-import-list');
  // What Undo kept, the test takes away.
  await page.request.delete(`/api/records/account/${granite.id}`);
});

test('an upload cut off carries on where it was, after a refresh', async ({ page }) => {
  const tag = unique('');
  // Longer than the first piece, in few rows.
  const csv = 'Account Name,Employees,Description\n' + Array.from({ length: 300 }, (_, i) => `Account ${i}${tag},${1000 + i},${'Kitchen '.repeat(3750)}\n`).join('');
  const file = { name: `Accounts${tag}.csv`, mimeType: 'text/csv', buffer: Buffer.from(csv) };
  // The second piece never arrives.
  await page.route(/\/upload\?offset=8388608/, r => r.abort('connectionreset'));
  await page.goto('/setup/import');
  await drop(page).setInputFiles(file);
  await expect(page.getByRole('button', { name: `Pick ${file.name} again` })).toBeVisible({ timeout: 30_000 });
  await page.reload();
  await expect(page.getByRole('button', { name: `Pick ${file.name} again` })).toBeVisible();
  // Paused says what it waits for and how to go on, and the track says where the move stands.
  await expect(page.getByText('Pick the same file again and it carries on from where it was.')).toBeVisible();
  await at(page, 'Upload', 'Paused');
  await filled(page, `Pick ${file.name} again`);
  await flat(page);
  await whole(page, '24-import-paused');
  await page.unroute(/\/upload\?offset=8388608/);
  await drop(page).setInputFiles(file);
  await page.waitForURL(/\/setup\/import\/\d+$/, { timeout: 60_000 });
  await expect(page.getByRole('button', { name: 'Start trial run' })).toBeVisible({ timeout: 60_000 });
  await expect(step(page, 'Upload').locator('.meta')).toHaveText('9.0 MB', { useInnerText: false });
});
