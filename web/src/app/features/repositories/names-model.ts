import { RepositoryClaim, RepositoryClaimsInput } from '../../api/claims-api';

/** Where a claim applies (R-REPO-023): the virtual repositories that contain the repository, or every one of the format. */
export type ClaimScope = RepositoryClaim['scope'];

/**
 * One manual claim as the section **Names** edits it (R-UI-087, Q-UI-1730): the pattern, where it applies and whom it is reserved for. `closed`
 * is a stored reservation that has no owner left (its last owner was deleted, Q-AUTHZ-344): it stays reserved, written back with
 * `[]`, until the person lifts it or names an owner.
 */
export interface NameRow {
  /** The row's identity in the screen; never sent. */
  readonly id: number;
  readonly pattern: string;
  readonly scope: ClaimScope;
  readonly owners: readonly string[];
  readonly closed: boolean;
}

let nextRowId = 1;

/** A new, empty row: no pattern, the scope `members`, which is the API's default and a value in the field. */
export function newRow(): NameRow {
  return { id: nextRowId++, pattern: '', scope: 'members', owners: [], closed: false };
}

/** The manual claims of a read as rows, in the stored order; the automatic claims are not edited here. */
export function rowsOf(claims: readonly RepositoryClaim[]): NameRow[] {
  return claims
    .filter((c) => c.source === 'manual')
    .map((c) => {
      const owners = c.reservation?.owners.map((o) => o.owner) ?? [];
      return { id: nextRowId++, pattern: c.pattern, scope: c.scope, owners, closed: c.reservation !== null && owners.length === 0 };
    });
}

/** The number of names a first publish claimed (`source: auto`, R-REPO-023). */
export function autoCount(claims: readonly RepositoryClaim[]): number {
  return claims.filter((c) => c.source === 'auto').length;
}

/** Whether the stored claims hold one of scope `global`, which only a holder of `repositories:write-config` keeps or changes. */
export function holdsGlobal(claims: readonly RepositoryClaim[]): boolean {
  return claims.some((c) => c.source === 'manual' && c.scope === 'global');
}

/**
 * The body of the write (R-REPO-023): every row as a manual claim, the pattern trimmed. A row with owners is a reservation; a closed
 * row without owners keeps its reservation with `[]`; any other row has none (`null`).
 */
export function inputOf(rows: readonly NameRow[]): RepositoryClaimsInput {
  return {
    claims: rows.map((r) => ({
      pattern: r.pattern.trim(),
      scope: r.scope,
      reservation: r.owners.length > 0 ? { owners: [...r.owners] } : r.closed ? { owners: [] } : null,
    })),
  };
}

/** Whether two sets of rows write the same claims. */
export function sameClaims(a: readonly NameRow[], b: readonly NameRow[]): boolean {
  return JSON.stringify(inputOf(a)) === JSON.stringify(inputOf(b));
}

/** The pointer of a row's field in a write's refusal: `/claims/<i>/pattern`, `/claims/<i>/scope`, `/claims/<i>/reservation…`. */
export type RowField = 'pattern' | 'scope' | 'reservation';

/** The row and the field a problem's pointer names; null for a pointer outside the claims. */
export function rowFieldOf(pointer: string): { readonly index: number; readonly field: RowField } | null {
  const m = /^\/claims\/(\d+)(?:\/(pattern|scope|reservation)(?:\/.*)?)?$/.exec(pointer);
  if (!m) return null;
  return { index: Number(m[1]), field: (m[2] as RowField | undefined) ?? 'pattern' };
}
