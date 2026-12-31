// Package catalogue is the engine of the upstream catalogue of remote repositories (remote-curation.md R-CUR-007 to R-CUR-009, package
// R3 of docs/developer/remote-curation.md): what a person sees of a remote's upstream through the management API.
//
// The engine calls a format's browsing calls (discover.Catalogue) through an upstream the composition root lends it for one call, which
// answers a document from the repository's stored copy or fetches it without storing, and refuses an artifact (R-CUR-008, Q-CUR-13):
// browsing never fills a cache. Around the call it keeps the catalogue's own budget (upstream requests per repository and per person,
// on the cluster limiter), a short per-replica cache of parsed pages, the documents a format keeps parsed and revalidates (kept.go,
// Q-CUR-296), the bounds on untrusted answers (a document's size, the call's time, a page's entries, a text's length), and the fallback
// of a capability whose upstream does not answer as expected (Q-CUR-15).
// Quader's own state of a row (delivery, stored, queued, request) is the API's, added at answer time and never cached.
package catalogue

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/observability"
	"github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/workmem"
)

// The calls, the label call of the metrics.
const (
	CallCaps     = "caps"
	CallSearch   = "search"
	CallChildren = "levels"
	CallPackage  = "package"
	// CallReadme reads a package's README through (R-CUR-028).
	CallReadme = "readme"
)

// The outcomes, the label outcome of quader_remote_catalogue_requests_total (R-CUR-019).
const (
	OutcomeOK            = "ok"
	OutcomeCached        = "cached"
	OutcomeBudget        = "budget"
	OutcomeUpstreamError = "upstream_error"
	OutcomeNotOffered    = "not_offered"
	OutcomeTooLarge      = "too_large"
	OutcomeShape         = "shape"
	// OutcomeWithheld: the search guard kept the search from the upstream (R-CUR-008).
	OutcomeWithheld = "withheld"
)

// MaxQueryRunes bounds a search's text after trimming (R-CUR-007).
const MaxQueryRunes = 128

// Settings are proxy.catalogue (R-CUR-020).
type Settings struct {
	// RequestsPerMinute bounds the upstream requests of one repository across replicas; RequestsPerMinutePerPerson those of one person
	// across repositories.
	RequestsPerMinute, RequestsPerMinutePerPerson int
	// CacheBytes bounds the parsed pages a replica keeps, 0 keeps none; CacheTTL is how long a page is kept, 0 keeps none.
	CacheBytes int64
	CacheTTL   time.Duration
	// MaxDocumentBytes bounds a document a call reads; Timeout a call.
	MaxDocumentBytes int64
	Timeout          time.Duration
}

// Target is the repository a call is for and who asks.
type Target struct {
	RepoID int64
	// Repo is the repository's qualified name: the metrics' label and the logs.
	Repo string
	// Format is the repository's format, Upstream its normalized remote.url (part of the cache's key: a changed URL is another upstream).
	Format, Upstream string
	// Evidence names the settings the upstream's documents are checked with (repository.Repository.UpstreamEvidence, Q-REPO-720), part of
	// the cache's key: a page read before a change of a key is not answered after it. "" for a format that declares none.
	Evidence string
	// Person is the caller's principal ID, the bucket of the person's budget; "" for a call that no person makes.
	Person string
	// Explicit marks a person's explicit act that asks the upstream for what the rules keep from it, so the search guard holds back
	// neither its listing of a level nor its lookup by name (Q-CUR-281): the preview of a download ahead (R-CUR-010, R-CUR-014) and the
	// check of an allow (R-CUR-015, Q-CUR-282).
	Explicit bool
}

// Lend is what the engine asks of the upstream it is lent for one call.
type Lend struct {
	// MaxBytes bounds a document or an answer the upstream reads; a larger one fails with upstream_item_too_large or
	// catalogue_answer_too_large.
	MaxBytes int64
	// Spend is called before every request the upstream sends to the network; its error stops the request and is the call's answer.
	// A document answered from the repository's stored copy costs nothing.
	Spend func(ctx context.Context) error
	// Keep is the engine's store of the documents a format keeps parsed (Q-CUR-296); nil for a call the guard withholds, which answers
	// from what the repository holds alone.
	Keep discover.Keeper
	// Withheld says that the guard withholds the call: Spend refuses every request, and the upstream neither answers from what it
	// remembers of the remote's folders nor adds to it (Q-CUR-18550).
	Withheld bool
}

// Lender lends the upstream of one call (formathost's catalogue upstream, through the composition root).
type Lender interface {
	Lend(ctx context.Context, t Target, o Lend) (discover.Upstream, error)
}

// Budget takes one unit of a bucket within its window: the cluster limiter (R-ARCH-030) in production, [Window] where none is wired.
type Budget interface {
	Take(ctx context.Context, bucket string) (ok bool, retryAfter time.Duration)
}

// Options build an [Engine].
type Options struct {
	// Catalogues finds a format's browsing calls; ok is false for a format without a remote catalogue.
	Catalogues func(format string) (discover.Catalogue, bool)
	Lender     Lender
	// Settings reads proxy.catalogue at every call.
	Settings func() Settings
	// RepoBudget and PersonBudget take the budget's units; nil takes a window of this process at the settings' values (the share of a
	// replica without Valkey is the limiter's, R-CUR-008).
	RepoBudget, PersonBudget Budget
	// Withheld is the search guard (R-CUR-002, R-CUR-008): whether the configuration in effect protects a search term from the
	// repository's upstream (repository.Routing.Protects: a block, an exclude pattern, their stems, a global claim; not the allow list of
	// mode onlyAllowed, R-CUR-009); nil withholds nothing.
	Withheld func(ctx context.Context, repoID int64, term string) (bool, error)
	// Guarded reports whether the configuration in effect can protect any term from the repository's upstream
	// (repository.Routing.ProtectsSome); a site's search then carries no text (Q-CUR-279). nil guards nothing.
	Guarded func(ctx context.Context, repoID int64) (bool, error)
	// Prerelease is the format's one rule of a pre-release (formats.PrereleaseRuleOf), by which the engine flags a lookup's versions as
	// the mirror's engine marks a plan's items (architecture.md Q-ARCH-1508); nil calls no version a pre-release.
	Prerelease func(format string) discover.PrereleaseRule
	// FailedIndexes answers, of the levels of a repository, those whose read of the index failed lately, by the level as a read's row names
	// it (queue.Service.FailedIndexes): a lookup that found nothing passes over them (Q-CUR-9860); nil knows of none.
	FailedIndexes func(ctx context.Context, repoID int64, levels []string) (map[string]remotecuration.FailedIndex, error)
	Metrics       *Metrics
	Now           func() time.Time
	Log           *slog.Logger
}

// Engine is the catalogue's engine of one process. It is safe for concurrent use.
type Engine struct {
	o     Options
	cache *pageCache
	kept  *keptDocuments
	mu    sync.Mutex
	// off are the capabilities turned off by an answer that was not as expected, until their time (R-CUR-008).
	off map[string]offEntry
}

type offEntry struct {
	reason string
	hint   discover.SearchHint
	until  time.Time
}

// maxOffEntries bounds the capabilities turned off that the engine remembers; at the bound the expired ones go, then all.
const maxOffEntries = 10000

// New builds the engine.
func New(o Options) (*Engine, error) {
	switch {
	case o.Catalogues == nil:
		return nil, errors.New("catalogue: the engine needs the formats' catalogues")
	case o.Lender == nil:
		return nil, errors.New("catalogue: the engine needs the lender of upstreams")
	case o.Settings == nil:
		return nil, errors.New("catalogue: the engine needs its settings")
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Log == nil {
		o.Log = slog.New(slog.DiscardHandler)
	}
	if o.RepoBudget == nil {
		o.RepoBudget = NewWindow(func() int { return o.Settings().RequestsPerMinute }, time.Minute, o.Now)
	}
	if o.PersonBudget == nil {
		o.PersonBudget = NewWindow(func() int { return o.Settings().RequestsPerMinutePerPerson }, time.Minute, o.Now)
	}
	return &Engine{o: o, cache: newPageCache(o.Now), kept: newKeptDocuments(o.Now, o.Settings), off: map[string]offEntry{}}, nil
}

// Caps answers the repository's capabilities (R-CUR-007), with a capability an unexpected answer turned off for its period.
func (e *Engine) Caps(ctx context.Context, t Target) (discover.CatalogueCaps, error) {
	cat, err := e.catalogue(t)
	if err != nil {
		return discover.CatalogueCaps{}, err
	}
	var caps discover.CatalogueCaps
	if err := e.call(ctx, t, CallCaps, nil, &caps, func(ctx context.Context, u discover.Upstream) (any, error) {
		c, err := cat.CatalogueCaps(ctx, u)
		return c, err
	}); err != nil {
		return discover.CatalogueCaps{}, err
	}
	if o, off := e.isOff(t, CallSearch); off && caps.Search != discover.SearchNone {
		caps.Search, caps.SearchHint, caps.SearchWindow = discover.SearchNone, o.hint, 0
	}
	if !caps.SearchHint.Valid() {
		// A format that names no hint, or one the API does not know, shows nothing rather than a code the screen cannot say.
		caps.SearchHint = ""
	}
	if !caps.Guide.Valid() {
		caps.Guide = ""
	}
	// A site the screen could not open safely is left out; a site is offered only where the upstream answers no search (R-CUR-029).
	caps.Sites = slices.DeleteFunc(slices.Clone(caps.Sites), func(s discover.SiteSearch) bool { return !discover.ValidSiteSearch(s) })
	if caps.Search != discover.SearchNone || len(caps.Sites) == 0 {
		caps.Sites = nil
	}
	caps.Sites = e.siteText(ctx, t, caps.Sites)
	caps.LevelsReason = cut(caps.LevelsReason)
	return caps, nil
}

// SearchPage is one page of a search as the engine answers it: the format's page and whether the search guard kept it from the upstream.
type SearchPage struct {
	discover.SearchPage
	// Guarded says that the search was not sent to the upstream because a word of it, or the level it searches in, names what the
	// repository keeps away from its upstream (R-CUR-008); the page is then empty.
	Guarded bool
}

// Search answers one page of a text query (R-CUR-007): 400 catalogue_not_offered where the repository has no search.
func (e *Engine) Search(ctx context.Context, t Target, q discover.SearchQuery) (SearchPage, error) {
	q.Text = strings.TrimSpace(q.Text)
	if n := utf8.RuneCountInString(q.Text); n < 1 || n > MaxQueryRunes {
		return SearchPage{}, errs.E(errs.Invalid, errs.CodeValidation, fmt.Sprintf("A search's text is 1 to %d characters.", MaxQueryRunes),
			errs.WithFields(errs.Between("q", 1, MaxQueryRunes, errs.UnitCharacters)))
	}
	q.Limit = clamp(q.Limit, discover.MaxSearchHits)
	caps, err := e.Caps(ctx, t)
	if err != nil {
		return SearchPage{}, err
	}
	if caps.Search == discover.SearchNone {
		e.o.Metrics.count(t.Repo, CallSearch, OutcomeNotOffered)
		o, _ := e.isOff(t, CallSearch)
		return SearchPage{}, notOffered(o.reason, "This repository's upstream offers no search; look a package up by its exact name.")
	}
	cat, err := e.catalogue(t)
	if err != nil {
		return SearchPage{}, err
	}
	if caps.Search == discover.SearchUpstream {
		if withheld, err := e.withheld(ctx, t, searchTerms(q)); err != nil || withheld {
			if withheld {
				e.o.Metrics.count(t.Repo, CallSearch, OutcomeWithheld)
			}
			return SearchPage{SearchPage: discover.SearchPage{Total: 0, Done: true}, Guarded: withheld}, err
		}
	}
	var page discover.SearchPage
	err = e.call(ctx, t, CallSearch, q, &page, func(ctx context.Context, u discover.Upstream) (any, error) {
		p, err := cat.Search(ctx, u, q)
		if err != nil {
			return nil, err
		}
		p.Hits = cutHits(p.Hits, q.Limit)
		return p, nil
	})
	return SearchPage{SearchPage: page}, err
}

// searchTerms are what a search sends of itself: the query as a whole, each of its words, and the level it searches in with each level
// above it (levelTerms).
func searchTerms(q discover.SearchQuery) []string {
	terms := []string{q.Text}
	if words := strings.Fields(q.Text); len(words) > 1 {
		terms = append(terms, words...)
	}
	return append(terms, levelTerms(q.Level)...)
}

// levelTerms are what the listing of a level sends of it: its path joined by `/`, cut at every `/`, outermost first, so that the
// level `acme/team` asks the guard about `acme` and `acme/team`, also where a format names a project's path in one part (GitLab's).
func levelTerms(l discover.LevelRef) []string {
	joined := strings.Join(l.Path, "/")
	var out []string
	for i, c := range joined {
		if c == '/' && i > 0 {
			out = append(out, joined[:i])
		}
	}
	if joined != "" {
		out = append(out, joined)
	}
	return out
}

// withheld asks the search guard about each term before anything of it leaves for the upstream (R-CUR-002, R-CUR-008, Q-CUR-278,
// Q-CUR-280): a term a blocking rule or an exclude pattern covers, or a namespace one covers whole, is not sent; a term only the allow
// list of mode onlyAllowed leaves out is, since the catalogue is where a decider finds what no rule allows yet (R-CUR-009). A search over
// an index the format holds itself (Debian's) is no upstream's and needs no guard.
func (e *Engine) withheld(ctx context.Context, t Target, terms []string) (bool, error) {
	if e.o.Withheld == nil {
		return false, nil
	}
	for _, term := range terms {
		if away, err := e.o.Withheld(ctx, t.RepoID, term); err != nil || away {
			return away, err
		}
	}
	return false, nil
}

// Withholds asks the search guard about a name as a lookup does, the name and every namespace it lies in (Q-CUR-280): the requests ask
// it before an ask's examination, so that a reader's ask sends no name the guard protects (R-CUR-015, Q-CUR-282).
func (e *Engine) Withholds(ctx context.Context, repoID int64, name string) (bool, error) {
	return e.withheld(ctx, Target{RepoID: repoID}, levelTerms(discover.LevelRef{Path: []string{strings.TrimSpace(name)}}))
}

// siteText leaves the field's text out of the sites' searches where the configuration can protect a term from the upstream
// (Q-CUR-279): the text goes from the person's browser, which the search guard cannot see, so a link opens the site's search empty
// rather than with a name a block protects. A guard that cannot be read leaves the text out as well.
func (e *Engine) siteText(ctx context.Context, t Target, sites []discover.SiteSearch) []discover.SiteSearch {
	if len(sites) == 0 || e.o.Guarded == nil {
		return sites
	}
	guarded, err := e.o.Guarded(ctx, t.RepoID)
	if err != nil {
		e.o.Log.Warn("the search guard could not be read; the sites' searches carry no text", "repository", t.Repo, "error", err)
	}
	if !guarded && err == nil {
		return sites
	}
	out := slices.Clone(sites)
	for i := range out {
		out[i].Query = ""
	}
	return out
}

// LevelPage is one page of a level as the engine answers it: the format's page and whether the search guard kept it from the upstream.
type LevelPage struct {
	discover.LevelPage
	// Guarded says that the level was not asked of the upstream because the search guard withholds it (Q-CUR-278): the page is what the
	// repository holds of it.
	Guarded bool
}

// Children answers one page of a level (R-CUR-007): 400 catalogue_not_offered where the repository's upstream lists none.
func (e *Engine) Children(ctx context.Context, t Target, rq discover.LevelRequest) (LevelPage, error) {
	rq.Limit = clamp(rq.Limit, discover.MaxLevelEntries)
	for _, p := range rq.Level.Path {
		if strings.TrimSpace(p) == "" || len(p) > 512 {
			return LevelPage{}, errs.RefusedField(errs.Between("level", 1, 512, errs.UnitBytes).Saying("A level's name is not empty and at most 512 bytes."))
		}
	}
	caps, err := e.Caps(ctx, t)
	if err != nil {
		return LevelPage{}, err
	}
	if len(caps.Levels) == 0 && caps.LevelsReason != "" {
		e.o.Metrics.count(t.Repo, CallChildren, OutcomeNotOffered)
		return LevelPage{}, notOffered(caps.LevelsReason, "")
	}
	cat, err := e.catalogue(t)
	if err != nil {
		return LevelPage{}, err
	}
	withheld := false
	if !t.Explicit {
		if withheld, err = e.withheld(ctx, t, levelTerms(rq.Level)); err != nil {
			return LevelPage{}, err
		}
	}
	if withheld {
		return e.storedLevel(ctx, t, cat, rq)
	}
	var page discover.LevelPage
	err = e.call(ctx, t, CallChildren, rq, &page, func(ctx context.Context, u discover.Upstream) (any, error) {
		return children(ctx, cat, u, rq)
	})
	return LevelPage{LevelPage: page}, err
}

// storedLevel answers a level the guard withholds from what the repository holds alone (Q-CUR-278): the call's upstream refuses every
// request to the network (stored), so a format answers from a stored document or from the rows it parsed (Debian's) and asks the
// upstream nothing. A listing that would need the upstream answers an empty page; either answer is Guarded, and none says that the
// upstream does not have the level, since it was not asked. Kept under a key of its own, so a page the upstream answered before the
// block is not shown for it.
func (e *Engine) storedLevel(ctx context.Context, t Target, cat discover.Catalogue, rq discover.LevelRequest) (LevelPage, error) {
	var page discover.LevelPage
	err := stored(ctx, e, t, CallChildren, rq, &page, func(ctx context.Context, u discover.Upstream) (discover.LevelPage, error) {
		return children(ctx, cat, u, rq)
	}, discover.LevelPage{Total: 0, Done: true})
	if err != nil {
		return LevelPage{}, err
	}
	page.Unknown = nil
	return LevelPage{LevelPage: page, Guarded: true}, nil
}

// stored runs a call the guard withholds from what the repository holds alone (Q-CUR-278, Q-CUR-280): its upstream refuses every request
// to the network with discover.ErrWithheld and is lent no kept document (Q-CUR-296), and a call that failed because it was refused
// answers none, the answer of nothing held; a format that read a part from the store answers that part (discover.PackageInfo.HeldPart). The page is kept under a key of its own, apart from one the upstream answered.
func stored[P any](ctx context.Context, e *Engine, t Target, call string, args any, into *P, run func(context.Context, discover.Upstream) (P, error), none P) error {
	var refused atomic.Bool
	refuse := func(context.Context) error {
		refused.Store(true)
		return discover.ErrWithheld
	}
	return e.callWith(ctx, t, call, struct {
		Withheld bool
		Args     any
	}{true, args}, into, callHow{spend: refuse, outcome: OutcomeWithheld}, func(ctx context.Context, u discover.Upstream) (any, error) {
		p, err := run(ctx, u)
		if err != nil && refused.Load() {
			return none, nil
		}
		return p, err
	})
}

// children reads one page of a level through the format and holds it to the page's bounds.
func children(ctx context.Context, cat discover.Catalogue, u discover.Upstream, rq discover.LevelRequest) (discover.LevelPage, error) {
	p, err := cat.Children(ctx, u, rq)
	if err != nil {
		return discover.LevelPage{}, err
	}
	if len(p.Levels)+len(p.Packages) > rq.Limit {
		p.Packages = p.Packages[:max(0, rq.Limit-len(p.Levels))]
		p.Levels = p.Levels[:min(len(p.Levels), rq.Limit)]
	}
	p.Unread = slices.DeleteFunc(p.Unread, func(l string) bool { return !slices.Contains(p.Levels, l) })
	p.Packages = cutHits(p.Packages, rq.Limit)
	if p.Unknown != nil && len(p.Levels)+len(p.Packages) > 0 {
		p.Unknown = nil // a level that lists something is known, whatever the format said (Q-CUR-165)
	}
	return p, nil
}

// PackagePage is a package as the engine answers a lookup: the format's package and whether the search guard kept the lookup from the
// upstream.
type PackagePage struct {
	discover.PackageInfo
	// Guarded says that the name, or a namespace it lies in, is one the search guard withholds (Q-CUR-280): the lookup was answered from
	// what the repository holds and was not asked of the upstream, so a package not Found is not one the upstream lacks.
	Guarded bool
	// Asked is the version the lookup's text named beside the name (Q-CUR-288): the versions answered are those it matches, as a filter
	// the person typed. "" for none, and for a page asked with a filter or a cursor of its own.
	Asked string
	// FailedIndexes are, beside a catalogue_not_indexed, the levels the lookup passed over because their read of the index failed lately,
	// in the remote's order (Q-CUR-9860).
	FailedIndexes []remotecuration.FailedIndex
}

// Package looks a package up by its exact name and answers one page of its versions (R-CUR-007): 404 catalogue_not_found when the
// upstream does not have it. A name the search guard withholds is answered from what the repository holds, Guarded, and not Found where
// it holds nothing of it (Q-CUR-280).
//
// The name is read first as the format reads a lookup's text (Read): a copied command or a page's address as the name it holds, so that
// the guard and the upstream see that name. A version the text names filters the versions of a first page asked without a filter
// (Q-CUR-288).
func (e *Engine) Package(ctx context.Context, t Target, name string, rq discover.VersionsRequest) (PackagePage, error) {
	typed, err := e.Read(t, name)
	if err != nil {
		return PackagePage{}, err
	}
	asked := ""
	if typed.Version != "" && rq.Filter == "" && len(rq.Cursor) == 0 {
		rq.Filter, asked = typed.Version, typed.Version
	}
	p, err := e.pkg(ctx, t, typed.Name, rq, discover.MaxVersionsOnPage)
	p.Asked = asked
	return p, err
}

// Versions reads one page of a package's versions of any size, for a preview that counts them (R-CUR-010) and the check of an allow
// (R-CUR-015): a page of the bulk's bound, so that a document is read once where the format holds the list whole. Their targets are
// Explicit; a name the guard withholds from another answers 404 catalogue_not_found where the repository holds nothing of it or a part. The name
// is the package's, as a download or an ask stores it: a copied command is read by the lookup alone (Package), never here, so that what
// is previewed is what a download of the same name fetches (Q-CUR-286).
func (e *Engine) Versions(ctx context.Context, t Target, name string, rq discover.VersionsRequest) (discover.PackageInfo, error) {
	name, err := CheckName(name)
	if err != nil {
		return discover.PackageInfo{}, err
	}
	p, err := e.pkg(ctx, t, name, rq, max(rq.Limit, 1))
	switch {
	case err == nil && p.Guarded && !p.Found:
		return p.PackageInfo, errs.E(errs.NotFound, errs.CodeCatalogueNotFound,
			t.Repo+" keeps "+name+" away from its upstream and holds nothing of it; it was not looked up there.")
	case err == nil && p.HeldPart:
		return discover.PackageInfo{}, errs.E(errs.NotFound, errs.CodeCatalogueNotFound,
			t.Repo+" keeps "+name+" away from its upstream and holds only a part of its versions; the rest was not looked up there.")
	case err == nil && p.Partial:
		// A part of the list stands for the whole neither in a bulk's count nor in the check of an allow (Q-CUR-299): the call answers
		// as the budget that stopped the read, and the next one reads on.
		return discover.PackageInfo{}, budgetError(partialRetry, fmt.Sprintf(
			"The upstream's list of the versions of %s is not read whole yet: a budget stopped the read, and the next call reads on from where it stopped.", name))
	}
	return p.PackageInfo, err
}

// partialRetry is the Retry-After of a call that needs a list whole and found a part of it (Q-CUR-299).
const partialRetry = 10 * time.Second

// MaxNameBytes bounds the package name of a lookup and of a README call: the longest name a package has (Q-REPO-746).
const MaxNameBytes = 1024

// lookupName is the refusal of a lookup's name, empty or longer than MaxNameBytes.
func lookupName(name string) errs.FieldError {
	if name == "" {
		return errs.Required("/name", "a package name")
	}
	return errs.AtMost("/name", MaxNameBytes, errs.UnitBytes)
}

// CheckName reads the name of a lookup: trimmed, not empty and at most MaxNameBytes; 422 validation_failed on /name otherwise.
func CheckName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > MaxNameBytes {
		return "", errs.E(errs.Invalid, errs.CodeValidation, "A lookup names a package of at most 1,024 bytes.",
			errs.WithFields(lookupName(name)))
	}
	return name, nil
}

// Read reads a lookup's text as the repository's format reads it (R-CUR-029, Q-CUR-286): trimmed and at most MaxNameBytes, then, where the
// format's catalogue is a discover.LookupReader, the name a copied command or a page's address holds, the name's shapes and the version
// it names; a text of no shape the format reads is its validation_failed on /name, before any request. A format without the reader keeps the text.
func (e *Engine) Read(t Target, text string) (discover.Typed, error) {
	text, err := CheckName(text)
	if err != nil {
		return discover.Typed{}, err
	}
	cat, err := e.catalogue(t)
	if err != nil {
		return discover.Typed{}, err
	}
	r, ok := cat.(discover.LookupReader)
	if !ok {
		return discover.Typed{Name: text}, nil
	}
	base, _ := url.Parse(t.Upstream) //nolint:errcheck // a stored upstream URL reads; a reader handed nil knows no preset
	typed, err := r.ReadLookup(base, text)
	if err != nil {
		return discover.Typed{}, err
	}
	if typed.Name, err = CheckName(typed.Name); err != nil {
		return discover.Typed{}, err
	}
	return typed, nil
}

func (e *Engine) pkg(ctx context.Context, t Target, name string, rq discover.VersionsRequest, bound int) (PackagePage, error) {
	rq.Limit = clamp(rq.Limit, bound)
	if len(rq.Filter) > 128 {
		rq.Filter = rq.Filter[:128]
	}
	cat, err := e.catalogue(t)
	if err != nil {
		return PackagePage{}, err
	}
	guarded := false
	if !t.Explicit {
		// A lookup sends the name and every namespace it lies in (`@acme` of `@acme/secret`), as a level's listing does.
		if guarded, err = e.withheld(ctx, t, levelTerms(discover.LevelRef{Path: []string{name}})); err != nil {
			return PackagePage{}, err
		}
	}
	args := struct {
		Name string
		RQ   discover.VersionsRequest
	}{name, rq}
	run := func(ctx context.Context, u discover.Upstream) (discover.PackageInfo, error) {
		p, err := cat.Package(ctx, u, name, rq)
		if err != nil {
			return discover.PackageInfo{}, err
		}
		return e.prereleases(t, e.bound(t, p, rq)), nil
	}
	var info discover.PackageInfo
	if guarded {
		if err := stored(ctx, e, t, CallPackage, args, &info, run, discover.PackageInfo{}); err != nil {
			return PackagePage{}, err
		}
		if !info.Found {
			info = discover.PackageInfo{Name: name}
		}
		return PackagePage{PackageInfo: info, Guarded: true}, nil
	}
	err = e.call(ctx, t, CallPackage, args, &info, func(ctx context.Context, u discover.Upstream) (any, error) { return run(ctx, u) })
	if err != nil {
		return PackagePage{}, err
	}
	switch {
	case !info.Found && info.Indexed:
		next, failed, err := e.passOver(ctx, t, info.UnreadIndexes)
		if err != nil {
			return PackagePage{}, err
		}
		return PackagePage{PackageInfo: info, FailedIndexes: failed}, notIndexed(t, name, info.IndexesRead, next, failed)
	case !info.Found:
		return PackagePage{PackageInfo: info}, NotFound(t, name)
	}
	return PackagePage{PackageInfo: info}, nil
}

// NotFound is the answer of a lookup of a name the upstream does not have, and of one the caller may not read (Q-CUR-343).
func NotFound(t Target, name string) error {
	return errs.E(errs.NotFound, errs.CodeCatalogueNotFound, "The upstream of "+t.Repo+" does not have a package named "+name+".")
}

// notIndexed is the answer of a lookup a format answers from the indexes Quader holds of the upstream, whose upstream looks no name up
// (Q-CUR-287): 404 catalogue_not_indexed, with indexesRead false while Quader holds no index of the upstream, and never a word that
// the upstream does not have the package. index names next, the next level whose index Quader has not read, as a read of the index takes
// it (POST …/downloads with the level index), where there is one (Q-CUR-297, Q-CUR-301): the screen reads it and asks again, until the
// package is found or no level is left to read. The levels passed over because their read failed are named in the detail; the API adds
// their failures as the caller reads them (Q-CUR-9860).
func notIndexed(t Target, name string, read bool, next string, failed []remotecuration.FailedIndex) error {
	detail := "Quader has read no package index of the upstream of " + t.Repo + " yet, so it cannot look up " + name +
		"; an index is read when a client reads it through the repository, or by a read of the index."
	if read {
		detail = "None of the package indexes Quader has read of the upstream of " + t.Repo + " lists " + name +
			"; the upstream may list it in an index no client has read through the repository yet."
	}
	opts := []errs.Option{errs.WithExtension("indexesRead", read)}
	if next != "" {
		opts = append(opts, errs.WithExtension("index", next))
		if read {
			detail = "None of the package indexes Quader has read of the upstream of " + t.Repo + " lists " + name +
				"; the index of " + next + " is not read yet."
		}
	}
	if len(failed) > 0 {
		levels := make([]string, len(failed))
		for i, f := range failed {
			levels[i] = f.Level
		}
		detail += " Not read, because their last read failed: " + strings.Join(levels, ", ") + "."
	}
	return errs.E(errs.NotFound, errs.CodeCatalogueNotIndexed, detail, opts...)
}

// passOver parts the levels whose index is not read, in the remote's order, into the next one a lookup reads, as a read of the index names
// it, and those whose read failed lately: one level that fails holds no level after it (Q-CUR-9860).
func (e *Engine) passOver(ctx context.Context, t Target, unread [][]string) (next string, failed []remotecuration.FailedIndex, err error) {
	levels := make([]string, len(unread))
	for i, path := range unread {
		levels[i] = discover.FormatLevel(discover.LevelRef{Path: path})
	}
	lately := map[string]remotecuration.FailedIndex{}
	if len(levels) > 0 && e.o.FailedIndexes != nil {
		if lately, err = e.o.FailedIndexes(ctx, t.RepoID, levels); err != nil {
			return "", nil, err
		}
	}
	for _, l := range levels {
		if f, ok := lately[l]; ok {
			failed = append(failed, f)
		} else if next == "" {
			next = l
		}
	}
	return next, failed, nil
}

// bound holds a package to the bounds of a lookup's answer: its texts cut, at most the page's versions, no attestation among a version's
// platforms; a README it carried is kept for the README call and not answered with the package.
func (e *Engine) bound(t Target, p discover.PackageInfo, rq discover.VersionsRequest) discover.PackageInfo {
	p.Description = discover.CutText(p.Description)
	p.DisplayName = discover.CutText(p.DisplayName)
	p.Keywords = discover.CutKeywords(p.Keywords)
	p.About = discover.CutAbout(p.About)
	if p.Readme != nil {
		// A README the lookup's answers carried (npm's package document) is kept for the README call, never answered with the
		// package: the package is every reader's, the README the wiki's (R-CUR-028).
		e.keepReadme(t, p.Name, *p.Readme)
		p.Readme = nil
	}
	if len(p.Versions) > rq.Limit {
		p.Versions = p.Versions[:rq.Limit]
	}
	// An attestation manifest is no platform of the image, whichever format's catalogue named it.
	for i := range p.Versions {
		p.Versions[i].Platforms = platformsOf(p.Versions[i].Platforms)
	}
	return p
}

// prereleases flags every version of the page by the format's one rule of a pre-release (remote-curation.md R-CUR-007, architecture.md
// Q-ARCH-1508), whichever catalogue answered: the number's answer, and a flag the catalogue set by the upstream's data only for a format
// that declares one (catalog.Facts.PrereleaseFlag); a flag of any other format is its own rule and is dropped. The badge of the tab
// Upstream, a download's includePrereleases, an exposure rule and the mirror then say the same of one version.
func (e *Engine) prereleases(t Target, p discover.PackageInfo) discover.PackageInfo {
	var rule discover.PrereleaseRule
	if e.o.Prerelease != nil {
		rule = e.o.Prerelease(t.Format)
	}
	for i, v := range p.Versions {
		flagged := v.Flagged(discover.FlagPrerelease)
		switch pre := rule.Of(v.Version, flagged); {
		case pre && !flagged:
			p.Versions[i].Flags = append(slices.Clip(v.Flags), discover.FlagPrerelease)
		case !pre && flagged:
			rest := slices.DeleteFunc(slices.Clone(v.Flags), func(f string) bool { return f == discover.FlagPrerelease })
			p.Versions[i].Flags = nil
			if len(rest) > 0 {
				p.Versions[i].Flags = rest
			}
		}
	}
	return p
}

// readmeArgs are the arguments of a README call, part of its key in the cache.
type readmeArgs struct {
	Name, Version string
}

// MaxReadmeVersionBytes bounds the version a README call names.
const MaxReadmeVersionBytes = 256

// Readme answers the README of a package's version, read through and not stored (R-CUR-028): one request at most beyond the lookup,
// within the budget, the timeout and the bounds of every call, kept in the cache for its period like a page. 422 not_applicable
// for a format whose upstream serves no README (OCI, Debian); a version without one is a Readme with Found false, and a README on a
// host the repository does not reach one with Unreachable set. A name the search guard withholds is answered from what the repository
// holds (Q-CUR-280).
func (e *Engine) Readme(ctx context.Context, t Target, name, version string) (discover.Readme, error) {
	name, version = strings.TrimSpace(name), strings.TrimSpace(version)
	if name == "" || len(name) > MaxNameBytes || len(version) > MaxReadmeVersionBytes {
		f := lookupName(name)
		if name != "" && len(name) <= MaxNameBytes {
			f = errs.AtMost("/version", MaxReadmeVersionBytes, errs.UnitBytes)
		}
		return discover.Readme{}, errs.E(errs.Invalid, errs.CodeValidation, "A README names a package of at most 1,024 bytes and a version of at most 256.",
			errs.WithFields(f))
	}
	cat, err := e.catalogue(t)
	if err != nil {
		return discover.Readme{}, err
	}
	doc, ok := cat.(discover.Documented)
	if !ok {
		e.o.Metrics.count(t.Repo, CallReadme, OutcomeNotOffered)
		return discover.Readme{}, errs.E(errs.Unprocessable, errs.CodeNotApplicable, "The format "+t.Format+" has no README its upstream serves.")
	}
	run := func(ctx context.Context, u discover.Upstream) (discover.Readme, error) {
		got, err := doc.Readme(ctx, u, name, version)
		if err != nil {
			return discover.Readme{}, err
		}
		if got.Version == "" {
			got.Version = version
		}
		got.Unreachable = cut(got.Unreachable)
		return discover.CutReadme(got), nil
	}
	var r discover.Readme
	guarded := false
	if !t.Explicit {
		if guarded, err = e.withheld(ctx, t, levelTerms(discover.LevelRef{Path: []string{name}})); err != nil {
			return discover.Readme{}, err
		}
	}
	if guarded {
		// The README of a name the guard withholds is the one the repository holds, as its lookup is (Q-CUR-280).
		err = stored(ctx, e, t, CallReadme, readmeArgs{name, version}, &r, run, discover.Readme{Version: version})
		return r, err
	}
	err = e.call(ctx, t, CallReadme, readmeArgs{name, version}, &r, func(ctx context.Context, u discover.Upstream) (any, error) { return run(ctx, u) })
	return r, err
}

// keepReadme keeps a README a lookup carried under the keys of the README call that would read it: by its version and by none.
func (e *Engine) keepReadme(t Target, name string, r discover.Readme) {
	st := e.o.Settings()
	r = discover.CutReadme(r)
	for _, v := range []string{r.Version, ""} {
		if key, err := cacheKey(t, CallReadme, readmeArgs{name, v}); err == nil {
			e.cache.put(key, r, st.CacheBytes, st.CacheTTL)
		}
	}
}

// catalogue finds the format's browsing calls. A format without a catalogue is no upstream that offers a call less: the operation does not
// apply to its repositories, 422 not_applicable (R-CUR-007, Q-ARCH-1530).
func (e *Engine) catalogue(t Target) (discover.Catalogue, error) {
	c, ok := e.o.Catalogues(t.Format)
	if !ok || c == nil {
		return nil, errs.E(errs.Unprocessable, errs.CodeNotApplicable, "The format "+t.Format+" has no upstream catalogue.")
	}
	return c, nil
}

// call runs one call: from the cache when it holds the page, else through a lent upstream within the budget, the timeout and the
// bounds, keeping a page it answers unless the page found nothing and no request reached the network (foundNothing; a request the
// spender refused reached none). into receives
// the page.
func (e *Engine) call(ctx context.Context, t Target, call string, args any, into any, run func(context.Context, discover.Upstream) (any, error)) error {
	return e.callWith(ctx, t, call, args, into, callHow{spend: e.spender(t), outcome: OutcomeOK, keep: true}, run)
}

// callHow is how a call is made: the spender of its requests to the network (the budget's, or a withheld level's refusal), the
// outcome it counts when it answers, and whether it reads the documents formats keep and the notes of folders (a withheld call does not,
// Q-CUR-296, Q-CUR-18550).
type callHow struct {
	spend   func(context.Context) error
	outcome string
	keep    bool
}

// callWith is call made as how says.
func (e *Engine) callWith(
	ctx context.Context, t Target, call string, args any, into any, how callHow, run func(context.Context, discover.Upstream) (any, error),
) error {
	st := e.o.Settings()
	key, err := cacheKey(t, call, args)
	if err != nil {
		return err
	}
	if v, ok := e.cache.get(key, st.CacheTTL); ok {
		e.o.Metrics.count(t.Repo, call, OutcomeCached)
		return assign(v, into)
	}
	start := e.o.Now()
	defer func() { e.o.Metrics.observe(call, e.o.Now().Sub(start)) }()
	timeout := st.Timeout
	if timeout <= 0 {
		timeout = 20 * time.Second
	}
	cctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	// What the lent upstream hands out is charged until it hands out the next, a document it remembers for the call until the call ends
	// (architecture.md Q-ARCH-192350).
	cctx, end := workmem.Gather(cctx)
	defer end()
	cctx = workmem.WithLast(cctx)
	var asked atomic.Bool
	lend := Lend{MaxBytes: st.MaxDocumentBytes, Withheld: !how.keep, Spend: func(ctx context.Context) error {
		if err := how.spend(ctx); err != nil {
			return err
		}
		asked.Store(true)
		return nil
	}}
	if how.keep {
		lend.Keep = e.kept
	}
	u, err := e.o.Lender.Lend(cctx, t, lend)
	if err != nil {
		return e.fail(t, call, err, st, cctx)
	}
	v, err := run(cctx, u)
	if err != nil {
		return e.fail(t, call, err, st, cctx)
	}
	e.o.Metrics.count(t.Repo, call, how.outcome)
	if (asked.Load() || !foundNothing(v)) && !readsSoon(v) {
		e.cache.put(key, v, st.CacheBytes, st.CacheTTL)
	}
	return assign(v, into)
}

// readsSoon says that a page names a level whose index Quader has not read yet (Q-CUR-272), is a lookup answered from the indexes
// Quader read that did not find the name (Q-CUR-297), or a lookup answered from the part of a list a stopped read gathered (Q-CUR-299):
// it changes as soon as a read ends, so it is never kept, and the next call reads on.
func readsSoon(v any) bool {
	switch p := v.(type) {
	case discover.LevelPage:
		return len(p.Unread) > 0
	case discover.PackageInfo:
		return (p.Indexed && !p.Found) || p.Partial
	}
	return false
}

// foundNothing says that a page found nothing: a package not found, a search without a hit, a level without an entry. Such a page is
// kept only when the upstream was asked for it (Q-CUR-164): a format that answers from what Quader holds of the upstream (Debian's
// parsed indexes, R-DEB-036) finds the package once its index is parsed, and keeping "nothing" would hide it for the cache's period,
// while a request it does not send needs no budget protected.
func foundNothing(v any) bool {
	switch p := v.(type) {
	case discover.PackageInfo:
		return !p.Found
	case discover.SearchPage:
		return len(p.Hits) == 0
	case discover.LevelPage:
		return len(p.Levels) == 0 && len(p.Packages) == 0
	case discover.Readme:
		return !p.Found && p.Unreachable == ""
	}
	return false
}

// spender takes one unit of the person's budget and one of the repository's before a request goes to the network (R-CUR-008).
func (e *Engine) spender(t Target) func(context.Context) error {
	return func(ctx context.Context) error {
		if t.Person != "" {
			if ok, after := e.o.PersonBudget.Take(ctx, "person:"+t.Person); !ok {
				return budgetError(after, fmt.Sprintf("Your upstream catalogue requests of the last minute reached proxy.catalogue.requests_per_minute_per_person (%d).",
					e.o.Settings().RequestsPerMinutePerPerson))
			}
		}
		if ok, after := e.o.RepoBudget.Take(ctx, fmt.Sprintf("repo:%d", t.RepoID)); !ok {
			return budgetError(after, fmt.Sprintf("The upstream catalogue requests of %s in the last minute reached proxy.catalogue.requests_per_minute (%d).",
				t.Repo, e.o.Settings().RequestsPerMinute))
		}
		return nil
	}
}

func budgetError(after time.Duration, detail string) error {
	return errs.E(errs.RateLimited, errs.CodeCatalogueBudgetExhausted, detail, errs.WithRetryAfter(max(after, time.Second)))
}

// fail maps the error of a call to the API's answer and counts its outcome.
func (e *Engine) fail(t Target, call string, err error, st Settings, ctx context.Context) error { //nolint:revive // the context is the call's, read for its deadline
	var unavailable *discover.UnavailableError
	switch {
	case errors.As(err, &unavailable):
		e.turnOff(t, call, offEntry{reason: unavailable.Reason, hint: unavailable.Hint}, st.CacheTTL)
		outcome := OutcomeNotOffered
		if unavailable.Shape {
			outcome = OutcomeShape
		}
		e.o.Metrics.count(t.Repo, call, outcome)
		return notOffered(unavailable.Reason, "")
	case errors.Is(err, discover.ErrNotOffered):
		e.o.Metrics.count(t.Repo, call, OutcomeNotOffered)
		return notOffered("", "This repository's upstream does not answer this call of the catalogue.")
	case ctx.Err() != nil && errors.Is(ctx.Err(), context.DeadlineExceeded) && (errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled)):
		e.o.Metrics.count(t.Repo, call, OutcomeTooLarge)
		return errs.E(errs.UpstreamFailed, errs.CodeCatalogueAnswerTooLarge,
			fmt.Sprintf("The call took longer than proxy.catalogue.timeout (%s); Quader does not wait longer for the upstream's answer.", st.Timeout))
	}
	if rl, ok := discover.AsRateLimited(err); ok {
		e.o.Metrics.count(t.Repo, call, OutcomeBudget)
		after, _ := rl.RetryAfter()
		return budgetError(after, "The upstream of "+t.Repo+" rate limits Quader; the catalogue does not retry within the call.")
	}
	if ee, ok := errs.As(err); ok {
		if tooLarge := tooLargeAnswer(ee, err); tooLarge != nil {
			e.o.Metrics.count(t.Repo, call, OutcomeTooLarge)
			return tooLarge
		}
		switch ee.Code {
		case errs.CodeCatalogueBudgetExhausted:
			e.o.Metrics.count(t.Repo, call, OutcomeBudget)
			return ee
		case errs.CodeCatalogueNotOffered:
			e.o.Metrics.count(t.Repo, call, OutcomeNotOffered)
			return ee
		case errs.CodeValidation:
			// A name of no shape the format reads (R-CUR-029): answered before any request reached the upstream, and counted as no
			// outcome of the upstream's.
			return ee
		}
		e.o.Metrics.count(t.Repo, call, OutcomeUpstreamError)
		return ee
	}
	e.o.Metrics.count(t.Repo, call, OutcomeUpstreamError)
	e.o.Log.Warn("a call of the upstream catalogue failed", "repository", t.Repo, "call", call, "error", err)
	return errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The upstream's answer could not be read for the catalogue: "+cut(observability.Scrub(err.Error())))
}

// tooLargeAnswer is the catalogue's refusal of an answer past a bound, nil for any other error. It names the bound that was crossed in the
// words of whoever applied it (R-CUR-008, Q-CUR-27540): the catalogue's setting where the lent upstream applied that one, else a format's
// own bound, which that setting does not raise. The mark stays with the cause.
func tooLargeAnswer(ee *errs.Error, err error) error {
	if ee.Code == errs.CodeCatalogueAnswerTooLarge {
		return ee
	}
	if _, over := errs.BoundOf(err); !over && ee.Code != errs.CodeUpstreamItemTooLarge {
		return nil
	}
	return errs.E(errs.UpstreamFailed, errs.CodeCatalogueAnswerTooLarge, ee.Detail, errs.WithCause(err))
}

// turnOff turns a capability off for the cache period: the next calls answer catalogue_not_offered with the reason, and the caps name
// the hint (SearchHintNoSearch where the format named none).
func (e *Engine) turnOff(t Target, call string, o offEntry, ttl time.Duration) {
	if ttl <= 0 {
		ttl = time.Minute // the cache keeps nothing; a minute still spares the upstream a request a call
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	now := e.o.Now()
	if len(e.off) >= maxOffEntries {
		for k, v := range e.off {
			if now.After(v.until) {
				delete(e.off, k)
			}
		}
		if len(e.off) >= maxOffEntries {
			clear(e.off)
		}
	}
	if o.hint == "" {
		o.hint = discover.SearchHintNoSearch
	}
	o.until = now.Add(ttl)
	e.off[offKey(t, call)] = o
	e.cache.dropCaps(t)
}

func (e *Engine) isOff(t Target, call string) (offEntry, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	o, ok := e.off[offKey(t, call)]
	if !ok {
		return offEntry{}, false
	}
	if e.o.Now().After(o.until) {
		delete(e.off, offKey(t, call))
		return offEntry{}, false
	}
	return o, true
}

func offKey(t Target, call string) string {
	return fmt.Sprintf("%d\x00%s\x00%s", t.RepoID, t.Upstream, call)
}

func notOffered(reason, deflt string) error {
	if reason == "" {
		reason = deflt
	}
	if reason == "" {
		reason = "This repository's upstream does not answer this call of the catalogue."
	}
	return errs.E(errs.Invalid, errs.CodeCatalogueNotOffered, reason)
}

// clamp is a page's limit: the bound when it is 0 or larger.
func clamp(limit, bound int) int {
	if limit <= 0 || limit > bound {
		return bound
	}
	return limit
}

// cutHits keeps at most limit hits and cuts their texts.
func cutHits(hits []discover.Hit, limit int) []discover.Hit {
	if len(hits) > limit {
		hits = hits[:limit]
	}
	for i := range hits {
		hits[i].Description = discover.CutText(hits[i].Description)
		hits[i].Latest = cut(hits[i].Latest)
		hits[i].Keywords = discover.CutKeywords(hits[i].Keywords)
	}
	return hits
}

func cut(s string) string { return discover.CutText(s) }

// cacheKey is the key of a page: the repository, its upstream and the settings its documents are checked with, the call and its arguments.
func cacheKey(t Target, call string, args any) (string, error) {
	b, err := json.Marshal(args)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%d\x00%s\x00%s\x00%s\x00%s", t.RepoID, t.Upstream, t.Evidence, call, b), nil
}

// assign hands a page to the caller: the cache holds values of the call's own type.
func assign(v any, into any) error {
	switch dst := into.(type) {
	case *discover.CatalogueCaps:
		c, ok := v.(discover.CatalogueCaps)
		if !ok {
			return errors.New("catalogue: the cached capabilities are of another type")
		}
		c.Levels, c.Hosts = append([]string(nil), c.Levels...), append([]string(nil), c.Hosts...)
		*dst = c
	case *discover.SearchPage:
		p, ok := v.(discover.SearchPage)
		if !ok {
			return errors.New("catalogue: the cached search page is of another type")
		}
		p.Hits = append([]discover.Hit(nil), p.Hits...)
		*dst = p
	case *discover.LevelPage:
		p, ok := v.(discover.LevelPage)
		if !ok {
			return errors.New("catalogue: the cached level page is of another type")
		}
		p.Levels, p.Packages = append([]string(nil), p.Levels...), append([]discover.Hit(nil), p.Packages...)
		if p.Unknown != nil {
			u := *p.Unknown
			p.Unknown = &u
		}
		*dst = p
	case *discover.PackageInfo:
		p, ok := v.(discover.PackageInfo)
		if !ok {
			return errors.New("catalogue: the cached package is of another type")
		}
		p.Versions = append([]discover.VersionFacts(nil), p.Versions...)
		p.About.Links = append([]discover.Link(nil), p.About.Links...)
		p.About.Dependencies = append([]discover.Dependency(nil), p.About.Dependencies...)
		*dst = p
	case *discover.Readme:
		r, ok := v.(discover.Readme)
		if !ok {
			return errors.New("catalogue: the cached README is of another type")
		}
		*dst = r
	default:
		return fmt.Errorf("catalogue: no page of type %T", into)
	}
	return nil
}

// attestationPlatform is the platform an OCI image index names an attestation manifest with (a provenance, an SBOM): no image of a
// platform, which an upstream's tag list names among the platforms all the same (Docker Hub's "images").
const attestationPlatform = "unknown/unknown"

// platformsOf is the platforms a version's row shows (R-CUR-009): without attestationPlatform, for every format's catalogue that names
// platforms. Nil stays nil.
func platformsOf(ps []string) []string {
	if !slices.Contains(ps, attestationPlatform) {
		return ps
	}
	return slices.DeleteFunc(slices.Clone(ps), func(p string) bool { return p == attestationPlatform })
}

// ServesReadme reports whether the format's upstream serves a package's README to the README call (R-CUR-028).
func (e *Engine) ServesReadme(format string) bool {
	c, ok := e.o.Catalogues(format)
	if !ok || c == nil {
		return false
	}
	_, ok = c.(discover.Documented)
	return ok
}
