package vsx

import (
	"cmp"
	"context"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/vsx/names"
	"github.com/guided-traffic/quader/internal/formats/vsx/platform"
	"github.com/guided-traffic/quader/internal/formats/vsx/rows"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
)

// Open VSX's documents and queries of an extension (R-VSX-010), as Theia, ovsx and a Quader whose upstream is this repository read them.
// Each one reads the extension through the engine first (its document and its pages within their metadata period), then its rows once,
// and names what the caller may read of it: the versions the delivery rules, the endpoint's view and the minimum release age keep (filter.go).
//
//	api/<ns>/<ext>[/<tp>][/<v>]   one version: the newest, the newest pre-release, or the one named
//	api/-/query, api/v2/-/query   the versions of one extension the parameters name, a page of them (Q-VSX-55)
//	api/version                   the version of Open VSX's API the repository answers as

// registryVersion is the release of Open VSX whose read API the repository answers as (R-VSX-010).
const registryVersion = "1.5.0"

// The bounds of a query's page: Open VSX's default size and the largest size it takes, and the most a page holds here (Q-VSX-58), which
// a larger size is cut to, as one page of the upstream's versions holds (pageSize).
const (
	querySize    = 100
	maxQuerySize = 1000
	queryPage    = pageSize
)

// handleVersion is GET api/version: the release of Open VSX whose API the repository answers as, which a client reads to know what it
// may ask, and the largest .vsix a repository that takes a publish stores (R-VSX-027).
func (f *Format) handleVersion(_ context.Context, rq *formats.Request, w http.ResponseWriter) error {
	a := struct {
		Version          string `json:"version"`
		MaxExtensionSize int64  `json:"maxExtensionSize,omitempty"`
	}{Version: registryVersion}
	if rq.RepoRef().Class == formats.Local {
		a.MaxExtensionSize = maxVSIXBytes
	}
	return writeJSON(rq, w, a)
}

// handleExtension is GET api/<ns>/<ext>[/<tp>][/<v>]: one version of the extension as Open VSX's ExtensionJson, rendered from the rows
// through the caller's view (R-VSX-010): of the platform named, of any where none is; the newest where no version or latest is named,
// the newest marked as a pre-release for pre-release, else the version named. allVersions and versionAlias are of the platform named.
// A version the delivery rules refuse is refused before the upstream is asked; one the view hides is not there.
func (f *Format) handleExtension(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	e, ok := extensionOf(rq.Params.Get(paramNS), rq.Params.Get(paramExt))
	if !ok {
		return notFound("extension " + short(rq.Params.Get(paramID)))
	}
	tp, want := rq.Params.Get(paramPlatform), rq.Params.Get(paramVersion)
	exact := ""
	if want != "" && want != aliasLatest && want != aliasPreRelease {
		exact = want
	}
	if err := rq.Host.Authorize(ctx, rq, formats.Target{
		Package: e.id(), Version: exact, Path: e.document(), Actions: []formats.Action{formats.ActionRead},
	}); err != nil {
		return err
	}
	if !served(rq) {
		return notFound("extension " + e.id())
	}
	if err := formats.Undelivered(rq, e.id(), exact, rules.KindDocument); err != nil {
		return err
	}
	if view := formats.DocumentView(rq); view != nil && !view.Package(e.id()) {
		return notFound("extension " + e.id())
	}
	st, err := portOf(rq.Host.FormatData(ID))
	if err != nil {
		return err
	}
	l, found, err := readListed(ctx, rq, st, e)
	if err != nil {
		return err
	}
	if !found {
		return notFound("extension " + e.id())
	}
	kept := keptVersions(rq, l)
	v, ok := pick(scope(kept, tp), want)
	if !ok {
		return notFound("version " + short(cmp.Or(want, aliasLatest)) + " of " + e.id())
	}
	r, err := newRESTRenderer(ctx, rq, st, l, []rows.Version{v})
	if err != nil {
		return err
	}
	return writeJSON(rq, w, r.object(l, kept, v, objectOptions{tp: tp, links: true, downloads: true}))
}

// pick is the version a path names among versions ordered newest first: the first for none and latest, the first marked as a
// pre-release for pre-release, the first of the version named otherwise (of several platforms, universal before the others).
func pick(vs []rows.Version, want string) (rows.Version, bool) {
	for _, v := range vs {
		switch want {
		case "", aliasLatest:
			return v, true
		case aliasPreRelease:
			if v.PreRelease {
				return v, true
			}
		default:
			if v.Version == want {
				return v, true
			}
		}
	}
	return rows.Version{}, false
}

// readListed reads an extension through a remote's engine, then its rows; found is false where the upstream has no such extension, or a
// local no live version of it.
func readListed(ctx context.Context, rq *formats.Request, st Store, e extension) (rows.Listed, bool, error) {
	if found, err := readExtension(ctx, rq, e); err != nil || !found {
		return rows.Listed{}, false, err
	}
	ls, err := st.Extensions(ctx, nil, rq.RepoRef().ID, []string{e.id()})
	if err != nil || len(ls) == 0 || rq.RepoRef().Class == formats.Local && len(ls[0].Versions) == 0 {
		return rows.Listed{}, false, err
	}
	return ls[0], true, nil
}

// keptVersions are the versions of an extension an answer may name, newest first: those the delivery rules and the endpoint's view list
// and the minimum release age keeps (versionFilter).
func keptVersions(rq *formats.Request, l rows.Listed) []rows.Version {
	view, aged := formats.DocumentView(rq), versionFilter(rq)
	var out []rows.Version
	for _, v := range newest(l.Versions) {
		if (view == nil || view.Version(l.Folded, v.Version)) && aged(v) {
			out = append(out, v)
		}
	}
	return out
}

// newRESTRenderer is the renderer of an answer that names the versions given of one extension, with the documents each may list.
func newRESTRenderer(ctx context.Context, rq *formats.Request, st Store, l rows.Listed, vs []rows.Version) (restRenderer, error) {
	docs, err := listedDocuments(ctx, rq, st, []selection{{Listed: l, versions: vs}}, listedKinds())
	return restRenderer{repo: rq.Host.Links(rq).Repository(), mapped: docs}, err
}

// The values of includeAllVersions in a query of v2: every version, the newest of each platform, or the newest of each platform with
// the links of every version (Open VSX's default).
const (
	allTrue  = "true"
	allFalse = "false"
	allLinks = "links"
)

// restQuery is a query of Open VSX's REST API as the repository answers it (Q-VSX-55): one extension, named by its ID or by its UUID,
// narrowed by a version, a platform and the namespace's UUID, and a page of what it names.
type restQuery struct {
	v2 bool
	// ext is the extension named by ID; byID is false where the query names it by uuid alone.
	ext  extension
	byID bool
	// uuid is the extension's UUID the query names, nsUUID its namespace's; "" for none.
	uuid, nsUUID string
	version      string
	tp           string
	// all is the includeAllVersions of the query: allTrue, allFalse or allLinks (v2); allTrue or allFalse (v1).
	all          string
	size, offset int
}

// invalidQuery is the 400 of a query's parameter Open VSX refuses, with Open VSX's sentence.
func invalidQuery(detail string) error { return errs.E(errs.Invalid, errs.CodeInvalid, detail) }

// parseRESTQuery reads the parameters of a query as Open VSX reads them: extensionId in place of namespaceName and extensionName,
// which it must not contradict; includeAllVersions of the API's version; a platform Open VSX knows; size and offset within its bounds.
// A query that names no extension is refused: a remote lists no namespace and no registry, it reads one extension at a time (Q-VSX-55).
func parseRESTQuery(q url.Values, v2 bool) (restQuery, error) {
	out := restQuery{v2: v2, version: q.Get("extensionVersion"), nsUUID: q.Get("namespaceUuid"), uuid: q.Get("extensionUuid")}
	if err := out.parseName(q.Get("extensionId"), q.Get("namespaceName"), q.Get("extensionName")); err != nil {
		return restQuery{}, err
	}
	if !out.byID && out.uuid == "" {
		return restQuery{}, invalidQuery("A query names one extension: extensionId, namespaceName with extensionName, or extensionUuid.")
	}
	if tp := q.Get("targetPlatform"); tp != "" {
		if _, err := platform.Parse(tp); err != nil {
			return restQuery{}, err
		}
		out.tp = tp
	}
	var err error
	if out.all, err = includeAll(q.Get("includeAllVersions"), v2); err != nil {
		return restQuery{}, err
	}
	if v2 && out.version != "" && out.all == allTrue {
		out.all = allLinks // Open VSX's default where a version is named
	}
	if out.size, err = bounded(q, "size", querySize, maxQuerySize); err != nil {
		return restQuery{}, err
	}
	out.size = min(out.size, queryPage)
	out.offset, err = bounded(q, "offset", 0, -1)
	return out, err
}

// parseName reads the extension a query names by ID: extensionId, or namespaceName with extensionName.
func (out *restQuery) parseName(id, ns, name string) error {
	if id != "" {
		parsed, err := names.ParseID(id)
		if err != nil {
			return invalidQuery("The 'extensionId' parameter must have the format 'namespace.extension'.")
		}
		if ns != "" && !strings.EqualFold(ns, parsed.Namespace) {
			return invalidQuery("Conflicting parameters 'extensionId' and 'namespaceName'")
		}
		if name != "" && !strings.EqualFold(name, parsed.Name) {
			return invalidQuery("Conflicting parameters 'extensionId' and 'extensionName'")
		}
		ns, name = parsed.Namespace, parsed.Name
	}
	if ns == "" || name == "" {
		return nil
	}
	e, ok := extensionOf(ns, name)
	if !ok {
		if err := names.ValidNamespace(ns); err != nil {
			return err
		}
		return names.ValidName(name)
	}
	out.ext, out.byID = e, true
	return nil
}

// includeAll reads includeAllVersions: of v2 true, false or links, links where absent; of v1 a boolean, false where absent.
func includeAll(s string, v2 bool) (string, error) {
	if v2 {
		switch s {
		case "":
			return allLinks, nil
		case allTrue, allFalse, allLinks:
			return s, nil
		}
		return "", invalidQuery("Invalid includeAllVersions value: " + short(s) + ".")
	}
	if s == "" {
		return allFalse, nil
	}
	b, err := strconv.ParseBool(s)
	if err != nil {
		return "", invalidQuery("includeAllVersions: parameter must be a boolean")
	}
	return strconv.FormatBool(b), nil
}

// bounded reads a parameter that is a number of at least 0 and at most most (none for -1), def where absent.
func bounded(q url.Values, name string, def, most int) (int, error) {
	s := q.Get(name)
	if s == "" {
		return def, nil
	}
	n, err := strconv.Atoi(s)
	switch {
	case err != nil:
		return 0, invalidQuery(name + ": parameter must be a number")
	case n < 0:
		return 0, invalidQuery(name + ": parameter must not be negative")
	case most >= 0 && n > most:
		return 0, invalidQuery(name + ": parameter must not exceed " + strconv.Itoa(most))
	}
	return n, nil
}

// handleQueryV1 is GET api/-/query: the versions of one extension as Open VSX's QueryResultJson, every object with allVersions.
func (f *Format) handleQueryV1(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	return f.answerQuery(ctx, rq, w, false)
}

// handleQueryV2 is GET api/v2/-/query: the versions of one extension, every object with its URL, allVersions where links is asked
// (Theia's resolve and its check of the verified mark).
func (f *Format) handleQueryV2(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	return f.answerQuery(ctx, rq, w, true)
}

// answerQuery answers a query (Q-VSX-55): the extension it names, where the caller may read it and the view lists it, read through
// the engine; its versions the parameters select, ordered as Open VSX orders them, a page of them. An extension the caller may not
// read, that the view hides, that the upstream does not have or whose UUID resolves to none is an empty page, as Open VSX answers a
// query that finds nothing; a package the delivery rules refuse whole is refused before the upstream is asked.
func (f *Format) answerQuery(ctx context.Context, rq *formats.Request, w http.ResponseWriter, v2 bool) error {
	q, err := parseRESTQuery(rq.URL.Query(), v2)
	if err != nil {
		return err
	}
	if !served(rq) {
		return notFound("extension of the query")
	}
	st, err := portOf(rq.Host.FormatData(ID))
	if err != nil {
		return err
	}
	empty := restPage[restObject]{Offset: q.offset, Extensions: []restObject{}}
	e, ok, err := f.queried(ctx, rq, st, q)
	if err != nil {
		return err
	}
	var l rows.Listed
	if ok {
		if l, ok, err = queriedRows(ctx, rq, st, e); err != nil {
			return err
		}
	}
	if !ok {
		return writeJSON(rq, w, empty)
	}
	kept := keptVersions(rq, l)
	selected := q.selected(kept)
	page := selected[min(q.offset, len(selected)):min(q.offset+q.size, len(selected))]
	r, err := newRESTRenderer(ctx, rq, st, l, page)
	if err != nil {
		return err
	}
	out := restPage[restObject]{Offset: q.offset, TotalSize: len(selected), Extensions: make([]restObject, 0, len(page))}
	for _, v := range page {
		out.Extensions = append(out.Extensions, r.object(l, kept, v, objectOptions{
			tp: q.tp, links: !v2 || q.all == allLinks, downloads: true, self: v2, ownPlatform: true,
		}))
	}
	return writeJSON(rq, w, out)
}

// queried is the extension a query names: by ID, or by UUID as the gallery resolves one (R-VSX-009), Quader's from the rows and every
// other through the upstream's stored answer; both named, they must name one extension. The namespace's UUID, where given, is Quader's
// UUID of the extension's namespace. ok is false for none.
func (f *Format) queried(ctx context.Context, rq *formats.Request, st Store, q restQuery) (extension, bool, error) {
	e := q.ext
	if q.uuid != "" {
		u, ok := canonicalUUID(q.uuid)
		if !ok {
			return extension{}, false, nil
		}
		byUUID, err := f.resolveUUIDs(ctx, rq, st, []string{u})
		if err != nil {
			return extension{}, false, err
		}
		found, ok := byUUID[u]
		if !ok || q.byID && found != q.ext {
			return extension{}, false, nil
		}
		e = found
	}
	if q.nsUUID != "" && !strings.EqualFold(q.nsUUID, names.PublisherUUID(e.ns)) {
		return extension{}, false, nil
	}
	return e, true, nil
}

// queriedRows reads the rows of the extension a query names, after its gates: the caller's right to read it (none is an empty page),
// the delivery rules' decision of the package (a refusal), the endpoint's view (hidden is an empty page).
func queriedRows(ctx context.Context, rq *formats.Request, st Store, e extension) (rows.Listed, bool, error) {
	allowed, err := rq.Host.PathsAllowed(ctx, rq, formats.ActionRead, []string{e.document()})
	if err != nil || len(allowed) == 0 || !allowed[0] {
		return rows.Listed{}, false, err
	}
	if err := formats.Undelivered(rq, e.id(), "", rules.KindDocument); err != nil {
		return rows.Listed{}, false, err
	}
	if view := formats.DocumentView(rq); view != nil && !view.Package(e.id()) {
		return rows.Listed{}, false, nil
	}
	return readListed(ctx, rq, st, e)
}

// selected are the versions a query selects among the kept ones, newest first, in Open VSX's order: of the version and the platform
// named; every one where all versions are asked; else the newest of each platform, universal first, then the platforms by name.
func (q restQuery) selected(kept []rows.Version) []rows.Version {
	var out []rows.Version
	for _, v := range scope(kept, q.tp) {
		if q.version == "" || v.Version == q.version {
			out = append(out, v)
		}
	}
	if q.all == allTrue {
		return out
	}
	out = firstPer(out, func(v rows.Version) string { return v.Platform })
	slices.SortStableFunc(out, func(a, b rows.Version) int {
		if c := cmp.Compare(boolKey(b.Platform == string(platform.Universal)), boolKey(a.Platform == string(platform.Universal))); c != 0 {
			return c
		}
		return strings.Compare(a.Platform, b.Platform)
	})
	return out
}
