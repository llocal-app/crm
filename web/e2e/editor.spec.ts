import { expect, Locator, Page, test } from '@playwright/test';
import { frozen, shot, unique } from './kit';

frozen();

const key = 'ControlOrMeta+';

async function paste(box: Locator, clip: { text?: string; html?: string; picture?: string }) {
  await box.evaluate((el, { text, html, picture }) => {
    const clipboardData = new DataTransfer();
    if (text) clipboardData.setData('text/plain', text);
    if (html) clipboardData.setData('text/html', html);
    if (picture) clipboardData.items.add(new File([Uint8Array.from(atob(picture), c => c.charCodeAt(0))], 'hood.png', { type: 'image/png' }));
    el.dispatchEvent(new ClipboardEvent('paste', { clipboardData, bubbles: true, cancelable: true }));
  }, clip);
}

let picture: string;

const markdown = `## Costs

| Part | Days |
| --- | --- |
| Hood | 5 |

> [!WARNING]
> Do not **start** before Monday.

\`\`\`go
func main() {}
\`\`\`

<details><summary>Old plan</summary>

Folded words.

</details>`;

async function drawn(doc: Locator) {
  await expect(doc.getByRole('heading', { name: 'Kick-off' })).toBeVisible();
  await expect(doc.locator('strong', { hasText: 'boiler' })).toBeVisible();
  await expect(doc.locator('code', { hasText: 'late' })).toBeVisible();
  await expect(doc.locator('.rt-at')).toHaveText('@Tom Lindqvist');
  await expect(doc).toContainText('🎉');
  await expect(doc.locator('.rt-tasks li')).toHaveText(['Measure the hood', 'Order it']);
  await expect(doc.getByRole('columnheader', { name: 'Part' })).toBeVisible();
  await expect(doc.getByRole('cell', { name: 'Hood' })).toBeVisible();
  await expect(doc.locator('[data-panel="warning"]')).toContainText('Do not start before Monday.');
  await expect(doc.locator('.rt-code')).toContainText('func main() {}');
  await expect(doc.locator('.rt-status')).toHaveText('In review');
  await expect(doc.locator('.rt-status')).toHaveClass(/blue/);
  await expect(doc.getByRole('listitem').filter({ hasText: 'From a page' })).toBeVisible();
  await expect.poll(() => doc.locator('img[alt="hood.png"]').evaluate((i: HTMLImageElement) => i.naturalWidth)).toBeGreaterThan(300);
}

const plan = (page: Page) => page.getByRole('textbox', { name: 'Plan', exact: true });

let failed: string[], made: { id: number }, field: { name: string } | undefined;
const note = (page: Page) => page.getByRole('textbox', { name: 'Note', exact: true });

test.beforeEach(async ({ page }) => {
  [failed, field] = [[], undefined];
  page.on('pageerror', e => failed.push(e.message));
  made = await page.request.post('/api/records/account', { data: { values: { name: unique('Larkspur Bakery') } } }).then(r => r.json());
});
test.afterEach(async ({ page }) => {
  await page.request.delete(`/api/records/account/${made.id}`);
  if (field) await page.request.delete(`/api/setup/fields/account/${field.name}`);
  expect(failed).toEqual([]);
});

test('a note on a phone: written, posted and ticked', { tag: '@phone' }, async ({ page }) => {
  await page.goto(`/o/account/${made.id}`);
  await page.getByRole('button', { name: 'Write a note' }).click();
  await note(page).pressSequentially('# Kick-off\n[] Call **Dana**\n/quo');
  await page.getByRole('option', { name: 'Quote' }).click();
  await note(page).pressSequentially('Soon');
  await shot(page, 'editor-note', false);
  await page.getByRole('form', { name: 'Add note' }).getByRole('button', { name: /^Add note/ }).click();
  const said = page.locator('.tl app-read').first();
  await expect(said.locator('blockquote')).toHaveText('Soon');
  await said.getByRole('checkbox', { name: 'Call Dana' }).tap();
  await expect(said.getByRole('checkbox', { name: 'Call Dana' })).toBeChecked();
  expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBe(0);
});

test('a document with everything in it is written, kept, saved, changed and commented on', async ({ page, browser }) => {
  const plans = (field = await page.request.post('/api/setup/fields', { data: { object: 'account', label: 'Plan', type: 'rich_text' } }).then(r => r.json()))!.name;
  const other = await page.request.get('/api/records/case?fields=number,subject&limit=1').then(r => r.json()).then(r => r.records[0]);
  const number = `#${Number(other.number)}`, loaded: string[] = [];
  page.on('response', r => loaded.push(r.url()));

  await page.goto(`/o/account/${made.id}`);
  picture = (await page.screenshot({ clip: { x: 0, y: 0, width: 640, height: 240 } })).toString('base64');
  await page.getByRole('button', { name: 'All fields' }).click();
  await page.waitForLoadState('networkidle');
  const before = loaded.length;
  await page.getByRole('button', { name: 'Plan', exact: true }).click();
  await expect(plan(page)).toBeFocused();
  await expect.poll(() => loaded.slice(before).some(u => /chunk-.*\.js/.test(u))).toBe(true);

  await plan(page).pressSequentially(`# Kick-off\nThe **boiler** is \`late\`, see ${number}. @to`);
  await page.getByRole('option', { name: 'Tom Lindqvist' }).click();
  await plan(page).pressSequentially('will ask :tada');
  await expect(page.getByRole('option').first()).toContainText('tada');
  await page.keyboard.press('Enter');
  await plan(page).pressSequentially('\n[] Measure the hood\nOrder it\n\n');
  await paste(plan(page), { text: markdown });
  await expect(plan(page).getByRole('table')).toBeVisible();
  await paste(plan(page), { html: '<ul style="color:red"><li>From a page</li></ul><script>window.bad = 1</script>' });
  await page.keyboard.press('Enter');
  await page.keyboard.press('Enter');
  await plan(page).pressSequentially('/stat');
  await page.getByRole('option', { name: 'Status' }).click();
  await page.getByRole('textbox', { name: 'Status' }).fill('In review');
  await page.getByRole('radio', { name: 'Blue' }).click();
  await page.keyboard.press('Escape');
  await expect(plan(page)).toBeFocused();
  await paste(plan(page), { picture });
  await drawn(plan(page));

  await page.keyboard.press('Escape');
  await expect(plan(page)).toBeHidden();
  await page.reload();
  await page.getByRole('button', { name: 'All fields' }).click();
  await expect(page.getByText('A draft is not saved yet')).toBeVisible();
  await page.getByRole('button', { name: 'Go on' }).click();
  await drawn(plan(page));
  await shot(page, 'editor-write');
  await plan(page).press(key + 'Enter');
  await expect(plan(page)).toBeHidden();

  const read = page.locator('app-rich-field app-read');
  await page.reload();
  await read.getByRole('button', { name: 'Show all' }).click();
  await drawn(read);
  await expect(page.getByText('A draft is not saved yet')).toHaveCount(0);
  await expect(read.getByRole('link', { name: number })).toHaveAttribute('href', `/o/case/${other.id}`);
  await shot(page, 'editor-read');
  await read.getByRole('checkbox', { name: 'Measure the hood' }).click();
  await expect(read.getByRole('checkbox', { name: 'Measure the hood' })).toBeChecked();

  const theirs = await page.request.get(`/api/records/account/${made.id}?fields=${plans}`).then(r => r.json());
  await read.getByRole('heading', { name: 'Kick-off' }).click();
  await plan(page).getByText('Kick-off').click();
  await page.keyboard.press('End');
  await page.keyboard.type(', in May');
  const doc = theirs[plans];
  doc.content.push({ type: 'paragraph', content: [{ type: 'text', text: 'Theirs, meanwhile.' }] });
  expect((await page.request.patch(`/api/records/account/${made.id}`, { data: { values: { [plans]: doc } } })).ok()).toBe(true);
  await plan(page).press(key + 'Enter');
  await expect(page.getByText('Theirs, meanwhile.')).toBeVisible();
  await expect(plan(page).getByRole('heading', { name: 'Kick-off, in May' })).toBeVisible();
  await shot(page, 'editor-theirs');
  await page.getByRole('button', { name: 'Keep mine' }).click();
  await expect(read.getByRole('heading', { name: 'Kick-off, in May' })).toBeVisible();

  const tom = await browser.newContext({ baseURL: test.info().project.use.baseURL });
  await tom.addCookies([{ name: 'llocal_dev_as', value: '1', url: test.info().project.use.baseURL! }]);
  const unread = async () => (await tom.request.get('/api/notifications/count').then(r => r.json())).unread as number, had = await unread();
  await page.getByRole('textbox', { name: 'Write a note' }).click();
  await note(page).pressSequentially('Read the **plan**, @to');
  await page.getByRole('option', { name: 'Tom Lindqvist' }).click();
  await paste(note(page), { picture });
  await expect(note(page).locator('img[alt="hood.png"]')).toBeVisible();
  await note(page).press(key + 'Enter');
  const said = page.locator('.tl li', { has: page.locator('app-read') }).first();
  await expect(said.locator('.rt-at')).toHaveText('@Tom Lindqvist');
  await expect.poll(unread).toBe(had + 1);

  await said.hover();
  await said.getByRole('button', { name: 'React' }).click();
  await page.getByRole('button', { name: '👍', exact: true }).click();
  await expect(said.locator('.tl-r')).toHaveText(/👍\s*1/);
  await said.getByRole('button', { name: 'Edit or delete' }).click();
  await page.getByRole('menuitem', { name: 'Edit' }).click();
  await expect(page.locator('.tl').getByRole('textbox')).toBeFocused();
  await page.keyboard.type('Before Friday.');
  await page.keyboard.press(key + 'Enter');
  await expect(said).toContainText('Before Friday.');
  await expect(said).toContainText('edited');
  await shot(page, 'editor-comment');

  const lines = page.locator('.tl li'), oldest = page.getByRole('button', { name: 'Newest first' });
  await oldest.click();
  await expect(lines.last()).toContainText('Before Friday.');
  await expect(page.getByRole('textbox', { name: 'Write a note' })).toBeVisible();
  await page.getByRole('button', { name: 'Oldest first' }).click();

  await tom.close();
  expect(await page.evaluate(() => 'bad' in window)).toBe(false);
});
