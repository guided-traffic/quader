// Package huggingface is the data port of the huggingface format (Q-ARCH-193, formats/huggingface.md R-HF-002): the format has no side
// tables, and the port reads the generic package rows a remote's fill wrote, behind the Store interface that internal/formats/huggingface
// declares, and holds the replica's cache of commit listings (Q-HF-18). The composition root binds one value per replica.
package huggingface

import (
	"cmp"
	"context"
	"fmt"
	"io"
	"slices"
	"time"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/cache"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/huggingface/rows"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/packages"
)

// CacheListings is the registered name of the replica's cache of commit listings.
const CacheListings = "huggingface_listings"

// The bounds of the cache: what the listings' pages held in sum, and the safety period (R-ARCH-018). A commit's listing never changes,
// so the period only bounds how long a listing nobody reads stays in memory.
const (
	listingsBytes = 128 << 20
	listingsTTL   = time.Hour
)

// listing is a cached listing: the format's value and its weight.
type listing struct {
	v     any
	bytes int64
}

// BlobReader opens a stored blob whole, verified as it is read: the content of a stored document the screens read (R-HF-014).
type BlobReader interface {
	Open(ctx context.Context, sha256 [32]byte, size int64) (io.ReadCloser, error)
}

// Store implements the data port of the format.
type Store struct {
	db       meta.Runner
	pkgs     *packages.Store
	blobs    BlobReader
	listings *cache.Cache[string, listing]
}

// New creates the store over the database. caches is the replica's registry, which holds the cache of listings; nil keeps none (an
// administrator's command, a restore). blobs reads the stored documents the screens show (R-HF-014); nil reads none.
func New(db meta.Runner, caches *cache.Registry, blobs BlobReader) (*Store, error) {
	if db == nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "huggingface: the data port needs a database")
	}
	pkgs, err := packages.NewStore(db)
	if err != nil {
		return nil, err
	}
	s := &Store{db: db, pkgs: pkgs, blobs: blobs}
	if caches != nil {
		s.listings = cache.Register(caches, CacheListings, cache.Options[string, listing]{
			MaxBytes: listingsBytes, SafetyTTL: listingsTTL,
			Weigh: func(k string, l listing) int64 { return int64(len(k)) + l.bytes },
		})
	}
	return s, nil
}

// Stored implements the port: the live versions of the model, newest first by the time each was stored, the later row first among
// two of one time.
func (s *Store) Stored(ctx context.Context, repoID int64, name string, limit int) ([]string, error) {
	vs, _, err := s.pkgs.Versions(ctx, repoID, name)
	if err != nil || limit <= 0 {
		return nil, err
	}
	slices.SortFunc(vs, func(a, b packages.Version) int {
		if c := b.CreatedAt.Compare(a.CreatedAt); c != 0 {
			return c
		}
		return cmp.Compare(b.ID, a.ID)
	})
	out := make([]string, 0, min(len(vs), limit))
	for _, v := range vs[:min(len(vs), limit)] {
		out = append(out, v.Version)
	}
	return out, nil
}

// CachedListing implements the port: the listing kept under key.
func (s *Store) CachedListing(key string) (any, bool) {
	if s.listings == nil {
		return nil, false
	}
	l, ok := s.listings.Get(key)
	return l.v, ok
}

// CacheListing implements the port: keeps v under key, weighed at bytes.
func (s *Store) CacheListing(key string, v any, bytes int64) {
	if s.listings != nil {
		s.listings.Set(key, listing{v: v, bytes: bytes})
	}
}

// Documents implements the port: the stored metadata documents of the repository that holds the version whose path starts with prefix
// and that want keeps, read from the remote's cache entries and the blob store; a document whose blob cannot be read fails the call.
func (s *Store) Documents(ctx context.Context, versionID int64, prefix string, want func(path, variant string) bool) ([]rows.Document, error) {
	if s.blobs == nil {
		return nil, nil
	}
	var found []q.HuggingFaceStoredDocumentsRow
	err := s.db.InTx(ctx, func(tx meta.Tx) error {
		qs, err := txQueries(tx)
		if err != nil {
			return err
		}
		found, err = qs.HuggingFaceStoredDocuments(ctx, q.HuggingFaceStoredDocumentsParams{
			VersionID: versionID, Lower: prefix, Upper: prefix + string(utf8.MaxRune), MaxRows: rows.MaxDocuments + 1,
		})
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("huggingface: stored documents of %q: %w", prefix, err)
	}
	return s.documents(ctx, prefix, found, want)
}

// RepoDocuments implements the port: the stored metadata documents of the repository repoID, read through tx, as Documents reads them.
func (s *Store) RepoDocuments(ctx context.Context, tx meta.Tx, repoID int64, prefix string, want func(path, variant string) bool) ([]rows.Document, error) {
	if s.blobs == nil {
		return nil, nil
	}
	qs, err := txQueries(tx)
	if err != nil {
		return nil, err
	}
	got, err := qs.HuggingFaceRepoDocuments(ctx, q.HuggingFaceRepoDocumentsParams{
		RepoID: repoID, Lower: prefix, Upper: prefix + string(utf8.MaxRune), MaxRows: rows.MaxDocuments + 1,
	})
	if err != nil {
		return nil, fmt.Errorf("huggingface: stored documents of %q: %w", prefix, err)
	}
	found := make([]q.HuggingFaceStoredDocumentsRow, 0, len(got))
	for _, r := range got {
		found = append(found, q.HuggingFaceStoredDocumentsRow(r))
	}
	return s.documents(ctx, prefix, found, want)
}

// VersionAttributes implements the port: the attributes of the given versions by their row id.
func (s *Store) VersionAttributes(ctx context.Context, versionIDs []int64) (map[int64][]byte, error) {
	out := make(map[int64][]byte, len(versionIDs))
	err := s.db.InTx(ctx, func(tx meta.Tx) error {
		qs, err := txQueries(tx)
		if err != nil {
			return err
		}
		got, err := qs.HuggingFaceVersionAttributes(ctx, versionIDs)
		for _, r := range got {
			out[r.ID] = []byte(r.Attributes)
		}
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("huggingface: the attributes of %d versions: %w", len(versionIDs), err)
	}
	return out, nil
}

// documents reads the content of the listed documents that want keeps, within the bounds of the screens' read.
func (s *Store) documents(ctx context.Context, prefix string, found []q.HuggingFaceStoredDocumentsRow, want func(path, variant string) bool) ([]rows.Document, error) {
	if len(found) > rows.MaxDocuments {
		return nil, tooLarge(prefix)
	}
	var (
		out  []rows.Document
		read int64
	)
	for _, r := range found {
		if !want(r.Path, r.Variant) {
			continue
		}
		if read += r.Size; read > rows.MaxDocumentBytes || len(r.BlobSha256) != 32 {
			return nil, tooLarge(prefix)
		}
		body, err := s.read(ctx, [32]byte(r.BlobSha256), r.Size)
		if err != nil {
			return nil, fmt.Errorf("huggingface: read the stored document %s: %w", r.Path, err)
		}
		out = append(out, rows.Document{Path: r.Path, Variant: r.Variant, ValidatedAt: r.ValidatedAt.Time, Body: body})
	}
	return out, nil
}

// File implements the port: the content of the version's live file at path when it is at most max bytes, found true with a nil body
// when it is larger, found false when the version holds no such file.
func (s *Store) File(ctx context.Context, versionID int64, path string, max int64) ([]byte, bool, error) {
	if s.blobs == nil {
		return nil, false, nil
	}
	var found []q.HuggingFaceVersionFileRow
	err := s.db.InTx(ctx, func(tx meta.Tx) error {
		qs, err := txQueries(tx)
		if err != nil {
			return err
		}
		found, err = qs.HuggingFaceVersionFile(ctx, q.HuggingFaceVersionFileParams{VersionID: versionID, Path: path})
		return err
	})
	switch {
	case err != nil:
		return nil, false, fmt.Errorf("huggingface: the stored file %s: %w", path, err)
	case len(found) == 0 || len(found[0].BlobSha256) != 32:
		return nil, false, nil
	case found[0].Size > max:
		return nil, true, nil
	}
	body, err := s.read(ctx, [32]byte(found[0].BlobSha256), found[0].Size)
	if err != nil {
		return nil, false, fmt.Errorf("huggingface: read the stored file %s: %w", path, err)
	}
	return body, true, nil
}

// read reads a stored blob whole.
func (s *Store) read(ctx context.Context, sum [32]byte, size int64) ([]byte, error) {
	rc, err := s.blobs.Open(ctx, sum, size)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rc.Close() }()
	return io.ReadAll(io.LimitReader(rc, size))
}

// tooLarge refuses a read of more documents than the screens look at.
func tooLarge(prefix string) error {
	return errs.E(errs.TooLarge, errs.CodeTooLarge, "huggingface: the stored documents under "+prefix+" exceed what the screens read")
}
