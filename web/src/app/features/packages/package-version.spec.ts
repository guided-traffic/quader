import { TestBed } from '@angular/core/testing';
import { Router } from '@angular/router';
import { PackageVersion, PackageVersionScripts, PackagesApi } from '../../api/packages-api';
import { PropertiesApi } from '../../api/properties-api';
import { FakePropertiesApi } from '../../api/testing/fakes-properties';
import { DEB_PACKAGE, FakeClientSetupReads, FakePackagesApi, OCI_PACKAGE, ansibleFixture, datasetFixture, debFixture, modelFixture, ociFixture, ollamaFixture, pypiFixture, terraformModuleFixture, terraformProviderDocsFixture, terraformProviderFixture } from '../../api/testing/fakes-packages';
import { clamavFixture } from '../../api/testing/fakes-clamav';
import { CLAMAV_ENDPOINT, FakeUpstreamApi } from '../../api/testing/fakes-upstream';
import { UpstreamApi } from '../../api/upstream-api';
import { FakeVulnerabilitiesApi, sampleGrade } from '../../api/testing/fakes-vulnerabilities';
import { malwareStatus } from '../../api/testing/fakes-malware';
import { vi } from 'vitest';
import { VulnerabilitiesApi } from '../../api/vulnerabilities-api';
import { ApiError } from '../../api/problem';
import { allowSanitizerWarnings } from '../../testing/angular-warnings';
import { spokenText } from '../../testing/axe';
import { expectAccessible, inProject, renderScreen, settle, steppedClock, text } from '../../testing/screen';
import { SEARCH_DEBOUNCE_MS } from '../../shared/ui/list-head';
import { PackageMemory } from './package-memory';
import { Breadcrumbs } from '../../core/breadcrumbs';
import { formatTime } from '../../shared/time-format';
import { PackageVersionPage } from './package-version';
import { relationsOf } from '../../views/packages/used-by';
import { ClientSetupReads } from '../../api/package-reads';
import { RepositoriesApi } from '../../api/repositories-api';
import { LIVE_FAST_MS, LIVE_IDLE_MS } from '../../core/live-refresh';
import { SessionApi } from '../../api/session-api';
import { FakeSessionApi } from '../../api/testing/fakes';
import { FakeRepositoriesApi, GENERIC_FORMAT, GO_FORMAT, HELM_FORMAT, OCI_FORMAT, PACKAGE_FORMAT } from '../../api/testing/fakes-catalog';

type Opened = Awaited<ReturnType<typeof open>>;

async function open(
  inputs: Record<string, unknown> = {},
  setup?: (fake: FakePackagesApi, vulns: FakeVulnerabilitiesApi) => void,
  name = '@team-a/ui',
) {
  const r = await renderScreen(
    PackageVersionPage,
    inProject({
      inputs: { format: 'npm', name, version: '1.4.0', ...inputs },
      setup: (get) => setup?.(get(PackagesApi) as FakePackagesApi, get(VulnerabilitiesApi) as FakeVulnerabilitiesApi),
    }),
  );
  return { ...r, fake: r.get(PackagesApi) as FakePackagesApi };
}

async function set(r: Opened, inputs: Record<string, unknown>) {
  for (const [k, v] of Object.entries(inputs)) r.fixture.componentRef.setInput(k, v);
  await settle(r.fixture);
}

const tabLabels = (r: Opened) => [...r.root.querySelectorAll('[role="tab"]')].map((t) => text(t));
/** The button of the head that opens the clients' commands (Q-UI-1241); null where the head offers none. */
const commandButton = (r: Opened) => r.root.querySelector<HTMLButtonElement>('quader-page-header quader-client-command-menu button');
/** The panel the button opened, hung in the overlay. */
const commandPanel = (r: Opened) => {
  const id = commandButton(r)?.getAttribute('aria-controls');
  return id ? document.getElementById(id) : null;
};
/** Opens the head's panel and reads the command of the chosen client; undefined where the head has no button. */
async function command(r: Opened): Promise<string | undefined> {
  const button = commandButton(r);
  if (!button) return undefined;
  if (button.getAttribute('aria-expanded') !== 'true') {
    button.click();
    await settle(r.fixture);
  }
  const shown = commandPanel(r)!.querySelector('[role="tabpanel"]:not([inert]) quader-client-command, .command-body quader-client-command')!;
  return shown.querySelector<HTMLInputElement>('quader-address-field input')?.value ?? shown.querySelector('pre')?.textContent ?? undefined;
}
async function closeCommand(r: Opened): Promise<void> {
  const button = commandButton(r);
  if (button?.getAttribute('aria-expanded') === 'true') {
    button.click();
    await settle(r.fixture);
  }
}
const pairs = (r: Opened) =>
  [...r.root.querySelectorAll('.version-tabs dl.facts')].flatMap((dl) =>
    [...dl.querySelectorAll('dt')].map((dt) => `${text(dt)} ${text(dt.nextElementSibling!)}`),
  );

describe('The page of a version (R-UI-111)', () => {
  it('R-UI-111 names the package and the version, its tags, and its facts on one line: published, size, last fetched, downloads, licence', async () => {
    const r = await open();
    expect(text(r.root.querySelector('h1')!)).toBe('@team-a/ui 1.4.0');
    expect([...r.root.querySelectorAll('.pkg-meta .badge')].map((b) => text(b))).toEqual(['latest']);
    const facts = r.root.querySelector('.facts-line')!;
    expect(text(facts)).toContain('47.1 KiB');
    expect(text(facts)).toContain('410 downloads');
    expect(text(facts)).toContain('MIT');
    expect([...facts.querySelectorAll('time')].map((t) => t.getAttribute('datetime'))).toEqual([
      '2026-10-20T09:12:44.512Z',
      '2026-11-17T16:40:02.118Z',
    ]);
    await expectAccessible(r.root);
  });

  it('R-API-065 R-API-079 a version no client downloaded says so', async () => {
    const r = await open({ version: '1.3.0' });
    expect(text(r.root.querySelector('.facts-line')!)).toContain('Last download never');
  });

  it('R-UI-111 a pre-release carries its mark; a version nobody may read is the not-found error', async () => {
    const r = await open({ version: '1.5.0-beta.1' });
    expect([...r.root.querySelectorAll('.pkg-meta .badge')].map((b) => text(b))).toEqual(['next', 'Pre-release']);
    const gone = await open({ version: '9.9.9' });
    expect(text(gone.root)).toContain('does not exist');
  });

  it('R-UI-009 R-UI-111 the command of this version is behind the head\'s Install, a tab per client with Set up client at the row\'s end, and no box stands before the tabs', async () => {
    const r = await open();
    // Q-UI-1241: the box is gone; the verb's button stands in the page's head.
    expect(r.root.querySelector('quader-install-panel, #install-heading')).toBeNull();
    expect(spokenText(commandButton(r)!)).toBe('1.4.0: Install');
    expect(await command(r)).toBe('npm install @team-a/ui@1.4.0');
    const panel = commandPanel(r)!;
    expect([...panel.querySelectorAll('[role="tab"]')].map((t) => text(t))).toEqual(['npm', 'pnpm', 'Yarn Berry', 'Yarn Classic']);
    // The repository the panel starts at is a virtual one that holds the version; the setup is its, with the chosen client.
    const setup = panel.querySelector<HTMLAnchorElement>('a.setup-link')!;
    expect(setup.getAttribute('href')).toBe('/projects/web/repositories/npm-all/setup?client=npm');
    // Q-UI-455: the field is as wide as its command, which the style reads from this custom property.
    expect(panel.querySelector<HTMLElement>('quader-address-field.command-field')?.style.getPropertyValue('--command-chars')).toBe(
      String('npm install @team-a/ui@1.4.0'.length),
    );
    await closeCommand(r);
    await set(r, { version: '1.3.0' });
    expect(await command(r)).toBe('npm install @team-a/ui@1.3.0');
    await closeCommand(r);
  });

  it('R-UI-009 R-UI-111 a version in more than one repository offers them in the panel, the virtual one first, and the command and the setup follow the one picked', async () => {
    const r = await open();
    await command(r);
    const panel = commandPanel(r)!;
    const select = panel.querySelector<HTMLSelectElement>('.command-repository select')!;
    expect([...select.options].map((o) => o.value)).toEqual(['web/npm-all', 'web/npm-local']);
    select.value = 'web/npm-local';
    select.dispatchEvent(new Event('change', { bubbles: true }));
    await settle(r.fixture);
    expect(panel.querySelector('a.setup-link')!.getAttribute('href')).toBe('/projects/web/repositories/npm-local/setup?client=npm');
    await closeCommand(r);
  });

  it('R-UI-111 R-UI-008 without a grade the tabs are README, Files and Details, the README first', async () => {
    const r = await open();
    expect(tabLabels(r)).toEqual(['README', 'Files', 'Details']);
    expect(r.root.querySelector('quader-package-readme .readme h1')?.textContent).toBe('@team-a/ui');
    expect(r.fake.readmeCalls).toEqual(['pkg_01JBQ6V7S3K9@1.4.0']);
  });

  it('R-UI-111 R-UI-218 a graded npm version opens on its README with Vulnerabilities beside it; one that is not scanned keeps the tab after Details', async () => {
    const report = (grade: ReturnType<typeof sampleGrade>) => ({
      packageId: 'pkg_01JBQ6V7S3K9',
      version: '1.4.0',
      repositories: [{ repository: 'web/npm-local', evaluation: grade.evaluation, blocked: false, blockReason: null, findings: [], grade }],
    });
    const graded = await open({}, (_, v) => v.versionReports.set('pkg_01JBQ6V7S3K9/1.4.0', report(sampleGrade('B', { medium: 2 }, { fixable: 1 }))));
    // npm leads with its documentation (R-UI-218): the README comes first and is the tab the page opens on, the grade after it.
    expect(tabLabels(graded)).toEqual(['README', 'Vulnerabilities', 'Files', 'Details']);
    expect(text(graded.root.querySelector('[role="tab"][aria-selected="true"]')!)).toBe('README');
    expect(text(graded.root.querySelector('.facts-grade .grade-text')!)).toBe('Grade B · 2 vulnerabilities · 1 fixable');
    const unscanned = await open({}, (_, v) => v.versionReports.set('pkg_01JBQ6V7S3K9/1.4.0', report(sampleGrade('N/A'))));
    expect(tabLabels(unscanned)).toEqual(['README', 'Files', 'Details', 'Vulnerabilities']);
  });

  it('R-UI-216 a scanning report that failed in a way that may pass is shown as such, a refusal leaves the page without it', async () => {
    const failing = (status: number) => (_: FakePackagesApi, v: FakeVulnerabilitiesApi) => {
      v.versionReport = async () => {
        throw new ApiError(status, null, null, null, { call: { method: 'GET', path: '/api/v1/vulnerabilities/versions' } });
      };
    };
    const gateway = await open({}, failing(502));
    expect(gateway.root.querySelector('[data-testid="error-notice"]')).not.toBeNull();
    const refused = await open({}, failing(403));
    expect(refused.root.querySelector('[data-testid="error-notice"]')).toBeNull();
    expect(tabLabels(refused)).toEqual(['README', 'Files', 'Details']);
  });

  it('R-UI-218 an npm version without a README keeps the tab, which says so, asks for none and opens on its first tab with content', async () => {
    const r = await open({ version: '1.5.0-beta.1' });
    expect(tabLabels(r)).toEqual(['README', 'Files', 'Details']);
    expect(text(r.root.querySelector('[role="tab"][aria-selected="true"]')!)).toBe('Files');
    expect(r.fake.readmeCalls).toEqual([]);
    await set(r, { tab: 'readme' });
    expect(text(r.root.querySelector('[data-testid="no-readme"]')!)).toBe('This version has no README to show.');
  });

  it('R-UI-218 a version whose README the server answers none for keeps the tab, which says so, and opens on its first tab with content', async () => {
    // The version names a README (hasReadme) the server does not answer, a file the package does not hold or one beyond its limits
    // (Q-UI-2156): the page opens on Files, as for a version that names none, after the one question for the README.
    const r = await open({}, (fake) => {
      fake.versionList.find((v) => v.packageId === 'pkg_01JBQ6V7S3K9' && v.version === '1.4.0')!.readme = null;
    });
    expect(tabLabels(r)).toEqual(['README', 'Files', 'Details']);
    expect(text(r.root.querySelector('[role="tab"][aria-selected="true"]')!)).toBe('Files');
    expect(r.fake.readmeCalls).toEqual(['pkg_01JBQ6V7S3K9@1.4.0']);
    await set(r, { tab: 'readme' });
    expect(text(r.root.querySelector('[data-testid="no-readme"]')!)).toBe('This version has no README to show.');
  });

  it('R-UI-218 on the package\'s own address (no version) the page shows its newest version, and the head switches between the versions', async () => {
    const r = await open({ version: undefined });
    expect(text(r.root.querySelector('h1')!)).toBe('@team-a/ui 1.4.0');
    const trigger = r.root.querySelector<HTMLButtonElement>('quader-version-switch button')!;
    expect(trigger.getAttribute('aria-label')).toBe('Version 1.4.0, switch the version');
    trigger.click();
    await settle(r.fixture);
    const items = [...document.querySelectorAll<HTMLAnchorElement>('.version-menu a.menu-item')];
    // The newest by the format's order, the one shown current and the newest marked Latest; then the link to the whole table.
    const row = (a: Element) => [a.querySelector('.item-version'), a.querySelector('.badge')].map((e) => (e ? text(e) : '')).join(' ').trim();
    expect(items.map((a) => (a.querySelector('.item-version') ? row(a) : text(a)))).toEqual(['1.5.0-beta.1 Pre-release', '1.4.0 Latest', '1.3.0', 'All 3 versions']);
    expect(items[1]!.getAttribute('aria-current')).toBe('page');
    expect(items[2]!.getAttribute('href')).toBe('/projects/web/packages/npm/@team-a/ui@1.3.0');
    expect(items[3]!.getAttribute('href')).toBe('/projects/web/packages/npm/@team-a/ui/-/versions');
    await expectAccessible(r.root);
  });

  it('R-UI-218 the switch keeps the tab of the address for the version switched to', async () => {
    const r = await open({ tab: 'details' });
    r.root.querySelector<HTMLButtonElement>('quader-version-switch button')!.click();
    await settle(r.fixture);
    const older = [...document.querySelectorAll<HTMLAnchorElement>('.version-menu a.menu-item')].find((a) => a.querySelector('.item-version')?.textContent === '1.3.0')!;
    expect(older.getAttribute('href')).toBe('/projects/web/packages/npm/@team-a/ui@1.3.0?tab=details');
  });

  it('R-UI-111 R-UI-221 the Details tab lists the keywords, the dependency kinds, the Package details, the authors and the repositories', async () => {
    const r = await open({ tab: 'details' });
    // The keywords are chips to the packages of the format that share one (Q-UI-1312).
    const chips = [...r.root.querySelectorAll<HTMLAnchorElement>('quader-package-tags a')];
    expect(chips.map((a) => text(a))).toEqual(['ui', 'web-components']);
    expect(chips[0]?.getAttribute('href')).toBe('/projects/web/packages?format=npm&keyword=ui');
    // The dependencies: a group per field of the manifest, an optional peer marked (Q-UI-1311).
    expect([...r.root.querySelectorAll('quader-dependency-list h3')].map((h) => text(h))).toEqual([
      'dependencies',
      'peerDependencies',
      'devDependencies',
    ]);
    expect([...r.root.querySelectorAll('quader-dependency-list li')].map((li) => text(li))).toEqual([
      'lit ^3.1.0',
      'react >=18 optional',
      'vitest ^3.0.0',
    ]);
    expect(pairs(r)).toEqual([
      'Required runtimes node >=22',
      'Unpacked size 200.0 KiB',
      'Files 12',
      'Install script Runs a script of the package when it is installed',
      'Publisher ada',
    ]);
    const t = text(r.root.querySelector('.version-tabs')!);
    expect(t).toContain('Team A <team-a@example.com>');
    // The links are one row under the facts, on every tab (Q-UI-1313); the install script is said there too (Q-UI-1315).
    const home = [...r.root.querySelectorAll<HTMLAnchorElement>('quader-version-links a')].find((a) => a.href === 'https://example.com/team-a/ui')!;
    expect(text(home)).toContain('Homepage');
    expect(home.getAttribute('rel')).toBe('nofollow noopener noreferrer');
    expect(text(r.root.querySelector('[data-testid="runs-install-script"]')!)).toContain('Runs a script of the package when it is installed');
    const repos = [...r.root.querySelectorAll('.version-tabs quader-data-table tbody tr')];
    expect(repos.map((tr) => text(tr))).toEqual([expect.stringContaining('web/npm-localLocal'), expect.stringContaining('web/npm-allVirtual')]);
    expect(repos[0]?.querySelector('a')?.getAttribute('href')).toBe('/projects/web/repositories/npm-local');
    await expectAccessible(r.root);
  });

  it('R-API-086 Used by lists the dependents beside the dependencies, each with its kind, its range and a mark only where it does not hold the version, and says how many more there are', async () => {
    const r = await open({ tab: 'details' }, (fake) => {
      fake.dependentsFixtures.set('pkg_01JBQ6V7S3K9', {
        items: [
          {
            packageId: 'pkg_app',
            format: 'npm',
            name: '@team-a/app',
            key: '@team-a/app',
            version: '2.1.0',
            relations: [
              { kind: 'dependencies', range: '^1.4.0', via: '@team-a/ui', holds: 'yes' },
              { kind: 'peerDependencies', range: '>=1', via: '@team-a/ui', holds: 'yes' },
            ],
          },
          {
            packageId: 'pkg_kit',
            format: 'npm',
            name: 'kit',
            key: 'kit',
            version: '0.3.0',
            relations: [{ kind: 'devDependencies', range: '*', via: '@team-a/ui', holds: 'yes' }],
          },
          { packageId: 'pkg_old', format: 'npm', name: 'old-app', key: 'old-app', version: '4.0.0', relations: [{ kind: 'dependencies', range: '^2.0.0', via: '@team-a/ui', holds: 'no' }] },
          { packageId: 'pkg_tag', format: 'npm', name: 'tagged', key: 'tagged', version: '1.0.0', relations: [{ kind: 'dependencies', range: 'latest', via: '@team-a/ui', holds: 'unknown' }] },
        ],
        total: 54,
        whole: false,
      });
    });
    // A heading with a help sign is read by its words, the sign's icon apart (Q-UI-1709).
    const headings = [...r.root.querySelectorAll('.version-tabs h2')].map((h) => text(h.querySelector('.help-anchor') ?? h));
    expect(r.root.querySelector('quader-used-by')?.previousElementSibling?.querySelector('quader-help button')?.getAttribute('aria-label')).toBe('About Used by');
    expect(headings.indexOf('Used by')).toBe(headings.indexOf('Dependencies') + 1);
    const rows = [...r.root.querySelectorAll('quader-used-by li')];
    expect(rows.map((li) => text(li))).toEqual([
      '@team-a/app 2.1.0 dependencies ^1.4.0 peerDependencies >=1',
      'kit 0.3.0 devDependencies *',
      'old-app 4.0.0 dependencies ^2.0.0 other version',
      'tagged 1.0.0 dependencies latest range not read',
    ]);
    // Only the exceptions carry a mark (Q-UI-1709), each its sentence with both values on hover and focus.
    expect(r.root.querySelectorAll('[data-testid="used-by-other"]').length).toBe(1);
    expect(r.root.querySelectorAll('[data-testid="used-by-unread"]').length).toBe(1);
    expect(rows[2]?.querySelector('[data-testid="used-by-other"]')?.getAttribute('tabindex')).toBe('0');
    expect(rows[0]?.querySelector('a')?.getAttribute('href')).toBe('/projects/web/packages/npm/@team-a/app@2.1.0');
    const more = r.root.querySelector('[data-testid="used-by-more"]')!;
    expect(text(more)).toBe('and 50 more. Packages of this project that use it');
    expect(more.querySelector('a')?.getAttribute('href')).toBe('/projects/web/packages?format=npm&dependsOn=@team-a%2Fui');
    expect(r.fake.dependentsCalls).toEqual(['pkg_01JBQ6V7S3K9@1.4.0@']);
    await expectAccessible(r.root);
  });

  it('R-API-086 Used by reads again for the version the head switches to, whose marks are its own', async () => {
    const r = await open({ tab: 'details' });
    await set(r, { version: '1.3.0' });
    expect(r.fake.dependentsCalls).toEqual(['pkg_01JBQ6V7S3K9@1.4.0@', 'pkg_01JBQ6V7S3K9@1.3.0@']);
  });

  it('R-API-086 the mark of a range says both values, and names the client of a range it cannot read', async () => {

    const dependent = (format: string, via: string, range: string, holds: 'yes' | 'no' | 'unknown') => ({
      packageId: 'pkg_x', format, name: 'x', key: 'x', version: '1.0.0', relations: [{ kind: '', range, via, holds }],
    });
    const line = (format: string, via: string, range: string, holds: 'yes' | 'no' | 'unknown') =>
      relationsOf(dependent(format, via, range, holds), 'lib', '1.4.0')[0]!;
    expect(line('npm', 'lib', '^1.0.0', 'yes')).toEqual({ parts: [{ text: '^1.0.0', cls: 'secondary-inline' }], mark: null, tip: '' });
    expect(line('npm', 'lib', '^2.0.0', 'no').tip).toBe('^2.0.0 does not include 1.4.0.');
    expect(line('deb', 'mail-transport-agent', '>= 3', 'no').tip).toBe('This version does not provide mail-transport-agent at a version that meets >= 3.');
    expect(line('deb', 'smtp-server', '', 'no').tip).toBe('This version does not provide smtp-server.');
    const unread = line('ansible', 'lib', '>= 1.0', 'unknown');
    expect([unread.mark, unread.tip]).toEqual(['unread', '>= 1.0 is no version range for ansible-galaxy, so whether it takes 1.4.0 is not known.']);
  });

  it('R-API-086 Used by claims no more than the reader may know when nothing depends on the package', async () => {
    const r = await open({ tab: 'details' }, (fake) => fake.dependentsFixtures.set('pkg_01JBQ6V7S3K9', { items: [], total: 0, whole: false }));
    expect(text(r.root.querySelector('[data-testid="used-by-none"]')!)).toBe('No package you may read depends on it.');
    const all = await open({ tab: 'details' });
    expect(text(all.root.querySelector('[data-testid="used-by-none"]')!)).toBe('No package the installation holds depends on it.');
  });

  it('R-UI-007 a homepage of javascript:alert(1) is shown as text and no element carries it as a link', async () => {
    const r = await open({ tab: 'details' }, (fake) => {
      for (const v of fake.versionList) {
        v.metadata = { ...v.metadata, homepage: 'javascript:alert(1)', bugsUrl: 'data:text/html,x', repositoryUrl: 'git+ssh://example.com/x.git' };
      }
    });
    expect(text(r.root)).toContain('javascript:alert(1)');
    expect(text(r.root)).toContain('git+ssh://example.com/x.git');
    for (const a of r.root.querySelectorAll('a')) {
      expect(a.getAttribute('href') ?? '').not.toMatch(/javascript:|data:|git\+ssh:/i);
    }
  });

  it('R-UI-007 R-API-029 R-UI-111 R-UI-283 the Files tab opens the SHA-256 and the SHA-1 from the checksums button, and the path is the download of the contentUrl', async () => {
    const r = await open({ tab: 'files' });
    // A hash is a detail (R-UI-283, Q-UI-1959): no hash in the row; the checksums button opens it whole with its copy action.
    expect(text(r.root.querySelector('.version-files')!)).not.toMatch(/[0-9a-f]{12}/);
    const checksums = r.root.querySelector<HTMLButtonElement>('.version-files quader-hash-details button')!;
    expect(checksums.getAttribute('aria-label')).toBe('Checksums of @team-a/ui/-/ui-1.4.0.tgz');
    checksums.focus();
    await settle(r.fixture);
    const card = document.querySelector('quader-detail-popover-panel')!;
    expect(text(card)).toContain('SHA-256' + '0'.repeat(56) + '5be0c1d2');
    expect(text(card)).toContain('SHA-1' + '2d1c0eb5' + '0'.repeat(32));
    expect([...card.querySelectorAll('quader-copy-button button')].map((b) => b.getAttribute('aria-label'))).toEqual(['Copy SHA-256', 'Copy SHA-1']);
    checksums.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
    await settle(r.fixture);
    expect(document.querySelector('quader-detail-popover-panel')).toBeNull();
    const download = r.root.querySelector('.version-files th[scope="row"] a.file-path')!;
    expect(text(download)).toBe('@team-a/ui/-/ui-1.4.0.tgz');
    expect(download.getAttribute('href')).toBe('/api/v1/projects/web/repositories/npm-local/content/@team-a/ui/-/ui-1.4.0.tgz');
    expect(download.hasAttribute('download')).toBe(true);
    expect(download.getAttribute('title')).toBe('Download');
    // No column of its own for the download: the path is it (Q-UI-1051).
    expect([...r.root.querySelectorAll('.version-files thead th')].map((th) => text(th).replace(/info$/, ''))).toEqual(['File']);
    await expectAccessible(r.root);
  });

  it('R-UI-283 a file its upstream names by a content address is a row named by what it is built for, after the files with a name of their own and in the order of its words; its real name is a detail and the address the link fetches', async () => {
    const r = await open({ tab: 'files' }, (fake) => {
      fake.versionList = fake.versionList.map((v) => {
        const one = v.files[0]!;
        const gem = (last: string, label?: string) => ({ ...one, path: `gems/acme-1.0${last}.gem`, contentUrl: `/c/gems/acme-1.0${last}.gem`, ...(label ? { label } : {}) });
        const files = [gem('-0e1218ad', 'x86_64-linux-gnu, Ruby 4.0'), gem(''), gem('-59173282', 'x86_64-linux-gnu, Ruby 3.10'), gem('-a6fa4896', 'x86_64-linux-gnu, Ruby 3.4'), gem('-java')];
        return v.version === '1.4.0' ? { ...v, files } : v;
      });
    });
    const links = [...r.root.querySelectorAll('.version-files th[scope="row"] a.file-path')];
    expect(links.map((a) => text(a))).toEqual([
      'gems/acme-1.0.gem', 'gems/acme-1.0-java.gem', 'x86_64-linux-gnu, Ruby 3.4', 'x86_64-linux-gnu, Ruby 3.10', 'x86_64-linux-gnu, Ruby 4.0',
    ]);
    expect(links[2]!.getAttribute('href')).toBe('/c/gems/acme-1.0-a6fa4896.gem');
    const details = r.root.querySelectorAll<HTMLButtonElement>('.version-files quader-hash-details button')[2]!;
    expect(details.getAttribute('aria-label')).toBe('File name and checksums of x86_64-linux-gnu, Ruby 3.4');
    details.focus();
    await settle(r.fixture);
    const card = document.querySelector('quader-detail-popover-panel')!;
    expect(text(card)).toContain('File nameacme-1.0-a6fa4896.gem');
    expect(card.querySelector('quader-copy-button button')!.getAttribute('aria-label')).toBe('Copy file name');
  });

  it('R-GEMS-024 the file of a platform yanked alone is marked Yanked under its name and keeps its download; a version yanked whole marks none', async () => {
    const opened = (alone: boolean) =>
      open({ tab: 'files', format: 'rubygems' }, (fake) => {
        for (const p of fake.packages) if (p.name === '@team-a/ui') p.format = 'rubygems';
        fake.versionList = fake.versionList.map((v) => {
          const one = v.files[0]!;
          const files = ['', '-arm64-darwin', '-java'].map((last, i) => ({ ...one, path: `gems/acme-1.0${last}.gem`, contentUrl: `/c/gems/acme-1.0${last}.gem`, sha256: String(i).repeat(64) }));
          const platforms = ['ruby', 'arm64-darwin', 'java'].map((platform, i) => ({ platform, sha256: String(i).repeat(64), ...(alone && i === 1 ? { yanked: true } : {}) }));
          const yanked = alone ? {} : { yanked: { reason: '' } };
          return v.version === '1.4.0' ? { ...v, format: 'rubygems', files, metadata: { kind: 'rubygems-gem', platforms }, ...yanked } : v;
        });
      });
    const r = await opened(true);
    const cells = [...r.root.querySelectorAll('.version-files tbody th[scope="row"]')];
    const said = 'Yanked: new installations do not pick this file; it can still be downloaded.';
    expect(cells.map((c) => c.querySelector('[data-testid="yanked-mark"]')?.getAttribute('title') ?? null)).toEqual([null, said, null]);
    const mark = cells[1]!.querySelector('[data-testid="yanked-mark"]')!;
    expect([mark.getAttribute('role'), mark.getAttribute('aria-label')]).toEqual(['img', said]);
    expect(text(mark)).toContain('Yanked');
    expect(cells[1]!.querySelector('a[download]')!.getAttribute('href')).toBe('/c/gems/acme-1.0-arm64-darwin.gem');
    await expectAccessible(r.root);
    expect((await opened(false)).root.querySelector('.version-files [data-testid="yanked-mark"]')).toBeNull();
  });

  it('R-UI-193 a version a system repository alone holds offers no Download and no command, and says why', async () => {
    const r = await open({ tab: 'files' }, (fake) => {
      fake.versionList = fake.versionList.map((v) =>
        v.version !== '1.4.0'
          ? v
          : {
              ...v,
              repositories: [{ key: 'upstream/scanner-trivy', class: 'remote', publishedAt: v.publishedAt, arrivedBy: 'fetch', available: true, badge: false }],
              files: v.files.map((f) => ({ ...f, contentUrl: f.contentUrl.replace('/projects/web/repositories/npm-local/', '/projects/upstream/repositories/scanner-trivy/') })),
            },
      );
    });
    expect(r.root.querySelector('.version-files a[download]')).toBeNull();
    expect([...r.root.querySelectorAll('.version-tabs thead th')].map((th) => text(th))).not.toContain('Download');
    expect(text(r.root.querySelector('[data-testid="install-system"]')!)).toBe("Only Quader's image scanning reads this version; clients cannot install it.");
    expect(await command(r)).toBeUndefined();
    await expectAccessible(r.root);
  });

  it('R-UI-111 a version its disabled repository alone serves offers no Download and no command, and says why in one sentence', async () => {
    // web/npm-local is disabled, and web/npm-all reaches the version only through it: neither serves it (R-REPO-019).
    const r = await open({ tab: 'files' }, (fake) => {
      fake.versionList = fake.versionList.map((v) =>
        v.version !== '1.4.0' ? v : { ...v, repositories: v.repositories.map((repo) => ({ ...repo, available: false })) },
      );
    });
    expect(r.root.querySelector('.version-files a[download]')).toBeNull();
    expect([...r.root.querySelectorAll('.version-tabs thead th')].map((th) => text(th))).not.toContain('Download');
    expect(text(r.root.querySelector('[data-testid="install-disabled"]')!)).toBe(
      'The repository web/npm-local is disabled: nobody can install this version until it is enabled again.',
    );
    expect(await command(r)).toBeUndefined();
    expect(r.root.querySelector('[data-testid="install-system"]')).toBeNull();
    await expectAccessible(r.root);
  });

  it('R-UI-111 a disabled repository beside one that serves the version is left out of the picker, and its file offers no Download', async () => {
    const r = await open({ tab: 'files' }, (fake) => {
      fake.versionList = fake.versionList.map((v) =>
        v.version !== '1.4.0'
          ? v
          : {
              ...v,
              repositories: [
                { key: 'web/npm-local', class: 'local', publishedAt: v.publishedAt, arrivedBy: 'upload', available: false, badge: false },
                { key: 'web/npm-remote', class: 'remote', publishedAt: v.publishedAt, arrivedBy: 'fetch', available: true, badge: false },
              ],
            },
      );
    });
    // One repository serves the version: its command, no picker of repositories, no sentence.
    expect(await command(r)).toBe('npm install @team-a/ui@1.4.0');
    expect(commandPanel(r)!.querySelector('.command-repository')).toBeNull();
    await closeCommand(r);
    expect(r.root.querySelector('[data-testid="install-disabled"]')).toBeNull();
    // The file is web/npm-local's copy: its path is no download.
    expect(r.root.querySelector('.version-files a[download]')).toBeNull();
  });

  it("R-STOR-041 a version held in several repositories shows each repository's cleanup mark beside it, the head the described row's alone", async () => {
    const mark = { scheduled: true, markId: 'm9', rule: 'stale-cache', scope: 'repository', repository: 'web/npm-remote', markedAt: '2026-12-01T02:30:00Z', executeAt: '2027-12-15T02:30:00Z' } as const;
    const holders = (repositories: object[], cleanup?: typeof mark) => (fake: FakePackagesApi) => {
      fake.versionList = fake.versionList.map((v) => (v.version !== '1.4.0' ? v : { ...v, repositories: repositories as never, ...(cleanup ? { cleanup } : {}) }));
    };
    const repositoriesTable = (r: Opened) =>
      [...r.root.querySelectorAll('.version-tabs table')].find((t) => text(t.querySelector('caption')!) === 'Repositories that hold this version')!;
    // The page describes the local row, which no rule marked; the remote's row is marked: its badge stands beside it, none in the head.
    const r = await open(
      { tab: 'details' },
      holders([
        { key: 'web/npm-local', class: 'local', publishedAt: '2026-11-01T00:00:00.000Z', arrivedBy: 'upload', available: true, badge: false },
        { key: 'web/npm-remote', class: 'remote', publishedAt: '2026-11-02T00:00:00.000Z', arrivedBy: 'fetch', available: true, badge: false, cleanup: mark },
      ]),
    );
    expect(r.root.querySelector('quader-page-header [data-testid="cleanup-badge"]')).toBeNull();
    const rows = [...repositoriesTable(r).querySelectorAll('tbody tr')];
    expect(rows.map((row) => !!row.querySelector('th [data-testid="cleanup-badge"]'))).toEqual([false, true]);
    expect(text(rows[1]!.querySelector('th a')!)).toBe('web/npm-remote');
    await expectAccessible(r.root);
    // One repository holds the row, a virtual one shows it: the head's badge says it all, the table repeats it on no row.
    const one = await open(
      { tab: 'details' },
      holders(
        [
          { key: 'web/npm-local', class: 'local', publishedAt: '2026-11-01T00:00:00.000Z', arrivedBy: 'upload', available: true, badge: false, cleanup: mark },
          { key: 'web/npm', class: 'virtual', publishedAt: '2026-11-01T00:00:00.000Z', arrivedBy: 'upload', available: true, badge: false },
        ],
        mark,
      ),
    );
    expect(one.root.querySelector('quader-page-header [data-testid="cleanup-badge"]')).not.toBeNull();
    expect(repositoriesTable(one).querySelector('[data-testid="cleanup-badge"]')).toBeNull();
  });

  it('R-UI-111 the open tab is a query parameter: selecting a tab navigates with ?tab=', async () => {
    const r = await open();
    const navigate = vi.spyOn(TestBed.inject(Router), 'navigate').mockResolvedValue(true);
    [...r.root.querySelectorAll<HTMLElement>('[role="tab"]')].find((t) => text(t) === 'Files')!.click();
    await settle(r.fixture);
    expect(navigate).toHaveBeenCalledWith([], { queryParams: { tab: 'files' }, queryParamsHandling: 'merge' });
  });

  it('R-UI-007 opening a version records its package in "recently viewed"', async () => {
    const r = await open();
    expect(r.get(PackageMemory).recent()[0]).toEqual({ format: 'npm', name: '@team-a/ui' });
  });

  it('R-API-085 a deprecated version is flagged with its message, as text', async () => {
    const r = await open({}, (fake) => {
      for (const v of fake.versionList) v.deprecation = { scope: 'version', message: 'Use <b>@team-a/ui2</b>' };
    });
    const banner = r.root.querySelector('[data-testid="deprecation-banner"]')!;
    expect(text(banner)).toContain('Deprecated. Use <b>@team-a/ui2</b>');
    expect(banner.querySelector('b')).toBeNull();
    await expectAccessible(r.root);
  });

  describe('Deprecating (R-API-085)', () => {
    const acts = (r: Opened) => r.root.querySelector<HTMLButtonElement>('[data-testid="version-acts"]');
    const menuItems = () => [...document.querySelectorAll<HTMLButtonElement>('.cdk-overlay-container .menu-item')];
    const dialog = () => document.querySelector<HTMLElement>('.quader-dialog');
    async function choose(r: Opened, label: string): Promise<void> {
      acts(r)!.click();
      await settle(r.fixture);
      menuItems().find((b) => text(b) === label)!.click();
      await settle(r.fixture);
    }

    it('R-API-085 a reader who may deploy deprecates the version from the menu with a message; the banner shows it without a reload', async () => {
      const r = await open();
      await choose(r, 'Deprecate version');
      const d = dialog()!;
      expect(text(d.querySelector('h2')!)).toBe('Deprecate @team-a/ui 1.4.0');
      expect(text(d)).toContain('npm install prints the message as a warning');
      const confirm = [...d.querySelectorAll<HTMLButtonElement>('.dialog-actions button')].find((b) => text(b) === 'Deprecate')!;
      expect(confirm.disabled).toBe(true); // npm needs a message
      const area = d.querySelector<HTMLTextAreaElement>('textarea')!;
      area.value = 'Use 1.5.0';
      area.dispatchEvent(new Event('input'));
      await settle(r.fixture);
      confirm.click();
      await settle(r.fixture);
      expect(r.fake.deprecationCalls).toEqual(['set web/npm-local @team-a/ui@1.4.0']);
      expect(dialog()).toBeNull();
      expect(text(r.root.querySelector('[data-testid="deprecation-banner"]')!)).toContain('Deprecated. Use 1.5.0');
    });

    it('R-API-085 a refusal of the server is shown in the dialog, whole, and the dialog stays open', async () => {
      const r = await open({}, (fake) => {
        fake.deprecationFailure = new ApiError(422, { code: 'validation_failed', detail: 'npm carries a deprecation message only.' }, 'req-1');
      });
      await choose(r, 'Deprecate version');
      const area = dialog()!.querySelector<HTMLTextAreaElement>('textarea')!;
      area.value = 'x';
      area.dispatchEvent(new Event('input'));
      await settle(r.fixture);
      [...dialog()!.querySelectorAll<HTMLButtonElement>('.dialog-actions button')].find((b) => text(b) === 'Deprecate')!.click();
      await settle(r.fixture);
      expect(text(dialog()!)).toContain('npm carries a deprecation message only.');
      expect(r.root.querySelector('[data-testid="deprecation-banner"]')).toBeNull();
    });

    it('R-API-085 a deprecated version offers Change and Undo; Undo clears it at once', async () => {
      const r = await open({}, (fake) => {
        for (const v of fake.versionList) if (v.version === '1.4.0') v.deprecation = { scope: 'version', message: 'old' };
      });
      acts(r)!.click();
      await settle(r.fixture);
      expect(menuItems().map((b) => text(b))).toEqual(['Change deprecation', 'Undo deprecation']);
      menuItems()[1]!.click();
      await settle(r.fixture);
      expect(r.fake.deprecationCalls).toEqual(['clear web/npm-local @team-a/ui@1.4.0']);
      expect(r.root.querySelector('[data-testid="deprecation-banner"]')).toBeNull();
    });

    it('R-API-085 a reader who may not deploy is offered no act', async () => {
      const r = await renderScreen(
        PackageVersionPage,
        inProject({
          inputs: { format: 'npm', name: '@team-a/ui', version: '1.4.0' },
          setup: (get) => {
            (get(SessionApi) as FakeSessionApi).allow = (c) => c.action !== 'deploy';
          },
        }),
      );
      expect(r.root.querySelector('[data-testid="version-acts"]')).toBeNull();
    });

    it("R-API-085 a copy of an upstream's version is deprecated and yanked by who may manage the repository, and by nobody else", async () => {
      const copied = (manages: boolean) =>
        renderScreen(
          PackageVersionPage,
          inProject({
            inputs: { format: 'npm', name: '@team-a/ui', version: '1.4.0' },
            setup: (get) => {
              (get(RepositoriesApi) as FakeRepositoriesApi).formatsResult = [{ ...PACKAGE_FORMAT, name: 'npm', yanks: true, copies: false }];
              (get(SessionApi) as FakeSessionApi).allow = (c) => c.action !== 'manage' || manages;
              for (const v of (get(PackagesApi) as FakePackagesApi).versionList) {
                v.repositories = v.repositories.map((h) => (h.class === 'local' ? { ...h, arrivedBy: 'copy' as const, upstreamCopy: true } : h));
              }
            },
          }),
        );
      expect((await copied(false)).root.querySelector('[data-testid="version-acts"]')).toBeNull();
      const r = await copied(true);
      r.root.querySelector<HTMLButtonElement>('[data-testid="version-acts"]')!.click();
      await settle(r.fixture);
      expect(menuItems().map((b) => text(b))).toEqual(['Deprecate version', 'Yank version']);
      expect((r.get(SessionApi) as FakeSessionApi).checkCalls.flat()).toContainEqual({ repository: 'web/npm-local', action: 'manage', package: '@team-a/ui' });
    });
  });

  describe('Yanking (R-API-085)', () => {
    /** The page of @team-a/ui 1.4.0 where npm stands for a format whose versions are yanked (`yanks`), or for one whose are not. */
    async function yanking(yanks = true, setup?: (fake: FakePackagesApi) => void, format = 'npm') {
      const r = await renderScreen(
        PackageVersionPage,
        inProject({
          inputs: { format, name: '@team-a/ui', version: '1.4.0' },
          setup: (get) => {
            // Copy to… stands in the same menu where the format copies (R-STOR-119); these cases look at the yank alone.
            (get(RepositoriesApi) as FakeRepositoriesApi).formatsResult = [{ ...PACKAGE_FORMAT, name: format, yanks, copies: false }];
            setup?.(get(PackagesApi) as FakePackagesApi);
          },
        }),
      );
      return { ...r, fake: r.get(PackagesApi) as FakePackagesApi };
    }
    const menu = async (r: Opened): Promise<string[]> => {
      r.root.querySelector<HTMLButtonElement>('[data-testid="version-acts"]')!.click();
      await settle(r.fixture);
      return [...document.querySelectorAll<HTMLElement>('.cdk-overlay-container .menu > *')].map((e) => (e.matches('.menu-divider') ? '—' : text(e)));
    };

    it('R-API-085 a yanked version says so with its reason, as text, in its banner and its menu', async () => {
      const r = await yanking(true, (fake) => {
        for (const v of fake.versionList) if (v.version === '1.4.0') v.yanked = { reason: 'Breaks <b>imports</b>' };
      });
      const banner = r.root.querySelector('[data-testid="yank-banner"]')!;
      expect(text(banner.querySelector('.deprecation-text')!)).toBe('Yanked. Installers take this version only when a project asks for exactly it. Reason: Breaks <b>imports</b>');
      expect(banner.querySelector('b')).toBeNull();
      expect(await menu(r)).toEqual(['Deprecate version', '—', 'Change reason', 'Undo yank']);
      await expectAccessible(r.root);
    });

    it("R-HEX-014 a retired Hex release says what Mix does with it, and its menu speaks Hex's words", async () => {
      const r = await yanking(true, (fake) => {
        for (const p of fake.packages) if (p.name === '@team-a/ui') p.format = 'hex';
        for (const v of fake.versionList) if (v.name === '@team-a/ui') Object.assign(v, { format: 'hex', yanked: { reason: 'security: Leaks the token.' } });
      }, 'hex');
      expect(text(r.root.querySelector('[data-testid="yank-banner"] .deprecation-text')!)).toBe(
        'Retired. Mix still installs this version and warns of it; mix hex.audit fails on it. Reason: security: Leaks the token.',
      );
      expect(await menu(r)).toEqual(['Change reason', 'Undo retirement']);
    });

    it('R-GEMS-012 a gem with one platform yanked is not marked yanked, and its menu lists every platform again', async () => {
      const r = await yanking(true, (fake) => {
        for (const p of fake.packages) if (p.name === '@team-a/ui') p.format = 'rubygems';
        const metadata = { kind: 'rubygems-gem', platforms: [{ platform: 'arm64-darwin', yanked: true }, { platform: 'ruby' }] };
        for (const v of fake.versionList) if (v.name === '@team-a/ui') Object.assign(v, { format: 'rubygems', metadata });
      }, 'rubygems');
      expect(r.root.querySelector('[data-testid="yank-banner"]')).toBeNull();
      expect(await menu(r)).toEqual(['Yank version', 'Undo yank']);
      [...document.querySelectorAll<HTMLButtonElement>('.cdk-overlay-container .menu-item')].find((b) => text(b) === 'Undo yank')!.click();
      await settle(r.fixture);
      expect(r.fake.yankCalls).toEqual(['clear web/npm-local @team-a/ui@1.4.0']);
    });

    it('R-API-085 Yank version opens the dialog, and the banner shows the yank without a reload; Undo yank clears it at once', async () => {
      const r = await yanking();
      expect(r.root.querySelector('[data-testid="yank-banner"]')).toBeNull();
      expect(await menu(r)).toEqual(['Deprecate version', '—', 'Yank version']);
      [...document.querySelectorAll<HTMLButtonElement>('.cdk-overlay-container .menu-item')].find((b) => text(b) === 'Yank version')!.click();
      await settle(r.fixture);
      const d = document.querySelector<HTMLElement>('.quader-dialog')!;
      expect(text(d.querySelector('h2')!)).toBe('Yank @team-a/ui 1.4.0');
      [...d.querySelectorAll<HTMLButtonElement>('.dialog-actions button')].find((b) => text(b) === 'Yank')!.click();
      await settle(r.fixture);
      expect(document.querySelector('.quader-dialog')).toBeNull();
      expect(text(r.root.querySelector('[data-testid="yank-banner"] .deprecation-text')!)).toBe('Yanked. Installers take this version only when a project asks for exactly it.');
      await menu(r);
      [...document.querySelectorAll<HTMLButtonElement>('.cdk-overlay-container .menu-item')].find((b) => text(b) === 'Undo yank')!.click();
      await settle(r.fixture);
      expect(r.fake.yankCalls).toEqual(['set web/npm-local @team-a/ui@1.4.0', 'clear web/npm-local @team-a/ui@1.4.0']);
      expect(r.root.querySelector('[data-testid="yank-banner"]')).toBeNull();
    });

    it("R-API-085 a remote's version says its upstream yanked it, and offers no act on the yank", async () => {
      const r = await yanking(true, (fake) => {
        for (const v of fake.versionList) {
          if (v.version !== '1.4.0') continue;
          v.yanked = { reason: 'broken build' };
          v.arrivedBy = 'fetch';
          v.repositories = [{ key: 'web/npm-remote', class: 'remote', publishedAt: v.publishedAt, arrivedBy: 'fetch', available: true, badge: false }];
        }
      });
      const banner = r.root.querySelector('[data-testid="yank-banner"]')!;
      expect(text(banner.querySelector('.deprecation-text')!)).toBe(
        'Yanked upstream. Installers take this version only when a project asks for exactly it. Reason: broken build',
      );
      expect(r.root.querySelector('[data-testid="version-acts"]')).toBeNull();
    });

    it("R-API-085 the refusal of Undo yank is shown above the tabs; a format whose versions are never yanked offers no yank", async () => {
      const r = await yanking(true, (fake) => {
        for (const v of fake.versionList) if (v.version === '1.4.0') v.yanked = { reason: '' };
        fake.yankFailure = new ApiError(403, { code: 'forbidden', detail: 'You may not deploy @team-a/ui here.' }, 'req-1');
      });
      await menu(r);
      [...document.querySelectorAll<HTMLButtonElement>('.cdk-overlay-container .menu-item')].find((b) => text(b) === 'Undo yank')!.click();
      await settle(r.fixture);
      expect(text(r.root)).toContain('You may not deploy @team-a/ui here.');
      expect(r.root.querySelector('[data-testid="yank-banner"]')).not.toBeNull();
      const plain = await yanking(false);
      expect(await menu(plain)).toEqual(['Deprecate version']);
    });
  });

  describe('A version its upstream no longer offers (R-REPO-079)', () => {
    it("R-REPO-079 the note under the facts carries the mark and says when Quader learned it and that the copy stays served, and Details marks the remote's entry", async () => {
      const at = '2026-12-14T09:30:00Z';
      const r = await renderScreen(
        PackageVersionPage,
        inProject({
          inputs: { format: 'npm', name: '@team-a/ui', version: '1.4.0', tab: 'details' },
          setup: (get) => {
            for (const v of (get(PackagesApi) as FakePackagesApi).versionList) {
              if (v.version !== '1.4.0') continue;
              v.upstreamGone = { at };
              v.repositories = [{ key: 'web/npm-remote', class: 'remote', publishedAt: v.publishedAt, arrivedBy: 'fetch', available: true, badge: false, upstreamGone: { at } }];
            }
          },
        }),
      );
      const marks = r.root.querySelectorAll('[data-testid="upstream-gone-mark"]');
      expect(marks.length).toBe(2);
      const note = text(r.root.querySelector('[data-testid="upstream-gone-note"]')!);
      expect(note).toContain('No longer upstream');
      expect(note).toContain('2026');
      expect(note).toContain('keeps serving its stored copy.');
      await expectAccessible(r.root);
    });

    it('R-REPO-079 a version its upstream offers carries neither the mark nor the sentence', async () => {
      const r = await renderScreen(PackageVersionPage, inProject({ inputs: { format: 'npm', name: '@team-a/ui', version: '1.4.0' } }));
      expect(r.root.querySelector('[data-testid="upstream-gone-mark"]')).toBeNull();
      expect(r.root.querySelector('[data-testid="upstream-gone-note"]')).toBeNull();
    });
  });

  // Q-REPO-625, Q-UI-2206: a remote's renewal of the upstream's page, read again while it runs.
  describe("A remote that renews the upstream's page of the version", () => {
    it("R-UI-213 the page reads the version every 3 s while the remote renews its page, shows the yank it brought in place, reads once more, then every minute", async () => {
      vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
      try {
        const r = await open({}, (fake) => {
          for (const v of fake.versionList) {
            if (v.version !== '1.4.0') continue;
            v.arrivedBy = 'fetch';
            v.repositories = [{ key: 'web/npm-remote', class: 'remote', publishedAt: v.publishedAt, arrivedBy: 'fetch', available: true, badge: false }];
            v.refreshing = true;
          }
        });
        const entry = r.fake.versionList.find((v) => v.version === '1.4.0')!;
        const reads = vi.spyOn(r.fake, 'version');
        const tick = async (ms: number) => {
          vi.advanceTimersByTime(ms);
          await settle(r.fixture);
        };
        const banner = () => r.root.querySelector('[data-testid="yank-banner"] .deprecation-text');
        expect(banner()).toBeNull();
        await tick(LIVE_FAST_MS);
        expect(reads).toHaveBeenCalledTimes(1);
        // The fill lands: the remote's yank is written, and the version no longer says that its page is renewed.
        entry.yanked = { reason: 'broken build' };
        delete entry.refreshing;
        await tick(LIVE_FAST_MS);
        expect(reads).toHaveBeenCalledTimes(2);
        expect(text(banner()!)).toBe('Yanked upstream. Installers take this version only when a project asks for exactly it. Reason: broken build');
        // Once more after the renewal ended (a job it queued may land a moment later), then the idle minute.
        await tick(LIVE_FAST_MS);
        expect(reads).toHaveBeenCalledTimes(3);
        await tick(LIVE_FAST_MS * 3);
        expect(reads).toHaveBeenCalledTimes(3);
        await tick(LIVE_IDLE_MS);
        expect(reads).toHaveBeenCalledTimes(4);
      } finally {
        vi.useRealTimers();
      }
    });
  });

  describe('Copying (R-STOR-119, R-UI-013)', () => {
    it('R-STOR-119 Copy to… stands first in the menu of the version where its format copies, and opens the dialog named by the version', async () => {
      const r = await renderScreen(
        PackageVersionPage,
        inProject({
          inputs: { format: 'npm', name: '@team-a/ui', version: '1.4.0' },
          setup: (get) => {
            (get(RepositoriesApi) as FakeRepositoriesApi).formatsResult = [PACKAGE_FORMAT];
          },
        }),
      );
      r.root.querySelector<HTMLButtonElement>('[data-testid="version-acts"]')!.click();
      await settle(r.fixture);
      const items = [...document.querySelectorAll<HTMLElement>('.cdk-overlay-container .menu > *')].map((e) => (e.matches('.menu-divider') ? '—' : text(e)));
      expect(items).toEqual(['Copy to…', '—', 'Deprecate version']);
      document.querySelector<HTMLButtonElement>('[data-testid="version-copy"]')!.click();
      await settle(r.fixture);
      expect(text(document.querySelector('.quader-dialog h2')!)).toBe('Copy @team-a/ui 1.4.0');
      await expectAccessible(r.root);
    });

    it('R-STOR-119 a format that does not copy its versions offers no Copy to… to a reader who may not deploy either', async () => {
      const r = await renderScreen(
        PackageVersionPage,
        inProject({
          inputs: { format: 'npm', name: '@team-a/ui', version: '1.4.0' },
          setup: (get) => {
            (get(RepositoriesApi) as FakeRepositoriesApi).formatsResult = [{ ...PACKAGE_FORMAT, copies: false }];
            (get(SessionApi) as FakeSessionApi).allow = (c) => c.action !== 'deploy';
          },
        }),
      );
      expect(r.root.querySelector('[data-testid="version-acts"]')).toBeNull();
    });
  });

  describe('NuGet', () => {
    const nuget = (inputs: Record<string, unknown> = {}, setup?: (fake: FakePackagesApi) => void) =>
      open({ format: 'nuget', version: '2.3.1', ...inputs }, setup, 'Contoso.Logging');

    it('R-NUGET-036 a deprecated version says its reasons and links the package to use instead', async () => {
      const r = await nuget({}, (fake) => {
        for (const v of fake.versionList) {
          if (v.version === '2.3.1') {
            v.deprecation = {
              scope: 'version', reasons: ['Legacy', 'CriticalBugs'], message: 'Moved.',
              alternatePackage: { name: '@team-a/ui', range: '[2.0.0, )', packageId: 'pkg_01JBQ6V7S3K9' },
            };
          }
        }
      });
      const banner = text(r.root.querySelector('[data-testid="deprecation-banner"]')!);
      expect(banner).toContain('Deprecated. Moved. Reason: Legacy, no longer maintained; Critical bugs. Use instead: @team-a/ui [2.0.0, )');
      expect(r.root.querySelector('[data-testid="deprecation-banner"] a')?.getAttribute('href')).toBe('/projects/web/packages/nuget/@team-a/ui');
    });

    it('R-NUGET-036 the dialog of NuGet asks for a reason, a message and the package to use instead', async () => {
      const r = await nuget();
      r.root.querySelector<HTMLButtonElement>('[data-testid="version-acts"]')!.click();
      await settle(r.fixture);
      [...document.querySelectorAll<HTMLButtonElement>('.cdk-overlay-container .menu-item')].find((b) => text(b) === 'Deprecate version')!.click();
      await settle(r.fixture);
      const d = document.querySelector<HTMLElement>('.quader-dialog')!;
      expect([...d.querySelectorAll('.reasons .check-row')].map((l) => text(l))).toEqual(['Legacy, no longer maintained', 'Critical bugs', 'Other']);
      expect(text(d)).toContain('Use instead (optional)');
      [...d.querySelectorAll<HTMLButtonElement>('.dialog-actions button')].find((b) => text(b) === 'Deprecate')!.click();
      await settle(r.fixture);
      expect(r.fake.deprecationCalls).toEqual(['set web/nuget-local Contoso.Logging@2.3.1']);
    });

    it('R-NUGET-006 an unlisted version is flagged as hidden from search', async () => {
      const r = await nuget({ version: '2.2.0' });
      expect(text(r.root)).toContain('Unlisted.');
      expect(text(r.root)).toContain('hidden from search');
      await expectAccessible(r.root);
    });

    it('R-NUGET-007 Details lists the dependencies by target framework, verbatim, the plain members, and says so for a framework without any', async () => {
      const r = await nuget({ tab: 'details' });
      expect([...r.root.querySelectorAll('quader-dependency-list h3')].map((h) => text(h))).toEqual(['net8.0', '.NETStandard2.0', 'net462']);
      expect([...r.root.querySelectorAll('quader-dependency-list li')].map((li) => text(li))).toEqual([
        'Microsoft.Extensions.Logging.Abstractions [8.0.0, )',
        'System.Text.Json [8.0.4, )',
        'System.Text.Json [6.0.0, )',
      ]);
      expect(pairs(r)).toEqual(
        expect.arrayContaining(['Title Contoso Logging', 'Minimum client version 4.3.0', 'Package types Dependency']),
      );
      // The tags are the keywords; the licence's address is the licence's link on the facts line (R-UI-221).
      expect([...r.root.querySelectorAll('quader-package-tags a')].map((a) => text(a))).toEqual(['logging', 'diagnostics']);
      expect(r.root.querySelector('.facts-line a[href="https://licenses.nuget.org/MIT"]')?.textContent).toContain('MIT');
      expect(pairs(r).join('|')).not.toContain('Copyright');
      expect(text(r.root)).toContain('No dependencies.');
      expect(text(r.root)).toContain('Ada Lovelace');
      await expectAccessible(r.root);
    });

    it('R-UI-009 the install command is the .NET CLI\'s for this version', async () => {
      const r = await nuget();
      expect((await command(r))?.trim()).toBe('dotnet add package Contoso.Logging --version 2.3.1');
      expect([...commandPanel(r)!.querySelectorAll('[role="tab"]')].map((t) => text(t))).toEqual(['.NET CLI', 'NuGet CLI', 'Visual Studio']);
      await closeCommand(r);
    });

    /** Gives version 2.3.1 of the fake the members the server sends for what it read of the package. */
    const withFacts = (extra: Record<string, unknown>, files: string[] = [], runs?: PackageVersion['runs']) => (fake: FakePackagesApi) => {
      for (const v of fake.versionList) {
        if (v.version !== '2.3.1') continue;
        v.metadata = { ...v.metadata, ...extra };
        if (runs) v.runs = runs;
        for (const path of files) v.files = [...v.files, { ...v.files[0]!, path }];
      }
    };

    it('R-NUGET-037 a .NET tool offers the .NET CLI alone, its forms in the select Form, the global install first', async () => {
      const r = await nuget({}, withFacts({ kind: 'dotnet-tool', packageTypes: ['DotnetTool'] }));
      expect((await command(r))?.trim()).toBe('dotnet tool install --global Contoso.Logging --version 2.3.1');
      const panel = commandPanel(r)!;
      expect(panel.querySelectorAll('[role="tab"]')).toHaveLength(0);
      const select = panel.querySelector<HTMLSelectElement>('.command-form select')!;
      expect([...select.options].map((o) => o.text)).toEqual(['Global tool', 'Local tool', 'Cake', 'NUKE']);
      select.value = 'dotnet.install.tool-local';
      select.dispatchEvent(new Event('change'));
      await settle(r.fixture);
      expect((await command(r))?.trim()).toBe('dotnet tool install --local Contoso.Logging --version 2.3.1');
      await expectAccessible(panel);
      await closeCommand(r);
    });

    it('R-NUGET-037 a library has every form of nuget.org, by the client that runs it', async () => {
      const r = await nuget();
      await command(r);
      const options = (panel: HTMLElement) =>
        [...panel.querySelectorAll<HTMLSelectElement>('[role="tabpanel"]:not([inert]) .command-form select')].flatMap((s) => [...s.options].map((o) => o.text));
      expect(options(commandPanel(r)!)).toEqual(['dotnet add package', 'Paket', 'Script and interactive', 'File-based app', 'Cake add-in', 'Cake tool']);
      await closeCommand(r);
    });

    it('R-NUGET-038 Details names the frameworks, the symbols held and the release notes as text, and the links the branch and the commit', async () => {
      const r = await nuget(
        { tab: 'details' },
        withFacts(
          {
            frameworks: ['net462', 'net8.0', 'netstandard2.0'],
            dependencyFrameworks: ['net9.0'],
            repositoryUrl: 'https://github.com/contoso/logging.git',
            repositoryBranch: 'refs/heads/main',
            repositoryCommit: '0123456789abcdef0123456789abcdef01234567',
            releaseNotes: 'First line\nSecond line <b>not markup</b>',
          },
          ['contoso.logging/2.3.1/contoso.logging.2.3.1.snupkg'],
        ),
      );
      expect([...r.root.querySelectorAll('[data-testid="frameworks"] .badge')].map((li) => text(li))).toEqual(['net462', 'net8.0', 'netstandard2.0']);
      expect([...r.root.querySelectorAll('[data-testid="dependency-frameworks"] .badge')].map((li) => text(li))).toEqual(['net9.0']);
      // The branch and the commit stand in the row of links after the source (Q-UI-1362).
      const links = [...r.root.querySelectorAll<HTMLAnchorElement>('quader-version-links a')].map((a) => [text(a), a.getAttribute('href')]);
      expect(links).toEqual(
        expect.arrayContaining([
          [expect.stringContaining('Branch main'), 'https://github.com/contoso/logging/tree/main'],
          [expect.stringMatching(/^Commit(?![0-9a-f]{6})/), 'https://github.com/contoso/logging/commit/0123456789abcdef0123456789abcdef01234567'],
        ]),
      );
      // The commit's link is named by its word, its hash a fact of Details (R-UI-283).
      expect(text(r.root.querySelector('quader-version-links')!)).not.toMatch(/[0-9a-f]{12}/);
      expect(text(r.root.querySelector('[data-testid="nuget-facts"]')!)).toContain('Commit0123456789abcdef0123456789abcdef01234567');
      // R-NUGET-021: the symbol server of the repository that holds the symbol package, the address a debugger is given.
      const symbols = text(r.root.querySelector('[data-testid="symbols"]')!);
      expect(symbols).toContain('contoso.logging.2.3.1.snupkg');
      expect(symbols).toMatch(/The symbol server https?:\/\/[^ ]+\/api\/nuget\/[^/ ]+\/[^/ ]+\/v3\/symbols\/ serves its symbols to a debugger\./);
      const notes = r.root.querySelector<HTMLElement>('[data-testid="release-notes"]')!;
      expect(notes.textContent).toBe('First line\nSecond line <b>not markup</b>');
      expect(notes.querySelector('b')).toBeNull();
      expect(pairs(r).join('|')).not.toContain('Release notes');
      await expectAccessible(r.root);
    });

    it('R-NUGET-038 Symbols says whether the symbol files are served, and why not', async () => {
      const said = async (symbols: Record<string, unknown>): Promise<string> => {
        const r = await nuget({ tab: 'details' }, withFacts({ symbols }, ['contoso.logging/2.3.1/contoso.logging.2.3.1.snupkg']));
        return text(r.root.querySelector('[data-testid="symbols"]')!);
      };
      const served = /^Symbol package held: contoso\.logging\.2\.3\.1\.snupkg\. The symbol server http\S+ serves its symbols to a debugger\./;
      const refused = 'Symbol package held: contoso.logging.2.3.1.snupkg. Its symbols are not served: ';
      expect(await said({ state: 'served', files: 2 })).toMatch(new RegExp(`${served.source}$`));
      expect(await said({ state: 'waiting' })).toBe('Symbol package held: contoso.logging.2.3.1.snupkg. Quader is reading it; its symbols are served in a moment.');
      expect(await said({ state: 'refused', reason: 'no_assembly' })).toBe(
        `${refused}a .pdb in it belongs to no assembly of this package. Build both packages in one run and push a new version.`,
      );
      expect(await said({ state: 'refused', reason: 'unparseable' })).toBe(`${refused}a .pdb in it cannot be read.`);
      expect(await said({ state: 'refused', reason: 'too_large' })).toBe(`${refused}a file of this version is larger than Quader reads for symbols.`);
      const some = await said({ state: 'served', files: 5, hidden: 3 });
      expect(some).toMatch(served);
      expect(some).toContain(' 3 of its 5 symbol files are not served: an earlier symbol package of this package holds the same files.');
      // All of them hidden: no server is named for the package.
      expect(await said({ state: 'served', files: 1, hidden: 1 })).toBe(
        'Symbol package held: contoso.logging.2.3.1.snupkg. Its symbol file is not served: an earlier symbol package of this package holds the same file.',
      );
    });

    it('R-UI-213 the page reads the version again while its symbol package waits', async () => {
      vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
      try {
        const r = await nuget({ tab: 'details' }, withFacts({ symbols: { state: 'waiting' } }, ['contoso.logging/2.3.1/contoso.logging.2.3.1.snupkg']));
        expect(text(r.root.querySelector('[data-testid="symbols"]')!)).toContain('Quader is reading it');
        for (const v of r.fake.versionList) if (v.version === '2.3.1') v.metadata = { ...v.metadata, symbols: { state: 'served', files: 1 } };
        vi.advanceTimersByTime(LIVE_FAST_MS);
        await settle(r.fixture);
        expect(text(r.root.querySelector('[data-testid="symbols"]')!)).toContain('serves its symbols to a debugger.');
      } finally {
        vi.useRealTimers();
      }
    });

    it('R-NUGET-038 a licence file is the licence\'s link, to its text on this installation, and the icon is read from it too', async () => {
      const r = await nuget({}, withFacts({ licenseFile: 'LICENSE.txt', licenseUrl: undefined, hasIcon: true }, []));
      const link = r.root.querySelector<HTMLAnchorElement>('[data-testid="license-file"]')!;
      expect(link.getAttribute('href')).toBe('/api/v1/packages/pkg_01JBQ7ZZZZZZ/versions/2.3.1/license');
      const icon = r.root.querySelector<HTMLImageElement>('[data-testid="package-icon"]')!;
      expect(icon.getAttribute('src')).toBe('/api/v1/packages/pkg_01JBQ7ZZZZZZ/versions/2.3.1/icon');
      expect(icon.getAttribute('alt')).toBe('');
      icon.dispatchEvent(new Event('error'));
      await settle(r.fixture);
      expect(r.root.querySelector('[data-testid="package-icon"]')).toBeNull();
    });

    it('R-NUGET-038 a licence file outside its limits is named in Details, never linked, and an icon outside them is not shown', async () => {
      const r = await nuget({ tab: 'details' }, withFacts({ licenseFileNotServed: 'LICENSE.txt', licenseUrl: undefined }, []));
      expect(r.root.querySelector('[data-testid="license-file"]')).toBeNull();
      expect(r.root.querySelector('[data-testid="package-icon"]')).toBeNull();
      expect(pairs(r)).toContain('License file Not shown: the package holds no UTF-8 text of at most 1 MiB named LICENSE.txt.');
      await expectAccessible(r.root);
    });

    it('R-NUGET-039 the page says what runs when a project uses the package, under the links, with the files', async () => {
      const r = await nuget(
        {},
        withFacts({}, [], [
          { kind: 'build-logic', names: ['build/Contoso.Logging.targets', 'buildTransitive/Contoso.Logging.props'] },
          { kind: 'analyzers', names: ['analyzers/dotnet/cs/Contoso.Logging.Generators.dll'] },
          { kind: 'powershell-scripts', names: ['tools/install.ps1'] },
        ]),
      );
      expect(text(r.root.querySelector('[data-testid="runs-build-logic"]')!)).toContain(
        'Adds build logic that runs in every build of a project that references it: build/Contoso.Logging.targets, buildTransitive/Contoso.Logging.props',
      );
      expect([...r.root.querySelectorAll('[data-testid^="runs-"]')].map((n) => n.getAttribute('data-testid'))).toEqual(['runs-build-logic', 'runs-analyzers', 'runs-powershell-scripts']);
      const plain = await nuget();
      expect(plain.root.querySelector('[data-testid^="runs-"]')).toBeNull();
    });

    it('R-NUGET-049 a Chocolatey package links its five addresses, says what its scripts run and offers choco alone', async () => {
      const r = await nuget(
        {},
        withFacts(
          {
            kind: 'chocolatey',
            packageSourceUrl: 'https://github.com/contoso/chocolatey-packages/tree/main/contoso-logging',
            projectSourceUrl: 'https://github.com/contoso/logging',
            docsUrl: 'https://docs.contoso.example/logging',
            bugTrackerUrl: 'https://github.com/contoso/logging/issues',
            mailingListUrl: 'javascript:alert(1)',
          },
          [],
          [{ kind: 'chocolatey-scripts', names: ['tools/chocolateyInstall.ps1', 'tools/chocolateyUninstall.ps1'] }],
        ),
      );
      const links = [...r.root.querySelectorAll<HTMLAnchorElement>('quader-version-links a')].map((a) => [text(a), a.getAttribute('href')]);
      expect(links).toEqual(
        expect.arrayContaining([
          [expect.stringContaining('Package source'), 'https://github.com/contoso/chocolatey-packages/tree/main/contoso-logging'],
          [expect.stringContaining('Software source'), 'https://github.com/contoso/logging'],
          [expect.stringContaining('Documentation'), 'https://docs.contoso.example/logging'],
          [expect.stringContaining('Issue tracker'), 'https://github.com/contoso/logging/issues'],
        ]),
      );
      // An address that is no http or https address stays text.
      expect(links.map(([, href]) => href)).not.toContain('javascript:alert(1)');
      expect(text(r.root.querySelector('quader-version-links')!)).toContain('Mailing list');
      const runs = text(r.root.querySelector('[data-testid="runs-chocolatey-scripts"]')!);
      expect(runs).toContain('Runs PowerShell scripts when Chocolatey installs, upgrades or uninstalls it: tools/chocolateyInstall.ps1, tools/chocolateyUninstall.ps1');
      expect(runs).toContain('those downloads do not pass through Quader.');
      expect((await command(r))?.trim()).toBe('choco install Contoso.Logging --version 2.3.1 --source quader -y');
      expect(commandPanel(r)!.querySelectorAll('[role="tab"]')).toHaveLength(0);
      await expectAccessible(r.root);
      await closeCommand(r);
    });

    it('R-NUGET-048 a PowerShell module offers PowerShell alone, with the credential of Set up client for a repository that asks for one', async () => {
      const r = await nuget({}, withFacts({ kind: 'powershell-module', tags: ['PSModule'] }));
      expect((await command(r))?.trim()).toBe('Install-PSResource -Name Contoso.Logging -Version 2.3.1 -Repository quader -Credential $cred');
      const panel = commandPanel(r)!;
      expect(panel.querySelectorAll('[role="tab"]')).toHaveLength(0);
      expect(panel.querySelector('.command-form select')).toBeNull();
      await expectAccessible(panel);
      await closeCommand(r);
    });
  });

  describe('Helm', () => {
    it('R-HELM-021 a signed chart names its archive size in the Artifact block, while the facts line counts the archive with its .prov', async () => {
      const shown = await renderScreen(
        PackageVersionPage,
        inProject({
          inputs: { format: 'helm', name: 'gateway', version: '1.3.0', tab: 'details' },
          setup: (get) => {
            (get(RepositoriesApi) as FakeRepositoriesApi).formatsResult = [GENERIC_FORMAT, HELM_FORMAT];
            const fake = get(PackagesApi) as FakePackagesApi;
            ociFixture(fake);
            const id = 'pkg_01JBQ9HELMHLM';
            fake.packages.push({ ...OCI_PACKAGE, id, format: 'helm', name: 'gateway', latestVersion: '1.3.0', versionCount: 1, repositories: ['web/charts'] });
            const oci = fake.versionList.find((v) => v.version === '1.1.0')!;
            const archive = { ...oci.files[0]!, path: 'charts/gateway/gateway-1.3.0.tgz', sizeBytes: 211 };
            fake.versionList.push({
              ...oci,
              packageId: id,
              format: 'helm',
              name: 'gateway',
              version: '1.3.0',
              sizeBytes: 767,
              metadata: { kind: 'helm-chart', digest: 'sha256:' + '5e'.repeat(32), size: 211, chart: { name: 'gateway', version: '1.3.0' } },
              files: [archive, { ...archive, path: 'charts/gateway/gateway-1.3.0.tgz.prov', sizeBytes: 556 }],
            });
          },
        }),
      );
      const r = { ...shown, fake: shown.get(PackagesApi) as FakePackagesApi };
      expect(text(r.root.querySelector('.version-facts')!)).toContain('767 B');
      expect(pairs(r)).toContain('Archive size 211 B');
      expect(pairs(r).some((p) => p.startsWith('Size '))).toBe(false);
    });
  });

  describe('Go', () => {
    const ledger = 'git.corp.example/payments/ledger';
    const goVersion = async (version: string, over: (fake: FakePackagesApi) => void = () => undefined, tab?: string) => {
      const shown = await renderScreen(
        PackageVersionPage,
        inProject({
          inputs: { format: 'go', name: ledger, version, ...(tab ? { tab } : {}) },
          setup: (get) => {
            (get(RepositoriesApi) as FakeRepositoriesApi).formatsResult = [GENERIC_FORMAT, GO_FORMAT];
            const fake = get(PackagesApi) as FakePackagesApi;
            ociFixture(fake);
            const id = 'pkg_01JBQ9GOLEDGR';
            fake.packages.push({ ...OCI_PACKAGE, id, format: 'go', name: ledger, latestVersion: 'v1.4.0', versionCount: 2, repositories: ['web/go-local'] });
            const oci = fake.versionList.find((v) => v.version === '1.1.0')!;
            const zip = { ...oci.files[0]!, path: `${ledger}/@v/v1.4.0.zip`, sizeBytes: 1_204 };
            const metadata = (v: string) => ({
              kind: 'go-module',
              module: { path: ledger, version: v, go: '1.22', toolchain: 'go1.23.4' },
              requires: [{ path: 'golang.org/x/text', version: 'v0.21.0' }],
              hashes: { zip: 'h1:zipZIPzip=', mod: 'h1:modMODmod=' },
              ...(v === 'v1.3.0' ? { retractedBy: 'v1.4.0' } : {}),
            });
            for (const v of ['v1.4.0', 'v1.3.0']) {
              fake.versionList.push({ ...oci, packageId: id, format: 'go', name: ledger, version: v, metadata: metadata(v), files: [zip], readme: null });
            }
            over(fake);
          },
        }),
      );
      return { ...shown, fake: shown.get(PackagesApi) as FakePackagesApi };
    };

    it('R-GO-019 the details show the block Module, with the go.sum lines as a detail and their copy action', async () => {
      const r = await goVersion('v1.4.0', undefined, 'details');
      expect(pairs(r)).toEqual(
        expect.arrayContaining(['Module path ' + ledger, 'Go version 1.22', 'Toolchain go1.23.4']),
      );
      const sum = r.root.querySelector('[data-testid="go-module"] dd.go-sum')!;
      expect(text(sum.querySelector('code')!)).toBe(`${ledger} v1.4.0 h1:zipZIPzip= ${ledger} v1.4.0/go.mod h1:modMODmod=`);
      expect(sum.querySelector('quader-copy-button')).not.toBeNull();
      await expectAccessible(r.root);
    });

    it('R-GO-009 R-GO-019 a retracted version links the version whose go.mod retracts it; a deprecated module says the module is', async () => {
      const retracted = await goVersion('v1.3.0', (fake) => {
        fake.versionList.find((v) => v.version === 'v1.3.0' && v.format === 'go')!.yanked = { reason: 'Rounds every sum down.' };
      });
      const banner = retracted.root.querySelector('[data-testid="yank-banner"]')!;
      expect(text(banner)).toContain('Retracted in the go.mod of v1.4.0');
      expect(banner.querySelector('a')!.getAttribute('href')).toBe(`/projects/web/packages/go/${ledger}@v1.4.0`);
      const deprecated = await goVersion('v1.4.0', (fake) => {
        fake.versionList.find((v) => v.version === 'v1.4.0' && v.format === 'go')!.deprecation = { scope: 'package', message: 'use git.corp.example/payments/ledger/v2' };
      });
      expect(text(deprecated.root.querySelector('[data-testid="deprecation-banner"] .deprecation-text')!)).toBe(
        'Deprecated. Every version of this module is deprecated. use git.corp.example/payments/ledger/v2',
      );
    });
  });

  describe('OCI', () => {
    const image = async (inputs: Record<string, unknown> = {}, setup?: (fake: FakePackagesApi) => void) => {
      const r = await renderScreen(
        PackageVersionPage,
        inProject({
          inputs: { format: 'oci', name: 'team/app', version: '1.2.0', ...inputs },
          setup: (get) => {
            (get(RepositoriesApi) as FakeRepositoriesApi).formatsResult = [GENERIC_FORMAT, OCI_FORMAT];
            ociFixture(get(PackagesApi) as FakePackagesApi);
            setup?.(get(PackagesApi) as FakePackagesApi);
          },
        }),
      );
      return { ...r, fake: r.get(PackagesApi) as FakePackagesApi };
    };
    const cells = (r: Opened) => [...r.root.querySelectorAll('.version-tabs table tbody tr')].map((tr) => [...tr.children].map((c) => text(c)));
    const copyButtons = (r: Opened) => [...r.root.querySelectorAll<HTMLButtonElement>('.version-tabs quader-copy-button button')];
    const nameOf = (b: HTMLElement) => b.getAttribute('aria-label') ?? text(b);

    it('R-API-086 R-OCI-042 a Helm chart lists the charts that use it, an image has no such section', async () => {
      const uses = (fake: FakePackagesApi) =>
        fake.dependentsFixtures.set(OCI_PACKAGE.id, {
          items: [
            { packageId: 'pkg_portal', format: 'oci', name: 'team/portal', key: 'team/portal', version: '0.1.0', relations: [{ kind: '', range: '^1.0.0', via: 'team/app', holds: 'yes' }] },
          ],
          total: 1,
          whole: false,
        });
      const chart = await image({ tab: 'details' }, (fake) => {
        uses(fake);
        fake.versionList = fake.versionList.map((v) =>
          v.format === 'oci' && v.version === '1.2.0' ? { ...v, metadata: { kind: 'helm-chart', chart: { name: 'app', version: '1.2.0' } } } : v,
        );
      });
      expect([...chart.root.querySelectorAll('quader-used-by li')].map((li) => text(li))).toEqual(['team/portal 0.1.0 ^1.0.0']);
      const plain = await image({ tab: 'details' }, uses);
      expect(plain.root.querySelector('quader-used-by')).toBeNull();
    });

    it('R-OCI-060 R-HELM-022 the page of a chart asks which of its images are held here and leads to them', async () => {
      const reference = 'packages.example.com/web/images/portal/web:1.4.0';
      const r = await image({ tab: 'details' }, (fake) => {
        fake.imagesFixtures.set(OCI_PACKAGE.id, {
          items: [{ image: reference, held: { packageId: 'pkg_web', format: 'oci', name: 'portal/web', key: 'portal/web', version: '1.4.0', repository: 'web/images' } }],
        });
        const metadata = { kind: 'helm-chart', chart: { name: 'app', version: '1.2.0' }, images: { list: [{ image: reference }], omitted: 0 } };
        fake.versionList = fake.versionList.map((v) => (v.format === 'oci' && v.version === '1.2.0' ? { ...v, metadata } : v));
      });
      expect(r.fake.imagesCalls).toEqual([`${OCI_PACKAGE.id}@1.2.0`]);
      expect([...r.root.querySelectorAll('quader-chart-images a')].map((a) => [text(a), a.getAttribute('href')])).toEqual([
        [reference, '/projects/web/packages/oci/portal/web@1.4.0'],
      ]);
    });

    it('R-UI-111 R-OCI-031 R-UI-006 the tag leads the title, the digest is a detail; the header shows the OCI logo beside the format by its name', async () => {
      const r = await image();
      expect(text(r.root.querySelector('h1')!)).toBe('team/app 1.2.0');
      expect(text(r.root.querySelector('.version-facts')!)).not.toContain('sha256:');
      const badge = r.root.querySelector('.type-badge')!;
      expect([...badge.querySelectorAll('quader-format-icon img')].map((i) => i.getAttribute('src'))).toEqual([
        'formats/oci/oci-icon-color.svg',
        'formats/oci/oci-icon-white.svg',
      ]);
      // The format's name, not its key (the renders of 2026-11-21 showed `oci` on every version page).
      expect(spokenText(badge)).toBe('OCI (Docker)');
      await expectAccessible(r.root);
    });

    it('R-UI-283 a tag that is a hash names its page "Commit tag" and its time; it and the image\'s other commit tags open from the button', async () => {
      const c1 = '076e1794aa2de8bde4445d532c7910cebb94ab6a';
      const c2 = '5a33731';
      const at = '2026-11-01T00:00:00.000Z';
      const name = vi.spyOn(Breadcrumbs.prototype, 'name');
      const r = await image({ version: c1 }, (fake) => {
        const v = fake.versionList.find((x) => x.version === '1.1.0')!;
        fake.versionList.push({ ...v, version: c1, publishedAt: at, aliases: ['main', c2] });
      });
      const stamp = formatTime(at, { part: 'stamp' });
      expect(text(r.root.querySelector('quader-page-header h1')!)).toBe(`team/app Commit tag from ${stamp}`);
      expect(name).toHaveBeenCalledWith(c1, `Commit tag from ${stamp}`);
      expect([...r.root.querySelectorAll('.other-tags a')].map((a) => text(a))).toEqual(['main']);
      const button = r.root.querySelector<HTMLButtonElement>('.pkg-meta quader-hash-details button')!;
      expect(button.getAttribute('aria-label')).toBe('Commit tags of team/app');
      button.click();
      await settle(r.fixture);
      const card = document.querySelector('.hash-facts')!;
      expect([...card.querySelectorAll('dt')].map((dt) => text(dt))).toEqual(['Commit tag', 'Commit tag']);
      expect([...card.querySelectorAll('dd code')].map((c) => text(c))).toEqual([c1, c2]);
      await expectAccessible(r.root);
      name.mockRestore();
    });

    it('R-UI-283 R-STOR-119 Copy to… of a tag that is a hash opens the dialog named as the page is, never by the hash', async () => {
      const c1 = '076e1794aa2de8bde4445d532c7910cebb94ab6a';
      const at = '2026-11-01T00:00:00.000Z';
      const r = await renderScreen(
        PackageVersionPage,
        inProject({
          inputs: { format: 'oci', name: 'team/app', version: c1 },
          setup: (get) => {
            // OCI's copier (R-STOR-119), which the fake's format list leaves out.
            (get(RepositoriesApi) as FakeRepositoriesApi).formatsResult = [GENERIC_FORMAT, { ...OCI_FORMAT, copies: true, renames: true }];
            const fake = get(PackagesApi) as FakePackagesApi;
            ociFixture(fake);
            const v = fake.versionList.find((x) => x.version === '1.1.0')!;
            fake.versionList.push({ ...v, version: c1, publishedAt: at, aliases: [] });
          },
        }),
      );
      r.root.querySelector<HTMLButtonElement>('[data-testid="version-acts"]')!.click();
      await settle(r.fixture);
      document.querySelector<HTMLButtonElement>('[data-testid="version-copy"]')!.click();
      await settle(r.fixture);
      expect(text(document.querySelector('.quader-dialog h2')!)).toBe(`Copy team/app Commit tag from ${formatTime(at, { part: 'stamp' })}`);
    });

    it('R-UI-283 a tag that is a hash names the trail "Commit tag" also where its version cannot be read', async () => {
      const c1 = '645ebf09fc555762a0494baa30edc08c38435368';
      const name = vi.spyOn(Breadcrumbs.prototype, 'name');
      await image({ version: c1 });
      expect(name).toHaveBeenCalledWith(c1, 'Commit tag');
      name.mockRestore();
    });

    it("R-STOR-020 R-STOR-041 a remote repository's cached tag shows its manifest's properties and the mark a rule set on it", async () => {
      // A remote holds the tag as a cache entry with no version row: its one file, the manifest, is its lead file (storage.md Q-STOR-799).
      const manifest = `team/app/_manifests/sha256:${"a4d64".padStart(64, "0")}`;
      const mark = { scheduled: true, markId: 'm7', rule: 'old-tags', scope: 'repository', repository: 'web/oci-remote', markedAt: '2026-12-01T02:30:00Z', executeAt: '2027-01-15T02:30:00Z' } as const;
      const r = await image({ version: '1.1.0', tab: 'details' }, (fake) => {
        fake.versionList = fake.versionList.map((v) =>
          v.format !== 'oci' || v.version !== '1.1.0'
            ? v
            : {
                ...v,
                arrivedBy: 'fetch',
                cleanup: mark,
                repositories: [{ key: 'web/oci-remote', class: 'remote', publishedAt: '2026-11-04T00:00:00.000Z', arrivedBy: 'fetch', available: true, badge: false, cleanup: mark }],
                files: v.files.map((f) => ({
                  ...f,
                  path: manifest,
                  lead: true,
                  contentUrl: `/api/v1/projects/web/repositories/oci-remote/content/${manifest}`,
                  downloadUrl: `https://quader.example/api/v1/projects/web/repositories/oci-remote/content/${manifest}`,
                })),
              },
        );
      });
      expect(r.root.querySelector('quader-item-properties')).not.toBeNull();
      expect((r.get(PropertiesApi) as FakePropertiesApi).calls).toContainEqual({ op: 'read', repository: 'web/oci-remote', path: manifest });
      expect(r.root.querySelector('quader-page-header [data-testid="cleanup-badge"]')).not.toBeNull();
      await expectAccessible(r.root);
    });

    it('R-OCI-041 the Files tab names the tag item the manifest, whose checksum is the manifest digest', async () => {
      const r = await image({ version: '1.1.0', tab: 'files' });
      const rows = cells(r);
      expect(rows).toHaveLength(1);
      expect([...r.root.querySelectorAll('.version-tabs table tbody th .file-path')].map((e) => text(e))).toEqual(['Manifest']);
      expect(r.root.querySelector('.version-files quader-hash-details button')?.getAttribute('aria-label')).toBe('Checksums of Manifest');
    });

    it('R-OCI-041 a layer that is an uncompressed tar offers its files, which stand below the table; a compressed layer offers nothing', async () => {
      const [compressed, plain] = [`sha256:${'c1'.repeat(32)}`, `sha256:${'c2'.repeat(32)}`];
      const r = await image({ version: '1.1.0', tab: 'files' }, (fake) => {
        const v = fake.versionList.find((x) => x.format === 'oci' && x.version === '1.1.0')!;
        const layers = [
          { digest: compressed, mediaType: 'application/vnd.oci.image.layer.v1.tar+gzip', size: 10 },
          { digest: plain, mediaType: 'application/vnd.oci.image.layer.v1.tar', size: 20 },
        ];
        v.metadata = { ...v.metadata, kind: 'image', blobs: { [String(v.metadata?.['digest'])]: { layers } } };
        fake.layerFilesFixtures.set(plain, { state: 'listed', items: [{ path: 'srv/index.html', kind: 'file', size: 12 }], complete: true, nextCursor: null });
      });
      const buttons = () => [...r.root.querySelectorAll<HTMLButtonElement>('.image-files td.actions button')];
      expect(buttons().map((b) => text(b))).toEqual(['Show files Layer 2']);
      expect(r.fake.layerFilesCalls).toEqual([]);
      buttons()[0]!.click();
      await settle(r.fixture);
      expect(r.fake.layerFilesCalls).toEqual([`${OCI_PACKAGE.id}@1.1.0 ${plain} 100`]);
      expect(text(r.root.querySelector('quader-layer-files h3')!)).toBe('Files in Layer 2');
      expect(text(r.root.querySelector('quader-layer-files tbody')!)).toContain('srv/index.html');
      expect([text(buttons()[0]!), buttons()[0]!.disabled]).toEqual(['Shown below Layer 2', true]);
      await expectAccessible(r.root);
    });

    it('R-OCI-031 Details shows the digest, media type, artifact type and size of the tag', async () => {
      const r = await image({ version: '1.1.0', tab: 'details' });
      const p = pairs(r);
      expect(p.some((x) => x.startsWith('Digest sha256:') && x.includes('a4d64'))).toBe(true);
      expect(p).toEqual(
        expect.arrayContaining([
          'Media type application/vnd.oci.image.manifest.v1+json',
          'Artifact type application/vnd.oci.image.config.v1+json',
          'Size 30.0 MiB',
        ]),
      );
      expect([...r.root.querySelectorAll('.version-tabs h2')].map((h) => text(h))).toEqual(['Image', 'Repositories']);
      await expectAccessible(r.root);
    });

    it('R-UI-110 an image copied into a repository reads Copied, and its repositories head their dates Stored with each row saying how it came', async () => {
      const r = await image({ version: '1.1.0', tab: 'details' }, (fake) => {
        const v = fake.versionList.find((x) => x.format === 'oci' && x.version === '1.1.0')!;
        v.arrivedBy = 'copy';
        v.repositories = [
          { key: 'web/oci-local', class: 'local', publishedAt: '2026-11-05T00:00:00.000Z', arrivedBy: 'copy', available: true, badge: false },
          { key: 'web/oci-release', class: 'local', publishedAt: '2026-11-06T00:00:00.000Z', arrivedBy: 'upload', available: true, badge: false },
          { key: 'web/oci-remote', class: 'remote', publishedAt: '2026-11-04T00:00:00.000Z', arrivedBy: 'fetch', available: true, badge: false },
        ];
      });
      expect(text(r.root.querySelector('.version-facts')!)).toContain('Copied');
      const table = [...r.root.querySelectorAll('.version-tabs table')].find((t) => text(t.querySelector('caption')!) === 'Repositories that hold this version')!;
      expect([...table.querySelectorAll('thead th')].map((th) => text(th))).toContain('Stored');
      expect([...table.querySelectorAll('[data-testid="repository-arrival"]')].map((e) => text(e))).toEqual(['Copied', 'Pushed', 'Fetched']);
      await expectAccessible(r.root);
    });

    it('R-UI-110 an image every repository got the same way heads the dates with that word and repeats it on no row', async () => {
      const r = await image({ version: '1.1.0', tab: 'details' });
      const table = [...r.root.querySelectorAll('.version-tabs table')].find((t) => text(t.querySelector('caption')!) === 'Repositories that hold this version')!;
      expect([...table.querySelectorAll('thead th')].map((th) => text(th))).toContain('Pushed');
      expect(table.querySelector('[data-testid="repository-arrival"]')).toBeNull();
      expect(text(r.root.querySelector('.version-facts')!)).toContain('Pushed');
    });

    it('R-OCI-031 R-UI-283 an index lists its platforms, tells repeated platforms apart by their place, never a digest, and each platform\'s digest stands behind its button, copied whole', async () => {
      const written: string[] = [];
      Object.defineProperty(navigator, 'clipboard', { configurable: true, value: { writeText: async (t: string) => void written.push(t) } });
      const r = await image({ tab: 'details' });
      expect(pairs(r).join('|')).not.toContain('Artifact type');
      expect([...r.root.querySelectorAll('.version-tabs h2')].map((h) => text(h))).toEqual(['Image', 'Platforms', 'Repositories']);
      const platforms = [...r.root.querySelectorAll('.version-tabs table')].find((t) => text(t.querySelector('caption')!) === 'Platforms of this image index')!;
      const headers = [...platforms.querySelectorAll('tbody th')].map((th) => text(th).replace(' fingerprint', '').replace('fingerprint', ''));
      expect(headers).toHaveLength(5);
      expect(headers[0]).toBe('linux/amd64');
      // The place that tells two apart is read by a screen reader only, and names their buttons; no digest names a row (R-UI-283).
      expect(headers.slice(2)).toEqual(['unknown/unknown (1 of 2)', 'unknown/unknown (2 of 2)', 'No platform']);
      expect(platforms.textContent).not.toMatch(/sha256:/);
      expect([...platforms.querySelectorAll<HTMLButtonElement>('tbody th quader-hash-details button')].map(nameOf).slice(2)).toEqual([
        'Checksums of unknown/unknown (1 of 2)',
        'Checksums of unknown/unknown (2 of 2)',
        'Checksums of No platform',
      ]);
      expect([...platforms.querySelectorAll('thead th')].map((th) => text(th))).toEqual(['Platform', 'Media type', 'Size']);
      expect(copyButtons(r).map(nameOf)[0]).toBe('Copy digest');
      const arm = [...platforms.querySelectorAll<HTMLButtonElement>('tbody th quader-hash-details button')].find((b) => nameOf(b) === 'Checksums of linux/arm64')!;
      arm.focus();
      await settle(r.fixture);
      const card = document.querySelector('quader-detail-popover-panel')!;
      const copy = card.querySelector<HTMLButtonElement>('quader-copy-button button')!;
      expect(nameOf(copy)).toBe('Copy digest of linux/arm64');
      copy.click();
      await settle(r.fixture);
      expect(written).toEqual(['sha256:' + 'a4c64'.padEnd(64, 'f')]);
      arm.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
      await settle(r.fixture);
    });

    it('R-OCI-039 R-UI-283 a fact of the package details that is a hash, an image\'s revision, is copied whole by its button; a fact that is none has no button', async () => {
      const revision = '71e0b3a5c2d94f18a6b0e3c7d9f2a4b6c8e0f1a3';
      const r = await image({ tab: 'details' }, (fake) => {
        for (const v of fake.versionList) if (v.format === 'oci') v.metadata = { ...v.metadata, revision, vendor: 'Example Company' };
      });
      const facts = r.root.querySelector('[data-testid="image-facts"]')!;
      const buttons = [...facts.querySelectorAll<HTMLButtonElement>('quader-copy-button button')];
      expect(buttons.map((b) => b.getAttribute('aria-label'))).toEqual(['Copy Revision']);
      const written: string[] = [];
      Object.defineProperty(navigator, 'clipboard', { configurable: true, value: { writeText: async (t: string) => void written.push(t) } });
      buttons[0]!.click();
      await settle(r.fixture);
      expect(written).toEqual([revision]);
    });

    it('R-OCI-031 members of the wrong type are skipped: a child without a digest is not listed, a size that is no number is a dash', async () => {
      const odd = await image({ tab: 'details' }, (fake) => {
        for (const v of fake.versionList) {
          if (v.format === 'oci') {
            v.metadata = {
              digest: 'sha256:' + 'a'.repeat(64),
              size: 'big',
              platforms: ['x', { platform: 'linux/riscv64', size: 1 }, { platform: 'linux/amd64', digest: 'sha256:' + 'b'.repeat(64), size: 'n' }],
            };
          }
        }
      });
      // A size that is no number is one that is not known (R-API-080): the shared no-value, never a number.
      expect(pairs(odd).find((p) => p.startsWith('Size'))).toBe('Size –None');
      const platforms = [...odd.root.querySelectorAll('.version-tabs table')].find((t) => text(t.querySelector('caption')!) === 'Platforms of this image index')!;
      expect([...platforms.querySelectorAll('tbody tr')].map((tr) => text(tr.children[0]!).replace(/\s*fingerprint$/, ''))).toEqual(['linux/amd64']);
      expect(text(platforms.querySelector('tbody tr')!.children[2]!)).toBe('–None');
    });

    it('R-API-080 an index of a remote counts the platforms fetched so far, and the others say they are not fetched', async () => {
      const r = await image({ tab: 'details' }, (fake) => {
        for (const v of fake.versionList) {
          if (v.format === 'oci') {
            v.sizeBytes = 31_457_280;
            v.sizePartial = true;
            v.metadata = {
              digest: 'sha256:' + 'a'.repeat(64),
              mediaType: 'application/vnd.oci.image.index.v1+json',
              size: 31_457_280,
              sizePartial: true,
              platforms: [
                { platform: 'linux/amd64', digest: 'sha256:' + 'b'.repeat(64), stored: true, mediaType: 'application/vnd.oci.image.manifest.v1+json', size: 31_457_280 },
                { platform: 'linux/arm64', digest: 'sha256:' + 'c'.repeat(64), stored: false },
              ],
            };
          }
        }
      });
      // In the line of facts the size says what it is by its sentence (R-UI-300), "at least" in it.
      expect(text(r.root.querySelector('.facts-line')!)).toContain('≥ 30.0 MiB');
      const figure = r.root.querySelector<HTMLElement>('.facts-line quader-version-size .figure')!;
      expect(document.getElementById(figure.getAttribute('aria-describedby')!)?.textContent).toContain('Size of this version: at least 30.0');
      expect(text(r.root.querySelector('.facts-line')!)).not.toContain('Size not known');
      expect(pairs(r)).toContain('Size ≥ at least 30.0 MiB');
      const platforms = [...r.root.querySelectorAll('.version-tabs table')].find((t) => text(t.querySelector('caption')!) === 'Platforms of this image index')!;
      const cells = [...platforms.querySelectorAll('tbody tr')].map((tr) => [...tr.children].map((c) => text(c)));
      expect(cells[0]?.[2]).toBe('30.0 MiB');
      expect(cells[1]?.[1]).toBe('–None');
      expect(cells[1]?.[2]).toBe('Not fetched');
      // Every platform is listed, so nothing says how many are.
      expect(r.root.querySelector('[data-testid="platforms-shown"]')).toBeNull();
      await expectAccessible(r.root);
    });

    it('R-OCI-031 an index of more platforms than the page lists says under them how many it shows', async () => {
      const r = await image({ tab: 'details' }, (fake) => {
        for (const v of fake.versionList) {
          if (v.format === 'oci') {
            v.metadata = {
              digest: 'sha256:' + 'a'.repeat(64),
              mediaType: 'application/vnd.oci.image.index.v1+json',
              platforms: [
                { platform: 'linux/amd64', digest: 'sha256:' + 'b'.repeat(64), stored: true, mediaType: 'application/vnd.oci.image.manifest.v1+json', size: 1 },
                { platform: 'linux/arm64', digest: 'sha256:' + 'c'.repeat(64), stored: false },
              ],
              platformsMore: 1238,
              platformsStored: 7,
            };
          }
        }
      });
      expect(text(r.root.querySelector('[data-testid="platforms-shown"]')!)).toBe('2 of 1,240 platforms are shown.');
    });
  });

  describe('Debian', () => {
    const deb = (inputs: Record<string, unknown> = {}, setup?: (fake: FakePackagesApi) => void) =>
      open({ format: 'deb', version: '2.10-3', ...inputs }, (fake) => {
        debFixture(fake);
        setup?.(fake);
      }, 'hello');
    const facts = (r: Opened) =>
      Object.fromEntries([...r.root.querySelectorAll('[data-testid="deb-facts"] dt')].map((dt) => [text(dt), text(dt.nextElementSibling!)]));

    it('R-DEB-030 Details lists the architectures, the suites and components and the control fields of the version', async () => {
      const r = await deb({ tab: 'details' });
      expect(facts(r)).toEqual({
        Architectures: 'amd64, arm64',
        'Suites and components': 'stable/main',
        Maintainer: 'Jane Maintainer <jane@example.com>',
        Section: 'devel',
        Priority: 'optional',
        'Installed size': '280.0 KiB',
        'Multi-Arch': 'foreign',
        'Source package': 'hello (2.10-3)',
      });
      // The source package lists its binaries: the package list filtered by it (Q-DEB-142).
      const source = r.root.querySelector<HTMLAnchorElement>('[data-testid="deb-facts"] dd a');
      expect(source?.getAttribute('href')).toContain('keyword=hello');
      expect([...r.root.querySelectorAll<HTMLAnchorElement>('quader-version-links a[target="_blank"]')].map((a) => a.href)).toContain(
        'https://www.gnu.org/software/hello/',
      );
      await expectAccessible(r.root);
    });

    it('R-DEB-030 fields a version lacks are left out', async () => {
      const bare = await deb({ tab: 'details', version: '2.9-1' });
      expect(Object.keys(facts(bare))).toEqual(['Architectures', 'Suites and components']);
    });

    it('R-DEB-038 Details shows the long description, and the relations as lists whose held names link to their package', async () => {
      const r = await deb({ tab: 'details' }, (fake) => {
        fake.packages.push({ ...fake.packages.find((p) => p.format === 'deb')!, id: 'pkg_libc6', name: 'libc6' });
      });
      const details = r.root.querySelector('.version-tabs')!;
      expect(text(details.querySelector('.long-description')!)).toContain('friendly greeting');
      expect(details.querySelector('.deb-verbatim')?.textContent).toBe(' * a greeting\n * a farewell');
      const lines = [...details.querySelectorAll('quader-dependency-list li')].map((li) => text(li));
      expect(lines).toEqual(['libc6 >= 2.34', 'python3:any or python3-minimal', 'hello-doc', 'greeter = 2.10']);
      expect([...details.querySelectorAll<HTMLAnchorElement>('quader-dependency-list a')].map((a) => text(a))).toEqual(['libc6']);
      // A field the server could not parse is its text.
      expect(text(details.querySelector('.dependency-text')!)).toBe('hello-old [amd64');
      await expectAccessible(r.root);
    });

    it('R-UI-221 a relation links only to a package a repository of the version holds: APT finds no other one there', async () => {
      const deb2 = (p: string, name: string, repositories: string[]) => ({ ...DEB_PACKAGE, id: `pkg_${p}`, name, repositories });
      let fake!: FakePackagesApi;
      const r = await deb({ tab: 'details' }, (f) => {
        fake = f;
        // libc6 and python3-minimal lie in deb-local, which holds the version; hello-doc only in a repository APT does not read here.
        f.packages.push(deb2('libc6', 'libc6', ['web/deb-local']), deb2('py', 'python3-minimal', ['web/deb-local']));
        f.packages.push(deb2('doc', 'hello-doc', ['web/deb-elsewhere']));
      });
      const list = r.root.querySelector('quader-dependency-list')!;
      expect([...list.querySelectorAll<HTMLAnchorElement>('a')].map((a) => text(a))).toEqual(['libc6', 'python3-minimal']);
      const lines = [...list.querySelectorAll('li')];
      // The alternative with one of each: python3 is text, python3-minimal its link.
      expect(lines[1]!.querySelector('a')?.getAttribute('href')).toContain('python3-minimal');
      expect(text(lines[1]!)).toBe('python3:any or python3-minimal');
      // hello-doc is held elsewhere, so it is text.
      expect(lines[2]!.querySelector('a')).toBeNull();
      // One read for every name, in the repositories that hold the version.
      const reads = fake.listFilters.filter((f) => f.name !== undefined);
      expect(reads).toEqual([
        { format: ['deb'], repository: ['web/deb-local'], name: ['libc6', 'python3', 'python3-minimal', 'hello-doc', 'greeter'] },
      ]);
      await expectAccessible(r.root);
    });

    it('R-DEB-039 the changelog is a tab of text, the copyright a closed fold, the files a filtered list under the package files', async () => {
      const r = await deb({ tab: 'changelog' });
      expect(tabLabels(r)).toContain('Changelog');
      expect(r.root.querySelector('[data-testid="deb-changelog"]')?.textContent).toContain('* Rebuild.');
      expect(text(r.root.querySelector('quader-deb-changelog')!)).toContain('newest entries');
      // No markup of the text becomes an element.
      expect(r.root.querySelector('[data-testid="deb-changelog"] a')).toBeNull();

      await set(r, { tab: 'files' });
      const rows = () => [...r.root.querySelectorAll('quader-deb-files tbody tr')].map((tr) => text(tr));
      expect(rows()[1]).toContain('/usr/bin/hi');
      expect(rows()[1]).toContain('link to hello');
      const filter = r.root.querySelector<HTMLInputElement>('quader-deb-files input[type="search"]')!;
      // The filter asks after the search fields' pause, not before: stepped 1 ms short, then on time.
      const step = steppedClock(r.fixture);
      filter.value = 'changelog';
      filter.dispatchEvent(new Event('input'));
      await step(SEARCH_DEBOUNCE_MS - 1);
      expect(r.fake.contentsCalls.filter((c) => c.includes('?q=changelog'))).toEqual([]);
      expect(rows()).toHaveLength(3);
      await step(1);
      expect(r.fake.contentsCalls.filter((c) => c.includes('?q=changelog'))).toHaveLength(1);
      vi.useRealTimers();
      await settle(r.fixture);
      expect(rows()).toHaveLength(1);
      expect(text(r.root.querySelector('.deb-files-count')!)).toBe('1 of 3 files matches');
      // A page of the file list is read without the two texts, which the page's own first read has.
      const id = `${DEB_PACKAGE.id}@2.10-3`;
      expect(r.fake.contentsCalls.filter((c) => c.startsWith(id))).toEqual([id, `${id}?q=changelog&texts=false`]);

      await set(r, { tab: 'details' });
      const fold = r.root.querySelector('.deb-copyright-fold button')!;
      expect(fold.getAttribute('aria-expanded')).toBe('false');
      expect(r.root.querySelector('[data-testid="deb-copyright"]')?.textContent).toContain('copyright-format/1.0/');
      await expectAccessible(r.root);
    });

    it('R-BAS-106 a Bastion names the architecture whose files it lists and those it holds no list of', async () => {
      const lists = async (named: readonly string[] | undefined, every: boolean): Promise<string | null> => {
        const r = await deb({ tab: 'files' }, (fake) => {
          Object.defineProperty(fake, 'filesOfEveryArchitecture', { value: every });
          const c = [...fake.contentsFixtures.values()][0]!;
          c.architectures = every ? ['amd64', 'arm64'] : ['amd64'];
          fake.versionList = fake.versionList.map((v) => ({ ...v, metadata: { ...v.metadata, architectures: named } }));
        });
        expect(r.root.querySelector('.deb-files-arch') !== null).toBe(every);
        const line = r.root.querySelector('[data-testid="deb-files-one-architecture"]');
        return line && text(line);
      };
      expect(await lists(['amd64', 'arm64', 'armhf'], false)).toBe(
        'Files of the amd64 package. The lists of the other architectures (arm64, armhf) are not held here.',
      );
      expect(await lists(['amd64', 'arm64'], false)).toBe('Files of the amd64 package. The list of the other architecture (arm64) is not held here.');
      expect(await lists(['amd64'], false)).toBeNull();
      expect(await lists(undefined, false)).toBeNull();
      // The main installation offers each.
      expect(await lists(['amd64', 'arm64', 'armhf'], true)).toBeNull();
    });

    it('R-BAS-107 a mark in the changelog or the copyright file is counted above the text', async () => {
      const marked = await deb({ tab: 'changelog' }, (fake) => {
        const c = [...fake.contentsFixtures.values()][0]!;
        c.changelog = { ...c.changelog!, masked: 1 };
        c.copyright = { ...c.copyright!, masked: 2 };
      });
      expect(text(marked.root.querySelector('quader-deb-changelog [data-testid="masked-note"]')!)).toBe('1 internal address was replaced by [internal address].');
      await set(marked, { tab: 'details' });
      expect(text(marked.root.querySelector('quader-deb-copyright [data-testid="masked-note"]')!)).toBe('2 internal addresses were replaced by [internal address].');
      expect((await deb({ tab: 'changelog' })).root.querySelector('[data-testid="masked-note"]')).toBeNull();
    });

    it("R-BAS-107 the marks in an RPM version's changelog are counted above its entries", async () => {
      const entry = (more: object) => ({ author: 'Ada <ada@example.org> - 1.0-1', date: '2026-01-02T00:00:00Z', text: '- See [internal address].', ...more });
      const r = await open({ format: 'rpm', version: '2.10-3', tab: 'details' }, (fake) => {
        debFixture(fake);
        fake.packages.find((p) => p.id === DEB_PACKAGE.id)!.format = 'rpm';
        const metadata = { changelog: [entry({ masked: 1 }), entry({ masked: 2 }), entry({})] };
        fake.versionList = fake.versionList.map((v) => (v.packageId === DEB_PACKAGE.id ? { ...v, format: 'rpm', metadata } : v));
      }, 'hello');
      expect(text(r.root.querySelector('[data-testid="masked-note"]')!)).toBe('3 internal addresses were replaced by [internal address].');
    });

    it('R-DEB-3980 the scripts that run as root are named under the links, and their text is a closed row of Details', async () => {
      const r = await deb({ tab: 'details' });
      expect(text(r.root.querySelector('[data-testid="runs-maintainer-scripts"]')!)).toBe(
        'terminalRuns scripts of the package as root when it is installed or upgraded: postinst',
      );
      const row = r.root.querySelector('quader-package-scripts .script button')!;
      expect(text(row)).toContain('Maintainer script postinst');
      expect(row.getAttribute('aria-expanded')).toBe('false');
      expect(r.root.querySelector('[data-testid="package-script-postinst"]')?.textContent).toBe('#!/bin/sh\nset -e\nupdate-greeting --install\n');
      await expectAccessible(r.root);

      // Not read yet: no note, no "none".
      const pending = await deb({ tab: 'details', version: '2.9-1' });
      expect(pending.root.querySelector('[data-testid="runs-maintainer-scripts"]')).toBeNull();
      expect(facts(pending)['Maintainer scripts']).toBeUndefined();
      expect(text(pending.root.querySelector('quader-package-scripts')!)).toContain('The scripts of this file are being read.');
    });

    it('R-DEB-039 the characters left out of the changelog and the copyright file are counted above the text', async () => {
      const counted = await deb({ tab: 'changelog' }, (fake) => {
        const c = [...fake.contentsFixtures.values()][0]!;
        c.changelog = { ...c.changelog!, bidi: 2 };
        c.copyright = { ...c.copyright!, bidi: 1 };
      });
      const note = (r: Opened, view: string) => r.root.querySelector(`${view} [role="note"]`);
      expect(text(note(counted, 'quader-deb-changelog')!)).toContain('2 characters that change the reading direction were left out. The text is shown in the order of its bytes.');
      await expectAccessible(counted.root);
      await set(counted, { tab: 'details' });
      expect(text(note(counted, 'quader-deb-copyright')!)).toContain('1 character that changes the reading direction was left out. The text is shown in the order of its bytes.');
      // "In the order of its bytes" in every language: the text has a direction of its own.
      expect(counted.root.querySelector('[data-testid="deb-copyright"]')?.getAttribute('dir')).toBe('ltr');
      const none = await deb({ tab: 'changelog' });
      expect(note(none, 'quader-deb-changelog')).toBeNull();
      expect(none.root.querySelector('[data-testid="deb-changelog"]')?.getAttribute('dir')).toBe('ltr');
    });

    it('R-DEB-039 a file whose name lost such a character says so on its row, and two of one shown name are two rows', async () => {
      const r = await deb({ tab: 'files' }, (fake) => {
        const c = [...fake.contentsFixtures.values()][0]!;
        c.files = { ...c.files!, items: [...c.files!.items, { path: '/usr/bin/hello', size: 12, kind: 'file', altered: true }] };
      });
      const rows = [...r.root.querySelectorAll('quader-deb-files tbody tr')];
      expect(rows.map((tr) => tr.querySelector('[data-testid="deb-path-altered"]') !== null)).toEqual([false, false, false, true]);
      const mark = rows[3]!.querySelector('[data-testid="deb-path-altered"]')!;
      expect(text(mark)).toContain('Characters left out');
      expect(document.getElementById(mark.getAttribute('aria-describedby')!)?.textContent).toContain('change the reading direction');
      await expectAccessible(r.root);
    });

    it('R-DEB-3980 R-UI-213 the names appear once the file is read, and a version whose scripts stay unknown is read once more, not for ever', async () => {
      vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
      try {
        const r = await deb({ tab: 'files', version: '2.9-1' });
        const id = `${DEB_PACKAGE.id}@2.9-1`;
        const tick = async (ms: number) => {
          vi.advanceTimersByTime(ms);
          await settle(r.fixture);
        };
        const reads = () => r.fake.contentsCalls.filter((c) => c === id).length;
        r.fake.contentsFixtures.set(id, { state: 'available', repository: 'web/deb-local', architecture: 'amd64', architectures: ['amd64'] });
        await tick(LIVE_FAST_MS);
        // The version's answer was on its way before the file was read: it is read again, and says what it says.
        await tick(LIVE_FAST_MS);
        const settled = reads();
        await tick(LIVE_FAST_MS * 3);
        expect(reads()).toBe(settled);
        expect(r.root.querySelector('[data-testid="runs-maintainer-scripts"]')).toBeNull();

        const named = await deb({ tab: 'files', version: '2.9-1' });
        const v = named.fake.versionList.find((x) => x.version === '2.9-1')!;
        named.fake.contentsFixtures.set(id, { state: 'available', repository: 'web/deb-local', architecture: 'amd64', architectures: ['amd64'] });
        v.runs = [{ kind: 'maintainer-scripts', names: ['postinst'] }];
        vi.advanceTimersByTime(LIVE_FAST_MS);
        await settle(named.fixture);
        expect(text(named.root.querySelector('[data-testid="runs-maintainer-scripts"]')!)).toContain('postinst');
        // The texts are read once Details is opened.
        expect(named.fake.scriptCalls).toEqual([]);
      } finally {
        vi.useRealTimers();
      }
    });

    it('R-DEB-039 a version Quader has not read yet says so, and one it could not read says why in its own words', async () => {
      const pending = await deb({ tab: 'changelog', version: '2.9-1' });
      expect(text(pending.root.querySelector('quader-deb-changelog')!)).toContain('Quader is reading the package file');
      const refused = await deb({ tab: 'changelog' }, (fake) => {
        fake.contentsFixtures.set('pkg_01JBQ9DEBDEB@2.10-3', {
          state: 'unavailable',
          reason: 'too_large',
          detail: 'The data archive crosses a bound of the reading: the content is larger than 2147483648 bytes',
          repository: 'web/deb-local',
          architecture: 'amd64',
          architectures: ['amd64'],
        });
      });
      expect(text(refused.root.querySelector('quader-deb-changelog .deb-note')!)).toContain('larger than Quader reads');
      expect(refused.root.querySelector('quader-deb-changelog quader-technical-details')).not.toBeNull();
    });
    it('R-DEB-039 a package whose documentation is another package\'s links that package when the reader may read it, else names it', async () => {
      const linked = (fake: FakePackagesApi) =>
        fake.contentsFixtures.set('pkg_01JBQ9DEBDEB@2.10-3', {
          state: 'available',
          docLink: 'libc6',
          repository: 'web/deb-local',
          architecture: 'amd64',
          architectures: ['amd64'],
        });
      const held = await deb({ tab: 'changelog' }, (fake) => {
        linked(fake);
        fake.packages.push({ ...fake.packages.find((p) => p.format === 'deb')!, id: 'pkg_libc6', name: 'libc6' });
      });
      const link = held.root.querySelector<HTMLAnchorElement>('quader-deb-changelog a');
      expect(text(link!)).toBe('libc6');
      expect(link!.getAttribute('href')).toContain('libc6');
      await expectAccessible(held.root);
      const unknown = await deb({ tab: 'changelog' }, linked);
      expect(unknown.root.querySelector('quader-deb-changelog a')).toBeNull();
      expect(text(unknown.root.querySelector('quader-deb-changelog')!)).toContain('documentation is that of libc6');
    });
  });

  describe('RPM', () => {
    const versionOf = (fake: FakePackagesApi) => fake.versionList.find((v) => v.packageId === DEB_PACKAGE.id && v.version === '2.10-3')!;
    const rpm = (runs: PackageVersion['runs'], metadata: Record<string, unknown>, scripts?: Partial<PackageVersionScripts>) =>
      open({ format: 'rpm', version: '2.10-3', tab: 'details' }, (fake) => {
        debFixture(fake);
        fake.packages.find((p) => p.id === DEB_PACKAGE.id)!.format = 'rpm';
        fake.versionList = fake.versionList.map((v) => (v.packageId === DEB_PACKAGE.id ? { ...v, format: 'rpm', runs, metadata } : v));
        const id = `${DEB_PACKAGE.id}@2.10-3`;
        fake.scriptFixtures.set(id, { ...fake.scriptFixtures.get(id)!, ...scripts });
      }, 'hello');
    const facts = (r: Opened) => [...r.root.querySelectorAll('dl dt')].map((dt) => `${text(dt)}: ${text(dt.nextElementSibling!)}`);

    it('R-RPM-8530 the scriptlets that run as root are named under the links, and each is a closed row of Details', async () => {
      const items = ['%post', '%triggerin -- systemd'].map((name) => ({ name, interpreter: '/bin/sh', kind: 'text' as const, size: 5, lines: 1, bidi: 0, controls: 0, text: 'true\n' }));
      const r = await rpm([{ kind: 'scriptlets', names: ['%post', '%triggerin'] }], { describedArch: 'x86_64' }, { items });
      expect(text(r.root.querySelector('[data-testid="runs-scriptlets"]')!)).toBe(
        'terminalRuns scripts of the package as root when it is installed, upgraded or removed: %post, %triggerin',
      );
      const rows = [...r.root.querySelectorAll('quader-package-scripts .script button[aria-expanded]')];
      expect(rows.map((b) => [text(b).replace('chevron_right', ''), b.getAttribute('aria-expanded')])).toEqual([
        ['Scriptlet %post', 'false'],
        ['Scriptlet %triggerin -- systemd', 'false'],
      ]);
      expect(facts(r)).not.toContain('Scriptlets: none');
      await expectAccessible(r.root);
    });

    it('R-RPM-8530 a version without a scriptlet says so once its header is read, and a header that could not be read is said', async () => {
      const none = await rpm([], { describedArch: 'x86_64' });
      expect(facts(none)).toContain('Scriptlets: none');
      expect(text(none.root.querySelector('quader-package-scripts')!)).toBe('');
      expect(none.fake.scriptCalls).toEqual([]);
      const unread = await rpm(undefined, { describedArch: 'x86_64' }, { state: 'unread', items: [] });
      expect(facts(unread)).not.toContain('Scriptlets: none');
      expect(text(unread.root.querySelector('quader-package-scripts')!)).toContain('The scripts of this file could not be read.');
    });

    it('R-RPM-8530 R-UI-213 a cached version whose header is not read yet is read again until it is', async () => {
      vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
      try {
        const r = await rpm(undefined, {}, { state: 'pending', items: [] });
        expect(text(r.root.querySelector('quader-package-scripts')!)).toContain('The scripts of this file are being read.');
        Object.assign(versionOf(r.fake), { runs: [{ kind: 'scriptlets', names: ['%post'] }], metadata: { describedArch: 'x86_64' } });
        vi.advanceTimersByTime(LIVE_FAST_MS);
        await settle(r.fixture);
        expect(text(r.root.querySelector('[data-testid="runs-scriptlets"]')!)).toContain('%post');
      } finally {
        vi.useRealTimers();
      }
    });
  });

  describe('PyPI', () => {
    it('R-PYPI-021 the files say the Python and the platform of each wheel in words, the tags and the SHA-256 in the row\'s details', async () => {
      const r = await open({ format: 'pypi', version: '2.1.0', tab: 'files' }, pypiFixture, 'acme-client');
      expect([...r.root.querySelectorAll('.pypi-files thead th')].map((th) => text(th).replace(/info$/, ''))).toEqual(['File', 'Python', 'Platform', 'Uploaded']);
      const rows = [...r.root.querySelectorAll('.pypi-files tbody tr')].map((tr) => [...tr.children].map((c) => text(c)));
      expect(rows.map((row) => row.slice(1, 3))).toEqual([
        ['CPython 3.12', 'Linux (glibc 2.17 or later) x86-64'],
        ['CPython 3.12', 'macOS 11 arm64'],
        ['CPython 3.12', 'Windows x64'],
        ['–None', 'Built when installed'],
      ]);
      expect(rows.map((row) => row[0]!.split(' · ')[0])).toEqual([
        'acme_client-2.1.0-cp312-cp312-manylinux_2_17_x86_64.manylinux2014_x86_64.whlWheel',
        'acme_client-2.1.0-cp312-cp312-macosx_11_0_arm64.whlWheel',
        'acme_client-2.1.0-cp312-cp312-win_amd64.whlWheel',
        'acme_client-2.1.0.tar.gzSource',
      ]);
      // A hash is a detail (R-UI-283): the tags and the SHA-256 behind the checksums button.
      expect(text(r.root.querySelector('.pypi-files')!)).not.toMatch(/[0-9a-f]{12}/);
      r.root.querySelector<HTMLButtonElement>('.pypi-files quader-hash-details button')!.focus();
      await settle(r.fixture);
      const card = text(document.querySelector('quader-detail-popover-panel')!);
      expect(card).toContain('Tagscp312-cp312-manylinux_2_17_x86_64.manylinux2014_x86_64');
      expect(card).toContain('SHA-256');
      const download = r.root.querySelector<HTMLAnchorElement>('.pypi-files a.file-path')!;
      expect(download.getAttribute('href')).toBe('/api/v1/projects/web/repositories/pypi-local/content/packages/acme-client/acme_client-2.1.0-cp312-cp312-manylinux_2_17_x86_64.manylinux2014_x86_64.whl');
      await expectAccessible(r.root);
    });

    it('R-PYPI-030 a file\'s attestation stands as its badge in the column Signature; a file without one shows no value', async () => {
      const r = await open(
        { format: 'pypi', version: '2.1.0', tab: 'files' },
        (fake) => {
          pypiFixture(fake);
          const v = fake.versionList[fake.versionList.length - 1]!;
          const states = ['verified_public', null, null, 'invalid'] as const;
          v.files = v.files.map((f, i) => (states[i] ? { ...f, signatures: { state: states[i]!, stale: false } } : { ...f, signatures: { state: 'none', stale: false } }));
        },
        'acme-client',
      );
      expect([...r.root.querySelectorAll('.pypi-files thead th')].map((th) => text(th).replace(/info$/, ''))).toEqual(['File', 'Python', 'Platform', 'Uploaded', 'Signature']);
      const cells = [...r.root.querySelectorAll('.pypi-files tbody tr')].map((tr) => text(tr.lastElementChild!));
      expect(cells).toEqual(['gpp_goodVerified · public', '–None', '–None', 'gpp_badInvalid signature']);
    });

    it('R-PYPI-021 the details show Requires Python, the author, the extras, the Requires-Dist as written and the project links', async () => {
      const r = await open({ format: 'pypi', version: '2.1.0', tab: 'details' }, pypiFixture, 'acme-client');
      const facts = Object.fromEntries([...r.root.querySelectorAll('[data-testid="pypi-facts"] dt')].map((dt) => [text(dt), text(dt.nextElementSibling!)]));
      expect(facts).toEqual({ 'Requires Python': '>=3.9', Author: 'Acme Developers', Extras: 'yaml' });
      expect([...r.root.querySelectorAll('quader-dependency-list li')].map((li) => text(li))).toEqual(['requests >=2.31', 'PyYAML >=6.0; extra == "yaml"']);
      const source = [...r.root.querySelectorAll<HTMLAnchorElement>('quader-version-links a')].find((a) => a.href === 'https://git.example.com/acme/client')!;
      expect(text(source)).toContain('Source');
    });
  });

  describe('Terraform', () => {
    it('R-TF-013 R-UI-283 a provider version shows its protocols and key ID among the package details and its platforms, the hashes a lock file records behind each zip\'s checksums button, each copied whole', async () => {
      const written: string[] = [];
      Object.defineProperty(navigator, 'clipboard', { configurable: true, value: { writeText: async (t: string) => void written.push(t) } });
      const r = await open({ format: 'terraform', version: '0.3.0', tab: 'details' }, terraformProviderFixture, 'acme/inventory');
      expect([...r.root.querySelectorAll('.version-tabs h2')].map((h) => text(h))).toEqual(['Package details', 'Platforms', 'Repositories']);
      const facts = Object.fromEntries([...r.root.querySelectorAll('[data-testid="terraform-facts"] dt')].map((dt) => [text(dt), text(dt.nextElementSibling!)]));
      expect(facts).toEqual({ 'Plugin protocols': '6.0', 'Signed by key ID': '13A145FFB4E19BB6' });
      const table = r.root.querySelector('[data-testid="terraform-platforms"] table')!;
      expect(text(table.querySelector('caption')!)).toBe('Platforms of this provider version');
      // A hash is a detail (R-UI-283): no column of hashes; the zip's checksums button opens zh: and h1: whole with their copy actions.
      expect([...table.querySelectorAll('thead th')].map((th) => text(th))).toEqual(['Platform', 'File']);
      expect(text(table.querySelector('tbody')!)).not.toMatch(/[0-9a-f]{12}/);
      const rows = [...table.querySelectorAll('tbody tr')].map((tr) => [...tr.children].map((c) => text(c).replace('fingerprint', '')));
      expect(rows).toEqual([
        ['linux_amd64', 'terraform-provider-inventory_0.3.0_linux_amd64.zip'],
        ['darwin_arm64', 'terraform-provider-inventory_0.3.0_darwin_arm64.zip'],
      ]);
      const checksums = table.querySelector<HTMLButtonElement>('quader-hash-details button')!;
      expect(checksums.getAttribute('aria-label')).toBe('Checksums of terraform-provider-inventory_0.3.0_linux_amd64.zip');
      checksums.focus();
      await settle(r.fixture);
      const card = document.querySelector('quader-detail-popover-panel')!;
      expect(text(card)).toContain('zh:zh:' + '1'.padStart(64, '0'));
      const copy = [...card.querySelectorAll<HTMLButtonElement>('quader-copy-button button')];
      expect(copy.map((b) => b.getAttribute('aria-label'))).toEqual(['Copy zh: hash', 'Copy h1: hash']);
      copy[0]!.click();
      await settle(r.fixture);
      expect(written).toEqual(['zh:' + '1'.padStart(64, '0')]);
      checksums.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
      await settle(r.fixture);
      await expectAccessible(r.root);
    });
  });

  describe('Terraform provider documentation', () => {
    const groupsOf = (r: Opened) =>
      [...r.root.querySelectorAll('[data-testid="tfdocs-index"] .tfdocs-group')].map((g) => ({
        heading: text(g.querySelector('h3')!),
        subcategories: [...g.querySelectorAll('h4')].map((h) => text(h)),
        entries: [...g.querySelectorAll('a')].map((a) => text(a)),
      }));

    it('R-TF-023 a provider version with documentation opens on its index: the overview, then each kind by subcategory', async () => {
      const r = await open({ format: 'terraform', version: '0.3.0' }, (fake) => terraformProviderDocsFixture(fake), 'acme/inventory');
      expect(tabLabels(r)[0]).toBe('Documentation');
      expect(text(r.root.querySelector('.tfdocs-overview a')!)).toContain('Overview');
      expect(groupsOf(r)).toEqual([
        { heading: 'Guides 1', subcategories: [], entries: ['Getting started'] },
        { heading: 'Resources 3', subcategories: ['Items', 'Storage'], entries: ['inventory_tag', 'inventory_item', 'inventory_shelf'] },
        { heading: 'Data sources 1', subcategories: ['Items'], entries: ['inventory_item'] },
      ]);
      // Short: no filter.
      expect(r.root.querySelector('.tfdocs-filter')).toBeNull();
      const link = r.root.querySelector<HTMLAnchorElement>('[data-doc="resources/item"]')!;
      expect(link.getAttribute('href')).toContain('doc=resources%2Fitem');
      await expectAccessible(r.root);
    });

    it('R-TF-023 a page has its own address and shows its kind, subcategory and rendered body', async () => {
      // A page's heading carries the server's anchor, which the sanitizer strips and package-readme.ts puts back (R-UI-008).
      allowSanitizerWarnings();
      const r = await open(
        { format: 'terraform', version: '0.3.0', tab: 'documentation', doc: 'resources/item' },
        (fake) => terraformProviderDocsFixture(fake),
        'acme/inventory',
      );
      const page = r.root.querySelector('[data-testid="tfdocs-page"]')!;
      expect(text(page.querySelector('.tfdocs-kind')!)).toBe('Resources Items');
      // The page names itself in its first line: the header repeats neither its name nor its description.
      expect(page.querySelector('.tfdocs-page-head h2')).toBeNull();
      expect(page.querySelector('.tfdocs-description')).toBeNull();
      expect(text(page.querySelector('.readme')!)).toContain('The page item.');
      expect(r.fake.providerDocCalls).toEqual(['index', 'resources/item']);
      expect(r.root.querySelector('[data-testid="tfdocs-index-link"]')!.getAttribute('href')).not.toContain('doc=');
      await expectAccessible(r.root);
      // A page that starts with its text gets its name in the header.
      await set(r, { doc: 'guides/getting-started' });
      expect(text(r.root.querySelector('.tfdocs-page-head h2')!)).toBe('Getting started');
      await expectAccessible(r.root);
      // A value that names no page shows the index and reads no page.
      await set(r, { doc: 'resources/nope' });
      expect(r.root.querySelector('[data-testid="tfdocs-index"]')).not.toBeNull();
      expect(r.fake.providerDocCalls).toEqual(['index', 'resources/item', 'guides/getting-started']);
    });

    it('R-TF-023 a long index is filtered by name, and a filter that matches nothing says so', async () => {
      const r = await open(
        { format: 'terraform', version: '0.3.0', tab: 'documentation' },
        (fake) => terraformProviderDocsFixture(fake, 20),
        'acme/inventory',
      );
      const input = r.root.querySelector<HTMLInputElement>('.tfdocs-filter input')!;
      input.value = 'shelf';
      input.dispatchEvent(new Event('input'));
      await settle(r.fixture);
      expect(groupsOf(r)).toEqual([{ heading: 'Resources 1', subcategories: ['Storage'], entries: ['inventory_shelf'] }]);
      input.value = 'nothing';
      input.dispatchEvent(new Event('input'));
      await settle(r.fixture);
      expect(text(r.root.querySelector('[data-testid="tfdocs-no-match"] p')!)).toBe('No page matches the filter.');
      await expectAccessible(r.root);
    });

    it('R-TF-024 a set a remote fetched names its licence, and a set fetched in part says how many pages it holds', async () => {
      const r = await open({ format: 'terraform', version: '0.3.0', tab: 'documentation' }, (fake) => terraformProviderDocsFixture(fake, 0, { listed: 9 }), 'acme/inventory');
      expect(text(r.root.querySelector('[data-testid="tfdocs-source"]')!)).toContain('Taken from the upstream registry');
      const license = r.root.querySelector<HTMLAnchorElement>('[data-testid="tfdocs-license"] a')!;
      expect(text(license)).toBe('MPL-2.0');
      expect(license.getAttribute('href')).toBe('https://github.com/acme/terraform-provider-inventory/blob/v0.3.0/LICENSE');
      expect(license.getAttribute('rel')).toBe('noopener noreferrer');
      expect(text(r.root.querySelector('[data-testid="tfdocs-partial"] span:last-child')!)).toBe('Quader holds 6 of the 9 pages the upstream lists for this version.');
      await expectAccessible(r.root);
    });

    it('R-TF-024 R-UI-213 a set fetched in part reads itself again until it is whole, then no more', async () => {
      vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
      try {
        const r = await open({ format: 'terraform', version: '0.3.0', tab: 'documentation' }, (fake) => terraformProviderDocsFixture(fake, 0, { listed: 9 }), 'acme/inventory');
        const reads = () => r.fake.providerDocCalls.filter((c) => c === 'index').length;
        expect(reads()).toBe(1);
        vi.advanceTimersByTime(3_000);
        await settle(r.fixture);
        expect(reads()).toBe(2);
        // The fetch has taken the rest: the notice goes, and the index is not read again by itself.
        const fx = r.fake.providerDocFixtures.get('pkg_01JBQ9TFPROV@0.3.0')!;
        fx.index = { ...fx.index, listed: fx.index.pages };
        vi.advanceTimersByTime(3_000);
        await settle(r.fixture);
        expect(reads()).toBe(3);
        expect(r.root.querySelector('[data-testid="tfdocs-partial"]')).toBeNull();
        vi.advanceTimersByTime(120_000);
        await settle(r.fixture);
        expect(reads()).toBe(3);
      } finally {
        vi.useRealTimers();
      }
    });

    it('R-TF-024 a set whose fetch stopped says it stays incomplete and is not read again by itself', async () => {
      vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
      try {
        const r = await open(
          { format: 'terraform', version: '0.3.0', tab: 'documentation' },
          (fake) => terraformProviderDocsFixture(fake, 0, { listed: 9, stopped: true }),
          'acme/inventory',
        );
        expect(text(r.root.querySelector('[data-testid="tfdocs-stopped"] span:last-child')!)).toBe(
          'This documentation is incomplete and will not be fetched further: Quader holds 6 of the 9 pages the upstream lists.',
        );
        expect(r.root.querySelector('[data-testid="tfdocs-partial"]')).toBeNull();
        const reads = () => r.fake.providerDocCalls.filter((c) => c === 'index').length;
        expect(reads()).toBe(1);
        vi.advanceTimersByTime(120_000);
        await settle(r.fixture);
        expect(reads()).toBe(1);
      } finally {
        vi.useRealTimers();
      }
    });

    it('R-TF-023 a provider version without documentation shows no Documentation tab and asks for none', async () => {
      const r = await open({ format: 'terraform', version: '0.3.0' }, terraformProviderFixture, 'acme/inventory');
      expect(tabLabels(r)).not.toContain('Documentation');
      expect(r.fake.providerDocCalls).toEqual([]);
    });
  });

  describe('Terraform module views', () => {
    const listed = (r: Opened) =>
      [...r.root.querySelectorAll('[data-testid="tfviews-list"] li')].map((li) => [text(li.querySelector('a')!), text(li.querySelector('.tfviews-path')!)]);

    it('R-TF-022 a module version lists its submodules and examples in tabs of their own, each with the path a client writes', async () => {
      const r = await open({ format: 'terraform', version: '1.2.0', tab: 'submodules' }, (fake) => terraformModuleFixture(fake), 'acme/network/aws');
      expect(tabLabels(r)).toEqual(expect.arrayContaining(['README', 'Submodules', 'Examples']));
      expect(listed(r)).toEqual([
        ['subnets', '//modules/subnets'],
        ['vpc', '//modules/vpc'],
      ]);
      expect(r.root.querySelector<HTMLAnchorElement>('[data-path="modules/vpc"] a')!.getAttribute('href')).toContain('doc=modules%2Fvpc');
      // The list reads no view.
      expect(r.fake.moduleViewCalls).toEqual([]);
      await expectAccessible(r.root);
      await set(r, { tab: 'examples' });
      expect(listed(r)).toEqual([['basic', '//examples/basic']]);
    });

    it('R-TF-022 a view has its own address and shows its README; a value that names no view of the tab shows the list', async () => {
      const r = await open(
        { format: 'terraform', version: '1.2.0', tab: 'submodules', doc: 'modules/vpc' },
        (fake) => terraformModuleFixture(fake),
        'acme/network/aws',
      );
      const view = r.root.querySelector('[data-testid="tfviews-view"]')!;
      expect(text(view.querySelector('.tfviews-kind')!)).toBe('Submodule');
      // Its README names it in its first line: the header repeats no name.
      expect(view.querySelector('.tfviews-head h2')).toBeNull();
      expect(text(view.querySelector('.tfviews-source')!)).toBe("Source after the module's address: //modules/vpc");
      expect(text(view.querySelector('.readme')!)).toContain('The module vpc of the network.');
      expect(r.fake.moduleViewCalls).toEqual(['modules/vpc']);
      expect(r.root.querySelector('[data-testid="tfviews-list-link"]')!.getAttribute('href')).not.toContain('doc=');
      await expectAccessible(r.root);
      // An example's path in the tab Submodules is no view of it.
      await set(r, { doc: 'examples/basic' });
      expect(r.root.querySelector('[data-testid="tfviews-list"]')).not.toBeNull();
      expect(r.fake.moduleViewCalls).toEqual(['modules/vpc']);
      // In the tab Examples it is; its README starts with its text, so the header names it.
      await set(r, { tab: 'examples' });
      expect(text(r.root.querySelector('.tfviews-head h2')!)).toBe('basic');
      expect(text(r.root.querySelector('.tfviews-kind')!)).toBe('Example');
      expect(r.fake.moduleViewCalls).toEqual(['modules/vpc', 'examples/basic']);
    });

    it('R-TF-022 a module version shows the inputs and outputs its root declares, and a submodule its own below its README', async () => {
      const r = await open({ format: 'terraform', version: '1.2.0', tab: 'inputs' }, (fake) => terraformModuleFixture(fake), 'acme/network/aws');
      expect(tabLabels(r)).toContain('Inputs');
      expect(text(r.root.querySelector('[data-testid="tfiface-requires"]')!)).toBe('Required version of Terraform and OpenTofu: >= 1.6');
      const cells = (id: string) =>
        [...r.root.querySelectorAll(`[data-testid="${id}"] tbody tr`)].map((tr) => [...tr.children].map((c) => text(c)));
      expect(cells('tfiface-inputs')).toEqual([
        [expect.stringMatching(/^azs\s*The availability zones\.$/), 'list(string)', '["eu-central-1a", "eu-central-1b"]'],
        [expect.stringMatching(/^cidr\s*Required\s*The VPC's address range\.$/), 'string', expect.any(String)],
      ]);
      expect(cells('tfiface-outputs')).toEqual([
        [expect.stringMatching(/^token\s*Sensitive$/), expect.any(String)],
        ['vpc_id', "The VPC's ID."],
      ]);
      expect(text(r.root.querySelector('[data-testid="tfiface-skipped"]')!)).toContain('generated.tf: not valid HCL');
      await expectAccessible(r.root);
      await set(r, { tab: 'submodules', doc: 'modules/vpc' });
      const view = r.root.querySelector('[data-testid="tfviews-view"]')!;
      expect(text(view.querySelector('.readme')!)).toContain('The module vpc of the network.');
      expect(cells('tfiface-inputs')).toEqual([[expect.stringMatching(/^cidr\s*Required$/), 'string', expect.any(String)]]);
      await expectAccessible(r.root);
    });

    it("R-TF-017 a module one remote fetched over HTTP without TLS says so under its facts and names that remote, whichever row the page describes", async () => {
      const mark = (r: Opened) => r.root.querySelector('[data-testid="unencrypted-source"]');
      // Two remotes hold the version: the first, whose row the details describe, fetched it over TLS, the second over HTTP.
      const holders = (marked: boolean) => (fake: FakePackagesApi) => {
        terraformModuleFixture(fake);
        const v = fake.versionList.find((x) => x.name === 'acme/network/aws')!;
        v.repositories = [
          { key: 'infra/tf-tls', class: 'remote', publishedAt: '2026-11-01T00:00:00.000Z', arrivedBy: 'fetch', available: true, badge: false },
          {
            key: 'infra/tf-plain', class: 'remote', publishedAt: '2026-11-02T00:00:00.000Z', arrivedBy: 'fetch', available: true, badge: false,
            ...(marked ? { marks: ['unencryptedSource' as const] } : {}),
          },
        ];
      };
      const plain = await open({ format: 'terraform', version: '1.2.0' }, holders(false), 'acme/network/aws');
      expect(mark(plain)).toBeNull();
      const r = await open({ format: 'terraform', version: '1.2.0' }, holders(true), 'acme/network/aws');
      const note = mark(r)!;
      expect(note.closest('.version-facts')).not.toBeNull();
      expect(text(note.querySelector('.badge.warn')!)).toBe('lock_openFetched unencrypted');
      expect(text(note)).toContain('In infra/tf-plain this version was fetched over HTTP without TLS. Without a checksum in the address of its source');
      expect([...note.querySelectorAll('code')].map((c) => text(c))).toEqual(['infra/tf-plain']);
      await expectAccessible(r.root);
    });

    it('R-TF-022 a module version without submodules or examples shows neither tab', async () => {
      const r = await open({ format: 'terraform', version: '1.2.0' }, (fake) => {
        terraformModuleFixture(fake);
        const v = fake.versionList.find((x) => x.name === 'acme/network/aws')!;
        v.metadata = { kind: 'module' };
      }, 'acme/network/aws');
      expect(tabLabels(r).some((l) => l.startsWith('Submodules') || l.startsWith('Examples'))).toBe(false);
    });
  });

  describe('Ansible Galaxy', () => {
    const collection =(inputs: Record<string, unknown> = {}, setup?: (fake: FakePackagesApi) => void) =>
      open({ format: 'ansible', version: '1.2.0', ...inputs }, (fake) => {
        ansibleFixture(fake);
        setup?.(fake);
      }, 'acme.tools');
    const facts = (r: Opened) =>
      Object.fromEntries([...r.root.querySelectorAll('[data-testid="ansible-facts"] dt')].map((dt) => [text(dt), text(dt.nextElementSibling!)]));

    it('R-ANS-060 a deprecated collection says that every version is, and the menu deprecates the collection', async () => {
      const r = await collection({}, (fake) => {
        for (const v of fake.versionList) if (v.name === 'acme.tools') v.deprecation = { scope: 'package', message: 'Use acme.kit.' };
      });
      expect(text(r.root.querySelector('[data-testid="deprecation-banner"] .deprecation-text')!)).toBe(
        'Deprecated. Every version of this collection is deprecated. Use acme.kit.',
      );
      const plain = await collection();
      plain.root.querySelector<HTMLButtonElement>('[data-testid="version-acts"]')!.click();
      await settle(plain.fixture);
      expect([...document.querySelectorAll('.cdk-overlay-container .menu-item')].map((b) => text(b))).toContain('Deprecate collection');
    });

    it('R-ANS-025 the head\'s Install shows the collection install command of the version under the client\'s name, no strip of one tab, and no error notice', async () => {
      const r = await collection();
      expect((await command(r))?.trim()).toBe('ansible-galaxy collection install acme.tools:1.2.0');
      const panel = commandPanel(r)!;
      expect(panel.querySelector('[role="tablist"]')).toBeNull();
      expect(text(panel.querySelector('.command-client')!)).toBe('ansible-galaxy');
      expect(panel.querySelector('a.setup-link')!.getAttribute('href')).toContain('/setup?client=ansible-galaxy');
      await closeCommand(r);
      expect(r.root.querySelector('quader-error-notice')).toBeNull();
    });

    it('R-ANS-026 Details lists the Ansible versions it needs and the tags as keywords; the licences are the facts of the header', async () => {
      const r = await collection({ tab: 'details' });
      expect(facts(r)).toEqual({ 'Requires Ansible': '>=2.15.0' });
      expect([...r.root.querySelectorAll('quader-package-tags a')].map((a) => text(a))).toEqual(['tools', 'linux']);
      expect(text(r.root.querySelector('.facts-line')!)).toContain('Apache-2.0, MIT');
      expect(text(r.root)).toContain('community.general');
      expect(r.root.querySelector<HTMLAnchorElement>('a[href="https://example.com/acme/tools/issues"]')).not.toBeNull();
      await expectAccessible(r.root);
    });
  });

  describe('Composer', () => {
    // The Ansible fixture's package and versions as a Composer package's: the menu and the banner read the format alone.
    const composer = (setup?: (fake: FakePackagesApi) => void) =>
      open({ format: 'composer', version: '1.2.0' }, (fake) => {
        ansibleFixture(fake);
        for (const p of fake.packages) if (p.name === 'acme.tools') Object.assign(p, { format: 'composer', name: 'acme/billing' });
        for (const v of fake.versionList) if (v.name === 'acme.tools') Object.assign(v, { format: 'composer', name: 'acme/billing', metadata: {} });
        setup?.(fake);
      }, 'acme/billing');
    const menu = async (r: Opened) => {
      r.root.querySelector<HTMLButtonElement>('[data-testid="version-acts"]')!.click();
      await settle(r.fixture);
      return [...document.querySelectorAll('.cdk-overlay-container .menu-item')].map((b) => text(b));
    };

    it('R-COMPOSER-025 an abandoned package says Composer\'s word and its replacement, and the menu marks and unmarks the package', async () => {
      const r = await composer((fake) => {
        for (const v of fake.versionList) if (v.name === 'acme/billing') v.deprecation = { scope: 'package', alternatePackage: { name: 'acme/invoicing', range: '*' } };
      });
      expect(text(r.root.querySelector('[data-testid="deprecation-banner"] .deprecation-text')!)).toBe(
        'Abandoned. Composer warns at every install of this package. Use instead: acme/invoicing',
      );
      await expectAccessible(r.root);
      expect(await menu(r)).toEqual(expect.arrayContaining(['Change abandonment', 'Undo abandonment']));
      const plain = await composer();
      expect(await menu(plain)).toContain('Mark as abandoned');
    });
  });

  describe('pub', () => {
    const held = (key: string, cls: 'local' | 'remote' | 'virtual') =>
      ({ key, class: cls, publishedAt: '2026-12-01T00:00:00.000Z', arrivedBy: cls === 'remote' ? 'fetch' : 'upload', available: true, badge: false }) as const;
    /** The Ansible fixture's package and versions as a pub package's, held by `repositories`; `deploy` the repositories the reader may publish to. */
    const pub = (
      repositories: PackageVersion['repositories'], deploy: readonly string[] = ['web/dart-local'], metadata: Record<string, unknown> = {}, manages = true,
    ) =>
      renderScreen(
        PackageVersionPage,
        inProject({
          inputs: { format: 'pub', name: 'acme_net', version: '1.2.0' },
          setup: (get) => {
            (get(RepositoriesApi) as FakeRepositoriesApi).formatsResult = [{ ...PACKAGE_FORMAT, name: 'pub', yanks: true, copies: false }];
            (get(SessionApi) as FakeSessionApi).allow = (c) => (c.action === 'manage' ? manages : c.action !== 'deploy' || deploy.includes(c.repository ?? ''));
            const fake = get(PackagesApi) as FakePackagesApi;
            ansibleFixture(fake);
            for (const p of fake.packages) if (p.name === 'acme.tools') Object.assign(p, { format: 'pub', name: 'acme_net' });
            for (const v of fake.versionList) {
              if (v.name !== 'acme.tools') continue;
              Object.assign(v, {
                format: 'pub', name: 'acme_net', metadata: { kind: 'pub-package', ...metadata }, repositories, yanked: { reason: 'Drops frames' },
                deprecation: { scope: 'package', alternatePackage: { name: 'acme_http', range: '*' } },
              });
            }
          },
        }),
      );

    it("R-PUB-026 a retracted version of a discontinued package says so in pub's words, and its menu changes both", async () => {
      const r = await pub([held('web/dart-local', 'local')]);
      expect(text(r.root.querySelector('[data-testid="deprecation-banner"] .deprecation-text')!)).toBe(
        'Discontinued. dart pub get says so for every version of this package. Use instead: acme_http',
      );
      expect(text(r.root.querySelector('[data-testid="yank-banner"] .deprecation-text')!)).toBe(
        'Retracted. dart pub keeps this version where a pubspec.lock names it; a new resolution avoids it. Reason: Drops frames',
      );
      expect(r.root.querySelector('[data-testid="changed-in"]')).toBeNull();
      r.root.querySelector<HTMLButtonElement>('[data-testid="version-acts"]')!.click();
      await settle(r.fixture);
      expect([...document.querySelectorAll('.cdk-overlay-container .menu-item')].map((b) => text(b))).toEqual([
        'Change replacement', 'Undo discontinuation', 'Change reason', 'Undo retraction',
      ]);
      await expectAccessible(r.root);
    });

    it("R-PUB-026 a copy of an upstream's version is retracted by who may manage the repository; its package is discontinued as before", async () => {
      const r = await pub([{ ...held('web/dart-local', 'local'), arrivedBy: 'copy', upstreamCopy: true }], ['web/dart-local'], {}, false);
      r.root.querySelector<HTMLButtonElement>('[data-testid="version-acts"]')!.click();
      await settle(r.fixture);
      expect([...document.querySelectorAll('.cdk-overlay-container .menu > *')].map((b) => text(b))).toEqual(['Change replacement', 'Undo discontinuation']);
    });

    it('R-PUB-026 a version of a virtual repository offers no act and names the repository it is changed in to one who publishes there', async () => {
      const sentence = (r: { root: HTMLElement }) => r.root.querySelector('[data-testid="changed-in"]');
      const virtual = held('web/dart', 'virtual');
      const local = await pub([virtual, held('web/dart-local', 'local')], ['web/dart']);
      expect(local.root.querySelector('[data-testid="version-acts"]')).toBeNull();
      expect(text(sentence(local)!)).toBe('This version can be retracted, and its package discontinued, only in web/dart-local.');
      expect(sentence(local)!.querySelector('a')!.getAttribute('href')).toBe('/projects/web/repositories/dart-local');
      const remote = await pub([virtual, held('web/pub-dev', 'remote')], ['web/dart']);
      expect(text(sentence(remote)!)).toBe('A retraction and a discontinuation come from the upstream of web/pub-dev.');
      // Who may publish to the local member has the acts in its place; who publishes nowhere reads no sentence.
      expect(sentence(await pub([virtual, held('web/dart-local', 'local')], ['web/dart', 'web/dart-local']))).toBeNull();
      expect(sentence(await pub([virtual, held('web/dart-local', 'local')], []))).toBeNull();
    });

    it('R-PUB-026 Details names the SDKs, the CHANGELOG has its tab, and the license stands behind its file name, as text', async () => {
      const r = await pub([held('web/dart-local', 'local')], ['web/dart-local'], {
        package: { name: 'acme_net', version: '1.2.0', sdk: '^3.5.0', flutter: '>=3.24.0' },
        changelog: { file: 'CHANGELOG.md', text: '## 1.2.0\n\n- <b>First</b>.\n', size: 27, cut: true, masked: 2 },
        license: { file: 'LICENSE', text: 'BSD 3-Clause\n', size: 13 },
      });
      await set(r as unknown as Opened, { tab: 'details' });
      expect([...r.root.querySelectorAll('[data-testid="pub-requires"] > *')].map((e) => text(e))).toEqual(['Dart SDK', '^3.5.0', 'Flutter', '>=3.24.0']);
      expect(text(r.root)).toContain('LICENSE');
      await set(r as unknown as Opened, { tab: 'changelog' });
      const kept = r.root.querySelector('quader-kept-text')!;
      expect(text(kept)).toContain('- <b>First</b>.');
      expect(kept.querySelector('b')).toBeNull();
      expect(text(kept)).toContain('Only the start of CHANGELOG.md is kept');
      // A Bastion's marks are counted (R-BAS-107).
      expect(text(kept.querySelector('[data-testid="masked-note"]')!)).toBe('2 internal addresses were replaced by [internal address].');
      await expectAccessible(r.root);
    });
  });

  describe('a version of the ClamAV definitions (R-UI-194)', () => {
    async function definition(tab: string, on = false) {
      const r = await renderScreen(
        PackageVersionPage,
        inProject(
          {
            inputs: { format: 'clamav', name: 'daily', version: '28190', tab },
            setup: (get) => {
              clamavFixture(get(PackagesApi) as FakePackagesApi);
              if (on) (get(UpstreamApi) as FakeUpstreamApi).set('clamav', { clients: { enabled: true, address: CLAMAV_ENDPOINT, certificateAddresses: [] }, visibility: 'public' });
            },
          },
          '/projects/upstream/packages',
        ),
      );
      return r;
    }

    it('R-UI-194 R-CLAMAV-003 Files lists the members by name with the sentence, the detached signature, and no Download or Delete while the switch is off', async () => {
      const { root } = await definition('files');
      expect(text(root.querySelector('.pkg-meta')!)).toContain('In use');
      const members = [...root.querySelectorAll('.clamav-members tbody th')].map((th) => text(th));
      expect(members).toEqual(['daily.info', 'daily.ndb']);
      expect(text(root)).toContain('The signature count of the header is the total; lines of a member are not always signatures.');
      expect(text(root.querySelector('.clamav-files')!)).toContain('Present, 2 signatures. Quader passes it on; ClamAV checks it.');
      expect(root.querySelector('a[download]')).toBeNull();
      expect([...root.querySelectorAll('button')].some((b) => text(b) === 'Delete')).toBe(false);
      expect(text(root.querySelector('[data-testid="install-system"]')!)).toContain('ClamAV definition updates is off');
      await expectAccessible(root);
    });

    it('R-UI-194 while ClamAV definition updates is on, a stored container downloads and the head leads to the client setup, with no command per version', async () => {
      const { root } = await definition('files', true);
      expect(root.querySelector('a[download]')!.getAttribute('href')).toBe('/api/v1/projects/upstream/repositories/clamav/content/daily/28190/daily.cvd');
      expect(text(root.querySelector('[data-testid="install-clamav"]')!)).toContain('A ClamAV installation always takes the version in use');
      expect(root.querySelector('quader-page-header quader-client-command-menu')).toBeNull();
      const setup = [...root.querySelectorAll('quader-page-header a')].find((a) => text(a) === 'Set up client')!;
      expect(setup.getAttribute('href')).toBe('/projects/upstream/repositories/clamav/setup?client=freshclam');
    });

    it('R-STOR-020 R-UI-194 Details has no block Properties for a version Quader writes, also while the switch is on, and asks no properties', async () => {
      const lead = (fake: FakePackagesApi) =>
        (fake.versionList = fake.versionList.map((v) => ({ ...v, files: v.files.map((f, i) => ({ ...f, lead: i === 0 })) })));
      // An npm version's lead file: the block stands among Details' sections and reads its properties.
      const npm = await open({ tab: 'details' }, (fake) => lead(fake));
      expect(npm.root.querySelector('quader-item-properties')).not.toBeNull();
      expect((npm.get(PropertiesApi) as FakePropertiesApi).calls.some((c) => c.op === 'read')).toBe(true);
      const r = await renderScreen(
        PackageVersionPage,
        inProject(
          {
            inputs: { format: 'clamav', name: 'daily', version: '28190', tab: 'details' },
            setup: (get) => {
              clamavFixture(get(PackagesApi) as FakePackagesApi);
              lead(get(PackagesApi) as FakePackagesApi);
              (get(UpstreamApi) as FakeUpstreamApi).set('clamav', { clients: { enabled: true, address: CLAMAV_ENDPOINT, certificateAddresses: [] }, visibility: 'public' });
            },
          },
          '/projects/upstream/packages',
        ),
      );
      expect(r.root.querySelector('.clamav-facts')).not.toBeNull();
      expect(r.root.querySelector('quader-item-properties')).toBeNull();
      expect((r.get(PropertiesApi) as FakePropertiesApi).calls).toEqual([]);
    });

    it('R-UI-194 R-CLAMAV-003 Details shows every field of the header as text and the two MD5 in a closed fold', async () => {
      const { root } = await definition('details');
      const dl = root.querySelector('.clamav-facts')!;
      const facts = Object.fromEntries([...dl.querySelectorAll('dt')].map((dt) => [text(dt), text(dt.nextElementSibling!)]));
      expect(facts['Signatures']).toBe('2,076,903');
      expect(facts['Functionality level']).toBe('210 · ClamAV 1.5 or later');
      expect(facts['Builder']).toBe('raynman');
      expect(facts['Verification']).toBe("ClamAV's signature verified");
      expect(facts['Build time as written']).toBe('21 Nov 2026 07-00 +0000');
      expect(root.querySelector('.clamav-fold button')!.getAttribute('aria-expanded')).toBe('false');
      await expectAccessible(root);
    });
  });

  it('R-UI-213 a file whose malware scan has not answered is read every 3 s until it has, then every minute, and the open tab and the chosen repository stay', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
    try {
      const pending = (fake: FakePackagesApi, state: 'pending' | 'clean') => {
        fake.versionList = fake.versionList.map((v) =>
          v.packageId === 'pkg_01JBQ6V7S3K9' && v.version === '1.4.0'
            ? { ...v, files: v.files.map((f) => ({ ...f, malware: malwareStatus({ state, scannedAt: state === 'clean' ? '2026-11-24T10:00:00Z' : null, waiting: state === 'pending' ? 'queued' : null }) })) }
            : v,
        );
      };
      const r = await open({ tab: 'files' }, (fake) => pending(fake, 'pending'));
      const reads = vi.spyOn(r.fake, 'version');
      const malwareCell = () => r.root.querySelector('.malware-cell [data-testid="malware-mark"]')!.getAttribute('data-state');
      expect(malwareCell()).toBe('unchecked');
      const tab = r.root.querySelector('[role="tab"][aria-selected="true"]');
      vi.advanceTimersByTime(3_000);
      await settle(r.fixture);
      expect(reads).toHaveBeenCalledTimes(1);
      pending(r.fake, 'clean');
      vi.advanceTimersByTime(3_000);
      await settle(r.fixture);
      expect(reads).toHaveBeenCalledTimes(2);
      expect(malwareCell()).toBe('checked');
      // In place: the same tab element, still the open one.
      expect(r.root.querySelector('[role="tab"][aria-selected="true"]')).toBe(tab);
      vi.advanceTimersByTime(3_000);
      await settle(r.fixture);
      expect(reads).toHaveBeenCalledTimes(2);
      vi.advanceTimersByTime(57_000);
      await settle(r.fixture);
      expect(reads).toHaveBeenCalledTimes(3);
    } finally {
      vi.useRealTimers();
    }
  });

  it('R-UI-213 R-SIG-009 a signature check that waits is read every 3 s; one that failed runs again after a day and is read every minute', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
    try {
      for (const [state, soon] of [['not_checked', 1], ['check_failed', 0]] as const) {
        const signatures = { state, stale: false };
        const r = await open({ tab: 'files' }, (fake) => {
          fake.versionList = fake.versionList.map((v) => ({ ...v, signatures, files: v.files.map((f) => ({ ...f, signatures })) }));
        });
        const reads = vi.spyOn(r.fake, 'version');
        vi.advanceTimersByTime(3_000);
        await settle(r.fixture);
        expect(reads, state).toHaveBeenCalledTimes(soon);
        vi.advanceTimersByTime(57_000);
        await settle(r.fixture);
        expect(reads.mock.calls.length, state).toBeGreaterThan(soon);
        r.fixture.destroy();
      }
    } finally {
      vi.useRealTimers();
    }
  });

  it('R-UI-213 a scan that finishes while the page is open adds its tab in its place, and the tab the page opened on stays open', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
    try {
      const report = (grade: ReturnType<typeof sampleGrade>) => ({
        packageId: 'pkg_01JBQ6V7S3K9',
        version: '1.4.0',
        repositories: [{ repository: 'web/npm-local', evaluation: grade.evaluation, blocked: false, blockReason: null, findings: [], grade }],
      });
      let vulns: FakeVulnerabilitiesApi | undefined;
      const r = await open({}, (_, v) => {
        vulns = v;
        v.versionReports.set('pkg_01JBQ6V7S3K9/1.4.0', report(sampleGrade('N/A')));
      });
      const selected = () => text(r.root.querySelector('[role="tab"][aria-selected="true"]')!);
      expect(selected()).toBe('README');
      vulns!.versionReports.set('pkg_01JBQ6V7S3K9/1.4.0', report(sampleGrade('B', { medium: 2 }, { fixable: 1 })));
      vi.advanceTimersByTime(60_000);
      await settle(r.fixture);
      expect(tabLabels(r)).toEqual(['README', 'Vulnerabilities', 'Files', 'Details']);
      expect(selected()).toBe('README');
    } finally {
      vi.useRealTimers();
    }
  });
});

describe("A Hugging Face commit's page (formats/huggingface.md R-HF-014)", () => {
  it('R-HF-014 the Files list every file of the listing with its size and digest; a stored file links to its download, one not stored is listed, not linked', async () => {
    const r = await open({ format: 'huggingface', version: 'a'.repeat(40), tab: 'files' }, (fake) => modelFixture(fake), 'acme/tiny-llm');
    expect([...r.root.querySelectorAll('.version-files thead th')].map((th) => text(th).replace(/info$/, ''))).toEqual(['File', 'In Quader']);
    const rows = [...r.root.querySelectorAll('.version-files tbody tr')];
    expect(rows.map((tr) => text(tr.querySelector('.file-path')!))).toEqual(['.gitattributes', 'config.json', 'model-q4.gguf', 'model-q8.gguf']);
    // The icon of Stored is its ligature's name to a test's text, and hidden from assistive technology.
    expect(rows.map((tr) => text(tr.querySelector('td')!).replace('check_circle ', ''))).toEqual(['Stored', 'Stored', 'Stored', 'Not stored']);
    const q4 = rows[2]!.querySelector('a.file-path')!;
    expect(q4.getAttribute('href')).toBe(`/api/v1/projects/web/repositories/hf-remote/content/models/acme/tiny-llm/${'a'.repeat(40)}/model-q4.gguf`);
    expect(q4.hasAttribute('download')).toBe(true);
    expect(rows[3]!.querySelector('a')).toBeNull();
    // A file's digest is a detail (R-UI-283): a checksums button named for the file, no hash in the row.
    expect(rows[1]!.querySelector('quader-hash-details button')!.getAttribute('aria-label')).toBe('Checksums of config.json');
    expect(text(r.root.querySelector('.version-files')!)).not.toMatch(/[0-9a-f]{12}/);
    expect(text(rows[3]!)).toContain('3.5 GiB');
    expect(r.root.querySelector('.model-files-more')).toBeNull();
    await expectAccessible(r.root);
  });

  it('R-HF-018 R-HF-019 a commit opens on its model card, with the licence, the base model and the task of its front matter on the facts line', async () => {
    const r = await open({ format: 'huggingface', version: 'a'.repeat(40) }, (fake) => modelFixture(fake), 'acme/tiny-llm');
    expect(text(r.root.querySelector('[role="tab"][aria-selected="true"]')!)).toBe('Model card');
    expect(text(r.root.querySelector('quader-package-readme')!)).toContain('A tiny model for tests.');
    const facts = text(r.root.querySelector('.facts-line')!);
    expect(facts).toContain('apache-2.0');
    expect(text(r.root.querySelector('[data-testid="model-base"]')!)).toBe('Base model acme/tiny-base');
    expect(text(r.root.querySelector('[data-testid="model-task"]')!)).toBe('Task text-generation');
    expect(facts).not.toMatch(/[0-9a-f]{12}/);
    await expectAccessible(r.root);

    // A commit without a card has no tab of it and no facts of a front matter.
    const other = await open({ format: 'huggingface', version: 'b'.repeat(40) }, (fake) => modelFixture(fake), 'acme/tiny-llm');
    expect([...other.root.querySelectorAll('[role="tab"]')].map((t) => text(t))).not.toContain('Model card');
    expect(other.root.querySelector('[data-testid="model-base"]')).toBeNull();
    expect(other.root.querySelector('[data-testid="model-task"]')).toBeNull();
  });

  it('R-HF-018 a commit whose card the server answers none for keeps the tab Model card, which says so in the card\'s words', async () => {
    // A card the commit's listing names but the server does not answer (beyond 1 MiB, nothing but white space): the tab reads Model
    // card, so its sentence names the card, not a README (Q-HF-125).
    const r = await open({ format: 'huggingface', version: 'a'.repeat(40) }, (fake) => {
      modelFixture(fake);
      fake.versionList.find((v) => v.version === 'a'.repeat(40))!.readme = null;
    }, 'acme/tiny-llm');
    expect(text(r.root.querySelector('[role="tab"][aria-selected="true"]')!)).toBe('Files');
    await set(r, { tab: 'readme' });
    expect(text(r.root.querySelector('[data-testid="no-readme"]')!)).toBe('This commit has no model card to show.');
  });

  it('R-HF-014 a listing of more files than the page lists says how many of them it shows', async () => {
    const r = await open({ format: 'huggingface', version: 'a'.repeat(40), tab: 'files' }, (fake) => {
      modelFixture(fake);
      const v = fake.versionList.find((x) => x.version === 'a'.repeat(40))!;
      v.metadata = { ...v.metadata, fileCount: 1_204 };
    }, 'acme/tiny-llm');
    expect(text(r.root.querySelector('.model-files-more')!)).toBe('The first 4 of 1,204 files, by path.');
  });

  it('R-UI-283 R-HF-014 the heading and the trail name the commit by its branches and tags; its hash is a fact of Details with its copy', async () => {
    const commit = 'a'.repeat(40);
    const name = vi.spyOn(Breadcrumbs.prototype, 'name');
    const r = await open({ format: 'huggingface', version: commit, tab: 'details' }, (fake) => modelFixture(fake), 'acme/tiny-llm');
    const h1 = r.root.querySelector('quader-page-header h1')!;
    expect(text(h1)).toBe('acme/tiny-llm main, v1.0');
    expect(h1.hasAttribute('title')).toBe(false);
    expect(name).toHaveBeenCalledWith(commit, 'main, v1.0');
    // The head's Download and its panel are named by the commit's name too, never by its hash.
    expect(spokenText(commandButton(r)!)).toBe('main, v1.0: Download');
    commandButton(r)!.click();
    await settle(r.fixture);
    expect(commandPanel(r)!.getAttribute('aria-label')).toBe('Download acme/tiny-llm main, v1.0');
    commandButton(r)!.click();
    await settle(r.fixture);
    const facts = r.root.querySelector('[data-testid="commit-facts"]')!;
    expect(facts.closest('[data-detail]')).not.toBeNull();
    const pairs = [...facts.querySelectorAll('dt')].map((dt) => [text(dt), text(dt.nextElementSibling!).replace('content_copy', '').trim()]);
    expect(pairs).toEqual([
      ['Commit hash', commit],
      ['Branches and tags', 'main, v1.0'],
      ['Committed', expect.stringContaining('07.11.2026')],
    ]);
    expect(facts.querySelector('quader-copy-button button')!.getAttribute('aria-label')).toBe('Copy commit hash');
    await expectAccessible(r.root);
    name.mockRestore();
  });

  it('R-UI-283 R-HF-014 a commit no ref names any more is named by the ref it was stored through', async () => {
    const commit = 'a'.repeat(40);
    const r = await open({ format: 'huggingface', version: commit, tab: 'details' }, (fake) => {
      modelFixture(fake);
      const v = fake.versionList.find((x) => x.version === commit)!;
      v.metadata = { ...v.metadata, refs: [{ name: 'main', kind: 'former' }], committedAt: '2026-11-07T09:30:00Z' };
    }, 'acme/tiny-llm');
    expect(text(r.root.querySelector('quader-page-header h1')!)).toBe('acme/tiny-llm formerly main');
    const facts = r.root.querySelector('[data-testid="commit-facts"]')!;
    expect([...facts.querySelectorAll('dt')].map((dt) => [text(dt), text(dt.nextElementSibling!)]).slice(1)).toEqual([
      ['Branches and tags', 'formerly main'],
      ['Committed', expect.stringContaining('07.11.2026')],
    ]);
  });
});

describe('The page of a model or dataset its upstream has under another name (formats/huggingface.md R-HF-014)', () => {
  const former = async (fixture: (fake: FakePackagesApi) => void, name: string, commit: string, movedTo: string, held?: string, holder = 'web/hf-remote') => {
    const r = await open({ format: 'huggingface', version: commit, tab: 'details' }, (fake) => {
      fixture(fake);
      const v = fake.versionList.find((x) => x.version === commit)!;
      v.metadata = { ...v.metadata, movedTo };
      if (held) fake.packages.push({ ...fake.packages.find((p) => p.name === name)!, name: held, key: held, repositories: [holder] });
    }, name);
    return { ...r, fact: r.root.querySelector<HTMLElement>('[data-testid="model-moved"]')! };
  };

  it('R-HF-014 the page names the current name under Package details, as text where the remote does not hold it, as a link where it does', async () => {
    const plain = await former(modelFixture, 'acme/tiny-llm', 'a'.repeat(40), 'acme-labs/tiny-llm');
    expect([...plain.fact.children].map((c) => text(c))).toEqual(['acme-labs/tiny-llm', 'The upstream has this model under another name now. A download by the former name is redirected.']);
    expect(plain.fact.closest('dl')!.previousElementSibling!.textContent).toContain('Package details');
    expect(text(plain.fact.previousElementSibling!)).toBe('Moved to');
    expect(plain.fact.querySelector('a')).toBeNull();
    await expectAccessible(plain.root);

    const held = await former(modelFixture, 'acme/tiny-llm', 'a'.repeat(40), 'acme-labs/tiny-llm', 'acme-labs/tiny-llm');
    expect(held.fact.querySelector('a')!.getAttribute('href')).toBe('/projects/web/packages/huggingface/acme-labs/tiny-llm');
  });

  it('R-HF-014 a package of that name in another repository is not the renamed model: the name stays text, also beside a virtual repository that holds both', async () => {
    const virtual = { key: 'web/hf-all', class: 'virtual', publishedAt: '2026-11-07T09:30:00Z', arrivedBy: 'fetch', available: true, badge: false } as const;
    const inBoth = (fake: FakePackagesApi) => {
      modelFixture(fake);
      const v = fake.versionList.find((x) => x.version === 'a'.repeat(40))!;
      v.repositories = [...v.repositories, virtual];
    };
    for (const holder of ['web/hf-local', 'web/hf-all']) {
      const r = await former(inBoth, 'acme/tiny-llm', 'a'.repeat(40), 'acme-labs/tiny-llm', 'acme-labs/tiny-llm', holder);
      expect(text(r.fact.children[0]!)).toBe('acme-labs/tiny-llm');
      expect(r.fact.querySelector('a')).toBeNull();
    }
  });

  it("R-HF-014 R-HF-049 a dataset's current name is its Hub ID, and its link leads to the dataset", async () => {
    const r = await former(datasetFixture, 'datasets/acme/tickets', 'd'.repeat(40), 'acme-labs/tickets', 'datasets/acme-labs/tickets');
    expect([...r.fact.children].map((c) => text(c))).toEqual(['acme-labs/tickets', 'The upstream has this dataset under another name now. A download by the former name is redirected.']);
    expect(r.fact.querySelector('a')!.getAttribute('href')).toBe('/projects/web/packages/huggingface/datasets/acme-labs/tickets');
  });

  it("R-HF-014 a commit's commands name the commit, not its branch", async () => {
    const commit = 'a'.repeat(40);
    const r = await open({ format: 'huggingface', version: commit }, (fake) => {
      modelFixture(fake);
      const v = fake.versionList.find((x) => x.version === commit)!;
      v.metadata = { ...v.metadata, refs: [{ name: 'release\u202e-v1', kind: 'branch' }] };
    }, 'acme/tiny-llm');
    commandButton(r)!.click();
    await settle(r.fixture);
    const asked = (r.get(ClientSetupReads) as FakeClientSetupReads).calls;
    expect(asked.length).toBeGreaterThan(0);
    for (const { query } of asked) expect(Object.values(query)).toContain(commit);
    expect(JSON.stringify(asked)).not.toContain('release');
  });
});

describe("A Hugging Face dataset's commit page (formats/huggingface.md R-HF-049)", () => {
  it('R-HF-049 R-HF-047 a commit opens on its dataset card, with the licence, the tasks and the rows on the facts line', async () => {
    const r = await open({ format: 'huggingface', version: 'd'.repeat(40) }, (fake) => datasetFixture(fake), 'datasets/acme/tickets');
    expect(text(r.root.querySelector('[role="tab"][aria-selected="true"]')!)).toBe('Dataset card');
    expect(text(r.root.querySelector('quader-package-readme')!)).toContain('Support tickets for tests.');
    expect(text(r.root.querySelector('.facts-line')!)).toContain('cc-by-4.0');
    expect(text(r.root.querySelector('[data-testid="dataset-tasks"]')!)).toBe('Tasks text-classification, question-answering');
    expect(text(r.root.querySelector('[data-testid="dataset-rows"]')!)).toBe('Rows 10K–100K');
    expect(r.root.querySelector('[data-testid="model-task"]')).toBeNull();
    await expectAccessible(r.root);
  });

  it("R-HF-049 R-UI-283 the convert's commit is named by its convert, its hash a fact of Details; a commit without a card says so in the card's words", async () => {
    const commit = 'e'.repeat(40);
    const r = await open({ format: 'huggingface', version: commit, tab: 'details' }, (fake) => datasetFixture(fake), 'datasets/acme/tickets');
    expect(text(r.root.querySelector('quader-page-header h1')!)).toBe('datasets/acme/tickets parquet conversion');
    expect(spokenText(commandButton(r)!)).toBe('parquet conversion: Download');
    const facts = r.root.querySelector('[data-testid="commit-facts"]')!;
    expect(facts.closest('[data-detail]')).not.toBeNull();
    expect(text(facts)).toContain(commit);
    expect(r.root.querySelector('[data-testid="dataset-rows"]')).toBeNull();

    const none = await open({ format: 'huggingface', version: 'd'.repeat(40) }, (fake) => {
      datasetFixture(fake);
      fake.versionList.find((v) => v.version === 'd'.repeat(40))!.readme = null;
    }, 'datasets/acme/tickets');
    await set(none, { tab: 'readme' });
    expect(text(none.root.querySelector('[data-testid="no-readme"]')!)).toBe('This commit has no dataset card to show.');
  });
});

describe("An Ollama tag's page (formats/ollama.md R-OLL-018)", () => {
  const openOllama = (version: string, tab?: string) =>
    open({ format: 'ollama', version, ...(tab ? { tab } : {}) }, (fake) => ollamaFixture(fake), 'team/llama3.2');

  it("R-BAS-107 a mark in a model's text is counted above the text", async () => {
    const r = await open({ format: 'ollama', version: '3b' }, (fake) => {
      ollamaFixture(fake);
      const texts = fake.versionList.find((v) => v.version === '3b')!.metadata!['texts'] as { role: string; masked?: number }[];
      texts.find((t) => t.role === 'license')!.masked = 1;
    }, 'team/llama3.2');
    const note = r.root.querySelector('quader-masked-note p')!;
    expect(text(note)).toBe('1 internal address was replaced by [internal address].');
    expect(note.closest('quader-masked-note')!.nextElementSibling!.getAttribute('data-testid')).toBe('ollama-license');
    expect(r.root.querySelectorAll('quader-masked-note p')).toHaveLength(1);
  });

  it('R-OLL-018 a model opens on its tab Model: the template, the parameters as a table and the licence as text, a cut text with its download', async () => {
    const r = await openOllama('3b');
    expect(tabLabels(r)[0]).toBe('Model');
    expect(text(r.root.querySelector('[role="tab"][aria-selected="true"]')!)).toBe('Model');
    expect([...r.root.querySelectorAll('quader-ollama-model h2')].map((h) => text(h))).toEqual(['Template', 'Parameters', 'License']);
    expect(r.root.querySelector('[data-testid="ollama-template"]')!.textContent).toContain('{{ .Prompt }}<|eot_id|>');
    const params = [...r.root.querySelectorAll('[data-testid="ollama-params"] tbody tr')].map((tr) => [
      text(tr.querySelector('th')!),
      [...tr.querySelectorAll('code.param-value')].map((c) => c.textContent),
    ]);
    // The main installation puts no mark in a text (R-BAS-107).
    expect(r.root.querySelector('[data-testid="masked-note"]')).toBeNull();
    expect(params).toEqual([
      ['stop', ['<|start_header_id|>', '<|eot_id|>']],
      ['temperature', ['0.6']],
    ]);
    const cut = r.root.querySelector('[data-testid="ollama-text-cut"]')!;
    expect(text(cut)).toContain('of 7.5 KiB');
    expect(cut.querySelector('a')!.getAttribute('href')).toBe(
      `/api/v1/projects/web/repositories/ollama-local/content/team/llama3.2/_blobs/sha256%3A11c${'e'.repeat(61)}`,
    );
    // The plain path's four facts beside the size, the parameter count with its word, the others with their label as the title
    // (R-UI-287); none of them a hash.
    const facts = [...r.root.querySelectorAll('.model-fact')];
    expect(text(facts[0]!)).toBe('3.2B parameters');
    expect(facts.map((f) => f.getAttribute('title'))).toEqual([null, 'Quantization', 'Format', 'Architecture']);
    expect(text(r.root.querySelector('.facts-line')!)).not.toMatch(/[0-9a-f]{12}/);
    await expectAccessible(r.root);
  });

  it('R-OLL-018 a model with more texts than its page reads says how many are left and leads to its layers', async () => {
    const r = await open({ format: 'ollama', version: '3b' }, (fake) => {
      ollamaFixture(fake);
      fake.versionList.find((v) => v.version === '3b')!.metadata!['moreTexts'] = 192;
    }, 'team/llama3.2');
    const more = r.root.querySelector('[data-testid="ollama-more-texts"]')!;
    expect(text(more)).toBe('192 more texts of this model are not shown here. Layers in the tab Files');
    expect(more.querySelector('a')!.getAttribute('href')).toContain('tab=files');
    await expectAccessible(r.root);
    const plain = await openOllama('3b');
    expect(plain.root.querySelector('[data-testid="ollama-more-texts"]')).toBeNull();
  });

  it("R-OLL-018 R-UI-283 Details hold the model's other facts, the manifest's digest with its copy and the layers by role; Files name them", async () => {
    const r = await openOllama('3b', 'details');
    const facts = r.root.querySelector('[data-testid="ollama-facts"]')!;
    expect(facts.closest('[data-detail]')).not.toBeNull();
    const shown = [...facts.querySelectorAll('dt')].map((dt) => [text(dt), text(dt.nextElementSibling!).replace('content_copy', '').trim()]);
    expect(shown).toEqual([
      ['Digest', `sha256:3b${'e'.repeat(62)}`],
      ['Media type', 'application/vnd.docker.distribution.manifest.v2+json'],
      ['Capabilities', 'completion, tools'],
      ['Context size', '131,072'],
      ['Families', 'llama'],
      ['Minimum Ollama version', '0.6.2'],
    ]);
    const layers = [...r.root.querySelectorAll('[data-testid="ollama-layers"] tbody tr')].map((tr) => text(tr.querySelector('.part-name')!));
    expect(layers).toEqual(['Weights (GGUF)', 'Chat template', 'License', 'Parameters']);

    const files = await openOllama('3b', 'files');
    expect(text(files.root.querySelector('.version-files .file-path')!)).toBe('Manifest');
    expect([...files.root.querySelectorAll('.image-files tbody tr .part-name')].map((n) => text(n))).toEqual([
      'Config',
      'Weights (GGUF)',
      'Chat template',
      'License',
      'Parameters',
    ]);
    expect(text(files.root.querySelector('.image-files')!)).not.toMatch(/[0-9a-f]{12}/);
    await expectAccessible(files.root);
  });

  it('R-OLL-018 a cloud model says where it runs and that nothing is downloaded, and shows no size', async () => {
    const r = await openOllama('cloud');
    expect(text(r.root.querySelector('[data-testid="ollama-cloud"]')!)).toBe('cloudCloud model: runs at ollama.com, nothing to download.');
    expect(r.root.querySelector('.facts-line quader-version-size')).toBeNull();
    // Where no size stands, "744B" alone would read as bytes: the parameter count keeps its word (R-UI-287).
    expect(text(r.root.querySelector('[data-testid="model-fact-parameters"]')!)).toBe('744B parameters');
    await expectAccessible(r.root);
    const model = await openOllama('3b');
    expect(model.root.querySelector('[data-testid="ollama-cloud"]')).toBeNull();
    expect(model.root.querySelector('.facts-line quader-version-size')).not.toBeNull();
  });

  it("R-OLL-018 a list's tab Models names its models by runner and format, each digest behind its checksums button", async () => {
    const r = await openOllama('multi');
    expect(tabLabels(r)[0]).toBe('Models');
    const rows = [...r.root.querySelectorAll('[data-testid="ollama-children"] tbody tr')];
    expect(rows.map((tr) => text(tr.querySelector('th span')!))).toEqual(['llamacpp, GGUF', 'MLX (safetensors)']);
    expect(rows[0]!.querySelector('quader-hash-details button')!.getAttribute('aria-label')).toBe('Checksums of llamacpp, GGUF');
    expect(text(r.root.querySelector('[data-testid="ollama-children"]')!)).not.toMatch(/[0-9a-f]{12}/);
    await expectAccessible(r.root);
  });
});
