import type { PrincipalChoice } from './principal-field';

/*
 * How a principal is shown wherever one is named (R-UI-150, R-UI-152): the person field's matches and chips, a package's owners and the
 * table of who may publish (R-API-048, R-UI-220). One place, so a group reads "Group" and a CI mapping "CI mapping of <issuer>" in each.
 */

/** The icon of a principal that has no avatar: a group, a service account, a CI mapping, a token. */
export function principalIcon(c: PrincipalChoice): string {
  switch (c.kind) {
    case 'other':
    case 'technical_token':
      return 'key';
    case 'ci_project':
    case 'ci_mapping':
      return 'rocket_launch';
    case 'group':
      return 'groups';
    case 'repository':
      return 'inventory_2';
    default:
      return 'smart_toy';
  }
}

/** The name a row shows: a person's or a project's display name where it has one, else its stored name. */
export function principalPrimary(c: PrincipalChoice): string {
  return ((c.kind === 'user' || c.kind === 'project') && c.displayName) || c.name;
}

/** The line under the name: the username of a person, a project's key, a repository's format, the kind of a group or a service account and its project. */
export function principalSecondary(c: PrincipalChoice): string {
  if (c.kind === 'user') return `@${c.name}`;
  if (c.kind === 'project') return c.name;
  if (c.kind === 'repository') return c.detail || $localize`:@@principal-field.kind-repository:Repository`;
  if (c.kind === 'group') return $localize`:@@principal-field.kind-group:Group`;
  if (c.kind === 'other') return c.detail || $localize`:@@principal-field.kind-other:CI identity`;
  if (c.kind === 'technical_token') return c.detail || $localize`:@@principal-field.kind-technical-token:Technical token`;
  if (c.kind === 'ci_project') return c.detail || $localize`:@@principal-field.kind-ci-project:CI project`;
  if (c.kind === 'ci_mapping') return $localize`:@@principal-field.kind-ci-mapping:CI mapping of ${c.detail ?? ''}:issuer:`;
  return c.project
    ? $localize`:@@principal-field.kind-project-account:Service account of ${c.project}:project:`
    : $localize`:@@principal-field.kind-account:Service account`;
}
