import { ApiError } from '../../api/problem';
import { formatSize } from '../../features/packages/format-size';

/**
 * The refusal of an upload or a restore into a full directory (formats/alpine.md R-APK-009): which directory, by the member `directory` of the
 * answer, how much Quader reads of one (`limit`, bytes), and what helps. An answer without them is said as every unknown code is.
 */
export function describeApkProblem(error: ApiError): string | null {
  const p = error.problem;
  if (error.code !== 'apk_directory_full' || typeof p?.['directory'] !== 'string' || typeof p['limit'] !== 'number') return null;
  const directory = p['directory'];
  const limit = formatSize(p['limit']);
  return $localize`:@@problem.apk_directory_full:The directory ${directory}:directory: is full: its index holds at most ${limit}:limit: of package data. The limit is Quader's own; no setting raises it. Nothing was changed. Delete packages the directory no longer needs, or publish into another directory.`;
}
