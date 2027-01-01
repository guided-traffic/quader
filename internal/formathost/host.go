// Package formathost is the Host of the format contract (R-ARCH-009): the core as a
// format reaches it. It bridges the contract's types to the item store, the
// package rows, the decision point and, when they exist, the remote and virtual
// engines, and it turns the storage hooks of the item store into the calls of the
// format contract.
//
// It is an edge package. The format dispatcher (internal/api/dispatch) imports it;
// it imports neither the management API nor any data package of a format: the
// data ports are bound by the composition root ([Bindings], Q-ARCH-193), so the
// host reaches them only through [formats.Host.FormatData]. It holds no request
// state (R-ARCH-032): what belongs to a request travels in the [formats.Request]
// that every call takes.
package formathost

import (
	"context"
	"io"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/api/edge"
	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/bastionmain"
	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/downloadlinks"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/malware/gate"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/packages"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/quota"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
	rulestore "github.com/guided-traffic/quader/internal/remotecuration/rules/store"
	"github.com/guided-traffic/quader/internal/repository"
	sgate "github.com/guided-traffic/quader/internal/signatures/gate"
	"github.com/guided-traffic/quader/internal/vuln/enforce"
)

// ItemOps is the part of the item store the host uses; *items.Store implements it.
type ItemOps interface {
	Spool(ctx context.Context, body io.Reader, o items.IngestOptions) (*items.Spooled, error)
	Bound(body io.Reader, o items.IngestOptions) (io.Reader, error)
	Commit(ctx context.Context, spec items.CommitSpec) (items.CommitResult, error)
	CommitLinked(ctx context.Context, spec items.CommitSpec, d blob.Digests) (items.CommitResult, error)
	Live(ctx context.Context, repo items.RepoRef, path string) (items.Item, bool, error)
	Open(ctx context.Context, it items.Item, rng *items.Range) (io.ReadCloser, error)
	Usable(ctx context.Context, it items.Item) (items.Item, error)
	RowVersions(ctx context.Context, repo items.RepoRef, paths []string) (map[string]string, error)
	Served(ctx context.Context, e items.ServedEvent)
}

var _ ItemOps = (*items.Store)(nil)

// ItemRemover removes files in the transaction of the caller; *items.Store implements
// it. The host reaches it through the package writer of [Host.Write] (a format's
// route that removes a version) and reports a writer that has none.
type ItemRemover interface {
	RemoveIn(ctx context.Context, tx meta.Tx, spec items.RemoveSpec) error
}

var _ ItemRemover = (*items.Store)(nil)

// Deps are what the host and the storage hooks share: the registry of formats, the
// data ports and the seams the package writer calls. An absent seam makes the
// matching call refuse or, for a signal, do nothing (see its documentation).
type Deps struct {
	// Formats finds a registered format; nil is formats.Lookup.
	Formats func(id string) (formats.Format, bool)
	// Bindings are the data ports and the replica's reading cache; nil binds none and keeps no reading.
	Bindings  *Bindings
	Ownership Ownership
	AutoClaim AutoClaimer
	// Refusal decides the remote refusal of a name a global claim covers (R-REPO-023).
	Refusal RemoteRefuser
	Signals Signaler
	// Remover gives the item store that a storage hook removes through ([formats.ItemsEvent.Cascade]). It is a function because
	// the hooks are built before the item store, which takes them; nil, or a nil answer, makes Cascade fail.
	Remover func() ItemRemover
	// Signatures records what a commit or a remote's stored document carries and the origin of an upload (signatures.md R-SIG-010,
	// R-SIG-011); nil records nothing.
	Signatures SignatureRecorder
	// Attestations tells the job signing of a committed item it may attest and of an older cosign signature tag that arrived for an
	// attested image (signatures.md R-SIG-053, R-SIG-054); nil tells nothing.
	Attestations AttestationWork
	// Audit records in a fill's transaction that a remote's upstream replaced a stored file ([formats.FillEvent.RecordReplaced]); nil
	// leaves the format without it, which refuses a fill that would remove one.
	Audit audit.Recorder
	// Log receives what the hooks log; nil discards it.
	Log *slog.Logger
}

// Options configure [New].
type Options struct {
	Runner  meta.Runner
	Decider authz.Decider
	// Credentials authenticates the credential of a request with a write again before the write is decided again (R-AUTHZ-015,
	// Q-AUTH-612); nil asks nothing again: a host whose writes have no request behind them (a mirror's) or a test's.
	Credentials authz.Reauthenticator
	Items       ItemOps
	// Packages reads the package rows.
	Packages *packages.Store
	Deps
	// Renditions is the cache of rendered documents; nil never hits.
	Renditions formats.RenditionCache
	// Origins reports the origin of a URL ("https://quader.example.com") as a base URL of one of the installation's endpoints, those
	// other processes serve included (endpoints.md Q-EP-3280); nil knows the base URL of the request alone.
	Origins func(origin string) bool
	// Engine is the remote engine; the host wraps it in the RemoteFetcher the
	// formats see (remote.go). Remote replaces that wrapper, for a test.
	Engine RemoteEngine
	// Detach gives work of the host that outlives its request, the renewal of a remote's page a screen read, its own ticket of the
	// replica's memory guard, as [proxy.Options.Detach] does for a fetch; nil charges nothing of it.
	Detach func(context.Context) (_ context.Context, end func())
	// Remote and Resolver are the engines; nil answers "not supported" (the virtual
	// engine lands with the virtual class of the first format that has it).
	Remote   formats.RemoteFetcher
	Resolver formats.Resolver
	// Uploads is the upload session service behind Host.Uploads (R-STOR-011); nil answers every call not_implemented.
	Uploads SessionService
	// Quota admits a client's upload before its body is read (storage.md R-STOR-029): Ingest's Spool and Link and the upload
	// sessions ask it. nil admits every write: the hosts whose writes are the product's own (a mirror's) have none.
	Quota *quota.Service
	// DownloadBuffer is storage.download.buffer_size; below 4,096 uses 4,096.
	DownloadBuffer int
	// Vuln are the ports of the vulnerability scanning behind Host.Vulnerabilities; the zero value is a replica that
	// has not wired them (vulnerability.go).
	Vuln VulnPorts
	// Markup is the renderer and sanitizer behind Host.Markup (ADR-196); the composition root builds it over internal/packages/readme.
	// nil answers formats.NoMarkup, a replica that has not wired it.
	Markup formats.Markup
	// Logins is the command-line login behind Host.Logins (R-AUTH-034, R-AUTH-035, ADR-334); the composition root builds it over
	// internal/auth/clilogin. nil answers formats.NoCommandLineLogins, a replica that has not wired it.
	Logins formats.CommandLineLogins
	// TrustedPublishing is the CI exchange of the clients' native trusted publishing behind Host.TrustedPublishing (Q-ARCH-1502); the
	// composition root builds it over internal/ci. nil answers formats.NoTrustedPublishing, a replica that has not wired it.
	TrustedPublishing formats.TrustedPublishing
	// Grants mints the download grants behind Host.DownloadGrants (endpoints.md R-EP-021, ADR-340); the composition root builds it over
	// internal/auth/downloadgrant. nil answers formats.NoDownloadGrants, a replica that has not wired it.
	Grants GrantMinter
	// XetTokens issues the Xet access tokens behind Host.XetTokens (formats/huggingface.md R-HF-029, ADR-486); the composition root
	// builds it over internal/auth/registrytoken. nil answers formats.NoXetTokens, a replica that has not wired it.
	XetTokens formats.XetTokens
	// UploadGrants mints the upload grants of Host.UploadGrants (ADR-486): the signer of internal/auth/downloadgrant with the upload
	// grant's keys. nil answers formats.NoUploadGrants.
	UploadGrants GrantMinter
	// Files is the hand-over of a request to another repository's routes at /files/ behind Host.Files (formats/npm.md R-NPM-034,
	// ADR-525): a function, because the dispatcher that implements it is built after the host, on the host. nil, or a nil answer, is
	// formats.NoFileHandover, a replica that has not wired it.
	Files func() formats.FileHandover
	// Verdicts answers what a format asks of the verdicts of signatures before it serves one (signatures.md R-SIG-028); the trust step
	// of internal/signatures implements it. nil vouches for nothing.
	Verdicts ProvenanceVerdicts
	// Attestations checks an upload's attestations while it waits (signatures.md R-SIG-081); internal/signatures/upload implements it.
	// nil checks none: a format reads them past (Q-SIG-459).
	Attestations AttestationChecker
	// SignatureGate is the gate per repository of the signatures (signatures.md R-SIG-064): every stored item of a repository whose
	// member signatures.onlyVerified is on passes it, decided with the malware gate and the vulnerability block (R-SIG-069). nil
	// refuses nothing. Repos gives it the repositories' settings.
	SignatureGate *sgate.Gate
	// Enforce applies the download policy of the vulnerability scanning to every stored item the host serves
	// (R-VULN-015, R-VULN-016), and Repos is the snapshot reader that gives it the policy of the repository an item is
	// read in. A host without either reads no block and refuses nothing (a replica that has not wired the scanning).
	Enforce *enforce.Enforcer
	Repos   repository.Reader
	// Malware is the download gate of the malware scanning (malware-scanning.md R-MAL-013): every stored item a request
	// downloads passes it after the format's serve-time check and before the vulnerability block. nil refuses nothing (a
	// replica that has not wired the scanning). Repos gives it the repositories' settings (R-MAL-020).
	Malware *gate.Gate
	// Links is the delivery by signed links of the object store (storage.md R-STOR-070): a download of a route whose clients check a
	// digest may be answered with a link to the stored object (download_links.go). nil streams every download.
	Links *downloadlinks.Links
	// Downloads is the download queue a probe inserts its row into (R-REPO-065, remote-curation.md R-CUR-013); nil starts none.
	// ProbeMetrics counts the decisions; nil counts nothing.
	Downloads    Downloads
	ProbeMetrics ProbeCounter
	// Refusals records the refusals of the delivery rules answered to clients (remote-curation.md R-CUR-004): the event, the metric and
	// the count in the request list. nil records none.
	Refusals *rulestore.Recorder
	// Sidecars keep the checksum files a format's route takes beside a file (storage.md R-STOR-010, Ingestor.DeclareChecksum) and
	// check those sent before their file in its commit, for SidecarTTL (storage.sidecars.pending_ttl). nil takes none: a declaring
	// format's checksum upload is an internal error and a commit checks none.
	Sidecars   SidecarOps
	SidecarTTL time.Duration
	Log        *slog.Logger
}

// SidecarOps is the part of the item store that keeps checksum files (storage.md R-STOR-010); *items.Store implements it.
type SidecarOps interface {
	DeclareSidecar(ctx context.Context, spec items.SidecarSpec) (items.SidecarResult, error)
	ApplyPendingSidecars(ctx context.Context, tx meta.Tx, it items.Ref, uploader string, ttl time.Duration, sp *items.Spooled) error
}

var _ SidecarOps = (*items.Store)(nil)

// Host implements formats.Host.
type Host struct {
	o  Options
	pr *probes
}

var _ formats.Host = (*Host)(nil)

// RecordRefusal implements [formats.Host].
func (h *Host) RecordRefusal(ctx context.Context, rq *formats.Request, rf *rules.Refusal) {
	h.o.Refusals.Refused(ctx, rf, rulestore.RefusalContext{
		Actor: edge.ActorFrom(caller.PrincipalFrom(ctx)), Source: caller.SourceFrom(ctx), Endpoint: rq.Subject.Endpoint,
	})
}

// New creates the host.
func New(o Options) (*Host, error) {
	switch {
	case o.Runner == nil:
		return nil, errs.E(errs.Internal, errs.CodeInternal, "formathost: no transaction runner")
	case o.Decider == nil:
		return nil, errs.E(errs.Internal, errs.CodeInternal, "formathost: no decision point")
	case o.Items == nil:
		return nil, errs.E(errs.Internal, errs.CodeInternal, "formathost: no item store")
	case o.Packages == nil:
		return nil, errs.E(errs.Internal, errs.CodeInternal, "formathost: no package store")
	}
	if o.Formats == nil {
		o.Formats = formats.Lookup
	}
	if o.Renditions == nil {
		o.Renditions = &missCache{}
	}
	h := &Host{pr: newProbes()}
	if o.Remote == nil && o.Engine != nil {
		o.Remote = &remote{h: h, e: o.Engine}
	}
	if o.Remote == nil {
		o.Remote = unsupportedRemote{}
	}
	if o.Resolver == nil {
		o.Resolver = unsupportedResolver{}
	}
	if o.Log == nil {
		o.Log = slog.New(slog.DiscardHandler)
	}
	h.o = o
	return h, nil
}

// Ingest implements [formats.Host].
func (h *Host) Ingest() formats.Ingestor { return ingestor{h: h} }

// Uploads implements [formats.Host]: the upload sessions of R-STOR-011.
func (h *Host) Uploads() formats.UploadSessions {
	if h.o.Uploads == nil {
		return unsupportedUploads{}
	}
	return sessions{h: h, svc: h.o.Uploads}
}

// Items implements [formats.Host].
func (h *Host) Items() formats.ItemStore { return itemStore{h: h} }

// Packages implements [formats.Host].
func (h *Host) Packages() formats.PackageStore { return packageStore{s: h.o.Packages} }

// Remote implements [formats.Host].
func (h *Host) Remote() formats.RemoteFetcher { return h.o.Remote }

// AsksUpstream reports whether the host has a remote engine to ask an upstream with: every host of a client path and of a worker's jobs
// has one, the management host of the role api has none (architecture.md Q-ARCH-301).
func (h *Host) AsksUpstream() bool {
	_, none := h.o.Remote.(unsupportedRemote)
	return !none
}

// Resolver implements [formats.Host].
func (h *Host) Resolver() formats.Resolver { return h.o.Resolver }

// Renditions implements [formats.Host].
func (h *Host) Renditions() formats.RenditionCache { return h.o.Renditions }

// Readings implements [formats.Host].
func (h *Host) Readings() formats.ReadingCache { return h.o.Bindings.Readings() }

// FormatData implements [formats.Host].
func (h *Host) FormatData(id formats.ID) any { return h.o.Bindings.Get(id) }

// RestoredAt implements [formats.Host].
func (h *Host) RestoredAt(ctx context.Context) (time.Time, error) {
	return packages.RestoredAt(ctx, h.o.Runner)
}

// Links implements [formats.Host].
func (h *Host) Links(rq *formats.Request) formats.LinkBuilder {
	template, boundBase := h.protocolBase(rq.Repo.Format)
	l := newLinks(rq, template, boundBase)
	l.origins = h.o.Origins
	return l
}

// protocolBase is the protocol base path template of a registered format, "/api/<id>/{project}/{key}/" or the registry root's
// "/v2/{project}/{key}/", and the path its routes lie below on a host bound to one of its repositories: "/v2/" for the registry root's,
// "/" for a format that declares BoundRegistry (its routes are "v2/…", R-EP-022), "" for every other. The dispatcher only routes a
// request to a registered format.
func (h *Host) protocolBase(id string) (template, boundBase string) {
	if f, ok := h.o.Formats(id); ok {
		d := f.Descriptor()
		switch {
		case d.RegistryRoot:
			return d.ProtocolBasePath, strings.Replace(d.ProtocolBasePath, "{project}/{key}/", "", 1)
		case d.BoundRegistry:
			return d.ProtocolBasePath, "/"
		}
		return d.ProtocolBasePath, ""
	}
	return "/api/" + id + "/{project}/{key}/", ""
}

// coordinate completes a target into the coordinate the decision point decides:
// the repository, its class and format come from the request, so a format names none
// of them (Q-ARCH-189). The request kind is the route's, raised to an artifact for a
// read of a path that the repository's format classifies as content (Q-ARCH-140600).
func (h *Host) coordinate(rq *formats.Request, t formats.Target) authz.Coordinate {
	return coordinateOf(rq, t, h.classifier(rq.Repo.Format))
}

// coordinateOf is coordinate with the Classify of the repository's format; nil for a target that asks no read.
func coordinateOf(rq *formats.Request, t formats.Target, classify func(formats.Path) formats.PathInfo) authz.Coordinate {
	return authz.Coordinate{
		Repository: rq.Repo.Name, Class: rq.Repo.Class, Format: rq.Repo.Format,
		Kind: formats.DecisionKind(rq.Route, t, classify), Path: t.Path, Package: t.Package, Version: t.Version, Actions: t.Actions,
		Addressed: rq.Addressed(), Part: t.Part,
	}
}

// classifier is the Classify of a registered format, nil for another.
func (h *Host) classifier(format string) func(formats.Path) formats.PathInfo {
	if f, known := h.o.lookup(format); known {
		return f.Classify
	}
	return nil
}

// WikiReadable implements [formats.Host]: authz.Decider.WikiReadableOn on the request's index (R-AUTHZ-034). It is a
// question, so nothing is audited or counted, and the repository's include and exclude patterns apply as they do to a read of
// the package.
func (h *Host) WikiReadable(ctx context.Context, rq *formats.Request, t formats.Target) bool {
	notePackage(ctx, rq, t.Package) // a decision of the response's package (R-BAS-081)
	wiki := t
	wiki.Part, wiki.Actions = authz.PartWiki, []formats.Action{formats.ActionRead}
	c := h.coordinate(rq, wiki)
	if !h.o.Decider.WikiReadableOn(rq.Index, rq.Subject, c) {
		bastionmain.NoteUnknown(ctx) // a refusal is never a negative entry (R-BAS-013)
		return false
	}
	if !h.admits(rq, t) {
		bastionmain.NoteUnknown(ctx)
		return false
	}
	return true
}

// ReadableAnonymously implements [formats.Host]: edge.AnonymousReadable of the repository the client addressed (rq.Addressed, the
// virtual repository of a member's request) on the request's index, endpoint and Bastion, the question the client setup asks for its
// RequiresAuth. A failure to decide answers false: the client is told to send its credential.
func (h *Host) ReadableAnonymously(ctx context.Context, rq *formats.Request) bool {
	keys, err := edge.AnonymousReadable(ctx, h.o.Decider, rq.Index, rq.Subject, []qname.Repo{rq.Addressed()})
	return err == nil && len(keys) == 1
}

// Authorize implements [formats.Host]: the decision on the request's index, then
// the repository's include and exclude patterns (R-REPO-005) on the package name
// or the path, as the format's pattern subject says. A hidden or refused target
// is the error of R-AUTHZ-016; a pattern refusal is a missing resource for a read
// and 403 not_admitted for a write, the order the generic layer keeps. The anonymous
// subject on an endpoint that admits no request without a credential is refused as
// unauthenticated before the decision: the start of a login is all it reaches there
// (R-AUTH-037, Q-AUTH-3980).
func (h *Host) Authorize(ctx context.Context, rq *formats.Request, t formats.Target) error {
	notePackage(ctx, rq, t.Package) // allowed or refused, a decision of the response's package (R-BAS-081)
	if rq.Subject.Anonymous && edge.ClosedToAnonymous(ctx) {
		bastionmain.NoteUnknown(ctx)
		return authz.Unauthenticated()
	}
	c := h.coordinate(rq, t)
	d := h.o.Decider.DecideOn(ctx, rq.Index, rq.Subject, c)
	if !d.Allowed() {
		bastionmain.NoteUnknown(ctx) // a refusal is never a negative entry (R-BAS-013)
		return d.Err()
	}
	if !h.admits(rq, t) {
		bastionmain.NoteUnknown(ctx)
		if writes(t.Actions) {
			return errs.E(errs.Forbidden, errs.CodeNotAdmitted, "The package is not admitted by the include and exclude patterns of the repository.")
		}
		return authz.NotFound()
	}
	if name := h.claimedName(rq, t); name != "" {
		// R-REPO-025 step 2: a name a global claim covers is not asked of a remote
		// repository, whatever its cache holds, and the answer is a missing resource.
		refused, err := h.o.Refusal.RemoteRefused(ctx, *rq.Repo, name, nil)
		if err != nil {
			return err
		}
		if refused {
			bastionmain.NoteUnknown(ctx)
			return authz.NotFound()
		}
	}
	if st := stateOf(rq); st != nil {
		if writes(t.Actions) {
			st.allow(c, d)
		} else if t.Version != "" {
			st.noteRead(t.Package, t.Version)
		}
		st.allowRead(c)
	}
	return nil
}

// PathsAllowed implements [formats.Host] with the listing form of Authorize: the decision (authz.PathsAllowedOn) on the request's index with
// the coordinate of each path completed by the format's Classify, then the repository's include and exclude patterns and, on a remote
// repository, the refusal of a name a global claim covers, for each path as Authorize applies them; it writes no audit event.
func (h *Host) PathsAllowed(ctx context.Context, rq *formats.Request, a formats.Action, paths []string) ([]bool, error) {
	decide, err := h.PathsDecision(ctx, rq, a)
	if err != nil {
		return nil, err
	}
	return decide(paths)
}

// PathsDecision implements [formats.Host]: PathsAllowed with the claims of a remote repository read before it returns. The decision point
// decides on the request's index and the patterns are the repository's row, so the function it returns asks the database for nothing.
func (h *Host) PathsDecision(ctx context.Context, rq *formats.Request, a formats.Action) (func(paths []string) ([]bool, error), error) {
	refused, err := h.claimRefusals(ctx, rq, a)
	if err != nil {
		return nil, err
	}
	var classify authz.Classifier
	if f, known := h.o.lookup(rq.Repo.Format); known {
		classify = func(p string) (string, string) {
			info := f.Classify(formats.Path{Path: p})
			return info.Package, info.Version
		}
	}
	base := h.coordinate(rq, formats.Target{})
	return func(paths []string) ([]bool, error) {
		notePaths(ctx, rq, paths, classify)
		out, err := h.o.Decider.PathsAllowedOn(ctx, rq.Index, rq.Subject, base, a, paths, classify)
		if err != nil {
			return nil, err
		}
		h.rules(rq, a, paths, out, classify, refused)
		if slices.Contains(out, false) {
			bastionmain.NoteUnknown(ctx) // a path refused as Authorize refuses one: a 404 of the request is never absent (R-BAS-013)
		}
		return out, nil
	}, nil
}

// claimRefusals is the refusal of the names a global claim covers, for the listing form of the action a; nil where no name is asked for
// one (claimedName).
func (h *Host) claimRefusals(ctx context.Context, rq *formats.Request, a formats.Action) (func(name string) bool, error) {
	if !h.asksClaims(rq, []formats.Action{a}) {
		return nil, nil
	}
	return h.o.Refusal.RemoteRefusals(ctx, *rq.Repo, nil)
}

// notePackage notes the package a decision of the request names. A member of a virtual repository whose names have two spellings decides
// its own one name of an image, `library/nginx`, for a client that typed either: its decision is noted as one of either, and the package
// is the name the client typed, whatever members the repository has (bastion.md R-BAS-081, formats/oci.md Q-OCI-29060).
func notePackage(ctx context.Context, rq *formats.Request, pkg string) {
	if !bastionmain.NotesPackages(ctx) {
		return
	}
	if rq.Addressed() != rq.Repo.Name {
		if canonical, other := rq.Repo.Spellings(pkg); other != "" {
			bastionmain.NotePackageEither(ctx, canonical, other)
			return
		}
	}
	bastionmain.NotePackage(ctx, pkg)
}

// notePaths notes each path of a listing decision as a decision of the response's package, in the package classify places it in,
// none without a classifier (R-BAS-081). Only a recognized Bastion request records them.
func notePaths(ctx context.Context, rq *formats.Request, paths []string, classify authz.Classifier) {
	if !bastionmain.NotesPackages(ctx) {
		return
	}
	for _, p := range paths {
		pkg := ""
		if classify != nil {
			pkg, _ = classify(p)
		}
		notePackage(ctx, rq, pkg)
	}
}

// rules narrows out (what the decision point allowed, or everything) by the repository's patterns and the refusal of a claimed name,
// which refused decides, each name once.
func (h *Host) rules(rq *formats.Request, a formats.Action, paths []string, out []bool, classify authz.Classifier, refused func(name string) bool) {
	actions := []formats.Action{a}
	seen := map[string]bool{}
	for i, p := range paths {
		if !out[i] {
			continue
		}
		t := formats.Target{Path: p, Actions: actions}
		if classify != nil {
			t.Package, _ = classify(p)
		}
		if !h.admits(rq, t) {
			out[i] = false
			continue
		}
		if name := h.claimedName(rq, t); name != "" {
			r, known := seen[name]
			if !known {
				r = refused(name)
				seen[name] = r
			}
			out[i] = !r
		}
	}
}

// removalAllowed decides `delete` on every file a removal of the request takes - the files of a folder the format names
// included - for the request's subject, with the listing form of the decision, on the index the request decides on (the
// commit-time decision's, Host.Write). The first file that is refused refuses the whole removal with that file's
// refusal, which the decision point records as Authorize records any (Q-AUTHZ-257): a format that removes a folder
// cannot take a file of it the caller could not delete through /files/. The guard of a storage hook's cascade (cascadeAllowed)
// refuses the same way.
func (h *Host) removalAllowed(ctx context.Context, rq *formats.Request, files []string) error {
	if len(files) == 0 {
		return nil
	}
	ok, err := h.PathsAllowed(ctx, rq, formats.ActionDelete, files)
	if err != nil {
		return err
	}
	for i, allowed := range ok {
		if allowed {
			continue
		}
		t := formats.Target{Path: files[i], Actions: []formats.Action{formats.ActionDelete}}
		if f, known := h.o.lookup(rq.Repo.Format); known {
			info := f.Classify(formats.Path{Path: files[i]})
			t.Package, t.Version = info.Package, info.Version
		}
		if err := h.Authorize(ctx, rq, t); err != nil {
			return err
		}
		return errs.E(errs.Forbidden, errs.CodeForbidden, "The removal would also take "+files[i]+", which the caller may not delete.")
	}
	return nil
}

// CheckOwnership implements [formats.Host]: the ownership rule on the request's index and
// subject, read-only and before the body. A host with no ownership rule bound refuses, as the
// claim in the commit does.
func (h *Host) CheckOwnership(ctx context.Context, rq *formats.Request, t formats.Target, w formats.OwnershipWrite) error {
	if h.o.Ownership == nil {
		return errs.E(errs.Internal, errs.CodeInternal, "Package ownership is not wired on this replica; the write is refused.")
	}
	return h.o.Ownership.Precheck(ctx, OwnershipCheck{Index: rq.Index, Subject: rq.Subject, Coordinate: h.coordinate(rq, t), Write: w})
}

// patternSubject returns what the repository's patterns are matched against for a
// target: the package name when the format's patterns match names, else the path.
// Nothing to match is a repository-level target.
func (h *Host) patternSubject(rq *formats.Request, t formats.Target) (string, bool) {
	if f, ok := h.o.Formats(rq.Repo.Format); ok && f.Descriptor().PatternSubject == formats.SubjectName {
		return t.Package, t.Package != ""
	}
	return t.Path, t.Path != ""
}

// admits applies the repository's include and exclude patterns (R-REPO-005) to a target; one without the subject they match is admitted. A
// write to a virtual repository is one of its deployment target, so the patterns read the name as the target does.
func (h *Host) admits(rq *formats.Request, t formats.Target) bool {
	subject, ok := h.patternSubject(rq, t)
	if !ok {
		return true
	}
	if writes(t.Actions) {
		if target, ok := rq.Repo.DeployTarget(); ok {
			return rq.Repo.AdmitsFor(target, subject)
		}
	}
	return rq.Repo.Admits(subject, false)
}

// claimedName is the name the refusal of a globally claimed name (R-REPO-023) is asked about for a target: its package, or for a target
// that names none the routing name the format derives for its path (R-REPO-003). Empty where nothing is asked: a write, a repository that
// is not remote, a path without either name, a host without the refusal.
func (h *Host) claimedName(rq *formats.Request, t formats.Target) string {
	if !h.asksClaims(rq, t.Actions) {
		return ""
	}
	if t.Package != "" || t.Path == "" {
		return t.Package
	}
	f, ok := h.o.lookup(rq.Repo.Format)
	if !ok {
		return ""
	}
	return f.Classify(formats.Path{Path: t.Path}).RoutingName
}

// asksClaims reports whether the refusal of a claimed name applies to the actions of the request at all: a read of a remote repository, on
// a host with the refusal.
func (h *Host) asksClaims(rq *formats.Request, as []formats.Action) bool {
	return rq.Repo.Class == repository.Remote && h.o.Refusal != nil && !writes(as)
}

// writes reports whether any action changes state.
func writes(as []formats.Action) bool {
	for _, a := range as {
		switch a {
		case formats.ActionDeploy, formats.ActionOverwrite, formats.ActionDelete, formats.ActionManage:
			return true
		}
	}
	return false
}

// Write implements [formats.Host]. The allowed write decisions of the request are
// decided again on the index of this moment before the transaction opens
// (R-AUTHZ-015, Q-ARCH-225) and recorded in the transaction, as the generic layer
// records them (R-AUTHZ-029).
func (h *Host) Write(ctx context.Context, rq *formats.Request, fn func(tx formats.Tx, w formats.PackageWriter) error) error {
	if err := h.recheck(ctx, rq); err != nil {
		return err
	}
	err := h.o.Runner.InTx(ctx, func(tx meta.Tx) error {
		w, err := h.o.writerFor(tx, rq, rq.Repo.Format)
		if err != nil {
			return err
		}
		if rm, ok := h.o.Items.(ItemRemover); ok {
			w.(*writer).d.remove = rm
		}
		w.(*writer).d.guard = func(ctx context.Context, paths []string) error { return h.cascadeAllowed(ctx, rq, paths) }
		w.(*writer).d.check = func(ctx context.Context, files []string) error { return h.removalAllowed(ctx, rq, files) }
		if err := fn(tx, w); err != nil {
			return err
		}
		return stateOf(rq).record(ctx, tx, h.o.Decider, rq.Subject)
	})
	if err == nil {
		stateOf(rq).tellInFront(rq)
	}
	return err
}

// cascadeAllowed is the guard of a removal a request makes: every path a storage hook is about to remove besides the ones the request
// named is decided for `delete` for the request's subject, with the listing form of the decision, and the first that is refused refuses
// the whole removal. The cascade of a hook is thereby held to the same grants as the removal of its own items: the check and the
// removal are one list (Q-OCI-76). The refusal is the one of removalAllowed, recorded by the decision point as every refusal of a
// write is, so a refused cascade and a refused file of a folder answer and audit alike (Q-AUTHZ-257).
func (h *Host) cascadeAllowed(ctx context.Context, rq *formats.Request, paths []string) error {
	return h.removalAllowed(ctx, rq, paths)
}
