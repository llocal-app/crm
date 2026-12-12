import { expect, Page, test } from '@playwright/test';
import { phone, shot } from './kit';

// What an Admin from Salesforce could not tell on her first day in Setup, said where she looked:
// what a role may do with a colleague's records, a preview that comes into view and shows a
// colleague's record too, what a hidden field shows, where one person is given more, controls
// that hold still, and marks with their words.

const sales = async (page: Page) => (await (await page.request.get('/api/setup/access')).json()).objects.find((o: { object: string }) => o.object === 'opportunity').rights.sales;
const setSales = (page: Page, rights: object) => page.request.patch('/api/setup/access/objects/opportunity', { data: { rights: { sales: rights } } });

async function seeAs(page: Page, role: string) {
  if (phone()) {
    await page.locator('.rolebar').getByRole('tab', { name: role, exact: true }).click();
    await page.getByRole('button', { name: `See it as ${role}` }).click();
  } else await page.locator('.seeas-c').getByRole('button', { name: role, exact: true }).click();
}
const pressed = (page: Page, role: string) => (phone() ? page.getByRole('button', { name: `See it as ${role}` }) : page.locator('.seeas-c').getByRole('button', { name: role, exact: true }));
const cell = (page: Page) => (phone() ? page.locator('.acc-p').getByRole('button', { name: /^Opportunities: / }) : page.getByRole('button', { name: /^Sales, Opportunities: / }));

test('a cell of Access says what a role may do with a colleague’s records, there and one press away', async ({ page }) => {
  await page.goto('/setup/access');
  if (phone()) await page.getByRole('tab', { name: 'Sales' }).click();
  await expect(cell(page)).toContainText('others’: nothing');
  await expect(cell(page)).toHaveAttribute('aria-label', /Their own records: everything\. A colleague’s: nothing\./);
  // The key stays where the picture is read: on a phone, drawn over the list.
  await expect(page.locator(phone() ? '.acc-pkey' : '.acc-key .key').first()).toBeVisible();
  await cell(page).click();
  await expect(page.locator('.cpop:popover-open .acc-both')).toHaveText('Their own records: everything. A colleague’s: nothing.');
  await expect(page.getByRole('menuitem', { name: 'See everyone’s, change only their own' })).toBeVisible();
  await shot(page, 'w6-access-both', false);
});

test('See it as comes into view, stays pressed, and shows a colleague’s record or says it can’t be opened', async ({ page }) => {
  const was = await sales(page);
  try {
    await page.goto('/setup/access');
    await seeAs(page, 'Sales');
    const preview = page.getByRole('region', { name: 'Preview' });
    await expect(preview.locator('.seen-pg h3')).toBeVisible();
    await expect(preview).toBeInViewport();
    await expect(pressed(page, 'Sales')).toHaveAttribute('aria-pressed', 'true');
    await expect(pressed(page, 'Sales')).toHaveClass(/on/);
    await shot(page, 'w6-seeas-open', false);
    await preview.getByRole('radio', { name: 'A colleague’s' }).click();
    await expect(preview.locator('.seen-none')).toHaveText('Sales can’t open a colleague’s opportunities: they don’t see them at all, so they can’t change or delete them either.');
    await shot(page, 'w6-seeas-colleague-none', false);

    // Seeing everyone's and changing only their own: a colleague's deal opens, owned by someone else, with neither Edit nor Delete.
    expect((await setSales(page, { ...was, view_all: true, modify_all: false })).status()).toBe(204);
    await page.reload();
    await seeAs(page, 'Sales');
    await preview.getByRole('radio', { name: 'A colleague’s' }).click();
    await expect(preview.locator('.seen-owner')).toContainText('Owned by');
    await expect(preview.locator('.seen-owner')).not.toContainText('Ana Brandt');
    await expect(preview.locator('.seen-acts')).toContainText('Can’t change it');
    await expect(preview.locator('.seen-acts')).toContainText('Can’t delete it');
    await shot(page, 'w6-seeas-colleague', false);
  } finally {
    await setSales(page, was);
  }
});

test('a field hidden from a role says in words, in both previews, that the role sees nothing of it', async ({ page }) => {
  await page.goto('/setup/access');
  await seeAs(page, 'Support');
  const preview = page.getByRole('region', { name: 'Preview' });
  await preview.getByRole('tab', { name: /Accounts/ }).click();
  const row = preview.locator('.seen-f > div', { has: page.locator('dt', { hasText: /^Phone$/ }) });
  await expect(row).toContainText('Support sees nothing of it, not even its name');
  await row.scrollIntoViewIfNeeded();
  await shot(page, 'w6-seeas-hidden', false);

  await page.goto('/setup/objects/account?field=phone');
  await page.getByRole('radiogroup', { name: 'See it as' }).getByRole('radio', { name: 'Support' }).click();
  await expect(page.locator('.sa3-p')).toContainText('Support sees nothing of it, not even its name');
  await shot(page, 'w6-field-seeas-hidden', false);
});

test('a person’s page says both halves and where a second role is given, here llocal-dev’s people file', async ({ page }) => {
  const people = (await (await page.request.get('/api/setup/access')).json()).people as { id: number; name: string }[];
  await page.goto(`/setup/people/${people.find(p => p.name === 'Priya Shah')!.id}`);
  await expect(page.locator('.pe-how')).toContainText('There are no permission sets here');
  await expect(page.locator('.pe-how')).toContainText('people file');
  await expect(page.getByRole('link', { name: /at llocal/ })).toHaveCount(0);
  await expect(page.locator('.pe-may li', { hasText: 'Opportunities' })).toContainText('a colleague’s: nothing');
  await shot(page, 'w6-person');
});

test('New field holds its place with the panel open or shut; Copy says Copied; the field box starts empty on each object', async ({ page, context }) => {
  await context.grantPermissions(['clipboard-read', 'clipboard-write']);
  await page.goto('/setup/objects');
  await page.getByRole('link', { name: 'Account', exact: true }).filter({ visible: true }).first().click();
  await expect(page).toHaveURL(/objects\/account/);
  const box = page.getByRole('searchbox', { name: 'Find a field' });
  if (!phone()) {
    const button = page.getByRole('button', { name: 'New field' }).filter({ visible: true }).first();
    const shut = await button.boundingBox();
    await page.getByRole('button', { name: 'Phone', exact: true }).click();
    // The field's sheet: each row of the list has a Copy of its own, in view until the sheet narrows the list.
    const sheet = page.getByRole('dialog', { name: 'Phone' });
    await expect(sheet).toBeVisible();
    expect(await button.boundingBox()).toEqual(shut);
    await sheet.getByRole('button', { name: /^Copy the API name phone$/ }).click();
    await expect(page.getByRole('status').filter({ hasText: 'Copied' }).first()).toBeVisible();
    await shot(page, 'w6-field-copied', false);
  }
  await box.fill('renew');
  await expect(page.locator('.fl-filtered')).toContainText('Showing the fields that match “renew”');
  await shot(page, 'w6-field-filtered', false);
  if (phone()) {
    await page.goBack();
    await page.getByRole('link', { name: 'Opportunity', exact: true }).filter({ visible: true }).first().click();
  } else await page.getByRole('link', { name: 'Opportunity', exact: true }).filter({ visible: true }).first().click();
  await expect(page).toHaveURL(/objects\/opportunity/);
  await expect(page.getByRole('searchbox', { name: 'Find a field' })).toHaveValue('');
  await expect(page.locator('.fl-filtered')).toHaveCount(0);
});

test('Add a step stays where it was while the condition above it is typed; a step’s number wears its badge', async ({ page }) => {
  await page.goto('/setup/flows/new');
  await page.getByRole('button', { name: 'Only if' }).click();
  const cond = page.getByRole('textbox', { name: 'If', exact: true });
  await cond.click();
  const add = page.getByRole('button', { name: 'Add a step' });
  await expect(page.locator('.fx-eg')).toBeVisible();
  const before = (await add.boundingBox())!.y;
  await cond.pressSequentially('NOT(ISBLANK(email))');
  await expect(page.locator('.fok')).toHaveText('Reads well');
  expect(Math.abs((await add.boundingBox())!.y - before)).toBeLessThan(1);
  await add.click();
  await page.getByRole('menuitem', { name: 'Tell someone' }).click();
  await expect(page.locator('.fw-kn .fw-numk').first()).toHaveText('1');
  await shot(page, 'w6-flow-step-number', false);
});

test('the kinds of chart stand at the top of the first card whatever is drawn, each with its word on a computer', async ({ page }) => {
  const list = await (await page.request.get('/api/reports')).json();
  await page.goto(`/reports/${list.reports.find((r: { template?: string }) => r.template === 'won_by_person').id}`);
  const kinds = page.locator('.rp-kinds:visible');
  await expect(kinds).toHaveCount(1);
  if (!phone()) for (const word of ['Bars', 'Stacked bars', 'A table']) await expect(kinds.getByRole('radio', { name: word, exact: true })).toContainText(word);
  const at = (await kinds.boundingBox())!;
  await shot(page, 'w6-report-kinds', false);
  await kinds.getByRole('radio', { name: 'A table', exact: true }).click();
  await expect(page.locator('.rp-chart')).toHaveCount(0);
  const now = (await page.locator('.rp-kinds:visible').boundingBox())!;
  expect(Math.abs(now.y - at.y)).toBeLessThan(2);
  expect(Math.abs(now.x - at.x)).toBeLessThan(2);
  await shot(page, 'w6-report-kinds-table', false);
});

test('the audit trail’s By is plainly a filter: Everyone first, and a person picked is said with the way back', async ({ page }) => {
  await page.goto('/setup/audit');
  const by = page.getByRole('group', { name: 'By' });
  await expect(by.getByRole('button', { name: 'Everyone' })).toHaveAttribute('aria-pressed', 'true');
  await by.getByRole('button', { name: /^Only / }).first().click();
  await expect(page.locator('.au-only')).toContainText('changes are shown');
  await shot(page, 'w6-audit-only', false);
  await page.getByRole('button', { name: 'Show everyone’s' }).click();
  await expect(page.locator('.au-only')).toHaveCount(0);
  await expect(by.getByRole('button', { name: 'Everyone' })).toHaveAttribute('aria-pressed', 'true');
});

test('a pair of accounts waiting in Duplicates has two phone numbers to choose between', async ({ page }) => {
  await page.goto('/duplicates');
  await page.getByRole('button', { name: /^Accounts/ }).click();
  const names = page.locator('.sp-name');
  if (phone()) {
    const prev = page.getByRole('button', { name: 'Previous pair' }), next = page.getByRole('button', { name: 'Next pair' });
    while (await prev.isEnabled()) {
      await prev.click();
      await page.waitForTimeout(400);
    }
    const pair = page.getByRole('group', { name: /^Copper Kettle/ });
    for (let i = 0; i < 8 && !(await pair.isVisible()) && (await next.isEnabled()); i++) {
      await next.click();
      await page.waitForTimeout(400);
    }
  } else await page.locator('.dq-row', { hasText: 'Copper Kettle' }).click();
  await expect(names.first()).toContainText('Copper Kettle');
  const result = page.getByRole('region', { name: 'As it will be' });
  const phoneRow = result.locator('dl>div').filter({ has: page.locator('dt', { hasText: /^Phone$/ }) });
  await expect(phoneRow.locator('.sp-a .sp-x')).toHaveText(/\d{4}/);
  await expect(phoneRow.locator('.sp-lost')).toContainText(/\d{4}/);
  await expect(phoneRow.locator('.sp-lost')).toContainText('Take this one');
  await phoneRow.scrollIntoViewIfNeeded();
  await shot(page, 'w6-merge-phones', false);
});
