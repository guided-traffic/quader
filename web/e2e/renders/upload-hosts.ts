import { Page, Route, expect } from '@playwright/test';
import { amend } from './answer';

const formats = (url: URL): boolean => url.pathname === '/api/v1/formats';

/**
 * A page that offers a format's upload, opened on a host that takes no publish of the format (R-EP-005, Q-EP-25990): the sentence in the
 * upload's place naming the two hosts that take one, then the one of an installation that names none. The profile's quader has one
 * endpoint, which serves every family, so the walk answers the formats list as a quader answers whose clients have endpoints of their own.
 */
export function uploadElsewhere(format: string): (page: Page) => AsyncGenerator<string> {
  return async function* (page: Page): AsyncGenerator<string> {
    for (const [state, hosts] of [
      ['hosts', ['packages.example.com', 'partners.example.com:8443']],
      ['nowhere', []],
    ] as const) {
      const answered = (route: Route) =>
        amend<'FormatList'>(route, (body) => ({
          ...body,
          formats: body.formats.map((f) => (f.name === format ? { ...f, screenUpload: { served: false, hosts: [...hosts] } } : f)),
        }));
      await page.route(formats, answered);
      await page.reload();
      await expect(page.locator('main [data-testid="upload-elsewhere"]')).toBeVisible();
      yield state;
      await page.unroute(formats, answered);
    }
  };
}
