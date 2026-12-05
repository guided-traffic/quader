import { Component, computed, inject, input, resource, signal } from '@angular/core';
import { RouterLink } from '@angular/router';
import { CleanupApi, CleanupMark, CleanupRule, CleanupRun, CleanupScope } from '../../api/cleanup-api';
import { ApiError, isApiError } from '../../api/problem';
import { LIVE_FAST_MS, LIVE_SLOW_MS, live, refreshResource } from '../../core/live-refresh';
import { Notifier } from '../../core/notifier';
import { SessionStore } from '../../core/session-store';
import { ErrorNotice } from '../../shared/error-notice';
import { failureSentence } from '../../shared/failure-report';
import { failureOf, valueOf } from '../../shared/paged-resource';
import { EmptyState } from '../../shared/ui/empty-state';
import { Help } from '../../shared/ui/help';
import { Loading } from '../../shared/ui/loading';
import { runOpen, unitOf } from './cleanup-model';
import { CleanupMarks, CleanupRules, CleanupRuns } from './cleanup-tables';

/** At most so many runs and scheduled versions the tab lists; the rule's page lists all of its own. */
const TAB_ROWS = 20;

/** What the tab reads: the rules, and of the repository's own rules their runs and scheduled versions. */
export interface CleanupTabData {
  readonly rules: readonly CleanupRule[];
  readonly runs: readonly CleanupRun[];
  readonly marks: readonly CleanupMark[];
  /** The rule of each scheduled version, by the mark's ID. */
  readonly ruleOfMark: ReadonlyMap<string, string>;
  readonly moreMarks: boolean;
}

/** Reads the tab: the rules, then the runs and the marks of the repository's own rules, newest runs first. */
export async function readCleanupTab(api: CleanupApi, scope: CleanupScope): Promise<CleanupTabData> {
  const rules = await api.rules(scope);
  const own = rules.filter((r) => !r.readOnly);
  const [runs, marks] = await Promise.all([
    Promise.all(own.map((r) => api.runs(scope, r.key))),
    Promise.all(own.map((r) => (r.marks > 0 ? api.marks(scope, r.key) : Promise.resolve({ items: [], more: false })))),
  ]);
  const ruleOfMark = new Map<string, string>();
  marks.forEach((m, i) => m.items.forEach((x) => ruleOfMark.set(x.id, own[i]!.key)));
  const allMarks = marks.flatMap((m) => m.items).sort((a, b) => (a.executeAt ?? '9').localeCompare(b.executeAt ?? '9') || a.markedAt.localeCompare(b.markedAt));
  return {
    rules,
    runs: runs
      .flat()
      .sort((a, b) => (b.startedAt ?? b.queuedAt).localeCompare(a.startedAt ?? a.queuedAt))
      .slice(0, TAB_ROWS),
    marks: allMarks.slice(0, TAB_ROWS),
    ruleOfMark,
    moreMarks: allMarks.length > TAB_ROWS || marks.some((m) => m.more),
  };
}

/**
 * The tab **Cleanup** of a local or remote repository (storage.md R-STOR-037 to R-STOR-042, the owner's #82): the repository's cleanup
 * rules and the instance-wide rules that reach it, **New cleanup rule**, the versions its rules scheduled for deletion with **Keep**, and
 * the newest runs with their reports. Shown to holders of `manage`; a rule is written by holders of `manage` and `delete`. A remote
 * repository says once what a rule on its cache means (the warning `remote_cache`). Live (R-UI-213): fast while a run is open.
 */
@Component({
  selector: 'quader-repository-cleanup',
  imports: [RouterLink, ErrorNotice, Loading, EmptyState, CleanupRules, CleanupRuns, CleanupMarks, Help],
  template: `
    @if (remote()) {
      <p class="banner-warning" role="note" data-testid="cleanup-remote">
        <span class="material-icons inline warn" aria-hidden="true">warning</span>
        <span i18n="@@cleanup.remote-warning"
          >A cleanup rule removes content from this remote repository's cache. A client's next request fetches a removed version again from
          the upstream, but a version the upstream no longer has is gone for good.</span
        >
      </p>
    }
    @if (failure(); as f) {
      <quader-error-notice [error]="f" (retry)="failure.retry()" />
    } @else if (data(); as d) {
      <section class="cleanup-section" aria-labelledby="cleanup-rules-heading">
        <div class="section-head">
          <h2 id="cleanup-rules-heading"
            ><span class="help-anchor" i18n="@@cleanup.rules.heading">Rules</span><quader-help [text]="rulesHelp" [about]="rulesName"
          /></h2>
          @if (canWrite()) {
            <a class="btn btn-confirm" [routerLink]="newLink()" i18n="@@cleanup.new">New cleanup rule</a>
          }
        </div>
        @if (d.rules.length === 0) {
          <quader-empty-state [text]="emptyText" />
        } @else {
          <quader-cleanup-rules [rules]="d.rules" [format]="format()" [link]="ruleLink" />
        }
      </section>
      @if (d.marks.length > 0) {
        <section class="cleanup-section" aria-labelledby="cleanup-marks-heading">
          <h2 id="cleanup-marks-heading" i18n="@@cleanup.marks.heading">Scheduled for deletion</h2>
          @if (keepFailure(); as f) {
            <quader-error-notice [error]="f" />
          }
          <quader-cleanup-marks
            [marks]="d.marks"
            [unit]="unit()"
            [canKeep]="canWrite()"
            [keeping]="keeping()"
            [ruleOf]="ruleOf"
            (keep)="keep($event)"
          />
          @if (d.moreMarks) {
            <p class="hint" i18n="@@cleanup.marks.more">The rule's page lists every version it scheduled for deletion.</p>
          }
        </section>
      }
      @if (d.runs.length > 0) {
        <section class="cleanup-section" aria-labelledby="cleanup-runs-heading">
          <h2 id="cleanup-runs-heading" i18n="@@cleanup.runs.heading">Runs</h2>
          <quader-cleanup-runs [runs]="d.runs" [unit]="unit()" [showRule]="true" [showRepository]="false" [ruleLink]="runRuleLink" />
        </section>
      }
    } @else {
      <quader-loading size="page" i18n="@@cleanup.loading">Loading the cleanup rules.</quader-loading>
    }
  `,
  styles: `
    .section-head {
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      justify-content: space-between;
      gap: var(--quader-space-2);
    }
    .section-head h2 {
      margin: 0;
    }
    .cleanup-section + .cleanup-section {
      margin-block-start: var(--quader-space-6);
    }
    .cleanup-section > h2 {
      margin-block-end: var(--quader-space-2);
    }
    .section-head {
      margin-block-end: var(--quader-space-3);
    }
  `,
})
export class RepositoryCleanup {
  private readonly api = inject(CleanupApi);
  private readonly session = inject(SessionStore);
  private readonly notifier = inject(Notifier);

  readonly project = input.required<string>();
  readonly key = input.required<string>();
  readonly format = input.required<string>();
  readonly remote = input(false);

  protected readonly ref = computed(() => `${this.project()}/${this.key()}`);
  private readonly scope = computed<CleanupScope>(() => ({ kind: 'repository', repository: this.ref() }));
  protected readonly unit = computed(() => unitOf([this.format()]));
  protected readonly rulesName = $localize`:@@cleanup.rules.heading:Rules`;
  protected readonly rulesHelp = $localize`:@@cleanup.rules.help:A rule deletes versions by conditions, or schedules them for deletion first. The newest version of every package is always kept.`;
  protected readonly emptyText = $localize`:@@cleanup.rules.empty-repo:No cleanup rule yet. A rule deletes old versions, or schedules their deletion, by conditions such as not downloaded for 180\u00a0days.`;

  protected readonly read = resource({
    params: () => this.scope(),
    loader: ({ params }) => readCleanupTab(this.api, params),
  });
  protected readonly data = computed(() => valueOf(this.read));
  protected readonly failure = failureOf(this.read);

  /** Holders of `manage` and `delete` write rules, run them and keep their versions (R-STOR-037). */
  private readonly rights = resource({
    params: () => this.ref(),
    loader: async ({ params }) => {
      if (this.session.state() !== 'authenticated') return false;
      const [manage, del] = await this.session.check([
        { repository: params, action: 'manage' },
        { repository: params, action: 'delete' },
      ]);
      return !!manage && !!del;
    },
  });
  protected readonly canWrite = computed(() => valueOf(this.rights) ?? false);

  protected readonly keeping = signal<string | null>(null);
  protected readonly keepFailure = signal<ApiError | null>(null);

  protected readonly newLink = computed(() => ['/projects', this.project(), 'repositories', this.key(), 'cleanup', 'new']);
  /** A rule's page: the repository's own below it, an instance-wide one in the admin area for its administrator, else none. */
  protected readonly ruleLink = (r: CleanupRule): unknown[] | null => {
    if (!r.readOnly) return ['/projects', this.project(), 'repositories', this.key(), 'cleanup', r.key];
    return this.session.hasRole('admin') ? ['/admin', 'cleanup', r.key] : null;
  };
  protected readonly runRuleLink = (r: CleanupRun): unknown[] | null =>
    r.scope === 'repository' ? ['/projects', this.project(), 'repositories', this.key(), 'cleanup', r.ruleKey] : null;
  protected readonly ruleOf = (m: CleanupMark): string => this.data()?.ruleOfMark.get(m.id) ?? '';

  private readonly live = live({
    reload: () => refreshResource(this.read, () => readCleanupTab(this.api, this.scope())),
    every: () => ((this.data()?.runs ?? []).some(runOpen) ? LIVE_FAST_MS : LIVE_SLOW_MS),
  });

  protected async keep(m: CleanupMark): Promise<void> {
    this.keeping.set(m.id);
    try {
      await this.api.keep(m.id);
      this.keepFailure.set(null);
      this.notifier.status($localize`:@@cleanup.kept:The version is kept: the rule no longer schedules it for deletion.`);
      await this.live.now();
    } catch (e) {
      if (!isApiError(e)) throw e;
      this.keepFailure.set(e);
      this.notifier.alert(failureSentence(e));
    } finally {
      this.keeping.set(null);
    }
  }
}
