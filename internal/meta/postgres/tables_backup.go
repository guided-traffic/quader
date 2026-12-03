package postgres

import "github.com/guided-traffic/quader/internal/backup/tables"

// Registration of the tables of 00046_backup and 00183_backup_pool_damage (R-BAK-004, R-BAK-009, R-BAK-032):
//
//   - backup_run, backup_blob_pin, backup_pool_damage: transient. The target, not the database, is the record of backups, and a
//     restored database has no run, no pin and no mark; the hold, the pins and the marks describe the targets of the old installation.
func init() {
	tables.Register("backup_run", tables.Transient, tables.Options{})
	tables.Register("backup_blob_pin", tables.Transient, tables.Options{})
	tables.Register("backup_pool_damage", tables.Transient, tables.Options{})
}
