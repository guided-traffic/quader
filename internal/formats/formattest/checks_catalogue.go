package formattest

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// CheckCatalogue is check 22 (remote-curation.md R-CUR-007, R-CUR-022), for a format with the class remote: against a fake upstream in
// process that answers the fixture's canned documents, each call the repository's capabilities offer answers pages whose names the
// format's name rule accepts, whose cursor continues and that end Done (a search may end Truncated at its window); a call they do not
// offer answers discover.ErrNotOffered, and so does every call the format's declaration gives a reason for; a package lookup answers
// canonical versions and a name the upstream does not have Found false; a level the upstream does not have, where the case names one,
// answers a page that lists nothing and says Unknown within three reads of the upstream (Q-CUR-165); an answer above the catalogue's bound fails with
// catalogue_answer_too_large; and no call reaches a host outside the upstream and the hosts the capabilities declare. A format whose
// upstream serves READMEs (discover.Documented, R-CUR-028) answers the README of the version the lookup's About names within two reads
// of the upstream (the README and the document that names its address), and the lookup's About names the case's licence. A repository
// whose upstream answers no search names the guide of its names, and a site of the provider only as an https search of the list's kinds;
// a case's Malformed name answers 422 validation_failed on /name without a read of the upstream, read first as the engine reads it where
// the catalogue is a discover.LookupReader, whose reading of Package answers Package (R-CUR-029, Q-CUR-286). A version carries the flag
// prerelease only by the upstream's data the format declares (catalog.Facts.PrereleaseFlag), never as its number says (Q-ARCH-1507).
const CheckCatalogue Check = 22

// CatalogueFixture is the fixture of check 22: one case per upstream of the format whose capabilities differ (a preset with its
// operator's API and a registry without).
type CatalogueFixture struct {
	Cases []CatalogueCase
}

// CatalogueCase is one remote repository of the format with a fake upstream.
type CatalogueCase struct {
	Name string
	// Base is the repository's remote.url; Settings the format's member of its document, nil for none.
	Base     string
	Settings json.RawMessage
	// Answers are the fake upstream's answers to Get and Head, by the URL the format sends (URL.String()); a URL not in the map answers
	// 404. Documents are the repository's metadata documents by path, or by path, NUL and variant; a path not in the map is not there.
	Answers   map[string]CannedAnswer
	Documents map[string][]byte
	// Refused are the errors a document's path answers in place of its document, as the engine answers an upstream's refusal.
	Refused map[string]error
	// Search is the text of the search case, Level the path of the level case ([] for the root), Package the name the lookup reads (at
	// least two versions) and Absent a name the upstream does not have. Malformed is a name of no shape the lookup reads, "" for none
	// (R-CUR-029).
	Search    string
	Level     []string
	Package   string
	Absent    string
	Malformed string
	// Limit is the page size of every call, small enough that the search, the level and the versions each take more than one page.
	Limit int
	// UnknownLevel is the path of a level the upstream does not have, for an upstream that tells an unknown level from an empty one:
	// Children answers a page that lists nothing with Unknown set, reading the upstream at most maxUnknownReads times (Q-CUR-165), and
	// naming UnknownSuggestion as its suggestion ("" for none). Empty for an upstream that does not tell the two apart.
	UnknownLevel      []string
	UnknownSuggestion string
	// ExpectSearchUnavailable says that the case's upstream does not answer the search as the format expects (a registry without the
	// route, an undocumented endpoint that changed): Search answers a *discover.UnavailableError, which the engine turns into "no search"
	// for its cache period (R-CUR-008).
	ExpectSearchUnavailable bool
	// Seed stores what the format reads besides the fake upstream (a Debian remote's parsed indexes) in a Host built for the case and
	// binds the format to it; nil stores nothing.
	Seed func(h *Host) error
	// License is the licence the lookup's About names for Package's newest version (R-CUR-028); "" for an upstream whose answers tell
	// none.
	License string
	// Readme is a text the README of Package holds, for a format whose upstream serves READMEs; NoReadme says that the case's upstream
	// has none for it (a feed that announces no address, a version without one). A Documented format's case names one of the two.
	Readme   string
	NoReadme bool
}

// CannedAnswer is one answer of the fake upstream.
type CannedAnswer struct {
	Status int
	Body   []byte
	Header http.Header
}

// fakeCatalogueUpstream is the fake upstream of a case: it answers the canned documents and records the hosts the format asks.
type fakeCatalogueUpstream struct {
	base     *url.URL
	settings json.RawMessage
	answers  map[string]CannedAnswer
	docs     map[string][]byte
	refused  map[string]error
	repoID   int64
	// bound is the largest body it hands over; a larger one fails with catalogue_answer_too_large, as the catalogue's upstream does.
	bound int64
	mu    sync.Mutex
	hosts []string
	reads int
	asked []string
}

var (
	_ discover.Upstream       = (*fakeCatalogueUpstream)(nil)
	_ discover.Header         = (*fakeCatalogueUpstream)(nil)
	_ discover.RepositoryIDer = (*fakeCatalogueUpstream)(nil)
	_ discover.Dated          = (*fakeCatalogueUpstream)(nil)
)

func (u *fakeCatalogueUpstream) Base() *url.URL            { b := *u.base; return &b }
func (u *fakeCatalogueUpstream) Settings() json.RawMessage { return u.settings }
func (u *fakeCatalogueUpstream) RepositoryID() int64       { return u.repoID }

func (u *fakeCatalogueUpstream) tooLarge() error {
	return errs.E(errs.UpstreamFailed, errs.CodeCatalogueAnswerTooLarge, "the kit's catalogue bound is "+strconv.FormatInt(u.bound, 10)+" bytes")
}

func (u *fakeCatalogueUpstream) Get(_ context.Context, target *url.URL, _ string, max int64) (*discover.Response, error) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.reads++
	u.hosts = append(u.hosts, strings.ToLower(target.Hostname()))
	u.asked = append(u.asked, target.String())
	a, ok := u.answers[target.String()]
	if !ok {
		return &discover.Response{Status: http.StatusNotFound, Header: http.Header{}}, nil
	}
	bound := u.bound
	if max > 0 && max < bound {
		bound = max
	}
	if int64(len(a.Body)) > bound {
		return nil, u.tooLarge()
	}
	st := a.Status
	if st == 0 {
		st = http.StatusOK
	}
	h := a.Header
	if h == nil {
		h = http.Header{}
	}
	return &discover.Response{Status: st, Header: h, Body: a.Body}, nil
}

func (u *fakeCatalogueUpstream) Head(ctx context.Context, target *url.URL, accept string) (*discover.Response, error) {
	res, err := u.Get(ctx, target, accept, 0)
	if res != nil {
		res.Body = nil
	}
	return res, err
}

func (u *fakeCatalogueUpstream) Document(_ context.Context, path, variant string) ([]byte, bool, error) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.reads++
	if err := u.refused[path]; err != nil {
		return nil, false, err
	}
	d, ok := u.docs[path+"\x00"+variant]
	if !ok {
		d, ok = u.docs[path]
	}
	if !ok {
		return nil, false, nil
	}
	if int64(len(d)) > u.bound {
		return nil, false, u.tooLarge()
	}
	return d, true, nil
}

// DatedDocument implements [discover.Dated]: a document is the upstream's answer to this read.
func (u *fakeCatalogueUpstream) DatedDocument(ctx context.Context, path, variant string) ([]byte, bool, bool, error) {
	doc, found, err := u.Document(ctx, path, variant)
	return doc, found, found, err
}

func (*fakeCatalogueUpstream) Artifact(context.Context, string, int64) ([]byte, bool, error) {
	return nil, false, errors.New("the upstream catalogue stores nothing: it reads no artifact (R-CUR-008)")
}

// catalogue is check 22.
func (r *run) catalogue() {
	if r.f.Remote() == nil {
		r.failf("check 22 has nothing to run over: the format has no remote adapter (skip it with that reason)")
		return
	}
	cat := formats.CapabilitiesOf(r.f).Remote.Catalogue
	if cat == nil {
		r.failf("the format has the class remote and its remote adapter does not implement formats.Catalogue (R-CUR-007)")
		return
	}
	fx := r.fx.Catalogue
	if fx == nil || len(fx.Cases) == 0 {
		r.failf("the format has the class remote and no Catalogue fixture: check 22 cannot hold its catalogue to its declaration")
		return
	}
	for _, c := range fx.Cases {
		r.catalogueCase(cat, c)
	}
}

// CatalogueUpstream is the kit's fake upstream of a case for a format's own unit test of its catalogue: the case's Base, Settings,
// Answers and Documents, the catalogue's bound of 64 MiB. reads counts the requests and the documents it was asked for.
func CatalogueUpstream(c CatalogueCase) (u discover.Upstream, reads func() int, err error) {
	f, err := (*run)(nil).newCatalogueUpstream(c, 64<<20)
	if err != nil {
		return nil, nil, err
	}
	return f, func() int { f.mu.Lock(); defer f.mu.Unlock(); return f.reads }, nil
}

func (r *run) newCatalogueUpstream(c CatalogueCase, bound int64) (*fakeCatalogueUpstream, error) {
	base, err := url.Parse(c.Base)
	if err != nil || base.Host == "" {
		return nil, fmt.Errorf("the base %q is no URL", c.Base)
	}
	return &fakeCatalogueUpstream{base: base, settings: c.Settings, answers: c.Answers, docs: c.Documents, refused: c.Refused, repoID: 1, bound: bound}, nil
}

// catalogueCase runs the calls of one case.
func (r *run) catalogueCase(cat formats.Catalogue, c CatalogueCase) {
	ctx := context.Background()
	failf := func(format string, a ...any) { r.failf("catalogue case %q: "+format, append([]any{c.Name}, a...)...) }
	if c.Seed != nil {
		if err := c.Seed(r.host(formats.Remote)); err != nil {
			failf("the seed fails: %v", err)
			return
		}
	}
	u, err := r.newCatalogueUpstream(c, 64<<20)
	if err != nil {
		failf("%v", err)
		return
	}
	caps, err := cat.CatalogueCaps(ctx, u)
	if err != nil {
		failf("CatalogueCaps: %v", err)
		return
	}
	decl := r.d.Catalogue
	switch {
	case decl.NoSearch != "" && caps.Search != discover.SearchNone:
		failf("the declaration gives a reason for no search and the capabilities say %q", caps.Search)
	case decl.NoLevels != "" && len(caps.Levels) > 0:
		failf("the declaration gives a reason for no levels and the capabilities list %v", caps.Levels)
	case !caps.SearchHint.Valid():
		failf("the capabilities' search hint is %q, want one of discover.SearchHints (the screen says a sentence for each)", caps.SearchHint)
	case caps.Sizes != "known" && caps.Sizes != "perVersion" && caps.Sizes != "unknown":
		failf("the capabilities' sizes are %q, want known, perVersion or unknown", caps.Sizes)
	}
	catalogueGuide(caps, failf)
	limit := max(c.Limit, 1)
	r.catalogueSearch(ctx, cat, u, c, caps, limit, failf)
	r.catalogueLevel(ctx, cat, u, c, caps, limit, failf)
	r.cataloguePackage(ctx, cat, u, c, limit, failf)
	allowed := []string{strings.ToLower(u.base.Hostname())}
	for _, h := range caps.Hosts {
		allowed = append(allowed, strings.ToLower(h))
	}
	for _, h := range u.hosts {
		if !slices.Contains(allowed, h) {
			failf("a call reached the host %q, which is neither the upstream's nor one the capabilities declare (%v)", h, caps.Hosts)
		}
	}
	r.catalogueTooLarge(ctx, cat, c, failf)
}

// catalogueGuide holds the capabilities to the guide and the sites of R-CUR-029: a guide of the list where there is one, and one where
// the upstream answers no search; a site only where it answers none, each an https search of the list's kinds.
func catalogueGuide(caps discover.CatalogueCaps, failf func(string, ...any)) {
	switch {
	case caps.Guide != "" && !caps.Guide.Valid():
		failf("the capabilities' guide is %q, want one of discover.NameGuides (the screen says a text for each)", caps.Guide)
	case caps.Search == discover.SearchNone && caps.Guide == "":
		failf("the capabilities answer no search and name no guide: a person needs to know which name to enter (R-CUR-029)")
	case caps.Search != discover.SearchNone && len(caps.Sites) > 0:
		failf("the capabilities name the site %v beside a search of their own (R-CUR-029)", caps.Sites)
	}
	for _, s := range caps.Sites {
		if !discover.ValidSiteSearch(s) {
			failf("the capabilities name the site %+v, which is no https search of the list's kinds (R-CUR-029)", s)
		}
	}
}

func (r *run) validName(name string) bool {
	if r.d.Names == nil {
		return name != ""
	}
	n, ok := r.d.Names.Normalize(name)
	return ok && n == name
}

func (r *run) catalogueSearch(ctx context.Context, cat formats.Catalogue, u *fakeCatalogueUpstream, c CatalogueCase, caps discover.CatalogueCaps, limit int, failf func(string, ...any)) {
	q := discover.SearchQuery{Text: c.Search, Limit: limit}
	if caps.Search == discover.SearchNone {
		if q.Text == "" {
			q.Text = "kit"
		}
		if _, err := cat.Search(ctx, u, q); !errors.Is(err, discover.ErrNotOffered) {
			failf("the capabilities say no search and Search answers %v, want discover.ErrNotOffered", err)
		}
		return
	}
	if c.Search == "" {
		failf("the capabilities offer a search and the case names no Search text")
		return
	}
	if c.ExpectSearchUnavailable {
		var ue *discover.UnavailableError
		if _, err := cat.Search(ctx, u, q); !errors.As(err, &ue) || ue.Reason == "" || !ue.Hint.Valid() {
			failf("the case's upstream does not answer the search and Search answers %v, want a *discover.UnavailableError with a reason and a hint", err)
		}
		return
	}
	hits := 0
	for i := 0; ; i++ {
		if i == 10 {
			failf("the search did not end within 10 pages of %d", limit)
			return
		}
		p, err := cat.Search(ctx, u, q)
		if err != nil {
			failf("Search page %d: %v", i+1, err)
			return
		}
		if len(p.Hits) > limit {
			failf("Search page %d holds %d hits, the limit is %d", i+1, len(p.Hits), limit)
		}
		for _, h := range p.Hits {
			if !r.validName(h.Name) {
				failf("Search answers the hit %q, which the format's name rule does not take as a normalized name", h.Name)
			}
		}
		hits += len(p.Hits)
		if p.Done || p.Truncated {
			if i == 0 {
				failf("the search ends on its first page: the case's Limit %d does not make it page", limit)
			}
			break
		}
		if len(p.Cursor) == 0 {
			failf("Search page %d is not Done and has no cursor", i+1)
			return
		}
		q.Cursor = p.Cursor
	}
	if hits == 0 {
		failf("the search found nothing")
	}
}

func (r *run) catalogueLevel(ctx context.Context, cat formats.Catalogue, u *fakeCatalogueUpstream, c CatalogueCase, caps discover.CatalogueCaps, limit int, failf func(string, ...any)) {
	rq := discover.LevelRequest{Level: discover.LevelRef{Path: c.Level}, Limit: limit}
	if caps.LevelsReason != "" {
		if _, err := cat.Children(ctx, u, rq); !errors.Is(err, discover.ErrNotOffered) {
			failf("the capabilities list no levels and Children answers %v, want discover.ErrNotOffered", err)
		}
		return
	}
	entries := 0
	for i := 0; ; i++ {
		if i == 10 {
			failf("the level did not end within 10 pages of %d", limit)
			return
		}
		p, err := cat.Children(ctx, u, rq)
		if err != nil {
			failf("Children page %d: %v", i+1, err)
			return
		}
		if len(p.Levels)+len(p.Packages) > limit {
			failf("Children page %d holds %d entries, the limit is %d", i+1, len(p.Levels)+len(p.Packages), limit)
		}
		for _, h := range p.Packages {
			if !r.validName(h.Name) {
				failf("Children answers the package %q, which the format's name rule does not take as a normalized name", h.Name)
			}
		}
		for _, l := range p.Unread {
			if !slices.Contains(p.Levels, l) {
				failf("Children page %d names %q unread, which is none of its levels (Q-CUR-272)", i+1, l)
			}
		}
		entries += len(p.Levels) + len(p.Packages)
		if p.Done {
			if i == 0 {
				failf("the level ends on its first page: the case's Limit %d does not make it page", limit)
			}
			break
		}
		if len(p.Cursor) == 0 {
			failf("Children page %d is not Done and has no cursor", i+1)
			return
		}
		rq.Cursor = p.Cursor
	}
	if entries == 0 {
		failf("the level %v lists nothing", c.Level)
	}
	r.catalogueUnknownLevel(ctx, cat, u, c, limit, failf)
}

// maxUnknownReads bounds what telling an unknown level from an empty one costs: the listing and at most two accounts of the name (Quay's
// organization and user, Debian's InRelease and Release), a constant per format (Q-CUR-165).
const maxUnknownReads = 3

// catalogueUnknownLevel asks the case's unknown level: a page that lists nothing, says Unknown and names the expected suggestion.
func (r *run) catalogueUnknownLevel(ctx context.Context, cat formats.Catalogue, u *fakeCatalogueUpstream, c CatalogueCase, limit int, failf func(string, ...any)) {
	if len(c.UnknownLevel) == 0 {
		return
	}
	u.mu.Lock()
	before := u.reads
	u.mu.Unlock()
	p, err := cat.Children(ctx, u, discover.LevelRequest{Level: discover.LevelRef{Path: c.UnknownLevel}, Limit: limit})
	u.mu.Lock()
	reads := u.reads - before
	u.mu.Unlock()
	switch {
	case err != nil:
		failf("Children of the unknown level %v: %v", c.UnknownLevel, err)
	case p.Unknown == nil:
		failf("Children of the unknown level %v does not say it is unknown (it lists %d entries)", c.UnknownLevel, len(p.Levels)+len(p.Packages))
	case len(p.Levels)+len(p.Packages) > 0:
		failf("Children of the unknown level %v lists %d entries beside Unknown", c.UnknownLevel, len(p.Levels)+len(p.Packages))
	case p.Unknown.Suggestion != c.UnknownSuggestion:
		failf("Children of the unknown level %v suggests %q, want %q", c.UnknownLevel, p.Unknown.Suggestion, c.UnknownSuggestion)
	case p.Unknown.Rule == "" && p.Unknown.Forbidden != "":
		failf("Children of the unknown level %v names forbidden characters %q without a rule", c.UnknownLevel, p.Unknown.Forbidden)
	}
	if reads > maxUnknownReads {
		failf("Children of the unknown level %v read the upstream %d times, at most %d tell an unknown level from an empty one", c.UnknownLevel, reads, maxUnknownReads)
	}
}

func (r *run) cataloguePackage(ctx context.Context, cat formats.Catalogue, u *fakeCatalogueUpstream, c CatalogueCase, limit int, failf func(string, ...any)) {
	if c.Package == "" || c.Absent == "" {
		failf("the case names no Package or no Absent name")
		return
	}
	rq := discover.VersionsRequest{Limit: limit}
	var versions []string
	for i := 0; ; i++ {
		if i == 50 {
			failf("the versions of %s did not end within 50 pages of %d", c.Package, limit)
			return
		}
		p, err := cat.Package(ctx, u, c.Package, rq)
		if err != nil {
			failf("Package %s page %d: %v", c.Package, i+1, err)
			return
		}
		if !p.Found {
			failf("Package %s is not found", c.Package)
			return
		}
		if p.Name != c.Package {
			failf("Package %s answers the name %q", c.Package, p.Name)
		}
		if len(p.Versions) > limit {
			failf("Package page %d holds %d versions, the limit is %d", i+1, len(p.Versions), limit)
		}
		for _, v := range p.Versions {
			if r.d.VersionCanon != nil {
				if cv, ok := r.d.VersionCanon.Canonical(v.Version); !ok || cv != v.Version {
					failf("Package %s answers the version %q, which is not canonical (R-CUR-006)", c.Package, v.Version)
				}
			}
			r.catalogueFlag(v, failf)
			versions = append(versions, v.Version)
		}
		if p.Done {
			break
		}
		if len(p.Cursor) == 0 {
			failf("Package page %d is not Done and has no cursor", i+1)
			return
		}
		rq.Cursor = p.Cursor
	}
	if len(versions) < 2 {
		failf("Package %s answers %d versions, the case needs at least two", c.Package, len(versions))
	}
	r.catalogueAbsent(ctx, cat, u, c, limit, failf)
	r.catalogueNames(ctx, cat, u, c, limit, failf)
	r.catalogueReadme(ctx, cat, u, c, versions, failf)
}

// catalogueFlag holds a version's flag prerelease to the one declaration of the format's pre-release (architecture.md Q-ARCH-1507): a
// catalogue sets it only by the upstream's data, which the format declares (catalog.Facts.PrereleaseFlag). The number's pre-release is the
// view adapter's, which the catalogue's engine adds: a catalogue of a format without the declaration that sets the flag keeps a second
// copy of that rule, or invents one.
func (r *run) catalogueFlag(v discover.VersionFacts, failf func(string, ...any)) {
	if !v.Flagged(discover.FlagPrerelease) || r.d.PrereleaseFlag != "" {
		return
	}
	if a := r.f.View(); a != nil && a.Prerelease(v.Version) {
		failf("the catalogue flags %q a pre-release, as its number says: that is the view adapter's answer, which the engine adds", v.Version)
		return
	}
	failf("the catalogue flags %q a pre-release, which its number is not, and the format declares no PrereleaseFlag", v.Version)
}

// catalogueAbsent holds a lookup of the case's absent name to not found, with what a miss says of the indexes read and of the next
// level to read (Q-CUR-287, Q-CUR-297, Q-CUR-301).
func (r *run) catalogueAbsent(ctx context.Context, cat formats.Catalogue, u *fakeCatalogueUpstream, c CatalogueCase, limit int, failf func(string, ...any)) {
	p, err := cat.Package(ctx, u, c.Absent, discover.VersionsRequest{Limit: limit})
	switch {
	case err != nil || p.Found:
		failf("Package %s, which the upstream does not have, answers found %v and %v, want not found and no error", c.Absent, p.Found, err)
	case p.IndexesRead != p.Indexed:
		// The case's package was found, so a format answering from the indexes it read has read one (Q-CUR-287).
		failf("Package %s answers indexed %v and indexes read %v after %s was found, want both or neither", c.Absent, p.Indexed, p.IndexesRead,
			c.Package)
	default:
		// Every level a miss names is one a read of the index takes (Q-CUR-297, Q-CUR-301).
		ir := formats.CapabilitiesOf(r.f).Remote.Index
		for _, level := range p.UnreadIndexes {
			if ir == nil || !indexLevelOK(ir, level) {
				failf("Package %s names the unread index %v, which is no level the format reads an index of", c.Absent, level)
			}
		}
	}
}

// catalogueNames holds the lookup's reading of names to the case: the name it answered reads as itself, and a name of no shape is
// refused before the upstream is read (Q-CUR-286, R-CUR-029).
func (r *run) catalogueNames(ctx context.Context, cat formats.Catalogue, u *fakeCatalogueUpstream, c CatalogueCase, limit int, failf func(string, ...any)) {
	reader, isReader := cat.(discover.LookupReader)
	if isReader {
		// A name the lookup answered reads as itself, so that a lookup of the name it shows finds the package again (Q-CUR-286).
		if t, err := reader.ReadLookup(u.Base(), c.Package); err != nil || t.Name != c.Package {
			failf("ReadLookup %s answers %+v and %v, want the name itself", c.Package, t, err)
		}
	}
	if c.Malformed == "" {
		return
	}
	reads := u.reads
	var err error
	if isReader {
		_, err = reader.ReadLookup(u.Base(), c.Malformed)
	}
	if err == nil {
		_, err = cat.Package(ctx, u, c.Malformed, discover.VersionsRequest{Limit: limit})
	}
	e, ok := errs.As(err)
	switch {
	case !ok || e.Code != errs.CodeValidation || e.Status() != 422 || len(e.Fields) == 0 || e.Fields[0].Pointer != "/name":
		failf("Package %q, a name of no shape the lookup reads, answers %v, want 422 validation_failed on /name (R-CUR-029)", c.Malformed, err)
	case u.reads != reads:
		failf("Package %q, a name of no shape the lookup reads, read the upstream", c.Malformed)
	}
}

// maxReadmeReads bounds what a README costs beyond the lookup: the README and the document that names its address (NuGet's service
// index, the Galaxy's API root), each a stored copy where the remote holds one (R-CUR-028).
const maxReadmeReads = 2

// catalogueReadme holds the lookup's About and the README call to the case (R-CUR-028).
func (r *run) catalogueReadme(ctx context.Context, cat formats.Catalogue, u *fakeCatalogueUpstream, c CatalogueCase, versions []string, failf func(string, ...any)) {
	p, err := cat.Package(ctx, u, c.Package, discover.VersionsRequest{Limit: max(c.Limit, 1)})
	if err != nil {
		return
	}
	a := discover.CutAbout(p.About)
	switch {
	case a.Version != "" && !slices.Contains(versions, a.Version):
		failf("the About of %s is of the version %q, which its versions do not list", c.Package, a.Version)
	case a.License != c.License:
		failf("the About of %s names the licence %q, want %q", c.Package, a.License, c.License)
	}
	doc, ok := cat.(discover.Documented)
	if !ok {
		if c.Readme != "" || c.NoReadme || p.Readme != nil {
			failf("the case expects a README and the catalogue does not implement discover.Documented")
		}
		return
	}
	if c.Readme == "" && !c.NoReadme {
		failf("the catalogue serves READMEs (discover.Documented) and the case names neither Readme nor NoReadme")
		return
	}
	u.mu.Lock()
	before := u.reads
	u.mu.Unlock()
	got, err := doc.Readme(ctx, u, p.Name, a.Version)
	u.mu.Lock()
	reads := u.reads - before
	u.mu.Unlock()
	switch {
	case err != nil:
		failf("Readme of %s %s: %v", p.Name, a.Version, err)
	case reads > maxReadmeReads:
		failf("Readme of %s read the upstream %d times, at most %d", p.Name, reads, maxReadmeReads)
	case c.NoReadme && got.Found:
		failf("Readme of %s answers a README the case's upstream does not have", p.Name)
	case c.Readme != "" && (!got.Found || !strings.Contains(got.Text, c.Readme)):
		failf("Readme of %s answers found %v and %d bytes, want a README that holds %q", p.Name, got.Found, len(got.Text), c.Readme)
	case p.Readme != nil && c.Readme != "" && !strings.Contains(p.Readme.Text, c.Readme):
		failf("the README the lookup hands over of %s does not hold %q", p.Name, c.Readme)
	}
}

// catalogueTooLarge reads the package again through an upstream whose bound is below the documents it read: the call fails with
// catalogue_answer_too_large instead of reading less (R-CUR-008). A case whose lookup reads nothing through the upstream (a Debian
// remote's rows) has nothing to bound.
func (r *run) catalogueTooLarge(ctx context.Context, cat formats.Catalogue, c CatalogueCase, failf func(string, ...any)) {
	u, err := r.newCatalogueUpstream(c, 16)
	if err != nil {
		return
	}
	_, err = cat.Package(ctx, u, c.Package, discover.VersionsRequest{Limit: max(c.Limit, 1)})
	if u.reads == 0 {
		return
	}
	if ee, ok := errs.As(err); !ok || ee.Code != errs.CodeCatalogueAnswerTooLarge {
		failf("Package %s through an upstream bounded to 16 bytes answers %v, want catalogue_answer_too_large", c.Package, err)
	}
}

// indexLevelOK says that the format reads an index of the level a miss names (Q-CUR-301), under the name the levels API spells it by: a
// lookup finds the failed read of a level by that name (Q-CUR-9860).
func indexLevelOK(ir formats.IndexReader, level []string) bool {
	subject, ok := ir.IndexLevel(level)
	return ok && subject == discover.FormatLevel(discover.LevelRef{Path: level})
}
