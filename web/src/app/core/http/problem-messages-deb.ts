import { ApiError } from '../../api/problem';
import { formatSize } from '../../features/packages/format-size';
import { formatCount } from '../../shared/format-count';

/**
 * The refusal of an upload into a full index (formats/debian.md R-DEB-009): which index, by the members `suite`, `component` and
 * `architecture` of the answer, how much Quader reads of one (`bound`, `limit`), and what helps. An answer without them is said as every
 * unknown code is.
 */
export function describeDebProblem(error: ApiError): string | null {
  const p = error.problem;
  if (error.code !== 'deb_index_full' || typeof p?.['suite'] !== 'string' || typeof p['component'] !== 'string' || typeof p['architecture'] !== 'string' || typeof p['limit'] !== 'number') {
    return null;
  }
  const suite = p['suite'];
  const component = p['component'];
  const architecture = p['architecture'];
  if (p['bound'] === 'bytes') {
    const size = formatSize(p['limit']);
    return $localize`:@@problem.deb_index_full_bytes:The index of the suite ${suite}:suite:, component ${component}:component:, architecture ${architecture}:architecture: is full: it holds at most ${size}:size: of package data. The limit is Quader's own; no setting raises it. Nothing was stored. Remove packages from the suite for good (a file in the trash still counts), or upload into another suite or component.`;
  }
  const packages = formatCount(p['limit']);
  return $localize`:@@problem.deb_index_full:The index of the suite ${suite}:suite:, component ${component}:component:, architecture ${architecture}:architecture: is full: it holds at most ${packages}:packages:\u00a0packages. The limit is Quader's own; no setting raises it. Nothing was stored. Remove packages from the suite for good (a file in the trash still counts), or upload into another suite or component.`;
}
