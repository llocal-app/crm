import { createServer, request, type IncomingMessage, type Server, type ServerResponse } from 'node:http';
import { BrowserContext, Page, expect, test } from '@playwright/test';
import { phone } from './kit';

// The example app (web/example, base/cmd/harbor) on somebody's device: told there with no page open, installed, with no connection and back.
// No browser subscribes without its maker's servers, so a stand-in is the maker: it reads what the app sends as RFC 8291 has a browser read
// it, and hands that to the app's own worker in this one. HARBOR_HOSTS has the app find it, one for each width.
const harbor = process.env['HARBOR_URL'] ?? '', hosts = new Map((process.env['HARBOR_HOSTS'] ?? '').split(',').map(one => one.split('=') as [string, string]));
test.skip(!harbor || hosts.size < 2, 'needs the example app, at HARBOR_URL, with HARBOR_HOSTS');
test.use({ channel: 'chromium', launchOptions: { args: ['--no-proxy-server'] } });

const { subtle } = crypto, text = (s: string) => new TextEncoder().encode(s), based = (b: ArrayBuffer | Uint8Array) => Buffer.from(b as Uint8Array).toString('base64url');
const listen = (server: Server, port = 0) => new Promise<number>(up => server.listen(port, '127.0.0.1', () => up((server.address() as { port: number }).port)));
const whole = async (from: IncomingMessage) => { const parts: Buffer[] = []; for await (const part of from) parts.push(part as Buffer); return Buffer.concat(parts); };

async function browserOf(host: string) {
  const pair = (await subtle.generateKey({ name: 'ECDH', namedCurve: 'P-256' }, false, ['deriveBits'])) as CryptoKeyPair;
  const ours = new Uint8Array(await subtle.exportKey('raw', pair.publicKey)), secret = crypto.getRandomValues(new Uint8Array(16));
  const derive = async (from: BufferSource, salt: BufferSource, info: Uint8Array, bytes: number) =>
    subtle.deriveBits({ name: 'HKDF', hash: 'SHA-256', salt, info: info as BufferSource }, await subtle.importKey('raw', from, 'HKDF', false, ['deriveBits']), bytes * 8);
  return {
    subscription: { endpoint: `https://${host}/${based(secret)}`, keys: { p256dh: based(ours), auth: based(secret) } },
    async reads(sent: Buffer) {
      const salt = sent.subarray(0, 16), theirs = sent.subarray(21, 86);
      const shared = await subtle.deriveBits({ name: 'ECDH', public: await subtle.importKey('raw', theirs, { name: 'ECDH', namedCurve: 'P-256' }, false, []) }, pair.privateKey, 256);
      const input = await derive(shared, secret, Buffer.concat([text('WebPush: info\0'), ours, theirs]), 32);
      const key = await subtle.importKey('raw', await derive(input, salt, text('Content-Encoding: aes128gcm\0'), 16), 'AES-GCM', false, ['decrypt']);
      const plain = Buffer.from(await subtle.decrypt({ name: 'AES-GCM', iv: await derive(input, salt, text('Content-Encoding: nonce\0'), 12) }, key, sent.subarray(86)));
      return plain.subarray(0, plain.lastIndexOf(2)).toString();
    },
  };
}

/** The maker of this browser: what it is sent, given to the browser. */
async function maker(context: BrowserContext, origin: string) {
  const [host, at] = [...hosts][phone() ? 1 : 0], browser = await browserOf(host), given: { back?: string[] }[] = [];
  let subscribed = false, page: Page | undefined;
  await context.exposeFunction('maker', (does: string) => { if (does !== 'asks') subscribed = does === 'subscribes'; return subscribed ? browser.subscription : null; });
  await context.addInitScript(() => {
    const maker = (window as unknown as { maker: (does: string) => Promise<object | null> }).maker;
    const given = async (does: string) => { const s = await maker(does); return s && { toJSON: () => s, unsubscribe: () => maker('ends') }; };
    Object.assign(PushManager.prototype, { getSubscription: () => given('asks'), subscribe: () => given('subscribes') });
  });
  const server = createServer(async (from, to) => {
    if (!browser.subscription.endpoint.endsWith(from.url!)) return void to.writeHead(410).end(); // A browser of an earlier run's.
    const said = await browser.reads(await whole(from));
    to.writeHead(201).end();
    const cdp = await context.newCDPSession(page!);
    const registrationId = await new Promise<string>(is => { cdp.on('ServiceWorker.workerRegistrationUpdated', e => e.registrations[0] && is(e.registrations[0].registrationId)); cdp.send('ServiceWorker.enable'); });
    await cdp.send('ServiceWorker.deliverPushMessage', { origin, registrationId, data: said });
    await cdp.detach();
    given.push(JSON.parse(said));
  });
  await listen(server, +new URL(at).port);
  return { given, by: (open: Page) => { page = open; }, end: () => { server.closeAllConnections(); server.close(); } };
}

/** The way to the app, where somebody may not be signed in, and another version may be there. */
async function way() {
  const is = { nobody: false, version: '' };
  const server = createServer((from, to: ServerResponse) => {
    if (from.url!.startsWith('/_llocal/login')) return void to.writeHead(200, { 'content-type': 'text/html' }).end('<h1>Sign in</h1>');
    if (is.nobody) return void (from.headers['sec-fetch-mode'] === 'navigate' ? to.writeHead(302, { location: '/_llocal/login' }) : to.writeHead(401)).end();
    if (is.version && from.url!.startsWith('/chunk-')) return void to.writeHead(404).end();
    const on = request(harbor + from.url, { method: from.method, headers: { ...from.headers, host: new URL(harbor).host } }, async got => {
      if (!is.version || !from.url!.startsWith('/worker.js')) { to.writeHead(got.statusCode!, got.headers); return void got.pipe(to); }
      to.writeHead(200, { 'content-type': 'text/javascript' }).end((await whole(got)).toString().replace(/"version":"\w+"/, `"version":"${is.version}"`));
    });
    to.on('close', () => on.destroy());
    on.on('error', () => to.destroy());
    from.pipe(on);
  });
  const url = `http://127.0.0.1:${await listen(server)}`;
  return { url, is, end: () => { server.closeAllConnections(); server.close(); } };
}

const shown = (page: Page) => page.evaluate(async () => (await (await navigator.serviceWorker.getRegistration())!.getNotifications()).map(n => `${n.title}: ${n.body}`));
const kept = (page: Page) => page.evaluate(async () => (await caches.has('kept')) ? (await (await caches.open('kept')).keys()).map(k => new URL(k.url).pathname).sort() : []);

test('told with the app closed, installed, with no connection and back, and nothing left for whoever comes next @both', async ({ context, playwright }) => {
  const wide = !phone(), [channel, name, person] = wide ? [4, 'Slipway', 2] : [5, 'Crane', 3], by = await way();
  const ada = await playwright.request.newContext({ baseURL: harbor }), say = (body: string) => ada.post(`/api/radio/${channel}`, { data: { body } });
  await context.grantPermissions(['notifications'], { origin: by.url });
  const push = await maker(context, by.url);
  let page = await context.newPage();
  push.by(page);
  await page.goto(`${by.url}/_llocal/switch?to=${person}`);

  // Offered once somebody has used the app a while, and never again there. A run before this one may have been.
  await page.request.patch(`${by.url}/api/me/settings`, { data: { install_offered: '' } });
  const offered = (open: Page) => open.route('**/api/catalog', async route => { const got = await route.fetch(); await route.fulfill({ response: got, json: { ...(await got.json()), installs: { offer: true } } }); });
  const asks = (open: Page) => open.evaluate(() => dispatchEvent(Object.assign(new Event('beforeinstallprompt'), { prompt: async () => ({ outcome: 'accepted' }) })));
  const offer = page.getByRole('region', { name: 'Install Harbor' });
  await offered(page);
  await page.goto(`${by.url}/radio/${channel}`);
  await expect(page.locator('link[rel=manifest]')).toBeAttached();
  const cdp = await context.newCDPSession(page), { url, errors } = await cdp.send('Page.getAppManifest'), { installabilityErrors } = await cdp.send('Page.getInstallabilityErrors');
  expect([url, errors, installabilityErrors.map(e => e.errorId).filter(id => id !== 'in-incognito')]).toEqual([`${by.url}/app.webmanifest`, [], []]);
  await asks(page);
  await offer.getByRole('button', { name: 'Not now' }).click();
  await expect(offer).toHaveCount(0);
  await page.reload();
  await expect(page.locator('link[rel=manifest]')).toBeAttached();
  await asks(page);
  await page.goto(`${by.url}/settings`);
  await expect(page.getByText('A window of its own')).toHaveCount(0);

  // Told here, by a test that arrives.
  await page.getByRole('switch', { name: 'Notify me here, with Harbor closed' }).check();
  const devices = page.getByRole('listitem').filter({ hasText: 'This device' });
  await expect(devices).toContainText('Chrome on');
  await page.getByRole('button', { name: 'Send a test' }).click();
  await expect(page.getByText('It arrived.')).toBeVisible();
  await expect.poll(() => shown(page)).toEqual(['Harbor: This is how you hear of things here.']);

  // Two things said of one channel are one notice, which opens it, in the page that is there; read, it goes.
  await say('Mind the slip');
  await expect.poll(() => shown(page)).toContain('Ada Quay: Mind the slip');
  await say('It is wet');
  await expect.poll(() => shown(page)).toContain('Ada Quay: Mind the slip\nIt is wet');
  const [worker] = context.serviceWorkers();
  await worker.evaluate(async tag => { const [notification] = await (self as any).registration.getNotifications({ tag }); dispatchEvent(new (self as any).NotificationEvent('notificationclick', { notification })); }, `radio:${channel}`);
  await expect(page).toHaveURL(`${by.url}/radio/${channel}`);
  const said = page.getByRole('list', { name: 'Said' });
  await expect(said).toContainText('It is wet');
  await expect.poll(() => shown(page)).not.toContain('Ada Quay: Mind the slip\nIt is wet');
  await expect.poll(() => push.given.at(-1)?.back).toEqual([`radio:${channel}`]);

  // Installed, it keeps what was read, and opens on it with no connection. What is written waits, whatever becomes of the page, and goes once.
  await page.close();
  await context.addInitScript(() => { const real = matchMedia; window.matchMedia = q => (q === '(display-mode: standalone)' ? Object.assign(real('all')) : real(q)); });
  page = await context.newPage();
  push.by(page);
  await page.goto(`${by.url}/radio/${channel}`);
  await expect(page.getByRole('list', { name: 'Said' })).toContainText('Mind the slip');
  await expect.poll(() => kept(page)).toEqual(expect.arrayContaining(['/_llocal/me', '/api/catalog', '/api/radio']));
  await expect.poll(() => page.evaluate(async () => (await caches.keys()).some(name => name.startsWith('shell')))).toBe(true);
  await context.setOffline(true);
  await page.reload();
  await expect(page.getByRole('list', { name: 'Said' })).toContainText('It is wet');
  await expect(page.getByText('Can’t reach Harbor.')).toBeVisible();
  const mine = `Hauling at ${Date.now()}`, waits = page.getByRole('listitem').filter({ hasText: mine });
  await page.getByRole('textbox', { name: `Say on ${name}` }).fill(mine);
  await page.keyboard.press('Enter');
  await expect(waits).toContainText('Waits for a connection');
  await page.reload();
  await expect(waits).toContainText('Waits for a connection');
  if (wide) {
    // A screen not opened before is there too.
    await page.getByRole('link', { name: 'Tides' }).click();
    await expect(page.getByText('High water 6:10, 1.8 m')).toBeVisible();
    await page.goBack();
  }
  await say('Said meanwhile');
  await context.setOffline(false);
  await expect(page.getByRole('list', { name: 'Said' })).toContainText('Said meanwhile');
  await expect(waits).not.toContainText('Waits');
  await expect(page.getByText('Can’t reach Harbor.')).toHaveCount(0);
  expect(((await (await ada.get('/api/radio')).json()) as { body: string }[]).filter(l => l.body === mine)).toHaveLength(1);

  // Another version takes over at once, and a page of the one before still opens what it hadn't yet.
  if (wide) {
    by.is.version = 'later';
    const other = await context.newPage();
    await other.goto(by.url);
    await expect.poll(() => page.evaluate(async () => (await caches.keys()).includes('shell later'))).toBe(true);
    await page.getByRole('link', { name: 'Log' }).click();
    await expect(page.getByRole('heading', { name: 'Reports' })).toBeVisible();
    by.is.version = '';
    await other.close();
  }

  // Nobody is signed in any more: nothing stays that anybody wrote.
  by.is.nobody = true;
  await page.goto(`${by.url}/radio/${channel}`);
  await expect(page.getByRole('heading', { name: 'Sign in' })).toBeVisible();
  await expect.poll(() => kept(page)).toEqual(['/whose']);
  by.is.nobody = false;
  await page.goto(`${by.url}/_llocal/switch?to=1`);
  await expect.poll(() => page.evaluate(async () => (await caches.match('/whose'))?.text())).toBe('u_dev_bo@harbor.example');
  await expect.poll(() => page.evaluate(() => (window as unknown as { maker: (does: string) => unknown }).maker('asks'))).toBe(null);
  push.end();
  by.end();
  await ada.dispose();
});
