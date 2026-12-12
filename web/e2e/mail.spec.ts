import { BrowserContext, Locator, Page, expect, test } from '@playwright/test';
import { frozen, phone, shot, unique } from './kit';

// The browser reads the time from the CRM’s clock: one now on every screen.
frozen();

// Mail and meetings on a record, against the practice mailbox the demo's owner has: threads on
// a deal's timeline, writing with a template and a file, the customer's answer arriving while
// the page is open, a reply in the thread, sending later, a thread only its owner reads, a
// sender nobody knows made a contact, and a meeting made from free times. What a test makes
// it makes on records of its own, and removes.

const people = ['Maya Okafor', 'Tom Lindqvist', 'Sam Idowu', 'Luis Ortega', 'Priya Shah', 'Kai Wen', 'Hannah Cole', 'Ana Brandt'];
const as = (context: BrowserContext, name: string) =>
  context.addCookies([{ name: 'llocal_dev_as', value: String(people.indexOf(name)), url: test.info().project.use.baseURL! }]);
const box = 'maya@alderwoodkitchen.example';
const fits = async (page: Page) => expect(await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)).toBeLessThanOrEqual(0);
/** The one filled Send of a composer: not Send later beside it. */
const sendOf = (form: Locator) => form.getByRole('button', { name: /^Send(?! later)/ });
const earlier = (page: Page) => page.getByRole('list', { name: 'Earlier' });
const next = (page: Page) => page.getByRole('list', { name: 'Next', exact: true });
/** A thread wherever it stands: under Next while it waits for an answer, under Earlier once it has one. */
const threadOf = (page: Page, subject: string) => page.locator('crm-timeline li.th', { hasText: subject });
/** The record's one act, where it stands: the path's end or the head on a computer, the pinned bar on a phone. */
const act = (page: Page, name: string | RegExp) => page.locator(phone() ? '.actbar' : '.pth-acts, .hd-a').getByRole('button', { name });
/** On a phone a photograph is of the window: what it is named for is brought under the shell's bar first. */
const frame = async (page: Page, what: Locator) => { if (phone()) await what.evaluate(el => scrollBy(0, el.getBoundingClientRect().top - 72)); };
const found = async (page: Page, object: string, name: string) =>
  (await page.request.get(`/api/records/${object}?scope=all&limit=20&q=${encodeURIComponent(name)}`).then(r => r.json())).records.find((r: { name: string }) => r.name === name) as { id: number };
const visit = async (page: Page, object: string, id: number) => { await page.goto(`/o/${object}/${id}`); await expect(page.getByRole('heading', { level: 1 })).toBeVisible(); };
/**
 * The work a minute would bring, done now a slice at a time until what is waited for is there:
 * mail written goes, mail arrived is read, a sequence's step is taken.
 */
async function work(page: Page, there: () => Promise<boolean>) {
  for (let i = 0, idle = 0; i < 150 && idle < 20; i++) {
    const more = (await page.request.post('/api/work', { data: {} }).then(r => r.json())).more;
    if (await there()) return;
    if (!more) { idle++; await page.waitForTimeout(200); }
  }
}
const has = (l: Locator, text: string) => async () => (await l.count()) > 0 && (await l.first().innerText()).includes(text);

/** Every request a page made that failed, to hold at the end of a test: none may. */
function watch(page: Page) {
  const failed: string[] = [];
  page.on('response', r => { if (r.status() >= 400 && !r.url().includes('/_llocal/')) failed.push(`${r.status()} ${r.request().method()} ${r.url()}`); });
  return failed;
}

const mine: [string, number][] = [];
async function make(page: Page, object: string, values: Record<string, unknown>) {
  const r = await page.request.post(`/api/records/${object}`, { data: { values } });
  expect(r.ok(), await r.text()).toBe(true);
  const made = await r.json();
  mine.push([object, made.id]);
  return made as { id: number; name: string };
}
test.beforeEach(({ page }) => page.setDefaultTimeout(15_000));
test.afterEach(async ({ page }) => {
  for (const [object, id] of mine.splice(0).reverse()) await page.request.delete(`/api/records/${object}/${id}`);
});

/** A deal of the test's own with its contact, whose address is at a domain of its own. */
async function deal(page: Page, company: string, first: string, last: string, more: Record<string, unknown> = {}) {
  const name = unique(company), domain = name.toLowerCase().replace(/[^a-z0-9]/g, '') + '.example';
  const account = await make(page, 'account', { name, industry: 'Hospitality' });
  const contact = await make(page, 'contact', { first_name: first, last_name: last, email: `${first.toLowerCase()}@${domain}`, account_id: account.id, ...more });
  const stages = (await page.request.get('/api/catalog').then(r => r.json())).pipelines.find((p: { object: string }) => p.object === 'opportunity').stages;
  // Each deal its own size and day, as a real pipeline's are: from its company's name, so a picture is the same each run.
  const seed = [...company].reduce((n, c) => (n * 31 + c.charCodeAt(0)) % 9973, 7);
  const opp = await make(page, 'opportunity', { name: `${name} dish room`, account_id: account.id, amount: 1_250_000 + (seed % 37) * 65_000, close_date: new Date(Date.now() + (12 + (seed % 41)) * 86_400_000).toISOString().slice(0, 10), stage_id: stages[1].id });
  await make(page, 'opportunity_contact_role', { opportunity_id: opp.id, contact_id: contact.id, role: 'Decision Maker', is_primary: true });
  return { account, contact, opp, address: `${first.toLowerCase()}@${domain}`, domain };
}
async function compose(page: Page) {
  if (phone()) {
    await page.locator('.actbar .notef').click();
    await page.getByRole('radio', { name: 'Write an email' }).click();
  } else {
    await page.getByRole('button', { name: 'Write an email' }).click();
  }
  await expect(page.getByRole('form', { name: 'Email' })).toBeVisible();
}

test('mail on a deal reads as threads, and a thread only its owner reads stays hers', async ({ page, context }) => {
  const failed = watch(page);
  const banquet = await found(page, 'opportunity', 'Banquet kitchen ranges');
  await visit(page, 'opportunity', banquet.id);
  // Grace wrote last and waits for an answer: her thread is the first thing under Next, the words beside the
  // person's own face say whose turn it is, and answering her is the view's one filled button.
  const thread = next(page).locator('li.th', { hasText: 'Banquet kitchen ranges: contract and drawings' });
  await expect(thread).toBeVisible();
  await expect(next(page).locator('> li').first()).toContainText('Banquet kitchen ranges: contract and drawings');
  await expect(thread.locator('.tl-n .yours')).toHaveCount(1);
  await expect(thread.locator('.th-turn')).toHaveText('Your turn');
  await expect(act(page, 'Reply to Grace')).toHaveClass(/primary/);
  await expect(page.locator('.btn.primary:visible')).toHaveCount(1);
  // The newest is whole, with only what it added; the ones before it are a line each.
  await expect(thread.getByRole('article')).toHaveCount(1);
  await expect(thread.getByRole('article')).toContainText('Our counsel marked up sections 6 and 9');
  // What it came with is named, as ours are: each file by its kind, its name and its size.
  await expect(thread.getByRole('article').locator('.th-files .chip')).toContainText('Contract redlines.pdf');
  await expect(thread.locator('.th-l')).toHaveCount(3);
  const hers = earlier(page).locator('li.th', { hasText: 'Between us: the old ranges' });
  await expect(hers).toContainText('Only you');
  // Her answer goes tomorrow. It has not happened, so it waits under Next with the way to take it back, and nothing under Earlier is still to come.
  const waiting = page.getByRole('list', { name: 'Next', exact: true }).locator('li', { hasText: 'Between us: the old ranges' });
  await expect(waiting).toContainText(/to Owen Pratt.*Goes tomorrow/s);
  await expect(waiting.getByRole('button', { name: 'Take back' })).toBeVisible();
  await expect(earlier(page)).not.toContainText('Goes ');
  await expect(hers.getByRole('article')).toHaveCount(1);
  // The deal's mail is with two of the account's contacts it has not named among its own: each is offered where its people stand, as the person they are (their face, never the dashed circle a stranger wears), and nobody is added by itself.
  if (phone()) await page.getByRole('link', { name: 'Details' }).click();
  const people = page.getByRole('region', { name: 'People' });
  await expect(people.locator('.rel-row.offer')).toHaveCount(2);
  await expect(people.locator('.rel-row.offer').first()).toContainText(/Grace Holloway.*In 4 mails here/s);
  await expect(people.locator('.rel-row.offer').first().getByRole('img', { name: 'Grace Holloway' })).toHaveText('GH');
  await expect(people.locator('.rel-row.offer .av.none')).toHaveCount(0);
  await expect(people.locator('.rel-row.offer').first().getByRole('button', { name: 'Add Grace Holloway to its people' })).toHaveText('Add to deal');
  await expect(people.locator('.rel-row:not(.offer)')).toHaveCount(0);
  if (phone()) {
    await frame(page, people);
    await expect(people.locator('.rel-row.offer').first()).toBeInViewport({ ratio: 1 });
    await shot(page, '27-mail-people');
  }
  if (phone()) await page.getByRole('link', { name: 'Activity' }).click();
  await fits(page);
  await frame(page, page.locator('.rtabs'));
  await expect(thread.getByRole('article')).toBeInViewport();
  await shot(page, '27-mail-thread');
  if (!phone()) {
    // Beside a long timeline the column of what the record is stays in reach.
    await earlier(page).locator('.tl-i').last().scrollIntoViewIfNeeded();
    await expect(page.getByRole('region', { name: 'People' })).toBeInViewport();
    await shot(page, '27-mail-thread-beside', false);
    await page.evaluate(() => scrollTo(0, 0));
  }
  // Every message opened: who wrote, when, the new part alone, and whether ours went.
  await thread.getByRole('button', { name: /^Open all of/ }).click();
  await expect(thread.getByRole('article')).toHaveCount(4);
  await expect(thread.getByRole('article').first()).toContainText('Contract draft.pdf');
  // The demo's mailboxes are practice ones: what went is kept, and says it went to nobody.
  await expect(thread.getByRole('article').first()).toContainText('Kept here, sent to nobody');
  await expect(thread.getByRole('article').nth(1)).not.toContainText('On Tuesday Maya Okafor wrote');
  // Why it is here is one press or hover away.
  await thread.locator('crm-info button').click();
  await expect(thread.getByRole('note')).toContainText('written from this record');
  await frame(page, thread);
  await expect(thread.getByRole('article').first()).toBeInViewport();
  await shot(page, '27-mail-thread-open');
  // One press on a person offered, and what they do in the deal: they are one of its people, with that part. The demo is left as it was.
  if (phone()) await page.getByRole('link', { name: 'Details' }).click();
  await people.getByRole('button', { name: 'Add Grace Holloway to its people' }).click();
  const parts = people.getByRole('group', { name: 'Grace Holloway in this deal' });
  await expect(parts.getByRole('button', { name: 'Decides' })).toBeVisible();
  await fits(page);
  await shot(page, '27-mail-people-role', false);
  await parts.getByRole('button', { name: 'Evaluates' }).click();
  await expect(people.locator('.rel-row:not(.offer)')).toContainText(/Grace Holloway.*Evaluates/s);
  await expect(people.locator('.rel-row.offer')).toHaveCount(1);
  const roles = await page.request.get(`/api/records/opportunity_contact_role?scope=all&filter=${encodeURIComponent(JSON.stringify([{ field: 'opportunity_id', op: '=', value: banquet.id }]))}`).then(r => r.json());
  expect(roles.records).toHaveLength(1);
  for (const r of roles.records) await page.request.delete(`/api/records/opportunity_contact_role/${r.id}`);
  expect(failed).toEqual([]);


  // Mail that arrives in her own mailbox is hers alone: a colleague who reads the account does not read it until she shares it.
  const d = await deal(page, 'Stone Bridge Bistro', 'Rafael', 'Ortiz');
  expect((await page.request.post('/api/practice/mail', { data: { to: box, from: d.address, name: 'Rafael Ortiz', subject: 'A word before the tender', text: 'Maya, between us: the board has a second bid in hand.' } })).status()).toBe(204);
  await work(page, async () => (await page.request.get(`/api/records/account/${d.account.id}/timeline`).then(r => r.text())).includes('A word before the tender'));
  await visit(page, 'account', d.account.id);
  const word = threadOf(page, 'A word before the tender');
  await expect(word).toContainText('Only you');
  await as(context, 'Tom Lindqvist');
  await visit(page, 'account', d.account.id);
  await expect(earlier(page)).toBeVisible();
  await expect(page.locator('crm-timeline')).not.toContainText('A word before the tender');
  await as(context, 'Maya Okafor');
  await visit(page, 'account', d.account.id);
  // They wrote last and it is hers to answer: the thread stands under Next, its node her own blue circle with the words
  // beside it, and Reply is the view's filled button. Sharing it is one press, where the thread stands.
  await expect(next(page).locator('li.th', { hasText: 'A word before the tender' })).toBeVisible();
  await expect(word.locator('.tl-n .yours')).toHaveCount(1);
  await expect(word.locator('.th-turn')).toHaveText('Your turn');
  await expect(act(page, 'Reply to Rafael')).toHaveClass(/primary/);
  await expect(page.locator('.btn.primary:visible')).toHaveCount(1);
  await expect(word.getByRole('button', { name: 'Share with the team' })).toHaveAttribute('aria-pressed', 'true');
  await expect(word.getByRole('button', { name: 'Share with the team' })).toContainText('Only you');
  await shot(page, '27-mail-private', false);
  await word.getByRole('button', { name: 'Share with the team' }).click();
  await expect(word).not.toContainText('Only you');
  await as(context, 'Tom Lindqvist');
  await visit(page, 'account', d.account.id);
  await expect(earlier(page).locator('li.th', { hasText: 'A word before the tender' })).toContainText('the board has a second bid in hand');
  await as(context, 'Maya Okafor');
});

test('a seller writes from a deal with a template and a file, the answer arrives while the page is open, and the reply stays in the thread', async ({ page }) => {
  test.setTimeout(90_000);
  const failed = watch(page);
  const d = await deal(page, 'Harborview Grill', 'Nadia', 'Brooks');
  const name = unique('Proposal follow-up');
  const template = await page.request.post('/api/templates', { data: { name, object: 'contact', subject: 'The dish room proposal, {{Contact.FirstName}}',
    body: 'Hi {{Contact.FirstName}},\n\nThe proposal for the dish room is attached. As {{Contact.Title}} you will want page 2: the install dates.\n\nShall we talk it through on Thursday?' } }).then(r => r.json());
  try {
    await visit(page, 'opportunity', d.opp.id);
    await compose(page);
    const form = page.getByRole('form', { name: 'Email' });
    // To already holds who it is for; Cc and Bcc wait behind their words.
    await expect(form.locator('.ml-c')).toContainText('Nadia Brooks');
    await expect(form.getByRole('button', { name: phone() ? 'Cc and Bcc' : 'Cc', exact: true })).toBeVisible();
    await expect(form.locator('.ml-from')).toContainText(box);
    // The address it goes from stands whole, at either width: nothing of it is cut off.
    expect(await form.locator('.ml-addr').evaluate(e => e.scrollWidth <= e.clientWidth && e.getBoundingClientRect().right <= e.closest('form')!.getBoundingClientRect().right)).toBe(true);
    // Her signature is under the words already.
    await expect(form.getByRole('textbox', { name: 'Message' })).toContainText('Maya Okafor');
    // The caret's line says what goes there, over her signature; and Send is never a button that keeps its reason to itself.
    await expect(form.getByRole('textbox', { name: 'Message' })).toHaveClass(/\bph\b/);
    expect(await form.getByRole('textbox', { name: 'Message' }).evaluate(el => getComputedStyle(el, '::before').content)).toContain('Write your message');
    await expect(sendOf(form)).toBeEnabled();
    await fits(page);
    await shot(page, '27-mail-composer');
    // Pressed with no subject, it says so on the subject's own line, puts the caret there, and sends nothing.
    await sendOf(form).click();
    await expect(form.getByRole('alert')).toHaveText('Add a subject');
    await expect(form.getByRole('textbox', { name: 'Subject' })).toBeFocused();
    await shot(page, '27-mail-composer-missing');
    expect((await page.request.get(`/api/records/opportunity/${d.opp.id}/timeline`).then(r => r.json())).past.filter((r: { kind: string }) => r.kind === 'email')).toHaveLength(0);

    // A template drops in with its merge fields filled; the one this contact has nothing for is a chip, and nothing is sent while it stands.
    await form.getByRole('button', { name: 'Templates' }).click();
    await expect(page.getByRole('option', { name: new RegExp(name) })).toBeVisible();
    await shot(page, '27-mail-templates', false);
    await page.getByRole('option', { name: new RegExp(name) }).click();
    await expect(form.getByRole('textbox', { name: 'Subject' })).toHaveValue('The dish room proposal, Nadia');
    await expect(form.getByRole('textbox', { name: 'Message' })).toContainText('Hi Nadia,');
    await expect(form.locator('.ml-b .mf')).toHaveText('Nadia’s title');
    await shot(page, '27-mail-template');
    // Send, while a merge field stands empty, sends nothing: it goes to the field, chosen to be written over.
    await sendOf(form).click();
    expect(await page.evaluate(() => getSelection()!.toString())).toBe('Nadia’s title');
    await expect(form.getByRole('textbox', { name: 'Message' })).not.toHaveClass(/\bph\b/);
    await page.keyboard.type('the chef');
    await expect(form.locator('.ml-b .mf')).toHaveCount(0);
    await expect(form.getByRole('textbox', { name: 'Message' })).toContainText('As the chef you will want page 2');

    // A file from the computer goes on the record and onto the mail, under the limit said beside it.
    await page.locator('crm-mail input[type=file]').setInputFiles({ name: 'Dish room proposal.pdf', mimeType: 'application/pdf', buffer: Buffer.from('%PDF-1.4\n' + 'proposal '.repeat(40000)) });
    await expect(form.locator('.ml-file')).toContainText('Dish room proposal.pdf');
    // The limit is a share bar; its words come only near it.
    await expect(form.locator('.ml-lim crm-share')).toBeVisible();
    await expect(form.locator('.ml-lim')).not.toContainText('1 of 10');
    await shot(page, '27-mail-files');
    // Later is two presses away: its times stand over the foot, and are put away again with the message as it was.
    const later = form.getByRole('group', { name: 'Send later' });
    await form.getByRole('button', { name: 'Send later' }).click();
    await expect(later.getByRole('button', { name: /Tomorrow morning/ })).toBeVisible();
    await fits(page);
    // The window as it stands: a photograph of the whole page would redraw the composer, and the row with it.
    await shot(page, '27-mail-later', false);
    if (phone()) await form.getByRole('button', { name: 'Send later' }).click();
    else await page.keyboard.press('Escape');
    await expect(later).toHaveCount(0);
    await expect(form.getByRole('textbox', { name: 'Message' })).toContainText('As the chef');

    // Send, pressed twice in a hurry, sends it once.
    await sendOf(form).dblclick();
    const thread = threadOf(page, 'The dish room proposal, Nadia');
    await expect(earlier(page).locator('li.th', { hasText: 'The dish room proposal, Nadia' })).toBeVisible();
    await expect(thread.getByRole('article')).toHaveCount(1);
    await work(page, has(thread.getByRole('article'), 'sent to nobody'));
    await expect(thread.getByRole('article')).toContainText('Kept here, sent to nobody');
    // From a practice mailbox it is kept and goes to nobody, and says so: never Sent.
    await expect(thread.getByRole('article')).not.toContainText('Sent');
    await expect(thread.getByRole('article')).toContainText('Dish room proposal.pdf');
    const sent = (await page.request.get(`/api/records/opportunity/${d.opp.id}/timeline`).then(r => r.json())).past.filter((r: { kind: string }) => r.kind === 'email');
    expect(sent).toHaveLength(1);

    // The customer answers: it is on the timeline without a reload, the quoted pile left out.
    const answer = await page.request.post('/api/practice/mail', { data: { to: box, from: d.address, name: 'Nadia Brooks', subject: 'Re: The dish room proposal, Nadia',
      text: 'Thursday works. Can you bring the install dates?\n\nNadia\n\nOn Monday Maya Okafor wrote:\n> Hi Nadia,\n> The proposal for the dish room is attached.', reply_to: sent[0].id } });
    expect(answer.status()).toBe(204);
    await work(page, has(thread.getByRole('article').last(), 'Thursday works'));
    await expect(thread.getByRole('article').last()).toContainText('Thursday works. Can you bring the install dates?');
    await expect(thread).not.toContainText('On Monday Maya Okafor wrote');
    // She asked and waits: the thread has risen under Next as the thing to do, whose turn it is is said in words, and
    // the view's one filled button answers her. Nothing says "No next step" over a question that waits.
    await expect(next(page).locator('li.th', { hasText: 'The dish room proposal, Nadia' })).toBeVisible();
    await expect(thread.locator('.th-turn')).toHaveText('Your turn');
    await expect(act(page, 'Reply to Nadia')).toHaveClass(/primary/);
    await expect(page.locator('.btn.primary:visible')).toHaveCount(1);
    await expect(page.locator('crm-timeline .nonext')).toHaveCount(0);
    await frame(page, page.locator('.rtabs'));
    await expect(thread.getByRole('article').last()).toBeInViewport({ ratio: 1 });
    await shot(page, '27-mail-answer');

    // The filled button opens the reply in her thread, to her, and it stays in the thread.
    await act(page, 'Reply to Nadia').click();
    const reply = thread.getByRole('form', { name: 'Reply' });
    await expect(reply).toBeInViewport();
    await expect(reply.locator('.ml-c')).toContainText('Nadia Brooks');
    await page.keyboard.type('I will. See you Thursday at ten.');
    await fits(page);
    // While a reply is being written its Send is the one filled button on the page.
    await expect(page.locator('.btn.primary:visible')).toHaveCount(2);
    await expect(page.locator('.pth-acts .btn.primary, .actbar .btn.primary')).toHaveCount(0);
    // Its foot is one row, Cancel to Send, and the signature's phone number is never cut across two lines.
    const [cancel, send] = [await reply.getByRole('button', { name: 'Cancel' }).boundingBox(), await reply.getByRole('button', { name: /^Send/ }).first().boundingBox()];
    expect(Math.abs(cancel!.y + cancel!.height / 2 - (send!.y + send!.height / 2))).toBeLessThan(4);
    const number = await reply.locator('.ml-b').evaluate(el => {
      const walker = document.createTreeWalker(el, NodeFilter.SHOW_TEXT);
      for (let n = walker.nextNode(); n; n = walker.nextNode()) {
        const at = n.textContent!.search(/\(\d{3}\)/);
        if (at < 0) continue;
        const r = document.createRange();
        r.setStart(n, at);
        r.setEnd(n, at + 14);
        return new Set([...r.getClientRects()].map(b => Math.round(b.top))).size;
      }
      return 0;
    });
    expect(number).toBe(1);
    await shot(page, '27-mail-reply');
    await sendOf(reply).click();
    await expect(reply).toBeHidden();
    await expect(thread.locator('crm-count')).toHaveText('3');
    // Answered, it is hers no longer: the thread is back in the past, and the stage's act leads again.
    await expect(earlier(page).locator('li.th', { hasText: 'The dish room proposal, Nadia' })).toBeVisible();
    await expect(thread.locator('.th-turn')).toHaveCount(0);
    await expect(act(page, /^Reply to/)).toHaveCount(0);
    const all = (await page.request.get(`/api/records/opportunity/${d.opp.id}/timeline`).then(r => r.json())).past.filter((r: { kind: string }) => r.kind === 'email');
    expect(new Set(all.map((r: { conversation_id: number }) => r.conversation_id)).size).toBe(1);
    await fits(page);
    expect(failed).toEqual([]);
  } finally {
    await page.request.delete(`/api/templates/${template.id}`);
  }
});

test('what is being written survives a reload, and mail sent later waits where it can be taken back', async ({ page }) => {
  const d = await deal(page, 'Cedar Ridge Lodge', 'Elena', 'Marsh', { has_opted_out_of_email: true });
  await visit(page, 'opportunity', d.opp.id);
  await compose(page);
  let form = page.getByRole('form', { name: 'Email' });
  // Someone who asked for no automatic mail is shown as such, in words that say what it means for this one: what a person writes by hand still goes.
  await expect(form.locator('.ml-c')).toContainText('only mail you write');
  await form.getByRole('textbox', { name: 'Subject' }).fill('Install dates for the lodge');
  await form.getByRole('textbox', { name: 'Subject' }).press('Tab');
  await page.keyboard.type('Elena, the crew can start the week of January 12.');
  await shot(page, '27-mail-optout');
  await form.getByRole('button', { name: phone() ? 'Cc and Bcc' : 'Bcc', exact: true }).click();
  await form.getByRole('textbox', { name: 'Bcc' }).fill('tom@alderwoodkitchen.example');
  await form.getByRole('textbox', { name: 'Bcc' }).press('Enter');
  await page.reload();
  await expect(page.getByRole('heading', { level: 1 })).toBeVisible();
  await compose(page);
  form = page.getByRole('form', { name: 'Email' });
  await expect(form.getByRole('textbox', { name: 'Subject' })).toHaveValue('Install dates for the lodge');
  await expect(form.getByRole('textbox', { name: 'Message' })).toContainText('the crew can start the week of January 12');
  await expect(form.locator('.ml-c')).toHaveCount(2);

  await form.getByRole('button', { name: 'Send later' }).click();
  await form.getByRole('group', { name: 'Send later' }).getByRole('button', { name: /Tomorrow morning/ }).click();
  // Mail that goes later has not happened: it waits under Next, and Earlier does not have it.
  const waiting = page.getByRole('list', { name: 'Next', exact: true }).locator('li', { hasText: 'Install dates for the lodge' });
  await expect(waiting).toContainText('Goes tomorrow');
  await expect(earlier(page)).not.toContainText('Install dates for the lodge');
  // It says so once it is done, at both widths: on a phone the words stand over the pinned bar, never under it.
  const told = page.locator('.toast').filter({ hasText: 'Goes tomorrow' });
  await expect(told).toBeVisible();
  if (phone()) expect((await told.boundingBox())!.y + (await told.boundingBox())!.height).toBeLessThanOrEqual((await page.locator('.actbar').boundingBox())!.y);
  await fits(page);
  await shot(page, '27-mail-waiting');
  await waiting.getByRole('button', { name: 'Take back' }).click();
  await expect(waiting).toHaveCount(0);
  // Taken back, nothing written is lost: it is in the composer again as it was, to whom, its subject and its words, with no time, and the toast says so.
  form = page.getByRole('form', { name: 'Email' });
  await expect(form.getByRole('textbox', { name: 'Subject' })).toHaveValue('Install dates for the lodge');
  await expect(form.getByRole('textbox', { name: 'Message' })).toContainText('the crew can start the week of January 12');
  await expect(form.locator('.ml-c')).toHaveCount(2);
  await expect(form.locator('.ml-c').first()).toContainText('Elena Marsh');
  await expect(form.getByRole('group', { name: 'Send later' })).toHaveCount(0);
  // The composer says when it was to go, and puts it back to go then in one press; on a computer the toast says so too, with Undo.
  await expect(form.locator('.ml-was')).toContainText(/^Was to go tomorrow · 8:00 AM/);
  await expect(form.locator('.ml-was').getByRole('button')).toHaveText('Send at 8:00 AM');
  // A colleague written to is their face and name, as everyone on the record is.
  await expect(form.locator('.ml-c', { hasText: 'Tom Lindqvist' })).toBeVisible();
  const back = page.locator('.toast').filter({ hasText: /^Taken back/ });
  if (!phone()) await expect(back).toBeVisible();
  await shot(page, '27-mail-taken-back');
  if (phone()) await form.getByRole('button', { name: 'Send at 8:00 AM' }).click();
  else await back.getByRole('button', { name: 'Undo' }).click();
  await expect(waiting).toContainText('Goes tomorrow');
  await expect(form).toHaveCount(0);
  await waiting.getByRole('button', { name: 'Take back' }).click();
  await expect(waiting).toHaveCount(0);
});

test('with no mailbox connected the composer says so, and offers the one press that connects one', async ({ page, context }) => {
  await as(context, 'Ana Brandt');
  const contact = await make(page, 'contact', { first_name: 'Iris', last_name: 'Vance', email: `iris@${unique('vancecatering').toLowerCase()}.example` });
  await visit(page, 'contact', contact.id);
  await compose(page);
  const form = page.getByRole('form', { name: 'Email' });
  await expect(form).toContainText('No mailbox connected');
  await expect(sendOf(form)).toHaveCount(0);
  await expect(form.getByRole('button', { name: 'Ask an Admin' })).toHaveClass(/primary/);
  await fits(page);
  await shot(page, '27-mail-nobox-wait');
  // One press tells the Admins (the engine's own test proves their bell and mail), and the composer says it was sent.
  const now = await page.evaluate(() => new Date().toISOString().slice(0, 19) + 'Z');
  await page.route('**/api/connections/ask', r => r.fulfill({ json: { asked_at: now } }));
  await form.getByRole('button', { name: 'Ask an Admin' }).click();
  await expect(form.getByRole('status')).toContainText('Your Admins were asked');
  await expect(form.getByRole('button', { name: 'Ask an Admin' })).toHaveCount(0);
  await expect(form.getByRole('textbox', { name: 'Message' })).toBeFocused();
  await fits(page);
  await shot(page, '27-mail-nobox-asked');
  await page.keyboard.press('Escape');

  // Once the company's app is set up, the press is there: it leaves for Google and comes back to this record.
  await page.route('**/api/connections', async r => {
    const got = await r.fetch();
    await r.fulfill({ response: got, json: { ...(await got.json()), systems: ['google'] } });
  });
  await page.route('**/api/connections/google/start', r => r.fulfill({ json: { url: 'https://accounts.google.com/o/oauth2/v2/auth?client_id=demo' } }));
  await page.route('https://accounts.google.com/**', r => r.fulfill({ contentType: 'text/html', body: '<title>Sign in</title>' }));
  await compose(page);
  await expect(form.getByRole('button', { name: 'Connect my mailbox' })).toHaveClass(/primary/);
  await fits(page);
  await shot(page, '27-mail-nobox');
  await form.getByRole('button', { name: 'Connect my mailbox' }).click();
  await page.waitForURL(/accounts\.google\.com/);
  await page.goBack();
  expect(await page.evaluate(() => sessionStorage.getItem('crm.connect.back'))).toContain(`/o/contact/${contact.id}`);
});

test('a sender nobody knows at an account’s domain is made a contact where they are offered', async ({ page }) => {
  const club = await found(page, 'account', 'Lakeshore Country Club');
  const local = unique('nora').toLowerCase();
  const arrived = await page.request.post('/api/practice/mail', { data: { to: box, from: `${local}.keane@lakeshorecountryclub.example`, name: 'Nora Keane', subject: 'Delivery window', text: 'Which door should the ranges come through?' } });
  expect(arrived.status()).toBe(204);
  await work(page, async () => (await page.request.get('/api/mail/offers').then(r => r.text())).includes(`${local}.keane@`));
  await visit(page, 'account', club.id);
  const offers = page.getByRole('list', { name: 'Not contacts yet' });
  const offer = offers.locator('li', { hasText: `${local}.keane@` });
  await expect(offer).toContainText('Nora Keane');
  await fits(page);
  await shot(page, '27-mail-offer');
  await offer.getByRole('button', { name: 'Add contact' }).click();
  await expect(offer.getByRole('link', { name: 'Contact made' })).toBeVisible();
  const made = +(await offer.getByRole('link', { name: 'Contact made' }).getAttribute('href'))!.split('/').pop()!;
  mine.push(['contact', made]);
  expect((await page.request.get(`/api/records/contact/${made}`).then(r => r.json())).email).toBe(`${local}.keane@lakeshorecountryclub.example`);
});

test('a meeting is made from the free times of who is asked', async ({ page }) => {
  const d = await deal(page, 'Juniper Street Kitchen', 'Omar', 'Haddad');
  await visit(page, 'opportunity', d.opp.id);
  if (phone()) {
    await page.locator('.actbar .notef').click();
    await page.getByRole('radio', { name: 'Add an event' }).click();
  } else {
    await page.getByRole('button', { name: 'Add an event' }).click();
  }
  const form = page.getByRole('form', { name: 'Add event' });
  await form.getByRole('textbox', { name: 'Event' }).fill('Walk the dish room');
  const times = form.getByRole('radiogroup', { name: 'Free times' }).getByRole('radio');
  await expect(times.first()).toHaveAttribute('aria-checked', 'true');
  // Late in the day today has a time or two left: the furthest day offered has all of its own, whatever the hour now.
  await form.getByRole('tablist', { name: 'Day' }).getByRole('tab').last().click();
  await expect(times.first()).toHaveAttribute('aria-checked', 'true');
  await times.nth(2).click();
  await expect(times.nth(2)).toHaveAttribute('aria-checked', 'true');
  await form.getByLabel('Ask someone').selectOption({ label: 'Omar Haddad' });
  await form.getByLabel('Ask someone').selectOption({ label: 'Tom Lindqvist' });
  await expect(times.first()).toBeVisible();
  await fits(page);
  await shot(page, '27-mail-meeting');
  await form.getByRole('button', { name: /^Add event/ }).click();
  const next = page.getByRole('list', { name: 'Next', exact: true });
  await expect(next).toContainText('Walk the dish room');
  await expect(next.locator('crm-guests')).toContainText('0 of 2 coming');
  // A meeting keeps its hour at any distance, and its toast takes it back.
  await expect(next.locator('li', { hasText: 'Walk the dish room' }).locator('time').first()).toHaveText(/ · \d{1,2}:\d\d [AP]M$/);
  await expect(page.locator('.toast', { hasText: 'Booked for' }).getByRole('button', { name: 'Undo' })).toBeVisible();
  await shot(page, '27-mail-meeting-made');
  const event = (await page.request.get(`/api/records/opportunity/${d.opp.id}/timeline`).then(r => r.json())).next.find((r: { kind: string }) => r.kind === 'event');
  mine.push(['event', event.id]);
  await fits(page);
});
