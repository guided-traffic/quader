import { Page, expect } from '@playwright/test';
import { Api, ciIssuer, expectStatus, group, longNpmKey, mainProject, otherProject, projectMapping, projectServiceAccount } from './seed';

/*
 * The section Names of a local repository's settings (R-UI-087, Q-UI-1730; R-AUTHZ-018 rule 1, Q-AUTHZ-344): the manual claims of a
 * few repositories through the API as the break-glass account, after the power user's publishes, so that each state of the section
 * shows realistic data. Every reservation names the group web-team, of which the power user is a member: a later run's publishes
 * under it stay allowed. A run that finds the claims writes them again (If-Match: *), which changes nothing.
 */

/** npm-internal: three claims, one of them a reservation of the web team, its release pipeline and its CI mapping. */
export const namesReserved = {
  project: mainProject,
  repo: 'npm-internal',
  claims: [
    {
      pattern: '@acme/*',
      reservation: {
        owners: [`group:${group}`, `sa:${mainProject}/${projectServiceAccount}`, `ci:${ciIssuer}/${mainProject}/${projectMapping}`],
      },
    },
    { pattern: '@acme-labs/*' },
    { pattern: 'customer-portal-api-*' },
  ],
} as const;

/** nuget-internal: long ID prefixes, one reserved, one in every virtual repository of the format. */
export const namesLong = {
  project: otherProject,
  repo: 'nuget-internal',
  claims: [
    {
      pattern: 'Acme.Platform.Infrastructure.Messaging.Contracts.*',
      reservation: { owners: [`group:${group}`, 'user:pia.partner'] },
    },
    { pattern: 'Acme.Platform.Observability.OpenTelemetry.Instrumentation.AspNetCore.*', scope: 'global' },
    { pattern: 'Acme.Platform.Tools.**' },
  ],
} as const;

/** npm-vendor: a reservation kept from before package ownership was switched off, and an exact name. */
export const namesOff = {
  project: mainProject,
  repo: 'npm-vendor',
  claims: [{ pattern: '@vendored/*', reservation: { owners: [`group:${group}`] } }, { pattern: 'left-pad-compat' }],
} as const;

/** The repository with the long key: no manual claim, its one name claimed by its first publish. */
export const namesNone = { project: mainProject, repo: longNpmKey } as const;

const claimsOf = (project: string, repo: string): string => `/api/v1/projects/${project}/repositories/${repo}/claims`;

export async function seedNames(admin: Api): Promise<void> {
  for (const s of [namesReserved, namesLong, namesOff]) {
    const res = await admin.put(claimsOf(s.project, s.repo), { claims: s.claims }, { 'If-Match': '*' });
    await expectStatus(res, [200], `the claims of ${s.project}/${s.repo}`);
  }
  // After its reservation: a new reservation is refused where ownership is off, one stored before stays (Q-AUTHZ-344).
  const off = await admin.patch(`/api/v1/projects/${namesOff.project}/repositories/${namesOff.repo}`, { local: { packageOwnership: 'off' } }, {
    'If-Match': '*',
  });
  await expectStatus(off, [200], `package ownership off in ${namesOff.project}/${namesOff.repo}`);
}

/** Opens the section Names, found by its component and not its heading (the German pass walks it too), and waits for its rows. */
async function openNames(page: Page): Promise<void> {
  const toggle = page.locator('main quader-repository-names quader-disclosure button.toggle').first();
  await toggle.click();
  await expect(toggle).toHaveAttribute('aria-expanded', 'true');
  await expect(page.locator('main [data-testid="repo-names"] :is([data-testid="names-rows"], [data-testid="names-none"])')).toBeVisible();
  await page.evaluate(() => Promise.all(document.getAnimations().map((a) => a.finished.catch(() => undefined))));
}

/** The section as it opens. */
export async function* namesOpened(page: Page): AsyncGenerator<string> {
  await openNames(page);
  yield '';
}

/**
 * The section as it opens, then a new row with the person search open under **Reserved for** (R-UI-150): the matches of the project's
 * lookup and its CI mappings, each with its avatar or icon, its name and its kind.
 */
export async function* namesSearch(page: Page): AsyncGenerator<string> {
  await openNames(page);
  yield '';
  const rows = page.locator('main [data-testid="names-row"]');
  const before = await rows.count();
  await page.locator('main [data-testid="names-add"]').click();
  // The new row first: `last()` before it renders is the stored row above it.
  await expect(rows).toHaveCount(before + 1);
  const row = rows.last();
  await expect(row.locator('input[name^="claim-pattern-"]')).toHaveValue('');
  await row.locator('input[name^="claim-pattern-"]').fill('@acme-design/*');
  await row.locator('quader-principal-field input[role="combobox"]').fill('re');
  await expect(page.locator('quader-principal-field [role="option"]').first()).toBeVisible();
  yield 'search';
}
