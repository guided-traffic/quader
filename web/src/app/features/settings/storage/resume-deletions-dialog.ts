import { Component, DestroyRef, inject, signal } from '@angular/core';
import { ApiError } from '../../../api/problem';
import { DeletionPause, DeletionsApi, DeletionsResumed } from '../../../api/system-api';
import { ErrorNotice } from '../../../shared/error-notice';
import { asApiError } from '../../../shared/paged-resource';
import { TimePipe } from '../../../shared/time-pipe';
import { Busy } from '../../../shared/ui/busy';
import { DIALOG_DATA, DialogClose, DialogRef, DialogTitle } from '../../../shared/ui/dialog';
import { formatSize } from '../../packages/format-size';
import { pauseOrphans, pauseReason } from './storage-model';
import { AgentForms, confirmationFill } from '../../../shared/agent-fill';

/**
 * **Resume deletions** (backup-and-restore.md Q-BAK-130, D-R1 of R-BAK-025): the dialog names the pause (since, why, what waits for the
 * orphan sweep), what resumes, and the one condition that matters: the old installation is stopped for good, which the server checks
 * too (Q-BAK-135). The request runs in the dialog with the spinner; a refusal stays in it with everything the answer carried (R-UI-214,
 * R-UI-216). The answer closes it.
 */
@Component({
  selector: 'quader-resume-deletions-dialog',
  imports: [Busy, DialogClose, DialogTitle, ErrorNotice, TimePipe],
  template: `
    <h2 quaderDialogTitle data-agent-form="resumeDeletions" i18n="@@storage.resume.title">Resume deletions?</h2>
    <div class="dialog-body">
      @if (error(); as e) {
        <quader-error-notice [error]="e" />
      }
      <dl class="facts">
        @if (pause.since; as since) {
          <dt i18n="@@storage.resume.since">Paused since</dt>
          <dd>{{ since | time }}</dd>
        }
        <dt i18n="@@storage.resume.reason">Reason</dt>
        <dd [attr.translate]="pause.restore ? null : 'no'">{{ reason }}</dd>
        @if (orphans; as o) {
          <dt i18n="@@storage.resume.waiting">Waiting</dt>
          <dd>{{ o }}</dd>
        }
      </dl>
      <p i18n="@@storage.resume.effect">Garbage collection, the orphan sweep and the cleanup rules delete again. The orphan sweep removes what no row references.</p>
      <p class="banner-warning" role="note">
        <span class="material-icons inline warn" aria-hidden="true">warning</span>
        <span i18n="@@storage.resume.stopped">Resume only once the old installation is stopped for good: the sweep also deletes what it uploads.</span>
      </p>
    </div>
    <div class="dialog-actions">
      <button class="btn btn-tertiary" type="button" quaderDialogClose i18n="@@storage.resume.cancel">Cancel</button>
      <button class="btn btn-danger" type="button" [disabled]="busy()" [quaderBusy]="busy()" (click)="resume()" i18n="@@storage.resume.submit">
        Resume deletions
      </button>
    </div>
  `,
  styles: `
    .facts {
      display: grid;
      grid-template-columns: max-content minmax(0, 1fr);
      gap: var(--quader-space-1) var(--quader-space-3);
      margin: 0 0 var(--quader-space-3);
    }
    .facts dt {
      color: var(--quader-text-muted);
    }
    .facts dd {
      margin: 0;
      overflow-wrap: anywhere;
    }
    .banner-warning {
      margin-block-end: 0;
    }
  `,
})
export class ResumeDeletionsDialog {
  protected readonly pause = inject<DeletionPause>(DIALOG_DATA);
  private readonly api = inject(DeletionsApi);
  private readonly ref = inject<DialogRef<DeletionsResumed, ResumeDeletionsDialog>>(DialogRef);

  protected readonly reason = pauseReason(this.pause);
  protected readonly orphans = this.pause.restore ? pauseOrphans(this.pause.restore, formatSize) : null;
  protected readonly busy = signal(false);
  protected readonly error = signal<ApiError | null>(null);

  constructor() {
    // A confirmation with nothing to fill (R-AGENT-011): the user resumes with its button.
    inject(AgentForms).register({ form: 'resumeDeletions', values: () => ({}), fill: confirmationFill }, inject(DestroyRef));
  }

  protected async resume(): Promise<void> {
    if (this.busy()) return;
    this.busy.set(true);
    this.error.set(null);
    try {
      this.ref.close(await this.api.resume());
    } catch (e) {
      this.error.set(asApiError(e));
    } finally {
      this.busy.set(false);
    }
  }
}
