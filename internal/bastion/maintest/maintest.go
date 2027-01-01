// Package maintest is an in-process main installation for the tests of the Bastion (R-BAS-048): an httptest TLS
// server that speaks the four operations of the interface with the types of internal/bastion/iface, answers
// forwarded requests with a marking, and can be switched, delayed, revoked and cut off from the test. It is a
// test helper and nothing in the role imports it.
//
// What it models of the main installation: the Bastion token check (401 bastion_token_invalid), the interface
// version check (400 bastion_interface_mismatch), the handshake with the response base URL derived from the
// forwarded headers of R-BAS-017, the feed with its lookback, entry IDs, paging and reset (R-BAS-015), the
// downloads intake, the judgement of a forward, which fails the test when the main installation would refuse it (R-BAS-014), the
// registration's switch of the handover and the rule that only a forward that offered gets one (R-BAS-071, R-BAS-073), and the recording of every request the Bastion sent. A forward handler marks a response, its
// package and the caller's shape on it included (R-BAS-082), with [Main.Mark], and answers with a handover instead of the
// bytes with [Main.HandOver]. What it does not model: users,
// policies, repositories, formats. The check answer and the forwarded answer are functions the test sets, and so are
// the handshake's format table and bound repository (R-BAS-057), which are data of the main installation's formats.
package maintest

import (
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"hash/crc32"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/bastion/iface"
)

// Release is the release the fake reports in the handshake.
const Release = "0.0.0-maintest"

// Lookback is the feed lookback of the fake (bastions.feed.lookback).
const Lookback = 5 * time.Minute

// Main is the fake main installation.
type Main struct {
	srv *httptest.Server
	t   testing.TB

	mu            sync.Mutex
	version       int
	now           func() time.Time
	tokens        map[string]*regToken
	byID          map[string]*regToken
	entries       []iface.FeedEntry
	seq           int
	honoured      bool
	anonymous     bool
	record        bool
	delay         time.Duration
	down          bool
	forced        map[string]int
	forward       http.HandlerFunc
	check         func(iface.CheckRequest) iface.CheckAnswer
	forwards      []Forwarded
	checks        []iface.CheckRequest
	downloads     []iface.DownloadsRequest
	feedReads     []string
	replicas      map[string]time.Time
	calls         map[string]int
	resetNext     bool
	downloadsFail int
	formats       iface.HandshakeFormats
	bound         string
	boundFormat   string
	handover      bool
	configure     func(*iface.Configuration)
	// cat is the registration's public catalogue (catalogue.go).
	cat *catalogue

	headers map[string]http.Header

	inFlight    atomic.Int64
	maxInFlight atomic.Int64
	anonFlight  atomic.Int64
	maxAnon     atomic.Int64
}

type regToken struct {
	id      string
	raw     string
	expires time.Time
	revoked bool
}

// Forwarded is a request the Bastion forwarded.
type Forwarded struct {
	Method string
	Path   string
	Query  string
	Header http.Header
	Body   []byte
	At     time.Time
}

// Offer returns the handover offer the forward carried (R-BAS-072); ok is false for none or a malformed one.
func (f Forwarded) Offer() (iface.HandoverOffer, bool) {
	o, ok, err := iface.HandoverOfferFrom(f.Header)
	return o, ok && err == nil
}

// New starts the fake. It is closed with the test.
func New(t testing.TB) *Main {
	t.Helper()
	m := &Main{
		t: t, version: iface.InterfaceVersion, now: time.Now, tokens: map[string]*regToken{}, byID: map[string]*regToken{},
		honoured: true, record: true, forced: map[string]int{}, replicas: map[string]time.Time{}, calls: map[string]int{}, headers: map[string]http.Header{},
		formats: Formats(), cat: newCatalogue(),
	}
	m.forward = m.defaultForward
	m.check = func(iface.CheckRequest) iface.CheckAnswer { return iface.CheckAnswer{} }
	m.srv = httptest.NewTLSServer(http.HandlerFunc(m.serve))
	t.Cleanup(m.srv.Close)
	return m
}

// URL is the base URL of the fake (https, 127.0.0.1).
func (m *Main) URL() string { return m.srv.URL }

// Transport returns a transport that trusts the fake's certificate.
func (m *Main) Transport() http.RoundTripper { return m.srv.Client().Transport }

// CAFile writes the fake's certificate as a PEM bundle into dir and returns its path.
func (m *Main) CAFile(dir string) string {
	m.t.Helper()
	path := filepath.Join(dir, "main-ca.pem")
	pemBytes := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: m.srv.Certificate().Raw})
	if err := os.WriteFile(path, pemBytes, 0o600); err != nil {
		m.t.Fatal(err)
	}
	return path
}

// Certificate returns the fake's certificate.
func (m *Main) Certificate() *x509.Certificate { return m.srv.Certificate() }

// Pool returns a pool that trusts the fake.
func (m *Main) Pool() *x509.CertPool {
	p := x509.NewCertPool()
	p.AddCert(m.srv.Certificate())
	return p
}

// TLSConfig returns a client configuration that trusts the fake.
func (m *Main) TLSConfig() *tls.Config {
	return &tls.Config{RootCAs: m.Pool(), MinVersion: tls.VersionTLS12}
}

// SetClock replaces the fake's clock (the timestamps of entries and serverTime).
func (m *Main) SetClock(now func() time.Time) { m.lock(func() { m.now = now }) }

func (m *Main) lock(f func()) {
	m.mu.Lock()
	defer m.mu.Unlock()
	f()
}

// NewToken issues a valid Bastion token that expires in a year and returns it.
func (m *Main) NewToken() string { return m.NewTokenExpiring(m.nowTime().Add(365 * 24 * time.Hour)) }

func (m *Main) nowTime() time.Time {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.now()
}

// NewTokenExpiring issues a valid Bastion token with the given expiry.
func (m *Main) NewTokenExpiring(expires time.Time) string {
	raw := GenerateToken(m.t)
	m.mu.Lock()
	defer m.mu.Unlock()
	m.seq++
	rt := &regToken{id: fmt.Sprintf("tok-%03d", m.seq), raw: raw, expires: expires}
	m.tokens[raw] = rt
	m.byID[rt.id] = rt
	return raw
}

// TokenID returns the ID the fake gave a token it issued.
func (m *Main) TokenID(raw string) string {
	m.mu.Lock()
	defer m.mu.Unlock()
	if rt := m.tokens[raw]; rt != nil {
		return rt.id
	}
	return ""
}

// Revoke revokes a token and adds the feed entry of the kind token (R-BAS-015), as one commit.
func (m *Main) Revoke(raw string) iface.FeedEntry {
	m.mu.Lock()
	rt := m.tokens[raw]
	if rt == nil {
		m.mu.Unlock()
		m.t.Fatalf("maintest: unknown token")
	}
	rt.revoked = true
	m.mu.Unlock()
	return m.AddEntry(iface.FeedEntry{Kind: iface.FeedToken, Tokens: []string{rt.id}})
}

// AddEntry appends a feed entry; the ID and the time are the fake's unless set. It returns the entry as stored.
func (m *Main) AddEntry(e iface.FeedEntry) iface.FeedEntry {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.seq++
	if e.ID == "" {
		e.ID = fmt.Sprintf("evt-%05d", m.seq)
	}
	if e.At.IsZero() {
		e.At = m.now().UTC()
	}
	m.entries = append(m.entries, e)
	return e
}

// Reset makes the next feed read answer reset: true.
func (m *Main) Reset() { m.lock(func() { m.resetNext = true }) }

// SetVersion changes the interface version the fake speaks.
func (m *Main) SetVersion(v int) { m.lock(func() { m.version = v }) }

// SetBaseURLHonoured selects whether the handshake reports the base URL the Bastion sent (true, the default) or
// the fake's own URL (the main installation lacks the Bastion's host in server.additional_base_urls).
func (m *Main) SetBaseURLHonoured(on bool) { m.lock(func() { m.honoured = on }) }

// SetAnonymous sets anonymousReads of the handshake.
func (m *Main) SetAnonymous(on bool) { m.lock(func() { m.anonymous = on }) }

// SetRecordDownloads sets recordDownloads of the handshake.
func (m *Main) SetRecordDownloads(on bool) { m.lock(func() { m.record = on }) }

// SetFormats sets the handshake's format table (R-BAS-057); the default is [Formats].
func (m *Main) SetFormats(t iface.HandshakeFormats) { m.lock(func() { m.formats = t }) }

// SetBoundRepository sets the handshake's boundRepository and boundFormat (R-BAS-057, Q-BAS-563): the repository the main
// installation binds the Bastion's host to and its format; empty binds none, the default.
func (m *Main) SetBoundRepository(repo, format string) {
	m.lock(func() { m.bound, m.boundFormat = repo, format })
}

// SetHandover sets the registration's switch of the handover per blob (R-BAS-071): the handshake's member handover, and
// whether [Main.HandOver] hands anything over. Off by default, as for a new registration.
func (m *Main) SetHandover(on bool) { m.lock(func() { m.handover = on }) }

// SetConfiguration changes the configuration every following handshake sends (R-BAS-093): f receives [Configuration] with the
// switch of the handover and may change any member; nil sends it unchanged.
func (m *Main) SetConfiguration(f func(*iface.Configuration)) { m.lock(func() { m.configure = f }) }

// Configuration is the configuration a main installation sends for a new registration (R-BAS-093, R-LIM-046): the Internet preset
// with its five kind rules and the two Bastion profiles' figures, its flood figures, the slots (64, a quarter, a wait of 5 s), the
// anonymous ceiling and the throughput of 200 MB/s with a quarter for anonymous callers, all in Enforce, the web interface and its documentation off, the factory form of a time, and the switch handover as given;
// the revision is a new registration's, 1. It is a copy of the Bastion's built-in configuration (settings.Builtin), since this package of
// the infrastructure layer imports none of the domain: TestR_BAS_093_TheTestDoubleSendsTheBuiltInConfiguration (internal/bastion/settings)
// holds it to that, and TestR_BAS_093_ANewRegistrationIsTheBuiltInConfiguration (internal/app) holds the main installation's
// bastionmain.DefaultLimits and Internet preset to it as well.
func Configuration(handover bool) iface.Configuration {
	figure := func(v int64) *int64 { return &v }
	const anonymous, signedIn = "builtin-bastion-anonymous", "builtin-bastion-signed-in"
	return iface.Configuration{
		Revision: 1,
		Switches: iface.Switches{Handover: handover},
		Limits: iface.Limits{
			Mode: iface.ModeEnforce, Preset: iface.PresetInternet,
			Place: iface.PlaceTable{
				Rules: map[string]iface.Figures{
					anonymous: {
						RequestsPerSecond: figure(50), RequestsBurst: figure(2500), RequestsPerHour: figure(180000),
						CachedBytesPerSecond: figure(100_000_000), CachedBytesPerHour: figure(30_000_000_000),
						UncachedBytesPerSecond: figure(50_000_000), UncachedBytesPerHour: figure(9_000_000_000),
						UpstreamRequestsPerHour: figure(5200), ParallelTransfers: figure(270), BytesPerDay: figure(220_000_000_000),
						RefusedPerHour: figure(300),
					},
					signedIn: {
						RequestsPerSecond: figure(200), RequestsBurst: figure(5400), RequestsPerHour: figure(720000),
						CachedBytesPerSecond: figure(250_000_000), CachedBytesPerHour: figure(160_000_000_000),
						UncachedBytesPerSecond: figure(125_000_000), UncachedBytesPerHour: figure(20_000_000_000),
						UpstreamRequestsPerHour: figure(12000), ParallelTransfers: figure(340), BytesPerDay: figure(1_300_000_000_000),
						RefusedPerHour: figure(1000),
					},
				},
				AddressRules: []iface.AddressRule{},
				KindRules:    iface.KindRules{Anonymous: anonymous, User: signedIn, TechnicalToken: signedIn, CI: signedIn, Administrator: signedIn},
			},
			Flood: iface.Flood{
				Anonymous:      iface.FloodClass{RequestsPerSecond: 50, Burst: 2500, MissesPerMinute: 2500},
				Authenticated:  iface.FloodClass{RequestsPerSecond: 200, Burst: 4000, MissesPerMinute: 4000},
				GUI:            iface.FloodRate{RequestsPerSecond: 20, Burst: 100},
				FailedAuth:     iface.FailedAuth{MaxFailures: 20, WindowSeconds: 600, TimeoutSeconds: 900},
				Blocking:       iface.Blocking{Threshold: 3000, WindowSeconds: 60, DurationSeconds: 900, MaxDurationSeconds: 86400},
				ExemptNetworks: []string{},
			},
			Slots:            iface.Slots{MaxConcurrent: 64, AnonymousShare: 0.25, QueueTimeoutMillis: 5000},
			Throughput:       iface.Throughput{BytesPerSecond: figure(200_000_000), AnonymousShare: 0.25},
			AnonymousCeiling: iface.Ceiling{RequestsPerSecond: figure(100), Burst: figure(2000), RequestsPerHour: figure(36000)},
		},
		Display:     iface.Display{TimeFormat: iface.FactoryTimeFormat, Theme: iface.FactoryTheme, DefaultLocale: iface.FactoryLocale},
		Deployments: 1,

		TokenAsPassword: true,
	}
}

// Formats is the format table a main installation of today sends, filled from the formats' catalog.Facts in the order of
// the IDs (R-BAS-057):
// OCI with the registry root, its four replay headers and the bound prefix /v2/; the ClamAV definitions and Ansible Galaxy with
// 503 for a rate limit; NuGet, Ansible Galaxy and Conan with the longest wait of 30 s their clients are told (R-BAS-058); npm with its audit
// notice and NuGet with its warning as a replay header (R-BAS-099 row 5); Terraform with its discovery document as a bound prefix;
// Hugging Face with the six headers its client reads of an answer (formats/huggingface.md R-HF-010, R-HF-033); Ollama with the manifest's
// digest as a replay header (formats/ollama.md R-OLL-003) and the bound prefix /v2/ its BoundRegistry derives (R-EP-022); Maven with
// matrix parameters (formats/maven.md Q-MVN-51); apk and Conda with the defaults; Debian with the defaults and Release paired with its signature; RPM with its text errors (formats/rpm.md R-RPM-014) and repomd.xml paired with its signature (Q-BAS-45060); Hex with the defaults and its Erlang terms (formats/hex.md R-HEX-026); Cargo with the defaults and its galaxy errors (formats/cargo.md R-CARGO-008); RubyGems with the defaults and its text errors (formats/rubygems.md R-GEMS-007); pub with the defaults and its own errors (formats/pub.md R-PUB-005); Conan with the capabilities of its ping as a replay header and its text errors (formats/conan.md R-CONAN-007, R-CONAN-010); CRAN with the defaults and its text errors (formats/cran.md R-CRAN-007); VS Code extensions with npm's errors and the gallery's query as a read with a body (formats/vsx.md R-VSX-011). Cargo, Hex and VS Code extensions each have a constant route (Q-BAS-151980). The error shapes and the read routes that take a body are the formats' declarations (R-BAS-095): npm's npm
// with its three audit routes, Hugging Face's npm with the paths-info routes of a model and of a dataset, NuGet's text, OCI's and Ollama's distribution,
// OCI's with the token service's POST, Ansible Galaxy's and Cargo's galaxy, problem for the rest. Generic, which /files/ serves, has no entry.
func Formats() iface.HandshakeFormats {
	plain := func(id string) iface.HandshakeFormat {
		return iface.HandshakeFormat{
			ID: id, ReplayHeaders: []string{}, RateLimitedStatus: http.StatusTooManyRequests, BoundPrefixes: []string{},
			ErrorShape: iface.ErrorShapeProblem, ReadWithBody: []iface.BodyRoute{}, PairedDocuments: []iface.DocumentPair{}, ConstantRoutes: []iface.ConstantRoute{},
		}
	}
	oci := plain("oci")
	oci.RegistryRoot, oci.BoundPrefixes = true, []string{"/v2/"}
	oci.ReplayHeaders = []string{"Docker-Content-Digest", "Docker-Distribution-Api-Version", "Oci-Filters-Applied", "Link"}
	oci.ErrorShape, oci.ReadWithBody = iface.ErrorShapeDistribution, []iface.BodyRoute{{Method: http.MethodPost, Path: "/v2/_token"}}
	clamav := plain("clamav")
	clamav.RateLimitedStatus = http.StatusServiceUnavailable
	ansible, nuget := plain("ansible"), plain("nuget")
	ansible.RetryAfterMaxSeconds, nuget.RetryAfterMaxSeconds = 30, 30
	ansible.RateLimitedStatus = http.StatusServiceUnavailable
	ansible.ErrorShape, nuget.ErrorShape = iface.ErrorShapeGalaxy, iface.ErrorShapeText
	npm := plain("npm")
	npm.ReplayHeaders, npm.ErrorShape = []string{"Npm-Notice"}, iface.ErrorShapeNPM
	nuget.ReplayHeaders = []string{"X-Nuget-Warning"}
	for _, p := range []string{"/-/npm/v1/security/advisories/bulk", "/-/npm/v1/security/audits", "/-/npm/v1/security/audits/quick"} {
		npm.ReadWithBody = append(npm.ReadWithBody, iface.BodyRoute{Method: http.MethodPost, Path: "/api/npm/{project}/{repo}" + p})
	}
	terraform := plain("terraform")
	terraform.BoundPrefixes = []string{"/.well-known/terraform.json"}
	hf := plain("huggingface")
	hf.ReplayHeaders, hf.ErrorShape = []string{"X-Error-Code", "X-Error-Message", "X-Linked-Etag", "X-Linked-Size", "X-Repo-Commit", "X-Xet-Hash", "Link"}, iface.ErrorShapeNPM
	for _, p := range []string{
		"/api/models/{name}/paths-info/{rev}", "/api/models/{org}/{name}/paths-info/{rev}",
		"/api/datasets/{name}/paths-info/{rev}", "/api/datasets/{org}/{name}/paths-info/{rev}",
	} {
		hf.ReadWithBody = append(hf.ReadWithBody, iface.BodyRoute{Method: http.MethodPost, Path: "/api/huggingface/{project}/{repo}" + p})
	}
	ollama := plain("ollama")
	ollama.ReplayHeaders, ollama.ErrorShape = []string{"Docker-Content-Digest"}, iface.ErrorShapeDistribution
	ollama.BoundPrefixes = []string{"/v2/"}
	pypi := plain("pypi")
	pypi.ErrorShape = iface.ErrorShapeText
	helm := plain("helm")
	helm.ErrorShape = iface.ErrorShapeNPM
	gomod := plain("go")
	gomod.ErrorShape = iface.ErrorShapeText
	maven := plain("maven")
	maven.ErrorShape, maven.MatrixParameters = iface.ErrorShapeText, true
	rpm := plain("rpm")
	rpm.ErrorShape = iface.ErrorShapeText
	rpm.PairedDocuments = []iface.DocumentPair{{Document: "repodata/repomd.xml", Signature: "repodata/repomd.xml.asc"}}
	deb := plain("deb")
	deb.PairedDocuments = []iface.DocumentPair{{Document: "Release", Signature: "Release.gpg"}}
	cargo := plain("cargo")
	cargo.ErrorShape = iface.ErrorShapeGalaxy
	cargo.ConstantRoutes = []iface.ConstantRoute{{Path: "/api/cargo/{project}/{repo}/me", Page: "user-settings/tokens"}}
	composer := plain("composer")
	composer.ErrorShape = iface.ErrorShapeNPM
	composer.ReadWithBody = []iface.BodyRoute{{Method: http.MethodPost, Path: "/api/composer/{project}/{repo}/api/security-advisories"}}
	rubygems := plain("rubygems")
	rubygems.ErrorShape = iface.ErrorShapeText
	pub := plain("pub")
	pub.ErrorShape = iface.ErrorShapePub
	conan := plain("conan")
	conan.ReplayHeaders, conan.ErrorShape = []string{"X-Conan-Server-Capabilities"}, iface.ErrorShapeText
	conan.RetryAfterMaxSeconds = 30
	cran := plain("cran")
	cran.ErrorShape = iface.ErrorShapeText
	hex := plain("hex")
	hex.ErrorShape = iface.ErrorShapeErlangTerm
	hex.ConstantRoutes = []iface.ConstantRoute{{Path: "/api/hex/{project}/{repo}/installs/hex-1.x.csv", ContentType: "text/csv; charset=utf-8"}}
	vsx := plain("vsx")
	vsx.ErrorShape = iface.ErrorShapeNPM
	vsx.ConstantRoutes = []iface.ConstantRoute{{Path: "/api/vsx/{project}/{repo}/api/version", ContentType: "application/json", Body: `{"version":"1.5.0"}`}}
	vsx.ReadWithBody = []iface.BodyRoute{{Method: http.MethodPost, Path: "/api/vsx/{project}/{repo}/vscode/gallery/extensionquery"}}
	return iface.HandshakeFormats{ansible, plain("apk"), cargo, clamav, composer, conan, plain("conda"), cran, deb, gomod, helm, hex, hf, maven, npm, nuget, oci, ollama, pub, pypi, rpm, rubygems, terraform, vsx}
}

// SetDelay makes every request wait before it is answered.
func (m *Main) SetDelay(d time.Duration) { m.lock(func() { m.delay = d }) }

// SetDown cuts the fake off: every connection is closed without an answer.
func (m *Main) SetDown(down bool) { m.lock(func() { m.down = down }) }

// Force makes an operation ("handshake", "check", "feed", "downloads", "forward") answer a status with no
// body; zero removes it.
func (m *Main) Force(op string, status int) {
	m.lock(func() {
		if status == 0 {
			delete(m.forced, op)
		} else {
			m.forced[op] = status
		}
	})
}

// FailDownloads makes the next n downloads batches answer 503.
func (m *Main) FailDownloads(n int) { m.lock(func() { m.downloadsFail = n }) }

// SetForward sets the handler that answers forwarded requests after the Bastion token was checked. The default
// answers 200 with the marking class pass.
func (m *Main) SetForward(h http.HandlerFunc) { m.lock(func() { m.forward = h }) }

// SetCheck sets the function that answers the check.
func (m *Main) SetCheck(f func(iface.CheckRequest) iface.CheckAnswer) { m.lock(func() { m.check = f }) }

// Calls returns how many requests of an operation arrived: "handshake", "check", "feed", "downloads", "catalogue", "forward".
func (m *Main) Calls(op string) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.calls[op]
}

// Forwards returns the forwarded requests received so far.
func (m *Main) Forwards() []Forwarded {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]Forwarded(nil), m.forwards...)
}

// Checks returns the check requests received so far.
func (m *Main) Checks() []iface.CheckRequest {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]iface.CheckRequest(nil), m.checks...)
}

// Downloads returns the accepted batches in arrival order.
func (m *Main) Downloads() []iface.DownloadsRequest {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]iface.DownloadsRequest(nil), m.downloads...)
}

// DownloadEvents returns the events of all accepted batches.
func (m *Main) DownloadEvents() []iface.DownloadEvent {
	var out []iface.DownloadEvent
	for _, b := range m.Downloads() {
		out = append(out, b.Events...)
	}
	return out
}

// FeedReads returns the raw `after` parameters of the feed reads.
func (m *Main) FeedReads() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]string(nil), m.feedReads...)
}

// Replicas returns the Quader-Bastion-Replica values seen, with the time of the last request.
func (m *Main) Replicas() map[string]time.Time {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make(map[string]time.Time, len(m.replicas))
	for k, v := range m.replicas {
		out[k] = v
	}
	return out
}

// MaxInFlight is the highest number of requests being handled at once.
func (m *Main) MaxInFlight() int { return int(m.maxInFlight.Load()) }

// MaxAnonymousInFlight is the highest number of forwarded requests without an Authorization header being
// handled at once.
func (m *Main) MaxAnonymousInFlight() int { return int(m.maxAnon.Load()) }

// Headers returns the headers of the last request of an operation, or nil.
func (m *Main) Headers(op string) http.Header {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.headers[op]
}

// operation classifies a request path.
func operation(r *http.Request) string {
	switch r.URL.Path {
	case iface.PathHandshake:
		return iface.OperationHandshake
	case iface.PathCheck:
		return iface.OperationCheck
	case iface.PathFeed:
		return iface.OperationFeed
	case iface.PathDownloads:
		return iface.OperationDownloads
	case iface.PathCatalogue, iface.PathCatalogueDocuments, iface.PathCataloguePublic:
		return iface.OperationCatalogue
	}
	return "forward"
}

// raise lifts a high-water mark to n.
func raise(hi *atomic.Int64, n int64) {
	for {
		cur := hi.Load()
		if n <= cur || hi.CompareAndSwap(cur, n) {
			return
		}
	}
}

func (m *Main) serve(w http.ResponseWriter, r *http.Request) {
	op := operation(r)
	n := m.inFlight.Add(1)
	defer m.inFlight.Add(-1)
	raise(&m.maxInFlight, n)
	if op == "forward" && r.Header.Get("Authorization") == "" {
		raise(&m.maxAnon, m.anonFlight.Add(1))
		defer m.anonFlight.Add(-1)
	}
	m.mu.Lock()
	down, delay, version, forced := m.down, m.delay, m.version, m.forced[op]
	m.calls[op]++
	m.headers[op] = r.Header.Clone()
	if rep := r.Header.Get(iface.HeaderReplica); rep != "" {
		m.replicas[rep] = m.now()
	}
	m.mu.Unlock()
	if down {
		if hj, ok := w.(http.Hijacker); ok {
			if c, _, err := hj.Hijack(); err == nil {
				_ = c.Close()
			}
		}
		return
	}
	if delay > 0 {
		select {
		case <-time.After(delay):
		case <-r.Context().Done():
			return
		}
	}
	w.Header().Set(iface.HeaderInterface, strconv.Itoa(version))
	if forced != 0 {
		w.WriteHeader(forced)
		return
	}
	// The interface version check comes first (R-BAS-009), then the token.
	if r.Header.Get(iface.HeaderInterface) != strconv.Itoa(version) {
		m.problem(w, http.StatusBadRequest, iface.CodeInterfaceMismatch, version)
		return
	}
	bearer := r.Header.Get("Authorization")
	if op == "forward" {
		bearer = r.Header.Get(iface.HeaderAuthorization)
	}
	rt := m.validToken(strings.TrimPrefix(bearer, iface.BearerScheme+" "))
	if rt == nil {
		if op == "forward" && bearer == "" {
			m.forwardUnrecognized(w, r)
			return
		}
		m.problem(w, http.StatusUnauthorized, iface.CodeTokenInvalid, 0)
		return
	}
	switch op {
	case iface.OperationHandshake:
		m.handshake(w, r, rt)
	case iface.OperationCheck:
		m.checkOp(w, r)
	case iface.OperationFeed:
		m.feed(w, r)
	case iface.OperationDownloads:
		m.downloadsOp(w, r)
	case iface.OperationCatalogue:
		m.catalogueOp(w, r)
	default:
		m.forwardOp(w, r)
	}
}

func (m *Main) validToken(raw string) *regToken {
	m.mu.Lock()
	defer m.mu.Unlock()
	rt := m.tokens[raw]
	if rt == nil || rt.revoked || !m.now().Before(rt.expires) {
		return nil
	}
	return rt
}

func (m *Main) problem(w http.ResponseWriter, status int, code string, version int) {
	w.Header().Set("Content-Type", iface.ProblemMediaType)
	w.WriteHeader(status)
	body := map[string]any{"type": "about:blank", "title": http.StatusText(status), "status": status, "code": code}
	if code == iface.CodeInterfaceMismatch {
		body[iface.ProblemMemberInterfaceVersion] = version
	}
	_ = json.NewEncoder(w).Encode(body)
}

func (m *Main) writeJSON(w http.ResponseWriter, v any) {
	b, err := iface.Marshal(v)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", iface.MediaType)
	_, _ = w.Write(b)
}

func (m *Main) handshake(w http.ResponseWriter, r *http.Request, rt *regToken) {
	m.mu.Lock()
	cfg := Configuration(m.handover)
	if m.configure != nil {
		m.configure(&cfg)
	}
	base := m.srv.URL
	if m.honoured {
		base = forwardedOrigin(r, m.srv.URL)
	}
	hs := iface.Handshake{
		InterfaceVersion: m.version,
		Bastion:          iface.HandshakeBastion{Name: "partners", TokenID: rt.id, TokenExpiresAt: rt.expires.UTC()},
		Installation:     iface.HandshakeInstallation{BaseURL: m.srv.URL, Release: Release},
		ResponseBaseURL:  base,
		AnonymousReads:   m.anonymous,
		RecordDownloads:  m.record,
		Feed:             iface.HandshakeFeed{Cursor: m.cursorLocked().String()},
		ServerTime:       m.now().UTC(),
		Formats:          m.formats,
		BoundRepository:  m.bound,
		BoundFormat:      m.boundFormat,
		Configuration:    cfg,
	}
	m.mu.Unlock()
	m.writeJSON(w, hs)
}

// forwardedOrigin derives the origin from X-Forwarded-Proto, -Host and -Port as the main installation's
// resolver does (R-BAS-017), omitting a default port.
func forwardedOrigin(r *http.Request, fallback string) string {
	proto, host, port := r.Header.Get(iface.HeaderForwardedProto), r.Header.Get(iface.HeaderForwardedHost), r.Header.Get(iface.HeaderForwardedPort)
	if proto == "" || host == "" {
		return fallback
	}
	if port != "" && (proto != "https" || port != "443") && (proto != "http" || port != "80") {
		host = net.JoinHostPort(strings.Trim(host, "[]"), port)
	}
	return proto + "://" + host
}

// cursorLocked is the feed position now: the last entry, or a synthetic cursor at the clock.
func (m *Main) cursorLocked() iface.Cursor {
	if n := len(m.entries); n > 0 {
		return iface.Cursor{At: m.entries[n-1].At, ID: m.entries[n-1].ID}
	}
	return iface.Cursor{At: m.now().UTC()}
}

func (m *Main) checkOp(w http.ResponseWriter, r *http.Request) {
	var req iface.CheckRequest
	if err := iface.DecodeStrict(r.Body, &req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	m.mu.Lock()
	m.checks = append(m.checks, req)
	f := m.check
	m.mu.Unlock()
	m.writeJSON(w, f(req))
}

// feed answers like R-BAS-015: every entry after the cursor, plus every entry within the lookback behind it, in
// order, cut by limit.
func (m *Main) feed(w http.ResponseWriter, r *http.Request) {
	after := r.URL.Query().Get(iface.QueryAfter)
	limit, _ := strconv.Atoi(r.URL.Query().Get(iface.QueryLimit))
	cur, err := iface.ParseCursor(after)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.feedReads = append(m.feedReads, after)
	if m.resetNext {
		m.resetNext = false
		m.writeJSON(w, iface.FeedAnswer{Entries: []iface.FeedEntry{}, Cursor: iface.Cursor{At: m.now().UTC()}.String(), Reset: true})
		return
	}
	pos := -1
	if !cur.Synthetic() {
		for i, e := range m.entries {
			if e.ID == cur.ID {
				pos = i
			}
		}
		if pos < 0 {
			m.writeJSON(w, iface.FeedAnswer{Entries: []iface.FeedEntry{}, Cursor: iface.Cursor{At: m.now().UTC()}.String(), Reset: true})
			return
		}
	}
	// Two reads as R-BAS-015 says: every entry within the lookback up to and including the cursor, all of
	// them, and the entries after it, cut by the limit, so that a page always advances.
	out := []iface.FeedEntry{}
	more := false
	ahead := 0
	for i, e := range m.entries {
		within := e.At.After(cur.At.Add(-Lookback))
		// Behind the cursor: an entry up to the one the cursor names, or before the time of a synthetic cursor. These
		// are all sent while they lie within the lookback; the limit cuts only what follows (Q-BAS-152 relies on it).
		if i <= pos || (cur.Synthetic() && e.At.Before(cur.At)) {
			if within {
				out = append(out, e)
			}
			continue
		}
		if limit > 0 && ahead == limit {
			more = true
			break
		}
		out = append(out, e)
		ahead++
	}
	// The cursor names the last entry after the request's cursor; entries behind an entry never move it. A time without an entry
	// after it moves to the newest entry behind it, else to the clock (Q-BAS-587, Q-BAS-15532).
	next := after
	switch n := len(out); {
	case n > 0 && (ahead > 0 || cur.Synthetic()):
		next = iface.Cursor{At: out[n-1].At, ID: out[n-1].ID}.String()
	case cur.Synthetic():
		next = iface.Cursor{At: m.now().UTC()}.String()
	}
	m.writeJSON(w, iface.FeedAnswer{Entries: out, Cursor: next, More: more})
}

func (m *Main) downloadsOp(w http.ResponseWriter, r *http.Request) {
	var req iface.DownloadsRequest
	if err := iface.DecodeStrict(r.Body, &req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if err := req.ValidateNumber(); err != nil {
		http.Error(w, err.Error(), http.StatusUnprocessableEntity)
		return
	}
	m.mu.Lock()
	if m.downloadsFail > 0 {
		m.downloadsFail--
		m.mu.Unlock()
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	m.downloads = append(m.downloads, req)
	m.mu.Unlock()
	w.WriteHeader(http.StatusNoContent)
}

// forwardUnrecognized answers a request without a Bastion token as an ordinary request, unmarked.
func (m *Main) forwardUnrecognized(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("ordinary"))
}

func (m *Main) forwardOp(w http.ResponseWriter, r *http.Request) {
	body := make([]byte, 0, 64)
	if r.Body != nil {
		buf := make([]byte, 4096)
		for {
			n, err := r.Body.Read(buf)
			body = append(body, buf[:n]...)
			if err != nil {
				break
			}
		}
	}
	m.mu.Lock()
	m.forwards = append(m.forwards, Forwarded{Method: r.Method, Path: r.URL.EscapedPath(), Query: r.URL.RawQuery, Header: r.Header.Clone(), Body: body, At: m.now()})
	h := m.forward
	reason := Unforwardable(r.Method, r.URL.EscapedPath(), r.Header, m.formats, m.bound, m.boundFormat)
	m.mu.Unlock()
	if reason != "" {
		m.t.Errorf("the Bastion forwarded what the main installation refuses (%s): %s %s", reason, r.Method, r.URL.EscapedPath())
	}
	h(w, r)
}

// defaultForward answers 200 with the marking class pass.
func (m *Main) defaultForward(w http.ResponseWriter, _ *http.Request) {
	iface.Marking{Class: iface.ClassPass, Interface: m.versionNow()}.Set(w.Header())
	_, _ = w.Write([]byte("forwarded"))
}

func (m *Main) versionNow() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.version
}

// Mark writes a marking onto a response header, for forward handlers set by tests.
func (m *Main) Mark(w http.ResponseWriter, mk iface.Marking) {
	mk.Interface = m.versionNow()
	mk.Set(w.Header())
}

// HandOver answers a forward with a handover instead of the bytes, as the main installation does (R-BAS-073, storage.md
// R-STOR-095 steps 1 and 5), and reports whether it did: only while the switch of [Main.SetHandover] is on, only to a
// forward whose offer is well formed, and only for a blob of at most the offered size. Then it writes the answer: status 200,
// the marking mk with the class handover and the counted download, h in iface.HeaderHandover, Content-Length 0 and no body;
// headers the handler set before (the file's ETag) stay. Otherwise it writes nothing, and the handler answers with the
// bytes. A value EncodeHandover refuses fails the test and is not handed over.
func (m *Main) HandOver(w http.ResponseWriter, r *http.Request, mk iface.Marking, h iface.Handover) bool {
	m.mu.Lock()
	on, version := m.handover, m.version
	m.mu.Unlock()
	offer, offered, err := iface.HandoverOfferFrom(r.Header)
	if !on || !offered || err != nil || h.Size > offer.MaxSize {
		return false
	}
	v, err := iface.EncodeHandover(h)
	if err != nil {
		m.t.Errorf("maintest: the test's handover cannot be encoded: %v", err)
		return false
	}
	mk.Class, mk.Counted, mk.Interface = iface.ClassHandover, true, version
	mk.Set(w.Header())
	w.Header().Set(iface.HeaderHandover, v)
	w.Header().Set("Content-Length", "0")
	w.WriteHeader(http.StatusOK)
	return true
}

const base62 = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"

// GenerateToken returns a well-formed Bastion token (prefix, 43 random base62 digits, CRC-32 in 6 digits).
func GenerateToken(t testing.TB) string {
	t.Helper()
	return GenerateTokenWithPrefix(t, iface.TokenPrefix)
}

// GenerateTokenWithPrefix returns a well-formed token of the form of R-AUTH-022 with the given prefix, for example
// "qdr_pat_": the credential of a caller of the Bastion in a test.
func GenerateTokenWithPrefix(t testing.TB, prefix string) string {
	t.Helper()
	random := make([]byte, 43)
	if _, err := rand.Read(random); err != nil {
		t.Fatal(err)
	}
	b := []byte(prefix)
	for _, x := range random {
		b = append(b, base62[int(x)%62])
	}
	sum := uint64(crc32.ChecksumIEEE(b))
	tail := make([]byte, 6)
	for i := 5; i >= 0; i-- {
		tail[i] = base62[sum%62]
		sum /= 62
	}
	return string(b) + string(tail)
}

// Faulty is a transport that fails requests on command, for tests of the grace period and of reconnection: a
// transport error as a network cut gives, without the fake being involved.
type Faulty struct {
	Next http.RoundTripper
	down atomic.Bool
	// silent makes every request end as one that got no answer in time.
	silent atomic.Bool
	fail   atomic.Int64
	// after counts the requests that still pass before the link is cut, plus one; zero means no cut is planned.
	after atomic.Int64
}

// SetDown cuts or restores the link.
func (f *Faulty) SetDown(down bool) { f.down.Store(down) }

// SetSilent makes every request end at once with the error of a timeout, or restores the link: a main installation that does not
// answer, without a wait and without a short timeout of the client, which would also bound the requests that are to succeed.
func (f *Faulty) SetSilent(silent bool) { f.silent.Store(silent) }

// FailNext makes the next n requests fail.
func (f *Faulty) FailNext(n int) { f.fail.Store(int64(n)) }

// FailAfter lets the next n requests pass and then cuts the link, until SetDown(false) restores it: a failure
// in the middle of a sequence of requests (the second page of a feed read).
func (f *Faulty) FailAfter(n int) { f.after.Store(int64(n) + 1) }

// RoundTrip implements http.RoundTripper.
func (f *Faulty) RoundTrip(r *http.Request) (*http.Response, error) {
	if f.cutNow() {
		f.down.Store(true)
	}
	var err error
	switch {
	case f.down.Load() || f.take():
		err = &net.OpError{Op: "dial", Net: "tcp", Err: fmt.Errorf("maintest: link cut")}
	case f.silent.Load():
		err = &net.OpError{Op: "read", Net: "tcp", Err: os.ErrDeadlineExceeded}
	}
	if err != nil {
		if r.Body != nil {
			_ = r.Body.Close()
		}
		return nil, err
	}
	return f.Next.RoundTrip(r)
}

// cutNow counts a request against FailAfter and reports whether it is the first one that is cut.
func (f *Faulty) cutNow() bool {
	for {
		n := f.after.Load()
		if n <= 0 {
			return false
		}
		if f.after.CompareAndSwap(n, n-1) {
			return n == 1
		}
	}
}

func (f *Faulty) take() bool {
	for {
		n := f.fail.Load()
		if n <= 0 {
			return false
		}
		if f.fail.CompareAndSwap(n, n-1) {
			return true
		}
	}
}

// MemSpool is an in-memory audit spool with the markers of the running replicas for the tests of the download buffer (the spool and run
// methods of cache.Backend). Files are named by a counter so that two writes never collide.
type MemSpool struct {
	mu    sync.Mutex
	n     int
	files map[string]memFile
	// FailWrites makes SpoolWrite fail, for the case of a spool that cannot be written.
	FailWrites bool
	// FailRuns makes the three run methods fail; Now is the store's clock, nil time.Now. Set both before the spool is used.
	FailRuns atomic.Bool
	Now      func() time.Time
	runs     map[[2]string]time.Time
}

type memFile struct {
	replica string
	data    []byte
}

// NewMemSpool returns an empty spool.
func NewMemSpool() *MemSpool {
	return &MemSpool{files: map[string]memFile{}, runs: map[[2]string]time.Time{}}
}

// Files returns the contents of the spool, by file name.
func (s *MemSpool) Files() map[string]string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := map[string]string{}
	for k, f := range s.files {
		out[f.replica+"/"+k] = string(f.data)
	}
	return out
}
