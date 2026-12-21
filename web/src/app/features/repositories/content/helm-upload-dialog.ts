import { Component, DestroyRef, computed, inject, signal } from '@angular/core';
import { RouterLink } from '@angular/router';
import { HelmApi, HelmPublished } from '../../../api/helm-api';
import { ApiError } from '../../../api/problem';
import { splitRef } from '../../../api/repositories-api';
import { asFailure } from '../../../core/http/failure';
import { ErrorNotice } from '../../../shared/error-notice';
import { Busy } from '../../../shared/ui/busy';
import { DIALOG_DATA, DialogRef, DialogTitle } from '../../../shared/ui/dialog';
import { versionCommands } from '../../packages/package-links';
import { fileSize } from '../../../shared/file-size';
import { FigureText } from '../../../shared/ui/figure';

/** What the dialog is opened with (R-HELM-011): the repository the chart goes into, `<project>/<key>`. */
export interface HelmUploadData {
  readonly repository: string;
}

/** Where the dialog stands: files to choose, their bytes on their way, the answer, or a refusal. */
type Phase = 'choose' | 'sending' | 'done' | 'refused';

/**
 * Upload chart of a Helm repository (formats/helm.md R-HELM-011, Q-HELM-36): the archive `helm package` writes, chosen with a button or
 * dropped, optionally with the provenance file `helm package --sign` writes beside it. The screen reads the name and the version of the
 * archive's Chart.yaml only to address the upload; the server reads them again and runs every check of an upload (`helm-api.ts`). While
 * the bytes go the button spins and a bar shows them; the answer is the result: the version stored, with a link to its page. A refusal is
 * the error notice with every fact of the answer (R-UI-216), and the files stay chosen. The frame is npm's (`npm-upload-dialog.ts`).
 */
@Component({
  selector: 'quader-helm-upload-dialog',
  imports: [FigureText, DialogTitle, RouterLink, Busy, ErrorNotice],
  template: `
    <h2 quaderDialogTitle data-agent-form="none" i18n="@@helm.upload.title">Upload chart</h2>
    <div class="dialog-body">
      <div class="field">
        <span class="field-label" i18n="@@helm.upload.repository">Repository</span>
        <span class="target" translate="no">{{ data.repository }}</span>
      </div>

      @if (phase() === 'done' && result(); as r) {
        <p class="outcome" data-testid="helm-upload-outcome">
          @if (r.provenance) {
            <ng-container i18n="@@helm.upload.completed-signed">The chart is published with its provenance file:</ng-container>&ngsp;<span
              translate="no"
              >{{ r.name }} {{ r.version }}</span
            >
          } @else {
            <ng-container i18n="@@helm.upload.completed">The chart is published:</ng-container>&ngsp;<span translate="no"
              >{{ r.name }} {{ r.version }}</span
            >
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
          @if (archive(); as f) {
            <span class="files">
              <span class="file"
                ><span class="name" translate="no">{{ f.name }}</span>&ngsp;<quader-figure class="size" [figure]="size(f.size)" /></span
              >
              @if (provenance(); as p) {
                <span class="file"
                  ><span class="name" translate="no">{{ p.name }}</span>&ngsp;<quader-figure class="size" [figure]="size(p.size)" /></span
                >
              }
            </span>
            @if (!running()) {
              <button class="btn btn-default" type="button" (click)="chooser.click()" i18n="@@helm.upload.choose-other">Choose other files</button>
            }
          } @else {
            <span i18n="@@helm.upload.drop">Drop the chart archive here, with its provenance file if it has one, or</span>
            <button class="btn btn-default" type="button" (click)="chooser.click()" i18n="@@helm.upload.choose">Choose files</button>
          }
          <input
            #chooser
            type="file"
            accept=".tgz,.prov"
            multiple
            class="visually-hidden"
            tabindex="-1"
            aria-hidden="true"
            (change)="choose($any($event.target).files)"
          />
        </div>
        @if (running()) {
          <progress [attr.aria-label]="progressLabel" [value]="loaded()" [max]="total()"></progress>
        } @else {
          <p class="hint" i18n="@@helm.upload.hint"
            >The .tgz that helm package makes, and its .prov if you signed it. Quader reads the name and the version from its Chart.yaml.</p
          >
        }
        @if (failure(); as f) {
          <quader-error-notice [error]="f" />
        }
      }
      <span class="visually-hidden" role="status">{{ announcement() }}</span>
    </div>
    <div class="dialog-actions">
      @if (phase() === 'done' && result(); as r) {
        <button class="btn btn-tertiary" type="button" (click)="close()" i18n="@@helm.upload.close">Close</button>
        <a class="btn btn-confirm" [routerLink]="versionLink(r)" (click)="close()" i18n="@@helm.upload.open">Open version</a>
      } @else {
        @if (running()) {
          <button class="btn btn-tertiary" type="button" (click)="cancel()" i18n="@@helm.upload.cancel">Cancel upload</button>
        } @else {
          <button class="btn btn-tertiary" type="button" (click)="close()" i18n="@@helm.upload.cancel-dialog">Cancel</button>
        }
        <button
          class="btn btn-confirm"
          type="button"
          [disabled]="running() || !archive()"
          [quaderBusy]="running()"
          (click)="start()"
          i18n="@@helm.upload.start"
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
    /* The button stands on the first line of the files' names, which may wrap (the layout check's on-line rule). */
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
    .files {
      display: flex;
      flex-direction: column;
      gap: var(--quader-space-2);
      flex: 1 1 12rem;
      min-inline-size: 0;
    }
    /* A file's name over its size, as npm's upload has them: a size never breaks in two. */
    .file {
      display: flex;
      flex-direction: column;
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
export class HelmUploadDialog {
  protected readonly data = inject<HelmUploadData>(DIALOG_DATA);
  private readonly ref = inject<DialogRef<boolean, HelmUploadDialog>>(DialogRef);
  private readonly api = inject(HelmApi);

  protected readonly archive = signal<File | null>(null);
  protected readonly provenance = signal<File | null>(null);
  protected readonly phase = signal<Phase>('choose');
  protected readonly loaded = signal(0);
  protected readonly total = signal(1);
  protected readonly result = signal<HelmPublished | null>(null);
  protected readonly failure = signal<ApiError | null>(null);
  protected readonly over = signal(false);
  protected readonly announcement = signal('');
  protected readonly running = computed(() => this.phase() === 'sending');
  protected readonly progressLabel = $localize`:@@helm.upload.progress:Upload progress`;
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

  /**
   * The files chosen: a `.prov` is the provenance file, the first other file the archive. The server reads what each is: a file that is
   * no chart is refused with the reason.
   */
  private pick(files: readonly File[]): void {
    const archive = files.find((f) => !f.name.endsWith('.prov'));
    if (!archive) return;
    this.archive.set(archive);
    this.provenance.set(files.find((f) => f.name.endsWith('.prov')) ?? null);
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
  protected versionLink(r: HelmPublished): string[] {
    return versionCommands(splitRef(this.data.repository).project, 'helm', r.name, r.version);
  }

  private progress(loaded: number, total: number): void {
    this.loaded.set(loaded);
    this.total.set(Math.max(total, 1));
  }

  protected async start(): Promise<void> {
    const archive = this.archive();
    if (!archive || this.running()) return;
    this.failure.set(null);
    this.progress(0, archive.size);
    this.phase.set('sending');
    this.abort = new AbortController();
    try {
      const r = await this.api.publish(this.data.repository, archive, this.provenance(), {
        signal: this.abort.signal,
        onProgress: (loaded, total) => this.progress(loaded, total),
      });
      this.result.set(r);
      this.phase.set('done');
      this.published = true;
      this.announcement.set($localize`:@@helm.upload.announce.completed:${r.name}:name: ${r.version}:version: is published.`);
    } catch (e) {
      if (e instanceof DOMException && e.name === 'AbortError') {
        this.phase.set('choose');
        return;
      }
      this.failure.set(asFailure(e));
      this.phase.set('refused');
      this.announcement.set($localize`:@@helm.upload.announce.refused:The upload was refused.`);
    } finally {
      this.abort = null;
    }
  }
}
