import { expect, test } from '@playwright/test';
import type { Locator, Page } from '@playwright/test';
import { phone, shot as photo } from './kit';

// Slack in and alerts out, on the screens. Slack is not connected in the demo, so what the server
// says once it is (its own tests make each of these for real) is answered here: Connections with a
// tested app, the conversations it reads, the alert log, the channels a flow may post to, and a
// record's timeline with messages from Slack. Nothing here writes to the demo.

const local = /http:\/\/(?:localhost|127\.0\.0\.1):\d+/g;
const shown = (text: string) => text.replace(local, 'https://crm.alderwood.example').replace(/localhost|127\.0\.0\.1/g, 'crm.alderwood.example');
// A computer's whole page is taken from its top; on a phone the screen shows a thing from its top, below the pinned bar.
async function shot(page: Page, name: string) {
  if (!phone()) await page.evaluate(() => scrollTo(0, 0));
  await photo(page, name);
}
const into = (l: Locator) => l.evaluate(e => { e.scrollIntoView({ block: 'start' }); scrollBy(0, -80); });
const noSideways = async (page: Page) => expect(await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)).toBeLessThanOrEqual(0);
const stamp = (minutesAgo: number) => new Date(Date.now() - minutesAgo * 60_000).toISOString().slice(0, 19) + 'Z';
const json = (page: Page, path: string) => page.request.get(path).then(r => r.json());
type Named = { id: number; name: string };
const records = async (page: Page, object: string, n: number): Promise<Named[]> => (await json(page, `/api/records/${object}?limit=${n}&fields=name`)).records;

test.beforeEach(async ({ context }) => {
  await context.grantPermissions(['clipboard-read', 'clipboard-write']).catch(() => undefined);
});

/** Connections as the server answers once Slack is tested, its app lacking what the old manifest left out, or nothing. */
async function slackTested(page: Page, lacks: string[]) {
  await page.route('**/api/connections', async r => {
    const got = await r.fetch(), d = await got.json(), at = stamp(30);
    for (const a of d.apps) {
      if (a.kind === 'slack') Object.assign(a, { state: 'ready', has_secret: true, tested_as: 'Alderwood Kitchen', tested_at: at, lacks });
      // Google as the demo has it: a spec run before saves its app and leaves it untested, which opens its path with its Test filled.
      if (a.kind === 'google') a.client_id = '';
    }
    d.connections.push({ id: 9001, system: 'slack', account: 'alderwood.slack.com', user_id: 1, 'user_id.name': 'Maya Okafor', state: 'connected', error: '', connected_at: at, expires_at: null, disconnected_at: null, mailboxes: [], failures: [],
      granted: ['chat:write', 'chat:write.public', 'users:read', 'users:read.email', 'commands', 'links:read', 'links:write', 'channels:read', ...(lacks.length ? [] : ['channels:history', 'groups:history', 'mpim:history', 'groups:read', 'mpim:read', 'files:read'])] });
    await r.fulfill({ response: got, body: shown(JSON.stringify(d)) });
  });
}
const channels = [{ id: 'C0DEALS', name: 'deals', is_private: false, is_shared: false }, { id: 'C0LEAD', name: 'leadership', is_private: true, is_shared: false }, { id: 'C0NW', name: 'northwind-alderwood', is_private: false, is_shared: true }];

// An app made before the CRM read conversations: Working, with the amber line and the three steps
// in sight, the manifest's Copy the one filled button, and Test after them.
test('Slack made from an older manifest says to update it, the steps in sight', async ({ page }) => {
  await slackTested(page, ['channels:history', 'groups:history', 'mpim:history']);
  await page.goto('/setup/connections');
  const card = page.getByRole('region', { name: 'Slack', exact: true });
  await expect(card).toContainText('Working');
  await expect(card.locator('.cx-note')).toHaveText('Update the app to read conversations');
  const steps = card.getByRole('list', { name: 'Update the app to read conversations' });
  await expect(steps.getByRole('listitem')).toHaveCount(4);
  await expect(steps.getByRole('link', { name: 'Open Slack' })).toHaveAttribute('href', 'https://api.slack.com/apps');
  await expect(steps.getByRole('button', { name: 'Test', exact: true })).toBeVisible();
  await expect(page.locator('.btn.primary:visible')).toHaveCount(1);
  await expect(steps.getByRole('button', { name: 'Copy manifest' })).toHaveClass(/primary/);
  // Nothing is read until it is updated: no conversations yet, and the alert log is one press away.
  await expect(card.getByRole('list', { name: 'Conversations', exact: true })).toHaveCount(0);
  await expect(card.getByRole('link', { name: 'Alert log' })).toHaveAttribute('href', '/setup/alerts');
  await noSideways(page);
  await steps.getByRole('button', { name: 'Copy manifest' }).click();
  expect(JSON.parse(await page.evaluate(() => navigator.clipboard.readText())).settings.event_subscriptions.request_url).toMatch(/\/slack$/);
  await into(card);
  await shot(page, 'slack-update');
});

// Each conversation the app is in: its kind, its name (the lock on a private one), who is outside,
// the account it lands on and why, and how its reading stands; tied to an account by hand, never
// read, or left to its members' domains, each a press; the line that invites the app to another,
// quietly under them. With none, that line is the card's one act.
test('the conversations Slack reads: tie one by hand, never read another, and none at all', async ({ page }) => {
  const [north, harbor, field] = await records(page, 'account', 3);
  // An account opened lately on this device: the tie's search offers it before anything is typed.
  await page.addInitScript(r => localStorage.setItem('crm.recent', r), JSON.stringify([{ object: 'account', id: harbor.id, name: harbor.name, at: Date.now() }]));
  let rooms: Record<string, unknown>[] = [
    { id: 'C0NW', kind: 'shared', name: 'northwind-alderwood', is_private: false, is_member: true, reads: true, account_id: north.id, 'account_id.name': north.name, reason: 'domain',
      outside: ['dana@northwind.example', 'li@northwind.example', 'pat@orchard.example', 'slack:U07HIDDEN'], kept: 128, read_at: stamp(4), filling: false, error: '', checked_at: stamp(4) },
    { id: 'C0HB', kind: 'shared', name: 'harbor-orders', is_private: true, is_member: true, reads: true, account_id: harbor.id, 'account_id.name': harbor.name, reason: 'domain',
      outside: ['ops@harborsupply.example'], kept: 0, read_at: null, filling: true, error: '', checked_at: stamp(1) },
    { id: 'C0FS', kind: 'shared', name: 'fieldstone-events', is_private: false, is_member: true, reads: true, account_id: field.id, 'account_id.name': field.name, reason: 'domain',
      outside: ['events@fieldstone.example'], kept: 41, read_at: stamp(300), filling: false, error: 'Slack says the app can’t read this channel any more: invite it again with /invite.', checked_at: stamp(20) },
    { id: 'G0MP', kind: 'mpim', name: 'mpdm-maya--dana--li-1', is_private: true, is_member: true, reads: true, account_id: north.id, 'account_id.name': north.name, reason: 'put',
      outside: ['dana@northwind.example'], kept: 12, read_at: stamp(95), filling: false, error: '', checked_at: stamp(95) },
    { id: 'C0SL', kind: 'internal', name: 'sales', is_private: false, is_member: true, reads: false, account_id: null, 'account_id.name': null, reason: null, outside: [], kept: 0, read_at: null, filling: false, error: '', checked_at: null },
  ];
  const puts: Record<string, unknown>[] = [];
  await slackTested(page, []);
  await page.route('**/api/setup/slack/reading', r => r.fulfill({ json: { ready: true, lacks: [], rooms } }));
  await page.route('**/api/setup/slack/reading/*', async r => {
    const id = decodeURIComponent(r.request().url().split('/').pop()!), body = r.request().postDataJSON(), was = rooms.find(x => x.id === id)!;
    puts.push({ id, ...body });
    const now = body.account_id
      ? { ...was, reads: true, account_id: body.account_id, 'account_id.name': [north, harbor, field].find(a => a.id === body.account_id)!.name, reason: 'put', filling: true }
      : body.off ? { ...was, reads: false, reason: 'off', account_id: null, 'account_id.name': null, error: '' } : { ...was, reason: 'domain' };
    rooms = rooms.map(x => (x.id === id ? now : x));
    await r.fulfill({ json: now });
  });
  await page.goto('/setup/connections');
  const card = page.getByRole('region', { name: 'Slack', exact: true });
  const list = card.getByRole('list', { name: 'Conversations', exact: true });
  await expect(list.getByRole('listitem')).toHaveCount(5);
  const row = (name: string) => list.getByRole('listitem', { name, exact: true });
  // Shared with another company, read by domain four minutes ago, and who is outside in it.
  await expect(row('#northwind-alderwood')).toContainText('Shared with another company');
  await expect(row('#northwind-alderwood').locator('.sl-d')).toHaveText(['northwind.example', 'orchard.example', '1 more']);
  await expect(row('#northwind-alderwood').getByRole('link', { name: north.name })).toHaveAttribute('href', `/o/account/${north.id}`);
  await expect(row('#northwind-alderwood')).toContainText('by domain');
  await expect(row('#northwind-alderwood')).toContainText('Read 4m ago');
  await expect(row('#northwind-alderwood')).toContainText('128 messages kept');
  await expect(row('#harbor-orders')).toContainText('Reading back');
  await expect(row('#harbor-orders').locator('.sl-n .i-lock')).toHaveCount(1);
  await expect(row('#fieldstone-events').locator('.late')).toContainText('invite it again');
  await expect(row('maya, dana, and li')).toContainText('Group message');
  await expect(row('maya, dana, and li')).toContainText('by hand');
  await expect(row('maya, dana, and li').getByRole('button', { name: 'Let its domains decide' })).toBeVisible();
  await expect(row('#sales')).toContainText('Your company’s own');
  await expect(row('#sales')).toContainText('Not read');
  await expect(row('#sales').getByRole('button', { name: 'Never read' })).toHaveCount(0);
  // Inviting the app to another channel stays in sight, quietly: a list in good order has no filled button.
  const another = card.locator('.sl-more');
  await expect(another).toContainText('Another channel to read');
  await expect(another.locator('code')).toHaveText(/^\/invite @.+ CRM$/);
  await expect(another.getByRole('button', { name: 'Copy the line' })).not.toHaveClass(/primary/);
  await expect(page.locator('.btn.primary:visible')).toHaveCount(0);
  await noSideways(page);
  await into(list);
  await shot(page, 'slack-conversations');

  // The company's own channel, tied by hand: the picker says everything said there will be kept. Its search has the
  // focus, and before anything is typed offers the accounts opened lately.
  await row('#sales').getByRole('button', { name: 'Tie to an account' }).click();
  const dialog = page.getByRole('dialog', { name: 'Tie #sales to an account' });
  await expect(dialog.locator('.cx-note')).toContainText('Everything said in #sales from now on is kept on the account');
  const pick = dialog.getByRole('combobox');
  await expect(pick).toBeFocused();
  await expect(page.getByRole('option', { name: harbor.name })).toBeVisible();
  await shot(page, 'slack-tie');
  await pick.pressSequentially(harbor.name.slice(0, 5));
  await expect(page.getByRole('option', { name: harbor.name }).first()).toBeVisible();
  await page.getByRole('option', { name: harbor.name }).first().click();
  await expect(dialog).toBeHidden();
  await expect(row('#sales').getByRole('link', { name: harbor.name })).toBeVisible();
  await expect(row('#sales')).toContainText('by hand');
  // A channel of the company's own has no outside members whose domains could decide: Never read is how it stops.
  await expect(row('#sales').getByRole('button', { name: 'Let its domains decide' })).toHaveCount(0);
  await expect(row('#sales').getByRole('button', { name: 'Never read' })).toBeVisible();

  // Never read: what it kept stays, and its domains can decide again later.
  await row('#fieldstone-events').getByRole('button', { name: 'Never read' }).click();
  await expect(row('#fieldstone-events')).toContainText('Never read');
  await expect(row('#fieldstone-events').locator('.late')).toHaveCount(0);
  await expect(row('#fieldstone-events').getByRole('button', { name: 'Let its domains decide' })).toBeVisible();
  await expect(page.locator('.toast', { hasText: '#fieldstone-events is never read now' })).toBeVisible();
  expect(puts).toEqual([{ id: 'C0SL', account_id: harbor.id }, { id: 'C0FS', off: true }]);
  await noSideways(page);
  await into(row('#fieldstone-events'));
  await shot(page, 'slack-never');

  // In no conversation yet: the line that invites the app, one press to copy, filled.
  rooms = [];
  await page.reload();
  await expect(card).toContainText('The app isn’t in any conversation yet');
  const copy = card.getByRole('button', { name: 'Copy the line' });
  await expect(copy).toHaveClass(/primary/);
  await expect(page.locator('.btn.primary:visible')).toHaveCount(1);
  await copy.click();
  expect(await page.evaluate(() => navigator.clipboard.readText())).toMatch(/^\/invite @.+ CRM$/);
  await into(card.locator('.sl'));
  await shot(page, 'slack-empty');
});

// The alert log: newest first, each line's state as its mark (sent, failed with Slack's reason,
// held back with why), the record, the flow or the person, where it went and when, Open in Slack
// for one that went; chips for Failed and Held back, More for the next hundred; search finds it.
test('the alert log, its states, a filter and More, found by search', async ({ page }) => {
  const [deal, other] = await records(page, 'opportunity', 2), [kase] = await records(page, 'case', 1);
  const flows: { id: number; name: string; template: string | null }[] = await json(page, '/api/setup/flows');
  const won = flows.find(f => f.template === 'slack_won')!, quiet = flows.find(f => f.template === 'slack_quiet')!, near = flows.find(f => f.template === 'slack_promise')!;
  const line = (id: number, state: string, extra: Record<string, unknown>) => ({ id, record_id: deal.id, object: 'opportunity', 'record_id.name': deal.name, flow_id: null, 'flow_id.name': null, sent_by: null, 'sent_by.name': null,
    through: null, to_id: 'C0DEALS', to_name: '#deals', state, error: '', sent_at: stamp(id === 300 ? 3 : (310 - id) * 40), slack_url: state === 'sent' ? `https://alderwood.slack.com/archives/C0DEALS/p17${id}` : null, ...extra });
  const all = [
    line(300, 'sent', { flow_id: won.id, 'flow_id.name': won.name }),
    line(299, 'failed', { record_id: kase.id, object: 'case', 'record_id.name': kase.name, flow_id: near.id, 'flow_id.name': near.name, to_id: 'C0ESC', to_name: '#support-escalations', error: 'Slack says the channel is archived.' }),
    line(298, 'held', { record_id: other.id, 'record_id.name': other.name, flow_id: quiet.id, 'flow_id.name': quiet.name, error: 'One was posted about it within the week.' }),
    line(297, 'sent', { sent_by: 1, 'sent_by.name': 'Maya Okafor', through: 'Claude', to_id: 'U0SAM', to_name: 'Sam Idowu' }),
    line(296, 'failed', { sent_by: 1, 'sent_by.name': 'Maya Okafor', to_id: 'U0TOM', to_name: 'Tom Lindqvist', error: 'Slack has nobody with Tom Lindqvist’s email address.' }),
  ];
  const older = [line(295, 'sent', { flow_id: won.id, 'flow_id.name': won.name }), line(294, 'sent', { flow_id: won.id, 'flow_id.name': won.name })];
  let none = false;
  await page.route('**/api/setup/slack/alerts**', r => {
    const q = new URL(r.request().url()).searchParams, state = q.get('state') ?? '', before = +(q.get('before') ?? 0);
    const lines = none ? [] : (before ? older : all).filter(l => !state || l.state === state);
    return r.fulfill({ json: { lines, failed_last_day: none ? 0 : 2, more: !none && !before && !state } });
  });

  // Found by the words other places use for it.
  for (const q of ['slack alerts', 'alert history', 'notification log']) expect((await json(page, `/api/search?q=${encodeURIComponent(q)}`)).go.map((p: { label: string }) => p.label)).toContain('Alert log');
  await page.goto('/setup');
  const box = page.getByRole('combobox', { name: /Search everything/ });
  // A press that lands before the page has woken opens nothing: it is pressed again until search opens.
  if (phone()) await expect(async () => { await page.getByRole('button', { name: 'Search', exact: true }).click(); await expect(box).toBeVisible({ timeout: 1000 }); }).toPass();
  else await box.click();
  await box.fill('slack alerts');
  await page.getByRole('option', { name: /Alert log/ }).click();
  await expect(page).toHaveURL(/\/setup\/alerts$/);

  const log = page.getByRole('list', { name: 'Alert log' });
  await expect(log.getByRole('listitem')).toHaveCount(5);
  await expect(page.locator('.su-head .late')).toHaveText('2 failed in the last day');
  await expect(log.locator('.al-m')).toHaveText(['Sent', 'Failed', 'Held back', 'Sent', 'Failed']);
  const first = log.getByRole('listitem').first();
  await expect(first.getByRole('link', { name: deal.name })).toHaveAttribute('href', `/o/opportunity/${deal.id}`);
  await expect(first.getByRole('link', { name: won.name })).toHaveAttribute('href', `/setup/flows/${won.id}`);
  await expect(first).toContainText('to #deals');
  await expect(first.getByRole('link', { name: 'Open in Slack' })).toHaveAttribute('target', '_blank');
  await expect(log.getByRole('listitem').nth(1).locator('.al-why')).toHaveText('Slack says the channel is archived.');
  await expect(log.getByRole('listitem').nth(2)).toContainText('One was posted about it within the week.');
  await expect(log.getByRole('listitem').nth(2).getByRole('link', { name: 'Open in Slack' })).toHaveCount(0);
  await expect(log.getByRole('listitem').nth(3)).toContainText('Maya Okafor, through Claude');
  await expect(log.getByRole('listitem').nth(3)).toContainText('to Sam Idowu');
  await noSideways(page);
  await shot(page, 'slack-alerts');

  const more = page.locator('.al-more').getByRole('button', { name: 'More' });
  await more.click();
  await expect(log.getByRole('listitem')).toHaveCount(7);
  await expect(more).toHaveCount(0);

  await page.getByRole('navigation', { name: 'Which alerts' }).getByRole('link', { name: 'Failed' }).click();
  await expect(page).toHaveURL(/\/setup\/alerts\?state=failed$/);
  await expect(log.getByRole('listitem')).toHaveCount(2);
  await expect(log.locator('.al-m')).toHaveText(['Failed', 'Failed']);
  await noSideways(page);
  await shot(page, 'slack-alerts-failed');

  // Nothing posted yet: where Slack alerts are switched on, one press away.
  none = true;
  await page.goto('/setup/alerts');
  await expect(page.getByText('Nothing has been posted to Slack yet')).toBeVisible();
  await expect(page.getByRole('link', { name: 'Slack alerts in Flows' })).toHaveClass(/primary/);
  await expect(page.locator('.su-head .late')).toHaveCount(0);
  await shot(page, 'slack-alerts-empty');
});

// A Tell step that posts to Slack: a private channel marked, why one may be missing said under the
// picker, and Once per record, which the step's sentence ends with. Its activity trigger knows
// Slack in and Slack out. Nothing is saved.
test('a Tell step to Slack: a private channel, and Once per record', async ({ page }) => {
  await slackTested(page, []);
  await page.route('**/api/setup/slack/channels', r => r.fulfill({ json: channels }));
  const flows: { id: number; template: string | null }[] = await json(page, '/api/setup/flows');
  await page.goto(`/setup/flows/${flows.find(f => f.template === 'slack_won')!.id}`);
  await page.getByRole('button', { name: 'Step 1: Tell' }).click();
  const pick = page.getByRole('combobox', { name: 'Slack channel' });
  await expect(pick.locator('option')).toHaveText(['None', '# deals', '# leadership (private)', '# northwind-alderwood']);
  await expect(page.getByText('A private channel shows here once the app is invited to it')).toBeVisible();
  await expect(page.getByRole('radiogroup', { name: 'Once per record' })).toHaveCount(0);
  await pick.selectOption({ label: '# leadership (private)' });
  const once = page.getByRole('radiogroup', { name: 'Once per record' });
  await expect(once.getByRole('radio')).toHaveText(['Every time', 'An hour', 'A day', 'A week']);
  await expect(once.getByRole('radio', { name: 'Every time' })).toHaveAttribute('aria-checked', 'true');
  await once.getByRole('radio', { name: 'A day' }).click();
  const step = page.locator('.fw-step', { has: page.getByRole('button', { name: 'Step 1: Tell' }) });
  await expect(step.locator('.fw-open')).toContainText(/Tell\s*#leadership.*at most once a day/s);
  await noSideways(page);
  await into(step);
  await shot(page, 'slack-tell');
  // Back to no channel: Once per record goes with it.
  await pick.selectOption({ label: 'None' });
  await expect(once).toHaveCount(0);
  await expect(step.locator('.fw-open')).not.toContainText('at most once');

  await page.goto(`/setup/flows/${flows.find(f => f.template === 'slack_first_word')!.id}`);
  await expect(page.locator('.fw-step').first()).toContainText(/has\s*Slack in/);
  await page.getByRole('button', { name: /^When/ }).click();
  await expect(page.getByRole('checkbox', { name: 'Slack in', exact: true })).toHaveAttribute('aria-checked', 'true');
  await expect(page.getByRole('checkbox', { name: 'Slack out', exact: true })).toHaveAttribute('aria-checked', 'false');
});

// A ready-made Slack alert: with Slack not connected it says so and leads to Connections; once it
// is, its channel is the dashed chip in its sentence, the picker itself, and choosing it saves
// the next version, ready to switch on.
test('a ready-made Slack alert chooses its channel', async ({ page }) => {
  await page.goto('/setup/flows');
  const card = page.locator('.fwr li', { hasText: 'Deal gone quiet, in Slack' });
  await expect(card).toContainText('Slack isn’t connected yet');
  await expect(card.getByRole('link', { name: 'Connections' })).toHaveAttribute('href', '/setup/connections');
  await expect(card.getByRole('button', { name: 'Switch on' })).toBeDisabled();
  await noSideways(page);
  await into(card);
  await shot(page, 'slack-ready-off');

  await slackTested(page, []);
  await page.route('**/api/setup/slack/channels', r => r.fulfill({ json: channels }));
  let saved: Record<string, any> | undefined;
  await page.route('**/api/setup/flows', async r => {
    if (r.request().method() !== 'POST') return r.continue();
    saved = r.request().postDataJSON();
    const flow = await json(page, `/api/setup/flows/${saved!.id}`);
    flow.versions.unshift({ ...saved, number: flow.latest_version + 1, created_at: stamp(0), 'created_by.name': 'Maya Okafor', problems: [] });
    flow.latest_version += 1;
    await r.fulfill({ json: flow });
  });
  await page.reload();
  await expect(card).toContainText('Choose its channel first');
  const chip = card.locator('select.chip.need');
  await expect(chip.locator('option')).toHaveText(['a channel you choose', '#deals', '#leadership (private)', '#northwind-alderwood']);
  await expect(card.getByRole('button', { name: 'Switch on' })).toBeDisabled();
  await into(card);
  await shot(page, 'slack-ready');
  await chip.selectOption({ label: '#deals' });
  await expect(card).toContainText(/tell\s*#deals\s*at most once a week/);
  expect(saved!.steps[0]).toMatchObject({ do: 'tell', slack: 'C0DEALS', slack_name: 'deals', once_per: 'week' });
  expect(saved!.runs).toBe('each');
  await expect(card).not.toContainText('Choose its channel first');
  await expect(card.getByRole('button', { name: 'Switch on' })).toBeEnabled();
  await noSideways(page);
  await shot(page, 'slack-ready-chosen');
});

// A message from Slack on a record's timeline: who wrote it, in which channel, its words, its
// file as a link that leaves the CRM, and Open in Slack; one that arrived may be taken out as not
// sales. A Slack thread on From outside wears the chat glyph.
test('a Slack message on a timeline, and a Slack thread from outside', async ({ page }) => {
  const [account] = await records(page, 'account', 1);
  const me = (await json(page, '/api/catalog')).me;
  const chat = (id: number, minutes: number, extra: Record<string, unknown>) => ({ id, kind: 'chat', is_public: false, at: stamp(minutes), occurred_at: stamp(minutes), subject: '#northwind-alderwood', duration_seconds: null, outcome: null,
    created_by: null, 'created_by.name': null, through: null, updated_at: null, conversation_id: 77001, reason: null, mentions: [], attached: [], ...extra });
  await page.route(`**/api/records/account/${account.id}/timeline**`, async r => {
    const got = await r.fetch(), d = await got.json();
    if (!new URL(r.request().url()).searchParams.get('after')) d.past.unshift(
      chat(990002, 6, { direction: 'in', body: 'Can we move the tasting to Thursday? The menu draft is attached.', url: 'https://alderwood.slack.com/archives/C0NW/p1765400000000100',
        from: { address: 'dana@northwind.example', name: 'Dana Ruiz' }, attached: [{ name: 'menu-draft.pdf', size: 84211, url: 'https://alderwood.slack.com/files/U07DANA/F07MENU/menu-draft.pdf' }] }),
      chat(990001, 30, { direction: 'out', body: 'Thursday at 10 works for the kitchen.', url: 'https://alderwood.slack.com/archives/C0NW/p1765398000000200',
        from: { address: 'maya@alderwoodkitchen.example', name: me.name, user_id: me.id } }));
    await r.fulfill({ response: got, json: d });
  });
  await page.goto(`/o/account/${account.id}`);
  const earlier = page.getByRole('list', { name: 'Earlier' });
  const dana = earlier.locator('li.tl-i', { hasText: 'Dana Ruiz' });
  await expect(dana).toContainText('in #northwind-alderwood');
  await expect(dana).toContainText('Can we move the tasting to Thursday?');
  await expect(dana.getByRole('link', { name: /menu-draft\.pdf/ })).toHaveAttribute('href', /^https:\/\/alderwood\.slack\.com\/files\//);
  await expect(dana.getByRole('link', { name: /menu-draft\.pdf/ })).toHaveAttribute('target', '_blank');
  await expect(dana.getByRole('link', { name: 'Open in Slack' })).toHaveAttribute('href', /^https:\/\/alderwood\.slack\.com\/archives\/C0NW\//);
  await expect(dana.locator('.tl-n .i-chat')).toHaveCount(1);
  await expect(dana.getByRole('button', { name: 'Not sales' })).toBeVisible();
  // One the person wrote there reads as theirs.
  await expect(earlier.locator('li.tl-i', { hasText: 'Thursday at 10 works' })).toContainText('You');
  await noSideways(page);
  await into(dana);
  await shot(page, 'slack-timeline');
  await dana.getByRole('button', { name: 'Not sales' }).click();
  await expect(page.getByRole('menu', { name: 'Not sales' })).toBeVisible();
  await page.keyboard.press('Escape');

  await page.route('**/api/unfiled', r => r.fulfill({ json: { asks: [], items: [
    { kind: 'thread', id: 88001, item_id: 990003, subject: '#harbor-orders', address: 'ops@harborsupply.example', name: 'Rui Costa', said: 'Can you quote 40 trays for the spring menu?', at: stamp(50), count: 3, held_until: null, meeting: false, free: false, chat: true },
    { kind: 'thread', id: 88002, item_id: 990004, subject: 'Catering for 60', address: 'jo@brightline.example', name: 'Jo Park', said: 'Do you cater weddings?', at: stamp(200), count: 1, held_until: stamp(-60 * 24 * 12), meeting: false, free: false },
  ] } }));
  await page.goto('/unfiled');
  const rows = page.getByRole('list', { name: 'From outside, not filed' });
  await expect(rows.locator('li.uf-row', { hasText: 'Rui Costa' }).locator('.uf-g .i-chat')).toHaveCount(1);
  await expect(rows.locator('li.uf-row', { hasText: 'Jo Park' }).locator('.uf-g')).toHaveCount(0);
  await noSideways(page);
  await shot(page, 'slack-unfiled');
});

// Save and test, then Test on the card: Slack's card grows to span its row with what it reads, the
// grid around it reflows and the step above folds; the step the person was working on stays where it
// was on the screen, with the focus on what came of it. The App ID, pasted as the address of one of
// the app's pages, puts each secret's own page at Slack beside its box; a secret pasted is off the
// clipboard at once. Slack's answers are the server's, as its own tests give them.
test('Save and test keeps the step where it was, and Test keeps the card', async ({ page }) => {
  let phase: 'none' | 'saved' | 'tested' = 'none';
  const at = stamp(1);
  const conns = async () => {
    const d = await json(page, '/api/connections');
    for (const a of d.apps) {
      if (a.kind === 'slack' && phase !== 'none') Object.assign(a, { has_secret: true, client_id: 'A0ALDER1234', ...(phase === 'tested' ? { state: 'ready', tested_as: 'Alderwood Kitchen', tested_at: at, lacks: [] } : {}) });
      if (a.kind === 'google') a.client_id = '';
    }
    if (phase === 'tested') d.connections.push({ id: 9001, system: 'slack', account: 'alderwood.slack.com', user_id: 1, 'user_id.name': 'Maya Okafor', state: 'connected', error: '', connected_at: at, expires_at: null, disconnected_at: null, mailboxes: [], failures: [],
      granted: ['chat:write', 'chat:write.public', 'users:read', 'users:read.email', 'commands', 'links:read', 'links:write', 'channels:read', 'channels:history', 'groups:history', 'mpim:history', 'groups:read', 'mpim:read'] });
    return shown(JSON.stringify(d));
  };
  await page.route('**/api/connections', async r => r.fulfill({ contentType: 'application/json', body: await conns() }));
  let sent: Record<string, string> = {};
  await page.route('**/api/setup/connections/slack', async r => { sent = r.request().postDataJSON(); phase = 'saved'; await r.fulfill({ contentType: 'application/json', body: await conns() }); });
  await page.route('**/api/setup/connections/slack/test', async r => { phase = 'tested'; await r.fulfill({ contentType: 'application/json', body: await conns() }); });
  await page.route('**/api/setup/slack/reading', r => r.fulfill({ json: { ready: true, lacks: [], rooms: [
    { id: 'C0ACME', kind: 'internal', name: 'acme-test', is_private: false, is_member: true, reads: false, account_id: null, 'account_id.name': null, reason: null, outside: [], kept: 0, read_at: null, filling: false, error: '', checked_at: null }] } }));
  await page.goto('/setup/connections');
  const card = page.getByRole('region', { name: 'Slack', exact: true });
  await card.getByRole('button', { name: 'Set up' }).click();
  const guide = page.getByRole('region', { name: 'Set up Slack' });
  const save = guide.getByRole('button', { name: 'Save and test' });
  const secrets = guide.locator('.cx-steps > li', { hasText: 'Paste back its two secrets' });
  // Until Slack's app is known, no link guesses at it; its address pasted, each secret's page is one press away.
  await expect(secrets.getByRole('link', { name: 'Open Install App' })).toHaveCount(0);
  await secrets.getByRole('textbox', { name: 'App ID' }).fill('https://app.slack.com/app-settings/T0ALDER01/A0ALDER1234/general');
  await expect(secrets.getByRole('link', { name: 'Open Install App' })).toHaveAttribute('href', 'https://api.slack.com/apps/A0ALDER1234/install-on-team');
  await expect(secrets.getByRole('link', { name: 'Open Basic Information' })).toHaveAttribute('href', 'https://api.slack.com/apps/A0ALDER1234/general');
  await expect(secrets.getByRole('link', { name: 'Open Install App' })).toHaveAttribute('target', '_blank');
  await noSideways(page);
  if (phone()) await into(secrets);
  await photo(page, 'slack-secrets', false);
  // A secret pasted is taken, and the clipboard holds it no longer.
  const token = guide.getByRole('textbox', { name: 'Bot User OAuth Token' });
  await page.evaluate(() => navigator.clipboard.writeText('xoxb-FAKE-for-the-screens-only-token'));
  await token.focus();
  await page.keyboard.press('ControlOrMeta+V');
  await expect(token).toHaveValue('xoxb-FAKE-for-the-screens-only-token');
  await expect.poll(() => page.evaluate(() => navigator.clipboard.readText())).toBe('');
  await guide.getByRole('textbox', { name: 'Signing Secret' }).fill('0123456789abcdef0123456789abcdef');
  await save.evaluate(e => { e.scrollIntoView({ block: 'center' }); });
  const was = (await secrets.boundingBox())!.y;
  await save.click();
  await expect(guide.locator('.cx-ok')).toContainText('Alderwood Kitchen');
  expect(sent.client_id).toBe('https://app.slack.com/app-settings/T0ALDER01/A0ALDER1234/general');
  await expect(card.getByRole('list', { name: 'Conversations', exact: true }).getByRole('listitem')).toHaveCount(1);
  await expect(card).toHaveClass(/wide/);
  await expect(guide.locator('.cx-steps > li').first().locator('.cx-unfold')).toBeVisible();
  // The step is where it was, though the step above it folded and the card above spans its row with what it reads.
  await expect.poll(async () => Math.abs((await secrets.boundingBox())!.y - was)).toBeLessThanOrEqual(2);
  await expect(guide.locator('.cx-ok')).toBeFocused();
  // Verify, last, at the app's own Event Subscriptions; undo on the card itself.
  await expect(guide.getByRole('link', { name: 'Open Event Subscriptions' })).toHaveAttribute('href', 'https://api.slack.com/apps/A0ALDER1234/event-subscriptions');
  await expect(card.getByRole('button', { name: 'Disconnect' })).toBeVisible();
  await expect(guide.getByRole('button', { name: 'Disconnect' })).toHaveCount(0);
  await noSideways(page);
  await photo(page, 'slack-saved', false);

  // Test on the card itself: the card stays where it is.
  await guide.getByRole('button', { name: 'Close' }).click();
  await into(card);
  const top = (await card.boundingBox())!.y;
  await card.getByRole('button', { name: 'Test', exact: true }).click();
  await expect(page.locator('.toast', { hasText: 'The test passed' })).toBeVisible();
  await expect.poll(async () => Math.abs((await card.boundingBox())!.y - top)).toBeLessThanOrEqual(2);
  // A load the stream asks for after the test is over finds nobody to answer it.
  await page.unrouteAll({ behavior: 'ignoreErrors' });
});

// A CRM at an address Slack can't reach (a laptop's): the card leaves out link previews, which Slack
// never asks it for there; the guide says what waits for a public https address instead of sending
// the person to Verify; with the app in no conversation, its line says Test lists one at once; and
// Disconnect is on the card.
test('Slack at an address it can’t reach says what waits, and lists a conversation on Test', async ({ page }) => {
  const at = stamp(5);
  await page.route('**/api/connections', async r => {
    const got = await r.fetch(), d = await got.json();
    for (const a of d.apps) {
      if (a.kind === 'slack') Object.assign(a, { state: 'ready', has_secret: true, client_id: 'A0ALDER1234', tested_as: 'Alderwood Kitchen', tested_at: at, lacks: [] });
      if (a.kind === 'google') a.client_id = '';
    }
    d.connections.push({ id: 9001, system: 'slack', account: 'alderwood.slack.com', user_id: 1, 'user_id.name': 'Maya Okafor', state: 'connected', error: '', connected_at: at, expires_at: null, disconnected_at: null, mailboxes: [], failures: [],
      granted: ['chat:write', 'chat:write.public', 'users:read', 'users:read.email', 'commands', 'links:read', 'links:write', 'channels:read', 'channels:history', 'groups:history', 'mpim:history', 'groups:read', 'mpim:read'] });
    await r.fulfill({ response: got, json: d });
  });
  await page.route('**/api/setup/slack/reading', r => r.fulfill({ json: { ready: true, lacks: [], rooms: [] } }));
  await page.goto('/setup/connections');
  const card = page.getByRole('region', { name: 'Slack', exact: true });
  await expect(card).toContainText('Working');
  await expect(card.getByLabel('Granted')).toContainText('/crm');
  await expect(card.getByLabel('Granted')).not.toContainText('Link previews');
  await expect(card).toContainText('then press Test to see it here');
  await expect(card.getByRole('button', { name: 'Disconnect' })).toBeVisible();
  await card.getByRole('button', { name: 'How it is set up' }).click();
  const guide = page.getByRole('region', { name: 'Set up Slack' });
  await expect(guide.locator('.cx-note')).toContainText('Slack can’t reach this CRM at its address');
  await expect(guide).not.toContainText('press Verify');
  await expect(guide.getByRole('link', { name: 'Open Event Subscriptions' })).toHaveCount(0);
  await noSideways(page);
  if (phone()) await into(guide.locator('.cx-note'));
  await photo(page, 'slack-local', false);
  await page.unrouteAll({ behavior: 'ignoreErrors' });
});
