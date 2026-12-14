package providerdocs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/guided-traffic/quader/internal/formats/terraform/rows"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// The documentation a remote fetches from its upstream registry (formats/terraform.md R-TF-024). Only the OpenTofu Registry's is read:
// registry.terraform.io's terms forbid crawling the registry and storing a significant portion of its content (Q-TF-94). The OpenTofu
// Registry serves its documentation as static files of api.opentofu.org, one index per provider version and one Markdown file per page
// (Q-TF-96):
//
//	GET https://api.opentofu.org/registry/docs/providers/<ns>/<type>/v<version>/index.json    the index, the licence of the source
//	GET …/v<version>/index.md                                                                 the overview
//	GET …/v<version>/<resources|datasources|functions|guides>/<name>.md                       one page each
//
// A version whose source has no OSI-approved licence (incompatible_license) is withheld, and nothing of it is fetched (Q-TF-95).

// The bounds of a fetch, besides MaxPages and MaxPageBytes (Q-TF-79). The index of hashicorp/aws 6.75.0 is 793,405 bytes (2026-12-11).
const (
	// MaxIndexBytes bounds the upstream's index of a version.
	MaxIndexBytes = 8 << 20
	// MaxFetchedPageBytes bounds one page as the upstream serves it, front matter included; its Markdown is cut at MaxPageBytes.
	MaxFetchedPageBytes = 2 << 20
	// maxLicenseBytes and maxLicenseURLBytes are the bounds of the stored licence (migration 00273).
	maxLicenseBytes    = 256
	maxLicenseURLBytes = 2048
)

// openTofuRegistry is the host of the OpenTofu Registry's provider protocol, the address a remote of the preset names.
const openTofuRegistry = "registry.opentofu.org"

// openTofuDocs is the base of the OpenTofu Registry's documentation of providers.
var openTofuDocs = url.URL{Scheme: "https", Host: "api.opentofu.org", Path: "/registry/docs/providers/"}

// Source is the documentation an upstream registry serves of its providers' versions.
type Source struct{ base url.URL }

// SourceOf is the documentation of the registry whose provider protocol a remote reaches at host (a provider's origin hostname, lower
// case); ok is false for every registry whose documentation Quader does not fetch.
func SourceOf(host string) (Source, bool) {
	if host != openTofuRegistry {
		return Source{}, false
	}
	return Source{base: openTofuDocs}, true
}

// Host is the host the documentation is fetched from: an extra host of the remote (R-REPO-034), which receives no credential.
func (s Source) Host() string { return s.base.Host }

// versionURL is the address of a file of a provider version's documentation.
func (s Source) versionURL(namespace, typ, version string, file ...string) *url.URL {
	u := s.base
	u.Path += strings.Join(append([]string{strings.ToLower(namespace), strings.ToLower(typ), "v" + version}, file...), "/")
	return &u
}

// Getter sends one GET of the documentation's host: a background request of the remote, under its egress rules, its proxy, its
// offline switch and its pace (discover.Upstream.Get).
type Getter interface {
	Get(ctx context.Context, u *url.URL, accept string, max int64) (*discover.Response, error)
}

// ErrRefused marks an answer of the upstream that a retry does not change: an index that does not read, a status that is neither
// success, absence nor a server's failure.
var ErrRefused = errors.New("providerdocs: the upstream's documentation is refused")

// Listed is a page the upstream's index names.
type Listed struct {
	// Kind is one of rows.DocKinds; Slug the page's name.
	Kind, Slug string
	// Title, Subcategory and Description are the index's; the page's front matter takes precedence where it has them.
	Title, Subcategory, Description string
	// file is the page's path below the version.
	file []string
}

// Key is the page's key within a set: "<kind>/<slug>".
func (e Listed) Key() string { return e.Kind + "/" + e.Slug }

// Listing is the upstream's index of a provider version.
type Listing struct {
	// Entries are the pages to fetch, in the order of the index, at most MaxPages.
	Entries []Listed
	// Listed counts the pages the index names whose name Quader takes, also beyond MaxPages.
	Listed int
	// Ignored counts the entries whose name is no page name (rows of tf_doc_pages take ^[A-Za-z0-9][A-Za-z0-9_.-]{0,127}$).
	Ignored int
	// License is what the index says of the licence of the documentation's source.
	License rows.DocLicense
	// Withheld names why the upstream serves no documentation of the version: "license" for a source without an OSI-approved
	// licence, "blocked" for a provider its author or a third party had removed; "" when it serves it.
	Withheld string
}

// The reasons of Listing.Withheld.
const (
	WithheldLicense = "license"
	WithheldBlocked = "blocked"
)

// openTofuIndex is the part of api.opentofu.org's index of a version that the fetch reads (its OpenAPI document, ProviderVersion).
type openTofuIndex struct {
	Docs struct {
		Index       *openTofuItem  `json:"index"`
		Guides      []openTofuItem `json:"guides"`
		Resources   []openTofuItem `json:"resources"`
		DataSources []openTofuItem `json:"datasources"`
		Functions   []openTofuItem `json:"functions"`
	} `json:"docs"`
	License []struct {
		SPDX         string `json:"spdx"`
		IsCompatible bool   `json:"is_compatible"`
		Link         string `json:"link"`
	} `json:"license"`
	IncompatibleLicense bool `json:"incompatible_license"`
}

type openTofuItem struct {
	Name        string `json:"name"`
	Title       string `json:"title"`
	Subcategory string `json:"subcategory"`
	Description string `json:"description"`
	EditLink    string `json:"edit_link"`
}

// ParseIndex reads api.opentofu.org's index of a provider version (R-TF-024). The groups are taken in the order of the screen's index
// (rows.DocKinds): the overview, guides, resources, data sources, functions; the OpenTofu Registry has no ephemeral resources, list
// resources or actions. A document that is no index is ErrRefused.
func ParseIndex(doc []byte) (Listing, error) {
	var ix openTofuIndex
	if err := json.Unmarshal(doc, &ix); err != nil {
		return Listing{}, fmt.Errorf("%w: the index of the version does not read: %w", ErrRefused, err)
	}
	l := Listing{License: licenseOf(ix)}
	if ix.IncompatibleLicense {
		l.Withheld = WithheldLicense
		return l, nil
	}
	d := ix.Docs
	// A blocked provider's index names only the overview, an error page without a title or an address in the source (registry-ui,
	// providerdocsource/scrape.go).
	if d.Index != nil && d.Index.EditLink == "" && d.Index.Title == "" &&
		len(d.Guides)+len(d.Resources)+len(d.DataSources)+len(d.Functions) == 0 {
		l.Withheld = WithheldBlocked
		return l, nil
	}
	if d.Index != nil {
		l.add(rows.DocOverview, "index", *d.Index, "index.md")
	}
	for _, g := range []struct {
		kind, dir string
		items     []openTofuItem
	}{
		{rows.DocGuides, "guides", d.Guides},
		{rows.DocResources, "resources", d.Resources},
		{rows.DocDataSources, "datasources", d.DataSources},
		{rows.DocFunctions, "functions", d.Functions},
	} {
		for _, it := range g.items {
			l.add(g.kind, it.Name, it, g.dir, it.Name+".md")
		}
	}
	return l, nil
}

// add takes one entry of the index: counted when its name is a page name, kept while the listing holds fewer than MaxPages.
func (l *Listing) add(kind, slug string, it openTofuItem, file ...string) {
	if !slugWord.MatchString(slug) {
		l.Ignored++
		return
	}
	l.Listed++
	if len(l.Entries) == MaxPages {
		return
	}
	l.Entries = append(l.Entries, Listed{
		Kind: kind, Slug: slug, file: file,
		Title:       cut(oneLine(noNUL(it.Title)), maxTitleBytes),
		Subcategory: cut(oneLine(noNUL(it.Subcategory)), maxSubcategoryBytes),
		Description: cut(strings.TrimSpace(noNUL(it.Description)), maxDescriptionBytes),
	})
}

// noNUL replaces a NUL, which JSON may carry as \u0000 and a text column does not hold, as Page does.
func noNUL(s string) string { return strings.ReplaceAll(s, "\x00", "\uFFFD") }

// licenseOf is the licence the index names: the SPDX identifiers in its order, and the first licence file with an https address.
func licenseOf(ix openTofuIndex) rows.DocLicense {
	var ids []string
	var link string
	for _, l := range ix.License {
		if id := oneLine(noNUL(l.SPDX)); id != "" {
			ids = append(ids, id)
		}
		if u, err := url.Parse(l.Link); link == "" && err == nil && u.Scheme == "https" && u.Host != "" && len(l.Link) <= maxLicenseURLBytes {
			link = l.Link
		}
	}
	return rows.DocLicense{SPDX: cut(strings.Join(ids, ", "), maxLicenseBytes), URL: link}
}

// Index fetches and reads the index of a provider version; found is false when the upstream has none (404, 410).
func (s Source) Index(ctx context.Context, g Getter, namespace, typ, version string) (Listing, bool, error) {
	body, found, err := s.get(ctx, g, s.versionURL(namespace, typ, version, "index.json"), "application/json", MaxIndexBytes)
	if err != nil || !found {
		return Listing{}, found, err
	}
	l, err := ParseIndex(body)
	return l, err == nil, err
}

// Page fetches one page the index names; served is false when the upstream does not serve it: absent (404, 410), or one of the pages
// api.opentofu.org writes in place of a file it does not serve (a file too large, a blocked provider).
func (s Source) Page(ctx context.Context, g Getter, namespace, typ, version string, e Listed) (rows.DocPage, bool, error) {
	body, found, err := s.get(ctx, g, s.versionURL(namespace, typ, version, e.file...), "text/markdown", MaxFetchedPageBytes)
	if err != nil || !found {
		return rows.DocPage{}, false, err
	}
	return RegistryPage(e, body)
}

// RegistryPage makes the page of a fetched Markdown file: as a published page (Page), with the index's title, subcategory and
// description where its front matter has none. served is false for an error page of api.opentofu.org.
func RegistryPage(e Listed, raw []byte) (rows.DocPage, bool, error) {
	if notServed(raw) {
		return rows.DocPage{}, false, nil
	}
	p := Page(e.Kind, e.Slug, raw)
	if p.Title == "" {
		p.Title = e.Title
	}
	if p.Subcategory == "" {
		p.Subcategory = e.Subcategory
	}
	if p.Description == "" {
		p.Description = e.Description
	}
	return p, true, nil
}

// notServed reports a page api.opentofu.org writes in place of a file it does not serve: "# 502 File too large" and "# 451 Unavailable
// for Legal Reasons" (registry-ui, providerdocsource/err_*.md).
func notServed(raw []byte) bool {
	head := strings.TrimSpace(string(raw[:min(len(raw), 64)]))
	return strings.HasPrefix(head, "# 502 File too large") || strings.HasPrefix(head, "# 451 Unavailable for Legal Reasons")
}

// get sends one GET: found is false for 404 and 410; a server's failure is an error to retry; any other status but 200 is ErrRefused.
func (s Source) get(ctx context.Context, g Getter, u *url.URL, accept string, max int64) ([]byte, bool, error) {
	res, err := g.Get(ctx, u, accept, max)
	if err != nil {
		return nil, false, err
	}
	switch {
	case res.Status == http.StatusOK:
		return res.Body, true, nil
	case res.Status == http.StatusNotFound || res.Status == http.StatusGone:
		return nil, false, nil
	case res.Status >= http.StatusInternalServerError:
		return nil, false, fmt.Errorf("providerdocs: %s answered %d", u.Redacted(), res.Status)
	}
	return nil, false, fmt.Errorf("%w: %s answered %d", ErrRefused, u.Redacted(), res.Status)
}
