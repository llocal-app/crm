import { defineConfig } from '@playwright/test';

// The screens, driven at a computer's width and a phone's against the demo company
// (seed_test.go) and its people with their roles (e2e/people.json). With CRM_URL set, the
// tests use a CRM that is already running (or several, with commas: each a worker's own, the specs
// shared out among them, as scripts/gate.sh runs them); without it they seed a fresh folder and run one
// under llocal-dev (Go and Node 24 on the PATH), which also builds it. CRM_EMPTY is a CRM with
// nothing in it and one person, and CRM_LINKED one linked to two apps that linked.spec.ts stands in for. With SHOTS set to a folder, each state is photographed into it (shots.sh). CRM_PORT moves the CRM it runs off 8046. A test is
// a computer's unless its tag says otherwise: @both widths, or @phone's alone.
const data = `${process.env['TMPDIR'] ?? '/tmp'}/crm-e2e-${process.pid}`;
const port = process.env['CRM_PORT'] ?? '8046';
const urls = (process.env['CRM_URL'] ?? `http://127.0.0.1:${port}`).split(',');
const shots = !!process.env['SHOTS'];
const url = urls[Number(process.env['TEST_PARALLEL_INDEX'] ?? 0)];

export default defineConfig({
  testDir: 'e2e',
  workers: urls.length,
  timeout: 90_000,
  expect: { timeout: 15_000 },
  retries: shots ? 0 : 1,
  reporter: 'line',
  use: { baseURL: url, deviceScaleFactor: shots ? 2 : 1 },
  projects: [
    { name: 'd1280', grepInvert: /@phone/, use: { viewport: { width: 1280, height: 900 } } },
    { name: 'p390', grep: /@phone|@both/, use: { viewport: { width: 390, height: 844 }, hasTouch: true, isMobile: true } },
  ],
  webServer: process.env['CRM_URL']
    ? undefined
    : {
        // The seeded folder goes when the CRM stops, however the run ended.
        command: `trap 'rm -rf ${data}' EXIT; trap exit TERM INT; cd .. && CRM_SEED=${data} go test -run TestSeed -count=1 ./app && CRM_SEAL_KEY='demo-only-seal-key-never-for-real-data-5f3a9c' go run llocal.app/kit/cmd/llocal-dev -addr 127.0.0.1:${port} -data ${data} -people web/e2e/people.json`,
        url: `${url}/api/catalog`,
        timeout: 240_000,
        // llocal-dev stops the app it started when it is asked to stop; killed outright it cannot.
        gracefulShutdown: { signal: 'SIGTERM', timeout: 10_000 },
      },
});
