import { expect, Locator, Page, test } from '@playwright/test';
import { frozen, clear, phone, shot, unique } from './kit';

// The browser reads the time from the CRM’s clock: one now on every screen.
frozen();

// The board: a card dragged, a drag a stage refuses, a card moved by keys, and on a phone by
// its sheet.

const card = (page: Page, name: string) => page.locator('.kc3', { has: page.getByRole('link', { name, exact: true }) });
const column = (page: Page, stage: string) => page.getByRole('region', { name: stage, exact: true });

const head = (page: Page, stage: string) => column(page, stage).locator('.bcol-n');

const stages = ['Prospecting', 'Qualification', 'Proposal', 'Negotiation'];

/**
 * A deal of the test's own, with a next step, in the first stage, and the stage after it: the
 * company's deals keep the way they came, so a funnel of how far deals got never counts a test's move.
 */
const own: number[] = [];
const reached = async (page: Page) =>
  (await page.request.get(`/api/reports/run?definition=${encodeURIComponent(JSON.stringify({ object: 'opportunity', rows: [{ field: 'stage_id' }], chart: 'funnel' }))}`).then(r => r.json())).rows.map((r: { count: number }) => r.count);
async function movable(page: Page) {
  const name = unique('Ice bin swap');
  const made = await page.request.post('/api/records/opportunity', { data: { values: { name, stage_id: 1, amount: 420000, close_date: new Date(Date.now() + 86_400_000).toISOString().slice(0, 10), next_step: 'Measure the alcove' } } }).then(r => r.json());
  own.push(made.id);
  await page.reload();
  await expect(column(page, stages[0]).getByRole('link', { name, exact: true })).toBeAttached();
  return { name, from: stages[0], to: stages[1] };
}
test.afterEach(async ({ request }) => {
  for (const id of own.splice(0)) await request.delete(`/api/records/opportunity/${id}`);
});

async function board(page: Page) {
  await page.goto('/o/opportunity?as=board');
  await page.getByRole('link', { name: 'Mine', exact: true }).click();
  await expect(page.getByRole('link', { name: 'Mine', exact: true })).toHaveAttribute('aria-current', 'true');
  await page.waitForLoadState('networkidle');
  await expect(page.locator('.kc3').first()).toBeVisible();
}

/** A card held over a stage's column, or over a strip. */
async function drag(page: Page, name: string, stage: string | Locator) {
  const from = await card(page, name).boundingBox();
  await page.mouse.move(from!.x + 20, from!.y + from!.height - 12);
  await page.mouse.down();
  const to = await (typeof stage === 'string' ? column(page, stage) : stage).boundingBox();
  // Held over the column's cards, clear of the heads that count it.
  const y = Math.min(to!.y + 300, to!.y + to!.height - 16);
  await page.mouse.move(to!.x + to!.width / 2, y - 20, { steps: 8 });
  await page.mouse.move(to!.x + to!.width / 2, y, { steps: 4 });
}

test('a card dragged to the next stage moves, and stays moved', async ({ page }) => {
  test.skip(phone(), 'A phone moves a card by its sheet');
  await board(page);
  const before = await reached(page);
  const { name, from, to } = await movable(page);
  const count = async (stage: string) => parseInt(await head(page, stage).locator('.meta').innerText(), 10);
  const [left, joined] = [await count(from), await count(to)];
  await drag(page, name, to);
  await expect(page.locator('.kc3.drag')).toBeVisible();
  await expect(page.locator('.slot')).toBeVisible();
  // A head counts the cards its column would hold: one fewer where the card was lifted from, one more under it.
  expect(await count(from)).toBe(left - 1);
  expect(await count(to)).toBe(joined + 1);
  expect(await column(page, from).locator('.kc3').count()).toBe(Math.min(left - 1, 20));
  await shot(page, '03-board-drag', false, true);
  await page.mouse.up();
  await expect(column(page, to).getByRole('link', { name, exact: true })).toBeVisible();
  await page.reload();
  const moved = column(page, to).getByRole('link', { name, exact: true });
  await expect(moved).toBeVisible();
  // Gone again, it leaves no trace in how far the company's deals got.
  await page.request.delete(`/api/records/opportunity/${own.pop()}`);
  expect(await reached(page)).toEqual(before);
});

test('a drag a stage refuses rests as a ghost with what it needs, and goes back', async ({ page }) => {
  test.skip(phone(), 'A phone moves a card by its sheet');
  await board(page);
  const lacking = column(page, 'Prospecting').locator('.kc3', { has: page.locator('.nonext') }).first();
  const name = await lacking.locator('a.n').innerText();
  const heads = async () => [await head(page, 'Prospecting').innerText(), await head(page, 'Negotiation').innerText()];
  const before = await heads();
  await drag(page, name, 'Negotiation');
  await page.mouse.up();
  const need = page.getByRole('alertdialog', { name: /needs/ });
  await expect(need).toContainText('can’t start without a next step');
  await expect(column(page, 'Negotiation').locator('.landed').getByRole('link', { name, exact: true })).toBeVisible();
  // The move was refused, so nothing moved: both heads count and sum as they did, the card is still where it was, and each head counts the cards under it (the ghost is no card).
  expect(await heads()).toEqual(before);
  await expect(column(page, 'Prospecting').getByRole('link', { name, exact: true })).toBeVisible();
  for (const stage of ['Prospecting', 'Negotiation']) expect(await column(page, stage).locator('.kc3:not(.landed .kc3)').count()).toBe(parseInt(await head(page, stage).locator('.meta').innerText(), 10));
  await shot(page, '03-board-needs');
  await need.getByRole('button', { name: 'Put it back' }).click();
  await expect(column(page, 'Negotiation').getByRole('link', { name, exact: true })).toHaveCount(0);
  await expect(column(page, 'Prospecting').getByRole('link', { name, exact: true })).toBeVisible();
  expect(await heads()).toEqual(before);
});

/**
 * A pipeline of the test's own with this many open stages, then Won and Lost, a deal of the
 * test's own at each open stage, shown on the board. Its end shows Sales again and takes it away.
 */
const steps = ['Enquiry', 'Site visit', 'Drawings', 'Quote', 'Order', 'Install', 'Snagging', 'Handover', 'Sign-off'];
async function shaped(page: Page, open: number) {
  const name = unique('Fit-outs');
  const put = (more: object) => page.request.put('/api/setup/pipelines', { data: { object: 'opportunity', name, stages: [...steps.slice(0, open).map((st, i) => ({ name: st, category: 'open', probability: 10 + i * 10, forecast_category: 'pipeline' })), { name: 'Won', category: 'won', probability: 100, forecast_category: 'closed' }, { name: 'Lost', category: 'lost', probability: 0, forecast_category: 'omitted' }], ...more } });
  expect((await put({})).ok()).toBe(true);
  const made = (await (await page.request.get('/api/setup/pipelines/opportunity')).json()).find((p: { name: string }) => p.name === name);
  const deals: { id: number; name: string }[] = [];
  for (const [i, st] of made.stages.slice(0, open).entries()) {
    const deal = unique(['Bar back refit', 'Walk-in cooler', 'Hood and fan', 'Dish line', 'Pizza oven', 'Ice machine', 'Prep tables', 'Fryer bank', 'Cold room'][i]);
    deals.push({ id: (await (await page.request.post('/api/records/opportunity', { data: { values: { name: deal, stage_id: st.id, amount: 1200000 + i * 310000, close_date: new Date(Date.now() + (20 + i) * 86_400_000).toISOString().slice(0, 10), next_step: 'Send the drawings' } } })).json()).id, name: deal });
  }
  await board(page);
  await page.getByRole('button', { name: 'Pipeline: Sales' }).click();
  await page.getByRole('menuitem', { name }).click();
  await expect(page.getByRole('button', { name: `Pipeline: ${name}` })).toBeVisible();
  await expect(card(page, deals[0].name)).toBeAttached();
  return {
    deals,
    async done() {
      await page.getByRole('button', { name: `Pipeline: ${name}` }).click();
      await page.getByRole('menuitem', { name: 'Sales' }).click();
      for (const d of deals) await page.request.delete(`/api/records/opportunity/${d.id}`);
      await put({ id: made.id, is_active: false, stages: made.stages });
    },
  };
}

/** The page never scrolls sideways; every column is a card's width or more, or a strip; and nothing on a column's head or a card is cut. */
async function readable(page: Page) {
  await expect(async () => {
    const wrong = await page.evaluate(() => {
      const out: string[] = [];
      if (document.documentElement.scrollWidth > document.documentElement.clientWidth) out.push('the page scrolls sideways');
      for (const c of document.querySelectorAll<HTMLElement>('.brd > .bcol')) {
        const w = c.getBoundingClientRect().width;
        if (c.matches('.strip') ? Math.round(w) !== 56 : w < 199.5) out.push(`${c.getAttribute('aria-label')} is ${Math.round(w)} wide`);
      }
      for (const el of document.querySelectorAll<HTMLElement>('.brd :is(.bcol-h, .kc3 .n, .kc3 .nx, .kc3 .ft)')) if (el.scrollWidth > el.clientWidth + 1) out.push(`cut: ${el.textContent!.trim().slice(0, 30)}`);
      return out;
    });
    expect(wrong).toEqual([]);
  }).toPass({ timeout: 5_000 });
}
const room = (page: Page) => page.locator('.brd').evaluate(b => ({ scrolls: b.scrollWidth > b.clientWidth + 1, left: b.scrollLeft, end: b.scrollWidth - b.clientWidth, box: b.getBoundingClientRect().toJSON(), pad: parseFloat(getComputedStyle(b).paddingInlineStart) }));
/** A column whole inside what the board shows of itself. */
async function inView(page: Page, col: Locator) {
  await expect(async () => {
    const [{ box, pad }, at] = [await room(page), (await col.boundingBox())!];
    expect(at.x).toBeGreaterThanOrEqual(box.x + pad - 1);
    expect(at.x + at.width).toBeLessThanOrEqual(box.x + box.width - pad + 1);
  }).toPass({ timeout: 5_000 });
}

test('at 1280, 1440 and 1920 every column reads whole: five open stages fit, with Won a strip as Lost is; nine scroll the board inside itself, and a card held at its end scrolls it there', async ({ page }) => {
  test.skip(phone(), 'A phone shows one column at a time');
  test.setTimeout(120_000);
  const five = await shaped(page, 5);
  try {
    for (const [width, height] of [[1280, 800], [1440, 900], [1920, 1080]]) {
      await page.setViewportSize({ width, height });
      await readable(page);
      expect((await room(page)).scrolls, `the board scrolls at ${width}`).toBe(false);
      await expect(page.getByRole('button', { name: /^Won, \d+\. Open$/ })).toBeVisible();
      await expect(page.getByRole('button', { name: /^Lost, \d+\. Open$/ })).toBeVisible();
    }
    // Dropped on, Won opens into its column, in view, holding the card, and keeps it among its few however the board is read again.
    await page.setViewportSize({ width: 1280, height: 800 });
    const again = page.waitForResponse(r => r.request().method() === 'GET' && /\/api\/records\/opportunity\?.*group=/.test(r.url()));
    await drag(page, five.deals[4].name, page.getByRole('button', { name: /^Won, \d+\. Open$/ }));
    await page.mouse.up();
    const won = column(page, 'Won');
    await inView(page, won);
    await expect(won.getByRole('link', { name: five.deals[4].name, exact: true })).toBeVisible();
    await readable(page);
    await again;
    await expect(won.getByRole('link', { name: five.deals[4].name, exact: true })).toBeVisible();
  } finally {
    await five.done();
  }

  const nine = await shaped(page, 9);
  try {
    for (const [width, height] of [[1280, 800], [1440, 900], [1920, 1080]]) {
      await page.setViewportSize({ width, height });
      await readable(page);
      expect((await room(page)).scrolls, `the board scrolls at ${width}`).toBe(true);
    }
    // Held at the board's end, a card scrolls it to the last stage, and drops there.
    const last = column(page, 'Sign-off');
    const from = await card(page, nine.deals[0].name).boundingBox(), { box } = await room(page);
    await page.mouse.move(from!.x + 20, from!.y + from!.height - 12);
    await page.mouse.down();
    await page.mouse.move(box.x + box.width - 300, from!.y + 40, { steps: 6 });
    await page.mouse.move(box.x + box.width - 16, from!.y + 40, { steps: 6 });
    await expect.poll(async () => { const r = await room(page); return r.end - r.left; }).toBeLessThanOrEqual(1);
    const to = (await last.boundingBox())!;
    await page.mouse.move(to.x + to.width / 2, to.y + 40, { steps: 6 });
    await expect(last).toHaveClass(/over/);
    await page.mouse.up();
    await expect(last.getByRole('link', { name: nine.deals[0].name, exact: true })).toBeVisible();
    await inView(page, last);
  } finally {
    await nine.done();
  }
});

test('on a phone, five open stages are still one column and the edge of the next, with every stage a chip and no strips', async ({ page }) => {
  test.skip(!phone(), 'A computer shows the columns side by side');
  const five = await shaped(page, 5);
  try {
    const strip = page.getByRole('navigation', { name: 'Stage' });
    await expect(strip.getByRole('button')).toHaveCount(7);
    await expect(page.locator('.brd > .strip:visible')).toHaveCount(0);
    // The next column's edge shows at the window's side.
    const next = (await page.locator('.brd > .bcol').nth(1).boundingBox())!;
    expect(next.x).toBeLessThan(page.viewportSize()!.width);
    expect(next.x).toBeGreaterThan(page.viewportSize()!.width / 2);
    await strip.getByRole('button', { name: /^Won/ }).click();
    await expect(page.locator('.brd > .bcol[aria-label="Won"]')).toBeInViewport();
    expect(await page.evaluate(() => document.documentElement.scrollWidth > document.documentElement.clientWidth)).toBe(false);
  } finally {
    await five.done();
  }
});

test('a card dropped on Lost opens it whole and in view with what it needs; put back, Lost is a strip again; its reason given, the card is lost', async ({ page }) => {
  test.skip(phone(), 'A phone moves a card by its sheet');
  test.setTimeout(60_000);
  const strip = page.getByRole('button', { name: /^Closed Lost, \d+\. Open$/ });
  const lost = column(page, 'Closed Lost');
  await board(page);
  const { name } = await movable(page);
  for (const [width, height] of [[1280, 800], [1440, 900]]) {
    await page.setViewportSize({ width, height });
    await drag(page, name, strip);
    await page.mouse.up();
    await expect(lost.locator('.landed').getByRole('link', { name, exact: true })).toBeVisible();
    await inView(page, lost);
    expect((await lost.boundingBox())!.width).toBeGreaterThanOrEqual(199.5);
    const need = lost.getByRole('alertdialog');
    await expect(need).toBeVisible();
    await readable(page);
    await need.getByRole('button', { name: 'Put it back' }).click();
    await expect(strip).toBeVisible();
    await expect(lost).toHaveCount(0);
    await expect(column(page, stages[0]).getByRole('link', { name, exact: true })).toBeVisible();
  }
  // The reason supplied, the deal is lost in the same save, and stands in Lost.
  await drag(page, name, strip);
  await page.mouse.up();
  await lost.getByRole('alertdialog').getByRole('button', { name: 'Add the closed reason' }).click();
  const form = page.getByRole('dialog', { name: 'Edit opportunity' });
  await expect(form.locator('.field')).toHaveCount(2);
  await expect(form.getByRole('combobox', { name: 'Stage' }).locator('option:checked')).toHaveText('Closed Lost');
  await form.getByRole('combobox', { name: 'Closed reason' }).selectOption('Price');
  await form.getByRole('button', { name: 'Save' }).click();
  await expect(form).toBeHidden();
  await expect(lost.locator('.landed')).toHaveCount(0);
  await expect(lost.getByRole('link', { name, exact: true })).toBeVisible();
  const saved = await (await page.request.get(`/api/records/opportunity/${own[0]}?fields=stage_id,closed_reason`)).json();
  expect([saved['stage_id.name'], saved.closed_reason]).toEqual(['Closed Lost', 'Price']);
});

test('what a stage needs, supplied in the form, saves with the move in one go: the card stands where it was dropped', async ({ page }) => {
  test.skip(phone(), 'A phone moves a card by its sheet');
  await board(page);
  const name = unique('Hood swap');
  own.push((await (await page.request.post('/api/records/opportunity', { data: { values: { name, stage_id: 1, amount: 980000, close_date: new Date(Date.now() + 30 * 86_400_000).toISOString().slice(0, 10) } } })).json()).id);
  await page.reload();
  await expect(column(page, 'Prospecting').locator('.kc3', { has: page.getByRole('link', { name, exact: true }) }).locator('.nonext')).toBeVisible();
  await drag(page, name, 'Negotiation');
  await page.mouse.up();
  const need = page.getByRole('alertdialog', { name: /needs/ });
  await expect(need).toContainText('can’t start without a next step');
  await need.getByRole('button', { name: 'Add the next step' }).click();
  // The form asks for the need, and says where the deal goes.
  const form = page.getByRole('dialog', { name: 'Edit opportunity' });
  await expect(form.locator('.field')).toHaveCount(2);
  await expect(form.getByRole('combobox', { name: 'Stage' }).locator('option:checked')).toHaveText('Negotiation');
  await shot(page, '03-board-needs-form');
  const changes: unknown[] = [];
  page.on('request', r => { if (r.method() === 'PATCH' && r.url().endsWith(`/api/records/opportunity/${own[0]}`)) changes.push(r.postDataJSON().values); });
  await form.getByRole('textbox', { name: 'Next step' }).fill('Send the hood drawings');
  await form.getByRole('button', { name: 'Save' }).click();
  await expect(form).toBeHidden();
  await expect(column(page, 'Negotiation').locator('.landed')).toHaveCount(0);
  await expect(column(page, 'Negotiation').getByRole('link', { name, exact: true })).toBeVisible();
  await expect(column(page, 'Prospecting').getByRole('link', { name, exact: true })).toHaveCount(0);
  expect(changes).toEqual([{ next_step: 'Send the hood drawings', stage_id: 5 }]);
  await page.reload();
  await expect(column(page, 'Negotiation').getByRole('link', { name, exact: true })).toBeVisible();
  const saved = await (await page.request.get(`/api/records/opportunity/${own[0]}?fields=stage_id,next_step,probability,forecast_category`)).json();
  expect([saved['stage_id.name'], saved.next_step, saved.probability, saved.forecast_category]).toEqual(['Negotiation', 'Send the hood drawings', 80, 'commit']);
});

test('a card says its deal’s next step while a task of it is open, and draws its amount as every list does', async ({ page }) => {
  await board(page);
  const trailer = card(page, 'Mobile kitchen trailer');
  if (phone()) await page.getByRole('navigation', { name: 'Stage' }).getByRole('button', { name: /Proposal/ }).click();
  await expect(trailer.locator('.nonext')).toHaveCount(0);
  await expect(trailer.locator('.nx')).toContainText('Follow up on the proposal');
  // The amount is a block before its figure, never a rule across the card that would read as progress.
  await expect(trailer.locator('.ft .amb')).toBeVisible();
  expect(await trailer.locator('.ft .amb').evaluate(el => el.getBoundingClientRect().width)).toBeLessThanOrEqual(60);
  // Won is done with: its blocks are grey, never the blue of what is in play.
  const blue = await trailer.locator('.amb').evaluate(el => getComputedStyle(el).backgroundColor);
  for (const won of await page.locator('.bcol.wonc .kc3 .amb').all()) expect(await won.evaluate(el => getComputedStyle(el).backgroundColor)).not.toBe(blue);
});

test('a card moves with ] and [ while its name has focus', async ({ page }) => {
  test.skip(phone(), 'A phone has no keys to press');
  await board(page);
  const { name, from, to } = await movable(page);
  const link = (stage: string) => column(page, stage).getByRole('link', { name, exact: true });
  await link(from).focus();
  await page.keyboard.press(']');
  await expect(link(to)).toBeFocused();
  await page.keyboard.press('[');
  await expect(link(from)).toBeFocused();
});

test('on a phone: one column and the edge of the next, a strip of stages, and Move to in a sheet', async ({ page }) => {
  test.skip(!phone(), 'A computer drags');
  await board(page);
  await shot(page, '03-board');
  const strip = page.getByRole('navigation', { name: 'Stage' });
  const { name, from, to } = await movable(page);
  await strip.getByRole('button', { name: new RegExp(from) }).click();
  await column(page, from).locator('.kc3', { has: page.getByRole('link', { name, exact: true }) }).getByRole('button', { name: `Move ${name}` }).click();
  await expect(page.getByRole('menuitem', { name: to })).toBeVisible();
  await shot(page, '03-board-move');
  await page.getByRole('menuitem', { name: to }).click();
  await expect(column(page, to).getByRole('link', { name, exact: true })).toBeAttached();
  const wide = await page.evaluate(() => document.documentElement.scrollWidth > document.documentElement.clientWidth);
  expect(wide).toBe(false);
  // Put back, so the demo's board is as it was for the pictures after this one.
  const moved = (await (await page.request.get(`/api/records/opportunity?scope=all&q=${encodeURIComponent(name)}&fields=name&limit=5`)).json()).records.find((r: { name: string }) => r.name === name);
  expect((await (await page.request.post(`/api/records/opportunity/${moved.id}/move`, { data: { stage: from } })).json()).moved).toBe(true);
});

test('on a phone a sheet follows the finger down, and goes', async ({ page }) => {
  test.skip(!phone(), 'A sheet is a phone’s');
  await board(page);
  await page.locator('.kc3 .kmove').first().click();
  const sheet = page.locator('.cpop:popover-open');
  await expect(sheet).toBeVisible();
  await page.waitForTimeout(400);
  const box = (await sheet.boundingBox())!;
  await page.mouse.move(box.x + box.width / 2, box.y + 8);
  await page.mouse.down();
  await page.mouse.move(box.x + box.width / 2, box.y + 60, { steps: 4 });
  expect((await sheet.boundingBox())!.y).toBeGreaterThan(box.y + 30);
  await page.mouse.move(box.x + box.width / 2, box.y + 260, { steps: 6 });
  await page.mouse.up();
  await expect(sheet).toBeHidden();
});

test('a stage moved on the board brings its probability and forecast, on the list and the record', async ({ page }) => {
  test.skip(phone(), 'A phone moves a card by its sheet');
  const name = 'Fryer bank refresh';
  const made = await page.request.post('/api/records/opportunity', { data: { values: { name, stage_id: 4, probability: 60, forecast_category: 'best_case', amount: 1980000, close_date: new Date(Date.now() + 86_400_000).toISOString().slice(0, 10), next_step: 'Send the drawings' } } }).then(r => r.json());
  const cells = async (want: string[]) => {
    await page.goto(`/o/opportunity?scope=all&f=[]&q=${encodeURIComponent(name)}&cols=name,stage_id,probability,forecast_category`);
    const row = page.locator('.dt tbody tr', { hasText: name });
    for (const w of want) await expect(row).toContainText(w);
  };
  try {
    await board(page);
    await drag(page, name, 'Negotiation');
    await page.mouse.up();
    await expect(column(page, 'Negotiation').getByRole('link', { name, exact: true })).toBeVisible();
    await cells(['Negotiation', '80%', 'Commit']);
    await page.goto(`/o/opportunity/${made.id}`);
    await page.reload();
    await expect(page.getByRole('main')).toContainText('80%');

    const now = await page.request.get(`/api/records/opportunity/${made.id}?fields=stage_id`).then(r => r.json());
    expect((await page.request.patch(`/api/records/opportunity/${made.id}`, { data: { values: { stage_id: 7, closed_reason: 'Price' }, was: { stage_id: now.stage_id } } })).status()).toBe(200);
    await cells(['Closed Lost', '0%', 'Omitted']);
    await page.goto(`/o/opportunity/${made.id}`);
    await expect(page.getByRole('main')).not.toContainText('80%');
  } finally {
    await page.request.delete(`/api/records/opportunity/${made.id}`);
  }
});

test('each stage has its own mark: a dash for each open stage, filled as far as it has come', async ({ page }) => {
  test.skip(phone(), 'the strip of stage chips carries the same marks');
  await board(page);
  const marks = await page.locator('.bcol:not(.wonc):not(.strip) .bcol-h app-stage').evaluateAll(all => all.map(m => [m.querySelectorAll('i').length, m.querySelectorAll('i.on').length]));
  expect(marks.map(([of]) => of)).toEqual(marks.map(() => stages.length));
  expect(marks.map(([, on]) => on)).toEqual(stages.map((_, i) => i + 1));
});

test('at a phone’s width a card’s move control is always there, never waiting for a hover', async ({ page }) => {
  test.skip(!phone(), 'a phone has no hover');
  await board(page);
  await expect(page.locator('.kc3 .kmove').first()).toBeVisible();
  expect(await page.locator('.kc3 .kmove').first().evaluate(el => getComputedStyle(el).opacity)).toBe('1');
});

test('with more than one pipeline the board offers which to show, before the filters, and remembers it', async ({ page }) => {
  await board(page);
  // One pipeline: nothing to choose.
  await expect(page.getByRole('button', { name: /^Pipeline:/ })).toHaveCount(0);
  const name = unique('Equipment');
  const put = (more: object) => page.request.put('/api/setup/pipelines', { data: { object: 'opportunity', name, stages: [{ name: 'Enquiry', category: 'open', probability: 10, forecast_category: 'pipeline' }, { name: 'Won', category: 'won', probability: 100, forecast_category: 'closed' }, { name: 'Lost', category: 'lost', probability: 0, forecast_category: 'omitted' }], ...more } });
  expect((await put({})).ok()).toBe(true);
  const made = (await (await page.request.get('/api/setup/pipelines/opportunity')).json()).find((p: { name: string }) => p.name === name);
  const deal = await (await page.request.post('/api/records/opportunity', { data: { values: { name: unique('Tent hire'), close_date: '2027-06-30', stage_id: made.stages[0].id } } })).json();
  const shows = (stage: string) => (phone() ? expect(page.locator('.brd').first()).toContainText(stage) : expect(column(page, stage)).toBeVisible());
  const hides = (stage: string) => (phone() ? expect(page.locator('.brd').first()).not.toContainText(stage) : expect(column(page, stage)).toHaveCount(0));
  try {
    await board(page);
    const picker = page.getByRole('button', { name: 'Pipeline: Sales' });
    await expect(picker).toBeVisible();
    // It stands before the filters.
    expect(await picker.evaluate(b => !!(b.compareDocumentPosition(document.querySelector('.fchips > .fglyph')!) & Node.DOCUMENT_POSITION_FOLLOWING))).toBe(true);
    await shows('Prospecting');
    // On a phone the Pipeline and Filters chips stand whole, never under New.
    if (phone()) {
      const [chips, add] = [await page.locator('.fchips').boundingBox(), await page.locator('.filterbar').getByRole('button', { name: /New/ }).first().boundingBox()];
      expect(chips!.y >= add!.y + add!.height - 1 || chips!.x + chips!.width <= add!.x + 1).toBe(true);
    }
    await picker.click();
    await clear(page, picker);
    await shot(page, '03-board-pipelines', false);
    await page.getByRole('menuitem', { name }).click();
    await shows('Enquiry');
    await hides('Prospecting');
    await page.reload();
    await expect(page.getByRole('button', { name: `Pipeline: ${name}` })).toBeVisible();
    await shows('Enquiry');
    await page.getByRole('button', { name: `Pipeline: ${name}` }).click();
    await page.getByRole('menuitem', { name: 'Sales' }).click();
    await shows('Prospecting');
  } finally {
    await page.request.delete(`/api/records/opportunity/${deal.id}`);
    await put({ id: made.id, is_active: false, stages: made.stages });
  }
});
