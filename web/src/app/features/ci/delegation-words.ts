import { CiDelegation, CiProfile } from '../../api/ci-api';
import { formatDuration } from '../../shared/access/duration';
import { IssuerProfileInput } from './ci-profiles';

/*
 * What the screens of a delegation of CI mappings say (R-CI-023, R-UI-035): the claims its IDs are pinned on, a refusal of its bounds
 * in words, and the parts of a delegation as a row shows them. Pure functions, no state.
 */

/** One claim a delegated mapping may pin, with the delegation's IDs of it: the repository IDs, then the tenant IDs. */
export interface DelegationPin {
  /** The claim of the issuer profile's role, as a condition names it (`project_id`, `repository_owner_id`). */
  readonly claim: string;
  readonly kind: 'repository' | 'tenant';
  readonly ids: readonly string[];
}

/**
 * The claims of a delegation's IDs (R-CI-031): the profile's repository and tenant ID roles, a generic issuer's own repository claim in
 * place of its recipe's. A role the profile has no single top-level claim for is left out; the server names it in its refusal.
 */
export function delegationPins(d: CiDelegation, profile: CiProfile | null, issuer: IssuerProfileInput | null): DelegationPin[] {
  const roles = profile?.roles ?? {};
  const generic = issuer?.kind === 'generic';
  const repository = generic && issuer?.repositoryClaim ? issuer.repositoryClaim : roles.repositoryId;
  const tenant = roles.tenantId;
  const one = (p: readonly string[] | null | undefined): string | null => (p && p.length === 1 && p[0] ? p[0] : null);
  const out: DelegationPin[] = [];
  const repo = one(repository);
  if (repo && d.allowedRepositoryIds.length > 0) out.push({ claim: repo, kind: 'repository', ids: d.allowedRepositoryIds });
  const ten = one(tenant);
  if (ten && d.allowedTenantIds.length > 0) out.push({ claim: ten, kind: 'tenant', ids: d.allowedTenantIds });
  return out;
}

/** The pins a row shows: as `delegationPins`, or, where the profile names no claim of a role, the stored IDs under no claim. */
export function displayPins(d: CiDelegation, profile: CiProfile | null, issuer: IssuerProfileInput | null): DelegationPin[] {
  const pins = delegationPins(d, profile, issuer);
  const shown = new Set(pins.map((p) => p.kind));
  return [
    ...pins,
    ...(!shown.has('repository') && d.allowedRepositoryIds.length ? [{ claim: '', kind: 'repository' as const, ids: d.allowedRepositoryIds }] : []),
    ...(!shown.has('tenant') && d.allowedTenantIds.length ? [{ claim: '', kind: 'tenant' as const, ids: d.allowedTenantIds }] : []),
  ];
}

/** A list of words joined for a sentence: "read, deploy". */
const joined = (values: readonly string[]): string => values.join(', ');

/**
 * What a `403 outside_delegation` says at the member it names (R-CI-023, Q-CI-95), in the screen's language: what the delegation
 * allows there. The server's English `detail` stays the API's.
 */
export function outsideDelegationText(pointer: string, d: CiDelegation, pins: readonly DelegationPin[], locale: string): string {
  if (pointer === '/grants/policies') {
    return $localize`:@@ci.delegation.outside.policies:A mapping of a delegation grants inline only: remove the policies.`;
  }
  if (pointer === '/grants/groups') {
    return $localize`:@@ci.delegation.outside.groups:A mapping of a delegation grants inline only: remove the groups.`;
  }
  if (pointer.startsWith('/match')) {
    const ids = pins.map((p) => `${p.claim} ${joined(p.ids)}`).join('; ');
    return $localize`:@@ci.delegation.outside.pin:The condition must pin one of the delegation's IDs at its top, with equals or in: ${ids}:ids:.`;
  }
  if (/^\/grants\/inline\/\d+\/repositories(\/|$)/.test(pointer)) {
    const selectors = joined(d.allowedRepositories);
    return $localize`:@@ci.delegation.outside.repositories:The delegation grants on ${selectors}:selectors: only. Name one of them, or a repository one of them covers; a template is not allowed.`;
  }
  if (/^\/grants\/inline\/\d+\/actions(\/|$)/.test(pointer)) {
    const actions = joined(d.allowedActions);
    return $localize`:@@ci.delegation.outside.actions:The delegation allows these actions only: ${actions}:actions:.`;
  }
  if (pointer === '/maxTtlSeconds' && d.maxTtlSeconds !== null) {
    const lifetime = formatDuration(d.maxTtlSeconds, locale);
    return $localize`:@@ci.delegation.outside.lifetime:The delegation allows a token lifetime of ${lifetime}:lifetime: at most.`;
  }
  return $localize`:@@ci.delegation.outside.other:This is outside what the delegation allows.`;
}

/** The kind and the name of a delegate reference (`user:priya`, `group:team-a`); null for a deleted delegate. */
export function delegateParts(ref: string | null): { readonly kind: 'user' | 'group'; readonly name: string } | null {
  if (!ref) return null;
  const at = ref.indexOf(':');
  const kind = ref.slice(0, at);
  return kind === 'user' || kind === 'group' ? { kind, name: ref.slice(at + 1) } : null;
}

/** The name of a delegated mapping from the principal name a `409 mappings_outside_delegation` lists (`<issuer>/delegation:<id>/<name>`). */
export function mappingNameOf(principal: string): string {
  return principal.slice(principal.lastIndexOf('/') + 1);
}
