import { FormatName, unnamedFormat } from '../../shared/per-format';
import { leadsWithDocumentation } from './leads-with-documentation';

export { leadsWithDocumentation } from './leads-with-documentation';

/**
 * What a repository's content is called and what it shows, per format and, for the words that differ, per class (R-UI-052). One shell serves every format; the words and
 * the columns are this small table, not a screen per format.
 */
export interface ContentShape {
  /** The tab and the page's content heading: Images, Packages or Files. */
  readonly itemsLabel: string;
  /** The name column of an item: Image, Package. */
  readonly itemLabel: string;
  /** The column that counts an item's versions: Tags, Versions. */
  readonly versionsLabel: string;
  /** The column of one version: Tag, Version. */
  readonly versionLabel: string;
  readonly filterLabel: string;
  /** What an empty repository does not hold yet, in one sentence: "This repository holds no packages yet." */
  readonly emptyText: string;
  /**
   * What fills it, for a caller who can (R-UI-144, Q-UI-555): publish or push with a client, which the header's **Set up client**
   * shows; in a remote repository, the fetches of every client.
   */
  readonly fillText: string;
  /** What fills it, for a caller who may not publish to it: who does. A remote repository says its `fillText` to everyone. */
  readonly othersFillText: string;
  readonly emptyFilteredText: string;
  /**
   * The date a version arrived: Pushed for an image tag, Fetched for a tag of a remote repository, Published elsewhere; where the server
   * says how a version came, {@link arrivalWord}.
   */
  readonly publishedLabel: string;
  /**
   * A version names content (an image's tag names its manifest): an opened item lists the content, one row per image with its tags
   * and its digest (`group=content`, Q-UI-1130), not one row per version.
   */
  readonly digest: boolean;
  /**
   * The word of the button beside a version that opens its commands (Q-UI-1066): the format's client verb, `Pull` for an image,
   * `Download` for a file, `Install` for a package.
   */
  readonly commandVerb: string;
  /**
   * Why this format's versions are not checked for vulnerabilities (shown instead of a column of findings, and as the sentence of the
   * state `format_not_scanned` beside a version's N/A, R-UI-091, Q-UI-1244): the reason of the format, not only that it is not.
   */
  readonly notScannedText: string;
  /**
   * The format's packages lead with their documentation (R-UI-218, the owner's rule of 2026-11-25): a package's name opens the page of
   * its newest version on its documentation (an Ansible collection's tab Documentation, an npm or a NuGet package's README), with a
   * switch between its versions in the head, and the table of every version is one step away (`…/{name}/-/versions`). A format whose
   * content is its list (OCI, Debian, generic files) opens on that table.
   */
  readonly leadsWithDocumentation: boolean;
  /**
   * The link under an opened item's newest versions to the package's page (R-UI-215, Q-UI-1111): "All 103 tags", "All 33 versions";
   * `count` is the number as the locale writes it.
   */
  readonly allVersionsText: (count: string) => string;
}

/**
 * Why the versions of a format are not checked for vulnerabilities (Q-UI-1244), the reason of each format that is not: an Ansible
 * collection has no public advisory source that lists it by version (Q-ANS-15, H-841); a file has no package identity an advisory could
 * name; a Terraform module or provider has no advisory source that names it (formats/terraform.md Q-TF-17); nor has a Hugging Face model
 * (formats/huggingface.md, no vulnerability matching in L1), nor an Ollama model, which never goes to the image scanner (formats/ollama.md
 * R-OLL-017); nor a Helm chart, whose vulnerabilities are its images' (formats/helm.md R-HELM-022); nor a conda package, which OSV has no ecosystem of
 * (formats/conda.md Q-CONDA-19), nor a Conan package (Q-CONAN-32). A Debian package is matched against
 * Debian's advisories by its source package and release (Q-DEB-26, Q-DEB-149). An RPM package is matched only in a repository of Rocky Linux,
 * AlmaLinux or openSUSE (formats/rpm.md R-RPM-027, H-4003); an apk package everywhere but in a remote of OpenWrt (formats/alpine.md R-APK-023).
 */
export function notScannedText(format: string | null | undefined): string {
  const f = format as FormatName;
  switch (f) {
    case 'ansible':
      return $localize`:@@repo.content.no-scanning.ansible:Collections are not checked for vulnerabilities: no public advisory source lists Ansible collections by version.`;
    case 'generic':
      return $localize`:@@repo.content.no-scanning.generic:Files are not checked for vulnerabilities: a file has no package name and version that an advisory could name.`;
    case 'terraform':
      return $localize`:@@repo.content.no-scanning.terraform:Modules and providers are not checked for vulnerabilities: no public advisory source lists them by version.`;
    case 'huggingface':
      return $localize`:@@repo.content.no-scanning.huggingface:Models and datasets are not checked for vulnerabilities: no public advisory source lists them by commit.`;
    case 'ollama':
      return $localize`:@@repo.content.no-scanning.ollama:Models are not checked for vulnerabilities: no public advisory source lists models by tag.`;
    case 'helm':
      return $localize`:@@repo.content.no-scanning.helm:Charts are not checked for vulnerabilities: no public advisory source lists Helm charts, and a chart's vulnerabilities are those of its images.`;
    case 'deb':
    case 'npm':
    case 'nuget':
    case 'oci':
    case 'clamav':
    case 'pypi':
    case 'go':
      // A Go module is matched against OSV's ecosystem Go (formats/go.md R-GO-020): the sentence below stands only where the installation
      // does not import it.
      break;
    case 'maven':
      // A Maven version is matched against OSV's ecosystem Maven (formats/maven.md R-MVN-023): the sentence below stands only where the
      // installation does not import it.
      break;
    case 'apk':
      // An apk version is matched against Alpine's advisories (formats/alpine.md R-APK-023); a remote of OpenWrt is not, and says why
      // (H-4022).
      return $localize`:@@repo.content.no-scanning.apk:Remotes of OpenWrt are not checked for vulnerabilities: no public advisory source lists OpenWrt's packages.`;
    case 'conda':
      // OSV has no ecosystem of conda, and a conda build of a Python distribution is not its PyPI release (formats/conda.md Q-CONDA-19).
      return $localize`:@@repo.content.no-scanning.conda:Conda packages are not checked for vulnerabilities: no public advisory source lists them, and a PyPI advisory does not describe a conda build.`;
    case 'rpm':
      // An RPM version is matched in a repository whose host or settings name Rocky Linux, AlmaLinux or openSUSE (formats/rpm.md R-RPM-027);
      // every other repository of the format is not, and says why (H-4003).
      return $localize`:@@repo.content.no-scanning.rpm:Only packages of Rocky Linux, AlmaLinux and openSUSE are checked for vulnerabilities: in remotes of their download servers, and where the repository's settings name one of them as its distribution. Fedora, EPEL and CentOS Stream publish no advisory data Quader can read.`;
    case 'cargo':
      // A crate version is matched against OSV's crates.io (formats/cargo.md R-CARGO-024): the sentence below stands only where the
      // installation does not import it.
      break;
    case 'composer':
      // A Composer version is matched against OSV's Packagist (formats/composer.md R-COMPOSER-026): the sentence below stands only where
      // the installation does not import it.
      break;
    case 'pub':
      // A pub version is matched against OSV's Pub (formats/pub.md R-PUB-021): the sentence below stands only where the installation does
      // not import it.
      break;
    case 'conan':
      // No public advisory source holds data of Conan (formats/conan.md Q-CONAN-32).
      return $localize`:@@repo.content.no-scanning.conan:Conan packages are not checked for vulnerabilities: no public advisory source lists them.`;
    case 'cran':
      // An R package is matched against OSV's CRAN (formats/cran.md R-CRAN-025): the sentence below stands only where the installation
      // does not import it.
      break;
    case 'rubygems':
      // A gem version is matched against OSV's RubyGems (formats/rubygems.md R-GEMS-025): the sentence below stands only where the
      // installation does not import it.
      break;
    case 'vsx':
      // OSV's VSCode ecosystem comes with package VSX-6 (formats/vsx.md R-VSX-019): until then the sentence below stands.
      break;
    case 'hex':
      // A Hex release is matched against OSV's Hex (formats/hex.md R-HEX-024): the sentence below stands only where the installation
      // does not import it.
      break;
    default:
      unnamedFormat(f);
  }
  return $localize`:@@repo.content.no-scanning:This package type is not scanned for vulnerabilities yet.`;
}

/** How a version came to be in a repository, as the server states it (storage.md Q-STOR-797). */
export type Arrival = 'upload' | 'copy' | 'fetch';

/**
 * The word of the date a version came to be in a repository (Q-UI-1314, Q-UI-2140), by how it came there: an image's Pushed, Copied or
 * Fetched; a model's Fetched or Published; every other format's Published, which a copy and a remote's fetch keep.
 */
export function arrivalWord(format: string, arrivedBy: Arrival): string {
  if (format === 'oci' && arrivedBy === 'copy') return $localize`:@@repo.content.oci.copied:Copied`;
  return contentShapeOf(format, arrivedBy === 'fetch' ? 'remote' : 'local').publishedLabel;
}

/**
 * The column of the dates of a table's rows (Q-UI-2140): headed by the rows' one word where they share it, so that no row repeats it;
 * headed **Stored** where the rows came by different ways, each date then with its own word under it. A table of no rows is headed by
 * `none`: the word every format shares, or the one a repository's class gives.
 */
export function arrivalColumn(
  format: string,
  arrivals: readonly Arrival[],
  none = contentShapeOf('').publishedLabel,
): { readonly label: string; readonly perRow: boolean } {
  const words = new Set(arrivals.map((a) => arrivalWord(format, a)));
  if (words.size > 1) return { label: $localize`:@@repo.content.stored:Stored`, perRow: true };
  return { label: words.values().next().value ?? none, perRow: false };
}

export function contentShapeOf(format: string, repositoryClass = ''): ContentShape {
  const remote = repositoryClass === 'remote';
  if (format === 'oci') {
    const fill = remote
      ? $localize`:@@repo.content.oci.fill-remote:It fills as clients pull images through it; Set up client shows how.`
      : $localize`:@@repo.content.oci.fill:Push an image with your client; Set up client shows how.`;
    return {
      itemsLabel: $localize`:@@repo.content.oci.items:Images`,
      itemLabel: $localize`:@@repo.content.oci.item:Image`,
      versionsLabel: $localize`:@@repo.content.oci.versions:Tags`,
      versionLabel: $localize`:@@repo.content.oci.version:Tag`,
      filterLabel: $localize`:@@repo.content.oci.filter:Filter images`,
      emptyText: remote
        ? $localize`:@@repo.content.oci.empty-remote3:This repository has cached no images yet.`
        : $localize`:@@repo.content.oci.empty3:This repository holds no images yet.`,
      fillText: fill,
      othersFillText: remote ? fill : $localize`:@@repo.content.oci.fill-others:Members who may push to it fill it with their client.`,
      emptyFilteredText: $localize`:@@repo.content.oci.empty-filtered:No image matches the filter.`,
      publishedLabel: remote
        ? $localize`:@@repo.content.oci.fetched:Fetched`
        : $localize`:@@repo.content.oci.published:Pushed`,
      digest: true,
      commandVerb: $localize`:@@repo.content.oci.verb:Pull`,
      notScannedText: notScannedText(format),
      leadsWithDocumentation: leadsWithDocumentation(format),
      allVersionsText: (count) => $localize`:@@repo.content.oci.all-versions:All ${count}:count:\u00a0tags`,
    };
  }
  const fetched = $localize`:@@repo.content.fill-remote:It fills as clients fetch through it; Set up client shows how.`;
  if (format === 'ollama') {
    // An Ollama repository holds models, and a version is a tag (formats/ollama.md R-OLL-018): the words of an image's tags and the
    // client's verb Pull, each tag in a row of its own, newest push first (Q-OLL-17).
    const fill = remote
      ? $localize`:@@repo.content.ollama.fill-remote:It fills as Ollama pulls models through it; Set up client shows how.`
      : $localize`:@@repo.content.ollama.fill:Push a model with Ollama; Set up client shows how.`;
    return {
      ...contentShapeOf('oci', repositoryClass),
      itemsLabel: $localize`:@@repo.content.hf.items:Models`,
      itemLabel: $localize`:@@repo.content.hf.item:Model`,
      filterLabel: $localize`:@@repo.content.hf.filter:Filter models`,
      emptyText: remote
        ? $localize`:@@repo.content.hf.empty:This repository has cached no models yet.`
        : $localize`:@@repo.content.ollama.empty:This repository holds no models yet.`,
      fillText: fill,
      othersFillText: remote ? fill : $localize`:@@repo.content.ollama.fill-others:Members who may push to it fill it with Ollama.`,
      emptyFilteredText: $localize`:@@repo.content.hf.empty-filtered:No model matches the filter.`,
      digest: false,
      notScannedText: notScannedText(format),
      leadsWithDocumentation: leadsWithDocumentation(format),
    };
  }
  if (format === 'huggingface') {
    // A Hugging Face repository holds models and datasets, and a version is a commit (formats/huggingface.md R-HF-002, R-HF-049): a
    // remote fills as clients fetch, a local or a virtual one by hf upload or the screen's Upload files (R-HF-037).
    const fill = remote
      ? fetched
      : $localize`:@@repo.content.hf.fill-both:Upload a model or a dataset with hf upload or Upload files; Set up client shows how.`;
    return {
      ...contentShapeOf('', repositoryClass),
      itemsLabel: $localize`:@@repo.content.hf.items-both:Models and datasets`,
      itemLabel: $localize`:@@repo.content.hf.item-either:Model or dataset`,
      versionsLabel: $localize`:@@repo.content.hf.versions:Commits`,
      versionLabel: $localize`:@@repo.content.hf.version:Commit`,
      filterLabel: $localize`:@@repo.content.hf.filter-both:Filter models and datasets`,
      emptyText: remote
        ? $localize`:@@repo.content.hf.empty-both:This repository has cached no models or datasets yet.`
        : $localize`:@@repo.content.hf.empty-local-both:This repository holds no models or datasets yet.`,
      fillText: fill,
      othersFillText: remote
        ? fill
        : $localize`:@@repo.content.hf.fill-others-both:Members who may deploy to it upload models and datasets with hf upload.`,
      emptyFilteredText: $localize`:@@repo.content.hf.empty-filtered-either:No model or dataset matches the filter.`,
      publishedLabel: remote ? $localize`:@@repo.content.oci.fetched:Fetched` : $localize`:@@repo.content.published:Published`,
      commandVerb: $localize`:@@repo.content.files.verb:Download`,
      notScannedText: notScannedText(format),
      leadsWithDocumentation: leadsWithDocumentation(format),
      allVersionsText: (count) => $localize`:@@repo.content.hf.all-versions:All ${count}:count:\u00a0commits`,
    };
  }
  if (format === 'generic') {
    const fill = remote ? fetched : $localize`:@@repo.content.files.fill:Upload files with your client; Set up client shows how.`;
    return {
      ...contentShapeOf('', repositoryClass),
      itemsLabel: $localize`:@@repo.content.files:Files`,
      emptyText: remote
        ? $localize`:@@repo.content.files.empty-remote:This repository has cached no files yet.`
        : $localize`:@@repo.content.files.empty3:This repository holds no files yet.`,
      fillText: fill,
      othersFillText: remote ? fill : $localize`:@@repo.content.files.fill-others:Members who may upload to it fill it with their client.`,
      commandVerb: $localize`:@@repo.content.files.verb:Download`,
      notScannedText: notScannedText(format),
      leadsWithDocumentation: leadsWithDocumentation(format),
    };
  }
  const fill = remote ? fetched : $localize`:@@repo.content.fill:Publish a package with your client; Set up client shows how.`;
  return {
    itemsLabel: $localize`:@@repo.content.items:Packages`,
    itemLabel: $localize`:@@repo.content.item:Package`,
    versionsLabel: $localize`:@@repo.content.versions:Versions`,
    versionLabel: $localize`:@@repo.content.version:Version`,
    filterLabel: $localize`:@@repo.content.filter:Filter packages`,
    emptyText: remote
      ? $localize`:@@repo.content.empty-remote3:This repository has cached no packages yet.`
      : $localize`:@@repo.content.empty3:This repository holds no packages yet.`,
    fillText: fill,
    othersFillText: remote ? fill : $localize`:@@repo.content.fill-others:Members who may publish to it fill it with their client.`,
    emptyFilteredText: $localize`:@@repo.content.empty-filtered:No package matches the filter.`,
    publishedLabel: $localize`:@@repo.content.published:Published`,
    digest: false,
    commandVerb: $localize`:@@repo.content.verb:Install`,
    notScannedText: notScannedText(format),
    leadsWithDocumentation: leadsWithDocumentation(format),
    allVersionsText: (count) => $localize`:@@repo.content.all-versions:All ${count}:count:\u00a0versions`,
  };
}

/**
 * The empty state of a repository's content (R-UI-144, Q-UI-555): what it does not hold yet, then what fills it for this caller.
 * Who may publish is told to publish and pointed at **Set up client** in the header; who may not is told who does; a remote
 * repository fills by the fetches of every client. A disabled repository says only what it does not hold: no client can use it,
 * and its header has no **Set up client**.
 */
export function emptyContentText(shape: ContentShape, fill: 'publisher' | 'other' | 'none'): string {
  if (fill === 'none') return shape.emptyText;
  return `${shape.emptyText} ${fill === 'publisher' ? shape.fillText : shape.othersFillText}`;
}
