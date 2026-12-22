import { expect, test } from '@playwright/test';
import { phone, shot } from './kit';

// What a company's customers see, signed out: the help center, their request behind the link
// they were mailed, its rating, and the case form. Each state has its own page. The records a
// test makes are its own and deleted after; the demo's articles are only read.

const strip = (link: string) => link.replace(/^https?:\/\/[^/]+/, '');

test('a customer reads their request and replies, and it is solved and rated once; replying to a solved request reopens it', { tag: '@both' }, async ({ page, browser }) => {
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
