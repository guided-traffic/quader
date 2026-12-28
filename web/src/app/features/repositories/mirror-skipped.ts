import { ChangeDetectionStrategy, Component, ElementRef, computed, effect, inject, input, untracked } from '@angular/core';
import { MirrorSkippedVersion, RepositoriesApi } from '../../api/repositories-api';
import { LIVE_SLOW_MS, live } from '../../core/live-refresh';
import { commitTagFact, commitTagName, commitTagsOf, isCommitTag } from '../../shared/commit-tag';
import { PagedResource } from '../../shared/paged-resource';
import { TechnicalDetails } from '../../shared/technical-details';
import { DataTable, TableColumn } from '../../shared/ui/data-table';
import { HashDetails, HashFact } from '../../shared/ui/hash-details';

/** The versions read at first and by **Load more**. */
export const MIRROR_SKIPPED_PAGE = 20;
/** The list is read again this often while a pass runs, as the status is (R-UI-213). */
const ACTIVE_MS = 5_000;

/** Why a mirror left a version out, in a sentence of the screen (R-UI-214); the format's own sentence is a technical detail. */
export function skippedReason(reason: MirrorSkippedVersion['reason']): string {
  switch (reason) {
    case 'docker_schema1':
      return $localize`:@@mirror.skipped.schema1:The image is in Docker's old manifest format (schema 1), which Quader does not store.`;
    case 'foreign_layer':
      return $localize`:@@mirror.skipped.foreign-layer:A layer of the image lies outside the registry, so Quader cannot store the whole image.`;
    case 'not_accepted':
      return $localize`:@@mirror.skipped.not-accepted:The upstream's manifest is not one that Quader accepts.`;
  }
}

/** A version left out as its row shows it: an image's tag that is a commit's hash is a detail of the row (R-UI-283). */
interface SkippedRow {
  readonly key: string;
  readonly name: string;
  readonly version: string;
  readonly hashes: readonly HashFact[];
  readonly hashesLabel: string;
  readonly why: string;
  readonly detail: string;
}

function rowOf(v: MirrorSkippedVersion): SkippedRow {
  const commit = isCommitTag(v.version);
  return {
    key: keyOf(v),
    name: v.name,
    version: commit ? commitTagName() : v.version,
    hashes: commit ? [commitTagFact(v.version)] : [],
    hashesLabel: commitTagsOf(v.name),
    why: skippedReason(v.reason),
    detail: v.detail,
  };
}

const keyOf = (v: MirrorSkippedVersion): string => `${v.name}\n${v.version}`;

/**
 * The versions a mirror's passes left out because the upstream's artifact cannot be stored (repositories-and-proxy.md R-REPO-056,
 * Q-REPO-69110): each with its package, its version and why, the format's own sentence folded under it. It stands under the mirror's
 * status beside the failed packages, while the status counts one, for whom the status is shown to. While it is seen it reads itself
 * again in place, every few seconds while a pass runs (R-UI-213).
 */
@Component({
  selector: 'quader-mirror-skipped',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [DataTable, HashDetails, TechnicalDetails],
  template: `
    <h3 class="heading" id="mirror-skipped-heading" tabindex="-1" i18n="@@mirror.skipped.heading">Versions left out</h3>
    <p class="hint" i18n="@@mirror.skipped.intro">Quader cannot store these versions. A pass checks them again when it reads the package.</p>
    <quader-data-table
      [caption]="caption"
      [columns]="columns"
      [loaded]="list.loaded()"
      [loading]="list.loading()"
      loadingText="Loading the versions left out."
      i18n-loadingText="@@mirror.skipped.loading"
      [error]="list.error()"
      [empty]="list.loaded() && rows().length === 0"
      [emptyText]="emptyText"
      [hasMore]="list.hasMore()"
      (more)="list.more()"
      (retry)="load()"
      data-testid="mirror-skipped"
    >
      @for (r of rows(); track r.key) {
        <tr>
          <th scope="row" class="wrap-name" translate="no">{{ r.name }}</th>
          <td>
            <span class="version"
              ><span [attr.translate]="r.hashes.length > 0 ? null : 'no'">{{ r.version }}</span
              >@if (r.hashes.length > 0) {<quader-hash-details [hashes]="r.hashes" [label]="r.hashesLabel" />}</span
            >
          </td>
          <td>
            {{ r.why }}
            <quader-technical-details [text]="r.detail" />
          </td>
        </tr>
      }
    </quader-data-table>
  `,
  styles: `
    :host {
      display: block;
    }
    .heading {
      margin-block: var(--quader-space-4) var(--quader-space-2);
      font: var(--quader-type-title-small);
    }
    .heading:focus {
      outline: none;
    }
    .hint {
      margin-block: 0 var(--quader-space-2);
    }
    .version {
      overflow-wrap: anywhere;
    }
    /* The button follows the tag on its line (R-UI-175). */
    .version quader-hash-details {
      margin-inline-start: var(--quader-space-1);
    }
  `,
})
export class MirrorSkipped {
  private readonly api = inject(RepositoriesApi);
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef).nativeElement;

  /** The remote repository, `project/key`. */
  readonly key = input.required<string>();
  /** A pass runs: the list is read again every few seconds, else every half minute (R-UI-213). */
  readonly active = input(false);

  protected readonly list = new PagedResource<MirrorSkippedVersion>(keyOf, MIRROR_SKIPPED_PAGE);
  protected readonly rows = computed(() => this.list.items().map(rowOf));
  protected readonly caption = $localize`:@@mirror.skipped.caption:Versions the mirror left out`;
  protected readonly emptyText = $localize`:@@mirror.skipped.none:The mirror leaves no version out now.`;
  protected readonly columns: readonly TableColumn[] = [
    { id: 'package', label: $localize`:@@mirror.skipped.col.package:Package`, width: '12rem' },
    { id: 'version', label: $localize`:@@mirror.skipped.col.version:Version`, width: '10rem' },
    { id: 'why', label: $localize`:@@mirror.skipped.col.why:Why`, prefer: true, width: '16rem' },
  ];

  constructor() {
    effect(() => {
      this.key();
      untracked(() => this.load());
    });
    live({ reload: () => this.list.refresh(), every: () => (this.active() ? ACTIVE_MS : LIVE_SLOW_MS) });
  }

  protected load(): void {
    const key = this.key();
    void this.list.start((cursor, limit) => this.api.mirrorSkipped(key, cursor, limit));
  }

  /** Brings the heading into view and the focus onto it: the status's link to the list. */
  show(): void {
    const heading = this.host.querySelector<HTMLElement>('#mirror-skipped-heading');
    heading?.scrollIntoView({ block: 'start' });
    heading?.focus({ preventScroll: true });
  }
}
