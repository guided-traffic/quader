package gomod

import (
	"bytes"
	"context"
	"crypto/rand"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"

	"golang.org/x/mod/sumdb"
	"golang.org/x/mod/sumdb/note"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/go/rows"
	"github.com/guided-traffic/quader/internal/repository"
)

// codeOf is the code of an error of internal/errs, "" for none.
func codeOf(err error) string {
	if e, ok := errs.As(err); ok {
		return e.Code
	}
	return ""
}

// fakeLog is a checksum database of x/mod's test server behind a remote's queries: the h1: lines of the versions it holds, a count of
// the requests per kind, and a switch that breaks the signature of every note it serves.
type fakeLog struct {
	name    string
	vkey    string
	srv     http.Handler
	lines   map[string]string // module@version → the two go.sum lines
	tamper  atomic.Bool
	lookups atomic.Int32
	tiles   atomic.Int32
}

func newFakeLog(t *testing.T) *fakeLog {
	t.Helper()
	l := &fakeLog{name: "sum.kit.test", lines: map[string]string{}}
	skey, vkey, err := note.GenerateKey(rand.Reader, l.name)
	if err != nil {
		t.Fatal(err)
	}
	l.vkey = vkey
	l.srv = sumdb.NewServer(sumdb.NewTestServer(skey, func(path, v string) ([]byte, error) {
		if s, ok := l.lines[path+"@"+v]; ok {
			return []byte(s), nil
		}
		return nil, os.ErrNotExist
	}))
	return l
}

// hold records a version in the log with the hashes of its files.
func (l *fakeLog) hold(module, v, zipHash, modHash string) {
	l.lines[module+"@"+v] = module + " " + v + " " + zipHash + "\n" + module + " " + v + "/go.mod " + modHash + "\n"
}

// query answers a remote's query of the database's path.
func (l *fakeLog) query(_ context.Context, _ *formats.Request, q formats.Query) (*formats.QueryResult, error) {
	rest, ok := strings.CutPrefix(q.Path.Path, sumdbPrefix+l.name)
	if !ok {
		return nil, errs.E(errs.NotFound, errs.CodeNotFound, "no such database")
	}
	switch {
	case strings.HasPrefix(rest, "/lookup/"):
		l.lookups.Add(1)
	case strings.HasPrefix(rest, "/tile/"):
		l.tiles.Add(1)
	}
	rec := httptest.NewRecorder()
	l.srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, rest, nil))
	switch rec.Code {
	case http.StatusOK:
	case http.StatusNotFound:
		return nil, errs.E(errs.NotFound, errs.CodeNotFound, "absent")
	default:
		return nil, errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, rec.Body.String())
	}
	b := rec.Body.Bytes()
	if l.tamper.Load() && !strings.HasPrefix(rest, "/tile/") {
		i := bytes.LastIndex(b, []byte("— "))
		b = bytes.Clone(b)
		j := len(b) - 9
		if i < 0 || j <= i {
			panic("no signature to break")
		}
		b[j] ^= 1
	}
	return &formats.QueryResult{ContentType: rec.Header().Get("Content-Type"), Body: b}, nil
}

// sumHost is a remote whose go.checksumDatabase names the fake log, with the policy; its twin holds the records.
func sumHost(t *testing.T, l *fakeLog, policy, private string) (*formattest.Host, *twin) {
	t.Helper()
	o := hostOptions()
	o.Class, o.RemoteURL, o.Remote = formats.Remote, kitUpstream, &formattest.MemRemote{Queries: l.query}
	o.Document = map[string]any{
		"go":        map[string]any{"checksumDatabase": l.vkey + " https://" + l.name + "/", "privatePaths": private},
		"integrity": map[string]any{"checksumPolicy": policy},
	}
	h := formattest.NewHost(New(), o)
	return h, twinOf(h)
}

// gate runs BeforeArtifact for a version's zip on the remote.
func gate(t *testing.T, h *formattest.Host, module, v string) error {
	t.Helper()
	p, _ := ZipPath(module, v)
	rq, err := h.NewRequest(t.Context(), http.MethodGet, p, nil)
	if err != nil {
		t.Fatal(err)
	}
	_, err = remoteAdapter{}.BeforeArtifact(t.Context(), h, rq, formats.Path{Path: p})
	return err
}

// TestR_GO_012_TheChecksumDatabasesPolicies: the decision of BeforeArtifact for a version's file over the policies, the records and the
// answers of the database, without one (R-GO-012, R-REPO-041).
func TestR_GO_012_TheChecksumDatabasesPolicies(t *testing.T) {
	db, _, _ := databaseOf(settings{Database: "sum.golang.org"})
	verified := rows.SumRecord{State: rows.SumVerified, ZipHash: "h1:zip", ModHash: "h1:mod", Database: db.Name}
	absent := rows.SumRecord{State: rows.SumAbsent, Database: db.Name}
	failed := errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "down")
	for _, c := range []struct {
		name    string
		plan    sumPlan
		record  *rows.SumRecord
		cached  bool
		answer  rows.SumRecord
		err     error
		code    string // "" admits the file
		lookups int
		put     string
	}{
		{name: "ignore looks nothing up", plan: sumPlan{policy: repository.ChecksumIgnore, db: db, hasDB: true}},
		{name: "pass-through looks nothing up", plan: sumPlan{policy: repository.ChecksumPassThrough, db: db, hasDB: true}},
		{name: "no database looks nothing up", plan: sumPlan{policy: repository.ChecksumVerifyIfAvailable}},
		{name: "require without a database refuses", plan: sumPlan{policy: repository.ChecksumRequire}, code: errs.CodeUpstreamDigestMissing},
		{name: "require without a database admits a private module", plan: sumPlan{policy: repository.ChecksumRequire, private: true}},
		{name: "a private module is never looked up", plan: sumPlan{policy: repository.ChecksumRequire, db: db, hasDB: true, private: true}},
		{name: "a recorded version is not looked up again", plan: sumPlan{policy: repository.ChecksumVerifyIfAvailable, db: db, hasDB: true}, record: &verified},
		{
			name: "require refuses a recorded absence", plan: sumPlan{policy: repository.ChecksumRequire, db: db, hasDB: true}, record: &absent,
			code: errs.CodeUpstreamDigestMissing,
		},
		{name: "require serves a recorded absence it stored before", plan: sumPlan{policy: repository.ChecksumRequire, db: db, hasDB: true}, record: &absent, cached: true},
		{name: "a stored file without a record is not looked up", plan: sumPlan{policy: repository.ChecksumVerifyIfAvailable, db: db, hasDB: true}, cached: true},
		{
			name: "a version the database holds is recorded verified", plan: sumPlan{policy: repository.ChecksumRequire, db: db, hasDB: true},
			answer: verified, lookups: 1, put: rows.SumVerified,
		},
		{
			name: "verify-if-available records an absence and admits it", plan: sumPlan{policy: repository.ChecksumVerifyIfAvailable, db: db, hasDB: true},
			err: errSumAbsent, lookups: 1, put: rows.SumAbsent,
		},
		{
			name: "require records an absence and refuses it", plan: sumPlan{policy: repository.ChecksumRequire, db: db, hasDB: true},
			err: errSumAbsent, lookups: 1, put: rows.SumAbsent, code: errs.CodeUpstreamDigestMissing,
		},
		{
			name: "a caller who may not contact the database records nothing", plan: sumPlan{policy: repository.ChecksumRequire, db: db, hasDB: true},
			err: formats.ErrOffline, lookups: 1,
		},
		{
			name: "a database that cannot be read refuses and records nothing", plan: sumPlan{policy: repository.ChecksumVerifyIfAvailable, db: db, hasDB: true},
			err: failed, lookups: 1, code: errs.CodeUpstreamError,
		},
		{
			name: "a setting that names no database refuses", code: errs.CodeUpstreamError,
			plan: sumPlan{policy: repository.ChecksumVerifyIfAvailable, invalid: errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "no database")},
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			var lookups int
			var put string
			g := sumGate{
				plan: c.plan, module: "git.example.com/acme/lib",
				record: func() (rows.SumRecord, bool, error) {
					if c.record == nil {
						return rows.SumRecord{}, false, nil
					}
					return *c.record, true, nil
				},
				cached: func() (bool, error) { return c.cached, nil },
				lookup: func() (rows.SumRecord, error) { lookups++; return c.answer, c.err },
				put:    func(r rows.SumRecord) error { put = r.State; return nil },
			}
			err := g.decide()
			if code := codeOf(err); code != c.code {
				t.Errorf("the decision is %v, want the code %q", err, c.code)
			}
			if lookups != c.lookups || put != c.put {
				t.Errorf("%d lookups and the record %q, want %d and %q", lookups, put, c.lookups, c.put)
			}
		})
	}
}

// TestR_GO_012_ALookupProvesTheRecordAgainstTheLog: BeforeArtifact over a fake log of x/mod's test server (R-GO-012): a version the log
// holds is recorded with its lines after one lookup, a second version reads the tiles the first kept, a version the log lacks is recorded
// absent, a note whose signature fails records nothing, and a fill whose bytes differ from the record or from the row of an evicted zip is
// refused as an integrity mismatch.
func TestR_GO_012_ALookupProvesTheRecordAgainstTheLog(t *testing.T) {
	const lib = "git.example.com/acme/lib"
	l := newFakeLog(t)
	l.hold(lib, "v1.0.0", "h1:"+strings.Repeat("A", 43)+"=", "h1:"+strings.Repeat("B", 43)+"=")
	l.hold(lib, "v1.1.0", "h1:"+strings.Repeat("C", 43)+"=", "h1:"+strings.Repeat("D", 43)+"=")
	h, tw := sumHost(t, l, repository.ChecksumVerifyIfAvailable, "")

	if err := gate(t, h, lib, "v1.0.0"); err != nil {
		t.Fatal(err)
	}
	rec, ok, _ := tw.SumRecord(t.Context(), 1, lib, "v1.0.0")
	if !ok || rec.State != rows.SumVerified || rec.ZipHash != "h1:"+strings.Repeat("A", 43)+"=" || rec.ModHash != "h1:"+strings.Repeat("B", 43)+"=" ||
		rec.Database != l.name {
		t.Fatalf("the record is %+v, %v", rec, ok)
	}
	if n := l.lookups.Load(); n != 1 {
		t.Errorf("%d lookups, want one: the record holds the lines of the version's files and of its go.mod", n)
	}
	if head, _ := tw.SumHead(t.Context(), l.vkey); len(head) == 0 {
		t.Error("no tree head is kept")
	}
	if err := gate(t, h, lib, "v1.0.0"); err != nil || l.lookups.Load() != 1 {
		t.Errorf("the recorded version again: %v after %d lookups, want none more", err, l.lookups.Load())
	}

	tiles := l.tiles.Load()
	if err := gate(t, h, lib, "v1.1.0"); err != nil {
		t.Fatal(err)
	}
	if tw.tiles.gets == 0 {
		t.Errorf("the second version read no tile from the replica's cache (%d tiles read from the log before, %d after)", tiles, l.tiles.Load())
	}

	if err := gate(t, h, lib, "v1.9.0"); err != nil {
		t.Fatalf("a version the log lacks under verify-if-available: %v", err)
	}
	if rec, _, _ := tw.SumRecord(t.Context(), 1, lib, "v1.9.0"); rec.State != rows.SumAbsent {
		t.Errorf("a version the log lacks is recorded %+v", rec)
	}

	l.hold(lib, "v1.2.0", "h1:"+strings.Repeat("E", 43)+"=", "h1:"+strings.Repeat("F", 43)+"=")
	l.tamper.Store(true)
	err := gate(t, h, lib, "v1.2.0")
	if codeOf(err) != errs.CodeUpstreamIntegrityMismatch {
		t.Errorf("a note whose signature fails: %v, want upstream_integrity_mismatch", err)
	}
	if _, ok, _ := tw.SumRecord(t.Context(), 1, lib, "v1.2.0"); ok {
		t.Error("a note whose signature fails left a record")
	}

	rc := formats.RemoteContext{Repo: h.Repo(), Data: tw}
	zip := coord{module: lib, version: "v1.0.0", kind: kindZip}
	if err := checkRecorded(t.Context(), rc, zip, "h1:"+strings.Repeat("A", 43)+"="); err != nil {
		t.Errorf("the bytes the log announces: %v", err)
	}
	if err := checkRecorded(t.Context(), rc, zip, "h1:"+strings.Repeat("Z", 43)+"="); codeOf(err) != errs.CodeUpstreamIntegrityMismatch {
		t.Errorf("other bytes than the log announces: %v, want upstream_integrity_mismatch", err)
	}
	if err := checkRecorded(t.Context(), rc, coord{module: lib, version: "v9.0.0", kind: kindZip}, "h1:x"); codeOf(err) != errs.CodeUpstreamError {
		t.Errorf("a version the remote did not look up: %v, want upstream_error", err)
	}
}

// TestR_GO_012_ARefetchOfAnEvictedZipTakesOnlyItsBytes: a remote that checks against no database compares a refetched zip with the
// hashes of the version's row, which stays when the zip is evicted (R-GO-012, R-GO-007).
func TestR_GO_012_ARefetchOfAnEvictedZipTakesOnlyItsBytes(t *testing.T) {
	const lib = "git.example.com/acme/lib"
	o := hostOptions()
	o.Class, o.RemoteURL, o.Remote = formats.Remote, kitUpstream, &formattest.MemRemote{}
	h := formattest.NewHost(New(), o)
	tw := twinOf(h)
	if err := tw.PutVersion(t.Context(), nil, rows.Version{RepoID: 1, Module: lib, Folded: lib, Version: "v1.0.0", ZipHash: "h1:zip", ModHash: "h1:mod"}); err != nil {
		t.Fatal(err)
	}
	rc := formats.RemoteContext{Repo: h.Repo(), Data: tw}
	if err := checkRecorded(t.Context(), rc, coord{module: lib, version: "v1.0.0", kind: kindZip}, "h1:zip"); err != nil {
		t.Errorf("the same bytes: %v", err)
	}
	err := checkRecorded(t.Context(), rc, coord{module: lib, version: "v1.0.0", kind: kindZip}, "h1:other")
	if codeOf(err) != errs.CodeUpstreamIntegrityMismatch {
		t.Errorf("other bytes: %v, want upstream_integrity_mismatch", err)
	}
}
