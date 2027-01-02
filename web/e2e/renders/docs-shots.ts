import { existsSync, readFileSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { Locator, Page, expect } from '@playwright/test';
import { locale, root, theme } from './paths';
import { settle } from './settle';
import { Kind } from './seed';
import { recompress } from './webp';

/**
 * The screenshots of the documentation (R-UI-276, Q-UI-1674): each is the region of a screen of screens.ts, in a state of its walk,
 * as one kind of user, at 1,024 px, taken from the render seed by `make docs-shots` (docs-shots.spec.ts) into docs/manual/shots as
 * `<id>.light.webp`, `<id>.dark.webp` and `<id>.aria`, the region's accessibility snapshot with its times and digests masked. A page
 * shows it as `![alt](../shots/<id>.light.webp)`. The renders of `make ui-renders` compare the snapshot of the same region in the same
 * state with the committed one (staleDocsShots), so a change of a screen's text or structure fails its leg of the job ui-layout until
 * the shot is taken again. A change of colour alone is not caught.
 */
export interface DocsShot {
  /** The file name below docs/manual/shots, lower-case words joined by hyphens. */
  readonly id: string;
  /** The screen of screens.ts. */
  readonly screen: string;
  /** The kind of user the screen is taken as; one of the screen's kinds. */
  readonly kind: Kind;
  /** The state of the screen's walk; '' is the screen as it opens. */
  readonly state: string;
  /** The region to crop, a selector of one element. */
  readonly region: string;
  /** The most of the region's height the picture shows, from its top, in CSS px; the default is MAX_SHOT_HEIGHT. */
  readonly height?: number;
  /** Whether the snapshot masks numbers and their size units too: for a screen whose figures the seed derives from the time it runs. */
  readonly maskNumbers?: boolean;
  /** Texts of the snapshot that the time of the run decides and no other mask covers, each replaced by a word. */
  readonly masks?: readonly (readonly [RegExp, string])[];
  /**
   * A text the region shows once the screen's last call is answered, waited for before the snapshot: for a call that starts after a
   * debounce longer than the settle's quiet time (the policy editor's preview waits 500 ms), which a snapshot otherwise races.
   */
  readonly ready?: string;
}

/** The integrity tile of the storage summary: "Checking" while the hourly scrub has not yet read every blob of its window, "Verified"
 *  once it has, so which of the two a run sees depends on the blobs the seed wrote since the last scrub. A finding (damaged, missing)
 *  is not masked. */
const SCRUB_STATE: readonly [RegExp, string] = [/\bIntegrity (?:Checking|Verified)\b/g, 'Integrity <scrub>'];

/**
 * How many repositories the shared render seed holds, which every format that seeds one more repository changes: the count of a
 * project's repositories, the count a grant to every repository reads, and the buttons a policy editor offers for the repositories of
 * its project. A shot that shows them would turn stale with every new format's seed (three retakes of ci-view in a row), so they are
 * masked; what the shot documents is the screen, not the seed's size.
 */
const REPOSITORY_COUNT: readonly [RegExp, string] = [/\b(Repositories|read) \d+\b/g, '$1 <count>'];
/**
 * What a project or a repository stores: on a reused render instance a remote holds what earlier passes fetched ("upstream" read 0 B in
 * the committed shot and 107.6 MiB later), so the shots that list projects or remotes with their size mask it.
 */
const STORED_SIZE: readonly [RegExp, string] = [/\b\d+(?:\.\d+)? (?:B|KiB|MiB|GiB|TiB)\b/g, '<size>'];
/** How many records an advisory source holds, which the seed of every format with advisories or runtimes adds to. */
const SOURCE_RECORDS: readonly [RegExp, string] = [/\bRecords [\d,]+/g, 'Records <count>'];
const PROJECT_REPOSITORY_BUTTONS: readonly [RegExp, string] = [
  /^( *)- button "Add selector [^"]+"\n(?:\1- button "Add selector [^"]+"\n)*/gm,
  '$1- button "Add selector <repository>"\n',
];

/** How long the check waits for a shot's region to show; the screens refresh themselves (R-UI-213), so no reload is needed. */
export const REGION_TIMEOUT = 90_000;

/** The default bound of a shot's height: a picture stays a part of a screen, and within the docs' 64 KiB. */
export const MAX_SHOT_HEIGHT = 560;

/** The width of every shot: the narrowest window with the pinned sidebar, as the reader of the documentation mostly has it. */
export const SHOT_WIDTH = 1024;

/** The language of every shot: the manual's. The German pass of the renders shows the same screens in German, so it compares none. */
export const SHOT_LOCALE = 'en';

/**
 * The theme of every shot: Warm, the factory theme (make docs-shots refuses another). A pass in Cold (UI_RENDERS_THEME=cold) compares
 * none: the shots of the preferences and the general settings, which name the theme, would all be stale.
 */
export const SHOT_THEME = 'warm';

export const docsShots: readonly DocsShot[] = [
  // Curating a remote repository (docs/manual/security/remote-curation.md): an npm remote's tab Upstream with a package opened.
  {
    id: 'remote-upstream-package',
    screen: 'repository-npm-remote-upstream',
    kind: 'power',
    state: 'package',
    region: 'main quader-remote-upstream quader-data-table >> nth=0',
  },
  // A Terraform remote's tab Upstream with the guide under the lookup open (R-CUR-029).
  { id: 'remote-upstream-name-guide', screen: 'repository-terraform-upstream-guide', kind: 'power', state: 'guide', region: 'main quader-remote-upstream form.search' },
  // Security and compliance (docs/manual/security/): one region of the screen each page works on.
  { id: 'vulnerabilities-report', screen: 'vulnerabilities', kind: 'plain', state: '', region: 'main quader-vulnerability-report', maskNumbers: true },
  // Findings of one severity follow the order the scan job wrote them, and a packed tarball's size differs between machines by a few
  // bytes: the shots that show advisories' numbers or a package's size mask numbers.
  { id: 'vulnerabilities-version', screen: 'package-version-npm-graded', kind: 'plain', state: '', region: 'main quader-package-vulnerabilities', maskNumbers: true },
  { id: 'security-dashboard', screen: 'security', kind: 'auditor', state: '', region: 'main quader-vulnerability-report', maskNumbers: true },
  { id: 'signatures-version', screen: 'package-version-signatures', kind: 'plain', state: '', region: 'main quader-version-signatures' },
  // Its figures count every artifact of the instance and its scans, which grow with whatever the instance has stored before the run.
  { id: 'malware-settings', screen: 'admin-settings-malware', kind: 'admin', state: '', region: 'main quader-malware-settings', maskNumbers: true },
  // The assistant's settings (docs/manual/administer/assistant.md): the render seed's endpoint, model and limits.
  { id: 'assistant-settings', screen: 'admin-assistant', kind: 'admin', state: '', region: 'main quader-agent-settings' },
  // What each user used: the render seed's usage rows, written relative to the day; a seed of an earlier day stays, so the sums grow.
  { id: 'assistant-usage', screen: 'admin-assistant-usage', kind: 'admin', state: '', region: 'main quader-agent-usage-page', maskNumbers: true },
  { id: 'advisory-sources', screen: 'admin-advisory-sources', kind: 'admin', state: '', region: 'main quader-vulnerability-sources', masks: [SOURCE_RECORDS] },
  // Get started and Use (docs/manual/get-started/, docs/manual/use/).
  { id: 'sign-in', screen: 'login', kind: 'anonymous', state: '', region: 'main', height: 548 },
  { id: 'shell-project', screen: 'repository-npm-local', kind: 'plain', state: '', region: 'body' },
  { id: 'search-open', screen: 'search-field', kind: 'power', state: 'search-empty', region: 'body', height: 520, masks: [REPOSITORY_COUNT, STORED_SIZE] },
  // The tab Files for `setup` (R-UI-015): the seed's files of search-files.ts on every rung of the ladder; sizes and ages masked.
  // Bounded to its first rows: the manual's shots share 6 MiB (internal/manual).
  { id: 'search-files', screen: 'search-results-files', kind: 'plain', state: '', region: 'main quader-search-files', maskNumbers: true, height: 250 },
  { id: 'repository-images', screen: 'repository-oci', kind: 'plain', state: '', region: 'main' },
  { id: 'packages-install', screen: 'packages-row-menu', kind: 'plain', state: 'row-menu', region: 'body' },
  // The assistant's panel beside the form it filled (docs/manual/use/assistant.md): the drawer of a window narrower than 80 rem.
  { id: 'assistant-panel', screen: 'new-npm-assistant', kind: 'power', state: 'filled', region: 'body' },
  { id: 'package-version', screen: 'package-version-npm', kind: 'plain', state: '', region: 'main', maskNumbers: true },
  // A model's version page (docs/manual/formats/container-images.md#models): its facts beside the size, its files by their roles.
  { id: 'oci-model-version', screen: 'package-version-oci-model-docker', kind: 'plain', state: '', region: 'main', maskNumbers: true },
  // A public package's panel Badge (docs/manual/use/status-badges.md): the pictures and their Markdown on the profile's Bastion.
  { id: 'package-badge', screen: 'package-nuget-badge', kind: 'plain', state: 'badge', region: '.badge-panel' },
  // Sharing a file by link (docs/manual/formats/files.md): the dialog of a generic file's links after Create link, the new link at each
  // address and the file's links in every state, the caller's and another's, one paused. The downloads of the live link reach the list within a run or not: numbers masked.
  {
    id: 'file-share-link',
    screen: 'files-share-link',
    kind: 'power',
    state: 'created',
    region: 'quader-file-link-dialog',
    maskNumbers: true,
    // The link the seed made is random in every run.
    masks: [[/qdr_lnk_[0-9A-Za-z<>]+/g, 'qdr_lnk_<link>']],
  },
  // Cutting an avatar (docs/manual/get-started/sign-in-and-find-your-way.md): the crop dialog with a chosen photo.
  { id: 'avatar-crop', screen: 'profile-avatar', kind: 'plain', state: 'crop', region: 'quader-picture-dialog', height: 600 },
  { id: 'tokens-list', screen: 'profile-tokens', kind: 'plain', state: '', region: 'main quader-profile-tokens' },
  { id: 'usage-page', screen: 'profile-usage', kind: 'plain', state: '', region: 'main section[aria-labelledby="own-limits"]', maskNumbers: true },
  // The format pages (docs/manual/formats/): each shows Set up client of one of its repositories as it opens, the client, the token
  // and the first step, or for a format whose repository is a remote alone its creation form's upstream. A new format adds its own
  // entry here and at most one more.
  { id: 'setup-npm', screen: 'setup-npm-virtual', kind: 'power', state: '', region: 'main quader-client-setup' },
  { id: 'setup-nuget', screen: 'setup-nuget', kind: 'power', state: '', region: 'main quader-client-setup' },
  { id: 'setup-oci', screen: 'setup-oci-local', kind: 'power', state: '', region: 'main quader-client-setup' },
  { id: 'setup-deb', screen: 'setup-deb', kind: 'power', state: '', region: 'main quader-client-setup' },
  // A Debian remote's upstream keys (docs/manual/formats/apt-packages.md): the preset's keys by user ID and created date.
  { id: 'deb-remote-keys', screen: 'repository-settings-deb-remote', kind: 'admin', state: 'sections', region: 'main [data-testid="upstream-keys"]' },
  { id: 'setup-ansible', screen: 'setup-ansible-virtual', kind: 'power', state: '', region: 'main quader-client-setup' },
  { id: 'setup-generic', screen: 'setup-generic', kind: 'power', state: '', region: 'main quader-client-setup' },
  { id: 'setup-terraform', screen: 'setup-terraform-bound', kind: 'power', state: 'terraform', region: 'main quader-client-setup' },
  // A Hugging Face remote's upstream as it is created: the Hub, the optional token and the largest file in Upstream details (R-HF-014),
  // which sits below the further hosts and the cache periods, so the picture is taller than the default.
  { id: 'setup-ollama', screen: 'setup-ollama-local', kind: 'power', state: 'bound', region: 'main quader-client-setup' },
  { id: 'setup-pypi', screen: 'setup-pypi-local', kind: 'power', state: '', region: 'main quader-client-setup' },
  // Its one more: a version's files, each wheel by the Python and the platform its tags name (formats/pypi.md R-PYPI-021).
  { id: 'pypi-files', screen: 'package-version-pypi-files', kind: 'plain', state: '', region: 'main quader-data-table.pypi-files', maskNumbers: true },
  { id: 'setup-helm', screen: 'setup-helm-local', kind: 'power', state: '', region: 'main quader-client-setup' },
  { id: 'setup-go', screen: 'setup-go-local', kind: 'power', state: '', region: 'main quader-client-setup', height: 660 },
  { id: 'setup-maven', screen: 'setup-maven', kind: 'power', state: '', region: 'main quader-client-setup', height: 660 },
  { id: 'setup-cargo', screen: 'setup-cargo-virtual', kind: 'power', state: '', region: 'main quader-client-setup', height: 660 },
  { id: 'setup-apk', screen: 'setup-apk-local', kind: 'power', state: '', region: 'main quader-client-setup', height: 660 },
  { id: 'setup-rpm', screen: 'setup-rpm', kind: 'power', state: '', region: 'main quader-client-setup', height: 660 },
  // Its one more: the signing keys during a rotation (docs/manual/formats/rpm.md, R-RPM-008): the command every client runs to fetch the
  // key file again, the primary and the announced next key, a generated key's Key created an hour before its state (Q-UI-2574).
  { id: 'rpm-signing-keys', screen: 'repository-settings-rpm-keys', kind: 'admin', state: 'keys', region: 'main quader-repository-signing-keys', height: 640 },
  { id: 'setup-composer', screen: 'setup-composer-virtual', kind: 'power', state: '', region: 'main quader-client-setup', height: 660 },
  { id: 'setup-conda', screen: 'setup-conda-virtual', kind: 'power', state: '', region: 'main quader-client-setup', height: 660 },
  { id: 'setup-rubygems', screen: 'setup-rubygems-virtual', kind: 'power', state: '', region: 'main quader-client-setup', height: 660 },
  // A Conan virtual's client setup (docs/manual/formats/conan.md): the remote over ConanCenter's, the login and the install.
  { id: 'setup-conan', screen: 'setup-conan-virtual', kind: 'power', state: '', region: 'main quader-client-setup', height: 660 },
  // A CRAN local's creation form (docs/manual/formats/cran.md): the class and the key.
  { id: 'new-cran', screen: 'new-cran-local', kind: 'power', state: 'opened', region: 'main', height: 640 },
  // A Hex local's creation form (docs/manual/formats/hex.md): the class and the key.
  { id: 'new-hex', screen: 'new-hex-local', kind: 'power', state: 'opened', region: 'main', height: 640 },
  // A Hex virtual's client setup (docs/manual/formats/hex.md): the token in HEX_REPOS_KEY, Mix's hexpm set to the repository.
  { id: 'setup-hex', screen: 'setup-hex-virtual', kind: 'power', state: '', region: 'main quader-client-setup', height: 660 },
  // A CRAN virtual's client setup (docs/manual/formats/cran.md): the token in ~/.netrc, the repository named CRAN in ~/.Rprofile.
  { id: 'setup-cran', screen: 'setup-cran-virtual', kind: 'power', state: '', region: 'main quader-client-setup', height: 660 },
  // A VS Code extension remote's creation form (docs/manual/formats/vsx.md): the class Remote chosen, Open VSX as its upstream.
  { id: 'new-vsx', screen: 'new-vsx-remote', kind: 'power', state: 'presets', region: 'main', height: 640 },
  // Set up client of a VS Code extension remote (docs/manual/formats/vsx.md): VSCodium's variables under the level line and VS Code's sentence.
  { id: 'setup-vsx', screen: 'setup-vsx-remote', kind: 'power', state: '', region: 'main quader-client-setup', height: 660 },
  { id: 'setup-pub', screen: 'setup-pub-virtual', kind: 'power', state: '', region: 'main quader-client-setup', height: 660 },
  { id: 'new-huggingface', screen: 'new-huggingface-remote', kind: 'power', state: 'upstream-details', region: 'main quader-upstream-settings', height: 940 },
  // A dataset's commit (docs/manual/formats/hugging-face.md#datasets): its dataset card, the licence, the tasks and the rows on the facts line.
  { id: 'huggingface-dataset', screen: 'package-version-huggingface-dataset-card', kind: 'plain', state: '', region: 'main', height: 900, maskNumbers: true },
  // A generic remote's upstream whose folder the test was refused with 404: the result offers to try a file (formats/generic.md R-GENERIC-031).
  { id: 'new-generic-remote', screen: 'new-generic-remote', kind: 'power', state: 'test-folder-refused', region: 'main quader-upstream-settings', height: 1240 },
  // A Terraform remote's keys for module sources in Upstream details (formats/terraform.md R-TF-017): host keys and an S3 key typed.
  { id: 'terraform-module-sources', screen: 'new-terraform-remote-sources', kind: 'power', state: 'source-access-filled', region: 'main quader-source-access', height: 1240 },
  // Its one more: the key rotation of a Terraform repository with a next key that has three versions left to sign. The seed generates
  // the keys per run, so the opened key's armored block is masked; its fingerprint and key ID stand behind the key's button (R-UI-283).
  {
    id: 'terraform-key-rotation',
    screen: 'repository-terraform-keys',
    kind: 'admin',
    state: 'next',
    region: 'main quader-terraform-signing-keys',
    masks: [
      [/-----BEGIN PGP PUBLIC KEY BLOCK-----[\s\S]*?-----END PGP PUBLIC KEY BLOCK-----/g, '<public key>'],
    ],
  },
  // And a provider version's documentation (R-TF-023), the index of the pages its publish carried.
  {
    id: 'terraform-provider-docs',
    screen: 'package-version-terraform-provider-docs',
    kind: 'plain',
    state: '',
    region: 'main quader-terraform-docs',
  },
  // And a module version's submodule with its README (R-TF-022).
  {
    id: 'terraform-submodule',
    screen: 'package-version-terraform-submodule',
    kind: 'plain',
    state: '',
    region: 'main quader-terraform-module-views',
  },
  // And the inputs and outputs a module version's .tf files declare (R-TF-022, Q-TF-90).
  {
    id: 'terraform-inputs',
    screen: 'package-version-terraform-inputs',
    kind: 'plain',
    state: '',
    region: 'main quader-terraform-interface',
  },
  // Administer, access (docs/manual/administer/): one screen of each page, as an Owner of the project or an administrator.
  { id: 'project-members', screen: 'members', kind: 'power', state: '', region: 'main quader-project-members-page' },
  {
    id: 'policy-editor',
    screen: 'policy',
    kind: 'power',
    state: '',
    region: 'main quader-policy-editor',
    height: 476,
    ready: 'Repositories covered now',
    masks: [PROJECT_REPOSITORY_BUTTONS],
  },
  { id: 'admin-user', screen: 'admin-user', kind: 'admin', state: '', region: 'main quader-user-detail', height: 530 },
  { id: 'admin-group-external', screen: 'admin-group-external', kind: 'admin', state: '', region: 'main quader-group-detail', height: 560 },
  { id: 'admin-tokens', screen: 'admin-tokens', kind: 'admin', state: '', region: 'main quader-token-admin', height: 433 },
  // SCIM provisioning (docs/manual/administer/scim-provisioning.md): the section with an issued token, as the walk answers it.
  { id: 'scim-settings', screen: 'admin-settings-auth-scim', kind: 'admin', state: 'issued', region: 'main quader-scim-section', height: 200 },
  { id: 'explain-access', screen: 'explain', kind: 'admin', state: 'ownership', region: 'main quader-explain-page quader-explanation ol.steps', height: 230 },
  {
    id: 'ci-mapping-editor',
    screen: 'project-ci-mapping',
    kind: 'power',
    state: '',
    region: 'main section.card[aria-labelledby="ci-m-condition"]',
    height: 530,
  },
  // CI systems (docs/manual/administer/ci-systems.md, use/ci-jobs.md, use/ci-pipelines.md): the issuers and whether projects may use
  // them, a new GitHub issuer with its hosts and a passed connection test, another CI system with its recipe, and a Bitbucket issuer's
  // mappings with the note that the CI system does not confirm a protected branch.
  { id: 'ci-issuers', screen: 'admin-ci-issuers', kind: 'admin', state: '', region: 'main quader-ci-issuer-list', height: 420 },
  // The CI view (docs/manual/administer/ci-systems.md): the pipelines with the first row opened.
  { id: 'ci-view', screen: 'admin-ci-states', kind: 'admin', state: 'expanded', region: 'main quader-ci-pipeline-list', height: 560, masks: [REPOSITORY_COUNT] },
  // The provisioning pipelines (docs/manual/administer/provisioning-pipelines.md): the choices with what each administers.
  { id: 'ci-provisioning', screen: 'admin-ci-provisioning-rows', kind: 'admin', state: 'rows', region: 'main quader-ci-provisioning-list', height: 520 },
  { id: 'ci-issuer-new', screen: 'admin-ci-new-systems', kind: 'admin', state: 'github', region: 'main quader-ci-issuer-form', height: 963 },
  { id: 'ci-issuer-recipe', screen: 'admin-ci-new-systems', kind: 'admin', state: 'generic', region: 'main quader-ci-issuer-form', height: 520 },
  { id: 'ci-mapping-unconfirmed', screen: 'admin-ci-issuer-unconfirmed', kind: 'admin', state: '', region: 'main quader-ci-mapping-list', height: 420 },
  // The delegations of an issuer's mappings (docs/manual/administer/ci-systems.md, R-CI-023): the tab with the seed's two.
  { id: 'ci-delegations', screen: 'admin-ci-delegations', kind: 'admin', state: '', region: 'main quader-ci-delegation-list', height: 360 },
  // The provider connections (docs/manual/administer/ci-provider-connections.md); the callback URLs carry the instance's origin.
  {
    id: 'ci-provider-connections',
    screen: 'ci-providers',
    kind: 'admin',
    state: 'listed',
    region: 'main quader-ci-provider-list',
    height: 420,
    masks: [[/https:\/\/localhost:\d+/g, 'https://<origin>']],
  },
  // Administer: repositories and content (docs/manual/administer/): the screen each page works on.
  { id: 'virtual-members', screen: 'repository-settings-npm-virtual', kind: 'power', state: '', region: 'main quader-virtual-members' },
  { id: 'remote-upstream-test', screen: 'upstream-oci', kind: 'power', state: 'test-accepted', region: 'main quader-upstream-settings' },
  // A mirror's section of a remote's settings (docs/manual/administer/mirror.md): a bounded mirror between two passes, answered in the browser.
  { id: 'remote-mirror', screen: 'files-mirror-delete', kind: 'admin', state: 'mirror-settings', region: 'main quader-disclosure#mirror', height: 640 },
  { id: 'remote-downloads', screen: 'repository-npm-remote-downloads', kind: 'power', state: 'queue', region: 'main quader-remote-downloads' },
  { id: 'upstream-registries', screen: 'admin-upstream', kind: 'admin', state: '', region: 'main quader-upstream-registries', masks: [STORED_SIZE] },
  { id: 'download-limits-rules', screen: 'admin-limits', kind: 'admin', state: '', region: 'main quader-limits-frame' },
  { id: 'download-links', screen: 'admin-settings-storage-links', kind: 'admin', state: '', region: 'main quader-storage-download-links' },
  // Outbound proxies (docs/manual/administer/outbound-proxies.md): the list with both defaults set, and the editor of a proxy with its details open.
  { id: 'outbound-proxies', screen: 'admin-outbound-proxies', kind: 'admin', state: 'defaults', region: 'main quader-outbound-proxies-page' },
  { id: 'outbound-proxy-editor', screen: 'admin-outbound-proxy-editor', kind: 'admin', state: '', region: 'main form.proxy-editor' },
  // Client certificates (docs/manual/administer/client-certificates.md): the list with a certificate that ended and one that ends soon, and a
  // remote's Upstream details naming one and sending custom headers.
  { id: 'client-certificates', screen: 'admin-client-certificates', kind: 'admin', state: 'list', region: 'main quader-client-certificates-page' },
  { id: 'remote-client-certificate', screen: 'repository-settings-npm-remote-mtls', kind: 'admin', state: 'mtls', region: 'main quader-upstream-settings .upstream-identity' },
  // Cleanup rules (docs/manual/administer/cleanup-rules.md): a repository's tab Cleanup with its rules, scheduled versions and runs, and the
  // editor of a new rule.
  { id: 'cleanup-tab', screen: 'cleanup-tab-npm', kind: 'power', state: '', region: 'main quader-repository-cleanup' },
  {
    id: 'trash-can',
    screen: 'trash-repository',
    kind: 'power',
    state: '',
    region: 'main quader-repository-trash',
    // The days a deletion is still kept count down from the seed's run (R-UI-014).
    masks: [[/\b\d+\s+more days?\b/g, '<days> more days']],
  },
  { id: 'cleanup-editor', screen: 'cleanup-editor-npm', kind: 'power', state: '', region: 'main form.cleanup-editor' },
  { id: 'admin-dashboard', screen: 'admin-dashboard', kind: 'admin', state: '', region: 'main quader-dashboard', maskNumbers: true, masks: [SCRUB_STATE] },
  // Bastion (docs/manual/bastion/): the card of a healthy registration opened, a card's open signs, the section Limits of one that warns, the row of the
  // direct reads with the connections a Bastion cannot read, and a project's packages on a Bastion's web interface.
  { id: 'bastion-card', screen: 'admin-bastions-states', kind: 'admin', state: 'open', region: 'main quader-bastion-card >> nth=0', height: 690 },
  { id: 'bastion-signs', screen: 'admin-bastions-signs', kind: 'admin', state: 'open', region: 'main quader-bastion-card >> nth=0 >> quader-bastion-signs' },
  { id: 'bastion-limits', screen: 'admin-bastions-limits', kind: 'admin', state: 'open', region: 'main quader-bastion-card >> nth=0 >> quader-bastion-limits' },
  { id: 'bastion-handover', screen: 'admin-bastions', kind: 'admin', state: 'reasons', region: 'main quader-bastion-card >> nth=0 >> quader-bastion-handover' },
  { id: 'bastion-package', screen: 'bastion-package', kind: 'anonymous', state: '', region: 'main', height: 400, maskNumbers: true },
  // npm (docs/manual/formats/npm.md): the section npm settings of a virtual repository with every section open.
  {
    id: 'settings-npm',
    screen: 'repository-settings-npm-virtual',
    kind: 'admin',
    state: 'sections',
    region: 'main quader-format-settings >> nth=0',
  },
  // Install and operate, first half (docs/manual/operate/): the authentication settings beside what the Helm configuration fixes, the
  // default endpoint's page, the storage page's summary tiles (its figures and the last scrub's time come from the run).
  { id: 'auth-settings', screen: 'admin-settings-auth', kind: 'admin', state: '', region: 'main quader-auth-settings' },
  { id: 'endpoint-detail', screen: 'admin-endpoint', kind: 'admin', state: '', region: 'main quader-endpoint-detail' },
  { id: 'storage-summary', screen: 'admin-settings-storage', kind: 'admin', state: '', region: 'main quader-storage-summary', maskNumbers: true, masks: [SCRUB_STATE] },
  // Operate (docs/manual/operate/): the seeded scanner pods of System status (the replicas of the profile name its machine), the audit
  // log searched for a person, the section Maintenance mode opened, the Backups tab.
  {
    id: 'system-status',
    screen: 'admin-system',
    kind: 'admin',
    state: 'scanners-current',
    region: 'main [data-testid="scanner-replicas"]',
  },
  // The section Workers (docs/manual/administer/background-work.md): two workers, one busy, and the numbers an administrator chooses.
  { id: 'system-workers', screen: 'admin-system-workers', kind: 'admin', state: '', region: 'main quader-worker-load', height: 900 },
  // The log searched for a person over a month: the search's chip, the strip of her steady days, the rows with their targets (R-UI-037).
  // The seed (audit-search.ts, month) leaves out the Saturdays and Sundays of the walk's calendar, so the month's total is 120, 126 or
  // 132 events by the weekday the walk runs on: the strip's total is masked; its busiest day (six events on every working day) is not.
  {
    id: 'audit-log',
    screen: 'audit-search',
    kind: 'admin',
    state: 'steady',
    region: 'main quader-audit-log',
    height: 560,
    masks: [[/\b\d[\d,.]*\s+events in this time range\b/g, '<n> events in this time range']],
  },
  // A reader's preferences: the mode, the theme with the installation's named, the language, the time format (R-UI-029, R-UI-293).
  { id: 'preferences', screen: 'profile-preferences', kind: 'plain', state: '', region: 'main form[data-agent-form="updatePreferences"]' },
  // A section of the general settings is found by its form, so a section added above it moves no picture.
  {
    id: 'general-theme',
    screen: 'admin-settings-general-sections',
    kind: 'admin',
    state: 'sections',
    region: 'main quader-disclosure:has(form[data-agent-form="putSystemTheme"])',
  },
  {
    id: 'general-maintenance',
    screen: 'admin-settings-general-sections',
    kind: 'admin',
    state: 'sections',
    region: 'main quader-disclosure:has(form[data-agent-form="putSystemMaintenance"])',
  },
  { id: 'backups', screen: 'admin-system-backups', kind: 'admin', state: '', region: 'main quader-backups-page' },
];

/**
 * The picture of a region: the window grows by what the app's panel hides (the panel scrolls inside the shell, R-UI-215), so the
 * region stands whole in it, and the picture is the region's box from its top, at most `height` px high, written into the shots as
 * lossless WebP (Q-UI-2548), the one format internal/manual takes.
 */
export async function shootRegion(page: Page, region: Locator, shot: DocsShot, scheme: 'light' | 'dark'): Promise<void> {
  const view = page.viewportSize() ?? { width: SHOT_WIDTH, height: 768 };
  const hidden = await page.evaluate(() => {
    const main = document.querySelector('main');
    return main ? Math.max(0, main.scrollHeight - main.clientHeight) : 0;
  });
  if (hidden > 0) await page.setViewportSize({ width: view.width, height: Math.min(view.height + hidden, 16_000) });
  await page.evaluate(() => document.querySelector('main')?.scrollTo(0, 0));
  const box = await region.boundingBox();
  if (!box) throw new Error(`the region of the docs shot ${shot.id} has no box`);
  const capture = await page.screenshot({
    type: 'webp',
    animations: 'disabled',
    caret: 'hide',
    clip: { x: Math.floor(box.x), y: Math.floor(box.y), width: Math.ceil(box.width), height: Math.ceil(Math.min(box.height, shot.height ?? MAX_SHOT_HEIGHT)) },
  });
  writeFileSync(join(shotDir, `${shot.id}.${scheme}.webp`), recompress(capture));
  await page.setViewportSize(view);
}

/** The directory of the shots. */
export const shotDir = join(root, 'docs', 'manual', 'shots');

/**
 * The accessibility snapshot of a region with what changes from run to run masked: clock times and dates in every form a reader can
 * choose (also URL-encoded in a link, and in a backup's ID), a day and a time of one moment as one time, Unix seconds, relative times
 * (a bare "now" too, which turns into "1 minute ago" while a run goes on, "last week", an age in the short units), UUIDs (time-based: a
 * finding's link, a user's ID), digests, the public hints of the seed's tokens (a new random token every run), the ports of the
 * profile's instance, with `maskNumbers` every number, and the shot's own `masks`.
 */
export async function ariaOf(region: Locator, shot?: Pick<DocsShot, 'maskNumbers' | 'masks'>): Promise<string> {
  return maskAria(await region.ariaSnapshot(), shot);
}

/** The masks of ariaOf on a snapshot's text. */
export function maskAria(snapshot: string, shot?: Pick<DocsShot, 'maskNumbers' | 'masks'>): string {
  const raw = (shot?.masks ?? []).reduce((text, [pattern, word]) => text.replace(pattern, word), snapshot);
  const masked = raw
    .replace(/\bqdr_([a-z]{2,8})_[0-9A-Za-z]{4}\b/g, 'qdr_$1_<hint>')
    // The profile's instance: its ports are another number in each checkout (deploy/ui-dev/instance.sh).
    .replace(/\b(localhost|127\.0\.0\.1):\d{2,5}\b/g, '$1:<port>')
    .replace(/\b\d{4}-\d{2}-\d{2}T\d{2}%3A\d{2}%3A\d{2}(?:\.\d+)?Z/g, '<time>')
    .replace(/\b1\d{9}\b/g, '<epoch>')
    // A UUID is time-based (version 7: a finding, a user), so a seed of another hour writes other ones.
    .replace(/\b[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\b/gi, '<id>')
    .replace(/\b(sha256|sha512|sha1):[0-9a-f]{8,}\b/gi, '<digest>')
    // A bare digest has a letter among its twelve or more hex digits; a number of twelve digits (a size in bytes) is no digest.
    .replace(/\b(?=[0-9a-f]*[a-f])[0-9a-f]{12,}\b/gi, '<digest>')
    .replace(/\b\d{4}-\d{2}-\d{2}(?:[T ]\d{2}:\d{2}(?::\d{2}(?:\.\d+)?)?(?:Z|[+-]\d{2}:?\d{2})?)?\b/g, '<time>')
    .replace(/\b\d{1,2}\.\d{1,2}\.\d{4}(?: \d{1,2}:\d{2}(?::\d{2})?)?(?: \([A-Z][a-z]{1,2}\.\))?/g, '<time>')
    // The other forms a reader can choose (time-format.ts): 06/12/2026 and 12/06/2026, Dec 6, 2026, a time of 12 hours.
    .replace(/\b\d{1,2}\/\d{1,2}\/\d{4}\b/g, '<time>')
    .replace(/\b(?:Jan|Feb|Mar|Apr|May|Jun|Jul|Aug|Sep|Oct|Nov|Dec) \d{1,2}, \d{4}\b/g, '<time>')
    .replace(/\b\d{1,2}:\d{2}(?::\d{2})?\b(?: [AP]M\b)?/g, '<time>')
    .replace(/\b(?:in )?(?:an?|\d+) (?:second|minute|hour|day|week|month|year)s?(?: ago| from now)?\b/g, '<time>')
    // An age in the short units (durationText: "3 h 12 min ago") and a backup's ID, which is its snapshot's time (20261129T020000Z-1c9e).
    .replace(/\b\d+ (?:d|h|min|s)(?: \d+ (?:h|min|s))? ago\b/g, '<time>')
    .replace(/\b\d{8}T\d{6}Z\b/g, '<time>')
    .replace(/\b(?:yesterday|today|tomorrow|just now)\b/gi, '<time>')
    .replace(/\b(?:last|next|this) (?:week|month|quarter|year)\b/g, '<time>')
    .replace(/\bnow\b/g, '<time>');
  return oneTime((shot?.maskNumbers ? masked.replace(/\d[\d,.]*/g, '<n>').replace(/<n> (?:[kKMGT]i?)?B\b/g, '<n> <unit>') : masked).trimEnd() + '\n');
}

/**
 * A day and a clock time of one moment are one time: whether a page names the day beside the time depends on the clock (a cleanup's
 * next run at 03:00 reads "03:00" before it and "tomorrow 03:00" or a date after it), so "<time> <time>" and "<time>" are the same
 * snapshot. Applied to the committed snapshot too, so a shot taken before this rule still compares.
 */
function oneTime(text: string): string {
  return text.replace(/<time>(?:,? <time>)+/g, '<time>');
}

/**
 * A snapshot as staleShot compares it, the committed one and the screen's alike: one time for a day and a clock time (oneTime), and in
 * a shot with `maskNumbers` no exploit probability. Rows that tie in a list's order (a vulnerability list's findings of one severity)
 * stand in the order their scans wrote them, which is another on each machine; only the renders' advisories with a CVE have a
 * probability (advisories.ts epssFile), so whether the row at a place reads "EPSS 12%" depends on the machine, and CI found the
 * security dashboard stale where the committed shot had another row there. The file keeps what the screen showed.
 * Nor has it the time of a dependency's check on the dashboard: Valkey's is the round trip of the last probe, and the replica reports
 * none after a probe that failed, while the check still passes until health.failure_threshold runs have failed (Q-OPS-175). A slow
 * moment of the machine decides that, not the screen; a check that fails still differs. And a count alone is one with quotes and
 * without: the snapshot quotes what reads as a number ("987") and not a count with its thousands apart (1,013).
 */
export function comparable(text: string, shot: Pick<DocsShot, 'maskNumbers'>): string {
  const once = oneTime(text);
  return shot.maskNumbers ? once.replace(/ EPSS <n>%/g, '').replace(/\bConnected <n> ms$/gm, 'Connected').replace(/: "<n>"$/gm, ': <n>') : once;
}

/**
 * Waits until the region's own load has ended and the region shows the shot's `ready` text, if it names one. A region that stands
 * before its answer shows the load's spinner (R-UI-217): the client setup's page holds its region while its answer is out, and on a
 * loaded host that answer outlasted settle's 15 s, so the snapshot of setup-nuget was taken of the spinner, without the client
 * address. The calls the shown answer begins are waited for after it.
 */
export async function shotReady(region: Locator, shot: DocsShot): Promise<void> {
  const loading = region.locator('quader-loading');
  if ((await loading.count()) > 0) {
    await expect(loading).toHaveCount(0, { timeout: REGION_TIMEOUT });
    await settle(region.page());
  }
  if (shot.ready !== undefined) await expect(region.getByText(shot.ready)).toBeVisible({ timeout: REGION_TIMEOUT });
}

/**
 * The shots of the documentation whose screen, kind and state the renders show now and whose committed snapshot no longer matches
 * the region: one failure line each, which names the command that takes it again. A shot of another width or language is not
 * compared: a German screen's snapshot never matches the English one (the German pass called every shot of a screen marked `de` stale).
 */
export async function staleDocsShots(page: Page, screen: string, kind: Kind, state: string, width: number, compared: Set<string>): Promise<string[]> {
  if (width !== SHOT_WIDTH || locale !== SHOT_LOCALE || theme !== SHOT_THEME) return [];
  compared.add(state);
  const out: string[] = [];
  for (const shot of docsShots.filter((s) => s.screen === screen && s.kind === kind && s.state === state)) {
    const stale = await staleShot(page, shot);
    if (stale !== null) out.push(stale);
  }
  return out;
}

/**
 * The shots of a screen and kind whose state a whole rendering of it never compared (`compared`, the states staleDocsShots saw at
 * 1,024 px): a state the walk does not yield, or yields at other widths only. No leg compared upstream-registries while the walk of
 * admin-upstream began with the state `page`, and the shot lacked Helm's four registries for half a day.
 */
export function uncomparedDocsShots(screen: string, kind: Kind, compared: ReadonlySet<string>): string[] {
  if (locale !== SHOT_LOCALE || theme !== SHOT_THEME) return [];
  return docsShots
    .filter((s) => s.screen === screen && s.kind === kind && !compared.has(s.state))
    .map((s) => `docs shot ${s.id}: the renders of ${screen} never show the state ${JSON.stringify(s.state)} at ${SHOT_WIDTH} px, so nothing compares it: fix the shot's state or the walk`);
}

/**
 * The failure line of one shot whose screen stands in the shot's state on the page, or null when its committed snapshot matches the
 * region: the comparison of the renders (staleDocsShots) and of `make ui-renders GREP=…`'s check of the docs shots a change reaches
 * (docs-shots.spec.ts with UI_DOCS_SHOTS=check).
 */
export async function staleShot(page: Page, shot: DocsShot): Promise<string | null> {
  const file = join(shotDir, `${shot.id}.aria`);
  const region = page.locator(shot.region);
  if (!existsSync(file)) return `docs shot ${shot.id} has no ${shot.id}.aria: run make docs-shots GREP=${shot.id}`;
  // A region that shows only once an answer is in (a version's findings: the tab opens when the report arrives) is waited for, not
  // counted at once after the settle, and then the reads it starts are: the token page's region stands before its list's answer, and
  // a snapshot taken in between lacks the table (stale only in a long run, where the screen's code came late).
  if ((await region.count()) !== 1) {
    await expect(region).toHaveCount(1, { timeout: REGION_TIMEOUT }).catch(() => undefined);
    await settle(page);
  }
  if ((await region.count()) !== 1) return `docs shot ${shot.id}: its region ${shot.region} is not one element on the screen: fix docs-shots.ts`;
  await shotReady(region, shot);
  const now = comparable(await ariaOf(region, shot), shot);
  const committed = comparable(readFileSync(file, 'utf8'), shot);
  return now === committed ? null : `docs shot ${shot.id} is stale: run make docs-shots GREP=${shot.id}; ${firstDifference(committed, now)}`;
}

/**
 * The first line where the committed snapshot and the screen's differ, both sides: a stale shot says what changed, so that a shot
 * that turns stale only in a long run names the state an earlier screen left behind.
 */
export function firstDifference(committed: string, now: string): string {
  const a = committed.split('\n');
  const b = now.split('\n');
  for (let i = 0; i < Math.max(a.length, b.length); i++) {
    if (a[i] !== b[i]) return `line ${i + 1}: committed ${JSON.stringify(a[i] ?? '')}, now ${JSON.stringify(b[i] ?? '')}`;
  }
  return 'the same lines';
}
