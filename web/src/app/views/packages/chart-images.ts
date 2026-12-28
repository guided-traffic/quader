import { ChangeDetectionStrategy, Component, computed, inject, input, resource } from '@angular/core';
import { RouterLink } from '@angular/router';
import { PackageReads } from '../../api/package-reads';
import type { PackageVersionImage } from '../../api/packages-api';
import { LIVE_IDLE_MS, live, refreshResource } from '../../core/live-refresh';
import { MalwareSignaturesStore } from '../../core/malware-signatures';
import { versionCommands } from '../../features/packages/package-links';
import { commitTagFact, commitTagsOf, isCommitTag } from '../../shared/commit-tag';
import { ErrorNotice } from '../../shared/error-notice';
import { MalwareMark, malwareShown } from '../../shared/malware/malware-mark';
import { failureOf, valueOf } from '../../shared/paged-resource';
import { DataTable, TableColumn } from '../../shared/ui/data-table';
import { HashDetails, HashFact, digestFact } from '../../shared/ui/hash-details';
import { Loading } from '../../shared/ui/loading';
import { NoValue } from '../../shared/ui/no-value';
import { GradeLabel } from '../../shared/vulnerability/grade';
import { gradesShown } from '../../shared/vulnerability/grade-words';
import { SecurityCell, securityColumns } from '../../shared/vulnerability/security-cell';
import type { ChartImages } from './image-facts';

/** An image's reference as a person reads it: the text without what is a hash, its tag, and the hashes for the card (R-UI-283). */
export interface ImageName {
  /** The registry, the repository and the tag as the chart writes them, without a digest and without a tag that is a commit's hash. */
  readonly text: string;
  /** The tag the reference names, '' for none. */
  readonly tag: string;
  readonly hashes: readonly HashFact[];
}

/** The name of a reference `[host[:port]/]name[:tag][@digest]`: a digest and a commit tag are its details, each with its copy action. */
export function imageName(reference: string): ImageName {
  const at = reference.indexOf('@');
  const named = at < 0 ? reference : reference.slice(0, at);
  const digest = at < 0 ? '' : reference.slice(at + 1);
  const colon = named.lastIndexOf(':');
  const tag = colon > named.lastIndexOf('/') ? named.slice(colon + 1) : '';
  const commit = isCommitTag(tag);
  return {
    text: commit ? named.slice(0, colon) : named,
    tag,
    hashes: [...(digest === '' ? [] : [digestFact(digest)]), ...(commit ? [commitTagFact(tag)] : [])],
  };
}

/** A line of the block: an image the chart names, with the version held here where there is one the reader may open. */
export interface ImageLine extends ImageName {
  /** The chart's own name for the image, '' where it gives none or repeats the reference. */
  readonly own: string;
  readonly held: PackageVersionImage['held'] | null;
  /** The tag the image is held under where the reference names another or none: a digest decides, whatever its tag says. */
  readonly heldTag: string;
}

/** The lines of the block in the annotation's order; `answer` is the read of the held versions, null before it and where none is asked. */
export function imageLines(images: ChartImages['list'], answer: readonly PackageVersionImage[] | null): ImageLine[] {
  const heldOf = new Map((answer ?? []).map((i) => [i.image, i.held ?? null]));
  return images.map((i) => {
    const name = imageName(i.image);
    const held = heldOf.get(i.image) ?? null;
    const heldTag = held && held.version !== name.tag && !isCommitTag(held.version) ? held.version : '';
    return { ...name, own: i.name === i.image ? '' : i.name, held, heldTag };
  });
}

/**
 * The images a Helm chart names (formats/helm.md R-HELM-021, R-HELM-022, formats/oci.md R-OCI-060, Q-HELM-11660), whichever format stores
 * the chart: where the installation holds at least one the reader may open, a table of them, each a link to its version's page with the
 * repository that holds it, its grade and its malware scan; else the references as text and one sentence that says so. An image nobody
 * holds and one the reader may not read look the same. A digest is a detail behind the button of an image's hashes (R-UI-283). The whole
 * list grows the page (R-UI-215) and reads itself again while it is seen (R-UI-213). A Bastion, whose catalogue holds no such read, shows
 * the references alone (`resolve` false).
 */
@Component({
  selector: 'quader-chart-images',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [DataTable, ErrorNotice, GradeLabel, HashDetails, Loading, MalwareMark, NoValue, RouterLink, SecurityCell],
  template: `
    @if (waiting()) {
      <quader-loading i18n="@@pkg.chart.images-loading">Loading the images of the chart.</quader-loading>
    } @else if (anyHeld()) {
      <quader-data-table [caption]="caption" [columns]="columns()" [empty]="false" data-testid="chart-images">
        @for (i of lines(); track $index) {
          <tr>
            <th scope="row" class="wrap-name">
              <span class="image-line">
                @if (i.held; as h) {
                  <a [routerLink]="link(h)" translate="no">{{ i.text }}</a>
                } @else {
                  <span class="not-held" translate="no">{{ i.text }}</span>
                }
                @if (i.hashes.length > 0) {
                  <quader-hash-details class="details" [hashes]="i.hashes" [label]="hashesOf(i)" />
                }
              </span>
              @if (i.own !== '') {
                <span class="secondary block" translate="no">{{ i.own }}</span>
              }
            </th>
            <td>
              @if (i.held; as h) {
                <span translate="no">{{ h.repository }}</span>
                @if (i.heldTag !== '') {
                  <span class="secondary block" i18n="@@pkg.chart.images-held-tag">under the tag <span translate="no">{{ i.heldTag }}</span></span>
                }
              } @else {
                <quader-no-value />
              }
            </td>
            @if (graded()) {
              <td>
                @if (i.held?.vulnerabilityGrade; as g) {
                  <quader-grade [grade]="g" [image]="true" format="oci" />
                } @else {
                  <quader-no-value />
                }
              </td>
            }
            @if (scanned()) {
              <td>
                @if (i.held?.malware; as m) {
                  <quader-malware-mark [malware]="m" kind="version" [image]="true" />
                } @else {
                  <quader-no-value />
                }
              </td>
            }
            @if (graded() && scanned()) {
              <td>
                @if (i.held; as h) {
                  <quader-security-cell [grade]="h.vulnerabilityGrade ?? null" [malware]="h.malware" kind="version" [image]="true" format="oci" />
                } @else {
                  <quader-no-value />
                }
              </td>
            }
          </tr>
        }
      </quader-data-table>
    } @else {
      <ul class="names" data-testid="chart-images">
        @for (i of lines(); track $index) {
          <li>
            <code translate="no">{{ i.text }}</code>
            @if (i.hashes.length > 0) {
              &ngsp;<quader-hash-details [hashes]="i.hashes" [label]="hashesOf(i)" />
            }
            @if (i.own !== '') {
              &ngsp;<span class="own" translate="no">{{ i.own }}</span>
            }
          </li>
        }
      </ul>
      @if (failure(); as f) {
        <quader-error-notice [error]="f" (retry)="failure.retry()" />
      } @else if (answer()) {
        <p class="none" data-testid="chart-images-none" i18n="@@pkg.chart.images-none">No repository you may read holds one of these images.</p>
      }
    }
  `,
  styles: `
    :host {
      display: block;
    }
    .names {
      margin: 0;
      padding-inline-start: var(--quader-space-5);
    }
    /* A reference longer than the line breaks inside itself and keeps its bullet on its first line, which an inline-block code moves to
       its last. */
    .names code {
      display: inline;
      overflow-wrap: anywhere;
    }
    .own,
    .none {
      color: var(--quader-text-muted);
    }
    .none {
      margin: var(--quader-space-1) 0 0;
    }
    .not-held {
      font-weight: 400;
    }
    /* The details button stands beside its name, never alone on a line of its own (R-UI-175); not .name-line, a global class whose
       items wrap. */
    .image-line {
      display: flex;
      align-items: flex-start;
      gap: var(--quader-space-1);
    }
    .image-line .details {
      flex-shrink: 0;
    }
    .image-line a,
    .not-held {
      min-inline-size: 0;
      overflow-wrap: anywhere;
    }
  `,
})
export class ChartImagesBlock {
  private readonly api = inject(PackageReads);
  private readonly signatures = inject(MalwareSignaturesStore);

  readonly images = input.required<ChartImages['list']>();
  readonly packageId = input.required<string>();
  readonly version = input.required<string>();
  /** Whether the application resolves the images: the main installation's web, not a Bastion's. */
  readonly resolve = input.required<boolean>();

  protected readonly held = resource({
    params: () => (this.resolve() ? { id: this.packageId(), version: this.version() } : undefined),
    loader: ({ params }) => this.api.images(params.id, params.version),
  });
  protected readonly answer = computed(() => valueOf(this.held) ?? null);
  protected readonly failure = failureOf(this.held);
  protected readonly waiting = computed(() => this.resolve() && !this.answer() && !this.failure());
  protected readonly lines = computed(() => imageLines(this.images(), this.answer()?.items ?? null));
  private readonly found = computed(() => this.lines().flatMap((l) => l.held ?? []));
  protected readonly anyHeld = computed(() => this.found().length > 0);
  protected readonly graded = computed(() => gradesShown(this.found()));
  protected readonly scanned = computed(() => malwareShown(this.signatures, this.found()));

  protected readonly caption = $localize`:@@pkg.chart.images-caption:Images the chart uses`;
  protected readonly columns = computed((): readonly TableColumn[] => [
    { id: 'image', label: $localize`:@@pkg.chart.images-col.image:Image`, prefer: true, width: '14rem' },
    {
      id: 'repository',
      label: $localize`:@@pkg.chart.images-col.repository:Repository`,
      help: $localize`:@@pkg.chart.images-col.repository-help:The repository here that holds the image. A dash where no repository you may read holds it.`,
    },
    ...(securityColumns('version', this.graded(), this.scanned(), 'vulnerabilities', false) as TableColumn[]),
  ]);

  constructor() {
    // Images are pushed, cached and scanned while the page is open: the block reads again in place (R-UI-213).
    live({
      reload: async () => {
        const id = this.packageId();
        const version = this.version();
        if (this.held.hasValue()) await refreshResource(this.held, () => this.api.images(id, version));
      },
      every: () => LIVE_IDLE_MS,
    });
  }

  /** The held version's page in the project of the repository that holds it. */
  protected link(h: NonNullable<ImageLine['held']>): string[] {
    return versionCommands(h.repository.slice(0, h.repository.indexOf('/')), h.format, h.key, h.version);
  }

  /** The label of the button that opens an image's hashes: its digest's, or its commit tag's where the reference has no digest. */
  protected hashesOf({ text: name, tag, hashes }: ImageName): string {
    if (hashes.length === 1 && isCommitTag(tag)) return commitTagsOf(name);
    return $localize`:@@pkg.chart.images-hashes:Digest of ${name}:name:`;
  }
}
