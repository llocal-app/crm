import { expect, test } from '@playwright/test';
import { phone, shot, unique } from './kit';

// What a company's customers see, signed out: the help center, their request behind the link
// they were mailed, its rating, and the case form. Each state has its own page. The records a
// test makes are its own and deleted after; the demo's articles are only read.

const strip = (link: string) => link.replace(/^https?:\/\/[^/]+/, '');

test('the help center: categories, an article, search, and nothing found', async ({ page }) => {
  await page.goto('/help');
  await expect(page.getByRole('heading', { name: 'How can we help?' })).toBeVisible();
  await expect(page.getByRole('link', { name: 'Ovens & ranges' })).toBeVisible();
  await expect(page.getByText('Change the card we bill')).toHaveCount(0);
  await expect(page.getByText('Escalating to Tier 2')).toHaveCount(0);

  await page.getByRole('link', { name: 'Ovens & ranges' }).click();
  await expect(page.getByRole('heading', { name: 'Ovens & ranges' })).toBeVisible();

  await page.getByRole('link', { name: /Clear an E-34 error/ }).click();
  await expect(page.getByRole('heading', { name: 'Clear an E-34 error on a combi oven' })).toBeVisible();
  await expect(page.getByRole('heading', { name: 'Was this helpful?' })).toBeVisible();
  // When it changed is a date, never a time alone.
  await expect(page.locator('article .meta')).toHaveText(/^Updated [A-Z][a-z]{2} \d{1,2}(, \d{4})?$/);
  await shot(page, '18-help-article');

  await page.goto('/help');
  await page.getByRole('searchbox', { name: 'Search help' }).fill('ice machine');
  await page.keyboard.press('Enter');
  await expect(page.getByText(/1 result for “ice machine”/)).toBeVisible();
  await shot(page, '18-help-search');

  await page.getByRole('searchbox', { name: 'Search help' }).fill('espresso grinder');
  await page.keyboard.press('Enter');
  await expect(page.getByRole('heading', { name: 'Nothing found for “espresso grinder”' })).toBeVisible();
  await shot(page, '18-help-search-empty');

  await page.goto('/help/articles/escalating-to-tier-2');
  await expect(page.getByRole('heading', { name: "This page isn't here" })).toBeVisible();
  await shot(page, '18-help-notfound');
});

test('was this helpful, on an article of the test’s own', async ({ page }) => {
  const title = unique('Descale a steamer');
  // An article a reader could use, in the help center's own list like any other.
  const body = '<p>Scale from hard water coats the steam generator and the probe that reads its level, so the steamer heats slowly and stops with a low-water light.</p><ol><li>Switch the steamer off and let it cool for 30 minutes.</li><li>Pour the descaler into the generator through the fill cap, up to the line.</li><li>Run the descaling cycle, then two rinse cycles with clean water.</li></ol><p>Monthly is enough for most kitchens; weekly where the water is hard.</p>';
  const article = await page.request.post('/api/records/article', { data: { values: { title, category: 'Ovens & ranges', visibility: 'public', body } } }).then(r => r.json());
  await page.request.post(`/api/articles/${article.id}/publish`);
  await page.goto('/help');
  // The home and the category are photographed while the article stands in both, so they and the article's page tell one story.
  const ovens = page.locator('.card').filter({ has: page.getByRole('link', { name: 'Ovens & ranges' }) });
  await expect(ovens.getByRole('link', { name: new RegExp(title) })).toBeVisible();
  const counted = Number((await ovens.locator('.count').textContent())!.match(/\d+/)![0]);
  await shot(page, '18-help');
  await page.getByRole('link', { name: 'Ovens & ranges' }).click();
  await expect(page.getByRole('link', { name: new RegExp(title) })).toBeVisible();
  await expect(page.locator('main .list > li')).toHaveCount(counted);
  await shot(page, '18-help-category');
  expect((await page.request.get(`/help/articles/${article.slug}`).then(r => r.text())).replace(/<[^>]+>/g, ' ')).toContain('two rinse cycles');
  await page.goto(`/help/articles/${article.slug}`);
  await page.getByRole('button', { name: 'Yes' }).click();
  await expect(page.getByText('Thanks for telling us.')).toBeVisible();
  await expect(page.getByRole('link', { name: 'Back to Ovens & ranges' })).toBeVisible();
  await shot(page, '18-help-helpful', false);
  const after = await page.request.get(`/api/records/article/${article.id}`).then(r => r.json());
  expect(after.helpful).toBe(1);
  await page.request.delete(`/api/records/article/${article.id}`);
});

test('a customer reads their request and replies, and it is solved and rated once; replying to a solved request reopens it', async ({ page, browser }) => {
  // One of the demo's customers writes in through the form, from the address the desk knows him by: his own words start the
  // page he is sent, and the case is his, at his account, like the one he has open already.
  const subject = 'Holding cabinet will not hold heat';
  const sent = await page.request.post('/forms/contact-support', { form: { supplied_name: 'Abel Ortiz', supplied_email: 'abel.ortiz@harvesttablecatering.example', subject, description: 'The holding cabinet on the truck drops to 120°F within an hour of loading.' } });
  expect(sent.ok()).toBe(true);
  const filter = encodeURIComponent(JSON.stringify([{ field: 'subject', op: '=', value: subject }]));
  const made = (await page.request.get(`/api/records/case?filter=${filter}&fields=id,contact_id,account_id,number`).then(r => r.json())).records[0];
  const id = made.id;
  expect([made['contact_id.name'], made['account_id.name']]).toEqual(['Abel Ortiz', 'Harvest Table Catering']);
  await page.request.post(`/api/cases/${id}/reply`, { data: { body: 'Hi Abel, is the door gasket whole, and does the fan run?', status: 'pending' } });
  await page.request.post(`/api/cases/${id}/note`, { data: { body: 'Probably the thermostat: it held fine in spring.' } });
  const links = await page.request.get(`/api/cases/${id}/customer-links`).then(r => r.json());
  const admin = (await browser.newContext({ baseURL: test.info().project.use.baseURL })).request;
  await page.context().clearCookies();
  await page.goto(strip(links.request));
  await expect(page.getByRole('heading', { name: subject })).toBeVisible();
  await expect(page.locator('.pill')).toHaveText('Waiting for your reply');
  // Its number as people say it, their own message as well as ours, and never a note.
  await expect(page.locator(".head .meta")).toHaveText(new RegExp(`^#${Number(made.number)} · Updated `));
  await expect(page.locator('.msg.mine')).toContainText('drops to 120°F within an hour of loading');
  await expect(page.locator('.msg.ours')).toContainText('is the door gasket whole');
  await expect(page.getByText('thermostat')).toHaveCount(0);
  await expect(page.locator('.btn.fill')).toHaveCount(1);
  // Their own words have an edge; the box has no grip; the status sits on the line it heads.
  expect(await page.locator('.msg.mine .say').first().evaluate(e => getComputedStyle(e).boxShadow)).not.toBe('none');
  expect(await page.getByRole('textbox', { name: 'Your reply' }).evaluate(e => getComputedStyle(e).resize)).toBe('none');
  const [pill, meta] = await Promise.all([page.locator('.head .pill'), page.locator('.head .meta')].map(l => l.boundingBox()));
  expect(Math.abs(pill!.y + pill!.height / 2 - (meta!.y + meta!.height / 2))).toBeLessThan(2);
  await shot(page, '18-request');

  await page.getByRole('textbox', { name: 'Your reply' }).fill('The gasket is whole and the fan runs.');
  await page.getByRole('button', { name: 'Send' }).click();
  await expect(page.locator('.msg.mine').last()).toContainText('The gasket is whole and the fan runs.');
  // The desk has the same case under the same number, with what he wrote, and it is on his page that it is answered.
  const desk = (await admin.get(`/api/cases/${id}/conversation`).then(r => r.json())).items;
  expect(desk.at(-1).body).toBe('The gasket is whole and the fan runs.');
  expect(desk.filter((i: any) => i.kind === 'reply').map((i: any) => i.mail)).toEqual(['none']);
  // What they wrote is the bubble that appeared; the page now says the company acts next.
  await expect(page.locator('.pill')).toHaveText("We're on it");
  await shot(page, '18-request-replied');

  // Solved: it asks how we did, and the reply box folds to one line that says what replying does.
  await admin.post(`/api/cases/${id}/solve`, { data: { body: 'A new thermostat is on its way; fit it as the card shows.' } });
  await page.goto(strip(links.request));
  await expect(page.getByRole('heading', { name: 'How did we do?' })).toBeVisible();
  await expect(page.getByRole('textbox', { name: 'Your reply' })).toBeHidden();
  await expect(page.getByText('Reply to reopen')).toBeVisible();
  await expect(page.locator('.btn.fill:visible')).toHaveCount(0);
  await shot(page, '18-request-solved');

  await page.getByRole('link', { name: 'Good' }).click();
  await expect(page.getByRole('radio', { name: 'Good' })).toBeChecked();
  await shot(page, '18-rate');
  await page.getByRole('textbox', { name: 'Anything to add?' }).fill('Quick, and the card was clear.');
  await page.getByRole('button', { name: 'Send' }).click();
  await expect(page.getByRole('heading', { name: 'Thanks for telling us' })).toBeVisible();
  await expect(page.getByText(`#${Number(made.number)} ·`)).toBeVisible();
  await expect(page.getByRole('link', { name: 'Back to your request' })).toBeVisible();
  await shot(page, '18-rate-sent', false);
  await page.goto(page.url().replace('?sent=1', ''));
  await expect(page.getByRole('heading', { name: 'You rated this Good' })).toBeVisible();
  await shot(page, '18-rate-done', false);
  expect((await admin.get(`/api/records/case/${id}`).then(r => r.json())).satisfaction).toBe('Good');

  // Replying to what was solved opens it again.
  await page.goto(strip(links.request));
  await page.getByText('Reply to reopen').click();
  await expect(page.locator('.btn.fill:visible')).toHaveCount(1);
  await shot(page, '18-request-reopen');
  await page.getByRole('textbox', { name: 'Your reply' }).fill('The new thermostat reads 20 degrees low.');
  await page.getByRole('button', { name: 'Send and reopen' }).click();
  await expect(page.locator('.msg.mine').last()).toContainText('reads 20 degrees low');
  await expect(page.locator('.pill')).toHaveText("We're on it");
  expect((await admin.get(`/api/records/case/${id}`).then(r => r.json()))['stage_id.name']).toBe('Open');

  // Closed only once it is answered: the last word on the page is ours.
  await admin.post(`/api/cases/${id}/solve`, { data: { body: 'Thanks Abel. Our technician recalibrated the thermostat this morning, and the cabinet now holds 165°F.' } });
  await admin.post(`/api/cases/${id}/submit`, { data: { status: 'closed' } });
  await page.goto(strip(links.request));
  await expect(page.getByRole('heading', { name: 'This request is closed' })).toBeVisible();
  await expect(page.locator('.msg').last()).toHaveClass(/ours/);
  await expect(page.locator('.msg').last()).toContainText('now holds 165°F');
  // A phone is photographed as it is seen: at the end of the page, where the request says it is closed.
  if (phone()) await page.getByRole('heading', { name: 'This request is closed' }).evaluate(e => e.scrollIntoView({ block: 'end' }));
  await shot(page, '18-request-closed');
  await admin.delete(`/api/records/case/${id}`);
});

test('a link that is no good, and one that has expired', async ({ page }) => {
  const before = new Date(Date.now() - 40 * 86400_000).toISOString().slice(0, 19) + 'Z';
  const filter = encodeURIComponent(JSON.stringify([{ field: 'closed_at', op: '<', value: before }]));
  const old = await page.request.get(`/api/records/case?filter=${filter}&fields=id&limit=1`).then(r => r.json());
  const links = await page.request.get(`/api/cases/${old.records[0].id}/customer-links`).then(r => r.json());
  await page.goto(strip(links.request));
  await expect(page.getByRole('heading', { name: 'This link has expired' })).toBeVisible();
  await shot(page, '18-request-expired', false);
  await page.goto(strip(links.request).replace(/-[0-9a-f]{4}/, '-0000'));
  await expect(page.getByRole('heading', { name: "This page isn't here" })).toBeVisible();
  await shot(page, '18-request-notfound', false);
});

test('the case form offers articles as the subject is typed, then gives the customer their request page, since no mailbox would answer by mail', async ({ page }) => {
  await page.goto('/help');
  await page.getByRole('link', { name: 'Contact us' }).click();
  await expect(page.getByRole('heading', { name: 'Contact support' })).toBeVisible();
  await page.getByRole('textbox', { name: 'Your name *' }).fill('Iris Ivers');
  await page.getByRole('textbox', { name: 'Your email *' }).fill('iris@sagehillgrill.example');
  // A form, not a browser's defaults: its own chooser and box, a place for a photo, and how the answer comes.
  expect(await page.getByRole('combobox', { name: 'What is it about?' }).evaluate(s => getComputedStyle(s).appearance)).toBe('none');
  expect(await page.getByRole('textbox', { name: 'What happened?' }).evaluate(s => getComputedStyle(s).resize)).toBe('none');
  await expect(page.locator('.sendrow .meta')).toHaveText("We'll answer on your request's page.");
  await shot(page, '18-form-case');
  // Not one of the demo's own subjects: the one case it finds is the one sent here.
  const subject = unique('Fryer pilot will not stay lit');
  await page.getByRole('textbox', { name: 'In a few words *' }).pressSequentially('fryer pilot');
  await expect(page.getByRole('link', { name: /Light a fryer's pilot/ })).toBeVisible();
  await shot(page, '18-form-case-suggest');
  await page.getByRole('combobox', { name: 'What is it about?' }).selectOption('Problem');
  await page.getByRole('textbox', { name: 'In a few words *' }).fill(subject);
  await page.getByRole('textbox', { name: 'What happened?' }).fill('It lights, then goes out a minute later.');
  await page.getByLabel('A photo or a file, if it helps').setInputFiles({ name: 'pilot.png', mimeType: 'image/png', buffer: Buffer.from('89504e470d0a1a0a0000000d4948445200000001000000010806000000', 'hex') });
  await expect(page.locator('#picked')).toHaveText('pilot.png');
  await page.getByRole('button', { name: 'Send' }).click();
  await expect(page.getByRole('heading', { name: 'Thanks, we have it.' })).toBeVisible();
  // No mailbox would mail them, so nothing promises mail: their page is given there and then, with words to keep it.
  await expect(page.locator('main')).not.toContainText(/write back|by mail/);
  await expect(page.getByText(/keep the link/)).toBeVisible();
  await expect(page.getByRole('link', { name: 'Open your request' })).toHaveAttribute('href', /^\/help\/requests\//);
  await shot(page, '18-form-case-sent', false);
  await page.getByRole('link', { name: 'Open your request' }).click();
  await expect(page.getByRole('heading', { name: subject })).toBeVisible();
  await expect(page.locator('.msg.mine')).toContainText('goes out a minute later');
  const filter = encodeURIComponent(JSON.stringify([{ field: 'subject', op: '=', value: subject }]));
  const made = await page.request.get(`/api/records/case?filter=${filter}&fields=id,contact_id,origin`).then(r => r.json());
  expect(made.records).toHaveLength(1);
  expect(made.records[0].origin).toBe('Web');
  // The photo is on what they wrote.
  const first = (await page.request.get(`/api/cases/${made.records[0].id}/conversation`).then(r => r.json())).items[0];
  expect(first.files.map((f: any) => f.name)).toEqual(['pilot.png']);
  await page.request.delete(`/api/records/case/${made.records[0].id}`);
  await page.request.delete(`/api/records/contact/${made.records[0].contact_id}`);
});
