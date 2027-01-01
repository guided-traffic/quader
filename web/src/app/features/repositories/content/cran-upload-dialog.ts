import { Component, DestroyRef, computed, inject, signal } from '@angular/core';
import { RouterLink } from '@angular/router';
import {
  CURRENT_R,
  CranApi,
  CranFacts,
  CranKind,
  CranTarget,
  cranFileName,
  cranKind,
  cranPath,
  cranTargetProblem,
  macBuilds,
  readCranFacts,
} from '../../../api/cran-api';
import { ApiError } from '../../../api/problem';
import { splitRef } from '../../../api/repositories-api';
import { asFailure } from '../../../core/http/failure';
import { ErrorNotice } from '../../../shared/error-notice';
import { Busy } from '../../../shared/ui/busy';
import { DIALOG_DATA, DialogRef, DialogTitle } from '../../../shared/ui/dialog';
import { Loading } from '../../../shared/ui/loading';
import { versionCommands } from '../../packages/package-links';
import { fileSize } from '../../../shared/file-size';
import { FigureText } from '../../../shared/ui/figure';
import { UploadsInFrontNotice } from '../../../shared/in-front';

/** What the dialog is opened with (formats/cran.md R-CRAN-013): the repository the package goes into, `<project>/<key>`. */
export interface CranUploadData {
  readonly repository: string;
}

/** Where the dialog stands: a file to choose, its bytes on their way, the answer, or a refusal. */
type Phase = 'choose' | 'sending' | 'done' | 'refused';

/** A package uploaded: its name, version and path. */
interface Uploaded {
  readonly name: string;
  readonly version: string;
  readonly path: string;
}

/**
 * Upload R package of a CRAN repository (formats/cran.md R-CRAN-013, Q-CRAN-16, Q-CRAN-62): one package file, chosen with a button or
 * dropped. The screen reads its DESCRIPTION (a `.tar.gz`, `.tgz` or `.zip`) and proposes the path R reads it at, shown before the upload:
 * a source package below `src/contrib`, a Windows binary below the R version of its Built, a macOS binary below a build of that R version,
 * chosen from the ones R uses or typed. An R 4.6 binary in xz, bzip2 or Zstandard is named by its file name, its R version, system and
 * build typed (Q-CRAN-62). Only what Built leaves open is a field. The server reads the file again and answers a path that does not fit with
 * the one that does; the answer is the package with a link to its version, a refusal the error notice. The frame is Conda's.
 */
@Component({
  selector: 'quader-cran-upload-dialog',
  imports: [FigureText, DialogTitle, RouterLink, Busy, ErrorNotice, Loading, UploadsInFrontNotice],
  template: `
    <h2 quaderDialogTitle data-agent-form="none" i18n="@@cran.upload.title">Upload R package</h2>
    <div class="dialog-body">
      <div class="field">
        <span class="field-label" i18n="@@cran.upload.repository">Repository</span>
        <span class="target" translate="no">{{ data.repository }}</span>
      </div>

      @if (phase() === 'done' && result(); as r) {
        <p class="outcome" data-testid="cran-upload-outcome">
          <ng-container i18n="@@cran.upload.completed">The package is uploaded:</ng-container>&ngsp;<span translate="no"
            >{{ r.name }} <span class="version">{{ r.version }}</span></span
          >&ngsp;<ng-container i18n="@@cran.upload.at">at</ng-container>&ngsp;<code class="path" translate="no">{{ r.path }}</code>
        </p>
        <p class="hint" i18n="@@cran.upload.index">The directory's index lists it at once.</p>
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
              <button class="btn btn-default" type="button" (click)="chooser.click()" i18n="@@cran.upload.choose-other">Choose another file</button>
            }
          } @else {
            <span i18n="@@cran.upload.drop">Drop the package file here, or</span>
            <button class="btn btn-default" type="button" (click)="chooser.click()" i18n="@@cran.upload.choose">Choose file</button>
          }
          <input
            #chooser
            type="file"
            accept=".gz,.tgz,.zip,.xz,.bz2,.zst,.zstd"
            class="visually-hidden"
            tabindex="-1"
            aria-hidden="true"
            (change)="choose($any($event.target).files)"
          />
        </div>

        @if (file() && facts() === undefined) {
          <quader-loading i18n="@@cran.upload.reading">Reading the package's DESCRIPTION.</quader-loading>
        } @else if (file() && kind() === null) {
          <p class="hint field-error" data-testid="cran-upload-not-a-package" i18n="@@cran.upload.not-a-package">
            An R package file is a source package .tar.gz, a Windows binary .zip, a macOS binary .tgz, or an R 4.6&nbsp;binary .tar.xz, .tar.bz2
            or .tar.zst, as R CMD build and R CMD INSTALL --build write them.
          </p>
        } @else if (file() && !named()) {
          <p class="hint field-error" data-testid="cran-upload-unread" i18n="@@cran.upload.unread">
            The screen could not read the package's DESCRIPTION, and the file is not named &lt;package&gt;_&lt;version&gt; as R names a
            package file.
          </p>
        } @else if (named(); as n) {
          <div class="field" data-testid="cran-upload-package">
            <span class="field-label" i18n="@@cran.upload.package">Package</span>
            <span class="target"
              ><span translate="no">{{ n.name }} <span class="version">{{ n.version }}</span></span>&ngsp;·&ngsp;{{ kindLabel() }}</span
            >
          </div>
          @if (minorOpen()) {
            <div class="field">
              <label class="field-label" for="cran-upload-minor" i18n="@@cran.upload.minor">R version</label>
              <input
                id="cran-upload-minor"
                class="text-input minor"
                autocomplete="off"
                spellcheck="false"
                translate="no"
                [disabled]="running()"
                [value]="minor()"
                [attr.aria-invalid]="problem() === 'minor' || null"
                aria-describedby="cran-upload-minor-hint"
                (input)="minor.set($any($event.target).value.trim())"
              />
              <p id="cran-upload-minor-hint" class="hint" [class.field-error]="problem() === 'minor'" i18n="@@cran.upload.minor-hint">
                The R version the binary was built for, major and minor, such as 4.6.
              </p>
            </div>
          }
          @if (kind() === 'custom') {
            <div class="field">
              <label class="field-label" for="cran-upload-system" i18n="@@cran.upload.system">System</label>
              <input
                id="cran-upload-system"
                class="text-input system"
                autocomplete="off"
                spellcheck="false"
                translate="no"
                [disabled]="running()"
                [value]="system()"
                [attr.aria-invalid]="problem() === 'system' || null"
                aria-describedby="cran-upload-system-hint"
                (input)="system.set($any($event.target).value.trim())"
              />
              <p id="cran-upload-system-hint" class="hint" [class.field-error]="problem() === 'system'" i18n="@@cran.upload.system-hint">
                The system of R's binary type &lt;system&gt;.binary.&lt;build&gt;, in lower case, such as linux.
              </p>
            </div>
          }
          @if (kind() === 'macos' || kind() === 'custom') {
            <div class="field">
              <label class="field-label" for="cran-upload-build" i18n="@@cran.upload.build">Build</label>
              <input
                id="cran-upload-build"
                class="text-input build"
                list="cran-upload-builds"
                autocomplete="off"
                spellcheck="false"
                translate="no"
                [disabled]="running()"
                [value]="build()"
                [attr.aria-invalid]="problem() === 'build' || null"
                aria-describedby="cran-upload-build-hint"
                (input)="build.set($any($event.target).value.trim())"
              />
              <datalist id="cran-upload-builds">
                @for (b of builds(); track b) {
                  <option [value]="b"></option>
                }
              </datalist>
              <p id="cran-upload-build-hint" class="hint" [class.field-error]="problem() === 'build'">
                @if (kind() === 'macos') {
                  <ng-container i18n="@@cran.upload.build-macos"
                    >The macOS build R installs binaries of, by the R version and the processor.</ng-container
                  >
                } @else {
                  <ng-container i18n="@@cran.upload.build-custom"
                    >The build of R's binary type, as R_PLATFORM_PKGTYPE names it, such as noble-x86_64.</ng-container
                  >
                }
              </p>
            </div>
          }
          <div class="field" data-testid="cran-upload-path">
            <span class="field-label" i18n="@@cran.upload.path">Path</span>
            @if (path(); as p) {
              <code class="path" translate="no">{{ p }}</code>
            } @else {
              <span class="hint" i18n="@@cran.upload.path-open">Given once the fields above are filled.</span>
            }
          </div>
        }
        @if (running()) {
          <progress [attr.aria-label]="progressLabel" [value]="sent()" [max]="total()"></progress>
        } @else if (!file()) {
          <p class="hint" i18n="@@cran.upload.hint">
            A source package or a binary, as R CMD build and R CMD INSTALL --build write it. Quader reads its DESCRIPTION and puts it where R
            reads it; a version is uploaded once.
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
        <button class="btn btn-tertiary" type="button" (click)="close()" i18n="@@cran.upload.close">Close</button>
        <a class="btn btn-confirm" [routerLink]="versionLink(r)" (click)="close()" i18n="@@cran.upload.open">Open version</a>
      } @else {
        @if (running()) {
          <button class="btn btn-tertiary" type="button" (click)="cancel()" i18n="@@cran.upload.cancel">Cancel upload</button>
        } @else {
          <button class="btn btn-tertiary" type="button" (click)="close()" i18n="@@cran.upload.cancel-dialog">Cancel</button>
        }
        <button
          class="btn btn-confirm"
          type="button"
          [disabled]="!ready()"
          [quaderBusy]="running()"
          (click)="start()"
          i18n="@@cran.upload.start"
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
    /* An R version is two short numbers (4.6). */
    .minor {
      inline-size: 6rem;
    }
    /* A system is one short word (linux), a build one short name (big-sur-x86_64, noble-x86_64). */
    .system {
      inline-size: 10rem;
      max-inline-size: 100%;
    }
    .build {
      inline-size: 14rem;
      max-inline-size: 100%;
    }
    .path {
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
    quader-loading {
      display: block;
      margin-block-end: var(--quader-space-3);
    }
    quader-error-notice {
      display: block;
      margin-block-start: var(--quader-space-3);
    }
  `,
})
export class CranUploadDialog {
  protected readonly data = inject<CranUploadData>(DIALOG_DATA);
  private readonly ref = inject<DialogRef<boolean, CranUploadDialog>>(DialogRef);
  private readonly api = inject(CranApi);

  protected readonly file = signal<File | null>(null);
  /** What the screen read of the DESCRIPTION: undefined while it reads or before a file is chosen, null where it could not. */
  protected readonly facts = signal<CranFacts | null | undefined>(undefined);
  protected readonly minor = signal('');
  protected readonly system = signal('');
  protected readonly build = signal('');
  protected readonly kind = computed<CranKind | null>(() => {
    const f = this.file();
    const facts = this.facts();
    return f && facts !== undefined ? cranKind(f.name, facts) : null;
  });
  /** The name and the version: the DESCRIPTION's, else the file name's. */
  protected readonly named = computed(() => {
    const f = this.file();
    if (!f || this.kind() === null) return null;
    const facts = this.facts();
    return facts ? { name: facts.name, version: facts.version } : cranFileName(f.name);
  });
  /** The R version is a field where Built does not give it: a binary the screen could not read. */
  protected readonly minorOpen = computed(() => this.kind() !== null && this.kind() !== 'source' && !this.facts()?.built);
  protected readonly builds = computed(() => (this.kind() === 'macos' ? macBuilds(this.minor(), this.facts()?.built?.platform ?? '') : []));
  protected readonly target = computed<CranTarget | null>(() => {
    const kind = this.kind();
    const n = this.named();
    const f = this.file();
    if (!kind || !n || !f) return null;
    return { kind, name: n.name, version: n.version, minor: this.minor(), build: this.build(), system: this.system(), file: f.name };
  });
  protected readonly problem = computed(() => {
    const t = this.target();
    return t ? cranTargetProblem(t) : null;
  });
  protected readonly path = computed(() => {
    const t = this.target();
    return t ? cranPath(t) : null;
  });
  protected readonly kindLabel = computed(() => {
    const minor = this.minor();
    switch (this.kind()) {
      case 'source':
        return $localize`:@@cran.upload.kind.source:source package`;
      case 'windows':
        return minor ? $localize`:@@cran.upload.kind.windows:Windows binary for R ${minor}:minor:` : $localize`:@@cran.upload.kind.windows-any:Windows binary`;
      case 'macos':
        return minor ? $localize`:@@cran.upload.kind.macos:macOS binary for R ${minor}:minor:` : $localize`:@@cran.upload.kind.macos-any:macOS binary`;
      default:
        return minor ? $localize`:@@cran.upload.kind.custom:binary for R ${minor}:minor:` : $localize`:@@cran.upload.kind.custom-any:binary`;
    }
  });
  protected readonly phase = signal<Phase>('choose');
  protected readonly sent = signal(0);
  protected readonly total = signal(1);
  protected readonly result = signal<Uploaded | null>(null);
  protected readonly failure = signal<ApiError | null>(null);
  protected readonly over = signal(false);
  protected readonly announcement = signal('');
  protected readonly running = computed(() => this.phase() === 'sending');
  protected readonly ready = computed(() => !this.running() && this.path() !== null);
  protected readonly progressLabel = $localize`:@@cran.upload.progress:Upload progress`;
  private published = false;
  private abort: AbortController | null = null;
  private reads = 0;

  constructor() {
    // A dialog closed while the bytes go stops the transfer, which stores nothing (R-ARCH-014).
    inject(DestroyRef).onDestroy(() => {
      if (this.running()) this.abort?.abort();
    });
  }

  protected readonly size = fileSize;

  protected choose(list: FileList | null): void {
    if (list) void this.pick(Array.from(list));
  }

  protected drop(event: DragEvent): void {
    event.preventDefault();
    this.over.set(false);
    if (!this.running()) void this.pick(Array.from(event.dataTransfer?.files ?? []));
  }

  /**
   * The file chosen, the first one, and its DESCRIPTION read; the fields take what Built leaves open, each with its default as its value:
   * the R version Quader proposes where the screen read no Built, the first build R uses for a macOS binary, the system linux for another.
   * An answer for a file chosen before is dropped.
   */
  private async pick(files: readonly File[]): Promise<void> {
    const f = files[0];
    if (!f) return;
    const read = ++this.reads;
    this.file.set(f);
    this.facts.set(undefined);
    this.failure.set(null);
    this.phase.set('choose');
    const facts = await readCranFacts(f);
    if (read !== this.reads) return;
    this.facts.set(facts);
    const kind = cranKind(f.name, facts);
    this.minor.set(facts?.built?.minor ?? (kind === 'source' ? '' : CURRENT_R));
    this.system.set(kind === 'custom' ? 'linux' : '');
    this.build.set(kind === 'macos' ? (macBuilds(this.minor(), facts?.built?.platform ?? '')[0] ?? '') : '');
  }

  protected close(): void {
    this.ref.close(this.published);
  }

  protected cancel(): void {
    this.abort?.abort();
  }

  /** The version's page in the repository's project (R-UI-111). */
  protected versionLink(r: Uploaded): string[] {
    return versionCommands(splitRef(this.data.repository).project, 'cran', r.name, r.version);
  }

  private progress(loaded: number, total: number): void {
    this.sent.set(loaded);
    this.total.set(Math.max(total, 1));
  }

  protected async start(): Promise<void> {
    const file = this.file();
    const path = this.path();
    const n = this.named();
    if (!file || !path || !n || !this.ready()) return;
    this.failure.set(null);
    this.progress(0, file.size);
    this.phase.set('sending');
    this.abort = new AbortController();
    try {
      const stored = await this.api.publish(this.data.repository, file, path, {
        signal: this.abort.signal,
        onProgress: (loaded, total) => this.progress(loaded, total),
      });
      this.result.set({ name: n.name, version: n.version, path: stored });
      this.phase.set('done');
      this.published = true;
      this.announcement.set($localize`:@@cran.upload.announce.completed:${n.name}:package: ${n.version}:version: is uploaded.`);
    } catch (e) {
      if (e instanceof DOMException && e.name === 'AbortError') {
        this.phase.set('choose');
        return;
      }
      this.failure.set(asFailure(e));
      this.phase.set('refused');
      this.announcement.set($localize`:@@cran.upload.announce.refused:The upload was refused.`);
    } finally {
      this.abort = null;
    }
  }
}
