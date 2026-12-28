import type { EffectivePermissions, EffectivePrincipal, EffectiveSource } from '../../api/ownership-api';
import { PrincipalChoice, choiceFromRef } from '../../shared/ui/principal-field';
import { projectRoleLabel } from '../projects/project-roles';

/*
 * The words and the order of a package's owners and of the table of who may publish (R-API-048, R-AUTHZ-024, R-UI-220): pure functions
 * of the answers, so that the package's Details and the page of a name say the same.
 */

/**
 * What an owner or a reservation's owner carries: its identity, its name when it was recorded and, of a user, its ID, its display name
 * and its avatar as they are today, null where the caller is not told them (Q-AUTHZ-9100).
 */
export interface OwnerRef {
  readonly owner: string;
  readonly display: string;
  readonly id: string | null;
  readonly displayName: string | null;
  readonly avatarUrl: string | null;
}

/** A principal of the effective read as the person field and a row show it: the avatar and the display name it carries. */
export function choiceOfPrincipal(p: EffectivePrincipal): PrincipalChoice {
  const base = choiceFromRef(p.principal, true);
  return { ...base, displayName: p.displayName, id: p.id, avatarUrl: p.avatarUrl, project: base.project ?? p.project };
}

/**
 * An owner as a row shows it: a user with the avatar and the display name the answer carries, else what the screen knows of the identity
 * (`known`, the principals of the effective read), else its reference parsed; a CI identity without a principal
 * (`ci:<issuer>:repo:<id>`) by the project path it was recorded with.
 */
export function ownerChoice(o: OwnerRef, known: ReadonlyMap<string, PrincipalChoice> = new Map()): PrincipalChoice {
  const c = choiceFromRef(o.owner, true);
  if (o.id) return { ...c, id: o.id, displayName: o.displayName, avatarUrl: o.avatarUrl };
  return known.get(o.owner) ?? (c.kind === 'other' ? { ...c, name: o.display || o.owner } : c);
}

/** Whether one of the caller's owner identities (`authz/me` principals) owns: directly or through a group it is a member of. */
export function ownsAny(principals: readonly string[], owners: readonly Pick<OwnerRef, 'owner'>[]): boolean {
  const mine = new Set(principals);
  return owners.some((o) => mine.has(o.owner));
}

/** The verdicts that publish, before the one that needs someone else: the table reads "who may" first. */
const VERDICT_ORDER: Readonly<Record<string, number>> = { owner: 0, free: 1, manage: 2, bypass: 3, 'not-owner': 4 };

/**
 * The rows of the table: every principal that holds `deploy` (a verdict other than `none`), those who may publish first, in the read's
 * order within each (users, groups, service accounts, CI mappings, each by name).
 */
export function publisherRows(read: EffectivePermissions): readonly EffectivePrincipal[] {
  const rows = read.principals.filter((p) => p.publish !== null && p.publish !== 'none');
  return rows
    .map((p, i) => ({ p, i }))
    .sort((a, b) => (VERDICT_ORDER[a.p.publish ?? ''] ?? 9) - (VERDICT_ORDER[b.p.publish ?? ''] ?? 9) || a.i - b.i)
    .map((x) => x.p);
}

/** Whether a verdict publishes: the cell's tone. */
export function publishes(p: EffectivePrincipal): boolean {
  return p.publish === 'owner' || p.publish === 'free' || p.publish === 'manage' || p.publish === 'bypass';
}

/**
 * The CI projects through which a CI mapping owns the name, by the path the owner was recorded with: only their jobs publish
 * (Q-AUTHZ-17000). Empty for every other principal.
 */
export function owningProjects(p: EffectivePrincipal, read: EffectivePermissions): string {
  const owners = [...read.ownership.owners, ...(read.ownership.reservation?.owners ?? [])];
  return p.ownerIdentities.map((id) => owners.find((o) => o.owner === id)?.display || id).join(', ');
}

/**
 * The cell **May publish**. For a package the next version (`package`), for the page of a name a new name of it (`namespace`); a
 * principal that may not is told who can change that: an owner of the name, a holder of `manage` where the name has none left.
 */
export function verdictText(p: EffectivePrincipal, read: EffectivePermissions, target: 'package' | 'namespace'): string {
  switch (p.publish) {
    case 'owner': {
      const projects = owningProjects(p, read);
      if (projects) {
        return target === 'namespace'
          ? $localize`:@@owners.verdict.reservation-owner-jobs:Only the jobs of ${projects}:projects:, an owner of the reservation`
          : $localize`:@@owners.verdict.owner-jobs:Only the jobs of ${projects}:projects:, an owner`;
      }
      return target === 'namespace'
        ? $localize`:@@owners.verdict.reservation-owner:As an owner of the reservation`
        : $localize`:@@owners.verdict.owner:As an owner`;
    }
    case 'manage':
      return $localize`:@@owners.verdict.manage:Manages the repository`;
    case 'bypass':
      return $localize`:@@owners.verdict.bypass:Administrator`;
    case 'free':
      return $localize`:@@owners.verdict.free:Yes`;
    case 'not-owner': {
      if (target === 'namespace') {
        return (read.ownership.reservation?.owners.length ?? 0) > 0
          ? $localize`:@@owners.verdict.not-reserved:Only if named in the reservation`
          : $localize`:@@owners.verdict.manage-only:Only through someone who manages the repository`;
      }
      return read.ownership.owners.length > 0
        ? $localize`:@@owners.verdict.not-owner:Only if added as an owner`
        : $localize`:@@owners.verdict.manage-only:Only through someone who manages the repository`;
    }
    default:
      return $localize`:@@owners.verdict.none:No`;
  }
}

/** The cell **Names** of the page of a name: every name of the namespace, or some where a pattern narrows the right inside it. */
export function coversText(p: EffectivePrincipal): string {
  return p.covers === 'all' ? $localize`:@@owners.covers.all:Every name` : $localize`:@@owners.covers.some:Some names`;
}

/** One source of the cell **Through**: its words and, for a policy, the address of its page (null where it has none to show). */
export interface SourceText {
  readonly text: string;
  readonly link: readonly string[] | null;
}

/**
 * A source as a person reads it: a role in a project, a permission policy (a link to it for a reader of policies), the repository's own
 * service account, a system role, a CI mapping's grant (counted from 1). `policyLinks` is whether the global policies' pages may be
 * linked (`policies:read`, the admin area's); a project's policy links to the project's page.
 */
export function sourceText(s: EffectiveSource, policyLinks: boolean): SourceText {
  switch (s.kind) {
    case 'role': {
      const role = s.role === 'owner' || s.role === 'maintainer' || s.role === 'developer' || s.role === 'reader' ? projectRoleLabel(s.role) : (s.role ?? '');
      return { text: $localize`:@@owners.source.role:${role}:role: in ${s.project ?? ''}:project:`, link: null };
    }
    case 'policy': {
      const name = s.name ?? '';
      const link = s.project ? ['/projects', s.project, 'policies', name] : policyLinks ? ['/admin', 'permissions', name] : null;
      return { text: $localize`:@@owners.source.policy:Policy ${name}:name:`, link };
    }
    case 'account':
      return { text: $localize`:@@owners.source.account:The repository's service account`, link: null };
    case 'system-role':
      return { text: $localize`:@@owners.source.system-role:System role ${s.role ?? ''}:role:`, link: null };
    case 'ci-inline':
      return { text: $localize`:@@owners.source.ci-inline:Grant ${(s.ordinal ?? 0) + 1}:n: of the CI mapping`, link: null };
    default:
      return { text: s.kind, link: null };
  }
}

/** The rows a bounded table shows before **Show all** (R-UI-215: a list opened in a row is bounded and links to the whole). */
export const PUBLISHERS_SHOWN = 10;
