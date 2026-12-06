import { Signal, computed, inject, resource } from '@angular/core';
import { ProjectsApi } from '../../api/projects-api';
import { SessionStore } from '../../core/session-store';
import { valueOf } from '../../shared/paged-resource';
import { PrincipalChoice, PrincipalKind } from '../../shared/ui/principal-field';
import { choiceOfMember } from '../packages/owners-model';

/** What the person field that names an owner takes: its kinds, the list it searches itself and what it knows of the members. */
export interface OwnerPicker {
  /** User and group always; a service account with the project's lookup; a CI mapping for a reader of the project's mappings. */
  readonly kinds: Signal<readonly PrincipalKind[]>;
  /** The project's members for a caller who may not call the lookup (a Maintainer, Q-UI-1731); null asks the server. */
  readonly source: Signal<readonly PrincipalChoice[] | null>;
  /** The members' rows, for the avatar and the display name of a chip or a row that names one. */
  readonly members: Signal<readonly PrincipalChoice[]>;
}

/**
 * The owners of a reservation (R-UI-087, Q-UI-1730) and of a package (R-API-048) are chosen with the person field (R-UI-150) the same
 * way: the Owner of the project and a holder of `identities:read` search the project's lookup, anyone else the project's members, which
 * every member reads (Q-UI-1731: the field never widens). The members are read while `active` holds; a failed read leaves the rows with
 * their references. Called in an injection context.
 */
export function ownerPicker(project: () => string, active: () => boolean): OwnerPicker {
  const session = inject(SessionStore);
  const projects = inject(ProjectsApi);
  const mayLookUp = computed(() => session.has('identities:read') || session.isOwnerOf(project()));
  const kinds = computed<readonly PrincipalKind[]>(() => {
    const k: PrincipalKind[] = mayLookUp() ? ['user', 'group', 'service_account'] : ['user', 'group'];
    if (session.has('ci:read') || session.isOwnerOf(project())) k.push('ci_mapping');
    return k;
  });
  const read = resource({
    params: () => (active() ? project() : undefined),
    loader: ({ params }) => projects.members(params),
  });
  const members = computed<readonly PrincipalChoice[]>(() => (valueOf(read) ?? []).map(choiceOfMember));
  const source = computed(() => (mayLookUp() ? null : members()));
  return { kinds, source, members };
}
