package rubygems

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/rubygems/gemver"
	"github.com/guided-traffic/quader/internal/formats/rubygems/index"
	"github.com/guided-traffic/quader/internal/formats/rubygems/names"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// The upstream catalogue of a remote (remote-curation.md R-CUR-007, formats/rubygems.md R-GEMS-018): the floor every remote declares, a
// gem looked up by its exact name over its info file, as Bundler reads it, and the guide of a gem's name under the lookup. The search and
// rubygems.org's site search are package GEMS-7's.
//
//	Package(name)         ─▶ u.Document(info/<name>) ─▶ its versions, newest first, each with its platforms
//	VersionProbe(name, v) ─▶ the same ─▶ the version's pure .gem, else each platform's (a probe, R-CUR-011)

// noSearch is the declaration's reason for no search (formats.CatalogueDeclaration).
const noSearch = "rubygems.org's search is not read yet (package GEMS-7, formats/rubygems.md R-GEMS-018); a gem is looked up by its name"

// noLevels is the declaration's reason for no levels.
const noLevels = "a gem's name has no levels"

var (
	_ formats.Catalogue     = remoteAdapter{}
	_ discover.Catalogue    = remoteAdapter{}
	_ formats.VersionProber = remoteAdapter{}
)

// CatalogueCaps implements [discover.Catalogue]: no search and no levels; an info file tells no size; the guide of a gem's name, and
// rubygems.org's site search for the preset's upstream (R-CUR-029); another gem server has no known site.
func (remoteAdapter) CatalogueCaps(_ context.Context, u discover.Upstream) (discover.CatalogueCaps, error) {
	caps := discover.CatalogueCaps{
		Search: discover.SearchNone, SearchHint: discover.SearchHintNoSearch, LevelsReason: noLevels, Sizes: "unknown",
		Guide: discover.NameGuideRubyGems,
	}
	if discover.SameUpstream(u.Base(), presetURL) {
		caps.Sites = []discover.SiteSearch{{Kind: discover.SitePackages, URL: "https://rubygems.org/search", Query: "query"}}
	}
	return caps, nil
}

// Search implements [discover.Catalogue]: none yet.
func (remoteAdapter) Search(context.Context, discover.Upstream, discover.SearchQuery) (discover.SearchPage, error) {
	return discover.SearchPage{}, discover.ErrNotOffered
}

// Children implements [discover.Catalogue]: a gem's name has no levels.
func (remoteAdapter) Children(context.Context, discover.Upstream, discover.LevelRequest) (discover.LevelPage, error) {
	return discover.LevelPage{}, discover.ErrNotOffered
}

// catalogueLines reads the info file of a valid gem name through u, filling it when stale; found is false for a gem the upstream does not
// have.
func catalogueLines(ctx context.Context, u discover.Upstream, name string) ([]index.InfoLine, bool, error) {
	doc, ok, err := u.Document(ctx, names.InfoPath(name), "")
	if err != nil || !ok {
		return nil, false, err
	}
	lines, ok := infoLines(doc)
	return lines, ok, nil
}

// Package implements [discover.Catalogue]: the versions the gem's info file lists, newest first by RubyGems' order (R-GEMS-003), each
// once with its platforms and the time its first file was published.
func (remoteAdapter) Package(ctx context.Context, u discover.Upstream, name string, rq discover.VersionsRequest) (discover.PackageInfo, error) {
	name = strings.TrimSpace(name)
	if names.Valid(name) != nil {
		return discover.PackageInfo{}, formats.NameShapeError("A RubyGems lookup takes a gem's name as it is written, for example rails or Acme_Tools.")
	}
	lines, found, err := catalogueLines(ctx, u, name)
	if err != nil || !found {
		return discover.PackageInfo{}, err
	}
	at := map[string]int{}
	var facts []discover.VersionFacts
	for _, l := range lines {
		v, ok := versionCanon{}.Canonical(l.Version)
		if !ok {
			continue
		}
		i, seen := at[v]
		if !seen {
			i = len(facts)
			at[v] = i
			fv := discover.VersionFacts{Version: v}
			if gemver.MustParse(v).Prerelease() {
				fv.Flags = []string{"prerelease"}
			}
			facts = append(facts, fv)
		}
		platform := l.Platform
		if platform == "" {
			platform = gemver.Ruby
		}
		facts[i].Platforms = append(facts[i].Platforms, platform)
		if t, err := time.Parse(time.RFC3339, l.CreatedAt); err == nil && (facts[i].Published.IsZero() || t.Before(facts[i].Published)) {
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
// where it has one, else by each platform's .gem. A version the file does not list is not there.
func (remoteAdapter) VersionProbe(ctx context.Context, u discover.Upstream, name, v string) (formats.Probe, bool, error) {
	name = strings.TrimSpace(name)
	if !validName(name) {
		return formats.Probe{}, false, nil
	}
	lines, found, err := catalogueLines(ctx, u, name)
	if err != nil || !found {
		return formats.Probe{}, false, err
	}
	want, ok := versionCanon{}.Canonical(v)
	if !ok {
		return formats.Probe{}, false, nil
	}
	p := formats.Probe{Name: name, Version: want}
	for _, l := range lines {
		lv, ok := versionCanon{}.Canonical(l.Version)
		if !ok || lv != want {
			continue
		}
		f := names.Full{Name: name, Version: gemver.MustParse(lv), Platform: gemver.Ruby}
		if l.Platform == "" {
			p.Files = []formats.Path{{Path: names.GemPath(f)}}
			return p, true, nil
		}
		f.Platform = l.Platform
		if len(p.Files) < formats.MaxProbeFiles {
			p.Files = append(p.Files, formats.Path{Path: names.GemPath(f)})
		}
	}
	return p, len(p.Files) > 0, nil
}

// validName reports whether a string is a gem name: a probe of anything else finds nothing, without an error.
func validName(name string) bool { return names.Valid(name) == nil }
