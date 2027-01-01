import { Component, DestroyRef, computed, inject, signal } from '@angular/core';
import { RouterLink } from '@angular/router';
import { IndexStateApi } from '../../../api/index-state-api';
import { ApiError } from '../../../api/problem';
import { RepositoriesApi, isConsumerView, repoRef, splitRef } from '../../../api/repositories-api';
import { RpmApi, RpmPublished } from '../../../api/rpm-api';
import { asFailure } from '../../../core/http/failure';
import { ErrorNotice } from '../../../shared/error-notice';
import { Busy } from '../../../shared/ui/busy';
import { DIALOG_DATA, DialogRef, DialogTitle } from '../../../shared/ui/dialog';
import { Loading } from '../../../shared/ui/loading';
import { versionCommands } from '../../packages/package-links';
import { fileSize } from '../../../shared/file-size';
import { FigureText } from '../../../shared/ui/figure';
import { UploadsInFrontNotice } from '../../../shared/in-front';

/** What the dialog is opened with (R-RPM-026): the repository the package goes into, `<project>/<key>`. */
export interface RpmUploadData {
  readonly repository: string;
}

/** Where the dialog stands: a file to choose, its bytes on their way, the answer, or a refusal. */
type Phase = 'choose' | 'sending' | 'done' | 'refused';

/** The folders of a path, trimmed of the slashes around it and between: `/el10//x86_64/` is `el10/x86_64`. */
export function foldersOf(folder: string): string[] {
  return folder.split('/').filter((s) => s !== '');
}

/**
 * Why a folder cannot take a package of a repository of `depth` (formats/rpm.md R-RPM-002, Q-RPM-41), or null: a package goes at the
 * depth or below it, and a folder's name is of letters, digits and `._+~^-`, never `.` or `..`, nor `repodata`, the generated metadata.
 * The server holds the same rules (`rpm_path_depth`, `rpm_file_name`); the dialog says them before a byte is sent.
 */
export function folderProblem(folder: string, depth: number): 'shape' | 'depth' | null {
  const parts = foldersOf(folder);
  if (
    parts.some(
      (p) =>
        p === '.' ||
        p === '..' ||
        p === 'repodata' ||
        p.length > 255 ||
        !/^[A-Za-z0-9._+~^-]+$/.test(p),
    )
  )
    return 'shape';
  return parts.length < depth ? 'depth' : null;
}

/**
 * Upload package of an RPM repository (formats/rpm.md R-RPM-026, Q-RPM-73): one `.rpm`, chosen with a button or dropped, and the folder
 * it goes into, which the repository's folder depth decides: a package of a repository of depth 2 goes two folders down
 * (`el10/x86_64`) or below. The field holds the folder published last and offers the repository's folders; a new one may be typed. A
 * folder above the depth is refused here, before the file is sent. The server reads the package's name, version and architecture from the
 * file and runs every check of the publish route; the answer is the package with the folder whose index lists it and a link to its
 * version, a refusal the error notice. A virtual repository's upload goes to its deployment target, whose depth and folders count. The
 * frame is Debian's Upload package (`deb-upload-dialog.ts`).
 */
@Component({
  selector: 'quader-rpm-upload-dialog',
  imports: [FigureText, DialogTitle, RouterLink, Busy, ErrorNotice, Loading, UploadsInFrontNotice],
  template: `
    <h2 quaderDialogTitle data-agent-form="none" i18n="@@rpm.upload.title">Upload package</h2>
    <div class="dialog-body">
      <div class="field">
        <span class="field-label" i18n="@@rpm.upload.repository">Repository</span>
        <span class="target" translate="no">{{ data.repository }}</span>
      </div>

      @if (phase() === 'done' && result(); as r) {
        <p class="outcome" data-testid="rpm-upload-outcome">
          <ng-container i18n="@@rpm.upload.completed">The package is stored:</ng-container
          >&ngsp;<span translate="no">{{ r.name }} <span class="evr">{{ r.evr }}</span> ({{ r.arch }})</span>
        </p>
        <p class="hint">
          @if (r.root !== '') {
            <ng-container i18n="@@rpm.upload.listed">The index of the folder</ng-container
            >&ngsp;<span translate="no">{{ r.root }}</span
            >&ngsp;<ng-container i18n="@@rpm.upload.index">lists it within seconds.</ng-container>
          } @else {
            <ng-container i18n="@@rpm.upload.index-top">The repository's index lists it within seconds.</ng-container>
          }
        </p>
      } @else {
        <div
          class="drop"
          [class.over]="over()"
          (dragover)="$event.preventDefault(); over.set(!running())"
          (dragleave)="over.set(false)"
          (drop)="drop($event)"
        >
          @if (file(); as f) {
            <span class="file"
              ><span class="name" translate="no">{{ f.name }}</span
              ><quader-figure class="size" [figure]="size(f.size)" /></span
            >
            @if (!running()) {
              <button class="btn btn-default" type="button" (click)="chooser.click()" i18n="@@rpm.upload.choose-other">Choose another file</button>
            }
          } @else {
            <span i18n="@@rpm.upload.drop">Drop the .rpm here, or</span>
            <button class="btn btn-default" type="button" (click)="chooser.click()" i18n="@@rpm.upload.choose">Choose file</button>
          }
          <input
            #chooser
            type="file"
            accept=".rpm"
            class="visually-hidden"
            tabindex="-1"
            aria-hidden="true"
            (change)="choose($any($event.target).files)"
          />
        </div>
        @if (depth() === null) {
          <quader-loading i18n="@@rpm.upload.loading">Loading the repository's folders.</quader-loading>
        } @else {
          <div class="field">
            <label class="field-label" for="rpm-upload-folder" i18n="@@rpm.upload.folder">Folder</label>
            <input
              id="rpm-upload-folder"
              class="text-input folder"
              list="rpm-upload-folders"
              autocomplete="off"
              spellcheck="false"
              translate="no"
              [placeholder]="depth() === 0 ? '' : 'el10/x86_64'"
              [disabled]="running()"
              [value]="folder()"
              [attr.aria-invalid]="problem() !== null || null"
              aria-describedby="rpm-upload-depth"
              (input)="folder.set($any($event.target).value)"
            />
            <datalist id="rpm-upload-folders">
              @for (f of folders(); track f) {
                <option [value]="f"></option>
              }
            </datalist>
            <p id="rpm-upload-depth" class="hint" [class.field-error]="problem() !== null">
              @switch (problem()) {
                @case ('shape') {
                  <ng-container i18n="@@rpm.upload.folder-shape">A folder's name is of letters, digits and ._+~^-, and is not repodata.</ng-container>
                }
                @case ('depth') {
                  <ng-container i18n="@@rpm.upload.folder-depth"
                    >This repository has a folder depth of {{ depth() }}: a package goes into a folder at that depth, such as el10/x86_64, or
                    below it.</ng-container
                  >
                }
                @default {
                  @if (!depthKnown()) {
                    <ng-container i18n="@@rpm.upload.depth-unknown"
                      >The repository's folder depth decides how many folders down a package goes; a folder above it is refused.</ng-container
                    >
                  } @else if (depth() === 0) {
                    <ng-container i18n="@@rpm.upload.depth-zero">This repository is one index: a package may go into any folder, or none.</ng-container>
                  } @else {
                    <ng-container i18n="@@rpm.upload.depth"
                      >This repository has a folder depth of {{ depth() }}: each folder at that depth has its own index.</ng-container
                    >
                  }
                }
              }
            </p>
          </div>
        }
        @if (running()) {
          <progress [attr.aria-label]="progressLabel" [value]="loaded()" [max]="total()"></progress>
        } @else {
          <p class="hint" i18n="@@rpm.upload.hint">
            The .rpm that rpmbuild makes, binary or source. Quader reads the name, the version and the architecture from the package; a new
            folder starts with its first package.
          </p>
        }
        @if (failure(); as f) {
          <quader-error-notice [error]="f" />
        }
      }
      <quader-uploads-in-front />
      <span class="visually-hidden" role="status">{{ announcement() }}</span>
    </div>
    <div class="dialog-actions">
      @if (phase() === 'done' && result(); as r) {
        <button class="btn btn-tertiary" type="button" (click)="close()" i18n="@@rpm.upload.close">Close</button>
        <a class="btn btn-confirm" [routerLink]="versionLink(r)" (click)="close()" i18n="@@rpm.upload.open">Open version</a>
      } @else {
        @if (running()) {
          <button class="btn btn-tertiary" type="button" (click)="cancel()" i18n="@@rpm.upload.cancel">Cancel upload</button>
        } @else {
          <button class="btn btn-tertiary" type="button" (click)="close()" i18n="@@rpm.upload.cancel-dialog">Cancel</button>
        }
        <button
          class="btn btn-confirm"
          type="button"
          [disabled]="!ready()"
          [quaderBusy]="running()"
          (click)="start()"
          i18n="@@rpm.upload.start"
        >
          Upload
        </button>
      }
    </div>
  `,
  styles: `
    .field {
      display: flex;
      flex-direction: column;
      gap: var(--quader-space-1);
      margin-block-end: var(--quader-space-3);
    }
    .target {
      overflow-wrap: anywhere;
    }
    /* A folder is a few short names (el10/x86_64). */
    .folder {
      inline-size: 20rem;
      max-inline-size: 100%;
    }
    /* The button stands on the first line of the file's name, which may wrap (the layout check's on-line rule). */
    .drop {
      display: flex;
      flex-wrap: wrap;
      align-items: baseline;
      gap: var(--quader-space-3);
      padding: var(--quader-space-4);
      border: 2px dashed var(--quader-border-strong);
      border-radius: var(--quader-radius-l);
      margin-block-end: var(--quader-space-3);
    }
    .drop.over {
      border-color: var(--quader-accent);
    }
    .file {
      display: flex;
      flex-direction: column;
      flex: 1 1 12rem;
      min-inline-size: 0;
    }
    .name {
      overflow-wrap: anywhere;
    }
    .size {
      color: var(--quader-text-muted);
    }
    progress {
      inline-size: 100%;
      margin-block-end: var(--quader-space-3);
    }
    .hint {
      margin-block: 0 var(--quader-space-3);
    }
    .field .hint {
      margin-block-end: 0;
    }
    .outcome {
      margin-block: 0 var(--quader-space-2);
      overflow-wrap: anywhere;
    }
    /* A version is one word: 1.3.0-1.el10 never breaks at its hyphen. */
    .evr {
      white-space: nowrap;
    }
    quader-error-notice {
      display: block;
      margin-block-start: var(--quader-space-3);
    }
  `,
})
export class RpmUploadDialog {
  protected readonly data = inject<RpmUploadData>(DIALOG_DATA);
  private readonly ref = inject<DialogRef<boolean, RpmUploadDialog>>(DialogRef);
  private readonly api = inject(RpmApi);
  private readonly index = inject(IndexStateApi);
  private readonly repositories = inject(RepositoriesApi);

  protected readonly file = signal<File | null>(null);
  /** The folder depth of the repository the package goes into; null while it loads (R-RPM-002). */
  protected readonly depth = signal<number | null>(null);
  /** Whether the depth is the repository's: false where neither its settings nor its index say it, and the server alone checks it. */
  protected readonly depthKnown = signal(true);
  /** Its folders as the index state names them, the one published last first. */
  protected readonly folders = signal<readonly string[]>([]);
  protected readonly folder = signal('');
  protected readonly problem = computed(() => {
    const depth = this.depth();
    return depth === null ? null : folderProblem(this.folder(), depth);
  });
  protected readonly phase = signal<Phase>('choose');
  protected readonly loaded = signal(0);
  protected readonly total = signal(1);
  protected readonly result = signal<RpmPublished | null>(null);
  protected readonly failure = signal<ApiError | null>(null);
  protected readonly over = signal(false);
  protected readonly announcement = signal('');
  protected readonly running = computed(() => this.phase() === 'sending');
  protected readonly ready = computed(
    () =>
      !this.running() && this.depth() !== null && this.file() !== null && this.problem() === null,
  );
  protected readonly progressLabel = $localize`:@@rpm.upload.progress:Upload progress`;
  private published = false;
  private abort: AbortController | null = null;

  constructor() {
    // A dialog closed while the bytes go stops the transfer, which stores nothing (R-ARCH-014).
    inject(DestroyRef).onDestroy(() => {
      if (this.running()) this.abort?.abort();
    });
    void this.loadFolders();
  }

  /**
   * The depth and the folders of the repository the package goes into: this one, or a virtual one's deployment target. A caller who may
   * not manage the repository reads its consumer view, without its settings: the depth is then the number of folders of its index's
   * units, each a root at the depth, and unknown while it has none. A read that fails leaves the depth unknown and no offers: the server
   * holds the depth whatever the dialog says.
   */
  private async loadFolders(): Promise<void> {
    try {
      let ref = this.data.repository;
      let { value: repo } = await this.repositories.get(ref);
      if (!isConsumerView(repo) && repo.class === 'virtual' && repo.virtual?.deployTarget) {
        ref = repoRef(splitRef(ref).project, repo.virtual.deployTarget);
        repo = (await this.repositories.get(ref)).value;
      }
      const set = isConsumerView(repo) ? undefined : (repo.rpm?.depth ?? 0);
      const units = set === 0 ? [] : (await this.index.state(ref).catch(() => ({ units: [] }))).units;
      const byPublish = [...units].sort((a, b) => (b.publishedAt ?? '').localeCompare(a.publishedAt ?? ''));
      this.folders.set(byPublish.map((u) => u.unit).filter((u) => u !== ''));
      this.folder.set(this.folders()[0] ?? '');
      const depth = set ?? (byPublish[0] ? foldersOf(byPublish[0].unit).length : null);
      this.depthKnown.set(depth !== null);
      this.depth.set(depth ?? 0);
    } catch {
      this.depthKnown.set(false);
      this.depth.set(0);
    }
  }

  protected readonly size = fileSize;

  protected choose(list: FileList | null): void {
    if (list) this.pick(Array.from(list));
  }

  protected drop(event: DragEvent): void {
    event.preventDefault();
    this.over.set(false);
    if (!this.running()) this.pick(Array.from(event.dataTransfer?.files ?? []));
  }

  /** The file chosen; a choice replaces the earlier one. The server reads what it is: a file that is no package is refused with the reason. */
  private pick(files: readonly File[]): void {
    const f = files[0];
    if (!f) return;
    this.file.set(f);
    this.failure.set(null);
    this.phase.set('choose');
  }

  protected close(): void {
    this.ref.close(this.published);
  }

  protected cancel(): void {
    this.abort?.abort();
  }

  /** The version's page in the repository's project (R-UI-111). */
  protected versionLink(r: RpmPublished): string[] {
    return versionCommands(splitRef(this.data.repository).project, 'rpm', r.name, r.evr);
  }

  private progress(loaded: number, total: number): void {
    this.loaded.set(loaded);
    this.total.set(Math.max(total, 1));
  }

  protected async start(): Promise<void> {
    const file = this.file();
    if (!file || !this.ready()) return;
    this.failure.set(null);
    this.progress(0, file.size);
    this.phase.set('sending');
    this.abort = new AbortController();
    try {
      const r = await this.api.publish(
        this.data.repository,
        file,
        foldersOf(this.folder()).join('/'),
        {
          signal: this.abort.signal,
          onProgress: (loaded, total) => this.progress(loaded, total),
        },
      );
      this.result.set(r);
      this.phase.set('done');
      this.published = true;
      this.announcement.set(
        $localize`:@@rpm.upload.announce.completed:${r.name}:package: ${r.evr}:version: is stored.`,
      );
    } catch (e) {
      if (e instanceof DOMException && e.name === 'AbortError') {
        this.phase.set('choose');
        return;
      }
      this.failure.set(asFailure(e));
      this.phase.set('refused');
      this.announcement.set($localize`:@@rpm.upload.announce.refused:The upload was refused.`);
    } finally {
      this.abort = null;
    }
  }
}
