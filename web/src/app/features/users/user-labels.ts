import { User } from '../../api/identity-api';
import { localAdministratorName } from '../../shared/access/local-administrator';

/** The origin of a user as the screens spell it (R-UI-024). */
export function originLabel(origin: User['origin']): string {
  switch (origin) {
    case 'jit':
      return $localize`:@@user.origin.jit:Identity provider`;
    case 'admin':
      return $localize`:@@user.origin.admin:Created by an administrator`;
    case 'scim':
      return $localize`:@@user.origin.scim:SCIM`;
    default:
      return localAdministratorName();
  }
}

/** True while the break-glass lockout of a user is in force (R-AUTH-038). */
export function isLocked(user: Pick<User, 'lockedUntil'>, now: number = Date.now()): boolean {
  return user.lockedUntil !== null && Date.parse(user.lockedUntil) > now;
}

/** The groups that make a user external, from `externalVia` (R-AUTH-044): each `group:<name>` without its prefix. */
export function externalGroups(user: Pick<User, 'externalVia'>): string[] {
  return user.externalVia.filter((v) => v.startsWith('group:')).map((v) => v.slice('group:'.length));
}

/** Why a user is external, in one sentence for the list's badge (R-UI-056): set on the person, by groups, or both. */
export function externalReason(user: Pick<User, 'externalVia'>): string {
  const groups = externalGroups(user).join(', ');
  const direct = user.externalVia.includes('direct');
  if (direct && groups) return $localize`:@@user.external-why-both:Set on the person and by the groups ${groups}:groups:`;
  if (groups) return $localize`:@@user.external-why-groups:By the groups ${groups}:groups:`;
  return $localize`:@@user.external-why-direct:Set on the person`;
}
