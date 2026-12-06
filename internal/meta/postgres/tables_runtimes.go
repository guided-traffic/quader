package postgres

import "github.com/guided-traffic/quader/internal/backup/tables"

// Registration of the tables of 00207_runtime_end_of_life (vulnerability-scanning.md R-VULN-038, R-VULN-056, R-VULN-026, R-BAK-004):
//
//   - runtime_eol_line: transient. Public data of the source eol, which the next run of vuln-sync-eol fetches again.
//   - package_runtimes, package_runtime_reads: transient. Both are derived from the formats' stored rows (npm_versions, nuget_version,
//     ansible_collection_versions); a restored installation has none, and the task describe reads the stored rows again from its first
//     run after the restore.
func init() {
	tables.Register("runtime_eol_line", tables.Transient, tables.Options{})
	tables.Register("package_runtimes", tables.Transient, tables.Options{})
	tables.Register("package_runtime_reads", tables.Transient, tables.Options{})
}
