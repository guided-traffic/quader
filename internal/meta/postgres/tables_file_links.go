package postgres

import "github.com/guided-traffic/quader/internal/backup/tables"

// Registration of the table of 00173_file_links (storage.md R-STOR-112): data. A link is a decision of its publisher, and a restore
// must keep the links he sent out working; the journal revokes again a link that was revoked after the restore point (R-HA-054).
func init() {
	tables.Register("file_link", tables.Data, tables.Options{})
}
