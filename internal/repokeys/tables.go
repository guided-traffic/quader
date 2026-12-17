package repokeys

import (
	"github.com/guided-traffic/quader/internal/backup/tables"
	"github.com/guided-traffic/quader/internal/secrets"
)

// SealedColumn is the sealed column of the private keys (R-ARCH-021): a key is sealed with the stored-secret key ring, bound to its row
// (the id) and its column, so a sealed key copied to another row does not open. Registering it is what makes `quader admin secrets
// status`, the start-up canary and `secrets-reencrypt` cover it; a retired key has none (NULL).
var SealedColumn = secrets.Register("repo_signing_keys", "id", "private_key")

// The table of migration 00296_repo_signing_keys is data (R-BAK-004): a restore brings back the keys with their sealed private keys, so a
// repository keeps its signature identity with the key ring in escrow (R-BAK-028), and the journal's replay withholds what was retired
// after the snapshot (journal.go). A table registered twice panics at start-up, so the registration lives here and nowhere else; the
// package is linked by the composition root and by cmd/quader/registry.go.
func init() { tables.Register("repo_signing_keys", tables.Data, tables.Options{}) }
