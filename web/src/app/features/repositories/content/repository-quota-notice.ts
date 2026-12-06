import { Component, computed, effect, inject, input, resource, signal, untracked } from '@angular/core';
import { RouterLink } from '@angular/router';
import { repoRef } from '../../../api/repositories-api';
import { RepositoryStorageQuota, StorageQuotaApi } from '../../../api/storage-quota-api';
import { LIVE_IDLE_MS, live } from '../../../core/live-refresh';
import { SessionStore } from '../../../core/session-store';
import { QUOTA_NEAR, quotaPercent, quotaRatio } from '../../../shared/quota/quota-model';
import { valueOf } from '../../../shared/paged-resource';
import { formatSize } from '../../packages/format-size';

/** The quota the line speaks of: the repository's own or its project's, whichever is fuller. */
interface Fullest {
  readonly scope: 'repository' | 'project';
  readonly project: string;
  readonly used: number;
  readonly quota: number;
  readonly ratio: number;
}

/** The fuller of the repository's and (for a member) the project's quota, from 80 % on; null below or without a quota. */
export function fullestQuota(q: RepositoryStorageQuota | null, project: string): Fullest | null {
  if (!q) return null;
  const candidates: Fullest[] = [];
  if (q.quotaBytes !== null) {
    candidates.push({ scope: 'repository', project, used: q.usedBytes, quota: q.quotaBytes, ratio: quotaRatio(q.usedBytes, q.quotaBytes) });
  }
  const p = q.project;
  if (p && p.quotaBytes !== null) {
    candidates.push({ scope: 'project', project: p.project, used: p.usedBytes, quota: p.quotaBytes, ratio: quotaRatio(p.usedBytes, p.quotaBytes) });
  }
  const fullest = candidates.reduce<Fullest | null>((a, c) => (a === null || c.ratio > a.ratio ? c : a), null);
  return fullest && fullest.ratio >= QUOTA_NEAR ? fullest : null;
}

/**
 * The line above a local repository's content while it or its project holds 80 % of its storage quota or more (storage.md R-STOR-029):
 * the figure and its share, at 100 % that uploads are refused; the bytes the repository's scheduled deletions would free when there
 * are any, and for a holder of `manage` the way to the tab **Cleanup**. The project's quota is named only to its members and holders
 * of `projects:read`, who read it (Q-STOR-579). Read again while the page is seen (R-UI-213); nothing is shown while the read fails,
 * since the line is no view of its own.
 */
@Component({
  selector: 'quader-repository-quota-notice',
  imports: [RouterLink],
  template: `
    @if (fullest(); as f) {
      <p class="banner-warning quota-line" [class.reached]="f.ratio >= 1" role="status" data-testid="quota-notice">
        <span class="material-icons inline" [class.warn]="f.ratio < 1" [class.bad]="f.ratio >= 1" aria-hidden="true">{{
          f.ratio >= 1 ? 'error' : 'warning'
        }}</span>
        <span>
          {{ sentence(f) }}
          @if (scheduled(); as bytes) {
            &ngsp;<ng-container i18n="@@repo.quota-notice.scheduled">Its cleanup rules' scheduled deletions would free {{ bytes }}.</ng-container>
          }
          @if (manages()) {
            &ngsp;<a [routerLink]="cleanupLink()" i18n="@@repo.quota-notice.cleanup">Cleanup</a>
          }
        </span>
      </p>
    }
  `,
  styles: `
    .quota-line.reached {
      border-color: var(--quader-status-bad);
    }
  `,
})
export class RepositoryQuotaNotice {
  private readonly api = inject(StorageQuotaApi);
  private readonly session = inject(SessionStore);

  readonly project = input.required<string>();
  readonly repository = input.required<string>();

  private readonly figures = signal<RepositoryStorageQuota | null>(null);
  protected readonly fullest = computed(() => fullestQuota(this.figures(), this.project()));
  protected readonly scheduled = computed(() => {
    const bytes = this.figures()?.scheduledBytes ?? 0;
    return bytes > 0 ? formatSize(bytes) : null;
  });
  protected readonly cleanupLink = computed(() => ['/projects', this.project(), 'repositories', this.repository(), 'cleanup']);

  /** `manage` on the repository, asked only while the line is shown: the tab **Cleanup** is its holder's (R-STOR-037). */
  private readonly manageCheck = resource({
    params: () => (this.fullest() && this.session.state() === 'authenticated' ? repoRef(this.project(), this.repository()) : null),
    loader: async ({ params }) => {
      if (!params) return false;
      try {
        const [manage] = await this.session.check([{ repository: params, action: 'manage' }]);
        return !!manage;
      } catch {
        return false;
      }
    },
  });
  protected readonly manages = computed(() => valueOf(this.manageCheck) ?? false);

  constructor() {
    effect(() => {
      this.project();
      this.repository();
      untracked(() => {
        this.figures.set(null);
        void this.read().catch(() => undefined);
      });
    });
    // The figure changes with every upload and deletion: read again while the page is seen.
    live({ reload: () => this.read(), every: () => LIVE_IDLE_MS });
  }

  private async read(): Promise<void> {
    const project = this.project();
    const repository = this.repository();
    const q = await this.api.repository(project, repository);
    if (project === this.project() && repository === this.repository()) this.figures.set(q);
  }

  protected sentence(f: Fullest): string {
    const used = formatSize(f.used);
    const quota = formatSize(f.quota);
    const percent = quotaPercent(f.ratio);
    if (f.scope === 'repository') {
      return f.ratio >= 1
        ? $localize`:@@repo.quota-notice.repository-reached:This repository has reached its storage quota: it holds ${used}:used: of ${quota}:quota:. Uploads to it are refused.`
        : $localize`:@@repo.quota-notice.repository-near:This repository is near its storage quota: it holds ${used}:used: of ${quota}:quota: (${percent}:percent:\u00a0%).`;
    }
    const project = f.project;
    return f.ratio >= 1
      ? $localize`:@@repo.quota-notice.project-reached:The project ${project}:project: has reached its storage quota: it holds ${used}:used: of ${quota}:quota:. Uploads to its repositories are refused.`
      : $localize`:@@repo.quota-notice.project-near:The project ${project}:project: is near its storage quota: it holds ${used}:used: of ${quota}:quota: (${percent}:percent:\u00a0%).`;
  }
}
