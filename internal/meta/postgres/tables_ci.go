package postgres

import (
	"github.com/guided-traffic/quader/internal/backup/tables"
	"github.com/guided-traffic/quader/internal/meta"
)

// Registrations of the tables of 00026_ci_oidc (R-CI-001, R-BAK-004), so that the migration test
// passes and every table carries its export class from its migration on.
//
//   - ci_issuers, ci_mappings, ci_subject_token_uses, ci_token_issuances: data. A restore brings back
//     the issuers, the mappings, the replay set (a jti used before the snapshot stays used, R-CI-018)
//     and the issuance records (R-CI-029).
//   - ci_issuer_keys: transient. A restored installation starts without key sets and fetches them
//     again; a restored copy would accept a key the issuer has since removed (R-CI-003).
func init() {
	tables.Register("ci_issuers", tables.Data, tables.Options{})
	tables.Register("ci_issuer_keys", tables.Transient, tables.Options{})
	tables.Register("ci_mappings", tables.Data, tables.Options{})
	tables.Register("ci_subject_token_uses", tables.Data, tables.Options{})
	tables.Register("ci_token_issuances", tables.Data, tables.Options{})

	// 00201_ci_provider_accounts (R-CI-037, R-AUTH-047): the provider connections quader migrate applies from the values and the
	// account links of users are data; the access of a session, sealed with its cookie, is transient like the session itself.
	tables.Register("ci_provider_connections", tables.Data, tables.Options{})
	tables.Register("user_ci_account", tables.Data, tables.Options{})
	tables.Register("user_ci_account_token", tables.Transient, tables.Options{})

	// 00220_ci_delegations (R-CI-023): a delegation is data like the mappings of its tier, which name it; its version is the
	// ETag of R-CI-002's concurrency, raised by a restore like every client-held revision (R-BAK-022).
	tables.Register("ci_delegations", tables.Data, tables.Options{})
	meta.RegisterRevisionColumn("ci_delegations", "version")

	// version is the ETag of an issuer and of a mapping (R-CI-002, R-CI-019); mappings_version is
	// the counter the exchange compares (R-CI-007, Q-CI-15). A restore raises each by 2^32 like
	// every client-held revision (R-BAK-022).
	meta.RegisterRevisionColumn("ci_issuers", "version")
	meta.RegisterRevisionColumn("ci_issuers", "mappings_version")
	meta.RegisterRevisionColumn("ci_mappings", "version")
	// grant_version is the number an issued CI token carries of its mapping (R-CI-017, migration 00167). A restore
	// raises it too: a restored mapping would otherwise stand at a number a token issued after the snapshot holds
	// for other content, and that token's contribution would count again.
	meta.RegisterRevisionColumn("ci_mappings", "grant_version")
}
