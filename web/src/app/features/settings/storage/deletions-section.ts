import { Component, DestroyRef, computed, inject, input, output } from '@angular/core';
import { firstValueFrom } from 'rxjs';
import { DeletionPause, DeletionsResumed } from '../../../api/system-api';
import { docHref } from '../../../core/help-topics';
import { TimePipe } from '../../../shared/time-pipe';
import { QuaderDialog } from '../../../shared/ui/dialog';
import { Tooltip } from '../../../shared/ui/tooltip';
import { formatSize } from '../../packages/format-size';
import { ResumeDeletionsDialog } from './resume-deletions-dialog';
import { pauseReason, pauseWaiting } from './storage-model';
import { AgentForms, openWhen } from '../../../shared/agent-fill';

/**
 * The deletion pause on Settings › Storage (api-and-ui.md R-UI-262, backup-and-restore.md Q-BAK-130, Q-UI-1830): while it is set, a notice
 * above the figures says since when and why, that nothing is deleted, and after a restore onto existing blob stores how many objects wait
 * for the orphan sweep; an instance administrator ends it with **Resume deletions** behind a confirmation. Nothing while deletions run:
 * the normal state needs no words. While an installation the restore replaced still signals, the notice says so and offers no resume
 * (Q-BAK-135). The page reads the pause with its other reads, so the notice comes and goes without a reload (R-UI-213).
 */
@Component({
  selector: 'quader-storage-deletions',
  imports: [TimePipe, Tooltip],
  template: `
    @if (pause().paused) {
      <section id="deletions" class="banner-warning" aria-labelledby="storage-deletions-heading" data-testid="deletions-paused">
        <span class="material-icons inline warn" aria-hidden="true">pause_circle</span>
        <div class="body">
          <h2 id="storage-deletions-heading" tabindex="-1">
            @if (pause().since; as since) {
              <ng-container i18n="@@storage.pause.since">Deletions paused since {{ since | time }}</ng-container>
            } @else {
              <ng-container i18n="@@storage.pause.heading">Deletions paused</ng-container>
            }
            &ngsp;<a class="help-link" [href]="docHref('operate/storage', 'deletions-paused')" target="_blank" rel="noopener" [quaderTooltip]="help" i18n-aria-label="@@storage.pause.about" aria-label="About the deletion pause"
              ><span class="material-icons inline" aria-hidden="true">help_outline</span></a
            >
          </h2>
          <p [attr.translate]="pause().restore ? null : 'no'">{{ reason() }}</p>
          <p class="muted">
            @if (waiting(); as w) {
              {{ w }}
            } @else {
              <ng-container i18n="@@storage.pause.nothing">Nothing is deleted from the storage until deletions resume.</ng-container>
            }
          </p>
          @if (predecessor(); as last) {
            <p class="predecessor" data-testid="deletions-predecessor">
              <span class="material-icons inline warn" aria-hidden="true">warning</span>
              <span i18n="@@storage.pause.predecessor"
                >An installation the restore replaced still runs: it last signalled on connection <span translate="no">{{ last.connection }}</span> at
                {{ last.seenAt | time }}. Stop it; deletions can be resumed 10&nbsp;minutes after its last signal.</span
              >
            </p>
          } @else if (canResume()) {
            <p class="act">
              <button type="button" class="btn btn-default" (click)="ask()" i18n="@@storage.pause.resume">Resume deletions</button>
            </p>
          }
        </div>
      </section>
    }
  `,
  styles: `
    :host {
      display: block;
    }
    .banner-warning {
      margin-block: 0 var(--quader-space-4);
    }
    .body {
      flex: 1;
      min-inline-size: 0;
    }
    /* The heading on the line of the text beside the notice's icon (R-UI-175): the body's size and line, in bold. */
    h2 {
      margin: 0 0 var(--quader-space-1);
      font-size: inherit;
      line-height: var(--quader-line);
    }
    .body p {
      overflow-wrap: anywhere;
    }
    .body .act,
    .body .predecessor {
      margin-block-start: var(--quader-space-3);
    }
  `,
})
export class DeletionsSection {
  protected readonly docHref = docHref;
  private readonly dialog = inject(QuaderDialog);

  readonly pause = input.required<DeletionPause>();
  /** Whether the reader is an instance administrator, who alone may resume (Q-BAK-130). */
  readonly canResume = input(false);
  /** The pause was ended here: the page reads it again and says so. */
  readonly resumed = output<DeletionsResumed>();

  protected readonly reason = computed(() => pauseReason(this.pause()));
  protected readonly waiting = computed(() => {
    const r = this.pause().restore;
    return r ? pauseWaiting(r, formatSize) : null;
  });
  /** The newest sign of life of an installation the restore replaced (Q-BAK-135): while there is one, a resume is refused. */
  protected readonly predecessor = computed(() => {
    const seen = this.pause().predecessors ?? [];
    return seen.reduce<(typeof seen)[number] | null>((last, p) => (!last || p.seenAt > last.seenAt ? p : last), null);
  });
  protected readonly help = $localize`:@@storage.pause.help:Garbage collection, the orphan sweep, the cleanup rules, the untagged image retention and the remote cache cleanup delete nothing while deletions are paused.`;

  constructor() {
    // Resume deletions, where the section offers it (R-AGENT-011).
    inject(AgentForms).registerOpener(
      'resumeDeletions',
      openWhen(
        () => this.ask(),
        () => {
          if (!this.pause().paused) return 'Deletions are not paused: there is nothing to resume.';
          if (this.predecessor()) return 'An installation the restore replaced still runs: the section offers Resume deletions 10 minutes after its last signal.';
          return this.canResume() ? null : 'Only an instance administrator resumes deletions: tell the user whom to ask.';
        },
      ),
      inject(DestroyRef),
    );
  }

  /** **Resume deletions**: the confirmation, which sends the request itself; its answer ends here. */
  protected async ask(): Promise<void> {
    const ref = this.dialog.open<ResumeDeletionsDialog, DeletionPause, DeletionsResumed>(ResumeDeletionsDialog, {
      data: this.pause(),
      width: '40rem',
    });
    const done = await firstValueFrom(ref.closed);
    if (done) this.resumed.emit(done);
  }
}
