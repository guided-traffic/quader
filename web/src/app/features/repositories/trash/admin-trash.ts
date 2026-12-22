import { Component, DestroyRef, computed, inject, signal } from '@angular/core';
import { AgentForms } from '../../../shared/agent-fill';
import { Job, JobReference, jobActive } from '../../../api/jobs-api';
import { ApiError } from '../../../api/problem';
import { TrashApi } from '../../../api/trash-api';
import { LIVE_SLOW_MS, live } from '../../../core/live-refresh';
import { Notifier } from '../../../core/notifier';
import { SessionStore } from '../../../core/session-store';
import { Confirm } from '../../../shared/confirm-dialog';
import { ErrorNotice } from '../../../shared/error-notice';
import { JobProgress } from '../../../shared/job-progress';
import { asApiError } from '../../../shared/paged-resource';
import { Busy } from '../../../shared/ui/busy';
import { PageHeader } from '../../../shared/ui/page-header';
import { TrashList } from './trash-list';

/** What the administrator types to empty every trash can (R-UI-014): the word itself, in every language. */
export const EMPTY_WORD = 'empty';

/** The deletions that could not be removed for good are counted up to this many. */
export const FAILED_COUNTED = 100;

/**
 * The installation's trash can, `/admin/trash` (api-and-ui.md R-UI-014, Q-UI-516), for the system administrator: every repository's
 * deletions with their repository, each restored or deleted permanently as on the repository's own page, and **Empty trash can**, which
 * asks for the word `empty` and queues the job that removes every deletion for good (R-STOR-023). The job's progress stands under the
 * header, and the list reads itself again when it has ended. Deletions the purge could not remove for good (Q-STOR-859) are counted in a
 * notice above the list, which narrows the list to them.
 */
@Component({
  selector: 'quader-admin-trash',
  imports: [Busy, ErrorNotice, JobProgress, PageHeader, TrashList],
  template: `
    <quader-page-header
      i18n-heading="@@trash.heading"
      heading="Trash can"
      i18n-description="@@trash.admin.description"
      description="What was deleted in every repository. Restore a deletion to bring it back where it was."
    >
      @if (isAdmin()) {
        <button
          actions
          class="btn btn-default"
          type="button"
          data-testid="trash-empty"
          [disabled]="!!job() || busy()"
          [quaderBusy]="busy()"
          (click)="empty()"
          i18n="@@trash.empty-all"
        >
          Empty trash can
        </button>
      }
    </quader-page-header>
    @if (job(); as j) {
      <div class="job" data-testid="trash-empty-job">
        <quader-job-progress [jobId]="j.id" [label]="jobLabel" (finished)="ended($event)" />
      </div>
    }
    @if (failure(); as f) {
      <quader-error-notice [error]="f" />
    }
    @if (stuckText(); as t) {
      <div class="banner-warning" role="note" data-testid="trash-stuck">
        <span class="material-icons inline warn" aria-hidden="true">warning</span>
        <div class="body">
          <p>{{ t }}</p>
          <button class="btn btn-default" type="button" data-testid="trash-stuck-only" (click)="onlyStuck.set(!onlyStuck())">
            @if (onlyStuck()) {
              <ng-container i18n="@@trash.stuck.all">Show every deletion</ng-container>
            } @else {
              <ng-container i18n="@@trash.stuck.only">Show only these</ng-container>
            }
          </button>
        </div>
      </div>
    }
    <quader-trash-list [canRestore]="true" [canRemove]="true" [purgeFailed]="onlyStuck() && !!stuckText()" [revision]="revision()" />
  `,
  styles: `
    .job {
      margin-block-end: var(--quader-space-3);
    }
    .body {
      display: flex;
      flex-direction: column;
      align-items: flex-start;
      gap: var(--quader-space-2);
      min-inline-size: 0;
    }
  `,
})
export class AdminTrash {
  private readonly api = inject(TrashApi);
  private readonly confirm = inject(Confirm);
  private readonly notifier = inject(Notifier);
  private readonly session = inject(SessionStore);

  /** Emptying every trash can is the system administrator's (R-STOR-023); the list is the server's to decide per deletion. */
  protected readonly isAdmin = computed(() => this.session.hasRole('admin'));
  protected readonly job = signal<JobReference | null>(null);
  protected readonly busy = signal(false);
  protected readonly failure = signal<ApiError | null>(null);
  protected readonly revision = signal(0);
  /** The deletions the purge could not remove for good; above `FAILED_COUNTED` that and one. */
  private readonly stuck = signal(0);
  protected readonly onlyStuck = signal(false);
  protected readonly stuckText = computed(() => {
    const n = this.stuck();
    if (n === 0) return null;
    if (n > FAILED_COUNTED)
      return $localize`:@@trash.stuck.many:More than ${FAILED_COUNTED}:count:\u00a0deletions could not be removed for good. Quader tries again by itself; each row says why.`;
    return n === 1
      ? $localize`:@@trash.stuck.one:1\u00a0deletion could not be removed for good. Quader tries again by itself; its row says why.`
      : $localize`:@@trash.stuck:${n}:count:\u00a0deletions could not be removed for good. Quader tries again by itself; each row says why.`;
  });
  protected readonly jobLabel = $localize`:@@trash.empty-all.job:Emptying the trash can`;

  constructor() {
    const forms = inject(AgentForms);
    const destroyed = inject(DestroyRef);
    // Emptying the trash can, opened for the assistant as by its button (R-AGENT-011).
    forms.registerOpener('purgeTrash', () => (this.isAdmin() ? void this.empty() : 'Only an administrator empties the trash can.'), destroyed);
    live({ reload: () => this.readStuck(), every: () => LIVE_SLOW_MS });
    this.readStuck().catch(() => undefined); // the list below says a failure of the trash can's read
  }

  private async readStuck(): Promise<void> {
    if (!this.isAdmin()) return;
    const page = await this.api.operations({ purgeFailed: true })(null, FAILED_COUNTED);
    this.stuck.set(page.items.length + (page.nextCursor ? 1 : 0));
  }

  /** Empties every repository's trash can after the administrator typed `empty`. */
  protected async empty(): Promise<void> {
    const answer = await this.confirm.ask({
      agentForm: 'purgeTrash',
      title: $localize`:@@trash.empty-all.title:Empty the trash can of every repository?`,
      lines: [
        $localize`:@@trash.empty-all.line:Every deletion in it is removed for good and cannot be restored.`,
      ],
      confirmLabel: $localize`:@@trash.empty-all.confirm:Empty trash can`,
      typeToConfirm: EMPTY_WORD,
      typeLabel: $localize`:@@trash.empty-all.type:Type the word to confirm`,
    });
    if (!answer) return;
    this.busy.set(true);
    this.failure.set(null);
    try {
      this.job.set(await this.api.purge());
    } catch (e) {
      this.failure.set(asApiError(e));
    } finally {
      this.busy.set(false);
    }
  }

  protected ended(job: Job): void {
    if (jobActive(job.state)) return;
    this.job.set(null);
    const failed = Number(job.result?.['failed'] ?? 0);
    if (job.state === 'succeeded' && failed > 0)
      this.notifier.alert(
        failed === 1
          ? $localize`:@@trash.emptied.part-one:The trash can is emptied but for 1\u00a0deletion, which could not be removed.`
          : $localize`:@@trash.emptied.part:The trash can is emptied but for ${failed}:count:\u00a0deletions, which could not be removed.`,
      );
    else if (job.state === 'succeeded')
      this.notifier.status($localize`:@@trash.emptied:The trash can is empty.`);
    else
      this.notifier.alert(
        $localize`:@@trash.empty-all.failed:Emptying the trash can did not finish. What it removed stays removed.`,
      );
    this.revision.update((n) => n + 1);
    this.readStuck().catch(() => undefined);
  }
}
