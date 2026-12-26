package maven

import (
	"context"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/maven/rows"
)

// Store is the format's data port (Q-ARCH-193): the tables maven_files and maven_builds, implemented by internal/formatdata/maven and
// bound by the composition root. The hooks write through it in the item's transaction; the deploy reads through it. Where a method
// takes a transaction, a nil one reads in a transaction of its own.
type Store interface {
	// File reads the row of a path, live or the tombstone of a removed file; found is false for a path the repository never took.
	File(ctx context.Context, tx formats.Tx, repoID int64, path string) (f rows.File, found bool, err error)
	// PutFile records a stored file in tx; the tombstone of the path, which holds the same bytes (the hook checked them under the
	// package's lock), becomes live again.
	PutFile(ctx context.Context, tx formats.Tx, f rows.File) error
	// PutBuild records a snapshot build in tx at its first file; a build that is recorded stays as it is.
	PutBuild(ctx context.Context, tx formats.Tx, b rows.Build) error
	// NewestBuild reads the newest build of a snapshot version (the highest number, then the latest stamp), with its uploader and its mark:
	// the build a base-version file may join (R-MVN-028, Q-MVN-55). found is false for a version without builds. StoredAt is not set.
	NewestBuild(ctx context.Context, tx formats.Tx, repoID int64, groupID, artifactID, version string) (b rows.Build, found bool, err error)
	// NewestStampedBuild reads the newest of the builds of a snapshot version that uploader opened by a base-version deploy: the build a
	// base-version checksum file is declared in (Q-MVN-56). found is false for none. StoredAt is not set.
	NewestStampedBuild(ctx context.Context, tx formats.Tx, repoID int64, groupID, artifactID, version, uploader string) (b rows.Build, found bool, err error)
	// StoredVersions lists at most limit versions of a package that hold a live file, the newest deploy first.
	StoredVersions(ctx context.Context, repoID int64, groupID, artifactID string, limit int) ([]string, error)
	// RecordPublished records package.published of a deploy in tx.
	RecordPublished(ctx context.Context, tx formats.Tx, p rows.Published) error
	// LiveFiles lists the live files of an artifact, of one version when version is not empty, ordered by path: what the documents and
	// a base-version name are computed from (R-MVN-008, R-MVN-010).
	LiveFiles(ctx context.Context, tx formats.Tx, repoID int64, groupID, artifactID, version string) ([]rows.File, error)
	// GroupJARs lists the live main JARs (no classifier, extension jar) of a group's artifacts: the candidates of its plugin prefixes
	// (R-MVN-010). Only Path, ArtifactID, Version and StoredAt are set.
	GroupJARs(ctx context.Context, repoID int64, groupID string) ([]rows.File, error)
	// GroupPluginFacts reads, in one statement whatever the group's size, the facts of one version per artifact of a group: versions
	// maps an artifact ID to the version asked for, the answer an artifact ID to the attributes of that version (R-MVN-010). An
	// artifact whose version is not live is absent.
	GroupPluginFacts(ctx context.Context, repoID int64, groupID string, versions map[string]string) (map[string][]byte, error)
	// Archetypes lists at most limit live JARs marked as an archetype's after the key, in the key's order: what the archetype catalogue
	// is computed from (R-MVN-4900).
	Archetypes(ctx context.Context, repoID int64, after rows.ArchetypeKey, limit int) ([]rows.Archetype, error)
	// MarkRemoved makes the row of a removed file its tombstone in tx (R-MVN-013) and returns its coordinates and build; found is false
	// for a path without a live row.
	MarkRemoved(ctx context.Context, tx formats.Tx, repoID int64, path string) (f rows.File, found bool, err error)
	// MarkRestored makes the tombstone of a restored file live again in tx (R-MVN-013).
	MarkRestored(ctx context.Context, tx formats.Tx, repoID int64, path string) error
	// DeleteEmptyBuild removes the row of a snapshot build in tx when no file holds its stamp any more, live or in the trash can
	// (R-MVN-013).
	DeleteEmptyBuild(ctx context.Context, tx formats.Tx, b rows.Build) error
	// Facts are the statements of the screens and of what a version declares (view.go).
	Facts
}

// portOf asserts the data port a hook or a handler was handed.
func portOf(data any) (Store, error) {
	if st, ok := data.(Store); ok && st != nil {
		return st, nil
	}
	return nil, errs.E(errs.Internal, errs.CodeInternal, "maven: the data port is not bound")
}

// hostPort is the data port of the host a handler runs on.
func hostPort(h formats.DataPorts) (Store, error) {
	if h == nil {
		return portOf(nil)
	}
	return portOf(h.FormatData(ID))
}
