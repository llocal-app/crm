import { devices, expect, Page, test } from '@playwright/test';
import { open, stands, words } from './box/open';
import { frozen, phone, shot, unique } from './kit';

// Emoji and pictures, on the box's own page.
frozen();
test.use({ userAgent: async ({}, use, info) => use(info.project.name === 'p390' ? devices['Pixel 7'].userAgent : undefined) });

const gif = 'R0lGODlhDAAMAIEAAP8AAAAAAAAAAAAAACH/C05FVFNDQVBFMi4wAwEAAAAh+QQAHgAAACwAAAAADAAMAAAIFgABCBxIsKDBgwgTKlzIsKHDhxARBgQAIfkEAR4AAQAsAAAAAAwADACBAAD/AAAAAAAAAAAACBYAAQgcSLCgwYMIEypcyLChw4cQEQYEADs=';
const send = (page: Page) => (phone() ? page.getByRole('button', { name: 'Send', exact: true }).tap() : page.keyboard.press('Enter'));
const last = (page: Page) => page.locator('ol > li').last();

// What a page has to work with, made in it: a photograph of a phone, with where and how it was held, and other kinds.
const make = () => {
  const drawn = async (w: number, h: number, type: string, clear = false) => {
    const c = new OffscreenCanvas(w, h), x = c.getContext('2d')!;
    if (!clear) { const g = x.createLinearGradient(0, 0, w, h); g.addColorStop(0, '#d6e6f2'); g.addColorStop(1, '#31543c'); x.fillStyle = g; x.fillRect(0, 0, w, h); }
    for (let i = 0, n = clear ? 5 : 1400; i < n; i++) { x.fillStyle = `hsl(${(i * 47) % 360} 45% ${30 + (i % 50)}%)`; x.beginPath(); x.ellipse((i * 7919) % w, (i * 104729) % h, w / 60 + (i % 40), h / 80 + (i % 30), i, 0, 7); x.fill(); }
    return new Uint8Array(await (await c.convertToBlob({ type, quality: 0.97 })).arrayBuffer());
  };
  const ascii = (s: string) => [...s].map(c => c.charCodeAt(0));
  // Orientation 6: held upright, its top to the right; then a name nobody should read.
  const taken = [...ascii('Exif\0\0MM\0*'), 0, 0, 0, 8, 0, 1, 1, 0x12, 0, 3, 0, 0, 0, 1, 0, 6, 0, 0, 0, 0, 0, 0, ...ascii('GPS 52.2297N 21.0122E')];
  const photo = async (w: number, h: number) => { const b = await drawn(w, h, 'image/jpeg'); return new Uint8Array([...b.subarray(0, 2), 0xff, 0xe1, 0, taken.length + 2, ...taken, ...b.subarray(2)]); };
  return { drawn, photo, file: (b: Uint8Array<ArrayBuffer>, name: string, type: string) => new File([b], name, { type }) };
};

test('each kind of picture leaves the browser as it should', async ({ page }) => {
  await open(page);
  await stands(page);
  const got = await page.evaluate(async ([gif, source]) => {
    const { drawn, photo, file } = (0, eval)(`(${source})`)() as ReturnType<typeof make>, { ready } = (window as any).box, out: Record<string, string> = {};
    const heavy = await photo(4032, 3024), moves = Uint8Array.from(atob(gif), c => c.charCodeAt(0));
    const cases: [string, File, boolean?][] = [
      ['a phone’s photo', file(heavy, 'IMG_0412.JPG', 'image/jpeg')],
      ['the same, sent whole', file(heavy, 'IMG_0412.JPG', 'image/jpeg'), true],
      ['a small one that tells where', file(await photo(640, 480), 'here.jpg', 'image/jpeg')],
      ['a small drawing', file(await drawn(300, 200, 'image/png', true), 'logo.png', 'image/png')],
      ['a large one, clear in places', file(await drawn(3000, 1000, 'image/png', true), 'banner.png', 'image/png')],
      ['one that moves', file(moves, 'wave.gif', 'image/gif')],
      ['a kind this browser can’t open', file(new Uint8Array([0, 0, 0, 24, ...new TextEncoder().encode('ftypheic')]), 'IMG_0001.HEIC', '')],
      ['no picture', file(new Uint8Array(9), 'plan.pdf', 'application/pdf')],
    ];
    await Promise.all(cases.map(async ([what, given, whole]) => {
      const { file: f, said, unread } = await ready(given, whole), bytes = new Uint8Array(await f.arrayBuffer()), small = said?.small && (await createImageBitmap(await (await fetch(`data:image/webp;base64,${said.small}`)).blob()));
      const size = f === given ? 'as it is' : f.size > given.size ? 'larger' : f.size <= 400 << 10 ? 'under 400 KB' : `${f.size >> 10} KB`;
      const clear = f !== given && (() => { return createImageBitmap(f).then(b => { const x = new OffscreenCanvas(9, 9).getContext('2d')!; x.drawImage(b, 0, 0, 9, 9); return x.getImageData(0, 0, 9, 9).data.some((v, i) => i % 4 === 3 && v < 255); }); })();
      out[what] = [f.name, said ? `${said.width}x${said.height}` : 'unsaid', size, new TextDecoder('latin1').decode(bytes).includes('GPS') ? 'tells where' : '', small ? `small ${small.width}x${small.height}` : '', said?.moves ? 'moves' : '', (await clear) ? 'clear' : '', unread ? 'unread' : ''].filter(Boolean).join(', ');
    }));
    return out;
  }, [gif, make.toString()]);
  expect(got).toEqual({
    'a phone’s photo': 'IMG_0412.webp, 1920x2560, under 400 KB, small 480x640',
    'the same, sent whole': 'IMG_0412.JPG, 3024x4032, as it is, tells where, small 480x640',
    'a small one that tells where': 'here.webp, 480x640, under 400 KB',
    'a small drawing': 'logo.png, 300x200, as it is',
    'a large one, clear in places': 'banner.webp, 2560x853, under 400 KB, small 640x213, clear',
    'one that moves': 'wave.gif, 12x12, as it is, small 12x12, moves',
    'a kind this browser can’t open': 'IMG_0001.HEIC, unsaid, as it is, unread',
    'no picture': 'plan.pdf, unsaid, as it is',
  });
});

test('an emoji found, one of our own added, and pictures sent and seen', { tag: '@both' }, async ({ page }) => {
  const failed: string[] = [], asked: string[] = [], own = unique('shipped').toLowerCase();
  page.on('pageerror', e => failed.push(e.message));
  page.on('request', r => /\/api\/(files|emoji)/.test(r.url()) && asked.push(`${r.method()} ${new URL(r.url()).pathname}`));
  await page.emulateMedia({ reducedMotion: 'reduce' });
  await page.request.patch('/api/me/settings', { data: { emoji: {} } });
  for (const { place } of await page.request.get('/api/drafts').then(r => r.json())) await page.request.delete(`/api/drafts/${place}`);
  await open(page, { query: '?records' });
  await stands(page);
  await words(page).click();

  const smile = page.getByRole('button', { name: 'Emoji', exact: true }), pop = page.getByRole('dialog', { name: 'Emoji' }), find = pop.getByRole('combobox', { name: 'Find an emoji' }), chosen = pop.locator('.ep-foot b');
  await smile.click();
  await expect(pop.getByRole('option')).not.toHaveCount(0);
  await expect.poll(() => pop.getByRole('option').count()).toBeGreaterThan(1800);
  await shot(page, 'emoji', false);
  if (!phone()) {
    await expect(find).toBeFocused();
    await page.keyboard.press('ArrowDown');
    await page.keyboard.press('ArrowRight');
    await expect(pop.getByRole('option', { selected: false }).and(pop.locator('.on'))).toHaveCount(1);
  }
  await pop.getByRole('button', { name: 'Skin tone' }).click();
  await pop.getByRole('radio', { name: 'Medium', exact: true }).click();
  await find.fill('wave');
  await expect(chosen).toHaveText('wave');
  await shot(page, 'emoji-found', false);
  await find.press('Enter');
  await expect(words(page)).toHaveText('👋🏽 ');

  await smile.click();
  await pop.getByRole('button', { name: 'Add emoji' }).click();
  const picker = page.waitForEvent('filechooser');
  await pop.getByRole('button', { name: 'Its picture' }).click();
  await (await picker).setFiles({ name: 'Ship it.gif', mimeType: 'image/gif', buffer: Buffer.from(gif, 'base64') });
  const name = pop.getByRole('textbox', { name: 'Name', exact: true });
  await expect(name).toHaveValue('ship-it');
  await name.fill('tada');
  await pop.getByRole('button', { name: 'Add', exact: true }).click();
  await expect(pop.getByRole('alert')).toHaveText('There’s a :tada: already.');
  await name.fill(own);
  await pop.getByRole('button', { name: 'Add', exact: true }).click();
  await expect(pop.getByRole('listitem').filter({ hasText: `:${own}:` })).toBeVisible();
  await name.fill(`${own}-2`);
  await pop.getByRole('textbox', { name: 'Or another name for' }).fill(`:${own}:`);
  await pop.getByRole('button', { name: 'Add', exact: true }).click();
  await expect(pop.getByRole('listitem').filter({ hasText: `:${own}-2:` })).toBeVisible();
  await shot(page, 'emoji-own', false);
  await page.keyboard.press('Escape');
  await words(page).click();
  await page.keyboard.type(`:${own}-2: `);
  await expect(words(page).locator('.emoji')).toHaveText(`:${own}:`);
  expect(await words(page).locator('.emoji').evaluate(el => getComputedStyle(el).backgroundImage)).toContain('&still');

  await page.keyboard.type('#');
  const [first] = await page.request.get('/api/records/account?limit=20&fields=name').then(r => r.json()).then(r => r.records as { id: number; name: string }[]);
  await page.keyboard.type(first.name.slice(0, 3));
  await page.getByRole('option', { name: first.name }).click();
  await expect(words(page).locator('.rt-at')).toHaveText(first.name);
  await send(page);
  await expect(last(page).locator('.emoji')).toHaveText(`:${own}:`);
  await expect(last(page).getByRole('link', { name: first.name })).toHaveAttribute('href', `/o/account/${first.id}`);
  await page.request.patch(`/api/records/account/${first.id}`, { data: { values: { name: `${first.name} Kitchens` } } });
  await expect(last(page).getByRole('link', { name: `${first.name} Kitchens` })).toBeVisible();
  await page.request.patch(`/api/records/account/${first.id}`, { data: { values: { name: first.name } } });

  await words(page).evaluate(async (el, [gif, source]) => {
    const { photo, file } = (0, eval)(`(${source})`)() as ReturnType<typeof make>, clipboardData = new DataTransfer();
    clipboardData.items.add(file(await photo(2400, 1800), 'dock.jpg', 'image/jpeg'));
    clipboardData.items.add(file(Uint8Array.from(atob(gif), c => c.charCodeAt(0)), 'wave.gif', 'image/gif'));
    el.dispatchEvent(new ClipboardEvent('paste', { clipboardData, bubbles: true, cancelable: true }));
  }, [gif, make.toString()]);
  const files = page.getByRole('list', { name: 'Files to send' });
  await expect(files.getByRole('checkbox', { name: 'Send original' })).not.toBeChecked();
  await expect(files.getByRole('status')).toHaveCount(0);
  const kept = () => page.evaluate(() => fetch('/api/drafts').then(r => r.json()).then(all => all[0]?.files.map((f: { name: string }) => f.name).join()));
  await expect.poll(kept).toBe('dock.webp,wave.gif');
  await files.getByRole('checkbox', { name: 'Send original' }).check();
  await expect.poll(kept).toBe('dock.jpg,wave.gif');
  await files.getByRole('checkbox', { name: 'Send original' }).uncheck();
  await expect.poll(kept).toBe('dock.webp,wave.gif');
  await shot(page, 'pictures-to-send', false);
  asked.length = 0;
  await words(page).click();
  await send(page);
  const dock = last(page).getByRole('img', { name: 'dock' }), wave = last(page).getByRole('img', { name: 'wave.gif' });
  await expect.poll(() => dock.evaluate((i: HTMLImageElement) => `${i.naturalWidth}x${i.naturalHeight}`)).toBe('480x640');
  await expect(wave).toHaveAttribute('src', /^data:/);
  expect(asked.filter(a => /files\/\d+$/.test(a)), 'a list never asks for the whole picture').toEqual([]);
  await last(page).getByRole('button', { name: 'Have it move' }).click();
  await expect(wave).toHaveAttribute('src', /\/api\/files\/\d+$/);
  await shot(page, 'pictures-sent', false);

  await page.keyboard.press('Escape');
  await page.reload();
  await stands(page);
  await words(page).click();
  await smile.click();
  await expect(pop.getByRole('option').first()).toHaveText(`:${own}:`);
  await pop.getByRole('button', { name: 'Add emoji' }).click();
  await pop.getByRole('button', { name: `Remove :${own}:` }).click();
  await expect(pop.getByRole('listitem').filter({ hasText: own })).toHaveCount(0);
  await page.evaluate(() => (window as any).box.useLanguage('pl'));
  await page.keyboard.press('Escape');
  await words(page).click();
  await page.keyboard.type(':konf');
  await expect(page.getByRole('option', { name: ':tada:' })).toBeVisible();
  expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBe(0);
  expect(failed).toEqual([]);
});
