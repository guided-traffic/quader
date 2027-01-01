import german from '../../../../locale/messages.de.xlf' with { loader: 'text' };
import { clearTranslations, loadTranslations } from '@angular/localize';
import { TestBed } from '@angular/core/testing';
import { Router } from '@angular/router';
import { onTestFinished, vi } from 'vitest';
import { ApiError } from '../../../api/problem';
import { RemoteDownload, RemoteDownloadsApi } from '../../../api/remote-downloads-api';
import { RepositoriesApi } from '../../../api/repositories-api';
import { SessionApi } from '../../../api/session-api';
import { DeliveryRequestsApi } from '../../../api/delivery-requests-api';
import { DeliveryRulesApi } from '../../../api/delivery-rules-api';
import { UpstreamCatalogueApi } from '../../../api/upstream-catalogue-api';
import { FakeRepositoriesApi, PACKAGE_FORMAT } from '../../../api/testing/fakes-catalog';
import { FakeSessionApi } from '../../../api/testing/fakes';
import { FakeRemoteDownloadsApi, downloadFailure, downloadRow } from '../../../api/testing/fakes-remote-downloads';
import {
  DELIVERED,
  NOT_ALLOWED,
  FakeDeliveryRequestsApi,
  FakeDeliveryRulesApi,
  FakeUpstreamCatalogueApi,
  catalogueCaps,
  deliveryRequest,
  deliveryRule,
  upstreamHit,
  upstreamPackage,
  upstreamVersion,
} from '../../../api/testing/fakes-upstream-catalogue';
import { Notifier } from '../../../core/notifier';
import { FailureToasts } from '../../../shared/failure-dialog';
import { expectAccessible, holdCalls, renderScreen, settle, text, waitUntil } from '../../../testing/screen';
import { contentShapeOf } from '../../../views/repositories/content-shape';
import { RepositoryContent } from '../content/repository-content';
import { RemoteUpstream } from './remote-upstream';
import { catalogueState, clockAfter, searchHintText } from './upstream-words';

const REMOTE = { key: 'npmjs', project: 'web', class: 'remote', format: 'npm', description: '', remote: { url: 'https://registry.npmjs.org', cacheFillAction: 'read' } };
const LOCAL = { key: 'npm-local', project: 'web', class: 'local', format: 'npm', description: '' };

interface Options {
  readonly manage?: boolean;
  readonly url?: string;
  readonly format?: string;
  readonly fake?: (c: FakeUpstreamCatalogueApi, requests: FakeDeliveryRequestsApi, rules: FakeDeliveryRulesApi) => void;
}

/** The tab of `web/npmjs` as a holder of `manage` or as a reader, at the address `url`. */
async function open(options: Options = {}) {
  const r = await renderScreen(RemoteUpstream, {
    inputs: { repository: 'web/npmjs', project: 'web', format: options.format ?? 'npm', shape: contentShapeOf(options.format ?? 'npm', 'remote') },
    setup: async (get) => {
      const session = get(SessionApi) as FakeSessionApi;
      session.meResult = { capabilities: [], roles: [] };
      session.allow = (c) => c.action !== 'manage' || options.manage === true;
      options.fake?.(get(UpstreamCatalogueApi) as FakeUpstreamCatalogueApi, get(DeliveryRequestsApi) as FakeDeliveryRequestsApi, get(DeliveryRulesApi) as FakeDeliveryRulesApi);
      await get(Router).navigateByUrl(options.url ?? '/projects/web/repositories/npmjs/upstream');
    },
  });
  await settle(r.fixture);
  return {
    ...r,
    catalogue: r.get(UpstreamCatalogueApi) as FakeUpstreamCatalogueApi,
    requests: r.get(DeliveryRequestsApi) as FakeDeliveryRequestsApi,
    rules: r.get(DeliveryRulesApi) as FakeDeliveryRulesApi,
    downloads: r.get(RemoteDownloadsApi) as FakeRemoteDownloadsApi,
  };
}

function hitRow(root: HTMLElement, name: string): HTMLTableRowElement {
  return [...root.querySelectorAll<HTMLTableRowElement>('quader-data-table tbody tr:not(.expansion)')].find((tr) => tr.querySelector('.hit-name')?.textContent === name)!;
}

/** The acts of a version's cache with the cell each stands in, by their accessible names. */
function cacheActs(root: HTMLElement, version: string): string[] {
  const row = versionRow(root, version);
  return (['cache-cell', 'actions'] as const).flatMap((cell) =>
    [...row.querySelectorAll<HTMLButtonElement>(`td.${cell} button`)].map((b) => `${cell.replace('-cell', '')}: ${b.getAttribute('aria-label') ?? text(b)}`),
  );
}

function sizeOf(root: HTMLElement, version: string): HTMLElement {
  return versionRow(root, version).querySelector<HTMLElement>('td.size-cell')!;
}

function versionRow(root: HTMLElement, version: string): HTMLTableRowElement {
  return [...root.querySelectorAll<HTMLTableRowElement>('quader-upstream-package tbody tr')].find((tr) => tr.querySelector('th .version')?.textContent === version)!;
}

/** The text the tooltip describes an element with (the CDK's hidden message, R-UI-044). */
function describedBy(el: HTMLElement): string {
  return (el.getAttribute('aria-describedby') ?? '')
    .split(' ')
    .map((id) => document.getElementById(id)?.textContent?.trim() ?? '')
    .join(' ')
    .trim();
}

function button(root: Element, label: string): HTMLButtonElement {
  return [...root.querySelectorAll<HTMLButtonElement>('button')].find((b) => text(b).startsWith(label))!;
}

/** Looks `name` up with the tab's field, as a person does. */
async function lookUp(root: HTMLElement, fixture: Parameters<typeof settle>[0], name: string): Promise<void> {
  const field = root.querySelector<HTMLInputElement>('#upstream-text')!;
  field.value = name;
  field.dispatchEvent(new Event('input'));
  await settle(fixture);
  button(root.querySelector<HTMLElement>('form.search')!, 'Look up by exact name').click();
  await settle(fixture);
}

/** The miss of an upstream answered from the indexes read, with the next level to read and the levels left out (Q-CUR-9860). */
function notIndexed(members: { readonly index?: string; readonly indexesRead?: boolean; readonly failedIndexes?: readonly unknown[] }): ApiError {
  return new ApiError(404, { code: 'catalogue_not_indexed', detail: 'x', indexesRead: true, ...members }, 'rid');
}

/** Why the read of a level failed: the upstream has no index there. */
function levelFailure(level: string): RemoteDownload['failure'] {
  return { class: 'upstream_not_found', step: 'status', status: 404, code: 'not_found', detail: `The upstream has no repodata/repomd.xml in ${level}.` } as RemoteDownload['failure'];
}

/** A level a miss left out, as `failedIndexes` names it. */
function failedLevel(level: string): unknown {
  return { level, retryAt: '2026-12-27T15:20:00Z', id: 'row-f', at: '2026-12-27T14:20:00Z', failure: levelFailure(level) };
}

/** The dialog over the page: the CDK renders it outside the component. */
function dialog(): HTMLElement {
  return document.querySelector<HTMLElement>('.quader-dialog')!;
}

const SEARCH_HITS = [
  upstreamHit({ name: '@gitlab/ui', description: 'GitLab UI Components', latest: '124.0.3', delivery: { delivered: true, decidedBy: { kind: 'section', subject: '@gitlab/*', effect: 'allow' } }, stored: 'partial' }),
  upstreamHit({ name: 'gitlab-ai-provider', description: 'An AI SDK provider for GitLab', latest: '1.4.0', delivery: NOT_ALLOWED }),
  upstreamHit({ name: '@gitbeaker/rest', description: 'A client of the gitlab API', latest: '43.8.0', delivery: NOT_ALLOWED, request: { id: 'req-1', askers: 2, refusals: 14 } }),
  upstreamHit({ name: 'gitlab', description: 'GitLab API Nodejs library', delivery: { delivered: false, reason: 'blocked', decidedBy: { kind: 'package', subject: 'gitlab', effect: 'block' } } }),
];

describe('The tab Upstream of a remote repository', () => {
  it('R-CUR-018 R-CUR-009 a search lists the packages with their state in this repository, under the mode and the requests set apart', async () => {
    const { root, catalogue } = await open({
      manage: true,
      url: '/projects/web/repositories/npmjs/upstream?q=gitlab',
      fake: (c, requests) => {
        c.capsAnswer = catalogueCaps({ mode: 'onlyAllowed', rules: 42, openRequests: 1, maySetRules: true });
        c.hits = SEARCH_HITS;
        requests.requests = [deliveryRequest({ askers: [{ id: 'u-2', name: 'sam', note: 'For the release tooling.', askedAt: '2026-11-24T07:00:00Z' }, { id: 'u-3', name: 'ada', note: null, askedAt: '2026-11-24T07:30:00Z' }], askerCount: 2 })];
      },
    });
    expect(catalogue.calls).toContain('search gitlab');
    const mode = root.querySelector<HTMLElement>('[data-testid="upstream-mode"]')!;
    expect(text(mode)).toContain('Delivers only what is allowed.');
    expect(text(mode)).toContain('Rules 42');
    // The requests come first, set apart, with who asked, how often clients were refused and what was examined.
    const panel = root.querySelector<HTMLElement>('[data-testid="upstream-requests"]')!;
    expect(text(panel)).toContain('Requests 1');
    expect(text(panel)).toContain('@gitbeaker/rest every version');
    expect(text(panel)).toContain('asked by 2 people');
    expect(text(panel)).toContain('refused to clients 14 times');
    expect(text(panel)).toContain('Examined 39.2.0');
    expect(panel.querySelector('a')?.getAttribute('href')).toBe('/projects/web/packages/npm/@gitbeaker/rest@39.2.0');
    expect(text(panel)).toContain('sam: For the release tooling.');
    expect(text(hitRow(root, '@gitlab/ui'))).toContain('Allowed');
    expect(text(hitRow(root, '@gitlab/ui'))).toContain('Stored');
    expect(text(hitRow(root, 'gitlab-ai-provider'))).toContain('Not allowed');
    expect(text(hitRow(root, 'gitlab-ai-provider'))).toContain('Not stored');
    expect(text(hitRow(root, '@gitbeaker/rest'))).toContain('Requested');
    expect(text(hitRow(root, 'gitlab'))).toContain('Blocked');
    await expectAccessible(root);
  });

  it('R-CUR-018 R-CUR-024 R-UI-163 a package opens in place; a holder of manage turns switches and the one act of the cache, with no menu and no action column', async () => {
    const allowedHere = { delivered: true, decidedBy: { kind: 'version' as const, subject: 'gitlab-ai-provider@1.3.8', effect: 'allow' as const } };
    const { root, fixture, catalogue, downloads, rules, requests } = await open({
      manage: true,
      url: '/projects/web/repositories/npmjs/upstream?q=gitlab',
      fake: (c) => {
        c.capsAnswer = catalogueCaps({ mode: 'onlyAllowed', maySetRules: true });
        c.hits = SEARCH_HITS.map((h) => ({ ...h, level: h.delivery, inherited: NOT_ALLOWED, versionRules: { allow: 0, block: 0 } }));
        c.packages['gitlab-ai-provider'] = upstreamPackage({
          name: 'gitlab-ai-provider',
          delivery: NOT_ALLOWED,
          level: NOT_ALLOWED,
          inherited: NOT_ALLOWED,
          versionRules: { allow: 1, block: 0 },
          versions: [
            upstreamVersion({ version: '1.4.0', delivery: NOT_ALLOWED, unpackedSize: 186_368 }),
            upstreamVersion({ version: '1.3.9', delivery: NOT_ALLOWED, stored: 'whole' }),
            upstreamVersion({ version: '1.3.8', delivery: allowedHere, size: 2_412_448 }),
            upstreamVersion({ version: '1.3.7', delivery: NOT_ALLOWED, queued: { id: 'q-1', state: 'waiting', origin: 'person', attempts: 0, maxAttempts: 5, nextAttemptAt: null } }),
          ],
          total: 3893,
          done: false,
          nextCursor: 'more',
        });
      },
    });
    // A closed row holds the package's switch beside the package level's badge in its column State.
    const row = hitRow(root, 'gitlab-ai-provider');
    const rowSwitch = row.querySelector<HTMLButtonElement>('td.state-cell button[role="switch"]')!;
    expect(rowSwitch.getAttribute('aria-checked')).toBe('false');
    expect(rowSwitch.getAttribute('aria-label')).toBe('Deliver gitlab-ai-provider with every version');
    expect(text(row.querySelector('td.state-cell')!)).toContain('Not allowed');
    row.querySelector<HTMLButtonElement>('button[aria-expanded]')!.click();
    await settle(fixture);
    expect(catalogue.calls).toContain('package gitlab-ai-provider');
    expect(root.querySelector('#up-gitlab-ai-provider')!.classList).toContain('open');
    // Opened, the switch stands at the right of the package's head, apart from Download every version… at the left (Q-CUR-201).
    expect(hitRow(root, 'gitlab-ai-provider').querySelector('td.state-cell button[role="switch"]')).toBeNull();
    const pkg = root.querySelector<HTMLElement>('quader-upstream-package')!;
    expect(pkg.querySelector('.head-acts [data-testid="upstream-download-every"]')).not.toBeNull();
    expect(pkg.querySelector('.package-switch button[role="switch"]')).not.toBeNull();
    for (const gone of ['Allow every version', 'Block every version', 'Remove the allow', 'Remove the block']) expect(text(pkg)).not.toContain(gone);
    expect(text(pkg)).toContain('Showing 4 of 3,893');
    // The size a column, the download a button at the row's end (Q-CUR-305), no menu (Q-CUR-201).
    const heads = [...pkg.querySelectorAll('thead th')].map((th) => text(th));
    expect(heads).toEqual(['Version', 'Size', 'Delivery', 'Cache', 'Actions']);
    expect(pkg.querySelector('button[aria-haspopup]')).toBeNull();
    // Per version: the switch beside its badge, the rule under it; a download at the row's end, Discard beside the state it ends.
    const sw = (version: string) => versionRow(root, version).querySelector<HTMLButtonElement>('td.delivery-cell button[role="switch"]')!;
    expect(sw('1.4.0').getAttribute('aria-checked')).toBe('false');
    expect(sw('1.4.0').getAttribute('aria-label')).toBe('Deliver gitlab-ai-provider 1.4.0');
    expect(sw('1.3.8').getAttribute('aria-checked')).toBe('true');
    expect(text(versionRow(root, '1.3.8').querySelector('td.delivery-cell .rule-line')!)).toBe('Rule: this version');
    const act = (version: string) => cacheActs(root, version);
    expect(act('1.4.0')).toEqual(['actions: Download for examination gitlab-ai-provider 1.4.0']);
    expect(act('1.3.9')).toEqual(['cache: Discard gitlab-ai-provider 1.3.9']);
    expect(act('1.3.8')).toEqual(['actions: Download into the cache gitlab-ai-provider 1.3.8']);
    expect(act('1.3.7')).toEqual([]);
    expect(text(versionRow(root, '1.3.7').querySelector('td.cache-cell')!)).toContain('Waiting');
    expect(text(versionRow(root, '1.4.0').querySelector('td.cache-cell .verdict-line')!)).toBe('No known vulnerability');
    expect(versionRow(root, '1.3.9').querySelector('td.cache-cell a')?.getAttribute('href')).toBe('/projects/web/packages/npm/gitlab-ai-provider@1.3.9');
    expect(text(sizeOf(root, '1.3.8'))).toBe('2.3 MiB');
    // npm's registry tells the unpacked size of a version (R-NPM-049): said as what it is, not as a size not told (R-UI-221).
    expect(text(sizeOf(root, '1.4.0'))).toBe('182.0 KiB unpacked');
    expect(text(sizeOf(root, '1.3.9'))).toContain('The upstream does not tell the size.');
    expect(requests.calls).toEqual([]);
    versionRow(root, '1.4.0').querySelector<HTMLButtonElement>('td.actions button')!.click();
    await settle(fixture);
    expect(downloads.calls).toContain('start web/npmjs version gitlab-ai-provider 1.4.0');
    // A version switched on: the server's answer stands in the row at once (R-UI-213).
    sw('1.4.0').click();
    await waitUntil(fixture, () => rules.calls.includes('switch gitlab-ai-provider@1.4.0 on'), 'the switch to be written');
    await settle(fixture);
    expect(sw('1.4.0').getAttribute('aria-checked')).toBe('true');
    // A refused write leaves the switch as it was.
    rules.switchError = new ApiError(403, { code: 'forbidden', detail: 'Not yours.' }, 'rid-9');
    sw('1.3.8').click();
    await settle(fixture);
    expect(rules.calls).toContain('switch gitlab-ai-provider@1.3.8 off');
    expect(sw('1.3.8').getAttribute('aria-checked')).toBe('true');
    rules.switchError = null;
    await expectAccessible(root);
  });

  it('R-CUR-024 the package switch asks Keep or Reset only where its versions have rules of their own', async () => {
    const { root, fixture, rules } = await open({
      manage: true,
      url: '/projects/web/repositories/npmjs/upstream?name=lodash',
      fake: (c) => {
        c.capsAnswer = catalogueCaps({ mode: 'onlyAllowed', maySetRules: true });
        c.packages['lodash'] = upstreamPackage({ delivery: NOT_ALLOWED, level: NOT_ALLOWED, inherited: NOT_ALLOWED, versionRules: { allow: 1, block: 2 } });
        c.packages['left-pad'] = upstreamPackage({ name: 'left-pad', delivery: NOT_ALLOWED, level: NOT_ALLOWED, inherited: NOT_ALLOWED, versionRules: { allow: 0, block: 0 } });
      },
    });
    const head = root.querySelector<HTMLElement>('[data-testid="upstream-package-switch"]')!;
    expect(text(head)).toContain('Not allowed');
    head.querySelector<HTMLButtonElement>('button[role="switch"]')!.click();
    await settle(fixture);
    const d = dialog();
    expect(text(d)).toContain('Allow every version of lodash?');
    expect(text(d)).toContain('3 versions have settings of their own: 1 allowed, 2 blocked. They are kept unless you reset them.');
    const reset = d.querySelector<HTMLInputElement>('input[type="checkbox"]')!;
    expect(reset.checked).toBe(false);
    reset.click();
    button(d, 'Allow').click();
    await waitUntil(fixture, () => rules.calls.includes('switch lodash on reset'), 'the switch with the reset');
    await settle(fixture);
    expect(head.querySelector('button[role="switch"]')!.getAttribute('aria-checked')).toBe('true');
    // Without version rules nothing is asked.
    const other = await open({ manage: true, url: '/projects/web/repositories/npmjs/upstream?name=left-pad', fake: (c) => {
      c.capsAnswer = catalogueCaps({ mode: 'onlyAllowed', maySetRules: true });
      c.packages['left-pad'] = upstreamPackage({ name: 'left-pad', delivery: NOT_ALLOWED, level: NOT_ALLOWED, inherited: NOT_ALLOWED, versionRules: { allow: 0, block: 0 } });
    } });
    other.root.querySelector<HTMLButtonElement>('[data-testid="upstream-package-switch"] button[role="switch"]')!.click();
    await waitUntil(other.fixture, () => other.rules.calls.includes('switch left-pad on'), 'the switch without a question');
    expect(document.querySelector('.quader-dialog')).toBeNull();
  });

  it('R-CUR-026 a package\'s allow takes a range: its line under the switch, a version outside with its badge and rule, Limit versions… with a refused bound kept at its field', async () => {
    const range = { fromVersion: '2.0.0', toVersion: '3.0.0', toInclusive: false };
    const ranged = { delivered: true, decidedBy: { kind: 'package' as const, subject: 'lodash', effect: 'allow' as const, range } };
    const outside = { delivered: false, reason: 'outsideRange' as const, decidedBy: { kind: 'package' as const, subject: 'lodash', effect: 'allow' as const, range } };
    const { root, fixture, rules } = await open({
      manage: true,
      url: '/projects/web/repositories/npmjs/upstream?name=lodash',
      fake: (c) => {
        c.capsAnswer = catalogueCaps({ maySetRules: true });
        c.packages['lodash'] = upstreamPackage({
          delivery: ranged,
          level: ranged,
          inherited: DELIVERED,
          versionRules: { allow: 0, block: 0 },
          versions: [
            upstreamVersion({ version: '3.0.0', delivery: outside }),
            upstreamVersion({ version: '2.10.0-canary.bfb9accdc', delivery: ranged }),
            upstreamVersion({ version: '1.0.0', delivery: outside }),
          ],
        });
      },
    });
    const head = root.querySelector<HTMLElement>('[data-testid="upstream-package-switch"]')!;
    const line = head.querySelector<HTMLElement>('[data-testid="upstream-package-range"]')!;
    expect(text(line.querySelector('.secondary')!)).toBe('Versions from 2.0.0 below 3.0.0');
    expect(text(button(line, 'Limit versions'))).toBe('Limit versions… lodash');
    // A version outside the range: its switch off, its own badge, and the package's range as the rule under it (Q-CUR-222).
    const row = versionRow(root, '3.0.0');
    expect(row.querySelector('td.delivery-cell button[role="switch"]')!.getAttribute('aria-checked')).toBe('false');
    expect(text(row.querySelector('td.delivery-cell')!)).toContain('Outside the range');
    expect(text(row.querySelector('td.delivery-cell .rule-line')!)).toBe("Rule: the package's range");
    expect(text(versionRow(root, '2.10.0-canary.bfb9accdc').querySelector('td.delivery-cell .rule-line')!)).toBe('Rule: the package');

    button(head, 'Limit versions').click();
    await settle(fixture);
    const d = dialog();
    expect(text(d.querySelector('h2')!)).toBe('Limit the versions of lodash');
    const from = d.querySelector<HTMLInputElement>('#range-from-version')!;
    const to = d.querySelector<HTMLInputElement>('#range-to-version')!;
    expect([from.value, to.value, d.querySelector<HTMLSelectElement>('select.to-inclusive')!.value]).toEqual(['2.0.0', '3.0.0', 'below']);
    expect([...d.querySelectorAll<HTMLOptionElement>('#range-versions option')].map((o) => o.value)).toEqual(['3.0.0', '2.10.0-canary.bfb9accdc', '1.0.0']);
    // A refused bound is said at its field; the values stay and the whole answer stands in the notice (R-UI-216).
    rules.switchError = new ApiError(
      422,
      {
        code: 'invalid_version',
        detail: 'fromVersion "latest" is no version the format npm orders.',
        errors: [{ pointer: '/range/fromVersion', code: 'invalid_value', reason: 'version', detail: 'fromVersion "latest" is no version the format npm orders.' }],
      },
      'rid-range',
    );
    from.value = 'latest';
    from.dispatchEvent(new Event('input'));
    button(d, 'Save').click();
    await settle(fixture);
    expect(rules.calls).toContain('switch lodash on range latest..3.0.0 below');
    expect(text(d.querySelector('#range-from-version-error')!)).toContain('This is no version of the format.');
    expect(from.value).toBe('latest');
    expect(text(d)).toContain('rid-range');
    // A valid range is saved through the package's switch, and the head shows the answer at once (R-UI-213).
    rules.switchError = null;
    from.value = '1.0.0';
    from.dispatchEvent(new Event('input'));
    to.value = '';
    to.dispatchEvent(new Event('input'));
    button(d, 'Save').click();
    await waitUntil(fixture, () => rules.calls.includes('switch lodash on range 1.0.0..'), 'the range to be written');
    await settle(fixture);
    expect(document.querySelector('.quader-dialog')).toBeNull();
    expect(text(head.querySelector('[data-testid="upstream-package-range"]')!)).toContain('Versions from 1.0.0');
    await expectAccessible(root);
  });

  it('R-CUR-026 a reader reads the range; an image says that latest lies outside it', async () => {
    const range = { fromVersion: '1.25.0', toVersion: null, toInclusive: true };
    const ranged = { delivered: true, decidedBy: { kind: 'package' as const, subject: 'library/nginx', effect: 'allow' as const, range } };
    const reader = await open({
      url: '/projects/web/repositories/npmjs/upstream?name=lodash',
      fake: (c) => {
        c.packages['lodash'] = upstreamPackage({ delivery: ranged });
      },
    });
    expect(text(reader.root.querySelector('[data-testid="upstream-package-range"]')!)).toBe('Versions from 1.25.0');
    expect(reader.root.querySelector('[data-testid="upstream-limit-versions"]')).toBeNull();
    const image = await open({
      manage: true,
      format: 'oci',
      url: '/projects/web/repositories/npmjs/upstream?name=library%2Fnginx',
      fake: (c) => {
        c.capsAnswer = catalogueCaps({ maySetRules: true, searchHint: 'dockerHub', levels: ['namespace'] });
        c.packages['library/nginx'] = upstreamPackage({
          name: 'library/nginx',
          tags: undefined,
          delivery: ranged,
          level: ranged,
          inherited: DELIVERED,
          versionRules: { allow: 0, block: 0 },
          versions: [upstreamVersion({ version: 'latest', delivery: { delivered: false, reason: 'outsideRange', decidedBy: ranged.decidedBy } })],
        });
      },
    });
    expect(text(image.root.querySelector('[data-testid="upstream-range-latest"]')!)).toContain('docker pull without a tag asks for latest');
    button(image.root.querySelector('[data-testid="upstream-package-switch"]')!, 'Limit versions').click();
    await settle(image.fixture);
    expect(text(dialog().querySelector('[data-testid="version-range-tags"]')!)).toContain('A tag that is no version, such as latest, lies outside every range');
  });

  it('R-CUR-018 R-CUR-009 an npm tag stands as a badge on the row of the version it names, and the filter finds a version by its tag', async () => {
    const { root, fixture, catalogue } = await open({
      manage: true,
      url: '/projects/web/repositories/npmjs/upstream?q=gitlab',
      fake: (c) => {
        c.hits = SEARCH_HITS;
        c.packages['gitlab-ai-provider'] = upstreamPackage({
          name: 'gitlab-ai-provider',
          delivery: NOT_ALLOWED,
          // Six tags: five on one version, one on a version past the first page.
          tags: { latest: '1.4.0', next: '2.0.0-rc.1', rc: '2.0.0-rc.1', canary: '2.0.0-rc.1', beta: '2.0.0-rc.1', 'eap-ai-hybridinference': '2.0.0-rc.1', 'lts-v0': '0.9.3' },
          versions: [upstreamVersion({ version: '2.0.0-rc.1', delivery: NOT_ALLOWED }), upstreamVersion({ version: '1.4.0', delivery: NOT_ALLOWED }), upstreamVersion({ version: '1.3.9' })],
          total: 259,
          done: false,
          nextCursor: 'more',
        });
        c.laterVersions['gitlab-ai-provider'] = [upstreamVersion({ version: '0.9.3' })];
      },
    });
    hitRow(root, 'gitlab-ai-provider').querySelector<HTMLButtonElement>('button[aria-expanded]')!.click();
    await settle(fixture);
    const pkg = root.querySelector<HTMLElement>('quader-upstream-package')!;
    // No run of every tag above the versions: each stands on its version's row, `latest` first, the others by name (Q-UI-1190).
    expect(pkg.querySelector('.package-tags')).toBeNull();
    const badges = (version: string) => [...versionRow(root, version).querySelectorAll<HTMLElement>('th .dist-tag')];
    expect(badges('1.4.0').map((b) => text(b))).toEqual(['latest']);
    expect(badges('1.3.9')).toEqual([]);
    // Five tags on one version: three badges and "+2 more", whose tooltip names the others (Q-UI-1191).
    expect(badges('2.0.0-rc.1').map((b) => text(b))).toEqual(['beta', 'canary', 'eap-ai-hybridinference']);
    const more = versionRow(root, '2.0.0-rc.1').querySelector<HTMLElement>('th .more')!;
    expect(text(more)).toBe('+2 more');
    expect(describedBy(more)).toBe('Further npm tags of this version: next, rc');
    // A badge says what it is to a pointer and to assistive technology: the tooltip describes it, and it takes the focus.
    const latest = badges('1.4.0')[0]!;
    expect(latest.getAttribute('tabindex')).toBe('0');
    expect(latest.querySelector('[translate="no"]')).not.toBeNull();
    expect(describedBy(latest)).toBe('npm tag “latest”: npm install gitlab-ai-provider@latest installs this version.');
    // The filter finds a version by its tag's name, also one past the first page (Q-CUR-182).
    expect(text(pkg.querySelector('label[for="vf-gitlab-ai-provider"]')!)).toBe('Filter versions and npm tags');
    const field = pkg.querySelector<HTMLInputElement>('#vf-gitlab-ai-provider')!;
    field.value = 'lts';
    field.dispatchEvent(new Event('input'));
    await waitUntil(fixture, () => catalogue.calls.includes('package gitlab-ai-provider lts'), 'the filter to ask the upstream');
    await settle(fixture);
    expect([...pkg.querySelectorAll('tbody th .version')].map((v) => text(v))).toEqual(['0.9.3']);
    expect(badges('0.9.3').map((b) => text(b))).toEqual(['lts-v0']);
    await expectAccessible(root);
  });

  it('R-PYPI-021 a version the upstream yanked carries the mark Yanked of every list, not a word of its own', async () => {
    const { root, fixture } = await open({
      manage: true,
      url: '/projects/web/repositories/npmjs/upstream?q=gitlab',
      fake: (c) => {
        c.hits = SEARCH_HITS;
        c.packages['gitlab-ai-provider'] = upstreamPackage({
          name: 'gitlab-ai-provider',
          versions: [upstreamVersion({ version: '1.4.0', flags: ['yanked'] }), upstreamVersion({ version: '1.3.9' })],
        });
      },
    });
    hitRow(root, 'gitlab-ai-provider').querySelector<HTMLButtonElement>('button[aria-expanded]')!.click();
    await settle(fixture);
    expect(text(versionRow(root, '1.4.0').querySelector('[data-testid="yanked-mark"]')!)).toContain('Yanked');
    expect(versionRow(root, '1.3.9').querySelector('[data-testid="yanked-mark"]')).toBeNull();
  });

  it('R-OLL-016 a cloud model of Ollama carries its badge and says that nothing is downloaded in place of a size', async () => {
    const { root, fixture } = await open({
      manage: true,
      url: '/projects/web/repositories/npmjs/upstream?q=gitlab',
      fake: (c) => {
        c.hits = SEARCH_HITS;
        c.packages['gitlab-ai-provider'] = upstreamPackage({
          name: 'gitlab-ai-provider',
          versions: [upstreamVersion({ version: 'cloud', flags: ['cloud'], size: null }), upstreamVersion({ version: 'latest', size: 2_019_393_798 })],
        });
      },
    });
    hitRow(root, 'gitlab-ai-provider').querySelector<HTMLButtonElement>('button[aria-expanded]')!.click();
    await settle(fixture);
    const cloud = versionRow(root, 'cloud');
    expect(text(cloud.querySelector('.version-line .badge')!)).toBe('Cloud model');
    expect(text(cloud.querySelector('th .facts-line')!)).toContain('Runs at the provider, nothing to download');
    expect(sizeOf(root, 'cloud').querySelector('quader-no-value')).not.toBeNull();
    expect(text(sizeOf(root, 'latest'))).toBe('1.9 GiB');
    await expectAccessible(root);
  });

  it('R-OLL-016 a tag Quader does not accept says so with the reason on demand and offers no download', async () => {
    const reason = 'The upstream served a manifest the registry does not accept (MANIFEST_INVALID): a model names more than 10000 layers.';
    const { root, fixture } = await open({
      manage: true,
      url: '/projects/web/repositories/npmjs/upstream?q=gitlab',
      fake: (c) => {
        c.hits = SEARCH_HITS;
        c.packages['gitlab-ai-provider'] = upstreamPackage({
          name: 'gitlab-ai-provider',
          versions: [upstreamVersion({ version: 'big', size: null, refused: reason }), upstreamVersion({ version: 'latest' })],
        });
      },
    });
    hitRow(root, 'gitlab-ai-provider').querySelector<HTMLButtonElement>('button[aria-expanded]')!.click();
    await settle(fixture);
    const big = versionRow(root, 'big');
    expect(text(big.querySelector('th .facts-line')!)).toContain('Quader does not accept this version');
    expect(cacheActs(root, 'big')).toEqual([]);
    expect(big.querySelector('quader-technical-details')).not.toBeNull();
    expect(versionRow(root, 'latest').querySelector('quader-technical-details')).toBeNull();
    await expectAccessible(root);
  });

  it('R-OLL-016 a cloud model offers no download into the cache: its Cache column says Not stored alone, also where it is not delivered', async () => {
    const { root, fixture } = await open({
      manage: true,
      url: '/projects/web/repositories/npmjs/upstream?q=gitlab',
      fake: (c) => {
        c.hits = SEARCH_HITS;
        c.packages['gitlab-ai-provider'] = upstreamPackage({
          name: 'gitlab-ai-provider',
          versions: [
            upstreamVersion({ version: 'cloud', flags: ['cloud'], size: null }),
            upstreamVersion({ version: 'next-cloud', flags: ['cloud'], size: null, delivery: NOT_ALLOWED }),
            upstreamVersion({ version: 'latest', size: 2_019_393_798 }),
          ],
        });
      },
    });
    hitRow(root, 'gitlab-ai-provider').querySelector<HTMLButtonElement>('button[aria-expanded]')!.click();
    await settle(fixture);
    const act = (version: string) => cacheActs(root, version);
    // "Runs at the provider, nothing to download" beside a Download would contradict itself; a client's pull still fetches the stub.
    expect(act('cloud')).toEqual([]);
    expect(act('next-cloud')).toEqual([]);
    expect(text(versionRow(root, 'cloud').querySelector('td.cache-cell .state-line')!)).toBe('Not stored');
    expect(act('latest')).toEqual(['actions: Download into the cache gitlab-ai-provider latest']);
    await expectAccessible(root);
  });

  it('R-OLL-016 the tags of a model say their formats, what a client pulls, what the cache stores, and the facts all share once', async () => {
    const GiB = 1024 ** 3;
    const shared = { contextWindow: '128K', size: null };
    const { root, fixture } = await open({
      manage: true,
      url: '/projects/web/repositories/npmjs/upstream?q=gitlab',
      fake: (c) => {
        c.hits = SEARCH_HITS;
        c.packages['gitlab-ai-provider'] = upstreamPackage({
          name: 'gitlab-ai-provider',
          versions: [
            upstreamVersion({ ...shared, version: 'latest', size: 35.3 * GiB, builds: [{ format: 'gguf', size: 18.2 * GiB }, { format: 'mlx', size: 17.1 * GiB }], inputs: ['text', 'image'] }),
            upstreamVersion({ ...shared, version: '30b-nvfp4', sizeApprox: 17 * GiB, builds: [{ format: 'mlx' }], inputs: ['text'] }),
            upstreamVersion({ ...shared, version: '30b-q8_0', inputs: ['text'] }),
          ],
        });
      },
    });
    hitRow(root, 'gitlab-ai-provider').querySelector<HTMLButtonElement>('button[aria-expanded]')!.click();
    await settle(fixture);
    const badges = (version: string) => [...versionRow(root, version).querySelectorAll('.version-line .badge')].map((b) => text(b));
    expect(badges('latest')).toEqual(['GGUF', 'MLX']);
    expect(badges('30b-nvfp4')).toEqual(['MLX']);
    // A missing mark is not a format: nothing is claimed.
    expect(badges('30b-q8_0')).toEqual([]);
    expect(text(sizeOf(root, 'latest'))).toBe('17.1 – 18.2 GiB together 35.3 GiB');
    expect(text(sizeOf(root, '30b-nvfp4'))).toBe('about 17 GiB');
    expect(text(root.querySelector('[data-testid="upstream-model-facts"]')!)).toBe('Context window 128K tokens');
    expect(text(versionRow(root, 'latest').querySelector('th .platforms-line')!)).toBe('Inputs: text, images');
    await expectAccessible(root);
  });

  it('R-CUR-024 R-UI-299 a version whose download failed says why in a sentence, Details opens its row and the download is offered again', async () => {
    const { root, fixture } = await open({
      manage: true,
      url: '/projects/web/repositories/npmjs/upstream?q=gitlab',
      fake: (c) => {
        c.hits = SEARCH_HITS;
        c.packages['gitlab-ai-provider'] = upstreamPackage({
          name: 'gitlab-ai-provider',
          versions: [upstreamVersion({ version: '1.4.0', failed: { id: 'f-1', at: '2026-12-20T10:00:00Z', failure: downloadFailure({ class: 'upstream_error', code: 'upstream_error', status: 503, address: null, addressWithheld: true, upstreamName: 'npmjs.org' }) } })],
        });
      },
    });
    hitRow(root, 'gitlab-ai-provider').querySelector<HTMLButtonElement>('button[aria-expanded]')!.click();
    await settle(fixture);
    const cell = versionRow(root, '1.4.0').querySelector('td.cache-cell')!;
    expect(text(cell.querySelector('.bad')!)).toContain('Failed');
    const line = cell.querySelector('[data-testid="upstream-version-why"]')!;
    // Q-CUR-331: the sentence the tab Downloads says of the row, from the same facts: the status, and the preset's name for the host.
    expect(text(line.querySelector('quader-value-text')!)).toBe('npmjs.org answered 503 Service Unavailable, an error of its own. A later attempt may succeed.');
    const details = line.querySelector('a.why')!;
    expect(text(details)).toBe('Details gitlab-ai-provider 1.4.0');
    expect(details.getAttribute('href')).toBe('/projects/web/repositories/npmjs/downloads?name=gitlab-ai-provider&row=f-1');
    expect(cacheActs(root, '1.4.0')).toEqual(['actions: Download into the cache gitlab-ai-provider 1.4.0']);
  });

  it('R-CUR-018 the package state is said once:opened in a row only the rule the row does not name, looked up by name the badge too', async () => {
    const allowed = { delivered: true, decidedBy: { kind: 'section' as const, subject: '@gitlab/*', effect: 'allow' as const } };
    const { root, fixture } = await open({
      manage: true,
      url: '/projects/web/repositories/npmjs/upstream?q=gitlab',
      fake: (c) => {
        c.hits = SEARCH_HITS;
        c.packages['@gitlab/ui'] = upstreamPackage({ name: '@gitlab/ui', delivery: allowed, level: allowed, tags: {} });
        c.packages['gitlab-ai-provider'] = upstreamPackage({ name: 'gitlab-ai-provider', delivery: NOT_ALLOWED, level: NOT_ALLOWED, tags: {} });
      },
    });
    for (const name of ['@gitlab/ui', 'gitlab-ai-provider']) hitRow(root, name).querySelector<HTMLButtonElement>('button[aria-expanded]')!.click();
    await settle(fixture);
    const [ui, provider] = [...root.querySelectorAll<HTMLElement>('quader-upstream-package')];
    // The row's column State shows "Allowed" and "Not allowed": the opened part repeats neither badge.
    expect(text(hitRow(root, '@gitlab/ui'))).toContain('Allowed');
    expect(ui!.querySelector('[data-testid="upstream-package-badge"]')).toBeNull();
    expect(text(ui!.querySelector('[data-testid="upstream-package-rule"]')!)).toBe('Rule: @gitlab/*');
    expect(provider!.querySelector('.package-state')).toBeNull();
    // Without tags the field is the versions' filter alone.
    expect(text(provider!.querySelector('label.field-label')!)).toBe('Filter versions');
    // A lookup by name has no row above it: the badge and the rule stand in its head.
    const lookup = await open({ manage: true, url: '/projects/web/repositories/npmjs/upstream?name=lodash', fake: (c) => (c.packages['lodash'] = upstreamPackage({ delivery: allowed, level: allowed })) });
    const head = lookup.root.querySelector<HTMLElement>('[data-testid="upstream-lookup"] [data-testid="upstream-package-switch"]')!;
    expect(text(head.querySelector('[data-testid="upstream-package-badge"]')!)).toContain('Allowed');
    expect(text(head.querySelector('[data-testid="upstream-package-rule"]')!)).toBe('Rule: @gitlab/*');
    // A reader's lookup has the badge and the rule in its head, without a switch.
    const reader = await open({ url: '/projects/web/repositories/npmjs/upstream?name=lodash', fake: (c) => (c.packages['lodash'] = upstreamPackage({ delivery: allowed })) });
    const badge = reader.root.querySelector<HTMLElement>('[data-testid="upstream-lookup"] [data-testid="upstream-package-badge"]')!;
    expect(text(badge.querySelector('.badge')!)).toContain('Allowed');
    expect(text(badge.querySelector('.muted')!)).toBe('Rule: @gitlab/*');
    expect(reader.root.querySelector('button[role="switch"]')).toBeNull();
  });

  it('R-CUR-010 Download every version opens the preview of the bulk; a lowered bound is previewed again and the bulk started with it', async () => {
    const { root, fixture, downloads } = await open({ manage: true, url: '/projects/web/repositories/npmjs/upstream?name=lodash' });
    button(root.querySelector('quader-upstream-package')!, 'Download every version').click();
    await settle(fixture);
    const d = dialog();
    expect(text(d)).toContain('Every version of lodash');
    expect(text(d)).toContain('Size of 3 versions not told by the upstream; the bound of 100.0 GiB stops the download when it is reached.');
    expect(downloads.previews.at(-1)).toEqual({ level: 'package', name: 'lodash' });
    const versions = d.querySelector<HTMLInputElement>('#preview-max-versions')!;
    versions.value = '2';
    versions.dispatchEvent(new Event('change'));
    await settle(fixture);
    expect(downloads.previews.at(-1)).toEqual({ level: 'package', name: 'lodash', maxVersions: 2 });
    const status = vi.spyOn(TestBed.inject(Notifier), 'status');
    button(d, 'Start download').click();
    await settle(fixture);
    expect(downloads.starts.at(-1)).toEqual({ level: 'package', name: 'lodash', maxVersions: 2 });
    await waitUntil(fixture, () => !document.querySelector('.quader-dialog'), 'the preview to close');
    // The bulk has no row yet: the notice says that it reads the versions first and leads to the bulk itself (Q-CUR-168).
    await waitUntil(fixture, () => status.mock.calls.length > 0, 'the notice of the start');
    const [words, action] = status.mock.calls.at(-1)!;
    expect(words).toBe('The bulk download has started; Quader reads its versions first, then queues them.');
    expect(action?.label).toBe('Show bulk download');
    action!.run();
    await settle(fixture);
    expect(TestBed.inject(Router).url).toBe(`/projects/web/repositories/npmjs/downloads?bulk=${downloads.bulks.at(-1)!.id}`);
  });

  it("R-UI-299 R-CUR-036 a preview whose upstream could not be read says why in the queue's words and shows the request's stages beside its request ID", async () => {
    const { root, fixture, downloads } = await open({ manage: true, url: '/projects/web/repositories/npmjs/upstream?name=lodash' });
    const failure = downloadFailure({
      class: 'upstream_error',
      step: 'status',
      code: 'upstream_error',
      file: null,
      address: 'https://registry.npmjs.org/lodash',
      status: 502,
      excerpt: '<html><body><h1>502 Bad Gateway</h1></body></html>',
      exchanges: [{ role: 'plan', method: 'GET', address: 'https://registry.npmjs.org/lodash', status: 502, contentType: 'text/html', received: 52, expected: null, ms: 1204, answeredHost: null }],
      attempt: 0,
    });
    downloads.previewError = () =>
      new ApiError(502, { code: 'upstream_error', detail: 'The upstream registry.npmjs.org answered with an error (status 502).', failure }, 'rid-502');
    button(root.querySelector('quader-upstream-package')!, 'Download every version').click();
    await settle(fixture);
    const notice = dialog().querySelector<HTMLElement>('[data-testid="error-notice"]')!;
    expect(text(notice.querySelector('.text')!)).toBe('registry.npmjs.org answered 502 Bad Gateway, an error of its own. A later attempt may succeed.');
    // The request's stages stand under the notice, in the dialog's text colour.
    const stages = [...dialog().querySelectorAll('[data-testid="preview-stages"] li.stage')];
    expect(notice.querySelector('[data-testid="preview-stages"]')).toBeNull();
    expect(stages.map((s) => s.getAttribute('data-stage'))).toEqual(['connection', 'answer', 'content']);
    expect(stages[1]!.className).toContain('state-failed');
    expect(text(notice)).toContain('rid-502');
    // The failure is shown as stages, not again as a raw member under Technical details.
    expect(notice.textContent).not.toContain('"exchanges"');
    expect(button(dialog(), 'Start download').disabled).toBe(true);
    await expectAccessible(dialog());
  });

  it('R-CUR-010 a rounded size of the upstream makes the whole size of the preview "about"', async () => {
    const { root, fixture, downloads } = await open({ manage: true, url: '/projects/web/repositories/npmjs/upstream?name=lodash' });
    downloads.previewAnswer = { ...downloads.previewAnswer, bytes: 2 ** 30, bytesApprox: 19e9, sizeUnknown: 0, note: null };
    button(root.querySelector('quader-upstream-package')!, 'Download every version').click();
    await settle(fixture);
    const size = [...dialog().querySelectorAll('[data-testid="download-preview"] dt')].find((e) => text(e) === 'Size')!.nextElementSibling!;
    expect(text(size)).toBe('about 19 GiB');
  });

  it('R-CUR-010 the preview takes a range of versions: the opened package\'s versions offered, a refused bound said at its field, the bulk started with the range', async () => {
    const { root, fixture, downloads } = await open({ manage: true, url: '/projects/web/repositories/npmjs/upstream?name=lodash' });
    downloads.previewError = (r) =>
      r.fromVersion === 'latest'
        ? new ApiError(
            422,
            {
              code: 'invalid_version',
              detail: 'fromVersion "latest" is no version the format npm orders.',
              errors: [{ pointer: '/fromVersion', code: 'invalid_value', reason: 'version', detail: 'fromVersion "latest" is no version the format npm orders.' }],
            },
            'rid-422',
          )
        : null;
    button(root.querySelector('quader-upstream-package')!, 'Download every version').click();
    await settle(fixture);
    const d = dialog();
    // The versions the opened package lists are the fields' suggestions; an empty field is no bound and says which end it leaves open.
    expect([...d.querySelectorAll<HTMLOptionElement>('#preview-versions option')].map((o) => o.value)).toEqual(['4.17.21', '4.17.20']);
    const from = d.querySelector<HTMLInputElement>('#preview-from-version')!;
    const to = d.querySelector<HTMLInputElement>('#preview-to-version')!;
    expect(from.placeholder).toBe('The oldest');
    expect(to.placeholder).toBe('The newest');
    expect(from.getAttribute('list')).toBe('preview-versions');
    // A bound the server refuses is said at its field; the whole answer stays in the notice, and the start waits for a valid preview.
    from.value = 'latest';
    from.dispatchEvent(new Event('change'));
    await settle(fixture);
    expect(text(d.querySelector('#preview-from-version-error')!)).toContain('This is no version of the format.');
    expect(from.getAttribute('aria-invalid')).toBe('true');
    expect(text(d)).toContain('rid-422');
    expect(button(d, 'Start download').disabled).toBe(true);
    // Any version may be typed, listed or not; "below" leaves the upper version out. Each change is previewed again.
    from.value = ' 4.0.0 ';
    from.dispatchEvent(new Event('change'));
    to.value = '4.17.21';
    to.dispatchEvent(new Event('change'));
    await settle(fixture);
    const inclusive = d.querySelector<HTMLSelectElement>('select.to-inclusive')!;
    inclusive.value = 'below';
    inclusive.dispatchEvent(new Event('change'));
    await settle(fixture);
    expect(d.querySelector('#preview-from-version-error')).toBeNull();
    expect(downloads.previews.at(-1)).toEqual({ level: 'package', name: 'lodash', fromVersion: '4.0.0', toVersion: '4.17.21', toInclusive: false });
    button(d, 'Start download').click();
    await settle(fixture);
    expect(downloads.starts.at(-1)).toEqual({ level: 'package', name: 'lodash', fromVersion: '4.0.0', toVersion: '4.17.21', toInclusive: false });
    await expectAccessible(root);
  });

  it('R-CUR-010 a new download leaves pre-releases out by the server\'s default and says how many; a zero of pre-releases alone is explained, and the box takes them in', async () => {
    const { root, fixture, downloads } = await open({ manage: true, url: '/projects/web/repositories/npmjs/upstream?name=lodash' });
    downloads.previewAnswer = { ...downloads.previewAnswer, versions: 0, bytes: 0, sizeUnknown: 0, stored: 0, prereleases: 12 };
    button(root.querySelector('quader-upstream-package')!, 'Download every version').click();
    await settle(fixture);
    const d = dialog();
    const box = d.querySelector<HTMLInputElement>('.bounds input[type="checkbox"]')!;
    expect(box.checked).toBe(false);
    // The default is the server's alone: the request names none.
    expect(downloads.previews.at(-1)).toEqual({ level: 'package', name: 'lodash' });
    const left = d.querySelector('[data-testid="download-prereleases-left-out"]')!;
    expect(text(left)).toBe('Leaves out 12 pre-releases.');
    expect(box.getAttribute('aria-describedby')).toBe(left.id);
    expect(text(d.querySelector('[data-testid="download-only-prereleases"]')!)).toBe('Only pre-releases lie within these bounds. Tick Include pre-releases to download them.');
    await expectAccessible(root);
    downloads.previewAnswer = { ...downloads.previewAnswer, versions: 12, sizeUnknown: 12, bytes: null, prereleases: 0 };
    box.click();
    await settle(fixture);
    expect(downloads.previews.at(-1)).toEqual({ level: 'package', name: 'lodash', includePrereleases: true });
    expect(d.querySelector('[data-testid="download-prereleases-left-out"]')).toBeNull();
    expect(d.querySelector('[data-testid="download-only-prereleases"]')).toBeNull();
  });

  it('R-CUR-027 the preview offers Once and Keep in sync: a sync counts its first run, says the interval and that it stores only what is delivered', async () => {
    const { root, fixture, downloads } = await open({ manage: true, url: '/projects/web/repositories/npmjs/upstream?name=lodash' });
    downloads.previewAnswer = { ...downloads.previewAnswer, notDelivered: 1, sync: { versions: 2, delivered: true, intervalSeconds: 21_600, paused: false, existing: null, listedAtLookup: false } };
    button(root.querySelector('quader-upstream-package')!, 'Download every version').click();
    await settle(fixture);
    const d = dialog();
    const once = d.querySelector<HTMLInputElement>('input[name="download-mode"][value="once"]')!;
    const sync = d.querySelector<HTMLInputElement>('input[name="download-mode"][value="sync"]')!;
    expect(once.checked).toBe(true);
    expect(text(d)).not.toContain('First run');
    expect(text(d)).toContain('Fetched for examination');
    sync.click();
    await settle(fixture);
    expect(text(d)).toContain('First run');
    expect(text(d.querySelector('[data-testid="download-preview"] dd')!)).toContain('2');
    expect(text(d)).toContain('Left out: a sync stores only what the rules deliver.');
    expect(text(d.querySelector('[data-testid="download-sync-note"]')!)).toBe(
      'Quader downloads what is new every 6 hours, the interval of this repository. A sync stores only what the rules deliver and removes nothing.',
    );
    const status = vi.spyOn(TestBed.inject(Notifier), 'status');
    button(d, 'Keep in sync').click();
    await settle(fixture);
    expect(downloads.calls).toContain('sync web/npmjs package lodash');
    await waitUntil(fixture, () => status.mock.calls.length > 0, 'the notice of the sync');
    expect(status.mock.calls.at(-1)![0]).toBe('Kept in sync: the first run has started, and the tab Downloads lists the sync.');
    await expectAccessible(root);
  });

  it('R-OLL-016 the sync of a model whose tags only a lookup lists says that new tags are found when someone looks it up', async () => {
    const { root, fixture, downloads } = await open({ manage: true, url: '/projects/web/repositories/npmjs/upstream?name=lodash' });
    downloads.previewAnswer = { ...downloads.previewAnswer, sync: { versions: 2, delivered: true, intervalSeconds: 21_600, paused: false, existing: null, listedAtLookup: true } };
    button(root.querySelector('quader-upstream-package')!, 'Download every version').click();
    await settle(fixture);
    const d = dialog();
    d.querySelector<HTMLInputElement>('input[name="download-mode"][value="sync"]')!.click();
    await settle(fixture);
    expect(text(d.querySelector('[data-testid="download-sync-note"]')!)).toBe(
      'Quader downloads what is new every 6 hours, the interval of this repository. A sync stores only what the rules deliver and removes nothing. ' +
        'New tags are found when someone looks the model up.',
    );
  });

  it('R-CUR-027 a package the rules do not deliver, or one kept in sync already, is said instead of being set up', async () => {
    const { root, fixture, downloads } = await open({ manage: true, url: '/projects/web/repositories/npmjs/upstream?name=lodash' });
    downloads.previewAnswer = { ...downloads.previewAnswer, sync: { versions: 0, delivered: false, intervalSeconds: 3600, paused: false, existing: null, listedAtLookup: false } };
    button(root.querySelector('quader-upstream-package')!, 'Download every version').click();
    await settle(fixture);
    let d = dialog();
    d.querySelector<HTMLInputElement>('input[name="download-mode"][value="sync"]')!.click();
    await settle(fixture);
    expect(text(d.querySelector('[data-testid="download-sync-undelivered"]')!)).toContain('so a sync would store nothing');
    expect(button(d, 'Keep in sync').disabled).toBe(true);
    // Once stays open for an examination: a bulk stores what the rules do not deliver for examination (R-CUR-014).
    d.querySelector<HTMLInputElement>('input[name="download-mode"][value="once"]')!.click();
    await settle(fixture);
    expect(button(d, 'Start download').disabled).toBe(false);
    button(d, 'Cancel').click();
    await waitUntil(fixture, () => !document.querySelector('.quader-dialog'), 'the preview to close');
    downloads.previewAnswer = { ...downloads.previewAnswer, sync: { versions: 0, delivered: true, intervalSeconds: 3600, paused: false, existing: 'sync-1', listedAtLookup: false } };
    button(root.querySelector('quader-upstream-package')!, 'Download every version').click();
    await settle(fixture);
    d = dialog();
    d.querySelector<HTMLInputElement>('input[name="download-mode"][value="sync"]')!.click();
    await settle(fixture);
    expect(text(d.querySelector('[data-testid="download-sync-existing"]')!)).toContain('This is kept in sync already.');
    expect(button(d, 'Keep in sync').disabled).toBe(true);
  });

  it('R-CUR-018 R-CUR-009 R-CUR-015 a reader in mode onlyAllowed reads the withheld hits, its own requests without their examination, and requests a version; no rules, no bulk', async () => {
    const { root, fixture, requests } = await open({
      manage: false,
      url: '/projects/web/repositories/npmjs/upstream?q=gitlab',
      fake: (c, reqs) => {
        c.capsAnswer = catalogueCaps({ mode: 'onlyAllowed', maySetRules: false, openRequests: null });
        c.hits = [SEARCH_HITS[0]!];
        c.withheld = 14;
        c.packages['@gitlab/ui'] = upstreamPackage({ name: '@gitlab/ui', delivery: NOT_ALLOWED, versions: [upstreamVersion({ version: '124.0.3', delivery: NOT_ALLOWED })] });
        reqs.requests = [
          deliveryRequest({ id: 'mine-1', name: 'axios', version: '0.21.1', askers: [{ id: '00000000-0000-0000-0000-000000000001', name: 'Alice', note: null, askedAt: '2026-11-24T07:00:00Z' }], refusals: 0 }),
          deliveryRequest({ id: 'mine-2', name: 'left-pad', state: 'declined', declineReason: 'Use padStart.', refusals: 0, examined: [] }),
        ];
      },
    });
    expect(text(root.querySelector('[data-testid="upstream-withheld"]')!)).toBe(
      '14 hits are not allowed in this repository; look a package up by its exact name to ask for it.',
    );
    expect(root.querySelector('[data-testid="upstream-rules"]')).toBeNull();
    expect(requests.listCalls.at(-1)).toEqual({ mine: true });
    const panel = root.querySelector<HTMLElement>('[data-testid="upstream-requests"]')!;
    expect(text(panel)).toContain('Your requests 2');
    // An open request reads one plain line and nothing of an examination, which only those who decide see (R-CUR-015); the panel
    // shows none even where an answer carried one.
    expect(text(panel.querySelector('[data-testid="request-waiting"]')!)).toBe('Waiting for a decision');
    expect(text(panel)).not.toContain('xamin');
    expect(text(panel)).toContain('left-pad every version Declined');
    expect(text(panel)).toContain('Declined: Use padStart.');
    expect(button(panel, 'Withdraw')).toBeDefined();
    hitRow(root, '@gitlab/ui').querySelector<HTMLButtonElement>('button[aria-expanded]')!.click();
    await settle(fixture);
    const pkg = root.querySelector<HTMLElement>('quader-upstream-package')!;
    expect(pkg.querySelector('[data-testid="upstream-download-every"]')).toBeNull();
    expect(button(pkg, 'Request every version')).toBeDefined();
    // A reader has no switch: the badge, and Request in the delivery's cell (R-CUR-024).
    expect(versionRow(root, '124.0.3').querySelector('button[role="switch"]')).toBeNull();
    expect(pkg.querySelector('[data-testid="upstream-package-switch"]')).toBeNull();
    const one = versionRow(root, '124.0.3').querySelector<HTMLButtonElement>('td.delivery-cell button')!;
    expect(text(one)).toBe('Request @gitlab/ui 124.0.3');
    one.click();
    await settle(fixture);
    const d = dialog();
    expect(text(d)).toContain('Request @gitlab/ui 124.0.3');
    const note = d.querySelector<HTMLTextAreaElement>('textarea')!;
    note.value = 'For the design system.';
    note.dispatchEvent(new Event('input'));
    button(d, 'Send request').click();
    await settle(fixture);
    expect(requests.calls).toContain('ask @gitlab/ui 124.0.3 "For the design system."');
    await expectAccessible(root);
  });

  it('R-CUR-009 R-CUR-015 who may not download the package is offered no Request and no Download into the cache, and nothing stands in their place', async () => {
    const at = async (mayDownload: boolean) => {
      const { root } = await open({
        manage: false,
        url: '/projects/web/repositories/npmjs/upstream?name=lodash',
        fake: (c) => {
          c.capsAnswer = catalogueCaps({ mode: 'onlyAllowed', maySetRules: false, openRequests: null });
          c.packages['lodash'] = upstreamPackage({ delivery: NOT_ALLOWED, mayDownload, versions: [upstreamVersion(), upstreamVersion({ version: '4.17.20', delivery: NOT_ALLOWED })] });
        },
      });
      return [...root.querySelectorAll('quader-upstream-package button')].map((b) => b.getAttribute('aria-label') ?? text(b)).filter((l) => /^(Request|Download)/.test(l));
    };
    expect(await at(true)).toEqual(['Request every version', 'Download into the cache lodash 4.17.21', 'Request lodash 4.17.20']);
    expect(await at(false)).toEqual([]);
  });

  it('R-CUR-009 a search cut by the window of an upstream that counts no hits says how far it reaches, and a whole one says nothing', async () => {
    const at = (cut: boolean) => (c: FakeUpstreamCatalogueApi) => {
      c.hits = [upstreamHit({ name: 'http' })];
      c.capsAnswer = { ...c.capsAnswer, searchWindow: 10 };
      c.searchCut = cut;
    };
    const cut = await open({ url: '/projects/web/repositories/npmjs/upstream?q=http', fake: at(true) });
    expect(text(cut.root.querySelector('.list-facts')!)).toBe('The upstream shows at most the first 10 hits.');
    const whole = await open({ url: '/projects/web/repositories/npmjs/upstream?q=http', fake: at(false) });
    expect(text(whole.root.querySelector('.list-facts')!)).toBe('1 hit');
  });

  it('R-CUR-008 R-CUR-009 a search, a level and a lookup the guard kept from the upstream say so; a reader looks up a package not allowed and may request it', async () => {
    const search = await open({ url: '/projects/web/repositories/npmjs/upstream?q=acme', fake: (c) => (c.searchNote = 'guarded') });
    expect(text(search.root.querySelector('[data-testid="upstream-guarded"]')!)).toBe(
      'The search was not sent to the upstream: a word of it names what this repository keeps away from its upstream.',
    );
    expect(text(search.root)).toContain('Nothing was searched.');
    expect(text(search.root)).not.toContain('No package of the upstream matches');
    expect(search.root.querySelector('.list-facts.muted'), 'a hit count of a search not sent').toBeNull();

    const level = await open({
      url: '/projects/web/repositories/npmjs/upstream?level=%40acme',
      fake: (c) => {
        c.levels['@acme'] = { levels: [], unread: [], packages: [upstreamHit({ name: '@acme/held' })], total: 1, nextCursor: null, done: true, note: 'guarded', withheld: null, unknown: null };
      },
    });
    expect(text(level.root.querySelector('[data-testid="upstream-guarded"]')!)).toBe(
      'This level was not asked of the upstream: it names what this repository keeps away from its upstream. The list shows what the repository holds of it.',
    );
    expect(hitRow(level.root, '@acme/held')).toBeDefined();

    const held = await open({
      url: '/projects/web/repositories/npmjs/upstream?name=%40acme%2Fsecret',
      fake: (c) => (c.packages['@acme/secret'] = upstreamPackage({ name: '@acme/secret', description: '', tags: {}, versions: [], total: null, note: 'guarded' })),
    });
    expect(text(held.root.querySelector('[data-testid="upstream-package-note"]')!)).toBe(
      'This name was not looked up at the upstream, because this repository keeps it away from its upstream. The versions are those the repository holds.',
    );
    expect(text(held.root)).toContain('This repository holds no version of this package.');

    // A list the repository holds a part of says that it is a part (Q-NUGET-42900).
    const part = await open({
      url: '/projects/web/repositories/npmjs/upstream?name=%40acme%2Fsecret',
      fake: (c) => (c.packages['@acme/secret'] = upstreamPackage({ name: '@acme/secret', note: 'guardedPart' })),
    });
    expect(text(part.root.querySelector('[data-testid="upstream-package-note"]')!)).toBe(
      'This name was not looked up at the upstream, because this repository keeps it away from its upstream. The repository holds only part of the version list; the versions are those of that part.',
    );

    const reader = await open({
      manage: false,
      url: '/projects/web/repositories/npmjs/upstream?name=internal-tool',
      fake: (c) => {
        c.capsAnswer = catalogueCaps({ mode: 'onlyAllowed', maySetRules: false, openRequests: null });
        c.packages['internal-tool'] = upstreamPackage({ name: 'internal-tool', description: '', tags: {}, delivery: NOT_ALLOWED, versions: [], total: null, note: 'notAllowed' });
      },
    });
    const pkg = reader.root.querySelector<HTMLElement>('quader-upstream-package')!;
    expect(text(pkg.querySelector('[data-testid="upstream-package-note"]')!)).toBe(
      'This package is not allowed in this repository. Its versions at the upstream are shown to those who decide what it delivers; you can request it.',
    );
    expect(pkg.querySelector('quader-data-table')).toBeNull();
    expect(button(pkg, 'Request every version')).toBeDefined();
    await expectAccessible(reader.root);
  });

  it('R-CUR-007 R-CUR-018 an upstream without a search offers the lookup by name and says why; the refusal link ?name= opens the package', async () => {
    const { root, catalogue } = await open({
      format: 'oci',
      url: '/projects/web/repositories/npmjs/upstream?name=lodash',
      fake: (c) => {
        c.capsAnswer = catalogueCaps({ search: 'none', searchHint: 'ghcr', levels: [], levelsReason: 'No listing.' });
        c.notCovered = true;
      },
    });
    const form = root.querySelector<HTMLElement>('form.search')!;
    expect(text(form)).toContain('Look up by name');
    expect(text(form.querySelector('[data-testid="upstream-search-hint"]')!)).toBe('ghcr.io offers no search; enter an image\'s full name, for example stefanprodan/podinfo.');
    expect(button(form, 'Look up')).toBeDefined();
    expect([...form.querySelectorAll('button')].some((b) => text(b) === 'Search')).toBe(false);
    expect(catalogue.calls.some((c) => c.startsWith('search'))).toBe(false);
    const lookup = root.querySelector<HTMLElement>('[data-testid="upstream-lookup"]')!;
    expect(text(lookup.querySelector('h2')!)).toBe('lodash');
    expect(text(root.querySelector('[data-testid="upstream-not-covered"]')!)).toBe('An image is analysed for vulnerabilities once its platforms are stored.');
    await expectAccessible(root);
  });

  it('R-CUR-029 an upstream without a search links the search of its site with the field\'s text, folds the guide of its names, and names a looked-up name as stored', async () => {
    const sites = [
      { kind: 'providers' as const, url: 'https://registry.terraform.io/search/providers', query: 'q' },
      { kind: 'modules' as const, url: 'https://registry.terraform.io/search/modules', query: 'q' },
    ];
    const stored = upstreamPackage({ name: 'registry.terraform.io/gitlabhq/gitlab' });
    const { root, fixture } = await open({
      format: 'terraform',
      url: '/projects/web/repositories/npmjs/upstream?name=hashicorp%2Fabsent',
      fake: (c) => {
        c.capsAnswer = catalogueCaps({ search: 'none', searchHint: 'noSearch', guide: 'terraform', sites, levels: [], levelsReason: 'No levels.' });
        c.packages['gitlabhq/gitlab'] = stored;
        c.packages['registry.terraform.io/gitlabhq/gitlab'] = stored;
      },
    });
    const hrefs = (el: Element) => [...el.querySelectorAll<HTMLAnchorElement>('a')].map((a) => [a.firstChild?.textContent?.trim(), a.getAttribute('href'), a.target]);
    const hint = root.querySelector<HTMLElement>('[data-testid="upstream-search-hint"]')!;
    expect(hrefs(hint)).toEqual([
      ['Search providers on registry.terraform.io', 'https://registry.terraform.io/search/providers?q=hashicorp%2Fabsent', '_blank'],
      ['Search modules on registry.terraform.io', 'https://registry.terraform.io/search/modules?q=hashicorp%2Fabsent', '_blank'],
    ]);
    const guide = root.querySelector<HTMLElement>('form.search quader-disclosure')!;
    const toggle = guide.querySelector<HTMLButtonElement>('button')!;
    expect([text(toggle.querySelector('span:not(.material-icons)')!), toggle.getAttribute('aria-expanded')]).toEqual(["How to find a package's name", 'false']);
    toggle.click();
    await settle(fixture);
    expect(toggle.getAttribute('aria-expanded')).toBe('true');
    expect([...guide.querySelectorAll('[data-testid="upstream-name-shapes"] li')].map((li) => text(li))).toEqual([
      'A provider: gitlabhq/gitlab',
      'A provider with its registry: registry.terraform.io/gitlabhq/gitlab',
      'A module: terraform-aws-modules/vpc/aws',
    ]);
    // A well-formed name the upstream lacks: the sentence and the site's searches for that name.
    const miss = root.querySelector<HTMLElement>('[data-testid="upstream-not-found"]')!;
    expect(text(miss.querySelector('p')!)).toBe('The upstream has no package named hashicorp/absent.');
    expect(hrefs(miss).map(([, href]) => href)).toEqual([
      'https://registry.terraform.io/search/providers?q=hashicorp%2Fabsent',
      'https://registry.terraform.io/search/modules?q=hashicorp%2Fabsent',
    ]);
    expect(root.querySelector('quader-error-notice')).toBeNull();
    // A provider as the registry's page shows it is named as the repository stores it, in the address and the heading.
    await TestBed.inject(Router).navigateByUrl('/projects/web/repositories/npmjs/upstream?name=gitlabhq%2Fgitlab');
    await waitUntil(fixture, () => text(root.querySelector('[data-testid="upstream-lookup"] h2')!) === 'registry.terraform.io/gitlabhq/gitlab', 'the stored name');
    expect(TestBed.inject(Router).url).toBe('/projects/web/repositories/npmjs/upstream?name=registry.terraform.io%2Fgitlabhq%2Fgitlab');
    await expectAccessible(root);
  });

  it('R-ANS-056 a role is titled by its owner and name, and the name the rules see stands under it as a detail', async () => {
    const role = upstreamPackage({ name: 'role/10923', displayName: 'geerlingguy.docker', description: 'Docker for Linux.' });
    const { root, fixture } = await open({
      format: 'ansible',
      url: '/projects/web/repositories/npmjs/upstream?name=geerlingguy.docker',
      fake: (c) => {
        c.packages['geerlingguy.docker'] = role;
        c.packages['role/10923'] = role;
      },
    });
    // The address takes the name the rules see (R-CUR-029); the heading keeps the name a person knows the role by (Q-ANS-169).
    await waitUntil(fixture, () => TestBed.inject(Router).url === '/projects/web/repositories/npmjs/upstream?name=role%2F10923', 'the stored name');
    await settle(fixture);
    expect(text(root.querySelector('[data-testid="upstream-lookup"] h2')!)).toBe('geerlingguy.docker');
    expect(text(root.querySelector('[data-testid="upstream-rules-name"]')!)).toBe('Delivery rules, patterns and permissions name it role/10923.');
    await expectAccessible(root);
  });

  it('R-CUR-007 an image\'s tag carries what the upstream attaches to it as words, and a package without another name has no rules line', async () => {
    const tags = [
      upstreamVersion({ version: '8.0.1', flags: ['signature', 'attestation', 'sbom', 'attachment'] }),
      upstreamVersion({ version: '8.0.0', flags: [] }),
    ];
    const { root } = await open({
      format: 'oci',
      url: '/projects/web/repositories/npmjs/upstream?name=bitnami%2Fredis',
      fake: (c) => (c.packages['bitnami/redis'] = upstreamPackage({ name: 'bitnami/redis', tags: {}, versions: tags, total: 2 })),
    });
    expect([...versionRow(root, '8.0.1').querySelectorAll('th .badge')].map((b) => text(b))).toEqual(['Signature', 'Attestation', 'SBOM', 'Attachment']);
    expect(versionRow(root, '8.0.0').querySelectorAll('th .badge').length).toBe(0);
    expect(text(root.querySelector('[data-testid="upstream-lookup"] h2')!)).toBe('bitnami/redis');
    expect(root.querySelector('[data-testid="upstream-rules-name"]')).toBeNull();
  });

  it('R-CUR-029 a name of no shape the lookup reads shows the shapes it takes, not the upstream\'s not-found', async () => {
    const { root } = await open({
      format: 'terraform',
      url: '/projects/web/repositories/npmjs/upstream?name=gitlab',
      fake: (c) => {
        c.capsAnswer = catalogueCaps({ search: 'none', searchHint: 'noSearch', guide: 'terraform', sites: [], levels: [], levelsReason: 'No levels.' });
        c.packageError = new ApiError(422, { code: 'validation_failed', detail: 'A Terraform lookup takes …', errors: [{ pointer: '/name', code: 'invalid_value', reason: 'syntax', detail: 'x' }] }, 'rid');
      },
    });
    const shape = root.querySelector<HTMLElement>('[data-testid="upstream-name-shape"]')!;
    expect(text(shape.querySelector('p')!)).toBe('The lookup does not read this name. It takes:');
    expect(shape.querySelectorAll('[data-testid="upstream-name-shapes"] li').length).toBe(3);
    expect(root.querySelector('[data-testid="upstream-not-found"]')).toBeNull();
    expect(root.querySelector('quader-error-notice')).toBeNull();
  });

  it('R-CUR-007 a name no index Quader has read lists is not called missing upstream, and the sentence says how an index is read', async () => {
    const unread = await open({
      format: 'deb',
      url: '/projects/web/repositories/npmjs/upstream?name=curl',
      fake: (c) => (c.packageError = new ApiError(404, { code: 'catalogue_not_indexed', detail: 'x', indexesRead: false }, 'rid')),
    });
    const none = unread.root.querySelector<HTMLElement>('[data-testid="upstream-not-indexed"]')!;
    expect([...none.querySelectorAll('p')].map((p) => text(p))).toEqual([
      'Quader has not read a package index of this upstream yet. The upstream does not look names up, so curl is found once an index that lists it is read.',
      'An index is read when a client installs through this repository, or with Read the index beside a suite once this package is closed.',
    ]);
    expect(unread.root.querySelector('[data-testid="upstream-not-found"]')).toBeNull();
    expect(unread.root.querySelector('quader-error-notice')).toBeNull();
    // An archive of no preset and without deb.mirror.suites: the lookup names no level, so nothing is read by itself (Q-CUR-298).
    expect(unread.downloads.starts).toEqual([]);
    const read = await open({
      format: 'rpm',
      url: '/projects/web/repositories/npmjs/upstream?name=htop',
      fake: (c) => (c.packageError = new ApiError(404, { code: 'catalogue_not_indexed', detail: 'x', indexesRead: true }, 'rid')),
    });
    expect([...read.root.querySelectorAll('[data-testid="upstream-not-indexed"] p')].map((p) => text(p))).toEqual([
      'None of the package indexes Quader has read of this upstream lists htop. The upstream does not look names up, so it may list it in an index no one has read yet.',
      'An index is read when a client installs through this repository, or with Read the index beside a root once this package is closed; Read another root there takes one the tab does not list.',
    ]);
    await expectAccessible(read.root);
  });

  it('R-CUR-007 R-UI-217 R-UI-213 a first lookup asked in the field starts the read of the index it names, shows what loads and answers when the index is in', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
    try {
      const unread = new ApiError(404, { code: 'catalogue_not_indexed', detail: 'x', indexesRead: false, index: '10/BaseOS/x86_64/os' }, 'rid');
      const { root, fixture, catalogue, downloads } = await open({ format: 'rpm', fake: (c) => (c.packageError = unread) });
      const field = root.querySelector<HTMLInputElement>('#upstream-text')!;
      field.value = 'htop';
      field.dispatchEvent(new Event('input'));
      await settle(fixture);
      button(root.querySelector<HTMLElement>('form.search')!, 'Look up by exact name').click();
      await settle(fixture);
      // The lookup the person asked starts the read without a further click, once, as Read the index starts it: a row of the queue
      // charged to the caller (Q-CUR-297).
      expect(downloads.starts).toEqual([{ level: 'index', section: '10/BaseOS/x86_64/os' }]);
      const loading = () => root.querySelector<HTMLElement>('[data-testid="upstream-first-read"]');
      expect(text(loading()!)).toBe('Reading the package index of 10 / BaseOS / x86_64 / os from the upstream. It is read once; later lookups answer from it.');
      expect(loading()!.querySelector('quader-spinner')).toBeTruthy();
      expect(root.querySelector('[data-testid="upstream-not-indexed"]')).toBeNull();
      // The row ends done: the lookup is asked again in place, no reload (R-UI-213), and finds the package from the index.
      catalogue.packageError = null;
      catalogue.packages['htop'] = upstreamPackage({ name: 'htop', versions: [upstreamVersion({ version: '3.3.0-4.el10' })] });
      downloads.rows = downloads.rows.map((r) => ({ ...r, state: 'done', outcome: 'completed', files: 1, stored: 1 }));
      vi.advanceTimersByTime(3_000);
      await settle(fixture);
      expect(versionRow(root, '3.3.0-4.el10')).toBeTruthy();
      expect(loading()).toBeNull();
      expect(downloads.starts.length).toBe(1);
    } finally {
      vi.useRealTimers();
    }
  });

  it('R-CUR-007 a lookup opened from an address offers the read; one already queued is followed, a failed one says why, and a reader is offered none', async () => {
    const queued = downloadRow({ id: 'row-q', name: 'latest-stable/main/x86_64', version: '', index: true, state: 'running' });
    let alerts: { mock: { calls: unknown[] } } | null = null;
    const first = await open({
      format: 'apk',
      url: '/projects/web/repositories/npmjs/upstream?name=curl',
      fake: (c) => {
        c.packageError = new ApiError(404, { code: 'catalogue_not_indexed', detail: 'x', indexesRead: false, index: 'latest-stable/main/x86_64' }, 'rid');
        const downloads = TestBed.inject(RemoteDownloadsApi) as FakeRemoteDownloadsApi;
        downloads.rows = [queued];
        downloads.startError = new ApiError(409, { code: 'already_queued', detail: 'x', download: queued }, 'rid');
        alerts = vi.spyOn(TestBed.inject(FailureToasts), 'alert');
      },
    });
    // An address, which a link of another site can be, starts nothing: the read is offered as the person's act (Q-REPO-626).
    expect(first.downloads.starts).toEqual([]);
    const offer = () => first.root.querySelector<HTMLButtonElement>('[data-testid="upstream-first-read-start"]');
    expect(text(offer()!)).toBe('Read the package index of latest-stable / main / x86_64');
    await expectAccessible(first.root);
    offer()!.click();
    await settle(first.fixture);
    // Another lookup started the read: its row is followed, and nothing is said of a refusal.
    expect(text(first.root.querySelector('[data-testid="upstream-first-read"]')!)).toBe(
      'Reading the package index of latest-stable / main / x86_64 from the upstream. It is read once; later lookups answer from it.',
    );
    expect(first.downloads.starts).toEqual([{ level: 'index', section: 'latest-stable/main/x86_64' }]);
    expect(alerts!.mock.calls).toEqual([]);
    await expectAccessible(first.root);
    const detail = 'The upstream has no index in latest-stable/main/x86_64.';
    // The lookup asked again names no level more: the failed one is left out, and no other is named (Q-CUR-9860).
    first.catalogue.packageError = new ApiError(404, {
      code: 'catalogue_not_indexed', detail: 'x', indexesRead: false,
      failedIndexes: [{ level: 'latest-stable/main/x86_64', retryAt: '2026-12-27T15:00:00Z', id: 'row-q', at: '2026-12-27T14:00:00Z', failure: { class: 'upstream_not_found', code: 'not_found', detail } }],
    }, 'rid');
    first.downloads.rows = [{ ...queued, state: 'failed', failure: { ...(queued.failure ?? {}), class: 'upstream_not_found', code: 'not_found', detail } as typeof queued.failure }];
    await waitUntil(first.fixture, () => !!first.root.querySelector('[data-testid="upstream-first-read-failed"]'), 'the failed read', 6_000);
    const banner = first.root.querySelector<HTMLElement>('[data-testid="upstream-first-read-failed"]')!;
    expect(text(banner.querySelector('p')!)).toMatch(/^Reading the package index of latest-stable \/ main \/ x86_64 failed, so this lookup leaves it out\./);
    expect(text(banner.querySelector('[data-testid="technical-details"]')!)).toBe(`${detail} not_found`);
    expect(first.root.querySelector('[data-testid="upstream-not-indexed"]')).toBeTruthy();
    // The read is offered again, as the person's act: Try again.
    expect(offer()).toBeNull();
    expect(text(banner.querySelector('[data-testid="upstream-first-read-again"]')!)).toBe('Try again latest-stable / main / x86_64');
    await expectAccessible(first.root);

    const reader = await open({
      format: 'apk',
      url: '/projects/web/repositories/npmjs/upstream?name=curl',
      fake: (c) => {
        c.packageError = new ApiError(404, { code: 'catalogue_not_indexed', detail: 'x', indexesRead: false, index: 'latest-stable/main/x86_64' }, 'rid');
        (TestBed.inject(SessionApi) as FakeSessionApi).allow = () => false;
      },
    });
    expect(reader.downloads.starts).toEqual([]);
    expect(reader.root.querySelector('[data-testid="upstream-first-read"]')).toBeNull();
    expect(reader.root.querySelector('[data-testid="upstream-first-read-start"]')).toBeNull();
    expect([...reader.root.querySelectorAll('[data-testid="upstream-not-indexed"] p')].map((p) => text(p))).toEqual([
      'Quader has not read a package index of this upstream yet. The upstream does not look names up, so curl is found once an index that lists it is read.',
      'An index is read when a client installs through this repository, or with Read the index beside a directory once this package is closed; Read another directory there takes one the tab does not list.',
    ]);
  });

  it('R-CUR-007 R-UI-217 a lookup asked in the field reads the next level the miss names until the package is found, and says which it read', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
    try {
      const { root, fixture, catalogue, downloads } = await open({ format: 'rpm', fake: (c) => (c.packageError = notIndexed({ index: '10/BaseOS/x86_64/os', indexesRead: false })) });
      const field = root.querySelector<HTMLInputElement>('#upstream-text')!;
      field.value = 'nginx';
      field.dispatchEvent(new Event('input'));
      await settle(fixture);
      button(root.querySelector<HTMLElement>('form.search')!, 'Look up by exact name').click();
      await settle(fixture);
      expect(downloads.starts).toEqual([{ level: 'index', section: '10/BaseOS/x86_64/os' }]);
      // BaseOS is read and does not list nginx: the lookup asked again names AppStream, whose read starts by itself (Q-CUR-301).
      catalogue.packageError = notIndexed({ index: '10/AppStream/x86_64/os' });
      downloads.rows = downloads.rows.map((r) => ({ ...r, state: 'done', outcome: 'completed', files: 1, stored: 1 }));
      vi.advanceTimersByTime(3_000);
      await settle(fixture);
      expect(downloads.starts).toEqual([
        { level: 'index', section: '10/BaseOS/x86_64/os' },
        { level: 'index', section: '10/AppStream/x86_64/os' },
      ]);
      expect(text(root.querySelector('[data-testid="upstream-first-read"]')!)).toBe(
        'Reading the package index of 10 / AppStream / x86_64 / os from the upstream. It is read once; later lookups answer from it.',
      );
      expect(text(root.querySelector('[data-testid="upstream-first-read-done"]')!)).toBe(
        'Quader has read the package index of 10 / BaseOS / x86_64 / os for this lookup.',
      );
      catalogue.packageError = null;
      catalogue.packages['nginx'] = upstreamPackage({ name: 'nginx', versions: [upstreamVersion({ version: '1.26.3-1.el10' })] });
      downloads.rows = downloads.rows.map((r) => ({ ...r, state: 'done', outcome: 'completed', files: 1, stored: 1 }));
      vi.advanceTimersByTime(3_000);
      await settle(fixture);
      expect(versionRow(root, '1.26.3-1.el10')).toBeTruthy();
      expect(root.querySelector('[data-testid="upstream-first-read"]')).toBeNull();
      expect(downloads.starts.length).toBe(2);
    } finally {
      vi.useRealTimers();
    }
  });

  it('R-CUR-007 R-UI-213 a lookup goes on past a level whose read fails and names it beside the package found, where Try again reads it', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
    try {
      const { root, fixture, catalogue, downloads } = await open({ format: 'rpm', fake: (c) => (c.packageError = notIndexed({ index: '10/AppStream/x86_64/os' })) });
      const banner = () => root.querySelector<HTMLElement>('[data-testid="upstream-first-read-failed"]');
      const loading = () => root.querySelector('[data-testid="upstream-first-read"]');
      await lookUp(root, fixture, 'dnf install ninja-build');
      expect(banner()).toBeNull();
      // AppStream's read fails: the lookup asked again leaves it out and names CRB, whose read starts by itself (Q-CUR-9860).
      const leftOut = [failedLevel('10/AppStream/x86_64/os')];
      catalogue.packageError = notIndexed({ index: '10/CRB/x86_64/os', failedIndexes: leftOut });
      downloads.rows = downloads.rows.map((r) => ({ ...r, state: 'failed', failure: levelFailure('10/AppStream/x86_64/os') }));
      vi.advanceTimersByTime(3_000);
      await settle(fixture);
      expect(downloads.starts).toEqual([
        { level: 'index', section: '10/AppStream/x86_64/os' },
        { level: 'index', section: '10/CRB/x86_64/os' },
      ]);
      expect(text(loading()!)).toMatch(/^Reading the package index of 10 \/ CRB \/ x86_64 \/ os from the upstream\./);
      expect(text(banner()!.querySelector('p')!)).toMatch(/^Reading the package index of 10 \/ AppStream \/ x86_64 \/ os failed, so this lookup leaves it out\. ./);
      expect(text(root.querySelector('[data-testid="upstream-first-read-held"]')!)).toMatch(/^A lookup starts this read again after .+; Try again starts it now\.$/);
      const again = () => banner()!.querySelector<HTMLButtonElement>('[data-testid="upstream-first-read-again"]')!;
      expect(again().disabled).toBe(true);
      // CRB lists the package: it is shown under its stored name, and the level left out still stands beside it.
      catalogue.packageError = null;
      const found = upstreamPackage({ name: 'ninja-build', versions: [upstreamVersion({ version: '1.11.1-8.el10' })] });
      catalogue.packages['dnf install ninja-build'] = found;
      catalogue.packages['ninja-build'] = found;
      downloads.rows = downloads.rows.map((r) => (r.state === 'failed' ? r : { ...r, state: 'done', outcome: 'completed', files: 1, stored: 1 }));
      vi.advanceTimersByTime(3_000);
      await settle(fixture);
      expect(versionRow(root, '1.11.1-8.el10')).toBeTruthy();
      expect(loading()).toBeNull();
      expect(text(again())).toBe('Try again 10 / AppStream / x86_64 / os');
      // Try again beside the package: the read says so (Q-CUR-301), its spinner stands, and once it is done nothing is left out.
      again().click();
      await settle(fixture);
      expect(downloads.starts.at(-1)).toEqual({ level: 'index', section: '10/AppStream/x86_64/os', again: true });
      expect(loading()).toBeTruthy();
      expect(banner()).toBeNull();
      downloads.rows = downloads.rows.map((r) => ({ ...r, state: 'done', outcome: 'completed', files: 1, stored: 1 }));
      vi.advanceTimersByTime(3_000);
      await settle(fixture);
      expect(loading()).toBeNull();
      expect(banner()).toBeNull();
      expect(versionRow(root, '1.11.1-8.el10')).toBeTruthy();
      expect(downloads.starts.length).toBe(3);
    } finally {
      vi.useRealTimers();
    }
  });

  it('R-CUR-007 a level whose read failed within the hour is named beside the miss, a lookup starts no read of it, and a reader is offered none', async () => {
    const miss = notIndexed({ failedIndexes: [failedLevel('10/CRB/x86_64/os'), failedLevel('.')] });
    const { root, fixture, downloads } = await open({ format: 'rpm', fake: (c) => (c.packageError = miss) });
    await lookUp(root, fixture, 'htop');
    expect(downloads.starts).toEqual([]);
    const lines = () => [...root.querySelectorAll('[data-testid="upstream-first-read-failed"] li')].map((li) => text(li.querySelector('p')!));
    expect(lines()[0]).toMatch(/^Reading the package index of 10 \/ CRB \/ x86_64 \/ os failed, so this lookup leaves it out\./);
    expect(lines()[1]).toMatch(/^Reading the upstream's package index failed, so this lookup leaves it out\./);
    expect(root.querySelector('[data-testid="upstream-not-indexed"]')).toBeTruthy();
    expect(root.querySelector('[data-testid="upstream-first-read-start"]')).toBeNull();
    await expectAccessible(root);
    root.querySelector<HTMLButtonElement>('[data-testid="upstream-first-read-again"]')!.click();
    await settle(fixture);
    expect(downloads.starts).toEqual([{ level: 'index', section: '10/CRB/x86_64/os', again: true }]);
    expect(root.querySelector('[data-testid="upstream-first-read"]')).toBeTruthy();
    expect(lines().length).toBe(1);

    const reader = await open({
      format: 'rpm',
      url: '/projects/web/repositories/npmjs/upstream?name=htop',
      fake: (c) => {
        c.packageError = miss;
        (TestBed.inject(SessionApi) as FakeSessionApi).allow = () => false;
      },
    });
    expect(reader.root.querySelectorAll('[data-testid="upstream-first-read-failed"] li').length).toBe(2);
    expect(reader.root.querySelector('[data-testid="upstream-first-read-again"]')).toBeNull();
    expect(reader.root.querySelector('[data-testid="upstream-first-read-held"]')).toBeNull();
  });

  it('R-CUR-018 an RPM remote lists its roots, each not read yet with Read the index beside it', async () => {
    const { root, fixture, downloads } = await open({
      format: 'rpm',
      fake: (c) => {
        c.capsAnswer = catalogueCaps({ search: 'index', levels: ['root'], searchHint: 'rpmIndex' });
        c.levels[''] = {
          levels: ['10/BaseOS/x86_64/os', '10/AppStream/x86_64/os', '10/CRB/x86_64/os'], unread: ['10/AppStream/x86_64/os', '10/CRB/x86_64/os'],
          packages: [], total: 3, nextCursor: null, done: true, note: null, withheld: null, unknown: null,
        };
      },
    });
    const bar = root.querySelector<HTMLElement>('[data-testid="upstream-levels"]')!;
    expect(text(bar.querySelector('.level-kind')!)).toBe('Root');
    expect([...bar.querySelectorAll('.level-children li')].map((li) => text(li))).toEqual([
      '10/BaseOS/x86_64/os',
      '10/AppStream/x86_64/os not read yet Read the index',
      '10/CRB/x86_64/os not read yet Read the index',
    ]);
    await expectAccessible(root);
    bar.querySelectorAll<HTMLButtonElement>('[data-testid="upstream-read-index-level"]')[0]!.click();
    await settle(fixture);
    expect(downloads.starts).toEqual([{ level: 'index', section: '10%2FAppStream%2Fx86_64%2Fos' }]);
    expect(text(root.querySelector('[data-testid="upstream-index-read"]')!)).toBe('Reading the index of 10/AppStream/x86_64/os from the upstream.');
  });

  it('R-CUR-018 R-UI-067 a root the tab does not list is read by its path, and a path that is none is refused at the field', async () => {
    let alerts: { mock: { calls: unknown[] } } | null = null;
    const { root, fixture, downloads } = await open({
      format: 'rpm',
      fake: (c) => {
        c.capsAnswer = catalogueCaps({ search: 'index', levels: ['root'], searchHint: 'rpmIndex' });
        c.levels[''] = {
          levels: ['10/BaseOS/x86_64/os'], unread: [], packages: [], total: 1, nextCursor: null, done: true, note: null, withheld: null, unknown: null,
        };
        alerts = vi.spyOn(TestBed.inject(FailureToasts), 'alert');
      },
    });
    const other = root.querySelector<HTMLElement>('[data-testid="upstream-other-level"]')!;
    const toggle = other.querySelector<HTMLButtonElement>('button[aria-expanded]')!;
    expect(text(toggle)).toContain('Read another root');
    expect(toggle.getAttribute('aria-expanded')).toBe('false');
    toggle.click();
    await settle(fixture);
    const field = other.querySelector<HTMLInputElement>('#upstream-other-level')!;
    const enter = async (path: string) => {
      field.value = path;
      field.dispatchEvent(new Event('input'));
      button(other, 'Read the index').click();
      await settle(fixture);
    };
    const refusal = { code: 'invalid_value' as const, detail: 'x', pointer: '/section' };
    downloads.startError = new ApiError(422, { code: 'validation_failed', detail: 'x', errors: [refusal] }, 'rid');
    await enter('https://mirror.example/pub');
    expect(text(other.querySelector('.field-error')!)).toBe(
      "This is not the path of a root. Enter the folder that holds repodata, without the upstream's address.",
    );
    expect(field.getAttribute('aria-invalid')).toBe('true');
    expect(alerts!.mock.calls).toEqual([]);
    await expectAccessible(root);
    downloads.startError = null;
    downloads.starts.length = 0;
    await enter(' /10/HighAvailability/x86_64/os/ ');
    expect(downloads.starts).toEqual([{ level: 'index', section: '10%2FHighAvailability%2Fx86_64%2Fos' }]);
    expect(other.querySelector('.field-error')).toBeNull();
    expect(field.value).toBe('');
    expect(text(root.querySelector('[data-testid="upstream-index-read"]')!)).toBe('Reading the index of 10/HighAvailability/x86_64/os from the upstream.');
  });

  it('R-CUR-029 a copied command is looked up as the package it names, and the version it names stands in the filter', async () => {
    const nginx = upstreamPackage({
      name: 'library/nginx', tags: {}, total: 1, askedVersion: '1.27',
      versions: [upstreamVersion({ version: '1.27' }), upstreamVersion({ version: '1.27-alpine' })],
    });
    const { root, fixture, catalogue } = await open({
      format: 'oci',
      url: '/projects/web/repositories/npmjs/upstream?name=docker%20pull%20nginx%3A1.27',
      fake: (c) => {
        c.packages['docker pull nginx:1.27'] = nginx;
        c.packages['library/nginx'] = { ...nginx, askedVersion: null };
      },
    });
    await waitUntil(fixture, () => text(root.querySelector('[data-testid="upstream-lookup"] h2')!) === 'library/nginx', 'the stored name');
    expect(TestBed.inject(Router).url).toBe('/projects/web/repositories/npmjs/upstream?name=library%2Fnginx');
    expect(root.querySelector<HTMLInputElement>('quader-upstream-package input[type="search"]')!.value).toBe('1.27');
    expect(versionRow(root, '1.27')).toBeTruthy();
    // The versions shown answer the version asked: nothing asks for the package without it.
    expect(catalogue.calls.filter((c) => c.startsWith('package '))).not.toContain('package library/nginx');
  });

  it('R-CUR-018 the catalogue states its own refusals in words: the upstream offline until a time, the budget used up, a document too large', async () => {
    // One instant for the screen and the expectation: the screen formats the end of the wait from the clock when it renders, the
    // expectation again afterwards, and a second that ticked over in between named another second (expected 01:41:27, got 01:41:26).
    // The clock stands still, 1 ms before a second ticks over, so the two reads are the same instant however long the render takes.
    vi.useFakeTimers({ toFake: ['Date'], now: new Date(2026, 11, 5, 1, 41, 26, 999) });
    onTestFinished(() => void vi.useRealTimers());
    const offline = await open({ fake: (c) => (c.capsError = new ApiError(503, { code: 'upstream_assumed_offline', detail: 'x' }, 'rid', 600)) });
    expect(text(offline.root.querySelector('[data-testid="upstream-state"]')!)).toContain(`The upstream is assumed offline until ${clockAfter(600)}; Quader retries then.`);
    expect(offline.root.querySelector('quader-error-notice')).toBeNull();
    expect(catalogueState(new ApiError(503, { code: 'upstream_pause', detail: 'x' }, 'rid', 600))).toBe(
      `The upstream asked Quader to wait; Quader sends it nothing until ${clockAfter(600)}.`,
    );
    const budget = new ApiError(429, { code: 'catalogue_budget_exhausted', detail: 'x' }, 'rid', 40);
    expect(catalogueState(budget)).toBe("The upstream catalogue's budget is used up; try again in 40\u00a0s.");
    const big = new ApiError(502, { code: 'catalogue_answer_too_large', detail: 'x' }, 'rid');
    expect(catalogueState(big, 'package')).toBe("This package's document is larger than the catalogue reads; Quader does not read it for browsing.");
    const { root } = await open({ url: '/projects/web/repositories/npmjs/upstream?q=gitlab', fake: (c) => (c.searchError = budget) });
    expect(text(root.querySelector('[data-testid="upstream-list-state"]')!)).toContain("The upstream catalogue's budget is used up; try again in 40 s.");
  });

  it('R-CUR-018 a search without a hit says so, and a level of the upstream lists its children', async () => {
    const empty = await open({ url: '/projects/web/repositories/npmjs/upstream?q=zzqx' });
    expect(text(empty.root)).toContain('No package of the upstream matches “zzqx”.');
    const { root } = await open({
      format: 'deb',
      fake: (c) => {
        c.capsAnswer = catalogueCaps({ search: 'index', levels: ['suite', 'component', 'architecture'], searchHint: 'aptIndex' });
        c.levels[''] = { levels: ['trixie', 'bookworm'], unread: [], packages: [], total: 2, nextCursor: null, done: true, note: null, withheld: null, unknown: null };
      },
    });
    const bar = root.querySelector<HTMLElement>('[data-testid="upstream-levels"]')!;
    expect(text(bar)).toContain('Suite');
    expect([...bar.querySelectorAll('.level-children a')].map((a) => a.getAttribute('href'))).toEqual([
      '/projects/web/repositories/npmjs/upstream?level=trixie',
      '/projects/web/repositories/npmjs/upstream?level=bookworm',
    ]);
    // The index search of Debian has Names only.
    expect(text(root.querySelector('form.search')!)).toContain('Names only');
  });

  it('R-API-010 Load more shows a package or a level the upstream answers again on its next page once', async () => {
    // The upstream's order is its own: a package that moved in it comes again on the next page.
    const { root, fixture } = await open({
      format: 'deb',
      fake: (c) => {
        c.capsAnswer = catalogueCaps({ search: 'index', levels: ['suite', 'component', 'architecture'], searchHint: 'aptIndex' });
        const page = { total: 3, note: null, withheld: null, unknown: null };
        c.levels[''] = { ...page, levels: ['trixie'], unread: [], packages: [upstreamHit({ name: 'a-pkg' }), upstreamHit({ name: 'b-pkg' })], nextCursor: 'c1', done: false };
        c.levels['#c1'] = { ...page, levels: ['trixie', 'bookworm'], unread: [], packages: [upstreamHit({ name: 'b-pkg' }), upstreamHit({ name: 'c-pkg' })], nextCursor: null, done: true };
      },
    });
    button(root, 'Load more').click();
    await waitUntil(fixture, () => text(root).includes('c-pkg'), 'the second page');
    expect([...root.querySelectorAll('quader-data-table tbody tr:not(.expansion) .hit-name')].map((n) => n.textContent)).toEqual(['a-pkg', 'b-pkg', 'c-pkg']);
    expect([...root.querySelectorAll('.level-children a')].map((a) => a.textContent)).toEqual(['trixie', 'bookworm']);
  });

  it('R-UI-217 a new search shows its load, never the level\'s total as its hits nor its empty sentence, and its button is busy', async () => {
    // The owner's picture of 2026-11-25 on upstream/galaxy: while a search ran, the level's 38,655 packages stood as the search's hits,
    // and the table said that nothing matched (Q-UI-1234).
    const { root, fixture, catalogue } = await open({
      format: 'deb',
      fake: (c) => {
        c.capsAnswer = catalogueCaps({ search: 'index', levels: ['suite', 'component', 'architecture'], searchHint: 'aptIndex' });
        c.levels[''] = { levels: ['trixie'], unread: [], packages: [upstreamHit({ name: 'common-lisp-controller' })], total: 38655, nextCursor: null, done: true, note: null, withheld: null, unknown: null };
        c.hits = [upstreamHit({ name: 'common-files' })];
      },
    });
    expect(text(root)).toContain('common-lisp-controller');
    const release = holdCalls(catalogue, 'search');
    await fixture.componentRef.injector.get(Router).navigateByUrl('/projects/web/repositories/npmjs/upstream?q=common');
    await settle(fixture);
    const loading = root.querySelector<HTMLElement>('quader-data-table quader-loading')!;
    expect(text(loading)).toBe('Searching the upstream for “common”.');
    expect(loading.querySelector('quader-spinner')).toBeTruthy();
    expect(text(root)).not.toContain('38,655 hits');
    expect(text(root)).not.toContain('No package of the upstream matches');
    expect(text(root)).not.toContain('common-lisp-controller');
    const search = root.querySelector<HTMLButtonElement>('form.search button[type="submit"]')!;
    expect(search.disabled).toBe(true);
    release();
    await waitUntil(fixture, () => text(root).includes('common-files'), 'the hits of the search');
    expect(root.querySelector('quader-data-table quader-loading')).toBeNull();
    expect(search.disabled).toBe(false);
  });

  it('R-CUR-018 R-CUR-007 a level the upstream does not have says so, with the rule its name breaks and the level it may have meant', async () => {
    const { root } = await open({
      format: 'oci',
      url: '/projects/web/repositories/npmjs/upstream?level=guided-traffic',
      fake: (c) => {
        c.capsAnswer = catalogueCaps({ search: 'upstream', levels: ['namespace'], searchHint: 'dockerHub' });
        c.levels['guided-traffic'] = {
          levels: [], unread: [], packages: [], total: 0, nextCursor: null, done: true, note: null, withheld: null,
          unknown: { upstream: 'Docker Hub', rule: 'lowercaseDigits', forbidden: '-', suggestion: 'guidedtraffic' },
        };
      },
    });
    const empty = root.querySelector<HTMLElement>('quader-empty-state')!;
    expect(text(empty)).toContain('Docker Hub has no namespace “guided-traffic”. Docker Hub allows only lowercase letters and digits in this name, no “-”.');
    expect(text(empty)).not.toContain('This level lists no package.');
    const link = empty.querySelector<HTMLAnchorElement>('[data-testid="upstream-suggestion"]')!;
    expect(text(link)).toBe('Did you mean “guidedtraffic”?');
    expect(link.getAttribute('href')).toBe('/projects/web/repositories/npmjs/upstream?level=guidedtraffic');
    await expectAccessible(root);

    const plain = await open({ format: 'oci', url: '/projects/web/repositories/npmjs/upstream?level=guidedtraffik', fake: (c) => {
      c.capsAnswer = catalogueCaps({ search: 'upstream', levels: ['namespace'], searchHint: 'dockerHub' });
      c.levels['guidedtraffik'] = {
        levels: [], unread: [], packages: [], total: 0, nextCursor: null, done: true, note: null, withheld: null,
        unknown: { upstream: 'Docker Hub', rule: null, forbidden: null, suggestion: null },
      };
    } });
    expect(text(plain.root.querySelector('quader-empty-state')!)).toBe('Docker Hub has no namespace “guidedtraffik”.');
    expect(plain.root.querySelector('[data-testid="upstream-suggestion"]')).toBeNull();
  });

  it('R-CUR-015 a holder of manage allows a request as its package with every version, and declines another with a reason', async () => {
    const { root, fixture, requests } = await open({
      manage: true,
      fake: (_c, reqs) => {
        reqs.requests = [deliveryRequest({ id: 'r-a', name: 'axios', version: '0.21.1' }), deliveryRequest({ id: 'r-b', name: 'left-pad' })];
      },
    });
    const status = vi.spyOn(TestBed.inject(Notifier), 'status');
    const items = () => [...root.querySelectorAll<HTMLElement>('[data-testid="upstream-requests"] li')];
    items()[0]!.querySelector<HTMLButtonElement>('button[aria-haspopup]')!.click();
    await settle(fixture);
    button(document.querySelector('.menu')!, 'Allow').click();
    await settle(fixture);
    let d = dialog();
    d.querySelectorAll<HTMLInputElement>('input[type="radio"]')[1]!.click();
    d.querySelector<HTMLInputElement>('input[type="checkbox"]')!.click();
    button(d, 'Allow').click();
    await settle(fixture);
    expect(requests.calls).toContain('allow r-a package every');
    expect(status).toHaveBeenCalledWith('axios 0.21.1 is allowed; its download starts.');
    await waitUntil(fixture, () => !document.querySelector('.quader-dialog'), 'the allow dialog to close');
    const rest = items().find((li) => text(li).includes('left-pad'))!;
    rest.querySelector<HTMLButtonElement>('button[aria-haspopup]')!.click();
    await settle(fixture);
    button(document.querySelector('.menu')!, 'Decline').click();
    await settle(fixture);
    d = dialog();
    const reason = d.querySelector<HTMLTextAreaElement>('textarea')!;
    reason.value = 'Unmaintained.';
    reason.dispatchEvent(new Event('input'));
    button(d, 'Decline').click();
    await settle(fixture);
    expect(requests.calls).toContain('decline r-b "Unmaintained." true');
  });

  it('R-CUR-006 R-CUR-018 the rule list adds a sub-section rule and removes a rule, with the sentence of the decision', async () => {
    const { root, fixture, rules } = await open({
      manage: true,
      fake: (c, _r, rs) => {
        c.capsAnswer = catalogueCaps({ rules: 1 });
        rs.rules = [deliveryRule({ id: 'rule-1', kind: 'package', subject: 'gitlab', effect: 'block', note: 'Unmaintained.' })];
      },
    });
    root.querySelector<HTMLButtonElement>('[data-testid="upstream-rules"]')!.click();
    await settle(fixture);
    const d = dialog();
    expect(text(d)).toContain('The narrowest rule decides; at equal width a block wins.');
    expect(text(d)).toContain('Unmaintained.');
    expect(text(d)).toContain('A name pattern, such as @acme/*.');
    const pattern = d.querySelector<HTMLInputElement>('input[name="pattern"]')!;
    pattern.value = '@acme/*';
    pattern.dispatchEvent(new Event('input'));
    await settle(fixture);
    button(d, 'Allow').click();
    button(d, 'Add rule').click();
    await settle(fixture);
    expect(rules.calls).toContain('put section @acme/* allow');
    const row = [...d.querySelectorAll<HTMLTableRowElement>('tbody tr')].find((tr) => text(tr).includes('gitlab'))!;
    button(row, 'Remove').click();
    await settle(fixture);
    expect(rules.calls).toContain('remove rule-1');
    await expectAccessible(d);
  });

  it('R-GENERIC-031 the tab of a remote without package names holds the mode and the path rules alone; a rule is a path pattern', async () => {
    const r = await renderScreen(RemoteUpstream, {
      inputs: { repository: 'web/files-remote', project: 'web', format: 'generic', shape: contentShapeOf('generic', 'remote'), byPath: true },
      setup: async (get) => {
        const session = get(SessionApi) as FakeSessionApi;
        session.meResult = { capabilities: [], roles: [] };
        session.allow = () => true;
        (get(UpstreamCatalogueApi) as FakeUpstreamCatalogueApi).capsAnswer = catalogueCaps({
          search: 'none',
          searchHint: null,
          levels: [],
          levelsReason: 'The format has no package names.',
          hosts: [],
          mode: 'onlyAllowed',
          rules: 2,
          maySetRules: true,
        });
        await get(Router).navigateByUrl('/projects/web/repositories/files-remote/upstream');
      },
    });
    await settle(r.fixture);
    const rules = r.get(DeliveryRulesApi) as FakeDeliveryRulesApi;
    expect(text(r.root.querySelector('[data-testid="upstream-mode"]')!)).toContain('Rules 2');
    expect(text(r.root.querySelector('[data-testid="upstream-paths"]')!)).toContain('Its rules allow or block paths');
    expect(r.root.querySelector('quader-delivery-requests-panel')).toBeNull();
    expect(r.root.querySelector('form.search, #upstream-text, [data-testid="upstream-levels"], quader-data-table, [data-testid="upstream-start"]')).toBeNull();
    r.root.querySelector<HTMLButtonElement>('[data-testid="upstream-rules"]')!.click();
    await settle(r.fixture);
    const d = dialog();
    expect(text(d)).toContain('Path pattern');
    expect(text(d)).toContain('A path pattern, such as nightly/**: * stands for any text within one folder or file name');
    const pattern = d.querySelector<HTMLInputElement>('input[name="pattern"]')!;
    pattern.value = 'nightly/**';
    pattern.dispatchEvent(new Event('input'));
    await settle(r.fixture);
    button(d, 'Add rule').click();
    await settle(r.fixture);
    expect(rules.calls).toContain('put section nightly/** block');
    await expectAccessible(r.root);
  });

  it('R-CUR-018 R-CUR-007 the hint under the search field is the German sentence for its code in the German build', () => {
    const xml = (s: string): string =>
      s.replace(/&lt;/g, '<').replace(/&gt;/g, '>').replace(/&quot;/g, '"').replace(/&apos;/g, "'").replace(/&amp;/g, '&');
    const unit = /<unit id="(upstream\.hint\.[^"]+)">[\s\S]*?<target>([\s\S]*?)<\/target>/g;
    const translations = Object.fromEntries([...german.matchAll(unit)].map((m) => [m[1]!, xml(m[2]!)]));
    expect(Object.keys(translations)).toHaveLength(28);
    loadTranslations(translations);
    try {
      expect(searchHintText('dockerHub')).toBe('Suchen Sie nach einem Image-Namen, z. B. nginx; offizielle Images liegen unter library/<Name>.');
      expect(searchHintText('npmRegistry')).toBe(
        'Suchen Sie nach einem Paketnamen, einem Schlüsselwort oder einem Maintainer, z. B. express; eine Suche umfasst 2 bis 64\u00a0Zeichen.',
      );
      expect(searchHintText('ghcr')).toBe('ghcr.io bietet keine Suche; geben Sie den vollständigen Namen eines Images ein, z. B. stefanprodan/podinfo.');
      expect(searchHintText('nugetV2Search')).toBe('Suchen Sie nach einer Paket-ID oder einem Wort aus der Beschreibung, z. B. git.');
      expect(searchHintText('helmIndex')).toBe(
        'Suchen Sie nach Wörtern aus dem Namen, der Beschreibung oder den Schlüsselwörtern eines Charts, z. B. prometheus; Quader durchsucht den Index, den es gelesen hat.',
      );
      expect(searchHintText('condaIndex')).toBe(
        'Suchen Sie nach einem Wort aus dem Namen eines Pakets, z. B. numpy; Quader durchsucht die Indizes, die es gelesen hat.',
      );
      expect(searchHintText('cargoSearch')).toBe('Suchen Sie nach dem Namen eines Crates oder einem Wort aus seiner Beschreibung, z. B. serde.');
      expect(searchHintText('composerSearch')).toBe(
        'Suchen Sie nach dem Namen eines Pakets oder einem Wort aus seiner Beschreibung, z. B. monolog; der vollständige Name eines Pakets, etwa drupal/token, wird zuerst gefunden.',
      );
      expect(searchHintText('rubygemsSearch')).toBe(
        'Suchen Sie nach dem Namen eines Gems oder einem Wort aus seiner Zusammenfassung, z. B. nokogiri; der genaue Name eines Gems wird zuerst gefunden.',
      );
      expect(searchHintText('pubSearch')).toBe(
        'Suchen Sie nach dem Namen eines Pakets oder einem Wort aus seiner Beschreibung, z. B. http; der genaue Name eines Pakets wird zuerst gefunden.',
      );
      expect(searchHintText('conanSearch')).toBe(
        'Suchen Sie nach einem Teil des Namens eines Pakets, z. B. zlib; der genaue Name eines Pakets wird zuerst gefunden.',
      );
      expect(searchHintText('cranIndex')).toBe(
        'Suchen Sie nach einem Teil des Namens eines Pakets, z. B. ggplot; der genaue Name eines Pakets wird zuerst gefunden.',
      );
      expect(searchHintText('vsxSearch')).toBe(
        'Suchen Sie nach einem Wort aus der ID, dem Namen oder der Beschreibung einer Erweiterung, z. B. yaml; die genaue ID einer Erweiterung, etwa redhat.vscode-yaml, wird zuerst gefunden.',
      );
      expect(searchHintText('hexNames')).toBe(
        'Suchen Sie nach einem Teil des Namens eines Pakets, z. B. phoenix; der genaue Name eines Pakets wird zuerst gefunden.',
      );
      expect(searchHintText('rpmIndex')).toBe(
        'Suchen Sie nach einem Wort aus dem Namen eines Pakets, z. B. httpd; Quader durchsucht die Ordner, deren Index es gelesen hat.',
      );
      expect(searchHintText(null)).toBeNull();
    } finally {
      clearTranslations();
    }
    expect(searchHintText('dockerHub')).toBe('Search for an image name, for example nginx; official images are under library/<name>.');
  });

  it('R-CUR-018 the German texts follow the glossary: erlauben, sperren, beantragen, ablehnen, verwerfen, In den Cache laden, the two modes', () => {
    const target = (id: string): string => new RegExp(`<unit id="${id.replace(/\./g, '\\.')}">[\\s\\S]*?<target>([\\s\\S]*?)</target>`).exec(german)?.[1] ?? '';
    expect(target('upstream.state.allowed')).toBe('Erlaubt');
    expect(target('upstream.state.blocked')).toBe('Gesperrt');
    expect(target('upstream.switch.allow')).toBe('Erlauben');
    expect(target('upstream.switch.block')).toBe('Sperren');
    expect(target('upstream.act.request')).toBe('Beantragen');
    expect(target('upstream.act.discard')).toBe('Verwerfen');
    expect(target('upstream.act.download')).toBe('In den Cache laden');
    expect(target('upstream.mode.only-allowed.name')).toBe('Nur Erlaubtes');
    expect(target('upstream.mode.all-except-blocked.name')).toBe('Alles außer Gesperrtem');
    expect(target('requests.decline')).toBe('Ablehnen …');
    // A level the upstream does not have (Q-CUR-165): "Docker Hub kennt keinen Namespace „guided-traffic“."
    const ph = (id: number, name: string): string => `<ph id="${id}" equiv="${name}" disp="${name}"/>`;
    expect(target('upstream.unknown.namespace')).toBe(`${ph(0, 'upstream')} kennt keinen Namespace „${ph(1, 'name')}“.`);
    expect(target('upstream.rule.lowercase-digits')).toBe(`${ph(0, 'upstream')} erlaubt in diesem Namen nur Kleinbuchstaben und Ziffern, kein ${ph(1, 'chars')}.`);
    expect(target('upstream.rule.char')).toBe(`„${ph(0, 'char')}“`);
    expect(target('upstream.unknown.suggestion')).toBe(`Meinten Sie „${ph(0, 'name')}“?`);
  });
});

describe('The tab Upstream reads itself again (R-UI-213)', () => {
  it('R-UI-213 an open package is read every 3 s while one of its versions downloads, every minute after, in place', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
    try {
      const queued = { id: '00000000-0000-0000-0000-0000000000a1', state: 'running' as const, origin: 'person', attempts: 1, maxAttempts: 3, nextAttemptAt: null };
      const { root, fixture, catalogue } = await open({
        manage: true,
        url: '/projects/web/repositories/npmjs/upstream?name=lodash',
        fake: (c) => {
          c.packages['lodash'] = upstreamPackage({ versions: [upstreamVersion({ version: '4.17.21', queued }), upstreamVersion({ version: '4.17.20' })] });
        },
      });
      const reads = () => catalogue.calls.filter((c) => c.startsWith('package lodash')).length;
      const row = versionRow(root, '4.17.21');
      expect(text(row)).toContain('Running');
      const first = reads();
      vi.advanceTimersByTime(3_000);
      await settle(fixture);
      expect(reads()).toBe(first + 1);
      // A read again is no new lookup: the server reads no list it reads only at a person's lookup (formats/ollama.md Q-OLL-75).
      expect(catalogue.calls.at(-1)).toBe('package lodash (refresh)');
      // The download ended: the cache holds the version, and the row says so in place.
      catalogue.packages['lodash'] = upstreamPackage({ versions: [upstreamVersion({ version: '4.17.21', stored: 'whole' }), upstreamVersion({ version: '4.17.20' })] });
      vi.advanceTimersByTime(3_000);
      await settle(fixture);
      expect(reads()).toBe(first + 2);
      expect(versionRow(root, '4.17.21')).toBe(row);
      expect(text(row)).not.toContain('Running');
      vi.advanceTimersByTime(3_000);
      await settle(fixture);
      expect(reads()).toBe(first + 2);
      vi.advanceTimersByTime(57_000);
      await settle(fixture);
      expect(reads()).toBe(first + 3);
    } finally {
      vi.useRealTimers();
    }
  });
});

describe('A list read in part is read on (R-CUR-008)', () => {
  it('R-CUR-008 R-UI-213 a lookup answered with the part of a list says what is read so far with the spinner and asks again every 3 s until it is whole', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
    try {
      const part = [upstreamVersion({ version: '4.17.21' }), upstreamVersion({ version: '4.17.20' })];
      const { root, fixture, catalogue } = await open({
        url: '/projects/web/repositories/npmjs/upstream?name=lodash',
        fake: (c) => {
          c.packages['lodash'] = upstreamPackage({ versions: part, total: 2316, nextCursor: 'MTAw', done: false, partial: true });
        },
      });
      const line = () => root.querySelector<HTMLElement>('[data-testid="upstream-reading-on"]');
      expect(text(line()!)).toBe('Showing 2 of 2,316 read so far; the upstream lists more versions, which are read on.');
      expect(line()!.querySelector('quader-loading quader-spinner')).toBeTruthy();
      const reads = () => catalogue.calls.filter((c) => c.startsWith('package lodash')).length;
      const first = reads();
      catalogue.packages['lodash'] = upstreamPackage({ versions: part, total: 2, partial: false });
      vi.advanceTimersByTime(3_000);
      await settle(fixture);
      expect(reads()).toBe(first + 1);
      expect(line()).toBeNull();
      vi.advanceTimersByTime(3_000);
      await settle(fixture);
      expect(reads()).toBe(first + 1);
    } finally {
      vi.useRealTimers();
    }
  });
});

describe("An image's tags that are a hash are a detail of the list (R-UI-283, R-OCI-038)", () => {
  const c1 = '076e1794aa2de8bde4445d532c7910cebb94ab6a';
  const c2 = '5a337316c145c553847662d19cbb92f94d336a6b';
  const commit = (version: string) => upstreamVersion({ version, flags: ['commit'], published: null });
  const tableRows = (root: HTMLElement) => [...root.querySelectorAll<HTMLElement>('quader-upstream-package > quader-data-table tbody tr th .version')].map(text);
  const commitsBox = (root: HTMLElement) => root.querySelector<HTMLElement>('[data-testid="upstream-commit-tags"]');

  it('R-UI-283 the table names the versions; the commit tags stand under Commit tags, read once opened, each "Commit tag" with its hash behind its button', async () => {
    const { root, fixture, catalogue } = await open({
      url: '/projects/web/repositories/npmjs/upstream?name=sigstore%2Fcosign%2Fcosign',
      fake: (c) => {
        c.packages['sigstore/cosign/cosign'] = upstreamPackage({
          name: 'sigstore/cosign/cosign', tags: {}, versions: [upstreamVersion({ version: 'v3.1.7' }), upstreamVersion({ version: 'v3.1.6' })],
          total: 4, commitTags: 2, nextCursor: 'MTAw', done: false,
        });
      },
    });
    expect(tableRows(root)).toEqual(['v3.1.7', 'v3.1.6']);
    const box = commitsBox(root)!;
    expect(text(box.querySelector('button[aria-expanded]')!)).toContain('Commit tags 2');
    expect(root.textContent).not.toContain(c1.slice(0, 12));
    // Opened, the disclosure reads the next pages until its commit tags have arrived: they are the list's last.
    catalogue.packages['sigstore/cosign/cosign'] = upstreamPackage({
      name: 'sigstore/cosign/cosign', tags: {}, versions: [commit(c1), commit(c2)], total: 4, commitTags: 2, nextCursor: null, done: true,
    });
    box.querySelector<HTMLButtonElement>('button[aria-expanded]')!.click();
    await settle(fixture);
    await waitUntil(fixture, () => box.querySelectorAll('tbody tr').length === 2, 'the commit tags');
    const names = [...box.querySelectorAll<HTMLElement>('tbody tr th .version')].map(text);
    expect(names).toEqual(['Commit tag', 'Commit tag']);
    expect(box.querySelector('tbody tr th quader-hash-details button')?.getAttribute('aria-label')).toBe('Commit tags of sigstore/cosign/cosign');
    expect(tableRows(root)).toEqual(['v3.1.7', 'v3.1.6']);
    expect([...root.querySelectorAll('tbody tr th')].some((th) => (th.textContent ?? '').includes(c1))).toBe(false);
  });

  it('R-UI-283 an image tagged only by hashes lists its commit tags in the table, each "Commit tag", with no disclosure', async () => {
    const { root } = await open({
      url: '/projects/web/repositories/npmjs/upstream?name=acme%2Fnightly',
      fake: (c) => {
        c.packages['acme/nightly'] = upstreamPackage({ name: 'acme/nightly', tags: {}, versions: [commit(c1), commit(c2)], total: 2, commitTags: 2 });
      },
    });
    expect(tableRows(root)).toEqual(['Commit tag', 'Commit tag']);
    expect(commitsBox(root)).toBeNull();
  });

  it('R-UI-283 a commit tag\'s acts are named "Commit tag" for a screen reader, never by its hash, for a manager and for a reader', async () => {
    for (const manage of [true, false]) {
      const { root } = await open({
        manage,
        url: '/projects/web/repositories/npmjs/upstream?name=acme%2Fnightly',
        fake: (c) => {
          c.packages['acme/nightly'] = upstreamPackage({ name: 'acme/nightly', tags: {}, versions: [commit(c1)], total: 1, commitTags: 1 });
        },
      });
      const row = root.querySelector<HTMLElement>('quader-upstream-package tbody tr')!;
      const names = [
        ...[...row.querySelectorAll('[aria-label]')].map((e) => e.getAttribute('aria-label') ?? ''),
        ...[...row.querySelectorAll('.visually-hidden')].map(text),
      ].filter((n) => n.includes('acme/nightly'));
      expect(names.length, `names of the row's acts, manage ${manage}`).toBeGreaterThan(0);
      expect(names.filter((n) => n.includes(c1.slice(0, 7))), `names of the row's acts, manage ${manage}`).toEqual([]);
      expect(names.every((n) => n.includes('Commit tag')), names.join(' | ')).toBe(true);
      TestBed.resetTestingModule();
    }
  });
});

describe("A model's commit is named by its branches and tags, never by its hash (R-UI-283, R-CUR-018)", () => {
  const head = '6e7f'.repeat(10);
  const older = '7f80'.repeat(10);
  /** Every text, control's name and title that holds the hash's first digits. */
  const hashesIn = (el: HTMLElement): string[] =>
    [el.textContent ?? '', ...[...el.querySelectorAll('[aria-label], [title]')].flatMap((e) => [e.getAttribute('aria-label') ?? '', e.getAttribute('title') ?? ''])].filter(
      (t) => t.includes(head.slice(0, 7)) || t.includes(older.slice(0, 7)),
    );

  it('R-CUR-018 R-UI-283 the versions of a model read by the refs the upstream names them by, else by their date, in the row and in the names of its acts', async () => {
    const { root } = await open({
      manage: true,
      format: 'huggingface',
      url: '/projects/web/repositories/npmjs/upstream?name=acme%2Fsupport-chat',
      fake: (c) => {
        c.packages['acme/support-chat'] = upstreamPackage({
          name: 'acme/support-chat',
          tags: { main: head, 'v1.0': head },
          versions: [upstreamVersion({ version: head }), upstreamVersion({ version: older, published: '2026-10-02T09:00:00Z' })],
        });
      },
    });
    const names = [...root.querySelectorAll<HTMLElement>('quader-upstream-package tbody tr th .version')].map(text);
    expect(names[0]).toBe('main, v1.0');
    expect(names[1]).toMatch(/^Commit from /);
    expect(text(root.querySelector('quader-upstream-package label[for^="vf-"]')!)).toBe('Filter commits');
    expect(hashesIn(root.querySelector<HTMLElement>('quader-upstream-package')!)).toEqual([]);
  });

  it('R-CUR-018 R-UI-283 a request for a commit reads "Commit", its hash behind the button', async () => {
    const { root, fixture } = await open({
      manage: true,
      format: 'huggingface',
      fake: (_c, requests) => {
        requests.requests = [deliveryRequest({ name: 'acme/support-chat', version: head, examined: [{ version: head, fetchedAt: '2026-11-24T07:01:00Z', files: 1 }] })];
      },
    });
    const panel = root.querySelector<HTMLElement>('[data-testid="upstream-requests"]')!;
    expect(text(panel)).toContain('acme/support-chat Commit');
    expect(text(panel)).toContain('Examined Commit');
    expect(hashesIn(panel)).toEqual([]);
    panel.querySelector<HTMLButtonElement>('quader-hash-details button')!.click();
    await settle(fixture);
    expect(text(document.querySelector('.hash-facts')!)).toContain(head);
  });
});

describe('Read the index of a Debian remote (R-DEB-036)', () => {
  const debCaps = (c: FakeUpstreamCatalogueApi) => {
    c.capsAnswer = catalogueCaps({ search: 'index', levels: ['suite', 'component', 'architecture'], searchHint: 'aptIndex' });
  };

  it('R-DEB-036 R-UI-213 Read the index of a suite starts one row and follows it in place every 3 s; when it ends, the list is read again', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
    try {
      const { root, fixture, catalogue, downloads } = await open({ format: 'deb', url: '/projects/web/repositories/npmjs/upstream?level=trixie', fake: debCaps });
      const start = root.querySelector<HTMLButtonElement>('[data-testid="upstream-read-index"]')!;
      expect(text(start)).toBe('Read the index');
      start.click();
      await settle(fixture);
      expect(downloads.starts).toEqual([{ level: 'index', section: 'trixie' }]);
      const status = () => root.querySelector<HTMLElement>('[data-testid="upstream-index-read"]')!;
      expect(text(status())).toBe('Reading the index of trixie from the upstream.');
      expect(status().querySelector('quader-loading quader-spinner')).toBeTruthy();
      expect(start.disabled).toBe(true);
      const levelReads = () => catalogue.calls.filter((c) => c === 'level trixie').length;
      const before = levelReads();
      downloads.rows = downloads.rows.map((r) => ({ ...r, state: 'done', outcome: 'completed', files: 3, stored: 3 }));
      vi.advanceTimersByTime(3_000);
      await settle(fixture);
      expect(text(status().querySelector('.index-read-line span:not(.material-icons)')!)).toBe('The index of trixie is read, and the search finds its packages. Index files read anew: 3 of 3.');
      expect(levelReads()).toBeGreaterThan(before);
      expect(start.disabled).toBe(false);
    } finally {
      vi.useRealTimers();
    }
  });

  it('R-DEB-036 a suite entered at a root that lists none is read and opened; a failed read says why; a reader without the fill right is offered none', async () => {
    const { root, fixture, downloads } = await open({ format: 'deb', fake: debCaps });
    const form = root.querySelector<HTMLFormElement>('form.enter-level')!;
    const field = form.querySelector<HTMLInputElement>('input')!;
    field.value = 'bookworm';
    field.dispatchEvent(new Event('input'));
    await settle(fixture);
    form.querySelector<HTMLButtonElement>('[data-testid="upstream-read-index-root"]')!.click();
    await settle(fixture);
    expect(downloads.starts).toEqual([{ level: 'index', section: 'bookworm' }]);
    expect(fixture.componentRef.injector.get(Router).url).toBe('/projects/web/repositories/npmjs/upstream?level=bookworm');
    const detail = 'No key of deb.upstreamKeys verifies the release of dists/bookworm; Quader reads no index of it.';
    const code = 'deb_upstream_signature_invalid';
    downloads.rows = downloads.rows.map((r) => ({ ...r, state: 'failed', failure: { ...(r.failure ?? {}), class: 'integrity', code, detail } as typeof r.failure }));
    await waitUntil(fixture, () => !!root.querySelector('[data-testid="upstream-index-read"] .banner-warning'), 'the failed read', 6_000);
    // The screen's sentence comes from the failure's code; the server's English is only a technical detail (R-UI-214).
    const banner = root.querySelector('[data-testid="upstream-index-read"] .banner-warning')!;
    expect(text(banner.querySelector('p')!)).toBe(
      "Reading the index of bookworm failed. No key of the repository's upstream keys verifies the upstream's release, so Quader read none of its indexes. A Maintainer or Owner can check the upstream keys in the repository's settings.",
    );
    expect(text(banner.querySelector('[data-testid="technical-details"]')!)).toBe(`${detail} ${code}`);
    await expectAccessible(root);

    const reader = await open({
      format: 'deb',
      url: '/projects/web/repositories/npmjs/upstream?level=trixie',
      fake: (c) => {
        debCaps(c);
        (TestBed.inject(SessionApi) as FakeSessionApi).allow = () => false;
      },
    });
    expect(reader.root.querySelector('[data-testid="upstream-read-index"]')).toBeNull();
  });

  it('R-DEB-036 a component the release names and Quader has not read says so, with its own Read the index; a reader sees the word alone', async () => {
    const suite = (c: FakeUpstreamCatalogueApi) => {
      debCaps(c);
      c.levels['trixie'] = {
        levels: ['contrib', 'main', 'non-free'], unread: ['contrib', 'non-free'], packages: [], total: 3, nextCursor: null, done: true,
        note: null,
        withheld: null, unknown: null,
      };
    };
    const { root, fixture, downloads } = await open({ format: 'deb', url: '/projects/web/repositories/npmjs/upstream?level=trixie', fake: suite });
    const rows = [...root.querySelectorAll<HTMLElement>('.level-children li')];
    expect(rows.map((li) => text(li))).toEqual(['contrib not read yet Read the index', 'main', 'non-free not read yet Read the index']);
    const read = rows[2]!.querySelector<HTMLButtonElement>('[data-testid="upstream-read-index-level"]')!;
    expect(read.getAttribute('aria-label')).toBe('Read the index of trixie / non-free');
    read.click();
    await settle(fixture);
    expect(downloads.starts).toEqual([{ level: 'index', section: 'trixie/non-free' }]);
    expect(text(root.querySelector('[data-testid="upstream-index-read"]')!)).toBe('Reading the index of trixie / non-free from the upstream.');
    await expectAccessible(root);

    const reader = await open({
      format: 'deb',
      url: '/projects/web/repositories/npmjs/upstream?level=trixie',
      fake: (c) => {
        suite(c);
        (TestBed.inject(SessionApi) as FakeSessionApi).allow = () => false;
      },
    });
    expect([...reader.root.querySelectorAll('.level-children li')].map((li) => text(li))).toEqual(['contrib not read yet', 'main', 'non-free not read yet']);
    expect(reader.root.querySelector('[data-testid="upstream-read-index-level"]')).toBeNull();
  });
});

describe('The strip of a remote repository with the tab Upstream', () => {
  async function page(repo: object, options: { tab?: 'content' | 'upstream'; open?: number } = {}) {
    const r = await renderScreen(RepositoryContent, {
      inputs: { project: 'web', key: (repo as { key: string }).key, ...(options.tab ? { tab: options.tab } : {}) },
      setup: (get) => {
        const catalog = get(RepositoriesApi) as FakeRepositoriesApi;
        catalog.repositories = [...catalog.repositories, repo as never];
        catalog.formatsResult = [PACKAGE_FORMAT];
        const reqs = get(DeliveryRequestsApi) as FakeDeliveryRequestsApi;
        reqs.requests = Array.from({ length: options.open ?? 0 }, (_, i) => deliveryRequest({ id: `r-${i}`, name: `p-${i}` }));
        (get(UpstreamCatalogueApi) as FakeUpstreamCatalogueApi).capsAnswer = catalogueCaps({ openRequests: options.open ?? 0, maySetRules: true });
      },
    });
    await settle(r.fixture);
    return r;
  }

  it('R-CUR-018 Upstream carries the count of open requests for those who may answer them, and the tab shows the catalogue', async () => {
    const content = await page(REMOTE, { open: 3 });
    expect([...content.root.querySelectorAll('quader-repository-tabs a.tab-link')].map((a) => text(a))).toEqual(['Packages', 'Upstream 3', 'Downloads', 'Cleanup', 'Details']);
    const { root } = await page(REMOTE, { tab: 'upstream', open: 2 });
    const links = [...root.querySelectorAll<HTMLAnchorElement>('quader-repository-tabs a.tab-link')];
    expect(links[1]!.getAttribute('aria-current')).toBe('page');
    expect(text(links[1]!)).toBe('Upstream 2');
    expect(root.querySelector('quader-remote-upstream')).not.toBeNull();
    expect(root.querySelector('quader-repository-items')).toBeNull();
    expect(DELIVERED.delivered).toBe(true);
  });

  it('R-CUR-018 the address of the tab Upstream of a local repository leads to its content', async () => {
    const { root, get } = await page(LOCAL, { tab: 'upstream' });
    expect(root.querySelector('quader-remote-upstream')).toBeNull();
    expect(get(Router).url).toBe('/projects/web/repositories/npm-local');
  });
});
