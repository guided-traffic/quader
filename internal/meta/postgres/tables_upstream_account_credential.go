package postgres

import "github.com/guided-traffic/quader/internal/backup/tables"

// Registration of the tables of 00182_upstream_account_credential (R-REPO-077, Q-REPO-495): data. The fingerprints and their key are
// restored together, so a replica that reads a credential the snapshot already held records no new event for it.
func init() {
	tables.Register("upstream_account_fingerprint_key", tables.Data, tables.Options{})
	tables.Register("upstream_account_credential", tables.Data, tables.Options{})
}
