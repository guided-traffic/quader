import { Component, inject, signal } from '@angular/core';
import { DialogClose, DialogRef, DialogTitle } from '../../shared/ui/dialog';
import { newIdempotencyKey } from '../../api/client';
import { IdentityApi, NewUser, User } from '../../api/identity-api';
import { LoginApi } from '../../api/login-api';
import { ApiError } from '../../api/problem';
import { Notifier } from '../../core/notifier';
import { SelectField, SelectOption, TextField } from '../../shared/access/fields';
import { Checkbox } from '../../shared/ui/checkbox';
import { fieldErrorAt } from '../../shared/field-errors';
import { asApiError } from '../../shared/paged-resource';
import { ErrorNotice } from '../../shared/error-notice';
import { Busy } from '../../shared/ui/busy';
import { Disclosure } from '../../shared/ui/disclosure';
import { AgentMark } from '../../shared/agent-fill';
import { agentFill } from '../../shared/agent-fill-map';

/**
 * "New user" (R-UI-024, R-AUTH-016, Q-UI-573): creates the user's record in Quader before its first sign-in, so pre-provisions a user and optionally links the identity of a
 * configured provider; the first login at that provider completes the link. No password exists. The identity's subject, which links
 * it at once, is an expert's detail behind **More options** of a chosen provider (Q-AUTH-667): the plain path is the name and the
 * address, which a provider with a public issuer needs to link the first sign-in.
 * The idempotency key is generated when the dialog opens and kept until it closes (R-UI-042).
 */
@Component({
  selector: 'quader-user-create-dialog',
  imports: [AgentMark, Busy, DialogTitle, DialogClose, Checkbox, Disclosure, ErrorNotice, SelectField, TextField],
  template: `
    <h2 quaderDialogTitle data-agent-form="createUser" i18n="@@user-create.title">New user</h2>
    <form data-agent-form="createUser" (submit)="submit($event)" novalidate>
      <div class="dialog-body">
        @if (error(); as e) {
          <quader-error-notice [error]="e" />
        }
        <quader-text-field
          width="name"
          i18n-label="@@user-create.username"
          label="User name"
          name="username"
          [(value)]="username"
          [required]="true"
          [error]="fieldError('/username')"
          i18n-hint="@@user-create.username-hint"
          hint="Lower-case letters, digits and . _ @ + -"
        />
        <quader-agent-mark [on]="marks.has('username')" />
        <quader-text-field width="name" i18n-label="@@user-create.display-name" label="Display name" name="displayName" [(value)]="displayName" [error]="fieldError('/displayName')" />
        <quader-agent-mark [on]="marks.has('displayName')" />
        <quader-text-field width="name" i18n-label="@@user-create.email" label="Email" name="email" type="email" [(value)]="email" [error]="fieldError('/email')" />
        <quader-agent-mark [on]="marks.has('email')" />
        <quader-checkbox [checked]="external()" [help]="externalHelp" [about]="externalName" (checkedChange)="external.set($event)">
          <ng-container i18n="@@user-create.external">External user</ng-container>
        </quader-checkbox>
        <quader-agent-mark [on]="marks.has('external')" />
        @if (providers().length > 1) {
          <quader-select-field
            i18n-label="@@user-create.provider"
            label="Link to the identity provider"
            name="provider"
            [options]="providers()"
            [(value)]="provider"
            [error]="fieldError('/identities') ?? fieldError('/identities/0/provider')"
          />
          @if (provider()) {
            <quader-disclosure [inline]="true" [(expanded)]="more" i18n-heading="@@user-create.more" heading="More options">
              <quader-text-field
                width="name"
                i18n-label="@@user-create.subject"
                label="Subject at the identity provider"
                name="subject"
                [(value)]="subject"
                [error]="fieldError('/identities/0/subject')"
                i18n-hint="@@user-create.subject-hint"
                hint="The identity's sub claim links it at once. Empty: the user's first sign-in links it."
              />
            </quader-disclosure>
          }
          <quader-agent-mark [on]="marks.has('identities')" />
        }
      </div>
      <div class="dialog-actions">
        <button class="btn btn-tertiary" type="button" quaderDialogClose i18n="@@user-create.cancel">Cancel</button>
        <button class="btn btn-confirm" type="submit" [disabled]="busy()" [quaderBusy]="busy()" i18n="@@user-create.submit">Create user</button>
      </div>
    </form>
  `,
  styleUrl: '../../shared/access/access.scss',
})
export class UserCreateDialog {
  private readonly api = inject(IdentityApi);
  private readonly login = inject(LoginApi);
  private readonly ref = inject<DialogRef<User, UserCreateDialog>>(DialogRef);
  private readonly notifier = inject(Notifier);
  private readonly key = newIdempotencyKey();

  protected readonly username = signal('');
  protected readonly displayName = signal('');
  protected readonly email = signal('');
  protected readonly provider = signal('');
  /** The identity's sub at the provider (Q-AUTH-667); empty makes a pending link. */
  protected readonly subject = signal('');
  /** **More options** is open: by the viewer, or by a refused subject the server points at. */
  protected readonly more = signal(false);
  protected readonly providers = signal<readonly SelectOption[]>([]);
  /** The new user's own external flag (R-UI-056, R-AUTH-044): unticked, as every new user starts. */
  protected readonly external = signal(false);
  /** The flag's name and what it means, behind its help sign (R-UI-267). */
  protected readonly externalName = $localize`:@@user-create.external:External user`;
  protected readonly externalHelp = $localize`:@@user-create.external-note:Sees only the projects it is a member of, what a policy grants it, and what is public. Internal projects and repositories stay hidden.`;
  protected readonly busy = signal(false);
  protected readonly error = signal<ApiError | null>(null);
  /** The assistant's fill (R-AGENT-011) and the fields it set (R-AGENT-014); nothing is submitted. */
  protected readonly marks = agentFill(
    'createUser',
    {
      username: this.username,
      displayName: this.displayName,
      email: this.email,
      external: this.external,
      identities: { read: () => this.body().identities ?? [], write: (v) => this.link(v) },
    },
    { values: () => this.body() },
  );

  constructor() {
    void this.loadProviders();
  }

  /** The create's body as the dialog holds it. */
  private body(): NewUser {
    return {
      username: this.username().trim(),
      ...(this.email().trim() ? { email: this.email().trim() } : {}),
      ...(this.displayName().trim() ? { displayName: this.displayName().trim() } : {}),
      ...(this.external() ? { external: true } : {}),
      ...(this.provider() ? { identities: [{ provider: this.provider(), ...(this.subject().trim() ? { subject: this.subject().trim() } : {}) }] } : {}),
    };
  }

  /** The assistant's link: one identity of a provider the installation offers; its subject opens **More options**. */
  private link(v: unknown): string | null {
    const offered = this.providers().map((p) => p.value).filter((p) => p !== '');
    const list = Array.isArray(v) ? (v as unknown[]) : null;
    const one = list?.[0] as { provider?: unknown; subject?: unknown } | undefined;
    if (!list || list.length > 1 || (one !== undefined && (typeof one !== 'object' || one === null || !offered.includes(one.provider as string)))) {
      return `at most one identity, whose provider is one of ${offered.join(', ') || 'the providers once they are read'}`;
    }
    if (one !== undefined && one.subject !== undefined && one.subject !== null && typeof one.subject !== 'string') return 'a text or null as an identity\'s subject';
    this.provider.set((one?.provider as string | undefined) ?? '');
    this.subject.set(typeof one?.subject === 'string' ? one.subject : '');
    if (this.subject()) this.more.set(true);
    return null;
  }

  private async loadProviders(): Promise<void> {
    try {
      const options = await this.login.options();
      this.providers.set([
        { value: '', label: $localize`:@@user-create.no-provider:No link yet` },
        ...options.providers.map((p) => ({ value: p.id, label: p.displayName })),
      ]);
    } catch {
      // Without the list the user is created unlinked; the link can be added by editing later.
    }
  }

  protected fieldError(pointer: string): string | null {
    return fieldErrorAt(this.error(), pointer);
  }

  protected async submit(event: Event): Promise<void> {
    event.preventDefault();
    this.busy.set(true);
    this.error.set(null);
    const body = this.body();
    try {
      const created = await this.api.createUser(body, this.key);
      this.notifier.status($localize`:@@user-create.created:User added.`);
      this.ref.close(created);
    } catch (e) {
      this.error.set(asApiError(e));
      if (this.fieldError('/identities/0/subject')) this.more.set(true);
    } finally {
      this.busy.set(false);
    }
  }
}
