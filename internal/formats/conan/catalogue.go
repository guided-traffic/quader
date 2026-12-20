package conan

import (
	"context"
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
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/upstreamurl"
)

// The upstream catalogue of a remote (R-CONAN-020, Q-CONAN-25, remote-curation.md R-CUR-007): the lookup of a package by its exact name
// through the recipe search, and the probe of a version through its latest revision. The search by a part of a name is package CONAN-7's.

// noLevels is the declaration's reason for no levels.
const noLevels = "a Conan package name has no levels"

var _ formats.Catalogue = remoteAdapter{}

// CatalogueCaps implements [discover.Catalogue].
func (remoteAdapter) CatalogueCaps(context.Context, discover.Upstream) (discover.CatalogueCaps, error) {
	return discover.CatalogueCaps{
		Search: discover.SearchNone, SearchHint: discover.SearchHintNoSearch, Guide: discover.NameGuideConan, LevelsReason: noLevels, Sizes: "unknown",
	}, nil
}

// Search implements [discover.Catalogue]: none until package CONAN-7.
func (remoteAdapter) Search(context.Context, discover.Upstream, discover.SearchQuery) (discover.SearchPage, error) {
	return discover.SearchPage{}, discover.ErrNotOffered
}

// Children implements [discover.Catalogue]: a package name has no levels.
func (remoteAdapter) Children(context.Context, discover.Upstream, discover.LevelRequest) (discover.LevelPage, error) {
	return discover.LevelPage{}, discover.ErrNotOffered
}

// Package implements [discover.Catalogue]: the versions the upstream's recipe search names for <name>/*, newest first by Conan's order.
func (remoteAdapter) Package(ctx context.Context, u discover.Upstream, name string, rq discover.VersionsRequest) (discover.PackageInfo, error) {
	name = strings.TrimSpace(name)
	if !validName(name) {
		return discover.PackageInfo{}, formats.NameShapeError("A Conan lookup takes a package's name in lower case, for example zlib or boost.")
	}
	target, err := upstreamurl.Path(u.Base(), pathSearch)
	if err != nil {
		return discover.PackageInfo{}, err
	}
	target.RawQuery = url.Values{queryPattern: {name + "/*"}}.Encode()
	resp, err := u.Get(ctx, target, mediaJSON, maxAnswerBytes)
	if err != nil {
		return discover.PackageInfo{}, err
	}
	switch resp.Status {
	case http.StatusOK:
	case http.StatusNotFound, http.StatusGone:
		return discover.PackageInfo{}, nil
	default:
		return discover.PackageInfo{}, errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The Conan remote's search answered "+strconv.Itoa(resp.Status)+".")
	}
	found, err := readResults(resp.Body)
	if err != nil {
		return discover.PackageInfo{}, err
	}
	var versions []string
	for _, r := range found {
		if r.Name == name {
			versions = append(versions, r.VersionText())
		}
	}
	if len(versions) == 0 {
		return discover.PackageInfo{}, nil
	}
	slices.SortFunc(versions, func(a, b string) int { return refs.CompareVersionTexts(b, a) })
	versions = slices.Compact(versions)
	facts := make([]discover.VersionFacts, len(versions))
	for i, v := range versions {
		facts[i].Version = v
		if (viewAdapter{}).Prerelease(v) {
			facts[i].Flags = []string{"prerelease"}
		}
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
