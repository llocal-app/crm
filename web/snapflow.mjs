import { chromium } from '@playwright/test';
const base = process.env.URL ?? 'http://127.0.0.1:8360', out = '/home/user/lanes/shots/flows';
const b = await chromium.launch();
const post = (p, path, data) => p.request.post(base + path, { data }).then(async r => (r.status() === 204 ? null : r.json()));
const spec = {
  name: 'Won deal, everyone told', object: 'account', trigger: 'changed', trigger_detail: { fields: ['owner_id', 'industry'] }, criteria: '', match: [{ field: 'opportunity:account_id', op: 'some', value: [{ field: 'amount', op: '>', value: 1000000 }] }], alone: true, roles: ['sales'],
  steps: [
    { do: 'if', ways: [{ if: 'ISPICKVAL(industry, "Energy")', steps: [{ do: 'comment', message: 'Look at {{Name}}, {{person.name}} changed {{change.field}}' }] },
      { match: [{ field: '@person', op: 'has_role', value: 'manager' }], steps: [{ do: 'assign', round: 1, how: 'fewest' }] }, { steps: [{ do: 'log', message: 'Left as it was' }] }] },
    { do: 'each', over: 'contact:account_id', where: [{ field: 'email', op: 'not_blank' }], steps: [{ do: 'set', values: { description: '{{account.Name}} is with {{person.name}}' } }, { do: 'watch', owner: true }] },
    { do: 'find', object: 'opportunity', where: [{ field: 'is_closed', op: '=', value: false }], sort: '-amount' },
    { do: 'tell', owner: true, message: '{{found.size}} deals are open' },
  ],
};
for (const [w, h, name] of [[1280, 900, 'd1280'], [390, 844, 'p390']]) {
  const c = await b.newContext({ viewport: { width: w, height: h }, deviceScaleFactor: 1.5, isMobile: w < 640, hasTouch: w < 640 });
  const p = await c.newPage();
  p.on('pageerror', e => console.log(name, 'ERR', e.message)); p.on('console', m => m.type() === 'error' && console.log(name, 'CON', m.text().slice(0, 300)));
  const f = await post(p, '/api/setup/flows', { ...spec, name: spec.name + ' ' + name });
  if (!f.id) { console.log(JSON.stringify(f)); process.exit(1); }
  await post(p, `/api/setup/flows/${f.id}/switch`, { on: true });
  const a = (await (await p.request.get(base + '/api/records/account?limit=3&fields=name')).json()).records;
  for (const x of a) await post(p, `/api/setup/flows/${f.id}/run`, { record_ids: [x.id] });
  await post(p, '/api/setup/work/run', {});
  const shot = async (n, full = false) => { await p.waitForTimeout(400); await p.screenshot({ path: `${out}/${n}.${name}.png`, fullPage: full }); };
  await p.goto(`${base}/setup/flows/${f.id}`);
  await p.locator('.fw-step').first().waitFor();
  await shot('tree', true);
  await p.locator('.fw-open').nth(0).click(); await shot('if');
  await p.locator('.fw-open').nth(4).click(); await shot('each');
  await p.locator('.fw-step .fw-line').first().click(); await shot('when');
  await p.locator('.fw-as').click(); await shot('acts');
  await p.getByRole('button', { name: 'Add a step' }).click(); await shot('add');
  await p.keyboard.press('Escape');
  await p.goto(`${base}/setup/flows/${f.id}?tab=runs`); await p.locator('.rn > li').first().waitFor(); await p.locator('.rn-h').first().click(); await shot('log', true);
  await p.goto(`${base}/setup/flows/log`); await p.locator('.rn > li').first().waitFor(); await shot('log-all');
  await p.request.delete(`${base}/api/setup/flows/${f.id}`);
  await c.close();
}
await b.close();
