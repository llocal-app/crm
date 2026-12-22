import { BrowserContext, expect, Page, test } from '@playwright/test';
import { frozen, hold, phone, shot, unique } from './kit';

frozen();

// Reports: one built from nothing by pointing at fields, its chart chosen by its shape and
// changed by a press, saved and found again, a bar opened onto its records, its rows
// exported; each kind of chart; and every state a report can be in.

const people = ['Maya Okafor', 'Tom Lindqvist', 'Sam Idowu', 'Luis Ortega', 'Priya Shah'];
const as = (context: BrowserContext, name: string) =>
  context.addCookies([{ name: 'llocal_dev_as', value: String(people.indexOf(name)), url: test.info().project.use.baseURL! }]);

/** A ready-made report's id, by its own name. */
async function ready(page: Page, template: string): Promise<number> {
  const list = await (await page.request.get('/api/reports')).json();
  return list.reports.find((r: { template?: string }) => r.template === template).id;
}

/** A field put into a well through its plus: what a finger does, and a pointer can. */
async function put(page: Page, well: string, field: string) {
  await page.getByRole('button', { name: `Add to ${well}` }).click();
  await page.getByPlaceholder('Find a field').first().fill(field);
  await page.getByRole('option', { name: field, exact: true }).click();
}

const drawn = (page: Page) => page.locator('.rp-chart app-chart');

test('the reports there are, in their folders, each a picture of itself, found by name', async ({ page }) => {
  const release = await hold(page, /\/api\/reports$/);
  await page.goto('/reports');
  await expect(page.locator('.rs-card .mini.bone').first()).toBeVisible();
  await shot(page, '19-reports-loading');
  await release();
  await expect(page.getByRole('region', { name: 'Sales' }).locator('.rs-card')).toHaveCount(8);
  await expect(page.getByRole('region', { name: 'Service' }).locator('.rs-card')).toHaveCount(7);
  // What a card reads is said whole: two lines on a phone before anything is cut.
  const what = page.locator('.rs-card', { hasText: 'Time in each stage' }).locator('.meta');
  expect(await what.evaluate(e => e.scrollHeight <= e.clientHeight + 1 && e.scrollWidth <= e.clientWidth + 1)).toBe(true);
  await shot(page, '19-reports');
  await page.getByPlaceholder('Find a report').fill('pipeline');
  await expect(page.locator('.rs-card')).toHaveCount(1);
  await page.getByPlaceholder('Find a report').fill('no such thing');
  await expect(page.getByText('No report is called “no such thing”.')).toBeVisible();
  // Someone in Sales is offered no report of cases, which they may not read.
  await as(page.context(), 'Sam Idowu');
  await page.goto('/reports');
  await expect(page.getByRole('region', { name: 'Sales' }).locator('.rs-card')).toHaveCount(8);
  await expect(page.getByRole('region', { name: 'Service' })).toHaveCount(0);
});

test('a report is built from nothing by pointing, its chart changed, saved, reopened, drilled into, exported and deleted', async ({ page }) => {
  const name = unique('Deals by stage ');
  await page.goto('/reports/new');
  await expect(page.getByRole('heading', { name: 'What is it about?' })).toBeVisible();
  await shot(page, '19-report-new');
  await page.getByRole('button', { name: 'Opportunities' }).click();
  // With nothing asked yet it is a table of the records themselves.
  await expect(page.getByRole('radio', { name: 'A table' })).toHaveAttribute('aria-checked', 'true');
  await expect(page.locator('.rp-recs tbody tr').first()).toBeVisible();

  if (phone()) {
    await expect(page.locator('.rp-build')).toBeVisible();
    await put(page, 'Rows', 'Stage');
  } else {
    // A field dragged from the list into Rows: the well lights as it nears, and takes it.
    await page.getByLabel('Find a field to drag').fill('stage');
    const field = page.locator('.rp-f', { has: page.getByText('Stage', { exact: true }) }), well = page.locator('[data-well="rows"]');
    const from = (await field.boundingBox())!, to = (await well.boundingBox())!;
    await page.mouse.move(from.x + 40, from.y + from.height / 2);
    await page.mouse.down();
    await page.mouse.move(from.x + 60, from.y - 20, { steps: 4 });
    await page.mouse.move(to.x + to.width / 2, to.y + to.height / 2, { steps: 12 });
    await expect(well).toHaveClass(/over/);
    await shot(page, '19-report-build-drag', true, true);
    await page.mouse.up();
  }
  await expect(page.locator('[data-well="rows"] .rp-c')).toContainText('Stage');
  await put(page, 'Values', 'Amount');
  await expect(page.locator('[data-well="values"] .rp-c')).toContainText('Amount');
  if (phone()) {
    await shot(page, '19-report-build');
    await page.getByRole('button', { name: 'Done' }).click();
  }
  // By stage it is bars, each a stage with its sum; the picture chose itself.
  await expect(page.getByRole('radio', { name: 'Bars', exact: true })).toHaveAttribute('aria-checked', 'true');
  await expect(drawn(page).locator('.ch-row')).toHaveCount(6);
  // Open stages beside won and lost ones make no one total: none is drawn.
  await expect(page.locator('.rp-total')).toHaveCount(0);
  if (!phone()) await shot(page, '19-report-build');

  // Only what is open: a filter, read back as part of the sentence. Still bars: a funnel is
  // offered only for a flow through the stages, which a count of where deals are now is not.
  await page.getByRole('group', { name: 'Which records' }).getByRole('button', { name: 'Add a filter' }).click();
  await page.getByPlaceholder('Find any field').fill('Closed');
  await page.getByRole('option', { name: 'Closed', exact: true }).click();
  await page.getByRole('button', { name: 'No', exact: true }).click();
  await expect(page.getByRole('group', { name: 'Which records' })).toContainText('Open');
  await expect(page.getByRole('radio', { name: 'Bars', exact: true })).toHaveAttribute('aria-checked', 'true');
  await expect(page.getByRole('radio', { name: 'A funnel' })).toHaveCount(0);
  await expect(drawn(page).locator('.ch-row')).toHaveCount(4);
  // Another chart is one press away, and stays chosen.
  await page.getByRole('radio', { name: 'One number' }).click();
  await expect(drawn(page).locator('.ch-num')).toBeVisible();
  await page.getByRole('radio', { name: 'Bars', exact: true }).click();
  await expect(drawn(page).locator('.ch-row')).toHaveCount(4);

  // Saved, as one's own.
  await page.getByRole('button', { name: 'Save', exact: true }).click();
  await page.getByRole('textbox', { name: 'Name', exact: true }).fill(name);
  await shot(page, '19-report-save', false, true);
  await page.getByRole('dialog', { name: 'Save the report' }).getByRole('button', { name: 'Save' }).click();
  await expect(page).toHaveURL(/\/reports\/\d+$/);
  await expect(page.getByRole('heading', { name })).toBeVisible();
  await expect(page.locator('.rp-acts > .btn', { hasText: 'Save' })).toBeDisabled();

  // Found again among one's own, as it was left: its filter, its rows, its chart.
  await page.goto('/reports');
  await page.getByRole('region', { name: 'Yours' }).getByRole('link', { name }).click();
  await expect(page.getByRole('group', { name: 'Which records' })).toContainText('Open');
  await expect(page.getByRole('radio', { name: 'Bars', exact: true })).toHaveAttribute('aria-checked', 'true');
  await expect(drawn(page).locator('.ch-row')).toHaveCount(4);

  // A bar opens the records behind it, as many as its group counts.
  const bar = drawn(page).locator('.ch-row').first();
  const count = +(await page.locator('.rp-tbl tbody tr.g').first().locator('.cnt').innerText());
  await bar.click();
  const behind = page.getByRole('dialog').filter({ has: page.locator('.rp-drill') });
  await expect(behind.locator('.rp-dfig')).toContainText(`${count} opportunities`);
  await expect(behind.locator('.rp-recs tbody tr').first()).toBeVisible();
  expect(await behind.locator('.rp-recs tbody tr').count()).toBe(Math.min(count, 25));
  // Its columns fit the dialog, none cut at its edge; and a phone keeps the figure it adds up.
  expect(await behind.locator('.rp-recs').evaluate(t => t.scrollWidth <= t.parentElement!.clientWidth + 1)).toBe(true);
  await expect(behind.locator('.rp-recs thead th:visible').filter({ hasText: 'Amount' })).toHaveCount(1);
  await shot(page, '19-report-drill', false);
  await behind.getByRole('button', { name: 'Close' }).click();
  // And a group of the table unfolds onto the same records.
  await page.locator('.rp-fold').first().click();
  await expect(page.locator('.rp-tbl tr.recs .rp-recs tbody tr').first()).toBeVisible();

  // Exported: the same records, as a file a spreadsheet reads.
  await page.getByRole('button', { name: 'Export, send and more' }).click();
  const link = await page.getByRole('menuitem', { name: 'Export the records' }).getAttribute('href');
  const file = await page.request.get(link!);
  expect(file.headers()['content-type']).toContain('text/csv');
  const lines = (await file.text()).trim().split('\n');
  expect(lines[0]).toContain('Opportunity Name');
  const total = await (await page.request.get(link!.replace('/export?', '/run?'))).json();
  expect(lines.length - 1).toBe(total.count);
  await page.keyboard.press('Escape');

  // Sent on a schedule: to the bell, said plainly, until a mailbox is connected.
  await page.getByRole('button', { name: 'Export, send and more' }).click();
  await page.getByRole('menuitem', { name: 'Send on a schedule' }).click();
  const sending = page.getByRole('dialog').filter({ hasText: 'How often' }).or(page.getByRole('dialog').filter({ has: page.locator('.rp-send') }));
  await expect(sending.locator('.rp-note')).toContainText('In each person’s bell, with a link to the report. No mail goes until a mailbox is connected.');
  // That no mail goes is said where one looks, never behind an (i).
  await expect(sending.locator('.rp-note .tip')).toHaveCount(0);
  // A report kept as one's own is offered to oneself alone: nobody is offered who could not open it.
  await expect(sending.locator('.rp-to .chip')).toHaveCount(1);
  await expect(sending.locator('.rp-to .chip')).toContainText('Me');
  // Why, and the way on: it is shared here, and then the people who can open it are offered.
  await expect(sending.locator('.rp-shareto')).toContainText('Only you can open this report. Share it to send it to others.');
  await shot(page, '19-report-send', false);
  await sending.locator('.rp-shareto').getByRole('button', { name: 'Share', exact: true }).click();
  await page.getByRole('button', { name: 'Share with someone' }).last().click();
  await page.getByRole('button', { name: 'Everyone', exact: true }).last().click();
  await expect(sending.locator('.rp-shareto')).toHaveCount(0);
  await expect.poll(() => sending.locator('.rp-to .chip').count()).toBeGreaterThan(1);
  await sending.getByRole('button', { name: 'Start sending' }).click();
  await expect(page.locator('.toast').last()).toContainText('Every Monday at 8:00 AM, in each person’s bell');
  await page.getByRole('button', { name: 'Export, send and more' }).click();
  await page.getByRole('menuitem', { name: 'Send on a schedule' }).click();
  await page.getByRole('button', { name: 'Stop sending' }).click();

  // Deleted, for the next run.
  await page.getByRole('button', { name: 'Export, send and more' }).click();
  await page.getByRole('menuitem', { name: 'Delete' }).click();
  await page.getByRole('dialog').getByRole('button', { name: 'Delete' }).click();
  await expect(page).toHaveURL(/\/reports$/);
  await expect(page.getByRole('link', { name })).toHaveCount(0);
});

test('a ready-made report, a matrix, and each kind of chart', async ({ page }) => {
  await page.goto(`/reports/${await ready(page, 'pipeline_by_stage')}`);
  await expect(drawn(page).locator('.ch-row')).toHaveCount(4);
  // Its figures are the deals summed: the total is the list's own.
  const open = await (await page.request.get('/api/records/opportunity?totals=amount&filter=' + encodeURIComponent('is_closed = false'))).json();
  // A ring only where its parts can be told apart: the largest half again the smallest.
  const asked = await (await page.request.get(`/api/reports/run?id=${await ready(page, 'pipeline_by_stage')}`)).json(), sums = asked.rows.map((r: { values: number[] }) => r.values[0]);
  await expect(page.getByRole('radio', { name: 'A ring' })).toHaveCount(Math.max(...sums) >= 1.5 * Math.min(...sums) ? 1 : 0);
  await expect(page.locator('.rp-total')).toHaveText(new Intl.NumberFormat('en-US', { style: 'currency', currency: 'USD', maximumFractionDigits: 0 }).format(Math.round(open.sums.amount / 100)));
  await expect(page.locator('.rp-tbl tfoot th')).toHaveText(`${open.count} opportunities`);
  await shot(page, '19-report');
  for (const [kind, name] of [['One number', 'number'], ['A table', 'table']]) {
    await page.getByRole('radio', { name: kind }).click();
    await expect(page.getByRole('radio', { name: kind })).toHaveAttribute('aria-checked', 'true');
    // On a phone the chosen chart's glyph is in view, whichever it is.
    await expect(page.getByRole('radio', { name: kind })).toBeInViewport();
    // Each figure is a press away at both widths: over the chart, or over a table that shows one at a time.
    if (name === 'table' && !phone()) await expect(page.locator('.rp-tbl thead th', { hasText: 'Weighted' })).toBeVisible();
    else await expect(page.getByRole('tablist', { name: 'Which figure' }).getByRole('tab', { name: 'Weighted' })).toBeVisible();
    if (name === 'table' && phone()) {
      await page.getByRole('tablist', { name: 'Which figure' }).getByRole('tab', { name: 'Weighted' }).click();
      await expect(page.locator('.rp-tbl thead th:visible').last()).toHaveText('Weighted');
      await page.getByRole('tablist', { name: 'Which figure' }).getByRole('tab', { name: 'Amount' }).click();
    }
    await page.waitForTimeout(450);
    await shot(page, `19-chart-${name}`);
  }
  // Every chart has its figures as a table for a screen reader.
  await page.getByRole('radio', { name: 'Bars', exact: true }).click();
  await expect(drawn(page).locator('table tbody tr')).toHaveCount(4);

  // A ring, where its parts differ: ratings, Good and Bad, whose shares add up to a hundred and
  // whose total is said once, in the head; its hole says the share that were good. Bad is grey with its face, never red.
  await page.goto(`/reports/${await ready(page, 'ratings')}`);
  await expect(drawn(page).locator('.ch-ring')).toBeVisible();
  const shares = await drawn(page).locator('.ch-arc .meta').allInnerTexts();
  expect(shares.reduce((s, x) => s + parseInt(x), 0)).toBe(100);
  await expect(drawn(page).locator('.ch-ring text').first()).toHaveText(`${shares[0]}`);
  await expect(drawn(page).locator('.ch-ring text').nth(1)).toHaveText('good');
  await expect(drawn(page).locator('.ch-arc').filter({ hasText: 'Bad' }).locator('app-i')).toBeVisible();
  expect((await drawn(page).locator('.ch-p').evaluateAll(arcs => arcs.map(a => a.getAttribute('stroke')))).join()).not.toContain('--bad');
  await page.waitForTimeout(450);
  await shot(page, '19-chart-ring');

  // A funnel is a flow: deals by how far they got through the path, each step a share of the one before, never more.
  const flow = await (await page.request.post('/api/reports', { data: { name: 'How far deals got', folder: '', definition: { object: 'opportunity', rows: [{ field: 'stage_id' }] } } })).json();
  await page.goto(`/reports/${flow.id}`);
  await page.getByRole('radio', { name: 'A funnel' }).click();
  await expect(page.locator('.rp-tbl thead th.cnt')).toHaveText('Reached');
  const steps = (await drawn(page).locator('.ch-funnel .ch-v').allInnerTexts()).map(x => +x.replace(/,/g, ''));
  expect(steps.length).toBeGreaterThan(2);
  expect(steps).toEqual([...steps].sort((a, b) => b - a));
  await expect(drawn(page).locator('.ch-conv').nth(1)).toHaveText(/^\d+%$/);
  // Its top is every deal there is, lost ones too; its table says what reached each stage, the
  // same numbers; and a step opens exactly the deals that reached it.
  const all = await (await page.request.get('/api/records/opportunity?limit=1&totals=amount')).json();
  expect(steps[0]).toBe(all.count);
  await expect(page.locator('.rp-tbl thead th.cnt')).toHaveText('Reached');
  expect((await page.locator('.rp-tbl tbody tr.g td.cnt').allInnerTexts()).map(x => +x.replace(/,/g, ''))).toEqual(steps);
  await drawn(page).locator('.ch-funnel .ch-row').nth(2).click();
  await expect(page.getByRole('dialog').locator('.rp-dfig')).toContainText(`${steps[2].toLocaleString('en-US')} opportunities`);
  await page.getByRole('dialog').getByRole('button', { name: 'Close' }).click();
  await page.waitForTimeout(450);
  await shot(page, '19-chart-funnel');
  await page.request.delete(`/api/reports/${flow.id}`);

  await page.goto(`/reports/${await ready(page, 'cases_by_status')}`);
  await expect(drawn(page).locator('.ch-row')).toHaveCount(6);
  // Its lit glyph is the chart drawn, bars stacked on their side; every part can be seen.
  await expect(page.locator('.rp-kinds button.on .i-chart-hstack, .rp-kinds button.on [class*=chart-hstack]')).toHaveCount(1);
  // (Four pixels each, or as much as a row as short as its count has for each part.)
  for (const row of await drawn(page).locator('svg.ch-b').evaluateAll(ss => ss.map(s => [...s.querySelectorAll('rect')].map(r => r.getBoundingClientRect().width)))) {
    const room = row.reduce((t, w) => t + w, 0) / row.length;
    for (const w of row) expect(w).toBeGreaterThanOrEqual(Math.min(4, room) - 0.5);
  }
  // And each open row is as long as its count on the open work's own scale: the longest is the most, the others in proportion.
  const lengths = await drawn(page).locator('svg.ch-b').evaluateAll(ss => ss.map(s => [...s.querySelectorAll('rect')].reduce((t, r) => t + r.getBoundingClientRect().width, 0) / s.getBoundingClientRect().width));
  const counts = (await drawn(page).locator('.ch-row:not(.ch-rest) .ch-v').allInnerTexts()).map(x => +x.replace(/,/g, ''));
  lengths.forEach((l, i) => expect(Math.abs(l - counts[i] / Math.max(...counts))).toBeLessThan(0.03));
  // A matrix: statuses down, priorities across, and the totals both ways.
  if (!phone()) {
    await expect(page.locator('.rp-tbl thead th')).toHaveText(['Status', 'Low', 'Normal', 'High', 'Urgent', 'Total']);
    const cells = await page.locator('.rp-tbl tbody tr.g').first().locator('td').allInnerTexts();
    expect(cells.slice(0, 4).reduce((s, c) => s + (+c || 0), 0)).toBe(+cells[4]);
    // A cell opens the cases behind it.
    await page.locator('.rp-tbl tbody tr.g').first().locator('.rp-cell').nth(1).click();
    await expect(page.getByRole('dialog').locator('.rp-recs tbody tr').first()).toBeVisible();
    await page.getByRole('dialog').getByRole('button', { name: 'Close' }).click();
  }
  // The open work leads on its own scale, its widest bar the chart's width; Solved and Closed are quiet totals under a rule.
  await expect(drawn(page).locator('.ch-rest')).toHaveText([/Solved/, /Closed/]);
  const widest = await drawn(page).locator('.ch-row:not(.ch-rest) svg.ch-b').evaluateAll(bs => Math.max(...bs.map(b => { const box = b.getBoundingClientRect(); return (Math.max(...[...b.querySelectorAll('rect')].map(r => r.getBoundingClientRect().right)) - box.left) / box.width; })));
  expect(widest).toBeGreaterThan(0.95);
  // Four priorities are four blues a person tells apart: the lightest 3:1 on white, each 1.6:1 or more from the next.
  const shades = await drawn(page).locator('.ch-keys i').evaluateAll(is => is.map(i => {
    const c = document.createElement('canvas').getContext('2d')!;
    c.fillStyle = getComputedStyle(i).backgroundColor;
    c.fillRect(0, 0, 1, 1);
    const lin = [...c.getImageData(0, 0, 1, 1).data.slice(0, 3)].map(v => (v /= 255) <= 0.04045 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4);
    return 0.2126 * lin[0] + 0.7152 * lin[1] + 0.0722 * lin[2];
  }));
  const ratio = (a: number, b: number) => (Math.max(a, b) + 0.05) / (Math.min(a, b) + 0.05);
  expect(shades).toHaveLength(4);
  expect(ratio(1, shades[0])).toBeGreaterThanOrEqual(3);
  for (let i = 1; i < shades.length; i++) expect(ratio(shades[i - 1], shades[i])).toBeGreaterThanOrEqual(1.6);
  await shot(page, '19-report-matrix');
  await shot(page, '19-chart-stacked');

  // The month not over is drawn in its legend's colours, outlined, wherever it falls among the months.
  await page.goto(`/reports/${await ready(page, 'forecast_by_month')}`);
  await expect(drawn(page).locator('.ch-plot rect.ch-sofar').first()).toBeVisible();
  for (const [template, name, mark] of [['forecast_by_month', 'columns', '.ch-plot rect.ch-p'], ['won_by_week', 'line', '.ch-plot path.ln'], ['time_to_reply', 'lines', '.ch-plot path.ln']]) {
    await page.goto(`/reports/${await ready(page, template)}`);
    await expect(drawn(page).locator(mark).first()).toBeVisible();
    // A running total says it is one, on the chart and in the table; a time in business hours says so.
    if (name === 'line') await expect(page.locator('.rp-chart h2')).toHaveText('Won so far');
    if (name === 'lines') {
      await expect(page.locator('.rp-hours')).toHaveText('business hours');
      // An average says what it is of where some cases had nothing to average yet: the head's figure is the rows' figures, each weighted by what it is of.
      const run = await page.request.get(`/api/reports/run?id=${await ready(page, template)}`).then(r => r.json());
      const n = (c: { count: number; of?: (number | null)[] }) => c.of?.[0] ?? c.count;
      const by = run.rows.reduce((t: number, r: any) => t + r.values[0] * n(r), 0) / run.rows.reduce((t: number, r: any) => t + n(r), 0);
      expect(Math.abs(by - run.totals.values[0])).toBeLessThan(run.rows.length);
      if (run.totals.of?.[0] != null) await expect(page.locator('.rp-tbl tfoot .rp-of').first()).toHaveText(`average of ${run.totals.of[0]}`);
      for (const [i, r] of run.rows.entries()) if (r.of?.[0] != null) await expect(page.locator('.rp-tbl tbody tr.g').nth(i).locator('.rp-of').first()).toHaveText(`average of ${r.of[0]}`);
    }
    // What a stretch not over is, said whole over its column or beside its point, and never on a line or a column it passes.
    for (const note of await drawn(page).locator('.ch-plot text.pjt').all()) {
      const said = (await note.textContent())!;
      if (name === 'lines') expect(said).toMatch(/^(this week )?so far$/);
      if (name === 'columns') expect(said).toMatch(/won so far$|^\$[\d.]+[KM]? so far$/);
      const clear = await note.evaluate(t => {
        const svg = t.ownerSVGElement!, b = (t as SVGTextElement).getBBox();
        const inside = (x: number, y: number) => x > b.x && x < b.x + b.width && y > b.y && y < b.y + b.height;
        for (const p of svg.querySelectorAll<SVGPathElement>('path.ln')) for (let at = 0; at <= p.getTotalLength(); at += 2) { const q = p.getPointAtLength(at); if (inside(q.x, q.y)) return false; }
        for (const r of svg.querySelectorAll<SVGRectElement>('rect.ch-p')) { const c = r.getBBox(); if (c.x < b.x + b.width && b.x < c.x + c.width && c.y < b.y + b.height && b.y < c.y + c.height) return false; }
        return b.x >= 0 && b.x + b.width <= svg.width.baseVal.value;
      });
      expect(clear, said).toBe(true);
    }
    await page.waitForTimeout(450);
    await shot(page, `19-chart-${name}`);
  }
  // Hovering a line shows the figure where the pointer is.
  if (!phone()) {
    const plot = (await drawn(page).locator('.ch-plot').boundingBox())!;
    await page.mouse.move(plot.x + plot.width * 0.6, plot.y + plot.height / 2);
    await expect(drawn(page).locator('.ch-tip')).toBeVisible();
    await shot(page, '19-chart-hover', true, true);
  }
});

test('a report that is loading, failed, too slow, empty, refused, or reads a hidden field', async ({ page, context }) => {
  const id = await ready(page, 'pipeline_by_stage'), cases = await ready(page, 'cases_by_status');
  const release = await hold(page, /\/api\/reports\/run/);
  await page.goto(`/reports/${id}`);
  await expect(page.locator('.rp-chart[role=status]')).toBeVisible();
  await shot(page, '19-report-loading');
  await release();
  await expect(drawn(page).locator('.ch-row')).toHaveCount(4);

  await page.route(/\/api\/reports\/run/, r => r.fulfill({ status: 500, body: 'Something went wrong in the CRM. If it keeps happening, tell its Admin.' }));
  await page.goto(`/reports/${id}`);
  await expect(page.getByRole('heading', { name: 'The report didn’t load' })).toBeVisible();
  await shot(page, '19-report-failed');
  await page.unroute(/\/api\/reports\/run/);
  await page.getByRole('button', { name: 'Try again' }).click();
  await expect(drawn(page).locator('.ch-row')).toHaveCount(4);

  // Too much to draw is the server's refusal of a run over its limit: staged on a report shaped to cross it at a company
  // of any size (every lead by its own address and by the day it came), though the demo itself is too small to.
  const every = await (await page.request.post('/api/reports', { data: { name: 'Every lead, by address and day', folder: '', definition: { object: 'lead', rows: [{ field: 'email' }], across: { field: 'created_at', by: 'day' } } } })).json();
  await page.route(/\/api\/reports\/run/, r => r.fulfill({ status: 400, body: 'That makes over 5000 groups. Group by something with fewer values, or add a filter.' }));
  await page.goto(`/reports/${every.id}`);
  await expect(page.getByRole('heading', { name: 'Too much to draw quickly' })).toBeVisible();
  await expect(page.getByRole('button', { name: 'Add a filter' }).last()).toBeVisible();
  await shot(page, '19-report-slow');
  await page.unroute(/\/api\/reports\/run/);
  await page.request.delete(`/api/reports/${every.id}`);

  // Nothing matches: the chart says so, and the filter is there to take away.
  await page.goto(`/reports/${id}`);
  await page.getByRole('group', { name: 'Which records' }).getByRole('button', { name: 'Add a filter' }).click();
  await page.getByPlaceholder('Find any field').fill('Opportunity name');
  await page.getByRole('option', { name: 'Opportunity name', exact: true }).click();
  await page.getByLabel('Has the words').fill('Food truck');
  await page.getByRole('button', { name: 'Add filter' }).click();
  await expect(page.getByText('Nothing matches.')).toBeVisible();
  await shot(page, '19-report-empty');

  // Sales may read no case: a report of cases is not theirs to see.
  await as(context, 'Sam Idowu');
  await page.goto(`/reports/${cases}`);
  await expect(page.getByRole('heading', { name: /yours to see/ })).toBeVisible();
  await expect(page.getByRole('button', { name: 'Save', exact: true })).toHaveCount(0);
  await shot(page, '19-report-refused');

  // A field hidden from a role: its report counts the deals and leaves out only what that field would add up.
  await as(context, 'Maya Okafor');
  expect((await page.request.patch('/api/setup/access/fields/opportunity/amount', { data: { roles: { sales: 'hidden' } } })).status()).toBe(204);
  try {
    await as(context, 'Sam Idowu');
    await page.goto(`/reports/${id}`);
    await expect(page.locator('.rp-chart .hid')).toContainText('Amount and Weighted');
    await expect(drawn(page).locator('.ch-row').first()).toBeVisible();
    // Its chips say the figures' own words, struck, never a field's key; and nothing is offered to save.
    if (!phone()) {
      await expect(page.locator('[data-well="values"] .rp-c.hidden-f b')).toHaveText(['Amount', 'Weighted']);
      await expect(page.locator('.rp-build')).not.toContainText(/amount sum|expected_revenue/);
    }
    await expect(page.getByRole('button', { name: 'Save', exact: true })).toHaveCount(0);
    // Sam sees his own deals and his team's, not the company's: never "Everyone".
    await expect(page.locator('.rp-say')).toContainText('All I can see');
    await expect(page.locator('.rp-say')).not.toContainText('Everyone');
    await shot(page, '19-report-hidden');
    const told = await (await page.request.get(`/api/reports/run?id=${id}`)).json();
    expect(told.unseen).toEqual(['Amount', 'Weighted']);
    expect(told.rows.length).toBeGreaterThan(0);
    const file = await (await page.request.get(`/api/reports/export?id=${id}`)).text();
    expect(file.split('\n')[0]).not.toContain('Amount');
  } finally {
    await as(context, 'Maya Okafor');
    expect((await page.request.patch('/api/setup/access/fields/opportunity/amount', { data: { roles: { sales: '' } } })).status()).toBe(204);
    // Hiding a field has search read its object again: that is done before the next test looks for a deal by its words.
    while ((await (await page.request.post('/api/work')).json()).more);
  }
});

test('the builder: an order, a figure renamed, a filter on the record beside, and a field that is gone', async ({ page }) => {
  await page.goto('/reports/new?o=opportunity');
  if (phone()) await expect(page.locator('.rp-build')).toBeVisible();
  // Empty wells show what goes in them, as an example: never a chip that looks applied.
  await expect(page.locator('[data-well="rows"] .rp-ghost')).toHaveText('e.g. Stage');
  await expect(page.locator('.rp-well').filter({ hasText: 'Filters' }).locator('.rp-ghost')).toHaveText('e.g. Stage is Closed Won');
  await expect(page.locator('.rp-well').filter({ hasText: 'Filters' }).locator('.chip')).toHaveCount(0);
  await put(page, 'Rows', 'Stage');
  await put(page, 'Values', 'Amount');
  // Largest first, then backwards in the pipeline's own order.
  await page.getByRole('button', { name: /^Order:/ }).click();
  await page.getByRole('menuitem', { name: /largest first/ }).click();
  const sums = async () => (await page.request.get('/api/reports/run?definition=' + encodeURIComponent(JSON.stringify({ object: 'opportunity', rows: [{ field: 'stage_id' }], values: [{ fn: 'sum', field: 'amount' }], sort: '-value' })))).json();
  const largest = (await sums()).rows[0].label;
  await expect(page.locator('.rp-tbl tbody tr.g').first()).toContainText(largest);
  await page.getByRole('button', { name: /^Order:/ }).click();
  await page.getByRole('menuitem', { name: /last first/ }).click();
  await expect(page.locator('.rp-tbl tbody tr.g').first()).toContainText('Closed Lost');
  // A figure renamed from its chip.
  const chip = page.locator('[data-well="values"] .rp-cm');
  await chip.click();
  await page.getByRole('menuitem', { name: 'Rename' }).click();
  await page.getByRole('textbox', { name: /^Name of/ }).fill('Deal value');
  await page.keyboard.press('Enter');
  await expect(page.locator('[data-well="values"] .rp-c')).toContainText('Deal value');
  // Renamed, it still says which field it is of: Amount, as Show calls it.
  await expect(page.locator('[data-well="values"] .rp-c')).toContainText('sum of Amount');
  // Money over open, won and lost stages is no one figure: each is totalled alone.
  await expect(page.locator('.rp-total')).toHaveCount(0);
  await expect(page.locator('.rp-tbl tfoot th')).toHaveText(['Open', 'Won', 'Lost']);
  // With the account beside, a filter on its industry.
  await page.getByRole('button', { name: 'Add a related object' }).click();
  await page.getByRole('menuitem', { name: 'Account', exact: true }).click();
  await page.locator('.rp-build').getByRole('button', { name: 'Add a filter' }).click();
  await page.getByPlaceholder('Find any field').fill('Industry');
  await page.getByRole('option', { name: 'Account: Industry' }).click();
  await page.locator('.fadd-opt', { hasText: 'Hospitality' }).click();
  await page.getByRole('button', { name: 'Add filter' }).click();
  await expect(page.locator('.rp-build .rp-well').filter({ hasText: 'Filters' })).toContainText('Hospitality');
  const narrowed = await (await page.request.get('/api/reports/run?definition=' + encodeURIComponent(JSON.stringify({ object: 'opportunity', with: 'account_id', rows: [{ field: 'stage_id' }], filters: [{ field: 'account_id.industry', op: '=', value: 'Hospitality' }] })))).json();
  await expect(page.locator('.rp-head .meta')).toContainText(`${narrowed.count.toLocaleString("en-US")} opportunities`);
  await shot(page, '19-report-builder-more');
  if (phone()) await page.getByRole('button', { name: 'Done' }).click();

  // A report whose field was removed says which, and takes it out in one press.
  await page.route(/\/api\/reports\/run/, r => r.fulfill({ status: 400, headers: { 'X-Fields': 'amount' }, body: 'Amount was removed, and this report reads it.' }), { times: 1 });
  await page.getByRole('radio', { name: 'One number' }).click();
  await expect(page.getByRole('heading', { name: 'A field is gone' })).toBeVisible();
  await expect(page.getByText('Amount was removed, and this report reads it.')).toBeVisible();
  // The chip that reads it is marked, where every chip is.
  if (!phone()) await expect(page.locator('[data-well="columns"] .rp-c.hidden-f')).toHaveText(/Amount/);
  // One filled button: the fix. Save waits, plain, until the report can be drawn.
  await expect(page.locator('main .btn.primary:visible')).toHaveCount(1);
  await expect(page.locator('main .btn.primary:visible')).toContainText('Remove it from the report');
  await shot(page, '19-report-gone');
  await page.getByRole('button', { name: 'Remove it from the report' }).click();
  await expect(drawn(page)).toBeVisible();
  if (phone()) await page.getByRole('button', { name: 'Edit' }).click();
  await expect(page.locator('[data-well="values"] .rp-implied')).toHaveText('Count');
});
