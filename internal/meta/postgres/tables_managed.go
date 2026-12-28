package postgres

import "github.com/guided-traffic/quader/internal/backup/tables"

// Registration of the table of 00231_managed_marker, with the theme's column of 00394 (R-TFP-013, R-BAK-004). It is data: a restore brings back which pipeline wrote
// a project, a member, a repository, a policy, a CI mapping or the theme last, so the notice of the screens stands after it. Its rows load
// after the objects and the principals they reference; the restore orders tables by their foreign keys.
func init() {
	tables.Register("managed_marker", tables.Data, tables.Options{})
}
