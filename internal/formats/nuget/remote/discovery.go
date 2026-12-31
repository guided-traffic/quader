// Package remote holds what the NuGet format reads of an upstream feed (R-NUGET-014,
// R-NUGET-015): the service index and the addresses it announces, the version list, the
// registration index and its pages, and the gzip coding some upstreams store their hives in.
// It reads bytes and writes values; it holds no host, no request and no clock, so the same
// stored document always gives the same result on every replica (R-NUGET-030).
//
// Every document here is upstream input: sizes are bounded before they are read into memory
// (R-ARCH-028), and an address the upstream names is checked for its scheme and shape here
// and for its host by the engine (R-REPO-043).
package remote

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/nuget/odata"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// The resource types R-NUGET-014 picks from the service index, in order of preference. They are
// functions so that no package-level slice exists (R-ARCH-032).
func typesContent() []string { return []string{"PackageBaseAddress/3.0.0"} }

func typesRegistration() []string {
	return []string{"RegistrationsBaseUrl/3.6.0", "RegistrationsBaseUrl/3.4.0", "RegistrationsBaseUrl"}
}
func typesSearch() []string  { return []string{"SearchQueryService/3.5.0", "SearchQueryService"} }
func typesCatalog() []string { return []string{"Catalog/3.0.0"} }
func typesAutocomplete() []string {
	return []string{"SearchAutocompleteService/3.5.0", "SearchAutocompleteService"}
}

// Discovery is what a repository's upstream announces in its service index: where the
// resources are. Resources may live on other hosts than the index (nuget.org serves search and
// symbols from other hosts of its domain); whether a host may be contacted is decided by the
// remote engine from the upstream origin and remote.extraHosts, not here.
//
// An upstream that speaks NuGet v2 announces no resource: its address answers a service document
// whose workspace lists the collection Packages, V2 is set, and every other member is empty
// (R-NUGET-045, Q-NUGET-219). Its requests are built from the remote's own URL.
type Discovery struct {
	// V2 says the upstream speaks NuGet v2 (OData over Atom).
	V2 bool
	// Content is the base of the package content (flat container), PackageBaseAddress/3.0.0.
	Content *url.URL
	// Registration is the base of the registration hive picked: RegistrationsBaseUrl/3.6.0,
	// else /3.4.0, else the unversioned type.
	Registration *url.URL
	// RegistrationType is the @type that was picked.
	RegistrationType string
	// Search and Autocomplete are nil when the upstream announces none.
	Search, Autocomplete *url.URL
	// Catalog is the base of Catalog/3.0.0, the index of the catalog; nil when the upstream does
	// not list it. Only a mirror reads it (R-REPO-051).
	Catalog *url.URL
	// ReadmeTemplate is the address template of ReadmeUriTemplate/6.13.0 as the upstream
	// wrote it, "" when it announces none ([Discovery.ReadmeURL]).
	ReadmeTemplate string
	// Vulnerability is the address of the index of VulnerabilityInfo/6.7.0, nil when the upstream does not list it or names
	// an address that cannot be used: only a repository in mode upstream reads it (R-NUGET-023).
	Vulnerability *url.URL
}

// MaxServiceResources is the most resources a v3 service index may list, and the most types their "@type" members may name together
// (Q-NUGET-264). nuget.org's index lists some sixty.
const MaxServiceResources = 1024

// MaxServiceDocumentBytes bounds a v2 service document: the galleries' are under 500 bytes.
const MaxServiceDocumentBytes = 64 << 10

// ParseDiscovery reads what the upstream's address answered (R-NUGET-014, R-NUGET-045): a JSON
// service index is v3, an XML service document listing the collection Packages is v2, and the two
// cannot be mistaken for each other (Q-NUGET-219). Of a v3 service index the package content
// resource and at least one registration resource are required, the rest is optional. A document
// that is neither, or a service index that lacks a required resource, is an upstream failure
// naming what is missing (Q-NUGET-14: the first fetch of a misconfigured remote answers 502).
func ParseDiscovery(doc []byte) (*Discovery, error) {
	// A service index is a JSON object; anything else is refused before the decoder scans it,
	// which for a large array would read every value first (R-ARCH-028).
	if IsXML(doc) {
		if _, err := odata.ReadService(doc, MaxServiceDocumentBytes); err != nil {
			return nil, upstream("The upstream's address answered an XML document that is no NuGet v2 service document: " + shorten(err.Error()))
		}
		return &Discovery{V2: true}, nil
	}
	if t := bytes.TrimLeft(doc, " \t\r\n"); len(t) == 0 || t[0] != '{' {
		return nil, upstream("The upstream's service index is neither a NuGet v3 service index (a JSON object) nor a NuGet v2 service document (XML).")
	}
	byType, err := resourcesByType(doc)
	if err != nil {
		return nil, err
	}
	pick := func(types []string) (string, *url.URL, error) {
		for _, t := range types {
			raw, ok := byType[strings.ToLower(t)]
			if !ok {
				continue
			}
			u, err := base(raw)
			if err != nil {
				return "", nil, upstream("The service index names the resource " + t + " with an address that cannot be used: " + err.Error())
			}
			return t, u, nil
		}
		return "", nil, nil
	}
	d := &Discovery{}
	if _, d.Content, err = pick(typesContent()); err != nil {
		return nil, err
	}
	if d.Content == nil {
		return nil, upstream("The upstream's service index lacks the resource PackageBaseAddress/3.0.0; Quader cannot restore packages from it.")
	}
	if d.RegistrationType, d.Registration, err = pick(typesRegistration()); err != nil {
		return nil, err
	}
	if d.Registration == nil {
		return nil, upstream("The upstream's service index lacks a RegistrationsBaseUrl resource, so package metadata cannot be read.")
	}
	if _, d.Search, err = pick(typesSearch()); err != nil {
		return nil, err
	}
	if _, d.Autocomplete, err = pick(typesAutocomplete()); err != nil {
		return nil, err
	}
	// The catalog matters to a mirror only: an address that cannot be used leaves it out and
	// never fails the service index that clients restore through.
	if _, c, err := pick(typesCatalog()); err == nil {
		d.Catalog = c
	}
	// The vulnerability index matters to the mode upstream only (R-NUGET-023): an address that cannot be used leaves it out, as
	// the catalog's does. It is a document's address, not a base, so its path keeps no trailing slash.
	if raw, ok := byType[strings.ToLower(TypeVulnerability)]; ok {
		if u, err := ContentURL(raw); err == nil {
			u.RawQuery, u.ForceQuery = "", false
			d.Vulnerability = u
		}
	}
	// The README template matters to the tab Upstream only (remote-curation.md R-CUR-028): it is
	// kept as the upstream wrote it and checked where it is expanded (ReadmeURL).
	if raw, ok := byType[strings.ToLower(TypeReadme)]; ok {
		d.ReadmeTemplate = strings.TrimSpace(raw)
	}
	return d, nil
}

// IsXML reports whether a document starts as XML (after a byte order mark and white space), which
// is how a v2 service document is told from a v3 service index.
func IsXML(doc []byte) bool {
	t := bytes.TrimLeft(bytes.TrimPrefix(doc, []byte("\xef\xbb\xbf")), " \t\r\n")
	return len(t) > 0 && t[0] == '<'
}

// TypeVulnerability is the @type of the vulnerability information of NuGet 6.7 and later (R-NUGET-023).
const TypeVulnerability = "VulnerabilityInfo/6.7.0"

// TypeReadme is the @type of the resource that names a package version's README
// (ReadmeUriTemplate/6.13.0).
const TypeReadme = "ReadmeUriTemplate/6.13.0"

// ReadmeURL expands the README template for a package version: {lower_id} and
// {lower_version} replaced by their escaped lower-case forms. ok is false when the upstream
// announces no template, or when the expansion is no absolute http or https address with a
// host and without user info: such an address is never asked.
func (d *Discovery) ReadmeURL(lowerID, lowerVersion string) (*url.URL, bool) {
	if d == nil || d.ReadmeTemplate == "" {
		return nil, false
	}
	s := strings.NewReplacer(
		"{lower_id}", url.PathEscape(strings.ToLower(lowerID)),
		"{lower_version}", url.PathEscape(strings.ToLower(lowerVersion)),
	).Replace(d.ReadmeTemplate)
	u, err := url.Parse(s)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil {
		return nil, false
	}
	u.Fragment, u.RawFragment = "", ""
	return u, true
}

// resourcesByType reads the resources of a v3 service index, one at a time: the address of each type, by the type in lower case. The
// first resource of a type wins, as in the client. It charges no memory: the resources it takes are few and the engine bounds the text.
func resourcesByType(doc []byte) (map[string]string, error) {
	const what = "The upstream's service index is not a JSON document of the expected shape"
	r, err := newReader(doc, NewMeter(context.Background()))
	if err != nil {
		return nil, refused(err, what, upstream)
	}
	byType := map[string]string{}
	listed, types := false, 0
	err = r.object(func(key string) error {
		if !member(key, "resources") || r.null() {
			return nil
		}
		return r.list(MaxServiceResources, func() error {
			listed = true
			var res struct {
				ID   string          `json:"@id"`
				Type json.RawMessage `json:"@type"`
			}
			if err := r.value(&res); err != nil {
				return err
			}
			names, err := typeNames(res.Type, MaxServiceResources-types)
			if err != nil {
				return err
			}
			types += len(names)
			for _, t := range names {
				k := strings.ToLower(t)
				if _, dup := byType[k]; !dup {
					byType[k] = res.ID
				}
			}
			return nil
		})
	})
	if _, over := errs.BoundIs(err, errs.BoundUpstreamListEntries); over {
		return nil, upstream("The upstream's service index lists more than "+strconv.Itoa(MaxServiceResources)+" resources or resource types; Quader reads at most that many.",
			errs.WithBound(errs.BoundUpstreamListEntries, MaxServiceResources, MaxServiceResources+1))
	}
	if err != nil {
		return nil, refused(err, what, upstream)
	}
	if !listed {
		return nil, upstream("The upstream's service index lists no resources, so it is no NuGet v3 feed.")
	}
	return byType, nil
}

// typeNames reads an @type, a string or a list of strings, of which more than max are refused; none for anything else.
func typeNames(raw json.RawMessage, max int) ([]string, error) {
	var one string
	if json.Unmarshal(raw, &one) == nil {
		return []string{one}, nil
	}
	var many []string
	dec := json.NewDecoder(bytes.NewReader(raw))
	err := untrusted.WalkArray(dec, max, func() error {
		var t string
		err := dec.Decode(&t)
		many = append(many, t)
		return err
	})
	if untrusted.IsTooLarge(err) {
		return nil, err
	}
	if err != nil {
		return nil, nil //nolint:nilerr // a type that is no text names no resource
	}
	return many, nil
}

// base parses the address of a resource: absolute http or https, a host, no user info, and a
// path that ends in a slash so that the resource's documents are joined below it. A query and
// a fragment are dropped.
func base(raw string) (*url.URL, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return nil, errors.New("it does not parse")
	}
	if (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
		return nil, errors.New("it is no absolute http or https address")
	}
	if u.User != nil {
		return nil, errors.New("it carries user info")
	}
	u.Fragment, u.RawFragment, u.RawQuery, u.ForceQuery = "", "", "", false
	if !strings.HasSuffix(u.Path, "/") {
		u.Path += "/"
		if u.RawPath != "" {
			u.RawPath += "/"
		}
	}
	return u, nil
}

// SearchURL returns the address of the search resource for a query: the parameters sorted by
// name, so that equal queries share one cached answer. ok is false when the upstream announced
// no search resource.
func (d *Discovery) SearchURL(params url.Values) (u *url.URL, ok bool) {
	if d == nil || d.Search == nil {
		return nil, false
	}
	c := *d.Search
	c.Path, c.RawPath = strings.TrimSuffix(c.Path, "/"), strings.TrimSuffix(c.RawPath, "/")
	c.RawQuery = params.Encode() // sorted by key
	return &c, true
}

// AutocompleteURL returns the address of the autocomplete resource for a request of either form
// (R-NUGET-011), the parameters sorted by name like SearchURL's. ok is false when the upstream
// announced no autocomplete resource.
func (d *Discovery) AutocompleteURL(params url.Values) (u *url.URL, ok bool) {
	if d == nil || d.Autocomplete == nil {
		return nil, false
	}
	c := *d.Autocomplete
	c.Path, c.RawPath = strings.TrimSuffix(c.Path, "/"), strings.TrimSuffix(c.RawPath, "/")
	c.RawQuery = params.Encode()
	return &c, true
}

// CatalogURL returns the address of the catalog index, nil when the upstream announced none.
func (d *Discovery) CatalogURL() *url.URL {
	if d == nil || d.Catalog == nil {
		return nil
	}
	c := *d.Catalog
	c.Path, c.RawPath = strings.TrimSuffix(c.Path, "/"), strings.TrimSuffix(c.RawPath, "/")
	return &c
}

// upstream is the error of an upstream document quader cannot use.
func upstream(detail string, opts ...errs.Option) error {
	return errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, detail, opts...)
}

// shorten bounds the text of a parser's message that goes into a detail.
func shorten(s string) string {
	if len(s) > 200 {
		return s[:200] + "..."
	}
	return s
}
