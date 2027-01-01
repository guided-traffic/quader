package conda

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conda/condatest"
	"github.com/guided-traffic/quader/internal/formats/conda/rows"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/scripttext"
	"github.com/guided-traffic/quader/internal/meta"
)

// twin is the in-memory twin of the data port: the records by item in the order of their uploads, the shards with the time each was
// replaced, the revisions and the published events.
type twin struct {
	mu        sync.Mutex
	claims    string // the digest of the stored claims
	records   map[int64]rows.Record
	order     []int64
	shards    []twinShard
	revs      map[int64]rows.Revision
	published []rows.Published
	// raised are the repositories whose revision was raised, puts the shards written, each in order.
	raised []int64
	puts   []rows.IndexedName
	// docs are the indexes a remote stores, by repository: what the shadowing check reads.
	docs map[int64][]twinDoc
	// now is the clock of a revision; the zero func is time.Now.
	now func() time.Time
	// builds are the built classic indexes by repository and subdir, their bytes by hash in blobs; requested counts the requests of a
	// build, and onRequest, when set, runs the build a request asks for.
	builds    map[string]rows.Build
	blobs     map[[32]byte][]byte
	requested int
	onRequest func(repoID int64, subdir string) error
	// beforePage, when set, runs before a page of a classic index's records is read, under the twin's lock.
	beforePage func()
	// versions are the package versions PutVersionFacts named, by id; attrs the attributes VersionAttributes answers, by id, which
	// a test sets: the attributes themselves live in the host's package store.
	versions map[int64]twinVersion
	attrs    map[int64][]byte
	// hosts are the hosts whose versions and scripts ScriptNames and LinkScripts are answered from; scriptJobs are the packages the
	// reading of link scripts was queued for, as "<repository id>:<name>", in order.
	hosts      []*formattest.Host
	scriptJobs []string
	// asked counts the calls of Record, copied those of CopiedRecords: each is one statement.
	asked, copied int
}

// twinVersion is a package version of a repository.
type twinVersion struct {
	repoID        int64
	name, version string
}

type twinDoc struct {
	rows.StoredDocument
	body []byte
	// lost says that the object store has lost the bytes, which the first read of them marks (StoredDocument.Lost), as the blob store does.
	lost bool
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
	t.asked++
	for _, r := range t.records {
		if r.RepoID == repoID && r.Subdir == subdir && r.File == file {
			return r, true, nil
		}
	}
	return rows.Record{}, false, nil
}

// PutRecord is taken back with the transaction it ran in, as the row is: a publish whose commit was refused asks for the record again.
func (t *twin) PutRecord(ctx context.Context, tx formats.Tx, r rows.Record) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	for id, o := range t.records {
		if o.RepoID == r.RepoID && o.Subdir == r.Subdir && o.File == r.File && id != r.ItemID {
			return fmt.Errorf("twin: %s/%s holds a record", r.Subdir, r.File)
		}
	}
	t.records[r.ItemID] = r
	t.order = append(t.order, r.ItemID)
	if tx != nil {
		tx.OnRollback(func() { _ = t.RemoveRecords(ctx, nil, r.RepoID, []int64{r.ItemID}) })
	}
	return nil
}

// CopyRecords puts the records in the order the source's were put.
func (t *twin) CopyRecords(ctx context.Context, tx formats.Tx, from, to int64, files []rows.Copied) (missing []rows.Copied, err error) {
	t.mu.Lock()
	order, records := slices.Clone(t.order), maps.Clone(t.records)
	t.mu.Unlock()
	missing = slices.Clone(files)
	for _, id := range order {
		r, ok := records[id]
		i := slices.IndexFunc(missing, func(c rows.Copied) bool {
			return c.Source == id && c.Subdir == r.Subdir && c.File == r.File && c.SHA256 == r.SHA256
		})
		if !ok || i < 0 || r.RepoID != from || r.State != rows.StateLive {
			continue
		}
		r.ItemID, r.RepoID = missing[i].Target, to
		if err := t.PutRecord(ctx, tx, r); err != nil {
			return nil, err
		}
		missing = slices.Delete(missing, i, i+1)
	}
	return missing, nil
}

func (t *twin) CopiedRecords(_ context.Context, _ formats.Tx, repoID int64, items []int64) (map[int64][]byte, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.copied++
	out := map[int64][]byte{}
	for _, id := range items {
		if r, ok := t.records[id]; ok && r.RepoID == repoID {
			out[id] = r.JSON
		}
	}
	return out, nil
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

func (t *twin) NameSize(ctx context.Context, _ formats.Tx, repoID int64, subdir, name string) (files, bytes int64, err error) {
	recs, err := t.NameRecords(ctx, nil, repoID, subdir, name)
	for _, r := range recs {
		files, bytes = files+1, bytes+int64(len(r.JSON))
	}
	return files, bytes, err
}

func (t *twin) RaiseRevision(_ context.Context, _ formats.Tx, repoID int64) (rows.Revision, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	r := rows.Revision{Revision: t.revs[repoID].Revision + 1, ChangedAt: t.clock()}
	t.revs[repoID] = r
	t.raised = append(t.raised, repoID)
	return r, nil
}

func (t *twin) BeforeRevision(tx formats.Tx, fn func(context.Context, formats.Tx) error) {
	tx.BeforeAt(meta.StageRepositoryRows, fn)
}

// clock is the twin's time: now, or t.now.
func (t *twin) clock() time.Time {
	now := time.Now
	if t.now != nil {
		now = t.now
	}
	return now().UTC().Truncate(time.Microsecond)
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
	t.puts = append(t.puts, rows.IndexedName{Subdir: s.Subdir, Name: s.Name})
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

func (t *twin) ListingPage(_ context.Context, repoID int64, subdir, afterName, afterFile string, limit int) (rows.ListingPage, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	var out []rows.Listed
	written := map[string]time.Time{}
	for _, s := range t.shards {
		if s.RepoID == repoID && s.Subdir == subdir && s.replacedAt.IsZero() {
			written[s.Name] = s.writtenAt
		}
	}
	for _, r := range t.live(repoID, subdir, func(r rows.Record) bool {
		return cmp.Or(strings.Compare(r.Name, afterName), strings.Compare(r.File, afterFile)) > 0
	}) {
		out = append(out, rows.Listed{Name: r.Name, File: r.File, WrittenAt: written[r.Name]})
	}
	slices.SortStableFunc(out, func(a, b rows.Listed) int { return strings.Compare(a.Name, b.Name) })
	out = out[:min(limit, len(out))]
	return rows.ListingPage{Files: out, More: len(out) == limit}, nil
}

// twinPage is how many records a page of the twin holds: few, so that every index of a test is read in more than one.
const twinPage = 2

func (t *twin) ClassicPage(_ context.Context, repoID int64, subdir string, conda bool, after string) (rows.ClassicPage, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.beforePage != nil {
		t.beforePage()
	}
	out := rows.ClassicPage{Revision: t.revs[repoID]}
	for _, r := range t.live(repoID, subdir, func(r rows.Record) bool {
		return strings.HasSuffix(r.File, ".conda") == conda && r.File > after
	}) {
		if len(out.Records) == twinPage {
			break
		}
		out.Records = append(out.Records, rows.Classic{Name: r.Name, File: r.File, JSON: r.JSON})
	}
	out.More = len(out.Records) == twinPage
	return out, nil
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

// PutVersionFacts notes the version: the rows of its dependencies and runtime are internal/formatdata/conda's.
func (t *twin) PutVersionFacts(_ context.Context, _ formats.Tx, versionID, repoID int64, name, version string) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.versions == nil {
		t.versions = map[int64]twinVersion{}
	}
	t.versions[versionID] = twinVersion{repoID: repoID, name: name, version: version}
	return nil
}

// VersionFacts reads the records in the order they were put, the last one first.
func (t *twin) VersionFacts(_ context.Context, _ formats.Tx, repoID int64, name, version string) ([]byte, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, id := range slices.Backward(t.order) {
		r, ok := t.records[id]
		if ok && r.RepoID == repoID && r.Name == name && r.Version == version && r.State == rows.StateLive && r.Facts != nil {
			return r.Facts, nil
		}
	}
	return nil, nil
}

func (t *twin) VersionAttributes(_ context.Context, versionIDs []int64) (map[int64][]byte, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	out := map[int64][]byte{}
	for _, id := range versionIDs {
		if a, ok := t.attrs[id]; ok {
			out[id] = a
		}
	}
	return out, nil
}

// ViewFiles reads the live records of the versions PutVersionFacts named, by subdir and file name; the twin keeps no item
// properties, so no file is unverified.
func (t *twin) ViewFiles(_ context.Context, versionIDs []int64) ([]rows.ViewFile, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	var out []rows.ViewFile
	for _, id := range versionIDs {
		v, ok := t.versions[id]
		if !ok {
			continue
		}
		var fs []rows.ViewFile
		for _, r := range t.records {
			if r.RepoID == v.repoID && r.Name == v.name && r.Version == v.version && r.State == rows.StateLive {
				fs = append(fs, rows.ViewFile{VersionID: id, Subdir: r.Subdir, File: r.File, JSON: r.JSON, StoredAt: time.Unix(0, 0)})
			}
		}
		slices.SortFunc(fs, func(a, b rows.ViewFile) int { return strings.Compare(a.Subdir+"/"+a.File, b.Subdir+"/"+b.File) })
		out = append(out, fs...)
	}
	return out, nil
}

func (t *twin) ScriptNames(_ context.Context, versionIDs []int64) (map[int64][]string, error) {
	out := map[int64][]string{}
	for _, h := range t.hosts {
		for _, id := range versionIDs {
			if names, known := h.VersionScriptNames(formats.VersionID(id), nil); known {
				out[id] = names
			}
		}
	}
	return out, nil
}

func (t *twin) LinkScripts(_ context.Context, _ formats.Tx, itemID int64) (string, []scripttext.Script, error) {
	for _, h := range t.hosts {
		if state, list := h.ItemScripts(itemID); state != scripttext.Pending {
			return state, list, nil
		}
	}
	return scripttext.Pending, nil, nil
}

// QueueLinkScripts keeps the package; what a refused commit queued stays, which no test asks for.
func (t *twin) QueueLinkScripts(_ context.Context, _ formats.Tx, repoID int64, name string) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.scriptJobs = append(t.scriptJobs, strconv.FormatInt(repoID, 10)+":"+name)
	return nil
}

// ViewFind finds nothing: the summary lives in the attributes, which the PostgreSQL port searches.
func (t *twin) ViewFind(context.Context, []string, string, int) ([]int64, error) { return nil, nil }

// RecordPublished is taken back with the transaction it ran in, as PutRecord is.
func (t *twin) RecordPublished(_ context.Context, tx formats.Tx, p rows.Published) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if had := len(t.published); tx != nil {
		tx.OnRollback(func() {
			t.mu.Lock()
			t.published = t.published[:min(had, len(t.published))]
			t.mu.Unlock()
		})
	}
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
	if b, ok := t.blobs[d.SHA256]; ok {
		return io.NopCloser(bytes.NewReader(b)), nil
	}
	for _, ds := range t.docs {
		for i, x := range ds {
			if x.SHA256 == d.SHA256 {
				if x.lost {
					ds[i].Lost = true
					return nil, fmt.Errorf("twin: the object store has lost %s", d.Path)
				}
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

// lose has the object store lose, or have again, the bytes of the index a remote stores at path.
func (t *twin) lose(repoID int64, path string, lost bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for i, d := range t.docs[repoID] {
		if d.Path == path {
			t.docs[repoID][i].lost, t.docs[repoID][i].Lost = lost, false
		}
	}
}

func buildKey(repoID int64, subdir string) string { return fmt.Sprintf("%d/%s", repoID, subdir) }

func (t *twin) Build(_ context.Context, repoID int64, subdir string) (rows.Build, bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	b, ok := t.builds[buildKey(repoID, subdir)]
	return b, ok, nil
}

func (t *twin) BuildSubdirs(_ context.Context, repoID int64) ([]string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	var out []string
	for _, b := range t.builds {
		if b.RepoID == repoID {
			out = append(out, b.Subdir)
		}
	}
	slices.Sort(out)
	return out, nil
}

func (t *twin) PutBuild(_ context.Context, b rows.Build, write func(io.Writer) error) error {
	var buf bytes.Buffer
	if err := write(&buf); err != nil {
		return err
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.builds == nil {
		t.builds, t.blobs = map[string]rows.Build{}, map[[32]byte][]byte{}
	}
	sum := sha256.Sum256(buf.Bytes())
	t.blobs[sum] = buf.Bytes()
	b.Doc = rows.StoredDocument{Path: b.Subdir + "/" + FileRepodataZst, SHA256: sum, Size: int64(buf.Len())}
	b.BuiltAt, b.Failed, b.Failure = t.clock(), "", ""
	t.builds[buildKey(b.RepoID, b.Subdir)] = b
	return nil
}

func (t *twin) FailBuild(_ context.Context, repoID int64, subdir, fingerprint, reason string) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.builds == nil {
		t.builds, t.blobs = map[string]rows.Build{}, map[[32]byte][]byte{}
	}
	b := t.builds[buildKey(repoID, subdir)]
	b.RepoID, b.Subdir, b.Failed, b.Failure = repoID, subdir, fingerprint, reason
	t.builds[buildKey(repoID, subdir)] = b
	return nil
}

func (t *twin) RequestBuild(_ context.Context, repoID int64, subdir string) error {
	t.mu.Lock()
	t.requested++
	run := t.onRequest
	t.mu.Unlock()
	if run == nil {
		return nil
	}
	return run(repoID, subdir)
}

func (t *twin) ClaimsFingerprint(context.Context) (string, error) { return t.claims, nil }

func (t *twin) IndexedNames(_ context.Context, repoID int64) ([]rows.IndexedName, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	seen := map[rows.IndexedName]bool{}
	for _, id := range t.order {
		if r := t.records[id]; r.RepoID == repoID && r.State == rows.StateLive {
			seen[rows.IndexedName{Subdir: r.Subdir, Name: r.Name}] = true
		}
	}
	for _, s := range t.shards {
		if s.RepoID == repoID && s.replacedAt.IsZero() {
			seen[rows.IndexedName{Subdir: s.Subdir, Name: s.Name}] = true
		}
	}
	out := make([]rows.IndexedName, 0, len(seen))
	for n := range seen {
		out = append(out, n)
	}
	slices.SortFunc(out, func(a, b rows.IndexedName) int { return strings.Compare(a.Subdir+"/"+a.Name, b.Subdir+"/"+b.Name) })
	return out, nil
}

func (t *twin) Update(_ context.Context, fn func(tx formats.Tx) error) error { return fn(nil) }

// buildsFor makes the twin build what a request of the Host asks for at once, as the job conda-index would: the Host's repository, a
// remote under its rules or a virtual repository over the Host's members with its patterns, read without a claim.
func (t *twin) buildsFor(h *formattest.Host) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.onRequest = func(repoID int64, subdir string) error {
		return RunIndex(context.Background(), t, hostSource{h}, repoID, []string{subdir}, false, 0)
	}
}

// hostSource is the repository model of a Host for a build.
type hostSource struct{ h *formattest.Host }

func (s hostSource) BuildRepository(_ context.Context, id int64, subdir string) (BuildRepo, bool, error) {
	repo := s.h.Repo()
	if id != s.h.Ref().ID {
		return BuildRepo{}, false, nil
	}
	out := BuildRepo{Ref: s.h.Ref(), Serving: repo.Serving, Rules: repo.Delivery(), Admitted: true}
	if repo.Class != formats.Virtual || subdir == "" {
		return out, true, nil
	}
	out.Rules, out.Nested = nil, NestedServing(&formats.Request{Repo: repo})
	for _, m := range repo.Members() {
		id, _ := strconv.ParseInt(m.ID, 10, 64)
		ref := formats.RepoRef{ID: id, Name: m.Name, Class: m.Class, Format: formats.ID(m.Format)}
		out.Members = append(out.Members, BuildMember{Ref: ref, Serving: m.Serving, Rules: m.Delivery()})
	}
	out.KeepsPackage = func(_ context.Context, m formats.RepoRef, name string) (bool, error) {
		return !repo.AdmitsThrough(m.Name, name), nil
	}
	return out, true, nil
}

func (hostSource) CatchUp(context.Context) error { return nil }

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
