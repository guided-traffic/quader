package rpm

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/blob/object"
	"github.com/guided-traffic/quader/internal/formatdata/indexjob"
	"github.com/guided-traffic/quader/internal/formatdata/indexjob/indexjobtest"
	"github.com/guided-traffic/quader/internal/formats/rpm/build"
	"github.com/guided-traffic/quader/internal/formats/rpm/repodata"
	"github.com/guided-traffic/quader/internal/formats/rpm/rpmtest/rpmtree"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/openpgp"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repokeys"
)

// oneKey is a custody of one signing key; asked, when set, runs before it is opened, and none, when set and true, says that it is
// withdrawn.
type oneKey struct {
	secret []byte
	asked  func() error
	none   func() bool
}

func (oneKey) PublicBlock(context.Context, int64) ([]byte, [32]byte, error) {
	return nil, [32]byte{}, nil
}

func (k oneKey) Signers(context.Context, int64) ([]repokeys.SigningKey, error) {
	if k.asked != nil {
		if err := k.asked(); err != nil {
			return nil, err
		}
	}
	if k.none != nil && k.none() {
		return nil, nil
	}
	return []repokeys.SigningKey{{Secret: bytes.Clone(k.secret)}}, nil
}

func newKey(t *testing.T) oneKey { return keyMade(t, time.Now().Add(-time.Hour)) }

func keyMade(t *testing.T, created time.Time) oneKey {
	t.Helper()
	secret, _, _, err := openpgp.Generate("test", created)
	if err != nil {
		t.Fatal(err)
	}
	return oneKey{secret: secret}
}

// packagesOf are the rows of n packages with small entries, in the order of their paths, and their frames.
func packagesOf(n int) (rows []q.RpmRootFramesRow, frames []build.Frames) {
	for i := range n {
		f := build.Frames{}
		for _, b := range []*[]byte{&f.Primary, &f.Filelists, &f.Other} {
			*b = repodata.Frame(fmt.Appendf(nil, "<package pkgid=\"%064x\"/>\n", i))
		}
		frames = append(frames, f)
		rows = append(rows, q.RpmRootFramesRow{Path: fmt.Sprintf("el10/p%05d.rpm", i), PrimaryXml: f.Primary, FilelistsXml: f.Filelists, OtherXml: f.Other})
	}
	return rows, frames
}

// inPages gives rows in pages of size, by path as the statement does.
func inPages(rows []q.RpmRootFramesRow, size int) framePages {
	return func(_ context.Context, after string) ([]q.RpmRootFramesRow, error) {
		i := slices.IndexFunc(rows, func(r q.RpmRootFramesRow) bool { return r.Path > after })
		if i < 0 {
			return nil, nil
		}
		return rows[i:min(i+size, len(rows))], nil
	}
}

// rootOf reads a root of count packages from pages, with a group file.
func rootOf(count int, pages framePages) func(context.Context, int64, string, *indexjob.Spools) (rootInput, error) {
	return func(ctx context.Context, _ int64, root string, spools *indexjob.Spools) (rootInput, error) {
		after, _ := pathsOf(root)
		lists, err := writeLists(ctx, spools, count, after, pages)
		return rootInput{
			row: q.RpmRootRow{Root: root, ChangeSeq: 7}, lists: lists, now: time.Now(), found: true,
			docs: []build.Attached{{Name: repodata.NameComps, Body: []byte("<comps/>\n")}},
		}, err
	}
}

func buildOne(t *testing.T, x *Indexer) error {
	t.Helper()
	_, _, err := x.buildRoot(t.Context(), buildRepo{ref: items.RepoRef{ID: 1, Name: qname.Repo{Project: "os", Key: "rpm"}, Class: "local"}}, "el10", false)
	return err
}

// TestR_RPM_012_APublishedRoot: a build publishes, byte for byte, the files that the frames of its packages make in memory: the three lists
// read in pages, the group file and repomd.xml, and a signature. The keys are opened after the root is read, so that a change of them
// which raised the number the build read signs it. Five packages of a hundred bytes.
func TestR_RPM_012_APublishedRoot(t *testing.T) {
	rows, frames := packagesOf(5)
	port, key := indexjobtest.New(t), newKey(t)
	read := false
	key.asked = func() error {
		if !read {
			t.Error("the keys were opened before the root was read")
		}
		return nil
	}
	x := &Indexer{Store: &Store{o: Options{Keys: key}}, Publisher: func() indexjob.Port { return port }}
	x.read = func(ctx context.Context, id int64, root string, spools *indexjob.Spools) (rootInput, error) {
		read = true
		return rootOf(5, inPages(rows, 2))(ctx, id, root, spools)
	}
	if err := buildOne(t, x); err != nil {
		t.Fatal(err)
	}
	port.Empty("a publication")
	md := port.Published["el10/"+build.RepoMD]
	revision := regexp.MustCompile(`<revision>(\d+)</revision>`).FindSubmatch(md)
	if revision == nil {
		t.Fatalf("repomd.xml has no revision:\n%s", md)
	}
	at, _ := strconv.ParseInt(string(revision[1]), 10, 64)
	want, err := rpmtree.Render(frames, []build.Attached{{Name: repodata.NameComps, Body: []byte("<comps/>\n")}}, time.Unix(at, 0))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(md, want.RepoMD) {
		t.Errorf("repomd.xml is\n%s\nwant\n%s", md, want.RepoMD)
	}
	for _, f := range want.Files {
		if !bytes.Equal(port.Published["el10/"+f.Path], f.Body) {
			t.Errorf("%s has other bytes than the packages' frames make", f.Path)
		}
	}
	if len(port.Published) != len(want.Files)+2 || len(port.Published["el10/"+build.RepoMDSig]) == 0 {
		t.Errorf("%d files published, want %d, repomd.xml and its signature", len(port.Published), len(want.Files))
	}
}

// TestR_RPM_012_EveryWayOutEmptiesTheSpool: a build that fails publishes nothing and leaves nothing in the spool, whichever step failed;
// so does one whose pages do not hold the packages the lists' heads state.
func TestR_RPM_012_EveryWayOutEmptiesTheSpool(t *testing.T) {
	rows, _ := packagesOf(5)
	broken := errors.New("broken")
	key := newKey(t)
	for name, c := range map[string]struct {
		count     int
		set       func(p *indexjobtest.Port, x *Indexer, k *oneKey)
		published int
		want      string
	}{
		"the publication": {5, func(p *indexjobtest.Port, _ *Indexer, _ *oneKey) { p.Err = broken }, 1, "broken"},
		"the spool of the last list": {5, func(p *indexjobtest.Port, _ *Indexer, _ *oneKey) {
			p.SpoolErr = func(n int) error {
				if n == 3 {
					return broken
				}
				return nil
			}
		}, 0, "broken"},
		"a later page": {5, func(_ *indexjobtest.Port, x *Indexer, _ *oneKey) {
			pages := inPages(rows, 2)
			x.read = rootOf(5, func(ctx context.Context, after string) ([]q.RpmRootFramesRow, error) {
				if after == rows[3].Path {
					return nil, broken
				}
				return pages(ctx, after)
			})
		}, 0, "broken"},
		"the keys": {5, func(_ *indexjobtest.Port, _ *Indexer, k *oneKey) { k.asked = func() error { return broken } }, 0, "broken"},
		"the step before the commit": {5, func(_ *indexjobtest.Port, x *Indexer, _ *oneKey) {
			x.BeforeCommit = func(string) error { return broken }
		}, 0, "broken"},
		"fewer packages than counted": {6, nil, 0, "5 frames written to a primary file of 6 packages"},
		"more packages than counted":  {3, nil, 0, "4 frames written to a primary file of 3 packages"},
	} {
		port, k := indexjobtest.New(t), key
		x := &Indexer{Publisher: func() indexjob.Port { return port }, read: rootOf(c.count, inPages(rows, 2))}
		if c.set != nil {
			c.set(port, x, &k)
		}
		x.Store = &Store{o: Options{Keys: k}}
		if err := buildOne(t, x); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: the build says %v, want %q", name, err, c.want)
		}
		if port.Publications != c.published {
			t.Errorf("%s: %d publications, want %d", name, port.Publications, c.published)
		}
		port.Empty(name)
	}
}

// states counts the transactions that record a state.
type states struct{ n int }

func (s *states) InTx(context.Context, func(meta.Tx) error) error { s.n++; return nil }

// TestR_RPM_006_ABuildSaysThatTheStoreIsFull: of two roots whose builds fail, the second because the object store is full, the run ends with an
// error its job waits for, as the publication returned it. One root of two packages, built twice, milliseconds.
func TestR_RPM_006_ABuildSaysThatTheStoreIsFull(t *testing.T) {
	rows, _ := packagesOf(2)
	port, full := indexjobtest.New(t), blob.MapStoreError(&object.StoreError{Op: "PutObject", Kind: object.KindFull})
	port.PublishErr = func(n int) error { return []error{errors.New("the rows are gone"), full}[n-1] }
	x := &Indexer{Store: &Store{o: Options{Keys: newKey(t), DB: &states{}}}, Publisher: func() indexjob.Port { return port }, read: rootOf(2, inPages(rows, 2))}
	repo := buildRepo{ref: items.RepoRef{ID: 1, Name: qname.Repo{Project: "os", Key: "rpm"}, Class: "local"}}
	_, err := x.buildRoots(t.Context(), repo, []q.RpmDueRootsRow{{Root: "el10", ChangeSeq: 7}, {Root: "el10", ChangeSeq: 7}}, false)
	if w := indexKind.Spec().Waits(err); w.Reason != indexjob.ReasonStoreFull || reasonOf(full) != indexjob.ReasonStoreFull {
		t.Errorf("the run ends with %v, for which the job waits %+v", err, w)
	}
}

// TestR_RPM_006_AKeyWithdrawnDuringABuildSignsNothing: a root whose key is withdrawn while it is read ends as one without a key: nothing
// is published, the state is recorded, and no error has the job retried.
func TestR_RPM_006_AKeyWithdrawnDuringABuildSignsNothing(t *testing.T) {
	rows, _ := packagesOf(2)
	port, db, key := indexjobtest.New(t), &states{}, newKey(t)
	key.none = func() bool { return port.Spools > 0 }
	x := &Indexer{Store: &Store{o: Options{Keys: key, DB: db}}, Publisher: func() indexjob.Port { return port }, read: rootOf(2, inPages(rows, 2))}
	repo := buildRepo{ref: items.RepoRef{ID: 1, Name: qname.Repo{Project: "os", Key: "rpm"}, Class: "local"}}
	_, _, err := x.buildRoot(t.Context(), repo, "el10", false)
	if reason := reasonOf(err); err == nil || reason != indexjob.ReasonNoSigningKey {
		t.Errorf("the root's build says %v, reason %q, want %q", err, reason, indexjob.ReasonNoSigningKey)
	}
	port = indexjobtest.New(t)
	published, err := x.buildRoots(t.Context(), repo, []q.RpmDueRootsRow{{Root: "el10", ChangeSeq: 7}}, false)
	if published || err != nil || db.n != 1 || port.Publications != 0 || port.Spools == 0 {
		t.Errorf("the build ends with %v, published %v, %d states recorded, %d publications, %d files spooled; want no error and one state",
			err, published, db.n, port.Publications, port.Spools)
	}
	port.Empty("a build without a key")
}

// TestR_RPM_006_AKeyWithdrawnWhileABuildWaitsSignsNothing: a build waits for the clock when its key was made a moment ago, and opens the keys
// again after the wait, a local repository's as a virtual one's. The clock is the test's.
func TestR_RPM_006_AKeyWithdrawnWhileABuildWaitsSignsNothing(t *testing.T) {
	rows, _ := packagesOf(2)
	for _, class := range []string{"local", "virtual"} {
		port, key, waited, now := indexjobtest.New(t), keyMade(t, time.Now()), false, time.Now()
		key.none = func() bool { return waited }
		vb, _ := virtualOf(repodata.DefaultLimits(), memberFiles{})
		x := vb.x
		x.Store, x.Publisher = &Store{o: Options{Keys: key}}, func() indexjob.Port { return port }
		x.clock = func(context.Context) (time.Time, error) { return now, nil }
		x.Sleep = func(_ context.Context, d time.Duration) error { waited, now = true, now.Add(d); return nil }
		var err error
		if class == "local" {
			x.read = rootOf(2, inPages(rows, 2))
			err = buildOne(t, x)
		} else {
			x.read = func(context.Context, int64, string, *indexjob.Spools) (rootInput, error) {
				return rootInput{row: q.RpmRootRow{ChangeSeq: 7}, now: now, found: true}, nil
			}
			_, err = vb.root(t.Context(), buildRepo{ref: vb.vr.Ref}, q.RpmDueRootsRow{ChangeSeq: 7}, false)
		}
		if !waited || !errors.Is(err, errNoSigningKey) || port.Publications != 0 {
			t.Errorf("%s: waited %v, %d publications, the build says %v", class, waited, port.Publications, err)
		}
		port.Empty("a wait after which no key is left")
	}
}

// TestR_RPM_021_AKeyWithdrawnDuringAMergeSignsNothing: a virtual repository's key is opened once a root's members are merged, so one withdrawn
// while the merge writes signs no generation, and a root of a repository without a key reads none of its members. The record of a root
// names the keys that sign it. A root no member holds, whose lists are empty; milliseconds.
func TestR_RPM_021_AKeyWithdrawnDuringAMergeSignsNothing(t *testing.T) {
	port, key := indexjobtest.New(t), newKey(t)
	key.none = func() bool { return port.Spools > 0 }
	vb, _ := virtualOf(repodata.DefaultLimits(), memberFiles{})
	read := false
	vb.x.Store, vb.x.Publisher = &Store{o: Options{Keys: key}}, func() indexjob.Port { return port }
	vb.x.read = func(context.Context, int64, string, *indexjob.Spools) (rootInput, error) {
		read = true
		return rootInput{row: q.RpmRootRow{ChangeSeq: 7}, now: time.Now(), found: true}, nil
	}
	repo, root := buildRepo{ref: vb.vr.Ref}, q.RpmDueRootsRow{ChangeSeq: 7}
	if _, err := vb.root(t.Context(), repo, root, false); !errors.Is(err, errNoSigningKey) || port.Publications != 0 || port.Spools == 0 {
		t.Errorf("a key withdrawn during the merge: the root's build says %v, %d publications, %d files spooled", err, port.Publications, port.Spools)
	}
	port.Empty("a merge without a key")

	read = false
	if _, err := vb.root(t.Context(), repo, root, false); !errors.Is(err, errNoSigningKey) || read {
		t.Errorf("a repository without a key: the root's build says %v, the root was read: %v", err, read)
	}
	if a, b := vb.recorded("", "merges", []string{"A"}), vb.recorded("", "merges", []string{"B"}); a == b || len(a) != inputsPart {
		t.Errorf("the records of two keys are %q and %q, want two different ones of %d characters", a, b, inputsPart)
	}
}

// TestR_RPM_012_ABuildHoldsNoList: what a build holds does not grow with the root: 5,000 packages, lists of 10 MiB each, need no more than
// a tenth of them, at every page and at the publication. One frame of 2 KiB, written once per package.
func TestR_RPM_012_ABuildHoldsNoList(t *testing.T) {
	frame := bytes.Repeat([]byte{7}, 2<<10)
	key := newKey(t)
	held := func(packages int) int64 {
		port := indexjobtest.New(t)
		port.Discard = true
		peak, read := indexjobtest.NewPeak(), 0
		x := &Indexer{
			Store: &Store{o: Options{Keys: key}}, Publisher: func() indexjob.Port { return port },
			BeforeCommit: func(string) error { peak.Sample(); return nil },
			read: rootOf(packages, func(context.Context, string) ([]q.RpmRootFramesRow, error) {
				peak.Sample()
				page := make([]q.RpmRootFramesRow, 0, 500)
				for ; read < packages && len(page) < cap(page); read++ {
					page = append(page, q.RpmRootFramesRow{Path: "p", PrimaryXml: frame, FilelistsXml: frame, OtherXml: frame})
				}
				return page, nil
			}),
		}
		if err := buildOne(t, x); err != nil {
			t.Fatal(err)
		}
		return peak.Bytes()
	}
	small, large := held(500), held(5000)
	t.Logf("held at 500 packages: %d KiB, at 5,000: %d KiB", small>>10, large>>10)
	if large-small > 2<<20 {
		t.Errorf("a build of 5,000 packages holds %d bytes more than one of 500", large-small)
	}
}

// TestR_RPM_012_ARootThatFindsNoRoomIsReadAnewAfterTheWait: a build whose lists find no temporary room waits 15 and 30 seconds, reads the
// root anew each time and publishes what it read last. Unit tier, two packages of a hundred bytes, a sleep that only counts.
func TestR_RPM_012_ARootThatFindsNoRoomIsReadAnewAfterTheWait(t *testing.T) {
	rows, _ := packagesOf(2)
	port := indexjobtest.New(t)
	port.SpoolErr = func(n int) error {
		if n <= 2 {
			return fmt.Errorf("the lists: %w", blob.ErrSpoolFull)
		}
		return nil
	}
	reads, waits := 0, []time.Duration(nil)
	x := &Indexer{
		Store: &Store{o: Options{Keys: newKey(t)}}, Publisher: func() indexjob.Port { return port },
		Sleep: func(_ context.Context, d time.Duration) error {
			if d >= 15*time.Second { // a shorter one is the wait for the repomd.xml's second
				waits = append(waits, d)
			}
			return nil
		},
	}
	x.read = func(ctx context.Context, id int64, root string, spools *indexjob.Spools) (rootInput, error) {
		reads++
		return rootOf(2, inPages(rows, 2))(ctx, id, root, spools)
	}
	repo := buildRepo{ref: items.RepoRef{ID: 1, Name: qname.Repo{Project: "os", Key: "rpm"}, Class: "local"}}
	published, err := x.buildRoots(t.Context(), repo, []q.RpmDueRootsRow{{Root: "el10", ChangeSeq: 7}}, false)
	if err != nil || !published || port.Publications != 1 || reads != 3 || !slices.Equal(waits, []time.Duration{15 * time.Second, 30 * time.Second}) {
		t.Errorf("published %v, %v: %d publications, %d reads, the waits %v", published, err, port.Publications, reads, waits)
	}
	port.Empty("a publication after two waits")
}
