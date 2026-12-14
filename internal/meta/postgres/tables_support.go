package postgres

import (
	"github.com/guided-traffic/quader/internal/backup/tables"
)

// Registration of the tables of 00269_support_bundles (operations-and-observability.md R-OPS-027): a support bundle describes the
// replicas of one moment and is not restored, so its rows and the blobs only they reference stay out of a backup.
func init() {
	tables.Register("support_bundle", tables.Transient, tables.Options{})
	tables.Register("support_bundle_part", tables.Transient, tables.Options{})
}
