package items

import (
	"context"
	"errors"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/blob/object"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/observability"
	"github.com/guided-traffic/quader/internal/servefacts"
)

var errForeignTx = errors.New("items: the transaction is not one of internal/meta/postgres")

// queries returns the sqlc queries on the transaction behind tx. The package
// writes no SQL: its statements live in internal/meta/postgres/queries/files.sql.
func queries(tx meta.Tx) (*q.Queries, error) {
	ptx, ok := postgres.Unwrap(tx)
	if !ok {
		return nil, errForeignTx
	}
	return q.New(ptx), nil
}

// read runs fn on a transaction of the runner. Reads of the management API and
// of the transfer ask PostgreSQL every time (R-API-052).
func (s *Store) read(ctx context.Context, fn func(*q.Queries) error) error {
	return s.run.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		return fn(qs)
	})
}

// Live reads the live item at a path from PostgreSQL alone (R-STOR-012: HEAD and
// conditional requests never reach the object store); found is false when there
// is none. A file whose object is missing or damaged is returned as it is; see
// [ContentError]. The lookup is one statement, so it runs outside a transaction:
// one round trip, bound on a request path by the deadline of the runner's read
// instead of a SET LOCAL in a BEGIN and a COMMIT of its own (R-ARCH-027,
// Q-ARCH-1292).
func (s *Store) Live(ctx context.Context, repo RepoRef, path string) (it Item, found bool, err error) {
	err = s.run.Read(ctx, func(db q.DBTX) (err error) {
		it, found, err = liveItem(ctx, q.New(db), repo, path)
		return err
	})
	return it, found, err
}

// LiveKey is a path [Store.LiveAll] looks up, with the key of the facts its format's serve check decides on ([RepoRef.Facts]).
type LiveKey struct {
	Path  string
	Facts servefacts.Key
}

// liveBatch is how many paths one statement of LiveAll looks up.
const liveBatch = 1000

// LiveAll is [Store.Live] for many paths of a repository, a statement per liveBatch of them: the items found, by their path. Each key
// carries the facts of its path, and those of repo are not read.
func (s *Store) LiveAll(ctx context.Context, repo RepoRef, keys []LiveKey) (map[string]Item, error) {
	found := make(map[string]Item, len(keys))
	for page := range slices.Chunk(keys, liveBatch) {
		err := s.run.Read(ctx, func(db q.DBTX) error { return liveItems(ctx, q.New(db), repo, page, found) })
		if err != nil {
			return nil, err
		}
	}
	return found, nil
}

// liveItems is liveItem for the paths of keys, and puts what it finds into found.
func liveItems(ctx context.Context, qs *q.Queries, repo RepoRef, keys []LiveKey, found map[string]Item) error {
	prm := q.GetLiveItemsParams{RepoID: repo.ID, Enforce: repo.Vuln.QueryEnforce(), BlockMalicious: repo.Vuln.QueryBlockMalicious()}
	if repo.Entry != nil {
		prm.EntryProbe, prm.EntryVariant = true, repo.Entry.Variant
	}
	facts := make(map[string]servefacts.Key, len(keys))
	for _, k := range keys {
		if _, twice := facts[k.Path]; twice {
			continue
		}
		facts[k.Path] = k.Facts
		prm.Paths = append(prm.Paths, k.Path)
		prm.FactsKinds = append(prm.FactsKinds, string(k.Facts.Kind))
		prm.FactsPackages = append(prm.FactsPackages, k.Facts.Package)
		prm.FactsVersions = append(prm.FactsVersions, k.Facts.Version)
	}
	rows, err := qs.GetLiveItems(ctx, prm)
	if err != nil {
		return err
	}
	for _, r := range rows {
		it := itemFrom(repo.Name, facts[r.Path], r)
		it.Policy = repo.Vuln
		found[r.Path] = it
	}
	return nil
}

// RowVersions reads the versions of the repository's stored files at the paths, by path, as their rows hold them, a statement per liveBatch
// of them; a file of no version is absent. It answers for a file whose path does not say its version (formats.PathInfo.VersionInRow).
func (s *Store) RowVersions(ctx context.Context, repo RepoRef, paths []string) (map[string]string, error) {
	out := make(map[string]string, len(paths))
	for page := range slices.Chunk(paths, liveBatch) {
		err := s.run.Read(ctx, func(db q.DBTX) error {
			rows, err := q.New(db).ItemRowVersions(ctx, q.ItemRowVersionsParams{RepoID: repo.ID, Paths: page})
			for _, r := range rows {
				out[r.Path] = r.Version
			}
			return err
		})
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

func liveItem(ctx context.Context, qs *q.Queries, repo RepoRef, path string) (Item, bool, error) {
	prm := q.GetLiveItemParams{
		RepoID: repo.ID, Path: path, Enforce: repo.Vuln.QueryEnforce(), BlockMalicious: repo.Vuln.QueryBlockMalicious(),
		FactsKind: string(repo.Facts.Kind), FactsPackage: repo.Facts.Package, FactsVersion: repo.Facts.Version,
	}
	if repo.Entry != nil {
		prm.EntryProbe, prm.EntryVariant = true, repo.Entry.Variant
	}
	rows, err := qs.GetLiveItem(ctx, prm)
	if err != nil || len(rows) == 0 {
		return Item{}, false, err
	}
	it := itemFrom(repo.Name, repo.Facts, rows[0])
	it.Policy = repo.Vuln
	return it, true, nil
}

// ContentError refuses a file whose blob is not ok (R-STOR-012): [Missing] for a missing object, which can come back through a
// restore or a repair, and [Unreadable] for one whose every stored copy is damaged (Q-STOR-846). Each names the request ID of ctx.
// The cause, which only the log reads, names the digest and the state of each copy the lookup read. It is nil for a healthy file
// and for a folder.
func ContentError(ctx context.Context, it Item) error {
	switch it.ContentStatus {
	case "", "ok":
		return nil
	case "missing":
		return Missing(ctx, copiesCause(it))
	}
	return Unreadable(ctx, copiesCause(it))
}

// copiesCause is what the log keeps of a refused file: its digest, the blob's state and the state of each copy the lookup read,
// by connection. It never reaches the caller.
func copiesCause(it Item) error {
	var b strings.Builder
	b.WriteString("blob ")
	b.WriteString(it.Digest.Hex())
	b.WriteString(" is ")
	b.WriteString(it.ContentStatus)
	if it.CopiesRead {
		b.WriteString("; copies:")
		for _, cp := range it.Copies {
			b.WriteString(" ")
			b.WriteString(cp.Connection)
			b.WriteString("=")
			b.WriteString(cp.State)
		}
	}
	return errors.New(b.String())
}

// Missing is [errs.ContentMissing] for the request of ctx: 503 content_unavailable with the Retry-After of the recheck (Q-STOR-153),
// whose sentence names the request ID (Q-STOR-847). cause is logged, never answered.
func Missing(ctx context.Context, cause error) *errs.Error {
	return errs.ContentMissing(observability.RequestID(ctx), cause)
}

// Unreadable is [errs.BlobUnreadable] for the request of ctx: 500 blob_unreadable, whose sentence the caller reads with the request ID
// (Q-STOR-846). cause is logged, never answered.
func Unreadable(ctx context.Context, cause error) *errs.Error {
	return errs.BlobUnreadable(observability.RequestID(ctx), cause)
}

// WithRequestRef is [errs.WithRequestRef] for the request of ctx: the sentence ends with its ID, and stays as it is outside a request
// (Q-STOR-847).
func WithRequestRef(ctx context.Context) errs.Option {
	return errs.WithRequestRef(observability.RequestID(ctx))
}

// Usable is [ContentError] for a read that may ask the object store: a file whose blob is marked missing is looked for
// again once the mark's last look is MissingRecheckInterval old (blob.Store.RecheckMissing, Q-STOR-153), and an object that
// is back makes the row ok and the item usable (ContentStatus ok). Inside the interval, and for an object that is still gone,
// the answer is ContentError's 503 from PostgreSQL alone, so a lost object costs the store one request per interval, not one
// per read (R-STOR-012). A corrupt blob is refused as before.
func (s *Store) Usable(ctx context.Context, it Item) (Item, error) {
	err := ContentError(ctx, it)
	if err == nil || it.ContentStatus != "missing" || !s.blobs.RecheckMissing(ctx, it.Digest, it.Size) {
		return it, err
	}
	// The recheck set a copy present that the lookup read as missing: Open reads the copies again (Q-STOR-275).
	it.ContentStatus, it.Copies, it.CopiesRead = "ok", nil, false
	return it, nil
}

// ContentLost reports whether err refuses a file because no stored copy of its blob can be read: the content_unavailable of
// [Missing] and the blob_unreadable of [Unreadable] ([errs.ContentLost]). A remote repository treats such an item as a cache miss
// (R-STOR-027); a local repository answers the error.
func ContentLost(err error) bool { return errs.ContentLost(err) }

// Range is a byte range of a download; Length < 0 reads to the end.
type Range struct{ Offset, Length int64 }

// Open opens the content of a file for streaming: the whole file through the
// verifying reader of R-STOR-013, or the byte range as stored (ranged reads
// cannot be verified, H-11). An object that is missing is [Missing]; one whose every copy the read tried is damaged, [Unreadable].
func (s *Store) Open(ctx context.Context, it Item, rng *Range) (io.ReadCloser, error) {
	o := blob.OpenOptions{Copies: it.Copies, CopiesRead: it.CopiesRead}
	if rng != nil {
		o.Range = &object.ByteRange{Offset: rng.Offset, Length: rng.Length}
	}
	body, err := s.blobs.Open(ctx, it.Digest, it.Size, o)
	switch {
	case err == nil:
		return body, nil
	case errors.Is(err, object.ErrNotFound):
		return nil, Missing(ctx, err)
	case errors.Is(err, blob.ErrCorrupt):
		return nil, Unreadable(ctx, err) // every copy the read tried was damaged before its first byte (Q-STOR-846)
	}
	return nil, err
}

// DownloadStats is the download statistics of a file (R-STOR-015).
type DownloadStats struct {
	Downloads      int64
	LastDownloadAt *time.Time
	LastDownloader string
}

// DownloadStats reads the counts of PostgreSQL, never the buffer of a replica
// (R-ARCH-032).
func (s *Store) DownloadStats(ctx context.Context, itemID int64) (DownloadStats, error) {
	var out DownloadStats
	err := s.read(ctx, func(qs *q.Queries) error {
		rows, err := qs.GetItemStats(ctx, itemID)
		if err != nil || len(rows) == 0 {
			return err
		}
		out.Downloads, out.LastDownloader = rows[0].Downloads, rows[0].LastDownloaderName
		if rows[0].LastDownloadAt.Valid {
			t := rows[0].LastDownloadAt.Time.UTC()
			out.LastDownloadAt = &t
		}
		return nil
	})
	return out, err
}
