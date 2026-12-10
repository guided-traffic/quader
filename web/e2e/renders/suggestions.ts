import { Page } from '@playwright/test';
import { problem } from './answer';

/**
 * Every suggestion request answers 429 with `Retry-After`: the notice of R-UI-097 is a state of the field, which the seed's server
 * reaches only under load. The other states are the server's own answers (R-API-060 to R-API-063).
 */
export async function routeTooMany(page: Page, seconds: number): Promise<void> {
  await page.route('**/api/v1/search/suggestions?**', (route) =>
    problem(
      route,
      { type: '/api/v1/problems/rate_limited', title: 'Too Many Requests', status: 429, code: 'rate_limited' },
      { headers: { 'Retry-After': String(seconds) } },
    ),
  );
}
