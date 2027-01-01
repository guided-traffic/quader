// Package reread is the second read of the files a remote repository stored and its format's reader refused (storage.md Q-STOR-8750). Such a
// file carries the property <prefix>unread and is refused by a copy. The refusal is one release's: the package says when a file is due for
// another read and queues the job remote-reread for it, as an entry of the task describe (internal/packages/remotedescribe). The job reads
// the stored object, never the upstream (internal/formathost, Rereader).
//
//	task describe ─▶ Port: the marked files whose stamp is not settled ─▶ job remote-reread, one per file
//	                                                   the reader takes it  ─▶ rows and facts of a fill, mark and stamp gone
//	                                                   it refuses it still  ─▶ the stamp <prefix>unreadBy: release and limits
//
// npm reads its tarballs in a job of its own (npm-remote-describe) and shares the [Reader] alone.
package reread

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/packages"
	"github.com/guided-traffic/quader/internal/releasecheck"
)

// Reader is what reads a format's files on this replica: the release it runs and a fingerprint of the limits of the format's reader.
type Reader struct{ release, limits string }

// NewReader is the reader of a release with the given limits, a value encoding/json writes.
func NewReader(release string, limits any) Reader {
	b, err := json.Marshal(limits)
	if err != nil {
		panic(fmt.Sprintf("reread: the limits do not encode: %v", err)) // a type of the code, not of the data
	}
	sum := sha256.Sum256(b)
	return Reader{release: release, limits: hex.EncodeToString(sum[:4])}
}

// Stamp is the value of the property <prefix>unreadBy of a file this reader refused: "v0.412.0 9f86d081".
func (r Reader) Stamp() string { return r.release + " " + r.limits }

// Due reports whether this reader reads a marked file with the stamp again: one without a stamp, or with another release's or other limits'.
// A stamp of a newer release is left alone, so that the replicas of two releases do not read a file in turns while an upgrade rolls out.
// A build that is no release ("dev") is equal to itself alone and newer than nothing.
func (r Reader) Due(stamp string) bool {
	release, _, _ := strings.Cut(stamp, " ")
	return stamp != r.Stamp() && releasecheck.Compare(release, r.release) != releasecheck.StandingAhead
}

// Settled are the stamps among those given whose files are not due.
func (r Reader) Settled(stamps []string) []string {
	out := []string{}
	for _, s := range stamps {
		if !r.Due(s) {
			out = append(out, s)
		}
	}
	return out
}

// Keys are the two properties of a format's prefix ("gem."): the mark and the stamp.
func Keys(prefix string) (mark, stamp string) {
	return prefix + untrusted.PropertyUnread, prefix + untrusted.PropertyUnreadBy
}

// Settled reads the stamps that stand at the files of a prefix and answers those whose files are not due, for a statement to leave out. The
// statements after it in the transaction are planned for the key they get: a generic plan does not know that marks are rare, and walks
// every file of the format's remotes.
func Settled(ctx context.Context, qs *q.Queries, r Reader, prefix string) ([]string, error) {
	if err := qs.SearchCustomPlans(ctx); err != nil {
		return nil, err
	}
	_, key := Keys(prefix)
	stamps, err := qs.RereadStamps(ctx, key)
	if err != nil {
		return nil, err
	}
	return r.Settled(stamps), nil
}

// JobKind is the job that reads one stored file again (queue index, coalesce, key "remote-reread:<item id>", see [Key]).
const JobKind = "remote-reread"

const (
	attempts = 5
	timeout  = 30 * time.Minute // a .gem is read whole
)

// Kind declares JobKind; the composition root registers it with its handler.
var Kind = jobs.DeclareKind(JobKind, jobs.KindSpec{Queue: "index", DedupMode: jobs.Coalesce, MaxAttempts: attempts, Timeout: timeout})

// Args are the arguments of the job.
type Args struct {
	Item int64 `json:"itemId"`
}

// Key is the dedup key of the job of a file.
func Key(item int64) string { return JobKind + ":" + strconv.FormatInt(item, 10) }

// Jobs queues a job in a transaction; *jobs.Queue implements it.
type Jobs interface {
	Enqueue(ctx context.Context, tx meta.Tx, e jobs.EnqueueSpec) (jobs.Result, error)
}

// Port is the entry of the task describe for one format whose fills mark files (formats.Descriptor.MarksUnread).
type Port struct {
	DB     meta.Runner
	Jobs   Jobs
	Format string
	// Prefix is the format's property prefix.
	Prefix string
	Reader Reader
}

// QueueUndescribed queues the job for at most limit due files after the cursor, by item id, at the priority given, in one transaction. It
// returns the cursor of the last file, how many it queued, and done when it read fewer than limit.
func (p Port) QueueUndescribed(ctx context.Context, after int64, limit, priority int) (next int64, queued int, done bool, err error) {
	err = p.DB.InTx(ctx, func(tx meta.Tx) error {
		next, queued, done = after, 0, false
		items, err := p.due(ctx, tx, after, limit)
		if err != nil {
			return err
		}
		done = len(items) < limit
		for _, id := range items {
			r, err := p.Jobs.Enqueue(ctx, tx, jobs.EnqueueSpec{Kind: JobKind, Args: Args{Item: id}, DedupKey: Key(id), Priority: priority})
			if err != nil {
				return err
			}
			if r.Created {
				queued++ // a file whose job waits already is not queued again
			}
			next = id
		}
		return nil
	})
	return next, queued, done, err
}

// HasUndescribed reports whether a file of the format is due.
func (p Port) HasUndescribed(ctx context.Context) (bool, error) {
	var left bool
	err := p.DB.InTx(ctx, func(tx meta.Tx) error {
		items, err := p.due(ctx, tx, 0, 1)
		left = len(items) > 0
		return err
	})
	return left, err
}

func (p Port) due(ctx context.Context, tx meta.Tx, after int64, limit int) ([]int64, error) {
	qs, err := queries(tx)
	if err != nil {
		return nil, err
	}
	settled, err := Settled(ctx, qs, p.Reader, p.Prefix)
	if err != nil {
		return nil, err
	}
	mark, stamp := Keys(p.Prefix)
	return qs.RereadDueItems(ctx, q.RereadDueItemsParams{
		Format: p.Format, MarkKey: mark, StampKey: stamp, After: after, Settled: settled, RowLimit: int32(min(max(limit, 1), 1<<20)), //nolint:gosec // bounded above
	})
}

// File is a stored file as the job reads it.
type File struct {
	Item, RepoID              int64
	Format, Path              string
	SHA256, SHA512, SHA1, MD5 []byte
	Size                      int64
	// Lost says that the store's check found the object missing or damaged: nothing can be read of it.
	Lost bool
}

// Files are the statements of the job.
type Files struct {
	DB meta.Runner
	// Raised gets the signal of a package a changed mark raised; nil sends none.
	Raised packages.Raised
}

// File reads a live file of a remote repository; ok is false for one that is gone.
func (s Files) File(ctx context.Context, item int64) (f File, ok bool, err error) {
	err = s.DB.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		rs, err := qs.RereadItem(ctx, item)
		if ok = len(rs) > 0; err != nil || !ok {
			return err
		}
		r := rs[0]
		f = File{
			Item: item, RepoID: r.RepoID, Format: r.Format, Path: r.Path, SHA256: r.Sha256, SHA512: r.Sha512, SHA1: r.Sha1, MD5: r.Md5,
			Size: r.Size, Lost: r.ContentStatus != "ok",
		}
		return nil
	})
	return f, ok, err
}

// Lock locks the item in tx while it is live and holds the SHA-256 that was read, and returns its version, 0 for none; ok is false for
// one that changed since.
func (Files) Lock(ctx context.Context, tx meta.Tx, item int64, sha256 []byte) (version int64, ok bool, err error) {
	qs, err := queries(tx)
	if err != nil {
		return 0, false, err
	}
	vs, err := qs.RereadLockItem(ctx, q.RereadLockItemParams{ItemID: item, Sha256: sha256})
	if err != nil || len(vs) == 0 {
		return 0, false, err
	}
	return vs[0], true, nil
}

// Property reads one property of an item, in tx or, for a nil one, in a transaction of its own; "" for none.
func (s Files) Property(ctx context.Context, tx meta.Tx, item int64, key string) (value string, err error) {
	read := func(tx meta.Tx) error {
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		vs, err := qs.RereadProperty(ctx, q.RereadPropertyParams{ItemID: item, Key: key})
		if err == nil && len(vs) > 0 {
			value = vs[0]
		}
		return err
	}
	if tx != nil {
		err = read(tx)
	} else {
		err = s.DB.InTx(ctx, read)
	}
	return value, err
}

// Stamp writes in tx, which holds the item's lock, that r refused the file, and the mark's code where the refusal has another; an empty
// code keeps the mark. changed says whether the mark is another than before: the stamp is shown to nobody.
func Stamp(ctx context.Context, qs *q.Queries, item int64, prefix, code string, r Reader) (changed bool, err error) {
	mark, stamp := Keys(prefix)
	keys, props := []string{stamp}, []map[string]string{{"key": stamp, "value": r.Stamp()}}
	if code != "" {
		held, err := qs.RereadProperty(ctx, q.RereadPropertyParams{ItemID: item, Key: mark})
		if err != nil {
			return false, err
		}
		changed = len(held) == 0 || held[0] != code
		keys, props = append(keys, mark), append(props, map[string]string{"key": mark, "value": code})
	}
	if err := qs.RemoveItemPropertyKeys(ctx, q.RemoveItemPropertyKeysParams{ItemIds: []int64{item}, Keys: keys}); err != nil {
		return false, err
	}
	b, err := json.Marshal(props)
	if err != nil {
		return false, err
	}
	return changed, qs.AddItemPropertyValues(ctx, q.AddItemPropertyValuesParams{ItemIds: []int64{item}, Props: string(b)})
}

// Refused stamps the file in a transaction of its own when it is still marked and holds the bytes that were read ([Stamp]); a mark that
// changed raises the revision of the file's package, as one that goes does with the facts of the fill.
func (s Files) Refused(ctx context.Context, f File, prefix, code string, r Reader) error {
	return s.DB.InTx(ctx, func(tx meta.Tx) error {
		version, ok, err := s.Lock(ctx, tx, f.Item, f.SHA256)
		if err != nil || !ok {
			return err
		}
		mark, _ := Keys(prefix)
		if held, err := s.Property(ctx, tx, f.Item, mark); err != nil || held == "" {
			return err
		}
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		changed, err := Stamp(ctx, qs, f.Item, prefix, code, r)
		if err != nil || !changed {
			return err
		}
		return packages.Raise(ctx, tx, s.Raised, version)
	})
}

func queries(tx meta.Tx) (*q.Queries, error) {
	ptx, ok := postgres.Unwrap(tx)
	if !ok {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "reread: the transaction is not a PostgreSQL transaction")
	}
	return q.New(ptx), nil
}
