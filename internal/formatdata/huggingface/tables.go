package huggingface

import "github.com/guided-traffic/quader/internal/backup/tables"

// Registrations of the tables migration 00268_huggingface_local creates, so that every table carries its export class from its
// migration on (R-BAK-004). All three are data: a local repository's commits, their listings and the branches and tags that name
// them are its clients' work, which a restore has nothing to rebuild from (R-HF-020).
//
// A table registered twice panics at start-up, so the registration lives here and nowhere else. This package is linked by the
// composition root and by cmd/quader/registry.go, which `quader migrate` needs to check the migrated schema against the registry.
func init() {
	for _, t := range []string{"huggingface_commits", "huggingface_commit_files", "huggingface_refs"} {
		tables.Register(t, tables.Data, tables.Options{})
	}
}
