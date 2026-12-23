package cran

import (
	"bytes"
	"context"
	"crypto/sha256"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/cran/version"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// The upstream catalogue of a remote (remote-curation.md R-CUR-007, formats/cran.md Q-CRAN-25): a repository root has its source index
// and archive.rds and no search interface. The catalogue keeps a list of each (catalogueList: names and versions, no other field), made
// of the remote's stored copy, else of the upstream's, which the catalogue keeps per replica, revalidates after its period and never
// stores (R-CUR-008, Q-CUR-296): CRAN's archive.rds is 5.9 MB, which a lookup must not fetch again.
//
//	stored copy ─▶ its list, made once per content (parsedCache)
//	none stored ─▶ discover.Kept: the list of the upstream's, kept per replica, revalidated with its ETag
//
//	Search(text)          ─▶ src/contrib's index ─▶ the names that hold the text, ignoring case: the one it spells first, then by name
//	Package(name)         ─▶ src/contrib's index and archive.rds ─▶ the name's versions, newest first by R's order
//	VersionProbe(name, v) ─▶ the same ─▶ the source package of the version, at the path a remote stores it (Q-CRAN-65)

// noLevels is the declaration's reason the catalogue has no levels.
const noLevels = "a repository root lists every package in one source index: there is no level above a package"

var (
	_ formats.Catalogue     = remoteAdapter{}
	_ discover.Catalogue    = remoteAdapter{}
	_ formats.VersionProber = remoteAdapter{}
)

// CatalogueCaps implements [discover.Catalogue]: the search over the names of the source index, no levels, no size the index tells.
func (remoteAdapter) CatalogueCaps(context.Context, discover.Upstream) (discover.CatalogueCaps, error) {
	return discover.CatalogueCaps{
		Search: discover.SearchIndex, SearchHint: discover.SearchHintCranIndex, LevelsReason: noLevels, Sizes: "unknown",
	}, nil
}

// Search implements [discover.Catalogue]: the names of the source index that hold the text, ignoring case; the name the text spells
// first, then by name.
func (a remoteAdapter) Search(ctx context.Context, u discover.Upstream, q discover.SearchQuery) (discover.SearchPage, error) {
	text := strings.ToLower(strings.TrimSpace(q.Text))
	if text == "" {
		return discover.SearchPage{Total: -1, Done: true}, nil
	}
	l, err := a.f.catalogueIndex(ctx, u)
	if err != nil || l == nil {
		return discover.SearchPage{Total: 0, Done: true}, err
	}
	var names []string
	for n := range l.names {
		if strings.Contains(strings.ToLower(n), text) {
			names = append(names, n)
		}
	}
	rankNames(names, text)
	hits := make([]discover.Hit, len(names))
	for i, n := range names {
		hits[i] = discover.Hit{Name: n, Latest: l.newest(n)}
	}
	page := discover.SearchPage{Total: len(hits)}
	page.Hits, page.Cursor, page.Done = discover.PageHits(hits, q.Cursor, q.Limit, discover.MaxSearchHits)
	return page, nil
}

// rankNames orders a search's names: the one the text spells, ignoring case, first ("here" among the names that hold it), then by name.
func rankNames(names []string, text string) {
	slices.SortFunc(names, func(a, b string) int {
		ea, eb := strings.ToLower(a) == text, strings.ToLower(b) == text
		switch {
		case ea && !eb:
			return -1
		case eb && !ea:
			return 1
		}
		return strings.Compare(a, b)
	})
}

// Children implements [discover.Catalogue]: a repository root has no levels above a package.
func (remoteAdapter) Children(context.Context, discover.Upstream, discover.LevelRequest) (discover.LevelPage, error) {
	return discover.LevelPage{}, discover.ErrNotOffered
}

// Package implements [discover.Catalogue]: the versions the source index and archive.rds name of the name, newest first by R's order
// (R-CRAN-003).
func (a remoteAdapter) Package(ctx context.Context, u discover.Upstream, name string, rq discover.VersionsRequest) (discover.PackageInfo, error) {
	name = strings.TrimSpace(name)
	if !version.ValidName(name) {
		return discover.PackageInfo{}, formats.NameShapeError("A CRAN lookup takes a package's name, for example ggplot2.")
	}
	files, err := a.f.catalogueFiles(ctx, u, name)
	if err != nil || len(files) == 0 {
		return discover.PackageInfo{}, err
	}
	var vs []version.Version
	seen := map[string]bool{}
	for _, f := range files {
		if v, err := version.Parse(f.version); err == nil && !seen[f.version] {
			seen[f.version] = true
			vs = append(vs, v)
		}
	}
	slices.SortFunc(vs, func(a, b version.Version) int { return version.Compare(b, a) })
	facts := make([]discover.VersionFacts, len(vs))
	for i, v := range vs {
		facts[i] = discover.VersionFacts{Version: v.String()}
	}
	info := discover.PackageInfo{Found: true, Name: name}
	info.Versions, info.Total, info.Cursor, info.Done = discover.PageVersions(facts, rq)
	return info, nil
}

// VersionProbe implements [formats.VersionProber] (remote-curation.md R-CUR-011): the version's source package, at src/contrib/<file>
// where a remote stores it whichever address its upstream keeps it at (Q-CRAN-65); a version neither the index nor archive.rds names is
// not there. Binaries are fetched by the clients that ask for them.
func (a remoteAdapter) VersionProbe(ctx context.Context, u discover.Upstream, name, v string) (formats.Probe, bool, error) {
	name, v = strings.TrimSpace(name), strings.TrimSpace(v)
	if !version.ValidName(name) {
		return formats.Probe{}, false, nil
	}
	files, err := a.f.catalogueFiles(ctx, u, name)
	if err != nil {
		return formats.Probe{}, false, err
	}
	for _, f := range files {
		if f.version == v {
			return formats.Probe{Name: name, Version: v, Files: []formats.Path{{Path: dirSources + "/" + f.file}}}, true, nil
		}
	}
	return formats.Probe{}, false, nil
}

// catalogueFile is a source package of a name the catalogue read: its file name and version.
type catalogueFile struct{ file, version string }

// catalogueFiles are the name's source packages the source index and archive.rds list.
func (f *Format) catalogueFiles(ctx context.Context, u discover.Upstream, name string) ([]catalogueFile, error) {
	l, err := f.catalogueIndex(ctx, u)
	if err != nil {
		return nil, err
	}
	out := l.files(name)
	arch, found, err := catalogueRead(ctx, u, archivePath, &f.caches.lists, func(b []byte) (*catalogueList, error) {
		a, err := readUpstreamArchive(ctx, bytes.NewReader(b))
		if err != nil {
			return nil, err
		}
		return listOfArchive(a), nil
	})
	if err != nil || !found {
		return out, err
	}
	return append(out, arch.files(name)...), nil
}

// catalogueIndex is what the catalogue keeps of the upstream's source index: PACKAGES.gz, else PACKAGES; nil when it has neither.
func (f *Format) catalogueIndex(ctx context.Context, u discover.Upstream) (*catalogueList, error) {
	for _, file := range []string{FilePackagesGz, FilePackages} {
		gz := file == FilePackagesGz
		l, found, err := catalogueRead(ctx, u, dirSources+"/"+file, &f.caches.lists, func(b []byte) (*catalogueList, error) {
			x, err := readUpstreamIndex(ctx, bytes.NewReader(b), gz, contribDir{kind: dirSource})
			if err != nil {
				return nil, err
			}
			return listOfIndex(x), nil
		})
		if err != nil || found {
			return l, err
		}
	}
	return nil, nil
}

// catalogueRead is what the catalogue keeps of the document at path of the remote u is lent for: of the stored copy, kept once per
// content in c, else of the upstream's, kept by the catalogue (discover.Kept). found is false when neither has it.
func catalogueRead(ctx context.Context, u discover.Upstream, path string, c *parsedCache[*catalogueList],
	parse func([]byte) (*catalogueList, error),
) (*catalogueList, bool, error) {
	b, held, err := discover.Held(ctx, u, path, "")
	if err != nil {
		return nil, false, err
	}
	if held {
		key := catalogueKey(u, path, b)
		l, err := c.load(ctx, key, func() (*catalogueList, error) { return parse(b) })
		return l, err == nil, err
	}
	kept, found, err := discover.Kept(ctx, u, path, "", func(b []byte) (any, int64, error) {
		l, err := parse(b)
		if err != nil {
			return nil, 0, err
		}
		return l, l.size, nil
	})
	if err != nil || !found {
		return nil, false, err
	}
	l, ok := kept.(*catalogueList)
	if !ok {
		return nil, false, errs.E(errs.Internal, errs.CodeInternal, "The catalogue kept another form of a CRAN remote's "+path+".")
	}
	return l, true, nil
}

// catalogueList is what the catalogue keeps of a source index or of archive.rds: each name's source packages as lines "<version>", or
// "<version> <file>" where the file is not <name>_<version>.tar.gz, no other field. CRAN's archive.rds of 5.9 MB (185,580 files of 28,861
// names) keeps as 3.2 MB by its count, its source index of 26,163 entries as 2.0 MB [M], under the quarter of the catalogue's 32 MiB a kept form may
// take (Q-CUR-296); parsed whole either would take tens of MB and never be kept, so every lookup fetched archive.rds again.
type catalogueList struct {
	names map[string][]byte
	size  int64
}

func newCatalogueList() *catalogueList { return &catalogueList{names: map[string][]byte{}} }

func (l *catalogueList) add(name, ver, file string) {
	line := ver + "\n"
	if file != sourceFile(name, ver) {
		line = ver + " " + file + "\n"
	}
	if _, seen := l.names[name]; !seen {
		l.size += int64(len(name)) + 64
	}
	l.names[name] = append(l.names[name], line...) // grown, not joined: an upstream may name a million files of one package
	l.size += int64(len(line))
}

// files are the name's source packages.
func (l *catalogueList) files(name string) []catalogueFile {
	if l == nil {
		return nil
	}
	var out []catalogueFile
	for line := range strings.Lines(string(l.names[name])) {
		v, file, named := strings.Cut(strings.TrimSuffix(line, "\n"), " ")
		if !named {
			file = sourceFile(name, v)
		}
		out = append(out, catalogueFile{file: file, version: v})
	}
	return out
}

// newest is the name's newest version by R's order.
func (l *catalogueList) newest(name string) string {
	var best version.Version
	found := false
	for _, f := range l.files(name) {
		if v, err := version.Parse(f.version); err == nil && (!found || version.Compare(v, best) > 0) {
			best, found = v, true
		}
	}
	if !found {
		return ""
	}
	return best.String()
}

// sourceFile is the file name of a source package.
func sourceFile(name, ver string) string { return name + "_" + ver + ".tar.gz" }

// listOfIndex is the catalogue's list of a source index: each entry with a source package.
func listOfIndex(x *upstreamIndex) *catalogueList {
	l := newCatalogueList()
	for _, e := range x.entries {
		if e.file != "" {
			l.add(e.name, e.version, e.file)
		}
	}
	return l
}

// listOfArchive is the catalogue's list of archive.rds: each archived file whose name reads as a source package of its name.
func listOfArchive(a *upstreamArchive) *catalogueList {
	l := newCatalogueList()
	for name, fs := range a.pkgs {
		for _, af := range fs {
			file := af.Path[strings.LastIndexByte(af.Path, '/')+1:]
			if n, v, ok := fileName(file); ok && n == name {
				l.add(name, v, file)
			}
		}
	}
	return l
}

// catalogueKey keys a document the catalogue read by its repository, where the upstream names one, and its content.
func catalogueKey(u discover.Upstream, path string, b []byte) docKey {
	k := docKey{path: "catalogue:" + path, digest: sha256.Sum256(b)}
	if r, ok := u.(discover.RepositoryIDer); ok {
		k.repo = r.RepositoryID()
	}
	return k
}
