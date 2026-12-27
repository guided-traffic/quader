import { Component, computed, inject, input, resource } from '@angular/core';
import { RouterLink } from '@angular/router';
import { LIVE_IDLE_MS, live, refreshResource } from '../../core/live-refresh';
import { PackageDependent } from '../../api/packages-api';
import { PackageReads } from '../../api/package-reads';
import { ErrorNotice } from '../../shared/error-notice';
import { failureOf, valueOf } from '../../shared/paged-resource';
import { Loading } from '../../shared/ui/loading';
import { versionCommands } from '../../features/packages/package-links';
import { MalwareMark } from '../../shared/malware/malware-mark';
import { MalwareSignaturesStore } from '../../core/malware-signatures';
import { Tooltip } from '../../shared/ui/tooltip';
import { FormatName, perFormat } from '../../shared/per-format';

/** A part of a relation as the section writes it: the kind in the format's word, the name asked for where it is another, the range. */
export interface RelationPart {
  readonly text: string;
  readonly cls: 'kind' | 'via' | 'secondary-inline';
}

/**
 * A relation as the section writes it: its non-empty parts, and the mark where its range does not hold the version on the page or cannot
 * be read (Q-UI-1709): nothing where it holds, "other version" where it does not, "range not read" where the format's grammar does not
 * read it; the sentence of the mark, with both values, is its tooltip.
 */
export interface RelationLine {
  readonly parts: RelationPart[];
  readonly mark: 'other' | 'unread' | null;
  readonly tip: string;
}

/** The client whose reading of a range decides (Q-API-490), as the sentence of an unread range names it; null: the format's key. */
const CLIENTS: Readonly<Record<FormatName, string | null>> = {
  npm: 'npm',
  nuget: 'NuGet',
  deb: 'APT',
  ansible: 'ansible-galaxy',
  // Helm reads a chart's dependency against the tags of its repository (formats/oci.md Q-OCI-13060).
  oci: 'Helm',
  generic: null,
  clamav: null,
  terraform: null,
  huggingface: null,
  ollama: null,
  pypi: 'pip',
  helm: null,
  go: null,
  maven: null,
  apk: null,
  conda: null,
  rpm: null,
  // Cargo's requirements decide a crate's dependents (formats/cargo.md R-CARGO-024).
  cargo: 'Cargo',
  // Composer's constraints decide a package's dependents (formats/composer.md R-COMPOSER-026).
  composer: 'Composer',
  // Bundler's requirements decide a gem's dependents (formats/rubygems.md R-GEMS-025).
  rubygems: 'Bundler',
  // dart pub's constraints decide a package's dependents (formats/pub.md R-PUB-003).
  pub: 'dart pub',
  // Conan's version ranges decide a recipe's dependents (formats/conan.md R-CONAN-004).
  conan: 'Conan',
  // R's version conditions decide a package's dependents (formats/cran.md R-CRAN-003).
  cran: 'R',
  // An extension's dependencies and pack name IDs without a range (formats/vsx.md R-VSX-003): no range is left unread.
  vsx: null,
  // Mix's requirements decide a package's dependents (formats/hex.md R-HEX-003, R-HEX-024).
  hex: 'Mix',
};

/**
 * The relations of a dependent as the section writes them, each its non-empty parts: the kind (NuGet and Ansible Galaxy have one list
 * and none), the name it asks for only where the package provides it (Debian), the range muted; then its mark against `version`, the
 * version on the page.
 */
export function relationsOf(p: PackageDependent, name: string, version: string): RelationLine[] {
  return p.relations.map((r) => {
    const parts = [
      { text: r.kind, cls: 'kind' as const },
      { text: r.via === name ? '' : r.via, cls: 'via' as const },
      { text: r.range, cls: 'secondary-inline' as const },
    ].filter((x) => x.text !== '');
    const range = r.range === '' ? '“”' : r.range;
    const via = r.via;
    if (r.holds === 'no') {
      let tip = $localize`:@@pkg.used-by.other-tip:${range}:range: does not include ${version}:version:.`;
      if (r.via !== name) {
        tip =
          r.range === ''
            ? $localize`:@@pkg.used-by.other-provided-any-tip:This version does not provide ${via}:via:.`
            : $localize`:@@pkg.used-by.other-provided-tip:This version does not provide ${via}:via: at a version that meets ${range}:range:.`;
      }
      return { parts, mark: 'other' as const, tip };
    }
    if (r.holds === 'unknown') {
      const client = perFormat(CLIENTS, p.format, null) ?? p.format;
      return {
        parts,
        mark: 'unread' as const,
        tip: $localize`:@@pkg.used-by.unread-tip:${range}:range: is no version range for ${client}:client:, so whether it takes ${version}:version: is not known.`,
      };
    }
    return { parts, mark: null, tip: '' };
  });
}

/**
 * The section **Used by** of a version's page (R-API-086, Q-UI-1350): the packages of the repositories the reader may read that depend on
 * the package, in the block and the words of its dependencies (R-UI-221): one line each, the package a link to its version that uses the
 * version on the page (else its newest that depends, Q-API-490), the kind as the format names it (a development dependency says so), the
 * name it asks for where the package provides it (Debian), the range muted, and a mark only where the range does not hold the version or
 * cannot be read (Q-UI-1709). At most 50, then how many more, and the package list of the project filtered by the dependency. What it
 * says when there is none claims no more than the reader may know. Every text of a dependent is a publisher's, shown as text. It reads
 * again while it is seen (R-UI-213) and when the version switch in the head opens another version.
 */
@Component({
  selector: 'quader-used-by',
  imports: [ErrorNotice, Loading, MalwareMark, RouterLink, Tooltip],
  template: `
    @if (failure(); as f) {
      <quader-error-notice [error]="f" (retry)="failure.retry()" />
    } @else if (answer(); as a) {
      @if (a.items.length === 0) {
        <p class="dependency-none" data-testid="used-by-none">
          {{ a.whole ? noneWhole : noneReadable }}
        </p>
      } @else {
        <ul class="dependency-list" data-testid="used-by">
          @for (p of a.items; track p.packageId) {
            <li>
              <a class="dependent" [routerLink]="link(p)" translate="no"
                >{{ p.name }}&ngsp;<span class="dependent-version">{{ p.version }}</span></a
              >
              &ngsp;<span class="relations dot-separated" translate="no">
                @for (r of relations(p); track $index; let lead = $first) {
                  @if (!lead) {
                    &ngsp;
                  }
                  <span class="relation">
                    <span class="relation-text">
                      @for (x of r.parts; track $index; let first = $first) {
                        @if (!first) {
                          &ngsp;
                        }
                        <span [class]="x.cls">{{ x.text }}</span>
                      }
                    </span>
                    <!-- Only the exceptions carry a word, its sentence on hover and focus (Q-UI-1709). -->
                    @if (r.mark === 'other') {
                      &ngsp;<span class="badge" tabindex="0" data-testid="used-by-other" [quaderTooltip]="r.tip"
                        ><ng-container i18n="@@pkg.used-by.other">other version</ng-container></span
                      >
                    } @else if (r.mark === 'unread') {
                      &ngsp;<span class="secondary-inline unread" tabindex="0" data-testid="used-by-unread" [quaderTooltip]="r.tip"
                        ><ng-container i18n="@@pkg.used-by.unread">range not read</ng-container></span
                      >
                    }
                  </span>
                }
              </span>
              <!-- The dependent version's malware scan in one word, its details on demand (R-UI-255). -->
              @if (marks && p.malware; as m) {
                &ngsp;<quader-malware-mark class="dependent-malware" [malware]="m" kind="version" [image]="p.format === 'oci'" />
              }
            </li>
          }
        </ul>
        @if (a.total > a.items.length) {
          <p class="used-by-more" data-testid="used-by-more">
            {{ moreText(a.total - a.items.length) }}&ngsp;<a
              [routerLink]="listLink()"
              [queryParams]="listQuery()"
              i18n="@@pkg.used-by.list"
              >Packages of this project that use it</a
            >
          </p>
        }
      }
    } @else {
      <quader-loading i18n="@@pkg.used-by.loading"
        >Loading the packages that use it.</quader-loading
      >
    }
  `,
  styles: `
    :host {
      display: block;
      margin-block-end: var(--quader-space-5);
    }
    .dependency-list {
      margin: 0;
      padding: 0;
      list-style: none;

      li {
        padding-block: var(--quader-space-1);
        overflow-wrap: anywhere;
      }
    }
    /* The relations of a dependent stand after its version, each kept on one line, apart by a middle dot as the facts line's are. */
    /* The link names the dependent and its version that depends: the page it opens. */
    .dependent-version {
      font-size: 0.875em;
    }
    /* The relations after the version, apart by the line's middle dot, which no wrapped line starts with (.dot-separated). */
    .relations {
      margin-inline-start: calc(var(--quader-space-3) - var(--quader-dot));
      vertical-align: baseline;
    }
    /* A relation's words stay on one line; its mark may go to the next one where the line is narrow (390 px), never past the edge. */
    .relation-text,
    .relation .badge,
    .relation .unread {
      white-space: nowrap;
    }
    /* The mark of a range that does not hold the version or cannot be read, a little apart from the range it judges. */
    .relation .badge,
    .relation .unread {
      margin-inline-start: var(--quader-space-1);
    }
    .relation .unread {
      font-style: italic;
    }
    .dependent-malware {
      margin-inline-start: var(--quader-space-2);
    }
    .dependency-none,
    .used-by-more {
      margin: var(--quader-space-1) 0 0;
    }
    .dependency-none {
      color: var(--quader-text-muted);
    }
    /* Alone, the sentence keeps no room of its own above it: the heading's gives it, also in the grid of the tab Details, where the
       margin no longer collapses into the heading's. */
    .dependency-none:first-child {
      margin-block-start: 0;
    }
  `,
})
export class UsedBy {
  private readonly api = inject(PackageReads);
  /** The dependents carry their malware state in the main installation's web (R-MAL-039); the Bastion's are W-36's P8. */
  protected readonly marks = inject(MalwareSignaturesStore).available;

  readonly packageId = input.required<string>();
  /** The version on the page: the marks say whether each range holds it, and the section reads again when the head switches it. */
  readonly version = input.required<string>();
  /** The package's normalized name: the filter of the package list, and the name a relation that asks for it needs not repeat. */
  readonly name = input.required<string>();
  readonly format = input.required<string>();
  /** The project of the page: the links stay in it, and its package list shows the dependents past the bound. */
  readonly project = input.required<string>();

  protected readonly dependents = resource({
    params: () => ({ id: this.packageId(), version: this.version() }),
    loader: ({ params }) => this.api.dependents(params.id, params.version),
  });
  protected readonly answer = computed(() => valueOf(this.dependents));
  protected readonly failure = failureOf(this.dependents);
  protected readonly listLink = computed(() => ['/projects', this.project(), 'packages']);
  protected readonly listQuery = computed(() => ({
    format: this.format(),
    dependsOn: this.name(),
  }));
  protected readonly noneWhole = $localize`:@@pkg.used-by.none-whole:No package the installation holds depends on it.`;
  protected readonly noneReadable = $localize`:@@pkg.used-by.none-readable:No package you may read depends on it.`;

  constructor() {
    // Packages are published and cached while the page is open: the section reads again in place (R-UI-213).
    live({
      reload: async () => {
        const id = this.packageId();
        const version = this.version();
        if (this.dependents.hasValue())
          await refreshResource(this.dependents, () => this.api.dependents(id, version));
      },
      every: () => LIVE_IDLE_MS,
    });
  }

  protected relations(p: PackageDependent): RelationLine[] {
    return relationsOf(p, this.name(), this.version());
  }

  protected link(p: PackageDependent): string[] {
    return versionCommands(this.project(), p.format, p.key, p.version);
  }

  protected moreText(n: number): string {
    const count = new Intl.NumberFormat($localize.locale || 'en-US').format(n);
    return $localize`:@@pkg.used-by.more:and ${count}:count:\u00a0more.`;
  }
}
