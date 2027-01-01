package nuget

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"

	"github.com/guided-traffic/quader/internal/qname"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/nuget/document"
	"github.com/guided-traffic/quader/internal/formats/nuget/rows"
)

// RenderVersion is the version of the rendering of the documents of this format. It is part
// of every ETag, so a release that must make clients drop the documents they cached raises
// it (R-NUGET-002, Q-NUGET-9). 3: the service index lists the autocomplete resource
// (R-NUGET-011), so a client's cached index must not be confirmed by a 304. 4: the registration
// and the search link a licence file the feed does not serve at the version's page in Quader,
// never at NuGet's deprecation notice (Q-NUGET-199). 5: the settings are the repository's
// serving_version (Q-REPO-205630).
const RenderVersion = 5

// serviceIndexVersion is the "version" member of the service index (R-NUGET-002).
const serviceIndexVersion = "3.0.0"

// cacheSuffix is the suffix of the key of the cache view of a remote repository
// (R-REPO-032).
const cacheSuffix = "~cache"

// resource is one entry of the service index.
type resource struct {
	ID   string `json:"@id"`
	Type string `json:"@type"`
}

// serviceIndex is the service index document (R-NUGET-002).
type serviceIndex struct {
	Version   string     `json:"version"`
	Resources []resource `json:"resources"`
}

// ServiceIndex renders the service index of the repository whose v3 root is feed (with its
// trailing slash, "<base>/api/nuget/<projectKey>/<repoKey>/v3/"). Because a client only looks up the @type
// values it knows, every resource is listed under every alias of the table of R-NUGET-002.
// The publish resources are listed when the repository takes pushes: a local repository,
// and a virtual one with a deployment target (R-NUGET-019). Autocomplete is listed in every
// class (R-NUGET-011), the vulnerability information when it is served; the README template is
// listed in every class (R-NUGET-024).
func ServiceIndex(feed string, publish bool) []byte { return serviceIndexOf(feed, publish, false) }

// serviceIndexOf renders the service index; vulnerabilities says that VulnerabilityInfo/6.7.0 is listed (vulnListing).
func serviceIndexOf(feed string, publish, vulnerabilities bool) []byte {
	var rs []resource
	add := func(path string, types ...string) {
		for _, t := range types {
			rs = append(rs, resource{ID: feed + path, Type: t})
		}
	}
	add(resFlatContainer+"/", "PackageBaseAddress/3.0.0")
	if publish {
		add(resPackage, "PackagePublish/2.0.0")
		add(resSymbolPackage, "SymbolPackagePublish/4.9.0")
	}
	add(resRegistration+"/", "RegistrationsBaseUrl", "RegistrationsBaseUrl/3.0.0-beta", "RegistrationsBaseUrl/3.0.0-rc")
	add(resRegistrationGz+"/", "RegistrationsBaseUrl/3.4.0")
	add(resRegistrationSV2+"/", "RegistrationsBaseUrl/3.6.0")
	add(resSearch, "SearchQueryService", "SearchQueryService/3.0.0-beta", "SearchQueryService/3.0.0-rc", "SearchQueryService/3.5.0")
	add(resAutocomplete, "SearchAutocompleteService", "SearchAutocompleteService/3.0.0-beta", "SearchAutocompleteService/3.0.0-rc",
		"SearchAutocompleteService/3.5.0")
	// The README of a version (R-NUGET-024): a template the client fills with the ID and the version of a package it shows.
	add(resFlatContainer+"/{lower_id}/{lower_version}/readme", "ReadmeUriTemplate/6.13.0")
	if vulnerabilities {
		add(resVulnerabilities+"/"+indexFile, "VulnerabilityInfo/6.7.0")
	}
	b, err := json.Marshal(serviceIndex{Version: serviceIndexVersion, Resources: rs})
	if err != nil { // cannot happen: strings only
		panic(err)
	}
	return b
}

// takesPushes reports whether the service index lists the publish resources for the
// repository the request addressed: a local repository does, a virtual one when it has a
// deployment target (R-NUGET-019), a remote one never.
func takesPushes(ctx context.Context, rq *formats.Request) (bool, error) {
	switch rq.Repo.Class {
	case formats.Local:
		return true, nil
	case formats.Virtual:
		_, err := rq.Host.Resolver().DeployTarget(ctx, rq)
		if e, ok := errs.As(err); ok && e.Code == errs.CodeNoDeployTarget {
			return false, nil
		}
		return err == nil, err
	}
	return false, nil
}

// indexETag is the weak validator of the service index (R-NUGET-002): a hash of the inputs
// of the rendering, computed without rendering. The inputs are the render version, the
// repository (its id, and the key it is served under, which the URLs of the document
// carry) and its serving version, the base URL, whether the publish resources
// are listed, what decided whether the vulnerability information is listed (vulnListing: in mode local whether the NuGet
// data is complete, R-VULN-018; in mode upstream the stored service indexes of the upstreams and the members that read them,
// R-NUGET-023), and the endpoint of the request with its exposure fingerprint (R-NUGET-034).
// Every replica sends the same value for the same inputs.
func indexETag(rq *formats.Request, base string, publish bool, vulnerabilities string) string {
	h := sha256.New()
	field := func(s string) {
		var n [8]byte
		binary.BigEndian.PutUint64(n[:], uint64(len(s)))
		h.Write(n[:])
		h.Write([]byte(s))
	}
	field("nuget-service-index")
	field(strconv.Itoa(RenderVersion))
	field(rq.Repo.ID)
	field(servingName(rq).String())
	field(strconv.FormatInt(rq.Repo.Serving, 10))
	field(base)
	field(strconv.FormatBool(publish))
	field(vulnerabilities)
	field(rq.Endpoint.Name)
	field(rq.Endpoint.ExposureFingerprint)
	return `W/"` + hex.EncodeToString(h.Sum(nil)[:16]) + `"`
}

// ifNoneMatch reports whether an If-None-Match header holds the ETag, by the weak
// comparison of RFC 9110 section 8.8.3.2. The wildcard never matches: a 200 costs bytes and
// never correctness.
func ifNoneMatch(header, etag string) bool { return document.IfNoneMatch(header, etag) }

// jsonContentType is the Content-Type of every JSON document of the protocol (R-NUGET-002).
const jsonContentType = document.ContentType

// handleIndex serves the service index at its three spellings with one body (R-NUGET-001,
// R-NUGET-002). It is static per repository: nothing is read from storage, so the permission
// is the repository-level read of the coarse check, and an unauthenticated client is
// challenged here first (R-NUGET-012).
func (f *Format) handleIndex(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	links := rq.Host.Links(rq)
	feed := links.Registry(servingName(rq)) + FeedSegment + "/"
	publish, err := takesPushes(ctx, rq)
	if err != nil {
		return err
	}
	// An endpoint with exposure rules accepts no writes, so it advertises no publish resource
	// (R-NUGET-034, Q-EP-68).
	publish = publish && !onRulesEndpoint(rq)
	vulnerabilities, vulnInput := f.vulnListing(ctx, rq)
	etag := indexETag(rq, links.Base(), publish, vulnInput)
	h := w.Header()
	h.Set("ETag", etag)
	if ifNoneMatch(rq.Header.Get("If-None-Match"), etag) {
		w.WriteHeader(http.StatusNotModified)
		return nil
	}
	body := serviceIndexOf(feed, publish, vulnerabilities)
	h.Set("Content-Type", jsonContentType)
	h.Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(http.StatusOK)
	if rq.Method == http.MethodHead {
		return nil
	}
	_, err = w.Write(body)
	return err
}

// servingSuffix is the suffix of the key a document is served under: the cache view of a
// remote repository serves under "<key>~cache" (R-REPO-032), so the URLs it hands out stay
// in the view.
func servingSuffix(rq *formats.Request) string {
	if rq.CacheView {
		return cacheSuffix
	}
	return ""
}

// versionPages builds the address of a version's page in the web interface, in the project of the addressed repository
// (api-and-ui.md R-UI-111: "/ui/projects/<project>/packages/nuget/<id>@<version>"): the licenseUrl the registration and the search
// send beside a licence file the feed does not link (Q-NUGET-199). It is built on the origin of the web interface the request's
// endpoint resolved from its configuration (LinkBuilder.Page), never on a header of the request.
func versionPages(rq *formats.Request) rows.VersionPages {
	links, project := rq.Host.Links(rq), rq.Addressed().Project
	return func(lowerID, lowerVersion string) string {
		return links.Page("projects/" + url.PathEscape(project) + "/packages/" + string(ID) + "/" + url.PathEscape(lowerID) + "@" +
			url.PathEscape(lowerVersion))
	}
}

// servingName is the name a document is served under, in the form of an address: the addressed
// repository, its key followed by the cache-view suffix for the cache view of a remote repository.
func servingName(rq *formats.Request) qname.Repo {
	r := rq.Addressed()
	r.Key += servingSuffix(rq)
	return r
}
