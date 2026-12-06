package postgres

import (
	"github.com/guided-traffic/quader/internal/backup/tables"
	"github.com/guided-traffic/quader/internal/meta"
)

// Registration of the tables of 00212_storage_quotas (storage.md R-STOR-029): a project's quota is an administrator's decision and
// data; the state of a scope at its quota is transient, derived again by the next run of quota-watch from the restored figures, which
// writes the transitions of the restored state.
func init() {
	tables.Register("project_storage_quota", tables.Data, tables.Options{})
	tables.Register("storage_limit_state", tables.Transient, tables.Options{})

	// version is a project quota's ETag (R-API-012); a restore raises it like every client-held revision (R-BAK-022).
	meta.RegisterRevisionColumn("project_storage_quota", "version")
}
