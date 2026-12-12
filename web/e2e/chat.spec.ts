import { expect, test } from '@playwright/test';
import { phone, shot as photo, unique } from './kit';
import type { Locator, Page } from '@playwright/test';

const local = /http:\/\/(?:localhost|127\.0\.0\.1):\d+/g;
const shown = (text: string) => text.replace(local, 'https://crm.alderwood.example').replace(/localhost|127\.0\.0\.1/g, 'crm.alderwood.example');
// A computer's whole page is taken from its top, so the pinned bar stands where it belongs.
async function shot(page: Page, name: string) {
  if (!phone()) await page.evaluate(() => scrollTo(0, 0));
  await photo(page, name);
}
// On a phone the screen shows a thing from its top, below the pinned bar.
const into = (l: Locator) => l.evaluate(e => { e.scrollIntoView({ block: 'start' }); scrollBy(0, -80); });
test.beforeEach(async ({ context }) => {
  await context.grantPermissions(['clipboard-read', 'clipboard-write']).catch(() => undefined);
});

// Slack, Zoom and Teams in Connections: each a card like mail's, whose path shows what to make
// at the company's own app and takes back what it gave; Test asks the app who it is there; a
// token that isn't one, and a Teams address that isn't a workflow's, refused with the sentence
// that says what to paste.
test('Connections, as an Admin sets up Slack, Zoom and Teams', async ({ page }) => {
  await page.route('**/api/connections', async r => {
    const got = await r.fetch();
    await r.fulfill({ response: got, body: shown(await got.text()) });
  });
  await page.goto('/setup/connections');
  const cards = { slack: page.getByRole('region', { name: 'Slack', exact: true }), zoom: page.getByRole('region', { name: 'Zoom', exact: true }), teams: page.getByRole('region', { name: 'Microsoft Teams', exact: true }) };
  for (const c of Object.values(cards)) await expect(c).toContainText('Not set up');
  await expect(page.locator('.btn.primary:visible')).toHaveCount(1);
  expect(await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)).toBeLessThanOrEqual(0);
  // On a computer the whole page is 31-connections; a phone's screen shows the chat cards.
  if (phone()) { await into(cards.slack); await shot(page, '31-connections-chat'); }

  // Slack: the manifest to copy, then the two secrets, masked, then Test.
  await cards.slack.getByRole('button', { name: 'Set up' }).click();
  const slack = page.getByRole('region', { name: 'Set up Slack' });
  // Where to press there, with the page one press away; nothing said to an Admin that is only an engineer's.
  await expect(slack).not.toContainText('three seconds');
  await expect(slack.getByRole('link', { name: 'Open Slack' })).toHaveAttribute('target', '_blank');
  // The test's own result is said after the test, not before it.
  await expect(slack).not.toContainText('check fails');
  await expect(slack.getByRole('button', { name: 'Copy manifest' })).toBeVisible();
  await expect(slack.getByRole('textbox', { name: 'Bot User OAuth Token' })).toHaveAttribute('type', 'password');
  await expect(page.locator('.btn.primary:visible')).toHaveCount(1);
  expect(await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)).toBeLessThanOrEqual(0);
  if (phone()) await into(slack);
  await shot(page, '31-connections-slack-guide');
  await slack.getByRole('textbox', { name: 'Bot User OAuth Token' }).fill('not-a-token');
  await slack.getByRole('textbox', { name: 'Signing Secret' }).fill('short');
  await slack.getByRole('button', { name: 'Save' }).click();
  // Each refusal stands at its field, and the step that needs the Admin stays the one marked theirs.
  await expect(slack.getByRole('textbox', { name: 'Bot User OAuth Token' })).toHaveAttribute('aria-invalid', 'true');
  await expect(slack.getByRole('textbox', { name: 'Signing Secret' })).toHaveAttribute('aria-invalid', 'true');
  await expect(slack.locator('.cx-steps > li.now .field-error').first()).toContainText('xoxb-');
  await expect(slack.locator('.cx-steps > li.now h3')).toHaveText('Paste back its two secrets');
  if (phone()) await into(slack.getByRole('alert').first());
  await shot(page, '31-connections-slack-refused');

  // Zoom: what to build there, its three values (the secret masked), and that who came needs Pro.
  await cards.zoom.getByRole('button', { name: 'Set up' }).click();
  const zoom = page.getByRole('region', { name: 'Set up Zoom' });
  await expect(zoom).toContainText('Zoom Pro');
  await expect(zoom.getByRole('textbox', { name: 'Client Secret' })).toHaveAttribute('type', 'password');
  // Permissions as what they let the CRM do, each beside Zoom's own name for it, which its Add Scopes searches by.
  await expect(zoom.getByLabel('Permissions')).toContainText('Make meetings');
  await expect(zoom.getByLabel('Permissions')).toContainText('meeting:write:meeting:admin');
  // Zoom activates the app only with its Information page filled in: the guide names it.
  await expect(zoom).toContainText('On Information');
  await expect(zoom.getByRole('link', { name: 'Open Zoom Marketplace' })).toHaveAttribute('href', /^https:\/\/marketplace\.zoom\.us\//);
  if (phone()) await into(zoom);
  await shot(page, '31-connections-zoom-guide');

  // Teams: a channel's workflow address pasted with its name, Teams one press away as every provider is.
  await cards.teams.getByRole('button', { name: 'Set up' }).click();
  const teams = page.getByRole('region', { name: 'Set up Microsoft Teams' });
  await expect(teams).not.toContainText('come later');
  await expect(teams.getByRole('link', { name: 'Open Teams' })).toHaveAttribute('target', '_blank');
  await expect(teams.getByRole('textbox', { name: 'Webhook link from the channel’s workflow' })).toHaveAttribute('type', 'password');
  await teams.getByRole('textbox', { name: 'Channel name' }).fill('Wins');
  await teams.getByRole('textbox', { name: 'Webhook link from the channel’s workflow' }).fill('https://prod-12.westus.logic.azure.com/workflows/1');
  await teams.getByRole('button', { name: 'Add', exact: true }).click();
  await expect(teams.getByRole('alert')).toContainText('Send webhook alerts to a channel');
  await expect(teams.getByRole('alert')).not.toContainText('powerplatform');
  await expect(teams.getByRole('textbox', { name: 'Webhook link from the channel’s workflow' })).toHaveAttribute('aria-invalid', 'true');
  await expect(teams.locator('.cx-steps > li.now h3')).toHaveText('Paste its link here');
  if (phone()) await into(teams.getByRole('alert'));
  await shot(page, '31-connections-teams-refused');

  // The manifest is copied whole, its addresses the CRM's own.
  await cards.slack.getByRole('button', { name: 'Set up' }).click();
  await expect(slack.getByRole('alert')).toHaveCount(0);
  await slack.getByRole('button', { name: 'Copy manifest' }).click();
  expect(JSON.parse(await page.evaluate(() => navigator.clipboard.readText())).settings.event_subscriptions.request_url).toMatch(/\/slack$/);
});

// The three as they stand once set up: Slack tested and working with what it was granted, Zoom
// working on a free plan as the server leaves it (links made; who came said to need Pro, in amber,
// nothing failed), Teams with its channels, each with Test and Remove; then Zoom failing as the
// server leaves it when Zoom no longer takes the app (why, and the one act that puts it right).
// Drawn from what the server says in those states (its own tests make them for real).
test('Connections: Slack working, Zoom on a free plan and then failing, Teams with its channels', async ({ page }) => {
  // Every time the stand-ins say is a few minutes from the CRM's own now, as the server would stamp it.
  const now = Date.parse(process.env['CRM_CLOCK'] ?? '') || Date.now(), stamp = (ms: number) => new Date(now + ms).toISOString().slice(0, 19) + 'Z';
  // A few minutes ago, but never yesterday in the company's Denver: just after midnight it is said as "Yesterday", not as a time.
  const clock = new Intl.DateTimeFormat('en-US', { timeZone: 'America/Denver', hour: 'numeric', minute: 'numeric', hourCycle: 'h23' }).formatToParts(new Date(now));
  const at = stamp(-Math.min(12, +clock.find(p => p.type === 'hour')!.value * 60 + +clock.find(p => p.type === 'minute')!.value) * 60_000);
  let refused = false;
  await page.route('**/api/connections', async r => {
    const got = await r.fetch(), d = await got.json();
    for (const a of d.apps) {
      if (a.kind === 'slack') Object.assign(a, { state: 'ready', has_secret: true, tested_as: 'Alderwood Kitchen', tested_at: at });
      if (a.kind === 'zoom') Object.assign(a, { state: refused ? 'failing' : 'ready', has_secret: true, client_id: 'q8Xr2LmTQ0a', tenant: 'aW3kPq9sR1', tested_as: 'Alderwood Kitchen Co.', tested_at: at });
    }
    const conn = (id: number, system: string, account: string, granted: string[], extra = {}) => ({ id, system, account, user_id: 1, 'user_id.name': 'Maya Okafor', granted, state: 'connected', error: '', connected_at: at, expires_at: null, disconnected_at: null, mailboxes: [], failures: [], ...extra });
    d.connections.push(conn(9001, 'slack', 'alderwood.slack.com', ['chat:write', 'chat:write.public', 'users:read', 'users:read.email', 'commands', 'links:read', 'links:write', 'channels:read']));
    d.connections.push(conn(9002, 'zoom', 'Alderwood Kitchen Co.', ['meeting:write:meeting:admin', 'user:read:list_users:admin', 'meeting:read:list_past_participants:admin', 'cloud_recording:read:list_recording_files:admin'], refused
      ? { state: 'reconnect', error: 'Zoom no longer accepts the app’s credentials: the app was deactivated or its secret changed. Paste them again in Connections.' }
      : { state: 'connected', error: 'Zoom gives who came, recordings and transcripts only on a Pro plan or higher. Meeting links work on every plan.' }));
    d.teams.channels = [{ id: 1, name: 'Wins', host: 'prod-04.westus.environment.api.powerplatform.com', created_at: at, used_by: 2 }, { id: 2, name: 'Service desk', host: 'prod-11.westus.environment.api.powerplatform.com', created_at: at, used_by: 0 }];
    await r.fulfill({ response: got, body: shown(JSON.stringify(d)) });
  });
  await page.route('**/api/setup/teams/1/test', r => r.fulfill({ json: null }));
  await page.goto('/setup/connections');
  const slack = page.getByRole('region', { name: 'Slack', exact: true }), zoom = page.getByRole('region', { name: 'Zoom', exact: true }), teams = page.getByRole('region', { name: 'Microsoft Teams', exact: true });
  await expect(slack).toContainText('Working');
  await expect(slack).toContainText('Tested as Alderwood Kitchen');
  for (const g of ['Post messages', 'Know people by email', '/crm', 'Link previews', 'See channels']) await expect(slack.getByLabel('Granted')).toContainText(g);
  // A free plan is not a failure: Zoom works, and what the plan lacks is said once, in amber, with nothing to try again.
  await expect(zoom).toContainText('Working');
  await expect(zoom).not.toContainText('Failing');
  await expect(zoom.locator('.cx-note')).toContainText('Pro plan');
  await expect(zoom.getByText(/Pro plan/)).toHaveCount(1);
  await expect(zoom.getByRole('button', { name: 'Try again' })).toHaveCount(0);
  // One clock on one screen: what Slack's test says and what a mailbox read say are minutes apart, as they were stamped.
  await expect(slack).toContainText(/Tested as Alderwood Kitchen \d{1,2}:\d\d [AP]M/);
  await expect(zoom.getByLabel('Granted')).toContainText('Who came');
  await expect(teams).toContainText('Working');
  await expect(teams).toContainText('Service desk');
  await expect(page.getByRole('region', { name: 'Mailboxes' })).not.toContainText('alderwood.slack.com');
  await expect(page.locator('.btn.primary:visible')).toHaveCount(0);
  expect(await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)).toBeLessThanOrEqual(0);
  if (phone()) await into(slack);
  await shot(page, '31-connections-slack-working');
  if (phone()) { await into(zoom); await shot(page, '31-connections-zoom-plan'); }

  await teams.getByRole('button', { name: 'Channels' }).click();
  const guide = page.getByRole('region', { name: 'Set up Microsoft Teams' });
  const list = guide.getByRole('list', { name: 'Teams channels' });
  await expect(list.getByRole('listitem')).toHaveCount(2);
  await expect(list).toContainText('2 flows post here');
  await expect(list).toContainText('No flow posts here yet');
  await expect(list.getByRole('button', { name: 'Remove Service desk' })).toBeVisible();
  expect(await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)).toBeLessThanOrEqual(0);
  if (phone()) await into(list);
  await shot(page, '31-connections-teams-channels');

  // Zoom no longer takes the app: failing, why in its words, and the one act that puts it right, filled.
  refused = true;
  await page.reload();
  await expect(zoom).toContainText('Failing');
  await expect(zoom).not.toContainText('Tested as');
  await expect(zoom.locator('.cx-why')).toContainText('no longer accepts the app’s credentials');
  await expect(zoom.getByRole('button', { name: 'Paste them again' })).toHaveClass(/primary/);
  await expect(zoom.getByRole('button', { name: 'Test', exact: true })).toHaveCount(0);
  expect(await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)).toBeLessThanOrEqual(0);
  if (phone()) await into(zoom);
  await shot(page, '31-connections-zoom-failing');
  await zoom.getByRole('button', { name: 'How it is set up' }).click();
  const zg = page.getByRole('region', { name: 'Set up Zoom' });
  // Saved, the IDs show their last four and the secret only that it is kept, sealed; Change opens the fields.
  await expect(zg.locator('.cx-kept')).toContainText('••••9sR1');
  await expect(zg).not.toContainText('aW3kPq9sR1');
  await expect(zg.getByRole('textbox', { name: 'Client Secret' })).toHaveCount(0);
  // Undo is on the card itself, not behind its guide.
  await expect(zoom.getByRole('button', { name: 'Disconnect' })).toBeVisible();
  await expect(zg.getByRole('button', { name: 'Disconnect' })).toHaveCount(0);
  // The guide's test agrees with the card: its step is red, no pass is shown, and why it fails is said there in Zoom's words.
  await expect(zg.locator('.cx-ok')).toHaveCount(0);
  await expect(zg.locator('.cx-steps > li.bad h3')).toHaveText('Test it');
  await expect(zg.locator('.cx-note')).toHaveCount(0);
  await expect(zg.locator('.cx-steps > li.bad .cx-why')).toContainText('no longer accepts the app’s credentials');
  // And the step that puts it right is the one marked the Admin's, its Change the one filled button.
  await expect(zg.locator('.cx-steps > li.now h3')).toHaveText('Bring back its three values');
  await expect(page.locator('.btn.primary:visible')).toHaveText(['Change']);
  await expect(zg).not.toContainText('reason on its card');
  if (phone()) await into(zg.locator('.cx-kept'));
  await shot(page, '31-connections-zoom-set');

  await teams.getByRole('button', { name: 'Channels' }).click();
  await list.getByRole('button', { name: 'Test Wins' }).click();
  await expect(page.getByText('A card was sent to Wins')).toBeVisible();
  await page.unrouteAll({ behavior: 'ignoreErrors' });
});

// An event written on a record gets a Zoom meeting where the company's Zoom hosts the person's
// meetings: a chip says it will, and the event's Join leads to it. On Zoom's Basic plan a
// meeting longer than 40 minutes is said to end then, in amber, and still made. Someone Zoom
// can't host is told so beside the chip, and the event still stands, its toast saying why.
// Zoom's answers are the server's, as its own tests and a real account give them.
test('an event written on a record gets a Zoom link, or says why it has none', async ({ page }) => {
  let hosting: object = { host: true, longest: 40 }, refuse = false;
  await page.route('**/api/zoom/me', r => r.fulfill({ json: hosting }));
  await page.route('**/api/events/*/zoom', async r => {
    if (refuse) return r.fulfill({ status: 400, contentType: 'text/plain; charset=utf-8', body: "Maya Okafor isn't a Zoom user in the company's account, so Zoom can't host it for them.\n" });
    const id = r.request().url().split('/').at(-2)!, link = `https://us05web.zoom.us/j/8${id.padStart(10, '0')}?pwd=Zx4`;
    await page.request.patch(`/api/records/event/${id}`, { data: { values: { meeting_url: link } } });
    await r.fulfill({ json: { meeting_url: link } });
  });
  const account = await page.request.post('/api/records/account', { data: { values: { name: unique('Hollis Street Bakery') } } }).then(r => r.json());
  try {
    await page.goto(`/o/account/${account.id}`);
    await expect(page.getByRole('heading', { level: 1 })).toBeVisible();
    const form = page.getByRole('form', { name: 'Add event' }), next = page.getByRole('list', { name: 'Next', exact: true });
    const said = form.getByRole('note');
    const write = async (subject: string) => {
      if (phone()) {
        await page.locator('.actbar .notef').click();
        await page.getByRole('radio', { name: 'Add an event' }).click();
      } else {
        await page.getByRole('button', { name: 'Add an event' }).click();
      }
      await form.getByRole('textbox', { name: 'Event' }).fill(subject);
      await expect(form.getByRole('radiogroup', { name: 'Free times' }).getByRole('radio').first()).toHaveAttribute('aria-checked', 'true');
      const chip = form.getByRole('button', { name: 'Zoom link' });
      await expect(chip).toHaveAttribute('aria-pressed', 'false');
      await chip.click();
      await expect(chip).toHaveAttribute('aria-pressed', 'true');
    };
    await write('Tasting with the bakers');
    // Half an hour fits Basic's 40 minutes; an hour is said to end then, and nothing stops it.
    await expect(said).toHaveCount(0);
    await form.getByLabel('How long').selectOption('60');
    await expect(said).toHaveText('Zoom’s Basic plan ends a meeting after 40 minutes.');
    expect(await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)).toBeLessThanOrEqual(0);
    if (phone()) await into(form);
    await shot(page, '31-zoom-event-chip');
    await form.getByRole('button', { name: /^Add event/ }).click();
    const made = next.locator('li', { hasText: 'Tasting with the bakers' });
    await expect(made.getByRole('link', { name: 'Join' })).toHaveAttribute('href', /^https:\/\/us05web\.zoom\.us\/j\/8\d+\?pwd=/);
    await expect(made).toContainText('1h');
    await expect(page.locator('.toast', { hasText: 'Booked for' })).not.toContainText('Zoom');
    if (phone()) await into(made);
    await shot(page, '31-zoom-event-made');

    // Someone Zoom can't host: said beside the chip, with who fixes it, and the event still stands, its toast saying why.
    hosting = { host: false, why: "You aren't a Zoom user in the company's account, so Zoom can't host your meetings. An Admin links you to one of its users in Connections." };
    refuse = true;
    await page.reload();
    await expect(page.getByRole('heading', { level: 1 })).toBeVisible();
    await write('Proofing room walk-through');
    await expect(said).toHaveText("You aren't a Zoom user in the company's account, so Zoom can't host your meetings. An Admin links you to one of its users in Connections.");
    await expect(form.getByRole('button', { name: /^Host as/ })).toHaveCount(0);
    if (phone()) await into(form);
    await shot(page, '31-zoom-event-not-host');
    await form.getByRole('button', { name: /^Add event/ }).click();
    await expect(page.locator('.toast', { hasText: 'with no Zoom link' })).toContainText("isn't a Zoom user in the company's account");
    const bare = next.locator('li', { hasText: 'Proofing room walk-through' });
    await expect(bare).toBeVisible();
    await expect(bare.getByRole('link', { name: 'Join' })).toHaveCount(0);
    expect(await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)).toBeLessThanOrEqual(0);
    if (phone()) await into(bare);
    await shot(page, '31-zoom-event-refused');

    // An Admin Zoom can't host for, on an account of one user: that user is offered beside the chip, and one press
    // hosts their meetings as it.
    hosting = { host: false, why: "You aren't a Zoom user in the company's account, so Zoom can't host your meetings. An Admin links you to one of its users in Connections.", only: 'owner@alderwoodkitchen.example' };
    let linked: unknown;
    await page.route('**/api/setup/zoom/hosts/*', async r => { linked = r.request().postDataJSON(); hosting = { host: true, as: 'owner@alderwoodkitchen.example' }; await r.fulfill({ json: { users: [], people: [] } }); });
    await page.reload();
    await expect(page.getByRole('heading', { level: 1 })).toBeVisible();
    await write('Pastry case fitting');
    const hostAs = form.getByRole('button', { name: 'Host as owner@alderwoodkitchen.example' });
    await expect(hostAs).toBeVisible();
    expect(await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)).toBeLessThanOrEqual(0);
    if (phone()) await into(form);
    await shot(page, '31-zoom-event-host-as');
    await hostAs.click();
    await expect(page.locator('.toast', { hasText: 'Your meetings are hosted as owner@alderwoodkitchen.example now' })).toBeVisible();
    expect(linked).toEqual({ zoom_email: 'owner@alderwoodkitchen.example' });
    await expect(said).toHaveCount(0);
    await expect(hostAs).toHaveCount(0);
  } finally {
    const timeline = await page.request.get(`/api/records/account/${account.id}/timeline`).then(r => r.json());
    for (const e of timeline.next.filter((x: { kind: string }) => x.kind === 'event')) await page.request.delete(`/api/records/event/${e.id}`);
    await page.request.delete(`/api/records/account/${account.id}`);
    await page.unrouteAll({ behavior: 'ignoreErrors' });
  }
});

// A booking page whose bookings get Zoom links, for someone on Zoom's Basic plan: a length
// longer than Basic's 40 minutes is said to be cut off then, in amber, where lengths and the
// link are chosen, and kept. The page's links are the server's, as its own tests give them.
test('a booking page of Zoom on Basic says a longer meeting is cut off', async ({ page }) => {
  await page.route('**/api/booking-pages', async r => {
    if (r.request().method() !== 'GET') return r.continue();
    const got = await r.fetch(), pages = await got.json();
    for (const p of pages.filter((p: { slug: string }) => p.slug === 'maya')) {
      Object.assign(p, { meeting: 'zoom', minutes: [30, 60] });
      p.links = p.links.map((l: { kind: string }) => (l.kind === 'zoom' ? { kind: 'zoom', state: 'ready', longest: 40 } : l));
    }
    await r.fulfill({ response: got, body: shown(JSON.stringify(pages)) });
  });
  // Nothing here is saved: the demo's page stays as it is.
  await page.route('**/api/booking-pages/*', r => (r.request().method() === 'PATCH' ? r.fulfill({ json: { id: 0 } }) : r.continue()));
  await page.goto('/booking');
  await page.locator('.bk-open', { hasText: 'Kitchen consultation' }).click();
  const form = page.getByRole('form', { name: 'Set up' });
  const links = form.getByRole('radiogroup', { name: 'Meeting link' });
  await expect(links.getByRole('radio', { name: /Zoom/ })).toHaveAttribute('aria-checked', 'true');
  await expect(form.getByRole('group', { name: 'Lengths' }).getByRole('button', { name: '1h', exact: true })).toHaveAttribute('aria-pressed', 'true');
  const note = form.locator('.cx-note');
  await expect(note).toHaveText('Zoom’s Basic plan ends a meeting after 40 minutes: a longer booking is cut off then.');
  expect(await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)).toBeLessThanOrEqual(0);
  if (phone()) await into(links);
  await shot(page, '31-zoom-booking-basic');
  // Down to half an hour, nothing is cut off, and nothing is said.
  await form.getByRole('group', { name: 'Lengths' }).getByRole('button', { name: '1h', exact: true }).click();
  await expect(note).toHaveCount(0);
  await page.unrouteAll({ behavior: 'ignoreErrors' });
});

// Who Zoom hosts for, on Zoom's card: someone whose address isn't a user's in the company's Zoom
// account (a gmail.com sign-in on an account of one user) is offered that user in one press, the
// one filled button; once linked they stay listed, with the user to change. The account's users
// and who is hosted are the server's, as its own tests give them.
test('Zoom’s card links someone it can’t host to a user of the account', async ({ page }) => {
  const at = new Date(Date.now() - 20 * 60_000).toISOString().slice(0, 19) + 'Z';
  await page.route('**/api/connections', async r => {
    const got = await r.fetch(), d = await got.json();
    for (const a of d.apps) {
      if (a.kind === 'zoom') Object.assign(a, { state: 'ready', has_secret: true, client_id: 'q8Xr2LmTQ0a', tenant: 'aW3kPq9sR1', tested_as: 'owner@alderwoodkitchen.example', tested_at: at });
      if (a.kind === 'google') a.client_id = '';
    }
    d.connections.push({ id: 9002, system: 'zoom', account: 'aW3kPq9sR1', user_id: 1, 'user_id.name': 'Maya Okafor', granted: ['meeting:write:meeting:admin', 'user:read:list_users:admin'], state: 'connected', error: '',
      connected_at: at, expires_at: null, disconnected_at: null, mailboxes: [], failures: [] });
    await r.fulfill({ response: got, body: shown(JSON.stringify(d)) });
  });
  const users = [{ email: 'owner@alderwoodkitchen.example', name: 'Alderwood Owner', basic: true }];
  let people = [{ id: 1, name: 'Maya Okafor', email: 'maya.alderwoodkitchen@gmail.example', host: '', linked: false }, { id: 2, name: 'Tom Lindqvist', email: 'owner@alderwoodkitchen.example', host: 'owner@alderwoodkitchen.example', linked: false }];
  await page.route('**/api/setup/zoom/hosts', r => r.fulfill({ json: { users, people } }));
  let linked: unknown;
  await page.route('**/api/setup/zoom/hosts/1', async r => {
    linked = r.request().postDataJSON();
    people = [{ ...people[0], host: 'owner@alderwoodkitchen.example', linked: true }, people[1]];
    await r.fulfill({ json: { users, people } });
  });
  await page.goto('/setup/connections');
  const zoom = page.getByRole('region', { name: 'Zoom', exact: true });
  await expect(zoom).toContainText('Tested as owner@alderwoodkitchen.example');
  const hosts = zoom.getByRole('list', { name: 'Who hosts' });
  await expect(hosts.getByRole('listitem')).toHaveCount(1);
  const maya = hosts.getByRole('listitem', { name: 'Maya Okafor' });
  await expect(maya).toContainText('Zoom can’t host their meetings');
  await expect(zoom).toContainText('1 of 2 hosted');
  const hostAs = maya.getByRole('button', { name: 'Host as owner@alderwoodkitchen.example' });
  await expect(hostAs).toHaveClass(/primary/);
  await expect(page.locator('.btn.primary:visible')).toHaveCount(1);
  expect(await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)).toBeLessThanOrEqual(0);
  await into(zoom);
  await shot(page, '31-connections-zoom-hosts');
  await hostAs.click();
  await expect(page.locator('.toast', { hasText: 'Their meetings are hosted as owner@alderwoodkitchen.example now' })).toBeVisible();
  expect(linked).toEqual({ zoom_email: 'owner@alderwoodkitchen.example' });
  await expect(maya).toContainText('Hosted as owner@alderwoodkitchen.example');
  await expect(maya.getByRole('combobox', { name: 'Zoom user for Maya Okafor' })).toHaveValue('owner@alderwoodkitchen.example');
  await expect(zoom).toContainText('2 of 2 hosted');
  await expect(page.locator('.btn.primary:visible')).toHaveCount(0);
  await into(zoom);
  await shot(page, '31-connections-zoom-linked');
  await page.unrouteAll({ behavior: 'ignoreErrors' });
});
