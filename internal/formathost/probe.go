package formathost

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/url"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/limits"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/panics"
	"github.com/guided-traffic/quader/internal/proxy"
	"github.com/guided-traffic/quader/internal/repository"
)

// A probe starts the download (repositories-and-proxy.md R-REPO-065, walk item W-25): a request of a client that names exactly one
// version or one file of a remote repository without fetching its content - the manifest of an OCI tag, an npm version document, a
// HEAD of a file - may start the download of that version's content in the background. The format's handler tells the host of a
// probe it answered (formats.RemoteFetcher.Probed); the host decides on the probe's request and, when everything admits it, inserts
// a row of origin probe into the repository's download queue (remote-curation.md R-CUR-013), whose run is every row's
// (background_download.go): a job remote-download of a worker, through the same gate and engine as a mirror pass.
//
// The decision never fails, delays or changes the probe's answer: it runs after Probed returned, at most probeDecisions at once per
// replica, each within probeDecisionTimeout.
//
// A probe a virtual repository answered (Q-REPO-367) is the probe of the member that serves its content: the decision first finds that
// member by the tiers of R-REPO-019 step 6 (servingMember), then decides on a request derived for it, so that the member's switch,
// patterns, platforms and bounds apply, while step 9a stays the probe's caller's: the budget key resolved at the addressed repository and
// the member's ceiling are checked, and the system's usage of the download is recorded at the member (usage-and-limits.md Q-LIM-2,
// R-LIM-037).

// The outcomes of a probe's decision (the label outcome of quader_remote_downloads_total with the origin probe, R-CUR-019).
const (
	// ProbeStarted: the row was queued.
	ProbeStarted = "started"
	// ProbeOff: the repository's switch remote.downloadOnProbe is off (for a probe that is neither a download nor a held read,
	// formats.Probe.Download and Held), it passes artifacts through (R-REPO-044), or it cannot fetch now
	// (offline, disabled, the cache view, only-if-cached).
	ProbeOff = "off"
	// ProbeStored: every file the probe named is stored already.
	ProbeStored = "stored"
	// ProbeLocal: a local member of the virtual repository the probe addressed holds the version (Q-REPO-367).
	ProbeLocal = "local"
	// ProbeNotAdmitted: the repository's patterns, a global claim or the caller's populate permission refuse the content.
	ProbeNotAdmitted = "not_admitted"
	// ProbeActive: the version has a waiting or running row of the queue.
	ProbeActive = "active"
	// ProbeQueueFull: the repository's waiting rows reach proxy.downloads.max_waiting_per_repository (R-CUR-011).
	ProbeQueueFull = "queue_full"
	// ProbeLimited: step 9a of the probe's caller has no room in Enforce (usage-and-limits.md R-LIM-037).
	ProbeLimited = "limited"
	// ProbeBusy: the replica takes probeDecisions decisions at once already.
	ProbeBusy = "busy"
	// ProbeFailed: the decision could not be taken (a store or queue error).
	ProbeFailed = "failed"
)

const (
	// probeDecisions bounds the decisions a replica takes at once; a probe beyond them starts nothing (outcome busy).
	probeDecisions = 16
	// probeDecisionTimeout bounds one decision: the lookups of what is stored, the queue, step 9a and the insert.
	probeDecisionTimeout = 10 * time.Second
)

// Downloads is the download queue as the decision on a probe uses it (R-CUR-013); the composition root builds it over
// internal/remotecuration/queue.
type Downloads interface {
	// Queued reports whether the version has a waiting or running row, and whether the repository's waiting rows reach their bound.
	Queued(ctx context.Context, repoID int64, name, version string) (active, full bool, err error)
	// AddProbe inserts the row of origin probe; created is false when a row of the version was queued meanwhile, full when the
	// bound of waiting rows was met meanwhile.
	AddProbe(ctx context.Context, d ProbeDownload) (created, full bool, err error)
}

// ProbeCounter counts the decisions on probes by repository; *queue.Metrics implements it.
type ProbeCounter interface {
	Decision(repo, outcome string)
}

// ProbeDownload is the row a probe queues: the repository, the probe and the ticket of the remote's ceiling of the probe caller's
// class: the download is the system's work, counted in that ceiling and in no budget key (usage-and-limits.md R-LIM-037,
// Q-LIM-315). A probe that names no version (a HEAD of an OCI blob) is a row named by its file, so that two blobs
// of one image are two rows.
type ProbeDownload struct {
	RepoID  int64
	Name    string
	Version string
	Files   []string
	// Document and Digest are the probe's metadata entry and the hex of what it held (formats.Probe).
	Document string
	Digest   string
	// Download is formats.Probe.Download or Held: the row's run ignores the switch remote.downloadOnProbe.
	Download bool
	// Ticket names the remote's ceiling of the probe caller's class the download counts in (limits.Charge.AdmitProbe and AdmitHeld,
	// usage-and-limits.md Q-LIM-315); the zero ticket for none.
	Ticket limits.Ticket
}

// RowName is the name of the row: the package, or the file of a probe without a version.
func (d ProbeDownload) RowName() string {
	if d.Version == "" && len(d.Files) > 0 {
		return d.Files[0]
	}
	return d.Name
}

func (h *Host) countProbe(repo, outcome string) {
	if h.o.ProbeMetrics != nil {
		h.o.ProbeMetrics.Decision(repo, outcome)
	}
}

// probes holds the replica's decisions in flight.
type probes struct {
	sem chan struct{}
	wg  sync.WaitGroup
}

func newProbes() *probes { return &probes{sem: make(chan struct{}, probeDecisions)} }

// WaitProbes waits until the decisions on the probes answered so far are taken. Tests use it; the replica's shutdown does not wait.
func (h *Host) WaitProbes() {
	if h.pr != nil {
		h.pr.wg.Wait()
	}
}

// Probed implements [formats.RemoteFetcher] (R-REPO-065): the cheap checks run on the probe's request, the decision after Probed
// returned.
func (r *remote) Probed(ctx context.Context, rq *formats.Request, p formats.Probe) {
	h := r.h
	if h.o.Downloads == nil || rq == nil || rq.Repo == nil || systemRead(rq) {
		return // the image scanning's pull is no probe (system_read.go)
	}
	repo := rq.Repo.Name.String()
	virtual := rq.Repo.Class == repository.Virtual
	precheck := r.precheck
	if virtual {
		precheck = r.precheckVirtual
	}
	if out := precheck(rq, p); out != "" {
		h.countProbe(repo, out)
		return
	}
	select {
	case h.pr.sem <- struct{}{}:
	default:
		h.countProbe(repo, ProbeBusy)
		return
	}
	charge := limits.FromContext(ctx)
	dctx := context.WithoutCancel(ctx)
	h.pr.wg.Add(1)
	panics.Go(h.o.Log, "the decision on a probe", func() {
		defer h.pr.wg.Done()
		defer func() { <-h.pr.sem }()
		c, cancel := context.WithTimeout(dctx, probeDecisionTimeout)
		defer cancel()
		out, err := r.decideFor(c, rq, p, charge, virtual)
		if err != nil {
			h.o.Log.Warn("the decision on a probe failed; no background download starts", "repo", rq.Repo.Name.String(), "error", err)
		}
		h.countProbe(repo, out)
	}, nil)
}

// decideFor is the decision on a probe of rq's repository; for a virtual repository, on the member that serves the probe's content.
func (r *remote) decideFor(ctx context.Context, rq *formats.Request, p formats.Probe, charge *limits.Charge, virtual bool) (string, error) {
	if !virtual {
		return r.decide(ctx, rq, p, charge)
	}
	mrq, out, err := servingMember(ctx, r, rq, p)
	if mrq == nil {
		return out, err
	}
	if out := r.precheck(mrq, p); out != "" {
		return out, nil
	}
	return r.decide(ctx, mrq, p, charge)
}

// precheckVirtual is precheck for a probe a virtual repository answered: the repository is enabled and has a resolver, the request may
// contact upstreams, the probe names files. The member's own checks follow once it is found.
func (r *remote) precheckVirtual(rq *formats.Request, p formats.Probe) string {
	switch {
	case rq.Repo.Disabled || r.h.o.Resolver == nil:
		return ProbeOff
	case modeOf(rq) != proxy.Normal:
		return ProbeOff
	case p.Name == "" || len(p.Files) == 0:
		return ProbeNotAdmitted
	}
	return ""
}

// servingMember finds the member of the virtual repository rq addresses whose content the probe names, by the tiers of R-REPO-019
// step 6 for the probe's first file, without contacting an upstream (Q-REPO-367): the plan of the virtual repository for the caller
// (its patterns, pin rules and claims, the caller's read, nested virtual repositories expanded); a local member that holds the file
// ends the decision, the content is there (outcome local); the first remote member whose cache holds the file is the one; then, among
// the remote members the caller may fill, the first whose format's gate announces the file's digests from the member's stored
// documents (the member's upstream lists the version: npm, Ansible Galaxy, Debian), else the first the gate does not refuse (a
// format whose gate reads no document: NuGet). This is the member the virtual repository serves the version's content from, and the
// one whose entry a merged document carries for it (R-REPO-020). It returns the request derived for the member, or the outcome of a
// probe that starts nothing.
func servingMember(ctx context.Context, t probeTiers, rq *formats.Request, p formats.Probe) (*formats.Request, string, error) {
	file := p.Files[0]
	plan, err := t.planFor(ctx, rq, file)
	switch {
	case err != nil:
		return nil, ProbeFailed, err
	case plan == nil:
		return nil, ProbeOff, nil
	case !plan.Admitted:
		return nil, ProbeNotAdmitted, nil
	}
	var remotes []*formats.Request
	var fill []bool
	for _, pm := range plan.Members {
		if pm.Tier == formats.TierLocal {
			held, err := t.heldLocally(ctx, pm.Member, file)
			if err != nil {
				return nil, ProbeFailed, err
			}
			if held {
				return nil, ProbeLocal, nil
			}
			continue
		}
		mrq, err := memberRequest(rq, pm.Member)
		if err != nil {
			return nil, ProbeFailed, err
		}
		remotes, fill = append(remotes, mrq), append(fill, pm.MayFill)
	}
	for _, mrq := range remotes {
		cached, err := t.cachedAt(ctx, mrq, file)
		if err != nil {
			return nil, ProbeFailed, err
		}
		if cached {
			return mrq, "", nil
		}
	}
	var first *formats.Request
	for i, mrq := range remotes {
		if !fill[i] {
			continue
		}
		d, err := t.gateAt(ctx, mrq, file)
		if e, ok := errs.As(err); ok && e.Kind == errs.NotFound {
			continue
		}
		if err != nil {
			return nil, ProbeFailed, err
		}
		if len(d.SHA256)+len(d.SHA512)+len(d.SHA1)+len(d.MD5) > 0 {
			return mrq, "", nil
		}
		if first == nil {
			first = mrq
		}
	}
	if first != nil {
		return first, "", nil
	}
	return nil, ProbeNotAdmitted, nil
}

// probeTiers are what servingMember reads of the host; *remote implements them.
type probeTiers interface {
	// planFor is the virtual repository's plan for the file; nil without a resolver or a format with the class remote.
	planFor(ctx context.Context, rq *formats.Request, file formats.Path) (*formats.VirtualPlan, error)
	// heldLocally reports whether a local member holds the file.
	heldLocally(ctx context.Context, member formats.RepoRef, file formats.Path) (bool, error)
	// cachedAt reports whether a remote member's cache holds the file; a lost object is not held.
	cachedAt(ctx context.Context, mrq *formats.Request, file formats.Path) (bool, error)
	// gateAt runs the format's gate for the file on the member's stored documents, without contacting its upstream.
	gateAt(ctx context.Context, mrq *formats.Request, file formats.Path) (formats.Digests, error)
}

var _ probeTiers = (*remote)(nil)

func (r *remote) planFor(ctx context.Context, rq *formats.Request, file formats.Path) (*formats.VirtualPlan, error) {
	f, ok := r.h.o.Formats(rq.Repo.Format)
	if !ok || f.Remote() == nil || r.h.o.Resolver == nil {
		return nil, nil
	}
	return r.h.o.Resolver.Plan(ctx, rq, file, f.Classify(file))
}

func (r *remote) heldLocally(ctx context.Context, member formats.RepoRef, file formats.Path) (bool, error) {
	it, found, err := r.h.Items().Stat(ctx, member, file)
	return found && !it.Folder, err
}

func (r *remote) cachedAt(ctx context.Context, mrq *formats.Request, file formats.Path) (bool, error) {
	_, cached, err := r.Cached(ctx, mrq, file)
	if proxy.IsLost(err) {
		return false, nil // a lost item is a miss: the download fills it again (Q-REPO-202)
	}
	return cached, err
}

func (r *remote) gateAt(ctx context.Context, mrq *formats.Request, file formats.Path) (formats.Digests, error) {
	cv := *mrq
	cv.CacheView = true
	return r.gate(ctx, &cv, file)
}

// memberRequest is the request derived for the member ref of the virtual repository rq addresses.
func memberRequest(rq *formats.Request, ref formats.RepoRef) (*formats.Request, error) {
	members := rq.Repo.Members()
	for i := range members {
		if members[i].Name == ref.Name {
			return rq.Member(&members[i])
		}
	}
	return nil, errs.E(errs.Internal, errs.CodeInternal, "A planned member is not a member of the virtual repository.")
}

// precheck is the part of the decision that reads only the request: a remote repository whose switch is on, that may fetch now, a
// request that may contact the upstream, and a probe that names files. It returns the outcome of a probe that starts nothing, "" to go on.
func (r *remote) precheck(rq *formats.Request, p formats.Probe) string {
	st, ok := rq.Repo.Remote()
	switch {
	case !ok || rq.Repo.Class != repository.Remote || rq.Repo.Disabled:
		return ProbeOff
	case switchedOff(st, unswitched(p)):
		return ProbeOff
	case modeOf(rq) != proxy.Normal:
		return ProbeOff
	case p.Name == "" || len(p.Files) == 0:
		return ProbeNotAdmitted
	}
	if off, ok := r.e.(interface{ Offline(proxy.Remote) bool }); ok {
		rem, err := proxy.NewRemote(*rq.Repo)
		if err != nil || off.Offline(rem) {
			return ProbeOff
		}
	}
	return ""
}

// unswitched reports whether the switch remote.downloadOnProbe does not hold the probe's background download back: a request that downloads
// the file (Q-HF-123), and a read refused until its image is scanned, which asked for the image itself (Q-REPO-8570).
func unswitched(p formats.Probe) bool { return p.Download || p.Held }

// switchedOff reports whether a remote's settings hold a probe's background download back: a remote that passes artifacts through
// downloads nothing ahead (Q-REPO-596), and one whose switch remote.downloadOnProbe is off starts nothing for a probe, unless
// the probe is one the switch does not hold back (unswitched).
func switchedOff(st repository.RemoteSettings, unswitched bool) bool {
	return !st.Cache.StoreArtifacts || (!st.DownloadOnProbe && !unswitched)
}

// decide takes the decision on a probe (R-REPO-065), in the order the requirement lists: the patterns and claims, the populate
// permission of the probe's caller, what is stored, the queue, step 9a of the caller's limits, the enqueue.
func (r *remote) decide(ctx context.Context, rq *formats.Request, p formats.Probe, charge *limits.Charge) (string, error) {
	h := r.h
	f, ok := h.o.Formats(rq.Repo.Format)
	if !ok || f.Remote() == nil {
		return ProbeOff, nil
	}
	files := p.Files[:min(len(p.Files), formats.ProbeFilesListed)]
	admitted := make([]formats.Path, 0, len(files))
	for _, file := range files {
		if r.admits(ctx, rq, f, file) {
			admitted = append(admitted, file)
		}
	}
	if len(admitted) == 0 {
		return ProbeNotAdmitted, nil
	}
	first := admitted[0]
	info := f.Classify(first)
	if !h.o.Decider.MayPopulateOn(ctx, rq.Index, rq.Subject, populateCoordinate(rq, info, first)).Allowed() {
		return ProbeNotAdmitted, nil
	}
	stored, err := probeContentStored(ctx, remoteStore{r: r, rq: rq}, f.Remote(), formats.Probe{Name: p.Name, Version: p.Version, Files: admitted})
	if err != nil {
		return ProbeFailed, err
	}
	if stored {
		return ProbeStored, nil
	}
	args := ProbeDownload{RepoID: rq.RepoRef().ID, Name: p.Name, Version: p.Version, Document: p.Document.Path, Download: unswitched(p)}
	for _, file := range admitted {
		args.Files = append(args.Files, file.Path)
	}
	if p.Document.Path != "" {
		args.Digest = hex.EncodeToString(p.Digest[:])
	}
	active, full, err := h.o.Downloads.Queued(ctx, args.RepoID, args.RowName(), args.Version)
	switch {
	case err != nil:
		return ProbeFailed, err
	case active:
		return ProbeActive, nil
	case full:
		return ProbeQueueFull, nil
	}
	ticket, start, err := admitStart(ctx, charge, args.RepoID, p.Held)
	if err != nil {
		var be *limits.BudgetError
		if errors.As(err, &be) {
			return ProbeLimited, nil
		}
		return ProbeFailed, err
	}
	args.Ticket = ticket
	created, full, err := h.o.Downloads.AddProbe(ctx, args)
	if !created {
		start.NotSent(ctx)
	}
	switch {
	case err != nil:
		return ProbeFailed, err
	case full:
		return ProbeQueueFull, nil
	case !created:
		return ProbeActive, nil
	}
	return ProbeStarted, nil
}

// admitStart is step 9a of the caller for the start of the background download (usage-and-limits.md R-LIM-037): checked for a probe, whose
// own request was counted already, and counted for a held read, whose count start gives back when no row is queued.
func admitStart(ctx context.Context, charge *limits.Charge, repoID int64, held bool) (t limits.Ticket, start *limits.Fetch, err error) {
	if held {
		t, start, _, err = charge.AdmitHeld(ctx, repoID)
		return t, start, err
	}
	t, _, err = charge.AdmitProbe(ctx, repoID)
	return t, nil, err
}

// admits reports whether the repository's include and exclude patterns admit a file of the probe and no global claim refuses its
// name at the remote (R-REPO-005, R-REPO-023): what Host.Authorize applies to a client's read of the file.
func (r *remote) admits(ctx context.Context, rq *formats.Request, f formats.Format, file formats.Path) bool {
	if !patternsAdmit(*rq.Repo, f, file) {
		return false
	}
	if name := r.h.claimedName(rq, formats.Target{Package: f.Classify(file).Package, Path: file.Path}); name != "" {
		refused, err := r.h.o.Refusal.RemoteRefused(ctx, *rq.Repo, name, nil)
		if err != nil || refused {
			return false
		}
	}
	return true
}

// probeStore is what probeContentStored reads of a remote repository's cache, never of its upstream: whether a file is stored, the
// bytes of a stored one when they are at most max (found true with a nil body above it), and the format's member of the repository
// document. The read is the host's own and not a format's: it goes to the item store and not through [formats.ItemStore], whose guard
// holds what a route is handed (Q-ARCH-149870). What was read reaches no route; the decision leaves as one answer, stored or not.
type probeStore interface {
	isStored(ctx context.Context, file formats.Path) (bool, error)
	readStored(ctx context.Context, file formats.Path, max int64) (body []byte, found bool, err error)
	settings() json.RawMessage
}

// probeContentStored reports whether the content of a probe is stored (Q-REPO-364): every file the probe names and what the format's
// ProbeContent names below them, read from the cache alone (cacheUpstream). A stored OCI index whose platform manifest is stored and
// one of whose layers is not is content not stored, and the probe starts its download. The lookups end at the first file that is not
// stored; a format whose expansion would ask its upstream is content not known to be stored, and the download starts.
func probeContentStored(ctx context.Context, st probeStore, ra formats.RemoteAdapter, p formats.Probe) (bool, error) {
	seen := make(map[string]bool, len(p.Files))
	for _, file := range p.Files {
		if ok, err := st.isStored(ctx, file); err != nil || !ok {
			return false, err
		}
		seen[file.Path] = true
	}
	content, err := ra.ProbeContent(ctx, cacheUpstream{st: st}, p)
	if errors.Is(err, errUpstreamAsked) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	for _, it := range content {
		if seen[it.Path] {
			continue
		}
		if ok, err := st.isStored(ctx, formats.Path{Path: it.Path}); err != nil || !ok {
			return false, err
		}
		seen[it.Path] = true
	}
	return true, nil
}

// errUpstreamAsked is what cacheUpstream answers a format that asks the upstream.
var errUpstreamAsked = errors.New("the decision on a probe reads the cache only")

// cacheUpstream is the [discover.Upstream] of probeContentStored: Artifact reads a stored file and finds no other; Get and Document
// fail with errUpstreamAsked. Nothing is fetched, stored or charged.
type cacheUpstream struct{ st probeStore }

func (cacheUpstream) Base() *url.URL { return &url.URL{} }

func (u cacheUpstream) Settings() json.RawMessage { return u.st.settings() }

func (cacheUpstream) Get(context.Context, *url.URL, string, int64) (*discover.Response, error) {
	return nil, errUpstreamAsked
}

func (cacheUpstream) Document(context.Context, string, string) ([]byte, bool, error) {
	return nil, false, errUpstreamAsked
}

func (u cacheUpstream) Artifact(ctx context.Context, path string, max int64) ([]byte, bool, error) {
	return u.st.readStored(ctx, formats.Path{Path: path}, max)
}

// remoteStore is the probeStore of a remote repository: the engine's cache and the item store. A lost item is not stored: the download
// fills it again (Q-REPO-202).
type remoteStore struct {
	r  *remote
	rq *formats.Request
}

func (s remoteStore) settings() json.RawMessage {
	return formatSettings(s.rq.Repo.Config, formats.ID(s.rq.Repo.Format))
}

func (s remoteStore) cached(ctx context.Context, file formats.Path) (items.Item, bool, error) {
	preq, err := s.r.request(ctx, s.rq, file, "", proxy.Artifact)
	if err != nil {
		return items.Item{}, false, err
	}
	it, cached, err := s.r.e.Cached(ctx, preq)
	if proxy.IsLost(err) {
		return items.Item{}, false, nil
	}
	return it, cached, err
}

func (s remoteStore) isStored(ctx context.Context, file formats.Path) (bool, error) {
	_, cached, err := s.cached(ctx, file)
	return cached, err
}

func (s remoteStore) readStored(ctx context.Context, file formats.Path, max int64) ([]byte, bool, error) {
	it, cached, err := s.cached(ctx, file)
	switch {
	case err != nil || !cached:
		return nil, false, err
	case it.Size > max:
		return nil, true, nil
	}
	// The host's own read, past the formats' door (probeStore).
	rc, err := s.r.h.o.Items.Open(ctx, it, nil)
	if err != nil {
		return nil, false, err
	}
	defer func() { _ = rc.Close() }()
	body, err := io.ReadAll(io.LimitReader(rc, max+1))
	if err != nil {
		return nil, false, err
	}
	if int64(len(body)) > max {
		return nil, true, nil
	}
	return body, true, nil
}
