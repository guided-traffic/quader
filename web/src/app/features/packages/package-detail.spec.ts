import { TestBed } from '@angular/core/testing';
import { ApiError } from '../../api/problem';
import { Router } from '@angular/router';
import { PackagesApi } from '../../api/packages-api';
import { DATASET_PACKAGE, DEB_PACKAGE, FakePackagesApi, MODEL_PACKAGE, ansibleDocsFixture, ansibleFixture, datasetFixture, debFixture, modelFixture, ociFixture, ociImagesFixture } from '../../api/testing/fakes-packages';
import { FakeRemoteDownloadsApi, downloadRow } from '../../api/testing/fakes-remote-downloads';
import { RemoteDownloadsApi } from '../../api/remote-downloads-api';
import { LIVE_FAST_MS } from '../../core/live-refresh';
import { clamavFixture } from '../../api/testing/fakes-clamav';
import { malwareSummary } from '../../api/testing/fakes-malware';
import { FakeVulnerabilitiesApi, sampleGrade } from '../../api/testing/fakes-vulnerabilities';
import { VulnerabilitiesApi, VulnerabilityGrade } from '../../api/vulnerabilities-api';
import { buttonByText, expectAccessible, inProject, renderScreen, settle, steppedClock, text } from '../../testing/screen';
import { SEARCH_DEBOUNCE_MS } from '../../shared/ui/list-head';
import { vi } from 'vitest';
import { ClientSetupReads } from '../../api/package-reads';
import { FakeClientSetupReads } from '../../api/testing/fakes-packages';
import { spokenText } from '../../testing/axe';
import { PackageDetail } from './package-detail';
import { RepositoriesApi } from '../../api/repositories-api';
import { FakeRepositoriesApi, GENERIC_FORMAT, OCI_FORMAT } from '../../api/testing/fakes-catalog';
import { PackageMemory } from './package-memory';
import { VERSION_PAGE } from '../../views/packages/package-versions-model';

type Opened = Awaited<ReturnType<typeof open>>;

async function open(
  inputs: Record<string, unknown> = {},
  setup?: (fake: FakePackagesApi, vulns: FakeVulnerabilitiesApi) => void,
  name = '@team-a/ui',
) {
  const r = await renderScreen(
    PackageDetail,
    inProject({
      inputs: { format: 'npm', name, ...inputs },
      setup: (get) => setup?.(get(PackagesApi) as FakePackagesApi, get(VulnerabilitiesApi) as FakeVulnerabilitiesApi),
    }),
  );
  return { ...r, fake: r.get(PackagesApi) as FakePackagesApi };
}

async function set(r: Opened, inputs: Record<string, unknown>) {
  for (const [k, v] of Object.entries(inputs)) r.fixture.componentRef.setInput(k, v);
  await settle(r.fixture);
}

const rows = (r: Opened) => [...r.root.querySelectorAll('.pkg-versions tbody tr')];
const versions = (r: Opened) => rows(r).map((tr) => text(tr.querySelector('th a')!));
const headers = (r: Opened) =>
  [...r.root.querySelectorAll('.pkg-versions thead th')].map((th) =>
    text(th)
      .replace(/info$/, '')
      .replace(/(arrow_downward|arrow_upward|unfold_more)$/, ''),
  );
const filter = (r: Opened) => r.root.querySelector<HTMLInputElement>('.versions-filter input')!;

/** Thirty-five versions of `@team-a/ui`, 1.0.0 to 1.34.0, published a day apart. */
function many(fake: FakePackagesApi): void {
  const template = fake.versionList.find((v) => v.version === '1.4.0')!;
  fake.versionList = fake.versionList.filter((v) => v.packageId !== template.packageId);
  for (let i = 0; i < 35; i++) {
    fake.versionList.push({
      ...template,
      version: `1.${i}.0`,
      publishedAt: new Date(Date.UTC(2026, 9, 1 + i)).toISOString(),
      sizeBytes: 1000 + i,
      lastDownloadedAt: i % 2 === 0 ? new Date(Date.UTC(2026, 10, 1 + i % 17)).toISOString() : null,
    });
  }
}

describe('The package page: its versions (R-UI-110)', () => {
  it('R-UI-007 R-UI-110 opens on the versions as a table, the highest version first, with the description in the header', async () => {
    const r = await open();
    expect(text(r.root.querySelector('h1')!)).toBe('@team-a/ui');
    expect(text(r.root.querySelector('.page-header-description')!)).toBe('Shared UI components');
    expect(versions(r)).toEqual(['1.5.0-beta.1', '1.4.0', '1.3.0']);
    expect(headers(r)).toEqual(['Version', 'Published', 'Last download', 'Actions']);
    expect(r.root.querySelector('[role="tab"]')).toBeNull();
    expect(r.root.querySelector('select')).toBeNull();
    await expectAccessible(r.root);
  });

  it('R-UI-110 a row carries its distribution tags and the pre-release mark beside the version, and no digest', async () => {
    const r = await open();
    const row = (v: string) => rows(r).find((tr) => text(tr.querySelector('th a')!) === v)!;
    expect([...row('1.4.0').querySelectorAll('th .badge')].map((b) => text(b))).toEqual(['latest']);
    expect([...row('1.5.0-beta.1').querySelectorAll('th .badge')].map((b) => text(b))).toEqual(['next', 'Pre-release']);
    expect(row('1.3.0').querySelectorAll('th .badge')).toHaveLength(0);
    expect(text(r.root.querySelector('.pkg-versions')!)).not.toMatch(/sha256:/);
    // The tag's badge is the tab Upstream's (dist-tags.ts, Q-UI-1190): its tooltip says what it is, also to assistive technology.
    const latest = row('1.4.0').querySelector<HTMLElement>('th .dist-tag')!;
    const described = document.getElementById(latest.getAttribute('aria-describedby') ?? '')?.textContent ?? '';
    expect(described).toMatch(/^npm tag “latest”: npm install \S+@latest installs this version\.$/);
  });

  it('R-UI-110 R-API-065 R-UI-222 a row says how large the version is under it, when it was published, when a client last downloaded it, or that none did, and how often', async () => {
    const r = await open();
    const row = (v: string) => rows(r).find((tr) => text(tr.querySelector('th a')!) === v)!;
    const cells = (v: string) => [...row(v).querySelectorAll('td')];
    const [published, fetched] = cells('1.4.0');
    // The size is a muted line under the version, no column of its own (Q-UI-450).
    expect(text(row('1.4.0').querySelector('th .secondary.size-line')!)).toBe('47.1 KiB');
    // The downloads of every format's table, under the last download (R-UI-222).
    expect(text(fetched!.querySelector('[data-testid="version-downloads"]')!)).toBe('410 downloads');
    expect(published!.querySelector('time')?.getAttribute('datetime')).toBe('2026-10-20T09:12:44.512Z');
    expect(fetched!.querySelector('time')?.getAttribute('datetime')).toBe('2026-11-17T16:40:02.118Z');
    expect(text(cells('1.3.0')[1]!.querySelector('.muted')!)).toBe('Never');
  });

  it('R-UI-111 a version links to its own page, the version after an @ in the last segment of the address', async () => {
    const r = await open();
    const hrefs = rows(r).map((tr) => tr.querySelector('th a')!.getAttribute('href'));
    expect(hrefs).toEqual([
      '/projects/web/packages/npm/@team-a/ui@1.5.0-beta.1',
      '/projects/web/packages/npm/@team-a/ui@1.4.0',
      '/projects/web/packages/npm/@team-a/ui@1.3.0',
    ]);
    expect(r.root.querySelector('.pkg-meta a')?.getAttribute('href')).toBe('/projects/web/packages/npm/@team-a/ui@1.4.0');
  });

  it('R-UI-110 R-UI-112 with grades the column Vulnerabilities shows each version\'s grade, total and fixable findings; without them there is no column', async () => {
    const graded = await open({}, (_, v) =>
      v.packageReports.set('pkg_01JBQ6V7S3K9', {
        packageId: 'pkg_01JBQ6V7S3K9',
        versions: [
          { version: '1.4.0', grade: sampleGrade('E', { critical: 13, high: 160, medium: 113, low: 16, unknown: 843 }, { fixable: 112 }) },
          { version: '1.3.0', grade: sampleGrade('N/A') },
        ],
      }),
    );
    expect(headers(graded)).toEqual(['Version', 'Vulnerabilities', 'Published', 'Last download', 'Actions']);
    const cell = (v: string) => rows(graded).find((tr) => text(tr.querySelector('th a')!) === v)!.querySelectorAll('td')[0]!;
    expect(text(cell('1.4.0').querySelector('.grade-text')!)).toBe('Grade E · 1,145 vulnerabilities · 112 fixable');
    expect(text(cell('1.3.0').querySelector('.grade-text')!)).toBe('Grade N/A · Vulnerability scan off');
    await expectAccessible(graded.root);
    const plain = await open();
    expect(headers(plain)).not.toContain('Vulnerabilities');
    // Every version of a format that is not scanned: no column (Q-UI-377); every version queued: the column, with why (Q-UI-1121).
    const na = (state: VulnerabilityGrade['state']) => sampleGrade('N/A', {}, { state });
    const unscanned = await open({}, (_, v) =>
      v.packageReports.set('pkg_01JBQ6V7S3K9', {
        packageId: 'pkg_01JBQ6V7S3K9',
        versions: [{ version: '1.4.0', grade: na('format_not_scanned') }, { version: '1.3.0', grade: na('format_not_scanned') }],
      }),
    );
    expect(headers(unscanned)).not.toContain('Vulnerabilities');
    const queued = await open({}, (_, v) =>
      v.packageReports.set('pkg_01JBQ6V7S3K9', {
        packageId: 'pkg_01JBQ6V7S3K9',
        versions: [{ version: '1.4.0', grade: na('queued') }, { version: '1.3.0', grade: na('no_scanner') }],
      }),
    );
    expect(headers(queued)).toContain('Vulnerabilities');
  });

  it('R-UI-110 the filter narrows the rows as one types, by version and by tag, and the address follows without a new entry', async () => {
    const r = await open();
    const navigate = vi.spyOn(TestBed.inject(Router), 'navigate').mockResolvedValue(true);
    filter(r).value = 'beta';
    filter(r).dispatchEvent(new Event('input', { bubbles: true }));
    await settle(r.fixture);
    expect(versions(r)).toEqual(['1.5.0-beta.1']);
    expect(text(r.root.querySelector('.versions-count')!)).toBe('1 of 3 versions');
    expect(navigate).toHaveBeenCalledWith([], { queryParams: { q: 'beta' }, queryParamsHandling: 'merge', replaceUrl: true });
    await set(r, { q: 'latest' });
    expect(versions(r)).toEqual(['1.4.0']);
    await set(r, { q: 'zzz' });
    expect(rows(r)).toHaveLength(0);
    expect(text(r.root.querySelector('.pkg-versions')!)).toContain('No version matches “zzz”.');
  });

  it('R-UI-110 R-UI-255 with grades and malware states the pair Vulnerabilities and Malware scan and the column Security for both, each sorting by the grade', async () => {
    const r = await open({}, (fake, v) => {
      fake.versionList = fake.versionList.map((x) => ({ ...x, listMalware: malwareSummary() }));
      v.packageReports.set('pkg_01JBQ6V7S3K9', {
        packageId: 'pkg_01JBQ6V7S3K9',
        versions: [{ version: '1.4.0', grade: sampleGrade('E', { critical: 13, high: 160 }, { fixable: 112 }) }],
      });
    });
    // The rows carry both forms; the table shows the one that fits its room (Q-UI-1708).
    expect(headers(r)).toEqual(['Version', 'Vulnerabilities', 'Malware scan', 'Security', 'Published', 'Last download', 'Actions']);
    const lines = (version: string) => [
      ...rows(r).find((tr) => text(tr.querySelector('th a')!) === version)!.querySelectorAll('td')[2]!.querySelectorAll('.security-line'),
    ];
    expect(text(lines('1.4.0')[0]!.querySelector('.grade-text')!)).toBe('Grade E · 173 vulnerabilities · 112 fixable');
    expect(lines('1.4.0')[1]!.querySelector('quader-malware-mark')).not.toBeNull();
    // A version without a grade: the dash on the grade's line, its malware scan's word under it.
    expect(lines('1.3.0')[1]!.querySelector('quader-malware-mark')).not.toBeNull();
    const navigate = vi.spyOn(TestBed.inject(Router), 'navigate').mockResolvedValue(true);
    for (const label of ['Security', 'Vulnerabilities']) {
      [...r.root.querySelectorAll<HTMLButtonElement>('.pkg-versions thead button.th-sort')].find((b) => text(b).startsWith(label))!.click();
      expect(navigate).toHaveBeenLastCalledWith([], { queryParams: { sort: 'vulnerabilities' }, queryParamsHandling: 'merge' });
    }
    await expectAccessible(r.root);
  });

  it.each([
    ['npm', '@team-a/ui', 'versions'],
    ['oci', 'team/app', 'images'],
    ['huggingface', MODEL_PACKAGE.name, 'commits'],
  ])('R-BAS-104 R-UI-110 a list the application does not hold says what is missing and who shows it, with nothing to filter: %s', async (format, name, what) => {
    const r = await open({ format }, (fake) => {
      if (format === 'oci') ociFixture(fake);
      if (format === 'huggingface') modelFixture(fake);
      vi.spyOn(fake, 'versions').mockReturnValue(async () => ({ items: [], nextCursor: null, leftOut: true }));
    }, name);
    const shown = text(r.root.querySelector('.pkg-versions')!);
    expect(shown).toContain(`The list of ${what} does not fit this Bastion's catalogue. The main installation shows it.`);
    expect(r.root.querySelector('.versions-filter')).toBeNull();
  });

  it('R-UI-110 the columns sort in the browser and the sort is the address\'s; the default is left out of it', async () => {
    const r = await open();
    const navigate = vi.spyOn(TestBed.inject(Router), 'navigate').mockResolvedValue(true);
    const sortButton = (label: string) =>
      [...r.root.querySelectorAll<HTMLButtonElement>('.pkg-versions thead button.th-sort')].find((b) => text(b).startsWith(label))!;
    sortButton('Published').click();
    expect(navigate).toHaveBeenCalledWith([], { queryParams: { sort: 'published' }, queryParamsHandling: 'merge' });
    await set(r, { sort: '-fetched' });
    expect(versions(r)).toEqual(['1.4.0', '1.5.0-beta.1', '1.3.0']);
    // The size has no column and no sort (Q-UI-450): its old address is the default order.
    await set(r, { sort: 'size' });
    expect(versions(r)).toEqual(['1.5.0-beta.1', '1.4.0', '1.3.0']);
    expect(r.root.querySelector('.pkg-versions th[aria-sort="ascending"], .pkg-versions th[aria-sort="descending"]')?.textContent).toContain('Version');
    sortButton('Version').click();
    // The second click on the sorted column turns it: the lowest version first.
    expect(navigate).toHaveBeenLastCalledWith([], { queryParams: { sort: 'version' }, queryParamsHandling: 'merge' });
  });

  it('R-UI-110 shows 50 versions at first and 50 more with each Show more; a new search starts at 50 again', async () => {
    const r = await open({}, (fake) => {
      many(fake);
      for (let i = 35; i < 120; i++) {
        fake.versionList.push({ ...fake.versionList.at(-1)!, version: `2.${i}.0` });
      }
    });
    expect(rows(r)).toHaveLength(VERSION_PAGE);
    buttonByText(r.root, 'Load more').click();
    await settle(r.fixture);
    expect(rows(r)).toHaveLength(2 * VERSION_PAGE);
    await set(r, { q: '.' });
    expect(rows(r)).toHaveLength(VERSION_PAGE);
  });

  it('R-UI-110 the column Repositories appears only where the versions are held by different repositories', async () => {
    const same = await open();
    expect(headers(same)).not.toContain('Repositories');
    expect(same.root.querySelector('quader-data-table.versions-table')!.classList).not.toContain('with-holders');
    const differ = await open({}, (fake) => {
      const v = fake.versionList.find((x) => x.version === '1.3.0')!;
      v.repositories = [
        { key: 'web/npm-remote', class: 'remote', publishedAt: v.publishedAt, arrivedBy: 'fetch', available: true, badge: false },
        { key: 'ops/npm-cache', class: 'remote', publishedAt: v.publishedAt, arrivedBy: 'fetch', available: true, badge: false },
      ];
    });
    expect(headers(differ)).toContain('Repositories');
    // The table with the column keeps 8 px each side (Q-UI-2057).
    expect(differ.root.querySelector('quader-data-table.versions-table')!.classList).toContain('with-holders');
    const cell = rows(differ).find((tr) => text(tr.querySelector('th a')!) === '1.3.0')!.querySelector('td.wrap')!;
    expect(text(cell)).toBe('npm-remote, ops/npm-cache');
    const [own, other] = [...cell.querySelectorAll('a')];
    expect(own!.getAttribute('href')).toBe('/projects/web/repositories/npm-remote');
    expect(own!.querySelector('wbr')).toBeNull();
    // A repository of another project may break after its project, never inside its key's words (Q-UI-2057).
    expect(other!.getAttribute('href')).toBe('/projects/ops/repositories/npm-cache');
    expect([...other!.childNodes].filter((n) => n.nodeType !== Node.COMMENT_NODE).map((n) => n.textContent || n.nodeName)).toEqual(['ops/', 'WBR', 'npm-cache']);
  });

  it('R-UI-110 R-UI-008 the README of the latest version follows the table; a package without one asks for none', async () => {
    const r = await open();
    expect(text(r.root.querySelector('.pkg-readme h2')!)).toBe('README of 1.4.0');
    expect(r.root.querySelector('.pkg-readme quader-package-readme .readme h1')?.textContent).toBe('@team-a/ui');
    expect(r.fake.readmeCalls).toEqual(['pkg_01JBQ6V7S3K9@1.4.0']);
    const none = await open({}, undefined, 'left-pad');
    expect(none.root.querySelector('.pkg-readme')).toBeNull();
    expect(none.fake.readmeCalls).toEqual([]);
  });

  it('R-UI-110 the facts of the package are its Details, closed: the repositories with links, the keywords, the downloads', async () => {
    const r = await open();
    const details = r.root.querySelector('quader-disclosure.pkg-details')!;
    expect(text(details)).toContain('Details');
    expect([...details.querySelectorAll('dd .plain-list a')].map((a) => a.getAttribute('href'))).toEqual([
      '/projects/web/repositories/npm-local',
      '/projects/web/repositories/npm-all',
    ]);
    // The keywords are the chips of a version's page (R-UI-221).
    expect([...details.querySelectorAll('quader-package-tags a')].map((a) => text(a))).toEqual(['ui', 'components']);
    expect(text(details)).toContain('1,832');
  });

  it('R-UI-007 opening the page records the package in "recently viewed"', async () => {
    const r = await open();
    expect(r.get(PackageMemory).recent()[0]).toEqual({ format: 'npm', name: '@team-a/ui' });
  });

  it('R-UI-006 R-UI-007 the header names the format by its name, OCI (Docker), not by its key', async () => {
    const r = await renderScreen(
      PackageDetail,
      inProject({
        inputs: { format: 'oci', name: 'team/app' },
        setup: (get) => {
          (get(RepositoriesApi) as FakeRepositoriesApi).formatsResult = [GENERIC_FORMAT, OCI_FORMAT];
          ociFixture(get(PackagesApi) as FakePackagesApi);
        },
      }),
    );
    expect(text(r.root.querySelector('.type-badge')!)).toBe('OCI (Docker)');
  });

  it('R-UI-283 an image whose tags are hashes has its Pull named by its first tag that is a name, else Commit tag, never by a hash', async () => {
    const r = await open({ format: 'oci' }, (fake) => {
      ociImagesFixture(fake, [['076e1794aa2de8bde4445d532c7910cebb94ab6a', 'stable'], ['4f2a9c1d3e5b7a90c2d4e6f8a1b3c5d7e9f0a2b4']]);
    }, 'team/app');
    const buttons = [...r.root.querySelectorAll<HTMLButtonElement>('.pkg-versions tbody quader-client-command-menu button')];
    expect(buttons.map((b) => spokenText(b)).sort()).toEqual(['Commit tag: Pull', 'stable: Pull']);
  });

  it('R-UI-269 every image of an image\'s page has its Pull, whose panel reads its leading tag and pulls by the image\'s digest too', async () => {
    const r = await open({ format: 'oci' }, (fake) => {
      ociImagesFixture(fake, [['5.4.7', 'latest'], ['5.4.6']]);
      for (const v of fake.versionList) if (v.format === 'oci') v.metadata = { ...v.metadata, kind: 'image' };
    }, 'team/app');
    document.body.appendChild(r.root);
    const setup = r.get(ClientSetupReads) as FakeClientSetupReads;
    const buttons = [...r.root.querySelectorAll<HTMLButtonElement>('.pkg-versions tbody quader-client-command-menu button')];
    expect(buttons.map((b) => spokenText(b))).toEqual(['5.4.7: Pull', '5.4.6: Pull']);
    buttons[0]!.click();
    await settle(r.fixture);
    const panel = document.getElementById(buttons[0]!.getAttribute('aria-controls')!)!;
    expect([...panel.querySelectorAll('[role="tab"]')].map((t) => text(t))).toEqual(['Docker', 'Podman']);
    expect(text(panel)).toContain('By digest');
    // The tag's pull and the pull by digest (the package without a version, the digest after its reference), through its repository.
    expect(setup.calls.filter((c) => c.query.client === 'docker').map((c) => `${c.repository} ${c.query.version}`)).toEqual(['web/oci-local 5.4.7', 'web/oci-local undefined']);
    buttons[0]!.click();
    await settle(r.fixture);
    r.root.remove();
  });

  it('R-UI-216 R-UI-110 an image only remote repositories hold reads Fetched by its rows, also while its newest version cannot be read', async () => {
    const remoteOnly = (fake: FakePackagesApi): void => {
      ociImagesFixture(fake, [['5.4.7', 'latest'], ['5.4.6']], []);
      for (const v of fake.versionList) {
        if (v.format !== 'oci') continue;
        v.arrivedBy = 'fetch';
        v.repositories = v.repositories.map((r) => ({ ...r, class: 'remote', arrivedBy: 'fetch' }));
      }
    };
    const failed = await open({ format: 'oci' }, (fake) => {
      remoteOnly(fake);
      fake.version = async () => {
        throw new ApiError(502, null, null, null, { call: { method: 'GET', path: '/api/v1/packages/x/versions/5.4.7' } });
      };
    }, 'team/app');
    expect(headers(failed)).toEqual(['Tag', 'Fetched', 'Last download', 'Actions']);
    expect(text(failed.root.querySelector('[data-testid="error-notice"]')!)).toContain('/versions/5.4.7');
    const read = await open({ format: 'oci' }, remoteOnly, 'team/app');
    expect(headers(read)).toEqual(['Tag', 'Fetched', 'Last download', 'Actions']);
  });

  it('R-UI-110 an image whose rows came differently heads its dates Stored and says under each how it came: pushed, copied, fetched', async () => {
    const r = await open({ format: 'oci' }, (fake) => {
      ociImagesFixture(fake, [['5.4.7', 'latest'], ['5.4.6'], ['5.4.5']], []);
      const came = { '5.4.7': 'upload', '5.4.6': 'copy', '5.4.5': 'fetch' } as const;
      for (const v of fake.versionList) if (v.format === 'oci' && v.version in came) v.arrivedBy = came[v.version as keyof typeof came];
    }, 'team/app');
    expect(headers(r)).toEqual(['Tag', 'Stored', 'Last download', 'Actions']);
    expect(rows(r).map((tr) => text(tr.querySelector('[data-testid="version-arrival"]')!))).toEqual(['Pushed', 'Copied', 'Fetched']);
    // Rows that came one way carry the word once, in the heading.
    const one = await open({ format: 'oci' }, (fake) => ociImagesFixture(fake, [['5.4.7'], ['5.4.6']], []), 'team/app');
    expect(headers(one)).toEqual(['Tag', 'Pushed', 'Last download', 'Actions']);
    expect(one.root.querySelector('[data-testid="version-arrival"]')).toBeNull();
  });

  it("R-GEMS-024 a gem's versions say the platforms of their files, asked with include=platforms; another format's ask none", async () => {
    const gem = (fake: FakePackagesApi): void => {
      const p = fake.packages.find((x) => x.name === '@team-a/ui')!;
      fake.packages = [...fake.packages.filter((x) => x !== p), { ...p, format: 'rubygems', name: 'nokogiri' }];
      const files = (...ps: string[]) => ps.map((platform) => ({ platform, size: 4096, sha256: 'ab'.repeat(32) }));
      const platforms: Record<string, ReturnType<typeof files>> = {
        '1.5.0-beta.1': files('ruby'),
        '1.4.0': files('ruby', 'arm64-darwin', 'x86_64-linux-gnu'),
        '1.3.0': files('ruby', 'x86_64-linux-gnu'),
      };
      fake.versionList = fake.versionList.map((v) =>
        v.packageId === p.id ? { ...v, format: 'rubygems', name: 'nokogiri', metadata: { ...v.metadata, kind: 'rubygems-gem', platforms: platforms[v.version] } } : v,
      );
    };
    const r = await open({ format: 'rubygems' }, gem, 'nokogiri');
    expect(r.fake.versionFilters.at(-1)?.include).toEqual(['platforms']);
    expect(rows(r).map((tr) => text(tr.querySelector('[data-testid="version-platforms"]')!))).toEqual([
      'ruby',
      'ruby · arm64-darwin · x86_64-linux-gnu',
      'ruby · x86_64-linux-gnu',
    ]);
    const npm = await open();
    expect(npm.fake.versionFilters.at(-1)?.include).toBeUndefined();
    expect(npm.root.querySelector('[data-testid="version-platforms"]')).toBeNull();
  });

  it("R-CRAN-024 an R package's versions are marked by the state the server answers: a remote's version its index does not list has no mark", async () => {
    const cran = (states: Record<string, string>) => (fake: FakePackagesApi): void => {
      const p = fake.packages.find((x) => x.name === '@team-a/ui')!;
      fake.packages = [...fake.packages.filter((x) => x !== p), { ...p, format: 'cran', name: 'ggplot2' }];
      fake.versionList = fake.versionList.map((v) => {
        const state = states[v.version];
        return v.packageId === p.id ? { ...v, format: 'cran', name: 'ggplot2', metadata: { kind: 'cran-package', ...(state ? { state } : {}) } } : v;
      });
    };
    const marks = (r: { root: HTMLElement }) =>
      [...r.root.querySelectorAll('[data-testid="cran-version-mark"]')].map((m) => [text(m), m.classList.contains('ok'), m.getAttribute('title')]);
    const local = await open({ format: 'cran' }, cran({ '1.5.0-beta.1': 'current', '1.4.0': 'archived', '1.3.0': 'archived' }), 'ggplot2');
    expect(local.fake.versionFilters.at(-1)?.include).toEqual(['state']);
    const archived = ['Archived', false, "Still installable by its version, through the repository's archive."];
    expect(marks(local)).toEqual([['Current', true, 'The index lists this version: install.packages installs it.'], archived, archived]);
    // A remote that holds only versions its upstream replaced: none is the one install.packages installs, and no tip says so.
    const remote = await open({ format: 'cran' }, cran({}), 'ggplot2');
    expect(rows(remote)).toHaveLength(3);
    expect(marks(remote)).toEqual([]);
  });

  it('R-UI-007 R-UI-003 an unknown package shows the no-access state, which never says whether it exists, and offers no explanation', async () => {
    const r = await open({}, undefined, 'no-such-package');
    const state = r.root.querySelector('[data-testid="no-access"]')!;
    expect(text(state.querySelector('h2')!)).toBe('Not found, or no access');
    expect(text(state)).toContain('This package does not exist in this project, or you may not read it.');
    // A package's page names no repository the explainer could be asked about (Q-UI-1813).
    expect(state.querySelector('[data-testid="no-access-explain"]')).toBeNull();
    expect(r.root.querySelector('quader-error-notice')).toBeNull();
    await expectAccessible(r.root);
  });

  it('R-UI-007 R-UI-110 an image\'s page counts its tags and lists one row per image with every tag, found by any of them, and the images counted', async () => {
    const r = await open({ format: 'oci' }, (fake) => {
      ociImagesFixture(fake, [['5.4.7', '5.4', '5', 'latest', 'stable', 'sha-f00cf6c'], ['5.4.6', 'sha-6b24a87'], ['5.4.5', 'sha-ed7fd56']], [1]);
    }, 'team/app');
    expect(r.fake.versionFilters.at(-1)).toEqual({ sort: '-version', group: 'content' });
    expect(text(r.root.querySelector('.pkg-meta .dot-separated')!)).toMatch(/^10 tags\s*Latest 5\.4\.7$/);
    // The image's date is Pushed (R-UI-222, Q-UI-1314); its digest is a detail behind the checksums button of its row (R-UI-283).
    expect(headers(r)).toEqual(['Tag', 'Pushed', 'Last download', 'Actions']);
    expect(versions(r)).toEqual(['5.4.7', '5.4.6', '5.4.5']);
    expect(rows(r)[0]!.querySelector('th .size-line quader-hash-details button')!.getAttribute('aria-label')).toBe('Checksums of 5.4.7');
    expect(text(r.root.querySelector('.pkg-versions')!)).not.toMatch(/[0-9a-f]{12}/);
    // Every name of the image, none counted away; its commit tag stands beside the digest, and the filter finds it.
    const others = (tr: Element) => [...tr.querySelectorAll('.other [translate="no"]')].map((t) => text(t));
    expect(others(rows(r)[0]!)).toEqual(['5.4', '5', 'latest', 'stable']);
    expect(rows(r)[1]!.querySelector('[data-testid="signature-badge"]')?.getAttribute('data-state')).toBe('verified_internal');
    expect(text(r.root.querySelector('.pkg-versions')!)).not.toMatch(/sha256:/);
    expect(filter(r).getAttribute('aria-label')).toBe('Filter tags');
    filter(r).value = 'sha-6b2';
    filter(r).dispatchEvent(new Event('input'));
    await settle(r.fixture);
    expect(versions(r)).toEqual(['5.4.6']);
    expect(text(r.root.querySelector('.versions-count')!)).toBe('1 of 3 images');
    filter(r).value = 'nothing-like-it';
    filter(r).dispatchEvent(new Event('input'));
    await settle(r.fixture);
    expect(text(r.root.querySelector('.pkg-versions')!)).toContain('No image has a tag that matches “nothing-like-it”.');
    await expectAccessible(r.root);
  });

  it('R-UI-110 a filtered image names its leading tag and the tags that hold the text; a button shows the others, and the next text closes it', async () => {
    const r = await open({ format: 'oci' }, (fake) => {
      ociImagesFixture(fake, [['5.4.7', '5.4', '5', 'latest', 'stable', 'sha-f00cf6c'], ['4.0.0', 'lts-4', 'LTS']]);
    }, 'team/app');
    const others = (i: number) => [...rows(r)[i]!.querySelectorAll('.other [translate="no"]')].map((t) => text(t));
    const button = (i: number) => rows(r)[i]!.querySelector<HTMLButtonElement>('quader-image-tags button');
    const type = async (value: string) => {
      filter(r).value = value;
      filter(r).dispatchEvent(new Event('input'));
      await settle(r.fixture);
    };
    // Without a text every tag stands there, and no button.
    expect(others(0)).toEqual(['5.4', '5', 'latest', 'stable']);
    expect(button(0)).toBeNull();
    await type('lts');
    expect(versions(r)).toEqual(['4.0.0']);
    expect([...others(0)].sort()).toEqual(['LTS', 'lts-4']);
    expect(button(0)).toBeNull();
    await type('sta');
    expect(others(0)).toEqual(['stable']);
    expect(spokenText(button(0)!)).toBe('+3 more: Other tags of team/app 5.4.7');
    expect(button(0)!.getAttribute('aria-expanded')).toBe('false');
    button(0)!.focus();
    button(0)!.click();
    await settle(r.fixture);
    expect(others(0)).toEqual(['stable', '5.4', '5', 'latest']);
    expect(button(0)!.getAttribute('aria-expanded')).toBe('true');
    expect(document.activeElement).toBe(button(0));
    await expectAccessible(r.root);
    // The leading tag alone holds the text: the others are counted.
    await type('5.4.7');
    expect(others(0)).toEqual([]);
    expect(button(0)!.getAttribute('aria-expanded')).toBe('false');
    expect(spokenText(button(0)!)).toContain('+4 more');
  });

  describe('An image whose pipeline tags each build with its commit (R-UI-283)', () => {
    const commits = ['076e1794aa2de8bde4445d532c7910cebb94ab6a', '4f2a9c1d3e5b7a90c2d4e6f8a1b3c5d7e9f0a2b4', '5d866c373cfc983c2ec4455f36bc6388f64e9aaa'] as const;
    /** Two builds only their commits name, pushed after three a name names, of which one carries a commit tag too. */
    const built = [[commits[0]], [commits[1]], ['main', commits[2]], ['v1.1.0', 'latest'], ['v1.0.0']];
    const image = (images: readonly (readonly string[])[]) => open({ format: 'oci' }, (fake) => ociImagesFixture(fake, images), 'team/app');
    const section = (r: Opened) => r.root.querySelector<HTMLElement>('[data-testid="package-commit-tags"]');
    const toggle = (r: Opened) => section(r)!.querySelector<HTMLButtonElement>('button[aria-expanded]')!;
    const names = (at: Element) => [...at.querySelectorAll('tbody tr')].map((tr) => text(tr.querySelector('th a')!));
    const table = (r: Opened) => names(r.root.querySelector('.pkg-versions > quader-data-table')!);
    const type = async (r: Opened, value: string) => {
      filter(r).value = value;
      filter(r).dispatchEvent(new Event('input'));
      await settle(r.fixture);
    };

    it('R-UI-110 R-UI-171 a leading tag longer than 24 characters may break in its cell; a version, a short branch and Commit tag never do', async () => {
      const r = await image([['v1.1.0'], ['feature-customer-portal-checkout-redesign', 'sha-0d8c5b2'], ['release-2026.12-rc-build'], ['sha-4f2a9c1d3e5b7a90c2d4e6f8a1b3c5d7e9f0a2b4']]);
      const long = [...r.root.querySelectorAll('.pkg-versions .lead.long-tag')].map((t) => text(t));
      expect(long).toEqual(['feature-customer-portal-checkout-redesign']);
    });

    it('R-UI-110 R-UI-283 the images a name names stand first; those only commit tags name stand below, behind Commit tags with their count', async () => {
      const r = await image(built);
      expect(table(r)).toEqual(['v1.1.0', 'v1.0.0', 'main']);
      expect(toggle(r).getAttribute('aria-expanded')).toBe('false');
      expect(spokenText(toggle(r))).toBe('Commit tags 2');
      const described = (toggle(r).getAttribute('aria-describedby') ?? '').split(' ').map((id) => document.getElementById(id)?.textContent ?? '');
      expect(described).toContain('2\u00a0images named only by the hash of a commit');
      toggle(r).click();
      await settle(r.fixture);
      expect(toggle(r).getAttribute('aria-expanded')).toBe('true');
      expect(names(section(r)!)).toEqual(['Commit tag', 'Commit tag']);
      expect(text(r.root.querySelector('.pkg-versions')!)).not.toMatch(/[0-9a-f]{12}/);
      await expectAccessible(r.root);
      // Any sort orders each of the two and moves no commit tag above a name; the section stays open.
      await set(r, { sort: '-published' });
      expect(table(r)).toEqual(['main', 'v1.1.0', 'v1.0.0']);
      expect(toggle(r).getAttribute('aria-expanded')).toBe('true');
      expect(names(section(r)!)).toHaveLength(2);
    });

    it('R-UI-110 R-UI-283 an image of commit tags alone lists them in the table, and so does a filter only they match; an image without one has no section', async () => {
      const alone = await image([[commits[0]], [commits[1]]]);
      expect(table(alone)).toEqual(['Commit tag', 'Commit tag']);
      expect(section(alone)).toBeNull();
      TestBed.resetTestingModule();
      const r = await image(built);
      await type(r, commits[1].slice(0, 9));
      expect(table(r)).toEqual(['Commit tag']);
      expect(section(r)).toBeNull();
      expect(text(r.root.querySelector('.versions-count')!)).toBe('1 of 5 images');
      // A filter that names and commit tags match keeps the section, with the count of those that match.
      await type(r, 'a');
      expect(table(r)).toEqual(['v1.1.0', 'main']);
      expect(spokenText(toggle(r))).toBe('Commit tags 2');
      await type(r, 'v1');
      expect(section(r)).toBeNull();
      TestBed.resetTestingModule();
      const named = await image([['v1.1.0', commits[0]], ['v1.0.0']]);
      expect(table(named)).toEqual(['v1.1.0', 'v1.0.0']);
      expect(section(named)).toBeNull();
    });

    it('R-UI-110 the count of Commit tags is of them all, and they grow by a page of their own', async () => {
      const r = await image([['main'], ...Array.from({ length: VERSION_PAGE + 1 }, (_, i) => [`a${String(i).padStart(6, '0')}`])]);
      expect(table(r)).toEqual(['main']);
      expect(spokenText(toggle(r))).toBe('Commit tags 51');
      toggle(r).click();
      await settle(r.fixture);
      expect(names(section(r)!)).toHaveLength(VERSION_PAGE);
      buttonByText(section(r)!, 'Load more').click();
      await settle(r.fixture);
      expect(names(section(r)!)).toHaveLength(VERSION_PAGE + 1);
      expect(r.root.querySelector('.pkg-versions > quader-data-table button.load-more')).toBeNull();
    });
  });

  it('R-API-010 R-UI-110 the page reads every page of the list by content while a cursor is set, a short and an empty one too', async () => {
    const r = await open({ format: 'oci' }, (fake) => {
      ociImagesFixture(fake, Array.from({ length: 6 }, (_, i) => [`1.${i}.0`, `sha-${String(i).padStart(7, 'c')}`]));
      fake.versionPageSizes = [2, 0, 1];
    }, 'team/app');
    expect(r.fake.versionPages.map((p) => p.cursor)).toEqual([null, '2.1', '2.2', '3.3']);
    expect(versions(r)).toEqual(['1.5.0', '1.4.0', '1.3.0', '1.2.0', '1.1.0', '1.0.0']);
  });

  describe('An image with more tags than its row names (R-UI-110)', () => {
    /** The image 2.0.0 carries 150 tags of which its row names 100; `tag-149` is one of the others. */
    const images = [['3.0.0', 'latest'], ['2.0.0', ...Array.from({ length: 150 }, (_, i) => `tag-${String(i).padStart(3, '0')}`)], ['1.0.0']];
    const image = (inputs: Record<string, unknown> = {}, setup: (fake: FakePackagesApi) => void = () => undefined) =>
      open({ format: 'oci', ...inputs }, (fake) => {
        ociImagesFixture(fake, images);
        setup(fake);
      }, 'team/app');
    const table = (r: Opened) => r.root.querySelector('.pkg-versions')!;
    const asked = (r: Opened) => r.fake.versionFilters.map((f) => f.q).filter((q) => q !== undefined);
    const more = (r: Opened) => r.root.querySelector<HTMLElement>('quader-image-tags .more')!;
    const tip = (r: Opened) => document.getElementById(more(r).getAttribute('aria-describedby') ?? '')?.textContent;

    it('R-UI-110 R-UI-217 a tag no row names is found by the server, asked once the keys rest, behind the spinner of the tags', async () => {
      const r = await image();
      expect(versions(r)).toEqual(['3.0.0', '2.0.0', '1.0.0']);
      expect(text(more(r))).toBe('+ more');
      expect(more(r).tabIndex).toBe(0);
      expect(tip(r)).toContain('Filter tags finds each of them.');
      const step = steppedClock(r.fixture);
      const typed = (value: string) => {
        filter(r).value = value;
        filter(r).dispatchEvent(new Event('input'));
      };
      typed('TAG-14');
      await step(SEARCH_DEBOUNCE_MS - 1);
      expect(asked(r)).toEqual([]);
      expect(text(table(r))).toContain('Searching the tags.');
      expect(rows(r)).toEqual([]);
      expect(r.root.querySelector('.versions-count')).toBeNull();
      typed(' TAG-149 ');
      await step(SEARCH_DEBOUNCE_MS - 1);
      expect(asked(r)).toEqual([]);
      await step(1);
      expect(asked(r)).toEqual(['TAG-149']);
      expect(r.fake.versionFilters.at(-1)).toEqual({ sort: '-version', group: 'content', q: 'TAG-149' });
      expect(versions(r)).toEqual(['2.0.0']);
      // The server's hundred with the match first: the row names it, the button the others, and after them stands that there are more.
      const row = (): HTMLElement => rows(r)[0]!.querySelector<HTMLElement>('quader-image-tags')!;
      const others = () => [...row().querySelectorAll('.other [translate="no"]')].map((t) => text(t));
      expect(others()).toEqual(['tag-149']);
      expect(row().querySelector('.more')).toBeNull();
      expect(text(row().querySelector('button')!)).toContain('+99 more');
      row().querySelector('button')!.click();
      await step(0);
      expect(others()).toHaveLength(100);
      expect(text(more(r))).toBe('+ more');
      expect(text(r.root.querySelector('.versions-count')!)).toBe('1 of 3 images');
      typed('no-such-tag');
      await step(SEARCH_DEBOUNCE_MS);
      expect(text(table(r))).toContain('No image has a tag that matches “no-such-tag”.');
      typed('');
      await step(0);
      expect(versions(r)).toEqual(['3.0.0', '2.0.0', '1.0.0']);
      expect(asked(r)).toEqual(['TAG-149', 'no-such-tag']);
    });

    it('R-UI-110 R-UI-216 the text of the address is asked at once; a failed search shows its notice in the place of the table, and Retry asks again', async () => {
      const r = await image({ q: 'tag-149' }, (fake) => {
        const versions = fake.versions.bind(fake);
        let failed = false;
        vi.spyOn(fake, 'versions').mockImplementation((id, filters) => {
          if (filters?.q === undefined || failed) return versions(id, filters);
          failed = true;
          return () => Promise.reject(new ApiError(503, { code: 'unavailable', detail: 'try later' }, 'rid'));
        });
      });
      expect(rows(r)).toEqual([]);
      expect(text(table(r))).not.toContain('No image has a tag');
      expect(r.root.querySelector('.versions-count')).toBeNull();
      const retry = buttonByText(table(r), 'Retry');
      retry.click();
      await settle(r.fixture);
      expect(versions(r)).toEqual(['2.0.0']);
      await expectAccessible(r.root);
    });

    it('R-UI-110 an application whose reads name the tags alone filters those, asks nothing and says so', async () => {
      const r = await image({}, (fake) => Object.defineProperty(fake, 'searchesTags', { value: false }));
      filter(r).value = 'tag-149';
      filter(r).dispatchEvent(new Event('input'));
      await settle(r.fixture);
      expect(text(table(r))).toContain('No image has a tag that matches “tag-149”.');
      filter(r).value = 'tag-099';
      filter(r).dispatchEvent(new Event('input'));
      await settle(r.fixture);
      expect(versions(r)).toEqual(['2.0.0']);
      expect(asked(r)).toEqual([]);
      rows(r)[0]!.querySelector<HTMLButtonElement>('quader-image-tags button')!.click();
      await settle(r.fixture);
      expect(tip(r)).toContain('Filter tags finds only those named here.');
    });
  });

  it('R-UI-110 every format has the page: an image lists its images, the tag leading; NuGet, Debian and a collection their versions', async () => {
    const image = await open({ format: 'oci' }, (fake) => ociFixture(fake), 'team/app');
    expect(versions(image)).toEqual(['1.2.0', '1.1.0']);
    expect(image.fake.versionFilters.at(-1)).toEqual({ sort: '-version', group: 'content' });
    // The other formats' lists are no lists by content.
    expect((await open()).fake.versionFilters.at(-1)).toEqual({ sort: '-version' });
    // Until the formats are read, and for a format the installation does not know, the header shows the key.
    expect(text(image.root.querySelector('.type-badge')!)).toBe('oci');
    expect(rows(image)[0]!.querySelector('th a')?.getAttribute('href')).toBe('/projects/web/packages/oci/team/app@1.2.0');
    const nuget = await open({ format: 'nuget' }, undefined, 'Contoso.Logging');
    expect(versions(nuget)).toEqual(['2.3.1', '2.2.0']);
    const deb = await open({ format: 'deb' }, (fake) => debFixture(fake), 'hello');
    expect(versions(deb)).toEqual(['2.10-3', '2.9-1']);
    await expectAccessible(deb.root);
    const collection = await open({ format: 'ansible' }, (fake) => {
      ansibleFixture(fake);
      ansibleDocsFixture(fake);
    }, 'acme.tools');
    expect(versions(collection)).toEqual(['1.2.0', '1.0.0']);
    // The README of a collection is the first page of its documentation, on the version's page (R-UI-060).
    expect(collection.root.querySelector('.pkg-readme')).toBeNull();
    const docs = collection.root.querySelector('.pkg-docs-link a')!;
    expect(text(docs)).toBe('Documentation of 1.2.0');
    expect(docs.getAttribute('href')).toBe('/projects/web/packages/ansible/acme.tools@1.2.0?tab=documentation');
  });

  it('R-GO-019 a Go module\'s page names the other major versions the project holds, and no other path below the module', async () => {
    const ledger = 'git.corp.example/payments/ledger';
    const modules = (fake: FakePackagesApi) =>
      [ledger, `${ledger}/v2`, `${ledger}/v3`, `${ledger}/client`].forEach((name, i) =>
        fake.packages.push({ ...DEB_PACKAGE, id: `pkg_01JBQ9GOMOD${i}`, format: 'go', name, latestVersion: 'v1.0.0', versionCount: 0 }),
      );
    const r = await open({ format: 'go' }, modules, `${ledger}/v2`);
    const majors = r.root.querySelector('[data-testid="go-majors"]')!;
    expect(text(majors)).toBe(`Other major versions: ${ledger}, ${ledger}/v3`);
    expect([...majors.querySelectorAll('a')].map((a) => a.getAttribute('href'))).toEqual([
      '/projects/web/packages/go/git.corp.example/payments/ledger',
      '/projects/web/packages/go/git.corp.example/payments/ledger/v3',
    ]);
    await expectAccessible(r.root);
    // A module alone, and another format, name none.
    expect((await open({ format: 'go' }, (fake) => modules(fake), `${ledger}/client`)).root.querySelector('[data-testid="go-majors"]')).toBeNull();
    expect((await open()).root.querySelector('[data-testid="go-majors"]')).toBeNull();
  });

  it('R-UI-194 a database of the ClamAV definitions shows its versions with their state, the version in use first', async () => {
    const r = await open({ format: 'clamav' }, (fake) => clamavFixture(fake), 'daily');
    expect(versions(r)).toEqual(['28190', '28189', '28188']);
    expect(rows(r).map((tr) => text(tr.querySelector('th .version-cell')!).replace('check_circle', '').trim())).toEqual([
      '28190 In use',
      '28189 Previous',
      '28188 Files removed',
    ]);
    expect(r.fake.versionFilters.at(-1)).toMatchObject({ include: ['state'] });
    await expectAccessible(r.root);
  });
});

describe("A Hugging Face dataset's page (formats/huggingface.md R-HF-049)", () => {
  it("R-HF-049 R-UI-283 a dataset's commits are named by their refs, its convert's by the convert; its card is the dataset card", async () => {
    const r = await renderScreen(
      PackageDetail,
      inProject({
        inputs: { format: 'huggingface', name: 'datasets/acme/tickets' },
        setup: (get) => {
          datasetFixture(get(PackagesApi) as FakePackagesApi);
          (get(RepositoriesApi) as FakeRepositoriesApi).repositories.push({ key: 'hf-remote', project: 'web', class: 'remote', format: 'huggingface', description: '' });
        },
      }),
    );
    const names = [...r.root.querySelectorAll('.versions-table tbody th[scope="row"] a')].map((a) => text(a));
    expect(names).toEqual(['parquet conversion', 'main', 'formerly main']);
    expect(text(r.root.querySelector('.versions-table')!)).not.toMatch(/[0-9a-f]{12}/);
    const card = r.root.querySelector('.pkg-readme')!;
    expect(text(card.querySelector('h2')!)).toBe('Dataset card of main');
    expect(text(card.querySelector('quader-package-readme')!)).toContain('Support tickets for tests.');
    expect((r.get(PackagesApi) as FakePackagesApi).readmeCalls).toEqual([`${DATASET_PACKAGE.id}@${'d'.repeat(40)}`]);
    await expectAccessible(r.root);
  });
});

describe("A Hugging Face model's page (formats/huggingface.md R-HF-014)", () => {
  async function model(running = false) {
    const r = await renderScreen(
      PackageDetail,
      inProject({
        inputs: { format: 'huggingface', name: 'acme/tiny-llm' },
        setup: (get) => {
          modelFixture(get(PackagesApi) as FakePackagesApi);
          // The model's one repository is a remote: only a remote's queue is asked (model-downloads.ts).
          (get(RepositoriesApi) as FakeRepositoriesApi).repositories.push({ key: 'hf-remote', project: 'web', class: 'remote', format: 'huggingface', description: '' });
          if (running) (get(RemoteDownloadsApi) as FakeRemoteDownloadsApi).rows = [downloadRow({ name: 'acme/tiny-llm', origin: 'probe', state: 'running' })];
        },
      }),
    );
    return { ...r, fake: r.get(PackagesApi) as FakePackagesApi, downloads: r.get(RemoteDownloadsApi) as FakeRemoteDownloadsApi };
  }
  const versionCells = (root: ParentNode) => [...root.querySelectorAll('.versions-table tbody th[scope="row"]')];

  it('R-UI-283 R-HF-014 the commits stand by the branches and tags that resolve to them, never by their hash, with the size held of the declared size', async () => {
    const r = await model();
    expect(r.fake.versionFilters.at(-1)).toMatchObject({ include: ['refs', 'declaredSize'] });
    expect(text(r.root.querySelector('.pkg-meta')!)).toContain('3 commits');
    expect(text(r.root.querySelector('.pkg-meta')!)).toContain('Latest main, v1.0');
    expect(text(r.root.querySelector('.versions-table thead th')!)).toMatch(/^Commit/);
    const [first, second, third] = versionCells(r.root);
    expect(text(third!.querySelector('a')!)).toBe('formerly preview');
    const link = first!.querySelector('a')!;
    expect(text(link)).toBe('main, v1.0');
    expect(link.getAttribute('href')).toBe(`/projects/web/packages/huggingface/acme/tiny-llm@${'a'.repeat(40)}`);
    expect(text(r.root.querySelector('.versions-table')!)).not.toMatch(/[0-9a-f]{12}/);
    // Three of the four files are stored: the size held of the size the listing declares, in bytes as its title.
    const held = first!.querySelector('quader-held-size span')!;
    expect(text(held)).toBe('1.9 GiB of 5.4 GiB');
    expect(held.getAttribute('title')).toBe('2019378331\u00a0B of 5804627099\u00a0B are stored: a file is stored once a client or a background download fetched it.');
    // Every file stored: the size alone.
    expect(text(second!.querySelector('.size-line')!)).toBe('5.4 GiB');
    expect(text(second!.querySelector('a')!)).toBe('gguf');
    // Each row's Download is named by the commit's name, as the row names it (R-UI-283).
    const buttons = [...r.root.querySelectorAll<HTMLButtonElement>('.versions-table tbody quader-client-command-menu button')];
    expect(buttons.map((b) => spokenText(b))).toEqual(['main, v1.0: Download', 'gguf: Download', 'formerly preview: Download']);
    await expectAccessible(r.root);
  });

  it('R-HF-014 R-UI-283 the commits stand newest first by their date, which a column of its own shows and sorts; the commit sorts by nothing', async () => {
    const r = await model();
    const navigate = vi.spyOn(TestBed.inject(Router), 'navigate').mockResolvedValue(true);
    const names = () => versionCells(r.root).map((c) => text(c.querySelector('a')!));
    const heads = [...r.root.querySelectorAll('.versions-table thead th')];
    const head = (label: string) => heads.find((th) => text(th).replace(/(info|arrow_downward|arrow_upward|unfold_more)+$/, '').trim() === label)!;
    // By their hashes the server lists cccc… (formerly preview, the oldest commit, stored last) first; by the date it stands last.
    expect(r.fake.versionFilters.at(-1)).toMatchObject({ sort: '-version' });
    expect(names()).toEqual(['main, v1.0', 'gguf', 'formerly preview']);
    expect(head('Committed').getAttribute('aria-sort')).toBe('descending');
    expect(head('Commit').querySelector('button')).toBeNull();
    expect(head('Commit').hasAttribute('aria-sort')).toBe(false);
    // Turned, the oldest first; the address carries it, and the default is left out.
    head('Committed').querySelector('button')!.click();
    expect(navigate).toHaveBeenLastCalledWith([], { queryParams: { sort: 'committed' }, queryParamsHandling: 'merge' });
    await set(r, { sort: 'committed' });
    expect(names()).toEqual(['formerly preview', 'gguf', 'main, v1.0']);
    // The store's date sorts in its own column; an address of a sort by the commit is the default.
    await set(r, { sort: '-published' });
    expect(names()).toEqual(['formerly preview', 'main, v1.0', 'gguf']);
    await set(r, { sort: 'version' });
    expect(names()).toEqual(['main, v1.0', 'gguf', 'formerly preview']);
    await expectAccessible(r.root);
  });

  it('R-HF-014 commits whose remote recorded no date have no column Committed and stand newest first by when they were stored', async () => {
    const r = await renderScreen(
      PackageDetail,
      inProject({
        inputs: { format: 'huggingface', name: 'acme/tiny-llm' },
        setup: (get) => {
          const fake = get(PackagesApi) as FakePackagesApi;
          modelFixture(fake);
          for (const v of fake.versionList) if (v.packageId === MODEL_PACKAGE.id) v.metadata = { ...v.metadata, committedAt: undefined };
        },
      }),
    );
    expect([...r.root.querySelectorAll('.versions-table thead th')].some((th) => text(th).startsWith('Committed'))).toBe(false);
    expect(versionCells(r.root).map((c) => text(c.querySelector('a')!))).toEqual(['formerly preview', 'main, v1.0', 'gguf']);
    expect(text(r.root.querySelector('.versions-table th[aria-sort="descending"]')!)).toMatch(/^Fetched/);
  });

  it('R-HF-018 the model card is the README of the latest commit, headed by its name and not by a hash', async () => {
    const r = await model();
    const card = r.root.querySelector('.pkg-readme')!;
    expect(text(card.querySelector('h2')!)).toBe('Model card of main, v1.0');
    expect(text(card.querySelector('quader-package-readme')!)).toContain('A tiny model for tests.');
    expect(r.fake.readmeCalls).toEqual([`${MODEL_PACKAGE.id}@${'a'.repeat(40)}`]);
    await expectAccessible(r.root);
  });

  it('R-HF-018 the card is of the commit the package names its latest, not of the one the list of commits names main', async () => {
    const r = await renderScreen(
      PackageDetail,
      inProject({
        inputs: { format: 'huggingface', name: 'acme/tiny-llm' },
        setup: (get) => {
          const fake = get(PackagesApi) as FakePackagesApi;
          modelFixture(fake);
          // The server's Latest (Q-HF-53) is the branch gguf's commit: the card follows it, whatever the commits' refs say.
          fake.packages = fake.packages.map((p) =>
            p.id === MODEL_PACKAGE.id ? { ...p, latestVersion: 'b'.repeat(40), latestRefs: [{ name: 'gguf', kind: 'branch' as const }] } : p,
          );
          const gguf = fake.versionList.find((v) => v.packageId === MODEL_PACKAGE.id && v.version === 'b'.repeat(40))!;
          gguf.hasReadme = true;
          gguf.readme = { contentType: 'text/markdown', html: '<p>The GGUF build.</p>', truncated: false, externalImagesBlocked: 0 };
        },
      }),
    );
    const fake = r.get(PackagesApi) as FakePackagesApi;
    expect(fake.readmeCalls).toEqual([`${MODEL_PACKAGE.id}@${'b'.repeat(40)}`]);
    expect(text(r.root.querySelector('.pkg-readme h2')!)).toBe('Model card of gguf');
    expect(text(r.root.querySelector('.pkg-readme quader-package-readme')!)).toContain('The GGUF build.');
  });

  it('R-HF-018 a model whose commit main names has no card shows none', async () => {
    const r = await renderScreen(
      PackageDetail,
      inProject({
        inputs: { format: 'huggingface', name: 'acme/tiny-llm' },
        setup: (get) => {
          const fake = get(PackagesApi) as FakePackagesApi;
          modelFixture(fake);
          const main = fake.versionList.find((v) => v.packageId === MODEL_PACKAGE.id && v.version === 'a'.repeat(40))!;
          main.readme = null;
          main.hasReadme = false;
        },
      }),
    );
    expect(r.root.querySelector('.pkg-readme')).toBeNull();
  });

  it('R-HF-014 the filter finds a commit by its branch', async () => {
    const r = await model();
    const filter = r.root.querySelector<HTMLInputElement>('input[type="search"]')!;
    expect(filter.getAttribute('aria-label') ?? text(r.root.querySelector(`label[for="${filter.id}"]`)!)).toBe('Filter commits');
    filter.value = 'GGUF';
    filter.dispatchEvent(new Event('input'));
    await settle(r.fixture);
    expect(versionCells(r.root).map((c) => text(c.querySelector('a')!))).toEqual(['gguf']);
  });

  it('R-HF-014 R-UI-213 while a background download of the model runs, its commits are read again every few seconds, and not once it ended', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
    try {
      const r = await model(true);
      expect(r.downloads.listCalls.at(-1)).toEqual({ repository: 'web/hf-remote', filters: { name: 'acme/tiny-llm' }, cursor: null, limit: 1 });
      const tick = async (ms: number) => {
        vi.advanceTimersByTime(ms);
        await settle(r.fixture);
      };
      const before = r.fake.versionFilters.length;
      await tick(LIVE_FAST_MS);
      expect(r.fake.versionFilters.length).toBe(before + 1);
      r.downloads.rows = [downloadRow({ name: 'acme/tiny-llm', origin: 'probe', state: 'done' })];
      // The read that sees the end reads the commits once more, with the last file stored; then the page waits its idle minute.
      await tick(LIVE_FAST_MS);
      expect(r.fake.versionFilters.length).toBe(before + 2);
      await tick(LIVE_FAST_MS * 3);
      expect(r.fake.versionFilters.length).toBe(before + 2);
    } finally {
      vi.useRealTimers();
    }
  });

  it('R-HF-014 a reader who may not read the queue gets the page at its idle cadence', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
    try {
      const r = await model(true);
      r.downloads.listError = new ApiError(403, { code: 'forbidden', detail: 'no' }, 'rid-403');
      const tick = async (ms: number) => {
        vi.advanceTimersByTime(ms);
        await settle(r.fixture);
      };
      // The first read saw the running row; the next is refused, and reads the commits once more as the end of a download.
      await tick(LIVE_FAST_MS);
      const before = r.fake.versionFilters.length;
      await tick(LIVE_FAST_MS * 3);
      expect(r.fake.versionFilters.length).toBe(before);
    } finally {
      vi.useRealTimers();
    }
  });
});
