package huggingface

import (
	"context"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/huggingface/rows"
)

// Store is the data port of the format (Q-ARCH-193): the format has no side tables, and the port reads the generic rows a remote's fill
// wrote, which a view adapter reaches only through a port (R-ARCH-008). It also holds the replica's cache of commit listings (Q-HF-18),
// because a format package keeps no state of its own (R-ARCH-032). internal/formatdata/huggingface implements it; the kit's tests bind
// an in-memory twin over the kit's rows.
type Store interface {
	// Stored lists the commits of a model a repository holds, newest first by the time the first file of each was stored, at most limit.
	Stored(ctx context.Context, repoID int64, name string, limit int) ([]string, error)
	// CachedListing is the value CacheListing kept under key, false when the replica's cache holds none.
	CachedListing(key string) (any, bool)
	// CacheListing keeps v under key, weighed at bytes; a port without a cache keeps nothing.
	CacheListing(key string, v any, bytes int64)
	// Documents reads the metadata documents that the remote repository holding the version (its row id) stores, whose path starts
	// with prefix and that want keeps, without a request to the upstream (R-HF-014): at most rows.MaxDocuments paths and variants are
	// looked at, and the content of those kept is read up to rows.MaxDocumentBytes in sum; past either bound it fails with
	// errs.TooLarge.
	Documents(ctx context.Context, versionID int64, prefix string, want func(path, variant string) bool) ([]rows.Document, error)
	// File reads the content of the version's live file at the stored path (a commit's model card, R-HF-018) when it is at most max
	// bytes; found is true with a nil body for a larger one, false when the version holds no file at path.
	File(ctx context.Context, versionID int64, path string, max int64) (body []byte, found bool, err error)
	// RepoDocuments reads as Documents does, the documents of the remote repository repoID, through tx: the commit of a commit's first
	// file reads what the remote stored before it (R-HF-014).
	RepoDocuments(ctx context.Context, tx formats.Tx, repoID int64, prefix string, want func(path, variant string) bool) ([]rows.Document, error)
	// RefDocuments reads, in a transaction of its own, the documents of the remote repository repoID at the paths of rq that want keeps,
	// as Documents reads them and within its bounds, past which it fails with errs.TooLarge: what names a model's commits by a branch, a
	// tag or a revision, for a cleanup rule's protection (R-HF-004). A port that reads no stored document fails.
	RefDocuments(ctx context.Context, repoID int64, rq rows.RefsQuery, want func(path, variant string) bool) ([]rows.Document, error)
	// VersionAttributes reads the attributes of the given versions (their row ids), as OnCommit recorded them; a version without a row
	// is absent.
	VersionAttributes(ctx context.Context, versionIDs []int64) (map[int64][]byte, error)
	// LatestFacts reads, in one statement for all of them, what names the latest commit of the model of each queried version in the
	// repository that holds it (R-HF-014): the documents of the query the repository stores, read as Documents reads them, and its stored
	// commit with the newest recorded upstream date. A version without a row, and one of a model that has neither, is absent.
	LatestFacts(ctx context.Context, qs []rows.LatestQuery) (map[int64]rows.LatestFacts, error)
}

// storeOf is the format's port among the bound ports.
func storeOf(ports formats.DataPorts) (Store, error) {
	st, ok := ports.FormatData(ID).(Store)
	if !ok {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "huggingface: no data port is bound")
	}
	return st, nil
}

// listingKey is the key of a commit's listing in the replica's cache: the repository, the model and the commit.
func listingKey(repo, id, commit string) string { return repo + "\x00" + id + "\x00" + commit }

// cachedListing reads a commit's listing from the port's cache; a port that is not bound holds none.
func cachedListing(port any, key string) (*Listing, bool) {
	st, ok := port.(Store)
	if !ok {
		return nil, false
	}
	v, ok := st.CachedListing(key)
	if !ok {
		return nil, false
	}
	l, ok := v.(*Listing)
	return l, ok
}

// cacheListing keeps a commit's listing in the port's cache, weighed at what its pages held.
func cacheListing(port any, key string, l *Listing) {
	if st, ok := port.(Store); ok {
		st.CacheListing(key, l, l.bytes)
	}
}
