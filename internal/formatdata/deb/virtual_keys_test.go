package deb

import (
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"io"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/formatdata/indexjob"
	"github.com/guided-traffic/quader/internal/formatdata/indexjob/indexjobtest"
	"github.com/guided-traffic/quader/internal/formats/deb/index"
	"github.com/guided-traffic/quader/internal/formats/deb/rows"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/openpgp"
	"github.com/guided-traffic/quader/internal/repokeys"
)

// memberIndexes serves one index file for every path and lets every member serve every name.
type memberIndexes []byte

func (m memberIndexes) Open(context.Context, items.RepoRef, string) (io.ReadCloser, bool, error) {
	return io.NopCloser(bytes.NewReader(m)), true, nil
}

func (memberIndexes) Virtual(context.Context, int64) (VirtualRepo, bool, error) {
	return VirtualRepo{}, false, nil
}

func (memberIndexes) Allowed(context.Context, int64, string) (map[string]bool, error) {
	return map[string]bool{"deb-local": true}, nil
}

func (memberIndexes) CatchUp(context.Context) error { return nil }

// virtualOfOne is the virtual repository web/apt over the local member deb-local, whose suite stable lists one package.
func virtualOfOne(t *testing.T) (VirtualRepo, rows.VirtualInputs, memberIndexes) {
	t.Helper()
	_, e := fileOf(1, "main", "amd64", "hello", "2.10-3", "x")
	var gz bytes.Buffer
	zw := gzip.NewWriter(&gz)
	if _, err := zw.Write([]byte(e.Control + "Filename: " + e.Filename + "\nSize: 1234\nSHA256: " + e.SHA256 + "\n\n")); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	vr := VirtualRepo{
		Ref: items.RepoRef{ID: 9, Class: "virtual"}, Project: "web", Key: "apt", Settings: index.Settings{Origin: "quader", Label: "apt"},
		Suites: []string{"stable"}, Components: []string{"main"}, Architectures: []string{"amd64"},
		Members: []VirtualMember{{ID: 1, Key: "deb-local", Name: "deb-local", Class: "local"}}, Fingerprint: "v1",
	}
	in := rows.VirtualInputs{
		Suites: []rows.VirtualSuite{{Suite: rows.Suite{RepoID: 9, Suite: "stable", ChangeSeq: 1}}},
		Locals: map[int64][]rows.LocalSuite{1: {{Suite: "stable", Generation: 1, Files: map[string]string{"main/binary-amd64/Packages.gz": "aa"}}}},
		Now:    time.Now(),
	}
	return vr, in, gz.Bytes()
}

// replaced is a custody whose key is replaced by next once now is true.
type replaced struct {
	oneKey
	next oneKey
	now  func() bool
}

func (r replaced) Signers(ctx context.Context, id int64) ([]repokeys.SigningKey, error) {
	if r.now() {
		return r.next.Signers(ctx, id)
	}
	return r.oneKey.Signers(ctx, id)
}

// TestR_DEB_026_TheKeysThatSignAMergeAreThoseAfterIt: a virtual repository's keys are opened once its members are merged. A key withdrawn while
// the merge writes signs no generation: nothing is published, the state is recorded, no error has the job retried and the spool is empty. A
// key that replaced another by then signs alone. One package, milliseconds.
func TestR_DEB_026_TheKeysThatSignAMergeAreThoseAfterIt(t *testing.T) {
	vr, in, files := virtualOfOne(t)
	indexer := func(port *indexjobtest.Port, o Options) *Indexer {
		x := indexerOf(o)
		x.Virtual, x.Local, x.Publisher = files, files, func() indexjob.Port { return port }
		return x
	}

	port, db, key := indexjobtest.New(t), &states{}, newKey(t)
	key.none = func() bool { return port.Spools > 0 }
	x := indexer(port, Options{Keys: key, DB: db})
	outcome, err := x.virtualSuite(t.Context(), vr, in, in.Suites[0], false)
	if port.Publications != 0 || !errors.Is(err, errNoSigningKey) || port.Spools == 0 {
		t.Errorf("a key withdrawn while the members are merged: %d publications, %d files spooled, the build says %v", port.Publications, port.Spools, err)
	}
	if err := x.endSuite(t.Context(), testRepo(), in.Suites[0].Suite, outcome, err, time.Now()); err != nil || db.n != 1 {
		t.Errorf("the build ends with %v and %d states recorded, want no error and one", err, db.n)
	}
	port.Empty("a merge without a key")

	port = indexjobtest.New(t)
	old, next := newKey(t), newKey(t)
	if _, err := indexer(port, Options{Keys: replaced{oneKey: old, next: next, now: func() bool { return port.Spools > 0 }}}).virtualSuite(t.Context(), vr, in, in.Suites[0], false); err != nil {
		t.Fatal(err)
	}
	cert, err := openpgp.ParseCertificates(next.public, time.Now(), openpgp.DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	signer, err := openpgp.VerifyDetached(port.Published["dists/stable/Release"], port.Published["dists/stable/Release.gpg"], cert, time.Now(), openpgp.DefaultLimits())
	if err != nil || signer != next.fingerprint {
		t.Errorf("a key replaced while the members are merged: signed by %q (%v), want the new key %s", signer, err, next.fingerprint)
	}
}

// TestR_DEB_016_AKeyWithdrawnWhileABuildWaitsSignsNothing: a build waits for the clock when its key was made a moment ago. The keys are opened
// again after the wait: one withdrawn meanwhile signs nothing, and one that took its place signs alone. The clock is the test's.
func TestR_DEB_016_AKeyWithdrawnWhileABuildWaitsSignsNothing(t *testing.T) {
	bs, entries := suiteOfSix()
	waited, now := false, time.Now()
	build := func(port *indexjobtest.Port, keys KeyCustody) error {
		waited, now = false, time.Now()
		x := indexerOf(Options{Keys: keys})
		x.clock = func(context.Context) (time.Time, error) { return now, nil }
		x.Sleep = func(_ context.Context, d time.Duration) error { waited, now = true, now.Add(d); return nil }
		_, err := x.publishSuite(t.Context(), port, testRepo(), bs, readerOf(entries), false)
		if !waited {
			t.Fatal("the build did not wait for the clock")
		}
		return err
	}

	port, key := indexjobtest.New(t), keyMade(t, time.Now())
	key.none = func() bool { return waited }
	if err := build(port, key); !errors.Is(err, errNoSigningKey) || port.Publications != 0 {
		t.Errorf("a key withdrawn during the wait: %d publications, the build says %v", port.Publications, err)
	}
	port.Empty("a wait after which no key is left")

	port = indexjobtest.New(t)
	next := newKey(t)
	if err := build(port, replaced{oneKey: keyMade(t, time.Now()), next: next, now: func() bool { return waited }}); err != nil {
		t.Fatal(err)
	}
	cert, err := openpgp.ParseCertificates(next.public, now, openpgp.DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	signer, err := openpgp.VerifyDetached(port.Published["dists/stable/Release"], port.Published["dists/stable/Release.gpg"], cert, now, openpgp.DefaultLimits())
	if err != nil || signer != next.fingerprint {
		t.Errorf("a key replaced during the wait: signed by %q (%v), want the new key %s", signer, err, next.fingerprint)
	}
}

// TestR_DEB_026_AnUnchangedSuiteRecordsItsCheckOnly: a build of unchanged inputs merges nothing; one of a suite whose keys changed, whose row was
// raised since, whose last build failed or whose index a restore withholds publishes again, as a full build does.
func TestR_DEB_026_AnUnchangedSuiteRecordsItsCheckOnly(t *testing.T) {
	vr, _, _ := virtualOfOne(t)
	recorded := fingerprintOf(vr, "stable", nil, nil, []string{"A"})
	built := rows.Suite{Suite: "stable", ChangeSeq: 4, BuiltSeq: 4, Generation: 3, State: indexjob.StateCurrent}
	of := func(change func(*rows.Suite)) rows.Suite {
		s := built
		change(&s)
		return s
	}
	for name, c := range map[string]struct {
		row     rows.Suite
		signers []string
		full    bool
		want    bool
	}{
		"unchanged":                {built, []string{"A"}, false, true},
		"a reindex":                {built, []string{"A"}, true, false},
		"another key":              {built, []string{"B"}, false, false},
		"raised since":             {of(func(s *rows.Suite) { s.ChangeSeq = 5 }), []string{"A"}, false, false},
		"failed since":             {of(func(s *rows.Suite) { s.State = indexjob.StateFailed }), []string{"A"}, false, false},
		"withheld after a restore": {of(func(s *rows.Suite) { s.Hold = "token" }), []string{"A"}, false, false},
		"never built":              {of(func(s *rows.Suite) { s.Generation = 0 }), []string{"A"}, false, false},
	} {
		if got := suiteUnchanged(c.row, recorded, fingerprintOf(vr, "stable", nil, nil, c.signers), c.full); got != c.want {
			t.Errorf("%s: suiteUnchanged = %v, want %v", name, got, c.want)
		}
	}
}
