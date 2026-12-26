import { BrowserContext, Page, expect, test } from '@playwright/test';
import { frozen, now, shot } from './kit';
import people from './people.json' with { type: 'json' };
import { StandIn, rings } from './stand-in';

// With other apps linked: one bell for them all, whatever becomes of each, and what is said of a record in the one that keeps
// conversations. CRM_LINKED is a CRM linked to two that stand in for others, a yard and a loft, one and two ports on.
const linked = process.env['CRM_LINKED']!;
test.skip(!linked, 'CRM_LINKED names no linked CRM');
test.use({ baseURL: linked });
test.describe.configure({ mode: 'serial' });
frozen();

const port = Number(new URL(linked ?? 'http://127.0.0.1:0').port), yard = new StandIn(port + 1), loft = new StandIn(port + 2);
test.beforeAll(async () => { await yard.open(); await loft.open(); });
test.afterAll(() => { yard.shut(); loft.shut(); });
test.beforeEach(() => { for (const app of [yard, loft]) { app.heard = []; app.tools = {}; } });

const as = (context: BrowserContext, name: string) => context.addCookies([{ name: 'llocal_dev_as', value: String(people.findIndex(p => p.name.startsWith(name))), url: linked }]);
const ago = (minutes: number) => new Date(now() - minutes * 60_000).toISOString().slice(0, 19) + 'Z';
const count = async (page: Page) => Number(((await page.locator('button.bell .count').count()) && (await page.locator('button.bell .count').textContent())) || 0);
/** Says these apps are asleep, as llocal does of one it won't wake to ask. */
const asleep = (page: Page, word: string, ...apps: string[]) => page.route(url => url.pathname === '/_llocal/' + word, async route => {
  const response = await route.fetch(), all = await response.json();
  await route.fulfill({ response, json: all.map((a: any) => (apps.includes(a.slug) ? { slug: a.slug, name: a.name, address: a.address, icon: '', asleep: true } : a)) });
});

test('one bell counts what is new in every linked app', { tag: '@both' }, async ({ page, context }) => {
  await as(context, 'Tom');
  const ring = await rings(page), bell = page.locator('button.bell'), panel = page.getByRole('dialog', { name: 'Notifications' });
  const notices = [
    { id: 'n-2', address: '/lofts/7', title: 'Maya moved Spring launch', line: 'Ready to print', at: ago(3), read: false },
    { id: 'n-1', address: '/lofts/9', title: 'Priya asked you about Fire doors', line: 'Which hinges did we use last time?', at: ago(200), read: false },
    { id: 'n-1b', address: '/lofts/9', title: 'Priya asked you about Fire doors', line: 'And the closers?', at: ago(240), read: false },
    { id: 'n-0', address: '/lofts/1', title: 'Luis finished Snag list', line: '', at: ago(60 * 24 * 40), read: true },
  ];
  const unread = () => notices.filter(n => !n.read).length;
  yard.tools = {
    bell: () => ({ count: unread(), notices }),
    mark_read: (_, { id }) => { for (const n of notices) n.read ||= id === 0 || n.id === id; },
  };
  const words = { count: 4, notices: [{ id: 1, address: '/c/3', title: 'Hannah mentioned you in #payroll', line: 'Between us', at: ago(1), read: false }] };
  loft.tools = { talk: () => [], bell: () => words, mark_read: () => ({}) };

  // What the sample's own clocks still had to say is said first.
  while ((await (await page.request.post('/api/work', { data: {} })).json()).more);
  await page.goto('/');
  const own = (await (await page.request.get('/api/notifications/count')).json()).unread as number;
  await expect.poll(() => count(page)).toBe(own + 3);
  await bell.click();
  await expect(panel.getByRole('link', { name: /Priya asked you about Fire doors/ }), 'two of the same are one').toHaveCount(1);
  await panel.getByRole('button', { name: 'All 2' }).click();
  await expect(panel).toContainText('And the closers?');
  await expect(panel.getByRole('link', { name: /^yard: Maya moved Spring launch Ready to print, .*unread$/ })).toHaveAttribute('href', yard.address + '/lofts/7');
  await expect(panel.getByRole('link', { name: 'loft, 4 unread' })).toHaveAttribute('href', loft.address);
  await expect(panel).not.toContainText('payroll');
  await shot(page, 'bell-linked', false);

  // It is right as soon as llocal rings, and asks nothing before.
  await page.keyboard.press('Escape');
  const asked = yard.told('bell').length;
  notices.unshift({ id: 'n-3', address: '/lofts/8', title: 'Kai gave you Window order', line: '', at: ago(0), read: false });
  words.count = 5;
  expect(yard.told('bell')).toHaveLength(asked);
  await ring();
  await expect.poll(() => count(page)).toBe(own + 4);

  // Reading one marks it there, as whoever reads it.
  await bell.click();
  await expect(panel.getByRole('link', { name: 'loft, 5 unread' })).toBeVisible();
  await page.route(yard.address + '/**', route => route.fulfill({ body: 'the yard' }));
  await panel.getByRole('link', { name: /Kai gave you Window order/ }).click();
  await expect(page).toHaveURL(yard.address + '/lofts/8');
  await expect.poll(() => yard.told('mark_read')).toEqual(['tom {"id":"n-3"}']);
  await Promise.all([page.waitForResponse(/_llocal\/bell/), page.goto('/')]);
  await expect.poll(() => count(page)).toBe(own + 3);

  // Whatever becomes of one, the rest of the bell stands, and what it last said here with it.
  const silent = new Promise(() => {});
  for (const [what, fails] of [['is slow', async () => { yard.tools['bell'] = () => silent; }], ['refuses', async () => { yard.tools['bell'] = () => { throw new Error('No'); }; }], ['is asleep', () => asleep(page, 'bell', 'yard')]] as const) {
    await fails();
    words.count++;
    await ring();
    await bell.click();
    await expect(panel.getByRole('link', { name: `loft, ${words.count} unread` }), `the yard ${what}`).toBeVisible();
    expect(await count(page), `the yard ${what}`).toBe(own + 3);
    await expect(panel.getByRole('link', { name: /Maya moved Spring launch/ })).toBeVisible();
    await page.keyboard.press('Escape');
  }

  // All of it is read at once, everywhere but where it is conversations.
  await page.unrouteAll();
  yard.tools['bell'] = () => ({ count: unread(), notices });
  await ring();
  await expect.poll(() => count(page)).toBe(own + 3);
  await bell.click();
  await panel.getByRole('button', { name: 'Mark all read' }).click();
  await expect(bell.locator('.count')).toHaveCount(0);
  await expect.poll(() => yard.told('mark_read').at(-1)).toBe('tom {"id":0}');
  expect(loft.told('mark_read')).toEqual([]);
});

test('a record shows what is said about it to whoever hears it', { tag: '@both' }, async ({ page, context, browser }) => {
  await as(context, 'Maya');
  const first = async (object: string) => (await (await page.request.get(`/api/records/${object}?scope=all&fields=name&limit=1`)).json()).records[0];
  const account = await first('account'), deal = await first('opportunity'), at = `/o/account/${account.id}`;
  const said = { address: '/c/3', title: '#spring-menu', kind: 'channel', people: ['maya', 'tom', 'luis', 'sam', 'ana', 'nobody'].map(n => `u_dev_${n}@alderwoodkitchen.example`), count: 12, at: ago(12), line: 'Tom: They want it before the holidays, and the two ovens with it if they can be had by then' };
  const thread = { address: '/c/9?thread=5', title: '#kitchen', kind: 'thread', people: [], count: 3, at: ago(300), line: 'Who can measure on Friday?' };
  loft.tools = {
    // The channel is private: Maya and Tom are in it. Priya has a message to herself of it, and Luis may not open the loft.
    talk: who => (who === 'maya' || who === 'tom' ? [said, thread] : who === 'priya' ? [{ ...said, kind: 'direct', title: 'Priya' }] : who === 'luis' ? (() => { throw new Error('No'); })() : []),
    post_message: (_, { body }) => { if (body.includes('refuse')) throw new Error('Nobody writes here today.'); Object.assign(said, { line: `Maya: ${body}`, at: ago(0) }); },
  };
  const open = async (page: Page) => {
    await page.goto(at);
    await expect(page.getByRole('heading', { level: 1, name: account.name })).toBeVisible();
    const details = page.getByRole('link', { name: 'Details', exact: true });
    if (await details.isVisible()) await details.click();
  };
  const talk = (page: Page) => page.getByRole('region', { name: 'Talk' });

  await open(page);
  await expect(talk(page).getByRole('link', { name: '#spring-menu' })).toHaveAttribute('href', loft.address + '/c/3');
  await expect(talk(page).getByRole('img', { name: /^Maya Okafor, Tom Lindqvist, Luis Ortega, Sam Idowu/ })).toBeVisible();
  await expect(talk(page)).toContainText('Tom: They want it before the holidays');
  await expect(talk(page)).not.toContainText('Who can measure');
  expect(await talk(page).evaluate(el => el.scrollWidth - el.clientWidth), 'long words stay in their card').toBe(0);
  await shot(page, 'talk-channel');
  await talk(page).getByRole('button', { name: 'Also in #kitchen' }).click();
  await expect(talk(page).getByRole('link', { name: /#kitchen.*Who can measure on Friday/ })).toHaveAttribute('href', loft.address + '/c/9?thread=5');
  await shot(page, 'talk-threads');

  const box = talk(page).getByRole('textbox', { name: 'Message #spring-menu' });
  await box.fill('We can');
  await box.press('Shift+Enter');
  await box.pressSequentially('do that');
  await box.press('Enter');
  await expect(box).toHaveValue('');
  await expect(talk(page)).toContainText('Maya: We can do that');
  expect(loft.told('post_message')).toEqual([`maya {"address":"${loft.address}/c/3","body":"We can\\ndo that"}`]);
  await box.fill('refuse this');
  await box.press('Enter');
  await expect(talk(page).getByRole('alert')).toHaveText('Nobody writes here today.');
  await expect(box).toHaveValue('refuse this');

  // Who isn't in it is offered to begin one, and told of none.
  for (const [who, sees] of [['Hannah', true], ['Priya', true], ['Luis', false]] as const) {
    const context = await browser.newContext({ baseURL: linked, viewport: page.viewportSize() });
    await as(context, who);
    const theirs = await context.newPage(), answered = theirs.waitForResponse(/_llocal\/talk/);
    await open(theirs);
    await answered;
    if (sees) {
      await expect(talk(theirs).getByRole('link')).toHaveCount(1);
      await expect(talk(theirs).getByRole('link', { name: 'Talk' })).toHaveAttribute('href', `${loft.address}/about?address=${encodeURIComponent(linked + at)}`);
      if (who === 'Hannah') await shot(theirs, 'talk-none');
    } else {
      await expect(talk(theirs)).toHaveCount(0);
      expect((await theirs.request.get(`/api/linked/opportunity/${deal.id}/address`)).status(), 'of a deal he may not open').toBe(404);
    }
    expect(await theirs.content(), who).not.toContain('spring-menu');
    await context.close();
  }

  // The app is gone altogether: so is all of it.
  loft.tools = {};
  const gone = page.waitForResponse(/_llocal\/talk/);
  await open(page);
  await gone;
  await expect(talk(page)).toHaveCount(0);
});

test('an app that gives no answer is never taken for one with nothing to say', { tag: '@both' }, async ({ page, context }) => {
  await as(context, 'Tom');
  const bell = page.locator('button.bell'), panel = page.getByRole('dialog', { name: 'Notifications' }), talk = page.getByRole('region', { name: 'Talk' });
  yard.tools = { bell: () => ({ count: 3, notices: [{ id: 1, address: '/lofts/7', title: 'Maya moved Spring launch', line: '', at: ago(3), read: false }] }) };
  loft.tools = { talk: () => [], bell: () => ({ count: 4, notices: [] }) };
  await page.goto('/');
  const own = (await (await page.request.get('/api/notifications/count')).json()).unread as number;
  await expect.poll(() => count(page)).toBe(own + 3);

  for (const word of ['bell', 'talk']) await asleep(page, word, 'yard', 'loft');
  const account = (await (await page.request.get('/api/records/account?scope=all&fields=name&limit=1')).json()).records[0];
  await page.goto(`/o/account/${account.id}`);
  await expect(talk.getByRole('link', { name: 'loft Open to see what’s said here' })).toHaveAttribute('href', new RegExp(`^${loft.address}/about`));
  await shot(page, 'talk-silent');
  await expect.poll(() => count(page)).toBe(own + 3);
  await bell.click();
  await expect(panel.getByRole('link', { name: 'yard Open to see what’s new 3' })).toHaveAttribute('href', yard.address);
  await expect(panel.getByRole('link', { name: 'loft Open to see what’s new 4' })).toBeVisible();
  await expect(panel).not.toContainText('Nothing new');
  await shot(page, 'bell-silent', false);
});
