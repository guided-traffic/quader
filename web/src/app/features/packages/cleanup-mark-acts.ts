import { Component, computed, inject, input, resource, signal } from '@angular/core';
import { RouterLink } from '@angular/router';
import { CleanupApi, ScheduledDeletion } from '../../api/cleanup-api';
import { isApiError } from '../../api/problem';
import { splitRef } from '../../api/refs';
import { Notifier } from '../../core/notifier';
import { SessionStore } from '../../core/session-store';
import { failureSentence } from '../../shared/failure-report';
import { Busy } from '../../shared/ui/busy';

/** What the reader may do with a mark, in the repository it deletes from. */
interface MarkRights {
  readonly keep: boolean;
  readonly manage: boolean;
}

const NONE: MarkRights = { keep: false, manage: false };

/**
 * The acts beside a version's or a file's badge **Deletion scheduled** (storage.md R-STOR-041, `CLEANUP_MARK_ACTS` of views/acts.ts,
 * Q-UI-2153), both decided in the repository the mark deletes from (`mark.repository`), never in another repository that holds the version:
 *
 * - **The rule's link**, outside a list's row: a repository's rule for a holder of `manage` there (the page below the tab Cleanup), an
 *   instance-wide rule for an administrator (the admin area's page). Anyone else reads the rule's name in the badge's tooltip.
 * - **Keep** for a reader who may delete there: removes the rule's mark and keeps the version against that rule, so that the rule never
 *   schedules or deletes it again until the exception is removed on the rule's page. A failure is said in the page's alert with the
 *   server's whole answer folded in the report.
 */
@Component({
  selector: 'quader-cleanup-mark-acts',
  imports: [Busy, RouterLink],
  template: `
    @if (ruleLink(); as link) {
      <a class="cleanup-rule" data-testid="cleanup-rule" [routerLink]="link"
        ><ng-container i18n="@@cleanup.badge.rule-link">Rule <span translate="no">{{ mark().rule }}</span></ng-container></a
      >
    }
    @if (rights.value()?.keep) {
      <button class="btn btn-default btn-sm on-line" type="button" data-testid="cleanup-keep" [disabled]="busy()" [quaderBusy]="busy()" (click)="keep()">
        <ng-container i18n="@@cleanup.keep">Keep</ng-container>
      </button>
    }
  `,
  styles: `
    :host {
      display: contents;
    }
  `,
})
export class CleanupMarkActs {
  private readonly api = inject(CleanupApi);
  private readonly session = inject(SessionStore);
  private readonly notifier = inject(Notifier);

  readonly mark = input.required<ScheduledDeletion>();
  readonly changed = input<() => void>(() => undefined);
  readonly file = input(false);
  readonly revision = input(false);
  readonly compact = input(false);

  protected readonly busy = signal(false);

  /** delete, and manage where the rule's link may stand, in the mark's repository: one question to the server. */
  protected readonly rights = resource({
    params: () => ({ repository: this.mark().repository, link: !this.compact() && this.mark().scope === 'repository' }),
    loader: async ({ params }): Promise<MarkRights> => {
      if (this.session.state() !== 'authenticated') return NONE;
      try {
        const [keep, manage] = await this.session.check([
          { repository: params.repository, action: 'delete' as const },
          ...(params.link ? [{ repository: params.repository, action: 'manage' as const }] : []),
        ]);
        return { keep: !!keep, manage: !!manage };
      } catch {
        return NONE;
      }
    },
  });

  /** The rule's page, where the reader may open it; null in a list's row and for anyone else. */
  protected readonly ruleLink = computed<readonly string[] | null>(() => {
    const m = this.mark();
    if (this.compact()) return null;
    if (m.scope === 'instance') return this.session.hasRole('admin') ? ['/admin', 'cleanup', m.rule] : null;
    if (!this.rights.value()?.manage) return null;
    const { project, key } = splitRef(m.repository);
    return ['/projects', project, 'repositories', key, 'cleanup', m.rule];
  });

  protected async keep(): Promise<void> {
    this.busy.set(true);
    try {
      await this.api.keep(this.mark().markId);
      this.notifier.status(
        this.revision()
          ? $localize`:@@cleanup.kept-revision:The revision is kept: the rule no longer schedules it for deletion.`
          : this.file()
            ? $localize`:@@cleanup.kept-file:The file is kept: the rule no longer schedules it for deletion.`
            : $localize`:@@cleanup.kept:The version is kept: the rule no longer schedules it for deletion.`,
      );
      this.changed()();
    } catch (e) {
      if (isApiError(e)) this.notifier.alert(failureSentence(e));
      else throw e;
    } finally {
      this.busy.set(false);
    }
  }
}
