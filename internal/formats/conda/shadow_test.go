package conda

import (
	"bytes"
	"context"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conda/condapkg"
	"github.com/guided-traffic/quader/internal/formats/conda/repodata"
	"github.com/guided-traffic/quader/internal/formats/conda/rows"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/repository"
)

// portHost is the Host the shadowing check hands a NameServer: the data ports, the reading cache and nothing else.
type portHost struct {
	formats.Host
	st       Store
	readings formattest.Readings
}

func (h *portHost) FormatData(formats.ID) any      { return h.st }
func (h *portHost) Readings() formats.ReadingCache { return &h.readings }

// shardIndexOf is a subdir's shard index that lists names.
func shardIndexOf(t *testing.T, subdir string, names ...string) []byte {
	t.Helper()
	shards := map[string][32]byte{}
	for i, n := range names {
		shards[n] = [32]byte{byte(i + 1)}
	}
	ix, err := repodata.WriteShardIndex(repodata.ShardIndex{Info: repodata.IndexInfo{Subdir: subdir}, Shards: shards})
	if err != nil {
		t.Fatal(err)
	}
	return ix
}

// TestR_CONDA_016_TheShadowingCheckReadsTheStoredIndexes: a remote serves a name its stored shard index lists, one a subdir's classic index
// lists where the remote stores no shard index of that subdir, and one it holds a version of; it does not serve a name none of them names,
// nor one only a subdir's classic index lists beside that subdir's shard index, and a question that names no path is never open
// (R-CONDA-016, Q-CONDA-49). Indexes of a few hundred bytes.
func TestR_CONDA_016_TheShadowingCheckReadsTheStoredIndexes(t *testing.T) {
	const repo = int64(7)
	tw := newTwin()
	classic := func(subdir string, files ...string) []byte {
		var b bytes.Buffer
		w := repodata.NewWriter(&b, subdir)
		for _, f := range files {
			if err := w.Add(condapkg.Conda, f, []byte(`{"name":"x"}`)); err != nil {
				t.Fatal(err)
			}
		}
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
		z, err := repodata.Compress(b.Bytes())
		if err != nil {
			t.Fatal(err)
		}
		return z
	}
	tw.storeDocument(repo, "noarch/"+FileShardIndex, shardIndexOf(t, noarch, "acme-sharded"))
	tw.storeDocument(repo, "noarch/"+FileRepodataZst, classic(noarch, "acme-classic-only-1.0-0.conda"))
	tw.storeDocument(repo, "linux-64/"+FileRepodataZst, classic("linux-64", "acme-tool-2.0-h0_0.conda"))
	if err := tw.PutRecord(context.Background(), nil, rows.Record{
		ItemID: 1, RepoID: repo, Subdir: noarch, File: "acme-held-1.0-0.conda", Name: "acme-held", Version: "1.0", Build: "0",
		State: rows.StateLive,
	}); err != nil {
		t.Fatal(err)
	}
	tw.order = append(tw.order, 1)
	h := &portHost{st: tw}
	for _, c := range []struct {
		name   string
		served bool
	}{
		{"acme-sharded", true}, {"acme-tool", true}, {"acme-held", true}, {"acme-classic-only", false}, {"acme-none", false},
	} {
		served, known, err := formattest.NameFacts(remoteAdapter{}.ServesName(context.Background(), h, formats.NameQuery{
			Remote: formats.RepoRef{ID: repo}, Name: c.name,
		}))
		if err != nil || !known || served != c.served {
			t.Errorf("%s: served %v, known %v, %v; want served %v and known", c.name, served, known, err, c.served)
		}
	}
	served, known, err := formattest.NameFacts(remoteAdapter{}.ServesName(context.Background(), h, formats.NameQuery{
		Remote: formats.RepoRef{ID: repo + 1}, Name: "acme-sharded",
	}))
	if err != nil || !known || served {
		t.Errorf("a remote that stores no index: served %v, known %v, %v; want known and not served", served, known, err)
	}
}

// indexSet are the indexes of a subdir in the order they are asked.
func indexSet(subdir string) []formats.Path {
	return []formats.Path{{Path: subdir + "/" + FileShardIndex}, {Path: subdir + "/" + FileRepodataZst}, {Path: subdir + "/" + FileRepodata}}
}

// unreadOf are the indexes of the sets of which the remote stores none.
func unreadOf(sets []formats.IndexSet, err error) ([][]formats.Path, error) {
	var out [][]formats.Path
	for _, s := range sets {
		if s.Stored == "" {
			out = append(out, s.Paths)
		}
	}
	return out, err
}

// TestR_CONDA_016_AFirstPublishHasEverySubdirRead: whichever subdir an upload goes to, the shadowing check leaves its name open until the
// remote stores an index of the upload's subdir, of noarch and of the eleven platforms, and names the indexes of those it
// lacks; a stored index of any subdir that lists the name serves it at once. An offline remote and a question without a path name none
// and are settled; a path that is no package file's names none and is not (R-CONDA-016, R-REPO-048). A stored shard index is read once for
// all checks. Milliseconds, indexes of under a kilobyte.
func TestR_CONDA_016_AFirstPublishHasEverySubdirRead(t *testing.T) {
	const repo, upload = int64(7), "linux-64/mine-1.0-0.conda"
	storing := func(subdirs ...string) *portHost {
		tw := newTwin()
		for _, sd := range subdirs {
			tw.storeDocument(repo, sd+"/"+FileShardIndex, shardIndexOf(t, sd, "acme-"+sd))
		}
		return &portHost{st: tw}
	}
	all := []string{
		noarch, "linux-64", "linux-aarch64", "linux-ppc64le", "osx-64", "osx-arm64", "win-64",
		"linux-s390x", "linux-riscv64", "linux-armv7l", "win-32", "win-arm64",
	}
	for what, c := range map[string]struct {
		h             *portHost
		q             formats.NameQuery
		unread        []string
		served, known bool
	}{
		"an upload to a platform": {
			storing(),
			formats.NameQuery{Path: upload},
			append([]string{"linux-64"}, without(all, "linux-64")...),
			false, false,
		},
		"an upload to noarch": {storing(), formats.NameQuery{Path: "noarch/mine-1.0-0.tar.bz2"}, all, false, false},
		"an upload to a subdir outside the list": {
			storing(), formats.NameQuery{Path: "freebsd-64/mine-1.0-0.conda"}, append([]string{"freebsd-64"}, all...), false, false,
		},
		"two subdirs stored": {
			storing(noarch, "linux-64"),
			formats.NameQuery{Path: upload},
			without(without(all, noarch), "linux-64"),
			false, false,
		},
		"every subdir stored":                   {storing(all...), formats.NameQuery{Path: upload}, nil, false, true},
		"a name another subdir lists":           {storing("win-arm64"), formats.NameQuery{Name: "acme-win-arm64", Path: upload}, append([]string{"linux-64"}, without(without(all, "win-arm64"), "linux-64")...), true, true},
		"a remote that is offline":              {storing(), formats.NameQuery{Path: upload, Offline: true}, nil, false, true},
		"a name an offline remote's index has":  {storing(noarch), formats.NameQuery{Name: "acme-noarch", Path: upload, Offline: true}, nil, true, true},
		"a configuration change, of no path":    {storing(), formats.NameQuery{}, nil, false, true},
		"a path of an index":                    {storing(), formats.NameQuery{Path: "linux-64/" + FileRepodata}, nil, false, false},
		"a path below what is no subdir's name": {storing(), formats.NameQuery{Path: "elsewhere/mine-1.0-0.conda"}, nil, false, false},
	} {
		c.q.Remote = formats.RepoRef{ID: repo}
		if c.q.Name == "" {
			c.q.Name = "mine"
		}
		served, known, err := formattest.NameFacts(remoteAdapter{}.ServesName(t.Context(), c.h, c.q))
		if err != nil || served != c.served || known != c.known {
			t.Errorf("%s: served %v, known %v, %v; want %v, %v", what, served, known, err, c.served, c.known)
		}
		var want [][]formats.Path
		for _, sd := range c.unread {
			want = append(want, indexSet(sd))
		}
		got, err := unreadOf(remoteAdapter{}.NameIndexes(t.Context(), c.h, c.q))
		if err != nil || !slices.EqualFunc(got, want, slices.Equal[[]formats.Path]) {
			t.Errorf("%s: the unread index sets %v, %v; want %v", what, got, err, want)
		}
	}

	h := storing(all...)
	a, err := remoteAdapter{}.ServesName(t.Context(), h, formats.NameQuery{Remote: formats.RepoRef{ID: repo}, Name: "mine", Path: upload})
	if len(a.Rests) != len(all) || err != nil || a.Rests[0].Path != "linux-64/"+FileShardIndex {
		t.Errorf("the answer rests on %v, %v; want the stored index of every subdir, the upload's first", a.Rests, err)
	}
	for range 2 {
		if _, _, err := formattest.NameFacts((remoteAdapter{}).ServesName(t.Context(), h, formats.NameQuery{Remote: formats.RepoRef{ID: repo}, Name: "mine", Path: upload})); err != nil {
			t.Fatal(err)
		}
	}
	if n, _ := h.readings.Held(readingShardIndex); n != len(all) {
		t.Errorf("%d readings of %d stored shard indexes are kept, want one of each", n, len(all))
	}
	for _, file := range []string{FileRepodataZst, FileRepodata} {
		h := storing()
		h.st.(*twin).storeDocument(repo, "linux-64/"+file, nil)
		got, err := unreadOf(remoteAdapter{}.NameIndexes(t.Context(), h, formats.NameQuery{Remote: formats.RepoRef{ID: repo}, Name: "mine", Path: upload}))
		if err != nil || len(got) != len(all)-1 || slices.Equal(got[0], indexSet("linux-64")) {
			t.Errorf("with the %s of linux-64 stored: %v, %v; want the other subdirs of the list", file, got, err)
		}
	}
}

func without(subdirs []string, one string) []string {
	return slices.DeleteFunc(slices.Clone(subdirs), func(sd string) bool { return sd == one })
}

// failingStore is the data port of which one read fails; body, where it is set, is what every opened document reads.
type failingStore struct {
	*twin
	versions, indexes, open error
	body                    io.Reader
}

func (s failingStore) StoredVersions(ctx context.Context, repoID int64, name string, limit int) ([]string, error) {
	if s.versions != nil {
		return nil, s.versions
	}
	return s.twin.StoredVersions(ctx, repoID, name, limit)
}

func (s failingStore) RemoteIndexes(ctx context.Context, repoID int64) ([]rows.StoredDocument, error) {
	if s.indexes != nil {
		return nil, s.indexes
	}
	return s.twin.RemoteIndexes(ctx, repoID)
}

func (s failingStore) OpenDocument(ctx context.Context, d rows.StoredDocument) (io.ReadCloser, error) {
	if s.open != nil {
		return nil, s.open
	}
	if s.body != nil {
		return io.NopCloser(s.body), nil
	}
	return s.twin.OpenDocument(ctx, d)
}

// TestR_CONDA_016_AReadThatFailsLeavesTheNameOpen: a read of the shadowing check that fails is the check's error and settles nothing, also
// for a remote that is offline (R-CONDA-016, R-REPO-048). Milliseconds, one index of under a kilobyte.
func TestR_CONDA_016_AReadThatFailsLeavesTheNameOpen(t *testing.T) {
	const repo = int64(7)
	tw := newTwin()
	tw.storeDocument(repo, "noarch/"+FileShardIndex, shardIndexOf(t, noarch, "acme-lib"))
	failed := errors.New("the rows do not read")
	for what, st := range map[string]failingStore{
		"the stored versions": {twin: tw, versions: failed}, "the stored indexes": {twin: tw, indexes: failed}, "an index's bytes": {twin: tw, open: failed},
	} {
		for _, offline := range []bool{false, true} {
			served, known, err := formattest.NameFacts(remoteAdapter{}.ServesName(t.Context(), &portHost{st: st}, formats.NameQuery{
				Remote: formats.RepoRef{ID: repo}, Name: "acme-lib", Path: "linux-64/acme-lib-1.0-0.conda", Offline: offline,
			}))
			if !errors.Is(err, failed) || served || known {
				t.Errorf("%s, offline %v: served %v, known %v, %v; want the error and nothing settled", what, offline, served, known, err)
			}
		}
	}
}

// TestR_CONDA_016_ALostIndexIsAskedOfTheUpstreamAgain: where the bytes of the index the check reads of a subdir are lost and no other subdir
// has the name, the name is open without an error and the subdir's indexes are named, for the remote to fetch; no other stored index of the
// subdir is read in its place. Once it is stored again it answers. An offline remote, a question without a path and an index that does not
// read though it is not lost answer the read's error (R-CONDA-016, R-REPO-048). Milliseconds, indexes of under a kilobyte.
func TestR_CONDA_016_ALostIndexIsAskedOfTheUpstreamAgain(t *testing.T) {
	const repo, upload = int64(7), "linux-64/mine-1.0-0.conda"
	lostShards := noarch + "/" + FileShardIndex
	for what, c := range map[string]struct {
		lost          string // the path of the lost index
		beside        string // a stored index beside the shard index of every platform of checkedPlatforms
		q             formats.NameQuery
		unread        string // the subdir whose indexes are named
		served, fails bool
	}{
		"a subdir's shard index":                     {lost: lostShards, q: formats.NameQuery{Path: upload}, unread: noarch},
		"beside the subdir's classic index":          {lost: lostShards, beside: noarch + "/" + FileRepodata, q: formats.NameQuery{Path: upload}, unread: noarch},
		"of a subdir no upload has to have read":     {lost: "freebsd-64/" + FileRepodata, beside: "freebsd-64/" + FileRepodata, q: formats.NameQuery{Path: upload}, unread: "freebsd-64"},
		"the classic index beside a shard index":     {lost: noarch + "/" + FileRepodata, beside: noarch + "/" + FileRepodata, q: formats.NameQuery{Path: upload}},
		"a name another subdir has":                  {lost: lostShards, q: formats.NameQuery{Name: "acme-win-64", Path: upload}, unread: noarch, served: true},
		"a remote that is offline":                   {lost: lostShards, q: formats.NameQuery{Path: upload, Offline: true}, fails: true},
		"a configuration change, of no path":         {lost: lostShards, fails: true},
		"a path that is no package file's":           {lost: lostShards, q: formats.NameQuery{Path: "linux-64/" + FileRepodata}, fails: true},
		"an index that does not read and is no loss": {beside: "freebsd-64/" + FileRepodata + ".zst", q: formats.NameQuery{Path: upload}, fails: true},
	} {
		t.Run(what, func(t *testing.T) {
			tw := newTwin()
			for _, sd := range checkedPlatforms() {
				tw.storeDocument(repo, sd+"/"+FileShardIndex, shardIndexOf(t, sd, "acme-"+sd))
			}
			if c.beside != "" {
				tw.storeDocument(repo, c.beside, []byte(`{"packages":{},"packages.conda":{}}`))
			}
			tw.lose(repo, c.lost, true)
			h := &portHost{st: tw}
			c.q.Remote = formats.RepoRef{ID: repo}
			if c.q.Name == "" {
				c.q.Name = "mine"
			}
			var want [][]formats.Path
			if c.unread != "" {
				want = [][]formats.Path{indexSet(c.unread)}
			}
			served, known, err := formattest.NameFacts(remoteAdapter{}.ServesName(t.Context(), h, c.q))
			if served != c.served || known != (c.served || want == nil && !c.fails) || (err != nil) != c.fails {
				t.Errorf("served %v, known %v, %v; want served %v, an error %v", served, known, err, c.served, c.fails)
			}
			if got, err := unreadOf((remoteAdapter{}).NameIndexes(t.Context(), h, c.q)); err != nil || !slices.EqualFunc(got, want, slices.Equal[[]formats.Path]) {
				t.Errorf("the unread index sets %v, %v; want %v", got, err, want)
			}
			if c.unread == "" || c.served {
				return
			}
			tw.lose(repo, c.lost, false)
			if served, known, err := formattest.NameFacts((remoteAdapter{}).ServesName(t.Context(), h, c.q)); served || !known || err != nil {
				t.Errorf("stored again: served %v, known %v, %v; want not served and known", served, known, err)
			}
			if got, err := unreadOf((remoteAdapter{}).NameIndexes(t.Context(), h, c.q)); err != nil || len(got) != 0 {
				t.Errorf("stored again: the unread index sets %v, %v; want none", got, err)
			}
		})
	}
}

// changingStore is a store whose second reading of the stored indexes finds what another request stored meanwhile.
type changingStore struct {
	*twin
	meanwhile func()
	reads     int
}

func (s *changingStore) RemoteIndexes(ctx context.Context, repoID int64) ([]rows.StoredDocument, error) {
	if s.reads++; s.reads == 2 {
		s.meanwhile()
	}
	return s.twin.RemoteIndexes(ctx, repoID)
}

// TestR_CONDA_016_AnIndexStoredWhileALostOneIsReadSettlesNothing: where another request stores the better index of a subdir while the check
// finds that subdir's stored index lost, the name stays open, since no index of the subdir was read; the next question reads the new one.
// Milliseconds, indexes of under a kilobyte.
func TestR_CONDA_016_AnIndexStoredWhileALostOneIsReadSettlesNothing(t *testing.T) {
	const repo = int64(7)
	tw := newTwin()
	for _, sd := range checkedPlatforms() {
		if sd != noarch {
			tw.storeDocument(repo, sd+"/"+FileShardIndex, shardIndexOf(t, sd, "acme-"+sd))
		}
	}
	tw.storeDocument(repo, noarch+"/"+FileRepodata, []byte(`{"packages":{},"packages.conda":{}}`))
	tw.lose(repo, noarch+"/"+FileRepodata, true)
	h := &portHost{st: &changingStore{twin: tw, meanwhile: func() { tw.storeDocument(repo, noarch+"/"+FileShardIndex, shardIndexOf(t, noarch, "mine")) }}}
	q := formats.NameQuery{Remote: formats.RepoRef{ID: repo}, Name: "mine", Path: "linux-64/mine-1.0-0.conda"}
	if served, known, err := formattest.NameFacts((remoteAdapter{}).ServesName(t.Context(), h, q)); served || known {
		t.Errorf("served %v, known %v, %v; want the name open, as the new index was not read", served, known, err)
	}
	if served, known, err := formattest.NameFacts((remoteAdapter{}).ServesName(t.Context(), h, q)); !served || !known || err != nil {
		t.Errorf("the next question: served %v, known %v, %v; want served", served, known, err)
	}
}

// TestR_CONDA_016_AFailedReadOfAStoredIndexIsTheChecksOwn: an error of opening or reading a stored index in the shadowing check is marked as
// that check's own, so a request that waited for the same reading reads for itself; an index that does not parse is the bytes' and answers
// everyone. Each leaves the name open (R-CONDA-016, Q-ARCH-1360). Milliseconds, indexes of under a kilobyte.
func TestR_CONDA_016_AFailedReadOfAStoredIndexIsTheChecksOwn(t *testing.T) {
	const repo = int64(7)
	storing := func(file string, doc []byte) *twin {
		tw := newTwin()
		tw.storeDocument(repo, "noarch/"+file, doc)
		return tw
	}
	shards := storing(FileShardIndex, shardIndexOf(t, noarch, "acme-lib"))
	plain, packed := storing(FileRepodata, classicIndexOf(`"acme-lib-1.0-0.conda":{}`)), storing(FileRepodataZst, nil)
	failed := errors.New("the object does not read")
	fails := iotest.ErrReader(failed)
	for what, c := range map[string]struct {
		st    failingStore
		cause error
		own   bool
	}{
		"the open of a shard index":           {failingStore{twin: shards, open: failed}, failed, true},
		"the read of a shard index":           {failingStore{twin: shards, body: fails}, failed, true},
		"the parse of a shard index":          {failingStore{twin: storing(FileShardIndex, []byte("no index"))}, nil, false},
		"the open of a classic index":         {failingStore{twin: plain, open: failed}, failed, true},
		"the read of a classic index":         {failingStore{twin: plain, body: fails}, failed, true},
		"a read that breaks inside a record":  {failingStore{twin: plain, body: io.MultiReader(strings.NewReader(`{"packages":{"a`), fails)}, failed, true},
		"a refusal of the store's own":        {failingStore{twin: plain, body: iotest.ErrReader(untrusted.Refused("not the document's"))}, nil, true},
		"the read of a packed classic index":  {failingStore{twin: packed, body: fails}, failed, true},
		"the parse of a classic index":        {failingStore{twin: storing(FileRepodata, []byte("no index"))}, nil, false},
		"the parse of a packed classic index": {failingStore{twin: storing(FileRepodataZst, []byte("no index"))}, nil, false},
	} {
		h := &portHost{st: c.st}
		served, known, err := formattest.NameFacts(remoteAdapter{}.ServesName(t.Context(), h, formats.NameQuery{
			Remote: formats.RepoRef{ID: repo}, Name: "acme-lib",
		}))
		if err == nil || served || known || (c.cause != nil && !errors.Is(err, c.cause)) {
			t.Errorf("%s: served %v, known %v, %v; want the error and nothing settled", what, served, known, err)
		}
		if errs.IsOwn(err) != c.own {
			t.Errorf("%s: %v is the check's own: %v, want %v", what, err, !c.own, c.own)
		}
		if n, _ := h.readings.Held(readingClassicNames); c.own && n != 0 {
			t.Errorf("%s: a reading is kept of a document that was not read", what)
		}
	}
}

// TestR_CONDA_016_TheCheckAndAClientShareAReading: a client's read of a remote's shard index and the shadowing check's keep one reading of
// it, whichever comes first (R-CONDA-016, R-CONDA-012). Milliseconds, one index of under a kilobyte.
func TestR_CONDA_016_TheCheckAndAClientShareAReading(t *testing.T) {
	const repo = int64(7)
	doc := shardIndexOf(t, noarch, "acme-lib")
	for _, checkFirst := range []bool{true, false} {
		tw := newTwin()
		tw.storeDocument(repo, "noarch/"+FileShardIndex, doc)
		h := &portHost{
			Host: &classicHost{MemRemote: &formattest.MemRemote{Docs: map[string][]byte{"noarch/" + FileShardIndex: doc}, NegativeMisses: true}},
			st:   tw,
		}
		reads := []func() (bool, error){
			func() (bool, error) {
				served, _, err := formattest.NameFacts(remoteAdapter{}.ServesName(t.Context(), h, formats.NameQuery{Remote: formats.RepoRef{ID: repo}, Name: "acme-lib"}))
				return served, err
			},
			func() (bool, error) {
				_, found, err := New().storedIndex(t.Context(), &formats.Request{Host: h, Repo: &repository.Repository{ID: "7"}}, noarch)
				return found, err
			},
		}
		if !checkFirst {
			slices.Reverse(reads)
		}
		for i, read := range reads {
			if found, err := read(); err != nil || !found {
				t.Fatalf("the check first %v, read %d: found %v, %v", checkFirst, i+1, found, err)
			}
		}
		if n, _ := h.readings.Held(readingShardIndex); n != 1 {
			t.Errorf("the check first %v: %d readings of the one index are kept, want 1", checkFirst, n)
		}
	}
}
