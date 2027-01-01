import { Component, DestroyRef, computed, inject, signal } from '@angular/core';
import { RouterLink } from '@angular/router';
import { DebApi, DebPublished } from '../../../api/deb-api';
import { IndexStateApi, IndexUnit } from '../../../api/index-state-api';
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

/** What the dialog is opened with (R-DEB-006): the repository the package goes into, `<project>/<key>`. */
export interface DebUploadData {
  readonly repository: string;
}

/** Where the dialog stands: a file to choose, its bytes on their way, the answer, or a refusal. */
type Phase = 'choose' | 'sending' | 'done' | 'refused';

/** The suite a new dialog holds in an empty repository, and the component it always holds (R-DEB-006's example, Q-DEB-152). */
export const DEFAULT_DISTRIBUTION = 'stable';
export const DEFAULT_COMPONENT = 'main';

/** The names a field holds, several separated by commas (Q-DEB-153): each trimmed, the empty ones left out. */
export function namesOf(field: string): string[] {
  return field
    .split(',')
    .map((n) => n.trim())
    .filter((n) => n !== '');
}

/**
 * The suite a new dialog holds (Q-DEB-152): the one published last, where the repository's uploads went most recently; the first by
 * name among those of one time; `stable` in a repository without a published suite.
 */
export function latestSuite(suites: readonly IndexUnit[]): string {
  let best: IndexUnit | null = null;
  for (const s of suites) {
    if (!s.publishedAt) continue;
    if (!best || s.publishedAt > best.publishedAt!) best = s;
  }
  return best?.unit ?? DEFAULT_DISTRIBUTION;
}

/**
 * Upload package of a Debian repository (formats/debian.md R-DEB-006, Q-DEB-152): one `.deb`, chosen with a button or dropped, the
 * distribution and the component it is listed in, and the result of the upload route. The fields hold their values from the start: the
 * suite published last and `main`; the repository's suites and the components the chosen suite lists are offered, and a new name may be
 * typed. Several suites or components are separated by commas (Q-DEB-153); the upload route decides what one request may name, and its
 * refusal is the error notice. Nothing of the file is read here but its name and its size: the server reads the name, the version and the architecture from
 * its control file and runs every check of the route. The answer is the result, the package with the suites and components it is listed
 * in and a link to its version; a refusal is the error notice with every fact of the answer (R-UI-216), and the file stays chosen. The
 * frame is NuGet's Upload package (`nuget-upload-dialog.ts`, Q-UI-1364).
 */
@Component({
  selector: 'quader-deb-upload-dialog',
  imports: [FigureText, DialogTitle, RouterLink, Busy, ErrorNotice, Loading, UploadsInFrontNotice],
  template: `
    <h2 quaderDialogTitle data-agent-form="none" i18n="@@deb.upload.title">Upload package</h2>
    <div class="dialog-body">
      <div class="field">
        <span class="field-label" i18n="@@deb.upload.repository">Repository</span>
        <span class="target" translate="no">{{ data.repository }}</span>
      </div>

      @if (phase() === 'done' && result(); as r) {
        <p class="outcome" data-testid="deb-upload-outcome">
          <ng-container i18n="@@deb.upload.completed">The package is stored:</ng-container>&ngsp;<span translate="no"
            >{{ r.package }} {{ r.version }} ({{ r.architecture }})</span
          >
        </p>
        <p class="hint">
          <ng-container i18n="@@deb.upload.listed">Listed in</ng-container>&ngsp;<span class="with-stop" translate="no">{{ listed(r) }}.</span
          >&ngsp;<ng-container i18n="@@deb.upload.index">The index lists it within seconds.</ng-container>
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
              ><span class="name" translate="no">{{ f.name }}</span><quader-figure class="size" [figure]="size(f.size)" /></span
            >
            @if (!running()) {
              <button class="btn btn-default" type="button" (click)="chooser.click()" i18n="@@deb.upload.choose-other">Choose another file</button>
            }
          } @else {
            <span i18n="@@deb.upload.drop">Drop the .deb here, or</span>
            <button class="btn btn-default" type="button" (click)="chooser.click()" i18n="@@deb.upload.choose">Choose file</button>
          }
          <input
            #chooser
            type="file"
            accept=".deb"
            class="visually-hidden"
            tabindex="-1"
            aria-hidden="true"
            (change)="choose($any($event.target).files)"
          />
        </div>
        @if (suites() === null) {
          <quader-loading i18n="@@deb.upload.loading">Loading the repository's suites.</quader-loading>
        } @else {
          <div class="coordinates">
            <div class="field">
              <label class="field-label" for="deb-upload-distribution" i18n="@@deb.upload.distribution">Suite</label>
              <input
                id="deb-upload-distribution"
                class="text-input"
                list="deb-upload-distributions"
                autocomplete="off"
                spellcheck="false"
                translate="no"
                [disabled]="running()"
                [value]="distribution()"
                (input)="distribution.set($any($event.target).value)"
              />
              <datalist id="deb-upload-distributions">
                @for (s of suites(); track s.unit) {
                  <option [value]="s.unit"></option>
                }
              </datalist>
            </div>
            <div class="field">
              <label class="field-label" for="deb-upload-component" i18n="@@deb.upload.component">Component</label>
              <input
                id="deb-upload-component"
                class="text-input"
                list="deb-upload-components"
                autocomplete="off"
                spellcheck="false"
                translate="no"
                [disabled]="running()"
                [value]="component()"
                (input)="component.set($any($event.target).value)"
              />
              <datalist id="deb-upload-components">
                @for (c of components(); track c) {
                  <option [value]="c"></option>
                }
              </datalist>
            </div>
          </div>
        }
        @if (running()) {
          <progress [attr.aria-label]="progressLabel" [value]="loaded()" [max]="total()"></progress>
        } @else {
          <p class="hint" i18n="@@deb.upload.hint">
            The .deb that dpkg-deb or debuild makes. Quader reads the name, the version and the architecture from the package; a new
            suite or component starts with its first package. Several suites or components are separated by commas.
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
        <button class="btn btn-tertiary" type="button" (click)="close()" i18n="@@deb.upload.close">Close</button>
        <a class="btn btn-confirm" [routerLink]="versionLink(r)" (click)="close()" i18n="@@deb.upload.open">Open version</a>
      } @else {
        @if (running()) {
          <button class="btn btn-tertiary" type="button" (click)="cancel()" i18n="@@deb.upload.cancel">Cancel upload</button>
        } @else {
          <button class="btn btn-tertiary" type="button" (click)="close()" i18n="@@deb.upload.cancel-dialog">Cancel</button>
        }
        <button
          class="btn btn-confirm"
          type="button"
          [disabled]="!ready()"
          [quaderBusy]="running()"
          (click)="start()"
          i18n="@@deb.upload.start"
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
      margin-block-end: var(--quader-space-3);
    }
    .drop.over {
      border-color: var(--quader-accent);
    }
    /* A file's name over its size, as the other uploads have them: a size never breaks in two. */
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
    /* A suite's and a component's name are short words: each field is as wide as one, side by side where they fit. */
    .coordinates {
      display: flex;
      flex-wrap: wrap;
      column-gap: var(--quader-space-4);
    }
    .coordinates .field {
      flex: 0 1 14rem;
      min-inline-size: 0;
    }
    .coordinates .text-input {
      inline-size: 100%;
    }
    progress {
      inline-size: 100%;
      margin-block-end: var(--quader-space-3);
    }
    .hint {
      margin-block: 0 var(--quader-space-3);
    }
    .outcome {
      margin-block: 0 var(--quader-space-2);
      overflow-wrap: anywhere;
    }
    quader-error-notice {
      display: block;
      margin-block-start: var(--quader-space-3);
    }
  `,
})
export class DebUploadDialog {
  protected readonly data = inject<DebUploadData>(DIALOG_DATA);
  private readonly ref = inject<DialogRef<boolean, DebUploadDialog>>(DialogRef);
  private readonly api = inject(DebApi);
  private readonly index = inject(IndexStateApi);

  protected readonly file = signal<File | null>(null);
  /** The repository's suites as the index state names them; null while they load, empty when there are none or the read failed. */
  protected readonly suites = signal<readonly IndexUnit[] | null>(null);
  protected readonly distribution = signal(DEFAULT_DISTRIBUTION);
  protected readonly component = signal(DEFAULT_COMPONENT);
  /** The components the chosen suites list, each once and by name, with `main`, the one a new dialog holds. */
  protected readonly components = computed(() => {
    const chosen = namesOf(this.distribution());
    const listed = new Set((this.suites() ?? []).filter((s) => chosen.includes(s.unit)).flatMap((s) => s.deb?.components ?? []));
    listed.add(DEFAULT_COMPONENT);
    return [...listed].sort();
  });
  protected readonly phase = signal<Phase>('choose');
  protected readonly loaded = signal(0);
  protected readonly total = signal(1);
  protected readonly result = signal<DebPublished | null>(null);
  protected readonly failure = signal<ApiError | null>(null);
  protected readonly over = signal(false);
  protected readonly announcement = signal('');
  protected readonly running = computed(() => this.phase() === 'sending');
  protected readonly ready = computed(
    () =>
      !this.running() &&
      this.suites() !== null &&
      this.file() !== null &&
      namesOf(this.distribution()).length > 0 &&
      namesOf(this.component()).length > 0,
  );
  protected readonly progressLabel = $localize`:@@deb.upload.progress:Upload progress`;
  private published = false;
  private abort: AbortController | null = null;

  constructor() {
    // A dialog closed while the bytes go stops the transfer, which stores nothing (R-ARCH-014).
    inject(DestroyRef).onDestroy(() => {
      if (this.running()) this.abort?.abort();
    });
    void this.loadSuites();
  }

  /** The suites to offer and the one the field holds. A read that fails leaves `stable` and no offers: the upload does not need them. */
  private async loadSuites(): Promise<void> {
    try {
      const state = await this.index.state(this.data.repository);
      this.distribution.set(latestSuite(state.units));
      this.suites.set(state.units);
    } catch {
      this.suites.set([]);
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

  /** The suites and components the file is listed in, `stable/main`, in the answer's order. */
  protected listed(r: DebPublished): string {
    return r.coordinates.map((c) => `${c.distribution}/${c.component}`).join(', ');
  }

  /** The version's page in the repository's project (R-UI-111). */
  protected versionLink(r: DebPublished): string[] {
    return versionCommands(splitRef(this.data.repository).project, 'deb', r.package, r.version);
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
        { distribution: namesOf(this.distribution()).join(','), component: namesOf(this.component()).join(',') },
        { signal: this.abort.signal, onProgress: (loaded, total) => this.progress(loaded, total) },
      );
      this.result.set(r);
      this.phase.set('done');
      this.published = true;
      this.announcement.set($localize`:@@deb.upload.announce.completed:${r.package}:package: ${r.version}:version: is stored.`);
    } catch (e) {
      if (e instanceof DOMException && e.name === 'AbortError') {
        this.phase.set('choose');
        return;
      }
      this.failure.set(asFailure(e));
      this.phase.set('refused');
      this.announcement.set($localize`:@@deb.upload.announce.refused:The upload was refused.`);
    } finally {
      this.abort = null;
    }
  }
}
