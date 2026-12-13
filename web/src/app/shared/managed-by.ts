import { PROJECT_ROLES, ProjectRole, VisibilityLevel } from '../api/projects-api';
import { Schema } from '../api/types';
import { isMoreOpen } from './ui/visibility-level';
import { NamedValue, ValueText, valueText } from './value-list';

/**
 * The marker of an object a provisioning pipeline wrote through the Terraform provider (terraform-provider.md R-TFP-013): the
 * pipeline's principal and the time of its last write. A notice, not a lock: the screen changes a marked object as any other, and
 * the pipeline's next run writes back what its code declares.
 */
export type ManagedBy = Schema<'ManagedBy'>;

/**
 * The name of the provisioning choice a principal `ci:<issuer>/provisioning:<name>` names: what the notice shows, the whole principal
 * its detail (Q-UI-2063). A principal of another shape is its own name.
 */
export function provisioningChoiceName(principal: string): string {
  const at = principal.lastIndexOf('/provisioning:');
  return principal.startsWith('ci:') && at > 0 ? principal.slice(at + '/provisioning:'.length) || principal : principal;
}

/**
 * The provisioning pipeline a principal names, as a value of a sentence (Q-UI-2063): its choice's name, the whole principal in the card
 * the name opens with its copy button. The notice and the confirmation of an act that takes access away show it the same way.
 */
export function pipelineValue(principal: string): NamedValue {
  const name = provisioningChoiceName(principal);
  return {
    name,
    detail: {
      label: $localize`:@@managed.note.principal:Provisioning pipeline`,
      value: principal,
      opens: $localize`:@@managed.note.choice:Provisioning pipeline ${name}:name:, details`,
      copyLabel: $localize`:@@managed.note.copy:Copy the principal`,
    },
  };
}

/** A member's role goes down: from owner to maintainer, developer or reader, and so on (Q-UI-1915). */
export function roleLowered(before: ProjectRole, after: ProjectRole): boolean {
  return PROJECT_ROLES.indexOf(after) < PROJECT_ROLES.indexOf(before);
}

/** A level goes down: from public to internal or private, or from internal to private (Q-UI-1915). */
export function visibilityLowered(before: VisibilityLevel, after: VisibilityLevel): boolean {
  return isMoreOpen(before, after);
}

/** The members of a CI mapping that decide which job gets which rights. */
interface MappingGrants {
  readonly enabled?: boolean;
  readonly match?: unknown;
  readonly grants?: unknown;
  readonly maxTtlSeconds?: number | null;
}

/**
 * A save of a CI mapping that may take access away (Q-UI-1915): it is switched off, its conditions change (a changed condition can stop
 * a job matching, which the screen cannot tell from one that widens), a grant it gave is gone or its tokens live shorter. A change of
 * the description, the labels or the priority takes nothing.
 */
export function mappingRestricted(before: MappingGrants, after: MappingGrants): boolean {
  if ((before.enabled ?? true) && after.enabled === false) return true;
  if (JSON.stringify(before.match ?? null) !== JSON.stringify(after.match ?? null)) return true;
  const ttl = (v: number | null | undefined): number => v ?? Number.POSITIVE_INFINITY;
  if (ttl(after.maxTtlSeconds) < ttl(before.maxTtlSeconds)) return true;
  return lostAny(before.grants, after.grants);
}

/**
 * Whether a value had something the other lacks: every leaf of `before` as its path and its value, a list read as a set. The test of
 * a grant taken away (a policy named, an inline grant, an action) that does not depend on the order of a list.
 */
export function lostAny(before: unknown, after: unknown): boolean {
  const have = new Set(leaves(after));
  return leaves(before).some((l) => !have.has(l));
}

function leaves(v: unknown, path = ''): string[] {
  if (Array.isArray(v)) return v.flatMap((item) => (isObject(item) ? [`${path}[]=${JSON.stringify(item)}`] : leaves(item, `${path}[]`)));
  if (isObject(v)) return Object.entries(v).flatMap(([k, item]) => leaves(item, `${path}/${k}`));
  return v === undefined ? [] : [`${path}=${JSON.stringify(v)}`];
}

function isObject(v: unknown): v is Record<string, unknown> {
  return typeof v === 'object' && v !== null && !Array.isArray(v);
}

/**
 * The sentence a confirmation of an act that takes access away from a marked object adds (Q-TFP-12, Q-UI-1915): the pipeline is named
 * by its choice's name, the whole principal its detail (Q-UI-2063), and the access comes back with its next run unless its code changes
 * too.
 */
export function managedConfirmLine(m: ManagedBy): ValueText {
  return valueText(
    (pipeline) =>
      $localize`:@@managed.confirm:This is managed by the pipeline ${pipeline}:pipeline:. Its next run writes back what its code declares, so access taken away here comes back unless its code changes too.`,
    pipelineValue(m.principal),
  );
}

/** The lines of a confirmation with the pipeline's sentence after them when the object is marked. */
export function withManagedLine<T>(lines: readonly T[], m: ManagedBy | null | undefined): readonly (T | ValueText)[] {
  return m ? [...lines, managedConfirmLine(m)] : lines;
}
