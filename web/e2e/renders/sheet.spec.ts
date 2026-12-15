import { mkdirSync, readFileSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { expect, test } from './fixture-page';
import { writeSheet } from './sheet';

/**
 * The contact sheet of a pass (sheet.ts writeSheet, Q-UI-2157) on a manifest folder of two passes: no stack, no browser page,
 * milliseconds. Run once, in Chromium: the sheet is no engine's.
 */

test.beforeEach(({ browserName }) => {
  test.skip(browserName !== 'chromium', 'the sheet is the same in every engine');
});

const shot = (kind: string, screen: string) => ({
  kind,
  screen,
  tab: null,
  scheme: 'light',
  width: 1440,
  file: `${kind}/${screen}-light-1440.png`,
  url: `/ui/${screen}`,
  overflowX: 0,
  regions: [],
  findings: [],
  allowedFindings: [],
});

/** A manifest as render.spec.ts records it. */
function manifest(dir: string, pass: string, kind: string, screen: string, failures: string[]): void {
  mkdirSync(dir, { recursive: true });
  writeFileSync(join(dir, `${kind}--${screen}.json`), JSON.stringify({ pass, kind, screen, path: `/ui/${screen}`, shots: [shot(kind, screen)], failures }));
}

test('R-UI-047 the sheet of a pass counts and lists only what that pass rendered, not the manifests an earlier pass left', () => {
  const out = test.info().outputPath('renders');
  const manifests = join(out, '.manifest');
  manifest(manifests, '2026-12-15T01:48:00.000Z', 'admin', 'admin-bastions', ['console error: an earlier pass failed here']);
  manifest(manifests, '2026-12-15T04:35:00.000Z', 'plain', 'home', []);

  expect(writeSheet(manifests, out, '2026-12-15T04:35:00.000Z')).toEqual({ entries: 1, failed: 0, earlier: 1 });
  const report = JSON.parse(readFileSync(join(out, 'report.json'), 'utf8')) as { entries: { screen: string }[]; failed: number; earlier: number };
  expect(report.entries.map((e) => e.screen)).toEqual(['home']);
  expect(report.failed).toBe(0);
  expect(report.earlier).toBe(1);
  expect(readFileSync(join(out, 'failures.txt'), 'utf8')).toBe('');
  const html = readFileSync(join(out, 'index.html'), 'utf8');
  expect(html).toContain('<h2>Failures (0)</h2>');
  expect(html).not.toContain('admin-bastions');
  expect(html).toContain('the renders of 1 pair of screen and kind of user from earlier passes');
});

test('R-UI-047 a failure of the pass is counted and listed, and a pass that rendered nothing writes an empty sheet', () => {
  const out = test.info().outputPath('renders');
  const manifests = join(out, '.manifest');
  manifest(manifests, 'b', 'plain', 'home', ['GET /api/v1/projects answered 500']);

  expect(writeSheet(manifests, out, 'b')).toEqual({ entries: 1, failed: 1, earlier: 0 });
  expect(readFileSync(join(out, 'failures.txt'), 'utf8')).toBe('plain home /ui/home\n  GET /api/v1/projects answered 500\n');

  expect(writeSheet(manifests, out, 'c')).toEqual({ entries: 0, failed: 0, earlier: 1 });
  expect(readFileSync(join(out, 'failures.txt'), 'utf8')).toBe('');
  expect(writeSheet(join(out, 'none'), out, 'c')).toEqual({ entries: 0, failed: 0, earlier: 0 });
});
