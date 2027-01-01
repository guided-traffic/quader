// Package terraform is the data port of the terraform format (Q-ARCH-193, formats/terraform.md R-TF-003 to R-TF-008, R-TF-011,
// R-TF-021, R-TF-022): the statements on tf_versions, tf_files, tf_tombstones, tf_signing_keys and tf_signatures
// (internal/meta/postgres/queries/terraform.sql, migrations 00228, 00230, 00232 and 00235), behind the Store interface that
// internal/formats/terraform declares, the signing keys of the local repositories (generated at the creation or as the next key of a
// rotation, or imported, sealed with the stored-secret key ring, opened only to sign), the job terraform-reindex that rebuilds the rows
// of the modules and the provider versions from the stored files, and the job terraform-resign that signs every provider version with
// the next key. The format runs no SQL; this package holds it, and the composition root binds one value per replica. It
// is a domain package: the values that cross it are those of internal/formats/terraform/rows, a leaf.
package terraform

import (
	"context"
	"errors"
	"slices"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/backup/tables"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/terraform/rows"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/secrets"
)

// The tables of migrations 00228, 00230, 00232, 00235, 00236 and 00271 are data (R-BAK-004, R-TF-008, R-TF-021, R-TF-022, R-TF-023): a
// restore brings back the rows of the stored versions with their items and their modules' views, the tombstones that keep a deleted
// number from being published again, the signing keys with their sealed private keys and the signatures of a rotation, so that the
// restored signatures verify with the keys the download answers name, and the documentation sets, of which a remote's could not be read
// again from its source; the reindex rebuilds the rows of the versions, a module's views and a published version's set from its archive,
// never a tombstone, a key or a signature.
func init() {
	for _, t := range []string{
		"tf_versions", "tf_files", "tf_tombstones", "tf_signing_keys", "tf_signatures", "tf_doc_sets", "tf_doc_pages", "tf_module_views",
	} {
		tables.Register(t, tables.Data, tables.Options{})
	}
}

// Options configure [New].
type Options struct {
	// DB reads outside a transaction.
	DB meta.Runner
	// Jobs enqueues the reindex; nil on a replica that enqueues none (a restore), whose reindex answers 501.
	Jobs Jobs
	// Ring seals and opens the private signing keys (R-ARCH-021); without it no key is created and nothing is signed.
	Ring *secrets.KeyRing
	// Blobs reads a provider version's stored signature and manifest for the reindex (R-TF-011); without it the reindex of the
	// providers answers not_implemented.
	Blobs BlobReader
	// Ranges reads a stored module archive for its README (R-TF-022); without it the reindex of the modules answers not_implemented.
	Ranges BlobRanges
	// Recorder records the events of a key's creation and of a publish in their transactions; nil records none.
	Recorder audit.Recorder
	// Source describes the request of an event; Actor its principal.
	Source func(ctx context.Context) audit.Source
	Actor  func(ctx context.Context) audit.Actor
	// Rechecks has a remote version's signature checked again once an answer with other keys is stored (signatures.md R-SIG-006); nil does
	// nothing.
	Rechecks KeyRechecker
}

// KeyRechecker makes due again, in tx, the signatures a remote attaches below folder that the keys its upstream announces may decide
// otherwise, and wakes their check; the signature store (internal/signatures/store) implements it.
type KeyRechecker interface {
	RecheckStoredKeys(ctx context.Context, tx meta.Tx, repoID int64, folder string) (int64, error)
}

// Store implements the data port of the format.
type Store struct {
	o Options
	// locations are the module locations held for a fetch without a client's request (locations.go).
	locations locations
}

// New creates the store.
func New(o Options) (*Store, error) {
	if o.DB == nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "terraform: the data port needs a database")
	}
	return &Store{o: o}, nil
}

var errForeignTx = errors.New("terraform: the transaction is not one of internal/meta/postgres")

func txQueries(tx meta.Tx) (*q.Queries, error) {
	ptx, ok := postgres.Unwrap(tx)
	if !ok {
		return nil, errForeignTx
	}
	return q.New(ptx), nil
}

// read runs fn in tx when there is one and in a short transaction of its own otherwise.
func (s *Store) read(ctx context.Context, tx meta.Tx, fn func(qs *q.Queries) error) error {
	run := func(tx meta.Tx) error {
		qs, err := txQueries(tx)
		if err != nil {
			return err
		}
		return fn(qs)
	}
	if tx != nil {
		return run(tx)
	}
	return s.o.DB.InTx(ctx, run)
}

// PutVersion implements the port: the row of a version and of each of its files.
func (s *Store) PutVersion(ctx context.Context, tx meta.Tx, v rows.Version) error {
	qs, err := txQueries(tx)
	if err != nil {
		return err
	}
	_, err = putVersion(ctx, qs, v)
	return err
}

// putVersion writes the rows of a version and reports whether it wrote any: a row it found as it is stays untouched.
func putVersion(ctx context.Context, qs *q.Queries, v rows.Version) (bool, error) {
	if v.Kind == rows.KindProvider {
		return putProviderVersion(ctx, qs, v)
	}
	readme := v.Readme
	if readme.Text == "" || readme.File == "" {
		readme = rows.Readme{} // both or neither (R-TF-022)
	}
	iface, err := interfaceJSON(v.Interface)
	if err != nil {
		return false, err
	}
	n, err := qs.TerraformPutVersion(ctx, q.TerraformPutVersionParams{
		RepoID: v.RepoID, Name: v.Name, Version: v.Version, Kind: v.Kind, SortKey: v.SortKey, PublishedBy: v.PublishedBy, PublishedAt: v.PublishedAt,
		Readme: readme.Text, ReadmeFile: readme.File, Interface: iface,
	})
	if err != nil {
		return false, err
	}
	if err := putRuntimes(ctx, qs, v); err != nil {
		return false, err
	}
	m, err := putViews(ctx, qs, v)
	if err != nil {
		return false, err
	}
	n += m
	for _, f := range v.Files {
		m, err := qs.TerraformPutFile(ctx, q.TerraformPutFileParams{
			RepoID: v.RepoID, Name: v.Name, Version: v.Version, File: f.Name, ItemID: f.ItemID, Sha256: f.SHA256[:], Size: f.Size,
		})
		if err != nil {
			return false, err
		}
		n += m
	}
	return n > 0, nil
}

// putViews writes the views of a module version and deletes those its archive no longer documents (Q-TF-88); it counts the rows it wrote
// or deleted.
func putViews(ctx context.Context, qs *q.Queries, v rows.Version) (int64, error) {
	keep := make([]string, 0, len(v.Views))
	var n int64
	for _, mv := range v.Views {
		readme := mv.Readme
		if readme.Text == "" || readme.File == "" {
			readme = rows.Readme{}
		}
		iface, err := interfaceJSON(mv.Interface)
		if err != nil {
			return 0, err
		}
		m, err := qs.TerraformPutView(ctx, q.TerraformPutViewParams{
			RepoID: v.RepoID, Name: v.Name, Version: v.Version, Path: mv.Path, Readme: readme.Text, ReadmeFile: readme.File, Interface: iface,
		})
		if err != nil {
			return 0, err
		}
		n += m
		keep = append(keep, mv.Path)
	}
	m, err := qs.TerraformDeleteViewsBut(ctx, q.TerraformDeleteViewsButParams{RepoID: v.RepoID, Name: v.Name, Version: v.Version, Keep: keep})
	return n + m, err
}

// putProviderVersion writes the row of a provider version with its protocols and signing key, and the rows of the files it names: each
// file of a publish writes the version's row again with the same values and its own file (R-TF-006).
func putProviderVersion(ctx context.Context, qs *q.Queries, v rows.Version) (bool, error) {
	protocols := v.Protocols
	if protocols == nil {
		protocols = []string{}
	}
	n, err := qs.TerraformPutProviderVersion(ctx, q.TerraformPutProviderVersionParams{
		RepoID: v.RepoID, Name: v.Name, Version: v.Version, SortKey: v.SortKey, PublishedBy: v.PublishedBy, PublishedAt: v.PublishedAt,
		Protocols: protocols, SignedBy: v.SignedBy,
	})
	if err != nil {
		return false, err
	}
	for _, f := range v.Files {
		m, err := qs.TerraformPutProviderFile(ctx, q.TerraformPutProviderFileParams{
			RepoID: v.RepoID, Name: v.Name, Version: v.Version, File: f.Name, ItemID: f.ItemID, Sha256: f.SHA256[:], Size: f.Size, H1: f.H1,
		})
		if err != nil {
			return false, err
		}
		n += m
	}
	return n > 0, nil
}

// RemoveVersion implements the port: the tombstone of the number and, with purge, the deletion of the version's rows.
func (s *Store) RemoveVersion(ctx context.Context, tx meta.Tx, repoID int64, t rows.Tombstone, purge bool) error {
	qs, err := txQueries(tx)
	if err != nil {
		return err
	}
	if err := qs.TerraformTombstone(ctx, q.TerraformTombstoneParams{
		RepoID: repoID, Name: t.Name, Version: t.Version, Kind: t.Kind, Sha256: t.SHA256[:], DeletedBy: t.DeletedBy,
	}); err != nil {
		return err
	}
	if !purge {
		return nil
	}
	return qs.TerraformDeleteVersion(ctx, q.TerraformDeleteVersionParams{RepoID: repoID, Name: t.Name, Version: t.Version})
}

// Tombstoned implements the port.
func (s *Store) Tombstoned(ctx context.Context, tx meta.Tx, repoID int64, name, ver string) (dead bool, err error) {
	err = s.read(ctx, tx, func(qs *q.Queries) error {
		dead, err = qs.TerraformTombstoned(ctx, q.TerraformTombstonedParams{RepoID: repoID, Name: name, Version: ver})
		return err
	})
	return dead, err
}

// ClearTombstone implements the port.
func (s *Store) ClearTombstone(ctx context.Context, tx meta.Tx, repoID int64, name, ver string) error {
	qs, err := txQueries(tx)
	if err != nil {
		return err
	}
	return qs.TerraformClearTombstone(ctx, q.TerraformClearTombstoneParams{RepoID: repoID, Name: name, Version: ver})
}

// ViewRows implements the port: the rows of the generic versions the keys name, one value per version with its files, with want.Readme
// the text of a module's README, and with want.Views a module's views without their text.
func (s *Store) ViewRows(ctx context.Context, keys []rows.VersionKey, want rows.ViewWant) ([]rows.ViewRow, error) {
	ids := make([]int64, 0, len(keys))
	for _, k := range keys {
		ids = append(ids, k.VersionID)
	}
	var list []q.TerraformViewRowsRow
	if err := s.read(ctx, nil, func(qs *q.Queries) (err error) {
		list, err = qs.TerraformViewRows(ctx, q.TerraformViewRowsParams{
			Ids: ids, Readme: want.Readme, Views: want.Views, UnencryptedKey: rows.PropertyUnencryptedSource,
		})
		return err
	}); err != nil {
		return nil, err
	}
	var out []rows.ViewRow
	for _, r := range list {
		if n := len(out); n == 0 || out[n-1].VersionID != r.VersionID {
			out = append(out, rows.ViewRow{VersionID: r.VersionID, HasReadme: r.HasReadme, Version: rows.Version{
				RepoID: r.RepoID, Name: r.Name, Version: r.Version, Kind: r.Kind, SortKey: r.SortKey, PublishedBy: r.PublishedBy, PublishedAt: r.PublishedAt,
				Protocols: providerProtocols(r.Kind, r.Protocols), SignedBy: r.SignedBy, Readme: rows.Readme{File: r.ReadmeFile, Text: r.Readme},
			}})
			if r.DocsSource != "" {
				out[len(out)-1].Docs = &rows.DocHead{Source: r.DocsSource, Pages: int(r.DocsPages), Listed: int(r.DocsListed)}
			}
			out[len(out)-1].Interface, out[len(out)-1].SubmoduleProvisioners = interfaceOf(r.Interface), r.SubmoduleProvisioners
			for i, path := range r.ViewPaths {
				mv := rows.ModuleView{Path: path}
				if i < len(r.ViewReadmeFiles) {
					mv.Readme.File = r.ViewReadmeFiles[i]
				}
				out[len(out)-1].Views = append(out[len(out)-1].Views, mv)
			}
		}
		f := rows.File{Name: r.File, ItemID: r.ItemID, Size: r.Size, H1: r.H1, Unencrypted: r.UnencryptedSource}
		copy(f.SHA256[:], r.Sha256)
		last := &out[len(out)-1]
		last.Files = append(last.Files, f)
	}
	return out, nil
}

// ModuleView implements the port: one view of a module version with its README's text and its interface (Q-TF-88, Q-TF-90).
func (s *Store) ModuleView(ctx context.Context, repoID int64, name, ver, path string) (rows.ModuleView, bool, error) {
	var list []q.TerraformModuleViewRow
	if err := s.read(ctx, nil, func(qs *q.Queries) (err error) {
		list, err = qs.TerraformModuleView(ctx, q.TerraformModuleViewParams{RepoID: repoID, Name: name, Version: ver, Path: path})
		return err
	}); err != nil || len(list) == 0 {
		return rows.ModuleView{}, false, err
	}
	r := list[0]
	return rows.ModuleView{Path: r.Path, Readme: rows.Readme{File: r.ReadmeFile, Text: r.Readme}, Interface: interfaceOf(r.Interface)}, true, nil
}

// providerProtocols are a provider version's protocols as its row carries them, none for a module, whose column holds the empty default.
func providerProtocols(kind string, protocols []string) []string {
	if kind != rows.KindProvider {
		return nil
	}
	if protocols == nil {
		return []string{}
	}
	return protocols
}

// Stored implements the port.
func (s *Store) Stored(ctx context.Context, repoID int64, name string, limit int) (vs []string, err error) {
	err = s.read(ctx, nil, func(qs *q.Queries) error {
		vs, err = qs.TerraformStored(ctx, q.TerraformStoredParams{RepoID: repoID, Name: name, RowLimit: int32(min(limit, 1<<20))}) //nolint:gosec // bounded
		return err
	})
	return slices.Clip(vs), err
}
