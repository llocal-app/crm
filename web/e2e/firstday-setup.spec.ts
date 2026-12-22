import { Page, expect, test } from '@playwright/test';
import { phone, shot, unique } from './kit';

// Setup as a first-day Admin from Salesforce meets it: what was typed is never lost to a
// catalog read again or a stray Escape; a near twin among a picklist's values is said; a rule's
// sentence says where it will show; a flow's condition takes AND and OR as words, offers what
// may be written, and starts when a field changes to a value; Import's steps are on the page;
// People names everyone, and each says what they may do and which role gives it.

const panel = (page: Page) => page.locator('app-field-panel');
const shots = 'fd';

async function newField(page: Page, type: string, label: string) {
  await page.getByRole('button', { name: 'New field' }).filter({ visible: true }).first().click();
  await panel(page).getByRole('radio', { name: type, exact: true }).click();
  await panel(page).getByRole('textbox', { name: 'Label', exact: true }).fill(label);
}

test('a field being made outlives the catalog read again, and shows on a record at once', async ({ page }) => {
  test.setTimeout(60_000);
  const label = unique('Renewal date');
  await page.goto('/setup/objects/account');
  await expect(page.getByRole('heading', { level: 1, name: 'Account' })).toBeVisible();
  await newField(page, 'Date', label);
  // Anything that changes the catalog (another tab, a colleague, a flow) has every open page read it again.
  const spare = unique('Spare');
  const read = page.waitForResponse(r => r.url().endsWith('/api/catalog'));
  const made = await (await page.request.post('/api/setup/fields', { data: { object: 'lead', label: spare, type: 'text' } })).json();
  await read;
  await expect(panel(page).getByRole('textbox', { name: 'Label', exact: true })).toHaveValue(label);
  await shot(page, `${shots}-field-kept`, false);
  await panel(page).getByRole('button', { name: 'Add field' }).click();
  await expect(page.locator('.fl').getByRole('button', { name: label, exact: true })).toBeVisible();
  const field = (await (await page.request.get('/api/catalog')).json()).objects.find((o: { name: string }) => o.name === 'account').fields.find((f: { label: string }) => f.label.toLowerCase() === label.toLowerCase());

  // On an account, the field its maker just added is offered where it can be seen, before All fields.
  const account = (await (await page.request.get('/api/records/account?limit=1')).json()).records[0];
  await page.goto(`/o/account/${account.id}`);
  if (phone()) await page.getByRole('link', { name: 'Details' }).click();
  await expect(page.locator('.about .adds').getByRole('button', { name: new RegExp(label, 'i') })).toBeVisible();
  await shot(page, `${shots}-record-new-field`, false);

  await page.request.delete(`/api/setup/fields/account/${field.name}`);
  await page.request.delete(`/api/setup/fields/lead/${made.name}`);
});

test('Escape asks before it loses typing, and a panel closed with typing in it comes back with Undo', async ({ page }) => {
  await page.goto('/setup/objects/account');
  await newField(page, 'Text', 'Visit notes');
  await panel(page).getByRole('textbox', { name: 'Label', exact: true }).press('Escape');
  const ask = panel(page).getByRole('alertdialog');
  await expect(ask).toContainText('Close without saving?');
  await expect(panel(page).getByRole('textbox', { name: 'Label', exact: true })).toHaveValue('Visit notes');
  await shot(page, `${shots}-field-escape`, false);
  // A second Escape closes the innermost thing open, the question; the panel and its typing stay.
  await page.keyboard.press('Escape');
  await expect(ask).toHaveCount(0);
  await expect(panel(page).getByRole('textbox', { name: 'Label', exact: true })).toHaveValue('Visit notes');
  // Add field says why it waits.
  await panel(page).getByRole('textbox', { name: 'Label', exact: true }).fill('');
  await expect(panel(page).locator('.nf3-why')).toHaveText('Give it a label');
  await panel(page).getByRole('textbox', { name: 'Label', exact: true }).fill('Visit notes');
  await panel(page).getByRole('button', { name: 'Close' }).click();
  await expect(panel(page)).toHaveCount(0);
  await expect(page.getByText('Closed without adding Visit notes')).toBeVisible();
  await shot(page, `${shots}-field-closed`, false);
  await page.getByRole('button', { name: 'Undo' }).click();
  await expect(panel(page).getByRole('textbox', { name: 'Label', exact: true })).toHaveValue('Visit notes');
  await panel(page).getByRole('button', { name: 'Close' }).click();
});

test('a picklist value that differs from another only in capitals is said, and can still be kept', async ({ page }) => {
  await page.goto('/setup/objects/lead?tab=fields&field=source');
  const values = panel(page).locator('.vals input.v');
  await expect(values.first()).toBeVisible();
  const before = await values.count();
  await panel(page).getByRole('button', { name: 'Value', exact: true }).click();
  await expect(values).toHaveCount(before + 1);
  await values.last().fill('Partner referral');
  await expect(panel(page).locator('.vtwin')).toHaveText('Like Partner Referral');
  await expect(panel(page).locator('.vtwin-s')).toContainText('Both are kept if you save');
  await expect(panel(page).getByRole('button', { name: 'Save' })).toBeEnabled();
  // What the coloured squares are is said beside them.
  await expect(panel(page).locator('.vkey')).toContainText('Press a square to colour a value');
  await panel(page).locator('.vtwin').scrollIntoViewIfNeeded();
  await shot(page, `${shots}-picklist-twin`, false);
  await panel(page).getByRole('button', { name: 'Close' }).click();
});

test('a rule says where its sentence will show, and offers the fields it asks about', async ({ page }) => {
  await page.goto('/setup/objects/opportunity?tab=rules');
  await page.getByRole('button', { name: 'New rule' }).first().click();
  const rule = page.locator('.rulef');
  await rule.getByRole('textbox', { name: 'Name' }).fill('Proposal needs an amount');
  await rule.getByRole('button', { name: 'Write a formula', exact: true }).click();
  await rule.getByRole('textbox', { name: 'Stop the save when' }).fill('ISPICKVAL(Stage, "Proposal") AND ISBLANK(Amount)');
  await expect(rule.locator('.fok')).toHaveText('Reads well');
  await rule.getByRole('textbox', { name: 'Say' }).fill('A proposal needs an amount.');
  await expect(rule.locator('.ru-at')).toContainText('Shows at the top of the form');
  await rule.locator('.ru-pick').getByRole('button', { name: 'Amount' }).click();
  await expect(rule.locator('.ru-at')).toContainText('Shows beside Amount');
  await expect(rule.getByRole('combobox', { name: 'Beside' })).toHaveValue('amount');
  await rule.locator('.ru-at').scrollIntoViewIfNeeded();
  await shot(page, `${shots}-rule-beside`, false);
  await rule.getByRole('button', { name: 'Cancel' }).click();
});

test('a flow’s condition takes AND as a word, offers what may be written, and starts when a stage changes to a value', async ({ page }) => {
  test.setTimeout(60_000);
  await page.goto('/setup/flows/new');
  await page.getByRole('textbox', { name: 'Flow name' }).fill(unique('Big deal review'));
  const when = page.locator('.fw-step').first().locator('.fw-line');
  if ((await when.getAttribute('aria-expanded')) !== 'true') await when.click();
  await page.getByRole('combobox', { name: 'About' }).selectOption({ label: 'Opportunities' });
  // Every way it can start is in sight, a press each.
  const starts = page.getByRole('radiogroup', { name: 'Starts when it' });
  await expect(starts.getByRole('radio')).toHaveCount(16);
  await starts.getByRole('radio', { name: 'changes', exact: true }).click();
  await shot(page, `${shots}-flow-starts`, false);
  await page.getByRole('button', { name: 'Only if' }).click();
  const cond = page.getByRole('textbox', { name: 'If', exact: true });
  const step = page.locator('.fw-step', { has: cond });
  await cond.focus();
  await expect(step.locator('.fx-help')).toContainText('AND');
  await expect(step.locator('.fx-help')).toContainText('ISCHANGED');
  await expect(step.locator('.fx-eg')).toContainText('AND');
  await shot(page, `${shots}-flow-if-help`, false);
  await cond.fill('Amount > 50000 AND ISCHANGED(Stage)');
  await expect(step.locator('.fok')).toHaveText('Reads well');
  // What was not understood is named, with what may come there.
  await cond.fill('Amount > 50000 also ISCHANGED(Stage)');
  await expect(step.locator('.fx-says .late')).toContainText('also cannot come here. After a value comes AND, OR');
  await shot(page, `${shots}-flow-if-wrong`, false);
  // A press clears the box.
  await step.getByRole('button', { name: 'Clear it' }).click();
  await expect(cond).toHaveValue('');
  // A condition that only asks a stage's value on a flow started by every change: the flow that starts when it moves there is a press away.
  await cond.fill('ISPICKVAL(Stage, "Negotiation")');
  await expect(step.locator('.fw-hint')).toContainText('It runs at every save while Stage is Negotiation.');
  await shot(page, `${shots}-flow-hint`, false);
  await step.getByRole('button', { name: 'Only when it changes to Negotiation' }).click();
  await expect(page.locator('.fw-step').first()).toContainText(/changes\s*Stage\s*to\s*Negotiation/);
  await expect(starts.getByRole('radio', { name: 'changes a field to a value' })).toHaveAttribute('aria-checked', 'true');
  await shot(page, `${shots}-flow-becomes`, false);
});

test('Import says each step to take at the other system on the page', async ({ page }) => {
  await page.goto('/setup/import/from/salesforce');
  const how = page.locator('.pl-how');
  await expect(how.getByRole('listitem')).toHaveCount(4);
  await expect(how).toContainText('External Client App Manager');
  await expect(page.locator('.pl-tip')).toContainText('Setup, then My Domain');
  await expect(page.locator('.pl-or')).toContainText('Data Export');
  await shot(page, `${shots}-import-salesforce`);
});

test('the fiscal year is named, and its marks are said', async ({ page }) => {
  await page.goto('/setup/company');
  await expect(page.locator('#co-y')).toContainText('Fiscal year');
  await expect(page.locator('.fy-key')).toContainText('Press the month it starts in.');
  await expect(page.locator('.fy-key')).toContainText('This month');
  await page.locator('.fy').scrollIntoViewIfNeeded();
  await shot(page, `${shots}-company-year`, false);
});

test('People names everyone, each opens what they may do and which role gives it; Access names its people', async ({ page }) => {
  await page.goto('/setup/people');
  await expect(page.locator('.pe-from')).toContainText('come from llocal');
  // Run by llocal-dev, people come from its file, not llocal: no link leads to a page that is not there.
  await expect(page.getByRole('link', { name: /Add or change at llocal/ })).toHaveCount(0);
  await expect(page.locator('.pe li')).toHaveCount(8);
  await shot(page, `${shots}-people`);
  await page.getByRole('searchbox', { name: 'Find a person' }).fill('pri');
  await expect(page.locator('.pe li')).toHaveCount(1);
  await expect(page.locator('.pe li')).toContainText('Priya Shah');
  await expect(page.locator('.pe li')).toContainText('Viewer');
  await page.locator('.pe li a').click();
  await expect(page.getByRole('heading', { level: 1, name: 'Priya Shah' })).toBeVisible();
  const opp = page.locator('.pe-may li', { hasText: 'Opportunities' });
  await expect(opp).toContainText('from Viewer');
  await expect(page.locator('.pe-how')).toContainText('give Priya a second role where this CRM gets its people');
  await shot(page, `${shots}-person`);

  await page.goto('/setup/access');
  await expect(page.locator('.acc-how')).toContainText('Press one to change it');
  const priya = page.getByRole('link', { name: 'Priya Shah' }).filter({ visible: true });
  if (phone()) await page.getByRole('tab', { name: 'Viewer' }).click();
  await expect(priya).toBeVisible();
  await shot(page, `${shots}-access-names`);
  await priya.click();
  await expect(page.getByRole('heading', { level: 1, name: 'Priya Shah' })).toBeVisible();

  if (!phone()) {
    await page.getByRole('combobox', { name: /Search everything/ }).click();
    await page.getByRole('combobox', { name: /Search everything/ }).pressSequentially('Priya');
    const option = page.getByRole('option', { name: /Priya Shah/ });
    await expect(option).toBeVisible();
    await shot(page, `${shots}-search-colleague`, false);
    await option.click();
    await expect(page).toHaveURL(/\/setup\/people\/\d+$/);
  }
});
