import { FieldProblem } from '../../api/problem';

/*
 * What the editor of a project's mapping says to a Maintainer who writes it within its own rights (R-CI-019, Q-CI-97, Q-CI-98): what it
 * holds per repository, and a refusal of `403 outside_own_rights` in words at the member it names. Pure functions, no state.
 */

/** What a Maintainer holds in its project: per repository key the inline actions, from its own check (R-AUTHZ-023). */
export type OwnRights = ReadonlyMap<string, readonly string[]>;

/** The repositories a Maintainer may grant on: those it holds an inline action on, in the project's order. */
export function heldRepositories(rights: OwnRights, keys: readonly string[]): string[] {
  return keys.filter((k) => (rights.get(k) ?? []).length > 0);
}

/** The actions a Maintainer holds on one repository of the project at least, in the order of `actions`. */
export function heldActions(rights: OwnRights, actions: readonly string[]): string[] {
  return actions.filter((a) => [...rights.values()].some((held) => held.includes(a)));
}

/**
 * Whether a Maintainer holds the actions on every repository the project has: then `@any` and a pattern stay within its rights, as the
 * server proves from its role (ProjectWide). A project without repositories offers no `@any`.
 */
export function holdsEverywhere(rights: OwnRights, actions: readonly string[]): boolean {
  return (
    rights.size > 0 && [...rights.values()].every((held) => actions.every((a) => held.includes(a)))
  );
}

/**
 * The sentence of a `403 outside_own_rights` at its member: a selector that may reach beyond, an action not held, a policy or a group.
 * A refusal of the mapping as stored (a replace or a delete of a mapping another wrote) says so first.
 */
export function outsideOwnRightsText(problem: FieldProblem): string {
  const stored = (problem.detail ?? '').startsWith('as stored');
  const p = problem.pointer;
  const last = p.split('/').slice(-2, -1)[0];
  const text =
    last === 'repositories'
      ? $localize`:@@ci.own-rights.selector:A pattern, @any or a template may reach a repository you do not hold these actions on. Name the repositories you hold them on by their keys.`
      : last === 'actions'
        ? $localize`:@@ci.own-rights.action:You do not hold this action yourself on every repository of the grant. A mapping you write grants only what you hold.`
        : p.startsWith('/grants/policies')
          ? $localize`:@@ci.own-rights.policies:A policy gives its actions on every repository it covers, more than you hold on every repository of the project. Grant inline on the repositories you hold the actions on.`
          : p.startsWith('/grants/groups')
            ? $localize`:@@ci.own-rights.groups:A group's grants reach beyond the project. A mapping you write grants only what you hold.`
            : $localize`:@@ci.own-rights.other:This is beyond your own rights in the project.`;
  return stored
    ? $localize`:@@ci.own-rights.stored:As saved, the mapping grants more than you hold, and you change only a mapping you could have written: ${text}:sentence:`
    : text;
}
