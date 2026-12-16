import { TimePipe } from '../../shared/time-pipe';
import { Component, DestroyRef, inject, signal } from '@angular/core';
import { AgentForms } from '../../shared/agent-fill';
import { ApiError } from '../../api/problem';
import { SessionsApi, UserSession } from '../../api/sessions-api';
import { Notifier } from '../../core/notifier';
import { Confirm } from '../../shared/confirm-dialog';
import { asApiError } from '../../shared/paged-resource';
import { ErrorNotice } from '../../shared/error-notice';
import { PageHeader } from '../../shared/ui/page-header';
import { DataTable, TableColumn } from '../../shared/ui/data-table';
import { Busy } from '../../shared/ui/busy';

/**
 * The caller's browser sessions (R-UI-029, R-AUTH-017): created, last seen, address, user agent
 * and "this session"; end one, or end all others. The current session is not offered for ending:
 * that is signing out.
 */
@Component({
  selector: 'quader-profile-sessions',
  imports: [Busy, TimePipe, DataTable, ErrorNotice, PageHeader],
  template: `
    <quader-page-header [heading]="heading">
      @if (others() > 0) {
        <button quaderBusy actions class="btn btn-confirm" type="button" (click)="endOthers()" i18n="@@profile.sessions.end-others">
          End all other sessions
        </button>
      }
    </quader-page-header>

    @if (error(); as e) {
      <quader-error-notice [error]="e" (retry)="load()" />
    }
    <!-- The shared data table: a column budget, the browser's long user agent wrapping in its cell, and stacked rows where
         the columns do not fit, so the page never scrolls sideways (R-UI-029, at 390 px it did by about 230 px). -->
    @if (loaded() || !error()) {
      <quader-data-table [caption]="caption" [columns]="columns" [loaded]="loaded()" [loading]="!loaded()" loadingText="Loading the sessions." i18n-loadingText="@@sessions.loading" [empty]="sessions().length === 0">
        @for (s of sessions(); track s.id) {
          <tr>
            <th scope="row">
              <time [attr.datetime]="s.createdAt">{{ s.createdAt | time }}</time>
              @if (s.current) {
                <span class="badge this-session"><span class="material-icons" aria-hidden="true">computer</span><ng-container i18n="@@profile.sessions.this">This session</ng-container></span>
              }
            </th>
            <td><time [attr.datetime]="s.lastSeenAt">{{ s.lastSeenAt | time }}</time></td>
            <td translate="no">{{ s.createdAddr ?? '' }}</td>
            <td translate="no" class="wrap agent">{{ s.userAgent ?? '' }}</td>
            <td translate="no">{{ s.providerId ?? s.authMethod }}</td>
            <td class="actions">
              @if (!s.current) {
                <button quaderBusy class="btn btn-tertiary" type="button" (click)="end(s)">
                  <ng-container i18n="@@profile.sessions.end">End</ng-container>
                  <span class="visually-hidden"> {{ s.createdAt | time }}</span>
                </button>
              }
            </td>
          </tr>
        }
      </quader-data-table>
    }
  `,
  styleUrl: '../../shared/access/access.scss',
  styles: `
    .agent {
      overflow-wrap: anywhere;
    }
    /* A date and its time are one value that never breaks (Q-UI-1064): in two lines, "Nov 24, 2026, 9:24:50 AM" made the column of
       11 rem cramped by 1 px, and by the clock's hour it did or did not (2026-11-24). */
    th time {
      white-space: nowrap;
    }
    /* The mark of the session in use stands under its time, at every width: beside it, it fitted the column at some widths and
       wrapped under it at others (the check cramped, Q-UI-1060). */
    .this-session {
      display: flex;
      inline-size: fit-content;
      margin-block-start: var(--quader-space-1);
    }
  `,
})
export class ProfileSessions {
  protected readonly caption = $localize`:@@profile.sessions.caption:Your browser sessions`;
  protected readonly columns: readonly TableColumn[] = [
    { id: 'created', label: $localize`:@@profile.sessions.created:Created`, width: '11rem' },
    { id: 'lastSeen', label: $localize`:@@profile.sessions.last-seen:Last seen`, width: '11rem' },
    { id: 'address', label: $localize`:@@profile.sessions.address:Address`, width: '7rem' },
    // The least width holds a word of a user agent up to 16 characters ("Safari/537.36"): a narrower column broke it inside itself,
    // by the width the times beside it happened to take (the runner's layout check, 2026-11-26); below the budget the rows stack.
    { id: 'agent', label: $localize`:@@profile.sessions.agent:Browser`, width: '10rem' },
    { id: 'method', label: $localize`:@@profile.sessions.method:Sign-in`, width: '5rem' },
    { id: 'actions', label: $localize`:@@profile.sessions.actions:Actions`, hideLabel: true, width: '4rem' },
  ];
  protected readonly heading = $localize`:@@profile.sessions.heading:Sessions`;
  private readonly api = inject(SessionsApi);
  private readonly confirmer = inject(Confirm);
  private readonly notifier = inject(Notifier);

  protected readonly sessions = signal<readonly UserSession[]>([]);
  protected readonly loaded = signal(false);
  protected readonly error = signal<ApiError | null>(null);

  constructor() {
    void this.load();
    // Ending the other sessions, opened for the assistant as by the header's button (R-AGENT-011).
    inject(AgentForms).registerOpener(
      'endOwnSessions',
      () => (this.others() > 0 ? void this.endOthers() : 'The user has no other session.'),
      inject(DestroyRef),
    );
  }

  protected others(): number {
    return this.sessions().filter((s) => !s.current).length;
  }

  protected async load(): Promise<void> {
    try {
      this.sessions.set(await this.api.own());
      this.error.set(null);
      this.loaded.set(true);
    } catch (e) {
      this.error.set(asApiError(e));
    }
  }

  protected async end(session: UserSession): Promise<void> {
    await this.act(
      () => this.api.endOwn(session.id),
      $localize`:@@profile.sessions.ended:Session ended.`,
    );
  }

  protected async endOthers(): Promise<void> {
    const answer = await this.confirmer.ask({
      agentForm: 'endOwnSessions',
      title: $localize`:@@profile.sessions.end-others-title:End all other sessions?`,
      lines: [$localize`:@@profile.sessions.end-others-text:Every other browser is signed out at once. This session stays.`],
      confirmLabel: $localize`:@@profile.sessions.end-others-confirm:End other sessions`,
    });
    if (answer === null) return;
    await this.act(
      () => this.api.endOwnAll(true),
      $localize`:@@profile.sessions.ended-others:Other sessions ended.`,
    );
  }

  private async act(run: () => Promise<void>, done: string): Promise<void> {
    this.error.set(null);
    try {
      await run();
      this.notifier.status(done);
      await this.load();
    } catch (e) {
      this.error.set(asApiError(e));
    }
  }
}
