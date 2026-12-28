package postgres

import "github.com/guided-traffic/quader/internal/backup/tables"

// Registration of the table of 00170_status_badges, 00354_status_badge_key and 00391_status_badge_endpoint (api-and-ui.md R-API-087): transient. A kept badge is
// derived from the packages, findings and verdicts the backup carries; a restored installation starts without rows, and the next
// request of each address writes its row again.
func init() {
	tables.Register("status_badge", tables.Transient, tables.Options{})
}
