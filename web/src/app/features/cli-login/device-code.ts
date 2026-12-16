import { Component, computed, effect, inject, input, signal, untracked } from '@angular/core';
import { Router } from '@angular/router';
import { CliLoginApi } from '../../api/cli-login-api';
import { ApiError } from '../../api/problem';
import { SessionStore } from '../../core/session-store';
import { TextField } from '../../shared/access/fields';
import { ErrorNotice } from '../../shared/error-notice';
import { asApiError } from '../../shared/paged-resource';
import { Busy } from '../../shared/ui/busy';
import { PageHeader } from '../../shared/ui/page-header';
import { AgentMark } from '../../shared/agent-fill';
import { agentFill, text } from '../../shared/agent-fill-map';
import { guarded } from '../../shared/agent-fill-fields';

/** Why the local administrator's page takes no code (Q-UI-1794), as the refusal of a fill reads it. */
const BREAK_GLASS_FILL = 'no value from the local administrator, who holds no tokens and so approves no command-line login: the user signs in with their own account';

/**
 * The device page of the device grant (R-UI-004, R-AUTH-036): `/device`, the `verification_uri` a command-line tool prints, and with
 * `?code=` its `verification_uri_complete`. The person types the code the tool shows, or finds it filled in from the address and compares
 * it with the terminal, and **Continue** finds the login (`POST /api/v1/auth/device/verify`, Q-AUTH-642): the page then becomes the
 * approval page of the public ID the verification issued (`/cli-login/{publicId}`, Q-UI-1790), which shows the code once more beside
 * what the tool asks for. A filled-in code is not sent by itself (Q-UI-1791): a wrong one counts against the person's five. A wrong code
 * is the sentence under the field and the answer's facts; at the limit the 429 says until when (R-UI-216). The local administrator, who
 * holds no tokens, gets the reason instead of the field (Q-UI-1794).
 */
@Component({
  selector: 'quader-device-code',
  imports: [AgentMark, Busy, ErrorNotice, PageHeader, TextField],
  template: `
    <quader-page-header
      heading="Sign in a command-line tool"
      i18n-heading="@@device.heading"
      description="Enter the code your command-line tool shows. You see what it asks for before you approve."
      i18n-description="@@device.description"
    />
    <div class="column">
      @if (breakGlass()) {
        <div class="banner-warning" role="note" data-testid="device-break-glass">
          <span class="material-icons inline warn" aria-hidden="true">warning</span>
          <p i18n="@@cli-login.break-glass">
            The local administrator holds no tokens, so it can neither approve nor deny a command-line login. Sign in with your own
            account.
          </p>
        </div>
      } @else {
        <form data-agent-form="verifyDeviceCode" class="code-form" (submit)="$event.preventDefault(); verify()" novalidate>
          <quader-text-field
            label="Code"
            i18n-label="@@device.code"
            name="code"
            width="duration"
            autocomplete="one-time-code"
            [(value)]="typed"
            [required]="true"
            [error]="codeError()"
            hint="As the tool shows it, for example WDJB-MJHT."
            i18n-hint="@@device.code.hint"
          />
          <quader-agent-mark [on]="marks.has('userCode')" />
          <button class="btn btn-confirm" type="submit" [disabled]="busy()" [quaderBusy]="busy()" i18n="@@device.continue">Continue</button>
        </form>
        @if (error(); as e) {
          <quader-error-notice [error]="e" />
        }
      }
    </div>
  `,
  styleUrl: './cli-login.scss',
})
export class DeviceCodePage {
  /** The query parameter `code` of `verification_uri_complete`, filled into the field. */
  readonly code = input<string | undefined>(undefined);

  private readonly api = inject(CliLoginApi);
  private readonly router = inject(Router);
  private readonly session = inject(SessionStore);

  protected readonly typed = signal('');
  protected readonly busy = signal(false);
  protected readonly error = signal<ApiError | null>(null);
  /** The code the last 404 answered: its sentence stands until the field holds another code. */
  private readonly wrongCode = signal<string | null>(null);
  protected readonly breakGlass = computed(() => this.session.whoami()?.principal.kind === 'break_glass');
  /** The sentence under the field: an empty field, or a code no login waits for (404). */
  protected readonly codeError = computed(() => {
    if (this.typed().trim() === '') return $localize`:@@device.code.empty:Enter the code the tool shows.`;
    return this.wrongCode() === this.typed().trim()
      ? $localize`:@@device.code.wrong:No login waits for this code. Compare it with the terminal, or start the login again if it expired.`
      : null;
  });

  /** The assistant's fill of the code (R-AGENT-011); the person compares it with the terminal and presses Continue. */
  protected readonly marks = agentFill(
    'verifyDeviceCode',
    { userCode: guarded(text(this.typed, { max: 64 }), () => (this.breakGlass() ? BREAK_GLASS_FILL : null)) },
    { values: () => ({ userCode: this.typed().trim() }) },
  );

  constructor() {
    effect(() => {
      const given = this.code();
      untracked(() => {
        if (given) this.typed.set(given);
      });
    });
  }

  protected async verify(): Promise<void> {
    const typed = this.typed().trim();
    if (typed === '' || this.busy()) return;
    this.busy.set(true);
    this.error.set(null);
    try {
      const login = await this.api.verify(typed);
      // The approval page of the login: a reload and the return from a sign-in again land on it, not on an empty field (Q-UI-1790).
      await this.router.navigate(['/cli-login', login.publicId], { replaceUrl: true });
    } catch (e) {
      const err = asApiError(e);
      this.error.set(err);
      this.wrongCode.set(err.status === 404 ? typed : null);
    } finally {
      this.busy.set(false);
    }
  }
}
