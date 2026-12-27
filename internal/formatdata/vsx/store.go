// Package vsx is the data port of the VS Code extension format (Q-ARCH-193, formats/vsx.md R-VSX-013 to R-VSX-015, R-VSX-027 to
// R-VSX-030): the statements on vsx_extensions, vsx_versions and vsx_files (internal/meta/postgres/queries/vsx.sql) behind the Store
// interface that internal/formats/vsx declares, the audit events of a publish, and the documents a remote stores. The format runs no SQL; this package holds it, and the composition root binds one value per
// replica. The values that cross it are those of internal/formats/vsx/rows, a leaf.
package vsx

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/backup/tables"
	"github.com/guided-traffic/quader/internal/cache"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/formats/vsx/rows"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/qname"
)

// The tables are data (R-BAK-004): a restore brings back what a remote knew of its extensions with the files it holds. A restore that left
// the remote caches out empties them (PurgeRemoteCaches).
//
// A table registered twice panics at start-up, so the registration lives here and nowhere else. This package is linked by the
// composition root and by cmd/quader/registry.go, which `quader migrate` needs to check the migrated schema against the registry.
func init() {
	tables.Register("vsx_extensions", tables.Data, tables.Options{})
	tables.Register("vsx_versions", tables.Data, tables.Options{})
	tables.Register("vsx_files", tables.Data, tables.Options{})
}

// BlobReader reads a stored blob whole, verified against its digest.
type BlobReader interface {
	Open(ctx context.Context, sha256 [32]byte, size int64) (io.ReadCloser, error)
}

// BlobRanges reads a stored blob by ranges, unverified: a readme or an icon out of a .vsix is display content, never executed (R-STOR-013).
type BlobRanges interface {
	ReaderAt(ctx context.Context, sha256 []byte, size int64) io.ReaderAt
}

// Options configure [New].
type Options struct {
	// DB reads outside a transaction.
	DB meta.Runner
	// Blobs reads the documents a remote stores: the .sigzip and the key the fill's check reads; nil finds none.
	Blobs BlobReader
	// Ranges gives the package view its ranged reads over a stored .vsix, whose readme and icon it reads (formats/vsx.md R-VSX-025); nil
	// reads none.
	Ranges BlobRanges
	// Signatures makes the signatures of a key a remote has just stored due again (formats/vsx.md Q-VSX-70); nil checks none again.
	Signatures KeyRechecker
	// Recorder writes the audit events of a publish in its transaction; nil records nothing.
	Recorder audit.Recorder
	// Source and Actor describe the client and the actor of the request of an event; nil leaves the source empty and names the actor by
	// its principal's ID.
	Source func(ctx context.Context) audit.Source
	Actor  func(ctx context.Context) audit.Actor
	// Caches is the replica's cache registry, which the zip directories of stored .vsix files are kept in; nil keeps none.
	Caches *cache.Registry
}

// KeyRechecker makes due again, in tx, the no_key signatures of openvsx-ed25519 a remote attaches whose .vsix names the key, and wakes
// their check; the signature store (internal/signatures/store) implements it.
type KeyRechecker interface {
	RecheckVSXKey(ctx context.Context, tx meta.Tx, repoID int64, keyID string) (int64, error)
}

// Store implements the data port of the format.
type Store struct {
	o           Options
	directories *cache.Cache[string, *untrusted.ZipDirectory] // nil without a registry
}

// New creates the store.
func New(o Options) (*Store, error) {
	if o.DB == nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "vsx: the data port needs a database")
	}
	return &Store{o: o, directories: newDirectories(o.Caches)}, nil
}

var errForeignTx = errors.New("vsx: the transaction is not one of internal/meta/postgres")

func txQueries(tx meta.Tx) (*q.Queries, error) {
	ptx, ok := postgres.Unwrap(tx)
	if !ok {
		return nil, errForeignTx
	}
	return q.New(ptx), nil
}

// run runs fn in tx when there is one and in a short transaction of its own otherwise.
func (s *Store) run(ctx context.Context, tx meta.Tx, fn func(qs *q.Queries) error) error {
	in := func(tx meta.Tx) error {
		qs, err := txQueries(tx)
		if err != nil {
			return err
		}
		return fn(qs)
	}
	if tx != nil {
		return in(tx)
	}
	return s.o.DB.InTx(ctx, in)
}

// facts is the extension's facts as jsonb: an object, {} for none.
func facts(b []byte) []byte {
	if len(b) == 0 {
		return []byte("{}")
	}
	return b
}

// MirrorExtension implements the port.
func (s *Store) MirrorExtension(ctx context.Context, tx meta.Tx, repoID int64, e rows.Extension) error {
	return s.run(ctx, tx, func(qs *q.Queries) error {
		return qs.VsxMirrorExtension(ctx, q.VsxMirrorExtensionParams{
			RepoID: repoID, Folded: e.Folded, Namespace: e.Namespace, Name: e.Name, DisplayName: e.DisplayName, Facts: facts(e.Facts),
		})
	})
}

// MirrorPage implements the port: the extension's row where there is none, every version the page lists, then the versions the page
// wrote before and lists no longer, held where their .vsix is stored and deleted otherwise. A page lists at most 100 versions, which
// readPage of the format holds the upstream to, one statement each.
func (s *Store) MirrorPage(ctx context.Context, tx meta.Tx, repoID int64, e rows.Extension, page string, versions []rows.Version) error {
	return s.run(ctx, tx, func(qs *q.Queries) error {
		err := qs.VsxEnsureExtension(ctx, q.VsxEnsureExtensionParams{
			RepoID: repoID, Folded: e.Folded, Namespace: e.Namespace, Name: e.Name, DisplayName: e.DisplayName, Facts: facts(e.Facts),
		})
		if err != nil {
			return err
		}
		listed := make([]string, 0, len(versions))
		for _, v := range versions {
			listed = append(listed, v.Version+"/"+v.Platform)
			if err := qs.VsxPutVersion(ctx, versionParams(repoID, e.Folded, page, v)); err != nil {
				return err
			}
		}
		return dropUnlisted(ctx, qs, repoID, []string{page}, listed)
	})
}

// versionParams are the statement's values of a version's row.
func versionParams(repoID int64, folded, page string, v rows.Version) q.VsxPutVersionParams {
	p := q.VsxPutVersionParams{
		RepoID: repoID, Folded: folded, Version: v.Version, Platform: v.Platform, SortKey: v.SortKey, PreRelease: v.PreRelease,
		Engine: v.Engine, Dependencies: textArray(v.Dependencies), Pack: textArray(v.Pack), Web: v.Web, SignatureListed: v.SignatureListed,
		Sha256Listed: v.SHA256Listed, KeyID: v.KeyID, Page: page,
	}
	if !v.PublishedAt.IsZero() {
		p.PublishedAtUs = v.PublishedAt.UnixMicro()
	}
	if p.SortKey == nil {
		p.SortKey = []byte{}
	}
	return p
}

// dropUnlisted holds the versions the pages wrote that are not listed and whose .vsix is stored, and deletes the others.
func dropUnlisted(ctx context.Context, qs *q.Queries, repoID int64, pages, listed []string) error {
	if err := qs.VsxHoldUnlisted(ctx, q.VsxHoldUnlistedParams{RepoID: repoID, Pages: pages, Listed: listed}); err != nil {
		return err
	}
	return qs.VsxDropUnlisted(ctx, q.VsxDropUnlistedParams{RepoID: repoID, Pages: pages, Listed: listed})
}

// DropPages implements the port.
func (s *Store) DropPages(ctx context.Context, tx meta.Tx, repoID int64, pages []string) error {
	if len(pages) == 0 {
		return nil
	}
	return s.run(ctx, tx, func(qs *q.Queries) error {
		folded, err := qs.VsxPagesExtensions(ctx, q.VsxPagesExtensionsParams{RepoID: repoID, Pages: pages})
		if err != nil {
			return err
		}
		if err := dropUnlisted(ctx, qs, repoID, pages, []string{}); err != nil {
			return err
		}
		return qs.VsxDropBareExtensions(ctx, q.VsxDropBareExtensionsParams{RepoID: repoID, Folded: textArray(folded)})
	})
}

// ListedVersion implements the port.
func (s *Store) ListedVersion(ctx context.Context, tx meta.Tx, repoID int64, folded, version, platform string) (rows.Version, bool, error) {
	var r q.VsxListedVersionRow
	err := s.run(ctx, tx, func(qs *q.Queries) (err error) {
		r, err = qs.VsxListedVersion(ctx, q.VsxListedVersionParams{RepoID: repoID, Folded: folded, Version: version, Platform: platform})
		return err
	})
	switch {
	case postgres.IsNoRows(err):
		return rows.Version{}, false, nil
	case err != nil:
		return rows.Version{}, false, err
	}
	v := rows.Version{
		Version: r.Version, Platform: r.Platform, SortKey: r.SortKey, PreRelease: r.PreRelease, Engine: r.Engine,
		Dependencies: slices.Clip(r.Dependencies), Pack: slices.Clip(r.Pack), Web: r.Web, SignatureListed: r.SignatureListed,
		SHA256Listed: r.Sha256Listed, KeyID: r.KeyID, Page: r.Page,
	}
	if r.PublishedAtUs != 0 {
		v.PublishedAt = time.UnixMicro(r.PublishedAtUs).UTC()
	}
	v.SeenAt = time.UnixMicro(r.SeenAtUs).UTC()
	return v, true, nil
}

// Extensions implements the port: two statements, whatever the number of IDs.
func (s *Store) Extensions(ctx context.Context, tx meta.Tx, repoID int64, folded []string) ([]rows.Listed, error) {
	if len(folded) == 0 {
		return nil, nil
	}
	var (
		es []q.VsxExtensionsOfRow
		vs []q.VsxVersionsOfRow
	)
	err := s.run(ctx, tx, func(qs *q.Queries) (err error) {
		if es, err = qs.VsxExtensionsOf(ctx, q.VsxExtensionsOfParams{RepoID: repoID, Folded: folded}); err != nil {
			return err
		}
		vs, err = qs.VsxVersionsOf(ctx, q.VsxVersionsOfParams{RepoID: repoID, Folded: folded})
		return err
	})
	if err != nil {
		return nil, err
	}
	at := make(map[string]int, len(es))
	out := make([]rows.Listed, 0, len(es))
	for _, e := range es {
		at[e.Folded] = len(out)
		out = append(out, rows.Listed{Extension: rows.Extension{
			Folded: e.Folded, Namespace: e.Namespace, Name: e.Name, DisplayName: e.DisplayName, Facts: e.Facts,
		}})
	}
	for _, r := range vs {
		i, ok := at[r.Folded]
		if !ok {
			continue
		}
		v := rows.Version{
			Version: r.Version, Platform: r.Platform, SortKey: r.SortKey, PreRelease: r.PreRelease, Engine: r.Engine,
			Dependencies: slices.Clip(r.Dependencies), Pack: slices.Clip(r.Pack), Web: r.Web, SignatureListed: r.SignatureListed,
			SHA256Listed: r.Sha256Listed, KeyID: r.KeyID, Page: r.Page, Assets: r.Assets,
		}
		if r.PublishedAtUs != 0 {
			v.PublishedAt = time.UnixMicro(r.PublishedAtUs).UTC()
		}
		v.SeenAt = time.UnixMicro(r.SeenAtUs).UTC()
		out[i].Versions = append(out[i].Versions, v)
	}
	return out, nil
}

// Folded implements the port.
func (s *Store) Folded(ctx context.Context, tx meta.Tx, repoID int64) ([]string, error) {
	var out []string
	err := s.run(ctx, tx, func(qs *q.Queries) (err error) {
		out, err = qs.VsxFolded(ctx, repoID)
		return err
	})
	return out, err
}

// Mapped implements the port.
func (s *Store) Mapped(ctx context.Context, tx meta.Tx, repoID int64, paths []string) ([]string, error) {
	if len(paths) == 0 {
		return nil, nil
	}
	var out []string
	err := s.run(ctx, tx, func(qs *q.Queries) (err error) {
		out, err = qs.VsxMapped(ctx, q.VsxMappedParams{RepoID: repoID, Paths: paths})
		return err
	})
	return out, err
}

// KeyStored implements the port: the signature store makes the remote's no_key signatures of the key due again, in the fill's
// transaction.
func (s *Store) KeyStored(ctx context.Context, tx meta.Tx, repoID int64, keyID string) error {
	if s.o.Signatures == nil {
		return nil
	}
	_, err := s.o.Signatures.RecheckVSXKey(ctx, tx, repoID, keyID)
	return err
}

// PutFile implements the port.
func (s *Store) PutFile(ctx context.Context, tx meta.Tx, repoID int64, folded string, f rows.File) error {
	contents, err := json.Marshal(f.Contents)
	if err != nil {
		return err
	}
	return s.run(ctx, tx, func(qs *q.Queries) error {
		return qs.VsxPutFile(ctx, q.VsxPutFileParams{
			ItemID: f.ItemID, RepoID: repoID, Folded: folded, Version: f.Version, Platform: f.Platform, Signature: f.Signature, KeyID: f.KeyID,
			Contents: contents, Assets: textArray(f.Assets),
		})
	})
}

// StoredDocument implements the port: the upstream's document a remote stores at path, read whole from the blob store and verified
// against its digest; none when it is not stored or larger than limit.
func (s *Store) StoredDocument(ctx context.Context, tx meta.Tx, repoID int64, path string, limit int64) ([]byte, bool, error) {
	if s.o.Blobs == nil {
		return nil, false, nil
	}
	var r q.VsxStoredDocumentRow
	err := s.run(ctx, tx, func(qs *q.Queries) (err error) {
		r, err = qs.VsxStoredDocument(ctx, q.VsxStoredDocumentParams{RepoID: repoID, Path: path})
		return err
	})
	switch {
	case postgres.IsNoRows(err):
		return nil, false, nil
	case err != nil:
		return nil, false, err
	case r.Size > limit || len(r.BlobSha256) != 32:
		return nil, false, nil
	}
	rc, err := s.o.Blobs.Open(ctx, [32]byte(r.BlobSha256), r.Size)
	if err != nil {
		return nil, false, err
	}
	defer func() { _ = rc.Close() }()
	doc, err := io.ReadAll(io.LimitReader(rc, limit+1))
	if err != nil {
		return nil, false, err
	}
	return doc, int64(len(doc)) <= limit, nil
}

// textArray is a list a text[] parameter binds as an empty array, never as NULL, which ANY would compare to unknown.
func textArray(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// EraseFunc empties one remote repository's cached items through the storage delete path (R-STOR-018, the trash can bypassed), so the
// rows of its files go with its items. It is idempotent.
type EraseFunc func(ctx context.Context, repoID int64, name qname.Repo, format string) error

// PurgeRemoteCaches empties the cache of every VS Code extension remote after a restore from a backup that left the remote caches out
// (R-BAK-008, formats/vsx.md R-VSX-013): per repository the cached .vsix files through erase, then its cache entries (the stored documents
// among them) and its extensions' rows, so that the first request reads the upstream as on an empty remote. A resumed restore runs it
// again; every step finds what is left.
func PurgeRemoteCaches(ctx context.Context, db meta.Runner, erase EraseFunc) error {
	type remote struct {
		id   int64
		name qname.Repo
	}
	var repos []remote
	err := db.InTx(ctx, func(tx meta.Tx) error {
		repos = repos[:0]
		qs, err := txQueries(tx)
		if err != nil {
			return err
		}
		rs, err := qs.BackupRemoteRepositories(ctx, "vsx")
		if err != nil {
			return err
		}
		for _, r := range rs {
			repos = append(repos, remote{id: r.ID, name: qname.Repo{Project: r.ProjectKey, Key: r.Key}})
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("vsx remote caches: list the repositories: %w", err)
	}
	for _, r := range repos {
		if err := erase(ctx, r.id, r.name, "vsx"); err != nil {
			return fmt.Errorf("vsx remote caches: empty %s/%s: %w", r.name.Project, r.name.Key, err)
		}
		err := db.InTx(ctx, func(tx meta.Tx) error {
			qs, err := txQueries(tx)
			if err != nil {
				return err
			}
			if _, err := qs.BackupDeleteCacheEntries(ctx, r.id); err != nil {
				return err
			}
			_, err = qs.BackupVsxDeleteRemoteExtensions(ctx, r.id)
			return err
		})
		if err != nil {
			return fmt.Errorf("vsx remote caches: drop the rows of %s/%s: %w", r.name.Project, r.name.Key, err)
		}
	}
	return nil
}
