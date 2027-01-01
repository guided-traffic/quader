import { join } from 'node:path';
import { defineConfig } from '@playwright/test';
import base from './playwright.config';

/**
 * The fixture journeys of artifacts/ for renders/journey-artifacts.spec.ts, which starts this configuration as a run of its own, reads
 * what the run left in QUADER_ARTIFACTS_DIR and expects most of its journeys to fail. All but the folders and a short wait is the
 * journeys' configuration, so that what holds here holds for them.
 */
const out = process.env['QUADER_ARTIFACTS_DIR'];
if (!out) throw new Error('QUADER_ARTIFACTS_DIR is not set: the run is started by renders/journey-artifacts.spec.ts');

export default defineConfig({
  ...base,
  testDir: './artifacts',
  globalSetup: undefined,
  outputDir: join(out, 'results'),
  reporter: (base.reporter as readonly (readonly [string, object?])[]).map(([name, options]) => (name === 'html' ? [name, { ...options, outputFolder: join(out, 'report') }] : [name, options])),
  expect: { timeout: 500 },
});
