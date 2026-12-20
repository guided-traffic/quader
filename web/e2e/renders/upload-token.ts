import { Page, Route } from '@playwright/test';
import { answer } from './answer';

const ID = '9c1e0000-0000-4000-8000-0000000000a1';

/**
 * Answers the token a screen's upload asks for (`POST …/upload-tokens`, Q-ANS-140) and its revocation once the publish answered, until the
 * returned function is called. An issued token stands in its owner's list and in the audit log, which other screens show (writes.ts). The
 * walk answers the publish too: the server does not know the token.
 */
export async function answerUploadToken(page: Page, publishPath: string, symbolsPath: string | null = null): Promise<() => Promise<void>> {
  const tokens = '**/api/v1/projects/*/repositories/*/upload-tokens';
  const revoke = `**/api/v1/tokens/${ID}`;
  const expiresAt = new Date(Date.now() + 5 * 60_000).toISOString();
  await page.route(tokens, (r: Route) => answer<'UploadToken'>(r, { id: ID, token: 'qdr_pat_render', expiresAt, publishPath, symbolsPath }, { status: 201 }));
  await page.route(revoke, (r: Route) => (r.request().method() === 'DELETE' ? r.fulfill({ status: 204 }) : r.fallback()));
  return async () => {
    await page.unroute(tokens);
    await page.unroute(revoke);
  };
}
