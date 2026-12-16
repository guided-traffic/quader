import { Unavailable } from '../../shared/ui/unavailable';
import { TimePipe } from '../../shared/time-pipe';
import { Component, DestroyRef, computed, effect, inject, input, signal, untracked, viewChild } from '@angular/core';
import { Router, RouterLink } from '@angular/router';
import { IdentityApi, User, UserGroupMembership, UserPatch } from '../../api/identity-api';
import { ApiError } from '../../api/problem';
import { Versioned } from '../../api/repositories-api';
import { SessionsApi, UserSession } from '../../api/sessions-api';
import { Notifier } from '../../core/notifier';
import { SessionStore } from '../../core/session-store';
import { Confirm } from '../../shared/confirm-dialog';
import { ConflictResolver } from '../../shared/conflict-dialog';
import { TextField } from '../../shared/access/fields';
import { Checkbox } from '../../shared/ui/checkbox';
import { fieldErrorAt } from '../../shared/field-errors';
import { asApiError } from '../../shared/paged-resource';
import { Needs } from '../../shared/access/needs';
import { PrincipalRoles } from '../../shared/access/principal-roles';
import { ErrorNotice } from '../../shared/error-notice';
import { Disclosure } from '../../shared/ui/disclosure';
import { QuaderAvatar } from '../../shared/ui/avatar';
import { TokenManager, TokenOwnerScope } from '../tokens/token-manager';
import { externalGroups, isLocked, originLabel } from './user-labels';
import { EmailUnverifiedMark } from './email-unverified-mark';
import { PageHeader } from '../../shared/ui/page-header';
import { DataTable, TableColumn } from '../../shared/ui/data-table';
import { PrincipalField, choiceFromRef } from '../../shared/ui/principal-field';
import { Busy } from '../../shared/ui/busy';
import { Loading } from '../../shared/ui/loading';
import { shownUserName } from '../../shared/access/local-administrator';
import { UserCiAccounts } from './user-ci-accounts';
import { AgentForms, AgentMark, lacks, openWhen } from '../../shared/agent-fill';
import { agentFill, flag, guarded, text } from '../../shared/agent-fill-map';

/**
 * One user (R-UI-024). Attributes from the identity provider are read-only and labelled as such;
 * an administrator's correction of email or display name lasts until the next login. Group
 * memberships from the identity provider or SCIM are read-only with a badge; manual ones are
 * editable. The self-lockout guard of R-UI-005 is shown before the API refuses it: nobody can
 * disable or delete themselves here.
 *
 * A user SCIM provisions (origin `scim`, R-AUTH-039, Q-UI-1802) says so at the top: its display name and email are read-only with no
 * **Save changes**, since the server answers `409 managed_by_scim`; the external flag and manual memberships stay Quader's. **Disable**
 * and **Delete** stay; **Enable** is offered only after an administrator's own disable, which SCIM never lifts (Q-AUTH-663), and
 * otherwise a line says that the identity provider enables the user again.
 */
@Component({
  selector: 'quader-user-detail',
  imports: [AgentMark, Loading, Busy, Unavailable, PageHeader, DataTable, TimePipe, RouterLink, Checkbox, ErrorNotice, Needs, PrincipalField, PrincipalRoles, Disclosure, TextField, TokenManager, QuaderAvatar, EmailUnverifiedMark, UserCiAccounts],
  templateUrl: './user-detail.html',
  styleUrl: '../../shared/access/access.scss',
  styles: `
    .settings {
      max-inline-size: var(--quader-settings-measure);
    }
    form {
      padding-block-end: var(--quader-space-6);
    }
    .row {
      display: grid;
      grid-template-columns: minmax(0, 5fr) minmax(0, 4fr);
      gap: var(--quader-space-6);
    }
    .ids {
      margin-block-start: var(--quader-space-5);
    }
    .email-state {
      margin-block: var(--quader-space-2) 0;
    }
    .agent {
      overflow-wrap: anywhere;
    }
    /* A date and its time are one value that never breaks (Q-UI-1064), as on the profile's sessions. */
    time.when {
      white-space: nowrap;
    }
    @media (max-width: 40rem) {
      .row {
        grid-template-columns: minmax(0, 1fr);
      }
    }

    // The assistant's mark of a field in this grid (R-AGENT-014): its line spans the grid under the fields.
    .row > quader-agent-mark {
      grid-column: 1 / -1;
      order: 1;
    }
  `,
})
export class UserDetail {
  /** Route parameter `:username`. */
  readonly username = input.required<string>();

  private readonly api = inject(IdentityApi);
  private readonly sessionsApi = inject(SessionsApi);
  private readonly confirmer = inject(Confirm);
  private readonly conflicts = inject(ConflictResolver);
  private readonly notifier = inject(Notifier);
  private readonly router = inject(Router);
  protected readonly session = inject(SessionStore);
  /** **Explain access** leads to the explainer, which names another principal for `policies:read` and `identities:read` (Q-AUTHZ-401). */
  protected readonly explains = computed(() => this.session.has('policies:read') && this.session.has('identities:read'));
  /** The token manager of the page: its **Revoke all tokens** sits in the page's section Advanced. */
  protected readonly tokens = viewChild(TokenManager);
  /** The hint of the section Advanced names **Revoke all tokens** while it is offered. */
  protected readonly advancedHint = computed(() =>
    this.tokens()?.offersRevokeAll()
      ? $localize`:@@user.advanced-hint-tokens:Revoke all tokens, disable, unlock or delete this account.`
      : $localize`:@@user.advanced-hint:Disable, unlock or delete this account.`,
  );

  protected readonly user = signal<User | null>(null);
  /** The `ETag` the record was read with; every write sends it as `If-Match` (Q-API-42). */
  private etag = '';
  protected readonly loadError = signal<ApiError | null>(null);
  protected readonly actionError = signal<ApiError | null>(null);
  protected readonly editError = signal<ApiError | null>(null);
  protected readonly externalError = signal<ApiError | null>(null);
  protected readonly sessions = signal<readonly UserSession[] | null>(null);
  protected readonly sessionsCaption = $localize`:@@user.sessions-caption:Open sessions of this user`;
  /** The columns of the profile's own sessions (profile-sessions.ts) that an administrator reads of another user's. */
  protected readonly sessionColumns: readonly TableColumn[] = [
    { id: 'created', label: $localize`:@@user.session.created:Created`, width: '11rem' },
    { id: 'lastSeen', label: $localize`:@@user.session.last-seen:Last seen`, width: '11rem' },
    { id: 'address', label: $localize`:@@user.session.address:Address`, width: '7rem' },
    // The least width holds a word of a user agent up to 16 characters ("Safari/537.36"): a narrower column broke it inside itself,
    // by the width the times beside it happened to take (the runner's layout check, 2026-11-26); below the budget the rows stack.
    { id: 'agent', label: $localize`:@@user.session.agent:Browser`, width: '10rem' },
  ];
  protected readonly sessionError = signal<ApiError | null>(null);

  protected readonly external = signal(false);
  protected readonly email = signal('');
  protected readonly displayName = signal('');
  /** The group to add the user to, chosen from the shared field (R-UI-150). */
  protected readonly newGroup = signal<readonly string[]>([]);
  protected readonly groupKinds = ['group'] as const;
  protected readonly busy = signal(false);

  protected readonly originLabel = originLabel;
  protected readonly scope = computed<TokenOwnerScope>(() => ({ kind: 'user', name: this.username() }));
  protected readonly isSelf = computed(() => this.session.whoami()?.principal.name === this.username());
  /** A role of authz.role_bindings is bound to the user itself: its deletion is the Helm configuration's (Q-AUTHZ-235, R-UI-270). */
  protected readonly deleteReason = computed(() =>
    (this.user()?.declaredRoles.length ?? 0) > 0
      ? $localize`:@@user.delete.helm:Declared in config.authz.role_bindings of the Helm configuration: remove it there first, then delete it here.`
      : '',
  );
  protected readonly canWrite = computed(() => this.session.has('identities:write'));
  protected readonly locked = computed(() => {
    const u = this.user();
    return u !== null && isLocked(u);
  });
  /** The break-glass account cannot be edited or deleted through the API. */
  protected readonly editable = computed(() => this.user()?.origin !== 'system');
  /** The identity provider provisions the user through SCIM: its name, display name and email are the provider's (Q-UI-1802). */
  protected readonly scimManaged = computed(() => this.user()?.origin === 'scim');
  /** Display name and email: neither the local administrator's nor a SCIM user's. */
  protected readonly canEdit = computed(() => this.canWrite() && this.editable() && !this.scimManaged());
  /** **Enable**: a SCIM user only after an administrator's disable; one SCIM or the dormancy disabled is the provider's to enable. */
  protected readonly canEnable = computed(() => !this.scimManaged() || this.user()?.disabledReason === 'admin');
  /** Display name or email differ from the stored user: Save changes waits for it (Q-UI-223). */
  protected readonly dirty = computed(() => {
    const u = this.user();
    return u !== null && ((u.email ?? '') !== this.email().trim() || (u.displayName ?? '') !== this.displayName().trim());
  });

  /** The external flag differs from the stored user: its own Save changes waits for it (Q-UI-232). */
  protected readonly externalDirty = computed(() => {
    const u = this.user();
    return u !== null && u.external !== this.external();
  });
  /** The break-glass account is never external (R-AUTH-044); every other user's flag is edited with `identities:write`, a SCIM user's
   *  too, since SCIM never writes it. */
  protected readonly canEditExternal = computed(() => this.canWrite() && this.editable());
  protected readonly neverExternal = $localize`:@@user.external-system:The local administrator is never external.`;
  /** The groups that mark the user external (R-AUTH-044), named under the box: they make the user external whatever it says. */
  protected readonly markedGroups = computed(() => {
    const u = this.user();
    return u === null ? [] : externalGroups(u);
  });

  /** The assistant's fill of the attributes and the external flag (R-AGENT-011, R-AGENT-014); each form keeps its own save. */
  protected readonly marks = agentFill(
    'updateUser',
    {
      displayName: guarded(text(this.displayName), () => this.attributesReason()),
      email: guarded(text(this.email), () => this.attributesReason()),
      external: guarded(flag(this.external), () =>
        this.canEditExternal() ? null : this.editable() ? lacks('identities:write') : 'The local administrator is never external.',
      ),
    },
    {
      values: () => this.agentPatch(),
      missing: (m) => (m === 'identities' ? "An identity is linked by the user's sign-in at its provider, not on this page." : `The page has no field for ${m}.`),
    },
  );
  /** The assistant's choice of a group to add the user to (R-AGENT-011): one group by its name; the person presses **Add**. */
  protected readonly groupMarks = agentFill(
    'patchUserGroups',
    {
      add: {
        read: () => this.newGroup().map((r) => choiceFromRef(r).name),
        write: (v) => {
          if (!this.canWrite() || !this.editable()) return 'no group here: the page offers no group to add to this user';
          if (!Array.isArray(v) || v.length !== 1 || typeof v[0] !== 'string' || v[0] === '') return 'the name of one group, which the field adds';
          this.newGroup.set([`group:${v[0]}`]);
          return null;
        },
      },
    },
    {
      values: () => ({ add: this.newGroup().map((r) => choiceFromRef(r).name) }),
      missing: (m) =>
        m === 'remove' ? 'Each manual membership has its own Remove button in its row: tell the user which one to press.' : `The form has no field for ${m}.`,
    },
  );

  constructor() {
    effect(() => {
      this.username();
      untracked(() => void this.load());
    });
    // The assistant opens the confirmations of the section Advanced as their buttons do, where the page shows them (R-AGENT-011).
    const forms = inject(AgentForms);
    const destroyed = inject(DestroyRef);
    forms.registerOpener('disableUser', openWhen(() => this.disable(), () => this.advancedReason() ?? (this.user()?.status === 'active' ? null : 'The user is disabled already.')), destroyed);
    forms.registerOpener('deleteUser', openWhen(() => this.remove(), () => this.advancedReason() ?? (this.deleteReason() || null)), destroyed);
    forms.registerOpener('endUserSessions', openWhen(() => this.endSessions(), () => (!this.canWrite() ? lacks('identities:write') : (this.sessions()?.length ?? 0) === 0 ? 'The user has no open session.' : null)), destroyed);
    forms.registerOpener('removeUserAvatar', openWhen(() => this.removeAvatar(), () => (!this.canWrite() ? lacks('identities:write') : this.user()?.avatarUrl ? null : 'The user has no avatar of its own.')), destroyed);
  }

  /** Why the display name and the email take no fill; null where they do. */
  private attributesReason(): string | null {
    if (this.canEdit()) return null;
    if (this.scimManaged()) return "SCIM provisions this user's name, display name and email.";
    return this.editable() ? lacks('identities:write') : "The local administrator's attributes are not edited here.";
  }

  /** Why **Disable** and **Delete** do not open; null where they do. */
  private advancedReason(): string | null {
    if (!this.canWrite()) return lacks('identities:write');
    if (!this.editable()) return 'The local administrator is neither disabled nor deleted here.';
    return this.isSelf() ? 'Nobody disables or deletes their own account.' : null;
  }

  /** What the two forms would send: the attributes and the flag that differ from the stored user. */
  private agentPatch(): UserPatch {
    const u = this.user();
    if (!u) return {};
    return {
      ...((u.email ?? '') !== this.email().trim() ? { email: this.email().trim() || null } : {}),
      ...((u.displayName ?? '') !== this.displayName().trim() ? { displayName: this.displayName().trim() || null } : {}),
      ...(u.external !== this.external() ? { external: this.external() } : {}),
    } as UserPatch;
  }

  protected async load(): Promise<void> {
    try {
      this.adopt(await this.api.user(this.username()));
      this.loadError.set(null);
    } catch (e) {
      this.user.set(null);
      this.loadError.set(asApiError(e));
      return;
    }
    await this.loadSessions();
  }

  private adopt(loaded: Versioned<User>): void {
    this.etag = loaded.etag;
    this.user.set(loaded.value);
    this.email.set(loaded.value.email ?? '');
    // The local administrator's display name is the product's, shown in the screen's language; it is never edited (R-AUTH-014).
    this.displayName.set(loaded.value.origin === 'system' ? shownUserName(loaded.value) : (loaded.value.displayName ?? ''));
    this.external.set(loaded.value.external);
  }

  protected async loadSessions(): Promise<void> {
    try {
      this.sessions.set(await this.sessionsApi.ofUser(this.username()));
      this.sessionError.set(null);
    } catch (e) {
      this.sessions.set(null);
      this.sessionError.set(asApiError(e));
    }
  }

  protected fieldError(pointer: string): string | null {
    return fieldErrorAt(this.editError(), pointer);
  }

  protected async saveAttributes(event: Event): Promise<void> {
    event.preventDefault();
    const u = this.user();
    if (!u) return;
    const patch: { email?: string | null; displayName?: string | null } = {};
    if ((u.email ?? '') !== this.email().trim()) patch.email = this.email().trim() || null;
    if ((u.displayName ?? '') !== this.displayName().trim()) patch.displayName = this.displayName().trim() || null;
    if (Object.keys(patch).length === 0) return;
    await this.run(
      this.editError,
      async () => {
        const result = await this.conflicts.save<User>({
          etag: this.etag,
          patch,
          fields: {
            '/email': $localize`:@@user.email:Email`,
            '/displayName': $localize`:@@user.display-name:Display name`,
          },
          send: (etag) => this.api.updateUser(u.username, patch as UserPatch, etag),
          reload: () => this.api.user(u.username),
        });
        if (result.outcome === 'dismissed') return false;
        this.adopt(result.current);
        if (result.outcome === 'saved') this.marks.clear();
        return result.outcome === 'saved';
      },
      $localize`:@@user.saved:User saved.`,
    );
  }

  /** The flag has a save of its own (R-UI-056); recent authentication applies (R-API-007), so a 401 is answered by the sign-in dialog. */
  protected async saveExternal(event: Event): Promise<void> {
    event.preventDefault();
    const u = this.user();
    if (!u || u.external === this.external()) return;
    const patch: UserPatch = { external: this.external() };
    await this.run(
      this.externalError,
      async () => {
        const result = await this.conflicts.save<User>({
          etag: this.etag,
          patch,
          fields: { '/external': $localize`:@@user.external:External user` },
          send: (etag) => this.api.updateUser(u.username, patch, etag),
          reload: () => this.api.user(u.username),
        });
        if (result.outcome === 'dismissed') return false;
        this.etag = result.current.etag;
        this.user.set(result.current.value);
        this.external.set(result.current.value.external);
        if (result.outcome === 'saved') this.marks.clear();
        return result.outcome === 'saved';
      },
      $localize`:@@user.external-saved:External flag saved.`,
    );
  }

  protected async disable(): Promise<void> {
    const answer = await this.confirmer.ask({
      agentForm: 'disableUser',
      title: $localize`:@@user.disable-title:Disable this user?`,
      lines: [$localize`:@@user.disable-text:${this.username()}:user: can no longer sign in, and their sessions end.`],
      confirmLabel: $localize`:@@user.disable-confirm:Disable`,
      choice: $localize`:@@user.disable-revoke:Also revoke all tokens of this user`,
      choiceChecked: true,
    });
    if (answer === null) return;
    await this.act(
      () => this.api.disableUser(this.username(), { revokeTokens: answer.checked }),
      $localize`:@@user.disabled:User disabled.`,
    );
  }

  protected async enable(): Promise<void> {
    await this.act(() => this.api.enableUser(this.username()), $localize`:@@user.enabled:User enabled.`);
  }

  protected async unlock(): Promise<void> {
    await this.act(() => this.api.unlockUser(this.username()), $localize`:@@user.unlocked:Account unlocked.`);
  }

  /** Moderation (R-UI-051, R-API-055): the user's avatar is replaced by the generated one; the user can upload another. */
  protected async removeAvatar(): Promise<void> {
    const answer = await this.confirmer.ask({
      agentForm: 'removeUserAvatar',
      title: $localize`:@@user.remove-avatar-title:Remove the avatar of this user?`,
      lines: [
        $localize`:@@user.remove-avatar-text:The avatar of ${this.username()}:user: is removed and replaced by the generated one. The user can upload a new one.`,
      ],
      confirmLabel: $localize`:@@user.remove-avatar-confirm:Remove avatar`,
    });
    if (answer === null) return;
    await this.act(() => this.api.removeUserAvatar(this.username()), $localize`:@@user.avatar-removed:Avatar removed.`);
  }

  protected async remove(): Promise<void> {
    const answer = await this.confirmer.ask({
      agentForm: 'deleteUser',
      title: $localize`:@@user.delete-title:Delete this user?`,
      lines: [$localize`:@@user.delete-text:${this.username()}:user: and their tokens and sessions are removed. This cannot be undone.`],
      confirmLabel: $localize`:@@user.delete-confirm:Delete`,
    });
    if (answer === null) return;
    this.actionError.set(null);
    try {
      await this.api.deleteUser(this.username());
      this.notifier.status($localize`:@@user.deleted:User deleted.`);
      await this.router.navigate(['/admin/users']);
    } catch (e) {
      this.actionError.set(asApiError(e));
    }
  }

  protected async addGroup(event: Event): Promise<void> {
    event.preventDefault();
    const ref = this.newGroup()[0];
    if (!ref) return;
    const name = choiceFromRef(ref).name;
    await this.run(
      this.actionError,
      async () => {
        this.setGroups(await this.api.changeUserGroups(this.username(), { add: [name] }));
        this.newGroup.set([]);
        this.groupMarks.clear();
      },
      $localize`:@@user.group-added:Group membership added.`,
    );
  }

  protected async removeGroup(group: UserGroupMembership): Promise<void> {
    await this.run(
      this.actionError,
      async () => this.setGroups(await this.api.changeUserGroups(this.username(), { remove: [group.name] })),
      $localize`:@@user.group-removed:Group membership removed.`,
    );
  }

  protected async endSessions(): Promise<void> {
    const answer = await this.confirmer.ask({
      agentForm: 'endUserSessions',
      title: $localize`:@@user.end-sessions-title:End all sessions of this user?`,
      lines: [$localize`:@@user.end-sessions-text:${this.username()}:user: is signed out of every browser at once.`],
      confirmLabel: $localize`:@@user.end-sessions-confirm:End sessions`,
    });
    if (answer === null) return;
    await this.run(
      this.actionError,
      async () => {
        await this.sessionsApi.endAllOfUser(this.username());
        await this.loadSessions();
      },
      $localize`:@@user.sessions-ended:Sessions ended.`,
    );
  }

  /** Only manual memberships can be changed here; the rest follow the identity provider or SCIM. */
  protected editableGroup(g: UserGroupMembership): boolean {
    return this.canWrite() && g.source === 'manual';
  }

  protected sourceLabel(source: string): string {
    if (source === 'manual') return $localize`:@@user.source.manual:Manual`;
    if (source === 'auto') return $localize`:@@user.source.auto:Auto-join`;
    if (source === 'scim') return 'SCIM';
    return $localize`:@@user.source.provider:Identity provider`;
  }

  /** What a sign-in carried instead of a usable group claim, as the end of the notice's sentence (R-AUTH-008, Q-UI-610). */
  protected claimReason(reason: string): string {
    if (reason === 'wrong_type') return $localize`:@@user.claim-reason.wrong-type:a group claim of the wrong type`;
    if (reason === 'overage') return $localize`:@@user.claim-reason.overage:too many groups for the token`;
    return $localize`:@@user.claim-reason.absent:no group claim`;
  }

  /** The groups the user is in already, which the field does not offer again. */
  protected groupRefs(): readonly string[] {
    return (this.user()?.groups ?? []).map((g) => `group:${g.name}`);
  }

  private setGroups(groups: readonly UserGroupMembership[]): void {
    this.user.update((u) => (u ? { ...u, groups: [...groups] } : u));
  }

  private async act(call: () => Promise<void>, done: string): Promise<void> {
    await this.run(
      this.actionError,
      async () => {
        await call();
        await this.load();
      },
      done,
    );
  }

  private async run(
    target: { set(value: ApiError | null): void },
    call: () => Promise<void | boolean>,
    done: string,
  ): Promise<void> {
    this.busy.set(true);
    target.set(null);
    try {
      if ((await call()) !== false) this.notifier.status(done);
    } catch (e) {
      target.set(asApiError(e));
    } finally {
      this.busy.set(false);
    }
  }

  /** The flag's name and what it means, behind its help sign (R-UI-267). */
  protected readonly externalName = $localize`:@@user.external:External user`;
  protected readonly externalHelp = $localize`:@@user.external-note:Sees only the projects it is a member of, what a policy grants it, and what is public. Internal projects and repositories stay hidden.`;
}
