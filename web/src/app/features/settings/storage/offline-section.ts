import { Component, computed, effect, inject, resource, signal, untracked } from '@angular/core';
import { ApiError, isApiError } from '../../../api/problem';
import { ProxyOfflineApi } from '../../../api/proxy-offline-api';
import { LIVE_SLOW_MS, live, refreshResource } from '../../../core/live-refresh';
import { Notifier } from '../../../core/notifier';
import { SessionStore } from '../../../core/session-store';
import { TextField } from '../../../shared/access/fields';
import { Confirm } from '../../../shared/confirm-dialog';
import { ErrorNotice } from '../../../shared/error-notice';
import { failureOf, valueOf } from '../../../shared/paged-resource';
import { personName } from '../../../shared/person-name';
import { TimePipe } from '../../../shared/time-pipe';
import { Busy } from '../../../shared/ui/busy';
import { Checkbox } from '../../../shared/ui/checkbox';
import { Help } from '../../../shared/ui/help';
import { Loading } from '../../../shared/ui/loading';
import { AgentMark, lacks } from '../../../shared/agent-fill';
import { agentFill, flag, text } from '../../../shared/agent-fill-map';

/** The longest reason the server takes (repositories-and-proxy.md Q-REPO-577). */
export const MAX_REASON = 500;

/**
 * The section **Offline** of the storage settings (repositories-and-proxy.md R-REPO-031, api-and-ui.md R-UI-034): the global offline mode
 * of remote repositories. A status line says whether remote repositories fetch from their upstreams; the holder of `settings:write`
 * switches the runtime switch on or off with a reason, after a confirmation when it stops every remote. While the Helm configuration's
 * `proxy.global_offline` is on, the section says so and offers no switch: the configuration cannot be lifted here. The section reads the
 * switch again while it is seen (R-UI-213), so a switch another administrator or a script turned shows without a reload, and it saves
 * under the `ETag` it read (R-API-012): a change made meanwhile answers 412 and is shown instead of being overwritten.
 */
@Component({
  selector: 'quader-storage-offline',
  imports: [AgentMark, Busy, Checkbox, ErrorNotice, Help, Loading, TextField, TimePipe],
  styleUrls: ['../../../shared/access/access.scss'],
  styles: `
    quader-checkbox {
      margin-block-end: var(--quader-space-3);
    }
  `,
  template: `
    <div class="settings">
      <section class="open-section" aria-labelledby="offline-heading">
        <h2 id="offline-heading" tabindex="-1"
          ><span class="help-anchor" i18n="@@storage.offline.heading">Offline</span><quader-help [text]="help" [about]="heading"
        /></h2>
        @if (failure(); as f) {
          <quader-error-notice [error]="f" (retry)="failure.retry()" />
        } @else if (state(); as s) {
          <p data-testid="offline-status">
            @if (s.fromConfiguration) {
              <span class="warn"
                ><span class="material-icons" aria-hidden="true">cloud_off</span
                ><ng-container i18n="@@storage.offline.status.config">On, by the Helm configuration</ng-container></span
              >&ngsp;<ng-container i18n="@@storage.offline.status.config-text">No remote repository contacts its upstream. The Helm configuration sets proxy.global_offline, so it cannot be switched off here.</ng-container>
            } @else if (s.enabled) {
              <span class="warn"
                ><span class="material-icons" aria-hidden="true">cloud_off</span
                ><ng-container i18n="@@storage.offline.status.on">On</ng-container></span
              >&ngsp;<ng-container i18n="@@storage.offline.status.on-text">No remote repository contacts its upstream: what is cached is served, everything else is not found.</ng-container>
            } @else {
              <span class="badge"
                ><span class="material-icons" aria-hidden="true">cloud_done</span
                ><ng-container i18n="@@storage.offline.status.off">Off</ng-container></span
              >&ngsp;<ng-container i18n="@@storage.offline.status.off-text">Remote repositories fetch from their upstreams.</ng-container>
            }
          </p>
          @if (s.enabled) {
            <p class="muted" data-testid="offline-changed">
              <ng-container i18n="@@storage.offline.changed">Switched on {{ s.changedAt | time }} by {{ person(s.changedBy) }}.</ng-container>
            </p>
          }
          @if (canWrite() && !s.fromConfiguration) {
            <form data-agent-form="putProxyOffline" (submit)="save($event)" novalidate>
              @if (saveFailure(); as e) {
                @if (!reasonRefused()) {
                  <quader-error-notice [error]="e" />
                }
              }
              <quader-checkbox [checked]="enabled()" (checkedChange)="enabled.set($event)" data-testid="offline-enabled">
                <ng-container i18n="@@storage.offline.enabled">Stop every remote repository from contacting its upstream</ng-container>
              </quader-checkbox>
              <quader-agent-mark [on]="marks.has('enabled')" />
              <quader-text-field
                [label]="reasonLabel"
                [hint]="reasonHint"
                width="full"
                name="offline-reason"
                [value]="reason()"
                (valueChange)="reason.set($event)"
                [error]="localReason()"
                [refusal]="saveFailure()"
                pointer="/reason"
              />
              <quader-agent-mark [on]="marks.has('reason')" />
              <div class="row-actions">
                <button class="btn btn-confirm" type="submit" [disabled]="busy() || !dirty()" [quaderBusy]="busy()">
                  <ng-container i18n="@@storage.offline.save">Save changes</ng-container>
                  <span class="visually-hidden" i18n="@@storage.offline.save-for"> (offline)</span>
                </button>
              </div>
            </form>
          } @else if (s.reason) {
            <dl class="facts" data-testid="offline-reason">
              <dt i18n="@@storage.offline.reason">Reason</dt>
              <dd>{{ s.reason }}</dd>
            </dl>
          }
        } @else {
          <quader-loading i18n="@@storage.offline.loading">Loading the offline mode.</quader-loading>
        }
      </section>
    </div>
  `,
})
export class OfflineSection {
  private readonly api = inject(ProxyOfflineApi);
  private readonly session = inject(SessionStore);
  private readonly notifier = inject(Notifier);
  private readonly confirm = inject(Confirm);

  protected readonly heading = $localize`:@@storage.offline.heading:Offline`;
  protected readonly help = $localize`:@@storage.offline.help:The emergency stop for an upstream incident: remote repositories serve only what they have cached and fetch nothing. Every replica follows within seconds. A repository can also be set offline on its own.`;
  protected readonly reasonLabel = $localize`:@@storage.offline.reason:Reason`;
  protected readonly reasonHint = $localize`:@@storage.offline.reason-hint:Shown here and in the audit log, for example the incident it answers.`;

  protected readonly read = resource({ loader: () => this.api.get() });
  protected readonly loaded = computed(() => valueOf(this.read));
  protected readonly state = computed(() => this.loaded()?.state);
  protected readonly failure = failureOf(this.read);
  protected readonly canWrite = computed(() => this.session.has('settings:write'));

  protected readonly enabled = signal(false);
  protected readonly reason = signal('');
  protected readonly busy = signal(false);
  protected readonly saveFailure = signal<ApiError | null>(null);
  protected readonly dirty = computed(() => {
    const s = this.state();
    return !!s && (this.enabled() !== s.enabled || this.reason().trim() !== s.reason);
  });
  /** The save refused the reason: its problem stands at the field (by its pointer, until the reason changes), so no notice beside it. */
  protected readonly reasonRefused = computed(() => this.saveFailure()?.refusedFields.has('/reason') ?? false);
  protected readonly localReason = computed(() =>
    this.reason().trim().length > MAX_REASON ? $localize`:@@storage.offline.reason-long:Enter at most 500\u00a0characters.` : null,
  );

  /** The switch and its reason, which the assistant fills where the section offers them (R-AGENT-011); the user saves. */
  private readonly offeredHere = (): string | null => {
    if (!this.canWrite()) return lacks('settings:write');
    if (this.state()?.fromConfiguration) return 'The Helm configuration sets proxy.global_offline, so the page does not offer the switch.';
    return this.state() ? null : 'The section has not read the offline mode yet.';
  };
  protected readonly marks = agentFill(
    'putProxyOffline',
    { enabled: flag(this.enabled), reason: text(this.reason, { max: MAX_REASON }) },
    { closed: this.offeredHere },
  );

  constructor() {
    // The fields take the stored values when they change: a read that brings the same values leaves what the administrator is typing.
    let shown: string | null = null;
    effect(() => {
      const s = this.state();
      if (!s || `${s.enabled}/${s.reason}` === shown) return;
      shown = `${s.enabled}/${s.reason}`;
      untracked(() => {
        this.enabled.set(s.enabled);
        this.reason.set(s.reason);
      });
    });
    live({ reload: () => refreshResource(this.read, () => this.api.get()), every: () => LIVE_SLOW_MS });
  }

  protected person(ref: string | null | undefined): string {
    return personName(ref);
  }

  protected async save(event: Event): Promise<void> {
    event.preventDefault();
    const loaded = this.loaded();
    if (!loaded || this.localReason()) return;
    const enabled = this.enabled();
    if (enabled && !loaded.state.enabled && !(await this.confirmSwitchOn())) return;
    this.busy.set(true);
    try {
      const next = await this.api.put({ enabled, reason: this.reason().trim() }, loaded.etag);
      this.read.set(next);
      this.saveFailure.set(null);
      this.marks.clear();
      this.notifier.status(
        next.state.enabled
          ? $localize`:@@storage.offline.saved-on:Remote repositories are offline.`
          : $localize`:@@storage.offline.saved-off:Remote repositories fetch from their upstreams again.`,
      );
    } catch (e) {
      if (!isApiError(e)) throw e;
      this.saveFailure.set(e);
      // A change made meanwhile (412) or the configuration (409) is shown as it stands now, never overwritten.
      if (e.status === 412 || e.status === 409) void refreshResource(this.read, () => this.api.get()).catch(() => undefined);
    } finally {
      this.busy.set(false);
    }
  }

  private async confirmSwitchOn(): Promise<boolean> {
    const answer = await this.confirm.ask({
      agentForm: 'putProxyOffline',
      title: $localize`:@@storage.offline.confirm-title:Stop every remote repository?`,
      lines: [
        $localize`:@@storage.offline.confirm-1:Every remote repository stops fetching from its upstream: clients get what is cached, and everything else is not found until you switch this off again.`,
        $localize`:@@storage.offline.confirm-2:Every replica follows within seconds. Local repositories and what the remote repositories have cached stay available.`,
      ],
      confirmLabel: $localize`:@@storage.offline.confirm:Stop remote repositories`,
    });
    return answer !== null;
  }
}
