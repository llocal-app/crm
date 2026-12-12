import { expect, test } from '@playwright/test';
import { frozen, phone } from './kit';

frozen();

// What the everyday screens say is true: the pace is the line a quota needs, and a day's marks in
// a week count the same thing at every width.

test('the pace is the straight line from nothing at the quarter’s start to the quota at its end, and the won line stands under or over it as the words say', async ({ page }) => {
  test.skip(phone(), 'a phone shows the figure and its words, with no chart');
  await page.goto('/');
  const chart = page.locator('#h-won').locator('xpath=ancestor::section').locator('svg.chart');
  await expect(chart.locator('path.pj')).toBeVisible();
  const said = (await page.locator('.h3-pace .delta').innerText()).trim();
  const { pace, origin, end, top } = await chart.evaluate(svg => {
    const nums = (d: string) => d.match(/-?\d+(\.\d+)?/g)!.map(Number);
    const pace = nums(svg.querySelector('path.pj')!.getAttribute('d')!), line = nums(svg.querySelector('path.ln')!.getAttribute('d')!);
    const pt = svg.querySelector('circle.pt')!;
    return { pace, origin: line.slice(0, 2), end: [Number(pt.getAttribute('cx')), Number(pt.getAttribute('cy'))], top: svg.querySelector('text.pjt')!.textContent };
  });
  expect(top).toBe('quota pace');
  // It starts where the won line starts: the quarter's first day, nothing won.
  expect(pace.slice(0, 2)).toEqual(origin);
  // At today, the pace is where the line from start to end stands; below it on the page is ahead.
  const at = pace[1] + ((end[0] - pace[0]) / (pace[2] - pace[0])) * (pace[3] - pace[1]);
  if (/behind/.test(said)) expect(end[1]).toBeGreaterThan(at);
  else expect(end[1]).toBeLessThanOrEqual(at);
});

test('a week’s days carry the person’s open tasks as hollow circles at both widths: never events at one and tasks at the other', async ({ page }) => {
  await page.goto('/calendar?view=week');
  const heads = page.locator(phone() ? '.cal-strip button[data-day]' : '.cal-dh[data-day]');
  await expect(heads).toHaveCount(7);
  const days = await heads.evaluateAll(all => all.map(b => b.getAttribute('data-day')!));
  const filter = encodeURIComponent(JSON.stringify([{ field: 'due_date', op: '>=', value: days[0] }, { field: 'due_date', op: '<=', value: days[6] }, { field: 'completed_at', op: 'blank', value: null }]));
  const tasks = (await (await page.request.get(`/api/records/task?scope=mine&fields=due_date&limit=200&filter=${filter}`)).json()).records as { due_date: string }[];
  expect(tasks.length).toBeGreaterThan(0);
  await expect(heads.locator('.cal-tk i').first()).toBeVisible();
  for (const [i, day] of days.entries()) {
    const n = tasks.filter(t => t.due_date === day).length;
    await expect(heads.nth(i).locator('.cal-tk i')).toHaveCount(Math.min(3, n));
  }
});
