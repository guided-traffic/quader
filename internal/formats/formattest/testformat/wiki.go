package testformat

import (
	"context"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/versionkey"
)

// The test format's wiki search (formats.ViewWikiFinder, api-and-ui.md R-API-029, authorization.md R-AUTHZ-034): a version of a format
// with wiki content (WithWiki) is found by a part of its README, ReadmeSample, which its publish notes in the data port.

// WikiFindsAnyRepository lets the wiki search answer versions of every repository it noted, not only of those it was asked about, so a
// search over one repository finds the versions of another: check 15 (R-API-029).
const WikiFindsAnyRepository Defect = "wiki-finds-any-repository"

// WikiFinder is the test format with a wiki search: Finding wraps it, so only a variant that asks for one has the optional hook and
// every other runs no check of it.
type WikiFinder struct{ Format }

var _ formats.ViewWikiFinder = WikiFinder{}

// Finding returns the format with the wiki search.
func Finding(f Format) WikiFinder { return WikiFinder{f} }

// FindWiki implements [formats.ViewWikiFinder]: the noted versions of the repositories whose README holds the text, case-insensitively,
// at most limit+1.
func (w WikiFinder) FindWiki(_ context.Context, ports formats.DataPorts, f formats.ViewFind, limit int) ([]formats.VersionID, error) {
	st, ok := ports.FormatData(ID).(Store)
	if !ok || f.Text == "" {
		return nil, nil
	}
	return st.FindWiki(f.Repos, w.has(string(WikiFindsAnyRepository)), f.Text, limit+1), nil
}

// wikiNote is one version's wiki text in the in-memory port.
type wikiNote struct {
	repo string
	id   formats.VersionID
	text string
}

// NoteWiki implements Store.
func (m *MemStore) NoteWiki(repo string, id formats.VersionID, text string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.wiki = append(m.wiki, wikiNote{repo: repo, id: id, text: text})
}

// FindWiki implements Store: the notes noted last first (Q-API-569); everyRepo reads every repository's notes, which only the defect
// WikiFindsAnyRepository asks for.
func (m *MemStore) FindWiki(repos []string, everyRepo bool, text string, limit int) []formats.VersionID {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []formats.VersionID
	for _, n := range slices.Backward(m.wiki) {
		if len(out) < limit && (everyRepo || slices.Contains(repos, n.repo)) && strings.Contains(strings.ToLower(n.text), strings.ToLower(text)) {
			out = append(out, n.id)
		}
	}
	return out
}

// FindsWikiText lets the description search of a format with a package view (Searching) match a version's README as it would match a
// description: a caller who reads the artifacts and not the wiki would learn which version's wiki holds a text. Check 15 (api-and-ui.md
// Q-API-570, R-API-029).
const FindsWikiText Defect = "finds-wiki-text"

// Searcher is the test format with a package view whose description search (ViewAdapter.Find) check 15 judges: Searching wraps it, so
// only a variant that asks for one has a view and every other runs no check of it.
type Searcher struct{ Format }

// Searching returns the format with a package view.
func Searching(f Format) Searcher { return Searcher{f} }

// View implements [formats.Format]: the view of the description search alone.
func (s Searcher) View() formats.ViewAdapter { return searchView(s) }

// searchView is the view adapter of Searcher: its versions in byte order, none a pre-release, nothing described, withheld or listed;
// the test format stores no description, so its description search finds nothing, and with FindsWikiText the versions whose README
// holds the text.
type searchView Searcher

var _ formats.ViewAdapter = searchView{}

func (searchView) Compare(a, b string) int { return strings.Compare(a, b) }
func (searchView) SortKey(v string) []byte { return versionkey.Of(nil, false, v) }
func (searchView) Prerelease(string) bool  { return false }
func (searchView) Describe(context.Context, formats.DataPorts, []formats.ViewVersion, formats.ViewFields, func(string) bool) (map[formats.VersionID]formats.ViewData, error) {
	return nil, nil //nolint:nilnil // nothing to describe
}

// Find implements [formats.ViewAdapter]: nothing, or with FindsWikiText the noted versions of the repositories whose README holds the text.
func (v searchView) Find(_ context.Context, ports formats.DataPorts, f formats.ViewFind, limit int) ([]formats.VersionID, error) {
	st, ok := ports.FormatData(ID).(Store)
	if !ok || f.Text == "" || !v.has(string(FindsWikiText)) {
		return nil, nil
	}
	return st.FindWiki(f.Repos, false, f.Text, limit+1), nil
}

func (searchView) Withheld(context.Context, formats.DataPorts, []string) ([]formats.VersionID, error) {
	return nil, nil
}

func (searchView) Stored(context.Context, formats.DataPorts, formats.StoredQuery) (formats.Stored, error) {
	return formats.Stored{}, nil
}
