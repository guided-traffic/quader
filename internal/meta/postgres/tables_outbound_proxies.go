package postgres

import (
	"github.com/guided-traffic/quader/internal/backup/tables"
	"github.com/guided-traffic/quader/internal/meta"
)

// Registration of the table of 00262_outbound_proxies (repositories-and-proxy.md R-REPO-037): an administrator's named outbound
// proxies are configuration a backup keeps. A proxy's password travels sealed, so a restore needs the key ring like every sealed
// column.
func init() {
	tables.Register("outbound_proxies", tables.Data, tables.Options{})

	// revision is a proxy's ETag (R-API-012); a restore raises it like every client-held revision (R-BAK-022).
	meta.RegisterRevisionColumn("outbound_proxies", "revision")
}
