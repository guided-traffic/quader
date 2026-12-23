import { Injectable, forwardRef, inject } from '@angular/core';
import { ApiClient } from './client';
import { PageFetcher } from './pagination';
import { cleanQuery, seg } from './query';
import { Versioned } from './repositories-api';
import { Schema, SortOf } from './types';

/*
 * Users, groups and service accounts (R-AUTH-016, R-AUTH-018, R-AUTH-020; docs/developer/identity.md).
 * The shapes are the generated ones. A user, a group and a service account carry an `ETag`
 * (Q-API-42, Q-API-43): the reads return it with the body, a PATCH is a merge patch of the members
 * it names (R-API-013) sent with the loaded tag, and a stale tag is a 412 that opens the conflict
 * dialog. Membership changes, disable, enable and unlock carry no tag; disable, enable and unlock
 * answer 204 and the screens read the record again.
 */

export type User = Schema<'User'>;
/** The picture of a user, a project or a repository with its cut (R-API-055). */
export type Avatar = Schema<'Avatar'>;
export type NewUser = Schema<'NewUser'>;
export type UserPatch = Schema<'UserPatch'>;
export type Group = Schema<'Group'>;
export type NewGroup = Schema<'NewGroup'>;
export type GroupPatch = Schema<'GroupPatch'>;
export type GroupMember = Schema<'GroupMember'>;
export type ServiceAccount = Schema<'ServiceAccount'>;
export type NewServiceAccount = Schema<'NewServiceAccount'>;
export type NewRepositoryServiceAccount = Schema<'NewRepositoryServiceAccount'>;
/** The actions a repository's service account holds on its repository (R-AUTHZ-039). */
export type RepositoryAction = NonNullable<NewRepositoryServiceAccount['actions']>[number];
export type MembershipChange = Schema<'MembershipChange'>;
export type UserGroupMembership = Schema<'UserGroupMembership'>;

export type UserSort = SortOf<'/api/v1/users'>;
export type GroupSort = SortOf<'/api/v1/groups'>;
/** The sorts of the administration's list of every account. */
export type ServiceAccountSort = SortOf<'/api/v1/service-accounts'>;

export interface UserFilters {
  readonly q?: string;
  readonly status?: 'active' | 'disabled' | 'locked';
  readonly origin?: User['origin'];
  readonly group?: string;
  readonly admin?: boolean;
  /** `true` keeps the external users (own flag or a group that marks its members external), `false` the internal ones (R-AUTH-044). */
  readonly external?: boolean;
  /** The name the list shows, `name` (default) or `-name` (R-UI-024, Q-UI-2610). */
  readonly sort?: UserSort;
}

export interface GroupFilters {
  readonly q?: string;
  readonly origin?: Group['origin'];
  /** `name` (default) or `-name`. */
  readonly sort?: GroupSort;
}

/** The administration's list of every account (`/api/v1/service-accounts`). */
interface EveryServiceAccount {
  readonly q?: string;
  readonly project?: undefined;
  readonly repository?: undefined;
  /** `name` (default) or `-name`. */
  readonly sort?: ServiceAccountSort;
}

/** The accounts of one project or of one repository, whose lists have one order. */
interface ServiceAccountsOfProject {
  readonly q?: string;
  /** A project key: the service accounts of that project (R-AUTHZ-026). */
  readonly project: string;
  /** The service accounts of that repository of the project (R-AUTH-046). */
  readonly repository?: string;
  readonly sort?: SortOf<'/api/v1/projects/{projectKey}/service-accounts'> & SortOf<'/api/v1/projects/{projectKey}/repositories/{repoKey}/service-accounts'>;
}

export type ServiceAccountFilters = EveryServiceAccount | ServiceAccountsOfProject;

export interface DisableOptions {
  readonly reason?: string;
  readonly revokeTokens?: boolean;
}

export interface GroupMembersChange {
  readonly add?: readonly string[];
  readonly remove?: readonly string[];
  readonly source?: 'manual' | 'auto';
}

@Injectable({ providedIn: 'root', useClass: forwardRef(() => HttpIdentityApi) })
export abstract class IdentityApi {
  abstract me(): Promise<User>;

  abstract users(filters: UserFilters): PageFetcher<User>;
  abstract user(username: string): Promise<Versioned<User>>;
  abstract createUser(body: NewUser, idempotencyKey: string): Promise<User>;
  abstract updateUser(username: string, patch: UserPatch, etag: string): Promise<Versioned<User>>;
  abstract deleteUser(username: string): Promise<void>;
  abstract disableUser(username: string, options: DisableOptions): Promise<void>;
  abstract enableUser(username: string): Promise<void>;
  abstract changeUserGroups(
    username: string,
    change: MembershipChange,
  ): Promise<readonly UserGroupMembership[]>;
  abstract unlockUser(username: string): Promise<void>;
  /** The caller's picture with its cut (R-API-055); a 404 without one. */
  abstract ownAvatar(): Promise<Versioned<Avatar>>;
  /** The whole picture the avatar is cut from, which only its user reads. */
  abstract ownAvatarSource(): Promise<Blob>;
  /** Sets the caller's avatar to a cut of the image; answers the picture, whose `url` is the new `avatarUrl` of the user. */
  abstract setAvatar(image: Blob, cut: Avatar['cut']): Promise<Avatar>;
  /** Cuts the avatar anew from the whole picture the server keeps. */
  abstract recutAvatar(cut: Avatar['cut'], etag: string): Promise<Avatar>;
  /** Removes the caller's avatar; also when there is none. */
  abstract removeAvatar(): Promise<void>;
  /** Removes another user's avatar (moderation, `identities:write`). */
  abstract removeUserAvatar(username: string): Promise<void>;

  abstract groups(filters: GroupFilters): PageFetcher<Group>;
  abstract group(name: string): Promise<Versioned<Group>>;
  abstract createGroup(body: NewGroup, idempotencyKey: string): Promise<Group>;
  abstract updateGroup(name: string, patch: GroupPatch, etag: string): Promise<Versioned<Group>>;
  abstract deleteGroup(name: string): Promise<void>;
  abstract groupMembers(name: string, source?: string): PageFetcher<GroupMember>;
  abstract changeGroupMembers(name: string, change: GroupMembersChange): Promise<readonly GroupMember[]>;

  abstract serviceAccounts(filters: ServiceAccountFilters): PageFetcher<ServiceAccount>;
  /**
   * A service account is addressed by its bare name, its project, `null` for an instance-wide account (R-AUTHZ-026), and the
   * key of its repository for an account of a repository (R-AUTH-046); so it is in every method below.
   */
  abstract serviceAccount(name: string, project: string | null, repository?: string | null): Promise<Versioned<ServiceAccount>>;
  abstract createServiceAccount(
    project: string | null,
    body: NewServiceAccount | NewRepositoryServiceAccount,
    idempotencyKey: string,
    repository?: string | null,
  ): Promise<ServiceAccount>;
  abstract updateServiceAccount(
    name: string,
    project: string | null,
    patch: { description?: string; actions?: RepositoryAction[] },
    etag: string,
    repository?: string | null,
  ): Promise<Versioned<ServiceAccount>>;
  abstract deleteServiceAccount(name: string, project: string | null, repository?: string | null): Promise<void>;
  abstract disableServiceAccount(
    name: string,
    project: string | null,
    options: DisableOptions,
    repository?: string | null,
  ): Promise<void>;
  abstract enableServiceAccount(name: string, project: string | null, repository?: string | null): Promise<void>;
}

function versioned<T>(r: { readonly body: T; readonly etag: string | null }): Versioned<T> {
  return { value: r.body, etag: r.etag ?? '' };
}

@Injectable()
export class HttpIdentityApi extends IdentityApi {
  private readonly client = inject(ApiClient);

  override async me(): Promise<User> {
    return (await this.client.get('/api/v1/users/me')).body;
  }

  override users(filters: UserFilters): PageFetcher<User> {
    return this.client.page<User>('/api/v1/users', cleanQuery(filters));
  }

  override async user(username: string): Promise<Versioned<User>> {
    return versioned(await this.client.getJson<User>(`/api/v1/users/${seg(username)}`));
  }

  override async createUser(body: NewUser, idempotencyKey: string): Promise<User> {
    return (await this.client.post<User>('/api/v1/users', body, { idempotencyKey })).body;
  }

  override async updateUser(username: string, patch: UserPatch, etag: string): Promise<Versioned<User>> {
    return versioned(await this.client.patch<User>(`/api/v1/users/${seg(username)}`, patch, etag));
  }

  override async deleteUser(username: string): Promise<void> {
    await this.client.delete(`/api/v1/users/${seg(username)}`);
  }

  override async disableUser(username: string, options: DisableOptions): Promise<void> {
    await this.client.post(`/api/v1/users/${seg(username)}/disable`, options);
  }

  override async enableUser(username: string): Promise<void> {
    await this.client.post(`/api/v1/users/${seg(username)}/enable`);
  }

  override async changeUserGroups(
    username: string,
    change: MembershipChange,
  ): Promise<readonly UserGroupMembership[]> {
    const r = await this.client.patchJson<{ groups: UserGroupMembership[] }>(
      `/api/v1/users/${seg(username)}/groups`,
      change,
    );
    return r.body.groups;
  }

  override async unlockUser(username: string): Promise<void> {
    await this.client.post(`/api/v1/users/${seg(username)}/unlock`);
  }

  override async ownAvatar(): Promise<Versioned<Avatar>> {
    return versioned(await this.client.getJson<Avatar>('/api/v1/users/me/avatar'));
  }

  override async ownAvatarSource(): Promise<Blob> {
    return (await this.client.getBlob('/api/v1/users/me/avatar/source')).body;
  }

  override async setAvatar(image: Blob, { zoom, x, y }: Avatar['cut']): Promise<Avatar> {
    return (await this.client.putBlob<Avatar>('/api/v1/users/me/avatar', image, { zoom, x, y })).body;
  }

  override async recutAvatar(cut: Avatar['cut'], etag: string): Promise<Avatar> {
    return (await this.client.patch<Avatar>('/api/v1/users/me/avatar', { cut }, etag)).body;
  }

  override async removeAvatar(): Promise<void> {
    await this.client.delete('/api/v1/users/me/avatar');
  }

  override async removeUserAvatar(username: string): Promise<void> {
    await this.client.delete(`/api/v1/users/${seg(username)}/avatar`);
  }

  override groups(filters: GroupFilters): PageFetcher<Group> {
    return this.client.page<Group>('/api/v1/groups', cleanQuery(filters));
  }

  override async group(name: string): Promise<Versioned<Group>> {
    return versioned(await this.client.getJson<Group>(`/api/v1/groups/${seg(name)}`));
  }

  override async createGroup(body: NewGroup, idempotencyKey: string): Promise<Group> {
    return (await this.client.post<Group>('/api/v1/groups', body, { idempotencyKey })).body;
  }

  override async updateGroup(name: string, patch: GroupPatch, etag: string): Promise<Versioned<Group>> {
    return versioned(await this.client.patch<Group>(`/api/v1/groups/${seg(name)}`, patch, etag));
  }

  override async deleteGroup(name: string): Promise<void> {
    await this.client.delete(`/api/v1/groups/${seg(name)}`);
  }

  override groupMembers(name: string, source?: string): PageFetcher<GroupMember> {
    return this.client.page<GroupMember>(`/api/v1/groups/${seg(name)}/members`, cleanQuery({ source }));
  }

  override async changeGroupMembers(
    name: string,
    change: GroupMembersChange,
  ): Promise<readonly GroupMember[]> {
    const r = await this.client.patchJson<{ items: GroupMember[] }>(
      `/api/v1/groups/${seg(name)}/members`,
      change,
    );
    return r.body.items;
  }

  /**
   * The accounts of one project are listed under the project, `GET /api/v1/projects/{projectKey}/service-accounts`, which an
   * Owner of the project may call; the instance-wide list needs `identities:read` (R-AUTHZ-026, UI-A-41). As the policies.
   */
  override serviceAccounts(filters: ServiceAccountFilters): PageFetcher<ServiceAccount> {
    const { project, repository, ...rest } = filters;
    if (project) {
      return this.client.page<ServiceAccount>(serviceAccountsUrl(project, repository ?? null), cleanQuery(rest));
    }
    return this.client.page<ServiceAccount>('/api/v1/service-accounts', cleanQuery(rest));
  }

  override async serviceAccount(name: string, project: string | null, repository: string | null = null): Promise<Versioned<ServiceAccount>> {
    return versioned(await this.client.getJson<ServiceAccount>(serviceAccountUrl(name, project, repository)));
  }

  override async createServiceAccount(
    project: string | null,
    body: NewServiceAccount | NewRepositoryServiceAccount,
    idempotencyKey: string,
    repository: string | null = null,
  ): Promise<ServiceAccount> {
    const url = project ? serviceAccountsUrl(project, repository) : '/api/v1/service-accounts';
    return (await this.client.post<ServiceAccount>(url, body, { idempotencyKey })).body;
  }

  override async updateServiceAccount(
    name: string,
    project: string | null,
    patch: { description?: string; actions?: RepositoryAction[] },
    etag: string,
    repository: string | null = null,
  ): Promise<Versioned<ServiceAccount>> {
    return versioned(await this.client.patch<ServiceAccount>(serviceAccountUrl(name, project, repository), patch, etag));
  }

  override async deleteServiceAccount(name: string, project: string | null, repository: string | null = null): Promise<void> {
    await this.client.delete(serviceAccountUrl(name, project, repository));
  }

  override async disableServiceAccount(
    name: string,
    project: string | null,
    options: DisableOptions,
    repository: string | null = null,
  ): Promise<void> {
    await this.client.post(`${serviceAccountUrl(name, project, repository)}/disable`, options);
  }

  override async enableServiceAccount(name: string, project: string | null, repository: string | null = null): Promise<void> {
    await this.client.post(`${serviceAccountUrl(name, project, repository)}/enable`);
  }
}

/** The accounts of a project, `/api/v1/projects/{project}/service-accounts`, or of one of its repositories (R-AUTH-046). */
function serviceAccountsUrl(project: string, repository: string | null): string {
  return repository
    ? `/api/v1/projects/${seg(project)}/repositories/${seg(repository)}/service-accounts`
    : `/api/v1/projects/${seg(project)}/service-accounts`;
}

/**
 * `/api/v1/service-accounts/{name}`, for a project's account `/api/v1/projects/{project}/service-accounts/{name}`, and for a
 * repository's account `/api/v1/projects/{project}/repositories/{repository}/service-accounts/{name}` (R-AUTH-046).
 */
export function serviceAccountUrl(name: string, project: string | null, repository: string | null = null): string {
  return project ? `${serviceAccountsUrl(project, repository)}/${seg(name)}` : `/api/v1/service-accounts/${seg(name)}`;
}
