package conan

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
	"github.com/guided-traffic/quader/internal/formats/conan/manifest"
	"github.com/guided-traffic/quader/internal/formats/conan/recipe"
	"github.com/guided-traffic/quader/internal/formats/conan/refs"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/upstreamurl"
	"github.com/guided-traffic/quader/internal/workmem"
)

// The upstream catalogue of a remote (R-CONAN-020, Q-CONAN-25, remote-curation.md R-CUR-007): a Conan remote names no package but in its
// recipe search, which answers every reference a pattern matches in one answer [V-live: ConanCenter answers q=*a* with 4,121 references of
// 833 names in 100 KB]. The lookup of a name asks <name>/*, the search of a text *<text>*, whose references the catalogue lists by name,
// the name the text spells first; a version is probed through its latest revision.
//
//	Search(q)             ─▶ GET <url>v2/conans/search?q=*<q>* ─▶ the names, q itself first, the first 100, each with its newest version
//	Package(name)         ─▶ GET <url>v2/conans/search?q=<name>/* ─▶ its versions, newest first by Conan's order
//	VersionProbe(name, v) ─▶ u.Document(…/latest) ─▶ the revision's conanmanifest.txt and conanfile.py (a probe, R-CUR-011)

// noLevels is the declaration's reason for no levels.
const noLevels = "a Conan package name has no levels"

// searchWindow is the deepest hit the catalogue's search reaches (Q-CONAN-25): the first 100 names of the answer, in its order.
const searchWindow = 100

// noSearchAnswer is why a remote whose recipe search answers no search offers none: the reason of the engine's refusal for the cache
// period.
const noSearchAnswer = "The Conan remote answers no recipe search at v2/conans/search."

var (
	_ formats.Catalogue     = remoteAdapter{}
	_ formats.VersionProber = remoteAdapter{}
)

// CatalogueCaps implements [discover.Catalogue]: the search through the remote's recipe search, on its own host; no levels; a search names
// no size; the guide of a package's name, for a remote whose search is off.
func (remoteAdapter) CatalogueCaps(context.Context, discover.Upstream) (discover.CatalogueCaps, error) {
	return discover.CatalogueCaps{
		Search: discover.SearchUpstream, SearchWindow: searchWindow, SearchHint: discover.SearchHintConanSearch, Guide: discover.NameGuideConan,
		LevelsReason: noLevels, Sizes: "unknown",
	}, nil
}

// searchCursor is the position of a search: the names already answered.
type searchCursor struct {
	Offset int `json:"offset,omitempty"`
}

// Search implements [discover.Catalogue]: the names whose references the remote's recipe search answers for *<text>*, the name the text
// spells first, then by name, each with its newest version; the first searchWindow of them, limit a call. The text is a part of a name, in
// any case: one with a character no name has finds nothing and asks nobody, as a pattern character would ask another question. The answer
// is whole, so the total is known; of one past the bound the references within it are ranked, and the page says that there are more.
func (remoteAdapter) Search(ctx context.Context, u discover.Upstream, q discover.SearchQuery) (discover.SearchPage, error) {
	text := strings.ToLower(strings.TrimSpace(q.Text))
	limit := q.Limit
	if limit <= 0 || limit > discover.MaxSearchHits {
		limit = discover.MaxSearchHits
	}
	var cur searchCursor
	if len(q.Cursor) > 0 {
		if err := json.Unmarshal(q.Cursor, &cur); err != nil || cur.Offset < 0 || cur.Offset > searchWindow {
			return discover.SearchPage{}, errs.E(errs.Invalid, errs.CodeInvalidCursor, "The search cursor is not one this format wrote.")
		}
	}
	if !searchable(text) {
		return discover.SearchPage{Done: true}, nil
	}
	m := workmem.NewMeter(ctx, untrusted.ListingStep)
	defer m.Release()
	found, listed, ok, err := searchReferences(ctx, u, "*"+text+"*", m)
	if err != nil {
		return discover.SearchPage{}, err
	}
	if !ok {
		return discover.SearchPage{}, &discover.UnavailableError{Reason: noSearchAnswer, Hint: discover.SearchHintNoSearch}
	}
	hits := byName(found, text)
	page := discover.SearchPage{Total: len(hits)}
	window := hits[:min(len(hits), searchWindow)]
	i := min(cur.Offset, len(window))
	for ; i < len(window) && len(page.Hits) < limit; i++ {
		page.Hits = append(page.Hits, window[i])
	}
	if i == len(window) {
		page.Done, page.Truncated = true, len(hits) > len(window) || listed > maxAnswerEntries
		return page, nil
	}
	page.Cursor, _ = json.Marshal(searchCursor{Offset: i}) //nolint:errchkjson // a struct of an int always encodes
	return page, nil
}

// searchable reports a text the search asks for: a part of a name, of the characters a name has.
func searchable(text string) bool {
	if text == "" || len(text) > refs.MaxLength {
		return false
	}
	for _, c := range text {
		if (c < 'a' || c > 'z') && (c < '0' || c > '9') && c != '_' && c != '+' && c != '.' && c != '-' {
			return false
		}
	}
	return true
}

// byName are the hits of the references: one per name with its newest version by Conan's order, the name first that the text spells, then
// by name.
func byName(found []refs.Ref, first string) []discover.Hit {
	newest := map[string]string{}
	for _, r := range found {
		if v, ok := newest[r.Name]; !ok || refs.CompareVersionTexts(r.VersionText(), v) > 0 {
			newest[r.Name] = r.VersionText()
		}
	}
	hits := make([]discover.Hit, 0, len(newest))
	for name, v := range newest {
		hits = append(hits, discover.Hit{Name: name, Latest: v})
	}
	slices.SortFunc(hits, func(a, b discover.Hit) int {
		switch {
		case a.Name == first:
			return -1
		case b.Name == first:
			return 1
		}
		return strings.Compare(a.Name, b.Name)
	})
	return hits
}

// searchReferences asks the remote's recipe search for a pattern and reads the references it answers up to the bound, charged to m, and
// how many it lists; ok is false for a remote whose search answers no search (404, 405, 501). Every other status but 200 fails.
func searchReferences(ctx context.Context, u discover.Upstream, pattern string, m *workmem.Meter) (found []refs.Ref, listed int, ok bool, err error) {
	target, err := upstreamurl.Path(u.Base(), pathSearch)
	if err != nil {
		return nil, 0, false, err
	}
	target.RawQuery = url.Values{queryPattern: {pattern}}.Encode()
	resp, err := u.Get(ctx, target, mediaJSON, maxAnswerBytes)
	if err != nil {
		return nil, 0, false, err
	}
	switch resp.Status {
	case http.StatusOK:
	case http.StatusNotFound, http.StatusGone, http.StatusMethodNotAllowed, http.StatusNotImplemented:
		return nil, 0, false, nil
	default:
		return nil, 0, false, errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The Conan remote's search answered "+strconv.Itoa(resp.Status)+".")
	}
	found, listed, err = readResults(resp.Body, m)
	if m.Err() != nil {
		return nil, 0, false, m.Err()
	}
	if err != nil {
		return nil, 0, false, &discover.UnavailableError{
			Reason: "The Conan remote's answer at v2/conans/search is no answer of a recipe search.", Hint: discover.SearchHintNoSearch, Shape: true,
		}
	}
	return found, listed, true, nil
}

// nameVersions are the versions the remote's recipe search names for a package name, each once, newest first by Conan's order; none where
// the remote has no package of the name or answers no search. A list past the bound is refused: a part of a package's versions is no list
// of them.
func nameVersions(ctx context.Context, u discover.Upstream, name string) ([]string, error) {
	m := workmem.NewMeter(ctx, untrusted.ListingStep)
	defer m.Release()
	found, listed, _, err := searchReferences(ctx, u, name+"/*", m)
	if err != nil {
		return nil, err
	}
	if listed > maxAnswerEntries {
		return nil, tooManyReferences(listed)
	}
	var versions []string
	seen := map[string]bool{}
	for _, r := range found {
		if v := r.VersionText(); r.Name == name && !seen[v] {
			seen[v] = true
			versions = append(versions, v)
		}
	}
	slices.SortFunc(versions, func(a, b string) int { return refs.CompareVersionTexts(b, a) })
	return versions, nil
}

// Children implements [discover.Catalogue]: a package name has no levels.
func (remoteAdapter) Children(context.Context, discover.Upstream, discover.LevelRequest) (discover.LevelPage, error) {
	return discover.LevelPage{}, discover.ErrNotOffered
}

// Package implements [discover.Catalogue]: the versions the upstream's recipe search names for <name>/*, newest first by Conan's order; a
// remote whose search answers none has no package.
func (remoteAdapter) Package(ctx context.Context, u discover.Upstream, name string, rq discover.VersionsRequest) (discover.PackageInfo, error) {
	name = strings.TrimSpace(name)
	if !validName(name) {
		return discover.PackageInfo{}, lookupShape()
	}
	versions, err := nameVersions(ctx, u, name)
	if err != nil || len(versions) == 0 {
		return discover.PackageInfo{}, err
	}
	facts := make([]discover.VersionFacts, len(versions))
	for i, v := range versions {
		facts[i].Version = v
	}
	info := discover.PackageInfo{Found: true, Name: name}
	info.Versions, info.Total, info.Cursor, info.Done = discover.PageVersions(facts, rq)
	return info, nil
}

// VersionProbe implements [formats.VersionProber] (remote-curation.md R-CUR-011): the manifest and the conanfile.py of the
// version's latest recipe revision, which make it complete.
func (remoteAdapter) VersionProbe(ctx context.Context, u discover.Upstream, name, v string) (formats.Probe, bool, error) {
	ref, err := refs.ParseVersionText(strings.TrimSpace(name), strings.TrimSpace(v))
	if err != nil {
		return formats.Probe{}, false, nil //nolint:nilerr // a text that is no reference names no version
	}
	d := document{kind: docLatest, l: location{ref: ref}}
	body, found, err := u.Document(ctx, d.l.document(segLatest), "")
	if err != nil || !found {
		return formats.Probe{}, false, err
	}
	a, err := readAnswer(d, body)
	if err != nil {
		return formats.Probe{}, false, err
	}
	l := location{ref: ref, rrev: a.revisions[0].Revision}
	return formats.Probe{Name: ref.Name, Version: ref.VersionText(), Files: []formats.Path{{Path: l.stored(manifest.FileName)}, {Path: l.stored(recipe.FileName)}}}, true, nil
}
