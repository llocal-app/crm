import { BrowserContext, expect, Page, test } from '@playwright/test';
import { phone, shot, unique } from './kit';

// Automation, as an Admin with no help: a ready-made flow switched on once its team is
// chosen, and a lead it assigns; a condition written wrong; a flow that breaks, found by its
// step and its sentence; an approval asked through a flow, the record that waits, the answer
// given from Home, and the flow going on; and none of Setup for anyone who is not an Admin,
// who still sees what is asked of them.

/** What is due now, summed and by row, by the server's one clock: a row of one says Due now, a row of several how many of its own are. */
async function dueAgrees(page: Page) {
  const rows = await page.locator('.wo-k .wo-due').allInnerTexts();
  const sum = rows.reduce((n, w) => n + (w === 'Due now' ? 1 : Number(/^(\d+) due now$/.exec(w)![1])), 0);
  await expect(page.locator('.wo-n > *').first()).toHaveText(`${sum} due now`);
}

const people = ['Maya Okafor', 'Tom Lindqvist', 'Sam Idowu', 'Luis Ortega', 'Priya Shah'];
const as = (context: BrowserContext, name: string) =>
  context.addCookies([{ name: 'llocal_dev_as', value: String(people.indexOf(name)), url: test.info().project.use.baseURL! }]);
const json = (page: Page, path: string) => page.request.get(path).then(r => r.json());
const post = (page: Page, path: string, data: unknown = {}) => page.request.post(path, { data }).then(async r => (r.status() === 204 ? null : r.json()));
/** Does what is due, as Run now does, until none is. */
async function work(page: Page) {
  while ((await post(page, '/api/setup/work/run')).more);
}
const userId = async (page: Page, name: string) => (await json(page, '/api/records/user?limit=200&fields=name')).records.find((u: { name: string }) => u.name === name).id as number;
const off = (page: Page, id: number) => post(page, `/api/setup/flows/${id}/switch`, { on: false });

test('the ready-made lead assignment: its team chosen, switched on, a lead made, Run now, and the lead is assigned', async ({ page }) => {
  test.setTimeout(90_000);
  const before = (await json(page, '/api/setup/flows')).find((f: { template: string }) => f.template === 'lead_assignment');
  await page.goto('/setup/flows');
  const card = page.locator('.fwr li', { hasText: 'Lead assignment' });
  if (before.live_version === null) {
    // Twelve ready-made flows, five of them Slack alerts, each a thing to switch on, with what it will do in a sentence.
    await expect(page.locator('.fwr li')).toHaveCount(12);
    await expect(page.locator('.fwr li', { hasText: 'Escalate a breached case' })).toContainText(/When a case\s*has\s*a promise\s*broken/);
    await expect(page.locator('.fwr li', { hasText: 'Large deal alert' })).toContainText(/Amount\s*is at least\s*\$100,000/);
    // What the condition asks of the change only repeats when it starts: the card leaves it to the flow.
    await expect(page.locator('.fwr li', { hasText: 'Large deal alert' })).not.toContainText('it is new');
    await expect(card).toContainText(/When a lead\s*is made:\s*assign it to\s*a team you choose/);
    // Each card reads as a sentence with chips under the shape of its steps, never a formula or a merge field.
    await expect(page.locator('.fwr .fw-mini').first().locator('i')).not.toHaveCount(0);
    expect(await page.locator('.fwr').innerText()).not.toMatch(/\{\{|\(\)|\w\.\w/);
    await expect(card.getByRole('button', { name: 'Switch on' })).toBeDisabled();
    await shot(page, '10-flows');
    // What is still to be chosen is the picker itself, the only one on the card.
    await expect(card.getByRole('combobox')).toHaveCount(1);
    await expect(card.locator('select.chip.need')).toBeVisible();
    await card.getByRole('combobox').selectOption({ label: 'Sales' });
    await expect(card).toContainText(/assign it to\s*S?Sales\s*in turn/);
    await card.getByRole('button', { name: 'Switch on' }).click();
  } else {
    await page.locator('.fwl li', { hasText: 'Lead assignment' }).getByRole('switch').check();
  }
  const row = page.locator('.fwl li', { hasText: 'Lead assignment' });
  await expect(row.getByRole('switch')).toBeChecked();
  await expect(row).toContainText('On');

  // Tried on a lead before anything runs: what its step would do, and nothing written.
  await row.getByRole('link', { name: /Lead assignment/ }).first().click();
  await expect(page.getByRole('textbox', { name: 'Flow name' })).toHaveValue('Lead assignment');
  await page.getByRole('button', { name: 'Try it' }).click();
  await page.getByRole('combobox', { name: /Try it on a lead/ }).pressSequentially('a');
  await page.getByRole('option').first().click();
  await expect(page.locator('.fw-would')).toContainText(/Would give it to .+, whose turn it was/);
  // What a toast said before is old news: nothing stands over the answer.
  await expect(page.locator('.toast')).toHaveCount(0);
  await shot(page, '10-flow-try');
  await page.getByRole('button', { name: 'Try it' }).click();

  const lead = await post(page, '/api/records/lead', { values: { first_name: 'Chidi', last_name: unique('Okonkwo'), company: 'Juniper Catering' } });
  await page.goto('/setup/flows/work');
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Work');
  await expect(page.locator('.wo-by')).toContainText('Doesn’t run by itself yet');
  // Both ends of the line say what they are; what waits is listed, each with when it runs next.
  await expect(page.locator('.wo-e small')).toHaveText(['llocal’s schedule', 'This CRM']);
  await expect(page.locator('.wo-n > *').first()).toHaveText(/^[1-9]\d* due now$/);
  await expect(page.locator('.wo-k li').first()).toContainText(/[Dd]ue now|Next /);
  // Every kind of work in words: no code name.
  await expect(page.locator('.wo-k')).toContainText('Checking for duplicates');
  await expect(page.locator('main')).not.toContainText(/\b[a-z]+_[a-z_]+\b/);
  await dueAgrees(page);
  await shot(page, '10-work');
  await page.getByRole('button', { name: 'Run now', exact: true }).click();
  // A page open elsewhere on the one server may have done the due work a moment before.
  await expect(page.getByText(/Did \d+ pieces? of work|Nothing was due/)).toBeVisible();
  await expect(page.locator('.wo-n > *').first()).toContainText('0 due now');

  // The run is a row of dots, done, on the lead; and the lead is someone's in Sales.
  await page.goto(`/setup/flows/${before.id}?tab=runs`);
  const run = page.locator('.rn > li', { hasText: lead.last_name });
  await expect(run.locator('.run .ok')).toHaveCount(1);
  await expect(run).toContainText('Done');
  await run.getByRole('button').first().click();
  await expect(run.locator('.rn-steps')).toContainText(/Gave it to (Tom Lindqvist|Sam Idowu), whose turn it was/);
  await shot(page, '10-flow-runs');
  const owner = (await json(page, `/api/records/lead/${lead.id}?fields=owner_id`))['owner_id.name'];
  expect(['Tom Lindqvist', 'Sam Idowu']).toContain(owner);
  await page.goto('/setup/flows');
  await expect(row.locator('.run .ok')).toHaveCount(1);
  await shot(page, '10-flows-on');
  await row.getByRole('switch').uncheck();
  await expect(row).toContainText('Off');
  expect((await json(page, `/api/setup/flows/${before.id}`)).is_active).toBe(false);
  await page.request.delete(`/api/records/lead/${lead.id}`);
});

test('a flow is written as sentences; a condition written wrong has the server’s sentence under the right character; steps move with the keys; it is saved switched off', async ({ page }) => {
  test.setTimeout(90_000);
  const name = unique('Big leads');
  await page.goto('/setup/flows/new');
  await page.getByRole('textbox', { name: 'Flow name' }).fill(name);
  await expect(page.locator('.fw-step').first()).toContainText(/When\s*A lead\s*is made/);
  await page.getByRole('button', { name: 'Only if' }).click();
  const cond = page.getByRole('textbox', { name: 'If', exact: true });
  await cond.fill('NOT(ISBLANK(Emial))');
  // "Lead has no field Emial", under the E it starts at: the thirteenth character.
  const first = page.locator('.fw-step', { has: cond });
  await expect(first.locator('.fx-says .late')).toContainText('no field Emial');
  await expect(first.locator('.fx-m mark')).toHaveText('E');
  expect(await first.locator('.fx-m').evaluate(pre => pre.textContent!.indexOf('E'))).toBe(12);
  await expect(first).toHaveClass(/bad/);
  // While the flow can't work, Save is not the filled button; what may be written is at the box, a press each.
  await expect(page.getByRole('button', { name: 'Save', exact: true })).not.toHaveClass(/primary/);
  await expect(page.locator('main .btn.primary:visible')).toHaveCount(0);
  await expect(first.locator('.fx-help')).toContainText('PRIORVALUE');
  await expect(first.locator('.fx-help')).toContainText('AND');
  await shot(page, '10-flow-wrong', false);
  await cond.fill('NOT(ISBLANK(email))');
  await expect(first.locator('.fok')).toHaveText('Reads well');
  await page.getByRole('button', { name: /^If/ }).first().click();
  await expect(page.locator('.fw-step').nth(1)).toContainText(/If\s*Email\s*is filled in\s*else stop/);

  // Two steps, then the second moved above the first with the arrow keys on its grip.
  await page.getByRole('button', { name: 'Add a step' }).click();
  await page.getByRole('menuitem', { name: 'Tell someone' }).click();
  await page.getByRole('combobox', { name: 'Whom' }).selectOption({ label: 'The record’s owner' });
  await page.getByRole('textbox', { name: /^Say/ }).fill('{{Name}} wrote in.');
  await page.getByRole('button', { name: 'Add a step' }).click();
  await page.getByRole('menuitem', { name: 'Wait', exact: true }).click();
  const said = () => page.locator('.fw-open').allInnerTexts();
  await expect(page.locator('.fw-open')).toHaveCount(2);
  // A merge field is said as its chip, a wait in days.
  expect((await said()).map(t => t.replace(/\s+/g, ' '))).toEqual([expect.stringMatching(/^Then Step 1 Tell the owner “ ?Name wrote in\.”/), expect.stringMatching(/^Then Step 2 Wait 1 day/)]);
  await page.getByRole('button', { name: 'Move step 2 with the arrow keys' }).focus();
  await page.keyboard.press('ArrowUp');
  await expect(page.locator('.fw-open').first()).toContainText('Wait');
  // A step that cannot be: the server says so on the step, before anything is saved.
  await page.getByRole('button', { name: 'Step 1: Wait' }).click();
  await page.getByRole('spinbutton', { name: 'How long' }).fill('0');
  await page.getByRole('button', { name: 'Save', exact: true }).click();
  const bad = page.locator('.fw-step.bad');
  await expect(bad).toContainText('Wait some days or hours, up to a year, or until a date.');
  await page.getByRole('spinbutton', { name: 'How long' }).fill('2');
  // An approval's two ways on are drawn plainly.
  await page.getByRole('button', { name: 'Add a step' }).click();
  await page.getByRole('menuitem', { name: 'Ask for approval' }).click();
  await page.getByRole('combobox', { name: 'Whom' }).selectOption({ label: 'The record’s owner' });
  await page.getByRole('button', { name: 'Add a step' }).click();
  await page.getByRole('menuitem', { name: 'Set a field' }).click();
  await page.getByRole('radio', { name: 'If approved' }).click();
  await page.getByRole('button', { name: 'Field', exact: true }).click();
  await expect(page.locator('.fw-fork')).toHaveText('If approved');
  // On a phone one head at a time: the page's own at the top; once the steps are scrolled, the
  // strip pinned under the bar keeps the flow's way back, name and state in view.
  if (phone()) {
    await page.evaluate(() => scrollTo(0, 0));
    await expect(page.locator('.fw-pin')).toBeHidden();
    await page.evaluate(() => scrollTo(0, document.documentElement.scrollHeight));
    await expect(page.locator('.fw-pin')).toBeInViewport({ ratio: 1 });
    await expect(page.locator('.fw-pin')).toContainText(/Not saved yet|On|Off/);
    await expect(page.getByRole('link', { name: 'Back to Flows' })).toBeInViewport();
  }
  await shot(page, '10-flow');
  await page.getByRole('button', { name: 'Save', exact: true }).click();
  // Saved as version 1, switched off, with what stops it running said before the switch is tried.
  await expect(page).toHaveURL(/\/setup\/flows\/\d+$/);
  const band = page.getByRole('region', { name: 'The saved version' });
  await expect(band).toContainText('Version 1 is saved and not running.');
  await expect(page.getByRole('switch', { name: 'On' })).not.toBeChecked();
  const id = Number(page.url().split('/').pop());
  const saved = await json(page, `/api/setup/flows/${id}`);
  expect(saved.is_active).toBe(false);
  expect(saved.versions[0].steps.map((s: { do: string }) => s.do)).toEqual(['wait', 'tell', 'ask', 'set']);
  // Its last step sets a field to nothing yet: the band says so, the step is marked, and Switch it on is not offered.
  await expect(band).toContainText('Step 4 still needs a value');
  await expect(band.getByRole('button', { name: 'Switch it on' })).toHaveCount(0);
  await expect(page.locator('.fw-step.todo')).toHaveCount(1);
  await shot(page, '10-flow-saved', false);
  await page.request.delete(`/api/setup/flows/${id}`);
});

test('a flow that breaks is found from its runs: at which step, and why, with the button that goes to fix it; and Setup’s home leads with it', async ({ page }) => {
  test.setTimeout(90_000);
  const tag = unique('Spam Supply Co'), name = unique('Mark spam leads');
  // A step that must fail: a lead made Unqualified with no reason, which a rule refuses.
  const flow = await post(page, '/api/setup/flows', { name, object: 'lead', trigger: 'made', trigger_detail: {}, criteria: `company = "${tag}"`,
    steps: [{ do: 'tell', owner: true, message: '{{Name}} came in.' }, { do: 'set', values: { status: 'Unqualified' } }, { do: 'wait', days: 1 }] });
  await post(page, `/api/setup/flows/${flow.id}/switch`, { on: true });
  const lead = await post(page, '/api/records/lead', { values: { first_name: 'Ilona', last_name: unique('Varga'), company: tag } });
  await work(page);

  await page.goto('/setup');
  const strip = page.locator('.attn li', { hasText: name });
  await expect(strip).toContainText('failed a run in the last day');
  await expect(strip).toHaveClass(/bad/);
  // In an Admin's words, what is wrong with the flow, and the button that opens that step.
  await expect(strip).toContainText('Step 2 needs Unqualified reason too.');
  await expect(page.locator('main .btn.primary:visible')).toHaveCount(1);
  await expect(strip.locator('.btn.primary')).toHaveText('Fix step 2');
  await shot(page, '08a-setup-needs');
  await strip.locator('.btn.primary').click();
  await expect(page).toHaveURL(new RegExp(`/setup/flows/${flow.id}\\?step=1`));
  await expect(page.locator('.fw-step.open')).toContainText('Set');

  await page.goto(`/setup/flows/${flow.id}?tab=runs`);
  await expect(page.locator('.fw-state')).toContainText('1 run failed in the last day');
  const run = page.locator('.rn > li', { hasText: lead.last_name });
  // Done, failed here, not reached: and the step and the sentence beside it.
  await expect(run.locator('.run i')).toHaveClass(['ok', 'bad', '']);
  // The flow is what is wrong (its Set step leaves the reason the rule asks for): the filled
  // button opens that step, what the save was told comes second, and Try again stays plain.
  await expect(run.locator('.rn-fail b')).toHaveText('Step 2 needs Unqualified reason too.');
  await expect(run.locator('.rn-fail')).toContainText('Say why it is unqualified.');
  await expect(run.locator('.rn-fail .btn.primary')).toHaveText('Fix step 2');
  await expect(run.getByRole('button', { name: 'Try again' })).toBeEnabled();
  await expect(run.getByRole('button', { name: 'Try again' })).not.toHaveClass(/primary/);
  // The rail's steps are numbered 1 to 3, the run has a dot for each, and its trace a line for each, numbered the same.
  await expect(page.locator('.fw-step .fw-num')).toHaveText(['1', '2', '3']);
  await expect(run.locator('.run i')).toHaveCount(await page.locator('.fw-step .fw-num').count());
  await run.getByRole('button').first().click();
  await expect(run.locator('.rn-steps .rn-n')).toHaveText(['1', '2', '3']);
  await expect(run.locator('.rn-steps')).not.toContainText(/\d ms\b/);
  await run.getByRole('button').first().click();
  await shot(page, phone() ? '10-flow-runs-failed' : '10-flow-failed');
  if (phone()) {
    await page.getByRole('navigation', { name: 'Flow' }).getByText('Flow').click();
    await shot(page, '10-flow-failed');
  }
  // On the rail, the step it stopped at is the one marked, with the same sentence.
  await expect(page.locator('.fw-step.bad')).toHaveCount(phone() ? 1 : 1);
  await expect(page.locator('.fw-step.bad')).toContainText('Set');
  await expect(page.locator('.fw-step.bad')).toContainText('Step 2 needs Unqualified reason too.');

  // Put right at the record (a reason given), Try again carries the run on to its wait.
  await page.request.patch(`/api/records/lead/${lead.id}`, { data: { values: { unqualified_reason: 'Junk' }, was: {} } });
  if (phone()) await page.getByRole('navigation', { name: 'Flow' }).getByText('Log').click();
  await run.getByRole('button', { name: 'Try again' }).click();
  await expect(run.locator('.run i')).toHaveClass(['ok', 'ok', 'now']);
  await expect(run.locator('.rn-w')).toBeVisible();
  await expect(run).toContainText(/Waits until/);
  expect((await json(page, `/api/records/lead/${lead.id}?fields=status`)).status).toBe('Unqualified');
  await page.request.delete(`/api/setup/flows/${flow.id}`);
  await page.request.delete(`/api/records/lead/${lead.id}`);
});

test('an approval asked through a flow holds the change that set it off: the deal stays where it was until Tom says yes, then moves', async ({ page, context }) => {
  test.setTimeout(120_000);
  const tom = await userId(page, 'Tom Lindqvist');
  // Sam's open deal over $50,000, in Negotiation (with the next step that stage asks for) before the flow is on.
  await as(context, 'Sam Idowu');
  const open = encodeURIComponent(JSON.stringify([{ field: 'is_closed', op: '=', value: false }, { field: 'amount', op: '>', value: 5_000_000 }]));
  const deal = (await json(page, `/api/records/opportunity?scope=mine&limit=1&fields=name,stage_id,description&filter=${open}`)).records[0];
  const path = `/api/records/opportunity/${deal.id}`;
  expect((await page.request.patch(path, { data: { values: { stage_id: 'Negotiation', next_step: 'Send the contract' }, was: {} } })).status()).toBe(200);
  await as(context, 'Maya Okafor');
  const flow = await post(page, '/api/setup/flows', { name: unique('Big wins need Tom'), object: 'opportunity', trigger: 'field_becomes', trigger_detail: { field: 'stage_id', value: 'Closed Won' }, criteria: 'Amount > 50000',
    steps: [{ do: 'ask', user: tom, message: 'Close {{Name}} as won at {{Amount}}?' }, { do: 'set', on: 'approved', values: { description: 'Won with Tom’s yes', next_step: 'Hand over to delivery' } }, { do: 'tell', on: 'rejected', owner: true, message: 'Not this time.' }] });
  await post(page, `/api/setup/flows/${flow.id}/switch`, { on: true });
  // The rail says the Ask holds the change, and the trigger says the stage by its name.
  await page.goto(`/setup/flows/${flow.id}`);
  await expect(page.locator('.fw-holds')).toHaveText('Holds the change until answered');
  await expect(page.locator('.fw-step').first()).toContainText('Closed Won');

  // Sam wins it: the change waits, and he is told whom it waits for, never that it is won.
  await as(context, 'Sam Idowu');
  const asked = await page.request.patch(path, { data: { values: { stage_id: 'Closed Won' }, was: {} } }).then(r => r.json());
  expect(asked.held).toBe('Sent to Tom Lindqvist to approve.');
  expect((await json(page, `${path}?fields=is_closed`)).is_closed).toBe(false);

  // The asker sees who is asked and the change that waits; the server refuses another with its sentence.
  await page.goto(`/o/opportunity/${deal.id}`);
  const waits = page.getByRole('region', { name: 'Waiting for approval' });
  await expect(waits).toContainText('Waiting for Tom Lindqvist to approve');
  await expect(waits).toContainText('Needs approval');
  await expect(waits.locator('.apv-c li', { hasText: 'Stage' }).locator('.was')).toHaveText('Negotiation');
  await expect(waits.locator('.apv-c li', { hasText: 'Stage' }).locator('b')).toHaveText('Closed Won');
  await expect(page.locator('main .btn.primary:visible')).toHaveCount(0);
  const refused = await page.request.patch(path, { data: { values: { next_step: 'Something else' }, was: {} } });
  expect(refused.status()).toBe(400);
  expect(await refused.text()).toContain("This opportunity waits for Tom Lindqvist to approve it, and can't be changed until they answer.");
  await shot(page, '10b-approval-waiting', false);
  // Sam is no Admin: none of Setup or its flows.
  await page.goto(`/setup/flows/${flow.id}`);
  await expect(page).toHaveURL(/\/$/);
  expect((await page.request.get(`/api/setup/flows/${flow.id}/runs`)).status()).toBe(403);

  // The approver: first on Home, and at the top of the bell; Approve is the filled button.
  await as(context, 'Tom Lindqvist');
  await page.goto('/');
  const card = page.getByRole('region', { name: 'Asked of you' }).filter({ hasText: deal.name });
  await expect(card).toContainText('Sam Idowu asks you to approve');
  // What is being approved, without opening anything: the flow's words with money as money, the record, and the change struck beside the new.
  await expect(card.locator('.apv-t')).toContainText(`Close ${deal.name} as won at $`);
  await expect(card.locator('.apv-t')).toHaveText(/ at \$\d{1,3}(,\d{3})+\?$/);
  await expect(card.locator('.apv-r')).toContainText(deal.name);
  const change = card.locator('.apv-c li', { hasText: 'Stage' });
  await expect(change.locator('.was')).toHaveText('Negotiation');
  await expect(change.locator('b')).toHaveText('Closed Won');
  await expect(page.locator('main .btn.primary:visible')).toHaveText(['Approve']);
  await shot(page, '10b-approval', false);
  await page.getByRole('button', { name: /^Notifications/ }).click();
  // The bell holds it once, as one line with Decline and Approve, never a second copy of the card behind it; and no notice line for the same ask.
  const bell = page.getByRole('dialog', { name: 'Notifications' });
  const line = bell.getByRole('region', { name: 'Asked of you' }).filter({ hasText: deal.name });
  await expect(line).toHaveCount(1);
  await expect(line).toContainText(`Sam asks: ${deal.name} → Closed Won`);
  await expect(line.locator('.apv-t, .apv-c, .apv-r, input')).toHaveCount(0);
  await expect(line.getByRole('button')).toHaveText(['Decline', 'Approve']);
  await expect(bell.locator('.bp-n', { hasText: 'asks you to approve' }).filter({ hasText: deal.name })).toHaveCount(0);
  await shot(page, '10b-approval-bell', false);
  await page.keyboard.press('Escape');
  await page.goto(`/o/opportunity/${deal.id}`);
  await expect(page.getByRole('region', { name: 'Asked of you' }).locator('.apv-c .was')).toHaveText('Negotiation');
  await expect(page.locator('main .btn.primary:visible')).toHaveText(['Approve']);
  await shot(page, '10b-approval-record', false);
  await page.goto('/');
  await card.getByRole('textbox').fill('Good margin');
  await card.getByRole('button', { name: 'Approve' }).click();
  await expect(card).toHaveCount(0);

  // Approved: the deal is won now, as Sam, and the flow carries on down "If approved".
  await as(context, 'Maya Okafor');
  expect((await json(page, `${path}?fields=is_closed,is_won`)).is_won).toBe(true);
  await work(page);
  expect((await json(page, path)).description).toBe('Won with Tom’s yes');
  await page.goto(`/setup/flows/${flow.id}?tab=runs`);
  const run = page.locator('.rn > li', { hasText: deal.name });
  await expect(run.locator('.run i')).toHaveClass(['ok', 'ok', 'skip']);
  await expect(run).toContainText('Done');
  await run.getByRole('button').first().click();
  await expect(run.locator('.rn-steps')).toContainText('Approved by Tom Lindqvist, and the change was made');
  await shot(page, '10-flow-approved', false);
  await as(context, 'Sam Idowu');
  await page.goto(`/o/opportunity/${deal.id}`);
  await expect(page.getByRole('region', { name: 'Waiting for approval' })).toHaveCount(0);
  if (phone()) await expect(page.locator('.tl').first()).toBeVisible();
  await expect(page.locator('.tl-i', { hasText: 'Approved' }).first()).toContainText('“Good margin”');
  await shot(page, '10b-approval-answered', false);
  await as(context, 'Maya Okafor');
  await off(page, flow.id);
  expect((await page.request.patch(path, { data: { values: { stage_id: deal.stage_id, description: deal.description ?? null }, was: {} } })).status()).toBe(200);
});

test('someone who is not an Admin sees none of the flows, but sees an approval asked of them, and answers it', async ({ page, context }) => {
  const company = unique('Saffron Events'), sam = await userId(page, 'Sam Idowu');
  const flow = await post(page, '/api/setup/flows', { name: unique('Event leads need Sam'), object: 'lead', trigger: 'made', trigger_detail: {}, criteria: `company = "${company}"`, steps: [{ do: 'ask', user: sam, message: 'May {{Name}} be worked?' }] });
  await post(page, `/api/setup/flows/${flow.id}/switch`, { on: true });
  const lead = await post(page, '/api/records/lead', { values: { last_name: unique('Abara'), company } });
  await work(page);
  await as(context, 'Sam Idowu');
  await page.goto('/');
  await expect(page.getByRole('link', { name: 'Setup', exact: true })).toHaveCount(0);
  const card = page.getByRole('region', { name: 'Asked of you' }).filter({ hasText: lead.last_name });
  await expect(card).toContainText('Maya Okafor asks you to approve');
  await card.getByRole('textbox').fill('Not yet');
  await card.getByRole('button', { name: 'Decline' }).click();
  await expect(card).toHaveCount(0);
  for (const path of ['/api/setup/flows', `/api/setup/flows/${flow.id}`, '/api/setup/work', '/api/setup/jobs', '/api/setup/webhooks']) expect((await page.request.get(path)).status()).toBe(403);
  await as(context, 'Maya Okafor');
  await work(page);
  const run = (await json(page, `/api/setup/flows/${flow.id}/runs`))[0];
  expect(run.state).toBe('done');
  expect(run.steps.at(-1).answer).toBe('rejected');
  await off(page, flow.id);
  await page.request.delete(`/api/records/lead/${lead.id}`);
});

test('work that gave up says why, with Retry; an address’s secret is shown once', async ({ page }) => {
  // What gave up, as the server lists it, drawn: a field that can't be unique says which records share which value, each a chip to open.
  const two = (await json(page, '/api/records/account?limit=2&fields=name')).records.map((r: { id: number; name: string }) => ({ id: r.id, object: 'account', name: r.name }));
  await page.route('**/api/setup/jobs', r => r.fulfill({ json: [{ id: 9001, kind: 'index', what: 'Getting a field ready', about: '1', error: 'Two accounts have the same Tax ID, so it can’t be made unique yet. Change one of them, then try again.', tries: 5, failed_at: new Date().toISOString(),
    clash: { field: 'Tax ID', plural: 'accounts', value: '77-0412', records: two } }] }));
  await page.route('**/api/setup/work', async r => r.fulfill({ json: { ...(await (await r.fetch()).json()), gave_up: 1 } }));
  await page.goto('/setup/flows/work');
  const stuck = page.locator('.wo-l li');
  await expect(stuck).toContainText('Couldn’t make Tax ID unique');
  await expect(stuck).toContainText('2 accounts share 77-0412');
  await expect(stuck.locator('.rchip')).toHaveText([two[0].name, two[1].name]);
  await expect(stuck.getByRole('button', { name: 'Retry' })).toBeVisible();
  await expect(page.locator('.wo-n .bad')).toHaveText('1 gave up');
  await expect(page.getByRole('main')).not.toContainText('Until it is live');
  await dueAgrees(page);
  await shot(page, '10-work-gave-up');
  await page.unroute('**/api/setup/jobs');
  await page.unroute('**/api/setup/work');

  // The addresses flows call are API and webhooks' Calls out, a press from Flows.
  await page.goto('/setup/flows');
  await page.getByRole('navigation', { name: 'Automation' }).getByRole('link', { name: 'Addresses' }).click();
  await expect(page).toHaveURL(/\/setup\/api$/);
  await page.getByRole('button', { name: 'New address' }).first().click();
  await page.getByRole('textbox', { name: 'Name' }).fill('Warehouse');
  // An address inside this computer is refused, with the server's sentence.
  await page.getByRole('textbox', { name: /^Address/ }).fill('http://localhost:9/hook');
  await page.getByRole('button', { name: 'Save address' }).click();
  await expect(page.locator('.wh-form .late')).toBeVisible();
  // Refused: the address is ringed, its sentence under it, and Save address stands back until it changes.
  await expect(page.getByRole('textbox', { name: /^Address/ })).toHaveAttribute('aria-invalid', 'true');
  await expect(page.getByRole('button', { name: 'Save address' })).not.toHaveClass(/primary/);
  await shot(page, '10-webhook-refused', false);
  // One the server takes: its secret once, with Copy, and never in the list.
  const secret = '9f2c7e41b8d03a6f5e1c94b27d0a8e36c5f19b4e72d6a03f8c1e5b9d24a7f60e';
  await page.route('**/api/setup/webhooks', r => (r.request().method() === 'POST' ? r.fulfill({ json: { id: 77, secret } }) : r.fulfill({ json: [{ id: 77, name: 'Warehouse', url: 'https://hooks.example.com/crm', is_active: true, created_at: new Date().toISOString(), used_by: 1, called_at: new Date(Date.now() - 3600_000).toISOString(), waiting: 0, sends: [] }] })));
  await page.getByRole('textbox', { name: /^Address/ }).fill('https://hooks.example.com/crm');
  await page.getByRole('button', { name: 'Save address' }).click();
  const once = page.getByRole('region', { name: 'Its secret, shown this once' });
  await expect(once.getByRole('textbox')).toHaveValue(secret);
  await expect(page.locator('main .btn.primary:visible')).toHaveText(['Copy']);
  await shot(page, '10-webhook-secret', false);
  await once.getByRole('button', { name: 'Done' }).click();
  await expect(page.locator('.wh-l li code')).toHaveText('hooks.example.com/crm');
  await expect(page.locator('.wh-l li')).toContainText('Used by 1 flow');
  await expect(page.locator('.wh-l li .lnk')).toHaveClass(/ok/);
  await expect(page.getByRole('main')).not.toContainText(secret);
  await shot(page, '10-webhooks');
  await page.unroute('**/api/setup/webhooks');
});

test('how a flow starts and stops: an activity with its kinds and words, how often for a record, who may run it by hand, Stop when, and the steps the engine has', async ({ page }) => {
  test.setTimeout(120_000);
  await page.goto('/setup/flows/new');
  await page.getByRole('textbox', { name: 'Flow name' }).fill(unique('Churn signals'));
  await page.getByRole('button', { name: /^When/ }).click();
  await page.getByRole('radio', { name: 'has an activity logged' }).click();
  for (const k of ['Mail in', 'Call']) await page.getByRole('checkbox', { name: k, exact: true }).click();
  const words = page.getByRole('textbox', { name: /^Saying any of/ });
  for (const w of ['cancel', 'price increase']) {
    await words.fill(w);
    await words.press('Enter');
  }
  await expect(page.locator('.fs-words .chip')).toHaveText(['cancel', 'price increase']);
  await page.getByRole('spinbutton', { name: 'At least' }).fill('2');
  await expect(page.getByRole('spinbutton', { name: 'in days' })).toHaveValue('7');
  // How often it runs for one record, and whom besides the Admins it lets run it by hand: a press each.
  await page.getByRole('radio', { name: 'Once a week' }).click();
  await page.getByRole('checkbox', { name: 'Sales', exact: true }).click();
  const when = page.locator('.fw-step').first();
  await expect(when).toContainText(/has\s*Mail in\s*or\s*Call\s*saying\s*cancel\s*or\s*price increase\s*at least 2 times in 7 days\s*once a week per record/);
  await shot(page, 'flows-when');
  await page.getByRole('button', { name: /^When/ }).click();

  // Stop when: a line of the flow's own, under how it starts.
  await page.getByRole('button', { name: 'Stop when' }).click();
  const stop = page.getByRole('textbox', { name: 'Stop when', exact: true });
  await stop.fill('ISPICKVAL(Status, "Unqualified")');
  await expect(page.locator('.fw-step', { has: stop }).locator('.fok')).toHaveText('Reads well');
  const stopLine = page.locator('.fw-step', { hasText: 'Stop when' });
  await stopLine.locator('.fw-line').click();
  await expect(stopLine).toHaveText(/^\s*Stop when\s*Lead status\s*is\s*Unqualified\s*$/);

  // The steps the engine had and the screen didn't: Enrol, the manager told and asked, a wait in open hours until something holds, an If with an Otherwise.
  const add = async (kind: string) => {
    await page.getByRole('button', { name: 'Add a step' }).click();
    await page.getByRole('menuitem', { name: kind }).click();
  };
  // The step above folds as the new one opens: a press is tried again until what it chose is chosen.
  const choose = (name: string) => expect(() => page.getByRole('radio', { name, exact: true }).check({ timeout: 2000 })).toPass();
  await add('Enrol in a sequence');
  await page.getByRole('combobox', { name: /^Sequence/ }).selectOption({ label: 'New lead follow-up' });
  await add('Tell someone');
  await page.getByRole('combobox', { name: 'Whom' }).selectOption({ label: 'The owner’s manager' });
  await page.getByRole('textbox', { name: /^Say/ }).fill('{{Name}} may leave.');
  // Slack and Teams are not joined here: where to join them is said where they would be.
  await expect(page.getByRole('link', { name: 'To post to Slack or Teams, join them in Connections' })).toBeVisible();
  await shot(page, 'flows-tell', false);
  await add('Wait');
  await choose('Until it holds');
  await page.getByRole('spinbutton', { name: 'How long' }).fill('3');
  await page.getByRole('textbox', { name: 'Until this holds', exact: true }).fill('ISPICKVAL(Status, "Working")');
  await page.getByRole('checkbox', { name: /^Count only open hours/ }).check();
  await shot(page, 'flows-wait', false);
  await add('If');
  await page.getByRole('button', { name: 'Write a formula' }).click();
  await page.getByRole('textbox', { name: 'If', exact: true }).fill('ISPICKVAL(Rating, "Hot")');
  await page.getByRole('button', { name: 'Add to If' }).click();
  await page.getByRole('menuitem', { name: 'Ask for approval' }).click();
  await page.getByRole('combobox', { name: 'Whom' }).selectOption({ label: 'The owner’s manager' });
  await expect(page.locator('.fw-step.open').last()).toContainText('A Manager who shares a team with the owner');
  await page.getByRole('textbox', { name: /^What is asked/ }).fill('Offer {{Name}} a discount?');
  await page.getByRole('button', { name: 'Else', exact: true }).click();
  await page.getByRole('button', { name: 'Add to Else' }).click();
  await page.getByRole('menuitem', { name: 'Tell someone' }).click();
  await page.getByRole('combobox', { name: 'Whom' }).selectOption({ label: 'The record’s owner' });
  await page.getByRole('textbox', { name: /^Say/ }).fill('Call {{Name}} today.');
  await page.getByRole('button', { name: 'Step 6: Tell' }).click();
  await expect(page.locator('.fw-way')).toHaveText(/^\s*Else\s*$/);
  await expect(page.locator('.fw-open')).toHaveText([/Enrol\s*them in\s*New lead follow-up/, /Tell\s*the owner’s manager/, /Wait\s*until\s*Lead status\s*is\s*Working\s*at most\s*3 days\s*counting open hours/,
    /If\s*Rating\s*is\s*Hot/, /Ask\s*the owner’s manager\s*to approve/, /Tell\s*the owner/]);
  await page.evaluate(() => scrollTo(0, 0));
  await shot(page, 'flows-build');
  await page.getByRole('button', { name: 'Save', exact: true }).click();
  await expect(page).toHaveURL(/\/setup\/flows\/\d+$/);
  const id = Number(page.url().split('/').pop());
  const v = (await json(page, `/api/setup/flows/${id}`)).versions[0];
  expect(v.trigger).toBe('activity');
  expect(v.trigger_detail).toEqual({ kinds: ['email_in', 'call'], words: ['cancel', 'price increase'], at_least: 2, days: 7 });
  expect([v.runs, v.stop_when, v.run_by]).toEqual(['week', 'ISPICKVAL(Status, "Unqualified")', ['sales']]);
  expect(v.steps.map((s: { do: string }) => s.do)).toEqual(['enrol', 'tell', 'wait', 'if']);
  expect(v.steps[3].ways.map((w: { if?: string; steps: { do: string }[] }) => [w.if, w.steps[0].do])).toEqual([['ISPICKVAL(Rating, "Hot")', 'ask'], [undefined, 'tell']]);
  expect(v.steps[2]).toMatchObject({ holds: 'ISPICKVAL(Status, "Working")', days: 3, open_hours: true });
  expect(v.problems ?? []).toEqual([]);
  await expect(page.getByRole('region', { name: 'The saved version' }).getByRole('button', { name: 'Switch it on' })).toBeVisible();
  await page.request.delete(`/api/setup/flows/${id}`);
});

test('a flow run by hand from a record and from a list, for whoever it lets; and each run says why it started and why it ended', async ({ page, context }) => {
  test.setTimeout(120_000);
  const tag = unique('Hollis Bakery');
  const flow = await post(page, '/api/setup/flows', { name: unique('Warm them up'), object: 'lead', trigger: 'by_hand', trigger_detail: {}, criteria: '', runs: 'once', run_by: ['sales'],
    steps: [{ do: 'set', values: { rating: 'Warm' } }] });
  const admins = await post(page, '/api/setup/flows', { name: unique('Admins only'), object: 'lead', trigger: 'by_hand', trigger_detail: {}, criteria: '', steps: [{ do: 'set', values: { rating: 'Hot' } }] });
  for (const f of [flow, admins]) await post(page, `/api/setup/flows/${f.id}/switch`, { on: true });
  const sam = await userId(page, 'Sam Idowu');
  const leads = [];
  for (const last of ['Brook', 'Carver']) leads.push(await post(page, '/api/records/lead', { values: { last_name: unique(last), company: tag, owner_id: sam } }));

  // Sam, in Sales, runs it from his lead's menu: only the flow that lets Sales run it is offered.
  await as(context, 'Sam Idowu');
  await page.goto(`/o/lead/${leads[0].id}`);
  await page.getByRole('button', { name: /^More: / }).click();
  await page.getByRole('menuitem', { name: 'Run a flow' }).click();
  const menu = page.getByRole('menu', { name: 'Run a flow' });
  await expect(menu.getByRole('menuitem')).toHaveText([flow.name]);
  await shot(page, 'flows-record-run', false);
  await menu.getByRole('menuitem', { name: flow.name }).click();
  await expect(page.locator('.toast')).toContainText(`${flow.name} started on it`);
  await expect.poll(async () => (await json(page, `/api/records/lead/${leads[0].id}?fields=rating`)).rating, { timeout: 15_000 }).toBe('Warm');

  // From the list, on both: it runs once per lead, so the one it ran for is left out, and said so.
  const filter = encodeURIComponent(JSON.stringify([{ field: 'company', op: '=', value: tag }]));
  await page.goto(`/o/lead?scope=all&f=${filter}`);
  const rows = page.locator(phone() ? '.plist li' : '.dt tbody tr');
  await expect(rows).toHaveCount(2);
  for (const n of [0, 1]) await rows.nth(n).getByRole('checkbox').check();
  const bar = page.getByRole('toolbar');
  if (phone()) {
    await bar.getByRole('button', { name: 'More' }).click();
    await page.getByRole('menuitem', { name: 'Run a flow' }).click();
  } else await bar.getByRole('button', { name: 'Run a flow' }).click();
  await expect(menu).toContainText('Run a flow on 2 records');
  await shot(page, 'flows-list-run', false);
  await menu.getByRole('menuitem', { name: flow.name }).click();
  await expect(page.locator('.toast')).toContainText(`${flow.name} started on 1 record; 1 left out, as it doesn’t fit them`);
  await expect.poll(async () => (await json(page, `/api/records/lead/${leads[1].id}?fields=rating`)).rating, { timeout: 15_000 }).toBe('Warm');

  // Someone the flow doesn't name is offered none, and told so where they look.
  await as(context, 'Priya Shah');
  expect(await json(page, '/api/records/lead/flows')).toMatchObject({ flows: [] });
  expect((await page.request.post(`/api/setup/flows/${flow.id}/run`, { data: { record_ids: [leads[0].id] } })).status()).toBe(404);

  // A flow made to stop: a lead made Cold while its run waits.
  await as(context, 'Maya Okafor');
  const stopping = await post(page, '/api/setup/flows', { name: unique('Nurture'), object: 'lead', trigger: 'made', trigger_detail: {}, criteria: `company = "${tag}"`,
    stop_when: 'ISPICKVAL(Rating, "Cold")', steps: [{ do: 'wait', days: 2 }, { do: 'tell', owner: true, message: 'Call {{Name}}.' }] });
  await post(page, `/api/setup/flows/${stopping.id}/switch`, { on: true });
  const cold = await post(page, '/api/records/lead', { values: { last_name: unique('Dunmore'), company: tag } });
  await work(page);
  await page.request.patch(`/api/records/lead/${cold.id}`, { data: { values: { rating: 'Cold' }, was: {} } });

  // The runs say why each started and why it ended.
  await page.goto(`/setup/flows/${flow.id}?tab=runs`);
  const run = page.locator('.rn > li', { hasText: leads[0].last_name });
  await expect(run).toContainText('Done');
  await run.getByRole('button').first().click();
  await expect(run.locator('.rn-why')).toHaveText(['Run by hand by Sam Idowu', 'It ran to its last step.']);
  await shot(page, 'flows-runs-hand', false);
  await page.goto(`/setup/flows/${stopping.id}?tab=runs`);
  const stopped = page.locator('.rn > li', { hasText: cold.last_name });
  await expect(stopped).toContainText('Stopped');
  await stopped.getByRole('button').first().click();
  await expect(stopped.locator('.rn-why')).toHaveText(['It was made, by Maya Okafor.', /Stopped: its record met\s*Rating\s*is\s*Cold/]);
  await expect(stopped.locator('.rn-steps li').nth(1)).toContainText('Stopped here');
  await shot(page, 'flows-runs-stopped', false);
  for (const f of [flow, admins, stopping]) await page.request.delete(`/api/setup/flows/${f.id}`);
  for (const l of [...leads, cold]) await page.request.delete(`/api/records/lead/${l.id}`);
});
