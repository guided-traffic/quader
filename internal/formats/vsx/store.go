package vsx

import (
	"context"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/vsx/rows"
)

// Store is the data port of the format (Q-ARCH-193, R-VSX-013): the rows of vsx_extensions, vsx_versions and vsx_files, and the documents
// a remote stores. internal/formatdata/vsx implements it; the format runs no SQL. Every call takes the transaction it runs in, nil for a
// short one of its own.
type Store interface {
	// MirrorExtension writes what an extension's document says of the extension: its spelling, display name and facts. A remote holds
	// one row per folded ID.
	MirrorExtension(ctx context.Context, tx formats.Tx, repoID int64, e rows.Extension) error
	// MirrorPage writes the versions one stored page of the upstream's version list names, with the extension's row where there is none
	// yet. A version the page named before and names no longer is deleted, unless its .vsix is stored: that one is held, its row kept
	// with Page "" (R-REPO-079).
	MirrorPage(ctx context.Context, tx formats.Tx, repoID int64, e rows.Extension, page string, versions []rows.Version) error
	// DropPages takes the rows the removed pages wrote, as a page's removal by the cache's cleanup takes them (R-STOR-045): the versions
	// they list whose .vsix is not stored, and an extension left with no version and no file.
	DropPages(ctx context.Context, tx formats.Tx, repoID int64, pages []string) error
	// ListedVersion reads the row of one version and platform of an extension by its folded ID; found is false for none.
	ListedVersion(ctx context.Context, tx formats.Tx, repoID int64, folded, version, platform string) (v rows.Version, found bool, err error)
	// PutFile records a stored .vsix of an extension with its signature check, in the transaction that commits its item.
	PutFile(ctx context.Context, tx formats.Tx, repoID int64, folded string, f rows.File) error
	// StoredDocument reads the upstream's document a remote stores at path, whole and verified against its digest; found is false when
	// none is stored or it is larger than limit.
	StoredDocument(ctx context.Context, tx formats.Tx, repoID int64, path string, limit int64) (doc []byte, found bool, err error)
	// Extensions reads the extensions of the folded IDs given, each with every version and platform its rows hold, in no order; an ID
	// the repository holds no row of is left out (R-VSX-007, R-VSX-013).
	Extensions(ctx context.Context, tx formats.Tx, repoID int64, folded []string) ([]rows.Listed, error)
	// Folded lists the folded ID of every extension the repository holds a row of: the gallery's own identifiers are derived from them
	// (R-VSX-009).
	Folded(ctx context.Context, tx formats.Tx, repoID int64) ([]string, error)
	// Mapped returns those of the stored paths given whose upstream address a page recorded (R-REPO-043): the documents of a version
	// its upstream lists (R-VSX-008).
	Mapped(ctx context.Context, tx formats.Tx, repoID int64, paths []string) ([]string, error)
	// KeyStored makes the job signature-verify check again, in the fill's transaction, the signatures of the remote's stored .vsix files
	// whose version names the key the remote has just stored and that read No key (H-4580, Q-VSX-70).
	KeyStored(ctx context.Context, tx formats.Tx, repoID int64, keyID string) error
}

// portOf is the bound data port, which the composition root binds (internal/app/wire_formats.go).
func portOf(data any) (Store, error) {
	st, ok := data.(Store)
	if !ok || st == nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "vsx: the data port is not bound")
	}
	return st, nil
}
