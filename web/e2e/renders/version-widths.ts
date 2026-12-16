import { Page, expect } from '@playwright/test';
import { Schema, amend, read } from './answer';
import { mainProject } from './seed';
import { malwarePackage } from './malware';

/**
 * The widest row of a package's table of versions (Q-UI-450, the owner's "#114: Option e" of 2026-12-04): the first version carries the
 * widest signature badge ("Verifiziert · öffentlich" in German), every version a grade whose counts run long and a malware state, so
 * the column Security stands. The answers are the server's, changed in the browser: the grades and the badge that the render database
 * does not hold at once. The table must stay a table at 1,024 px beside the side bar (`tables`, from 1,024 px): in German it needed
 * 705 px of 697 before its cells kept 12 px each side.
 */
export async function* widestRow(page: Page): AsyncGenerator<string> {
  const lookup = await page.request.get(
    `/api/v1/packages/lookup?format=npm&name=${encodeURIComponent(malwarePackage.name)}&project=${mainProject}`,
  );
  const { id } = await read<'PackageSummary'>(lookup);
  const npm = (await read<'PackageVersionList'>(await page.request.get(`/api/v1/packages/${id}/versions?sort=-version`))).items;
  // The seed's malware states, every one of them, handed out in turn.
  const marks = npm.map((v) => v.malware).filter((m): m is Schema<'MalwareSummary'> => !!m);
  await page.route('**/api/v1/packages/*/versions?**', (route) =>
    amend<'PackageVersionList'>(route, (body) => {
      body.items.forEach((v, i) => {
        if (marks.length > 0) v.malware = marks[i % marks.length];
        if (i === 0) v.signatures = { state: 'verified_public', stale: false };
      });
      return body;
    }),
  );
  await page.route('**/api/v1/packages/*/vulnerabilities**', (route) =>
    amend<'VulnerabilityPackageReport'>(route, (body) => {
      for (const v of body.versions) {
        v.grade = {
          ...v.grade,
          grade: 'E',
          open: { critical: 2, high: 40, medium: 900, low: 203, none: 0, unknown: 0 },
          fixable: 112,
          checkedAt: new Date(Date.now() - 3 * 3_600_000).toISOString(),
          evaluation: 'evaluated',
          state: 'checked',
          stateSince: null,
          stateCode: null,
        };
      }
      return body;
    }),
  );
  await page.reload();
  const table = page.locator('main quader-data-table.versions-table');
  await expect(table.locator('[data-testid="signature-badge"][data-state="verified_public"]').first()).toBeVisible();
  await expect(table.locator('quader-grade:visible').first()).toBeVisible();
  yield '';
}
