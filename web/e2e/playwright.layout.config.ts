import { defineConfig, devices } from '@playwright/test';
import { CHROMIUM_TEXT } from './renders/paths';

/**
 * `make ui-layout-test` (docs/developer/web-ui.md#renders-of-every-screen): the layout checks of the renders (renders/layout.ts)
 * and the request tracking of their `settle` (renders/requests.ts) on fixture pages of their own, in Chromium, Firefox and WebKit (Q-UI-1045), with the app's fonts and its global stylesheet. No
 * stack, no seed: it runs in seconds, and `make ui-renders` runs it before the screens, so a check is proven before it judges them.
 * The screens' renders stay in Chromium (the pipeline's longest job); the fixtures hold in the other two engines that the checks
 * measure what they name, by what an engine lays out and not by its name: no fixture is marked for one engine. Each worker keeps one
 * browser and one page for the cases of all its files, and each case writes a new document into it (renders/fixture-page.ts): a
 * page of its own cost a case up to 0.7 s in Firefox. Two workers: the runner's pod requests one CPU.
 */
export default defineConfig({
  testDir: './renders',
  // The checks' fixtures (the check `tall-page` in a file of its own), the calls the render run's `settle` waits for
  // (requests.spec.ts), the rule of which screens a push renders (selection.spec.ts), the masks of a docs shot's fingerprint
  // (docs-shots-mask.spec.ts), the contact sheet of a pass (sheet.spec.ts), what a refused seed says (older-seed.spec.ts), the writes a
  // screen may not let reach the server (writes.spec.ts), a region in the middle of its motion (folds.spec.ts) and what a failed journey of
  // the journeys' own configuration leaves (journey-artifacts.spec.ts).
  testMatch: ['layout-checks.spec.ts', 'tall-page.spec.ts', 'requests.spec.ts', 'selection.spec.ts', 'docs-shots-mask.spec.ts', 'sheet.spec.ts', 'writes.spec.ts', 'presses.spec.ts', 'folds.spec.ts', 'older-seed.spec.ts', 'journey-artifacts.spec.ts'],
  outputDir: '../../.out/ui-layout-test',
  workers: 2,
  fullyParallel: true,
  retries: 0,
  forbidOnly: true,
  timeout: 60_000,
  // The JUnit report is the coverage generator's evidence of the requirements the fixtures' names carry (R-UI-170, R-UI-176).
  reporter: [['list'], ['junit', { outputFile: '../../.out/test-ui-layout.xml' }]],
  use: { trace: 'off', screenshot: 'off' },
  projects: [
    { name: 'chromium', use: { ...devices['Desktop Chrome'], launchOptions: { args: [...CHROMIUM_TEXT] } } },
    { name: 'firefox', use: { ...devices['Desktop Firefox'] } },
    { name: 'webkit', use: { ...devices['Desktop Safari'] } },
  ],
});
