import { expect, test } from '@playwright/test';
import { phone } from './kit';

// A field hidden from a role breaks no screen: Amount hidden from Support, a support person
// walks Home, a list, the board, the forecast and an opportunity, and nothing they ask for is
// refused. Where the money would be, deals are counted or the Hidden mark stands.
test.describe.configure({ mode: 'serial' });

const url = () => test.info().project.use.baseURL!;

test('Amount hidden from Support: every screen still draws, with no failed request', async ({ page, browser }) => {
  const admin = await browser.newContext({ baseURL: url() });
  await admin.addCookies([{ name: 'llocal_dev_as', value: '0', url: url() }]);
  const was = (await (await admin.request.get('/api/setup/access')).json()).objects.find((o: { object: string }) => o.object === 'opportunity');
  await admin.request.patch('/api/setup/access/objects/opportunity', { data: { rights: { support: { ...was.rights.support, read: true, view_all: true } } } });
  await admin.request.patch('/api/setup/access/fields/opportunity/amount', { data: { roles: { support: 'hidden' } } });
  try {
    await page.context().addCookies([{ name: 'llocal_dev_as', value: '3', url: url() }]);
    const failed: string[] = [];
    page.on('response', r => { if (r.status() >= 400 && r.url().includes('/api/')) failed.push(`${r.status()} ${r.url()}`); });

    await page.goto('/');
    await expect(page.getByRole('heading', { level: 1 })).toBeVisible();
    await expect(page.getByText('didn’t load')).toHaveCount(0);

    await page.goto('/o/opportunity?scope=all&f=[]');
    await expect(page.locator(phone() ? '.plist li' : '.dt tbody tr').first()).toBeVisible();
    await expect(page.getByText(/^\$\d/)).toHaveCount(0);

    await page.goto('/o/opportunity?scope=all&f=[]&as=board');
    await expect(page.locator('.kc3').first()).toBeVisible();
    if (!phone()) await expect(page.locator('.kc3 crm-hidden').first()).toBeVisible();

    await page.goto('/forecast');
    await expect(page.locator('.fc-deals')).toBeVisible();
    await expect(page.getByRole('alert')).toHaveCount(0);

    const named = encodeURIComponent(JSON.stringify([{ field: 'name', op: '=', value: 'Walk-in cooler replacement' }]));
    const deal = (await (await page.request.get(`/api/records/opportunity?scope=all&limit=1&fields=name&filter=${named}`)).json()).records[0];
    await page.goto(`/o/opportunity/${deal.id}`);
    await expect(page.getByRole('heading', { name: 'Walk-in cooler replacement' })).toBeVisible();
    if (phone()) await page.getByRole('link', { name: /^Details/ }).click();
    // The products' own prices show; their total, which is the deal's hidden amount, does not.
    const products = page.getByRole('region', { name: /^Products/ });
    await expect(products).toContainText('$39,800');
    await expect(products.locator('.card-h')).not.toContainText('$48,500');
    expect(failed).toEqual([]);
  } finally {
    await admin.request.patch('/api/setup/access/fields/opportunity/amount', { data: { roles: { support: was.fields?.amount?.support ?? '' } } });
    await admin.request.patch('/api/setup/access/objects/opportunity', { data: { rights: { support: was.rights.support } } });
    // A field hidden or shown again writes the records into search again: that work is done before the next test searches.
    while ((await (await admin.request.post('/api/work', { data: {} })).json()).more);
    await admin.close();
  }
});
