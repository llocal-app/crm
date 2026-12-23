import { expect, test } from '@playwright/test';

// What llocal adds to a page a person opens there: a script of the app's own address, which asks who is signed in and draws a button in a
// sheet of its own, whose form is sent on to llocal's.
const button = `(async () => {
  const me = await (await fetch('/_llocal/me')).json(), host = document.createElement('llocal-account'), root = host.attachShadow({ mode: 'open' }), sheet = new CSSStyleSheet();
  sheet.replaceSync('form { position: fixed; inset: auto auto 8px 8px }');
  root.adoptedStyleSheets = [sheet];
  root.innerHTML = '<form method="post" action="/_llocal/logout"><button>Sign out</button></form>';
  root.querySelector('button').title = me.email;
  document.documentElement.append(host);
})()`;

test('a page keeps to itself: llocal’s button works on it, no other site frames it but for a form, and what one person opened is not the next one’s', async ({ page, baseURL }) => {
  const kept: string[] = [], elsewhere = baseURL!.replace('127.0.0.1', 'localhost');
  page.on('console', m => m.text().includes('Content Security Policy') && kept.push(m.text()));
  await page.route(url => url.origin === baseURL && url.pathname === '/reports', async route => {
    const response = await route.fetch();
    await route.fulfill({ response, body: (await response.text()) + '<script src="/_llocal/account.js" defer></script>' });
  });
  await page.route('**/_llocal/account.js', route => route.fulfill({ contentType: 'text/javascript', body: button }));
  await page.route('**/_llocal/logout', route => route.fulfill({ status: 303, headers: { location: `${elsewhere}/_llocal/me` } }));
  await page.goto('/_llocal/switch?to=0');
  await page.goto('/reports');
  await expect(page.getByRole('heading', { level: 1 })).toBeVisible();
  const out = page.getByRole('button', { name: 'Sign out' });
  await expect(out).toHaveAttribute('title', /@/);
  expect(kept).toEqual([]);
  await out.click();
  await expect(page).toHaveURL(`${elsewhere}/_llocal/me`);

  await page.context().grantPermissions(['local-network-access']);
  await page.route(`${elsewhere}/frames`, route => route.fulfill({ contentType: 'text/html', body: `<iframe src="${baseURL}/"></iframe>` }));
  await page.goto(`${elsewhere}/frames`);
  await expect.poll(() => kept.join()).toContain('frame-ancestors');
  // A form is made for a customer's own site.
  await page.route(`${elsewhere}/contact`, route => route.fulfill({ contentType: 'text/html', body: `<iframe src="${baseURL}/forms/contact-support"></iframe>` }));
  await page.goto(`${elsewhere}/contact`);
  await expect(page.frameLocator('iframe').locator('[name=supplied_email]')).toBeVisible();

  const { records: [first] } = await (await page.request.get('/api/records/account?fields=name&limit=1')).json(), name = first.name as string;
  await page.goto(`/o/account/${first.id}`);
  await expect(page.getByRole('heading', { name, exact: true }).first()).toBeVisible();
  const lately = async () => {
    await page.goto('/');
    await expect(page.getByRole('heading', { level: 1 })).toBeVisible();
    return page.evaluate(() => JSON.stringify(Object.entries(localStorage).filter(([at]) => at.includes('.recent'))));
  };
  expect(await lately()).toContain(name);
  await expect(page.getByRole('link', { name }).first()).toBeVisible();
  // A reply begun is there for who began it alone, and how the last person had things goes with them.
  const reply = page.getByRole('textbox', { name: 'Reply', exact: true }), as = (who: number) => page.goto(`/_llocal/switch?to=${who}`);
  await as(3);
  const mine = encodeURIComponent(JSON.stringify([{ field: 'is_closed', op: '=', value: false }]));
  const { records: [open] } = await (await page.request.get(`/api/records/case?scope=mine&limit=1&fields=number&filter=${mine}`)).json();
  await as(0);
  await page.goto(`/o/case/${open.id}`);
  await reply.fill('Only Maya wrote this');
  await page.evaluate(() => localStorage.setItem('crm.view.account', '999'));
  await as(3);
  await page.goto(`/o/case/${open.id}`);
  await expect(reply).toBeVisible();
  await expect(reply).toHaveValue('');
  expect(await page.evaluate(() => localStorage.getItem('crm.view.account'))).toBeNull();
  await page.keyboard.press('Control+k');
  await expect(page.getByRole('listbox')).toBeVisible();
  await expect(page.getByRole('listbox')).not.toContainText(name);
  await as(0);
  await page.goto(`/o/case/${open.id}`);
  await expect(reply).toHaveValue('Only Maya wrote this');

  await page.goto('/connections?refused=Your+key+was+stolen');
  await expect(page.getByRole('alert').first()).toContainText('didn’t work');
  await expect(page.locator('body')).not.toContainText('stolen');
});
