import { Component, LOCALE_ID, computed, inject, signal } from '@angular/core';
import { DIALOG_DATA, DialogClose, DialogRef, DialogTitle } from '../../shared/ui/dialog';
import { newIdempotencyKey } from '../../api/client';
import { ApiError } from '../../api/problem';
import { AuthSettingsApi } from '../../api/auth-settings-api';
import { Bastion, BASTION_NAME_PATTERN, BastionsApi, BastionTokenCreated, NewBastionToken } from '../../api/bastions-api';
import { Notifier } from '../../core/notifier';
import { DraftStore } from '../../shared/drafts';
import { TextField } from '../../shared/access/fields';
import { formatDuration, fromDays, toDays } from '../../shared/access/duration';
import { fieldErrorAt } from '../../shared/field-errors';
import { ErrorNotice } from '../../shared/error-notice';
import { asApiError } from '../../shared/paged-resource';
import { Busy } from '../../shared/ui/busy';
import { Loading } from '../../shared/ui/loading';
import { AgentMark } from '../../shared/agent-fill';
import { agentFill } from '../../shared/agent-fill-map';

/**
 * "New Bastion" (R-BAS-007, R-BAS-004). The idempotency key lives as long as the dialog (R-UI-042).
 * The name rule is shown while typing; the server decides.
 */
@Component({
  selector: 'quader-bastion-create-dialog',
  imports: [AgentMark, Busy, DialogTitle, DialogClose, ErrorNotice, TextField],
  template: `
    <h2 quaderDialogTitle data-agent-form="createBastion" i18n="@@bastion-create.title">New Bastion</h2>
    <form data-agent-form="createBastion" (submit)="submit($event)" novalidate>
      <div class="dialog-body">
        @if (error(); as e) {
          <quader-error-notice [error]="e" />
        }
        <quader-text-field
          width="name"
          i18n-label="@@bastion-create.name"
          label="Name"
          name="name"
          [(value)]="name"
          [required]="true"
          [error]="nameError()"
          [hint]="nameHint"
        />
        <quader-agent-mark [on]="marks.has('name')" />
        <quader-text-field
          width="name"
          i18n-label="@@bastion-create.description"
          label="Description"
          name="description"
          [(value)]="description"
          [error]="fieldError('/description')"
        />
        <quader-agent-mark [on]="marks.has('description')" />
      </div>
      <div class="dialog-actions">
        <button class="btn btn-tertiary" type="button" quaderDialogClose i18n="@@bastion-create.cancel">Cancel</button>
        <button class="btn btn-confirm" type="submit" [disabled]="busy()" [quaderBusy]="busy()" i18n="@@bastion-create.submit">Create Bastion</button>
      </div>
    </form>
  `,
  styleUrl: '../../shared/access/access.scss',
})
export class BastionCreateDialog {
  private readonly api = inject(BastionsApi);
  private readonly ref = inject<DialogRef<Bastion, BastionCreateDialog>>(DialogRef);
  private readonly notifier = inject(Notifier);
  private readonly key = newIdempotencyKey();

  protected readonly nameHint = $localize`:@@bastion-create.name-hint:Lower-case letters, digits and -, starting with a letter, one to 20\u00a0characters. It cannot be changed later.`;
  protected readonly name = signal('');
  protected readonly description = signal('');
  protected readonly busy = signal(false);
  protected readonly error = signal<ApiError | null>(null);
  /** The assistant's fill (R-AGENT-011) and the fields it set (R-AGENT-014); nothing is submitted. */
  protected readonly marks = agentFill(
    'createBastion',
    { name: this.name, description: this.description },
    {
      values: () => ({ name: this.name().trim(), description: this.description().trim() }),
      missing: (m) => (m === 'egress' ? "The addresses the Bastion connects from are set on its card once it is created." : `The dialog has no field for ${m}.`),
    },
  );

  protected nameError(): string | null {
    const typed = this.name().trim();
    if (typed !== '' && !BASTION_NAME_PATTERN.test(typed)) {
      return $localize`:@@bastion-create.name-invalid:The name must start with a lower-case letter and hold lower-case letters, digits and - only, at most 20\u00a0characters.`;
    }
    return fieldErrorAt(this.error(), '/name');
  }

  protected fieldError(pointer: string): string | null {
    return fieldErrorAt(this.error(), pointer);
  }

  protected async submit(event: Event): Promise<void> {
    event.preventDefault();
    if (this.busy()) return;
    this.busy.set(true);
    this.error.set(null);
    try {
      const created = await this.api.create({ name: this.name().trim(), description: this.description().trim() }, this.key);
      this.notifier.status($localize`:@@bastion-create.created:Bastion created. Issue a token for it next.`);
      this.ref.close(created);
    } catch (e) {
      this.error.set(asApiError(e));
    } finally {
      this.busy.set(false);
    }
  }
}

/**
 * The non-secret entries of the token dialog, kept across a re-authentication (R-API-007, R-UI-042): the
 * registration they are for, the description and the lifetime as typed. Never a token value (R-UI-043).
 */
export interface BastionTokenDraft {
  readonly bastion: string;
  readonly description: string;
  readonly days: string;
}

/**
 * What the token dialog is opened with: the registration the token is for, whether it rotates a token the registration has (Q-UI-1642:
 * **Rotate token**, a new token beside the old one) or issues its first, and a draft to fill it with.
 */
export interface BastionTokenDialogData {
  readonly name: string;
  readonly rotate?: boolean;
  readonly draft?: BastionTokenDraft;
}

/**
 * "Issue token" for one registration (R-BAS-004, R-BAS-006), or **Rotate token** once it has one (Q-UI-1642): the same request, worded
 * as a new token beside the old one for the overlap. The lifetime is a number of days that starts with the installation's default
 * (`auth.tokens.bst.default_ttl`) and is bounded by its maximum (Q-AUTH-691). The secret comes back to the card,
 * which shows it once (R-UI-043). A repeated request whose first answer was lost answers
 * `token_already_issued`: the token whose value was lost is revoked and the request is made again with a
 * new key, like the token screens do (R-UI-042). A session whose sign-in is not recent answers
 * `reauthentication_required` (R-API-007): the entries are kept as a draft of the route, and the screen
 * opens the dialog with them again after the sign-in, as the token screens do.
 */
@Component({
  selector: 'quader-bastion-token-dialog',
  imports: [AgentMark, Busy, DialogTitle, DialogClose, ErrorNotice, Loading, TextField],
  template: `
    @if (data.rotate) {
      <h2 quaderDialogTitle data-agent-form="createBastionToken" i18n="@@bastion.token.rotate-title">Rotate the token of <span translate="no">{{ data.name }}</span></h2>
    } @else {
      <h2 quaderDialogTitle data-agent-form="createBastionToken" i18n="@@bastion-token.title">Issue a token for the Bastion</h2>
    }
    <form data-agent-form="createBastionToken" (submit)="submit($event)" novalidate>
      <div class="dialog-body">
        @if (data.rotate) {
          <p i18n="@@bastion.token.rotate-text">
            The new token works beside the old one. Put it into the Bastion's Secret, and invalidate the old one once the new one shows a
            recent Last used.
          </p>
        } @else {
          <p class="subject" translate="no">{{ data.name }}</p>
          <p i18n="@@bastion-token.text">
            The token goes into the Secret of the Bastion's chart. It is shown once, when you create it.
          </p>
        }
        @if (error(); as e) {
          <quader-error-notice [error]="e" />
        }
        <quader-text-field
          width="name"
          i18n-label="@@bastion-token.description"
          label="Description"
          name="description"
          [(value)]="description"
          [error]="fieldError('/description')"
          [hint]="descriptionHint"
        />
        <quader-agent-mark [on]="marks.has('description')" />
        @if (readFailure(); as e) {
          <quader-error-notice [error]="e" (retry)="read()" />
        } @else if (maxSeconds() !== null) {
          <quader-text-field
            width="duration"
            i18n-label="@@bastion-token.days"
            label="Lifetime in days"
            name="days"
            type="number"
            [(value)]="days"
            [required]="true"
            [error]="daysError()"
            [hint]="daysHint()"
          />
          <quader-agent-mark [on]="marks.has('ttlSeconds')" />
        } @else {
          <quader-loading i18n="@@bastion-token.lifetime-loading">Reading the installation's token lifetime.</quader-loading>
        }
      </div>
      <div class="dialog-actions">
        <button class="btn btn-tertiary" type="button" quaderDialogClose i18n="@@bastion-token.cancel">Cancel</button>
        <button class="btn btn-confirm" type="submit" [disabled]="busy() || maxSeconds() === null" [quaderBusy]="busy()">
          @if (data.rotate) {
            <ng-container i18n="@@bastion.token.rotate">Rotate token</ng-container>
          } @else {
            <ng-container i18n="@@bastion-token.submit">Issue token</ng-container>
          }
        </button>
      </div>
    </form>
  `,
  styleUrl: '../../shared/access/access.scss',
})
export class BastionTokenDialog {
  protected readonly data = inject<BastionTokenDialogData>(DIALOG_DATA);
  private readonly api = inject(BastionsApi);
  private readonly settings = inject(AuthSettingsApi);
  private readonly locale = inject(LOCALE_ID);
  private readonly ref = inject<DialogRef<BastionTokenCreated, BastionTokenDialog>>(DialogRef);
  private readonly drafts = inject(DraftStore);
  private key = newIdempotencyKey();

  protected readonly descriptionHint = $localize`:@@bastion-token.description-hint:For the renewal: say which year or rollout the token is for.`;
  protected readonly description = signal(this.data.draft?.description ?? '');
  /** The draft's entry, else the installation's default once it is read (CLAUDE.md: a default is a value in the field). */
  protected readonly days = signal(this.data.draft?.days ?? '');
  /** `auth.tokens.bst.max_ttl` in seconds; null until the settings are read. */
  protected readonly maxSeconds = signal<number | null>(null);
  protected readonly readFailure = signal<ApiError | null>(null);
  protected readonly daysHint = computed(() => {
    const max = formatDuration(this.maxSeconds() ?? 0, this.locale);
    return $localize`:@@bastion-token.days-max-hint:At most ${max}:max:. A token always expires.`;
  });
  protected readonly busy = signal(false);
  protected readonly error = signal<ApiError | null>(null);
  private readonly localDaysError = signal<string | null>(null);
  /** The assistant's fill (R-AGENT-011): the lifetime in seconds as whole days within the installation's maximum; nothing is submitted. */
  protected readonly marks = agentFill(
    'createBastionToken',
    {
      description: this.description,
      ttlSeconds: {
        read: () => fromDays(this.days()),
        write: (v) => {
          const max = this.maxSeconds();
          if (max === null) return 'a lifetime once the dialog has read the installation\'s maximum';
          if (typeof v !== 'number' || !Number.isInteger(v) || v < 86_400 || v % 86_400 !== 0 || v > max) {
            return `a whole number of days in seconds (86400 a day), at most ${max}`;
          }
          this.days.set(toDays(v));
          return null;
        },
      },
    },
    { values: () => ({ description: this.description().trim(), ttlSeconds: fromDays(this.days()) }) },
  );

  constructor() {
    void this.read();
  }

  /**
   * Reads the lifetime of a Bastion token the installation configures (`status.bastionTokens` of the authentication settings, which
   * every holder of `endpoints:write` reads): its default fills the field, its maximum bounds it (Q-AUTH-691). A failure stays until
   * the read answers (R-UI-216).
   */
  protected async read(): Promise<void> {
    try {
      const lifetime = (await this.settings.load()).settings.status.bastionTokens;
      this.readFailure.set(null);
      if (this.days() === '') this.days.set(toDays(lifetime.defaultTTLSeconds));
      this.maxSeconds.set(lifetime.maxTTLSeconds);
    } catch (e) {
      this.readFailure.set(asApiError(e));
    }
  }

  protected daysError(): string | null {
    return this.localDaysError() ?? fieldErrorAt(this.error(), '/ttlSeconds');
  }

  protected fieldError(pointer: string): string | null {
    return fieldErrorAt(this.error(), pointer);
  }

  private request(): NewBastionToken | null {
    this.localDaysError.set(null);
    const seconds = fromDays(this.days());
    const max = this.maxSeconds() ?? Number.POSITIVE_INFINITY;
    if (!Number.isFinite(seconds) || seconds < 1) {
      this.localDaysError.set($localize`:@@bastion-token.days-invalid:Enter a number of days greater than zero.`);
      return null;
    }
    if (seconds > max) {
      this.localDaysError.set($localize`:@@bastion-token.days-above-max:Enter at most ${formatDuration(max, this.locale)}:max:.`);
      return null;
    }
    return { description: this.description().trim(), ttlSeconds: seconds };
  }

  protected async submit(event: Event): Promise<void> {
    event.preventDefault();
    const body = this.request();
    if (!body || this.busy()) return;
    this.busy.set(true);
    this.error.set(null);
    try {
      this.ref.close(await this.createOnce(body));
    } catch (e) {
      const error = asApiError(e);
      this.error.set(error);
      if (error.code === 'reauthentication_required') {
        this.drafts.keep({ bastion: this.data.name, description: this.description(), days: this.days() } satisfies BastionTokenDraft);
      }
    } finally {
      this.busy.set(false);
    }
  }

  private async createOnce(body: NewBastionToken): Promise<BastionTokenCreated> {
    try {
      return await this.api.createToken(this.data.name, body, this.key);
    } catch (e) {
      const lost = e instanceof ApiError && e.code === 'token_already_issued' ? e.problem?.['tokenId'] : null;
      if (typeof lost !== 'string') throw e;
      await this.api.invalidateToken(this.data.name, lost);
      this.key = newIdempotencyKey();
      return this.api.createToken(this.data.name, body, this.key);
    }
  }
}
