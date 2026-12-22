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

/** Undoes the move at the address given, and waits until it says what it undid: what a test moved, it takes away. */
async function undo(page: Page, move: string) {
  await page.goto(move);
  await page.getByRole('button', { name: /Undo the move/ }).click();
  await page.getByRole('dialog').getByRole('button', { name: 'Undo the move' }).click();
  await expect(page.getByRole('region', { name: 'Undone' })).toBeVisible({ timeout: 30_000 });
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

test('a sheet whose people are already here leaves what they have, and Undo removes only what it made', async ({ page }) => {
  test.setTimeout(90_000);
  // Dana is the demo's own: the sheet carries her number as it stands, so updating her leaves her as she was.
  const dana = await page.request.get('/api/records/contact?q=Dana+Reyes&fields=email,phone').then(r => r.json());
  const [email, phone] = [dana.records[0].email as string, dana.records[0].phone as string];
  const tag = unique('');
  const csv = `First Name,Last Name,Email,Account,Phone\nDana,Reyes,${email},Brightwater Hotel Group,"${phone}"\nRosa,Lind${tag},rosa${tag}@tidewater.example,Tidewater Seafood,555-0177\nRosa,Lind${tag},ROSA${tag}@tidewater.example,,555-0178\n`;
  await upload(page, tag ? `Contacts ${tag}.csv` : 'Contacts.csv', Buffer.from(csv), 'text/csv');
  const dup = page.getByRole('combobox', { name: /What a duplicate of .* does/ });
  await expect(dup).toBeVisible({ timeout: 20_000 });
  await expect(dup).toHaveValue('update');
  await expect(page.getByRole('heading', { level: 1 })).toHaveText(/^From a spreadsheet, /);
  await at(page, 'Map');
  // Three contacts take what three contacts take.
  await expect(page.locator('.mv-room')).toHaveText(/^Takes about [\d.]+ (bytes|KB); /);
  // Every field matched: the card says so in a line, and the lines are a press away.
  await expect(page.getByRole('region', { name: 'Fields' }).getByText('All 5 fields match fields here.')).toBeVisible();
  await filled(page, 'Start trial run');
  await flat(page);
  await whole(page, '24-import-sheet');
  await page.getByRole('button', { name: 'Move it now' }).click();
  await expect(page.locator('.mv-line')).toHaveText('All 3 rows came across, as 2 records.', { timeout: 30_000 });
  // A move with no trial says the trial was passed over, never that it was done.
  await expect(step(page, 'Trial run').locator('.meta')).toHaveText('Skipped', { useInnerText: false });
  await expect(step(page, 'Trial run')).not.toHaveClass(/ok/);
  // Dana was here before and keeps what she has, which the sheet has too; the second Rosa is the first again, and is said so, never counted as a change to what was here.
  await expect(page.getByRole('region', { name: 'Counted' }).getByText('1 as they were')).toBeVisible();
  await expect(page.getByRole('region', { name: 'Counted' }).getByText('1 in the file twice')).toBeVisible();
  // And the row is named, with why, where rows that joined another are listed.
  await expect(page.getByRole('region', { name: 'Joined to another record' }).locator('li')).toContainText('In the file more than once: one record with Rosa Lind');
  // Nobody there to match, so nothing is said of people; a file never had a key, so nothing of finishing.
  await expect(page.getByRole('region', { name: 'Whose records' })).toHaveCount(0);
  await expect(page.getByRole('region', { name: 'Until the day you switch' })).toHaveCount(0);
  await expect(page.getByText(/\b0 of 0\b/)).toHaveCount(0);
  await wordless(page);
  await flat(page);
  await whole(page, '24-import-sheet-check');
  // Undo removes Rosa, whom it made; Dana, whom it left as she was, has nothing to put back.
  await page.getByRole('button', { name: /Undo the move/ }).click();
  await page.getByRole('dialog').getByRole('button', { name: 'Undo the move' }).click();
  const undone = page.getByRole('region', { name: 'Undone' });
  await expect(undone.locator('.mv-line')).toHaveText('Removed 1 record.', { timeout: 30_000 });
  await expect(undone).not.toContainText('back as it was');
  await whole(page, '24-import-sheet-undo');
});

// Salesforce's Data Export as a company sends one, and a trade show's sheet that names a
// contact the export brought: what the first day's walk went through.
const summit = () => zip({
  'Account.csv': 'Id,Name,Industry,Phone,Website,AnnualRevenue,Region__c,OwnerId,CreatedDate\n' +
    '0015g00000000A1,Copper Kettle Brewing,Food & Beverage,(307) 555-0141,copperkettle.example,2400000,Mountain,0055g00000000U1,2024-02-11T16:00:00.000Z\n' +
    '0015g00000000A2,Larkspur Hotel Group,Hospitality,(307) 555-0188,larkspurhotels.example,18500000,Mountain,0055g00000000U2,2023-09-03T16:00:00.000Z\n' +
    '0015g00000000A3,Tumbleweed Catering,Food & Beverage,(970) 555-0102,tumbleweedcatering.example,640000,Front Range,0055g00000000U3,2022-05-20T16:00:00.000Z\n' +
    '0015g00000000A4,Sweetgrass School District,Education,(406) 555-0177,sweetgrassschools.example,,Plains,0055g00000000U1,2025-01-15T16:00:00.000Z\n',
  'Contact.csv': 'Id,FirstName,LastName,Email,Phone,Title,AccountId,OwnerId\n' +
    '0035g00000000C1,Nora,Bell,nora@copperkettle.example,(307) 555-0142,Head Brewer,0015g00000000A1,0055g00000000U1\n' +
    '0035g00000000C2,Marcus,Dunn,marcus@copperkettle.example,,Owner,0015g00000000A1,0055g00000000U1\n' +
    '0035g00000000C3,Priya,Anand,p.anand@larkspurhotels.example,(307) 555-0189,Director of Food & Beverage,0015g00000000A2,0055g00000000U2\n' +
    '0035g00000000C4,Walt,Greer,walt@tumbleweedcatering.example,(970) 555-0103,Owner,0015g00000000A3,0055g00000000U3\n' +
    '0035g00000000C5,Inez,Ochoa,iochoa@sweetgrassschools.example,(406) 555-0178,Nutrition Services Manager,0015g00000000A4,0055g00000000U1\n',
  'Lead.csv': 'Id,FirstName,LastName,Company,Email,Phone,Status,LeadSource,OwnerId\n' +
    '00Q5g00000000L1,Odessa,Pike,Pike Street Deli,odessa@pikestreetdeli.example,(307) 555-0111,Open - Not Contacted,Trade Show,0055g00000000U2\n' +
    '00Q5g00000000L2,Ray,Castillo,Castillo Tamales,ray@castillotamales.example,,Working - Contacted,Web,0055g00000000U1\n',
  'Opportunity.csv': 'Id,Name,StageName,Amount,CloseDate,Probability,AccountId,OwnerId,IsClosed,IsWon,NextStep\n' +
    '0065g00000000P1,Copper Kettle: taproom kitchen,Negotiation/Review,48000,2027-01-29,90,0015g00000000A1,0055g00000000U1,false,false,Send revised quote\n' +
    '0065g00000000P2,Larkspur: three banquet kitchens,Value Proposition,212500,2027-03-15,50,0015g00000000A2,0055g00000000U2,false,false,Site walk\n' +
    '0065g00000000P3,Tumbleweed: mobile line refit,Id. Decision Makers,31750.50,2027-02-20,60,0015g00000000A3,0055g00000000U3,false,false,\n' +
    '0065g00000000P4,Sweetgrass: cafeteria serving lines,Closed Won,96400,2026-10-02,100,0015g00000000A4,0055g00000000U1,true,true,\n' +
    '0065g00000000P5,Copper Kettle: walk-in cooler,Closed Lost,12900,2026-08-19,0,0015g00000000A1,0055g00000000U1,true,false,\n',
  'Task.csv': 'Id,Subject,Status,ActivityDate,WhatId,WhoId,OwnerId,Description\n' +
    '00T5g00000000T1,Call Nora about the hood spec,Completed,2026-11-20,0065g00000000P1,0035g00000000C1,0055g00000000U1,She wants the low-profile hood.\n' +
    '00T5g00000000T2,Send Larkspur the banquet layout,Not Started,2026-12-18,0065g00000000P2,0035g00000000C3,0055g00000000U2,\n',
  'User.csv': 'Id,FirstName,LastName,Email,IsActive\n0055g00000000U1,Sam,Idowu,sam@alderwoodkitchen.example,true\n' +
    '0055g00000000U2,Hannah,Cole,hannah@alderwoodkitchen.example,true\n0055g00000000U3,Dale,Rourke,dale.rourke@oldcompany.example,false\n',
});
/** The trade show's sheet: its Met at column is made a field, which stays, so a second width's run names it its own way. */
const tradeShow = (met = ours('Met at')) => `Full Name,Company,E-mail,Cell,Job title,${met},Notes\n` +
  'Nora Bell,Copper Kettle Brewing,nora@copperkettle.example,307-555-0199,Head Brewer,NAFEM 2026,Wants a second fermenter chiller quote\n' +
  'Felix Aro,Blue Spruce Bistro,felix@bluesprucebistro.example,720-555-0164,Chef-owner,NAFEM 2026,Opening a second site in spring\n' +
  'Tamsin Lowe,Larkspur Hotel Group,t.lowe@larkspurhotels.example,,Purchasing,NAFEM 2026,\n' +
  'June Abara,,june.abara@gmail.example,303-555-0120,Consultant,NAFEM 2026,No company yet\n' +
  'Felix Aro,Blue Spruce Bistro,felix@bluesprucebistro.example,720-555-0164,Chef-owner,NAFEM 2026,Same person twice\n';

test('a Data Export: every red line counted, what a stage needs asked on the map, whose records listed, one count to the end', async ({ page }) => {
  test.setTimeout(150_000);
  // Sent to drop the export, the place to drop it is brought to hand.
  await page.goto('/setup/import/from/salesforce');
  await page.getByRole('link', { name: 'Drop its Data Export' }).click();
  await expect(page).toHaveURL(/\/setup\/import#drop$/);
  await expect(page.getByRole('button', { name: 'Choose a file' })).toBeFocused();

  await upload(page, `WE_00D5g000000Summit${unique('')}_1.zip`, summit());
  const ready = page.getByRole('region', { name: 'Ready to try' });
  await expect(ready).toBeVisible({ timeout: 20_000 });
  // Three stages with none here and a lost deal with no reason: four lines in red, and every place says four.
  await at(page, 'Map', '4 to fix');
  await expect(ready.getByText('Fix the 4 in red first')).toBeVisible();
  await filled(page, 'Show the 4 to fix');
  await expect(page.locator('.mv-rows li.red')).toHaveCount(4);
  // Tasks are tasks here, records with whose they are and whether they are done.
  await expect(ready.getByRole('heading')).toHaveText(/^18 records to move\s*$/);
  const objects = page.getByRole('region', { name: 'Objects' }), fields = page.getByRole('region', { name: 'Fields' });
  await expect(objects.getByRole('combobox', { name: 'What Task becomes' })).toHaveValue('task');
  // What a stage asks for is asked here, before any trial finds it.
  const reason = objects.getByRole('combobox', { name: 'The Closed Reason those that lack one are given' });
  await expect(objects.locator('li', { has: page.getByRole('combobox', { name: 'The Closed Reason those that lack one are given' }) })).toContainText('Asked for at Closed Lost · 1 record lacks it');
  await wordless(page);
  await flat(page);
  await whole(page, 'move-summit-map');
  await part(page, objects, 'move-summit-need');
  for (const [from, to] of [['Negotiation/Review', 'Negotiation'], ['Value Proposition', 'Qualification'], ['Id. Decision Makers', 'Proposal']]) {
    await page.getByRole('combobox', { name: `The stage ${from} becomes` }).selectOption(to);
    // A line set stays where it is while the person works down the list.
    await expect(page.getByRole('combobox', { name: `The stage ${from} becomes` })).toBeVisible();
  }
  await at(page, 'Map', '1 to fix');
  await expect(ready.getByText('Fix the 1 in red first')).toBeVisible();
  await reason.selectOption({ label: 'Price' });
  await expect(ready.getByText(/in red first/)).toHaveCount(0);
  await at(page, 'Map');
  await expect(step(page, 'Map').locator('.meta')).toHaveCount(0);
  // A column that holds when a record was made is kept as that, never said to be left out; behind its (i), what becomes of it.
  await fields.getByRole('button', { name: /^All/ }).click();
  await expect(fields.getByRole('combobox', { name: 'What Created date fills' })).toHaveValue('');
  await expect(fields.locator('li', { has: page.getByRole('combobox', { name: 'What Created date fills' }) })).toContainText('Kept as when the record was made');
  await expect(fields.locator('li', { has: page.getByRole('combobox', { name: 'What Owner id fills' }) }).first().locator('app-info button')).toHaveAttribute('aria-label', /matched to a person here by email, then by name/);
  // Whose records a person there had is one press away, before they are handed on.
  const people = page.getByRole('region', { name: 'People' });
  await people.locator('li', { hasText: 'Dale Rourke' }).getByRole('button', { name: '3 records' }).click();
  const dales = people.getByRole('list', { name: 'Dale Rourke’s records' });
  await expect(dales.locator('li b')).toHaveText(['Tumbleweed Catering', 'Walt Greer', 'Tumbleweed: mobile line refit']);
  await part(page, people, 'move-summit-people');
  await people.getByRole('combobox', { name: 'Who has Dale Rourke’s records' }).selectOption({ label: 'Hand to Sam Idowu' });

  await page.getByRole('button', { name: 'Start trial run' }).click();
  await expect(page.locator('.mv-line')).toHaveText('All 18 records would come across.', { timeout: 30_000 });
  // The button moves what the trial said would come.
  await filled(page, 'Move 18 records');
  await at(page, 'Move', '18 records');
  await page.getByRole('button', { name: 'Move 18 records' }).click();
  await expect(page.locator('.mv-line')).toHaveText('All 18 records came across.', { timeout: 30_000 });
  const move = page.url();
  // The side by side holds the owner to the owner there.
  const sample = page.getByRole('region', { name: 'A record, side by side' });
  await expect(sample.locator('li', { hasText: 'Owner' })).toBeVisible();
  // What came, record by record, each a link to it.
  const counted = page.getByRole('region', { name: 'Counted' });
  await counted.locator('li', { has: page.locator('b', { hasText: /^Accounts$/ }) }).getByRole('button', { name: 'List them, one by one' }).click();
  const accounts = counted.getByRole('list', { name: 'Each of Accounts' });
  await expect(accounts.getByRole('link')).toHaveText(['Copper Kettle Brewing', 'Larkspur Hotel Group', 'Tumbleweed Catering', 'Sweetgrass School District']);
  // After a file, To rebuild says the file carries no rules and what its Setup held.
  await expect(page.getByRole('region', { name: 'To rebuild' })).toContainText('A file carries records only, no rules or flows');
  await wordless(page);
  await flat(page);
  await part(page, counted, 'move-summit-listed');
  await part(page, page.getByRole('region', { name: 'To rebuild' }), 'move-summit-rebuild');
  await accounts.getByRole('link', { name: 'Copper Kettle Brewing' }).click();
  await expect(page).toHaveURL(/\/o\/account\/\d+/);
  // Its people and companies are the demo's own twins: left here, the duplicates queue would pair them.
  await undo(page, move);
});

test('the trade show sheet keeps Nora as she is, splits a whole name, says what it changes, and Undo puts her back', async ({ page }) => {
  test.setTimeout(150_000);
  const nora = async () => (await page.request.get('/api/records/contact?q=nora%40copperkettle.example&fields=first_name,last_name,title,mobile').then(r => r.json())).records[0];
  let summitMove = '';
  if (!(await nora())) {
    await upload(page, `WE_00D5g000000Summit${unique('')}_1.zip`, summit());
    summitMove = page.url();
    await expect(page.getByRole('region', { name: 'Ready to try' })).toBeVisible({ timeout: 20_000 });
    for (const [from, to] of [['Negotiation/Review', 'Negotiation'], ['Value Proposition', 'Qualification'], ['Id. Decision Makers', 'Proposal']])
      await page.getByRole('combobox', { name: `The stage ${from} becomes` }).selectOption(to);
    await page.getByRole('combobox', { name: 'The Closed Reason those that lack one are given' }).selectOption({ label: 'Price' });
    await page.getByRole('button', { name: 'Move it now' }).click();
    await expect(page.locator('.mv-line')).toHaveText(/came across/, { timeout: 30_000 });
  }
  const before = await nora();
  await upload(page, 'trade show contacts.csv', Buffer.from(tradeShow()), 'text/csv');
  const ready = page.getByRole('region', { name: 'Ready to try' });
  await expect(ready).toBeVisible({ timeout: 20_000 });
  // A sheet named for contacts is of contacts, and its columns are matched by the words people type.
  const objects = page.getByRole('region', { name: 'Objects' }), fields = page.getByRole('region', { name: 'Fields' });
  await expect(ready.getByRole('heading')).toHaveText(/^5 records to move\s*$/);
  await expect(objects.getByRole('combobox', { name: /^What trade show contacts becomes$/i })).toHaveValue('contact');
  await fields.getByRole('button', { name: /^All/ }).click();
  for (const [column, to] of [['Full name', '_name'], ['E-mail', 'email'], ['Cell', 'mobile'], ['Job title', 'title'], ['Company', 'account_id']])
    await expect(fields.getByRole('combobox', { name: `What ${column} fills` })).toHaveValue(to);
  // Records already here keep what they have unless the person says otherwise, asked where the object is.
  const keep = objects.getByRole('combobox', { name: /^What trade show contacts does to records already here$/i });
  await expect(keep).toHaveValue('');
  // How a row finds a record here is said before anything moves: never by its place in the file.
  await expect(objects).toContainText('a row is matched by its email, or else its name, never by its place');
  await expect(ready).toContainText('Undo puts back what the move changes in them');
  await wordless(page);
  await flat(page);
  await whole(page, 'move-sheet-map');
  await part(page, objects, 'move-sheet-keep');

  await page.getByRole('button', { name: 'Start trial run' }).click();
  // Five rows, four people: the line, the ledger, the track and the button say so alike.
  await expect(page.locator('.mv-line')).toHaveText('All 5 rows would come across, as 4 records.', { timeout: 30_000 });
  await filled(page, 'Move 4 records');
  await at(page, 'Move', '4 records');
  const counted = page.getByRole('region', { name: 'Counted' });
  await expect(counted.locator('li', { hasText: 'Contacts' }).first()).toContainText('3 would be new');
  await expect(counted.locator('li', { hasText: 'Contacts' }).first()).toContainText('1 here would change');
  // What the trial would change in Nora is shown, what she had and what she would have; her name is not among it.
  const changed = page.getByRole('region', { name: 'Already here, changed' });
  const her = changed.locator(':scope > ul > li', { hasText: 'Nora Bell' });
  await expect(her.locator('li', { hasText: 'Mobile' })).toContainText('307-555-0199');
  await expect(her).not.toContainText('First Name');
  await expect(her).not.toContainText('Title');
  await flat(page);
  await part(page, changed, 'move-sheet-changes');

  await page.getByRole('button', { name: 'Move 4 records' }).click();
  await expect(page.locator('.mv-line')).toHaveText('All 5 rows came across, as 4 records.', { timeout: 30_000 });
  await expect(page.getByRole('region', { name: 'The check' }).locator('.mv-sides2 .mv-big')).toHaveText(['5', '4']);
  const after = await nora();
  expect([after.first_name, after.last_name, after.title, after.mobile]).toEqual([before.first_name, before.last_name, before.title, '307-555-0199']);
  await whole(page, 'move-sheet-check');

  await page.getByRole('button', { name: /Undo the move/ }).click();
  await expect(page.getByRole('dialog')).toContainText('It puts back as it was the 1 record that was here before and that the move changed');
  await shot(page, 'move-sheet-undo-ask', false);
  await page.getByRole('dialog').getByRole('button', { name: 'Undo the move' }).click();
  const undone = page.getByRole('region', { name: 'Undone' });
  await expect(undone.locator('.mv-line')).toHaveText('Removed 3 records.', { timeout: 30_000 });
  await expect(undone).toContainText('1 record that was here before the move is back as it was.');
  expect((await nora()).mobile ?? null).toBe(before.mobile ?? null);
  await whole(page, 'move-sheet-undone');
  if (summitMove) await undo(page, summitMove);
});

test('an export that doesn’t say whose it is asks, and is of its own until told', async ({ page }) => {
  test.setTimeout(120_000);
  // An earlier move from a Salesforce that says whose it is: this test's own.
  await upload(page, `WE_00D5g00000OWNXX${unique('')}_1.zip`, zip({ 'Account.csv': 'Id,Name\n0015g00000000Z1,Badger Creek Farm\n' }));
  await page.getByRole('button', { name: 'Move it now' }).click({ timeout: 20_000 });
  await expect(page.locator('.mv-line')).toHaveText(/came across/, { timeout: 30_000 });
  // A renamed export with the same id: asked on the map, and of another Salesforce until told.
  await upload(page, 'export.zip', zip({ 'Account.csv': `Id,Name\n0015g00000000Z1,${ours('Someone Else Ltd')}\n` }));
  const whose = page.getByRole('combobox', { name: 'Which Salesforce this file is from' });
  await expect(whose).toBeVisible({ timeout: 20_000 });
  await expect(whose.locator('option:checked')).toHaveText('Another Salesforce: its ids match nothing here');
  await flat(page);
  await part(page, page.getByRole('region', { name: 'Ready to try' }), 'move-export-whose');
  await page.getByRole('button', { name: 'Move it now' }).click();
  await expect(page.locator('.mv-line')).toHaveText('The one record came across.', { timeout: 30_000 });
  const badger = await page.request.get('/api/records/account?q=Badger+Creek+Farm').then(r => r.json());
  expect(badger.records.length).toBe(1);
  const other = await page.request.get('/api/records/account?q=Someone+Else+Ltd').then(r => r.json());
  for (const r of [...badger.records, ...other.records]) await page.request.delete(`/api/records/account/${r.id}`);
});

test('a refused row opens to what it needs and is tried again by itself', async ({ page }) => {
  test.setTimeout(90_000);
  const tag = unique('');
  await upload(page, `Accounts to fix${tag}.csv`, Buffer.from(`Account Name,Annual Revenue\nQuarry Hill Cafe${tag},lots\nMill Street Bakery${tag},1200\n`), 'text/csv');
  await page.getByRole('button', { name: 'Start trial run' }).click({ timeout: 20_000 });
  await expect(page.locator('.mv-line')).toHaveText('1 of 2 records would come across. 1 needs a look.', { timeout: 30_000 });
  const look = page.getByRole('region', { name: 'Needs a look' });
  await look.getByRole('button', { name: `Quarry Hill Cafe${tag}` }).click();
  const form = look.getByRole('form', { name: `Put Quarry Hill Cafe${tag} right` });
  await expect(form.getByRole('textbox')).toHaveValue('lots');
  await flat(page);
  await part(page, look, 'move-refused-open');
  await form.getByRole('textbox').fill('9000');
  await form.getByRole('button', { name: 'Try it again' }).click();
  await expect(page.locator('.mv-line')).toHaveText('All 2 records would come across.');
  await filled(page, 'Move 2 records');
  await expect(look).toHaveCount(0);
});

test('an upload cut off carries on where it was, after a refresh', async ({ page }) => {
  test.setTimeout(120_000);
  const tag = unique('');
  const row = (i: number) => `Account ${i}${tag},${1000 + i},https://example.com/${i}\n`;
  let csv = 'Account Name,Employees,Website\n';
  for (let i = 0; csv.length < 9_000_000; i++) csv += row(i);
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

const long = 'Northwind Traders quarterly export of every account, contact and opportunity with their history';

test('what can’t be read is refused with what to do, and no sentence pushes a phone sideways', async ({ page }) => {
  await page.goto('/setup/import');
  await drop(page).setInputFiles({ name: `${long}.pdf`, mimeType: 'application/pdf', buffer: Buffer.from('%PDF-1.4') });
  await expect(page.getByText('The CRM takes a bundle (.zip), a CSV file or an Excel workbook (.xlsx). Save it as one of those.')).toBeVisible();
  await flat(page);
  await whole(page, '24-import-refused');
  // A longer reason, and a failure that names a long file, wrap where they stand.
  await page.route(/\/api\/setup\/imports$/, r => (r.request().method() === 'POST' ? r.fulfill({ status: 400, contentType: 'text/plain', body: `${long}.csv is larger than this CRM has room for: it would take about 9.4 GB, and 2.1 GB is free. Make room in Storage, or split the file by object and send each part.` }) : r.continue()));
  await drop(page).setInputFiles({ name: `${long}.csv`, mimeType: 'text/csv', buffer: Buffer.from('Name\nA\n') });
  await expect(page.getByText(/Make room in Storage/)).toBeVisible();
  await flat(page);
  await page.unroute(/\/api\/setup\/imports$/);
  // The wrong zip, as a person comes to send one: the export's files inside a folder. It says what to do, and where it stopped.
  await upload(page, 'Northwind export.zip', zip({ 'Northwind export/Account.csv': '"Id","Name"\n"001","Granite Works"\n' }));
  const failed = page.getByRole('alert').filter({ hasText: 'It couldn’t be read' });
  await expect(failed).toBeVisible({ timeout: 20_000 });
  await expect(failed).toContainText('zip the files themselves, not the folder');
  // It stopped at reading: the track says so there, and nothing claims a move was tried.
  await at(page, 'Read', 'Stopped');
  await expect(step(page, 'Move')).not.toHaveClass(/bad/);
  await filled(page, 'Send another file');
  await flat(page);
  await wordless(page);
  await whole(page, '24-import-failed');
  await page.request.delete(page.url().replace(/.*\/setup\/import\//, '/api/setup/imports/'));
  // What is refused for a hostile reason is refused the same way, and is not kept to be photographed.
  await upload(page, 'archive.zip', zip({ 'manifest.json': '{"version": 1, "source": "x"}', '../outside.ndjson': '{}' }));
  await expect(page.getByText(/points outside it/)).toBeVisible({ timeout: 20_000 });
  await flat(page);
  expect((await page.request.delete(page.url().replace(/.*\/setup\/import\//, '/api/setup/imports/'))).ok()).toBe(true);
});

test('Export gives everything, two ways, and says what each carries', async ({ page }) => {
  await page.goto('/setup/export');
  await expect(page.getByRole('link', { name: 'Download the bundle' })).toBeVisible();
  await filled(page, 'Download the bundle');
  const csvs = page.getByRole('region', { name: 'Spreadsheets' });
  await expect(csvs).toContainText('one file per object');
  await expect(csvs).toContainText('Not the files, the timelines or Setup');
  // Loading one back is said where it is downloaded.
  await expect(page.getByRole('region', { name: 'Bundle' }).getByRole('link', { name: 'Go to Import' })).toHaveAttribute('href', '/setup/import');
  await expect(page.locator('main')).not.toContainText(/\.md\b/);
  await flat(page);
  await whole(page, '24-export');
  const download = page.waitForEvent('download');
  await page.getByRole('link', { name: 'Download CSV files' }).click();
  expect((await download).suggestedFilename()).toMatch(/^crm-\d{4}-\d{2}-\d{2}-csv\.zip$/);
});
