import { Component, inject, input, resource, signal } from '@angular/core';
import { CleanupApi } from '../../api/cleanup-api';
import { isApiError } from '../../api/problem';
import { Notifier } from '../../core/notifier';
import { SessionStore } from '../../core/session-store';
import { failureSentence } from '../../shared/failure-report';
import { Busy } from '../../shared/ui/busy';

/**
 * **Keep** beside a version's or a generic file's badge **Deletion scheduled** (storage.md R-STOR-041, `CLEANUP_KEEP_ACT` of views/acts.ts): removes the
 * rule's mark and keeps the version against that rule, so that the rule never schedules or deletes it again until the exception is
 * removed on the rule's page. Drawn for a reader who may delete the version in one of its repositories (the server's decision of Keep);
 * absent for anyone else. A failure is said in the page's alert with the server's whole answer folded in the report.
 */
@Component({
  selector: 'quader-cleanup-keep-act',
  imports: [Busy],
  template: `
    @if (allowed.value()) {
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
export class CleanupKeepAct {
  private readonly api = inject(CleanupApi);
  private readonly session = inject(SessionStore);
  private readonly notifier = inject(Notifier);

  readonly markId = input.required<string>();
  readonly repositories = input<readonly string[]>([]);
  readonly changed = input<() => void>(() => undefined);
  readonly file = input(false);

  protected readonly busy = signal(false);

  protected readonly allowed = resource({
    params: () => [...this.repositories()],
    loader: async ({ params }) => {
      if (params.length === 0 || this.session.state() !== 'authenticated') return false;
      try {
        const answers = await this.session.check(params.map((repository) => ({ repository, action: 'delete' as const })));
        return answers.some((a) => a);
      } catch {
        return false;
      }
    },
  });

  protected async keep(): Promise<void> {
    this.busy.set(true);
    try {
      await this.api.keep(this.markId());
      this.notifier.status(
        this.file()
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
