import { defineConfig } from '@playwright/test';
import base from './playwright.config';

/**
 * The browser journeys of one format (formats/<format>/, Q-ARCH-1095): they run in that format's e2e leg, started file by file by a Go
 * test of the format's set (`runFormatJourney` in test/e2e/format_journeys_test.go), which passes what a journey needs of its set in
 * QUADER_E2E_* (the Ansible documentation's collections, for example), so they are not part of the journeys of `playwright.config.ts`,
 * which `access-long` runs for what is the same for every format. They sign in as the journeys of the base config do, so its global
 * setup stays.
 */
export default defineConfig({
  ...base,
  testDir: './formats',
});
