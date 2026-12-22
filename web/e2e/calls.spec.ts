import { expect, Page, test } from '@playwright/test';
import { frozen, phone } from './kit';

frozen();

// Calling from a computer: which app is asked once, the number reaches it whole, and the
// call's log opens for whoever was called. And the screens a call starts from, at every
// width between a phone's and a computer's.

/** A contact with a number of their own. */
const kamala = async (page: Page) => (await page.request.get('/api/records/contact?scope=all&limit=1&q=Kamala%20Doyle').then(r => r.json())).records[0].id;

/** Presses what calls, and answers with the address it opened. The other site is never reached. */
async function rings(page: Page, press: () => Promise<void>) {
  const [tab] = await Promise.all([page.context().waitForEvent('page'), press()]);
  const url = tab.url();
  await tab.close();
  return url;
}

test('A number pressed on a computer asks once which app calls, then opens it there', async ({ page, context }) => {
  test.skip(phone(), 'A phone dials itself');
  await context.route(/voice\.google\.com|teams\.microsoft\.com/, r => r.fulfill({ contentType: 'text/html', body: '' }));
  const id = await kamala(page);
  await page.goto(`/o/contact/${id}`);
  const number = page.locator('.rc-side a[href^="tel:"]').first();
  const digits = (await number.getAttribute('href'))!.replace(/\D/g, '');

  await number.click();
  const ask = page.getByRole('menu', { name: 'Call with' });
  expect(await rings(page, () => ask.getByRole('menuitemradio', { name: 'Google Voice' }).click())).toBe(`https://voice.google.com/u/0/calls?a=nc,%2B1${digits}`);
  await expect(page.getByRole('button', { name: 'Log call' })).toBeVisible();
  await expect(page.locator('.cmpf-h select')).toHaveValue(String(id));

  // Asked once: what is being written stays as it was.
  await page.getByPlaceholder('What was said').fill('Left off at the quote');
  await rings(page, () => number.click());
  await expect(page.getByPlaceholder('What was said')).toHaveValue('Left off at the quote');

  // Changed from the person's own menu, which calls nobody.
  await page.locator('.tool.you').click();
  await page.getByRole('menuitem', { name: 'Call with Google Voice' }).click();
  await ask.getByRole('menuitemradio', { name: 'Microsoft Teams' }).click();
  await expect(ask).toBeHidden();
  expect(context.pages()).toHaveLength(1);
  expect(await rings(page, () => number.click())).toBe(`https://teams.microsoft.com/l/call/0/0?users=4:%2B1${digits}`);
});

test('A phone dials itself, and the log waits for when the call ends', async ({ page }) => {
  test.skip(!phone(), 'A computer opens an app');
  const id = await kamala(page);
  await page.goto(`/o/contact/${id}`);
  await page.locator('.actbar a[href^="tel:"]').click();
  await expect(page.getByRole('dialog').getByRole('button', { name: 'Log call' })).toBeVisible();
  await expect(page.getByRole('menu', { name: 'Call with' })).toBeHidden();
});

test('In a window too narrow for two columns, what is written from Details is seen', async ({ page }) => {
  test.skip(phone(), 'A phone writes in a sheet');
  await page.setViewportSize({ width: 700, height: 900 });
  await page.goto(`/o/contact/${await kamala(page)}`);
  await page.getByRole('link', { name: 'Details' }).click();
  await expect(page.locator('.rc-side')).toBeVisible();
  await page.locator('.hd-reach').getByText('Email').click();
  await expect(page.locator('.cmpf')).toBeVisible();
});

for (const [kind, press] of [['mail', 'Email'], ['call', 'Log a call'], ['event', 'Add an event']]) {
  test(`A record with its ${kind} being written holds together at every width`, async ({ page }) => {
    test.skip(phone(), 'The window is dragged narrower');
    const id = await kamala(page);
    await page.goto(`/o/contact/${id}`);
    await page.locator('.cmp').getByRole('button', { name: press }).click();
    await expect(page.locator('.cmpf')).toBeVisible();
    for (const width of [1100, 960, 900, 820, 768, 700, 650, 640, 639, 390, 340, 307]) {
      await page.setViewportSize({ width, height: 900 });
      expect(await page.evaluate(() => {
        const box = (s: string) => document.querySelector(s)!.getBoundingClientRect(), card = box('.cmpf'), wrong: string[] = [];
        if (document.documentElement.scrollWidth > innerWidth) wrong.push('the page scrolls sideways');
        const search = document.querySelector('.gsearch');
        if (search?.checkVisibility() && box('.appsw').right > box('.gsearch').left) wrong.push('search covers the app switch');
        for (const el of document.querySelectorAll('.cmpf button, .cmpf input, .cmpf textarea')) {
          if (!el.checkVisibility() || el.closest('.seg, .fr-days, .fr-times')) continue;
          const at = el.getBoundingClientRect();
          if (at.left < card.left + 8 || at.right > card.right - 8) wrong.push(`at the composer's edge: ${el.getAttribute('aria-label') ?? el.textContent}`);
        }
        return wrong;
      }), `${width} wide`).toEqual([]);
    }
  });
}
