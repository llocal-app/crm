import { APIRequestContext, Browser, expect, Page, test } from '@playwright/test';
import { frozen, now, phone, quietly, shot } from './kit';

// The browser reads the time from the CRM’s clock: one now on every screen.
frozen();

// The sales side: a quote as the page its customer reads and prints, behind a link that
// expires with it; products picked from the price book and typed in place; a stage's guidance
// on the path; an account's family and domains, and a person at a second account; the
// company's year, which every quarter follows; and erasing a person for a privacy request.
// What a test makes it takes away again.

const mine: [string, number][] = [];
async function make(request: APIRequestContext, object: string, values: Record<string, unknown>) {
  const rec = await request.post(`/api/records/${object}`, { data: { values } }).then(r => r.json());
  mine.push([object, rec.id]);
  return rec;
}
test.afterEach(async ({ request }) => {
  for (const [object, id] of mine.splice(0).reverse()) await request.delete(`/api/records/${object}/${id}`);
});
const first = async (request: APIRequestContext, object: string, q: string) =>
  (await request.get(`/api/records/${object}?scope=all&limit=20&q=${encodeURIComponent(q)}`).then(r => r.json())).records.find((r: any) => r.name === q);
const visit = async (page: Page, object: string, id: number) => {
  await page.goto(`/o/${object}/${id}`);
  await expect(page.getByRole('heading', { level: 1 })).toBeVisible();
};
const details = async (page: Page) => { };
const fits = async (page: Page) => expect(await page.evaluate(() => document.documentElement.scrollWidth > document.documentElement.clientWidth)).toBe(false);
/** A browser signed in to nothing, at the run's width. */
const stranger = async (browser: Browser, page: Page) => {
  const them = await browser.newContext({ viewport: page.viewportSize()!, isMobile: phone(), hasTouch: phone(), deviceScaleFactor: 2 });
  // llocal-dev signs every browser in: this one is Luis, of Support, who may not read a quote.
  await them.addCookies([{ name: 'llocal_dev_as', value: '3', url: test.info().project.use.baseURL! }]);
  return them;
};
/** A deal of its own for a quote, at Brightwater, with Dana as its buyer unless said: the quote is addressed to her. */
async function quoted(request: APIRequestContext, name: string, lines: Record<string, unknown>[], values: Record<string, unknown> = {}, buyer = true) {
  const account = await first(request, 'account', 'Brightwater Hotel Group');
  const deal = await make(request, 'opportunity', { name, close_date: '2099-01-31', account_id: account.id, stage_id: 3 });
  if (buyer) await make(request, 'opportunity_contact_role', { opportunity_id: deal.id, contact_id: (await first(request, 'contact', 'Dana Reyes')).id, role: 'Decision Maker', is_primary: true });
  await request.post(`/api/opportunities/${deal.id}/products`, { data: { lines } });
  const q = (await request.post(`/api/opportunities/${deal.id}/quote`, { data: { values } }).then(r => r.json())).quote;
  mine.push(['quote', q.id]);
  return { deal, q };
}
/** The filled buttons a person sees at once: in the window, not slid away. */
const filled = (page: Page) => page.evaluate(() => [...document.querySelectorAll<HTMLElement>('.btn.fill')].filter(b => { const r = b.getBoundingClientRect(); return b.offsetParent && !b.closest('.away') && r.bottom > 0 && r.top < innerHeight; }).length);
const life = (request: APIRequestContext, id: number) => request.get(`/api/quotes/${id}/life`).then(r => r.json());

test('a quote is built from the price book, sent, viewed, asked about and accepted, and its deal marked won', async ({ page, browser }) => {
  const { deal, q } = await quoted(page.request, 'Bar refit, three stations', [{ name: 'Install and haul-away', unit_price: 240_000 }]);
  await visit(page, 'quote', q.id);
  const path = page.getByRole('list', { name: 'Where the quote is' });
  await expect(path.locator('[aria-current=step]')).toContainText('Draft');
  // Its steps stand side by side, at either width.
  expect(new Set(await path.getByRole('listitem').evaluateAll(els => els.map(e => Math.round(e.getBoundingClientRect().top)))).size).toBe(1);
  await expect(page.locator('.hd')).toContainText('Good until');
  // A line from the price book, picked where the lines are, and a discount offered only when asked for.
  await details(page);
  const lines = page.getByRole('region', { name: 'Lines' });
  await lines.getByRole('button', { name: 'Add products' }).click();
  await page.getByRole('searchbox', { name: 'Find a product' }).fill('ice');
  await page.locator('.ln-pick li button').first().click();
  await expect(lines.locator('.ln-r')).toHaveCount(2);
  await expect(lines).not.toContainText('0 %');
  await expect(lines.getByRole('button', { name: /Add a discount to/ }).first()).toBeVisible();
  await expect(lines.getByRole('button', { name: 'Terms' }).or(lines.locator('summary'))).toContainText('Terms');
  await fits(page);
  // One figure for what the quote asks, to the cent: $8,800 and 8.81% of it, $775.28.
  await expect(lines.locator('.ln-s')).toContainText('Tax at 8.81%');
  await expect(lines.locator('.ln-s')).toContainText('$775.28');
  await expect(lines.locator('.ln-f b')).toHaveText('$9,575.28');
  await expect(page.locator('.hd-amt')).toHaveText('$9,575.28');
  await shot(page, '33-quote-lines');
  await shot(page, '33-quote-record');

  // Send: the one filled button. It opens the mail that carries the quote: on its deal, to Dana, in the quote's words with
  // its link's place marked, its PDF attached; copying the link stays beside it. Sending it marks the quote Sent today.
  const send = page.locator('.hd-a').getByRole('button', { name: 'Send' });
  await expect(send).toHaveClass(/primary/);
  await expect(page.locator('.hd-a').getByRole('link', { name: 'Print or save as PDF' })).toBeVisible({ visible: !phone() });
  await expect(page.locator('.hd-a').getByRole('link', { name: 'Print or save as PDF' })).toHaveText(/Print or save as PDF/);
  await send.click();
  const mail = page.getByRole('form', { name: 'Email' });
  await expect(mail.getByRole('textbox', { name: 'Subject' })).toHaveValue(`Quote ${q.number}: Bar refit, three stations`);
  await expect(mail.locator('.ml-c')).toHaveText(/Dana Reyes/);
  await expect(mail.locator('.ml-b')).toContainText('Hello Dana,');
  await expect(mail.locator('.ml-b .mf.fill')).toHaveText('Link to the quote');
  await expect(mail.locator('.ml-file')).toContainText(`${q.number} Bar refit, three stations.pdf`);
  await expect(mail.locator('.ml-send > button').first()).toHaveClass(/primary/);
  await expect(page.getByRole('button', { name: 'Copy the customer’s link instead' })).toBeVisible();
  // While the mail is written, its Send is the one filled button.
  expect(await page.locator('.btn.primary:visible:not(.ml-lt)').count()).toBe(1);
  await fits(page);
  await shot(page, '33-quote-send', false);
  // Sent for tomorrow morning, so the test can take it back after: a mail that went stays on Dana's and her account's timelines.
  await mail.getByRole('button', { name: 'Send later' }).click();
  await mail.getByRole('group', { name: 'Send later' }).getByRole('button', { name: /Tomorrow morning/ }).click();
  await expect(path.locator('[aria-current=step]')).toContainText('Sent');
  await expect(mail).toHaveCount(0);
  await expect(page.locator('.toast').filter({ hasText: 'Goes tomorrow' })).toBeVisible();
  const link = await page.request.post(`/api/quotes/${q.id}/link`).then(r => r.json());
  expect((await life(page.request, q.id)).versions).toHaveLength(1);
  // The mail is on the deal, with the PDF, and the link it carries is the one its customer opens.
  const said = await page.request.get(`/api/records/opportunity/${deal.id}/timeline`).then(r => r.json());
  const went = [...said.past, ...said.next].find((i: any) => i.kind === 'email');
  expect(went.body).toContain(new URL(link.url).pathname);
  expect(went.mail.files.map((f: any) => f.name)).toEqual([`${q.number} Bar refit, three stations.pdf`]);
  expect((await page.request.delete(`/api/mail/${went.id}`)).ok()).toBe(true);

  // The stranger's page: Viewed once it is open; a question; then their name, and Accept.
  const them = await stranger(browser, page);
  const theirs = await them.newPage();
  await theirs.goto(new URL(new URL(link.url).pathname, test.info().project.use.baseURL).toString());
  await expect(theirs.getByRole('heading', { level: 1 })).toHaveText('Bar refit, three stations');
  for (const words of ['Alderwood Kitchen Co.', '1840 Wazee Street', '(303) 555-0186', 'Brightwater Hotel Group', 'Prepared', 'Good until', 'Maya Okafor', 'Tax at 8.81%']) await expect(theirs.locator('body')).toContainText(words);
  await expect(theirs.getByRole('button', { name: 'Accept quote' })).toHaveClass(/fill/);
  // Never two filled at once in the window; on a phone, the pinned one is always there.
  expect(await filled(theirs)).toBeLessThanOrEqual(1);
  await fits(theirs);
  await expect.poll(async () => (await life(page.request, q.id)).versions[0].views).toBe(1);
  // The customer's page and the print say the seller's figure, with its cents.
  for (const words of ['$8,800.00', '$775.28', '$9,575.28']) await expect(theirs.locator('.doc')).toContainText(words);
  expect(await (await page.request.get(`/api/quotes/${q.id}/page`)).text()).toContain('$9,575.28');
  await shot(theirs, '33-quote-customer');
  await theirs.locator('summary').filter({ hasText: 'Ask a question' }).click();
  await theirs.getByRole('textbox', { name: 'Your question' }).fill('Can the install land in the week of January 11?');
  await theirs.getByRole('button', { name: 'Send' }).click();
  await expect(theirs.getByRole('status').filter({ hasText: 'Maya Okafor will answer you' })).toBeVisible();
  await shot(theirs, '33-quote-asked', false);
  await theirs.getByRole('textbox', { name: 'Your name' }).fill('Dana Reyes');
  await theirs.getByRole('button', { name: 'Accept quote' }).click();
  await expect(theirs.locator('.band.accepted')).toContainText('Accepted by Dana Reyes');
  await expect(theirs.getByRole('button', { name: 'Accept quote' })).toHaveCount(0);
  await expect(theirs.locator('.stamp')).toContainText('Accepted by Dana Reyes');
  await shot(theirs, '33-quote-accepted');
  await them.close();

  // The rep sees each: Accepted on the path, who and when, the question on the timeline; then Mark won.
  await page.reload();
  await expect(path.locator('[aria-current=step]')).toContainText('Accepted');
  await expect(page.getByText(/Accepted by Dana Reyes/)).toBeVisible();
  await expect(page.locator('app-timeline')).toContainText('week of January 11');
  const won = page.locator('.hd-a').getByRole('button', { name: 'Mark the deal won' });
  await expect(won).toHaveClass(/primary/);
  await shot(page, '33-quote-record-accepted');
  const accepted = (await life(page.request, q.id)).versions[0].amount;
  await won.click();
  await expect.poll(async () => (await page.request.get(`/api/records/opportunity/${deal.id}?fields=is_closed,amount`).then(r => r.json()))).toMatchObject({ is_closed: true, amount: accepted });
  await expect(won).toHaveCount(0);
  await fits(page);
});
test('products are picked from the price book and typed in place, the total right with every key', async ({ page }) => {
  const account = await first(page.request, 'account', 'Elm Street Bistro');
  const close = new Date(now() + 45 * 86_400_000).toISOString().slice(0, 10);
  const deal = await make(page.request, 'opportunity', { name: 'Second kitchen line', close_date: close, account_id: account.id, stage_id: 3 });
  await visit(page, 'opportunity', deal.id);
  await details(page);
  const products = page.getByRole('region', { name: 'Products' });
  await products.getByRole('button', { name: 'Add products' }).click();
  await page.getByRole('searchbox', { name: 'Find a product' }).fill('combi');
  await expect(page.locator('.ln-pick li button')).toHaveCount(2);
  await page.getByRole('button', { name: /Combi oven, 10-pan/ }).click();
  await expect(products).toContainText('Combi oven, 10-pan');
  await expect(products.locator('.ln-f')).toContainText('$18,900');
  // A deal that has products has one amount, their total: the head says what the card's Total says, at every key, and that it is theirs.
  const head = page.locator('.hd-amt');
  await expect(head).toHaveText(/^\$18,900\s*from products$/);
  // Typed, the line's total and the sum follow each key before anything is saved.
  const qty = products.getByRole('textbox', { name: 'Quantity of Combi oven, 10-pan' });
  await qty.fill('2');
  await expect(products.locator('.ln-f')).toContainText('$37,800');
  await expect(head).toHaveText(/^\$37,800\s*from products$/);
  await qty.hover();
  await products.getByRole('button', { name: 'Add a discount to Combi oven, 10-pan' }).click();
  await products.getByRole('textbox', { name: 'Discount on Combi oven, 10-pan, in percent' }).fill('10');
  await expect(products.locator('.ln-f')).toContainText('$34,020');
  await expect(head).toHaveText(/^\$34,020\s*from products$/);
  await expect(products.locator('.sum s')).toHaveText('$37,800');
  await shot(page, '04-opportunity-products');
  await products.getByRole('textbox', { name: 'Discount on Combi oven, 10-pan, in percent' }).press('Enter');
  // Saved: the deal's amount follows its lines.
  await expect.poll(async () => (await page.request.get(`/api/records/opportunity/${deal.id}?fields=amount`).then(r => r.json())).amount).toBe(3_402_000);
  await page.reload();
  await details(page);
  await expect(page.getByRole('region', { name: 'Products' }).locator('.ln-f')).toContainText('$34,020');
  await expect(page.locator('.hd-amt')).toHaveText(/^\$34,020\s*from products$/);
  // While it has products its amount is not typed: the server says so in the person's words, and the form leaves the field out.
  const typed = await page.request.patch(`/api/records/opportunity/${deal.id}`, { data: { values: { amount: 100 } } });
  expect(typed.status()).toBe(400);
  expect(await typed.text()).toContain('its products’ total');
  await fits(page);
});

test('erasing a person: who, what goes and what stays, a confirm that names them, and the result', async ({ page }) => {
  const account = await first(page.request, 'account', 'Wren Café');
  const rosa = await make(page.request, 'contact', { first_name: 'Rosa', last_name: 'Vidal', title: 'Barista', email: 'rosa.vidal@wren-cafe.example', account_id: account.id });
  await visit(page, 'contact', rosa.id);
  await page.getByRole('button', { name: /^More:/ }).click();
  await page.getByRole('menuitem', { name: 'Erase for a privacy request' }).click();
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Erase a person');
  await expect(page.getByRole('region', { name: 'Who' })).toContainText('Rosa Vidal');
  await expect(page.getByRole('region', { name: 'Goes for good' })).toContainText('Their record, with its fields');
  // Every kind that could go is counted, mail, calls and meetings apart, even where it is none.
  await expect(page.getByRole('region', { name: 'Goes for good' })).toContainText('0 calls');
  await expect(page.getByRole('region', { name: 'Goes for good' }).locator('li.zero').first()).toBeVisible();
  await expect(page.getByRole('region', { name: 'Stays' })).toContainText('One line in the audit trail that names nobody');
  const erase = page.getByRole('button', { name: 'Erase Rosa Vidal' });
  await expect(erase).toBeDisabled();
  // One act on the page, and since it takes a person away, in ink.
  await expect(page.locator('main .btn.primary:visible')).toHaveCount(0);
  await quietly(page.getByRole('button', { name: 'Cancel' }), erase);
  await shot(page, '08i-erase');
  await page.getByRole('textbox', { name: 'Type Rosa Vidal to confirm' }).fill('rosa vidal');
  await expect(erase).toBeEnabled();
  await erase.click();
  await expect(page.getByText('Rosa Vidal is erased.')).toBeVisible();
  mine.pop();
  expect((await page.request.get(`/api/records/contact/${rosa.id}`)).status()).toBe(404);
  await shot(page, '08i-erase-done');
  // Finding someone from Setup.
  await page.getByRole('button', { name: 'Erase someone else' }).click();
  await page.getByRole('searchbox', { name: 'Who asked to be erased' }).fill('Dana');
  await expect(page.getByRole('link', { name: /Dana Reyes/ })).toBeVisible();
  await shot(page, '08i-erase-find');
  // Someone with a history: what would go is listed by kind and count before anything is asked.
  await page.getByRole('link', { name: /Dana Reyes/ }).first().click();
  await expect(page.getByRole('region', { name: 'Goes for good' })).toContainText(/\d+ emails?/);
  await shot(page, '08i-erase-counted');
});
