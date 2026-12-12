import { BrowserContext, expect, Page, test } from '@playwright/test';
import { phone, shot } from './kit';

// Other languages and places, on the slice converted with the catalog: the shell, the
// opportunities list and one opportunity's head, a refusal the server writes, and the help
// center's home. English as it was; Polish (other plurals, another order, its own dates and
// money), chosen by the person or asked for by their browser; the pseudo-locale, where words
// that missed the catalog stay plain English; and English right to left.

const people = ['Maya Okafor', 'Tom Lindqvist', 'Sam Idowu'];
const as = (context: BrowserContext, name: string) =>
  context.addCookies([{ name: 'llocal_dev_as', value: String(people.indexOf(name)), url: test.info().project.use.baseURL! }]);
const json = (page: Page, path: string) => page.request.get(path).then(r => r.json());
const speak = (page: Page, language: string | null) => page.request.patch('/api/me/settings', { data: { language } });

/** The company offers these languages; what it offered before, to be put back. */
async function offer(page: Page, languages: string[]): Promise<string[]> {
  const co = await json(page, '/api/setup/company');
  expect((await page.request.put('/api/setup/company', { data: { ...co, languages } })).status()).toBe(200);
  while ((await (await page.request.post('/api/work', { data: {} })).json()).more);
  return co.languages;
}

const noSideways = (page: Page) => page.evaluate(() => document.scrollingElement!.scrollWidth <= document.documentElement.clientWidth + 1);

test.describe.configure({ mode: 'serial' });

test('the slice in English, in Polish by choice and by the browser, in the pseudo-locale and right to left', async ({ page, context }) => {
  test.setTimeout(180_000);
  await as(context, 'Maya Okafor');
  const offered = await offer(page, ['en', 'pl']);
  await as(context, 'Sam Idowu');
  await speak(page, null);
  try {
    const deal = (await json(page, '/api/records/opportunity?scope=mine&limit=1&fields=name,amount,close_date&filter=' + encodeURIComponent(JSON.stringify([{ field: 'is_closed', op: '=', value: false }])))).records[0];

    // English, as it was: the shell, the list and a deal's head.
    await page.goto('/o/opportunity');
    await expect(page.getByPlaceholder('Search or go to')).toBeAttached();
    await expect(page.locator('main')).toContainText(deal.name);
    await shot(page, '32-en-list');
    await page.goto(`/o/opportunity/${deal.id}`);
    await expect(page.locator('.hd h1')).toHaveText(deal.name);
    await shot(page, '32-en-record', false);

    // Polish, chosen from the person's menu: the page stays where it is, and every word,
    // date, amount and count of the slice changes at once.
    await page.getByRole('button', { name: 'Sam Idowu', exact: true }).click();
    await page.getByRole('menuitemradio', { name: 'Polski' }).click();
    await expect(page).toHaveURL(new RegExp(`/o/opportunity/${deal.id}$`));
    await expect(page.locator('html')).toHaveAttribute('lang', 'pl');
    if (!phone()) await expect(page.locator('.hd-a').getByRole('button', { name: 'Edytuj' })).toBeVisible();
    const amount = new Intl.NumberFormat('pl', { style: 'currency', currency: 'USD', maximumFractionDigits: 0 }).format(deal.amount / 100);
    await expect(page.locator('.hd-amt')).toHaveText(amount);
    expect(amount).toMatch(/^\d{1,3}(\s\d{3})*\sUSD$/);
    await shot(page, '32-pl-record', false);
    expect((await json(page, '/api/me/settings')).language).toBe('pl');

    await page.goto('/o/opportunity');
    await expect(page.getByPlaceholder('Szukaj lub przejdź do')).toBeAttached();
    if (!phone()) {
      // A table's count in Polish plurals: 2 to 4 rekordy, 5 to 21 rekordów, 22 rekordy.
      await expect(page.locator('table.dt tfoot td:not(.c-check)').first()).toHaveText(/^\d+ rekord(y|ów)?$/);
    }
    await shot(page, '32-pl-list');

    // A refusal the server writes, in the reader's language, with the name in its place.
    await as(context, 'Maya Okafor');
    const tom = (await json(page, '/api/records/user?limit=200&fields=name')).records.find((u: { name: string }) => u.name === 'Tom Lindqvist').id;
    const flow = await page.request.post('/api/setup/flows', { data: { name: 'Languages: Tom approves', object: 'opportunity', trigger: 'changed', criteria: 'ISCHANGED(Amount)', steps: [{ do: 'ask', user: tom, message: '{{Name}}' }] } }).then(r => r.json());
    await page.request.post(`/api/setup/flows/${flow.id}/switch`, { data: { on: true } });
    await as(context, 'Sam Idowu');
    let made: number | undefined;
    try {
      const own = await page.request.post('/api/records/opportunity', { data: { values: { name: 'Bakery oven line', amount: 4_850_000, close_date: deal.close_date } } }).then(r => r.json());
      made = own.id;
      const path = `/api/records/opportunity/${own.id}`;
      expect((await page.request.patch(path, { data: { values: { amount: 4_900_000 }, was: {} } }).then(r => r.json())).held).toBeTruthy();
      const refused = await page.request.patch(path, { data: { values: { next_step: 'x' }, was: {} } });
      expect((await refused.text()).trim()).toBe('Rekord „Opportunity” czeka na zatwierdzenie i nie można go zmienić, dopóki nie padnie odpowiedź. Zatwierdza: Tom Lindqvist.');
      if (!phone()) {
        await page.goto('/o/opportunity?f=' + encodeURIComponent(JSON.stringify([{ field: 'name', op: '=', value: own.name }])));
        const cell = page.locator(`.dt td[data-id="${own.id}"][data-f="amount"]`);
        // The list may draw again as the held change is heard: the cell is opened once it stays.
        await expect(async () => {
          await cell.dblclick({ timeout: 3000 });
          await expect(cell.locator('.cell-edit input')).toBeFocused({ timeout: 1000 });
        }).toPass({ timeout: 30_000 });
        await page.keyboard.press('ControlOrMeta+a');
        await page.keyboard.type('50000');
        const answered = page.waitForResponse(r => r.request().method() === 'PATCH' && r.url().endsWith(path));
        await page.keyboard.press('Enter');
        expect((await answered).headers()['x-said']).toBeTruthy();
        await expect(page.locator('ui-toasts')).toContainText('Zatwierdza: Tom Lindqvist');
        await shot(page, '32-pl-refused', false);
      }
    } finally {
      // The flow goes, and the deal it held: answered, then deleted, whatever failed above.
      await as(context, 'Maya Okafor');
      await page.request.post(`/api/setup/flows/${flow.id}/switch`, { data: { on: false } });
      if (made) {
        await as(context, 'Tom Lindqvist');
        const held = (await json(page, `/api/records/opportunity/${made}/approval`)).approval;
        if (held) await page.request.post(`/api/approvals/${held.id}/reject`, { data: {} });
        await as(context, 'Maya Okafor');
        await page.request.delete(`/api/records/opportunity/${made}`);
      }
      await page.request.delete(`/api/setup/flows/${flow.id}`);
      await as(context, 'Sam Idowu');
    }

    // The pseudo-locale: every word through the catalog is accented and longer; one that is not stays plain.
    await speak(page, 'en-XA');
    await page.goto('/o/opportunity');
    await expect(page.locator('.otab').first()).toHaveText(/^\[Ħǿḿḗ~+\]$/);
    await shot(page, '32-pseudo-list');
    await page.goto(`/o/opportunity/${deal.id}`);
    await expect(page.locator('.hd h1')).toHaveText(deal.name);
    await shot(page, '32-pseudo-record', false);

    // Right to left: the slice mirrors whole, nothing runs off the side.
    await speak(page, 'ar-XB');
    await page.goto('/o/opportunity');
    await expect(page.locator('html')).toHaveAttribute('dir', 'rtl');
    expect(await noSideways(page)).toBe(true);
    await shot(page, '32-rtl-list');
    await page.goto(`/o/opportunity/${deal.id}`);
    expect(await noSideways(page)).toBe(true);
    // The stage's tip stands under its step, inside the head's card, from the right as from the left.
    if (!phone() && (await page.locator('.hng').count())) {
      const [tip, card, step] = [await page.locator('.hng').boundingBox(), await page.locator('.hd').boundingBox(), await page.locator('.ps.now').boundingBox()];
      expect(tip!.x).toBeGreaterThanOrEqual(card!.x);
      expect(tip!.x + tip!.width).toBeLessThanOrEqual(card!.x + card!.width);
      expect(Math.abs(tip!.x + tip!.width / 2 - (step!.x + step!.width / 2))).toBeLessThan(tip!.width / 2);
    }
    await shot(page, '32-rtl-record', false);
  } finally {
    await as(context, 'Sam Idowu');
    await speak(page, null);
    await as(context, 'Maya Okafor');
    await offer(page, offered);
  }
});

test('with no choice of their own, a person and a customer get their browser’s language where the company offers it', async ({ browser, page, context }) => {
  await as(context, 'Maya Okafor');
  const offered = await offer(page, ['en', 'pl']);
  const polish = await browser.newContext({ locale: 'pl-PL', baseURL: test.info().project.use.baseURL, viewport: test.info().project.use.viewport, isMobile: phone(), hasTouch: phone(), deviceScaleFactor: 2 });
  try {
    await polish.addCookies([{ name: 'llocal_dev_as', value: '0', url: test.info().project.use.baseURL! }]);
    const p = await polish.newPage();
    await p.goto('/o/opportunity');
    await expect(p.locator('html')).toHaveAttribute('lang', 'pl');
    await expect(p.getByPlaceholder('Szukaj lub przejdź do')).toBeAttached();
    // The bell's notices, each one sentence in Polish order, with Polish counts and days.
    await p.getByRole('button', { name: /^Powiadomienia/ }).first().click();
    const bell = p.getByRole('dialog', { name: 'Powiadomienia' });
    await expect(bell.locator('.bp-n:not(.bone)').first()).toBeVisible();
    // A head a third longer than English keeps every word inside the sheet.
    const read = bell.locator('.bp-h .btn');
    if (await read.count()) {
      const [b, h] = [await read.boundingBox(), await bell.locator('.bp-h').boundingBox()];
      expect(b!.x).toBeGreaterThanOrEqual(h!.x);
      expect(b!.x + b!.width).toBeLessThanOrEqual(h!.x + h!.width);
      expect(await read.evaluate(e => e.scrollWidth <= e.clientWidth + 1)).toBe(true);
    }
    await shot(p, '32-pl-bell', false);
    await p.keyboard.press('Escape');
    await p.goto('/help');
    await expect(p.locator('h1')).toHaveText('W czym możemy pomóc?');
    await expect(p.locator('.count').first()).toHaveText(/^\d+ artyku(ł|ły|łów)$/);
    await shot(p, '32-pl-help');
    // A browser asking for a language the company does not offer gets the company's own.
    await page.goto('/help');
    await expect(page.locator('h1')).toHaveText('How can we help?');
    await shot(page, '32-en-help');
  } finally {
    await polish.close();
    await offer(page, offered);
  }
});
