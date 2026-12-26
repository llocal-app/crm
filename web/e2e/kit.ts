import { expect, Locator, Page, Route, test } from '@playwright/test';

/** The run's width: a phone's, or a computer's. */
export const phone = () => test.info().project.name === 'p390';

/**
 * A name as a person would write it. A run that photographs has a fresh CRM for each width,
 * so the word is enough; a run that drives both widths through one CRM tells them apart
 * with a suffix, and photographs nothing.
 */
export const unique = (word: string) => (process.env['SHOTS'] ? word : `${word}${test.info().project.name.slice(0, 1)}${Date.now() % 1000000}`);
/** What a name with a machine's suffix, a test's own address or a test's marker word looks like: never in a photograph. */
export const machine = /[a-z][dp]\d{3,6}\b|_[a-z]?\d{4,}__c|localhost|127\.0\.0\.1|\b(?:Note|Key|Spam|Lost|Evil|Test)mark\b/;

/** With SHOTS set, the state on screen as `<name>.<width>.png`, and as `.dark.png` beside it: a computer's whole page, a phone's screen. Still leaves the pointer where it is. */
export async function shot(page: Page, name: string, whole = !phone(), still = false) {
  const dir = process.env['SHOTS'];
  if (!dir) return;
  await page.evaluate(() => document.fonts.ready);
  const debris = machine.exec(await page.locator('body').innerText());
  if (debris) throw new Error(`${name} would show a machine's name: ${debris[0]}`);
  if (!still) await page.mouse.move(0, 0);
  // A page scrolled down is photographed as it is seen: whole, the bar that stays at the top would be drawn across its middle.
  const fullPage = whole && !(await page.evaluate(() => scrollY)), looks = await page.evaluate(() => (document.documentElement.dataset['look'] ? ['light', 'dark'] as const : ['light'] as const));
  for (const look of looks) {
    await page.emulateMedia({ colorScheme: look });
    if (looks.length > 1) await expect(page.locator('html')).toHaveAttribute('data-look', look);
    await page.screenshot({ path: `${dir}/${name}.${test.info().project.name}${look === 'dark' ? '.dark' : ''}.png`, fullPage, animations: 'disabled', caret: 'hide' });
  }
  await page.emulateMedia({ colorScheme: 'light' });
}

/**
 * Now, by the CRM's clock: the moment CRM_CLOCK stops it at, or else the machine's, which the CRM
 * reads too. A spec that works out what a screen should say from the time reads it here, never
 * from node's own clock, so it holds at any CRM_CLOCK.
 */
export const now = () => Date.parse(process.env['CRM_CLOCK'] ?? '') || Date.now();

/**
 * With CRM_CLOCK set, the browser's clock stands at the moment the CRM's does: figures that move
 * with the time (a pace, a week so far) read the same at every width and in every photograph.
 */
export function frozen() {
  test.beforeEach(async ({ page }) => {
    const at = process.env['CRM_CLOCK'];
    if (at) await page.clock.setFixedTime(new Date(at));
  });
}


/** Holds every answer to a matching request until released: to see what waits looks like. */
export async function hold(page: Page, match: RegExp) {
  const held: Route[] = [];
  let open = false;
  await page.route(match, r => (open ? r.continue() : held.push(r)));
  return async () => {
    open = true;
    await page.unroute(match);
    for (const r of held) await r.continue().catch(() => undefined);
  };
}

/**
 * An open popover on a computer hangs by its opener, a layer over the page: it lies on neither
 * its opener nor the line its opener stands in, nor on a record's head unless it was opened
 * from inside it, and it stays inside the window. Only where no place by its opener fits is it a
 * sheet at the window's right.
 */
export async function clear(page: Page, opener: Locator) {
  if (phone()) return;
  // Measured where it rests: after it has risen into place. An animation its content cancels by changing (a list come in) has nothing left to wait on.
  await page.locator('.cpop:popover-open').first().evaluate(el => Promise.all(el.getAnimations({ subtree: true }).map(a => a.finished.catch(() => undefined))));
  const wrong = await opener.evaluate(o => {
    const el = document.querySelector<HTMLElement>('.cpop:popover-open')!, pop = el.getBoundingClientRect();
    if (el.classList.contains('side')) {
      // A sheet stands under the shell's bar at the window's right, and the page narrows beside it.
      const bar = document.querySelector('.top')!.getBoundingClientRect(), page = document.querySelector('main')!.getBoundingClientRect();
      return Math.round(pop.right) === innerWidth && Math.round(pop.top) === Math.round(bar.bottom) && Math.round(pop.bottom) >= innerHeight && page.right <= pop.left + 1 ? [] : ['a side sheet out of its place'];
    }
    const meets = (a: DOMRect, b: DOMRect) => a.left < b.right && b.left < a.right && a.top < b.bottom && b.top < a.bottom;
    const out: string[] = [], at = o.getBoundingClientRect(), line = o.closest('li, tr, [role=row], .card-h, .pth-row')?.getBoundingClientRect();
    if (meets(pop, at)) out.push('its opener');
    if (line && line.height <= 72 && meets(pop, line)) out.push('the line its opener stands in');
    for (const k of document.querySelectorAll<HTMLElement>('.hd-top')) if (!k.contains(o) && meets(pop, k.getBoundingClientRect())) out.push('a record’s head');
    if (pop.left < 0 || pop.top < 0 || pop.right > document.documentElement.clientWidth || pop.bottom > innerHeight) out.push('the window’s edge');
    // It touches what opened it: no farther than a finger's width from its opener or that line.
    const near = line && line.height <= 72 ? line : at;
    if (Math.min(Math.abs(pop.top - near.bottom), Math.abs(near.top - pop.bottom), Math.abs(pop.left - at.right), Math.abs(at.left - pop.right)) > 12) out.push('away from its opener');
    return out;
  });
  expect(wrong).toEqual([]);
}

/** The page never scrolls sideways, and on a phone its bar stays where it is, in view. */
export async function flat(page: Page) {
  const wide = await page.evaluate(() => document.documentElement.scrollWidth);
  expect(wide, 'the page scrolls sideways').toBeLessThanOrEqual(page.viewportSize()!.width);
  if (phone()) await expect(page.locator('nav.dock')).toBeInViewport({ ratio: 1 });
}

/** What another system calls things, never shown to a person on the move's pages: its ids, its API names, a raw amount, the CRM's plumbing. */
export const plumbing = /\b\w+__c\b|\b00[0-9A-Z][A-Za-z0-9]{1,15}\b|\b\d{5,}\.\d{2}\b|sealing key|IMPORT\.md|(?:^|\n|from |· )(?:organizations|users|tickets|comments)\b/m;
export async function wordless(page: Page) {
  const said = plumbing.exec(await page.locator('main').innerText());
  expect(said?.[0], 'a machine name on the page').toBeUndefined();
}

/** A confirmation that takes something away: its act in ink, not the filled blue, and the way out beside it, on a phone too. */
export async function quietly(out: Locator, act: Locator) {
  await expect(out).toBeVisible();
  await expect(act).toBeVisible();
  expect(await act.evaluate(b => b.classList.contains('primary'))).toBe(false);
  // Ink: a dark ground with no hue, where the accent would be blue.
  const [r, g, b] = (await act.evaluate(el => getComputedStyle(el).backgroundColor)).match(/\d+/g)!.map(Number);
  expect(Math.max(r, g, b), 'the act is ink').toBeLessThan(80);
  expect(Math.max(r, g, b) - Math.min(r, g, b), 'the act has no hue').toBeLessThan(16);
}
