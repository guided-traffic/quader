import type { Screen } from './screens';

/**
 * Which screens a run of the render set renders (UI_RENDERS_FORMATS; Q-ARCH-1096, docs/developer/web-ui.md#renders-of-every-screen).
 * A screen is a format's when its ID names the format as a word (`setup-npm-local`, `package-version-deb-details`); every other screen
 * is the same for every format and renders in every run. A format's screens render in a run of a push only as far as its budget names
 * them, unless the run names the format, which Test and Release does when the push changed that format's own code (and for npm, the
 * reference, when it changed shared code or `web/`; `.github/scripts/e2e-legs.sh`, the output `screens` of e2e-scope). The nightly
 * names none and renders every screen.
 *
 *   UI_RENDERS_FORMATS   unset, empty or `all`: every screen; `none`: the screens of no format and every format's budget; a list of
 *                        formats (`npm,deb`): those formats' screens whole, the others' budgets
 */

/** The formats the render set knows, by their IDs: every format internal/formats/all registers (a workflow test holds the list). */
export const FORMATS = ['ansible', 'apk', 'cargo', 'clamav', 'composer', 'conan', 'conda', 'cran', 'deb', 'generic', 'go', 'helm', 'hex', 'huggingface', 'maven', 'npm', 'nuget', 'oci', 'ollama', 'pub', 'pypi', 'rpm', 'rubygems', 'terraform', 'vsx'] as const;
export type Format = (typeof FORMATS)[number];

/** The most pairs of screen and kind of user a format's budget may name: its push cost is this constant, whatever its screens are. */
export const BUDGET_PAIRS = 12;

/**
 * Each format's screens of every push: its creation form, its setup page, its settings, its package and its version, as far as the
 * format has them. A format's other screens render when its own code changed, and every night.
 */
export const BUDGET: Readonly<Record<Format, readonly string[]>> = {
  ansible: ['new-ansible-local', 'setup-ansible-local', 'repository-settings-ansible', 'package-ansible-versions', 'package-version-ansible-details'],
  apk: [
    'new-apk-local',
    'new-apk-remote',
    'new-apk-virtual',
    'setup-apk-local',
    'setup-apk-openwrt',
    'repository-settings-apk-keys',
    'repository-settings-apk-index',
    'package-apk-versions',
    'package-version-apk-details',
  ],
  // The remote's and the virtual's forms, the remote's settings and its tab Upstream, the setup of the public local and the virtual, the
  // local's push line, a gem with its platforms, a version and its details (formats/rubygems.md R-GEMS-023, R-GEMS-024).
  rubygems: [
    'new-rubygems-remote',
    'new-rubygems-virtual',
    'repository-settings-rubygems-remote',
    'repository-rubygems-upstream',
    'setup-rubygems-local',
    'setup-rubygems-virtual',
    'repository-rubygems-local',
    'package-rubygems-versions',
    'package-version-rubygems',
    'package-version-rubygems-details',
  ],
  // The forms of the three classes, the remote's tab Upstream, the virtual's packages, the setup of the virtual and of a public local, a
  // version of each member of the virtual, a version's tab Revisions and its details, and the trash can; the other screens come with them
  // (formats/conan.md R-CONAN-020, R-CONAN-021, R-CONAN-025, R-CONAN-026, R-CONAN-027).
  conan: [
    'new-conan-local',
    'new-conan-remote',
    'new-conan-virtual',
    'repository-conan-upstream',
    'repository-conan-virtual',
    'setup-conan-virtual',
    'setup-conan-local',
    'package-version-conan-local',
    'package-version-conan-cached',
    'package-version-conan',
    'package-version-conan-details',
    'trash-conan',
  ],
  // The remote's form with its preset, a remote's settings, a stored .vsix's signatures, the setup of a remote, of a local with ovsx's publish and
  // of the virtual, the upload with a refusal, an extension with its versions and a version with its details, a local's version with its
  // uploader and its member of the virtual; the other forms and versions and the guide when the format's code changed (formats/vsx.md
  // R-VSX-024, R-VSX-025, R-VSX-034).
  vsx: [
    'new-vsx-remote',
    'repository-settings-vsx-remote',
    'files-vsx-signatures',
    'setup-vsx-remote',
    'package-vsx',
    'package-version-vsx',
    'package-version-vsx-details',
    'repository-vsx-upload',
    'setup-vsx-local',
    'setup-vsx-virtual',
    'package-version-vsx-own',
  ],
  // The form of each class, the local's upload, the setup of the local and the virtual, the settings with the signing key, a package, a
  // release's README and details, and a remote's release; the local's page, the remote's setup, rebar3's, the release's files and the
  // retired release when the format's code changed (formats/hex.md R-HEX-022, R-HEX-023).
  hex: [
    'new-hex-local',
    'new-hex-remote',
    'new-hex-virtual',
    'repository-hex-upload',
    'repository-settings-hex',
    'setup-hex-local',
    'setup-hex-virtual',
    'package-hex',
    'package-version-hex',
    'package-version-hex-details',
    'package-version-hex-cached',
  ],
  conda: [
    'new-conda-local',
    'new-conda-remote',
    'new-conda-remote-terms',
    'new-conda-virtual',
    'setup-conda-local',
    'setup-conda-virtual',
    'repository-conda-upstream',
    'package-conda-versions',
    'package-version-conda',
    'package-version-conda-details',
  ],
  // The forms of a local, a remote with its connection test and a virtual, the setup of a public local and of the virtual, the upload,
  // a package's versions and the one version a remote holds, a version's files and details, and the cleanup rule's release lines
  // (formats/cran.md R-CRAN-023, R-CRAN-024).
  cran: [
    'new-cran-local',
    'new-cran-remote',
    'new-cran-virtual',
    'setup-cran-local',
    'setup-cran-virtual',
    'repository-cran-upload',
    'package-cran-versions',
    'package-cran-cached',
    'package-version-cran',
    'package-version-cran-details',
    'cleanup-editor-cran',
  ],
  rpm: ['new-rpm-local', 'new-rpm-virtual', 'setup-rpm', 'repository-settings-rpm', 'repository-settings-rpm-keys', 'repository-rpm-upload', 'package-rpm', 'package-version-rpm-details', 'package-version-rpm-no-scripts', 'package-version-rpm-scripts'],
  cargo: [
    'new-cargo-local',
    'new-cargo-remote',
    'new-cargo-virtual',
    'setup-cargo-local',
    'setup-cargo-virtual',
    'repository-cargo-local',
    'package-cargo-versions',
    'package-version-cargo',
    'package-version-cargo-details',
  ],
  // The remote's form and its tab Upstream, a version's page and an abandoned one, the virtual's packages, the setup of a public local and
  // an internal virtual repository and the upload with its field Version (formats/composer.md R-COMPOSER-024, R-COMPOSER-025); the virtual's
  // form is the one every format shares.
  composer: [
    'new-composer-remote',
    'repository-composer-upstream',
    'package-version-composer',
    'package-version-composer-details',
    'package-composer-versions',
    'package-version-composer-abandoned',
    'repository-composer-virtual',
    'repository-composer-upload',
    'setup-composer-local',
    'setup-composer-virtual',
  ],
  clamav: ['clamav-setup', 'clamav-databases', 'clamav-database', 'clamav-version-details'],
  deb: ['new-deb-local', 'setup-deb', 'repository-settings-deb', 'repository-settings-deb-keys', 'package-deb', 'package-version-deb-details'],
  generic: ['setup-generic', 'repository-generic', 'repository-settings-generic', 'repository-settings-generic-advanced'],
  go: [
    'new-go-local',
    'new-go-remote',
    'new-go-virtual',
    'setup-go-local',
    'setup-go-virtual',
    'repository-settings-go-remote',
    'package-go-versions',
    'package-version-go',
    'package-version-go-details',
  ],
  helm: ['new-helm-local', 'new-helm-remote', 'setup-helm-local', 'package-helm-versions', 'package-version-helm', 'package-version-helm-details'],
  huggingface: ['new-huggingface-local', 'new-huggingface-remote', 'setup-huggingface', 'package-huggingface-versions', 'package-version-huggingface-files'],
  maven: [
    'new-maven-local',
    'new-maven-remote',
    'new-maven-virtual',
    'setup-maven',
    'package-maven-versions',
    'package-version-maven',
    'package-version-maven-details',
    'package-version-maven-snapshot',
  ],
  npm: ['new-npm-local', 'setup-npm-local', 'repository-settings-npm-local', 'package-npm-versions', 'package-version-npm-details'],
  nuget: ['new-nuget-local', 'setup-nuget', 'repository-settings-nuget-remote', 'package-nuget-versions', 'package-version-nuget', 'package-version-nuget-details'],
  oci: ['new-oci-local', 'setup-oci-local', 'repository-settings-oci-remote', 'package-oci', 'package-version-oci-details'],
  ollama: ['new-ollama-remote', 'setup-ollama-local', 'repository-ollama-remote-details', 'package-ollama-versions', 'package-version-ollama', 'profile-ollama-keys'],
  // The three classes' forms, the remote's with its connection test (formats/pub.md R-PUB-017, R-PUB-018), the setup of the public local
  // and the virtual, the local's publish lines, a package, a version and its details (R-PUB-025, R-PUB-026).
  pub: [
    'new-pub-local',
    'new-pub-remote',
    'new-pub-virtual',
    'setup-pub-local',
    'setup-pub-virtual',
    'repository-pub-local',
    'package-pub-versions',
    'package-version-pub',
    'package-version-pub-details',
  ],
  pypi: [
    'new-pypi-local',
    'new-pypi-remote',
    'setup-pypi-local',
    'package-pypi-versions',
    'repository-pypi-cache',
    'package-version-pypi-cached-yanked',
    'package-version-pypi-files',
    'package-version-pypi-details',
    'package-version-pypi-readme',
  ],
  terraform: [
    'new-terraform-local',
    'setup-terraform-local',
    'setup-terraform-bound',
    'repository-terraform-details',
    'package-terraform-versions',
    'package-version-terraform-details',
    'package-version-terraform-provider',
  ],
};

/** The formats a screen's ID names as words; a screen of one format names one. */
export function formatsOf(id: string): Format[] {
  const words = id.split('-');
  return FORMATS.filter((f) => words.includes(f));
}

/** What a run renders: every screen, or the screens of no format, the budgets and the whole of the formats named. */
export type Selection = 'all' | ReadonlySet<Format>;

export function parseSelection(value: string | undefined): Selection {
  const v = (value ?? '').trim();
  if (v === '' || v === 'all') return 'all';
  if (v === 'none') return new Set();
  const named = v.split(/[\s,]+/).filter((n) => n !== '');
  const unknown = named.filter((n) => !(FORMATS as readonly string[]).includes(n));
  if (unknown.length > 0) {
    throw new Error(`UI_RENDERS_FORMATS=${v}: ${unknown.join(', ')} is no format of the render set (${FORMATS.join(', ')}); or all, or none`);
  }
  return new Set(named as Format[]);
}

/** Whether a run of the selection renders the screen. */
export function rendered(id: string, selection: Selection): boolean {
  if (selection === 'all') return true;
  const [format] = formatsOf(id);
  return format === undefined || selection.has(format) || BUDGET[format].includes(id);
}

/** The run's selection, from UI_RENDERS_FORMATS. */
export const selection: Selection = parseSelection(process.env['UI_RENDERS_FORMATS']);

/**
 * What is wrong with the budgets against the screens: a budget over BUDGET_PAIRS, a budget's screen that does not exist or is another
 * format's, a format with screens and no budget, a screen that names two formats. Empty when nothing is.
 */
export function budgetProblems(screens: readonly Pick<Screen, 'id' | 'kinds'>[]): string[] {
  const problems: string[] = [];
  const byId = new Map(screens.map((s) => [s.id, s]));
  const withScreens = new Set<Format>();
  for (const s of screens) {
    const [first, ...more] = formatsOf(s.id);
    if (more.length > 0) problems.push(`the screen ${s.id} names the formats ${[first, ...more].join(' and ')}; a screen is one format's or none's`);
    if (first !== undefined) withScreens.add(first);
  }
  for (const format of FORMATS) {
    let pairs = 0;
    for (const id of BUDGET[format]) {
      const s = byId.get(id);
      if (s === undefined) {
        problems.push(`the budget of ${format} names ${id}, which is no screen`);
        continue;
      }
      if (formatsOf(id)[0] !== format) problems.push(`the budget of ${format} names ${id}, which is not a screen of ${format}`);
      pairs += s.kinds.length;
    }
    if (pairs > BUDGET_PAIRS) problems.push(`the budget of ${format} renders ${pairs} pairs of screen and kind of user on every push; at most ${BUDGET_PAIRS}`);
    if (withScreens.has(format) && BUDGET[format].length === 0) problems.push(`${format} has screens and no budget: a push would render none of them`);
  }
  return problems;
}
