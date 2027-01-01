package nugetstub

import (
	"encoding/xml"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// The v2 face of the stub (nuget.md R-NUGET-045): the same corpus as a NuGet v2 feed below /api/v2/, as Chocolatey's community
// repository writes it. The service document lists the collection Packages; FindPackagesById answers the versions of an ID
// ascending, V2PageSize a page, with a next link by $skiptoken; an entry has no d:Id and names the ID in its title, its dependencies
// without a framework ("id:range:"), and the SHA-512 of its package, a wrong one under Mode.BadDigest. The package is at
// /api/v2/package/<ID>/<version> on the API host, which answers 302 to the .nupkg of the flat container on the content host, as
// the galleries answer it from their CDN. An ID the stub does not have is an empty feed, as the galleries answer it.

// Packages(Id='<id>',Version='<version>') answers the entry of one version as a document of its own, 404 for one the stub does not have.

// V2PageSize is the number of entries of a page of the v2 feed: Chocolatey's.
const V2PageSize = 40

// Kinds of the v2 face.
const (
	KindV2Service = "v2-service" // /api/v2/, the service document
	KindV2Feed    = "v2-feed"    // /api/v2/FindPackagesById()?id='<id>', a page of an ID's feed
	KindV2Entry   = "v2-entry"   // /api/v2/Packages(Id='<id>',Version='<version>'), the entry of one version
	KindV2Package = "v2-package" // /api/v2/package/<id>/<version>, the redirect to the .nupkg
	KindV2Search  = "v2-search"  // /api/v2/Search(), a page of a search
)

const v2Path = "/api/v2"

// parseV2 classifies a path below /api/v2. The ID of a feed page is in the query, which ServeHTTP reads (v2QueryID).
func parseV2(rest string) route {
	switch rest {
	case "", "/":
		return route{kind: KindV2Service}
	case "/FindPackagesById()", "/FindPackagesById%28%29", "/FindPackagesById":
		return route{kind: KindV2Feed}
	case "/Search()", "/Search%28%29", "/Search":
		return route{kind: KindV2Search}
	}
	if m := v2Key.FindStringSubmatch(rest); m != nil {
		return route{kind: KindV2Entry, id: strings.ToLower(m[1]), version: m[2]}
	}
	if pkg, ok := strings.CutPrefix(rest, "/package/"); ok {
		if s, ok := split(pkg); ok && len(s) == 2 {
			return route{kind: KindV2Package, id: s[0], version: s[1]}
		}
	}
	return route{kind: KindOther}
}

// v2Key is the path of the entry of one version.
var v2Key = regexp.MustCompile(`^/Packages\(Id='([^'/]+)',Version='([^'/]+)'\)$`)

// v2Quoted reads an OData string literal of a query parameter: 'x' with a doubled quote inside.
func v2Quoted(s string) string {
	s = strings.TrimSpace(s)
	if len(s) < 2 || s[0] != '\'' || s[len(s)-1] != '\'' {
		return ""
	}
	return strings.ReplaceAll(s[1:len(s)-1], "''", "'")
}

// v2QueryID is the lowercase ID a feed request names.
func v2QueryID(q url.Values) string { return strings.ToLower(v2Quoted(q.Get("id"))) }

// v2After is the version a $skiptoken names: '<version>','<id>', the last entry of the page before.
func v2After(q url.Values) string {
	ver, _, _ := strings.Cut(q.Get("$skiptoken"), ",")
	return v2Quoted(ver)
}

func (s *Server) serveV2(w http.ResponseWriter, r *http.Request, rt route, m Mode, b bases) {
	root := b.api + v2Path + "/"
	switch rt.kind {
	case KindV2Service:
		writeXML(w, "application/xml;charset=utf-8", `<?xml version="1.0" encoding="utf-8" standalone="yes"?>`+
			`<service xml:base="`+esc(root)+`" xmlns:atom="http://www.w3.org/2005/Atom" xmlns:app="http://www.w3.org/2007/app" xmlns="http://www.w3.org/2007/app">`+
			`<workspace><atom:title>Default</atom:title><collection href="Packages"><atom:title>Packages</atom:title></collection></workspace></service>`)
	case KindV2Feed:
		writeXML(w, "application/atom+xml;type=feed;charset=utf-8", s.v2FeedDoc(root, rt.id, v2After(r.URL.Query()), m.has(m.BadDigest, rt.id)))
	case KindV2Entry:
		p, _, ok := s.view(rt.id)
		i := -1
		if ok {
			i = p.find(rt.version)
		}
		if i < 0 {
			writeError(w, http.StatusNotFound, "Resource not found for the segment 'Packages'.")
			return
		}
		writeXML(w, "application/atom+xml;type=entry;charset=utf-8", `<?xml version="1.0" encoding="utf-8" standalone="yes"?>`+
			strings.Replace(s.v2Entry(root, p, p.Versions[i], m.has(m.BadDigest, rt.id)), "<entry>", `<entry xml:base="`+esc(root)+`"`+
				` xmlns:d="http://schemas.microsoft.com/ado/2007/08/dataservices" xmlns:m="http://schemas.microsoft.com/ado/2007/08/dataservices/metadata"`+
				` xmlns="http://www.w3.org/2005/Atom">`, 1))
	case KindV2Search:
		writeXML(w, "application/atom+xml;type=feed;charset=utf-8", s.v2SearchDoc(root, r.URL.Query()))
	case KindV2Package:
		s.mu.Lock()
		base, ok := s.baseLocked(rt.id)
		s.mu.Unlock()
		if !ok || base.find(rt.version) < 0 {
			writeError(w, http.StatusNotFound, "Not found")
			return
		}
		http.Redirect(w, r, nupkgURL(b, base, rt.version), http.StatusFound) //nolint:gosec // G710: the stub's own content host and a version of its corpus
	default:
		writeError(w, http.StatusNotFound, "not found")
	}
}

// v2FeedDoc is the page of the feed of an ID that starts after the version after ("" for the first page).
func (s *Server) v2FeedDoc(root, id, after string, badDigest bool) string {
	var out strings.Builder
	out.WriteString(`<?xml version="1.0" encoding="utf-8" standalone="yes"?><feed xml:base="` + esc(root) + `"` +
		` xmlns:d="http://schemas.microsoft.com/ado/2007/08/dataservices" xmlns:m="http://schemas.microsoft.com/ado/2007/08/dataservices/metadata"` +
		` xmlns="http://www.w3.org/2005/Atom"><title type="text">FindPackagesById</title><id>` + esc(root) + `FindPackagesById</id>` +
		`<updated>` + epoch.UTC().Format(time.RFC3339) + `</updated><link rel="self" title="FindPackagesById" href="FindPackagesById"/>`)
	p, _, ok := s.view(id)
	if ok {
		start := 0
		if after != "" {
			start = len(p.Versions)
			if i := p.find(after); i >= 0 {
				start = i + 1
			}
		}
		end := min(start+V2PageSize, len(p.Versions))
		for _, v := range p.Versions[start:end] {
			out.WriteString(s.v2Entry(root, p, v, badDigest))
		}
		if end < len(p.Versions) {
			last := p.Versions[end-1].Version
			next := root + "FindPackagesById?id='" + url.QueryEscape(p.ID) + "'&$skiptoken='" + last + "','" + url.QueryEscape(p.ID) + "'"
			out.WriteString(`<link rel="next" href="` + esc(next) + `"/>`)
		}
	}
	out.WriteString(`</feed>`)
	return out.String()
}

// v2TagCondition is a condition of a Search() $filter on the tags, as PSResourceGet's Find-PSResource -Tag sends it:
// substringof('<tag>', Tags) eq true. The stub reads no other part of a $filter.
var v2TagCondition = regexp.MustCompile(`substringof\('([^']*)',\s*Tags\)`)

// v2HasTags reports whether the tags of p hold every tag the $filter asks for. A module's only tag is PSModule; a package has none.
func v2HasTags(p *Package, filter string) bool {
	tags := ""
	if p.Module {
		tags = " psmodule "
	}
	for _, m := range v2TagCondition.FindAllStringSubmatch(filter, -1) {
		if !strings.Contains(tags, strings.ToLower(m[1])) {
			return false
		}
	}
	return true
}

// v2IDs lists the corpus's IDs in their order, then the IDs only a publish added, sorted.
func (s *Server) v2IDs() []string {
	ids := s.cfg.Corpus.IDs()
	s.mu.Lock()
	var added []string
	for k := range s.overlay {
		if _, ok := s.cfg.Corpus.Get(k); !ok {
			added = append(added, k)
		}
	}
	s.mu.Unlock()
	sort.Strings(added)
	return append(ids, added...)
}

// v2SearchDoc is a page of Search(): the newest version of every package that matches the searchTerm and the tags of the $filter,
// from $skip on.
func (s *Server) v2SearchDoc(root string, q url.Values) string {
	term := strings.ToLower(strings.TrimSpace(v2Quoted(q.Get("searchTerm"))))
	filter := q.Get("$filter")
	skip, _ := strconv.Atoi(q.Get("$skip"))
	top, err := strconv.Atoi(q.Get("$top"))
	if err != nil || top < 0 {
		top = V2PageSize
	}
	skip, top = max(skip, 0), min(top, V2PageSize)
	var found []*Package
	for _, k := range s.v2IDs() {
		if p, _, ok := s.view(k); ok && len(p.Versions) > 0 && matchesQuery(p, term, false) && v2HasTags(p, filter) {
			found = append(found, p)
		}
	}
	var out strings.Builder
	out.WriteString(`<?xml version="1.0" encoding="utf-8" standalone="yes"?><feed xml:base="` + esc(root) + `"` +
		` xmlns:d="http://schemas.microsoft.com/ado/2007/08/dataservices" xmlns:m="http://schemas.microsoft.com/ado/2007/08/dataservices/metadata"` +
		` xmlns="http://www.w3.org/2005/Atom"><title type="text">Search</title><id>` + esc(root) + `Search</id>` +
		`<updated>` + epoch.UTC().Format(time.RFC3339) + `</updated><link rel="self" title="Search" href="Search"/>`)
	if q.Get("$inlinecount") == "allpages" {
		out.WriteString(`<m:count>` + strconv.Itoa(len(found)) + `</m:count>`)
	}
	start := min(skip, len(found))
	end := min(start+top, len(found))
	for _, p := range found[start:end] {
		out.WriteString(s.v2Entry(root, p, p.Versions[len(p.Versions)-1], false))
	}
	if end > start && end < len(found) {
		next := root + "Search?searchTerm='" + url.QueryEscape(term) + "'&$skip=" + strconv.Itoa(end)
		if filter != "" {
			next += "&$filter=" + url.QueryEscape(filter)
		}
		out.WriteString(`<link rel="next" href="` + esc(next) + `"/>`)
	}
	out.WriteString(`</feed>`)
	return out.String()
}

func (s *Server) v2Entry(root string, p *Package, v Version, badDigest bool) string {
	built := s.build(p, v)
	hash := built.hash
	if badDigest {
		hash = PackageHash(append(append([]byte(nil), built.nupkg...), 0))
	}
	published := v.Published.UTC()
	if !v.Listed {
		published = time.Date(1900, 1, 1, 0, 0, 0, 0, time.UTC) // how a v2 feed marks an unlisted version
	}
	tags := ""
	if p.Module {
		tags = `<d:Tags>PSModule</d:Tags>`
	}
	deps := make([]string, 0, len(v.Dependencies))
	for _, d := range v.Dependencies {
		deps = append(deps, d.ID+":"+d.Range+":")
	}
	return `<entry><id>` + esc(root+"Packages(Id='"+p.ID+"',Version='"+v.Version+"')") + `</id>` +
		`<title type="text">` + esc(p.ID) + `</title><updated>` + published.Format(time.RFC3339) + `</updated>` +
		`<content type="application/zip" src="` + esc(root+"package/"+p.ID+"/"+v.Version) + `"/>` +
		`<m:properties><d:Version>` + esc(v.Version) + `</d:Version><d:NormalizedVersion>` + esc(v.Version) + `</d:NormalizedVersion>` +
		`<d:Description>` + esc(p.Description) + `</d:Description><d:Authors>Contoso</d:Authors>` + tags +
		`<d:Dependencies>` + esc(strings.Join(deps, "|")) + `</d:Dependencies>` +
		`<d:Published m:type="Edm.DateTime">` + published.Format("2006-01-02T15:04:05.000") + `</d:Published>` +
		`<d:PackageHash>` + hash + `</d:PackageHash><d:PackageHashAlgorithm>SHA512</d:PackageHashAlgorithm>` +
		`<d:Language m:null="true"></d:Language></m:properties></entry>`
}

func esc(s string) string {
	var b strings.Builder
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}

func writeXML(w http.ResponseWriter, contentType, body string) {
	w.Header().Set("Content-Type", contentType)
	_, _ = w.Write([]byte(body)) //nolint:gosec // G705: a document generated from the test corpus; the Host header only picks the addresses in it
}

// V2Feeds is the number of requests for the pages of the v2 feed of an ID.
func (c Counts) V2Feeds(id string) int {
	id = strings.ToLower(id)
	return c.sum(func(e Entry) bool { return e.Kind == KindV2Feed && e.ID == id })
}

// V2Entries is the number of requests for the v2 entry of one version of an ID, of every version.
func (c Counts) V2Entries(id string) int {
	id = strings.ToLower(id)
	return c.sum(func(e Entry) bool { return e.Kind == KindV2Entry && e.ID == id })
}

// V2Searches is the number of requests for a page of the v2 feed's Search().
func (c Counts) V2Searches() int { return c.sum(func(e Entry) bool { return e.Kind == KindV2Search }) }

// V2Packages is the number of requests for the v2 address of a package, of every version.
func (c Counts) V2Packages(id string) int {
	id = strings.ToLower(id)
	return c.sum(func(e Entry) bool { return e.Kind == KindV2Package && e.ID == id })
}
