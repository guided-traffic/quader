package v1

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"unsafe"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/cache"
	"github.com/guided-traffic/quader/internal/cluster"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/httpserver"
	httpcaller "github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/packages/view"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/statusbadge"
	badgestore "github.com/guided-traffic/quader/internal/statusbadge/store"
)

// The status badges' address (R-API-087) without a database: the decision in memory, the replica's cache over a store that counts its
// reads, the answers and their headers. Milliseconds; the pictures of the fixture are the renderer's, about 1 to 2.5 KB each.

// badgeScope answers the reads of the anonymous caller: the repositories of public, and in them every package but the hidden one.
type badgeScope struct {
	public []string
	hidden string
}

func (s badgeScope) Shape(key qname.Repo) authz.ReadShape {
	if slices.Contains(s.public, key.String()) {
		return authz.ReadRows
	}
	return authz.ReadNone
}

func (s badgeScope) MayRead(repo qname.Repo, pkg, _ string) bool {
	return slices.Contains(s.public, repo.String()) && pkg != s.hidden
}

func (s badgeScope) MayReadWiki(repo qname.Repo, pkg, version string) bool {
	return s.MayRead(repo, pkg, version)
}

func (s badgeScope) MayReadPath(repo qname.Repo, _, _, path string) bool {
	return slices.Contains(s.public, repo.String()) && path != s.hidden
}

type badgeScoper struct{ scope badgeScope }

func (b badgeScoper) ReadScopeOn(context.Context, *authz.Index, authz.Subject, qname.Repo, []qname.Repo) (authz.ReadScope, error) {
	return b.scope, nil
}

// countingStore is a store whose rows are a map; reads counts every Get, which is one statement of the real store, and inserts every
// Insert.
type countingStore struct {
	mu      sync.Mutex
	rows    map[badgestore.Key]badgestore.Pictures
	reads   atomic.Int64
	inserts atomic.Int64
}

func (s *countingStore) Get(_ context.Context, k badgestore.Key) (badgestore.Pictures, bool, error) {
	s.reads.Add(1)
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.rows[k]
	return p, ok, nil
}

func (s *countingStore) Insert(_ context.Context, k badgestore.Key, p badgestore.Pictures, _ string) error {
	s.inserts.Add(1)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.rows[k] = p
	return nil
}

// heldWrites is the read-only maintenance mode while held is set.
type heldWrites struct{ held atomic.Bool }

func (w *heldWrites) RefuseWrite(context.Context) error {
	if w.held.Load() {
		return errors.New("read-only maintenance mode")
	}
	return nil
}

// badgeFixture is a server with a public npm repository that keeps left-pad's badges, a private one, the caches of a replica, and a
// live read that finds only the package "fresh" (the real one sends 28 statements; here each read counts once).
type badgeFixture struct {
	h        http.Handler
	srv      *Server
	store    *countingStore
	caches   *cache.Registry
	refusals *cache.Cache[[sha256.Size]byte, struct{}]
	gateOff  *atomic.Bool
	writes   *heldWrites
	kept     badgestore.Pictures
	live     atomic.Int64
	// clock is the refusals' clock in seconds, moved by the tests.
	clock atomic.Int64
}

// refusalBound is the fixture's bound of the refused addresses a replica keeps.
const refusalBound = 8

func newBadgeFixture(t *testing.T) *badgeFixture {
	t.Helper()
	public := repository.Repository{ID: "11", Name: qr("npm-pub"), Class: repository.Local, Format: "npm"}
	private := repository.Repository{ID: "12", Name: qr("npm-local"), Class: repository.Local, Format: "npm"}
	files := repository.Repository{ID: "13", Name: qr("files"), Class: repository.Local, Format: "generic"}
	kept, _ := badgestore.Render([]statusbadge.State{
		statusbadge.Vulnerabilities(statusbadge.Grade{Letter: "C", Open: statusbadge.Counts{High: 3}, State: "checked"}),
		statusbadge.MalwareScan(statusbadge.Malware{State: "clean", Files: 1, Age: statusbadge.AgeCurrent}),
		statusbadge.Signature("verified_public", ""),
	})
	store := &countingStore{rows: map[badgestore.Key]badgestore.Pictures{
		{RepoID: 11, Subject: "left-pad"}: kept,
		{RepoID: 13, Subject: "/a/b.bin"}: kept,
	}}
	caches, err := cache.NewRegistry(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	f := &badgeFixture{store: store, caches: caches, writes: &heldWrites{}, kept: kept, gateOff: &atomic.Bool{}}
	c := cache.Register(caches, "status_badge", cache.Options[badgestore.Key, badgestore.Pictures]{MaxEntries: 64, SafetyTTL: time.Hour, Areas: []string{cluster.AreaStatusBadge}})
	f.refusals = cache.Register(caches, "status_badge_refusal", cache.Options[[sha256.Size]byte, struct{}]{
		MaxEntries: refusalBound, SafetyTTL: statusbadge.NotFoundFor, Areas: []string{cluster.AreaStatusBadge},
		Now: func() time.Time { return time.Unix(f.clock.Load(), 0) },
	})
	gateOff := f.gateOff
	router := httpserver.NewClientRouter()
	srv := New(Options{
		Document: testDocument(t), Identity: Identity{Replica: "r", Role: "web"}, Ready: func() bool { return true },
		Access: allowAll{}, Replicas: fakeReplicas{}, Facts: fakeFacts{},
		Repositories: RepositoryServices{PublicContent: func(context.Context) bool { return !gateOff.Load() }},
		Packages: PackageServices{
			View: &view.Service{}, Decider: packagesDecider{public: []string{"it/npm-pub", "it/files"}},
			Scoper: badgeScoper{badgeScope{public: []string{"it/npm-pub", "it/files"}, hidden: "secret"}},
			Reader: packagesReader{repos: map[string]repository.Repository{"npm-pub": public, "npm-local": private, "files": files}},
		},
		StatusBadges: StatusBadgeServices{Store: store, Cache: c, Refusals: f.refusals, Writes: f.writes},
	})
	srv.badgeLive = func(_ *http.Request, _ qname.Repo, a badgeAddr) ([]statusbadge.State, error) {
		f.live.Add(1)
		if a.pkg != "fresh" {
			return nil, nil
		}
		return []statusbadge.State{
			statusbadge.Vulnerabilities(statusbadge.Grade{Letter: "S", State: "checked"}),
			statusbadge.MalwareScan(statusbadge.Malware{State: "pending", Files: 1}), statusbadge.Signature("none", ""),
		}, nil
	}
	srv.Register(router)
	f.srv = srv
	res, err := httpserver.NewResolver(nil, "https://quader.example.com", nil)
	if err != nil {
		t.Fatal(err)
	}
	chain := httpserver.Chain{Router: router, Resolver: res}
	f.h = EdgeStage(CORS([]string{"https://ui.example.com"}), nil, "")(chain.Handler())
	return f
}

func (f *badgeFixture) get(path string, hdr ...string) *httptest.ResponseRecorder {
	r := httptest.NewRequest("GET", path, nil)
	for i := 0; i+1 < len(hdr); i += 2 {
		r.Header.Set(hdr[i], hdr[i+1])
	}
	w := httptest.NewRecorder()
	f.h.ServeHTTP(w, r)
	return w
}

// stable are the headers of an answer that say what it is, without the ones of the moment (the request's ID).
func stable(h http.Header) http.Header {
	out := h.Clone()
	out.Del("X-Request-Id")
	return out
}

const badgeBase = "/api/v1/projects/it/repositories/"

// TestR_API_087_EveryRefusalAnswersTheSameNotFound: an unknown repository, a package or a file that is not public, one the exposure hides,
// and an endpoint without public content answer the same 200, the same bytes and the same headers, ETag
// included, for each check and form; and so do they whatever Origin and credential header a request carries, since the address never
// reads one and the allowed origins' CORS leaves it alone.
func TestR_API_087_EveryRefusalAnswersTheSameNotFound(t *testing.T) {
	f := newBadgeFixture(t)
	for _, file := range []string{"vulnerabilities.svg", "malware.svg", "signature.svg", "vulnerabilities.json", "malware.json", "signature.json"} {
		t.Run(file, func(t *testing.T) {
			refusals := []string{
				badgeBase + "nope/badges/" + file + "?package=left-pad",
				badgeBase + "npm-local/badges/" + file + "?package=left-pad",
				badgeBase + "npm-pub/badges/" + file + "?package=secret",
				badgeBase + "files/badges/" + file + "?path=secret",
			}
			first := f.get(refusals[0])
			if first.Code != 200 || first.Header().Get("ETag") == "" || !bytes.Contains(first.Body.Bytes(), []byte("not found")) {
				t.Fatalf("%d %s", first.Code, first.Body)
			}
			check := func(name string, w *httptest.ResponseRecorder) {
				t.Helper()
				if w.Code != first.Code || !bytes.Equal(w.Body.Bytes(), first.Body.Bytes()) || !headersEqual(stable(w.Header()), stable(first.Header())) {
					t.Errorf("%s answers %d %v, the unknown repository %d %v", name, w.Code, stable(w.Header()), first.Code, stable(first.Header()))
				}
			}
			for _, p := range refusals[1:] {
				check(p, f.get(p))
			}
			for _, hdr := range [][]string{
				{"Authorization", "Bearer qdr_pat_invalid"},
				{"Cookie", "quader_session=forged"},
				{"Origin", "https://ui.example.com", "Authorization", "Bearer qdr_pat_invalid"},
				{"Origin", "https://elsewhere.example"},
			} {
				check(strings.Join(hdr, " "), f.get(refusals[1], hdr...))
			}
			f.gateOff.Store(true)
			check("no public content", f.get(badgeBase+"npm-pub/badges/"+file+"?package=left-pad"))
			f.gateOff.Store(false)
		})
	}
}

func headersEqual(a, b http.Header) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if !slices.Equal(v, b.Values(k)) {
			return false
		}
	}
	return true
}

// TestR_API_087_TheAnswerIsLoadableCacheableAndAnswers304: a found badge carries the headers that let another site load it and a cache
// keep it, its validator answers 304, HEAD answers its headers, a "not found" is cached a minute; another route's headers do not change.
func TestR_API_087_TheAnswerIsLoadableCacheableAndAnswers304(t *testing.T) {
	f := newBadgeFixture(t)
	svg := f.get(badgeBase + "npm-pub/badges/malware.svg?package=left-pad")
	want := map[string]string{
		"Content-Type": "image/svg+xml", "Cache-Control": "public, max-age=300", "Cross-Origin-Resource-Policy": "cross-origin",
		"Access-Control-Allow-Origin": "*", "X-Robots-Tag": "noindex", "Content-Security-Policy": "default-src 'none'; frame-ancestors 'none'",
		"Referrer-Policy": "no-referrer", "ETag": f.kept[statusbadge.CheckMalware].SVGETag,
	}
	for k, v := range want {
		if got := svg.Header().Get(k); got != v {
			t.Errorf("%s: %q, want %q", k, got, v)
		}
	}
	if svg.Code != 200 || !bytes.Equal(svg.Body.Bytes(), f.kept[statusbadge.CheckMalware].SVG) || svg.Header().Get("Set-Cookie") != "" {
		t.Fatalf("%d %s", svg.Code, svg.Body)
	}
	doc := f.get(badgeBase + "npm-pub/badges/vulnerabilities.json?package=left-pad")
	if doc.Header().Get("Content-Type") != "application/json" || !bytes.Equal(doc.Body.Bytes(), f.kept[statusbadge.CheckVulnerabilities].JSON) {
		t.Errorf("%s %s", doc.Header().Get("Content-Type"), doc.Body)
	}
	if w := f.get(badgeBase+"npm-pub/badges/malware.svg?package=left-pad", "If-None-Match", want["ETag"]); w.Code != 304 || w.Body.Len() != 0 {
		t.Errorf("the validator answers %d %q", w.Code, w.Body)
	}
	head := httptest.NewRecorder()
	f.h.ServeHTTP(head, httptest.NewRequest("HEAD", badgeBase+"npm-pub/badges/malware.svg?package=left-pad", nil))
	if head.Code != 200 || head.Body.Len() != 0 || head.Header().Get("ETag") != want["ETag"] {
		t.Errorf("HEAD %d %d %q", head.Code, head.Body.Len(), head.Header().Get("ETag"))
	}
	if w := f.get(badgeBase + "npm-local/badges/malware.svg?package=left-pad"); w.Header().Get("Cache-Control") != "public, max-age=60" {
		t.Errorf("a not found is cached %q", w.Header().Get("Cache-Control"))
	}
	other := f.get("/api/v1/system/ping")
	for _, k := range []string{"Cross-Origin-Resource-Policy", "Access-Control-Allow-Origin", "X-Robots-Tag"} {
		if other.Header().Get(k) != "" {
			t.Errorf("another route carries %s", k)
		}
	}
	if other.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("another route's Cache-Control is %q", other.Header().Get("Cache-Control"))
	}
	for _, bad := range []string{"malware.svg?package=a&path=b", "malware.svg", "malware.svg?package=a&x=1", "malware.png?package=a", "files.svg?package=a", "malware.svg?path=a&version=1"} {
		want := 422
		if strings.Contains(bad, "x=1") {
			want = 400 // a parameter the operation does not declare
		}
		if w := f.get(badgeBase + "npm-pub/badges/" + bad); w.Code != want {
			t.Errorf("%s answers %d, want %d", bad, w.Code, want)
		}
	}
}

// TestR_API_087_AKeptBadgeCostsNoReadAndAfterAChangeOneRow: the first request of an address reads its row once; every later request is
// served from the replica's memory without a read; after the change area status_badge (the job's write) the next request reads one row
// again. A generic repository's file is kept by its path.
func TestR_API_087_AKeptBadgeCostsNoReadAndAfterAChangeOneRow(t *testing.T) {
	f := newBadgeFixture(t)
	path := badgeBase + "npm-pub/badges/signature.svg?package=left-pad"
	for i := range 5 {
		if w := f.get(path); w.Code != 200 || !bytes.Equal(w.Body.Bytes(), f.kept[statusbadge.CheckSignature].SVG) {
			t.Fatalf("request %d: %d %s", i, w.Code, w.Body)
		}
	}
	if got := f.store.reads.Load(); got != 1 {
		t.Fatalf("five requests read %d rows, want 1", got)
	}
	f.caches.ApplyChange(cluster.AreaStatusBadge, 1, []byte(`{}`))
	f.get(path)
	f.get(badgeBase + "npm-pub/badges/malware.json?package=left-pad")
	if got := f.store.reads.Load(); got != 2 {
		t.Fatalf("after a change two requests read %d rows in all, want 2", got)
	}
	if w := f.get(badgeBase + "files/badges/malware.svg?path=a/b.bin"); w.Code != 200 || !bytes.Equal(w.Body.Bytes(), f.kept[statusbadge.CheckMalware].SVG) {
		t.Errorf("the file's badge: %d %s", w.Code, w.Body)
	}
}

// TestR_API_087_NoNameReachesThePicture: the address's names (repository, package, version) are no byte of the picture or its document:
// the bytes of an address are its kept state's alone.
func TestR_API_087_NoNameReachesThePicture(t *testing.T) {
	f := newBadgeFixture(t)
	for _, file := range []string{"vulnerabilities.svg", "malware.json"} {
		w := f.get(badgeBase + "npm-pub/badges/" + file + "?package=left-pad")
		for _, name := range []string{"npm-pub", "left-pad", "it/"} {
			if bytes.Contains(w.Body.Bytes(), []byte(name)) {
				t.Errorf("%s carries %q", file, name)
			}
		}
	}
}

// TestR_API_087_EveryFormatIsAddressed: the badge reads the same members for every format (the grade, the malware member, the signature
// member of a version or a file), so every registered format has an address: a format with a package view by package, generic files by
// path; a format with the vulnerability adapter is graded, every other answers N/A Not scanned at the same address.
func TestR_API_087_EveryFormatIsAddressed(t *testing.T) {
	var byPath, graded []string
	for _, f := range formats.List() {
		id := string(f.Descriptor().ID)
		if formats.CapabilitiesOf(f).Vulnerability != nil {
			graded = append(graded, id)
		}
		if f.View() == nil {
			byPath = append(byPath, id)
		}
	}
	if !slices.Equal(byPath, []string{"generic"}) {
		t.Errorf("the formats addressed by path are %v, want generic alone", byPath)
	}
	// Matched against advisory data; an OCI image is graded by the image scanning (R-VULN-033), which is no format's adapter.
	slices.Sort(graded)
	if !slices.Equal(graded, []string{"apk", "cargo", "composer", "cran", "deb", "go", "hex", "maven", "npm", "nuget", "pub", "pypi", "rpm", "rubygems", "vsx"}) {
		t.Errorf("the formats matched against advisories are %v; the table of R-API-087 says apk, Cargo, Composer, CRAN, Debian, Go, Hex, Maven, npm, NuGet, pub, PyPI, RPM, RubyGems and VS Code extensions (and OCI images by their scan)", graded)
	}
}

// TestR_API_087_ANameThatNamesNothingCostsNothingTheSecondTime: an unknown name in a public repository costs its row's read and the live
// read once; asked again while its "not found" is fresh (statusbadge.NotFoundFor, the answer's max-age) it costs neither, with the same bytes and
// headers as every other refusal. When the refusal ends the name is read again, so a package published meanwhile is found then; the
// change area status_badge empties the refusals with the kept pictures.
func TestR_API_087_ANameThatNamesNothingCostsNothingTheSecondTime(t *testing.T) {
	f := newBadgeFixture(t)
	unknown := badgeBase + "npm-pub/badges/malware.svg?package=no-such-package"
	private := f.get(badgeBase + "npm-local/badges/malware.svg?package=left-pad")
	cost := func() (int64, int64) { return f.store.reads.Load(), f.live.Load() }
	first := f.get(unknown)
	if reads, live := cost(); reads != 1 || live != 1 {
		t.Fatalf("the first request read %d rows and %d times live, want 1 and 1", reads, live)
	}
	if !bytes.Equal(first.Body.Bytes(), private.Body.Bytes()) || !headersEqual(stable(first.Header()), stable(private.Header())) {
		t.Fatalf("an unknown name answers otherwise than a private package: %v %v", stable(first.Header()), stable(private.Header()))
	}
	quarter := int64(statusbadge.NotFoundFor/time.Second) / 4
	for i := range 3 {
		f.clock.Add(quarter)
		w := f.get(unknown)
		if reads, live := cost(); reads != 1 || live != 1 || !bytes.Equal(w.Body.Bytes(), first.Body.Bytes()) ||
			!headersEqual(stable(w.Header()), stable(first.Header())) {
			t.Fatalf("request %d within the refusal: %d rows, %d live reads, %d %v", i+2, reads, live, w.Code, stable(w.Header()))
		}
	}
	f.clock.Add(quarter)
	f.get(unknown)
	if reads, live := cost(); reads != 2 || live != 2 {
		t.Fatalf("when the refusal ended: %d rows, %d live reads, want 2 and 2", reads, live)
	}
	f.caches.ApplyChange(cluster.AreaStatusBadge, 1, []byte(`{}`))
	f.get(unknown)
	if reads, live := cost(); reads != 3 || live != 3 {
		t.Fatalf("after the change area: %d rows, %d live reads, want 3 and 3", reads, live)
	}
}

// TestR_API_087_TheRefusalsAreBoundedAndPushNoPictureOut: a walk of five times more unknown names than a replica keeps refusals of holds
// at most its bound, and pushes no kept picture out: left-pad is served from memory before and after.
func TestR_API_087_TheRefusalsAreBoundedAndPushNoPictureOut(t *testing.T) {
	f := newBadgeFixture(t)
	kept := badgeBase + "npm-pub/badges/signature.svg?package=left-pad"
	f.get(kept)
	for i := range 5 * refusalBound {
		f.get(badgeBase + "npm-pub/badges/malware.svg?package=walk-" + strconv.Itoa(i))
		if n := f.refusals.Len(); n > refusalBound {
			t.Fatalf("after %d names the replica keeps %d refusals, more than its bound %d", i+1, n, refusalBound)
		}
	}
	before := f.store.reads.Load()
	if w := f.get(kept); w.Code != 200 || !bytes.Equal(w.Body.Bytes(), f.kept[statusbadge.CheckSignature].SVG) || f.store.reads.Load() != before {
		t.Fatalf("the kept badge after the walk: %d, %d rows read", w.Code, f.store.reads.Load()-before)
	}
}

// TestR_API_087_ARefusalKeepsNoneOfItsAddress: an address of any length that names nothing is refused as every other and kept by its
// hash, 32 bytes whatever the caller sent: asked again it costs no read, and an address that differs in its last character, or only in
// where the name ends and the version begins, is another one. Two versions of 60 KiB, milliseconds.
func TestR_API_087_ARefusalKeepsNoneOfItsAddress(t *testing.T) {
	f := newBadgeFixture(t)
	svg := badgeBase + "npm-pub/badges/malware.svg?package="
	want := f.get(badgeBase + "npm-local/badges/malware.svg?package=left-pad").Body.Bytes()
	long := strings.Repeat("1", 60<<10)
	for i, address := range []string{"left-pad&version=" + long + "1", "left-pad&version=" + long + "2", "ab&version=c", "a&version=bc"} {
		for range 2 {
			if w := f.get(svg + address); w.Code != 200 || !bytes.Equal(w.Body.Bytes(), want) {
				t.Fatalf("address %d: %d %.120s", i, w.Code, w.Body)
			}
		}
		if reads, live, kept := f.store.reads.Load(), f.live.Load(), f.refusals.Len(); reads != int64(i+1) || live != int64(i+1) || kept != i+1 {
			t.Fatalf("%d addresses asked twice each: %d rows, %d live reads, %d refusals kept, want one of each per address", i+1, reads, live, kept)
		}
	}
}

// TestR_API_087_AKeptPictureHoldsItsOwnAddressAlone: the address a replica keeps its pictures under holds its own bytes and not the
// request's target, which a caller may pad to any length. Kilobytes.
func TestR_API_087_AKeptPictureHoldsItsOwnAddressAlone(t *testing.T) {
	f := newBadgeFixture(t)
	req := httptest.NewRequest("GET", badgeBase+"npm-pub/badges/malware.svg?"+strings.Repeat("&", 4<<10)+"package=fresh&version=1.0.0", nil)
	f.h.ServeHTTP(httptest.NewRecorder(), req)
	var kept []badgestore.Key
	f.srv.o.StatusBadges.Cache.InvalidateFunc(func(k badgestore.Key) bool {
		kept = append(kept, k)
		return false
	})
	if len(kept) != 1 || kept[0] != (badgestore.Key{RepoID: 11, Subject: "fresh", Version: "1.0.0"}) {
		t.Fatalf("the replica keeps %v, want the one address asked for", kept)
	}
	query := req.URL.RawQuery
	for _, v := range []string{kept[0].Subject, kept[0].Version} {
		if at := strings.Index(query, v); at < 0 || unsafe.StringData(v) == unsafe.StringData(query[at:]) {
			t.Errorf("the kept %q is a part of the request's query of %d bytes", v, len(query))
		}
	}
}

// TestR_API_087_MaintenanceAnswersAFirstRequestWithoutKeepingIt: while read-only maintenance mode holds writes, an address's first
// request answers its picture from the live read, writes no row and keeps nothing in memory; once writes are allowed the next request
// keeps it, and the one after costs nothing.
func TestR_API_087_MaintenanceAnswersAFirstRequestWithoutKeepingIt(t *testing.T) {
	f := newBadgeFixture(t)
	fresh := badgeBase + "npm-pub/badges/vulnerabilities.svg?package=fresh"
	f.writes.held.Store(true)
	for i := range 2 {
		w := f.get(fresh)
		if w.Code != 200 || !bytes.Contains(w.Body.Bytes(), []byte("S · no known vulnerabilities")) || w.Header().Get("Cache-Control") != badgeCache {
			t.Fatalf("request %d in maintenance: %d %q %.120s", i+1, w.Code, w.Header().Get("Cache-Control"), w.Body)
		}
	}
	if ins, live := f.store.inserts.Load(), f.live.Load(); ins != 0 || live != 2 {
		t.Fatalf("in maintenance: %d rows written, %d live reads, want 0 and 2", ins, live)
	}
	f.writes.held.Store(false)
	f.get(fresh)
	f.get(fresh)
	if ins, live := f.store.inserts.Load(), f.live.Load(); ins != 1 || live != 3 {
		t.Fatalf("after maintenance: %d rows written, %d live reads, want 1 and 3", ins, live)
	}
}

// readerScoper lets a signed-in reader read the private repository too, and records whether each scope was asked for the anonymous caller.
type readerScoper struct {
	badgeScoper
	asked *[]bool
}

func (b readerScoper) ReadScopeOn(ctx context.Context, idx *authz.Index, sub authz.Subject, addressed qname.Repo, members []qname.Repo) (authz.ReadScope, error) {
	*b.asked = append(*b.asked, sub.Anonymous)
	if !sub.Anonymous {
		return badgeScope{public: append(slices.Clone(b.scope.public), "it/npm-local"), hidden: b.scope.hidden}, nil
	}
	return b.badgeScoper.ReadScopeOn(ctx, idx, sub, addressed, members)
}

// TestR_API_087_TheVersionMarksTheRepositoriesWhoseBadgeAnswers: the version's answer marks a holder `badge` exactly where the badge's
// address answers a state, decided for the anonymous caller although a signed-in reader asks (the private repository she reads is not
// marked), so the page asks nothing of a repository whose badge reads "not found"; no holder is marked while the endpoint admits no
// anonymous request or the badges have no store. Microseconds, no read.
func TestR_API_087_TheVersionMarksTheRepositoriesWhoseBadgeAnswers(t *testing.T) {
	f := newBadgeFixture(t)
	var asked []bool
	ps := f.srv.o.Packages
	ps.Scoper = readerScoper{badgeScoper{badgeScope{public: []string{"it/npm-pub", "it/files"}, hidden: "secret"}}, &asked}
	f.srv.o.Packages = ps
	reader := httpcaller.Principal{Kind: httpcaller.KindUser, ID: "u1", Name: "alice"}
	ctx := httpcaller.WithPrincipal(context.Background(), reader)
	marks := func(name string) []bool {
		t.Helper()
		d := view.VersionDetail{Name: name, Version: "1.0.0", Repositories: []view.RepositoryEntry{
			{Repo: qr("npm-pub"), Class: "local"}, {Repo: qr("npm-local"), Class: "local"}, {Repo: qr("nope"), Class: "local"},
		}}
		out := versionOf(oneBase("https://quader.example.com"), d)
		if err := f.srv.addBadges(ctx, d, &out); err != nil {
			t.Fatal(err)
		}
		got := make([]bool, len(out.Repositories))
		for i, r := range out.Repositories {
			got[i] = r.Badge
		}
		return got
	}
	if got := marks("left-pad"); !slices.Equal(got, []bool{true, false, false}) {
		t.Errorf("left-pad: badge %v, want only the public repository", got)
	}
	if slices.Contains(asked, false) {
		t.Errorf("a scope was asked for the signed-in reader: %v", asked)
	}
	if got := marks("secret"); slices.Contains(got, true) {
		t.Errorf("a hidden package is marked: %v", got)
	}
	f.gateOff.Store(true)
	if got := marks("left-pad"); slices.Contains(got, true) {
		t.Errorf("an endpoint without public content marks %v", got)
	}
	f.gateOff.Store(false)
	f.srv.o.StatusBadges.Store = nil
	if got := marks("left-pad"); slices.Contains(got, true) {
		t.Errorf("without the badges' store: %v", got)
	}
}
