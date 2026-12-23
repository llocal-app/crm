import { expect, test } from '@playwright/test';
import { shot as photo } from './kit';
import type { Page } from '@playwright/test';

const local = /http:\/\/(?:localhost|127\.0\.0\.1):\d+/g;
const shown = (text: string) => text.replace(local, 'https://crm.alderwood.example').replace(/localhost|127\.0\.0\.1/g, 'crm.alderwood.example');
// A computer's whole page is taken from its top, so the pinned bar stands where it belongs.
async function shot(page: Page, name: string) {
  await page.evaluate(() => scrollTo(0, 0));
  await photo(page, name);
}
test.beforeEach(async ({ context }) => {
  await context.grantPermissions(['clipboard-read', 'clipboard-write']).catch(() => undefined);
});

// Slack, Zoom and Teams in Connections: each a card like mail's, whose path shows what to make
// at the company's own app and takes back what it gave; Test asks the app who it is there; a
// token that isn't one, and a Teams address that isn't a workflow's, refused with the sentence
// that says what to paste.
test('Connections, as an Admin sets up Slack, Zoom and Teams', async ({ page }) => {
  await page.route('**/api/connections', async r => {
    const got = await r.fetch();
    await r.fulfill({ response: got, body: shown(await got.text()) });
  });
  await page.goto('/setup/connections');
  const cards = { slack: page.getByRole('region', { name: 'Slack', exact: true }), zoom: page.getByRole('region', { name: 'Zoom', exact: true }), teams: page.getByRole('region', { name: 'Microsoft Teams', exact: true }) };
  for (const c of Object.values(cards)) await expect(c).toContainText('Not set up');
  await expect(page.locator('.btn.primary:visible')).toHaveCount(1);
  expect(await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)).toBeLessThanOrEqual(0);

  // Slack: the manifest to copy, then the two secrets, masked, then Test.
  await cards.slack.getByRole('button', { name: 'Set up' }).click();
  const slack = page.getByRole('region', { name: 'Set up Slack' });
  // Where to press there, with the page one press away; nothing said to an Admin that is only an engineer's.
  await expect(slack).not.toContainText('three seconds');
  await expect(slack.getByRole('link', { name: 'Open Slack' })).toHaveAttribute('target', '_blank');
  // The test's own result is said after the test, not before it.
  await expect(slack).not.toContainText('check fails');
  await expect(slack.getByRole('button', { name: 'Copy manifest' })).toBeVisible();
  await expect(slack.getByRole('textbox', { name: 'Bot User OAuth Token' })).toHaveAttribute('type', 'password');
  await expect(page.locator('.btn.primary:visible')).toHaveCount(1);
  expect(await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)).toBeLessThanOrEqual(0);
  await shot(page, '31-connections-slack-guide');
  await slack.getByRole('textbox', { name: 'Bot User OAuth Token' }).fill('not-a-token');
  await slack.getByRole('textbox', { name: 'Bot User OAuth Token' }).blur();
  await expect(slack.getByRole('textbox', { name: 'Bot User OAuth Token' })).toHaveValue(/^•+$/);
  await slack.getByRole('textbox', { name: 'Signing Secret' }).fill('short');
  await slack.getByRole('button', { name: 'Save' }).click();
  // Each refusal stands at its field, and the step that needs the Admin stays the one marked theirs.
  await expect(slack.getByRole('textbox', { name: 'Bot User OAuth Token' })).toHaveAttribute('aria-invalid', 'true');
  await expect(slack.getByRole('textbox', { name: 'Signing Secret' })).toHaveAttribute('aria-invalid', 'true');
  await expect(slack.locator('.cx-steps > li.now .field-error').first()).toContainText('xoxb-');
  await expect(slack.locator('.cx-steps > li.now h3')).toHaveText('Paste back its two secrets');
  await shot(page, '31-connections-slack-refused');

  // Zoom: what to build there, its three values (the secret masked), and that who came needs Pro.
  await cards.zoom.getByRole('button', { name: 'Set up' }).click();
  const zoom = page.getByRole('region', { name: 'Set up Zoom' });
  await expect(zoom).toContainText('Zoom Pro');
  await expect(zoom.getByRole('textbox', { name: 'Client Secret' })).toHaveAttribute('type', 'password');
  // Permissions as what they let the CRM do, each beside Zoom's own name for it, which its Add Scopes searches by.
  await expect(zoom.getByLabel('Permissions')).toContainText('Make meetings');
  await expect(zoom.getByLabel('Permissions')).toContainText('meeting:write:meeting:admin');
  // Zoom activates the app only with its Information page filled in: the guide names it.
  await expect(zoom).toContainText('On Information');
  await expect(zoom.getByRole('link', { name: 'Open Zoom Marketplace' })).toHaveAttribute('href', /^https:\/\/marketplace\.zoom\.us\//);
  await shot(page, '31-connections-zoom-guide');

  // Teams: a channel's workflow address pasted with its name, Teams one press away as every provider is.
  await cards.teams.getByRole('button', { name: 'Set up' }).click();
  const teams = page.getByRole('region', { name: 'Set up Microsoft Teams' });
  await expect(teams).not.toContainText('come later');
  await expect(teams.getByRole('link', { name: 'Open Teams' })).toHaveAttribute('target', '_blank');
  await expect(teams.getByRole('textbox', { name: 'Webhook link from the channel’s workflow' })).toHaveAttribute('type', 'password');
  await teams.getByRole('textbox', { name: 'Channel name' }).fill('Wins');
  await teams.getByRole('textbox', { name: 'Webhook link from the channel’s workflow' }).fill('https://prod-12.westus.logic.azure.com/workflows/1');
  await teams.getByRole('button', { name: 'Add', exact: true }).click();
  await expect(teams.getByRole('alert')).toContainText('Send webhook alerts to a channel');
  await expect(teams.getByRole('alert')).not.toContainText('powerplatform');
  await expect(teams.getByRole('textbox', { name: 'Webhook link from the channel’s workflow' })).toHaveAttribute('aria-invalid', 'true');
  await expect(teams.locator('.cx-steps > li.now h3')).toHaveText('Paste its link here');
  await shot(page, '31-connections-teams-refused');

  // The manifest is copied whole, its addresses the CRM's own.
  await cards.slack.getByRole('button', { name: 'Set up' }).click();
  await expect(slack.getByRole('alert')).toHaveCount(0);
  await slack.getByRole('button', { name: 'Copy manifest' }).click();
  expect(JSON.parse(await page.evaluate(() => navigator.clipboard.readText())).settings.event_subscriptions.request_url).toMatch(/\/slack$/);
});
