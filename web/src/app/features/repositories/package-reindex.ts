import { Component, DestroyRef, computed, inject, input, signal } from '@angular/core';
import { AgentForms } from '../../shared/agent-fill';
import { newIdempotencyKey } from '../../api/client';
import { IndexStateApi } from '../../api/index-state-api';
import { JobReference } from '../../api/jobs-api';
import { npmReindexResultOf } from '../../api/npm-api';
import { reindexResultOf } from '../../api/nuget-api';
import { ApiError } from '../../api/problem';
import { Notifier } from '../../core/notifier';
import { Confirm } from '../../shared/confirm-dialog';
import { ErrorNotice } from '../../shared/error-notice';
import { JobProgress } from '../../shared/job-progress';
import { asApiError } from '../../shared/paged-resource';
import { Busy } from '../../shared/ui/busy';
import { Loading } from '../../shared/ui/loading';
import { ReindexRead } from './reindex-read';

/** The formats whose local repository offers the reindex of its package metadata. */
export type ReindexFormat = 'npm' | 'nuget';

/** A line of a finished reindex's outcome; `kind` names a line of versions left as stored. */
interface OutcomeLine {
  readonly text: string;
  readonly kind: 'counts' | 'damaged' | 'refused';
}

/**
 * The reindex of a local npm or NuGet repository (formats/npm.md R-NPM-035, formats/nuget.md R-NUGET-025, Q-NUGET-182, Q-NUGET-183), in
 * its settings for whoever may manage it, one panel for both: only the words of what a format's reader keeps and of the outcome differ.
 * It shows the repository's newest reindex from the page's one read of `GET …/reindex` (`reindexRead`, Q-UI-2408), which reads it again
 * while it is seen (R-UI-213), also while the section is closed and a reindex waits or runs, so that its heading can say so (Q-NUGET-184).
 * **Read all packages again** asks first, then requests `POST …/reindex`; a request that meets a reindex already queued or running follows
 * that one. A job seen running on this page stays shown when it ends, with what it read and rewrote, and what it left as stored (npm names
 * the versions).
 */
@Component({
  selector: 'quader-package-reindex',
  imports: [Busy, ErrorNotice, JobProgress, Loading],
  template: `
    <section class="reindex" aria-labelledby="reindex-heading">
      <h2 id="reindex-heading" class="visually-hidden" i18n="@@reindex.heading">Package metadata</h2>
      @switch (format()) {
        @case ('npm') {
          <p class="hint" i18n="@@npm.reindex.intro">
            Quader keeps what it read of each version's tarball when it was published: its file count and unpacked size, whether it runs
            install scripts or carries a shrinkwrap, and its README. After an upgrade whose release notes name a fix of the npm tarball
            reader, read all packages again. Clients are served throughout, and the stored tarballs never change.
          </p>
        }
        @case ('nuget') {
          <p class="hint" i18n="@@nuget.reindex.intro">
            Quader keeps what it read of each package when it was pushed: its description, dependencies, package types and search words.
            After an upgrade whose release notes name a fix of the NuGet package reader, read all packages again. Clients are served
            throughout, and the stored files never change.
          </p>
        }
      }
      <div class="buttons">
        <button
          quaderBusy
          class="btn btn-default"
          type="button"
          [disabled]="requesting() || running()"
          (click)="request()"
          data-testid="reindex"
          i18n="@@reindex.action"
        >
          Read all packages again
        </button>
      </div>

      @if (reindex().failure(); as f) {
        <quader-error-notice [error]="f" (retry)="reindex().load()" />
      } @else if (reindex().answered() !== true) {
        <quader-loading i18n="@@reindex.loading">Loading the state of the reindex.</quader-loading>
      } @else if (shown(); as j) {
        <div class="state" data-testid="reindex-notice">
          @if (running()) {
            <p class="hint" role="status">
              @if (j.id === requested()) {
                <ng-container i18n="@@reindex.started">The packages are being read again.</ng-container>
              } @else {
                <ng-container i18n="@@reindex.running">The packages are already being read again.</ng-container>
              }
            </p>
          }
          <quader-job-progress [snapshot]="j" [label]="progressLabel" />
        </div>
        @if (outcome(); as lines) {
          <div class="state" data-testid="reindex-outcome">
            @for (line of lines; track line.kind) {
              <p class="hint" [attr.data-testid]="line.kind === 'counts' ? null : 'reindex-' + line.kind">{{ line.text }}</p>
            }
          </div>
        }
      }
      @if (actionFailure(); as f) {
        <quader-error-notice [error]="f" />
      }
    </section>
  `,
  styles: `
    .reindex {
      margin-block-end: var(--quader-space-6);
    }
    .reindex > .hint {
      max-width: 48rem;
    }
    .buttons {
      display: flex;
      gap: var(--quader-space-3);
      margin-block: var(--quader-space-3);
    }
    .state {
      display: grid;
      gap: var(--quader-space-2);
    }
    .state .hint {
      margin: 0;
    }
  `,
})
export class PackageReindexPanel {
  private readonly api = inject(IndexStateApi);
  private readonly confirm = inject(Confirm);
  private readonly notifier = inject(Notifier);

  /** The format of the repository, which names the words of what its reader keeps. */
  readonly format = input.required<ReindexFormat>();
  /** The qualified name `<project>/<key>` of the repository. */
  readonly key = input.required<string>();
  /** The page's read of the newest reindex (`reindexRead`). */
  readonly reindex = input.required<ReindexRead>();

  protected readonly requesting = signal(false);
  /** The job this page requested; one its request met running was started elsewhere. */
  protected readonly requested = signal<string | null>(null);
  protected readonly actionFailure = signal<ApiError | null>(null);

  protected readonly running = computed(() => this.reindex().running());
  /** The reindex the panel shows: one that waits or runs, or one that ended after this page saw it waiting or running. */
  protected readonly shown = computed(() => {
    const j = this.reindex().latest();
    return j && (this.running() || j.id === this.reindex().watched()) ? j : null;
  });
  /** What a finished reindex did, in the format's words; null while none is shown or its result carries none of its counts. */
  protected readonly outcome = computed<readonly OutcomeLine[] | null>(() => {
    const j = this.shown();
    if (j?.state !== 'succeeded') return null;
    return this.format() === 'npm' ? npmOutcome(j.result) : nugetOutcome(j.result);
  });

  protected readonly progressLabel = $localize`:@@reindex.progress:Reading the packages again`;

  constructor() {
    // The reindex's confirmation, opened for the assistant as by its button (R-AGENT-011).
    inject(AgentForms).registerOpener(
      'reindexRepository',
      () => (this.running() ? 'A reindex of the repository runs already.' : void this.request()),
      inject(DestroyRef),
    );
  }

  protected async request(): Promise<void> {
    if (this.requesting() || this.running()) return;
    const answer = await this.confirm.ask({
      agentForm: 'reindexRepository',
      title: $localize`:@@reindex.confirm-title:Read all packages again`,
      lines: [
        this.format() === 'npm'
          ? $localize`:@@npm.reindex.confirm-line:Every stored tarball of this repository is read again as a publish reads it, and what Quader keeps of each version is rewritten where it now reads differently. Clients are served throughout; the stored tarballs are not changed.`
          : $localize`:@@nuget.reindex.confirm-line:Every stored package of this repository is read again as a push reads it, and what Quader keeps of it is rewritten where it now reads differently. Clients are served throughout; the stored files are not changed.`,
      ],
      confirmLabel: $localize`:@@reindex.confirm:Read again`,
    });
    if (!answer) return;
    this.requesting.set(true);
    this.actionFailure.set(null);
    try {
      const job = await this.api.reindex(this.key(), newIdempotencyKey());
      this.requested.set(job.id);
      this.notifier.status($localize`:@@reindex.requested:Reading the packages again was requested.`);
      await this.reindex().follow(job.id);
    } catch (e) {
      const error = asApiError(e);
      const met = error.code === 'reindex_running' ? (error.problem?.['job'] as JobReference | undefined) : undefined;
      if (met) await this.reindex().follow(met.id);
      else this.actionFailure.set(error);
    } finally {
      this.requesting.set(false);
    }
  }
}

/** An npm reindex's outcome (R-NPM-035): its counts, then each kind of version left as stored, named. */
function npmOutcome(result: unknown): OutcomeLine[] | null {
  const o = npmReindexResultOf(result);
  if (!o) return null;
  const lines: OutcomeLine[] = [
    {
      kind: 'counts',
      text: $localize`:@@npm.reindex.outcome:Packages read: ${o.packages}:packages:, versions read: ${o.versions}:versions:, packages rewritten: ${o.rewritten}:rewritten:.`,
    },
  ];
  if (o.damaged > 0) {
    lines.push({
      kind: 'damaged',
      text: $localize`:@@npm.reindex.outcome-damaged:Versions left as stored because their tarball no longer has its integrity: ${o.damaged}:damaged: (${namesOf(o.damagedVersions, o.damaged)}:names:).`,
    });
  }
  if (o.refused > 0) {
    lines.push({
      kind: 'refused',
      text: $localize`:@@npm.reindex.outcome-refused:Versions left as stored because the reader refuses them now: ${o.refused}:refused: (${namesOf(o.refusedVersions, o.refused)}:names:).`,
    });
  }
  return lines;
}

/** A NuGet reindex's outcome (R-NUGET-025): its counts in one line, the packages the reader refuses now among them. */
function nugetOutcome(result: unknown): OutcomeLine[] | null {
  const o = reindexResultOf(result);
  if (!o) return null;
  const text =
    o.refused > 0
      ? $localize`:@@nuget.reindex.outcome-refused:Packages read: ${o.read}:read:, rewritten: ${o.rewritten}:rewritten:, left as stored because the reader refuses them now: ${o.refused}:refused:.`
      : $localize`:@@nuget.reindex.outcome:Packages read: ${o.read}:read:, rewritten: ${o.rewritten}:rewritten:.`;
  return [{ kind: 'counts', text }];
}

/** The versions a result names, and an ellipsis where it counted more than it names. */
function namesOf(names: readonly string[], count: number): string {
  return names.join(', ') + (count > names.length ? ', …' : '');
}
