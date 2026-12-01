package v1

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/cache"
	"github.com/guided-traffic/quader/internal/cluster"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/httpserver"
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

// countingStore is a store whose rows are a map; reads counts every Get, which is one statement of the real store.
type countingStore struct {
	rows  map[badgestore.Key]badgestore.Pictures
	reads atomic.Int64
}

func (s *countingStore) Get(_ context.Context, k badgestore.Key) (badgestore.Pictures, bool, error) {
	s.reads.Add(1)
	p, ok := s.rows[k]
	return p, ok, nil
}

func (s *countingStore) Insert(_ context.Context, k badgestore.Key, p badgestore.Pictures, _ string) error {
	s.rows[k] = p
	return nil
}

// badgeFixture is a server with a public npm repository that keeps left-pad's badges, a private one, and the cache of a replica.
type badgeFixture struct {
	h       http.Handler
	store   *countingStore
	caches  *cache.Registry
	gateOff *atomic.Bool
	kept    badgestore.Pictures
}

func newBadgeFixture(t *testing.T) *badgeFixture {
	t.Helper()
	public := repository.Repository{ID: "11", Name: qr("npm-pub"), Class: repository.Local, Format: "npm"}
	private := repository.Repository{ID: "12", Name: qr("npm-local"), Class: repository.Local, Format: "npm"}
	files := repository.Repository{ID: "13", Name: qr("files"), Class: repository.Local, Format: "generic"}
	kept, _ := badgestore.Render([]statusbadge.State{
		statusbadge.Vulnerabilities(statusbadge.Grade{Letter: "C", Open: statusbadge.Counts{High: 3}, State: "checked"}),
		statusbadge.MalwareScan(statusbadge.Malware{State: "clean", Files: 1, Age: statusbadge.AgeCurrent}),
		statusbadge.Signature("verified_public"),
	})
	store := &countingStore{rows: map[badgestore.Key]badgestore.Pictures{
		{RepoID: 11, Subject: "left-pad"}: kept,
		{RepoID: 13, Subject: "/a/b.bin"}: kept,
	}}
	caches, err := cache.NewRegistry(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	c := cache.Register(caches, "status_badge", cache.Options[badgestore.Key, KeptBadge]{MaxEntries: 64, SafetyTTL: time.Hour, Areas: []string{cluster.AreaStatusBadge}})
	var gateOff atomic.Bool
	router := httpserver.NewClientRouter()
	New(Options{
		Document: testDocument(t), Identity: Identity{Replica: "r", Role: "web"}, Ready: func() bool { return true },
		Access: allowAll{}, Replicas: fakeReplicas{}, Facts: fakeFacts{},
		Repositories: RepositoryServices{PublicContent: func(context.Context) bool { return !gateOff.Load() }},
		Packages: PackageServices{
			View: &view.Service{}, Decider: packagesDecider{public: []string{"it/npm-pub", "it/files"}},
			Scoper: badgeScoper{badgeScope{public: []string{"it/npm-pub", "it/files"}, hidden: "secret"}},
			Reader: packagesReader{repos: map[string]repository.Repository{"npm-pub": public, "npm-local": private, "files": files}},
		},
		StatusBadges: StatusBadgeServices{Store: store, Cache: c},
	}).Register(router)
	res, err := httpserver.NewResolver(nil, "https://quader.example.com", nil)
	if err != nil {
		t.Fatal(err)
	}
	chain := httpserver.Chain{Router: router, Resolver: res}
	return &badgeFixture{h: EdgeStage(CORS([]string{"https://ui.example.com"}), nil)(chain.Handler()), store: store, caches: caches, gateOff: &gateOff, kept: kept}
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
		if w := f.get(badgeBase + "npm-pub/badges/" + bad); w.Code != 400 {
			t.Errorf("%s answers %d", bad, w.Code)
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
	if !slices.Equal(graded, []string{"npm", "nuget"}) {
		t.Errorf("the formats matched against advisories are %v; the table of R-API-087 says npm and nuget (and OCI images by their scan)", graded)
	}
}
