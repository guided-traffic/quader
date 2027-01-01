package hex

import (
	"bytes"
	"context"
	"crypto/rsa"
	"crypto/sha256"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/hex/hextest"
	"github.com/guided-traffic/quader/internal/formats/hex/registry"
	"github.com/guided-traffic/quader/internal/repository"
)

// signedReads reads a registry resource of a host over the twin and counts what each read cost the repository's key (Q-HEX-117).
type signedReads struct {
	t  *testing.T
	h  *formattest.Host
	tw *twin
	// signs is the twin's count after the last read.
	signs int
}

func newSignedReads(t *testing.T, h *formattest.Host) *signedReads {
	tw := h.FormatData(ID).(*twin)
	return &signedReads{t: t, h: h, tw: tw, signs: tw.signed()}
}

// read sends GET of p with If-None-Match etag ("" for none) and returns the answer and how many signatures it made.
func (s *signedReads) read(p, etag string) (*formattest.Response, int) {
	s.t.Helper()
	r, err := s.h.Serve(context.Background(), http.MethodGet, p, nil, false, func(r *http.Request) {
		if etag != "" {
			r.Header.Set("If-None-Match", etag)
		}
	})
	if err != nil {
		s.t.Fatal(err)
	}
	before := s.signs
	s.signs = s.tw.signed()
	return r, s.signs - before
}

// payloadOf verifies an answer with the key and returns the payload it signs.
func payloadOf(t *testing.T, r *formattest.Response, key *rsa.PrivateKey) []byte {
	t.Helper()
	if r.Code != http.StatusOK {
		t.Fatalf("%d %s", r.Code, r.Body.String())
	}
	p, err := registry.OpenRSA(r.Body.Bytes(), &key.PublicKey, registry.DefaultLimits())
	if err != nil {
		t.Fatalf("the resource does not verify with the repository's key: %v", err)
	}
	return p
}

// TestR_HEX_012_AResourceIsSignedOncePerInput: packages/<name> is signed at its first read and served from the rendition thereafter with
// the same bytes and ETag; a matching If-None-Match is 304 without a signature, also after the replica evicted the rendition, and the read
// after the eviction signs again into the same bytes. A change that leaves the package's rows as they were (another package's publish, a
// documentation) signs nothing and keeps the ETag; each event that changes them gives a new ETag, a 200 to the old one and one signature:
// a publish, a retirement, its new message, a revert, the malware gate's hold, the trash, a deletion for good and the promotion of the
// repository's key, whose resource verifies with the new key alone. The unretirement brings back the first rows: the first ETag and its
// rendition. Tarballs of a few hundred bytes, under 0.2 s.
func TestR_HEX_012_AResourceIsSignedOncePerInput(t *testing.T) {
	h := newHost(t)
	s := newSignedReads(t, h)
	tw := s.tw
	for _, v := range []string{"0.1.0", "0.2.0", "0.3.0", "0.4.0"} {
		if err := seedRelease("acme_tiny", v)(h); err != nil {
			t.Fatal(err)
		}
	}
	if err := seedRelease("acme_base", "1.0.0")(h); err != nil {
		t.Fatal(err)
	}
	pkg := PackagePath("acme_tiny")

	first, n := s.read(pkg, "")
	etag := first.Header().Get("ETag")
	if first.Code != http.StatusOK || n != 1 || etag == "" {
		t.Fatalf("the first read: %d, %d signatures, ETag %q", first.Code, n, etag)
	}
	if again, n := s.read(pkg, ""); n != 0 || !bytes.Equal(again.Body.Bytes(), first.Body.Bytes()) || again.Header().Get("ETag") != etag {
		t.Fatalf("the second read signed %d times or gave other bytes", n)
	}
	if r, n := s.read(pkg, etag); r.Code != http.StatusNotModified || n != 0 {
		t.Fatalf("a conditional read: %d, %d signatures", r.Code, n)
	}
	h.ForgetRenditions()
	if r, n := s.read(pkg, etag); r.Code != http.StatusNotModified || n != 0 {
		t.Fatalf("a conditional read after the eviction: %d, %d signatures", r.Code, n)
	}
	if r, n := s.read(pkg, ""); n != 1 || !bytes.Equal(r.Body.Bytes(), first.Body.Bytes()) || r.Header().Get("ETag") != etag {
		t.Fatalf("the read after the eviction: %d signatures, the same bytes %v", n, bytes.Equal(r.Body.Bytes(), first.Body.Bytes()))
	}

	for name, change := range map[string]func(*formattest.Host) error{
		"another package's publish": seedRelease("acme_base", "1.1.0"),
		"a release's documentation": seedDocs("acme_tiny", "0.2.0", "<h1>tiny</h1>"),
	} {
		if err := change(h); err != nil {
			t.Fatal(err)
		}
		if r, n := s.read(pkg, ""); n != 0 || r.Header().Get("ETag") != etag {
			t.Errorf("%s: %d signatures, ETag %q, want none and %q", name, n, r.Header().Get("ETag"), etag)
		}
	}

	retire := "api/packages/acme_tiny/releases/0.1.0/retire"
	row := func(version string) *twinRow { return &tw.releases[tw.find(h.Ref().ID, "acme_tiny", version)] }
	key := testKey()
	firstETag := etag
	for _, e := range []struct {
		name   string
		change func(*formattest.Host) error
		// again is an event that brings back an input read before: its rendition, without a signature.
		again string
	}{
		{name: "a publish", change: seedRelease("acme_tiny", "0.5.0")},
		{name: "a retirement", change: done(http.StatusNoContent, http.MethodPost, retire, retireBody("security", "CVE-2026-1"))},
		{name: "the retirement's new message", change: done(http.StatusNoContent, http.MethodPost, retire, retireBody("security", "CVE-2026-2"))},
		{name: "a revert", change: done(http.StatusNoContent, http.MethodDelete, "api/packages/acme_tiny/releases/0.5.0", nil)},
		{name: "an unretirement", change: done(http.StatusNoContent, http.MethodDelete, retire, nil), again: firstETag},
		{name: "the malware gate's hold", change: func(*formattest.Host) error { row("0.4.0").infected = true; return nil }},
		// The store leaves a release whose tarball is in the trash out; the twin knows no trash and drops the tarball.
		{name: "the trash", change: func(*formattest.Host) error { row("0.3.0").ItemID = 0; return nil }},
		{name: "a deletion for good", change: func(h *formattest.Host) error {
			return tw.DropRelease(context.Background(), nil, h.Ref().ID, "acme_tiny", "0.2.0", row("0.2.0").ItemID)
		}},
		{name: "the promotion of the repository's key", change: func(*formattest.Host) error {
			key = kitSigner().RSA
			tw.mu.Lock()
			tw.key = key
			tw.mu.Unlock()
			return nil
		}},
	} {
		if err := e.change(h); err != nil {
			t.Fatalf("%s: %v", e.name, err)
		}
		r, n := s.read(pkg, etag)
		want := 1
		if e.again != "" {
			want = 0
		}
		if r.Code != http.StatusOK || n != want || r.Header().Get("ETag") == etag || e.again != "" && r.Header().Get("ETag") != e.again {
			t.Fatalf("after %s: %d, %d signatures, ETag %q, want 200, %d signatures and a new ETag", e.name, r.Code, n, r.Header().Get("ETag"), want)
		}
		payloadOf(t, r, key)
		etag = r.Header().Get("ETag")
	}
	if r, _ := s.read(pkg, ""); r.Code != http.StatusOK {
		t.Fatal(r.Code)
	} else if _, err := registry.OpenRSA(r.Body.Bytes(), &testKey().PublicKey, registry.DefaultLimits()); err == nil {
		t.Error("after the promotion the resource still verifies with the old key")
	}
}

// TestR_HEX_012_EachViewIsAnInputOfItsOwn: two callers who may read other releases of a package each get the resource of their own view under an ETag of their own, and the other's ETag is a 200 to each, never a 304; a
// view read again signs nothing; a caller who may not read the package gets 404, also after the others' were signed; names and versions
// alike. An endpoint whose rule hides the release has the input of the caller who may not read it. Tarballs of a few hundred bytes,
// under 0.1 s.
func TestR_HEX_012_EachViewIsAnInputOfItsOwn(t *testing.T) {
	hidden := ""
	o := hostOptions()
	o.Allow = func(x formats.Target) error {
		if hidden != "" && (x.Version == hidden || hidden == x.Package && x.Version == "") {
			return authz.NotFound()
		}
		return nil
	}
	h := formattest.NewHost(New(), o)
	s := newSignedReads(t, h)
	for _, v := range []string{"0.1.0", "0.2.0"} {
		if err := seedRelease("acme_tiny", v)(h); err != nil {
			t.Fatal(err)
		}
	}
	var partial string
	for _, p := range []string{PackagePath("acme_tiny"), pathNames, pathVersions} {
		hidden = ""
		all, n := s.read(p, "")
		if n != 1 {
			t.Fatalf("%s of the whole view: %d signatures", p, n)
		}
		hidden = "0.2.0"
		part, n := s.read(p, all.Header().Get("ETag"))
		if part.Code != http.StatusOK || n != 1 || part.Header().Get("ETag") == all.Header().Get("ETag") {
			t.Fatalf("%s of a view without 0.2.0 with the whole view's ETag: %d, %d signatures", p, part.Code, n)
		}
		if p != pathNames && bytes.Contains(payloadOf(t, part, testKey()), []byte("0.2.0")) {
			t.Fatalf("%s names a release its caller may not read", p)
		}
		if p == PackagePath("acme_tiny") {
			partial = part.Header().Get("ETag")
		}
		hidden = ""
		if r, n := s.read(p, part.Header().Get("ETag")); r.Code != http.StatusOK || n != 0 || !bytes.Equal(r.Body.Bytes(), all.Body.Bytes()) {
			t.Fatalf("%s of the whole view with the other's ETag: %d, %d signatures", p, r.Code, n)
		}
	}
	hidden = "acme_tiny"
	if r, n := s.read(PackagePath("acme_tiny"), ""); r.Code != http.StatusNotFound || n != 0 || r.Body.Len() > 0 && bytes.Contains(r.Body.Bytes(), []byte("0.1.0")) {
		t.Fatalf("a caller who may not read the package: %d, %d signatures", r.Code, n)
	}
	hidden = ""
	plain, _ := s.read(PackagePath("acme_tiny"), "")
	h.UseEndpoint(t, formats.EndpointFacts{Name: "customers", Rules: true}, authz.ExposureRuleInput{
		Enabled: true, Packages: authz.PatternLists{Include: []string{"acme_tiny"}}, Versions: authz.VersionLists{Range: new("~> 0.1.0")},
	})
	// The endpoint's view is the one of the caller who may not read 0.2.0: the same input and its rendition.
	if r, n := s.read(PackagePath("acme_tiny"), plain.Header().Get("ETag")); r.Code != http.StatusOK || n != 0 ||
		r.Header().Get("ETag") != partial || bytes.Contains(payloadOf(t, r, testKey()), []byte("0.2.0")) {
		t.Fatalf("an endpoint that hides 0.2.0, with the plain view's ETag: %d, %d signatures", r.Code, n)
	}
}

// TestR_HEX_016_ARemotesResourceFollowsItsRows: a remote's packages/<name> is signed once; the upstream's replacement of a release (what
// its fill writes, Q-HEX-108) gives a new ETag and one signature; a change of the remote's keys drops the rows it was rendered from, so the
// next read serves no resource until the Package is read and checked again, and the same verified rows then give the same bytes without
// a signature. Tarballs of a few hundred bytes, under 0.1 s.
func TestR_HEX_016_ARemotesResourceFollowsItsRows(t *testing.T) {
	ctx := context.Background()
	h := remoteHost(t, kitRemote(kitKept))
	s := newSignedReads(t, h)
	pkg := PackagePath(kitPackage)
	first, n := s.read(pkg, "")
	if first.Code != http.StatusOK || n != 1 {
		t.Fatalf("the first read: %d, %d signatures", first.Code, n)
	}
	etag := first.Header().Get("ETag")

	// The upstream rebuilt the release: its fill writes the new checksums (Q-HEX-108).
	rebuilt := hextest.Build(hextest.Spec{Name: kitPackage, Version: kitKept, Description: "Rebuilt."})
	up, err := upstreamRows(&registry.Package{Name: kitPackage, Repository: repoName, Releases: []registry.Release{
		hextest.ReleaseOf(rebuilt, time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)),
	}})
	if err != nil {
		t.Fatal(err)
	}
	up.RepoID = h.Ref().ID
	if _, err := s.tw.PutUpstream(ctx, nil, *up); err != nil {
		t.Fatal(err)
	}
	replaced, n := s.read(pkg, etag)
	if sum := sha256.Sum256(rebuilt); replaced.Code != http.StatusOK || n != 1 || replaced.Header().Get("ETag") == etag ||
		!bytes.Contains(payloadOf(t, replaced, testKey()), sum[:]) {
		t.Fatalf("after the replacement: %d, %d signatures, a new ETag %v", replaced.Code, n, replaced.Header().Get("ETag") != etag)
	}

	// A change of the remote's keys (OnUpstreamChanged with Evidence) drops the Package's rows; the kit's upstream does not fill them
	// again by itself.
	if err := h.Write(ctx, nil, func(tx formats.Tx, w formats.PackageWriter) error {
		docs := []formats.RemovedDocument{{Path: formats.Path{Path: pkg}}}
		return (remoteAdapter{}).DropDocumentRows(ctx, tx, formats.RemovedDocuments{Repo: h.Ref(), Documents: docs, Packages: w, Data: s.tw, Evidence: true})
	}); err != nil {
		t.Fatal(err)
	}
	if r, n := s.read(pkg, ""); r.Code == http.StatusOK || n != 0 {
		t.Fatalf("after the change of the keys: %d, %d signatures, want no resource", r.Code, n)
	}
	if err := filled(h); err != nil {
		t.Fatal(err)
	}
	if r, n := s.read(pkg, ""); n != 0 || !bytes.Equal(r.Body.Bytes(), first.Body.Bytes()) || r.Header().Get("ETag") != etag {
		t.Fatalf("the Package read and checked again: %d signatures, the first bytes %v", n, bytes.Equal(r.Body.Bytes(), first.Body.Bytes()))
	}
}

// TestR_HEX_019_AVirtualsResourceFollowsItsMembers: a virtual's packages/<name> is signed once; a member taken out of the virtual takes its
// releases out of the next resource, which is signed anew under a new ETag; the member back gives the first bytes again without a
// signature, while the rendition is kept. Tarballs of a few hundred bytes, under 0.1 s.
func TestR_HEX_019_AVirtualsResourceFollowsItsMembers(t *testing.T) {
	plan := &vplan{}
	tw := newTwin()
	up := &memberUpstreams{
		MemRemote: &formattest.MemRemote{}, tw: tw, fail: map[int64]error{},
		lists: map[int64][]string{vRemote.ID: {"1.0.0", "1.1.0", "2.0.0"}, vMirror.ID: {"1.1.0", "3.0.0"}},
	}
	o := hostOptions()
	o.Data, o.Class, o.RepoKey, o.RepoID, o.Resolver, o.Remote = tw, formats.Virtual, "hex-all", 10, plan, up
	o.Members = []repository.Repository{memberRow(t, vRemote), memberRow(t, vMirror), memberRow(t, vLocal)}
	h := formattest.NewHost(New(), o)
	hold(t, tw, vLocal, "1.0.0")
	s := newSignedReads(t, h)
	pkg := PackagePath(vPackage)

	first, n := s.read(pkg, "")
	if first.Code != http.StatusOK || n != 1 {
		t.Fatalf("the first read: %d, %d signatures", first.Code, n)
	}
	plan.away = vMirror.Name.Key
	r, n := s.read(pkg, first.Header().Get("ETag"))
	if got := origins(t, r); n != 1 || r.Header().Get("ETag") == first.Header().Get("ETag") || slices.Contains(got, "3.0.0 hex-mirror") {
		t.Fatalf("without the mirror: %q, %d signatures", got, n)
	}
	plan.away = ""
	if r, n := s.read(pkg, ""); n != 0 || !bytes.Equal(r.Body.Bytes(), first.Body.Bytes()) {
		t.Fatalf("the mirror back: %d signatures, the first bytes %v", n, bytes.Equal(r.Body.Bytes(), first.Body.Bytes()))
	}
}

// promotedMeanwhile is a twin whose key was promoted between the read of the public key and the opening of the signer.
type promotedMeanwhile struct{ *twin }

func (p promotedMeanwhile) SignRegistry(_ context.Context, _ int64, pem, payload []byte) ([]byte, error) {
	return signAs(kitSigner().RSA, pem, payload)
}

// TestR_HEX_012_AKeyPromotedDuringTheReadSignsNothing: when the key the custody opens is not the one whose public part named the input,
// the read is 503 with Retry-After and keeps nothing: no file signed by one key stands under an ETag that names another. Under 0.01 s.
func TestR_HEX_012_AKeyPromotedDuringTheReadSignsNothing(t *testing.T) {
	o := hostOptions()
	o.Data = promotedMeanwhile{newTwin()}
	h := formattest.NewHost(New(), o)
	if err := seedRelease("acme_tiny", "0.1.0")(h); err != nil {
		t.Fatal(err)
	}
	r, err := get(h, PackagePath("acme_tiny"))
	if err != nil || r.Code != http.StatusServiceUnavailable || r.Header().Get("Retry-After") == "" {
		t.Fatalf("%v, %d, Retry-After %q", err, r.Code, r.Header().Get("Retry-After"))
	}
	if r, _ := get(h, PackagePath("acme_tiny")); r.Code != http.StatusServiceUnavailable {
		t.Fatalf("the second read: %d, want 503 again and no kept file", r.Code)
	}
}

// keyless is a twin whose repository has no primary key.
type keyless struct{ *twin }

func (keyless) PublicKey(context.Context, int64) ([]byte, error) { return nil, nil }

// TestR_HEX_006_ARepositoryWithoutAKeySaysSo: a repository that has no primary key answers its registry and its public key with 503 and a
// sentence that names what is missing and who mends it, never as a package it does not have (Q-REPO-249560). Under 0.01 s.
func TestR_HEX_006_ARepositoryWithoutAKeySaysSo(t *testing.T) {
	o := hostOptions()
	o.Data = keyless{newTwin()}
	h := formattest.NewHost(New(), o)
	if err := seedRelease("acme_tiny", "0.1.0")(h); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{PackagePath("acme_tiny"), "names", pathPublicKey} {
		r, err := get(h, p)
		if err != nil || r.Code != http.StatusServiceUnavailable || !strings.Contains(r.Body.String(), "no signing key in use") {
			t.Errorf("%s: %v, %d %s", p, err, r.Code, r.Body)
		}
	}
}
