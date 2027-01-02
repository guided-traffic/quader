package formathost

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"time"

	"github.com/guided-traffic/quader/internal/api/edge"
	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/bastionmain"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/limits"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/proxy"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/workmem"
)

// RemoteEngine is the remote engine as the host uses it; *proxy.Engine implements it.
type RemoteEngine interface {
	Metadata(ctx context.Context, rq proxy.Request) (*proxy.Document, error)
	Artifact(ctx context.Context, rq proxy.Request, w http.ResponseWriter, r *http.Request) error
	Cached(ctx context.Context, rq proxy.Request) (items.Item, bool, error)
	EnsureCurrent(ctx context.Context, rq proxy.Request, restoredAt time.Time) (*proxy.Document, proxy.Currency, error)
	EntryState(ctx context.Context, repoID int64, path string) (proxy.EntryState, error)
	Exchange(ctx context.Context, rem proxy.Remote, req *http.Request, caller proxy.CallerFacts) (*http.Response, error)
	Query(ctx context.Context, rq proxy.QueryRequest) (*proxy.QueryResponse, error)
	IntegrityMismatch(ctx context.Context, rq proxy.Request, sha256 []byte)
	DownloadRefused(ctx context.Context, rq proxy.Request, err error)
}

var _ RemoteEngine = (*proxy.Engine)(nil)

// remote is the RemoteFetcher the formats see (C-4): a thin wrapper over the remote
// engine. It builds the engine's request from the format's request, adapts the
// format's RemoteAdapter to the engine's (Q-ARCH-200) and computes the populate check
// from the request's subject, index and endpoint, so a format cannot set it
// (R-AUTHZ-008, R-EP-019).
//
// The wrapper decides nothing the format has not asked for: the format authorizes
// the target with Host.Authorize first (R-REPO-025 steps 1 to 3), and the wrapper
// does not repeat it, so one request leaves one decision in the audit trail.
type remote struct {
	h *Host
	e RemoteEngine
}

var _ formats.RemoteFetcher = (*remote)(nil)

// Metadata implements [formats.RemoteFetcher].
func (r *remote) Metadata(ctx context.Context, rq *formats.Request, p formats.Path, variant string) (*formats.RemoteDocument, error) {
	if err := r.handsOut(rq, p); err != nil {
		return nil, err
	}
	preq, err := r.request(ctx, rq, p, variant, proxy.Metadata)
	if err != nil {
		return nil, err
	}
	d, err := r.e.Metadata(ctx, preq)
	return r.document(ctx, rq, d, err)
}

// MetadataSince implements [formats.RemoteFetcher]: Metadata by the engine's restore bound (Q-NPM-13). The discovery of a pass takes the
// start of its attempt for it.
func (r *remote) MetadataSince(ctx context.Context, rq *formats.Request, p formats.Path, variant string, since time.Time) (*formats.RemoteDocument, error) {
	doc, _, err := r.since(ctx, rq, p, variant, since)
	return doc, err
}

// since is MetadataSince with the engine's document, which has the upstream's validators.
func (r *remote) since(ctx context.Context, rq *formats.Request, p formats.Path, variant string, since time.Time) (*formats.RemoteDocument, *proxy.Document, error) {
	if err := r.handsOut(rq, p); err != nil {
		return nil, nil, err
	}
	preq, err := r.request(ctx, rq, p, variant, proxy.Metadata)
	if err != nil {
		return nil, nil, err
	}
	d, _, err := r.e.EnsureCurrent(ctx, preq, since)
	doc, err := r.document(ctx, rq, d, err)
	return doc, d, err
}

// artifactFlow marks the context of an artifact's request: the documents the format's gate reads for it are not refused by the delivery
// rules, which decide the artifact itself, at step 5a for a miss and at the serve point for a stored one (R-CUR-003, Q-CUR-7), so that a
// stored infected file of a refused version answers malware_found and the refusal names the version.
type artifactFlow struct{}

// lostGate is in the context of the format's gate for an artifact the engine is about to fetch: to the gate the cache tier answers that
// artifact, of that repository, as not stored where its object is lost, so that the format prepares its fetch as any other's (Q-REPO-202),
// and notes it in met.
type lostGate struct {
	repo, path string
	met        atomic.Bool
}

type lostGateKey struct{}

func (g *lostGate) in(ctx context.Context) context.Context {
	return context.WithValue(ctx, lostGateKey{}, g)
}

// Artifact implements [formats.RemoteFetcher].
func (r *remote) Artifact(ctx context.Context, rq *formats.Request, p formats.Path, expected formats.Digests, w http.ResponseWriter) error {
	return r.artifact(ctx, rq, p, expected, w, toClient)
}

// artifact is Artifact, and for another audience than the client the fetch of [remote.FetchOwn]: w is then the host's own writer, and
// nothing records a download.
func (r *remote) artifact(ctx context.Context, rq *formats.Request, p formats.Path, expected formats.Digests, w http.ResponseWriter, to audience) error {
	if err := r.handsOut(rq, p); err != nil {
		return err
	}
	ctx = context.WithValue(ctx, artifactFlow{}, true)
	if r.h.gatesDownload(rq, rq.Repo.Format, p.Path) {
		bastionmain.NoteDownload(ctx) // before the engine admits the miss, as the serve point before it admits the hit (Q-BAS-96610)
	}
	preq, err := r.request(ctx, rq, p, "", proxy.Artifact)
	if err != nil {
		return err
	}
	undecided := false // the rules cannot decide the file before its own control data was read
	if expected.SHA256 == nil && expected.SHA512 == nil && expected.SHA1 == nil && expected.MD5 == nil {
		// The format's marks and the digests its metadata announces (BeforeArtifact). A cached artifact is read first, in one
		// statement with the rows the gate decides on, so that the hit costs no second one (R-ARCH-027): the gate works on
		// those rows and the engine serves the item it read.
		hit, cached, herr := r.e.Cached(ctx, preq)
		if herr != nil && !errs.ContentLost(herr) { // a lost item is a miss here: the engine fills it again (Q-REPO-202)
			noteRemote(rq, herr)
			return herr
		}
		if err = r.decideStored(ctx, rq, p, &preq, &hit, cached, herr != nil); err != nil {
			return err
		}
		if cached {
			// A cached artifact is served without asking the upstream, whatever it deleted since (R-REPO-029, Q-REPO-494): the gate
			// decides on the rows read with the item. A format's switch may make the gate revalidate first (npm's
			// serveRemovedVersions false, R-NPM-026).
			var facts formats.ServeFacts
			if expected, facts, err = r.gateWith(ctx, rq, p, hit.Facts); err != nil {
				noteRemote(rq, err)
				return err
			}
			if facts.Refreshed {
				// The gate asked the upstream after the lookup: the item, its entry and the verdict of the scanning are read
				// again by the engine before anything is served.
				preq.Hit = nil
			} else {
				hit.Facts = facts
				preq.Hit = &hit
			}
			if u := r.fileUndelivered(ctx, rq, p, facts); u != nil {
				preq.Undelivered = u // a lost item is filled again only for a version the rules deliver
			}
		} else if preq.Undelivered != nil {
			// Step 5a for an artifact that is not stored (R-CUR-003): refused before the format's gate reads a document of it from the
			// upstream, so no upstream request is made for a version the rules do not deliver.
			noteRemote(rq, preq.Undelivered)
			return preq.Undelivered
		} else {
			var facts formats.ServeFacts
			gate := &lostGate{repo: rq.Repo.ID, path: p.Path}
			if expected, facts, err = r.gateWith(gate.in(ctx), rq, p, formats.ServeFacts{}); err == nil {
				if err = r.fileUndelivered(ctx, rq, p, facts); rules.IsPackageUnknown(err) && reads(&preq, rq) {
					undecided, err = true, nil
				}
			} else if gate.met.Load() {
				err = errs.LostUnfilled(herr, err, preq.Mode == proxy.Normal)
			}
			if err != nil {
				noteRemote(rq, err)
				return err
			}
		}
	}
	preq.Expected = proxy.Digests{SHA256: expected.SHA256, SHA512: expected.SHA512, SHA1: expected.SHA1, MD5: expected.MD5}
	// Where the malware gate is strict, the fill is held and its body reaches no client before its verdict (R-MAL-015); a body the
	// engine gives its client itself, streamed or unstored, passes only as the gate decides on its digest's row (R-MAL-013, Q-REPO-726).
	if preq.HoldFill, err = r.h.holdFill(ctx, rq, p.Path); err != nil {
		return err
	}
	if preq.BodyGate, err = r.h.bodyGate(ctx, rq, p.Path); err != nil {
		return err
	}
	if undecided || r.waitsForFile(ctx, &preq, rq, p) {
		holdUndecided(&preq, rq, p.Path)
	}
	preq.Serve = func(ctx context.Context, w http.ResponseWriter, it items.Item) error {
		fi := itemOf(rq.RepoRef(), it)
		return itemStore{r.h}.serve(ctx, rq, w, fi, formats.ServeStored, to)
	}
	// The headers edge.ServeItem gives a stored answer that do not depend on the body, for the
	// answer the engine streams while it fetches (Q-NUGET-86).
	preq.Headers = func(h http.Header) {
		h.Set("Accept-Ranges", "bytes")
		h.Set("Cache-Control", edge.CacheControl(rq.Request))
	}
	// The first answer of a miss, given to its client from the transfer, is a download as much as the stored answers after it
	// (R-STOR-015, Q-REPO-331), and so is a body the engine did not store (Q-REPO-605). A file the format reads itself is nobody's.
	counted := to == toClient && r.h.countsDownload(ctx, rq, p.Path)
	if counted {
		preq.Streamed = func(ctx context.Context, d proxy.Delivered) { r.h.o.Items.Served(ctx, r.h.deliveredEvent(ctx, rq, d)) }
	}
	if to != toStore { // nobody reads it, so a request that waits for the fill is answered once the file is stored
		preq.Arriving = r.h.arriving(rq, p.Path, preq.Remote.ID())
	}
	// A body the engine does not store (a pass-through, a held fill the object store refused) counts nothing, and its status line
	// carries no Quader-Bastion-Counted (Q-BAS-576).
	if to == toClient { // an own fetch is no answer, so it says nothing of the one the request gets
		preq.Uncounted = bastionmain.NoteUnstored
	}
	// The first answer of a miss is a download counted once its body is complete (Streamed above), and a hit is the item
	// store's serve: through a Bastion the status line of either carries Quader-Bastion-Counted (R-BAS-059, Q-BAS-186).
	if counted {
		w = bastionmain.CountingWriter(rq.Request, w)
	}
	err = r.e.Artifact(ctx, preq, w, rq.Request)
	noteRemote(rq, err)
	return err
}

// handsOut is requestState.handsOut for a path of the remote repository the request is on.
func (r *remote) handsOut(rq *formats.Request, p formats.Path) error {
	return stateOf(rq).handsOut(rq.Repo.Name, p.Path, r.h.classifier(rq.Repo.Format))
}

// deliveredEvent is the download of a body the remote engine gave its client from the transfer (proxy.Request.Streamed). A stored
// body counts on its item; one the engine did not store (a pass-through, a commit the object store refused) is recorded in the audit
// trail with its path, digest and size and counts on no item, since none holds it (Q-REPO-605).
func (h *Host) deliveredEvent(ctx context.Context, rq *formats.Request, d proxy.Delivered) items.ServedEvent {
	return items.ServedEvent{
		Item: d.Item, Actor: edge.ActorFrom(caller.PrincipalFrom(ctx)), Source: caller.SourceFrom(ctx),
		Endpoint: rq.Subject.Endpoint, CountStats: d.Stored, Unit: h.downloadUnit(rq, d.Item.Path),
	}
}

// noteRemote tells the marking of a Bastion request what an answer of the remote engine means (R-BAS-013): a
// NotFound the engine marked absent is a lookup that found the item missing for every subject, any other
// NotFound (not cached offline, only-if-cached, a gone package, a format's gate) is a 404 that proves nothing.
func noteRemote(rq *formats.Request, err error) {
	switch {
	case err == nil:
	case errs.IsAbsent(err):
		bastionmain.NoteMissing(rq.Context())
	case errs.KindOf(err) == errs.NotFound:
		bastionmain.NoteUnknown(rq.Context())
	}
}

// gate asks the format's remote adapter (BeforeArtifact) whether the request may have the artifact
// and which digests are announced for it.
func (r *remote) gate(ctx context.Context, rq *formats.Request, p formats.Path) (formats.Digests, error) {
	d, _, err := r.gateWith(ctx, rq, p, formats.ServeFacts{})
	return d, err
}

// gateWith is gate for a caller that holds the rows the lookup of the cached artifact read (have): an adapter that decides on
// them ([formats.FactsGate]) asks for nothing, and returns the facts the serve check of the artifact is to use. Its 404 after a document
// the object store did not take is that document's refusal (Q-REPO-15560).
func (r *remote) gateWith(ctx context.Context, rq *formats.Request, p formats.Path, have formats.ServeFacts) (formats.Digests, formats.ServeFacts, error) {
	f, ok := r.h.o.Formats(rq.Repo.Format)
	if !ok || f.Remote() == nil {
		return formats.Digests{}, have, nil
	}
	var d formats.Digests
	facts := have
	err := formats.GateOverUnstored(ctx, func(ctx context.Context) (err error) {
		if g := formats.RemoteCapabilities(formats.ID(rq.Repo.Format)).Gate; g != nil {
			d, facts, err = g.BeforeArtifactWith(ctx, r.h, rq, p, have)
			return err
		}
		d, err = f.Remote().BeforeArtifact(ctx, r.h, rq, p)
		return err
	})
	return d, facts, err
}

// Gate implements [formats.RemoteFetcher]: the format's BeforeArtifact for a request addressed to
// a remote repository, the check a remote member of a virtual repository meets before its cached
// artifact is served. A format without a gate allows everything.
func (r *remote) Gate(ctx context.Context, rq *formats.Request, p formats.Path) error {
	_, err := r.gate(ctx, rq, p)
	return err
}

// GateWith implements [formats.RemoteFetcher]: Gate for a cached artifact whose item was read with the rows of the format's
// serve check.
func (r *remote) GateWith(ctx context.Context, rq *formats.Request, p formats.Path, have formats.ServeFacts) (formats.ServeFacts, error) {
	_, facts, err := r.gateWith(ctx, rq, p, have)
	return facts, err
}

// IntegrityMismatch implements [formats.RemoteFetcher]: the engine writes the security event for the request it builds of rq, with
// the caller's actor, source and endpoint. A request that is no remote's records nothing.
func (r *remote) IntegrityMismatch(ctx context.Context, rq *formats.Request, p formats.Path, sha256 []byte) {
	preq, err := r.request(ctx, rq, p, "", proxy.Artifact)
	if err != nil {
		r.h.o.Log.Warn("the integrity mismatch of a stored artifact could not be recorded", "path", p.Path, "error", err)
		return
	}
	r.e.IntegrityMismatch(ctx, preq, sha256)
}

// DownloadRefused implements [formats.RemoteFetcher]: the engine records the failed download for the request it builds of rq. A request that is
// no remote's records nothing.
func (r *remote) DownloadRefused(ctx context.Context, rq *formats.Request, p formats.Path, refusal error) {
	preq, err := r.request(ctx, rq, p, "", proxy.Artifact)
	if err != nil {
		r.h.o.Log.Warn("a download the format refused could not be recorded", "path", p.Path, "error", err)
		return
	}
	r.e.DownloadRefused(ctx, preq, refusal)
}

// MayAsk implements [formats.RemoteFetcher]: the engine's own check before a refresh (its mode, the populate check), without a request.
func (r *remote) MayAsk(ctx context.Context, rq *formats.Request, p formats.Path) bool {
	preq, err := r.request(ctx, rq, p, "", proxy.Metadata)
	return err == nil && preq.Mode == proxy.Normal && preq.Populate != nil && preq.Populate.May(ctx)
}

// Cached implements [formats.RemoteFetcher].
func (r *remote) Cached(ctx context.Context, rq *formats.Request, p formats.Path) (formats.Item, bool, error) {
	preq, err := r.request(ctx, rq, p, "", proxy.Artifact)
	if err != nil {
		return formats.Item{}, false, err
	}
	it, ok, err := r.e.Cached(ctx, preq)
	if g, gated := ctx.Value(lostGateKey{}).(*lostGate); gated && g.repo == rq.Repo.ID && g.path == p.Path && errs.ContentLost(err) {
		g.met.Store(true)
		return formats.Item{}, false, nil
	}
	if err != nil || !ok {
		return formats.Item{}, false, err
	}
	return itemOf(rq.RepoRef(), it), true, nil
}

// EnsureCurrent implements [formats.RemoteFetcher].
func (r *remote) EnsureCurrent(ctx context.Context, rq *formats.Request, p formats.Path, variant string) (*formats.RemoteDocument, formats.Currency, error) {
	if err := r.handsOut(rq, p); err != nil {
		return nil, 0, err
	}
	preq, err := r.request(ctx, rq, p, variant, proxy.Metadata)
	if err != nil {
		return nil, 0, err
	}
	restored, err := r.h.RestoredAt(ctx)
	if err != nil {
		return nil, 0, err
	}
	d, cur, err := r.e.EnsureCurrent(ctx, preq, restored)
	doc, err := r.document(ctx, rq, d, err)
	if err != nil {
		return nil, 0, err
	}
	return doc, currency(cur), nil
}

// EntryState implements [formats.RemoteFetcher].
func (r *remote) EntryState(ctx context.Context, rq *formats.Request, p formats.Path) (formats.EntryState, error) {
	st, err := r.e.EntryState(ctx, rq.RepoRef().ID, p.Path)
	if err != nil {
		return formats.EntryState{}, err
	}
	return formats.EntryState{Stored: st.Stored, GoneAt: st.GoneAt}, nil
}

// Exchange implements [formats.RemoteFetcher]: one request through the repository's
// upstream client, outside the cache (R-NPM-038).
func (r *remote) Exchange(ctx context.Context, rq *formats.Request, x formats.Exchange) (*http.Response, error) {
	rem, err := proxy.NewRemote(*rq.Repo)
	if err != nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "The repository is not a usable remote repository.", errs.WithCause(err))
	}
	base := x.Base
	if base == nil {
		if base, err = url.Parse(rem.Settings.URL); err != nil {
			return nil, errs.E(errs.Internal, errs.CodeInternal, "The upstream URL of the repository does not parse.", errs.WithCause(err))
		}
	}
	req, err := http.NewRequestWithContext(ctx, x.Method, base.JoinPath(x.Path).String(), bytes.NewReader(x.Body))
	if err != nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "", errs.WithCause(err))
	}
	if x.Header != nil {
		req.Header = x.Header.Clone()
	}
	pr := principalOf(ctx)
	resp, err := r.e.Exchange(ctx, rem, req, proxy.CallerFacts{
		Principal: pr.ID, Actor: edge.ActorFrom(pr), Source: caller.SourceFrom(ctx), Endpoint: rq.Subject.Endpoint,
	})
	if errors.Is(err, proxy.ErrOffline) {
		return nil, formats.ErrOffline
	}
	return resp, err
}

func currency(c proxy.Currency) formats.Currency {
	switch c {
	case proxy.Current:
		return formats.Current
	case proxy.Revalidated:
		return formats.Revalidated
	}
	return formats.Unknown
}

// alwaysVerify says whether the digests the format announces for p bind the fill whatever the checksum policy says: for every
// path of a format whose protocol addresses artifacts by digest, and for a path whose name is its digest (R-REPO-041, R-DEB-021).
func alwaysVerify(f formats.Format, p formats.Path) bool {
	d := f.Descriptor()
	return digestsBind(d, formats.RemoteCapabilities(d.ID), p)
}

func digestsBind(d formats.Descriptor, caps formats.RemoteCaps, p formats.Path) bool {
	return d.VerifyAnnouncedDigests || (caps.Digests != nil && caps.Digests.AddressedByDigest(p))
}

// formatChecked says whether the format's own fill check is the judge of the checksum policy require for the artifact at p (R-REPO-041):
// for every artifact of a format that binds its fills to digests it records itself, and for a hooked one the format holds to a digest
// announced for another file ([formats.FillBinder]). A staged or unlisted one is never bound: its hook does not read the bytes on every road.
func formatChecked(f formats.Format, p formats.Path) bool {
	d := f.Descriptor()
	return fillChecked(d, formats.RemoteCapabilities(d.ID), p)
}

func fillChecked(d formats.Descriptor, caps formats.RemoteCaps, p formats.Path) bool {
	if d.ChecksumFormatChecked {
		return true
	}
	return caps.FillBinds != nil && caps.FillBinds.BindsFill(p) && caps.Fill.InspectsFill(p) &&
		(caps.FillStaged == nil || !caps.FillStaged.InspectsStagedFill(p)) &&
		(caps.FillUnlisted == nil || !caps.FillUnlisted.InspectsUnlistedFill(p))
}

// digestFixed says whether the address p fixes the digest the format announces for it ([formats.DigestAddressed]): the withheld tail
// of its fill then leaves at verification, before the commit (R-REPO-078 rule 2).
func digestFixed(f formats.Format, p formats.Path) bool {
	caps := formats.RemoteCapabilities(f.Descriptor().ID)
	return caps.Digests != nil && caps.Digests.AddressedByDigest(p)
}

// downloadUnitOf is the engine's form of a format's download unit (operations-and-observability.md R-OPS-049, R-OPS-053).
func downloadUnitOf(u formats.DownloadUnit) proxy.DownloadUnit {
	switch u {
	case formats.DownloadUnitVersion:
		return proxy.UnitVersion
	case formats.DownloadUnitImage:
		return proxy.UnitImage
	}
	return proxy.UnitFile
}

// request builds the engine's request for a path of the addressed repository.
func (r *remote) request(ctx context.Context, rq *formats.Request, p formats.Path, variant string, kind proxy.Kind) (proxy.Request, error) {
	rem, err := proxy.NewRemote(*rq.Repo)
	if err != nil {
		return proxy.Request{}, errs.E(errs.Internal, errs.CodeInternal, "The repository is not a usable remote repository.", errs.WithCause(err))
	}
	f, ok := r.h.o.Formats(rq.Repo.Format)
	if !ok || f.Remote() == nil {
		return proxy.Request{}, errs.E(errs.Internal, errs.CodeInternal, "The format has no remote adapter.")
	}
	info := f.Classify(p)
	pr := principalOf(ctx)
	preq := proxy.Request{
		Remote: rem, Path: p.Path, Variant: variant, Kind: kind, Package: info.Package, Version: info.Version, Mode: modeOf(rq), Addressed: rq.Addressed().String(),
		Facts:         serveKeyOf(rq.RepoRef(), p),
		Adapter:       newAdapter(f, rq.Repo, rq.RepoRef(), r.h.o.Deps),
		AlwaysVerify:  alwaysVerify(f, p),
		DigestFixed:   digestFixed(f, p),
		FormatChecked: formatChecked(f, p),
		MaxBytes:      f.Descriptor().MaxDocumentBytes,
		Unit:          downloadUnitOf(f.Descriptor().DownloadUnit),
		Populate:      &populate{h: r.h, rq: rq, coord: populateCoordinate(rq, info, p)},
		Caller: proxy.CallerFacts{
			Principal: pr.ID, Actor: edge.ActorFrom(pr), Source: caller.SourceFrom(ctx), Endpoint: rq.Subject.Endpoint,
			SpoolKey: spoolKey(ctx, rq.Subject),
		},
	}
	if bg, ok := backgroundFrom(ctx); ok {
		// A pass's request, or a request a format makes through Host.Remote() while it works for the pass (its gate
		// revalidating a package document): a background request of the pass (mirror_host.go). A download ahead is never refused
		// by the rules, and a pass asks only for what they deliver (R-CUR-014, R-CUR-017).
		bg.apply(ctx, &preq, rq, info, p)
		return preq, nil
	}
	if ctx.Value(catalogueFlow{}) != nil {
		// The upstream catalogue's read of a document (catalogue_upstream.go): it stores nothing and shows a package the rules do not
		// deliver marked, so they refuse nothing here (R-CUR-008, R-CUR-009).
		return preq, nil
	}
	if kind == proxy.Artifact || ctx.Value(artifactFlow{}) == nil {
		preq.Undelivered = undelivered(rq, p, info, kind)
	}
	return preq, nil
}

// spoolKey is whose share of the replica's spool a request's fetches and the arriving files it reads count on (storage.md R-STOR-004,
// proxy.CallerFacts.SpoolKey): the uploader's key, so that they count together with the caller's uploads; for a caller without one the
// subject its downloads are limited by, an anonymous caller's address prefix, so that anonymous clients do not share one share; nobody's
// for the installation's own reads.
func spoolKey(ctx context.Context, sub authz.Subject) string {
	c := limits.FromContext(ctx)
	if c != nil && c.Subject.Kind == limits.KindSystem {
		return ""
	}
	if key := sub.UploaderKey(); key != "" || c == nil {
		return key
	}
	return c.Subject.String()
}

func principalOf(ctx context.Context) caller.Principal { return caller.PrincipalFrom(ctx) }

// modeOf reads how the request treats the upstream: the cache view and
// Cache-Control: only-if-cached never contact it (R-REPO-032).
func modeOf(rq *formats.Request) proxy.Mode {
	switch {
	case rq.CacheView:
		return proxy.CacheView
	case onlyIfCached(rq.Request):
		return proxy.OnlyIfCached
	}
	return proxy.Normal
}

func onlyIfCached(r *http.Request) bool {
	for _, v := range r.Header.Values("Cache-Control") {
		for _, d := range strings.Split(v, ",") {
			if strings.EqualFold(strings.TrimSpace(d), "only-if-cached") {
				return true
			}
		}
	}
	return false
}

// formatSettings is the format's member of the repository document.
func formatSettings(config []byte, id formats.ID) json.RawMessage {
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(config, &doc); err != nil {
		return nil
	}
	return doc[string(id)]
}

// document converts the engine's document to the format's, and notes one without rows for the gate that reads it ([formats.NoteUnstored]).
func (r *remote) document(ctx context.Context, rq *formats.Request, d *proxy.Document, err error) (*formats.RemoteDocument, error) {
	if err != nil {
		noteRemote(rq, err)
		return nil, err
	}
	if d != nil && d.Status.Negative {
		// The negative entry stands for an upstream 404 (R-REPO-025): the document is missing for every subject.
		bastionmain.NoteMissing(rq.Context())
	}
	if d == nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "The remote engine returned no document.")
	}
	max := int64(0)
	if f, ok := r.h.o.Formats(rq.Repo.Format); ok {
		max = f.Descriptor().MaxDocumentBytes
	}
	out := &formats.RemoteDocument{
		Digest: d.Digest, Size: d.Size, MediaType: d.MediaType, FetchedAt: d.FetchedAt, ValidatedAt: d.ValidatedAt, ExpiresAt: d.ExpiresAt,
		GoneAt: d.GoneAt, AskedAt: d.AskedAt, OfAnotherAddress: d.OfAnotherAddress, Stale: d.Stale, NotStored: d.NotStored,
		Status: formats.CacheStatus{
			Hit: d.Status.Hit, Stale: d.Status.Stale, Stored: d.Status.Stored, Negative: d.Status.Negative,
			Collapsed: d.Status.Collapsed, TTL: d.Status.TTL, Detail: d.Status.Detail, Header: d.Status.Header(),
		},
	}
	if d.Bytes != nil {
		out.Bytes = func(ctx context.Context) ([]byte, error) {
			if max > 0 && d.Size > max {
				return nil, errs.E(errs.UpstreamFailed, errs.CodeUpstreamItemTooLarge, "The document is larger than the format reads into memory.",
					errs.WithBound(errs.BoundUpstreamDocumentBytes, max, d.Size))
			}
			return d.Bytes(ctx)
		}
	}
	out.Open, out.OpenRange = d.Open, d.OpenRange
	formats.NoteUnstored(ctx, out)
	return out, nil
}

// adapter adapts a format's RemoteAdapter to the engine's for one request.
type adapter struct {
	f        formats.Format
	ra       formats.RemoteAdapter
	repo     *repository.Repository
	ref      formats.RepoRef
	deps     Deps
	settings json.RawMessage
	// caps are the optional interfaces Register found on the format's remote adapter.
	caps formats.RemoteCaps
	// disc is what the discovery document parsed to; nil until [adapter.Discover] bound it.
	disc any
	// data is the format's bound data port of this replica, handed to every call as RemoteContext.Data.
	data any
}

func newAdapter(f formats.Format, repo *repository.Repository, ref formats.RepoRef, deps Deps) *adapter {
	return &adapter{
		f: f, ra: f.Remote(), repo: repo, ref: ref, deps: deps, settings: formatSettings(repo.Config, f.Descriptor().ID),
		caps: formats.RemoteCapabilities(f.Descriptor().ID), data: deps.Bindings.Get(f.Descriptor().ID),
	}
}

var _ proxy.Adapter = (*adapter)(nil)

func (a *adapter) context(base proxy.UpstreamBase) formats.RemoteContext {
	return formats.RemoteContext{Repo: a.repo, Upstream: base.URL, Settings: a.settings, Discovery: a.disc, Data: a.data}
}

// remoteContext is the context of a call that runs without the engine's client at hand: the
// upstream URL is the repository's own.
func (a *adapter) remoteContext() formats.RemoteContext {
	rc := formats.RemoteContext{Repo: a.repo, Settings: a.settings, Discovery: a.disc, Data: a.data}
	if u, err := repoUpstream(a.repo); err == nil {
		rc.Upstream = u
	}
	return rc
}

func (a *adapter) UpstreamRequest(ctx context.Context, b proxy.UpstreamBase, path, variant string) (*http.Request, error) {
	req, err := a.ra.UpstreamRequest(ctx, a.context(b), formats.Path{Path: path}, variant)
	if err != nil || req == nil {
		return req, err
	}
	// The access a format's request of a source needs (formats/terraform.md R-TF-017) is the engine's to apply.
	if sa, ok := formats.SourceAccessOf(req.Context()); ok {
		req = req.WithContext(proxy.WithSourceAccess(req.Context(), proxy.SourceAccess{
			Cleartext: sa.Cleartext, Basic: sa.Basic, SSHKey: sa.SSHKey, Sign: sa.Sign, Region: sa.Region,
			AWS: proxy.AWSKey{ID: sa.AWS.ID, Secret: sa.AWS.Secret, Token: sa.AWS.Token}, Note: sa.Note,
		}))
	}
	return req, nil
}

func (a *adapter) AcceptResponse(path string, resp *http.Response) error {
	// The answer of a source's request hands the format its own access back, which carries its note (formats.SourceAccess.Note).
	if resp.Request != nil {
		if sa, ok := proxy.SourceAccessOf(resp.Request.Context()); ok {
			resp.Request = resp.Request.WithContext(formats.WithSourceAccess(resp.Request.Context(), formats.SourceAccess{
				Cleartext: sa.Cleartext, Sign: sa.Sign, Region: sa.Region, Note: sa.Note,
			}))
		}
	}
	return a.ra.AcceptResponse(formats.Path{Path: path}, resp)
}

func (a *adapter) PrepareFill(ctx context.Context, path, variant string, body io.ReaderAt, size int64) (proxy.Prepared, error) {
	p, err := a.ra.PrepareFill(ctx, a.remoteContext(), formats.Path{Path: path}, variant, body, size)
	if err != nil {
		return proxy.Prepared{}, err
	}
	// A format holds what its Data weighs (formats.RemoteAdapter); the addresses, which it hands out beside, are held here.
	if err := workmem.Hold(ctx, mappingsCost(p.Mappings)); err != nil {
		return proxy.Prepared{}, err
	}
	out := proxy.Prepared{Data: p}
	for _, m := range p.Mappings {
		out.Mappings = append(out.Mappings, proxy.URLMapping{Path: m.Path.Path, Upstream: m.Upstream})
	}
	for _, al := range p.Aliases {
		out.Aliases = append(out.Aliases, al.Path)
	}
	return out, nil
}

// mappingCost is what an address of the URL map costs beside its texts, in the format's list and in the engine's.
const mappingCost = 256

func mappingsCost(list []formats.URLMapping) int64 {
	n := mappingCost * len(list)
	for i := range list {
		n += len(list[i].Path.Path) + len(list[i].Upstream)
	}
	return int64(n)
}

func (a *adapter) OnFill(ctx context.Context, tx meta.Tx, f proxy.FillEvent) (proxy.FillDecision, error) {
	w, err := a.deps.writerForEvent(tx, a.ref, a.repo.Format)
	if err != nil {
		return proxy.FillByFetchTime, err
	}
	prepared, _ := f.Prepared.Data.(formats.Prepared)
	d, err := a.ra.OnFill(ctx, tx, formats.FillEvent{
		Repo: a.ref, Path: formats.Path{Path: f.Path}, Variant: f.Variant, Digest: f.Digest, Replaces: f.Replaces,
		Prepared: prepared, Upstream: f.Upstream, StoredAt: f.StoredAt, FetchedAt: f.FetchedAt, StoredDigest: f.StoredDigest, ETag: f.ETag, LastModified: f.LastModified,
		Packages: w, Data: a.deps.Bindings.Get(a.f.Descriptor().ID), DropFiles: a.dropFiles(tx),
		Held: a.held(tx), RecordReplaced: a.recordReplaced(tx),
	})
	switch d {
	case formats.FillKeepStored:
		return proxy.FillKeepStored, err
	case formats.FillReplaceStored:
		return proxy.FillReplaceStored, err
	}
	return proxy.FillByFetchTime, err
}

// dropFiles is the fill's [formats.FillEvent.DropFiles]: the remote's files go for good through the item store in the fill's transaction, as
// the system's proxy, so that the storage hook and artifact.deleted follow as for every removal of a remote's file; nil without an item store.
func (a *adapter) dropFiles(tx meta.Tx) func(ctx context.Context, paths ...string) error {
	if a.deps.Remover == nil {
		return nil
	}
	return func(ctx context.Context, paths ...string) error {
		rm := a.deps.Remover()
		if rm == nil {
			return errs.E(errs.Internal, errs.CodeInternal, "The item store is not wired on this replica; the fill is refused.")
		}
		return rm.RemoveIn(ctx, tx, items.RemoveSpec{
			Repo:  items.RepoRef{ID: a.ref.ID, Name: a.ref.Name, Class: string(a.ref.Class), Format: string(a.ref.Format)},
			Paths: paths, Actor: audit.Actor{Kind: "system", Name: "proxy"},
		})
	}
}

// held is the fill's [formats.FillEvent.Held].
func (a *adapter) held(tx meta.Tx) func(ctx context.Context, paths ...string) ([]formats.HeldFile, error) {
	return func(ctx context.Context, paths ...string) ([]formats.HeldFile, error) {
		held, err := proxy.HeldArtifacts(ctx, tx, a.ref.ID, paths)
		out := make([]formats.HeldFile, len(held))
		for i, h := range held {
			out[i] = formats.HeldFile(h)
		}
		return out, err
	}
}

// recordReplaced is the fill's [formats.FillEvent.RecordReplaced]: proxy.upstream_replaced with what the remote held and what the upstream
// states now, in the fill's transaction, the system's proxy as its actor; nil without a recorder.
func (a *adapter) recordReplaced(tx meta.Tx) func(ctx context.Context, r formats.ReplacedFile) error {
	if a.deps.Audit == nil {
		return nil
	}
	return func(ctx context.Context, r formats.ReplacedFile) error {
		raw, err := json.Marshal(replacedDetails(r))
		if err != nil {
			return err
		}
		return a.deps.Audit.RecordTx(ctx, tx, audit.Event{
			Type: audit.EventProxyUpstreamReplaced, Outcome: audit.Success, Actor: audit.Actor{Kind: "system", Name: "proxy"},
			Source: caller.SourceFrom(ctx), Subject: audit.Subject{Kind: "repository", ID: a.repo.ID, Name: a.repo.Name.String()},
			Repository: a.repo.Name.String(), Project: a.repo.Name.Project, Path: r.Held.Path, Details: raw,
		})
	}
}

// replacedDetails are the details of proxy.upstream_replaced for a file: each validator that is known of the held file (cached…) and
// that the upstream states now (upstream…, announcedSha256).
func replacedDetails(r formats.ReplacedFile) map[string]any {
	d := map[string]any{"path": r.Held.Path, "cachedSha256": hex.EncodeToString(r.Held.SHA256[:]), "cachedSize": r.Held.Size}
	put := func(key, value string) {
		if value != "" {
			d[key] = value
		}
	}
	instant := func(t time.Time) string {
		if t.IsZero() {
			return ""
		}
		return t.UTC().Format(time.RFC3339)
	}
	put("target", r.Target)
	put("cachedEtag", r.Held.ETag)
	put("cachedLastModified", instant(r.Held.LastModified))
	put("announcedSha256", hex.EncodeToString(r.SHA256))
	put("upstreamEtag", r.ETag)
	put("upstreamLastModified", instant(r.LastModified))
	if r.Size >= 0 {
		d["upstreamSize"] = r.Size
	}
	return d
}

// ChecksWithSettings implements [proxy.SettingsChecked]: a format that declares the settings its documents are checked with
// (catalog.Facts.UpstreamEvidence) has its fills take the repository's row before the entry.
func (a *adapter) ChecksWithSettings() bool { return len(a.f.Descriptor().UpstreamEvidence) > 0 }

// BoundToAddress implements [proxy.AddressBound]: the shadowing check reads the names an upstream serves from the documents a remote of a
// format with a [formats.NameServer] stored, so they are of the address the remote has now (R-REPO-048).
func (a *adapter) BoundToAddress() bool { return a.caps.Names != nil }

// ExpectsType implements [proxy.ExpectedTypes] over the format's [formats.RemoteAdapter].
func (a *adapter) ExpectsType(path, mediaType string) bool {
	return a.ra.ExpectsType(formats.Path{Path: path}, mediaType)
}

var (
	_ proxy.ExpectedTypes = (*adapter)(nil)
	_ proxy.StreamedFill  = (*adapter)(nil)
	_ proxy.StagedFill    = (*adapter)(nil)
	_ proxy.SharedContent = (*adapter)(nil)
)

// SharedSource implements [proxy.SharedContent] over the format's [formats.SharedContent], with the format's data port; a format
// without it names none (Q-OCI-280).
func (a *adapter) SharedSource(ctx context.Context, path string) (string, bool, error) {
	if a.caps.Shared == nil {
		return "", false, nil
	}
	src, ok, err := a.caps.Shared.SharedSource(ctx, a.deps.Bindings.Get(a.f.Descriptor().ID), a.ref, formats.Path{Path: path})
	return src.Path, ok, err
}

func (a *adapter) PackageDocumentPath(name string) (string, bool) {
	p, ok := a.f.PackageDocumentPath(name)
	return p.Path, ok
}

// OwnPath is true for a path the format classifies under the package: the URL map
// records only those (R-REPO-043). A document of no package (NuGet's vulnerability index) records the rows of paths of no package
// (Q-NUGET-190): neither can name a path of a package.
func (a *adapter) OwnPath(pkg, path string) bool {
	return a.f.Classify(formats.Path{Path: path}).Package == pkg
}

// DiscoveryDocument implements [proxy.Adapter] over the format's [formats.Discoverer].
func (a *adapter) DiscoveryDocument() (string, string, bool) {
	if a.caps.Discovery == nil {
		return "", "", false
	}
	p, variant, ok := a.caps.Discovery.DiscoveryDocument()
	return p.Path, variant, ok
}

// Discover implements [proxy.Adapter]: the adapter for the rest of the fetch carries the parsed document.
func (a *adapter) Discover(ctx context.Context, doc []byte) (proxy.Adapter, error) {
	if a.caps.Discovery == nil {
		return a, nil
	}
	d, err := a.caps.Discovery.ParseDiscovery(ctx, a.remoteContext(), doc)
	if err != nil {
		return nil, err
	}
	bound := *a
	bound.disc = d
	return &bound, nil
}

// InspectsFill implements [proxy.Adapter] over the format's [formats.FillInspector].
func (a *adapter) InspectsFill(path string) bool {
	return a.caps.Fill != nil && a.caps.Fill.InspectsFill(formats.Path{Path: path})
}

// StreamsFill implements [proxy.StreamedFill] over the format's [formats.FillStreamer].
func (a *adapter) StreamsFill(path string) bool {
	return a.caps.FillStreams != nil && a.caps.FillStreams.StreamsFill(formats.Path{Path: path})
}

// InspectsStagedFill implements [proxy.StagedFill] over the format's [formats.StagedFillInspector].
func (a *adapter) InspectsStagedFill(path string) bool {
	return a.caps.FillStaged != nil && a.caps.FillStaged.InspectsStagedFill(formats.Path{Path: path})
}

// InspectsUnlistedFill implements [proxy.UnlistedFill] over the format's [formats.UnlistedFillInspector].
func (a *adapter) InspectsUnlistedFill(path string) bool {
	return a.caps.FillUnlisted != nil && a.caps.FillUnlisted.InspectsUnlistedFill(formats.Path{Path: path})
}

// InspectFill implements [proxy.Adapter]: the format reads the spooled artifact and its
// inspection travels to its OnCommit the way an upload's does.
func (a *adapter) InspectFill(ctx context.Context, path string, sp *items.Spooled) (any, error) {
	if a.caps.Fill == nil {
		return nil, nil
	}
	rc := a.remoteContext()
	if s, ok := a.repo.Remote(); ok {
		rc.PassesThrough = !s.Cache.StoreArtifacts // the engine fills no artifact of such a remote (R-REPO-044)
	}
	ins, err := a.caps.Fill.InspectFill(ctx, rc, formats.Path{Path: path}, fillSpool{sp})
	if err != nil {
		return nil, err
	}
	if ins == nil {
		return nil, nil
	}
	return &commitPayload{inspection: ins}, nil
}

// fillSpool is the spooled artifact of a fill as the format sees it.
type fillSpool struct{ s *items.Spooled }

var _ formats.Spooled = fillSpool{}

func (p fillSpool) Digests() formats.Digests {
	return formats.Digests{
		SHA256: append([]byte(nil), p.s.SHA256[:]...), SHA512: append([]byte(nil), p.s.SHA512[:]...),
		SHA1: append([]byte(nil), p.s.SHA1[:]...), MD5: append([]byte(nil), p.s.MD5[:]...),
	}
}

func (p fillSpool) Size() int64 { return p.s.Size }

func (p fillSpool) Open() (io.ReadCloser, error) { return io.NopCloser(p.s.Reader()), nil }

func (p fillSpool) ReaderAt() (io.ReaderAt, error) {
	ra, ok := p.s.Section(0, p.s.Size).(io.ReaderAt)
	if !ok {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "The spooled body cannot be read at an offset.")
	}
	return ra, nil
}

// repoUpstream parses the upstream URL of a remote repository.
func repoUpstream(r *repository.Repository) (*url.URL, error) {
	s, ok := r.Remote()
	if !ok {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "not a remote repository")
	}
	return url.Parse(s.URL)
}

// populate is the engine's populate check over the decision point (R-AUTHZ-008).
type populate struct {
	h     *Host
	rq    *formats.Request
	coord authz.Coordinate
	d     authz.Decision
	asked bool
}

var _ proxy.Populate = (*populate)(nil)

// populateCoordinate is the read a fill of the path is decided on. A path of the class [formats.Content] is asked as an artifact on every
// route, one that declares that it reads content as a document included: what the fill fetches and stores is the file.
func populateCoordinate(rq *formats.Request, info formats.PathInfo, p formats.Path) authz.Coordinate {
	kind := rq.Route.Kind.RequestKind()
	if info.Kind == formats.Content {
		kind = authz.KindArtifact
	}
	return authz.Coordinate{
		Repository: rq.Repo.Name, Class: rq.Repo.Class, Format: rq.Repo.Format, Kind: kind,
		Path: p.Path, Package: info.Package, Version: info.Version, Actions: []formats.Action{formats.ActionRead},
		Addressed: rq.Addressed(),
	}
}

// on is the coordinate the check is decided on: the path's, or the repository level (R-AUTHZ-005) for a path in no package of a request
// made by formats.Request.WithRepositoryFill, a document that lists many names asked by a caller whose read depends on the name, whose
// grants match the repository level and no such path (formats/conda.md R-CONDA-015, Q-CONDA-68). The populate event records the path.
func (p *populate) on() authz.Coordinate {
	c := p.coord
	if p.rq.RepositoryFill() && c.Package == "" {
		c.Path = ""
	}
	return c
}

// May asks the question: nothing is audited.
func (p *populate) May(ctx context.Context) bool {
	p.d = p.h.o.Decider.MayPopulateOn(ctx, p.rq.Index, p.rq.Subject, p.on())
	p.asked = true
	return p.d.Allowed()
}

// Deny is the refusal of a request that has nothing to serve: audited as
// populate_not_permitted, or the read refusal itself.
func (p *populate) Deny(ctx context.Context) error {
	d := p.h.o.Decider.PopulateOn(ctx, p.rq.Index, p.rq.Subject, p.on())
	if d.Allowed() {
		return nil
	}
	return d.Err()
}

// Record writes the allowed populate event in the cache-fill transaction.
func (p *populate) Record(ctx context.Context, tx meta.Tx) error {
	if !p.asked {
		p.May(ctx)
	}
	c := p.coord
	c.Kind = authz.KindWrite
	return p.h.o.Decider.RecordAllowed(ctx, tx, p.rq.Subject, c, p.d)
}

// Endpoint names the endpoint and whether it fills caches (R-EP-019).
func (p *populate) Endpoint() (string, bool) { return p.rq.Subject.Endpoint, p.rq.Subject.CacheFill }

// authenticator is the engine's view of a format's token handshake ([formats.Authenticator]).
type authenticator struct {
	auth     formats.Authenticator
	stood    formats.StoodChallengeReader
	signs    bool
	repo     *repository.Repository
	settings json.RawMessage
	disc     any
	// data is the format's bound data port: a handshake that signs with a key of the repository's own reads it there (an Ollama
	// remote's key, formats/ollama.md R-OLL-011).
	data any
}

var _ proxy.Authenticator = (*authenticator)(nil)

// handshakeOf returns the handshake of the format whose capabilities are caps for a request the engine makes without the
// format's adapter (a pass-through query, a pass's discovery request); nil for a format without one. data is the format's bound data
// port.
func handshakeOf(caps formats.RemoteCaps, repo *repository.Repository, settings json.RawMessage, disc, data any) proxy.Authenticator {
	if caps.Auth == nil {
		return nil
	}
	return &authenticator{auth: caps.Auth, stood: caps.Stood, signs: caps.Signs, repo: repo, settings: settings, disc: disc, data: data}
}

// SignsTokenRequest implements [proxy.TokenSigner] over the format's [formats.TokenSigner].
func (a *authenticator) SignsTokenRequest() bool { return a.signs }

// TokenRequest implements [proxy.Authenticator]: the request path is the zero [formats.Path] when the engine has none.
func (a *authenticator) TokenRequest(ctx context.Context, b proxy.UpstreamBase, orig *http.Request, path string, status int, challenge http.Header) (*http.Request, string, bool, error) {
	rc := formats.RemoteContext{Repo: a.repo, Upstream: b.URL, Settings: a.settings, Discovery: a.disc, Data: a.data}
	return a.auth.TokenRequest(ctx, rc, orig, formats.Path{Path: path}, status, challenge)
}

// StoodMissing implements [proxy.StoodReader] over the format's [formats.StoodChallengeReader].
func (a *authenticator) StoodMissing(path string, header http.Header) bool {
	return a.stood != nil && a.stood.StoodMissing(formats.Path{Path: path}, header)
}

// ReadToken implements [proxy.Authenticator].
func (a *authenticator) ReadToken(ctx context.Context, status int, body []byte) (string, time.Duration, error) {
	rc := formats.RemoteContext{Repo: a.repo, Settings: a.settings, Discovery: a.disc, Data: a.data}
	if u, err := repoUpstream(a.repo); err == nil {
		rc.Upstream = u
	}
	return a.auth.ReadToken(ctx, rc, status, body)
}

// exchanger is the engine's view of a format's exchange of the stored credential ([formats.CredentialExchanger]) for a request the
// engine makes without the format's adapter (a pass's discovery request).
type exchanger struct {
	x        formats.CredentialExchanger
	repo     *repository.Repository
	settings json.RawMessage
}

var _ proxy.CredentialExchanger = (*exchanger)(nil)

// exchangerOf returns the exchange of the format whose capabilities are caps; nil for a format without one (a nil interface, not a
// nil pointer in one).
func exchangerOf(caps formats.RemoteCaps, repo *repository.Repository, settings json.RawMessage) proxy.CredentialExchanger {
	if caps.Exchange == nil {
		return nil
	}
	return &exchanger{x: caps.Exchange, repo: repo, settings: settings}
}

func (e *exchanger) context(base *url.URL) formats.RemoteContext {
	rc := formats.RemoteContext{Repo: e.repo, Upstream: base, Settings: e.settings}
	if base == nil {
		if u, err := repoUpstream(e.repo); err == nil {
			rc.Upstream = u
		}
	}
	return rc
}

// ExchangeRequest implements [proxy.CredentialExchanger].
func (e *exchanger) ExchangeRequest(ctx context.Context, b proxy.UpstreamBase, credential string) (*http.Request, string, bool, error) {
	return e.x.ExchangeRequest(ctx, e.context(b.URL), credential)
}

// ReadExchange implements [proxy.CredentialExchanger].
func (e *exchanger) ReadExchange(ctx context.Context, status int, body []byte) (string, time.Duration, error) {
	return e.x.ReadExchange(ctx, e.context(nil), status, body)
}

// handshake is the adapter's handshake, nil for a format without one.
func (a *adapter) handshake() proxy.Authenticator {
	return handshakeOf(a.caps, a.repo, a.settings, a.disc, a.data)
}

var _ proxy.CredentialExchanger = (*adapter)(nil)

// ExchangeRequest implements [proxy.CredentialExchanger] over the format's [formats.CredentialExchanger]; a format without one
// answers ok false and the repository's credential is sent as it is.
func (a *adapter) ExchangeRequest(ctx context.Context, b proxy.UpstreamBase, credential string) (*http.Request, string, bool, error) {
	if a.caps.Exchange == nil {
		return nil, "", false, nil
	}
	return a.caps.Exchange.ExchangeRequest(ctx, a.context(b), credential)
}

// ReadExchange implements [proxy.CredentialExchanger].
func (a *adapter) ReadExchange(ctx context.Context, status int, body []byte) (string, time.Duration, error) {
	return a.caps.Exchange.ReadExchange(ctx, a.remoteContext(), status, body)
}

var _ proxy.Authenticator = (*adapter)(nil)

// TokenRequest implements [proxy.Authenticator] over the format's [formats.Authenticator]; a format without one answers ok
// false and the engine leaves the 401 as it is.
func (a *adapter) TokenRequest(ctx context.Context, b proxy.UpstreamBase, orig *http.Request, path string, status int, challenge http.Header) (*http.Request, string, bool, error) {
	h := a.handshake()
	if h == nil {
		return nil, "", false, nil
	}
	return h.TokenRequest(ctx, b, orig, path, status, challenge)
}

// ReadToken implements [proxy.Authenticator].
func (a *adapter) ReadToken(ctx context.Context, status int, body []byte) (string, time.Duration, error) {
	h := a.handshake()
	if h == nil {
		return "", 0, errs.E(errs.Internal, errs.CodeInternal, "The format has no token handshake.")
	}
	return h.ReadToken(ctx, status, body)
}

// StoodMissing implements [proxy.StoodReader]: a format without a handshake, or whose handshake reads no stood challenge, answers false.
func (a *adapter) StoodMissing(path string, header http.Header) bool {
	sr, ok := a.handshake().(proxy.StoodReader)
	return ok && sr.StoodMissing(path, header)
}

// SignsTokenRequest implements [proxy.TokenSigner]: a format without a handshake, or whose handshake does not sign, answers false.
func (a *adapter) SignsTokenRequest() bool {
	ts, ok := a.handshake().(proxy.TokenSigner)
	return ok && ts.SignsTokenRequest()
}

var _ proxy.RefusalReader = (*adapter)(nil)

// ReadRefusal implements [proxy.RefusalReader] over the format's [formats.RefusalReader]; a format without one reads nothing, and the
// engine answers 502 upstream_auth_failed (R-REPO-078 rule 3).
func (a *adapter) ReadRefusal(path string, status int, header http.Header) (bool, *errs.Error) {
	if a.caps.Refusal == nil {
		return false, nil
	}
	r := a.caps.Refusal.ReadRefusal(formats.Path{Path: path}, status, header)
	return r.Missing, r.Err
}

var _ proxy.RedirectNamer = (*adapter)(nil)

// NamesByRedirect implements [proxy.RedirectNamer] over the format's [formats.RedirectNamer]; a format without one names nothing by a
// redirect, and every redirect is followed (R-REPO-039).
func (a *adapter) NamesByRedirect(path, variant string) bool {
	return a.caps.Redirects != nil && a.caps.Redirects.NamesByRedirect(formats.Path{Path: path}, variant)
}

var _ proxy.DocumentNamedArtifacts = (*adapter)(nil)

// NamingDocument implements [proxy.DocumentNamedArtifacts] over the format's [formats.DocumentNamedArtifacts], with the package the
// format classifies the document under (none for a repository's one document); a format without one derives every artifact's address.
func (a *adapter) NamingDocument(path string) (doc, pkg string, ok bool) {
	if a.caps.DocumentNamed == nil {
		return "", "", false
	}
	d, ok := a.caps.DocumentNamed.NamingDocument(formats.Path{Path: path})
	if !ok {
		return "", "", false
	}
	return d.Path, a.f.Classify(d).Package, true
}

var _ proxy.Revalidator = (*adapter)(nil)

// RevalidationRequest implements [proxy.Revalidator] over the format's [formats.Revalidator]; a format without one answers ok
// false and the engine revalidates with the conditional GET.
func (a *adapter) RevalidationRequest(ctx context.Context, b proxy.UpstreamBase, path, variant string, stored proxy.Document, get *http.Request) (*http.Request, bool, error) {
	if a.caps.Revalidate == nil {
		return nil, false, nil
	}
	return a.caps.Revalidate.RevalidationRequest(ctx, a.context(b), formats.Path{Path: path}, variant, remoteDocumentOf(stored), get)
}

// Unchanged implements [proxy.Revalidator].
func (a *adapter) Unchanged(path string, stored proxy.Document, resp *http.Response) bool {
	return a.caps.Revalidate != nil && a.caps.Revalidate.Unchanged(formats.Path{Path: path}, remoteDocumentOf(stored), resp)
}

var _ proxy.AppendOnly = (*adapter)(nil)

// AppendsOnly implements [proxy.AppendOnly] over the format's [formats.AppendOnlyDocuments]; a format without one has its documents fetched
// whole.
func (a *adapter) AppendsOnly(path, variant string) bool {
	return a.caps.AppendOnly != nil && a.caps.AppendOnly.AppendsOnly(formats.Path{Path: path}, variant)
}

// remoteDocumentOf is the stored document the engine hands to the format's revalidation.
func remoteDocumentOf(d proxy.Document) formats.RemoteDocument {
	return formats.RemoteDocument{
		Digest: d.Digest, Size: d.Size, MediaType: d.MediaType, Bytes: d.Bytes, Open: d.Open, OpenRange: d.OpenRange, FetchedAt: d.FetchedAt, ValidatedAt: d.ValidatedAt,
		ExpiresAt: d.ExpiresAt, GoneAt: d.GoneAt, Stale: d.Stale,
		Status: formats.CacheStatus{Hit: d.Status.Hit, Stale: d.Status.Stale, Stored: d.Status.Stored, Negative: d.Status.Negative, Header: d.Status.Header()},
	}
}
