package formathost

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/limits"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/mirror"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/proxy"
	"github.com/guided-traffic/quader/internal/proxy/upstream"
	"github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/workmem"
)

// MirrorEngine is the remote engine as the mirror's host uses it: the engine of the client path and the two background entry
// points of a pass; *proxy.Engine implements it.
type MirrorEngine interface {
	RemoteEngine
	Fill(ctx context.Context, rq proxy.Request) (proxy.FillOutcome, error)
	Get(ctx context.Context, g proxy.Get) (*proxy.GetResult, error)
	// MarkBackgroundDownloaded records that a probe's background download stored the content of a document (R-REPO-065).
	MarkBackgroundDownloaded(ctx context.Context, repoID int64, path string, digest [32]byte) (bool, error)
}

var _ MirrorEngine = (*proxy.Engine)(nil)

// MirrorHost implements [mirror.Host] (Q-ARCH-288, docs/developer/mirror.md): what the mirror engine needs of the format host and
// the remote engine for the passes of one process. Every request it sends is a background request of the pass: it takes a
// background slot within the pass's ceiling, a client fetch can pre-empt it, its outcomes neither move nor reset the circuit,
// and its upstream log record carries flight_role mirror and the pass's job (R-REPO-053 to R-REPO-057).
//
// A format's own requests during a pass (its gate revalidating a package document, its lister reading a document) are background
// requests too: the context of the pass carries the pass, and the client path's wrapper over the engine builds a background request
// from it (Q-ARCH-311). The Host a format is handed is the format host itself.
type MirrorHost struct {
	h *Host
	e MirrorEngine
	// rf holds the refreshes of the pages a screen read (view_refresh.go); nil for an engine that cannot say a page's state.
	rf *viewRefresh
}

var _ mirror.Host = (*MirrorHost)(nil)

// NewMirrorHost builds the host of a mirror's passes over the format host and the remote engine.
func NewMirrorHost(h *Host, e MirrorEngine) (*MirrorHost, error) {
	switch {
	case h == nil:
		return nil, errs.E(errs.Internal, errs.CodeInternal, "formathost: the mirror host needs the format host")
	case e == nil:
		return nil, errs.E(errs.Internal, errs.CodeInternal, "formathost: the mirror host needs the remote engine")
	}
	m := &MirrorHost{h: h, e: e}
	m.rf = newViewRefresh(m)
	return m, nil
}

// mirrorSubject is the system as the request a format's gate is handed for a background fill names it (R-REPO-057).
var mirrorSubject = authz.MirrorSubject()

// filler is the system work a background request's fills are recorded for (R-AUTHZ-008): a mirror's pass (R-REPO-057), a probe's
// background download (R-REPO-065) or the image scanning's database task (vulnerability-scanning.md R-VULN-044).
type filler int

const (
	fillMirror filler = iota
	fillBackgroundDownload
	fillImageDatabase
	fillDownloadAhead
)

// who is the actor, the subject and the reason the fill transaction records for the work.
func (f filler) who() (audit.Actor, authz.Subject, string) {
	switch f {
	case fillBackgroundDownload:
		return authz.BackgroundDownloadActor(), authz.BackgroundDownloadSubject(), authz.ReasonBackgroundDownload
	case fillDownloadAhead:
		return authz.BackgroundDownloadActor(), authz.BackgroundDownloadSubject(), authz.ReasonDownloadAhead
	case fillImageDatabase:
		return authz.ImageDatabaseActor(), authz.ImageDatabaseSubject(), authz.ReasonImageDatabase
	}
	return authz.MirrorActor(), mirrorSubject, authz.ReasonMirror
}

// origin is the origin of the work's downloads from the upstream (operations-and-observability.md R-OPS-049).
func (f filler) origin() string {
	switch f {
	case fillBackgroundDownload, fillDownloadAhead:
		return proxy.DownloadOriginQueue
	case fillImageDatabase:
		return proxy.DownloadOriginScannerDatabase
	}
	return proxy.DownloadOriginMirror
}

// Lister implements [mirror.Host]: the discovery of the format's remote adapter, found through the capabilities Register read.
// Ready implements [mirror.Host]: a built host serves passes until its engine drains; a process that is shutting down starts no
// pass (an error wrapping mirror.ErrShuttingDown).
func (m *MirrorHost) Ready(context.Context) error {
	if d, ok := m.e.(interface{ Draining() bool }); ok && d.Draining() {
		return fmt.Errorf("%w: the remote engine is draining", mirror.ErrShuttingDown)
	}
	return nil
}

func (m *MirrorHost) Lister(format string) (discover.Lister, bool) {
	f, ok := m.h.o.Formats(format)
	if !ok || f.Remote() == nil {
		return nil, false
	}
	l := formats.RemoteCapabilities(formats.ID(format)).Mirror
	return l, l != nil
}

// Admits implements [mirror.Host]. A name is admitted when the repository's include and exclude patterns admit it (R-REPO-005),
// no claim refuses it at the remote (R-REPO-023, R-REPO-025 step 2: a global claim, and a name the format cannot fold) and the
// format has a document for it (the format's name rule). The claims are read through the routing's snapshot index; an error
// there is answered by the first call, so a pass fails at its start rather than skipping names.
func (m *MirrorHost) Admits(ctx context.Context, repo repository.Repository) (func(name string) bool, error) {
	f, ok := m.h.o.Formats(repo.Format)
	if !ok || f.Remote() == nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "The format of the repository has no remote adapter.")
	}
	refuse := m.h.o.Refusal
	if refuse != nil {
		if _, err := refuse.RemoteRefused(ctx, repo, "probe", nil); err != nil {
			return nil, err
		}
	}
	byName := f.Descriptor().PatternSubject == formats.SubjectName
	hasDocument := formats.RemoteCapabilities(formats.ID(repo.Format)).Names == nil
	scope, err := mirrorScope(repo)
	if err != nil {
		return nil, err
	}
	set := repo.Delivery()
	return func(name string) bool {
		if name == "" {
			return false
		}
		if byName && !repo.Admits(name, false) {
			return false
		}
		// The mirror's scope and the delivery rules (remote-curation.md R-CUR-017): a name the scope does not cover, or of which the
		// rules deliver no version, is never asked for.
		if !scope(name) || !set.Package(name).Delivered {
			return false
		}
		// A format whose upstream has no document per package (an APT archive, which answers the shadowing check through its NameServer)
		// has no document path to test; its lister returns names its own name rule accepted.
		if hasDocument {
			if _, ok := f.PackageDocumentPath(name); !ok {
				return false
			}
		}
		if _, ok := catalog.Default().NormalizeName(repo.Format, name); !ok {
			return false
		}
		if refuse != nil {
			if refused, err := refuse.RemoteRefused(ctx, repo, name, nil); err != nil || refused {
				return false // an index that cannot be read refuses: nothing is asked of the upstream for a name that cannot be checked
			}
		}
		return true
	}, nil
}

// Upstream implements [mirror.Host].
func (m *MirrorHost) Upstream(repo repository.Repository, pass mirror.Pass) (discover.Upstream, error) {
	lister, ok := m.Lister(repo.Format)
	if !ok {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "The format of the repository does not discover.")
	}
	rem, err := proxy.NewRemote(repo)
	if err != nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "The repository is not a usable remote repository.", errs.WithCause(err))
	}
	return m.newPassUpstream(repo, rem, pass, lister.MirrorHosts)
}

// newPassUpstream builds the upstream of a pass, or of a background run (Host.BackgroundUpstream); hostsOf names the hosts besides
// the upstream's that may be reached for the upstream URL (discover.Lister.MirrorHosts), nil for none.
func (m *MirrorHost) newPassUpstream(repo repository.Repository, rem proxy.Remote, pass mirror.Pass, hostsOf func(*url.URL) []string) (*passUpstream, error) {
	base, err := url.Parse(rem.Settings.URL)
	if err != nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "The upstream URL of the repository does not parse.", errs.WithCause(err))
	}
	var hosts []string
	if hostsOf != nil {
		hosts = hostsOf(base)
	}
	return &passUpstream{
		m: m, repo: repo, rem: rem, pass: pass, base: base, hosts: hosts, hostsOf: hostsOf,
		settings: formatSettings(repo.Config, formats.ID(repo.Format)), since: time.Now(),
	}, nil
}

// with is the upstream of the same run for the repository as it is stored now: the row the run holds has been replaced (Q-REPO-8400). A
// document the run validated stays current for it while the upstream is the same.
func (u *passUpstream) with(repo repository.Repository) (*passUpstream, error) {
	rem, err := proxy.NewRemote(repo)
	if err != nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "The repository is not a usable remote repository.", errs.WithCause(err))
	}
	n, err := u.m.newPassUpstream(repo, rem, u.pass, u.hostsOf)
	if err != nil {
		return nil, err
	}
	n.charge, n.fill, n.queue = u.charge, u.fill, u.queue
	if n.sameAddress(u) {
		n.since = u.since
	}
	return n, nil
}

// sameAddress reports whether both have the same upstream URL.
func (u *passUpstream) sameAddress(o *passUpstream) bool { return u.base.String() == o.base.String() }

// Fill implements [mirror.Host]: the artifact goes through the format's gate and the remote engine as a background request.
func (m *MirrorHost) Fill(ctx context.Context, repo repository.Repository, pass mirror.Pass, item discover.Item) (mirror.FillResult, error) {
	proxy.AttemptLogOf(ctx).Begin() // a file's failure is told by its own exchanges, not the plan's (R-REPO-086)
	// The item's version names the unit its download belongs to (R-OPS-049): an image's blobs name no tag of their own.
	f, err := m.fillPath(discover.ForVersion(ctx, item.Version), repo, pass, formats.Path{Path: item.Path})
	return f.res, err
}

// filled is the outcome of fillPath: the result, and the requests that read the artifact back (Artifact).
type filled struct {
	res  mirror.FillResult
	ctx  context.Context
	rq   *formats.Request
	preq proxy.Request
}

// fillPath stores the artifact at a path of the repository through the format's gate and the remote engine as a background request of
// the pass. An error is as mirror.Host documents it: mapFill's and mapGate's. What the gate and the fill charge to the replica's memory
// ends with the item (Q-ARCH-179560).
func (m *MirrorHost) fillPath(ctx context.Context, repo repository.Repository, pass mirror.Pass, p formats.Path) (filled, error) {
	// The path comes from the upstream's index, not from a client: it is held to the rules of a client's path (R-ARCH-005), so no
	// traversal and no name that displays in another order than its characters have is stored.
	if err := repository.CheckPath(p.Path); err != nil {
		return filled{}, refused(mirror.RefusedInvalidPath, err)
	}
	bf, ok := backgroundFrom(ctx)
	if !ok || bf.h != m.h {
		bf = &backgroundFacts{h: m.h, jobID: pass.JobID, ceiling: pass.Ceiling, ignoresYield: pass.IgnoresYield}
		ctx = withBackground(ctx, bf)
	}
	fetch := &remote{h: m.h, e: m.e}
	rq := m.request(ctx, repo, p)
	// A row of the download queue (a probe's, a person's, a request's, an allow's, a bulk's) is a download ahead: the delivery rules do
	// not decide what it stores (R-CUR-014); a pass of the mirror fetches only what they deliver (R-CUR-017), and so does a row of a
	// sync's run, which keeps current what the repository delivers (R-CUR-027, Q-CUR-243).
	ahead := (bf.fill == fillDownloadAhead || bf.fill == fillBackgroundDownload) && bf.queue.QueueOrigin != remotecuration.OriginSync
	if !m.admitted(repo, p, !ahead) {
		// The repository's include and exclude patterns hold for a background fill as for a client's fetch, which the dispatcher
		// and Host.Authorize refuse before the engine is asked (R-REPO-005, R-REPO-065).
		return filled{}, refused(mirror.RefusedPatterns, errs.E(errs.NotFound, errs.CodeNotFound,
			"The patterns or the delivery rules of the repository do not admit "+p.Path+"."))
	}
	preq, err := fetch.request(ctx, rq, p, "", proxy.Artifact)
	if err != nil {
		return filled{}, mapBackground(err)
	}
	out := filled{ctx: ctx, rq: rq, preq: preq}
	// What the gate keeps for the fill ends with the item too (formats.RemoteAdapter.BeforeArtifact).
	ctx, done := context.WithCancel(ctx)
	defer done()
	ctx, end := workmem.Scope(ctx)
	defer end()
	// A stored artifact costs no upstream request, and no gate: the gate may revalidate the format's document.
	if _, cached, err := m.e.Cached(ctx, preq); err != nil && !errs.ContentLost(err) { // a lost item is filled again (Q-REPO-202)
		return filled{}, mapBackground(err)
	} else if cached {
		out.res = mirror.FillResult{Present: true}
		return out, nil
	}
	expected, err := fetch.gate((&lostGate{repo: repo.ID, path: p.Path}).in(ctx), rq, p)
	if err != nil {
		return filled{}, mapGate(err)
	}
	out.preq.Expected = proxy.Digests{SHA256: expected.SHA256, SHA512: expected.SHA512, SHA1: expected.SHA1, MD5: expected.MD5}
	fo, err := m.e.Fill(ctx, out.preq)
	if err != nil {
		return filled{}, mapFill(err)
	}
	out.res = mirror.FillResult{Present: fo.Present, Bytes: fo.Bytes}
	return out, nil
}

// mirrorScope compiles remote.mirror.include (remote-curation.md R-CUR-017): a name is in scope when a pattern matches it; an empty
// scope is everything the rules deliver. A stored pattern that does not compile was refused by the validation, so it is an error.
func mirrorScope(repo repository.Repository) (func(string) bool, error) {
	rs, _ := repo.Remote()
	if len(rs.Mirror.Include) == 0 {
		return func(string) bool { return true }, nil
	}
	ps := make([]*repository.Pattern, 0, len(rs.Mirror.Include))
	for _, s := range rs.Mirror.Include {
		p, err := repository.CompilePattern(repository.SubjectName, s)
		if err != nil {
			return nil, errs.E(errs.Internal, errs.CodeInternal, "A pattern of the mirror's scope does not compile.", errs.WithCause(err))
		}
		ps = append(ps, p)
	}
	// A name with two spellings (an official image of Docker Hub, formats/oci.md Q-OCI-279) is in scope when a pattern matches either.
	return func(name string) bool {
		canonical, other := repo.Spellings(name)
		for _, p := range ps {
			if p.Match(canonical) || other != "" && p.Match(other) {
				return true
			}
		}
		return false
	}, nil
}

// admitted reports whether the repository's include and exclude patterns admit the artifact at p: its package name for a format whose
// patterns match names, else its path (R-REPO-005), and, with rules, whether the delivery rules deliver its version: a pass of the
// mirror and a row of a sync's run fetch only what the rules deliver (remote-curation.md R-CUR-017, R-CUR-027), any other row of the
// download queue whatever they say, since a download ahead stores for examination what they do not deliver (R-CUR-014, Q-CUR-147,
// revised for the origin sync by Q-CUR-243).
// A format whose items have a second spelling (an official image of Docker Hub, `library/nginx` stored, `nginx` typed and written in the
// patterns, Q-OCI-129) is admitted when either spelling is, as the names a pass discovers are.
func (m *MirrorHost) admitted(repo repository.Repository, p formats.Path, rules bool) bool {
	f, ok := m.h.o.Formats(repo.Format)
	if !ok || !patternsAdmit(repo, f, p) {
		return false
	}
	set := repo.Delivery()
	if set == nil || !rules {
		return true
	}
	info := f.Classify(p)
	switch {
	case info.Package == "":
		return true
	case info.Version == "":
		return set.Package(info.Package).Delivered
	}
	return set.Decide(info.Package, info.Version).Delivered
}

// patternsAdmit reports whether the repository's include and exclude patterns admit the item at p, in either of its spellings.
func patternsAdmit(repo repository.Repository, f formats.Format, p formats.Path) bool {
	one := func(p formats.Path) bool {
		if f.Descriptor().PatternSubject == formats.SubjectName {
			name := f.Classify(p).Package
			return name == "" || repo.Admits(name, false)
		}
		return repo.Admits(p.Path, false)
	}
	if one(p) {
		return true
	}
	if sp := formats.CapabilitiesFor(formats.ID(repo.Format)).SourceSpeller; sp != nil {
		if st, ok := repo.Remote(); ok {
			for _, other := range sp.SourceSpellings(st.URL, p) {
				if one(other) {
					return true
				}
			}
		}
	}
	return false
}

// request is the request a format's gate is handed for a path of a pass: no client behind it, no route, the system as subject. Its
// Host is the format host itself, so that the format finds its per-replica state; the requests the gate makes through
// Host.Remote() are background requests because the context carries the pass ([withBackground]).
func (m *MirrorHost) request(ctx context.Context, repo repository.Repository, p formats.Path) *formats.Request {
	hr := (&http.Request{Method: http.MethodGet, URL: &url.URL{Path: "/"}, Header: http.Header{}}).WithContext(ctx)
	return &formats.Request{
		Request: hr, Repo: &repo, Route: &formats.Route{Name: "mirror.pass"}, Path: p, Subject: mirrorSubject,
		Host: m.h, Log: m.h.o.Log,
	}
}

// backgroundFacts are what makes a request of the client path's wrapper a background request of a pass, of a probe's background
// download or a person's (R-REPO-065, R-CUR-010: a person's carries the person's charge, limits.Engine.Resume, a probe's none since it
// is the system's work; the fills are recorded for system:background-download) or
// of the image scanning's database task (R-VULN-044: no charge, so the engine records the system's, and the fills are recorded for
// system:image-database).
type backgroundFacts struct {
	h       *Host
	jobID   string
	ceiling int
	// ignoresYield is the pass's IgnoresYield (mirror.Pass).
	ignoresYield bool
	charge       *limits.Charge
	fill         filler
	// queue holds the facts of the queue row a run fills for (its origin, id, version and starter); zero for a pass and the image
	// database task. The downloads of the fills carry them (R-OPS-049).
	queue proxy.DownloadCause
}

type backgroundKey struct{}

// withBackground marks ctx as the context of a pass's work. The key is unexported: no request of the client path carries it, and
// a format cannot set it.
func withBackground(ctx context.Context, b *backgroundFacts) context.Context {
	return context.WithValue(ctx, backgroundKey{}, b)
}

func backgroundFrom(ctx context.Context) (*backgroundFacts, bool) {
	b, ok := ctx.Value(backgroundKey{}).(*backgroundFacts)
	return b, ok
}

// apply makes preq a background request of the pass: the priority and the pass's facts, the system as caller (the upstream log
// record has no on_behalf_of) and the populate check that is the mirror's: it asks nobody, and the event of the fill names the
// system as actor and mirror as reason (R-REPO-057, Q-REPO-145).
func (b *backgroundFacts) apply(ctx context.Context, preq *proxy.Request, rq *formats.Request, info formats.PathInfo, p formats.Path) {
	preq.Priority, preq.Ceiling, preq.JobID, preq.Mode = proxy.PriorityBackground, b.ceiling, b.jobID, proxy.Normal
	preq.IgnoresYield = b.ignoresYield
	preq.Charge = b.charge
	preq.Cause = b.cause(discover.VersionOf(ctx))
	actor, subject, reason := b.fill.who()
	preq.Caller = proxy.CallerFacts{Actor: actor}
	preq.Populate = &mirrorPopulate{h: b.h, subject: subject, reason: reason, coord: authz.Coordinate{
		Repository: rq.Repo.Name, Class: rq.Repo.Class, Format: rq.Repo.Format, Kind: authz.KindWrite,
		Path: p.Path, Package: info.Package, Version: info.Version, Actions: []formats.Action{formats.ActionRead},
		Addressed: rq.Addressed(),
	}}
}

// populate is the populate check of a query the work makes (Host.Remote().Query): the pass's, which the system passes.
func (b *backgroundFacts) populate(rq *formats.Request, info formats.PathInfo, p formats.Path) proxy.Populate {
	_, subject, reason := b.fill.who()
	return &mirrorPopulate{h: b.h, subject: subject, reason: reason, coord: authz.Coordinate{
		Repository: rq.Repo.Name, Class: rq.Repo.Class, Format: rq.Repo.Format, Kind: authz.KindWrite,
		Path: p.Path, Package: info.Package, Version: info.Version, Actions: []formats.Action{formats.ActionRead},
		Addressed: rq.Addressed(),
	}}
}

// cause is what caused the downloads of the work's fills (R-OPS-049) and the unit they belong to: for a queue row's run the row's facts
// and the run's unit; for a mirror pass its job, which the engine completes with the file's name and version (version: the plan item's or
// the version the format reads for, discover.ForVersion); for the database task its run.
func (b *backgroundFacts) cause(version string) *proxy.DownloadCause {
	switch o := b.fill.origin(); o {
	case proxy.DownloadOriginQueue:
		c := b.queue
		c.Origin = proxy.DownloadOriginQueue
		return &c
	case proxy.DownloadOriginScannerDatabase:
		return &proxy.DownloadCause{Origin: o, Unit: "s|" + b.jobID}
	default:
		return &proxy.DownloadCause{Origin: o, Unit: b.jobID, Version: version}
	}
}

// mirrorPopulate is the populate check of a pass's request: the system fills the cache, whatever the repository's cacheFillAction
// says of clients, and the fill transaction records the populate event with the system as actor and mirror as reason. A probe's
// background download records system:background-download and its reason: the populate check was the probe caller's, asked when
// the probe was answered (R-REPO-065).
type mirrorPopulate struct {
	h       *Host
	subject authz.Subject
	reason  string
	coord   authz.Coordinate
}

var _ proxy.Populate = (*mirrorPopulate)(nil)

// May implements [proxy.Populate].
func (*mirrorPopulate) May(context.Context) bool { return true }

// Deny implements [proxy.Populate]; a pass is never refused.
func (*mirrorPopulate) Deny(context.Context) error { return nil }

// Record implements [proxy.Populate]: authz.write.allowed, as a client's fill writes it (R-AUTHZ-008, R-AUTHZ-029).
func (p *mirrorPopulate) Record(ctx context.Context, tx meta.Tx) error {
	return p.h.o.Decider.RecordAllowed(ctx, tx, p.subject, p.coord, authz.Decision{Outcome: authz.Allow, Reason: p.reason})
}

// Endpoint implements [proxy.Populate]: no endpoint, and one that fills.
func (*mirrorPopulate) Endpoint() (string, bool) { return "", true }

// passUpstream is the [discover.Upstream] a format is lent for one pass. It is of one version of the repository and never changes: a
// request that a newer stored version refuses fails with mirror.ErrRepositoryChanged, and the holder goes on with the upstream of the
// stored row.
type passUpstream struct {
	m        *MirrorHost
	repo     repository.Repository
	rem      proxy.Remote
	pass     mirror.Pass
	base     *url.URL
	hosts    []string
	hostsOf  func(*url.URL) []string // what hosts was read from, for the upstream of a newer row (with)
	settings json.RawMessage
	// since is when this attempt of the pass began: a stored document that was validated before it is not current for the
	// pass's discovery, whatever its period says (see Document).
	since time.Time
	// charge and fill make the requests those of a download of the queue (R-REPO-065, R-CUR-010: a person's charged to the person's
	// budget key, a probe's to the system, recorded for system:background-download) or of the image scanning's database task (R-VULN-044).
	charge *limits.Charge
	fill   filler
	// queue are the facts of the queue row a run is for (R-OPS-049); zero for a pass and the image database task.
	queue proxy.DownloadCause
}

// facts are the background facts of the upstream's requests.
func (u *passUpstream) facts() *backgroundFacts {
	return &backgroundFacts{
		h: u.m.h, jobID: u.pass.JobID, ceiling: u.pass.Ceiling, ignoresYield: u.pass.IgnoresYield, charge: u.charge, fill: u.fill, queue: u.queue,
	}
}

var _ discover.Upstream = (*passUpstream)(nil)

// Base implements [discover.Upstream].
func (u *passUpstream) Base() *url.URL { b := *u.base; return &b }

// RepositoryID is the id of the repository the pass or run is for: a format whose lister reads rows of its own needs it, and the
// upstream is all the lister is given.
func (u *passUpstream) RepositoryID() int64 { return u.repo.NumericID() }

// Readings is the replica's reading cache for a format that is lent the upstream and no Host ([formats.ReadingsOf]).
func (u *passUpstream) Readings() formats.ReadingCache {
	if u.m == nil || u.m.h == nil {
		return formats.NoReadings()
	}
	return u.m.h.Readings()
}

// Settings implements [discover.Upstream].
func (u *passUpstream) Settings() json.RawMessage { return u.settings }

// ExtraHosts implements [discover.Hosted]: the patterns of the repository's extraHosts.
func (u *passUpstream) ExtraHosts() []string {
	st, _ := u.repo.Remote()
	out := make([]string, len(st.ExtraHosts))
	for i, h := range st.ExtraHosts {
		out[i] = h.Pattern
	}
	return out
}

var _ discover.Bounded = (*passUpstream)(nil)

// VersionBounds implements [discover.Bounded]: the bounds the repository's mirror settings set when the pass began, and the format's one
// rule of a pre-release, the one the mirror engine marks the plan with (architecture.md Q-ARCH-1508, Q-ARCH-1509).
func (u *passUpstream) VersionBounds() discover.Bounds {
	return discover.Bounds{
		MaxVersions: u.rem.Settings.Mirror.MaxVersionsPerPackage, IncludePrereleases: u.rem.Settings.Mirror.IncludePrereleases,
		Prerelease: formats.PrereleaseRuleOf(u.repo.Format),
	}
}

var _ discover.Delivering = (*passUpstream)(nil)

// Delivers implements [discover.Delivering]: a pass of the mirror and a row of a sync's run fetch only what the delivery rules deliver
// (R-CUR-017, R-CUR-027), as the admission of fillPath decides; any other row of the queue is a download ahead, which they do not decide
// (R-CUR-014). The rules are the repository's as the pass began.
func (u *passUpstream) Delivers(name, version string) bool {
	ahead := (u.fill == fillDownloadAhead || u.fill == fillBackgroundDownload) && u.queue.QueueOrigin != remotecuration.OriginSync
	if ahead || version == "" {
		return true
	}
	return u.repo.Delivery().Decide(name, version).Delivered
}

// data is the data port of the pass's format, which a handshake that signs with a key of the repository reads (an Ollama remote,
// R-OLL-011); nil where the mirror host has no Host.
func (u *passUpstream) data() any {
	if u.m == nil || u.m.h == nil {
		return nil
	}
	return u.m.h.FormatData(formats.ID(u.repo.Format))
}

// Get implements [discover.Upstream] through [proxy.Engine.Get]: the host check, the credential rule and the background slot are
// the engine's; a rate-limit answer is returned as the engine's typed error, which discover.AsRateLimited finds.
//
// Get, Document, DatedDocument and Artifact charge what they hand out to the replica's memory until the work of ctx is handed the next, and
// every request of the upstream first gives back what the work was handed before ([workmem.Take], Q-ARCH-192350).
func (u *passUpstream) Get(ctx context.Context, target *url.URL, accept string, max int64) (*discover.Response, error) {
	var res *proxy.GetResult
	err := workmem.Take(ctx, func(ctx context.Context) (e error) {
		res, e = u.m.e.Get(ctx, proxy.Get{
			Remote: u.rem, URL: target, Accept: accept, Max: max, MirrorHosts: u.hosts, Ceiling: u.pass.Ceiling, JobID: u.pass.JobID,
			IgnoresYield: u.pass.IgnoresYield,
			Auth:         handshakeOf(formats.RemoteCapabilities(formats.ID(u.repo.Format)), &u.repo, u.settings, nil, u.data()),
			Exchange:     exchangerOf(formats.RemoteCapabilities(formats.ID(u.repo.Format)), &u.repo, u.settings),
		})
		return e
	})
	if err != nil {
		return nil, mapBackground(err)
	}
	return &discover.Response{Status: res.Status, Header: res.Header, Body: res.Body}, nil
}

var _ discover.Header = (*passUpstream)(nil)

// Head implements [discover.Header]: a HEAD through [proxy.Engine.Get], with the rules of Get (signatures.md R-SIG-026).
func (u *passUpstream) Head(ctx context.Context, target *url.URL, accept string) (*discover.Response, error) {
	workmem.Last(ctx).Release()
	res, err := u.m.e.Get(ctx, proxy.Get{
		Remote: u.rem, URL: target, Method: http.MethodHead, Accept: accept, MirrorHosts: u.hosts, Ceiling: u.pass.Ceiling, JobID: u.pass.JobID,
		IgnoresYield: u.pass.IgnoresYield,
		Auth:         handshakeOf(formats.RemoteCapabilities(formats.ID(u.repo.Format)), &u.repo, u.settings, nil, u.data()),
		Exchange:     exchangerOf(formats.RemoteCapabilities(formats.ID(u.repo.Format)), &u.repo, u.settings),
	})
	if err != nil {
		return nil, mapBackground(err)
	}
	return &discover.Response{Status: res.Status, Header: res.Header}, nil
}

// Document implements [discover.Upstream]: the metadata document through the remote engine, as a background request
// (R-REPO-025 steps 4 to 10). A document the upstream does not have (a negative entry, 404 or 410), one it deleted (whose stored
// copy the cache keeps serving, R-REPO-029) and a package the repository counts as gone are found=false: a pass plans nothing
// the upstream no longer has.
//
// A stored document counts as current only if it was validated after the attempt began: the plan of a package that a feed or a
// listing named has to see what the upstream announced, not a copy that is still fresh by its metadata period but older than the
// change (a client may have pulled the document minutes before). Such a document is revalidated once per attempt, one conditional
// request; an artifact that is stored costs none (R-REPO-051).
func (u *passUpstream) Document(ctx context.Context, path, variant string) ([]byte, bool, error) {
	_, b, found, err := u.document(ctx, path, variant)
	return b, found, err
}

var _ discover.Asked = (*passUpstream)(nil)

// AskedDocument implements [discover.Asked]: for a document a negative entry or the gone mark answers, the time of that.
func (u *passUpstream) AskedDocument(ctx context.Context, path, variant string) ([]byte, bool, time.Time, error) {
	began := time.Now()
	d, b, found, err := u.document(ctx, path, variant)
	if err != nil || found {
		return b, found, time.Time{}, err
	}
	return nil, false, askedAt(d, began), nil
}

// askedAt is when the upstream was asked for the document d that it does not have, or when it was marked gone; otherwise, for what the
// settings in force at the request refuse, the time began.
func askedAt(d *formats.RemoteDocument, began time.Time) time.Time {
	switch {
	case d == nil:
	case !d.AskedAt.IsZero():
		return d.AskedAt
	case !d.GoneAt.IsZero():
		return d.GoneAt
	}
	return began
}

var _ discover.Dated = (*passUpstream)(nil)

// DatedDocument implements [discover.Dated]: a copy served because its revalidation failed is not current.
func (u *passUpstream) DatedDocument(ctx context.Context, path, variant string) ([]byte, bool, bool, error) {
	d, b, found, err := u.document(ctx, path, variant)
	return b, found, found && d.Current(), err
}

// document is Document with the facts of the stored document: its digest, its media type and whether this call stored it. What the fetch
// charges to the replica's memory ends with it (Q-ARCH-179560); the bytes are charged until the work is handed the next.
func (u *passUpstream) document(ctx context.Context, path, variant string) (*formats.RemoteDocument, []byte, bool, error) {
	workmem.Last(ctx).Release()
	ctx = withBackground(ctx, u.facts())
	doc, err := func() (*formats.RemoteDocument, error) {
		ctx, end := workmem.Scope(ctx)
		defer end()
		p := formats.Path{Path: path}
		doc, engine, err := (&remote{h: u.m.h, e: u.m.e}).since(ctx, u.m.request(ctx, u.repo, p), p, variant, u.since)
		if err == nil && u.isDiscovery(path, variant) && engine.OfAnotherAddress && engine.GoneAt.IsZero() {
			return nil, proxy.DiscoveryRefused(u.repo.Name.String(), engine)
		}
		return doc, err
	}()
	return readDocument(ctx, doc, err, false)
}

// isDiscovery says that the document is the one the format's upstream addressing follows ([formats.Discoverer]): the format reads its
// addresses from it, so a copy of another address of the repository is no answer (Q-REPO-206370).
func (u *passUpstream) isDiscovery(path, variant string) bool {
	d := formats.RemoteCapabilities(formats.ID(u.repo.Format)).Discovery
	if d == nil {
		return false
	}
	p, v, ok := d.DiscoveryDocument()
	return ok && p.Path == path && v == variant
}

// stored is the metadata document of the repository as the cache holds it, however old, with no request to the upstream (the cache
// view of the engine, R-REPO-032): found is false when none is stored or the upstream's 404 is stored as negative; a document the
// upstream deleted is stored and served, so it is found (R-REPO-029, Q-REPO-494). A job
// that judges what is stored (the Debian remote's re-verification of its releases after a change of keys, R-DEB-020) reads it so.
func (u *passUpstream) stored(ctx context.Context, path, variant string) ([]byte, bool, error) {
	d, err := u.storedDocument(ctx, path, variant)
	return d.body, d.found, err
}

// storedDocument is a stored document: its bytes, its facts and the upstream's validators of it.
type storedDocument struct {
	doc        *formats.RemoteDocument
	body       []byte
	found      bool
	outdated   bool // proxy.Document.Outdated
	validators discover.Validators
}

// storedDocument is stored with the facts of the stored document; it charges as document does.
func (u *passUpstream) storedDocument(ctx context.Context, path, variant string) (storedDocument, error) {
	workmem.Last(ctx).Release()
	var engine *proxy.Document
	doc, err := func() (doc *formats.RemoteDocument, err error) {
		ctx, end := workmem.Scope(ctx)
		defer end()
		p := formats.Path{Path: path}
		rq := u.m.request(ctx, u.repo, p)
		rq.CacheView = true
		doc, engine, err = (&remote{h: u.m.h, e: u.m.e}).since(ctx, rq, p, variant, time.Time{})
		return doc, err
	}()
	out := storedDocument{}
	if out.doc, out.body, out.found, err = readDocument(ctx, doc, err, true); err != nil || !out.found {
		return storedDocument{}, err
	}
	out.outdated, out.validators.ETag = engine.Outdated, engine.ETag
	if !engine.LastModified.IsZero() {
		out.validators.LastModified = engine.LastModified.UTC().Format(http.TimeFormat)
	}
	return out, nil
}

// readDocument reads the bytes of a document the engine answered, as what the work of ctx is handed next: a not_found, a negative entry
// and, unless gone counts, a document the upstream deleted are found=false, with the document the engine answered, if any.
func readDocument(ctx context.Context, doc *formats.RemoteDocument, err error, gone bool) (*formats.RemoteDocument, []byte, bool, error) {
	if err != nil {
		if ee, ok := errs.As(err); ok && ee.Code == errs.CodeNotFound {
			return nil, nil, false, nil
		}
		return nil, nil, false, mapBackground(err)
	}
	if doc == nil || doc.Status.Negative || doc.Bytes == nil || (!gone && !doc.GoneAt.IsZero()) {
		return doc, nil, false, nil
	}
	var b []byte
	if err := workmem.Take(ctx, func(ctx context.Context) (e error) { b, e = doc.Bytes(ctx); return e }); err != nil {
		return nil, nil, false, mapBackground(err)
	}
	return doc, b, true, nil
}

// Artifact implements [discover.Upstream]: the artifact at path is filled as Fill fills a plan item (the format's gate, the remote
// engine, a background request of the pass; a stored one costs no request) and read back from the store when it is at most max
// bytes. An artifact the upstream does not have is found=false; one above max is stored and answered found=true with a nil body. What
// the call stored is reported to the package's tally (mirror.ReportStored), so that the pass counts it as an item it stored. Any other
// error is the one Fill would return, and the engine treats it as it treats the error of a plan (mirror.Host).
func (u *passUpstream) Artifact(ctx context.Context, path string, max int64) ([]byte, bool, error) {
	a, found, err := u.Open(ctx, path)
	if err != nil || !found {
		return nil, false, err
	}
	if a.Size > max {
		return nil, true, nil
	}
	var body []byte
	err = workmem.Take(ctx, func(ctx context.Context) error {
		rc, err := a.Open(ctx)
		if err != nil {
			return err
		}
		defer func() { _ = rc.Close() }()
		body, err = workmem.NewMeter(ctx, 1).ReadAll(io.LimitReader(rc, max+1), a.Size)
		return mapBackground(err)
	})
	if err != nil {
		return nil, false, err
	}
	if int64(len(body)) > max {
		return nil, true, nil
	}
	return body, true, nil
}

var _ discover.Opening = (*passUpstream)(nil)

// Open implements [discover.Opening]: Artifact without reading the bytes, which the answer's Open streams from the store.
func (u *passUpstream) Open(ctx context.Context, path string) (discover.StoredArtifact, bool, error) {
	workmem.Last(ctx).Release()
	f, err := u.m.fillPath(withBackground(ctx, u.facts()), u.repo, u.pass, formats.Path{Path: path})
	if err != nil {
		var refusal *mirror.RefusedError
		if errors.As(err, &refusal) && refusal.Reason == mirror.RefusedNotFound {
			return discover.StoredArtifact{}, false, nil
		}
		return discover.StoredArtifact{}, false, err
	}
	mirror.ReportStored(ctx, f.res)
	it, cached, err := u.m.e.Cached(f.ctx, f.preq)
	if err != nil {
		return discover.StoredArtifact{}, false, mapBackground(err)
	}
	if !cached {
		return discover.StoredArtifact{}, false, nil
	}
	stored := itemOf(f.rq.RepoRef(), it)
	return discover.StoredArtifact{Size: it.Size, Open: func(ctx context.Context) (io.ReadCloser, error) {
		rc, err := u.m.h.Items().Open(ctx, stored)
		if err != nil {
			return nil, mapBackground(err)
		}
		return rc, nil
	}}, true, nil
}

// mapBackground turns the outcomes of a background request into the errors the mirror engine reads (mirror.Host): a
// pre-emption wraps mirror.ErrPreempted, a request the shutdown cancelled wraps mirror.ErrShuttingDown, an open circuit, a pace without a turn, a
// refused spool admission or a full memory are a *mirror.WaitError, a request for a version of the repository that is not the stored one
// (upstream.ErrVersionNotStored, Q-REPO-8400) wraps mirror.ErrRepositoryChanged, and a rate-limit answer is left as it is
// (discover.AsRateLimited finds it). Any other error is a failure of the item.
func mapBackground(err error) error {
	var w *proxy.BackgroundWait
	switch {
	case err == nil:
		return nil
	case errors.Is(err, proxy.ErrPreempted):
		return fmt.Errorf("%w: %w", mirror.ErrPreempted, err)
	case errors.As(err, &w):
		return &mirror.WaitError{After: w.After, Reason: w.Reason}
	case errors.Is(err, mirror.ErrRepositoryChanged):
		return err
	case errors.Is(err, upstream.ErrVersionNotStored):
		return fmt.Errorf("%w: %w", mirror.ErrRepositoryChanged, err)
	}
	if ee, ok := errs.As(err); ok && ee.Code == errs.CodeShuttingDown {
		return fmt.Errorf("%w: %w", mirror.ErrShuttingDown, err)
	}
	return err
}

// mapFill is mapBackground for the error of the engine's fill, with the refusals that no retry of the pass changes
// (*mirror.RefusedError, docs/developer/mirror.md "What the host maps"): the upstream does not have the artifact (a negative
// entry, 404, 410, a package marked gone), the vulnerability scanning blocks the version, the populate check refuses.
// A repository that is offline (code not_cached_offline) is none of them: the engine reads the code and stops the pass.
func mapFill(err error) error {
	if m := mapBackground(err); m != err { //nolint:errorlint // identity: mapBackground returns err itself when it maps nothing
		return m
	}
	if errors.Is(err, errs.ErrUpstreamMoved) {
		return &mirror.PermanentError{Cause: err} // the upstream has it at another path, which every attempt is told again
	}
	ee, ok := errs.As(err)
	if !ok {
		return err
	}
	switch ee.Code {
	case errs.CodeUpstreamIntegrityMismatch, errs.CodeUpstreamDigestMissing:
		return &mirror.PermanentError{Cause: err}
	case errs.CodeNotFound:
		return refused(mirror.RefusedNotFound, err)
	case errs.CodeVulnerabilityBlocked, errs.CodeVulnerabilityDataMissing:
		return refused(mirror.RefusedBlocked, err)
	case errs.CodePopulateNotPermitted:
		return refused(mirror.RefusedPopulate, err)
	}
	return err
}

// mapGate is mapBackground for the error of the format's artifact gate: a refusal of the format (not found, forbidden: a removed
// version, a mark) is permanent; the gate's own request failing is the failure of the item that it is.
func mapGate(err error) error {
	if m := mapBackground(err); m != err { //nolint:errorlint // identity, as in mapFill
		return m
	}
	if errors.Is(err, errs.ErrUpstreamMoved) {
		return &mirror.PermanentError{Cause: err} // as in mapFill: the document the gate reads moved
	}
	if ee, ok := errs.As(err); ok && ee.Code == errs.CodeUpstreamDigestMissing {
		return &mirror.PermanentError{Cause: err} // the document announces nothing the tarball can be compared with
	}
	if k := errs.KindOf(err); k == errs.NotFound || k == errs.Forbidden {
		if ee, ok := errs.As(err); !ok || ee.Code != errs.CodeNotCachedOffline {
			return refused(mirror.RefusedGate, err)
		}
	}
	return err
}

// refused is a *mirror.RefusedError that keeps the engine's error as its cause.
func refused(reason string, cause error) error {
	return &refusedError{RefusedError: mirror.RefusedError{Reason: reason}, cause: cause}
}

// refusedError carries the cause for errors.Is and errors.As; the engine reads the type *mirror.RefusedError through errors.As.
type refusedError struct {
	mirror.RefusedError
	cause error
}

func (e *refusedError) Unwrap() []error { return []error{&e.RefusedError, e.cause} }
