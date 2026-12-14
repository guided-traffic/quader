import { Page, Route, expect } from '@playwright/test';
import { Schema, amend, answer } from './answer';
import { mainProject } from './seed';

/*
 * The named client certificates for upstreams (repositories-and-proxy.md R-REPO-034, api-and-ui.md Q-UI-2102, Q-UI-2103). The seed
 * stores none: a certificate needs a key pair and a chain, which the profile has no reason to hold. The walks answer the list in the
 * browser instead, so the list, a certificate's page and a remote that names one are rendered with what an installation holds.
 */

/** The certificate a certificate's page and the remote's settings show. */
export const partnerCertificate = 'partner-mtls';

const DAY = 86_400_000;

/** Three certificates: one valid for a year, one that ends within the warning's 14 days, one that ended. */
function certificates(now: number): Schema<'ClientCertificate'>[] {
  const at = (days: number): string => new Date(now + days * DAY).toISOString().replace(/\.\d+Z$/, 'Z');
  return [
    {
      name: 'legacy-partner',
      subject: 'CN=quader.corp.example,O=Example Corp,C=DE',
      issuer: 'CN=Partner Issuing CA 2,O=Partner Example AG,C=DE',
      notBefore: at(-400),
      notAfter: at(-3),
      fingerprint: '9c41d0a7e2b35f8812c6044be3d9a1f07c25e6b8d4f31a90e7c2b5d8a6f04e13',
      hosts: ['registry.partner.example'],
      repositories: [],
      createdAt: at(-400),
    },
    {
      name: 'build-cache-mtls',
      subject: 'CN=quader-build.corp.example,OU=Platform,O=Example Corp,C=DE',
      issuer: 'CN=Example Corp Internal CA,O=Example Corp,C=DE',
      notBefore: at(-355),
      notAfter: at(9),
      fingerprint: '51e8a2c07d93b6f4e1a05c28d7b39e6f0a4c81d25b7e3f96c0d2a8e4b1f57c39',
      hosts: ['build-cache.corp.example'],
      repositories: ['platform/maven-internal'],
      createdAt: at(-355),
    },
    {
      name: partnerCertificate,
      subject: 'CN=quader.corp.example,O=Example Corp,C=DE',
      issuer: 'CN=Partner Issuing CA 3,O=Partner Example AG,C=DE',
      notBefore: at(-20),
      notAfter: at(345),
      fingerprint: '3fa7c90e15d2b84f6e0a39c7d1b5e82f4c06a9d3e7b12f580c4d9a6e3b7f2015',
      hosts: ['registry.npmjs.org', 'repo.maven.apache.org', '*.partner-mirror.example'],
      repositories: [`${mainProject}/npmjs`, 'platform/maven-central'],
      createdAt: at(-20),
    },
  ];
}

const listPath = '**/api/v1/system/client-certificates';

async function answerList(page: Page): Promise<void> {
  await page.route(listPath, (route: Route) =>
    route.request().method() === 'GET' ? answer<'ClientCertificateList'>(route, { items: certificates(Date.now()) }) : route.fallback(),
  );
}

/** The list as the seed leaves it (no certificate), then with the three certificates. */
export async function* certificateList(page: Page): AsyncGenerator<string> {
  await expect(page.locator('main quader-client-certificates-page quader-empty-state')).toBeVisible();
  yield 'empty';
  await answerList(page);
  await page.reload();
  await expect(page.locator('main quader-data-table tbody tr').nth(2)).toBeVisible();
  yield 'list';
  await page.unroute(listPath);
}

/** A certificate's page: its facts, the fingerprint under Details, the hosts it is presented to, the repositories that name it. */
export async function* certificatePage(page: Page): AsyncGenerator<string> {
  await answerList(page);
  await page.reload();
  await expect(page.locator('main quader-client-certificates-editor quader-hash-details')).toBeVisible();
  yield '';
  await page.unroute(listPath);
}

/**
 * The project's remote npmjs naming the partner's certificate and sending two custom headers, one sensitive and stored, under its open
 * Upstream details (Q-UI-2103). The repository's read and the list are answered in the browser; the seed's repository stays as it is.
 */
export async function* remoteCertificate(page: Page): AsyncGenerator<string> {
  const base = `/api/v1/projects/${mainProject}/repositories/npmjs`;
  let stored = partnerCertificate;
  await page.route(
    (url: URL) => url.pathname === base,
    (route: Route) =>
      route.request().method() === 'GET'
        ? amend<'Repository'>(route, (body) => ({
            ...body,
            remote: body.remote && {
              ...body.remote,
              clientCertificate: stored,
              headers: [
                { name: 'X-Tenant', value: 'web-frontend', sensitive: false },
                { name: 'X-Api-Key', value: { set: true }, sensitive: true },
              ],
            },
          }))
        : route.fallback(),
  );
  await answerList(page);
  const opened = async (): Promise<void> => {
    await page.reload();
    // By its place, not its English name: the German pass renders this walk too.
    await page.locator('main quader-upstream-settings quader-disclosure.upstream-details button.inline-toggle').click();
    await expect(page.locator('main #f-remote-headers-1-value')).toBeVisible();
    await page.evaluate(() => Promise.all(document.getAnimations().map((a) => a.finished.catch(() => undefined))));
  };
  await opened();
  yield 'mtls';
  // A stored certificate whose hosts the upstream's host is outside stays chosen, marked, with the warning under it (Q-UI-2117).
  stored = 'legacy-partner';
  await opened();
  await expect(page.locator('main .upstream-identity .warn-line')).toBeVisible();
  yield 'mtls-unmatched';
  await page.unrouteAll({ behavior: 'ignoreErrors' });
}
