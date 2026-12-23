import { BrowserContext, expect, Page, test } from '@playwright/test';
import { shot, unique } from './kit';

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
  // Both ends of the line say what they are; what waits is listed, each with when it runs next. What a write left due may be done already.
  await expect(page.locator('.wo-e small')).toHaveText(['llocal’s schedule', 'This CRM']);
  await expect(page.locator('.wo-n > *').first()).toHaveText(/^\d+ due now$/);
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
  // A field and what it holds come first, and a formula last.
  await expect(page.getByRole('combobox', { name: 'Field 1' })).toBeVisible();
  await page.getByRole('button', { name: 'Another kind of condition' }).click();
  await page.getByRole('menuitem', { name: 'A formula' }).click();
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
  await expect(page.locator('.tl-i', { hasText: 'Approved' }).first()).toContainText('“Good margin”');
  await shot(page, '10b-approval-answered', false);
  await as(context, 'Maya Okafor');
  await off(page, flow.id);
  expect((await page.request.patch(path, { data: { values: { stage_id: deal.stage_id, description: deal.description ?? null }, was: {} } })).status()).toBe(200);
});
