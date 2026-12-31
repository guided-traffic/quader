import { ApiError } from '../../api/problem';

/**
 * The refusal of an upload or a restore into a full list (formats/conda.md R-CONDA-008): which package in which subdir, by the members `name`
 * and `subdir` of the answer, both bounds of a list, since the answer's `limit` does not say its unit, and what helps. An answer without
 * them is said as every unknown code is.
 */
export function describeCondaProblem(error: ApiError): string | null {
  const p = error.problem;
  if (error.code !== 'conda_name_full' || typeof p?.['name'] !== 'string' || typeof p['subdir'] !== 'string') return null;
  const name = p['name'];
  const subdir = p['subdir'];
  return $localize`:@@problem.conda_name_full:The list of ${name}:name: in ${subdir}:subdir: is full: Quader reads at most 64\u00a0MiB or 2,000,000\u00a0values of one. The limit is Quader's own; no setting raises it. Nothing was stored. Delete builds of the package that nobody needs, by hand or with a cleanup rule.`;
}
