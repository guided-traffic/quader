package deb

import (
	"github.com/guided-traffic/quader/internal/backup/tables"
	"github.com/guided-traffic/quader/internal/meta"
)

// Registrations of the tables the migrations 00060_deb, 00062_deb_remote, 00064_deb_remote_files, 00114_remote_curation
// (deb_remote_descriptions, the long descriptions the search of R-DEB-036 reads), 00334_deb_remote_index_generations,
// 00362_deb_index_sums and 00386_deb_remote_floors create, so that every table carries its export class from its migration on (R-BAK-004).
//
// Every table is data (R-DEB-032): a restore brings back the suites with their sequence numbers, the stored files' rows and
// coordinates, and the generations that by-hash retention reads; the signing keys are the custody's
// (internal/repokeys). The tables of a remote are its cache rows: a restore without remote caches deletes them with the cache (R-BAK-008,
// R-DEB-023); the purge that does so is PurgeRemoteCaches (restore_purge.go), and the descriptions go with their index by the
// foreign key's cascade. deb_remote_floors is no cache row: every restore brings the rollback floors back (R-DEB-019, Q-DEB-37510). The suites and components recorded of a cached file (migration 00192_deb_remote_coordinates, R-DEB-025) go
// with the file's item by the same cascade.
//
// A table registered twice panics at start-up, so the registration lives here and nowhere else. This package is linked by the
// composition root and by cmd/quader/registry.go, which `quader migrate` needs to check the migrated schema against the registry.
func init() {
	for _, t := range []string{
		"deb_suites", "deb_binaries", "deb_coordinates", "deb_index_sums", "deb_generations",
		"deb_remote_releases", "deb_remote_files", "deb_remote_indexes", "deb_remote_entries", "deb_remote_descriptions",
		"deb_remote_coordinates", "deb_remote_floors",
	} {
		tables.Register(t, tables.Data, tables.Options{})
	}
	// What the reader of the stored package files kept (R-DEB-039, migration 00132_deb_contents; the maintainer scripts of R-DEB-3980,
	// migration 00370_deb_scripts) is derived from them: a backup does not export it, and after a restore the task describe, which a
	// starting worker queues while a file is unread, reads the files again.
	tables.Register("deb_contents", tables.Transient, tables.Options{})
	tables.Register("deb_scripts", tables.Transient, tables.Options{})
	// The generations of a remote's index paths that are not live (migration 00334, R-DEB-023, Q-DEB-175): restored with the rows they
	// name, so the housekeeping finds and deletes those of a parse the backup caught halfway; they go with their index.
	tables.Register("deb_remote_index_generations", tables.Data, tables.Options{})
	// When a remote's failed verification last wrote its security event (migration 00185, R-DEB-020, Q-DEB-146) is a recent fact: after
	// a restore the next failure writes the event again.
	tables.Register("deb_remote_signature_events", tables.Transient, tables.Options{})
	// Clients hold a suite's changeSeq for the index state read (R-DEB-014): a restore raises both numbers by 2^32 so that none
	// repeats with different content (R-ARCH-009, R-BAK-022, R-DEB-032).
	meta.RegisterRevisionColumn("deb_suites", "change_seq")
	meta.RegisterRevisionColumn("deb_suites", "built_seq")
}
