import { APIRequestContext, BrowserContext, expect, Page, test } from '@playwright/test';
import { frozen, phone, shot } from './kit';

// Every number on the reports and dashboards is true and agrees with itself. Each ready-made
// report and both ready-made dashboards are read on the demo company as an Admin, as a rep, and
// as a rep who may not see Amount; and what the server answers and what the screen draws are
// held to the same rules: parts add to the total they are said to make, a chart and its table
// agree cell by cell, a bar opens exactly the records it counts, no figure of hidden money is
// shown in any form, one named figure is one number on every tile, and a stretch of days not
// over is never compared as though it were. Run with CRM_CLOCK at a quarter's first day, its
// middle and its last day (README of the specs: one invocation each).
test.describe.configure({ mode: 'serial' });
frozen();

const people = ['Maya Okafor', 'Tom Lindqvist', 'Sam Idowu'];
const as = (context: BrowserContext, name: string) => context.addCookies([{ name: 'llocal_dev_as', value: String(people.indexOf(name)), url: test.info().project.use.baseURL! }]);
const money = (minor: number) => new Intl.NumberFormat('en-US', { style: 'currency', currency: 'USD', maximumFractionDigits: 0 }).format(Math.round(minor / 100));
const additive = (fn: string) => fn === 'count' || fn === 'sum';
const close = (a: number, b: number, kind: string) => Math.abs(a - b) <= (kind === 'currency' || kind === 'number' ? 0 : 1);

interface Cell { count: number; values: (number | string | null)[] }
interface Row extends Cell { value: any; label: string; tone?: string; cells?: (Cell | null)[]; children?: Row[] }
interface Answer { count: number; values: { fn: string; kind: string; field?: string; label: string }[]; rows: Row[]; totals: Cell; down?: (Cell | null)[]; columns?: { value: any; label: string; tone?: string }[]; across?: { kind: string }; levels: { kind: string; by?: string }[]; apart?: (Cell & { tone: string })[]; target?: number; pace?: number; unseen?: string[]; hidden?: string[] }

async function json(r: APIRequestContext, url: string) {
  const res = await r.get(url);
  expect(res.status(), url).toBe(200);
  return res.json();
}

/** Every record behind one group, a page at a time. */
async function behind(r: APIRequestContext, id: number, at: any[], more: string) {
  let n = 0, after = '';
  do {
    const page = await json(r, `/api/reports/rows?id=${id}&limit=200${more}&at=${encodeURIComponent(JSON.stringify(at))}${after ? '&after=' + after : ''}`);
    n += page.records.length;
    after = page.next ?? '';
  } while (after);
  return n;
}

/** What the server answers holds: parts add to their totals, a group opens onto its records, and hidden money is nowhere. */
async function holds(r: APIRequestContext, id: number, name: string, more: string, moneyHidden: boolean, drill = true) {
  const a: Answer = await json(r, `/api/reports/run?id=${id}${more}`);
  if (moneyHidden) {
    const said = JSON.stringify(a.values) + JSON.stringify(a.columns ?? []);
    expect(said, `${name}: a figure of hidden money`).not.toMatch(/"field":"(amount|expected_revenue)"|"kind":"currency"/);
    expect(a.target ?? null, `${name}: a quota laid against what may not be seen`).toBeNull();
    expect(a.pace ?? null).toBeNull();
  }
  if (!a.rows.length || a.levels[0]?.by === 'reached') return a;
  // The groups' counts and their added figures make the whole.
  expect(a.rows.reduce((s, x) => s + x.count, 0), `${name}: the groups make the whole`).toBe(a.count);
  a.values.forEach((v, i) => {
    if (!additive(v.fn) || name === 'time_in_stage') return;
    expect(close(a.rows.reduce((s, x) => s + Number(x.values[i] ?? 0), 0), Number(a.totals.values[i] ?? 0), v.kind), `${name}: ${v.label} adds to its total`).toBe(true);
    if (a.apart) expect(close(a.apart.reduce((s, x) => s + Number(x.values[i] ?? 0), 0), Number(a.totals.values[i] ?? 0), v.kind), `${name}: open, won and lost make the whole`).toBe(true);
  });
  for (const row of a.rows) {
    if (!a.columns) continue;
    expect(row.cells!.reduce((s, c) => s + (c?.count ?? 0), 0), `${name}: ${row.label} across`).toBe(row.count);
  }
  a.columns?.forEach((c, j) => expect(a.rows.reduce((s, x) => s + (x.cells?.[j]?.count ?? 0), 0), `${name}: the column ${c.label}`).toBe(a.down![j]!.count));
  // A group opens onto exactly the records it counts: the first and the last, and a cell across.
  const records = name === 'time_in_stage' || !drill ? undefined : a.rows;
  for (const row of records ? [records[0], records[records.length - 1]] : []) {
    expect(await behind(r, id, [{ value: row.value }], more), `${name}: the records behind ${row.label}`).toBe(row.count);
  }
  if (a.columns && records) {
    const j = a.rows[0].cells!.findIndex(c => c);
    expect(await behind(r, id, [{ value: a.rows[0].value }, null, { value: a.columns[j].value }], more)).toBe(a.rows[0].cells![j]!.count);
  }
  return a;
}

/** What the screen draws holds: the chart's own table and the figures' table agree, and no hidden money is on the page. */
async function draws(page: Page, a: Answer, name: string, moneyHidden: boolean) {
  if (moneyHidden) expect(await page.locator('main').innerText(), `${name}: hidden money on the page`).not.toMatch(/\$\d/);
  if (!a.count || !a.levels.length) return;
  const chart = page.locator('.rp-chart crm-chart .sr-only table'), tbl = page.locator('.rp-tbl');
  if (!(await chart.count())) return;
  const heads = async (t: typeof tbl) => (await t.locator('thead th').allInnerTexts()).map(x => x.trim());
  const ch = await heads(chart), th = await heads(tbl);
  const rows = await tbl.locator('tbody tr.g').count();
  expect(await chart.locator('tbody tr').count(), `${name}: a row of the chart for each of the table's`).toBe(rows);
  for (let i = 0; i < rows; i++) {
    const c = (await chart.locator('tbody tr').nth(i).locator('th, td').allInnerTexts()).map(x => x.trim());
    // A cell's figure is its first line: an average worked from fewer records says how many under it.
    const t = (await tbl.locator('tbody tr.g').nth(i).locator('th, td').allInnerTexts()).map(x => x.trim().split('\n')[0]);
    // The chart's figure stands last; the table's is in its column of the same name, or its only figure.
    const at = th.indexOf(ch[ch.length - 1]);
    const figure = at >= 0 ? t[at] : t[th.length - 1];
    if (ch.length > 2) {
      ch.slice(1, -1).forEach((label, j) => th.includes(label) && c[j + 1] && expect(t[th.indexOf(label)], `${name}, ${t[0]}: ${label}`).toBe(c[j + 1]));
      if (!th.includes('Total')) continue;
    }
    expect(figure, `${name}, ${t[0]}: the chart and the table`).toBe(c[c.length - 1]);
  }
  // Money over open, won and lost is never one total.
  const unadded = a.values[0]?.kind === 'currency' && (!!a.apart?.length || (new Set((a.columns ?? []).map(c => (c.tone === 'won' || c.tone === 'lost' ? c.tone : 'open'))).size > 1 && (a.columns ?? []).some(c => c.tone === 'won' || c.tone === 'lost')));
  if (unadded) {
    await expect(page.locator('.rp-total')).toHaveCount(0);
    expect(th).not.toContain('Total');
  }
}

/** Whole stretches only: a line's change is between the last two that are over. */
async function compares(page: Page, a: Answer, name: string) {
  const delta = page.locator('.rp-chart .ch-delta');
  if (!(await delta.count()) || a.target) return;
  const today = await page.evaluate(() => new Date().toLocaleDateString('en-CA'));
  const over = a.rows.filter(r => a.levels[0].by !== 'week' || new Date(Date.parse(r.value) + 7 * 864e5).toISOString().slice(0, 10) <= today);
  expect(over.length, `${name}: a change drawn from fewer than two whole weeks`).toBeGreaterThanOrEqual(2);
  const gap = Number(over[over.length - 1].values[0]) - Number(over[over.length - 2].values[0]);
  expect(await delta.innerText()).toContain(a.values[0].kind === 'duration' ? (gap < 0 ? 'faster' : 'slower') : `${gap > 0 ? '+' : '−'}${Math.abs(gap)}`);
}

for (const who of ['Maya Okafor', 'Sam Idowu', 'Sam Idowu, Amount hidden']) {
  test(`every ready-made report, as ${who}`, async ({ page, context }) => {
    const hidden = who.endsWith('hidden');
    await as(context, 'Maya Okafor');
    if (hidden) expect((await page.request.patch('/api/setup/access/fields/opportunity/amount', { data: { roles: { sales: 'hidden' } } })).status()).toBe(204);
    try {
      await as(context, who.split(',')[0]);
      const list = (await json(page.request, '/api/reports')).reports.filter((r: { template?: string }) => r.template);
      expect(list.length).toBeGreaterThan(who.startsWith('Maya') ? 14 : 7);
      for (const r of list) {
        const a = await holds(page.request, r.id, r.template, '', hidden);
        await page.goto(`/reports/${r.id}`);
        await expect(page.locator('.rp-chart crm-chart, .rp-chart .state, .rp-table, section.state').first()).toBeVisible();
        await expect(page.locator('main [role=status][aria-label=Loading]')).toHaveCount(0);
        await draws(page, a, r.template, hidden);
        await compares(page, a, r.template);
      }
    } finally {
      if (hidden) {
        await as(context, 'Maya Okafor');
        expect((await page.request.patch('/api/setup/access/fields/opportunity/amount', { data: { roles: { sales: '' } } })).status()).toBe(204);
        while ((await (await page.request.post('/api/work')).json()).more);
      }
    }
  });

  test(`both ready-made dashboards, as ${who}`, async ({ page, context }) => {
    const hidden = who.endsWith('hidden');
    await as(context, 'Maya Okafor');
    if (hidden) expect((await page.request.patch('/api/setup/access/fields/opportunity/amount', { data: { roles: { sales: 'hidden' } } })).status()).toBe(204);
    try {
      await as(context, who.split(',')[0]);
      for (const board of (await json(page.request, '/api/dashboards')).filter((b: { template?: string }) => b.template)) {
        const { tiles, left_out } = await json(page.request, `/api/dashboards/${board.id}`);
        const answers: Answer[] = [];
        for (const t of tiles) answers.push(await holds(page.request, t.report_id, t.report.template, `&period=this_quarter${t.chart.target ? '&target=' + t.chart.target : ''}`, hidden, who.startsWith('Maya')));
        await page.goto(`/dashboards/${board.id}`);
        if (!tiles.length) {
          // Sales reads no case: the Support dashboard says its tiles are not theirs, never that it has none to add to.
          expect(left_out).toBeGreaterThan(0);
          await expect(page.getByText('Nothing on it is for your role')).toBeVisible();
          await expect(page.getByText('No tiles yet')).toHaveCount(0);
          if (!hidden) await shot(page, '20-dashboard-not-theirs', false);
          continue;
        }
        // A tile drawn, not the bones that stand in the tiles' places while it loads.
        await expect(page.locator('.db-grid:not([role=status]) .db-tile').first()).toBeVisible();
        await expect(page.locator('.db-grid .db-bone')).toHaveCount(0);
        if (hidden) expect(await page.locator('main').innerText(), 'hidden money on the dashboard').not.toMatch(/\$\d/);
        // No tile heads or foots money added over what is won beside what may yet be.
        for (const [i, a] of answers.entries()) {
          if (!(await page.locator('.db-grid').getByRole('region', { name: tiles[i].title || tiles[i].report.name, exact: true }).count())) continue;
          const mixed = (a.columns ?? []).some(c => c.tone === 'won' || c.tone === 'lost') && (a.columns ?? []).some(c => c.tone !== 'won' && c.tone !== 'lost');
          if (!a.count || !(mixed || a.apart?.length)) continue;
          const t = page.locator('.db-grid').getByRole('region', { name: tiles[i].title || tiles[i].report.name, exact: true });
          if (a.values[0]?.kind === 'currency') await expect(t.locator('.db-fig')).toHaveCount(0);
          for (const v of a.values.slice(1)) if (v.kind === 'currency') await expect(t.locator('.db-foot .meta').filter({ hasText: v.label })).toHaveCount(0);
        }
        // A quota is laid only against the money it is a quota of; its pace is the server's.
        const hero = page.locator('.db-tile.hero');
        if (await hero.count()) {
          const a = answers[tiles.findIndex((t: { chart: { target?: string } }) => t.chart.target)];
          if (a.target) {
            await expect(hero).toContainText(`of a ${money(a.target)} quota`);
            const gap = Number(a.totals.values[0]) - a.pace!;
            await expect(hero.locator('.ch-delta')).toContainText(Math.abs(gap) < a.pace! / 100 ? 'On pace' : gap > 0 ? 'ahead of pace' : 'behind pace');
          } else {
            await expect(hero).not.toContainText(/ of |pace/);
          }
        }
        // One figure, one number: what was won this quarter is the hero's and Won by person's alike.
        const won = tiles.findIndex((t: { report: { template: string } }) => t.report.template === 'won_by_person');
        if (won >= 0 && answers[won].count && !hidden && (await hero.locator('.db-big').count())) {
          const byPerson = page.locator(`#tile-${await page.locator('.db-tile').nth(won).getAttribute('data-tile')} .db-fig`);
          if (await byPerson.isVisible()) await expect(byPerson).toHaveText(await hero.locator('.db-big').innerText());
        }
        // A stretch not over is never said whole: its column says only what is won so far, and a line's last point what it is in words that fit what it counts.
        for (const label of await page.locator('.ch-plot text.pjt').allTextContents()) {
          expect(label.trim()).toMatch(/^((won|opportunities) by today|quota pace|.+ won so far|\$[\d.]+[KM]? so far|((today|this (week|month|quarter|year)) )?so far)$/);
          if (board.template === 'support') expect(label).not.toContain('won');
        }
        // Those words never sit on a line: no point of any line drawn falls inside them.
        for (const plot of await page.locator('.ch-plot').all()) {
          const on = await plot.evaluate(svg => {
            const words = [...svg.querySelectorAll<SVGTextElement>('text.pjt')].map(w => ({ said: w.textContent, b: w.getBBox() }));
            const out: string[] = [];
            for (const path of svg.querySelectorAll<SVGPathElement>('path.ln, path.pj'))
              for (let at = 0, end = path.getTotalLength(); at <= end; at += 2) {
                const p = path.getPointAtLength(at);
                for (const w of words) if (p.x > w.b.x && p.x < w.b.x + w.b.width && p.y > w.b.y && p.y < w.b.y + w.b.height) out.push(w.said!);
              }
            return [...new Set(out)];
          });
          expect(on, 'words on a line').toEqual([]);
        }
        // A change in a count is ink: more cases is not good or bad by itself.
        for (const d of await page.locator('.ch-delta .delta').all()) {
          if (!(await d.innerText()).match(/pace|faster|slower/)) await expect(d).toHaveClass(/plain/);
        }
      }
    } finally {
      if (hidden) {
        await as(context, 'Maya Okafor');
        expect((await page.request.patch('/api/setup/access/fields/opportunity/amount', { data: { roles: { sales: '' } } })).status()).toBe(204);
        while ((await (await page.request.post('/api/work')).json()).more);
      }
    }
  });
}
