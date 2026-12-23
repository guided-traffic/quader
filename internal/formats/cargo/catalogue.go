package cargo

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/cargo/names"
	"github.com/guided-traffic/quader/internal/formats/cargo/semver"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/upstreamurl"
	"github.com/guided-traffic/quader/internal/workmem"
)

// The upstream catalogue of a remote (remote-curation.md R-CUR-007, formats/cargo.md R-CARGO-018): a crate is looked up by its exact
// name over its index file, which is all a sparse index serves of it, and searched through the web API the upstream's config.json names
// (crates.io's on its own host); a registry whose config.json names no api offers no search, and the guide under the lookup says where
// crates.io shows a crate's name (Q-CARGO-48). The shadowing check reads the index file of every spelling Cargo asks (Q-CARGO-52).
//
//	CatalogueCaps         ─▶ u.Document(upstream/config.json) ─▶ search upstream with an api, none without
//	Search(q)             ─▶ GET <api>/api/v1/crates?q=<q>&per_page=<offset+limit>, the page's hits from the offset (Q-CARGO-51)
//	Package(name)         ─▶ u.Document(<dir>/<lname>), the spelling asked, then the other spellings of - and _ ─▶ its versions
//	VersionProbe(name, v) ─▶ the same ─▶ the version's .crate (a probe, R-CUR-011)

// noLevels is the declaration's reason for no levels (formats.CatalogueDeclaration).
const noLevels = "a crate name has no levels"

// searchWindow is the deepest hit the catalogue's search reaches: the largest page Cargo's web API answers (per_page at most 100,
// R-CARGO-014). The API's standard names no further page, so the window is that one page (Q-CARGO-51).
const searchWindow = perPageMax

var (
	_ formats.Catalogue       = remoteAdapter{}
	_ discover.Catalogue      = remoteAdapter{}
	_ formats.DocumentSpeller = remoteAdapter{}
)

// catalogueConfig reads the upstream's config.json through u, which is where its api is named.
func catalogueConfig(ctx context.Context, u discover.Upstream) (*upstreamConfig, error) {
	doc, found, err := u.Document(ctx, UpstreamDiscoveryPath, "")
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, notAConfig("the upstream has none at its URL")
	}
	return parseConfig(doc)
}

// CatalogueCaps implements [discover.Catalogue]: a search through the upstream's web API where its config.json names an api, none
// otherwise; no levels, no size the index file tells; the guide of a crate's name.
func (remoteAdapter) CatalogueCaps(ctx context.Context, u discover.Upstream) (discover.CatalogueCaps, error) {
	c, err := catalogueConfig(ctx, u)
	if err != nil {
		return discover.CatalogueCaps{}, err
	}
	caps := discover.CatalogueCaps{
		Search: discover.SearchNone, SearchHint: discover.SearchHintNoSearch, LevelsReason: noLevels, Sizes: "unknown",
		Guide: discover.NameGuideCargo,
	}
	if c.api == nil {
		return caps, nil
	}
	caps.Search, caps.SearchWindow, caps.SearchHint = discover.SearchUpstream, searchWindow, discover.SearchHintCargoSearch
	if host := strings.ToLower(c.api.Hostname()); host != strings.ToLower(u.Base().Hostname()) {
		caps.Hosts = []string{host}
	}
	return caps, nil
}

// noAPISearch is why a registry whose api answers no search route offers none: the reason of the engine's refusal for the cache period.
const noAPISearch = "The registry's web API answers no search."

// Search implements [discover.Catalogue]: one page of the upstream's search, `<api>/api/v1/crates?q=&per_page=`, as Cargo asks it. The
// web API's standard has no page parameter, so a later page asks for the hits up to its end and keeps those from its offset, within the
// window of 100. A hit is named by its canonical name, the name rule's (R-CARGO-004); the lookup shows the upstream's spelling.
func (remoteAdapter) Search(ctx context.Context, u discover.Upstream, q discover.SearchQuery) (discover.SearchPage, error) {
	c, err := catalogueConfig(ctx, u)
	if err != nil {
		return discover.SearchPage{}, err
	}
	if c.api == nil {
		return discover.SearchPage{}, discover.ErrNotOffered
	}
	limit := q.Limit
	if limit <= 0 || limit > discover.MaxSearchHits {
		limit = discover.MaxSearchHits
	}
	offset := discover.Offset(q.Cursor)
	if offset >= searchWindow {
		return discover.SearchPage{Total: -1, Done: true, Truncated: true}, nil
	}
	perPage := min(offset+limit, searchWindow)
	target, err := upstreamurl.Path(c.api, pathCrates)
	if err != nil {
		return discover.SearchPage{}, err
	}
	target.RawQuery = url.Values{"q": {strings.TrimSpace(q.Text)}, "per_page": {strconv.Itoa(perPage)}}.Encode()
	resp, err := u.Get(ctx, target, mediaJSON, maxUpstreamSearchBytes)
	if err != nil {
		return discover.SearchPage{}, err
	}
	switch resp.Status {
	case http.StatusOK:
	case http.StatusNotFound, http.StatusMethodNotAllowed, http.StatusNotImplemented:
		return discover.SearchPage{}, &discover.UnavailableError{Reason: noAPISearch, Hint: discover.SearchHintNoSearch}
	default:
		return discover.SearchPage{}, errs.E(errs.UpstreamFailed, errs.CodeUpstreamError,
			"The registry's search answered "+strconv.Itoa(resp.Status)+".")
	}
	var up struct {
		Crates []struct {
			Name        string `json:"name"`
			MaxVersion  string `json:"max_version"`
			Description string `json:"description"`
			Downloads   *int64 `json:"downloads"`
		} `json:"crates"`
		Meta struct {
			Total int `json:"total"`
		} `json:"meta"`
	}
	if err := json.Unmarshal(resp.Body, &up); err != nil {
		return discover.SearchPage{}, errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The registry's search answer is no answer of Cargo's web API.")
	}
	rows := up.Crates[min(offset, len(up.Crates)):min(perPage, len(up.Crates))]
	page := discover.SearchPage{Total: max(up.Meta.Total, 0)}
	for _, r := range rows {
		if names.Valid(r.Name) != nil {
			continue
		}
		h := discover.Hit{Name: names.Canonical(r.Name), Description: r.Description, Latest: semver.Canon(r.MaxVersion)}
		if r.Downloads != nil && *r.Downloads >= 0 {
			n := *r.Downloads
			h.Downloads = &n
		}
		page.Hits = append(page.Hits, h)
	}
	next := offset + len(rows)
	switch {
	case len(rows) < perPage-offset || next >= page.Total:
		page.Done = true
	case next >= searchWindow:
		page.Done, page.Truncated = true, true
	default:
		page.Cursor = discover.OffsetCursor(next)
	}
	return page, nil
}

// Children implements [discover.Catalogue]: a crate name has no levels.
func (remoteAdapter) Children(context.Context, discover.Upstream, discover.LevelRequest) (discover.LevelPage, error) {
	return discover.LevelPage{}, discover.ErrNotOffered
}

// DocumentSpellings implements [formats.DocumentSpeller] for the shadowing check (repositories-and-proxy.md R-REPO-048, Q-CARGO-52): a
// canonical name with _ names the index file of the name with every _ written -, where an upstream such as crates.io holds a crate
// published so; Cargo asks both. A name without _ has one spelling.
func (remoteAdapter) DocumentSpellings(doc formats.Path) []formats.Path {
	lname, ok := names.ParseIndexPath(doc.Path)
	if !ok || !strings.Contains(lname, "_") {
		return nil
	}
	return []formats.Path{{Path: names.IndexPath(strings.ReplaceAll(lname, "_", "-"))}}
}

// spellings are the index files a name may be found under, the name as asked first: Cargo asks the other spellings of - and _ itself,
// and an upstream holds the crate under one of them (R-CARGO-004).
func spellings(name string) []string {
	out := []string{name}
	for _, s := range []string{strings.ReplaceAll(name, "-", "_"), strings.ReplaceAll(name, "_", "-")} {
		if !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	return out
}

// isCrateName reports whether s is a crate name crates.io's rules admit (R-CARGO-004).
func isCrateName(s string) bool { return names.Valid(s) == nil }

// catalogueLines reads a crate's index file through u, filling it when stale, in the first spelling the upstream has, and charges m for the
// lines; found is false for a name that is no crate name and for a crate the upstream does not have.
func catalogueLines(ctx context.Context, m *workmem.Meter, u discover.Upstream, name string) ([]upstreamLine, bool, error) {
	name = strings.TrimSpace(name)
	if !isCrateName(name) {
		return nil, false, nil
	}
	for _, s := range spellings(name) {
		lname := strings.ToLower(s)
		doc, found, err := u.Document(ctx, names.IndexPath(lname), "")
		if err != nil {
			return nil, false, err
		}
		if !found {
			continue
		}
		lines, err := readIndex(m, doc, lname)
		if err != nil {
			return nil, false, err
		}
		if len(lines) > 0 {
			return lines, true, nil
		}
	}
	return nil, false, nil
}

// Package implements [discover.Catalogue]: the versions the crate's index file lists, newest first by SemVer precedence, each once by
// its canonical version. The file tells no time, no size and no description.
func (remoteAdapter) Package(ctx context.Context, u discover.Upstream, name string, rq discover.VersionsRequest) (discover.PackageInfo, error) {
	if names.Valid(strings.TrimSpace(name)) != nil {
		return discover.PackageInfo{}, formats.NameShapeError("A Cargo lookup takes a crate's name, for example serde or tokio.")
	}
	m := readMeter(ctx)
	defer m.Release()
	lines, found, err := catalogueLines(ctx, m, u, name)
	if err != nil || !found {
		return discover.PackageInfo{}, err
	}
	seen := map[string]bool{}
	var facts []discover.VersionFacts
	for _, l := range lines {
		if seen[l.versionCanon] {
			continue
		}
		seen[l.versionCanon] = true
		facts = append(facts, discover.VersionFacts{Version: l.versionCanon})
	}
	slices.SortFunc(facts, func(a, b discover.VersionFacts) int { return semver.CompareStrings(b.Version, a.Version) })
	info := discover.PackageInfo{Found: true, Name: lines[0].name}
	info.Versions, info.Total, info.Cursor, info.Done = discover.PageVersions(facts, rq)
	return info, nil
}

// VersionProbe implements [formats.VersionProber] (remote-curation.md R-CUR-011): a version the crate's index file lists, by its .crate.
// A version the file does not list is not there.
func (remoteAdapter) VersionProbe(ctx context.Context, u discover.Upstream, name, v string) (formats.Probe, bool, error) {
	m := readMeter(ctx)
	defer m.Release()
	lines, found, err := catalogueLines(ctx, m, u, name)
	if err != nil || !found {
		return formats.Probe{}, false, err
	}
	want := semver.Canon(strings.TrimSpace(v))
	for _, l := range lines {
		if l.versionCanon == want {
			return formats.Probe{
				Name: names.Canonical(l.name), Version: l.vers, Files: []formats.Path{{Path: names.CratePath(l.name, l.vers)}},
			}, true, nil
		}
	}
	return formats.Probe{}, false, nil
}
