import { NgTemplateOutlet } from '@angular/common';
import { Component, LOCALE_ID, booleanAttribute, computed, inject, input, resource, signal } from '@angular/core';
import { newIdempotencyKey } from '../../api/client';
import { Job, JobReference } from '../../api/jobs-api';
import { ApiError } from '../../api/problem';
import { RepositoriesApi, repoRef } from '../../api/repositories-api';
import { StorageQuotaApi } from '../../api/storage-quota-api';
import { Notifier } from '../../core/notifier';
import { SessionStore } from '../../core/session-store';
import { Confirm } from '../../shared/confirm-dialog';
import { ErrorNotice } from '../../shared/error-notice';
import { JobProgress } from '../../shared/job-progress';
import { asApiError, valueOf } from '../../shared/paged-resource';
import { Busy } from '../../shared/ui/busy';
import { Disclosure } from '../../shared/ui/disclosure';
import { formatSize } from '../packages/format-size';
import { MemberState } from '../upstream/upstream-words';

/**
 * **Delete cache** of a project's disabled remote repository (repositories-and-proxy.md Q-REPO-505), in the section **Advanced** of its
 * settings after **Enable repository**. The parent places it only for a disabled remote; it shows itself to exactly whom the server
 * admits, a holder of `delete` on the repository or an administrator, by the server's own permission check. A caller who may not change
 * the settings (a holder of `delete` through a policy) gets it `alone`: in a section **Advanced** of its own, which holds nothing else.
 * A well-known registry of the project `upstream` is not a disabled repository to its reader: its words are the registry's state, as its
 * badge and its page in the admin area say them (`registry`, R-UI-190).
 * It reads what the cache holds (`usedBytes` of the repository's storage figures, R-STOR-049) once and shows nothing while it holds
 * nothing; a failed read keeps the action with a sentence without a figure.
 * The button asks first, then requests `DELETE …/cache` and follows the job `remote-cache-delete` in its place; a deletion that already
 * waits or runs (`cache_delete_running`) is followed the same way. When the job ends the figure is read again, so the line says what is
 * left.
 */
@Component({
  selector: 'quader-remote-cache',
  imports: [Busy, Disclosure, ErrorNotice, JobProgress, NgTemplateOutlet],
  template: `
    @if (shown()) {
      @if (alone()) {
        <quader-disclosure
          class="advanced"
          i18n-heading="@@repo.detail.advanced"
          heading="Advanced"
          [hint]="advancedHint()"
        >
          <ng-container *ngTemplateOutlet="act" />
        </quader-disclosure>
      } @else {
        <ng-container *ngTemplateOutlet="act" />
      }
    }
    <ng-template #act>
      <section class="advanced-action" id="cache" aria-labelledby="repo-cache">
        <h3 id="repo-cache" i18n="@@repo.cache.heading">Delete cache</h3>
        @if (job(); as id) {
          <quader-job-progress [jobId]="id" [label]="progressLabel" (finished)="ended($event)" />
        } @else {
          <p class="hint" data-testid="remote-cache-held">{{ held() }}</p>
          @if (failure(); as f) {
            <quader-error-notice [error]="f" />
          }
          <button class="btn btn-danger" type="button" [disabled]="busy()" [quaderBusy]="busy()" (click)="remove()" i18n="@@repo.cache.delete">
            Delete cache
          </button>
        }
      </section>
    </ng-template>
  `,
  styles: `
    .advanced-action {
      padding-block-end: var(--quader-space-4);
    }
    /* The page's .details h3 of the sections beside it, which does not reach into this component. */
    h3 {
      margin: 0 0 var(--quader-space-2);
      font-size: var(--quader-text-size);
      font-weight: 600;
    }
    .hint {
      margin-block: 0 var(--quader-space-3);
    }
    quader-error-notice {
      display: block;
      margin-block-end: var(--quader-space-3);
    }
  `,
})
export class RemoteCacheSection {
  private readonly repositories = inject(RepositoriesApi);
  private readonly storage = inject(StorageQuotaApi);
  private readonly confirm = inject(Confirm);
  private readonly notifier = inject(Notifier);
  private readonly locale = inject(LOCALE_ID);
  private readonly session = inject(SessionStore);

  readonly project = input.required<string>();
  readonly repository = input.required<string>();
  /** In a section **Advanced** of its own, for a caller whose page has none. */
  readonly alone = input(false, { transform: booleanAttribute });
  /** The state of a well-known registry that is off, whose words the section uses; null for a project's repository. */
  readonly registry = input<MemberState | null>(null);
  protected readonly ref = computed(() => repoRef(this.project(), this.repository()));

  /** The server's answer to `delete` on the repository, the permission of `DELETE …/cache` (Q-REPO-505), or the administrator role. */
  private readonly allowed = resource({
    params: () => this.ref(),
    loader: async ({ params }) => (await this.session.check([{ repository: params, action: 'delete' }]))[0] || this.session.hasRole('admin'),
  });

  /** What the cache holds: the repository's gross size, its untrashed files (R-STOR-049); read only for a caller who may delete it. */
  private readonly figures = resource({
    params: () => (valueOf(this.allowed) === true ? { project: this.project(), key: this.repository() } : undefined),
    loader: ({ params }) => this.storage.repository(params.project, params.key),
  });
  /** The cache's bytes; null while unread or after a failed read. */
  private readonly bytes = computed(() => valueOf(this.figures)?.usedBytes ?? null);

  /** The deletion this page follows, while it waits or runs. */
  protected readonly job = signal<string | null>(null);
  protected readonly busy = signal(false);
  protected readonly failure = signal<ApiError | null>(null);
  protected readonly progressLabel = $localize`:@@repo.cache.progress:Deleting the cache`;

  /** For a caller the server admits: while the deletion runs; else once the read says the cache holds something, or failed. */
  protected readonly shown = computed(
    () => valueOf(this.allowed) === true && (this.job() !== null || (this.bytes() ?? 0) > 0 || this.figures.error() != null),
  );

  /** The line under **Advanced** of its own: the repository's state in the words its page uses for it. */
  protected readonly advancedHint = computed(() => {
    switch (this.registry()) {
      case null:
        return $localize`:@@repo.cache.advanced-hint:Delete the cache of this disabled repository.`;
      case 'not-switched-on':
        return $localize`:@@repo.cache.advanced-hint-not-switched-on:Delete the cache of this registry, which is not switched on.`;
      case 'switched-off':
        return $localize`:@@repo.cache.advanced-hint-switched-off:Delete the cache of this registry, which is switched off.`;
      default:
        return $localize`:@@repo.cache.advanced-hint-off:Delete the cache of this registry, which is off.`;
    }
  });

  protected readonly held = computed(() => {
    const bytes = this.bytes();
    if (this.registry() !== null) {
      return bytes === null
        ? $localize`:@@repo.cache.registry-held-unknown:Its cache takes storage while the registry is off.`
        : $localize`:@@repo.cache.registry-held:Its cache holds ${formatSize(bytes, this.locale)}:size: that take storage while the registry is off.`;
    }
    return bytes === null
      ? $localize`:@@repo.cache.held-unknown:Its cache takes storage while the repository is disabled.`
      : $localize`:@@repo.cache.held:Its cache holds ${formatSize(bytes, this.locale)}:size: that take storage while the repository is disabled.`;
  });

  /** What the question says of the deletion: gone for good, fetched anew once the repository or the registry serves again. */
  private question(bytes: number | null): string {
    if (this.registry() !== null) {
      return bytes === null
        ? $localize`:@@repo.cache.registry-question-unknown:Everything it cached is deleted for good. Switched on, the registry fetches what a client asks for from its upstream anew.`
        : $localize`:@@repo.cache.registry-question:The ${formatSize(bytes, this.locale)}:size: it cached are deleted for good. Switched on, the registry fetches what a client asks for from its upstream anew.`;
    }
    return bytes === null
      ? $localize`:@@repo.cache.question-unknown:Everything it cached is deleted for good. Enabled again, the repository fetches what a client asks for from its upstream anew.`
      : $localize`:@@repo.cache.question:The ${formatSize(bytes, this.locale)}:size: it cached are deleted for good. Enabled again, the repository fetches what a client asks for from its upstream anew.`;
  }

  /** Asks first, naming what goes and that it does not come back from here; then queues the job and follows it. */
  protected async remove(): Promise<void> {
    if (this.busy() || this.job()) return;
    const bytes = this.bytes();
    const answer = await this.confirm.ask({
      title: $localize`:@@repo.cache.title:Delete the cache of ${this.ref()}:key:?`,
      lines: [this.question(bytes)],
      confirmLabel: $localize`:@@repo.cache.confirm:Delete cache`,
    });
    if (!answer) return;
    this.failure.set(null);
    this.busy.set(true);
    try {
      this.job.set((await this.repositories.deleteCache(this.ref(), newIdempotencyKey())).id);
    } catch (e) {
      const error = asApiError(e);
      const running = error.code === 'cache_delete_running' ? (error.problem?.['job'] as JobReference | undefined)?.id : undefined;
      if (running) this.job.set(running);
      else this.failure.set(error);
    } finally {
      this.busy.set(false);
    }
  }

  /**
   * The job ended: the figure is read again, so the line goes or says what is left. A job that stopped early (the repository serves
   * again, deletions are paused) or failed says so instead of "deleted".
   */
  protected ended(job: Job): void {
    this.job.set(null);
    this.figures.reload();
    const result = job.result as { paused?: boolean; enabled?: boolean } | null;
    if (job.state === 'succeeded' && !result?.paused && !result?.enabled) {
      this.notifier.status($localize`:@@repo.cache.done:The cache is deleted.`);
    } else {
      this.notifier.alert($localize`:@@repo.cache.stopped:The cache deletion stopped before its end. What is left stays in the cache.`);
    }
  }
}
