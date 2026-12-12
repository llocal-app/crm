import { expect, test } from '@playwright/test';
import type { APIRequestContext, Page, Route } from '@playwright/test';
import { phone, shot as photo } from './kit';

// Prospecting by the rep's own AI agent: Setup's playbook it writes from, and the rep's page,
// where what the agent is doing shows as it happens and nothing goes until the rep sends it.
// The agent's calls are made here as the API the agent's tools are; the screens are driven.

const sideways = (page: Page) => page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
async function shot(page: Page, name: string) {
  if (!phone()) await page.evaluate(() => scrollTo(0, 0));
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

test('Setup’s Prospecting: an Admin writes the playbook, and an agent’s draft waits there for Approve', async ({ page }) => {
  await page.goto('/setup/prospecting');
  await expect(page.getByRole('heading', { level: 1, name: 'Prospecting' })).toBeVisible();
  const save = page.getByRole('button', { name: 'Save' });
  await expect(save).toBeDisabled();
  const box = (label: string) => page.getByLabel(label, { exact: true });
  await box('What you sell').fill(playbook.sells);
  await save.click();
  await expect(page.getByText('Say who it sells to.')).toBeVisible();
  for (const [label, text] of [['Who you sell to', playbook.buyers], ['The problems you solve', playbook.problems], ['Proof points', playbook.proof], ['Tone', playbook.tone], ['Never say', playbook.never]]) {
    await box(label).fill(text);
  }
  await expect(page.locator('.btn.primary:visible')).toHaveCount(1);
  await save.click();
  await expect(page.getByText(/^In use since /)).toBeVisible();
  await expect(save).toBeDisabled();
  expect(await sideways(page)).toBeLessThanOrEqual(0);
  await shot(page, 'prospect-playbook');

  // An agent's draft, as the agent's tool leaves it: it fills the boxes, with the pages it read, and waits.
  await page.route('**/api/prospecting/playbook', async (r: Route) => {
    if (r.request().method() !== 'GET') return r.continue();
    const got = await (await r.fetch()).json();
    got.waiting = { ...got.in_use, id: 99, sells: 'Walk-in coolers and freezers, and their service.', approved_at: undefined, approved_by: undefined, written_through: 'Claude',
      written_at: new Date().toISOString().slice(0, 19) + 'Z', sources: ['https://alderwoodkitchen.example/about', 'https://alderwoodkitchen.example/customers'] };
    await r.fulfill({ json: got });
  });
  await page.reload();
  const waits = page.getByRole('region', { name: 'A draft waits for you' });
  await expect(waits).toContainText('Your agent drafted this playbook');
  await expect(waits.getByRole('link', { name: /alderwoodkitchen\.example\/customers/ })).toBeVisible();
  await expect(box('What you sell')).toHaveValue('Walk-in coolers and freezers, and their service.');
  await expect(page.getByRole('button', { name: 'Approve' })).toHaveClass(/primary/);
  await expect(page.locator('.btn.primary:visible')).toHaveCount(1);
  expect(await sideways(page)).toBeLessThanOrEqual(0);
  await shot(page, 'prospect-playbook-draft');
  // Approved as the boxes say it, changed or not: in use for every agent.
  await box('Tone').fill('Plain and warm.');
  await page.getByRole('button', { name: 'Approve' }).click();
  await expect(page.getByText('Saved: every agent writes from it now')).toBeVisible();
  await page.unroute('**/api/prospecting/playbook');
  const after = await (await page.request.get('/api/prospecting/playbook')).json();
  expect(after.in_use.tone).toBe('Plain and warm.');
  expect(after.in_use.sells).toBe('Walk-in coolers and freezers, and their service.');
  expect(after.waiting).toBeNull();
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
  if (phone()) {
    await expect(page.getByRole('region', { name: a.name })).toHaveCount(0);
    await list.getByRole('button', { name: new RegExp(a.name) }).click();
  } else {
    await list.getByRole('button', { name: new RegExp(a.name) }).click();
  }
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
  if (phone()) await page.getByRole('button', { name: 'Back', exact: true }).click();
  await expect(chip(/^Waiting for you\s*2$/)).toBeVisible();
  const sentNow = (await (await page.request.get('/api/prospecting')).json()).people.find((p: { name: string }) => p.name === a.name);
  expect(sentNow.state).toBe('sent');
  expect(sentNow.subject).toBe('Two kitchens, one cooler plan');

  // The held one says where it goes; ticked with the other, both go with Send all.
  await chip(/^Waiting for you/).click();
  await list.getByRole('button', { name: new RegExp(b.name) }).click();
  await expect(page.getByRole('region', { name: b.name })).toContainText('First step of New lead follow-up, held until you send');
  if (phone()) await page.getByRole('button', { name: 'Back', exact: true }).click();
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

  // Live: the agent starts on someone while the page is open, and they arrive without a reload.
  if (phone()) await page.getByRole('button', { name: 'Back', exact: true }).click();
  await agent(page.request, 'start', { person_id: g.id, cue: g.cues[0].kind });
  await expect(list.getByRole('listitem').filter({ hasText: g.name })).toContainText('Researching', { timeout: 15_000 });
});

test('Prospecting, nobody worked yet: the line for the agent is the one act', async ({ page }) => {
  // A colleague's page, read by an Admin: theirs, so no line to copy for it.
  await page.goto('/prospecting');
  await page.getByRole('combobox', { name: 'Whose' }).selectOption({ label: 'Sam Idowu' });
  await expect(page.getByText('Nobody’s agent has worked their leads and contacts in the last 30 days.')).toBeVisible();
  await expect(page.getByRole('button', { name: 'Copy for your agent' })).toHaveCount(0);
  // One's own, before the agent's first run.
  await page.route('**/api/prospecting', (r: Route) => r.fulfill({ json: { owner_id: 1, playbook: true, counts: {}, people: [], url: '' } }));
  await page.goto('/prospecting');
  await expect(page.getByText('Your agent’s drafts wait here for you to send.')).toBeVisible();
  const copy = page.getByRole('button', { name: 'Copy for your agent' });
  await expect(copy).toHaveClass(/primary/);
  await expect(page.locator('.btn.primary:visible')).toHaveCount(1);
  expect(await sideways(page)).toBeLessThanOrEqual(0);
  await shot(page, 'prospect-empty');
  await copy.click();
  await expect(page.getByText('Copied. Paste it into your AI agent.')).toBeVisible();
  const line = await page.evaluate(() => navigator.clipboard.readText());
  expect(line).toMatch(/^Use the skill at .*\/skills\/crm-prospecting to work my leads and contacts in the CRM at .* as a prospecting agent: research each, and leave me a short email to send\.$/);
});

test('Bring your agent has prospecting’s card and line, and search finds the page by its other names', async ({ page }) => {
  await page.goto('/setup/agent');
  const card = page.getByRole('region', { name: 'Prospecting' });
  await expect(card).toContainText('Your agent researches your leads and drafts emails you send');
  await card.getByRole('button', { name: 'Copy for your agent' }).click();
  expect(await page.evaluate(() => navigator.clipboard.readText())).toContain('/skills/crm-prospecting to work my leads and contacts');
  await expect(card.getByRole('link', { name: 'The playbook it writes from' })).toHaveAttribute('href', '/setup/prospecting');
  for (const typed of ['Agentforce SDR', 'breeze', 'AI SDR']) {
    const got = await (await page.request.get(`/api/search?q=${encodeURIComponent(typed)}`)).json();
    expect(got.go.some((p: { kind: string; name: string }) => p.kind === 'page' && p.name === 'prospecting'), typed).toBeTruthy();
  }
});
