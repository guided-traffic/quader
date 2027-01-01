package rubygems

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/rubygems/gemver"
	"github.com/guided-traffic/quader/internal/formats/rubygems/index"
	"github.com/guided-traffic/quader/internal/formats/rubygems/names"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/upstreamurl"
	"github.com/guided-traffic/quader/internal/workmem"
)

// The upstream catalogue of a remote (remote-curation.md R-CUR-007, formats/rubygems.md R-GEMS-018): a gem looked up by its exact name
// over its info file, as Bundler reads it, and searched through the source's search API, as gem search asks rubygems.org, within its
// first page of 30 hits (Q-GEMS-50). A search for a gem's exact name answers that gem first where the source has it. A source whose
// search API answers no search offers none for the engine's cache period, and the guide under the lookup says where rubygems.org shows a
// gem's name.
//
//	Search(q)             ─▶ GET <source>api/v1/search.json?query=<q>&page=1 ─▶ a gem the text names exactly first, from the page, else
//	                         from u.Document(info/<q>) ─▶ the page's other hits from the cursor's offset
//	Package(name)         ─▶ u.Document(info/<name>) ─▶ its versions, newest first, each with its platforms
//	VersionProbe(name, v) ─▶ the same ─▶ the version's pure .gem, else each platform's (a probe, R-CUR-011)

// noLevels is the declaration's reason for no levels.
const noLevels = "a gem's name has no levels"

// searchWindow is the deepest hit the catalogue's search reaches: the first page of the search API, 30 gems on rubygems.org [V-live]
// (Q-GEMS-50).
const searchWindow = 30

// maxSearchBytes bounds the search API's page: rubygems.org's page of 30 gems with their metadata is about 27 KB [V-live].
const maxSearchBytes = 1 << 20

// pathSearch is the search API below the source, as gem search asks it [V-doc].
const pathSearch = "api/v1/search.json"

// noSearchAnswer is why a source whose search API answers no search offers none: the reason of the engine's refusal for the cache period.
const noSearchAnswer = "The gem source's search API answers no search."

var (
	_ formats.Catalogue     = remoteAdapter{}
	_ discover.Catalogue    = remoteAdapter{}
	_ formats.VersionProber = remoteAdapter{}
)

// CatalogueCaps implements [discover.Catalogue]: the search through the source's search API, on the source's own host; no levels; an
// info file tells no size; the guide of a gem's name.
func (remoteAdapter) CatalogueCaps(context.Context, discover.Upstream) (discover.CatalogueCaps, error) {
	return discover.CatalogueCaps{
		Search: discover.SearchUpstream, SearchWindow: searchWindow, SearchHint: discover.SearchHintRubyGemsSearch, LevelsReason: noLevels,
		Sizes: "unknown", Guide: discover.NameGuideRubyGems,
	}, nil
}

// searchURL is the first page of the source's search API for a text.
func searchURL(base *url.URL, text string) (*url.URL, error) {
	u, err := upstreamurl.Path(base, pathSearch)
	if err != nil {
		return nil, err
	}
	u.RawQuery = url.Values{"query": {text}, "page": {"1"}}.Encode()
	return u, nil
}

// searchCursor is the position of a search: the hits of the page already answered, and the gem answered first by its name, which the
// page's later hits leave out.
type searchCursor struct {
	Offset int    `json:"offset,omitempty"`
	Pinned string `json:"pinned,omitempty"`
}

// searchHit is a gem of the search API's answer, the members Quader reads [V-live].
type searchHit struct {
	Name      string `json:"name"`
	Info      string `json:"info"`
	Version   string `json:"version"`
	Downloads *int64 `json:"downloads"`
}

// Search implements [discover.Catalogue]: the first page of the source's search API, as gem search asks it, answered limit hits a call.
// A text that is a gem's exact name answers that gem first: from the page where the page names it, else from its info file where the
// source has it. A hit that is no gem name is left out.
func (a remoteAdapter) Search(ctx context.Context, u discover.Upstream, q discover.SearchQuery) (discover.SearchPage, error) {
	text := strings.TrimSpace(q.Text)
	limit := q.Limit
	if limit <= 0 || limit > discover.MaxSearchHits {
		limit = discover.MaxSearchHits
	}
	cur, err := readSearchCursor(q.Cursor)
	if err != nil {
		return discover.SearchPage{}, err
	}
	m := readMeter(ctx)
	defer m.Release()
	rows, err := searchRows(ctx, m, u, text)
	if err != nil {
		return discover.SearchPage{}, err
	}
	var page discover.SearchPage
	if len(q.Cursor) == 0 {
		hit, ok, err := pinnedHit(ctx, u, text, rows)
		if err != nil {
			return discover.SearchPage{}, err
		}
		if ok {
			page.Hits, cur.Pinned = append(page.Hits, hit), hit.Name
		}
	}
	i := min(cur.Offset, len(rows))
	for ; i < len(rows) && len(page.Hits) < limit; i++ {
		if h, ok := hitOf(rows[i]); ok && h.Name != cur.Pinned {
			page.Hits = append(page.Hits, h)
		}
	}
	// The page's gems and the pinned one, counted once; a full page may have more behind it, which the search API does not count.
	page.Total = -1
	if len(rows) < searchWindow {
		page.Total = countHits(rows, cur.Pinned)
		if cur.Pinned != "" {
			page.Total++
		}
	}
	if i == len(rows) {
		page.Done, page.Truncated = true, len(rows) >= searchWindow
		return page, nil
	}
	cur.Offset = i
	page.Cursor, _ = json.Marshal(cur) //nolint:errchkjson // a struct of an int and a string always encodes
	return page, nil
}

// searchRows reads the first page of the source's search API for text, its first searchWindow hits.
func searchRows(ctx context.Context, m *workmem.Meter, u discover.Upstream, text string) ([]searchHit, error) {
	target, err := searchURL(u.Base(), text)
	if err != nil {
		return nil, err
	}
	resp, err := u.Get(ctx, target, "application/json", maxSearchBytes)
	if err != nil {
		return nil, err
	}
	switch resp.Status {
	case http.StatusOK:
	case http.StatusNotFound, http.StatusGone, http.StatusMethodNotAllowed, http.StatusNotImplemented:
		return nil, &discover.UnavailableError{Reason: noSearchAnswer, Hint: discover.SearchHintNoSearch}
	default:
		return nil, errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The gem source's search answered "+strconv.Itoa(resp.Status)+".")
	}
	rows, _, err := untrusted.ReadListing[searchHit](resp.Body, untrusted.Listing{First: searchWindow, Unusable: &discover.UnavailableError{
		Reason: "The gem source's search answer is no answer of the RubyGems search API.", Hint: discover.SearchHintNoSearch, Shape: true,
	}}, m)
	return rows, err
}

// readSearchCursor reads a search's cursor: the start for none.
func readSearchCursor(c discover.Cursor) (searchCursor, error) {
	var cur searchCursor
	if len(c) == 0 {
		return cur, nil
	}
	if err := json.Unmarshal(c, &cur); err != nil || cur.Offset < 0 || cur.Offset > searchWindow || cur.Pinned != "" && !validName(cur.Pinned) {
		return searchCursor{}, errs.E(errs.Invalid, errs.CodeInvalidCursor, "The search cursor is not one this format wrote.")
	}
	return cur, nil
}

// hitOf is a hit of the search API: its name as written, its summary, the newest version as RubyGems reads it and the source's count of
// downloads; ok is false for a name that is no gem name.
func hitOf(r searchHit) (discover.Hit, bool) {
	name := strings.TrimSpace(r.Name)
	if !validName(name) {
		return discover.Hit{}, false
	}
	h := discover.Hit{Name: name, Description: strings.TrimSpace(r.Info)}
	if v, ok := (versionCanon{}).Canonical(r.Version); ok {
		h.Latest = v
	}
	if r.Downloads != nil && *r.Downloads > 0 {
		n := *r.Downloads
		h.Downloads = &n
	}
	return h, true
}

// countHits counts the hits of a page a search answers: its gem names, the pinned one once.
func countHits(rows []searchHit, pinned string) int {
	n := 0
	for _, r := range rows {
		if h, ok := hitOf(r); ok && h.Name != pinned {
			n++
		}
	}
	return n
}

// pinnedHit is the hit of a search's text that is a gem's exact name the source has (Q-GEMS-50): the page's hit of that name, else one
// from the gem's info file, which names its newest version and no summary. ok is false for a text that is no gem name and for a gem the
// source does not have.
func pinnedHit(ctx context.Context, u discover.Upstream, text string, rows []searchHit) (h discover.Hit, ok bool, err error) {
	if !validName(text) {
		return discover.Hit{}, false, nil
	}
	for _, r := range rows {
		if strings.TrimSpace(r.Name) == text {
			h, ok := hitOf(r)
			return h, ok, nil
		}
	}
	m := readMeter(ctx)
	defer m.Release()
	lines, found, err := catalogueLines(ctx, m, u, text)
	if err != nil || !found || len(lines) == 0 {
		return discover.Hit{}, false, err
	}
	h = discover.Hit{Name: text}
	var newest gemver.Version
	for _, l := range lines {
		if v, err := gemver.Parse(l.version); err == nil && (h.Latest == "" || gemver.Compare(v, newest) > 0) {
			newest, h.Latest = v, v.String()
		}
	}
	return h, true, nil
}

// Children implements [discover.Catalogue]: a gem's name has no levels.
func (remoteAdapter) Children(context.Context, discover.Upstream, discover.LevelRequest) (discover.LevelPage, error) {
	return discover.LevelPage{}, discover.ErrNotOffered
}

// catalogueLine is what the catalogue and the mirror read of a line: the version and the last part of the file name as written, "" for a
// pure gem, the platform a screen names the file by (platformName) and the time the line names.
type catalogueLine struct{ version, part, platform, createdAt string }

// file is the file of the gem name a line lists; ok is false for one whose version Quader does not read and for one whose file name reads
// as no file or as another gem's (names.ReadsBack), which the remote has no path for (H-4974).
func (l catalogueLine) file(name string) (f names.Full, ok bool) {
	v, err := gemver.Parse(l.version)
	if err != nil {
		return names.Full{}, false
	}
	f = names.Full{Name: name, Version: v, Platform: platformOf(l.part)}
	return f, names.ReadsBack(f) == nil
}

// catalogueLines reads the info file of a valid gem name through u, filling it when stale, and charges m for the lines it returns; found
// is false for a gem the upstream does not have and for an answer that is no info file.
func catalogueLines(ctx context.Context, m *workmem.Meter, u discover.Upstream, name string) (lines []catalogueLine, found bool, err error) {
	doc, ok, err := u.Document(ctx, names.InfoPath(name), "")
	if err != nil || !ok || !beginsInfo(doc) {
		return nil, false, err
	}
	err = walkInfo(name, doc, func(_ []byte, l index.InfoLine, ok bool) error {
		if !ok {
			return nil
		}
		if err := m.Add(infoLineCost + int64(len(l.Version)+len(l.Platform)+len(l.BuiltFor)+len(l.CreatedAt))); err != nil {
			return err
		}
		lines = append(lines, catalogueLine{
			version: strings.Clone(l.Version), part: strings.Clone(l.Platform),
			platform: strings.Clone(platformName(l.Platform, l.BuiltFor)), createdAt: strings.Clone(l.CreatedAt),
		})
		return nil
	})
	return lines, err == nil, err
}

// Package implements [discover.Catalogue]: the versions the gem's info file lists, newest first by RubyGems' order (R-GEMS-003), each
// once with its platforms, each named once, and the time its first file was published.
func (remoteAdapter) Package(ctx context.Context, u discover.Upstream, name string, rq discover.VersionsRequest) (discover.PackageInfo, error) {
	name = strings.TrimSpace(name)
	if names.Valid(name) != nil {
		return discover.PackageInfo{}, formats.NameShapeError("A RubyGems lookup takes a gem's name as it is written, for example rails or Acme_Tools.")
	}
	m := readMeter(ctx)
	defer m.Release()
	lines, found, err := catalogueLines(ctx, m, u, name)
	if err != nil || !found {
		return discover.PackageInfo{}, err
	}
	at := map[string]int{}
	var facts []discover.VersionFacts
	for _, l := range lines {
		v, ok := versionCanon{}.Canonical(l.version)
		if !ok {
			continue
		}
		i, seen := at[v]
		if !seen {
			i = len(facts)
			at[v] = i
			facts = append(facts, discover.VersionFacts{Version: v})
		}
		if l.platform != "" && !slices.Contains(facts[i].Platforms, l.platform) {
			facts[i].Platforms = append(facts[i].Platforms, l.platform)
		}
		if t, err := time.Parse(time.RFC3339, l.createdAt); err == nil && (facts[i].Published.IsZero() || t.Before(facts[i].Published)) {
			facts[i].Published = t.UTC()
		}
	}
	slices.SortStableFunc(facts, func(x, y discover.VersionFacts) int {
		return gemver.Compare(gemver.MustParse(y.Version), gemver.MustParse(x.Version))
	})
	info := discover.PackageInfo{Found: true, Name: name}
	info.Versions, info.Total, info.Cursor, info.Done = discover.PageVersions(facts, rq)
	return info, nil
}

// VersionProbe implements [formats.VersionProber] (remote-curation.md R-CUR-011): a version the gem's info file lists, by its pure .gem
// where it has one, else by each platform's .gem. A version the file does not list, or none of whose files the remote has a path for, is
// not there.
func (remoteAdapter) VersionProbe(ctx context.Context, u discover.Upstream, name, v string) (formats.Probe, bool, error) {
	name = strings.TrimSpace(name)
	if !validName(name) {
		return formats.Probe{}, false, nil
	}
	m := readMeter(ctx)
	defer m.Release()
	lines, found, err := catalogueLines(ctx, m, u, name)
	if err != nil || !found {
		return formats.Probe{}, false, err
	}
	want, ok := versionCanon{}.Canonical(v)
	if !ok {
		return formats.Probe{}, false, nil
	}
	p := formats.Probe{Name: name, Version: want}
	for _, l := range lines {
		f, ok := l.file(name)
		if !ok || f.Version.String() != want {
			continue
		}
		if f.IsRuby() {
			p.Files = []formats.Path{{Path: names.GemPath(f)}}
			return p, true, nil
		}
		if len(p.Files) < formats.ProbeFilesListed {
			p.Files = append(p.Files, formats.Path{Path: names.GemPath(f)})
		}
	}
	return p, len(p.Files) > 0, nil
}

// validName reports whether a string is a gem name: a probe of anything else finds nothing, without an error.
func validName(name string) bool { return names.Valid(name) == nil }
