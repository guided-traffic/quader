import { Injectable, computed, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { describe, it } from 'vitest';
import { LegalApi } from '../app/api/legal-api';
import { ApiError } from '../app/api/problem';
import { FakeLegalApi } from '../app/api/testing/fakes';
import { PackagesApi } from '../app/api/packages-api';
import { FakePackagesApi, ansibleDocsFixture, ansibleFixture, ociFixture } from '../app/api/testing/fakes-packages';
import { FormatCatalog } from '../app/core/format-names';
import { SIGNED_IN } from '../app/core/signed-in';
import { SystemClients } from '../app/core/system-clients';
import { app, expectState, openInPage, stable } from '../app/testing/states';
import { LegalStore } from '../app/core/legal-store';
import { BastionApp } from './app';
import { BastionState, PublicRepository } from './data/answers';
import { BastionProjects } from './data/projects';
import { BastionRepositories } from './data/repositories';
import { BastionStateStore } from './data/state';
import { BastionFormatCatalog, BastionSystemClients } from './data/reads';
import { PackageListPage } from './pages/package-list-page';
import { PackagePage, VersionPage } from './pages/package-pages';
import { ProjectRepositoriesPage } from './pages/project-repositories-page';
import { RepositoryPage } from './pages/repository-page';

/**
 * The Bastion's pages in a browser (api-and-ui.md R-UI-227 to R-UI-229, rule 11 of projektplan/rules.md): the shell with an old state and with no
 * catalogue to show, a project's packages, a package, an npm version with its README, an image and an Ansible collection's documentation, each against
 * the main installation's in-memory fakes (the same shapes the catalogue holds) and the Bastion's own bindings, measured by the render
 * set's layout checks at 390 and 1,440 px (`make ui-states`); `UI_STATES_PICTURES=1` writes the pictures. The Bastion's reads of
 * `/ui/data/v1/` are R-UI-228's spec; here the views read the fakes, as the main installation's states do.
 */

/** The state store as a page reads it, held at one answer: a fresh state with the documentation on (R-BAS-126) unless a state sets another. */
@Injectable()
class HeldState {
  readonly answer = signal<BastionState | null>({ confirmedAt: '2026-11-26T09:00:00Z', staleAfterSeconds: 3600, stale: false, docs: true, timeFormat: 'dmy-weekday', theme: 'warm' });
  readonly failureValue = signal<ApiError | null>(null);
  readonly state = this.answer.asReadonly();
  readonly failure = this.failureValue.asReadonly();
  readonly notReady = computed(() => this.failureValue()?.problem?.code === 'not_ready');
  readonly off = computed(() => this.failureValue()?.status === 404);
  readonly settled = computed(() => this.answer() !== null || this.failureValue() !== null);
  readonly repositoriesShown = computed(() => !(this.answer()?.hideRepositories ?? false));
  refresh(): Promise<void> {
    return Promise.resolve();
  }
  ready(): Promise<void> {
    return Promise.resolve();
  }
}

/** The public repositories of the fakes' project `web` as the Bastion's data path names them (bastion.md R-BAS-129, R-BAS-132). */
const PUBLIC: readonly PublicRepository[] = [
  { name: 'web/oci-local', format: 'oci', class: 'local', description: '' },
  { name: 'web/npm-local', format: 'npm', class: 'local', description: 'The npm packages of the web team, built by its pipelines.' },
  { name: 'web/npm-remote', format: 'npm', class: 'remote', description: '' },
  { name: 'web/debian-internal-packages-for-bookworm-and-trixie', format: 'deb', class: 'local', description: '' },
  { name: 'web/files', format: 'generic', class: 'local', description: '' },
];

/** The Bastion's repositories held at the fakes' answer, without a request. */
class HeldRepositories {
  list(): Promise<readonly PublicRepository[]> {
    return Promise.resolve(PUBLIC);
  }
  one(project: string, key: string): Promise<PublicRepository | null> {
    return Promise.resolve(PUBLIC.find((r) => r.name === `${project}/${key}`) ?? null);
  }
}

/** The fakes' project by its name, without a request. */
class HeldProjects {
  list(): Promise<readonly { key: string; displayName: string; description: string }[]> {
    return Promise.resolve([{ key: 'web', displayName: 'Web platform', description: 'Packages and images of the web team.' }]);
  }
  async named(key: string): Promise<{ key: string; displayName: string; description: string }> {
    return (await this.list()).find((p) => p.key === key) ?? { key, displayName: key, description: '' };
  }
}

/** The image of the fakes (fakes-packages.ts): two platforms, layers, findings, signatures. */
const oci = (get: <A>(token: abstract new (...args: never[]) => A) => A): void => ociFixture(get(PackagesApi) as FakePackagesApi);

const providers = [
  { provide: FormatCatalog, useClass: BastionFormatCatalog },
  { provide: SystemClients, useClass: BastionSystemClients },
  { provide: SIGNED_IN, useValue: signal(false).asReadonly() },
  { provide: BastionStateStore, useClass: HeldState },
  { provide: BastionRepositories, useClass: HeldRepositories },
  { provide: BastionProjects, useClass: HeldProjects },
];

async function shell(state: BastionState | null, failure: ApiError | null): Promise<void> {
  await app({
    providers,
    setup: (get) => {
      (get(LegalApi) as FakeLegalApi).pagesResult = {
        imprint: { html: '<p>Example Operations GmbH</p>', lang: 'de' },
        privacy: { html: '<p>Privacy</p>', lang: 'en' },
      };
    },
  });
  const held = TestBed.inject(BastionStateStore) as unknown as HeldState;
  held.answer.set(state);
  held.failureValue.set(failure);
  const fixture = TestBed.createComponent(BastionApp);
  // The shell's global styles are scoped to the root element (_shell.scss): the test's host stands inside one, as the page's does,
  // marked as the states' page so that the next state removes it.
  const root = document.createElement('quader-root');
  root.setAttribute('data-quader-states-page', '');
  root.style.cssText = 'display: block; block-size: 100%;';
  document.body.append(root);
  root.append(fixture.nativeElement as HTMLElement);
  await stable(fixture);
  await TestBed.inject(LegalStore).refresh();
  await stable(fixture);
}

describe("the Bastion's pages in a browser (R-UI-227, R-UI-229, R-UI-230)", () => {
  it('the shell with an old state: the band, the footer with the legal links and As of', async () => {
    await expectState('bastion-shell-stale', () =>
      shell({ confirmedAt: '2026-11-26T07:15:00Z', staleAfterSeconds: 3600, stale: true, docs: true, timeFormat: 'dmy-weekday', theme: 'warm' }, null),
    );
  });

  // The bar with its list open: the language in force marked, the button and the toggle beside it at 390 px too.
  it('the top bar with the list of languages', async () => {
    const meta = document.createElement('meta');
    meta.name = 'quader-locales';
    meta.content = 'en de';
    document.head.append(meta);
    try {
      await expectState('bastion-language-menu', async () => {
        await shell({ confirmedAt: '2026-11-26T09:00:00Z', staleAfterSeconds: 3600, stale: false, docs: true, timeFormat: 'dmy-weekday', theme: 'warm' }, null);
        document.querySelector<HTMLButtonElement>('.language-button')!.click();
        await stable();
      });
    } finally {
      meta.remove();
    }
  });

  it('the shell of a Bastion that has no catalogue to show yet', async () => {
    const notReady = new ApiError(503, { type: 'about:blank', title: 'Service Unavailable', status: 503, code: 'not_ready' }, null, 30);
    await expectState('bastion-not-ready', () => shell(null, notReady));
  });

  it("a project's packages", async () => {
    await expectState('bastion-package-list', () => openInPage(PackageListPage, { project: 'web' }, { providers }));
  });

  // R-UI-273: a project's repositories, a long key among them, and a repository's images with their Pull.
  it("a project's repositories", async () => {
    await expectState('bastion-project-repositories', () => openInPage(ProjectRepositoriesPage, { project: 'web' }, { providers }));
  });

  it("a repository's images", async () => {
    await expectState('bastion-repository-images', () =>
      openInPage(RepositoryPage, { project: 'web', key: 'oci-local' }, { providers, setup: oci }),
    );
  });

  it("a package's versions", async () => {
    await expectState('bastion-package-oci', () =>
      openInPage(PackagePage, { project: 'web', format: 'oci', name: 'team/app' }, { providers, setup: oci }),
    );
  });

  // The fakes' npm version holds no vulnerability report, so its tab Vulnerabilities is not drawn here; the findings' state is open
  // (R-UI-230).
  it('an npm version with its README', async () => {
    await expectState('bastion-version-npm', () =>
      openInPage(VersionPage, { project: 'web', format: 'npm', name: '@team-a/ui', version: '1.4.0' }, { providers }),
    );
  });

  it('an image', async () => {
    await expectState('bastion-version-image', () =>
      openInPage(VersionPage, { project: 'web', format: 'oci', name: 'team/app', version: '1.2.0' }, { providers, setup: oci }),
    );
  });

  // The switch docs off (R-BAS-126): the collection opens on its facts, no tab of its documentation.
  it("an Ansible collection with the documentation switched off", async () => {
    await expectState('bastion-version-ansible-docs-off', () =>
      openInPage(VersionPage, { project: 'web', format: 'ansible', name: 'acme.tools' }, {
        providers,
        setup: (get) => {
          (get(BastionStateStore) as unknown as HeldState).answer.set({
            confirmedAt: '2026-11-26T09:00:00Z',
            staleAfterSeconds: 3600,
            stale: false,
            docs: false,
            timeFormat: 'dmy-weekday',
            theme: 'warm',
          });
          const fake = get(PackagesApi) as FakePackagesApi;
          ansibleFixture(fake);
          ansibleDocsFixture(fake);
        },
      }),
    );
  });

  it("an Ansible collection's documentation", async () => {
    await expectState('bastion-version-ansible', () =>
      openInPage(VersionPage, { project: 'web', format: 'ansible', name: 'acme.tools' }, {
        providers,
        setup: (get) => {
          const fake = get(PackagesApi) as FakePackagesApi;
          ansibleFixture(fake);
          ansibleDocsFixture(fake);
        },
      }),
    );
  });
});
