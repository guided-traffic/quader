package postgres

import (
	"github.com/guided-traffic/quader/internal/backup/tables"
	"github.com/guided-traffic/quader/internal/meta"
)

// Registration of the tables of 00223_property_sets (storage.md R-STOR-021): an administrator's property sets, their definitions
// and their assignments to repositories are configuration a backup keeps.
func init() {
	tables.Register("property_sets", tables.Data, tables.Options{})
	tables.Register("property_set_entries", tables.Data, tables.Options{})
	tables.Register("property_set_repositories", tables.Data, tables.Options{})

	// revision is a set's ETag (R-API-012); a restore raises it like every client-held revision (R-BAK-022).
	meta.RegisterRevisionColumn("property_sets", "revision")
}
