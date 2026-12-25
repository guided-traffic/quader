import type { Page } from '@playwright/test';
import { answer, type Schema } from './answer';

const releaseCheck = '**/api/v1/system/release-check';

/**
 * The stored check for newer versions (R-OPS-1080) of a released installation that a newer version is out for. The profile's own quader is
 * a development build whose index nothing serves (deploy/ui-dev/config.sh), so its answer depends on whether the worker has tried yet.
 * The card's other states are measured without a stack (version-card.states.spec.ts).
 */
export function newerVersionOut(over: Partial<Schema<'ReleaseCheck'>> = {}): Schema<'ReleaseCheck'> {
  return {
    enabled: true,
    declared: false,
    state: 'update_available',
    running: { version: 'v0.399.10', builtAt: '2026-12-24T18:02:11Z', revision: '4f1c2a9e0d7b4f1c2a9e0d7b4f1c2a9e0d7b4f1c' },
    newest: { version: 'v0.400.0', releasedAt: '2026-12-25T07:42:26Z', notesUrl: 'https://github.com/guided-traffic/quader/releases/tag/v0.400.0' },
    checkedAt: '2026-12-25T08:38:02Z',
    reason: null,
    httpStatus: null,
    ...over,
  };
}

/** Answers the dashboard's read of the check, before the screen loads. */
export async function answerReleaseCheck(page: Page, body: Schema<'ReleaseCheck'> = newerVersionOut()): Promise<void> {
  await page.unroute(releaseCheck);
  await page.route(releaseCheck, (route) => (route.request().method() === 'GET' ? answer<'ReleaseCheck'>(route, body) : route.fallback()));
}
