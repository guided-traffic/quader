import { DecimalPipe, NgTemplateOutlet } from '@angular/common';
import { TimePipe } from '../../shared/time-pipe';
import {
  Component,
  DestroyRef,
  computed,
  effect,
  inject,
  input,
  output,
  signal,
  untracked,
  viewChild,
} from '@angular/core';
import { LIVE_SLOW_MS, live } from '../../core/live-refresh';
import { CdkMenu, CdkMenuItem, CdkMenuTrigger } from '@angular/cdk/menu';
import { RouterLink } from '@angular/router';
import { newIdempotencyKey } from '../../api/client';
import { JobReference } from '../../api/jobs-api';
import { ApiError } from '../../api/problem';
import { MirrorState, MirrorStatus, RepositoriesApi } from '../../api/repositories-api';
import { ErrorNotice } from '../../shared/error-notice';
import { TechnicalDetails } from '../../shared/technical-details';
import { jobStateText } from '../../shared/job-progress';
import { asApiError } from '../../shared/paged-resource';
import { formatSize } from '../packages/format-size';
import { Loading } from '../../shared/ui/loading';
import { Busy } from '../../shared/ui/busy';
import { Help } from '../../shared/ui/help';
import { MirrorFailures } from './mirror-failures';
import { MirrorSkipped } from './mirror-skipped';

/** The status is read again this often while a pass is in progress (R-UI-021, Q-UI-119). */
export const MIRROR_POLL_INTERVAL_MS = 5_000;

type Tone = 'ok' | 'warn' | 'bad' | 'neutral' | 'primary';

interface StateInfo {
  readonly label: string;
  readonly icon: string;
  readonly tone: Tone;
  readonly sentence: string;
}

/** What the panel says about the outcome of a run request (Q-UI-121). */
type RunNotice =
  | { readonly kind: 'started'; readonly job: JobReference; readonly full: boolean }
  | { readonly kind: 'running'; readonly job: JobReference | null }
  | { readonly kind: 'off' | 'paused' | 'unbounded' | 'not-applicable' };

/**
 * The words of a state; the colour is a second signal, never the only one (R-UI-044). `canSetBound`: the reader may change the
 * mirror's settings (`repositories:write-config`, Q-REPO-142); the sentence of a mirror without its bound tells only that reader to
 * set one, and every other reader that an administrator of the installation can (Q-UI-1061).
 */
export function stateInfo(status: MirrorStatus, canSetBound = false): StateInfo {
  switch (status.state) {
    case 'off':
      return {
        label: $localize`:@@mirror.state.off:Off`,
        icon: 'power_settings_new',
        tone: 'neutral',
        sentence: $localize`:@@mirror.state.off.text:The repository is in pull-through mode: no pass runs.`,
      };
    case 'paused':
      return {
        label: $localize`:@@mirror.state.paused:Paused`,
        icon: 'pause_circle',
        tone: 'neutral',
        sentence: $localize`:@@mirror.state.paused.text:No pass starts. Resume the mirror to continue.`,
      };
    case 'unbounded':
      return {
        label: $localize`:@@mirror.state.unbounded:No bound`,
        icon: 'block',
        tone: 'warn',
        sentence: canSetBound
          ? $localize`:@@mirror.state.unbounded.text:No pass starts: a mirror of a well-known registry needs packages to mirror whose patterns each start with a literal part, or a storage limit. Set one in the mirror settings and save.`
          : $localize`:@@mirror.state.unbounded.text-restricted:No pass starts: a mirror of a well-known registry needs packages to mirror whose patterns each start with a literal part, or a storage limit. Only an administrator of the installation can set one.`,
      };
    case 'running':
      return {
        label: $localize`:@@mirror.state.running:Running`,
        icon: 'sync',
        tone: 'primary',
        sentence: $localize`:@@mirror.state.running.text:A pass is in progress.`,
      };
    case 'waiting':
      return {
        label: $localize`:@@mirror.state.waiting:Waiting`,
        icon: 'hourglass_empty',
        tone: 'neutral',
        sentence: $localize`:@@mirror.state.waiting.text:A pass is in progress and waits for its next run, after a long rate-limit wait, a failure or a release.`,
      };
    case 'bound_reached':
      return {
        label: $localize`:@@mirror.state.bound:Bound reached`,
        icon: 'warning',
        tone: 'warn',
        sentence: $localize`:@@mirror.state.bound.text:A storage bound stops the additions of the mirror. Raise the bound or make room.`,
      };
    case 'failing':
      return {
        label: $localize`:@@mirror.state.failing:Failing`,
        icon: 'error',
        tone: 'bad',
        sentence:
          status.errors.consecutiveFailures === 1
            ? $localize`:@@mirror.state.failing.text-one:The last pass failed.`
            : $localize`:@@mirror.state.failing.text:The last passes failed ${status.errors.consecutiveFailures}:count:\u00a0times in a row.`,
      };
    default:
      return {
        label: $localize`:@@mirror.state.scheduled:Scheduled`,
        icon: status.lastCompletePass?.outcome === 'complete' ? 'check_circle' : 'schedule',
        tone: status.lastCompletePass?.outcome === 'complete' ? 'ok' : 'neutral',
        sentence: $localize`:@@mirror.state.scheduled.text:No pass is in progress; the next one starts when it is due.`,
      };
  }
}

/** The polling rule: a pass is in progress. */
export function mirrorActive(state: MirrorState): boolean {
  return state === 'running' || state === 'waiting';
}

function outcomeText(outcome: string): string {
  switch (outcome) {
    case 'complete':
      return $localize`:@@mirror.outcome.complete:Complete`;
    case 'partial':
      return $localize`:@@mirror.outcome.partial:Partial: some packages failed`;
    case 'bound_reached':
      return $localize`:@@mirror.outcome.bound:Stopped at a storage bound`;
    case 'offline':
      return $localize`:@@mirror.outcome.offline:Not run: the repository is offline`;
    case 'stopped':
      return $localize`:@@mirror.outcome.stopped:Stopped before the end`;
    default:
      return outcome;
  }
}

function kindText(kind: string): string {
  return kind === 'full'
    ? $localize`:@@mirror.kind.full:Full`
    : $localize`:@@mirror.kind.incremental:Incremental`;
}

function methodText(method: string | null): string {
  switch (method) {
    case 'feed':
      return $localize`:@@mirror.discovery.feed:Change feed`;
    case 'listing':
      return $localize`:@@mirror.discovery.listing:Listing`;
    case 'names':
      return $localize`:@@mirror.discovery.names:Names list`;
    default:
      return '–';
  }
}

function boundText(kind: string): string {
  switch (kind) {
    case 'bytes':
      return $localize`:@@mirror.bound.bytes:the storage limit of the mirror`;
    case 'quota':
      return $localize`:@@mirror.bound.quota:the storage quota of the project`;
    default:
      return $localize`:@@mirror.bound.capacity:the warning level of the installation's storage`;
  }
}

/** The code of a mirror's last failed pass attempt (R-REPO-056); null when no attempt failed. */
export type MirrorErrorCode = MirrorStatus['errors']['lastCode'];

/** Why a mirror's last pass attempt failed, in the screen's words (R-UI-214), by the code the pass recorded (R-REPO-056). */
export function mirrorErrorText(code: MirrorErrorCode): string {
  switch (code) {
    case 'discovery_unavailable':
      return $localize`:@@mirror.error.discovery-unavailable:The upstream does not offer the way of listing its packages that the mirror is set to use.`;
    case 'discovery_failed':
      return $localize`:@@mirror.error.discovery-failed:Listing the upstream's packages failed.`;
    case 'discovery_stalled':
      return $localize`:@@mirror.error.discovery-stalled:Listing the upstream's packages stopped making progress.`;
    case 'cursor_too_large':
      return $localize`:@@mirror.error.cursor:The upstream's listing cannot be followed: its position is too large to keep.`;
    case 'not_applicable':
      return $localize`:@@mirror.error.not-applicable:This format has no way of listing an upstream's packages.`;
    case 'upstream_unavailable':
      return $localize`:@@mirror.error.upstream:The upstream could not be reached.`;
    case 'internal':
      return $localize`:@@mirror.error.internal:An error of the installation itself stopped the pass.`;
    case null:
      return $localize`:@@mirror.error.other:The pass failed.`;
  }
}

/** The most characters the server keeps of a pass's note: one that long may end within a name. */
const NOTE_MAX = 256;

/** Why a pass over a Debian archive left a suite or an index out, for one part `<code>: <name>` of its note; null for any other text. */
function leftOutText(part: string): string | null {
  const [, code, name] = /^([a-z_]+): (.+)$/.exec(part) ?? [];
  if (!code || !name) return null;
  switch (code) {
    case 'suite_unavailable':
      return $localize`:@@mirror.left-out.suite-unavailable:The archive did not answer for the suite ${name}:suite:.`;
    case 'release_unverified':
      return $localize`:@@mirror.left-out.release-unverified:The release of ${name}:suite: is not signed by a key of this repository.`;
    case 'release_expired':
      return $localize`:@@mirror.left-out.release-expired:The release of ${name}:suite: is past its end date.`;
    case 'release_rollback':
      return $localize`:@@mirror.left-out.release-rollback:The archive offers an older release of ${name}:suite: than the one stored.`;
    case 'index_unlisted':
      return $localize`:@@mirror.left-out.index-unlisted:The release does not list the index ${name}:path:.`;
    default:
      return null;
  }
}

/**
 * The parts of a pass's note the screen has a sentence for (formats/debian.md Q-DEB-73960), in the note's order. The note joins them with
 * "; "; the last part of a note of the full length can be cut, so it gets none and is read in the note.
 */
export function mirrorLeftOut(note: string | null): string[] {
  if (!note) return [];
  const parts = note.split('; ');
  if ([...note].length >= NOTE_MAX) parts.pop();
  return parts.map(leftOutText).filter((sentence) => sentence !== null);
}

/**
 * The status of a remote repository's mirror (R-UI-021, R-REPO-056, Q-UI-104, Q-UI-105): the state in
 * words, the pass in progress, the last complete pass, the next pass, the last error, the rate-limit
 * waits and the bound, read from `GET /api/v1/repositories/{key}/mirror`. While a pass is in progress
 * the status is read again every few seconds; the polling ends when the panel is left. Where a pass left packages failed, their list
 * stands under the status, each saying why (`<quader-mirror-failures>`, R-REPO-086), and the count links to it; so do the versions the
 * passes left out (`<quader-mirror-skipped>`, Q-REPO-69110). **Pause** and
 * **Resume** are the parent's patch of the document (`setPaused`); **Run a pass now** and, from its
 * menu, **Run a full pass** post `…/mirror/run` here.
 */
@Component({
  selector: 'quader-mirror-status',
  imports: [Busy, Loading, TimePipe, DecimalPipe, NgTemplateOutlet, CdkMenu, CdkMenuItem, CdkMenuTrigger, RouterLink, ErrorNotice, TechnicalDetails, MirrorFailures, MirrorSkipped, Help],
  template: `
    <section class="status" aria-labelledby="mirror-status-heading">
      <h2 id="mirror-status-heading" i18n="@@mirror.status.heading">Mirror status</h2>

      @if (failure(); as f) {
        <quader-error-notice [error]="f" (retry)="load()" />
      } @else if (status(); as s) {
        @if (info(); as i) {
          <p class="state" data-testid="mirror-state" [attr.data-state]="s.state">
            <span class="chip" [class.ok]="i.tone === 'ok'" [class.warn]="i.tone === 'warn'" [class.bad]="i.tone === 'bad'" [class.primary]="i.tone === 'primary'">
              <span class="material-icons inline" aria-hidden="true">{{ i.icon }}</span>
              <strong>{{ i.label }}</strong>
            </span>
            <span class="sentence">{{ i.sentence }}</span>
          </p>
        }

        <!-- Pause and Resume write the document, an editor's act; a pass is requested by an editor or a holder of manage (R-REPO-056). -->
        @if (canChange() || canRun()) {
          <div class="buttons">
            @if (canChange()) {
              @if (s.state === 'paused') {
                <button class="btn btn-default" type="button" [disabled]="busy()" [quaderBusy]="busy()" (click)="setPaused.emit(false)">
                  <ng-container i18n="@@mirror.resume">Resume</ng-container>
                </button>
              } @else {
                <button class="btn btn-default" type="button" [disabled]="busy() || s.state === 'off'" [quaderBusy]="busy()" (click)="setPaused.emit(true)">
                  <ng-container i18n="@@mirror.pause">Pause</ng-container>
                </button>
              }
            }
            <span class="split">
              <button quaderBusy
                class="btn btn-confirm"
                type="button"
                [disabled]="requesting() || s.state === 'unbounded'"
                [attr.aria-describedby]="s.state === 'unbounded' ? 'mirror-run-why' : null"
                (click)="run(false)"
              >
                <ng-container i18n="@@mirror.run">Run a pass now</ng-container>
              </button>
              <button
                type="button"
                class="btn btn-confirm more"
                [disabled]="requesting() || s.state === 'unbounded'"
                [attr.aria-describedby]="s.state === 'unbounded' ? 'mirror-run-why' : null"
                [cdkMenuTriggerFor]="runMenu"
                aria-label="More ways to run a pass"
                i18n-aria-label="@@mirror.run.more"
              >
                <span class="material-icons" aria-hidden="true">arrow_drop_down</span>
              </button>
              <ng-template #runMenu>
                <div class="menu" cdkMenu>
                  <button type="button" class="menu-item" cdkMenuItem (cdkMenuItemTriggered)="run(true)">
                    <ng-container i18n="@@mirror.run.full">Run a full pass</ng-container>
                  </button>
                </div>
              </ng-template>
            </span>
            @if (s.state === 'unbounded') {
              <span class="hint" id="mirror-run-why" i18n="@@mirror.run.why-unbounded">No pass runs until the mirror has a bound.</span>
            }
          </div>
        }

        <div class="notices" role="status" aria-live="polite">
          @if (notice(); as n) {
            @switch (n.kind) {
              @case ('started') {
                <p>
                  <span class="material-icons inline" aria-hidden="true">play_circle</span>
                  @if (n.full) {
                    <ng-container i18n="@@mirror.run.started-full">A full pass is queued.</ng-container>
                  } @else {
                    <ng-container i18n="@@mirror.run.started">A pass is queued.</ng-container>
                  }&ngsp;
                  <ng-container *ngTemplateOutlet="jobLink; context: { job: n.job }" />
                </p>
              }
              @case ('running') {
                <p>
                  <span class="material-icons inline" aria-hidden="true">sync</span>
                  <ng-container i18n="@@mirror.run.running">A pass is already queued or running.</ng-container>&ngsp;
                  @if (n.job; as job) {
                    <ng-container *ngTemplateOutlet="jobLink; context: { job }" />
                  }
                </p>
              }
              @case ('off') {
                <p class="field-error">
                  <span class="material-icons inline" aria-hidden="true">error</span>
                  <ng-container i18n="@@mirror.run.off">The repository is in pull-through mode; there is no mirror to run. Choose mode mirror and save first.</ng-container>
                </p>
              }
              @case ('paused') {
                <p class="field-error">
                  <span class="material-icons inline" aria-hidden="true">error</span>
                  <ng-container i18n="@@mirror.run.paused">The mirror is paused. Resume it to run a pass.</ng-container>
                </p>
              }
              @case ('unbounded') {
                <p class="field-error">
                  <span class="material-icons inline" aria-hidden="true">error</span>
                  <ng-container i18n="@@mirror.run.unbounded">The mirror has no bound, so no pass runs. Set the packages to mirror or a storage limit and save first.</ng-container>
                </p>
              }
              @case ('not-applicable') {
                <p class="field-error">
                  <span class="material-icons inline" aria-hidden="true">error</span>
                  <ng-container i18n="@@mirror.run.not-applicable">Only a remote repository has a mirror.</ng-container>
                </p>
              }
            }
          }
          @if (runFailure(); as f) {
            <quader-error-notice [error]="f" />
          }
        </div>

        <!-- The groups of facts share one term column, as wide as the widest term of all of them (the owner's rule of 2026-11-29:
             stacked lists of the same columns share their column lines). -->
        <div class="fact-groups">
        @if (s.pass; as p) {
          <h3 i18n="@@mirror.pass.heading">Pass in progress</h3>
          <dl class="facts" data-testid="mirror-pass">
            <dt i18n="@@mirror.pass.kind">Kind</dt>
            <dd>{{ kind(p.kind) }}</dd>
            <dt i18n="@@mirror.pass.method">Discovery method</dt>
            <dd>{{ method(p.method) }}</dd>
            <dt i18n="@@mirror.pass.started">Started</dt>
            <dd><time [attr.datetime]="p.startedAt">{{ p.startedAt | time }}</time></dd>
            <dt i18n="@@mirror.pass.names">Names discovered</dt>
            <dd>{{ p.namesDiscovered | number }}</dd>
            <dt i18n="@@mirror.pass.done">Packages done</dt>
            <dd>{{ p.packagesDone | number }}</dd>
            <dt i18n="@@mirror.pass.pending">Packages pending</dt>
            <dd>{{ p.packagesPending | number }}</dd>
            <dt i18n="@@mirror.pass.failed">Packages failed</dt>
            <dd>{{ p.packagesFailed | number }}<ng-container *ngTemplateOutlet="showFailed; context: { n: p.packagesFailed }" /></dd>
            <dt i18n="@@mirror.pass.items">Items stored</dt>
            <dd>{{ p.itemsStored | number }}</dd>
            <dt i18n="@@mirror.pass.bytes">Bytes stored</dt>
            <dd [attr.title]="(p.bytesStored | number) + ' B'">{{ size(p.bytesStored) }}</dd>
            <dt i18n="@@mirror.pass.discovery-done">Discovery</dt>
            <dd>
              @if (readingIndexes(p); as i) {
                <quader-loading [inline]="true" [status]="false" i18n="@@mirror.pass.reading-indexes"
                  ><span class="help-anchor">Reading the package indexes:&nbsp;{{ i.read | number }} of {{ i.total | number }}</span><quader-help [text]="indexesHelp" [about]="indexesName" /></quader-loading>
              } @else if (p.discoveryDone) {
                <ng-container i18n="@@mirror.pass.discovery-finished">finished</ng-container>
              } @else {
                <ng-container i18n="@@mirror.pass.discovery-running">still running</ng-container>
              }
            </dd>
            <dt i18n="@@mirror.pass.job">Job</dt>
            <dd>
              @if (p.job; as job) {
                <ng-container *ngTemplateOutlet="jobLink; context: { job }" />
              } @else {
                <span i18n="@@mirror.pass.no-job">The job has been removed.</span>
              }
            </dd>
          </dl>
        }

        <h3 i18n="@@mirror.last.heading">Last complete pass</h3>
        @if (s.lastCompletePass; as l) {
          <dl class="facts" data-testid="mirror-last-pass">
            <dt i18n="@@mirror.last.outcome">Outcome</dt>
            <dd>{{ outcome(l.outcome) }}</dd>
            <dt i18n="@@mirror.pass.kind">Kind</dt>
            <dd>{{ kind(l.kind) }}</dd>
            <dt i18n="@@mirror.pass.method">Discovery method</dt>
            <dd>{{ method(l.method) }}</dd>
            <dt i18n="@@mirror.last.started">Started</dt>
            <dd><time [attr.datetime]="l.startedAt">{{ l.startedAt | time }}</time></dd>
            <dt i18n="@@mirror.last.finished">Finished</dt>
            <dd><time [attr.datetime]="l.finishedAt">{{ l.finishedAt | time }}</time></dd>
            <dt i18n="@@mirror.last.packages">Packages</dt>
            <dd>{{ l.packages | number }}</dd>
            <dt i18n="@@mirror.pass.failed">Packages failed</dt>
            <dd>{{ l.packagesFailed | number }}<ng-container *ngTemplateOutlet="showFailed; context: { n: l.packagesFailed }" /></dd>
            <!-- The versions the upstream has and Quader cannot store (Q-REPO-69110): only where the mirror left one out. -->
            @if (s.versionsSkipped > 0) {
              <dt i18n="@@mirror.last.skipped">Versions left out</dt>
              <dd data-testid="mirror-skipped-count">
                {{ s.versionsSkipped | number }}&ngsp;<button type="button" class="btn btn-tertiary on-line" (click)="showSkipped()">
                  <ng-container i18n="@@mirror.failures.show">Show them</ng-container>
                </button>
              </dd>
            }
            <dt i18n="@@mirror.pass.items">Items stored</dt>
            <dd>{{ l.itemsStored | number }}</dd>
            <dt i18n="@@mirror.pass.bytes">Bytes stored</dt>
            <dd [attr.title]="(l.bytesStored | number) + ' B'">{{ size(l.bytesStored) }}</dd>
            <dt i18n="@@mirror.last.discovery">Discovery saw everything</dt>
            <dd>
              @if (l.discoveryComplete) {
                <ng-container i18n="@@mirror.last.yes">Yes</ng-container>
              } @else {
                <span class="warn">
                  <span class="material-icons inline" aria-hidden="true">warning</span>
                  <ng-container i18n="@@mirror.last.no">No</ng-container>
                </span>
                <!-- What a pass over a Debian archive left out, in words; the format's own English note, folded (R-UI-214), holds the rest. -->
                @if (leftOut(l.discoveryNote); as sentences) {
                  @if (sentences.length > 0) {
                    <ul class="left-out" data-testid="mirror-left-out">
                      @for (sentence of sentences; track $index) {
                        <li>{{ sentence }}</li>
                      }
                    </ul>
                  }
                }
                @if (l.discoveryNote) {
                  <quader-technical-details [text]="l.discoveryNote" />
                }
              }
            </dd>
          </dl>
        } @else {
          <p class="hint" i18n="@@mirror.last.none">No pass has completed yet.</p>
        }

        <h3 i18n="@@mirror.next.heading">Next pass</h3>
        <dl class="facts" data-testid="mirror-next">
          <dt i18n="@@mirror.next.at">Due</dt>
          <dd>
            @if (s.state === 'paused' || s.state === 'off' || s.state === 'unbounded') {
              <ng-container i18n="@@mirror.next.none">No pass is planned.</ng-container>
            } @else if (s.nextPassAt; as at) {
              <time [attr.datetime]="at">{{ at | time }}</time>
            } @else {
              <ng-container i18n="@@mirror.next.dispatch">At the next dispatch, within a minute.</ng-container>
            }
          </dd>
          <dt i18n="@@mirror.next.full">Last full pass</dt>
          <dd>
            @if (s.lastFullPassAt; as at) {
              <time [attr.datetime]="at">{{ at | time }}</time>
            } @else {
              –
            }
          </dd>
        </dl>

        <h3 i18n="@@mirror.error.heading">Last error</h3>
        @if (s.errors.lastCode || s.errors.lastMessage) {
          <dl class="facts" data-testid="mirror-error">
            <!-- The failure in the screen's words; the pass's own English message and its code are a technical detail (R-UI-214). -->
            <dt i18n="@@mirror.error.reason">Reason</dt>
            <dd>
              {{ errorText(s.errors.lastCode) }}
              <quader-technical-details [text]="s.errors.lastMessage" [code]="s.errors.lastCode" />
            </dd>
            <dt i18n="@@mirror.error.at">Time</dt>
            <dd>
              @if (s.errors.lastAt; as at) {
                <time [attr.datetime]="at">{{ at | time }}</time>
              } @else {
                –
              }
            </dd>
            <dt i18n="@@mirror.error.failures">Failures in a row</dt>
            <dd>{{ s.errors.consecutiveFailures }}</dd>
          </dl>
        } @else {
          <p class="hint" i18n="@@mirror.error.none">No error.</p>
        }

        <h3 i18n="@@mirror.rate.heading">Rate-limit waits</h3>
        <dl class="facts" data-testid="mirror-rate">
          <dt i18n="@@mirror.rate.waits">Waits</dt>
          <dd>{{ s.rateLimit.waits | number }}</dd>
          <dt i18n="@@mirror.rate.seconds">Seconds waited</dt>
          <dd>{{ s.rateLimit.waitSeconds | number }}</dd>
          <dt i18n="@@mirror.rate.last">Last answer</dt>
          <dd>
            @if (s.rateLimit.lastStatus !== null) {
              HTTP {{ s.rateLimit.lastStatus }}
              @if (s.rateLimit.lastAt; as at) {
                <ng-container i18n="@@mirror.rate.at">at</ng-container>&ngsp;<time [attr.datetime]="at">{{ at | time }}</time>
              }
            } @else {
              –
            }
          </dd>
          @if (s.rateLimit.until; as until) {
            <dt i18n="@@mirror.rate.until">Waiting until</dt>
            <dd><time [attr.datetime]="until">{{ until | time }}</time></dd>
          }
        </dl>

        <h3 i18n="@@mirror.bound.heading">Bound</h3>
        <dl class="facts" data-testid="mirror-bound">
          <dt i18n="@@mirror.bound.max">Storage limit</dt>
          <dd>
            @if (s.bound.maxBytes !== null) {
              <span [attr.title]="(s.bound.maxBytes | number) + ' B'">{{ size(s.bound.maxBytes) }}</span>
            } @else {
              <ng-container i18n="@@mirror.bound.unlimited">No limit of its own</ng-container>
            }
          </dd>
          <dt i18n="@@mirror.bound.used">Stored</dt>
          <dd [attr.title]="(s.bound.usedBytes | number) + ' B'">{{ size(s.bound.usedBytes) }}</dd>
          <dt i18n="@@mirror.bound.reached">Reached</dt>
          <dd>
            @if (s.bound.reached; as kind) {
              <span class="warn">
                <span class="material-icons inline" aria-hidden="true">warning</span>
                <ng-container i18n="@@mirror.bound.reached-yes">Yes</ng-container>
              </span>
              <!-- The bound's words beside the status, not in it: a pill of a long phrase ran past the panel at 390 px. -->
              &ngsp;<ng-container i18n="@@mirror.bound.reached-by">by {{ boundKind(kind) }}</ng-container>
              @if (s.bound.at; as at) {
                &ngsp;<ng-container i18n="@@mirror.rate.at">at</ng-container>&ngsp;<time [attr.datetime]="at">{{ at | time }}</time>
              }
            } @else {
              <ng-container i18n="@@mirror.bound.no">No</ng-container>
            }
          </dd>
        </dl>
        </div>

        @if (failedShown()) {
          <!-- The packages the passes left failed, each saying why, with its details on demand (R-REPO-086, R-UI-299). -->
          <quader-mirror-failures #failures [key]="key()" [active]="active()" />
        }
        @if (s.versionsSkipped > 0) {
          <!-- The versions the passes left out, each saying why (R-REPO-056, Q-REPO-69110). -->
          <quader-mirror-skipped #skipped [key]="key()" [active]="active()" />
        }
      } @else {
        <quader-loading i18n="@@mirror.status.loading">Loading the status.</quader-loading>
      }
    </section>

    <!-- The count of failed packages links to their list below the status (R-REPO-086). -->
    <ng-template #showFailed let-n="n">
      @if (n > 0) {
        &ngsp;<button type="button" class="btn btn-tertiary on-line" data-testid="mirror-failures-show" (click)="showFailures()">
          <ng-container i18n="@@mirror.failures.show">Show them</ng-container>
        </button>
      }
    </ng-template>

    <ng-template #jobLink let-job="job">
      <a routerLink="/admin/system/jobs" [queryParams]="{ kind: 'mirror-pass' }">
        <ng-container i18n="@@mirror.job.link">Open the mirror jobs</ng-container>
      </a>
      (<span i18n="@@mirror.job.is">job</span>&ngsp;<span class="with-stop"><code translate="no">{{ job.id }}</code>,</span>&ngsp;{{ jobState(job) }})
    </ng-template>
  `,
  styles: `
    .status {
      margin-block-end: var(--quader-space-6);
    }
    h3 {
      margin-block: var(--quader-space-4) var(--quader-space-2);
      font: var(--quader-type-title-small);
    }
    .state {
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      gap: var(--quader-space-3);
      margin-block: var(--quader-space-2);
    }
    .chip {
      display: inline-flex;
      align-items: center;
      padding: var(--quader-space-1) var(--quader-space-3);
      border: 1px solid currentColor;
      border-radius: var(--quader-pill-radius);
    }
    .chip.primary {
      color: var(--quader-accent);
    }
    .buttons {
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      gap: var(--quader-space-3);
      margin-block: var(--quader-space-3);
    }
    .split {
      display: inline-flex;
      gap: 2px;
    }
    /* Why the run is disabled, beside the buttons and on their middle (Q-UI-1061). */
    .buttons .hint {
      margin: 0;
    }
    /* A term takes at most 40 % of a narrow list, so that a time keeps its one line beside "Discovery saw everything" at 390 px. */
    /* The groups share one term column (.fact-groups of _catalog-screens.scss), here two columns at every width. */
    .fact-groups {
      grid-template-columns: fit-content(40%) minmax(0, 1fr);
    }
    .fact-groups > .hint {
      margin: 0;
    }
    .fact-groups > .facts {
      row-gap: var(--quader-space-1);
    }
    /* Two columns at every width, so not the narrow lists' space above a term (facts-stacked of _catalog-screens.scss): it put each
       value 8 px above its term at 390 px. The value starts on its term's first line, as in every list of two columns. */
    .facts dd + dt {
      margin-block-start: 0;
    }
    /* A sentence for each suite and index a pass left out; a long path breaks inside itself. */
    .left-out {
      margin: 0;
      padding: 0;
      list-style: none;
      overflow-wrap: anywhere;
    }
    /* A time after words ("HTTP 429 at …") moves to the next line whole (R-UI-171). */
    .facts time {
      white-space: nowrap;
    }
    .notices p {
      margin-block: var(--quader-space-2);
    }
  `,
})
export class MirrorStatusPanel {
  private readonly api = inject(RepositoriesApi);
  private readonly destroyed = inject(DestroyRef);

  readonly key = input.required<string>();
  /** May pause and resume, and request a pass: the same permission as saving the repository (Q-UI-120). */
  readonly canChange = input(false);
  /**
   * May request a pass without editing the settings: a holder of `manage` on the repository, whom the API lets run one (R-REPO-056,
   * R-UI-087); Pause and Resume stay the editor's.
   */
  readonly canRun = input(false);
  /** May change the mirror's settings, its bound among them: `repositories:write-config` (Q-REPO-142, Q-UI-1061). */
  readonly canSetBound = input(false);
  /** A pause or resume is being written. */
  readonly busy = input(false);
  /** Changes when the parent changed the document (a pause, a resume, a save): the status is read again. */
  readonly refresh = input(0);
  readonly intervalMs = input(MIRROR_POLL_INTERVAL_MS);
  /** The user asked to pause (`true`) or resume (`false`); the parent patches the document with its `If-Match`. */
  readonly setPaused = output<boolean>();

  protected readonly status = signal<MirrorStatus | null>(null);
  /** The pass's index step while its job runs; one that waits for its next run reads nothing. */
  protected readonly readingIndexes = (p: NonNullable<MirrorStatus['pass']>) => (p.job?.state === 'running' ? p.readingIndexes : null);
  protected readonly indexesName = $localize`:@@mirror.pass.reading-indexes.name:the package indexes`;
  protected readonly indexesHelp = $localize`:@@mirror.pass.reading-indexes.help:The upstream's lists of packages, sources and descriptions the mirror covers. A pass that is interrupted here goes on where it stopped.`;
  protected readonly errorText = mirrorErrorText;
  protected readonly leftOut = mirrorLeftOut;
  protected readonly failure = signal<ApiError | null>(null);
  protected readonly requesting = signal(false);
  protected readonly notice = signal<RunNotice | null>(null);
  protected readonly runFailure = signal<ApiError | null>(null);
  protected readonly info = computed(() => {
    const s = this.status();
    return s ? stateInfo(s, this.canSetBound()) : null;
  });
  /** The passes left packages failed, this one or the last complete one: their list stands under the status (R-REPO-086). */
  protected readonly failedShown = computed(() => {
    const s = this.status();
    return !!s && ((s.pass?.packagesFailed ?? 0) > 0 || (s.lastCompletePass?.packagesFailed ?? 0) > 0);
  });
  protected readonly active = computed(() => {
    const s = this.status();
    return !!s && mirrorActive(s.state);
  });
  private readonly failures = viewChild<MirrorFailures>('failures');
  private readonly skipped = viewChild<MirrorSkipped>('skipped');

  private generation = 0;

  constructor() {
    this.destroyed.onDestroy(() => this.stop());
    effect(() => {
      this.key();
      this.refresh();
      untracked(() => this.load());
    });
    // Read again in place (R-UI-213): every few seconds while a pass runs, every half minute while none does, so a pass the schedule
    // starts shows without a reload. A failed read keeps the status shown.
    live({
      reload: async () => {
        if (this.status() === null) return;
        const run = this.generation;
        const status = await this.api.mirrorStatus(this.key());
        if (run !== this.generation) return;
        this.status.set(status);
        this.failure.set(null);
      },
      every: () => {
        const s = this.status();
        return s && mirrorActive(s.state) ? this.intervalMs() : LIVE_SLOW_MS;
      },
    });
  }

  protected showFailures(): void {
    this.failures()?.show();
  }

  protected showSkipped(): void {
    this.skipped()?.show();
  }

  protected kind = kindText;
  protected method = methodText;
  protected outcome = outcomeText;
  protected boundKind = boundText;
  protected size = formatSize;
  protected jobState(job: JobReference): string {
    return jobStateText(job.state);
  }

  /** Reads the status; a failure before stays until the answer, so its notice stays in place while it reads again (R-UI-216). */
  protected load(): void {
    this.stop();
    void this.poll(++this.generation);
  }

  private stop(): void {
    this.generation++;
  }

  private async poll(run: number): Promise<void> {
    try {
      const status = await this.api.mirrorStatus(this.key());
      if (run !== this.generation) return;
      this.status.set(status);
      this.failure.set(null);
    } catch (e) {
      if (run === this.generation) this.failure.set(asApiError(e));
    }
  }

  protected async run(full: boolean): Promise<void> {
    if (this.requesting()) return;
    this.requesting.set(true);
    this.notice.set(null);
    this.runFailure.set(null);
    try {
      const job = await this.api.runMirror(this.key(), full, newIdempotencyKey());
      this.notice.set({ kind: 'started', job, full });
    } catch (e) {
      this.runError(asApiError(e));
    } finally {
      this.requesting.set(false);
    }
    this.load();
  }

  /** The refusals of the run operation are answers, not failures (Q-UI-121). */
  private runError(error: ApiError): void {
    switch (error.code) {
      case 'mirror_pass_running': {
        const job = error.problem?.['job'] as JobReference | undefined;
        this.notice.set({ kind: 'running', job: job ?? null });
        return;
      }
      case 'mirror_off':
        this.notice.set({ kind: 'off' });
        return;
      case 'mirror_paused':
        this.notice.set({ kind: 'paused' });
        return;
      case 'mirror_unbounded':
        this.notice.set({ kind: 'unbounded' });
        return;
      case 'not_applicable':
        this.notice.set({ kind: 'not-applicable' });
        return;
      default:
        this.runFailure.set(error);
    }
  }
}
