import { DecimalPipe } from '@angular/common';
import { Component, DestroyRef, computed, inject, input, output, signal } from '@angular/core';
import { RouterLink } from '@angular/router';
import { AuthSettingsApi, AuthSettingsScim, AuthSettingsStatus, ScimTokenIssued } from '../../api/auth-settings-api';
import { ApiError } from '../../api/problem';
import { docHref } from '../../core/help-topics';
import { Notifier } from '../../core/notifier';
import { Confirm } from '../../shared/confirm-dialog';
import { CopyButton } from '../../shared/copy-button';
import { ErrorNotice } from '../../shared/error-notice';
import { asApiError } from '../../shared/paged-resource';
import { TokenSecret } from '../../shared/access/token-secret';
import { Busy } from '../../shared/ui/busy';
import { Disclosure } from '../../shared/ui/disclosure';
import { Setting } from '../../shared/ui/setting';
import { TimeAgo } from '../../shared/ui/time-ago';
import { Unavailable } from '../../shared/ui/unavailable';
import { AgentForms, lacks, openWhen } from '../../shared/agent-fill';

/**
 * The section **SCIM provisioning** of the authentication settings (R-UI-031, R-AUTH-039, Q-UI-1800): while `auth.scim.enabled` is off,
 * that one fact and the manual's way to switch it on; while it is on, the base URL the identity provider calls with **Copy**, the
 * connector's token, the login provider and the link rule of the Helm configuration (read-only, marked so), the provider's last request
 * and the users and groups SCIM provisioned, each count a link to its list filtered by the origin `scim`.
 *
 * The token (Q-UI-1801): one the Helm configuration declares is named so, with its Secret, and **Issue new token** stays offered but
 * unavailable with the key as its reason (R-UI-270); otherwise **Issue token**, or **Issue new token** after a question, since the new
 * token replaces the live one at once. The value comes back once and is shown once (`<quader-token-secret>`, R-UI-043): it lives in this
 * section's signal until **I have copied it** or the page goes, never in storage, a draft or the address.
 */
@Component({
  selector: 'quader-scim-section',
  imports: [Busy, CopyButton, DecimalPipe, Disclosure, ErrorNotice, RouterLink, Setting, TimeAgo, TokenSecret, Unavailable],
  templateUrl: './scim-section.html',
  styleUrl: '../../shared/access/access.scss',
  styles: `
    .endpoint-line {
      display: inline-flex;
      align-items: flex-start;
      gap: var(--quader-space-1);
      max-inline-size: 100%;
    }
    .endpoint {
      min-inline-size: 0;
      overflow-wrap: anywhere;
    }
    .endpoint-line quader-copy-button {
      flex: none;
    }
    /* The token's facts under its name: muted and smaller, as a row's second line (Q-UI-959). */
    .secondary {
      color: var(--quader-text-muted);
      font-size: var(--quader-text-muted-size);
    }
    .token-act {
      margin-block-start: var(--quader-space-2);
    }
    .helm {
      margin-inline-start: var(--quader-space-2);
    }
  `,
})
export class ScimSection {
  private readonly api = inject(AuthSettingsApi);
  private readonly confirmer = inject(Confirm);
  private readonly notifier = inject(Notifier);

  /** SCIM's part of the status the page read last. */
  readonly scim = input.required<AuthSettingsScim>();
  /** The identity providers of the status: the login provider is named by its display name. */
  readonly providers = input<AuthSettingsStatus['providers']>([]);
  /** Whether the viewer holds `settings:write`, which the issue needs. */
  readonly canWrite = input(false);
  /** A token was issued: the page reads its status again at once. */
  readonly changed = output<void>();

  protected readonly docHref = docHref;
  protected readonly open = signal(false);
  protected readonly busy = signal(false);
  protected readonly error = signal<ApiError | null>(null);
  /** The value of the token just issued, shown once; nothing else holds it. */
  protected readonly secret = signal<ScimTokenIssued | null>(null);

  protected readonly help = $localize`:@@scim.help:The identity provider creates, renames, disables and deletes users through SCIM, and fills the groups it creates.`;
  protected readonly endpointName = $localize`:@@scim.endpoint:Base URL`;
  protected readonly endpointHelp = $localize`:@@scim.endpoint-help:Give this address to the identity provider as its SCIM base URL (Entra ID calls it the tenant URL).`;
  protected readonly copyEndpoint = $localize`:@@scim.endpoint-copy:Copy the base URL`;
  protected readonly tokenName = $localize`:@@scim.token:Token`;
  protected readonly tokenHelp = $localize`:@@scim.token-help:The identity provider sends it as its bearer token. It reaches users and groups and nothing else.`;
  protected readonly providerName = $localize`:@@scim.login-provider:Login provider`;
  protected readonly providerHelp = $localize`:@@scim.login-provider-help:A user SCIM creates signs in through this provider; the first sign-in links the account.`;
  protected readonly linkName = $localize`:@@scim.link-by:Link rule`;
  protected readonly linkHelp = $localize`:@@scim.link-by-help:How the first sign-in finds its SCIM user: by the username, or by a claim that equals the user's externalId.`;
  protected readonly lastName = $localize`:@@scim.last-request:Last request`;
  protected readonly lastHelp = $localize`:@@scim.last-request-help:When the identity provider last called with the token; recorded at most once every few minutes.`;
  protected readonly countsName = $localize`:@@scim.provisioned:Provisioned`;
  protected readonly countsHelp = $localize`:@@scim.provisioned-help:The users and groups of origin SCIM.`;
  protected readonly declaredReason = $localize`:@@scim.token-declared-reason:Set in scim.token.existingSecret of the Helm configuration: put a new value into its Secret and roll out.`;
  protected readonly secretNote = $localize`:@@scim.secret-note:The SCIM connector's token: enter it in the identity provider as its secret token.`;

  /** The note beside the heading: the switch of the Helm configuration in one word. */
  protected readonly note = computed(() =>
    this.scim().enabled ? $localize`:@@scim.on:On` : $localize`:@@scim.off:Off`,
  );
  /** The login provider by its display name where the status lists it. */
  protected readonly provider = computed(() => this.providers().find((p) => p.id === this.scim().loginProvider) ?? null);

  constructor() {
    const destroyed = inject(DestroyRef);
    destroyed.onDestroy(() => this.secret.set(null));
    // **Issue new token** asks first, and that question opens for the assistant (R-AGENT-011); the first token is issued by its button
    // at once, without a question, so the assistant does not press it.
    inject(AgentForms).registerOpener(
      'issueScimToken',
      openWhen(
        () => this.issue(),
        () => {
          const token = this.scim().token;
          if (!this.canWrite()) return lacks('settings:write');
          if (!token) return 'No token exists yet: Issue token issues one at once, without a question, so the user presses it.';
          return token.declared ? 'The Helm configuration sets the token (scim.token.existingSecret): it is replaced in its Secret.' : null;
        },
      ),
      destroyed,
    );
  }

  protected linkLabel(linkBy: AuthSettingsScim['linkBy']): string {
    return linkBy === 'external_id_claim'
      ? $localize`:@@scim.link-by.claim:A claim equals the externalId`
      : $localize`:@@scim.link-by.username:The username`;
  }

  /** **Issue token**, or **Issue new token** after its question: the new token replaces the live one at once. */
  protected async issue(): Promise<void> {
    if (this.scim().token) {
      const answer = await this.confirmer.ask({
        agentForm: 'issueScimToken',
        title: $localize`:@@scim.replace-title:Issue a new SCIM token?`,
        lines: [
          $localize`:@@scim.replace-text:The current token stops working at once: provisioning fails until the identity provider has the new one.`,
        ],
        confirmLabel: $localize`:@@scim.replace-confirm:Issue new token`,
      });
      if (answer === null) return;
    }
    this.busy.set(true);
    this.error.set(null);
    try {
      this.secret.set(await this.api.issueScimToken());
      this.notifier.status($localize`:@@scim.issued:SCIM token issued.`);
      this.changed.emit();
    } catch (e) {
      this.error.set(asApiError(e));
    } finally {
      this.busy.set(false);
    }
  }
}
