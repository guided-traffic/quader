package postgres

import (
	"github.com/guided-traffic/quader/internal/backup/tables"
	"github.com/guided-traffic/quader/internal/meta"
)

// Registration of the tables of 00260_trash (storage.md R-STOR-022, Q-STOR-748, Q-STOR-749): a deletion in the trash can is data, as
// the trashed items are; the storage settings are an administrator's decision.
func init() {
	tables.Register("trash_operations", tables.Data, tables.Options{})
	tables.Register("storage_settings", tables.Data, tables.Options{})

	// version is the storage settings' ETag (R-API-012); a restore raises it like every client-held revision (R-BAK-022).
	meta.RegisterRevisionColumn("storage_settings", "version")
}
