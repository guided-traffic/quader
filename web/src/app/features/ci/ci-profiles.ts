import { CiProfile } from '../../api/ci-api';

/*
 * What the CI screens know of a CI system (R-CI-031, R-UI-035): the profile of an issuer's kind, or of its recipe with the role
 * claims a generic issuer names, read from `GET /api/v1/ci/profiles`. The condition builder offers the profile's claims, the
 * claim tester its token, the editor its pin claims and the write rule of R-CI-011 or R-CI-032. The server decides every rule;
 * these are its hints. Pure functions, no state.
 */

/** A claim path: one member is a top-level claim, more members a path through nested objects (never split at dots). */
export type ClaimPath = readonly string[];

/** The members of an issuer the screens read for its profile: a full issuer, or what an Owner sees of one. */
export interface IssuerProfileInput {
  readonly kind: string;
  readonly recipe?: string | null;
  readonly pinClaims?: readonly string[];
  readonly publicIssuer: boolean;
  readonly protectionClaim?: ClaimPath | null;
  readonly repositoryClaim?: ClaimPath | null;
  readonly refClaim?: ClaimPath | null;
  readonly environmentClaim?: ClaimPath | null;
  /** The issuer URL and the provider connection its picker browses with (R-CI-038). */
  readonly issuer?: string;
  readonly browseProvider?: string | null;
}

/** The case of R-CI-032 an issuer's writes are in; null where the CI system confirms protection. */
export type Unconfirmed = 'branch' | 'identity' | 'unnamed' | null;

/** What the editor reads of an issuer's profile. */
export interface ProfileFacts {
  readonly profile: CiProfile | null;
  /** The claims the condition builder offers, the profile's suggestions first. */
  readonly claims: readonly string[];
  readonly pinClaims: readonly string[];
  readonly publicIssuer: boolean;
  /** The claim the protected-ref rule reads (R-CI-011), null where the system asserts none. */
  readonly protection: ClaimPath | null;
  readonly unconfirmed: Unconfirmed;
  /** The claims a write pins with equals where protection is not confirmed (R-CI-032): repository, ref, environment; or the identity. */
  readonly writePins: readonly ClaimPath[];
  /** The claim of the deployment environment, null where the CI system's tokens carry none (the picker's last step, R-UI-281). */
  readonly environment: ClaimPath | null;
  /** The claim of the ref a pick pins its branch with, null where the CI system's tokens carry none. */
  readonly ref: ClaimPath | null;
  /** The claims whose value is a boolean (the protection claim; GitLab writes it as a string, the comparison normalizes). */
  readonly booleanClaims: ReadonlySet<string>;
}

const present = (p: ClaimPath | null | undefined): p is ClaimPath => !!p && p.length > 0;

/** The profile of an issuer: its kind's, or its recipe's for a generic issuer. */
export function profileOf(profiles: readonly CiProfile[], kind: string, recipe?: string | null): CiProfile | null {
  if (kind !== 'generic') return profiles.find((p) => p.id === kind) ?? null;
  return profiles.find((p) => p.kind === 'generic' && p.id === recipe) ?? null;
}

/** The facts of an issuer: the profile's roles, with the role claims a generic issuer names in place of its recipe's. */
export function factsOf(profiles: readonly CiProfile[], issuer: IssuerProfileInput | null): ProfileFacts {
  const profile = issuer ? profileOf(profiles, issuer.kind, issuer.recipe) : null;
  const roles = profile?.roles ?? {};
  const generic = issuer?.kind === 'generic';
  const protection = generic ? (issuer?.protectionClaim ?? null) : (roles.protection ?? null);
  const repository = generic ? (issuer?.repositoryClaim ?? null) : (roles.repositoryId ?? null);
  const ref = generic ? (issuer?.refClaim ?? null) : (roles.ref ?? null);
  const environment = generic ? (issuer?.environmentClaim ?? null) : (roles.environment ?? null);
  const identity = roles.identity ?? [];
  let unconfirmed: Unconfirmed = null;
  let writePins: ClaimPath[] = [];
  if (!present(protection)) {
    if (present(repository) && present(ref)) {
      unconfirmed = 'branch';
      writePins = [repository, ref, ...(present(environment) ? [environment] : [])];
    } else if (identity.length > 0) {
      unconfirmed = 'identity';
      writePins = identity.map((p) => [...p]);
    } else {
      unconfirmed = 'unnamed';
    }
  }
  const claims: string[] = [];
  const add = (c: string | undefined): void => {
    if (c && !claims.includes(c)) claims.push(c);
  };
  (profile?.suggestions ?? []).forEach((s) => add(s.claim));
  [repository, ref, environment, protection].forEach((p) => (present(p) && p.length === 1 ? add(p[0]) : undefined));
  (issuer?.pinClaims ?? profile?.pinClaims ?? []).forEach(add);
  Object.keys(profile?.fixture.claims ?? {})
    .sort()
    .forEach(add);
  return {
    profile,
    claims,
    pinClaims: issuer?.pinClaims ?? profile?.pinClaims ?? [],
    publicIssuer: issuer?.publicIssuer ?? true,
    protection: present(protection) ? protection : null,
    unconfirmed,
    writePins,
    environment: present(environment) ? environment : null,
    ref: present(ref) ? ref : null,
    booleanClaims: new Set<string>(present(protection) && protection.length === 1 && protection[0] ? [protection[0], 'environment_protected'] : []),
  };
}

/** A path as a reader sees it: its members joined with ` › `, so a member that holds dots reads as one. */
export function pathLabel(p: ClaimPath): string {
  return p.join(' › ');
}

/**
 * The profile's token for the claim tester (R-UI-036): its claims with the chosen issuer's `iss` and audience and the times of
 * now, so a mapping evaluates as against a fresh token. Null without a profile.
 */
export function sampleClaimsOf(profile: CiProfile | null, issuer: string, audience: string, nowSeconds: number): Record<string, unknown> | null {
  if (!profile) return null;
  return { ...profile.fixture.claims, iss: issuer, aud: audience, iat: nowSeconds, nbf: nowSeconds, exp: nowSeconds + 300 };
}
