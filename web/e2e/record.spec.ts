import { expect, Page, test } from '@playwright/test';
import { frozen, clear, phone } from './kit';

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
  const dropped = await page.evaluateHandle(() => { const d = new DataTransfer(); d.items.add(new File(['%PDF-1.4 layout'], 'Layout.pdf', { type: 'application/pdf' })); return d; });
  await page.locator('.cmp').dispatchEvent('dragover', { dataTransfer: dropped });
  await expect(page.locator('.cmp')).toHaveClass(/over/);
  await page.locator('.cmp').dispatchEvent('drop', { dataTransfer: dropped });
  await expect(page.getByText('Added “Layout.pdf”')).toBeVisible();
  await details(page);
  await expect(page.getByRole('region', { name: 'Files' })).toContainText('Layout.pdf');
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
  const complete = page.locator('.pth-acts').getByRole('button', { name: 'Mark stage complete' });
  await expect(complete).toBeDisabled();
  await expect(page.locator('.pth-acts .msc-why')).toHaveText('Needs next step');
  const needs = page.getByRole('list', { name: 'Before Negotiation' }).filter({ visible: true });
  // On a computer the need is filled where it hangs, under the step the record is at; on a phone it is the pinned bar and the
  // stage card's reason, and not said a third time where it hangs.
  await expect(needs.getByRole('listitem').filter({ hasText: 'Add the next step' })).toHaveCount(1);
  const unblock = needs.getByRole('button', { name: 'Add the next step' });
  await expect(unblock).toHaveClass(/primary/);
  await expect(page.locator('.btn.primary:visible')).toHaveCount(1);
  const [step, hung] = [await page.locator('.ps.now').boundingBox(), await unblock.boundingBox()];
  expect(hung!.y).toBeGreaterThan(step!.y + step!.height);
  await expect(page.locator('.pth-acts').getByRole('button', { name: 'Add the next step' })).toHaveCount(0);
  // A blocked stage pressed on the path says why.
  await page.locator('.pth .ps-b', { hasText: 'Negotiation' }).click();
  await expect(page.getByRole('status').filter({ hasText: 'Negotiation can’t start without a next step.' })).toBeVisible();
  await details(page);
  await expect(page.locator('.rc-side')).toContainText('Best case');
  await unblock.click();
  const fix = page.getByRole('form', { name: 'Add the next step' });
  await expect(fix).toContainText('Negotiation can’t start without a next step.');
  await clear(page, unblock);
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
  await expect(page.locator('.ps.now')).toContainText('Negotiation');
  await expect(page.locator('.ps.just')).toHaveCount(1);
  // How likely and the forecast moved with the stage: the page draws what the server answered.
  await expect(page.locator('.hd')).toContainText('80%');
  await expect(page.locator('.hd')).not.toContainText('60%');
  await expect(page.locator('.rc-side')).toContainText('Commit');
  await expect(page.locator('.rc-side')).not.toContainText('Best case');
  await activity(page);
  await expect(earlier(page).locator('.stagechange').first()).toContainText('Negotiation');
});

test('closing: Won or Lost from the path’s end; Lost asks why and to whom, and the head follows', { tag: '@both' }, async ({ page }) => {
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

test('a field changed where it stands: a double-click or the pencil; what it holds is selected; Enter saves, Escape puts it back, and nothing is sent while typing', async ({ page }) => {
  const made = await make(page, 'contact', { first_name: 'Iris', last_name: 'Vance', phone: '(303) 555-0142', department: 'Kitchen' });
  await visit(page, 'contact', made.id);
  await details(page);
  let sent = 0;
  page.on('request', r => { if (r.method() === 'PATCH') sent++; });
  const side = page.locator('.rc-side');
  await side.getByText('Kitchen', { exact: true }).dblclick();
  const box = page.getByRole('textbox', { name: 'Department' });
  await expect(box).toBeFocused();
  expect(await box.evaluate((el: HTMLInputElement) => [el.selectionStart, el.selectionEnd])).toEqual([0, 7]);
  await page.keyboard.type('Purchasing');
  await expect(box).toHaveValue('Purchasing');
  await page.keyboard.press('Escape');
  await expect(box).toBeHidden();
  await expect(side).toContainText('Kitchen');
  expect(sent).toBe(0);

  await page.getByRole('button', { name: 'Edit department' }).click();
  await expect(box).toBeFocused();
  await page.keyboard.type('Purchasing');
  await page.keyboard.press('Enter');
  await expect(side).toContainText('Purchasing');
  await expect.poll(() => sent).toBe(1);

  // A day is saved when it is whole and Enter is pressed, never at its first keystroke.
  await page.getByRole('button', { name: 'All fields' }).click();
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

/** Opens a contact's phone to change it where it stands: the pencil beside it. */
async function editPhone(page: Page) {
  await details(page);
  await page.getByRole('button', { name: 'Edit phone' }).click();
}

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
  await expect(page.locator('.dt tbody tr').first()).toBeVisible();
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
