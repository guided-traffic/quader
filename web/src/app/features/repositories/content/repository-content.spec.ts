import { PackagesApi } from '../../../api/packages-api';
import { ClientSetupReads } from '../../../api/package-reads';
import { RepositoriesApi } from '../../../api/repositories-api';
import { ApiError } from '../../../api/problem';
import { VulnerabilitiesApi } from '../../../api/vulnerabilities-api';
import { FakeClientSetupReads, FakePackagesApi, OCI_PACKAGE, datasetFixture, modelFixture, ociFixture, ociImagesFixture } from '../../../api/testing/fakes-packages';
import { ANSIBLE_FORMAT, DEB_FORMAT, FakeRepositoriesApi, GENERIC_FORMAT, GO_FORMAT, HELM_FORMAT, HUGGINGFACE_FORMAT, OCI_FORMAT, PACKAGE_FORMAT } from '../../../api/testing/fakes-catalog';
import { FakeFilesApi } from '../../../api/testing/fakes-catalog';
import { FakeVulnerabilitiesApi, sampleEndOfLife, sampleGrade } from '../../../api/testing/fakes-vulnerabilities';
import { FilesApi } from '../../../api/files-api';
import { PropertiesApi } from '../../../api/properties-api';
import { FakePropertiesApi } from '../../../api/testing/fakes-properties';
import { UpstreamApi } from '../../../api/upstream-api';
import { FakeUpstreamApi } from '../../../api/testing/fakes-upstream';
import { RemoteDownloadsApi } from '../../../api/remote-downloads-api';
import { FakeRemoteDownloadsApi } from '../../../api/testing/fakes-remote-downloads';
import { SessionApi } from '../../../api/session-api';
import { FakeSessionApi } from '../../../api/testing/fakes';
import { OwnershipApi } from '../../../api/ownership-api';
import { FakeOwnershipApi, effective, holder } from '../../../api/testing/fakes-ownership';
import { FrequentPlaces } from '../../../core/frequent-places';
import { SessionStore } from '../../../core/session-store';
import { spokenText } from '../../../testing/axe';
import { browserStorage, expectAccessible, renderScreen, settle, text, waitUntil } from '../../../testing/screen';
import { RepositoryContent } from './repository-content';
import { RepositoryItems } from '../../../views/repositories/repository-items';
import { contentShapeOf } from '../../../views/repositories/content-shape';
import { Component, signal } from '@angular/core';
import { ComponentFixture } from '@angular/core/testing';
import { Router } from '@angular/router';
import { vi } from 'vitest';

interface RepoDoc {
  readonly key: string;
  readonly project: string;
  readonly class: 'local' | 'remote' | 'virtual';
  readonly format: string;
  readonly description?: string;
  readonly disabled?: boolean;
  readonly virtual?: { members: string[] };
  readonly remote?: { url: string };
  readonly boundHost?: string;
}

async function open(repo: RepoDoc, setup?: (fakes: {
  catalog: FakeRepositoriesApi;
  packages: FakePackagesApi;
  vulnerabilities: FakeVulnerabilitiesApi;
  session: FakeSessionApi;
  setups: FakeClientSetupReads;
}) => void, capabilities?: readonly string[], inputs: Record<string, unknown> = {}) {
  const r = await renderScreen(RepositoryContent, {
    inputs: { project: repo.project, key: repo.key, ...inputs },
    capabilities,
    setup: (get) => {
      const catalog = get(RepositoriesApi) as FakeRepositoriesApi;
      catalog.repositories = [...catalog.repositories, repo as never];
      catalog.formatsResult = [GENERIC_FORMAT, PACKAGE_FORMAT, OCI_FORMAT];
      setup?.({ catalog, packages: get(PackagesApi) as FakePackagesApi, vulnerabilities: get(VulnerabilitiesApi) as FakeVulnerabilitiesApi, session: get(SessionApi) as FakeSessionApi, setups: get(ClientSetupReads) as FakeClientSetupReads });
    },
  });
  await settle(r.fixture);
  return r;
}

/** Clicks a version's button and returns the panel it opened (Q-UI-1066): the overlay hangs it outside the page's element. */
async function openMenu(r: { fixture: ComponentFixture<unknown> }, trigger: HTMLButtonElement): Promise<HTMLElement> {
  trigger.click();
  await settle(r.fixture);
  expect(trigger.getAttribute('aria-expanded')).toBe('true');
  return document.getElementById(trigger.getAttribute('aria-controls')!)!;
}

/** The one-line commands of a panel, a section's field each. */
const commands = (panel: Element): string[] => [...panel.querySelectorAll<HTMLInputElement>('quader-address-field input')].map((i) => i.value);

const OCI_REPO: RepoDoc ={ key: 'oci-local', project: 'web', class: 'local', format: 'oci', description: 'Images of the web team' };
const NPM_REPO: RepoDoc = { key: 'npm-local', project: 'web', class: 'local', format: 'npm', description: 'Internal packages' };
const HF_REPO: RepoDoc = { key: 'hf-remote', project: 'web', class: 'remote', format: 'huggingface', remote: { url: 'https://huggingface.co/' } };

describe('Repository content page', () => {
  it('R-UI-216 a page whose reads failed while its backend restarted comes back by itself, with the formats that failed beside it', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
    try {
      const gateway = (path: string): ApiError => new ApiError(502, null, null, null, { call: { method: 'GET', path } });
      const r = await open(NPM_REPO, ({ catalog }) => {
        const get = catalog.get.bind(catalog);
        const formats = catalog.formats.bind(catalog);
        catalog.get = async () => {
          catalog.get = get;
          throw gateway('/api/v1/projects/web/repositories/npm-local');
        };
        catalog.formats = async () => {
          catalog.formats = formats;
          throw gateway('/api/v1/formats');
        };
      });
      const notice = r.root.querySelector('[data-testid="error-notice"]')!;
      expect(notice.textContent).toContain('The server did not answer through the gateway in front of it.');
      expect(notice.textContent).toContain('This page tries again by itself in 3\u00a0seconds.');
      vi.advanceTimersByTime(3_000);
      await settle(r.fixture);
      expect(r.root.querySelector('[data-testid="error-notice"]')).toBeNull();
      expect(r.root.querySelector('h1')?.textContent).toContain('npm-local');
      expect(text(r.root)).not.toContain('not scanned for vulnerabilities yet');
    } finally {
      vi.useRealTimers();
    }
  });

  it('R-UI-216 while the formats cannot be read, the page shows their failure where it says whether the format is scanned, never "not scanned"', async () => {
    const r = await open(NPM_REPO, ({ catalog }) => {
      catalog.formatsError = new ApiError(502, null, null, null, { call: { method: 'GET', path: '/api/v1/formats' } });
    });
    expect(r.root.querySelector('h1')?.textContent).toContain('npm-local');
    expect(text(r.root)).not.toContain('not scanned for vulnerabilities');
    const notice = r.root.querySelector('[data-testid="error-notice"]')!;
    expect(text(notice)).toContain('The server did not answer through the gateway in front of it.');
    expect(text(notice)).toContain('GET /api/v1/formats');
    // The package list stands under it.
    expect(r.root.querySelector('quader-repository-items')).not.toBeNull();
  });

  it('R-UI-216 a read beside the page that failed alone reads again by itself on its tick and heals the page, without a reload', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
    try {
      let reads = 0;
      const r = await open(NPM_REPO, ({ catalog }) => {
        const formats = catalog.formats.bind(catalog);
        catalog.formats = async () => {
          reads++;
          if (reads === 1) throw new ApiError(502, null, null, null, { call: { method: 'GET', path: '/api/v1/formats' } });
          return formats();
        };
      });
      const details = (): Element | undefined => [...r.root.querySelectorAll('nav a, [role="tab"]')].find((a) => text(a) === 'Details');
      // The repository answered: the page stands, the formats' failure stands where it would say whether the format is scanned, and
      // without the formats it cannot name its addresses.
      expect(r.root.querySelector('h1')?.textContent).toContain('npm-local');
      expect(r.root.querySelectorAll('[data-testid="error-notice"]')).toHaveLength(1);
      expect(details()).toBeUndefined();
      expect(reads).toBe(1);
      vi.advanceTimersByTime(3_000);
      await settle(r.fixture);
      expect(reads).toBe(2);
      expect(details()).toBeDefined();
      expect(r.root.querySelector('[data-testid="error-notice"]')).toBeNull();
      // It answered: nothing reads it again.
      vi.advanceTimersByTime(60_000);
      await settle(r.fixture);
      expect(reads).toBe(2);
    } finally {
      vi.useRealTimers();
    }
  });

  it('R-UI-052 an OCI repository lists its images, opens the tags with digest, size and pushed time, and shows the pull command of this installation', async () => {
    const r = await open(OCI_REPO, ({ packages }) => {
      ociFixture(packages);
      packages.packages = packages.packages.map((p) => ({ ...p, vulnerabilityGrade: sampleGrade('C', {}, { ...sampleEndOfLife(), os: 'alpine 3.12.0' }) }));
    });
    expect(r.root.querySelector('h1')?.textContent).toContain('oci-local');
    expect(text(r.root)).toContain('Images of the web team');
    expect(text(r.root)).not.toContain('not scanned for vulnerabilities yet');
    expect(text(r.root)).toContain('Vulnerabilities');
    expect(r.root.querySelector('quader-data-table caption')?.textContent).toContain('Images');
    // An image whose OS is at its end of life says so beside the shield; the letter is the shield's (R-UI-143).
    expect(text(r.root.querySelector('tbody quader-grade .grade-text')!)).toBe('Grade C · OS end of life');
    const opener = r.root.querySelector<HTMLButtonElement>('.name-cell button[aria-expanded]')!;
    expect(opener.getAttribute('aria-expanded')).toBe('false');
    opener.click();
    await settle(r.fixture);
    expect(opener.getAttribute('aria-expanded')).toBe('true');
    // The highest version first, one row per image; its manifest's digest is a detail behind the checksums button (R-UI-283).
    const rows = [...r.root.querySelectorAll('quader-repository-item-versions tbody tr')];
    expect(rows[0]?.textContent).toContain('1.2.0');
    expect(rows[0]?.textContent).not.toContain('sha256:');
    expect(rows[0]!.querySelector('.size-line quader-hash-details button')?.getAttribute('aria-label')).toBe('Checksums of 1.2.0');
    // No box of a command stands in the opened row: each tag has its button Pull (Q-UI-1066).
    expect(r.root.querySelector('quader-repository-item-versions quader-address-field')).toBeNull();
    const panel = await openMenu(r, rows[0]!.querySelector<HTMLButtonElement>('quader-client-command-menu button')!);
    expect(commands(panel)[0]).toMatch(/^docker pull \S*web\/oci-local\/team\/app:1\.2\.0$/);
    await expectAccessible(r.root);
    await expectAccessible(panel);
  });

  it('R-UI-215 an opened image lists its ten newest images under a head of its own and links all of its tags, with no Load more', async () => {
    const r = await open(OCI_REPO, ({ packages }) => {
      // Thirteen images of a version and a commit tag each, pushed an hour apart, the highest version the newest (Q-UI-1130); 1.10.0 is
      // above 1.9.0 by the version's order, not by its text.
      ociImagesFixture(packages, Array.from({ length: 13 }, (_, i) => [`1.${12 - i}.0`, `sha-${String(i).padStart(7, 'a')}`]));
    });
    r.root.querySelector<HTMLButtonElement>('.name-cell button[aria-expanded]')!.click();
    await settle(r.fixture);
    const opened = r.root.querySelector('quader-repository-item-versions')!;
    // The newest ten, under the list's own head (its columns are the tags', not the images').
    const leads = [...opened.querySelectorAll(':scope table > tbody > tr')].map((tr) => text(tr.querySelector('th a')!));
    expect(leads).toEqual(['1.12.0', '1.11.0', '1.10.0', '1.9.0', '1.8.0', '1.7.0', '1.6.0', '1.5.0', '1.4.0', '1.3.0']);
    expect([...opened.querySelectorAll(':scope table > thead th')].map((th) => text(th).replace(/info$/, ''))[0]).toBe('Tag');
    expect(opened.querySelector('.table-more')).toBeNull();
    const all = opened.querySelector<HTMLAnchorElement>('.all-versions a')!;
    // The image's row counts its tags, and so does the link (R-UI-052).
    expect(spokenText(all)).toBe('All 26 tags: team/app');
    expect(all.getAttribute('href')).toBe('/projects/web/packages/oci/team/app');
    await expectAccessible(r.root);
  });

  it('R-UI-052 R-SIG-035 an opened image is one row per image: the leading tag, its other tags muted after it (four, then +N more), its signature badge, asked as the list by content', async () => {
    const r = await open(OCI_REPO, ({ packages }) => {
      ociImagesFixture(packages, [['5.4.7', '5.4', '5', 'latest', 'stable', 'edge'], ['5.4.6', 'main-6b24a87'], ['5.4.5', 'sha-ed7fd56']], [0]);
    });
    const packages = r.get(PackagesApi) as FakePackagesApi;
    r.root.querySelector<HTMLButtonElement>('.name-cell button[aria-expanded]')!.click();
    await settle(r.fixture);
    // The images a name names are asked first, the others for the rows still missing (Q-UI-115200).
    const query = { repository: ['web/oci-local'], sort: '-version', group: 'content', include: ['kind'] };
    expect(packages.versionFilters).toEqual([{ ...query, tags: 'named' }, { ...query, tags: 'commit' }]);
    expect(packages.versionPages).toEqual([{ cursor: null, limit: 10 }, { cursor: null, limit: 7 }]);
    const opened = r.root.querySelector('quader-repository-item-versions')!;
    const rows = [...opened.querySelectorAll(':scope table > tbody > tr')];
    expect(rows).toHaveLength(3);
    const first = rows[0]!.querySelector('th quader-image-tags')!;
    expect(text(first.querySelector('.lead')!)).toBe('5.4.7');
    // The version tags first, then those that are no version, newest first; the sixth tag is counted, not named.
    expect([...first.querySelectorAll('.other [translate="no"]')].map((t) => text(t))).toEqual(['5.4', '5', 'edge', 'latest']);
    expect(text(first.querySelector('.more')!)).toBe('+1 more');
    expect(spokenText(first.querySelector('.other')!)).toBe('Other tags of team/app 5.4.7: 5.4');
    expect(first.querySelector('[data-testid="signature-badge"]')?.getAttribute('data-state')).toBe('verified_internal');
    expect(rows[1]!.querySelector('[data-testid="signature-badge"]')).toBeNull();
    expect([...rows[1]!.querySelectorAll('.other [translate="no"]')].map((t) => text(t))).toEqual(['main-6b24a87']);
    // Every row opens its manifest's digest from its checksums button (R-UI-283); Pull is the leading tag's.
    expect(rows.every((tr) => tr.querySelector('.size-line quader-hash-details') !== null)).toBe(true);
    expect(spokenText(rows[0]!.querySelector('quader-client-command-menu button')!)).toBe('5.4.7: Pull');
    // A row leaves a tag out: the link to all of them stands under the three images.
    expect(spokenText(opened.querySelector('.all-versions a')!)).toBe('All 10 tags: team/app');
    await expectAccessible(r.root);
  });

  it('R-UI-052 an opened image lists the images a name names first: a branch stands above ten newer builds only their commits name', async () => {
    const r = await open(OCI_REPO, ({ packages }) => {
      ociImagesFixture(packages, [...Array.from({ length: 10 }, (_, i) => [`${i}c1e4a7b0d`]), ['main', '4f2a9c1d3e'], ['nightly']]);
    });
    r.root.querySelector<HTMLButtonElement>('.name-cell button[aria-expanded]')!.click();
    await settle(r.fixture);
    const opened = r.root.querySelector('quader-repository-item-versions')!;
    const leads = [...opened.querySelectorAll(':scope table > tbody > tr')].map((tr) => text(tr.querySelector('th a')!));
    expect(leads).toEqual(['main', 'nightly', ...Array.from({ length: 8 }, () => 'Commit tag')]);
    // Two builds are left: the link to all of them stands.
    expect(opened.querySelector('.all-versions a')).not.toBeNull();
  });

  it('R-UI-283 a tag that is a hash names no image: a name leads, the commit tags stand beside the digest, an image of hashes alone reads Commit tag', async () => {
    const c1 = '076e1794aa2de8bde4445d532c7910cebb94ab6a';
    const c2 = '5a337316c145c553847662d19cbb92f94d336a6b';
    const r = await open(OCI_REPO, ({ packages }) => {
      ociImagesFixture(packages, [[c1, 'main', 'sha-4f2a9c1', 'main-1a2b3c4'], [c2]]);
    });
    r.root.querySelector<HTMLButtonElement>('.name-cell button[aria-expanded]')!.click();
    await settle(r.fixture);
    const opened = r.root.querySelector('quader-repository-item-versions')!;
    const rows = [...opened.querySelectorAll(':scope table > tbody > tr')];
    const tags = rows.map((tr) => tr.querySelector('th quader-image-tags')!);
    expect(tags.map((t) => text(t.querySelector('.lead')!)).sort()).toEqual(['Commit tag', 'main']);
    const named = tags.find((t) => text(t.querySelector('.lead')!) === 'main')!;
    const hashes = tags.find((t) => t !== named)!;
    // A name that holds a hash is a name; the commit tags are no "other tag".
    expect([...named.querySelectorAll('.other [translate="no"]')].map((t) => text(t))).toEqual(['main-1a2b3c4']);
    expect(hashes.querySelector('.lead a')?.getAttribute('href')).toBe(`/projects/web/packages/oci/team/app@${c2}`);
    expect(tags.some((t) => (t.textContent ?? '').includes(c1.slice(0, 7)) || (t.textContent ?? '').includes(c2.slice(0, 7)))).toBe(false);
    // The commit tags stand beside the digest in the card of the row's checksums button, which the row's name labels.
    const buttons = rows.map((tr) => tr.querySelector<HTMLButtonElement>('.size-line quader-hash-details button')!);
    expect(buttons.map((b) => b.getAttribute('aria-label')).sort()).toEqual(['Checksums of Commit tag', 'Checksums of main']);
    buttons.find((b) => b.getAttribute('aria-label') === 'Checksums of main')!.click();
    await settle(r.fixture);
    const card = document.querySelector('.hash-facts')!;
    expect([...card.querySelectorAll('dt')].map((dt) => text(dt))).toEqual(['Digest', 'Commit tag', 'Commit tag']);
    expect([...card.querySelectorAll('dd code')].slice(1).map((c) => text(c)).sort()).toEqual([c1, 'sha-4f2a9c1']);
    await expectAccessible(r.root);
  });

  it('R-UI-215 an opened image whose rows name every tag has no link to all of them, though it has more than ten tags', async () => {
    const r = await open(OCI_REPO, ({ packages }) => {
      ociImagesFixture(packages, [['2.0.0', '2.0', '2', 'sha-0000001'], ['1.9.0', '1.9', 'sha-0000002', 'stable'], ['1.8.0', 'sha-0000003']]);
    });
    r.root.querySelector<HTMLButtonElement>('.name-cell button[aria-expanded]')!.click();
    await settle(r.fixture);
    const opened = r.root.querySelector('quader-repository-item-versions')!;
    expect(opened.querySelectorAll(':scope table > tbody > tr')).toHaveLength(3);
    expect(opened.querySelector('.more')).toBeNull();
    expect(opened.querySelector('.all-versions')).toBeNull();
  });

  it('R-API-010 an opened image reads on after a short and an empty page until it has its ten images', async () => {
    const r = await open(OCI_REPO, ({ packages }) => {
      ociImagesFixture(packages, Array.from({ length: 13 }, (_, i) => [`1.${12 - i}.0`, `sha-${String(i).padStart(7, 'b')}`]));
      // The server's read budget ends twice before the page is whole (Q-API-432).
      packages.versionPageSizes = [3, 0];
    });
    const packages = r.get(PackagesApi) as FakePackagesApi;
    r.root.querySelector<HTMLButtonElement>('.name-cell button[aria-expanded]')!.click();
    await settle(r.fixture);
    expect(packages.versionPages.map((p) => p.limit)).toEqual([10, 7, 7]);
    const opened = r.root.querySelector('quader-repository-item-versions')!;
    expect(opened.querySelectorAll(':scope table > tbody > tr')).toHaveLength(10);
    expect(opened.querySelector('.all-versions')).not.toBeNull();
  });

  it('R-UI-213 an opened image is read again every 3 s while a version it shows waits for its scan, and no longer once none waits', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
    try {
      const report = (state: 'queued' | 'checked') => ({
        packageId: OCI_PACKAGE.id,
        versions: [
          { version: '1.2.0', grade: sampleGrade('A', {}, { state: 'checked' }) },
          { version: '1.1.0', grade: state === 'queued' ? sampleGrade('N/A', {}, { state, stateSince: '2026-11-25T08:00:00Z' }) : sampleGrade('A') },
        ],
      });
      const r = await open(OCI_REPO, ({ packages, vulnerabilities }) => {
        ociFixture(packages);
        packages.packages = packages.packages.map((p) => ({ ...p, vulnerabilityGrade: sampleGrade('A') }));
        vulnerabilities.packageReports.set(OCI_PACKAGE.id, report('queued'));
      });
      const packages = r.get(PackagesApi) as FakePackagesApi;
      const vulnerabilities = r.get(VulnerabilitiesApi) as FakeVulnerabilitiesApi;
      r.root.querySelector<HTMLButtonElement>('.name-cell button[aria-expanded]')!.click();
      await settle(r.fixture);
      // A read is a page of the named images and one of the others (Q-UI-115200).
      const reads = () => packages.versionPages.length / 2;
      const before = reads();
      vi.advanceTimersByTime(3_000);
      await settle(r.fixture);
      expect(reads()).toBe(before + 1);
      // The older image's scan ends: the next read shows it, and the reads stop, with the item's row unchanged.
      vulnerabilities.packageReports.set(OCI_PACKAGE.id, report('checked'));
      vi.advanceTimersByTime(3_000);
      await settle(r.fixture);
      expect(reads()).toBe(before + 2);
      vi.advanceTimersByTime(9_000);
      await settle(r.fixture);
      expect(reads()).toBe(before + 2);
    } finally {
      vi.useRealTimers();
    }
  });

  it('R-UI-215 an opened item with ten versions or fewer has no link to all of them', async () => {
    const r = await open(NPM_REPO, ({ packages }) => {
      packages.packages = packages.packages.map((p) => ({ ...p, repositories: ['web/npm-local'] }));
    });
    r.root.querySelector<HTMLButtonElement>('.name-cell button[aria-expanded]')!.click();
    await settle(r.fixture);
    const opened = r.root.querySelector('quader-repository-item-versions')!;
    expect(opened.querySelectorAll(':scope table > tbody > tr').length).toBeGreaterThan(0);
    expect(opened.querySelector('.all-versions')).toBeNull();
  });

  it('R-HF-014 an opened model shows each commit\'s size held of the size its listing declares, as the model\'s page does', async () => {
    const r = await open(HF_REPO, ({ catalog, packages }) => {
      catalog.formatsResult = [GENERIC_FORMAT, PACKAGE_FORMAT, OCI_FORMAT, HUGGINGFACE_FORMAT];
      modelFixture(packages);
    });
    const row = [...r.root.querySelectorAll('tbody tr')].find((tr) => tr.textContent?.includes('acme/tiny-llm'))!;
    row.querySelector<HTMLButtonElement>('.name-cell button[aria-expanded]')!.click();
    await settle(r.fixture);
    expect((r.get(PackagesApi) as FakePackagesApi).versionFilters.at(-1)).toMatchObject({ include: ['refs', 'declaredSize'] });
    const sizes = [...r.root.querySelectorAll('quader-repository-item-versions .size-line')].map((s) => text(s));
    expect(sizes).toContain('1.9 GiB of 5.4 GiB');
    expect(sizes).toContain('5.4 GiB');
    // Each commit's Download is named by the commit's name, as its row names it (R-UI-283).
    const buttons = [...r.root.querySelectorAll<HTMLButtonElement>('quader-repository-item-versions quader-client-command-menu button')];
    expect(buttons.map((b) => spokenText(b))).toEqual(['main, v1.0: Download', 'gguf: Download', 'formerly preview: Download']);
  });

  it('R-HF-049 a Hugging Face repository lists its models and datasets under words of both, a dataset by its package name', async () => {
    const r = await open(HF_REPO, ({ catalog, packages }) => {
      catalog.formatsResult = [GENERIC_FORMAT, PACKAGE_FORMAT, OCI_FORMAT, HUGGINGFACE_FORMAT];
      modelFixture(packages);
      datasetFixture(packages);
    });
    expect(text(r.root.querySelector('quader-repository-tabs a.tab-link[aria-current="page"]')!)).toBe('Models and datasets');
    expect(r.root.querySelector('quader-data-table caption')?.textContent).toContain('Models and datasets');
    expect(text(r.root.querySelector('thead th')!)).toMatch(/^Model or dataset/);
    const names = [...r.root.querySelectorAll('tbody .name-cell a')].map((a) => text(a));
    expect(names).toEqual(expect.arrayContaining(['acme/tiny-llm', 'datasets/acme/tickets']));
    // Each row's Download is named by its latest commit's name, as the column Latest names it, never by its hash (R-UI-283).
    const buttons = [...r.root.querySelectorAll<HTMLButtonElement>('tbody td.actions quader-client-command-menu button')];
    expect(buttons.map((b) => spokenText(b)).sort()).toEqual(['main, v1.0: Download', 'main: Download']);
  });

  it('R-UI-052 a tag\'s Pull opens the commands of that tag, a tab per client, and the image row\'s Pull those of its latest tag', async () => {
    const r = await open(OCI_REPO, ({ packages }) => ociFixture(packages));
    const setup = r.get(ClientSetupReads) as FakeClientSetupReads;
    const imageRow = [...r.root.querySelectorAll('tbody tr')].find((tr) => tr.textContent?.includes('team/app'))!;
    const latest = imageRow.querySelector<HTMLButtonElement>('quader-client-command-menu button')!;
    expect(spokenText(latest)).toBe('1.2.0: Pull');
    // Nothing is asked before the panel opens.
    expect(setup.calls).toEqual([]);
    const forLatest = await openMenu(r, latest);
    expect([...forLatest.querySelectorAll('[role="tab"]')].map((h) => text(h))).toEqual(['Docker', 'Podman']);
    expect(commands(forLatest).map((c) => c.split(' ').slice(0, 2).join(' '))).toEqual(['docker pull', 'podman pull']);
    expect(commands(forLatest).every((c) => c.endsWith('team/app:1.2.0'))).toBe(true);
    latest.click();
    await settle(r.fixture);

    imageRow.querySelector<HTMLButtonElement>('.name-cell button[aria-expanded]')!.click();
    await settle(r.fixture);
    const rows = [...r.root.querySelectorAll('quader-repository-item-versions tbody tr')];
    setup.calls = [];
    const older = await openMenu(r, rows.at(-1)!.querySelector<HTMLButtonElement>('quader-client-command-menu button')!);
    // Each client's command by tag, and by the image's digest after it (R-OCI-041): the image without a version, the digest appended.
    expect(setup.calls.map((c) => c.query)).toEqual([
      expect.objectContaining({ client: 'docker', version: '1.1.0', credentials: 'none' }),
      expect.objectContaining({ client: 'docker', credentials: 'none' }),
      expect.objectContaining({ client: 'podman', version: '1.1.0', credentials: 'none' }),
      expect.objectContaining({ client: 'podman', credentials: 'none' }),
    ]);
    expect(setup.calls.every((c) => c.repository === 'web/oci-local')).toBe(true);
    expect(commands(older)[2]).toMatch(/^podman pull \S*web\/oci-local\/team\/app:1\.1\.0$/);
    expect(commands(older)[3]).toMatch(/^podman pull \S*web\/oci-local\/team\/app@sha256:[0-9a-f]{64}$/);
  });

  it('R-OCI-042 a Helm chart\'s rows offer Helm\'s commands alone: its package row by the kind of its latest version, its images by theirs', async () => {
    let fake: FakePackagesApi | undefined;
    const r = await open(OCI_REPO, ({ packages }) => {
      fake = packages;
      ociFixture(packages);
      packages.packages = packages.packages.map((p) => (p.format === 'oci' ? { ...p, kind: 'helm-chart' } : p));
      for (const v of packages.versionList) {
        if (v.format === 'oci') (v.metadata as Record<string, unknown>)['kind'] = 'helm-chart';
      }
    });
    const imageRow = [...r.root.querySelectorAll('tbody tr')].find((tr) => tr.textContent?.includes('team/app'))!;
    const latest = await openMenu(r, imageRow.querySelector<HTMLButtonElement>('quader-client-command-menu button')!);
    expect(text(latest.querySelector('.command-client')!)).toBe('Helm');
    expect(latest.querySelector('[role=tablist]')).toBeNull();
    expect(commands(latest).some((c) => c.startsWith('docker') || c.startsWith('podman'))).toBe(false);
    imageRow.querySelector<HTMLButtonElement>('quader-client-command-menu button')!.click();
    await settle(r.fixture);

    imageRow.querySelector<HTMLButtonElement>('.name-cell button[aria-expanded]')!.click();
    await settle(r.fixture);
    expect(fake!.versionFilters.at(-1)).toMatchObject({ group: 'content', include: ['kind'] });
    const rows = [...r.root.querySelectorAll('quader-repository-item-versions tbody tr')];
    const tag = await openMenu(r, rows[0]!.querySelector<HTMLButtonElement>('quader-client-command-menu button')!);
    expect(text(tag.querySelector('.command-client')!)).toBe('Helm');
  });

  it('R-UI-052 R-UI-094 R-UI-143 an npm repository shows the packages with the grade of their latest version and the install command of the version, and grades each version of an opened row, in the words of the versions table', async () => {
    const r = await open(NPM_REPO, ({ packages, vulnerabilities }) => {
      packages.packages = packages.packages.map((p) =>
        p.name === '@team-a/ui'
          ? { ...p, repositories: ['web/npm-local'], vulnerabilityGrade: sampleGrade('C', { high: 2, low: 3 }, { fixable: 1 }) }
          : { ...p, repositories: ['web/npm-local'], vulnerabilityGrade: sampleGrade('S') },
      );
      vulnerabilities.packageReports.set('pkg_01JBQ6V7S3K9', {
        packageId: 'pkg_01JBQ6V7S3K9',
        versions: [{ version: '1.4.0', grade: sampleGrade('C', { high: 2, low: 3 }, { fixable: 1 }) }],
      });
    });
    const packages = r.get(PackagesApi) as FakePackagesApi;
    expect(packages.listFilters.at(-1)).toMatchObject({ repository: ['web/npm-local'], format: ['npm'], include: ['vulnerabilities'] });
    const row = [...r.root.querySelectorAll('tbody tr')].find((tr) => tr.textContent?.includes('@team-a/ui'))!;
    // The statement of the package's versions table (Q-UI-556): the total and the fixable, not the count that decides the letter.
    expect(text(row.querySelector('quader-grade .grade-text')!)).toBe('Grade C · 5 vulnerabilities · 1 fixable');
    const clean = [...r.root.querySelectorAll('tbody tr')].find((tr) => tr !== row && tr.querySelector('quader-grade'))!;
    expect(text(clean.querySelector('quader-grade .grade-text')!)).toBe('Grade S · no vulnerabilities');
    row.querySelector<HTMLButtonElement>('.name-cell button[aria-expanded]')!.click();
    await settle(r.fixture);
    const vulnerabilities = r.get(VulnerabilitiesApi) as FakeVulnerabilitiesApi;
    expect(vulnerabilities.calls).toEqual(expect.arrayContaining(['packageReport pkg_01JBQ6V7S3K9 in web/npm-local']));
    expect(text(r.root.querySelector('quader-repository-item-versions quader-grade .grade-text')!)).toBe('Grade C · 5 vulnerabilities · 1 fixable');
    const version = [...r.root.querySelectorAll('quader-repository-item-versions tbody tr')].find((tr) => tr.querySelector('th a')?.textContent?.trim() === '1.4.0')!.querySelector<HTMLButtonElement>('quader-client-command-menu button')!;
    expect(spokenText(version)).toBe('1.4.0: Install');
    const panel = await openMenu(r, version);
    expect([...panel.querySelectorAll('[role="tab"]')].map((h) => text(h))).toEqual(['npm', 'pnpm', 'Yarn Berry', 'Yarn Classic']);
    expect(commands(panel)[0]).toBe('npm install @team-a/ui@1.4.0');
    await expectAccessible(r.root);
    await expectAccessible(panel);
  });

  it('R-UI-094 R-UI-224 a visitor without a session reads the grades of the versions of an opened row', async () => {
    const r = await open(NPM_REPO, ({ packages, vulnerabilities, session }) => {
      session.whoamiResult = new ApiError(401, null, null);
      packages.packages = packages.packages.map((p) => ({ ...p, repositories: ['web/npm-local'], vulnerabilityGrade: sampleGrade('C', { high: 2, low: 3 }, { fixable: 1 }) }));
      vulnerabilities.packageReports.set('pkg_01JBQ6V7S3K9', {
        packageId: 'pkg_01JBQ6V7S3K9',
        versions: [{ version: '1.4.0', grade: sampleGrade('C', { high: 2, low: 3 }, { fixable: 1 }) }],
      });
    });
    expect(r.get(SessionStore).state()).toBe('anonymous');
    const row = [...r.root.querySelectorAll('tbody tr')].find((tr) => tr.textContent?.includes('@team-a/ui'))!;
    row.querySelector<HTMLButtonElement>('.name-cell button[aria-expanded]')!.click();
    await settle(r.fixture);
    expect((r.get(VulnerabilitiesApi) as FakeVulnerabilitiesApi).calls).toEqual(expect.arrayContaining(['packageReport pkg_01JBQ6V7S3K9 in web/npm-local']));
    expect(text(r.root.querySelector('quader-repository-item-versions quader-grade .grade-text')!)).toBe('Grade C · 5 vulnerabilities · 1 fixable');
  });

  it('R-UI-094 the column of grades sorts the list by grade on the server, worst first descending', async () => {
    const r = await open(NPM_REPO, ({ packages }) => {
      const grades = [sampleGrade('A', { low: 2 }), sampleGrade('E', { critical: 7 }), sampleGrade('N/A')];
      packages.packages = packages.packages.map((p, i) => ({ ...p, repositories: ['web/npm-local'], vulnerabilityGrade: grades[i % grades.length] }));
    }, undefined, { sort: '-grade' });
    const packages = r.get(PackagesApi) as FakePackagesApi;
    // The server sorts by grade over the whole list, paged like every other sort (Q-UI-373); the browser shows its order.
    expect(packages.listFilters.at(-1)).toMatchObject({ sort: '-grade' });
    expect(packages.listFilters.length).toBe(packages.listFilters.filter((f) => f.sort === '-grade').length);
    const order = ['N/A', 'S', 'A', 'B', 'C', 'D', 'E'];
    const shown = [...r.root.querySelectorAll('tbody > tr > td quader-grade quader-grade-shield .letter')].map((e) => order.indexOf(e.textContent?.trim() ?? ''));
    expect(shown.length).toBeGreaterThan(1);
    expect(shown[0]).toBe(order.indexOf('E'));
    expect(shown).toEqual([...shown].sort((a, b) => b - a));
    const header = [...r.root.querySelectorAll('thead th')].find((th) => th.textContent?.includes('Vulnerabilities'))!;
    expect(header.getAttribute('aria-sort')).toBe('descending');
  });

  it('R-UI-094 a list asked before the format was known to be scanned is asked again with the grades', async () => {
    @Component({
      imports: [RepositoryItems],
      template: `<quader-repository-items repository="web/npm-local" format="npm" [shape]="shape" [scanned]="scanned()" />`,
    })
    class Host {
      readonly shape = contentShapeOf('npm');
      readonly scanned = signal(false);
    }
    const r = await renderScreen(Host, {});
    const packages = r.get(PackagesApi) as FakePackagesApi;
    expect(packages.listFilters.at(-1)).toMatchObject({ include: [] });
    r.fixture.componentInstance.scanned.set(true);
    await settle(r.fixture);
    expect(packages.listFilters.at(-1)).toMatchObject({ include: ['vulnerabilities'] });
  });

  it('R-UI-229 a repository list without download figures has no column Downloads', async () => {
    @Component({
      imports: [RepositoryItems],
      template: `<quader-repository-items repository="web/npm-local" format="npm" [shape]="shape" [downloads]="false" />`,
    })
    class Host {
      readonly shape = contentShapeOf('npm');
    }
    const r = await renderScreen(Host, {});
    const headers = [...r.root.querySelectorAll('thead th')].map((th) => th.textContent ?? '');
    expect(headers.some((h) => h.includes('Latest'))).toBe(true);
    expect(headers.some((h) => h.includes('Downloads'))).toBe(false);
    const row = r.root.querySelector('tbody tr')!;
    expect(row.children.length).toBe(headers.length);
  });

  it('R-UI-094 a list without grades has no column of grades', async () => {
    const r = await open(NPM_REPO, ({ packages }) => {
      packages.packages = packages.packages.map((p) => ({ ...p, repositories: ['web/npm-local'] }));
    });
    expect([...r.root.querySelectorAll('thead th')].some((th) => th.textContent?.includes('Vulnerabilities'))).toBe(false);
    expect(r.root.querySelector('tbody quader-grade')).toBeNull();
  });

  it('R-UI-052 R-UI-010 a generic repository lists its files, each folder and file linking to its own address on the page of the repository', async () => {
    const generic: RepoDoc = { key: 'generic-local', project: 'web', class: 'local', format: 'generic', description: 'Files' };
    const r = await renderScreen(RepositoryContent, {
      inputs: { project: 'web', key: 'generic-local' },
      setup: (get) => {
        (get(RepositoriesApi) as FakeRepositoriesApi).formatsResult = [GENERIC_FORMAT];
        const files = get(FilesApi) as FakeFilesApi;
        files.children = () => async () => ({
          items: [
            { path: 'bin', kind: 'folder' as const },
            { path: 'app.tar.gz', kind: 'file' as const, size: 2048 },
          ],
          nextCursor: null,
        });
      },
    });
    await settle(r.fixture);
    expect(r.root.querySelector('quader-data-table caption')?.textContent).toContain('Files');
    expect(text(r.root)).toContain('app.tar.gz');
    expect(r.root.querySelector<HTMLAnchorElement>('tbody a[href="/projects/web/repositories/generic-local/files/app.tar.gz"]')).not.toBeNull();
    expect(r.root.querySelector<HTMLAnchorElement>('tbody a[href="/projects/web/repositories/generic-local/files/bin"]')).not.toBeNull();
    expect(generic.format).toBe('generic');
    await expectAccessible(r.root);
  });

  it('R-ANS-061 R-UI-052 an Ansible Galaxy repository offers Upload collection in its toolbar to who may deploy, and opens the dialog for it', async () => {
    const ansible = (cls: RepoDoc['class'], deploy = true) =>
      open({ key: `ansible-${cls}`, project: 'web', class: cls, format: 'ansible' }, ({ catalog, session }) => {
        catalog.formatsResult = [GENERIC_FORMAT, PACKAGE_FORMAT, OCI_FORMAT, ANSIBLE_FORMAT];
        session.allow = (c) => deploy || c.action !== 'deploy';
      });
    const act = (root: HTMLElement) => [...root.querySelectorAll<HTMLButtonElement>('quader-repository-items .files-actions button')];
    for (const cls of ['local', 'virtual'] as const) {
      const r = await ansible(cls);
      expect(act(r.root).map((b) => text(b)), cls).toEqual(['upload Upload collection']);
    }
    const r = await ansible('local');
    act(r.root)[0]!.click();
    await settle(r.fixture);
    expect(text(document.querySelector('quader-ansible-upload-dialog .target')!)).toBe('web/ansible-local');
    // A reader, a remote repository and another format have none.
    expect(act((await ansible('local', false)).root)).toEqual([]);
    expect(act((await ansible('remote')).root)).toEqual([]);
    expect(act((await open(OCI_REPO)).root)).toEqual([]);
  });

  it('R-EP-005 on a host that takes no publish of the format one sentence stands in the upload\'s place, for who may deploy', async () => {
    const page = (hosts: readonly string[], deploy = true, cls: RepoDoc['class'] = 'local') =>
      open({ key: `npm-${cls}`, project: 'web', class: cls, format: 'npm' }, ({ catalog, session }) => {
        catalog.formatsResult = [GENERIC_FORMAT, { ...PACKAGE_FORMAT, screenUpload: { served: false, hosts: [...hosts] } }];
        session.allow = (c) => deploy || c.action !== 'deploy';
      });
    const sentence = (r: { root: HTMLElement }) => r.root.querySelector('[data-testid="upload-elsewhere"]');
    const one = await page(['clients.example.com:8443']);
    expect(one.root.querySelectorAll('quader-repository-items .files-actions button')).toHaveLength(0);
    expect(text(sentence(one)!)).toBe('This host takes no uploads. Publish with a client through clients.example.com:8443.');
    expect(sentence(one)!.querySelector('[translate="no"]')?.textContent).toBe('clients.example.com:8443');
    await expectAccessible(one.root);
    expect(text(sentence(await page(['a.example.com', 'b.example.com']))!)).toContain('through a.example.com or b.example.com.');
    expect(text(sentence(await page([]))!)).toBe('This host takes no uploads. Ask an administrator which host does.');
    // Who is offered no upload anywhere reads no sentence about one.
    expect(sentence(await page(['clients.example.com'], false))).toBeNull();
    expect(sentence(await page(['clients.example.com'], true, 'remote'))).toBeNull();
  });

  it('R-EP-005 while the page has not read which host takes the upload, neither the button nor the sentence stands; a failed read leaves the button', async () => {
    type Answer = Awaited<ReturnType<FakeRepositoriesApi['formats']>> | ApiError;
    const upload = (served: boolean): Answer => [GENERIC_FORMAT, { ...PACKAGE_FORMAT, screenUpload: { served, hosts: served ? [] : ['clients.example.com'] } }];
    const cases: readonly [Answer, string[], boolean][] = [
      [upload(true), ['upload Upload package'], false],
      [upload(false), [], true],
      [new ApiError(500, { code: 'internal_error', detail: 'Later.' }, null), ['upload Upload package'], false],
    ];
    for (const [answer, buttons, sentence] of cases) {
      const waiting: (() => void)[] = [];
      const { fixture, root } = await renderScreen(RepositoryContent, {
        inputs: { project: 'web', key: 'npm-local' },
        loading: true,
        setup: (get) => {
          const catalog = get(RepositoriesApi) as FakeRepositoriesApi;
          catalog.repositories = [...catalog.repositories, NPM_REPO as never];
          catalog.formats = () =>
            new Promise((resolve, reject) => waiting.push(() => (answer instanceof ApiError ? reject(answer) : resolve(answer))));
        },
      });
      const shown = () => ({
        buttons: [...root.querySelectorAll('quader-repository-items .files-actions button')].map((b) => text(b)),
        sentence: root.querySelector('[data-testid="upload-elsewhere"]') !== null,
      });
      // Everything but the formats is read: the list stands, and the reader's permissions are known.
      for (let i = 0; i < 20; i++) {
        await new Promise((resolve) => setTimeout(resolve));
        fixture.detectChanges();
      }
      expect(root.querySelector('quader-repository-items')).not.toBeNull();
      expect(shown()).toEqual({ buttons: [], sentence: false });
      waiting.forEach((settleRead) => settleRead());
      await settle(fixture);
      expect(shown()).toEqual({ buttons, sentence });
    }
  });

  it('R-NPM-036 an npm repository offers Upload package in its toolbar to who may deploy, and opens npm\'s dialog for it', async () => {
    const npm = (deploy: boolean) => open(NPM_REPO, ({ session }) => void (session.allow = (c) => deploy || c.action !== 'deploy'));
    const act = (root: HTMLElement) => [...root.querySelectorAll<HTMLButtonElement>('quader-repository-items .files-actions button')];
    const r = await npm(true);
    expect(act(r.root).map((b) => text(b))).toEqual(['upload Upload package']);
    act(r.root)[0]!.click();
    await settle(r.fixture);
    expect(text(document.querySelector('quader-npm-upload-dialog .target')!)).toBe('web/npm-local');
    expect(act((await npm(false)).root)).toEqual([]);
  });

  it('R-DEB-006 R-UI-052 a Debian repository offers Upload package in its toolbar to who may deploy, and opens its dialog', async () => {
    const deb = (cls: RepoDoc['class'], deploy = true) =>
      open({ key: `deb-${cls}`, project: 'web', class: cls, format: 'deb' }, ({ catalog, session }) => {
        catalog.formatsResult = [GENERIC_FORMAT, PACKAGE_FORMAT, DEB_FORMAT];
        session.allow = (c) => deploy || c.action !== 'deploy';
      });
    const act = (root: HTMLElement) => [...root.querySelectorAll<HTMLButtonElement>('quader-repository-items .files-actions button')];
    const r = await deb('local');
    expect(act(r.root).map((b) => text(b))).toEqual(['upload Upload package']);
    act(r.root)[0]!.click();
    await settle(r.fixture);
    expect(text(document.querySelector('quader-deb-upload-dialog .target')!)).toBe('web/deb-local');
    // A reader and a remote repository have none.
    expect(act((await deb('local', false)).root)).toEqual([]);
    expect(act((await deb('remote')).root)).toEqual([]);
  });

  it('R-HELM-011 a Helm repository offers Upload chart in its toolbar to who may deploy, and opens its dialog', async () => {
    const helm = (cls: RepoDoc['class'], deploy = true) =>
      open({ key: `charts-${cls}`, project: 'web', class: cls, format: 'helm' }, ({ catalog, session }) => {
        catalog.formatsResult = [GENERIC_FORMAT, PACKAGE_FORMAT, HELM_FORMAT];
        session.allow = (c) => deploy || c.action !== 'deploy';
      });
    const act = (root: HTMLElement) => [...root.querySelectorAll<HTMLButtonElement>('quader-repository-items .files-actions button')];
    const r = await helm('local');
    expect(act(r.root).map((b) => text(b))).toEqual(['upload Upload chart']);
    act(r.root)[0]!.click();
    await settle(r.fixture);
    expect(text(document.querySelector('quader-helm-upload-dialog .target')!)).toBe('web/charts-local');
    // A reader and a remote repository have none.
    expect(act((await helm('local', false)).root)).toEqual([]);
    expect(act((await helm('remote')).root)).toEqual([]);
  });

  it('R-GO-006 a Go repository offers Upload module in its toolbar to who may deploy, and opens its dialog', async () => {
    const go = (cls: RepoDoc['class'], deploy = true) =>
      open({ key: `go-${cls}`, project: 'web', class: cls, format: 'go' }, ({ catalog, session }) => {
        catalog.formatsResult = [GENERIC_FORMAT, PACKAGE_FORMAT, GO_FORMAT];
        session.allow = (c) => deploy || c.action !== 'deploy';
      });
    const act = (root: HTMLElement) => [...root.querySelectorAll<HTMLButtonElement>('quader-repository-items .files-actions button')];
    const r = await go('local');
    expect(act(r.root).map((b) => text(b))).toEqual(['upload Upload module']);
    act(r.root)[0]!.click();
    await settle(r.fixture);
    expect(text(document.querySelector('quader-go-upload-dialog .target')!)).toBe('web/go-local');
    // A reader and a remote repository have none.
    expect(act((await go('local', false)).root)).toEqual([]);
    expect(act((await go('remote')).root)).toEqual([]);
  });

  it('R-HF-037 a Hugging Face repository offers Upload files in its toolbar to who may deploy, and opens its dialog', async () => {
    const hf = (cls: RepoDoc['class'], deploy = true) =>
      open({ key: `hf-${cls}`, project: 'web', class: cls, format: 'huggingface' }, ({ catalog, session }) => {
        catalog.formatsResult = [GENERIC_FORMAT, PACKAGE_FORMAT, HUGGINGFACE_FORMAT];
        session.allow = (c) => deploy || c.action !== 'deploy';
      });
    const act = (root: HTMLElement) => [...root.querySelectorAll<HTMLButtonElement>('quader-repository-items .files-actions button')];
    const r = await hf('local');
    expect(act(r.root).map((b) => text(b))).toEqual(['upload Upload files']);
    act(r.root)[0]!.click();
    await settle(r.fixture);
    expect(text(document.querySelector('quader-huggingface-upload-dialog .target')!)).toBe('web/hf-local');
    // A reader and a remote repository have none.
    expect(act((await hf('local', false)).root)).toEqual([]);
    expect(act((await hf('remote')).root)).toEqual([]);
  });

  it('R-MVN-006 a Maven repository offers Upload package in its toolbar to who may deploy, and opens its dialog', async () => {
    const maven = (cls: RepoDoc['class'], deploy = true) =>
      open({ key: `maven-${cls}`, project: 'web', class: cls, format: 'maven' }, ({ catalog, session }) => {
        catalog.formatsResult = [GENERIC_FORMAT, PACKAGE_FORMAT, { ...PACKAGE_FORMAT, name: 'maven', displayName: 'Maven' }];
        session.allow = (c) => deploy || c.action !== 'deploy';
      });
    const act = (root: HTMLElement) => [...root.querySelectorAll<HTMLButtonElement>('quader-repository-items .files-actions button')];
    const r = await maven('local');
    expect(act(r.root).map((b) => text(b))).toEqual(['upload Upload package']);
    act(r.root)[0]!.click();
    await settle(r.fixture);
    expect(text(document.querySelector('quader-maven-upload-dialog .target')!)).toBe('web/maven-local');
    // A reader and a remote repository have none.
    expect(act((await maven('local', false)).root)).toEqual([]);
    expect(act((await maven('remote')).root)).toEqual([]);
  });

  it('R-CARGO-023 a Cargo repository shows its publish line where the upload stands, to who may deploy, and a remote and a reader none', async () => {
    const cargo = (cls: RepoDoc['class'], deploy = true) =>
      open({ key: `crates.${cls}`, project: 'web', class: cls, format: 'cargo' }, ({ catalog, session }) => {
        catalog.formatsResult = [GENERIC_FORMAT, PACKAGE_FORMAT, { ...PACKAGE_FORMAT, name: 'cargo', displayName: 'Cargo' }];
        session.allow = (c) => deploy || c.action !== 'deploy';
      });
    const line = (root: HTMLElement) => [...root.querySelectorAll<HTMLInputElement>('quader-repository-items [data-testid="cargo-publish"] quader-address-field input')];
    const r = await cargo('local');
    await waitUntil(r.fixture, () => line(r.root).length === 1, 'the publish line');
    expect(line(r.root).map((i) => i.value)).toEqual(['cargo publish --registry crates-local']);
    // No upload beside it: the publish is Cargo's own.
    expect(text(r.root.querySelector('quader-repository-items')!)).not.toContain('Upload');
    const v = await cargo('virtual');
    await waitUntil(v.fixture, () => line(v.root).length === 1, 'the publish line of the virtual repository');
    expect((await cargo('local', false)).root.querySelector('[data-testid="cargo-publish"]')).toBeNull();
    expect((await cargo('remote')).root.querySelector('[data-testid="cargo-publish"]')).toBeNull();
  });

  it('R-EP-005 under Cargo\'s publish line, which names no address, stands the host its client uses where that is not the page\'s', async () => {
    const said = async (host: FakeClientSetupReads['host'], visitor = false) => {
      const r = await open({ key: 'crates-local', project: 'web', class: 'local', format: 'cargo' }, ({ catalog, setups }) => {
        catalog.formatsResult = [GENERIC_FORMAT, { ...PACKAGE_FORMAT, name: 'cargo', displayName: 'Cargo' }];
        setups.host = host;
        setups.visitor = visitor;
      });
      const at = r.root.querySelector('[data-testid="cargo-publish"]')!;
      await waitUntil(r.fixture, () => at.querySelector('quader-address-field, [data-testid="command-host"]') !== null, 'the publish line');
      const sentence = at.querySelector('[data-testid="command-host"]');
      return { line: at.querySelector<HTMLInputElement>('input')?.value ?? null, sentence: sentence && text(sentence) };
    };
    const line = 'cargo publish --registry crates-local';
    expect(await said(null)).toEqual({ line, sentence: null });
    expect(await said({ name: 'clients.example.com', publishLeftOut: false, personalTokens: true })).toEqual({ line, sentence: 'Clients use clients.example.com: this host serves no packages.' });
    expect(await said({ name: null, publishLeftOut: false, personalTokens: true })).toEqual({ line: null, sentence: 'This host serves no packages. Ask an administrator which host does.' });
    expect((await said({ name: null, publishLeftOut: false, personalTokens: true }, true)).sentence).toBe('This host serves no packages. Sign in, or ask an administrator, to learn which host does.');
    expect(await said({ name: 'read.example.com', publishLeftOut: true, personalTokens: true })).toEqual({ line: null, sentence: 'No host of this installation takes a publish. Ask an administrator.' });
  });

  it('R-HEX-023 a Hex repository offers Upload package and its mix hex.publish to who may deploy, and a remote and a reader neither', async () => {
    const hex = (cls: RepoDoc['class'], deploy = true) =>
      open({ key: `hex-${cls}`, project: 'web', class: cls, format: 'hex' }, ({ catalog, session }) => {
        catalog.formatsResult = [GENERIC_FORMAT, PACKAGE_FORMAT, { ...PACKAGE_FORMAT, name: 'hex', displayName: 'Hex' }];
        session.allow = (c) => deploy || c.action !== 'deploy';
      });
    const act = (root: HTMLElement) => [...root.querySelectorAll<HTMLButtonElement>('quader-repository-items .files-actions > button')];
    const line = (root: HTMLElement) => [...root.querySelectorAll<HTMLInputElement>('quader-repository-items [data-testid="hex-publish"] quader-address-field input')];
    const r = await hex('local');
    await waitUntil(r.fixture, () => line(r.root).length === 1, 'the publish line');
    // The line holds no key: the page reads it without a credential, and the export of the token is not there.
    expect(line(r.root).map((i) => i.value)).toEqual(['HEX_API_URL=https://quader.example.net/api/hex/web/hex-local/api mix hex.publish']);
    expect(act(r.root).map((b) => text(b))).toEqual(['upload Upload package']);
    act(r.root)[0]!.click();
    await settle(r.fixture);
    expect(text(document.querySelector('quader-hex-upload-dialog .target')!)).toBe('web/hex-local');
    const reader = await hex('local', false);
    expect(reader.root.querySelector('[data-testid="hex-publish"]')).toBeNull();
    expect(act(reader.root)).toEqual([]);
    expect((await hex('remote')).root.querySelector('[data-testid="hex-publish"]')).toBeNull();
  });

  it('R-GEMS-024 a RubyGems repository offers Upload gem and its push line to who may deploy, and a remote and a reader neither', async () => {
    const gems = (cls: RepoDoc['class'], deploy = true) =>
      open({ key: `gems-${cls}`, project: 'web', class: cls, format: 'rubygems' }, ({ catalog, session }) => {
        catalog.formatsResult = [GENERIC_FORMAT, PACKAGE_FORMAT, { ...PACKAGE_FORMAT, name: 'rubygems', displayName: 'RubyGems' }];
        session.allow = (c) => deploy || c.action !== 'deploy';
      });
    const act = (root: HTMLElement) => [...root.querySelectorAll<HTMLButtonElement>('quader-repository-items .files-actions > button')];
    const line = (root: HTMLElement) => [...root.querySelectorAll<HTMLInputElement>('quader-repository-items [data-testid="gem-push"] quader-address-field input')];
    const r = await gems('local');
    await waitUntil(r.fixture, () => line(r.root).length === 1, 'the push line');
    // The push line holds no key: the page reads it without a credential.
    expect(line(r.root).map((i) => i.value)).toEqual(['gem push acme-billing-2.4.0.gem --host https://quader.example.net/api/rubygems/web/gems-local']);
    expect(act(r.root).map((b) => text(b))).toEqual(['upload Upload gem']);
    act(r.root)[0]!.click();
    await settle(r.fixture);
    expect(text(document.querySelector('quader-rubygems-upload-dialog .target')!)).toBe('web/gems-local');
    const v = await gems('virtual');
    await waitUntil(v.fixture, () => line(v.root).length === 1, 'the push line of the virtual repository');
    const reader = await gems('local', false);
    expect(reader.root.querySelector('[data-testid="gem-push"]')).toBeNull();
    expect(act(reader.root)).toEqual([]);
    expect((await gems('remote')).root.querySelector('[data-testid="gem-push"]')).toBeNull();
  });

  it("R-PUB-025 a Dart and Flutter repository offers Upload package and the two lines of dart pub publish to who may deploy", async () => {
    const pub = (cls: RepoDoc['class'], deploy = true) =>
      open({ key: `dart-${cls}`, project: 'web', class: cls, format: 'pub' }, ({ catalog, session }) => {
        catalog.formatsResult = [GENERIC_FORMAT, PACKAGE_FORMAT, { ...PACKAGE_FORMAT, name: 'pub', displayName: 'Dart and Flutter' }];
        session.allow = (c) => deploy || c.action !== 'deploy';
      });
    const r = await pub('local');
    const lines = () => [...r.root.querySelectorAll<HTMLInputElement>('[data-testid="pub-publish"] quader-address-field input')].map((i) => i.value);
    await waitUntil(r.fixture, () => lines().length === 2, 'the publish lines');
    expect(lines()).toEqual(['publish_to: https://quader.example.net/api/pub/web/dart-local', 'dart pub publish']);
    const act = [...r.root.querySelectorAll<HTMLButtonElement>('quader-repository-items .files-actions > button')];
    expect(act.map((b) => text(b))).toEqual(['upload Upload package']);
    act[0]!.click();
    await settle(r.fixture);
    expect(text(document.querySelector('quader-pub-upload-dialog .target')!)).toBe('web/dart-local');
    expect((await pub('local', false)).root.querySelector('[data-testid="pub-publish"]')).toBeNull();
    expect((await pub('remote')).root.querySelector('[data-testid="pub-publish"]')).toBeNull();
  });

  it('R-APK-022 R-CONDA-022 an apk and a Conda repository offer Upload package to who may deploy, local or virtual, and open their dialog', async () => {
    const repo = (format: 'apk' | 'conda', cls: RepoDoc['class'], deploy = true) =>
      open({ key: `${format}-${cls}`, project: 'web', class: cls, format }, ({ catalog, session }) => {
        catalog.formatsResult = [GENERIC_FORMAT, PACKAGE_FORMAT, { ...PACKAGE_FORMAT, name: format, displayName: format }];
        session.allow = (c) => deploy || c.action !== 'deploy';
      });
    const act = (root: HTMLElement) => [...root.querySelectorAll<HTMLButtonElement>('quader-repository-items .files-actions > button')];
    for (const format of ['apk', 'conda'] as const) {
      for (const cls of ['local', 'virtual'] as const) {
        expect(act((await repo(format, cls)).root).map((b) => text(b)), `${format} ${cls}`).toEqual(['upload Upload package']);
      }
      const r = await repo(format, 'local');
      act(r.root)[0]!.click();
      await settle(r.fixture);
      expect(text(document.querySelector(`quader-${format}-upload-dialog .target`)!)).toBe(`web/${format}-local`);
      // A reader and a remote repository have none.
      expect(act((await repo(format, 'local', false)).root)).toEqual([]);
      expect(act((await repo(format, 'remote')).root)).toEqual([]);
    }
  });

  it('R-UI-052 R-UI-144 an empty repository says how it is filled and offers the upload to who may upload; a disabled one offers nothing', async () => {
    const empty = async (disabled: boolean, deploy = true) => {
      const r = await renderScreen(RepositoryContent, {
        inputs: { project: 'web', key: 'generic-local' },
        setup: (get) => {
          const catalog = get(RepositoriesApi) as FakeRepositoriesApi;
          catalog.formatsResult = [GENERIC_FORMAT];
          catalog.repositories = catalog.repositories.map((x) => (x.key === 'generic-local' ? { ...x, disabled } : x));
          (get(FilesApi) as FakeFilesApi).children = () => async () => ({ items: [], nextCursor: null });
          (get(SessionApi) as FakeSessionApi).allow = (c) => deploy || c.action !== 'deploy';
        },
      });
      await settle(r.fixture);
      return r;
    };
    const r = await empty(false);
    const state = r.root.querySelector('quader-data-table quader-empty-state')!;
    // The caller may upload here (the fake allows every check): the toolbar offers the upload, the empty state says so (Q-UI-512).
    expect(text(state)).toContain('This repository holds no files yet. Upload files here or with your client.');
    expect(state.querySelector(':is(a, button)')).toBeNull();
    expect(text(r.root.querySelector('.files-actions')!)).toContain('Upload files');
    await expectAccessible(r.root);
    const off = await empty(true);
    expect(off.root.querySelector('quader-data-table quader-empty-state :is(a, button)')).toBeNull();
    expect(text(off.root.querySelector('quader-data-table quader-empty-state')!)).toBe('This repository holds no files yet.');
    // A reader is told who fills it; Set up client stands once, in the header (Q-UI-555).
    const reader = await empty(false, false);
    const said = reader.root.querySelector('quader-data-table quader-empty-state')!;
    expect(text(said)).toBe('This repository holds no files yet. Members who may upload to it fill it with their client.');
    expect(said.querySelector(':is(a, button)')).toBeNull();
    expect([...reader.root.querySelectorAll('a, button')].filter((b) => text(b) === 'Set up client')).toHaveLength(1);
  });

  it('R-UI-192 the page of a system repository offers no client action: no Set up client, no upload, no sentence about clients', async () => {
    const trivy = await open(
      { key: 'scanner-trivy', project: 'upstream', class: 'remote', format: 'oci', description: 'Image scanning database (Trivy)' },
      ({ packages }) => {
        packages.packages = [];
      },
    );
    expect([...trivy.root.querySelectorAll('a, button')].some((b) => text(b) === 'Set up client')).toBe(false);
    expect([...trivy.root.querySelectorAll('a')].some((a) => (a.getAttribute('href') ?? '').endsWith('/setup'))).toBe(false);
    expect(text(trivy.root.querySelector('quader-data-table quader-empty-state')!)).toBe('This repository has cached no images yet.');
    expect(text(trivy.root)).not.toContain('clients have pulled');
    expect(text(trivy.root.querySelector('quader-page-header .page-header-actions')!)).toContain('Settings');

    // The local one: the server refuses every deploy to it (R-REPO-075), so neither the toolbar nor the empty state offers one; it
    // lists its databases (R-UI-194), none yet, and while ClamAV definition updates is off it has no Set up client.
    const clamav = await renderScreen(RepositoryContent, {
      inputs: { project: 'upstream', key: 'clamav' },
      setup: (get) => {
        const catalog = get(RepositoriesApi) as FakeRepositoriesApi;
        catalog.repositories = [
          ...catalog.repositories,
          { key: 'clamav', project: 'upstream', class: 'local', format: 'clamav', description: 'ClamAV definitions' } as never,
        ];
        (get(FilesApi) as FakeFilesApi).tree.set('upstream/clamav', []);
      },
    });
    await settle(clamav.fixture);
    // A repository of a system-only format is shown as System, says that the installation fills it, and its badge says it again as
    // the tooltip (Q-UI-1203); the remote system repository keeps its class.
    const badge = clamav.root.querySelector<HTMLElement>('quader-page-header .class-badge')!;
    expect(text(badge)).toBe('settings System');
    expect(badge.getAttribute('tabindex')).toBe('0');
    expect(text(clamav.root.querySelector('.page-header-description')!)).toBe(
      'Filled by this installation itself, on a schedule; nobody publishes to it.',
    );
    expect(text(trivy.root.querySelector('quader-page-header .class-badge')!)).toBe('cloud_download Remote');
    expect(clamav.root.querySelector('.files-actions')?.textContent ?? '').not.toMatch(/Upload files|New folder/);
    expect(text(clamav.root.querySelector('quader-clamav-databases quader-empty-state')!)).toBe(
      "Quader has stored no ClamAV definitions yet. The malware scan's updater fills this repository.",
    );
    expect([...clamav.root.querySelectorAll('a, button')].some((b) => text(b) === 'Set up client')).toBe(false);
  });

  it('R-UI-269 a format without a client command has no button and no column Actions, in the list and in an opened row', async () => {
    // Every format of the interface has its clients; a format the server registered after this interface was built has none here.
    @Component({
      imports: [RepositoryItems],
      template: `<quader-repository-items repository="web/later-local" format="later" [shape]="shape" />`,
    })
    class Host {
      readonly shape = contentShapeOf('later');
    }
    const r = await renderScreen(Host, {
      setup: (get) => {
        const packages = get(PackagesApi) as FakePackagesApi;
        packages.packages = packages.packages.slice(0, 1).map((p) => ({ ...p, format: 'later', name: 'zlib', key: undefined, repositories: ['web/later-local'] }));
      },
    });
    r.root.querySelector<HTMLButtonElement>('.name-cell button[aria-expanded]')!.click();
    await settle(r.fixture);
    expect(r.root.querySelectorAll('quader-repository-item-versions tbody tr').length).toBeGreaterThan(0);
    expect(r.root.querySelector('quader-client-command-menu')).toBeNull();
    expect([...r.root.querySelectorAll('thead th')].map((th) => text(th))).not.toContain('Actions');
  });

  it('R-UI-193 the images of a system repository have no pull command and no button Pull, and no address for downloads by path', async () => {
    const trivy = 'https://quader.example.net/v2/upstream/scanner-trivy/';
    const files = 'https://quader.example.net/files/upstream/scanner-trivy/';
    const r = await open({ key: 'scanner-trivy', project: 'upstream', class: 'remote', format: 'oci', description: 'Image scanning database (Trivy)' }, ({ catalog, packages }) => {
      ociFixture(packages);
      packages.packages = packages.packages.map((p) => ({ ...p, repositories: ['upstream/scanner-trivy'] }));
      // The consumer view lists the protocol address and the address for downloads by path, as for any OCI repository.
      catalog.get = async () => ({
        value: { key: 'scanner-trivy', class: 'remote', format: 'oci', description: 'Image scanning database (Trivy)', layout: 'oci', addresses: [trivy, files] },
        etag: '"1"',
      });
    });
    r.root.querySelector<HTMLButtonElement>('.name-cell button[aria-expanded]')!.click();
    await settle(r.fixture);
    const versions = r.root.querySelector('quader-repository-item-versions')!;
    expect(versions.querySelectorAll('tbody tr').length).toBeGreaterThan(0);
    expect(r.root.querySelector('quader-client-command-menu')).toBeNull();
    expect(text(r.root)).not.toContain('Pull');
    expect([...r.root.querySelectorAll('thead th')].map((th) => text(th))).not.toContain('Actions');
    expect((r.get(ClientSetupReads) as FakeClientSetupReads).calls).toEqual([]);
    expect(r.root.querySelector('quader-address-field')).toBeNull();
    // The consumer view has no upstream and the address for downloads by path is not offered: no tab Details.
    expect([...r.root.querySelectorAll('quader-repository-tabs a.tab-link')].map((a) => text(a))).toEqual(['Images', 'Upstream', 'Downloads']);
    expect(text(r.root)).not.toContain('Address for downloads by path');
    await expectAccessible(r.root);
  });

  it('R-UI-193 a file of a system repository offers no Download, no download address and no download with curl, and says why in one sentence; its folder copies no address', async () => {
    const at = async (filePath: string) => {
      const r = await renderScreen(RepositoryContent, {
        inputs: { project: 'upstream', key: 'clamav', filePath },
        setup: (get) => {
          const catalog = get(RepositoriesApi) as FakeRepositoriesApi;
          catalog.formatsResult = [GENERIC_FORMAT];
          catalog.repositories = [
            ...catalog.repositories,
            { key: 'clamav', project: 'upstream', class: 'local', format: 'generic', description: 'ClamAV definitions' } as never,
          ];
          (get(FilesApi) as FakeFilesApi).tree.set('upstream/clamav', [
            { path: 'main', kind: 'folder' },
            { path: 'main/main.cvd', kind: 'file', size: 4096 },
          ]);
        },
      });
      await settle(r.fixture);
      return r;
    };
    const file = await at('main/main.cvd');
    // No one deletes a definition file by hand (Q-REPO-416), and while the switch is off no client downloads it.
    expect(text(file.root.querySelector('.file-actions')!)).not.toContain('Delete');
    expect(text(file.root.querySelector('.file-actions')!)).not.toContain('Download');
    expect(file.root.querySelector('quader-address-field')).toBeNull();
    expect(text(file.root.querySelector('[data-testid="file-system"]')!)).toBe(
      "Only Quader's malware scan reads this file while ClamAV definition updates is off; clients cannot download it.",
    );
    const details = file.root.querySelector<HTMLElement>('quader-disclosure.details')!;
    details.querySelector<HTMLButtonElement>('button[aria-expanded]')!.click();
    await settle(file.fixture);
    // The item's request stays: the management API answers it; the download by path does not.
    const commands = [...details.querySelectorAll('pre.code-block')].map((e) => e.textContent ?? '').filter((b) => b.startsWith('quader_curl'));
    expect(commands).toHaveLength(1);
    expect(commands[0]).toContain('/items?path=');
    expect(text(details)).not.toContain('Download with curl');
    // Quader writes the file for its own work: Details has no block Properties and its hint names none, and nothing asks the server for
    // them (R-STOR-020, Q-UI-1840).
    expect(details.querySelector('quader-item-properties')).toBeNull();
    expect(text(details)).toContain('Every checksum, the downloads, and the file as the API describes it.');
    expect((file.get(PropertiesApi) as FakePropertiesApi).calls).toEqual([]);
    await expectAccessible(file.root);

    const folder = await at('main');
    expect(folder.root.querySelectorAll('quader-data-table tbody tr')).toHaveLength(1);
    expect(folder.root.querySelector('quader-data-table quader-copy-button')).toBeNull();
    expect([...folder.root.querySelectorAll('quader-data-table thead th')].map((th) => text(th))).toEqual(['Name', 'Size', 'Last change']);
    // Nor does its folder have the section Details, which holds only the properties.
    expect(folder.root.querySelector('quader-disclosure.folder-details')).toBeNull();
    expect((folder.get(PropertiesApi) as FakePropertiesApi).calls).toEqual([]);
  });

  it('R-UI-010 a file\'s Details list who holds which permission on it for the reader the effective read admits; a row explains only to who may explain', async () => {
    const at = async (capabilities: readonly string[], manage: boolean) => {
      // Details opens as the reader left it (`remember`): each reader starts with it closed.
      browserStorage.clear('local');
      const r = await renderScreen(RepositoryContent, {
        inputs: { project: 'web', key: 'generic-local', filePath: 'releases/app.tar.gz' },
        capabilities,
        setup: (get) => {
          (get(FilesApi) as FakeFilesApi).tree.set('web/generic-local', [
            { path: 'releases', kind: 'folder' },
            { path: 'releases/app.tar.gz', kind: 'file', size: 4096 },
          ]);
          (get(SessionApi) as FakeSessionApi).allow = (c) => c.action !== 'manage' || manage;
          (get(OwnershipApi) as FakeOwnershipApi).reads.set(
            'web/generic-local|path:releases/app.tar.gz',
            effective(
              'web/generic-local',
              [
                holder('user:priya', { displayName: 'Priya Raman', actions: ['read', 'deploy', 'delete'] }),
                holder('group:team-web', { actions: ['read'], sources: [{ kind: 'policy', name: 'web-readers', project: 'web' }] }),
              ],
              { format: 'generic', path: 'releases/app.tar.gz', visibility: 'internal' },
            ),
          );
        },
      });
      await settle(r.fixture);
      const details = r.root.querySelector<HTMLElement>('quader-disclosure.details')!;
      const toggle = details.querySelector<HTMLButtonElement>('button[aria-expanded]')!;
      expect(toggle.getAttribute('aria-expanded')).toBe('false');
      // A closed section reads nothing, and says no read either: no status in the fold.
      expect(details.querySelector('quader-access-holders quader-loading')).toBeNull();
      toggle.click();
      await settle(r.fixture);
      // The rights' check, then the effective read, where the reader may read it.
      if (capabilities.includes('policies:read') || manage) {
        await waitUntil(r.fixture, () => !!details.querySelector('quader-access-holders tbody tr'), 'the effective permissions');
      }
      return { ...r, details };
    };
    const admin = await at(['policies:read', 'identities:read'], false);
    const block = admin.details.querySelector('quader-access-holders')!;
    expect(text(admin.details)).toContain('Effective permissions');
    const rows = [...block.querySelectorAll('tbody tr')].map((tr) => text(tr));
    expect(rows[0]).toContain('Priya Raman');
    expect(rows[0]).toContain('read, deploy, delete');
    expect(rows[1]).toContain('web-readers');
    expect(text(block.querySelector('[data-testid="holders-level"]')!)).toContain('every signed-in internal user reads it');
    expect(block.querySelectorAll('[data-testid="holder-explain"]')).toHaveLength(2);
    expect((admin.get(OwnershipApi) as FakeOwnershipApi).effectiveReads).toEqual(['web/generic-local|path:releases/app.tar.gz']);
    await expectAccessible(admin.root);
    // A holder of manage on the file reads who holds it too, but explains no one else (Q-AUTHZ-401).
    const manager = await at([], true);
    expect(manager.details.querySelectorAll('quader-access-holders tbody tr')).toHaveLength(2);
    expect(manager.details.querySelector('[data-testid="holder-explain"]')).toBeNull();
    // A reader without either sees no block, and nothing asks for it.
    const reader = await at([], false);
    expect(reader.details.querySelector('quader-access-holders')).toBeNull();
    expect(text(reader.details)).not.toContain('Effective permissions');
    expect((reader.get(OwnershipApi) as FakeOwnershipApi).effectiveReads).toEqual([]);
  });

  it('R-UI-144 an empty package repository shows Set up client once, in its header, and its empty state says what fills it and for whom', async () => {
    const owner = await open(NPM_REPO, ({ packages }) => {
      packages.packages = [];
    });
    const state = owner.root.querySelector('quader-data-table quader-empty-state')!;
    expect(text(state)).toBe('This repository holds no packages yet. Publish a package with your client; Set up client shows how.');
    expect(state.querySelector(':is(a, button)')).toBeNull();
    expect([...owner.root.querySelectorAll('a, button')].filter((b) => text(b) === 'Set up client')).toHaveLength(1);
    expect(owner.root.querySelector('quader-page-header .page-header-actions a.btn')?.textContent?.trim()).toBe('Set up client');
    const reader = await open(NPM_REPO, ({ packages, session }) => {
      packages.packages = [];
      session.allow = (c) => c.action !== 'deploy';
    });
    expect(text(reader.root.querySelector('quader-data-table quader-empty-state')!)).toBe(
      'This repository holds no packages yet. Members who may publish to it fill it with their client.',
    );
  });

  it('R-UI-052 a virtual repository names what it resolves from on its tab Details and a remote one says it lists what clients fetched', async () => {
    const virtual = await open(
      { key: 'npm-all', project: 'web', class: 'virtual', format: 'npm', virtual: { members: ['npm-local', 'npm-remote'] } },
      undefined,
      undefined,
      { tab: 'details' },
    );
    const details = virtual.root.querySelector('.repository-details')!;
    expect(text(details)).toMatch(/Resolves from ?npm-local, npm-remote/);
    expect(details.querySelector<HTMLAnchorElement>('a[href$="/repositories/npm-remote"]')).not.toBeNull();
    const remote = await open({ key: 'npm-cache', project: 'web', class: 'remote', format: 'npm' });
    expect(text(remote.root)).toContain('Only what clients have fetched through this repository is listed here, what it downloaded after a client asked about a version, and, in mirror mode, what a pass has fetched.');
  });

  it('R-TF-013 a Terraform repository names the host bound to it in the header, or that none is bound, and its signing keys on its tab Details', async () => {
    const bound = await open(
      { key: 'tf-local', project: 'web', class: 'local', format: 'terraform', boundHost: 'tf.example.com:8443' },
      undefined,
      undefined,
      { tab: 'details' },
    );
    expect(text(bound.root.querySelector('quader-page-header [data-testid="bound-host"]')!)).toContain('tf.example.com:8443');
    expect(bound.root.querySelector('[data-testid="no-bound-host"]')).toBeNull();
    await waitUntil(bound.fixture, () => !!bound.root.querySelector('[data-testid="terraform-key-table"] tbody tr'), 'the signing keys');
    const row = bound.root.querySelector('[data-testid="terraform-key-table"] tbody tr')!;
    // the key named by its creation with its fingerprint and key ID behind its button (R-UI-283), the algorithm and size, and the public
    // key behind a disclosure below the table (Q-UI-2062)
    expect(text(row)).not.toMatch(/7C1E|4B2D/);
    expect(row.querySelector('th quader-hash-details button')?.getAttribute('aria-label')).toMatch(/^Fingerprints of the key created /);
    expect(text(row)).toContain('ECDSA P-256');
    expect(bound.root.querySelector('quader-terraform-signing-keys quader-public-keys quader-disclosure')).not.toBeNull();
    await expectAccessible(bound.root);

    // Without a bound host the header says so; a repository of another format says nothing of hosts.
    const unbound = await open({ key: 'tf-other', project: 'web', class: 'local', format: 'terraform' });
    expect(text(unbound.root.querySelector('quader-page-header [data-testid="no-bound-host"]')!)).toContain('No host bound');
    const npm = await open(NPM_REPO);
    expect(npm.root.querySelector('[data-testid="no-bound-host"], [data-testid="bound-host"]')).toBeNull();
  });

  it('R-OCI-036 an OCI remote repository lists the images it has cached like a local one, with the fetched time of a tag, and no longer says that they are not listed', async () => {
    const remote: RepoDoc = { key: 'oci-cache', project: 'web', class: 'remote', format: 'oci' };
    const r = await open(remote, ({ packages }) => {
      ociFixture(packages);
      packages.packages = packages.packages.map((p) => (p.format === 'oci' ? { ...p, repositories: ['web/oci-cache'] } : p));
      // The remote fetched its tags, as the server says of each row (storage.md Q-STOR-797).
      for (const v of packages.versionList) if (v.format === 'oci') v.arrivedBy = 'fetch';
    });
    const body = text(r.root);
    expect(body).not.toContain('not listed here yet');
    expect(body).toContain('Only the tags clients have pulled through this repository are listed here');
    const packages = r.get(PackagesApi) as FakePackagesApi;
    expect(packages.listFilters.at(-1)).toMatchObject({ repository: ['web/oci-cache'], format: ['oci'] });
    const opener = r.root.querySelector<HTMLButtonElement>('.name-cell button[aria-expanded]')!;
    opener.click();
    await settle(r.fixture);
    const headers = [...r.root.querySelectorAll('quader-repository-item-versions th')].map((th) => th.textContent?.trim());
    expect(headers).toContain('Fetched');
    expect(headers).not.toContain('Pushed');
    const rows = [...r.root.querySelectorAll('quader-repository-item-versions tbody tr')];
    expect(rows[0]!.querySelector('quader-hash-details')).not.toBeNull();
    await expectAccessible(r.root);
  });

  it('R-OCI-036 an OCI remote repository with nothing cached says so and names the way to fill it', async () => {
    const remote: RepoDoc = { key: 'oci-cache', project: 'web', class: 'remote', format: 'oci' };
    const r = await open(remote, ({ packages }) => {
      packages.packages = [];
    });
    expect(text(r.root)).toContain('This repository has cached no images yet. It fills as clients pull images through it; Set up client shows how.');
  });

  it('R-UI-052 the page has no setup tab: its Set up client opens the setup for this repository', async () => {
    const r = await open(NPM_REPO);
    // One way to the setup (Q-UI-321): the header's action, no tab beside the content.
    expect([...r.root.querySelectorAll('[role="tab"]')].map((t) => text(t))).not.toContain('Set up client');
    const setup = r.root.querySelector('quader-page-header .page-header-actions a.btn');
    expect(setup?.getAttribute('href')).toBe('/projects/web/repositories/npm-local/setup');
    await expectAccessible(r.root);
  });

  it('R-UI-052 R-UI-169 the header holds no address; the tab Details names the address for downloads by path, which Set up client does not show', async () => {
    const npm = 'https://quader.example.net/api/npm/web/npm-local/';
    const files = 'https://quader.example.net/files/web/npm-local/';
    const r = await open(
      NPM_REPO,
      ({ catalog }) => {
        // The consumer view of a reader: the protocol address first, the raw file address after it (R-REPO-010).
        catalog.get = async () => ({
          value: { key: 'npm-local', class: 'local', format: 'npm', description: 'Internal packages', layout: 'npm', addresses: [npm, files] },
          etag: '"1"',
        });
      },
      undefined,
      { tab: 'details' },
    );
    expect(r.root.querySelector('quader-page-header quader-address-field')).toBeNull();
    expect(text(r.root)).not.toContain(npm);
    const details = r.root.querySelector('.repository-details')!;
    expect(details.querySelector<HTMLInputElement>('quader-address-field input')?.value).toBe(files);
    expect(text(details)).toContain('Address for downloads by path (curl, wget)');
    expect(details.querySelector('quader-address-field button')?.getAttribute('aria-label')).toBe('Copy address for downloads by path');
    await expectAccessible(r.root);
  });

  it('R-EP-005 R-UI-052 the address for downloads by path names the host the server names for it, and Details has none where none is named', async () => {
    const at = (host: string | null) => open(NPM_REPO, ({ catalog }) => (catalog.clientsUrlResult = host), undefined, { tab: 'details' });
    const field = (r: { root: HTMLElement }) => r.root.querySelector<HTMLInputElement>('.repository-details quader-address-field input');
    expect(field(await at('https://clients.example.com:8443'))?.value).toBe('https://clients.example.com:8443/files/web/npm-local/');
    const none = await at(null);
    expect(field(none)).toBeNull();
    expect(text(none.root)).not.toContain('Address for downloads by path');
  });

  it('R-UI-052 Details is a tab of its own, the last, with its address, in place of a section under the list', async () => {
    // The full document of an Owner: the address for downloads by path is built as the reader's view lists it.
    const local = await open(NPM_REPO);
    const links = [...local.root.querySelectorAll<HTMLAnchorElement>('quader-repository-tabs a.tab-link')];
    // Cleanup stands before Details for a holder of manage (R-UI-282); Details stays the last.
    expect(links.map((a) => text(a))).toEqual(['Packages', 'Cleanup', 'Details']);
    expect(links[0]!.getAttribute('aria-current')).toBe('page');
    expect(links[1]!.getAttribute('href')).toBe('/projects/web/repositories/npm-local/cleanup');
    expect(links[2]!.getAttribute('href')).toBe('/projects/web/repositories/npm-local/details');
    expect(local.root.querySelector('quader-disclosure, .repository-details')).toBeNull();
    expect(local.root.querySelector('quader-repository-items')).not.toBeNull();

    const tab = await open(NPM_REPO, undefined, undefined, { tab: 'details' });
    const current = [...tab.root.querySelectorAll<HTMLAnchorElement>('quader-repository-tabs a.tab-link')];
    expect(current[2]!.getAttribute('aria-current')).toBe('page');
    expect(tab.root.querySelector('quader-repository-items')).toBeNull();
    expect(text(tab.root.querySelector('.repository-details')!)).toContain('Address for downloads by path (curl, wget)');
    expect(tab.root.querySelector<HTMLInputElement>('.repository-details quader-address-field input')?.value).toMatch(/\/files\/web\/npm-local\/?$/);
    await expectAccessible(tab.root);

    // A remote repository's strip ends with Details, after Upstream and Downloads; its Details names the upstream.
    const remote = await open({ key: 'npm-cache', project: 'web', class: 'remote', format: 'npm', remote: { url: 'https://registry.npmjs.org' } }, undefined, undefined, { tab: 'details' });
    expect([...remote.root.querySelectorAll('quader-repository-tabs a.tab-link')].map((a) => text(a))).toEqual(['Packages', 'Upstream', 'Downloads', 'Cleanup', 'Details']);
    expect(text(remote.root.querySelector('.repository-details')!)).toMatch(/Caches ?https:\/\/registry\.npmjs\.org/);
  });

  it('R-UI-052 a repository without details has no strip, and the address of its tab Details leads to its content', async () => {
    const r = await renderScreen(RepositoryContent, {
      inputs: { project: 'web', key: 'generic-local', tab: 'details' },
      setup: (get) => {
        // A reader who does not manage the repository: no tab Cleanup either (R-UI-282).
        (get(SessionApi) as FakeSessionApi).allow = (c) => c.action !== 'manage';
        (get(RepositoriesApi) as FakeRepositoriesApi).formatsResult = [GENERIC_FORMAT];
        (get(FilesApi) as FakeFilesApi).children = () => async () => ({ items: [], nextCursor: null });
      },
    });
    await settle(r.fixture);
    expect(r.root.querySelector('quader-repository-tabs')).toBeNull();
    expect(r.get(Router).url).toBe('/projects/web/repositories/generic-local');
  });

  it('R-UI-052 R-CUR-005 an unlisted remote has Upstream and Downloads only for a reader whom its queue answers, read once with its counts, and the address of either tab leads anyone else to the content', async () => {
    const notFound = (): ApiError => new ApiError(404, null, null, null, { call: { method: 'GET', path: '/api/v1/projects/web/repositories/drops/downloads' } });
    const at = async (unlisted: boolean, answer: 'counts' | ApiError, tab?: 'downloads' | 'upstream') => {
      const r = await renderScreen(RepositoryContent, {
        inputs: { project: 'web', key: 'drops', ...(tab ? { tab } : {}) },
        setup: (get) => {
          (get(SessionApi) as FakeSessionApi).allow = (c) => c.action !== 'manage';
          const catalog = get(RepositoriesApi) as FakeRepositoriesApi;
          catalog.formatsResult = [GENERIC_FORMAT];
          catalog.repositories = [{ key: 'drops', project: 'web', class: 'remote', format: 'generic', unlisted, remote: { url: 'https://files.example.org/' } } as never];
          (get(FilesApi) as FakeFilesApi).children = () => async () => ({ items: [], nextCursor: null });
          const queue = get(RemoteDownloadsApi) as FakeRemoteDownloadsApi;
          if (answer === 'counts') queue.counts = { waiting: 0, running: 0, failed: 2, done: 4 };
          else queue.listError = answer;
        },
      });
      await settle(r.fixture);
      const queue = r.get(RemoteDownloadsApi) as FakeRemoteDownloadsApi;
      return { r, reads: queue.listCalls.length, url: r.get(Router).url, tabs: [...r.root.querySelectorAll('quader-repository-tabs a.tab-link')].map((a) => text(a)) };
    };

    const closed = await at(true, notFound());
    expect(closed.tabs).toEqual(['Files', 'Details']);
    expect(closed.reads).toBe(1);
    for (const tab of ['downloads', 'upstream'] as const) expect((await at(true, notFound(), tab)).url).toBe('/projects/web/repositories/drops');

    const open = await at(true, 'counts');
    expect(open.tabs).toEqual(['Files', 'Upstream', 'Downloads · 2 failed', 'Details']);
    expect(open.reads).toBe(1);
    expect((await at(true, 'counts', 'downloads')).url).toBe('/');
    // A failure that is no answer about the reader hides nothing.
    expect((await at(true, new ApiError(503, null, null, null, { call: { method: 'GET', path: '/api/v1/projects/web/repositories/drops/downloads' } }))).tabs).toEqual(['Files', 'Upstream', 'Downloads', 'Details']);
    // A listed remote has both tabs from the start, whatever its queue answers.
    expect((await at(false, notFound())).tabs).toEqual(['Files', 'Upstream', 'Downloads', 'Details']);
  });

  it('R-UI-052 a disabled repository offers no Set up client and says that it is disabled', async () => {
    const r = await open({ ...NPM_REPO, disabled: true });
    expect([...r.root.querySelectorAll('quader-page-header a')].map((a) => text(a))).not.toContain('Set up client');
    expect(text(r.root.querySelector('quader-page-header')!)).toContain('Disabled');
    await expectAccessible(r.root);
  });

  it('R-UI-190 a retired registry of upstream says No longer offered and what that means to who reads the configuration; any other reader sees Disabled', async () => {
    const npmjs: RepoDoc = { key: 'npmjs', project: 'upstream', class: 'remote', format: 'npm', description: 'npm public registry', disabled: true };
    const admin = await renderScreen(RepositoryContent, {
      inputs: { project: 'upstream', key: 'npmjs' },
      capabilities: ['repositories:read-config'],
      setup: (get) => {
        const catalog = get(RepositoriesApi) as FakeRepositoriesApi;
        catalog.repositories = [...catalog.repositories, npmjs as never];
        catalog.formatsResult = [GENERIC_FORMAT, PACKAGE_FORMAT, OCI_FORMAT];
        (get(UpstreamApi) as FakeUpstreamApi).set('npmjs', { state: 'retired' });
      },
    });
    await settle(admin.fixture);
    const header = text(admin.root.querySelector('quader-page-header')!);
    expect(header).toContain('No longer offered');
    expect(header).not.toContain('Disabled');
    expect(text(admin.root.querySelector('.banner-warning > span:not(.material-icons)')!)).toBe(
      'Quader no longer offers this registry. It serves nothing, its cached content is removed, and a virtual repository that lists it skips it.',
    );
    await expectAccessible(admin.root);

    const reader = await open(npmjs);
    expect(text(reader.root.querySelector('quader-page-header')!)).toContain('Disabled');
    expect(reader.root.querySelector('.banner-warning')).toBeNull();
  });

  it('R-UI-052 the Settings action is offered to who can read the configuration, and leads to the settings route', async () => {
    const owner = await open(NPM_REPO);
    const settings = [...owner.root.querySelectorAll('.page-header-actions a')].find((a) => a.textContent?.trim() === 'Settings');
    expect(settings?.getAttribute('href')).toBe('/projects/web/repositories/npm-local/settings');
    const reader = await open(NPM_REPO, undefined, []);
    expect([...reader.root.querySelectorAll('.page-header-actions a')].map((a) => a.textContent?.trim())).not.toContain('Settings');
  });

  it('R-UI-169 R-UI-126 the header has no address field: Set up client, where the address stands, is the first of its actions, in the one style of that action', async () => {
    const r = await open(NPM_REPO);
    const header = r.root.querySelector('quader-page-header')!;
    expect(header.querySelector('quader-address-field, input')).toBeNull();
    const actions = header.querySelector('.page-header-actions')!;
    const order = [...actions.querySelectorAll('a.btn, button.btn')].map((e) => e.getAttribute('aria-label') ?? text(e));
    expect(order).toEqual(['Set up client', 'Settings', 'More actions']);
    const setup = actions.querySelector('a.btn')!;
    expect(setup.classList.contains('btn-default')).toBe(true);
    expect(setup.getAttribute('href')).toBe('/projects/web/repositories/npm-local/setup');
    await expectAccessible(r.root);
  });

  it('R-UI-052 the filter of the list is sent to the server and lives in the URL', async () => {
    const r = await open(NPM_REPO, undefined, undefined, { q: 'left' });
    const packages = r.get(PackagesApi) as FakePackagesApi;
    expect(packages.listFilters.at(-1)).toMatchObject({ q: 'left' });
    const items = r.fixture.debugElement.query((d) => d.componentInstance instanceof RepositoryItems);
    expect(items).toBeTruthy();
  });

  it('R-UI-096 R-UI-167 the visit counts once the repository was read; a repository its page does not find is forgotten and never recorded', async () => {
    const store = 'quader.frequent.00000000-0000-0000-0000-000000000001';
    browserStorage.clear('local');
    const found = await open(NPM_REPO);
    const remembered = (r: typeof found) => r.get(FrequentPlaces).recentRepositories().map((v) => v.id);
    expect(remembered(found)).toEqual(['web/npm-local']);

    // The page of a repository that was deleted since: the entry that led here goes, and the 404 records no visit.
    const missing = await renderScreen(RepositoryContent, {
      inputs: { project: 'web', key: 'gone' },
      setup: () => {
        const entries = ['web/gone', 'web/npm-local'].map((id, i) => ({ id, visits: 1, last: 1000 - i }));
        browserStorage.set('local', store, JSON.stringify({ repositories: entries, projects: [] }));
      },
    });
    await settle(missing.fixture);
    expect(remembered(missing)).toEqual(['web/npm-local']);
    browserStorage.clear('local');
  });

  it('R-UI-213 the images are read again every 30 s in place: a pushed image appears, an open row stays open and its tags follow a push', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
    try {
      const r = await open(OCI_REPO, ({ packages }) => ociFixture(packages));
      const packages = r.get(PackagesApi) as FakePackagesApi;
      const imageRow = () => [...r.root.querySelectorAll('tbody tr')].find((tr) => tr.textContent?.includes('team/app'))!;
      const row = imageRow();
      const opener = row.querySelector<HTMLButtonElement>('.name-cell button[aria-expanded]')!;
      opener.click();
      await settle(r.fixture);
      const versionRows = () => [...r.root.querySelectorAll('quader-repository-item-versions tbody tr')];
      const tags = () => versionRows().map((tr) => text(tr.querySelector('th a')!));
      expect(tags()).toEqual(['1.2.0', '1.1.0']);
      const app = packages.packages.find((p) => p.name === 'team/app')!;
      const tag = packages.versionList.find((v) => v.packageId === app.id && v.version === '1.2.0')!;
      // A client pushes the tag 1.3.0 onto the image of 1.2.0, and a second image.
      packages.versionList = [...packages.versionList, { ...tag, version: '1.3.0', publishedAt: '2026-11-24T10:00:00.000Z' }];
      packages.packages = [
        ...packages.packages.map((p) => (p.id === app.id ? { ...p, latestVersion: '1.3.0', versionCount: p.versionCount + 1, updatedAt: '2026-11-24T10:00:00.000Z' } : p)),
        { ...app, id: 'pkg_pushed', name: 'team/worker' },
      ];
      vi.advanceTimersByTime(30_000);
      await settle(r.fixture);
      expect(text(r.root.querySelector('quader-repository-items tbody')!)).toContain('team/worker');
      expect(imageRow()).toBe(row);
      expect(opener.getAttribute('aria-expanded')).toBe('true');
      // The image's row is led by its new tag, with the tag it had beside it (Q-UI-1130).
      expect(tags()).toEqual(['1.3.0', '1.1.0']);
      expect([...versionRows()[0]!.querySelectorAll('.other [translate="no"]')].map((t) => text(t))).toEqual(['1.2.0']);
    } finally {
      vi.useRealTimers();
    }
  });
});

describe('The no-access state and the entries into Explain access (R-UI-003, R-UI-028)', () => {
  const GENERIC: RepoDoc = { key: 'files', project: 'web', class: 'local', format: 'generic' };
  const query = (a: Element | null): Record<string, string> => Object.fromEntries(new URL(a!.getAttribute('href')!, 'https://x').searchParams);

  it('R-UI-003 a repository that answers 404 says it does not exist or may not be read, never which; an administrator may explain their own account, a reader is offered nothing', async () => {
    const admin = await renderScreen(RepositoryContent, { inputs: { project: 'web', key: 'secret' } });
    await settle(admin.fixture);
    const state = admin.root.querySelector('[data-testid="no-access"]')!;
    expect(text(state.querySelector('h1')!)).toBe('Not found, or no access');
    expect(text(state)).toContain('This repository does not exist, or you may not read it.');
    expect(text(state)).toContain('Quader answers both the same way');
    expect(admin.root.querySelector('quader-error-notice')).toBeNull();
    expect(query(state.querySelector('[data-testid="no-access-explain"]'))).toEqual({ principal: 'user:alice', repository: 'web/secret', action: 'read' });
    await expectAccessible(admin.root);

    const reader = await renderScreen(RepositoryContent, { inputs: { project: 'web', key: 'secret' }, capabilities: [] });
    await settle(reader.fixture);
    expect(reader.root.querySelector('[data-testid="no-access"]')).not.toBeNull();
    expect(reader.root.querySelector('[data-testid="no-access-explain"]')).toBeNull();
  });

  it('R-UI-003 a 403, whose answer said the repository exists, says No access; a path that answers 404 names the file or folder and its explanation the path', async () => {
    const refused = await renderScreen(RepositoryContent, {
      inputs: { project: 'web', key: 'secret' },
      setup: (get) => {
        (get(RepositoriesApi) as FakeRepositoriesApi).get = async () => {
          throw new ApiError(403, { code: 'forbidden', detail: 'read is required.' }, 'req-7');
        };
      },
    });
    await settle(refused.fixture);
    const state = refused.root.querySelector('[data-testid="no-access"]')!;
    expect(text(state.querySelector('h1')!)).toBe('No access');
    expect(text(state)).toContain('You may not read this repository.');
    expect(text(state)).not.toContain('Quader answers both the same way');
    expect(text(state)).toContain('req-7');

    const path = await open(GENERIC, undefined, undefined, { filePath: 'releases/app.zip' });
    const item = path.root.querySelector('[data-testid="no-access"]')!;
    expect(text(item.querySelector('h2')!)).toBe('Not found, or no access');
    expect(text(item)).toContain('This file or folder does not exist, or you may not read it.');
    expect(query(item.querySelector('[data-testid="no-access-explain"]'))).toEqual({
      principal: 'user:alice',
      repository: 'web/files',
      action: 'read',
      path: 'releases/app.zip',
    });
  });

  it('R-UI-216 R-STOR-016 a path of the address that no repository can hold is said in the page\'s own sentence, without Retry', async () => {
    const r = await renderScreen(RepositoryContent, {
      inputs: { project: 'web', key: 'files', filePath: 'releases/a\\b.zip' },
      setup: (get) => {
        const catalog = get(RepositoriesApi) as FakeRepositoriesApi;
        catalog.repositories = [...catalog.repositories, GENERIC as never];
        catalog.formatsResult = [GENERIC_FORMAT, PACKAGE_FORMAT, OCI_FORMAT];
        (get(FilesApi) as FakeFilesApi).item = async (_repository, path) => {
          throw new ApiError(400, { code: 'invalid_path', detail: 'The path is not valid: it contains a backslash or a control character.' }, 'rid-400', null, {
            call: { method: 'GET', path: `/api/v1/projects/web/repositories/files/items?path=${encodeURIComponent(path)}` },
          });
        };
      },
    });
    await settle(r.fixture);
    const notice = r.root.querySelector('[data-testid="error-notice"]')!;
    expect(text(notice.querySelector('.text')!)).toBe(
      "The address of this page names no file or folder: its path is not one a repository can hold. Open the repository's files and choose one.",
    );
    expect(text(notice)).toContain('it contains a backslash or a control character');
    expect([...notice.querySelectorAll('.actions button')].map((b) => b.textContent!.replace('content_copy', '').trim())).toEqual(['Copy report']);
    expect(r.root.querySelector('[data-testid="no-access"]')).toBeNull();
    await expectAccessible(r.root);
  });

  it('R-UI-028 the Details of a file offer Explain access asked about its repository and path to a reader who may explain, and to no one else', async () => {
    const at = async (capabilities?: readonly string[]) => {
      const r = await renderScreen(RepositoryContent, {
        inputs: { project: 'web', key: 'files', filePath: 'releases/app.zip' },
        capabilities,
        setup: (get) => {
          const catalog = get(RepositoriesApi) as FakeRepositoriesApi;
          catalog.repositories = [...catalog.repositories, GENERIC as never];
          catalog.formatsResult = [GENERIC_FORMAT];
          (get(FilesApi) as FakeFilesApi).tree.set('web/files', [
            { path: 'releases', kind: 'folder' },
            { path: 'releases/app.zip', kind: 'file', size: 2048 },
          ]);
        },
      });
      await settle(r.fixture);
      return r;
    };
    const admin = await at();
    const explain = admin.root.querySelector('quader-disclosure.details [data-testid="file-explain"]');
    expect(query(explain)).toEqual({ repository: 'web/files', path: 'releases/app.zip', action: 'read' });
    const reader = await at(['repositories:read-config']);
    expect(reader.root.querySelector('quader-repository-file')).not.toBeNull();
    expect(reader.root.querySelector('[data-testid="file-explain"]')).toBeNull();
  });
});
