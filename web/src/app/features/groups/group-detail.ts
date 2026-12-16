import { TimePipe } from '../../shared/time-pipe';
import { Component, DestroyRef, computed, effect, inject, input, signal, untracked } from '@angular/core';
import { Checkbox } from '../../shared/ui/checkbox';
import { Router, RouterLink } from '@angular/router';
import { PermissionPolicy, PolicyApi } from '../../api/authz-api';
import { Group, GroupMember, GroupPatch, IdentityApi } from '../../api/identity-api';
import { collectAll } from '../../api/pagination';
import { ApiError } from '../../api/problem';
import { Versioned } from '../../api/repositories-api';
import { Notifier } from '../../core/notifier';
import { SessionStore } from '../../core/session-store';
import { Confirm } from '../../shared/confirm-dialog';
import { ConflictResolver } from '../../shared/conflict-dialog';
import { SelectField, SelectOption, TextField } from '../../shared/access/fields';
import { fieldErrorAt } from '../../shared/field-errors';
import { Needs } from '../../shared/access/needs';
import { PagedResource, asApiError } from '../../shared/paged-resource';
import { ErrorNotice } from '../../shared/error-notice';
import { Disclosure } from '../../shared/ui/disclosure';
import { groupOriginLabel } from './group-list';
import { PageHeader } from '../../shared/ui/page-header';
import { QuaderAvatar } from '../../shared/ui/avatar';
import { PrincipalField, choiceFromRef, refOf } from '../../shared/ui/principal-field';
import { Busy } from '../../shared/ui/busy';
import { Loading } from '../../shared/ui/loading';
import { Help } from '../../shared/ui/help';
import { Unavailable } from '../../shared/ui/unavailable';
import { AgentForms, AgentMark, lacks, openWhen } from '../../shared/agent-fill';
import { agentFill, flag, guarded, text } from '../../shared/agent-fill-map';

/**
 * One group (R-UI-025): name, description and auto-join; the switch that marks the members external with its own save, on a group of
 * every origin (R-AUTH-044); members with their sources, where only
 * manual members change; the system roles bound to the group (read only, linked to the roles
 * screen); the policies that name the group (read only links). A group managed by SCIM is
 * read-only and says why. A group a restore detached from group synchronization says so and
 * offers to attach it again (`syncDetached: false`, the only value the API takes). A role the Helm configuration binds carries the
 * mark **Helm configuration**, and while one does, the name and **Delete group** are offered unavailable with the key as their reason
 * (R-UI-270, Q-AUTHZ-235): the values file rules what it declares.
 */
@Component({
  selector: 'quader-group-detail',
  imports: [AgentMark, Loading, Busy, Help, Unavailable, PageHeader, TimePipe, Checkbox, RouterLink, ErrorNotice, Needs, PrincipalField, QuaderAvatar, SelectField, Disclosure, TextField],
  templateUrl: './group-detail.html',
  styleUrl: '../../shared/access/access.scss',
  styles: `
    .settings {
      max-inline-size: var(--quader-settings-measure);
    }
    form[novalidate] {
      padding-block-end: var(--quader-space-6);
    }
    .row {
      display: grid;
      grid-template-columns: minmax(0, 5fr) minmax(0, 4fr);
      gap: var(--quader-space-6);
    }
    @media (max-width: 40rem) {
      .row {
        grid-template-columns: minmax(0, 1fr);
      }
    }
    /* A service account has no picture: its icon on the neutral fill, in the place and the size of an avatar (th.person). */
    .avatar.account {
      display: inline-flex;
      align-items: center;
      justify-content: center;
      background: var(--quader-badge-neutral-bg);
      color: var(--quader-badge-neutral-fg);
    }
    .avatar.account .material-icons {
      font-size: 1.25rem;
    }
    .secondary {
      color: var(--quader-text-muted);
      font: var(--quader-type-body-small);
    }
    /* The mark of a role the Helm configuration binds, muted as the issuer's and the Bastion's (Q-UI-1629), in the line of its role. */
    .source {
      margin-inline-start: var(--quader-space-2);
      color: var(--quader-text-muted);
    }

    // The assistant's mark of a field in this grid (R-AGENT-014): its line spans the grid under the fields.
    .row > quader-agent-mark {
      grid-column: 1 / -1;
      order: 1;
    }
  `,
})
export class GroupDetail {
  /** Route parameter `:name`. */
  readonly name = input.required<string>();

  private readonly api = inject(IdentityApi);
  private readonly policyApi = inject(PolicyApi);
  private readonly confirmer = inject(Confirm);
  private readonly conflicts = inject(ConflictResolver);
  private readonly notifier = inject(Notifier);
  private readonly router = inject(Router);
  protected readonly session = inject(SessionStore);
  /** **Explain access** leads to the explainer, which names another principal for `policies:read` and `identities:read` (Q-AUTHZ-401). */
  protected readonly explains = computed(() => this.session.has('policies:read') && this.session.has('identities:read'));

  protected readonly group = signal<Group | null>(null);
  /** The `ETag` the record was read with; every write sends it as `If-Match` (Q-API-42). */
  private etag = '';
  protected readonly loadError = signal<ApiError | null>(null);
  protected readonly editError = signal<ApiError | null>(null);
  protected readonly memberError = signal<ApiError | null>(null);
  protected readonly policies = signal<readonly PermissionPolicy[] | null>(null);
  /** The policies' read failed: said where the list stands, not hidden as if the caller could not read them (R-UI-216). */
  protected readonly policiesError = signal<ApiError | null>(null);
  protected readonly members = new PagedResource<GroupMember>((m) => m.principal);

  protected readonly newName = signal('');
  protected readonly description = signal('');
  protected readonly autoJoin = signal(false);
  /** The switch that marks every member external (R-AUTH-044), with its own save. */
  protected readonly membersExternal = signal(false);
  protected readonly externalError = signal<ApiError | null>(null);
  protected readonly externalDirty = computed(() => {
    const g = this.group();
    return g !== null && g.membersExternal !== this.membersExternal();
  });
  /** The switch's name and what it does, behind its help sign (R-UI-267). */
  protected readonly membersExternalName = $localize`:@@group.members-external:Members are external`;
  protected readonly membersExternalHelp = $localize`:@@group.members-external-note:Every member is an external user: sees only the projects it is a member of, what a policy grants it, and what is public. A user is external if any of its groups says so or its own flag is set.`;
  /** The member to add, chosen from the shared field (R-UI-150): a user or an instance-wide service account (Q-AUTHZ-175). */
  protected readonly newMember = signal<readonly string[]>([]);
  protected readonly memberKinds = ['user', 'service_account'] as const;
  /** The members of the loaded page as references, which the field does not offer again. */
  protected readonly memberRefs = computed(() =>
    this.members.items().map((m) => (m.kind === 'user' ? refOf('user', m.principal) : m.principal)),
  );
  protected readonly sourceFilter = signal('');
  protected readonly busy = signal(false);
  protected readonly originLabel = groupOriginLabel;

  protected readonly canWrite = computed(() => this.session.has('identities:write'));
  protected readonly readOnly = computed(() => this.group()?.origin === 'scim');
  /** A role of authz.role_bindings is bound to the group: its name and its deletion are the Helm configuration's (Q-AUTHZ-235). */
  protected readonly declared = computed(() => (this.group()?.declaredRoles.length ?? 0) > 0);
  protected readonly nameReason = computed(() =>
    this.declared() && this.canWrite() && !this.readOnly()
      ? $localize`:@@group.name.helm:Its name is declared in config.authz.role_bindings of the Helm configuration: change it there.`
      : '',
  );
  protected readonly deleteReason = computed(() =>
    this.declared()
      ? $localize`:@@group.delete.helm:Declared in config.authz.role_bindings of the Helm configuration: remove it there first, then delete it here.`
      : '',
  );
  protected readonly helmName = $localize`:@@group.role.helm:Helm configuration`;
  protected readonly helmHelp = $localize`:@@group.role.helm-help:This role is bound to the group in config.authz.role_bindings of the Helm configuration and changed there.`;
  /** Name, description or auto-join differ from the stored group: Save changes waits for it (Q-UI-222). */
  protected readonly dirty = computed(() => {
    const g = this.group();
    return (
      g !== null &&
      (this.newName().trim() !== g.name || this.description().trim() !== g.description || this.autoJoin() !== g.autoJoin)
    );
  });
  protected readonly sourceOptions: readonly SelectOption[] = [
    { value: '', label: $localize`:@@group.source.all:All sources` },
    { value: 'manual', label: $localize`:@@group.source.manual:Manual` },
    { value: 'auto', label: $localize`:@@group.source.auto:Auto-join` },
  ];

  /** The assistant's fill of the group's fields and its switch (R-AGENT-011, R-AGENT-014); each form keeps its own save. */
  protected readonly marks = agentFill(
    'updateGroup',
    {
      name: guarded(text(this.newName), () => this.fieldsReason() ?? (this.nameReason() || null)),
      description: guarded(text(this.description), () => this.fieldsReason()),
      autoJoin: guarded(flag(this.autoJoin), () => this.fieldsReason()),
      membersExternal: guarded(flag(this.membersExternal), () => (this.canWrite() ? null : lacks('identities:write'))),
    },
    {
      values: () => this.agentPatch(),
      missing: (m) =>
        m === 'syncDetached' ? 'A detached group has its own button, Attach to group synchronization again: tell the user to press it.' : `The page has no field for ${m}.`,
    },
  );
  /** The assistant's choice of a member to add (R-AGENT-011): a user by its username or a service account as sa:<name>. */
  protected readonly memberMarks = agentFill(
    'patchGroupMembers',
    {
      add: {
        read: () => this.newMember().map((r) => (r.startsWith('user:') ? r.slice(5) : r)),
        write: (v) => {
          const reason = this.fieldsReason();
          if (reason) return `no member here: ${reason}`;
          if (!Array.isArray(v) || v.length !== 1 || typeof v[0] !== 'string' || v[0] === '') return 'one member: a username, or sa:<name> for a service account';
          this.newMember.set([v[0].startsWith('sa:') ? v[0] : `user:${v[0]}`]);
          return null;
        },
      },
    },
    {
      values: () => ({ add: this.newMember().map((r) => (r.startsWith('user:') ? r.slice(5) : r)), source: 'manual' }),
      missing: (m) =>
        m === 'remove'
          ? 'Each manual member has its own Remove button in its row: tell the user which one to press.'
          : m === 'source'
            ? 'A member added here is always a manual member.'
            : `The form has no field for ${m}.`,
    },
  );

  constructor() {
    // The assistant opens the confirmation of **Delete** as its button does, where the page shows it (R-AGENT-011).
    inject(AgentForms).registerOpener(
      'deleteGroup',
      openWhen(() => this.remove(), () => (this.canWrite() ? this.deleteReason() || null : lacks('identities:write'))),
      inject(DestroyRef),
    );
    effect(() => {
      this.name();
      untracked(() => void this.load());
    });
    effect(() => {
      this.sourceFilter();
      untracked(() => void this.members.start(this.api.groupMembers(this.name(), this.sourceFilter() || undefined)));
    });
  }

  /**
   * The page notice's Retry (R-UI-216): the group, its policies and a members list that failed with it, so the page that comes back
   * is the page of a fresh load.
   */
  protected retry(): void {
    void this.load();
    if (this.members.error()) void this.members.reload();
  }

  /** Why the name, the description, auto-join and the members take no fill; null where they do. */
  private fieldsReason(): string | null {
    if (!this.canWrite()) return lacks('identities:write');
    return this.readOnly() ? "SCIM manages this group: its name, description and members are the provider's." : null;
  }

  /** What the two forms would send: the fields that differ from the stored group. */
  private agentPatch(): GroupPatch {
    const g = this.group();
    if (!g) return {};
    const patch: GroupPatch = {};
    if (this.newName().trim() !== g.name) patch.name = this.newName().trim();
    if (this.description().trim() !== g.description) patch.description = this.description().trim();
    if (this.autoJoin() !== g.autoJoin) patch.autoJoin = this.autoJoin();
    if (this.membersExternal() !== g.membersExternal) patch.membersExternal = this.membersExternal();
    return patch;
  }

  protected async load(): Promise<void> {
    try {
      this.adopt(await this.api.group(this.name()));
      this.loadError.set(null);
    } catch (e) {
      this.group.set(null);
      this.loadError.set(asApiError(e));
      return;
    }
    await this.loadPolicies();
  }

  private adopt(loaded: Versioned<Group>): void {
    this.etag = loaded.etag;
    this.group.set(loaded.value);
    this.newName.set(loaded.value.name);
    this.description.set(loaded.value.description);
    this.autoJoin.set(loaded.value.autoJoin);
    this.membersExternal.set(loaded.value.membersExternal);
  }

  protected async loadPolicies(): Promise<void> {
    if (!this.session.has('policies:read')) {
      this.policies.set(null);
    } else {
      try {
        this.policies.set(
          await collectAll(this.policyApi.list({ principal: `group:${this.name()}`, expandGroups: false })),
        );
      } catch (e) {
        this.policies.set(null);
        this.policiesError.set(asApiError(e));
        return;
      }
    }
    // The failure stays until the answer, so its notice stays in place while it reads again (R-UI-216).
    this.policiesError.set(null);
  }

  protected fieldError(pointer: string): string | null {
    return fieldErrorAt(this.editError(), pointer);
  }

  protected async save(event: Event): Promise<void> {
    event.preventDefault();
    const g = this.group();
    if (!g) return;
    const patch: GroupPatch = {};
    if (this.newName().trim() !== g.name) patch.name = this.newName().trim();
    if (this.description().trim() !== g.description) patch.description = this.description().trim();
    if (this.autoJoin() !== g.autoJoin) patch.autoJoin = this.autoJoin();
    if (Object.keys(patch).length === 0) return;
    await this.apply(g, patch);
  }

  /** Attaches a detached group to group synchronization again (R-UI-025, R-AUTH-018). */
  protected async attach(): Promise<void> {
    const g = this.group();
    if (g) await this.apply(g, { syncDetached: false });
  }

  /**
   * The switch of R-AUTH-044 has a save of its own; recent authentication applies (R-API-007), so a 401 is answered by the sign-in
   * dialog.
   */
  protected async saveExternal(event: Event): Promise<void> {
    event.preventDefault();
    const g = this.group();
    if (!g || g.membersExternal === this.membersExternal()) return;
    const patch: GroupPatch = { membersExternal: this.membersExternal() };
    this.busy.set(true);
    this.externalError.set(null);
    try {
      const result = await this.conflicts.save<Group>({
        etag: this.etag,
        patch,
        fields: { '/membersExternal': this.membersExternalName },
        send: (etag) => this.api.updateGroup(g.name, patch, etag),
        reload: () => this.api.group(g.name),
      });
      if (result.outcome === 'dismissed') return;
      // Only the switch follows the answer: an unsaved edit of the name or the description stays (Q-UI-222).
      this.etag = result.current.etag;
      this.group.set(result.current.value);
      this.membersExternal.set(result.current.value.membersExternal);
      if (result.outcome === 'saved') {
        this.marks.clear();
        this.notifier.status($localize`:@@group.saved:Group saved.`);
      }
    } catch (e) {
      this.externalError.set(asApiError(e));
    } finally {
      this.busy.set(false);
    }
  }

  private async apply(g: Group, patch: GroupPatch): Promise<void> {
    this.busy.set(true);
    this.editError.set(null);
    try {
      const result = await this.conflicts.save<Group>({
        etag: this.etag,
        patch,
        fields: {
          '/name': $localize`:@@group.name:Name`,
          '/description': $localize`:@@group.description:Description`,
          '/autoJoin': $localize`:@@group.auto-join:Every user joins this group automatically`,
        },
        send: (etag) => this.api.updateGroup(g.name, patch, etag),
        reload: () => this.api.group(g.name),
      });
      if (result.outcome === 'dismissed') return;
      if (result.outcome === 'reloaded') {
        this.adopt(result.current);
        return;
      }
      this.marks.clear();
      this.notifier.status($localize`:@@group.saved:Group saved.`);
      if (result.current.value.name !== g.name) {
        await this.router.navigate(['/admin/groups', result.current.value.name]);
      } else {
        await this.load();
      }
    } catch (e) {
      this.editError.set(asApiError(e));
    } finally {
      this.busy.set(false);
    }
  }

  protected async remove(): Promise<void> {
    const answer = await this.confirmer.ask({
      agentForm: 'deleteGroup',
      title: $localize`:@@group.delete-title:Delete this group?`,
      lines: [$localize`:@@group.delete-text:${this.name()}:group: and its memberships are removed. Policies and roles that name it stop applying.`],
      confirmLabel: $localize`:@@group.delete-confirm:Delete`,
    });
    if (answer === null) return;
    this.editError.set(null);
    try {
      await this.api.deleteGroup(this.name());
      this.notifier.status($localize`:@@group.deleted:Group deleted.`);
      await this.router.navigate(['/admin/groups']);
    } catch (e) {
      this.editError.set(asApiError(e));
    }
  }

  protected async addMember(event: Event): Promise<void> {
    event.preventDefault();
    const ref = this.newMember()[0];
    if (!ref) return;
    // The members API names a user by its username and a service account by sa:<name>.
    const chosen = choiceFromRef(ref);
    const principal = chosen.kind === 'user' ? chosen.name : ref;
    await this.changeMembers({ add: [principal] }, $localize`:@@group.member-added:Member added.`, () => {
      this.newMember.set([]);
      this.memberMarks.clear();
    });
  }

  protected async removeMember(member: GroupMember): Promise<void> {
    await this.changeMembers({ remove: [member.principal] }, $localize`:@@group.member-removed:Member removed.`);
  }

  private async changeMembers(
    change: { add?: string[]; remove?: string[] },
    done: string,
    after?: () => void,
  ): Promise<void> {
    this.busy.set(true);
    this.memberError.set(null);
    try {
      await this.api.changeGroupMembers(this.name(), { ...change, source: 'manual' });
      after?.();
      this.notifier.status(done);
      await this.members.reload();
      await this.load();
    } catch (e) {
      this.memberError.set(asApiError(e));
    } finally {
      this.busy.set(false);
    }
  }

  /** A member can be removed here when it holds the manual source (R-UI-025). */
  protected removable(m: GroupMember): boolean {
    return this.canWrite() && !this.readOnly() && m.sources.includes('manual');
  }

  protected sourceLabel(source: string): string {
    if (source === 'manual') return $localize`:@@group.src.manual:Manual`;
    if (source === 'auto') return $localize`:@@group.src.auto:Auto-join`;
    if (source === 'scim') return 'SCIM';
    return $localize`:@@group.src.provider:Identity provider`;
  }

  /** A member's name as its row shows it: a user's display name, else the username or the account's name. */
  protected memberName(m: GroupMember): string {
    return (m.kind === 'user' && m.displayName) || m.principal.replace(/^sa:/, '');
  }

  protected memberLink(m: GroupMember): string[] | null {
    return m.kind === 'user' ? ['/admin/users', m.principal] : ['/admin/service-accounts', m.principal.replace(/^sa:/, '')];
  }
}
