package composer

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// The connection test's hint (formats/composer.md R-COMPOSER-018, ADR-329): the test asks <url>packages.json (the probe path) and reads at
// most 64 KiB of the answer. A Composer 2 repository answers a JSON object with a metadata-url. The common mistakes are a site's page
// (packagist.org's, a Drupal project's) where the repository's URL belongs, and a Composer 1 repository, such as wpackagist's, which names
// only providers. A refusal is the stage Credential's and a plain 404 the stage Format's probe_not_found, so neither gets a hint of its own.
// The hint reads the answer alone, not the remote's hosts: a metadata-url on another host is the first document's 502 foreign_host_denied,
// which names the host (Q-COMPOSER-42). A hint fails the test's stage Format, and the screen says it in its language by the code
// (connection-test-words.ts). A packages.json the hint passes names on the stage Format where the packages' documents and the search are
// (ProbeFacts).
//
//	a web page with 2xx, 404 or 410                             ─▶ HintWebPage
//	JSON with providers-url or provider-includes, no metadata-url ─▶ HintV1Only
//	2xx that is no packages.json with a metadata-url              ─▶ HintRootUnreadable
//	packages.json with a metadata-url, one above 64 KiB, a refusal, a plain 404, a 5xx ─▶ none
const (
	HintWebPage        = "composer_web_page"
	HintV1Only         = "composer_v1_only"
	HintRootUnreadable = "composer_root_unreadable"
)

var (
	_ formats.ProbeHinter = remoteAdapter{}
	_ formats.ProbeNamer  = remoteAdapter{}
)

// ProbeHint reads the answer to the upstream test's probe of a Composer remote.
func (remoteAdapter) ProbeHint(a formats.ProbeAnswer) (formats.ProbeHint, bool) {
	success := a.Status >= http.StatusOK && a.Status < http.StatusMultipleChoices
	absent := a.Status == http.StatusNotFound || a.Status == http.StatusGone
	switch {
	case (success || absent) && a.WebPage():
		return formats.ProbeHint{Code: HintWebPage, Message: a.Address + " answered with a web page, not as a Composer repository. " +
			"A Composer repository's URL is the one before packages.json, such as https://repo.packagist.org/."}, true
	case !success || a.Cut:
		// A packages.json above 64 KiB (a Satis repository's that lists its packages inline) is not judged from its start.
		return formats.ProbeHint{}, false
	}
	var in struct {
		MetadataURL      json.RawMessage `json:"metadata-url"`
		ProvidersURL     json.RawMessage `json:"providers-url"`
		ProviderIncludes json.RawMessage `json:"provider-includes"`
	}
	read := untrusted.UnmarshalJSON(a.Body, untrusted.Limits{DocumentBytes: maxDiscoveryBytes}, &in) == nil
	switch {
	case read && in.MetadataURL == nil && (in.ProvidersURL != nil || in.ProviderIncludes != nil):
		return formats.ProbeHint{Code: HintV1Only, Message: a.Address + " serves only the metadata of Composer 1. Quader reads " +
			"repositories of Composer 2, whose packages.json names a metadata-url."}, true
	case read && in.MetadataURL != nil:
		if _, err := parseRoot(a.Body); err == nil {
			return formats.ProbeHint{}, false
		}
	}
	return formats.ProbeHint{Code: HintRootUnreadable, Message: a.Address + " answered, but not with a Composer repository's " +
		"packages.json, which names a metadata-url."}, true
}

// ProbeFacts names what a packages.json the hint passed says of the upstream: the address of a package's documents and of the search,
// each resolved against the probe's address as Composer resolves a path from "/", the search "none" where the upstream names none.
func (remoteAdapter) ProbeFacts(a formats.ProbeAnswer) []formats.ProbeFact {
	r, err := parseRoot(a.Body)
	if err != nil || a.Cut {
		return nil
	}
	search := "none"
	if r.search != "" {
		search = absolute(a.Address, r.search)
	}
	return []formats.ProbeFact{{Name: "metadataUrl", Value: absolute(a.Address, r.metadataURL)}, {Name: "searchUrl", Value: search}}
}

// absolute is a template from packages.json as Composer reads it: a path from "/" on the probe's scheme and host. The template's
// markers are no URL escapes, so it is joined as text.
func absolute(address, template string) string {
	u, err := url.Parse(address)
	if !strings.HasPrefix(template, "/") || err != nil {
		return template
	}
	return u.Scheme + "://" + u.Host + template
}
