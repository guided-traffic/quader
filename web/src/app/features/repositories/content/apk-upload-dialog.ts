import { Component, DestroyRef, computed, inject, signal } from '@angular/core';
import { RouterLink } from '@angular/router';
import { ApkApi, ApkPublished, apkFileName, directoriesOf } from '../../../api/apk-api';
import { IndexStateApi } from '../../../api/index-state-api';
import { ApiError } from '../../../api/problem';
import { RepositoriesApi, isConsumerView, repoRef, splitRef } from '../../../api/repositories-api';
import { asFailure } from '../../../core/http/failure';
import { ErrorNotice } from '../../../shared/error-notice';
import { Busy } from '../../../shared/ui/busy';
import { DIALOG_DATA, DialogRef, DialogTitle } from '../../../shared/ui/dialog';
import { Loading } from '../../../shared/ui/loading';
import { versionCommands } from '../../packages/package-links';
import { fileSize } from '../../../shared/file-size';
import { FigureText } from '../../../shared/ui/figure';
import { UploadsInFrontNotice } from '../../../shared/in-front';

/** What the dialog is opened with (formats/alpine.md R-APK-022): the repository the package goes into, `<project>/<key>`. */
export interface ApkUploadData {
  readonly repository: string;
}

/** Where the dialog stands: a file to choose, its bytes on their way, the answer, or a refusal. */
type Phase = 'choose' | 'sending' | 'done' | 'refused';

/** The architectures Alpine builds for, offered beside the repository's own (formats/alpine.md R-APK-005). */
export const APK_ARCHES: readonly string[] = ['x86_64', 'aarch64', 'armv7', 'armhf', 'x86', 'ppc64le', 's390x', 'riscv64', 'loongarch64'];

/** The architecture in the field of an empty repository: the one most hosts run. */
const FIRST_ARCH = 'x86_64';

/** A directory or an architecture name of the layout (R-APK-002): 1 to 64 characters of [A-Za-z0-9._+-], a letter or a digit first. */
const NAME = /^[A-Za-z0-9][A-Za-z0-9._+-]{0,63}$/;
/** The directories a path holds above the architecture directory at most (R-APK-002). */
const MAX_DIRECTORIES = 6;

/**
 * Why a directory, an architecture or a file name cannot take an upload (formats/alpine.md R-APK-002, R-APK-013), or null: a directory
 * is up to six names of letters, digits and `._+-`; the architecture one such name and not `noarch`, which no host reads (a noarch
 * package goes into the directory of each architecture that installs it); the file `<name>-<version>.apk` as abuild names it. The server
 * holds the layout and the package to its path whatever the dialog says; the dialog says it before a byte is sent.
 */
export function apkProblem(directory: string, arch: string, file: string | null): 'directory' | 'arch' | 'noarch' | 'file' | null {
  const dirs = directoriesOf(directory);
  if (dirs.length > MAX_DIRECTORIES || dirs.some((d) => !NAME.test(d))) return 'directory';
  if (arch === 'noarch') return 'noarch';
  if (!NAME.test(arch)) return 'arch';
  if (file !== null && apkFileName(file) === null) return 'file';
  return null;
}

/**
 * Upload package of an apk repository (formats/alpine.md R-APK-013, R-APK-022): one `.apk`, chosen with a button or dropped, the directory
 * the hosts' line names (`v3.25/main`) and the architecture directory below it. Both fields hold the directory published last and offer
 * the repository's directories and architectures; a new one may be typed. The server reads the package's name, version and architecture
 * from the file and runs every check of the publish; the answer is the package and its directory with a link to its version, a refusal
 * the error notice. A virtual repository's upload goes to its deployment target, whose directories count. The frame is RPM's Upload
 * package (`rpm-upload-dialog.ts`).
 */
@Component({
  selector: 'quader-apk-upload-dialog',
  imports: [FigureText, DialogTitle, RouterLink, Busy, ErrorNotice, Loading, UploadsInFrontNotice],
  template: `
    <h2 quaderDialogTitle data-agent-form="none" i18n="@@apk.upload.title">Upload package</h2>
    <div class="dialog-body">
      <div class="field">
        <span class="field-label" i18n="@@apk.upload.repository">Repository</span>
        <span class="target" translate="no">{{ data.repository }}</span>
      </div>

      @if (phase() === 'done' && result(); as r) {
        <p class="outcome" data-testid="apk-upload-outcome">
          <ng-container i18n="@@apk.upload.completed">The package is stored:</ng-container
          >&ngsp;<span translate="no">{{ r.name }} <span class="version">{{ r.version }}</span></span
          >&ngsp;<ng-container i18n="@@apk.upload.in">in</ng-container>&ngsp;<span translate="no">{{ r.directory }}</span>
        </p>
        <p class="hint" i18n="@@apk.upload.index">The directory's indexes list it within seconds.</p>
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
              <button class="btn btn-default" type="button" (click)="chooser.click()" i18n="@@apk.upload.choose-other">Choose another file</button>
            }
          } @else {
            <span i18n="@@apk.upload.drop">Drop the .apk here, or</span>
            <button class="btn btn-default" type="button" (click)="chooser.click()" i18n="@@apk.upload.choose">Choose file</button>
          }
          <input
            #chooser
            type="file"
            accept=".apk"
            class="visually-hidden"
            tabindex="-1"
            aria-hidden="true"
            (change)="choose($any($event.target).files)"
          />
        </div>
        @if (problem() === 'file') {
          <p class="hint field-error" i18n="@@apk.upload.file-name">An apk package is named &lt;name&gt;-&lt;version&gt;.apk, as abuild names it.</p>
        }
        @if (!loaded()) {
          <quader-loading i18n="@@apk.upload.loading">Loading the repository's directories.</quader-loading>
        } @else {
          <div class="field">
            <label class="field-label" for="apk-upload-directory" i18n="@@apk.upload.directory">Directory</label>
            <input
              id="apk-upload-directory"
              class="text-input directory"
              list="apk-upload-directories"
              autocomplete="off"
              spellcheck="false"
              translate="no"
              placeholder="v3.25/main"
              [disabled]="running()"
              [value]="directory()"
              [attr.aria-invalid]="problem() === 'directory' || null"
              aria-describedby="apk-upload-directory-hint"
              (input)="directory.set($any($event.target).value)"
            />
            <datalist id="apk-upload-directories">
              @for (d of directories(); track d) {
                <option [value]="d"></option>
              }
            </datalist>
            <p id="apk-upload-directory-hint" class="hint" [class.field-error]="problem() === 'directory'">
              @if (problem() === 'directory') {
                <ng-container i18n="@@apk.upload.directory-shape">Up to six folders, each of letters, digits and ._+-, a letter or a digit first.</ng-container>
              } @else if (top()) {
                <ng-container i18n="@@apk.upload.directory-top"
                  >The package goes into the repository's top: a host reads it with a line that names no directory.</ng-container
                >
              } @else {
                <ng-container i18n="@@apk.upload.directory-hint"
                  >The directory your hosts' line in /etc/apk/repositories names after the repository's address, such as v3.25/main for
                  Alpine 3.25.</ng-container
                >
              }
            </p>
          </div>
          <div class="field">
            <label class="field-label" for="apk-upload-arch" i18n="@@apk.upload.arch">Architecture</label>
            <input
              id="apk-upload-arch"
              class="text-input arch"
              list="apk-upload-arches"
              autocomplete="off"
              spellcheck="false"
              translate="no"
              [disabled]="running()"
              [value]="arch()"
              [attr.aria-invalid]="problem() === 'arch' || problem() === 'noarch' || null"
              aria-describedby="apk-upload-arch-hint"
              (input)="arch.set($any($event.target).value.trim())"
            />
            <datalist id="apk-upload-arches">
              @for (a of arches(); track a) {
                <option [value]="a"></option>
              }
            </datalist>
            <p id="apk-upload-arch-hint" class="hint" [class.field-error]="problem() === 'arch' || problem() === 'noarch'">
              @switch (problem()) {
                @case ('arch') {
                  <ng-container i18n="@@apk.upload.arch-shape">An architecture is one name of letters, digits and ._+-, such as x86_64.</ng-container>
                }
                @case ('noarch') {
                  <ng-container i18n="@@apk.upload.arch-noarch"
                    >apk reads the directory of the host's architecture: upload a noarch package into each one, such as x86_64.</ng-container
                  >
                }
                @default {
                  <ng-container i18n="@@apk.upload.arch-hint"
                    >The architecture the package is built for. A noarch package goes into the directory of each architecture that installs
                    it, one upload each.</ng-container
                  >
                }
              }
            </p>
          </div>
        }
        @if (running()) {
          <progress [attr.aria-label]="progressLabel" [value]="sent()" [max]="total()"></progress>
        } @else {
          <p class="hint" i18n="@@apk.upload.hint">
            The .apk that abuild makes, v2 or v3. Quader reads the name, the version and the architecture from the package; a new directory
            starts with its first package.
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
        <button class="btn btn-tertiary" type="button" (click)="close()" i18n="@@apk.upload.close">Close</button>
        @if (r.version !== '') {
          <a class="btn btn-confirm" [routerLink]="versionLink(r)" (click)="close()" i18n="@@apk.upload.open">Open version</a>
        }
      } @else {
        @if (running()) {
          <button class="btn btn-tertiary" type="button" (click)="cancel()" i18n="@@apk.upload.cancel">Cancel upload</button>
        } @else {
          <button class="btn btn-tertiary" type="button" (click)="close()" i18n="@@apk.upload.cancel-dialog">Cancel</button>
        }
        <button
          class="btn btn-confirm"
          type="button"
          [disabled]="!ready()"
          [quaderBusy]="running()"
          (click)="start()"
          i18n="@@apk.upload.start"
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
    /* A directory is a few short names (v3.25/main); an architecture one (x86_64, loongarch64). */
    .directory {
      inline-size: 20rem;
      max-inline-size: 100%;
    }
    .arch {
      inline-size: 12rem;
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
    /* A version is one word: 1.4.3-r0 never breaks at its hyphen. */
    .version {
      white-space: nowrap;
    }
    quader-error-notice {
      display: block;
      margin-block-start: var(--quader-space-3);
    }
  `,
})
export class ApkUploadDialog {
  protected readonly data = inject<ApkUploadData>(DIALOG_DATA);
  private readonly ref = inject<DialogRef<boolean, ApkUploadDialog>>(DialogRef);
  private readonly api = inject(ApkApi);
  private readonly index = inject(IndexStateApi);
  private readonly repositories = inject(RepositoriesApi);

  protected readonly file = signal<File | null>(null);
  /** Whether the repository's directories are read; the fields wait for them, so the directory published last stands in them. */
  protected readonly loaded = signal(false);
  /** The directories above the architecture directories, and the architectures, the one published last first (R-APK-009's units). */
  protected readonly directories = signal<readonly string[]>([]);
  protected readonly arches = signal<readonly string[]>(APK_ARCHES);
  protected readonly directory = signal('');
  protected readonly arch = signal(FIRST_ARCH);
  protected readonly top = computed(() => directoriesOf(this.directory()).length === 0);
  protected readonly problem = computed(() => apkProblem(this.directory(), this.arch(), this.file()?.name ?? null));
  protected readonly phase = signal<Phase>('choose');
  protected readonly sent = signal(0);
  protected readonly total = signal(1);
  protected readonly result = signal<ApkPublished | null>(null);
  protected readonly failure = signal<ApiError | null>(null);
  protected readonly over = signal(false);
  protected readonly announcement = signal('');
  protected readonly running = computed(() => this.phase() === 'sending');
  protected readonly ready = computed(() => !this.running() && this.loaded() && this.file() !== null && this.problem() === null);
  protected readonly progressLabel = $localize`:@@apk.upload.progress:Upload progress`;
  private published = false;
  private abort: AbortController | null = null;

  constructor() {
    // A dialog closed while the bytes go stops the transfer, which stores nothing (R-ARCH-014).
    inject(DestroyRef).onDestroy(() => {
      if (this.running()) this.abort?.abort();
    });
    void this.loadDirectories();
  }

  /**
   * The architecture directories of the repository the package goes into, this one or a virtual one's deployment target, as its index
   * state names them (each a unit, R-APK-009): the fields take the one published last, cut into the directory above and the architecture,
   * and offer the others. A caller who may not manage a virtual repository reads its consumer view, without the target: the read of the
   * virtual's index state then answers nothing, and so does any read that fails; the fields stay as they are and the server decides.
   */
  private async loadDirectories(): Promise<void> {
    try {
      let ref = this.data.repository;
      const { value: repo } = await this.repositories.get(ref);
      if (!isConsumerView(repo) && repo.class === 'virtual' && repo.virtual?.deployTarget) {
        ref = repoRef(splitRef(ref).project, repo.virtual.deployTarget);
      }
      const units = (await this.index.state(ref).catch(() => ({ units: [] }))).units;
      const byPublish = [...units].sort((a, b) => (b.publishedAt ?? '').localeCompare(a.publishedAt ?? ''));
      const split = byPublish.map((u) => directoriesOf(u.unit)).filter((d) => d.length > 0);
      const unique = (xs: readonly string[]) => [...new Set(xs)];
      this.directories.set(unique(split.map((d) => d.slice(0, -1).join('/'))).filter((d) => d !== ''));
      this.arches.set(unique([...split.map((d) => d[d.length - 1]!), ...APK_ARCHES]));
      const last = split[0];
      if (last) {
        this.directory.set(last.slice(0, -1).join('/'));
        this.arch.set(last[last.length - 1]!);
      }
    } catch {
      // The fields stay empty and offer Alpine's architectures; the server holds the path.
    } finally {
      this.loaded.set(true);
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
  protected versionLink(r: ApkPublished): string[] {
    return versionCommands(splitRef(this.data.repository).project, 'apk', r.name, r.version);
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
      const r = await this.api.publish(this.data.repository, file, directoriesOf(this.directory()).join('/'), this.arch(), {
        signal: this.abort.signal,
        onProgress: (loaded, total) => this.progress(loaded, total),
      });
      this.result.set(r);
      this.phase.set('done');
      this.published = true;
      this.announcement.set($localize`:@@apk.upload.announce.completed:${r.name}:package: ${r.version}:version: is stored.`);
    } catch (e) {
      if (e instanceof DOMException && e.name === 'AbortError') {
        this.phase.set('choose');
        return;
      }
      this.failure.set(asFailure(e));
      this.phase.set('refused');
      this.announcement.set($localize`:@@apk.upload.announce.refused:The upload was refused.`);
    } finally {
      this.abort = null;
    }
  }
}
