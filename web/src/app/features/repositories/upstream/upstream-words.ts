import { ApiError } from '../../../api/problem';
import { notScannedText } from '../../../views/repositories/content-shape';
import { DeliveryDecision, UpstreamCatalogue, UpstreamVerdict } from '../../../api/upstream-catalogue-api';
import { RemoteFormatName, perFormat, unnamedFormat } from '../../../shared/per-format';
import { formatTime } from '../../../shared/time-format';

/** The delivery mode of a remote repository (R-CUR-001). */
export type DeliveryMode = UpstreamCatalogue['mode'];

/** The line about the mode at the top of the tab Upstream (R-CUR-018). */
export function modeSentence(mode: DeliveryMode): string {
  return mode === 'onlyAllowed'
    ? $localize`:@@upstream.mode.only-allowed:Delivers only what is allowed.`
    : $localize`:@@upstream.mode.all-except-blocked:Delivers everything except what is blocked.`;
}

/** The name of a mode where a choice is offered (the settings' section **Delivery**, R-CUR-018). */
export function modeName(mode: DeliveryMode): string {
  return mode === 'onlyAllowed'
    ? $localize`:@@upstream.mode.only-allowed.name:Only what is allowed`
    : $localize`:@@upstream.mode.all-except-blocked.name:Everything except what is blocked`;
}

/** What a state badge of a package or a version says, and its look. */
export interface StateBadge {
  readonly text: string;
  /** `badge` neutral, `warn` for a block. */
  readonly look: 'badge' | 'warn';
  readonly icon: string;
}

/**
 * The state of a package or a version in this repository (R-CUR-018): **Blocked** by a rule, **Allowed** by a rule, **Requested**
 * while an open request asks for what is not delivered, **Outside the range** of versions of its package's allow
 * (R-CUR-026), **Not allowed** in mode `onlyAllowed` without a rule, and **Delivered** by the mode `allExceptBlocked` without a rule.
 */
export function stateBadge(delivery: DeliveryDecision, requested: boolean): StateBadge {
  if (!delivery.delivered) {
    if (delivery.reason === 'blocked') return { text: $localize`:@@upstream.state.blocked:Blocked`, look: 'warn', icon: 'block' };
    if (requested) return { text: $localize`:@@upstream.state.requested:Requested`, look: 'badge', icon: 'pending' };
    if (delivery.reason === 'outsideRange') {
      return { text: $localize`:@@upstream.state.outside-range:Outside the range`, look: 'badge', icon: 'remove_circle_outline' };
    }
    return { text: $localize`:@@upstream.state.not-allowed:Not allowed`, look: 'badge', icon: 'remove_circle_outline' };
  }
  if (delivery.decidedBy.effect === 'allow') return { text: $localize`:@@upstream.state.allowed:Allowed`, look: 'badge', icon: 'check' };
  return { text: $localize`:@@upstream.state.delivered:Delivered`, look: 'badge', icon: 'check' };
}

/**
 * The name of a package's or a version's switch for assistive technology (R-CUR-024): what it delivers, "Deliver lodash" or "Deliver
 * lodash 4.17.21"; its state is the switch's own "on" or "off".
 */
export function switchLabel(name: string, version?: string): string {
  return version
    ? $localize`:@@upstream.switch.version-label:Deliver ${name}:name: ${version}:version:`
    : $localize`:@@upstream.switch.package-label:Deliver ${name}:name: with every version`;
}

/** The range of versions of a package's allow (R-CUR-026), as the API answers it. */
export type DeliveryRange = NonNullable<DeliveryDecision['decidedBy']['range']>;

/**
 * The bounds of a range in words, after "Versions" or a rule (R-CUR-026), with the download dialog's words (Q-CUR-228): "from 2.0.0 up
 * to 3.0.0", "from 2.0.0 below 3.0.0", "from 2.0.0", "up to 3.0.0", "below 3.0.0". The versions are not translated.
 */
export function rangeBoundsText(r: DeliveryRange): string {
  const from = r.fromVersion;
  const to = r.toVersion;
  if (from && to) {
    return r.toInclusive
      ? $localize`:@@upstream.range.from-up-to:from ${from}:from: up to ${to}:to:`
      : $localize`:@@upstream.range.from-below:from ${from}:from: below ${to}:to:`;
  }
  if (from) return $localize`:@@upstream.range.from:from ${from}:from:`;
  if (to) {
    return r.toInclusive ? $localize`:@@upstream.range.up-to:up to ${to}:to:` : $localize`:@@upstream.range.below:below ${to}:to:`;
  }
  return '';
}

/**
 * The line under a package's switch (R-CUR-026): "All versions" where its allow has no range, "Versions from 2.0.0 below 3.0.0" where it
 * has one.
 */
export function rangeLineText(r: DeliveryRange | null | undefined): string {
  return r && (r.fromVersion || r.toVersion)
    ? $localize`:@@upstream.range.line:Versions ${rangeBoundsText(r)}:bounds:`
    : $localize`:@@upstream.range.all:All versions`;
}

/** The rule that made a decision, in one muted line ("Rule: @acme/*"); nothing where the mode decided. */
export function decidedByText(delivery: DeliveryDecision): string | null {
  const by = delivery.decidedBy;
  if (!by.kind || !by.subject) return null;
  return $localize`:@@upstream.state.rule:Rule: ${by.subject}:subject:`;
}

/**
 * What the terms of an upstream's provider ask, in one sentence, by the note the server names (R-REPO-062, formats/conda.md Q-CONDA-13,
 * formats/nuget.md Q-NUGET-225, formats/ollama.md Q-OLL-65): beside the preset where it is offered and in the dialog that confirms the terms. Null for a note this
 * screen does not know.
 */
export function providerTermsNote(note: string): string | null {
  switch (note) {
    case 'anaconda':
      return $localize`:@@upstream.provider-terms.anaconda:Anaconda's terms of service require a paid plan for an organization of more than 200\u00a0employees and forbid a mirror or a proxy of this channel without Anaconda's authorization.`;
    case 'chocolatey':
      return $localize`:@@upstream.provider-terms.chocolatey:From 1\u00a0January 2027, Chocolatey's terms of use let an organization use the community repository only through a repository that caches its packages, as this one does. Its rate limits count against this installation's outgoing address.`;
    case 'ollama':
      return $localize`:@@upstream.provider-terms.ollama:Quader reads a model's tags from a page of ollama.com when someone looks the model up. Section\u00a04 of Ollama's terms of service does not allow automated access without permission; whether your use needs one is yours to check.`;
    default:
      return null;
  }
}

/** The text of the link to the provider's terms (R-REPO-062). */
export function providerTermsLink(note: string): string {
  switch (note) {
    case 'anaconda':
      return $localize`:@@upstream.provider-terms.anaconda.link:Anaconda's terms of service`;
    case 'chocolatey':
      return $localize`:@@upstream.provider-terms.chocolatey.link:Chocolatey's terms of use`;
    case 'ollama':
      return $localize`:@@upstream.provider-terms.ollama.link:Ollama's terms of service`;
    default:
      return $localize`:@@upstream.provider-terms.link:The provider's terms`;
  }
}

/** The one button that confirms the provider's terms, saying what is confirmed (R-REPO-062, the owner's decision of 2026-12-17). */
export function providerTermsConfirm(note: string): string {
  switch (note) {
    case 'anaconda':
      return $localize`:@@upstream.provider-terms.anaconda.confirm:We hold Anaconda's authorization to mirror this channel through a proxy`;
    case 'chocolatey':
      return $localize`:@@upstream.provider-terms.chocolatey.confirm:Our machines use the community repository only through this repository`;
    case 'ollama':
      return $localize`:@@upstream.provider-terms.ollama.confirm:We have checked Ollama's terms for our use`;
    default:
      return $localize`:@@upstream.provider-terms.confirm:We meet the provider's terms`;
  }
}

/**
 * The sentence under the well-known registries while one whose terms bound what a remote may keep is chosen (formats/terraform.md
 * R-TF-018, Q-TF-13): the Terraform Registry's terms limit its use to Terraform and forbid storing a significant portion of its content,
 * so its preset offers no mirror. Null for every other preset.
 */
export function presetTermsText(presetId: string): string | null {
  switch (presetId) {
    case 'terraform-registry':
      return $localize`:@@upstream.terms.terraform-registry:The Terraform Registry's terms allow its use with Terraform only and forbid storing a significant portion of its content: the repository keeps only the versions its users install.`;
    default:
      return null;
  }
}

/**
 * The sentence of the archive of a distribution's old releases (formats/debian.md Q-DEB-105280): nothing published there is mended any
 * more. It stands under the well-known registries while the archive is chosen and in the question before its registry is switched on.
 */
export function oldReleasesText(): string {
  return $localize`:@@upstream.preset.old-releases:Releases that no longer get security updates.`;
}

/** The code of the hint under the search field (R-CUR-007, Q-CUR-166). */
export type SearchHint = NonNullable<UpstreamCatalogue['searchHint']>;

/**
 * The sentence under the search field, by the code the server sends (R-CUR-007, R-CUR-018, Q-CUR-166): what a person can type and
 * find, or why the upstream has no search and what to enter instead. The upstream's own name (Docker Hub, ghcr.io, GitLab) is not
 * translated. Null where the server names no hint.
 */
export function searchHintText(hint: SearchHint | null | undefined): string | null {
  switch (hint) {
    case 'dockerHub':
      return $localize`:@@upstream.hint.docker-hub:Search for an image name, for example nginx; official images are under library/<name>.`;
    case 'dockerHubUnavailable':
      return $localize`:@@upstream.hint.docker-hub-unavailable:Docker Hub's search is not available at the moment; enter an image's full name, for example library/nginx, or open a namespace.`;
    case 'quay':
      return $localize`:@@upstream.hint.quay:Search for an image name or a word of the description, for example prometheus.`;
    case 'ghcr':
      return $localize`:@@upstream.hint.ghcr:ghcr.io offers no search; enter an image's full name, for example stefanprodan/podinfo.`;
    case 'gitlab':
      return $localize`:@@upstream.hint.gitlab:GitLab's registry offers no search; open a project to see its images, or enter an image's full name.`;
    case 'ociRegistry':
      return $localize`:@@upstream.hint.oci-registry:This registry offers no search; enter an image's full name.`;
    case 'npmRegistry':
      return $localize`:@@upstream.hint.npm-registry:Search for a package name, a keyword or a maintainer, for example express; a search takes 2 to 64\u00a0characters.`;
    case 'npmNoSearch':
      return $localize`:@@upstream.hint.npm-no-search:This registry offers no search; enter a package's exact name, for example express.`;
    case 'nugetSearch':
      return $localize`:@@upstream.hint.nuget-search:Search for a package ID or a word of the description, for example Serilog; id:, owner: and tags: narrow the search.`;
    case 'nugetNoSearch':
      return $localize`:@@upstream.hint.nuget-no-search:This NuGet upstream offers no search; enter a package's exact ID, for example Serilog.`;
    case 'nugetV2Search':
      return $localize`:@@upstream.hint.nuget-v2-search:Search for a package ID or a word of the description, for example git.`;
    case 'galaxy':
      return $localize`:@@upstream.hint.galaxy:Search for a namespace, a collection name, a tag or a word of the description, for example docker.`;
    case 'galaxyNoSearch':
      return $localize`:@@upstream.hint.galaxy-no-search:This Galaxy offers no search; open a namespace or enter a collection's exact name, for example community.general.`;
    case 'aptIndex':
      return $localize`:@@upstream.hint.apt-index:Search for words of a package's name or description, for example nginx; Quader searches only the suites whose index it has read.`;
    case 'helmIndex':
      return $localize`:@@upstream.hint.helm-index:Search for words of a chart's name, description or keywords, for example prometheus; Quader searches the index it has read.`;
    case 'apkIndex':
      return $localize`:@@upstream.hint.apk-index:Search for words of a package's name, for example nginx; Quader searches the indexes it has read and those of the directories set to mirror.`;
    case 'cargoSearch':
      return $localize`:@@upstream.hint.cargo-search:Search for a crate's name or a word of its description, for example serde.`;
    case 'composerSearch':
      return $localize`:@@upstream.hint.composer-search:Search for a package's name or a word of its description, for example monolog; a package's full name, such as drupal/token, is found first.`;
    case 'rubygemsSearch':
      return $localize`:@@upstream.hint.rubygems-search:Search for a gem's name or a word of its summary, for example nokogiri; a gem's exact name is found first.`;
    case 'pubSearch':
      return $localize`:@@upstream.hint.pub-search:Search for a package's name or a word of its description, for example http; a package's exact name is found first.`;
    case 'conanSearch':
      return $localize`:@@upstream.hint.conan-search:Search for a part of a package's name, for example zlib; a package's exact name is found first.`;
    case 'huggingFace':
      return $localize`:@@upstream.hint.hugging-face:Search for a word of a model's or a dataset's ID, for example Qwen2.5 or imdb; open one by its full ID, for example Qwen/Qwen2.5-0.5B-Instruct or datasets/stanfordnlp/imdb.`;
    case 'condaIndex':
      return $localize`:@@upstream.hint.conda-index:Search for a word of a package's name, for example numpy; Quader searches the indexes it has read.`;
    case 'cranIndex':
      return $localize`:@@upstream.hint.cran-index:Search for a part of a package's name, for example ggplot; a package's exact name is found first.`;
    case 'vsxSearch':
      return $localize`:@@upstream.hint.vsx-search:Search for a word of an extension's ID, name or description, for example yaml; an extension's exact ID, such as redhat.vscode-yaml, is found first.`;
    case 'hexNames':
      return $localize`:@@upstream.hint.hex-names:Search for a part of a package's name, for example phoenix; a package's exact name is found first.`;
    case 'rpmIndex':
      return $localize`:@@upstream.hint.rpm-index:Search for a word of a package's name, for example httpd; Quader searches the folders whose index it has read.`;
    case 'noSearch':
      return $localize`:@@upstream.hint.no-search:This upstream offers no search; enter a package's exact name, or paste its install command or the address of its page.`;
    case null:
    case undefined:
      return null;
  }
}

/** The kind of a level above a package, as a noun (R-CUR-007): scope, namespace, project, suite, component, architecture. */
export function levelKindText(kind: string): string {
  switch (kind) {
    case 'scope':
      return $localize`:@@upstream.level.scope:Scope`;
    case 'namespace':
      return $localize`:@@upstream.level.namespace:Namespace`;
    case 'project':
      return $localize`:@@upstream.level.project:Project`;
    case 'suite':
      return $localize`:@@upstream.level.suite:Suite`;
    case 'component':
      return $localize`:@@upstream.level.component:Component`;
    case 'architecture':
      return $localize`:@@upstream.level.architecture:Architecture`;
    case 'root':
      return $localize`:@@upstream.level.root-kind:Root`;
    case 'directory':
      return $localize`:@@upstream.level.directory:Directory`;
    default:
      return kind;
  }
}

/**
 * The subject of a sentence about an upstream the reader may not have named (Q-CUR-332): the preset's name or the host where the API
 * names it, "The upstream" where it withholds the host of an upstream that is no preset (Q-CUR-325).
 */
export function upstreamSubject(upstream: string | null): string {
  return upstream ?? $localize`:@@upstream.unknown.the-upstream:The upstream`;
}

/**
 * A level the upstream does not have, in one sentence by the level's kind (R-CUR-018, Q-CUR-165): "Docker Hub has no namespace
 * “guided-traffic”." The upstream's name is a product name or a host and is not translated; where the API withholds the host it reads
 * "The upstream" (Q-CUR-332).
 */
export function unknownLevelText(kind: string, named: string | null, name: string): string {
  const upstream = upstreamSubject(named);
  switch (kind) {
    case 'scope':
      return $localize`:@@upstream.unknown.scope:${upstream}:upstream: has no scope “${name}:name:”.`;
    case 'namespace':
      return $localize`:@@upstream.unknown.namespace:${upstream}:upstream: has no namespace “${name}:name:”.`;
    case 'project':
      return $localize`:@@upstream.unknown.project:${upstream}:upstream: has no public project “${name}:name:”.`;
    case 'suite':
      return $localize`:@@upstream.unknown.suite:${upstream}:upstream: has no suite “${name}:name:”.`;
    case 'component':
      return $localize`:@@upstream.unknown.component:${upstream}:upstream: has no component “${name}:name:” in this suite.`;
    case 'architecture':
      return $localize`:@@upstream.unknown.architecture:${upstream}:upstream: has no architecture “${name}:name:” in this suite.`;
    default:
      return $localize`:@@upstream.unknown.level:${upstream}:upstream: has no level “${name}:name:”.`;
  }
}

/**
 * The naming rule a level's name breaks, built from the rule and the characters it forbids (R-CUR-018, Q-CUR-165): "Docker Hub allows
 * only lowercase letters and digits in this name, no “-”." Null for a rule the screen does not know.
 */
export function nameRuleText(rule: string | null, named: string | null, forbidden: string | null): string | null {
  const upstream = upstreamSubject(named);
  const chars = [...(forbidden ?? '')].map((char) => $localize`:@@upstream.rule.char:“${char}:char:”`).join(', ');
  switch (rule) {
    case 'lowercaseDigits':
      return chars
        ? $localize`:@@upstream.rule.lowercase-digits:${upstream}:upstream: allows only lowercase letters and digits in this name, no ${chars}:chars:.`
        : $localize`:@@upstream.rule.lowercase-digits-only:${upstream}:upstream: allows only lowercase letters and digits in this name.`;
    case 'lowercaseDigitsUnderscore':
      return chars
        ? $localize`:@@upstream.rule.lowercase-digits-underscore:${upstream}:upstream: allows only lowercase letters, digits and underscores in this name, no ${chars}:chars:.`
        : $localize`:@@upstream.rule.lowercase-digits-underscore-only:${upstream}:upstream: allows only lowercase letters, digits and underscores in this name.`;
    default:
      return null;
  }
}

/** The link to a level the name may have meant (Q-CUR-165): "Did you mean “guidedtraffic”?" */
export function suggestionText(name: string): string {
  return $localize`:@@upstream.unknown.suggestion:Did you mean “${name}:name:”?`;
}

/**
 * The flags of a hit or a version that the screen names (R-CUR-007); a flag it does not know is shown as the upstream's word. A
 * deprecated, a yanked and an unlisted version carry the mark of every list in the format's words (`quader-deprecation-mark`).
 */
export function flagText(flag: string): string {
  switch (flag) {
    case 'prerelease':
      return $localize`:@@upstream.flag.prerelease:Pre-release`;
    case 'official':
      return $localize`:@@upstream.flag.official:Official`;
    case 'verified':
      return $localize`:@@upstream.flag.verified:Verified publisher`;
    case 'vulnerable':
      return $localize`:@@upstream.flag.vulnerable:Vulnerable`;
    case 'insecure':
      return $localize`:@@upstream.flag.insecure:Insecure`;
    case 'unsigned-index':
      return $localize`:@@upstream.flag.unsigned-index:Unsigned index`;
    case 'cloud':
      // An Ollama model that runs at its provider (formats/ollama.md Q-OLL-66, Q-UI-2387).
      return $localize`:@@upstream.flag.cloud:Cloud model`;
    // What the upstream holds attached to an image's tag, named by the tags of its digest, which the list shows as no version of their
    // own (formats/oci.md Q-OCI-353): the kind of attachment, never its digest (R-UI-283).
    case 'signature':
      return $localize`:@@upstream.flag.signature:Signature`;
    case 'attestation':
      return $localize`:@@upstream.flag.attestation:Attestation`;
    case 'sbom':
      return $localize`:@@upstream.flag.sbom:SBOM`;
    case 'attachment':
      return $localize`:@@upstream.flag.attachment:Attachment`;
    default:
      return flag;
  }
}

/**
 * The vulnerability verdict of a version that is not stored (R-CUR-009, R-CUR-014), in words that say what they judge, since they
 * stand under the cache's state (Q-CUR-157); null where it says nothing.
 */
export function verdictText(v: UpstreamVerdict): string | null {
  switch (v.verdict) {
    case 'none':
      return $localize`:@@upstream.verdict.none-known:No known vulnerability`;
    case 'blocked':
      switch (v.reason) {
        case 'malicious':
          return $localize`:@@upstream.verdict.malicious:Known as malicious`;
        case 'triage':
          return $localize`:@@upstream.verdict.triage:Blocked in triage`;
        case 'missing_data':
          return $localize`:@@upstream.verdict.missing-data:Vulnerability data incomplete`;
        default:
          return $localize`:@@upstream.verdict.blocked:Blocked: vulnerability`;
      }
    default:
      return null;
  }
}

/**
 * The sentence of a verdict that cannot exist for a format (R-CUR-014): why Ansible Galaxy and an Ollama model are not checked for
 * vulnerabilities, in the words of every other screen (Q-UI-1244, formats/ollama.md R-OLL-017); an OCI image is analysed only once its
 * platforms are stored.
 */
export function notCoveredText(format: string): string {
  const f = format as RemoteFormatName;
  switch (f) {
    // The format's reason, the sentence of the version's page and the repository's content (Q-UI-1244, R-UI-221).
    case 'ansible':
    case 'ollama':
    case 'helm':
      return notScannedText(f);
    case 'oci':
      return $localize`:@@upstream.verdict.not-covered.oci:An image is analysed for vulnerabilities once its platforms are stored.`;
    // OSV's VSCode ecosystem comes with package VSX-6 (formats/vsx.md R-VSX-019).
    case 'vsx':
    case 'deb':
    case 'apk':
    case 'generic':
    case 'npm':
    case 'nuget':
    case 'terraform':
    case 'huggingface':
    case 'pypi':
    case 'go':
    case 'maven':
    case 'conda':
    case 'cargo':
    case 'composer':
    case 'rpm':
    case 'rubygems':
    case 'pub':
    case 'conan':
    case 'hex': // OSV's Hex ecosystem comes with package HEX-11 (formats/hex.md R-HEX-024)
    case 'cran':
      break;
    default:
      unnamedFormat(f);
  }
  return $localize`:@@upstream.verdict.not-covered:This repository's versions are not analysed for vulnerabilities.`;
}

/** An example of a sub-section in the format's names (the rule list's hint, R-CUR-001's terms). */
const SECTION_EXAMPLES: Readonly<Record<RemoteFormatName, string>> = {
  npm: '@acme/*',
  nuget: 'Contoso.*',
  oci: 'library/*',
  ansible: 'community.*',
  deb: 'lib*',
  apk: 'py3-*',
  generic: 'nightly/**',
  terraform: 'registry.terraform.io/hashicorp/*',
  huggingface: 'Qwen/*',
  ollama: 'library/*',
  pypi: 'django-*',
  helm: 'kube-*',
  go: 'golang.org/x/*',
  maven: 'org.apache.maven:*',
  conda: 'r-*',
  cargo: 'serde_*',
  composer: 'symfony/*',
  rpm: 'python3-*',
  rubygems: 'rails*',
  pub: 'flutter_*',
  conan: 'boost*',
  vsx: 'redhat.*',
  cran: 'tidy*',
  hex: 'phoenix_*',
};

export function sectionExample(format: string): string {
  return perFormat(SECTION_EXAMPLES, format, SECTION_EXAMPLES.npm);
}

/**
 * An example of a line of **Mirror only these packages** in the format's names (R-UI-021, Q-UI-2589); null for a format that cannot
 * mirror. Where the mirror reads the registry's list or searches it (`mirrorReach` of the format, Q-UI-2591) the example is the start of
 * names, as in the rule list; where it takes whole names alone it is one; where that depends on the upstream it is what the format's usual
 * registry takes. Each bounds a mirror (R-REPO-052).
 */
const MIRROR_EXAMPLES: Readonly<Record<RemoteFormatName, string | null>> = {
  npm: '@acme/*',
  nuget: 'Contoso.*',
  oci: 'library/nginx',
  ansible: 'community.*',
  deb: 'nginx',
  apk: 'nginx',
  generic: null,
  terraform: null,
  huggingface: null,
  ollama: null,
  pypi: 'django-*',
  helm: 'kube-*',
  go: 'golang.org/x/sync',
  maven: 'org.apache.commons:commons-lang3',
  conda: null,
  cargo: 'serde',
  composer: 'symfony/console',
  rpm: null,
  rubygems: 'rails',
  pub: 'http',
  conan: 'zlib',
  vsx: 'redhat.*',
  cran: 'ggplot2',
  hex: 'phoenix_*',
};

export function mirrorExample(format: string): string | null {
  return perFormat(MIRROR_EXAMPLES, format, null);
}

/**
 * The upstream credential of a format whose upstream takes one token and nothing else (formats/huggingface.md R-HF-014): the form offers
 * that token as one optional field in place of **Authentication**, under the upstream's own name for it, with the sentence of what it
 * gives every reader (Q-HF-15).
 */
export interface UpstreamTokenWords {
  readonly label: string;
  readonly hint: string;
}

/** Which remote formats take a token alone; the others offer the choice of **Authentication**. */
const TOKEN_ONLY: Readonly<Record<RemoteFormatName, boolean>> = {
  npm: false,
  nuget: false,
  oci: false,
  ansible: false,
  deb: false,
  apk: false,
  generic: false,
  terraform: false,
  huggingface: true,
  ollama: false,
  pypi: false,
  helm: false,
  go: false,
  maven: false,
  conda: false,
  cargo: false,
  composer: false,
  rpm: false,
  rubygems: false,
  pub: false,
  conan: false,
  vsx: false,
  cran: false,
  hex: false,
};

/** The token field of a format that takes a token alone; null for every other format. */
export function upstreamTokenWords(format: string): UpstreamTokenWords | null {
  if (!perFormat(TOKEN_ONLY, format, false)) return null;
  // A remote's restrictions end where the data is stored (formats/huggingface.md Q-HF-15, the owner on 2026-12-10): the sentence says
  // so where the token is entered.
  return {
    label: $localize`:@@upstream.token.huggingface:Hub access token (optional)`,
    hint: $localize`:@@upstream.token.huggingface.hint:For private and gated models. Everyone who may read this repository reads what this Hugging Face account may: a gated model the account was granted, a private model it can see.`,
  };
}

/** The time of day `seconds` from now in the reader's form of a time (R-UI-250): "10:42:07". */
export function clockAfter(seconds: number, now: number = Date.now()): string {
  return formatTime(now + seconds * 1000, { part: 'time' });
}

/**
 * The catalogue's own states in the tab's words (R-CUR-018): the upstream assumed offline until the circuit's next probe, the
 * pause it asked for, the offline mode, the budget used up with its wait, an answer above the bound, a call the upstream does not answer; null for any other
 * failure, which the shared notice says with **Retry**.
 */
export function catalogueState(error: ApiError, what: 'package' | 'list' = 'list'): string | null {
  const wait = error.retryAfterSeconds;
  switch (error.code) {
    case 'upstream_assumed_offline':
      return wait !== null && wait > 1
        ? $localize`:@@upstream.state.offline-until:The upstream is assumed offline until ${clockAfter(wait)}:time:; Quader retries then.`
        : $localize`:@@upstream.state.offline-retry:The upstream is busy with a client's fetch or assumed offline; try again in a moment.`;
    case 'upstream_pause':
      return wait !== null && wait > 1
        ? $localize`:@@upstream.state.pause-until:The upstream asked Quader to wait; Quader sends it nothing until ${clockAfter(wait)}:time:.`
        : $localize`:@@upstream.state.pause:The upstream asked Quader to wait; try again in a moment.`;
    case 'offline':
      return $localize`:@@upstream.state.offline-mode:This repository is in offline mode: it asks its upstream nothing.`;
    case 'catalogue_budget_exhausted':
      return wait !== null
        ? $localize`:@@upstream.state.budget-wait:The upstream catalogue's budget is used up; try again in ${wait}:seconds:\u00a0s.`
        : $localize`:@@upstream.state.budget:The upstream catalogue's budget is used up; try again in a minute.`;
    case 'catalogue_answer_too_large':
      return what === 'package'
        ? $localize`:@@upstream.state.too-large-package:This package's document is larger than the catalogue reads; Quader does not read it for browsing.`
        : $localize`:@@upstream.state.too-large:The upstream's answer is larger than the catalogue reads; Quader does not read it for browsing.`;
    case 'catalogue_not_offered':
      return $localize`:@@upstream.state.not-offered:The upstream of this repository does not answer this.`;
    default:
      return null;
  }
}
