import { Page, expect } from '@playwright/test';
import { cargoRepos } from './cargo';
import { controllerAtWork, pods, scannersWithCalls } from './malware-controller';
import { Schema } from './answer';
import { changeAnswer, reloadWith } from './reload';
import { rpmRepos } from './rpm';
import { otherProject } from './seed';
import { settleAct } from './settle';

/**
 * States of screens the seed cannot hold, each one answer of the API changed in the browser from the server's own (Q-ARCH-1108): a
 * scanner whose disk is full, a version a remote holds whose upstream withdrew it, the ceilings a new Docker Hub remote starts with, the
 * token of a deleted Bastion, a sign-in the identity provider refused and a repository whose Bastion shows no pages. Nothing is written. The controls are found by their place,
 * never by their words. A state that a component can show alone is a component state instead (docs/developer/web-ui.md, Dialog states).
 */

const minutesAgo = (minutes: number): string => new Date(Date.now() - minutes * 60_000).toISOString();

/** The read of one version of a package. */
const versionRead = /\/api\/v1\/packages\/[^/]+\/versions\/[^/?]+$/;

/**
 * **Settings › Malware scanning** with two replicas the controller rests, one for its full disk and one that refused the new signatures,
 * and the replicas' own reports opened, the first not ready for its disk (R-MAL-041, R-OPS-048).
 */
export async function* malwareDiskFull(page: Page): AsyncGenerator<string> {
  await changeAnswer<'ScannerList'>(page, '**/api/v1/system/scanners', (b) => {
    const scanners = scannersWithCalls(b);
    return { ...scanners, items: scanners.items.map((r) => (r.name === pods[0] ? { ...r, state: 'unready' as const, reason: 'disk', stateSince: minutesAgo(6), slots: { inUse: 0, total: 2 }, calls: [] } : r)) };
  });
  await reloadWith<'MalwareController'>(page, '**/api/v1/malware/controller', (b) => {
    const atWork = controllerAtWork(false)(b);
    const rests = { state: 'resting', inFlight: 0, restingUntil: minutesAgo(-4) } as const;
    const replicas = atWork.replicas.map((r, i) =>
      i === 0 ? { ...r, ...rests, restReason: 'scanner_disk_failed', restingSince: minutesAgo(6) } : i === 3 ? { ...r, ...rests, restReason: 'database_invalid', restingSince: minutesAgo(1) } : r,
    );
    return { ...atWork, replicas, inFlight: replicas.reduce((n, r) => n + r.inFlight, 0) };
  });
  await expect(page.locator('main [data-testid="malware-controller-stopped"]')).toBeVisible();
  const fold = page.locator('main quader-scanner-replicas quader-disclosure button.inline-toggle').first();
  await fold.click();
  await expect(fold).toHaveAttribute('aria-expanded', 'true');
  await settleAct(page);
  yield '';
}

/** A version as the remote `key` holds it: fetched, and no longer offered by its upstream (R-REPO-079); `yanked` for a crate. */
function heldByRemote(key: string, yanked: boolean): (page: Page) => AsyncGenerator<string> {
  return async function* (page) {
    await reloadWith<'PackageVersion'>(page, (url) => versionRead.test(url.pathname), (version) => {
      const upstreamGone = { at: minutesAgo(2 * 1440) };
      return {
        ...version,
        arrivedBy: 'fetch',
        upstreamGone,
        ...(yanked ? { yanked: { reason: '' } } : {}),
        repositories: version.repositories.slice(0, 1).map((r) => ({ ...r, key: `${otherProject}/${key}`, class: 'remote' as const, arrivedBy: 'fetch' as const, upstreamGone })),
      };
    });
    await expect(page.locator('main [data-testid="upstream-gone-note"]')).toBeVisible();
    yield '';
  };
}

/** An RPM package as the remote holds it (R-RPM-016). */
export const rpmFromRemote = heldByRemote(rpmRepos.remote, false);
/** A crate as the remote holds it, yanked upstream (R-CARGO-023). */
export const crateFromRemote = heldByRemote(cargoRepos.remote, true);

/** The ceilings a remote of Docker Hub without an account starts with (R-LIM-015, Q-LIM-17251), in the opened section of its settings. */
export async function* dockerHubStartCeilings(page: Page): AsyncGenerator<string> {
  const open = { uncachedBytesPerHour: null, upstreamRequestsPerHour: null };
  await changeAnswer<'LimitCeilings'>(page, '**/repositories/docker-hub-remote/limits/ceilings', {
    anonymous: { ...open, upstreamRequestsPerHour: 380 },
    signedIn: open,
  });
  await page.reload();
  const toggle = page.locator('main quader-repository-limits quader-disclosure .toggle').first();
  if ((await toggle.getAttribute('aria-expanded')) !== 'true') await toggle.click();
  await expect(page.locator('main #ceiling-anonymous-requests')).toHaveValue('380');
  await settleAct(page);
  await page.locator('main #limits-ceilings').scrollIntoViewIfNeeded();
  yield '';
}

/** The audit log with its first event changed by `over` and opened. */
async function* auditEventOpened(page: Page, over: Partial<Schema<'AuditEvent'>>): AsyncGenerator<string> {
  await reloadWith<'AuditRowList'>(page, (url) => url.pathname === '/api/v1/audit/rows', (body) => {
    const [first, ...rest] = body.items;
    if (!first) return body;
    const nobody = { type: 'anonymous', id: null, name: null, tokenId: null, authMethod: null };
    const event = { ...first.event, outcome: 'failure' as const, actor: nobody, repository: null, path: null, ...over };
    return { ...body, items: [{ event, group: null }, ...rest] };
  });
  await page.locator('main table.data tbody td a.details-link').first().click();
  await expect(page.locator('main section.detail dl.facts')).toBeVisible();
  yield '';
}

/** **Token rejected** of a Bastion that was deleted (bastion.md Q-BAS-15533), its event opened. */
export function deletedBastionToken(page: Page): AsyncGenerator<string> {
  const hint = ['qdr', 'bst', '7Kq2'].join('_');
  return auditEventOpened(page, {
    action: 'token.rejected',
    category: 'token',
    reason: 'revoked',
    source: { ip: '198.51.100.24', userAgent: null },
    resource: { type: 'token', id: '01a208c6-2bda-776d-a125-d83c6b9ca7ac', name: hint },
    details: { reason: 'revoked', hint, owner: 'bastion:partner-exchange-frankfurt' },
  });
}

/** **Sign-in failed** because the identity provider refused Quader's client (identity-and-authentication.md R-AUTH-006), its event opened. */
export function signInRefused(page: Page): AsyncGenerator<string> {
  return auditEventOpened(page, {
    action: 'auth.login.failed',
    category: 'auth',
    reason: 'token_exchange_failed',
    resource: { type: null, id: null, name: null },
    details: {
      method: 'oidc',
      provider: 'corporate',
      issuer: 'https://login.example.com/realms/platform',
      purpose: 'login',
      idp_endpoint: 'token',
      idp_status: 401,
      idp_error_code: 'invalid_client',
    },
  });
}

/** The panel **Badge** of a package whose repository's Bastion shows no pages: the snippets name this installation (R-API-087, Q-API-485). */
export async function* badgeWithoutBastionPages(page: Page): AsyncGenerator<string> {
  await changeAnswer<'Repository'>(page, (url) => /\/api\/v1\/projects\/[^/]+\/repositories\/[^/]+$/.test(url.pathname), (r) => ({
    ...r,
    bastions: (r.bastions ?? []).map((b) => (typeof b === 'string' ? b : { ...b, webInterface: false })),
  }));
  await page.reload();
  await page.locator('main quader-page-header quader-status-badge-menu button').click();
  const snippet = page.locator('.badge-panel quader-address-field input').first();
  await expect(snippet).toBeVisible();
  await expect(snippet).toHaveValue(new RegExp(new URL(page.url()).host.replaceAll('.', '\\.')));
  yield '';
}
