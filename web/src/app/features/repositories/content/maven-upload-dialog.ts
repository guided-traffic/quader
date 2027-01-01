import { Component, DestroyRef, ElementRef, Injector, afterNextRender, computed, effect, inject, signal, viewChild } from '@angular/core';
import { RouterLink } from '@angular/router';
import { MavenApi } from '../../../api/maven-api';
import { ApiError } from '../../../api/problem';
import { splitRef } from '../../../api/repositories-api';
import { asFailure } from '../../../core/http/failure';
import { describeProblem } from '../../../core/http/problem-messages';
import { FailureToasts } from '../../../shared/failure-dialog';
import { serverMessage } from '../../../shared/failure-report';
import { Busy } from '../../../shared/ui/busy';
import { DIALOG_DATA, DialogRef, DialogTitle } from '../../../shared/ui/dialog';
import { UploadsInFrontNotice } from '../../../shared/in-front';
import { versionCommands } from '../../packages/package-links';
import { MavenCoordinates, MavenPlan, PlannedFile, planUpload } from './maven-upload-plan';

/** What the dialog is opened with (formats/maven.md R-MVN-006): the repository the version goes into, `<project>/<key>`. */
export interface MavenUploadData {
  readonly repository: string;
}

/** What became of a file: not sent (its reason in the plan), waiting, on its way, stored, already stored, refused, or held back by a refusal. */
type RowState = 'skipped' | 'waiting' | 'sending' | 'stored' | 'unchanged' | 'refused' | 'held';

interface Row extends PlannedFile {
  readonly state: RowState;
  readonly loaded: number;
  readonly failure?: ApiError;
}

/** Where the dialog stands: files to choose, a plan to send, its files on their way, all of them sent, or one refused. */
type Phase = 'choose' | 'ready' | 'sending' | 'done' | 'refused';

/**
 * Upload package of a Maven repository (formats/maven.md R-MVN-006, Q-MVN-50): the POM and the files of one release version, chosen with a
 * button or dropped together. The dialog reads the coordinates from the POM (the parent's group ID and version applied, `${…}` resolved,
 * `maven-upload-plan.ts`) and shows each file's path of the layout before anything is sent, and why a file is not sent; a POM it cannot read
 * is refused with the reason. Upload sends the POM first, then each file, one `PUT` each to the repository's files address (`maven-api.ts`), where the
 * server runs every check of a deploy; each row then says what became of its file. The first refusal holds the rest back, so that a refused
 * version leaves as few files as can be (R-MVN-006); Upload again sends them all, and a file stored with the same bytes answers that it is
 * stored already. The frame is PyPI's (`pypi-upload-dialog.ts`), the rows the deploy dialog's (`upload-dialog.ts`).
 */
@Component({
  selector: 'quader-maven-upload-dialog',
  imports: [DialogTitle, RouterLink, Busy, UploadsInFrontNotice],
  template: `
    <h2 quaderDialogTitle data-agent-form="none" i18n="@@npm.upload.title">Upload package</h2>
    <div class="dialog-body">
      <div class="field">
        <span class="field-label" i18n="@@npm.upload.repository">Repository</span>
        <span class="target" translate="no">{{ data.repository }}</span>
      </div>

      @if (phase() !== 'done') {
        <div
          class="drop"
          [class.over]="over()"
          (dragover)="$event.preventDefault(); over.set(!running())"
          (dragleave)="over.set(false)"
          (drop)="drop($event)"
        >
          @if (chosen() > 0) {
            <span class="count" i18n="@@maven.upload.chosen">{chosen(), plural, =1 {1&nbsp;file chosen} other {{{ chosen() }}&nbsp;files chosen}}</span>
            @if (!running()) {
              <button class="btn btn-default" type="button" (click)="chooser.click()" i18n="@@maven.upload.choose-other">Choose other files</button>
            }
          } @else {
            <span i18n="@@maven.upload.drop">Drop the POM and its files here, or</span>
            <button class="btn btn-default" type="button" (click)="chooser.click()" i18n="@@upload.choose">
              Choose files
            </button>
          }
          <input
            #chooser
            type="file"
            multiple
            class="visually-hidden"
            tabindex="-1"
            aria-hidden="true"
            (change)="choose($any($event.target).files)"
          />
        </div>
      }

      @if (plan(); as p) {
        @if (p.ok) {
          <dl class="coordinates" data-testid="maven-upload-coordinates">
            <div>
              <dt i18n="@@maven.upload.package">Package</dt>
              <dd translate="no">{{ p.coordinates.groupId }}:{{ p.coordinates.artifactId }}</dd>
            </div>
            <div>
              <dt i18n="@@maven.upload.version">Version</dt>
              <dd translate="no">{{ p.coordinates.version }}</dd>
            </div>
          </dl>
          <table class="data">
            <caption class="visually-hidden" i18n="@@upload.caption">
              Files to upload
            </caption>
            <thead>
              <tr>
                <th scope="col" i18n="@@maven.upload.col.path">Path</th>
                <th scope="col" i18n="@@upload.col.status">Status</th>
              </tr>
            </thead>
            <tbody>
              @for (r of rows(); track $index) {
                <tr>
                  <th scope="row">
                    @if (r.path) {
                      <span class="path" translate="no"
                        >@for (part of folders(r.path); track $index) {<ng-container>{{ part }}</ng-container><wbr />}</span
                      >
                    }
                    @if (!r.path || !r.path.endsWith('/' + r.file.name)) {
                      <span class="from" [class.lead]="!r.path">
                        @if (r.path) {
                          <ng-container i18n="@@maven.upload.from">from</ng-container>&ngsp;
                        }
                        <span translate="no">{{ r.file.name }}</span>
                      </span>
                    }
                  </th>
                  <td>
                    @switch (r.state) {
                      @case ('skipped') {
                        <span class="reason">{{ r.skipped }}</span>
                      }
                      @case ('waiting') {
                        <span i18n="@@upload.state.queued">waiting</span>
                      }
                      @case ('sending') {
                        <progress [attr.aria-label]="progressLabel" [value]="r.loaded" [max]="r.file.size || 1"></progress>
                      }
                      @case ('stored') {
                        <span class="state">
                          <span class="material-icons ok" aria-hidden="true">check_circle</span>
                          <span i18n="@@upload.state.done">uploaded</span>
                        </span>
                      }
                      @case ('unchanged') {
                        <span class="state">
                          <span class="material-icons ok" aria-hidden="true">check_circle</span>
                          <span i18n="@@maven.upload.state.unchanged">stored already</span>
                        </span>
                      }
                      @case ('held') {
                        <span i18n="@@maven.upload.state.held">not sent</span>
                      }
                      @case ('refused') {
                        <span class="state failed" #refused>
                          <span class="material-icons bad" aria-hidden="true">error</span>
                          <!-- Details stands under its failure's sentence, its word where the sentence starts. -->
                          <span class="why">
                            <span>{{ describe(r.failure) }}</span>
                            @if (r.failure; as f) {
                              <button class="btn btn-tertiary details" type="button" (click)="details(f)" i18n="@@failure.details">Details</button>
                            }
                          </span>
                        </span>
                      }
                    }
                  </td>
                </tr>
              }
            </tbody>
          </table>
        } @else {
          <p class="refusal" role="alert" data-testid="maven-upload-refusal">
            <span class="material-icons bad" aria-hidden="true">error</span>
            <span>{{ p.reason }}</span>
          </p>
        }
      } @else {
        <p class="hint" i18n="@@maven.upload.hint">
          The POM and the files of one release version, as mvn package writes them into target/. Quader reads the coordinates from the POM and puts each file at its path.
        </p>
      }
      <quader-uploads-in-front />
      <span class="visually-hidden" role="status">{{ announcement() }}</span>
    </div>
    <div class="dialog-actions">
      @if (running()) {
        <button class="btn btn-tertiary" type="button" (click)="cancel()" i18n="@@npm.upload.cancel">Cancel upload</button>
      } @else if (phase() === 'done') {
        <button class="btn btn-tertiary" type="button" (click)="close()" i18n="@@npm.upload.close">Close</button>
        @if (coordinates(); as c) {
          <a class="btn btn-confirm" [routerLink]="versionLink(c)" (click)="close()" i18n="@@maven.upload.open">Open version</a>
        }
      } @else {
        <button class="btn btn-tertiary" type="button" (click)="close()" i18n="@@npm.upload.cancel-dialog">Cancel</button>
      }
      @if (phase() !== 'done') {
        <button
          class="btn btn-confirm"
          type="button"
          [disabled]="running() || sendable() === 0"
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
    .drop {
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      gap: var(--quader-space-3);
      padding: var(--quader-space-4);
      border: 2px dashed var(--quader-border-strong);
      border-radius: var(--quader-radius-l);
      margin-block-end: var(--quader-space-3);
    }
    .drop.over {
      border-color: var(--quader-accent);
    }
    .count {
      flex: 1 1 auto;
    }
    .hint {
      margin-block: 0 var(--quader-space-3);
    }
    /* The coordinates side by side, each its label over its value; the package's name may be long and wraps. */
    .coordinates {
      display: flex;
      flex-wrap: wrap;
      gap: var(--quader-space-2) var(--quader-space-5);
      margin-block: 0 var(--quader-space-3);
    }
    .coordinates dt {
      color: var(--quader-text-muted);
    }
    .coordinates dd {
      margin: 0;
      overflow-wrap: anywhere;
    }
    /* The file's own name under its path where the path renames it. The path takes at most half the row, so a refusal's sentence beside it
       keeps its room: at 55 % it broke after every word or two in German at 390 px. */
    th[scope='row'] {
      inline-size: 50%;
      font-weight: normal;
      overflow-wrap: anywhere;
    }
    /* A path breaks after a folder's slash first (its <wbr>), inside a name only where one does not fit. */
    .path {
      overflow-wrap: break-word;
    }
    .path,
    .from {
      display: block;
    }
    .from {
      color: var(--quader-text-muted);
    }
    .from.lead {
      color: inherit;
    }
    .reason {
      color: var(--quader-text-muted);
    }
    .state {
      display: inline-flex;
      align-items: flex-start;
      gap: var(--quader-space-1);
      white-space: nowrap;
    }
    .state .material-icons,
    .refusal .material-icons {
      flex: none;
      font-size: 1.125rem;
      margin-block: calc((var(--quader-line) - 1em) / 2);
    }
    .state.failed {
      white-space: normal;
    }
    .why {
      display: flex;
      flex-direction: column;
      align-items: flex-start;
    }
    /* The button's padding stands left of the sentence's start, so its word starts where the sentence does. */
    .why .details {
      margin-inline-start: calc(-1 * var(--quader-space-3));
    }
    progress {
      inline-size: 100%;
    }
    .refusal {
      display: flex;
      align-items: flex-start;
      gap: var(--quader-space-2);
      margin-block: 0 var(--quader-space-3);
      overflow-wrap: anywhere;
    }
  `,
})
export class MavenUploadDialog {
  protected readonly data = inject<MavenUploadData>(DIALOG_DATA);
  private readonly ref = inject<DialogRef<boolean, MavenUploadDialog>>(DialogRef);
  private readonly api = inject(MavenApi);
  private readonly failureToasts = inject(FailureToasts);

  protected readonly plan = signal<MavenPlan | null>(null);
  protected readonly rows = signal<readonly Row[]>([]);
  protected readonly chosen = signal(0);
  protected readonly phase = signal<Phase>('choose');
  protected readonly over = signal(false);
  protected readonly announcement = signal('');
  protected readonly running = computed(() => this.phase() === 'sending');
  protected readonly sendable = computed(() => this.rows().filter((r) => r.state !== 'skipped').length);
  /** The version's coordinates once its POM is stored, for the link to its page. */
  protected readonly coordinates = computed<MavenCoordinates | null>(() => {
    const p = this.plan();
    const pom = this.rows().find((r) => r.pom);
    return p?.ok && pom && (pom.state === 'stored' || pom.state === 'unchanged') ? p.coordinates : null;
  });
  protected readonly progressLabel = $localize`:@@upload.progress:Upload progress`;
  private published = false;
  private abort: AbortController | null = null;
  /** The choice the plan is of: a choice made while an older one is still read replaces it. */
  private choice = 0;
  private readonly refused = viewChild<ElementRef<HTMLElement>>('refused');
  private readonly injector = inject(Injector);

  constructor() {
    // A refused file's outcome stands in its row below the others: it is brought into view, so the dialog's one scroll (R-UI-215) never
    // hides it; on a phone it stood below the dialog's actions.
    effect(() => {
      if (this.phase() !== 'refused') return;
      afterNextRender(() => this.refused()?.nativeElement.scrollIntoView?.({ block: 'nearest' }), { injector: this.injector });
    });
    // A dialog closed while a file goes stops its transfer, which stores nothing (R-ARCH-014).
    inject(DestroyRef).onDestroy(() => {
      if (this.running()) this.abort?.abort();
    });
  }

  protected choose(list: FileList | null): void {
    if (list) void this.pick(Array.from(list));
  }

  protected drop(event: DragEvent): void {
    event.preventDefault();
    this.over.set(false);
    if (!this.running()) void this.pick(Array.from(event.dataTransfer?.files ?? []));
  }

  /** The files chosen replace the ones before; their plan says each file's path or why it is not sent. */
  private async pick(files: readonly File[]): Promise<void> {
    if (files.length === 0) return;
    const choice = ++this.choice;
    this.chosen.set(files.length);
    const plan = await planUpload(files);
    if (choice !== this.choice) return;
    this.plan.set(plan);
    this.rows.set(plan.ok ? plan.files.map((f) => ({ ...f, state: f.skipped ? 'skipped' : 'waiting', loaded: 0 })) : []);
    this.phase.set(plan.ok ? 'ready' : 'choose');
    this.announcement.set(plan.ok ? '' : plan.reason);
  }

  protected close(): void {
    this.ref.close(this.published);
  }

  protected cancel(): void {
    this.abort?.abort();
  }

  /** The whole notice of a refused file (R-UI-216). */
  protected details(failure: ApiError): void {
    this.failureToasts.details(failure);
  }

  /** A refusal's sentence: the translated one of a known code, else the server's own detail, which names the file's reason (R-UI-042). */
  protected describe(failure: ApiError | undefined): string {
    if (!failure) return '';
    const said = describeProblem(failure);
    return said.known ? said.text : (serverMessage(failure) ?? said.text);
  }

  /** The version's page in the repository's project (R-UI-111): a Maven package is `groupId:artifactId`. */
  protected versionLink(c: MavenCoordinates): string[] {
    return versionCommands(splitRef(this.data.repository).project, 'maven', `${c.groupId}:${c.artifactId}`, c.version);
  }

  /** A path cut after each slash, so that it breaks between its folders. */
  protected folders(path: string): string[] {
    return path.split(/(?<=\/)/);
  }

  private patch(index: number, change: Partial<Row>): void {
    this.rows.update((list) => list.map((r, i) => (i === index ? { ...r, ...change } : r)));
  }

  /** Sends every file of the plan in its order, the POM first; the first refusal holds back the files after it. */
  protected async start(): Promise<void> {
    if (this.running() || this.sendable() === 0) return;
    this.rows.update((list) => list.map((r) => (r.state === 'skipped' ? r : { ...r, state: 'waiting', loaded: 0, failure: undefined })));
    this.phase.set('sending');
    this.abort = new AbortController();
    const signal = this.abort.signal;
    try {
      for (let i = 0; i < this.rows().length; i++) {
        const row = this.rows()[i]!;
        if (row.state !== 'waiting') continue;
        this.patch(i, { state: 'sending', loaded: 0 });
        try {
          const r = await this.api.deploy(this.data.repository, row.path, row.file, { signal, onProgress: (loaded) => this.patch(i, { loaded }) });
          this.patch(i, { state: r.created ? 'stored' : 'unchanged' });
          this.published ||= r.created;
        } catch (e) {
          if (e instanceof DOMException && e.name === 'AbortError') {
            this.patch(i, { state: 'waiting', loaded: 0 });
            this.phase.set('ready');
            return;
          }
          this.patch(i, { state: 'refused', failure: asFailure(e) });
          this.rows.update((list) => list.map((r) => (r.state === 'waiting' ? { ...r, state: 'held' } : r)));
          this.phase.set('refused');
          this.announcement.set($localize`:@@maven.upload.announce.refused:${row.file.name}:name: was refused; the files after it were not sent.`);
          return;
        }
      }
      this.phase.set('done');
      this.announcement.set($localize`:@@maven.upload.announce.done:The files are uploaded.`);
    } finally {
      this.abort = null;
    }
  }
}
