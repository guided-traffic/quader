import { Injectable, Provider } from '@angular/core';
import { EffectivePermissions, EffectivePrincipal, EffectiveTarget, OwnershipApi, PackageOwner, PackageOwners } from '../ownership-api';
import { ApiError } from '../problem';

/** An owner as the read answers it: its identity, its name, a user's ID, how it came (added by `user:priya` unless by a publish). */
export function packageOwner(owner: string, reason: PackageOwner['reason'] = 'added', over: Partial<PackageOwner> = {}): PackageOwner {
  const name = owner.slice(owner.indexOf(':') + 1);
  return {
    owner,
    display: name,
    id: owner.startsWith('user:') ? `id-${name}` : null,
    displayName: null,
    avatarUrl: null,
    reason,
    addedAt: '2026-12-01T09:00:00Z',
    addedBy: reason === 'first-publish' || reason === 'reserved' ? null : 'user:priya',
    ...over,
  };
}

/** The owners of a name in a repository that checks them: claimed by the given owners, no reservation. */
export function packageOwners(repository: string, name: string, owners: readonly string[], over: Partial<PackageOwners> = {}): PackageOwners {
  return {
    repository,
    domain: repository,
    format: 'npm',
    package: name,
    state: owners.length > 0 ? 'claimed' : 'unclaimed',
    checked: true,
    reservation: null,
    owners: owners.map((o) => packageOwner(o)),
    ...over,
  };
}

/** One principal of the effective read with `deploy` through a role, or what `over` says. */
export function holder(principal: string, over: Partial<EffectivePrincipal> = {}): EffectivePrincipal {
  const at = principal.indexOf(':');
  const kind = principal.startsWith('group:') ? 'group' : principal.startsWith('sa:') ? 'service_account' : principal.startsWith('ci:') ? 'ci_mapping' : 'user';
  return {
    principal,
    kind,
    name: principal.slice(at + 1),
    id: kind === 'user' ? `id-${principal.slice(at + 1)}` : null,
    displayName: null,
    avatarUrl: null,
    project: null,
    actions: ['annotate', 'deploy', 'read'],
    sources: [{ kind: 'role', project: 'web', role: 'developer' }],
    publish: 'free',
    ownerIdentities: [],
    covers: null,
    conditional: false,
    ...over,
  };
}

/** The effective read of a package in a local npm repository. */
export function effective(repository: string, principals: readonly EffectivePrincipal[], over: Partial<EffectivePermissions> = {}): EffectivePermissions {
  return {
    repository,
    format: 'npm',
    class: 'local',
    package: null,
    path: null,
    namespace: null,
    visibility: 'private',
    epoch: 1,
    ownership: { checked: true, state: 'claimed', versions: true, owners: [], reservation: null },
    principals: [...principals],
    ...over,
  };
}

const notFound = (): ApiError => new ApiError(404, { code: 'not_found', detail: 'Not found.' }, null);

/**
 * The owners of names in memory (R-AUTHZ-019): a name without an entry answers 404, as a remote or virtual repository does. An added
 * owner is appended (409 `already_exists` for one already there), a removed one taken away; the last one only with `release`
 * (409 `last_owner`). `failure` makes the next write fail once. The effective reads are set per repository and target; one without an
 * entry answers 403, as for a caller the read does not admit.
 */
@Injectable()
export class FakeOwnershipApi extends OwnershipApi {
  readonly names = new Map<string, PackageOwners>();
  readonly reads = new Map<string, EffectivePermissions>();
  readonly writes: { op: 'add' | 'remove'; repository: string; name: string; owner: string; release?: boolean; key?: string }[] = [];
  readonly ownerReads: string[] = [];
  readonly effectiveReads: string[] = [];
  failure: ApiError | null = null;

  static key(repository: string, name: string): string {
    return `${repository}|${name}`;
  }

  static target(repository: string, target: EffectiveTarget): string {
    if ('namespace' in target) return `${repository}|namespace:${target.namespace}`;
    if ('package' in target) return `${repository}|package:${target.package}`;
    return 'path' in target ? `${repository}|path:${target.path}` : repository;
  }

  override async owners(repository: string, name: string): Promise<PackageOwners> {
    this.ownerReads.push(FakeOwnershipApi.key(repository, name));
    const o = this.names.get(FakeOwnershipApi.key(repository, name));
    if (!o) throw notFound();
    return structuredClone(o);
  }

  private take(): void {
    const f = this.failure;
    if (f) {
      this.failure = null;
      throw f;
    }
  }

  override async addOwner(repository: string, name: string, owner: string, key: string): Promise<PackageOwner> {
    this.writes.push({ op: 'add', repository, name, owner, key });
    this.take();
    const o = this.names.get(FakeOwnershipApi.key(repository, name));
    if (!o) throw notFound();
    if (o.owners.some((x) => x.owner === owner)) throw new ApiError(409, { code: 'already_exists', detail: 'Already an owner.' }, null);
    const added = packageOwner(owner);
    this.names.set(FakeOwnershipApi.key(repository, name), { ...o, state: 'claimed', owners: [...o.owners, added] });
    return added;
  }

  override async removeOwner(repository: string, name: string, owner: string, release: boolean): Promise<void> {
    this.writes.push({ op: 'remove', repository, name, owner, release });
    this.take();
    const o = this.names.get(FakeOwnershipApi.key(repository, name));
    if (!o || !o.owners.some((x) => x.owner === owner)) throw notFound();
    if (o.owners.length === 1 && !release) throw new ApiError(409, { code: 'last_owner', detail: 'The last owner.' }, null);
    const owners = o.owners.filter((x) => x.owner !== owner);
    this.names.set(FakeOwnershipApi.key(repository, name), { ...o, owners, state: owners.length === 0 ? 'released' : o.state });
  }

  override async effective(repository: string, target: EffectiveTarget): Promise<EffectivePermissions> {
    const k = FakeOwnershipApi.target(repository, target);
    this.effectiveReads.push(k);
    const r = this.reads.get(k);
    if (!r) throw new ApiError(403, { code: 'forbidden', detail: 'You need manage.' }, null);
    return structuredClone(r);
  }
}

export function provideOwnershipFakes(): Provider[] {
  return [{ provide: OwnershipApi, useClass: FakeOwnershipApi }];
}
