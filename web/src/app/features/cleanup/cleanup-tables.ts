import { DecimalPipe } from '@angular/common';
import { Component, computed, inject, input, output } from '@angular/core';
import { RouterLink } from '@angular/router';
import { CleanupException, CleanupMark, CleanupRule, CleanupRun, CleanupRunItem, cleanupReportUrl } from '../../api/cleanup-api';
import { SessionStore } from '../../core/session-store';
import { TimePipe } from '../../shared/time-pipe';
import { Busy } from '../../shared/ui/busy';
import { DataTable, TableColumn } from '../../shared/ui/data-table';
import { HashDetails, HashFact, checksumsOf } from '../../shared/ui/hash-details';
import { NoValue } from '../../shared/ui/no-value';
import {
  CleanupUnit,
  isTag,
  itemHashes,
  itemVersion,
  keptReasonText,
  runKindText,
  runOpen,
  runOutcome,
  runStatusBadge,
  ruleSentence,
  stoppedByPause,
  unitOf,
  whenText,
  nextRunWords,
  packageColumn,
  versionColumn,
} from './cleanup-model';
import { storedPathWords } from '../../shared/folder-names';

/**
 * The rules of a scope (storage.md R-STOR-037): each by its key, a link to its page, with what it does in one sentence, when it runs,
 * its last run and how many versions it holds scheduled for deletion. An instance-wide rule listed at a repository says so; a disabled
 * rule carries its badge.
 */
@Component({
  selector: 'quader-cleanup-rules',
  imports: [DataTable, RouterLink, TimePipe, NoValue, DecimalPipe],
  template: `
    <quader-data-table group="cleanup-rules" [caption]="caption" [columns]="columns" [empty]="rules().length === 0" [emptyText]="emptyText()">
      @for (r of rules(); track r.id) {
        <tr>
          <th scope="row">
            @if (link()(r); as to) {
              <a [routerLink]="to" translate="no">{{ r.key }}</a>
            } @else {
              <span translate="no">{{ r.key }}</span>
            }
            @if (!r.enabled) {
              &ngsp;<span class="badge" i18n="@@cleanup.disabled">Disabled</span>
            }
            @if (r.readOnly) {
              &ngsp;<span class="badge" i18n="@@cleanup.instance-wide">Instance-wide</span>
            }
            @if (r.description) {
              <!-- The author's words, as written (not the page's language). -->
              <span class="secondary block" translate="no">{{ r.description }}</span>
            }
          </th>
          <td class="wrap">{{ sentence(r) }}</td>
          <td class="wrap">
            {{ when(r) }}
            @if (r.nextRunAt && r.enabled && r.lifetime === 'permanent') {
              <span class="secondary block"
                >{{ next }}&ngsp;<time [attr.datetime]="r.nextRunAt">{{ r.nextRunAt | time: 'stamp' : undefined : next }}</time></span
              >
            }
          </td>
          <td>
            @if (r.lastRun; as run) {
              <span [class]="badge(run).cls">{{ badge(run).text }}</span>
              <span class="secondary block">{{ outcome(run, r) }}</span>
            } @else if (r.readOnly) {
              <!-- An instance-wide rule's runs are the installation's (R-STOR-037): a dash would say it never ran. -->
              <span class="secondary" i18n="@@cleanup.last-run.administrators">Administrators only</span>
            } @else {
              <quader-no-value />
            }
          </td>
          <td class="num">{{ r.marks | number }}</td>
        </tr>
      }
    </quader-data-table>
  `,
  styles: `
    .block {
      display: block;
    }
  `,
})
export class CleanupRules {
  readonly rules = input.required<readonly CleanupRule[]>();
  /** The format of a repository's rules; an instance-wide rule's unit comes from its formats. */
  readonly format = input<string | null>(null);
  /** The page of a rule. */
  readonly link = input.required<(r: CleanupRule) => unknown[] | null>();
  readonly emptyText = input($localize`:@@cleanup.rules.empty:No cleanup rule yet.`);

  protected readonly caption = $localize`:@@cleanup.rules.caption:Cleanup rules`;
  protected readonly next = nextRunWords();
  protected readonly columns: readonly TableColumn[] = [
    { id: 'rule', label: $localize`:@@cleanup.col.rule:Rule` },
    { id: 'what', label: $localize`:@@cleanup.col.what:What it does`, wrap: true },
    { id: 'when', label: $localize`:@@cleanup.col.when:When`, wrap: true },
    { id: 'last', label: $localize`:@@cleanup.col.last-run:Last run`, wrap: true },
    {
      id: 'marks',
      label: $localize`:@@cleanup.col.scheduled:Scheduled`,
      numeric: true,
      wrap: true,
      help: $localize`:@@cleanup.col.scheduled-help:The versions the rule holds scheduled for deletion.`,
    },
  ];

  private unit(r: CleanupRule): CleanupUnit {
    const f = this.format();
    return unitOf(f ? [f] : (r.spec.formats ?? []), r.spec.conditions);
  }

  protected sentence(r: CleanupRule): string {
    return ruleSentence(r, this.unit(r));
  }
  protected when(r: CleanupRule): string {
    return whenText(r);
  }
  protected badge(run: CleanupRun): { text: string; cls: string } {
    return runStatusBadge(run.status, run.error?.code);
  }
  protected outcome(run: CleanupRun, r: CleanupRule): string {
    return runOutcome(run, this.unit(r));
  }
}

/**
 * The runs of a rule, or of every rule (storage.md R-STOR-042): when each started, what it was, its status, its counts and bytes, and
 * at its end its report as CSV, or **Details** where the page shows a run's details with its report; an open run offers **Stop** instead.
 */
@Component({
  selector: 'quader-cleanup-runs',
  imports: [DataTable, TimePipe, Busy, RouterLink],
  template: `
    <quader-data-table group="cleanup-runs" [caption]="caption" [columns]="columns()" [empty]="runs().length === 0" [emptyText]="emptyText">
      @for (r of runs(); track r.id) {
        <tr>
          <th scope="row">
            <time [attr.datetime]="r.startedAt ?? r.queuedAt">{{ r.startedAt ?? r.queuedAt | time: 'stamp' }}</time>
          </th>
          @if (showRule()) {
            <td translate="no" class="wrap">
              @if (ruleLink(); as link) {
                <a [routerLink]="link(r)">{{ r.ruleKey }}</a>
              } @else {
                {{ r.ruleKey }}
              }
              @if (showRepository() && r.repository) {
                <span class="secondary block">{{ r.repository }}</span>
              }
            </td>
          }
          <td>{{ kind(r) }}</td>
          <td><span [class]="badge(r).cls">{{ badge(r).text }}</span></td>
          <td class="wrap">
            {{ outcome(r) }}
            @if (pausedHere(r)) {
              <!-- The pause that stopped the run, where it is seen and ended (Q-BAK-130). -->
              <a class="block" routerLink="/admin/settings/storage" fragment="deletions" i18n="@@cleanup.run.deletion-pause">See the deletion pause</a>
            }
          </td>
          <td class="actions">
            @if (open(r)) {
              @if (canStop()) {
                <button class="btn btn-default" type="button" [disabled]="stopping() === r.id" [quaderBusy]="stopping() === r.id" (click)="stop.emit(r)">
                  <ng-container i18n="@@cleanup.run.stop">Stop</ng-container>
                </button>
              }
            } @else if (canShow()) {
              <!-- One word per row (R-UI-163): the details hold the report too. -->
              <button class="btn btn-default" type="button" [attr.aria-pressed]="shown() === r.id" (click)="show.emit(r)">
                <ng-container i18n="@@cleanup.run.details">Details</ng-container>
              </button>
            } @else {
              <a class="btn btn-default" [href]="report(r)" download i18n="@@cleanup.run.report">Report (CSV)</a>
            }
          </td>
        </tr>
      }
    </quader-data-table>
  `,
  styles: `
    .block {
      display: block;
    }
  `,
})
export class CleanupRuns {
  private readonly session = inject(SessionStore);
  readonly runs = input.required<readonly CleanupRun[]>();
  readonly unit = input<CleanupUnit>('version');
  /** A list of several rules' runs names the rule and its repository in a column. */
  readonly showRule = input(false);
  /** The rule's column names its repository too: a list of every scope's runs. */
  readonly showRepository = input(true);
  /** The page of a run's rule, where the list links to it. */
  readonly ruleLink = input<((r: CleanupRun) => unknown[] | null) | null>(null);
  readonly canStop = input(false);
  /** The run whose stop is being sent. */
  readonly stopping = input<string | null>(null);
  readonly stop = output<CleanupRun>();
  /** A finished run offers **Details**, which the page shows above (the rule's page). */
  readonly canShow = input(false);
  /** The run whose details the page shows. */
  readonly shown = input<string | null>(null);
  readonly show = output<CleanupRun>();

  protected readonly caption = $localize`:@@cleanup.runs.caption:Runs, newest first`;
  protected readonly emptyText = $localize`:@@cleanup.runs.empty:No run yet.`;
  protected readonly columns = computed<readonly TableColumn[]>(() => [
    { id: 'started', label: $localize`:@@cleanup.col.started:Started` },
    ...(this.showRule() ? [{ id: 'rule', label: $localize`:@@cleanup.col.rule:Rule` }] : []),
    { id: 'kind', label: $localize`:@@cleanup.col.kind:Kind` },
    { id: 'status', label: $localize`:@@cleanup.col.status:Status` },
    { id: 'outcome', label: $localize`:@@cleanup.col.outcome:Outcome`, wrap: true },
    { id: 'actions', label: $localize`:@@cleanup.col.actions:Actions`, hideLabel: true },
  ]);

  protected kind(r: CleanupRun): string {
    return runKindText(r);
  }
  /** A run the deletion pause stopped, for a reader who may open Settings › Storage. */
  protected pausedHere(r: CleanupRun): boolean {
    return stoppedByPause(r) && this.session.has('settings:read');
  }
  protected badge(r: CleanupRun): { text: string; cls: string } {
    return runStatusBadge(r.status, r.error?.code);
  }
  protected outcome(r: CleanupRun): string {
    return runOutcome(r, this.unit());
  }
  protected open(r: CleanupRun): boolean {
    return runOpen(r);
  }
  protected report(r: CleanupRun): string {
    return cleanupReportUrl(r.id);
  }
}

/** The units of a list as a person knows them, a commit's hash as a fact for the button beside its name (R-UI-283). */
function named<T extends { readonly version: string; readonly revisedAt: string | null }>(units: readonly T[], unit: CleanupUnit): readonly (T & { readonly name: string; readonly hashes: readonly HashFact[] })[] {
  return units.map((u) => ({ ...u, name: itemVersion({ version: u.version, createdAt: null, revisedAt: u.revisedAt }, unit), hashes: itemHashes(u.version, unit) }));
}

/**
 * The versions a rule holds scheduled for deletion (storage.md R-STOR-041), the oldest mark first: the package, the version, when it was
 * scheduled and when it is deleted (a time, or the button), with **Keep** at the row's end for whoever may change the rule.
 */
@Component({
  selector: 'quader-cleanup-marks',
  imports: [DataTable, HashDetails, TimePipe, Busy],
  template: `
    <quader-data-table group="cleanup-units" [caption]="caption()" [columns]="columns()" [empty]="marks().length === 0" [emptyText]="emptyText()">
      @for (m of rows(); track m.id) {
        <tr>
          <th scope="row" translate="no" class="wrap">{{ m.package || m.version }}</th>
          @if (unit() !== 'file') {
            <td>
              <span translate="no">{{ m.name }}</span>
              @if (m.hashes.length > 0) {
                &ngsp;<quader-hash-details [hashes]="m.hashes" [label]="checksumsOf(m.package)" />
              }
            </td>
          }
          @if (ruleOf(); as of) {
            <td translate="no">{{ of(m) }}</td>
          }
          <td><time [attr.datetime]="m.markedAt">{{ m.markedAt | time: 'stamp' }}</time></td>
          <td>
            @if (m.executeAt; as at) {
              <time [attr.datetime]="at">{{ at | time: 'stamp' }}</time>
            } @else {
              <span class="muted" i18n="@@cleanup.marks.on-button">On the button</span>
            }
          </td>
          @if (canKeep()) {
            <td class="actions">
              <button class="btn btn-default" type="button" [disabled]="keeping() === m.id" [quaderBusy]="keeping() === m.id" (click)="keep.emit(m)">
                <ng-container i18n="@@cleanup.keep">Keep</ng-container>
              </button>
            </td>
          }
        </tr>
      }
    </quader-data-table>
  `,
})
export class CleanupMarks {
  readonly marks = input.required<readonly CleanupMark[]>();
  readonly unit = input<CleanupUnit>('version');
  readonly canKeep = input(false);
  readonly keeping = input<string | null>(null);
  readonly keep = output<CleanupMark>();
  /** A list of several rules' marks names each mark's rule in a column. */
  readonly ruleOf = input<((m: CleanupMark) => string) | null>(null);

  protected readonly checksumsOf = checksumsOf;
  protected readonly rows = computed(() => named(this.marks(), this.unit()));

  protected readonly caption = computed(() =>
    this.unit() === 'file'
      ? $localize`:@@cleanup.marks.caption-files:Files scheduled for deletion`
      : isTag(this.unit())
        ? $localize`:@@cleanup.marks.caption-tags:Tags scheduled for deletion`
        : this.unit() === 'revision'
          ? $localize`:@@cleanup.marks.caption-revisions:Revisions scheduled for deletion`
        : $localize`:@@cleanup.marks.caption:Versions scheduled for deletion`,
  );
  protected readonly emptyText = computed(() =>
    this.unit() === 'file'
      ? $localize`:@@cleanup.marks.empty-files:No file is scheduled for deletion.`
      : isTag(this.unit())
        ? $localize`:@@cleanup.marks.empty-tags:No tag is scheduled for deletion.`
        : this.unit() === 'revision'
          ? $localize`:@@cleanup.marks.empty-revisions:No revision is scheduled for deletion.`
        : $localize`:@@cleanup.marks.empty:No version is scheduled for deletion.`,
  );
  /** When a unit is deleted, in its words (Q-STOR-804). */
  private readonly executesHelp = computed(() =>
    this.unit() === 'file'
      ? $localize`:@@cleanup.col.executes-help-files:When the file is deleted: at a time the rule sets, or when someone deletes the rule's scheduled files. A file downloaded since stays.`
      : isTag(this.unit())
        ? $localize`:@@cleanup.col.executes-help-tags:When the tag is deleted: at a time the rule sets, or when someone deletes the rule's scheduled tags. A tag downloaded since stays.`
        : this.unit() === 'revision'
          ? $localize`:@@cleanup.col.executes-help-revisions:When the revision is deleted: at a time the rule sets, or when someone deletes the rule's scheduled revisions. A revision downloaded since stays.`
        : $localize`:@@cleanup.col.executes-help:When the version is deleted: at a time the rule sets, or when someone deletes the rule's scheduled versions. A version downloaded since stays.`,
  );
  protected readonly columns = computed<readonly TableColumn[]>(() => [
    { id: 'package', label: packageColumn(this.unit()), wrap: true },
    ...(this.unit() === 'file' ? [] : [{ id: 'version', label: versionColumn(this.unit()) }]),
    ...(this.ruleOf() ? [{ id: 'rule', label: $localize`:@@cleanup.col.rule:Rule` }] : []),
    { id: 'marked', label: $localize`:@@cleanup.col.marked:Scheduled on` },
    {
      id: 'executes',
      label: $localize`:@@cleanup.col.executes:Deletion on`,
      help: this.executesHelp(),
    },
    ...(this.canKeep() ? [{ id: 'actions', label: $localize`:@@cleanup.col.actions:Actions`, hideLabel: true }] : []),
  ]);
}

/** The versions kept against a rule (storage.md R-STOR-041), newest first, each with **Remove** for whoever may change the rule. */
@Component({
  selector: 'quader-cleanup-exceptions',
  imports: [DataTable, HashDetails, TimePipe, Busy],
  template: `
    <quader-data-table group="cleanup-units" [caption]="caption" [columns]="columns()" [empty]="exceptions().length === 0" [emptyText]="emptyText">
      @for (e of rows(); track e.id) {
        <tr>
          <th scope="row" translate="no" class="wrap">{{ e.package || e.version }}</th>
          <td>
            @if (e.package) {
              <span translate="no">{{ e.name }}</span>
              @if (e.hashes.length > 0) {
                &ngsp;<quader-hash-details [hashes]="e.hashes" [label]="checksumsOf(e.package)" />
              }
            }
          </td>
          <td><time [attr.datetime]="e.createdAt">{{ e.createdAt | time: 'stamp' }}</time></td>
          @if (canRemove()) {
            <td class="actions">
              <button class="btn btn-default" type="button" [disabled]="removing() === e.id" [quaderBusy]="removing() === e.id" (click)="remove.emit(e)">
                <ng-container i18n="@@cleanup.exception.remove">Remove</ng-container>
              </button>
            </td>
          }
        </tr>
      }
    </quader-data-table>
  `,
})
export class CleanupExceptions {
  readonly exceptions = input.required<readonly CleanupException[]>();
  readonly unit = input<CleanupUnit>('version');
  readonly canRemove = input(false);
  readonly removing = input<string | null>(null);
  readonly remove = output<CleanupException>();

  protected readonly checksumsOf = checksumsOf;
  protected readonly rows = computed(() => named(this.exceptions(), this.unit()));

  protected readonly caption = $localize`:@@cleanup.exceptions.caption:Kept versions`;
  protected readonly emptyText = $localize`:@@cleanup.exceptions.empty:No version is kept against this rule.`;
  protected readonly columns = computed<readonly TableColumn[]>(() => [
    { id: 'package', label: $localize`:@@cleanup.col.package:Package`, wrap: true },
    { id: 'version', label: $localize`:@@cleanup.col.version:Version` },
    { id: 'kept', label: $localize`:@@cleanup.col.kept:Kept on` },
    ...(this.canRemove() ? [{ id: 'actions', label: $localize`:@@cleanup.col.actions:Actions`, hideLabel: true }] : []),
  ]);
}

/**
 * The units a run matched and kept, one row per unit, named by its version (R-UI-283), with every reason that kept it in a sentence
 * (storage.md R-STOR-042, Q-STOR-790): its package's latest, a person's exception, withheld since a restore, an npm tag, the newest of a
 * Debian suite, a Hugging Face ref. A unit whose scheduled deletion the run removed says so.
 */
@Component({
  selector: 'quader-cleanup-kept',
  imports: [DataTable],
  template: `
    <quader-data-table group="cleanup-units" [caption]="caption" [columns]="columns()">
      @for (i of items(); track i.seq) {
        <tr>
          @if (showRepository()) {
            <td translate="no">{{ i.repository }}</td>
          }
          <th scope="row" translate="no" class="wrap"><span class="name-cell">{{ i.package || pathWords(i.path) }}</span></th>
          @if (unit() !== 'file') {
            <td translate="no">{{ version(i) }}</td>
          }
          <td class="wrap">
            <ul class="reasons">
              @for (r of reasons(i); track $index) {
                <li>{{ r }}</li>
              }
            </ul>
            @if (i.message) {
              <span class="secondary block" i18n="@@cleanup.kept.unmarked">Its scheduled deletion was removed.</span>
            }
          </td>
        </tr>
      }
    </quader-data-table>
  `,
  styles: `
    .reasons {
      margin: 0;
      padding: 0;
      list-style: none;
    }
    .block {
      display: block;
    }
    /* A long package name breaks anywhere once the list stands as blocks, as the page's sample does (cleanup.scss). */
    .quader-data-table.stacked .name-cell {
      white-space: normal;
      overflow-wrap: anywhere;
    }
  `,
})
export class CleanupKept {
  protected readonly pathWords = storedPathWords;
  readonly items = input.required<readonly CleanupRunItem[]>();
  readonly unit = input<CleanupUnit>('version');
  /** An instance-wide rule's run names each unit's repository. */
  readonly showRepository = input(false);

  protected readonly caption = $localize`:@@cleanup.kept.caption:What the rule matched but kept, and why`;
  protected readonly columns = computed<readonly TableColumn[]>(() => [
    ...(this.showRepository() ? [{ id: 'repository', label: $localize`:@@cleanup.col.repository:Repository` }] : []),
    { id: 'package', label: packageColumn(this.unit()), wrap: true },
    ...(this.unit() === 'file' ? [] : [{ id: 'version', label: versionColumn(this.unit()) }]),
    { id: 'why', label: $localize`:@@cleanup.col.why:Why it was kept`, wrap: true },
  ]);

  protected version(i: CleanupRunItem): string {
    return itemVersion(i, this.unit());
  }
  protected reasons(i: CleanupRunItem): string[] {
    return i.reasons.map((r) => keptReasonText(r, this.unit()));
  }
}
