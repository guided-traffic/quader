package conda

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conda/condatest"
	"github.com/guided-traffic/quader/internal/formats/conda/rows"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// twin is the in-memory twin of the data port: the records by item in the order of their uploads, the shards with the time each was
// replaced, the revisions and the published events.
type twin struct {
	mu        sync.Mutex
	records   map[int64]rows.Record
	order     []int64
	shards    []twinShard
	revs      map[int64]rows.Revision
	published []rows.Published
	// docs are the indexes a remote stores, by repository: what the shadowing check reads.
	docs map[int64][]twinDoc
	// now is the clock of a revision; the zero func is time.Now.
	now func() time.Time
}

type twinDoc struct {
	rows.StoredDocument
	body []byte
}

type twinShard struct {
	rows.Shard
	writtenAt, replacedAt time.Time
}

var _ Store = (*twin)(nil)

func newTwin() *twin { return &twin{records: map[int64]rows.Record{}, revs: map[int64]rows.Revision{}} }

func (t *twin) Record(_ context.Context, _ formats.Tx, repoID int64, subdir, file string) (rows.Record, bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, r := range t.records {
		if r.RepoID == repoID && r.Subdir == subdir && r.File == file {
			return r, true, nil
		}
	}
	return rows.Record{}, false, nil
}

func (t *twin) PutRecord(_ context.Context, _ formats.Tx, r rows.Record) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	for id, o := range t.records {
		if o.RepoID == r.RepoID && o.Subdir == r.Subdir && o.File == r.File && id != r.ItemID {
			return fmt.Errorf("twin: %s/%s holds a record", r.Subdir, r.File)
		}
	}
	t.records[r.ItemID] = r
	t.order = append(t.order, r.ItemID)
	return nil
}

func (t *twin) setState(repoID, itemID int64, state string) (rows.Record, bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	r, ok := t.records[itemID]
	if !ok || r.RepoID != repoID {
		return rows.Record{}, false, nil
	}
	r.State = state
	t.records[itemID] = r
	return r, true, nil
}

func (t *twin) TrashRecord(_ context.Context, _ formats.Tx, repoID, itemID int64) (rows.Record, bool, error) {
	return t.setState(repoID, itemID, rows.StateTrashed)
}

func (t *twin) RestoreRecord(_ context.Context, _ formats.Tx, repoID, itemID int64) (rows.Record, bool, error) {
	return t.setState(repoID, itemID, rows.StateLive)
}

func (t *twin) RemoveRecords(_ context.Context, _ formats.Tx, repoID int64, itemIDs []int64) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, id := range itemIDs {
		if r, ok := t.records[id]; ok && r.RepoID == repoID {
			delete(t.records, id)
		}
	}
	return nil
}

func (t *twin) Files(_ context.Context, _ formats.Tx, repoID int64, name, version string) (live, trashed int, err error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, r := range t.records {
		if r.RepoID != repoID || r.Name != name || r.Version != version {
			continue
		}
		if r.State == rows.StateLive {
			live++
		} else {
			trashed++
		}
	}
	return live, trashed, nil
}

// live is the live records of a repository's subdir that pass keep, by file name.
func (t *twin) live(repoID int64, subdir string, keep func(rows.Record) bool) []rows.Record {
	var out []rows.Record
	for _, r := range t.records {
		if r.RepoID == repoID && r.Subdir == subdir && r.State == rows.StateLive && keep(r) {
			out = append(out, r)
		}
	}
	slices.SortFunc(out, func(a, b rows.Record) int { return strings.Compare(a.File, b.File) })
	return out
}

func (t *twin) NameRecords(_ context.Context, _ formats.Tx, repoID int64, subdir, name string) ([]rows.Record, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.live(repoID, subdir, func(r rows.Record) bool { return r.Name == name }), nil
}

func (t *twin) RaiseRevision(_ context.Context, _ formats.Tx, repoID int64) (rows.Revision, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	now := time.Now
	if t.now != nil {
		now = t.now
	}
	r := rows.Revision{Revision: t.revs[repoID].Revision + 1, ChangedAt: now().UTC().Truncate(time.Microsecond)}
	t.revs[repoID] = r
	return r, nil
}

func (t *twin) Revision(_ context.Context, repoID int64) (rows.Revision, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.revs[repoID], nil
}

// replace marks the current shard of a name replaced as of at.
func (t *twin) replace(repoID int64, subdir, name string, at time.Time) {
	for i, s := range t.shards {
		if s.RepoID == repoID && s.Subdir == subdir && s.Name == name && s.replacedAt.IsZero() {
			t.shards[i].replacedAt = at
		}
	}
}

func (t *twin) PutShard(_ context.Context, _ formats.Tx, s rows.Shard, at time.Time) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.replace(s.RepoID, s.Subdir, s.Name, at)
	for i, o := range t.shards {
		if o.RepoID == s.RepoID && o.Subdir == s.Subdir && o.SHA256 == s.SHA256 {
			t.shards[i].Name, t.shards[i].writtenAt, t.shards[i].replacedAt = s.Name, at, time.Time{}
			return nil
		}
	}
	t.shards = append(t.shards, twinShard{Shard: s, writtenAt: at})
	return nil
}

func (t *twin) DropShard(_ context.Context, _ formats.Tx, repoID int64, subdir, name string, at time.Time) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.replace(repoID, subdir, name, at)
	return nil
}

func (t *twin) PruneShards(_ context.Context, _ formats.Tx, repoID int64, before time.Time) (int64, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	n := len(t.shards)
	t.shards = slices.DeleteFunc(t.shards, func(s twinShard) bool {
		return s.RepoID == repoID && !s.replacedAt.IsZero() && s.replacedAt.Before(before)
	})
	return int64(n - len(t.shards)), nil
}

func (t *twin) Shard(_ context.Context, repoID int64, subdir string, sum [32]byte, since time.Time) (rows.Shard, bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, s := range t.shards {
		if s.RepoID == repoID && s.Subdir == subdir && s.SHA256 == sum && (s.replacedAt.IsZero() || !s.replacedAt.Before(since)) {
			return s.Shard, true, nil
		}
	}
	return rows.Shard{}, false, nil
}

func (t *twin) ShardIndex(_ context.Context, repoID int64, subdir string, begin func(rows.Revision) error, entry func(rows.ShardEntry) error) error {
	t.mu.Lock()
	rev := t.revs[repoID]
	var es []rows.ShardEntry
	for _, s := range t.shards {
		if s.RepoID == repoID && s.Subdir == subdir && s.replacedAt.IsZero() {
			es = append(es, rows.ShardEntry{Name: s.Name, SHA256: s.SHA256})
		}
	}
	t.mu.Unlock()
	slices.SortFunc(es, func(a, b rows.ShardEntry) int { return strings.Compare(a.Name, b.Name) })
	if err := begin(rev); err != nil {
		return err
	}
	for _, e := range es {
		if err := entry(e); err != nil {
			return err
		}
	}
	return nil
}

func (t *twin) Listing(_ context.Context, repoID int64, subdir string) ([]rows.Listed, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	var out []rows.Listed
	for _, r := range t.live(repoID, subdir, func(rows.Record) bool { return true }) {
		out = append(out, rows.Listed{Name: r.Name, File: r.File})
	}
	slices.SortStableFunc(out, func(a, b rows.Listed) int { return strings.Compare(a.Name, b.Name) })
	return out, nil
}

func (t *twin) ClassicRecords(_ context.Context, repoID int64, subdir string, begin func(rows.Revision) error, row func(*rows.Classic) error) error {
	t.mu.Lock()
	rev := t.revs[repoID]
	recs := t.live(repoID, subdir, func(rows.Record) bool { return true })
	t.mu.Unlock()
	// Every .tar.bz2 file before the first .conda one, each group by file name.
	slices.SortStableFunc(recs, func(a, b rows.Record) int {
		ac, bc := strings.HasSuffix(a.File, ".conda"), strings.HasSuffix(b.File, ".conda")
		switch {
		case ac == bc:
			return 0
		case ac:
			return 1
		}
		return -1
	})
	if err := begin(rev); err != nil {
		return err
	}
	for _, r := range recs {
		if err := row(&rows.Classic{Name: r.Name, File: r.File, JSON: r.JSON}); err != nil {
			return err
		}
	}
	return nil
}

func (t *twin) StoredVersions(_ context.Context, repoID int64, name string, limit int) ([]string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	var out []string
	for i := len(t.order) - 1; i >= 0 && len(out) < limit; i-- {
		r, ok := t.records[t.order[i]]
		if ok && r.RepoID == repoID && r.Name == name && r.State == rows.StateLive && !slices.Contains(out, r.Version) {
			out = append(out, r.Version)
		}
	}
	return out, nil
}

func (t *twin) RecordPublished(_ context.Context, _ formats.Tx, p rows.Published) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.published = append(t.published, p)
	return nil
}

func (t *twin) RemoteIndexes(_ context.Context, repoID int64) ([]rows.StoredDocument, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	var out []rows.StoredDocument
	for _, d := range t.docs[repoID] {
		out = append(out, d.StoredDocument)
	}
	return out, nil
}

func (t *twin) OpenDocument(_ context.Context, d rows.StoredDocument) (io.ReadCloser, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, ds := range t.docs {
		for _, x := range ds {
			if x.SHA256 == d.SHA256 {
				return io.NopCloser(bytes.NewReader(x.body)), nil
			}
		}
	}
	return nil, fmt.Errorf("twin: no document %s", d.Path)
}

// storeDocument records an index a remote stores.
func (t *twin) storeDocument(repoID int64, path string, body []byte) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.docs == nil {
		t.docs = map[int64][]twinDoc{}
	}
	t.docs[repoID] = append(t.docs[repoID], twinDoc{StoredDocument: rows.StoredDocument{Path: path, SHA256: sha256.Sum256(body), Size: int64(len(body))}, body: body})
}

// proceedResolver lets every first version through the shadowing check.
type proceedResolver struct{ formattest.Resolver }

func (proceedResolver) ShadowCheck(context.Context, *formats.Request, string) (formats.ShadowOutcome, error) {
	return formats.ShadowOutcome{Proceed: true}, nil
}

// hostOptions is a fresh host over the twin and a resolver that lets every upload through.
func hostOptions() formattest.HostOptions {
	return formattest.HostOptions{Data: newTwin(), Resolver: proceedResolver{}}
}

func twinOf(h *formattest.Host) *twin { return h.FormatData(ID).(*twin) }

// put sends PUT of body to a path of the layout.
func put(h *formattest.Host, p string, body []byte) (*formattest.Response, error) {
	return h.Serve(context.Background(), http.MethodPut, p, bytes.NewReader(body), false, func(r *http.Request) {
		r.ContentLength = int64(len(body))
	})
}

// get sends GET of a path of the layout.
func get(h *formattest.Host, p string, opts ...func(*http.Request)) (*formattest.Response, error) {
	return h.Serve(context.Background(), http.MethodGet, p, nil, false, opts...)
}

// uploaded is a seed step: the PUT of a .conda that must store it.
func uploaded(s condatest.Spec) func(h *formattest.Host) error {
	return func(h *formattest.Host) error {
		sub := s.Subdir
		if sub == "" {
			sub = noarch
		}
		p := sub + "/" + condatest.FileName(s)
		r, err := put(h, p, condatest.Build(s))
		if err == nil && r.Code != http.StatusCreated {
			err = fmt.Errorf("upload %s: %d %s", p, r.Code, r.Body.String())
		}
		return err
	}
}
