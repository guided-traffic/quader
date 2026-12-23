package conan

import (
	"context"
	"encoding/json"
	"net/url"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/conan/refs"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// The mirror's discovery (formats/conan.md R-CONAN-020, Q-CONAN-61; repositories-and-proxy.md R-REPO-050 to R-REPO-052). The remote
// adapter implements discover.Lister, so that the catalog fact Mirror is true and a remote may run in mode mirror. A pass discovers by
// `names` alone: the package names the include patterns name literally, to which the engine adds the packages the repository holds; a
// Conan remote lists no names but by its search, and ConanCenter's whole index is no team's include. A package's plan is its versions by
// the recipe search, and for each version the engine keeps the newest recipe revision, read through u.Document as the client reads it
// (latest, then the revision's files), with every recipe file the revision holds. Binaries are the clients' to fetch (H-4350). Nothing
// here keeps state between calls.
//
//	names ─▶ the include patterns without a wildcard that are package names the scope admits, sorted, Limit a page
//	plan  ─▶ v2/conans/search?q=<name>/* ─▶ per kept version, newest first: …/latest ─▶ …/revisions/<rrev>/files ─▶ each recipe file

var _ discover.Lister = remoteAdapter{}

// mirrorDefaultLimit is the page size of a request that names none.
const mirrorDefaultLimit = 1000

// MirrorHosts is empty: every file is served by the remote's own host.
func (remoteAdapter) MirrorHosts(*url.URL) []string { return nil }

// MirrorMethods offers names alone (Q-CONAN-61).
func (remoteAdapter) MirrorMethods(context.Context, discover.Upstream) ([]discover.Method, error) {
	return []discover.Method{discover.MethodNames}, nil
}

// MirrorReach is ReachNames: the mirror reads no list of packages.
func (remoteAdapter) MirrorReach() discover.Reach { return discover.ReachNames }

// mirrorCursor is the position of a pass: the names already returned.
type mirrorCursor struct {
	Skip int `json:"skip,omitempty"`
}

// MirrorNames returns the next page of the include's package names; any other method is unavailable.
func (remoteAdapter) MirrorNames(_ context.Context, _ discover.Upstream, rq discover.PageRequest) (discover.Page, error) {
	if rq.Method != discover.MethodNames {
		return discover.Page{}, discover.ErrMethodUnavailable
	}
	var cur mirrorCursor
	if len(rq.Cursor) > 0 {
		if err := json.Unmarshal(rq.Cursor, &cur); err != nil || cur.Skip < 0 {
			return discover.Page{}, errs.E(errs.Invalid, errs.CodeInvalidCursor, "The mirror cursor is not one this format wrote.")
		}
	}
	limit := rq.Limit
	if limit <= 0 {
		limit = mirrorDefaultLimit
	}
	var all []string
	for _, pattern := range rq.Scope.Include {
		literal, wildcard := discover.LiteralPrefix(pattern)
		name := strings.TrimSpace(literal)
		if wildcard || !validName(name) || slices.Contains(all, name) || rq.Scope.Admits == nil || !rq.Scope.Admits(name) {
			continue
		}
		all = append(all, name)
	}
	slices.Sort(all)
	from := min(cur.Skip, len(all))
	to := min(from+limit, len(all))
	page := discover.Page{Names: all[from:to], Done: to == len(all)}
	if !page.Done {
		page.Cursor, _ = json.Marshal(mirrorCursor{Skip: to}) //nolint:errchkjson // a struct of an int always encodes
	}
	return page, nil
}

// MirrorPlan reads the name's versions by the recipe search and, for the versions the engine keeps (its bounds and the delivery rules,
// read here so that a version left out costs no request), the newest recipe revision's files: the manifest, conanfile.py and the
// archives, conan_sources.tgz among them, newest version first by Conan's order. A name the upstream does not have, a remote whose search
// answers none, or a name that is no package name is an empty plan; a version whose latest or files the upstream no longer has is left
// out. Neither answer names a size: a plan has none.
func (remoteAdapter) MirrorPlan(ctx context.Context, u discover.Upstream, name string) (discover.Plan, error) {
	plan := discover.Plan{Name: name}
	if !validName(name) {
		return plan, nil
	}
	found, _, err := searchReferences(ctx, u, name+"/*")
	if err != nil {
		return plan, err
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
	bounds := discover.BoundsOf(u)
	delivers := discover.DeliveredBy(u)
	kept := 0
	for _, v := range versions {
		// A version the delivery rules do not deliver takes no place of the newest (remote-curation.md R-CUR-026, Q-CUR-226); the engine's
		// bounds say which version is a pre-release (Q-REPO-730).
		if bounds.LeavesOut(v, false) || !delivers(name, v) || bounds.MaxVersions > 0 && kept >= bounds.MaxVersions {
			continue
		}
		items, err := revisionFiles(ctx, u, name, v)
		if err != nil {
			return discover.Plan{}, err
		}
		if len(items) == 0 {
			continue
		}
		kept++
		for _, file := range items {
			plan.Items = append(plan.Items, discover.Item{Version: v, Path: file})
		}
	}
	return plan, nil
}

// revisionFiles fills the version's latest through u.Document and names the stored paths of its newest recipe revision's recipe files
// (recipeFiles); none where the upstream has no such version.
func revisionFiles(ctx context.Context, u discover.Upstream, name, v string) ([]string, error) {
	ref, err := refs.ParseVersionText(name, v)
	if err != nil {
		return nil, nil //nolint:nilerr // a version the search names that is no reference's is no version of the plan
	}
	latest := document{kind: docLatest, l: location{ref: ref}}
	body, found, err := u.Document(ctx, latest.l.document(segLatest), "")
	if err != nil || !found {
		return nil, err
	}
	a, err := readAnswer(latest, body)
	if err != nil {
		return nil, err
	}
	files, _, err := recipeFiles(ctx, u, location{ref: ref, rrev: a.revisions[0].Revision})
	return files, err
}

// recipeFiles fills a recipe revision's files through u.Document and names the stored paths of its recipe files, the manifest first,
// then conanfile.py and the archives, conan_sources.tgz among them (Q-CONAN-61); found is false where the upstream has no such revision.
// A metadata file is a document of its own the client asks for by name (R-CONAN-013), no file of a plan.
func recipeFiles(ctx context.Context, u discover.Upstream, l location) (out []string, found bool, err error) {
	d := document{kind: docFiles, l: l}
	body, found, err := u.Document(ctx, l.document(segFiles), "")
	if err != nil || !found {
		return nil, false, err
	}
	a, err := readAnswer(d, body)
	if err != nil {
		return nil, false, err
	}
	for _, f := range a.files {
		switch l.file = f; l.kind() {
		case fileManifest:
			out = slices.Insert(out, 0, l.stored(f)) // the revision's hash, which every other file is held to
		case fileNamed, fileArchive:
			out = append(out, l.stored(f))
		}
	}
	return out, true, nil
}
