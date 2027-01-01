import { Component, DestroyRef, ElementRef, Injector, afterNextRender, computed, effect, inject, signal, viewChild } from '@angular/core';
import { FormsModule } from '@angular/forms';
import { RouterLink } from '@angular/router';
import { DEFAULT_SUMMARY, HubKind, HuggingFaceApi, ModelFile } from '../../../api/huggingface-api';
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

/** What the dialog is opened with (formats/huggingface.md R-HF-037): the repository the commit goes into, `<project>/<key>`. */
export interface HuggingFaceUploadData {
  readonly repository: string;
}

/** Where the dialog stands: files to choose, their bytes on their way, the commit, or a refusal. */
type Phase = 'choose' | 'sending' | 'done' | 'refused';

/** A model's or a dataset's ID as huggingface_hub writes it: `<org>/<name>`. */
const MODEL_ID = /^[A-Za-z0-9][A-Za-z0-9._-]*\/[A-Za-z0-9][A-Za-z0-9._-]*$/;
/** How many of the chosen files the dialog names; the rest it counts. */
const LISTED = 8;

/**
 * Upload files of a Hugging Face repository (formats/huggingface.md R-HF-037, R-HF-049, Q-HF-113, Q-HF-150, Q-UI-2124): one commit of the
 * chosen files on a branch, `main` in the field. The files are a model's or a dataset's, **Model** chosen. Files are chosen with a button or
 * dropped, and a folder is chosen whole: its files keep their paths below it. The model or the dataset is created on its first upload, a
 * branch other than `main` from `main`. The screen sends the files as `hf upload` does
 * (`huggingface-api.ts`); the server runs every check of a commit. The answer is the result: the commit, named by its branch, with a link to
 * its page, where its hash stands in the details (R-UI-283). A refusal is the error notice with every fact of the answer (R-UI-216), and
 * the files stay chosen. The frame is Go's (`go-upload-dialog.ts`).
 */
@Component({
  selector: 'quader-huggingface-upload-dialog',
  imports: [FigureText, DialogTitle, FormsModule, RouterLink, Busy, ErrorNotice, UploadsInFrontNotice],
  template: `
    <h2 quaderDialogTitle data-agent-form="none" i18n="@@hf.upload.title">Upload files</h2>
    <div class="dialog-body">
      <div class="field">
        <span class="field-label" i18n="@@hf.upload.repository">Repository</span>
        <span class="target" translate="no">{{ data.repository }}</span>
      </div>

      @if (phase() === 'done') {
        <p class="outcome" data-testid="hf-upload-outcome">
          <ng-container i18n="@@hf.upload.completed">The files are committed to</ng-container>&ngsp;<span translate="no"
            >{{ model() }}</span
          >&ngsp;<ng-container i18n="@@hf.upload.completed-branch">on the branch</ng-container>&ngsp;<span translate="no">{{ branch() }}</span
          >.
        </p>
      } @else {
        <div class="field">
          <span class="field-label" id="hf-upload-kind" i18n="@@hf.upload.kind">Kind</span>
          <div class="segmented" role="group" aria-labelledby="hf-upload-kind" data-testid="hf-upload-kind">
            <button
              class="btn btn-default"
              type="button"
              [disabled]="running()"
              [attr.aria-pressed]="kind() === 'model'"
              (click)="kind.set('model')"
              i18n="@@hf.upload.kind.model"
            >
              Model
            </button>
            <button
              class="btn btn-default"
              type="button"
              [disabled]="running()"
              [attr.aria-pressed]="kind() === 'dataset'"
              (click)="kind.set('dataset')"
              i18n="@@hf.upload.kind.dataset"
            >
              Dataset
            </button>
          </div>
        </div>
        <div class="field">
          <label class="field-label" for="hf-upload-model" i18n="@@hf.upload.id">ID</label>
          <input
            id="hf-upload-model"
            class="text-input field-w-name"
            translate="no"
            autocomplete="off"
            spellcheck="false"
            [disabled]="running()"
            [ngModel]="model()"
            (ngModelChange)="model.set($event)"
            [attr.aria-invalid]="modelInvalid() ? 'true' : null"
            aria-describedby="hf-upload-model-hint"
          />
          @if (kind() === 'dataset') {
            <span class="hint" id="hf-upload-model-hint" i18n="@@hf.upload.dataset-hint"
              >The dataset's ID, organization/name. A dataset that does not exist yet is created.</span
            >
          } @else {
            <span class="hint" id="hf-upload-model-hint" i18n="@@hf.upload.model-hint"
              >The model's ID, organization/name. A model that does not exist yet is created.</span
            >
          }
        </div>
        <div class="field">
          <label class="field-label" for="hf-upload-branch" i18n="@@hf.upload.branch">Branch</label>
          <input
            id="hf-upload-branch"
            class="text-input field-w-version"
            translate="no"
            autocomplete="off"
            spellcheck="false"
            [disabled]="running()"
            [ngModel]="branch()"
            (ngModelChange)="branch.set($event)"
            aria-describedby="hf-upload-branch-hint"
          />
          <span class="hint" id="hf-upload-branch-hint" i18n="@@hf.upload.branch-hint">A branch that does not exist yet starts from main.</span>
        </div>
        <div class="field">
          <label class="field-label" for="hf-upload-summary" i18n="@@hf.upload.summary">Summary</label>
          <input
            id="hf-upload-summary"
            class="text-input field-w-full"
            autocomplete="off"
            maxlength="1024"
            [disabled]="running()"
            [ngModel]="summary()"
            (ngModelChange)="summary.set($event)"
            aria-describedby="hf-upload-summary-hint"
          />
          @if (kind() === 'dataset') {
            <span class="hint" id="hf-upload-summary-hint" i18n="@@hf.upload.dataset-summary-hint">The commit's message in the dataset's history.</span>
          } @else {
            <span class="hint" id="hf-upload-summary-hint" i18n="@@hf.upload.summary-hint">The commit's message in the model's history.</span>
          }
        </div>
        <div
          class="drop"
          [class.over]="over()"
          (dragover)="$event.preventDefault(); over.set(!running())"
          (dragleave)="over.set(false)"
          (drop)="drop($event)"
        >
          @if (files().length > 0) {
            <span class="files" data-testid="hf-upload-files">
              @for (f of listed(); track f.path) {
                <span class="file"
                  ><span class="name" translate="no">{{ f.path }}</span>&ngsp;<quader-figure class="size" [figure]="size(f.file.size)" /></span
                >
              }
              @if (unlisted() > 0) {
                <span class="more" i18n="@@hf.upload.more">and {{ unlisted() }}&nbsp;more</span>
              }
            </span>
            @if (!running()) {
              <span class="choices">
                <button class="btn btn-default" type="button" (click)="chooser.click()" i18n="@@hf.upload.choose-other">Choose other files</button>
                <button class="btn btn-default" type="button" (click)="folder.click()" i18n="@@hf.upload.choose-folder">Choose a folder</button>
              </span>
            }
          } @else {
            <span i18n="@@hf.upload.drop">Drop the files here, or</span>
            <span class="choices">
              <button class="btn btn-default" type="button" (click)="chooser.click()" i18n="@@hf.upload.choose">Choose files</button>
              <button class="btn btn-default" type="button" (click)="folder.click()" i18n="@@hf.upload.choose-folder">Choose a folder</button>
            </span>
          }
          <input
            #chooser
            type="file"
            multiple
            class="visually-hidden"
            tabindex="-1"
            aria-hidden="true"
            data-testid="hf-upload-chooser"
            (change)="choose($any($event.target).files)"
          />
          <input
            #folder
            type="file"
            webkitdirectory
            class="visually-hidden"
            tabindex="-1"
            aria-hidden="true"
            data-testid="hf-upload-folder"
            (change)="choose($any($event.target).files)"
          />
        </div>
        @if (running()) {
          <progress [attr.aria-label]="progressLabel" [value]="loaded()" [max]="total()"></progress>
          @if (hashing(); as path) {
            <p class="hint" data-testid="hf-upload-hashing" i18n="@@hf.upload.hashing"
              >Computing the checksum of <span class="with-stop"><span translate="no">{{ path }}</span>…</span></p
            >
          }
        } @else {
          <p class="hint" i18n="@@hf.upload.hint"
            >One commit of the files. A file above 10&nbsp;MB goes by LFS; a file at a path the branch holds is replaced.</p
          >
        }
        @if (failure(); as f) {
          <quader-error-notice [error]="f" />
        }
        <!-- The end of what the upload shows: brought into view when its progress or its refusal appears below the files. -->
        <span #answered></span>
      }
      <quader-uploads-in-front />
      <span class="visually-hidden" role="status">{{ announcement() }}</span>
    </div>
    <div class="dialog-actions">
      @if (phase() === 'done') {
        <button class="btn btn-tertiary" type="button" (click)="close()" i18n="@@hf.upload.close">Close</button>
        <a class="btn btn-confirm" [routerLink]="commitLink()" (click)="close()" i18n="@@hf.upload.open">Open commit</a>
      } @else {
        @if (running()) {
          <button class="btn btn-tertiary" type="button" (click)="cancel()" i18n="@@hf.upload.cancel">Cancel upload</button>
        } @else {
          <button class="btn btn-tertiary" type="button" (click)="close()" i18n="@@hf.upload.cancel-dialog">Cancel</button>
        }
        <button class="btn btn-confirm" type="button" [disabled]="!ready()" [quaderBusy]="running()" (click)="start()" i18n="@@hf.upload.start">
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
    .segmented {
      align-self: flex-start;
    }
    /* The buttons stand on the first line of the files' names, which may wrap (the layout check's on-line rule). */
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
    .choices {
      display: flex;
      flex-wrap: wrap;
      gap: var(--quader-space-2);
    }
    .files {
      display: flex;
      flex-direction: column;
      gap: var(--quader-space-2);
      flex: 1 1 12rem;
      min-inline-size: 0;
    }
    /* A file's path over its size, as npm's upload has them: a size never breaks in two. */
    .file {
      display: flex;
      flex-direction: column;
      min-inline-size: 0;
    }
    .name {
      overflow-wrap: anywhere;
    }
    .size,
    .more {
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
export class HuggingFaceUploadDialog {
  protected readonly data = inject<HuggingFaceUploadData>(DIALOG_DATA);
  private readonly ref = inject<DialogRef<boolean, HuggingFaceUploadDialog>>(DialogRef);
  private readonly api = inject(HuggingFaceApi);

  /** What the files are: a model's, or a dataset's (Q-HF-150). */
  protected readonly kind = signal<HubKind>('model');
  protected readonly model = signal('');
  protected readonly branch = signal('main');
  protected readonly summary = signal(DEFAULT_SUMMARY);
  protected readonly files = signal<readonly ModelFile[]>([]);
  protected readonly phase = signal<Phase>('choose');
  protected readonly loaded = signal(0);
  protected readonly total = signal(1);
  protected readonly commit = signal('');
  protected readonly failure = signal<ApiError | null>(null);
  protected readonly over = signal(false);
  protected readonly announcement = signal('');
  protected readonly running = computed(() => this.phase() === 'sending');
  protected readonly listed = computed(() => this.files().slice(0, LISTED));
  protected readonly unlisted = computed(() => Math.max(this.files().length - LISTED, 0));
  /** A model's ID typed that is no `<org>/<name>`. */
  protected readonly modelInvalid = computed(() => this.model().trim() !== '' && !MODEL_ID.test(this.model().trim()));
  protected readonly ready = computed(
    () => !this.running() && this.files().length > 0 && MODEL_ID.test(this.model().trim()) && this.branch().trim() !== '',
  );
  /** The path of the file being hashed before it is sent (Q-HF-135), or null. */
  protected readonly hashing = signal<string | null>(null);
  /** The bar counts a file by LFS twice, hashed and sent (Q-HF-135). */
  protected readonly progressLabel = $localize`:@@hf.upload.progress:Progress of the checksums and the upload`;
  private committed = false;
  private abort: AbortController | null = null;
  private readonly answered = viewChild<ElementRef<HTMLElement>>('answered');
  private readonly injector = inject(Injector);

  constructor() {
    // The progress, the file being hashed and a refusal stand below the files: they are brought into view, so the dialog's one scroll
    // (R-UI-215) never hides what the upload does; on a phone they stood below the dialog's actions.
    effect(() => {
      if (this.phase() === 'choose' || this.phase() === 'done') return;
      this.hashing();
      afterNextRender(() => this.answered()?.nativeElement.scrollIntoView?.({ block: 'nearest' }), { injector: this.injector });
    });
    // A dialog closed while the bytes go stops the transfer; a commit that was not made stores nothing a reader sees (R-HF-027).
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

  /** The files chosen replace the ones before; a folder's files keep their paths below the folder (`webkitRelativePath`). */
  private pick(chosen: readonly File[]): void {
    if (chosen.length === 0) return;
    this.files.set(chosen.map((file) => ({ path: pathIn(file), file })));
    this.failure.set(null);
    this.phase.set('choose');
  }

  protected close(): void {
    this.ref.close(this.committed);
  }

  protected cancel(): void {
    this.abort?.abort();
  }

  /** The commit's page in the repository's project (R-HF-037, R-UI-111); a dataset's package is `datasets/<org>/<name>` (R-HF-049). */
  protected commitLink(): string[] {
    const id = this.model().trim();
    return versionCommands(splitRef(this.data.repository).project, 'huggingface', this.kind() === 'dataset' ? `datasets/${id}` : id, this.commit());
  }

  private progress(loaded: number, total: number): void {
    this.loaded.set(loaded);
    this.total.set(Math.max(total, 1));
  }

  protected async start(): Promise<void> {
    if (!this.ready()) return;
    const files = this.files();
    this.failure.set(null);
    this.progress(0, files.reduce((n, f) => n + f.file.size, 0));
    this.phase.set('sending');
    this.abort = new AbortController();
    try {
      const r = await this.api.upload(
        this.data.repository,
        { kind: this.kind(), model: this.model().trim(), branch: this.branch().trim(), summary: this.summary(), files },
        { signal: this.abort.signal, onProgress: (loaded, total) => this.progress(loaded, total), onHashing: (path) => this.hashing.set(path) },
      );
      this.commit.set(r.commit);
      this.phase.set('done');
      this.committed = true;
      this.announcement.set($localize`:@@hf.upload.announce.completed:The files are committed to ${this.model().trim()}:model:.`);
    } catch (e) {
      if (e instanceof DOMException && e.name === 'AbortError') {
        this.phase.set('choose');
        return;
      }
      this.failure.set(asFailure(e));
      this.phase.set('refused');
      this.announcement.set($localize`:@@hf.upload.announce.refused:The upload was refused.`);
    } finally {
      this.abort = null;
      this.hashing.set(null);
    }
  }
}

/** A file's path in the commit: below the folder chosen, or its name. */
export function pathIn(file: File): string {
  const relative = file.webkitRelativePath ?? '';
  const slash = relative.indexOf('/');
  return slash > 0 ? relative.slice(slash + 1) : file.name;
}
