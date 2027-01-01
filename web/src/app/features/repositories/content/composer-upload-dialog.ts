import { Component, DestroyRef, computed, inject, signal } from '@angular/core';
import { RouterLink } from '@angular/router';
import { ComposerApi, ComposerPublished } from '../../../api/composer-api';
import { ComposerManifest, readComposerManifest } from '../../../api/composer-archive';
import { ApiError } from '../../../api/problem';
import { splitRef } from '../../../api/repositories-api';
import { asFailure } from '../../../core/http/failure';
import { TextField } from '../../../shared/access/fields';
import { ErrorNotice } from '../../../shared/error-notice';
import { Busy } from '../../../shared/ui/busy';
import { DIALOG_DATA, DialogRef, DialogTitle } from '../../../shared/ui/dialog';
import { versionCommands } from '../../packages/package-links';
import { fileSize } from '../../../shared/file-size';
import { FigureText } from '../../../shared/ui/figure';
import { UploadsInFrontNotice } from '../../../shared/in-front';

/** What the dialog is opened with (formats/composer.md R-COMPOSER-025): the repository the version goes into, `<project>/<key>`. */
export interface ComposerUploadData {
  readonly repository: string;
}

/** Where the dialog stands: an archive to choose, its bytes on their way, the answer, or a refusal. */
type Phase = 'choose' | 'sending' | 'done' | 'refused';

/** A version as Composer writes one in a path: no slash, no space (the server normalizes it and refuses what Composer would not read). */
const VERSION = /^[^\s/]+$/;

/**
 * Upload package of a Composer repository (formats/composer.md R-COMPOSER-009, R-COMPOSER-025): the zip `composer archive` writes, chosen
 * with a button or dropped. The screen reads the name and the version of its composer.json only to address the upload (`composer-archive.ts`)
 * and shows the name it read; where composer.json names no version, as it mostly does not, the field **Version** asks for it, the version
 * of the tag the archive was made of. The server reads the archive again and runs every check of an upload (`composer-api.ts`). While
 * the bytes go the button spins and a bar shows them; the answer is the result: the version stored, with a link to its page. A refusal is
 * the error notice with every fact of the answer (R-UI-216), and the archive stays chosen. The frame is Go's (`go-upload-dialog.ts`).
 */
@Component({
  selector: 'quader-composer-upload-dialog',
  imports: [FigureText, DialogTitle, RouterLink, Busy, ErrorNotice, TextField, UploadsInFrontNotice],
  template: `
    <h2 quaderDialogTitle data-agent-form="none" i18n="@@composer.upload.title">Upload package</h2>
    <div class="dialog-body">
      <div class="field">
        <span class="field-label" i18n="@@composer.upload.repository">Repository</span>
        <span class="target" translate="no">{{ data.repository }}</span>
      </div>

      @if (phase() === 'done' && result(); as r) {
        <p class="outcome" data-testid="composer-upload-outcome">
          <ng-container i18n="@@composer.upload.completed">The version is uploaded:</ng-container>&ngsp;<span translate="no"
            >{{ r.name }} {{ r.version }}</span
          >
        </p>
      } @else {
        <div
          class="drop"
          [class.over]="over()"
          (dragover)="$event.preventDefault(); over.set(!running())"
          (dragleave)="over.set(false)"
          (drop)="drop($event)"
        >
          @if (zip(); as f) {
            <span class="file"
              ><span class="name" translate="no">{{ f.name }}</span>&ngsp;<quader-figure class="size" [figure]="size(f.size)" /></span
            >
            @if (!running()) {
              <button class="btn btn-default" type="button" (click)="chooser.click()" i18n="@@composer.upload.choose-other">Choose another archive</button>
            }
          } @else {
            <span i18n="@@composer.upload.drop">Drop the package archive here, or</span>
            <button class="btn btn-default" type="button" (click)="chooser.click()" i18n="@@composer.upload.choose">Choose an archive</button>
          }
          <input
            #chooser
            type="file"
            accept=".zip"
            class="visually-hidden"
            tabindex="-1"
            aria-hidden="true"
            (change)="choose($any($event.target).files)"
          />
        </div>
        @if (manifest(); as m) {
          <div class="field" data-testid="composer-upload-package">
            <span class="field-label" i18n="@@composer.upload.package">Package</span>
            <span class="target" translate="no"
              >{{ m.name }}@if (m.version) {
                &ngsp;{{ m.version }}
              }</span
            >
          </div>
          @if (!m.version) {
            <quader-text-field
              width="bytes"
              name="version"
              i18n-label="@@composer.upload.version"
              label="Version"
              i18n-hint="@@composer.upload.version-hint"
              hint="The archive's composer.json names none: the version of the tag it was made of, such as 1.3.0."
              [required]="true"
              [readonly]="running()"
              [error]="versionError()"
              [(value)]="version"
            />
          }
        }
        @if (running()) {
          <progress [attr.aria-label]="progressLabel" [value]="loaded()" [max]="total()"></progress>
        } @else if (!zip()) {
          <p class="hint" i18n="@@composer.upload.hint"
            >The zip that composer archive makes. Quader reads the package's name and its version from its composer.json; a version is uploaded once.</p
          >
        } @else if (unread()) {
          <p class="hint" i18n="@@composer.upload.unread">The screen could not read the archive's composer.json; Quader reads it when the archive arrives.</p>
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
        <button class="btn btn-tertiary" type="button" (click)="close()" i18n="@@composer.upload.close">Close</button>
        <a class="btn btn-confirm" [routerLink]="versionLink(r)" (click)="close()" i18n="@@composer.upload.open">Open version</a>
      } @else {
        @if (running()) {
          <button class="btn btn-tertiary" type="button" (click)="cancel()" i18n="@@composer.upload.cancel">Cancel upload</button>
        } @else {
          <button class="btn btn-tertiary" type="button" (click)="close()" i18n="@@composer.upload.cancel-dialog">Cancel</button>
        }
        <button
          class="btn btn-confirm"
          type="button"
          [disabled]="running() || !ready()"
          [quaderBusy]="running()"
          (click)="start()"
          i18n="@@composer.upload.start"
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
    /* The button stands on the first line of the archive's name, which may wrap (the layout check's on-line rule). */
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
    /* The archive's name over its size, as Go's upload has them: a size never breaks in two. */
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
export class ComposerUploadDialog {
  protected readonly data = inject<ComposerUploadData>(DIALOG_DATA);
  private readonly ref = inject<DialogRef<boolean, ComposerUploadDialog>>(DialogRef);
  private readonly api = inject(ComposerApi);

  protected readonly zip = signal<File | null>(null);
  /** What the screen read of the archive's composer.json: undefined while it reads or before an archive is chosen, null where it could not. */
  protected readonly manifest = signal<ComposerManifest | null | undefined>(undefined);
  protected readonly version = signal('');
  protected readonly phase = signal<Phase>('choose');
  protected readonly loaded = signal(0);
  protected readonly total = signal(1);
  protected readonly result = signal<ComposerPublished | null>(null);
  protected readonly failure = signal<ApiError | null>(null);
  protected readonly over = signal(false);
  protected readonly announcement = signal('');
  protected readonly running = computed(() => this.phase() === 'sending');
  protected readonly unread = computed(() => this.zip() !== null && this.manifest() === null);
  protected readonly progressLabel = $localize`:@@composer.upload.progress:Upload progress`;
  /** The version the field holds is one a path can name; empty is the field's required rule, which the disabled button says. */
  protected readonly versionError = computed(() =>
    this.version().trim() === '' || VERSION.test(this.version().trim())
      ? null
      : $localize`:@@composer.upload.version-invalid:A version has no spaces and no slash.`,
  );
  /** The upload can go: an archive chosen and read, with a version from its composer.json or the field, or one the screen could not read. */
  protected readonly ready = computed(() => {
    const m = this.manifest();
    if (!this.zip() || m === undefined) return false;
    return m === null || m.version !== null || VERSION.test(this.version().trim());
  });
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

  /** The archive chosen, the first file, and its composer.json read; an answer for an archive chosen before is dropped. */
  private async pick(files: readonly File[]): Promise<void> {
    const zip = files[0];
    if (!zip) return;
    const read = ++this.reads;
    this.zip.set(zip);
    this.manifest.set(undefined);
    this.failure.set(null);
    this.phase.set('choose');
    const m = await readComposerManifest(zip);
    if (read === this.reads) this.manifest.set(m);
  }

  protected close(): void {
    this.ref.close(this.published);
  }

  protected cancel(): void {
    this.abort?.abort();
  }

  /** The version's page in the repository's project (R-UI-111). */
  protected versionLink(r: ComposerPublished): string[] {
    return versionCommands(splitRef(this.data.repository).project, 'composer', r.name, r.version);
  }

  private progress(loaded: number, total: number): void {
    this.loaded.set(loaded);
    this.total.set(Math.max(total, 1));
  }

  protected async start(): Promise<void> {
    const zip = this.zip();
    const m = this.manifest();
    if (!zip || this.running() || !this.ready()) return;
    const target = m ? { name: m.name, version: m.version ?? this.version().trim() } : null;
    this.failure.set(null);
    this.progress(0, zip.size);
    this.phase.set('sending');
    this.abort = new AbortController();
    try {
      const r = await this.api.publish(this.data.repository, zip, target, {
        signal: this.abort.signal,
        onProgress: (loaded, total) => this.progress(loaded, total),
      });
      this.result.set(r);
      this.phase.set('done');
      this.published = true;
      this.announcement.set($localize`:@@composer.upload.announce.completed:${r.name}:name: ${r.version}:version: is uploaded.`);
    } catch (e) {
      if (e instanceof DOMException && e.name === 'AbortError') {
        this.phase.set('choose');
        return;
      }
      this.failure.set(asFailure(e));
      this.phase.set('refused');
      this.announcement.set($localize`:@@composer.upload.announce.refused:The upload was refused.`);
    } finally {
      this.abort = null;
    }
  }
}
