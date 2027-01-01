import { Component, DestroyRef, computed, inject, signal } from '@angular/core';
import { RouterLink } from '@angular/router';
import { CONDA_SUBDIRS, CondaApi, CondaPublished, condaFileName, validSubdir } from '../../../api/conda-api';
import { ApiError } from '../../../api/problem';
import { splitRef } from '../../../api/repositories-api';
import { asFailure } from '../../../core/http/failure';
import { ErrorNotice } from '../../../shared/error-notice';
import { Busy } from '../../../shared/ui/busy';
import { DIALOG_DATA, DialogRef, DialogTitle } from '../../../shared/ui/dialog';
import { versionCommands } from '../../packages/package-links';
import { fileSize } from '../../../shared/file-size';
import { FigureText } from '../../../shared/ui/figure';
import { UploadsInFrontNotice } from '../../../shared/in-front';

/** What the dialog is opened with (formats/conda.md R-CONDA-022): the repository the package goes into, `<project>/<key>`. */
export interface CondaUploadData {
  readonly repository: string;
}

/** Where the dialog stands: a file to choose, its bytes on their way, the answer, or a refusal. */
type Phase = 'choose' | 'sending' | 'done' | 'refused';

/**
 * Why a subdir or a file name cannot take an upload (formats/conda.md R-CONDA-003, R-CONDA-008), or null: the subdir is `noarch` or a
 * platform and an architecture joined by one dash; the file `<name>-<version>-<build>.conda` or `.tar.bz2`. An empty subdir is no problem
 * to name yet: the field waits for it. The server holds the file's info/index.json to the subdir whatever the dialog says.
 */
export function condaProblem(subdir: string, file: string | null): 'subdir' | 'file' | null {
  if (subdir !== '' && !validSubdir(subdir)) return 'subdir';
  if (file !== null && condaFileName(file) === null) return 'file';
  return null;
}

/**
 * Upload package of a Conda repository (formats/conda.md R-CONDA-008, R-CONDA-022): one `.conda` or `.tar.bz2`, chosen with a button or
 * dropped, and the subdir it was built for, which the file itself names and the server holds it to. The field offers the subdirs conda
 * knows best; any other that CEP-26 allows may be typed. The answer is the file with a link to its version, a refusal the error notice. A
 * virtual repository's upload goes to its deployment target. The frame is apk's Upload package (`apk-upload-dialog.ts`).
 */
@Component({
  selector: 'quader-conda-upload-dialog',
  imports: [FigureText, DialogTitle, RouterLink, Busy, ErrorNotice, UploadsInFrontNotice],
  template: `
    <h2 quaderDialogTitle data-agent-form="none" i18n="@@conda.upload.title">Upload package</h2>
    <div class="dialog-body">
      <div class="field">
        <span class="field-label" i18n="@@conda.upload.repository">Repository</span>
        <span class="target" translate="no">{{ data.repository }}</span>
      </div>

      @if (phase() === 'done' && result(); as r) {
        <p class="outcome" data-testid="conda-upload-outcome">
          <ng-container i18n="@@conda.upload.completed">The package is stored:</ng-container
          >&ngsp;<span translate="no">{{ r.name }} <span class="version">{{ r.version }}</span> ({{ r.build }})</span
          >&ngsp;<ng-container i18n="@@conda.upload.in">in</ng-container>&ngsp;<span translate="no">{{ r.subdir }}</span>
        </p>
        <p class="hint" i18n="@@conda.upload.index">The channel's index lists it at once.</p>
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
              <button class="btn btn-default" type="button" (click)="chooser.click()" i18n="@@conda.upload.choose-other">Choose another file</button>
            }
          } @else {
            <span i18n="@@conda.upload.drop">Drop the .conda or .tar.bz2 here, or</span>
            <button class="btn btn-default" type="button" (click)="chooser.click()" i18n="@@conda.upload.choose">Choose file</button>
          }
          <input
            #chooser
            type="file"
            accept=".conda,.bz2"
            class="visually-hidden"
            tabindex="-1"
            aria-hidden="true"
            (change)="choose($any($event.target).files)"
          />
        </div>
        @if (problem() === 'file') {
          <p class="hint field-error" i18n="@@conda.upload.file-name">
            A conda package file is named &lt;name&gt;-&lt;version&gt;-&lt;build&gt;.conda or .tar.bz2, as conda-build and rattler-build name it.
          </p>
        }
        <div class="field">
          <label class="field-label" for="conda-upload-subdir" i18n="@@conda.upload.subdir">Subdir</label>
          <input
            id="conda-upload-subdir"
            class="text-input subdir"
            list="conda-upload-subdirs"
            autocomplete="off"
            spellcheck="false"
            translate="no"
            placeholder="linux-64"
            [disabled]="running()"
            [value]="subdir()"
            [attr.aria-invalid]="problem() === 'subdir' || null"
            aria-describedby="conda-upload-subdir-hint"
            (input)="subdir.set($any($event.target).value.trim())"
          />
          <datalist id="conda-upload-subdirs">
            @for (s of subdirs; track s) {
              <option [value]="s"></option>
            }
          </datalist>
          <p id="conda-upload-subdir-hint" class="hint" [class.field-error]="problem() === 'subdir'">
            @if (problem() === 'subdir') {
              <ng-container i18n="@@conda.upload.subdir-shape"
                >A subdir is noarch, or a platform and an architecture of lower-case letters and digits joined by a dash, such as
                linux-64.</ng-container
              >
            } @else {
              <ng-container i18n="@@conda.upload.subdir-hint"
                >The platform the package is built for: noarch for one that runs on every platform. conda-build and rattler-build write the file
                into a folder of that name.</ng-container
              >
            }
          </p>
        </div>
        @if (running()) {
          <progress [attr.aria-label]="progressLabel" [value]="sent()" [max]="total()"></progress>
        } @else {
          <p class="hint" i18n="@@conda.upload.hint">
            Quader reads the package's info/index.json and checks that it names this subdir; a file is published once and never changes.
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
        <button class="btn btn-tertiary" type="button" (click)="close()" i18n="@@conda.upload.close">Close</button>
        @if (r.version !== '') {
          <a class="btn btn-confirm" [routerLink]="versionLink(r)" (click)="close()" i18n="@@conda.upload.open">Open version</a>
        }
      } @else {
        @if (running()) {
          <button class="btn btn-tertiary" type="button" (click)="cancel()" i18n="@@conda.upload.cancel">Cancel upload</button>
        } @else {
          <button class="btn btn-tertiary" type="button" (click)="close()" i18n="@@conda.upload.cancel-dialog">Cancel</button>
        }
        <button
          class="btn btn-confirm"
          type="button"
          [disabled]="!ready()"
          [quaderBusy]="running()"
          (click)="start()"
          i18n="@@conda.upload.start"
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
    /* A subdir is one short name (linux-aarch64), at most 32 characters. */
    .subdir {
      inline-size: 14rem;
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
    .version {
      white-space: nowrap;
    }
    quader-error-notice {
      display: block;
      margin-block-start: var(--quader-space-3);
    }
  `,
})
export class CondaUploadDialog {
  protected readonly data = inject<CondaUploadData>(DIALOG_DATA);
  private readonly ref = inject<DialogRef<boolean, CondaUploadDialog>>(DialogRef);
  private readonly api = inject(CondaApi);

  protected readonly subdirs = CONDA_SUBDIRS;
  protected readonly file = signal<File | null>(null);
  protected readonly subdir = signal('');
  protected readonly problem = computed(() => condaProblem(this.subdir(), this.file()?.name ?? null));
  protected readonly phase = signal<Phase>('choose');
  protected readonly sent = signal(0);
  protected readonly total = signal(1);
  protected readonly result = signal<CondaPublished | null>(null);
  protected readonly failure = signal<ApiError | null>(null);
  protected readonly over = signal(false);
  protected readonly announcement = signal('');
  protected readonly running = computed(() => this.phase() === 'sending');
  protected readonly ready = computed(() => !this.running() && this.file() !== null && this.subdir() !== '' && this.problem() === null);
  protected readonly progressLabel = $localize`:@@conda.upload.progress:Upload progress`;
  private published = false;
  private abort: AbortController | null = null;

  constructor() {
    // A dialog closed while the bytes go stops the transfer, which stores nothing (R-ARCH-014).
    inject(DestroyRef).onDestroy(() => {
      if (this.running()) this.abort?.abort();
    });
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
  protected versionLink(r: CondaPublished): string[] {
    return versionCommands(splitRef(this.data.repository).project, 'conda', r.name, r.version);
  }

  private progress(loaded: number, total: number): void {
    this.sent.set(loaded);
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
      const r = await this.api.publish(this.data.repository, file, this.subdir(), {
        signal: this.abort.signal,
        onProgress: (loaded, total) => this.progress(loaded, total),
      });
      this.result.set(r);
      this.phase.set('done');
      this.published = true;
      this.announcement.set($localize`:@@conda.upload.announce.completed:${r.name}:package: ${r.version}:version: is stored.`);
    } catch (e) {
      if (e instanceof DOMException && e.name === 'AbortError') {
        this.phase.set('choose');
        return;
      }
      this.failure.set(asFailure(e));
      this.phase.set('refused');
      this.announcement.set($localize`:@@conda.upload.announce.refused:The upload was refused.`);
    } finally {
      this.abort = null;
    }
  }
}
