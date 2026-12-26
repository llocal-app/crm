import { createServer, request, type Server } from 'node:http';
import { Page, expect, test } from '@playwright/test';
import { phone } from './kit';

// The frame of an app that is open all day, on the foundation's own example (web/example, base/cmd/harbor), and what its pages hear.
const harbor = process.env['HARBOR_URL'] ?? '';
test.skip(!harbor, 'needs the example app, at HARBOR_URL');

/** The way to the app, which can be cut as a host that starts again cuts it. */
async function way() {
  let shut = false;
  const server: Server = createServer((from, to) => {
    if (shut) return void to.writeHead(502).end();
    const on = request(harbor + from.url, { method: from.method, headers: { ...from.headers, host: new URL(harbor).host } }, got => { to.writeHead(got.statusCode!, got.headers); got.pipe(to); });
    to.on('close', () => on.destroy());
    on.on('error', () => to.destroy());
    from.pipe(on);
  });
  await new Promise<void>(up => server.listen(0, '127.0.0.1', up));
  return { url: `http://127.0.0.1:${(server.address() as { port: number }).port}`, cut: () => { shut = true; server.closeAllConnections(); }, mend: () => { shut = false; }, end: () => { server.closeAllConnections(); server.close(); } };
}

// The two widths share the app, so what one says the other hears.
const heard = (page: Page) => page.evaluate(() => (window as unknown as { heard: number[] }).heard);
/** What came from a stream is written down as it comes, before the app makes one thing of the same told twice. */
const listens = (page: Page) => page.addInitScript(() => {
  const all: number[] = ((window as unknown as { heard: number[] }).heard = []), Real = window.EventSource;
  window.EventSource = class extends Real { constructor(url: string) { super(url); this.addEventListener('said', e => all.push(JSON.parse(e.data).say.n)); } };
});

test('the frame, a page cut off that misses and doubles nothing, and one that hears while it is hidden @both', async ({ page, playwright }) => {
  const by = await way(), ada = await playwright.request.newContext({ baseURL: harbor }), wide = !phone();
  const say = async (channel: number, body: string) => (await (await ada.post(`/api/radio/${channel}`, { data: { body } })).json()).n as number;
  const bar = page.getByRole('navigation', { name: 'Harbor' }), list = page.getByRole('navigation', { name: 'Channels' }), said = page.getByRole('list', { name: 'Said' });
  await listens(page);
  await say(1, 'Fog until noon');
  await page.goto(by.url);

  // The bar, and the list its place brings; on a phone the list is the screen.
  await expect(bar.getByRole('link', { name: /^Radio, \d+ waiting$/ })).toHaveAttribute('aria-current', 'page');
  await expect(bar.getByRole('link', { name: 'Boats, something new' })).toBeVisible();
  await expect(bar.getByRole('link', { name: 'Log' })).toBeVisible({ visible: wide });
  if (wide) {
    const edge = page.getByRole('separator', { name: 'Width of the list' }), at = (await edge.boundingBox())!;
    await page.mouse.move(at.x + 4, 300);
    await page.mouse.down();
    await page.mouse.move(at.x + 84, 300);
    await page.mouse.up();
    await expect(edge).toHaveAttribute('aria-valuenow', '344');
    await edge.press('ArrowLeft');
    await page.reload();
    await expect(edge).toHaveAttribute('aria-valuenow', '328');
  }

  // A page, and what stands beside it; on a phone each is a screen, and each goes back to the one before.
  await list.getByRole('link', { name: /All boats/ }).click();
  await expect(said).toContainText('Fog until noon');
  await expect(list).toBeVisible({ visible: wide });
  await expect(bar).toBeVisible({ visible: wide });
  await said.getByRole('link', { name: 'Ada Quay' }).last().click();
  const pane = page.getByRole('complementary', { name: 'Beside the page' });
  await expect(pane.getByRole('heading', { name: 'Ada Quay' })).toBeVisible();
  await expect(said).toBeVisible({ visible: wide });
  await pane.getByRole('button', { name: 'Close' }).click();
  await expect(pane).toHaveCount(0);
  if (!wide) {
    await page.getByRole('button', { name: 'Back' }).click();
    await expect(list).toBeVisible();
    await list.getByRole('link', { name: /All boats/ }).click();
  }

  // Cut off, with nobody at the other end, while more is said.
  const before = await say(1, 'Tern leaves at four');
  await expect(said).toContainText('Tern leaves at four');
  const again: string[] = [];
  by.cut();
  await expect(page.getByText('Can’t reach Harbor.')).toBeVisible();
  page.on('request', r => /catalog|radio/.test(r.url()) && again.push(r.url()));
  const last = await (async () => { let n = before; for (const word of ['Gull', 'Skua', 'Dunlin']) n = await say(1, `${word} is in`); return n; })();
  by.mend();
  await expect(said).toContainText('Dunlin is in');
  await expect(page.getByText('Can’t reach Harbor.')).toHaveCount(0);
  const since = (await heard(page)).filter(n => n >= before);
  expect(since).toContain(last);
  expect(since).toEqual(since.map((_, i) => before + i));
  expect(again).toEqual([]);

  // Hidden, as behind another window: it goes on hearing, and counts.
  await page.evaluate(() => { Object.defineProperty(document, 'hidden', { configurable: true, get: () => true }); document.dispatchEvent(new Event('visibilitychange')); });
  const unseen = await say(1, 'Anybody there?');
  await expect.poll(() => heard(page)).toContain(unseen);
  await expect(said).toContainText('Anybody there?');
  if (wide) await expect(list.getByRole('link', { name: /All boats \d+/ })).toBeVisible();
  await page.evaluate(() => { Object.defineProperty(document, 'hidden', { configurable: true, get: () => false }); document.dispatchEvent(new Event('visibilitychange')); });

  // A shared page stands in the frame, and what the first person alone may hear reaches nobody else.
  if (!wide) await page.getByRole('button', { name: 'Back' }).click();
  await bar.getByRole('button', { name: 'More' }).click();
  await page.getByRole('menuitem', { name: 'Setup' }).click();
  await expect(page.getByRole('main').getByRole('link', { name: 'Object Manager' })).toBeVisible();
  await expect(page.getByRole('navigation', { name: 'Setup' }).getByRole('link', { name: 'People' })).toBeVisible({ visible: wide });
  await page.goto(`${by.url}/_llocal/switch?to=1`);
  await page.goto(`${by.url}/radio/1`);
  await expect(said).toContainText('Anybody there?');
  const kept = await say(3, 'For the pilots'), open = await say(1, 'Over and out');
  await expect(said).toContainText('Over and out');
  await expect.poll(() => heard(page)).toContain(open);
  expect(await heard(page)).not.toContain(kept);
  by.end();
  await ada.dispose();
});
