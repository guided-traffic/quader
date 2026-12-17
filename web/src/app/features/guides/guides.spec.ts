import { clearTranslations, loadTranslations } from '@angular/localize';
import { RepositoriesApi } from '../../api/repositories-api';
import { CLAMAV_DEFINITIONS_FORMAT, FakeRepositoriesApi, GENERIC_FORMAT, PACKAGE_FORMAT } from '../../api/testing/fakes-catalog';
import { UpstreamApi } from '../../api/upstream-api';
import { CLAMAV_ENDPOINT, FakeUpstreamApi } from '../../api/testing/fakes-upstream';
import { GENERIC_REPOSITORY, NPM_REPOSITORIES } from '../../api/testing/fakes-packages';
import { expectAccessible, renderScreen, text } from '../../testing/screen';
import { germanTranslations } from '../../testing/german';
import { GuideFormat } from './guide-format';
import { GuideView } from './guide-view';
import { GuidesHome } from './guides-home';

/** A format of the catalog without clients, and therefore without a guide. */
const CLIENTLESS = { ...GENERIC_FORMAT, name: 'raw', displayName: 'Raw', clients: [] };

function catalog(get: <A>(token: abstract new (...args: never[]) => A) => A): void {
  const repos = get(RepositoriesApi) as FakeRepositoriesApi;
  repos.formatsResult = [GENERIC_FORMAT, PACKAGE_FORMAT, CLIENTLESS];
  repos.repositories = [...NPM_REPOSITORIES, { ...GENERIC_REPOSITORY }];
}

describe('Guides', () => {
  it('R-UI-124 R-UI-127 the navigation entry shows the formats that have a guide as tiles, and nothing else to choose', async () => {
    const r = await renderScreen(GuidesHome, { setup: catalog });
    expect(text(r.root.querySelector('h1')!)).toBe('Guides');
    const tiles = [...r.root.querySelectorAll<HTMLAnchorElement>('quader-format-tiles a.tile')];
    expect(tiles.map((a) => text(a.querySelector('.tile-name')!))).toEqual(['Generic', 'npm']);
    expect(tiles.map((a) => a.getAttribute('href'))).toEqual(['/guides/generic', '/guides/npm']);
    expect(r.root.querySelector('input, select, fieldset')).toBeNull();
    await expectAccessible(r.root);
  });

  it('R-UI-124 R-UI-292 a tile leads to the repositories of its format, built from the parts of the repository list: virtual first, Set up client per row as its icon, the compact cards of that list', async () => {
    const r = await renderScreen(GuideFormat, { inputs: { format: 'npm' }, setup: catalog });
    expect(text(r.root.querySelector('h1')!)).toBe('npm repositories');
    expect([...r.root.querySelectorAll('thead th')].map((th) => text(th).replace(/info$/, ''))).toEqual([
      'Repository',
      'Project',
      'Visibility',
      'Class',
      'Actions',
    ]);
    expect([...r.root.querySelectorAll('thead th button.help-sign')].map((b) => b.getAttribute('aria-label'))).toEqual([
      'About the column Visibility',
      'About the column Class',
    ]);
    const rows = [...r.root.querySelectorAll('tbody tr')];
    expect(rows.map((row) => text(row.querySelector('th .icon-name-text > a')!))).toEqual(['npm-all', 'npm-readonly', 'npm-local', 'npm-remote']);
    // The name cell of every repository list: the format's icon, the key, the description under it (Q-UI-425, R-UI-020); the level a
    // column of its own.
    expect(rows[0]!.querySelector('th .icon-name > quader-format-mark [role="img"]')?.getAttribute('aria-label')).toBe('npm');
    expect(rows[0]!.querySelector('td.level quader-visibility-icon')).not.toBeNull();
    expect(rows[0]!.querySelector('td.project-cell quader-project-link')).not.toBeNull();
    expect(text(rows[0]!.querySelector('td.class-cell')!)).toContain('Virtual');
    expect(text(rows[0]!.querySelector('th')!)).toContain('Recommended');
    // The row's action as in the repository list (R-UI-292): the quiet icon button, its name for its row, its tooltip what it does.
    const setup = rows[0]!.querySelector<HTMLAnchorElement>('td.actions a.btn')!;
    expect(setup.classList.contains('btn-tertiary')).toBe(true);
    expect(setup.classList.contains('btn-icon')).toBe(true);
    expect(text(setup)).toBe('terminal');
    expect(setup.getAttribute('aria-label')).toBe('Set up client for npm-all');
    expect(r.root.ownerDocument.getElementById(setup.getAttribute('aria-describedby') ?? '')?.textContent?.trim()).toBe('Set up client');
    expect(setup.getAttribute('href')).toBe('/projects/web/repositories/npm-all/setup');
    // The repository list's least widths and compact cards: the repository and the project 10 rem, visibility and class the card's
    // facts, the project a line of its own without its name.
    expect([...r.root.querySelectorAll<HTMLElement>('thead th')].map((th) => th.style.minInlineSize)).toEqual(['10rem', '10rem', '', '', '']);
    expect(r.root.querySelector('quader-data-table')!.classList.contains('fact-cards')).toBe(true);
    expect([...rows[0]!.querySelectorAll('td[data-fact]')].map((c) => c.className)).toEqual(['level', 'class-cell']);
    expect(rows[0]!.querySelector('td.project-cell')!.hasAttribute('data-label')).toBe(false);
    // The guide without a repository is behind the list, one link per class of the format.
    const classes = [...r.root.querySelectorAll<HTMLAnchorElement>('section.classes a')].map((a) => a.getAttribute('href'));
    expect(classes).toEqual(['/guides/npm/local', '/guides/npm/remote', '/guides/npm/virtual']);
    await expectAccessible(r.root);
  });

  it('R-UI-193 a system repository of upstream is not among the repositories clients can use; a registry of upstream is', async () => {
    const r = await renderScreen(GuideFormat, {
      inputs: { format: 'npm' },
      setup: (get) => {
        catalog(get);
        const repos = get(RepositoriesApi) as FakeRepositoriesApi;
        repos.repositories = [
          ...repos.repositories,
          { key: 'npmjs', project: 'upstream', class: 'remote', format: 'npm', description: 'npm public registry' },
          // As the product declares it only for OCI and generic; npm here, so that the format's one list shows the rule.
          { key: 'scanner-trivy', project: 'upstream', class: 'remote', format: 'npm', description: 'Image scanning database (Trivy)' },
        ];
      },
    });
    const keys = [...r.root.querySelectorAll('tbody tr')].map((row) => text(row.querySelector('th .icon-name-text > a')!));
    expect(keys).toContain('npmjs');
    expect(keys).not.toContain('scanner-trivy');
    // Every row left has its Set up client.
    expect(r.root.querySelectorAll('tbody td.actions a.row-setup.btn-icon')).toHaveLength(keys.length);
  });

  it('R-UI-193 upstream/clamav is among the repositories of its format while ClamAV definition updates is on, with Set up client, and not while it is off', async () => {
    const listed = async (on: boolean) => {
      const r = await renderScreen(GuideFormat, {
        inputs: { format: 'clamav' },
        setup: (get) => {
          const repos = get(RepositoriesApi) as FakeRepositoriesApi;
          repos.formatsResult = [CLAMAV_DEFINITIONS_FORMAT];
          repos.repositories = [{ key: 'clamav', project: 'upstream', class: 'local', format: 'clamav', description: 'ClamAV definitions' }];
          if (on) (get(UpstreamApi) as FakeUpstreamApi).set('clamav', { clients: { enabled: true, address: CLAMAV_ENDPOINT, certificateAddresses: [] } });
        },
      });
      return [...r.root.querySelectorAll('tbody tr')].map((row) => [
        text(row.querySelector('th .icon-name-text > a')!),
        row.querySelector('td.actions a.row-setup')?.getAttribute('href') ?? null,
      ]);
    };
    // It answers freshclam while the switch is on (Q-UI-908): listed as any repository clients can use; off, it answers 404 (Q-UI-901).
    expect(await listed(true)).toEqual([['clamav', '/projects/upstream/repositories/clamav/setup']]);
    expect(await listed(false)).toEqual([]);
  });

  it('R-UI-124 a reader without a repository of the format is told so, and the class guides stay', async () => {
    const r = await renderScreen(GuideFormat, {
      inputs: { format: 'npm' },
      setup: (get) => {
        catalog(get);
        (get(RepositoriesApi) as FakeRepositoriesApi).repositories = [];
      },
    });
    expect(text(r.root)).toContain('You can use no repository of this package type.');
    expect(r.root.querySelectorAll('section.classes a').length).toBe(3);
  });

  it('R-UI-124 a format without a guide is not offered', async () => {
    const r = await renderScreen(GuideFormat, { inputs: { format: 'raw' }, setup: catalog });
    expect(text(r.root)).toContain('This installation has no guide for this package type.');
  });

  it('R-UI-125 the explanation: every section is a closed row titled with its heading, in the server\'s order, and code is copyable', async () => {
    const html = (body: string) => body;
    const r = await renderScreen(GuideView, {
      inputs: {
        sections: [
          { id: 'npm.local.what', topic: 'what', title: 'What a local repository is', html: html('<p>A local repository holds what you publish.</p><h3>Published versions never change</h3><p>More.</p>') },
          { id: 'npm.configure', topic: 'configure', title: 'Point the client at the repository', html: html('<pre><code>@your-scope:registry=https://x/\n</code></pre>') },
          { id: 'npm.endpoint', topic: 'endpoint', title: 'On this endpoint', html: html('<p>Hidden versions answer 404.</p>') },
          { id: 'npm.troubleshooting', topic: 'troubleshooting', title: 'Troubleshooting', html: html('<table><tr><td>404</td></tr></table>') },
        ],
      },
    });
    const rows = [...r.root.querySelectorAll<HTMLElement>('quader-disclosure.guide-more')];
    expect(rows.map((d) => d.dataset['section'])).toEqual(['npm.local.what', 'npm.configure', 'npm.endpoint', 'npm.troubleshooting']);
    expect(rows.map((d) => text(d.querySelector('h3 button span:last-child')!))).toEqual([
      'What a local repository is',
      'Point the client at the repository',
      'On this endpoint',
      'Troubleshooting',
    ]);
    // Closed, the first one too; the whole section is inside its row, with no second fold.
    expect(r.root.querySelectorAll('button[aria-expanded="true"]').length).toBe(0);
    expect(r.root.querySelector('section.guide-open, quader-disclosure.guide-rest')).toBeNull();
    expect(text(rows[0]!)).toContain('Published versions never change');
    const code = r.root.querySelector('[data-section="npm.configure"] .prose-code')!;
    expect(code.querySelector('pre')).toBeTruthy();
    expect(code.querySelector('quader-copy-button button')?.getAttribute('aria-label')).toBe('Copy code');
    // The heading is the frame and the reader's language; the text under it is the format's English (Q-UI-86).
    expect(rows[0]!.getAttribute('lang')).toBeNull();
    expect(rows[0]!.querySelector('quader-package-readme')?.getAttribute('lang')).toBe('en');
    await expectAccessible(r.root);
  });

  it('R-UI-049 a section\'s heading is in the reader\'s language by its ID, a section the table does not know keeps the server\'s English', async () => {
    loadTranslations(germanTranslations());
    try {
      const r = await renderScreen(GuideView, {
        inputs: {
          sections: [
            { id: 'oci.install', topic: 'install', title: 'Pull an image', html: '<p>docker pull</p>' },
            { id: 'tf.install', topic: 'install', title: 'Install', html: '<p>tf install</p>' },
          ],
        },
      });
      const rows = [...r.root.querySelectorAll<HTMLElement>('quader-disclosure.guide-more')];
      expect(rows.map((d) => text(d.querySelector('h3 button span:last-child')!))).toEqual(['Ein Image ziehen', 'Install']);
      expect(rows.map((d) => d.getAttribute('lang'))).toEqual([null, 'en']);
    } finally {
      clearTranslations();
    }
  });

  it('R-UI-125 every cell of a table carries its column\'s name, which a narrow page shows when the rows stand as blocks', async () => {
    const r = await renderScreen(GuideView, {
      inputs: {
        sections: [
          {
            id: 'clamav.troubleshooting',
            topic: 'troubleshooting',
            title: 'Troubleshooting',
            html: '<table><thead><tr><th>What <code>freshclam</code> reports</th><th>Why</th><th>What to do</th></tr></thead><tbody><tr><td><code>401</code></td><td>No token</td><td>Put a valid token into the address</td></tr></tbody></table>',
          },
        ],
      },
    });
    const cells = [...r.root.querySelectorAll('.readme tbody td')].map((c) => c.getAttribute('data-label'));
    expect(cells).toEqual(['What freshclam reports', 'Why', 'What to do']);
  });

  it('R-UI-125 a name in a table\'s code breaks only after its underscores, and another code is left as it is', async () => {
    const r = await renderScreen(GuideView, {
      inputs: {
        sections: [
          {
            id: 'go.troubleshooting',
            topic: 'troubleshooting',
            title: 'Troubleshooting',
            html: '<table><thead><tr><th>Status</th><th>Code</th><th>Why</th></tr></thead><tbody><tr><td>400</td><td><code>invalid_module</code></td><td>Not <code>&lt;module&gt;@&lt;version&gt;/</code></td></tr><tr><td>502</td><td><code>upstream_integrity_mismatch</code></td><td><code>GONOSUMDB</code></td></tr></tbody></table>',
          },
        ],
      },
    });
    const codes = [...r.root.querySelectorAll('.readme td code')];
    expect(codes.map((c) => c.innerHTML)).toEqual([
      'invalid_<wbr>module',
      '&lt;module&gt;@&lt;version&gt;/',
      'upstream_<wbr>integrity_<wbr>mismatch',
      'GONOSUMDB',
    ]);
    expect(codes.map((c) => c.classList.contains('guide-name'))).toEqual([true, false, true, false]);
    expect(codes.map((c) => c.textContent)).toEqual(['invalid_module', '<module>@<version>/', 'upstream_integrity_mismatch', 'GONOSUMDB']);
  });

  it('R-UI-125 a word of the prose\'s inline code is one token, a code of several words breaks between them', async () => {
    const long = 'oci://registry.example.com/web/oci-internal/chart';
    const r = await renderScreen(GuideView, {
      inputs: {
        sections: [
          {
            id: 'helm.install',
            topic: 'install',
            title: 'Install',
            html: `<p>Pin one with <code>--version</code>. Run <code>dotnet restore --no-http-cache</code>, name <code>${long}</code>.</p><pre><code>helm pull --version 1.0.0</code></pre>`,
          },
        ],
      },
    });
    const codes = [...r.root.querySelectorAll<HTMLElement>('.readme p code')];
    expect(codes.map((c) => c.classList.contains('guide-token'))).toEqual([true, false, false]);
    expect([...codes[1]!.querySelectorAll('.guide-token')].map((w) => w.textContent)).toEqual(['dotnet', 'restore', '--no-http-cache']);
    expect(codes.map((c) => c.textContent)).toEqual(['--version', 'dotnet restore --no-http-cache', long]);
    expect(r.root.querySelector('.readme pre .guide-token')).toBeNull();
  });
});
