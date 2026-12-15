import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { Page, expect, test } from '@playwright/test';
import { flat, phone, quietly, shot, unique, wordless } from './kit';
import { at, filled, part, step, whole } from './move';
import { zip } from './zip';

// Moving from another system: connecting Salesforce, HubSpot and Zendesk, each page saying what
// comes across before it asks for a key, with the key refused and the CRM unable to keep one; a
// pull under way, waiting on a rate limit, stopped; the accounts two systems share; the trial,
// the check, finishing; what is to rebuild; and Salesforce's own Data Export taken by file all
// the way to its check. A pull calls only the vendors' own hosts, so its states are shown from
// answers the engine itself gave: pulled.json is written by the engine's TestThePullsPictures
// from a pull of its Zendesk stand-in, state by state, and that test fails when the engine
// would say anything else today.

const csv = (rows: string[][]) => rows.map(r => r.map(c => `"${c}"`).join(',')).join('\n') + '\n';

function dataExport(tag: string) {
  const mail = (who: string) => `${who}${tag === 'x' ? '' : tag}@prairieseed.example`;
  return zip({
    'User.csv': csv([['Id', 'FirstName', 'LastName', 'Email'], ['0055g00000000A1', 'Erin', 'Voss', 'erin@prairieseed.example']]),
    'Account.csv': csv([['Id', 'Name', 'Industry', 'AnnualRevenue', 'Region__c', 'OwnerId', 'CreatedDate'],
      ['0015g00000000A1', `Prairie Seed${tag === 'x' ? '' : ' ' + tag}`, 'Agriculture', '125000', 'South', '0055g00000000A1', '2025-03-01T10:00:00.000Z'],
      ['0015g00000000A2', `Bighorn Feed${tag === 'x' ? '' : ' ' + tag}`, 'Agriculture', '98000.5', 'North', '0055g00000000A1', '2025-03-01T10:00:00.000Z']]),
    'Contact.csv': csv([['Id', 'FirstName', 'LastName', 'Email', 'AccountId'], ['0035g00000000A1', 'Eli', 'Moss', mail('eli'), '0015g00000000A1']]),
    'Opportunity.csv': csv([['Id', 'Name', 'StageName', 'Amount', 'CloseDate', 'AccountId', 'IsClosed', 'IsWon'],
      ['0065g00000000A1', 'Seed drills', 'Prospecting', '9000', '2027-06-30', '0015g00000000A1', 'false', 'false']]),
  });
}

/** On a computer, every page of the move lights Import in Setup's row. */
async function lit(page: Page) {
  if (!phone()) await expect(page.locator('nav.top-b a[aria-current=page]')).toHaveText('Import');
}

type Json = Record<string, any>;
/** What the engine said of its Zendesk pull, state by state. */
const pulled = (): Json => JSON.parse(readFileSync(join(test.info().config.rootDir, 'pulled.json'), 'utf8'));
const withRun = (plan: Json, run: Json) => ({ ...plan, run: { ...plan['run'], ...run } });

async function answer(page: Page, path: RegExp, body: unknown) {
  await page.unroute(path);
  await page.route(path, r => r.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify(body) }));
}

test('connecting each system: what comes across is said before a key is asked for', async ({ page }) => {
  for (const [v, name, theirs, lands] of [['salesforce', 'Salesforce', 'Opportunity', 'Opportunities, with their contact roles and products'], ['hubspot', 'HubSpot', 'Deals', 'Opportunities, on their company’s account'],
    ['zendesk', 'Zendesk', 'Tickets', 'Cases, with their priority, type and tags']]) {
    await page.goto(`/setup/import/from/${v}`);
    await expect(page.getByRole('button', { name: 'Connect and pull' })).toBeDisabled();
    await expect(page.getByRole('heading', { level: 1 })).toHaveText(`From ${name}`);
    // The same track as every screen of a move, at its first step.
    await at(page, 'Connect');
    await expect(page.getByRole('list', { name: 'The move, step by step' }).locator('li b')).toHaveText(['Connect', 'Pull', 'Map', 'Trial run', 'Move', 'Check', 'Finish'], { useInnerText: false });
    // What to make there and what to turn on is on the page, not behind an (i).
    await expect(page.getByRole('region', { name: `Make the key in ${name}` }).getByRole('listitem').first()).toBeVisible();
    // What comes across, for this system: its own words on the left, where each lands on the right; then what is rebuilt and what stays.
    const what = page.getByRole('region', { name: 'What comes across' });
    await expect(what.locator('li', { hasText: theirs }).first()).toContainText(lands);
    await expect(what.getByText('Listed to rebuild here, not moved')).toBeVisible();
    await expect(what.getByText('Stays behind')).toBeVisible();
    await expect(page.locator('main .btn.primary')).toHaveCount(1);
    await lit(page);
    await flat(page);
    await whole(page, `26-pull-${v}`);
  }
  // Zendesk's older key is a plain button away, and says how long it works.
  await page.getByRole('button', { name: 'I have an API token' }).click();
  await expect(page.getByText('Admin’s email')).toBeVisible();
  await expect(page.getByText('works until April 30, 2027')).toBeVisible();
  await whole(page, '26-pull-zendesk-token');
  // Zendesk's client identifier isn't secret: only its secret shows dots, and the page where both are is a press away once the address is typed.
  await page.goto('/setup/import/from/zendesk');
  await expect(page.locator('input[name=client_id]')).toHaveAttribute('type', 'text');
  await expect(page.locator('input[name=secret]')).toHaveAttribute('type', 'password');
  await expect(page.getByRole('link', { name: 'Open its OAuth clients' })).toHaveCount(0);
  await page.locator('input[name=address]').fill('northwind');
  await expect(page.getByRole('link', { name: 'Open its OAuth clients' })).toHaveAttribute('href', 'https://northwind.zendesk.com/admin/apps-integrations/apis/oauth-clients');
  await part(page, page.getByRole('form', { name: 'Paste it here' }), '26-pull-zendesk-open');

  // An address that isn't Salesforce's own is refused before anything is called.
  await page.goto('/setup/import/from/salesforce');
  await page.locator('input[name=address]').fill('acme.example.com');
  await page.locator('input[name=client_id]').fill('3MVG9-not-a-real-key');
  await page.locator('input[name=secret]').fill('not-a-real-secret');
  await page.getByRole('button', { name: 'Connect and pull' }).click();
  await expect(page.getByText("That isn’t Salesforce’s own address.")).toBeVisible();
  await expect(page.locator('input[name=secret]')).toHaveAttribute('type', 'password');
  await part(page, page.getByRole('form', { name: 'Paste it here' }), '26-pull-refused');

  // A CRM that can't keep a key says so before anything is pasted.
  await answer(page, /\/api\/setup\/pulls$/, { can_keep_keys: false });
  await page.goto('/setup/import/from/hubspot');
  await expect(page.getByText('This CRM can’t keep secrets yet')).toBeVisible();
  await expect(page.getByRole('textbox')).toHaveCount(0);
  // Not a dead end: who switches keys on is said on the page, and the way that needs none is the filled button.
  await expect(page.getByText('ask llocal to switch keys on for this CRM')).toBeVisible();
  // The same track as every screen of a move, waiting at Connect and saying why.
  await at(page, 'Connect', 'No key kept yet');
  await expect(page.getByRole('link', { name: 'Move by file instead' })).toHaveAttribute('href', '/setup/import');
  await wordless(page);
  await whole(page, '26-pull-no-key');
});

test('a pull, from its first page to its end: pulling, waiting, mapping, the trial, the check, finishing, to rebuild', async ({ page }) => {
  test.setTimeout(90_000);
  const p = pulled();
  for (const plan of [p['tried']['plan'], p['done']['plan'], p['finished']]) plan['run']['id'] = 902;
  await answer(page, /\/api\/work$/, { more: false });

  // Begun: before anything there is read, it is a pull from the first moment, never a paused upload, and the open page works it.
  await answer(page, /\/api\/setup\/imports\/900$/, p['begun']);
  const works = page.waitForRequest(r => r.url().endsWith('/api/work'), { timeout: 10_000 });
  await page.goto('/setup/import/900');
  const pulling = page.getByRole('status', { name: 'Pulling' });
  await expect(pulling.getByRole('heading')).toContainText('Pulling from Zendesk');
  await expect(pulling.getByText('Reading what is there')).toBeVisible();
  await expect(page.getByText('The upload is paused')).toHaveCount(0);
  await at(page, 'Pull');
  await works;
  await whole(page, '26-pull-begun');

  // Pulling: the CRM's nouns with Zendesk's behind them, each with how far it has come.
  await answer(page, /\/api\/setup\/imports\/900$/, { ...p['pulling'], runs_by_itself: true });
  await page.goto('/setup/import/900');
  await expect(pulling.getByRole('heading')).toContainText('Pulling from Zendesk');
  await expect(pulling.getByRole('heading')).toContainText('northwind.zendesk.com');
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('From Zendesk, Dec 6');
  await expect(pulling.locator('li', { hasText: 'Accounts' })).toContainText('from Organizations');
  await expect(pulling.locator('li', { hasText: 'Accounts' }).locator('.n')).toHaveText('2 of 4');
  await at(page, 'Pull', '2 records');
  // It says whether the page may be left, and what comes next.
  await expect(pulling.getByText('You can leave')).toBeVisible();
  await expect(pulling.getByText('nothing moves before that')).toBeVisible();
  // What has not begun, and has no count yet, says so: never a bare 0.
  await expect(pulling.locator('li .n', { hasText: /^0$/ })).toHaveCount(0);
  await expect(page.locator('main .btn.primary:visible')).toHaveCount(0);
  await wordless(page);
  await lit(page);
  await flat(page);
  await whole(page, '26-pull-progress');

  // Waiting on Zendesk's limit: why, and that it goes on. Where the CRM is run on a schedule, the page may be left.
  await answer(page, /\/api\/setup\/imports\/900$/, { ...p['waiting'], runs_by_itself: true });
  await page.reload();
  await expect(pulling.getByText('Zendesk asked the CRM to slow down: the pull waits for its limit, then carries on.')).toBeVisible();
  await expect(pulling.getByText('You can leave')).toBeVisible();
  await at(page, 'Pull', 'Waiting');
  await expect(pulling.locator('li', { hasText: 'Accounts' }).locator('.n')).toHaveText('4 of 4');
  await whole(page, '26-pull-waiting');

  // A pull that stops as the page looks on says so, why, and how to go on: it never goes on reading.
  for (const stop of ['failed', 'refused']) p[stop]['run']['id'] = 900;
  await answer(page, /\/api\/setup\/imports\/900$/, p['begun']);
  await page.reload();
  await expect(pulling.getByText('Reading what is there')).toBeVisible();
  await answer(page, /\/api\/setup\/imports\/900$/, p['failed']);
  await expect(page.getByRole('alert').getByRole('heading')).toHaveText('The pull stopped', { timeout: 10_000 });
  await expect(page.getByText('Reading what is there')).toHaveCount(0);
  await expect(page.getByRole('alert')).toContainText('Zendesk answered 400');
  await at(page, 'Pull', 'Stopped');
  // The key is still kept: pulling again with it is the next act, and another key is a press away.
  await filled(page, 'Pull again');
  await expect(page.getByRole('link', { name: 'Connect again' })).toHaveAttribute('href', '/setup/import/from/zendesk');
  await whole(page, '26-pull-failed');
  await answer(page, /\/api\/setup\/imports\/905$/, withRun(p['begun'], { id: 905 }));
  await page.route(/\/api\/setup\/imports\/900\/again$/, r => r.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ ...p['begun']['run'], id: 905 }) }));
  await page.getByRole('button', { name: 'Pull again' }).click();
  await page.waitForURL(/\/setup\/import\/905$/);
  await expect(pulling.getByText('Reading what is there')).toBeVisible();
  // A page that can no longer look says so, with a way to look again, rather than seeming to read on.
  await page.unroute(/\/api\/setup\/imports\/905$/);
  await page.route(/\/api\/setup\/imports\/905$/, r => r.abort());
  await expect(page.getByRole('alert').getByRole('heading')).toHaveText('This move didn’t load', { timeout: 10_000 });
  await expect(page.getByRole('alert').getByRole('button', { name: 'Try again' })).toBeVisible();
  await whole(page, '26-pull-unreachable');
  await page.unroute(/\/api\/setup\/imports\/905$/);
  // A key Zendesk no longer takes can't pull again: connecting again with a new one is the one way on, as its sentence says.
  await answer(page, /\/api\/setup\/imports\/900$/, p['refused']);
  await page.goto('/setup/import/900');
  await expect(page.getByRole('alert')).toContainText('Zendesk didn’t accept the key.');
  await filled(page, 'Connect again');
  await expect(page.getByRole('button', { name: 'Pull again' })).toHaveCount(0);
  await whole(page, '26-pull-key-refused');
  // One whose work gave up offers to carry on.
  await answer(page, /\/api\/setup\/imports\/900$/, withRun(p['waiting'], { waiting: '', stuck_job: 41 }));
  await page.goto('/setup/import/900');
  await expect(page.getByRole('alert').getByRole('heading')).toHaveText('It stopped part-way');
  await at(page, 'Pull', 'Stopped');
  await filled(page, 'Carry on');
  await whole(page, '26-pull-stuck');
  // A trial whose work gave up kept nothing: it can be put away as well as carried on.
  await answer(page, /\/api\/setup\/imports\/900$/, withRun(p['mapping'], { state: 'loading', is_dry_run: true, stuck_job: 41 }));
  await page.goto('/setup/import/900');
  await expect(page.getByRole('alert').getByRole('heading')).toHaveText('It stopped part-way');
  await expect(page.getByRole('alert').getByRole('button', { name: 'Discard this move' })).toBeVisible();
  await filled(page, 'Carry on');
  await part(page, page.getByRole('alert'), '26-pull-trial-stuck');

  // Mapped: the accounts Salesforce brought already are each shown for a yes or a no, with why they look the same.
  let matches: Json[] = p['matches'];
  await answer(page, /\/api\/setup\/imports\/901$/, withRun(p['mapping'], { id: 901 }));
  await page.route(/\/api\/setup\/imports\/901\/matches$/, r => {
    if (r.request().method() === 'PUT') { const said = JSON.parse(r.request().postData()!); matches = matches.map(m => (m['source_id'] === said.source_id ? { ...m, is_same: said.is_same } : m)); }
    return r.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify(matches) });
  });
  await page.goto('/setup/import/901');
  const same = page.getByRole('region', { name: 'Same accounts' });
  await expect(same).toBeVisible();
  // Zendesk's hold is On hold by itself: nothing is red.
  await at(page, 'Map');
  await expect(step(page, 'Pull').locator('.meta')).toHaveText('9 records', { useInnerText: false });
  await expect(page.getByRole('region', { name: 'Ready to try' }).getByRole('heading')).toContainText('9 records to move');
  // Each is taken as the same until someone says otherwise, and the card at the top says so before the trial.
  const ready = page.getByRole('region', { name: 'Ready to try' });
  await expect(ready).toContainText('3 accounts are ones already here from Salesforce: each is joined, not made again.');
  for (const yes of await same.getByRole('button', { name: /^Yes, / }).all()) await expect(yes).toHaveAttribute('aria-pressed', 'true');
  // Why two look the same is said in words, and the choice is two words, not two glyphs.
  await expect(same.locator('li', { hasText: 'LP Holdings' })).toContainText('From Salesforce: its Zendesk id holds this one’s id');
  await same.getByRole('button', { name: 'Yes, Prairie Seed is Prairie Seed Co' }).click();
  await expect(same.getByRole('button', { name: 'Yes, Prairie Seed is Prairie Seed Co' })).toHaveAttribute('aria-pressed', 'true');
  await expect(same.getByRole('button', { name: 'Yes, Prairie Seed is Prairie Seed Co' })).toHaveText('Same');
  await same.getByRole('button', { name: 'No, LP Holdings is another account' }).click();
  await expect(same.getByRole('button', { name: 'No, LP Holdings is another account' })).toHaveAttribute('aria-pressed', 'true');
  await expect(ready).toContainText('2 accounts are ones already here from Salesforce');
  await part(page, same, '26-pull-matches-deciding');
  // All three are the same accounts, as the move that follows was told.
  await same.getByRole('button', { name: 'Yes, LP Holdings is Laramie Plains Ltd' }).click();
  await same.getByRole('button', { name: 'Yes, Granite Works is Granite Works Inc' }).click();
  await expect(ready).toContainText('3 accounts are ones already here from Salesforce');
  // A person there keeps their name, and stands on their organization's account; a team there is said to be a team.
  const fields = page.getByRole('region', { name: 'Fields' });
  await fields.getByRole('button', { name: /^All/ }).click();
  await expect(fields.getByRole('combobox', { name: 'What First name fills' })).toHaveValue('first_name');
  await expect(fields.getByRole('combobox', { name: 'What Organization fills' })).toHaveValue('account_id');
  await fields.getByRole('button', { name: /^To look at/ }).click();
  await expect(page.getByRole('region', { name: 'People' }).locator('li', { hasText: 'Support' })).toContainText('The team Support here');
  await wordless(page);
  await flat(page);
  await whole(page, '26-pull-matches');
  await part(page, same, '26-pull-matches-same');
  await part(page, fields, '26-pull-matches-fields');
  await part(page, page.getByRole('region', { name: 'People' }), '26-pull-matches-people');

  // Tried: the same nine records, the one file that would not come said with why.
  await answer(page, /\/api\/setup\/imports\/902$/, p['tried']['plan']);
  await answer(page, /\/api\/setup\/imports\/902\/report/, p['tried']['check']);
  await answer(page, /\/api\/setup\/imports\/902\/matches$/, []);
  await page.goto('/setup/import/902');
  await expect(page.locator('.mv-line')).toHaveText('All 9 records would come across. 1 needs a look.');
  await at(page, 'Move', '9 records');
  await filled(page, 'Move 9 records');
  await expect(page.getByRole('link', { name: 'Look at the 1' })).toBeVisible();
  // A trial speaks of what would happen, never of what did: the file would be refused, and won't come.
  const would = page.getByRole('region', { name: 'Counted' });
  await expect(would.locator('li', { hasText: 'Files' })).toContainText('1 would be refused: each is listed below with why.');
  await expect(would.locator('li', { has: page.locator('b', { hasText: /^Accounts$/ }) })).toContainText('3 would be joined');
  await expect(page.getByRole('region', { name: 'Needs a look' }).locator('li', { hasText: 'video.mp4' })).toContainText('so it won’t come');
  await expect(page.locator('main')).not.toContainText('didn’t come');
  await whole(page, '26-pull-dry');

  // Moved: every figure the pull, the mapping and the trial gave is the figure here.
  let finished = false;
  await page.unroute(/\/api\/setup\/imports\/902$/);
  await page.route(/\/api\/setup\/imports\/902$/, r => r.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify(finished ? p['finished'] : p['done']['plan']) }));
  await answer(page, /\/api\/setup\/imports\/902\/report/, p['done']['check']);
  await page.route(/\/api\/setup\/imports\/902\/finish$/, r => { finished = true; return r.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify(p['finished']['run']) }); });
  await page.reload();
  const check = page.getByRole('region', { name: 'The check' });
  await expect(check.locator('.mv-line')).toHaveText('All 9 records came across. 1 needs a look.');
  await expect(check.locator('.mv-sides2 .mv-big')).toHaveText(['9', '9']);
  await expect(check.locator('.mv-with .mv-chip')).toHaveText(['3 activities', '1 file']);
  await at(page, 'Check', '1 to look at');
  await expect(step(page, 'Move').locator('.meta')).toHaveText('9 of 9', { useInnerText: false });
  // What needs a look is the next thing to do, and is said: the file over the limit, by what it is.
  await filled(page, 'Look at the 1');
  const counted = page.getByRole('region', { name: 'Counted' });
  await expect(counted.locator('li', { has: page.locator('b', { hasText: /^Files$/ }) }).locator('.n')).toHaveText(['2', '1']);
  await expect(counted.locator('li', { hasText: 'Files' })).toContainText('1 was refused: each is listed below with why.');
  await expect(counted.locator('li', { has: page.locator('b', { hasText: /^Accounts$/ }) })).toContainText('from Organizations');
  await expect(counted.locator('li', { has: page.locator('b', { hasText: /^Accounts$/ }) })).toContainText('3 joined');
  await expect(page.getByRole('region', { name: 'Needs a look' }).locator('li', { hasText: 'video.mp4' })).toContainText('It is over 25 MB, the most this CRM keeps, so it didn’t come. It is still in Zendesk.');
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('From Zendesk, Dec 6');
  // Until the switch: what to do meanwhile is said on the page; Finish waits its turn.
  const until = page.getByRole('region', { name: 'Until the day you switch' });
  await expect(until).toContainText('once more on the day you switch; then make it read-only there');
  await expect(until.getByRole('button', { name: 'Pull what changed' })).toBeVisible();
  await wordless(page);
  await lit(page);
  await flat(page);
  await whole(page, '26-pull-done');
  await part(page, counted, '26-pull-done-counted');
  await part(page, page.getByRole('region', { name: 'Needs a look' }), '26-pull-done-look');
  // The three accounts said to be the same are listed as joined, apart from what needs a look.
  const joined = page.getByRole('region', { name: 'Joined to another record' });
  await expect(joined.locator('li')).toHaveCount(3);
  await part(page, joined, '26-pull-done-joined');
  await part(page, until, '26-pull-done-switch');
  await until.getByRole('button', { name: 'Finish', exact: true }).click();
  await expect(page.getByRole('dialog')).toBeVisible();
  await quietly(page.getByRole('dialog').getByRole('button', { name: 'Not yet' }), page.getByRole('dialog').getByRole('button', { name: 'Finish' }));
  await shot(page, '26-pull-finish-ask', false);
  await page.getByRole('dialog').getByRole('button', { name: 'Finish' }).click();
  // The end is an ending: what is here, that nothing more is pulled, and the track says so.
  await expect(until.getByRole('heading')).toHaveText('Finished');
  await expect(until).toContainText('nothing more is pulled from Zendesk');
  await expect(step(page, 'Finish').locator('.meta')).toHaveText('Key removed', { useInnerText: false });
  await expect(until.getByRole('button')).toHaveCount(0);
  // Finished, the key is gone and Finish is done; the one thing the check left to look at still waits, in amber, where the page says it does.
  await expect(step(page, 'Finish')).toHaveClass(/ok/);
  await expect(step(page, 'Check')).toHaveClass(/waits/);
  await at(page, 'Check', '1 to look at');
  await whole(page, '26-pull-finished');
  await part(page, until, '26-pull-finished-switch');
  // Once Undo's last day has gone, the page says so, and offers no Undo.
  await page.unroute(/\/api\/setup\/imports\/902$/);
  await answer(page, /\/api\/setup\/imports\/902$/, withRun(p['finished'], { undo_until: '2026-11-20' }));
  await page.reload();
  await expect(page.getByText('Undo ended Nov 20')).toBeVisible();
  await expect(page.getByRole('button', { name: /Undo the move/ })).toHaveCount(0);

  // To rebuild: each thing Zendesk did, by kind, in words; what maps is drafted switched off, and each draft opens.
  let drafted: Record<number, string> = {};
  const plan = () => ({ ...p['finished'], drafted });
  await page.unroute(/\/api\/setup\/imports\/902$/);
  await page.route(/\/api\/setup\/imports\/902$/, r => r.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify(plan()) }));
  await page.route(/\/api\/setup\/imports\/902\/drafts$/, r => {
    (p['finished']['not_moved'] as Json[]).forEach((a, i) => { if (a['draft']) drafted[i] = `${a['draft']['kind']}:${i + 1}`; });
    return r.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify(plan()) });
  });
  await page.goto('/setup/import/902/rebuild');
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('To rebuild');
  await expect(page.getByRole('region', { name: 'Drafts' }).getByRole('heading')).toHaveText('7 things Zendesk did that aren’t records');
  // The same track as the move it belongs to.
  await at(page, 'Check', '1 to look at');
  // A group is a team to make at llocal, never an automation; a rule's words say whom it mails.
  await expect(page.getByRole('region', { name: 'Teams' }).getByText('Teams are made at llocal')).toBeVisible();
  await expect(page.getByRole('region', { name: 'Automations' }).locator('li', { hasText: 'Notify requester' })).toContainText('mail the requester “We got it”');
  await expect(page.getByRole('region', { name: 'Saved replies' }).locator('li', { hasText: 'Belt shipped' })).toContainText('Replies “A new belt is on its way”');
  await filled(page, 'Draft the 3 that can be, switched off');
  await wordless(page);
  await lit(page);
  await flat(page);
  await whole(page, '26-rebuild');
  await page.getByRole('button', { name: 'Draft the 3 that can be, switched off' }).click();
  // Drafted, each opens where it now is: the three the button named, and nothing is offered twice.
  await expect(page.getByRole('region', { name: 'Automations' }).getByRole('link', { name: 'Open the draft' })).toHaveAttribute('href', /\/setup\/flows\/\d+$/);
  await expect(page.getByRole('link', { name: 'Open the draft' })).toHaveCount(3);
  await expect(page.getByRole('button', { name: /^Draft the/ })).toHaveCount(0);
  await expect(page.getByRole('region', { name: 'Drafts' }).locator('.mv-chip')).toHaveText(['3 drafted', '4 to make by hand']);
  // The view Zendesk had is made by hand on the list of what it was a view of.
  await expect(page.getByRole('region', { name: 'Views and lists' }).getByRole('link', { name: 'Make it by hand' })).toHaveAttribute('href', '/o/case');
  await page.locator('.toast').getByRole('button', { name: 'Dismiss' }).click();
  await expect(page.locator('.toast')).toHaveCount(0);
  await whole(page, '26-rebuild-drafted');
  // Where the mapping left tickets out, nothing about tickets is offered as a draft: each says why, before anything is pressed.
  const without = structuredClone(p['finished']) as Json;
  (without['mapping']['objects'] as Json[]).find(o => o['source'] === 'tickets')!['to'] = '';
  await answer(page, /\/api\/setup\/imports\/904$/, withRun(without, { id: 904 }));
  await answer(page, /\/api\/setup\/imports\/904\/report/, p['done']['check']);
  await page.goto('/setup/import/904/rebuild');
  await expect(page.getByRole('region', { name: 'Automations' }).locator('li', { hasText: 'Notify requester' })).toContainText('Couldn’t be drafted: what it is about was left out of the move');
  await expect(page.getByRole('button', { name: /^Draft the/ })).toHaveCount(0);
  await expect(page.getByRole('region', { name: 'Drafts' }).locator('.mv-chip')).toHaveText(['7 to make by hand']);
  await part(page, page.getByRole('region', { name: 'Automations' }), '26-rebuild-left-out');
  // A HubSpot pull lists no workflow: with nothing listed, the move still leads to To rebuild, and there the person's agent is handed the rest.
  await answer(page, /\/api\/setup\/imports\/903$/, withRun({ ...p['finished'], not_moved: [] }, { id: 903, kind: 'hubspot' }));
  await answer(page, /\/api\/setup\/imports\/903\/report/, p['done']['check']);
  await page.goto('/setup/import/903');
  const toRebuild = page.getByRole('link', { name: 'To rebuild' });
  await expect(toRebuild).toContainText('Nothing listed');
  await expect(toRebuild).toContainText('Your agent can still read the workflows, sequences, forms, reports and dashboards in HubSpot and rebuild them here, switched off.');
  await toRebuild.click();
  await page.waitForURL(/\/setup\/import\/903\/rebuild$/);
  await expect(page.getByRole('heading', { name: 'Nothing listed' })).toBeVisible();
  await expect(page.getByText('Nothing to rebuild')).toHaveCount(0);
  await page.context().grantPermissions(['clipboard-read', 'clipboard-write']).catch(() => undefined);
  await page.getByRole('button', { name: 'Copy for your agent' }).click();
  expect(await page.evaluate(() => navigator.clipboard.readText())).toMatch(/^Use the skill at \S+\/skills\/crm-rebuild-automations to rebuild in the CRM at /);
  await expect(page.locator('main .btn.primary:visible')).toHaveCount(0);
  await wordless(page);
  await whole(page, '26-rebuild-empty');
});

test('Salesforce’s Data Export comes across by file', async ({ page }) => {
  test.setTimeout(120_000);
  await page.goto('/setup/import');
  await expect(page.getByRole('button', { name: 'Choose a file' })).toBeVisible();
  // Its org is its run's own, as its names are: a second width's run in the same CRM finds no mapping the first kept.
  const tag = unique('x');
  await page.locator('.mv-drop input[type=file]').setInputFiles({ name: `WE_00D5g000000Northwind${tag === 'x' ? '' : tag}_1.zip`, mimeType: 'application/zip', buffer: dataExport(tag) });
  await page.waitForURL(/\/setup\/import\/\d+$/, { timeout: 20_000 });
  await expect(page.getByRole('button', { name: 'Start trial run' })).toBeEnabled({ timeout: 20_000 });
  await expect(page.getByRole('heading', { level: 1 })).toHaveText(/^From Salesforce, [A-Z][a-z]{2} \d{1,2}$/);
  // A file's track: uploaded and read, never connected or pulled.
  await expect(page.getByRole('list', { name: 'The move, step by step' }).locator('li b')).toHaveText(['Upload', 'Read', 'Map', 'Trial run', 'Move', 'Check'], { useInnerText: false });
  await at(page, 'Map');
  // A field there is named by its label; what Salesforce calls it waits behind an (i).
  const fields = page.getByRole('region', { name: 'Fields' });
  await fields.getByRole('button', { name: /^(All|Show them)/ }).click();
  await expect(fields.locator('.mv-src b', { hasText: /^Region$/ })).toBeVisible();
  await wordless(page);
  await lit(page);
  await flat(page);
  await whole(page, '26-export-mapping');
  await page.getByRole('button', { name: 'Move it now' }).click();
  await expect(page.locator('.mv-line')).toHaveText(/came across/, { timeout: 40_000 });
  await expect(page.locator('.mv-line')).toHaveText('All 4 records came across.');
  // A file never had a key: nothing about finishing, and no step for it.
  await expect(page.getByRole('region', { name: 'Until the day you switch' })).toHaveCount(0);
  await expect(page.getByRole('list', { name: 'The move, step by step' }).locator('li b', { hasText: 'Finish' })).toHaveCount(0);
  // Its people: Erin is not here yet, and her records wait for her.
  const erin = page.getByRole('region', { name: 'Whose records' }).locator('li', { hasText: 'Erin Voss' });
  await expect(erin).toContainText('Not here yet');
  await wordless(page);
  await flat(page);
  await whole(page, '26-export-check');
  // Or handed to someone here now: what waited under her name is theirs.
  await erin.getByRole('combobox', { name: 'Who has Erin Voss’s records' }).selectOption({ index: 1 });
  await expect(erin).toContainText('Theirs went to');
  await part(page, page.getByRole('region', { name: 'Whose records' }), '26-export-handed');
  await page.getByRole('button', { name: /Undo the move/ }).click();
  await page.getByRole('dialog').getByRole('button', { name: 'Undo the move' }).click();
  await expect(page.getByRole('region', { name: 'Undone' }).locator('.mv-line')).toHaveText(/^Removed 4 records/, { timeout: 30_000 });
});
