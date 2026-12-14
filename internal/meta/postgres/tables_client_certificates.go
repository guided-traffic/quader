package postgres

import (
	"github.com/guided-traffic/quader/internal/backup/tables"
)

// Registration of the table of 00266_client_certificates (repositories-and-proxy.md R-REPO-034): an administrator's named client
// certificates are configuration a backup keeps. A certificate's private key travels sealed, so a restore needs the key ring like every
// sealed column.
func init() {
	tables.Register("client_certificates", tables.Data, tables.Options{})
}
