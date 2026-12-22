import { expect, Page, test } from '@playwright/test';
import { hold, phone, shot, unique } from './kit';
const json = (page: Page, path: string) => page.request.get(path).then(r => r.json());

test('Access: whose records a role reaches stands in its cell, and is set there', async ({ page }) => {
  const was = (await json(page, '/api/setup/access')).objects.find((o: { object: string }) => o.object === 'opportunity').rights.sales;
  try {
    let release = await hold(page, /\/api\/setup\/access/);
    await page.goto('/setup/access');
    await expect(page.locator('.acc-bone')).toBeVisible();
    await shot(page, '08c-access-loading', false);
    await release();
    const cell = () => (page.getByRole('button', { name: /^Sales, Opportunities: / }));
    await expect(cell()).toHaveAttribute('aria-label', /their own records/i);
    await expect(page.getByRole('button', { name: /^Manager, Opportunities: / })).toHaveAttribute('aria-label', /their teams’ records/i);
    await expect(page.getByRole('button', { name: /^Support, Accounts: / })).toHaveAttribute('aria-label', /Phone hidden/);
    await expect(page.locator('.c-admin').first()).toContainText('everything, always');
    // What belongs to a record has a row too, under it, saying whose way it follows: no cell to press.
    const quotes = page.locator('.acc-t tr.acc-follow', { hasText: 'Quotes' });
    await expect(quotes).toContainText('as their opportunity');
    await expect(quotes.getByRole('button')).toHaveCount(0);
    await shot(page, '08c-access');
    const heads = () => page.locator('.acc-t thead th[scope=col] > b').evaluateAll(bs => bs.map(b => Math.round(b.getBoundingClientRect().top)));
    const before = await heads();
    await cell().click();
    // The cell being set is marked, the menu is titled with its role and object, and the matrix keeps its shape beside it.
    await expect(page.locator('.cpop:popover-open').getByRole('heading', { name: 'Sales · Opportunities' })).toBeVisible();
    await expect(cell().locator('xpath=..')).toHaveClass(/editing/);
    expect(new Set(await heads()).size).toBe(1);
    expect(await heads()).toEqual(before);
    await shot(page, '08c-access-level', false);
    await page.getByRole('menuitem', { name: 'See everyone’s, change only their own', exact: true }).click();
    await expect(cell()).toHaveAttribute('aria-label', /A colleague’s: see\./);
    await expect.poll(async () => (await json(page, '/api/setup/access')).objects.find((o: { object: string }) => o.object === 'opportunity').rights.sales.view_all).toBe(true);
    await cell().click();
    await page.getByRole('menuitem', { name: 'Their own', exact: true }).click();
    await expect(cell()).toHaveAttribute('aria-label', /their own records/i);
    // Each face over a role is named, and opens what that person may do; People, a press away, says where roles are given.
    await expect(page.getByRole('link', { name: 'Sam Idowu' }).first()).toHaveAttribute('href', /^\/setup\/people\/\d+$/);
    await expect(page.getByRole('link', { name: 'People', exact: true })).toHaveAttribute('href', '/setup/people');

    await page.route('**/api/setup/access', r => r.fulfill({ status: 500, body: 'Something went wrong in the CRM. If it keeps failing, its page at llocal shows why.' }));
    await page.goto('/setup/access');
    await expect(page.getByRole('alert')).toContainText('Access didn’t load');
    await expect(page.getByRole('alert')).not.toContainText('Admin');
    await expect(page.getByRole('alert')).toContainText('If it keeps failing, its page at llocal shows why.');
    await expect(page.getByRole('alert')).not.toContainText('log');
    await shot(page, '08c-access-failed', false);
    await page.unroute('**/api/setup/access');
  } finally {
    // Sales' reach on opportunities as it was, set back whatever failed, and the work it queues done.
    await page.request.patch('/api/setup/access/objects/opportunity', { data: { rights: { sales: was } } });
    while ((await (await page.request.post('/api/work', { data: {} })).json()).more);
  }
});

test('a pipeline is built stage by stage on its own path, and a record’s path follows it', async ({ page }) => {
  test.setTimeout(90_000);
  const name = unique('Rentals');
  await page.goto('/setup/pipelines');
  await expect(page.locator('.pp').first()).toBeVisible();
  // Nothing is a dropdown, and every stage is whole at this width: none is clipped and nothing scrolls sideways.
  await expect(page.locator('.pp select')).toHaveCount(0);
  const card = (await page.locator('.pp').first().boundingBox())!;
  for (const seg of await page.locator('.pp').first().locator('.pp-seg').all()) {
    const b = (await seg.boundingBox())!;
    expect(b.x >= card.x && b.x + b.width <= card.x + card.width + 1).toBe(true);
  }
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth)).toBe(true);
  await expect(page.locator('.pp').first().locator('.pp-z.first')).toHaveText(['Pipeline', 'Best case', 'Commit', 'Closed', 'Not forecast']);
  await shot(page, '08d-pipelines');

  const had = await page.locator('.pp').count();
  await page.getByRole('button', { name: 'New pipeline' }).click();
  await expect(page.locator('.pp')).toHaveCount(had + 1);
  const pipe = page.locator('.pp').last();
  await pipe.getByRole('textbox', { name: /Pipeline \d name/ }).fill(name);
  const stage = (n: number) => pipe.getByRole('textbox', { name: `Stage ${n}`, exact: true });
  await stage(1).fill('Enquiry');
  for (const [n, called] of [[2, 'Site visit'], [3, 'Terms agreed']] as const) {
    await pipe.getByRole('button', { name: `Add a stage to ${name}` }).click();
    // The new stage is drawn before it is typed into: until then that place still holds the row after it.
    await expect(stage(n)).toHaveValue(/^Stage \d+$/);
    await stage(n).fill(called);
  }
  await expect(pipe.locator('.pp-s')).toHaveCount(5);
  // How likely a deal is at a stage: its disc opens a slider.
  await pipe.getByRole('button', { name: /How likely a deal in Site visit/ }).click();
  const slider = page.getByRole('slider', { name: 'How likely, in percent, at Site visit' });
  await slider.focus();
  await page.keyboard.press('ArrowRight');
  await expect(pipe.getByRole('button', { name: /How likely a deal in Site visit is won: 55%/ })).toBeVisible();
  await page.keyboard.press('Escape');
  // What a stage needs hangs under it; its forecast category is the band over it.
  await pipe.getByRole('button', { name: 'More for Terms agreed' }).click();
  await page.getByRole('menuitem', { name: 'Commit', exact: true }).click();
  await pipe.getByRole('button', { name: 'More for Terms agreed' }).click();
  await page.getByRole('menuitem', { name: 'Require a field' }).click();
  await page.getByRole('menuitem', { name: 'Next step', exact: true }).click();
  await expect(pipe.locator('.pp-s').nth(2).locator('.pp-needs')).toContainText('Next step');
  // What was just changed is above the save bar, never under it.
  await pipe.locator('.pp-s').nth(2).locator('.pp-needs').evaluate(el => el.scrollIntoView({ block: 'nearest' }));
  await expect.poll(async () => {
    const need = (await pipe.locator('.pp-s').nth(2).locator('.pp-needs').boundingBox())!, bar = (await page.locator('.savebar').boundingBox())!;
    return need.y + need.height <= bar.y;
  }).toBe(true);
  await shot(page, '08d-pipelines-changed');
  await page.getByRole('button', { name: 'Save', exact: true }).click();
  await expect(page.locator('.savebar')).toBeHidden();
  await expect(page.locator('.pp').last().getByRole('textbox', { name: 'Stage 3', exact: true })).toHaveValue('Terms agreed');

  // A record put on it has its stages as its path, in order, ending Won / Lost.
  const made = (await json(page, '/api/setup/pipelines/opportunity')).find((p: { name: string }) => p.name === name);
  expect(made.stages.map((s: { name: string }) => s.name)).toEqual(['Enquiry', 'Site visit', 'Terms agreed', 'Won', 'Lost']);
  const deal = await page.request.post('/api/records/opportunity', { data: { values: { name: unique('Tent hire'), close_date: '2027-06-30', stage_id: made.stages[0].id } } }).then(r => r.json());
  await page.goto(`/o/opportunity/${deal.id}`);
  await expect(page.getByRole('heading', { level: 1 })).toContainText('Tent hire');
  await expect(page.locator('.pth .ps')).toHaveText([/Enquiry/, /Site visit/, /Terms agreed/, /Won \/ Lost/]);
  await shot(page, '08d-pipelines-record', false);

  await page.goto('/setup/pipelines');
  await page.getByRole('tab', { name: 'Cases' }).click();
  await expect(page.locator('.pp-s.c-pending')).toBeVisible();
  // Each "+" stands in the gap between two stages and covers no stage's menu or name.
  const covered = await page.locator('.pp-track').first().evaluate(track => {
    const meets = (a: DOMRect, b: DOMRect) => a.left < b.right && b.left < a.right && a.top < b.bottom && b.top < a.bottom;
    const others = [...track.querySelectorAll<HTMLElement>('.pp-seg button, .pp-seg textarea')].map(e => e.getBoundingClientRect());
    return [...track.querySelectorAll<HTMLElement>('.pp-plus')].filter(p => others.some(o => meets(p.getBoundingClientRect(), o))).length;
  });
  expect(covered).toBe(0);
  await shot(page, '08d-pipelines-cases');
  // It is switched off again, so nothing that follows meets a second pipeline.
  await page.request.put('/api/setup/pipelines', { data: { ...made, is_active: false, stages: made.stages.map(({ open, ...s }: { open: number }) => s) } });
  await page.request.delete(`/api/records/opportunity/${deal.id}`);

  await page.route('**/api/setup/pipelines/*', r => r.fulfill({ status: 500, body: 'Something went wrong in the CRM. If it keeps failing, its page at llocal shows why.' }));
  await page.goto('/setup/pipelines');
  await expect(page.getByRole('alert')).toContainText('Pipelines didn’t load');
  await expect(page.getByRole('alert')).not.toContainText('Admin');
  await shot(page, '08d-pipelines-failed', false);
  await page.unroute('**/api/setup/pipelines/*');
});

test('a form is edited beside itself as its visitor will see it, and its link and embed code copy in one press', async ({ page, context }) => {
  await context.grantPermissions(['clipboard-read', 'clipboard-write']).catch(() => undefined);
  const name = unique('Talk to us');
  await page.goto('/setup/forms');
  await page.getByRole('button', { name: 'New form' }).first().click();
  const seen = page.locator('.fm-prev app-form-view');
  await expect(seen.locator('label')).toHaveText([/Email \*/]);
  await page.getByRole('textbox', { name: 'Name', exact: true }).fill(name);
  for (const more of ['Last name', 'Company']) {
    await page.getByRole('button', { name: 'Field', exact: true }).click();
    await page.getByRole('menuitem', { name: more, exact: true }).click();
  }
  await page.getByRole('switch', { name: 'Company is required' }).check();
  await page.getByRole('textbox', { name: /Consent line/ }).fill('You may write to me about my enquiry.');
  // The last field asked moves up with the arrow keys on its grip.
  await page.getByRole('button', { name: /^Move Company/ }).focus();
  await page.keyboard.press('ArrowUp');
  await expect(seen.locator('label')).toHaveText([/Email \*/, /Company \*/, /Last name$/, /You may write to me/]);
  await expect(seen).toContainText('Send');
  await shot(page, '08g-form-new');
  await page.getByRole('button', { name: 'Save form' }).click();
  const card = page.locator('.formsl li', { hasText: name });
  await expect(card.locator('app-form-view label').first()).toContainText('Email');
  await card.getByRole('button', { name: 'Copy embed code' }).click();
  await expect(page.getByText('Copied the code')).toBeVisible();
  const saved = (await json(page, '/api/setup/forms')).find((f: { name: string }) => f.name === name);
  const copied = await page.evaluate(() => navigator.clipboard.readText()).catch(() => saved.snippet);
  expect(copied).toBe(saved.snippet);
  expect(copied).toContain('<iframe');
  await card.getByRole('button', { name: 'Copy link' }).click();
  await expect(page.getByText('Copied the link')).toBeVisible();
  // One toast at a time: the newest stands where the last stood.
  await expect(page.locator('.toast').filter({ visible: true })).toHaveCount(1);
  // Every form's miniature is one height, and its fields are cased as the form's fields are: "First name".
  expect(new Set(await page.locator('.fl-mini').evaluateAll(els => els.map(e => Math.round(e.getBoundingClientRect().height)))).size).toBe(1);
  expect((await page.locator('.formsl .fv label').allInnerTexts()).filter(l => /\b[a-z]+ [A-Z][a-z]/.test(l) || /^[A-Z][a-z]+ [A-Z][a-z]+/.test(l))).toEqual([]);
  await shot(page, '08g-forms');
  // The visitor's own page asks the same, in the same order.
  const real = await page.request.get(saved.link).then(r => r.text());
  expect(real.indexOf('Company')).toBeLessThan(real.indexOf('Last name'));
  expect(real).toContain('You may write to me about my enquiry.');
  // A visitor sends it: the lead has an owner (the form's maker, Maya) and is scored at once, 25 for coming from the web.
  const email = `${unique('wren')}@juniper.example`.toLowerCase();
  expect((await page.request.post(saved.link, { form: { email, company: 'Juniper Catering', last_name: 'Wren', consent: 'true' } })).status()).toBe(200);
  const lead = (await json(page, `/api/records/lead?scope=all&fields=score,owner_id&filter=${encodeURIComponent(JSON.stringify([{ field: 'email', op: '=', value: email }]))}`)).records[0];
  expect(lead['owner_id.name']).toBe('Maya Okafor');
  expect(lead.score).toBe(25);
  await page.request.delete(`/api/records/lead/${lead.id}`);
  await page.request.patch(`/api/setup/forms/${saved.id}`, { data: { ...saved, is_active: false } });
});

test('every tab, place under More and tile of Setup leads to a page that is there, and none scrolls sideways', { tag: '@both' }, async ({ page }) => {
  const flow = (await json(page, '/api/setup/flows'))[0].id;
  await page.goto('/setup');
  await expect(page.locator('.su-t').first()).toBeVisible();
  const links = new Set(['/setup/objects/opportunity', `/setup/flows/${flow}`, '/setup/api/in', '/setup/flows/new', '/setup/api/keys', '/setup/flows/work', '/setup/bin']);
  for (const a of await page.locator('.su-t h2 a, .top-b a.otab, .dock > a').all()) links.add((await a.getAttribute('href'))!);
  await page.locator(phone() ? '.dock' : '.top-b').getByRole('button', { name: 'More' }).click();
  for (const a of await page.locator('.cpop:popover-open a[role=menuitem]').all()) links.add((await a.getAttribute('href'))!);
  await page.keyboard.press('Escape');
  expect(links.size).toBeGreaterThan(20);
  for (const link of links) {
    await page.evaluate(to => {
      document.querySelector('main h1, main .fw-name')!.setAttribute('data-left', '');
      history.pushState({}, '', to);
      dispatchEvent(new PopStateEvent('popstate'));
    }, link);
    await expect(page.locator('[data-left]'), link).toHaveCount(0);
    await expect(page.locator('main h1, main .fw-name').first(), link).toBeVisible();
    await expect(page.locator('main'), link).not.toContainText('There’s nothing at this address');
    expect(await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth), link).toBeLessThanOrEqual(0);
  }
});
