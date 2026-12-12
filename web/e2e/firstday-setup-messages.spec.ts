import { Page, expect, test } from '@playwright/test';
import { phone, shot, unique } from './kit';

// What a second first-day Admin from Salesforce ran into in Setup: a message that says what
// happened, buttons that stay where they are while a panel's body changes, a flow that makes a
// task for the record's owner and builds its condition by pressing, a custom object's fields on
// its form and in its list, a merge that says which record remains, marks that say what they
// are, and Salesforce's words finding what does their job here.

const panel = (page: Page) => page.locator('app-field-panel');
const shots = 'fd2';

test('a picklist value saved says Saved once, and closing after says nothing was lost', async ({ page }) => {
  await page.goto('/setup/objects/lead?tab=fields&field=source');
  const values = panel(page).locator('.vals input.v');
  await expect(values.first()).toBeVisible();
  const before = await values.count();
  await panel(page).getByRole('button', { name: 'Value', exact: true }).click();
  await expect(values).toHaveCount(before + 1);
  const word = unique('Trade show');
  await values.last().fill(word);
  await panel(page).getByRole('button', { name: 'Save' }).click();
  await expect(page.getByText(/Saved .Lead source./)).toBeVisible();
  await expect(values.last()).toHaveValue(word);
  await shot(page, `${shots}-picklist-saved`, false);
  await panel(page).getByRole('button', { name: 'Close' }).click();
  await expect(panel(page)).toHaveCount(0);
  await expect(page.getByText(/Closed without/)).toHaveCount(0);
  const source = (await (await page.request.get('/api/catalog')).json()).objects.find((o: { name: string }) => o.name === 'lead').fields.find((f: { name: string }) => f.name === 'source');
  expect(source.values.map((v: { label: string }) => v.label)).toContain(word);
  await page.request.patch('/api/setup/fields/lead/source', { data: { values: source.values.filter((v: { label: string }) => v.label !== word) } });
});

test('a new object’s Make it stays where it was when a number is chosen, and the number starts with the name’s initials', async ({ page }) => {
  await page.goto('/setup/objects?new=1');
  const dialog = page.getByRole('dialog');
  await dialog.getByRole('textbox', { name: 'One is a' }).fill('Site visit');
  const make = dialog.getByRole('button', { name: 'Make it' });
  await dialog.evaluate(el => Promise.all(el.getAnimations({ subtree: true }).map(a => a.finished)));
  const at = await make.boundingBox();
  await dialog.getByRole('radio', { name: 'A number' }).click();
  await expect(dialog.getByRole('textbox', { name: 'Number format' })).toHaveValue('SV-{0000}');
  expect(await make.boundingBox()).toEqual(at);
  await shot(page, `${shots}-object-number`, false);
  await dialog.getByRole('radio', { name: 'A name' }).click();
  expect(await make.boundingBox()).toEqual(at);
  await page.keyboard.press('Escape');
});

test('a flow’s Add a step is pressed where it stood, the condition’s help staying as the box is left', async ({ page }) => {
  await page.goto('/setup/flows/new');
  const when = page.locator('.fw-step').first().locator('.fw-line');
  if ((await when.getAttribute('aria-expanded')) !== 'true') await when.click();
  await page.getByRole('combobox', { name: 'About' }).selectOption({ label: 'Opportunities' });
  await page.getByRole('button', { name: 'Only if' }).click();
  const cond = page.getByRole('textbox', { name: 'If', exact: true });
  await cond.fill('Amount > 50000');
  await expect(page.locator('.fx-help')).toBeVisible();
  await page.getByRole('button', { name: 'Add a step' }).click();
  await expect(page.getByRole('menuitem', { name: 'Tell someone' })).toBeVisible();
  await expect(page.locator('.fx-help')).toBeVisible();
});

test('a merge says which record remains, shows each value’s other side even when empty, and its toast names the name it will have', async ({ page }) => {
  await page.goto('/duplicates');
  await page.getByRole('button', { name: /^Accounts/ }).click();
  const names = page.locator('.sp-name');
  if (phone()) {
    for (let i = 0; i < 6 && !(await names.allInnerTexts()).some(n => n.startsWith('Wren')); i++) await page.getByRole('button', { name: 'Next pair' }).click();
  } else await page.locator('.dq-row', { hasText: 'Wren' }).click();
  await expect(names.first()).toContainText('Wren');
  const says = page.locator('.sp-says');
  await expect(says).toContainText('goes into record');
  await expect(page.locator('.sp-h.stays .sp-stay')).toHaveText('This one stays');
  const result = page.getByRole('region', { name: 'As it will be' });
  const name = result.locator('dl>div').filter({ has: page.locator('dt', { hasText: 'Account name' }) });
  const preview = (await name.locator('.sp-a .sp-x').innerText()).trim();
  // A value whose other side is empty still shows that side, a press to take.
  const empty = result.locator('.sp-lost', { hasText: 'Empty' }).first();
  await expect(empty).toBeVisible();
  await expect(empty).toContainText('Take this one');
  // Even where the other is blank, the value that stays shows the blank beside it.
  await expect(result.locator('dl>div').filter({ hasText: 'Phone' }).locator('.sp-lost')).toContainText('Empty');
  await shot(page, `${shots}-merge-says`);
  // The merge is answered here, so the demo's pairs stay as they were for the tests after.
  await page.route('**/api/same/merge', r => r.fulfill({ json: { merge_id: 0, keep_id: 0 } }));
  await page.getByRole('button', { name: /^Merge/ }).first().click();
  await page.getByRole('button', { name: /^Keep .+ into it/ }).click();
  await expect(page.getByText(/^Merged into/)).toHaveText(`Merged into “${preview}”`);
});

test('the Audit trail card on Setup’s home opens the audit trail', async ({ page }) => {
  await page.goto('/setup');
  const card = page.locator('section', { has: page.getByRole('heading', { name: /Audit trail/ }) });
  await expect(card.locator('.su-au li').first()).toBeVisible();
  // Pressed once every tile has come in, so the card is where the press lands: the tiles that
  // come later push it down while they draw.
  await expect(page.locator('.su-t [role=status]')).toHaveCount(0);
  await expect(page.locator('app-setup-same-tile .su-n')).toBeVisible();
  await expect(page.locator('app-setup-support-tiles .su-t').first()).toBeVisible();
  // A press on the card's body, its last change, opens the page.
  await card.locator('.su-au li').first().click({ force: true });
  await expect(page).toHaveURL(/\/setup\/audit$/);
  await page.goto('/setup');
  await card.getByRole('link', { name: 'Audit trail' }).click();
  await expect(page).toHaveURL(/\/setup\/audit$/);
});

test('marks say what they are: Access’s cells and teams, the audit trail’s faces, the duplicate rules’ squares, support mail’s held, a chart’s kind', async ({ page }) => {
  await page.goto('/setup/access');
  if (!phone()) {
    const cell = page.locator('.acc-t td:not(.c-admin) .lvb').first();
    await expect(cell).toHaveAttribute('title', /see|nothing|create|everything/i);
    await expect(page.locator('.who-tm').first()).toBeVisible();
    await shot(page, `${shots}-access-marks`);
  } else {
    await page.getByRole('tab', { name: 'Sales' }).click();
    await expect(page.locator('.acc-p .lvb').first()).toHaveAttribute('title', /.+/);
    await shot(page, `${shots}-access-marks`);
  }
  await page.goto('/setup/audit');
  await expect(page.locator('.au-who')).toContainText('By');
  await shot(page, `${shots}-audit-by`, false);
  await page.goto('/setup');
  await expect(page.locator('.sst-k')).toContainText('Asks a person');
  await expect(page.getByText(/held for you to look at/)).toBeVisible();
  await page.locator('.sst-k').scrollIntoViewIfNeeded();
  await shot(page, `${shots}-home-marks`);
  const reports = await (await page.request.get('/api/reports')).json();
  const any = (reports.reports ?? reports)[0];
  await page.goto(`/reports/${any.id}`);
  await expect(page.locator('.rp-kname').first()).not.toBeEmpty();
  await shot(page, `${shots}-report-kind`, false);
});

test('a flow creates a task for the owner or their manager, tied to the record, and its condition can be built by pressing', async ({ page }) => {
  test.setTimeout(90_000);
  await page.goto('/setup/flows/new');
  await page.getByRole('textbox', { name: 'Flow name' }).fill(unique('Big deal in negotiation'));
  const when = page.locator('.fw-step').first().locator('.fw-line');
  if ((await when.getAttribute('aria-expanded')) !== 'true') await when.click();
  await page.getByRole('combobox', { name: 'About' }).selectOption({ label: 'Opportunities' });
  await page.getByRole('button', { name: 'Only if' }).click();
  // The formula box as before, and the same condition by pressing: a field, a test, a value.
  await expect(page.getByRole('textbox', { name: 'If', exact: true })).toBeVisible();
  await page.getByRole('button', { name: 'In words' }).click();
  const ifStep = page.locator('.fw-step.open');
  await ifStep.getByRole('combobox', { name: 'Field 1' }).selectOption({ label: 'Amount' });
  await ifStep.getByRole('combobox', { name: 'What Amount is asked' }).selectOption({ label: 'is over' });
  await ifStep.getByRole('spinbutton', { name: 'The value Amount is compared with' }).fill('50000');
  await shot(page, `${shots}-flow-if-words`, false);
  await ifStep.getByRole('button', { name: 'Write a formula' }).click();
  await expect(page.getByRole('textbox', { name: 'If', exact: true })).toHaveValue('amount > 50000');
  await expect(ifStep.locator('.fok')).toHaveText('Reads well');

  await page.getByRole('button', { name: 'Add a step' }).click();
  await page.getByRole('menuitem', { name: 'Create a task' }).click();
  const step = page.locator('.fw-step.open');
  await expect(step.getByRole('combobox', { name: 'For' })).toHaveValue('owner');
  await expect(step.locator('.fs-tie')).toContainText('Tied to the opportunity that started the flow');
  // Unfinished, the step says what it still needs beside its amber ring.
  await step.locator('.fw-open').click();
  await expect(page.locator('.fw-would.todo')).toHaveText('Say what the task is');
  await shot(page, `${shots}-flow-task-todo`, false);
  await page.locator('.fw-step').filter({ has: page.locator('.fw-would.todo') }).locator('.fw-open').click();
  await step.getByRole('textbox', { name: 'Subject' }).fill('Plan the negotiation for {{Name}}');
  await step.getByRole('combobox', { name: 'For' }).selectOption({ label: 'The owner’s manager' });
  await step.getByRole('spinbutton', { name: 'Due, days after it is made' }).fill('2');
  await expect(step.locator('.fw-line')).toContainText(/Create\s*a task\s*“Plan the negotiation for\s*Opportunity name\s*”\s*for\s*the owner’s manager\s*due\s*in 2 days\s*tied to this opportunity/);
  await shot(page, `${shots}-flow-task`, false);
  await page.getByRole('button', { name: 'Save', exact: true }).click();
  await expect(page).toHaveURL(/\/setup\/flows\/\d+$/);
  const id = Number(page.url().split('/').pop());
  const saved = await (await page.request.get(`/api/setup/flows/${id}`)).json();
  expect(saved.versions[0].criteria).toBe('amount > 50000');
  expect(saved.versions[0].steps[0]).toMatchObject({ do: 'task', manager: true, days: 2, message: 'Plan the negotiation for {{Name}}' });
  await page.request.delete(`/api/setup/flows/${id}`);
});

test('a custom object’s own fields are on its new form and in its list; its tab comes after Reports and Dashboards, which stay put', async ({ page }) => {
  test.setTimeout(60_000);
  const tabs = page.locator('.top-b a.otab:not(.over)');
  await page.goto('/');
  // The objects' tabs come with the catalog, after the bar's own: read them once they are all drawn.
  if (!phone()) await expect(tabs.filter({ hasText: 'Opportunities' })).toBeVisible();
  const before = await tabs.allInnerTexts();
  const made = await (await page.request.post('/api/setup/objects', { data: { label: unique('Site visit'), name_format: 'SV-{0000}', tab: 'sales' } })).json();
  try {
    const names: string[] = [];
    for (const [label, type] of [['Visited on', 'date'], ['Visit notes', 'long_text']]) names.push((await (await page.request.post('/api/setup/fields', { data: { object: made.name, label, type } })).json()).name);
    await page.request.post(`/api/records/${made.name}`, { data: { values: { [names[0]]: '2026-12-01', [names[1]]: 'Walked the kitchen.' } } });
    await page.goto(`/o/${made.name}`);
    if (!phone()) {
      await expect(tabs.filter({ hasText: made.plural_label })).toBeVisible();
      const after = await tabs.allInnerTexts(), d = before.indexOf('Dashboards');
      expect(after.slice(0, d + 1)).toEqual(before.slice(0, d + 1));
      expect(after.indexOf(made.plural_label)).toBeGreaterThan(d);
      await expect(page.locator('main thead')).toContainText(/Visited on[\s\S]*Visit notes/);
    }
    await expect(page.locator('main')).toContainText('Walked the kitchen.');
    await shot(page, `${shots}-custom-list`, false);
    await page.locator('main').getByRole('button', { name: 'New', exact: true }).filter({ visible: true }).first().click();
    const form = page.getByRole('dialog');
    await expect(form.getByLabel('Visited on')).toBeVisible();
    await expect(form.getByLabel('Visit notes')).toBeVisible();
    await shot(page, `${shots}-custom-new`, false);
    await page.keyboard.press('Escape');
  } finally {
    await page.request.delete(`/api/setup/objects/${made.name}`);
  }
});

test('a Salesforce word typed into search leads to what does its job here, with one line saying so', async ({ page }) => {
  await page.goto('/setup');
  if (phone()) await page.getByRole('button', { name: 'Search', exact: true }).click();
  const box = page.getByRole('combobox', { name: /Search everything/ });
  for (const [word, place, says] of [
    ['record type', 'Pipelines', 'Record types: a pipeline'],
    ['master-detail', 'Fields', 'Master-detail: a field of the type Master-detail'],
    ['permission set', 'Access', 'give the person a second role at llocal'],
    ['chatter', 'Home', 'Chatter is not here as a feed'],
    ['sandbox', 'Export', 'Sandboxes are not here yet'],
    ['login history', 'People', 'Sign-in is llocal’s'],
  ]) {
    if (!phone()) await box.click();
    await box.fill(word);
    const first = page.getByRole('option').first();
    await expect(first).toContainText(place);
    await expect(first).toContainText(says);
    if (word === 'record type') await shot(page, `${shots}-search-sf`, false);
  }
  const asks = await (await page.request.post('/api/setup/flows', { data: { name: 'Big discounts need a yes', object: 'opportunity', trigger: 'made', criteria: '', trigger_detail: {}, steps: [{ do: 'ask', owner: true, message: 'May we give this discount?' }] } })).json();
  await box.fill('approval process');
  await page.getByRole('option').first().click();
  await expect(page).toHaveURL(/\/setup\/flows\?only=approvals$/);
  await expect(page.locator('.fwl-only .chip.on')).toContainText('Approvals');
  await expect(page.locator('.fwl li')).toHaveCount(1);
  await expect(page.locator('.fwl')).toContainText('Big discounts need a yes');
  await shot(page, `${shots}-approvals`);
  await page.request.delete(`/api/setup/flows/${asks.id}`);
});

test('a master-detail field is a lookup deleted with what it points at; People says sign-in is llocal’s; the Salesforce pull lists what comes across', async ({ page }) => {
  await page.goto('/setup/objects/opportunity');
  await page.getByRole('button', { name: 'New field' }).filter({ visible: true }).first().click();
  const p = panel(page);
  if (!(await p.getByRole('radio', { name: 'Master-detail' }).isVisible())) await p.getByRole('button', { name: /more$/ }).click();
  await p.getByRole('radio', { name: 'Master-detail' }).click();
  await p.getByRole('textbox', { name: 'Label', exact: true }).fill('Site visit');
  await p.getByRole('combobox', { name: 'Points at' }).selectOption({ label: 'Account' });
  await expect(p.locator('.nf3-md')).toContainText('Master-detail: this record belongs to it');
  await p.locator('.nf3-md').scrollIntoViewIfNeeded();
  await shot(page, `${shots}-master-detail`, false);
  await page.keyboard.press('Escape');
  await page.keyboard.press('Escape');

  await page.goto('/setup/people');
  await expect(page.locator('.pe-sign')).toContainText('Signing in is not the CRM’s');
  await expect(page.locator('.pe-sign a')).toHaveAttribute('target', '_blank');
  await shot(page, `${shots}-people-sign-in`, false);

  await page.goto('/setup/import/from/salesforce');
  const what = page.getByRole('region', { name: 'What comes across' });
  await expect(what.getByRole('listitem')).toHaveCount(10);
  await expect(what).toContainText('Owners, matched to people here by email');
  await expect(what).toContainText('Field history is not moved');
  await shot(page, `${shots}-pull-what`);
});
