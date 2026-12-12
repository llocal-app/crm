import { Page, expect, test } from '@playwright/test';
import { phone, shot, unique } from './kit';

// What a third first-day Admin from Salesforce ran into in Setup: a master-detail field that
// stays one, presses that land where they were aimed when a formula box is left, a merge that
// keeps the record that stays as it is and asks before it acts, a dashboard card that names the
// date it counts by, an audit trail and an Access grid that say who and what in words, marks
// that say what they are, and fiscal quarters beside the calendar's.

const panel = (page: Page) => page.locator('app-field-panel');
const shots = 'fd3';

test('a master-detail field stays master-detail: on its panel before and after it is saved, and in the fields list', async ({ page }) => {
  test.setTimeout(60_000);
  const made = await (await page.request.post('/api/setup/objects', { data: { label: unique('Site inspection'), name_format: 'SI-{0000}', tab: 'sales' } })).json();
  try {
    await page.goto(`/setup/objects/${made.name}`);
    await page.getByRole('button', { name: 'New field' }).filter({ visible: true }).first().click();
    const p = panel(page);
    if (!(await p.getByRole('radio', { name: 'Master-detail' }).isVisible())) await p.getByRole('button', { name: /more$/ }).click();
    await p.getByRole('radio', { name: 'Master-detail' }).click();
    await expect(p.locator('.ty-now')).toHaveText('Master-detail');
    await p.getByRole('textbox', { name: 'Label', exact: true }).fill('Account');
    await p.getByRole('combobox', { name: 'Points at' }).selectOption({ label: 'Account' });
    // Its delete rule is what makes it master-detail: said, not a choice a stray press could change.
    await expect(p.locator('.nf3-md')).toContainText('goes to the Recycle Bin with it');
    await expect(p.getByRole('radio', { name: 'Don’t allow it' })).toHaveCount(0);
    await expect(p.getByRole('radio', { name: 'Always' })).toHaveAttribute('aria-checked', 'true');
    await expect(p.getByRole('radio', { name: 'No', exact: true })).toBeDisabled();
    if (!phone()) await expect(page.locator('.fl li.draft')).toContainText('Master-detail');
    await shot(page, `${shots}-master-detail-new`, false);
    await p.getByRole('button', { name: 'Add field' }).click();
    await expect(page.getByText(/Added .Account./)).toBeVisible();

    const field = (await (await page.request.get('/api/catalog')).json()).objects.find((o: { name: string }) => o.name === made.name).fields.find((f: { label: string }) => f.label === 'Account');
    expect(field).toMatchObject({ type: 'lookup', lookup: 'account', on_delete: 'cascade', is_required: true });
    const row = page.locator('.fl li', { hasText: 'Account' }).filter({ has: page.locator('.name', { hasText: /^Account$/ }) });
    await expect(row.locator('.meta').first()).toContainText('Master-detail · Account');
    await expect(p.locator('.ty-now')).toHaveText('Master-detail');
    await expect(p.locator('.nf3-md')).toContainText('goes to the Recycle Bin with it');
    await shot(page, `${shots}-master-detail-saved`, false);

    // A plain lookup says its delete rule on its panel too.
    await page.goto(`/setup/objects/${made.name}?tab=fields&field=owner_id`);
    await expect(p.locator('.ty-now')).toHaveText('Lookup');
  } finally {
    await page.request.delete(`/api/setup/objects/${made.name}`);
  }
});

/** Where a thing stands, to be pressed there later as a person aims at what they saw. */
async function at(page: Page, name: string, exact = true) {
  const it = page.getByRole('button', { name, exact }).filter({ visible: true }).first();
  await it.scrollIntoViewIfNeeded();
  const box = (await it.boundingBox())!;
  return { x: box.x + box.width / 2, y: box.y + box.height / 2 };
}

test('leaving a flow’s condition box moves nothing: Add a step is pressed where it stood', async ({ page }) => {
  await page.goto('/setup/flows/new');
  const when = page.locator('.fw-step').first().locator('.fw-line');
  if ((await when.getAttribute('aria-expanded')) !== 'true') await when.click();
  await page.getByRole('combobox', { name: 'About' }).selectOption({ label: 'Opportunities' });
  await page.getByRole('button', { name: 'Only if' }).click();
  const cond = page.getByRole('textbox', { name: 'If', exact: true });
  await cond.fill('Amount > 50000');
  await expect(page.locator('.fx-help')).toBeVisible();
  const aim = await at(page, 'Add a step');
  // The box is left without a press (another window, Tab), then the press comes where the button was seen.
  await cond.blur();
  await page.mouse.click(aim.x, aim.y);
  await expect(page.getByRole('menuitem', { name: 'Tell someone' })).toBeVisible();
  await page.keyboard.press('Escape');
  await shot(page, `${shots}-flow-left-box`, false);
});

test('leaving a rule’s condition box moves nothing: the field chip under it is pressed where it stood', async ({ page }) => {
  await page.goto('/setup/objects/opportunity?tab=rules');
  await page.getByRole('button', { name: 'New rule' }).first().click();
  await page.locator('form.rulef').getByRole('button', { name: 'Write a formula', exact: true }).click();
  const cond = page.getByRole('textbox', { name: 'Stop the save when' });
  await cond.fill('ISPICKVAL(Stage, "Proposal") AND ISBLANK(Amount)');
  const beside = page.getByRole('group', { name: 'Beside a field it asks about' });
  await expect(beside.getByRole('button', { name: 'Amount' })).toBeVisible();
  await beside.getByRole('button', { name: 'Amount' }).scrollIntoViewIfNeeded();
  const box = (await beside.getByRole('button', { name: 'Amount' }).boundingBox())!;
  await cond.blur();
  await page.mouse.click(box.x + box.width / 2, box.y + box.height / 2);
  await expect(page.locator('#ru-f')).toHaveValue('amount');
  await shot(page, `${shots}-rule-left-box`, false);
});

test('a merge keeps the record that stays as it is unless another value is picked, and asks before it acts', async ({ page }) => {
  await page.goto('/duplicates');
  await page.getByRole('button', { name: /^Accounts/ }).click();
  const names = page.locator('.sp-name');
  if (phone()) {
    for (let i = 0; i < 6 && !(await names.allInnerTexts()).some(n => n.startsWith('Wren')); i++) await page.getByRole('button', { name: 'Next pair' }).click();
  } else await page.locator('.dq-row', { hasText: 'Wren' }).click();
  await expect(names.first()).toContainText('Wren');
  const stays = (await page.locator('.sp-h.stays .sp-name').innerText()).trim(), goes = (await page.locator('.sp-h:not(.stays) .sp-name').innerText()).trim();
  const result = page.getByRole('region', { name: 'As it will be' });
  const name = result.locator('dl>div').filter({ has: page.locator('dt', { hasText: 'Account name' }) });
  // The one that stays keeps its own name; the other's is a press away.
  await expect(name.locator('.sp-a .sp-x')).toHaveText(stays);
  await expect(name.locator('.sp-lost')).toContainText(goes);
  // A value only the other has is still taken: a blank is no value to keep.
  await expect(result.locator('dl>div').filter({ hasText: 'Phone' }).locator('.sp-a .sp-x')).not.toHaveText('Empty');
  await page.route('**/api/same/merge', r => r.fulfill({ json: { merge_id: 0, keep_id: 0 } }));
  await page.getByRole('button', { name: /^Merge/ }).first().click();
  // Nothing is merged yet: the last press says what will happen.
  const confirm = page.getByRole('button', { name: `Keep ${stays}, merge ${goes} into it` });
  await expect(confirm).toBeVisible();
  await shot(page, `${shots}-merge-confirm`);
  await page.getByRole('button', { name: 'Back', exact: true }).click();
  await expect(confirm).toHaveCount(0);
  // The other's name, taken, is the name the preview and the toast give the record that stays.
  await name.locator('.sp-lost').click();
  await expect(name.locator('.sp-a .sp-x')).toHaveText(goes);
  await page.getByRole('button', { name: /^Merge/ }).first().click();
  await confirm.click();
  await expect(page.getByText(/^Merged into/)).toHaveText(`Merged into “${goes}”`);
  await expect(page.getByRole('button', { name: 'Undo' })).toBeVisible();
});

test('a dashboard card names the day it counts by, and with a year from February the fiscal quarters stand beside the calendar’s', async ({ page }) => {
  test.setTimeout(60_000);
  const report = await (await page.request.post('/api/reports', { data: { name: unique('Won this quarter by owner'), folder: '', definition: { object: 'opportunity', rows: [{ field: 'owner_id' }], filters: [{ field: 'is_won', op: '=', value: true }, { field: 'close_date', op: '=', value: 'this_quarter' }] } } })).json();
  const board = await (await page.request.post('/api/dashboards', { data: { name: unique('Won'), folder: '', tiles: [{ report_id: report.id, title: '', chart: {}, width: 2, height: 1 }] } })).json();
  const company = await (await page.request.get('/api/setup/company')).json();
  try {
    await page.goto(`/dashboards/${board.id}`);
    // Its report is filtered by close date, so the period is put on close date, and the card says so.
    await expect(page.locator('.db-when').first()).toHaveText('close date this quarter');
    // Its title is read whole, on two lines where one is too short; the board refreshes from a phone too.
    expect(await page.locator('.db-th h2 a').first().evaluate(a => a.scrollHeight <= a.clientHeight + 1 && a.scrollWidth <= a.clientWidth + 1)).toBe(true);
    await expect(page.getByRole('button', { name: 'Refresh' }).locator('visible=true')).toHaveCount(1);
    await shot(page, `${shots}-card-dated`);

    expect((await page.request.put('/api/setup/company', { data: { ...company, fiscal_year_month: 2 } })).ok()).toBe(true);
    await page.goto(`/dashboards/${board.id}`);
    await expect(page.locator('.db-when').first()).toHaveText('close date this fiscal quarter');
    await page.getByRole('button', { name: /^Period: / }).click();
    const menu = page.getByRole('menu');
    for (const name of ['This fiscal quarter', 'This calendar quarter', 'Last fiscal quarter', 'This fiscal year', 'This calendar year']) await expect(menu.getByRole('menuitem', { name, exact: true })).toBeVisible();
    // A longer period's name moves Edit under it, never off the screen, and nothing scrolls sideways.
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth)).toBe(true);
    const edit = (await page.getByRole('button', { name: 'Edit', exact: true }).boundingBox())!;
    expect(edit.x + edit.width).toBeLessThanOrEqual(test.info().project.use.viewport!.width);
    await shot(page, `${shots}-dash-periods`, false);
    await menu.getByRole('menuitem', { name: 'This calendar quarter', exact: true }).click();
    await expect(page.locator('.db-when').first()).toHaveText('close date this calendar quarter');

    // A report's day filter offers both, and its chip says which.
    await page.goto(`/reports/${report.id}`);
    await expect(page.locator('main')).toContainText('this fiscal quarter');
    if (phone()) await page.getByRole('button', { name: 'Edit', exact: true }).click();
    await page.getByRole('complementary', { name: 'Build the report' }).getByRole('button', { name: 'Add a filter' }).click();
    await page.getByRole('textbox', { name: 'Find a field to filter by' }).fill('Created');
    await page.getByRole('option', { name: /Created Date|Created/ }).first().click();
    for (const name of ['This fiscal quarter', 'This calendar quarter', 'Last fiscal quarter', 'This fiscal year']) await expect(page.getByRole('option', { name, exact: true })).toBeVisible();
    // On a phone the sheet holds every span, none cut away inside a box of its own.
    if (phone()) for (const name of ['This fiscal quarter', 'This calendar quarter']) await expect(page.getByRole('option', { name, exact: true })).toBeInViewport();
    await shot(page, `${shots}-report-fiscal`, false);
  } finally {
    await page.request.put('/api/setup/company', { data: company });
    await page.request.delete(`/api/dashboards/${board.id}`);
    await page.request.delete(`/api/reports/${report.id}`);
  }
});

test('the audit trail names who made each change and says its values as people read them', async ({ page }) => {
  const company = await (await page.request.get('/api/setup/company')).json();
  try {
    expect((await page.request.put('/api/setup/company', { data: { ...company, fiscal_year_month: 2 } })).ok()).toBe(true);
    await page.goto('/setup/audit');
    const line = page.locator('ul.audit li').first();
    // The name in words, even where every change is one person's.
    await expect(line.locator('.au-t p')).toContainText('Maya Okafor changed');
    await line.getByRole('button', { name: /^What changed/ }).click();
    const change = line.locator('.au-d li').filter({ hasText: 'Fiscal year starts' });
    await expect(change.locator('.was')).toHaveText('January');
    await expect(change.locator('b')).toHaveText('February');
    await shot(page, `${shots}-audit-words`, false);
    await page.goto('/setup');
    await expect(page.locator('.su-au li').first()).toContainText('Maya Okafor');
  } finally {
    await page.request.put('/api/setup/company', { data: company });
  }
});

test('each cell of Access says its level and whose records in words, at both widths', async ({ page }) => {
  await page.goto('/setup/access');
  let cell;
  if (phone()) {
    await page.getByRole('tab', { name: 'Viewer' }).click();
    cell = page.locator('.acc-p li', { hasText: 'Opportunities' }).locator('.lvb');
  } else {
    const col = await page.locator('.acc-t thead th').evaluateAll(ths => ths.findIndex(th => th.textContent!.includes('Viewer')));
    cell = page.locator('.acc-t tbody tr', { hasText: 'Opportunities' }).locator('> *').nth(col).locator('.lvb');
  }
  await expect(cell.locator('.lv-w')).toHaveText('see');
  await expect(cell.locator('.lv-who')).toHaveText('their own');
  await shot(page, `${shots}-access-words`);
});

test('marks say what they are where they stand: Setup home’s objects and duplicate rules, a report’s kinds of chart, a flow’s steps', async ({ page }) => {
  await page.goto('/setup');
  const objects = page.locator('section', { has: page.getByRole('heading', { name: 'Object Manager' }) });
  // The six core objects are named under their tiles; every other names itself where the count stands.
  const lead = objects.getByRole('link', { name: 'Leads', exact: true });
  await expect(lead).toContainText('Leads');
  const product = objects.getByRole('link', { name: 'Product', exact: true });
  await expect(product).toHaveAttribute('title', 'Product');
  if (!phone()) {
    await product.hover();
    await expect(objects.locator('.su-n')).toHaveText('Product');
    await shot(page, `${shots}-home-object-pointed`, false, true);
    const rules = page.locator('app-setup-same-tile');
    // Each rule's square stands by the object it guards, named.
    await expect(rules.locator('.sst-g small').first()).toHaveText(/^[A-Z]/);
    await rules.locator('.sst-g > span').first().hover();
    await expect(rules.locator('.su-n')).toContainText(':');
    await expect(rules.locator('.sst-k .sst-sq').first()).toBeVisible();
    await shot(page, `${shots}-home-rule-pointed`, true, true);
    await page.mouse.move(0, 0);
  }
  await lead.click();
  await expect(page).toHaveURL(/\/setup\/objects\/lead$/);

  const reports = await (await page.request.get('/api/reports')).json();
  const any = (reports.reports ?? reports).find((r: { name: string }) => r.name === 'Won by person');
  await page.goto(`/reports/${any.id}`);
  const kinds = page.getByRole('radiogroup', { name: 'Chart' }).first();
  const drawn = (await kinds.locator('.rp-kname').innerText()).trim();
  if (!phone()) {
    await kinds.getByRole('radio', { name: 'A table' }).hover();
    await expect(kinds.locator('.rp-kname')).toHaveText('A table');
    await shot(page, `${shots}-report-kind-hover`, false, true);
    await page.mouse.move(0, 0);
    await expect(kinds.locator('.rp-kname')).toHaveText(drawn);
  }

  await page.goto('/setup/flows/new');
  const when = page.locator('.fw-step').first();
  await expect(when.locator('.fw-node')).toHaveAttribute('title', /^When/);
  const open = await when.locator('.fw-line').getAttribute('aria-expanded');
  await when.locator('.fw-node').click();
  await expect(when.locator('.fw-line')).toHaveAttribute('aria-expanded', open === 'true' ? 'false' : 'true');
});

test('a lead field says where Convert copies it, and Salesforce’s words for that and for a duplicate job lead somewhere', async ({ page }) => {
  await page.goto('/setup/objects/lead?tab=fields&field=source');
  await expect(panel(page).locator('.nf3-md')).toContainText('Convert copies it to the new opportunity’s Lead source');
  await shot(page, `${shots}-lead-map`, false);
  await page.goto('/setup');
  if (phone()) await page.getByRole('button', { name: 'Search', exact: true }).click();
  const box = page.getByRole('combobox', { name: /Search everything/ });
  for (const [word, place, says] of [['map lead fields', 'Fields', 'Convert copies it to'], ['duplicate jobs', 'Duplicate rules', 'sweeps the records already here']]) {
    if (!phone()) await box.click();
    await box.fill(word);
    const first = page.getByRole('option').first();
    await expect(first).toContainText(place);
    await expect(first).toContainText(says);
  }
});
