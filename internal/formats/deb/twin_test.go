package deb

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"sort"
	"strconv"
	"sync"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/deb/rows"
)

// restStore carries the groups of the data port that the local class does not use. A call panics on the nil interface, so a test that
// reaches a group of another work package fails loudly. It sits one level deeper than the twin, whose methods win.
type restStore struct{ Store }

// twinStore is the in-memory twin of the local class's part of the data port: the stored files, their coordinates and the
// recorded events. It keeps what a transaction wrote even when the test never ends it, which is enough for the conformance kit and
// the handler tests; the guarantees of the SQL (the unique key, the row locks) are tested against PostgreSQL.
type twinStore struct {
	mu       sync.Mutex
	binaries map[int64]*rows.Binary
	seqs     map[string]int64 // "<repo>/<suite>" -> change_seq
	arrival  []int64
	// rewritten are the versions whose dependency rows were written again.
	rewritten []int64
	// full is what IndexTakes answers.
	full error
	// offline is what Offline answers.
	offline bool
	// Events are the recorded events in the order they were written: the audit event type and its path.
	Events []string
	// Changed are the entries of deb.coordinates.changed, which the replay after a restore reads (R-DEB-032).
	Changed []rows.CoordinatesChangedEvent
	// Published are the package files package.published was recorded for (R-REPO-048).
	Published []rows.Published
	// Describes are the packages a remote's fill queued the description of ("<repo>/<package>"), "!" before one a refused copy queued,
	// Forgotten the cached files whose rows a removal deleted (R-DEB-037).
	Describes []string
	Forgotten []int64
	// Recorded are the cached files whose suites and components a fill recorded (R-DEB-025).
	Recorded []int64
	// Dropped are the removed index copies whose rows a removal asked to drop (storage.md R-STOR-045); the guard that keeps the rows
	// of an index with another stored copy is the SQL's, tested against PostgreSQL.
	Dropped []rows.RemovedIndex
	// entries are the rows of a remote's parsed indexes by path, as EntryDigest reads them (R-DEB-022).
	entries map[string]rows.Entry
	// packages are the packages of the versions a test seeded, which PostgreSQL reads from the version's row (Q-DEB-17230).
	packages map[int64]string
	// live, when set, says whether the item at a path is live in the host, so that the files of a version that remain are counted as the
	// SQL counts them: only those whose item the removal has not taken, the other files of the same event included. Nil counts every
	// row that is not trashed.
	live func(path string) bool
}

// listed records the row a parsed index of a remote lists for a pool file.
func (t *twinStore) listed(e rows.Entry) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.entries[e.Path] = e
}

// MirrorEntries lists the rows of the parsed indexes for a package name, whatever the scope: what a plan of a version reads
// (R-CUR-011, kit check 28).
func (t *twinStore) MirrorEntries(_ context.Context, _ rows.MirrorScope, name string) ([]rows.Entry, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	var out []rows.Entry
	for _, p := range slices.Sorted(maps.Keys(t.entries)) {
		if e := t.entries[p]; e.Package == name {
			out = append(out, e)
		}
	}
	return out, nil
}

func (t *twinStore) EntryDigest(_ context.Context, _ int64, path string) (rows.Entry, bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	e, ok := t.entries[path]
	return e, ok, nil
}

func (t *twinStore) QueueDescribe(_ context.Context, _ formats.Tx, repoID int64, pkg string) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.Describes = append(t.Describes, fmt.Sprintf("%d/%s", repoID, pkg))
	return nil
}

// QueueDescribeAgain records the package a refused copy queued the description of, "!" before it (Q-NPM-132).
func (t *twinStore) QueueDescribeAgain(_ context.Context, repoID int64, pkg string) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.Describes = append(t.Describes, fmt.Sprintf("!%d/%s", repoID, pkg))
	return nil
}

func (t *twinStore) RecordCoordinates(_ context.Context, _ formats.Tx, _, itemID int64) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.Recorded = append(t.Recorded, itemID)
	return nil
}

func (t *twinStore) ForgetCached(_ context.Context, _ formats.Tx, _ int64, itemIDs []int64) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.Forgotten = append(t.Forgotten, itemIDs...)
	return nil
}

func (t *twinStore) PackagesOfVersions(_ context.Context, _ formats.Tx, _ int64, versionIDs []int64) ([]string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	var names []string
	for _, v := range versionIDs {
		if name, ok := t.packages[v]; ok {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return slices.Compact(names), nil
}

func (t *twinStore) DropIndexes(_ context.Context, _ formats.Tx, _ int64, gone []rows.RemovedIndex) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.Dropped = append(t.Dropped, gone...)
	return nil
}

func (t *twinStore) RecordPublished(_ context.Context, _ formats.Tx, in rows.Published) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.Published = append(t.Published, in)
	return nil
}

// FileParses lists nothing: a twin's index rows are what listed wrote (R-DEB-022, Q-DEB-160). The gate's wait is tested with a port of
// its own (remote_reparse_test.go).
func (t *twinStore) FileParses(context.Context, rows.FileScope) ([]rows.IndexParse, error) {
	return nil, nil
}

// QueueParses queues nothing.
func (t *twinStore) QueueParses(context.Context, int64, []rows.IndexParse) error { return nil }

// Offline is what the test set.
func (t *twinStore) Offline() bool { return t.offline }

func newTwin() *twinStore {
	return &twinStore{binaries: map[int64]*rows.Binary{}, seqs: map[string]int64{}, entries: map[string]rows.Entry{}, packages: map[int64]string{}}
}

type twinPort struct {
	*twinStore
	restStore
}

func (t *twinStore) raise(repo int64, suites ...string) {
	for _, s := range suites {
		t.seqs[key(repo, s)]++
	}
}

func key(repo int64, s string) string { return strconv.FormatInt(repo, 10) + "/" + s }

var errNoFile = errors.New("no such package file")

func (t *twinStore) seqsOf(repo int64, cs []rows.Coordinate) []rows.SuiteSeq {
	seen := map[string]bool{}
	var out []rows.SuiteSeq
	for _, c := range cs {
		if !seen[c.Suite] {
			seen[c.Suite] = true
			n := t.seqs[key(repo, c.Suite)]
			out = append(out, rows.SuiteSeq{Suite: c.Suite, ChangeSeq: n, PublishedSeq: 0})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Suite < out[j].Suite })
	return out
}

func (t *twinStore) RecordUpload(_ context.Context, _ formats.Tx, in rows.UploadInput) (*rows.UploadResult, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	res := &rows.UploadResult{}
	b, ok := t.binaries[in.ItemID]
	if !ok {
		c := in.Binary
		c.Coordinates = nil
		b = &c
		t.binaries[in.ItemID] = b
		t.arrival = append(t.arrival, in.ItemID)
		res.Created = true
	}
	touched := map[string]bool{}
	for _, c := range in.Coordinates {
		if !slices.Contains(b.Coordinates, c) {
			b.Coordinates = append(b.Coordinates, c)
			res.Added = append(res.Added, c)
			touched[c.Suite] = true
		}
	}
	for s := range touched {
		t.raise(in.RepoID, s)
	}
	res.Coordinates = slices.Clone(b.Coordinates)
	res.Suites = t.seqsOf(in.RepoID, b.Coordinates)
	return res, nil
}

func (t *twinStore) SetCoordinates(_ context.Context, _ formats.Tx, in rows.CoordinatesChange) (*rows.CoordinatesChanged, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	out := &rows.CoordinatesChanged{}
	for _, b := range t.binaries {
		if b.RepoID != in.RepoID || b.Path != in.Path {
			continue
		}
		out.ItemID, out.Package, out.Version, out.SHA256 = b.ItemID, b.Package, b.Version, b.SHA256
		for _, c := range b.Coordinates {
			if !slices.Contains(in.Coordinates, c) {
				out.Removed = append(out.Removed, c)
				t.raise(in.RepoID, c.Suite)
			}
		}
		for _, c := range in.Coordinates {
			if !slices.Contains(b.Coordinates, c) {
				out.Added = append(out.Added, c)
				t.raise(in.RepoID, c.Suite)
			}
		}
		b.Coordinates = slices.Clone(in.Coordinates)
		out.Suites = t.seqsOf(in.RepoID, in.Coordinates)
		return out, nil
	}
	return nil, errNoFile
}

func (t *twinStore) leave(repo, item int64, purge bool, trashed bool) (rows.RemovedFile, bool) {
	b, ok := t.binaries[item]
	if !ok || b.RepoID != repo {
		return rows.RemovedFile{}, false
	}
	var suites []string
	for _, c := range b.Coordinates {
		if !slices.Contains(suites, c.Suite) {
			suites = append(suites, c.Suite)
		}
	}
	t.raise(repo, suites...)
	out := rows.RemovedFile{ItemID: item, Path: b.Path, SHA256: b.SHA256, Package: b.Package, Version: b.Version, Architecture: b.Architecture, Suites: suites}
	if purge {
		delete(t.binaries, item)
	} else {
		b.Trashed = trashed
	}
	for _, o := range t.binaries {
		if o.RepoID == repo && o.Package == b.Package && o.Version == b.Version && !o.Trashed && o.ItemID != item && (t.live == nil || t.live(o.Path)) {
			out.VersionFiles++
		}
	}
	return out, true
}

func (t *twinStore) Removed(_ context.Context, _ formats.Tx, repoID, itemID int64, _ string, _ [32]byte, purge bool) (rows.RemovedFile, bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	out, ok := t.leave(repoID, itemID, purge, true)
	return out, ok, nil
}

func (t *twinStore) Restored(_ context.Context, _ formats.Tx, repoID, itemID int64) (bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	_, ok := t.leave(repoID, itemID, false, false)
	return ok, nil
}

// RewriteDependencies records the version whose relations were written again.
func (t *twinStore) RewriteDependencies(_ context.Context, _ formats.Tx, versionID int64) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.rewritten = append(t.rewritten, versionID)
	return nil
}

func (t *twinStore) Binary(_ context.Context, repoID int64, path string) (rows.Binary, bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, b := range t.binaries {
		if b.RepoID == repoID && b.Path == path {
			return *b, true, nil
		}
	}
	return rows.Binary{}, false, nil
}

// BinaryOf reads the row of a package, version and architecture, live or in the trash can, as the SQL does.
func (t *twinStore) BinaryOf(_ context.Context, _ formats.Tx, repoID int64, pkg, version, architecture string) (rows.Binary, bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, b := range t.binaries {
		if b.RepoID == repoID && b.Package == pkg && b.Version == version && b.Architecture == architecture {
			return *b, true, nil
		}
	}
	return rows.Binary{}, false, nil
}

// IndexTakes refuses with full, the bound of an index the test fills.
func (t *twinStore) IndexTakes(context.Context, formats.Tx, rows.Binary) error { return t.full }

// CopyFiles lists the files of a version by their rows, as the SQL lists a local repository's (every file has its row there).
func (t *twinStore) CopyFiles(_ context.Context, repoID int64, pkg, version string) ([]rows.CopyFile, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	var out []rows.CopyFile
	for _, b := range t.binaries {
		if b.RepoID == repoID && b.Package == pkg && b.Version == version && !b.Trashed {
			out = append(out, rows.CopyFile{Path: b.Path, Described: true, Package: b.Package, Version: b.Version, Architecture: b.Architecture, Source: b.Source})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out, nil
}

// CopySource reads a live file's row with its coordinates by its item.
func (t *twinStore) CopySource(_ context.Context, _ formats.Tx, repoID, itemID int64) (rows.Binary, bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	b, ok := t.binaries[itemID]
	if !ok || b.RepoID != repoID || b.Trashed {
		return rows.Binary{}, false, nil
	}
	out := *b
	out.Coordinates = slices.Clone(b.Coordinates)
	return out, true, nil
}

func (t *twinStore) RecordPackageDeleted(_ context.Context, _ formats.Tx, in rows.PackageDeleted) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.Events = append(t.Events, "deb.package.deleted "+in.Path)
	return nil
}

func (t *twinStore) RecordCoordinatesChanged(_ context.Context, _ formats.Tx, in rows.CoordinatesChangedEvent) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.Events = append(t.Events, "deb.coordinates.changed "+in.Path)
	t.Changed = append(t.Changed, in)
	return nil
}

// IndexHold says that no suite waits for a build after a restore: what a withheld index answers is indexhold.Check's test.
func (t *twinStore) IndexHold(context.Context, int64, string) (bool, string, error) {
	return false, "", nil
}

func (t *twinStore) Stored(_ context.Context, repoID int64, pkg string, limit int) ([]string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	var out []string
	for i := len(t.arrival) - 1; i >= 0; i-- {
		b, ok := t.binaries[t.arrival[i]]
		if !ok || b.RepoID != repoID || b.Package != pkg || b.Trashed || slices.Contains(out, b.Version) {
			continue
		}
		out = append(out, b.Version)
	}
	if limit <= 0 {
		return nil, nil
	}
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

// ScriptFiles names the package files of a version by their rows, as the SQL does.
func (t *twinStore) ScriptFiles(ctx context.Context, repoID int64, pkg, version string) (map[string]string, error) {
	files, err := t.CopyFiles(ctx, repoID, pkg, version)
	out := map[string]string{}
	for _, f := range files {
		out[f.Path] = f.Architecture
	}
	return out, err
}

func (t *twinStore) Describe(context.Context, []int64) (map[int64]rows.VersionView, error) {
	return map[int64]rows.VersionView{}, nil
}

func (t *twinStore) Find(context.Context, []string, string, int) ([]int64, error) { return nil, nil }

var _ Store = twinPort{}
