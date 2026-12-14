package testformat

import (
	"context"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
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

// FindWiki implements Store: everyRepo reads every repository's notes, which only the defect WikiFindsAnyRepository asks for.
func (m *MemStore) FindWiki(repos []string, everyRepo bool, text string, limit int) []formats.VersionID {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []formats.VersionID
	for _, n := range m.wiki {
		if len(out) < limit && (everyRepo || slices.Contains(repos, n.repo)) && strings.Contains(strings.ToLower(n.text), strings.ToLower(text)) {
			out = append(out, n.id)
		}
	}
	return out
}
