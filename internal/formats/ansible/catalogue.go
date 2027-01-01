package ansible

import (
	"context"
	"encoding/json"
	"net/url"
	"sort"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/ansible/collection"
	"github.com/guided-traffic/quader/internal/formats/ansible/galaxydoc"
	"github.com/guided-traffic/quader/internal/formats/ansible/version"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/upstreamurl"
	"github.com/guided-traffic/quader/internal/workmem"
)

// The upstream catalogue of an Ansible Galaxy remote (remote-curation.md R-CUR-007, formats/ansible.md R-ANS-047): the keyword search of
// pulp_ansible and Galaxy NG (`v3/plugin/ansible/search/collection-versions/`), the namespaces of the v3 API and a namespace's collections
// from the collection index the mirror reads with a namespace filter, and a collection's version list read as R-ANS-017 reads it. Every
// request goes through the upstream the catalogue lends, which stores nothing.

var _ formats.Catalogue = remoteAdapter{}

// noGalaxySearch is the reason of a Galaxy that does not answer the keyword search.
const noGalaxySearch = "This Galaxy does not answer the keyword search; list a namespace or look a collection up by its exact name."

// CatalogueCaps implements [discover.Catalogue]: the keyword search until the upstream says it has none, the namespaces as the level.
func (remoteAdapter) CatalogueCaps(context.Context, discover.Upstream) (discover.CatalogueCaps, error) {
	return discover.CatalogueCaps{
		Search: discover.SearchUpstream, SearchHint: discover.SearchHintGalaxy,
		Levels: []string{"namespace"}, Sizes: "perVersion",
		// The guide stands where a Galaxy without the keyword search has none (R-CUR-029).
		Guide: discover.NameGuideGalaxy,
	}, nil
}

// apiURL is an address below the repository's API root and the v3 prefix its root document names, ending in "/".
func apiURL(ctx context.Context, u discover.Upstream, q url.Values, segs ...string) (*url.URL, error) {
	d, err := mirrorDiscovery(ctx, u)
	if err != nil {
		return nil, err
	}
	return galaxyURL(u.Base(), d.v3, q.Encode(), true, segs...)
}

// galaxyPage is the frame of a v3 list answer.
type galaxyPage struct {
	Meta struct {
		Count int `json:"count"`
	} `json:"meta"`
	Data json.RawMessage `json:"data"`
}

// getPage reads a v3 list answer; found is false for a 404.
func getPage(ctx context.Context, u discover.Upstream, target *url.URL, what string) (galaxyPage, bool, error) {
	resp, err := u.Get(ctx, target, "application/json", maxIndexBytes)
	if err != nil {
		return galaxyPage{}, false, err
	}
	switch {
	case resp.Status == 404:
		return galaxyPage{}, false, nil
	case resp.Status != 200:
		return galaxyPage{}, false, errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The Galaxy answered "+strconv.Itoa(resp.Status)+" for "+what+".")
	}
	var p galaxyPage
	if err := galaxydoc.DecodeUpTo(resp.Body, maxIndexBytes, what, &p); err != nil {
		return galaxyPage{}, false, err
	}
	if p.Meta.Count < 0 {
		return galaxyPage{}, false, invalidDocument(what, "it is not a page of the v3 API")
	}
	return p, true, nil
}

func pageLimit(limit, bound int) int {
	if limit <= 0 || limit > bound {
		return bound
	}
	return limit
}

// foundVersion is a collection's version of the keyword search, the members the catalogue reads.
type foundVersion struct {
	CollectionVersion struct {
		Namespace   string     `json:"namespace"`
		Name        string     `json:"name"`
		Version     string     `json:"version"`
		Description string     `json:"description"`
		Tags        []namedTag `json:"tags"`
	} `json:"collection_version"`
	IsDeprecated bool  `json:"is_deprecated"`
	IsSigned     *bool `json:"is_signed"`
}

// Search implements [discover.Catalogue]: one page of the keyword search over the highest version of each collection.
func (remoteAdapter) Search(ctx context.Context, u discover.Upstream, q discover.SearchQuery) (discover.SearchPage, error) {
	limit := pageLimit(q.Limit, discover.MaxSearchHits)
	offset := discover.Offset(q.Cursor)
	target, err := apiURL(ctx, u, url.Values{
		"keywords": {strings.TrimSpace(q.Text)}, "is_highest": {"true"}, "limit": {strconv.Itoa(limit)}, "offset": {strconv.Itoa(offset)},
	}, "plugin", "ansible", "search", "collection-versions")
	if err != nil {
		return discover.SearchPage{}, err
	}
	p, found, err := getPage(ctx, u, target, "its keyword search")
	if err != nil {
		return discover.SearchPage{}, err
	}
	if !found {
		return discover.SearchPage{}, &discover.UnavailableError{Reason: noGalaxySearch, Hint: discover.SearchHintGalaxyNoSearch}
	}
	m := workmem.NewMeter(ctx, untrusted.ListingStep)
	defer m.Release()
	rows, _, err := untrusted.ReadListing[foundVersion](p.Data, untrusted.Listing{
		First: limit, Unusable: invalidDocument("its keyword search", "the data is not a list of collection versions"),
	}, m)
	if err != nil {
		return discover.SearchPage{}, err
	}
	out := discover.SearchPage{Total: p.Meta.Count}
	for _, r := range rows {
		name, ok := fullName(r.CollectionVersion.Namespace, r.CollectionVersion.Name)
		if !ok {
			continue
		}
		h := discover.Hit{Name: name, Description: r.CollectionVersion.Description, Latest: r.CollectionVersion.Version}
		// The search answer's tags and signed state, which a hit shows (R-ANS-047, Q-ANS-129); it carries no download count.
		h.Keywords, h.Signed = tagNames(r.CollectionVersion.Tags), r.IsSigned
		if r.IsDeprecated {
			h.Flags = append(h.Flags, "deprecated")
		}
		out.Hits = append(out.Hits, h)
	}
	next := offset + len(rows)
	if len(rows) == 0 || next >= p.Meta.Count {
		out.Done = true
	} else {
		out.Cursor = discover.OffsetCursor(next)
	}
	return out, nil
}

// namedTag is a tag as the Galaxy's search and version documents write it: {"name": "docker"}.
type namedTag struct {
	Name string `json:"name"`
}

// tagNames are the names of the tags, in their order; nil for none.
func tagNames(in []namedTag) []string {
	var out []string
	for _, t := range in {
		if t.Name != "" {
			out = append(out, t.Name)
		}
	}
	return out
}

// fullName is "<namespace>.<name>" when both are names of the format.
func fullName(ns, name string) (string, bool) {
	full := strings.ToLower(ns) + "." + strings.ToLower(name)
	if _, _, ok := collection.SplitName(full); !ok {
		return "", false
	}
	return full, true
}

// namespaceChar is a character a Galaxy namespace holds: lowercase letters, digits and underscores (collection.ValidPart, the rule
// ansible-galaxy and the Galaxy apply to a collection's namespace).
func namespaceChar(r rune) bool { return r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '_' }

// namespaceAccount is the namespace's own document, `v3/namespaces/{name}/`: 200 for a namespace the Galaxy has, 404 for one it does
// not (recorded on 2026-11-24, testdata/catalogue/README.md). The collection index answers an unknown namespace with an empty page.
func namespaceAccount(ctx context.Context, u discover.Upstream, ns string) (*url.URL, error) {
	return apiURL(ctx, u, nil, "namespaces", ns)
}

// namespaceKnown is the page of a namespace whose first page lists nothing: unknown when its document answers 404 (Q-CUR-165). The
// document's address is the listing's, beside its collections/, so the root document is not read again.
func namespaceKnown(ctx context.Context, u discover.Upstream, listing *url.URL, ns string) (discover.LevelPage, error) {
	parent := *listing
	parent.Path, parent.RawPath = strings.TrimSuffix(listing.Path, "collections/"), strings.TrimSuffix(listing.EscapedPath(), "collections/")
	account, err := upstreamurl.Dir(&parent, "namespaces", ns)
	if err != nil {
		return discover.LevelPage{}, err
	}
	return discover.EmptyOrUnknown(ctx, u, account)
}

// namespaceByRule is the page of a namespace whose name holds a character no Galaxy namespace holds: unknown, asked for nothing, with
// the name made to keep the rule as the suggestion when the Galaxy has it (one request, Q-CUR-165). A hyphen becomes an underscore,
// as a GitHub organisation's name becomes a namespace (netbox-community, netbox_community); every other such character is dropped.
func namespaceByRule(ctx context.Context, u discover.Upstream, ns, bad string) (discover.LevelPage, error) {
	unknown := &discover.UnknownLevel{Rule: discover.NameRuleLowercaseDigitsUnderscore, Forbidden: bad}
	s := strings.Map(func(r rune) rune {
		switch {
		case r == '-':
			return '_'
		case namespaceChar(r):
			return r
		}
		return -1
	}, ns)
	if collection.ValidPart(s) {
		account, err := namespaceAccount(ctx, u, s)
		if err != nil {
			return discover.LevelPage{}, err
		}
		exists, _, err := discover.Exists(ctx, u, account)
		if err != nil {
			return discover.LevelPage{}, err
		}
		if exists {
			unknown.Suggestion = s
		}
	}
	return discover.LevelPage{Done: true, Unknown: unknown}, nil
}

// Children implements [discover.Catalogue]: the root lists the Galaxy's namespaces (`v3/namespaces/`), a namespace its collections from
// the collection index with the filter namespace.
func (remoteAdapter) Children(ctx context.Context, u discover.Upstream, rq discover.LevelRequest) (discover.LevelPage, error) {
	limit := pageLimit(rq.Limit, indexPageSize)
	offset := discover.Offset(rq.Cursor)
	q := url.Values{"limit": {strconv.Itoa(limit)}, "offset": {strconv.Itoa(offset)}}
	var target *url.URL
	var err error
	switch len(rq.Level.Path) {
	case 0:
		target, err = apiURL(ctx, u, q, "namespaces")
	case 1:
		ns := strings.ToLower(rq.Level.Path[0])
		if bad := discover.Forbidden(ns, namespaceChar); bad != "" {
			return namespaceByRule(ctx, u, ns, bad)
		}
		q.Set("namespace", ns)
		target, err = apiURL(ctx, u, q, "collections")
	default:
		return discover.LevelPage{}, errs.RefusedField(errs.InvalidValue("level", errs.ReasonUnknown, "A level of a Galaxy is one namespace."))
	}
	if err != nil {
		return discover.LevelPage{}, err
	}
	p, found, err := getPage(ctx, u, target, "a listing")
	if err != nil {
		return discover.LevelPage{}, err
	}
	if !found {
		return discover.LevelPage{}, errs.E(errs.NotFound, errs.CodeCatalogueNotFound, "The Galaxy does not have this level.")
	}
	var rows []struct {
		Namespace   string `json:"namespace"`
		Name        string `json:"name"`
		Deprecated  bool   `json:"deprecated"`
		Description string `json:"description"`
		Highest     *struct {
			Version string `json:"version"`
		} `json:"highest_version"`
		Downloads *int64 `json:"download_count"`
	}
	if err := json.Unmarshal(p.Data, &rows); err != nil {
		return discover.LevelPage{}, invalidDocument("a listing", "the data is not a list")
	}
	if len(rq.Level.Path) == 1 && offset == 0 && p.Meta.Count == 0 && len(rows) == 0 {
		return namespaceKnown(ctx, u, target, strings.ToLower(rq.Level.Path[0]))
	}
	out := discover.LevelPage{Total: p.Meta.Count}
	for _, r := range rows {
		if len(rq.Level.Path) == 0 {
			if ns := strings.ToLower(r.Name); collection.ValidPart(ns) {
				out.Levels = append(out.Levels, ns)
			}
			continue
		}
		name, ok := fullName(r.Namespace, r.Name)
		if !ok {
			continue
		}
		h := discover.Hit{Name: name, Description: r.Description}
		// The collection index carries the upstream's download count of each collection (R-ANS-047, Q-ANS-129).
		h.Downloads = nonNegative(r.Downloads)
		if r.Highest != nil {
			h.Latest = r.Highest.Version
		}
		if r.Deprecated {
			h.Flags = append(h.Flags, "deprecated")
		}
		out.Packages = append(out.Packages, h)
	}
	next := offset + len(rows)
	if len(rows) == 0 || next >= p.Meta.Count {
		out.Done = true
	} else {
		out.Cursor = discover.OffsetCursor(next)
	}
	return out, nil
}

// Package implements [discover.Catalogue]: the collection's version list read page by page as R-ANS-017 reads it (from the store when the
// remote holds it), newest first by SemVer precedence, with the time and the required Ansible of each; the collection document's
// deprecated marks every version.
func (remoteAdapter) Package(ctx context.Context, u discover.Upstream, name string, rq discover.VersionsRequest) (discover.PackageInfo, error) {
	if id := roleIDOf(name); id != "" {
		// A role, by the name the rules see (R-ANS-056), named as a person knows it (Q-ANS-169).
		info, err := rolePackageInfo(ctx, u, id, rq)
		if err != nil || !info.Found {
			return info, err
		}
		info.DisplayName, info.Description, err = roleByID(ctx, u, id)
		return info, err
	}
	full := strings.ToLower(strings.TrimSpace(name))
	ns, n, ok := collection.SplitName(full)
	var entries []galaxydoc.VersionEntry
	found := false
	if ok {
		var err error
		if entries, found, err = catalogueVersions(ctx, u, ns, n); err != nil {
			return discover.PackageInfo{}, err
		}
	}
	if len(entries) == 0 {
		// A role is named <owner>.<name> as a collection is, and Galaxy answers the list of a collection it does not have empty: a name
		// of no collection's versions is looked up as a role (Q-CUR-293).
		if info, isRole, err := roleByName(ctx, u, full, rq); err != nil || isRole {
			return info, err
		}
	}
	if !found {
		return discover.PackageInfo{}, nil
	}
	deprecated := false
	var pop discover.Popularity
	var about discover.About
	if doc, ok, err := u.Document(ctx, CollectionDocumentPath(ns, n), documentVariant); err != nil {
		return discover.PackageInfo{}, err
	} else if ok {
		var c struct {
			Deprecated bool   `json:"deprecated"`
			Downloads  *int64 `json:"download_count"`
			Highest    *struct {
				Version string `json:"version"`
			} `json:"highest_version"`
		}
		// A collection document that does not read marks nothing.
		if err := galaxydoc.Crossed(galaxydoc.Decode(doc, "a collection document", &c)); err != nil {
			return discover.PackageInfo{}, err
		}
		deprecated, pop.Downloads = c.Deprecated, nonNegative(c.Downloads)
		if c.Highest != nil {
			if pop.Keywords, pop.Signed, about, err = highestFacts(ctx, u, ns, n, c.Highest.Version); err != nil {
				return discover.PackageInfo{}, err
			}
		}
	}
	type pv struct {
		v version.Semver
		f discover.VersionFacts
	}
	var vs []pv
	for _, e := range entries {
		sv, err := version.Parse(e.Version)
		if err != nil {
			continue
		}
		f := discover.VersionFacts{Version: e.Version, Published: e.CreatedAt.UTC()}
		if e.RequiresAnsible != "" {
			f.Platforms = []string{"ansible " + e.RequiresAnsible}
		}
		if deprecated {
			f.Flags = append(f.Flags, "deprecated")
		}
		vs = append(vs, pv{sv, f})
	}
	sort.SliceStable(vs, func(i, j int) bool { return version.Compare(vs[i].v, vs[j].v) > 0 })
	all := make([]discover.VersionFacts, 0, len(vs))
	for _, p := range vs {
		all = append(all, p.f)
	}
	if deprecated && about.Version != "" {
		// The Galaxy deprecates a whole collection and gives no message: the facts say it of the highest version (R-CUR-028).
		about.Deprecation = &discover.Deprecation{}
	}
	info := discover.PackageInfo{Found: true, Name: ns + "." + n, Popularity: pop, About: about}
	info.Versions, info.Total, info.Cursor, info.Done = discover.PageVersions(all, rq)
	return info, nil
}

// catalogueVersions reads the version list of a collection page by page, as mirrorVersions does, with what each entry tells; found is
// false when the upstream has no such collection.
func catalogueVersions(ctx context.Context, u discover.Upstream, ns, name string) (list []galaxydoc.VersionEntry, found bool, err error) {
	path := VersionsDocumentPath(ns, name)
	first, found, err := u.Document(ctx, path, offsetVariant(0))
	if err != nil || !found {
		return nil, false, err
	}
	head, err := parsePage(first)
	if err != nil {
		return nil, false, err
	}
	list = append(list, head.entries...)
	size := upstreamListLimit
	if head.count > len(head.entries) && len(head.entries) > 0 {
		size = len(head.entries)
	}
	for start := size; start < head.count; start += size {
		doc, ok, err := u.Document(ctx, path, offsetVariant(start))
		if err != nil {
			return nil, false, err
		}
		if !ok {
			break
		}
		p, err := parsePage(doc)
		if err != nil {
			return nil, false, err
		}
		list = append(list, p.entries...)
	}
	return list, true, nil
}

// nonNegative is a count the upstream sent, nil for none or a negative one.
func nonNegative(n *int64) *int64 {
	if n == nil || *n < 0 {
		return nil
	}
	return n
}

// highestFacts reads the tags, the signed state and the facts (licence, links, dependencies; R-CUR-028) of a collection's highest version
// from its version document (R-ANS-047, Q-ANS-129):
// one request through the upstream the catalogue lends, from the repository's stored copy when it holds one. The tags are the
// document's metadata.tags, the signed state whether its signatures list holds one; a version the upstream does not have, or a document
// that does not read, tells nothing.
func highestFacts(ctx context.Context, u discover.Upstream, ns, name, ver string) ([]string, *bool, discover.About, error) {
	if !isVersion(ver) {
		return nil, nil, discover.About{}, nil
	}
	doc, ok, err := u.Document(ctx, VersionDocumentPath(ns, name, ver), documentVariant)
	if err != nil || !ok {
		return nil, nil, discover.About{}, err
	}
	var d struct {
		Metadata struct {
			Tags []string `json:"tags"`
		} `json:"metadata"`
		Signatures *[]json.RawMessage `json:"signatures"`
	}
	if err := galaxydoc.Decode(doc, "a version document", &d); err != nil {
		return nil, nil, discover.About{}, galaxydoc.Crossed(err)
	}
	var signed *bool
	if d.Signatures != nil {
		v := len(*d.Signatures) > 0
		signed = &v
	}
	return d.Metadata.Tags, signed, aboutOfVersion(doc, ver), nil
}

// isVersion reports whether the text is a version of the format: a highest version the Galaxy names that is none is not asked for.
func isVersion(v string) bool {
	_, err := version.Parse(v)
	return err == nil
}
