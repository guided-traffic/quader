package maven

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/maven/pom"
	"github.com/guided-traffic/quader/internal/formats/maven2/layout"
	"github.com/guided-traffic/quader/internal/formats/maven2/version"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// What a version's download stores, ahead of a client or in a mirror pass (formats/maven.md R-MVN-015, Q-MVN-34; repositories-and-proxy.md
// R-REPO-051, R-REPO-065), and the mirror's discovery. The remote adapter implements discover.Lister, so that the catalog fact Mirror is
// true and a remote may run in mode mirror. The Maven 2 layout lists no folders and has no change feed, so a pass discovers by `names`
// alone: the groupId:artifactId the include patterns name literally, to which the engine adds the artifacts the repository holds.
//
//	names        ─▶ the include patterns without a wildcard that are groupId:artifactId the scope admits, sorted, Limit a page
//	plan         ─▶ <g>/<a>/maven-metadata.xml (u.Document) ─▶ the versions the repository takes, the bounds keep and the rules deliver,
//	                newest first ─▶ each version's files
//	version files ─▶ the POM (u.Artifact) ─▶ its packaging's main file; the .module where the POM says Gradle published one

var _ discover.Lister = remoteAdapter{}

// mirrorDefaultLimit is the page size of a request that names none.
const mirrorDefaultLimit = 1000

// gradleMetadataMarker is the comment Gradle writes into the POM of a publication with module metadata; Gradle reads the .module of
// such a version only, and so does a download of it.
const gradleMetadataMarker = "published-with-gradle-metadata"

// MirrorHosts is empty: every file is the upstream's, a redirected one is reached under the remote's extra hosts (R-REPO-062).
func (remoteAdapter) MirrorHosts(*url.URL) []string { return nil }

// MirrorMethods offers names alone: the layout lists no artifacts (R-MVN-015).
func (remoteAdapter) MirrorMethods(context.Context, discover.Upstream) ([]discover.Method, error) {
	return []discover.Method{discover.MethodNames}, nil
}

// MirrorReach is ReachNames: the mirror reads no list of packages.
func (remoteAdapter) MirrorReach() discover.Reach { return discover.ReachNames }

// mirrorCursor is the position of a pass: the names already returned.
type mirrorCursor struct {
	Skip int `json:"skip,omitempty"`
}

// MirrorNames returns the next page of the include's groupId:artifactId; any other method is unavailable.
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
		name, wildcard := discover.LiteralPrefix(pattern)
		if _, ok := documentPath(name); wildcard || !ok || slices.Contains(all, name) || rq.Scope.Admits == nil || !rq.Scope.Admits(name) {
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

// MirrorPlan reads the artifact's document through the remote and plans each version's files, newest first by R-MVN-004's order. A
// version is read only where the engine keeps it (the kind maven.versionPolicy takes, the delivery rules, the version bounds), since each
// costs its POM: the engine applies the bounds to the plan all the same. An artifact the upstream does not have, or a name that is no
// groupId:artifactId, is an empty plan. The document names no size: a plan has none.
func (a remoteAdapter) MirrorPlan(ctx context.Context, u discover.Upstream, name string) (discover.Plan, error) {
	plan := discover.Plan{Name: name}
	vs, found, err := a.catalogueVersions(ctx, u, name)
	if err != nil || !found {
		return plan, err
	}
	vs = slices.Clone(vs)
	slices.SortFunc(vs, func(x, y string) int { return version.Compare(y, x) })
	takes := memberSettings(u.Settings()).takes
	bounds := discover.BoundsOf(u)
	delivers := discover.DeliveredBy(u)
	kept := 0
	for _, v := range vs {
		if !takes(v) || !delivers(name, v) || bounds.LeavesOut(v, false) {
			continue
		}
		if bounds.MaxVersions > 0 && kept >= bounds.MaxVersions {
			break
		}
		kept++
		// What the version's POM and documents read is the version's download (R-OPS-049).
		vctx := discover.ForVersion(ctx, v)
		p, ok, err := a.pomPath(vctx, u, name, v)
		if err != nil {
			return discover.Plan{}, err
		}
		if !ok {
			continue
		}
		items, err := a.versionItems(vctx, u, v, p)
		if err != nil {
			return discover.Plan{}, err
		}
		plan.Items = append(plan.Items, items...)
	}
	return plan, nil
}

// ProbeContent implements [formats.RemoteAdapter]: the probe names the version's POM, which is the version (Q-MVN-24, R-REPO-065); its
// download stores the files the POM names besides it (Q-MVN-34).
func (a remoteAdapter) ProbeContent(ctx context.Context, u discover.Upstream, p formats.Probe) ([]discover.Item, error) {
	if len(p.Files) != 1 {
		return formats.ProbeFiles(p), nil
	}
	return a.versionItems(ctx, u, p.Version, p.Files[0].Path)
}

// versionItems is what a download of a version stores (Q-MVN-34): its POM at pomPath (the version's, or a snapshot version's newest
// build's), filled through u.Artifact, and once the POM reads, the main file its packaging names and Gradle's module metadata where the POM
// says Gradle published it, of the same build. A POM that is not there, too large, refused or unreadable plans itself alone: the engine's
// fill of it then counts what is wrong. A POM that could not be fetched now is the error of the plan, which is asked for again: with the
// POM alone the version would miss its main file. Signatures and the classified files (sources, javadoc) are fetched when a client asks for them.
func (a remoteAdapter) versionItems(ctx context.Context, u discover.Upstream, v, pomPath string) ([]discover.Item, error) {
	items := []discover.Item{{Version: v, Path: pomPath}}
	lp, ok := fileOf(pomPath)
	if !ok || lp.File.Extension != "pom" || lp.File.Classifier != "" {
		return items, nil
	}
	body, found, err := u.Artifact(ctx, pomPath, a.f.limits().Bound())
	switch {
	case ctx.Err() != nil:
		return nil, ctx.Err()
	case err != nil && !ofThePOM(err):
		return nil, err
	case err != nil || !found || body == nil:
		return items, nil //nolint:nilerr // the engine's fill of the POM meets the same answer and counts it per file
	}
	for _, p := range companions(lp.File, body, a.f) {
		items = append(items, discover.Item{Version: v, Path: p})
	}
	return items, nil
}

// ofThePOM reports whether the error of a POM's fill is an answer about that file, which its next fill meets again: a refusal of the
// engine or a gate, of the reader (but not one of its time, which a less busy replica may keep) or of the upstream for this path. Everything
// else, a wait for room or for the upstream, a pre-emption, a rate limit or a failure of the upstream, says nothing of the version.
func ofThePOM(err error) bool {
	if errors.Is(err, errs.ErrUpstreamMoved) {
		return true
	}
	if _, refused := untrusted.UnreadCode(err); refused {
		return !untrusted.IsTimeUp(err)
	}
	e, ok := errs.As(err)
	if !ok {
		return false
	}
	switch e.Code {
	case errs.CodeNotCachedOffline:
		return false // the repository is offline, whatever the file
	case errs.CodeVulnerabilityBlocked, errs.CodeVulnerabilityDataMissing, errs.CodePopulateNotPermitted,
		errs.CodeUpstreamIntegrityMismatch, errs.CodeUpstreamDigestMissing, errs.CodeUpstreamItemTooLarge, errs.CodeUpstreamAuthFailed,
		errs.CodeUpstreamUnexpectedStatus, errs.CodeUpstreamContentTypeBlocked:
		return true
	}
	return e.Kind == errs.NotFound || e.Kind == errs.Forbidden
}

// companions are the files of a build its POM names besides itself: the main file of its packaging (none for `pom`) and the `.module`
// where Gradle published one. A packaging that resolves to no path of the layout names none.
func companions(f layout.File, body []byte, fm *Format) []string {
	project, err := pom.Read(bytes.NewReader(body), fm.limits())
	if err != nil {
		return nil
	}
	packaging := project.Packaging
	if strings.Contains(packaging, "${") {
		if packaging, err = project.Resolve(packaging); err != nil {
			packaging = ""
		}
	}
	var out []string
	if ext, classifier, ok := mainFile(packaging); ok {
		out = append(out, sibling(f, ext, classifier)...)
	}
	if bytes.Contains(body, []byte(gradleMetadataMarker)) {
		out = append(out, sibling(f, "module", "")...)
	}
	return out
}

// sibling is the path of the build's file with the extension and classifier, none when it is no file of the layout.
func sibling(f layout.File, ext, classifier string) []string {
	f.Extension, f.Classifier = ext, classifier
	p := f.Path()
	if lp, ok := fileOf(p); !ok || lp.File.Package() != f.Package() || lp.File.Version != f.Version {
		return nil
	}
	return []string{p}
}

// mainFile is the extension and classifier of a packaging's main file, as Maven's artifact handlers and the common build extensions name
// it: `pom` has none; a packaging no handler names has its own name as the extension, as Maven's default handler gives it. "" is `jar`,
// Maven's default packaging.
func mainFile(packaging string) (ext, classifier string, ok bool) {
	switch packaging {
	case "pom":
		return "", "", false
	case "", "jar", "maven-plugin", "ejb", "bundle", "maven-archetype", "eclipse-plugin", "hk2-jar", "takari-jar":
		return "jar", "", true
	case "test-jar":
		return "jar", "tests", true
	case "ejb-client":
		return "jar", "client", true
	case "java-source":
		return "jar", "sources", true
	case "javadoc":
		return "jar", "javadoc", true
	}
	return packaging, "", true
}
