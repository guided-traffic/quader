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
	// StoredVersions lists at most limit versions of a package that hold a live file, the newest deploy first.
	StoredVersions(ctx context.Context, repoID int64, groupID, artifactID string, limit int) ([]string, error)
	// RecordPublished records package.published of a deploy in tx.
	RecordPublished(ctx context.Context, tx formats.Tx, p rows.Published) error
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
