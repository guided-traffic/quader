// Package formattest is the conformance kit of the format contract (R-ARCH-010):
// the in-memory Host a format runs against, the checks of R-ARCH-010 as a
// table-driven test a format calls from its own package, the fuzz helpers for
// Match and Inspect, and (in the subpackage crafted) the hostile inputs of check
// 6. The kit needs no PostgreSQL, no object store and no Valkey (R-ARCH-009
// acceptance): `go test ./internal/formats/...` runs it.
//
// The kit imports what the contract imports, so that check 7 runs the real
// formats.ServeRoute and the in-memory Host can hold a subject and a transaction
// (Q-ARCH-216). It never imports a concrete format.
package formattest

import (
	"bytes"
	"context"
	"crypto/md5"  //nolint:gosec // MD5 is one of the digests a repository stores
	"crypto/sha1" //nolint:gosec // SHA-1 is one of the digests a repository stores
	"crypto/sha256"
	"crypto/sha512"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/repository"
)

// DefaultBaseURL is the response base URL of the in-memory Host.
const DefaultBaseURL = "https://quader.test"

// HostOptions configure [NewHost]. The zero value is a local repository "main"
// of the format, with every authorization allowed and no data port.
type HostOptions struct {
	// Class is the class of the addressed repository; Local when empty.
	Class formats.Class
	// MaxUpload is the upload limit of a single request, the repository's and the system's in one (storage.md R-STOR-117): a body that
	// Ingest().Spool or Ingest().Bound reads past it answers 413 too_large. 0 sets none.
	MaxUpload int64
	// RepoKey is the repository key within the project "it"; "main" when empty.
	RepoKey string
	// RepoID is the id of the repository row; 1 when zero. FirstID is the id the Host's first item, package and version follow; 0
	// starts at 1. Check 31 gives the target of a copy another of both, so that two Hosts can share one data port.
	RepoID, FirstID int64
	// RemoteURL is the upstream of a remote repository, its remote.url; the repository is then built as the snapshot builds it, with the
	// format's spellings of a name bound to it (repository.Repository.Spellings). Empty: a remote without a remote section.
	RemoteURL string
	// Document holds further members of that remote repository's document beside remote (a format's settings member, remote.integrity
	// under the key "integrity", remote.cache and remote.availability under "cache" and "availability"); nil adds none.
	Document map[string]any
	// Form is a request header every GET and HEAD the Host builds carries, unless its sender sets that header to another value: the form of
	// a document a client asks for. The kit sets it (Check.readsForms); the zero value sets none.
	Form Form
	// BaseURL is the response base URL; [DefaultBaseURL] when empty.
	BaseURL string
	// NoPageLinks is an endpoint whose ui_base_url is empty (endpoints.md Q-EP-112): the link builder's Page answers "".
	NoPageLinks bool
	// Data is the in-memory twin of the format's data port. NewHost refuses it, as
	// the composition root does in production, when the descriptor declares a port
	// and Data does not implement it, or when Data is set and no port is declared. A twin that keeps times is [Clocked].
	Data any
	// Logins answers Host.Logins, the command-line login of an identity route (ADR-334); nil is formats.NoCommandLineLogins.
	Logins formats.CommandLineLogins
	// TrustedPublishing answers Host.TrustedPublishing (Q-ARCH-1502); nil is formats.NoTrustedPublishing.
	TrustedPublishing formats.TrustedPublishing
	// Grants answers Host.DownloadGrants, the download grant of a route that declares Route.DownloadGrant (ADR-340); nil is
	// formats.NoDownloadGrants, every URL unchanged.
	Grants formats.DownloadGrants
	// XetTokens answers Host.XetTokens, the Xet access token of R-HF-029 (ADR-486); nil is formats.NoXetTokens.
	XetTokens formats.XetTokens
	// UploadGrants answers Host.UploadGrants (ADR-486); nil is formats.NoUploadGrants, every URL unchanged.
	UploadGrants formats.UploadGrants
	// Files answers Host.Files, the hand-over to another repository's routes at /files/ (ADR-525); nil is formats.NoFileHandover.
	Files formats.FileHandover
	// Allow decides Authorize; nil allows every target.
	Allow func(formats.Target) error
	// RefuseArtifacts refuses every read the Host decides as one of an artifact, as the decision point does for a caller who reads
	// metadata alone (authorization.md R-AUTHZ-010, content:metadata-read): the kind of a decision is formats.DecisionKind's, as the
	// production host asks it (architecture.md Q-ARCH-140600). A listing (PathsAllowed) keeps its route's kind.
	// A download recorded on a route that is no Download is not counted for this caller (authorization.md Q-AUTHZ-42960).
	RefuseArtifacts bool
	// Reader is the request's caller as its read scope sees it, for a test of what a format makes for a caller whose read depends on the
	// package; nil leaves the scope to Allow and the endpoint, and it states no read set.
	Reader func() Reader
	// Admit is the admission of the download limits that Host.Serve runs for a GET that downloads a stored file (formats.ReadsContent) before the
	// status line (usage-and-limits.md R-LIM-021, R-LIM-036); nil admits. Check 16 refuses with it.
	Admit func(ctx context.Context, rq *formats.Request) error
	// Check answers ItemStore.Check, the checks of a download decided at a document (signatures.md Q-SIG-241); nil passes every item.
	Check func(ctx context.Context, rq *formats.Request, it formats.Item) error
	// Claim decides PackageWriter.Claim; nil allows.
	Claim func(formats.Target, formats.OwnershipWrite) error
	// Precheck decides Host.CheckOwnership, the read-only early form of Claim; nil allows.
	Precheck func(formats.Target, formats.OwnershipWrite) error
	// AutoClaim decides PackageWriter.AutoClaim, the namespace auto claim of R-REPO-023; nil answers that nothing was created
	// ("disabled").
	AutoClaim func(name string) (formats.AutoClaimResult, error)
	// Remote and Resolver are the engines; nil answers "not supported", as the
	// production Host does until an engine is bound.
	Remote   formats.RemoteFetcher
	Resolver formats.Resolver
	// Uploads is the upload-session port (R-STOR-011); nil answers not_implemented, as the production Host does until
	// the sessions are built.
	Uploads formats.UploadSessions
	// Now is the Host's clock, the time it gives an item, a version and a revision it stores; nil is time.Now. Check 36 gives every history
	// the same.
	Now func() time.Time
	// RestoredAt is system_state restored_at.
	RestoredAt time.Time
	// Vulnerabilities is the scanning's data an audit route reads (R-VULN-017, R-VULN-018); nil answers
	// formats.NoVulnerabilityData, as the production Host does until the scanning is wired.
	Vulnerabilities formats.VulnerabilityData
	// Markup is the renderer a format's documentation uses (ADR-196); nil answers [StandInMarkup], a deterministic stand-in that
	// escapes and wraps, where the production Host answers formats.NoMarkup until the renderer is wired.
	Markup formats.Markup
	// Verdicts answers Host.Signatures; nil answers formats.NoSignatureVerdicts.
	Verdicts formats.SignatureVerdicts
	// WikiDenied makes the Host answer as for a caller who reads the artifacts and not the wiki (R-AUTHZ-034): WikiReadable is
	// false and Authorize refuses a target whose part is the wiki as a missing resource. Check 15 sets it.
	WikiDenied bool
	// WikiDeniedIn is WikiDenied for a request to one of these repositories alone: the members of a virtual repository whose wiki the
	// caller may not read, while the other members' stays open.
	WikiDeniedIn []qname.Repo
	// Subject is who acts on every request the Host builds; the zero value is a
	// subject without a name, which is neither anonymous nor authenticated.
	Subject authz.Subject
	// Delivery are the delivery mode and rules of a remote repository (remote-curation.md R-CUR-001); nil is a remote that delivers
	// everything. Check 23 sets it; the Host then refuses through its Remote what the rules do not deliver, as the remote engine does.
	Delivery *DeliveryRules
	// Members are the members of a virtual repository, its deployment target among them: the repositories below the addressed one
	// that a request may name (formats.RepositoryAllowed). The items stay one store for every repository.
	Members []repository.Repository
	// Endpoint is the endpoint every request the Host builds arrived on (formats.Request.Endpoint): the zero value is one without
	// exposure rules. On one with rules (Rules) the Host builds its view (Exposure) from ExposureRules, and its fingerprint where the
	// options name none; NewHost panics on a view set here (Host.SetEndpoint). Check 35 sets one whose rules hide a version (R-EP-018).
	Endpoint formats.EndpointFacts
	// ExposureRules are the endpoint's exposure rules for the addressed repository (R-EP-012), checked as the API checks a rule and
	// decided with the decision point's own code (authz.RepositoryExposure, R-EP-013, Q-ARCH-1359): a target the server hides on the
	// endpoint, the Host hides. A rule exposes only while Enabled, and none exposes nothing.
	ExposureRules []authz.ExposureRuleInput
	// RuledMembers are the Members an enabled exposure rule of the endpoint is on as well, which decides what of a member names it
	// (authz.ExposureView.TellsHolder); nil is none.
	RuledMembers []qname.Repo
	// members are the Hosts of a virtual repository's Members where each holds its items, rows and upstream itself (check 21).
	members []*Host
}

// Reader is a caller of the kit's read scope ([HostOptions].Reader).
type Reader struct {
	// Reads decides a package; nil reads the whole repository.
	Reads func(pkg string) bool
	// Set is the fingerprint of the caller's read set (formats.ReadSet); "" is a caller whose scope states none, as the production host's
	// for a CI identity. A test gives one Set to one Reads.
	Set string
}

// Host is the in-memory implementation of formats.Host: an item store, the
// package rows with packages.rev_seq, links, renditions, notifications, an
// authorization table and the format's data port. It mirrors the production Host
// where a format can tell the difference: a package row write raises rev_seq once
// per package per transaction (Q-ARCH-212), a rolled-back transaction leaves no
// row and no notification, and the transaction is opaque. Every call that
// matters to a check is recorded.
type Host struct {
	f    formats.Format
	opts HostOptions
	repo *repository.Repository
	ref  formats.RepoRef

	// txMu runs the transactions one at a time (see Write); mu guards the maps and is never held across a transaction.
	txMu        sync.Mutex
	interleaved []func()

	// linked are the sources of the calls of Ingest().Link, in their order (Linked).
	linked []formats.SourceRef

	// sums are the checksum files of Ingest().DeclareChecksum (checksums.go).
	sums checksums

	mu        sync.Mutex
	nextID    int64
	items     map[string]*itemRec // by path
	byID      map[int64]*itemRec
	pkgs      map[string]*pkgRec // by normalized name
	pkgByID   map[formats.PackageID]*pkgRec
	vers      map[formats.VersionID]*verRec
	props     map[int64]map[string]string
	scripts   map[int64]scriptRow
	renders   map[formats.RenditionKey][]byte
	readings  Readings
	flights   map[formats.RenditionKey]*flight // the renders in flight, joined as formathost's cache joins them (Q-ARCH-1360)
	authz     []AuthorizeCall
	claims    []ClaimCall
	prechecks []ClaimCall
	notified  []Notification
	routes    []string // names of the routes served
	// answers are the statuses ServeRequest answered since forgetTargets, by route name, in order (check 13).
	answers map[string][]int
	hooks   []string // names of the storage hooks run, in order
	reads   [][]byte // package bytes handed to a handler
	served  bool     // an item was served to a response
	// servedPaths are the paths of the items the last request served, for check 13.
	servedPaths []string
	// recorded are the paths of the items whose download a format recorded itself (ItemStore.RecordDownload), in order.
	recorded  []string
	violation []string
	// decisions are the rights decisions of the last request ServeRequest ran, in the order they were made, and statusOut
	// says that its status line is out (check 21).
	decisions []Decision
	statusOut bool
	// missed and unknown are the notes of the last request ServeRequest ran, as the production Host writes them for the marking of a
	// 404 (bastion.md R-BAS-013, Q-BAS-70, check 25): what an authoritative lookup found missing ("package <name>", "path <path>" of a
	// local repository, "upstream <path>" that the upstream answered 404 for), and whether something made a 404 mean less (a serve-time
	// refusal, a NotFound of the remote engine that is no upstream 404). A refused decision is noted in decisions.
	missed  []string
	unknown bool
	// refuse, when set, refuses an Authorize call before Allow is asked: check 13 refuses a route its own action this way.
	refuse func(route string, t formats.Target) bool
	// removals are the removals Remove and a route's DeleteItems began, without the cascades their hooks ran (check 9).
	removals []removal
	// keep makes ServeRequest keep every answer with the state around its request in answered, and the number of the request it
	// runs in running (check 27).
	keep     bool
	running  int
	answered []answer
	// packageReads counts the reads of the package store (PackageReads).
	packageReads int
	// spooled counts the bytes Ingest().Spool took (SpooledBytes).
	spooled int64
	// exposure is what the endpoint with rules exposes of the addressed repository (SetEndpoint); nil on an endpoint without rules.
	exposure *authz.RepositoryExposure
}

// removal is one removal of items the Host began: the files its first event named, its reason, and whether a request made it.
type removal struct {
	paths   []string
	reason  string
	request bool
}

// noteMissing records that an authoritative lookup of the running request found what names missing for every subject.
func (h *Host) noteMissing(what string) {
	h.mu.Lock()
	h.missed = append(h.missed, what)
	h.mu.Unlock()
}

// noteUnknown records that the running request met something that makes a 404 mean less.
func (h *Host) noteUnknown() {
	h.mu.Lock()
	h.unknown = true
	h.mu.Unlock()
}

// Absence returns what the notes of the last request [Host.ServeRequest] ran amount to, as the marking stage reads them for a 404
// of a reader who may read the whole repository (R-BAS-013): absent when a lookup found something missing and nothing made the 404 mean
// less (no refused decision, no serve-time refusal, no NotFound of the remote engine that is no upstream 404); missed names what the
// lookups found missing.
func (h *Host) Absence() (absent bool, missed []string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	unknown := h.unknown
	for _, d := range h.decisions {
		unknown = unknown || !d.Allowed
	}
	return len(h.missed) > 0 && !unknown, append([]string(nil), h.missed...)
}

// Decision is one rights decision a format asked of the Host while a request ran (check 21, bastion.md R-BAS-081): a call of
// Authorize, whether it allowed or refused; a question of WikiReadable; a path of PathsAllowed, with the package the format's
// Classify places it in; a row of the read scope's MayRead.
type Decision struct {
	// Via names the call: "Authorize", "WikiReadable", "PathsAllowed", "MayRead" (a row of the read scope or of a read set) or "ReadSet"
	// (the fingerprint of a read set, which stands for every name).
	Via string
	// Package is the package the decision named, "" for a package-less one; Version and Path are the rest of its coordinate.
	Package, Version, Path string
	// Allowed is the answer.
	Allowed bool
	// AfterStatus says the status line of the request was out when the decision was made.
	AfterStatus bool
}

// noteDecision records a decision of the running request.
func (h *Host) noteDecision(d Decision) {
	h.mu.Lock()
	d.AfterStatus = h.statusOut
	h.decisions = append(h.decisions, d)
	h.mu.Unlock()
}

// Decisions returns the rights decisions of the last request [Host.ServeRequest] ran, in the order they were made.
func (h *Host) Decisions() []Decision {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]Decision(nil), h.decisions...)
}

// noteStatus records that the status line of the running request is out.
func (h *Host) noteStatus() {
	h.mu.Lock()
	h.statusOut = true
	h.mu.Unlock()
}

// statusLine is the response writer ServeRequest hands the route: it tells the Host when the status line goes out, so that a
// decision made after it is told apart (check 21).
type statusLine struct {
	http.ResponseWriter
	h *Host
}

func (w statusLine) WriteHeader(code int) {
	if code >= http.StatusOK {
		w.h.noteStatus()
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w statusLine) Write(p []byte) (int, error) {
	w.h.noteStatus()
	return w.ResponseWriter.Write(p)
}

func (w statusLine) Flush() {
	w.h.noteStatus()
	_ = http.NewResponseController(w.ResponseWriter).Flush()
}

func (w statusLine) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// AuthorizeCall is one call of Host.Authorize.
type AuthorizeCall struct {
	Route string
	// Kind is the request kind the decision was asked with (formats.DecisionKind).
	Kind   formats.RequestKind
	Target formats.Target
	// Repo is the repository the request acted on and Addressed the repository the client
	// addressed (they differ on a request derived for a member, Q-ARCH-252).
	Repo, Addressed string
}

// ClaimCall is one call of PackageWriter.Claim.
type ClaimCall struct {
	Target formats.Target
	Write  formats.OwnershipWrite
}

// Notification is a notification a committed transaction sent.
type Notification struct {
	Area    string
	Payload any
}

var _ formats.Host = (*Host)(nil)

// Clocked is a twin of a data port that keeps the time of what it stores: NewHost gives it the Host's clock ([HostOptions.Now]). In
// production one transaction gives a file, its version and the format's row one time.
type Clocked interface {
	UseClock(now func() time.Time)
}

// NewHost creates the in-memory Host of a format. It panics when the data port
// binding is wrong, like the composition root refuses to start, and when an
// endpoint's exposure rule is one the API refuses.
func NewHost(f formats.Format, o HostOptions) *Host {
	if o.Class == "" {
		o.Class = formats.Local
	}
	if o.RepoKey == "" {
		o.RepoKey = "main"
	}
	if o.BaseURL == "" {
		o.BaseURL = DefaultBaseURL
	}
	if o.RepoID == 0 {
		o.RepoID = 1
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	d := f.Descriptor()
	switch port := d.DataPort; {
	case port == nil && o.Data != nil:
		panic(fmt.Sprintf("formattest: %q declares no data port and HostOptions.Data is set", d.ID))
	case port != nil && o.Data == nil:
		panic(fmt.Sprintf("formattest: %q declares the data port %v and HostOptions.Data is not set", d.ID, port))
	case port != nil && !reflect.TypeOf(o.Data).Implements(port):
		panic(fmt.Sprintf("formattest: HostOptions.Data of type %T does not implement the data port %v of %q", o.Data, port, d.ID))
	}
	if t, ok := o.Data.(Clocked); ok {
		t.UseClock(o.Now)
	}
	h := &Host{
		f: f, opts: o,
		nextID:  o.FirstID,
		repo:    &repository.Repository{ID: strconv.FormatInt(o.RepoID, 10), Name: qname.Repo{Project: "it", Key: o.RepoKey}, Class: o.Class, Format: string(d.ID), Lifecycle: repository.Active},
		items:   map[string]*itemRec{},
		byID:    map[int64]*itemRec{},
		pkgs:    map[string]*pkgRec{},
		pkgByID: map[formats.PackageID]*pkgRec{},
		vers:    map[formats.VersionID]*verRec{},
		props:   map[int64]map[string]string{},
		scripts: map[int64]scriptRow{},
		renders: map[formats.RenditionKey][]byte{},
		flights: map[formats.RenditionKey]*flight{},
	}
	if o.RemoteURL != "" && o.Class == formats.Remote {
		h.repo = remoteRepository(f, o)
	}
	if len(o.Members) > 0 {
		r := repository.Assemble(*h.repo, o.Members, nil, 0)
		h.repo = &r
	}
	h.ref = formats.RepoRef{ID: o.RepoID, Name: qname.Repo{Project: "it", Key: o.RepoKey}, Class: o.Class, Format: d.ID}
	if m, ok := o.Remote.(*MemRemote); ok {
		m.note = h.noteRead
	}
	h.withDelivery(o)
	if err := h.SetEndpoint(o.Endpoint, o.ExposureRules...); err != nil {
		panic("formattest: " + err.Error())
	}
	return h
}

// remoteRepository builds the remote repository of the options with its upstream, over a catalog that holds the format alone.
func remoteRepository(f formats.Format, o HostOptions) *repository.Repository {
	cat := catalog.NewRegistry()
	cat.Register(formats.CatalogEntry(f))
	remote := map[string]any{"url": o.RemoteURL}
	doc := map[string]any{"remote": remote}
	for k, v := range o.Document {
		if k == "integrity" || k == "cache" || k == "availability" {
			remote[k] = v
			continue
		}
		doc[k] = v
	}
	cfg, err := json.Marshal(doc)
	if err != nil {
		panic("formattest: " + err.Error())
	}
	r, err := repository.Build(1, 1, qname.Repo{Project: "it", Key: o.RepoKey}, repository.Remote, string(f.Descriptor().ID), cfg, cat)
	if err != nil {
		panic("formattest: the remote repository does not build: " + err.Error())
	}
	r.ID, r.Lifecycle = strconv.FormatInt(o.RepoID, 10), repository.Active
	return &r
}

// SetPatterns gives the addressed repository include and exclude patterns, compiled as the format's own (R-REPO-005), under the next
// version of its configuration; its members and everything else stay. A fixture that assembles the repository itself calls it afterwards.
func (h *Host) SetPatterns(t testing.TB, include, exclude []string) {
	t.Helper()
	cat := catalog.NewRegistry()
	cat.Register(formats.CatalogEntry(h.f))
	cfg, err := json.Marshal(map[string][]string{"includePatterns": include, "excludePatterns": exclude})
	if err != nil {
		t.Fatal(err)
	}
	r, err := repository.Build(1, h.repo.Version+1, h.repo.Name, h.repo.Class, h.repo.Format, cfg, cat)
	if err != nil {
		t.Fatalf("formattest: the patterns do not build: %v", err)
	}
	r.ID, r.Lifecycle, r.Config, r.Serving = h.repo.ID, h.repo.Lifecycle, h.repo.Config, h.repo.Serving+1
	if ms := h.repo.Members(); len(ms) > 0 {
		r = repository.Assemble(r, ms, nil, 0)
	}
	*h.repo = r
}

// Format returns the format the Host serves.
func (h *Host) Format() formats.Format { return h.f }

// Repo returns the addressed repository as the format sees it.
func (h *Host) Repo() *repository.Repository { return h.repo }

// ItemProperties returns a copy of the namespaced properties a storage hook set on the item id (SetProperties); nil for none.
func (h *Host) ItemProperties(id int64) map[string]string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return maps.Clone(h.props[id])
}

// Ref returns the addressed repository as a hook meets it.
func (h *Host) Ref() formats.RepoRef { return h.ref }

// Authorizations returns the calls of Authorize so far.
func (h *Host) Authorizations() []AuthorizeCall {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]AuthorizeCall(nil), h.authz...)
}

// ServedPaths returns the paths of the items the last request [Host.ServeRequest] ran served to its response.
func (h *Host) ServedPaths() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]string(nil), h.servedPaths...)
}

// SpooledBytes returns the bytes the format's requests spooled through Ingest().Spool since the host was made: what a request stages in
// the replica's spool (storage.md R-STOR-004).
func (h *Host) SpooledBytes() int64 {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.spooled
}

// RecordedDownloads returns the paths of the items whose download the format recorded through ItemStore.RecordDownload, in order
// (R-API-079).
func (h *Host) RecordedDownloads() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]string(nil), h.recorded...)
}

// ForgetRenditions empties the rendition cache and the reading cache, as a replica's are after its start or without the entry they
// evicted: a format's test shows that what it serves does not depend on an entry it put.
func (h *Host) ForgetRenditions() { h.forgetRenditions() }

// forgetRenditions empties both caches, for check 21's run of a case under another Allow function.
func (h *Host) forgetRenditions() {
	h.mu.Lock()
	clear(h.renders)
	h.mu.Unlock()
	h.readings.Forget()
}

// forgetTargets clears what Authorize, CheckOwnership and Claim recorded, so that a check reads the targets of one
// request and not those of its seed.
func (h *Host) forgetTargets() {
	h.mu.Lock()
	h.authz, h.claims, h.prechecks = nil, nil, nil
	h.answers = nil
	h.mu.Unlock()
}

// answersOf returns the statuses the route answered since forgetTargets, in order.
func (h *Host) answersOf(route string) []int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]int(nil), h.answers[route]...)
}

// Claims returns the calls of Claim so far.
func (h *Host) Claims() []ClaimCall {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]ClaimCall(nil), h.claims...)
}

// Notifications returns what committed transactions sent, in order.
func (h *Host) Notifications() []Notification {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]Notification(nil), h.notified...)
}

// Violations returns the contract violations the Host noticed while routes ran:
// package bytes in the response of a route that is no content route.
func (h *Host) Violations() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]string(nil), h.violation...)
}

// HooksRun returns the names of the storage hooks the Host ran ("OnCommit",
// "OnItemsRemoved", "OnItemsRestored"), in order: check 9 asks that a change case
// drives each one the format has.
func (h *Host) HooksRun() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]string(nil), h.hooks...)
}

func (h *Host) noteHook(name string) {
	h.mu.Lock()
	h.hooks = append(h.hooks, name)
	h.mu.Unlock()
}

// RoutesServed returns the names of the routes [Host.Serve] ran, in order.
func (h *Host) RoutesServed() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]string(nil), h.routes...)
}

func (h *Host) noteRead(b []byte) {
	h.mu.Lock()
	h.reads = append(h.reads, append([]byte(nil), b...))
	h.mu.Unlock()
}

func (h *Host) id() int64 {
	h.nextID++
	return h.nextID
}

// Begin implements formats.Host: the request gets the state its allowed write decisions are kept in (decided.go); nothing is to release.
func (h *Host) Begin(rq *formats.Request) func() {
	rq.Request = rq.WithContext(context.WithValue(rq.Context(), decisionsKey{}, &decisions{route: rq.Route, addressed: rq.Repo.Name}))
	return func() {}
}

// Authorize implements formats.Host. The request kind is the production host's (formats.DecisionKind).
func (h *Host) Authorize(_ context.Context, rq *formats.Request, t formats.Target) error {
	kind := formats.DecisionKind(rq.Route, t, h.f.Classify)
	h.mu.Lock()
	h.authz = append(h.authz, AuthorizeCall{Route: rq.Route.Name, Kind: kind, Target: t, Repo: rq.Repo.Name.String(), Addressed: rq.Addressed().String()})
	refuse := h.refuse
	h.mu.Unlock()
	var err error
	if refuse != nil && refuse(rq.Route.Name, t) || t.Part == authz.PartWiki && h.wikiDenied(rq) || h.opts.RefuseArtifacts && kind == formats.KindArtifact {
		err = refusal(t)
	} else {
		err = h.authorizeAt(rq.Repo.Name, t)
	}
	h.noteDecision(Decision{Via: "Authorize", Package: t.Package, Version: t.Version, Path: t.Path, Allowed: err == nil})
	if err == nil {
		decisionsOf(rq).allow(rq, kind, t)
	}
	return err
}

// refusal is the decision point's answer to a target it refuses: a read is a missing resource (R-AUTHZ-016), any other action
// a 403.
func refusal(t formats.Target) error {
	for _, a := range t.Actions {
		if a != formats.ActionRead {
			return errs.E(errs.Forbidden, errs.CodeForbidden, "The caller may not "+string(a)+" here.")
		}
	}
	return authz.NotFound()
}

// authorize decides a target of the Host's own repository, authorizeAt one of the repository: the Host's own or a member of it.
func (h *Host) authorize(t formats.Target) error { return h.authorizeAt(h.repo.Name, t) }

func (h *Host) authorizeAt(repo qname.Repo, t formats.Target) error {
	if err := h.ceilingAt(repo, t); err != nil {
		return err
	}
	if h.opts.Allow != nil {
		return h.opts.Allow(t)
	}
	return nil
}

// SetEndpoint makes the endpoint the requests the Host builds after it come through, with the endpoint's exposure rules for the
// addressed repository when it has rules (HostOptions.Endpoint, HostOptions.ExposureRules): the Host checks the rules as the API checks
// a rule, gives the endpoint the view the decision point would build from them and decides every target of a request under them, so a
// test seeds through an endpoint without rules, whose writes are no reads of the endpoint, and reads through one with rules. A rule
// without a name is named rule-<n>; an endpoint with rules and none exposes nothing. It refuses a view the endpoint brings itself, rules
// for an endpoint without rules, and a rule the API refuses.
func (h *Host) SetEndpoint(e formats.EndpointFacts, rules ...authz.ExposureRuleInput) error {
	switch {
	case e.Exposure != nil:
		return fmt.Errorf("the endpoint %q brings its own exposure view: the Host builds it from the endpoint's rules", e.Name)
	case !e.Rules && len(rules) > 0:
		return fmt.Errorf("the endpoint %q has no exposure rules and %d rules are given", e.Name, len(rules))
	case !e.Rules:
		h.opts.Endpoint, h.opts.ExposureRules, h.exposure = e, nil, nil
		return nil
	}
	named := slices.Clone(rules)
	for i := range named {
		if named[i].Name == "" {
			named[i].Name = "rule-" + strconv.Itoa(i+1)
		}
	}
	cat := catalog.NewRegistry()
	cat.Register(formats.CatalogEntry(h.f))
	repo := authz.ExposedRepository{Name: h.repo.Name, Class: h.repo.Class, Format: h.repo.Format}
	if rs, ok := h.repo.Remote(); ok {
		repo.UpstreamURL = rs.URL
	}
	for _, m := range h.repo.Members() {
		if !m.TakesPart() {
			continue
		}
		member := authz.ExposedRepository{Name: m.Name, Class: m.Class, Format: m.Format, Ruled: slices.Contains(h.opts.RuledMembers, m.Name)}
		if rs, ok := m.Remote(); ok {
			member.UpstreamURL = rs.URL
		}
		repo.Members = append(repo.Members, member)
	}
	x, err := authz.NewRepositoryExposure(cat, repo, named)
	if err != nil {
		return err
	}
	e.Exposure = x.View()
	if e.ExposureFingerprint == "" {
		e.ExposureFingerprint = "kit:" + e.Name
	}
	h.opts.Endpoint, h.opts.ExposureRules, h.exposure = e, named, x
	return nil
}

// UseEndpoint is SetEndpoint for a test: a refusal fails it.
func (h *Host) UseEndpoint(t testing.TB, e formats.EndpointFacts, rules ...authz.ExposureRuleInput) {
	t.Helper()
	if err := h.SetEndpoint(e, rules...); err != nil {
		t.Fatalf("formattest: %v", err)
	}
}

// requestEndpoint panics on a request whose endpoint is not the Host's where either has exposure rules: the Host decides a request's
// targets under the rules of its own endpoint (SetEndpoint), so a request that brings another endpoint with rules, its own view or no
// rules where the Host has some would be decided under a ceiling the format does not see, which no server does.
func (h *Host) requestEndpoint(rq *formats.Request) {
	e, own := rq.Endpoint, h.opts.Endpoint
	if !e.Rules && !own.Rules {
		return
	}
	if e.Rules && own.Rules && e.Name == own.Name && e.Exposure == own.Exposure {
		return
	}
	panic(fmt.Sprintf("formattest: the request comes through the endpoint %q (rules %v) and the Host's endpoint is %q (rules %v): "+
		"give an endpoint with rules to the Host with SetEndpoint or HostOptions.ExposureRules, never to the request alone", e.Name, e.Rules,
		own.Name, own.Rules))
}

// ceilingAt is the endpoint's exposure as the decision point applies it to every action of a target before any grant (R-EP-013): on an
// endpoint with rules, authz.RepositoryExposure decides the target on the Host's rules with the decision point's own code, a write
// 403 endpoint_read_only and a read the 404 of a missing resource unless an enabled rule exposes it. A path without a package of a
// format with package names is hidden by every rule unless the format cuts its documents (catalog.Exposure.Documents, endpoints.md
// Q-EP-115), and path patterns, versions, pre-releases and the class a format exposes whole decide as on the server. Without rules it
// admits everything. A target of a member of the Host's virtual repository is decided on the same rules, read in the member's names.
func (h *Host) ceilingAt(repo qname.Repo, t formats.Target) error {
	if h.exposure == nil {
		return nil
	}
	return h.exposure.Refusal(authz.Coordinate{Repository: repo, Path: t.Path, Package: t.Package, Version: t.Version, Actions: t.Actions, Part: t.Part})
}

// wikiDenied reports whether the options close the wiki of the repository rq reads from; a nil rq reads from the Host's own.
func (h *Host) wikiDenied(rq *formats.Request) bool {
	repo := h.repo
	if rq != nil && rq.Repo != nil {
		repo = rq.Repo
	}
	return h.opts.WikiDenied || slices.Contains(h.opts.WikiDeniedIn, repo.Name)
}

// WikiReadable implements formats.Host: false when the options say the caller may not read the wiki, else what Allow says of
// the target as a read. It is a question and records no Authorize call; it is one of the request's decisions (check 21).
func (h *Host) WikiReadable(_ context.Context, rq *formats.Request, t formats.Target) bool {
	ok := !h.wikiDenied(rq)
	if ok {
		t.Part, t.Actions = authz.PartWiki, []formats.Action{formats.ActionRead}
		ok = h.authorizeAt(repoOf(h, rq), t) == nil
	}
	h.noteDecision(Decision{Via: "WikiReadable", Package: t.Package, Version: t.Version, Path: t.Path, Allowed: ok})
	return ok
}

// ReadableAnonymously implements formats.Host as R-AUTHZ-009 rule 6 decides it for the options' repositories: the repository the client
// addressed (the host's own for a member's request) has public artifacts and, when it is virtual, so has every member of the options.
// The kit has no endpoint that refuses a caller without a credential. It is a question and records nothing.
func (h *Host) ReadableAnonymously(_ context.Context, rq *formats.Request) bool {
	public := func(r *repository.Repository) bool { return r.Visibility.Artifacts == repository.LevelPublic }
	if rq == nil || rq.Repo == nil {
		return false
	}
	addressed := rq.Repo
	if rq.Addressed() == h.repo.Name {
		addressed = h.repo
	}
	if !public(addressed) {
		return false
	}
	if addressed.Class == repository.Virtual {
		for i := range h.opts.Members {
			if !public(&h.opts.Members[i]) {
				return false
			}
		}
	}
	return true
}

// PathsAllowed implements formats.Host: the Allow function of the options decides each path with the coordinate the format's Classify
// gives it, and nothing is recorded as an Authorize call (the listing form writes no audit event). Each path is one of the request's
// decisions, in the package Classify places it in (check 21).
func (h *Host) PathsAllowed(ctx context.Context, rq *formats.Request, a formats.Action, paths []string) ([]bool, error) {
	decide, err := h.PathsDecision(ctx, rq, a)
	if err != nil {
		return nil, err
	}
	return decide(paths)
}

// PathsDecision implements formats.Host over the same decision as PathsAllowed, whose call each path is recorded as.
func (h *Host) PathsDecision(_ context.Context, rq *formats.Request, a formats.Action) (func(paths []string) ([]bool, error), error) {
	return func(paths []string) ([]bool, error) { return h.pathsAllowed(rq, a, paths), nil }, nil
}

func (h *Host) pathsAllowed(rq *formats.Request, a formats.Action, paths []string) []bool {
	out := h.allowedPaths(repoOf(h, rq), a, paths)
	if h.opts.RefuseArtifacts && a == formats.ActionRead && rq != nil && rq.Route != nil && rq.Route.Kind.RequestKind() == formats.KindArtifact {
		out = make([]bool, len(paths))
	}
	for i, p := range paths {
		info := h.f.Classify(formats.Path{Path: p})
		h.noteDecision(Decision{Via: "PathsAllowed", Package: info.Package, Version: info.Version, Path: p, Allowed: out[i]})
	}
	return out
}

// repoOf is the repository a question of the request is about: the member's or the Host's own, which a nil request stands for.
func repoOf(h *Host, rq *formats.Request) qname.Repo {
	if rq == nil || rq.Repo == nil {
		return h.repo.Name
	}
	return rq.Repo.Name
}

func (h *Host) allowedPaths(repo qname.Repo, a formats.Action, paths []string) []bool {
	out := make([]bool, len(paths))
	for i, p := range paths {
		info := h.f.Classify(formats.Path{Path: p})
		t := formats.Target{Package: info.Package, Version: info.Version, Path: p, Actions: []formats.Action{a}}
		out[i] = h.authorizeAt(repo, t) == nil
	}
	return out
}

// CheckOwnership implements formats.Host: it records the call and asks Precheck.
func (h *Host) CheckOwnership(_ context.Context, _ *formats.Request, t formats.Target, w formats.OwnershipWrite) error {
	h.mu.Lock()
	h.prechecks = append(h.prechecks, ClaimCall{Target: t, Write: w})
	h.mu.Unlock()
	if h.opts.Precheck != nil {
		return h.opts.Precheck(t, w)
	}
	return nil
}

// OwnershipChecks returns the calls of CheckOwnership so far.
func (h *Host) OwnershipChecks() []ClaimCall {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]ClaimCall(nil), h.prechecks...)
}

// Ingest implements formats.Host.
func (h *Host) Ingest() formats.Ingestor { return ingestor{h} }

// Fill stores a remote repository's file at p as the remote engine stores what it fetched (items.Store.Commit with Origin Fill): the
// item and the rows the format's OnCommit writes commit together, the inspection of the format's FillInspector reaches the hook as
// CommitEvent.Inspection, the actor is the system's, and the same content at the same path is an identical fill that runs no hook.
// Check 28 stores a version's plan with it. Nothing held the content: CommitEvent.Verified is empty. A fill the caller hands no
// inspection, and whose commit asks for the documents one reads (errs.DocumentChanged), is inspected by the format and committed again, as
// the engine does (errs.DocumentTries).
func (h *Host) Fill(ctx context.Context, p formats.Path, mediaType string, data []byte, ins *formats.Inspection) (formats.Committed, error) {
	return h.FillHeld(ctx, p, mediaType, data, ins, formats.Digests{})
}

// FillHeld is Fill of content the engine held to the digests verified, those the format announced (BeforeArtifact) under a binding
// checksum policy: they reach the hook as CommitEvent.Verified.
func (h *Host) FillHeld(ctx context.Context, p formats.Path, mediaType string, data []byte, ins *formats.Inspection, verified formats.Digests) (formats.Committed, error) {
	have := digests(data)
	for _, c := range []struct{ want, got []byte }{
		{verified.SHA256, have.SHA256}, {verified.SHA512, have.SHA512}, {verified.SHA1, have.SHA1}, {verified.MD5, have.MD5},
	} {
		if c.want != nil && !bytes.Equal(c.want, c.got) {
			// The engine stores nothing of a body that differs from what it is held to (R-REPO-041).
			return formats.Committed{}, errs.E(errs.UpstreamFailed, errs.CodeUpstreamIntegrityMismatch, "The body differs from the announced digest.")
		}
	}
	if err := checkPaths(formats.Commit{Path: p}); err != nil {
		return formats.Committed{}, err
	}
	out, err := h.fill(ctx, p, mediaType, data, ins, verified)
	for try := 1; ins == nil && errs.IsDocumentChanged(err) && h.inspectsFill(p) && try < errs.DocumentTries; try++ {
		var own *formats.Inspection
		if own, err = h.inspectFill(ctx, p, data, false); err == nil {
			out, err = h.fill(ctx, p, mediaType, data, own, verified)
		}
	}
	return out, err
}

// fill is one commit of FillHeld.
func (h *Host) fill(ctx context.Context, p formats.Path, mediaType string, data []byte, ins *formats.Inspection, verified formats.Digests) (formats.Committed, error) {
	var out formats.Committed
	err := h.transact(ctx, nil, func(tx formats.Tx, w formats.PackageWriter) error {
		mt := tx.(*memTx)
		h.mu.Lock()
		old := h.items[p.Path]
		replaced := old != nil && !old.removed
		if replaced && slices.Equal(old.digests.SHA256, digests(data).SHA256) {
			h.mu.Unlock()
			out = formats.Committed{Item: old.ref, Identical: true}
			return nil
		}
		var prior []byte
		if replaced {
			prior = old.digests.SHA256
		}
		rec := h.putLocked(p.Path, mediaType, data, &mt.undo)
		h.mu.Unlock()
		out = formats.Committed{Item: rec.ref, Created: !replaced, Overwritten: replaced}
		h.noteHook("OnCommit")
		return h.f.OnCommit(inTx(ctx), tx, formats.CommitEvent{
			Origin: formats.OriginFill, Repo: h.ref, Item: rec.ref, Path: p, Size: int64(len(data)), Digests: rec.digests, Verified: verified,
			Inspection: ins, Replaced: replaced, ReplacedSHA256: prior, Packages: w, Data: h.opts.Data,
		})
	})
	return out, err
}

// Items implements formats.Host.
func (h *Host) Items() formats.ItemStore {
	if len(h.opts.members) > 0 {
		return memberItems{itemStore{h}}
	}
	return itemStore{h}
}

// Packages implements formats.Host.
func (h *Host) Packages() formats.PackageStore {
	if len(h.opts.members) > 0 {
		return memberPackages{h}
	}
	return packageStore{h}
}

// Remote implements formats.Host.
func (h *Host) Remote() formats.RemoteFetcher {
	if len(h.opts.members) > 0 {
		return memberRemote{h}
	}
	if h.opts.Remote != nil {
		return notingRemote{RemoteFetcher: h.opts.Remote, h: h}
	}
	return unsupportedRemote{}
}

// notingRemote notes what an answer of the remote engine means for the marking of a 404, as the production Host's remote wrapper
// does (R-BAS-013, Q-BAS-70): a NotFound marked absent (the upstream answered 404 or 410) is a lookup that found the item missing, any
// other NotFound (not cached offline, a gone package, a format's gate) a 404 that proves nothing.
type notingRemote struct {
	formats.RemoteFetcher
	h *Host
}

func (r notingRemote) note(p formats.Path, err error) {
	switch {
	case err == nil:
	case errs.IsAbsent(err):
		r.h.noteMissing("upstream " + p.Path)
	case errs.KindOf(err) == errs.NotFound:
		r.h.noteUnknown()
	}
}

func (r notingRemote) Metadata(ctx context.Context, rq *formats.Request, p formats.Path, variant string) (*formats.RemoteDocument, error) {
	if err := r.h.mayHandOut(ctx, rq.Repo.Name, p.Path); err != nil {
		return nil, err
	}
	d, err := r.RemoteFetcher.Metadata(ctx, rq, p, variant)
	r.note(p, err)
	return d, err
}

func (r notingRemote) MetadataSince(ctx context.Context, rq *formats.Request, p formats.Path, variant string, since time.Time) (*formats.RemoteDocument, error) {
	if err := r.h.mayHandOut(ctx, rq.Repo.Name, p.Path); err != nil {
		return nil, err
	}
	d, err := r.RemoteFetcher.MetadataSince(ctx, rq, p, variant, since)
	r.note(p, err)
	return d, err
}

func (r notingRemote) EnsureCurrent(ctx context.Context, rq *formats.Request, p formats.Path, variant string) (*formats.RemoteDocument, formats.Currency, error) {
	if err := r.h.mayHandOut(ctx, rq.Repo.Name, p.Path); err != nil {
		return nil, 0, err
	}
	d, c, err := r.RemoteFetcher.EnsureCurrent(ctx, rq, p, variant)
	r.note(p, err)
	return d, c, err
}

// Query holds the path of a pass-through as the other reads of the remote are held; its answer is no stored file, so nothing is noted.
func (r notingRemote) Query(ctx context.Context, rq *formats.Request, q formats.Query) (*formats.QueryResult, error) {
	if err := r.h.mayHandOut(ctx, rq.Repo.Name, q.Path.Path); err != nil {
		return nil, err
	}
	return r.RemoteFetcher.Query(ctx, rq, q)
}

// Artifact serves a file the Host holds at the path as the remote engine serves its cache: through the Host's item store, with the
// serve checks, the admission of a download and the content address (R-LIM-021, R-STOR-012). Any other file the fake engine answers.
func (r notingRemote) Artifact(ctx context.Context, rq *formats.Request, p formats.Path, d formats.Digests, w http.ResponseWriter) error {
	if err := r.h.mayHandOut(ctx, rq.Repo.Name, p.Path); err != nil {
		return err
	}
	if it, cached := r.cached(p); cached {
		return itemStore{r.h}.Serve(ctx, rq, w, it, formats.ServeStored)
	}
	err := r.RemoteFetcher.Artifact(ctx, rq, p, d, w)
	r.note(p, err)
	return err
}

// cached is the file the Host holds at the path.
func (r notingRemote) cached(p formats.Path) (formats.Item, bool) {
	r.h.mu.Lock()
	defer r.h.mu.Unlock()
	rec, ok := r.h.items[p.Path]
	if !ok || rec.removed {
		return formats.Item{}, false
	}
	return r.h.itemOf(rec), true
}

// FetchOwn answers a file the Host holds at the path through its item store too, and any other the fake engine.
func (r notingRemote) FetchOwn(ctx context.Context, rq *formats.Request, p formats.Path, d formats.Digests, keep int64) ([]byte, error) {
	if _, cached := r.cached(p); cached {
		return fetchOwn(ctx, r, rq, p, d, keep)
	}
	if err := r.h.mayHandOut(ctx, rq.Repo.Name, p.Path); err != nil {
		return nil, err
	}
	b, err := r.RemoteFetcher.FetchOwn(ctx, rq, p, d, keep)
	r.note(p, err)
	return b, err
}

// Resolver implements formats.Host.
func (h *Host) Resolver() formats.Resolver {
	if h.opts.Resolver != nil {
		return heldResolver{h.opts.Resolver, h}
	}
	return Resolver{}
}

// heldResolver holds a virtual repository's artifact to the request's decisions before the test's resolver answers it (decided.go).
type heldResolver struct {
	formats.Resolver
	h *Host
}

func (r heldResolver) Artifact(ctx context.Context, rq *formats.Request, p formats.Path, info formats.PathInfo, w http.ResponseWriter) error {
	if err := r.h.mayHandOut(ctx, rq.Repo.Name, p.Path); err != nil {
		return err
	}
	return r.Resolver.Artifact(ctx, rq, p, info, w)
}

// Resolver is the resolver of a Host without one: virtual resolution is not supported, and the read scope of a
// listing or a document is the Allow function of the request's Host, as the production host's is the decision point. A
// test's resolver embeds it for what it does not answer itself.
type Resolver struct{ unsupportedResolver }

// ReadScope implements formats.Resolver with [kitScope] of the request's Host.
func (Resolver) ReadScope(_ context.Context, rq *formats.Request, _ []qname.Repo) (formats.ReadScope, error) {
	h, ok := rq.Host.(*Host)
	if !ok {
		return nil, notSupported()
	}
	s := kitScope{h: h}
	if h.opts.Reader != nil {
		r := h.opts.Reader()
		s.reader = &r
	}
	return s, nil
}

// Plan implements formats.Resolver for a remote repository addressed directly, as the production host does: the repository itself. The kit
// has no claim that would leave it out.
func (r Resolver) Plan(ctx context.Context, rq *formats.Request, p formats.Path, info formats.PathInfo) (*formats.VirtualPlan, error) {
	if rq.Repo.Class != formats.Remote {
		return r.unsupportedResolver.Plan(ctx, rq, p, info)
	}
	return &formats.VirtualPlan{Admitted: true, Members: []formats.PlannedMember{{Member: rq.RepoRef(), Tier: formats.TierRemote}}}, nil
}

// KeepsAway implements formats.Resolver for a repository that is not virtual with its delivery rules, as the production host's asks them
// (R-CUR-002): a term that is no name of the format keeps nothing away.
func (r Resolver) KeepsAway(ctx context.Context, rq *formats.Request, member formats.RepoRef, term string) (bool, error) {
	h, ok := rq.Host.(*Host)
	if !ok || rq.Repo.Class == formats.Virtual || member.Name != rq.Repo.Name {
		return r.unsupportedResolver.KeepsAway(ctx, rq, member, term)
	}
	if n := h.f.Descriptor().Names; n != nil {
		if term, ok = n.Normalize(term); !ok {
			return false, nil
		}
	}
	return rq.Repo.Delivery().KeepsAway(term), nil
}

// kitScope is the read scope Allow and the endpoint's ceiling stand for: every repository is read whole while Allow is nil on an
// endpoint without rules, and row by row otherwise. A package and each of its versions are decided on the package document's path,
// by the ceiling as well, as the decision point decides them (Q-AUTHZ-250, Q-AUTHZ-255).
type kitScope struct {
	formats.NoCompiledRows
	h *Host
	// reader replaces both (HostOptions.Reader).
	reader *Reader
}

func (s kitScope) Shape(qname.Repo) formats.ReadShape {
	if s.reader != nil && s.reader.Reads != nil {
		return formats.ReadRows
	}
	if s.reader != nil || s.h.opts.Allow == nil && !s.h.opts.Endpoint.Rules {
		return formats.ReadAll
	}
	return formats.ReadRows
}

// MayRead implements formats.ReadScope; each row it decides is one of the request's decisions (check 21).
func (s kitScope) MayRead(repo qname.Repo, pkg, version string) bool {
	ok := s.mayRead(repo, pkg, version)
	s.h.noteDecision(Decision{Via: "MayRead", Package: pkg, Version: version, Allowed: ok})
	return ok
}

// ReadSet implements formats.ReadScope with the read set of the options' Reader.
func (s kitScope) ReadSet(repo qname.Repo) (formats.ReadSet, bool) {
	if s.reader == nil || s.reader.Set == "" {
		return nil, false
	}
	return kitReadSet{scope: s, repo: repo}, true
}

// Seal implements formats.ReadScope with a fixed prefix.
func (kitScope) Seal(text string) (string, bool) { return "sealed " + text, true }

type kitReadSet struct {
	scope kitScope
	repo  qname.Repo
}

func (r kitReadSet) Fingerprint() string {
	r.scope.h.noteDecision(Decision{Via: "ReadSet", Allowed: true})
	return r.scope.reader.Set
}

func (r kitReadSet) Reads(name string) bool { return r.scope.MayRead(r.repo, name, "") }

func (s kitScope) mayRead(repo qname.Repo, pkg, version string) bool {
	if s.reader != nil {
		return s.reader.Reads == nil || s.reader.Reads(pkg)
	}
	read := []formats.Action{formats.ActionRead}
	if s.h.exposure != nil && s.h.ceilingAt(repo, formats.Target{Package: pkg, Version: version, Path: s.h.exposure.DocumentPath(pkg), Actions: read}) != nil {
		return false
	}
	allow := s.h.opts.Allow
	if allow == nil {
		return true
	}
	// A format without a package document (an APT archive) decides a package on the paths of its files alone.
	doc, ok := s.h.f.PackageDocumentPath(pkg)
	return !ok || allow(formats.Target{Package: pkg, Path: doc.Path, Actions: read}) == nil
}

// Uploads implements formats.Host.
func (h *Host) Uploads() formats.UploadSessions {
	if h.opts.Uploads != nil {
		return h.opts.Uploads
	}
	return unsupportedUploads{}
}

// Links implements formats.Host.
func (h *Host) Links(rq *formats.Request) formats.LinkBuilder {
	return links{base: h.opts.BaseURL, template: h.f.Descriptor().ProtocolBasePath, key: rq.Repo.Name, noPages: h.opts.NoPageLinks}
}

// Renditions implements formats.Host.
func (h *Host) Renditions() formats.RenditionCache { return renditions{h} }

// Readings implements formats.Host ([Readings]).
func (h *Host) Readings() formats.ReadingCache { return &h.readings }

// FormatData implements formats.Host.
func (h *Host) FormatData(id formats.ID) any {
	if id != h.f.Descriptor().ID {
		return nil
	}
	return h.opts.Data
}

// RestoredAt implements formats.Host.
func (h *Host) RestoredAt(context.Context) (time.Time, error) { return h.opts.RestoredAt, nil }

// Vulnerabilities implements formats.Host.
func (h *Host) Vulnerabilities() formats.VulnerabilityData {
	if h.opts.Vulnerabilities != nil {
		return h.opts.Vulnerabilities
	}
	return formats.NoVulnerabilityData()
}

// Signatures implements formats.Host.
func (h *Host) Signatures() formats.SignatureVerdicts {
	if h.opts.Verdicts != nil {
		return h.opts.Verdicts
	}
	return formats.NoSignatureVerdicts
}

// Attestations is the host's check of an upload's attestations as a double (signatures.md R-SIG-081, R-SIG-082), set as
// HostOptions.Verdicts: it answers Checked with Publisher as the statement written from the uploading CI job and a verdict per
// attestation, and keeps every check it was handed. Like the host, a nil Publisher refuses every attestation with publisher_unknown.
// It vouches for no provenance and refuses no document.
type Attestations struct {
	// Publisher is the statement answered, as the host writes it from a CI job's token; nil is an upload of any other credential.
	Publisher []byte
	// Verdict decides attestation i of a check; nil passes every one.
	Verdict func(c formats.AttestationCheck, i int) formats.AttestationVerdict
	// Err is answered instead of verdicts: a check that could not run.
	Err error

	mu    sync.Mutex
	calls []formats.AttestationCheck
}

var _ formats.SignatureVerdicts = (*Attestations)(nil)

// PublicProvenance implements formats.SignatureVerdicts: nothing is vouched for.
func (a *Attestations) PublicProvenance(ctx context.Context, repo formats.RepoRef, paths []string) (map[string]string, error) {
	return formats.NoSignatureVerdicts.PublicProvenance(ctx, repo, paths)
}

// Refuse implements formats.SignatureVerdicts: nothing is refused.
func (a *Attestations) Refuse(context.Context, *formats.Request, formats.RepoRef, string, [32]byte) error {
	return nil
}

// CheckAttestations implements formats.SignatureVerdicts.
func (a *Attestations) CheckAttestations(_ context.Context, _ *formats.Request, _ formats.RepoRef, c formats.AttestationCheck) (formats.AttestationAnswer, error) {
	a.mu.Lock()
	a.calls = append(a.calls, c)
	a.mu.Unlock()
	if a.Err != nil {
		return formats.AttestationAnswer{}, a.Err
	}
	out := formats.AttestationAnswer{Checked: true, Publisher: a.Publisher, Verdicts: make([]formats.AttestationVerdict, len(c.Attestations))}
	for i := range c.Attestations {
		switch {
		case a.Publisher == nil:
			out.Verdicts[i] = formats.AttestationVerdict{Reason: "publisher_unknown", Detail: "the upload names no publisher"}
		case a.Verdict != nil:
			out.Verdicts[i] = a.Verdict(c, i)
		}
	}
	return out, nil
}

// Calls answers the checks the double was handed, in order.
func (a *Attestations) Calls() []formats.AttestationCheck {
	a.mu.Lock()
	defer a.mu.Unlock()
	return slices.Clone(a.calls)
}

// RecordRefusal implements formats.Host: the kit records no refusal (R-CUR-004); its checks read the answer.
func (h *Host) RecordRefusal(context.Context, *formats.Request, *rules.Refusal) {}

// Logins implements formats.Host: HostOptions.Logins, or formats.NoCommandLineLogins as the production Host answers before the
// composition root wires the command-line login (ADR-334).
func (h *Host) Logins() formats.CommandLineLogins {
	if h.opts.Logins != nil {
		return h.opts.Logins
	}
	return formats.NoCommandLineLogins()
}

// TrustedPublishing implements formats.Host: HostOptions.TrustedPublishing, or formats.NoTrustedPublishing as the production Host
// answers before the composition root wires the exchange (Q-ARCH-1502).
func (h *Host) TrustedPublishing() formats.TrustedPublishing {
	if h.opts.TrustedPublishing != nil {
		return h.opts.TrustedPublishing
	}
	return formats.NoTrustedPublishing()
}

// UploadGrants implements formats.Host: HostOptions.UploadGrants, or formats.NoUploadGrants as a production Host without the key ring
// answers.
func (h *Host) UploadGrants() formats.UploadGrants {
	if h.opts.UploadGrants != nil {
		return h.opts.UploadGrants
	}
	return formats.NoUploadGrants()
}

// DownloadGrants implements formats.Host: HostOptions.Grants, or formats.NoDownloadGrants as the production Host answers before the
// composition root wires the grants (ADR-340).
func (h *Host) DownloadGrants() formats.DownloadGrants {
	if h.opts.Grants != nil {
		return h.opts.Grants
	}
	return formats.NoDownloadGrants()
}

// XetTokens implements formats.Host: HostOptions.XetTokens, or formats.NoXetTokens as the production Host answers before the
// composition root wires them (ADR-486).
func (h *Host) XetTokens() formats.XetTokens {
	if h.opts.XetTokens != nil {
		return h.opts.XetTokens
	}
	return formats.NoXetTokens()
}

// Files implements formats.Host: HostOptions.Files, or formats.NoFileHandover as the production Host answers before the composition
// root wires the hand-over (ADR-525).
func (h *Host) Files() formats.FileHandover {
	if h.opts.Files != nil {
		return h.opts.Files
	}
	return formats.NoFileHandover()
}

// Markup implements formats.Host.
func (h *Host) Markup() formats.Markup {
	if h.opts.Markup != nil {
		return h.opts.Markup
	}
	return StandInMarkup{}
}

type renditions struct{ h *Host }

func (r renditions) Get(k formats.RenditionKey) ([]byte, bool) {
	r.h.mu.Lock()
	defer r.h.mu.Unlock()
	b, ok := r.h.renders[k]
	return b, ok
}

func (r renditions) Put(k formats.RenditionKey, doc []byte) {
	r.h.mu.Lock()
	defer r.h.mu.Unlock()
	r.h.renders[k] = append([]byte(nil), doc...)
}

// flight is a render in flight: done closes when it ended with doc or err; waiters counts the Loads that wait for it.
type flight struct {
	done    chan struct{}
	doc     []byte
	err     error
	waiters int
}

// Load renders a document the Host does not hold and keeps it, one render per key in flight: a concurrent Load of the key waits for it
// and shares its document or its error, as formathost's cache does (Q-ARCH-1360); an error that is the rendering request's own
// ([errs.Own]) is not shared, and one that waited renders for itself. A waiter whose context ends returns its error.
func (r renditions) Load(ctx context.Context, k formats.RenditionKey, render func(context.Context) ([]byte, error)) ([]byte, error) {
	for {
		r.h.mu.Lock()
		if b, ok := r.h.renders[k]; ok {
			r.h.mu.Unlock()
			return b, nil
		}
		f, ok := r.h.flights[k]
		if !ok {
			return r.lead(ctx, k, render)
		}
		f.waiters++
		r.h.mu.Unlock()
		select {
		case <-f.done:
			if !errs.IsOwn(f.err) {
				return f.doc, f.err
			}
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}

// lead renders for everyone who asks for the key meanwhile. The caller holds mu, which lead gives back.
func (r renditions) lead(ctx context.Context, k formats.RenditionKey, render func(context.Context) ([]byte, error)) ([]byte, error) {
	f := &flight{done: make(chan struct{})}
	r.h.flights[k] = f
	r.h.mu.Unlock()
	finished := false
	defer func() {
		if !finished { // a render that panics fails its waiters and panics on in its own caller
			f.doc, f.err = nil, errRenderPanicked
		}
		r.h.mu.Lock()
		if f.err == nil {
			r.h.renders[k] = append([]byte(nil), f.doc...)
		}
		delete(r.h.flights, k)
		r.h.mu.Unlock()
		close(f.done)
	}()
	f.doc, f.err = render(ctx)
	finished = true
	return f.doc, f.err
}

// errRenderPanicked is what the waiters of a render that panicked get.
var errRenderPanicked = errors.New("formattest: the render of a rendition panicked")

// RenderWaiters counts the Loads that wait for a render in flight, for a test that holds a format to one render of a key.
func (h *Host) RenderWaiters() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	n := 0
	for _, f := range h.flights {
		n += f.waiters
	}
	return n
}

// links builds the URLs of the in-memory Host (C-11).
type links struct {
	base string
	// template is the format's protocol base path template (catalog.Facts.ProtocolBasePath).
	template string
	key      qname.Repo
	noPages  bool
}

func (l links) Base() string { return strings.TrimSuffix(l.base, "/") }
func (l links) Registry(serving qname.Repo) string {
	return l.Base() + qname.ProtocolBase(l.template, serving)
}
func (l links) Repository() string { return l.Registry(l.key) }

// RepositoryAt knows the one base URL of the in-memory Host.
func (l links) RepositoryAt(registry string) (qname.Repo, bool) {
	p, ok := strings.CutPrefix(registry, l.Base())
	if !ok {
		return qname.Repo{}, false
	}
	return qname.ProtocolRepo(l.template, p)
}

func (l links) ClientName(name string) string {
	return l.key.Project + "/" + l.key.Key + "/" + name
}

func (l links) Path(p string) string {
	return l.Repository() + escapePath(p)
}

func (l links) File(repoKey qname.Repo, p string) string {
	return l.Base() + qname.FilesBase(repoKey) + escapePath(p)
}

// Page is a screen of the web interface on the base URL: the in-memory Host has one endpoint, which serves it; "" with
// HostOptions.NoPageLinks.
func (l links) Page(route string) string {
	if l.noPages {
		return ""
	}
	return qname.Page(l.Base(), route)
}

// Links returns the link builder the Host hands a request for the key; the
// kit's rewrite check uses it directly.
func Links(base string, format formats.ID, key qname.Repo) formats.LinkBuilder {
	return LinksAt(base, "/api/"+string(format)+"/{project}/{key}/", key)
}

// LinksAt is Links for a format with the protocol base path template (catalog.Facts.ProtocolBasePath), the registry root's
// "/v2/{project}/{key}/" among them.
func LinksAt(base, template string, key qname.Repo) formats.LinkBuilder {
	if base == "" {
		base = DefaultBaseURL
	}
	return links{base: base, template: template, key: key}
}

// escapePath escapes every segment once.
func escapePath(p string) string {
	segs := strings.Split(p, "/")
	for i, s := range segs {
		segs[i] = url.PathEscape(s)
	}
	return strings.Join(segs, "/")
}

// EscapePath is the escaped form of a canonical path as a client sends it:
// every segment escaped once.
func EscapePath(p formats.Path) string {
	s := escapePath(p.Path)
	if p.Folder && p.Path != "" {
		s += "/"
	}
	return s
}

func notSupported() error {
	return errs.E(errs.Unavailable, errs.CodeUnavailable, "The engine is not supported by this host.")
}

type unsupportedRemote struct{}

func (unsupportedRemote) Metadata(context.Context, *formats.Request, formats.Path, string) (*formats.RemoteDocument, error) {
	return nil, notSupported()
}

func (unsupportedRemote) MetadataSince(context.Context, *formats.Request, formats.Path, string, time.Time) (*formats.RemoteDocument, error) {
	return nil, notSupported()
}

func (unsupportedRemote) Artifact(context.Context, *formats.Request, formats.Path, formats.Digests, http.ResponseWriter) error {
	return notSupported()
}

func (unsupportedRemote) FetchOwn(context.Context, *formats.Request, formats.Path, formats.Digests, int64) ([]byte, error) {
	return nil, notSupported()
}

func (unsupportedRemote) Cached(context.Context, *formats.Request, formats.Path) (formats.Item, bool, error) {
	return formats.Item{}, false, notSupported()
}

func (unsupportedRemote) EnsureCurrent(context.Context, *formats.Request, formats.Path, string) (*formats.RemoteDocument, formats.Currency, error) {
	return nil, 0, notSupported()
}

// EntryState answers that the kit's host stores nothing: the documents a merge case hands as a remote member's carry no state of their
// own, so a virtual's merge that asks whether the upstream deleted one (Conan's, R-REPO-079) reads that it did not.
func (unsupportedRemote) EntryState(context.Context, *formats.Request, formats.Path) (formats.EntryState, error) {
	return formats.EntryState{}, nil
}

func (unsupportedRemote) Exchange(context.Context, *formats.Request, formats.Exchange) (*http.Response, error) {
	return nil, notSupported()
}

func (unsupportedRemote) Query(context.Context, *formats.Request, formats.Query) (*formats.QueryResult, error) {
	return nil, notSupported()
}

func (unsupportedRemote) Gate(context.Context, *formats.Request, formats.Path) error {
	return notSupported()
}

func (unsupportedRemote) GateWith(context.Context, *formats.Request, formats.Path, formats.ServeFacts) (formats.ServeFacts, error) {
	return formats.ServeFacts{}, notSupported()
}

// Probed starts nothing: there is no remote engine.
func (unsupportedRemote) Probed(context.Context, *formats.Request, formats.Probe) {}

// IntegrityMismatch records nothing: there is no remote engine.
func (unsupportedRemote) IntegrityMismatch(context.Context, *formats.Request, formats.Path, []byte) {}

// DownloadRefused records nothing: there is no remote engine.
func (unsupportedRemote) DownloadRefused(context.Context, *formats.Request, formats.Path, error) {}

// MayAsk is false: there is no remote engine to ask with.
func (unsupportedRemote) MayAsk(context.Context, *formats.Request, formats.Path) bool { return false }

type unsupportedUploads struct{}

var _ formats.UploadSessions = unsupportedUploads{}

func uploadsNotBuilt() error {
	return errs.E(errs.NotImplemented, errs.CodeNotImplemented, "Upload sessions are not supported by this host.")
}

func (unsupportedUploads) Start(context.Context, *formats.Request, formats.RepoRef, string, int64) (formats.UploadSession, error) {
	return formats.UploadSession{}, uploadsNotBuilt()
}

func (unsupportedUploads) Get(context.Context, *formats.Request, formats.SessionRef) (formats.UploadSession, error) {
	return formats.UploadSession{}, uploadsNotBuilt()
}

func (unsupportedUploads) Append(context.Context, *formats.Request, formats.SessionRef, int64, io.Reader) (int64, error) {
	return 0, uploadsNotBuilt()
}

func (unsupportedUploads) Finalize(context.Context, *formats.Request, formats.SessionRef, int64, [32]byte, io.Reader, formats.Commit) (formats.Committed, error) {
	return formats.Committed{}, uploadsNotBuilt()
}

func (unsupportedUploads) PartSize(context.Context, *formats.Request, formats.RepoRef, int64) (int64, error) {
	return 0, uploadsNotBuilt()
}

func (unsupportedUploads) Hold(context.Context, *formats.Request, formats.RepoRef, string, [32]byte, int64) (formats.UploadSession, error) {
	return formats.UploadSession{}, uploadsNotBuilt()
}

func (unsupportedUploads) Find(context.Context, *formats.Request, string, [32]byte) (formats.UploadSession, bool, error) {
	return formats.UploadSession{}, false, uploadsNotBuilt()
}

func (unsupportedUploads) FindMany(context.Context, *formats.Request, string, [][32]byte) (map[[32]byte]formats.UploadSession, error) {
	return nil, uploadsNotBuilt()
}

func (unsupportedUploads) Assemble(context.Context, *formats.Request, formats.SessionRef, int64, [32]byte, io.Reader) (formats.UploadSession, error) {
	return formats.UploadSession{}, uploadsNotBuilt()
}

func (unsupportedUploads) Held(context.Context, *formats.Request, formats.SessionRef) (formats.Spooled, error) {
	return nil, uploadsNotBuilt()
}

func (unsupportedUploads) Abort(context.Context, *formats.Request, formats.SessionRef) error {
	return uploadsNotBuilt()
}

func (unsupportedUploads) FindBound(context.Context, *formats.Request, string) (formats.UploadSession, bool, error) {
	return formats.UploadSession{}, false, uploadsNotBuilt()
}

func (unsupportedUploads) Read(context.Context, *formats.Request, formats.SessionRef) (io.ReadCloser, error) {
	return nil, uploadsNotBuilt()
}

type unsupportedResolver struct{}

// Resolved counts nothing: there is no virtual engine.
func (unsupportedResolver) Resolved(*formats.Request, formats.ResolutionSource) {}

func (unsupportedResolver) Plan(context.Context, *formats.Request, formats.Path, formats.PathInfo) (*formats.VirtualPlan, error) {
	return nil, notSupported()
}

func (unsupportedResolver) KeepsAway(context.Context, *formats.Request, formats.RepoRef, string) (bool, error) {
	return false, notSupported()
}

func (unsupportedResolver) ReadScope(context.Context, *formats.Request, []qname.Repo) (formats.ReadScope, error) {
	return nil, notSupported()
}

func (unsupportedResolver) Artifact(context.Context, *formats.Request, formats.Path, formats.PathInfo, http.ResponseWriter) error {
	return notSupported()
}

func (unsupportedResolver) Check(context.Context, *formats.Request, formats.Path, formats.PathInfo) error {
	return notSupported()
}

func (unsupportedResolver) Metadata(context.Context, *formats.Request, formats.Path, formats.PathInfo, string) (*formats.Merged, error) {
	return nil, notSupported()
}

func (unsupportedResolver) DeployTarget(context.Context, *formats.Request) (*repository.Repository, error) {
	return nil, errs.E(errs.MethodNotAllowed, "no_deploy_target", "The repository has no deployment target.")
}

func (unsupportedResolver) ShadowCheck(context.Context, *formats.Request, string) (formats.ShadowOutcome, error) {
	return formats.ShadowOutcome{}, notSupported()
}

// NewRequest builds the request the dispatcher would build for method and the
// escaped repository-relative path: the format's Match, the clean path, the
// params and the Host. A query after the first "?" is the request's, as the
// dispatcher matches the path alone (OCI's upload finish names its digest there).
// The request's URL is the one a server parses from the request line of a client
// that sent the path: its escaped path keeps an encoded "/" (refs%2Fpr%2F1), so a
// format that matches the URL again (an error writer) reads what the client sent.
// The body may be nil.
func (h *Host) NewRequest(ctx context.Context, method, escapedPath string, body io.Reader) (*formats.Request, error) {
	escapedPath, query, _ := strings.Cut(escapedPath, "?")
	route, params, err := h.f.Match(method, escapedPath)
	if err != nil {
		return nil, err
	}
	clean, err := repository.CleanPath(escapedPath)
	if err != nil {
		return nil, err
	}
	u, err := url.ParseRequestURI(qname.ProtocolBase(h.f.Descriptor().ProtocolBasePath, h.repo.Name) + strings.TrimPrefix(escapedPath, "/"))
	if err != nil {
		return nil, err
	}
	u.Scheme, u.Host, u.RawQuery = "https", strings.TrimPrefix(h.opts.BaseURL, "https://"), query
	hr, err := http.NewRequestWithContext(ctx, method, u.String(), body)
	if err != nil {
		return nil, err
	}
	if fm := h.opts.Form; fm.Header != "" && (method == http.MethodGet || method == http.MethodHead) {
		hr.Header.Set(fm.Header, fm.Value)
	}
	rq := &formats.Request{
		Request: hr, Repo: h.repo, Route: route, Params: params, Path: clean, Escaped: escapedPath,
		Subject: h.subject(), Uploaders: h.opts.Subject.Internal(), Host: h, Log: slog.New(slog.DiscardHandler), Endpoint: h.opts.Endpoint,
	}
	h.Begin(rq)
	return rq, nil
}

// subject is the subject of the Host's requests: it carries the mode of the Host's endpoint, as the server's conversion sets it.
func (h *Host) subject() authz.Subject {
	s := h.opts.Subject
	s.ExposureRules = h.opts.Endpoint.Rules
	return s
}

// bareRequest builds a request for a path whether or not a route matches it, for
// the adapters a check calls outside a route (Merge): the route is the matched
// one, or a placeholder.
func (h *Host) bareRequest(ctx context.Context, method, escapedPath string) *formats.Request {
	rq, err := h.NewRequest(ctx, method, escapedPath, nil)
	if err == nil {
		return rq
	}
	hr, _ := http.NewRequestWithContext(ctx, method, h.opts.BaseURL+"/", nil)
	clean, _ := repository.CleanPath(escapedPath)
	rq = &formats.Request{
		Request: hr, Repo: h.repo, Route: &formats.Route{Name: "formattest"}, Path: clean, Escaped: escapedPath,
		Subject: h.subject(), Uploaders: h.opts.Subject.Internal(), Host: h, Log: slog.New(slog.DiscardHandler), Endpoint: h.opts.Endpoint,
	}
	h.Begin(rq)
	return rq
}

// Response is what [Host.Serve] returns.
type Response struct {
	*httptest.ResponseRecorder
	Request *formats.Request
}

// Serve runs a request the way the dispatcher does: Match, the request, then
// formats.ServeRoute with the content wrapper. mods adjust the *http.Request
// (headers) before it runs. A package byte in the response of a route that is no
// content route is recorded as a violation (check 7).
func (h *Host) Serve(ctx context.Context, method, escapedPath string, body io.Reader, sameOrigin bool, mods ...func(*http.Request)) (*Response, error) {
	rq, err := h.NewRequest(ctx, method, escapedPath, body)
	if err != nil {
		return nil, err
	}
	for _, m := range mods {
		m(rq.Request)
	}
	return h.ServeRequest(rq, sameOrigin), nil
}

// ServeRequest runs a prepared request through formats.ServeRoute. It panics on a request whose endpoint has exposure rules the Host
// did not set (SetEndpoint).
func (h *Host) ServeRequest(rq *formats.Request, sameOrigin bool) *Response {
	h.requestEndpoint(rq)
	defer h.Begin(rq)()
	h.mu.Lock()
	h.routes = append(h.routes, rq.Route.Name)
	h.reads, h.served, h.servedPaths = nil, false, nil
	h.decisions, h.statusOut = nil, false
	h.missed, h.unknown = nil, false
	kept := answer{seq: len(h.routes), route: rq.Route.Name}
	if h.keep {
		kept.before, h.running = h.stateLocked(), kept.seq
	}
	h.mu.Unlock()

	rec := httptest.NewRecorder()
	formats.ServeRoute(h.f, statusLine{ResponseWriter: rec, h: h}, rq, sameOrigin)

	h.mu.Lock()
	defer h.mu.Unlock()
	if h.keep {
		kept.rec, kept.after, h.running = rec, h.stateLocked(), 0
		h.answered = append(h.answered, kept)
	}
	h.statusOut = false // a decision after the request returned is none of its own
	if h.answers == nil {
		h.answers = map[string][]int{}
	}
	h.answers[rq.Route.Name] = append(h.answers[rq.Route.Name], rec.Code)
	if !rq.Route.Kind.ServesContent() {
		// A Bastion's ask for the source of a route's answer is the one serve of a stored item a volatile route may make (ADR-554).
		if h.served && (rq.Route.Kind != formats.Volatile || rq.SourceMaxBytes == 0) {
			h.violation = append(h.violation, fmt.Sprintf("route %q of kind %s served a stored item", rq.Route.Name, rq.Route.Kind))
		}
	}
	if !rq.Route.Kind.WrapsContent() {
		body := rec.Body.Bytes()
		for _, r := range h.reads {
			if len(r) > 0 && len(body) > 0 && strings.Contains(string(body), string(r)) {
				h.violation = append(h.violation, fmt.Sprintf("route %q of kind %s returned package content (%d bytes it had read)", rq.Route.Name, rq.Route.Kind, len(r)))
				break
			}
		}
	}
	return &Response{ResponseRecorder: rec, Request: rq}
}

// digests computes the digests of a body in one pass.
func digests(b []byte) formats.Digests {
	s256, s512, s1, m5 := sha256.Sum256(b), sha512.Sum512(b), sha1.Sum(b), md5.Sum(b) //nolint:gosec // see the imports
	return formats.Digests{SHA256: s256[:], SHA512: s512[:], SHA1: s1[:], MD5: m5[:]}
}
