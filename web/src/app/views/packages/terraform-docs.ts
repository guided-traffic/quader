import { Component, computed, inject, input, resource, signal } from '@angular/core';
import { DecimalPipe } from '@angular/common';
import { RouterLink } from '@angular/router';
import { live, refreshResource, slowingWhile } from '../../core/live-refresh';
import { PackageReadme, TerraformProviderDocPage } from '../../api/packages-api';
import { PackageReads } from '../../api/package-reads';
import { ErrorNotice } from '../../shared/error-notice';
import { failureOf, valueOf } from '../../shared/paged-resource';
import { Loading } from '../../shared/ui/loading';
import { TimePipe } from '../../shared/time-pipe';
import { PackageReadmeView } from './package-readme';
import { FILTER_MIN_PAGES, docParam, entryLabel, filterGroups, kindLabel, parseDocParam } from './terraform-docs-model';
import { formatCount } from '../../shared/format-count';
import { Count, CountPill } from '../../shared/ui/figure';

/**
 * The Documentation tab of a Terraform provider version (R-TF-023): the index of its pages, or one page. The index is the answer of
 * `getTerraformProviderDocs`: the overview first, then the guides, resources, data sources and the other kinds, each grouped by its
 * subcategory; it grows the page and never scrolls by itself (R-UI-215), and a filter by name narrows it when it is long. A page is one
 * call of `getTerraformProviderDocPage`, addressed by the query parameter `doc` (`<kind>/<slug>`), so a link, a reload and the back
 * button open it again; a `doc` that names no page shows the index. The HTML of a page is bound the way the README is.
 *
 * A remote's set fetched in part (R-TF-024) says how many of the upstream's pages it holds, and the index reads itself again while it
 * grows (R-UI-213); a registry set names the licence the upstream gives for its source (Q-TF-95).
 */
@Component({
  selector: 'quader-terraform-docs',
  imports: [CountPill, DecimalPipe, ErrorNotice, Loading, PackageReadmeView, RouterLink, TimePipe],
  templateUrl: './terraform-docs.html',
  styleUrl: './terraform-docs.scss',
})
export class TerraformDocs {
  private readonly api = inject(PackageReads);

  readonly packageId = input.required<string>();
  readonly version = input.required<string>();
  /** The open page, `<kind>/<slug>`; absent for the index. */
  readonly doc = input<string | undefined>();
  /** The version is held by more than one repository: the source line names the one the documentation was read from. */
  readonly severalRepositories = input(false);

  protected readonly kindLabel = kindLabel;
  protected readonly entryLabel = entryLabel;
  protected readonly docParam = docParam;
  /** The overview is the page `index.md`, the slug `index` (R-TF-023). */
  protected readonly overviewDoc = docParam('overview', 'index');

  protected readonly index = resource({
    params: () => ({ id: this.packageId(), version: this.version() }),
    loader: ({ params }) => this.api.providerDocs(params.id, params.version),
  });
  protected readonly indexValue = computed(() => valueOf(this.index) ?? null);
  /** The index's failure, kept while its notice reads it again (R-UI-216). */
  protected readonly indexFailure = failureOf(this.index);
  /** The set holds fewer pages than its source lists: a remote's fetch that runs or stopped (R-TF-024). */
  protected readonly partial = computed(() => {
    const idx = this.indexValue();
    return !!idx && idx.pages < idx.listed;
  });
  /** A set in part that may still grow: its fetch has not stopped (R-TF-024, Q-TF-118). */
  protected readonly growing = computed(() => this.partial() && !this.indexValue()?.fetchStopped);

  constructor() {
    // While a remote's set grows, the index reads itself again, fast at first and slower the longer it lasts, and at once when the
    // index is shown again after a page; a complete set, and one whose fetch stopped, is never read again by itself, a page opened and
    // closed included (R-UI-213, Q-TF-118).
    const cadence = slowingWhile(() => this.growing());
    live({
      reload: () => refreshResource(this.index, () => this.api.providerDocs(this.packageId(), this.version())),
      every: () => (this.growing() ? cadence() : null),
      when: () => !(this.growing() && this.open()),
    });
  }

  /** The page the address names, once the index holds it. */
  protected readonly open = computed(() => {
    const want = parseDocParam(this.doc());
    const idx = this.indexValue();
    if (!want || !idx) return null;
    const group = idx.groups.find((g) => g.kind === want.kind);
    const held = group?.subcategories.some((s) => s.entries.some((e) => e.slug === want.slug));
    return held ? want : null;
  });

  protected readonly page = resource({
    params: () => {
      const o = this.open();
      return o ? { id: this.packageId(), version: this.version(), kind: o.kind, slug: o.slug } : undefined;
    },
    loader: ({ params }) => this.api.providerDocPage(params.id, params.version, params.kind, params.slug),
  });
  protected readonly pageValue = computed(() => valueOf(this.page) ?? null);
  protected readonly pageFailure = failureOf(this.page);

  /** The filter of the index; it narrows the list as one types, on this page only. */
  protected readonly filter = signal('');
  protected readonly filterShown = computed(() => (this.indexValue()?.pages ?? 0) >= FILTER_MIN_PAGES);
  protected readonly groups = computed(() => filterGroups(this.indexValue()?.groups ?? [], this.filter()));

  /** The page as the README component draws it: sanitized HTML with its notes. */
  protected asReadme(p: TerraformProviderDocPage): PackageReadme {
    return { contentType: 'text/markdown', html: p.html, truncated: p.truncated, externalImagesBlocked: p.externalImagesBlocked };
  }

  /**
   * Whether the rendered page opens with a heading of its own, as tfplugindocs writes every page ("# inventory_item (Resource)" and
   * the description below it): then the header repeats neither.
   */
  protected opensWithHeading(p: TerraformProviderDocPage): boolean {
    return /^\s*<h[12][\s>]/i.test(p.html);
  }

  /** The heading of a page: the name a configuration writes, else its title. */
  protected pageHeading(p: TerraformProviderDocPage): string {
    return p.name || p.title || p.slug;
  }

  /** What the number beside a kind counts: its pages, or those the filter finds (R-UI-300). */
  protected pagesCount(n: number): Count {
    if (this.filter().trim() !== '') {
      return { value: n, tip: n === 1 ? $localize`:@@tfdocs.count-found-one:1\u00a0page matches the filter` : $localize`:@@tfdocs.count-found:${formatCount(n)}:count:\u00a0pages match the filter` };
    }
    return { value: n, tip: n === 1 ? $localize`:@@tfdocs.count-one:1\u00a0page of this kind` : $localize`:@@tfdocs.count:${formatCount(n)}:count:\u00a0pages of this kind` };
  }
}
