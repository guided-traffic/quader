import { Page, Route, expect } from '@playwright/test';
import { Api, expectStatus, longDebKey, mainProject, otherProject, remoteCache, remoteImage } from './seed';
import { malwarePackage } from './malware';
import { answer } from './answer';

/*
 * The cleanup rules (storage.md R-STOR-037 to R-STOR-042, the owner's #82): a few rules through the API as the break-glass account and
 * their runs, so that the tab Cleanup, a rule's page, the admin area's page and the badge Deletion scheduled on the version lists of
 * npm, Debian and OCI show realistic data. No rule deletes: every run marks or previews, and a rule that would delete waits for a date
 * weeks ahead, so no other screen loses content. Each rule names the package it may mark (`spec.packages`), so the packages of the
 * manual's screenshots carry no badge. A run of the seed that finds a rule as the seed left it keeps it (asSeeded); any other it seeds
 * again, so that a reused instance shows what a fresh one shows (the docs shot cleanup-tab).
 */

/** The rules, each with the run the seed gives it. */
export interface SeedRule {
  readonly scope: string;
  readonly body: Record<string, unknown>;
  readonly run: 'apply' | 'preview';
}

/** The address of a repository's rules. */
export const rulesOf = (project: string, key: string): string => `/api/v1/projects/${project}/repositories/${key}/cleanup-rules`;
const repo = rulesOf;

/** The rule of npm-internal whose marks are deleted 14 days after each: the version list shows the date. */
export const npmRule = { repository: 'npm-internal', key: 'stale-versions', package: malwarePackage.name } as const;
/** The one-time rule of npm-internal that would delete pre-releases weeks ahead: its page shows its preview. */
export const npmOnceRule = { repository: 'npm-internal', key: 'prerelease-sweep' } as const;
/** The rule of images that marks all but the newest three tags of portal/worker, executed by the button. */
export const ociRule = { repository: 'images', key: 'worker-tags', image: 'portal/worker' } as const;
/** The rule of the remote image-cache that marks all but the newest two cached tags of tools/agent: 1.9 (formats/oci.md Q-OCI-342). */
export const cachedRule = { repository: remoteCache.key, key: 'cached-agent-tags', image: remoteImage.name } as const;
/** The rule of the Debian repository with the long key that marks all but the newest version of each package. */
export const debRule = { repository: longDebKey, key: 'old-agents' } as const;
/** The instance-wide rule of the admin area. */
export const instanceRule = { key: 'stale-everywhere' } as const;

/** A date weeks ahead, at 03:00 UTC: a one-time rule that deletes never runs while the seed's instance lives. */
export function weeksAhead(): Date {
  const later = new Date(Date.now() + 40 * 86_400_000);
  later.setUTCHours(3, 0, 0, 0);
  return later;
}

/**
 * The schedules' hour, twelve hours from the seed: a rule that ran by its schedule during a render pass took the place of the seed's run,
 * and the tab showed "0 versions scheduled" (CI ran across 02:30 UTC on 2026-12-14, the hour the rules had fixed). The pictures mask the
 * hour.
 */
export const scheduleHour = (): number => (new Date().getUTCHours() + 12) % 24;

function rules(): readonly SeedRule[] {
  const later = weeksAhead();
  const hour = scheduleHour();
  return [
    {
      scope: repo(mainProject, npmRule.repository),
      run: 'apply',
      body: {
        key: npmRule.key,
        description: 'Old builds of the helpers, deleted two weeks after they are scheduled.',
        lifetime: 'permanent',
        schedule: `30 ${hour} * * *`,
        action: 'schedule',
        execute: { mode: 'afterDays', afterDays: 14 },
        spec: { conditions: { keepNewest: 1 }, packages: { include: [npmRule.package] } },
      },
    },
    {
      scope: repo(mainProject, npmOnceRule.repository),
      run: 'preview',
      body: {
        key: npmOnceRule.key,
        lifetime: 'once',
        runAt: later.toISOString(),
        action: 'delete',
        spec: { conditions: { prereleasesOnly: true }, packages: { include: [npmRule.package] } },
      },
    },
    {
      scope: repo(mainProject, ociRule.repository),
      run: 'apply',
      body: {
        key: ociRule.key,
        lifetime: 'permanent',
        schedule: `0 ${hour} * * 0`,
        action: 'schedule',
        execute: { mode: 'button' },
        spec: { conditions: { keepNewest: 3 }, packages: { include: [ociRule.image] } },
      },
    },
    {
      scope: repo(otherProject, cachedRule.repository),
      run: 'apply',
      body: {
        key: cachedRule.key,
        description: 'Older cached tags of the agent, deleted from the cache by the button; a later pull fetches them again.',
        lifetime: 'permanent',
        schedule: `0 ${hour} * * 0`,
        action: 'schedule',
        execute: { mode: 'button' },
        spec: { conditions: { keepNewest: 2 }, packages: { include: [cachedRule.image] } },
      },
    },
    {
      scope: repo(otherProject, debRule.repository),
      run: 'apply',
      body: {
        key: debRule.key,
        lifetime: 'permanent',
        schedule: `30 ${hour} * * *`,
        action: 'schedule',
        execute: { mode: 'button' },
        spec: { conditions: { keepNewest: 1 } },
      },
    },
    {
      scope: '/api/v1/cleanup-rules',
      run: 'preview',
      body: {
        key: instanceRule.key,
        description: 'Versions nobody fetched for a year, in every local npm and NuGet repository.',
        lifetime: 'permanent',
        schedule: `0 ${(hour + 1) % 24} * * 0`,
        action: 'schedule',
        execute: { mode: 'afterDays', afterDays: 30 },
        spec: {
          conditions: { notDownloadedForDays: 365, olderThanDays: 730 },
          formats: ['npm', 'nuget'],
          repositories: { include: ['@any-local'], exclude: [`${mainProject}/npm-internal`] },
        },
      },
    },
  ];
}

/** Waits until the run ended: a run is a job a worker claims, the profile's one replica runs it in seconds. */
async function ended(admin: Api, id: string, what: string): Promise<void> {
  for (let i = 0; i < 120; i++) {
    const res = await admin.get(`/api/v1/cleanup-runs/${id}`);
    await expectStatus(res, [200], what);
    const status = ((await res.json()) as { status: string }).status;
    if (!['queued', 'running', 'stopping'].includes(status)) return;
    await new Promise((r) => setTimeout(r, 500));
  }
  throw new Error(`${what}: the run did not end within a minute`);
}

/** How far ahead a found rule's next scheduled run must lie for the seed to keep it: longer than a whole render pass. */
const PASS_MS = 6 * 3_600_000;

/**
 * Whether a rule an earlier pass seeded still stands as it left it: one run, the seed's, and no scheduled run before this pass ends. A
 * scheduled run on an instance older than its hour adds "Completed 0 versions scheduled" as the last run (the rule's own marks are
 * scheduled already). The day of the seed's run does not matter: a column of stamps is as wide as a date also where it reads "Today"
 * (Q-UI-2145), so a run of another day leaves the tab's form as it was.
 */
function asSeeded(rule: { nextRunAt: string | null }, runs: readonly { kind: string; trigger: string; status: string }[], run: SeedRule['run']): boolean {
  const [only] = runs;
  return (
    runs.length === 1 &&
    only !== undefined &&
    only.trigger === 'person' &&
    only.kind === (run === 'preview' ? 'preview' : 'apply') &&
    only.status === 'completed' &&
    (rule.nextRunAt === null || Date.parse(rule.nextRunAt) - Date.now() > PASS_MS)
  );
}

/**
 * Seeds the rules and gives each its run; a rule found as the seed left it is kept, any other deleted (its marks go with it) and seeded
 * again. After the content: the rules mark the seed's versions.
 */
export async function seedCleanup(admin: Api): Promise<void> {
  await seedRules(admin, rules());
}

/** Seeds rules as {@link seedCleanup} does: a format's file adds its own (ollama-cleanup.ts). */
export async function seedRules(admin: Api, seeded: readonly SeedRule[]): Promise<void> {
  // A scope's tab lists its runs by queuedAt, newest first, so they must be queued in the seed's order: a rule kept from an earlier
  // pass whose run was queued before the previous rule's of its scope is seeded again, and so is every rule after a re-seeded one,
  // or a long-lived instance shows a re-seeded rule's run above a later one's.
  const reseeded = new Set<string>();
  const lastQueued = new Map<string, number>();
  for (const r of seeded) {
    const what = `cleanup rule ${r.body['key'] as string}`;
    const at = `${r.scope}/${r.body['key'] as string}`;
    const found = await admin.get(at);
    await expectStatus(found, [200, 404], what);
    if (found.status() === 200) {
      const runs = await admin.get(`${at}/runs`);
      await expectStatus(runs, [200], `${what}: runs`);
      const items = ((await runs.json()) as { items: (Parameters<typeof asSeeded>[1][number] & { queuedAt: string })[] }).items;
      const queued = items[0] === undefined ? 0 : Date.parse(items[0].queuedAt);
      if (!reseeded.has(r.scope) && queued > (lastQueued.get(r.scope) ?? 0) && asSeeded(await found.json(), items, r.run)) {
        lastQueued.set(r.scope, queued);
        continue;
      }
      await expectStatus(await admin.delete(at), [204], `${what}: delete to seed it again`);
    }
    reseeded.add(r.scope);
    await expectStatus(await admin.post(r.scope, r.body), [201], what);
    const run = await admin.post(`${at}/runs`, { dryRun: r.run === 'preview' });
    await expectStatus(run, [202], `${what}: ${r.run}`);
    await ended(admin, ((await run.json()) as { id: string }).id, `${what}: ${r.run}`);
  }
}

/** The address of a repository's tab Cleanup and of a rule's page, below the UI's base. */
export const cleanupTab = (project: string, key: string): string => `/ui/projects/${project}/repositories/${key}/cleanup`;

/** A rule's page, then the question of Delete scheduled versions now with the count, cancelled. By places: the German pass walks it. */
export async function* executeAsked(page: Page): AsyncGenerator<string> {
  yield '';
  await page.locator('[data-testid="cleanup-execute"]').click();
  await expect(page.locator('quader-confirm-dialog')).toBeVisible();
  yield 'execute-confirm';
  await page.locator('quader-confirm-dialog [quaderDialogClose]').click();
}

/**
 * The editor as it opens, with Advanced settings open, a save refused for its empty name, then named and previewed (the engine's preview of
 * an unsaved rule: nothing is stored, Q-STOR-554), and switched to a one-time rule that deletes. Nothing is saved.
 */
export async function* editorWalk(page: Page): AsyncGenerator<string> {
  yield '';
  await page.locator('main quader-disclosure .toggle').first().click();
  await expect(page.locator('main quader-disclosure .toggle').first()).toHaveAttribute('aria-expanded', 'true');
  await page.evaluate(() => Promise.all(document.getAnimations().map((a) => a.finished.catch(() => undefined))));
  yield 'advanced';
  await page.locator('form.cleanup-editor button[type="submit"]').click();
  await expect(page.locator('quader-error-summary .summary')).toBeVisible();
  yield 'refused';
  await page.locator('input[name="key"]').fill('stale-builds');
  // All but the newest version of each package, so that the preview names what it would hit in the seed's npm-internal.
  await page.locator('#cleanup-notDownloaded input[type="checkbox"]').uncheck();
  await page.locator('#cleanup-keepNewest input.text-input').fill('1');
  await page.locator('[data-testid="cleanup-editor-preview"]').click();
  await expect(page.locator('[data-testid="cleanup-preview-result"]')).toBeVisible();
  await page.waitForLoadState('networkidle');
  yield 'preview';
  await page.locator('input[name="lifetime"]').nth(1).check();
  await page.locator('input[name="action"]').nth(1).check();
  yield 'once-delete';
}

/**
 * A version list with the badge Deletion scheduled, then its tooltip. Focused as the keyboard focuses it: the pictures' settling moves
 * the pointer away, which closes a hover's bubble.
 */
export async function* badgeTip(page: Page): AsyncGenerator<string> {
  yield '';
  const badge = page.locator('main [data-testid="cleanup-badge"]').first();
  await expect(badge).toBeVisible();
  await badge.focus();
  await expect(page.locator('quader-tooltip').first()).toBeVisible();
  yield 'badge-tip';
}

/**
 * The admin area's page, the question of Disable all (every rule and every open run, R-API-043), and its answer in words. The walk
 * answers the call itself with three rules and two runs, so that no other screen of the pass loses its enabled rules or its runs.
 */
export async function* disableAllAsked(page: Page): AsyncGenerator<string> {
  yield '';
  await page.locator('[data-testid="cleanup-disable-all"]').click();
  await expect(page.locator('quader-confirm-dialog')).toBeVisible();
  yield 'disable-all-confirm';
  await page.route('**/api/v1/cleanup-rules/disable-all', (route: Route) => answer<'CleanupRulesDisabled'>(route, { disabled: 3, stopped: 2 }));
  await page.locator('quader-confirm-dialog .btn-confirm').click();
  await expect(page.locator('quader-confirm-dialog')).toBeHidden();
  await expect(page.locator('quader-notices .toast').first()).toBeVisible();
  yield 'disable-all-done';
  await page.unroute('**/api/v1/cleanup-rules/disable-all');
}

/**
 * A rule's run opened with **Details**, then its versions matched but kept unfolded (R-STOR-042, Q-UI-2136): what the run scheduled
 * above, why each kept one was kept, and the scheduled versions below, their first columns on one set of lines (R-UI-277). By places:
 * the German pass walks it.
 */
export async function* runKept(page: Page): AsyncGenerator<string> {
  await page.locator('main quader-cleanup-runs tbody tr').first().locator('td.actions button').click();
  const fold = page.locator('main [data-testid="cleanup-kept"] button.toggle');
  await expect(fold).toBeVisible();
  yield '';
  await fold.click();
  await expect(fold).toHaveAttribute('aria-expanded', 'true');
  await page.evaluate(() => Promise.all(document.getAnimations().map((a) => a.finished.catch(() => undefined))));
  await fold.scrollIntoViewIfNeeded();
  yield 'kept';
}
