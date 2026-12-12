import { expect, test } from '@playwright/test';
import { frozen, phone, shot, unique } from './kit';

// The browser reads the time from the CRM’s clock: one now on every screen.
frozen();

// New and edit: a lookup's type-ahead with New inside it, a picklist that depends on another,
// and a field whose problem the server knows.

test('a lookup types ahead, and makes a new record from what was typed', async ({ page }) => {
  await page.goto('/o/contact');
  await page.getByRole('main').getByRole('button', { name: 'New', exact: true }).click();
  const form = page.getByRole('dialog', { name: 'New contact' });
  const last = 'Okoro';
  await form.getByRole('textbox', { name: 'Last name' }).fill(last);
  const account = form.getByRole('combobox', { name: 'Account' });
  await account.pressSequentially('Bright');
  await expect(page.getByRole('option', { name: /Brightwater Hotel Group/ })).toBeVisible();
  await account.press('ArrowDown');
  await expect(page.getByRole('option').nth(1)).toHaveAttribute('aria-selected', 'true');
  const name = 'Harbor Light Bakery';
  await account.fill('');
  await account.pressSequentially(name);
  const make = page.getByRole('option', { name: `New account “${name}”` });
  await expect(make).toBeVisible();
  // The choices hang under their field and never half cover a label, nor the dialog's Save.
  const hung = await page.locator('.cpop.lk-pop:popover-open').boundingBox(), field = await account.boundingBox();
  expect(hung!.y).toBeGreaterThanOrEqual(field!.y + field!.height);
  const cut = await form.locator('label').evaluateAll((labels, box) => labels.filter(l => { const r = l.getBoundingClientRect(); return r.width && r.bottom > box!.y && r.top < box!.y + box!.height && r.right > box!.x && r.left < box!.x + box!.width; }).map(l => l.textContent), hung);
  expect(cut).toEqual([]);
  const save = await form.getByRole('button', { name: 'Save', exact: true }).boundingBox();
  expect(hung!.y + hung!.height).toBeLessThanOrEqual(save!.y);
  await shot(page, '06-new-contact-lookup', false);
  await make.click();
  const inner = page.getByRole('dialog', { name: 'New account' });
  await expect(inner.getByRole('textbox', { name: 'Account name' })).toHaveValue(name);
  await inner.getByRole('button', { name: 'Save', exact: true }).click();
  await expect(inner).toBeHidden();
  await expect(account).toHaveValue(name);
  await form.getByRole('button', { name: 'Save', exact: true }).click();
  await expect(form).toBeHidden();
  await expect(page.getByText(`Saved the contact “${last}”`)).toBeVisible();
  const filter = encodeURIComponent(JSON.stringify([{ field: 'account_id.name', op: '=', value: name }]));
  const saved = await page.request.get(`/api/records/contact?scope=all&filter=${filter}&fields=last_name,account_id`).then(r => r.json());
  expect(saved.records.map((r: any) => r.last_name)).toEqual([last]);
  await page.request.delete(`/api/records/contact/${saved.records[0].id}`);
  await page.request.delete(`/api/records/account/${saved.records[0].account_id}`);
});

test('a picklist offers only what the field it depends on allows', async ({ page }) => {
  const [regionLabel, officeLabel] = [unique('Region'), unique('Office')];
  const made = async (spec: object) => {
    const r = await page.request.post('/api/setup/fields', { data: spec });
    expect(r.status(), await r.text()).toBe(200);
    return (await r.json()).name as string;
  };
  const regionName = await made({ object: 'account', label: regionLabel, type: 'picklist', values: [{ value: 'West', label: 'West', is_active: true }, { value: 'East', label: 'East', is_active: true }] });
  const officeName = await made({ object: 'account', label: officeLabel, type: 'picklist', controlling_field: regionName, values: [{ value: 'Denver', label: 'Denver', is_active: true, when: ['West'] }, { value: 'Boston', label: 'Boston', is_active: true, when: ['East'] }] });
  try {
    await page.goto('/o/account');
    await page.getByRole('main').getByRole('button', { name: 'New', exact: true }).click();
    const form = page.getByRole('dialog', { name: 'New account' });
    await form.locator('.morefields').click();
    const region = form.getByRole('combobox', { name: regionLabel });
    const office = form.getByRole('combobox', { name: officeLabel });
    await region.selectOption('West');
    await expect(office.locator('option')).toHaveText(['', 'Denver']);
    await office.selectOption('Denver');
    await region.selectOption('East');
    await expect(office.locator('option')).toHaveText(['', 'Boston']);
    await expect(office).toHaveValue('');
    await form.getByRole('button', { name: 'Close' }).click();
  } finally {
    for (const f of [officeName, regionName]) await page.request.delete(`/api/setup/fields/account/${f}`);
    while ((await (await page.request.post('/api/work', { data: {} })).json()).more);
  }
});

test('a unique field whose index could not be made says why, in the form and on the record', async ({ page }) => {
  const said = 'Two contacts have the same Phone, so it can’t be made unique yet. Change one of them, then try again.';
  await page.route(/\/api\/catalog$/, async r => {
    const catalog = await (await r.fetch()).json();
    catalog.objects.find((o: any) => o.name === 'contact').fields.find((f: any) => f.name === 'phone').problem = said;
    await r.fulfill({ json: catalog });
  });
  await page.goto('/o/contact');
  await page.getByRole('main').getByRole('button', { name: 'New', exact: true }).click();
  await expect(page.getByRole('dialog').getByText(said)).toBeVisible();
  await page.getByRole('dialog').getByRole('button', { name: 'Close' }).click();
  await page.goto('/o/contact?scope=all&f=[]&q=Dana%20Reyes');
  await page.locator('.dt a.name:visible, .plist a:visible').first().click();
  if (phone()) await page.getByRole('link', { name: /^Details/ }).click();
  await expect(page.locator('.rc-side').getByText(said)).toBeVisible();
});
