// Package huggingface is the data port of the huggingface format (Q-ARCH-193, formats/huggingface.md R-HF-002): the format has no side
// tables, and the port reads the generic package rows a remote's fill wrote, behind the Store interface that internal/formats/huggingface
// declares, and holds the replica's cache of commit listings (Q-HF-18). The composition root binds one value per replica.
package huggingface

import (
	"cmp"
	"context"
	"crypto/sha256"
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

// CacheDocuments is the registered name of the replica's cache of stored documents' content by their blob (Q-HF-54).
const CacheDocuments = "huggingface_documents"

// The bounds of the caches: what the listings' pages held in sum, what the documents held, the largest document kept, and the safety
// period (R-ARCH-018). A commit's listing never changes and a blob's content is its digest's, so the period only bounds how long a value
// nobody reads stays in memory.
const (
	listingsBytes     = 128 << 20
	listingsTTL       = time.Hour
	documentsBytes    = 32 << 20
	maxCachedDocument = rows.MaxNameDocument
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
	// docCache is the content of stored documents by their blob's digest: the summary of a page of models and the question of their
	// latest commits read the same model infos and refs (Q-HF-54).
	docCache *cache.Cache[[32]byte, []byte]
	// audit records the port's security events (audit.go).
	audit Audit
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
		s.docCache = cache.Register(caches, CacheDocuments, cache.Options[[32]byte, []byte]{
			MaxBytes: documentsBytes, SafetyTTL: listingsTTL,
			Weigh: func(_ [32]byte, b []byte) int64 { return 32 + int64(len(b)) },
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

// RepoDocuments implements the port: the stored metadata documents of the repository repoID, listed in a transaction of its own and read
// after it as Documents reads them.
func (s *Store) RepoDocuments(ctx context.Context, repoID int64, prefix string, want func(path, variant string) bool) ([]rows.Document, [32]byte, error) {
	var found []q.HuggingFaceStoredDocumentsRow
	err := s.db.InTx(ctx, func(tx meta.Tx) (err error) {
		found, err = repoDocuments(ctx, tx, repoID, prefix)
		return err
	})
	if err != nil {
		return nil, [32]byte{}, err
	}
	sum := digestOf(found, want)
	if s.blobs == nil {
		return nil, sum, nil
	}
	docs, err := s.documents(ctx, prefix, found, want)
	return docs, sum, err
}

// RepoDocumentsDigest implements the port.
func (*Store) RepoDocumentsDigest(ctx context.Context, tx meta.Tx, repoID int64, prefix string, want func(path, variant string) bool) ([32]byte, error) {
	found, err := repoDocuments(ctx, tx, repoID, prefix)
	if err != nil {
		return [32]byte{}, err
	}
	return digestOf(found, want), nil
}

func repoDocuments(ctx context.Context, tx meta.Tx, repoID int64, prefix string) ([]q.HuggingFaceStoredDocumentsRow, error) {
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
	found := make([]q.HuggingFaceStoredDocumentsRow, len(got))
	for i, r := range got {
		found[i] = q.HuggingFaceStoredDocumentsRow(r)
	}
	return found, nil
}

// digestOf is one digest over the documents that want keeps, by path, variant and content; zero for none.
func digestOf(found []q.HuggingFaceStoredDocumentsRow, want func(path, variant string) bool) (sum [32]byte) {
	h := sha256.New()
	kept := false
	for _, r := range found {
		if want(r.Path, r.Variant) {
			kept = true
			fmt.Fprintf(h, "%q %q %x\n", r.Path, r.Variant, r.BlobSha256)
		}
	}
	if kept {
		h.Sum(sum[:0])
	}
	return sum
}

// RefDocuments implements the port: the documents of the models of rqs in the repository repoID that name their commits and that want
// keeps, by model, in one statement in a transaction of its own (a cleanup run's protections, R-HF-004, Q-STOR-829), each model within
// the bounds of Documents.
func (s *Store) RefDocuments(ctx context.Context, repoID int64, rqs []rows.RefsQuery, want func(model, path, variant string) bool) (map[string][]rows.Document, error) {
	if s.blobs == nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "huggingface: the data port reads no stored document")
	}
	if len(rqs) == 0 {
		return nil, nil
	}
	found, gone, err := s.refDocuments(ctx, repoID, rqs, rows.MaxDocuments+1)
	if err != nil {
		return nil, err
	}
	out := make(map[string][]rows.Document, len(found))
	for _, rq := range rqs {
		if len(found[rq.Model]) == 0 {
			continue
		}
		docs, err := s.documents(ctx, rq.Info, found[rq.Model], func(path, variant string) bool { return want(rq.Model, path, variant) })
		if err != nil {
			return nil, err
		}
		for i := range docs {
			docs[i].GoneAt = gone[docs[i].Path]
		}
		out[rq.Model] = docs
	}
	return out, nil
}

// NameDocuments implements the port: the statement of RefDocuments, the content read through the replica's cache of documents within a
// rows.NameBudget over the call. A model past it, or with a document whose blob cannot be read, is left out.
func (s *Store) NameDocuments(ctx context.Context, repoID int64, rqs []rows.RefsQuery, want func(model, path, variant string) bool) (map[string][]rows.Document, error) {
	if s.blobs == nil || len(rqs) == 0 {
		return nil, nil
	}
	found, _, err := s.refDocuments(ctx, repoID, rqs, rows.MaxNameDocuments+1)
	if err != nil {
		return nil, err
	}
	out := make(map[string][]rows.Document, len(found))
	var budget rows.NameBudget
	for _, rq := range rqs {
		var kept []q.HuggingFaceStoredDocumentsRow
		var sizes []int64
		for _, r := range found[rq.Model] {
			if want(rq.Model, r.Path, r.Variant) {
				kept, sizes = append(kept, r), append(sizes, r.Size)
			}
		}
		if len(kept) == 0 || !budget.Admit(len(found[rq.Model]), sizes) {
			continue
		}
		docs, err := s.documents(ctx, rq.Info, kept, func(string, string) bool { return true })
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if err == nil {
			out[rq.Model] = docs
		}
	}
	return out, nil
}

// refDocuments lists the documents at the paths of rqs in the repository repoID, by model, at most maxRows for each, and when the upstream
// answered that a path exists no longer, by path; one statement in a transaction of its own.
func (s *Store) refDocuments(ctx context.Context, repoID int64, rqs []rows.RefsQuery, maxRows int32) (
	found map[string][]q.HuggingFaceStoredDocumentsRow, gone map[string]time.Time, err error,
) {
	p := q.HuggingFaceRefDocumentsParams{RepoID: repoID, MaxRows: maxRows}
	for _, rq := range rqs {
		p.Models, p.Infos, p.Refs = append(p.Models, rq.Model), append(p.Infos, rq.Info), append(p.Refs, rq.Refs)
		p.Lowers, p.Uppers = append(p.Lowers, rq.Revisions), append(p.Uppers, rq.Revisions+string(utf8.MaxRune))
	}
	found, gone = map[string][]q.HuggingFaceStoredDocumentsRow{}, map[string]time.Time{}
	err = s.db.InTx(ctx, func(tx meta.Tx) error {
		clear(found)
		clear(gone)
		qs, err := txQueries(tx)
		if err != nil {
			return err
		}
		got, err := qs.HuggingFaceRefDocuments(ctx, p)
		for _, r := range got {
			found[r.Model] = append(found[r.Model], q.HuggingFaceStoredDocumentsRow{
				Path: r.Path, Variant: r.Variant, ValidatedAt: r.ValidatedAt, BlobSha256: r.BlobSha256, Size: r.Size,
			})
			if r.GoneAt.Valid {
				gone[r.Path] = r.GoneAt.Time
			}
		}
		return err
	})
	if err != nil {
		return nil, nil, fmt.Errorf("huggingface: the stored refs of %d models: %w", len(rqs), err)
	}
	return found, gone, nil
}

// CommitAttributes implements the port: the attributes of the given commits that the repository stores.
func (s *Store) CommitAttributes(ctx context.Context, repoID int64, of []rows.Commit) (map[rows.Commit][]byte, error) {
	if len(of) == 0 {
		return nil, nil
	}
	p := q.HuggingFaceCommitAttributesParams{RepoID: repoID}
	for _, c := range of {
		p.Packages, p.Commits = append(p.Packages, c.Package), append(p.Commits, c.ID)
	}
	out := make(map[rows.Commit][]byte, len(of))
	err := s.db.InTx(ctx, func(tx meta.Tx) error {
		clear(out)
		qs, err := txQueries(tx)
		if err != nil {
			return err
		}
		got, err := qs.HuggingFaceCommitAttributes(ctx, p)
		for _, r := range got {
			out[rows.Commit{Package: r.Package, ID: r.CommitID}] = []byte(r.Attributes)
		}
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("huggingface: the attributes of %d commits: %w", len(of), err)
	}
	return out, nil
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

// LatestFacts implements the port: one statement reads the queried documents each version's repository stores and its model's commit
// with the newest recorded date (HuggingFaceLatestFacts); the documents' content is read as Documents reads it. A model whose documents
// exceed the bounds of the screens' read keeps its newest commit and names no document.
func (s *Store) LatestFacts(ctx context.Context, lq []rows.LatestQuery) (map[int64]rows.LatestFacts, error) {
	if len(lq) == 0 {
		return nil, nil
	}
	p := q.HuggingFaceLatestFactsParams{
		VersionIds: make([]int64, len(lq)), InfoPaths: make([]string, len(lq)), RefsPaths: make([]string, len(lq)), MainPaths: make([]string, len(lq)),
	}
	for i, x := range lq {
		p.VersionIds[i], p.InfoPaths[i], p.RefsPaths[i], p.MainPaths[i] = x.VersionID, x.Info, x.Refs, x.Main
	}
	var found []q.HuggingFaceLatestFactsRow
	err := s.db.InTx(ctx, func(tx meta.Tx) error {
		qs, err := txQueries(tx)
		if err != nil {
			return err
		}
		found, err = qs.HuggingFaceLatestFacts(ctx, p)
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("huggingface: what names the latest commit of %d models: %w", len(lq), err)
	}
	out := make(map[int64]rows.LatestFacts, len(lq))
	docs := map[int64][]q.HuggingFaceStoredDocumentsRow{}
	for _, r := range found {
		f := out[r.VersionID]
		if r.Path == "" {
			f.Newest = r.Newest
		} else {
			docs[r.VersionID] = append(docs[r.VersionID], q.HuggingFaceStoredDocumentsRow{
				Path: r.Path, ValidatedAt: r.ValidatedAt, BlobSha256: r.BlobSha256, Size: r.Size,
			})
		}
		out[r.VersionID] = f
	}
	if s.blobs == nil {
		return out, nil
	}
	for id, rs := range docs {
		got, err := s.documents(ctx, rs[0].Path, rs, func(string, string) bool { return true })
		switch {
		case errs.KindOf(err) == errs.TooLarge:
			continue
		case err != nil:
			return nil, err
		}
		f := out[id]
		f.Documents = got
		out[id] = f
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
		body, err := s.document(ctx, [32]byte(r.BlobSha256), r.Size)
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

// document reads a stored document's content through the replica's cache of documents (Q-HF-54): a blob's content is fixed by its
// digest, so a kept copy is the blob's and no change invalidates it. A document over maxCachedDocument is read each time.
func (s *Store) document(ctx context.Context, sum [32]byte, size int64) ([]byte, error) {
	if s.docCache != nil {
		if b, ok := s.docCache.Get(sum); ok {
			return b, nil
		}
	}
	b, err := s.read(ctx, sum, size)
	if err == nil && s.docCache != nil && size <= maxCachedDocument {
		s.docCache.Set(sum, b)
	}
	return b, err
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
