import { Injectable, forwardRef, inject } from '@angular/core';
import { ApiClient } from './client';
import { seg } from './query';
import { repositoryUrl } from './refs';
import { Schema } from './types';

/** The ownership of one package name in one repository (R-AUTHZ-019): whether it is checked, its state, its owners, its reservation. */
export type PackageOwners = Schema<'PackageOwners'>;
/** One owner of a name: its identity, its name when recorded, how it came, when and by whom. */
export type PackageOwner = Schema<'PackageOwner'>;
/** The effective read of R-AUTHZ-024 (Q-AUTHZ-361): who holds actions on a coordinate or a namespace, and who of them may publish. */
export type EffectivePermissions = Schema<'EffectivePermissions'>;
/** One principal of the effective read with its actions, their sources and its verdict. */
export type EffectivePrincipal = Schema<'EffectivePrincipal'>;
/** One way a principal holds its actions: a policy, a project role, the repository's account, a system role, a CI grant. */
export type EffectiveSource = Schema<'EffectiveSource'>;

/**
 * The coordinate of an effective read: a package of the repository, a namespace of its format (R-UI-220), a path in it, or the repository
 * itself (`{}`, the explainer's holders of a repository, R-UI-028).
 */
export type EffectiveTarget = { readonly package: string } | { readonly namespace: string } | { readonly path: string } | Readonly<Record<never, never>>;

/**
 * Package ownership (R-AUTHZ-019, R-API-048) and the effective read of who may publish (R-AUTHZ-024). `repository` is the repository's
 * `<project>/<key>`; a package name is one path segment, its `/` encoded.
 */
@Injectable({ providedIn: 'root', useClass: forwardRef(() => HttpOwnershipApi) })
export abstract class OwnershipApi {
  /** `GET …/packages/{name}/owners`: for `read` on the coordinate; 404 where ownership does not exist (a remote, a virtual repository). */
  abstract owners(repository: string, name: string): Promise<PackageOwners>;
  /** `POST …/owners`: an owner who may publish the name, a holder of `manage` or of `content:bypass`; recent authentication. */
  abstract addOwner(repository: string, name: string, owner: string, idempotencyKey: string): Promise<PackageOwner>;
  /** `DELETE …/owners/{owner}`; `release` frees the name with its last owner, for `manage` or `content:bypass`. */
  abstract removeOwner(repository: string, name: string, owner: string, release: boolean): Promise<void>;
  /** `GET /authz/effective`: for `policies:read`, or `manage` on the coordinate (a namespace: on the repository). */
  abstract effective(repository: string, target: EffectiveTarget): Promise<EffectivePermissions>;
}

function ownersUrl(repository: string, name: string): string {
  return `${repositoryUrl(repository)}/packages/${seg(name)}/owners`;
}

@Injectable()
export class HttpOwnershipApi extends OwnershipApi {
  private readonly client = inject(ApiClient);

  override async owners(repository: string, name: string): Promise<PackageOwners> {
    return (await this.client.getJson<PackageOwners>(ownersUrl(repository, name))).body;
  }

  override async addOwner(repository: string, name: string, owner: string, idempotencyKey: string): Promise<PackageOwner> {
    return (await this.client.post<PackageOwner>(ownersUrl(repository, name), { owner }, { idempotencyKey })).body;
  }

  override async removeOwner(repository: string, name: string, owner: string, release: boolean): Promise<void> {
    await this.client.delete(`${ownersUrl(repository, name)}/${seg(owner)}`, release ? { params: { release: true } } : {});
  }

  override async effective(repository: string, target: EffectiveTarget): Promise<EffectivePermissions> {
    return (await this.client.getJson<EffectivePermissions>('/api/v1/authz/effective', { params: { repository, ...target } })).body;
  }
}
