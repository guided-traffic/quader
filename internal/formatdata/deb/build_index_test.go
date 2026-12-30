package deb

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ulikunitz/xz"

	"github.com/guided-traffic/quader/internal/formatdata/indexjob"
	"github.com/guided-traffic/quader/internal/formatdata/indexjob/indexjobtest"
	"github.com/guided-traffic/quader/internal/formats/deb/index"
	"github.com/guided-traffic/quader/internal/formats/deb/rows"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/openpgp"
	"github.com/guided-traffic/quader/internal/repokeys"
)

// fileOf is a file of a suite with its paragraph; the Description is text.
func fileOf(id int64, comp, arch, pkg, ver, text string) (rows.IndexKey, rows.IndexEntry) {
	e := rows.IndexEntry{
		Architecture: arch, Package: pkg, Version: ver, Control: "Package: " + pkg + "\nVersion: " + ver + "\nArchitecture: " + arch + "\nDescription: " + text + "\n",
		Filename: "pool/" + pkg[:1] + "/" + pkg + "/" + pkg + "_" + ver + "_" + arch + ".deb", Size: 1234, MD5: strings.Repeat("a", 32), SHA256: strings.Repeat("b", 64),
	}
	return rows.IndexKey{ItemID: id, Component: comp, Architecture: arch, Package: pkg, Version: ver, Filename: e.Filename, Bytes: int64(len(e.Control)) + 200}, e
}

// suiteOfSix is a suite with one file of all in main, four of main and one of contrib, and the reader of their paragraphs.
func suiteOfSix() (rows.BuildSuite, map[int64]rows.IndexEntry) {
	bs := rows.BuildSuite{Suite: rows.Suite{RepoID: 1, Suite: "stable", ChangeSeq: 6}, Now: time.Now()}
	entries := map[int64]rows.IndexEntry{}
	for i, f := range [][4]string{
		{"main", "amd64", "zlib", "1.0"},
		{"main", "amd64", "hello", "2.10-3"},
		{"main", "amd64", "hello", "2.9-1"},
		{"main", "all", "docs", "1.0"},
		{"main", "arm64", "hello", "2.9-1"},
		{"contrib", "arm64", "extra", "1.0"},
	} {
		k, e := fileOf(int64(i+1), f[0], f[1], f[2], f[3], "x\n long\n .\n text")
		bs.Keys, entries[k.ItemID] = append(bs.Keys, k), e
	}
	return bs, entries
}

func readerOf(entries map[int64]rows.IndexEntry) entrySource {
	return func(context.Context, []int64) (map[int64]rows.IndexEntry, error) { return entries, nil }
}

// oneKey is a custody of one signing key; none, when set and true, says that it is withdrawn.
type oneKey struct {
	secret, public []byte
	fingerprint    string
	none           func() bool
}

func (oneKey) PublicBlock(context.Context, int64) ([]byte, [32]byte, error) {
	return nil, [32]byte{}, nil
}

func (k oneKey) Signers(context.Context, int64) ([]repokeys.SigningKey, error) {
	if k.none != nil && k.none() {
		return nil, nil
	}
	return []repokeys.SigningKey{{Key: repokeys.Key{Fingerprint: k.fingerprint}, Secret: bytes.Clone(k.secret)}}, nil
}

func newKey(t *testing.T) oneKey { return keyMade(t, time.Now().Add(-time.Hour)) }

func keyMade(t *testing.T, created time.Time) oneKey {
	t.Helper()
	secret, public, fp, err := openpgp.Generate("test", created)
	if err != nil {
		t.Fatal(err)
	}
	return oneKey{secret: secret, public: public, fingerprint: fp}
}

// indexerOf is an indexer on the keys and the database of o, whose clock is the test's.
func indexerOf(o Options) *Indexer {
	g := &group{o: o}
	return &Indexer{
		Store: &Store{o: o, keysStore: keysStore{g}, buildStore: buildStore{g}},
		clock: func(context.Context) (time.Time, error) { return time.Now(), nil },
	}
}

func testRepo() IndexRepo {
	return IndexRepo{Project: "web", Key: "deb-local", Settings: index.Settings{Origin: "quader", Label: "deb-local", Architectures: []string{"amd64"}, XZ: true}}
}

// TestR_DEB_011_APublishedSuite: a build publishes, per component and architecture and for binary-all, both variants under their path and
// their by-hash path; the Release lists each with its size and digests, and the uncompressed Packages with those of its text, which are
// fixed here for these six files.
func TestR_DEB_011_APublishedSuite(t *testing.T) {
	bs, entries := suiteOfSix()
	port := indexjobtest.New(t)
	if _, err := indexerOf(Options{Keys: newKey(t)}).publishSuite(context.Background(), port, testRepo(), bs, readerOf(entries), false); err != nil {
		t.Fatal(err)
	}
	port.Empty("a publication")
	const dir = "dists/stable/"
	release := string(port.Published[dir+"Release"])
	for _, want := range []string{"Architectures: amd64 arm64\n", "Components: contrib main\n", "Description: web/deb-local stable\n"} {
		if !strings.Contains(release, want) {
			t.Errorf("the Release has no %q:\n%s", want, release)
		}
	}
	empty := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	files := 3 // Release, InRelease, Release.gpg
	for base, sum := range map[string]string{
		"contrib/binary-all/Packages":   empty,
		"contrib/binary-amd64/Packages": empty,
		"contrib/binary-arm64/Packages": "8885b35c6cdc6785e61c152ba737b49c87e1433fd1691fb8776203f7281f8dc1",
		"main/binary-all/Packages":      "3cd3e5dece2cd2cf7310240ce27cf92dc98948491943ee8d57a22cb2b74bf3dc",
		"main/binary-amd64/Packages":    "eaacc874a55227ada2835075ca0a4d46a835983d77c8821cc65c96ce70096dfa",
		"main/binary-arm64/Packages":    "a1b42a4f5a228c9c94dfbd5838f22696609cab3bd3a5c284dd8ac24dfeca3d0b",
	} {
		for _, suffix := range []string{".gz", ".xz"} {
			body := port.Published[dir+base+suffix]
			plain := unpacked(t, suffix, body)
			if got := digest(plain); got != sum {
				t.Errorf("the text of %s%s is %s, want %s:\n%s", base, suffix, got, sum, plain)
			}
			for path, b := range map[string][]byte{base: plain, base + suffix: body} {
				if line := fmt.Sprintf(" %s %d %s\n", digest(b), len(b), path); !strings.Contains(release, line) {
					t.Errorf("the Release does not list%s", line)
				}
			}
			if !bytes.Equal(port.Published[dir+index.ByHashPath(base+suffix, digest(body))], body) {
				t.Errorf("%s%s has no by-hash copy", base, suffix)
			}
			files += 2
		}
	}
	if len(port.Published) != files {
		t.Errorf("%d files published, want %d", len(port.Published), files)
	}
}

func digest(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

func unpacked(t *testing.T, suffix string, b []byte) []byte {
	t.Helper()
	var r io.Reader
	var err error
	if suffix == ".gz" {
		r, err = gzip.NewReader(bytes.NewReader(b))
	} else {
		r, err = xz.NewReader(bytes.NewReader(b))
	}
	if err != nil {
		t.Fatal(err)
	}
	out, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// TestR_DEB_010_EveryWayOutEmptiesTheSpool: a build that fails publishes nothing and leaves nothing in the spool, whichever step failed.
func TestR_DEB_010_EveryWayOutEmptiesTheSpool(t *testing.T) {
	broken := errors.New("broken")
	key := newKey(t)
	for name, c := range map[string]struct {
		set       func(p *indexjobtest.Port, x *Indexer, read *entrySource)
		published int
	}{
		"the publication": {func(p *indexjobtest.Port, _ *Indexer, _ *entrySource) { p.Err = broken }, 1},
		"the spool of a later index": {func(p *indexjobtest.Port, _ *Indexer, _ *entrySource) {
			p.SpoolErr = func(n int) error {
				if n == 8 {
					return broken
				}
				return nil
			}
		}, 0},
		"a batch of a later index": {func(_ *indexjobtest.Port, _ *Indexer, read *entrySource) {
			n, all := 0, *read
			*read = func(ctx context.Context, ids []int64) (map[int64]rows.IndexEntry, error) {
				if n++; n == 3 {
					return nil, broken
				}
				return all(ctx, ids)
			}
		}, 0},
		"the step before the commit": {func(_ *indexjobtest.Port, x *Indexer, _ *entrySource) {
			x.BeforeCommit = func(string) error { return broken }
		}, 0},
	} {
		bs, entries := suiteOfSix()
		port, x, read := indexjobtest.New(t), indexerOf(Options{Keys: key}), readerOf(entries)
		c.set(port, x, &read)
		if _, err := x.publishSuite(context.Background(), port, testRepo(), bs, read, false); !errors.Is(err, broken) {
			t.Errorf("%s fails: the build says %v", name, err)
		}
		if port.Publications != c.published || port.Spools == 0 {
			t.Errorf("%s fails: %d publications, %d files spooled", name, port.Publications, port.Spools)
		}
		port.Empty(name)
	}
}

// states counts the transactions that record a state.
type states struct{ n int }

func (s *states) InTx(context.Context, func(meta.Tx) error) error { s.n++; return nil }

// TestR_DEB_016_AKeyWithdrawnDuringABuildSignsNothing: the keys are opened once the index files are written, so a key withdrawn while they
// are written signs no generation: the build ends as one without a key, with the state recorded, no error and nothing in the spool.
func TestR_DEB_016_AKeyWithdrawnDuringABuildSignsNothing(t *testing.T) {
	bs, entries := suiteOfSix()
	port, db, key := indexjobtest.New(t), &states{}, newKey(t)
	key.none = func() bool { return port.Spools > 0 }
	x := indexerOf(Options{Keys: key, DB: db})
	outcome, err := x.publishSuite(t.Context(), port, testRepo(), bs, readerOf(entries), false)
	if port.Publications != 0 || !errors.Is(err, errNoSigningKey) {
		t.Errorf("a key withdrawn while the index files are written: %d publications, the build says %v", port.Publications, err)
	}
	if reason := reasonOf(err); reason != indexjob.ReasonNoSigningKey {
		t.Errorf("the suite's reason is %q, want %q", reason, indexjob.ReasonNoSigningKey)
	}
	if err := x.endSuite(t.Context(), testRepo(), bs.Suite, outcome, err, time.Now()); err != nil || db.n != 1 {
		t.Errorf("the build ends with %v and %d states recorded, want no error and one", err, db.n)
	}
	port.Empty("a build without a key")
}

// TestR_DEB_016_ARepositoryWithoutAKeySpoolsNothing: a build finds out that there is no key before it writes an index file.
func TestR_DEB_016_ARepositoryWithoutAKeySpoolsNothing(t *testing.T) {
	bs, entries := suiteOfSix()
	port, db := indexjobtest.New(t), &states{}
	x := indexerOf(Options{Keys: oneKey{none: func() bool { return true }}, DB: db})
	outcome, err := x.publishSuite(t.Context(), port, testRepo(), bs, readerOf(entries), false)
	if reason := reasonOf(err); port.Spools != 0 || port.Publications != 0 || reason != indexjob.ReasonNoSigningKey {
		t.Errorf("a build without a key: %d files spooled, %d publications, reason %q, want none and %q", port.Spools, port.Publications, reason,
			indexjob.ReasonNoSigningKey)
	}
	if err := x.endSuite(t.Context(), testRepo(), bs.Suite, outcome, err, time.Now()); err != nil || db.n != 1 {
		t.Errorf("the build ends with %v and %d states recorded, want no error and one", err, db.n)
	}
}

// TestR_DEB_016_AKeyMadeAfterTheSnapshotSigns: the keys are judged by the database's time when they are opened, not by the snapshot's: a key
// made between the two signs the suite.
func TestR_DEB_016_AKeyMadeAfterTheSnapshotSigns(t *testing.T) {
	bs, entries := suiteOfSix()
	now := time.Now()
	bs.Now = now.Add(-2 * time.Minute)
	port, x := indexjobtest.New(t), indexerOf(Options{Keys: keyMade(t, now.Add(-90*time.Second))})
	if _, err := x.publishSuite(t.Context(), port, testRepo(), bs, readerOf(entries), false); err != nil || port.Publications != 1 {
		t.Errorf("a key made after the snapshot: %d publications, the build says %v, reason %q", port.Publications, err, reasonOf(err))
	}
}

// TestR_DEB_010_ParagraphsAreReadInBatches: a batch holds at most 2,000 files and 4 MiB of paragraphs, a larger paragraph is a batch of its
// own, and a file that is gone when its batch is read is left out of the index.
func TestR_DEB_010_ParagraphsAreReadInBatches(t *testing.T) {
	keysOf := func(sizes ...int64) []rows.IndexKey {
		var out []rows.IndexKey
		for i, n := range sizes {
			k, _ := fileOf(int64(i), "main", "amd64", fmt.Sprintf("p%05d", i), "1", "x")
			k.Bytes = n
			out = append(out, k)
		}
		return out
	}
	const mib = 1 << 20
	for name, c := range map[string]struct {
		keys []rows.IndexKey
		want []int
	}{
		"nothing listed":        {nil, nil},
		"by rows":               {keysOf(make([]int64, 4001)...), []int{2000, 2000, 1}},
		"by bytes":              {keysOf(3*mib, mib, 1, 2*mib, 2*mib), []int{2, 2, 1}},
		"larger than the bound": {keysOf(1, 5*mib, 5*mib, 1), []int{1, 1, 1, 1}},
	} {
		var got []int
		var plain index.Plain
		err := writeParagraphs(context.Background(), &plain, c.keys, "main", "amd64", func(_ context.Context, ids []int64) (map[int64]rows.IndexEntry, error) {
			got = append(got, len(ids))
			return nil, nil
		})
		if err != nil || !slices.Equal(got, c.want) || len(plain.Bytes()) != 0 {
			t.Errorf("%s: batches of %v, want %v (%v)", name, got, c.want, err)
		}
	}

	bs, entries := suiteOfSix()
	delete(entries, 2)
	index.Sort(bs.Keys)
	var plain index.Plain
	if err := writeParagraphs(context.Background(), &plain, bs.Keys, "main", "amd64", readerOf(entries)); err != nil {
		t.Fatal(err)
	}
	if text := string(plain.Bytes()); strings.Count(text, "Package: ") != 3 || strings.Contains(text, "2.10-3") || strings.Contains(text, "\n\n\n") {
		t.Errorf("the index without the file that went:\n%s", text)
	}
}

// TestR_DEB_010_ABuildHoldsNoIndex: what a build holds beside the keys does not grow with what it lists: an index of 5 MiB, 3 MiB
// of it compressed, needs no more than one of a tenth, at every batch and at the publication.
func TestR_DEB_010_ABuildHoldsNoIndex(t *testing.T) {
	key := newKey(t)
	repo := testRepo()
	repo.Settings.XZ = false
	held := func(files int) int64 {
		bs := rows.BuildSuite{Suite: rows.Suite{Suite: "stable", ChangeSeq: 1}, Now: time.Now()}
		for i := range files {
			k, _ := fileOf(int64(i), "main", "amd64", fmt.Sprintf("p%05d", i), "1", "x")
			k.Bytes = 1100
			bs.Keys = append(bs.Keys, k)
		}
		port := indexjobtest.New(t)
		port.Discard = true
		peak := indexjobtest.NewPeak()
		x := indexerOf(Options{Keys: key})
		x.BeforeCommit = func(string) error { peak.Sample(); return nil }
		_, err := x.publishSuite(context.Background(), port, repo, bs, func(_ context.Context, ids []int64) (map[int64]rows.IndexEntry, error) {
			peak.Sample()
			out := make(map[int64]rows.IndexEntry, len(ids))
			for _, id := range ids {
				_, out[id] = fileOf(id, "main", "amd64", fmt.Sprintf("p%05d", id), "1", noise(id))
			}
			return out, nil
		}, false)
		if err != nil {
			t.Fatal(err)
		}
		return peak.Bytes()
	}
	small, large := held(500), held(5000)
	t.Logf("held at 500 files: %d KiB, at 5,000: %d KiB", small>>10, large>>10)
	if large-small > 2<<20 {
		t.Errorf("a build of 5,000 files holds %d bytes more than one of 500", large-small)
	}
}

// noise is a text of 900 bytes that hardly compresses.
func noise(seed int64) string {
	var b strings.Builder
	for i := 0; b.Len() < 900; i++ {
		fmt.Fprintf(&b, "%x", sha256.Sum256(fmt.Appendf(nil, "%d/%d", seed, i)))
	}
	return b.String()
}
