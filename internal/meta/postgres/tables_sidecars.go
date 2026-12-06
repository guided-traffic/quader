package postgres

import "github.com/guided-traffic/quader/internal/backup/tables"

// Registration of the table of 00224_checksum_sidecars (storage.md R-STOR-010): a checksum file uploaded before its file waits at
// most storage.sidecars.pending_ttl for it, so a restore brings none back; a client uploads its checksum files again with its next
// deploy (backup-and-restore.md, the class table).
func init() {
	tables.Register("pending_sidecars", tables.Transient, tables.Options{})
}
