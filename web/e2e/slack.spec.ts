import { expect, test } from '@playwright/test';
import type { Locator, Page } from '@playwright/test';
import { shot as photo } from './kit';

// Slack in and alerts out, on the screens. Slack is not connected in the demo, so what the server
// says once it is (its own tests make each of these for real) is answered here: Connections with a
// tested app, the conversations it reads, the alert log, the channels a flow may post to, and a
// record's timeline with messages from Slack. Nothing here writes to the demo.

const local = /http:\/\/(?:localhost|127\.0\.0\.1):\d+/g;
const shown = (text: string) => text.replace(local, 'https://crm.alderwood.example').replace(/localhost|127\.0\.0\.1/g, 'crm.alderwood.example');
// A computer's whole page is taken from its top; on a phone the screen shows a thing from its top, below the pinned bar.
async function shot(page: Page, name: string) {
  await page.evaluate(() => scrollTo(0, 0));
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

// Each conversation the app is in: its kind, its name (the lock on a private one), who is outside,
// the account it lands on and why, and how its reading stands; tied to an account by hand, never
// read, or left to its members' domains, each a press; the line that invites the app to another,
// quietly under them. With none, that line is the card's one act.
test('the conversations Slack reads: tie one by hand, never read another, and none at all', async ({ page }) => {
  const [north, harbor, field] = await records(page, 'account', 3);
  // An account opened lately on this device: the tie's search offers it before anything is typed.
  const { me } = await (await page.request.get('/api/catalog')).json();
  await page.addInitScript(([at, r]) => localStorage.setItem(at, r), [`crm.recent.${me.id}`, JSON.stringify([{ object: 'account', id: harbor.id, name: harbor.name, at: Date.now() }])]);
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
