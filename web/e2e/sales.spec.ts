import { APIRequestContext, Browser, expect, Page, test } from '@playwright/test';
import { writeFileSync } from 'node:fs';
import { inflateSync } from 'node:zlib';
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
const details = async (page: Page) => { if (phone()) await page.getByRole('link', { name: 'Details' }).click(); };
const fits = async (page: Page) => expect(await page.evaluate(() => document.documentElement.scrollWidth > document.documentElement.clientWidth)).toBe(false);
/** The cooler deal's quote, as the seed made it. */
async function cooler(request: APIRequestContext) {
  const deal = await first(request, 'opportunity', 'Walk-in cooler replacement');
  return (await request.get(`/api/records/quote?scope=all&limit=5&filter=${encodeURIComponent(JSON.stringify([{ field: 'opportunity_id', op: '=', value: deal.id }]))}`).then(r => r.json())).records[0];
}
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
  if (phone()) await page.getByRole('link', { name: 'Activity' }).click();
  await shot(page, '33-quote-record');

  // Send: the one filled button. It opens the mail that carries the quote: on its deal, to Dana, in the quote's words with
  // its link's place marked, its PDF attached; copying the link stays beside it. Sending it marks the quote Sent today.
  const send = phone() ? page.locator('.actbar').getByRole('button', { name: 'Send' }) : page.locator('.hd-a').getByRole('button', { name: 'Send' });
  await expect(send).toHaveClass(/primary/);
  await expect(page.locator('.hd-a').getByRole('link', { name: 'Print or save as PDF' })).toBeVisible({ visible: !phone() });
  if (!phone()) await expect(page.locator('.hd-a').getByRole('link', { name: 'Print or save as PDF' })).toHaveText(/Print or save as PDF/);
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
  if (phone()) expect(await filled(theirs)).toBe(1); else expect(await filled(theirs)).toBeLessThanOrEqual(1);
  await fits(theirs);
  await expect.poll(async () => (await life(page.request, q.id)).versions[0].views).toBe(1);
  // The customer's page and the print say the seller's figure, with its cents.
  for (const words of ['$8,800.00', '$775.28', '$9,575.28']) await expect(theirs.locator('.doc')).toContainText(words);
  expect(await (await page.request.get(`/api/quotes/${q.id}/page`)).text()).toContain('$9,575.28');
  await shot(theirs, '33-quote-customer');
  // On a phone the answer is pinned to the window's foot, its total and its day with it: Accept takes them to their name.
  if (phone()) {
    const pin = theirs.getByRole('navigation', { name: 'Your answer' });
    await expect(pin).toContainText('Good until');
    await pin.getByRole('link', { name: 'Accept' }).click();
    await expect(theirs.getByRole('textbox', { name: 'Your name' })).toBeFocused();
    await expect(pin).toHaveClass(/away/);
  }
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
  await expect(page.locator('crm-timeline')).toContainText('week of January 11');
  const won = phone() ? page.locator('.actbar').getByRole('button', { name: 'Mark the deal won' }) : page.locator('.hd-a').getByRole('button', { name: 'Mark the deal won' });
  await expect(won).toHaveClass(/primary/);
  await shot(page, '33-quote-record-accepted');
  const accepted = (await life(page.request, q.id)).versions[0].amount;
  await won.click();
  await expect.poll(async () => (await page.request.get(`/api/records/opportunity/${deal.id}?fields=is_closed,amount`).then(r => r.json()))).toMatchObject({ is_closed: true, amount: accepted });
  await expect(won).toHaveCount(0);
  await fits(page);
});

test('without a mailbox, Send says so where the mail would be, offers to ask an Admin, and still copies the link', async ({ page, context }) => {
  // Ana, the newest of the sales team, has no mailbox yet.
  await context.addCookies([{ name: 'llocal_dev_as', value: '7', url: test.info().project.use.baseURL! }]);
  const { deal, q } = await quoted(page.request, 'Pass-through warmer, one station', [{ name: 'Pass-through warmer', unit_price: 390_000 }]);
  await visit(page, 'quote', q.id);
  const send = phone() ? page.locator('.actbar').getByRole('button', { name: 'Send' }) : page.locator('.hd-a').getByRole('button', { name: 'Send' });
  await send.click();
  const mail = page.getByRole('form', { name: 'Email' });
  await expect(mail.getByText('No mailbox connected')).toBeVisible();
  await expect(mail.getByRole('button', { name: 'Ask an Admin' })).toHaveClass(/primary/);
  await expect(mail.getByRole('textbox', { name: 'Subject' })).toHaveValue(`Quote ${q.number}: Pass-through warmer, one station`);
  // What the words say is attached is: the PDF is there, ready for when a mailbox is.
  await expect(mail.locator('.ml-file')).toContainText(`${q.number} Pass-through warmer, one station.pdf`);
  expect((await page.request.get(`/api/records/opportunity/${deal.id}/files`).then(r => r.json())).length).toBe(1);
  await fits(page);
  await shot(page, '33-quote-send-no-mailbox', false);
  await page.getByRole('button', { name: 'Copy the customer’s link instead' }).click();
  await expect(page.getByRole('list', { name: 'Where the quote is' }).locator('[aria-current=step]')).toContainText('Sent');
});

test('a quote changed after it was sent: its old link says so and keeps what it said; sent again, it is a new version', async ({ page, browser }) => {
  const { q } = await quoted(page.request, 'Prep line, two coolers', [{ name: 'Reach-in cooler, two door', unit_price: 610_000 }], {}, false);
  const old = await page.request.post(`/api/quotes/${q.id}/link`).then(r => r.json());
  const line = (await page.request.get(`/api/records/quote_line_item?filter=${encodeURIComponent(JSON.stringify([{ field: 'quote_id', op: '=', value: q.id }]))}`).then(r => r.json())).records[0];
  await page.request.patch(`/api/records/quote_line_item/${line.id}`, { data: { values: { quantity: 2 } } });
  await visit(page, 'quote', q.id);
  await expect(page.getByText(/Changed since it was sent/)).toBeVisible();
  const again = phone() ? page.locator('.actbar').getByRole('button', { name: 'Send again' }) : page.locator('.hd-a').getByRole('button', { name: 'Send again' });
  await expect(again).toHaveClass(/primary/);
  await shot(page, '33-quote-record-changed');
  // Addressed to the account and no one in it: the mail waits for whom it is to, and the link can still be copied.
  await again.click();
  const mail = page.getByRole('form', { name: 'Email' });
  await expect(mail.getByRole('textbox', { name: 'Subject' })).toHaveValue(`Quote ${q.number}: Prep line, two coolers`);
  await expect(mail.locator('.ml-c')).toHaveCount(0);
  await expect(mail.locator('.ml-b')).toContainText('Hello,');
  await expect(page.getByRole('button', { name: 'Copy the customer’s link instead' })).toBeVisible();
  await mail.getByRole('button', { name: 'Cancel' }).click();
  await expect(page.locator('.ql-send')).toHaveCount(0);
  const them = await stranger(browser, page);
  const theirs = await them.newPage();
  await theirs.goto(new URL(new URL(old.url).pathname, test.info().project.use.baseURL).toString());
  await expect(theirs.locator('.band')).toContainText('This quote changed since it was sent');
  await expect(theirs.locator('body')).toContainText('$6,100');
  await expect(theirs.locator('body')).not.toContainText('$12,200');
  await expect(theirs.getByRole('button', { name: 'Accept quote' })).toHaveCount(0);
  await expect(theirs.locator('.who')).toContainText('(303) 555-0186');
  await shot(theirs, '33-quote-replaced');
  await again.click();
  await page.getByRole('button', { name: 'Copy the customer’s link instead' }).click();
  await expect(page.getByText(/Changed since it was sent/)).toHaveCount(0);
  expect((await life(page.request, q.id)).versions).toHaveLength(2);
  await theirs.reload();
  await expect(theirs.locator('body')).not.toContainText('$12,200');
  await them.close();
});

test('an expired quote stays readable, says when it ran out, and offers the way to a new one', async ({ page, browser }) => {
  // Owen's first quote, as the seed made it: prepared and sent five weeks ago, good for a month.
  const deal = await first(page.request, 'opportunity', 'Combi oven and install');
  const q = (await page.request.get(`/api/records/quote?scope=all&limit=5&sort=id&fields=name,created_at,expiration_date&filter=${encodeURIComponent(JSON.stringify([{ field: 'opportunity_id', op: '=', value: deal.id }]))}`).then(r => r.json())).records[0];
  expect(q.created_at.slice(0, 10) < q.expiration_date).toBe(true);
  const ran = new Date(q.expiration_date + 'T12:00:00Z');
  // The customer's looks with the one to come: a run of this test before it looked too.
  const looks = (await page.request.get(`/api/quotes/${q.id}/life`).then(r => r.json())).versions[0].views + 1;
  const link = await page.request.post(`/api/quotes/${q.id}/link`).then(r => r.json());
  const them = await stranger(browser, page);
  const theirs = await them.newPage();
  await theirs.goto(new URL(new URL(link.url).pathname, test.info().project.use.baseURL).toString());
  await expect(theirs.locator('.band')).toContainText(`Expired on ${ran.toLocaleDateString('en-US', { month: 'short', day: 'numeric', year: 'numeric', timeZone: 'UTC' })}`);
  await expect(theirs.locator('body')).toContainText('Combi oven, 10-pan');
  await expect(theirs.getByRole('button', { name: 'Accept quote' })).toHaveCount(0);
  await expect(theirs.getByRole('heading', { name: 'Ask for a new one' })).toBeVisible();
  await expect(theirs.getByRole('button', { name: 'Send' })).toHaveClass(/fill/);
  // Never two filled at once in the window; on a phone, the pinned one is always there.
  if (phone()) expect(await filled(theirs)).toBe(1); else expect(await filled(theirs)).toBeLessThanOrEqual(1);
  if (phone()) await expect(theirs.getByRole('navigation', { name: 'Your answer' })).toContainText('Ask for a new one');
  await shot(theirs, '33-quote-expired');
  // A link that is not one sent says so and offers the way on, never the quote.
  await theirs.goto(new URL(new URL(link.url).pathname.replace(/-[0-9a-f]+$/, '-' + '0'.repeat(32)), test.info().project.use.baseURL).toString());
  await expect(theirs.getByRole('heading', { name: /This page isn.t here/ })).toBeVisible();
  await expect(theirs.locator('body')).not.toContainText('Combi oven');
  await them.close();
  await visit(page, 'quote', q.id);
  await expect(page.getByRole('list', { name: 'Where the quote is' }).locator('[aria-current=step]')).toContainText('Expired');
  // Expired is amber, in the head and on the path; its act is to make it good again, and then to send it again.
  await expect(page.locator('.ql .ps.ran')).toContainText('Expired');
  await expect(page.locator('.hd .ql-ran')).toContainText('Expired');
  // The customer's look came after it ran out: counted, but no step of its path, which keeps its days in order.
  await expect(page.locator('.ql .ps', { hasText: 'Viewed' })).not.toHaveClass(/done/);
  await expect(page.locator('.ql .ps', { hasText: 'Viewed' }).locator('small')).toHaveCount(0);
  await expect(page.locator('.ql-facts')).toContainText(looks === 1 ? 'Opened once, after it ran out' : `Opened ${looks} times, after it ran out`);
  const extend = phone() ? page.locator('.actbar').getByRole('button', { name: 'Good for 30 more days' }) : page.locator('.hd-a').getByRole('button', { name: 'Good for 30 more days' });
  await expect(extend).toHaveClass(/primary/);
  await shot(page, '33-quote-record-expired');
  await extend.click();
  await expect(page.getByText(/Changed since it was sent/)).toBeVisible();
  await expect(page.locator('.hd-a, .actbar').getByRole('button', { name: 'Send again' }).first()).toBeVisible();
  await shot(page, '33-quote-record-extended');
  // As the seed had it, for whatever comes after.
  expect((await page.request.patch(`/api/records/quote/${q.id}`, { data: { values: { expiration_date: q.expiration_date }, was: {} } })).ok()).toBe(true);
});

/**
 * The text of each page of a PDF Chromium made: its content streams inflated, each string drawn
 * read back through its fonts' ToUnicode maps.
 */
function pagesOf(pdf: Buffer): string[] {
  const raw = pdf.toString('latin1'), objects = new Map<number, { dict: string; stream?: Buffer }>();
  for (const m of raw.matchAll(/(\d+) 0 obj\s*([\s\S]*?)endobj/g)) {
    const body = m[2], at = body.indexOf('stream');
    let stream: Buffer | undefined;
    if (at >= 0) {
      const start = m.index! + m[0].indexOf(m[2]) + at + 'stream'.length + (raw[m.index! + m[0].indexOf(m[2]) + at + 6] === '\r' ? 2 : 1);
      const end = raw.indexOf('endstream', start);
      const bytes = pdf.subarray(start, end);
      try { stream = /FlateDecode/.test(body.slice(0, at)) ? inflateSync(bytes) : bytes; } catch { stream = undefined; }
    }
    objects.set(+m[1], { dict: at >= 0 ? body.slice(0, at) : body, stream });
  }
  const glyphs = new Map<string, Map<string, string>>();
  const cmap = (ref: number) => {
    const map = new Map<string, string>(), text = objects.get(ref)?.stream?.toString('latin1') ?? '';
    for (const b of text.matchAll(/beginbfchar([\s\S]*?)endbfchar/g)) for (const p of b[1].matchAll(/<([0-9A-Fa-f]+)>\s*<([0-9A-Fa-f]+)>/g)) map.set(p[1].toUpperCase(), String.fromCodePoint(...(p[2].match(/.{4}/g) ?? []).map(h => parseInt(h, 16))));
    for (const b of text.matchAll(/beginbfrange([\s\S]*?)endbfrange/g)) for (const p of b[1].matchAll(/<([0-9A-Fa-f]+)>\s*<([0-9A-Fa-f]+)>\s*<([0-9A-Fa-f]+)>/g)) {
      const lo = parseInt(p[1], 16), hi = parseInt(p[2], 16), to = parseInt(p[3], 16);
      for (let g = lo; g <= hi; g++) map.set(g.toString(16).toUpperCase().padStart(p[1].length, '0'), String.fromCodePoint(to + g - lo));
    }
    return map;
  };
  const out: string[] = [];
  for (const [, o] of objects) {
    if (!/\/Type\s*\/Page\b/.test(o.dict)) continue;
    const fonts = new Map<string, Map<string, string>>();
    const resources = /\/Resources\s*(\d+) 0 R/.exec(o.dict)?.[1], res = resources ? objects.get(+resources)!.dict : o.dict;
    const fontDict = /\/Font\s*<<([\s\S]*?)>>/.exec(res)?.[1] ?? '';
    for (const f of fontDict.matchAll(/\/(\w+)\s+(\d+) 0 R/g)) {
      const font = objects.get(+f[2])!.dict, uni = /\/ToUnicode\s+(\d+) 0 R/.exec(font)?.[1];
      fonts.set(f[1], uni ? (glyphs.get(uni) ?? glyphs.set(uni, cmap(+uni)).get(uni)!) : new Map());
    }
    const contents = [...(/\/Contents\s*(\[[^\]]*\]|\d+ 0 R)/.exec(o.dict)?.[1] ?? '').matchAll(/(\d+) 0 R/g)].map(r => objects.get(+r[1])?.stream?.toString('latin1') ?? '').join('\n');
    let font = new Map<string, string>(), text = '';
    for (const op of contents.matchAll(/\/(\w+)\s+[\d.]+\s+Tf|<([0-9A-Fa-f]*)>|\(((?:[^()\\]|\\.)*)\)|\b(T\*|Td|TD|Tm|ET)\b/g)) {
      if (op[1]) font = fonts.get(op[1]) ?? new Map();
      else if (op[2] !== undefined) { const width = [...font.keys()][0]?.length ?? 4; for (let k = 0; k < op[2].length; k += width) text += font.get(op[2].slice(k, k + width).toUpperCase()) ?? ''; }
      else if (op[3] !== undefined) text += op[3];
      else if (op[4]) text += op[4] === 'Tm' || op[4] === 'Td' || op[4] === 'TD' || op[4] === 'T*' ? ' ' : '\n';
    }
    out.push(text.replace(/ +/g, ' '));
  }
  return out;
}

test('a quote prints as a document: margins, a head and foot on every page, a place to sign, no row cut between two pages', async ({ page }) => {
  // A hotel's four kitchens fitted out: what the price book sells and what a fit-out adds, one name long enough to wrap.
  const items: [string, number, number][] = [
    ['Walk-in cooler, 10 by 14 ft', 1, 3_980_000], ['Remote condenser and install', 1, 870_000], ['Combi oven, 10-pan', 2, 1_890_000], ['Hood, 12 ft, with fire suppression', 2, 1_460_000],
    ['Ice machine, 500 lb', 2, 640_000], ['Reach-in freezer, two-door', 3, 520_000], ['Reach-in refrigerator, two-door', 4, 480_000], ['Six-burner range with standard oven', 1, 690_000],
    ['Gas fryer, 50 lb, with built-in oil filtration and a basket lift that raises both baskets when the timer ends', 2, 1_180_000], ['Charbroiler, 36 in.', 1, 410_000], ['Flat-top griddle, 48 in.', 1, 520_000], ['Salamander broiler', 1, 330_000],
    ['Steam table, five wells', 2, 280_000], ['Prep table, stainless, 72 in.', 6, 95_000], ['Three-compartment sink, 90 in.', 2, 210_000], ['Hand sink, wall-mounted', 8, 42_000],
    ['Door-type dish machine', 1, 1_350_000], ['Dish table, soiled side', 1, 160_000], ['Dish table, clean side', 1, 140_000], ['Wire shelving, four shelves, 48 in.', 12, 38_000],
    ['Dunnage rack', 6, 18_000], ['Sheet pan rack, 20 pans', 6, 32_000], ['Heated holding cabinet', 2, 390_000], ['Proofer cabinet', 1, 340_000],
    ['Spiral mixer, 60 qt', 1, 760_000], ['Food slicer, 13 in.', 1, 290_000], ['Undercounter refrigerator, 48 in.', 3, 260_000], ['Ice bin, 700 lb', 1, 180_000],
    ['Water filter system for ice and steam', 3, 65_000], ['Grease trap, 50 gpm', 1, 240_000], ['Gas connector kit with quick disconnect', 8, 22_000], ['Floor drain grate', 10, 9_500],
    ['Wall cladding, stainless, per panel', 24, 14_000], ['Freight and delivery, four floors', 1, 480_000], ['Installation and startup', 1, 1_200_000], ['Service plan, Gold (a year)', 1, 240_000],
  ];
  const lines = items.map(([name, quantity, unit_price], i) => ({ name, quantity, unit_price, discount_percent: i % 4 ? 0 : 5 }));
  const sum = lines.reduce((n, l) => n + Math.round(l.quantity * l.unit_price * (100 - l.discount_percent) / 100), 0);
  // The company's sales tax, Denver's, on all of it.
  const { q } = await quoted(page.request, 'Kitchen fit-out, four floors', lines);
  expect((await page.request.get(`/api/records/quote/${q.id}?fields=tax`).then(r => r.json())).tax).toBe(Math.round(sum * 0.0881));
  await page.goto(`/api/quotes/${q.id}/page`);
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Kitchen fit-out, four floors');
  await fits(page);
  await shot(page, '33-quote');
  if (phone()) return; // a printed sheet is the same at any width
  await page.emulateMedia({ media: 'print' });
  await expect(page.getByRole('button', { name: 'Print or save as PDF' })).toBeHidden();
  const margins = await page.evaluate(() => {
    for (const sheet of document.styleSheets) for (const rule of sheet.cssRules) if (rule instanceof CSSPageRule && !rule.selectorText) return [rule.style.marginTop, rule.style.marginRight, rule.style.marginBottom, rule.style.marginLeft];
    return [];
  });
  expect(margins.map(m => parseFloat(m))).toEqual([22, 18, 20, 18]);
  const pdf = await page.pdf({ format: 'Letter', printBackground: true, preferCSSPageSize: true });
  if (process.env['SHOTS']) writeFileSync(`${process.env['SHOTS']}/33-quote-print.pdf`, pdf);
  const raw = pdf.toString('latin1');
  expect(raw.match(/\/MediaBox\s*\[\s*0 0 612 792\s*\]/g)?.length).toBeGreaterThanOrEqual(2);
  const pages = pagesOf(pdf);
  expect(pages.length).toBeGreaterThanOrEqual(2);
  expect(pages.length).toBeLessThanOrEqual(4);
  // Glyphs are drawn one by one, so words are compared without their spaces.
  const bare = (x: string) => x.replace(/\s+/g, '');
  const words = pages.map(bare);
  // Every page says which quote it is and which page of how many; every row is whole on one page.
  words.forEach((w, i) => {
    expect(w).toContain(bare(`Page ${i + 1} of ${pages.length}`));
    expect(w).toContain(bare(q.number));
  });
  for (const [i, l] of lines.entries()) {
    const on = words.map((w, n) => (w.includes(bare(l.name)) ? n : -1)).filter(n => n >= 0);
    const total = `$${(Math.round(l.quantity * l.unit_price * (100 - l.discount_percent) / 100) / 100).toLocaleString('en-US')}`;
    expect(on, `${l.name} is on one page`).toHaveLength(1);
    expect(words[on[0]], `${l.name}'s amount is on its page`).toContain(bare(`${l.quantity}$${(l.unit_price / 100).toLocaleString('en-US')}`) );
    expect(words[on[0]]).toContain(total);
  }
  expect(words.at(-1)).toContain('Signature');
  expect(words.at(-1)).toContain('Total');
  // Tax says its rate.
  expect(words.at(-1)).toContain(bare('Tax at 8.81%'));
  // Ink only: nothing printed in the screen's colour.
  const coloured = await page.evaluate(() => [...document.querySelectorAll<HTMLElement>('.doc *')].filter(el => el.offsetParent && /rgb\((?!0, 0, 0\))/.test(getComputedStyle(el).color)).map(el => el.className || el.tagName).slice(0, 5));
  expect(coloured).toEqual([]);
  await page.emulateMedia({ media: 'screen' });
});

test('the company signs its quotes with what Setup holds: its mark, its address, how to reach it', async ({ page }) => {
  await page.goto('/setup/company');
  const docs = page.getByRole('region', { name: 'On documents' });
  await expect(docs.getByRole('textbox', { name: 'Address' })).toHaveValue(/1840 Wazee Street/);
  await expect(docs.getByRole('textbox', { name: 'Registration or tax number' })).toHaveValue('EIN 00-1234567');
  await shot(page, '33-setup-documents');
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

test('a stage’s guidance hangs under the step it belongs to, more of it behind its (i)', async ({ page }) => {
  const deal = await first(page.request, 'opportunity', 'Walk-in cooler replacement');
  await visit(page, 'opportunity', deal.id);
  const guide = page.locator(phone() ? '.hng-m .guide' : '.hng .guide');
  await expect(guide).toContainText('Send the quote, then call within two days.');
  await expect(guide).not.toContainText('manager');
  // The rest of it unfolds under its line inside the head, pushing what is below down: never a layer over the page.
  const below = await page.locator(phone() ? 'nav.rtabs' : 'crm-composer').first().boundingBox();
  await guide.getByRole('button', { name: /A discount over 10%/ }).click();
  const more = page.locator(phone() ? '.hng-m .guide-more' : '.hng .guide-more');
  await expect(more).toContainText('needs a manager');
  await expect(more).toBeInViewport({ ratio: 1 });
  await expect(page.getByRole('tooltip')).toHaveCount(0);
  const [line, unfolded, after] = [await guide.boundingBox(), await more.boundingBox(), await page.locator(phone() ? 'nav.rtabs' : 'crm-composer').first().boundingBox()];
  expect(unfolded!.y).toBeGreaterThanOrEqual(line!.y + line!.height - 1);
  expect(after!.y).toBeGreaterThan(below!.y);
  await shot(page, '04-opportunity-guidance', false, true);
  // Under the step it belongs to: on a computer it stands below the step it is in.
  if (!phone()) {
    const [step, box] = [await page.locator('.ps.now').boundingBox(), await page.locator('.hng').boundingBox()];
    expect(box!.y).toBeGreaterThan(step!.y + step!.height);
    expect(Math.abs(box!.x + box!.width / 2 - (step!.x + step!.width / 2))).toBeLessThan(box!.width / 2);
  }
});

test('an account’s family is drawn as its tree, each a press away, with its open pipeline; its domains are changed where it stands', async ({ page }) => {
  const group = await first(page.request, 'account', 'Brightwater Hotel Group');
  await visit(page, 'account', group.id);
  await details(page);
  const family = page.getByRole('region', { name: 'Family' });
  await expect(family.locator('.fam-n')).toHaveText(['Brightwater Hotel Group', 'Brightwater Airport Inn', 'Brightwater Harbor Street']);
  await expect(family.locator('[aria-current=page]')).toHaveText('Brightwater Hotel Group');
  // The family's open pipeline is all the group's own: the head says it, and the family card does not say it again.
  await expect(family.locator('.rel-sum')).toHaveCount(0);
  // The domains: one there, one added and taken away again.
  const domains = page.getByRole('group', { name: 'Domains' });
  await expect(domains).toContainText('brightwaterhotelgroup.example');
  await domains.getByRole('button', { name: 'Domain', exact: true }).click();
  await domains.getByRole('textbox', { name: 'Domain' }).fill('https://www.brightwater-events.example/');
  await domains.getByRole('textbox', { name: 'Domain' }).press('Enter');
  await expect(domains).toContainText('brightwater-events.example');
  // The chip stands at once; the save lands when the server answers, however slow it is.
  await expect.poll(async () => (await page.request.get(`/api/accounts/${group.id}/summary`).then(r => r.json())).domains).toEqual(['brightwater-events.example', 'brightwaterhotelgroup.example']);
  await domains.getByRole('textbox', { name: 'Domain' }).press('Escape');
  if (phone()) await page.getByRole('region', { name: 'Family' }).scrollIntoViewIfNeeded();
  await shot(page, '13-account-family');
  await domains.getByRole('button', { name: 'Remove the domain brightwater-events.example' }).click();
  await expect(domains).not.toContainText('brightwater-events.example');
  await expect.poll(async () => (await page.request.get(`/api/accounts/${group.id}/summary`).then(r => r.json())).domains).toEqual(['brightwaterhotelgroup.example']);
  // One press to a hotel: its tree is the same, it is the one marked, and Dana decides there too.
  await family.getByRole('link', { name: 'Brightwater Harbor Street' }).click();
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Brightwater Harbor Street');
  await details(page);
  await expect(page.getByRole('region', { name: 'Family' }).locator('[aria-current=page]')).toHaveText('Brightwater Harbor Street');
  // A hotel with nothing open of its own: the family's pipeline is news here.
  await expect(page.getByRole('region', { name: 'Family' })).toContainText(/\$48,500\s*open/);
  await expect(page.getByRole('region', { name: 'People from other accounts' })).toContainText(/Dana Reyes\s*Decides/);
  await shot(page, '13-account-family-child');
  await page.getByRole('region', { name: 'People from other accounts' }).getByRole('link', { name: /Dana Reyes/ }).click();
  await details(page);
  await expect(page.getByRole('region', { name: 'Other accounts' })).toContainText('Brightwater Harbor Street');
  await fits(page);
});

test('the company’s year is drawn as its twelve months, its start picked there, and Home’s quarter follows it', async ({ page }) => {
  await page.goto('/setup/company');
  const year = page.getByRole('radiogroup', { name: 'The month the year starts in' });
  await expect(year.getByRole('radio', { name: 'January' })).toHaveAttribute('aria-checked', 'true');
  await year.getByRole('radio', { name: 'February' }).click();
  await expect(year.locator('.fy-q')).toHaveText(['', 'Q1', '', '', 'Q2', '', '', 'Q3', '', '', 'Q4', '']);
  await expect(page.locator('.co').filter({ has: year })).toContainText('Feb – Jan');
  await shot(page, '08e-company-year');
  await page.getByRole('button', { name: 'Save', exact: true }).click();
  await expect(page.getByRole('button', { name: 'Save', exact: true })).toBeHidden();
  try {
    await page.goto('/');
    // The months the quarter runs, as the company's February year counts them.
    const clock = new Date(now()), m = clock.getMonth(), start = m - ((m + 12 - 1) % 3);
    const want = [0, 1, 2].map(i => new Date(clock.getFullYear(), start + i, 1).toLocaleString('en-US', { month: 'short' }));
    await expect(page.locator('#h-won').locator('xpath=ancestor::section[1]').locator('svg text').filter({ hasText: /^[A-Z][a-z]{2}$/ })).toHaveText(want);
  } finally {
    await page.goto('/setup/company');
    await page.getByRole('radiogroup', { name: 'The month the year starts in' }).getByRole('radio', { name: 'January' }).click();
    await page.getByRole('button', { name: 'Save', exact: true }).click();
    await expect(page.getByRole('button', { name: 'Save', exact: true })).toBeHidden();
  }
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

test('a stage says how many quiet days stall a deal there, and the board follows it', async ({ page }) => {
  test.skip(phone(), 'Setup’s pipelines are drawn once; the board’s mark is checked at both widths elsewhere.');
  await page.goto('/setup/pipelines');
  const proposal = page.getByRole('button', { name: 'More for Proposal' }).first();
  await proposal.click();
  await page.getByRole('menuitem', { name: 'Stalls after 14 days quiet' }).click();
  await page.getByRole('spinbutton', { name: 'Days quiet before a deal here stalls' }).fill('3');
  await shot(page, '08d-pipelines-stall', false);
  await page.keyboard.press('Escape');
  await page.getByRole('button', { name: 'Save', exact: true }).click();
  await expect(page.getByRole('button', { name: 'Save', exact: true })).toBeHidden();
  try {
    // Every card at Proposal follows the stage's three days, by the CRM's clock, whatever earlier tests touched: quiet
    // longer, it is stalled; touched since, it is not. A close date gone by says its trouble in red instead.
    const at = (await page.request.get('/api/setup/pipelines/opportunity').then(r => r.json()))[0].stages.find((st: { name: string }) => st.name === 'Proposal').id;
    const deals: { name: string; last_activity_at: string; close_date: string }[] = (await page.request.get(`/api/records/opportunity?scope=all&limit=200&fields=name,last_activity_at,close_date&filter=${encodeURIComponent(JSON.stringify([{ field: 'stage_id', op: '=', value: at }]))}`).then(r => r.json())).records;
    const by = new Map(deals.map(d => [d.name, d]));
    // Days as the company counts them, midnight to midnight where it is (this machine's zone, as the browser's).
    const midnight = (d: Date) => new Date(d.getFullYear(), d.getMonth(), d.getDate()).getTime();
    const clock = new Date(now()), today = new Date(midnight(clock) - clock.getTimezoneOffset() * 60_000).toISOString().slice(0, 10);
    const stalled = (d: { last_activity_at: string; close_date: string }) => Math.round((midnight(clock) - midnight(new Date(d.last_activity_at))) / 86_400_000) > 3 && d.close_date >= today;
    await page.goto('/o/opportunity?as=board&scope=all');
    const column = page.getByRole('region', { name: 'Proposal', exact: true });
    await expect(column.locator('.kc3').first()).toBeVisible();
    const cards = await column.locator('.kc3').evaluateAll(all => all.map(c => ({ name: c.querySelector('a.n')!.textContent!.trim(), stale: !!c.querySelector('.age.stale') })));
    const judged = cards.filter(c => by.has(c.name));
    expect(judged.some(c => stalled(by.get(c.name)!))).toBe(true);
    for (const c of judged) expect(c.stale, c.name).toBe(stalled(by.get(c.name)!));
  } finally {
    const pipes = await page.request.get('/api/setup/pipelines/opportunity').then(r => r.json());
    for (const s of pipes[0].stages) delete s.stall_days;
    await page.request.put('/api/setup/pipelines', { data: { ...pipes[0], stages: pipes[0].stages.map((s: any) => ({ ...s, stall_days: null })) } });
  }
});
