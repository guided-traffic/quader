package postgres

import (
	"github.com/guided-traffic/quader/internal/backup/tables"
	"github.com/guided-traffic/quader/internal/meta"
)

// Registration of the table of 00265_proxy_offline_switch (repositories-and-proxy.md R-REPO-031): the runtime offline switch is a
// decision of the administrator, data a backup keeps. After a restore the journal switches it on again when it was switched on after
// the restore point (Q-REPO-578).
func init() {
	tables.Register("proxy_offline_switch", tables.Data, tables.Options{})

	// revision is the switch's ETag (R-API-012); a restore raises it like every client-held revision (R-BAK-022), so a PUT prepared
	// against the state before the restore is refused with 412 and cannot turn the restored switch off unnoticed.
	meta.RegisterRevisionColumn("proxy_offline_switch", "revision")
}
