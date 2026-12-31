package postgres

import (
	"github.com/guided-traffic/quader/internal/backup/tables"
	"github.com/guided-traffic/quader/internal/meta"
)

// Registrations of the tables of 00035_vulnerabilities (R-VULN-026, R-BAK-004), so that the migration test passes and
// every table carries its export class from its migration on.
//
//   - vuln_finding, vuln_finding_event: data. Triage is work people did and cannot be fetched again (Q-VULN-13); a
//     restore brings the findings back with their statuses, which keep blocking until the first full import has
//     completed (R-VULN-011, R-VULN-026).
//   - vuln_source_state, vuln_advisory, vuln_affected, vuln_kev, vuln_pending_evaluation, vuln_claimed_match, and vuln_name_left of
//     00420: transient.
//     Public data that the next sync fetches again, or state recomputed from it; it would add hundreds of megabytes to
//     every database export. After a restore every ecosystem is empty and the next vuln-sync-osv slot runs a full sync. The rows of
//     vuln_name_left do not come back: vuln_source_state.read_anew_at, which that sync sets, is later than all of them.
func init() {
	tables.Register("vuln_finding", tables.Data, tables.Options{})
	tables.Register("vuln_finding_event", tables.Data, tables.Options{})
	tables.Register("vuln_source_state", tables.Transient, tables.Options{})
	tables.Register("vuln_advisory", tables.Transient, tables.Options{})
	tables.Register("vuln_affected", tables.Transient, tables.Options{})
	tables.Register("vuln_name_left", tables.Transient, tables.Options{})
	tables.Register("vuln_kev", tables.Transient, tables.Options{})
	tables.Register("vuln_pending_evaluation", tables.Transient, tables.Options{})
	tables.Register("vuln_claimed_match", tables.Transient, tables.Options{})
	// The scanning of images (R-VULN-033): state derived from the manifests and the database, which the next run builds again.
	tables.Register("vuln_image_scan", tables.Transient, tables.Options{})
	tables.Register("vuln_image_sbom", tables.Transient, tables.Options{})
	// The package rows whose stored grade is due (00194, api-and-ui.md Q-UI-373): work of the job vuln-grade. The ranks the package rows
	// hold travel with them; a restored installation grades again what its writes append.
	tables.Register("package_grade_due", tables.Transient, tables.Options{})
	// The EPSS scores and their file's model and day (00277, R-VULN-030): public data the next vuln-sync-epss fetches again.
	tables.Register("vuln_epss", tables.Transient, tables.Options{})
	tables.Register("vuln_epss_file", tables.Transient, tables.Options{})

	// revision is the ETag of a finding (R-API-012, R-VULN-013); a restore raises it by 2^32 like every client-held
	// revision (R-BAK-022).
	meta.RegisterRevisionColumn("vuln_finding", "revision")
}
