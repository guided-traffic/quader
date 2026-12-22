import { Component, computed, inject, signal } from '@angular/core';
import { DIALOG_DATA, DialogClose, DialogRef, DialogTitle } from '../../shared/ui/dialog';
import { newIdempotencyKey } from '../../api/client';
import { ApiError } from '../../api/problem';
import { Versioned } from '../../api/repositories-api';
import {
  DISMISSAL_REASONS,
  VulnerabilitiesApi,
  VulnerabilityDismissalReason,
  VulnerabilityFindingDetail,
  VulnerabilityFindingPatch,
  VulnerabilitySetStatusResult,
  VulnerabilityStatus,
} from '../../api/vulnerabilities-api';
import { describeProblem } from '../../core/http/problem-messages';
import { TextField, SelectField } from '../../shared/access/fields';
import { ProblemWords, fieldMessage } from '../../shared/field-errors';
import { ErrorNotice } from '../../shared/error-notice';
import { asApiError } from '../../shared/paged-resource';
import { dismissalLabel, statusLabel } from './vuln-labels';
import { Busy } from '../../shared/ui/busy';
import { AgentMark } from '../../shared/agent-fill';
import { agentFill, guarded, oneOf, text } from '../../shared/agent-fill-map';

/** What a triage dialog acts on: a finding with the label the user knows it by. */
export interface TriageTarget {
  readonly id: string;
  /** `package@version in repository`, shown in the confirmation and in the per-row results. */
  readonly label: string;
  readonly repository: string;
}

export interface TriageDialogData {
  /** `single` changes one finding with its `ETag`; `bulk` posts the ids to the set-status operation. */
  readonly mode: 'single' | 'bulk';
  readonly targets: readonly TriageTarget[];
  /** The status the dialog opens with. */
  readonly status: VulnerabilityStatus;
  /** The statuses a bulk dialog offers; a single dialog has its status fixed by the action that opened it. */
  readonly choices?: readonly VulnerabilityStatus[];
  /** The `ETag` of the finding a single dialog changes. */
  readonly etag?: string;
}

export interface TriageDialogResult {
  readonly detail?: Versioned<VulnerabilityFindingDetail>;
  readonly bulk?: VulnerabilitySetStatusResult;
}

/** How long a dismissal lasts (R-VULN-031): for good, a preset number of days, or until the end of a day the triager picks. */
export type DismissalTerm = 'permanent' | 'd30' | 'd90' | 'd365' | 'date';

const DAY_MS = 86_400_000;
const TERM_DAYS: Readonly<Record<string, number>> = { d30: 30, d90: 90, d365: 365 };
/** The last day a picked date may name: its end lies at most 365 days ahead (R-VULN-031). */
const LAST_DAY = 364;

/**
 * The term a dismissal gets while the triager has not chosen one (R-VULN-031, owner 2026-12-06): an accepted risk is looked at
 * again after 90 days, every other reason is a fact that does not change and stays dismissed.
 */
export function defaultTerm(reason: VulnerabilityDismissalReason | ''): DismissalTerm {
  return reason === 'risk_accepted' ? 'd90' : 'permanent';
}

/** `YYYY-MM-DD` of a day in the viewer's time zone. */
function dayText(at: Date): string {
  const p = (n: number) => String(n).padStart(2, '0');
  return `${at.getFullYear()}-${p(at.getMonth() + 1)}-${p(at.getDate())}`;
}

/**
 * The end of a dismissal as the API takes it (RFC 3339), null for a permanent one: a preset counts its days from `now`, a picked
 * day ends at 23:59:59 of that day in the viewer's time zone.
 */
export function dismissalEnd(term: DismissalTerm, day: string, now: number = Date.now()): string | null {
  if (term === 'permanent') return null;
  if (term !== 'date') return new Date(now + TERM_DAYS[term]! * DAY_MS).toISOString();
  const [y, m, d] = day.split('-').map(Number);
  return new Date(y!, m! - 1, d!, 23, 59, 59).toISOString();
}

/**
 * The dialog of a status change (R-VULN-022): one finding with its `ETag` (`PATCH`) or several at once (`POST …/set-status`
 * with an idempotency key that lives as long as the dialog, R-UI-042). `dismissed` asks for the reason, which the API
 * requires, and for how long (R-VULN-031): the reason's default term until the triager picks one; `blocked` says that every client of the repository, and of the virtual repositories that contain it, will be
 * refused the version. A bulk change reports one result per row and stays open until the user closes it, so that a
 * `finding_not_confirmed` of one row is not lost.
 */
@Component({
  selector: 'quader-triage-dialog',
  imports: [AgentMark, Busy, DialogTitle, DialogClose, ErrorNotice, SelectField, TextField],
  template: `
    <h2 quaderDialogTitle data-agent-form="updateVulnerabilityFinding setVulnerabilityFindingsStatus">{{ title() }}</h2>
    @if (results(); as r) {
      <div class="dialog-body">
        <p role="status">{{ summary() }}</p>
        <table class="data bulk-results">
          <caption class="visually-hidden" i18n="@@vuln.triage.results-caption">Result per finding</caption>
          <thead>
            <tr>
              <th scope="col" i18n="@@vuln.triage.col-finding">Finding</th>
              <th scope="col" i18n="@@vuln.triage.col-result">Result</th>
            </tr>
          </thead>
          <tbody>
            @for (row of r.results; track row.id) {
              <tr>
                <th scope="row" translate="no">{{ labelOf(row.id) }}</th>
                <td>
                  @if (row.outcome === 'failed') {
                    <span class="icon-name"
                      ><span class="material-icons inline bad" aria-hidden="true">error</span
                      ><span class="icon-name-text"
                        >{{ failure(row.code, row.status) }}&ngsp;<code translate="no">{{ failureCode(row.code, row.status) }}</code></span
                      ></span
                    >
                  } @else if (row.outcome === 'changed') {
                    <span class="ok"
                      ><span class="material-icons" aria-hidden="true">check_circle</span
                      ><ng-container i18n="@@vuln.triage.changed">Changed</ng-container></span
                    >
                  } @else {
                    <ng-container i18n="@@vuln.triage.unchanged">Unchanged, it had this status</ng-container>
                  }
                </td>
              </tr>
            }
          </tbody>
        </table>
      </div>
      <div class="dialog-actions">
        <button class="btn btn-confirm" type="button" (click)="finish()" i18n="@@vuln.triage.close">Close</button>
      </div>
    } @else {
      <form data-agent-form="updateVulnerabilityFinding setVulnerabilityFindingsStatus" (submit)="submit($event)" novalidate>
        <div class="dialog-body">
          @if (error(); as e) {
            <quader-error-notice [error]="e" />
          }
          @if (data.mode === 'single') {
            <p translate="no">{{ data.targets[0]?.label }}</p>
          } @else {
            <p>{{ selectedText() }}</p>
          }
          @if (data.mode === 'bulk') {
            <quader-select-field
              i18n-label="@@vuln.triage.status"
              label="New status"
              name="status"
              [options]="statusOptions()"
              [value]="status()"
              (valueChange)="status.set($any($event))"
            />
            <quader-agent-mark [on]="marks.has('status')" />
          }
          @if (status() === 'blocked') {
            <p class="banner-warning" role="note">
              <span class="material-icons inline warn" aria-hidden="true">block</span>
              <span>{{ blockWarning() }}</span>
            </p>
          }
          @if (status() === 'dismissed') {
            <quader-select-field
              i18n-label="@@vuln.triage.reason"
              label="Reason"
              name="dismissalReason"
              [options]="reasonOptions()"
              [value]="reason()"
              [error]="reasonError()"
              [refusal]="error()"
              pointer="/dismissalReason"
              (valueChange)="reason.set($any($event))"
            />
            <quader-agent-mark [on]="marks.has('dismissalReason')" />
            <quader-select-field
              i18n-label="@@vuln.triage.term"
              label="Dismissed for"
              name="dismissedFor"
              [options]="termOptions"
              [value]="term()"
              [refusal]="term() === 'date' ? null : error()"
              pointer="/dismissedUntil"
              [words]="untilWords"
              [help]="termHelp"
              (valueChange)="termChoice.set($any($event))"
            />
            @if (term() === 'date') {
              <quader-text-field
                width="bytes"
                i18n-label="@@vuln.triage.until"
                label="Dismissed until"
                name="dismissedUntil"
                type="date"
                [(value)]="day"
                [required]="true"
                [error]="untilCheck()"
                [refusal]="error()"
                pointer="/dismissedUntil"
                [words]="untilWords"
                i18n-hint="@@vuln.triage.until-hint"
                hint="Until the end of this day."
              />
            }
            <quader-agent-mark [on]="marks.has('dismissedUntil')" />
          }
          <quader-text-field
            width="full"
            i18n-label="@@vuln.triage.comment"
            label="Comment"
            name="comment"
            type="textarea"
            [(value)]="comment"
            [error]="commentError()"
            [refusal]="error()"
            pointer="/comment"
            [hint]="commentHint"
          />
          <quader-agent-mark [on]="marks.has('comment')" />
        </div>
        <div class="dialog-actions">
          <button class="btn btn-tertiary" type="button" quaderDialogClose i18n="@@vuln.triage.cancel">Cancel</button>
          <button class="btn btn-confirm" type="submit" [disabled]="busy()" [quaderBusy]="busy()">{{ submitLabel() }}</button>
        </div>
      </form>
    }
  `,
  styles: `
    .bulk-results {
      inline-size: 100%;
      border-collapse: collapse;
    }
    .bulk-results th,
    .bulk-results td {
      padding: var(--quader-space-2);
      text-align: start;
      border-block-end: 1px solid var(--quader-border);
    }
  `,
})
export class TriageDialog {
  protected readonly data = inject<TriageDialogData>(DIALOG_DATA);
  private readonly api = inject(VulnerabilitiesApi);
  private readonly ref = inject<DialogRef<TriageDialogResult, TriageDialog>>(DialogRef);
  /** One key for the dialog's whole life (R-UI-042): a repeated submit is the same request. */
  private readonly key = newIdempotencyKey();

  protected readonly status = signal<VulnerabilityStatus>(this.data.status);
  protected readonly reason = signal<VulnerabilityDismissalReason | ''>('');
  protected readonly comment = signal('');
  protected readonly busy = signal(false);
  protected readonly error = signal<ApiError | null>(null);
  protected readonly results = signal<VulnerabilitySetStatusResult | null>(null);
  protected readonly missingReason = signal(false);
  /** The term the triager chose; null while the reason's default applies (R-VULN-031). */
  protected readonly termChoice = signal<DismissalTerm | null>(null);
  protected readonly term = computed<DismissalTerm>(() => this.termChoice() ?? defaultTerm(this.reason()));
  /** The day a dismissal ends on, `YYYY-MM-DD`; tomorrow until the triager picks one. */
  protected readonly day = signal(dayText(new Date(Date.now() + DAY_MS)));
  private readonly sent = signal(false);
  /**
   * The assistant's fill (R-AGENT-011): the status first (a bulk dialog's choice, a single one's fixed by its button), then a
   * dismissal's reason and end, and the comment; the findings are the dialog's, and the person submits.
   */
  protected readonly marks = agentFill(
    this.data.mode === 'single' ? 'updateVulnerabilityFinding' : 'setVulnerabilityFindingsStatus',
    {
      status: oneOf(this.status, this.data.choices ?? [this.data.status]),
      dismissalReason: guarded(oneOf(this.reason, DISMISSAL_REASONS), () => this.notDismissing()),
      dismissedUntil: guarded(
        {
          read: () => (this.term() === 'date' ? this.day() : this.term() === 'permanent' ? null : this.term()),
          write: (v) => {
            if (v === null) {
              this.termChoice.set('permanent');
              return null;
            }
            const day = typeof v === 'string' ? /^(\d{4}-\d{2}-\d{2})(T.*)?$/.exec(v)?.[1] : undefined;
            if (!day) return 'null for a permanent dismissal, or the last day as YYYY-MM-DD';
            this.termChoice.set('date');
            this.day.set(day);
            return null;
          },
        },
        () => this.notDismissing(),
      ),
      comment: text(this.comment, { max: 4000 }),
    },
    {
      values: () => {
        const dismissing = this.status() === 'dismissed';
        const comment = this.comment().trim();
        return {
          ...(this.data.mode === 'bulk' ? { ids: this.data.targets.map((t) => t.id) } : {}),
          status: this.status(),
          ...(dismissing && this.reason() !== '' ? { dismissalReason: this.reason() } : {}),
          ...(dismissing ? { dismissedUntil: dismissalEnd(this.term(), this.day()) } : {}),
          ...(comment ? { comment } : {}),
        };
      },
      missing: (member) =>
        member === 'ids' ? 'The dialog changes the findings it was opened for.' : `The dialog has no field for ${member}.`,
    },
  );

  protected readonly termHelp = $localize`:@@vuln.triage.term-help:When the time is over, the finding returns to the status it had before the dismissal and counts again.`;
  protected readonly termOptions = [
    { value: 'permanent', label: $localize`:@@vuln.triage.term-permanent:Permanently` },
    { value: 'd30', label: $localize`:@@vuln.triage.term-d30:30\u00a0days` },
    { value: 'd90', label: $localize`:@@vuln.triage.term-d90:90\u00a0days` },
    { value: 'd365', label: $localize`:@@vuln.triage.term-d365:1\u00a0year` },
    { value: 'date', label: $localize`:@@vuln.triage.term-date:Until a date` },
  ];
  /** The end's problem: a day that is missing, past or too far, checked before sending, else the server's at `/dismissedUntil`. */
  /** The form's own check of the end, from the first submit on, live (Q-UI-2562). */
  protected readonly untilCheck = computed(() => {
    if (this.term() === 'date' && this.sent()) {
      const day = this.day();
      if (!/^\d{4}-\d{2}-\d{2}$/.test(day)) return $localize`:@@vuln.triage.until-required:Choose the day the dismissal ends.`;
      if (day < dayText(new Date())) return $localize`:@@vuln.triage.until-past:The end of a dismissal lies in the future.`;
      if (day > dayText(new Date(Date.now() + LAST_DAY * DAY_MS))) {
        return $localize`:@@vuln.triage.until-far:The end of a dismissal lies at most 365\u00a0days ahead.`;
      }
    }
    return null;
  });
  /** The answer's refusal of the end in the words of the form's own check of it (Q-UI-2563). */
  protected readonly untilWords: ProblemWords = (problem) => {
    if (problem.reason === 'future') return $localize`:@@vuln.triage.until-past:The end of a dismissal lies in the future.`;
    if (problem.reason === 'too_far') return $localize`:@@vuln.triage.until-far:The end of a dismissal lies at most 365\u00a0days ahead.`;
    return fieldMessage(problem);
  };

  protected readonly commentHint = $localize`:@@vuln.triage.comment-hint:Optional, at most 4,000\u00a0characters. The comment is kept in the history of the finding.`;

  protected readonly statusOptions = computed(() =>
    (this.data.choices ?? [this.data.status]).map((s) => ({ value: s, label: statusLabel(s) })),
  );
  protected readonly reasonOptions = computed(() => [
    { value: '', label: $localize`:@@vuln.triage.reason-choose:Choose a reason` },
    ...DISMISSAL_REASONS.map((r) => ({ value: r, label: dismissalLabel(r) })),
  ]);
  /** The checks before the request; the server's refusal of the reason or the comment stands at its field until the value changes. */
  protected readonly reasonError = computed(() =>
    this.missingReason() && this.reason() === '' ? $localize`:@@vuln.triage.reason-required:A dismissal needs a reason.` : null,
  );
  protected readonly commentError = computed(() =>
    this.comment().length > 4000 ? $localize`:@@vuln.triage.comment-long:The comment is longer than 4,000\u00a0characters.` : null,
  );

  /** A dismissal's reason and end are fields of a dismissal only, as the fill's refusal reads it. */
  private notDismissing(): string | null {
    return this.status() === 'dismissed' ? null : 'no value unless the status is dismissed';
  }

  protected title(): string {
    if (this.data.mode === 'bulk') return $localize`:@@vuln.triage.title-bulk:Change the status of the selected findings`;
    switch (this.status()) {
      case 'blocked':
        return $localize`:@@vuln.triage.title-block:Block downloads`;
      case 'dismissed':
        return $localize`:@@vuln.triage.title-dismiss:Dismiss the finding`;
      case 'confirmed':
        return $localize`:@@vuln.triage.title-confirm:Confirm the finding`;
      default:
        return $localize`:@@vuln.triage.title-reopen:Mark the finding as needing triage`;
    }
  }

  protected submitLabel(): string {
    if (this.status() === 'blocked') return $localize`:@@vuln.triage.submit-block:Block downloads`;
    if (this.status() === 'dismissed') return $localize`:@@vuln.triage.submit-dismiss:Dismiss`;
    return $localize`:@@vuln.triage.submit:Save`;
  }

  protected selectedText(): string {
    const n = this.data.targets.length;
    return n === 1
      ? $localize`:@@vuln.triage.selected-one:One finding is selected.`
      : $localize`:@@vuln.triage.selected-many:${n}:count:\u00a0findings are selected.`;
  }

  /** The warning before a block is set (R-VULN-022): who is refused. */
  protected blockWarning(): string {
    const repositories = [...new Set(this.data.targets.map((t) => t.repository))].join(', ');
    return this.data.mode === 'single'
      ? $localize`:@@vuln.triage.block-warning:Every client of ${repositories}:repositories:, and of the virtual repositories that contain it, will be refused this version. Lift the block to allow the downloads again.`
      : $localize`:@@vuln.triage.block-warning-bulk:Every client of ${repositories}:repositories:, and of the virtual repositories that contain them, will be refused the versions of the findings that become blocked. A finding that is not confirmed cannot be blocked and is reported below.`;
  }

  protected labelOf(id: string): string {
    return this.data.targets.find((t) => t.id === id)?.label ?? id;
  }

  /** A finding's failure in a cell (R-UI-216): the sentence of its code, else of its status; never the bare status. */
  protected failure(code: string | null, status: number): string {
    return describeProblem(new ApiError(status, code ? { code } : null, null)).text;
  }

  /** The status and the code beside the sentence, as code: what an administrator searches for. */
  protected failureCode(code: string | null, status: number): string {
    return code ? `${status} ${code}` : String(status);
  }

  protected summary(): string {
    const r = this.results()?.results ?? [];
    const changed = r.filter((x) => x.outcome === 'changed').length;
    const failed = r.filter((x) => x.outcome === 'failed').length;
    return $localize`:@@vuln.triage.summary:${changed}:changed: changed, ${failed}:failed: failed, ${r.length - changed - failed}:unchanged: unchanged.`;
  }

  protected async submit(event: Event): Promise<void> {
    event.preventDefault();
    if (this.busy() || this.commentError()) return;
    const dismissing = this.status() === 'dismissed';
    if (dismissing && this.reason() === '') {
      this.missingReason.set(true);
      return;
    }
    this.sent.set(true);
    this.error.set(null);
    if (dismissing && this.untilCheck()) return;
    this.busy.set(true);
    const comment = this.comment().trim();
    const reason = dismissing && this.reason() !== '' ? (this.reason() as VulnerabilityDismissalReason) : undefined;
    const until = dismissing ? dismissalEnd(this.term(), this.day()) : null;
    try {
      if (this.data.mode === 'single') {
        const patch: VulnerabilityFindingPatch = {
          status: this.status(),
          ...(reason ? { dismissalReason: reason } : {}),
          ...(dismissing ? { dismissedUntil: until } : {}),
          ...(comment ? { comment } : {}),
        };
        const detail = await this.api.triage(this.data.targets[0]!.id, patch, this.data.etag ?? '');
        this.ref.close({ detail });
      } else {
        const bulk = await this.api.setStatus(
          {
            ids: this.data.targets.map((t) => t.id),
            status: this.status(),
            ...(reason ? { dismissalReason: reason } : {}),
            ...(until ? { dismissedUntil: until } : {}),
            ...(comment ? { comment } : {}),
          },
          this.key,
        );
        this.results.set(bulk);
      }
    } catch (e) {
      this.error.set(asApiError(e));
    } finally {
      this.busy.set(false);
    }
  }

  protected finish(): void {
    this.ref.close({ bulk: this.results() ?? undefined });
  }
}
