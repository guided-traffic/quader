import { Page, expect } from '@playwright/test';
import { rulesOf, scheduleHour, seedRules } from './cleanup';
import { conanNativeRepos, conanRecipe } from './conan';
import { Api, mainProject } from './seed';
import { settleAct } from './settle';

/*
 * A cleanup rule that keeps the newest recipe revision of each version (storage.md R-STOR-038, formats/conan.md Q-CONAN-10510): in
 * native-libraries it marks the two older revisions of acme-net 2.4.1 for the button. No rule deletes while the seed's instance lives.
 */

/** The rule that marks every recipe revision of acme-net but each version's newest. */
export const conanRevisionRule = { repository: conanNativeRepos.local, key: 'older-revisions' } as const;

/** The rule and its run, after the recipes; as the break-glass account. */
export async function seedConanCleanup(admin: Api): Promise<void> {
  await seedRules(admin, [
    {
      scope: rulesOf(mainProject, conanRevisionRule.repository),
      run: 'apply',
      body: {
        key: conanRevisionRule.key,
        description: 'Older recipe revisions of each version with their binaries, deleted by the button.',
        lifetime: 'permanent',
        schedule: `45 ${scheduleHour()} * * 0`,
        action: 'schedule',
        execute: { mode: 'button' },
        spec: { conditions: { keepNewestRevisions: 1 }, packages: { include: [conanRecipe.name] } },
      },
    },
  ]);
}

/** A new rule's editor with Advanced settings open and the revisions of each version ticked. By places: the German pass walks it. */
export async function* revisionsTicked(page: Page): AsyncGenerator<string> {
  const advanced = page.locator('main quader-disclosure .toggle').first();
  await advanced.click();
  await expect(advanced).toHaveAttribute('aria-expanded', 'true');
  // The opening section moves its conditions: the press waits for it (Q-UI-2584).
  await settleAct(page);
  await page.locator('#cleanup-keepNewestRevisions input[type="checkbox"]').check();
  await page.evaluate(() => Promise.all(document.getAnimations().map((a) => a.finished.catch(() => undefined))));
  yield '';
}
