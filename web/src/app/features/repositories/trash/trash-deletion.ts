import { Component, computed, effect, inject, input, resource, untracked } from '@angular/core';
import { RouterLink } from '@angular/router';
import { repoRef } from '../../../api/repositories-api';
import { TrashApi, TrashEntry, TrashOperation } from '../../../api/trash-api';
import { Breadcrumbs } from '../../../core/breadcrumbs';
import { LIVE_SLOW_MS, live } from '../../../core/live-refresh';
import { fileWords, fileTitle } from '../../../shared/blob-name';
import { ErrorNotice } from '../../../shared/error-notice';
import { PagedResource, failureOf, valueOf } from '../../../shared/paged-resource';
import { DataTable, TableColumn } from '../../../shared/ui/data-table';
import { HashDetails, HashFact, fileNameFact, realNameOf } from '../../../shared/ui/hash-details';
import { Loading } from '../../../shared/ui/loading';
import { PageHeader } from '../../../shared/ui/page-header';
import { formatSize } from '../../packages/format-size';
import { deletionName, entryHashes, entryName } from './trash-model';

/**
 * The files of one deletion, `/projects/<project>/repositories/<key>/trash/<id>` (api-and-ui.md R-UI-014, Q-UI-2091): the trash can's row
 * shows the first eight of them and links here with the count of the rest. Every file by its path below what was deleted, its size and
 * its checksum behind a button (R-UI-283), a page at a time with **Load more**; the list grows the page (R-UI-215) and reads itself again
 * while it is seen (R-UI-213), so a deletion restored or removed meanwhile says it is gone. The heading names the deletion as its row
 * does, and so does the trail's last step.
 */
@Component({
  selector: 'quader-trash-deletion',
  imports: [DataTable, ErrorNotice, HashDetails, Loading, PageHeader, RouterLink],
  template: `
    @let op = current();
    @if (failure(); as f) {
      <quader-error-notice [error]="f" (retry)="failure.retry()" />
    } @else if (op === undefined) {
      <quader-loading i18n="@@trash.deletion.loading">Loading the deletion.</quader-loading>
    } @else if (op === null) {
      <quader-page-header i18n-heading="@@trash.deletion.gone.heading" heading="Not in the trash can" />
      <p data-testid="trash-deletion-gone">
        <ng-container i18n="@@trash.deletion.gone"
          >This deletion is no longer in the trash can: it was restored or deleted permanently.</ng-container
        >
        &ngsp;<a [routerLink]="['..']" i18n="@@trash.deletion.back">Back to the trash can</a>
      </p>
    } @else {
      <quader-page-header [heading]="name(op)" [name]="true" [description]="description()" />
      <quader-data-table
        [caption]="caption()"
        [columns]="columns"
        [loaded]="files.loaded()"
        [loading]="files.loading()"
        loadingText="Loading the files."
        i18n-loadingText="@@trash.details.loading"
        [error]="files.error()"
        [empty]="files.loaded() && files.items().length === 0"
        emptyText="This deletion holds no file any more."
        i18n-emptyText="@@trash.deletion.empty"
        [hasMore]="files.hasMore()"
        (more)="files.more()"
        (retry)="files.reload()"
        data-testid="trash-deletion-files"
      >
        @for (e of files.items(); track e.id) {
          <tr data-testid="trash-deletion-file">
            <th scope="row" class="file-name wrap-name" translate="no">{{ entry(op, e.path, e.label, e.committedAt ?? e.revisedAt) }}</th>
            <td class="num">{{ size(e.size) }}</td>
            <td class="end">
              <quader-hash-details [hashes]="hashes(op, e)" [label]="checksumsLabel(e)" />
            </td>
          </tr>
        }
      </quader-data-table>
    }
  `,
  styles: `
    .file-name {
      overflow-wrap: anywhere;
    }
  `,
})
export class TrashDeletion {
  private readonly api = inject(TrashApi);
  private readonly breadcrumbs = inject(Breadcrumbs);

  /** Route parameters, bound by the router's component input binding. */
  readonly project = input.required<string>();
  readonly key = input.required<string>();
  readonly operation = input.required<string>();

  protected readonly name = deletionName;
  protected readonly entry = entryName;
  protected readonly size = formatSize;

  private readonly ref = computed(() => repoRef(this.project(), this.key()));
  /** The deletion: undefined while it loads, null where it is gone or not the caller's to see. */
  protected readonly deletion = resource({
    params: () => ({ repository: this.ref(), id: this.operation() }),
    loader: ({ params }) => this.api.deletion(params.repository, params.id),
  });
  protected readonly files = new PagedResource<TrashEntry>((e) => String(e.id));
  protected readonly current = computed(() => valueOf(this.deletion));
  protected readonly failure = failureOf(this.deletion);

  protected readonly columns: readonly TableColumn[] = [
    { id: 'name', label: $localize`:@@trash.deletion.col.file:File`, prefer: true },
    { id: 'size', label: $localize`:@@trash.col.size:Size`, numeric: true },
    { id: 'checksums', label: $localize`:@@trash.deletion.col.checksums:Checksums`, hideLabel: true, end: true },
  ];

  protected readonly caption = computed(() => {
    const op = valueOf(this.deletion);
    return op ? $localize`:@@trash.details.files:Files of ${deletionName(op)}:name:` : '';
  });

  protected readonly description = computed(() => {
    const op = valueOf(this.deletion);
    const key = this.key();
    if (!op) return '';
    return op.items === 1
      ? $localize`:@@trash.deletion.description-one:The file this deletion holds in the trash can of ${key}:key:.`
      : $localize`:@@trash.deletion.description:The ${op.items}:count:\u00a0files this deletion holds in the trash can of ${key}:key:.`;
  });

  constructor() {
    effect(() => {
      const id = this.operation();
      untracked(() => void this.files.start(this.api.files(id)));
    });
    // The trail's last step names the deletion, not its id.
    effect(() => {
      const op = valueOf(this.deletion);
      if (op) untracked(() => this.breadcrumbs.name(op.id, deletionName(op)));
    });
    live({
      reload: async () => {
        this.deletion.reload();
        await this.files.refresh();
      },
      every: () => LIVE_SLOW_MS,
    });
  }

  protected checksumsLabel(e: TrashEntry): string {
    if (e.label) return realNameOf(fileTitle(e.path, e.label));
    return $localize`:@@trash.details.checksums:Checksums of ${fileWords(e.path)}:name:`;
  }

  protected hashes(op: TrashOperation, e: TrashEntry): readonly HashFact[] {
    return [
      ...(e.label ? [fileNameFact(e.path)] : []),
      {
        label: 'SHA-256',
        value: e.sha256,
        copyLabel: $localize`:@@trash.details.copy-sha256:Copy SHA-256`,
      },
      ...entryHashes(op, e.path),
    ];
  }
}
