import { expect, Page, test } from '@playwright/test';
import { frozen, shot, unique } from './kit';

frozen();

/** A field put into a well through its plus: what a finger does, and a pointer can. */
async function put(page: Page, well: string, field: string) {
  await page.getByRole('button', { name: `Add to ${well}` }).click();
  await page.getByPlaceholder('Find a field').first().fill(field);
  await page.getByRole('option', { name: field, exact: true }).click();
}

const drawn = (page: Page) => page.locator('.rp-chart app-chart');

test('a report is built from nothing by pointing, its chart changed, saved, reopened, drilled into, exported and deleted', async ({ page }) => {
  const name = unique('Deals by stage ');
  await page.goto('/reports/new');
  await expect(page.getByRole('heading', { name: 'What is it about?' })).toBeVisible();
  await shot(page, '19-report-new');
  await page.getByRole('button', { name: 'Opportunities' }).click();
  // With nothing asked yet it is a table of the records themselves.
  await expect(page.getByRole('radio', { name: 'A table' })).toHaveAttribute('aria-checked', 'true');
  await expect(page.locator('.rp-recs tbody tr').first()).toBeVisible();

  // A field dragged from the list into Rows: the well lights as it nears, and takes it.
  await page.getByLabel('Find a field to drag').fill('stage');
  const field = page.locator('.rp-f', { has: page.getByText('Stage', { exact: true }) }), well = page.locator('[data-well="rows"]');
  const from = (await field.boundingBox())!, to = (await well.boundingBox())!;
  await page.mouse.move(from.x + 40, from.y + from.height / 2);
  await page.mouse.down();
  await page.mouse.move(from.x + 60, from.y - 20, { steps: 4 });
  await page.mouse.move(to.x + to.width / 2, to.y + to.height / 2, { steps: 12 });
  await expect(well).toHaveClass(/over/);
  await shot(page, '19-report-build-drag', true, true);
  await page.mouse.up();
  await expect(page.locator('[data-well="rows"] .rp-c')).toContainText('Stage');
  await put(page, 'Values', 'Amount');
  await expect(page.locator('[data-well="values"] .rp-c')).toContainText('Amount');
  // By stage it is bars, each a stage with its sum; the picture chose itself.
  await expect(page.getByRole('radio', { name: 'Bars', exact: true })).toHaveAttribute('aria-checked', 'true');
  await expect(drawn(page).locator('.ch-row')).toHaveCount(6);
  // Open stages beside won and lost ones make no one total: none is drawn.
  await expect(page.locator('.rp-total')).toHaveCount(0);
  await shot(page, '19-report-build');

  // Only what is open: a filter, read back as part of the sentence. Still bars: a funnel is
  // offered only for a flow through the stages, which a count of where deals are now is not.
  await page.getByRole('group', { name: 'Which records' }).getByRole('button', { name: 'Add a filter' }).click();
  await page.getByPlaceholder('Find any field').fill('Closed');
  await page.getByRole('option', { name: 'Closed', exact: true }).click();
  await page.getByRole('button', { name: 'No', exact: true }).click();
  await expect(page.getByRole('group', { name: 'Which records' })).toContainText('Open');
  await expect(page.getByRole('radio', { name: 'Bars', exact: true })).toHaveAttribute('aria-checked', 'true');
  await expect(page.getByRole('radio', { name: 'A funnel' })).toHaveCount(0);
  await expect(drawn(page).locator('.ch-row')).toHaveCount(4);
  // Another chart is one press away, and stays chosen.
  await page.getByRole('radio', { name: 'One number' }).click();
  await expect(drawn(page).locator('.ch-num')).toBeVisible();
  await page.getByRole('radio', { name: 'Bars', exact: true }).click();
  await expect(drawn(page).locator('.ch-row')).toHaveCount(4);

  // Saved, as one's own.
  await page.getByRole('button', { name: 'Save', exact: true }).click();
  await page.getByRole('textbox', { name: 'Name', exact: true }).fill(name);
  await shot(page, '19-report-save', false, true);
  await page.getByRole('dialog', { name: 'Save the report' }).getByRole('button', { name: 'Save' }).click();
  await expect(page).toHaveURL(/\/reports\/\d+$/);
  await expect(page.getByRole('heading', { name })).toBeVisible();
  await expect(page.locator('.rp-acts > .btn', { hasText: 'Save' })).toBeDisabled();

  // Found again among one's own, as it was left: its filter, its rows, its chart.
  await page.goto('/reports');
  await page.getByRole('region', { name: 'Yours' }).getByRole('link', { name }).click();
  await expect(page.getByRole('group', { name: 'Which records' })).toContainText('Open');
  await expect(page.getByRole('radio', { name: 'Bars', exact: true })).toHaveAttribute('aria-checked', 'true');
  await expect(drawn(page).locator('.ch-row')).toHaveCount(4);

  // A bar opens the records behind it, as many as its group counts.
  const bar = drawn(page).locator('.ch-row').first();
  const count = +(await page.locator('.rp-tbl tbody tr.g').first().locator('.cnt').innerText());
  await bar.click();
  const behind = page.getByRole('dialog').filter({ has: page.locator('.rp-drill') });
  await expect(behind.locator('.rp-dfig')).toContainText(`${count} opportunities`);
  await expect(behind.locator('.rp-recs tbody tr').first()).toBeVisible();
  expect(await behind.locator('.rp-recs tbody tr').count()).toBe(Math.min(count, 25));
  // Its columns fit the dialog, none cut at its edge; and a phone keeps the figure it adds up.
  expect(await behind.locator('.rp-recs').evaluate(t => t.scrollWidth <= t.parentElement!.clientWidth + 1)).toBe(true);
  await expect(behind.locator('.rp-recs thead th:visible').filter({ hasText: 'Amount' })).toHaveCount(1);
  await shot(page, '19-report-drill', false);
  await behind.getByRole('button', { name: 'Close' }).click();
  // And a group of the table unfolds onto the same records.
  await page.locator('.rp-fold').first().click();
  await expect(page.locator('.rp-tbl tr.recs .rp-recs tbody tr').first()).toBeVisible();

  // Exported: the same records, as a file a spreadsheet reads.
  await page.getByRole('button', { name: 'Export, send and more' }).click();
  const link = await page.getByRole('menuitem', { name: 'Export the records' }).getAttribute('href');
  const file = await page.request.get(link!);
  expect(file.headers()['content-type']).toContain('text/csv');
  const lines = (await file.text()).trim().split('\n');
  expect(lines[0]).toContain('Opportunity Name');
  const total = await (await page.request.get(link!.replace('/export?', '/run?'))).json();
  expect(lines.length - 1).toBe(total.count);
  await page.keyboard.press('Escape');

  // Sent on a schedule: to the bell, said plainly, until a mailbox is connected.
  await page.getByRole('button', { name: 'Export, send and more' }).click();
  await page.getByRole('menuitem', { name: 'Send on a schedule' }).click();
  const sending = page.getByRole('dialog').filter({ hasText: 'How often' }).or(page.getByRole('dialog').filter({ has: page.locator('.rp-send') }));
  await expect(sending.locator('.rp-note')).toContainText('In each person’s bell, with a link to the report. No mail goes until a mailbox is connected.');
  // That no mail goes is said where one looks, never behind an (i).
  await expect(sending.locator('.rp-note .tip')).toHaveCount(0);
  // A report kept as one's own is offered to oneself alone: nobody is offered who could not open it.
  await expect(sending.locator('.rp-to .chip')).toHaveCount(1);
  await expect(sending.locator('.rp-to .chip')).toContainText('Me');
  // Why, and the way on: it is shared here, and then the people who can open it are offered.
  await expect(sending.locator('.rp-shareto')).toContainText('Only you can open this report. Share it to send it to others.');
  await shot(page, '19-report-send', false);
  await sending.locator('.rp-shareto').getByRole('button', { name: 'Share', exact: true }).click();
  await page.getByRole('button', { name: 'Share with someone' }).last().click();
  await page.getByRole('button', { name: 'Everyone', exact: true }).last().click();
  await expect(sending.locator('.rp-shareto')).toHaveCount(0);
  await expect.poll(() => sending.locator('.rp-to .chip').count()).toBeGreaterThan(1);
  await sending.getByRole('button', { name: 'Start sending' }).click();
  await expect(page.locator('.toast').last()).toContainText('Every Monday at 8:00 AM, in each person’s bell');
  await page.getByRole('button', { name: 'Export, send and more' }).click();
  await page.getByRole('menuitem', { name: 'Send on a schedule' }).click();
  await page.getByRole('button', { name: 'Stop sending' }).click();

  // Deleted, for the next run.
  await page.getByRole('button', { name: 'Export, send and more' }).click();
  await page.getByRole('menuitem', { name: 'Delete' }).click();
  await page.getByRole('dialog').getByRole('button', { name: 'Delete' }).click();
  await expect(page).toHaveURL(/\/reports$/);
  await expect(page.getByRole('link', { name })).toHaveCount(0);
});
