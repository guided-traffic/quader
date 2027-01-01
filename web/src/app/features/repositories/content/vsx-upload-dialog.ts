import { Component, DestroyRef, computed, inject, signal } from '@angular/core';
import { RouterLink } from '@angular/router';
import { VsxApi, VsxPublished } from '../../../api/vsx-api';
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

/** What the dialog is opened with (formats/vsx.md R-VSX-029): the repository the extension goes into, `<project>/<key>`. */
export interface VsxUploadData {
  readonly repository: string;
}

/** Where the dialog stands: a file to choose, its bytes on their way, the answer, or a refusal. */
type Phase = 'choose' | 'sending' | 'done' | 'refused';

/**
 * Upload extension of a VS Code extension repository (formats/vsx.md R-VSX-029, R-VSX-034): one `.vsix`, chosen with a button or dropped, and
 * the result of its publish. The file names the extension, the version and the platform; the server reads them and runs every check of
 * `ovsx publish` (`vsx-api.ts`). While the bytes go the button spins and a bar shows them; the answer is the version it stored, with a
 * link to its page. A refusal is the error notice with every fact of the answer (R-UI-216), and the file stays chosen. The frame is the one
 * of a Dart package's upload.
 */
@Component({
  selector: 'quader-vsx-upload-dialog',
  imports: [FigureText, DialogTitle, RouterLink, Busy, ErrorNotice, UploadsInFrontNotice],
  template: `
    <h2 quaderDialogTitle data-agent-form="none" i18n="@@vsx.upload.title">Upload extension</h2>
    <div class="dialog-body">
      <div class="field">
        <span class="field-label" i18n="@@vsx.upload.repository">Repository</span>
        <span class="target" translate="no">{{ data.repository }}</span>
      </div>

      @if (phase() === 'done' && result(); as r) {
        <p class="outcome" data-testid="vsx-upload-outcome">
          <ng-container i18n="@@vsx.upload.completed">The extension is published:</ng-container>&ngsp;<span translate="no">{{ published(r) }}</span>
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
              ><span class="name" translate="no">{{ f.name }}</span>&ngsp;<quader-figure class="size" [figure]="size(f.size)" /></span
            >
            @if (!running()) {
              <button class="btn btn-default" type="button" (click)="chooser.click()" i18n="@@vsx.upload.choose-other">Choose another file</button>
            }
          } @else {
            <span i18n="@@vsx.upload.drop">Drop the .vsix file here, or</span>
            <button class="btn btn-default" type="button" (click)="chooser.click()" i18n="@@vsx.upload.choose">Choose file</button>
          }
          <input
            #chooser
            type="file"
            accept=".vsix"
            class="visually-hidden"
            tabindex="-1"
            aria-hidden="true"
            (change)="choose($any($event.target).files)"
          />
        </div>
        @if (running()) {
          <progress [attr.aria-label]="progressLabel" [value]="loaded()" [max]="total()"></progress>
        } @else {
          <p class="hint" i18n="@@vsx.upload.hint">The file that vsce package or ovsx package writes. It names the extension, the version and the platform.</p>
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
        <button class="btn btn-tertiary" type="button" (click)="close()" i18n="@@vsx.upload.close">Close</button>
        <a class="btn btn-confirm" [routerLink]="versionLink(r)" (click)="close()" i18n="@@vsx.upload.open">Open version</a>
      } @else {
        @if (running()) {
          <button class="btn btn-tertiary" type="button" (click)="cancel()" i18n="@@vsx.upload.cancel">Cancel upload</button>
        } @else {
          <button class="btn btn-tertiary" type="button" (click)="close()" i18n="@@vsx.upload.cancel-dialog">Cancel</button>
        }
        <button
          class="btn btn-confirm"
          type="button"
          [disabled]="running() || !file()"
          [quaderBusy]="running()"
          (click)="start()"
          i18n="@@vsx.upload.start"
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
export class VsxUploadDialog {
  protected readonly data = inject<VsxUploadData>(DIALOG_DATA);
  private readonly ref = inject<DialogRef<boolean, VsxUploadDialog>>(DialogRef);
  private readonly api = inject(VsxApi);

  protected readonly file = signal<File | null>(null);
  protected readonly phase = signal<Phase>('choose');
  protected readonly loaded = signal(0);
  protected readonly total = signal(1);
  protected readonly result = signal<VsxPublished | null>(null);
  protected readonly failure = signal<ApiError | null>(null);
  protected readonly over = signal(false);
  protected readonly announcement = signal('');
  protected readonly running = computed(() => this.phase() === 'sending');
  protected readonly progressLabel = $localize`:@@vsx.upload.progress:Upload progress`;
  private stored = false;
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

  /** The file chosen; of several dropped, the first. The server reads what it is: a file that is no `.vsix` is refused with the reason. */
  private pick(files: readonly File[]): void {
    if (files.length === 0) return;
    this.file.set(files[0]!);
    this.failure.set(null);
    this.phase.set('choose');
  }

  protected close(): void {
    this.ref.close(this.stored);
  }

  protected cancel(): void {
    this.abort?.abort();
  }

  /** The version by its extension's ID, with the platform of a `.vsix` that is for one alone. */
  protected published(r: VsxPublished): string {
    return `${r.id} ${r.version}${r.platform === 'universal' ? '' : ` (${r.platform})`}`;
  }

  /** The version's page in the repository's project (R-UI-111); Quader keeps an extension under its ID in lower case (R-VSX-003). */
  protected versionLink(r: VsxPublished): string[] {
    return versionCommands(splitRef(this.data.repository).project, 'vsx', r.id.toLowerCase(), r.version);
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
      this.stored = true;
      this.announcement.set($localize`:@@vsx.upload.announce.completed:${this.published(r)}:version: is published.`);
    } catch (e) {
      if (e instanceof DOMException && e.name === 'AbortError') {
        this.phase.set('choose');
        return;
      }
      this.failure.set(asFailure(e));
      this.phase.set('refused');
      this.announcement.set($localize`:@@vsx.upload.announce.refused:The upload was refused.`);
    } finally {
      this.abort = null;
    }
  }
}
