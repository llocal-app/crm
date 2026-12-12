import { BrowserContext, Page, expect, test } from '@playwright/test';
import { phone, shot } from './kit';

// Knowledge: the articles by category, each saying by mark where it stands; one article
// written beside itself as the help center will show it; versions with what changed; and the
// rule that a draft never shows in the help center, whichever road is taken to it. The
// articles a test writes are its own and deleted after; the demo's are only read.

const base = () => test.info().project.use.baseURL!;
const as = (context: BrowserContext, who: number) => context.addCookies([{ name: 'llocal_dev_as', value: String(who), url: base() }]);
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

test('Knowledge: the articles by category, a draft and an internal one told apart by mark, and how readers answered', async ({ page }) => {
  const clean = watch(page);
  await page.goto('/o/article');
  await expect(page.getByRole('region', { name: 'Ovens & ranges' })).toContainText('Clear an E-34 error on a combi oven');
  const warranty = page.getByRole('region', { name: 'Warranty & billing' });
  await expect(warranty.getByRole('link', { name: /Change the card we bill/ }).locator('.st')).toHaveText('Draft');
  await expect(warranty.getByRole('link', { name: /Escalating to Tier 2/ })).toContainText('Internal');
  // "Was this helpful?" is a small picture on each article that has answers.
  const helped = page.getByRole('link', { name: /Clear an E-34 error/ });
  await expect(helped.getByRole('img')).toHaveAttribute('aria-label', '89%');
  await expect(helped).toContainText('31 of 35 helpful');
  // Each says when it last changed by its date: the help center grew over weeks.
  if (!phone()) await expect(helped.locator('time')).toHaveText(/^[A-Z][a-z]{2} \d{1,2}$/);
  await expect(page.locator('.btn.primary:visible')).toHaveCount(0);
  // The categories are said once, by the cards' heads, which are their filter.
  await expect(page.locator('.kn-bar .chip')).toHaveCount(0);
  // The help center the customers read is a press away at either width.
  await expect(page.getByRole('link', { name: 'Help center' }).filter({ visible: true })).toHaveAttribute('href', '/help');
  await shot(page, '22-knowledge');
  await page.getByRole('button', { name: 'Only Ovens & ranges' }).click();
  await expect(page.locator('.kn > section')).toHaveCount(1);
  await page.getByRole('button', { name: 'Showing Ovens & ranges. Show them all' }).click();
  await expect(page.getByRole('region', { name: 'Warranty & billing' })).toBeVisible();

  await page.getByRole('navigation', { name: 'Which articles' }).getByRole('link', { name: /^Drafts/ }).click();
  await expect(page.locator('.kn-row')).toHaveCount(1);
  await page.getByRole('navigation', { name: 'Which articles' }).getByRole('link', { name: /^All/ }).click();
  await page.getByRole('searchbox', { name: 'Find an article' }).fill('ice');
  await expect(page.locator('.kn-row')).toHaveText([/Clean an ice machine/]);
  await page.getByRole('searchbox', { name: 'Find an article' }).fill('espresso grinder');
  await expect(page.getByRole('heading', { name: 'No article like that' })).toBeVisible();
  await shot(page, '22-knowledge-none', false);
  await clean();
});

test('an article is written beside itself as readers will see it; a draft never shows in the help center; versions say what changed', async ({ page, browser }) => {
  const clean = watch(page);
  const title = 'Descale a combi oven';
  const made = await page.request.post('/api/records/article', { data: { values: { title, category: 'Ovens & ranges', visibility: 'public', body: '<p>Run the descaling cycle every month.</p>' } } }).then(r => r.json());
  mine.push(made.id);
  await page.goto(`/o/article/${made.id}`);
  await expect(page.getByRole('textbox', { name: 'Title' })).toHaveValue(title);
  await expect(page.locator('.ar-sub .st')).toHaveText('Draft');
  if (phone()) await page.getByRole('link', { name: 'Preview' }).click();
  const preview = page.getByLabel('As readers see it').locator('visible=true').last();
  await expect(preview.getByRole('heading', { name: title })).toBeVisible();
  await expect(preview).toContainText(`help › articles › ${made.slug}`);
  if (phone()) await page.getByRole('link', { name: 'Write' }).click();

  // The preview follows what is typed, and the draft is kept without a Save.
  const words = page.getByRole('textbox', { name: 'The article’s words' });
  await words.click();
  await page.keyboard.press('ControlOrMeta+End');
  await page.keyboard.type(' Use two bags of descaler for a 10-pan unit.');
  if (!phone()) await expect(preview).toContainText('Use two bags of descaler');
  await expect(page.locator('.ar-saved')).toContainText('Draft kept');
  await shot(page, '22-knowledge-article');
  // On a phone the preview is a tab of its own, and it says what was just typed.
  if (phone()) {
    await page.getByRole('link', { name: 'Preview' }).click();
    await expect(preview).toContainText('Use two bags of descaler');
    await shot(page, '22-knowledge-preview');
    await page.getByRole('link', { name: 'Write' }).click();
  }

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
  if (phone()) await page.getByRole('link', { name: 'Versions' }).click();
  else await page.getByRole('radio', { name: /^Versions/ }).click();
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

test('someone who may not change an article reads it as readers will, with its versions', async ({ page, context }) => {
  await as(context, 3);
  const clean = watch(page);
  await page.goto('/o/article');
  await page.getByRole('link', { name: /Escalating to Tier 2/ }).click();
  await expect(page.getByRole('heading', { level: 1, name: 'Escalating to Tier 2' })).toBeVisible();
  await expect(page.getByRole('heading', { level: 1 })).toHaveCount(1);
  await expect(page.getByRole('textbox', { name: 'Title' })).toHaveCount(0);
  await expect(page.getByRole('button', { name: /Publish/ })).toHaveCount(0);
  await expect(page.getByLabel('As readers see it').locator('visible=true').last()).toContainText('Internal: colleagues find it from a reply');
  await shot(page, '22-knowledge-reader');
  await clean();
});
