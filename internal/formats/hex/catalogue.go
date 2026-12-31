package hex

import (
	"bytes"
	"cmp"
	"context"
	"slices"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/hex/hexver"
	"github.com/guided-traffic/quader/internal/formats/hex/registry"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/workmem"
)

// The upstream catalogue of a remote (remote-curation.md R-CUR-007, R-HEX-018). A Hex repository answers no search of its own: hex.pm's is
// its website's API, on another host than the repository. Every one has names, the signed list of its packages, so the search runs here,
// over what the catalogue keeps of that list (Q-HEX-91); what a person types never leaves Quader.
//
//	Search(text)          ─▶ names ─▶ the packages whose name holds the text: the one it spells first, then those it begins, by name
//	Package(name)         ─▶ packages/<name> ─▶ its releases, the newest first
//	VersionProbe(name, v) ─▶ packages/<name> ─▶ the release's tarball
//
// Both files are verified as a fill verifies them, but for the freshness, which the catalogue's reads do not hand over.

// noLevels is the declaration's reason the catalogue has no levels.
const noLevels = "a package's name has no levels"

var (
	_ formats.Catalogue     = remoteAdapter{}
	_ formats.VersionProber = remoteAdapter{}
)

// CatalogueCaps implements [discover.Catalogue]: the search over the upstream's names, no levels, no size: a Package lists none. The guide
// stands for an upstream without names, whose search is off.
func (remoteAdapter) CatalogueCaps(context.Context, discover.Upstream) (discover.CatalogueCaps, error) {
	return discover.CatalogueCaps{
		Search: discover.SearchIndex, SearchHint: discover.SearchHintHexNames, Guide: discover.NameGuideHex, LevelsReason: noLevels,
		Sizes: "unknown",
	}, nil
}

// Search implements [discover.Catalogue]: the packages whose name holds the text, ignoring case and with a "-" read as the "_" a Hex name
// has in its place.
func (remoteAdapter) Search(ctx context.Context, u discover.Upstream, q discover.SearchQuery) (discover.SearchPage, error) {
	text := strings.ReplaceAll(strings.ToLower(strings.TrimSpace(q.Text)), "-", "_")
	if text == "" {
		return discover.SearchPage{Total: -1, Done: true}, nil
	}
	l, err := catalogueNames(ctx, u)
	if err != nil {
		return discover.SearchPage{}, err
	}
	type found struct {
		rank int
		hit  discover.Hit
	}
	var fs []found
	for _, n := range l.names {
		name := strings.ToLower(n.name)
		if !strings.Contains(name, text) {
			continue
		}
		f := found{rank: 2, hit: discover.Hit{Name: n.name}}
		switch {
		case name == text:
			f.rank = 0
		case strings.HasPrefix(name, text):
			f.rank = 1
		}
		if n.updated > 0 {
			f.hit.Updated = time.Unix(n.updated, 0).UTC()
		}
		fs = append(fs, f)
	}
	slices.SortFunc(fs, func(a, b found) int {
		return cmp.Or(cmp.Compare(a.rank, b.rank), strings.Compare(a.hit.Name, b.hit.Name))
	})
	hits := make([]discover.Hit, len(fs))
	for i := range fs {
		hits[i] = fs[i].hit
	}
	page := discover.SearchPage{Total: len(hits)}
	page.Hits, page.Cursor, page.Done = discover.PageHits(hits, q.Cursor, q.Limit, discover.MaxSearchHits)
	return page, nil
}

// nameList is what the catalogue keeps of an upstream's names: each package's name and the time of its last change, no other byte of the
// file. hex.pm's 23,947 names keep as about 1 MB, under the quarter of the catalogue's 32 MiB one kept form may take (Q-CUR-296).
type nameList struct {
	names []listedName
	size  int64
}

type listedName struct {
	name    string
	updated int64 // Unix seconds, 0 for none
}

// add keeps a package of the file; a name no Hex repository gives is left out.
func (l *nameList) add(p *registry.NamesPackage) {
	if !validName(p.Name) {
		return
	}
	l.names = append(l.names, listedName{name: p.Name, updated: publishedAt(p.UpdatedAt).Unix()})
	l.size += int64(len(p.Name)) + 24
}

// catalogueNames is the upstream's verified names as the catalogue keeps them (discover.Kept: per replica, for the catalogue's period).
// The copy a mirror stored is not asked: nothing renews it once the remote is no mirror. An upstream without names has no search.
func catalogueNames(ctx context.Context, u discover.Upstream) (*nameList, error) {
	s := SettingsOf(u.Settings())
	kept, found, err := discover.Kept(ctx, u, pathNames, "", func(ctx context.Context, doc []byte) (any, int64, error) {
		var l *nameList
		_, file := splitFreshness(doc)
		err := withKeyLists(ctx, u, s, func(lists registry.KeyListFiles) error {
			work := readMeter(ctx)
			defer work.Release()
			lim, err := chargedRead(work, len(doc))
			if err != nil {
				return err
			}
			l = &nameList{}
			_, err = readNames(s, lists, nil, file, time.Now(), lim, l.add)
			return err
		})
		if err != nil {
			return nil, 0, err
		}
		return l, l.size, nil
	})
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, &discover.UnavailableError{
			Reason: "This repository's upstream serves no list of its packages, so there is nothing to search; look a package up by its exact name.",
			Hint:   discover.SearchHintNoSearch,
		}
	}
	l, ok := kept.(*nameList)
	if !ok {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "The catalogue kept another form of a Hex upstream's names.")
	}
	return l, nil
}

// Children implements [discover.Catalogue]: a name has no levels.
func (remoteAdapter) Children(context.Context, discover.Upstream, discover.LevelRequest) (discover.LevelPage, error) {
	return discover.LevelPage{}, discover.ErrNotOffered
}

// Package implements [discover.Catalogue]: the releases the upstream's Package lists, the newest first; a package the upstream does not
// have is not found.
func (remoteAdapter) Package(ctx context.Context, u discover.Upstream, name string, rq discover.VersionsRequest) (discover.PackageInfo, error) {
	name = strings.TrimSpace(name)
	if !validName(name) {
		return discover.PackageInfo{}, formats.NameShapeError("A Hex package's name is letters, digits and underscores, as jason or phoenix_html.")
	}
	work := readMeter(ctx)
	defer work.Release()
	pkg, err := cataloguePackage(ctx, work, u, name)
	if err != nil || pkg == nil {
		return discover.PackageInfo{}, err
	}
	type listed struct {
		v     hexver.Version
		facts discover.VersionFacts
	}
	var ls []listed
	for i := range pkg.Releases {
		r := &pkg.Releases[i]
		v, err := hexver.Parse(r.Version)
		if err != nil {
			continue
		}
		l := listed{v: v, facts: discover.VersionFacts{Version: r.Version}}
		if t := publishedAt(r.PublishedAt); t.Unix() > 0 {
			l.facts.Published = t
		}
		ls = append(ls, l)
	}
	if len(ls) == 0 {
		return discover.PackageInfo{}, nil
	}
	slices.SortStableFunc(ls, func(a, b listed) int { return hexver.Compare(b.v, a.v) })
	facts := make([]discover.VersionFacts, len(ls))
	for i, l := range ls {
		facts[i] = l.facts
	}
	info := discover.PackageInfo{Found: true, Name: name}
	info.Versions, info.Total, info.Cursor, info.Done = discover.PageVersions(facts, rq)
	return info, nil
}

// VersionProbe implements [formats.VersionProber] (remote-curation.md R-CUR-011): the tarball of a release the upstream lists.
func (remoteAdapter) VersionProbe(ctx context.Context, u discover.Upstream, name, v string) (formats.Probe, bool, error) {
	if !validName(name) {
		return formats.Probe{}, false, nil
	}
	work := readMeter(ctx)
	defer work.Release()
	pkg, err := cataloguePackage(ctx, work, u, name)
	if err != nil || pkg == nil {
		return formats.Probe{}, false, err
	}
	if !slices.ContainsFunc(pkg.Releases, func(r registry.Release) bool { return r.Version == v }) {
		return formats.Probe{}, false, nil
	}
	return formats.Probe{Name: name, Version: v, Files: []formats.Path{{Path: TarballPath(name, v)}}}, true, nil
}

// cataloguePackage reads the upstream's Package of a name through the lent upstream and verifies it as a fill does, but for the freshness:
// the catalogue may show a stored copy of any age. Where the stored copy's key is none of the upstream's any more, the upstream's file of
// now decides. nil where the upstream does not have the package. What the Package holds is charged to work, which the caller releases.
func cataloguePackage(ctx context.Context, work *workmem.Meter, u discover.Upstream, name string) (*registry.Package, error) {
	s := SettingsOf(u.Settings())
	doc, found, err := u.Document(ctx, PackagePath(name), "")
	if err != nil || !found {
		return nil, err
	}
	_, file := splitFreshness(doc)
	var pkg *registry.Package
	read := func(file []byte) error {
		return withKeyLists(ctx, u, s, func(lists registry.KeyListFiles) error {
			lim, err := chargedRead(work, len(file))
			if err != nil {
				return err
			}
			pkg, err = decodeUpstreamPackage(s, lists, name, nil, file, lim)
			return err
		})
	}
	failed := read(file)
	if !isUnverified(failed) {
		return pkg, failed
	}
	now, err := upstreamNow(ctx, u, PackagePath(name))
	if err != nil || len(now) == 0 || bytes.Equal(now, file) {
		return nil, failed
	}
	if err := read(now); err != nil {
		return nil, err
	}
	return pkg, nil
}

// isUnverified reports a check of the upstream's keys that failed.
func isUnverified(err error) bool {
	e, ok := errs.As(err)
	return ok && e.Code == errs.CodeHexUpstreamUnverified
}

// upstreamNow is the upstream's file at path as it serves it now, never the stored copy, kept for the catalogue's period; nil for none.
func upstreamNow(ctx context.Context, u discover.Upstream, path string) ([]byte, error) {
	v, _, err := discover.Kept(ctx, u, path, "", func(_ context.Context, b []byte) (any, int64, error) { return b, int64(len(b)), nil })
	b, _ := v.([]byte)
	return b, err
}

// withKeyLists runs check with the upstream's key lists: the ones u holds, then, where the check fails with them, the upstream's own of
// now. The catalogue is lent a stored list of any age, and a file signed since may need a newer one. An upstream with one public key has
// none.
func withKeyLists(ctx context.Context, u discover.Upstream, s Settings, check func(registry.KeyListFiles) error) error {
	if s.RootKeys == "" {
		return check(registry.KeyListFiles{})
	}
	lists, err := keyListsOf(func(path string) ([]byte, error) {
		b, _, err := u.Document(ctx, path, "")
		return b, err
	})
	if err != nil {
		return err
	}
	failed := check(lists)
	if !isUnverified(failed) {
		return failed
	}
	now, err := keyListsOf(func(path string) ([]byte, error) { return upstreamNow(ctx, u, path) })
	if err != nil || bytes.Equal(now.Intermediate, lists.Intermediate) && bytes.Equal(now.Signing, lists.Signing) {
		return failed
	}
	return check(now)
}

// keyListsOf are both key lists, each read with read.
func keyListsOf(read func(path string) ([]byte, error)) (l registry.KeyListFiles, err error) {
	if l.Intermediate, err = read(pathKeysIntermediate); err == nil {
		l.Signing, err = read(pathKeysSigning)
	}
	return l, err
}
