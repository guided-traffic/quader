package cargo

import (
	"context"
	"errors"
	"net/url"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/cargo/names"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// The upstream's config.json is the remote's discovery document (R-CARGO-015, Q-CARGO-15): the engine stores it at
// upstream/config.json, revalidates it under the metadata period and hands what ParseDiscovery read of it to every other request of a
// fetch. Its dl is the template of every .crate's address, its api the base of the search.
//
//	{"dl":"https://static.crates.io/crates","api":"https://crates.io"}
//	   crates/log/log-0.4.35.crate ─▶ https://static.crates.io/crates/log/0.4.35/download   (no marker: /{crate}/{version}/download)
//	   api/v1/crates?q=log         ─▶ https://crates.io/api/v1/crates?q=log

// UpstreamDiscoveryPath is where a remote stores its upstream's config.json. The path is no path of the layout: no route answers it,
// so a client never reads the upstream's document in place of the remote's own (R-CARGO-003).
const UpstreamDiscoveryPath = "upstream/" + FileConfig

// maxDiscoveryBytes bounds an upstream's config.json, which holds two URLs and a flag.
const maxDiscoveryBytes = 64 << 10

// The markers of a dl template (the Book's registry-index.md, "Index configuration").
const (
	markerCrate       = "{crate}"
	markerVersion     = "{version}"
	markerPrefix      = "{prefix}"
	markerLowerPrefix = "{lowerprefix}"
	markerChecksum    = "{sha256-checksum}"
)

// upstreamConfig is what a remote reads of its upstream's config.json.
type upstreamConfig struct {
	// dl is the template of a .crate's address, absolute, with the markers as the upstream wrote them.
	dl string
	// api is the base of the upstream's web API without a last "/"; nil when the upstream names none and so offers no search.
	api *url.URL
	// authRequired is the upstream's auth-required: the remote's credential goes with every read.
	authRequired bool
}

// parseConfig reads an upstream's config.json (R-CARGO-015): a JSON object whose dl is an absolute http or https URL, a template with
// or without markers; an api, where there is one, the same. Anything else is 502 upstream_error, as Cargo itself refuses to read such a
// registry.
func parseConfig(doc []byte) (*upstreamConfig, error) {
	var in struct {
		DL           *string `json:"dl"`
		API          *string `json:"api"`
		AuthRequired bool    `json:"auth-required"`
	}
	if err := untrusted.UnmarshalJSON(doc, untrusted.Limits{DocumentBytes: maxDiscoveryBytes}, &in); err != nil {
		return nil, notAConfig(err.Error(), errs.WithCause(err))
	}
	if in.DL == nil || *in.DL == "" {
		return nil, notAConfig("it names no dl")
	}
	if _, err := webURL(expandDL(*in.DL, "a", "0.0.0", strings.Repeat("0", 64))); err != nil {
		return nil, notAConfig("its dl is no absolute http or https URL")
	}
	out := &upstreamConfig{dl: *in.DL, authRequired: in.AuthRequired}
	if in.API != nil && *in.API != "" {
		u, err := webURL(strings.TrimSuffix(*in.API, "/"))
		if err != nil || u.RawQuery != "" {
			return nil, notAConfig("its api is no absolute http or https URL")
		}
		out.api = u
	}
	return out, nil
}

// errNoWebURL is a dl or an api that is no absolute http or https URL.
var errNoWebURL = errors.New("cargo: no absolute http or https URL")

// webURL parses an absolute http or https URL with a host and without a user or a fragment.
func webURL(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil || u.Fragment != "" {
		return nil, errNoWebURL
	}
	return u, nil
}

// notAConfig is the 502 of an upstream's config.json that Cargo could not read either.
func notAConfig(why string, opts ...errs.Option) error {
	return errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The upstream's config.json is no sparse registry's configuration: "+why+".", opts...)
}

// expandDL is a .crate's address from a dl template (R-CARGO-015): the markers replaced by the crate's name as its line spells it, the
// version as published, the name's index directory in its case and in lower case, and the line's cksum; a template without any marker
// gets /{crate}/{version}/download appended, as Cargo does.
func expandDL(tmpl, name, version, cksum string) string {
	if !strings.Contains(tmpl, markerCrate) && !strings.Contains(tmpl, markerVersion) && !strings.Contains(tmpl, markerPrefix) &&
		!strings.Contains(tmpl, markerLowerPrefix) && !strings.Contains(tmpl, markerChecksum) {
		return tmpl + "/" + name + "/" + version + "/download"
	}
	return strings.NewReplacer(
		markerCrate, name, markerVersion, version, markerPrefix, names.Prefix(name),
		markerLowerPrefix, names.Prefix(strings.ToLower(name)), markerChecksum, cksum,
	).Replace(tmpl)
}

// needsChecksum reports whether a template's address holds the line's cksum, which only the crate's index file tells.
func (c *upstreamConfig) needsChecksum() bool { return strings.Contains(c.dl, markerChecksum) }

// DiscoveryDocument names the upstream's config.json (R-CARGO-015).
func (remoteAdapter) DiscoveryDocument() (formats.Path, string, bool) {
	return formats.Path{Path: UpstreamDiscoveryPath}, "", true
}

// ParseDiscovery reads the stored config.json.
func (remoteAdapter) ParseDiscovery(_ context.Context, _ formats.RemoteContext, doc []byte) (any, error) {
	return parseConfig(doc)
}

// configOf is what the engine read of the upstream's config.json for the fetch.
func configOf(rc formats.RemoteContext) (*upstreamConfig, error) {
	c, ok := rc.Discovery.(*upstreamConfig)
	if !ok || c == nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "cargo: an upstream address was requested before the upstream's config.json was read")
	}
	return c, nil
}
