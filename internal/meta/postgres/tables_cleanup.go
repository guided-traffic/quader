package postgres

import "github.com/guided-traffic/quader/internal/backup/tables"

// Registration of the tables of 00204_cleanup_rules (storage.md R-STOR-037 to R-STOR-042, R-STOR-047): data. A rule, its marks and its
// exceptions are a person's decisions; the runs and their items are the history an administrator reads after a disaster; the gate is
// its one row. A run the backup caught while it ran is failed by the restored installation's dispatch (worker_lost), because its job is
// not restored.
func init() {
	for _, name := range []string{"cleanup_rules", "cleanup_runs", "cleanup_run_items", "cleanup_marks", "cleanup_exceptions", "cleanup_run_gate"} {
		tables.Register(name, tables.Data, tables.Options{})
	}
}
