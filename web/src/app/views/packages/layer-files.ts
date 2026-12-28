import { ChangeDetectionStrategy, Component, ElementRef, computed, effect, inject, input, signal, untracked, viewChild } from '@angular/core';
import { DecimalPipe } from '@angular/common';
import type { PackageFileEntry, PackageVersionLayerFiles } from '../../api/packages-api';
import { PackageReads } from '../../api/package-reads';
import { LIVE_IDLE_MS, live } from '../../core/live-refresh';
import { formatSize } from '../../features/packages/format-size';
import { ErrorNotice } from '../../shared/error-notice';
import { PagedResource } from '../../shared/paged-resource';
import { Busy } from '../../shared/ui/busy';
import { DataTable, TableColumn } from '../../shared/ui/data-table';
import { Loading } from '../../shared/ui/loading';
import { NoValue } from '../../shared/ui/no-value';
import { fileKindText } from './deb-contents';
import { heldReason } from './image-facts';

/** The files the list shows at first and adds per **Show more** (R-UI-215). */
export const LAYER_FILES_PAGE = 100;

/** Whether a layer's media type says that it is a tar without compression, the only layer whose files Quader lists (R-OCI-041, H-5187). */
export function listsFiles(mediaType: string): boolean {
  return /\.tar$/i.test(mediaType);
}

/**
 * The files in one layer of an image or a model (formats/oci.md R-OCI-041, Q-OCI-21020), below the table that names its layers: path,
 * size, a link's target, in the tar's order. The server reads the stored layer a page at a time, so the total is not known before the
 * list ends; the list grows the page by **Show more** (R-UI-215). A path the tar writes twice stands once, with what it wrote last. A
 * layer that is held is asked again while the page is seen (R-UI-213); a stored layer never changes.
 */
@Component({
  selector: 'quader-layer-files',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [Busy, DataTable, DecimalPipe, ErrorNotice, Loading, NoValue],
  template: `
    <h3 #head tabindex="-1">{{ heading() }}</h3>
    @if (missing()) {
      <p class="note" role="status" i18n="@@pkg.layer-files.missing">This layer is not stored in a repository you may read, so its files are not listed.</p>
    } @else if (list.error(); as e) {
      <quader-error-notice [error]="e" (retry)="list.more()" />
    } @else if (!list.loaded()) {
      <quader-loading i18n="@@pkg.layer-files.loading">Reading the files of the layer.</quader-loading>
    } @else if (note(); as n) {
      <p class="note" role="status">{{ n }}</p>
    }
    @if (list.items().length > 0) {
      <p class="note" role="status">
        @if (list.hasMore()) {
          <ng-container i18n="@@pkg.layer-files.first">{list.items().length, plural, =1 {The first file} other {The first {{ list.items().length | number }}&nbsp;files}}</ng-container>
        } @else {
          <ng-container i18n="@@pkg.layer-files.count">{list.items().length, plural, =1 {1&nbsp;file} other {{{ list.items().length | number }}&nbsp;files}}</ng-container>
        }
      </p>
      <quader-data-table [caption]="heading()" [columns]="columns" [empty]="false" data-testid="layer-files">
        @for (f of list.items(); track f.path) {
          <tr>
            <th scope="row" class="path">
              <code translate="no">{{ f.path }}</code>
              @if (kindText(f); as k) {
                <span class="secondary">{{ k }}</span>
              }
            </th>
            <td class="num nowrap">
              @if (f.size !== undefined) {
                <span [attr.title]="f.size + ' B'">{{ size(f.size) }}</span>
              } @else {
                <quader-no-value />
              }
            </td>
          </tr>
        }
      </quader-data-table>
    }
    @if (list.hasMore()) {
      <p class="more">
        <button class="btn btn-default" type="button" [disabled]="list.loading()" [quaderBusy]="list.loading()" (click)="list.more()" i18n="@@pkg.layer-files.more">Show more</button>
      </p>
    } @else if (answer()?.complete === false) {
      <p class="note" data-testid="layer-files-broken" i18n="@@pkg.layer-files.broken">The list ends here: Quader cannot read the rest of this layer's tar archive.</p>
    }
  `,
  styles: `
    :host {
      display: block;
      margin-block-start: var(--quader-space-5);
    }
    /* Below the heading of the image's or the model's table, which it belongs to. */
    h3 {
      margin-block: 0 var(--quader-space-2);
      font-size: var(--quader-text-size);
      font-weight: 600;
      overflow-wrap: anywhere;
    }
    .note {
      margin: 0 0 var(--quader-space-3);
      color: var(--quader-text-muted);
    }
    /* A path is no name of a row to stand out in bold: a column of bold paths of one folder reads as a block. */
    .path code {
      font-weight: 400;
      overflow-wrap: anywhere;
    }
    .path .secondary {
      display: block;
    }
    .more {
      margin-block: var(--quader-space-3) 0;
    }
  `,
})
export class LayerFiles {
  private readonly api = inject(PackageReads);
  private readonly head = viewChild.required<ElementRef<HTMLElement>>('head');

  readonly packageId = input.required<string>();
  readonly version = input.required<string>();
  /** The layer's digest, by which the server is asked; the page names the layer by `name` (R-UI-283). */
  readonly digest = input.required<string>();
  /** The layer as its row names it: its path, its role or "Layer 2", with the platform where the image has several. */
  readonly name = input.required<string>();

  protected readonly heading = computed(() => $localize`:@@pkg.layer-files.heading:Files in ${this.name()}:layer:`);
  protected readonly list = new PagedResource<PackageFileEntry>((f) => f.path, LAYER_FILES_PAGE);
  /** The last page that answered: the layer's state, and whether the list ends before the tar does. */
  protected readonly answer = signal<PackageVersionLayerFiles | null>(null);
  protected readonly missing = computed(() => this.list.error()?.status === 404);
  protected readonly note = computed((): string | null => {
    const a = this.answer();
    if (a?.state === 'not_a_tar') return $localize`:@@pkg.layer-files.no-tar:This layer is not an uncompressed tar archive, so its files are not listed.`;
    if (a?.state === 'held') return heldReason({ contentHeld: { code: a.code } });
    return this.list.items().length === 0 && !this.list.hasMore() && a?.complete !== false
      ? $localize`:@@pkg.layer-files.none:This layer holds no files.`
      : null;
  });
  protected readonly columns: readonly TableColumn[] = [
    { id: 'path', label: $localize`:@@deb.files.path:Path`, prefer: true, width: '16rem', stackLabel: false },
    { id: 'size', label: $localize`:@@deb.files.size:Size`, numeric: true, width: '6rem' },
  ];
  protected readonly size = formatSize;
  protected readonly kindText = fileKindText;

  constructor() {
    effect(() => {
      const [id, version, digest] = [this.packageId(), this.version(), this.digest()];
      const head = this.head().nativeElement;
      untracked(() => {
        this.answer.set(null);
        void this.list.start(async (cursor, limit) => {
          const page = await this.api.layerFiles(id, version, digest, { limit, ...(cursor === null ? {} : { cursor }) });
          // An answer for the layer shown before is dropped, as the list drops its rows.
          if (untracked(this.digest) === digest) this.answer.set(page);
          return page;
        });
        // The list stands below a table that may be longer than the screen: the person's press leads there.
        head.focus();
      });
    });
    live({ reload: () => this.list.refresh(), every: () => LIVE_IDLE_MS, when: () => this.answer()?.state === 'held' });
  }
}
