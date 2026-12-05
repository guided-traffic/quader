package postgres

import (
	"github.com/guided-traffic/quader/internal/backup/tables"
	"github.com/guided-traffic/quader/internal/meta"
)

// Registration of the tables of 00204_cleanup_rules (storage.md R-STOR-037 to R-STOR-042, R-STOR-047): data. A rule, its marks and its
// exceptions are a person's decisions; the runs and their items are the history an administrator reads after a disaster; the gate is
// its one row. A run the backup caught while it ran is failed by the restored installation's dispatch (worker_lost), because its job is
// not restored.
func init() {
	for _, name := range []string{"cleanup_rules", "cleanup_runs", "cleanup_run_items", "cleanup_marks", "cleanup_exceptions", "cleanup_run_gate"} {
		tables.Register(name, tables.Data, tables.Options{})
	}

	// revision is a rule's ETag (R-API-012); a restore raises it like every client-held revision (R-BAK-022), so a change prepared
	// against the rule as it stood before the restore is refused with 412.
	meta.RegisterRevisionColumn("cleanup_rules", "revision")
}
