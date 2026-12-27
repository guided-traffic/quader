package postgres

import "github.com/guided-traffic/quader/internal/backup/tables"

// Registration of the tables of 00178_break_glass_password (R-AUTH-014, Q-AUTH-610): data. A restore keeps the passwords that were
// replaced, so a replica that mounts one of them still refuses the local login, and the key their fingerprints are made with.
func init() {
	tables.Register("break_glass_fingerprint_key", tables.Data, tables.Options{})
	tables.Register("break_glass_password", tables.Data, tables.Options{})
	// 00210_break_glass_security_keys (R-AUTH-048): transient. A used challenge matters for two minutes, and a restore ends every
	// session anyway.
	tables.Register("break_glass_challenge_used", tables.Transient, tables.Options{})
	// 00377_break_glass_key_counter (R-AUTH-048): data. A restored counter is at most behind the key's, so the next sign-in passes.
	tables.Register("break_glass_key_counter", tables.Data, tables.Options{})
}
