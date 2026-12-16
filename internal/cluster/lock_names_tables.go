package cluster

import "github.com/guided-traffic/quader/internal/backup/tables"

// The identities of the locks of a name (lock_names, LockRepositoryName) are transient: a restored installation starts without them and
// the next lock of a name inserts its row again (R-ARCH-017, R-BAK-004).
func init() {
	tables.Register("lock_names", tables.Transient, tables.Options{})
}
