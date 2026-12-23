import { Injectable, Provider } from '@angular/core';
import { AuthSettingsApi, AuthSettingsPatch, AuthSettingsScim, LoadedAuthSettings, ScimTokenIssued } from '../auth-settings-api';
import {
  LoadedPolicy,
  PermissionPolicy,
  PermissionPolicyInput,
  PolicyApi,
  PolicyFilters,
  PolicyValidation,
  Role,
  RoleBinding,
  RoleBindingFilters,
  RoleName,
  RolesApi,
} from '../authz-api';
import {
  Avatar,
  DisableOptions,
  Group,
  GroupFilters,
  GroupMember,
  GroupMembersChange,
  GroupPatch,
  IdentityApi,
  MembershipChange,
  NewGroup,
  NewRepositoryServiceAccount,
  NewServiceAccount,
  RepositoryAction,
  NewUser,
  ServiceAccount,
  ServiceAccountFilters,
  User,
  UserFilters,
  UserGroupMembership,
  UserPatch,
} from '../identity-api';
import { Page, PageFetcher } from '../pagination';
import { DraftPolicyExplainer, PolicyExplainer } from '../policy-explainer';
import { ApiError } from '../problem';
import { Versioned } from '../repositories-api';
import { SessionsApi, UserSession } from '../sessions-api';
import { CiAccountsApi } from '../ci-accounts-api';
import { FakeCiAccountsApi } from './fakes-ci-accounts';
import {
  CreateTokenRequest,
  RevokedToken,
  Token,
  TokenCreated,
  TokenFilters,
  TokenScope,
  TokenScopeAccount,
  TokenScopeValidation,
  TokenWarning,
  TokensApi,
} from '../tokens-api';
import {
  AccountAddress,
  NewTechnicalToken,
  NewTechnicalTokenSecret,
  TechnicalToken,
  TechnicalTokenCreated,
  TechnicalTokensApi,
} from '../technical-tokens-api';

/*
 * In-memory fakes of the identity, token, session, settings, policy and role services (R-UI-047
 * component tier). They keep state across calls so that a screen can be driven through a whole
 * journey; every mutating call is also appended to `calls` for assertions.
 */

/** A page fetcher over a fixed array; the cursor is the offset. */
export function arrayPages<T>(items: () => readonly T[]): PageFetcher<T> {
  return async (cursor, limit): Promise<Page<T>> => {
    const all = items();
    const start = cursor === null ? 0 : Number.parseInt(cursor, 10);
    const end = start + limit;
    return { items: all.slice(start, end), nextCursor: end < all.length ? String(end) : null };
  };
}

/** The order the API gives for `sort=<field>` and `sort=-<field>` (default ascending). */
export function sorted<T>(items: readonly T[], key: (item: T) => string, sort: string | undefined): T[] {
  if (!sort) return [...items];
  const order = sort.startsWith('-') ? -1 : 1;
  return [...items].sort((a, b) => order * key(a).localeCompare(key(b)));
}

export function problem(status: number, code: string, extra: Record<string, unknown> = {}): ApiError {
  return new ApiError(status, { code, ...extra }, 'req-1');
}

export function sampleUser(over: Partial<User> = {}): User {
  return {
    id: '00000000-0000-7000-8000-000000000001',
    username: 'alice',
    email: 'alice@example.com',
    emailVerified: true,
    displayName: 'Alice Example',
    origin: 'jit',
    status: 'active',
    disabledReason: null,
    isAdmin: true,
    adminVia: ['direct'],
    declaredRoles: [],
    identities: [{ provider: 'corp', linked: true }],
    groups: [
      { name: 'team-web', source: 'oidc:corp' },
      { name: 'platform', source: 'manual' },
    ],
    groupClaimMissing: null,
    avatarUrl: null,
    external: false,
    isExternal: false,
    externalVia: [],
    lockedUntil: null,
    lastLoginAt: '2026-10-28T09:12:00Z',
    createdAt: '2026-09-01T08:00:00Z',
    ...over,
  };
}

export function sampleToken(over: Partial<Token> = {}): Token {
  return {
    id: '00000000-0000-7000-8000-0000000000a1',
    type: 'pat',
    hint: 'qdr_pat_3kQ9',
    owner: { kind: 'user', name: 'alice' },
    ownerIsAdmin: false,
    description: 'laptop npm',
    scope: { inherit: true, admin: false, repositories: [], system: [] },
    unknownEndpoints: [],
    createdAt: '2026-10-01T10:00:00Z',
    createdBy: null,
    createdVia: 'api',
    expiresAt: '2027-01-01T10:00:00Z',
    lastUsedAt: null,
    lastUsedAddr: null,
    state: 'active',
    revokedAt: null,
    revokedBy: null,
    revocationReason: null,
    rotatedFrom: null,
    selfRotatable: false,
    ciContext: null,
    technicalToken: null,
    ...over,
  };
}

/** A service account record as the API answers it (R-AUTH-020, R-AUTH-046), with what `over` changes. */
export function sampleAccount(over: Partial<ServiceAccount> = {}): ServiceAccount {
  const name = over.name ?? 'ci-bot';
  const project = over.project ?? null;
  const repository = over.repository ?? null;
  return {
    id: '00000000-0000-7000-8000-000000000021',
    name,
    reference: `sa:${[project, repository, name].filter((p) => p).join('/')}`,
    level: repository ? 'repository' : project ? 'project' : 'instance',
    description: 'Deploy jobs',
    status: 'active',
    project,
    repository,
    actions: repository ? ['read'] : null,
    isAdmin: false,
    technicalTokens: 0,
    version: 1,
    createdAt: '2026-09-01T08:00:00Z',
    ...over,
  };
}

/** A technical token as the API answers it (R-AUTH-045), with one live secret unless `over` says otherwise. */
export function sampleTechnicalToken(over: Partial<TechnicalToken> = {}): TechnicalToken {
  return {
    id: '00000000-0000-7000-8000-0000000000c1',
    name: 'nightly-mirror',
    description: 'The nightly mirror job',
    account: { reference: 'sa:ci-bot', level: 'instance', project: null, repository: null },
    state: 'active',
    secrets: [
      {
        id: '00000000-0000-7000-8000-0000000000c2',
        hint: 'qdr_sat_7Hq2',
        scope: { inherit: true, admin: false, repositories: [], system: [] },
        createdAt: '2026-10-01T10:00:00Z',
        expiresAt: '2027-01-01T10:00:00Z',
        revokedAt: null,
        lastUsedAt: null,
        rotatedFrom: null,
      },
    ],
    limit: null,
    createdAt: '2026-10-01T10:00:00Z',
    createdBy: 'ada',
    ...over,
  };
}

export const SECRET_VALUE = 'qdr_pat_ABCDEFGHIJKLMNOPQRSTUVWXYZ012345';

@Injectable()
export class FakeIdentityApi extends IdentityApi {
  readonly calls: string[] = [];
  /** The bodies of the user creates, in order. */
  readonly created: NewUser[] = [];
  /** Page size of the list fetchers, to exercise "Load more". */
  pageSize = 50;
  meResult: User | ApiError = sampleUser();
  userList: User[] = [
    sampleUser(),
    sampleUser({
      id: '00000000-0000-7000-8000-000000000002',
      username: 'bob',
      displayName: 'Bob Example',
      email: 'bob@example.com',
      isAdmin: false,
      adminVia: [],
      groups: [],
      status: 'disabled',
      disabledReason: 'admin',
    }),
  ];
  groupList: Group[] = [
    {
      id: '00000000-0000-7000-8000-000000000011',
      name: 'platform',
      description: 'Platform team',
      autoJoin: false,
      membersExternal: false,
      syncDetached: false,
      origin: 'admin',
      memberCount: 1,
      roles: ['repository-admin'],
      declaredRoles: [],
      createdAt: '2026-09-01T08:00:00Z',
    },
    {
      id: '00000000-0000-7000-8000-000000000012',
      name: 'team-web',
      description: 'Web team',
      autoJoin: false,
      membersExternal: false,
      syncDetached: true,
      origin: 'oidc',
      memberCount: 2,
      roles: [],
      declaredRoles: [],
      createdAt: '2026-09-01T08:00:00Z',
    },
    {
      id: '00000000-0000-7000-8000-000000000013',
      name: 'scim-sales',
      description: 'Managed by SCIM',
      autoJoin: false,
      membersExternal: false,
      syncDetached: false,
      origin: 'scim',
      memberCount: 0,
      roles: [],
      declaredRoles: [],
      createdAt: '2026-09-01T08:00:00Z',
    },
  ];
  members: Record<string, GroupMember[]> = {
    platform: [{ principal: 'alice', kind: 'user', sources: ['manual'] }],
    'team-web': [
      { principal: 'alice', kind: 'user', sources: ['oidc:corp'] },
      { principal: 'sa:ci-bot', kind: 'service_account', sources: ['manual', 'oidc:corp'] },
    ],
  };
  accounts: ServiceAccount[] = [sampleAccount()];
  failure: ApiError | null = null;
  keys: string[] = [];
  /** The `If-Match` of every guarded write, in order, for assertions. */
  readonly ifMatch: string[] = [];
  private readonly revisions = new Map<string, number>();

  /** The `ETag` the fake serves for `user:alice`, `group:platform` or `service-account:ci-bot`. */
  etagOf(key: string): string {
    return `"${this.revisions.get(key) ?? 1}"`;
  }

  /** Simulates a write by someone else: the stored revision moves on. */
  bumpRevision(key: string): void {
    this.revisions.set(key, (this.revisions.get(key) ?? 1) + 1);
  }

  /** The precondition of a PATCH: a stale tag is a 412 with the current one (Q-API-42). */
  private guard(key: string, etag: string): void {
    this.ifMatch.push(etag);
    if (etag !== this.etagOf(key)) throw problem(412, 'precondition_failed', { currentEtag: this.etagOf(key) });
    this.bumpRevision(key);
  }

  private fail(): void {
    if (this.failure) {
      const e = this.failure;
      this.failure = null;
      throw e;
    }
  }

  override async me(): Promise<User> {
    if (this.meResult instanceof ApiError) throw this.meResult;
    return this.meResult;
  }

  /**
   * The status of R-AUTH-044 as the server derives it: the user's own flag (`direct`) and each of its groups whose switch marks its
   * members external (`group:<name>`); the break-glass account never.
   */
  private derived(u: User): User {
    if (u.origin === 'system') return { ...u, external: false, isExternal: false, externalVia: [] };
    const marked = new Set(this.groupList.filter((g) => g.membersExternal).map((g) => g.name));
    const groups = [...new Set(u.groups.map((g) => g.name))].filter((n) => marked.has(n)).sort();
    const externalVia = [...(u.external ? ['direct'] : []), ...groups.map((n) => `group:${n}`)];
    return { ...u, isExternal: externalVia.length > 0, externalVia };
  }

  override users(filters: UserFilters): PageFetcher<User> {
    return (cursor, limit) =>
      arrayPages(() =>
        sorted(
          this.userList.map((u) => this.derived(u)).filter(
            (u) =>
              (!filters.q || [u.username, u.displayName, u.email].some((v) => v?.toLowerCase().includes(filters.q!.toLowerCase()))) &&
              (!filters.status || u.status === filters.status) &&
              (!filters.origin || u.origin === filters.origin) &&
              (filters.external === undefined || u.isExternal === filters.external),
          ),
          (u) => u.displayName || u.username,
          filters.sort,
        ),
      )(cursor, Math.min(limit, this.pageSize));
  }

  override async user(username: string): Promise<Versioned<User>> {
    const found = this.userList.find((u) => u.username === username);
    if (!found) throw problem(404, 'not_found');
    return { value: this.derived(found), etag: this.etagOf(`user:${username}`) };
  }

  override async createUser(body: NewUser, idempotencyKey: string): Promise<User> {
    this.fail();
    this.keys.push(idempotencyKey);
    this.calls.push(`createUser ${body.username}`);
    this.created.push(body);
    const created = sampleUser({
      id: `u-${body.username}`,
      username: body.username,
      email: body.email ?? null,
      displayName: body.displayName ?? null,
      external: body.external ?? false,
      origin: 'admin',
      isAdmin: false,
      adminVia: [],
      groups: [],
      identities: (body.identities ?? []).map((i) => ({ provider: i.provider, linked: !!i.subject })),
    });
    this.userList = [...this.userList, created];
    return this.derived(created);
  }

  override async updateUser(username: string, patch: UserPatch, etag: string): Promise<Versioned<User>> {
    this.fail();
    this.calls.push(`updateUser ${username} ${JSON.stringify(patch)}`);
    const current = (await this.user(username)).value;
    this.guard(`user:${username}`, etag);
    const next: User = {
      ...current,
      email: patch.email === undefined ? current.email : patch.email,
      displayName: patch.displayName === undefined ? current.displayName : patch.displayName,
      external: patch.external ?? current.external,
    };
    this.userList = this.userList.map((u) => (u.username === username ? next : u));
    return { value: this.derived(next), etag: this.etagOf(`user:${username}`) };
  }

  override async deleteUser(username: string): Promise<void> {
    this.fail();
    this.calls.push(`deleteUser ${username}`);
    this.userList = this.userList.filter((u) => u.username !== username);
  }

  override async disableUser(username: string, options: DisableOptions): Promise<void> {
    this.fail();
    this.calls.push(`disableUser ${username} revokeTokens=${options.revokeTokens}`);
    this.userList = this.userList.map((u) =>
      u.username === username ? { ...u, status: 'disabled', disabledReason: 'admin' } : u,
    );
  }

  override async enableUser(username: string): Promise<void> {
    this.fail();
    this.calls.push(`enableUser ${username}`);
    this.userList = this.userList.map((u) =>
      u.username === username ? { ...u, status: 'active', disabledReason: null } : u,
    );
  }

  override async changeUserGroups(
    username: string,
    change: MembershipChange,
  ): Promise<readonly UserGroupMembership[]> {
    this.fail();
    this.calls.push(`changeUserGroups ${username} +${(change.add ?? []).join(',')} -${(change.remove ?? []).join(',')}`);
    const current = (await this.user(username)).value;
    const kept = current.groups.filter((g) => !(change.remove ?? []).includes(g.name));
    const added = (change.add ?? []).map((name) => ({ name, source: 'manual' }));
    const groups = [...kept, ...added];
    this.userList = this.userList.map((u) => (u.username === username ? { ...u, groups } : u));
    return groups;
  }

  override async unlockUser(username: string): Promise<void> {
    this.calls.push(`unlockUser ${username}`);
    this.userList = this.userList.map((u) => (u.username === username ? { ...u, lockedUntil: null } : u));
  }

  /** The digest the next picture gets; each upload and each cut takes a new one, as a new image has a new digest. */
  avatarCounter = 0;
  /** The stored picture: its record without the address, and the whole of it. */
  avatarRecord: Omit<Avatar, 'url'> = { cut: { zoom: 2, x: 0.5, y: 0.5 }, width: 640, height: 480 };
  avatarSource = new Blob([new Uint8Array(8)], { type: 'image/png' });

  override async ownAvatar(): Promise<Versioned<Avatar>> {
    this.calls.push('ownAvatar');
    this.fail();
    return { value: { url: this.avatarAddress(), ...this.avatarRecord }, etag: `"${this.avatarCounter}"` };
  }

  override async ownAvatarSource(): Promise<Blob> {
    this.calls.push('ownAvatarSource');
    return this.avatarSource;
  }

  override async setAvatar(image: Blob, cut: Avatar['cut']): Promise<Avatar> {
    this.calls.push(`setAvatar ${image.type} ${image.size} ${cut.zoom} ${cut.x} ${cut.y}`);
    return this.newAvatar(cut);
  }

  override async recutAvatar(cut: Avatar['cut'], etag: string): Promise<Avatar> {
    this.calls.push(`recutAvatar ${etag} ${cut.zoom} ${cut.x} ${cut.y}`);
    return this.newAvatar(cut);
  }

  private avatarAddress(): string {
    return `/api/v1/avatars/${String(this.avatarCounter).padStart(64, 'a')}`;
  }

  private newAvatar(cut: Avatar['cut']): Avatar {
    this.fail();
    this.avatarCounter += 1;
    this.avatarRecord = { ...this.avatarRecord, cut };
    const avatarUrl = this.avatarAddress();
    const me = this.meResult instanceof ApiError ? sampleUser() : this.meResult;
    this.meResult = { ...me, avatarUrl };
    return { url: avatarUrl, ...this.avatarRecord };
  }

  override async removeAvatar(): Promise<void> {
    this.calls.push('removeAvatar');
    if (this.failure) {
      const e = this.failure;
      this.failure = null;
      throw e;
    }
    if (!(this.meResult instanceof ApiError)) this.meResult = { ...this.meResult, avatarUrl: null };
  }

  override async removeUserAvatar(username: string): Promise<void> {
    this.calls.push(`removeUserAvatar ${username}`);
    if (this.failure) {
      const e = this.failure;
      this.failure = null;
      throw e;
    }
    this.userList = this.userList.map((u) => (u.username === username ? { ...u, avatarUrl: null } : u));
  }

  override groups(filters: GroupFilters): PageFetcher<Group> {
    return (cursor, limit) =>
      arrayPages(() =>
        sorted(
          this.groupList.filter(
            (g) => (!filters.q || g.name.includes(filters.q)) && (!filters.origin || g.origin === filters.origin),
          ),
          (g) => g.name,
          filters.sort,
        ),
      )(cursor, Math.min(limit, this.pageSize));
  }

  override async group(name: string): Promise<Versioned<Group>> {
    const found = this.groupList.find((g) => g.name === name);
    if (!found) throw problem(404, 'not_found');
    return {
      value: { ...found, memberCount: (this.members[name] ?? []).length },
      etag: this.etagOf(`group:${name}`),
    };
  }

  override async createGroup(body: NewGroup, idempotencyKey: string): Promise<Group> {
    this.fail();
    this.keys.push(idempotencyKey);
    this.calls.push(`createGroup ${body.name}`);
    const created: Group = {
      id: `g-${body.name}`,
      name: body.name,
      description: body.description ?? '',
      autoJoin: body.autoJoin ?? false,
      membersExternal: false,
      syncDetached: false,
      origin: 'admin',
      memberCount: 0,
      roles: [],
      declaredRoles: [],
      createdAt: '2026-10-29T10:00:00Z',
    };
    this.groupList = [...this.groupList, created];
    return created;
  }

  override async updateGroup(name: string, patch: GroupPatch, etag: string): Promise<Versioned<Group>> {
    this.fail();
    this.calls.push(`updateGroup ${name} ${JSON.stringify(patch)}`);
    const current = (await this.group(name)).value;
    this.guard(`group:${name}`, etag);
    const next: Group = { ...current, ...patch };
    this.groupList = this.groupList.map((g) => (g.name === name ? next : g));
    if (patch.name && patch.name !== name) {
      this.members[patch.name] = this.members[name] ?? [];
    }
    return { value: next, etag: this.etagOf(`group:${name}`) };
  }

  override async deleteGroup(name: string): Promise<void> {
    this.fail();
    this.calls.push(`deleteGroup ${name}`);
    this.groupList = this.groupList.filter((g) => g.name !== name);
  }

  override groupMembers(name: string, source?: string): PageFetcher<GroupMember> {
    return (cursor, limit) =>
      arrayPages(() =>
        (this.members[name] ?? []).filter((m) => !source || m.sources.includes(source)),
      )(cursor, Math.min(limit, this.pageSize));
  }

  override async changeGroupMembers(
    name: string,
    change: GroupMembersChange,
  ): Promise<readonly GroupMember[]> {
    this.fail();
    this.calls.push(`changeGroupMembers ${name} +${(change.add ?? []).join(',')} -${(change.remove ?? []).join(',')}`);
    const list = this.members[name] ?? [];
    const removed = new Set(change.remove ?? []);
    const next = list.filter((m) => !removed.has(m.principal));
    for (const p of change.add ?? []) {
      next.push({
        principal: p,
        kind: p.startsWith('sa:') ? 'service_account' : 'user',
        sources: [change.source ?? 'manual'],
      });
    }
    this.members[name] = next;
    return next;
  }

  override serviceAccounts(filters: ServiceAccountFilters): PageFetcher<ServiceAccount> {
    return (cursor, limit) =>
      arrayPages(() =>
        sorted(
          this.accounts.filter(
            (a) =>
              (!filters.q || a.name.includes(filters.q)) &&
              (!filters.project || a.project === filters.project) &&
              (!filters.project || (a.repository ?? null) === (filters.repository ?? null)),
          ),
          (a) => a.name,
          filters.sort,
        ),
      )(
        cursor,
        Math.min(limit, this.pageSize),
      );
  }

  private at(a: ServiceAccount, name: string, project: string | null, repository: string | null): boolean {
    return a.name === name && a.project === project && (a.repository ?? null) === repository;
  }

  override async serviceAccount(
    name: string,
    project: string | null = null,
    repository: string | null = null,
  ): Promise<Versioned<ServiceAccount>> {
    const found = this.accounts.find((a) => this.at(a, name, project, repository));
    if (!found) throw problem(404, 'not_found');
    return { value: found, etag: this.etagOf(`service-account:${name}`) };
  }

  override async createServiceAccount(
    project: string | null,
    body: NewServiceAccount | NewRepositoryServiceAccount,
    idempotencyKey: string,
    repository: string | null = null,
  ): Promise<ServiceAccount> {
    this.fail();
    this.keys.push(idempotencyKey);
    const actions = 'actions' in body ? body.actions : undefined;
    this.calls.push(
      `createServiceAccount ${[project, repository, body.name].filter((p) => p).join('/')}${actions ? ` ${actions.join(',')}` : ''}`,
    );
    if (this.accounts.some((a) => this.at(a, body.name, project, repository))) throw problem(409, 'already_exists');
    const created = sampleAccount({
      id: `sa-${project ?? ''}-${repository ?? ''}-${body.name}`,
      name: body.name,
      project,
      repository,
      actions: repository ? (actions ?? ['read']) : null,
      description: body.description ?? '',
      createdAt: '2026-10-29T10:00:00Z',
    });
    this.accounts = [...this.accounts, created];
    return created;
  }

  override async updateServiceAccount(
    name: string,
    project: string | null,
    patch: { description?: string; actions?: RepositoryAction[] },
    etag: string,
    repository: string | null = null,
  ): Promise<Versioned<ServiceAccount>> {
    this.fail();
    this.calls.push(`updateServiceAccount ${name}${patch.actions ? ` ${patch.actions.join(',')}` : ''}`);
    const current = (await this.serviceAccount(name, project, repository)).value;
    this.guard(`service-account:${name}`, etag);
    const next = { ...current, ...patch };
    this.accounts = this.accounts.map((a) => (this.at(a, name, project, repository) ? next : a));
    return { value: next, etag: this.etagOf(`service-account:${name}`) };
  }

  override async deleteServiceAccount(name: string, project: string | null = null): Promise<void> {
    this.fail();
    this.calls.push(`deleteServiceAccount ${name}`);
    this.accounts = this.accounts.filter((a) => !(a.name === name && a.project === project));
  }

  override async disableServiceAccount(name: string, project: string | null, options: DisableOptions): Promise<void> {
    this.fail();
    this.calls.push(`disableServiceAccount ${name} revokeTokens=${options.revokeTokens}`);
    this.accounts = this.accounts.map((a) => (a.name === name && a.project === project ? { ...a, status: 'disabled' } : a));
  }

  override async enableServiceAccount(name: string, project: string | null = null): Promise<void> {
    this.calls.push(`enableServiceAccount ${name}`);
    this.accounts = this.accounts.map((a) => (a.name === name && a.project === project ? { ...a, status: 'active' } : a));
  }
}

@Injectable()
export class FakeTokensApi extends TokensApi {
  readonly calls: string[] = [];
  readonly keys: string[] = [];
  /** The findings of the scope a create answers with (Q-AUTHZ-459). */
  warnings: TokenWarning[] = [];
  pageSize = 50;
  tokenList: Token[] = [
    sampleToken(),
    sampleToken({
      id: '00000000-0000-7000-8000-0000000000a2',
      description: 'ci deploy',
      type: 'sat',
      owner: { kind: 'service_account', name: 'ci-bot' },
      expiresAt: null,
      state: 'revoked',
      revokedAt: '2026-10-10T10:00:00Z',
    }),
  ];
  /** Rejects the next write once. */
  failure: ApiError | null = null;
  lastFilters: TokenFilters | null = null;
  lastRequest: CreateTokenRequest | null = null;
  /** The answer of revocation by value: the token for an administrator, `null` for the empty 202. */
  revokedByValue: RevokedToken | null = { id: '00000000-0000-7000-8000-0000000000a1', owner: 'alice' };

  private fail(): void {
    if (this.failure) {
      const e = this.failure;
      this.failure = null;
      throw e;
    }
  }

  override async get(id: string): Promise<Token> {
    const t = this.tokenList.find((x) => x.id === id);
    if (!t) throw problem(404, 'not_found');
    return t;
  }

  override list(filters: TokenFilters): PageFetcher<Token> {
    this.lastFilters = filters;
    return (cursor, limit) =>
      arrayPages(() =>
        this.tokenList.filter(
          (t) =>
            (!filters.type || t.type === filters.type) &&
            (!filters.owner || filters.owner === 'me' || t.owner.name === filters.owner.replace('sa:', '')) &&
            (filters.state === 'all' || (filters.state ?? 'active') === t.state),
        ),
      )(cursor, Math.min(limit, this.pageSize));
  }

  private created(request: CreateTokenRequest, owner: Token['owner'], type: 'pat' | 'sat'): TokenCreated {
    this.lastRequest = request;
    const id = `00000000-0000-7000-8000-00000000b${this.keys.length}`;
    this.tokenList = [
      ...this.tokenList,
      sampleToken({ id, description: request.description, owner, type, scope: request.scope ?? {} }),
    ];
    return {
      id,
      type,
      token: SECRET_VALUE,
      hint: 'qdr_pat_ABCD',
      owner,
      description: request.description,
      scope: request.scope ?? { inherit: true },
      createdAt: '2026-10-29T10:00:00Z',
      expiresAt: null,
      selfRotatable: false,
      warnings: this.warnings,
    };
  }

  override async create(request: CreateTokenRequest, idempotencyKey: string): Promise<TokenCreated> {
    this.fail();
    this.keys.push(idempotencyKey);
    this.calls.push(`create ${request.description}`);
    return this.created(request, { kind: 'user', name: 'alice' }, 'pat');
  }

  /** The repositories whose clients need an index of the whole repository, as a Debian repository's (R-AUTHZ-045). */
  wholeIndexRepositories = ['deb-internal'];
  /** The scopes the form asked about, in order. */
  readonly validated: TokenScope[] = [];
  /** The service account each question named, null for the caller. */
  readonly validatedFor: (TokenScopeAccount | null)[] = [];

  /** As the server: a grant that reads one of wholeIndexRepositories and narrows by package is warned at its element. */
  override async validateScope(scope: TokenScope, account: TokenScopeAccount | null = null): Promise<TokenScopeValidation> {
    this.validated.push(scope);
    this.validatedFor.push(account);
    const warnings: TokenWarning[] = [];
    (scope.repositories ?? []).forEach((g, i) => {
      const narrowed = (g.packages?.include?.length ?? 0) + (g.packages?.exclude?.length ?? 0) > 0;
      const whole = g.repositories.some((r) => this.wholeIndexRepositories.includes(r.split('/').pop() ?? ''));
      if (narrowed && whole && g.actions.includes('read')) {
        warnings.push({ code: 'package_patterns_hide_index', pointer: `/scope/repositories/${i}`, detail: 'no index' });
      }
    });
    return { warnings };
  }

  override async rotate(id: string, overlapSeconds: number, idempotencyKey: string): Promise<TokenCreated> {
    this.fail();
    this.keys.push(idempotencyKey);
    this.calls.push(`rotate ${id} overlap=${overlapSeconds}`);
    const old = this.tokenList.find((t) => t.id === id);
    return this.created(
      { description: old?.description ?? 'rotated', selfRotatable: false },
      old?.owner ?? { kind: 'user', name: 'alice' },
      'pat',
    );
  }

  override async revoke(id: string): Promise<void> {
    this.fail();
    this.calls.push(`revoke ${id}`);
    this.tokenList = this.tokenList.map((t) => (t.id === id ? { ...t, state: 'revoked' } : t));
  }

  override async revokeByValue(value: string): Promise<RevokedToken | null> {
    this.fail();
    this.calls.push(`revokeByValue ${value.length}`);
    return this.revokedByValue;
  }

  override async revokeAllOfUser(username: string): Promise<void> {
    this.calls.push(`revokeAllOfUser ${username}`);
  }

  override async revokeAllOfServiceAccount(name: string): Promise<void> {
    this.calls.push(`revokeAllOfServiceAccount ${name}`);
  }

  override async revokeAllOwn(): Promise<void> {
    this.calls.push('revokeAllOwn');
  }
}

/** The technical tokens of the accounts (R-AUTH-045), keyed by the account's reference; every write is in `calls`. */
@Injectable()
export class FakeTechnicalTokensApi extends TechnicalTokensApi {
  readonly calls: string[] = [];
  readonly keys: string[] = [];
  tokens: Record<string, TechnicalToken[]> = { 'sa:ci-bot': [sampleTechnicalToken()] };
  failure: ApiError | null = null;

  private ref(a: AccountAddress): string {
    return `sa:${[a.project, a.repository, a.name].filter((p) => p).join('/')}`;
  }

  private fail(): void {
    const f = this.failure;
    if (f) {
      this.failure = null;
      throw f;
    }
  }

  /** The findings of the scope a create answers with (Q-AUTHZ-459). */
  warnings: TokenWarning[] = [];

  private created(t: TechnicalToken): TechnicalTokenCreated {
    return { ...t, token: SECRET_VALUE.replace('qdr_pat_', 'qdr_sat_'), secretId: t.secrets[0]?.id ?? t.id, warnings: this.warnings };
  }

  /** The account of the last list, for assertions. */
  lastList: AccountAddress | null = null;
  /** The last create's request, for assertions. */
  lastRequest: NewTechnicalToken | null = null;

  override async list(account: AccountAddress): Promise<readonly TechnicalToken[]> {
    this.fail();
    this.lastList = account;
    return this.tokens[this.ref(account)] ?? [];
  }

  override async create(account: AccountAddress, request: NewTechnicalToken, idempotencyKey: string): Promise<TechnicalTokenCreated> {
    this.fail();
    this.keys.push(idempotencyKey);
    this.calls.push(`create ${this.ref(account)} ${request.name}`);
    this.lastRequest = request;
    const list = this.tokens[this.ref(account)] ?? [];
    if (list.some((t) => t.name === request.name)) throw problem(409, 'already_exists');
    const level = account.repository ? 'repository' : account.project ? 'project' : 'instance';
    const t = sampleTechnicalToken({
      id: `tt-${request.name}`,
      name: request.name,
      description: request.description ?? '',
      account: { reference: this.ref(account), level, project: account.project, repository: account.repository },
    });
    this.tokens[this.ref(account)] = [...list, t];
    return this.created(t);
  }

  override async newSecret(
    account: AccountAddress,
    tokenName: string,
    _request: NewTechnicalTokenSecret,
    idempotencyKey: string,
  ): Promise<TechnicalTokenCreated> {
    this.fail();
    this.keys.push(idempotencyKey);
    this.calls.push(`newSecret ${this.ref(account)} ${tokenName}`);
    const list = this.tokens[this.ref(account)] ?? [];
    const found = list.find((t) => t.name === tokenName);
    if (!found) throw problem(404, 'not_found');
    if (found.state === 'active') throw problem(409, 'technical_token_active');
    const next: TechnicalToken = { ...found, state: 'active', secrets: sampleTechnicalToken().secrets };
    this.tokens[this.ref(account)] = list.map((t) => (t.name === tokenName ? next : t));
    return this.created(next);
  }

  override async get(account: AccountAddress, tokenName: string): Promise<Versioned<TechnicalToken>> {
    this.fail();
    this.calls.push(`get ${this.ref(account)} ${tokenName}`);
    const found = (this.tokens[this.ref(account)] ?? []).find((t) => t.name === tokenName);
    if (!found) throw problem(404, 'not_found');
    return { value: found, etag: '"1"' };
  }

  override async update(account: AccountAddress, tokenName: string, description: string): Promise<Versioned<TechnicalToken>> {
    this.fail();
    this.calls.push(`update ${this.ref(account)} ${tokenName}`);
    const list = this.tokens[this.ref(account)] ?? [];
    const found = list.find((t) => t.name === tokenName);
    if (!found) throw problem(404, 'not_found');
    const next = { ...found, description };
    this.tokens[this.ref(account)] = list.map((t) => (t.name === tokenName ? next : t));
    return { value: next, etag: '"2"' };
  }

  override async remove(account: AccountAddress, tokenName: string): Promise<void> {
    this.fail();
    this.calls.push(`remove ${this.ref(account)} ${tokenName}`);
    this.tokens[this.ref(account)] = (this.tokens[this.ref(account)] ?? []).filter((t) => t.name !== tokenName);
  }
}

@Injectable()
export class FakeSessionsApi extends SessionsApi {
  readonly calls: string[] = [];
  list: UserSession[] = [
    {
      id: '00000000-0000-7000-8000-0000000000c1',
      createdAt: '2026-10-29T08:00:00Z',
      lastSeenAt: '2026-10-29T09:00:00Z',
      createdAddr: '192.0.2.10',
      userAgent: 'Firefox 140',
      authMethod: 'oidc',
      providerId: 'corp',
      current: true,
    },
    {
      id: '00000000-0000-7000-8000-0000000000c2',
      createdAt: '2026-10-28T08:00:00Z',
      lastSeenAt: '2026-10-28T09:00:00Z',
      createdAddr: '192.0.2.11',
      userAgent: 'Safari 19',
      authMethod: 'oidc',
      providerId: 'corp',
      current: false,
    },
  ];

  override async own(): Promise<readonly UserSession[]> {
    return this.list;
  }

  override async endOwn(id: string): Promise<void> {
    this.calls.push(`endOwn ${id}`);
    this.list = this.list.filter((s) => s.id !== id);
  }

  override async endOwnAll(keepCurrent: boolean): Promise<void> {
    this.calls.push(`endOwnAll keepCurrent=${keepCurrent}`);
    this.list = keepCurrent ? this.list.filter((s) => s.current) : [];
  }

  override async ofUser(username: string): Promise<readonly UserSession[]> {
    this.calls.push(`ofUser ${username}`);
    return this.list.map((s) => ({ ...s, current: false }));
  }

  override async endAllOfUser(username: string): Promise<void> {
    this.calls.push(`endAllOfUser ${username}`);
    this.list = [];
  }
}

export function sampleAuthSettings(): LoadedAuthSettings {
  const lifetimes = { defaultTTLSeconds: 7_776_000, maxTTLSeconds: 31_536_000 };
  return {
    etag: '"100"',
    settings: {
      tokens: { pat: lifetimes, sat: lifetimes, expiryNoticeSeconds: 604_800 },
      ceilings: {
        tokens: { pat: lifetimes, sat: lifetimes, expiryNoticeSeconds: 604_800 },
      },
      status: {
        providers: [{ id: 'corp', displayName: 'Corporate SSO', available: true }],
        breakGlass: {
          enabled: true,
          username: 'admin',
          passwordStatus: 'ok',
          lockedUntil: null,
          lockout: { threshold: 5, windowSeconds: 900, durationSeconds: 900 },
          rpId: 'quader.example.com',
          securityKeys: [],
        },
        sessions: {
          idleTimeoutSeconds: 3600,
          absoluteTimeoutSeconds: 43_200,
          maxPerUser: 20,
          recentAuthWindowSeconds: 3600,
        },
        clients: { basicEnabled: true, npmLegacyLogin: true, npmLogoutRevokes: true },
        // The configuration's defaults: one year, and one year and a month (R-BAS-004).
        bastionTokens: { defaultTTLSeconds: 31_536_000, maxTTLSeconds: 34_128_000 },
        cliLogin: {
          npmWebLogin: true,
          ttlSeconds: 600,
          tokenTtlSeconds: 2_592_000,
          pollBinding: { mode: 'network', ipv4Prefix: 24, ipv6Prefix: 56, equivalentRanges: [] },
          warnings: [],
        },
        scim: {
          enabled: false,
          endpoint: 'https://quader.example.com/api/v1/scim/v2',
          loginProvider: '',
          linkBy: 'username',
          token: null,
          lastRequestAt: null,
          users: 0,
          groups: 0,
        },
      },
    },
  };
}

/** SCIM provisioning switched on in the sample (R-AUTH-039): the connector's token issued on the page, or declared in the Helm values. */
export function sampleScim(token: 'issued' | 'declared' | 'none' = 'issued', over: Partial<AuthSettingsScim> = {}): AuthSettingsScim {
  const tokens = {
    issued: { declared: false, secretName: null, hint: 'qdr_sat_…Xy3', createdAt: '2026-12-01T09:00:00Z', expiresAt: '2027-12-01T09:00:00Z' },
    declared: { declared: true, secretName: 'quader-scim-token', hint: 'qdr_sat_…Ab7', createdAt: '2026-12-01T09:00:00Z', expiresAt: null },
    none: null,
  };
  return {
    enabled: true,
    endpoint: 'https://quader.example.com/api/v1/scim/v2',
    loginProvider: 'corp',
    linkBy: 'username',
    token: tokens[token],
    lastRequestAt: token === 'none' ? null : '2026-12-06T09:40:00Z',
    users: 412,
    groups: 37,
    ...over,
  };
}

/** The sample settings with another SCIM status. */
export function authSettingsWithScim(scim: AuthSettingsScim): LoadedAuthSettings {
  const s = sampleAuthSettings();
  return { ...s, settings: { ...s.settings, status: { ...s.settings.status, scim } } };
}

@Injectable()
export class FakeAuthSettingsApi extends AuthSettingsApi {
  stored = sampleAuthSettings();
  readonly patches: { patch: AuthSettingsPatch; etag: string }[] = [];
  failure: ApiError | null = null;
  /** The loads, the page's first and its live reads (R-UI-213). */
  loads = 0;
  /** Answers every load while set. */
  loadFailure: ApiError | null = null;
  /** The issues of the SCIM token; `issueFailure` answers the next one. */
  issues = 0;
  issueFailure: ApiError | null = null;

  override async issueScimToken(): Promise<ScimTokenIssued> {
    this.issues++;
    if (this.issueFailure) {
      const e = this.issueFailure;
      this.issueFailure = null;
      throw e;
    }
    const scim = this.stored.settings.status.scim;
    if (!scim.enabled) throw problem(409, 'conflict');
    if (scim.token?.declared) throw problem(409, 'managed_by_config');
    const value = `qdr_sat_${'n'.repeat(44)}${this.issues}`;
    const issued: ScimTokenIssued = { id: `00000000-0000-7000-8000-00000000050${this.issues}`, value, hint: `qdr_sat_…${value.slice(-3)}`, expiresAt: '2027-12-06T09:00:00Z' };
    const token = { declared: false, secretName: null, hint: issued.hint, createdAt: '2026-12-06T10:00:00Z', expiresAt: issued.expiresAt };
    const settings = this.stored.settings;
    this.stored = { ...this.stored, settings: { ...settings, status: { ...settings.status, scim: { ...scim, token } } } };
    return issued;
  }

  override async load(): Promise<LoadedAuthSettings> {
    this.loads++;
    if (this.loadFailure) throw this.loadFailure;
    return this.stored;
  }

  override async patch(patch: AuthSettingsPatch, etag: string): Promise<LoadedAuthSettings> {
    this.patches.push({ patch, etag });
    if (this.failure) {
      const e = this.failure;
      this.failure = null;
      throw e;
    }
    if (etag !== this.stored.etag) {
      throw problem(412, 'precondition_failed', { currentEtag: this.stored.etag });
    }
    const s = this.stored.settings;
    this.stored = {
      etag: `"${Number.parseInt(this.stored.etag.replaceAll('"', ''), 10) + 1}"`,
      settings: {
        ...s,
        tokens: {
          pat: { ...s.tokens.pat, ...patch.tokens?.pat },
          sat: { ...s.tokens.sat, ...patch.tokens?.sat },
          expiryNoticeSeconds: patch.tokens?.expiryNoticeSeconds ?? s.tokens.expiryNoticeSeconds,
        },
      },
    };
    return this.stored;
  }
}

export function samplePolicy(over: Partial<PermissionPolicy> = {}): PermissionPolicy {
  return {
    name: 'team-web-publish',
    description: 'Team web publishes its npm scope',
    resourceType: 'repository',
    project: null,
    resources: {
      repositories: ['npm-internal'],
      packages: { include: ['@team-web/*'], exclude: [] },
      paths: { include: [], exclude: [] },
    },
    entries: [{ principal: 'group:team-web', actions: ['annotate', 'deploy', 'read'] }],
    inert: false,
    warnings: [],
    version: 3,
    createdAt: '2026-09-01T08:00:00Z',
    createdBy: 'user:alice',
    updatedAt: '2026-10-01T08:00:00Z',
    updatedBy: 'user:alice',
    ...over,
  };
}

@Injectable()
export class FakePolicyApi extends PolicyApi {
  readonly calls: string[] = [];
  readonly keys: string[] = [];
  readonly validated: PermissionPolicyInput[] = [];
  policies: PermissionPolicy[] = [samplePolicy()];
  /** What `validate` answers; a function so that a test can look at the input. */
  validation: (input: PermissionPolicyInput) => PolicyValidation = () => ({
    valid: true,
    errors: [],
    warnings: [],
    covers: ['npm-internal'],
    virtualOnly: false,
  });
  failure: ApiError | null = null;

  private fail(): void {
    if (this.failure) {
      const e = this.failure;
      this.failure = null;
      throw e;
    }
  }

  override list(filters: PolicyFilters): PageFetcher<PermissionPolicy> {
    return arrayPages(() =>
      sorted(
        this.policies.filter(
          (p) =>
            (!filters.principal || p.entries.some((e) => e.principal === filters.principal)) &&
            (!filters.repository || (p.resources.repositories ?? []).includes(filters.repository)) &&
            (!filters.project || p.project === filters.project),
        ),
        (p) => p.name,
        filters.sort,
      ),
    );
  }

  override async load(name: string, project: string | null = null): Promise<LoadedPolicy> {
    const p = this.policies.find((x) => x.name === name && x.project === project);
    if (!p) throw problem(404, 'not_found');
    return { policy: p, etag: `"${p.version}"` };
  }

  override async create(project: string | null, input: PermissionPolicyInput, idempotencyKey: string): Promise<LoadedPolicy> {
    this.fail();
    this.keys.push(idempotencyKey);
    this.calls.push(`create ${input.name}`);
    if (this.policies.some((p) => p.name === input.name && p.project === project)) throw problem(409, 'already_exists');
    const policy = samplePolicy({
      name: input.name ?? '',
      project,
      description: input.description ?? '',
      resources: input.resources ?? {},
      entries: input.entries ?? [],
      version: 1,
    });
    this.policies = [...this.policies, policy];
    return { policy, etag: '"1"' };
  }

  override async replace(name: string, project: string | null, input: PermissionPolicyInput, etag: string): Promise<LoadedPolicy> {
    this.fail();
    this.calls.push(`replace ${name} ${etag}`);
    const current = await this.load(name, project);
    if (current.etag !== etag) {
      throw problem(412, 'precondition_failed', { currentEtag: current.etag });
    }
    const policy = samplePolicy({
      ...current.policy,
      description: input.description ?? '',
      resources: input.resources ?? {},
      entries: input.entries ?? [],
      version: current.policy.version + 1,
    });
    this.policies = this.policies.map((p) => (p.name === name && p.project === project ? policy : p));
    return { policy, etag: `"${policy.version}"` };
  }

  override async delete(name: string, project: string | null, etag?: string): Promise<void> {
    this.fail();
    this.calls.push(`delete ${name} ${etag ?? ''}`);
    this.policies = this.policies.filter((p) => !(p.name === name && p.project === project));
  }

  override async validate(input: PermissionPolicyInput): Promise<PolicyValidation> {
    this.validated.push(input);
    return this.validation(input);
  }
}

export const ROLES: readonly Role[] = [
  { name: 'admin', capabilities: ['content:bypass', 'identities:write', 'roles:write'] },
  { name: 'security-admin', capabilities: ['identities:read', 'tokens:revoke'] },
  { name: 'auditor', capabilities: ['audit:read', 'policies:read', 'roles:read'] },
  { name: 'repository-admin', capabilities: ['repositories:write-config'] },
  { name: 'webhook-admin', capabilities: ['webhooks:write'] },
];

@Injectable()
export class FakeRolesApi extends RolesApi {
  readonly calls: string[] = [];
  bindingList: RoleBinding[] = [
    { role: 'admin', principal: 'group:platform', grantedAt: '2026-09-01T08:00:00Z', grantedBy: '', source: 'api' },
    { role: 'auditor', principal: 'user:bob', grantedAt: '2026-09-02T08:00:00Z', grantedBy: 'user:alice', source: 'api' },
  ];
  failure: ApiError | null = null;

  override async roles(): Promise<readonly Role[]> {
    return ROLES;
  }

  override bindings(filters: RoleBindingFilters): PageFetcher<RoleBinding> {
    return arrayPages(() =>
      this.bindingList.filter(
        (b) => (!filters.role || b.role === filters.role) && (!filters.principal || b.principal === filters.principal),
      ),
    );
  }

  override async bind(role: RoleName, principal: string): Promise<RoleBinding> {
    if (this.failure) {
      const e = this.failure;
      this.failure = null;
      throw e;
    }
    this.calls.push(`bind ${role} ${principal}`);
    const binding: RoleBinding = {
      role,
      principal,
      grantedAt: '2026-10-29T10:00:00Z',
      grantedBy: 'user:alice',
      source: 'api',
    };
    this.bindingList = [...this.bindingList, binding];
    return binding;
  }

  override async unbind(role: RoleName, principal: string): Promise<void> {
    if (this.failure) {
      const e = this.failure;
      this.failure = null;
      throw e;
    }
    this.calls.push(`unbind ${role} ${principal}`);
    this.bindingList = this.bindingList.filter((b) => !(b.role === role && b.principal === principal));
  }
}

export function provideAccessFakes(): Provider[] {
  return [
    { provide: IdentityApi, useClass: FakeIdentityApi },
    { provide: TokensApi, useClass: FakeTokensApi },
    { provide: TechnicalTokensApi, useClass: FakeTechnicalTokensApi },
    { provide: SessionsApi, useClass: FakeSessionsApi },
    { provide: CiAccountsApi, useClass: FakeCiAccountsApi },
    { provide: AuthSettingsApi, useClass: FakeAuthSettingsApi },
    { provide: PolicyApi, useClass: FakePolicyApi },
    { provide: RolesApi, useClass: FakeRolesApi },
    // The draft explainer depends on the identity service only, so it runs on the fakes as is.
    { provide: PolicyExplainer, useClass: DraftPolicyExplainer },
  ];
}
