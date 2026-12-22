import { Page, expect, test } from '@playwright/test';
import { shot } from './kit';

// Knowledge: the articles by category, each saying by mark where it stands; one article
// written beside itself as the help center will show it; versions with what changed; and the
// rule that a draft never shows in the help center, whichever road is taken to it. The
// articles a test writes are its own and deleted after; the demo's are only read.

const base = () => test.info().project.use.baseURL!;
const mine: number[] = [];
test.afterEach(async ({ browser }) => {
  const admin = (await browser.newContext({ baseURL: base() })).request;
  for (const id of mine.splice(0)) await admin.delete(`/api/records/article/${id}`);
});
/** Nothing the page asked of the CRM failed, and nothing scrolls sideways. */
function watch(page: Page) {
  const failed: string[] = [];
  page.on('response', r => { if (r.status() >= 400 && /\/api\//.test(r.url())) failed.push(`${r.status()} ${r.url()}`); });
  return async () => {
    expect(failed, 'no request failed').toEqual([]);
    expect(await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth), 'nothing scrolls sideways').toBeLessThanOrEqual(0);
  };
}

test('an article is written beside itself as readers will see it; a draft never shows in the help center; versions say what changed', async ({ page, browser }) => {
  const clean = watch(page);
  const title = 'Descale a combi oven';
  const made = await page.request.post('/api/records/article', { data: { values: { title, category: 'Ovens & ranges', visibility: 'public', body: '<p>Run the descaling cycle every month.</p>' } } }).then(r => r.json());
  mine.push(made.id);
  await page.goto(`/o/article/${made.id}`);
  await expect(page.getByRole('textbox', { name: 'Title' })).toHaveValue(title);
  await expect(page.locator('.ar-sub .st')).toHaveText('Draft');
  const preview = page.getByLabel('As readers see it').locator('visible=true').last();
  await expect(preview.getByRole('heading', { name: title })).toBeVisible();
  await expect(preview).toContainText(`help › articles › ${made.slug}`);

  // The preview follows what is typed, and the draft is kept without a Save.
  const words = page.getByRole('textbox', { name: 'The article’s words' });
  await words.click();
  await page.keyboard.press('ControlOrMeta+End');
  await page.keyboard.type(' Use two bags of descaler for a 10-pan unit.');
  await expect(preview).toContainText('Use two bags of descaler');
  await expect(page.locator('.ar-saved')).toContainText('Draft kept');
  await shot(page, '22-knowledge-article');

  // A draft is nowhere in the help center: not by its address, not by search.
  const stranger = await (await browser.newContext({ baseURL: base() })).newPage();
  await stranger.context().clearCookies();
  await stranger.goto(`/help/articles/${made.slug}`);
  await expect(stranger.getByRole('heading', { name: "This page isn't here" })).toBeVisible();
  await stranger.goto('/help/search?q=descale');
  await expect(stranger.getByText(title)).toHaveCount(0);

  // Published, it is there, as the first version.
  await expect(page.locator('.btn.primary:visible')).toHaveCount(1);
  await page.getByRole('button', { name: 'Publish', exact: true }).click();
  await expect(page.locator('.ar-sub .st')).toHaveText('Published');
  await expect(page.locator('.btn.primary:visible')).toHaveCount(0);
  await stranger.goto(`/help/articles/${made.slug}`);
  await expect(stranger.getByText('Use two bags of descaler for a 10-pan unit.')).toBeVisible();

  // Edited since: readers still see the first version, and Versions says what publishing would change.
  await words.click();
  await page.keyboard.press('ControlOrMeta+End');
  await page.keyboard.type(' Rinse twice afterwards.');
  await expect(page.locator('.ar-sub .st')).toHaveText('Edited since');
  await expect(page.locator('.ar-saved')).toContainText('Draft kept');
  await stranger.reload();
  await expect(stranger.getByText('Rinse twice afterwards.')).toHaveCount(0);
  await page.getByRole('radio', { name: /^Versions/ }).click();
  const versions = page.getByRole('region', { name: 'Versions' });
  await expect(versions.locator('.vs-d .new')).toHaveText(/Rinse twice afterwards\./);
  await expect(versions.getByRole('listitem').nth(1)).toContainText('Readers see this');
  await expect(versions.getByRole('listitem').first()).toContainText('Unpublished changes');
  for (const toast of await page.getByRole('button', { name: 'Dismiss' }).all()) await toast.click();
  await shot(page, '22-knowledge-versions');
  await page.getByRole('button', { name: 'Publish changes', exact: true }).click();
  await expect(versions.getByRole('listitem')).toHaveCount(2);
  await expect(versions.getByRole('listitem').first()).toContainText('v2');
  await expect(page.locator('.ar-sub .st')).toHaveText('Published');
  await stranger.reload();
  await expect(stranger.getByText('Rinse twice afterwards.')).toBeVisible();

  // Unpublished, it is gone from there, and a draft again here.
  await page.getByRole('button', { name: /^More: the help center/ }).click();
  await page.getByRole('menuitem', { name: 'Unpublish' }).click();
  await expect(page.locator('.ar-sub .st')).toHaveText('Draft');
  await stranger.reload();
  await expect(stranger.getByRole('heading', { name: "This page isn't here" })).toBeVisible();
  await stranger.context().close();
  await clean();
});
