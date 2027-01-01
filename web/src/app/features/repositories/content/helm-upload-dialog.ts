import { Component, DestroyRef, computed, effect, inject, signal, untracked } from '@angular/core';
import { toSignal } from '@angular/core/rxjs-interop';
import { RouterLink } from '@angular/router';
import { HelmApi, HelmPublished, isAbort } from '../../../api/helm-api';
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
import { filter, merge, scan } from 'rxjs';

/** What the dialog is opened with (R-HELM-011): the repository the chart goes into, `<project>/<key>`. */
export interface HelmUploadData {
  readonly repository: string;
}

/** Where the dialog stands: files to choose, their bytes on their way, the answer, or a refusal of the archive. */
type Phase = 'choose' | 'sending' | 'done' | 'refused';

/**
 * Upload chart of a Helm repository (formats/helm.md R-HELM-011, Q-HELM-36): the archive `helm package` writes, chosen with a button or
 * dropped, optionally with the provenance file `helm package --sign` writes beside it. The screen reads the name and the version of the
 * archive's Chart.yaml only to address the upload; the server reads them again and runs every check of an upload (`helm-api.ts`). While
 * the bytes go the button spins and a bar shows them; the answer is the result: the version stored, with a link to its page. A refusal is
 * the error notice with every fact of the answer (R-UI-216), and the files stay chosen. A chart stored without the provenance file sent
 * with it is published: the dialog says so with the reason and takes a `.prov` for it (Q-HELM-31990). The frame is npm's
 * (`npm-upload-dialog.ts`).
 */
@Component({
  selector: 'quader-helm-upload-dialog',
  imports: [FigureText, DialogTitle, RouterLink, Busy, ErrorNotice, UploadsInFrontNotice],
  template: `
    <h2 quaderDialogTitle data-agent-form="none" i18n="@@helm.upload.title">Upload chart</h2>
    <div class="dialog-body">
      <div class="field">
        <span class="field-label" i18n="@@helm.upload.repository">Repository</span>
        <span class="target" translate="no">{{ data.repository }}</span>
      </div>

      @if (result(); as r) {
        <p class="outcome" data-testid="helm-upload-outcome">
          @if (unsigned()) {
            <ng-container i18n="@@helm.upload.completed-without">The chart is published without its provenance file:</ng-container>&ngsp;<span
              translate="no"
              >{{ r.name }} {{ r.version }}</span
            >
          } @else if (r.provenance) {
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
        @if (unsigned()) {
          @if (failure(); as f) {
            <quader-error-notice [error]="f" />
          }
          <div
            class="drop"
            [class.over]="over()"
            (dragover)="$event.preventDefault(); over.set(!running())"
            (dragleave)="over.set(false)"
            (drop)="drop($event)"
          >
            @if (provenance(); as p) {
              <span class="files">
                <span class="file"
                  ><span class="name" translate="no">{{ p.name }}</span>&ngsp;<quader-figure class="size" [figure]="size(p.size)" /></span
                >
              </span>
            }
            @if (!running()) {
              <button class="btn btn-default" type="button" (click)="provChooser.click()" i18n="@@helm.upload.choose-prov">Choose another provenance file</button>
            }
            <input
              #provChooser
              type="file"
              accept=".prov"
              class="visually-hidden"
              tabindex="-1"
              aria-hidden="true"
              data-testid="helm-provenance-file"
              (change)="choose($any($event.target).files)"
            />
          </div>
          @if (running()) {
            <progress [attr.aria-label]="progressLabel" [value]="loaded()" [max]="total()"></progress>
          } @else {
            <p class="hint" i18n="@@helm.upload.prov-hint">The .prov that helm package --sign writes beside this chart's archive.</p>
          }
        }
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
      <quader-uploads-in-front />
      <span class="visually-hidden" role="status">{{ announcement() }}</span>
    </div>
    <div class="dialog-actions">
      @if (result() && !running()) {
        <button class="btn btn-tertiary" type="button" (click)="close()" i18n="@@helm.upload.close">Close</button>
      } @else {
        @if (running()) {
          <button class="btn btn-tertiary" type="button" (click)="cancel()" i18n="@@helm.upload.cancel">Cancel upload</button>
        } @else {
          <button class="btn btn-tertiary" type="button" (click)="close()" i18n="@@helm.upload.cancel-dialog">Cancel</button>
        }
      }
      @if (unsigned()) {
        <button
          class="btn btn-confirm"
          type="button"
          [disabled]="running() || !provenance()"
          [quaderBusy]="running()"
          (click)="startProvenance()"
          i18n="@@helm.upload.start-prov"
        >
          Upload provenance file
        </button>
      } @else if (result(); as r) {
        <a class="btn btn-confirm" [routerLink]="versionLink(r)" (click)="close()" i18n="@@helm.upload.open">Open version</a>
      } @else {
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
  /** The stored chart; from then on the dialog closes as published. */
  protected readonly result = signal<HelmPublished | null>(null);
  protected readonly failure = signal<ApiError | null>(null);
  protected readonly over = signal(false);
  protected readonly announcement = signal('');
  protected readonly running = computed(() => this.phase() === 'sending');
  protected readonly progressLabel = $localize`:@@helm.upload.progress:Upload progress`;
  /** The chart is stored and the provenance file sent with it is not. */
  protected readonly unsigned = computed(() => this.result()?.provenance === false && this.provenance() !== null);
  private abort: AbortController | null = null;
  /** How often Escape or a click beside the dialog asked it to close. */
  private readonly closeAsked = toSignal(
    merge(this.ref.backdropClick, this.ref.keydownEvents.pipe(filter((e) => e.key === 'Escape' && !e.defaultPrevented))).pipe(scan((n) => n + 1, 0)),
    { initialValue: 0 },
  );

  constructor() {
    // Every way out is close(), so that the page behind learns of a stored chart whichever is taken.
    this.ref.disableClose = true;
    effect(() => {
      if (this.closeAsked() > 0) untracked(() => this.close());
    });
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
   * no chart is refused with the reason. Beside a stored chart only a provenance file is taken.
   */
  private pick(files: readonly File[]): void {
    const signature = files.find((f) => f.name.endsWith('.prov')) ?? null;
    if (this.result()) {
      if (!signature) return;
      this.provenance.set(signature);
      this.failure.set(null);
      return;
    }
    const archive = files.find((f) => !f.name.endsWith('.prov'));
    if (!archive) return;
    this.archive.set(archive);
    this.provenance.set(signature);
    this.failure.set(null);
    this.phase.set('choose');
  }

  protected close(): void {
    this.ref.close(this.result() !== null);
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
      this.failure.set(r.provenanceFailure);
      this.phase.set('done');
      this.announcement.set(
        this.unsigned()
          ? $localize`:@@helm.upload.announce.completed-without:${r.name}:name: ${r.version}:version: is published without its provenance file.`
          : $localize`:@@helm.upload.announce.completed:${r.name}:name: ${r.version}:version: is published.`,
      );
    } catch (e) {
      if (isAbort(e)) {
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

  /** Uploads the provenance file alone, beside the stored chart. */
  protected async startProvenance(): Promise<void> {
    const file = this.provenance();
    const chart = this.result();
    if (!file || !chart || this.running()) return;
    this.failure.set(null);
    this.announcement.set('');
    this.progress(0, file.size);
    this.phase.set('sending');
    this.abort = new AbortController();
    try {
      await this.api.publishProvenance(this.data.repository, chart, file, {
        signal: this.abort.signal,
        onProgress: (loaded, total) => this.progress(loaded, total),
      });
      this.result.set({ ...chart, provenance: true, provenanceFailure: null });
      this.announcement.set($localize`:@@helm.upload.announce.prov-completed:The provenance file of ${chart.name}:name: ${chart.version}:version: is published.`);
    } catch (e) {
      if (!isAbort(e)) {
        this.failure.set(asFailure(e));
        this.announcement.set($localize`:@@helm.upload.announce.prov-refused:The provenance file was refused.`);
      }
    } finally {
      this.phase.set('done');
      this.abort = null;
    }
  }
}
