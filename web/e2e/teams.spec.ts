import { APIRequestContext, Browser, BrowserContext, Page, expect, test } from '@playwright/test';
import { clear, flat, frozen, phone, shot } from './kit';

// Queues per team, skills and routing, as an agent and an Admin from Zendesk or Salesforce meet
// them: the queue narrows to one team and remembers it; a case nobody has is taken in one press,
// with Undo, and a take lost to someone sooner says who; Setup's Skills holds the kinds of skill,
// who holds each and the rules that give cases theirs; and a case nobody can take yet waits in its
// team's queue saying what for. What a test makes is taken away when it ends.

frozen();

const base = () => test.info().project.use.baseURL!;
const LUIS = 3, KAI = 5;
const as = (context: BrowserContext, who: number) => context.addCookies([{ name: 'llocal_dev_as', value: String(who), url: base() }]);
let admin: APIRequestContext;
const own: number[] = [], flows: number[] = [], rules: number[] = [];
const teams: Record<string, number> = {};
async function maya(browser: Browser) {
  admin = (await browser.newContext({ baseURL: base() })).request;
  for (const t of (await admin.get('/api/records/team?fields=name&limit=50').then(r => r.json())).records) teams[t.name] = t.id;
}
/** A request as someone: what they would do from their own browser. */
async function person(browser: Browser, who: number) {
  const c = await browser.newContext({ baseURL: base() });
  await as(c, who);
  return c.request;
}
/** A case Tier 1 holds with nobody on it yet. */
async function waiting(subject: string, more: Record<string, unknown> = {}) {
  const kase = await admin.post('/api/records/case', { data: { values: { subject, origin: 'Phone', owner_id: null, owner_team_id: teams['Tier 1'], ...more } } }).then(r => r.json());
  own.push(kase.id);
  return kase;
}
const row = (page: Page, subject: string) => (phone() ? page.locator('.dq-rows li', { hasText: subject }) : page.locator('.dq tbody tr', { hasText: subject }));
test.afterEach(async () => {
  for (const id of flows.splice(0)) await admin.delete(`/api/setup/flows/${id}`);
  for (const id of rules.splice(0)) await admin.delete(`/api/setup/routing/rules/${id}`);
  for (const id of own.splice(0)) await admin.delete(`/api/records/case/${id}`);
});

test('the queue narrows to a team, the person’s own first with each one’s open cases, and remembers it', async ({ page, context, browser }) => {
  await maya(browser);
  await waiting('Combi oven door won’t latch');
  await as(context, LUIS);
  await page.goto('/o/case?view=unassigned');
  const pick = page.getByRole('button', { name: /^Queue: / });
  await expect(pick).toContainText('All teams');
  await pick.click();
  const menu = page.locator('.cpop.dq-teams');
  await expect(menu).toBeVisible();
  const items = menu.getByRole('menuitemradio');
  await expect(items.first()).toContainText('All teams');
  // Luis's own team first, after every team's; each says how many open cases it holds.
  await expect(items.nth(1)).toContainText('Tier 1');
  await expect(items.nth(1).locator('.count')).toHaveText(/^\d+$/);
  await clear(page, pick);
  await shot(page, 'teams-switcher', false);
  await items.nth(1).click();
  await expect(pick).toContainText('Tier 1');
  await expect(row(page, 'Combi oven door won’t latch')).toBeVisible();
  await flat(page);
  await shot(page, 'teams-queue-tier1');
  // Remembered for him: the queue opens on Tier 1 again, and so do its counts.
  await page.reload();
  await expect(page.getByRole('button', { name: /^Queue: / })).toContainText('Tier 1');
  await page.getByRole('button', { name: /^Queue: / }).click();
  await page.locator('.cpop.dq-teams').getByRole('menuitemradio').first().click();
  await expect(page.getByRole('button', { name: /^Queue: / })).toContainText('All teams');
});

test('Take makes a case the person’s in one press, Undo gives it back, and a take lost to someone sooner says who', async ({ page, context, browser }) => {
  await maya(browser);
  const ice = await waiting('Ice machine makes no ice');
  const lost = await waiting('Prep sink drain is slow');
  await as(context, LUIS);
  // What changes elsewhere reaches the page a moment later; here it never does, so the take that lands first is Kai's.
  await page.route('**/api/events', r => r.abort());
  await page.goto('/o/case?view=unassigned');
  await row(page, 'Ice machine makes no ice').getByRole('button', { name: 'Take' }).click();
  const toast = page.locator('.toast');
  await expect(toast).toContainText('You took #');
  await shot(page, 'teams-take-undo', !phone(), true);
  expect((await admin.get(`/api/records/case/${ice.id}`).then(r => r.json()))['owner_id.name']).toBe('Luis Ortega');
  await toast.getByRole('button', { name: 'Undo' }).click();
  await expect.poll(async () => (await admin.get(`/api/records/case/${ice.id}`).then(r => r.json()))['owner_id']).toBeNull();
  await expect(row(page, 'Ice machine makes no ice').getByRole('button', { name: 'Take' })).toBeVisible();
  // Kai takes the other a moment before Luis presses Take: Luis is told it is Kai's.
  await expect(row(page, 'Prep sink drain is slow').getByRole('button', { name: 'Take' })).toBeVisible();
  expect((await (await person(browser, KAI)).post(`/api/records/case/${lost.id}/take`)).ok()).toBe(true);
  await row(page, 'Prep sink drain is slow').getByRole('button', { name: 'Take' }).click();
  await expect(page.locator('.toast')).toContainText('Kai Wen took it a moment ago.');
  await shot(page, 'teams-take-lost', !phone(), true);
  await expect(row(page, 'Prep sink drain is slow').getByRole('button', { name: 'Take' })).toHaveCount(0);
  // On the case itself too, with Undo.
  await page.goto(`/o/case/${ice.id}`);
  await page.locator('.cs-sub').getByRole('button', { name: 'Take' }).click();
  await expect(page.locator('.toast')).toContainText('You took #');
  await expect(page.locator('.cs-sub')).toContainText('Luis Ortega');
});

test('Setup’s Skills: kinds of skill, who holds each by a tick, and a routing rule built as a flow’s If is', async ({ page, browser }) => {
  await maya(browser);
  await page.goto('/setup/skills');
  const language = page.locator('.sk-k').filter({ has: page.getByRole('textbox', { name: 'Name of the kind Language' }) });
  await expect(language).toContainText('Spanish');
  await expect(page.locator('.sk-k')).toHaveCount(2);
  await expect(page.locator('.sk-r', { hasText: 'Written in Spanish' })).toContainText('needs');
  await flat(page);
  await shot(page, 'teams-skills');
  // A skill opens to who holds it, as ticks; Kai is given Spanish too, and the page says two hold it.
  const spanish = language.getByRole('button', { name: /^Spanish:/ });
  await spanish.click();
  const pop = page.locator('.cpop.sk-pop');
  await expect(pop.getByRole('checkbox', { name: 'Luis Ortega' })).toBeChecked();
  await pop.getByRole('checkbox', { name: 'Kai Wen' }).check();
  await clear(page, spanish);
  await shot(page, 'teams-skill-open', false);
  await pop.getByRole('button', { name: 'Save' }).click();
  await expect(spanish).toContainText('2 people');
  // A rule: urgent cases need Ice machines, wanted for 30 minutes.
  await page.getByRole('button', { name: 'New rule' }).click();
  const editor = page.locator('form.sk-ed');
  await editor.getByLabel('Name', { exact: true }).fill('Urgent ice machines');
  await editor.getByRole('combobox', { name: 'Field 1' }).selectOption({ label: 'Priority' });
  await editor.getByRole('combobox', { name: 'The value Priority is compared with' }).selectOption('Urgent');
  await editor.getByRole('combobox', { name: 'Add a skill it needs' }).selectOption({ label: 'Ice machines' });
  await editor.getByRole('radio', { name: 'For a while' }).click();
  await shot(page, 'teams-rule');
  await editor.getByRole('button', { name: 'Save' }).click();
  const rule = page.locator('.sk-r', { hasText: 'Urgent ice machines' });
  await expect(rule).toContainText('Ice machines');
  await expect(rule).toContainText('for 30 minutes');
  for (const r of (await admin.get('/api/setup/routing').then(r => r.json())).rules) if (r.name === 'Urgent ice machines') rules.push(r.id);
  // Kai is put back as the seed had him.
  const k = (await admin.get('/api/setup/routing').then(r => r.json())).skills.flatMap((x: any) => x.skills).find((x: any) => x.name === 'Spanish');
  await admin.patch(`/api/setup/skills/${k.id}`, { data: { name: 'Spanish', people: k.people.filter((p: number) => p !== KAI + 1) } });
});

test('a case nobody here can take waits in its team’s queue saying what for, and its history says so', async ({ page, context, browser }) => {
  await maya(browser);
  const luis = await person(browser, LUIS);
  // Luis, who alone speaks Spanish, is away; a flow gives Tier 1's new cases out in turn.
  await luis.patch('/api/me/settings', { data: { is_away: true } });
  const flow = await admin.post('/api/setup/flows', { data: { name: 'Give out Tier 1’s cases', object: 'case', trigger: 'made', criteria: '', trigger_detail: {}, steps: [{ do: 'assign', round: teams['Tier 1'] }] } }).then(r => r.json());
  flows.push(flow.id);
  await admin.post(`/api/setup/flows/${flow.id}/switch`, { data: { on: true } });
  try {
    const hola = await waiting('Hola, la máquina de hielo no funciona');
    for (let i = 0; i < 20 && (await (await admin.post('/api/work', { data: {} })).json()).more; i++);
    await expect.poll(async () => (await admin.get(`/api/cases/${hola.id}/routing`).then(r => r.json())).waits?.waits).toBe('skills');
    await as(context, KAI);
    await page.goto(`/o/case/${hola.id}`);
    const head = page.locator('.cs-sub');
    await expect(head.locator('.cs-waits')).toHaveText('Waits for Spanish');
    await expect(head.getByRole('button', { name: /^Skills it needs: Spanish/ })).toBeVisible();
    // Its history says it waits, in which team and for what.
    await expect(page.locator('.cs-ev', { hasText: 'Waits in Tier 1 for Spanish' })).toBeVisible();
    await shot(page, 'teams-waiting-case');
    // A skill added by hand, from its chips.
    await head.getByRole('button', { name: /^Skills it needs/ }).click();
    const skills = page.locator('.cpop.cs-skillp');
    await skills.getByRole('menuitemcheckbox', { name: 'Ice machines' }).click();
    await expect(skills.getByRole('menuitemcheckbox', { name: 'Ice machines' })).toHaveAttribute('aria-checked', 'true');
    await shot(page, 'teams-case-skills', false);
    await page.keyboard.press('Escape');
    await expect(head).toContainText('Ice machines');
    // On the queue, the row says what it waits for, and Take is there.
    await page.goto('/o/case?view=unassigned');
    await expect(row(page, 'Hola, la máquina')).toContainText('Waits for Spanish');
    await flat(page);
    await shot(page, 'teams-waiting-row');
  } finally {
    await luis.patch('/api/me/settings', { data: { is_away: false } });
  }
});

test('a team’s task is taken from My team’s, and Access lets a team hold tasks', async ({ page, context, browser }) => {
  await maya(browser);
  const tier1 = (await admin.get('/api/setup/access').then(r => r.json())).teams.find((x: any) => x.name === 'Tier 1');
  await admin.patch(`/api/setup/access/teams/${tier1.id}`, { data: { objects: [...tier1.objects, 'task'] } });
  // Due in two days: upcoming, whatever the hour and the company's zone.
  const due = new Date((Date.parse(process.env['CRM_CLOCK'] ?? '') || Date.now()) + 2 * 86_400_000).toISOString().slice(0, 10);
  const task = await admin.post('/api/records/task', { data: { values: { subject: 'Ring the Copper Kettle about the ice bin', due_date: due, owner_id: null, owner_team_id: tier1.id } } }).then(r => r.json());
  try {
    await page.goto('/setup/access');
    const holds = page.getByRole('region', { name: 'Teams that can own records' });
    await expect(holds.getByRole('switch', { name: 'Tier 1 can own tasks' })).toBeChecked();
    await holds.scrollIntoViewIfNeeded();
    await shot(page, 'teams-access-tasks', false);
    await as(context, LUIS);
    await page.goto('/tasks?whose=team&view=upcoming');
    const line = page.locator('.tk-row', { hasText: 'Ring the Copper Kettle' });
    await expect(line.getByRole('button', { name: 'Take' })).toBeVisible();
    await shot(page, 'teams-task-team');
    await line.getByRole('button', { name: 'Take' }).click();
    await expect(page.locator('.toast')).toContainText('You took Ring the Copper Kettle about the ice bin');
    await shot(page, 'teams-task-take', !phone(), true);
    expect((await admin.get(`/api/records/task/${task.id}`).then(r => r.json()))['owner_id.name']).toBe('Luis Ortega');
  } finally {
    await admin.delete(`/api/records/task/${task.id}`);
    await admin.patch(`/api/setup/access/teams/${tier1.id}`, { data: { objects: tier1.objects } });
  }
});

test('a person’s skills and most open cases on their page, and a flow’s Assign in turn or to fewest open', async ({ page, browser }) => {
  await maya(browser);
  await page.goto(`/setup/people/${KAI + 1}`);
  const card = page.getByRole('region', { name: 'Cases given to Kai' });
  await expect(card).toContainText('Ovens & ranges');
  await expect(card.getByLabel('Most open cases at once')).toHaveValue('8');
  await card.scrollIntoViewIfNeeded();
  await shot(page, 'teams-person');
  const skills = (await admin.get('/api/routing/skills').then(r => r.json())).flatMap((k: any) => k.skills);
  const flow = await admin.post('/api/setup/flows', { data: { name: 'Least busy in Tier 1', object: 'case', trigger: 'made', criteria: '', trigger_detail: {},
    steps: [{ do: 'skills', skills: [skills.find((x: any) => x.name === 'English').id] }, { do: 'assign', round: teams['Tier 1'], how: 'fewest' }] } }).then(r => r.json());
  flows.push(flow.id);
  await page.goto(`/setup/flows/${flow.id}`);
  const assign = page.getByRole('button', { name: 'Step 2: Assign' });
  await expect(assign).toContainText('it to whoever in');
  await expect(page.getByRole('button', { name: 'Step 1: Needs' })).toContainText('English');
  await assign.click();
  await expect(page.getByRole('radio', { name: 'Fewest open' })).toHaveAttribute('aria-checked', 'true');
  await shot(page, 'teams-flow-assign');
});
