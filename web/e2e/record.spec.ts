import { expect, Page, test } from '@playwright/test';
import { frozen, clear, phone, shot, unique } from './kit';

// The browser reads the time from the CRM’s clock: one now on every screen.
frozen();

// A record: its head and its one filled button, the composer (a call with a follow-up, a
// note that names a colleague, a file), the timeline (a task done in one tap, a kind picked,
// an agent's change taken back, what others do arriving), a stage that needs something,
// closing, a lead and Convert, an account, a field changed where it stands, and what
// a Viewer is left with. Each at a computer's width and a phone's. What a test makes it takes
// away again, so the demo company is left as the seed made it.

/** Opens a record of an object by its name, as the list finds it. */
export async function open(page: Page, object: string, name: string) {
  await page.goto(`/o/${object}?scope=all&f=[]&q=${encodeURIComponent(name)}`);
  await page.locator(phone() ? '.plist a' : '.dt a.name', { has: page.getByText(name, { exact: true }) }).first().click();
  await expect(page.getByRole('heading', { level: 1, name })).toBeVisible();
  return page.url();
}

/** A number nobody has: a run that photographs has a CRM of its own at each width, so the same numbers come at both and the two pictures agree. */
let dialed = 0;
const dial = () => `(303) 555-${process.env['SHOTS'] ? String(4100 + dialed++) : String(Date.now()).slice(-4)}`;
const more = (page: Page) => page.getByRole('button', { name: /^More:/ }).click();
/** What a test made: taken away when it ends, with the tasks and events written on it. */
const mine: [string, number][] = [];
async function make(page: Page, object: string, values: Record<string, unknown>) {
  const rec = await page.request.post(`/api/records/${object}`, { data: { values } }).then(r => r.json());
  mine.push([object, rec.id]);
  return rec;
}
test.afterEach(async ({ request }) => {
  for (const [object, id] of mine.splice(0).reverse()) {
    for (const kind of ['task', 'event']) {
      for (const field of ['what_id', 'who_id']) {
        const on = await request.get(`/api/records/${kind}?scope=all&limit=100&filter=${encodeURIComponent(JSON.stringify([{ field, op: '=', value: id }]))}`).then(r => r.json());
        for (const t of on.records ?? []) await request.delete(`/api/records/${kind}/${t.id}`);
      }
    }
    await request.delete(`/api/records/${object}/${id}`);
  }
});
const found = async (page: Page, object: string, name: string) => (await page.request.get(`/api/records/${object}?scope=all&limit=20&q=${encodeURIComponent(name)}`).then(r => r.json())).records.find((r: any) => r.name === name || r.subject === name);
const visit = async (page: Page, object: string, id: number) => { await page.goto(`/o/${object}/${id}`); await expect(page.getByRole('heading', { level: 1 })).toBeVisible(); };
const details = async (page: Page) => { if (phone()) await page.getByRole('link', { name: 'Details' }).click(); };
const activity = async (page: Page) => { if (phone()) await page.getByRole('link', { name: 'Activity' }).click(); };
/** Nothing scrolls sideways. */
const fits = async (page: Page) => expect(await page.evaluate(() => document.documentElement.scrollWidth > document.documentElement.clientWidth)).toBe(false);
/** Where the filled button stands: the path's end or the head on a computer, the pinned bar on a phone. */
const acts = (page: Page) => page.locator(phone() ? '.actbar' : '.pth-acts, .hd-a');
const next = (page: Page) => page.getByRole('list', { name: 'Next', exact: true });
const earlier = (page: Page) => page.getByRole('list', { name: 'Earlier' });
/** Opens the composer as a kind: its glyph on a computer; on a phone the pinned note field, then the kind in the sheet. */
async function compose(page: Page, kind: 'Write a note' | 'Log a call' | 'Add a task' | 'Add an event') {
  if (phone()) {
    await page.locator('.actbar .notef').click();
    if (kind !== 'Write a note') await page.getByRole('radio', { name: kind }).click();
  } else if (kind === 'Write a note') {
    await page.getByRole('textbox', { name: 'Write a note' }).click();
  } else {
    await page.getByRole('button', { name: kind }).click();
  }
}
/** A deal of the person's own, at a stage, with someone to call. */
async function deal(page: Page, word: string, more: Record<string, unknown> = {}) {
  const [account, owen] = [await found(page, 'account', 'Elm Street Bistro'), await found(page, 'contact', 'Owen Brandt')];
  const made = await make(page, 'opportunity', { name: word, stage_id: 4, close_date: '2027-03-01', account_id: account.id, amount: 2_150_000, ...more });
  await make(page, 'opportunity_contact_role', { opportunity_id: made.id, contact_id: owen.id, role: 'Decision Maker', is_primary: true });
  return made;
}

test('an opportunity: the overdue call is the one filled button; the head says each value by its mark', async ({ page }) => {
  await open(page, 'opportunity', 'Walk-in cooler replacement');
  const call = acts(page).getByRole('link', { name: 'Call Dana' });
  await expect(call).toHaveClass(/primary/);
  await expect(call).toHaveAttribute('href', /^tel:/);
  await expect(page.locator('.btn.primary:visible')).toHaveCount(1);
  await expect(page.getByRole('button', { name: 'Mark stage complete' }).filter({ visible: true })).not.toHaveClass(/primary/);
  await expect(page.locator('.hd')).toContainText(/60%.*in \d+ days.*\$48,500/s);
  await expect(page.locator('.hd-own')).toContainText('Maya Okafor');
  await expect(next(page)).toContainText('Call Dana Reyes about the delivery date');
  await expect(next(page)).toContainText('Yesterday');
  await expect(earlier(page)).toContainText('Dana Reyes, reached');
  await expect(earlier(page)).toContainText('through Claude');
  // The person reading is called one way on every line of a timeline, whatever the line is: her note, her call, her
  // changes and the record's making all say You, and none says her name.
  await expect(earlier(page)).not.toContainText('Maya Okafor');
  await expect(earlier(page)).toContainText('You, through Claude');
  expect((await earlier(page).locator('.tl-i.chg .tl-m').allInnerTexts()).filter(by => !/^You\b/.test(by.trim()))).toEqual([]);
  await expect(earlier(page).getByRole('button', { name: 'Undo' })).toBeVisible();
  // The step's need, met, says what the next step is: a value to read, and a press away from changing.
  await expect(page.locator('.needb.said:visible')).toHaveText('Next step: Call Dana Reyes');
  // Who follows it is said in a word beside their faces, never a bell beside the shell's own.
  if (!phone()) await expect(page.locator('.flw')).toContainText('Following');
  await shot(page, '04-opportunity');
  await details(page);
  for (const word of ['Best case', 'Call Dana Reyes', 'Decides', 'Walk-in cooler, 10 × 14 ft', 'Q-1', 'Site survey.pdf', 'Harbor Street']) await expect(page.locator('.rc-side')).toContainText(word);
  await expect(page.locator('.rc-side')).not.toContainText(/Best Case|Decision Maker|Contact Roles/);
  if (phone()) await shot(page, '04-opportunity-details');
  await fits(page);
  await page.getByRole('button', { name: 'All fields' }).click();
  await expect(page.locator('.fl').first()).toContainText('Forecast category');
  // On a phone the photograph starts at the tabs, whole under the bar: never their underline alone peeking out under it.
  if (phone()) await page.locator('nav.rtabs').evaluate(el => scrollTo(0, el.getBoundingClientRect().top + scrollY - document.querySelector('header.top')!.getBoundingClientRect().height));
  await shot(page, '04-opportunity-fields', false);
});

test('the composer: a call with how it went and a follow-up in one act; the task is done in one tap', async ({ page }) => {
  const made = await deal(page, 'Ice machines');
  await visit(page, 'opportunity', made.id);
  await compose(page, 'Log a call');
  const form = page.getByRole('form', { name: 'Log call' });
  await expect(form.getByRole('combobox', { name: 'Who it was with' })).toHaveValue(/\d+/);
  await form.getByRole('radio', { name: 'Left a message' }).click();
  await form.getByRole('textbox', { name: 'Minutes it took' }).fill('3');
  await form.getByRole('textbox', { name: 'What was said' }).fill('Asked her to call back about the delivery window.');
  await form.getByRole('textbox', { name: 'Follow-up task' }).fill('Send the spec sheet');
  await expect(form.getByRole('switch', { name: 'Add this task' })).toHaveAttribute('aria-checked', 'true');
  await expect(page.locator('.btn.primary:visible')).toHaveCount(1);
  await expect(form.getByRole('button', { name: /^Log call/ })).toHaveClass(/primary/);
  await form.getByRole('textbox', { name: 'What was said' }).press('ControlOrMeta+Enter');
  await expect(form).toBeHidden();
  await expect(earlier(page)).toContainText('Owen Brandt, left a message');
  await expect(earlier(page)).toContainText('3m');
  await expect(next(page)).toContainText('Send the spec sheet');

  await page.getByRole('button', { name: 'Done: Send the spec sheet' }).click();
  // Nothing is next now, and the path already asks for the next step: Next is not drawn at all.
  await expect(page.getByRole('button', { name: 'Done: Send the spec sheet' })).toHaveCount(0);
  await expect(earlier(page).getByRole('link', { name: 'Send the spec sheet' })).toBeVisible();
});

test('a task and an event from the composer, by keys', async ({ page }) => {
  const made = await deal(page, 'Prep tables');
  await visit(page, 'opportunity', made.id);
  await compose(page, 'Add a task');
  await page.getByRole('textbox', { name: 'Task' }).fill('Measure the dish room');
  await page.getByRole('radio', { name: 'Meeting' }).click();
  await page.getByRole('textbox', { name: 'Task' }).press('ControlOrMeta+Enter');
  await expect(next(page)).toContainText('Measure the dish room');
  await compose(page, 'Add an event');
  await page.getByRole('textbox', { name: 'Event' }).fill('Walk the site');
  await page.getByRole('textbox', { name: 'Where' }).fill('Harbor Street');
  await page.getByRole('textbox', { name: 'Event' }).press('ControlOrMeta+Enter');
  await expect(next(page)).toContainText('Walk the site');
  await expect(next(page)).toContainText('Harbor Street');
  // Nothing typed, and Escape puts the composer away.
  await compose(page, 'Add a task');
  await page.getByRole('textbox', { name: 'Task' }).press('ControlOrMeta+Enter');
  await expect(page.getByRole('alert')).toContainText('Say what is to be done.');
  await page.keyboard.press('Escape');
  await expect(page.getByRole('form', { name: 'Add task' })).toBeHidden();
});

test('a note names a colleague with @, offered only those who may read the record', async ({ page }) => {
  const account = await make(page, 'account', { name: 'Juniper Deli', industry: 'Hospitality' });
  await visit(page, 'account', account.id);
  await compose(page, 'Write a note');
  const box = page.getByRole('textbox', { name: 'Note', exact: true });
  await box.pressSequentially('Worth a visit. @to');
  await expect(page.getByRole('option', { name: 'Tom Lindqvist' })).toBeVisible();
  await page.keyboard.press('Enter');
  await expect(box).toHaveText('Worth a visit. @Tom Lindqvist');
  await box.press('ControlOrMeta+Enter');
  await expect(earlier(page).locator('.rt-at')).toHaveText('@Tom Lindqvist');

  const made = await deal(page, 'Bar refrigeration, phase two');
  await visit(page, 'opportunity', made.id);
  await compose(page, 'Write a note');
  await box.pressSequentially('Can you price this? @sam');
  await expect(page.getByRole('listbox')).toHaveCount(0);
  await expect(page.getByRole('option', { name: 'Sam Idowu' })).toHaveCount(0);
});

test('a file dropped on the composer, or picked, is on the record', async ({ page }) => {
  const account = await make(page, 'account', { name: 'Sage Hill Market' });
  await visit(page, 'account', account.id);
  if (phone()) {
    await compose(page, 'Write a note');
    await page.getByLabel('Files to attach').setInputFiles({ name: 'Layout.pdf', mimeType: 'application/pdf', buffer: Buffer.from('%PDF-1.4 layout') });
    await expect(page.getByRole('textbox', { name: 'Note', exact: true })).toContainText('Layout.pdf');
    await page.getByRole('button', { name: /^Add note/ }).click();
    await expect(earlier(page).getByRole('link', { name: 'Layout.pdf' })).toBeVisible();
  } else {
    const dropped = await page.evaluateHandle(() => { const d = new DataTransfer(); d.items.add(new File(['%PDF-1.4 layout'], 'Layout.pdf', { type: 'application/pdf' })); return d; });
    await page.locator('.cmp').dispatchEvent('dragover', { dataTransfer: dropped });
    await expect(page.locator('.cmp')).toHaveClass(/over/);
    await page.locator('.cmp').dispatchEvent('drop', { dataTransfer: dropped });
    await expect(page.getByText('Added “Layout.pdf”')).toBeVisible();
  }
  await details(page);
  await expect(page.getByRole('region', { name: 'Files' })).toContainText('Layout.pdf');
});

test('the timeline: one kind at a time, more of the past as its end is reached, and what someone else writes arriving', async ({ page, browser }) => {
  await open(page, 'opportunity', 'Walk-in cooler replacement');
  await page.getByRole('button', { name: 'Calls' }).click();
  await expect(earlier(page).locator('.tl-i')).toHaveCount(1);
  await expect(earlier(page)).toContainText('Dana Reyes, reached');
  await page.getByRole('button', { name: 'Calls' }).click();
  await expect(earlier(page)).toContainText('Created');

  const account = await make(page, 'account', { name: 'Old Mill Tavern' });
  for (let i = 1; i <= 24; i++) await page.request.post(`/api/records/account/${account.id}/activities`, { data: { kind: 'note', body: `Note ${i}`, occurred_at: new Date(Date.now() - (30 - i) * 3_600_000).toISOString().slice(0, 19) + 'Z' } });
  await visit(page, 'account', account.id);
  await expect(earlier(page)).toContainText('Note 24');
  await earlier(page).locator('.tl-i').last().scrollIntoViewIfNeeded();
  await expect(earlier(page).getByText('Note 1', { exact: true })).toBeVisible();
  await expect(earlier(page).locator('.tl-i').last()).toContainText('Created');

  const other = await browser.newPage();
  await other.request.post(`/api/records/account/${account.id}/activities`, { data: { kind: 'note', body: 'Their chef called while you were out.' }, headers: { cookie: 'llocal_dev_as=1' } });
  await expect(earlier(page).locator('.tl-i').first()).toContainText('Tom Lindqvist');
  await expect(earlier(page).locator('.tl-i').first()).toContainText('Their chef called while you were out.');
  await expect(earlier(page).locator('.tl-i.fresh')).toHaveCount(1);
  await other.close();
});

test('a change an agent made says through what, and Undo takes it back', async ({ page }) => {
  const made = await deal(page, 'Reach-in freezers');
  await page.request.post('/_mcp', { data: { jsonrpc: '2.0', id: 1, method: 'tools/call', params: { name: 'update_record', arguments: { object: 'opportunity', id: made.id, values: { close_date: '2027-03-15' } } } } });
  await visit(page, 'opportunity', made.id);
  await expect(page.locator('.hd')).toContainText('Mar 15, 2027');
  await expect(earlier(page).locator('.tl-i').first()).toContainText('through llocal-dev');
  await earlier(page).getByRole('button', { name: 'Undo' }).click();
  await expect(page.locator('.hd')).toContainText('Mar 1, 2027');
});

test('a stage that cannot be completed says why before it is tried: its needs hang under the path, each done where it hangs, and the head follows the server', async ({ page }) => {
  const made = await deal(page, 'Dish machine');
  await visit(page, 'opportunity', made.id);
  await expect(page.locator('.hd')).toContainText('60%');
  // Nothing was pressed, and the page already knows: Negotiation needs a next step. Mark stage complete stands at rest
  // with its reason in words, and the one filled button is the need that unblocks it.
  const complete = page.locator(phone() ? '.pth-mini' : '.pth-acts').getByRole('button', { name: phone() ? 'Complete' : 'Mark stage complete' });
  await expect(complete).toBeDisabled();
  await expect(page.locator(phone() ? '.pth-mini .msc-why' : '.pth-acts .msc-why')).toHaveText('Needs next step');
  const needs = page.getByRole('list', { name: 'Before Negotiation' }).filter({ visible: true });
  // On a computer the need is filled where it hangs, under the step the record is at; on a phone it is the pinned bar and the
  // stage card's reason, and not said a third time where it hangs.
  await expect(needs.getByRole('listitem').filter({ hasText: 'Add the next step' })).toHaveCount(phone() ? 0 : 1);
  const unblock = phone() ? acts(page).getByRole('button', { name: 'Add the next step' }) : needs.getByRole('button', { name: 'Add the next step' });
  await expect(unblock).toHaveClass(/primary/);
  await expect(page.locator('.btn.primary:visible')).toHaveCount(1);
  if (!phone()) {
    const [step, hung] = [await page.locator('.ps.now').boundingBox(), await unblock.boundingBox()];
    expect(hung!.y).toBeGreaterThan(step!.y + step!.height);
    await expect(page.locator('.pth-acts').getByRole('button', { name: 'Add the next step' })).toHaveCount(0);
    // A blocked stage pressed on the path says why.
    await page.locator('.pth .ps-b', { hasText: 'Negotiation' }).click();
    await expect(page.getByRole('status').filter({ hasText: 'Negotiation can’t start without a next step.' })).toBeVisible();
  }
  await details(page);
  await expect(page.locator('.rc-side')).toContainText('Best case');
  await unblock.click();
  const fix = page.getByRole('form', { name: 'Add the next step' });
  await expect(fix).toContainText('Negotiation can’t start without a next step.');
  if (!phone()) await clear(page, unblock);
  await fix.getByRole('textbox', { name: 'Next step' }).fill('Countersign the order');
  await fix.getByRole('textbox', { name: 'Next step' }).press('Enter');
  await expect(fix).toBeHidden();
  if (phone() || (await page.locator('.ps.now').innerText()).includes('Proposal')) {
    // Met where it hung, it ticks and says what it now holds, and completing the stage is the filled button again.
    await expect(needs.locator('.needs.done')).toHaveText('Next step: Countersign the order');
    const go = acts(page).getByRole('button', { name: 'Mark stage complete' });
    await expect(go).toHaveClass(/primary/);
    await expect(page.locator('.msc-why:visible')).toHaveCount(0);
    await go.click();
  }
  await expect(page.locator(phone() ? '.pth-mini' : '.ps.now')).toContainText('Negotiation');
  if (!phone()) await expect(page.locator('.ps.just')).toHaveCount(1);
  // How likely and the forecast moved with the stage: the page draws what the server answered.
  await expect(page.locator('.hd')).toContainText('80%');
  await expect(page.locator('.hd')).not.toContainText('60%');
  await expect(page.locator('.rc-side')).toContainText('Commit');
  await expect(page.locator('.rc-side')).not.toContainText('Best case');
  await activity(page);
  await expect(earlier(page).locator('.stagechange').first()).toContainText('Negotiation');
});

test('closing: Won or Lost from the path’s end; Lost asks why and to whom, and the head follows', async ({ page }) => {
  const made = await deal(page, 'Range line', { stage_id: 5, next_step: 'Email the redlines' });
  await visit(page, 'opportunity', made.id);
  if (phone()) {
    await more(page);
    await page.getByRole('menuitem', { name: 'Close' }).click();
  } else {
    await page.getByRole('button', { name: 'Won / Lost' }).click();
    await expect(page.locator('.ps.picked')).toHaveCount(1);
    await expect(page.locator('.ps.now:not(.picked)')).toHaveCSS('box-shadow', 'none');
  }
  const form = page.getByRole('form', { name: 'Close this record' });
  // Neither is chosen for the person: the button waits for Won or Lost.
  await expect(form.getByRole('radio', { checked: true })).toHaveCount(0);
  await expect(form.getByRole('button', { name: 'Close', exact: true })).toBeDisabled();
  await form.getByText('Won', { exact: true }).click();
  await expect(form.getByRole('button', { name: 'Close as won' })).toBeEnabled();
  await form.getByText('Lost', { exact: true }).click();
  const close = form.getByRole('button', { name: 'Close as lost' });
  await expect(close).toBeDisabled();
  await form.getByLabel('Reason').selectOption('Price');
  await form.getByLabel('Lost to').fill('Northline Supply');
  await form.getByRole('textbox', { name: 'A note' }).fill('They undercut us on the install.');
  await expect(close).toHaveClass(/primary/);
  await expect(page.locator('.btn.primary:visible')).toHaveCount(1);
  await close.click();
  await expect(form).toBeHidden();
  await expect(page.locator(phone() ? '.pth-mini' : '.ps.closing.now')).toContainText('Closed Lost');
  await expect(page.locator('.hd')).not.toContainText('80%');
  await expect(page.locator('.btn.primary:visible')).toHaveCount(0);
  await expect(earlier(page)).toContainText('They undercut us on the install.');
  await details(page);
  for (const word of ['Omitted', 'Price', 'Northline Supply']) await expect(page.locator('.rc-side')).toContainText(word);
  await expect(page.locator('.rc-side')).not.toContainText('Commit');
});

test('a lead: its score in words, a possible match, Convert filled; ending it asks only its reason', async ({ page }) => {
  await open(page, 'lead', 'Renee Castillo');
  await expect(page.locator('.hd')).toContainText('Hot');
  await expect(page.locator('.hd')).toContainText('scores 82');
  // What earned it is said on a press, at either width.
  await page.locator('.hd :is(.heat, .pm-heat):visible').click();
  await expect(page.getByRole('dialog', { name: 'What the score is' })).toContainText(/Owns the business\s*\+30/);
  await page.keyboard.press('Escape');
  await page.evaluate(() => (document.activeElement as HTMLElement | null)?.blur());
  await expect(page.locator('.match:visible')).toContainText('Castillo Catering Group');
  await expect(page.locator('.match:visible')).toContainText('Possible match · same domain');
  await expect(acts(page).getByRole('button', { name: 'Convert', exact: true })).toHaveClass(/primary/);
  await expect(page.locator('.btn.primary:visible')).toHaveCount(1);
  await expect(page.locator(phone() ? '.actbar a[href^="tel:"]' : '.hd-reach a[href^="tel:"]')).toBeVisible();
  await expect(next(page)).toContainText('Call Renee back');
  await expect(earlier(page)).toContainText('Renee Castillo, no answer');
  await shot(page, '12-lead');
  await fits(page);

  const lead = await make(page, 'lead', { first_name: 'Wes', last_name: 'Marlow', company: 'Marlow Diner', status: 'Working' });
  await visit(page, 'lead', lead.id);
  if (phone()) {
    await more(page);
    await page.getByRole('menuitem', { name: 'Mark unqualified' }).click();
  } else {
    await page.getByRole('button', { name: 'Unqualified' }).click();
  }
  const form = page.getByRole('form', { name: 'Mark this lead unqualified' });
  await expect(form.getByRole('radio')).toHaveCount(0);
  await expect(form.getByRole('button', { name: 'Mark unqualified' })).toBeDisabled();
  await form.getByLabel('Reason').selectOption('No budget');
  await form.getByRole('button', { name: 'Mark unqualified' }).click();
  await expect(form).toBeHidden();
  await expect(page.locator(phone() ? '.pth-mini' : '.ps.closing.now')).toContainText('Unqualified');
  await expect(page.getByRole('button', { name: 'Convert', exact: true })).toHaveCount(0);
});

test('a lead’s overdue call, tied to it as whom it is with, is its filled button: the server’s read alone says so', async ({ page }) => {
  const lead = await make(page, 'lead', { first_name: 'Ada', last_name: unique('Voss'), company: 'Voss Grill', phone: dial() });
  await page.request.post('/api/tasks', { data: { subject: 'Call Ada about the hood', type: 'Call', due_date: '2026-01-05', who_id: lead.id } });
  const asked = page.waitForResponse(r => r.url().endsWith(`/api/records/lead/${lead.id}/next`));
  await page.route(`**/api/records/lead/${lead.id}/timeline*`, r => r.fulfill({ json: { next: [], past: [] } }));
  await visit(page, 'lead', lead.id);
  expect((await (await asked).json()).overdue.subject).toBe('Call Ada about the hood');
  await expect(acts(page).getByRole('link', { name: 'Call Ada' })).toHaveClass(/primary/);
  await expect(page.locator('.btn.primary:visible')).toHaveCount(1);
});

test('Convert: into the account its domain names, with an opportunity; then the three records it made', async ({ page }) => {
  // A domain is one account's for good, so each run has its own; nobody reads it on the screen.
  const domain = `quill${Date.now()}.example`;
  const account = await make(page, 'account', { name: 'Quill Bakery' });
  await page.request.put(`/api/accounts/${account.id}/domains`, { data: { domains: [domain] } });
  const lead = await make(page, 'lead', { first_name: 'Ana', last_name: 'Quill', company: 'Quill Bakery', email: `ana@${domain}`, status: 'Working' });
  await visit(page, 'lead', lead.id);
  await acts(page).getByRole('button', { name: 'Convert', exact: true }).click();
  const dialog = page.getByRole('dialog', { name: 'Convert Ana Quill' });
  const match = dialog.getByRole('radio', { name: 'Quill Bakery, Existing · same domain' });
  await expect(match).toBeChecked();
  await expect(dialog.getByRole('radio', { name: /New account/ })).not.toBeChecked();
  await expect(dialog.locator('.cv-one')).toContainText('New contact');
  await dialog.getByLabel('Name').fill('Quill Bakery ovens');
  await dialog.getByLabel('Amount').fill('18,500');
  await expect(dialog.getByRole('button', { name: 'Convert' })).toHaveClass(/primary/);
  await expect(page.locator('.btn.primary:visible')).toHaveCount(1);
  await dialog.getByRole('button', { name: 'Convert' }).click();
  const done = page.getByRole('dialog', { name: /is a contact now$/ });
  // Each lands with what kind of record it is under its name; the account was already here, and says so.
  for (const [name, kind] of [['Quill Bakery', 'Existing account'], ['Ana Quill', 'Contact'], ['Quill Bakery ovens', 'Opportunity']]) await expect(done.getByRole('link', { name: `${name} ${kind}`, exact: true })).toBeVisible();
  await expect(done.locator('.cv-tick:not(.old)')).toHaveCount(2);
  await done.getByRole('link', { name: 'Open the opportunity' }).click();
  await expect(page.getByRole('heading', { level: 1, name: 'Quill Bakery ovens' })).toBeVisible();
  // The lead became the contact, and the opportunity is new: both go when the test ends.
  mine.push(['contact', lead.id], ['opportunity', +page.url().split('/').pop()!]);
  await expect(page.locator('.hd')).toContainText('$18,500');
  await expect(page.locator('.hd-sub')).toContainText('Quill Bakery');
  await details(page);
  await expect(page.getByRole('region', { name: 'People' })).toContainText('Ana Quill');
});

test('an account is the hub: its sums, its people, its open deals and cases, and one timeline across them', async ({ page }) => {
  await open(page, 'account', 'Brightwater Hotel Group');
  await expect(page.locator('.hd')).toContainText(/\$48,500\s*open/);
  // The desk's world: Dana's oven and Marcus's freezer are both open.
  await expect(page.locator('.hd')).toContainText(/2\s*open cases/);
  await expect(acts(page).getByRole('link', { name: 'Call Dana' })).toHaveClass(/primary/);
  await expect(page.locator('.btn.primary:visible')).toHaveCount(1);
  await expect(next(page).locator('.via').first()).toContainText('Walk-in cooler replacement');
  await expect(earlier(page).locator('.at').first()).toHaveText('@Maya Okafor');
  // What came through a case is named by the case's subject, never its bare number.
  await expect(earlier(page).locator('.via').filter({ hasText: /^#\d+$/ })).toHaveCount(0);
  // Its number beside a call to one of its people says it is the main line: never Call beside Call Dana.
  await expect(page.locator('.hd-reach .rbtn').filter({ hasText: /^Call$/ })).toHaveCount(0);
  if (!phone()) await expect(page.locator('.hd-reach')).toContainText('Main line');
  // A line of the account's own after a deal's run names the account, so it is never read as the deal's.
  const lines = await earlier(page).locator(':scope > li').evaluateAll(all => all.map(li => ({ via: li.querySelector('.via')?.textContent?.trim() ?? '', text: li.textContent ?? '' })));
  const own = lines.findIndex(l => l.text.includes('Gold service plan'));
  if (own > 0 && lines.slice(0, own).some(l => l.via)) expect(lines[own].via).toBe('Brightwater Hotel Group');
  await shot(page, '13-account');
  await details(page);
  const people = page.getByRole('region', { name: 'People' });
  for (const name of ['Dana Reyes', 'Marcus Lee', 'Priya Nair']) {
    await expect(people.getByRole('link', { name: `Email ${name}` })).toHaveAttribute('href', /^mailto:/);
    await expect(people.getByRole('link', { name: `Call ${name}` })).toHaveAttribute('href', /^tel:/);
  }
  await expect(page.getByRole('region', { name: /^(Open o|O)pportunities$/ })).toContainText('Proposal');
  await expect(page.getByRole('region', { name: 'Open cases' })).toContainText('#2');
  if (phone()) await shot(page, '13-account-details');
  await fits(page);
});

test('a contact: reached from its head, with the deals it has a part in', async ({ page }) => {
  await open(page, 'contact', 'Dana Reyes');
  await expect(page.locator('.hd-sub')).toContainText('Executive Chef');
  await expect(page.locator('.hd-sub')).toContainText('Brightwater Hotel Group');
  // One way to call her: the filled Call, and no round call button beside it.
  await expect(page.locator(phone() ? '.actbar a.primary[href^="tel:"]' : '.hd a.primary[href^="tel:"]')).toHaveCount(1);
  await expect(page.locator('.hd-reach a[href^="tel:"]:visible, .actbar .rbtn[href^="tel:"]')).toHaveCount(0);
  await expect(next(page)).toContainText('Call Dana Reyes about the delivery date');
  // Her address is read whole where it stands, at both widths: nothing of it is cut, it only breaks before its @.
  if (!phone()) {
    const mail = page.locator('.fl-r a.lkv.mid').first();
    await expect(mail).toHaveText(/^dana\.reyes@brightwaterhotelgroup\.example$/);
    expect(await mail.evaluate(a => [...a.querySelectorAll('span')].every(s => s.scrollWidth <= s.clientWidth + 1) && a.getBoundingClientRect().right <= a.closest('dd')!.getBoundingClientRect().right + 1)).toBe(true);
  }
  await shot(page, '04-record-contact');
  await details(page);
  const deals = page.getByRole('region', { name: 'Opportunities' });
  await expect(deals).toContainText('Walk-in cooler replacement');
  await expect(deals).toContainText('Decides');
});

test('a Viewer sees the record and what was said, with no composer, no pencil, nothing to tick, add or take back', async ({ page, context }) => {
  const account = await found(page, 'account', 'Brightwater Hotel Group');
  await context.addCookies([{ name: 'llocal_dev_as', value: '4', url: test.info().project.use.baseURL! }]);
  await visit(page, 'account', account.id);
  await expect(earlier(page).locator('.at').first()).toHaveText('@Maya Okafor');
  await expect(page.locator('app-composer, .cmp, .actbar .notef, .tkb, .undo')).toHaveCount(0);
  await expect(page.getByRole('button', { name: 'Edit', exact: true })).toHaveCount(0);
  // Where Edit would stand, the head says the record is hers to read only.
  if (!phone()) await expect(page.locator('.hd-ro')).toHaveText('View only');
  await shot(page, '04-record-viewer');
  await details(page);
  await expect(page.getByRole('region', { name: 'People' })).toBeVisible();
  await expect(page.locator('button.pen, button.addb, .rel-x')).toHaveCount(0);
  await page.getByRole('button', { name: 'All fields' }).click();
  await expect(page.locator('button.pen, button.addb')).toHaveCount(0);
});

// The states above are proved on records made for the run; these are photographed on the demo company's own, and nothing is saved.
test('pictures: the composer open as a call, then closing as lost', async ({ page }) => {
  await open(page, 'opportunity', 'Walk-in cooler replacement');
  await compose(page, 'Log a call');
  const form = page.getByRole('form', { name: 'Log call' });
  await form.getByRole('textbox', { name: 'Minutes it took' }).fill('12');
  await form.getByRole('textbox', { name: 'What was said' }).fill('Delivery in the week of January 11 works. She wants the quote to say so before the board signs.');
  await form.getByRole('textbox', { name: 'Follow-up task' }).fill('Send the revised quote');
  // The call to Dana that was due is ticked by the call that makes it, and can be left open.
  const due = form.locator('.cl-done');
  await expect(due).toHaveText('Done: Call Dana Reyes about the delivery date');
  await expect(due).toHaveAttribute('aria-pressed', 'true');
  await due.click();
  await expect(due).toHaveAttribute('aria-pressed', 'false');
  await due.click();
  await shot(page, '04-opportunity-call', false);
  await form.getByRole('button', { name: 'Cancel' }).click();
  await expect(form).toBeHidden();
  if (phone()) {
    await more(page);
    await page.getByRole('menuitem', { name: 'Close' }).click();
  } else {
    await page.getByRole('button', { name: 'Won / Lost' }).click();
  }
  const close = page.getByRole('form', { name: 'Close this record' });
  await close.getByText('Lost', { exact: true }).click();
  await close.getByLabel('Reason').selectOption('Competitor');
  if (!phone()) await clear(page, page.getByRole('button', { name: 'Won / Lost' }));
  await close.getByLabel('Lost to').fill('Northline Supply');
  await shot(page, '04-opportunity-close', false);
  await close.getByRole('button', { name: 'Cancel' }).click();
});

test('pictures: a stage that cannot be completed, and its need met where it hangs', async ({ page }) => {
  await open(page, 'opportunity', 'Deck oven upgrade');
  // At rest, nothing pressed: the block is drawn. The need hangs under the path as the filled button, Mark stage
  // complete waits with its reason, and the head says how long nobody has touched it.
  const unblock = phone() ? acts(page).getByRole('button', { name: 'Add the next step' }) : page.locator('.hng').getByRole('button', { name: 'Add the next step' });
  await expect(unblock).toHaveClass(/primary/);
  await expect(page.locator('.msc-why:visible')).toHaveText('Needs next step');
  await expect(page.locator('.hd-strip .age.stale')).toHaveText(/^\d+d quiet$/);
  // On a phone the need is the pinned act and the stage card's reason, and said nowhere else.
  if (phone()) await expect(page.locator('.hng-m')).not.toContainText('Add the next step');
  await shot(page, '04-opportunity-needs', false);
  await unblock.click();
  const fix = page.getByRole('form', { name: 'Add the next step' });
  await fix.getByRole('textbox', { name: 'Next step' }).fill('Send the revised quote');
  await clear(page, unblock);
  await shot(page, '04-opportunity-need', false);
  await fix.getByRole('button', { name: 'Cancel' }).click();
});

test('pictures: a lead’s Convert, what it made, and its ending', async ({ page }) => {
  const [twin, deal] = [await found(page, 'account', 'Castillo Catering Group'), await found(page, 'opportunity', 'Walk-in cooler replacement')];
  const url = await open(page, 'lead', 'Renee Castillo');
  await acts(page).getByRole('button', { name: 'Convert', exact: true }).click();
  const dialog = page.getByRole('dialog', { name: 'Convert Renee Castillo' });
  await dialog.getByLabel('Name').fill('Castillo Catering kitchen line');
  await dialog.getByLabel('Amount').fill('18,500');
  // Each option is its name on one line and what it is under it, inside its own box, and is read with a pause between.
  await expect(dialog.getByRole('radio', { name: 'Castillo Catering Group, Existing · same domain' })).toBeChecked();
  // With no contact she may already be, the new one is a row with its tick, not a choice of one.
  await expect(dialog.getByRole('radio', { name: 'Renee Castillo, New contact' })).toHaveCount(0);
  await expect(dialog.locator('.cv-one')).toHaveText(/Renee Castillo\s*New contact/);
  const opts = await dialog.locator('label.cv-opt').evaluateAll(ls => ls.map(l => {
    const b = l.getBoundingClientRect(), name = l.querySelector('b')!, meta = l.querySelector('.meta')!.getBoundingClientRect();
    const g = document.createRange(); g.selectNodeContents(name);
    const lines = new Set([...g.getClientRects()].map(r => Math.round(r.top))).size, n = name.getBoundingClientRect();
    return { lines, inside: n.top >= b.top && meta.bottom <= b.bottom && n.right <= b.right && meta.right <= b.right, under: meta.top >= n.bottom - 1, top: b.top, bottom: b.bottom };
  }));
  for (const [i, o] of opts.entries()) {
    expect(o).toMatchObject({ lines: 1, inside: true, under: true });
    if (i && opts[i - 1].bottom > o.top + 1 && opts[i - 1].top < o.top) throw new Error('two options overlap');
  }
  await shot(page, '12-lead-convert', false);
  await page.route(/\/api\/leads\/\d+\/convert$/, r => (r.request().method() === 'POST' ? r.fulfill({ json: { account: { id: twin.id, name: twin.name }, contact: { id: deal.id, name: 'Renee Castillo' }, opportunity: { id: deal.id, name: 'Castillo Catering kitchen line' } } }) : r.continue()));
  await dialog.getByRole('button', { name: 'Convert' }).click();
  const landed = page.getByRole('dialog', { name: 'Renee is a contact now' });
  await expect(landed).toContainText('Castillo Catering kitchen line');
  // The moment: each record it made lands with a green tick; the account that was already here is
  // joined, not made, so it says so and carries the link in grey instead.
  await expect(landed.locator('.cv-tick')).toHaveCount(3);
  await expect(landed.locator('.cv-tick:not(.old)')).toHaveCount(2);
  const joined = landed.locator('.rel-row', { hasText: 'Castillo Catering Group' });
  await expect(joined.locator('.cv-tick.old')).toBeVisible();
  await expect(joined.locator('.meta')).toHaveText('Existing account');
  // The dialog is as tall as what it made: no blank half where the form stood.
  const room = await landed.evaluate(d => d.getBoundingClientRect().bottom - [...d.querySelectorAll('.rel-row, .dialog-foot, .btn')].reduce((m, el) => Math.max(m, el.getBoundingClientRect().bottom), 0));
  expect(room).toBeLessThan(64);
  await shot(page, '12-lead-converted', false);
  await page.unroute(/\/api\/leads\/\d+\/convert$/);
  await page.goto(url);
  if (phone()) {
    await more(page);
    await page.getByRole('menuitem', { name: 'Mark unqualified' }).click();
  } else {
    await page.getByRole('button', { name: 'Unqualified' }).click();
  }
  await page.getByRole('form', { name: 'Mark this lead unqualified' }).getByLabel('Reason').selectOption('No budget');
  if (!phone()) await clear(page, page.locator('.pth .ps-b', { hasText: 'Unqualified' }));
  await shot(page, '12-lead-close', false);
  await page.getByRole('form', { name: 'Mark this lead unqualified' }).getByRole('button', { name: 'Cancel' }).click();
});

test('pictures: a note that names a colleague, and a field someone else changed meanwhile', async ({ page }) => {
  await open(page, 'account', 'Brightwater Hotel Group');
  await compose(page, 'Write a note');
  const box = page.getByRole('textbox', { name: 'Note', exact: true });
  await box.pressSequentially('Renewal is due in March. @to');
  await expect(page.getByRole('option', { name: 'Tom Lindqvist' })).toBeVisible();
  await shot(page, '13-account-mention', false);
  await page.keyboard.press('Escape');
  await page.keyboard.press('Escape');
  await expect(box).toBeHidden();

  const marcus = await found(page, 'contact', 'Marcus Lee');
  await visit(page, 'contact', marcus.id);
  await editPhone(page);
  const theirs = dial();
  // Two numbers a person might really type: another area, another line.
  const typed = `(720) 555-${String((Number(theirs.slice(-4)) + 4817) % 10000).padStart(4, '0')}`;
  await page.getByRole('textbox', { name: 'Phone' }).fill(typed);
  // Tom saves another number meanwhile, from a browser of his own.
  const tom = await page.context().browser()!.newContext({ baseURL: test.info().project.use.baseURL });
  await tom.addCookies([{ name: 'llocal_dev_as', value: '1', url: test.info().project.use.baseURL! }]);
  await tom.request.patch(`/api/records/contact/${marcus.id}`, { data: { values: { phone: theirs }, was: { phone: marcus.phone } } });
  await tom.close();
  await page.keyboard.press('Enter');
  await expect(page.getByRole('button', { name: `Use ${theirs}` })).toBeVisible();
  // While it waits, the choice is the only filled button on the screen, and the change is drawn as what it was, struck, beside what it is.
  await expect(page.locator('.btn.primary:visible')).toHaveCount(1);
  await expect(page.locator('.btn.primary:visible')).toHaveAccessibleName(`Use ${theirs}`);
  // Two values, each named: mine as typed, theirs with who saved it and when.
  const told = page.locator('.fe-v');
  await expect(told.locator('dt')).toHaveText(['Yours', 'Theirs']);
  await expect(told.locator('dd').first()).toHaveText(/^\(720\)/);
  await expect(told.locator('dd').nth(1)).toContainText(theirs);
  await expect(told.locator('dd').nth(1)).toContainText('Tom Lindqvist');
  await expect(page.locator('.fe-c')).not.toContainText(marcus.phone);
  await shot(page, '04-record-conflict', false);
  await page.getByRole('button', { name: `Use ${theirs}` }).click();
  await expect(page.locator('.rc-side')).toContainText(theirs);
  await page.request.patch(`/api/records/contact/${marcus.id}`, { data: { values: { phone: marcus.phone }, was: { phone: theirs } } });
});

test('Clone makes a copy from the form, and opens it', async ({ page }) => {
  await open(page, 'opportunity', 'Espresso bar build-out');
  const account = await page.locator('.hd-sub a').first().innerText();
  await more(page);
  await page.getByRole('menuitem', { name: 'Clone' }).click();
  const form = page.getByRole('dialog');
  const name = form.getByRole('textbox', { name: 'Opportunity name' });
  await expect(name).toHaveValue('Espresso bar build-out');
  const copy = 'Espresso bar, second location';
  await name.fill(copy);
  await form.getByRole('button', { name: 'Save', exact: true }).click();
  await expect(page.getByRole('heading', { level: 1, name: copy })).toBeVisible();
  await expect(page.locator('.hd-sub a').first()).toHaveText(account);
  await page.request.delete(`/api/records/opportunity/${page.url().split('/').pop()}`);
});

test('Follow and Unfollow, kept across a reload', async ({ page }) => {
  await open(page, 'account', 'Wren Café');
  await more(page);
  const start = await page.getByRole('menuitem', { name: /^(Un)?[Ff]ollow$/ }).innerText();
  const then = start === 'Follow' ? 'Unfollow' : 'Follow';
  await page.getByRole('menuitem', { name: start }).click();
  await expect(page.getByRole('status').getByText(start === 'Follow' ? 'Following' : 'No longer following', { exact: true })).toBeVisible();
  await page.reload();
  await more(page);
  await expect(page.getByRole('menuitem', { name: then })).toBeVisible();
  await page.getByRole('menuitem', { name: then }).click();
});

test('the owner is named in the head, and handed over from there', async ({ page }) => {
  // Who may take it is slow to come, as on a busy server: a name typed before it arrives is found once it does.
  await page.route(/\/readers$/, async r => { await new Promise(done => setTimeout(done, 1500)); await r.continue(); });
  const lead = await make(page, 'lead', { first_name: 'Nico', last_name: 'Weiss', company: 'Weiss Kitchen' });
  await visit(page, 'lead', lead.id);
  // Support reads no leads: a lead is never handed to Luis.
  await page.locator('button.hd-own').click();
  await page.getByRole('dialog', { name: 'Hand over' }).getByRole('combobox', { name: 'New owner' }).pressSequentially('Lu');
  await expect(page.getByRole('option', { name: 'Luis Ortega' })).toHaveCount(0);
  await page.keyboard.press('Escape');
  await page.keyboard.press('Escape');
  await expect(page.getByRole('dialog', { name: 'Hand over' })).toBeHidden();
  for (const to of ['Priya Shah', 'Maya Okafor']) {
    await page.locator('button.hd-own').click();
    const dialog = page.getByRole('dialog', { name: 'Hand over' });
    await dialog.getByRole('combobox', { name: 'New owner' }).pressSequentially(to.split(' ')[0]);
    await page.getByRole('option', { name: to }).click();
    await dialog.getByRole('button', { name: 'Hand over' }).click();
    await expect(dialog).toBeHidden();
    await expect(page.locator('.hd-own')).toHaveText(new RegExp(to));
    await expect(page.locator('.hd-own app-face')).toHaveAttribute('aria-label', to);
  }
});

test('a field changed where it stands: a double-click or the pencil; what it holds is selected; Enter saves, Escape puts it back, and nothing is sent while typing', async ({ page }) => {
  const made = await make(page, 'contact', { first_name: 'Iris', last_name: 'Vance', phone: '(303) 555-0142', department: 'Kitchen' });
  await visit(page, 'contact', made.id);
  await details(page);
  let sent = 0;
  page.on('request', r => { if (r.method() === 'PATCH') sent++; });
  const side = page.locator('.rc-side');
  if (phone()) {
    await page.getByRole('button', { name: 'All fields' }).click();
    // On a phone the row is pressed whole: it has no pencil of its own.
    await expect(page.getByRole('button', { name: 'Edit department' })).toBeHidden();
    await page.locator('.fl-r', { hasText: 'Department' }).click();
  } else {
    await side.getByText('Kitchen', { exact: true }).dblclick();
  }
  const box = page.getByRole('textbox', { name: 'Department' });
  await expect(box).toBeFocused();
  expect(await box.evaluate((el: HTMLInputElement) => [el.selectionStart, el.selectionEnd])).toEqual([0, 7]);
  await page.keyboard.type('Purchasing');
  await expect(box).toHaveValue('Purchasing');
  await page.keyboard.press('Escape');
  await expect(box).toBeHidden();
  await expect(side).toContainText('Kitchen');
  expect(sent).toBe(0);

  if (phone()) await page.locator('.fl-r', { hasText: 'Department' }).click();
  else await page.getByRole('button', { name: 'Edit department' }).click();
  await expect(box).toBeFocused();
  await page.keyboard.type('Purchasing');
  await page.keyboard.press('Enter');
  await expect(side).toContainText('Purchasing');
  await expect.poll(() => sent).toBe(1);

  // A day is saved when it is whole and Enter is pressed, never at its first keystroke.
  if (!phone()) await page.getByRole('button', { name: 'All fields' }).click();
  await page.getByRole('button', { name: 'Birth date' }).click();
  const day = page.locator('.fe app-day input[type=text]');
  await expect(day).toBeFocused();
  await page.keyboard.type('4/12/1990');
  await expect(day).toHaveValue('4/12/1990');
  expect(sent).toBe(1);
  await day.press('Enter');
  await expect(side).toContainText('Apr 12, 1990');
  await expect.poll(() => sent).toBe(2);
  await page.reload();
  await details(page);
  await expect(page.locator('.rc-side')).toContainText('Purchasing');
});

test('a cell in the table: arrows walk, Enter edits, Escape leaves, Enter saves', async ({ page }) => {
  test.skip(phone(), 'A phone has rows, not cells');
  await page.goto('/o/contact?scope=all&f=[]&q=Reyes');
  const cell = page.locator('.dt tbody tr').first().locator('td').nth(1);
  await cell.click({ position: { x: 4, y: 4 } });
  await cell.focus();
  await page.keyboard.press('ArrowRight');
  const next = page.locator('.dt tbody tr').first().locator('td').nth(2);
  await expect(next).toBeFocused();
  await page.keyboard.press('Enter');
  await expect(next.locator('input, select').first()).toBeFocused();
  await page.keyboard.press('Escape');
  await expect(next).toBeFocused();
  await expect(next.locator('input, select')).toHaveCount(0);
});

/** Opens a contact's phone to change it where it stands: the pencil beside it. */
async function editPhone(page: Page) {
  await details(page);
  await page.getByRole('button', { name: 'Edit phone' }).click();
}

test('a refused change goes back where it stands, with the server’s sentence', async ({ page }) => {
  await open(page, 'contact', 'Dana Reyes');
  await page.route(/\/api\/records\/contact\/\d+$/, r => (r.request().method() === 'PATCH' ? r.fulfill({ status: 400, contentType: 'text/plain', headers: { 'X-Fields': 'phone' }, body: 'Write the phone number with its area code.' }) : r.continue()));
  await editPhone(page);
  await page.getByRole('textbox', { name: 'Phone' }).fill('555');
  await page.keyboard.press('Enter');
  await expect(page.getByRole('alert')).toContainText('Write the phone number with its area code.');
  await expect(page.getByRole('textbox', { name: 'Phone' })).toHaveValue('555');
});

test('editing while someone else changes the same field: their value or mine, and nobody’s work lost', async ({ page }) => {
  const made = await make(page, 'contact', { first_name: 'Cole', last_name: 'Haddad', phone: '(303) 555-0111' });
  await visit(page, 'contact', made.id);
  await editPhone(page);
  const mine = dial().replace('303', '720'), theirs = dial();
  await page.getByRole('textbox', { name: 'Phone' }).fill(mine);
  // Their change is heard live and the record read again before Enter: mine is still saved over what I opened, so it clashes.
  const reread = page.waitForResponse(r => r.url().includes(`/api/records/contact/${made.id}`) && r.request().method() === 'GET');
  await page.request.patch(`/api/records/contact/${made.id}`, { data: { values: { phone: theirs }, was: { phone: '(303) 555-0111' } } });
  await reread;
  await page.keyboard.press('Enter');
  await expect(page.getByRole('alert')).toContainText(`Phone was changed while you were editing: it is now ${theirs}.`);
  await expect(page.getByRole('textbox', { name: 'Phone' })).toHaveValue(mine);
  await expect(page.getByRole('button', { name: `Use ${theirs}` })).toBeVisible();
  await page.getByRole('button', { name: 'Keep mine' }).click();
  await expect(page.locator('.rc-side')).toContainText(mine);
  await expect(page.getByRole('alert')).toHaveCount(0);

  // The other way: theirs is kept, and what was typed is let go.
  await page.getByRole('button', { name: 'Edit phone' }).click();
  await page.getByRole('textbox', { name: 'Phone' }).fill('(719) 555-0000');
  await page.request.patch(`/api/records/contact/${made.id}`, { data: { values: { phone: theirs }, was: { phone: mine } } });
  await page.keyboard.press('Enter');
  await page.getByRole('button', { name: `Use ${theirs}` }).click();
  await expect(page.locator('.rc-side')).toContainText(theirs);
  await expect(page.locator('.rc-side')).not.toContainText('(719) 555-0000');
});

test('what someone else changes arrives on a list, a board and a record', async ({ page, browser }) => {
  const other = await browser.newPage();
  const say = async (title: string | null) => {
    const r = await other.request.get('/api/records/opportunity?scope=all&q=Espresso%20bar%20build-out&fields=name,next_step').then(r => r.json());
    const rec = r.records.find((x: any) => x.name === 'Espresso bar build-out');
    await other.request.patch(`/api/records/opportunity/${rec.id}`, { data: { values: { next_step: title }, was: { next_step: rec.next_step ?? null } } });
    return rec.next_step as string | null;
  };
  await page.goto('/o/opportunity?scope=all&f=[]&q=Espresso%20bar%20build-out&as=list&cols=name,next_step');
  await expect(page.locator(phone() ? '.plist li' : '.dt tbody tr').first()).toBeVisible();
  let word = 'Call the owner back';
  const was = await say(word);
  await expect(page.getByRole('main')).toContainText(word);

  await page.goto('/o/opportunity?scope=all&f=[]&q=Espresso%20bar%20build-out&as=board');
  await expect(page.locator('.kc3').first()).toBeVisible();
  word = 'Visit the café';
  await say(word);
  await expect(page.locator('.kc3', { hasText: 'Espresso bar build-out' })).toContainText(word);

  await open(page, 'opportunity', 'Espresso bar build-out');
  await details(page);
  word = 'Email the layout';
  await say(word);
  await expect(page.locator('.rc-side')).toContainText(word);
  await say(was);
  await other.close();
});

test('a record that is gone or not yours: one sentence, a way back and the bin', async ({ page }) => {
  await page.goto('/o/opportunity/99999999');
  await expect(page.getByRole('heading', { name: 'There’s no such opportunity' })).toBeVisible();
  await expect(page.getByRole('link', { name: 'Look in the Recycle Bin' })).toHaveAttribute('href', '/bin');
  await shot(page, '04-record-missing');
  await page.getByRole('link', { name: 'All opportunities' }).click();
  await expect(page).toHaveURL(/\/o\/opportunity$/);
});

test('Mark stage complete moves on, the stage left draws its tick, and how likely follows', async ({ page }) => {
  const made = await make(page, 'opportunity', { name: 'Pass-through fridge', stage_id: 1, close_date: '2027-03-01', next_step: 'Send the specs' });
  await visit(page, 'opportunity', made.id);
  await expect(page.locator('.hd')).toContainText('10%');
  await acts(page).getByRole('button', { name: 'Mark stage complete' }).click();
  await expect(page.locator(phone() ? '.pth-mini' : '.ps.now')).toContainText('Qualification');
  if (!phone()) await expect(page.locator('.ps.just')).toHaveCount(1);
  await expect(page.locator('.hd')).toContainText('25%');
  await expect(page.locator('.hd')).not.toContainText('10%');
});

test('a cell someone else changed meanwhile opens again with what was typed', async ({ page }) => {
  test.skip(phone(), 'A phone has rows, not cells');
  await page.goto('/o/contact?scope=all&f=[]&q=Priya%20Nair');
  const row = page.locator('.dt tbody tr').first();
  const cell = row.locator('td[data-f="phone"]');
  await cell.hover();
  await cell.getByRole('button', { name: 'Edit phone' }).click();
  const mine = dial().replace('303', '719');
  await cell.locator('input').fill(mine);
  const id = await cell.getAttribute('data-id');
  const theirs = dial();
  const now = await page.request.get(`/api/records/contact/${id}?fields=phone`).then(r => r.json());
  await page.request.patch(`/api/records/contact/${id}`, { data: { values: { phone: theirs }, was: { phone: now.phone ?? null } } });
  await cell.locator('input').press('Enter');
  await expect(page.getByText(`Phone was changed while you were editing: it is now ${theirs}.`)).toBeVisible();
  await expect(cell.locator('input')).toHaveValue(mine);
  await cell.locator('input').press('Enter');
  await expect(cell).toContainText(mine);
});

test('a field is drawn one way, folded or with every field open: a row, its name and then its value', async ({ page }) => {
  await open(page, 'opportunity', 'Walk-in cooler replacement');
  await details(page);
  const card = page.getByRole('region', { name: 'Details' });
  /** Where each short value of the first list starts: one edge for all of them. */
  const edges = () => card.locator('.fl').first().locator('.fl-r:not(.long) dd').evaluateAll(all => [...new Set(all.map(e => Math.round(e.getBoundingClientRect().left)))]);
  await expect(card.locator('.fl-r', { hasText: 'Forecast category' })).toContainText('Best case');
  await expect(card.locator('.fl-r', { hasText: 'Lead source' })).toContainText('Partner referral');
  await expect(card.locator('.fact, .fcts')).toHaveCount(0);
  expect(await edges()).toHaveLength(1);
  await page.getByRole('button', { name: 'All fields' }).click();
  await expect(card.locator('.fl-r', { hasText: 'Forecast category' })).toContainText('Best case');
  await expect(card.locator('.fact, .fcts')).toHaveCount(0);
  expect(await edges()).toHaveLength(1);
});

test('the one filled button, state by state: the step that is due, what is being written, then the stage', async ({ page }) => {
  const made = await make(page, 'opportunity', { name: 'Proofing cabinets', stage_id: 1, close_date: '2027-03-01', next_step: 'Email the drawings' });
  await page.request.post('/api/tasks', { data: { subject: 'Email the drawings', type: 'Email', due_date: '2026-01-05', what_id: made.id } });
  await visit(page, 'opportunity', made.id);
  const filled = page.locator('.btn.primary:visible');
  // Reading: the step that is due is the filled one, and Mark stage complete stands plain.
  const write = acts(page).getByRole('button', { name: 'Write the email' });
  await expect(write).toHaveClass(/primary/);
  await expect(filled).toHaveCount(1);
  await expect(page.getByRole('button', { name: 'Mark stage complete' }).filter({ visible: true })).not.toHaveClass(/primary/);
  // Writing a note: its own button is the one, and the page's stands back.
  await compose(page, 'Write a note');
  await expect(page.getByRole('form', { name: 'Add note' }).getByRole('button', { name: /^Add note/ })).toHaveClass(/primary/);
  await expect(filled).toHaveCount(1);
  await page.getByRole('form', { name: 'Add note' }).getByRole('button', { name: 'Cancel' }).click();
  // Writing mail, opened by the step's own button: Send, with later joined to it, and nothing filled on the page.
  await write.click();
  const mail = page.getByRole('form', { name: 'Email' });
  await expect(mail.locator('.ml-send .btn.primary')).toHaveCount(2);
  await expect(filled).toHaveCount(2);
  await mail.getByRole('button', { name: 'Cancel' }).click();
  await expect(mail).toBeHidden();
  // The step done, nothing is due: the stage's act is the filled one.
  await next(page).getByRole('button', { name: 'Done: Email the drawings' }).click();
  await expect(acts(page).getByRole('button', { name: 'Mark stage complete' })).toHaveClass(/primary/);
  await expect(filled).toHaveCount(1);
});

test('a record keeps its shape from a small phone to a wide window', async ({ page }) => {
  test.skip(phone(), 'one run walks every width');
  const url = await open(page, 'opportunity', 'Banquet kitchen ranges');
  for (const width of [320, 390, 768, 1024, 1280, 1680]) {
    await page.setViewportSize({ width, height: 900 });
    await page.goto(url);
    await expect(page.getByRole('heading', { level: 1 })).toBeVisible();
    await expect(page.getByRole('list', { name: 'Earlier' })).toBeVisible();
    await fits(page);
    const wrong = await page.evaluate(() => {
      const seen = (el: Element) => { const r = el.getBoundingClientRect(); return r.width > 0 && r.height > 0; };
      const all = (q: string) => [...document.querySelectorAll<HTMLElement>(q)].filter(seen);
      const meets = (a: DOMRect, b: DOMRect) => a.left < b.right - 1 && b.left < a.right - 1 && a.top < b.bottom - 1 && b.top < a.bottom - 1;
      const out: string[] = [];
      // A step's words, a button's and a value's fit what holds them: nothing is cut short or pushed over its neighbour.
      for (const el of all('.ps-b, .pth-acts .btn, .pth-mini .btn, .actbar .btn, .hd-strip .fx, .hd-amt')) if (el.scrollWidth > el.clientWidth + 1) out.push(`cut: ${el.textContent!.trim().slice(0, 30)}`);
      const parts = all('.hd-t h1, .hd-strip, .hd-a, .pth, .pth-acts, .pth-mini, .hng');
      for (const a of parts) for (const b of parts) if (a !== b && !a.contains(b) && !b.contains(a) && meets(a.getBoundingClientRect(), b.getBoundingClientRect())) out.push(`${a.className} lies on ${b.className}`);
      for (const el of all('.pth-mini > *, .pth-acts > *, .hd-top > *')) if (el.getBoundingClientRect().right > document.documentElement.clientWidth + 1) out.push(`off the window: ${el.className}`);
      return out;
    });
    expect(wrong, `at ${width} pixels`).toEqual([]);
  }
});
