import { InjectionToken } from '@angular/core';
import type { DocPages } from './docs-pages.generated';

/** A page of the documentation site, `<section>/<page>` below /docs/ (R-UI-050). */
export type DocPage = keyof DocPages;

/** The base of the documentation site (R-API-054). */
export const DOCS_BASE = '/docs/';

/**
 * Whether the application's origin serves the documentation site: true at the main installation, which never binds it. The Bastion's
 * web interface serves no `/docs/` and binds it to false, and a view it shares leaves out a link into the documentation, which would
 * answer 404 there (R-UI-050).
 */
export const DOCS_SERVED = new InjectionToken<boolean>('DOCS_SERVED', { providedIn: 'root', factory: () => true });

/**
 * The address of a page of the documentation site, and of a heading on it: the page and the anchor are types generated from
 * docs/manual (docs-pages.generated.ts, go generate ./internal/manual), so a link to a page or a heading that does not exist
 * fails the build. A link opens it in a browser tab of its own (Q-UI-1672).
 */
export function docHref<P extends DocPage>(page: P, anchor?: DocPages[P]): string {
  return DOCS_BASE + page + (anchor ? `#${anchor}` : '');
}

/**
 * The documentation page that explains a screen (R-UI-050, Q-UI-90): the top bar's Documentation opens it, and the documentation's
 * start where no entry matches. The longest matching route prefix wins.
 */
export const HELP_TOPICS: readonly (readonly [route: string, page: DocPage])[] = [
  // The screens of a project (`/projects/<key>/…`, Q-UI-129) are looked up as `/project/…`, whatever the key.
  ['/project', 'administer/projects'],
  ['/project/packages', 'use/packages'],
  // The folders and files of a repository (`/projects/<key>/repositories/<repo>/files/…`) are looked up as `/project/files`.
  ['/project/files', 'formats/files'],
  ['/project/repositories', 'use/repositories'],
  // Set up client of a repository (`/projects/<key>/repositories/<repo>/setup`, R-UI-120) is looked up as `/project/setup`.
  ['/project/setup', 'formats/client-setup'],
  // The tabs Upstream and Downloads of a remote repository (`…/repositories/<repo>/upstream`, `…/downloads`, R-CUR-018) are looked up
  // as `/project/upstream` and `/project/downloads`.
  ['/project/upstream', 'security/remote-curation'],
  ['/project/downloads', 'administer/remote-downloads'],
  // >>> M4b vulnerabilities
  ['/project/vulnerabilities', 'security/vulnerabilities'],
  // <<< M4b vulnerabilities
  ['/project/policies', 'administer/permissions'],
  ['/project/service-accounts', 'administer/projects'],
  // >>> M4 ci
  ['/project/ci', 'use/ci-pipelines'],
  // <<< M4 ci
  ['/projects', 'administer/projects'],
  // The repositories of every project under Your work (R-UI-020, Q-UI-1040).
  ['/repositories', 'use/repositories'],
  ['/search', 'get-started/search'],
  ['/security', 'security/security-dashboard'],
  ['/guides', 'formats/client-setup'],
  // The user settings: the profile with its avatar, the preferences and the sessions (R-UI-029).
  ['/user-settings', 'get-started/sign-in-and-find-your-way'],
  // The tile of one format under Guides (`/guides/<format>`, R-UI-124) opens that format's page; a new format adds its line here, which
  // TestR_UI_050_EveryFormatsGuideOpensItsPage (internal/formats/all) asks of every format a person can create (Q-UI-2430).
  ['/guides/npm', 'formats/npm'],
  ['/guides/nuget', 'formats/nuget'],
  ['/guides/oci', 'formats/container-images'],
  ['/guides/deb', 'formats/apt-packages'],
  ['/guides/ansible', 'formats/ansible-collections'],
  ['/guides/generic', 'formats/files'],
  ['/guides/pub', 'formats/pub'],
  ['/guides/apk', 'formats/apk-packages'],
  ['/guides/cargo', 'formats/cargo'],
  ['/guides/composer', 'formats/composer'],
  ['/guides/conan', 'formats/conan'],
  ['/guides/conda', 'formats/conda'],
  ['/guides/cran', 'formats/cran'],
  ['/guides/go', 'formats/go-modules'],
  ['/guides/helm', 'formats/helm-charts'],
  ['/guides/hex', 'formats/hex'],
  ['/guides/huggingface', 'formats/hugging-face'],
  ['/guides/maven', 'formats/maven'],
  ['/guides/ollama', 'formats/ollama'],
  ['/guides/pypi', 'formats/pypi'],
  ['/guides/rpm', 'formats/rpm'],
  ['/guides/rubygems', 'formats/rubygems'],
  ['/guides/terraform', 'formats/terraform'],
  ['/guides/vsx', 'formats/vsx'],
  ['/user-settings/tokens', 'use/access-tokens'],
  ['/user-settings/connected-accounts', 'administer/ci-provider-connections'],
  // >>> W-26 limits
  ['/user-settings/usage', 'use/usage-and-limits'],
  ['/admin/usage', 'administer/download-limits'],
  ['/admin/limits', 'administer/download-limits'],
  ['/project/usage', 'administer/download-limits'],
  // <<< W-26 limits
  ['/admin/upstream', 'administer/upstream-registries'],
  ['/admin/endpoints', 'operate/endpoints'],
  // >>> M5b bastion
  ['/admin/bastions', 'bastion/set-up-a-bastion'],
  // <<< M5b bastion
  ['/admin/users', 'administer/sign-in-and-identity'],
  ['/admin/groups', 'administer/sign-in-and-identity'],
  ['/admin/service-accounts', 'administer/sign-in-and-identity'],
  ['/admin/settings', 'administer/sign-in-and-identity'],
  ['/admin/settings/general', 'operate/maintenance'],
  // >>> malware
  ['/admin/settings/malware', 'security/malware-scanning'],
  ['/security/malware', 'security/malware-scanning'],
  // <<< malware
  ['/admin/settings/vulnerabilities', 'security/vulnerability-sources'],
  ['/admin/settings/signatures', 'security/signatures'],
  // >>> download-links
  ['/admin/settings/storage', 'operate/storage'],
  ['/admin/settings/outbound-proxies', 'administer/outbound-proxies'],
  ['/admin/settings/client-certificates', 'administer/client-certificates'],
  ['/admin/settings/assistant', 'administer/assistant'],
  ['/admin/settings/property-sets', 'use/properties'],
  // <<< download-links
  ['/security/signatures', 'security/signatures'],
  // The audit log under Security audit, the admin area's screen (R-UI-037).
  ['/security/audit', 'operate/audit-log'],
  ['/admin/tokens', 'administer/tokens'],
  // >>> M4 ci
  ['/admin/ci', 'administer/ci-systems'],
  ['/admin/ci/provisioning', 'administer/provisioning-pipelines'],
  // <<< M4 ci
  ['/admin/permissions', 'administer/permissions'],
  ['/admin/roles', 'administer/permissions'],
  ['/admin/dashboard', 'administer/dashboard'],
  ['/admin/system', 'operate/monitor'],
  ['/admin/system/backups', 'operate/backup-and-restore'],
  ['/admin/audit', 'operate/audit-log'],
  // >>> M4b vulnerabilities
  ['/admin/advisory-sources', 'security/vulnerability-sources'],
  // <<< M4b vulnerabilities
];

/**
 * The tabs of a screen whose help is a page of its own, chosen by the query parameter `tab` of the screen's route: the CI view's
 * Provider connections (R-UI-279) open the page of the provider connections, its other tabs the CI systems' (`HELP_TOPICS`).
 */
export const HELP_TABS: readonly (readonly [route: string, tab: string, page: DocPage])[] = [
  ['/admin/ci', 'providers', 'administer/ci-provider-connections'],
];

/** The documentation's address for a URL of the application: the matching page, or the documentation's start. */
export function helpFor(url: string): string {
  const raw = url.split(/[?#]/, 1)[0] ?? '';
  const tab = new URLSearchParams(/\?([^#]*)/.exec(url)?.[1] ?? '').get('tab');
  const byTab = HELP_TABS.find(([route, t]) => route === raw && t === tab);
  if (byTab) return docHref(byTab[2]);
  const inProject = /^\/projects\/[^/]+(\/.*)?$/.exec(raw);
  // The files, Set up client and a remote's tabs Upstream and Downloads of a repository are looked up without the repository:
  // `/project/files`, `/project/setup`, `/project/upstream`, `/project/downloads`.
  const inner = inProject?.[1]?.replace(/^\/repositories\/[^/]+\/(files|setup|upstream|downloads)(?=\/|$)/, '/$1') ?? '';
  const path = inProject ? `/project${inner}` : raw;
  let best: readonly [string, DocPage] | undefined;
  for (const entry of HELP_TOPICS) {
    const [route] = entry;
    if ((path === route || path.startsWith(route + '/')) && route.length > (best?.[0].length ?? 0)) best = entry;
  }
  return best ? docHref(best[1]) : DOCS_BASE;
}
