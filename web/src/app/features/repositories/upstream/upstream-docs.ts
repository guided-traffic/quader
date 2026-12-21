import { CdkMenu, CdkMenuItem, CdkMenuTrigger } from '@angular/cdk/menu';
import { NgTemplateOutlet } from '@angular/common';
import { Component, DestroyRef, ElementRef, afterRenderEffect, computed, effect, inject, input, signal, untracked } from '@angular/core';
import { ApiError } from '../../../api/problem';
import { UpstreamAbout, UpstreamCatalogueApi, UpstreamReadme } from '../../../api/upstream-catalogue-api';
import { ErrorNotice } from '../../../shared/error-notice';
import { asApiError } from '../../../shared/paged-resource';
import { Disclosure } from '../../../shared/ui/disclosure';
import { formatCount } from '../../../shared/format-count';
import { Count } from '../../../shared/ui/figure';
import { Loading } from '../../../shared/ui/loading';
import { RemoteFormatName, perFormat, unnamedFormat } from '../../../shared/per-format';
import { EXTERNAL_REL, safeHttpUrl } from '../../packages/package-links';
import { PackageTags } from '../../../views/packages/package-tags';
import { DependencyList, VersionLinks } from '../../../views/packages/version-facts';
import { DependencyEntry, DependencyGroup, MetadataLink, deprecationReasonText } from '../../../views/packages/version-metadata';
import { PackageReadmeView } from '../../../views/packages/package-readme';
import { MODEL_FORMAT, isDataset } from '../../../views/packages/model-commit';
import { aroundValue } from '../../../shared/value-list';
import { UpstreamActions } from './upstream-actions';
import { catalogueState, clockAfter } from './upstream-words';

/**
 * The links of the newest version in the words and the row of a stored version's page (R-UI-221, Q-UI-1313): homepage, documentation
 * (an Ansible collection's "Docs site"), source repository and issue tracker; the licence's address is not a link of the row but the
 * licence's own ({@link licenseHref}).
 */
export function aboutLinks(about: UpstreamAbout | null | undefined, format: string): MetadataLink[] {
  const label = (kind: string): string | null => {
    switch (kind) {
      case 'homepage':
        return $localize`:@@pkg.meta.homepage:Homepage`;
      case 'documentation':
        return format === 'ansible' ? $localize`:@@pkg.meta.docs-site:Docs site` : $localize`:@@pkg.meta.documentation:Documentation`;
      case 'repository':
        return $localize`:@@pkg.meta.source:Source repository`;
      case 'issues':
        return $localize`:@@pkg.meta.bugs:Issue tracker`;
      default:
        return null;
    }
  };
  // The row's order is a stored version's: homepage, documentation, source, issue tracker.
  const order = ['homepage', 'documentation', 'repository', 'issues'];
  return [...(about?.links ?? [])]
    .sort((x, y) => order.indexOf(x.kind) - order.indexOf(y.kind))
    .flatMap((l): MetadataLink[] => {
      const words = label(l.kind);
      return words === null ? [] : [{ label: words, text: l.url, href: safeHttpUrl(l.url) }];
    });
}

/**
 * The address of the licence (NuGet's licenseUrl), which the licence on the facts line links to: the server answers it by the rule of a
 * stored version's page, never NuGet's deprecation notice (Q-NUGET-197).
 */
export function licenseHref(about: UpstreamAbout | null | undefined): string | null {
  const l = about?.links.find((x) => x.kind === 'license');
  return l ? safeHttpUrl(l.url) : null;
}

/**
 * The dependencies of the newest version in the groups of a stored version's page, named in the format's own words (R-UI-221, Q-UI-1311):
 * npm's manifest fields (`dependencies`, `peerDependencies`, `optionalDependencies`), NuGet's target frameworks (a group without one is
 * "All frameworks"), an Ansible collection's one list without a heading.
 */
export function aboutDependencies(about: UpstreamAbout | null | undefined, format: string): DependencyGroup[] {
  const groups = new Map<string, DependencyEntry[]>();
  for (const d of about?.dependencies ?? []) {
    const key = d.group ?? '';
    const list = groups.get(key) ?? [];
    list.push({ alternatives: [{ name: d.name, written: d.name, qualifiers: d.range ?? '' }], mark: null });
    groups.set(key, list);
  }
  const f = format as RemoteFormatName;
  const label = (group: string): string | null => {
    switch (f) {
      case 'npm':
        return group === 'peer' ? 'peerDependencies' : group === 'optional' ? 'optionalDependencies' : 'dependencies';
      case 'nuget':
        return group !== '' ? group : $localize`:@@pkg.meta.all-frameworks:All frameworks`;
      case 'ansible':
      case 'deb':
      case 'apk':
      case 'generic':
      case 'oci':
      case 'terraform':
      case 'huggingface':
      case 'ollama':
      case 'pypi':
      case 'helm':
      case 'go':
      case 'maven':
      case 'conda':
      case 'cargo':
      case 'composer':
      case 'rpm':
      case 'rubygems':
      case 'pub':
      case 'conan':
      case 'vsx':
      case 'cran':
      case 'hex':
        return null;
      default:
        unnamedFormat(f);
        return null;
    }
  };
  return [...groups.entries()].map(([group, entries]) => ({ label: label(group), entries, text: null }));
}

/**
 * Whether a format's upstream serves a README the tab reads (R-CUR-028), and whether it keeps one per version, so the tab switches back
 * through them: npm's registry keeps the latest version's only (Q-CUR-261). A Hugging Face model's is the model card of the commit its
 * default branch names (formats/huggingface.md R-HF-018): no picker of commits, which a hash would name.
 */
const README: Readonly<Record<RemoteFormatName, 'none' | 'latest' | 'per-version'>> = {
  npm: 'latest',
  nuget: 'per-version',
  ansible: 'per-version',
  deb: 'none',
  apk: 'none',
  generic: 'none',
  oci: 'none',
  terraform: 'none',
  huggingface: 'latest',
  ollama: 'none',
  pypi: 'none',
  helm: 'none',
  go: 'none',
  maven: 'none',
  conda: 'none',
  cargo: 'none',
  composer: 'none',
  rpm: 'none',
  rubygems: 'none',
  pub: 'none',
  conan: 'none',
  // Open VSX's page of an extension opens on its README, which the catalogue does not read yet (formats/vsx.md R-VSX-018, package VSX-8).
  vsx: 'none',
  cran: 'none',
  // A Hex repository answers no README of a release: it stands in the tarball (formats/hex.md R-HEX-023).
  hex: 'none',
};

/** The height a README shows before **Show the whole README**: the versions stay within reach (R-UI-215, Q-UI-1340). */
export const README_CLIP_REM = 24;

/**
 * What a package of the upstream tells before a version of it is stored (remote-curation.md R-CUR-028, Q-UI-1340 to Q-UI-1342): the
 * deprecation of its newest version, a line of its facts (the version they are of, the licence, the links out), its README read through
 * and not stored, and the dependencies of the newest version folded. The README is wiki content: it is asked only where the package's
 * answer says the reader may read it (`readme`), and a reader who may not is told what a stored version without one tells. Opened in a
 * row of the search the README is folded; on the package's own view it is open, its first 24 rem shown with **Show the whole README**,
 * so the versions and their switches stay as near as before. A failure, a rate limit or a host the repository does not reach is said in
 * place and the versions show all the same. The links leave Quader as every link out does: http and https only, no referrer.
 */
@Component({
  selector: 'quader-upstream-docs',
  imports: [CdkMenu, CdkMenuItem, CdkMenuTrigger, DependencyList, Disclosure, ErrorNotice, Loading, NgTemplateOutlet, PackageReadmeView, PackageTags, VersionLinks],
  templateUrl: './upstream-docs.html',
  styleUrl: './upstream-docs.scss',
})
export class UpstreamDocs {
  private readonly api = inject(UpstreamCatalogueApi);
  private readonly actions = inject(UpstreamActions);
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef);

  readonly name = input.required<string>();
  /** The facts of the newest version from the package's answer; null where the upstream's answers tell none. */
  readonly about = input<UpstreamAbout | null | undefined>(null);
  /** The package's answer says the README may be asked for: the format serves one and the reader may read the wiki. */
  readonly readme = input(false);
  readonly inRow = input(false);
  /** The project of the tab: a keyword's chip opens its package list filtered by the keyword and the format (R-UI-221). */
  readonly project = input.required<string>();
  /** The upstream's keywords of the package (R-ANS-047); shown here on the package's own view, in a row by the row's line. */
  readonly keywords = input<readonly string[] | undefined>(undefined);
  /** The versions the list below shows: the README switches back through them where the upstream keeps one per version. */
  readonly versions = input<readonly string[]>([]);

  protected readonly externalRel = EXTERNAL_REL;
  protected readonly answer = signal<UpstreamReadme | null>(null);
  protected readonly failure = signal<ApiError | null>(null);
  protected readonly loading = signal(false);
  /** The README shown whole: the reader asked for it, or moved the focus into it. */
  protected readonly whole = signal(false);
  /** The README is taller than its first 24 rem, so the button is there. */
  protected readonly clipped = signal(false);
  /** The version whose README the reader picked; null reads the newest, the version the facts name. */
  protected readonly picked = signal<string | null>(null);
  private asked = '';
  private retryTimer: ReturnType<typeof setTimeout> | null = null;

  protected readonly format = computed(() => this.actions.format());
  /** The format's upstream serves a README, so a package without one, or a reader without the wiki, is told there is none. */
  protected readonly readmeFormat = computed(() => perFormat(README, this.format(), 'none') !== 'none');
  /** The version whose README is read: the picked one, else the newest. */
  protected readonly readmeVersion = computed(() => this.picked() ?? this.about()?.version ?? null);
  /** The versions the README switches through, the newest first: where the upstream keeps a README per version, more than one. */
  protected readonly choices = computed(() => {
    if (perFormat(README, this.format(), 'none') !== 'per-version') return [];
    const newest = this.about()?.version;
    const all = [...new Set([...(newest ? [newest] : []), ...this.versions()])];
    return all.length > 1 ? all : [];
  });
  protected readonly pickerLabel = computed(() => $localize`:@@upstream.docs.readme-switch:README of version ${this.readmeVersion() ?? ''}:version:, switch the version`);
  protected readonly links = computed(() => aboutLinks(this.about(), this.format()));
  protected readonly licenseHref = computed(() => licenseHref(this.about()));
  protected readonly dependencies = computed(() => aboutDependencies(this.about(), this.format()));
  protected readonly dependencyCount = computed(() => this.about()?.dependencies.length ?? 0);
  protected readonly dependenciesHeading = computed(() => {
    const v = this.about()?.version;
    return v ? $localize`:@@upstream.docs.dependencies-of:Dependencies of ${v}:version:` : $localize`:@@pkg.meta.dependencies:Dependencies`;
  });
  protected readonly deprecation = computed(() => this.about()?.deprecation ?? null);
  protected readonly reasons = computed(() => (this.deprecation()?.reasons ?? []).map(deprecationReasonText).join('; '));
  /** A model's README is its model card, a dataset's its dataset card (formats/huggingface.md R-HF-018, R-HF-049), and its heading says so. */
  protected readonly readmeHeading = computed(() =>
    this.format() !== MODEL_FORMAT
      ? $localize`:@@upstream.docs.readme:README`
      : isDataset(this.format(), this.name())
        ? $localize`:@@pkg.dataset-card:Dataset card`
        : $localize`:@@pkg.model-card:Model card`,
  );
  /**
   * What the tab says where it shows no README: a model has no README but its model card, a dataset its dataset card, which the heading
   * names, so the sentence names the card and the package, the card being the default branch's (formats/huggingface.md R-HF-018,
   * R-HF-049, Q-HF-125).
   */
  protected readonly noReadme = computed(() =>
    this.format() !== MODEL_FORMAT
      ? $localize`:@@pkg.readme.none:This version has no README to show.`
      : isDataset(this.format(), this.name())
        ? $localize`:@@upstream.docs.no-dataset-card:This dataset has no dataset card to show.`
        : $localize`:@@upstream.docs.no-model-card:This model has no model card to show.`,
  );
  /** The sentence around the host the upstream keeps the README on, which stands as a value of its own (Q-UI-1213). */
  protected readonly unreachable = computed(() =>
    aroundValue((host) => $localize`:@@upstream.docs.unreachable:The upstream keeps this README on ${host}:host:, a host this repository does not reach; Quader did not ask there.`),
  );
  /** The catalogue's own states in the tab's words (the budget, the upstream offline); another failure is the shared notice. */
  protected readonly stateSentence = computed(() => {
    const f = this.failure();
    return f ? catalogueState(f, 'package') : null;
  });
  protected readonly limitedSentence = computed(() => {
    const a = this.answer();
    if (a?.state !== 'limited' || !a.until) return null;
    const seconds = Math.max(0, Math.round((Date.parse(a.until) - Date.now()) / 1000));
    return $localize`:@@upstream.docs.limited:The upstream rate-limits this repository until ${clockAfter(seconds)}:time:; the README is read after that.`;
  });

  constructor() {
    // One read per package and version: the package's answer is read again every few seconds (R-UI-213), the README is not.
    effect(() => {
      this.name();
      untracked(() => this.picked.set(null));
    });
    effect(() => {
      const name = this.name();
      const version = this.readmeVersion();
      const may = this.readme();
      untracked(() => {
        const key = may ? JSON.stringify([name, version]) : '';
        if (key === this.asked) return;
        this.asked = key;
        this.answer.set(null);
        this.failure.set(null);
        this.whole.set(false);
        if (key !== '') void this.read(name, version);
      });
    });
    afterRenderEffect(() => {
      this.answer();
      this.whole();
      const frame = this.host.nativeElement.querySelector<HTMLElement>('.readme-frame');
      this.clipped.set(frame !== null && !this.whole() && frame.scrollHeight > frame.clientHeight + 1);
    });
    inject(DestroyRef).onDestroy(() => this.clearRetry());
  }

  private async read(name: string, version: string | null): Promise<void> {
    this.clearRetry();
    this.loading.set(true);
    try {
      const a = await this.api.readme(this.actions.repository(), name, version);
      if (this.asked !== JSON.stringify([name, version])) return;
      this.answer.set(a);
      this.failure.set(null);
      if (a.state === 'limited' && a.until) this.retryIn(Date.parse(a.until) - Date.now(), name, version);
    } catch (e) {
      if (this.asked !== JSON.stringify([name, version])) return;
      const f = asApiError(e);
      // A README the reader may not read answers 404 like one there is none of (R-AUTHZ-034): the same sentence.
      if (f.status === 404) {
        this.answer.set({ version: version ?? '', state: 'none', host: null, until: null, readme: null });
      } else {
        this.failure.set(f);
        if (f.code === 'catalogue_budget_exhausted' && f.retryAfterSeconds !== null) this.retryIn(f.retryAfterSeconds * 1000, name, version);
      }
    } finally {
      this.loading.set(false);
    }
  }

  /** A budget or a rate limit names when the README may be asked again: it is, once, then (R-UI-213). */
  private retryIn(ms: number, name: string, version: string | null): void {
    this.clearRetry();
    this.retryTimer = setTimeout(() => void this.read(name, version), Math.min(Math.max(ms, 1000), 15 * 60_000));
  }

  private clearRetry(): void {
    if (this.retryTimer !== null) clearTimeout(this.retryTimer);
    this.retryTimer = null;
  }

  protected retry(): void {
    void this.read(this.name(), this.readmeVersion());
  }

  /** The reader picked a version: its README is read once (one catalogue request, charged to the budget); the newest is no pick. */
  protected pick(version: string): void {
    this.picked.set(version === this.about()?.version ? null : version);
  }

  /** What the number beside the dependencies counts (R-UI-300). */
  protected dependenciesCount(n: number): Count {
    return { value: n, tip: n === 1 ? $localize`:@@upstream.docs.dependencies-count-one:1\u00a0dependency of this version` : $localize`:@@upstream.docs.dependencies-count:${formatCount(n)}:count:\u00a0dependencies of this version` };
  }
}
