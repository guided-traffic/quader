import { Component, LOCALE_ID, computed, inject, resource, signal, WritableSignal } from '@angular/core';
import { newIdempotencyKey } from '../../../api/client';
import { ApiError } from '../../../api/problem';
import {
  RemoteDownloadPreview,
  RemoteDownloadRequest,
  RemoteDownloadSync,
  RemoteDownloadSyncPage,
  RemoteDownloadSyncUpdate,
  RemoteDownloadSyncUpdated,
  RemoteDownloadsApi,
} from '../../../api/remote-downloads-api';
import { UpstreamCatalogueApi } from '../../../api/upstream-catalogue-api';
import { AgentMark } from '../../../shared/agent-fill';
import { agentFill, FillField, text, unless } from '../../../shared/agent-fill-map';
import { Busy } from '../../../shared/ui/busy';
import { Checkbox } from '../../../shared/ui/checkbox';
import { DIALOG_DATA, DialogClose, DialogRef, DialogTitle } from '../../../shared/ui/dialog';
import { ErrorNotice } from '../../../shared/error-notice';
import { fieldMessage } from '../../../shared/field-errors';
import { asApiError, failureOf, valueOf } from '../../../shared/paged-resource';
import { formatApproxSize, formatSize } from '../../packages/format-size';
import { problemFailure, requestStageRows, stageReportLines, syncIntervalSentence, syncRunning, failureSentence } from '../downloads/download-words';
import { Stages } from '../../../shared/ui/stages';
import { plainText } from '../../../shared/value-list';
import { Loading } from '../../../shared/ui/loading';

/** The code of what a preview's counts leave open (R-CUR-010). */
export type PreviewNote = NonNullable<RemoteDownloadPreview['note']>;

/** The sentence of a preview's note, in the screen's language (R-UI-214): the API answers a code, never the sentence. */
export function previewNoteText(code: PreviewNote): string {
  switch (code) {
    case 'section_uncounted':
      return $localize`:@@upstream.preview.note.section:The upstream does not tell how many versions a sub-section holds or how large they are; the bounds stop the download while it runs.`;
    case 'sizes_unannounced':
      return $localize`:@@upstream.preview.note.sizes:The upstream announces no sizes. A size counts once its file is stored, and the bounds stop the download while it runs.`;
    case 'more_versions':
      return $localize`:@@upstream.preview.note.more:The upstream lists more versions than one answer holds; the rest are counted while the download runs.`;
    case 'size_once_stored':
      return $localize`:@@upstream.preview.note.size-once-stored:The size of the version is known once it is stored.`;
    case 'counted_on_expand':
      return $localize`:@@upstream.preview.note.on-expand:The versions are counted when the download starts; the bounds stop it while it runs.`;
  }
}

/** The pointers of a package's range of versions (R-CUR-010, Q-CUR-190). */
export type RangePointer = '/fromVersion' | '/toVersion';

/**
 * The sentence of a refused bound, in the screen's language (R-UI-214, Q-CUR-192): the server names the field and its code, the screen
 * says what to type; the server's own sentence stays in the error notice under the facts. `at` is where the range stands in the body:
 * '' for a bulk's, `/range` for a package's switch (R-CUR-026), which the store refuses with the same codes.
 */
export function rangeErrorText(error: ApiError | null, pointer: RangePointer, at = ''): string | null {
  const problem = error?.fieldErrors.get(at + pointer);
  if (!problem) return null;
  if (problem.code === 'out_of_range') return $localize`:@@upstream.preview.range.too-long:A version has at most 256\u00a0characters.`;
  switch (problem.reason) {
    case 'version':
      return $localize`:@@upstream.preview.range.not-a-version:This is no version of the format. Type a version as the format's clients name it; a tag such as latest has no place in the order of versions.`;
    case 'no_version_in_range':
      return $localize`:@@upstream.preview.range.empty:No version lies between the two versions. Type an upper version above the lower one.`;
    default:
      return fieldMessage(problem);
  }
}

/** How a bulk is downloaded: once, or kept in sync (R-CUR-027). */
export type DownloadMode = 'once' | 'sync';

/** What the dialog closes with: the started bulk, and whether it is the first run of a sync; or the sync whose bounds it changed. */
export interface DownloadPreviewResult {
  readonly bulk: string;
  readonly sync: boolean;
  readonly edited?: RemoteDownloadSyncUpdated;
}

/** The sync whose bounds the dialog changes (R-CUR-027, Q-CUR-303), with the installation's limits, the ceiling of its bounds. */
export interface SyncEdit {
  readonly sync: RemoteDownloadSync;
  readonly limits: RemoteDownloadSyncPage['limits'];
}

export interface DownloadPreviewData {
  readonly repository: string;
  /** A package's or a sub-section's bulk, without bounds: the preview answers the installation's. */
  readonly request: RemoteDownloadRequest;
  /** What is downloaded: "Every version of lodash", "The sub-section @acme"; of an edit, the sync it changes. */
  readonly title: string;
  /** Set where the dialog changes a sync instead of starting a download. */
  readonly edit?: SyncEdit;
}

const GIB = 1024 ** 3;

/** A count in the viewer's language, with grouping: "3,893". */
function count(n: number): string {
  return new Intl.NumberFormat(($localize as { locale?: string }).locale || 'en-US').format(n);
}

/**
 * The preview of a bulk download (remote-curation.md R-CUR-010, R-CUR-018, R-CUR-027): **Once** or **Keep in sync** first; with a sync
 * chosen the count is what its first run fetches, the sentence under it says the repository's interval and that a sync stores only
 * what the rules deliver, and a subject the rules do not deliver at all, or one kept in sync already, is said instead of being set up.
 * Then what will be fetched (versions, packages, bytes, the
 * versions whose size the upstream does not tell), what is stored already and what is not delivered here (fetched for examination),
 * the bounds as fields with their values, which may only be lowered, and **Start download**. A package's bulk takes a range of its
 * versions (Q-CUR-190 to Q-CUR-194): **From version** and **Up to version** with **included** or **below**, empty for no bound,
 * offered the versions the opened package lists (its first page) and open to any version typed. A changed bound is previewed again
 * before the start, its load in the place of the counts (R-UI-217); a bound the server refuses says so at its field, with the whole answer
 * in the error notice (R-UI-216). Closes with the started bulk's ID, which expands into rows while the tab Downloads shows it (Q-CUR-168).
 *
 * With `edit` it changes the bounds of a sync (Q-CUR-303): the fields hold the sync's, the preview counts what its next run would
 * fetch, there is no **Once** or **Keep in sync**, and the button saves. Narrower bounds say that they remove nothing, a paused sync and
 * a run in progress say when the new bounds apply, and a sync somebody else changed or removed meanwhile is said instead of being saved.
 */
@Component({
  selector: 'quader-download-preview-dialog',
  imports: [AgentMark, Busy, Loading, Checkbox, DialogClose, DialogTitle, ErrorNotice, Stages],
  template: `
    <h2 quaderDialogTitle data-agent-form="startRemoteDownload createRemoteDownloadSync updateRemoteDownloadSync">{{ data.title }}</h2>
    <form data-agent-form="startRemoteDownload createRemoteDownloadSync updateRemoteDownloadSync" (submit)="submit($event)" novalidate>
      <div class="dialog-body">
        @if (edit; as e) {
          <!-- When the new bounds apply, where that is not at once (Q-CUR-303). -->
          @if (e.sync.state === 'paused') {
            <p class="hint sync-block" data-testid="sync-edit-paused" i18n="@@upstream.preview.edit-paused">This sync is paused. The new bounds apply once it is resumed.</p>
          } @else if (running) {
            <p class="hint sync-block" data-testid="sync-edit-running" i18n="@@upstream.preview.edit-running">A run is in progress and ends with the bounds it started with. The next one starts after it, with the new bounds.</p>
          }
        } @else {
          <fieldset class="plain modes" [disabled]="starting()">
            <legend class="field-label" i18n="@@upstream.preview.mode">How often</legend>
            <label class="mode-option">
              <input type="radio" name="download-mode" value="once" [checked]="mode() === 'once'" (change)="mode.set('once')" />
              <span class="mode-title" i18n="@@upstream.preview.mode.once">Once</span>
              <span class="hint" i18n="@@upstream.preview.mode.once-hint">Downloads what the bounds take now.</span>
            </label>
            <label class="mode-option">
              <input type="radio" name="download-mode" value="sync" [checked]="mode() === 'sync'" (change)="mode.set('sync')" />
              <span class="mode-title" i18n="@@upstream.preview.mode.sync">Keep in sync</span>
              <span class="hint" i18n="@@upstream.preview.mode.sync-hint">Downloads it now and again at every interval: what is new and delivered here.</span>
            </label>
          </fieldset>
        }
        @if (syncing() && preview()?.sync; as s) {
          <!-- What a sync does, said where it is chosen (R-CUR-027): or why it is not set up. -->
          @if (edit && !s.delivered) {
            <p class="banner-warning sync-block" role="status" data-testid="sync-edit-undelivered" i18n="@@upstream.preview.edit-undelivered">This repository does not deliver it, so the sync stores nothing until a rule allows it.</p>
          } @else if (s.existing) {
            <p class="banner-warning sync-block" role="status" data-testid="download-sync-existing" i18n="@@upstream.preview.sync-existing">This is kept in sync already. The tab Downloads lists it, where it can be changed, run, paused or removed.</p>
          } @else if (!s.delivered) {
            <p class="banner-warning sync-block" role="status" data-testid="download-sync-undelivered" i18n="@@upstream.preview.sync-undelivered">This repository does not deliver it, so a sync would store nothing. Allow it first, or download it once for examination.</p>
          } @else {
            <p class="hint sync-block" data-testid="download-sync-note">
              {{ intervalSentence(s.intervalSeconds) }}&ngsp;<ng-container i18n="@@upstream.preview.sync-rules">A sync stores only what the rules deliver and removes nothing.</ng-container>
              @if (s.listedAtLookup) {&ngsp;<ng-container i18n="@@upstream.preview.sync-lookup">New tags are found when someone looks the model up.</ng-container>}
            </p>
            @if (s.paused && runsNow) {
              <p class="hint sync-block" i18n="@@upstream.preview.sync-paused">The syncs of this repository are paused in its settings: this one runs now and then waits until they are resumed.</p>
            }
          }
        }
        @if (overtaken(); as why) {
          <p class="banner-warning sync-block" role="alert" data-testid="sync-edit-overtaken">{{ why }}</p>
        } @else if (failure(); as f) {
          @if (upstreamFailure(); as why) {
            <!-- The upstream's versions could not be read: the notice says why in the queue's words, and under it the request's stages,
                 the failed one with its exchange folded (R-UI-299, R-CUR-036, Q-UI-2490). -->
            <quader-error-notice [error]="f" [text]="why.sentence" [told]="told" [report]="why.report" (retry)="failure.retry()" />
            @if (why.stages.length > 0) {
              <quader-stages class="preview-stages" data-testid="preview-stages" [stages]="why.stages" testid="preview-stages" />
            }
          } @else {
            <quader-error-notice [error]="f" (retry)="failure.retry()" />
          }
        } @else {
          <!-- The counts of other bounds than the fields hold are not shown, they only keep the place: nothing moves while the changed
               bounds are previewed (R-UI-217, Q-UI-1234). -->
          <div class="preview-place">
            @if (preview(); as p) {
              <div class="counts" [class.outdated]="!answered()">
                <dl class="facts" data-testid="download-preview">
                  @if (syncing() && !syncRefused() && p.sync; as s) {
                    <!-- A sync's first run downloads what is new and delivered here (R-CUR-027): the count the person decides on. -->
                    @if (edit) {
                      <dt i18n="@@upstream.preview.next-run">Next run</dt>
                    } @else {
                      <dt i18n="@@upstream.preview.first-run">First run</dt>
                    }
                    <dd>
                      @if (s.versions !== null) {
                        {{ number(s.versions) }}
                        <span class="secondary" i18n="@@upstream.preview.first-run-hint">New versions delivered here; each later run downloads what is new since.</span>
                      } @else {
                        <span i18n="@@upstream.preview.first-run-unknown">Counted when it runs</span>
                      }
                    </dd>
                  }
                  <dt i18n="@@upstream.preview.versions">Versions</dt>
                  <dd>
                    @if (p.versions !== null) {
                      {{ number(p.versions) }}
                      @if (p.versions === 0 && p.prereleases > 0) {
                        <!-- A zero that the default makes is explained where it stands (Q-CUR-304). -->
                        <span class="secondary" data-testid="download-only-prereleases" i18n="@@upstream.preview.only-prereleases">Only pre-releases lie within these bounds. Tick Include pre-releases to download them.</span>
                      }
                    } @else {
                      <span i18n="@@upstream.preview.versions-unknown">Not told by the upstream</span>
                    }
                  </dd>
                  @if (data.request.level === 'section') {
                    <dt i18n="@@upstream.preview.packages">Packages</dt>
                    <dd>
                      @if (p.packages !== null) {
                        {{ number(p.packages) }}
                      } @else {
                        <span i18n="@@upstream.preview.packages-unknown">Not told by the upstream</span>
                      }
                    </dd>
                  }
                  <dt i18n="@@upstream.preview.size">Size</dt>
                  <dd>
                    @if (p.bytesApprox; as rounded) {
                      <!-- Rounded sizes of the upstream's page among them (formats/ollama.md Q-OLL-73): the whole is "about". -->
                      {{ approxSize((p.bytes ?? 0) + rounded) }}
                    } @else if (p.bytes !== null && (p.bytes > 0 || p.versions === 0)) {
                      {{ size(p.bytes) }}
                    } @else if (p.sizeUnknown === 0) {
                      <span i18n="@@upstream.preview.size-unknown">Not told by the upstream</span>
                    }
                    @if (p.sizeUnknown > 0) {
                      <span [class.secondary]="!!p.bytes || !!p.bytesApprox" i18n="@@upstream.preview.size-unknown-of">{p.sizeUnknown, plural, =1 {Size of 1&nbsp;version not told by the upstream; the bound of {{ size(p.bounds.maxBytes) }} stops the download when it is reached.} other {Size of {{ p.sizeUnknown }}&nbsp;versions not told by the upstream; the bound of {{ size(p.bounds.maxBytes) }} stops the download when it is reached.}}</span>
                    }
                  </dd>
                  <dt i18n="@@upstream.preview.stored">Stored already</dt>
                  <dd>{{ number(p.stored) }}</dd>
                  <dt i18n="@@upstream.preview.not-delivered">Not delivered here</dt>
                  <dd>
                    {{ number(p.notDelivered) }}
                    @if (p.notDelivered > 0 && syncing()) {
                      <span class="secondary" i18n="@@upstream.preview.not-delivered-sync-hint">Left out: a sync stores only what the rules deliver.</span>
                    } @else if (p.notDelivered > 0) {
                      <span class="secondary" i18n="@@upstream.preview.not-delivered-hint">Fetched for examination: stored and scanned, not delivered until a rule allows them.</span>
                    }
                  </dd>
                  @if (p.notVersions > 0) {
                    <dt i18n="@@upstream.preview.not-versions">Left out, no version</dt>
                    <dd>
                      {{ number(p.notVersions) }}
                      <span class="secondary" i18n="@@upstream.preview.not-versions-hint">Tags such as latest name no version and lie outside every range of versions.</span>
                    </dd>
                  }
                </dl>
                @if (p.note; as code) {
                  <p class="hint">{{ noteText(code) }}</p>
                }
              </div>
            }
            @if (read.isLoading()) {
              <quader-loading i18n="@@upstream.preview.loading">Reading what the download would fetch.</quader-loading>
            }
          </div>
        }
        @if (ceilingBounds(); as top) {
          <fieldset class="plain bounds">
            <legend class="field-label" i18n="@@upstream.preview.bounds">Bounds</legend>
            @if (data.request.level === 'package') {
              <div class="bound-row">
                <label class="field-label" for="preview-from-version" i18n="@@upstream.preview.from-version">From version</label>
                <input
                  id="preview-from-version"
                  class="text-input field-w-version"
                  list="preview-versions"
                  autocomplete="off"
                  spellcheck="false"
                  translate="no"
                  placeholder="The oldest"
                  i18n-placeholder="@@upstream.preview.from-version.empty"
                  [value]="fromVersion()"
                  [attr.aria-invalid]="fromError() ? 'true' : null"
                  aria-describedby="preview-from-version-error"
                  (change)="setFrom($any($event.target).value)"
                />
                @if (fromError(); as text) {
                  <p id="preview-from-version-error" class="field-error">{{ text }}</p>
                }
                <quader-agent-mark [on]="marks.has('fromVersion')" />
              </div>
              <div class="bound-row">
                <label class="field-label" for="preview-to-version" i18n="@@upstream.preview.to-version">Up to version</label>
                <div class="to-row">
                  <input
                    id="preview-to-version"
                    class="text-input field-w-version"
                    list="preview-versions"
                    autocomplete="off"
                    spellcheck="false"
                    translate="no"
                    placeholder="The newest"
                    i18n-placeholder="@@upstream.preview.to-version.empty"
                    [value]="toVersion()"
                    [attr.aria-invalid]="toError() ? 'true' : null"
                    aria-describedby="preview-to-version-error"
                    (change)="setTo($any($event.target).value)"
                  />
                  <select
                    class="select-input to-inclusive"
                    aria-label="Whether the version itself is downloaded"
                    i18n-aria-label="@@upstream.preview.to-inclusive.label"
                    (change)="toInclusive.set($any($event.target).value === 'included')"
                  >
                    <option value="included" [selected]="toInclusive()" i18n="@@upstream.preview.to-inclusive.included">included</option>
                    <option value="below" [selected]="!toInclusive()" i18n="@@upstream.preview.to-inclusive.below">below it</option>
                  </select>
                </div>
                @if (toError(); as text) {
                  <p id="preview-to-version-error" class="field-error">{{ text }}</p>
                }
                <quader-agent-mark [on]="marks.any('toVersion', 'toInclusive')" />
              </div>
              <datalist id="preview-versions">
                @for (v of suggestions(); track v) {
                  <option [value]="v"></option>
                }
              </datalist>
            }
            <div class="bound-row">
              <label class="field-label" for="preview-max-versions">
                @if (syncing()) {
                  <ng-container i18n="@@upstream.preview.max-versions-sync">Keep this many of the newest versions</ng-container>
                } @else {
                  <ng-container i18n="@@upstream.preview.max-versions">At most this many versions</ng-container>
                }
              </label>
              <input
                id="preview-max-versions"
                class="text-input field-w-number"
                type="number"
                inputmode="numeric"
                min="1"
                [max]="top.maxVersions"
                [value]="maxVersions() ?? top.maxVersions"
                [attr.aria-invalid]="versionsRefused() ? 'true' : null"
                aria-describedby="preview-max-versions-error"
                (change)="setVersions($any($event.target).value)"
              />
              @if (versionsRefused()) {
                <p id="preview-max-versions-error" class="field-error" i18n="@@upstream.preview.max-versions.refused">Type a whole number from 1 to {{ number(top.maxVersions) }}.</p>
              }
              <quader-agent-mark [on]="marks.has('maxVersions')" />
            </div>
            <div class="bound-row">
              <label class="field-label" for="preview-max-gib" i18n="@@upstream.preview.max-bytes">At most this many GiB</label>
              <input
                id="preview-max-gib"
                class="text-input field-w-number"
                type="number"
                inputmode="decimal"
                min="0.01"
                step="any"
                [value]="gib(maxBytes() ?? top.maxBytes)"
                [attr.aria-invalid]="bytesRefused() ? 'true' : null"
                aria-describedby="preview-max-gib-error"
                (change)="setBytes($any($event.target).value)"
              />
              @if (bytesRefused()) {
                <p id="preview-max-gib-error" class="field-error" i18n="@@upstream.preview.max-bytes.refused">Type a size of more than 0 and at most {{ gib(top.maxBytes) }}&nbsp;GiB.</p>
              }
              <quader-agent-mark [on]="marks.has('maxBytes')" />
            </div>
            <!-- The box and its mark in a row of their own: the mark's bar stands at the box, not at the whole fieldset. -->
            <div class="bound-row">
              <quader-checkbox
                [checked]="prereleases() ?? top.includePrereleases"
                [describedBy]="answered() && leftOutPrereleases() ? 'preview-prereleases-left-out' : null"
                (checkedChange)="prereleases.set($event)"
              >
                <ng-container i18n="@@upstream.preview.prereleases">Include pre-releases</ng-container>
              </quader-checkbox>
              @if (leftOutPrereleases(); as n) {
                <p id="preview-prereleases-left-out" class="hint left-out" [class.outdated]="!answered()" data-testid="download-prereleases-left-out" i18n="@@upstream.preview.prereleases-left-out">{n, plural, =1 {Leaves out 1&nbsp;pre-release.} other {Leaves out {{ number(n) }}&nbsp;pre-releases.}}</p>
              }
              <quader-agent-mark [on]="marks.has('includePrereleases')" />
            </div>
            @if (narrower()) {
              <p class="hint left-out" data-testid="sync-edit-narrower" i18n="@@upstream.preview.edit-narrower">Narrower bounds remove nothing: what is stored stays.</p>
            }
          </fieldset>
        }
        @if (startFailure(); as f) {
          @if (!overtaken()) {
            <quader-error-notice [error]="f" />
          }
        }
      </div>
      <div class="dialog-actions">
        <button class="btn btn-tertiary" type="button" quaderDialogClose i18n="@@upstream.dialog.cancel">Cancel</button>
        <button class="btn btn-confirm" type="submit" [quaderBusy]="starting()" [disabled]="!ready()">
          @if (edit && runsNow) {
            <ng-container i18n="@@upstream.preview.save-run">Save and run</ng-container>
          } @else if (edit) {
            <ng-container i18n="@@upstream.preview.save">Save changes</ng-container>
          } @else if (syncing()) {
            <ng-container i18n="@@upstream.preview.start-sync">Keep in sync</ng-container>
          } @else {
            <ng-container i18n="@@upstream.preview.start">Start download</ng-container>
          }
        </button>
      </div>
    </form>
  `,
  styles: `
    /* The request's stages under the notice that says why the preview failed (R-UI-299). */
    .preview-stages {
      margin-block-start: var(--quader-space-3);
    }
    /* The two ways as the delivery mode's choices (repository-delivery.ts): a choice and its sentence. */
    .modes {
      display: flex;
      flex-direction: column;
      gap: var(--quader-space-2);
      margin: 0 0 var(--quader-space-3);
      padding: 0;
      border: 0;

      legend {
        padding: 0;
        margin-block-end: var(--quader-space-1);
      }
    }
    .mode-option {
      display: grid;
      grid-template-columns: auto minmax(0, 1fr);
      column-gap: var(--quader-space-2);
      padding: var(--quader-space-2) var(--quader-space-3);
      border: 1px solid var(--quader-border);
      border-radius: var(--quader-radius-l);

      input {
        grid-row: 1 / span 2;
      }
      .hint {
        grid-column: 2;
        margin: 0;
      }
    }
    .mode-title {
      font-weight: 600;
    }
    .sync-block {
      margin: 0 0 var(--quader-space-3);
    }
    .facts {
      margin-block: 0 var(--quader-space-3);
      grid-template-columns: 11rem minmax(0, 1fr);
    }
    .secondary {
      display: block;
    }
    /* The load stands on the place of the counts it replaces, in view also where the dialog is scrolled to its fields. */
    .preview-place {
      display: grid;

      > * {
        grid-area: 1 / 1;
        min-inline-size: 0;
      }
      quader-loading {
        align-self: start;
        position: sticky;
        inset-block-start: 0;
      }
    }
    .counts > :last-child {
      margin-block-end: 0;
    }
    .outdated {
      visibility: hidden;
    }
    .bounds {
      display: flex;
      flex-direction: column;
      gap: var(--quader-space-2);
      margin: var(--quader-space-3) 0 0;
      padding: 0;
      border: 0;

      legend {
        padding: 0;
      }
    }
    .bound-row {
      display: flex;
      flex-direction: column;
      gap: var(--quader-space-1);
    }
    /* The upper version and whether it is taken, on one line; the choice moves under the field where the line is too narrow. */
    .to-row {
      display: flex;
      flex-wrap: wrap;
      gap: var(--quader-space-2);
    }
    .to-inclusive {
      inline-size: auto;
      max-inline-size: 100%;
    }
    .field-error,
    .left-out {
      margin: 0;
    }
  `,
})
export class DownloadPreviewDialog {
  private readonly api = inject(RemoteDownloadsApi);
  private readonly catalogue = inject(UpstreamCatalogueApi);
  protected readonly data = inject<DownloadPreviewData>(DIALOG_DATA);
  private readonly ref = inject<DialogRef<DownloadPreviewResult, DownloadPreviewDialog>>(DialogRef);

  /** The sync whose bounds are changed; null where a download is started or a sync set up. */
  protected readonly edit = this.data.edit ?? null;
  /** The sync had a run in progress when the dialog opened: the new bounds wait for its end. */
  protected readonly running = !!this.edit && syncRunning(this.edit.sync);
  /** Whether what the dialog does starts a run at once. */
  protected readonly runsNow = !this.edit || (this.edit.sync.state === 'active' && !this.running);

  /** Once, or kept in sync (R-CUR-027); the preview answers both, the screen shows the chosen one's counts. */
  protected readonly mode = signal<DownloadMode>(this.edit ? 'sync' : 'once');
  protected readonly syncing = computed(() => this.mode() === 'sync');
  /** A sync that would store nothing, or one the subject has already: not set up (R-CUR-027). */
  protected readonly syncRefused = computed(() => {
    const s = this.preview()?.sync;
    return !this.edit && this.syncing() && !!s && (!!s.existing || !s.delivered);
  });
  protected readonly intervalSentence = syncIntervalSentence;

  /** The bounds the person lowered, or the edited sync's; null keeps the installation's. */
  protected readonly maxVersions = signal<number | null>(this.edit?.sync.bounds.maxVersions ?? null);
  protected readonly maxBytes = signal<number | null>(this.edit?.sync.bounds.maxBytes ?? null);
  protected readonly prereleases = signal<boolean | null>(this.edit?.sync.bounds.includePrereleases ?? null);
  /** The field holds no number a bound may be: it stays as typed, says so and is not previewed. */
  private readonly versionsMistyped = signal(false);
  private readonly bytesMistyped = signal(false);
  /** The range of a package's versions as typed; '' is no bound on that side (Q-CUR-190). */
  protected readonly fromVersion = signal(this.edit?.sync.bounds.fromVersion ?? '');
  protected readonly toVersion = signal(this.edit?.sync.bounds.toVersion ?? '');
  protected readonly toInclusive = signal(this.edit?.sync.bounds.toInclusive ?? true);
  protected readonly starting = signal(false);
  protected readonly startFailure = signal<ApiError | null>(null);

  /** Why a range is refused: only a package's download takes one. */
  private readonly onlyPackage = (): string | null => (this.data.request.level === 'package' ? null : "Only a package's download takes a range of versions.");

  /**
   * The bounds take a fill; the fill's operation chooses once or kept in sync. What is downloaded is the one the dialog opened for, and
   * a bound is lowered only, as by hand (R-AGENT-011).
   */
  protected readonly marks = agentFill(
    this.data.edit ? ['updateRemoteDownloadSync'] : ['startRemoteDownload', 'createRemoteDownloadSync'],
    {
      fromVersion: unless(this.onlyPackage, text(this.fromVersion, { max: 256 })),
      toVersion: unless(this.onlyPackage, text(this.toVersion, { max: 256 })),
      toInclusive: unless(this.onlyPackage, { read: () => this.toInclusive(), write: (v) => (typeof v === 'boolean' ? (this.toInclusive.set(v), null) : 'true or false') }),
      maxVersions: this.bound('maxVersions', this.maxVersions, this.versionsMistyped, 'versions'),
      maxBytes: this.bound('maxBytes', this.maxBytes, this.bytesMistyped, 'bytes'),
      includePrereleases: {
        read: () => this.prereleases() ?? this.ceilingBounds()?.includePrereleases ?? null,
        write: (v) => (typeof v === 'boolean' ? (this.prereleases.set(v), null) : 'true or false'),
      },
    },
    {
      values: () => (this.edit ? this.update() : this.request()),
      chosen: (form) => this.mode.set(form === 'startRemoteDownload' ? 'once' : 'sync'),
      missing: (m) => `The dialog is open for one subject, ${this.data.title}; it has no field for ${m}.`,
    },
  );

  /** The request with the bounds the person set. */
  private readonly request = computed<RemoteDownloadRequest>(() => {
    const r: Record<string, unknown> = { ...this.data.request };
    if (this.maxVersions() !== null) r['maxVersions'] = this.maxVersions();
    if (this.maxBytes() !== null) r['maxBytes'] = this.maxBytes();
    if (this.prereleases() !== null) r['includePrereleases'] = this.prereleases();
    if (this.fromVersion()) r['fromVersion'] = this.fromVersion();
    if (this.toVersion()) {
      r['toVersion'] = this.toVersion();
      if (!this.toInclusive()) r['toInclusive'] = false;
    }
    if (this.edit) r['sync'] = this.edit.sync.id;
    return r as RemoteDownloadRequest;
  });

  /** The bounds the edit saves, each named: the range's as typed, null for none. */
  private readonly update = computed<RemoteDownloadSyncUpdate>(() => ({
    maxVersions: this.maxVersions() ?? this.ceilingBounds()?.maxVersions ?? 1,
    maxBytes: this.maxBytes() ?? this.ceilingBounds()?.maxBytes ?? 1,
    includePrereleases: this.prereleases() ?? false,
    fromVersion: this.fromVersion() || null,
    toVersion: this.toVersion() || null,
    toInclusive: !this.toVersion() || this.toInclusive(),
  }));

  protected readonly read = resource({
    params: () => (this.boundRefused() ? undefined : this.request()),
    loader: ({ params }) => this.api.preview(this.data.repository, params),
  });
  /** The preview of the bounds in the fields has answered: an answer for other bounds shows no count and lets nothing be saved. */
  protected readonly answered = computed(() => valueOf(this.read) !== undefined);
  /** The last answer, for the place it takes and for what no bound changes; the first one's bounds are the installation's, the ceiling. */
  private last: RemoteDownloadPreview | undefined;
  private ceiling: RemoteDownloadPreview['bounds'] | undefined = this.edit ? { ...this.edit.sync.bounds, ...this.edit.limits } : undefined;
  protected readonly preview = computed(() => {
    const v = valueOf(this.read);
    if (v) {
      this.last = v;
      this.ceiling ??= v.bounds;
    }
    return v ?? this.last;
  });
  /** The installation's bounds, once a preview answered: the fields stay while a refused bound is corrected. */
  protected readonly ceilingBounds = computed(() => (this.preview() || this.edit ? (this.ceiling ?? null) : null));
  /** A bound that is no number, or more than the installation allows: a sync set up before its limit was lowered opens so. */
  protected readonly versionsRefused = computed(() => this.versionsMistyped() || (this.maxVersions() ?? 1) > (this.edit?.limits.maxVersions ?? Infinity));
  protected readonly bytesRefused = computed(() => this.bytesMistyped() || (this.maxBytes() ?? 1) > (this.edit?.limits.maxBytes ?? Infinity));
  protected readonly boundRefused = computed(() => this.versionsRefused() || this.bytesRefused());
  /** The preview's failure, kept while it reads again (R-UI-216). */
  protected readonly failure = failureOf(this.read);
  private readonly locale = inject(LOCALE_ID);
  /** The member of the problem the notice shows as stages, not as a raw member. */
  protected readonly told = ['failure'] as const;
  /**
   * The upstream's failure a refused preview carries (R-CUR-036): its sentence, the stages of its request and their text for Copy
   * report; null for a refusal of another kind.
   */
  protected readonly upstreamFailure = computed(() => {
    const f = problemFailure(this.failure()?.problem);
    if (f === null) return null;
    const stages = requestStageRows(f, this.locale);
    return { sentence: plainText(failureSentence(f)), stages, report: stages.length > 0 ? stageReportLines(stages).join('\n') : null };
  });
  /** The sync was changed or removed by somebody else since the dialog opened (R-API-012): said, and nothing is saved. */
  protected readonly overtaken = computed(() => {
    if (!this.edit) return null;
    const e = this.startFailure() ?? this.failure();
    if (e?.status === 412) {
      return $localize`:@@upstream.preview.edit-stale:Somebody else changed this sync meanwhile. Close the dialog and open it again to see its bounds.`;
    }
    return e?.status === 404 && e.code === 'not_found' ? $localize`:@@upstream.preview.edit-gone:This sync was removed meanwhile. Close the dialog; there is nothing left to change.` : null;
  });
  /** The edited sync's bounds are other ones than it has. */
  private readonly altered = computed(() => {
    const was = this.edit?.sync.bounds;
    const now = this.update();
    return !was || (Object.keys(now) as (keyof typeof now)[]).some((k) => now[k] !== was[k]);
  });
  /** The new bounds take less than the sync's own somewhere: what it stored stays (Q-CUR-303). */
  protected readonly narrower = computed(() => {
    const was = this.edit?.sync.bounds;
    const now = this.update();
    if (!was) return false;
    return (
      now.maxVersions < was.maxVersions ||
      now.maxBytes < was.maxBytes ||
      (was.includePrereleases && !now.includePrereleases) ||
      (!!now.fromVersion && now.fromVersion !== was.fromVersion) ||
      (!!now.toVersion && (now.toVersion !== was.toVersion || (!now.toInclusive && was.toInclusive)))
    );
  });
  /** The button acts: the preview of these bounds answered, every field a bound, and for an edit something to save and a sync to save it to. */
  protected readonly ready = computed(
    () =>
      this.answered() && !this.failure() && !this.boundRefused() && !this.starting() && !this.syncRefused() && (!this.edit || (this.altered() && !this.overtaken())),
  );
  protected readonly fromError = computed(() => rangeErrorText(this.failure(), '/fromVersion'));
  protected readonly toError = computed(() => rangeErrorText(this.failure(), '/toVersion'));

  /** The pre-releases the bounds leave out, said under the box that takes them in (Q-CUR-304); 0 says nothing. */
  protected readonly leftOutPrereleases = computed(() => this.preview()?.prereleases ?? 0);

  /** The versions the opened package lists on its first page, offered in both fields; a failed read offers none. */
  private readonly listed = resource({
    params: () => (this.data.request.level === 'package' && this.data.request.name ? this.data.request.name : undefined),
    loader: async ({ params }) => (await this.catalogue.package(this.data.repository, params, null, '')).versions.map((v) => v.version),
  });
  protected readonly suggestions = computed<readonly string[]>(() => valueOf(this.listed) ?? []);

  protected readonly number = count;

  /** A bound the fill lowers: a whole number up to the installation's, which the preview answers first. */
  private bound(member: 'maxVersions' | 'maxBytes', signal: WritableSignal<number | null>, mistyped: WritableSignal<boolean>, what: string): FillField {
    return {
      read: () => signal() ?? this.ceilingBounds()?.[member] ?? null,
      write: (v) => {
        const top = this.ceiling?.[member];
        if (top === undefined) return 'The preview has not answered yet: the bounds take a value once it shows them.';
        if (typeof v !== 'number' || !Number.isInteger(v) || v < 1) return `a whole number of ${what} of at least 1`;
        if (v > top) return `The installation allows at most ${top} ${what}: a bound is only lowered.`;
        mistyped.set(false);
        signal.set(v < top || this.edit ? v : null);
        return null;
      },
    };
  }
  protected readonly noteText = previewNoteText;
  protected readonly size = formatSize;
  protected readonly approxSize = formatApproxSize;

  protected gib(bytes: number): string {
    return String(Math.round((bytes / GIB) * 100) / 100);
  }

  /** A bound of the range: blanks around it are dropped, and an empty field is no bound. */
  protected setFrom(value: string): void {
    this.fromVersion.set(value.trim());
  }

  protected setTo(value: string): void {
    this.toVersion.set(value.trim());
  }

  /** A bound is the installation's or a lower one: another value, or no number, is said at its field. */
  protected setVersions(value: string): void {
    this.setBound(this.maxVersions, this.versionsMistyped, Number(value), this.ceiling?.maxVersions);
  }

  protected setBytes(value: string): void {
    this.setBound(this.maxBytes, this.bytesMistyped, Math.round(Number(value) * GIB), this.ceiling?.maxBytes);
  }

  private setBound(bound: WritableSignal<number | null>, mistyped: WritableSignal<boolean>, n: number, top = Number.MAX_SAFE_INTEGER): void {
    const fits = Number.isInteger(n) && n >= 1 && n <= top;
    mistyped.set(!fits);
    if (fits) bound.set(n < top || this.edit ? n : null);
  }

  protected async submit(event: Event): Promise<void> {
    event.preventDefault();
    if (!this.ready()) return;
    this.starting.set(true);
    this.startFailure.set(null);
    try {
      if (this.edit) {
        const edited = await this.api.updateSync(this.data.repository, this.edit.sync.id, this.update(), this.edit.sync.revision);
        this.ref.close({ bulk: edited.bulk?.id ?? '', sync: true, edited });
        return;
      }
      if (this.syncing()) {
        const run = await this.api.createSync(this.data.repository, this.request(), newIdempotencyKey());
        this.ref.close({ bulk: run.bulk.id, sync: true });
        return;
      }
      const started = await this.api.start(this.data.repository, this.request(), newIdempotencyKey());
      this.ref.close({ bulk: started.bulk?.id ?? '', sync: false });
    } catch (e) {
      this.startFailure.set(asApiError(e));
    } finally {
      this.starting.set(false);
    }
  }
}
