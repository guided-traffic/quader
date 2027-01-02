import { NgComponentOutlet } from '@angular/common';
import { Component, computed, effect, inject, input, signal, untracked } from '@angular/core';
import { FILE_LINK_ACT, FileLinkActInputs } from '../acts';
import { MalwareMark, malwareColumn, malwareShown } from '../../shared/malware/malware-mark';
import { NoValue } from '../../shared/ui/no-value';
import { MalwareSignaturesStore } from '../../core/malware-signatures';
import { RouterLink } from '@angular/router';
import { Child, FileReads } from '../../api/file-reads';
import { filesCommands } from '../../core/project-links';
import { systemClosed } from '../../core/system-clients';
import { LIVE_SLOW_MS, live } from '../../core/live-refresh';
import { CopyButton } from '../../shared/copy-button';
import { PagedResource } from '../../shared/paged-resource';
import { DataTable, TableColumn } from '../../shared/ui/data-table';
import { TimeAgo } from '../../shared/ui/time-ago';
import { formatSize } from '../../features/packages/format-size';
import { ContentShape, contentShapeOf, emptyContentText } from '../repositories/content-shape';
import { iconOf } from '../../features/repositories/content/file-paths';
import { CleanupBadge } from '../packages/cleanup-badge';
import { listLeftOutText } from '../packages/list-left-out';
import { ClientCommandMenu } from '../packages/client-command-menu';
import { fileTitle, isImageFile } from '../../shared/blob-name';
import { folderHashes, folderWords } from '../../shared/folder-names';
import { HashDetails, HashFact, checksumsOf, fileNameFact, realNameOf, sha256Fact } from '../../shared/ui/hash-details';

/** `ui.browser.page_size` (R-UI-010, default 200): how many entries of a folder load at a time. The UI cannot read the setting. */
export const FILES_PAGE = 200;

/**
 * A folder of a repository's files (R-UI-010, R-UI-052, R-UI-223), the view both applications compose: its entries as the shared data
 * table, folders and files by name in the order of their paths, in pages of 200 with **Load more** (R-API-025). A folder's name leads
 * to the folder, a file's name to its page; a file's row has **Download** with the panel of its address and every client's command in a
 * generic repository (R-GENERIC-017) and copies its download address in a package format's raw files, except in a system repository,
 * which answers no client (Q-UI-898). A file a cleanup rule scheduled for deletion, itself or with its version, has the badge of a version's
 * row beside its name, with **Keep** where the page provides it (Q-STOR-798, Q-STOR-803, Q-UI-2143). The filter narrows the entries loaded so far, because the server has no
 * name filter on children (Q-UI-513). The operations on the folder are no part of the view: the page that may act projects them as `[folderActs]` at the end of
 * the toolbar (R-UI-011, Q-UI-512, Q-UI-1458); the Bastion's page projects none.
 *
 * In an unlisted repository a caller who reads it only by its level gets the 404 of every listing (R-GENERIC-018): the view says in a
 * calm sentence what the repository is and that a file opens by its address, instead of an error or an empty list, and shows no filter.
 */
@Component({
  selector: 'quader-folder-view',
  imports: [CleanupBadge, ClientCommandMenu, NgComponentOutlet, TimeAgo, RouterLink, CopyButton, DataTable, HashDetails, MalwareMark, NoValue],
  template: `
    <div class="toolbar files-toolbar" [hidden]="refused()">
      @if (!list.leftOut()) {
        <div class="filter">
          <input
            class="text-input"
            type="search"
            autocomplete="off"
            spellcheck="false"
            i18n-aria-label="@@repo.content.filter-files"
            aria-label="Filter files"
            i18n-placeholder="@@repo.content.filter-files"
            placeholder="Filter files"
            [value]="filter()"
            (input)="filter.set($any($event.target).value)"
          />
          <span class="material-icons" aria-hidden="true">search</span>
        </div>
      }
      <ng-content select="[folderActs]" />
    </div>
    @if (filter() && list.hasMore()) {
      <p class="content-note filter-note" role="note">
        <span i18n="@@files.filter-partial">
          The filter searches the {{ list.items().length }}&nbsp;entries loaded so far. Load more to search the rest.
        </span>
        <!-- The file search finds the name in every file below this folder at once (R-UI-015, Q-UI-513); the Bastion has none. -->
        @if (searchFiles()) {
          &ngsp;<a [routerLink]="['/search']" [queryParams]="searchParams()" i18n="@@files.search-folder">Search every file in this folder</a>
        }
      </p>
    }
    <quader-data-table
      [caption]="caption"
      [columns]="columns()"
      [loaded]="list.loaded() || refused()"
      [loading]="list.loading()"
      loadingText="Loading the files."
      i18n-loadingText="@@files.loading"
      [error]="refused() ? null : list.error()"
      [empty]="refused() || shown().length === 0"
      [emptyText]="emptyText()"
      [hasMore]="list.hasMore()"
      (more)="list.more()"
      (retry)="list.more()"
    >
      @for (c of shown(); track c.path) {
        <tr>
          <th scope="row" class="wrap-name">
            <a class="entry" [routerLink]="entryLink(c)">
              <span class="material-icons entry-icon" aria-hidden="true">{{ icon(c) }}</span>
              <span class="entry-name" translate="no">{{ title(c) }}</span>
            </a>
            <!-- A file its upstream names by a content address is named by what it is built for, its real name a detail (Q-UI-2625); an
                 entry whose name is a hash by what a person knows, the hash a detail: a folder by its revision's time, its package's
                 settings or its commit's branches and tags, an image's file by its tags or its image (Q-UI-143390, Q-UI-158560). -->
            @if (hashNamed(c)) {
              <quader-hash-details [hashes]="ownHash(c)" [label]="checksumsOf(rowName(c))" />
            } @else if (c.label && c.kind === 'file') {
              <quader-hash-details [hashes]="realName(c)" [label]="realNameOf(title(c))" />
            }
            <!-- A cleanup rule scheduled the file, or its version, for deletion (storage.md R-STOR-041, Q-STOR-798, Q-STOR-803), with Keep
                 for whoever may delete it in the repository the mark names (a merged entry's member). -->
            @if (c.cleanup; as mark) {
              <span class="cleanup-mark"
                ><quader-cleanup-badge [cleanup]="mark" [file]="true" [changed]="kept" [compact]="true"
              /></span>
            }
            <!-- The member of a virtual repository's merged folder an entry comes from, a muted line under its name that leads to
                 the member's folder (formats/generic.md R-GENERIC-029, api-and-ui.md Q-UI-2011). -->
            @if (c.resolvedFrom; as member) {
              <span class="from-member" data-testid="from-member" i18n="@@files.from-member">from <a [routerLink]="memberLink(member)" translate="no">{{ member }}</a></span>
            }
          </th>
          <td class="num">
            @if (c.kind === 'file') {
              {{ size(c.size ?? 0) }}
            } @else {
              –
            }
          </td>
          <!-- A file's malware scan in one word, its details on demand (R-UI-255); a folder has none. -->
          @if (malware()) {
            <td>
              @if (c.kind === 'file' && c.malware; as m) {
                <quader-malware-mark [malware]="m" [digest]="c.sha256 ?? null" />
              } @else {
                <quader-no-value />
              }
            </td>
          }
          <td>
            @if (c.modifiedAt; as at) {
              <quader-time-ago [at]="at" absolute="title" />
            } @else {
              –
            }
          </td>
          @if (!closed()) {
            <td class="actions">
              @if (c.kind === 'file' && fileUrl(c); as url) {
                @if (generic()) {
                  <!-- The row's act, where a package's row has its verb: the address and every client's command (R-GENERIC-017). -->
                  <quader-client-command-menu
                    format="generic"
                    [name]="title(c)"
                    version=""
                    [repository]="repository()"
                    [path]="fullPath(c)"
                    [sha256]="c.sha256 ?? null"
                    [address]="url"
                    [verb]="shape().commandVerb"
                  />
                } @else {
                  <quader-copy-button [value]="url" [label]="copyUrlLabel(c)" [quiet]="true" />
                }
                <!-- Share by link, where the page offers it (R-UI-278, views/acts.ts): the Bastion's page offers none. -->
                @if (linkAct?.offered()) {
                  <ng-container *ngComponentOutlet="linkAct!.component; inputs: linkInputs(c)" />
                }
              }
            </td>
          }
        </tr>
      }
    </quader-data-table>
  `,
  styleUrl: '../repositories/repository-lists.scss',
})
export class FolderView {
  private readonly files = inject(FileReads);
  /** Share by link at the end of a file's row, where the page provides it (R-UI-278). */
  protected readonly linkAct = inject(FILE_LINK_ACT, { optional: true });
  protected linkInputs(c: Child): FileLinkActInputs {
    return { repository: this.repository(), path: this.fullPath(c), label: c.label };
  }

  /** The qualified name of the repository. */
  readonly repository = input.required<string>();
  /**
   * The repository's address for downloads by path (its raw files address, R-REPO-002), as the page has it from the server's addresses,
   * the format catalog or the Bastion's own origin; empty while it is not known.
   */
  readonly filesAddress = input<string>('');
  /** The folder shown; '' is the root. */
  readonly path = input<string>('');
  /** The caller may upload here: the empty root says so (the page decides it, Q-UI-512). */
  readonly uploads = input(false);
  /**
   * What the empty root says fills the repository for a caller the toolbar offers no upload (R-UI-144, Q-UI-555): `publisher`,
   * `other` or `none` (a disabled repository, a Bastion's visitor). It offers no button: **Set up client** is the header's, **Upload
   * files** the toolbar's.
   */
  readonly fill = input<'publisher' | 'other' | 'none'>('other');
  /** Changes when the folder changed by something the list did not do itself (a delete job that ended): the list reloads. */
  readonly revision = input(0);
  /** The words of the repository's files: a generic repository's, or a package format's raw files, by its class. */
  readonly shape = input<ContentShape>(contentShapeOf('generic'));
  /** The repository's format: it says which folders are named by a hash (shared/folder-names.ts). */
  readonly format = input('generic');
  /** A generic repository: a file's row offers the clients' commands (R-GENERIC-017). */
  readonly generic = input(false);
  /** The repository is disabled: it answers every download by path 404, so no file's row offers its address (Q-UI-965). */
  readonly disabled = input(false);
  /** The repository is unlisted (R-GENERIC-018): a refused listing is its calm sentence, not an error. */
  readonly unlisted = input(false);
  /**
   * The application has the file search (R-UI-015): the filter's note links to it while the folder has more to load, scoped to this
   * repository and every file below this folder. The Bastion's page has no search.
   */
  readonly searchFiles = input(false);

  protected readonly list = new PagedResource<Child>((c) => c.path, FILES_PAGE);
  protected readonly filter = signal('');

  protected readonly shown = computed(() => {
    const f = this.filter().trim().toLowerCase();
    return f ? this.list.items().filter((c) => c.path.toLowerCase().includes(f) || this.title(c).toLowerCase().includes(f)) : this.list.items();
  });

  protected readonly caption = contentShapeOf('generic').itemsLabel;
  /** The file search for the filter's text in this repository, below this folder (R-UI-015): the tab Files with its chips. */
  protected readonly searchParams = computed(() => {
    const dir = this.path();
    return { q: this.filter().trim() || null, kind: 'file', repository: this.repository(), pathGlob: dir ? `${dir}/**` : null };
  });
  /** The listing was refused as the 404 of a missing path because the caller reads the unlisted repository only by its level. */
  protected readonly refused = computed(() => this.unlisted() && this.list.error()?.status === 404);
  protected readonly emptyText = computed(() => {
    if (this.list.leftOut()) return listLeftOutText('files');
    if (this.refused()) {
      return $localize`:@@files.unlisted:This repository lists no files. A file opens by its address, which its publisher shares.`;
    }
    if (this.filter()) return $localize`:@@repo.content.files-empty-filtered:No file matches the filter.`;
    if (this.path() !== '') return $localize`:@@files.folder-empty:This folder is empty.`;
    if (this.uploads()) return $localize`:@@files.empty-upload:This repository holds no files yet. Upload files here or with your client.`;
    return emptyContentText(this.shape(), this.fill());
  });
  /**
   * The name wraps beside its icon and declares its least (Q-UI-308); the size, the time and the copy button never break and are
   * as wide as their values (Q-UI-563). Their guessed widths kept 120 px empty beside them while a long file name stood in three
   * lines at 1,024 px (2026-11-18).
   */
  private readonly malwareMarks = inject(MalwareSignaturesStore);
  /** The files carry their malware state (R-MAL-039): the column **Malware scan** (R-UI-255); a folder's cell, and a file without a state, show the dash. */
  protected readonly malware = computed(() => malwareShown(this.malwareMarks, this.list.items()));
  protected readonly columns = computed<readonly TableColumn[]>(() => [
    { id: 'name', label: $localize`:@@repo.content.col.name:Name`, width: '12rem' },
    { id: 'size', label: $localize`:@@repo.content.col.size:Size`, numeric: true },
    ...(this.malware() ? [malwareColumn('file')] : []),
    { id: 'modified', label: $localize`:@@repo.content.col.modified:Last change` },
    // A system repository's files and a disabled repository's have no address to copy, so the column would stay empty (Q-UI-898,
    // Q-UI-965).
    ...(this.closed() ? [] : [{ id: 'actions', label: $localize`:@@repo.col.actions:Actions`, hideLabel: true }]),
  ]);
  /**
   * A system repository of the project `upstream` (R-UI-193): every download by path answers 404 to every caller (R-REPO-070,
   * R-REPO-075), so no file's row offers its download address (Q-UI-898).
   */
  protected readonly system = systemClosed(() => this.repository());
  /** No client reaches the files: a system repository that answers no client, or a disabled one. */
  protected readonly closed = computed(() => this.system() || this.disabled());

  constructor() {
    effect(() => {
      const repository = this.repository();
      const path = this.path();
      this.revision();
      untracked(() => {
        this.filter.set('');
        void this.list.start(this.files.children(repository, path, FILES_PAGE), FILES_PAGE);
      });
    });
    // A client's upload or delete changes the folder: its entries shown are read again in place, the filter stays (R-UI-213).
    live({ reload: () => this.list.refresh(), every: () => LIVE_SLOW_MS });
  }

  /** Reads the folder again from its first page, the filter kept: the page's own act changed it (an upload, a new folder). */
  reload(): void {
    void this.list.start(this.files.children(this.repository(), this.path(), FILES_PAGE), FILES_PAGE);
  }

  protected fullPath(c: Child): string {
    const dir = this.path();
    return dir ? `${dir}/${c.path}` : c.path;
  }

  protected entryLink(c: Child): string[] {
    return filesCommands(this.repository(), this.fullPath(c).split('/'));
  }

  /**
   * The member's folder an entry of a merged folder comes from: `resolvedFrom` names a member of the project `upstream` as
   * `upstream/<key>` and any other by its key in the virtual repository's project.
   */
  protected memberLink(member: string): string[] {
    return filesCommands(this.memberRef(member), this.path().split('/'));
  }

  private memberRef(member: string): string {
    return member.includes('/') ? member : `${this.repository().split('/')[0]}/${member}`;
  }

  /** A file was kept against its cleanup rule: the entries shown are read again, without its badge. */
  protected readonly kept = (): void => {
    void this.list.refresh();
  };

  /**
   * An entry's name: its own, what a file its upstream names by a content address is built for, or what a person knows a folder or an
   * image's file by whose name is a hash.
   */
  protected title(c: Child): string {
    const path = this.fullPath(c);
    return (c.kind === 'folder' ? folderWords(path, c, this.format()) : fileTitle(path, c.label)) ?? c.path;
  }
  /** The entries' names that stand on more than one row: the parts of an image all read "Part of image web/app". */
  private readonly alike = computed(() => {
    const [seen, twice] = [new Set<string>(), new Set<string>()];
    for (const c of this.list.items()) {
      const title = this.title(c);
      (seen.has(title) ? twice : seen).add(title);
    }
    return twice;
  });
  /** An entry's name for a control of its row, whose accessible name says which row it is: with its size where another row reads alike. */
  protected rowName(c: Child): string {
    const title = this.title(c);
    return c.kind === 'file' && this.alike().has(title) ? `${title}, ${this.size(c.size ?? 0)}` : title;
  }
  protected hashNamed(c: Child): boolean {
    const path = this.fullPath(c);
    return c.kind === 'folder' ? folderWords(path, c, this.format()) !== null : isImageFile(path);
  }
  /** The hash such an entry's own name is, the last of its path's. */
  protected ownHash(c: Child): HashFact[] {
    const path = this.fullPath(c);
    return folderHashes(path, this.format(), [{ ...c, path }]).slice(-1);
  }
  protected readonly checksumsOf = checksumsOf;
  protected readonly realNameOf = realNameOf;
  /** The real name of a labelled file, and its SHA-256 where the listing carries it. */
  protected realName(c: Child): HashFact[] {
    return [fileNameFact(c.path), ...(c.sha256 ? [sha256Fact(c.sha256)] : [])];
  }

  protected icon(c: Child): string {
    return iconOf(c.kind);
  }

  /** The download address of a file: the repository's address for downloads by path and the file's path (R-REPO-002). */
  protected fileUrl(c: Child): string {
    const root = this.filesAddress();
    return root ? `${root.replace(/(?<!\/)\/*$/, '/')}${this.fullPath(c).split('/').map(encodeURIComponent).join('/')}` : '';
  }

  protected copyUrlLabel(c: Child): string {
    return $localize`:@@files.copy-url-of:Copy the download address of ${this.rowName(c)}:name:`;
  }

  protected size(bytes: number): string {
    return formatSize(bytes);
  }
}
