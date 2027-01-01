package gomod

import (
	"bytes"
	"context"
	"crypto/mldsa"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/mod/sumdb"
	"golang.org/x/mod/sumdb/note"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/go/rows"
	rc "github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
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
	note    func(tree []byte) []byte // rewrites a lookup's tree note, nil to serve it as signed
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
	if i := bytes.Index(b, []byte("\n\n")); l.note != nil && i >= 0 && strings.HasPrefix(rest, "/lookup/") {
		b = append(bytes.Clone(b[:i+2]), l.note(b[i+2:])...)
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
		"cache":     map[string]any{"notFoundTtlSeconds": 600},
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
// answers of the database, without one (R-GO-012, R-REPO-041), and when a record no longer stands for the plan (Q-GO-45): a record of
// another database, a notChecked one under a plan that looks up and an absence past its period are looked up again, the stored file
// included; a stored file the database contradicts is refused, keeps its record and writes the security event. A stored file whose lookup
// fails or may not be made is served under verify-if-available and refused under require (Q-GO-5320).
func TestR_GO_012_TheChecksumDatabasesPolicies(t *testing.T) {
	db, _, _ := databaseOf(settings{Database: "sum.golang.org"})
	now := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)
	verified := rows.SumRecord{State: rows.SumVerified, ZipHash: "h1:zip", ModHash: "h1:mod", Database: db.Name}
	absent := rows.SumRecord{State: rows.SumAbsent, Database: db.Name, RecordedAt: now.Add(-time.Minute)}
	oldAbsent := rows.SumRecord{State: rows.SumAbsent, Database: db.Name, RecordedAt: now.Add(-11 * time.Minute)}
	unchecked := rows.SumRecord{State: rows.SumUnchecked}
	otherDB := rows.SumRecord{State: rows.SumVerified, ZipHash: "h1:zip", ModHash: "h1:mod", Database: "sum.example.com"}
	failed := errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "down")
	check := func(policy string) sumPlan {
		return sumPlan{policy: policy, db: db, hasDB: true, absentFor: 10 * time.Minute}
	}
	for _, c := range []struct {
		name    string
		plan    sumPlan
		record  *rows.SumRecord
		stored  string // the stored file's h1: hash, "" for none
		other   string // the version's other stored file's, "" for none
		answer  rows.SumRecord
		err     error
		code    string // "" admits the file
		lookups int
		put     string
		events  int // the security events of a contradicted stored file
	}{
		{name: "ignore looks nothing up", plan: sumPlan{policy: repository.ChecksumIgnore, db: db, hasDB: true}},
		{name: "pass-through looks nothing up", plan: sumPlan{policy: repository.ChecksumPassThrough, db: db, hasDB: true}},
		{name: "no database looks nothing up", plan: sumPlan{policy: repository.ChecksumVerifyIfAvailable}},
		{name: "require without a database refuses", plan: sumPlan{policy: repository.ChecksumRequire}, code: errs.CodeUpstreamDigestMissing},
		{name: "require without a database admits a private module", plan: sumPlan{policy: repository.ChecksumRequire, private: true}},
		{name: "a private module is never looked up", plan: sumPlan{policy: repository.ChecksumRequire, db: db, hasDB: true, private: true}},
		{name: "a verified record is not looked up again", plan: check(repository.ChecksumVerifyIfAvailable), record: &verified, stored: "h1:zip"},
		{name: "an absence within its period is not looked up again", plan: check(repository.ChecksumVerifyIfAvailable), record: &absent, stored: "h1:zip"},
		{name: "require refuses a recorded absence", plan: check(repository.ChecksumRequire), record: &absent, code: errs.CodeUpstreamDigestMissing},
		{
			name: "require refuses a recorded absence it stored before", plan: check(repository.ChecksumRequire), record: &absent, stored: "h1:zip",
			code: errs.CodeUpstreamDigestMissing,
		},
		{
			name: "a version the database holds is recorded verified", plan: check(repository.ChecksumRequire),
			answer: verified, lookups: 1, put: rows.SumVerified,
		},
		{
			name: "verify-if-available records an absence and admits it", plan: check(repository.ChecksumVerifyIfAvailable),
			err: errSumAbsent, lookups: 1, put: rows.SumAbsent,
		},
		{
			name: "require records an absence and refuses it", plan: check(repository.ChecksumRequire),
			err: errSumAbsent, lookups: 1, put: rows.SumAbsent, code: errs.CodeUpstreamDigestMissing,
		},
		{
			name: "a caller who may not contact the database records nothing", plan: check(repository.ChecksumRequire),
			err: formats.ErrOffline, lookups: 1,
		},
		{
			name: "a database that cannot be read refuses and records nothing", plan: check(repository.ChecksumVerifyIfAvailable),
			err: failed, lookups: 1, code: errs.CodeUpstreamError,
		},
		{
			name: "a setting that names no database refuses", code: errs.CodeUpstreamError,
			plan: sumPlan{policy: repository.ChecksumVerifyIfAvailable, invalid: errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "no database")},
		},
		{
			name: "a stored version recorded notChecked is looked up once a database is set", plan: check(repository.ChecksumVerifyIfAvailable),
			record: &unchecked, stored: "h1:zip", answer: verified, lookups: 1, put: rows.SumVerified,
		},
		{
			name: "a stored version recorded notChecked is refused under require when the database lacks it", plan: check(repository.ChecksumRequire),
			record: &unchecked, stored: "h1:zip", err: errSumAbsent, lookups: 1, put: rows.SumAbsent, code: errs.CodeUpstreamDigestMissing,
		},
		{
			name: "a record of another database is looked up in the plan's", plan: check(repository.ChecksumVerifyIfAvailable),
			record: &otherDB, stored: "h1:zip", answer: verified, lookups: 1, put: rows.SumVerified,
		},
		{
			name: "an absence past its period asks whether the database learned the version", plan: check(repository.ChecksumVerifyIfAvailable),
			record: &oldAbsent, stored: "h1:zip", answer: verified, lookups: 1, put: rows.SumVerified,
		},
		{
			name: "a stored file the database contradicts is refused and keeps its record", plan: check(repository.ChecksumVerifyIfAvailable),
			record: &unchecked, stored: "h1:other", answer: verified, lookups: 1, code: errs.CodeUpstreamIntegrityMismatch, events: 1,
		},
		{
			name: "the version's other stored file the database contradicts refuses the one that is right", plan: check(repository.ChecksumRequire),
			record: &unchecked, stored: "h1:zip", other: "h1:other", answer: verified, lookups: 1, code: errs.CodeUpstreamIntegrityMismatch, events: 1,
		},
		{
			name: "the version's other stored file refuses one that is not stored yet", plan: check(repository.ChecksumVerifyIfAvailable),
			other: "h1:other", answer: verified, lookups: 1, code: errs.CodeUpstreamIntegrityMismatch, events: 1,
		},
		{
			name: "both stored files have the announced hashes", plan: check(repository.ChecksumRequire),
			record: &unchecked, stored: "h1:zip", other: "h1:mod", answer: verified, lookups: 1, put: rows.SumVerified,
		},
		{
			name: "a stored file stays served while the database cannot answer", plan: check(repository.ChecksumVerifyIfAvailable),
			record: &unchecked, stored: "h1:zip", err: failed, lookups: 1,
		},
		{
			name: "require refuses a stored file while the database cannot answer", plan: check(repository.ChecksumRequire),
			record: &unchecked, stored: "h1:zip", err: failed, lookups: 1, code: errs.CodeUpstreamError,
		},
		{
			name: "a stored file stays served to a caller who may not contact the database", plan: check(repository.ChecksumVerifyIfAvailable),
			record: &unchecked, stored: "h1:zip", err: formats.ErrOffline, lookups: 1,
		},
		{
			name: "require refuses a stored file to a caller who may not contact the database", plan: check(repository.ChecksumRequire),
			record: &unchecked, stored: "h1:zip", err: formats.ErrOffline, lookups: 1, code: errs.CodePopulateNotPermitted,
		},
		{
			name: "require takes no absence past its period for a stored file", plan: check(repository.ChecksumRequire),
			record: &oldAbsent, stored: "h1:zip", err: formats.ErrOffline, lookups: 1, code: errs.CodePopulateNotPermitted,
		},
		{
			name: "require serves a stored file with a verified record to every caller", plan: check(repository.ChecksumRequire),
			record: &verified, stored: "h1:zip",
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			var lookups, events int
			var put string
			g := sumGate{
				plan: c.plan, file: coord{module: "git.example.com/acme/lib", version: "v1.0.0", kind: kindZip}, now: now,
				record: func() (rows.SumRecord, bool, error) {
					if c.record == nil {
						return rows.SumRecord{}, false, nil
					}
					return *c.record, true, nil
				},
				stored: func(f coord) (string, bool, error) {
					if f.kind != kindZip {
						return c.other, c.other != "", nil
					}
					return c.stored, c.stored != "", nil
				},
				lookup:       func() (rows.SumRecord, error) { lookups++; return c.answer, c.err },
				put:          func(r rows.SumRecord) error { put = r.State; return nil },
				contradicted: func(coord) { events++ },
				unasked:      func() error { return errs.E(errs.Forbidden, errs.CodePopulateNotPermitted, "") },
			}
			err := g.decide()
			if code := codeOf(err); code != c.code {
				t.Errorf("the decision is %v, want the code %q", err, c.code)
			}
			if lookups != c.lookups || put != c.put || events != c.events {
				t.Errorf("%d lookups, the record %q and %d events, want %d, %q and %d", lookups, put, events, c.lookups, c.put, c.events)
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
	rec, ok, _ := tw.SumRecord(t.Context(), nil, 1, lib, "v1.0.0")
	if !ok || rec.State != rows.SumVerified || rec.ZipHash != "h1:"+strings.Repeat("A", 43)+"=" || rec.ModHash != "h1:"+strings.Repeat("B", 43)+"=" ||
		rec.Database != l.vkey {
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
	if rec, _, _ := tw.SumRecord(t.Context(), nil, 1, lib, "v1.9.0"); rec.State != rows.SumAbsent {
		t.Errorf("a version the log lacks is recorded %+v", rec)
	}

	l.hold(lib, "v1.2.0", "h1:"+strings.Repeat("E", 43)+"=", "h1:"+strings.Repeat("F", 43)+"=")
	l.tamper.Store(true)
	err := gate(t, h, lib, "v1.2.0")
	if codeOf(err) != errs.CodeUpstreamIntegrityMismatch {
		t.Errorf("a note whose signature fails: %v, want upstream_integrity_mismatch", err)
	}
	if _, ok, _ := tw.SumRecord(t.Context(), nil, 1, lib, "v1.2.0"); ok {
		t.Error("a note whose signature fails left a record")
	}

	rc := formats.RemoteContext{Repo: h.Repo(), Data: tw}
	zip := coord{module: lib, version: "v1.0.0", kind: kindZip}
	if err := checkRecorded(t.Context(), rc, zip, "h1:"+strings.Repeat("A", 43)+"="); err != nil {
		t.Errorf("the bytes the log announces: %v", err)
	}
	if err := checkRecorded(t.Context(), rc, zip, "h1:"+strings.Repeat("Z", 43)+"="); codeOf(err) != errs.CodeUpstreamIntegrityMismatch ||
		!strings.Contains(err.Error(), "the checksum database "+l.name+" announces") {
		t.Errorf("other bytes than the log announces: %v, want upstream_integrity_mismatch that names the database", err)
	}
	if err := checkRecorded(t.Context(), rc, coord{module: lib, version: "v9.0.0", kind: kindZip}, "h1:x"); codeOf(err) != errs.CodeUpstreamError {
		t.Errorf("a version the remote did not look up: %v, want upstream_error", err)
	}
}

// mldsaKey makes an ML-DSA-44 signer of a database's name, its verifier and the verifier key a GOSUMDB names it by, encoded as x/mod's
// note reads them: x/mod exports no generator for the algorithm. The key's hash is the first four bytes of SHA-256 over the name, a
// newline, the algorithm's byte 6 and the public key.
func mldsaKey(t *testing.T, name string) (note.Signer, note.Verifier, string) {
	t.Helper()
	k, err := mldsa.GenerateKey(mldsa.MLDSA44())
	if err != nil {
		t.Fatal(err)
	}
	pub := append([]byte{6}, k.PublicKey().Bytes()...)
	sum := sha256.Sum256(append([]byte(name+"\n"), pub...))
	id := fmt.Sprintf("%s+%08x+", name, sum[:4])
	s, err := note.NewSigner("PRIVATE+KEY+" + id + base64.StdEncoding.EncodeToString(append([]byte{6}, k.Bytes()...)))
	if err != nil {
		t.Fatal(err)
	}
	vkey := id + base64.StdEncoding.EncodeToString(pub)
	v, err := note.NewVerifier(vkey)
	if err != nil {
		t.Fatal(err)
	}
	return s, v, vkey
}

// asKey is a signer whose signatures claim another key's hash.
type asKey struct {
	note.Signer
	hash uint32
}

func (s asKey) KeyHash() uint32 { return s.hash }

// TestR_GO_012_ALookupNeedsTheSignatureOfEveryKeyOfAKnownName: a database with two keys, an Ed25519 and an ML-DSA-44 one, over the
// in-memory log (R-GO-012): a lookup whose note both keys signed is verified; one that lacks the ML-DSA line beside a valid Ed25519 line,
// or carries that key's line made by another key, is refused as an integrity mismatch and leaves no tree head. Every key the format ships
// parses and carries the database's name.
func TestR_GO_012_ALookupNeedsTheSignatureOfEveryKeyOfAKnownName(t *testing.T) {
	const lib = "git.example.com/acme/lib"
	l := newFakeLog(t)
	zipHash, modHash := "h1:"+strings.Repeat("A", 43)+"=", "h1:"+strings.Repeat("B", 43)+"="
	l.hold(lib, "v1.0.0", zipHash, modHash)
	signer, verifier, _ := mldsaKey(t, l.name)
	other, _, _ := mldsaKey(t, l.name)
	ed, err := note.NewVerifier(l.vkey)
	if err != nil {
		t.Fatal(err)
	}
	cosigned := func(s note.Signer) func([]byte) []byte {
		return func(tree []byte) []byte {
			n, err := note.Open(tree, note.VerifierList(ed))
			if err != nil {
				t.Fatal(err)
			}
			b, err := note.Sign(n, s)
			if err != nil {
				t.Fatal(err)
			}
			return b
		}
	}
	for _, c := range []struct {
		name string
		note func([]byte) []byte
		code string // "" verifies
	}{
		{name: "both signatures", note: cosigned(signer)},
		{name: "no line of the ML-DSA key", code: errs.CodeUpstreamIntegrityMismatch},
		{name: "a line of the ML-DSA key that another key made", note: cosigned(asKey{other, signer.KeyHash()}), code: errs.CodeUpstreamIntegrityMismatch},
	} {
		t.Run(c.name, func(t *testing.T) {
			l.note = c.note
			h, tw := sumHost(t, l, repository.ChecksumVerifyIfAvailable, "")
			p, _ := ZipPath(lib, "v1.0.0")
			rq, err := h.NewRequest(t.Context(), http.MethodGet, p, nil)
			if err != nil {
				t.Fatal(err)
			}
			rec, err := lookup(t.Context(), rq, tw, database{ID: l.vkey, Key: l.vkey, Further: []note.Verifier{verifier}, Name: l.name}, lib, "v1.0.0")
			if codeOf(err) != c.code {
				t.Fatalf("the lookup: %v, want the code %q", err, c.code)
			}
			if want := (rows.SumRecord{State: rows.SumVerified, ZipHash: zipHash, ModHash: modHash, Database: l.vkey}); c.code == "" && rec != want {
				t.Errorf("the record is %+v, want %+v", rec, want)
			}
			if c.code != "" && rec != (rows.SumRecord{}) {
				t.Errorf("a refused lookup gave the record %+v", rec)
			}
			if head, _ := tw.SumHead(t.Context(), l.vkey); (len(head) > 0) != (c.code == "") {
				t.Errorf("the tree head kept is %q", head)
			}
		})
	}

	keys := knownKeys("sum.golang.org")
	if len(keys) != 2 {
		t.Fatalf("%d keys of sum.golang.org, want the ML-DSA-44 and the Ed25519 one", len(keys))
	}
	for _, k := range keys {
		if v, err := note.NewVerifier(k); err != nil || v.Name() != "sum.golang.org" {
			t.Errorf("the key %.40s…: %v", k, err)
		}
	}
	db, _, err := databaseOf(settings{Database: "sum.golang.org"})
	if err != nil || db.Key != keys[1] || len(db.Further) != 1 || db.Further[0].KeyHash() != 0xc987407f {
		t.Errorf("sum.golang.org is read as %.60s… with %d further keys: %v", db.Key, len(db.Further), err)
	}
	if db, _, err := databaseOf(settings{Database: keys[1]}); err != nil || len(db.Further) != 0 {
		t.Errorf("a database named by its key is checked with %d further keys: %v", len(db.Further), err)
	}
}

// TestR_GO_012_ARecordStandsOnlyForThePlanItWasTakenUnder: over a fake log and the remote's own settings, a version recorded notChecked
// before the remote named its database is looked up at its next fetch and recorded verified, a record of another database, of another key
// of the same name or of the name alone is looked up in the remote's, once, and an absence is asked again once the remote's negative period (600 s) has passed; a fill that finds no record of the
// remote's database is refused (R-GO-012). The plan's rule is Q-GO-45's. Milliseconds; no file stored.
func TestR_GO_012_ARecordStandsOnlyForThePlanItWasTakenUnder(t *testing.T) {
	const lib = "git.example.com/acme/lib"
	zipHash, modHash := "h1:"+strings.Repeat("A", 43)+"=", "h1:"+strings.Repeat("B", 43)+"="
	l := newFakeLog(t)
	l.hold(lib, "v1.0.0", zipHash, modHash)
	h, tw := sumHost(t, l, repository.ChecksumVerifyIfAvailable, "")
	rc := formats.RemoteContext{Repo: h.Repo(), Data: tw}
	zip := coord{module: lib, version: "v1.0.0", kind: kindZip}
	record := func() rows.SumRecord {
		t.Helper()
		r, _, err := tw.SumRecord(t.Context(), nil, 1, lib, "v1.0.0")
		if err != nil {
			t.Fatal(err)
		}
		return r
	}

	// What a fill recorded while the remote named no database.
	if err := tw.AddSumRecord(t.Context(), nil, 1, lib, "v1.0.0", rows.SumRecord{State: rows.SumUnchecked}); err != nil {
		t.Fatal(err)
	}
	if err := checkRecorded(t.Context(), rc, zip, zipHash); codeOf(err) != errs.CodeUpstreamError {
		t.Errorf("a fill over a notChecked record of a remote that now names a database: %v, want upstream_error", err)
	}
	if err := gate(t, h, lib, "v1.0.0"); err != nil {
		t.Fatal(err)
	}
	if r := record(); r.State != rows.SumVerified || r.ZipHash != zipHash || r.Database != l.vkey || l.lookups.Load() != 1 {
		t.Fatalf("after the database was set: the record %+v after %d lookups, want verified after one", r, l.lookups.Load())
	}
	if err := checkRecorded(t.Context(), rc, zip, zipHash); err != nil {
		t.Errorf("the fill of the bytes the log announces: %v", err)
	}

	// A record another database gave.
	for i, other := range []string{"sum.other.test", sumKey(t, l.name), l.name} {
		r := rows.SumRecord{State: rows.SumVerified, ZipHash: zipHash, ModHash: modHash, Database: other}
		if err := tw.PutSumRecord(t.Context(), nil, 1, lib, "v1.0.0", r); err != nil {
			t.Fatal(err)
		}
		for range 2 {
			if err := gate(t, h, lib, "v1.0.0"); err != nil || record().Database != l.vkey || l.lookups.Load() != int32(2+i) {
				t.Fatalf("a record of %s: %v, the record %+v after %d lookups, want the remote's after %d", other, err, record(), l.lookups.Load(), 2+i)
			}
		}
	}

	// An absence: it stands for the negative period, then the database is asked whether it learned the version.
	if err := gate(t, h, lib, "v1.5.0"); err != nil || l.lookups.Load() != 5 {
		t.Fatalf("a version the log lacks: %v after %d lookups", err, l.lookups.Load())
	}
	if err := gate(t, h, lib, "v1.5.0"); err != nil || l.lookups.Load() != 5 {
		t.Fatalf("the absence within its period: %v after %d lookups, want none more", err, l.lookups.Load())
	}
	tw.mu.Lock()
	r := tw.sums[vkey{1, lib, "v1.5.0"}]
	r.RecordedAt = r.RecordedAt.Add(-601 * time.Second)
	tw.sums[vkey{1, lib, "v1.5.0"}] = r
	tw.mu.Unlock()
	if err := checkRecorded(t.Context(), rc, coord{module: lib, version: "v1.5.0", kind: kindZip}, "h1:x"); err != nil {
		t.Errorf("a fill that started within the absence's period: %v", err)
	}
	l.hold(lib, "v1.5.0", "h1:"+strings.Repeat("C", 43)+"=", "h1:"+strings.Repeat("D", 43)+"=")
	if err := gate(t, h, lib, "v1.5.0"); err != nil || l.lookups.Load() != 6 {
		t.Fatalf("the absence past its period: %v after %d lookups, want one more", err, l.lookups.Load())
	}
	if r, _, _ := tw.SumRecord(t.Context(), nil, 1, lib, "v1.5.0"); r.State != rows.SumVerified {
		t.Errorf("a version the log learned is recorded %+v, want verified", r)
	}
}

// storedRemote is a remote whose cache holds every file it is asked for, an item with the SHA-256 sha256.
type storedRemote struct {
	*formattest.MemRemote
	sha256 []byte
}

func (r storedRemote) Cached(context.Context, *formats.Request, formats.Path) (formats.Item, bool, error) {
	return formats.Item{Digests: formats.Digests{SHA256: r.sha256}}, true, nil
}

// TestR_GO_012_AStoredFileTheDatabaseContradictsWritesTheSecurityEvent: a stored zip whose h1: hash the log contradicts, looked up once
// the remote names a database, is refused and asks the host for the security event a contradicted fill writes, with its path and the
// stored item's SHA-256 (R-GO-012, R-REPO-041, Q-GO-45); nothing is recorded. A fake log, one version row; well under 0.1 s.
func TestR_GO_012_AStoredFileTheDatabaseContradictsWritesTheSecurityEvent(t *testing.T) {
	const lib = "git.example.com/acme/lib"
	l := newFakeLog(t)
	l.hold(lib, "v1.0.0", "h1:"+strings.Repeat("A", 43)+"=", "h1:"+strings.Repeat("B", 43)+"=")
	mem := &formattest.MemRemote{Queries: l.query}
	sum := []byte{0xde, 0xad, 0xbe, 0xef}
	o := hostOptions()
	o.Class, o.RemoteURL, o.Remote = formats.Remote, kitUpstream, storedRemote{MemRemote: mem, sha256: sum}
	o.Document = map[string]any{
		"go":        map[string]any{"checksumDatabase": l.vkey + " https://" + l.name + "/"},
		"integrity": map[string]any{"checksumPolicy": repository.ChecksumVerifyIfAvailable},
	}
	h := formattest.NewHost(New(), o)
	tw := twinOf(h)
	stored := rows.Version{RepoID: 1, Module: lib, Folded: lib, Version: "v1.0.0", ZipHash: "h1:" + strings.Repeat("Z", 43) + "=", ModHash: "h1:mod"}
	if err := tw.PutVersion(t.Context(), nil, stored); err != nil {
		t.Fatal(err)
	}
	if err := gate(t, h, lib, "v1.0.0"); codeOf(err) != errs.CodeUpstreamIntegrityMismatch {
		t.Fatalf("the contradicted stored zip: %v, want upstream_integrity_mismatch", err)
	}
	p, _ := ZipPath(lib, "v1.0.0")
	if got := mem.MismatchesSeen(); len(got) != 1 || got[0].Path != p || !bytes.Equal(got[0].SHA256, sum) {
		t.Errorf("the mismatches the host was told of: %+v, want one of %s with the stored item's SHA-256", got, p)
	}
	if r, ok, _ := tw.SumRecord(t.Context(), nil, 1, lib, "v1.0.0"); ok {
		t.Errorf("the contradicted version is recorded %+v, want no record", r)
	}
}

// storedFiles is a remote whose cache holds the files at its keys alone, each an item with that SHA-256; nil is one whose object the
// store lost.
type storedFiles struct {
	*formattest.MemRemote
	files map[string][]byte
}

func (r storedFiles) Cached(_ context.Context, _ *formats.Request, p formats.Path) (formats.Item, bool, error) {
	sum, ok := r.files[p.Path]
	switch {
	case !ok:
		return formats.Item{}, false, nil
	case sum == nil:
		return formats.Item{}, false, errs.E(errs.Unavailable, errs.CodeContentUnavailable, "lost")
	}
	return formats.Item{Digests: formats.Digests{SHA256: sum}}, true, nil
}

// TestR_GO_012_ALookupVerifiesTheVersionAsAWhole: a lookup for a version's .mod compares the stored .zip as well (R-GO-012, Q-GO-10792): one
// the database contradicts refuses the request, writes the security event of the .zip and records nothing; one with the announced hash, one
// the remote does not hold and one whose object is lost leave the version verified. A .zip whose own hash is not its verified record's is
// looked up again. A fake log, one version row; milliseconds.
func TestR_GO_012_ALookupVerifiesTheVersionAsAWhole(t *testing.T) {
	const lib = "git.example.com/acme/lib"
	announced := "h1:" + strings.Repeat("A", 43) + "="
	zip, _ := ZipPath(lib, "v1.0.0")
	mod, _ := ModPath(lib, "v1.0.0")
	sum := []byte{0xde, 0xad, 0xbe, 0xef}
	for _, c := range []struct {
		name   string
		files  map[string][]byte
		row    string // the h1: hash of the version's row
		zip    bool   // the .zip is asked for, and the version has a verified record
		code   string // "" admits the .mod
		events int
	}{
		{name: "the stored zip has another hash", files: map[string][]byte{zip: sum}, row: "h1:other", code: errs.CodeUpstreamIntegrityMismatch, events: 1},
		{name: "the stored zip has the announced hash", files: map[string][]byte{zip: sum}, row: announced},
		{name: "the zip is not stored", row: "h1:other"},
		{name: "the zip's object is lost", files: map[string][]byte{zip: nil}, row: "h1:other"},
		{name: "the stored zip has another hash than its record", files: map[string][]byte{zip: sum}, row: "h1:other", zip: true, code: errs.CodeUpstreamIntegrityMismatch, events: 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			l := newFakeLog(t)
			l.hold(lib, "v1.0.0", announced, "h1:"+strings.Repeat("B", 43)+"=")
			mem := &formattest.MemRemote{Queries: l.query}
			o := hostOptions()
			o.Class, o.RemoteURL, o.Remote = formats.Remote, kitUpstream, storedFiles{MemRemote: mem, files: c.files}
			o.Document = map[string]any{
				"go":        map[string]any{"checksumDatabase": l.vkey + " https://" + l.name + "/"},
				"integrity": map[string]any{"checksumPolicy": repository.ChecksumRequire},
			}
			h := formattest.NewHost(New(), o)
			tw := twinOf(h)
			if err := tw.PutVersion(t.Context(), nil, rows.Version{RepoID: 1, Module: lib, Folded: lib, Version: "v1.0.0", ZipHash: c.row, ModHash: "h1:mod"}); err != nil {
				t.Fatal(err)
			}
			asked := mod
			if c.zip {
				asked = zip
				r := rows.SumRecord{State: rows.SumVerified, ZipHash: announced, ModHash: "h1:" + strings.Repeat("B", 43) + "=", Database: l.vkey}
				if err := tw.PutSumRecord(t.Context(), nil, 1, lib, "v1.0.0", r); err != nil {
					t.Fatal(err)
				}
			}
			rq, err := h.NewRequest(t.Context(), http.MethodGet, asked, nil)
			if err != nil {
				t.Fatal(err)
			}
			_, err = remoteAdapter{}.BeforeArtifact(t.Context(), h, rq, formats.Path{Path: asked})
			if codeOf(err) != c.code {
				t.Fatalf("%s: %v, want the code %q", asked, err, c.code)
			}
			if r, ok, _ := tw.SumRecord(t.Context(), nil, 1, lib, "v1.0.0"); ok != (c.code == "" || c.zip) {
				t.Errorf("the record is %+v, %v", r, ok)
			}
			got := mem.MismatchesSeen()
			if len(got) != c.events || c.events == 1 && (got[0].Path != zip || !bytes.Equal(got[0].SHA256, sum)) {
				t.Errorf("the mismatches the host was told of: %+v, want %d of %s", got, c.events, zip)
			}
		})
	}
}

// TestR_GO_012_RequireSaysWhyAStoredVersionIsNotServed: under require, a stored zip whose lookup the request may not make is refused with
// the reason (R-GO-012, Q-GO-5321): 403 populate_not_permitted for a caller who may not fill and for a remote set to offline, the rules'
// own refusal for a module they hold back; nothing is recorded. One version row; milliseconds.
func TestR_GO_012_RequireSaysWhyAStoredVersionIsNotServed(t *testing.T) {
	const lib = "git.example.com/acme/lib"
	for _, c := range []struct {
		name, mode, code, words string
		rules                   *formattest.DeliveryRules
	}{
		{name: "a caller who may not fill", mode: "online", code: errs.CodePopulateNotPermitted, words: "this request may not make the repository ask it"},
		{name: "a remote set to offline", mode: "offline", code: errs.CodePopulateNotPermitted, words: "once the repository is online"},
		{
			name: "a module the rules hold back", mode: "online", code: errs.CodeNotAllowedInRepository, words: "is not allowed in",
			rules: &formattest.DeliveryRules{Mode: rc.AllExceptBlocked, Rules: []rules.Rule{{Kind: rc.KindPackage, Name: lib, Effect: rc.Block}}},
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			l := newFakeLog(t)
			o := hostOptions()
			// Without Queries the fake answers a query as a remote that may not ask does.
			o.Class, o.RemoteURL, o.Remote, o.Delivery = formats.Remote, kitUpstream, storedRemote{MemRemote: &formattest.MemRemote{}}, c.rules
			o.Document = map[string]any{
				"go":           map[string]any{"checksumDatabase": l.vkey + " https://" + l.name + "/"},
				"integrity":    map[string]any{"checksumPolicy": repository.ChecksumRequire},
				"availability": map[string]any{"mode": c.mode},
			}
			h := formattest.NewHost(New(), o)
			tw := twinOf(h)
			if err := tw.PutVersion(t.Context(), nil, rows.Version{RepoID: 1, Module: lib, Folded: lib, Version: "v1.0.0", ZipHash: "h1:zip", ModHash: "h1:mod"}); err != nil {
				t.Fatal(err)
			}
			err := gate(t, h, lib, "v1.0.0")
			if e, ok := errs.As(err); !ok || e.Code != c.code || !strings.Contains(e.Detail, c.words) {
				t.Errorf("the stored zip: %v, want %s with %q", err, c.code, c.words)
			}
			if r, ok, _ := tw.SumRecord(t.Context(), nil, 1, lib, "v1.0.0"); ok {
				t.Errorf("the refusal recorded %+v", r)
			}
		})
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
