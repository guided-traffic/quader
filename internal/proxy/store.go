package proxy

import (
	"context"
	"errors"
	"time"

	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

var errForeignTx = errors.New("proxy: the transaction is not one of internal/meta/postgres")

// queries returns the sqlc queries on the transaction behind tx. The package writes
// no SQL: its statements live in internal/meta/postgres/queries/proxy.sql.
func queries(tx meta.Tx) (*q.Queries, error) {
	ptx, ok := postgres.Unwrap(tx)
	if !ok {
		return nil, errForeignTx
	}
	return q.New(ptx), nil
}

// micro converts microseconds since the epoch; 0 is the zero time (an absent
// column).
func micro(us int64) time.Time {
	if us == 0 {
		return time.Time{}
	}
	return time.UnixMicro(us).UTC()
}

func unixMicro(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.UnixMicro()
}

// entry is a row of remote_cache_entries as the engine reads it, with the size of
// its blob.
type entry struct {
	Kind         string
	ItemID       int64
	Digest       [32]byte
	Size         int64
	URL          string
	ETag         string
	LastModified time.Time
	// MediaType is the media type stored with a metadata entry ("" for none).
	MediaType   string
	FetchedAt   time.Time
	ValidatedAt time.Time
	ExpiresAt   time.Time
	GoneAt      time.Time
	// VoidedAt is the newest invalidation a metadata entry records, zero for none. Only documentEntries reads it.
	VoidedAt time.Time
	// TTL is the remaining lifetime of a metadata entry on the database clock;
	// zero or negative when it has expired.
	TTL time.Duration
	// ContentStatus is the content_status of the entry's blob: ok, or missing or
	// corrupt once a read or the scrub found its object gone or damaged
	// (storage.md R-STOR-027).
	ContentStatus string
	// UsedAge is how long ago the entry's use was last recorded, on the database clock (R-REPO-046).
	UsedAge time.Duration
	// moved: the document was asked at another address than the repository has, or at none that is known (Q-REPO-206370). It counts as
	// expired and is asked for whole. GoneAt may be set beside it: this address answered that it does not have the document.
	moved bool
}

// asked compares the address the document was asked at with the one the repository has, and the one that answered 404 or 410 for it: a
// mark of another address says nothing of this one and is none. An artifact's entry names no address.
func (e *entry) asked(rem Remote, at, goneAt string) {
	if e.Kind != entryMetadata {
		return
	}
	if e.moved = at != rem.Settings.URL; e.moved {
		e.TTL = min(e.TTL, 0)
	}
	if goneAt != rem.Settings.URL {
		e.GoneAt = time.Time{}
	}
}

// Gone reports a gone mark (R-REPO-029).
func (e entry) Gone() bool { return !e.GoneAt.IsZero() }

// answeredAt is when the upstream gave the answer the entry stands for: that it has none for a marked one (Q-REPO-206360), otherwise the
// document. An invalidation since then covers it (R-REPO-045).
func (e entry) answeredAt() time.Time {
	if e.Gone() {
		return e.GoneAt
	}
	return e.ValidatedAt
}

// Damaged reports that the entry's blob has no usable object: the entry serves
// nobody and counts as a cache miss (R-STOR-027, Q-REPO-202).
func (e entry) Damaged() bool { return damagedStatus(e.ContentStatus) }

// damagedStatus reports a content_status other than ok; "" is a row read without
// its blob's status and counts as ok.
func damagedStatus(s string) bool { return s != "" && s != "ok" }

// getEntry reads one entry of the remote; found is false when there is none.
func (e *Engine) getEntry(ctx context.Context, rem Remote, path, variant string) (en entry, found bool, err error) {
	err = e.o.Runner.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		rows, err := qs.ProxyEntryGet(ctx, q.ProxyEntryGetParams{RepoID: rem.id, Path: path, Variant: variant})
		if err != nil || len(rows) == 0 {
			found = false
			return err
		}
		r := rows[0]
		found = true
		en = entry{
			Kind: r.Kind, ItemID: r.ItemID, Size: r.BlobSize, URL: r.UpstreamUrl, ETag: r.UpstreamEtag,
			LastModified: micro(r.LastModifiedUs), FetchedAt: micro(r.FetchedUs), ValidatedAt: micro(r.ValidatedUs),
			ExpiresAt: micro(r.ExpiresUs), GoneAt: micro(r.GoneUs), TTL: time.Duration(r.TtlUs) * time.Microsecond,
			ContentStatus: r.BlobContentStatus, MediaType: r.MediaType, UsedAge: time.Duration(r.UsedAgeUs) * time.Microsecond,
		}
		copy(en.Digest[:], r.BlobSha256)
		en.asked(rem, r.RemoteUrl, r.GoneRemoteUrl)
		return nil
	})
	return en, found, err
}

// agedEntry is what the state of a stored document goes by, and the time since the upstream confirmed it on the database clock.
type agedEntry struct {
	entry
	age time.Duration
}

// documentEntries reads the stored metadata documents of a remote at paths, by path.
func (e *Engine) documentEntries(ctx context.Context, rem Remote, paths []string) (out map[string]agedEntry, err error) {
	err = e.o.Runner.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		rows, err := qs.ProxyDocumentStates(ctx, q.ProxyDocumentStatesParams{RepoID: rem.id, Paths: paths})
		out = make(map[string]agedEntry, len(rows))
		for _, r := range rows {
			en := entry{
				Kind: entryMetadata, ValidatedAt: micro(r.ValidatedUs), TTL: time.Duration(r.TtlUs) * time.Microsecond, ContentStatus: r.BlobContentStatus,
				VoidedAt: micro(r.VoidedUs), GoneAt: micro(r.GoneUs),
			}
			en.asked(rem, r.RemoteUrl, r.GoneRemoteUrl)
			out[r.Path] = agedEntry{entry: en, age: time.Duration(r.AgeUs) * time.Microsecond}
		}
		return err
	})
	return out, err
}

// entryState reads what the entries of a path say, any variant.
func (e *Engine) entryState(ctx context.Context, repoID int64, path string) (st EntryState, err error) {
	err = e.o.Runner.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		r, err := qs.ProxyEntryState(ctx, q.ProxyEntryStateParams{RepoID: repoID, Path: path})
		if err != nil {
			return err
		}
		st = EntryState{Stored: r.Total > 0}
		if r.Total > 0 && r.Gone == r.Total {
			st.GoneAt = micro(r.GoneUs)
		}
		return nil
	})
	return st, err
}

// upstreamURL reads the upstream URL a document recorded for a path, "" when the format's
// default applies (R-REPO-043). One recorded from a document of another address of the
// repository counts as none (Q-REPO-206370).
func (e *Engine) upstreamURL(ctx context.Context, rem Remote, path string) (u string, err error) {
	err = e.o.Runner.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		rows, err := qs.ProxyUrlMapGet(ctx, q.ProxyUrlMapGetParams{RepoID: rem.id, Path: path, RemoteUrl: rem.Settings.URL})
		if err != nil || len(rows) == 0 {
			u = ""
			return err
		}
		u = rows[0]
		return nil
	})
	return u, err
}

// dbNow reads the database clock in microseconds.
func (e *Engine) dbNow(ctx context.Context) (us int64, err error) {
	err = e.o.Runner.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		us, err = qs.ProxyClock(ctx)
		return err
	})
	return us, err
}

// prefixEnd returns the smallest string above every string that starts with prefix,
// "" when there is none (a prefix of 0xFF bytes): the end of the key range.
func prefixEnd(prefix string) string {
	b := []byte(prefix)
	for i := len(b) - 1; i >= 0; i-- {
		if b[i] < 0xff {
			b[i]++
			return string(b[:i+1])
		}
	}
	return ""
}

// storedBelow reports whether the repository holds an entry below the prefix, any kind and variant, gone or not.
func (e *Engine) storedBelow(ctx context.Context, repoID int64, prefix string) (stored bool, err error) {
	err = e.o.Runner.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		stored, err = qs.ProxyEntryBelow(ctx, q.ProxyEntryBelowParams{RepoID: repoID, RangeFrom: prefix, RangeTo: prefixEnd(prefix)})
		return err
	})
	return stored, err
}

// StoredIndex is the path of a stored metadata document of the repository whose last segment is one of names, the one the upstream
// confirmed last and none that is marked gone; ok is false for none.
func (e *Engine) StoredIndex(ctx context.Context, repoID int64, names []string) (path string, ok bool, err error) {
	err = e.o.Runner.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		path, err = qs.ProxyStoredIndex(ctx, q.ProxyStoredIndexParams{RepoID: repoID, Names: names})
		if postgres.IsNoRows(err) {
			return nil
		}
		ok = err == nil
		return err
	})
	return path, ok, err
}

// cachedArtifacts lists the cached artifact paths below a prefix (a package's
// folder), at most limit.
func (e *Engine) cachedArtifacts(ctx context.Context, repoID int64, prefix string, limit int) (paths []string, err error) {
	err = e.o.Runner.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		paths, err = qs.ProxyCachedArtifacts(ctx, q.ProxyCachedArtifactsParams{
			RepoID: repoID, RangeFrom: prefix, RangeTo: prefixEnd(prefix), MaxRows: int32(limit), //nolint:gosec // bounded by the caller
		})
		return err
	})
	return paths, err
}
