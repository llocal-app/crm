import { Locator, Page, expect } from '@playwright/test';
import { phone, shot } from './kit';

// What every spec of the move holds its screens to: one track, one filled button.

/** The move's track: the step the person is at, and the figure it carries. One track on every screen of a move. */
export async function at(page: Page, step: string, note?: string | RegExp) {
  const track = page.getByRole('list', { name: 'The move, step by step' });
  await expect(track).toHaveCount(1);
  const now = track.locator('li[aria-current=step], li.bad');
  await expect(now).toHaveCount(1);
  await expect(now.locator('b')).toHaveText(step, { useInnerText: false });
  if (note !== undefined) await expect(now.locator('.meta')).toHaveText(note, { useInnerText: false });
  // A phone has no room under each node: the step is said under the rail instead.
  if (phone()) await expect(page.locator('.mv-here b')).toHaveText(step);
}
/** A step of the track, by its name: for what is done and what it says it did. */
export const step = (page: Page, name: string) => page.getByRole('list', { name: 'The move, step by step' }).locator('li', { has: page.locator('b', { hasText: new RegExp(`^${name}$`) }) });
/** At most one filled button on the page, and it is the one named. */
export async function filled(page: Page, name: string | RegExp) {
  const primary = page.locator('main .btn.primary:visible');
  await expect(primary).toHaveCount(1);
  await expect(primary).toHaveAccessibleName(name);
}

/** A screen photographed whole, from its top, whatever was pressed on it before. */
export async function whole(page: Page, name: string) {
  await page.evaluate(() => scrollTo(0, 0));
  await shot(page, name);
}

/** One part of a long screen, photographed as it is seen once scrolled to: what a phone's one screen of a whole page leaves out. */
export async function part(page: Page, of: Locator, name: string) {
  await of.evaluate((el, up) => { el.scrollIntoView({ block: 'start', behavior: 'instant' }); scrollBy({ top: -up, behavior: 'instant' }); }, phone() ? 72 : 132);
  await shot(page, name, false);
}
