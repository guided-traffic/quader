// Package ollama is the data port of the ollama format (Q-ARCH-193, formats/ollama.md R-OLL-005, R-OLL-009, R-OLL-011, R-OLL-020): the
// statements on ollama_manifests, ollama_references and ollama_tombstones (internal/meta/postgres/queries/ollama.sql) and on the remotes'
// own keys (ollama_remote.sql, migration 00242, remote.go) behind the Store interface that internal/formats/ollama declares, the events
// package.published of a push and ollama.manifest.deleted of a removal, the journal replay that withholds a deleted manifest after a
// restore and the reinstate that puts it back. The format runs no SQL; this package holds it, and the
// composition root binds one value per replica. The values that cross it are those of internal/formats/ollama/rows, a leaf.
package ollama

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/backup/tables"
	"github.com/guided-traffic/quader/internal/cache"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/ollama/rows"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/secrets"
)

// The tables are data (R-BAK-004): a restore brings back the rows of the stored manifests with their items, so that a removal after it
// knows what each manifest names, a remote's own key, which an upstream may hold as a user's key, and the marks of the manifests a replay
// withheld before the backup (R-OLL-020), and the tags the last lookup read of a model's page, from which a run plans (Q-OLL-76).
func init() {
	for _, t := range []string{"ollama_manifests", "ollama_references", "ollama_remote_keys", "ollama_tombstones", "ollama_listed_tags"} {
		tables.Register(t, tables.Data, tables.Options{})
	}
}

// Options configure [New].
type Options struct {
	// DB reads outside a transaction.
	DB meta.Runner
	// Recorder records package.published in the transaction of a push, ollama.manifest.deleted in that of a removal and ollama.reinstate
	// in that of the command; nil records none.
	Recorder audit.Recorder
	// Source describes the request of an event; Actor its principal.
	Source func(ctx context.Context) audit.Source
	Actor  func(ctx context.Context) audit.Actor
	// Ring seals and opens the remotes' own keys (R-OLL-011); nil: a remote's key can be neither made nor used.
	Ring *secrets.KeyRing
	// Caches is the replica's registry, which holds the set of names with a withheld mark (withheld.go); nil keeps none, and every read
	// of a local repository's manifest, tag or blob then asks the rows.
	Caches *cache.Registry
	// Notifier records the change area ollama_tombstones in the transaction of a reinstate; nil records none.
	Notifier Notifier
	// Log receives what the read of the set in the background logs; nil discards it.
	Log *slog.Logger
	// Blobs reads the stored content the package view shows of a model (R-OLL-018); nil: the view reads none.
	Blobs BlobReader
}

// BlobReader opens a stored blob, verified as it is read whole.
type BlobReader interface {
	Open(ctx context.Context, sha256 [32]byte, size int64) (io.ReadCloser, error)
}

// Store implements the data port of the format.
type Store struct {
	o        Options
	withheld *withheldNames
}

// New creates the store.
func New(o Options) (*Store, error) {
	if o.DB == nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "ollama: the data port needs a database")
	}
	return &Store{o: o, withheld: newWithheldNames(o.Caches)}, nil
}

var errForeignTx = errors.New("ollama: the transaction is not one of internal/meta/postgres")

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

// ExistingItems implements the port: in a transaction the rows are held FOR SHARE until it ends.
func (s *Store) ExistingItems(ctx context.Context, tx meta.Tx, repoID int64, paths []string) (map[string]int64, error) {
	out := map[string]int64{}
	if len(paths) == 0 {
		return out, nil
	}
	err := s.read(ctx, tx, func(qs *q.Queries) error {
		if tx != nil {
			rs, err := qs.OllamaLockExistingItems(ctx, q.OllamaLockExistingItemsParams{RepoID: repoID, Paths: paths})
			for _, r := range rs {
				out[r.Path] = r.Size.Int64
			}
			return err
		}
		rs, err := qs.OllamaExistingItems(ctx, q.OllamaExistingItemsParams{RepoID: repoID, Paths: paths})
		for _, r := range rs {
			out[r.Path] = r.Size.Int64
		}
		return err
	})
	return out, err
}

// reference is one element of the JSON array OllamaPutReferences reads.
type reference struct {
	Target string `json:"target"`
	Kind   string `json:"kind"`
	Runner string `json:"runner,omitempty"`
	Format string `json:"format,omitempty"`
}

// PutManifest implements the port: the manifest's row and its references; a row that exists stays as it is.
func (s *Store) PutManifest(ctx context.Context, tx meta.Tx, in rows.ManifestInput) error {
	qs, err := txQueries(tx)
	if err != nil {
		return err
	}
	if err := qs.OllamaPutManifest(ctx, q.OllamaPutManifestParams{
		RepoID: in.RepoID, Name: in.Name, Digest: in.Digest[:], MediaType: in.MediaType, Size: in.Size, ContentSize: in.ContentSize,
	}); err != nil {
		return err
	}
	if len(in.References) == 0 {
		return nil
	}
	refs := make([]reference, len(in.References))
	for i, r := range in.References {
		refs[i] = reference{Target: hex.EncodeToString(r.Target[:]), Kind: r.Kind, Runner: r.Runner, Format: r.Format}
	}
	raw, err := json.Marshal(refs)
	if err != nil {
		return err
	}
	return qs.OllamaPutReferences(ctx, q.OllamaPutReferencesParams{RepoID: in.RepoID, Name: in.Name, Manifest: in.Digest[:], Refs: raw})
}

// HasManifest implements the port.
func (s *Store) HasManifest(ctx context.Context, tx meta.Tx, repoID int64, name string, digest [32]byte) (found bool, err error) {
	err = s.read(ctx, tx, func(qs *q.Queries) error {
		found, err = qs.OllamaHasManifest(ctx, q.OllamaHasManifestParams{RepoID: repoID, Name: name, Digest: digest[:]})
		return err
	})
	return found, err
}

// References implements the port.
func (s *Store) References(ctx context.Context, tx meta.Tx, repoID int64, name string, manifest [32]byte) ([]rows.Reference, error) {
	var out []rows.Reference
	err := s.read(ctx, tx, func(qs *q.Queries) error {
		rs, err := qs.OllamaReferences(ctx, q.OllamaReferencesParams{RepoID: repoID, Name: name, Manifest: manifest[:]})
		for _, r := range rs {
			ref := rows.Reference{Kind: r.Kind, Runner: r.Runner, Format: r.Format}
			copy(ref.Target[:], r.Target)
			out = append(out, ref)
		}
		return err
	})
	return out, err
}

// ReferencedByAny implements the port.
func (s *Store) ReferencedByAny(ctx context.Context, tx meta.Tx, repoID int64, name string, targets [][32]byte) (map[[32]byte][][32]byte, error) {
	out := map[[32]byte][][32]byte{}
	if len(targets) == 0 {
		return out, nil
	}
	err := s.read(ctx, tx, func(qs *q.Queries) error {
		rs, err := qs.OllamaReferencedByAny(ctx, q.OllamaReferencedByAnyParams{RepoID: repoID, Name: name, Targets: digestBytes(targets)})
		clear(out)
		for _, r := range rs {
			var target, manifest [32]byte
			copy(target[:], r.Target)
			copy(manifest[:], r.Manifest)
			out[target] = append(out[target], manifest)
		}
		return err
	})
	return out, err
}

// ManifestsAmong implements the port.
func (s *Store) ManifestsAmong(ctx context.Context, tx meta.Tx, repoID int64, name string, ds [][32]byte) ([][32]byte, error) {
	if len(ds) == 0 {
		return nil, nil
	}
	var out [][32]byte
	err := s.read(ctx, tx, func(qs *q.Queries) error {
		rs, err := qs.OllamaManifestsAmong(ctx, q.OllamaManifestsAmongParams{RepoID: repoID, Name: name, Digests: digestBytes(ds)})
		out = digests(rs)
		return err
	})
	return out, err
}

// TagsPointingAt implements the port: the tags of the name whose item holds the manifest.
func (s *Store) TagsPointingAt(ctx context.Context, tx meta.Tx, repoID int64, name string, digest [32]byte) ([]string, error) {
	parent := name + "/_tags"
	var out []string
	err := s.read(ctx, tx, func(qs *q.Queries) error {
		paths, err := qs.OllamaTagsPointingAt(ctx, q.OllamaTagsPointingAtParams{RepoID: repoID, Parent: parent, Digest: digest[:]})
		for _, p := range paths {
			if len(p) > len(parent)+1 {
				out = append(out, p[len(parent)+1:])
			}
		}
		return err
	})
	return out, err
}

// RemoveManifest implements the port: the row and, by the foreign key, its references.
func (s *Store) RemoveManifest(ctx context.Context, tx meta.Tx, repoID int64, name string, digest [32]byte) error {
	qs, err := txQueries(tx)
	if err != nil {
		return err
	}
	return qs.OllamaRemoveManifest(ctx, q.OllamaRemoveManifestParams{RepoID: repoID, Name: name, Digest: digest[:]})
}

// StoredTags implements the port.
func (s *Store) StoredTags(ctx context.Context, repoID int64, name string, limit int) ([]string, error) {
	var out []string
	err := s.read(ctx, nil, func(qs *q.Queries) (err error) {
		out, err = qs.OllamaStoredTags(ctx, q.OllamaStoredTagsParams{RepoID: repoID, Name: name, MaxRows: int32(min(limit, 1<<20))}) //nolint:gosec // bounded by the min
		return err
	})
	return out, err
}

// VersionSizes implements the port.
func (s *Store) VersionSizes(ctx context.Context, versionIDs []int64) (map[int64]int64, error) {
	out := make(map[int64]int64, len(versionIDs))
	err := s.read(ctx, nil, func(qs *q.Queries) error {
		got, err := qs.OllamaVersionSizes(ctx, versionIDs)
		for _, r := range got {
			out[r.VersionID] = r.Bytes
		}
		return err
	})
	return out, err
}

// StoredFile implements the port: at most max bytes of the live file at path in the repository of the version, and its whole size; found
// is false where the repository holds none, or no blob reader is bound.
func (s *Store) StoredFile(ctx context.Context, versionID int64, path string, max int64) (body []byte, size int64, found bool, err error) {
	if s.o.Blobs == nil {
		return nil, 0, false, nil
	}
	var got []q.OllamaStoredFileRow
	err = s.read(ctx, nil, func(qs *q.Queries) (err error) {
		got, err = qs.OllamaStoredFile(ctx, q.OllamaStoredFileParams{VersionID: versionID, Path: path})
		return err
	})
	if err != nil || len(got) == 0 || len(got[0].BlobSha256) != 32 {
		return nil, 0, false, err
	}
	rc, err := s.o.Blobs.Open(ctx, [32]byte(got[0].BlobSha256), got[0].Size)
	if err != nil {
		return nil, 0, false, fmt.Errorf("ollama: open the stored file %s: %w", path, err)
	}
	defer func() { _ = rc.Close() }()
	body, err = io.ReadAll(io.LimitReader(rc, min(max, got[0].Size)))
	if err != nil {
		return nil, 0, false, fmt.Errorf("ollama: read the stored file %s: %w", path, err)
	}
	return body, got[0].Size, true, nil
}

// RecordPublished writes package.published of a tag a name was given, with the guards of a first version (audit.PublishGuards: the auto
// claim's outcome, an undetermined shadowing check), and repository.remote_package_shadowed when the version shadows a remote member's
// name on the strength of manage (R-REPO-048), in the transaction of the push.
func (s *Store) RecordPublished(ctx context.Context, tx meta.Tx, in rows.Published) error {
	if s.o.Recorder == nil {
		return nil
	}
	details := audit.Published{
		Package: in.Name, Version: in.Version, Files: []audit.PublishedFile{audit.File(in.Path, in.SHA256, in.Size)},
		// The model is the unit its files' events name, so that the audit log shows the push as one row (R-OPS-056).
		Format: "ollama", Unit: in.Name, CopiedFrom: in.CopiedFrom,
	}
	details.Guards(in.Claim, in.ShadowUndetermined)
	raw, err := details.Data()
	if err != nil {
		return err
	}
	if err := s.o.Recorder.RecordTx(ctx, tx, s.event(ctx, audit.EventPackagePublished, in.RepoKey, in.Name, in.Actor, raw)); err != nil {
		return err
	}
	if len(in.Shadowed) == 0 {
		return nil
	}
	exposure := make([]map[string]string, len(in.Shadowed))
	for i, p := range in.Shadowed {
		exposure[i] = map[string]string{"virtual": p.Virtual, "remote": p.Remote}
	}
	raw, err = json.Marshal(map[string]any{"package": in.Name, "exposure": exposure})
	if err != nil {
		return err
	}
	return s.o.Recorder.RecordTx(ctx, tx, s.event(ctx, audit.EventRepositoryRemotePackageShadowed, in.RepoKey, in.Name, in.Actor, raw))
}

func (s *Store) event(ctx context.Context, typ, repoKey, name, actorID string, details []byte) audit.Event {
	ev := audit.Event{
		Type: typ, Outcome: audit.Success,
		Subject:    audit.Subject{Kind: "package", Name: repoKey + "/" + name},
		Repository: repoKey, Path: name, Details: details,
	}
	if s.o.Source != nil {
		ev.Source = s.o.Source(ctx)
	}
	ev.Actor = s.actorOf(ctx, actorID)
	return ev
}

// actorOf describes the actor of an event by the principal's id: the actor of the request when it is that principal, else a user with
// that id.
func (s *Store) actorOf(ctx context.Context, id string) audit.Actor {
	if s.o.Actor != nil {
		if a := s.o.Actor(ctx); a.Kind != "" && a.ID == id {
			return a
		}
	}
	if id == "" {
		return audit.Actor{Kind: "system", Name: "ollama"}
	}
	return audit.Actor{Kind: "user", ID: id}
}

func digestBytes(ds [][32]byte) [][]byte {
	out := make([][]byte, len(ds))
	for i := range ds {
		out[i] = ds[i][:]
	}
	return out
}

func digests(rs [][]byte) [][32]byte {
	out := make([][32]byte, 0, len(rs))
	for _, r := range rs {
		var d [32]byte
		copy(d[:], r)
		out = append(out, d)
	}
	return out
}
