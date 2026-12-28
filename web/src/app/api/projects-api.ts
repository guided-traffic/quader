import { Injectable, forwardRef, inject } from '@angular/core';
import { ApiClient } from './client';
import { PageFetcher } from './pagination';
import { cleanQuery, seg } from './query';
import { Versioned } from './repositories-api';
import { Schema, SortOf } from './types';

/*
 * Projects and their members (R-AUTHZ-026, R-UI-041; docs/developer/projects.md). A project
 * carries an `ETag` (its version): the replace needs it (`If-Match` is required, 412 opens the
 * conflict dialog of R-UI-042). The member writes are plain PUT and DELETE without a tag. Every write answers `Quader-Authz-Epoch`, which the HTTP layer keeps (R-AUTHZ-032).
 */

export type Project = Schema<'Project'>;
export type ProjectInput = Schema<'ProjectInput'>;
export type ProjectPrincipal = Schema<'ProjectPrincipal'>;
export type ProjectRole = Schema<'ProjectRole'>;
export type ProjectVisibilityResult = Schema<'ProjectVisibilityResult'>;
export type VisibilityLevel = Schema<'VisibilityLevel'>;
export type ProjectMember = Schema<'Member'>;
/** A project the caller is a member of, with the role in force for the credential (`authz/me`). */
export type Membership = Schema<'Membership'>;
/** A Bastion that allows a project, as its Owner chooses among them for a repository (bastion.md R-BAS-134). */
export type ProjectBastion = Schema<'ProjectBastion'>;

/** The roles of a member from the weakest to the strongest (Q-AUTHZ-208). */
export const PROJECT_ROLES: readonly ProjectRole[] = ['reader', 'developer', 'maintainer', 'owner'];

/** The key pattern of a project (R-AUTHZ-026), checked live in the dialog; the server decides. */
export const PROJECT_KEY_PATTERN = /^(?=.{2,32}$)[a-z][a-z0-9]*(?:-+[a-z0-9]+)*$/;

export interface ProjectFilters {
  readonly q?: string;
  /** `key` (default) or `-key`. */
  readonly sort?: SortOf<'/api/v1/projects'>;
  /** `true` keeps the projects the caller is a member of (R-UI-054). */
  readonly membership?: boolean;
}

@Injectable({ providedIn: 'root', useClass: forwardRef(() => HttpProjectsApi) })
export abstract class ProjectsApi {
  abstract list(filters: ProjectFilters): PageFetcher<Project>;
  abstract get(key: string): Promise<Versioned<Project>>;
  abstract create(input: ProjectInput, idempotencyKey: string): Promise<Versioned<Project>>;
  /** `PUT` with the loaded `ETag`; the body needs the display name. */
  abstract replace(key: string, input: ProjectInput, etag: string): Promise<Versioned<Project>>;
  /**
   * `PUT /api/v1/projects/{key}/visibility` with the loaded `ETag` (R-API-057): the project after the change and the repositories the
   * change lowered. Recent authentication applies.
   */
  abstract setVisibility(
    key: string,
    level: VisibilityLevel,
    etag: string,
  ): Promise<{ readonly project: Versioned<Project>; readonly lowered: ProjectVisibilityResult['lowered'] }>;
  abstract delete(key: string): Promise<void>;
  /**
   * The members, users and groups, each with its role (Q-AUTHZ-207), page by page: with `q` those whose name or display name holds the
   * text, the best match first (Q-API-44100).
   */
  abstract members(key: string, q?: string): PageFetcher<ProjectMember>;
  /** Adds the principal (`user:<name>` or `group:<name>`) or changes its role; idempotent. The last Owner may be demoted (Q-AUTHZ-360). */
  abstract setMember(key: string, principal: string, role: ProjectRole): Promise<ProjectMember>;
  /** Removes the member, the last Owner too (Q-AUTHZ-360). */
  abstract removeMember(key: string, principal: string): Promise<void>;
  /**
   * The principal lookup of a project (Q-AUTHZ-182, R-API-077): users, groups and service accounts whose name or a word of it
   * starts with `q` (two characters at least), at most 20, with what a member's row shows. Every kind when `kinds` is empty.
   */
  abstract lookupPrincipals(
    key: string,
    q: string,
    kinds?: readonly ProjectPrincipal['kind'][],
  ): Promise<readonly ProjectPrincipal[]>;
  /**
   * `GET /api/v1/projects/{key}/bastions` (R-BAS-134): the Bastions an administrator allowed for the project, what its Owner may choose
   * in a repository's member `bastions`. The project's Owner, or a holder of `repositories:read-config`; anyone else gets a 403.
   */
  abstract bastions(key: string): Promise<readonly ProjectBastion[]>;
}

function versioned(r: { readonly body: Project; readonly etag: string | null }): Versioned<Project> {
  return { value: r.body, etag: r.etag ?? `"${r.body.version}"` };
}

@Injectable()
export class HttpProjectsApi extends ProjectsApi {
  private readonly client = inject(ApiClient);

  override list(filters: ProjectFilters): PageFetcher<Project> {
    return this.client.page<Project>('/api/v1/projects', cleanQuery(filters));
  }

  override async get(key: string): Promise<Versioned<Project>> {
    return versioned(await this.client.getJson<Project>(`/api/v1/projects/${seg(key)}`));
  }

  override async create(input: ProjectInput, idempotencyKey: string): Promise<Versioned<Project>> {
    return versioned(await this.client.post<Project>('/api/v1/projects', input, { idempotencyKey }));
  }

  override async replace(key: string, input: ProjectInput, etag: string): Promise<Versioned<Project>> {
    return versioned(await this.client.put<Project>(`/api/v1/projects/${seg(key)}`, input, etag));
  }

  override async setVisibility(
    key: string,
    level: VisibilityLevel,
    etag: string,
  ): Promise<{ readonly project: Versioned<Project>; readonly lowered: ProjectVisibilityResult['lowered'] }> {
    const r = await this.client.put<ProjectVisibilityResult>(`/api/v1/projects/${seg(key)}/visibility`, { level }, etag);
    return {
      project: { value: r.body.project, etag: r.etag ?? `"${r.body.project.version}"` },
      lowered: r.body.lowered,
    };
  }

  override async delete(key: string): Promise<void> {
    await this.client.delete(`/api/v1/projects/${seg(key)}`);
  }

  override members(key: string, q?: string): PageFetcher<ProjectMember> {
    return this.client.page<ProjectMember>(`/api/v1/projects/${seg(key)}/members`, cleanQuery({ q }));
  }

  override async setMember(key: string, principal: string, role: ProjectRole): Promise<ProjectMember> {
    return (
      await this.client.putJson<ProjectMember>(`/api/v1/projects/${seg(key)}/members/${seg(principal)}`, { role })
    ).body;
  }

  override async removeMember(key: string, principal: string): Promise<void> {
    await this.client.delete(`/api/v1/projects/${seg(key)}/members/${seg(principal)}`);
  }

  override async lookupPrincipals(
    key: string,
    q: string,
    kinds?: readonly ProjectPrincipal['kind'][],
  ): Promise<readonly ProjectPrincipal[]> {
    const r = await this.client.getJson<{ items: ProjectPrincipal[] }>(
      `/api/v1/projects/${seg(key)}/principals`,
      { params: cleanQuery({ q, kind: kinds?.length ? kinds.join(',') : undefined }) },
    );
    return r.body.items;
  }

  override async bastions(key: string): Promise<readonly ProjectBastion[]> {
    return (await this.client.getJson<{ items: ProjectBastion[] }>(`/api/v1/projects/${seg(key)}/bastions`)).body.items;
  }
}
