import { expect, Locator, test } from '@playwright/test';
import { clear, phone } from './kit';

// What every everyday screen keeps alike: where its content starts and how wide it runs, the
// bell's one count, and popovers that never lie on what they act on.

test('every page starts at the same left edge and runs the width it has', async ({ page }) => {
  test.skip(phone(), 'A phone is one column at its gutter');
  const edges: Record<string, number[]> = {};
  for (const [path, ready] of [
    ['/', '.h3:has(.h3-ag:not([role=status]))'],
    ['/o/opportunity?scope=all&f=[]', '.dt:has(a.name)'],
    ['/forecast', '.fc-deals:not([role=status])'],
    ['/tasks', '.tk-add'],
    ['/calendar', '.cal-time:not(.bone)'],
    ['/search?q=Brightwater', '.search:has(.tophit)'],
    ['/bin', 'crm-state, .sheet:not([role=status])'],
  ]) {
    await page.goto(path);
    await expect(page.locator(ready).first()).toBeVisible();
    edges[path] = await page.locator(ready).first().evaluate(el => {
      const box = el.getBoundingClientRect(), main = document.querySelector('main')!.getBoundingClientRect();
      return [Math.round(box.left - main.left), Math.round(main.right - box.right)];
    });
  }
  for (const [path, [left, right]] of Object.entries(edges)) {
    expect(left, `${path} starts at the gutter`).toBe(edges['/'][0]);
    expect(right, `${path} runs to the gutter on the right`).toBe(edges['/'][1]);
  }
});

test('the bell says one count, the same on every screen', async ({ page }) => {
  // The pill as the screen shows it, "0" where none stands; measured once the shell has asked.
  const shown = () => page.locator('.tool.bell').first().evaluate(b => b.querySelector('.count')?.textContent?.trim() ?? '0');
  const said = String((await (await page.request.get('/api/notifications/count')).json()).unread);
  for (const path of ['/', '/tasks', '/o/lead']) {
    await Promise.all([page.waitForResponse(/\/api\/notifications\/count/), page.goto(path)]);
    await expect.poll(shown).toBe(said);
  }
});

test('popovers on the everyday screens keep off their opener, the head, the table and the filled button', async ({ page }) => {
  test.skip(phone(), 'On a phone each is a sheet from the bottom');
  const each = async (opener: Locator) => test.step((await opener.getAttribute('aria-label')) ?? (await opener.innerText()), async () => {
    await opener.click();
    await clear(page, opener);
    await page.keyboard.press('Escape');
    await expect(page.locator('.cpop:popover-open')).toHaveCount(0);
  });
  await page.goto('/');
  await expect(page.locator('.h3-hero h1')).toBeVisible();
  await each(page.locator('button.bell'));
  await each(page.locator('.tools').getByRole('button', { name: 'New', exact: true }));

  await page.goto('/o/opportunity?scope=all&f=[]');
  await expect(page.locator('.dt tbody tr').first()).toBeVisible();
  await each(page.getByRole('button', { name: 'Add a filter' }));

  await page.goto('/forecast');
  await expect(page.locator('.fc-deals')).toBeVisible();
  for (const name of [/^Period:/, /^Whose:/]) await each(page.getByRole('button', { name }));

  await page.goto('/o/opportunity?scope=all&f=[]&q=Walk-in%20cooler%20replacement');
  await page.locator('.dt a.name').first().click();
  await each(page.getByRole('button', { name: /^More: / }));
});

test('the everyday screens keep their shape from a small phone to a wide window', async ({ page }) => {
  test.skip(phone(), 'one run walks every width');
  for (const width of [320, 390, 768, 1024, 1280, 1680]) {
    await page.setViewportSize({ width, height: 900 });
    for (const [path, ready] of [
      ['/', '.h3:has(.h3-ag:not([role=status]))'],
      ['/o/opportunity?scope=all&f=[]', width < 640 ? '.plist a' : '.dt:has(a.name)'],
      ['/o/opportunity?as=board', '.kc3:not(.bone)'],
      ['/forecast', '.fc-deals:not([role=status])'],
      ['/tasks', '.tk-add'],
      ['/calendar', '.cal-head'],
      ['/bin', 'crm-state, .sheet:not([role=status])'],
    ]) {
      await page.goto(path);
      await expect(page.locator(ready).first()).toBeVisible();
      const wrong = await page.evaluate(() => {
        const out: string[] = [];
        // The page never scrolls sideways: only a strip of chips or the board does, inside itself.
        if (document.documentElement.scrollWidth > document.documentElement.clientWidth) out.push(`the page is ${document.documentElement.scrollWidth} wide`);
        const strip = (el: Element) => !!el.closest('.brd, .stagestrip, .views, .h3-cards, .cal-time');
        for (const el of document.querySelectorAll<HTMLElement>('main h1, main .btn, main .kc3 .ft, main .fc-deal .a, main .h3-ag .e, main .binrow .btn, main .dt td.r')) {
          const r = el.getBoundingClientRect();
          if (!r.width || !r.height) continue;
          // A button's words and a figure are whole (a glyph may sit two pixels into a button's padding), and nothing that is pressed lies off the window.
          if (!el.matches('h1') && el.scrollWidth > el.clientWidth + 4) out.push(`cut: ${(el.textContent ?? '').trim().slice(0, 30) || el.className}`);
          if (!strip(el) && (r.right > document.documentElement.clientWidth + 1 || r.left < -1)) out.push(`off the window: ${(el.textContent ?? '').trim().slice(0, 30) || el.className}`);
        }
        return out;
      });
      expect(wrong, `${path} at ${width} pixels`).toEqual([]);
    }
  }
});
