package postgres

import "github.com/guided-traffic/quader/internal/backup/tables"

// Registration of the tables of 00046_backup, 00183_backup_pool_damage and 00208_backup_verification (R-BAK-004, R-BAK-009,
// R-BAK-019, R-BAK-032):
//
//   - backup_run, backup_blob_pin, backup_pool_damage, backup_verification: transient. The target, not the database, is the record of
//     backups, and a restored database has no run, no pin, no mark and no verification; the hold, the pins, the marks and the
//     verifications describe the targets of the old installation (Q-BAK-85).
func init() {
	tables.Register("backup_run", tables.Transient, tables.Options{})
	tables.Register("backup_blob_pin", tables.Transient, tables.Options{})
	tables.Register("backup_pool_damage", tables.Transient, tables.Options{})
	tables.Register("backup_verification", tables.Transient, tables.Options{})
}
