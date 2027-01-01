import { Component, DestroyRef, computed, inject, signal } from '@angular/core';
import { RouterLink } from '@angular/router';
import { NpmApi, NpmPublished } from '../../../api/npm-api';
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

/** What the dialog is opened with (R-NPM-036): the repository the package goes into, `<project>/<key>`. */
export interface NpmUploadData {
  readonly repository: string;
}

/** Where the dialog stands: a file to choose, its bytes on their way, the answer, or a refusal. */
type Phase = 'choose' | 'sending' | 'done' | 'refused';

/**
 * Upload package of an npm repository (formats/npm.md R-NPM-036, api-and-ui.md Q-UI-1879): one `.tgz`, chosen with a button or dropped,
 * and the result of its publish. The screen reads the name and the version of the tarball's package.json only to address the upload; the
 * server reads them again and runs every check of `npm publish` (`npm-api.ts`). While the bytes go the button spins and a bar shows them;
 * the publish has no import task, so its answer is the result: the version it stored, with a link to its page, and the server's
 * `npm-notice` where it sent one (the latest guard kept `latest`, or the upload was the acknowledged retry). A refusal is the error
 * notice with every fact of the answer (R-UI-216), and the file stays chosen. The frame is NuGet's (`nuget-upload-dialog.ts`): the same
 * token road, field, drop area, bar and acts.
 */
@Component({
  selector: 'quader-npm-upload-dialog',
  imports: [FigureText, DialogTitle, RouterLink, Busy, ErrorNotice, UploadsInFrontNotice],
  template: `
    <h2 quaderDialogTitle data-agent-form="none" i18n="@@npm.upload.title">Upload package</h2>
    <div class="dialog-body">
      <div class="field">
        <span class="field-label" i18n="@@npm.upload.repository">Repository</span>
        <span class="target" translate="no">{{ data.repository }}</span>
      </div>

      @if (phase() === 'done' && result(); as r) {
        <p class="outcome" data-testid="npm-upload-outcome">
          <ng-container i18n="@@npm.upload.completed">The package is published:</ng-container>&ngsp;<span translate="no"
            >{{ r.name }} {{ r.version }}</span
          >
        </p>
        <!-- What npm would print as "npm notice": latest kept where it was, or the acknowledged retry of the caller's own upload. -->
        @if (r.notice) {
          <p class="hint" data-testid="npm-upload-notice">
            <ng-container i18n="@@npm.upload.notice">The server notes:</ng-container>&ngsp;<span translate="no">{{ r.notice }}</span>
          </p>
        }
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
              ><span class="name" translate="no">{{ f.name }}</span>&ngsp;<quader-figure class="size" [figure]="size(f.size)" /></span
            >
            @if (!running()) {
              <button class="btn btn-default" type="button" (click)="chooser.click()" i18n="@@npm.upload.choose-other">Choose another file</button>
            }
          } @else {
            <span i18n="@@npm.upload.drop">Drop the package tarball here, or</span>
            <button class="btn btn-default" type="button" (click)="chooser.click()" i18n="@@npm.upload.choose">Choose file</button>
          }
          <input
            #chooser
            type="file"
            accept=".tgz"
            class="visually-hidden"
            tabindex="-1"
            aria-hidden="true"
            (change)="choose($any($event.target).files)"
          />
        </div>
        @if (running()) {
          <progress [attr.aria-label]="progressLabel" [value]="loaded()" [max]="total()"></progress>
        } @else {
          <p class="hint" i18n="@@npm.upload.hint">The .tgz that npm pack makes. Quader reads the name and the version from its package.json.</p>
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
        <button class="btn btn-tertiary" type="button" (click)="close()" i18n="@@npm.upload.close">Close</button>
        <a class="btn btn-confirm" [routerLink]="versionLink(r)" (click)="close()" i18n="@@npm.upload.open">Open version</a>
      } @else {
        @if (running()) {
          <button class="btn btn-tertiary" type="button" (click)="cancel()" i18n="@@npm.upload.cancel">Cancel upload</button>
        } @else {
          <button class="btn btn-tertiary" type="button" (click)="close()" i18n="@@npm.upload.cancel-dialog">Cancel</button>
        }
        <button
          class="btn btn-confirm"
          type="button"
          [disabled]="running() || !file()"
          [quaderBusy]="running()"
          (click)="start()"
          i18n="@@npm.upload.start"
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
    /* The button stands on the first line of the file's name, which may wrap (the layout check's on-line rule). */
    .drop {
      display: flex;
      flex-wrap: wrap;
      align-items: baseline;
      gap: var(--quader-space-3);
      padding: var(--quader-space-4);
      border: 2px dashed var(--quader-border-strong);
      border-radius: var(--quader-radius-l);
      margin-block-end: var(--quader-space-2);
    }
    .drop.over {
      border-color: var(--quader-accent);
    }
    /* The file's name over its size, as NuGet's upload has them: a size never breaks in two. */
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
    }
    .hint {
      margin-block: 0 var(--quader-space-3);
    }
    .outcome {
      margin-block: 0 var(--quader-space-3);
      overflow-wrap: anywhere;
    }
    quader-error-notice {
      display: block;
      margin-block-start: var(--quader-space-3);
    }
  `,
})
export class NpmUploadDialog {
  protected readonly data = inject<NpmUploadData>(DIALOG_DATA);
  private readonly ref = inject<DialogRef<boolean, NpmUploadDialog>>(DialogRef);
  private readonly api = inject(NpmApi);

  protected readonly file = signal<File | null>(null);
  protected readonly phase = signal<Phase>('choose');
  protected readonly loaded = signal(0);
  protected readonly total = signal(1);
  protected readonly result = signal<NpmPublished | null>(null);
  protected readonly failure = signal<ApiError | null>(null);
  protected readonly over = signal(false);
  protected readonly announcement = signal('');
  protected readonly running = computed(() => this.phase() === 'sending');
  protected readonly progressLabel = $localize`:@@npm.upload.progress:Upload progress`;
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

  /** The file chosen; of several dropped, the first. The server reads what it is: a file that is no package is refused with the reason. */
  private pick(files: readonly File[]): void {
    if (files.length === 0) return;
    this.file.set(files[0]!);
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
  protected versionLink(r: NpmPublished): string[] {
    return versionCommands(splitRef(this.data.repository).project, 'npm', r.name, r.version);
  }

  private progress(loaded: number, total: number): void {
    this.loaded.set(loaded);
    this.total.set(Math.max(total, 1));
  }

  protected async start(): Promise<void> {
    const file = this.file();
    if (!file || this.running()) return;
    this.failure.set(null);
    this.progress(0, file.size);
    this.phase.set('sending');
    this.abort = new AbortController();
    try {
      const r = await this.api.publish(this.data.repository, file, {
        signal: this.abort.signal,
        onProgress: (loaded, total) => this.progress(loaded, total),
      });
      this.result.set(r);
      this.phase.set('done');
      this.published = true;
      const done = $localize`:@@npm.upload.announce.completed:${r.name}:name: ${r.version}:version: is published.`;
      this.announcement.set(r.notice ? `${done} ${r.notice}` : done);
    } catch (e) {
      if (e instanceof DOMException && e.name === 'AbortError') {
        this.phase.set('choose');
        return;
      }
      this.failure.set(asFailure(e));
      this.phase.set('refused');
      this.announcement.set($localize`:@@npm.upload.announce.refused:The upload was refused.`);
    } finally {
      this.abort = null;
    }
  }
}
