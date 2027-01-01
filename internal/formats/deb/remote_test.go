package deb

import (
	"bytes"
	"context"
	"encoding/hex"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/deb/release"
	"github.com/guided-traffic/quader/internal/formats/deb/rows"
	"github.com/guided-traffic/quader/internal/openpgp"
)

func TestAnalyzeRemoteSaysWhatEachPathOfAnArchiveIs(t *testing.T) {
	hex := strings.Repeat("a", 64)
	for path, want := range map[string]remoteKind{
		"dists/stable/InRelease":                                 rkRelease,
		"dists/stable/updates/Release.gpg":                       rkRelease,
		"dists/stable/main/binary-amd64/Packages.xz":             rkIndex,
		"dists/stable/main/Contents-amd64.gz":                    rkIndex,
		"dists/stable/main/i18n/Translation-en.xz":               rkIndex,
		"dists/stable/main/binary-amd64/Packages.diff/Index":     rkIndex,
		"dists/stable/main/binary-amd64/Packages.diff/2026-x.gz": rkPatch,
		"dists/stable/main/binary-amd64/by-hash/SHA256/" + hex:   rkByHash,
		"dists/stable/main/binary-amd64/by-hash/MD5Sum/" + hex:   rkNoHash,
		"dists/stable/main/binary-amd64/by-hash/SHA1/" + hex:     rkNoHash,
		"dists/stable":                          rkNone,
		"pool/main/h/hello/hello_1.0_amd64.deb": rkContent,
		"binary/InRelease":                      rkRelease,
		"InRelease":                             rkRelease,
		"binary/Packages.gz":                    rkIndex,
		"binary/Packages.diff/Index":            rkIndex,
		"binary/Packages.diff/patch.gz":         rkPatch,
		"binary/hello_1.0_all.deb":              rkContent,
	} {
		if got := analyzeRemote(path).kind; got != want {
			t.Errorf("%s = %d, want %d", path, got, want)
		}
	}
	rp := analyzeRemote("dists/stable/updates/InRelease")
	if rp.dir != "dists/stable/updates" || rp.doc != FileInRelease || suiteOf(rp.dir) != "stable/updates" {
		t.Errorf("release path = %+v", rp)
	}
	if rp := analyzeRemote("dists/stable/main/binary-amd64/by-hash/SHA256/" + hex); rp.digest != hex || rp.algo != "SHA256" {
		t.Errorf("by-hash path = %+v", rp)
	}
}

func TestDirCandidatesAreTheDirectoriesAbovePathTheShortestFirst(t *testing.T) {
	got := dirCandidates("dists/stable/updates/main/binary-amd64/Packages.gz")
	want := []string{"dists/stable", "dists/stable/updates", "dists/stable/updates/main", "dists/stable/updates/main/binary-amd64"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("dists = %v", got)
	}
	got = dirCandidates("dists/a/b/c/d/e/f/Packages")
	if strings.Join(got, "|") != "dists/a|dists/a/b|dists/a/b/c|dists/a/b/c/d" {
		t.Errorf("dists beyond a suite = %v", got)
	}
	got = dirCandidates("a/b/Packages.gz")
	if strings.Join(got, "|") != "a/b" {
		t.Errorf("flat = %q", got)
	}
	if got := dirCandidates("a/b/Packages.diff/Index"); len(got) != 1 || got[0] != "a/b" {
		t.Errorf("flat pdiff = %q", got)
	}
	if got := dirCandidates("Packages.gz"); len(got) != 1 || got[0] != "" {
		t.Errorf("flat root = %q", got)
	}
}

func remoteContext(t *testing.T, base, keys string) formats.RemoteContext {
	t.Helper()
	u, err := url.Parse(base)
	if err != nil {
		t.Fatal(err)
	}
	member := `{}`
	if keys != "" {
		member = `{"upstreamKeys":` + jsonString(keys) + `}`
	}
	return formats.RemoteContext{Upstream: u, Settings: []byte(member)}
}

func jsonString(s string) string {
	return `"` + strings.NewReplacer("\n", `\n`, `"`, `\"`).Replace(s) + `"`
}

func TestUpstreamRequestIsThePathBelowTheUpstreamURL(t *testing.T) {
	a := New().Remote()
	for _, c := range []struct{ base, path, want string }{
		{"https://deb.example/debian/", "dists/stable/InRelease", "https://deb.example/debian/dists/stable/InRelease"},
		{"https://deb.example/debian", "pool/main/libx/libxml2/libxml2-utils_2.9.14+dfsg-1.3_amd64.deb", "https://deb.example/debian/pool/main/libx/libxml2/libxml2-utils_2.9.14+dfsg-1.3_amd64.deb"},
		{"http://127.0.0.1:8080/flat/", "binary/Packages.gz", "http://127.0.0.1:8080/flat/binary/Packages.gz"},
	} {
		req, err := a.UpstreamRequest(context.Background(), remoteContext(t, c.base, ""), formats.Path{Path: c.path}, "")
		if err != nil || req.URL.String() != c.want || req.Method != http.MethodGet {
			t.Errorf("%s + %s = %v, %v", c.base, c.path, req, err)
		}
	}
	if _, err := a.UpstreamRequest(context.Background(), remoteContext(t, "https://x/", ""), formats.Path{Path: "dists"}, ""); err == nil {
		t.Error("a path outside the layout was mapped")
	}
}

func TestRewriteIsTheIdentityAndExpectsNoWebPages(t *testing.T) {
	a := New().Remote()
	doc := []byte("-----BEGIN PGP SIGNED MESSAGE-----\n\nbytes")
	out, err := a.Rewrite(context.Background(), formats.RemoteContext{}, formats.Path{Path: "dists/stable/InRelease"}, doc, nil)
	if err != nil || !bytes.Equal(out, doc) {
		t.Errorf("Rewrite changed the document: %v", err)
	}
	for mt, want := range map[string]bool{"text/plain": true, "application/x-xz": true, "application/octet-stream": true, "text/html; charset=utf-8": false} {
		if got := a.ExpectsType(formats.Path{Path: "dists/stable/main/binary-amd64/Packages.xz"}, mt); got != want {
			t.Errorf("ExpectsType(%s) = %v", mt, got)
		}
	}
}

// release is a Release document that the tests sign.
func releaseText(date time.Time, suite string) []byte {
	return []byte("Origin: test\nSuite: " + suite + "\nCodename: " + suite + "\nDate: " + date.UTC().Format("Mon, 02 Jan 2006 15:04:05 UTC") +
		"\nSHA256:\n " + strings.Repeat("0", 63) + "1 10 main/binary-amd64/Packages.gz\n")
}

func signedBy(t *testing.T, doc []byte) (inrelease []byte, armored string) {
	t.Helper()
	now := time.Now()
	secret, public, _, err := openpgp.Generate("test", now.Add(-2*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	key, err := openpgp.ParseSecret(secret, nil, now, openpgp.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	inrelease, err = openpgp.ClearSign(doc, []*openpgp.Key{key}, now.Add(-time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	return inrelease, string(public)
}

func prepare(t *testing.T, keys, path string, doc []byte) (formats.Prepared, error) {
	t.Helper()
	return New().Remote().PrepareFill(context.Background(), remoteContext(t, "https://deb.example/debian/", keys), formats.Path{Path: path}, "", bytes.NewReader(doc), int64(len(doc)))
}

func codeOf(err error) string {
	if e, ok := errs.As(err); ok {
		return e.Code
	}
	return ""
}

func TestPrepareFillChecksAReleaseBeforeItIsStored(t *testing.T) {
	now := time.Now()
	good, keys := signedBy(t, releaseText(now.Add(-time.Minute), "stable"))
	// With keys: a verified release of the requested suite is prepared, with the fingerprint that verified it.
	p, err := prepare(t, keys, "dists/stable/InRelease", good)
	if err != nil {
		t.Fatal(err)
	}
	rf, ok := p.Data.(*releaseFill)
	if !ok || rf.signer == "" || !rf.checks.keys.Set() || rf.dir != "dists/stable" || rf.rel.Suite != "stable" {
		t.Errorf("prepared = %+v", p.Data)
	}
	// Another suite's release is refused, a foreign key is a signature failure with its label, and nothing is stored.
	if _, err := prepare(t, keys, "dists/testing/InRelease", good); codeOf(err) != errs.CodeDebReleaseInvalid {
		t.Errorf("another suite: %v", err)
	}
	_, other := signedBy(t, releaseText(now, "stable"))
	_, err = prepare(t, other, "dists/stable/InRelease", good)
	if codeOf(err) != errs.CodeDebUpstreamSignatureInvalid || release.SignatureReason(err) == "" {
		t.Errorf("foreign key: %v (reason %q)", err, release.SignatureReason(err))
	}
	// A key of the set that is too weak to trust is named in the answer (Q-DEB-1320).
	weak := releaseError(&openpgp.VerifyError{Reason: openpgp.ReasonWeakKey, Detail: `the key "Old" is too weak`}, rows.UpstreamKeys{Armored: "keys"})
	if codeOf(weak) != errs.CodeDebUpstreamSignatureInvalid || !strings.Contains(weak.Error(), `the key "Old" is too weak`) || release.SignatureReason(weak) != "weak_key" {
		t.Errorf("a weak key of the set: %v", weak)
	}
	// So is an RSA key above 8192 bits (Q-SIG-68460).
	large := releaseError(&openpgp.VerifyError{Reason: openpgp.ReasonLargeKey, Detail: `the key "Long" is larger`}, rows.UpstreamKeys{Armored: "keys"})
	if !strings.Contains(large.Error(), `the key "Long" is larger`) || release.SignatureReason(large) != "large_key" {
		t.Errorf("a large key of the set: %v", large)
	}
	// Without keys the structure is read and nothing is verified: the foreign signature is stored.
	if p, err = prepare(t, "", "dists/stable/InRelease", good); err != nil || p.Data.(*releaseFill).signer != "" {
		t.Errorf("without keys: %v", err)
	}
	// A document that is no release is refused with or without keys; one that is longer than 16 MiB too.
	if _, err := prepare(t, "", "dists/stable/InRelease", []byte("garbage")); codeOf(err) != errs.CodeDebReleaseInvalid {
		t.Errorf("garbage: %v", err)
	}
	// R-CUR-034: the 16 MiB are Quader's bound, by the Content-Length or, without one, where the read passed them; nothing is held.
	rp := formats.Path{Path: "dists/stable/InRelease"}
	long := &http.Response{StatusCode: http.StatusOK, ContentLength: release.MaxBytes + 1, Body: http.NoBody}
	if b, ok := errs.BoundOf(remoteAdapter{}.AcceptResponse(rp, long)); !ok || b.Limit != release.MaxBytes || b.Value != release.MaxBytes+1 {
		t.Errorf("a release announced at 16 MiB and a byte: the bound %+v (%t)", b, ok)
	}
	unannounced := &http.Response{StatusCode: http.StatusOK, ContentLength: -1, Body: io.NopCloser(io.LimitReader(zeroReader{}, release.MaxBytes+1))}
	if err := (remoteAdapter{}).AcceptResponse(rp, unannounced); err != nil {
		t.Fatalf("a release without a length: %v", err)
	}
	_, err = io.Copy(io.Discard, unannounced.Body)
	if b, ok := errs.BoundOf(err); codeOf(err) != errs.CodeDebReleaseInvalid || !ok || b.Limit != release.MaxBytes || b.Value <= release.MaxBytes {
		t.Errorf("a release without a length read past 16 MiB: %v, the bound %+v (%t)", err, b, ok)
	}
	expired, k2 := signedBy(t, append(releaseText(now.Add(-time.Minute), "stable"), []byte("Valid-Until: Mon, 02 Jan 2006 15:04:05 UTC\n")...))
	if _, err := prepare(t, k2, "dists/stable/InRelease", expired); codeOf(err) != errs.CodeDebReleaseInvalid {
		t.Errorf("expired Valid-Until: %v", err)
	}
	// A plain Release parses; a Release.gpg owns nothing to prepare.
	if p, err := prepare(t, keys, "dists/stable/Release", releaseText(now, "stable")); err != nil || p.Data.(*releaseFill).signer != "" {
		t.Errorf("Release: %v", err)
	}
	if p, err := prepare(t, keys, "dists/stable/Release.gpg", []byte("sig")); err != nil || p.Data != nil {
		t.Errorf("Release.gpg: %v", err)
	}
	// An index is no release: PrepareFill reads nothing of it.
	if p, err := prepare(t, keys, "dists/stable/main/binary-amd64/Packages.gz", []byte("x")); err != nil || p.Data != nil {
		t.Errorf("index: %v", err)
	}
}

func TestRemoteClassBringsTheAdapterAndTheCapabilities(t *testing.T) {
	f := New()
	if f.Remote() == nil {
		t.Fatal("the remote class is not registered")
	}
	if _, ok := f.Remote().(formats.FactsGate); !ok {
		t.Error("the adapter has no facts gate")
	}
	if _, ok := f.Remote().(formats.NameServer); !ok {
		t.Error("the adapter has no name server")
	}
	if _, ok := f.Remote().(formats.Revalidator); !ok {
		t.Error("the adapter has no revalidator")
	}
	key := f.ServeFactsKey(formats.RepoRef{Class: formats.Remote}, formats.Path{Path: "pool/main/h/hello/hello_1.0_amd64.deb"})
	if key.Kind != formats.ServeDebRemote {
		t.Errorf("a pool file reads the kind %q", key.Kind)
	}
	if k := f.ServeFactsKey(formats.RepoRef{Class: formats.Remote}, formats.Path{Path: "dists/stable/InRelease"}); !k.Zero() {
		t.Errorf("a release document reads %q", k.Kind)
	}
}

// flatReleases is the data port of a remote that stored the release of every directory it is asked about, and records the parses a
// fill enqueues ("<dir>|<index>").
type flatReleases struct {
	restStore
	enqueued *[]string
}

func (flatReleases) Releases(_ context.Context, repoID int64, dirs []string) ([]rows.Release, error) {
	out := make([]rows.Release, 0, len(dirs))
	for _, d := range dirs {
		out = append(out, rows.Release{RepoID: repoID, Dir: d, Document: rows.DocInRelease, ByHash: true})
	}
	return out, nil
}

func (s flatReleases) EnqueueParse(_ context.Context, _ formats.Tx, _ int64, dir, index string) error {
	*s.enqueued = append(*s.enqueued, dir+"|"+index)
	return nil
}

// TestR_DEB_021_AFlatDirectorysByHashPathIsAByHashFileOfTheRemote: APT 2.6.2, 2.8.4 and 3.0.4 ask a flat directory whose release says
// Acquire-By-Hash for its index by hash, <dir>/by-hash/SHA512/<hex> and ./by-hash/SHA512/<hex> at the flat root (formats/debian.md
// Q-DEB-162). Such a path is a by-hash file as one below dists/ is: the gate announces the digest of its path, whatever the checksum
// policy, its release directory is the directory that holds by-hash/, and its fill enqueues the parse of that directory's Packages; a
// by-hash path of MD5Sum or SHA1 is served by no archive, and one of another algorithm is outside the layout. Unit, microseconds, no
// data.
func TestR_DEB_021_AFlatDirectorysByHashPathIsAByHashFileOfTheRemote(t *testing.T) {
	h256, h512 := strings.Repeat("ab", 32), strings.Repeat("cd", 64)
	a := remoteAdapter{}
	for _, c := range []struct {
		path, dir, algo string
		kind            remoteKind
	}{
		{"binary/by-hash/SHA512/" + h512, "binary", "SHA512", rkByHash},
		{"binary/by-hash/SHA256/" + h256, "binary", HashSHA256, rkByHash},
		{"by-hash/SHA512/" + h512, "", "SHA512", rkByHash},
		{"a/b/by-hash/SHA256/" + h256, "a/b", HashSHA256, rkByHash},
		{"binary/by-hash/MD5Sum/" + h256, "", "", rkNoHash},
		{"binary/by-hash/SHA1/" + h256, "", "", rkNoHash},
		{"binary/by-hash/SHA384/" + h256, "", "", rkNone},
		{"binary/by-hash/SHA256/" + h256[:10], "", "", rkNone},
	} {
		rp := analyzeRemote(c.path)
		if rp.kind != c.kind || rp.algo != c.algo {
			t.Errorf("%s: kind %d algo %q, want %d %q", c.path, rp.kind, rp.algo, c.kind, c.algo)
		}
		if c.kind != rkByHash {
			continue
		}
		if got := dirCandidates(c.path); len(got) != 1 || got[0] != c.dir {
			t.Errorf("%s: release directories %q, want %q", c.path, got, c.dir)
		}
		if !a.AddressedByDigest(formats.Path{Path: c.path}) {
			t.Errorf("%s: not addressed by its digest", c.path)
		}
		d, err := a.BeforeArtifact(context.Background(), nil, nil, formats.Path{Path: c.path})
		if err != nil {
			t.Fatalf("%s: gate: %v", c.path, err)
		}
		if got := hex.EncodeToString(append(d.SHA256, d.SHA512...)); got != rp.digest {
			t.Errorf("%s: the gate announces %s", c.path, got)
		}
	}

	var enqueued []string
	port := flatReleases{enqueued: &enqueued}
	for _, p := range []string{"binary/by-hash/SHA512/" + h512, "by-hash/SHA256/" + h256} {
		c := formats.CommitEvent{Origin: formats.OriginFill, Repo: formats.RepoRef{ID: 3, Class: formats.Remote, Format: ID}, Path: formats.Path{Path: p}, Data: port}
		if err := New().OnCommit(context.Background(), nil, c); err != nil {
			t.Fatalf("%s: %v", p, err)
		}
	}
	if want := []string{"binary|Packages", "|Packages"}; !slices.Equal(enqueued, want) {
		t.Errorf("the fills enqueued %q, want %q", enqueued, want)
	}
}
