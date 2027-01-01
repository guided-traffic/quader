import { execFileSync } from 'node:child_process';
import { createHash } from 'node:crypto';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { gzipSync } from 'node:zlib';
import { APIRequestContext, APIResponse } from '@playwright/test';
import {
  advisoryArchive,
  advisoryMirror,
  epssFile,
  fetchedVersions,
  gradedPackage,
  manyVersionPackages,
  manyVersionsPackage,
  publicGradedPackage,
  publicPackages,
  runtimeEndedPackage,
  vendorPackages,
  zipArchive,
} from './advisories';
import { read } from './answer';
import { edge, root, stateDir } from './paths';
import { hubUrl, localModel, model, seedModels } from './models';
import { ollamaRepos, seedOllama } from './ollama';
import { helmRepos, seedHelm } from './helm';
import { goRemoteSettings, goRepos, seedGo } from './go';
import { mavenRepos, seedMaven } from './maven';
import { cargoRepos, seedCargo } from './cargo';
import { apkRepos, seedApk } from './apk';
import { composerRepos, seedComposer } from './composer';
import { condaRepos, seedConda } from './conda';
import { cranAdvisoryPackage, cranRepos, cranVirtualMembers, seedCran } from './cran';
import { rubygemsRepos, seedRubygems } from './rubygems';
import { hexRepos, seedHex } from './hex';
import { pubRepos, seedPub } from './pub';
import { seedVsx, vsxBlocked, vsxRepos, vsxStubUrl } from './vsx';
import { conanCenterRepos, cranCloudRepos } from './upstream';
import { conanNativeRepos, conanRepos, seedConan, seedConanRecipes } from './conan';
import { seedNugetOutsideLimits } from './nuget-limits';
import { seedEarlierImages } from './earlier-images';
import { seedOciKinds } from './oci-kinds';
import { pypiRepos, seedPypi } from './pypi';
import { rpmRepos, seedRpm } from './rpm';
import { screenUpload, screenUploadPackage, screenUploadSymbols } from './screen-upload';

/**
 * The data of `make ui-renders` (docs/developer/web-ui.md#renders-of-every-screen): four projects (one with a long name and key), repositories of every
 * format and class with short and long keys, a few published packages and files, the three kinds of user of R-UI-067, an
 * auditor (R-UI-158) and an empty project and repository for the empty states. Everything is created through Quader's public API and is
 * idempotent: a second run finds what the first made and adds nothing.
 */

/**
 * The kinds of user the renders sign in as (R-UI-067), and the usernames of the profile's sign-in provider (test/devidp). The
 * auditor holds the system role `auditor` and is a member of no project: the security dashboard's user (R-UI-158).
 */
export const kinds = { plain: 'sam', power: 'priya', admin: 'ada', auditor: 'noor' } as const;
export type Kind = keyof typeof kinds | 'anonymous';

export interface RepoSeed {
  readonly project: string;
  readonly key: string;
  readonly format: 'npm' | 'nuget' | 'generic' | 'oci' | 'deb' | 'ansible' | 'terraform' | 'huggingface' | 'ollama' | 'pypi' | 'helm' | 'go' | 'maven' | 'rpm' | 'cargo' | 'apk' | 'conda' | 'composer' | 'rubygems' | 'pub' | 'conan' | 'cran' | 'vsx' | 'hex';
  readonly class: 'local' | 'remote' | 'virtual';
  readonly description?: string;
  /** The members of a virtual repository, the first local one its deploy target. */
  readonly members?: readonly string[];
  /** The upstream of a remote repository whose format has no well-known one. */
  readonly url?: string;
  /**
   * The sections a remote delivers, each an allow rule in the delivery mode onlyAllowed (remote-curation.md R-CUR-001; a remote has no
   * include patterns, R-CUR-002); absent delivers everything.
   */
  readonly allowSections?: readonly string[];
  /** The sections a remote blocks, each a block rule beside the delivery mode (R-CUR-001), with its note. */
  readonly blockSections?: readonly { readonly pattern: string; readonly note: string }[];
  /** The member `vulnerabilities` of the repository document (R-VULN-002). */
  readonly vulnerabilities?: { readonly matchPublicAdvisories: 'auto' | 'always' | 'never' };
  /** `remote.downloadOnProbe` of a remote (R-REPO-065); absent is the default, on. Set on an existing repository too. */
  readonly downloadOnProbe?: boolean;
  /**
   * The version of the provider's terms the create confirms (`termsAccepted`, R-REPO-062): a remote on the host of a preset with terms.
   * Confirmed on an existing repository too.
   */
  readonly termsAccepted?: string;
  /** The levels of the artifacts and of the wiki (R-AUTHZ-033); absent takes the lower of the installation's default and the project's level. */
  readonly visibility?: { readonly artifacts: 'private' | 'internal' | 'public'; readonly wiki: 'private' | 'internal' | 'public' };
  /** The member `unlisted` of a generic repository (R-GENERIC-018). Set on an existing repository too. */
  readonly unlisted?: boolean;
  /**
   * `remote.privateAddresses` of a generic remote (formats/generic.md R-GENERIC-033): on for a remote whose upstream is this
   * installation, whose address is a loopback one.
   */
  readonly privateAddresses?: boolean;
  /** The format's settings member of the repository document, as its schema names it (`go`: `checksumDatabase`, `privatePaths`). */
  readonly settings?: Readonly<Record<string, unknown>>;
}

export const projects = [
  { key: 'web-frontend', visibility: 'internal', displayName: 'Web frontend', description: "The customer portal's packages, container images and static assets." },
  { key: 'platform', visibility: 'public', displayName: 'Platform engineering', description: 'Base images, Debian packages, NuGet libraries and automation for every team.' },
  // Empty: the empty states of a project.
  { key: 'sandbox', visibility: 'private', displayName: 'Sandbox', description: '' },
  // A long name and a long key: what they do to a list of projects and to a row that names its project (Q-UI-424, Q-UI-425).
  {
    key: 'customer-portal-release-delivery',
    visibility: 'internal',
    displayName: 'Customer portal release engineering and delivery',
    description: 'Release pipelines, signing keys and the delivery automation of the customer portal.',
  },
] as const;

/** The local repository a remote of the renders caches from, and the remote (W-24). */
export const remoteSource = { key: 'image-source', prefix: 'vendor' } as const;
export const remoteCache = { key: 'image-cache' } as const;
/** The repositories of the cached versions' renders (cached.ts): a local source and a remote of it, per format. */
export const cachedSources = {
  npm: 'npm-docs-source',
  npmCache: 'npm-docs-cache',
  deb: 'deb-docs-source',
  debCache: 'deb-docs-cache',
  ollama: 'ollama-docs-source',
  ollamaCache: 'ollama-docs-cache',
  cran: 'cran-cloud-source',
  hex: 'hex-cache-source',
  roles: 'role-archives-source',
} as const;
/**
 * A remote over the same upstream whose tag arrived by a background download (W-25, R-REPO-065): the seed asks only `HEAD` of the
 * tag `3.0`, an index of three platforms, and the remote downloads in the background the two of its list (`linux/amd64`,
 * `linux/arm64`), so that the tag is listed with the size of those two, marked partial, and no client download.
 */
export const probedCache = { key: 'image-probed', tag: '3.0' } as const;
/**
 * The image of two platforms in image-source and what the seed pulls of it through image-cache: `1.9` is one platform's image
 * (its size is known from its manifest), `2.0` the index with one platform pulled (a partial size), `2.1` the index alone (a
 * size that is not known).
 */
export const remoteImage = { name: 'tools/agent', single: '1.9', partial: '2.0', unknown: '2.1' } as const;
/**
 * The description of the image's indexes (`2.0`, `2.1`, `3.0`), as long as Docker Hub's of library/ubuntu (four sentences, about 480
 * characters): the lists that show it under the image's name bound it to two lines with **Show more** (R-UI-275).
 */
export const remoteImageDescription =
  'The agent of the platform team, built on Ubuntu 26.04 and maintained by the platform engineering group. It collects the host facts, ' +
  'the installed packages and the open ports of every machine it runs on and sends them to the platform dashboards every five minutes. ' +
  "It runs on amd64 and arm64, from a developer's laptop to the nodes of every Kubernetes cluster, and needs no privileges beyond " +
  'reading /proc and /etc. Small, fast and quiet, the agent keeps the inventory of more than 4,000 hosts current.';

/**
 * The generic remote and virtual repository of the main project (formats/generic.md R-GENERIC-031): the remote caches the public
 * downloads of the platform team through this installation's address, and the seed fetches three files of one folder through it; the
 * virtual one puts a generic local, an npm local and the remote behind one address.
 */
export const genericClasses = {
  remote: 'downloads-cache',
  virtual: 'files',
  folder: 'agent/1.9.0',
  fetched: ['agent-linux-amd64.tar.gz', 'agent-linux-arm64.tar.gz', 'SHA256SUMS'],
} as const;

/** The public unlisted generic repository of the platform team and a file in it (R-GENERIC-018). */
export const unlistedFiles = { repo: 'partner-drops', file: 'acme/2026-12/handover-7f3c9e2a/portal-export.zip' } as const;

/** The project the power user owns, and in which the screens of a project are rendered. */
export const mainProject = 'web-frontend';
export const otherProject = 'platform';
export const emptyProject = 'sandbox';
/** The project with a long name and a long key. */
export const longProject = 'customer-portal-release-delivery';
/** A key long enough to show what a long key and its address do to a list (R-UI-065). */
export const longNpmKey = 'release-candidates-for-the-customer-portal-frontend';
export const longDebKey = 'debian-internal-packages-for-bookworm-and-trixie';

export const repositories: readonly RepoSeed[] = [
  { project: mainProject, key: 'npm-internal', format: 'npm', class: 'local', description: 'Packages built by the web team.', visibility: { artifacts: 'internal', wiki: 'internal' } },
  { project: mainProject, key: 'npmjs', format: 'npm', class: 'remote', description: 'The public npm registry, cached.' },
  { project: mainProject, key: 'npm', format: 'npm', class: 'virtual', members: ['npm-internal', 'npmjs'] },
  {
    project: mainProject,
    key: longNpmKey,
    format: 'npm',
    class: 'local',
    description:
      'Release candidates of the customer portal before they are promoted; the release pipeline removes candidates older than four weeks every Monday.',
  },
  { project: mainProject, key: 'assets', format: 'generic', class: 'local', description: "Static files: fonts, icons and the design system's release archives.", visibility: { artifacts: 'internal', wiki: 'internal' } },
  { project: mainProject, key: 'images', format: 'oci', class: 'local' },
  // Vendored public packages, matched against the seed's advisories so that every grade occurs (advisories.ts, R-VULN-038).
  {
    project: mainProject,
    key: 'npm-vendor',
    format: 'npm',
    class: 'local',
    description: 'Public packages the web team vendors, checked against public advisories.',
    vulnerabilities: { matchPublicAdvisories: 'always' },
  },
  // Empty: the empty states of a repository.
  { project: mainProject, key: 'scratch', format: 'generic', class: 'local' },
  // A generic remote and a generic virtual repository (formats/generic.md R-GENERIC-031): the remote's upstream is the public downloads
  // of the platform team on this installation, so that it fetches without the internet.
  {
    project: mainProject,
    key: genericClasses.remote,
    format: 'generic',
    class: 'remote',
    description: 'The release downloads of the platform team, cached.',
    url: `${edge}/files/platform/downloads/`,
    privateAddresses: true,
    downloadOnProbe: false,
  },
  { project: mainProject, key: genericClasses.virtual, format: 'generic', class: 'virtual', members: ['assets', 'npm-internal', genericClasses.remote] },
  { project: otherProject, key: 'base-images', format: 'oci', class: 'local', description: 'Hardened base images.' },
  { project: otherProject, key: 'docker-hub-remote', format: 'oci', class: 'remote', description: 'Docker Hub, cached.' },
  // The last member is a public registry Quader offers, not switched on: the member editor shows it as a placeholder (R-UI-189).
  { project: otherProject, key: 'containers', format: 'oci', class: 'virtual', members: ['base-images', 'docker-hub-remote', 'upstream/docker-hub'] },
  // A remote that a visitor without a session pulls through (owner, 2026-11-19): public, and bound to one namespace of the
  // upstream, because a request without a credential fills its cache.
  {
    project: otherProject,
    key: 'guidedtraffic',
    format: 'oci',
    class: 'remote',
    description: 'The guidedtraffic images of Docker Hub, cached. Open to everyone, also without signing in.',
    visibility: { artifacts: 'public', wiki: 'internal' },
    allowSections: ['guidedtraffic/*'],
  },
  // A remote whose upstream is this installation (W-24): what a remote lists, without the internet. image-source holds an image of
  // two platforms; the seed pulls through image-cache one tag whole, one platform of another and only the index of a third, so that
  // its rows show a known size, a size of the platforms fetched so far and a size that is not known (R-API-080, Q-OCI-221).
  { project: otherProject, key: remoteSource.key, format: 'oci', class: 'local', description: 'The upstream of image-cache.', visibility: { artifacts: 'public', wiki: 'internal' } },
  {
    project: otherProject,
    key: remoteCache.key,
    format: 'oci',
    class: 'remote',
    description: 'The images of image-source, cached through its registry address.',
    // The upstream's namespace prefix: image-cache's tools/agent is image-source's vendor/tools/agent, so that the package page of
    // tools/agent shows the remote's versions alone.
    url: `${edge}/${otherProject}/${remoteSource.key}/${remoteSource.prefix}`,
    // Its pulls give the rows of W-24 one platform and none of an index: a probe would download the rest (R-REPO-065).
    downloadOnProbe: false,
  },
  {
    project: otherProject,
    key: probedCache.key,
    format: 'oci',
    class: 'remote',
    description: 'The images of image-source; a tag a client only asks about is downloaded in the background.',
    url: `${edge}/${otherProject}/${remoteSource.key}/${remoteSource.prefix}`,
  },
  // Public with its documentation, as the NuGet library and the collections below: the Debian, NuGet and Ansible pages of the profile's
  // Bastion, which shows what a visitor without a session reads (R-UI-230, Q-UI-1453).
  {
    project: otherProject,
    key: longDebKey,
    format: 'deb',
    class: 'local',
    description: 'Packages of the platform team for Debian 12 and 13.',
    visibility: { artifacts: 'public', wiki: 'public' },
  },
  { project: otherProject, key: 'debian', format: 'deb', class: 'remote', description: 'deb.debian.org, cached.' },
  { project: otherProject, key: 'apt', format: 'deb', class: 'virtual', members: [longDebKey] },
  { project: otherProject, key: 'nuget-internal', format: 'nuget', class: 'local', description: 'Shared .NET libraries.', visibility: { artifacts: 'public', wiki: 'public' } },
  // Public generic files: the folders and files of the profile's Bastion (R-UI-229, publicDownloads below).
  { project: otherProject, key: 'downloads', format: 'generic', class: 'local', description: 'Release downloads of the platform team.', visibility: { artifacts: 'public', wiki: 'public' } },
  // Public and unlisted (R-GENERIC-018): a visitor fetches a file by its address and lists nothing; the members list it.
  {
    project: otherProject,
    key: unlistedFiles.repo,
    format: 'generic',
    class: 'local',
    description: 'Files the platform team hands to partners by their address.',
    visibility: { artifacts: 'public', wiki: 'public' },
    unlisted: true,
  },
  // The advisory data of the profile, which reads it instead of the network (R-VULN-005, deploy/ui-dev/up.sh).
  { project: advisoryMirror.project, key: advisoryMirror.key, format: 'generic', class: 'local', description: 'Advisory data for the offline sync.' },
  { project: otherProject, key: 'nuget-org', format: 'nuget', class: 'remote' },
  { project: otherProject, key: 'nuget', format: 'nuget', class: 'virtual', members: ['nuget-internal', 'nuget-org'] },
  { project: otherProject, key: 'collections', format: 'ansible', class: 'local', description: 'Ansible collections of the platform team.', visibility: { artifacts: 'public', wiki: 'public' } },
  // Open-source packages everyone reads, also without a session, checked against public advisories: the vulnerabilities a visitor
  // without a session reads (R-UI-224, advisories.ts publicPackages).
  {
    project: otherProject,
    key: 'npm-open-source',
    format: 'npm',
    class: 'local',
    description: 'Open-source packages of the platform team, checked against public advisories.',
    visibility: { artifacts: 'public', wiki: 'public' },
    vulnerabilities: { matchPublicAdvisories: 'always' },
  },
  { project: otherProject, key: 'galaxy', format: 'ansible', class: 'remote' },
  // The Terraform modules of the platform team (formats/terraform.md R-TF-013): the profile binds no host to it, so its setup shows how
  // one is bound (setup-terraform-bound shows the snippets of a bound one). Public with a public wiki, so that the profile's Bastion, which
  // distributes every public repository, holds the module's submodules and examples and the provider's documentation set (bastion.md
  // Q-BAS-584; the renders bastion-terraform-*).
  {
    project: otherProject,
    key: 'modules',
    format: 'terraform',
    class: 'local',
    description: 'Terraform modules of the platform team.',
    visibility: { artifacts: 'public', wiki: 'public' },
  },
  // A remote of the Terraform Registry (formats/terraform.md R-TF-015): its setup writes the network mirror, not a host's address.
  { project: otherProject, key: 'terraform-registry', format: 'terraform', class: 'remote', description: 'Providers of the Terraform Registry, cached.' },
  // A remote of a stub of the Hugging Face Hub on this machine (models.ts, formats/huggingface.md R-HF-014): its model's and its dataset's
  // commits are what the seed fetched, and it starts no background download, since the stub answers only while the seed runs. Public, so
  // the profile's Bastion lists the model's commits too (bastion-gui.ts).
  {
    project: otherProject,
    key: model.key,
    format: 'huggingface',
    class: 'remote',
    description: 'Models and datasets of the Hugging Face Hub, cached.',
    url: hubUrl,
    downloadOnProbe: false,
    visibility: { artifacts: 'public', wiki: 'public' },
  },
  // The models of the support team (models.ts seedLocalModel, formats/huggingface.md R-HF-020): one model of three commits written through
  // the format's routes, and the team's one address of it and the Hub's, the local one its deploy target (R-HF-035).
  { project: otherProject, key: localModel.key, format: 'huggingface', class: 'local', description: 'Models of the support team.' },
  { project: otherProject, key: localModel.virtual, format: 'huggingface', class: 'virtual', members: [localModel.key, model.key], description: "The support team's models and the Hub's models and datasets in one place." },
  // The models of the platform team (formats/ollama.md R-OLL-018, ollama.ts): the profile binds no host to it, so its setup says how
  // one is bound (setup-ollama shows the snippets of a bound one too).
  { project: otherProject, key: ollamaRepos.local, format: 'ollama', class: 'local', description: 'Language models of the platform team.' },
  // A remote of the Ollama library (formats/ollama.md R-OLL-011): it fetches nothing in the profile; its page shows its own key.
  { project: otherProject, key: ollamaRepos.remote, format: 'ollama', class: 'remote', description: 'Models of the Ollama library, cached.', url: 'https://registry.ollama.ai/', downloadOnProbe: false, termsAccepted: '2026-08-01' },
  // The Python packages of the platform team (formats/pypi.md R-PYPI-021, pypi.ts), and a remote of them that fetched one sdist: its
  // version's page reads the README from the PKG-INFO the remote stored (R-PYPI-013).
  { project: otherProject, key: pypiRepos.local, format: 'pypi', class: 'local', description: 'Python packages of the platform team.', visibility: { artifacts: 'public', wiki: 'public' } },
  { project: mainProject, key: pypiRepos.cache, format: 'pypi', class: 'remote', description: 'The packages of pypi-local, cached.', url: `${edge}/api/pypi/${otherProject}/${pypiRepos.local}/simple/`, downloadOnProbe: false },
  // The Helm charts of the payments team (formats/helm.md R-HELM-021, helm.ts), and a remote of them that reads their index.
  { project: otherProject, key: helmRepos.local, format: 'helm', class: 'local', description: 'Helm charts of the payments team.' },
  { project: mainProject, key: helmRepos.cache, format: 'helm', class: 'remote', description: 'The charts of the payments team, cached.', url: `${edge}/api/helm/${otherProject}/${helmRepos.local}/`, downloadOnProbe: false },
  // The Go modules of the platform team (formats/go.md R-GO-019, go.ts), and a remote of them that fetched one version: the public
  // checksum database, and the team's modules kept from it as private paths.
  { project: otherProject, key: goRepos.local, format: 'go', class: 'local', description: 'Go modules of the platform team.', visibility: { artifacts: 'public', wiki: 'public' } },
  { project: mainProject, key: goRepos.cache, format: 'go', class: 'remote', description: 'The modules of go-modules, cached.', url: `${edge}/api/go/${otherProject}/${goRepos.local}/`, downloadOnProbe: false, settings: goRemoteSettings },
  // The team's one GOPROXY (formats/go.md R-GO-015): its modules first, Go's module mirror behind them, which fetches nothing in the profile.
  { project: otherProject, key: goRepos.mirror, format: 'go', class: 'remote', description: "Go's module mirror, cached." },
  { project: otherProject, key: goRepos.virtual, format: 'go', class: 'virtual', members: [goRepos.local, goRepos.mirror], description: 'Go modules of the platform team and the public ones in one place.' },
  // The Java libraries of the platform team (formats/maven.md R-MVN-021, maven.ts), a remote of Maven Central, which fetches nothing in the
  // profile, and the one address of both, the local one its deploy target (R-MVN-016).
  { project: otherProject, key: mavenRepos.local, format: 'maven', class: 'local', description: 'Java libraries of the platform team.' },
  { project: otherProject, key: mavenRepos.central, format: 'maven', class: 'remote', description: 'Maven Central, cached.', downloadOnProbe: false },
  { project: otherProject, key: mavenRepos.virtual, format: 'maven', class: 'virtual', members: [mavenRepos.local, mavenRepos.central], description: 'Java libraries of the platform team and Maven Central in one place.' },
  // The RPM packages of the platform team (formats/rpm.md R-RPM-026, rpm.ts): a local repository of folder depth 2, a remote of Rocky
  // Linux, which fetches nothing in the profile, and the one address of both, which serves no folder of the remote.
  { project: otherProject, key: rpmRepos.local, format: 'rpm', class: 'local', description: 'RPM packages of the platform team for Enterprise Linux 9 and 10.', settings: { depth: 2 } },
  { project: otherProject, key: rpmRepos.remote, format: 'rpm', class: 'remote', description: 'Rocky Linux, cached.' },
  { project: otherProject, key: rpmRepos.virtual, format: 'rpm', class: 'virtual', members: [rpmRepos.local, rpmRepos.remote], description: 'RPM packages of the platform team and Rocky Linux in one place.' },
  // The crates of the platform team (formats/cargo.md R-CARGO-023, cargo.ts) and a remote of crates.io, which fetches nothing in the
  // profile, both at Public: their setup without a login, the local one's publish with it; the one registry of both, the local one its
  // publish target (R-CARGO-020), at Internal: its setup with the login. A public virtual reads anonymously only over public members.
  { project: otherProject, key: cargoRepos.local, format: 'cargo', class: 'local', description: 'Rust crates of the platform team.', visibility: { artifacts: 'public', wiki: 'public' } },
  { project: otherProject, key: cargoRepos.remote, format: 'cargo', class: 'remote', description: 'crates.io, cached.', downloadOnProbe: false, visibility: { artifacts: 'public', wiki: 'public' } },
  { project: otherProject, key: cargoRepos.virtual, format: 'cargo', class: 'virtual', members: [cargoRepos.local, cargoRepos.remote], description: 'Rust crates of the platform team and crates.io in one place.', visibility: { artifacts: 'internal', wiki: 'internal' } },
  // The conda packages of the platform team (formats/conda.md R-CONDA-022, conda.ts) and a remote of conda-forge, which fetches nothing in
  // the profile, both at Public: their setup without a login, the local one's publish with it; the one channel of both, the local one its
  // deploy target (R-CONDA-019), at Internal: its setup with the token in ~/.netrc.
  { project: otherProject, key: condaRepos.local, format: 'conda', class: 'local', description: 'Conda packages of the platform team.', visibility: { artifacts: 'public', wiki: 'public' } },
  { project: otherProject, key: condaRepos.remote, format: 'conda', class: 'remote', description: 'conda-forge, cached.', downloadOnProbe: false, visibility: { artifacts: 'public', wiki: 'public' } },
  { project: otherProject, key: condaRepos.virtual, format: 'conda', class: 'virtual', members: [condaRepos.local, condaRepos.remote], description: 'Conda packages of the platform team and conda-forge in one place.', visibility: { artifacts: 'internal', wiki: 'internal' } },
  // The R packages of the platform team (formats/cran.md R-CRAN-013, R-CRAN-024, cran.ts), at Public: the page of Upload R package, a
  // package of four versions and one with three binaries; its setup without a login but for the upload. Public R packages the analytics
  // team vendors, checked against public advisories: readxl's from OSV's CRAN archive. The one repository named CRAN of the team's packages
  // and the vendored ones and CRAN's cloud mirror, the first its deploy target (R-CRAN-021), at Internal: its setup with the token in
  // ~/.netrc. The mirror's remote is offline while the seed uploads beside it and serves only what it stores (R-REPO-048 step 3); it holds
  // one version of ggplot2 (cran.ts seedCranCloud).
  { project: otherProject, key: cranRepos.local, format: 'cran', class: 'local', description: 'R packages of the platform team.', visibility: { artifacts: 'public', wiki: 'public' } },
  {
    project: otherProject,
    key: cranRepos.vendor,
    format: 'cran',
    class: 'local',
    description: 'Public R packages the analytics team vendors, checked against public advisories.',
    visibility: { artifacts: 'public', wiki: 'public' },
    vulnerabilities: { matchPublicAdvisories: 'always' },
  },
  // A remote of Packagist (formats/composer.md R-COMPOSER-018): it fetches nothing in the profile; its tab Upstream is answered in the browser.
  // The PHP packages of the platform team (formats/composer.md R-COMPOSER-025, composer.ts), uploaded by its pipelines, and the virtual
  // over them and Packagist, the local one its deploy target (R-COMPOSER-019, R-COMPOSER-020).
  { project: otherProject, key: composerRepos.remote, format: 'composer', class: 'remote', description: 'Packagist, cached.', downloadOnProbe: false },
  { project: otherProject, key: composerRepos.local, format: 'composer', class: 'local', description: 'PHP packages of the platform team.', visibility: { artifacts: 'public', wiki: 'public' } },
  { project: otherProject, key: composerRepos.virtual, format: 'composer', class: 'virtual', members: [composerRepos.local, composerRepos.remote], description: 'PHP packages of the platform team and Packagist in one place.' },
  // A remote of Open VSX (formats/vsx.md R-VSX-016, R-VSX-022): it fetches nothing in the profile; its settings show the minimum release age.
  { project: otherProject, key: 'open-vsx', format: 'vsx', class: 'remote', description: 'Open VSX, cached.', downloadOnProbe: false },
  // A remote of rubygems.org (formats/rubygems.md R-GEMS-015): it fetches nothing in the profile; its tab Upstream is answered in the browser.
  { project: otherProject, key: rubygemsRepos.remote, format: 'rubygems', class: 'remote', description: 'rubygems.org, cached.', downloadOnProbe: false },
  // The gems of the platform team (formats/rubygems.md R-GEMS-024, rubygems.ts), at Public: a gem of three platforms, a yanked version,
  // one of thirteen dependencies and one with development dependencies.
  { project: otherProject, key: rubygemsRepos.local, format: 'rubygems', class: 'local', description: 'Ruby gems of the platform team.', visibility: { artifacts: 'public', wiki: 'public' } },
  // The one source of the team's gems and rubygems.org, the local one its deploy target (R-GEMS-021), at Internal: its setup with the token,
  // the mirror of rubygems.org and the push to the deploy target; its build of the index is its own (R-GEMS-020), so its section Indexes
  // offers the rebuild.
  { project: otherProject, key: rubygemsRepos.virtual, format: 'rubygems', class: 'virtual', members: [rubygemsRepos.local, rubygemsRepos.remote], description: 'Ruby gems of the platform team and rubygems.org in one place.', visibility: { artifacts: 'internal', wiki: 'internal' } },
  // A remote of ConanCenter (formats/conan.md R-CONAN-020): it fetches nothing in the profile; its tab Upstream is answered in the browser.
  { project: otherProject, key: conanCenterRepos.remote, format: 'conan', class: 'remote', description: 'ConanCenter, cached.', downloadOnProbe: false },
  // A remote of the CRAN cloud mirror (formats/cran.md R-CRAN-015): it fetches nothing in the profile; its tab Upstream is answered in the browser.
  { project: otherProject, key: cranCloudRepos.remote, format: 'cran', class: 'remote', description: 'The CRAN cloud mirror, cached.', downloadOnProbe: false },
  {
    project: otherProject,
    key: cranRepos.virtual,
    format: 'cran',
    class: 'virtual',
    members: [...cranVirtualMembers],
    description: 'R packages of the platform team, the vendored ones and CRAN in one place.',
    visibility: { artifacts: 'internal', wiki: 'internal' },
  },
  // The Dart and Flutter packages of the platform team (formats/pub.md R-PUB-025, R-PUB-026, pub.ts), at Public: its setup without a token
  // but for a publish; its cleanup rule editor offers the release lines. An empty one. A remote of pub.dev (R-PUB-017), which fetches nothing
  // in the profile: its tab Upstream is answered in the browser. The virtual over the first and the remote, the local one its deploy target
  // (R-PUB-019), at Internal: its setup with the token.
  { project: otherProject, key: pubRepos.local, format: 'pub', class: 'local', description: 'Dart and Flutter packages of the platform team.', visibility: { artifacts: 'public', wiki: 'public' } },
  { project: otherProject, key: pubRepos.empty, format: 'pub', class: 'local', description: 'Trials of the mobile team.' },
  // The Elixir packages of the platform team (formats/hex.md R-HEX-010, hex.ts), and an empty local one for its empty state.
  { project: otherProject, key: hexRepos.local, format: 'hex', class: 'local', description: 'Elixir packages of the platform team.' },
  { project: otherProject, key: hexRepos.empty, format: 'hex', class: 'local', description: 'Trials of the payments team.' },
  { project: otherProject, key: hexRepos.remote, format: 'hex', class: 'remote', description: 'hex.pm, cached.', downloadOnProbe: false },
  // The virtual over the local one and the remote of hex.pm (formats/hex.md R-HEX-019, R-HEX-020), hex-local its deployment target.
  {
    project: otherProject,
    key: hexRepos.virtual,
    format: 'hex',
    class: 'virtual',
    description: 'The Elixir packages of the platform team and of hex.pm.',
    members: [hexRepos.local, hexRepos.remote],
  },
  { project: otherProject, key: pubRepos.remote, format: 'pub', class: 'remote', description: 'pub.dev, cached.', downloadOnProbe: false },
  { project: otherProject, key: pubRepos.virtual, format: 'pub', class: 'virtual', members: [pubRepos.local, pubRepos.remote], description: 'Dart and Flutter packages of the platform team and pub.dev in one place.', visibility: { artifacts: 'internal', wiki: 'internal' } },
  // A remote of a stub of an Open VSX registry on this machine (vsx.ts, formats/vsx.md R-VSX-015): the two versions the seed fetched, one
  // signed by the key the stub serves, one by a key it no longer serves. Public, as the other formats' repositories of the platform team.
  { project: otherProject, key: vsxRepos.remote, format: 'vsx', class: 'remote', description: 'VS Code extensions of Open VSX, cached.', url: vsxStubUrl, downloadOnProbe: false, visibility: { artifacts: 'public', wiki: 'public' }, blockSections: vsxBlocked },
  // The extensions the platform team publishes itself, and the one gallery over them and the remote (formats/vsx.md R-VSX-034), the local one
  // its deploy target: all three Public, which the editors need.
  { project: otherProject, key: vsxRepos.local, format: 'vsx', class: 'local', description: 'The editor extensions of the platform team.', visibility: { artifacts: 'public', wiki: 'public' } },
  { project: otherProject, key: vsxRepos.virtual, format: 'vsx', class: 'virtual', members: [vsxRepos.local, vsxRepos.remote], description: "The platform team's extensions and Open VSX's in one gallery.", visibility: { artifacts: 'public', wiki: 'public' } },
  // Conan (formats/conan.md R-CONAN-021): the platform team's local repository, a public one that stands for ConanCenter, the remote over it
  // and the virtual over the local and the remote, the local one its deploy target (conan.ts).
  { project: otherProject, key: conanRepos.local, format: 'conan', class: 'local', description: 'C and C++ libraries of the platform team.' },
  { project: otherProject, key: conanRepos.upstream, format: 'conan', class: 'local', description: 'The upstream of cpp-center.', visibility: { artifacts: 'public', wiki: 'public' } },
  { project: otherProject, key: conanRepos.remote, format: 'conan', class: 'remote', description: 'The recipes of cpp-upstream, cached.', url: `${edge}/api/conan/${otherProject}/${conanRepos.upstream}/` },
  { project: otherProject, key: conanRepos.virtual, format: 'conan', class: 'virtual', members: [conanRepos.local, conanRepos.remote], description: 'C and C++ libraries of the platform team and of the upstream in one place.' },
  // The C and C++ recipes of the native client (formats/conan.md R-CONAN-026, conan.ts), at Internal, in the project where the power user
  // deletes: a version's facts, binaries and dependencies, a deprecated recipe, and two deletions in its trash can named by their time.
  { project: mainProject, key: conanNativeRepos.local, format: 'conan', class: 'local', description: 'C and C++ libraries of the native client.', visibility: { artifacts: 'internal', wiki: 'internal' } },
  // The Alpine packages of the platform team (formats/alpine.md R-APK-022, apk.ts) in two architecture directories, a remote of Alpine's
  // mirror (the preset, offline in the profile), one of OpenWrt's downloads that fetches nothing, and the one address of the local
  // repository and Alpine's, the local one its deploy target (R-APK-018).
  { project: otherProject, key: apkRepos.local, format: 'apk', class: 'local', description: 'Alpine packages of the platform team.' },
  { project: otherProject, key: apkRepos.alpine, format: 'apk', class: 'remote', description: "Alpine Linux's packages, cached." },
  { project: otherProject, key: apkRepos.openwrt, format: 'apk', class: 'remote', description: "OpenWrt's packages, cached.", url: 'https://downloads.openwrt.org/', downloadOnProbe: false },
  { project: otherProject, key: apkRepos.virtual, format: 'apk', class: 'virtual', members: [apkRepos.local, apkRepos.alpine], description: 'Alpine packages of the platform team and Alpine Linux in one place.' },
  // The team's one address for both (formats/terraform.md R-TF-020): the modules first, the registry's providers through the mirror.
  { project: otherProject, key: 'terraform', format: 'terraform', class: 'virtual', members: ['modules', 'terraform-registry'], description: 'Modules and providers of the platform team in one place.' },
  { project: otherProject, key: 'ansible', format: 'ansible', class: 'virtual', members: ['collections', 'galaxy'] },
  { project: longProject, key: 'signed-release-artifacts', format: 'generic', class: 'local', description: 'Signed release archives of the customer portal.' },
  // The public npm registry cached for the customer portal: its cache takes the project over its storage quota (quotas.ts, sizes.ts).
  { project: longProject, key: 'npm-cache', format: 'npm', class: 'remote', description: 'Public npm packages of the customer portal, cached.' },
  // A version a remote cached, described as a published one (npm R-NPM-050, Debian R-DEB-037; cached.ts): each remote caches from a
  // local repository of the other project, which the seed deletes once the remote cached from it: the remote alone holds the version.
  { project: otherProject, key: cachedSources.npm, format: 'npm', class: 'local', description: 'The upstream of npm-docs-cache.', visibility: { artifacts: 'public', wiki: 'public' } },
  { project: mainProject, key: cachedSources.npmCache, format: 'npm', class: 'remote', description: 'The packages of npm-docs-source, cached.', url: `${edge}/api/npm/${otherProject}/${cachedSources.npm}/` },
  { project: otherProject, key: cachedSources.deb, format: 'deb', class: 'local', description: 'The upstream of deb-docs-cache.', visibility: { artifacts: 'public', wiki: 'public' } },
  { project: mainProject, key: cachedSources.debCache, format: 'deb', class: 'remote', description: 'The packages of deb-docs-source, cached.', url: `${edge}/api/deb/${otherProject}/${cachedSources.deb}/` },
  // A model an Ollama remote fetched (formats/ollama.md R-OLL-018): a version of the package screens with the page of a pushed model.
  { project: otherProject, key: cachedSources.ollama, format: 'ollama', class: 'local', description: 'The upstream of ollama-docs-cache.', visibility: { artifacts: 'public', wiki: 'public' } },
  { project: otherProject, key: cachedSources.ollamaCache, format: 'ollama', class: 'remote', description: 'The models of ollama-docs-source, cached.', url: `${edge}/api/ollama/${otherProject}/${cachedSources.ollama}/` },
  // The file the remote of CRAN's cloud mirror fetches once, pointed at it for the fetch (cran.ts seedCranCloud).
  { project: otherProject, key: cachedSources.cran, format: 'cran', class: 'local', description: 'The upstream of cran-cloud while the seed fills it.', visibility: { artifacts: 'public', wiki: 'public' } },
  // The upstream of hex-cache while the seed fills it (hex.ts seedHexCache).
  { project: otherProject, key: cachedSources.hex, format: 'hex', class: 'local', description: 'The upstream of hex-cache while the seed fills it.', visibility: { artifacts: 'public', wiki: 'public' } },
  // The archives of the roles galaxy read, until its rows hold them (roles.ts seedRoleArchives).
  { project: otherProject, key: cachedSources.roles, format: 'generic', class: 'local', description: 'The role archives of galaxy while the seed fills it.' },
];

/** Who is what: the project roles of R-AUTHZ-026 and the system role `admin` (R-AUTHZ-010); see R-UI-067. */
export const memberships: readonly { project: string; username: string; role: 'reader' | 'developer' | 'maintainer' | 'owner' }[] = [
  { project: mainProject, username: kinds.plain, role: 'reader' },
  { project: otherProject, username: kinds.plain, role: 'reader' },
  { project: mainProject, username: kinds.power, role: 'owner' },
  { project: otherProject, username: kinds.power, role: 'developer' },
];

/** An npm version the seed publishes: its repository of the main project, its manifest's dependencies, its dist-tag. */
export interface NpmSeed {
  readonly repo: string;
  readonly name: string;
  readonly version: string;
  readonly readme?: string;
  readonly dependencies?: Record<string, string>;
  readonly devDependencies?: Record<string, string>;
  readonly tag?: string;
  /** The runtimes the manifest declares (`engines`, R-VULN-038). */
  readonly engines?: Record<string, string>;
}

/** The packages the power user publishes, through the formats' own routes. */
export const npmPackages: readonly NpmSeed[] = [
  {
    repo: 'npm-internal',
    name: '@acme/ui-kit',
    version: '1.0.0',
    readme: '# @acme/ui-kit\n\nThe components of the customer portal.\n',
  },
  {
    repo: 'npm-internal',
    name: '@acme/ui-kit',
    version: '1.1.0',
    readme: '# @acme/ui-kit\n\nThe components of the customer portal.\n\n## Install\n\n```shell\nnpm install @acme/ui-kit\n```\n\n## Use\n\nImport a component and give it the theme of the page.\n',
    dependencies: { '@acme/tokens': '^2.0.0', tslib: '^2.8.0' },
  },
  { repo: 'npm-internal', name: '@acme/eslint-config', version: '3.2.1' },
  { repo: 'npm-internal', name: 'customer-portal-api-client-generated-from-the-openapi-document', version: '0.3.0' },
  { repo: 'npm-internal', name: 'customer-portal-api-client-generated-from-the-openapi-document', version: '0.4.0' },
  { repo: 'npm-internal', name: 'customer-portal-api-client-generated-from-the-openapi-document', version: '0.5.0-next.20261118.1' },
  { repo: longNpmKey, name: '@acme/portal', version: '5.0.0-rc.3' },
  // The versions of the malware scan's states at a version (malware.ts, R-MAL-024): clean, infected, unscannable, waiting.
  { repo: 'npm-internal', name: '@acme/build-helpers', version: '2.2.0' },
  { repo: 'npm-internal', name: '@acme/build-helpers', version: '2.3.0' },
  { repo: 'npm-internal', name: '@acme/build-helpers', version: '2.4.0-rc.1' },
  { repo: 'npm-internal', name: '@acme/build-helpers', version: '2.5.0-next.1' },
];

/** The deep folder of the generic files, and the number of entries of the folder with many (more than a page of 200). */
export const deepFolder =
  'deliveries/customer-portal-frontend-static-assets-for-the-november-release/build-artifacts-of-the-nightly-pipeline/2026-11-18-nightly-build-4711';
export const manyIcons = 230;

/**
 * The files of R-GENERIC-017's renders (`notes/`): one deployed without a type, which gets the type its name says; one whose
 * deployed type wins over its name; and one whose name a shell would read as an option, a quote and a command substitution, which
 * every client's command carries as one quoted argument.
 */
export const genericNotes = {
  folder: 'notes',
  guessed: 'CHANGELOG.md',
  deployed: 'release-notes.md',
  hostile: `--output=evil it's "final" $(id).txt`,
} as const;

/**
 * `type`: the `Content-Type` of the upload; absent sends `application/octet-stream`, `null` the type of a form's body, as wget sends
 * it, which the server stores as no type (Q-GENERIC-12): Playwright sends `application/octet-stream` for a body without a type.
 */
export const genericFiles: readonly { project?: string; repo: string; path: string; content: string; type?: string | null }[] = [
  { repo: 'assets', path: `${genericNotes.folder}/${genericNotes.guessed}`, content: '# Changelog\n\n## 2.5.0\n', type: null },
  { repo: 'assets', path: `${genericNotes.folder}/${genericNotes.deployed}`, content: 'Release notes\n', type: 'text/plain; charset=utf-8' },
  { repo: 'assets', path: `${genericNotes.folder}/${genericNotes.hostile}`, content: 'a name to quote\n', type: null },
  { repo: 'assets', path: 'README.md', content: '# Assets\n\nStatic files of the customer portal.\n' },
  { project: otherProject, repo: unlistedFiles.repo, path: unlistedFiles.file, content: 'export bytes' },
  { repo: 'assets', path: 'fonts/inter/Inter-Regular.woff2', content: 'font bytes' },
  { repo: 'assets', path: 'icons/sprite.svg', content: '<svg xmlns="http://www.w3.org/2000/svg"></svg>\n' },
  { repo: 'assets', path: 'releases/design-system/2.4.0/design-system-2.4.0.tar.gz', content: 'archive 2.4.0' },
  { repo: 'assets', path: 'releases/design-system/2.5.0/design-system-2.5.0.tar.gz', content: 'archive 2.5.0' },
  {
    repo: 'assets',
    path: 'releases/design-system/2.5.0/design-system-2.5.0-with-a-file-name-long-enough-to-wrap-a-narrow-column.tar.gz',
    content: 'archive 2.5.0 long',
  },
  // A folder several levels deep whose names are long: a path that has to wrap in the trail and the breadcrumb (R-UI-010).
  { repo: 'assets', path: `${deepFolder}/sprite-with-every-icon-of-the-design-system-for-the-customer-portal.svg`, content: '<svg/>\n' },
  // A folder with more entries than one page of the list holds (200), so that it shows Load more (Q-UI-513).
  ...Array.from({ length: manyIcons }, (_, i) => ({
    repo: 'assets',
    path: `icons/material/${String(i + 1).padStart(3, '0')}-icon.svg`,
    content: `<svg id="${i + 1}"/>\n`,
  })),
];

/**
 * The public generic repository of the platform team (R-UI-229): a folder tree of a few files of bytes, which the profile's Bastion shows
 * a visitor, a folder with a nested folder and a file with its set-up command.
 */
export const publicDownloads = {
  repo: 'downloads',
  folder: 'agent',
  nested: 'agent/1.9.0',
  file: 'agent/1.9.0/agent-linux-amd64.tar.gz',
} as const;
const publicDownloadFiles: readonly { project: string; repo: string; path: string; content: string; type?: string | null }[] = [
  { path: 'README.txt', content: 'Release downloads of the platform team.\n', type: 'text/plain; charset=utf-8' },
  { path: publicDownloads.file, content: 'agent 1.9.0 linux amd64' },
  { path: 'agent/1.9.0/agent-linux-arm64.tar.gz', content: 'agent 1.9.0 linux arm64' },
  { path: 'agent/1.9.0/SHA256SUMS', content: 'sums of agent 1.9.0\n', type: 'text/plain; charset=utf-8' },
  { path: 'agent/2.0.0/agent-linux-amd64.tar.gz', content: 'agent 2.0.0 linux amd64' },
].map((f) => ({ project: otherProject, repo: publicDownloads.repo, ...f }));

/** Folders created empty: an empty folder's state (R-UI-010). */
export const genericFolders: readonly { repo: string; path: string }[] = [{ repo: 'assets', path: 'drafts' }];

/**
 * The images tagged by their commits (Q-OCI-356): in the platform team's base images, the commits of sigstore/cosign/cosign's tags, one
 * as docker/metadata-action writes it (`sha-` and the short commit); an image whose branch tag is older than its builds named by their
 * commit alone, whose Latest is the branch (Q-OCI-357).
 */
export const commitTagImages = {
  repo: 'base-images',
  named: 'signing/cosign',
  hashesOnly: 'signing/nightly',
  branched: 'signing/rekor',
  commits: [
    '076e1794aa2de8bde4445d532c7910cebb94ab6a',
    'c2c3a1d992c79775d7f18400e39678e1fbaf98ae',
    '5d866c373cfc983c2ec4455f36bc6388f64e9aaa',
    '5a337316c145c553847662d19cbb92f94d336a6b',
    '645ebf09fc555762a0494baa30edc08c38435368',
    'sha-84c94b6',
    'c85db3a32445a742f7d3632e911e6152e6797c4e',
    'f2b1c4e0a9d38b7766e5a4c3b2d1e0f9a8b7c6d5',
    '9b1e3d7f0a2c4e6b8d0f1a3c5e7b9d1f3a5c7e9b',
    'e7a9c1b3d5f7091b2d4f6a8c0e2b4d6f8a0c2e4b',
    '3c5e7a9b1d3f5a7c9e1b3d5f7a9c1e3b5d7f9a1c',
  ],
} as const;

/**
 * The images the seed pushes, each a list of images (manifests) in the order they are pushed, each image named by its tags. A
 * pipeline tags each version twice, its version and its commit (`sha-…`), as the owner's image of 2026-11-25 was (Q-UI-1130): a list
 * shows one row per image, led by its version. The images of a name share their layer and differ by a label of their config.
 */
export const images: readonly { project: string; repo: string; name: string; images: readonly (readonly string[])[] }[] = [
  // Six images: a version and its commit tag each; 1.4.0 also as 1.4, 1, latest and stable; one with only main and its commit; one
  // with a branch's long tag (the longest a tag may be is 128 characters), whose row wraps between its tags and inside the long one.
  {
    project: mainProject,
    repo: 'images',
    name: 'portal/web',
    images: [
      ['1.2.0', 'sha-3f9a2c1'],
      ['1.3.0', 'sha-8b14e07'],
      ['1.3.1', 'sha-c52d9e4'],
      ['1.4.0', '1.4', '1', 'latest', 'stable', 'sha-71e0b3a'],
      ['main', 'sha-e4a1f60'],
      ['feature-customer-portal-checkout-redesign-with-the-new-payment-provider-and-address-validation', 'sha-0d8c5b2'],
    ],
  },
  { project: mainProject, repo: 'images', name: 'portal/api', images: [['1.4.0']] },
  // Twelve images, 26 tags: more images than an opened item shows (ten) and more tags than fit, so the bound, the order of the versions
  // (1.16.6 above 1.10.1 above 1.9.0, the pre-release 2.0.0-rc.1 first) and the link to all tags are in one picture.
  {
    project: mainProject,
    repo: 'images',
    name: 'portal/worker',
    images: [
      ['1.2.8', 'sha-1a2b3c4'],
      ['1.3.0', 'sha-2b3c4d5'],
      ['1.4.0', 'sha-3c4d5e6'],
      ['1.5.2', 'sha-4d5e6f7'],
      ['1.6.0', 'sha-5e6f708'],
      ['1.7.3', 'sha-6f70819'],
      ['1.8.1', 'sha-708192a'],
      ['1.9.0', 'sha-8192a3b'],
      ['1.10.0', 'sha-92a3b4c'],
      ['1.10.1', 'sha-a3b4c5d'],
      ['1.16.6', '1.16', 'latest', 'sha-b4c5d6e'],
      ['2.0.0-rc.1', 'sha-c5d6e7f'],
    ],
  },
  // A pipeline that tags each build with its git commit, of ghcr.io's sigstore/cosign/cosign's shape (formats/oci.md Q-OCI-356): three
  // versions with their commit tags, two builds named by their commit alone; and an image of commit tags only. The screens show a tag that
  // is a hash as a detail, never as a name (R-UI-283): the check hash-primary finds every one shown otherwise.
  {
    project: otherProject,
    repo: commitTagImages.repo,
    name: commitTagImages.named,
    images: [
      ['v3.1.5', commitTagImages.commits[0]],
      ['v3.1.6', commitTagImages.commits[1]],
      ['v3.1.7', 'latest', commitTagImages.commits[2]],
      [commitTagImages.commits[3]],
      [commitTagImages.commits[4], commitTagImages.commits[5]],
    ],
  },
  { project: otherProject, repo: commitTagImages.repo, name: commitTagImages.hashesOnly, images: [[commitTagImages.commits[6]], [commitTagImages.commits[7]]] },
  // A branch's build, then two pull requests' builds named by their commit alone, pushed later: its Latest is main (Q-OCI-357).
  {
    project: otherProject,
    repo: commitTagImages.repo,
    name: commitTagImages.branched,
    images: [['main', commitTagImages.commits[8]], [commitTagImages.commits[9]], [commitTagImages.commits[10]]],
  },
];

/** The first package of the main project: the package page the renders open, with every tab. */
export const npmPackage = { format: 'npm', name: '@acme/ui-kit' } as const;
export const ociPackage = { format: 'oci', name: 'portal/web' } as const;
/** The npm package with the longest name, three versions. */
export const longNamePackage = { format: 'npm', name: 'customer-portal-api-client-generated-from-the-openapi-document' } as const;

/** A NuGet package of the platform project (W-7): three versions, a pre-release among them, with dependency groups. */
export const nugetPackage = {
  format: 'nuget',
  repo: 'nuget-internal',
  name: 'Acme.Logging.Abstractions',
  versions: ['1.0.0', '1.1.0', '2.0.0-preview.1'],
} as const;
/** A Debian package of the platform project (W-7): two versions in the suite stable. */
export const debPackage = { format: 'deb', repo: longDebKey, name: 'acme-agent', versions: ['1.2.0-1', '1.3.0-1'] } as const;
/** The suites of its newest version; the one before it is in the first alone. */
export const debSuites = ['stable', 'bookworm', 'bullseye-security'] as const;
/** An Ansible collection of the platform project (W-7): two versions. */
// The second version is 1.2.0 since the collection holds a fragment, a role's argument specs and a changelog (R-ANS-051 to R-ANS-053): an
// instance that holds an older 1.1.0 keeps it, and the screens read the version that has them.
export const ansiblePackage = { format: 'ansible', repo: 'collections', namespace: 'acme', name: 'platform', versions: ['1.0.0', '1.2.0'] } as const;
/** A Terraform module of the platform project (R-TF-013): two versions, each a tar.gz of a few hundred bytes. */
export const terraformModule = { format: 'terraform', repo: 'modules', name: 'acme/network/aws', versions: ['1.0.0', '1.2.0'] } as const;
/** A Terraform provider of the same repository (R-TF-013): one version of two platforms, each a zip of a few dozen bytes. */
export const terraformProvider = { format: 'terraform', repo: 'modules', name: 'acme/inventory', version: '0.3.0', platforms: ['linux_amd64', 'darwin_arm64'] } as const;
/** A second collection of the repository whose changelog is a CHANGELOG.md (R-ANS-053). */
export const ansibleNotesPackage = { format: 'ansible', repo: 'collections', namespace: 'acme', name: 'notes', versions: ['1.0.0'] } as const;

/** A thin client of the API with the cookie session of the caller, its CSRF token and the UI's origin (R-AUTH-012). */
export class Api {
  constructor(
    readonly ctx: APIRequestContext,
    private readonly csrf: string,
    private readonly origin: string,
  ) {}

  get csrfToken(): string {
    return this.csrf;
  }
  get originUrl(): string {
    return this.origin;
  }

  static async of(ctx: APIRequestContext, origin: string): Promise<Api> {
    const csrf = (await ctx.storageState()).cookies.find((c) => c.name === '__Host-qdr_csrf')?.value ?? '';
    return new Api(ctx, csrf, origin);
  }

  private headers(extra: Record<string, string> = {}): Record<string, string> {
    return { 'X-CSRF-Token': this.csrf, Origin: this.origin, ...extra };
  }

  get(url: string): Promise<APIResponse> {
    return this.ctx.get(url);
  }
  post(url: string, data: unknown, extra?: Record<string, string>): Promise<APIResponse> {
    return this.ctx.post(url, { data, headers: this.headers(extra) });
  }
  put(url: string, data: unknown, extra?: Record<string, string>): Promise<APIResponse> {
    return this.ctx.put(url, { data, headers: this.headers(extra) });
  }
  patch(url: string, data: unknown, extra?: Record<string, string>): Promise<APIResponse> {
    return this.ctx.patch(url, { data, headers: this.headers({ 'Content-Type': 'application/merge-patch+json', ...extra }) });
  }
  delete(url: string): Promise<APIResponse> {
    return this.ctx.delete(url, { headers: this.headers() });
  }
}

/**
 * Runs `each` over `items`, at most `width` at a time, and fails with the first failure once every call it started has ended. The seed's
 * uploads that nothing orders run so: one after the other, the 246 files of the generic repositories took 23 s of the seed and the 120
 * layers of the facts' image 27 s (2026-12-13), in every leg of ui-layout before its first screen. Publishes whose order a screen shows
 * (versions, tags) stay one after the other.
 */
export async function pooled<T>(items: readonly T[], width: number, each: (item: T) => Promise<void>): Promise<void> {
  let next = 0;
  const lane = async (): Promise<void> => {
    while (next < items.length) await each(items[next++]!);
  };
  const ended = await Promise.allSettled(Array.from({ length: Math.min(width, items.length) }, lane));
  const failed = ended.find((e) => e.status === 'rejected');
  if (failed) throw failed.reason;
}

/**
 * Sends a request again after the `Retry-After` of a 429, up to ten times: the seed publishes some sixty versions and uploads a
 * folder of many entries in a row, more than the rate limit of one principal lets through at once (R-API-016, R-API-052).
 */
export async function patient(send: () => Promise<APIResponse>): Promise<APIResponse> {
  for (let i = 0; ; i++) {
    const res = await send();
    if (res.status() !== 429 || i === 10) return res;
    const wait = Number(res.headers()['retry-after'] ?? '1');
    await new Promise((r) => setTimeout(r, (Number.isFinite(wait) && wait > 0 ? Math.min(wait, 30) : 1) * 1000));
  }
}

/** Fails with the request and the answer unless the status is one of `ok`. */
export async function expectStatus(res: APIResponse, ok: readonly number[], what: string): Promise<void> {
  if (!ok.includes(res.status())) throw new Error(`${what}: ${res.status()} ${(await res.text()).slice(0, 600)}`);
}

/** The projects and their repositories, created by the break-glass account; an existing one is left as it is. */
export async function seedProjectsAndRepositories(admin: Api): Promise<void> {
  for (const p of projects) {
    const res = await admin.post('/api/v1/projects', { key: p.key, displayName: p.displayName, visibility: p.visibility, ...(p.description ? { description: p.description } : {}) });
    await expectStatus(res, [201, 409], `create project ${p.key}`);
  }
  // Locals first: a virtual repository names its members.
  const order = [...repositories].sort((a, b) => rank(a.class) - rank(b.class));
  for (const r of order) {
    const body: Record<string, unknown> = { key: r.key, class: r.class, format: r.format };
    if (r.description) body['description'] = r.description;
    if (r.visibility) body['visibility'] = r.visibility;
    if (r.class === 'remote' && r.url) body['remote'] = { url: r.url };
    if (r.class === 'remote' && r.allowSections) body['remote'] = { ...(body['remote'] as object), delivery: { mode: 'onlyAllowed' } };
    if (r.class === 'remote' && r.downloadOnProbe !== undefined) body['remote'] = { ...(body['remote'] as object), downloadOnProbe: r.downloadOnProbe };
    if (r.class === 'remote' && r.privateAddresses !== undefined) body['remote'] = { ...(body['remote'] as object), privateAddresses: r.privateAddresses };
    if (publicRemotes.includes(r)) body['remote'] = { ...(body['remote'] as object | undefined), availability: { mode: 'offline' } };
    if (r.vulnerabilities) body['vulnerabilities'] = r.vulnerabilities;
    if (r.unlisted) body['unlisted'] = true;
    if (r.settings) body[r.format] = r.settings;
    if (r.class === 'virtual') {
      const target = r.members?.find((m) => repositories.find((x) => x.key === m)?.class === 'local');
      body['virtual'] = { members: r.members ?? [], deployTarget: target ?? null };
    }
    const terms = r.termsAccepted ? `?termsAccepted=${r.termsAccepted}` : '';
    const res = await admin.post(`/api/v1/projects/${r.project}/repositories${terms}`, body);
    await expectStatus(res, [201, 409], `create repository ${r.project}/${r.key}`);
    // First: every other change of a remote may start a background read of its upstream, which an offline one answers from its cache.
    if (res.status() === 409 && publicRemotes.includes(r)) await setAvailability(admin, r, 'offline');
    if (res.status() === 409 && r.downloadOnProbe !== undefined) {
      // A database of an earlier run holds the repository without the setting: it is set, as the seed's pictures need it.
      const set = await admin.patch(`/api/v1/projects/${r.project}/repositories/${r.key}`, { remote: { downloadOnProbe: r.downloadOnProbe } }, { 'If-Match': '*' });
      await expectStatus(set, [200], `downloadOnProbe of ${r.project}/${r.key}`);
    }
    if (res.status() === 409 && r.termsAccepted) await confirmTerms(admin, r, r.termsAccepted);
    if (res.status() === 409 && r.unlisted) {
      const set = await admin.patch(`/api/v1/projects/${r.project}/repositories/${r.key}`, { unlisted: true }, { 'If-Match': '*' });
      await expectStatus(set, [200], `unlisted of ${r.project}/${r.key}`);
    }
    if (res.status() === 409 && r.visibility) {
      // A database of an earlier run holds the repository with another level: the seed's is set, as the Bastion's pages need it.
      const set = await admin.patch(`/api/v1/projects/${r.project}/repositories/${r.key}`, { visibility: r.visibility }, { 'If-Match': '*' });
      await expectStatus(set, [200], `visibility of ${r.project}/${r.key}`);
    }
    for (const pattern of r.allowSections ?? []) {
      // A second run finds the rule: the write of an existing subject answers 200 (R-CUR-006).
      const rule = await admin.post(`/api/v1/projects/${r.project}/repositories/${r.key}/delivery-rules`, { kind: 'section', pattern, effect: 'allow' });
      await expectStatus(rule, [200, 201], `the rule ${pattern} of ${r.project}/${r.key}`);
    }
    for (const { pattern, note } of r.blockSections ?? []) {
      const rule = await admin.post(`/api/v1/projects/${r.project}/repositories/${r.key}/delivery-rules`, { kind: 'section', pattern, effect: 'block', note });
      await expectStatus(rule, [200, 201], `the rule ${pattern} of ${r.project}/${r.key}`);
    }
  }
}

/**
 * The confirmation of the provider's terms on a remote a database of an earlier run holds without it, as every one made before the record
 * was kept does (Q-REPO-121420): switched off and on again, since the server asks for the terms when a remote is switched on.
 */
async function confirmTerms(admin: Api, r: RepoSeed, version: string): Promise<void> {
  const url = `/api/v1/projects/${r.project}/repositories/${r.key}`;
  const held = await read<'Repository'>(await admin.get(url));
  if (held.termsConfirmation?.version === version) return;
  for (const disabled of [true, false]) {
    const set = await admin.patch(`${url}?termsAccepted=${version}`, { disabled }, { 'If-Match': '*' });
    await expectStatus(set, [200], `the terms of ${r.project}/${r.key}, disabled ${disabled}`);
  }
}

/**
 * The remotes whose upstream is a public registry: no `url`, so the format's well-known upstream. The seed never reaches the
 * internet through them: they are offline from their creation until `publicRemotesOnline` at the end of the seed. A publish into a
 * local repository that a virtual repository shares with one of them asks it whether it already serves the name (R-REPO-048); an
 * offline remote answers "not served" without an upstream request, where an online one asked the public registry, and a registry
 * that did not answer in time made the publish a 503 `shadow_check_unavailable` and failed the seed (layout job of 2026-11-23, 18:19).
 */
export const publicRemotes: readonly RepoSeed[] = repositories.filter((r) => r.class === 'remote' && !r.url);

async function setAvailability(admin: Api, r: RepoSeed, mode: 'online' | 'offline'): Promise<void> {
  const res = await admin.patch(`/api/v1/projects/${r.project}/repositories/${r.key}`, { remote: { availability: { mode } } }, { 'If-Match': '*' });
  await expectStatus(res, [200], `${r.project}/${r.key} ${mode}`);
}

/**
 * Puts the public registries' remotes online once nothing of the seed publishes any more: the screens show them as configured. A call a
 * screen makes of their upstream is answered in the browser, and the pass fails when its server asked a public registry (Q-UI-2149).
 */
export async function publicRemotesOnline(admin: Api): Promise<void> {
  for (const r of publicRemotes) await setAvailability(admin, r, 'online');
}

/**
 * Points a remote of `publicRemotes` at `url`, a repository of this installation, online, while `fetch` fills its cache through it, then
 * back at its upstream, offline. The files it stored stay. A document it stored stays as a stale one, except in a format whose stored
 * indexes the shadowing check reads, which drops them with the address (R-REPO-011, Q-REPO-85600).
 */
export async function filledFrom(admin: Api, project: string, key: string, url: string, fetch: () => Promise<void>): Promise<void> {
  const remote = `/api/v1/projects/${project}/repositories/${key}`;
  const got = await admin.get(remote);
  await expectStatus(got, [200], `read ${project}/${key}`);
  const upstream = ((await got.json()) as { remote: { url: string } }).remote.url;
  const point = async (at: string, mode: 'online' | 'offline'): Promise<void> => {
    const change = { remote: { url: at, availability: { mode } } };
    let res = await admin.patch(remote, change, { 'If-Match': '*' });
    // Another address of a remote behind local packages asks for their names first; the answer's confirmation makes the change (Q-REPO-8380).
    if (res.status() === 409) {
      const { code, confirmation } = (await res.json()) as { code?: string; confirmation?: string };
      if (code === 'shadowing_unconfirmed' && confirmation) {
        res = await admin.patch(`${remote}?confirmShadowing=${encodeURIComponent(confirmation)}`, change, { 'If-Match': '*' });
      }
    }
    await expectStatus(res, [200], `${project}/${key} at ${at}, ${mode}`);
  };
  await point(url, 'online');
  try {
    await fetch();
  } finally {
    await point(upstream, 'offline');
  }
}

function rank(c: RepoSeed['class']): number {
  return c === 'local' ? 0 : c === 'remote' ? 1 : 2;
}

/**
 * The public registries of the project upstream that the seed switches on (R-UI-192): the project's page as an installation shows
 * it, some registries on and some off beside its two system repositories. None is a format's default preset, so the form of a new
 * remote opens without the line of R-UI-191, and `docker-hub` stays off for the placeholder of `containers` (R-UI-189). Switching on
 * contacts no upstream (R-REPO-068); the plain user, who is no external user, reads them at their level Internal.
 */
export const switchedOnRegistries = ['ghcr', 'quay', 'ubuntu', 'debian-security'] as const;

/** Switches the registries of `switchedOnRegistries` on; a registry that is on already answers 200 and records nothing. */
export async function seedUpstreamRegistries(admin: Api): Promise<void> {
  for (const key of switchedOnRegistries) {
    const res = await admin.put(`/api/v1/upstream-repositories/${key}/state`, { state: 'on' });
    await expectStatus(res, [200], `switch on upstream/${key}`);
  }
  // ClamAV definition updates on at Public (R-REPO-075): the client setup of upstream/clamav is the server's for that level, and the
  // plain user reads the repository in the section of the project's page (R-UI-192). The off states are the walks' (clamav.ts).
  const clamav = await admin.put('/api/v1/upstream-repositories/clamav/clients', { enabled: true, level: 'public' });
  await expectStatus(clamav, [200], 'switch on ClamAV definition updates');
}

/**
 * The registries of this installation (R-REPO-076, R-UI-195): two of OCI, one with a long name and a token service that receives the
 * credential, and one of npm, so that the admin page shows two groups and the forms of a new OCI and npm remote show their buttons
 * after the well-known ones. The list is replaced whole; `*` makes the seed a blind write on a database the render reuses.
 */
export const registryPresets = [
  {
    format: 'oci',
    displayName: 'Harbor',
    url: 'https://harbor.example-company.com/',
    extraHosts: [{ pattern: 'harbor.example-company.com', sendCredentials: true }],
  },
  {
    format: 'oci',
    displayName: 'Registry of the build farm in Frankfurt',
    url: 'https://registry.build-farm.eu-central.example-company.com/',
    extraHosts: [
      { pattern: 'auth.build-farm.eu-central.example-company.com', sendCredentials: true },
      { pattern: 'cdn.example-company.com', sendCredentials: false },
    ],
  },
  { format: 'npm', displayName: 'Verdaccio', url: 'https://npm.example-company.com/', extraHosts: [] },
] as const;

export async function seedRegistryPresets(admin: Api): Promise<void> {
  const res = await admin.put('/api/v1/settings/registry-presets', { presets: registryPresets }, { 'If-Match': '*' });
  await expectStatus(res, [200], 'the registries of this installation');
}

/** The group of partners, marked external, with one member (R-AUTH-044); the switch needs a recent sign-in, which the seed's is. */
async function seedExternalGroup(admin: Api): Promise<void> {
  await expectStatus(
    await admin.post('/api/v1/users', { username: externalUser, displayName: 'Pia Partner', email: 'pia@partner.example' }),
    [201, 409],
    `user ${externalUser}`,
  );
  await expectStatus(
    await admin.post('/api/v1/groups', { name: externalGroup, description: 'People of partner companies under a contract.', members: [externalUser] }),
    [201, 409],
    `group ${externalGroup}`,
  );
  await expectStatus(await admin.patch(`/api/v1/groups/${externalGroup}`, { membersExternal: true }, { 'If-Match': '*' }), [200], `${externalGroup} marks its members external`);
}

/** The memberships and the administrator's role; the users exist from their first sign-in (R-AUTH-007). */
export async function seedGrants(admin: Api): Promise<void> {
  for (const m of memberships) {
    const res = await admin.put(`/api/v1/projects/${m.project}/members/${encodeURIComponent(`user:${m.username}`)}`, { role: m.role });
    await expectStatus(res, [200, 201], `member ${m.username} of ${m.project}`);
  }
  const bound = await admin.put(`/api/v1/role-bindings/admin/${encodeURIComponent(`user:${kinds.admin}`)}`, {});
  await expectStatus(bound, [200, 201], `role admin of ${kinds.admin}`);
  const auditor = await admin.put(`/api/v1/role-bindings/auditor/${encodeURIComponent(`user:${kinds.auditor}`)}`, {});
  await expectStatus(auditor, [200, 201], `role auditor of ${kinds.auditor}`);

  // A group and service accounts, so that the lists and pages of identities have content.
  await expectStatus(await admin.post('/api/v1/groups', { name: group, description: 'Everyone who builds the customer portal.' }), [201, 409], `group ${group}`);
  const members = await admin.ctx.patch(`/api/v1/groups/${group}/members`, {
    data: { add: [kinds.plain, kinds.power] },
    headers: { 'X-CSRF-Token': admin.csrfToken, Origin: admin.originUrl },
  });
  await expectStatus(members, [200], `members of ${group}`);
  await seedExternalGroup(admin);
  await expectStatus(
    await admin.post('/api/v1/service-accounts', { name: serviceAccount, description: 'Reads the backups for the restore drill.' }),
    [201, 409],
    `service account ${serviceAccount}`,
  );
  await expectStatus(
    await admin.post(`/api/v1/projects/${mainProject}/service-accounts`, { name: projectServiceAccount, description: 'Publishes from the release pipeline.' }),
    [201, 409],
    `service account ${mainProject}/${projectServiceAccount}`,
  );
  await seedTechnicalTokens(admin);
  // A paused exposure rule, so that the rule editor renders a rule that exists, with its Advanced section; paused, it exposes and
  // hides nothing on the default endpoint.
  await expectStatus(
    await admin.post(
      '/api/v1/endpoints/default/exposure-rules',
      { name: exposureRule, description: 'Released files for customers.', repository: `${mainProject}/assets`, enabled: false },
      { 'Idempotency-Key': `renders-${exposureRule}` },
    ),
    [201, 409],
    `exposure rule ${exposureRule}`,
  );
}

/**
 * The technical tokens of the accounts on the three levels and a repository's account with a long name (R-AUTH-045, R-AUTH-046,
 * R-UI-181): an active token, one with a long name, one whose secret lives a minute (expired by the time the account's page is
 * rendered; a later run finds it expired) and one revoked. A second run finds them (409) and leaves them.
 */
async function seedTechnicalTokens(admin: Api): Promise<void> {
  const repoAccounts = `/api/v1/projects/${mainProject}/repositories/npm-internal/service-accounts`;
  await expectStatus(
    await patient(() =>
      admin.post(repoAccounts, {
        name: repositoryServiceAccount,
        description: 'Publishes the frontend packages from the release pipeline of the customer portal.',
        actions: ['read', 'deploy'],
      }),
    ),
    [201, 409],
    `service account ${mainProject}/npm-internal/${repositoryServiceAccount}`,
  );
  const accounts = [
    `/api/v1/service-accounts/${serviceAccount}`,
    `/api/v1/projects/${mainProject}/service-accounts/${projectServiceAccount}`,
    `${repoAccounts}/${repositoryServiceAccount}`,
  ];
  for (const base of accounts) {
    // Only what is missing is written: the seed's writes share the administrator's write budget (R-API-016).
    const listed = await patient(() => admin.get(`${base}/technical-tokens`));
    await expectStatus(listed, [200], `technical tokens of ${base}`);
    const have = new Set(((await listed.json()) as { items: { name: string }[] }).items.map((t) => t.name));
    for (const t of [
      { name: 'release', description: 'The release job.', ttlSeconds: 90 * 86_400 },
      { name: longTechnicalToken, description: 'The nightly mirror of the disaster-recovery site.', ttlSeconds: 30 * 86_400 },
      { name: 'expiry-check', description: '', ttlSeconds: 60 },
      { name: 'retired-scanner', description: 'The scanner that was replaced.', ttlSeconds: 30 * 86_400 },
    ]) {
      if (have.has(t.name)) continue;
      const res = await patient(() => admin.post(`${base}/technical-tokens`, { ...t, scope: { inherit: true } }));
      await expectStatus(res, [201, 409], `technical token ${t.name} of ${base}`);
      if (res.status() === 201 && t.name === 'retired-scanner') {
        const secret = ((await res.json()) as { secretId: string }).secretId;
        await expectStatus(await patient(() => admin.delete(`/api/v1/tokens/${secret}`)), [204], `revoke ${t.name} of ${base}`);
      }
    }
  }
}

export const group = 'web-team';
/**
 * A group that marks its members external (R-AUTH-044) and a person of a partner company in it, created by the administrator before
 * the first sign-in: none of the kinds of user the renders sign in as, so no other screen changes.
 */
export const externalGroup = 'partners';
export const externalUser = 'pia.partner';
export const serviceAccount = 'backup-reader';
export const projectServiceAccount = 'release-pipeline';
/** A repository's service account with a long name (R-AUTH-046): the rows and the heading that hold it are looked at. */
export const repositoryServiceAccount = 'frontend-release-pipeline-of-the-customer-portal-team';
/** A technical token with a long name (R-AUTH-045, at most 63 characters). */
export const longTechnicalToken = 'nightly-mirror-of-the-customer-portal-artifacts-for-the-dr-site';
export const exposureRule = 'customer-releases';

/** One ustar entry: a 512-byte header and the content padded to the block size; a name ending in `/` is a directory. */
export function tarEntry(name: string, content: Buffer, link = ''): Buffer {
  const header = Buffer.alloc(512);
  const octal = (value: number, width: number): string => value.toString(8).padStart(width - 1, '0') + '\0';
  const dir = name.endsWith('/');
  header.write(name, 0, 100, 'utf8');
  header.write(octal(dir ? 0o755 : 0o644, 8), 100, 'ascii');
  header.write(octal(0, 8), 108, 'ascii');
  header.write(octal(0, 8), 116, 'ascii');
  header.write(octal(content.length, 12), 124, 'ascii');
  header.write(octal(0, 12), 136, 'ascii');
  header.write(' '.repeat(8), 148, 'ascii');
  header.write(link !== '' ? '2' : dir ? '5' : '0', 156, 'ascii');
  header.write(link, 157, 100, 'utf8');
  header.write('ustar\0' + '00', 257, 'ascii');
  const sum = header.reduce((a, b) => a + b, 0);
  header.write(sum.toString(8).padStart(6, '0') + '\0 ', 148, 'ascii');
  return Buffer.concat([header, content, Buffer.alloc((512 - (content.length % 512)) % 512)]);
}

/**
 * The `rootfs` of an image's configuration: the digest of each layer's bytes as a runtime unpacks them, a compressed layer's uncompressed
 * ones, in the manifest's order. The image scan reads an image whose configuration names each of its layers so.
 */
export function rootfsOf(layers: readonly Buffer[]): { type: 'layers'; diff_ids: string[] } {
  return { type: 'layers', diff_ids: layers.map((b) => `sha256:${createHash('sha256').update(b).digest('hex')}`) };
}

/** A gzip-compressed tar of the entries, with the two empty blocks of its end. */
export function tarGz(entries: readonly (readonly [string, Buffer])[]): Buffer {
  return gzipSync(Buffer.concat([...entries.map(([name, content]) => tarEntry(name, content)), Buffer.alloc(1024)]));
}

/** The manifest of a seeded npm version: in its tarball's package.json and in its publish body alike. */
function npmManifest(p: NpmSeed): Record<string, unknown> {
  return {
    name: p.name,
    version: p.version,
    description: `${p.name}, published by the seed of the renders`,
    license: 'MIT',
    ...(p.dependencies ? { dependencies: p.dependencies } : {}),
    ...(p.devDependencies ? { devDependencies: p.devDependencies } : {}),
    ...(p.engines ? { engines: p.engines } : {}),
    repository: { type: 'git', url: 'https://git.example.invalid/web/ui-kit.git' },
  };
}

/** The tarball of a seeded npm version, as npm pack makes one: its package.json and its README under `package/`. */
export function npmTarball(p: NpmSeed): Buffer {
  const entries = [tarEntry('package/package.json', Buffer.from(JSON.stringify(npmManifest(p), null, 2)))];
  if (p.readme) entries.push(tarEntry('package/README.md', Buffer.from(p.readme)));
  // Stored, not compressed: the zlib of the Node.js that runs the seed compresses the same bytes to another length on another
  // machine (259 bytes on Apple silicon, 262 on the runners' x86-64 Linux), and a version's size stands in the docs shots.
  return gzipSync(Buffer.concat([...entries, Buffer.alloc(1024)]), { level: 0 });
}

/** The body of an npm publish, as the npm client sends it: the manifest and the tarball as an attachment. */
export function npmPublishBody(edge: string, project: string, p: NpmSeed): object {
  const manifest = npmManifest(p);
  const tgz = npmTarball(p);
  const file = `${p.name.split('/').pop()}-${p.version}.tgz`;
  return {
    _id: p.name,
    name: p.name,
    description: manifest.description,
    'dist-tags': { [p.tag ?? (p.version.includes('-') ? 'next' : 'latest')]: p.version },
    ...(p.readme ? { readme: p.readme } : {}),
    versions: {
      [p.version]: {
        ...manifest,
        ...(p.readme ? { readme: p.readme } : {}),
        _id: `${p.name}@${p.version}`,
        dist: {
          integrity: `sha512-${createHash('sha512').update(tgz).digest('base64')}`,
          shasum: createHash('sha1').update(tgz).digest('hex'),
          tarball: `${edge}/api/npm/${project}/${p.repo}/${p.name}/-/${file}`,
        },
      },
    },
    access: null,
    _attachments: { [file]: { content_type: 'application/octet-stream', data: tgz.toString('base64'), length: tgz.length } },
  };
}

/**
 * The packages and files, published by the power user with a personal access token through the formats' routes, as a
 * client does. A version that exists already answers a conflict, which is fine.
 */
export async function seedContent(ctx: APIRequestContext, edge: string, token: string): Promise<void> {
  const auth = { Authorization: `Bearer ${token}` };
  for (const p of [...npmPackages, ...vendorPackages, ...manyVersionPackages, ...publicPackages]) {
    const project = 'project' in p && p.project ? p.project : mainProject;
    const url = `/api/npm/${project}/${p.repo}/${p.name.replace('/', '%2f')}`;
    const res = await patient(() => ctx.put(url, { data: npmPublishBody(edge, project, p), headers: auth }));
    await expectStatus(res, [200, 201, 409], `npm publish ${p.name}@${p.version}`);
  }
  await fetchOnce(ctx, auth);
  await publishNuget(ctx, auth);
  await publishDeb(ctx, auth);
  await publishCollections(ctx, auth);
  await publishModules(ctx, auth);
  await publishProvider(ctx, auth);
  await pooled([...genericFiles, ...publicDownloadFiles], 8, async (f) => {
    const url = `/files/${f.project ?? mainProject}/${f.repo}/${f.path.split('/').map(encodeURIComponent).join('/')}`;
    const head = await patient(() => ctx.head(url, { headers: auth }));
    if (head.status() === 200) return;
    const res = await patient(() =>
      ctx.put(url, {
        data: Buffer.from(f.content),
        headers: { ...auth, 'Content-Type': f.type === null ? 'application/x-www-form-urlencoded' : (f.type ?? 'application/octet-stream') },
      }),
    );
    await expectStatus(res, [200, 201], `upload ${f.repo}/${f.path}`);
  });
  // Three files of one folder through the generic remote, which stores them (formats/generic.md R-GENERIC-031).
  for (const file of genericClasses.fetched) {
    const url = `/files/${mainProject}/${genericClasses.remote}/${genericClasses.folder}/${file}`;
    await expectStatus(await patient(() => ctx.get(url, { headers: auth })), [200], `${file} through ${genericClasses.remote}`);
  }
  for (const f of genericFolders) {
    // An empty body with a trailing slash creates the folder; an existing one answers 200 (R-API-025).
    const res = await ctx.put(`/files/${mainProject}/${f.repo}/${f.path}/`, { data: Buffer.alloc(0), headers: auth });
    await expectStatus(res, [200, 201], `folder ${f.repo}/${f.path}`);
  }
  for (const image of images) await pushImage(ctx, edge, token, image);
  await seedImageFacts(ctx, edge, token);
  await seedOciKinds(ctx, edge, token);
  await seedEarlierImages(ctx, edge, token);
  await seedRemoteImages(ctx, edge, token);
  await seedModels(ctx, otherProject, token);
  await seedOllama(ctx, otherProject, token);
  await seedPypi(ctx, otherProject, mainProject, token);
  await seedHelm(ctx, otherProject, token);
  await seedGo(ctx, otherProject, mainProject, token);
  await seedMaven(ctx, otherProject, token);
  await seedRpm(ctx, otherProject, token);
  await seedCargo(ctx, otherProject, token);
  await seedComposer(ctx, otherProject, token);
  await seedApk(ctx, otherProject, token);
  await seedConda(ctx, otherProject, token);
  await seedCran(ctx, otherProject, token);
  await seedRubygems(ctx, otherProject, token);
  await seedPub(ctx, otherProject, token);
  await seedHex(ctx, otherProject, token);
  await seedVsx(ctx, otherProject, token);
  await seedConan(ctx, otherProject, token);
  await seedConanRecipes(ctx, mainProject, token);
  await seedNugetOutsideLimits(ctx, token);
}

/**
 * Runs the sync of the OSV source as the break-glass account and waits until the evaluation has graded the package of grade E with
 * its fixable findings and the many-version package, so that the screens show this archive's grades (R-VULN-038, R-VULN-040). An
 * archive that is already imported is not imported again, and the grades are there already. The database is shared by the
 * worktrees that render: another seed's archive may have been imported since, and the wait holds until this one's is.
 */
export async function syncAdvisories(admin: Api): Promise<void> {
  // The archive replaces the one before it: the power user holds deploy on the mirror repository but not overwrite, the break-glass
  // account both (R-AUTHZ-005). Through the content route the session authenticates (R-API-025).
  const archive = `/api/v1/projects/${advisoryMirror.project}/repositories/${advisoryMirror.key}/content/osv/npm/all.zip`;
  const upload = await admin.put(archive, advisoryArchive(), { 'Content-Type': 'application/zip' });
  await expectStatus(upload, [200, 201], `upload the advisory archive to ${advisoryMirror.project}/${advisoryMirror.key}`);
  // OSV's CRAN archive the CRAN format's tests read (formats/cran.md R-CRAN-025, 11,944 bytes): readxl 1.0.0 of the vendored R packages
  // gets its advisories (cran.ts).
  const cranArchive = `/api/v1/projects/${advisoryMirror.project}/repositories/${advisoryMirror.key}/content/osv/CRAN/all.zip`;
  const cranBytes = readFileSync(join(root, 'internal', 'formats', 'cran', 'testdata', 'osv', 'all.zip'));
  await expectStatus(await admin.put(cranArchive, cranBytes, { 'Content-Type': 'application/zip' }), [200, 201], 'upload the CRAN advisory archive');
  const run = await admin.post('/api/v1/system/tasks/vuln-sync-osv/run', {});
  await expectStatus(run, [202, 409], 'run the advisory sync');
  const graded = (await idOf(admin, gradedPackage.name)) as string;
  const many = await idOf(admin, manyVersionsPackage.name);
  const open = await idOf(admin, publicGradedPackage.name, `${otherProject}/npm-open-source`);
  const readxl = await idOf(admin, cranAdvisoryPackage.name, `${otherProject}/${cranRepos.vendor}`, cranAdvisoryPackage.format);
  const want = manyVersionPackages.find((v) => v.grade === 'E' && (v.fixable ?? 0) > 0)!;
  const isGraded = async (id: string, version: string, grade: string, fixable: number | null): Promise<boolean> => {
    const res = await admin.get(`/api/v1/packages/${id}/versions/${version}/vulnerabilities`);
    if (!res.ok()) return false;
    const report = (await res.json()) as { repositories: { grade?: { grade: string; fixable?: number } }[] };
    return report.repositories.some((r) => r.grade?.grade === grade && (fixable === null || r.grade.fixable === fixable));
  };
  for (let i = 0; i < 180; i++) {
    if (
      (await isGraded(graded, gradedPackage.version, 'E', 112)) &&
      (await isGraded(many, want.version, 'E', want.fixable ?? 0)) &&
      (await isGraded(open, publicGradedPackage.version, 'C', null)) &&
      // RSEC-2023-0 and RSEC-2023-1 name no severity: two Unknown findings grade A.
      (await isGraded(readxl, cranAdvisoryPackage.version, 'A', null))
    ) {
      spreadDetections();
      publicDismissed();
      return;
    }
    if (i % 30 === 29) await expectStatus(await admin.post('/api/v1/system/tasks/vuln-sync-osv/run', {}), [202, 409], 'run the advisory sync again');
    await new Promise((r) => setTimeout(r, 1000));
  }
  throw new Error(
    `the advisory archives were not imported and evaluated within three minutes: ${gradedPackage.name} is not E with 112 fixable, ${manyVersionsPackage.name}@${want.version} not E, or ${cranAdvisoryPackage.name}@${cranAdvisoryPackage.version} not graded`,
  );
}

/**
 * The runtimes' end-of-life data of the renders (R-VULN-056): the profile reads it from the mirror repository (deploy/ui-dev/config.sh),
 * and the seed uploads the cut of endoflife.date's document that the unit tests read (internal/vuln/runtimeeol/testdata, 3 KB, the lines
 * of 2026-12-06), runs `vuln-sync-eol` and waits until the vendored package whose Node.js has ended grades C by it (R-VULN-038). The
 * document's days are fixed, today is the run's: a line that ends later ends in the renders on its day.
 */
export async function syncEndOfLife(admin: Api): Promise<void> {
  const file = `/api/v1/projects/${advisoryMirror.project}/repositories/${advisoryMirror.key}/content/eol/products-full.json`;
  const doc = readFileSync(join(root, 'internal', 'vuln', 'runtimeeol', 'testdata', 'products-full.json'));
  await expectStatus(await admin.put(file, doc, { 'Content-Type': 'application/json' }), [200, 201], 'upload the end-of-life data');
  await expectStatus(await admin.post('/api/v1/system/tasks/vuln-sync-eol/run', {}), [202, 409], 'run the end-of-life sync');
  const id = await idOf(admin, runtimeEndedPackage.name);
  for (let i = 0; i < 120; i++) {
    const res = await admin.get(`/api/v1/packages/${id}/versions/${runtimeEndedPackage.version}/vulnerabilities`);
    if (res.ok()) {
      const report = (await res.json()) as { repositories: { grade?: { grade: string; endOfLife?: { kind: string } } }[] };
      if (report.repositories.some((r) => r.grade?.grade === 'C' && r.grade.endOfLife?.kind === 'runtime')) return;
    }
    if (i % 30 === 29) await expectStatus(await admin.post('/api/v1/system/tasks/vuln-sync-eol/run', {}), [202, 409], 'run the end-of-life sync again');
    await new Promise((r) => setTimeout(r, 1000));
  }
  throw new Error(`the end-of-life data was not imported within two minutes: ${runtimeEndedPackage.name}@${runtimeEndedPackage.version} is not C by its runtime`);
}

/**
 * The exploit probabilities of the renders (R-VULN-030): the profile switches the source epss on and reads it from the mirror repository
 * (deploy/ui-dev/config.sh); the seed uploads the made-up file of the advisories' CVE aliases (advisories.ts epssFile, a few kilobytes),
 * runs `vuln-sync-epss` and waits until its row is complete.
 */
export async function syncExploitProbabilities(admin: Api): Promise<void> {
  const file = `/api/v1/projects/${advisoryMirror.project}/repositories/${advisoryMirror.key}/content/epss/epss_scores-current.csv.gz`;
  await expectStatus(await admin.put(file, epssFile(), { 'Content-Type': 'application/gzip' }), [200, 201], 'upload the EPSS file');
  for (let i = 0; i < 60; i++) {
    if (i % 20 === 0) await expectStatus(await admin.post('/api/v1/system/tasks/vuln-sync-epss/run', {}), [202, 409], 'run the EPSS sync');
    const res = await admin.get('/api/v1/vulnerabilities/sources');
    if (res.ok()) {
      const rows = ((await res.json()) as { items: { source: string; state: string; records: number }[] }).items;
      if (rows.some((r) => r.source === 'epss' && r.state === 'complete' && r.records > 0)) return;
    }
    await new Promise((r) => setTimeout(r, 1000));
  }
  throw new Error('the EPSS file was not imported within a minute');
}

/**
 * The trend over 30 days (G5-54): the seed's findings are all detected within its own minutes, so the chart showed one day. The
 * findings of the many-version package are spread by SQL over the 30 days before, each on a day from its version and advisory, so the
 * bands rise over the month and are the same in every seed. None is resolved by SQL: a status is the triage's, and the grades of the
 * versions table stay as the cycle made them. Only findings detected in the last day are moved, so a second seed moves nothing again.
 */
function spreadDetections(): void {
  psql(`UPDATE vuln_finding SET detected_at = now() - make_interval(days => 1 + abs(hashtext(version || advisory_id)) % 30)
         WHERE package_name = '${manyVersionsPackage.name}' AND detected_at > now() - interval '1 day';`);
}

/**
 * One Medium finding of the public package's graded version dismissed as a triager would (R-UI-224): the version page of a visitor without
 * a session shows neither its row nor a count of it, a signed-in reader's report still lists it. Once: a second seed finds it dismissed.
 * The dismissal is an accepted risk that ends in 90 days (R-VULN-031), so the report and the finding page show *Dismissed until*; every
 * seed moves its end 90 days ahead again, so the task vuln-dismissal-expiry never returns it on a render instance that lives long.
 */
function publicDismissed(): void {
  psql(`UPDATE vuln_finding SET status = 'dismissed', dismissal_reason = 'risk_accepted', status_before_dismissal = 'needs_triage'
         WHERE id = (SELECT f.id FROM vuln_finding f JOIN repositories r ON r.id = f.repo_id
                      WHERE r.key = 'npm-open-source' AND f.package_name = '${publicGradedPackage.name}' AND f.version = '${publicGradedPackage.version}'
                        AND f.severity = 'medium' AND f.status = 'needs_triage'
                        AND NOT EXISTS (SELECT 1 FROM vuln_finding d WHERE d.repo_id = f.repo_id AND d.package_name = f.package_name AND d.status = 'dismissed')
                      ORDER BY f.advisory_id LIMIT 1);`);
  psql(`UPDATE vuln_finding f SET dismissed_until = date_trunc('second', now()) + interval '90 days', dismissal_reason = 'risk_accepted'
          FROM repositories r
         WHERE r.id = f.repo_id AND r.key = 'npm-open-source' AND f.package_name = '${publicGradedPackage.name}' AND f.status = 'dismissed';`);
}

async function idOf(admin: Api, name: string, repository = `${mainProject}/npm-vendor`, format = 'npm'): Promise<string> {
  const list = await admin.get(`/api/v1/packages?repository=${repository}&format=${format}&q=${name}`);
  await expectStatus(list, [200], `find ${name}`);
  const item = ((await list.json()) as { items: { id: string; name: string }[] }).items.find((p) => p.name === name);
  if (!item) throw new Error(`${name} was not published`);
  return item.id;
}

/**
 * Fetches the tarballs of {@link fetchedVersions} once, so that the column **Last download** of the versions table has times (R-API-065)
 * and the other versions read "Never". A version that was fetched before is not fetched again: a second run adds nothing.
 */
async function fetchOnce(ctx: APIRequestContext, auth: Record<string, string>): Promise<void> {
  const lookup = await patient(() => ctx.get(`/api/v1/packages/lookup?format=npm&name=${manyVersionsPackage.name}`, { headers: auth }));
  await expectStatus(lookup, [200], `look up ${manyVersionsPackage.name}`);
  const id = ((await lookup.json()) as { id: string }).id;
  for (const version of fetchedVersions) {
    const detail = await patient(() => ctx.get(`/api/v1/packages/${id}/versions/${version}`, { headers: auth }));
    await expectStatus(detail, [200], `${manyVersionsPackage.name}@${version}`);
    if (((await detail.json()) as { lastDownloadedAt: string | null }).lastDownloadedAt) continue;
    const tarball = `/api/npm/${mainProject}/${manyVersionsPackage.repo}/${manyVersionsPackage.name}/-/${manyVersionsPackage.name}-${version}.tgz`;
    await expectStatus(await patient(() => ctx.get(tarball, { headers: auth })), [200], `fetch ${manyVersionsPackage.name}@${version}`);
  }
}

/**
 * A `.nupkg`: the nuspec and one library, as `dotnet pack` builds it; the same version gives the same bytes, so a second push replays. The
 * first version targets net6.0, whose own release line ended and which .NET 10 runs (R-VULN-038: no cap, the fact on its card); the
 * others net8.0.
 */
function nupkg(id: string, version: string): Buffer {
  const target = version === nugetPackage.versions[0] ? 'net6.0' : 'net8.0';
  const nuspec = `<?xml version="1.0" encoding="utf-8"?>
<package xmlns="http://schemas.microsoft.com/packaging/2013/05/nuspec.xsd">
  <metadata>
    <id>${id}</id>
    <version>${version}</version>
    <authors>Platform engineering</authors>
    <description>Logging abstractions shared by the platform's .NET services.</description>
    <license type="expression">MIT</license>
    <projectUrl>https://git.example.invalid/platform/logging</projectUrl>
    <repository type="git" url="https://git.example.invalid/platform/logging.git" />
    <tags>logging diagnostics</tags>
    <dependencies>
      <group targetFramework="${target}">
        <dependency id="Microsoft.Extensions.Logging.Abstractions" version="${target === 'net6.0' ? '6.0.0' : '8.0.0'}" />
      </group>
      <group targetFramework=".NETStandard2.0" />
    </dependencies>
  </metadata>
</package>
`;
  return zipArchive([
    { name: `${id}.nuspec`, data: Buffer.from(nuspec) },
    { name: `lib/${target}/${id}.dll`, data: Buffer.from(`MZ ${id} ${version}`) },
  ]);
}

/** The NuGet package of {@link nugetPackage}, pushed as `curl` would: the bare package as the body (R-NUGET-006). */
async function publishNuget(ctx: APIRequestContext, auth: Record<string, string>): Promise<void> {
  for (const version of nugetPackage.versions) {
    const res = await patient(() =>
      ctx.put(`/api/nuget/${otherProject}/${nugetPackage.repo}/v3/package`, {
      data: nupkg(nugetPackage.name, version),
      headers: { ...auth, 'Content-Type': 'application/octet-stream' },
    }),
    );
    await expectStatus(res, [200, 201, 202, 409], `nuget push ${nugetPackage.name} ${version}`);
  }
  // The package the walk of the screen's upload chooses (screen-upload.ts).
  for (const [resource, data] of [['package', screenUploadPackage()], ['symbolpackage', screenUploadSymbols()]] as const) {
    const res = await patient(() =>
      ctx.put(`/api/nuget/${otherProject}/nuget-internal/v3/${resource}`, { data, headers: { ...auth, 'Content-Type': 'application/octet-stream' } }),
    );
    await expectStatus(res, [200, 201, 202, 409], `nuget push ${screenUpload.id} ${resource}`);
  }
}

/** An `ar` archive of dpkg: the global header, then a 60-byte header per member and its data padded to an even length. */
export function ar(members: readonly (readonly [string, Buffer])[]): Buffer {
  const parts: Buffer[] = [Buffer.from('!<arch>\n')];
  for (const [name, data] of members) {
    const header = `${name.padEnd(16)}${'1767225600'.padEnd(12)}${'0'.padEnd(6)}${'0'.padEnd(6)}${'100644'.padEnd(8)}${String(data.length).padEnd(10)}\u0060\n`;
    parts.push(Buffer.from(header, 'ascii'), data);
    if (data.length % 2 === 1) parts.push(Buffer.from('\n'));
  }
  return Buffer.concat(parts);
}

/** A `.deb` of one script, as test/debstub/debgen builds it. */
export function deb(name: string, version: string): Buffer {
  const script = Buffer.from(`#!/bin/sh\necho '${name} ${version}'\n`);
  const control =
    `Package: ${name}\nVersion: ${version}\nArchitecture: amd64\nMaintainer: Platform engineering <platform@example.invalid>\n` +
    'Installed-Size: 1\nDepends: libc6 (>= 2.36), ca-certificates\nSection: admin\nPriority: optional\n' +
    'Homepage: https://git.example.invalid/platform/acme-agent\n' +
    'Description: the agent of the platform team\n Collects the host facts the platform dashboards show.\n';
  return ar([
    ['debian-binary', Buffer.from('2.0\n')],
    ['control.tar.gz', tarGz([['./', Buffer.alloc(0)], ['./control', Buffer.from(control)], ['./postinst', Buffer.from('#!/bin/sh\nset -e\nldconfig\n')]])],
    [
      'data.tar.gz',
      tarGz([
        ['./', Buffer.alloc(0)],
        ['./usr/', Buffer.alloc(0)],
        ['./usr/bin/', Buffer.alloc(0)],
        [`./usr/bin/${name}`, script],
      ]),
    ],
  ]);
}

/**
 * The Debian package of {@link debPackage}, uploaded to the suite stable (R-DEB-006); its newest version also to bookworm and to
 * bullseye-security, whose names are codenames of a supported and of an ended release, so that the index state names both (Q-VULN-340).
 */
async function publishDeb(ctx: APIRequestContext, auth: Record<string, string>): Promise<void> {
  for (const version of debPackage.versions) {
    const file = `${debPackage.name}_${version}_amd64.deb`;
    const suites = version === debPackage.versions.at(-1) ? debSuites : debSuites.slice(0, 1);
    const query = `${suites.map((s) => `distribution=${s}`).join('&')}&component=main`;
    const res = await patient(() =>
      ctx.put(`/api/deb/${otherProject}/${debPackage.repo}/upload/${file}?${query}`, {
      data: deb(debPackage.name, version),
      headers: { ...auth, 'Content-Type': 'application/vnd.debian.binary-package' },
    }),
    );
    await expectStatus(res, [200, 201, 409], `deb upload ${file}`);
  }
}

/** One example of the module {@link mountModule}: a play of about forty lines. */
function mountExample(n: number): string {
  const lines = [
    `- name: Prepare data volume ${n}`,
    '  hosts: storage',
    '  become: true',
    '  vars:',
    `    volume_label: data${n}`,
    '    mount_root: /srv/volumes',
    '  tasks:',
    `    - name: Mount volume ${n} by its label (example ${n})`,
    '      acme.platform.mount_volume:',
    '        path: "{{ mount_root }}/{{ volume_label }}"',
    "        src: 'LABEL={{ volume_label }}'",
    '        fstype: ext4',
    '        state: mounted',
    '        opts:',
    '          - noatime',
    '          - nodev',
    '        backup: true  # keep the previous fstab',
    '        retry:',
    `          count: ${n + 2}`,
    '          backoff:',
    '            seconds: 1.5',
    '            jitter: false',
    '      register: mounted',
    '',
    '    - name: Show what changed',
    '      ansible.builtin.debug:',
    '        msg: "{{ mounted.dev.name }} at {{ mounted.dev.uuid }}"',
    '      when: mounted is changed',
    '',
    '    - name: Write a marker',
    '      ansible.builtin.shell: |',
    '        set -eu',
    '        echo "volume: {{ volume_label }}" > {{ mount_root }}/.marker',
    '        sync',
    '      args:',
    '        creates: "{{ mount_root }}/.marker"',
    '',
    '    - name: Check the mount',
    '      ansible.builtin.command: findmnt --target {{ mount_root }}',
    '      changed_when: false',
  ];
  return lines.join('\n');
}

/**
 * A module as the documentation of a real collection writes it (R-ANS-048 to R-ANS-050): twenty options, suboptions three levels deep,
 * choices, defaults, aliases, a long description with the markup's macros, attributes, see-also, three examples of forty lines and
 * nested return values.
 */
function mountModule(): string {
  const more = Array.from(
    { length: 9 },
    (_, i) => `  option_${String(i + 1).padStart(2, '0')}:\n    description: An extra setting number ${i + 1} that O(state=mounted) reads.\n    type: ${['str', 'int', 'bool'][i % 3]}\n${i % 3 === 1 ? '    default: 10\n' : ''}`,
  ).join('');
  return `#!/usr/bin/python
DOCUMENTATION = r'''
module: mount_volume
short_description: Control active and configured mount points of the platform's volumes
version_added: "1.0.0"
extends_documentation_fragment:
  - acme.platform.connection
  - acme.notes.audit
  - ansible.builtin.files
  - community.general.attributes
description:
  - Controls active and configured mount points in C(/etc/fstab) for the volumes of the platform, with retries for slow devices.
    Create the mount point first with M(ansible.builtin.file), and write the release notes of a mount with the filter
    P(acme.notes.notes_format#filter) of the notes collection.
  - Use O(state=mounted) to mount a device and write it to the fstab, or O(state=present) to write the entry only. The options in
    O(opts) are passed to the mount command; B(never) put credentials there, use O(credentials.file) instead.
  - The module returns the device in RV(dev) and its RV(dev.name). See M(acme.platform.mount_volume) for the plain case, the lookup
    P(acme.platform.env_vars#lookup) to read the settings from the environment and the callback P(acme.platform.timer#callback) to time
    the mounts. Set E(PLATFORM_MOUNT_DEBUG) for a trace. HORIZONTALLINE
    Since version 1.1.0 a value of V(auto) for O(fstype) asks the kernel.
author:
  - Platform engineering (@platform)
  - Jane Maintainer (@jane)
requirements:
  - util-linux >= 2.36
  - python >= 3.9
notes:
  - Remounting needs O(state=remounted) and works on Linux only.
  - Refer to U(https://docs.ansible.com/ansible/latest/collections/ansible/posix/mount_module.html) for the module this follows.
seealso:
  - module: ansible.posix.mount
    description: The general module for mount points.
  - module: ansible.builtin.file
    description: Creates the directory of a mount point.
  - plugin: acme.platform.env_vars
    plugin_type: lookup
    description: Reads the settings of a volume from the environment.
  - name: Filesystem table
    description: The format of the fstab.
    link: https://man7.org/linux/man-pages/man5/fstab.5.html
attributes:
  check_mode:
    support: full
    description: Can run in check mode and return changed status prediction without modifying target.
  diff_mode:
    support: partial
    description: Will return details on what has changed (or possibly needs changing in check_mode), when in diff mode.
    details: Only the fstab entry is compared, not the mounted state.
  platform:
    support: full
    platforms: posix
    description: Target OS/families that can be operated against.
options:
  path:
    description: Path to the mount point (for example C(/mnt/files)).
    type: path
    required: true
    aliases: [name]
  src:
    description: Device (or NFS volume, or something else) to be mounted on O(path). Required when O(state) is V(mounted) or V(present).
    type: path
    aliases: [source, device]
  fstype:
    description: Filesystem type, or V(auto) to let the kernel decide.
    type: str
    default: auto
    version_added: "1.1.0"
  state:
    description: Whether the mount point is mounted, only in the fstab, unmounted or absent.
    type: str
    required: true
    choices: [absent, mounted, present, unmounted, remounted]
  opts:
    description: Mount options (see fstab(5), or vfstab(4) on Solaris).
    type: list
    elements: str
    default: [defaults]
  backup:
    description: Create a backup file including the timestamp information so you can get the original file back.
    type: bool
    default: false
  boot:
    description: Determines if the filesystem should be mounted on boot.
    type: bool
    default: true
  retry:
    description: How a slow device is waited for.
    type: dict
    suboptions:
      count:
        description: How often to try again.
        type: int
        default: 3
      backoff:
        description: The waiting between two tries.
        type: dict
        suboptions:
          seconds:
            description: Seconds between two tries.
            type: float
            default: 1.5
          jitter:
            description: Spread the tries over a random share of O(retry.backoff.seconds).
            type: bool
            default: false
  credentials:
    description: Where the credentials of a network volume come from.
    type: dict
    suboptions:
      file:
        description: A file with the credentials, readable by root only.
        type: path
      user:
        description: The user, when no O(credentials.file) is given.
        type: str
${more}'''

EXAMPLES = r'''
${[1, 2, 3].map(mountExample).join('\n\n')}
'''

RETURN = r'''
dev:
  description: The device that was mounted.
  returned: success
  type: dict
  contains:
    name:
      description: The name of the device.
      type: str
      sample: /dev/sdb1
    uuid:
      description: The UUID of its filesystem.
      type: str
      sample: 4f3c1a2e-9b0d-4f6a-8c55-1d2e3f4a5b6c
    usage:
      description: The space used, after the mount.
      type: dict
      version_added: "1.1.0"
      sample: {"used": 1024, "free": 4096, "ok": true, "labels": ["data", "fast"]}
backup_file:
  description: The name of the backup file of the fstab.
  returned: changed and O(backup) is V(true)
  type: str
  sample: /etc/fstab.2026-11-25@21:38:06~
'''
`;
}

/** A lookup plugin with its terms and options configured by ini, env and vars (R-ANS-049, R-ANS-050). */
const envVarsLookup = `DOCUMENTATION = r'''
name: env_vars
short_description: Read the settings of a volume from the environment
version_added: "1.1.0"
description:
  - Returns the values of the environment variables named in the terms, with O(prefix) in front.
options:
  _terms:
    description: The names of the variables.
    type: list
    elements: str
    required: true
  prefix:
    description: The prefix of every name.
    type: str
    default: PLATFORM_
    ini:
      - section: platform_lookup
        key: prefix
    env:
      - name: PLATFORM_LOOKUP_PREFIX
    vars:
      - name: platform_lookup_prefix
  default:
    description: The value of a variable that is not set.
    type: raw
    version_added: "1.1.0"
    env:
      - name: PLATFORM_LOOKUP_DEFAULT
'''

EXAMPLES = r'''
- name: Read two settings
  ansible.builtin.debug:
    msg: "{{ lookup('acme.platform.env_vars', 'VOLUME', 'ROOT', prefix='APP_') }}"
'''

RETURN = r'''
_list:
  description: The values, in the order of the terms.
  type: list
  elements: str
'''
`;

/** A callback plugin configured by ini, env and a play keyword (R-ANS-049). */
const timerCallback = `DOCUMENTATION = r'''
name: timer
type: aggregate
short_description: Adds the time of every task to the summary
version_added: "1.0.0"
description:
  - Prints the time of each task at the end of the play, sorted by O(sort_order).
requirements:
  - enable in the configuration
options:
  sort_order:
    description: The order of the summary.
    type: str
    default: descending
    choices: [descending, ascending, none]
    ini:
      - section: callback_timer
        key: sort_order
    env:
      - name: PLATFORM_TIMER_SORT_ORDER
  summary_only:
    description: Only the summary, not each task.
    type: bool
    default: false
    version_added: "1.1.0"
    ini:
      - section: callback_timer
        key: summary_only
    env:
      - name: PLATFORM_TIMER_SUMMARY_ONLY
    keyword:
      - name: timer_summary_only
'''
`;

/** The fragment the module extends (R-ANS-051): the connection's options and a note, merged into its page. */
const connectionFragment = `# -*- coding: utf-8 -*-


class ModuleDocFragment(object):
    # The options every module of the platform takes to reach its API.
    DOCUMENTATION = r'''
options:
  api_url:
    description:
      - The address of the platform's API, for example V(https://platform.example.invalid/api).
    type: str
    required: true
  api_token:
    description: A token of the platform's API. Set it from a vault, never in the play.
    type: str
    aliases: [token]
  validate_certs:
    description: Whether the certificate of the API is checked.
    type: bool
    default: true
notes:
  - The API answers within 30 seconds; a slower answer is an error.
'''
`;

/** The fragment of another collection the module extends (R-ANS-051): {@link ansibleNotesPackage} holds it, in the same repository. */
const auditFragment = `# -*- coding: utf-8 -*-


class ModuleDocFragment(object):
    # The options of every module that writes a note about its change.
    DOCUMENTATION = r'''
options:
  audit_note:
    description:
      - The text of the note the change leaves in the audit log. No note is written when it is empty.
    type: str
    version_added: 1.0.0
  audit_level:
    description: The least level of a change that is noted.
    type: str
    choices: [info, warning]
    default: info
notes:
  - A note is written after the change, so a failed task leaves none.
'''
`;

/** The argument specs of the role agent (R-ANS-052): two entry points, one with nested options. */
const agentArgumentSpecs = `---
argument_specs:
  main:
    short_description: Install and start the platform's agent
    description:
      - Installs the agent from the platform's package repository and starts its service.
      - Set O(agent_tls.cert) and O(agent_tls.key) to talk to the platform over TLS.
    author:
      - Platform engineering (@platform)
    version_added: 1.2.0
    options:
      agent_version:
        description: The version of the agent's package; the newest when empty.
        type: str
      agent_port:
        description: The port the agent listens on.
        type: int
        default: 9100
      agent_tls:
        description: The agent's certificate and key.
        type: dict
        options:
          cert:
            description: The path of the certificate on the host.
            type: path
            required: true
          key:
            description: The path of the private key on the host.
            type: path
            required: true
          protocols:
            description: The TLS versions the agent accepts.
            type: list
            elements: str
            choices: [TLSv1.2, TLSv1.3]
            default: [TLSv1.3]
  upgrade:
    short_description: Upgrade the agent in place
    description:
      - Upgrades the agent and restarts it only when O(agent_restart) is true.
    options:
      agent_restart:
        description: Whether the service is restarted after the upgrade.
        type: bool
        default: true
`;

/**
 * The changelog configuration of antsibull-changelog: its standard categories and one of the collection's own, `packaging`, which the
 * changelog's page titles as written here, in any reader's language (R-ANS-053).
 */
const platformChangelogConfig = `changelog_filename_template: ../CHANGELOG.rst
sections:
- - major_changes
  - Major Changes
- - minor_changes
  - Minor Changes
- - breaking_changes
  - Breaking Changes / Porting Guide
- - deprecated_features
  - Deprecated Features
- - removed_features
  - Removed Features (previously deprecated)
- - security_fixes
  - Security Fixes
- - bugfixes
  - Bugfixes
- - known_issues
  - Known Issues
- - packaging
  - Packaging and Distribution
title: Acme Platform
`;

/** A changelog of antsibull-changelog (R-ANS-053): five versions, every category and one of its own, a new module, plugins and a role. */
const platformChangelog = `ancestor: null
releases:
  1.0.0:
    changes:
      release_summary: First release of the platform's collection.
    modules:
    - description: Control active and configured mount points of the platform's volumes
      name: mount_volume
      namespace: ''
    release_date: '2026-01-12'
  1.0.1:
    changes:
      bugfixes:
      - mount_volume - a device name with a space is quoted in the fstab (https://git.example.invalid/acme/platform/pull/4).
      release_summary: Bugfix release.
    release_date: '2026-02-03'
  1.1.0:
    changes:
      deprecated_features:
      - mount_volume - the option \`\`opts\`\` as a string is deprecated, give a list.
      minor_changes:
      - mount_volume - the option \`\`fstype\`\` takes \`\`auto\`\`.
      - The lookup reads variables with a prefix, see \`the guide <https://git.example.invalid/acme/platform/docs>\`_.
      release_summary: Feature release.
      security_fixes:
      - mount_volume - the credentials file is written with mode 0600.
    plugins:
      callback:
      - description: Times every task and the play
        name: timer
        namespace: null
      lookup:
      - description: Read settings from the environment
        name: env_vars
        namespace: null
    release_date: '2026-03-20'
  1.1.1:
    changes:
      known_issues:
      - mount_volume - a remount of a busy NFS share can take a minute.
      release_summary: Maintenance release.
    release_date: '2026-04-02'
  1.2.0:
    changes:
      breaking_changes:
      - The collection needs ansible-core 2.15 or later.
      major_changes:
      - Every module reads the connection to the platform from one shared fragment.
      removed_features:
      - mount_volume - the option \`\`legacy_mode\`\` is removed.
      packaging:
      - The collection is built with ansible-core 2.17 and signed with the platform team's key.
      release_summary: Feature release with a role.
    objects:
      role:
      - description: Install and start the platform's agent
        name: agent
        namespace: null
    release_date: '2026-05-15'
`;

/** A collection archive with the MANIFEST.json and FILES.json ansible-galaxy builds (test/ansiblestub/ansiblegen). */
export function collection(namespace: string, name: string, version: string, more: readonly (readonly [string, string])[] = []): Buffer {
  const files: [string, Buffer][] = [
    ['README.md', Buffer.from(`# ${namespace}.${name}\n\nRoles and modules of the platform team, version ${version}.\n`)],
    ['changelogs/changelog.yaml', Buffer.from(platformChangelog)],
    ['changelogs/config.yaml', Buffer.from(platformChangelogConfig)],
    ['meta/runtime.yml', Buffer.from("requires_ansible: '>=2.15.0'\n")],
    ['plugins/callback/timer.py', Buffer.from(timerCallback)],
    ['plugins/doc_fragments/connection.py', Buffer.from(connectionFragment)],
    ['plugins/lookup/env_vars.py', Buffer.from(envVarsLookup)],
    ['plugins/modules/mount_volume.py', Buffer.from(mountModule())],
    ['roles/agent/tasks/main.yml', Buffer.from('---\n- name: Install the agent\n  ansible.builtin.package:\n    name: acme-agent\n')],
    ['roles/agent/meta/argument_specs.yml', Buffer.from(agentArgumentSpecs)],
    ['roles/agent/meta/main.yml', Buffer.from("---\ngalaxy_info:\n  author: platform\n  description: the agent\n  license: MIT\n  min_ansible_version: '2.15'\n  platforms: []\ndependencies: []\n")],
    ...more.map(([path, text]): [string, Buffer] => [path, Buffer.from(text)]),
  ];
  const dirs = [
    'changelogs',
    'meta',
    'plugins',
    'plugins/callback',
    'plugins/doc_fragments',
    'plugins/lookup',
    'plugins/modules',
    'roles',
    'roles/agent',
    'roles/agent/meta',
    'roles/agent/tasks',
    ...more.flatMap(([path]) => path.split('/').slice(0, -1).map((_, i, parts) => parts.slice(0, i + 1).join('/'))),
  ];
  return archive(namespace, name, version, files, [...new Set(dirs)]);
}

/** The archive of {@link ansibleNotesPackage}: a README, a CHANGELOG.md (R-ANS-053) and a fragment another collection takes over (R-ANS-051). */
function notesCollection(namespace: string, name: string, version: string): Buffer {
  const changelog = [
    '# Changelog',
    '',
    '## 1.0.0 (2026-05-20)',
    '',
    '### Added',
    '',
    '- The role `notes` writes release notes into the play\'s log.',
    '- A filter `notes_format` that renders a note as Markdown.',
    '',
    '### Fixed',
    '',
    '- A note with a `<tag>` is written as text.',
    '',
    '## 0.9.0 (2026-04-30)',
    '',
    '- First preview.',
    '',
  ].join('\n');
  const files: [string, Buffer][] = [
    ['CHANGELOG.md', Buffer.from(changelog)],
    ['README.md', Buffer.from(`# ${namespace}.${name}\n\nRelease notes in the play, version ${version}.\n`)],
    // ansible-core 2.9 and 2.10 only, both ended (R-VULN-038): N/A, its end of life beside it.
    ['meta/runtime.yml', Buffer.from("requires_ansible: '>=2.9,<2.11'\n")],
    ['plugins/doc_fragments/audit.py', Buffer.from(auditFragment)],
  ];
  return archive(namespace, name, version, files, ['meta', 'plugins', 'plugins/doc_fragments']);
}

/**
 * The tar.gz of a collection: its files and directories, with the FILES.json and MANIFEST.json ansible-galaxy writes, and the collections
 * it depends on (none unless given).
 */
export function archive(
  namespace: string,
  name: string,
  version: string,
  files: [string, Buffer][],
  dirs: string[],
  dependencies: Readonly<Record<string, string>> = {},
): Buffer {
  const sha = (b: Buffer): string => createHash('sha256').update(b).digest('hex');
  const list = [
    { name: '.', ftype: 'dir', chksum_type: null, chksum_sha256: null, format: 1 },
    ...[...dirs.map((d) => [d, null] as const), ...files]
      .sort((a, b) => a[0].localeCompare(b[0]))
      .map(([n, data]) =>
        data === null
          ? { name: n, ftype: 'dir', chksum_type: null, chksum_sha256: null, format: 1 }
          : { name: n, ftype: 'file', chksum_type: 'sha256', chksum_sha256: sha(data), format: 1 },
      ),
  ];
  const filesJson = Buffer.from(JSON.stringify({ files: list, format: 1 }, null, 4));
  const manifest = Buffer.from(
    JSON.stringify(
      {
        collection_info: {
          namespace,
          name,
          version,
          authors: ['Platform engineering <platform@example.invalid>'],
          readme: 'README.md',
          tags: ['platform', 'agent'],
          description: 'Roles and modules of the platform team',
          license: ['MIT'],
          license_file: null,
          dependencies,
          repository: `https://git.example.invalid/${namespace}/${name}`,
          documentation: `https://git.example.invalid/${namespace}/${name}/docs`,
          homepage: `https://git.example.invalid/${namespace}/${name}`,
          issues: `https://git.example.invalid/${namespace}/${name}/issues`,
        },
        file_manifest_file: { name: 'FILES.json', ftype: 'file', chksum_type: 'sha256', chksum_sha256: sha(filesJson), format: 1 },
        format: 1,
      },
      null,
      4,
    ),
  );
  return tarGz([
    ['FILES.json', filesJson],
    ['MANIFEST.json', manifest],
    ...dirs.map((d): [string, Buffer] => [`${d}/`, Buffer.alloc(0)]),
    ...files,
  ]);
}

/** The collections of {@link ansiblePackage} and {@link ansibleNotesPackage}, published as ansible-galaxy does (R-ANS-008). */
async function publishCollections(ctx: APIRequestContext, auth: Record<string, string>): Promise<void> {
  const all = [
    ...ansiblePackage.versions.map((v) => ({ pkg: ansiblePackage, version: v, build: collection })),
    ...ansibleNotesPackage.versions.map((v) => ({ pkg: ansibleNotesPackage, version: v, build: notesCollection })),
  ];
  for (const { pkg, version, build } of all) {
    const tgz = build(pkg.namespace, pkg.name, version);
    const res = await patient(() =>
      ctx.post(`/api/ansible/${otherProject}/${pkg.repo}/v3/artifacts/collections/`, {
        headers: auth,
        multipart: {
          sha256: createHash('sha256').update(tgz).digest('hex'),
          file: { name: `${pkg.namespace}-${pkg.name}-${version}.tar.gz`, mimeType: 'application/gzip', buffer: tgz },
        },
      }),
    );
    await expectStatus(res, [200, 201, 202, 409], `ansible publish ${pkg.namespace}.${pkg.name} ${version}`);
  }
}

/**
 * The versions of {@link terraformModule}, uploaded as the publish snippet does (R-TF-004): a main.tf and a README.md at the root, which
 * the version's page shows (R-TF-022): a usage block and the tables of its inputs and outputs, as a module's README has them. The newer
 * version has the submodules vpc, whose resource has a provisioner, and subnets and the example basic, each with its main.tf and README
 * (Q-TF-88).
 */
/**
 * The inputs and outputs a module declares beside its main.tf (Q-TF-90): enough rows for the table to grow the page, a required input, a
 * default as written, an object type over lines, a sensitive output; about 1.5 KB.
 */
const moduleVariables = [
  'variable "name" {\n  type        = string\n  description = "The name every resource of the network carries."\n}',
  'variable "azs" {\n  type        = list(string)\n  default     = ["eu-central-1a", "eu-central-1b", "eu-central-1c"]\n  description = "The availability zones the subnets are spread over."\n}',
  'variable "enable_nat_gateway" {\n  type        = bool\n  default     = true\n  description = "Whether the private subnets reach the internet through a NAT gateway."\n}',
  'variable "single_nat_gateway" {\n  type    = bool\n  default = false\n}',
  'variable "tags" {\n  type        = map(string)\n  default     = {}\n  description = "Tags added to every resource."\n}',
  'variable "flow_logs" {\n  type = object({\n    enabled   = bool\n    retention = number\n  })\n  default     = { enabled = false, retention = 30 }\n  description = "The VPC\'s flow logs and how many days they are kept."\n  nullable    = false\n}',
  'variable "admin_token" {\n  type      = string\n  default   = null\n  sensitive = true\n}',
  'output "vpc_id" {\n  value       = aws_vpc.this.id\n  description = "The ID of the VPC."\n}',
  'output "private_subnet_ids" {\n  value       = aws_subnet.private[*].id\n  description = "The IDs of the private subnets, one per availability zone."\n}',
  'output "nat_public_ips" {\n  value = aws_eip.nat[*].public_ip\n}',
  'output "admin_token" {\n  value     = var.admin_token\n  sensitive = true\n}',
].join('\n\n') + '\n';

async function publishModules(ctx: APIRequestContext, auth: Record<string, string>): Promise<void> {
  for (const version of terraformModule.versions) {
    const readme = [
      '# network',
      '',
      `The network of an AWS account, release ${version}: one VPC with a public and a private subnet in each availability zone.`,
      '',
      '## Usage',
      '',
      '```hcl',
      'module "network" {',
      '  source  = "tf.nordwind-logistik.de/acme/network/aws"',
      `  version = "~> ${version}"`,
      '  cidr    = "10.20.0.0/16"',
      '}',
      '```',
      '',
      '## Inputs',
      '',
      '| Name | Type | Description |',
      '|------|------|-------------|',
      "| cidr | string | The VPC's address range |",
      '',
      '## Outputs',
      '',
      '| Name | Description |',
      '|------|-------------|',
      '| release | The release of the module |',
      '',
    ].join('\n');
    const views: [string, Buffer][] =
      version === terraformModule.versions[1]
        ? [
            ['modules/vpc/main.tf', Buffer.from('variable "cidr" {\n  type = string\n}\n\nresource "aws_vpc" "this" {\n  cidr_block = var.cidr\n\n  provisioner "local-exec" {\n    command = "./register-vpc.sh ${self.id}"\n  }\n}\n')],
            [
              'modules/vpc/README.md',
              Buffer.from(
                '# vpc\n\nThe VPC of the network, on its own: one address range, DNS support and host names switched on.\n\n## Usage\n\n' +
                  '```hcl\nmodule "vpc" {\n  source  = "tf.nordwind-logistik.de/acme/network/aws//modules/vpc"\n' +
                  `  version = "~> ${version}"\n  cidr    = "10.20.0.0/16"\n}\n` +
                  '```\n',
              ),
            ],
            ['modules/subnets/main.tf', Buffer.from('variable "vpc_id" {\n  type = string\n}\n')],
            ['modules/subnets/README.md', Buffer.from('# subnets\n\nA public and a private subnet in each availability zone of a VPC.\n')],
            ['examples/basic/main.tf', Buffer.from('module "network" {\n  source = "../.."\n  cidr   = "10.20.0.0/16"\n}\n')],
            ['examples/basic/README.md', Buffer.from('# basic\n\nThe smallest use of the module: one VPC with its default subnets.\n')],
          ]
        : [];
    const archive = tarGz([
      ['main.tf', Buffer.from(`variable "cidr" {\n  type = string\n}\n\noutput "release" {\n  value = "${version}"\n}\n`)],
      ['variables.tf', Buffer.from(moduleVariables)],
      ['versions.tf', Buffer.from('terraform {\n  required_version = ">= 1.6"\n}\n')],
      ['README.md', Buffer.from(readme)],
      ...views,
    ]);
    const url = `/api/terraform/${otherProject}/${terraformModule.repo}/upload/modules/${terraformModule.name}/${version}`;
    const res = await patient(() => ctx.put(url, { data: archive, headers: { ...auth, 'Content-Type': 'application/gzip' } }));
    // The same bytes again answer 200 (R-TF-004), other bytes of a version that exists 409.
    await expectStatus(res, [200, 201, 409], `terraform publish ${terraformModule.name} ${version}`);
  }
  // The older version as a remote's fill marks a module it fetched over HTTP without TLS (formats/terraform.md Q-TF-109), so its page
  // shows the mark (Q-UI-2184). The property is the format's own, which no client may write (R-STOR-020): the profile's database is the seam.
  psql(`INSERT INTO item_properties (item_id, key, value)
          SELECT f.item_id, 'terraform.unencryptedSource', 'true' FROM tf_files f
           WHERE f.repo_id = ${repoId(otherProject, terraformModule.repo)} AND f.name = ${lit(terraformModule.name)}
             AND f.version = ${lit(terraformModule.versions[0])}
          ON CONFLICT DO NOTHING;`);
}

/**
 * The version of {@link terraformProvider}, uploaded as the publish snippet does (R-TF-006): one multipart request with a zip per platform,
 * each holding the provider's executable at its root, and the manifest that names the plugin protocol. Quader writes and signs the
 * `SHA256SUMS`, so the version page shows its key ID and each platform's hashes.
 */
/**
 * The documentation of the seeded provider as tfplugindocs lays out `docs/` (R-TF-023): the overview with a callout, a guide, resources in
 * two subcategories, a data source and a function; about 2 KB.
 */
function providerDocs(type: string): Buffer {
  const page = (title: string, subcategory: string, description: string, body: string) =>
    Buffer.from(
      `---\npage_title: "${title}"\n${subcategory ? `subcategory: "${subcategory}"\n` : ''}description: |-\n  ${description}\n---\n\n${body}\n`,
    );
  const resource = (name: string, what: string, sub: string, kind = 'Resource') =>
    page(`${type}_${name} ${kind} - ${type}`, sub, what, `# ${type}_${name} (${kind})\n\n${what}\n\n## Example Usage\n\n\`\`\`terraform\n` +
      `resource "${type}_${name}" "example" {\n  name = "example"\n}\n\`\`\`\n\n## Schema\n\n### Required\n\n- \`name\` (String) The name.\n\n` +
      `### Read-Only\n\n- \`id\` (String) The identifier.`);
  return tarGz([
    ['docs/index.md', page(`Provider: ${type}`, '', `The ${type} provider manages the items of an inventory.`,
      `# ${type} Provider\n\nThe provider manages the items, shelves and tags of an inventory.\n\n` +
      `-> The provider reads its token from \`INVENTORY_TOKEN\`.\n\n## Example Usage\n\n\`\`\`terraform\nprovider "${type}" {}\n\`\`\``)],
    ['docs/guides/getting-started.md', page('Getting started', '', 'The first item of an inventory.', '# Getting started\n\nCreate a shelf, then an item on it.')],
    ['docs/resources/item.md', resource('item', 'Manages one item of the inventory.', 'Items')],
    ['docs/resources/item_label.md', resource('item_label', 'Prints the label of an item.', 'Items')],
    ['docs/resources/shelf.md', resource('shelf', 'Manages a shelf that holds items.', 'Storage')],
    ['docs/resources/tag.md', resource('tag', 'Manages a tag of items.', '')],
    ['docs/data-sources/item.md', resource('item', 'Reads one item of the inventory.', 'Items', 'Data Source')],
    ['docs/functions/sku.md', page('sku function - inventory', '', 'Formats a stock keeping unit.', '# function: sku\n\nFormats a stock keeping unit.')],
  ]);
}

async function publishProvider(ctx: APIRequestContext, auth: Record<string, string>): Promise<void> {
  const p = terraformProvider;
  const type = p.name.split('/')[1] ?? p.name;
  const file = (name: string, buffer: Buffer, mimeType: string) => ({ name, mimeType, buffer });
  const multipart: Record<string, ReturnType<typeof file>> = {
    manifest: file(`terraform-provider-${type}_${p.version}_manifest.json`, Buffer.from('{"version":1,"metadata":{"protocol_versions":["6.0"]}}'), 'application/json'),
    docs: file(`terraform-provider-${type}_${p.version}_docs.tar.gz`, providerDocs(type), 'application/gzip'),
  };
  for (const platform of p.platforms) {
    const zip = zipArchive([{ name: `terraform-provider-${type}_v${p.version}`, data: Buffer.from(`#!/bin/sh\necho ${type} ${platform}\n`) }]);
    multipart[platform] = file(`terraform-provider-${type}_${p.version}_${platform}.zip`, zip, 'application/zip');
  }
  const url = `/api/terraform/${otherProject}/${p.repo}/upload/providers/${p.name}/${p.version}`;
  const res = await patient(() => ctx.put(url, { multipart, headers: auth }));
  // The same files again answer 200, other bytes of a version that exists 409 (R-TF-006). The seed's files are the same bytes on every
  // run, so a 409 is an instance seeded before the documentation: its version stays sealed without it, and the documentation's screens
  // find no tab until the instance is purged.
  await expectStatus(res, [200, 201, 409], `terraform publish ${p.name} ${p.version}`);
  if (res.status() === 409) {
    console.warn(
      `seed: ${p.name} ${p.version} was seeded before its documentation and keeps the version without it; ` +
        'the screens package-version-terraform-provider-docs and -doc-page fail until the instance is purged ' +
        '(make ui-dev-down UI_INSTANCE=<n> PURGE=1)',
    );
  }
}

/**
 * Pushes the images of a name through `/v2/` with a registry token (R-OCI-005): each a small image (one layer, a config, a manifest)
 * under each of its tags. Every image of the name has the same layer (`bastions.ts` names its blob's digest); the configs of all but the
 * first carry the commit as a label, so each is a manifest of its own. A few hundred bytes per image.
 */
export async function pushImage(ctx: APIRequestContext, edge: string, pat: string, image: (typeof images)[number]): Promise<void> {
  const repo = `${image.project}/${image.repo}/${image.name}`;
  const bearer = await registryToken(ctx, edge, pat, repo);
  const auth = { Authorization: `Bearer ${bearer}` };
  const content = tarEntry('etc/acme-release', Buffer.from(`${image.name}\n`));
  const layer = gzipSync(content);
  const digestOf = (b: Buffer): string => `sha256:${createHash('sha256').update(b).digest('hex')}`;
  const upload = async (blob: Buffer): Promise<void> => {
    const digest = digestOf(blob);
    if ((await ctx.head(`/v2/${repo}/blobs/${digest}`, { headers: auth })).status() === 200) return;
    const start = await ctx.post(`/v2/${repo}/blobs/uploads/`, { headers: auth });
    await expectStatus(start, [202], `start upload ${repo}`);
    const location = new URL(start.headers()['location'] ?? '', edge);
    location.searchParams.set('digest', digest);
    const put = await ctx.put(location.pathname + location.search, {
      data: blob,
      headers: { ...auth, 'Content-Type': 'application/octet-stream' },
    });
    await expectStatus(put, [201], `upload blob ${repo}`);
  };
  await upload(layer);
  for (const [i, tags] of image.images.entries()) {
    const labels: Record<string, string> = { 'org.opencontainers.image.title': image.name };
    // The commit of a `sha-` tag, else a tag that is a whole commit's hash (both commit tags, Q-OCI-356).
    const commit = tags.find((t) => t.startsWith('sha-'))?.slice(4) ?? tags.find((t) => /^[0-9a-f]{40}$/.test(t));
    if (i > 0 && commit) labels['org.opencontainers.image.revision'] = commit;
    const config = Buffer.from(JSON.stringify({ architecture: 'amd64', os: 'linux', config: { Labels: labels }, rootfs: rootfsOf([content]) }));
    await upload(config);
    const manifest = Buffer.from(
      JSON.stringify({
        schemaVersion: 2,
        mediaType: 'application/vnd.oci.image.manifest.v1+json',
        config: { mediaType: 'application/vnd.oci.image.config.v1+json', digest: digestOf(config), size: config.length },
        layers: [{ mediaType: 'application/vnd.oci.image.layer.v1.tar+gzip', digest: digestOf(layer), size: layer.length }],
        annotations: { 'org.opencontainers.image.description': `The ${image.name} image of the renders` },
      }),
    );
    for (const tag of tags) {
      const res = await patient(() =>
        ctx.put(`/v2/${repo}/manifests/${tag}`, {
          data: manifest,
          headers: { ...auth, 'Content-Type': 'application/vnd.oci.image.manifest.v1+json' },
        }),
      );
      await expectStatus(res, [201], `push ${repo}:${tag}`);
    }
  }
}

/**
 * The images of an image's facts (formats/oci.md R-OCI-039 to R-OCI-041) in `images`: `facts/web-api`, an index of six platforms and
 * a BuildKit attestation, whose platforms have twenty layers each and a configuration with thirty environment entries of long values,
 * labels with addresses and a history of forty steps with long `RUN` commands, under three tags; `facts/bare`, an image without any
 * annotation or label; and two Helm charts, one with its README and one deprecated without (R-OCI-042). Every layer is a tar of a few bytes; a run again
 * pushes the same bytes.
 */
export const factsImages = { index: 'facts/web-api', tags: ['2.4.1', '2.4', 'latest'], bare: 'facts/bare', chart: 'charts/web-api', oldChart: 'charts/web-api-legacy' } as const;

/**
 * The model artifacts beside the images (formats/oci.md R-OCI-047 to R-OCI-049, api-and-ui.md R-UI-287), each as its client writes it,
 * with layers of a few bytes: a Docker model whose layers name no path (named by their roles), a ModelPack whose layers name their paths,
 * and a KitOps ModelKit whose Kitfile names its layers' paths, each layer an uncompressed tar.
 */
export const factsModels = {
  docker: { name: 'models/smollm2', tag: '360M-Q4_K_M' },
  modelpack: { name: 'models/granite-code', tag: '8b-instruct' },
  kitops: { name: 'models/sentiment-kit', tag: '1.2.0' },
} as const;

export async function seedImageFacts(ctx: APIRequestContext, edge: string, pat: string): Promise<void> {
  const digestOf = (b: Buffer): string => `sha256:${createHash('sha256').update(b).digest('hex')}`;
  const push = async (name: string): Promise<{ blob: (b: Buffer) => Promise<string>; manifest: (ref: string, body: Buffer, type: string) => Promise<void> }> => {
    const repo = `${mainProject}/images/${name}`;
    const auth = { Authorization: `Bearer ${await registryToken(ctx, edge, pat, repo)}` };
    return {
      blob: async (b: Buffer): Promise<string> => {
        const digest = digestOf(b);
        if ((await ctx.head(`/v2/${repo}/blobs/${digest}`, { headers: auth })).status() === 200) return digest;
        const start = await ctx.post(`/v2/${repo}/blobs/uploads/`, { headers: auth });
        await expectStatus(start, [202], `start upload ${repo}`);
        const location = new URL(start.headers()['location'] ?? '', edge);
        location.searchParams.set('digest', digest);
        const put = await ctx.put(location.pathname + location.search, { data: b, headers: { ...auth, 'Content-Type': 'application/octet-stream' } });
        await expectStatus(put, [201], `upload blob ${repo}`);
        return digest;
      },
      manifest: async (ref: string, body: Buffer, type: string): Promise<void> => {
        const res = await patient(() => ctx.put(`/v2/${repo}/manifests/${ref}`, { data: body, headers: { ...auth, 'Content-Type': type } }));
        await expectStatus(res, [201], `push ${repo}:${ref}`);
      },
    };
  };
  const json = (v: unknown): Buffer => Buffer.from(JSON.stringify(v));
  const ociManifest = 'application/vnd.oci.image.manifest.v1+json';
  const layerType = 'application/vnd.oci.image.layer.v1.tar+gzip';

  // facts/web-api: six platforms and an attestation.
  const api = await push(factsImages.index);
  const platforms: Record<string, string>[] = [
    { os: 'linux', architecture: 'amd64' },
    { os: 'linux', architecture: 'arm64', variant: 'v8' },
    { os: 'linux', architecture: 'arm', variant: 'v7' },
    { os: 'linux', architecture: 'ppc64le' },
    { os: 'linux', architecture: 's390x' },
    { os: 'linux', architecture: '386' },
  ];
  const created = '2026-11-20T09:14:07.512Z';
  const env = [
    'PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin:/opt/web-api/bin:/opt/web-api/node_modules/.bin',
    'NODE_VERSION=24.11.1',
    'NODE_ENV=production',
    'APP_HOME=/opt/web-api',
    `JAVA_TOOL_OPTIONS=${['-XX:+UseContainerSupport', '-XX:MaxRAMPercentage=75.0', '-XX:+ExitOnOutOfMemoryError', '-Dfile.encoding=UTF-8', '-Duser.timezone=UTC', '-Djava.security.egd=file:/dev/./urandom'].join(' ')}`,
    `NODE_OPTIONS=--max-old-space-size=1536 --enable-source-maps --unhandled-rejections=strict --dns-result-order=ipv4first --trace-warnings`,
    'TZ=UTC',
    'LANG=C.UTF-8',
    ...Array.from({ length: 22 }, (_, i) => `WEB_API_FEATURE_${String(i + 1).padStart(2, '0')}=${i % 3 === 0 ? 'enabled' : `https://config.example-company.com/web-api/feature-flags/${i + 1}?environment=production&region=eu-central-1&fallback=disabled`}`),
  ];
  const labels = {
    'org.opencontainers.image.title': 'web-api',
    'org.opencontainers.image.description': 'The web API of the portal: REST and GraphQL behind the edge, with the session store and the job queue.',
    'org.opencontainers.image.source': 'https://git.example-company.com/portal/web-api',
    'org.opencontainers.image.url': 'https://portal.example-company.com/developers/web-api',
    'org.opencontainers.image.documentation': 'https://docs.example-company.com/portal/web-api/2.4/',
    'org.opencontainers.image.licenses': 'Apache-2.0',
    'org.opencontainers.image.vendor': 'Example Company',
    'org.opencontainers.image.revision': '71e0b3a5c2d94f18a6b0e3c7d9f2a4b6c8e0f1a3',
    'org.opencontainers.image.version': '2.4.1',
    'org.opencontainers.image.base.name': 'docker.io/library/node:24-bookworm-slim',
    'com.example-company.team': 'portal-platform',
    'com.example-company.oncall': 'https://oncall.example-company.com/schedules/portal-platform',
  };
  const runs = [
    'apt-get update && apt-get install -y --no-install-recommends ca-certificates curl tini dumb-init libssl3 libstdc++6 && rm -rf /var/lib/apt/lists/* /var/cache/apt/archives/*.deb && update-ca-certificates --fresh',
    'groupadd --system --gid 10001 web-api && useradd --system --uid 10001 --gid web-api --home-dir /opt/web-api --shell /usr/sbin/nologin web-api',
    'npm ci --omit=dev --no-audit --no-fund --ignore-scripts && npm cache clean --force && find /opt/web-api/node_modules -name "*.md" -delete -o -name "*.ts" -not -name "*.d.ts" -delete',
    'node scripts/build.mjs --target=node24 --minify --sourcemap=external --define:process.env.NODE_ENV=\\"production\\" --outdir=/opt/web-api/dist',
  ];
  const history: { created: string; created_by: string; comment?: string; empty_layer?: boolean }[] = [];
  for (let i = 0; i < 40; i++) {
    const empty = i % 2 === 1;
    history.push({
      created,
      created_by: empty
        ? `ENV WEB_API_FEATURE_${String(i).padStart(2, '0')}=enabled`
        : `RUN /bin/sh -c ${runs[(i / 2) % runs.length]} # step ${i / 2 + 1}`,
      comment: 'buildkit.dockerfile.v0',
      ...(empty ? { empty_layer: true } : {}),
    });
  }
  const children: { mediaType: string; digest: string; size: number; platform: Record<string, string>; annotations?: Record<string, string> }[] = [];
  // The twenty layers of each platform, uploaded side by side before the manifests that name them (pooled).
  const contentsOf = platforms.map((p) => {
    const arch = [p.architecture, p.variant].filter(Boolean).join('');
    return Array.from({ length: 20 }, (_, i) => tarEntry(`opt/web-api/layer-${i}-${arch}`, Buffer.from(`${arch} ${i}\n`)));
  });
  const layersOf = contentsOf.map((contents) => contents.map((content) => gzipSync(content)));
  await pooled(layersOf.flat(), 8, async (layer) => void (await api.blob(layer)));
  for (const [n, p] of platforms.entries()) {
    const layers = (layersOf[n] ?? []).map((layer) => ({ mediaType: layerType, digest: digestOf(layer), size: layer.length }));
    const config = json({
      ...p,
      created,
      config: {
        User: 'web-api:web-api',
        ExposedPorts: { '8080/tcp': {}, '9464/tcp': {} },
        Env: env,
        Entrypoint: ['/usr/bin/tini', '--', 'node'],
        Cmd: ['/opt/web-api/dist/server.js', '--listen=0.0.0.0:8080', '--metrics=0.0.0.0:9464'],
        WorkingDir: '/opt/web-api',
        Labels: labels,
        Volumes: { '/var/lib/web-api/uploads': {} },
        StopSignal: 'SIGTERM',
        Healthcheck: { Test: ['CMD', 'node', '/opt/web-api/dist/health.js'], Interval: 30_000_000_000, Timeout: 5_000_000_000, Retries: 3 },
      },
      rootfs: rootfsOf(contentsOf[n] ?? []),
      history,
    });
    const manifest = json({
      schemaVersion: 2,
      mediaType: ociManifest,
      config: { mediaType: 'application/vnd.oci.image.config.v1+json', digest: await api.blob(config), size: config.length },
      layers,
    });
    const digest = digestOf(manifest);
    await api.manifest(digest, manifest, ociManifest);
    children.push({ mediaType: ociManifest, digest, size: manifest.length, platform: p });
  }
  // BuildKit's attestation of the first platform: an image manifest of the platform unknown/unknown whose layer is an in-toto statement.
  const statement = json({ _type: 'https://in-toto.io/Statement/v0.1', predicateType: 'https://slsa.dev/provenance/v0.2', subject: [{ name: factsImages.index, digest: { sha256: children[0]!.digest.slice(7) } }] });
  const empty = json({});
  const attestation = json({
    schemaVersion: 2,
    mediaType: ociManifest,
    config: { mediaType: 'application/vnd.oci.image.config.v1+json', digest: await api.blob(empty), size: empty.length },
    layers: [{ mediaType: 'application/vnd.in-toto+json', digest: await api.blob(statement), size: statement.length, annotations: { 'in-toto.io/predicate-type': 'https://slsa.dev/provenance/v0.2' } }],
  });
  const attDigest = digestOf(attestation);
  await api.manifest(attDigest, attestation, ociManifest);
  children.push({
    mediaType: ociManifest,
    digest: attDigest,
    size: attestation.length,
    platform: { os: 'unknown', architecture: 'unknown' },
    annotations: { 'vnd.docker.reference.digest': children[0]!.digest, 'vnd.docker.reference.type': 'attestation-manifest' },
  });
  const index = json({
    schemaVersion: 2,
    mediaType: 'application/vnd.oci.image.index.v1+json',
    manifests: children,
    annotations: {
      'org.opencontainers.image.description': 'The web API of the portal, for six platforms.',
      'org.opencontainers.image.created': created,
    },
  });
  for (const tag of factsImages.tags) await api.manifest(tag, index, 'application/vnd.oci.image.index.v1+json');

  // facts/bare: no annotation, no label, one layer.
  const bare = await push(factsImages.bare);
  const bareContent = tarEntry('bin/hello', Buffer.from('hello\n'));
  const bareLayer = gzipSync(bareContent);
  const bareConfig = json({ architecture: 'amd64', os: 'linux', config: { Cmd: ['/bin/hello'] }, rootfs: rootfsOf([bareContent]) });
  const bareManifest = json({
    schemaVersion: 2,
    mediaType: ociManifest,
    config: { mediaType: 'application/vnd.oci.image.config.v1+json', digest: await bare.blob(bareConfig), size: bareConfig.length },
    layers: [{ mediaType: layerType, digest: await bare.blob(bareLayer), size: bareLayer.length }],
  });
  await bare.manifest('1.0', bareManifest, ociManifest);

  // facts/chart: a Helm chart (R-OCI-042): its Chart.yaml as the config, a package with a README of a table and code and values of 200
  // lines, two dependencies; facts/chart-old: a deprecated chart without a README.
  const readme = [
    '# web-api',
    '',
    'The portal\'s web API for Kubernetes: a Deployment, its Service, an Ingress and the job queue\'s worker.',
    '',
    '## Installing',
    '',
    '```console',
    'helm install web-api oci://registry.example-company.com/charts/web-api --version 0.3.0 --set ingress.enabled=true',
    '```',
    '',
    '## Parameters',
    '',
    '| Key | Type | Default | Description |',
    '|---|---|---|---|',
    '| `replicaCount` | int | `2` | How many pods serve the API. |',
    '| `image.repository` | string | `registry.example-company.com/portal/web-api` | The image. |',
    '| `ingress.enabled` | bool | `false` | Whether an Ingress routes the host to the Service. |',
    '| `resources.limits.memory` | string | `1536Mi` | The memory limit of a pod. |',
    '',
  ].join('\n');
  const values = ['# Default values for web-api.', 'replicaCount: 2', 'image:', '  repository: registry.example-company.com/portal/web-api', '  tag: ""', '  pullPolicy: IfNotPresent'];
  for (let i = 1; values.length < 200; i++) {
    values.push(`# Feature ${i}: switched by the operator of the installation, documented at https://docs.example-company.com/portal/web-api/features#feature-${i}`);
    values.push(`feature${i}:`, `  enabled: ${i % 2 === 0}`, `  timeoutSeconds: ${i * 5}`);
  }
  const chartConfig = (name: string, deprecated: boolean): Buffer =>
    json({
      apiVersion: 'v2',
      name,
      version: '0.3.0',
      appVersion: '2.4.1',
      description: deprecated ? 'The web API of the portal, as a chart of the old layout.' : "The portal's web API for Kubernetes.",
      type: 'application',
      kubeVersion: deprecated ? '>=1.16.0-0 <1.20.0-0' : '>=1.29.0-0',
      keywords: ['portal', 'api', 'graphql'],
      home: 'https://portal.example-company.com/developers/web-api',
      sources: ['https://git.example-company.com/portal/web-api'],
      maintainers: [{ name: 'Portal platform team', email: 'portal-platform@example-company.com' }],
      dependencies: [
        { name: 'redis', version: '^19.6.0', repository: 'oci://registry.example-company.com/charts', condition: 'redis.enabled' },
        { name: 'postgresql', version: '~15.5.0', repository: 'oci://registry.example-company.com/charts', alias: 'db' },
        // The old chart builds on the new one, by its address on this installation: the new one's page names it under **Used by**.
        ...(deprecated ? [{ name: 'web-api', version: '^0.3.0', repository: `oci://${new URL(edge).host}/${mainProject}/images/charts` }] : []),
      ],
      annotations: { 'artifacthub.io/license': 'Apache-2.0' },
      ...(deprecated ? { deprecated: true } : {}),
    });
  for (const [name, deprecated] of [[factsImages.chart, false], [factsImages.oldChart, true]] as const) {
    const chart = await push(name);
    const dir = name.split('/').pop()!;
    const files: [string, Buffer][] = [[`${dir}/Chart.yaml`, Buffer.from(`apiVersion: v2\nname: ${dir}\nversion: 0.3.0\n`)]];
    if (!deprecated) files.push([`${dir}/README.md`, Buffer.from(readme)]);
    files.push([`${dir}/values.yaml`, Buffer.from(values.join('\n') + '\n')]);
    const content = tarGz(files);
    const config = chartConfig(dir, deprecated);
    const manifest = json({
      schemaVersion: 2,
      mediaType: ociManifest,
      config: { mediaType: 'application/vnd.cncf.helm.config.v1+json', digest: await chart.blob(config), size: config.length },
      layers: [{ mediaType: 'application/vnd.cncf.helm.chart.content.v1.tar+gzip', digest: await chart.blob(content), size: content.length }],
      annotations: { 'org.opencontainers.image.title': dir, 'org.opencontainers.image.version': '0.3.0', 'org.opencontainers.image.created': created },
    });
    await chart.manifest('0.3.0', manifest, ociManifest);
  }

  // The models (R-OCI-047): a layer is a few bytes whatever it stands for; the configs are as each client writes them.
  // One upload after the other, as every blob of the seed is pushed.
  const inTurn = async <T, R>(items: readonly T[], f: (x: T) => Promise<R>): Promise<R[]> => {
    const out: R[] = [];
    for (const x of items) out.push(await f(x));
    return out;
  };
  const gguf = (n: number): Buffer => Buffer.concat([Buffer.from('GGUF'), Buffer.alloc(4, 3), Buffer.from(`weights ${n}\n`)]);
  const docker = await push(factsModels.docker.name);
  const dockerLayers = [
    { mediaType: 'application/vnd.docker.ai.gguf.v3', body: gguf(1) },
    { mediaType: 'application/vnd.docker.ai.license', body: Buffer.from('Apache License, Version 2.0\n') },
    { mediaType: 'application/vnd.docker.ai.chat.template.jinja', body: Buffer.from('{% for m in messages %}{{ m.content }}{% endfor %}\n') },
  ];
  const dockerConfig = json({
    config: { format: 'gguf', quantization: 'IQ2_XXS/Q4_K_M', parameters: '361.82 M', architecture: 'llama', size: '256.35 MiB', context_size: 8192 },
    descriptor: { created: '2026-11-18T10:24:51Z' },
    rootfs: { type: 'rootfs', diff_ids: dockerLayers.map((l) => digestOf(l.body)) },
  });
  await docker.manifest(
    factsModels.docker.tag,
    json({
      schemaVersion: 2,
      mediaType: ociManifest,
      config: { mediaType: 'application/vnd.docker.ai.model.config.v0.1+json', digest: await docker.blob(dockerConfig), size: dockerConfig.length },
      layers: await inTurn(dockerLayers, async (l) => ({ mediaType: l.mediaType, digest: await docker.blob(l.body), size: l.body.length })),
    }),
    ociManifest,
  );

  const modelPack = await push(factsModels.modelpack.name);
  const packLayers = [
    { mediaType: 'application/vnd.cncf.model.weight.v1.raw', path: 'model-00001-of-00002.safetensors', body: Buffer.from('weights 1 of 2\n') },
    { mediaType: 'application/vnd.cncf.model.weight.v1.raw', path: 'model-00002-of-00002.safetensors', body: Buffer.from('weights 2 of 2\n') },
    { mediaType: 'application/vnd.cncf.model.weight.config.v1.raw', path: 'config.json', body: Buffer.from('{"model_type":"granite"}\n') },
    { mediaType: 'application/vnd.cncf.model.weight.config.v1.raw', path: 'tokenizer.json', body: Buffer.from('{"version":"1.0"}\n') },
    { mediaType: 'application/vnd.cncf.model.doc.v1.raw', path: 'README.md', body: Buffer.from('# Granite code 8B instruct\n') },
    { mediaType: 'application/vnd.cncf.model.doc.v1.raw', path: 'LICENSE', body: Buffer.from('Apache License, Version 2.0\n') },
  ];
  const packConfig = json({
    descriptor: {
      createdAt: '2026-11-02T08:00:00Z',
      authors: ['Granite team'],
      family: 'granite',
      name: 'granite-code-8b-instruct',
      docURL: 'https://docs.example-company.com/models/granite-code',
      sourceURL: 'https://git.example-company.com/models/granite-code',
      version: '3.1',
      vendor: 'Example Company',
      licenses: ['Apache-2.0'],
      title: 'Granite code 8B instruct',
      description: 'A code model of 8 billion parameters, tuned to follow instructions.',
    },
    modelfs: { type: 'layers', diffIds: packLayers.map((l) => digestOf(l.body)) },
    config: {
      architecture: 'transformer',
      format: 'safetensors',
      paramSize: '8b',
      precision: 'bfloat16',
      capabilities: { inputTypes: ['text'], outputTypes: ['text'], toolUsage: true, reasoning: false, languages: ['en', 'de', 'fr'] },
    },
  });
  await modelPack.manifest(
    factsModels.modelpack.tag,
    json({
      schemaVersion: 2,
      mediaType: ociManifest,
      artifactType: 'application/vnd.cncf.model.manifest.v1+json',
      config: { mediaType: 'application/vnd.cncf.model.config.v1+json', digest: await modelPack.blob(packConfig), size: packConfig.length },
      layers: await inTurn(packLayers, async (l) => ({
        mediaType: l.mediaType,
        digest: await modelPack.blob(l.body),
        size: l.body.length,
        annotations: { 'org.cncf.model.filepath': l.path },
      })),
    }),
    ociManifest,
  );

  const kit = await push(factsModels.kitops.name);
  const tarOf = (entries: readonly (readonly [string, number, string?])[]): Buffer =>
    Buffer.concat([...entries.map(([name, size, link]) => tarEntry(name, Buffer.alloc(size, '#'), link)), Buffer.alloc(1024)]);
  // The training code, with a folder and a link, and a data set in more parts than one page of a layer's files (R-OCI-041).
  const code: [string, number, string?][] = [
    ['src/', 0],
    ['src/train.py', 9_214],
    ['src/evaluate.py', 4_377],
    ['src/export_onnx.py', 1_962],
    ['src/tokenizer/vocabulary_of_product_reviews_with_brand_names_and_abbreviations.py', 6_120],
    ['src/tokenizer/normalize.py', 2_841],
    ['src/requirements.txt', 188],
    ['src/config/default.yaml', 742],
    // A direction control in a path and in a link's target (R-UI-14180): the tab shows its sign.
    ['src/config/\u202ecurrent.yaml', 0, '\u202edefault.yaml'],
  ];
  const reviews = Array.from({ length: 128 }, (_, i): [string, number] => [`data/reviews-train/part-${String(i).padStart(5, '0')}.csv`, 300 + ((i * 37) % 200)]);
  const kitLayers = [
    { mediaType: 'application/vnd.kitops.modelkit.model.v1.tar', path: 'model/sentiment.onnx', body: tarEntry('model/sentiment.onnx', Buffer.from('onnx\n')) },
    { mediaType: 'application/vnd.kitops.modelkit.dataset.v1.tar', path: 'data/reviews-train', body: tarOf(reviews) },
    { mediaType: 'application/vnd.kitops.modelkit.code.v1.tar', path: 'src', body: tarOf(code) },
    { mediaType: 'application/vnd.kitops.modelkit.docs.v1.tar', path: 'README.md', body: tarEntry('README.md', Buffer.from('# Sentiment\n')) },
  ];
  const kitDigests = await inTurn(kitLayers, (l) => kit.blob(l.body));
  const element = (i: number, extra: Record<string, unknown> = {}): Record<string, unknown> => ({ path: kitLayers[i]!.path, digest: kitDigests[i], diffId: kitDigests[i], ...extra });
  const kitConfig = json({
    manifestVersion: '1.0.0',
    package: { name: 'sentiment-kit', version: '1.2.0', description: 'A sentiment classifier of product reviews, with its training data.', license: 'MIT', authors: ['Data team'] },
    model: { name: 'sentiment', ...element(0, { framework: 'onnx', format: 'onnx', version: '1.2.0', license: 'MIT' }) },
    datasets: [{ name: 'reviews', ...element(1, { description: 'Product reviews for training' }) }],
    code: [element(2, { description: 'The training script' })],
    docs: [element(3, { description: 'Read me' })],
  });
  await kit.manifest(
    factsModels.kitops.tag,
    json({
      schemaVersion: 2,
      mediaType: ociManifest,
      artifactType: 'application/vnd.kitops.modelkit.manifest.v1+json',
      config: { mediaType: 'application/vnd.kitops.modelkit.config.v1+json', digest: await kit.blob(kitConfig), size: kitConfig.length },
      layers: kitLayers.map((l, i) => ({ mediaType: l.mediaType, digest: kitDigests[i], size: l.body.length })),
    }),
    ociManifest,
  );
}

/**
 * The image of two platforms in image-source, and the pulls through the remote image-cache that give its rows the three kinds of
 * size (W-24, R-API-080, Q-OCI-221): the single-platform tag whole, one platform of the index `2.0`, and only the index `2.1`. Every
 * GET of a tag is a client's download of it (R-API-079), so the remote lists the three tags. A run again pushes nothing and pulls
 * again, which only counts more downloads.
 */
export async function seedRemoteImages(ctx: APIRequestContext, edge: string, pat: string): Promise<void> {
  const source = `${otherProject}/${remoteSource.key}/${remoteSource.prefix}/${remoteImage.name}`;
  const push = { Authorization: `Bearer ${await registryToken(ctx, edge, pat, source)}` };
  const digestOf = (b: Buffer): string => `sha256:${createHash('sha256').update(b).digest('hex')}`;
  const putBlob = async (blob: Buffer): Promise<string> => {
    const digest = digestOf(blob);
    if ((await ctx.head(`/v2/${source}/blobs/${digest}`, { headers: push })).status() === 200) return digest;
    const start = await ctx.post(`/v2/${source}/blobs/uploads/`, { headers: push });
    await expectStatus(start, [202], `start upload ${source}`);
    const location = new URL(start.headers()['location'] ?? '', edge);
    location.searchParams.set('digest', digest);
    const put = await ctx.put(location.pathname + location.search, { data: blob, headers: { ...push, 'Content-Type': 'application/octet-stream' } });
    await expectStatus(put, [201], `upload blob ${source}`);
    return digest;
  };
  const putManifest = async (ref: string, body: Buffer, type: string): Promise<void> => {
    const res = await patient(() => ctx.put(`/v2/${source}/manifests/${ref}`, { data: body, headers: { ...push, 'Content-Type': type } }));
    await expectStatus(res, [201], `push ${source}:${ref}`);
  };
  const image = async (arch: string, release: string): Promise<{ digest: string; size: number; body: Buffer }> => {
    // A layer of some MiB, so that the sizes read as an image's do. Its bytes are pseudo-random from a seed of the platform and the
    // release, so that they hardly compress and a second run of the seed pushes the same image again.
    const content = Buffer.alloc((arch === 'amd64' ? 3 : 2) * 1024 * 1024);
    let x = 2463534242 ^ (arch.charCodeAt(1) * 65_537 + release.charCodeAt(release.length - 1));
    for (let i = 0; i < content.length; i++) {
      x ^= x << 13;
      x ^= x >>> 17;
      x ^= x << 5;
      content[i] = x & 0xff;
    }
    const unpacked = tarEntry(`opt/agent/agent-${arch}`, content);
    const layer = gzipSync(unpacked, { level: 1 });
    const config = Buffer.from(JSON.stringify({ architecture: arch, os: 'linux', config: { Labels: { release } }, rootfs: rootfsOf([unpacked]) }));
    const manifest = Buffer.from(
      JSON.stringify({
        schemaVersion: 2,
        mediaType: 'application/vnd.oci.image.manifest.v1+json',
        config: { mediaType: 'application/vnd.oci.image.config.v1+json', digest: await putBlob(config), size: config.length },
        layers: [{ mediaType: 'application/vnd.oci.image.layer.v1.tar+gzip', digest: await putBlob(layer), size: layer.length }],
      }),
    );
    const digest = digestOf(manifest);
    await putManifest(digest, manifest, 'application/vnd.oci.image.manifest.v1+json');
    return { digest, size: manifest.length, body: manifest };
  };
  const index = async (tag: string, arches: readonly string[] = ['amd64', 'arm64']): Promise<string[]> => {
    const children = [];
    for (const arch of arches) children.push(await image(arch, tag));
    const body = Buffer.from(
      JSON.stringify({
        schemaVersion: 2,
        mediaType: 'application/vnd.oci.image.index.v1+json',
        manifests: children.map((c, i) => ({
          mediaType: 'application/vnd.oci.image.manifest.v1+json',
          digest: c.digest,
          size: c.size,
          platform: { os: 'linux', architecture: arches[i] },
        })),
        annotations: { 'org.opencontainers.image.description': remoteImageDescription },
      }),
    );
    await putManifest(tag, body, 'application/vnd.oci.image.index.v1+json');
    return children.map((c) => c.digest);
  };
  const single = await image('amd64', remoteImage.single);
  await putManifest(remoteImage.single, single.body, 'application/vnd.oci.image.manifest.v1+json');
  const partial = await index(remoteImage.partial);
  await index(remoteImage.unknown);
  await index(probedCache.tag, ['amd64', 'arm64', 's390x']);

  // The pulls of a client through the remote, as the power user (a developer of the project reads it).
  const cached = `${otherProject}/${remoteCache.key}/${remoteImage.name}`;
  const pull = { Authorization: `Bearer ${await registryToken(ctx, edge, pat, cached, 'pull')}`, Accept: 'application/vnd.oci.image.index.v1+json, application/vnd.oci.image.manifest.v1+json' };
  for (const ref of [remoteImage.single, remoteImage.partial, partial[0]!, remoteImage.unknown]) {
    const res = await patient(() => ctx.get(`/v2/${cached}/manifests/${ref}`, { headers: pull }));
    await expectStatus(res, [200], `pull ${cached}:${ref} through the remote`);
  }

  // A client that only asks about a tag (W-25): the HEAD of the manifest of 3.0 through image-probed starts its background download,
  // which a worker of the instance runs; the seed waits until the remote lists the tag, which it does once the download stored the
  // content (R-API-081). A database of an earlier run lists it already.
  const probed = `${otherProject}/${probedCache.key}/${remoteImage.name}`;
  const ask = { Authorization: `Bearer ${await registryToken(ctx, edge, pat, probed, 'pull')}`, Accept: pull.Accept };
  const head = await patient(() => ctx.head(`/v2/${probed}/manifests/${probedCache.tag}`, { headers: ask }));
  await expectStatus(head, [200], `HEAD ${probed}:${probedCache.tag} through the remote`);
  const auth = { Authorization: `Bearer ${pat}` };
  const deadline = Date.now() + 120_000;
  // On a new database the package exists only once a pull through a remote has recorded it, which is a moment after the pull
  // was answered: the lookup is asked until it finds the package, within the same deadline as the tag.
  let lookup = await patient(() => ctx.get(`/api/v1/packages/lookup?format=oci&name=${encodeURIComponent(remoteImage.name)}`, { headers: auth }));
  while (lookup.status() === 404 && Date.now() < deadline) {
    await new Promise((r) => setTimeout(r, 1000));
    lookup = await patient(() => ctx.get(`/api/v1/packages/lookup?format=oci&name=${encodeURIComponent(remoteImage.name)}`, { headers: auth }));
  }
  await expectStatus(lookup, [200], `look up ${remoteImage.name}`);
  const id = ((await lookup.json()) as { id: string }).id;
  for (;;) {
    const res = await ctx.get(`/api/v1/packages/${id}/versions/${probedCache.tag}`, { headers: auth });
    if (res.status() === 200) break;
    if (Date.now() > deadline) throw new Error(`${probed}:${probedCache.tag} is not listed 120 s after its probe: ${res.status()} ${(await res.text()).slice(0, 300)}`);
    await new Promise((r) => setTimeout(r, 1000));
  }
}

/** The handshake of a registry client: the challenge of `/v2/`, then the token service with the PAT as the password. */
export async function registryToken(ctx: APIRequestContext, edge: string, pat: string, repo: string, actions = 'pull,push'): Promise<string> {
  const challenge = (await ctx.get('/v2/')).headers()['www-authenticate'] ?? '';
  const realm = /realm="([^"]+)"/.exec(challenge)?.[1];
  const service = /service="([^"]+)"/.exec(challenge)?.[1];
  if (!realm || !service) throw new Error(`/v2/ sent no Bearer challenge: ${challenge}`);
  const url = new URL(realm, edge);
  url.searchParams.set('service', service);
  url.searchParams.set('scope', `repository:${repo}:${actions}`);
  const res = await ctx.get(url.pathname + url.search, {
    headers: { Authorization: `Basic ${Buffer.from(`${kinds.power}:${pat}`).toString('base64')}` },
  });
  await expectStatus(res, [200], `registry token for ${repo}`);
  const body = (await res.json()) as { token?: string; access_token?: string };
  const token = body.token ?? body.access_token;
  if (!token) throw new Error('the token service sent no token');
  return token;
}


/** The own profile of the renders. */
export const limitProfile = 'partners';
/** The CI issuer and the CI project of the renders' usage (R-LIM-001: a CI project is charged by issuer and project ID). */
export const ciIssuer = 'gitlab-internal';
export const ciProject = { id: '4711', path: 'acme/customer-portal/web-frontend' } as const;
/**
 * The second CI issuer of the renders (R-CI-031, R-CI-032): Bitbucket Pipelines, whose tokens assert no protected branch, with a
 * system mapping that publishes from one repository's branch and therefore carries the note of R-CI-032.
 */
export const bitbucketIssuer = 'bitbucket-acme';
/** A private GitLab instance (public_issuer false), whose every valid job reads the upstream repositories (R-CI-039). */
export const privateIssuer = 'gitlab-onprem';
/** The policy the every-job mapping of the private issuer lists beside its repositories. */
export const everyJobPolicy = 'shared-build-assets-for-every-pipeline';
/** The third CI issuer of the renders: GitHub Actions on github.com, whose mappings the pipeline picker fills at GitHub (R-CI-038). */
export const githubIssuer = 'github-acme';
export const bitbucketMapping = 'portal-cli-main-branch-publishes';
/**
 * The policies and the CI mappings whose own pages the renders show (R-AUTHZ-004, R-CI-009): a policy of the main project and one of
 * the installation, a mapping of the CI issuer's system tier that grants the installation's policy and one of the main project that
 * grants the project's.
 */
export const projectPolicy = 'release-pipeline-readers-of-the-customer-portal';
export const instancePolicy = 'read-everything-for-the-yearly-audit';
/** A policy of the main project whose one repository was deleted: it stays and grants nothing (`inert`, R-AUTHZ-004), as the lists say. */
export const inertPolicy = 'nightly-exports-readers-of-the-reporting-team';
/**
 * A policy of the other project whose entries make the power user, a Developer there, its manager (R-AUTHZ-025): the delegate's view of
 * the list and the editor. Its entries name the power user's group, the plain user and the external user, so that the delegate's own
 * entry, an entry it may change and one holding an action it does not hold stand side by side; no other kind of user gains a right.
 */
export const delegatedPolicy = 'release-downloads-publishers';
export const systemMapping = 'protected-release-branches-of-every-project';
export const projectMapping = 'web-frontend-release-tags';
/** The anonymous callers of the renders: an IPv6 prefix with a rule of its own, a blocked address, a small one (R-LIM-002). */
export const anonymousV6 = '2001:db8:1:2::/64';
export const blockedAddress = '198.51.100.23';
export const quietAddress = '203.0.113.9';
/** The certificate subject of a ClamAV installation that fetches the definitions with its client certificate (R-CLAMAV-010). */
export const certificateSubject = 'CN=clamav-scan-01.example.com,O=Example GmbH';

/**
 * The UI development profile's PostgreSQL container (deploy/ui-dev/compose.yaml). UI_RENDERS_POSTGRES names another one: a
 * worktree that renders against a stack of its own beside the running profile, whose database the seed must not write
 * (docs/developer/web-ui.md#local-ui-development).
 */
const postgresContainer = process.env['UI_RENDERS_POSTGRES'] ?? 'quader-ui-dev-postgres';

/**
 * Runs SQL in the UI development profile's database through its container (deploy/ui-dev/compose.yaml), as the profile's
 * database owner. It is the renders' seam for what no request makes in the seed's time: 24 hours and 30 days of usage, the CI
 * issuer of a CI project, a block. Quader has no path that writes any of it.
 */
export function psql(sql: string): void {
  const password = readFileSync(join(stateDir, 'secrets', 'db-pass'), 'utf8').trim();
  execFileSync(
    'docker',
    ['exec', '-i', '-e', `PGPASSWORD=${password}`, postgresContainer, 'psql', '-q', '-v', 'ON_ERROR_STOP=1', 'host=localhost dbname=quader user=quader sslmode=require'],
    { input: sql, stdio: ['pipe', 'inherit', 'inherit'] },
  );
}

/** A text as an SQL literal. */
export const lit = (s: string): string => `'${s.replace(/'/g, "''")}'`;

/** The ID of a technical token by its account's stored name and its name, as SQL (R-AUTH-045). */
const tokenRef = (account: string, name: string): string =>
  `(SELECT t.id::text FROM technical_token t JOIN principal p ON p.id = t.service_account_id WHERE p.name = ${lit(account)} AND t.name = ${lit(name)})`;
const userRef = (name: string): string => `(SELECT id::text FROM principal WHERE kind = 'user' AND name = ${lit(name)})`;
export const repoId = (project: string, key: string): string =>
  `(SELECT r.id FROM repositories r JOIN project p ON p.id = r.project_id WHERE p.key = ${lit(project)} AND r.key = ${lit(key)})`;
const projectPlace = (project: string): string => `(SELECT 'project:' || id::text FROM project WHERE key = ${lit(project)})`;
const repoPlace = (project: string, key: string): string => `('repository:' || ${repoId(project, key)}::text)`;

/** A group ID that names no group: the group a CI mapping listed and that was deleted since the exchange (R-CI-020, R-AUTHZ-002). */
const deletedGroupId = '0192f0c4-7a7e-7b51-9b1e-2f0d6c9e1d00';
/** The ID of the renders' CI token and of its issuance record: a UUIDv7 of October 2024, older than every token the seed creates. */
const ciTokenId = '0192f0c4-7a7e-7b51-9b1e-2f0d6c9e1d01';

/** The CI issuers of the renders: disabled, so that no render fetches a key set. */
function ciIssuerSql(): string {
  return `
INSERT INTO ci_issuers (id, name, kind, issuer, allowed_audiences, required_claims, pin_claims, single_use_subject_tokens, enabled,
                        available_to_projects, description)
SELECT gen_random_uuid(), ${lit(ciIssuer)}, 'gitlab', 'https://gitlab.renders.invalid', '{quader}', '{project_id}', '{project_id}', false, false, true,
       'The renders'' CI issuer: disabled, its key set is never fetched.'
 WHERE NOT EXISTS (SELECT 1 FROM ci_issuers WHERE name = ${lit(ciIssuer)});
INSERT INTO ci_issuers (id, name, kind, issuer, allowed_audiences, required_claims, pin_claims, single_use_subject_tokens, enabled, public_issuer,
                        tolerated_audiences, description)
SELECT gen_random_uuid(), ${lit(bitbucketIssuer)}, 'bitbucket',
       'https://api.bitbucket.org/2.0/workspaces/acme/pipelines-config/identity/oidc', '{quader}',
       '{iss,aud,exp,iat,sub,workspaceUuid,repositoryUuid}', '{repositoryUuid,workspaceUuid}', true, false, true,
       '{ari:cloud:bitbucket::workspace/*}', 'The pipelines of the Acme workspace: disabled, its key set is never fetched.'
 WHERE NOT EXISTS (SELECT 1 FROM ci_issuers WHERE name = ${lit(bitbucketIssuer)});
INSERT INTO ci_issuers (id, name, kind, issuer, allowed_audiences, required_claims, pin_claims, single_use_subject_tokens, enabled, public_issuer,
                        description)
SELECT gen_random_uuid(), ${lit(privateIssuer)}, 'gitlab', 'https://gitlab.onprem.renders.invalid', '{quader}', '{project_id}',
       '{project_id,namespace_id}', false, false, false,
       'The company''s own GitLab, where only the platform team creates groups: disabled, its key set is never fetched.'
 WHERE NOT EXISTS (SELECT 1 FROM ci_issuers WHERE name = ${lit(privateIssuer)});
INSERT INTO ci_issuers (id, name, kind, issuer, allowed_audiences, required_claims, pin_claims, single_use_subject_tokens, enabled, public_issuer,
                        description)
SELECT gen_random_uuid(), ${lit(githubIssuer)}, 'github', 'https://token.actions.githubusercontent.com', '{quader}',
       '{iss,sub,aud,exp,iat,jti,repository,repository_id,repository_owner,repository_owner_id,ref,ref_type,event_name,run_id}',
       '{repository_id,repository_owner_id,enterprise_id}', true, false, true,
       'The GitHub Actions workflows of Acme: disabled, its key set is never fetched.'
 WHERE NOT EXISTS (SELECT 1 FROM ci_issuers WHERE name = ${lit(githubIssuer)});
`;
}

/**
 * The one CI token of the renders' CI project (R-CI-017, R-CI-020), so that the project is named by its path (R-LIM-034), the issued
 * tokens show an active one and the walk `adminLists` offers its bulk revoke against a token that matches. The token row's ID is the
 * record's and older than every other token's, so it is the last of the token lists. Both are valid for the longest lifetime of a CI
 * token from this seed on (`auth.tokens.cit.max_ttl`, 6 h), and every run of the seed moves both on and takes back a revoke: a run of
 * the renders is shorter. The owner and the one contribution are the system mapping, whose bundle lists two groups by ID, `web-team`
 * and one deleted since, which the issuance's detail names. The issuer is disabled, which would have revoked the token on a real
 * installation: the pictures do not show the two together. A record of the project from an earlier seed is removed.
 */
function ciIssuanceSql(): string {
  const bundle = `jsonb_build_object('version', 7, 'issuer', m.issuer, 'issuerId', m.issuer_id::text, 'publicIssuer', m.public_issuer, 'repositoryId', ${lit(ciProject.id)},
         'repositoryPath', ${lit(ciProject.path)}, 'mappings', jsonb_build_array('ci:' || m.issuer || '/' || m.name),
         'mappingIds', jsonb_build_array(m.id::text),
         'contributions', jsonb_build_array(jsonb_build_object('ref', 'ci:' || m.issuer || '/' || m.name, 'id', m.id::text,
           'tier', 'system', 'grantVersion', m.grant_version, 'caps', jsonb_build_array('read'),
           'groups', jsonb_build_array((SELECT id::text FROM principal WHERE kind = 'group' AND name = ${lit(group)}), ${lit(deletedGroupId)}))))`;
  const mapping = `SELECT m.id, m.name, m.principal_id, m.grant_version, i.id AS issuer_id, i.name AS issuer, i.public_issuer
  FROM ci_mappings m JOIN ci_issuers i ON i.id = m.issuer_id
 WHERE i.name = ${lit(ciIssuer)} AND m.tier = 'system' AND m.name = ${lit(systemMapping)}`;
  return `
BEGIN;
DELETE FROM ci_token_issuances s USING ci_issuers i
 WHERE i.id = s.issuer_id AND i.name = ${lit(ciIssuer)} AND s.repository_id = ${lit(ciProject.id)} AND s.token_id <> ${lit(ciTokenId)};
WITH m AS (${mapping})
INSERT INTO api_token (id, type, secret_sha256, hint, principal_id, description, scope, created_via, created_at, expires_at, ci_context)
SELECT ${lit(ciTokenId)}, 'cit', sha256(convert_to('the renders'' CI token', 'UTF8')), 'qdr_cit_7Kp2', m.principal_id,
       'CI exchange ' || m.issuer || ' job 1', '{"inherit": true}', 'ci-exchange', now(), now() + interval '6 hours', ${bundle}
  FROM m
ON CONFLICT (id) DO UPDATE SET principal_id = EXCLUDED.principal_id, created_at = EXCLUDED.created_at, expires_at = EXCLUDED.expires_at,
       ci_context = EXCLUDED.ci_context, revoked_at = NULL, revoked_by = NULL, revocation_reason = NULL;
WITH m AS (${mapping})
INSERT INTO ci_token_issuances (token_id, issuer_id, mapping_ids, mapping_names, repository_id, repository_path, job_id, claims,
                                grants, granted_scope, issued_at, expires_at)
SELECT ${lit(ciTokenId)}, m.issuer_id, ARRAY[m.id], ARRAY[m.name], ${lit(ciProject.id)}, ${lit(ciProject.path)}, '1', '{}',
       ${bundle}, 'read', t.created_at, t.expires_at
  FROM m, api_token t
 WHERE t.id = ${lit(ciTokenId)}
ON CONFLICT (token_id) DO UPDATE SET mapping_ids = EXCLUDED.mapping_ids, mapping_names = EXCLUDED.mapping_names, grants = EXCLUDED.grants,
       issued_at = EXCLUDED.issued_at, expires_at = EXCLUDED.expires_at;
COMMIT;
`;
}


/**
 * One caller's usage at one place (R-LIM-027): its requests, bytes from the cache and from the upstream, upstream requests and
 * refused requests in the last 24 hours and, of those, in the last hour, and the profile whose limits the rows record.
 */
interface UsageSeed {
  readonly kind: 'user' | 'technical_token' | 'ci' | 'certificate' | 'anonymous' | 'system';
  /** The subject's reference, as SQL. */
  readonly ref: string;
  /**
   * The credential column (R-LIM-027): a user's session or personal token, a certificate subject's certificate serial, empty for the
   * other kinds; as SQL.
   */
  readonly credential: string;
  readonly place: string;
  readonly repo: string;
  readonly day: readonly [number, number, number, number, number];
  readonly hour: readonly [number, number, number, number, number];
  /** The profile whose figures the rows record as the budget key's limits; null for an unlimited caller. */
  readonly profile: string | null;
  /** A figure the rows record lower than the profile's: an override. */
  readonly requestsPerHour?: number;
}

const GB = 1_000_000_000;
const MB = 1_000_000;

/**
 * The usage of the renders: every kind of caller, apart by orders of magnitude, with a day's history in five-minute points and a
 * month in hours; the tightest figure of the project's heavy mirror token at 82 % (close to the limit), the IPv6 prefix above its
 * hour (would have been limited), the administrator unlimited.
 */
function usageSeeds(): readonly UsageSeed[] {
  const instanceToken = tokenRef(serviceAccount, 'release');
  const projectToken = tokenRef(`${mainProject}/${projectServiceAccount}`, longTechnicalToken);
  const repoToken = tokenRef(`${mainProject}/npm-internal/${repositoryServiceAccount}`, 'release');
  const ci = `((SELECT id::text FROM ci_issuers WHERE name = ${lit(ciIssuer)}) || ':${ciProject.id}')`;
  // The plain user's personal token "laptop" (setup.ts), so that its usage splits into the session and the token (R-UI-184).
  const laptop = `COALESCE((SELECT t.id::text FROM api_token t WHERE t.principal_id::text = ${userRef(kinds.plain)} AND t.description = 'laptop' ORDER BY t.created_at LIMIT 1), 'session')`;
  return [
    { kind: 'technical_token', ref: projectToken, credential: `''`, place: projectPlace(mainProject), repo: repoId(mainProject, 'npmjs'),
      day: [2_400_000, 4_100 * GB, 210 * GB, 18_000, 40], hour: [164_000, 190 * GB, 9 * GB, 900, 2], profile: 'technical' },
    { kind: 'ci', ref: ci, credential: `''`, place: `'instance'`, repo: repoId(mainProject, 'npm-internal'),
      day: [380_000, 1_400 * GB, 0, 0, 120], hour: [21_000, 60 * GB, 0, 0, 4], profile: 'technical' },
    { kind: 'technical_token', ref: instanceToken, credential: `''`, place: `'instance'`, repo: repoId(otherProject, 'base-images'),
      day: [120_400, 640 * GB, 12 * GB, 800, 0], hour: [5_200, 31 * GB, 0, 0, 0], profile: 'technical' },
    { kind: 'user', ref: userRef(kinds.power), credential: `'session'`, place: `'instance'`, repo: repoId(otherProject, 'base-images'),
      day: [48_210, 1_203 * MB, 50 * MB, 120, 3], hour: [2_300, 70 * MB, 0, 0, 0], profile: 'standard' },
    { kind: 'technical_token', ref: repoToken, credential: `''`, place: `'instance'`, repo: repoId(mainProject, 'npm-internal'),
      day: [3_400, 12 * GB, 0, 0, 0], hour: [150, 500 * MB, 0, 0, 0], profile: 'technical' },
    { kind: 'user', ref: userRef(kinds.plain), credential: `'session'`, place: `'instance'`, repo: repoId(mainProject, 'assets'),
      day: [1_204, 3_200 * MB, 0, 0, 0], hour: [40, 90 * MB, 0, 0, 0], profile: 'standard' },
    { kind: 'user', ref: userRef(kinds.plain), credential: laptop, place: `'instance'`, repo: repoId(mainProject, 'npm-internal'),
      day: [2_900, 1_100 * MB, 0, 0, 0], hour: [95, 30 * MB, 0, 0, 0], profile: 'standard' },
    { kind: 'user', ref: userRef(kinds.admin), credential: `'session'`, place: `'instance'`, repo: repoId(mainProject, 'assets'),
      day: [310, 45 * MB, 0, 0, 0], hour: [12, 2 * MB, 0, 0, 0], profile: null },
    { kind: 'anonymous', ref: lit(anonymousV6), credential: `''`, place: `'instance'`, repo: repoId(otherProject, 'docker-hub-remote'),
      day: [24_000, 9_800 * MB, 1_900 * MB, 140, 12], hour: [5_600, 2_100 * MB, 0, 0, 0], profile: 'restricted' },
    { kind: 'anonymous', ref: lit(blockedAddress), credential: `''`, place: `'instance'`,
      repo: repoId(otherProject, 'docker-hub-remote'), day: [61, 0, 0, 0, 61], hour: [61, 0, 0, 0, 61], profile: 'anonymous' },
    { kind: 'anonymous', ref: lit(quietAddress), credential: `''`, place: repoPlace(mainProject, 'npmjs'), repo: repoId(mainProject, 'npmjs'),
      day: [1_400, 30 * MB, 2 * MB, 3, 0], hour: [12, 0, 0, 0, 0], profile: 'anonymous' },
    // A ClamAV installation by its certificate's subject, its certificate renewed this month: two serials (Q-CLAMAV-12).
    { kind: 'certificate', ref: lit(certificateSubject), credential: `'5c2f9e0b71a4d3e8'`, place: `'instance'`, repo: repoId('upstream', 'clamav'),
      day: [96, 2_300 * MB, 0, 0, 0], hour: [4, 120 * MB, 0, 0, 0], profile: 'technical' },
    { kind: 'certificate', ref: lit(certificateSubject), credential: `'0a7d33c19f6e2b45'`, place: `'instance'`, repo: repoId('upstream', 'clamav'),
      day: [12, 110 * MB, 0, 0, 0], hour: [0, 0, 0, 0, 0], profile: 'technical' },
    { kind: 'system', ref: `'system'`, credential: `''`, place: `'instance'`, repo: repoId(otherProject, 'docker-hub-remote'),
      day: [0, 0, 40 * GB, 2_000, 0], hour: [0, 0, 1_600 * MB, 80, 0], profile: null },
  ];
}

/** The rows of one caller: 288 five-minute points of the last 24 hours and 720 hourly ones of the last 30 days. */
function usageSql(s: UsageSeed): string {
  const limit = (column: string): string => (s.profile ? `(SELECT ${column} FROM limit_profile WHERE key = ${lit(s.profile)})` : 'NULL');
  const limits = [
    s.requestsPerHour !== undefined ? String(s.requestsPerHour) : limit('requests_per_hour'),
    limit('cached_bytes_per_hour'),
    limit('uncached_bytes_per_hour'),
    limit('upstream_requests_per_hour'),
    limit('bytes_per_day'),
  ].join(', ');
  // A day's shape: quiet at night, busy from the morning to the evening, never the same twice.
  const shape = (at: string, i: string): string =>
    `(0.3 + 1.4 * greatest(0, sin(pi() * (extract(hour FROM ${at}) + extract(minute FROM ${at}) / 60 - 6) / 14)))` +
    ` * (0.6 + 0.8 * mod((abs(sin(${i} * 12.9898 + 78.233)) * 43758.5453)::numeric, 1))`;
  const share = (n: number, h: number, i: string, at: string): string =>
    `CASE WHEN ${i} < 12 THEN ${Math.round(h / 12)} ELSE round(${n - h} / 276.0 * ${shape(at, i)})::bigint END`;
  const [rq, cb, ub, up, rf] = s.day;
  const [hrq, hcb, hub, hup, hrf] = s.hour;
  const at5 = `(n.t - make_interval(mins => 5 * i))`;
  const at1 = `(date_trunc('hour', now()) - make_interval(hours => i))`;
  const hourly = (n: number): string => `round(${n} / 24.0 * ${shape(at1, 'i')} * (0.7 + 0.3 * cos(i / 24.0)))::bigint`;
  return `
INSERT INTO usage_bucket (granularity, bucket_start, subject_kind, subject_ref, credential_ref, place, repository_id, requests, refused,
                          cached_bytes, uncached_bytes, upstream_requests, limit_requests_hour, limit_cached_hour, limit_uncached_hour,
                          limit_upstream_hour, limit_bytes_day)
SELECT '5m', ${at5}, ${lit(s.kind)}, ${s.ref}, ${s.credential}, ${s.place}, ${s.repo},
       ${share(rq, hrq, 'i', at5)}, ${share(rf, hrf, 'i', at5)}, ${share(cb, hcb, 'i', at5)}, ${share(ub, hub, 'i', at5)},
       ${share(up, hup, 'i', at5)}, ${limits}
  FROM (SELECT to_timestamp(floor(extract(epoch FROM now()) / 300) * 300) AS t) n, generate_series(0, 287) i
 WHERE ${s.ref} IS NOT NULL
ON CONFLICT DO NOTHING;
INSERT INTO usage_bucket (granularity, bucket_start, subject_kind, subject_ref, credential_ref, place, repository_id, requests, refused,
                          cached_bytes, uncached_bytes, upstream_requests, limit_requests_hour, limit_cached_hour, limit_uncached_hour,
                          limit_upstream_hour, limit_bytes_day)
SELECT '1h', ${at1}, ${lit(s.kind)}, ${s.ref}, ${s.credential}, ${s.place}, ${s.repo},
       ${hourly(rq)}, ${hourly(rf)}, ${hourly(cb)}, ${hourly(ub)}, ${hourly(up)}, ${limits}
  FROM generate_series(1, 720) i
 WHERE ${s.ref} IS NOT NULL
ON CONFLICT DO NOTHING;
`;
}

/** The limits the callers met (R-LIM-027): would-limit events in Audit for the IPv6 prefix and the heavy mirror, the block's refusals. */
function eventsSql(): string {
  const events = (kind: string, ref: string, place: string, repo: string, figure: string, perBucket: number, from: number, to: number): string => `
INSERT INTO usage_limit_event (granularity, bucket_start, subject_kind, subject_ref, place, repository_id, figure, mode, count)
SELECT '5m', n.t - make_interval(mins => 5 * i), ${lit(kind)}, ${ref}, ${place}, ${repo}, ${lit(figure)}, 'audit', ${perBucket}
  FROM (SELECT to_timestamp(floor(extract(epoch FROM now()) / 300) * 300) AS t) n, generate_series(${from}, ${to}) i
 WHERE ${ref} IS NOT NULL
ON CONFLICT DO NOTHING;`;
  const projectToken = tokenRef(`${mainProject}/${projectServiceAccount}`, longTechnicalToken);
  return [
    events('anonymous', lit(anonymousV6), `'instance'`, repoId(otherProject, 'docker-hub-remote'), 'requestsPerHour', 50, 0, 11),
    events('technical_token', projectToken, projectPlace(mainProject), repoId(mainProject, 'npmjs'), 'cachedBytesPerSecond', 3, 20, 59),
    events('anonymous', lit(blockedAddress), `'instance'`, repoId(otherProject, 'docker-hub-remote'), 'refusedPerHour', 1, 0, 0),
  ].join('\n');
}

/** An active block of the blocked address, which probed the public remote, and a block of yesterday that ended (R-LIM-025). */
function blocksSql(): string {
  const place = `'instance'`;
  return `
INSERT INTO limit_block (id, subject_kind, subject_ref, place, started_at, until, refused_count, refused_limit)
SELECT gen_random_uuid(), 'anonymous', ${lit(blockedAddress)}, ${place}, now() - interval '3 minutes', now() + interval '12 minutes', 61, 60
 WHERE NOT EXISTS (SELECT 1 FROM limit_block WHERE subject_ref = ${lit(blockedAddress)} AND lifted_at IS NULL AND until > now());
INSERT INTO limit_block (id, subject_kind, subject_ref, place, started_at, until, refused_count, refused_limit)
SELECT gen_random_uuid(), 'anonymous', ${lit(quietAddress)}, 'instance', now() - interval '20 hours', now() - interval '19 hours 45 minutes', 64, 60
 WHERE NOT EXISTS (SELECT 1 FROM limit_block WHERE subject_ref = ${lit(quietAddress)} AND started_at > now() - interval '1 day');
`;
}

/**
 * The usage of the renders (R-UI-181, R-UI-183 to R-UI-185): written into the usage store through the profile's database (`psql`),
 * because requests cannot make a day's history, a CI project and a block in the seed's time. The callers no request of the renders
 * charges (the technical tokens, the CI project, the documentation addresses) are written anew on every run, so their figures stay
 * the ones below; the users and the system, whom the renders' own requests charge too, get the buckets they miss and keep the rest.
 */
export function seedUsage(): void {
  const seeds = usageSeeds();
  const own = seeds.filter((u) => u.kind !== 'user' && u.kind !== 'system');
  const forget = own.map(
    (u) => `DELETE FROM usage_bucket WHERE subject_kind = ${lit(u.kind)} AND subject_ref = ${u.ref};
DELETE FROM usage_limit_event WHERE subject_kind = ${lit(u.kind)} AND subject_ref = ${u.ref};`,
  );
  // The tokens that downloaded were used a moment ago: their rows say so beside their last 24 hours (R-UI-181).
  const used = seeds
    .filter((u) => u.kind === 'technical_token')
    .map((u) => `UPDATE api_token SET last_used_at = now() - interval '3 minutes' WHERE technical_token_id::text = ${u.ref} AND revoked_at IS NULL;`);
  psql(['BEGIN;', ...forget, ...seeds.map(usageSql), eventsSql(), blocksSql(), ...used, 'COMMIT;'].join('\n'));
}

/**
 * The policies and the CI mappings of the renders (`projectPolicy` to `projectMapping`), created through the API after the CI issuer
 * (`seedLimits`); a second run finds them (409) and leaves them. Each has a long name and a description, conditions of more than one
 * leaf and several principals, so that their editors have something to lay out.
 */
export async function seedPoliciesAndMappings(admin: Api): Promise<void> {
  await expectStatus(
    await admin.post(`/api/v1/projects/${mainProject}/policies`, {
      name: projectPolicy,
      description: 'Lets the release pipeline and the web team read the internal packages and the released files of the customer portal.',
      resources: { repositories: ['npm-internal', 'assets', 'npm-*'] },
      entries: [
        { principal: `group:${group}`, actions: ['read'] },
        { principal: `user:${kinds.plain}`, actions: ['read'] },
        { principal: `sa:${mainProject}/${projectServiceAccount}`, actions: ['write'] },
      ],
    }),
    [201, 409],
    `policy ${projectPolicy}`,
  );
  await expectStatus(
    await admin.post(`/api/v1/projects/${mainProject}/policies`, {
      name: inertPolicy,
      description: 'Lets the reporting team read the nightly exports.',
      resources: { repositories: ['assets'] },
      entries: [{ principal: `group:${group}`, actions: ['read'] }],
    }),
    [201, 409],
    `policy ${inertPolicy}`,
  );
  // What the deletion of its repository leaves of the policy: its key selector goes with the repository (00011_authz.sql). Deleting one
  // for it would add to the trash can and the audit log, which screens of their own show.
  psql(`DELETE FROM authz_policy_selector WHERE policy_id = (SELECT id FROM authz_policy WHERE name = ${lit(`${mainProject}/${inertPolicy}`)});`);
  await expectStatus(
    await admin.post('/api/v1/permission-policies', {
      name: instancePolicy,
      description: 'Read access to every repository of every project for the external auditors, for the four weeks of the yearly audit.',
      resources: { repositories: ['@any'] },
      entries: [
        { principal: `user:${kinds.auditor}`, actions: ['read'] },
        { principal: `sa:${serviceAccount}`, actions: ['read'] },
      ],
    }),
    [201, 409],
    `policy ${instancePolicy}`,
  );
  await expectStatus(
    await admin.post(`/api/v1/projects/${otherProject}/policies`, {
      name: delegatedPolicy,
      description: 'Lets the platform team publish the release downloads; its lead adds and removes people.',
      resources: { repositories: ['downloads'] },
      entries: [
        { principal: `group:${group}`, actions: ['read'] },
        { principal: `user:${kinds.power}`, actions: ['deploy', 'manage', 'read'] },
        { principal: `user:${kinds.plain}`, actions: ['read'] },
        { principal: `user:${externalUser}`, actions: ['delete', 'read'] },
      ],
    }),
    [201, 409],
    `policy ${delegatedPolicy}`,
  );
  // The issuer is public: a condition pins one of its project IDs at the top of its `all` (R-CI-010).
  const match = {
    all: [
      { claim: 'project_id', in: [ciProject.id, '4712', '4713'] },
      { claim: 'ref_protected', equals: true },
      { claim: 'ref_type', in: ['branch', 'tag'] },
      { claim: 'namespace_path', glob: 'acme/customer-portal/*' },
    ],
  };
  await expectStatus(
    await admin.post(`/api/v1/ci/issuers/${ciIssuer}/mappings`, {
      name: systemMapping,
      description: 'Every protected branch and tag of the customer portal reads every repository for its builds.',
      priority: 10,
      match,
      grants: { policies: [instancePolicy], groups: [group] },
    }),
    [201, 409],
    `CI mapping ${systemMapping}`,
  );
  await expectStatus(
    await admin.post(`/api/v1/projects/${mainProject}/ci/mappings`, {
      issuer: ciIssuer,
      name: projectMapping,
      description: 'The tag pipelines of the web frontend publish its packages.',
      priority: 20,
      match: { all: [{ claim: 'project_id', equals: ciProject.id }, { claim: 'ref_type', equals: 'tag' }, { claim: 'ref_protected', equals: true }] },
      grants: { policies: [projectPolicy] },
    }),
    [201, 409],
    `CI mapping ${mainProject}/${projectMapping}`,
  );
  // A Bitbucket pipeline publishes from one repository's main branch (R-CI-032): Bitbucket asserts no protected branch, so the
  // mapping pins the repository and the branch with equals, and the editor and the list show the note.
  await expectStatus(
    await admin.post(`/api/v1/ci/issuers/${bitbucketIssuer}/mappings`, {
      name: bitbucketMapping,
      description: 'The main branch of the portal CLI publishes its npm package.',
      priority: 10,
      match: {
        all: [
          { claim: 'repositoryUuid', equals: '{0e9c8b7a-6d5f-4e3d-a2c1-b0a9f8e7d6c5}' },
          { claim: 'branchName', equals: 'main' },
        ],
      },
      grants: { inline: [{ repositories: [`${mainProject}/npm-internal`], packages: { include: ['@acme/portal-cli'] }, actions: ['read', 'deploy'] }] },
    }),
    [201, 409],
    `CI mapping ${bitbucketMapping}`,
  );
  // Every valid job of the private GitLab reads the upstream repositories and what one policy grants (R-CI-039): named once, read
  // only. A second run finds the mapping and leaves it (428: replacing it would need its ETag).
  await expectStatus(
    await admin.post('/api/v1/permission-policies', {
      name: everyJobPolicy,
      description: 'The shared build assets of the customer portal, which every pipeline of the company GitLab reads.',
      resources: { repositories: [`${mainProject}/assets`] },
      entries: [{ principal: `group:${group}`, actions: ['read'] }],
    }),
    [201, 409],
    `policy ${everyJobPolicy}`,
  );
  await expectStatus(
    await admin.put(`/api/v1/ci/issuers/${privateIssuer}/every-job`, {
      name: 'every-job',
      description: 'Every pipeline of the company GitLab builds against the upstream mirrors.',
      priority: 1,
      match: { everyJob: true },
      grants: {
        policies: [everyJobPolicy],
        inline: [{ repositories: ['upstream/*', `${mainProject}/npm-*`], packages: { include: ['**'] }, actions: ['read'] }],
      },
    }),
    [201, 428],
    `every-job mapping of ${privateIssuer}`,
  );
  // The CI token is the system mapping's (R-CI-017): after it.
  psql(ciIssuanceSql());
}

/**
 * The CI issuer the CI view adds (R-CI-036, R-UI-279): GitLab.com, public and disabled like the others; with the GitHub issuer the
 * picker's renders seed (`githubIssuer`), the view shows ten pipelines over three kinds of CI system.
 */
export const gitlabComIssuer = 'gitlab-com';

function ciViewIssuerSql(): string {
  return `
INSERT INTO ci_issuers (id, name, kind, issuer, allowed_audiences, required_claims, pin_claims, single_use_subject_tokens, enabled, public_issuer,
                        description)
SELECT gen_random_uuid(), ${lit(gitlabComIssuer)}, 'gitlab', 'https://gitlab.com', '{quader}', '{project_id}', '{project_id,namespace_id}', false, false,
       true, 'The pipelines of the Acme group on GitLab.com: disabled, its key set is never fetched.'
 WHERE NOT EXISTS (SELECT 1 FROM ci_issuers WHERE name = ${lit(gitlabComIssuer)});
`;
}

/** The newest exchange of each pinned repository of the CI view: it names the pipeline and gives its last exchange (R-CI-036). */
function ciViewIssuanceSql(): string {
  const rows: readonly (readonly [string, string, string, string, number])[] = [
    ['0192f0c4-7a7e-7b51-9b1e-2f0d6c9e1d11', gitlabComIssuer, '5120', 'acme/docs-site', 2],
    ['0192f0c4-7a7e-7b51-9b1e-2f0d6c9e1d12', gitlabComIssuer, '5301', 'acme/billing/invoice-api', 26],
    ['0192f0c4-7a7e-7b51-9b1e-2f0d6c9e1d13', githubIssuer, '901234', 'acme/portal-cli', 5],
    ['0192f0c4-7a7e-7b51-9b1e-2f0d6c9e1d14', githubIssuer, '901777', 'acme/web-components', 50],
    ['0192f0c4-7a7e-7b51-9b1e-2f0d6c9e1d15', bitbucketIssuer, '{0e9c8b7a-6d5f-4e3d-a2c1-b0a9f8e7d6c5}', 'acme/portal-cli', 3],
  ];
  return rows
    .map(
      ([id, issuer, repo, path, hours]) => `
INSERT INTO ci_token_issuances (token_id, issuer_id, mapping_ids, mapping_names, repository_id, repository_path, job_id, claims, grants,
                                granted_scope, issued_at, expires_at)
SELECT ${lit(id)}, i.id, '{}', '{}', ${lit(repo)}, ${lit(path)}, '1', '{}', '{}', 'read', now() - interval '${hours} hours',
       now() - interval '${hours} hours' + interval '15 minutes'
  FROM ci_issuers i WHERE i.name = ${lit(issuer)}
ON CONFLICT (token_id) DO UPDATE SET issued_at = EXCLUDED.issued_at, expires_at = EXCLUDED.expires_at;`,
    )
    .join('\n');
}

/**
 * The mappings of the CI view (R-CI-036, R-UI-279), beside the three of `seedPoliciesAndMappings`: ten pipelines over GitLab, GitHub and
 * Bitbucket, among them a tenant-wide row of each of GitLab and GitHub, writes and reads, a narrowed grant, the note of R-CI-032 on
 * Bitbucket, and the internal repositories npm-internal and assets, which every token of a private issuer reads (the seed has one,
 * `privateIssuer`). A second run finds them (409).
 */
export async function seedCiView(admin: Api): Promise<void> {
  psql(ciViewIssuerSql());
  const npm = `${mainProject}/npm-internal`;
  const assets = `${mainProject}/assets`;
  const create = async (issuer: string, body: object, what: string): Promise<void> =>
    expectStatus(await admin.post(`/api/v1/ci/issuers/${issuer}/mappings`, body), [201, 409], `CI mapping ${what}`);
  await create(gitlabComIssuer, {
    name: 'docs-site-main-publishes',
    description: 'The main branch of the documentation site publishes its archive.',
    priority: 10,
    match: { all: [{ claim: 'project_id', equals: '5120' }, { claim: 'ref', equals: 'main' }, { claim: 'ref_protected', equals: true }] },
    grants: { inline: [{ repositories: [assets], paths: { include: ['docs-site/**'] }, actions: ['read', 'deploy'] }] },
  }, 'docs-site-main-publishes');
  await create(gitlabComIssuer, {
    name: 'invoice-api-release-tags',
    description: 'Protected tags of the invoice API publish its client.',
    priority: 20,
    match: { all: [{ claim: 'project_id', equals: '5301' }, { claim: 'ref_type', equals: 'tag' }, { claim: 'ref_protected', equals: true }] },
    grants: { inline: [{ repositories: [npm], packages: { include: ['@acme-billing/*'] }, actions: ['read', 'deploy', 'overwrite'] }] },
  }, 'invoice-api-release-tags');
  await create(gitlabComIssuer, {
    name: 'acme-group-reads-internal-packages',
    description: 'Every project of the Acme group reads the internal packages.',
    priority: 30,
    match: { all: [{ claim: 'namespace_id', equals: '88' }] },
    grants: { inline: [{ repositories: [npm], packages: { include: ['*'] }, actions: ['read'] }] },
  }, 'acme-group-reads-internal-packages');
  await create(githubIssuer, {
    name: 'portal-cli-release',
    description: 'The release environment of the portal CLI publishes it.',
    priority: 10,
    match: {
      all: [
        { claim: 'repository_id', equals: '901234' },
        { claim: 'ref', equals: 'refs/heads/main' },
        { claim: 'environment', equals: 'release' },
        { claim: 'ref_protected', equals: true },
      ],
    },
    grants: { inline: [{ repositories: [npm], packages: { include: ['@acme/portal-cli'] }, actions: ['read', 'deploy'] }] },
  }, 'portal-cli-release');
  await create(githubIssuer, {
    name: 'web-components-pull-requests',
    description: 'Every workflow of the web components reads the packages it builds on.',
    priority: 20,
    match: { all: [{ claim: 'repository_id', equals: '901777' }] },
    grants: { inline: [{ repositories: [npm, assets], packages: { include: ['*'] }, actions: ['read'] }] },
  }, 'web-components-pull-requests');
  await create(githubIssuer, {
    name: 'acme-organization-audit-reads',
    description: 'Every repository of the Acme organization reads everything for the yearly audit.',
    priority: 30,
    match: { all: [{ claim: 'repository_owner_id', equals: '4400112' }] },
    grants: { policies: [instancePolicy] },
  }, 'acme-organization-audit-reads');
  await create(bitbucketIssuer, {
    name: 'portal-docs-develop-reads',
    description: 'The develop branch of the portal docs reads the design archives.',
    priority: 20,
    match: {
      all: [
        { claim: 'repositoryUuid', equals: '{5b1e9f0a-2c3d-4e5f-8a9b-0c1d2e3f4a5b}' },
        { claim: 'branchName', equals: 'develop' },
      ],
    },
    grants: { inline: [{ repositories: [assets], paths: { include: ['design/**'] }, actions: ['read'] }] },
  }, 'portal-docs-develop-reads');
  psql(ciViewIssuanceSql());
}

/**
 * The renders run in Audit (R-LIM-026): an instance starts in Enforce, which would refuse the seed's own heavy requests and every
 * builder's after them; in Audit everything is counted and shown, and Enforce is pictured through the page's routes.
 */
export async function seedAuditMode(admin: Api): Promise<void> {
  await expectStatus(await admin.patch('/api/v1/limits/settings', { mode: 'audit' }, { 'If-Match': '*' }), [200], 'the limits mode Audit');
}

/**
 * The download limits of the renders (R-UI-177 to R-UI-186): an own profile with a long name, rules at the three places (an IPv6
 * prefix, a group and a CI project at the instance, the power user and the project's heavy mirror token at the main project, every
 * anonymous caller at a remote), a maximum of the project with the long name, and the ceilings of a public remote. The power user's
 * hourly request figure is low on purpose: the seed's own requests pass it, so the overview shows a caller at the limit in Audit.
 * The mode is Audit (seedAuditMode): the database is shared, and Enforce is rendered through the page's routes. A second run adds
 * nothing.
 */
export async function seedLimits(admin: Api): Promise<void> {
  const settings = await admin.get('/api/v1/limits/settings');
  await expectStatus(settings, [200], 'the limits settings');
  psql(ciIssuerSql());
  await expectStatus(
    await admin.post(
      '/api/v1/limits/profiles',
      {
        key: limitProfile,
        name: 'Partners with a contract for the nightly mirrors',
        description: 'External partners with a contract for nightly mirrors of the release artifacts',
        figures: { requestsPerSecond: 50, requestsBurst: 200, requestsPerHour: 5000, cachedBytesPerHour: 50_000_000_000, parallelTransfers: 6 },
      },
      { 'Idempotency-Key': `renders-profile-${limitProfile}` },
    ),
    [201, 409],
    `limit profile ${limitProfile}`,
  );
  const rule = async (base: string, body: object, what: string): Promise<void> =>
    expectStatus(await admin.post(base, body, { 'Idempotency-Key': `renders-rule-${what}` }), [201, 409], `limit rule ${what}`);
  await rule(
    '/api/v1/limits/assignments',
    { who: { kind: 'address', prefix: anonymousV6 }, profile: 'restricted', overrides: {}, note: 'A partner office behind one IPv6 prefix' },
    'v6',
  );
  await rule(
    '/api/v1/limits/assignments',
    { who: { kind: 'group', group }, profile: limitProfile, overrides: { uncachedBytesPerHour: 20_000_000_000 }, note: '' },
    'group',
  );
  await rule(
    '/api/v1/limits/assignments',
    { who: { kind: 'ciProject', issuer: ciIssuer, projectId: ciProject.id }, profile: 'technical', overrides: { bytesPerDay: 2_000_000_000_000 }, note: 'The release pipeline of the customer portal' },
    'ci',
  );
  await rule(
    `/api/v1/projects/${mainProject}/limits/assignments`,
    {
      who: { kind: 'user', user: kinds.power },
      profile: 'restricted',
      overrides: { requestsPerHour: 20 },
      note: 'Low on purpose: the renders show a caller at the limit',
    },
    'power',
  );
  // The project's heavy mirror token, set where its account lives (R-LIM-038): its row on the account's page names the rule.
  const tokens = await admin.get(`/api/v1/projects/${mainProject}/service-accounts/${projectServiceAccount}/technical-tokens`);
  await expectStatus(tokens, [200], `technical tokens of ${projectServiceAccount}`);
  const mirror = ((await tokens.json()) as { items: { id: string; name: string }[] }).items.find((t) => t.name === longTechnicalToken);
  if (mirror) {
    await rule(
      `/api/v1/projects/${mainProject}/limits/assignments`,
      { who: { kind: 'technicalToken', technicalToken: mirror.id }, profile: 'technical', overrides: { cachedBytesPerSecond: 100_000_000 }, note: '' },
      'mirror-token',
    );
  }
  await rule(
    `/api/v1/projects/${mainProject}/repositories/npmjs/limits/assignments`,
    { who: { kind: 'every', callerKind: 'anonymous' }, profile: 'anonymous', overrides: { upstreamRequestsPerHour: 5 }, note: '' },
    'npmjs-anonymous',
  );
  // A project's first maximum takes no If-Match (Q-API-354).
  const maximum = await admin.get(`/api/v1/projects/${longProject}/limits/maximum`);
  await expectStatus(maximum, [200], `maximum of ${longProject}`);
  if ((await maximum.json()).maximum === null) {
    await expectStatus(
      await admin.put(`/api/v1/projects/${longProject}/limits/maximum`, { profile: 'technical', overrides: { bytesPerDay: 2_000_000_000_000 } }),
      [201],
      `maximum of ${longProject}`,
    );
  }
  const ceilingsUrl = `/api/v1/projects/${otherProject}/repositories/docker-hub-remote/limits/ceilings`;
  const ceilings = await admin.get(ceilingsUrl);
  await expectStatus(ceilings, [200], 'ceilings of docker-hub-remote');
  await expectStatus(
    await admin.put(
      ceilingsUrl,
      {
        anonymous: { uncachedBytesPerHour: 10_000_000_000, upstreamRequestsPerHour: 100 },
        signedIn: { uncachedBytesPerHour: 50_000_000_000, upstreamRequestsPerHour: 2000 },
      },
      { 'If-Match': ceilings.headers()['etag'] ?? '*' },
    ),
    [200],
    'ceilings of docker-hub-remote',
  );
}
