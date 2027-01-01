package formathost

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/mirror"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/proxy"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/workmem"
)

// The upstream the catalogue is lent for one call (remote-curation.md R-CUR-008, Q-CUR-13): a discover.Upstream over the remote's client
// that answers a document from the repository's stored copy (fresh or stale, never renewed) or reads it from the upstream without
// storing it (proxy.Engine.Peruse), asks the upstream once whether it still serves a stale copy where a reading of several folders was
// refused one (Confirm, formats/conda.md Q-CONDA-69390), remembers the folders the upstream refuses or lacks beyond the call
// (folder_notes.go), answers the stored copy alone where a format asks for no more (Held, HeldDated), refuses an artifact, and reaches
// only the upstream, its extraHosts, the mirror's hosts of the format and the preset's catalogue hosts, the last two without a
// credential. Every request to the network first spends a unit of the catalogue's budget (Spend), so a stored document costs nothing; a
// document read twice within the call is read once. A document a
// format keeps parsed (discover.Keeping, Q-CUR-296) is read through the engine's keeper, conditionally with the validators of the form
// kept of it; a list a format gathers page by page (discover.Gathering, Q-CUR-299) is kept there too.

// catalogueFlow marks the context of a catalogue call: the format host builds the request of a document as a cache view and the delivery
// rules refuse nothing, since the catalogue shows a blocked package marked (R-CUR-009).
type catalogueFlow struct{}

// CatalogueLend is what the catalogue asks of the upstream it is lent.
type CatalogueLend struct {
	// MaxBytes bounds a document or an answer (proxy.catalogue.max_document_bytes).
	MaxBytes int64
	// Spend is called before every request to the network; its error is the request's.
	Spend func(ctx context.Context) error
	// Keep keeps the documents a format keeps parsed (Q-CUR-296); nil reads such a document at every call.
	Keep discover.Keeper
	// Withheld marks a call the search guard withholds: it neither reads nor writes a note of a folder (folder_notes.go).
	Withheld bool
}

// perusor is the remote engine's unstored read of a document; *proxy.Engine implements it.
type perusor interface {
	Peruse(ctx context.Context, rq proxy.Request, g proxy.Get, resolve proxy.DocumentResolver) (*proxy.GetResult, error)
}

// CatalogueUpstream lends the upstream of one catalogue call of the remote repository repoID.
func (m *MirrorHost) CatalogueUpstream(ctx context.Context, repoID int64, o CatalogueLend) (discover.Upstream, error) {
	if m.h.o.Repos == nil {
		return nil, errs.E(errs.NotImplemented, errs.CodeNotImplemented, "This process has no repository reader for the upstream catalogue.")
	}
	repo, err := m.h.o.Repos.ByID(ctx, repoID)
	if err != nil {
		return nil, err
	}
	if repo.Class != repository.Remote {
		return nil, errs.E(errs.Unprocessable, errs.CodeNotApplicable, "Only a remote repository has an upstream catalogue.")
	}
	rem, err := proxy.NewRemote(repo)
	if err != nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "The repository is not a usable remote repository.", errs.WithCause(err))
	}
	share := proxy.BackgroundShare(rem.Settings.Limits.MaxConcurrentFetches, rem.Settings.Mirror.Concurrency)
	pu, err := m.newPassUpstream(repo, rem, mirror.Pass{Ceiling: share}, func(base *url.URL) []string { return catalogueHosts(m, repo, base) })
	if err != nil {
		return nil, err
	}
	max := o.MaxBytes
	if max <= 0 {
		max = proxy.DiscoveryDocumentMaxBytes
	}
	return &catalogueUpstream{pu: pu, max: max, spend: o.Spend, keep: o.Keep, withheld: o.Withheld, memo: map[string]memoDocument{}, answered: map[string]bool{}}, nil
}

// catalogueHosts are the hosts besides the upstream's and its extraHosts that a catalogue call reaches, none of which receives the
// repository's credential: the mirror's hosts of the format (npm's replication host, Q-NPM-72) and the catalogue hosts of the preset
// whose URL the repository has (R-CUR-008, Q-CUR-15). A repository whose URL is no preset's has no catalogue host.
func catalogueHosts(m *MirrorHost, repo repository.Repository, base *url.URL) []string {
	var hosts []string
	if lister, ok := m.Lister(repo.Format); ok {
		hosts = append(hosts, lister.MirrorHosts(base)...)
	}
	if e, ok := catalog.Default().Lookup(repo.Format); ok {
		for _, h := range presetCatalogueHosts(e.Facts, base) {
			if !slices.Contains(hosts, h) {
				hosts = append(hosts, h)
			}
		}
	}
	return hosts
}

// presetCatalogueHosts are the catalogue hosts of the format's preset whose URL base is (R-CUR-008, Q-CUR-15), none for a URL that is
// no preset's.
func presetCatalogueHosts(facts catalog.Facts, base *url.URL) []string {
	if base == nil {
		return nil
	}
	p, ok := facts.PresetFor(base.String())
	if !ok {
		return nil
	}
	hosts := make([]string, 0, len(p.CatalogueHosts))
	for _, h := range p.CatalogueHosts {
		hosts = append(hosts, h.Pattern)
	}
	return hosts
}

// catalogueUpstream is the [discover.Upstream] of one catalogue call.
type catalogueUpstream struct {
	pu    *passUpstream
	max   int64
	spend func(context.Context) error
	keep  discover.Keeper
	// withheld is CatalogueLend.Withheld.
	withheld bool
	mu       sync.Mutex
	memo     map[string]memoDocument
	// answered are the folders of which a note answered a document in this call.
	answered map[string]bool
}

type memoDocument struct {
	doc            []byte
	found, current bool
	// past says that doc is a stored copy past its period, or invalidated, that the upstream did not delete; validators are the upstream's of it.
	past       bool
	validators discover.Validators
}

var (
	_ discover.Upstream       = (*catalogueUpstream)(nil)
	_ discover.Header         = (*catalogueUpstream)(nil)
	_ discover.RepositoryIDer = (*catalogueUpstream)(nil)
	_ discover.Keeping        = (*catalogueUpstream)(nil)
	_ discover.Holding        = (*catalogueUpstream)(nil)
	_ discover.Gathering      = (*catalogueUpstream)(nil)
	_ discover.Dated          = (*catalogueUpstream)(nil)
	_ discover.Confirming     = (*catalogueUpstream)(nil)
	_ discover.HoldingDated   = (*catalogueUpstream)(nil)
)

// Base implements [discover.Upstream].
func (c *catalogueUpstream) Base() *url.URL { return c.pu.Base() }

// Settings implements [discover.Upstream].
func (c *catalogueUpstream) Settings() json.RawMessage { return c.pu.Settings() }

// ExtraHosts implements [discover.Hosted] for the catalogue's reads.
func (c *catalogueUpstream) ExtraHosts() []string { return c.pu.ExtraHosts() }

// RepositoryID implements [discover.RepositoryIDer].
func (c *catalogueUpstream) RepositoryID() int64 { return c.pu.RepositoryID() }

// Readings is the replica's reading cache ([formats.ReadingsOf]).
func (c *catalogueUpstream) Readings() formats.ReadingCache { return c.pu.Readings() }

func (c *catalogueUpstream) bound(max int64) int64 {
	if max <= 0 || max > c.max {
		return c.max
	}
	return max
}

func (c *catalogueUpstream) pay(ctx context.Context) error {
	if c.spend == nil {
		return nil
	}
	return c.spend(ctx)
}

// Get implements [discover.Upstream]: one request, paid for, within the catalogue's bound.
func (c *catalogueUpstream) Get(ctx context.Context, target *url.URL, accept string, max int64) (*discover.Response, error) {
	if err := c.pay(ctx); err != nil {
		return nil, err
	}
	res, err := c.pu.Get(ctx, target, accept, c.bound(max))
	return res, c.refusal(err)
}

// Head implements [discover.Header].
func (c *catalogueUpstream) Head(ctx context.Context, target *url.URL, accept string) (*discover.Response, error) {
	if err := c.pay(ctx); err != nil {
		return nil, err
	}
	res, err := c.pu.Head(ctx, target, accept)
	return res, catalogueError(c.pu.repo, err)
}

// Document implements [discover.Upstream]: the stored copy, whatever its age, else the upstream's answer, which is not stored. found
// is false when neither has the document (the upstream answered 404 or 410).
func (c *catalogueUpstream) Document(ctx context.Context, path, variant string) ([]byte, bool, error) {
	doc, found, _, err := c.DatedDocument(ctx, path, variant)
	return doc, found, err
}

// DatedDocument implements [discover.Dated]: a stored copy past its period, or covered by an invalidation, is served without asking the
// upstream, so it is not current. What is not stored of a folder the catalogue noted is answered by the note, without a request.
func (c *catalogueUpstream) DatedDocument(ctx context.Context, path, variant string) (doc []byte, found, current bool, err error) {
	d, err := c.remember(ctx, path, variant, func(ctx context.Context) ([]byte, bool, error) { return c.read(ctx, path, variant) })
	return d.doc, d.found, d.current, err
}

// remember answers a document once for the call: the stored copy, whatever its age, else what unstored reads of the upstream.
func (c *catalogueUpstream) remember(ctx context.Context, path, variant string, unstored func(ctx context.Context) ([]byte, bool, error)) (memoDocument, error) {
	key := path + "\x00" + variant
	c.mu.Lock()
	d, ok := c.memo[key]
	c.mu.Unlock()
	if ok {
		return d, nil
	}
	ctx = remembered(context.WithValue(ctx, catalogueFlow{}, true))
	d, err := c.held(ctx, path, variant)
	if err != nil {
		return memoDocument{}, err
	}
	if !d.found {
		if n, ok := c.noteOf(path); ok {
			return memoDocument{}, n.answer()
		}
		if d.doc, d.found, err = unstored(ctx); err != nil {
			return memoDocument{}, err
		}
		d.current = d.found
	}
	c.mu.Lock()
	c.memo[key] = d
	c.mu.Unlock()
	return d, nil
}

// remembered is ctx for the read of a document the call remembers: its charge ends with the call, not with the next document (Q-ARCH-192350).
func remembered(ctx context.Context) context.Context {
	return workmem.LastOf(ctx, context.Background())
}

// Confirm implements [discover.Confirming]: one request, paid for, with the validators of the smallest copy past its period that this
// call answered at paths. A copy the upstream deleted is none. The body of a 200 is not read and the stored copy stays what is shown.
func (c *catalogueUpstream) Confirm(ctx context.Context, paths []string) (bool, error) {
	var path string
	var smallest memoDocument
	c.mu.Lock()
	for _, p := range paths {
		if d := c.memo[p+"\x00"]; d.past && (!smallest.past || len(d.doc) < len(smallest.doc)) {
			path, smallest = p, d
		}
	}
	c.mu.Unlock()
	if !smallest.past {
		return false, nil
	}
	a, err := c.ask(context.WithValue(ctx, catalogueFlow{}, true), path, "", smallest.validators, true)
	if errs.IsUpstreamForbidden(err) {
		return false, nil
	}
	return a.Found, err
}

// Held implements [discover.Holding]: the repository's stored copy, whatever its age, within the catalogue's bound; no request, so it
// costs nothing and the search guard refuses nothing of it (Q-CUR-280).
func (c *catalogueUpstream) Held(ctx context.Context, path, variant string) ([]byte, bool, error) {
	d, err := c.held(ctx, path, variant)
	return d.doc, d.found, err
}

// HeldDated implements [discover.HoldingDated]: Held with whether the copy is within its period. Confirm finds the copy.
func (c *catalogueUpstream) HeldDated(ctx context.Context, path, variant string) (doc []byte, found, current bool, err error) {
	d, err := c.held(remembered(ctx), path, variant)
	if err != nil || !d.found {
		return nil, false, false, err
	}
	c.mu.Lock()
	c.memo[path+"\x00"+variant] = d
	c.mu.Unlock()
	return d.doc, true, d.current, nil
}

// held is Held with whether the stored copy is within its period and not invalidated, and its validators. A discovery document of another
// address of the repository counts as not stored, so that the call reads the one of the address it has now.
func (c *catalogueUpstream) held(ctx context.Context, path, variant string) (memoDocument, error) {
	d, err := c.pu.storedDocument(context.WithValue(ctx, catalogueFlow{}, true), path, variant)
	switch {
	case err != nil:
		return memoDocument{}, catalogueError(c.pu.repo, err)
	case !d.found, d.doc.OfAnotherAddress && c.pu.isDiscovery(path, variant): // such a copy names no address (Q-REPO-206370)
		return memoDocument{}, nil
	case int64(len(d.body)) > c.max:
		return memoDocument{}, tooLargeForCatalogue(c.max, int64(len(d.body)), nil)
	}
	current := d.doc.Current() && !d.outdated
	return memoDocument{doc: d.body, found: true, current: current, past: !current && d.doc.GoneAt.IsZero(), validators: d.validators}, nil
}

// read reads a document from the upstream without storing it.
func (c *catalogueUpstream) read(ctx context.Context, path, variant string) ([]byte, bool, error) {
	a, err := c.readIf(ctx, path, variant, discover.Validators{})
	return a.Doc, a.Found, err
}

// Kept implements [discover.Keeping]: the upstream's document through the engine's keeper, keyed by the repository, its upstream and
// the document, read with the validators of the form kept of it; never the stored copy. Without a keeper (a call the guard withholds) it
// is read and parsed at every call.
func (c *catalogueUpstream) Kept(ctx context.Context, path, variant string, parse discover.KeepParse) (any, bool, error) {
	read := func(ctx context.Context, v discover.Validators) (discover.KeepAnswer, error) {
		return c.readIf(ctx, path, variant, v)
	}
	if c.keep == nil {
		a, err := read(ctx, discover.Validators{})
		if err != nil || !a.Found {
			return nil, false, err
		}
		v, _, err := parse(ctx, a.Doc)
		return v, err == nil, err
	}
	key := strconv.FormatInt(c.pu.RepositoryID(), 10) + "\x00" + c.pu.Base().String() + "\x00" + path + "\x00" + variant + c.evidence()
	return c.keep.Keep(ctx, key, read, parse)
}

// discovery answers the discovery document the addressing of adapter's format follows for the read of another document: what the call has
// read of it, the stored copy, else the keeper's, kept as its bytes, the one form of a discovery document (discover.KeptBytes), so that a
// remote that stores none is asked for it once a period. A call without a keeper reads it as it reads every document.
func (c *catalogueUpstream) discovery(ctx context.Context, path, variant string, adapter proxy.Adapter) ([]byte, bool, error) {
	if c.keep == nil {
		return c.Document(ctx, path, variant)
	}
	d, err := c.remember(ctx, path, variant, func(ctx context.Context) ([]byte, bool, error) {
		return discover.KeptBytes(ctx, c, path, variant, func(ctx context.Context, doc []byte) error {
			_, err := adapter.Discover(ctx, doc)
			return err
		})
	})
	return d.doc, d.found, err
}

// evidence is the part of a keeper's key that names the settings the form was checked with, where the format declares them
// (repository.Repository.UpstreamEvidence, repositories-and-proxy.md Q-REPO-720): a form a fill would no longer accept after a change of the
// keys is not answered from the keeper either. "" for every other format.
func (c *catalogueUpstream) evidence() string {
	if e := c.pu.repo.UpstreamEvidence(); e != "" {
		return "\x00" + e
	}
	return ""
}

// Gathered implements [discover.Gathering]: the list of key through the engine's keeper, keyed by the repository, its upstream and key
// (Q-CUR-299). Without a keeper (a call the guard withholds) step reads from the first page at every call.
func (c *catalogueUpstream) Gathered(ctx context.Context, key string, step discover.GatherStep) (discover.Gathered, error) {
	if c.keep == nil {
		return step(ctx, nil)
	}
	return c.keep.Gather(ctx, strconv.FormatInt(c.pu.RepositoryID(), 10)+"\x00"+c.pu.Base().String()+"\x00gather\x00"+key+c.evidence(), step)
}

// readIf reads a document from the upstream without storing it, conditionally when v names a validator: a 304 answers Unchanged.
func (c *catalogueUpstream) readIf(ctx context.Context, path, variant string, v discover.Validators) (discover.KeepAnswer, error) {
	return c.ask(ctx, path, variant, v, false)
}

// ask is readIf; with statusOnly the answer has no document.
func (c *catalogueUpstream) ask(ctx context.Context, path, variant string, v discover.Validators, statusOnly bool) (discover.KeepAnswer, error) {
	pe, ok := c.pu.m.e.(perusor)
	if !ok {
		return discover.KeepAnswer{}, errs.E(errs.NotImplemented, errs.CodeNotImplemented, "This process's remote engine cannot read a document without storing it.")
	}
	p := formats.Path{Path: path}
	rq := c.pu.m.request(ctx, c.pu.repo, p)
	preq, err := (&remote{h: c.pu.m.h, e: c.pu.m.e}).request(ctx, rq, p, variant, proxy.Metadata)
	if err != nil {
		return discover.KeepAnswer{}, err
	}
	if err := c.pay(ctx); err != nil {
		return discover.KeepAnswer{}, err
	}
	caps := formats.RemoteCapabilities(formats.ID(c.pu.repo.Format))
	var res *proxy.GetResult
	err = workmem.Take(ctx, func(ctx context.Context) (e error) {
		res, e = pe.Peruse(ctx, preq, proxy.Get{
			Max: c.max, MirrorHosts: c.pu.hosts, Ceiling: c.pu.pass.Ceiling, IfNoneMatch: v.ETag, IfModifiedSince: v.LastModified,
			StatusOnly: statusOnly,
			Auth:       handshakeOf(caps, &c.pu.repo, c.pu.settings, nil, c.pu.data()),
			Exchange:   exchangerOf(caps, &c.pu.repo, c.pu.settings),
		}, func(ctx context.Context, path, variant string) ([]byte, bool, error) {
			return c.discovery(ctx, path, variant, preq.Adapter)
		})
		return e
	})
	if err != nil {
		return discover.KeepAnswer{}, c.refusal(err)
	}
	switch res.Status {
	case http.StatusOK:
		return discover.KeepAnswer{Doc: res.Body, Found: true, Validators: discover.Validators{
			ETag: res.Header.Get("ETag"), LastModified: res.Header.Get("Last-Modified"),
		}}, nil
	case http.StatusNotModified:
		if v != (discover.Validators{}) {
			return discover.KeepAnswer{Found: true, Unchanged: true}, nil
		}
	case http.StatusNotFound, http.StatusGone:
		return discover.KeepAnswer{}, nil
	}
	var opts []errs.Option
	switch {
	case errs.ForbidsPath(res.Status, res.Header):
		opts = append(opts, errs.WithCause(errors.Join(discover.ErrDocumentRefused, errs.ErrUpstreamForbidden)))
	case res.Status == http.StatusUnauthorized, res.Status == http.StatusForbidden:
		opts = append(opts, errs.WithCause(discover.ErrDocumentRefused))
	}
	return discover.KeepAnswer{}, errs.E(errs.UpstreamFailed, errs.CodeUpstreamError,
		fmt.Sprintf("The upstream of %s answered %d to the document %s.", c.pu.repo.Name, res.Status, path), opts...)
}

// Artifact implements [discover.Upstream]: the catalogue stores nothing, so it reads no artifact (R-CUR-008).
func (c *catalogueUpstream) Artifact(context.Context, string, int64) ([]byte, bool, error) {
	return nil, false, errs.E(errs.Internal, errs.CodeInternal, "The upstream catalogue stores nothing in the cache, so it reads no artifact.")
}

// catalogueError turns the outcomes of a background request into the catalogue's answers: an open circuit is 503
// upstream_assumed_offline, a pause the upstream asked for 503 upstream_pause, a replica without room 503 server_busy, a pre-emption by a client's fetch 503 with a short Retry-After, the
// offline mode 409 offline. A rate limit stays the typed error, which the engine answers 429; anything else stays as it is.
func catalogueError(repo repository.Repository, err error) error {
	if err == nil {
		return nil
	}
	var w *mirror.WaitError
	var pw *proxy.BackgroundWait
	switch {
	case errors.As(err, &w):
		return catalogueWait(repo, w.Reason, w.After)
	case errors.As(err, &pw):
		return catalogueWait(repo, pw.Reason, pw.After)
	case errors.Is(err, mirror.ErrPreempted), errors.Is(err, proxy.ErrPreempted):
		return errs.E(errs.Unavailable, errs.CodeUnavailable,
			"A client's fetch of "+repo.Name.String()+" took the catalogue's place at the upstream; try again.", errs.WithRetryAfter(time.Second))
	}
	if ee, ok := errs.As(err); ok && ee.Code == errs.CodeNotCachedOffline {
		return errs.E(errs.Conflict, errs.CodeOffline,
			repo.Name.String()+" is offline: the catalogue sends no request to its upstream and shows only what the repository has stored.")
	}
	return err
}

// catalogueWait is the catalogue's answer where the engine told its request to wait: an open circuit and a pause are the upstream's, a full spool and a
// full memory are this replica's own (architecture.md Q-ARCH-1566), and a pace without a turn is a spent budget (R-REPO-3270).
func catalogueWait(repo repository.Repository, reason string, after time.Duration) error {
	retry := errs.WithRetryAfter(max(after, time.Second))
	switch reason {
	case proxy.WaitPace:
		return errs.E(errs.RateLimited, errs.CodeCatalogueBudgetExhausted, paceSentence(repo), retry)
	case proxy.WaitUpstreamPause:
		return errs.E(errs.Unavailable, errs.CodeUpstreamPause,
			"The upstream of "+repo.Name.String()+" asked Quader to wait before it asks again; the catalogue sends nothing until then.", retry)
	case proxy.WaitCircuitOpen:
		return errs.E(errs.Unavailable, errs.CodeUpstreamAssumedOffline,
			"The upstream of "+repo.Name.String()+" is assumed to be offline after repeated failures; the catalogue sends nothing until the circuit closes.", retry)
	}
	return errs.E(errs.Unavailable, errs.CodeServerBusy, "This replica has no room to read an answer of the upstream right now; try again.", retry)
}

// paceSentence is the catalogue's refusal where the remote's pace has no turn to spare (R-REPO-3270).
func paceSentence(repo repository.Repository) string {
	limit := ""
	if s, ok := repo.Remote(); ok && s.Limits.MaxUpstreamRequestsPerMinute != nil {
		limit = fmt.Sprintf(" (%d)", *s.Limits.MaxUpstreamRequestsPerMinute)
	}
	return "The requests of " + repo.Name.String() + " to its upstream in the last minute leave no turn for the catalogue: they reached limits.maxUpstreamRequestsPerMinute" + limit + "."
}

// refusal is catalogueError of a request of the call. An answer past the catalogue's own bound names its setting; one past a smaller bound
// that the format gave, or that the repository or the installation sets, keeps the engine's words (Q-CUR-27540).
func (c *catalogueUpstream) refusal(err error) error {
	if b, ok := errs.BoundOf(err); ok && b.Key == errs.BoundUpstreamDocumentBytes && b.Limit == c.max {
		return tooLargeForCatalogue(c.max, b.Value, err)
	}
	return catalogueError(c.pu.repo, err)
}

// tooLargeForCatalogue is the refusal of a document of size bytes past the catalogue's own bound, which an operator raises; cause is the
// engine's refusal, nil for a stored document.
func tooLargeForCatalogue(bound, size int64, cause error) error {
	return errs.E(errs.UpstreamFailed, errs.CodeCatalogueAnswerTooLarge,
		fmt.Sprintf("A document of the upstream is larger than proxy.catalogue.max_document_bytes (%d bytes); Quader does not read it for browsing.", bound),
		errs.WithBound(errs.BoundUpstreamDocumentBytes, bound, size, errs.RaisedBy(errs.RaisedByOperator, "proxy.catalogue.max_document_bytes")),
		errs.WithCause(cause))
}
