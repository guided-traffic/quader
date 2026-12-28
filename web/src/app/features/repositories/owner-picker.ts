import { Signal, computed, inject } from '@angular/core';
import { SessionStore } from '../../core/session-store';
import { PrincipalKind, PrincipalSource } from '../../shared/ui/principal-field';

/** What the person field that names an owner takes: its kinds and where a project's people are searched. */
export interface OwnerPicker {
  /** User and group always; a service account with the project's lookup; a CI mapping for a reader of the project's mappings. */
  readonly kinds: Signal<readonly PrincipalKind[]>;
  /** The project's lookup, or its members for a caller who may not call the lookup (a Maintainer, Q-UI-1731). */
  readonly source: Signal<PrincipalSource>;
}

/**
 * The owners of a reservation (R-UI-087, Q-UI-1730) and of a package (R-API-048) are chosen with the person field (R-UI-150) the same
 * way: the Owner of the project and a holder of `identities:read` search the project's lookup, anyone else the project's members, which
 * every member may read (Q-UI-1731: the field never widens). Called in an injection context.
 */
export function ownerPicker(project: () => string): OwnerPicker {
  const session = inject(SessionStore);
  const mayLookUp = computed(() => session.has('identities:read') || session.isOwnerOf(project()));
  const kinds = computed<readonly PrincipalKind[]>(() => {
    const k: PrincipalKind[] = mayLookUp() ? ['user', 'group', 'service_account'] : ['user', 'group'];
    if (session.has('ci:read') || session.isOwnerOf(project())) k.push('ci_mapping');
    return k;
  });
  return { kinds, source: computed(() => (mayLookUp() ? 'lookup' : 'members')) };
}
