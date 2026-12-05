import { Component, computed, inject, resource, signal } from '@angular/core';
import { RouterLink } from '@angular/router';
import { CleanupApi, CleanupRule, CleanupRun } from '../../api/cleanup-api';
import { ApiError, isApiError } from '../../api/problem';
import { LIVE_FAST_MS, LIVE_SLOW_MS, live, refreshResource } from '../../core/live-refresh';
import { Notifier } from '../../core/notifier';
import { SessionStore } from '../../core/session-store';
import { Confirm } from '../../shared/confirm-dialog';
import { ErrorNotice } from '../../shared/error-notice';
import { failureOf, valueOf } from '../../shared/paged-resource';
import { Busy } from '../../shared/ui/busy';
import { EmptyState } from '../../shared/ui/empty-state';
import { Help } from '../../shared/ui/help';
import { Loading } from '../../shared/ui/loading';
import { PageHeader } from '../../shared/ui/page-header';
import { runOpen } from './cleanup-model';
import { CleanupRules, CleanupRuns } from './cleanup-tables';

interface AdminData {
  readonly rules: readonly CleanupRule[];
  readonly runs: readonly CleanupRun[];
}

/** At most so many runs of every scope the page lists, newest first. */
const ADMIN_RUNS = 50;

async function readAdmin(api: CleanupApi): Promise<AdminData> {
  const [rules, runs] = await Promise.all([api.rules({ kind: 'instance' }), api.allRuns()]);
  return { rules, runs: runs.slice(0, ADMIN_RUNS) };
}

/**
 * **Cleanup rules** of the admin area (storage.md R-STOR-037, R-STOR-041; the system role `admin`): the instance-wide rules, which reach
 * repositories by their formats and selectors, **New cleanup rule**, **Disable all** (every enabled rule of every scope, asking first),
 * and the runs of every rule, the repositories' too, each with its rule and report. Live (R-UI-213): fast while a run is open.
 */
@Component({
  selector: 'quader-cleanup-admin',
  imports: [PageHeader, RouterLink, ErrorNotice, Loading, Busy, EmptyState, Help, CleanupRules, CleanupRuns],
  template: `
    <quader-page-header i18n-heading="@@cleanup.admin.heading" heading="Cleanup rules">
      @if (isAdmin()) {
        <ng-container actions>
          <a class="btn btn-confirm" routerLink="/admin/cleanup/new" i18n="@@cleanup.new">New cleanup rule</a>
          <button class="btn btn-default" type="button" data-testid="cleanup-disable-all" [disabled]="busy()" [quaderBusy]="busy()" (click)="disableAll()">
            <ng-container i18n="@@cleanup.disable-all">Disable all</ng-container>
          </button>
        </ng-container>
      }
    </quader-page-header>
    @if (actFailure(); as f) {
      <quader-error-notice [error]="f" />
    }
    @if (failure(); as f) {
      <quader-error-notice [error]="f" (retry)="failure.retry()" />
    } @else if (data(); as d) {
      <section class="cleanup-section" aria-labelledby="cleanup-admin-rules">
        <h2 id="cleanup-admin-rules"
          ><span class="help-anchor" i18n="@@cleanup.admin.rules">Instance-wide rules</span><quader-help [text]="rulesHelp" [about]="rulesName"
        /></h2>
        @if (d.rules.length === 0) {
          <quader-empty-state [text]="emptyText" />
        } @else {
          <quader-cleanup-rules [rules]="d.rules" [link]="ruleLink" />
        }
      </section>
      <section class="cleanup-section" aria-labelledby="cleanup-admin-runs">
        <h2 id="cleanup-admin-runs"
          ><span class="help-anchor" i18n="@@cleanup.admin.runs">Runs of every rule</span><quader-help [text]="runsHelp" [about]="runsName"
        /></h2>
        <quader-cleanup-runs [runs]="d.runs" [showRule]="true" [ruleLink]="runRuleLink" [canStop]="isAdmin()" [stopping]="stopping()" (stop)="stop($event)" />
      </section>
    } @else {
      <quader-loading size="page" i18n="@@cleanup.loading">Loading the cleanup rules.</quader-loading>
    }
  `,
  styles: `
    .cleanup-section {
      margin-block-start: var(--quader-space-5);
    }
    .cleanup-section > h2 {
      margin-block-end: var(--quader-space-2);
    }
  `,
})
export class CleanupAdmin {
  private readonly api = inject(CleanupApi);
  private readonly session = inject(SessionStore);
  private readonly confirm = inject(Confirm);
  private readonly notifier = inject(Notifier);

  protected readonly isAdmin = computed(() => this.session.hasRole('admin'));
  protected readonly read = resource({ loader: () => readAdmin(this.api) });
  protected readonly data = computed(() => valueOf(this.read));
  protected readonly failure = failureOf(this.read);
  protected readonly busy = signal(false);
  protected readonly stopping = signal<string | null>(null);
  protected readonly actFailure = signal<ApiError | null>(null);

  protected readonly rulesName = $localize`:@@cleanup.admin.rules:Instance-wide rules`;
  protected readonly rulesHelp = $localize`:@@cleanup.admin.rules-help:A rule here reaches every repository of its formats that its selectors name. A repository's own rules are made in its tab Cleanup.`;
  protected readonly runsName = $localize`:@@cleanup.admin.runs:Runs of every rule`;
  protected readonly runsHelp = $localize`:@@cleanup.admin.runs-help:The newest runs of the instance-wide rules and of every repository's rules.`;
  protected readonly emptyText = $localize`:@@cleanup.admin.empty:No instance-wide cleanup rule yet.`;

  protected readonly ruleLink = (r: CleanupRule): unknown[] => ['/admin', 'cleanup', r.key];
  protected readonly runRuleLink = (r: CleanupRun): unknown[] | null => {
    if (r.scope === 'instance') return ['/admin', 'cleanup', r.ruleKey];
    const slash = r.repository?.indexOf('/') ?? -1;
    return r.repository && slash > 0
      ? ['/projects', r.repository.slice(0, slash), 'repositories', r.repository.slice(slash + 1), 'cleanup', r.ruleKey]
      : null;
  };

  private readonly live = live({
    reload: () => refreshResource(this.read, () => readAdmin(this.api)),
    every: () => ((this.data()?.runs ?? []).some(runOpen) ? LIVE_FAST_MS : LIVE_SLOW_MS),
  });

  protected async disableAll(): Promise<void> {
    const ok = await this.confirm.ask({
      title: $localize`:@@cleanup.disable-all.title:Disable every cleanup rule?`,
      lines: [
        $localize`:@@cleanup.disable-all.text:Every enabled rule of every repository and of the instance stops running and deleting scheduled versions. Runs that already started go on; stop them in the list of runs.`,
      ],
      confirmLabel: $localize`:@@cleanup.disable-all.action:Disable all rules`,
    });
    if (!ok) return;
    this.busy.set(true);
    try {
      const n = await this.api.disableAll();
      this.actFailure.set(null);
      this.notifier.status(
        n === 1 ? $localize`:@@cleanup.disabled-one:1\u00a0cleanup rule is disabled.` : $localize`:@@cleanup.disabled-n:${n}:count:\u00a0cleanup rules are disabled.`,
      );
    } catch (e) {
      if (!isApiError(e)) throw e;
      this.actFailure.set(e);
    } finally {
      this.busy.set(false);
      await this.live.now();
    }
  }

  protected async stop(run: CleanupRun): Promise<void> {
    this.stopping.set(run.id);
    try {
      await this.api.stop(run.id);
      this.actFailure.set(null);
    } catch (e) {
      if (!isApiError(e)) throw e;
      this.actFailure.set(e);
    } finally {
      this.stopping.set(null);
      await this.live.now();
    }
  }
}
