import { expect, test } from '@playwright/test';
import type { APIRequestContext, Page } from '@playwright/test';
import { shot as photo } from './kit';

// Prospecting by the rep's own AI agent: Setup's playbook it writes from, and the rep's page,
// where what the agent is doing shows as it happens and nothing goes until the rep sends it.
// The agent's calls are made here as the API the agent's tools are; the screens are driven.

const sideways = (page: Page) => page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
async function shot(page: Page, name: string) {
  await page.evaluate(() => scrollTo(0, 0));
  await photo(page, name);
}

const playbook = {
  sells: 'Commercial kitchen equipment, installed and serviced: walk-in coolers, ovens, dish machines.',
  buyers: 'Independent restaurants, caterers and taprooms in the Mountain West; owners and kitchen managers.',
  problems: 'Food lost when a cooler fails; slow service from old ovens; repair calls nobody answers.',
  proof: 'Over 300 kitchens fitted since 2009. Same-week service calls.',
  tone: 'Plain and warm, like a neighbour in the trade.',
  never: 'Prices, delivery dates, or other suppliers by name.',
};

type Person = { id: number; name: string; cues: { kind: string }[] };
async function agent(request: APIRequestContext, path: string, data: object) {
  const r = await request.post(`/api/prospecting/${path}`, { data });
  expect(r.ok(), await r.text()).toBeTruthy();
  return r.json();
}
const words = (who: Person, more: object = {}) => ({
  person_id: who.id, cue: who.cues[0].kind, subject: `A cooler that keeps up with ${who.name.split(' ')[0]}`,
  body: `Hello ${who.name.split(' ')[0]},\n\nYour kitchen came up as one we could help: two lines on what we would look at first, and one question.\n\nWould a short call next week suit?`,
  why: 'New to us, and their site lists a second location opening this spring.',
  found: 'A family-run kitchen with two locations; the second opens in the spring, per their own news page.',
  sources: ['https://www.example.com/about', 'https://www.example.com/news/second-location'], ...more,
});

test.beforeEach(async ({ context }) => {
  await context.grantPermissions(['clipboard-read', 'clipboard-write']).catch(() => undefined);
});

test('Prospecting: what the agent is doing, a draft read, changed and sent, ticked drafts sent together, live as it works', async ({ page }) => {
  await page.request.put('/api/prospecting/playbook', { data: playbook });
  const queue = await (await page.request.get('/api/prospecting/queue?limit=8')).json();
  expect(queue.count, JSON.stringify(queue).slice(0, 400)).toBeGreaterThanOrEqual(7);
  const [a, b, c, d, e, f, g] = queue.people as Person[];
  const sequence = ((await (await page.request.get('/api/sequences')).json()) as { id: number; name: string }[]).find(s => s.name === 'New lead follow-up')!;
  await agent(page.request, 'draft', words(a));
  await agent(page.request, 'draft', words(b, { sequence_id: sequence.id }));
  await agent(page.request, 'draft', words(c));
  await agent(page.request, 'draft', { person_id: d.id, skip: 'Two companies share this name nearby; not sure which is theirs.', found: 'One in Cheyenne, one in Casper.' });
  await agent(page.request, 'start', { person_id: e.id, cue: e.cues[0].kind });
  const went = await agent(page.request, 'draft', words(f));
  await agent(page.request, 'send', { ids: [went.id] });

  await page.goto('/prospecting');
  await expect(page.getByRole('heading', { level: 1, name: 'Prospecting' })).toBeVisible();
  const chip = (name: RegExp) => page.getByRole('group', { name: 'Show' }).getByRole('button', { name });
  await expect(chip(/^Waiting for you\s*3$/)).toHaveAttribute('aria-pressed', 'true');
  const list = page.getByRole('list', { name: 'People' });
  await expect(list.getByRole('listitem')).toHaveCount(3);
  await list.getByRole('button', { name: new RegExp(a.name) }).click();
  const one = page.getByRole('region', { name: a.name });
  await expect(one).toContainText('New to us, and their site lists a second location opening this spring.');
  await expect(one).toContainText('What your agent found');
  await expect(one.getByRole('link', { name: 'www.example.com/news/second-location' })).toBeVisible();
  await expect(one.getByLabel('Subject')).toHaveValue(`A cooler that keeps up with ${a.name.split(' ')[0]}`);
  await expect(page.locator('.btn.primary:visible')).toHaveCount(1);
  await expect(one.getByRole('button', { name: 'Send' })).toHaveClass(/primary/);
  expect(await sideways(page)).toBeLessThanOrEqual(0);
  await shot(page, 'prospect-page');

  // Changed, kept, and sent: it leaves Waiting for you.
  await one.getByLabel('Subject').fill('Two kitchens, one cooler plan');
  await one.getByRole('button', { name: 'Save' }).click();
  await expect(page.getByText('Saved', { exact: true })).toBeVisible();
  await one.getByRole('button', { name: 'Send' }).click();
  await expect(page.getByText('Sent', { exact: true }).first()).toBeVisible();
  await expect(chip(/^Waiting for you\s*2$/)).toBeVisible();
  const sentNow = (await (await page.request.get('/api/prospecting')).json()).people.find((p: { name: string }) => p.name === a.name);
  expect(sentNow.state).toBe('sent');
  expect(sentNow.subject).toBe('Two kitchens, one cooler plan');

  // The held one says where it goes; ticked with the other, both go with Send all.
  await chip(/^Waiting for you/).click();
  await list.getByRole('button', { name: new RegExp(b.name) }).click();
  await expect(page.getByRole('region', { name: b.name })).toContainText('First step of New lead follow-up, held until you send');
  for (const who of [b, c]) await list.getByRole('checkbox', { name: `Tick ${who.name}` }).check();
  const bar = page.getByRole('region', { name: 'Ticked drafts' });
  await expect(bar).toContainText('2 drafts ticked');
  await expect(page.locator('.btn.primary:visible')).toHaveCount(1);
  await expect(bar.getByRole('button', { name: 'Send all' })).toHaveClass(/primary/);
  expect(await sideways(page)).toBeLessThanOrEqual(0);
  await shot(page, 'prospect-ticked');
  await bar.getByRole('button', { name: 'Send all' }).click();
  await expect(page.getByText('2 sent')).toBeVisible();
  await expect(bar).toHaveCount(0);

  // Everyone: researching, skipped with why, sent.
  await chip(/^Everyone/).click();
  await expect(list.getByRole('listitem').filter({ hasText: e.name })).toContainText('Researching');
  await list.getByRole('button', { name: new RegExp(d.name) }).click();
  await expect(page.getByRole('region', { name: d.name })).toContainText('Skipped: Two companies share this name nearby; not sure which is theirs.');
  expect(await sideways(page)).toBeLessThanOrEqual(0);
  await shot(page, 'prospect-skipped');
  await agent(page.request, 'start', { person_id: g.id, cue: g.cues[0].kind });
  await expect(list.getByRole('listitem').filter({ hasText: g.name })).toContainText('Researching', { timeout: 15_000 });
});
